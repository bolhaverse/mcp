// mcp is mcp.bolha.io: the showcase of the MCP servers the bolha runs for anyone. It lists
// each server (servers.json) with its public address, how to add it to Claude, ChatGPT and
// other clients, and whether it answers right now. The servers themselves are reached at
// mcp.bolha.io/<slug>/mcp through the cluster's gateway, not through this app. See README.md.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gitlab.gutocarvalho.net/open/base/goweb/logkit"
	"gitlab.gutocarvalho.net/open/base/goweb/metrics"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed assets
var assetFS embed.FS

// config holds every setting. All of them come from MCP_* environment variables
// (see .env.example); nothing is read from disk (the catalog is embedded).
type config struct {
	listen    string        // address to listen on, host:port; ":8080" listens on every address
	lang      string        // language when the browser asks for neither pt nor en
	family    string        // bolha (yellow) or gcn (red): the look, see VISUAL.md
	publicURL string        // where the servers are published: <publicURL>/<slug>/mcp
	every     time.Duration // how often the status of every server is checked

	metrics metrics.Config // the /metrics listener; off when empty
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadConfig() (config, error) {
	c := config{
		listen:    env("MCP_LISTEN", ":8080"),
		lang:      env("MCP_LANG", "en"),
		family:    env("MCP_FAMILY", "bolha"),
		publicURL: strings.TrimRight(env("MCP_PUBLIC_URL", "https://mcp.bolha.io"), "/"),
	}
	every, err := time.ParseDuration(env("MCP_CHECK_EVERY", "60s"))
	if err != nil || every < 10*time.Second {
		return c, fmt.Errorf("MCP_CHECK_EVERY must be a duration of at least 10s, got %q", os.Getenv("MCP_CHECK_EVERY"))
	}
	c.every = every
	if u, err := url.Parse(c.publicURL); err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" {
		return c, fmt.Errorf("MCP_PUBLIC_URL must be https://host, got %q", c.publicURL)
	}
	if c.family != "bolha" && c.family != "gcn" {
		return c, fmt.Errorf("MCP_FAMILY must be bolha or gcn, got %q", c.family)
	}
	if _, _, err := net.SplitHostPort(c.listen); err != nil {
		return c, fmt.Errorf("MCP_LISTEN must be host:port or :port, got %q", c.listen)
	}
	c.metrics.Listen = os.Getenv("MCP_METRICS_LISTEN")
	if c.metrics.Check() != nil {
		return c, fmt.Errorf("MCP_METRICS_LISTEN must be host:port or :port, got %q", c.metrics.Listen)
	}
	if _, ok := translations[c.lang]; !ok {
		return c, fmt.Errorf("MCP_LANG must be pt or en, got %q", c.lang)
	}
	return c, nil
}

// healthURL is where the container healthcheck finds the server. It follows
// MCP_LISTEN: a wildcard or empty host means "this machine".
func healthURL(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}

func healthcheck() int {
	u, err := healthURL(env("MCP_LISTEN", ":8080"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(u) // #nosec G107 -- local health probe, URL built from our own listen address
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func main() {
	health := flag.Bool("healthcheck", false, "probe the local server and exit (for the container healthcheck)")
	flag.Parse()
	if *health {
		os.Exit(healthcheck())
	}
	logkit.Init("mcp", version) // one JSON object per line from here on
	cfg, err := loadConfig()
	if err != nil {
		logkit.Fatal(err)
	}
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		logkit.Fatal(err)
	}
	catalog, err := loadCatalog(catalogJSON)
	if err != nil {
		logkit.Fatal(err)
	}
	u, _ := url.Parse(cfg.publicURL) // checked in loadConfig
	check := newChecker(catalog, u.Host)
	s := newServer(cfg, tmpl, catalog, check)
	m := s.newMetrics()
	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           m.HTTP(s.routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second, // keep every handler's own budget below this
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go check.run(ctx, cfg.every)
	if err := m.Start(ctx, cfg.metrics.Listen); err != nil {
		logkit.Fatal(err)
	}
	log.Printf("mcp %s listening on %s", version, cfg.listen)
	if err := s.probes.Serve(ctx, srv); err != nil { // returns after the requests in flight end
		logkit.Fatal(err)
	}
}

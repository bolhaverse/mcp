package main

import (
	"context"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// appServer builds the server with the real, embedded catalog and a checker that has not
// run yet (so pages show "checking"), unless the test runs it.
func appServer(t *testing.T, cfg config, tmpl *template.Template) *server {
	t.Helper()
	cat, err := loadCatalog(catalogJSON)
	if err != nil {
		t.Fatal(err)
	}
	return newServer(cfg, tmpl, cat, newChecker(cat, "mcp.bolha.io"))
}

// The embedded catalog is valid: the app refuses to start otherwise.
func TestCatalogIsValid(t *testing.T) {
	cat, err := loadCatalog(catalogJSON)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat) == 0 || cat[0].Slug != "drawio" {
		t.Fatalf("catalog: %+v", cat)
	}
}

func TestCatalogRefusesBadEntries(t *testing.T) {
	good := `{"slug":"x-y","name":"X","summary":{"pt":"a","en":"b"},"privacy":{"pt":"a","en":"b"},
		"tools":[{"name":"t","desc":{"pt":"a","en":"b"}}],
		"upstream":{"name":"u","url":"https://example.org","license":"MIT"},"probe":"http://x.svc"}`
	if _, err := loadCatalog([]byte("[" + good + "]")); err != nil {
		t.Fatalf("good entry refused: %v", err)
	}
	for name, bad := range map[string]string{
		"duplicate slug":   "[" + good + "," + good + "]",
		"slug with slash":  "[" + strings.Replace(good, `"x-y"`, `"x/y"`, 1) + "]",
		"slug with dots":   "[" + strings.Replace(good, `"x-y"`, `".."`, 1) + "]",
		"missing english":  "[" + strings.Replace(good, `"en":"b"}`, `"en":""}`, 1) + "]",
		"tool without pt":  "[" + strings.Replace(good, `"desc":{"pt":"a"`, `"desc":{"pt":""`, 1) + "]",
		"no tools":         "[" + strings.Replace(good, `[{"name":"t","desc":{"pt":"a","en":"b"}}]`, `[]`, 1) + "]",
		"probe not http":   "[" + strings.Replace(good, `http://x.svc`, `file:///etc/passwd`, 1) + "]",
		"upstream no host": "[" + strings.Replace(good, `https://example.org`, `https://`, 1) + "]",
		"not json":         "{",
	} {
		if _, err := loadCatalog([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The status check reads the version from both answer forms of Streamable HTTP.
func TestServerVersion(t *testing.T) {
	js := `{"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"drawio-mcp-app","version":"1.7.0"}},"jsonrpc":"2.0","id":1}`
	for name, body := range map[string]string{"json": js, "sse": "event: message\ndata: " + js + "\n\n"} {
		if v, err := serverVersion([]byte(body)); err != nil || v != "1.7.0" {
			t.Errorf("%s: %q %v", name, v, err)
		}
	}
	for _, bad := range []string{"", "<html>404</html>", `{"error":{"code":-32600}}`, "event: message\ndata: nope\n"} {
		if _, err := serverVersion([]byte(bad)); err == nil {
			t.Errorf("%q taken as an initialize answer", bad)
		}
	}
}

// The checker sends a real initialize with the public Host header, and marks a server up
// with its version, or down on an error status, a non-MCP answer or no answer at all.
func TestChecker(t *testing.T) {
	var gotHost, gotBody, gotAccept string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotHost, gotBody, gotAccept = r.Host, string(b), r.Header.Get("Accept")
		if r.Method != http.MethodPost || r.URL.Path != "/mcp" {
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: message\ndata: {\"result\":{\"serverInfo\":{\"version\":\"9.9.9\"}},\"jsonrpc\":\"2.0\",\"id\":1}\n\n")
	}))
	defer up.Close()
	forbidden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad host", http.StatusForbidden)
	}))
	defer forbidden.Close()
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>hi</html>") }))
	defer html.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	goneURL := gone.URL
	gone.Close()

	c := newChecker([]mcpServer{{Slug: "up", Probe: up.URL}, {Slug: "forbidden", Probe: forbidden.URL},
		{Slug: "html", Probe: html.URL}, {Slug: "gone", Probe: goneURL}}, "mcp.bolha.io")
	c.checkAll(context.Background())

	if st, ok := c.get("up"); !ok || !st.Up || st.Version != "9.9.9" || st.Checked.IsZero() {
		t.Errorf("up: %+v %v", st, ok)
	}
	if gotHost != "mcp.bolha.io" || !strings.Contains(gotBody, `"method":"initialize"`) || !strings.Contains(gotAccept, "text/event-stream") {
		t.Errorf("probe sent host=%q accept=%q body=%q", gotHost, gotAccept, gotBody)
	}
	for _, slug := range []string{"forbidden", "html", "gone"} {
		if st, ok := c.get(slug); !ok || st.Up {
			t.Errorf("%s: %+v %v", slug, st, ok)
		}
	}
	if _, ok := c.get("never"); ok {
		t.Error("a slug never checked has a status")
	}
}

// run stops when its context ends.
func TestCheckerStops(t *testing.T) {
	c := newChecker(nil, "mcp.bolha.io")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.run(ctx, time.Hour); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("run did not stop")
	}
}

// The showcase lists every server with its public endpoint, the command to add it, the
// tools, origin and status; in both languages.
func TestShowcase(t *testing.T) {
	ts := testServer(t)
	for lang, words := range map[string][]string{
		"pt": {"Servidores", "Ferramentas", "Como usar", "verificando", "Regras de uso"},
		"en": {"Servers", "Tools", "How to use", "checking", "Terms of use"},
	} {
		_, body := get(t, ts.URL+"/?lang="+lang)
		for _, want := range append(words,
			"https://mcp.bolha.io/drawio/mcp",
			"claude mcp add --transport http drawio https://mcp.bolha.io/drawio/mcp",
			"<code>create_diagram</code>", "https://github.com/jgraph/drawio-mcp", "Apache-2.0", `href="/servers.json"`) {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %q", lang, want)
			}
		}
		if strings.Contains(body, "svc.cluster.local") {
			t.Errorf("%s: page shows the internal probe address", lang)
		}
	}
}

// After a check, the page shows the state and the version.
func TestShowcaseShowsStatus(t *testing.T) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	s := appServer(t, config{listen: ":0", lang: "en", family: "bolha", publicURL: "https://mcp.bolha.io"}, tmpl)
	s.check.last["drawio"] = status{Up: true, Version: "1.7.0", Checked: time.Date(2026, 11, 9, 23, 50, 0, 0, time.UTC), Millis: 12}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	_, body := get(t, ts.URL+"/")
	for _, want := range []string{`class="pill ok">up<`, "version 1.7.0", "checked at 23:50 UTC"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	s.check.last["drawio"] = status{Up: false, Checked: time.Now()}
	_, body = get(t, ts.URL+"/")
	if !strings.Contains(body, `class="pill danger">down<`) {
		t.Error("a down server is not shown as down")
	}
}

// /servers.json: the catalog for programs, without the internal address.
func TestServersJSON(t *testing.T) {
	ts := testServer(t)
	res, body := get(t, ts.URL+"/servers.json")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("%d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	var list []struct {
		Slug, Endpoint, Summary string
		Tools                   []struct{ Name, Desc string }
		Status                  *status
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list) == 0 {
		t.Fatalf("%v: %s", err, body)
	}
	if list[0].Endpoint != "https://mcp.bolha.io/drawio/mcp" || len(list[0].Tools) == 0 || list[0].Status != nil {
		t.Errorf("%+v", list[0])
	}
	if strings.Contains(body, "svc.cluster.local") || strings.Contains(body, "probe") {
		t.Error("the JSON shows the internal probe address")
	}
	_, pt := get(t, ts.URL+"/servers.json?lang=pt")
	if !strings.Contains(pt, "Diagramas a partir de uma conversa") {
		t.Error("?lang=pt not in Portuguese")
	}
}

func TestPublicURLAndInterval(t *testing.T) {
	t.Setenv("MCP_LISTEN", "")
	t.Setenv("MCP_LANG", "")
	t.Setenv("MCP_PUBLIC_URL", "")
	t.Setenv("MCP_CHECK_EVERY", "")
	if c, err := loadConfig(); err != nil || c.publicURL != "https://mcp.bolha.io" || c.every != time.Minute {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	t.Setenv("MCP_PUBLIC_URL", "https://mcp.example.org/")
	if c, err := loadConfig(); err != nil || c.publicURL != "https://mcp.example.org" {
		t.Fatalf("trailing slash: %+v %v", c, err)
	}
	for _, bad := range []string{"http://mcp.bolha.io", "https://mcp.bolha.io/x", "mcp.bolha.io", "https://"} {
		t.Setenv("MCP_PUBLIC_URL", bad)
		if _, err := loadConfig(); err == nil {
			t.Errorf("MCP_PUBLIC_URL=%s accepted", bad)
		}
	}
	t.Setenv("MCP_PUBLIC_URL", "")
	for _, bad := range []string{"1s", "soon", "-1m"} {
		t.Setenv("MCP_CHECK_EVERY", bad)
		if _, err := loadConfig(); err == nil {
			t.Errorf("MCP_CHECK_EVERY=%s accepted", bad)
		}
	}
}

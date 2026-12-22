package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"runtime/debug"

	"gitlab.gutocarvalho.net/open/bolha/mcp/internal/relnotes"

	"gitlab.gutocarvalho.net/open/base/goweb/probe"
)

type server struct {
	cfg     config
	tmpl    *template.Template
	catalog []mcpServer
	check   *checker

	probes *probe.Probes // /livez, /readyz and the stop
}

func newServer(cfg config, tmpl *template.Template, catalog []mcpServer, check *checker) *server {
	return &server{probes: probe.New(), cfg: cfg, tmpl: tmpl, catalog: catalog, check: check}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	s.probes.Register(mux)                      // /livez and /readyz
	mux.Handle("GET /healthz", s.probes.Live()) // the old name, for the container healthcheck
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, "User-agent: *\nAllow: /\n") // a public showcase: meant to be found
	})
	assets, err := fs.Sub(assetFS, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /servers.json", s.handleServersJSON)
	mux.HandleFunc("GET /release-notes", s.handleNotes)
	mux.Handle("GET /release-notes.json", relnotes.JSONHandler("mcp", version, releases))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.renderError(w, r, http.StatusNotFound)
	})
	return recoverPanics(securityHeaders(mux))
}

// securityHeaders go on every response. The CSP allows only the app's own files: no
// inline script or style, no third party. Loosen it per directive, with a comment
// saying why, when a page really needs more.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// script-src/connect-src 'self': only for the bolha-bar the edge injects (/__bolha/bar.js and
		// its services.json, same origin); the pages themselves carry no script.
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// recoverPanics turns a panic in one request into a 500 for that request only, and
// logs the stack. The visitor never sees the panic text.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic", "method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// page is what every template gets.
type page struct {
	Lang     string
	Family   string // bolha | gcn: picks the accent and the "part of" link (VISUAL.md)
	T        map[string]string
	Version  string
	Path     string
	Notes    bool
	Releases template.HTML
	Status   int
	Servers  []serverView
	Public   string
}

// serverView is one catalog entry as a page shows it: texts in the page's language,
// the public endpoint and the last status check.
type serverView struct {
	Slug, Name, Summary, Privacy, Endpoint string
	Tools                                  []toolView
	Upstream                               upstream
	Checked                                bool
	State                                  status
}

type toolView struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
}

func (s *server) views(lang string) []serverView {
	out := make([]serverView, 0, len(s.catalog))
	for _, m := range s.catalog {
		v := serverView{Slug: m.Slug, Name: m.Name, Summary: m.Summary.in(lang), Privacy: m.Privacy.in(lang),
			Endpoint: s.cfg.publicURL + "/" + m.Slug + "/mcp", Upstream: m.Upstream}
		for _, t := range m.Tools {
			v.Tools = append(v.Tools, toolView{t.Name, t.Desc.in(lang)})
		}
		v.State, v.Checked = s.check.get(m.Slug)
		out = append(out, v)
	}
	return out
}

func (s *server) newPage(w http.ResponseWriter, r *http.Request) page {
	lang := s.language(w, r)
	return page{Lang: lang, Family: s.cfg.family, T: translations[lang], Version: version, Path: r.URL.Path}
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	p := s.newPage(w, r)
	p.Servers, p.Public = s.views(p.Lang), s.cfg.publicURL
	s.render(w, http.StatusOK, "index.html", p)
}

// handleServersJSON is the catalog for machines: slug, name, endpoint, tools, upstream and
// the last status. Texts in English unless ?lang=pt.
func (s *server) handleServersJSON(w http.ResponseWriter, r *http.Request) {
	lang := "en"
	if r.URL.Query().Get("lang") == "pt" {
		lang = "pt"
	}
	type out struct {
		Slug     string     `json:"slug"`
		Name     string     `json:"name"`
		Endpoint string     `json:"endpoint"`
		Summary  string     `json:"summary"`
		Tools    []toolView `json:"tools"`
		Upstream upstream   `json:"upstream"`
		Status   *status    `json:"status,omitempty"`
	}
	list := []out{}
	for _, v := range s.views(lang) {
		o := out{v.Slug, v.Name, v.Endpoint, v.Summary, v.Tools, v.Upstream, nil}
		if v.Checked {
			st := v.State
			o.Status = &st
		}
		list = append(list, o)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(list) // #nosec G104 -- the client went away; nothing to do
}

func (s *server) handleNotes(w http.ResponseWriter, r *http.Request) {
	p := s.newPage(w, r)
	p.Notes, p.Releases = true, relnotes.HTML(releases)
	s.render(w, http.StatusOK, "notes.html", p)
}

// renderError shows a translated error page. Never put an internal error's text
// (database, upstream API, file paths) on a page: log it and show the status.
func (s *server) renderError(w http.ResponseWriter, r *http.Request, status int) {
	p := s.newPage(w, r)
	p.Status = status
	s.render(w, status, "error.html", p)
}

// render executes into a buffer first, so a template error becomes a clean 500
// instead of half a page.
func (s *server) render(w http.ResponseWriter, status int, name string, data page) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("template %s: %v", name, err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(buf.Bytes()) // #nosec G104 -- the client went away; nothing to do
}

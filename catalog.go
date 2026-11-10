package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
)

// The catalog: every MCP server we offer, with its texts in pt and en. It is part of the
// app (servers.json, embedded), so a new server is a change here with its CHANGELOG entry;
// the route mcp.bolha.io/<slug>/ -> server lives with the server, in the cluster config.
//
//go:embed servers.json
var catalogJSON []byte

// text is a string in both languages.
type text struct {
	PT string `json:"pt"`
	EN string `json:"en"`
}

func (t text) in(lang string) string {
	if lang == "pt" {
		return t.PT
	}
	return t.EN
}

type tool struct {
	Name string `json:"name"`
	Desc text   `json:"desc"`
}

type upstream struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	License string `json:"license"`
}

// mcpServer is one entry of the catalog. Probe is the server's address inside the cluster,
// used only for the status check; visitors get the public URL.
type mcpServer struct {
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	Summary  text     `json:"summary"`
	Tools    []tool   `json:"tools"`
	Privacy  text     `json:"privacy"`
	Upstream upstream `json:"upstream"`
	Probe    string   `json:"probe"`
}

var slugRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// loadCatalog parses and checks the catalog: unique, URL-safe slugs, every text in both
// languages, http(s) addresses. A bad catalog stops the app at start (and fails the tests).
func loadCatalog(data []byte) ([]mcpServer, error) {
	var servers []mcpServer
	if err := json.Unmarshal(data, &servers); err != nil {
		return nil, fmt.Errorf("servers.json: %w", err)
	}
	seen := map[string]bool{}
	for i, s := range servers {
		if !slugRE.MatchString(s.Slug) {
			return nil, fmt.Errorf("servers.json #%d: bad slug %q", i, s.Slug)
		}
		if seen[s.Slug] {
			return nil, fmt.Errorf("servers.json: slug %q twice", s.Slug)
		}
		seen[s.Slug] = true
		if s.Name == "" || len(s.Tools) == 0 {
			return nil, fmt.Errorf("servers.json %s: name and tools are required", s.Slug)
		}
		texts := []text{s.Summary, s.Privacy}
		for _, t := range s.Tools {
			if t.Name == "" {
				return nil, fmt.Errorf("servers.json %s: a tool without name", s.Slug)
			}
			texts = append(texts, t.Desc)
		}
		for _, t := range texts {
			if t.PT == "" || t.EN == "" {
				return nil, fmt.Errorf("servers.json %s: a text is missing pt or en", s.Slug)
			}
		}
		for _, u := range []string{s.Probe, s.Upstream.URL} {
			if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
				return nil, fmt.Errorf("servers.json %s: bad address %q", s.Slug, u)
			}
		}
	}
	return servers, nil
}

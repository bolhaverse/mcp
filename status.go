package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// status is what the page shows about one server: is it answering, and which version.
type status struct {
	Up      bool      `json:"up"`
	Version string    `json:"version,omitempty"`
	Checked time.Time `json:"checked"`
	Millis  int64     `json:"ms"`
}

// checker asks every server, from inside the cluster, for an MCP initialize: the same first
// call a client makes. It keeps the last answer per slug; pages read it, never wait for it.
type checker struct {
	servers []mcpServer
	host    string // the public host the servers accept (they check the Host header)
	client  *http.Client

	mu   sync.RWMutex
	last map[string]status
}

func newChecker(servers []mcpServer, host string) *checker {
	return &checker{servers: servers, host: host, last: map[string]status{},
		client: &http.Client{Timeout: 5 * time.Second,
			// a probe never follows a redirect: the answer must come from the server itself
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *checker) get(slug string) (status, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.last[slug]
	return s, ok
}

// run checks every server now and then every interval, until ctx ends.
func (c *checker) run(ctx context.Context, every time.Duration) {
	for {
		c.checkAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (c *checker) checkAll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, s := range c.servers {
		wg.Add(1)
		go func(s mcpServer) {
			defer wg.Done()
			start := time.Now()
			v, err := c.initialize(ctx, s.Probe)
			st := status{Up: err == nil, Version: v, Checked: time.Now().UTC(), Millis: time.Since(start).Milliseconds()}
			if err != nil {
				log.Printf("check %s: %v", s.Slug, err)
			}
			c.mu.Lock()
			c.last[s.Slug] = st
			c.mu.Unlock()
		}(s)
	}
	wg.Wait()
}

const initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"mcp.bolha.io-status","version":"1"}}}`

// initialize posts an MCP initialize to <probe>/mcp and returns serverInfo.version.
func (c *checker) initialize(ctx context.Context, probe string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(probe, "/")+"/mcp", strings.NewReader(initializeBody))
	if err != nil {
		return "", err
	}
	req.Host = c.host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := c.client.Do(req) // #nosec G704 -- probe addresses come from the embedded catalog, checked at start
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return "", err
	}
	return serverVersion(body)
}

// serverVersion reads serverInfo.version from an initialize answer, sent either as plain
// JSON or as server-sent events ("data: {...}" lines), as the Streamable HTTP transport allows.
func serverVersion(body []byte) (string, error) {
	payload := bytes.TrimSpace(body)
	if !bytes.HasPrefix(payload, []byte("{")) {
		payload = nil
		sc := bufio.NewScanner(bytes.NewReader(body))
		sc.Buffer(make([]byte, 0, 4096), 64<<10)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data:"); ok {
				payload = []byte(strings.TrimSpace(d))
				break
			}
		}
	}
	var msg struct {
		Result *struct {
			ServerInfo struct {
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if len(payload) == 0 || json.Unmarshal(payload, &msg) != nil || msg.Result == nil {
		return "", errors.New("not an MCP initialize answer")
	}
	return msg.Result.ServerInfo.Version, nil
}

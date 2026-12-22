# mcp


The showcase of the bolha's open MCP servers, at [mcp.bolha.io](https://mcp.bolha.io): what each server does, its address, how to add it to Claude, ChatGPT and other clients, and whether it is up right now.

## Contents

- [Using it](#using-it)
- [Testing and security](#testing-and-security)
- [Architecture](#architecture)
- [Install](#install)
- [Development](#development)
- [License](#license)

## Using it

Open the site and pick a server. Each one is published at `https://mcp.bolha.io/<slug>/mcp`
(Streamable HTTP, no authentication). For Claude Code:

```sh
claude mcp add --transport http drawio https://mcp.bolha.io/drawio/mcp
```

In Claude.ai, ChatGPT and other clients, add a custom connector with the same address.
`/servers.json` lists every server with its endpoint, tools and last status, for programs.
Pages are in Portuguese and English: the browser's language is used, and the PT/EN links switch
it (remembered in a cookie). Release notes are at `/release-notes` and `/release-notes.json`.

Servers today:

| Slug | Server | Upstream |
|---|---|---|
| `drawio` | draw.io diagrams from a conversation | [jgraph/drawio-mcp](https://github.com/jgraph/drawio-mcp) (Apache-2.0) |

## Testing and security

**Every pipeline.** GitLab CI ([`.gitlab-ci.yml`](.gitlab-ci.yml), plus the shared security
stage from `open/base/ci-templates`, file `security.yml`) runs on every push to `main` and on
merge requests. The image is built and published only from `main`.

- Blocking (the pipeline fails and no image is published):
  - `go vet`, a `gofmt` check and the test suite;
  - `govulncheck`: known vulnerabilities in Go code paths this app actually reaches;
  - `gitleaks`: secrets committed to the repository;
  - `trivy`: critical vulnerabilities that have a fix, secrets and misconfigurations.
- Informative (reported, not blocking): `gosec`, `semgrep`, `hadolint` (Dockerfile), `yamllint`,
  and `poutine` (security of the CI pipeline itself).

**The test suite** runs the real routes and templates:

- security headers on every response (CSP without inline code, `nosniff`, referrer and frame
  policies), and no inline script or style in any page, so the CSP really holds;
- pages, 404, health check, robots.txt, release notes page and JSON, and that every `VERSION`
  has its changelog entry;
- the catalog: every entry valid (URL-safe unique slug, all texts in pt and en, http(s)
  addresses), bad entries refused; the showcase and `/servers.json` list every server with its
  public endpoint and never show the internal probe address;
- the status check: a real MCP `initialize` with the public Host header, the version read from
  JSON and server-sent-event answers, and a server marked down on an error status, a non-MCP
  answer or no answer;
- language choice (query, cookie, browser, default) and every text present in both languages;
- a panic costs one request a 500 without showing its text;
- the container healthcheck finds the server whatever form `MCP_LISTEN` takes; bad settings
  are refused at start.

**Reviews.** None yet beyond the automated checks above. List here what is actually done
(manual review, Strix runs) with dates; don't claim more.

**Reporting a vulnerability.** Write to contato@gutocarvalho.net. Please don't open a public
issue for it.

## Architecture

**Why it exists.** The bolha publishes MCP servers for anyone. They share one address,
`mcp.bolha.io/<slug>/mcp`, and people need one place that says what exists, how to add it and
whether it works. Decision: [docs/decisions/0002-one-host-paths-per-server.md](docs/decisions/0002-one-host-paths-per-server.md).

**How it works.**

1. The catalog (`servers.json`, embedded) lists every server: texts in pt and en, tools, origin
   and its address inside the cluster. It is checked at start; a bad entry stops the app.
2. Every minute (`MCP_CHECK_EVERY`) the app sends each server an MCP `initialize` (the first call
   any client makes) with the public Host header, and keeps up/down, version and latency.
3. The showcase and `/servers.json` render the catalog with the last status. Pages never wait for
   a check.
4. **This app does not proxy MCP traffic.** The cluster gateway routes `mcp.bolha.io/<slug>/` to
   each server (one HTTPRoute per server, path rewritten to `/`); this app gets everything else.

**Components.**

```
client ──HTTPS──▶ nginx (zulu) ──▶ BunkerWeb-zulu (WAF, 60 req/min per IP on /<slug>/mcp)
                                       │
                                       ▼
                               Envoy Gateway (mcp.bolha.io)
                       /drawio/* ──▶ drawio-mcp  (rewrite to /*)
                       /*        ──▶ mcp (this app) ──status check──▶ each server's /mcp
```

**Where data lives.** Nowhere: the last status of each server is kept in memory and lost on
restart. The only thing the app sets is the language cookie in the browser.

**Adding a server.** Deploy it in the cluster with its own HTTPRoute for `mcp.bolha.io`,
prefix `/<slug>/` rewritten to `/` (template: `apps/drawio-mcp` in open/gcn/k8s-config), add the
per-path rate limit on BunkerWeb-zulu, then add the entry to `servers.json` with a CHANGELOG line
and release. A server that cannot live behind a path prefix (old SSE transport, its own OAuth
metadata at the root, pages with absolute links) gets its own host instead.

## Install

```sh
cp .env.example .env     # adjust if needed
docker compose up -d --build
```

It listens on 127.0.0.1:8080; put it behind your reverse proxy with HTTPS. Settings:

| Variable | Default | Meaning |
|---|---|---|
| `MCP_LISTEN` | `:8080` | address to listen on (`host:port` or `:port`); the healthcheck follows it |
| `MCP_METRICS_LISTEN` | off | where `/metrics` (Prometheus) listens, like `:9090`; a port of its own, with no sign-in: never publish it |
| `MCP_LANG` | `en` | language when the browser asks for neither pt nor en |
| `MCP_FAMILY` | `bolha` | the look: `bolha` (yellow) or `gcn` (red) |
| `MCP_PUBLIC_URL` | `https://mcp.bolha.io` | where the servers are published (`<url>/<slug>/mcp`); its host is the Host header of the status check |
| `MCP_CHECK_EVERY` | `60s` | how often each server is checked (at least `10s`) |

The published image is `registry.gutocarvalho.net/images/mcp:<X.Y.Z-BUILD>`.

## Development

See [AGENTS.md](AGENTS.md) for the commands, the map of the code and the rules a change must keep,
and [docs/decisions/](docs/decisions/) for why the expensive choices were made.

## License

MIT. See [LICENSE](LICENSE).

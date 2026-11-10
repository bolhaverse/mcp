# 0002. One host, one path per server; the gateway proxies, not the app

- Status: Accepted
- Date: 2026-11-09

## Context

The first public MCP server (draw.io) went up at its own host, `mcp-draw-io.bolha.tools`. More
will come. A host per server costs a DNS record, a certificate, a BunkerWeb entry and an edge
vhost each, and gives no single place to find them. `.tools` is for tools people open; the
bolha's sites live under `.io` and `.us`.

## Decision

- All servers under **`mcp.bolha.io/<slug>/mcp`**, and this app at the root as the showcase.
- **The cluster gateway does the proxying.** Each server ships its own HTTPRoute for
  `mcp.bolha.io` with prefix `/<slug>/` rewritten to `/`, next to its Deployment (any
  namespace). This app only renders the showcase and checks the servers; MCP traffic never goes
  through it, so it is not in the path of failures or latency.
- The catalog is **embedded** (`servers.json`): adding a server is a release with a CHANGELOG
  line, which is also the public release notes.
- A server that does not work behind a path prefix (SSE transport with absolute `/messages`,
  OAuth metadata at the root, pages with absolute links) gets its own host, ideally
  `<slug>.mcp.bolha.io`.

## Consequences

- A new server is one HTTPRoute, one rate-limit line and one catalog entry: no DNS or
  certificate.
- One BunkerWeb policy for the host: CRS and bad-behavior are off for all servers (MCP bodies
  carry code and markup; clients probe `GET /mcp`). A server needing the CRS has to be its own
  host. Rate limits are per path.
- One origin for every server: fine while none sets cookies or serves pages; revisit when one does.
- A ban (CrowdSec, rate limit) on an IP cuts it from every server at once.

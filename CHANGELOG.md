# Changelog

All notable changes to mcp. Versions follow [SemVer](https://semver.org/); images are
published as `registry.gutocarvalho.net/images/mcp:<version>-<build>`.

## 0.3.0 — 2026-12-22

- `/livez` and `/readyz`, for Kubernetes: the first says the process answers, the second that it can take requests (it is not stopping). `/healthz` stays as it was.
- A stop or an update no longer cuts the requests in progress.
- `/metrics` for Prometheus, on a port of its own: `MCP_METRICS_LISTEN` (e.g. `:9090`), off by default.
- The log is one JSON object per line, plain text on a terminal.

## 0.2.0 — 2026-11-09

- New server: **LibreTranslate** at `mcp.bolha.io/libretranslate/mcp`, machine translation (translate, detect, languages) through the bolha's LibreTranslate, with the same tools as the official LibreTranslate MCP.

## 0.1.1 — 2026-11-09

- The bolha menu (the floating "● bolha" button) now works on the page: its script and menu come from this same site.

## 0.1.0 — 2026-11-09

- First version of mcp.bolha.io, the showcase of the bolha's open MCP servers, in Portuguese and English.
- First server: draw.io (`jgraph/drawio-mcp`) at `mcp.bolha.io/drawio/mcp`, with its tools, how to add it to Claude Code, Claude.ai, ChatGPT and other clients, privacy and origin.
- Live status of each server: an MCP `initialize` from inside the cluster every minute (`MCP_CHECK_EVERY`), shown as up/down with the server's version.
- `/servers.json`: the catalog with endpoints and status, for programs.

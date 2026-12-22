# FaultScope

**Find signals. Understand incidents.**

FaultScope is a Go-based log analysis and incident investigation toolkit.

The project aims to provide a CLI for analyzing NGINX access logs, an interactive TUI dashboard for exploring results, and MCP integration that allows AI agents to interact with log analysis capabilities.

## Planned Features

- [x] NGINX Combined Log Format parsing
- [x] Local files, glob patterns, and HTTP sources
- [x] Date-based filtering
- [x] Request statistics and response size percentiles
- [x] JSON and Markdown reports
- [ ] Interactive TUI dashboard
- [ ] MCP server integration
- [x] Unit, integration, and end-to-end tests

## CLI Flags

| Flag | Required | Default | Description |
|---|---|---|---|
| `--path`, `-p` | Yes | — | Input `.log`/`.txt` file, glob pattern, or HTTP(S) URL |
| `--format`, `-f` | No | `markdown` | Report format: `json` (`.json`) or `markdown` (`.md`) |
| `--output`, `-o` | Yes | — | Destination report path (existing files are not overwritten) |
| `--from` | No | — | Inclusive start date (`YYYY-MM-DD`) |
| `--to` | No | — | Inclusive end date (`YYYY-MM-DD`) |

Exit codes: `0` — success, `1` — unexpected internal error, `2` — invalid CLI usage or expected source error.

## Testing

Run the full quality check, including formatting, `go vet`, `golangci-lint`, and race-enabled tests:

```sh
make check
```

Individual targets are available for `make test`, `make test-race`, `make vet`, `make lint`, and `make fmt-check`. End-to-end tests build and execute the real CLI in `e2e/`.

## Tech Stack

- **Language:** Go
- **TUI:** Bubble Tea
- **Testing:** Go testing, httptest, race detector
- **Integration:** Model Context Protocol (MCP)

## Status

Work in progress.
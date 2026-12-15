# FaultScope

**Find signals. Understand incidents.**

FaultScope is a Go-based log analysis and incident investigation toolkit.

The project aims to provide a CLI for analyzing NGINX access logs, an interactive TUI dashboard for exploring results, and MCP integration that allows AI agents to interact with log analysis capabilities.

## Planned Features

- [ ] NGINX Combined Log Format parsing
- [ ] Local files, glob patterns, and HTTP sources
- [ ] Date-based filtering
- [ ] Request statistics and response size percentiles
- [ ] JSON and Markdown reports
- [ ] Interactive TUI dashboard
- [ ] MCP server integration
- [ ] Unit, integration, and end-to-end tests

## Tech Stack

- **Language:** Go
- **TUI:** Bubble Tea
- **Testing:** Go testing, httptest, race detector
- **Integration:** Model Context Protocol (MCP)

## Status

Work in progress.
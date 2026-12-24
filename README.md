<div align="center">

# FaultScope

**Find signals. Understand incidents.**

A Go-based NGINX access log analysis and incident investigation toolkit with streaming processing, deterministic statistics, JSON/Markdown reporting, and an interactive Bubble Tea v2 TUI dashboard.

<p>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27.5" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-22C55E?style=for-the-badge&logo=opensourceinitiative&logoColor=white" alt="MIT License" /></a>
  <a href="https://github.com/charmbracelet/bubbletea"><img src="https://img.shields.io/badge/Bubble%20Tea-v2-FF5F87?style=for-the-badge&logo=gnometerminal&logoColor=white" alt="Bubble Tea v2" /></a>
  <a href="https://github.com/charmbracelet/lipgloss"><img src="https://img.shields.io/badge/Lip%20Gloss-v2-A855F7?style=for-the-badge" alt="Lip Gloss v2" /></a>
</p>
<p>
  <a href="https://github.com/enott2912-beep/faultscope/actions/workflows/ci.yml"><img src="https://github.com/enott2912-beep/faultscope/actions/workflows/ci.yml/badge.svg" alt="CI status" /></a>
  <a href=".golangci.yml"><img src="https://img.shields.io/badge/golangci--lint-v2-4B32C3?style=for-the-badge&logo=go&logoColor=white" alt="golangci-lint v2" /></a>
  <a href="#testing--quality-checks"><img src="https://img.shields.io/badge/Tests-Race--Enabled-10B981?style=for-the-badge&logo=checkmarx&logoColor=white" alt="Race-enabled tests" /></a>
  <a href="#architecture"><img src="https://img.shields.io/badge/Core-Stdlib--Only-38BDF8?style=for-the-badge" alt="Core stdlib only" /></a>
  <a href="#mcp-integration"><img src="https://img.shields.io/badge/MCP-stdio-10B981?style=for-the-badge" alt="MCP stdio server" /></a>
</p>

<p>
  <a href="#features">Features</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#installation">Installation</a> •
  <a href="#usage">Usage</a> •
  <a href="#interactive-tui-dashboard">TUI Dashboard</a> •
  <a href="#example-logs--reports">Examples</a> •
  <a href="#design-decisions">Design Decisions</a> •
  <a href="#mcp-integration">MCP</a> •
  <a href="#testing--quality-checks">Testing</a>
</p>

</div>

---

## Features

- [x] **Streaming NGINX Combined Log Format parser** — line-by-line processing over `io.Reader` with zero `io.ReadAll` on log inputs.
- [x] **Multiple input sources** — local `.log`/`.txt` files, standard and recursive (`**`) glob patterns, and HTTP(S) URLs with request context and timeouts.
- [x] **Resilient malformed-record handling** — skips invalid lines, emits structured warnings (to `stderr` in CLI mode or a bounded collector in TUI mode), and keeps analyzing.
- [x] **Inclusive UTC date filtering** — supports `--from`, `--to`, both, or neither with `[from 00:00:00Z, to+1 00:00:00Z)` semantics.
- [x] **Deterministic statistics engine** — total requests, sorted HTTP status distribution, top 10 resources with lexicographical tie-breaking, overflow-safe `big.Int` mean rounded half-up to two decimals, max, and nearest-rank `p95`.
- [x] **Safe report generation** — JSON (`.json`) and Markdown (`.md`) reports written with `O_CREATE | O_EXCL | O_WRONLY` so existing files are never overwritten.
- [x] **Interactive TUI dashboard** — Bubble Tea v2 + Lip Gloss v2 terminal UI with 5 navigable sections, color-coded status bars, scrollable tables, and responsive layouts.
- [x] **Comprehensive test suite** — unit, integration, streaming, race-enabled, fuzz, benchmark, and real-binary end-to-end tests, plus a GitHub Actions CI workflow.
- [x] **MCP server integration** — stdio Model Context Protocol server exposing log analysis tools to AI agents with path sandboxing, source-size limits, canonical single-open file handling, and deny-by-default HTTP(S) access guarded against SSRF.

---

## Architecture

Presentation layers (`cmd/faultscope`, `internal/tui`, and the `internal/mcp` adapter) depend inward on application orchestration and core logic. The **`internal/tui` package has zero imports from any other `internal/*` package**, and all core packages remain **100% Go standard library** (the MCP Go SDK is isolated to `internal/mcp`).

```mermaid
flowchart TB
    subgraph Entry["Entrypoint"]
        CMD["cmd/faultscope"]
    end

    subgraph Adapters["Presentation Adapters"]
        TUI["internal/tui (Bubble Tea v2 + Lip Gloss v2)"]
        MCP["internal/mcp (MCP Go SDK, stdio)"]
    end

    subgraph AppLayer["Application Orchestration"]
        APP["internal/app"]
        WARN["warningCollector (bounded io.Writer)"]
    end

    subgraph Core["Core Packages (Go Standard Library Only)"]
        CFG["internal/config"]
        SRC["internal/source"]
        PRS["internal/parser"]
        FLT["internal/filter"]
        STS["internal/stats"]
        RPT["internal/report"]
    end

    CMD --> APP
    APP --> WARN
    APP --> TUI
    MCP --> APP
    APP --> CFG
    APP --> SRC
    APP --> PRS
    APP --> FLT
    APP --> STS
    APP --> RPT
    STS --> PRS
    RPT --> CFG
    RPT --> STS
```

### Streaming Data Processing Pipeline

```mermaid
flowchart LR
    ARGS["CLI Args"] --> CFG["Config Parse & Validate"]
    CFG --> SRC["Source Resolver (file / glob / HTTP)"]
    SRC --> RDR["io.Reader Streams"]
    RDR --> PRS["NGINX Combined Parser"]
    PRS -- "malformed line" --> WRN["stderr / warningCollector"]
    PRS -- "LogRecord" --> FLT["UTC Date Filter (inclusive)"]
    FLT -- "matched" --> STS["Stats Aggregator (big.Int mean + nearest-rank p95)"]
    STS --> MODE{"--tui?"}
    MODE -- "No" --> RPT["Render JSON / Markdown"]
    RPT --> OUT["Safe Write (O_CREATE | O_EXCL | O_WRONLY)"]
    MODE -- "Yes (optional --output)" --> OPT["Write Report if Requested"]
    OPT --> DASH["Bubble Tea v2 Dashboard"]
```

### Execution Flow (CLI & TUI Modes)

```mermaid
sequenceDiagram
    actor User
    participant Main as cmd/faultscope
    participant App as internal/app
    participant Core as source / parser / filter / stats
    participant Report as internal/report
    participant TUI as internal/tui (Bubble Tea v2)

    User->>Main: faultscope -p source [flags]
    Main->>App: Run(ctx, args, stdout, stderr)
    App->>App: ParseArgs & Validate(cfg)

    alt CLI Report Mode
        App->>Core: Analyze(ctx, cfg, stderr)
        Core-->>App: AnalysisResult (warnings sent to stderr)
        App->>Report: Render & WriteFile (O_EXCL)
        Report-->>Main: Exit 0 / 1 / 2
    else Interactive TUI Mode (--tui)
        App->>Core: Analyze(ctx, cfg, warningCollector)
        Core-->>App: AnalysisResult + bounded WarningSummary
        opt --output provided
            App->>Report: Render & WriteFile (O_EXCL)
        end
        App->>TUI: Run(ctx, tui.Data)
        loop Elm Architecture Event Loop
            TUI->>TUI: Update(WindowSizeMsg / KeyPressMsg)
            TUI-->>User: View() (AltScreen dashboard)
        end
        TUI-->>Main: Exit 0 (or 1 on error)
    end
```

### Development Roadmap

```mermaid
flowchart LR
    D1["Day 1: Foundation & CLI ✓"] --> D2["Day 2: Sources ✓"]
    D2 --> D3["Day 3: Parser ✓"]
    D3 --> D4["Day 4: Filter & Stats ✓"]
    D4 --> D5["Day 5: Reports & Exit Codes ✓"]
    D5 --> D6["Day 6: QA & E2E Tests ✓"]
    D6 --> D7["Day 7: TUI & Docs ✓"]
    D7 --> MCP["Extension: MCP Server ✓"]
```

---

## Installation

### Requirements

- Go `1.27.5` (matching `go.mod`)
- GNU `make` (optional, for convenience targets)

### Build from source

```sh
git clone https://github.com/enott2912-beep/faultscope.git
cd faultscope
make build
```

The compiled binary is placed at `bin/faultscope`. Alternatively, install directly with Go:

```sh
go install github.com/enott2912-beep/faultscope/cmd/faultscope@latest
```

---

## Usage

### CLI Flags

| Flag | Short | Required | Default | Description |
|---|---|---|---|---|
| `--path` | `-p` | Yes | — | Local `.log`/`.txt` file, glob pattern (supports `**`), or HTTP(S) URL |
| `--format` | `-f` | No | `markdown` | Report format: `json` (`.json`) or `markdown` (`.md`) |
| `--output` | `-o` | Yes (unless `--tui`) | — | Output report path; extension must match `--format`, existing files are never overwritten |
| `--from` | — | No | — | Inclusive UTC start date (`YYYY-MM-DD`) |
| `--to` | — | No | — | Inclusive UTC end date (`YYYY-MM-DD`) |
| `--tui` | — | No | `false` | Launch interactive Bubble Tea v2 dashboard (`--output` becomes optional) |
| `--help` | `-h` | No | `false` | Show CLI usage information |

### Exit Codes

| Code | Meaning |
|---:|---|
| `0` | Success (or `--help`) |
| `1` | Unexpected internal error (including canceled context or TUI runtime error) |
| `2` | Invalid CLI arguments, validation failure, existing output file, or expected source error (missing file, empty glob, HTTP 4xx/5xx, etc.) |

### Common Commands

```sh
# Analyze a local log file and write a Markdown report (default format)
./bin/faultscope -p testdata/sample.log -o report.md

# Generate a JSON report with inclusive UTC date boundaries
./bin/faultscope --path testdata/sample.log --format json --output report.json --from 2025-03-01 --to 2025-03-09

# Expand a standard or recursive glob pattern (matches .log and .txt only)
./bin/faultscope -p "logs/**/*.log" -f json -o combined.json

# Stream logs directly from an HTTP(S) URL (30s default timeout)
./bin/faultscope -p https://example.com/nginx/access.log -o remote.md

# Launch the interactive TUI dashboard
./bin/faultscope --tui -p testdata/sample.log

# Save a report AND open the interactive TUI dashboard from the same analysis pass
./bin/faultscope --tui -p testdata/sample.log -f json -o report.json --from 2025-03-01 --to 2025-03-09

# Start the MCP server over stdio (for AI agents)
./bin/faultscope mcp --allow-root .
```

## MCP Integration

FaultScope ships a Model Context Protocol server over stdio:

```sh
./bin/faultscope mcp --allow-root . [--timeout 60s] [--max-source-bytes 104857600] \
  [--allow-http] [--allow-private-hosts]
```

- Local file and glob sources are restricted to `--allow-root` directories (default: current working directory); `..` traversal, out-of-root globs, and symlink escapes are rejected.
- Local sources are resolved and checked **once**; the verified canonical path is then opened with `O_NOFOLLOW` (on Unix) so a path swapped between resolution and read cannot escape the allowed root.
- **HTTP(S) sources are disabled by default in MCP mode.** `--allow-http` enables them only for public addresses. `--allow-private-hosts` additionally permits loopback/private-network hosts (useful for local tests) and requires `--allow-http`; link-local/metadata addresses (for example `169.254.169.254`) remain blocked in every mode.
- The guarded HTTP client checks the actual IP being dialed after DNS resolution (defending against DNS rebinding), ignores environment proxies, and limits redirects to 5 hops over `http`/`https`.
- `--timeout` bounds each tool call, and `--max-source-bytes` caps bytes read per source.
- All tools are read-only and reuse the same `app.Analyze` pipeline as the CLI and TUI; malformed lines are reported as bounded warnings, not failures.

| Tool | Purpose |
|---|---|
| `analyze_logs` | Analyze file/glob/HTTP(S) sources; returns sources, date filters, total requests, response-size stats, top resources, status codes, and warnings |
| `get_top_resources` | Return top resources with configurable `limit` (1–100) and deterministic tie-breaking |
| `analyze_status_codes` | Return exact HTTP code counts and grouped `1xx`–`5xx` class totals |
| `inspect_log_sources` | Resolve a file, glob, or URL into concrete sources and validate access without reading logs |
| `render_report` | Render a JSON or Markdown report as text without writing files |

Example MCP client configuration:

```json
{
  "mcpServers": {
    "faultscope": {
      "command": "/absolute/path/to/faultscope",
      "args": ["mcp", "--allow-root", "/absolute/path/to/logs"]
    },
    "faultscope-remote-logs": {
      "command": "/absolute/path/to/faultscope",
      "args": ["mcp", "--allow-root", "/absolute/path/to/logs", "--allow-http"]
    }
  }
}
```

Example tool arguments:

```json
{
  "path": "testdata/sample.log",
  "from": "2025-03-01",
  "to": "2025-03-09",
  "top_n": 5
}
```

---

## Interactive TUI Dashboard

Launch with `--tui`. All screenshots below are vector SVG renders captured directly from the real Bubble Tea v2 `View()` output on [`testdata/sample.log`](testdata/sample.log).

### Overview & Status Codes

| Overview (`1`) | Status Codes (`2`) |
|---|---|
| ![FaultScope TUI Overview](docs/images/tui-overview.svg) | ![FaultScope TUI Status Codes](docs/images/tui-status-codes.svg) |

### Top Resources & Response Sizes

| Top Resources (`3`) | Response Sizes (`4`) |
|---|---|
| ![FaultScope TUI Top Resources](docs/images/tui-resources.svg) | ![FaultScope TUI Response Sizes](docs/images/tui-response-sizes.svg) |

### Dashboard Sections

| Tab | Section | Contents |
|---|---|---|
| `1` | **Overview** | KPI cards (Total Requests, Avg/Max/P95 size), HTTP status class bars (`2xx`–`5xx`), top 5 resources preview, source & warning counters |
| `2` | **Status Codes** | Full sorted HTTP response code table with class, count, share percentage, and color-coded distribution bar |
| `3` | **Top Resources** | Top 10 requested paths with rank, count, share, relative bar, and a bottom bar showing the full untruncated selected path |
| `4` | **Response Sizes** | Exact and human-readable IEC cards (`Average`, `P95`, `Max`), comparative scale bars vs. Max, and nearest-rank methodology note |
| `5` | **Sources** | Resolved local/glob/HTTP source paths plus bounded malformed-record warnings (up to 100 retained samples with total count) |

### Keybindings

| Key | Action |
|---|---|
| `tab` / `→` / `l` | Next section |
| `shift+tab` / `←` / `h` | Previous section |
| `1` – `5` | Jump directly to a section |
| `↑` / `k`, `↓` / `j` | Move cursor / scroll rows |
| `g` / `home`, `G` / `end` | Jump to top / bottom of current list |
| `?` / `esc` | Toggle / close keyboard shortcuts overlay |
| `q` / `ctrl+c` | Quit dashboard |

---

## Example Logs & Reports

### Input Log ([`testdata/sample.log`](testdata/sample.log))

```text
93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api/v1/health HTTP/1.1" 200 42 "-" "curl/8.4.0"
93.180.71.3 - - [02/Mar/2025:09:12:10 +0000] "GET /downloads/product_1 HTTP/1.1" 304 0 "-" "Debian APT-HTTP/1.3"
217.168.17.5 - - [03/Mar/2025:11:20:45 +0000] "POST /api/v1/orders HTTP/1.1" 201 512 "-" "Mozilla/5.0"
80.91.33.133 - - [05/Mar/2025:14:35:01 +0000] "GET /downloads/product_2 HTTP/1.1" 404 318 "-" "Mozilla/5.0"
173.255.199.22 - - [07/Mar/2025:18:50:19 +0000] "POST /api/v1/payments HTTP/1.1" 500 128 "-" "Go-http-client/1.1"
173.255.199.22 - - [09/Mar/2025:22:04:55 +0000] "GET /api/v1/orders/42 HTTP/1.1" 200 1024 "-" "Mozilla/5.0"
```

<details>
<summary><b>Generated JSON Report</b> (<code>./bin/faultscope -p testdata/sample.log -f json -o sample.json</code>)</summary>

```json
{
  "files": [
    "testdata/sample.log"
  ],
  "totalRequestsCount": 6,
  "responseSizeInBytes": {
    "average": 337.33,
    "max": 1024,
    "p95": 1024
  },
  "resources": [
    {
      "resource": "/api/v1/health",
      "count": 1
    },
    {
      "resource": "/api/v1/orders",
      "count": 1
    },
    {
      "resource": "/api/v1/orders/42",
      "count": 1
    },
    {
      "resource": "/api/v1/payments",
      "count": 1
    },
    {
      "resource": "/downloads/product_1",
      "count": 1
    },
    {
      "resource": "/downloads/product_2",
      "count": 1
    }
  ],
  "responseCodes": [
    {
      "status": 200,
      "count": 2
    },
    {
      "status": 201,
      "count": 1
    },
    {
      "status": 304,
      "count": 1
    },
    {
      "status": 404,
      "count": 1
    },
    {
      "status": 500,
      "count": 1
    }
  ]
}
```

</details>

<details>
<summary><b>Generated Markdown Report</b> (<code>./bin/faultscope -p testdata/sample.log -f markdown -o sample.md</code>)</summary>

```markdown
# FaultScope Report

## Sources

- testdata/sample.log

## Summary

- Total requests: 6

## Response Size (bytes)

| Metric | Value |
|---|---:|
| Average | 337.33 |
| Max | 1024 |
| P95 | 1024.00 |

## Top Resources

| Resource | Requests |
|---|---:|
| /api/v1/health | 1 |
| /api/v1/orders | 1 |
| /api/v1/orders/42 | 1 |
| /api/v1/payments | 1 |
| /downloads/product_1 | 1 |
| /downloads/product_2 | 1 |

## Response Codes

| Status | Count |
|---|---:|
| 200 | 2 |
| 201 | 1 |
| 304 | 1 |
| 404 | 1 |
| 500 | 1 |
```

</details>

---

## Design Decisions

| Decision | Choice | Rationale |
|---|---|---|
| **Streaming I/O** | `io.Reader` + `bufio.Reader.ReadString('\n')` | Avoids `io.ReadAll` and supports arbitrarily long lines: the parser never holds the whole log in memory, only the current line and aggregated state (see Memory & Performance) |
| **Date boundaries** | Inclusive UTC range `[from 00:00:00Z, to+1 00:00:00Z)` | Handles timestamps with timezone offsets unambiguously and makes single-day queries (`--from D --to D`) exact |
| **Mean rounding** | `big.Int` cumulative sum; integer half-up rounding to two decimals via `(total*200 + count) / (2*count)` | Summing sizes never overflows and rounding is exact for the two-decimal output, without a rational-number detour |
| **P95 accuracy & memory model** | Nearest-rank `p95` on all matched response sizes; sizes are retained in memory (one `int64` per matched record) | Makes `p95` exact; memory cost is O(M) for M matched records (see Memory & Performance) — the parser itself stays streaming |
| **Determinism** | Explicit sorting + lexicographical resource tie-breaking | Guarantees byte-identical JSON and Markdown output across runs regardless of Go map iteration order |
| **Safe report writes** | `os.OpenFile(..., O_CREATE\|O_EXCL\|O_WRONLY, 0o644)` | Prevents overwriting existing reports and removes partial files on write/close failure |
| **TUI decoupling** | `internal/tui` defines its own DTOs and imports zero other `internal/*` packages | Keeps presentation fully independent from parsing, filtering, source resolution, and aggregation |
| **Alt-screen safety** | Bounded `warningCollector` (max 100 retained samples) in `--tui` mode | Prevents malformed-record warnings from corrupting terminal output while capping memory on noisy logs |
| **Minimal dependencies** | Third-party deps (`bubbletea/v2`, `lipgloss/v2`) isolated to `internal/tui` | Core CLI pipeline stays 100% Go standard library |
| **Predictable exit codes** | `0` ok · `1` internal · `2` usage/source error | Script- and CI-friendly contract verified by real-binary E2E tests; errors carry a usage classification (`internal/exitcode`) instead of a central sentinel list |
| **MCP isolation & safety** | `internal/mcp` adapter + MCP Go SDK; stdio only; read-only tools | Keeps AI integration out of core packages; enforces allowed roots, canonical single-open file access, deny-by-default guarded HTTP(S), source-size caps, and per-call timeouts |
| **No check-then-open race** | `app.AnalyzeSources` consumes already resolved sources; MCP policy returns canonical sources opened with `O_NOFOLLOW` | The policy check applies to the exact path that is opened, with no second resolution in the analyzer |

---

## Memory & Performance

The parser is streaming, but exact statistics are not constant-memory:

- **Parser / filtering:** O(1) state plus the current line — `bufio.Reader.ReadString('\n')` never calls `io.ReadAll`.
- **Statistics:** `stats.Aggregator` keeps one `int64` per matched record for the exact nearest-rank `p95` (about 8 bytes per matched request plus slice capacity), and maps keyed by unique resource and status code. Memory grows linearly with the number of matched records; the result step clones and sorts those sizes (O(M log M) time, a temporary O(M) buffer).
- **Warnings:** bounded to 100 retained samples (`WarningCollector`); only counters grow.
- **Source size caps:** `--max-source-bytes` exists only in MCP mode. The CLI processes inputs of any size and therefore memory scales with the matched record count.

Reference numbers on an Apple silicon laptop (`make bench`, Go 1.27.5):

| Benchmark | Result |
|---|---|
| `BenchmarkParseLine` | ~1.5 µs/op, 304 B, 3 allocs |
| `BenchmarkParseContext` (10k lines) | ~62 MB/s |
| `BenchmarkAggregatorAdd` (batch of 1k) | ~39 ns/record |
| `BenchmarkAggregatorResult` (10k records) | ~0.22 ms/op, 83 KB, 9 allocs |
| `BenchmarkAnalyzeStream` (20k lines) | ~60 MB/s end-to-end |

---

## Testing & Quality Checks

Run the complete verification suite (`gofmt`, `go vet`, `golangci-lint`, and `go test -race ./...`):

```sh
make check
```

| Target | Command | Description |
|---|---|---|
| `make build` | `go build -o bin/faultscope ./cmd/faultscope` | Build CLI/TUI binary |
| `make fmt-check` | `gofmt -l .` | Verify formatting |
| `make vet` | `go vet ./...` | Static checks |
| `make lint` | `go tool golangci-lint run` | Linting configured in `.golangci.yml` |
| `make test` | `go test ./...` | Run unit, integration, and E2E tests |
| `make test-race` | `go test -race ./...` | Run all tests with race detector |
| `make test-cover` | `go test -coverprofile=coverage.out ./...` | Per-package coverage and total |
| `make fuzz` | `go test -fuzz=FuzzParseLine -fuzztime=30s ./internal/parser` | Fuzz the line parser for panics and invariant violations |
| `make bench` | `go test -run=^$ -bench=. -benchmem ./internal/parser ./internal/stats ./internal/app` | Parser, aggregator, and end-to-end stream benchmarks |
| `make check` | `fmt-check vet lint test-race` | Full quality gate |

GitHub Actions runs `.github/workflows/ci.yml` on every push and pull request: formatting, `go vet`, `golangci-lint`, race-enabled tests, coverage summary, build, and a short `FuzzParseLine` smoke run.

End-to-end tests in [`e2e/cli_test.go`](e2e/cli_test.go) compile and execute the real binary via `os/exec` to verify exit codes, warning streams, HTTP 404/interrupt handling, report validity, non-overwrite protection, and `--tui` validation rules. [`e2e/mcp_test.go`](e2e/mcp_test.go) starts the real `faultscope mcp` stdio server and exercises MCP tool calls, path and HTTP restrictions, and help/usage errors through the official SDK client. `FuzzParseLine` checks that arbitrary input never panics, malformed lines only return `ErrMalformedRecord`, and any accepted line round-trips through the Combined Log Format.

---

## Project Structure

```text
faultscope/
├── cmd/
│   └── faultscope/
│       └── main.go              # Signal handling & CLI entrypoint
├── internal/
│   ├── app/                     # Orchestration, exit codes, warningCollector, benchmarks
│   ├── config/                  # Flag parsing & configuration validation
│   ├── exitcode/                # Usage-error classification (exit code 2)
│   ├── source/                  # Local file, glob (**), and HTTP(S) readers; no-follow opens
│   ├── parser/                  # Streaming NGINX Combined Log Format parser, fuzz & benchmarks
│   ├── filter/                  # Inclusive UTC date-range filter
│   ├── stats/                   # Deterministic stats, big.Int mean, nearest-rank p95, benchmarks
│   ├── report/                  # JSON/Markdown renderers & atomic O_EXCL writer
│   ├── tui/                     # Decoupled Bubble Tea v2 + Lip Gloss v2 dashboard
│   └── mcp/                     # stdio MCP server, tool handlers, path policy, HTTP guard
├── e2e/
│   ├── cli_test.go              # Real-binary end-to-end tests
│   └── mcp_test.go              # Real-binary MCP stdio end-to-end tests
├── .github/
│   └── workflows/ci.yml         # Format, vet, lint, race tests, coverage, build, fuzz
├── docs/
│   └── images/                  # Real SVG terminal previews for the TUI dashboard
├── testdata/
│   └── sample.log               # Sample NGINX access log fixture
├── .golangci.yml                # golangci-lint v2 configuration
├── Makefile                     # Build, lint, test, fuzz, and benchmark targets
├── PLAN.md                      # 7-day development roadmap & architecture notes
└── README.md
```

---

## MCP Security Notes

- Local sources (files and globs) must resolve inside an allowed root; `..` traversal, out-of-root globs, and symlinks pointing outside roots are rejected with tool errors.
- Resolution happens once per tool call: the policy returns canonical sources opened with `O_NOFOLLOW` on Unix, and `app.AnalyzeSources` does not resolve them again, closing the check-then-open (TOCTOU) gap.
- HTTP(S) sources are **denied by default** in MCP mode. `--allow-http` permits only public addresses; `--allow-private-hosts` (requires `--allow-http`) additionally permits loopback/private hosts. Link-local/metadata ranges such as `169.254.169.254`, CGNAT, multicast, and reserved ranges are always rejected.
- The guarded HTTP client validates the actual dialed IP after DNS resolution (blocking DNS rebinding), disables environment proxies, and limits redirects to 5 hops over `http`/`https`; a redirect to a metadata/private address is rejected at dial time.
- Timeouts and per-source byte limits still apply to every call.
- The server never writes reports or modifies files; use the CLI for `O_CREATE | O_EXCL` report files.
- Protocol traffic uses `stdout`; diagnostics go to `stderr`, so MCP clients can parse the stream safely.

---

## License

MIT — see [LICENSE](LICENSE).

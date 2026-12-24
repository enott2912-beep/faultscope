package mcp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/enott2912-beep/faultscope/internal/app"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverInstructions = `FaultScope analyzes NGINX combined access logs. ` +
	`Use analyze_logs for a complete structured summary, get_top_resources for resource rankings, ` +
	`analyze_status_codes for HTTP status distributions, inspect_log_sources to resolve file/glob/HTTP sources, ` +
	`and render_report to produce a JSON or Markdown report without writing files. ` +
	`Local paths must stay inside the configured allowed roots.`

func NewServer(cfg Config) (*sdk.Server, error) {
	policy, err := newPathPolicy(cfg.AllowedRoots, cfg.AllowHTTP, cfg.AllowPrivateHosts)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxSourceBytes := cfg.MaxSourceBytes
	if maxSourceBytes <= 0 {
		maxSourceBytes = defaultMaxSourceBytes
	}

	svc := &service{
		policy:         policy,
		timeout:        timeout,
		maxSourceBytes: maxSourceBytes,
	}

	server := sdk.NewServer(&sdk.Implementation{
		Name:        "faultscope",
		Title:       "FaultScope",
		Description: "NGINX access log analysis and incident investigation toolkit",
		Version:     serverVersion,
	}, &sdk.ServerOptions{
		Instructions: serverInstructions,
	})

	readOnly := &sdk.ToolAnnotations{
		Title:          "Analyze NGINX access logs",
		ReadOnlyHint:   true,
		IdempotentHint: true,
	}

	sdk.AddTool(server, &sdk.Tool{
		Name:        "analyze_logs",
		Description: "Analyze NGINX combined access logs from a file, glob pattern, or HTTP(S) URL and return total requests, response size statistics, top resources, HTTP status codes, and warnings.",
		Annotations: readOnly,
	}, svc.handleAnalyzeLogs)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_top_resources",
		Description: "Return the most requested resources from NGINX access logs with deterministic ordering and tie-breaking.",
		Annotations: readOnly,
	}, svc.handleGetTopResources)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "analyze_status_codes",
		Description: "Return the HTTP response code distribution and 1xx-5xx class totals for NGINX access logs.",
		Annotations: readOnly,
	}, svc.handleAnalyzeStatusCodes)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "inspect_log_sources",
		Description: "Resolve a local file, glob pattern, or HTTP(S) URL into concrete sources and validate access without reading log contents.",
		Annotations: readOnly,
	}, svc.handleInspectLogSources)

	sdk.AddTool(server, &sdk.Tool{
		Name:        "render_report",
		Description: "Analyze NGINX access logs and render a JSON or Markdown FaultScope report as text without writing any files.",
		Annotations: readOnly,
	}, svc.handleRenderReport)

	return server, nil
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	cfg, err := ParseArgs(args, stdout)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return app.ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "invalid MCP arguments: %v\n", err)
		return app.ExitUsageError
	}

	server, err := NewServer(cfg)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "invalid MCP configuration: %v\n", err)
		return app.ExitUsageError
	}

	if err := server.Run(ctx, &sdk.StdioTransport{}); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return app.ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "MCP server error: %v\n", err)
		return app.ExitInternalError
	}

	return app.ExitOK
}

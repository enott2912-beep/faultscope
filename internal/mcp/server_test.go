package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/mcp"
	"github.com/enott2912-beep/faultscope/internal/report"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const validLine = `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.1" 200 42 "-" "curl/8.4.0"`

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

func connectTestServer(t *testing.T, cfg mcp.Config) *sdk.ClientSession {
	t.Helper()

	server, err := mcp.NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}

	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	ctx := context.Background()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := sdk.NewClient(&sdk.Implementation{
		Name:    "faultscope-tests",
		Version: "1.0.0",
	}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	return clientSession
}

func callTool[T any](
	t *testing.T,
	client *sdk.ClientSession,
	name string,
	args map[string]any,
) (T, *sdk.CallToolResult) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res, err := client.CallTool(ctx, &sdk.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%q) protocol error: %v", name, err)
	}

	var out T
	if !res.IsError {
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content for %q: %v", name, err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("unmarshal structured content for %q: %v\n%s", name, err, raw)
		}
	}
	return out, res
}

func resultText(res *sdk.CallToolResult) string {
	var buf strings.Builder
	for _, content := range res.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			buf.WriteString(text.Text)
		}
	}
	return buf.String()
}

func TestServerListsTools(t *testing.T) {
	t.Parallel()

	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{repoRoot(t)}})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	list, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}

	want := []string{
		"analyze_logs",
		"get_top_resources",
		"analyze_status_codes",
		"inspect_log_sources",
		"render_report",
	}
	got := make(map[string]*sdk.Tool, len(list.Tools))
	for _, tool := range list.Tools {
		got[tool.Name] = tool
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("tool %q has empty description", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %q has nil input schema", tool.Name)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %q is missing readOnlyHint", tool.Name)
		}
	}
	for _, name := range want {
		if _, ok := got[name]; !ok {
			t.Errorf("missing tool %q in %v", name, toolNames(list.Tools))
		}
	}
	if len(list.Tools) != len(want) {
		t.Errorf("tool count = %d, want %d (%v)", len(list.Tools), len(want), toolNames(list.Tools))
	}
}

func toolNames(tools []*sdk.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestAnalyzeLogsSample(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	sample := filepath.Join(root, "testdata", "sample.log")
	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{root}})

	out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
		"path": sample,
	})
	if res.IsError {
		t.Fatalf("analyze_logs returned tool error: %s", resultText(res))
	}
	if out.TotalRequestsCount != 6 {
		t.Errorf("TotalRequestsCount = %d, want 6", out.TotalRequestsCount)
	}
	if len(out.Sources) != 1 || out.Sources[0] != sample {
		t.Errorf("Sources = %v, want [%s]", out.Sources, sample)
	}
	wantSize := report.ResponseSize{Average: 337.33, Max: 1024, P95: 1024}
	if out.ResponseSizeInBytes != wantSize {
		t.Errorf("ResponseSizeInBytes = %+v, want %+v", out.ResponseSizeInBytes, wantSize)
	}
	if len(out.Resources) != 6 {
		t.Errorf("len(Resources) = %d, want 6", len(out.Resources))
	}
	wantResources := []report.ResourceStat{
		{Resource: "/api/v1/health", Count: 1},
		{Resource: "/api/v1/orders", Count: 1},
		{Resource: "/api/v1/orders/42", Count: 1},
		{Resource: "/api/v1/payments", Count: 1},
		{Resource: "/downloads/product_1", Count: 1},
		{Resource: "/downloads/product_2", Count: 1},
	}
	for i, want := range wantResources {
		if i >= len(out.Resources) || out.Resources[i] != want {
			t.Fatalf("Resources[%d] = %+v, want %+v (all: %+v)", i, out.Resources[i], want, out.Resources)
		}
	}
	wantCodes := []report.ResponseCode{
		{Status: 200, Count: 2},
		{Status: 201, Count: 1},
		{Status: 304, Count: 1},
		{Status: 404, Count: 1},
		{Status: 500, Count: 1},
	}
	if len(out.ResponseCodes) != len(wantCodes) {
		t.Fatalf("ResponseCodes = %+v, want %+v", out.ResponseCodes, wantCodes)
	}
	for i, want := range wantCodes {
		if out.ResponseCodes[i] != want {
			t.Errorf("ResponseCodes[%d] = %+v, want %+v", i, out.ResponseCodes[i], want)
		}
	}
	if out.Warnings.Total != 0 || len(out.Warnings.Samples) != 0 || out.Warnings.Truncated {
		t.Errorf("Warnings = %+v, want empty summary", out.Warnings)
	}
}

func TestAnalyzeLogsDateFilterAndTopN(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	sample := filepath.Join(root, "testdata", "sample.log")
	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{root}})

	out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
		"path":  sample,
		"from":  "2025-03-02",
		"to":    "2025-03-03",
		"top_n": 1,
	})
	if res.IsError {
		t.Fatalf("analyze_logs returned tool error: %s", resultText(res))
	}
	if out.TotalRequestsCount != 2 {
		t.Errorf("TotalRequestsCount = %d, want 2", out.TotalRequestsCount)
	}
	if out.From != "2025-03-02" || out.To != "2025-03-03" {
		t.Errorf("From/To = %q/%q, want 2025-03-02/2025-03-03", out.From, out.To)
	}
	if len(out.Resources) != 1 || out.Resources[0].Resource != "/api/v1/orders" {
		t.Errorf("Resources = %+v, want [/api/v1/orders]", out.Resources)
	}
}

func TestGetTopResources(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	sample := filepath.Join(root, "testdata", "sample.log")
	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{root}})

	out, res := callTool[mcp.TopResourcesOutput](t, client, "get_top_resources", map[string]any{
		"path":  sample,
		"limit": 2,
	})
	if res.IsError {
		t.Fatalf("get_top_resources returned tool error: %s", resultText(res))
	}
	if out.TotalRequestsCount != 6 {
		t.Errorf("TotalRequestsCount = %d, want 6", out.TotalRequestsCount)
	}
	want := []report.ResourceStat{
		{Resource: "/api/v1/health", Count: 1},
		{Resource: "/api/v1/orders", Count: 1},
	}
	if len(out.Resources) != len(want) {
		t.Fatalf("Resources = %+v, want %+v", out.Resources, want)
	}
	for i := range want {
		if out.Resources[i] != want[i] {
			t.Errorf("Resources[%d] = %+v, want %+v", i, out.Resources[i], want[i])
		}
	}
}

func TestAnalyzeStatusCodes(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	sample := filepath.Join(root, "testdata", "sample.log")
	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{root}})

	out, res := callTool[mcp.AnalyzeStatusCodesOutput](t, client, "analyze_status_codes", map[string]any{
		"path": sample,
	})
	if res.IsError {
		t.Fatalf("analyze_status_codes returned tool error: %s", resultText(res))
	}
	wantClasses := []mcp.StatusClassCount{
		{Class: "1xx", Count: 0},
		{Class: "2xx", Count: 3},
		{Class: "3xx", Count: 1},
		{Class: "4xx", Count: 1},
		{Class: "5xx", Count: 1},
	}
	if len(out.Classes) != len(wantClasses) {
		t.Fatalf("Classes = %+v, want %+v", out.Classes, wantClasses)
	}
	for i := range wantClasses {
		if out.Classes[i] != wantClasses[i] {
			t.Errorf("Classes[%d] = %+v, want %+v", i, out.Classes[i], wantClasses[i])
		}
	}
}

func TestInspectLogSourcesAndRenderReport(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logA := filepath.Join(tmpDir, "a.log")
	logB := filepath.Join(tmpDir, "b.txt")
	ignored := filepath.Join(tmpDir, "notes.md")
	for path, content := range map[string]string{
		logA:    validLine + "\n",
		logB:    validLine + "\n",
		ignored: "not a log\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{tmpDir}})

	inspectOut, res := callTool[mcp.InspectLogSourcesOutput](t, client, "inspect_log_sources", map[string]any{
		"path": filepath.Join(tmpDir, "*.log"),
	})
	if res.IsError {
		t.Fatalf("inspect_log_sources returned tool error: %s", resultText(res))
	}
	if inspectOut.Kind != "glob" || inspectOut.Count != 1 || len(inspectOut.Sources) != 1 {
		t.Fatalf("inspect output = %+v", inspectOut)
	}
	if inspectOut.Sources[0] != (mcp.SourceInfo{Name: logA, Type: "file"}) {
		t.Errorf("Sources[0] = %+v, want %s", inspectOut.Sources[0], logA)
	}

	httpClient := connectTestServer(t, mcp.Config{
		AllowedRoots: []string{tmpDir},
		AllowHTTP:    true,
	})
	httpOut, res := callTool[mcp.InspectLogSourcesOutput](t, httpClient, "inspect_log_sources", map[string]any{
		"path": "https://example.com/access.log",
	})
	if res.IsError {
		t.Fatalf("inspect_log_sources URL returned tool error: %s", resultText(res))
	}
	if httpOut.Kind != "http" || httpOut.Count != 1 || httpOut.Sources[0].Type != "http" {
		t.Errorf("inspect URL output = %+v", httpOut)
	}

	renderOut, res := callTool[mcp.RenderReportOutput](t, client, "render_report", map[string]any{
		"path":   logA,
		"format": "json",
	})
	if res.IsError {
		t.Fatalf("render_report JSON returned tool error: %s", resultText(res))
	}
	if renderOut.Format != "json" {
		t.Errorf("Format = %q, want json", renderOut.Format)
	}
	var data report.Data
	if err := json.Unmarshal([]byte(renderOut.Content), &data); err != nil {
		t.Fatalf("rendered JSON is invalid: %v\n%s", err, renderOut.Content)
	}
	if data.TotalRequestsCount != 1 {
		t.Errorf("rendered TotalRequestsCount = %d, want 1", data.TotalRequestsCount)
	}

	mdOut, res := callTool[mcp.RenderReportOutput](t, client, "render_report", map[string]any{
		"path": logA,
	})
	if res.IsError {
		t.Fatalf("render_report markdown returned tool error: %s", resultText(res))
	}
	if mdOut.Format != "markdown" || !strings.Contains(mdOut.Content, "# FaultScope Report") {
		t.Errorf("markdown output = %q", mdOut.Content)
	}
}

func TestAnalyzeLogsWarningsAndTruncation(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "noisy.log")
	lines := make([]string, 0, 106)
	for range 105 {
		lines = append(lines, "not a valid log line")
	}
	lines = append(lines, validLine)
	if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write noisy log: %v", err)
	}

	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{tmpDir}})
	out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
		"path": logPath,
	})
	if res.IsError {
		t.Fatalf("analyze_logs returned tool error: %s", resultText(res))
	}
	if out.TotalRequestsCount != 1 {
		t.Errorf("TotalRequestsCount = %d, want 1", out.TotalRequestsCount)
	}
	if out.Warnings.Total != 105 {
		t.Errorf("Warnings.Total = %d, want 105", out.Warnings.Total)
	}
	if len(out.Warnings.Samples) != 100 {
		t.Errorf("len(Warnings.Samples) = %d, want 100", len(out.Warnings.Samples))
	}
	if !out.Warnings.Truncated {
		t.Errorf("Warnings.Truncated = false, want true")
	}
}

func TestPathPolicyRestrictions(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	outsideDir := t.TempDir()
	rootLog := filepath.Join(rootDir, "inside.log")
	outsideLog := filepath.Join(outsideDir, "secret.log")
	for path, content := range map[string]string{
		rootLog:    validLine + "\n",
		outsideLog: validLine + "\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	linkPath := filepath.Join(rootDir, "link.log")
	if err := os.Symlink(outsideLog, linkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{rootDir}})

	tests := []struct {
		name     string
		tool     string
		args     map[string]any
		wantText string
	}{
		{
			name:     "absolute outside path",
			tool:     "analyze_logs",
			args:     map[string]any{"path": outsideLog},
			wantText: "outside allowed roots",
		},
		{
			name:     "parent traversal",
			tool:     "analyze_logs",
			args:     map[string]any{"path": filepath.Join(rootDir, "..", filepath.Base(outsideDir), "secret.log")},
			wantText: "outside allowed roots",
		},
		{
			name:     "glob outside root",
			tool:     "analyze_logs",
			args:     map[string]any{"path": filepath.Join(outsideDir, "*.log")},
			wantText: "outside allowed roots",
		},
		{
			name:     "symlink escaping root",
			tool:     "analyze_logs",
			args:     map[string]any{"path": linkPath},
			wantText: "outside allowed roots",
		},
		{
			name:     "inspect outside root",
			tool:     "inspect_log_sources",
			args:     map[string]any{"path": outsideLog},
			wantText: "outside allowed roots",
		},
		{
			name:     "unsupported scheme",
			tool:     "analyze_logs",
			args:     map[string]any{"path": "file:///etc/passwd"},
			wantText: "unsupported source scheme",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, res := callTool[map[string]any](t, client, tc.tool, tc.args)
			if !res.IsError {
				t.Fatalf("tool %q unexpectedly succeeded", tc.tool)
			}
			if text := resultText(res); !strings.Contains(text, tc.wantText) {
				t.Errorf("error text = %q, want substring %q", text, tc.wantText)
			}
		})
	}

	out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
		"path": rootLog,
	})
	if res.IsError {
		t.Fatalf("allowed path rejected: %s", resultText(res))
	}
	if out.TotalRequestsCount != 1 {
		t.Errorf("TotalRequestsCount = %d, want 1", out.TotalRequestsCount)
	}
}

func TestToolValidationErrors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	logPath := filepath.Join(root, "access.log")
	if err := os.WriteFile(logPath, []byte(validLine+"\n"), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}
	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{root}})

	tests := []struct {
		name     string
		tool     string
		args     map[string]any
		wantText string
	}{
		{
			name:     "empty path",
			tool:     "analyze_logs",
			args:     map[string]any{"path": ""},
			wantText: "path is required",
		},
		{
			name:     "invalid from date",
			tool:     "analyze_logs",
			args:     map[string]any{"path": logPath, "from": "2025-13-01"},
			wantText: "invalid date filter",
		},
		{
			name:     "from after to",
			tool:     "analyze_logs",
			args:     map[string]any{"path": logPath, "from": "2025-03-05", "to": "2025-03-01"},
			wantText: "invalid date range",
		},
		{
			name:     "top_n too large",
			tool:     "analyze_logs",
			args:     map[string]any{"path": logPath, "top_n": 101},
			wantText: "between 1 and 100",
		},
		{
			name:     "negative limit",
			tool:     "get_top_resources",
			args:     map[string]any{"path": logPath, "limit": -1},
			wantText: "between 1 and 100",
		},
		{
			name:     "unsupported render format",
			tool:     "render_report",
			args:     map[string]any{"path": logPath, "format": "xml"},
			wantText: "unsupported format",
		},
		{
			name:     "missing local file",
			tool:     "analyze_logs",
			args:     map[string]any{"path": filepath.Join(root, "missing.log")},
			wantText: "no such file",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, res := callTool[map[string]any](t, client, tc.tool, tc.args)
			if !res.IsError {
				t.Fatalf("tool %q unexpectedly succeeded", tc.tool)
			}
			if text := resultText(res); !strings.Contains(text, tc.wantText) {
				t.Errorf("error text = %q, want substring %q", text, tc.wantText)
			}
		})
	}
}

func TestMaxSourceBytes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	logPath := filepath.Join(root, "access.log")
	content := validLine + "\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}

	t.Run("exact limit accepted", func(t *testing.T) {
		t.Parallel()
		client := connectTestServer(t, mcp.Config{
			AllowedRoots:   []string{root},
			MaxSourceBytes: int64(len(content)),
		})
		out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{"path": logPath})
		if res.IsError {
			t.Fatalf("exact limit rejected: %s", resultText(res))
		}
		if out.TotalRequestsCount != 1 {
			t.Errorf("TotalRequestsCount = %d, want 1", out.TotalRequestsCount)
		}
	})

	t.Run("over limit rejected", func(t *testing.T) {
		t.Parallel()
		client := connectTestServer(t, mcp.Config{
			AllowedRoots:   []string{root},
			MaxSourceBytes: int64(len(content) - 1),
		})
		_, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{"path": logPath})
		if !res.IsError {
			t.Fatal("over-limit source unexpectedly succeeded")
		}
		if text := resultText(res); !strings.Contains(text, "maximum allowed size") {
			t.Errorf("error text = %q, want maximum allowed size", text)
		}
	})
}

func TestParseArgs(t *testing.T) {
	t.Parallel()

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()
		cfg, err := mcp.ParseArgs(nil, nil)
		if err != nil {
			t.Fatalf("ParseArgs() error = %v", err)
		}
		if len(cfg.AllowedRoots) != 0 {
			t.Errorf("AllowedRoots = %v, want empty (defaults later)", cfg.AllowedRoots)
		}
		if cfg.Timeout != 60*time.Second {
			t.Errorf("Timeout = %v, want 60s", cfg.Timeout)
		}
		if cfg.MaxSourceBytes != 100<<20 {
			t.Errorf("MaxSourceBytes = %d, want 100MiB", cfg.MaxSourceBytes)
		}
	})

	t.Run("repeatable roots and overrides", func(t *testing.T) {
		t.Parallel()
		cfg, err := mcp.ParseArgs([]string{
			"--allow-root", "/tmp/a",
			"--allow-root", "/tmp/b",
			"--timeout", "5s",
			"--max-source-bytes", "1024",
		}, nil)
		if err != nil {
			t.Fatalf("ParseArgs() error = %v", err)
		}
		if len(cfg.AllowedRoots) != 2 || cfg.AllowedRoots[0] != "/tmp/a" || cfg.AllowedRoots[1] != "/tmp/b" {
			t.Errorf("AllowedRoots = %v, want [/tmp/a /tmp/b]", cfg.AllowedRoots)
		}
		if cfg.Timeout != 5*time.Second {
			t.Errorf("Timeout = %v, want 5s", cfg.Timeout)
		}
		if cfg.MaxSourceBytes != 1024 {
			t.Errorf("MaxSourceBytes = %d, want 1024", cfg.MaxSourceBytes)
		}
	})

	t.Run("help", func(t *testing.T) {
		t.Parallel()
		var usage bytes.Buffer
		_, err := mcp.ParseArgs([]string{"--help"}, &usage)
		if !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("ParseArgs(--help) error = %v, want flag.ErrHelp", err)
		}
		if !strings.Contains(usage.String(), "Usage: faultscope mcp") {
			t.Errorf("usage = %q, want Usage: faultscope mcp", usage.String())
		}
	})

	t.Run("http flags", func(t *testing.T) {
		t.Parallel()
		cfg, err := mcp.ParseArgs([]string{"--allow-http", "--allow-private-hosts"}, nil)
		if err != nil {
			t.Fatalf("ParseArgs() error = %v", err)
		}
		if !cfg.AllowHTTP || !cfg.AllowPrivateHosts {
			t.Errorf("AllowHTTP = %v, AllowPrivateHosts = %v, want both true", cfg.AllowHTTP, cfg.AllowPrivateHosts)
		}
		if _, err := mcp.ParseArgs([]string{"--allow-private-hosts"}, nil); err == nil {
			t.Error("ParseArgs(--allow-private-hosts without --allow-http) unexpectedly succeeded")
		}
	})

	t.Run("invalid values", func(t *testing.T) {
		t.Parallel()
		for _, args := range [][]string{
			{"--timeout", "0s"},
			{"--max-source-bytes", "0"},
			{"extra"},
			{"--unknown"},
		} {
			if _, err := mcp.ParseArgs(args, nil); err == nil {
				t.Errorf("ParseArgs(%v) unexpectedly succeeded", args)
			}
		}
	})
}

func TestHTTPSourcePolicy(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(validLine + "\n"))
	}))
	t.Cleanup(srv.Close)

	root := t.TempDir()
	url := srv.URL + "/access.log"

	tests := []struct {
		name       string
		cfg        mcp.Config
		wantOK     bool
		wantSubstr string
	}{
		{
			name:       "disabled by default",
			cfg:        mcp.Config{AllowedRoots: []string{root}},
			wantSubstr: "disabled in MCP mode",
		},
		{
			name:       "public endpoints only blocks loopback",
			cfg:        mcp.Config{AllowedRoots: []string{root}, AllowHTTP: true},
			wantSubstr: "not allowed",
		},
		{
			name:   "private hosts allowed explicitly",
			cfg:    mcp.Config{AllowedRoots: []string{root}, AllowHTTP: true, AllowPrivateHosts: true},
			wantOK: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := connectTestServer(t, tc.cfg)
			out, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
				"path": url,
			})
			if tc.wantOK {
				if res.IsError {
					t.Fatalf("analyze_logs returned tool error: %s", resultText(res))
				}
				if out.TotalRequestsCount != 1 {
					t.Errorf("TotalRequestsCount = %d, want 1", out.TotalRequestsCount)
				}
				return
			}
			if !res.IsError {
				t.Fatal("analyze_logs unexpectedly succeeded")
			}
			if text := resultText(res); !strings.Contains(text, tc.wantSubstr) {
				t.Errorf("error text = %q, want substring %q", text, tc.wantSubstr)
			}
		})
	}
}

func TestInspectHTTPSourceDeniedByDefault(t *testing.T) {
	t.Parallel()

	client := connectTestServer(t, mcp.Config{AllowedRoots: []string{t.TempDir()}})
	_, res := callTool[mcp.InspectLogSourcesOutput](t, client, "inspect_log_sources", map[string]any{
		"path": "https://example.com/access.log",
	})
	if !res.IsError {
		t.Fatal("inspect_log_sources unexpectedly succeeded for HTTP by default")
	}
	if text := resultText(res); !strings.Contains(text, "disabled in MCP mode") {
		t.Errorf("error text = %q, want disabled in MCP mode", text)
	}
}

func TestHTTPGuardBlocksRedirectToMetadata(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	client := connectTestServer(t, mcp.Config{
		AllowedRoots:      []string{t.TempDir()},
		AllowHTTP:         true,
		AllowPrivateHosts: true,
	})
	_, res := callTool[mcp.AnalyzeLogsOutput](t, client, "analyze_logs", map[string]any{
		"path": srv.URL + "/access.log",
	})
	if !res.IsError {
		t.Fatal("redirect to metadata endpoint unexpectedly succeeded")
	}
	if text := resultText(res); !strings.Contains(text, "not allowed") {
		t.Errorf("error text = %q, want not allowed", text)
	}
}

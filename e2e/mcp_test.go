package e2e_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/report"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPStdioEndToEnd(t *testing.T) {
	t.Parallel()

	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("find module root: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, binaryPath, "mcp", "--allow-root", root)
	cmd.Dir = root
	client := sdk.NewClient(&sdk.Implementation{
		Name:    "faultscope-e2e-client",
		Version: "1.0.0",
	}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect to MCP server: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if len(tools.Tools) != 5 {
		t.Fatalf("tool count = %d, want 5", len(tools.Tools))
	}

	sample := filepath.Join(root, "testdata", "sample.log")
	res, err := session.CallTool(ctx, &sdk.CallToolParams{
		Name: "analyze_logs",
		Arguments: map[string]any{
			"path": sample,
		},
	})
	if err != nil {
		t.Fatalf("CallTool(analyze_logs) protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("analyze_logs returned tool error: %s", mcpResultText(res))
	}

	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var got struct {
		TotalRequestsCount int                   `json:"totalRequestsCount"`
		ResponseCodes      []report.ResponseCode `json:"responseCodes"`
		Warnings           struct {
			Total int `json:"total"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal structured content: %v\n%s", err, raw)
	}
	if got.TotalRequestsCount != 6 {
		t.Errorf("TotalRequestsCount = %d, want 6", got.TotalRequestsCount)
	}
	if len(got.ResponseCodes) != 5 || got.ResponseCodes[0] != (report.ResponseCode{Status: 200, Count: 2}) {
		t.Errorf("ResponseCodes = %+v, want 5 codes starting with 200:2", got.ResponseCodes)
	}
	if got.Warnings.Total != 0 {
		t.Errorf("Warnings.Total = %d, want 0", got.Warnings.Total)
	}

	outsideDir := t.TempDir()
	outsideLog := filepath.Join(outsideDir, "secret.log")
	if err := os.WriteFile(outsideLog, []byte(`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.1" 200 42 "-" "curl/8.4.0"`+"\n"), 0o644); err != nil {
		t.Fatalf("write outside log: %v", err)
	}
	httpDenied, err := session.CallTool(ctx, &sdk.CallToolParams{
		Name: "analyze_logs",
		Arguments: map[string]any{
			"path": "http://127.0.0.1:1/access.log",
		},
	})
	if err != nil {
		t.Fatalf("CallTool(http default) protocol error: %v", err)
	}
	if !httpDenied.IsError {
		t.Fatal("analyze_logs over HTTP unexpectedly succeeded by default in MCP mode")
	}
	if text := mcpResultText(httpDenied); !strings.Contains(text, "disabled in MCP mode") {
		t.Errorf("http denied tool error = %q, want disabled in MCP mode", text)
	}

	denied, err := session.CallTool(ctx, &sdk.CallToolParams{
		Name: "analyze_logs",
		Arguments: map[string]any{
			"path": outsideLog,
		},
	})
	if err != nil {
		t.Fatalf("CallTool(outside root) protocol error: %v", err)
	}
	if !denied.IsError {
		t.Fatal("analyze_logs outside allowed root unexpectedly succeeded")
	}
	if text := mcpResultText(denied); !strings.Contains(text, "outside allowed roots") {
		t.Errorf("denied tool error = %q, want outside allowed roots", text)
	}
}

func TestMCPSubcommandHelpAndUsageError(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := runCLI(t, "mcp", "--help")
	if code != 0 {
		t.Fatalf("mcp --help exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, "Usage: faultscope mcp") {
		t.Errorf("mcp --help stdout = %q, want usage", stdout)
	}

	stdout, stderr, code = runCLI(t, "mcp", "--timeout", "0s")
	if code != 2 {
		t.Fatalf("mcp invalid args exit code = %d, want 2 (stdout: %s, stderr: %s)", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "invalid MCP arguments") {
		t.Errorf("mcp invalid args stderr = %q, want invalid MCP arguments", stderr)
	}
}

func mcpResultText(res *sdk.CallToolResult) string {
	var buf strings.Builder
	for _, content := range res.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			buf.WriteString(text.Text)
		}
	}
	return buf.String()
}

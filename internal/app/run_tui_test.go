package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/tui"
)

func TestRunTUIMode(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "access.log")
	content := strings.Join([]string{
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.1" 200 100 "-" "curl/8.4.0"`,
		`malformed log line`,
		`217.168.17.5 - - [02/Mar/2025:12:00:00 +0000] "POST /orders HTTP/1.1" 201 300 "-" "Mozilla/5.0"`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	t.Run("launches TUI without output and captures warnings", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		var gotData tui.Data
		called := false

		code := run(context.Background(), []string{
			"--tui",
			"-p", logPath,
			"--from", "2025-03-01",
			"--to", "2025-03-02",
		}, &stdout, &stderr, func(_ context.Context, data tui.Data) error {
			called = true
			gotData = data
			return nil
		})
		if code != ExitOK {
			t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr.String())
		}
		if !called {
			t.Fatal("expected TUI runner to be called")
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected stderr to stay clean during TUI mode, got %q", stderr.String())
		}
		if gotData.TotalRequests != 2 {
			t.Fatalf("TotalRequests = %d, want 2", gotData.TotalRequests)
		}
		if gotData.Warnings.Total != 1 || !strings.Contains(gotData.Warnings.Samples[0], "line 2") {
			t.Fatalf("Warnings = %+v, want 1 warning for line 2", gotData.Warnings)
		}
		if gotData.From != "2025-03-01" || gotData.To != "2025-03-02" {
			t.Fatalf("date range = (%q, %q)", gotData.From, gotData.To)
		}
	})

	t.Run("writes optional report before launching TUI", func(t *testing.T) {
		t.Parallel()

		reportPath := filepath.Join(tmpDir, "tui-report.json")
		var stdout, stderr bytes.Buffer
		var reportExistedWhenTUIOpened bool
		var gotData tui.Data

		code := run(context.Background(), []string{
			"--tui",
			"-p", logPath,
			"-f", "json",
			"-o", reportPath,
		}, &stdout, &stderr, func(_ context.Context, data tui.Data) error {
			_, err := os.Stat(reportPath)
			reportExistedWhenTUIOpened = err == nil
			gotData = data
			return nil
		})
		if code != ExitOK {
			t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr.String())
		}
		if !reportExistedWhenTUIOpened {
			t.Fatal("expected report to be written before launching TUI")
		}
		if gotData.ReportPath != reportPath {
			t.Fatalf("ReportPath = %q, want %q", gotData.ReportPath, reportPath)
		}
	})

	t.Run("treats whitespace-only output as absent", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		var gotData tui.Data

		code := run(context.Background(), []string{
			"--tui",
			"-p", logPath,
			"-o", "   ",
		}, &stdout, &stderr, func(_ context.Context, data tui.Data) error {
			gotData = data
			return nil
		})
		if code != ExitOK {
			t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr.String())
		}
		if gotData.ReportPath != "" {
			t.Fatalf("ReportPath = %q, want empty", gotData.ReportPath)
		}
	})

	t.Run("returns exit 2 without launching TUI on source error", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		called := false

		code := run(context.Background(), []string{
			"--tui",
			"-p", filepath.Join(tmpDir, "missing.log"),
		}, &stdout, &stderr, func(_ context.Context, _ tui.Data) error {
			called = true
			return nil
		})
		if code != ExitUsageError {
			t.Fatalf("code = %d, want %d", code, ExitUsageError)
		}
		if called {
			t.Fatal("TUI runner must not be called on source error")
		}
	})

	t.Run("returns exit 1 when TUI runner fails", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{
			"--tui",
			"-p", logPath,
		}, &stdout, &stderr, func(_ context.Context, _ tui.Data) error {
			return errors.New("terminal failure")
		})
		if code != ExitInternalError {
			t.Fatalf("code = %d, want %d", code, ExitInternalError)
		}
		if !strings.Contains(stderr.String(), "failed to run TUI") {
			t.Fatalf("stderr = %q, want TUI failure message", stderr.String())
		}
	})
}

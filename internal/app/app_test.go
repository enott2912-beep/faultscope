package app_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/app"
)

func TestRun(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logA := filepath.Join(tmpDir, "access-1.log")
	logB := filepath.Join(tmpDir, "access-2.log")
	if err := os.WriteFile(logA, []byte("log line 1\n"), 0o644); err != nil {
		t.Fatalf("write logA: %v", err)
	}
	if err := os.WriteFile(logB, []byte("log line 2\n"), 0o644); err != nil {
		t.Fatalf("write logB: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok.log" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("remote log line\n"))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	tests := []struct {
		name           string
		args           []string
		wantCode       int
		wantStdoutPart string
		wantStderrPart string
		checkNoOutput  string
	}{
		{
			name:           "help prints usage and exits 0",
			args:           []string{"--help"},
			wantCode:       app.ExitOK,
			wantStdoutPart: "Usage: faultscope",
		},
		{
			name: "valid local file succeeds without creating report file yet",
			args: []string{
				"--path", logA,
				"--format", "json",
				"--output", filepath.Join(tmpDir, "out-local.json"),
				"--from", "2025-03-01",
				"--to", "2025-03-10",
			},
			wantCode:      app.ExitOK,
			checkNoOutput: filepath.Join(tmpDir, "out-local.json"),
		},
		{
			name: "valid glob pattern with short flags succeeds",
			args: []string{
				"-p", filepath.Join(tmpDir, "*.log"),
				"-f", "markdown",
				"-o", filepath.Join(tmpDir, "out-glob.md"),
			},
			wantCode:      app.ExitOK,
			checkNoOutput: filepath.Join(tmpDir, "out-glob.md"),
		},
		{
			name: "valid HTTP source succeeds",
			args: []string{
				"-p", srv.URL + "/ok.log",
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-http.json"),
			},
			wantCode: app.ExitOK,
		},
		{
			name:           "unknown CLI flag exits 2",
			args:           []string{"--unknown-flag"},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "invalid arguments",
		},
		{
			name: "validation failure exits 2",
			args: []string{
				"-p", logA,
				"-f", "txt",
				"-o", filepath.Join(tmpDir, "out.txt"),
			},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "invalid configuration",
		},
		{
			name: "missing local source file exits 1",
			args: []string{
				"-p", filepath.Join(tmpDir, "does-not-exist.log"),
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-missing.json"),
			},
			wantCode:       app.ExitRuntimeError,
			wantStderrPart: "failed to read source",
		},
		{
			name: "unmatched glob exits 1",
			args: []string{
				"-p", filepath.Join(tmpDir, "*.none"),
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-noglob.json"),
			},
			wantCode:       app.ExitRuntimeError,
			wantStderrPart: "failed to resolve log source",
		},
		{
			name: "HTTP 404 source exits 1",
			args: []string{
				"-p", srv.URL + "/404.log",
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-404.json"),
			},
			wantCode:       app.ExitRuntimeError,
			wantStderrPart: "failed to read source",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			gotCode := app.Run(context.Background(), tc.args, &stdout, &stderr)
			if gotCode != tc.wantCode {
				t.Fatalf("Run() code = %d, want %d (stderr: %s)", gotCode, tc.wantCode, stderr.String())
			}

			if tc.wantStdoutPart != "" && !strings.Contains(stdout.String(), tc.wantStdoutPart) {
				t.Fatalf("stdout = %q, want substring %q", stdout.String(), tc.wantStdoutPart)
			}
			if tc.wantStderrPart != "" && !strings.Contains(stderr.String(), tc.wantStderrPart) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.wantStderrPart)
			}
			if tc.checkNoOutput != "" {
				if _, err := os.Stat(tc.checkNoOutput); !os.IsNotExist(err) {
					t.Fatalf("expected report file %q not to be created on Day 1, stat err = %v", tc.checkNoOutput, err)
				}
			}
		})
	}
}

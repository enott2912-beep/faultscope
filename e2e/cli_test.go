package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/report"
)

const (
	lineBeforeBoundary = `93.180.71.3 - - [28/Feb/2025:23:59:59 +0000] "GET /before HTTP/1.1" 200 10 "-" "curl/8.4.0"`
	lineAtStart        = `93.180.71.3 - - [01/Mar/2025:00:00:00 +0000] "GET /health HTTP/1.1" 200 100 "-" "curl/8.4.0"`
	lineMalformed      = `this line is malformed`
	lineMiddle         = `217.168.17.5 - - [02/Mar/2025:12:00:00 +0000] "POST /orders HTTP/1.1" 201 200 "-" "Mozilla/5.0"`
	lineAtEnd          = `80.91.33.133 - - [03/Mar/2025:23:59:59 +0000] "GET /health HTTP/1.1" 404 300 "-" "Mozilla/5.0"`
	lineAfterBoundary  = `173.255.199.22 - - [04/Mar/2025:00:00:00 +0000] "GET /after HTTP/1.1" 500 400 "-" "Mozilla/5.0"`
)

var binaryPath string

func TestMain(m *testing.M) {
	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "find module root: %v\n", err)
		os.Exit(1)
	}

	tmpDir, err := os.MkdirTemp("", "faultscope-e2e-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create build directory: %v\n", err)
		os.Exit(1)
	}

	binaryPath = filepath.Join(tmpDir, "faultscope")
	buildCtx, cancelBuild := context.WithTimeout(context.Background(), 5*time.Minute)
	build := exec.CommandContext(buildCtx, "go", "build", "-o", binaryPath, "./cmd/faultscope")
	build.Dir = root
	output, buildErr := build.CombinedOutput()
	cancelBuild()
	if buildErr != nil {
		_ = os.RemoveAll(tmpDir)
		fmt.Fprintf(os.Stderr, "build faultscope: %v\n%s", buildErr, output)
		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(tmpDir)
	os.Exit(code)
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("go.mod not found")
		}
		dir = parent
	}
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("command %q timed out: %v\nstderr: %s", strings.Join(args, " "), ctx.Err(), errBuf.String())
	}
	if err == nil {
		return outBuf.String(), errBuf.String(), 0
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("run command %q: %v", strings.Join(args, " "), err)
	}
	return outBuf.String(), errBuf.String(), exitErr.ExitCode()
}

func writeLogFixture(t *testing.T, dir string) string {
	t.Helper()

	logPath := filepath.Join(dir, "access.log")
	content := strings.Join([]string{
		lineBeforeBoundary,
		lineAtStart,
		lineMalformed,
		lineMiddle,
		lineAtEnd,
		lineAfterBoundary,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write log fixture: %v", err)
	}
	return logPath
}

func TestCLIJSONReportAndWarning(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := writeLogFixture(t, tmpDir)
	output := filepath.Join(tmpDir, "report.json")

	stdout, stderr, code := runCLI(t,
		"--path", logPath,
		"--format", "json",
		"--output", output,
		"--from", "2025-03-01",
		"--to", "2025-03-03",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	for _, want := range []string{"warning:", "line 3", "malformed log record"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	}
	for _, unwanted := range []string{"line 1", "line 2", "line 4", "line 5", "line 6"} {
		if strings.Contains(stderr, unwanted) {
			t.Errorf("stderr = %q, must not contain %q", stderr, unwanted)
		}
	}

	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var got report.Data
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, raw)
	}
	if len(got.Files) != 1 || got.Files[0] != logPath {
		t.Errorf("Files = %v, want [%s]", got.Files, logPath)
	}
	if got.TotalRequestsCount != 3 {
		t.Errorf("TotalRequestsCount = %d, want 3", got.TotalRequestsCount)
	}
	wantSize := report.ResponseSize{Average: 200, Max: 300, P95: 300}
	if got.ResponseSizeInBytes != wantSize {
		t.Errorf("ResponseSizeInBytes = %+v, want %+v", got.ResponseSizeInBytes, wantSize)
	}
}

func TestCLIMarkdownReport(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := writeLogFixture(t, tmpDir)
	output := filepath.Join(tmpDir, "report.md")

	stdout, stderr, code := runCLI(t, "-p", logPath, "-o", output)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}

	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	got := string(raw)
	for _, want := range []string{
		"# FaultScope Report",
		"Total requests: 5",
		"| Average | 202.00 |",
		"| Max | 400 |",
		"| P95 | 400.00 |",
		"| /health | 2 |",
		"| /after | 1 |",
		"| /before | 1 |",
		"| /orders | 1 |",
		"| 201 | 1 |",
		"| 404 | 1 |",
		"| 500 | 1 |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Markdown report missing %q:\n%s", want, got)
		}
	}
}

func TestCLIExitCodes(t *testing.T) {
	t.Parallel()

	notFound := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(notFound.Close)

	tests := []struct {
		name        string
		setup       func(t *testing.T, dir string) []string
		wantCode    int
		wantStdout  string
		wantStderr  string
		outputPath  func(dir string) string
		wantContent string
	}{
		{
			name: "help exits 0",
			setup: func(*testing.T, string) []string {
				return []string{"--help"}
			},
			wantCode:   0,
			wantStdout: "Usage: faultscope",
		},
		{
			name: "unknown flag exits 2",
			setup: func(*testing.T, string) []string {
				return []string{"--unknown-flag"}
			},
			wantCode:   2,
			wantStderr: "invalid arguments",
		},
		{
			name: "invalid configuration exits 2",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"-p", writeLogFixture(t, dir),
					"-f", "xml",
					"-o", filepath.Join(dir, "report.xml"),
				}
			},
			wantCode:   2,
			wantStderr: "invalid configuration",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.xml") },
		},
		{
			name: "invalid date range exits 2",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"-p", writeLogFixture(t, dir),
					"-f", "json",
					"-o", filepath.Join(dir, "report.json"),
					"--from", "2025-03-03",
					"--to", "2025-03-01",
				}
			},
			wantCode:   2,
			wantStderr: "invalid configuration",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.json") },
		},
		{
			name: "missing file exits 2 without creating output",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"-p", filepath.Join(dir, "does-not-exist.log"),
					"-f", "json",
					"-o", filepath.Join(dir, "report.json"),
				}
			},
			wantCode:   2,
			wantStderr: "failed to read source",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.json") },
		},
		{
			name: "empty glob exits 2 without creating output",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"-p", filepath.Join(dir, "*.missing"),
					"-f", "json",
					"-o", filepath.Join(dir, "report.json"),
				}
			},
			wantCode:   2,
			wantStderr: "failed to resolve log source",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.json") },
		},
		{
			name: "HTTP 404 exits 2 without creating output",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"-p", notFound.URL + "/missing.log",
					"-f", "json",
					"-o", filepath.Join(dir, "report.json"),
				}
			},
			wantCode:   2,
			wantStderr: "unexpected HTTP response status",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.json") },
		},
		{
			name: "existing output exits 2 and remains unchanged",
			setup: func(t *testing.T, dir string) []string {
				output := filepath.Join(dir, "existing.json")
				if err := os.WriteFile(output, []byte("do not overwrite"), 0o644); err != nil {
					t.Fatalf("write existing output: %v", err)
				}
				return []string{
					"-p", writeLogFixture(t, dir),
					"-f", "json",
					"-o", output,
				}
			},
			wantCode:    2,
			wantStderr:  "already exists",
			outputPath:  func(dir string) string { return filepath.Join(dir, "existing.json") },
			wantContent: "do not overwrite",
		},
		{
			name: "tui without path exits 2",
			setup: func(*testing.T, string) []string {
				return []string{"--tui"}
			},
			wantCode:   2,
			wantStderr: "invalid configuration",
		},
		{
			name: "tui with invalid date exits 2",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"--tui",
					"-p", writeLogFixture(t, dir),
					"--from", "2025/03/01",
				}
			},
			wantCode:   2,
			wantStderr: "invalid configuration",
		},
		{
			name: "tui with mismatched output extension exits 2",
			setup: func(t *testing.T, dir string) []string {
				return []string{
					"--tui",
					"-p", writeLogFixture(t, dir),
					"-f", "json",
					"-o", filepath.Join(dir, "report.md"),
				}
			},
			wantCode:   2,
			wantStderr: "invalid configuration",
			outputPath: func(dir string) string { return filepath.Join(dir, "report.md") },
		},
		{
			name: "tui with existing output exits 2 and remains unchanged",
			setup: func(t *testing.T, dir string) []string {
				output := filepath.Join(dir, "existing-tui.json")
				if err := os.WriteFile(output, []byte("keep me"), 0o644); err != nil {
					t.Fatalf("write existing output: %v", err)
				}
				return []string{
					"--tui",
					"-p", writeLogFixture(t, dir),
					"-f", "json",
					"-o", output,
				}
			},
			wantCode:    2,
			wantStderr:  "already exists",
			outputPath:  func(dir string) string { return filepath.Join(dir, "existing-tui.json") },
			wantContent: "keep me",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			args := tc.setup(t, dir)
			stdout, stderr, code := runCLI(t, args...)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr: %s)", code, tc.wantCode, stderr)
			}
			if tc.wantStdout != "" && !strings.Contains(stdout, tc.wantStdout) {
				t.Errorf("stdout = %q, want substring %q", stdout, tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr, tc.wantStderr)
			}

			if tc.outputPath != nil {
				output := tc.outputPath(dir)
				raw, err := os.ReadFile(output)
				if tc.wantContent != "" {
					if err != nil {
						t.Fatalf("read protected output: %v", err)
					}
					if string(raw) != tc.wantContent {
						t.Errorf("output content = %q, want %q", raw, tc.wantContent)
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("output %q should not exist, stat err = %v", output, err)
				}
			}
		})
	}
}

func TestCLIInterruptedRequestExits1(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sending os.Interrupt is not supported on Windows")
	}

	started := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	output := filepath.Join(dir, "report.json")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath,
		"-p", srv.URL+"/slow.log",
		"-f", "json",
		"-o", output,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start command: %v", err)
	}

	select {
	case <-started:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("timed out waiting for HTTP request to reach test server")
	}

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("send interrupt: %v", err)
	}

	err := cmd.Wait()
	if ctx.Err() != nil {
		t.Fatalf("command timed out: %v (stderr: %s)", ctx.Err(), stderr.String())
	}
	if err == nil {
		t.Fatal("exit code = 0, want 1")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("wait for command: %v", err)
	}
	if exitErr.ExitCode() != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr: %s)", exitErr.ExitCode(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "failed to read source") {
		t.Errorf("stderr = %q, want source failure", stderr.String())
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("report %q should not exist, stat err = %v", output, err)
	}
}

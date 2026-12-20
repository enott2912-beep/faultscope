package app_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/app"
	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/filter"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

func TestRun(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logA := filepath.Join(tmpDir, "access-1.log")
	logB := filepath.Join(tmpDir, "access-2.txt")
	badExt := filepath.Join(tmpDir, "access.csv")
	if err := os.WriteFile(logA, []byte("log line 1\n"), 0o644); err != nil {
		t.Fatalf("write logA: %v", err)
	}
	if err := os.WriteFile(logB, []byte("log line 2\n"), 0o644); err != nil {
		t.Fatalf("write logB: %v", err)
	}
	if err := os.WriteFile(badExt, []byte("a,b\n"), 0o644); err != nil {
		t.Fatalf("write badExt: %v", err)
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

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name           string
		ctx            context.Context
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
			name: "valid single-day range succeeds without creating report file yet",
			args: []string{
				"--path", logA,
				"--format", "json",
				"--output", filepath.Join(tmpDir, "out-single-day.json"),
				"--from", "2025-03-03",
				"--to", "2025-03-03",
			},
			wantCode:      app.ExitOK,
			checkNoOutput: filepath.Join(tmpDir, "out-single-day.json"),
		},
		{
			name: "valid glob pattern with default markdown format succeeds",
			args: []string{
				"-p", filepath.Join(tmpDir, "*"),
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
			name: "unsupported input file extension exits 2",
			args: []string{
				"-p", badExt,
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-badext.json"),
			},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "failed to read source",
		},
		{
			name: "missing local source file exits 2",
			args: []string{
				"-p", filepath.Join(tmpDir, "does-not-exist.log"),
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-missing.json"),
			},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "failed to read source",
		},
		{
			name: "unmatched glob exits 2",
			args: []string{
				"-p", filepath.Join(tmpDir, "*.none"),
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-noglob.json"),
			},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "failed to resolve log source",
		},
		{
			name: "HTTP 404 source exits 2",
			args: []string{
				"-p", srv.URL + "/404.log",
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-404.json"),
			},
			wantCode:       app.ExitUsageError,
			wantStderrPart: "failed to read source",
		},
		{
			name: "canceled context exits 1",
			ctx:  canceledCtx,
			args: []string{
				"-p", logA,
				"-f", "json",
				"-o", filepath.Join(tmpDir, "out-canceled.json"),
			},
			wantCode:       app.ExitInternalError,
			wantStderrPart: "failed to read source",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			runCtx := tc.ctx
			if runCtx == nil {
				runCtx = context.Background()
			}

			var stdout, stderr bytes.Buffer
			gotCode := app.Run(runCtx, tc.args, &stdout, &stderr)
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
					t.Fatalf("expected report file %q not to be created yet, stat err = %v", tc.checkNoOutput, err)
				}
			}
		})
	}
}

func TestRunWarnsAndContinuesOnMalformedRecords(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "access.log")
	content := strings.Join([]string{
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api/v1/health HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		"this line is malformed",
		`217.168.17.5 - - [03/Mar/2025:11:20:45 +0000] "POST /api/v1/orders HTTP/1.1" 201 512 "-" "Mozilla/5.0"`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write log fixture: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := app.Run(context.Background(), []string{
		"-p", logPath,
		"-f", "json",
		"-o", filepath.Join(tmpDir, "out.json"),
	}, &stdout, &stderr)
	if code != app.ExitOK {
		t.Fatalf("Run() code = %d, want %d (stderr: %s)", code, app.ExitOK, stderr.String())
	}

	gotStderr := stderr.String()
	if !strings.Contains(gotStderr, "warning:") {
		t.Fatalf("stderr = %q, want warning", gotStderr)
	}
	if !strings.Contains(gotStderr, "line 2") {
		t.Fatalf("stderr = %q, want malformed line number 2", gotStderr)
	}
	if !strings.Contains(gotStderr, "malformed log record") {
		t.Fatalf("stderr = %q, want malformed record reason", gotStderr)
	}
	if strings.Contains(gotStderr, "line 1") || strings.Contains(gotStderr, "line 3") {
		t.Fatalf("stderr = %q, must not warn for valid lines", gotStderr)
	}
}

func TestAnalyzeGlobFilteringAndStats(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logA := filepath.Join(tmpDir, "access-1.log")
	logB := filepath.Join(tmpDir, "access-2.txt")

	contentA := strings.Join([]string{
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api/health HTTP/1.1" 200 100 "-" "curl/8.4.0"`,
		"malformed line",
		`93.180.71.3 - - [02/Mar/2025:01:30:00 +0300] "GET /api/orders HTTP/1.1" 200 200 "-" "curl/8.4.0"`,
	}, "\n") + "\n"
	contentB := strings.Join([]string{
		`217.168.17.5 - - [02/Mar/2025:12:00:00 +0000] "POST /api/orders HTTP/1.1" 201 300 "-" "Mozilla/5.0"`,
		`80.91.33.133 - - [03/Mar/2025:00:00:00 +0000] "GET /api/items HTTP/1.1" 404 400 "-" "Mozilla/5.0"`,
		`173.255.199.22 - - [03/Mar/2025:20:00:00 -0500] "GET /api/health HTTP/1.1" 500 500 "-" "Mozilla/5.0"`,
	}, "\n") + "\n"

	if err := os.WriteFile(logA, []byte(contentA), 0o644); err != nil {
		t.Fatalf("write logA: %v", err)
	}
	if err := os.WriteFile(logB, []byte(contentB), 0o644); err != nil {
		t.Fatalf("write logB: %v", err)
	}

	wantSources := []string{logA, logB}

	tests := []struct {
		name      string
		from      string
		to        string
		wantStats stats.Stats
	}{
		{
			name: "no date boundaries",
			wantStats: stats.Stats{
				TotalRequests: 5,
				ResponseSize:  stats.ResponseSizeStats{Average: 300, Max: 500, P95: 500},
				Resources: []stats.ResourceStat{
					{Resource: "/api/health", Count: 2},
					{Resource: "/api/orders", Count: 2},
					{Resource: "/api/items", Count: 1},
				},
				ResponseCodes: []stats.ResponseCodeStat{
					{Status: 200, Count: 2},
					{Status: 201, Count: 1},
					{Status: 404, Count: 1},
					{Status: 500, Count: 1},
				},
			},
		},
		{
			name: "both date boundaries inclusive in UTC",
			from: "2025-03-02",
			to:   "2025-03-03",
			wantStats: stats.Stats{
				TotalRequests: 2,
				ResponseSize:  stats.ResponseSizeStats{Average: 350, Max: 400, P95: 400},
				Resources: []stats.ResourceStat{
					{Resource: "/api/items", Count: 1},
					{Resource: "/api/orders", Count: 1},
				},
				ResponseCodes: []stats.ResponseCodeStat{
					{Status: 201, Count: 1},
					{Status: 404, Count: 1},
				},
			},
		},
		{
			name: "single day range includes UTC-shifted record",
			from: "2025-03-01",
			to:   "2025-03-01",
			wantStats: stats.Stats{
				TotalRequests: 2,
				ResponseSize:  stats.ResponseSizeStats{Average: 150, Max: 200, P95: 200},
				Resources: []stats.ResourceStat{
					{Resource: "/api/health", Count: 1},
					{Resource: "/api/orders", Count: 1},
				},
				ResponseCodes: []stats.ResponseCodeStat{
					{Status: 200, Count: 2},
				},
			},
		},
		{
			name: "only from boundary",
			from: "2025-03-03",
			wantStats: stats.Stats{
				TotalRequests: 2,
				ResponseSize:  stats.ResponseSizeStats{Average: 450, Max: 500, P95: 500},
				Resources: []stats.ResourceStat{
					{Resource: "/api/health", Count: 1},
					{Resource: "/api/items", Count: 1},
				},
				ResponseCodes: []stats.ResponseCodeStat{
					{Status: 404, Count: 1},
					{Status: 500, Count: 1},
				},
			},
		},
		{
			name: "only to boundary",
			to:   "2025-03-02",
			wantStats: stats.Stats{
				TotalRequests: 3,
				ResponseSize:  stats.ResponseSizeStats{Average: 200, Max: 300, P95: 300},
				Resources: []stats.ResourceStat{
					{Resource: "/api/orders", Count: 2},
					{Resource: "/api/health", Count: 1},
				},
				ResponseCodes: []stats.ResponseCodeStat{
					{Status: 200, Count: 2},
					{Status: 201, Count: 1},
				},
			},
		},
		{
			name: "all records filtered out",
			from: "2025-04-01",
			to:   "2025-04-02",
			wantStats: stats.Stats{
				TotalRequests: 0,
				ResponseSize:  stats.ResponseSizeStats{},
				Resources:     []stats.ResourceStat{},
				ResponseCodes: []stats.ResponseCodeStat{},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stderr bytes.Buffer
			got, err := app.Analyze(context.Background(), config.Config{
				Path: filepath.Join(tmpDir, "*"),
				From: tc.from,
				To:   tc.to,
			}, &stderr)
			if err != nil {
				t.Fatalf("Analyze() unexpected error: %v", err)
			}

			if !slices.Equal(got.Sources, wantSources) {
				t.Errorf("Sources = %v, want %v", got.Sources, wantSources)
			}
			if got.Stats.TotalRequests != tc.wantStats.TotalRequests {
				t.Errorf("TotalRequests = %d, want %d", got.Stats.TotalRequests, tc.wantStats.TotalRequests)
			}
			if got.Stats.ResponseSize != tc.wantStats.ResponseSize {
				t.Errorf("ResponseSize = %+v, want %+v", got.Stats.ResponseSize, tc.wantStats.ResponseSize)
			}
			if got.Stats.Resources == nil {
				t.Error("Resources must be non-nil slice")
			}
			if !slices.Equal(got.Stats.Resources, tc.wantStats.Resources) {
				t.Errorf("Resources = %+v, want %+v", got.Stats.Resources, tc.wantStats.Resources)
			}
			if got.Stats.ResponseCodes == nil {
				t.Error("ResponseCodes must be non-nil slice")
			}
			if !slices.Equal(got.Stats.ResponseCodes, tc.wantStats.ResponseCodes) {
				t.Errorf("ResponseCodes = %+v, want %+v", got.Stats.ResponseCodes, tc.wantStats.ResponseCodes)
			}
			if !strings.Contains(stderr.String(), "warning:") || !strings.Contains(stderr.String(), "line 2") {
				t.Errorf("stderr = %q, want warning for malformed line 2", stderr.String())
			}
		})
	}
}

func TestAnalyzeHTTPSource(t *testing.T) {
	t.Parallel()

	payload := strings.Join([]string{
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /a HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		`93.180.71.3 - - [02/Mar/2025:08:05:32 +0000] "GET /b HTTP/1.1" 404 128 "-" "curl/8.4.0"`,
		`93.180.71.3 - - [03/Mar/2025:08:05:32 +0000] "GET /a HTTP/1.1" 200 318 "-" "curl/8.4.0"`,
	}, "\n") + "\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(srv.Close)

	sourceURL := srv.URL + "/access.log"
	var stderr bytes.Buffer
	got, err := app.Analyze(context.Background(), config.Config{
		Path: sourceURL,
	}, &stderr)
	if err != nil {
		t.Fatalf("Analyze() unexpected error: %v", err)
	}

	if !slices.Equal(got.Sources, []string{sourceURL}) {
		t.Errorf("Sources = %v, want [%s]", got.Sources, sourceURL)
	}
	if got.Stats.TotalRequests != 3 {
		t.Errorf("TotalRequests = %d, want 3", got.Stats.TotalRequests)
	}
	wantSize := stats.ResponseSizeStats{Average: 162.67, Max: 318, P95: 318}
	if got.Stats.ResponseSize != wantSize {
		t.Errorf("ResponseSize = %+v, want %+v", got.Stats.ResponseSize, wantSize)
	}
	wantResources := []stats.ResourceStat{
		{Resource: "/a", Count: 2},
		{Resource: "/b", Count: 1},
	}
	if !slices.Equal(got.Stats.Resources, wantResources) {
		t.Errorf("Resources = %+v, want %+v", got.Stats.Resources, wantResources)
	}
	wantCodes := []stats.ResponseCodeStat{
		{Status: 200, Count: 2},
		{Status: 404, Count: 1},
	}
	if !slices.Equal(got.Stats.ResponseCodes, wantCodes) {
		t.Errorf("ResponseCodes = %+v, want %+v", got.Stats.ResponseCodes, wantCodes)
	}
}

func TestAnalyzeRejectsInvalidDateFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		from    string
		to      string
		wantErr error
	}{
		{
			name:    "invalid date format",
			from:    "2025/03/01",
			wantErr: filter.ErrInvalidDate,
		},
		{
			name:    "from after to",
			from:    "2025-03-10",
			to:      "2025-03-01",
			wantErr: filter.ErrInvalidDateRange,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := app.Analyze(context.Background(), config.Config{
				Path: "unused.log",
				From: tc.from,
				To:   tc.to,
			}, nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Analyze() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/app"
	"github.com/enott2912-beep/faultscope/internal/config"
)

const analyzeOptionsLine = `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.1" 200 42 "-" "curl/8.4.0"`

func TestAnalyzeWithOptionsTopResourcesLimit(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "access.log")
	lines := make([]string, 0, 12)
	for i := range 12 {
		lines = append(lines, fmt.Sprintf(
			`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /r-%02d HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
			i,
		))
	}
	if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}
	cfg := config.Config{Path: logPath}

	defaultResult, err := app.Analyze(context.Background(), cfg, nil)
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if len(defaultResult.Stats.Resources) != 10 {
		t.Fatalf("default resource count = %d, want 10", len(defaultResult.Stats.Resources))
	}

	limited, err := app.AnalyzeWithOptions(context.Background(), cfg, nil, app.AnalyzeOptions{TopResourcesLimit: 3})
	if err != nil {
		t.Fatalf("AnalyzeWithOptions() error = %v", err)
	}
	if limited.Stats.TotalRequests != 12 {
		t.Errorf("TotalRequests = %d, want 12", limited.Stats.TotalRequests)
	}
	if len(limited.Stats.Resources) != 3 {
		t.Fatalf("limited resource count = %d, want 3", len(limited.Stats.Resources))
	}
	for i, resource := range limited.Stats.Resources {
		want := fmt.Sprintf("/r-%02d", i)
		if resource.Resource != want {
			t.Errorf("Resources[%d] = %q, want %q", i, resource.Resource, want)
		}
	}
}

func TestAnalyzeWithOptionsMaxSourceBytes(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "access.log")
	content := analyzeOptionsLine + "\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}
	cfg := config.Config{Path: logPath}

	exact, err := app.AnalyzeWithOptions(context.Background(), cfg, nil, app.AnalyzeOptions{
		MaxSourceBytes: int64(len(content)),
	})
	if err != nil {
		t.Fatalf("exact limit AnalyzeWithOptions() error = %v", err)
	}
	if exact.Stats.TotalRequests != 1 {
		t.Errorf("TotalRequests = %d, want 1", exact.Stats.TotalRequests)
	}

	_, err = app.AnalyzeWithOptions(context.Background(), cfg, nil, app.AnalyzeOptions{
		MaxSourceBytes: int64(len(content) - 1),
	})
	if !errors.Is(err, app.ErrSourceTooLarge) {
		t.Fatalf("over limit AnalyzeWithOptions() error = %v, want %v", err, app.ErrSourceTooLarge)
	}
}

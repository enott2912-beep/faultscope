package app_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/app"
	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/source"
)

type generatedSource struct {
	name    string
	payload string
}

func (s generatedSource) Name() string { return s.name }

func (s generatedSource) Open(context.Context) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(s.payload)), nil
}

func BenchmarkAnalyzeStream(b *testing.B) {
	const (
		lines    = 20_000
		lineText = `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api/v1/health HTTP/1.1" 200 42 "-" "curl/8.4.0"` + "\n"
	)
	payload := strings.Repeat(lineText, lines)
	sources := []source.Source{generatedSource{name: "generated.log", payload: payload}}
	cfg := config.Config{Path: "generated.log", From: "2025-01-01", To: "2025-12-31"}

	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		result, err := app.AnalyzeSources(context.Background(), sources, cfg, io.Discard, app.AnalyzeOptions{})
		if err != nil {
			b.Fatal(err)
		}
		if result.Stats.TotalRequests != lines {
			b.Fatalf("TotalRequests = %d, want %d", result.Stats.TotalRequests, lines)
		}
	}
}

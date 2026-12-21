package report_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/report"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

func sampleData() report.Data {
	return report.FromAnalysis(
		[]string{"/var/log/nginx/a.log", "https://example.com/b.txt"},
		stats.Stats{
			TotalRequests: 4,
			ResponseSize:  stats.ResponseSizeStats{Average: 162.67, Max: 318, P95: 318},
			Resources: []stats.ResourceStat{
				{Resource: "/api/a", Count: 2},
				{Resource: "/api/b", Count: 1},
			},
			ResponseCodes: []stats.ResponseCodeStat{
				{Status: 200, Count: 2},
				{Status: 404, Count: 1},
			},
		},
	)
}

func TestFromAnalysis(t *testing.T) {
	t.Parallel()

	got := sampleData()
	if !slices.Equal(got.Files, []string{"/var/log/nginx/a.log", "https://example.com/b.txt"}) {
		t.Errorf("Files = %v", got.Files)
	}
	if got.TotalRequestsCount != 4 {
		t.Errorf("TotalRequestsCount = %d, want 4", got.TotalRequestsCount)
	}
	wantSize := report.ResponseSize{Average: 162.67, Max: 318, P95: 318}
	if got.ResponseSizeInBytes != wantSize {
		t.Errorf("ResponseSizeInBytes = %+v, want %+v", got.ResponseSizeInBytes, wantSize)
	}
	wantResources := []report.ResourceStat{
		{Resource: "/api/a", Count: 2},
		{Resource: "/api/b", Count: 1},
	}
	if !slices.Equal(got.Resources, wantResources) {
		t.Errorf("Resources = %+v, want %+v", got.Resources, wantResources)
	}
	wantCodes := []report.ResponseCode{
		{Status: 200, Count: 2},
		{Status: 404, Count: 1},
	}
	if !slices.Equal(got.ResponseCodes, wantCodes) {
		t.Errorf("ResponseCodes = %+v, want %+v", got.ResponseCodes, wantCodes)
	}
}

func TestFromAnalysisNormalizesEmptyData(t *testing.T) {
	t.Parallel()

	got := report.FromAnalysis(nil, stats.Stats{})
	if got.Files == nil {
		t.Error("Files must be non-nil")
	}
	if got.Resources == nil {
		t.Error("Resources must be non-nil")
	}
	if got.ResponseCodes == nil {
		t.Error("ResponseCodes must be non-nil")
	}
}

func TestRenderJSON(t *testing.T) {
	t.Parallel()

	payload, err := report.Render(sampleData(), config.FormatJSON)
	if err != nil {
		t.Fatalf("Render() unexpected error: %v", err)
	}
	if !strings.HasSuffix(string(payload), "\n") {
		t.Error("JSON report must end with newline")
	}

	var got report.Data
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatalf("JSON report is invalid: %v\n%s", err, payload)
	}
	if got.TotalRequestsCount != 4 {
		t.Errorf("TotalRequestsCount = %d, want 4", got.TotalRequestsCount)
	}
	wantSize := report.ResponseSize{Average: 162.67, Max: 318, P95: 318}
	if got.ResponseSizeInBytes != wantSize {
		t.Errorf("ResponseSizeInBytes = %+v, want %+v", got.ResponseSizeInBytes, wantSize)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		t.Fatalf("unmarshal raw JSON: %v", err)
	}
	for _, key := range []string{
		"files",
		"totalRequestsCount",
		"responseSizeInBytes",
		"resources",
		"responseCodes",
	} {
		if _, ok := raw[key]; !ok {
			t.Errorf("JSON report missing key %q", key)
		}
	}
}

func TestRenderJSONEmptyCollectionsAreArrays(t *testing.T) {
	t.Parallel()

	payload, err := report.Render(report.FromAnalysis(nil, stats.Stats{}), config.FormatJSON)
	if err != nil {
		t.Fatalf("Render() unexpected error: %v", err)
	}
	got := string(payload)
	if strings.Contains(got, "null") {
		t.Errorf("JSON report must not contain null collections:\n%s", got)
	}
	if !strings.Contains(got, `"resources": []`) || !strings.Contains(got, `"responseCodes": []`) {
		t.Errorf("empty collections must be arrays:\n%s", got)
	}
}

func TestRenderMarkdown(t *testing.T) {
	t.Parallel()

	payload, err := report.Render(sampleData(), config.FormatMarkdown)
	if err != nil {
		t.Fatalf("Render() unexpected error: %v", err)
	}
	got := string(payload)
	for _, want := range []string{
		"# FaultScope Report",
		"- /var/log/nginx/a.log",
		"- https://example.com/b.txt",
		"- Total requests: 4",
		"| Average | 162.67 |",
		"| Max | 318 |",
		"| P95 | 318.00 |",
		"| /api/a | 2 |",
		"| /api/b | 1 |",
		"| 200 | 2 |",
		"| 404 | 1 |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Markdown report missing %q:\n%s", want, got)
		}
	}
}

func TestRenderMarkdownEscapesCells(t *testing.T) {
	t.Parallel()

	data := report.FromAnalysis(
		[]string{"line\nbreak.log"},
		stats.Stats{
			TotalRequests: 1,
			Resources: []stats.ResourceStat{
				{Resource: `/api/a|b\c`, Count: 1},
			},
		},
	)
	payload, err := report.Render(data, config.FormatMarkdown)
	if err != nil {
		t.Fatalf("Render() unexpected error: %v", err)
	}
	got := string(payload)
	if !strings.Contains(got, "- line break.log") {
		t.Errorf("source newline not escaped:\n%s", got)
	}
	if !strings.Contains(got, `| /api/a\|b\\c | 1 |`) {
		t.Errorf("resource cell not escaped:\n%s", got)
	}
}

func TestRenderUnsupportedFormat(t *testing.T) {
	t.Parallel()

	_, err := report.Render(report.Data{}, "xml")
	if !errors.Is(err, report.ErrUnsupportedFormat) {
		t.Fatalf("Render() error = %v, want %v", err, report.ErrUnsupportedFormat)
	}
}

func TestWriteFile(t *testing.T) {
	t.Parallel()

	t.Run("creates new file with exact content", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "report.json")
		want := []byte("{\"ok\":true}\n")
		if err := report.WriteFile(path, want); err != nil {
			t.Fatalf("WriteFile() unexpected error: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		if string(got) != string(want) {
			t.Fatalf("content = %q, want %q", got, want)
		}
	})

	t.Run("refuses to overwrite existing file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "report.json")
		const original = "original"
		if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
			t.Fatalf("write existing file: %v", err)
		}

		err := report.WriteFile(path, []byte("replacement"))
		if !errors.Is(err, report.ErrOutputExists) {
			t.Fatalf("WriteFile() error = %v, want %v", err, report.ErrOutputExists)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read existing file: %v", err)
		}
		if string(got) != original {
			t.Fatalf("existing file content = %q, want %q", got, original)
		}
	})

	t.Run("missing parent directory returns os.ErrNotExist", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "missing", "report.json")
		err := report.WriteFile(path, []byte("data"))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("WriteFile() error = %v, want os.ErrNotExist", err)
		}
	})
}

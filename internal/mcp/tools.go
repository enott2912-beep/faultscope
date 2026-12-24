package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/enott2912-beep/faultscope/internal/app"
	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/filter"
	"github.com/enott2912-beep/faultscope/internal/report"
	"github.com/enott2912-beep/faultscope/internal/source"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultTopN        = 10
	maxTopN            = 100
	warningSampleLimit = 100
	serverVersion      = "0.1.0"
)

type AnalyzeLogsInput struct {
	Path string `json:"path" jsonschema:"Log source: local .log/.txt file, glob pattern, or HTTP(S) URL"`
	From string `json:"from,omitempty" jsonschema:"Inclusive UTC start date in YYYY-MM-DD format"`
	To   string `json:"to,omitempty" jsonschema:"Inclusive UTC end date in YYYY-MM-DD format"`
	TopN int    `json:"top_n,omitempty" jsonschema:"Number of top resources to return (1-100, default 10)"`
}

type TopResourcesInput struct {
	Path  string `json:"path" jsonschema:"Log source: local .log/.txt file, glob pattern, or HTTP(S) URL"`
	From  string `json:"from,omitempty" jsonschema:"Inclusive UTC start date in YYYY-MM-DD format"`
	To    string `json:"to,omitempty" jsonschema:"Inclusive UTC end date in YYYY-MM-DD format"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of resources to return (1-100, default 10)"`
}

type AnalyzeStatusCodesInput struct {
	Path string `json:"path" jsonschema:"Log source: local .log/.txt file, glob pattern, or HTTP(S) URL"`
	From string `json:"from,omitempty" jsonschema:"Inclusive UTC start date in YYYY-MM-DD format"`
	To   string `json:"to,omitempty" jsonschema:"Inclusive UTC end date in YYYY-MM-DD format"`
}

type InspectLogSourcesInput struct {
	Path string `json:"path" jsonschema:"Log source: local .log/.txt file, glob pattern, or HTTP(S) URL"`
}

type RenderReportInput struct {
	Path   string `json:"path" jsonschema:"Log source: local .log/.txt file, glob pattern, or HTTP(S) URL"`
	From   string `json:"from,omitempty" jsonschema:"Inclusive UTC start date in YYYY-MM-DD format"`
	To     string `json:"to,omitempty" jsonschema:"Inclusive UTC end date in YYYY-MM-DD format"`
	Format string `json:"format,omitempty" jsonschema:"Report format: json or markdown (default markdown)"`
	TopN   int    `json:"top_n,omitempty" jsonschema:"Number of top resources to include (1-100, default 10)"`
}

type WarningOutput struct {
	Total     int      `json:"total" jsonschema:"Total number of malformed log lines skipped"`
	Samples   []string `json:"samples" jsonschema:"Bounded sample of warning messages"`
	Truncated bool     `json:"truncated" jsonschema:"Whether additional warning samples were omitted"`
}

type AnalyzeLogsOutput struct {
	Sources             []string              `json:"sources" jsonschema:"Resolved source names"`
	From                string                `json:"from,omitempty" jsonschema:"Applied inclusive start date filter"`
	To                  string                `json:"to,omitempty" jsonschema:"Applied inclusive end date filter"`
	TotalRequestsCount  int                   `json:"totalRequestsCount" jsonschema:"Total matched requests"`
	ResponseSizeInBytes report.ResponseSize   `json:"responseSizeInBytes" jsonschema:"Response size statistics in bytes"`
	Resources           []report.ResourceStat `json:"resources" jsonschema:"Top requested resources"`
	ResponseCodes       []report.ResponseCode `json:"responseCodes" jsonschema:"Sorted HTTP response code distribution"`
	Warnings            WarningOutput         `json:"warnings" jsonschema:"Malformed log line warnings"`
}

type TopResourcesOutput struct {
	Sources            []string              `json:"sources" jsonschema:"Resolved source names"`
	From               string                `json:"from,omitempty" jsonschema:"Applied inclusive start date filter"`
	To                 string                `json:"to,omitempty" jsonschema:"Applied inclusive end date filter"`
	TotalRequestsCount int                   `json:"totalRequestsCount" jsonschema:"Total matched requests"`
	Resources          []report.ResourceStat `json:"resources" jsonschema:"Most requested resources in deterministic order"`
	Warnings           WarningOutput         `json:"warnings" jsonschema:"Malformed log line warnings"`
}

type StatusClassCount struct {
	Class string `json:"class" jsonschema:"HTTP status class (1xx-5xx)"`
	Count int    `json:"count" jsonschema:"Total responses in this status class"`
}

type AnalyzeStatusCodesOutput struct {
	Sources            []string              `json:"sources" jsonschema:"Resolved source names"`
	From               string                `json:"from,omitempty" jsonschema:"Applied inclusive start date filter"`
	To                 string                `json:"to,omitempty" jsonschema:"Applied inclusive end date filter"`
	TotalRequestsCount int                   `json:"totalRequestsCount" jsonschema:"Total matched requests"`
	ResponseCodes      []report.ResponseCode `json:"responseCodes" jsonschema:"Sorted HTTP response code distribution"`
	Classes            []StatusClassCount    `json:"classes" jsonschema:"Response counts grouped by HTTP status class"`
	Warnings           WarningOutput         `json:"warnings" jsonschema:"Malformed log line warnings"`
}

type SourceInfo struct {
	Name string `json:"name" jsonschema:"Source name or URL"`
	Type string `json:"type" jsonschema:"Resolved source type: file or http"`
}

type InspectLogSourcesOutput struct {
	Path    string       `json:"path" jsonschema:"Input source spec passed to the tool"`
	Kind    string       `json:"kind" jsonschema:"Input spec kind: file, glob, or http"`
	Sources []SourceInfo `json:"sources" jsonschema:"Resolved sources"`
	Count   int          `json:"count" jsonschema:"Number of resolved sources"`
}

type RenderReportOutput struct {
	Format   string        `json:"format" jsonschema:"Rendered report format"`
	Sources  []string      `json:"sources" jsonschema:"Resolved source names"`
	Content  string        `json:"content" jsonschema:"Rendered report content"`
	Warnings WarningOutput `json:"warnings" jsonschema:"Malformed log line warnings"`
}

type service struct {
	policy         *pathPolicy
	timeout        time.Duration
	maxSourceBytes int64
}

type analysisOutcome struct {
	result   app.AnalysisResult
	warnings app.WarningSummary
	from     string
	to       string
}

func (s *service) analyze(
	ctx context.Context,
	rawPath, from, to string,
	topN int,
) (analysisOutcome, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if strings.TrimSpace(rawPath) == "" {
		return analysisOutcome{}, errors.New("path is required")
	}
	if _, err := filter.NewDateRange(from, to); err != nil {
		return analysisOutcome{}, fmt.Errorf("invalid date filter: %w", err)
	}
	if err := s.policy.validateSpec(rawPath); err != nil {
		return analysisOutcome{}, err
	}

	sources, err := source.Resolve(rawPath)
	if err != nil {
		return analysisOutcome{}, fmt.Errorf("failed to resolve log source: %w", err)
	}
	if err := s.policy.checkResolved(sources); err != nil {
		return analysisOutcome{}, err
	}

	cfg := config.Config{Path: rawPath, From: from, To: to}
	warnings := app.NewWarningCollector(warningSampleLimit)
	result, err := app.AnalyzeWithOptions(ctx, cfg, warnings, app.AnalyzeOptions{
		TopResourcesLimit: topN,
		MaxSourceBytes:    s.maxSourceBytes,
	})
	warnings.Flush()
	if err != nil {
		return analysisOutcome{}, err
	}

	return analysisOutcome{
		result:   result,
		warnings: warnings.Summary(),
		from:     from,
		to:       to,
	}, nil
}

func (s *service) handleAnalyzeLogs(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	input AnalyzeLogsInput,
) (*sdk.CallToolResult, AnalyzeLogsOutput, error) {
	topN, err := normalizeTopN(input.TopN)
	if err != nil {
		return nil, AnalyzeLogsOutput{}, err
	}
	outcome, err := s.analyze(ctx, input.Path, input.From, input.To, topN)
	if err != nil {
		return nil, AnalyzeLogsOutput{}, err
	}

	data := report.FromAnalysis(outcome.result.Sources, outcome.result.Stats)
	return nil, AnalyzeLogsOutput{
		Sources:             data.Files,
		From:                outcome.from,
		To:                  outcome.to,
		TotalRequestsCount:  data.TotalRequestsCount,
		ResponseSizeInBytes: data.ResponseSizeInBytes,
		Resources:           data.Resources,
		ResponseCodes:       data.ResponseCodes,
		Warnings:            toWarningOutput(outcome.warnings),
	}, nil
}

func (s *service) handleGetTopResources(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	input TopResourcesInput,
) (*sdk.CallToolResult, TopResourcesOutput, error) {
	limit, err := normalizeTopN(input.Limit)
	if err != nil {
		return nil, TopResourcesOutput{}, err
	}
	outcome, err := s.analyze(ctx, input.Path, input.From, input.To, limit)
	if err != nil {
		return nil, TopResourcesOutput{}, err
	}

	data := report.FromAnalysis(outcome.result.Sources, outcome.result.Stats)
	return nil, TopResourcesOutput{
		Sources:            data.Files,
		From:               outcome.from,
		To:                 outcome.to,
		TotalRequestsCount: data.TotalRequestsCount,
		Resources:          data.Resources,
		Warnings:           toWarningOutput(outcome.warnings),
	}, nil
}

func (s *service) handleAnalyzeStatusCodes(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	input AnalyzeStatusCodesInput,
) (*sdk.CallToolResult, AnalyzeStatusCodesOutput, error) {
	outcome, err := s.analyze(ctx, input.Path, input.From, input.To, defaultTopN)
	if err != nil {
		return nil, AnalyzeStatusCodesOutput{}, err
	}

	data := report.FromAnalysis(outcome.result.Sources, outcome.result.Stats)
	return nil, AnalyzeStatusCodesOutput{
		Sources:            data.Files,
		From:               outcome.from,
		To:                 outcome.to,
		TotalRequestsCount: data.TotalRequestsCount,
		ResponseCodes:      data.ResponseCodes,
		Classes:            buildStatusClasses(data.ResponseCodes),
		Warnings:           toWarningOutput(outcome.warnings),
	}, nil
}

func (s *service) handleInspectLogSources(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	input InspectLogSourcesInput,
) (*sdk.CallToolResult, InspectLogSourcesOutput, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if strings.TrimSpace(input.Path) == "" {
		return nil, InspectLogSourcesOutput{}, errors.New("path is required")
	}
	if err := s.policy.validateSpec(input.Path); err != nil {
		return nil, InspectLogSourcesOutput{}, err
	}

	sources, err := source.Resolve(input.Path)
	if err != nil {
		return nil, InspectLogSourcesOutput{}, fmt.Errorf("failed to resolve log source: %w", err)
	}
	if err := s.policy.checkResolved(sources); err != nil {
		return nil, InspectLogSourcesOutput{}, err
	}

	kind := "file"
	_, isHTTP := extractURIScheme(input.Path)
	if isHTTP {
		kind = "http"
	} else if hasGlobMeta(input.Path) {
		kind = "glob"
	}

	infos := make([]SourceInfo, 0, len(sources))
	for _, src := range sources {
		name := src.Name()
		sourceType := "file"
		if scheme, ok := extractURIScheme(name); ok && (scheme == "http" || scheme == "https") {
			sourceType = "http"
		} else {
			rc, err := src.Open(ctx)
			if err != nil {
				return nil, InspectLogSourcesOutput{}, fmt.Errorf("inspect source %q: %w", name, err)
			}
			if err := rc.Close(); err != nil {
				return nil, InspectLogSourcesOutput{}, fmt.Errorf("close source %q: %w", name, err)
			}
		}
		infos = append(infos, SourceInfo{Name: name, Type: sourceType})
	}

	return nil, InspectLogSourcesOutput{
		Path:    input.Path,
		Kind:    kind,
		Sources: infos,
		Count:   len(infos),
	}, nil
}

func (s *service) handleRenderReport(
	ctx context.Context,
	_ *sdk.CallToolRequest,
	input RenderReportInput,
) (*sdk.CallToolResult, RenderReportOutput, error) {
	format := strings.ToLower(strings.TrimSpace(input.Format))
	if format == "" {
		format = config.FormatMarkdown
	}
	if format != config.FormatJSON && format != config.FormatMarkdown {
		return nil, RenderReportOutput{}, fmt.Errorf("unsupported format %q: must be json or markdown", input.Format)
	}

	topN, err := normalizeTopN(input.TopN)
	if err != nil {
		return nil, RenderReportOutput{}, err
	}
	outcome, err := s.analyze(ctx, input.Path, input.From, input.To, topN)
	if err != nil {
		return nil, RenderReportOutput{}, err
	}

	data := report.FromAnalysis(outcome.result.Sources, outcome.result.Stats)
	payload, err := report.Render(data, format)
	if err != nil {
		return nil, RenderReportOutput{}, err
	}

	return nil, RenderReportOutput{
		Format:   format,
		Sources:  data.Files,
		Content:  string(payload),
		Warnings: toWarningOutput(outcome.warnings),
	}, nil
}

func normalizeTopN(value int) (int, error) {
	if value == 0 {
		return defaultTopN, nil
	}
	if value < 1 || value > maxTopN {
		return 0, fmt.Errorf("top_n/limit must be between 1 and %d, got %d", maxTopN, value)
	}
	return value, nil
}

func toWarningOutput(summary app.WarningSummary) WarningOutput {
	samples := append([]string{}, summary.Samples...)
	return WarningOutput{
		Total:     summary.Total,
		Samples:   samples,
		Truncated: summary.Truncated,
	}
}

func buildStatusClasses(codes []report.ResponseCode) []StatusClassCount {
	var counts [5]int
	for _, code := range codes {
		class := code.Status / 100
		if class >= 1 && class <= 5 {
			counts[class-1] += code.Count
		}
	}

	classes := make([]StatusClassCount, 0, len(counts))
	for i, count := range counts {
		classes = append(classes, StatusClassCount{
			Class: fmt.Sprintf("%dxx", i+1),
			Count: count,
		})
	}
	return classes
}

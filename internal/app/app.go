package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/exitcode"
	"github.com/enott2912-beep/faultscope/internal/filter"
	"github.com/enott2912-beep/faultscope/internal/parser"
	"github.com/enott2912-beep/faultscope/internal/report"
	"github.com/enott2912-beep/faultscope/internal/source"
	"github.com/enott2912-beep/faultscope/internal/stats"
	"github.com/enott2912-beep/faultscope/internal/tui"
)

const (
	ExitOK            = 0
	ExitInternalError = 1
	ExitUsageError    = 2
)

type AnalysisResult struct {
	Sources []string
	Stats   stats.Stats
}

type tuiRunner func(ctx context.Context, data tui.Data) error

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return run(ctx, args, stdout, stderr, func(ctx context.Context, data tui.Data) error {
		return tui.Run(ctx, data)
	})
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, launchTUI tuiRunner) int {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	cfg, err := config.ParseArgs(args, stdout)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "invalid arguments: %v\n", err)
		return ExitUsageError
	}

	if err := config.Validate(cfg); err != nil {
		_, _ = fmt.Fprintf(stderr, "invalid configuration: %v\n", err)
		return ExitUsageError
	}

	if cfg.TUI {
		return runInteractive(ctx, cfg, stderr, launchTUI)
	}

	result, err := Analyze(ctx, cfg, stderr)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return classifyError(err)
	}

	if err := writeReport(cfg, result); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return classifyError(err)
	}

	return ExitOK
}

func runInteractive(ctx context.Context, cfg config.Config, stderr io.Writer, launchTUI tuiRunner) int {
	warnings := NewWarningCollector(maxRetainedWarnings)
	result, err := Analyze(ctx, cfg, warnings)
	warnings.Flush()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return classifyError(err)
	}

	if cfg.HasOutput() {
		if err := writeReport(cfg, result); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return classifyError(err)
		}
	}

	data := buildTUIData(cfg, result, warnings.Summary())
	if err := launchTUI(ctx, data); err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to run TUI: %v\n", err)
		return ExitInternalError
	}

	return ExitOK
}

func writeReport(cfg config.Config, result AnalysisResult) error {
	payload, err := report.Render(report.FromAnalysis(result.Sources, result.Stats), cfg.Format)
	if err != nil {
		return fmt.Errorf("failed to generate report: %w", err)
	}

	if err := report.WriteFile(cfg.Output, payload); err != nil {
		return fmt.Errorf("failed to write report: %w", err)
	}

	return nil
}

func buildTUIData(cfg config.Config, result AnalysisResult, warnings WarningSummary) tui.Data {
	resources := make([]tui.ResourceStat, 0, len(result.Stats.Resources))
	for _, r := range result.Stats.Resources {
		resources = append(resources, tui.ResourceStat{
			Resource: r.Resource,
			Count:    r.Count,
		})
	}

	codes := make([]tui.ResponseCode, 0, len(result.Stats.ResponseCodes))
	for _, c := range result.Stats.ResponseCodes {
		codes = append(codes, tui.ResponseCode{
			Status: c.Status,
			Count:  c.Count,
		})
	}

	reportPath := ""
	if cfg.HasOutput() {
		reportPath = cfg.Output
	}

	return tui.Data{
		Sources:       append([]string{}, result.Sources...),
		From:          cfg.From,
		To:            cfg.To,
		TotalRequests: result.Stats.TotalRequests,
		ResponseSize: tui.ResponseSize{
			Average: result.Stats.ResponseSize.Average,
			Max:     result.Stats.ResponseSize.Max,
			P95:     result.Stats.ResponseSize.P95,
		},
		Resources:     resources,
		ResponseCodes: codes,
		Warnings: tui.WarningSummary{
			Total:     warnings.Total,
			Samples:   warnings.Samples,
			Truncated: warnings.Truncated,
		},
		ReportPath: reportPath,
	}
}

type AnalyzeOptions struct {
	TopResourcesLimit int
	MaxSourceBytes    int64
}

func Analyze(ctx context.Context, cfg config.Config, warningOut io.Writer) (AnalysisResult, error) {
	return AnalyzeWithOptions(ctx, cfg, warningOut, AnalyzeOptions{})
}

func AnalyzeWithOptions(
	ctx context.Context,
	cfg config.Config,
	warningOut io.Writer,
	opts AnalyzeOptions,
) (AnalysisResult, error) {
	dateFilter, err := filter.NewDateRange(cfg.From, cfg.To)
	if err != nil {
		return AnalysisResult{}, fmt.Errorf("invalid date filter: %w", err)
	}

	sources, err := source.Resolve(cfg.Path)
	if err != nil {
		return AnalysisResult{}, fmt.Errorf("failed to resolve log source: %w", err)
	}
	return analyzeSources(ctx, sources, dateFilter, warningOut, opts)
}

func AnalyzeSources(
	ctx context.Context,
	sources []source.Source,
	cfg config.Config,
	warningOut io.Writer,
	opts AnalyzeOptions,
) (AnalysisResult, error) {
	dateFilter, err := filter.NewDateRange(cfg.From, cfg.To)
	if err != nil {
		return AnalysisResult{}, fmt.Errorf("invalid date filter: %w", err)
	}
	return analyzeSources(ctx, sources, dateFilter, warningOut, opts)
}

func analyzeSources(
	ctx context.Context,
	sources []source.Source,
	dateFilter filter.DateFilter,
	warningOut io.Writer,
	opts AnalyzeOptions,
) (AnalysisResult, error) {
	if warningOut == nil {
		warningOut = io.Discard
	}

	agg := stats.NewAggregator()
	if opts.TopResourcesLimit > 0 {
		agg = stats.NewAggregatorWithLimit(opts.TopResourcesLimit)
	}
	sourceNames := make([]string, 0, len(sources))
	for _, src := range sources {
		if err := readSourceWithLimit(ctx, src, dateFilter, agg, warningOut, opts.MaxSourceBytes); err != nil {
			return AnalysisResult{}, fmt.Errorf("failed to read source %q: %w", src.Name(), err)
		}
		sourceNames = append(sourceNames, src.Name())
	}

	return AnalysisResult{
		Sources: sourceNames,
		Stats:   agg.Result(),
	}, nil
}

func classifyError(err error) int {
	if errors.Is(err, context.Canceled) {
		return ExitInternalError
	}
	if exitcode.IsUsage(err) {
		return ExitUsageError
	}
	return ExitInternalError
}

func readSource(
	ctx context.Context,
	src source.Source,
	dateFilter filter.DateFilter,
	agg *stats.Aggregator,
	warningOut io.Writer,
) (err error) {
	return readSourceWithLimit(ctx, src, dateFilter, agg, warningOut, 0)
}

func readSourceWithLimit(
	ctx context.Context,
	src source.Source,
	dateFilter filter.DateFilter,
	agg *stats.Aggregator,
	warningOut io.Writer,
	maxBytes int64,
) (err error) {
	rc, err := src.Open(ctx)
	if err != nil {
		return err
	}
	defer func() {
		closeErr := rc.Close()
		if err == nil && closeErr != nil {
			err = closeErr
		}
	}()

	var reader io.Reader = rc
	if maxBytes > 0 {
		reader = &sourceLimitReader{r: rc, max: maxBytes}
	}

	return consumeStream(ctx, reader, src.Name(), dateFilter, agg, warningOut)
}

func consumeStream(
	ctx context.Context,
	r io.Reader,
	sourceName string,
	dateFilter filter.DateFilter,
	agg *stats.Aggregator,
	warningOut io.Writer,
) error {
	if warningOut == nil {
		warningOut = io.Discard
	}

	return parser.ParseContext(
		ctx,
		r,
		func(record parser.LogRecord) error {
			if dateFilter.Match(record.Timestamp) {
				agg.Add(record)
			}
			return nil
		},
		func(line int, err error) {
			_, _ = fmt.Fprintf(warningOut, "warning: %s (line %d): %v\n", sourceName, line, err)
		},
	)
}

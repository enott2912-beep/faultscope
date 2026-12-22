package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"

	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/filter"
	"github.com/enott2912-beep/faultscope/internal/parser"
	"github.com/enott2912-beep/faultscope/internal/report"
	"github.com/enott2912-beep/faultscope/internal/source"
	"github.com/enott2912-beep/faultscope/internal/stats"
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

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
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

	result, err := Analyze(ctx, cfg, stderr)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return classifyError(err)
	}

	payload, err := report.Render(report.FromAnalysis(result.Sources, result.Stats), cfg.Format)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to generate report: %v\n", err)
		return classifyError(err)
	}

	if err := report.WriteFile(cfg.Output, payload); err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to write report: %v\n", err)
		return classifyError(err)
	}

	return ExitOK
}

func Analyze(ctx context.Context, cfg config.Config, warningOut io.Writer) (AnalysisResult, error) {
	if warningOut == nil {
		warningOut = io.Discard
	}

	dateFilter, err := filter.NewDateRange(cfg.From, cfg.To)
	if err != nil {
		return AnalysisResult{}, fmt.Errorf("invalid date filter: %w", err)
	}

	sources, err := source.Resolve(cfg.Path)
	if err != nil {
		return AnalysisResult{}, fmt.Errorf("failed to resolve log source: %w", err)
	}

	agg := stats.NewAggregator()
	sourceNames := make([]string, 0, len(sources))
	for _, src := range sources {
		if err := readSource(ctx, src, dateFilter, agg, warningOut); err != nil {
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

	expectedErrors := []error{
		os.ErrNotExist,
		os.ErrPermission,
		os.ErrExist,
		report.ErrOutputExists,
		filter.ErrInvalidDate,
		filter.ErrInvalidDateRange,
		source.ErrEmptySourcePath,
		source.ErrUnsupportedScheme,
		source.ErrInvalidURL,
		source.ErrIsDirectory,
		source.ErrUnsupportedFileExtension,
		source.ErrInvalidGlobPattern,
		source.ErrNoGlobMatches,
		source.ErrUnexpectedHTTPStatus,
	}
	for _, target := range expectedErrors {
		if errors.Is(err, target) {
			return ExitUsageError
		}
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) {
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

	return consumeStream(rc, src.Name(), dateFilter, agg, warningOut)
}

func consumeStream(
	r io.Reader,
	sourceName string,
	dateFilter filter.DateFilter,
	agg *stats.Aggregator,
	warningOut io.Writer,
) error {
	if warningOut == nil {
		warningOut = io.Discard
	}

	return parser.Parse(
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

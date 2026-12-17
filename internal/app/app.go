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
	"github.com/enott2912-beep/faultscope/internal/parser"
	"github.com/enott2912-beep/faultscope/internal/source"
)

const (
	ExitOK            = 0
	ExitInternalError = 1
	ExitUsageError    = 2
)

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
		fmt.Fprintf(stderr, "invalid arguments: %v\n", err)
		return ExitUsageError
	}

	if err := config.Validate(cfg); err != nil {
		fmt.Fprintf(stderr, "invalid configuration: %v\n", err)
		return ExitUsageError
	}

	sources, err := source.Resolve(cfg.Path)
	if err != nil {
		fmt.Fprintf(stderr, "failed to resolve log source: %v\n", err)
		return classifySourceError(err)
	}

	for _, src := range sources {
		if err := readSource(ctx, src, stderr); err != nil {
			fmt.Fprintf(stderr, "failed to read source %q: %v\n", src.Name(), err)
			return classifySourceError(err)
		}
	}

	return ExitOK
}

func classifySourceError(err error) int {
	if errors.Is(err, context.Canceled) {
		return ExitInternalError
	}

	expectedErrors := []error{
		os.ErrNotExist,
		os.ErrPermission,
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

func readSource(ctx context.Context, src source.Source, warningOut io.Writer) (err error) {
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

	return consumeStream(rc, src.Name(), warningOut)
}

func consumeStream(r io.Reader, sourceName string, warningOut io.Writer) error {
	if warningOut == nil {
		warningOut = io.Discard
	}

	return parser.Parse(r, nil, func(line int, err error) {
		fmt.Fprintf(warningOut, "warning: %s (line %d): %v\n", sourceName, line, err)
	})
}

package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/source"
)

const (
	ExitOK           = 0
	ExitRuntimeError = 1
	ExitUsageError   = 2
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
		return ExitRuntimeError
	}

	for _, src := range sources {
		if err := readSource(ctx, src); err != nil {
			fmt.Fprintf(stderr, "failed to read source %q: %v\n", src.Name(), err)
			return ExitRuntimeError
		}
	}

	return ExitOK
}

func readSource(ctx context.Context, src source.Source) (err error) {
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

	return consumeStream(rc)
}

func consumeStream(r io.Reader) error {
	_, err := io.Copy(io.Discard, r)
	return err
}

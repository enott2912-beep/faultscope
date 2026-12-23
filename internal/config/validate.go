package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrEmptyPath           = errors.New("path is required")
	ErrEmptyOutput         = errors.New("output path is required")
	ErrUnsupportedFormat   = errors.New("unsupported format: must be json or markdown")
	ErrExtensionMismatch   = errors.New("output file extension does not match format")
	ErrOutputAlreadyExists = errors.New("output file already exists")
	ErrOutputDirNotFound   = errors.New("output parent directory does not exist")
	ErrInvalidDate         = errors.New("invalid date format: expected YYYY-MM-DD")
	ErrInvalidDateRange    = errors.New("invalid date range: 'from' must not be after 'to'")
)

func Validate(cfg Config) error {
	if strings.TrimSpace(cfg.Path) == "" {
		return ErrEmptyPath
	}

	hasOutput := strings.TrimSpace(cfg.Output) != ""
	if !cfg.TUI || hasOutput {
		if cfg.Format != FormatJSON && cfg.Format != FormatMarkdown {
			return fmt.Errorf("%w: %q", ErrUnsupportedFormat, cfg.Format)
		}

		if !hasOutput {
			return ErrEmptyOutput
		}

		if !hasMatchingExtension(cfg.Output, cfg.Format) {
			return fmt.Errorf("%w: format %q cannot be written to %q", ErrExtensionMismatch, cfg.Format, cfg.Output)
		}

		if err := validateOutputPath(cfg.Output); err != nil {
			return err
		}
	}

	if err := validateDateRange(cfg.From, cfg.To); err != nil {
		return err
	}

	return nil
}

func hasMatchingExtension(outputPath, format string) bool {
	base := filepath.Base(outputPath)
	rawExt := filepath.Ext(base)
	if rawExt == "" || strings.TrimSuffix(base, rawExt) == "" {
		return false
	}

	ext := strings.ToLower(rawExt)
	switch format {
	case FormatJSON:
		return ext == ".json"
	case FormatMarkdown:
		return ext == ".md"
	default:
		return false
	}
}

func validateOutputPath(outputPath string) error {
	parentDir := filepath.Dir(outputPath)
	dirInfo, err := os.Stat(parentDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrOutputDirNotFound, parentDir)
		}
		return fmt.Errorf("check output parent directory %q: %w", parentDir, err)
	}
	if !dirInfo.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrOutputDirNotFound, parentDir)
	}

	_, err = os.Stat(outputPath)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrOutputAlreadyExists, outputPath)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check output path %q: %w", outputPath, err)
	}

	return nil
}

func validateDateRange(fromStr, toStr string) error {
	var (
		fromTime time.Time
		toTime   time.Time
		hasFrom  bool
		hasTo    bool
		err      error
	)

	if fromStr != "" {
		fromTime, err = time.Parse(DateLayout, fromStr)
		if err != nil {
			return fmt.Errorf("%w: --from=%q", ErrInvalidDate, fromStr)
		}
		hasFrom = true
	}

	if toStr != "" {
		toTime, err = time.Parse(DateLayout, toStr)
		if err != nil {
			return fmt.Errorf("%w: --to=%q", ErrInvalidDate, toStr)
		}
		hasTo = true
	}

	if hasFrom && hasTo && fromTime.After(toTime) {
		return fmt.Errorf("%w: from (%s) > to (%s)", ErrInvalidDateRange, fromStr, toStr)
	}

	return nil
}

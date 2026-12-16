package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrEmptySourcePath          = errors.New("source path is empty")
	ErrUnsupportedScheme        = errors.New("unsupported URL scheme: expected http or https")
	ErrInvalidURL               = errors.New("invalid HTTP source URL")
	ErrIsDirectory              = errors.New("source path is a directory, not a file")
	ErrUnsupportedFileExtension = errors.New("unsupported file extension: expected .log or .txt")
	ErrInvalidGlobPattern       = errors.New("invalid glob pattern")
	ErrNoGlobMatches            = errors.New("no files matched glob pattern")
	ErrUnexpectedHTTPStatus     = errors.New("unexpected HTTP response status")
)

type Source interface {
	Name() string
	Open(ctx context.Context) (io.ReadCloser, error)
}

type resolveOptions struct {
	httpClient *http.Client
}

type Option func(*resolveOptions)

func WithHTTPClient(client *http.Client) Option {
	return func(o *resolveOptions) {
		o.httpClient = client
	}
}

func Resolve(rawPath string, opts ...Option) ([]Source, error) {
	if strings.TrimSpace(rawPath) == "" {
		return nil, ErrEmptySourcePath
	}

	var cfg resolveOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if scheme, hasScheme := extractURIScheme(rawPath); hasScheme {
		switch scheme {
		case "http", "https":
			parsed, err := url.ParseRequestURI(rawPath)
			if err != nil || parsed.Host == "" {
				return nil, fmt.Errorf("%w: %q", ErrInvalidURL, rawPath)
			}
			return []Source{NewHTTPSource(rawPath, cfg.httpClient)}, nil
		default:
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedScheme, scheme)
		}
	}

	if info, err := os.Stat(rawPath); err == nil && !info.IsDir() {
		return []Source{NewFileSource(rawPath)}, nil
	}

	if hasGlobMeta(rawPath) {
		return ExpandGlob(rawPath)
	}

	return []Source{NewFileSource(rawPath)}, nil
}

func extractURIScheme(raw string) (string, bool) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", false
	}
	candidate := raw[:idx]
	for i := 0; i < len(candidate); i++ {
		ch := candidate[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		isExtra := ch == '+' || ch == '-' || ch == '.'
		if i == 0 && !isAlpha {
			return "", false
		}
		if !isAlpha && !isDigit && !isExtra {
			return "", false
		}
	}
	return strings.ToLower(candidate), true
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func isSupportedLocalFile(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".log" || ext == ".txt"
}

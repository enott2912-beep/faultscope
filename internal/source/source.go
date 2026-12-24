package source

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

var (
	ErrEmptySourcePath          = exitcode.Usage("source path is empty")
	ErrUnsupportedScheme        = exitcode.Usage("unsupported URL scheme: expected http or https")
	ErrInvalidURL               = exitcode.Usage("invalid HTTP source URL")
	ErrIsDirectory              = exitcode.Usage("source path is a directory, not a file")
	ErrUnsupportedFileExtension = exitcode.Usage("unsupported file extension: expected .log or .txt")
	ErrInvalidGlobPattern       = exitcode.Usage("invalid glob pattern")
	ErrNoGlobMatches            = exitcode.Usage("no files matched glob pattern")
	ErrUnexpectedHTTPStatus     = exitcode.Usage("unexpected HTTP response status")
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

	if scheme, hasScheme := ExtractURIScheme(rawPath); hasScheme {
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

	if HasGlobMeta(rawPath) {
		return ExpandGlob(rawPath)
	}

	return []Source{NewFileSource(rawPath)}, nil
}

func Kind(raw string) string {
	if scheme, ok := ExtractURIScheme(raw); ok && (scheme == "http" || scheme == "https") {
		return "http"
	}
	if HasGlobMeta(raw) {
		return "glob"
	}
	return "file"
}

func ExtractURIScheme(raw string) (string, bool) {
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

func HasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func isSupportedLocalFile(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".log" || ext == ".txt"
}

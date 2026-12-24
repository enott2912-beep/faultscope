package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

const DefaultHTTPTimeout = 30 * time.Second

type HTTPSource struct {
	rawURL string
	client *http.Client
}

func NewHTTPSource(rawURL string, client *http.Client) *HTTPSource {
	if client == nil {
		client = &http.Client{Timeout: DefaultHTTPTimeout}
	}
	return &HTTPSource{
		rawURL: rawURL,
		client: client,
	}
}

func (s *HTTPSource) Name() string {
	return s.rawURL
}

func (s *HTTPSource) Open(ctx context.Context) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		wrapped := fmt.Errorf("fetch HTTP source %q: %w", s.rawURL, err)
		if errors.Is(err, context.Canceled) {
			return nil, wrapped
		}
		return nil, exitcode.WrapUsage(wrapped)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return nil, fmt.Errorf(
			"%w: %d %s for %q",
			ErrUnexpectedHTTPStatus,
			resp.StatusCode,
			http.StatusText(resp.StatusCode),
			s.rawURL,
		)
	}

	return resp.Body, nil
}

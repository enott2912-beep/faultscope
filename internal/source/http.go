package source

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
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
		return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch HTTP source %q: %w", s.rawURL, err)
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

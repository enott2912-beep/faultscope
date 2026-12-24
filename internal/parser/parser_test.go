package parser_test

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/parser"
)

const (
	validLine1 = `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api/v1/health HTTP/1.1" 200 42 "-" "curl/8.4.0"`
	validLine2 = `217.168.17.5 - - [03/Mar/2025:11:20:45 +0000] "POST /api/v1/orders HTTP/1.1" 201 512 "-" "Mozilla/5.0"`
	validLine3 = `80.91.33.133 - - [05/Mar/2025:14:35:01 +0000] "DELETE /api/v1/orders/7 HTTP/1.1" 204 0 "-" "Mozilla/5.0"`
)

func TestParseLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		line             string
		wantRemoteAddr   string
		wantTimestamp    string
		wantOffset       int
		wantMethod       string
		wantResource     string
		wantProtocol     string
		wantStatus       int
		wantResponseSize int64
	}{
		{
			name:             "valid IPv4 combined record",
			line:             validLine1,
			wantRemoteAddr:   "93.180.71.3",
			wantTimestamp:    "2025-03-01T08:05:32Z",
			wantOffset:       0,
			wantMethod:       "GET",
			wantResource:     "/api/v1/health",
			wantProtocol:     "HTTP/1.1",
			wantStatus:       200,
			wantResponseSize: 42,
		},
		{
			name:             "valid IPv6 record with timezone offset and zero response size",
			line:             `2001:db8::1 - bob [01/Mar/2025:13:35:32 +0530] "PROPFIND /dav/file%20name HTTP/2.0" 207 0 "https://example.com" "Agent/1.0"`,
			wantRemoteAddr:   "2001:db8::1",
			wantTimestamp:    "2025-03-01T08:05:32Z",
			wantOffset:       19800,
			wantMethod:       "PROPFIND",
			wantResource:     "/dav/file%20name",
			wantProtocol:     "HTTP/2.0",
			wantStatus:       207,
			wantResponseSize: 0,
		},
		{
			name:             "dash response size is treated as zero",
			line:             `127.0.0.1 - - [02/Mar/2025:09:12:10 -0500] "GET /downloads/item HTTP/1.0" 304 - "-" "Debian APT-HTTP/1.3"`,
			wantRemoteAddr:   "127.0.0.1",
			wantTimestamp:    "2025-03-02T14:12:10Z",
			wantOffset:       -18000,
			wantMethod:       "GET",
			wantResource:     "/downloads/item",
			wantProtocol:     "HTTP/1.0",
			wantStatus:       304,
			wantResponseSize: 0,
		},
		{
			name:             "method containing hyphen is accepted",
			line:             `10.0.0.1 - - [04/Mar/2025:10:00:00 +0000] "M-SEARCH /ssdp HTTP/1.1" 200 1024 "-" "SSDP/1.0"`,
			wantRemoteAddr:   "10.0.0.1",
			wantTimestamp:    "2025-03-04T10:00:00Z",
			wantOffset:       0,
			wantMethod:       "M-SEARCH",
			wantResource:     "/ssdp",
			wantProtocol:     "HTTP/1.1",
			wantStatus:       200,
			wantResponseSize: 1024,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parser.ParseLine(tc.line)
			if err != nil {
				t.Fatalf("ParseLine() unexpected error: %v", err)
			}

			wantAddr := netip.MustParseAddr(tc.wantRemoteAddr)
			if got.RemoteAddr != wantAddr {
				t.Errorf("RemoteAddr = %v, want %v", got.RemoteAddr, wantAddr)
			}

			wantTimestamp, err := time.Parse(time.RFC3339, tc.wantTimestamp)
			if err != nil {
				t.Fatalf("parse expected timestamp: %v", err)
			}
			if !got.Timestamp.Equal(wantTimestamp) {
				t.Errorf("Timestamp = %v, want %v", got.Timestamp, wantTimestamp)
			}
			_, gotOffset := got.Timestamp.Zone()
			if gotOffset != tc.wantOffset {
				t.Errorf("Timestamp offset = %d, want %d", gotOffset, tc.wantOffset)
			}

			if got.Method != tc.wantMethod {
				t.Errorf("Method = %q, want %q", got.Method, tc.wantMethod)
			}
			if got.Resource != tc.wantResource {
				t.Errorf("Resource = %q, want %q", got.Resource, tc.wantResource)
			}
			if got.Protocol != tc.wantProtocol {
				t.Errorf("Protocol = %q, want %q", got.Protocol, tc.wantProtocol)
			}
			if got.Status != tc.wantStatus {
				t.Errorf("Status = %d, want %d", got.Status, tc.wantStatus)
			}
			if got.ResponseSize != tc.wantResponseSize {
				t.Errorf("ResponseSize = %d, want %d", got.ResponseSize, tc.wantResponseSize)
			}
		})
	}
}

func TestParseLineMalformed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{name: "empty line", line: ""},
		{name: "arbitrary text", line: "not a log line"},
		{
			name: "invalid remote address",
			line: `not-an-ip - - [01/Mar/2025:08:05:32 +0000] "GET / HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "invalid calendar date",
			line: `93.180.71.3 - - [32/Mar/2025:08:05:32 +0000] "GET / HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "invalid timezone",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 GMT] "GET / HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "request without protocol",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "request with extra field",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api extra HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "empty request",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "" 400 0 "-" "-"`,
		},
		{
			name: "invalid method",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "G@T /api HTTP/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "resource with control character",
			line: "93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] \"GET /api\tfoo HTTP/1.1\" 200 42 \"-\" \"curl/8.4.0\"",
		},
		{
			name: "invalid protocol",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTX/1.1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "incomplete protocol version",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1" 200 42 "-" "curl/8.4.0"`,
		},
		{
			name: "status below valid range",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 099 42 "-" "curl/8.4.0"`,
		},
		{
			name: "status above valid range",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 600 42 "-" "curl/8.4.0"`,
		},
		{
			name: "non-numeric status",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" abc 42 "-" "curl/8.4.0"`,
		},
		{
			name: "non-numeric response size",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 abc "-" "curl/8.4.0"`,
		},
		{
			name: "negative response size",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 -5 "-" "curl/8.4.0"`,
		},
		{
			name: "response size overflow",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 999999999999999999999 "-" "curl/8.4.0"`,
		},
		{
			name: "missing referer and user agent",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 42`,
		},
		{
			name: "extra trailing field",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 42 "-" "curl/8.4.0" extra`,
		},
		{
			name: "unterminated user agent quote",
			line: `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /api HTTP/1.1" 200 42 "-" "curl/8.4.0`,
		},
		{
			name: "leading whitespace",
			line: " " + validLine1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := parser.ParseLine(tc.line)
			if err == nil {
				t.Fatal("ParseLine() expected error, got nil")
			}
			if !errors.Is(err, parser.ErrMalformedRecord) {
				t.Fatalf("ParseLine() error = %v, want %v", err, parser.ErrMalformedRecord)
			}
		})
	}
}

func TestParseContinuesAfterMalformedRecords(t *testing.T) {
	t.Parallel()

	input := strings.Join([]string{
		validLine1,
		"malformed line",
		validLine2,
		"",
		validLine3,
	}, "\n")

	var (
		gotResources []string
		warnings     []int
		warningErrs  []error
	)
	err := parser.Parse(
		strings.NewReader(input),
		func(record parser.LogRecord) error {
			gotResources = append(gotResources, record.Resource)
			return nil
		},
		func(line int, err error) {
			warnings = append(warnings, line)
			warningErrs = append(warningErrs, err)
		},
	)
	if err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}

	wantResources := []string{"/api/v1/health", "/api/v1/orders", "/api/v1/orders/7"}
	if len(gotResources) != len(wantResources) {
		t.Fatalf("parsed records = %v, want %v", gotResources, wantResources)
	}
	for i := range wantResources {
		if gotResources[i] != wantResources[i] {
			t.Errorf("record[%d] resource = %q, want %q", i, gotResources[i], wantResources[i])
		}
	}

	wantWarnings := []int{2, 4}
	if len(warnings) != len(wantWarnings) {
		t.Fatalf("warnings = %v, want line numbers %v", warnings, wantWarnings)
	}
	for i := range wantWarnings {
		if warnings[i] != wantWarnings[i] {
			t.Errorf("warning[%d] line = %d, want %d", i, warnings[i], wantWarnings[i])
		}
		if !errors.Is(warningErrs[i], parser.ErrMalformedRecord) {
			t.Errorf("warning[%d] error = %v, want %v", i, warningErrs[i], parser.ErrMalformedRecord)
		}
	}
}

func TestParseHandlesCRLFAndMissingTrailingNewline(t *testing.T) {
	t.Parallel()

	input := validLine1 + "\r\n" + validLine2
	var got []string
	if err := parser.Parse(strings.NewReader(input), func(record parser.LogRecord) error {
		got = append(got, record.Resource)
		return nil
	}, nil); err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}

	if len(got) != 2 || got[0] != "/api/v1/health" || got[1] != "/api/v1/orders" {
		t.Fatalf("parsed records = %v, want two valid records", got)
	}
}

func TestParseHandlesLongLine(t *testing.T) {
	t.Parallel()

	longResource := "/" + strings.Repeat("a", 128*1024)
	line := `127.0.0.1 - - [01/Mar/2025:08:05:32 +0000] "GET ` + longResource + ` HTTP/1.1" 200 10 "-" "curl/8.4.0"`

	var (
		parsed   int
		warnings int
	)
	err := parser.Parse(strings.NewReader(line+"\n"), func(record parser.LogRecord) error {
		parsed++
		if record.Resource != longResource {
			t.Errorf("Resource length = %d, want %d", len(record.Resource), len(longResource))
		}
		return nil
	}, func(int, error) {
		warnings++
	})
	if err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}
	if parsed != 1 || warnings != 0 {
		t.Fatalf("parsed = %d, warnings = %d, want 1 and 0", parsed, warnings)
	}
}

func TestParseStopsOnHandlerError(t *testing.T) {
	t.Parallel()

	handlerErr := errors.New("handler failed")
	input := validLine1 + "\n" + validLine2 + "\n"

	calls := 0
	err := parser.Parse(strings.NewReader(input), func(parser.LogRecord) error {
		calls++
		return handlerErr
	}, nil)
	if !errors.Is(err, handlerErr) {
		t.Fatalf("Parse() error = %v, want %v", err, handlerErr)
	}
	if calls != 1 {
		t.Fatalf("handler calls = %d, want 1", calls)
	}
}

type failingReader struct {
	data []byte
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestParseReturnsReaderError(t *testing.T) {
	t.Parallel()

	readErr := errors.New("connection reset")
	r := &failingReader{
		data: []byte(validLine1 + "\n"),
		err:  readErr,
	}

	parsed := 0
	err := parser.Parse(r, func(parser.LogRecord) error {
		parsed++
		return nil
	}, nil)
	if !errors.Is(err, readErr) {
		t.Fatalf("Parse() error = %v, want %v", err, readErr)
	}
	if parsed != 1 {
		t.Fatalf("parsed records = %d, want 1", parsed)
	}
}

func TestParseContextStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	parsed := 0
	err := parser.ParseContext(ctx, strings.NewReader(validLine1+"\n"+validLine2+"\n"), func(parser.LogRecord) error {
		parsed++
		cancel()
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ParseContext() error = %v, want %v", err, context.Canceled)
	}
	if parsed != 1 {
		t.Fatalf("parsed records = %d, want 1", parsed)
	}
}

func TestParseAllowsNilCallbacks(t *testing.T) {
	t.Parallel()

	input := validLine1 + "\nmalformed\n"
	if err := parser.Parse(strings.NewReader(input), nil, nil); err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}
}

var _ io.Reader = (*failingReader)(nil)

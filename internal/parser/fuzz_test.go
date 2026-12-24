package parser_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/parser"
)

func FuzzParseLine(f *testing.F) {
	seeds := []string{
		validLine1,
		validLine2,
		validLine3,
		`[::1] - - [01/Mar/2025:08:05:32 +0300] "GET /health?ok=1 HTTP/2.0" 200 - "-" "agent"`,
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.1" 200 42 "-" "curl/8.4.0"` + "\r",
		"",
		"garbage line",
		`93.180.71.3 - - [bad] "GET / HTTP/1.1" 200 42 "-" "ua"`,
		`999.1.1.1 - - [01/Mar/2025:08:05:32 +0000] "GET / HTTP/1.1" 200 42 "-" "ua"`,
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET / HTTP/1.1" 099 42 "-" "ua"`,
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET / HTTP/1.1" 200 -5 "-" "ua"`,
		`93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /a b HTTP/1.1" 200 42 "-" "ua"`,
		strings.Repeat("a", 4096),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, line string) {
		record, err := parser.ParseLine(line)
		if err != nil {
			if !errors.Is(err, parser.ErrMalformedRecord) {
				t.Fatalf("ParseLine(%q) error = %v, want ErrMalformedRecord", line, err)
			}
			return
		}

		if record.Status < 100 || record.Status > 599 {
			t.Fatalf("Status = %d out of range", record.Status)
		}
		if record.ResponseSize < 0 {
			t.Fatalf("ResponseSize = %d, want non-negative", record.ResponseSize)
		}
		if !record.RemoteAddr.IsValid() {
			t.Fatalf("RemoteAddr = %v, want valid address", record.RemoteAddr)
		}
		if record.Timestamp.IsZero() {
			t.Fatal("Timestamp is zero")
		}
		if record.Method == "" || record.Resource == "" || record.Protocol == "" {
			t.Fatalf("empty request field: %+v", record)
		}
		if strings.ContainsAny(record.Resource, " \t\r\n\x00") {
			t.Fatalf("Resource = %q contains whitespace or control characters", record.Resource)
		}
		if !strings.HasPrefix(record.Protocol, "HTTP/") {
			t.Fatalf("Protocol = %q, want HTTP/x.y", record.Protocol)
		}

		rebuilt := fmt.Sprintf(
			`%s - - [%s] "%s %s %s" %d %d "-" "ua"`,
			record.RemoteAddr.String(),
			record.Timestamp.Format("02/Jan/2006:15:04:05 -0700"),
			record.Method,
			record.Resource,
			record.Protocol,
			record.Status,
			record.ResponseSize,
		)
		reparsed, err := parser.ParseLine(rebuilt)
		if err != nil {
			t.Fatalf("rebuilt line %q failed to parse: %v (original %q)", rebuilt, err, line)
		}
		if reparsed.RemoteAddr != record.RemoteAddr ||
			!reparsed.Timestamp.Equal(record.Timestamp) ||
			reparsed.Method != record.Method ||
			reparsed.Resource != record.Resource ||
			reparsed.Protocol != record.Protocol ||
			reparsed.Status != record.Status ||
			reparsed.ResponseSize != record.ResponseSize {
			t.Fatalf("round-trip mismatch:\noriginal: %+v\nreparsed: %+v", record, reparsed)
		}
	})
}

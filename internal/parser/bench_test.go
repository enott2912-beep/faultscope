package parser_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/parser"
)

func BenchmarkParseLine(b *testing.B) {
	line := validLine1
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := parser.ParseLine(line); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseContext(b *testing.B) {
	const lines = 10_000
	input := bytes.Repeat([]byte(validLine1+"\n"), lines)
	handle := func(parser.LogRecord) error { return nil }

	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := parser.ParseContext(context.Background(), bytes.NewReader(input), handle, nil); err != nil {
			b.Fatal(err)
		}
	}
}

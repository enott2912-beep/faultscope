package stats_test

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/parser"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

func benchmarkRecords(n int) []parser.LogRecord {
	records := make([]parser.LogRecord, n)
	ts := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	for i := range records {
		records[i] = parser.LogRecord{
			RemoteAddr:   netip.MustParseAddr("93.180.71.3"),
			Timestamp:    ts,
			Method:       "GET",
			Resource:     fmt.Sprintf("/api/v1/resource/%d", i%50),
			Protocol:     "HTTP/1.1",
			Status:       200 + (i % 5),
			ResponseSize: int64(100 + i%2000),
		}
	}
	return records
}

func BenchmarkAggregatorAdd(b *testing.B) {
	records := benchmarkRecords(1000)
	var sink *stats.Aggregator

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		agg := stats.NewAggregator()
		for _, record := range records {
			agg.Add(record)
		}
		sink = agg
	}
	_ = sink
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(records)), "ns/record")
}

func BenchmarkAggregatorResult(b *testing.B) {
	agg := stats.NewAggregator()
	for _, record := range benchmarkRecords(10_000) {
		agg.Add(record)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		result := agg.Result()
		if result.TotalRequests != 10_000 {
			b.Fatalf("TotalRequests = %d, want 10000", result.TotalRequests)
		}
	}
}

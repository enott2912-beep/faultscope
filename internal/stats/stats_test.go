package stats_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/parser"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

func TestAggregatorEmpty(t *testing.T) {
	t.Parallel()

	got := stats.NewAggregator().Result()
	if got.TotalRequests != 0 {
		t.Fatalf("TotalRequests = %d, want 0", got.TotalRequests)
	}
	if got.ResponseSize != (stats.ResponseSizeStats{}) {
		t.Fatalf("ResponseSize = %+v, want zero value", got.ResponseSize)
	}
	if got.Resources == nil || len(got.Resources) != 0 {
		t.Fatalf("Resources = %#v, want non-nil empty slice", got.Resources)
	}
	if got.ResponseCodes == nil || len(got.ResponseCodes) != 0 {
		t.Fatalf("ResponseCodes = %#v, want non-nil empty slice", got.ResponseCodes)
	}
}

func TestAggregatorSingleRecord(t *testing.T) {
	t.Parallel()

	agg := stats.NewAggregator()
	agg.Add(parser.LogRecord{
		Resource:     "/health",
		Status:       200,
		ResponseSize: 42,
	})

	got := agg.Result()
	wantSize := stats.ResponseSizeStats{Average: 42, Max: 42, P95: 42}
	if got.TotalRequests != 1 {
		t.Fatalf("TotalRequests = %d, want 1", got.TotalRequests)
	}
	if got.ResponseSize != wantSize {
		t.Fatalf("ResponseSize = %+v, want %+v", got.ResponseSize, wantSize)
	}
	if !slices.Equal(got.Resources, []stats.ResourceStat{{Resource: "/health", Count: 1}}) {
		t.Fatalf("Resources = %+v, want [/health:1]", got.Resources)
	}
	if !slices.Equal(got.ResponseCodes, []stats.ResponseCodeStat{{Status: 200, Count: 1}}) {
		t.Fatalf("ResponseCodes = %+v, want [200:1]", got.ResponseCodes)
	}
}

func TestAggregatorNearestRankP95AndMax(t *testing.T) {
	t.Parallel()

	sequence := func(n int) []int64 {
		values := make([]int64, n)
		for i := range n {
			values[n-1-i] = int64((i + 1) * 10)
		}
		return values
	}

	tests := []struct {
		name    string
		sizes   []int64
		wantMax int64
		wantP95 float64
	}{
		{
			name:    "n=1",
			sizes:   []int64{123},
			wantMax: 123,
			wantP95: 123,
		},
		{
			name:    "n=5 plan example unsorted",
			sizes:   []int64{400, 100, 500, 200, 300},
			wantMax: 500,
			wantP95: 500,
		},
		{
			name:    "n=19 picks 19th",
			sizes:   sequence(19),
			wantMax: 190,
			wantP95: 190,
		},
		{
			name:    "n=20 picks 19th",
			sizes:   sequence(20),
			wantMax: 200,
			wantP95: 190,
		},
		{
			name:    "n=21 picks 20th",
			sizes:   sequence(21),
			wantMax: 210,
			wantP95: 200,
		},
		{
			name:    "n=100 picks 95th",
			sizes:   sequence(100),
			wantMax: 1000,
			wantP95: 950,
		},
		{
			name:    "n=101 picks 96th",
			sizes:   sequence(101),
			wantMax: 1010,
			wantP95: 960,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			agg := stats.NewAggregator()
			for _, size := range tc.sizes {
				agg.Add(parser.LogRecord{
					Resource:     "/res",
					Status:       200,
					ResponseSize: size,
				})
			}

			got := agg.Result()
			if got.ResponseSize.Max != tc.wantMax {
				t.Errorf("Max = %d, want %d", got.ResponseSize.Max, tc.wantMax)
			}
			if got.ResponseSize.P95 != tc.wantP95 {
				t.Errorf("P95 = %v, want %v", got.ResponseSize.P95, tc.wantP95)
			}
		})
	}
}

func TestAggregatorAverageRoundingAndOverflowSafety(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sizes   []int64
		wantAvg float64
	}{
		{
			name:    "sample log average 2024/6 rounds down",
			sizes:   []int64{42, 0, 512, 318, 128, 1024},
			wantAvg: 337.33,
		},
		{
			name:    "2/3 rounds up",
			sizes:   []int64{0, 1, 1},
			wantAvg: 0.67,
		},
		{
			name:    "1/8 rounds half away from zero",
			sizes:   []int64{1, 0, 0, 0, 0, 0, 0, 0},
			wantAvg: 0.13,
		},
		{
			name:    "sum exceeding MaxInt64 does not overflow",
			sizes:   []int64{math.MaxInt64, math.MaxInt64},
			wantAvg: float64(math.MaxInt64),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			agg := stats.NewAggregator()
			for _, size := range tc.sizes {
				agg.Add(parser.LogRecord{
					Resource:     "/avg",
					Status:       200,
					ResponseSize: size,
				})
			}

			got := agg.Result()
			if got.ResponseSize.Average != tc.wantAvg {
				t.Fatalf("Average = %v, want %v", got.ResponseSize.Average, tc.wantAvg)
			}
		})
	}
}

func TestAggregatorResponseCodesSortedAscending(t *testing.T) {
	t.Parallel()

	agg := stats.NewAggregator()
	for _, status := range []int{500, 200, 404, 200, 304, 404, 201, 200} {
		agg.Add(parser.LogRecord{
			Resource: "/item",
			Status:   status,
		})
	}

	want := []stats.ResponseCodeStat{
		{Status: 200, Count: 3},
		{Status: 201, Count: 1},
		{Status: 304, Count: 1},
		{Status: 404, Count: 2},
		{Status: 500, Count: 1},
	}
	got := agg.Result().ResponseCodes
	if !slices.Equal(got, want) {
		t.Fatalf("ResponseCodes = %+v, want %+v", got, want)
	}
}

func TestAggregatorTopResourcesDeterministicTieBreaking(t *testing.T) {
	t.Parallel()

	want := []stats.ResourceStat{
		{Resource: "/top", Count: 3},
		{Resource: "/r-01", Count: 2},
		{Resource: "/r-02", Count: 2},
		{Resource: "/r-03", Count: 2},
		{Resource: "/r-04", Count: 2},
		{Resource: "/r-05", Count: 2},
		{Resource: "/r-06", Count: 2},
		{Resource: "/r-07", Count: 2},
		{Resource: "/r-08", Count: 2},
		{Resource: "/r-09", Count: 2},
	}

	for run := range 20 {
		agg := stats.NewAggregator()
		for i := 14; i >= 1; i-- {
			resource := fmt.Sprintf("/r-%02d", i)
			for range 2 {
				agg.Add(parser.LogRecord{Resource: resource, Status: 200})
			}
		}
		for range 3 {
			agg.Add(parser.LogRecord{Resource: "/top", Status: 200})
		}

		got := agg.Result().Resources
		if len(got) != stats.DefaultTopResourcesLimit {
			t.Fatalf("run %d: len(Resources) = %d, want %d", run, len(got), stats.DefaultTopResourcesLimit)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("run %d: Resources = %+v, want %+v", run, got, want)
		}
	}
}

func TestAggregatorResultIsIdempotentAndSupportsMoreAdds(t *testing.T) {
	t.Parallel()

	agg := stats.NewAggregator()
	agg.Add(parser.LogRecord{Resource: "/a", Status: 200, ResponseSize: 100})
	agg.Add(parser.LogRecord{Resource: "/b", Status: 404, ResponseSize: 300})

	first := agg.Result()
	second := agg.Result()
	if first.TotalRequests != second.TotalRequests ||
		first.ResponseSize != second.ResponseSize ||
		!slices.Equal(first.Resources, second.Resources) ||
		!slices.Equal(first.ResponseCodes, second.ResponseCodes) {
		t.Fatalf("repeated Result() mismatch: first=%+v second=%+v", first, second)
	}

	agg.Add(parser.LogRecord{Resource: "/b", Status: 200, ResponseSize: 200})
	third := agg.Result()
	if third.TotalRequests != 3 {
		t.Fatalf("TotalRequests = %d, want 3", third.TotalRequests)
	}
	wantSize := stats.ResponseSizeStats{Average: 200, Max: 300, P95: 300}
	if third.ResponseSize != wantSize {
		t.Fatalf("ResponseSize = %+v, want %+v", third.ResponseSize, wantSize)
	}
	wantResources := []stats.ResourceStat{
		{Resource: "/b", Count: 2},
		{Resource: "/a", Count: 1},
	}
	if !slices.Equal(third.Resources, wantResources) {
		t.Fatalf("Resources = %+v, want %+v", third.Resources, wantResources)
	}
	wantCodes := []stats.ResponseCodeStat{
		{Status: 200, Count: 2},
		{Status: 404, Count: 1},
	}
	if !slices.Equal(third.ResponseCodes, wantCodes) {
		t.Fatalf("ResponseCodes = %+v, want %+v", third.ResponseCodes, wantCodes)
	}
}

func TestAggregatorWithCustomLimit(t *testing.T) {
	t.Parallel()

	agg := stats.NewAggregatorWithLimit(2)
	for i := range 5 {
		agg.Add(parser.LogRecord{
			Resource:     fmt.Sprintf("/r-%d", i),
			Status:       200,
			ResponseSize: 10,
		})
	}

	got := agg.Result().Resources
	if len(got) != 2 {
		t.Fatalf("len(Resources) = %d, want 2", len(got))
	}
	if !slices.Equal(got, []stats.ResourceStat{
		{Resource: "/r-0", Count: 1},
		{Resource: "/r-1", Count: 1},
	}) {
		t.Fatalf("Resources = %+v, want [/r-0 /r-1]", got)
	}

	fallback := stats.NewAggregatorWithLimit(0)
	for i := range 12 {
		fallback.Add(parser.LogRecord{Resource: fmt.Sprintf("/r-%02d", i), Status: 200})
	}
	if got := len(fallback.Result().Resources); got != stats.DefaultTopResourcesLimit {
		t.Fatalf("fallback limit resources = %d, want %d", got, stats.DefaultTopResourcesLimit)
	}
}

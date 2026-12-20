package filter_test

import (
	"errors"
	"testing"
	"time"

	"github.com/enott2912-beep/faultscope/internal/filter"
)

func TestNewDateRangeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		from    string
		to      string
		wantErr error
	}{
		{
			name:    "invalid from format",
			from:    "01-03-2025",
			wantErr: filter.ErrInvalidDate,
		},
		{
			name:    "invalid to format",
			to:      "2025/03/10",
			wantErr: filter.ErrInvalidDate,
		},
		{
			name:    "non-existent calendar date in from",
			from:    "2025-02-30",
			wantErr: filter.ErrInvalidDate,
		},
		{
			name:    "non-existent calendar date in to",
			to:      "2025-04-31",
			wantErr: filter.ErrInvalidDate,
		},
		{
			name:    "from after to",
			from:    "2025-03-15",
			to:      "2025-03-10",
			wantErr: filter.ErrInvalidDateRange,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := filter.NewDateRange(tc.from, tc.to)
			if err == nil {
				t.Fatalf("NewDateRange(%q, %q) expected error %v, got nil", tc.from, tc.to, tc.wantErr)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewDateRange(%q, %q) error = %v, want %v", tc.from, tc.to, err, tc.wantErr)
			}
		})
	}
}

func TestDateFilterMatch(t *testing.T) {
	t.Parallel()

	mustTime := func(t *testing.T, raw string) time.Time {
		t.Helper()
		ts, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t.Fatalf("parse timestamp %q: %v", raw, err)
		}
		return ts
	}

	tests := []struct {
		name string
		from string
		to   string
		ts   string
		want bool
	}{
		{
			name: "no boundaries includes early date",
			ts:   "1999-01-01T00:00:00Z",
			want: true,
		},
		{
			name: "no boundaries includes late date",
			ts:   "2099-12-31T23:59:59.999999999Z",
			want: true,
		},
		{
			name: "both boundaries exclude nanosecond before from",
			from: "2025-03-02",
			to:   "2025-03-05",
			ts:   "2025-03-01T23:59:59.999999999Z",
			want: false,
		},
		{
			name: "both boundaries include exact start of from",
			from: "2025-03-02",
			to:   "2025-03-05",
			ts:   "2025-03-02T00:00:00Z",
			want: true,
		},
		{
			name: "both boundaries include end nanosecond of to",
			from: "2025-03-02",
			to:   "2025-03-05",
			ts:   "2025-03-05T23:59:59.999999999Z",
			want: true,
		},
		{
			name: "both boundaries exclude start of day after to",
			from: "2025-03-02",
			to:   "2025-03-05",
			ts:   "2025-03-06T00:00:00Z",
			want: false,
		},
		{
			name: "single day range includes start of day",
			from: "2025-03-10",
			to:   "2025-03-10",
			ts:   "2025-03-10T00:00:00Z",
			want: true,
		},
		{
			name: "single day range includes last nanosecond of day",
			from: "2025-03-10",
			to:   "2025-03-10",
			ts:   "2025-03-10T23:59:59.999999999Z",
			want: true,
		},
		{
			name: "single day range excludes previous day",
			from: "2025-03-10",
			to:   "2025-03-10",
			ts:   "2025-03-09T23:59:59.999999999Z",
			want: false,
		},
		{
			name: "single day range excludes next day",
			from: "2025-03-10",
			to:   "2025-03-10",
			ts:   "2025-03-11T00:00:00Z",
			want: false,
		},
		{
			name: "only from excludes before start",
			from: "2025-03-05",
			ts:   "2025-03-04T23:59:59.999999999Z",
			want: false,
		},
		{
			name: "only from includes exact start",
			from: "2025-03-05",
			ts:   "2025-03-05T00:00:00Z",
			want: true,
		},
		{
			name: "only from includes far future",
			from: "2025-03-05",
			ts:   "2030-01-01T00:00:00Z",
			want: true,
		},
		{
			name: "only to includes far past",
			to:   "2025-03-05",
			ts:   "2020-01-01T00:00:00Z",
			want: true,
		},
		{
			name: "only to includes last nanosecond of end day",
			to:   "2025-03-05",
			ts:   "2025-03-05T23:59:59.999999999Z",
			want: true,
		},
		{
			name: "only to excludes start of next day",
			to:   "2025-03-05",
			ts:   "2025-03-06T00:00:00Z",
			want: false,
		},
		{
			name: "positive offset crossing UTC midnight backward is excluded by from",
			from: "2025-03-02",
			ts:   "2025-03-02T01:30:00+03:00",
			want: false,
		},
		{
			name: "positive offset resolving into UTC day is included",
			from: "2025-03-01",
			to:   "2025-03-01",
			ts:   "2025-03-02T01:30:00+03:00",
			want: true,
		},
		{
			name: "negative offset crossing UTC midnight forward is excluded by to",
			to:   "2025-03-02",
			ts:   "2025-03-02T19:00:00-05:00",
			want: false,
		},
		{
			name: "negative offset resolving into UTC day is included by from",
			from: "2025-03-02",
			ts:   "2025-03-01T20:00:00-05:00",
			want: true,
		},
		{
			name: "positive offset inside UTC day is included",
			from: "2025-03-01",
			to:   "2025-03-01",
			ts:   "2025-03-01T13:35:32+05:30",
			want: true,
		},
		{
			name: "leap day is included on leap day range",
			from: "2024-02-29",
			to:   "2024-02-29",
			ts:   "2024-02-29T23:59:59Z",
			want: true,
		},
		{
			name: "day after leap day is excluded",
			from: "2024-02-29",
			to:   "2024-02-29",
			ts:   "2024-03-01T00:00:00Z",
			want: false,
		},
		{
			name: "year boundary includes last second of year",
			from: "2025-12-31",
			to:   "2025-12-31",
			ts:   "2025-12-31T23:59:59Z",
			want: true,
		},
		{
			name: "year boundary excludes start of next year",
			from: "2025-12-31",
			to:   "2025-12-31",
			ts:   "2026-01-01T00:00:00Z",
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, err := filter.NewDateRange(tc.from, tc.to)
			if err != nil {
				t.Fatalf("NewDateRange(%q, %q) unexpected error: %v", tc.from, tc.to, err)
			}

			got := f.Match(mustTime(t, tc.ts))
			if got != tc.want {
				t.Fatalf("Match(%s) with [%q, %q] = %v, want %v", tc.ts, tc.from, tc.to, got, tc.want)
			}
		})
	}
}

func TestZeroDateFilterMatchesAll(t *testing.T) {
	t.Parallel()

	var f filter.DateFilter
	if !f.Match(time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("zero DateFilter should match any timestamp")
	}
}

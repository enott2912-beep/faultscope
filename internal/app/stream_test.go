package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/enott2912-beep/faultscope/internal/filter"
	"github.com/enott2912-beep/faultscope/internal/source"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

const (
	streamLine1 = `93.180.71.3 - - [01/Mar/2025:08:05:32 +0000] "GET /health HTTP/1.0" 200 42 "-" "curl/8.4.0"`
	streamLine2 = `217.168.17.5 - - [02/Mar/2025:11:20:45 +0000] "POST /orders HTTP/1.1" 201 512 "-" "Mozilla/5.0"`
	streamLine3 = `80.91.33.133 - - [03/Mar/2025:14:35:01 +0000] "GET /items HTTP/1.1" 404 128 "-" "Mozilla/5.0"`
)

type stagedReader struct {
	chunks    [][]byte
	expected  []int
	progress  func() int
	reads     int
	violation error
}

func (r *stagedReader) Read(p []byte) (int, error) {
	if r.reads >= len(r.expected) {
		r.violation = fmt.Errorf("unexpected read %d after end of script", r.reads)
		return 0, r.violation
	}
	if got := r.progress(); got != r.expected[r.reads] {
		r.violation = fmt.Errorf(
			"read %d started after %d records were processed, want %d",
			r.reads, got, r.expected[r.reads],
		)
		return 0, r.violation
	}

	idx := r.reads
	r.reads++
	if idx == len(r.chunks) {
		return 0, io.EOF
	}
	if len(r.chunks[idx]) > len(p) {
		r.violation = errors.New("test chunk larger than read buffer")
		return 0, r.violation
	}
	n := copy(p, r.chunks[idx])
	return n, nil
}

func TestConsumeStreamProcessesRecordsBeforeReadingMore(t *testing.T) {
	t.Parallel()

	agg := stats.NewAggregator()
	reader := &stagedReader{
		chunks: [][]byte{
			[]byte(streamLine1 + "\n" + streamLine2 + "\n"),
			[]byte(streamLine3 + "\n"),
		},
		expected: []int{0, 2, 3},
		progress: func() int {
			return agg.Result().TotalRequests
		},
	}

	var warnings bytes.Buffer
	err := consumeStream(context.Background(), reader, "stream.log", filter.DateFilter{}, agg, &warnings)
	if err != nil {
		t.Fatalf("consumeStream() unexpected error: %v", err)
	}
	if reader.violation != nil {
		t.Fatalf("stream was not consumed incrementally: %v", reader.violation)
	}
	if reader.reads != len(reader.expected) {
		t.Errorf("read calls = %d, want %d", reader.reads, len(reader.expected))
	}
	if warnings.Len() != 0 {
		t.Errorf("warnings = %q, want empty", warnings.String())
	}

	got := agg.Result()
	if got.TotalRequests != 3 {
		t.Errorf("TotalRequests = %d, want 3", got.TotalRequests)
	}
	if got.ResponseSize.Max != 512 {
		t.Errorf("Max = %d, want 512", got.ResponseSize.Max)
	}
}

func TestConsumeStreamHandlesFragmentedInput(t *testing.T) {
	t.Parallel()

	data := []byte(streamLine1 + "\n" + streamLine2 + "\n")
	agg := stats.NewAggregator()

	var warnings bytes.Buffer
	err := consumeStream(context.Background(), iotest.OneByteReader(bytes.NewReader(data)), "fragmented.log", filter.DateFilter{}, agg, &warnings)
	if err != nil {
		t.Fatalf("consumeStream() unexpected error: %v", err)
	}
	if warnings.Len() != 0 {
		t.Errorf("warnings = %q, want empty", warnings.String())
	}

	got := agg.Result()
	if got.TotalRequests != 2 {
		t.Errorf("TotalRequests = %d, want 2", got.TotalRequests)
	}
	if got.ResponseSize.Average != 277 {
		t.Errorf("Average = %v, want 277", got.ResponseSize.Average)
	}
}

type cancelOnReadReader struct {
	data   []byte
	cancel context.CancelFunc
}

func (r *cancelOnReadReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	r.cancel()
	return n, nil
}

func TestConsumeStreamStopsOnContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reader := &cancelOnReadReader{
		data:   []byte(streamLine1 + "\n" + streamLine2 + "\n"),
		cancel: cancel,
	}
	agg := stats.NewAggregator()

	var warnings bytes.Buffer
	err := consumeStream(ctx, reader, "canceled.log", filter.DateFilter{}, agg, &warnings)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("consumeStream() error = %v, want %v", err, context.Canceled)
	}
	if got := agg.Result().TotalRequests; got != 0 {
		t.Errorf("TotalRequests = %d, want 0", got)
	}
}

type dataThenErrorReader struct {
	data []byte
	err  error
}

func (r *dataThenErrorReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestConsumeStreamPropagatesReadErrorAfterProcessingPrefix(t *testing.T) {
	t.Parallel()

	readErr := errors.New("connection reset")
	reader := &dataThenErrorReader{
		data: []byte(streamLine1 + "\n"),
		err:  readErr,
	}
	agg := stats.NewAggregator()

	var warnings bytes.Buffer
	err := consumeStream(context.Background(), reader, "broken.log", filter.DateFilter{}, agg, &warnings)
	if !errors.Is(err, readErr) {
		t.Fatalf("consumeStream() error = %v, want %v", err, readErr)
	}
	if got := agg.Result().TotalRequests; got != 1 {
		t.Errorf("TotalRequests = %d, want 1", got)
	}
}

type trackingReadCloser struct {
	io.Reader
	closes   int
	closeErr error
}

func (r *trackingReadCloser) Close() error {
	r.closes++
	return r.closeErr
}

type stubSource struct {
	name    string
	rc      io.ReadCloser
	openErr error
}

func (s *stubSource) Name() string {
	return s.name
}

func (s *stubSource) Open(context.Context) (io.ReadCloser, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return s.rc, nil
}

func TestReadSourceClosesReader(t *testing.T) {
	t.Parallel()

	readErr := errors.New("read failed")
	closeErr := errors.New("close failed")

	tests := []struct {
		name       string
		reader     func() *trackingReadCloser
		wantErr    error
		wantClosed int
		wantTotal  int
	}{
		{
			name: "closes after successful stream",
			reader: func() *trackingReadCloser {
				return &trackingReadCloser{Reader: strings.NewReader(streamLine1 + "\n")}
			},
			wantClosed: 1,
			wantTotal:  1,
		},
		{
			name: "closes after read error and preserves read error",
			reader: func() *trackingReadCloser {
				return &trackingReadCloser{Reader: &dataThenErrorReader{
					data: []byte(streamLine1 + "\n"),
					err:  readErr,
				}}
			},
			wantErr:    readErr,
			wantClosed: 1,
			wantTotal:  1,
		},
		{
			name: "returns close error after successful stream",
			reader: func() *trackingReadCloser {
				return &trackingReadCloser{
					Reader:   strings.NewReader(streamLine1 + "\n"),
					closeErr: closeErr,
				}
			},
			wantErr:    closeErr,
			wantClosed: 1,
			wantTotal:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rc := tc.reader()
			agg := stats.NewAggregator()
			err := readSource(
				context.Background(),
				&stubSource{name: "stub.log", rc: rc},
				filter.DateFilter{},
				agg,
				io.Discard,
			)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("readSource() unexpected error: %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("readSource() error = %v, want %v", err, tc.wantErr)
			}
			if rc.closes != tc.wantClosed {
				t.Errorf("Close() calls = %d, want %d", rc.closes, tc.wantClosed)
			}
			if got := agg.Result().TotalRequests; got != tc.wantTotal {
				t.Errorf("TotalRequests = %d, want %d", got, tc.wantTotal)
			}
		})
	}
}

func TestReadSourceReturnsOpenError(t *testing.T) {
	t.Parallel()

	openErr := errors.New("open failed")
	err := readSource(
		context.Background(),
		&stubSource{name: "stub.log", openErr: openErr},
		filter.DateFilter{},
		stats.NewAggregator(),
		io.Discard,
	)
	if !errors.Is(err, openErr) {
		t.Fatalf("readSource() error = %v, want %v", err, openErr)
	}
}

var _ source.Source = (*stubSource)(nil)

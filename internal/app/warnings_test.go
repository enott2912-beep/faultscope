package app

import (
	"slices"
	"testing"
)

func TestWarningCollector(t *testing.T) {
	t.Parallel()

	t.Run("buffers chunked lines and trailing unterminated warning", func(t *testing.T) {
		t.Parallel()

		c := newWarningCollector(5)
		if _, err := c.Write([]byte("warning: first ")); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		if _, err := c.Write([]byte("line\r\n\nwarning: second\nwarning: trailing")); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		c.Flush()

		got := c.Summary()
		wantSamples := []string{
			"warning: first line",
			"warning: second",
			"warning: trailing",
		}
		if got.total != 3 {
			t.Fatalf("total = %d, want 3", got.total)
		}
		if got.truncated {
			t.Fatalf("truncated = true, want false")
		}
		if !slices.Equal(got.samples, wantSamples) {
			t.Fatalf("samples = %v, want %v", got.samples, wantSamples)
		}
	})

	t.Run("bounds retained samples while preserving total count", func(t *testing.T) {
		t.Parallel()

		c := newWarningCollector(2)
		for _, line := range []string{"w1\n", "w2\n", "w3\n", "w4\n"} {
			if _, err := c.Write([]byte(line)); err != nil {
				t.Fatalf("Write(%q) error = %v", line, err)
			}
		}
		c.Flush()

		got := c.Summary()
		wantSamples := []string{"w1", "w2"}
		if got.total != 4 {
			t.Fatalf("total = %d, want 4", got.total)
		}
		if !got.truncated {
			t.Fatalf("truncated = false, want true")
		}
		if !slices.Equal(got.samples, wantSamples) {
			t.Fatalf("samples = %v, want %v", got.samples, wantSamples)
		}
	})
}

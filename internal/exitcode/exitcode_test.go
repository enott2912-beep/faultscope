package exitcode_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

func TestUsageSentinel(t *testing.T) {
	t.Parallel()

	sentinel := exitcode.Usage("bad input")
	if sentinel.Error() != "bad input" {
		t.Errorf("Error() = %q, want bad input", sentinel.Error())
	}
	if !errors.Is(sentinel, sentinel) {
		t.Error("errors.Is(sentinel, sentinel) = false")
	}
	if !errors.Is(fmt.Errorf("outer: %w", sentinel), sentinel) {
		t.Error("errors.Is(wrapped, sentinel) = false")
	}
	if !exitcode.IsUsage(sentinel) || !exitcode.IsUsage(fmt.Errorf("outer: %w", sentinel)) {
		t.Error("IsUsage() = false for usage sentinel")
	}
	if !exitcode.IsUsage(fmt.Errorf("%w: %w", sentinel, errors.New("detail"))) {
		t.Error("IsUsage(multi-wrap) = false")
	}
	if !exitcode.IsUsage(errors.Join(errors.New("other"), sentinel)) {
		t.Error("IsUsage(errors.Join) = false")
	}
	if exitcode.IsUsage(errors.New("plain")) {
		t.Error("IsUsage(plain) = true, want false")
	}
	if exitcode.IsUsage(nil) {
		t.Error("IsUsage(nil) = true, want false")
	}
}

func TestWrapUsage(t *testing.T) {
	t.Parallel()

	base := errors.New("underlying")
	wrapped := exitcode.WrapUsage(base)
	if wrapped.Error() != base.Error() {
		t.Errorf("Error() = %q, want %q", wrapped.Error(), base.Error())
	}
	if !errors.Is(wrapped, base) {
		t.Error("errors.Is(wrapped, base) = false")
	}
	if !exitcode.IsUsage(wrapped) {
		t.Error("IsUsage(wrapped) = false")
	}
	if !exitcode.IsUsage(fmt.Errorf("outer: %w", wrapped)) {
		t.Error("IsUsage(outer(wrapped)) = false")
	}
	if exitcode.WrapUsage(nil) != nil {
		t.Error("WrapUsage(nil) != nil")
	}
}

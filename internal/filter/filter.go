package filter

import (
	"fmt"
	"time"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

const DateLayout = "2006-01-02"

var (
	ErrInvalidDate      = exitcode.Usage("invalid date format: expected YYYY-MM-DD")
	ErrInvalidDateRange = exitcode.Usage("invalid date range: 'from' must not be after 'to'")
)

type DateFilter struct {
	from        time.Time
	toExclusive time.Time
	hasFrom     bool
	hasTo       bool
}

func NewDateRange(fromStr, toStr string) (DateFilter, error) {
	var f DateFilter

	if fromStr != "" {
		parsed, err := time.Parse(DateLayout, fromStr)
		if err != nil {
			return DateFilter{}, fmt.Errorf("%w: --from=%q", ErrInvalidDate, fromStr)
		}
		f.from = parsed.UTC()
		f.hasFrom = true
	}

	if toStr != "" {
		parsed, err := time.Parse(DateLayout, toStr)
		if err != nil {
			return DateFilter{}, fmt.Errorf("%w: --to=%q", ErrInvalidDate, toStr)
		}
		f.toExclusive = parsed.UTC().AddDate(0, 0, 1)
		f.hasTo = true
	}

	if f.hasFrom && f.hasTo && !f.from.Before(f.toExclusive) {
		return DateFilter{}, fmt.Errorf("%w: from (%s) > to (%s)", ErrInvalidDateRange, fromStr, toStr)
	}

	return f, nil
}

func (f DateFilter) Match(ts time.Time) bool {
	if f.hasFrom && ts.Before(f.from) {
		return false
	}
	if f.hasTo && !ts.Before(f.toExclusive) {
		return false
	}
	return true
}

package exitcode

import "errors"

type usageError struct {
	msg string
}

func (e *usageError) Error() string { return e.msg }
func (e *usageError) usageMarker()  {}

func Usage(msg string) error {
	return &usageError{msg: msg}
}

type classified struct {
	err error
}

func (c *classified) Error() string { return c.err.Error() }
func (c *classified) Unwrap() error { return c.err }
func (c *classified) usageMarker()  {}

func WrapUsage(err error) error {
	if err == nil {
		return nil
	}
	return &classified{err: err}
}

type usageMarker interface {
	usageMarker()
}

func IsUsage(err error) bool {
	var marker usageMarker
	return errors.As(err, &marker)
}

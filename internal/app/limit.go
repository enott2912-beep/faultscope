package app

import (
	"errors"
	"io"
)

var ErrSourceTooLarge = errors.New("source exceeds maximum allowed size")

type sourceLimitReader struct {
	r    io.Reader
	max  int64
	read int64
}

func (l *sourceLimitReader) Read(p []byte) (int, error) {
	if l.max <= 0 {
		return l.r.Read(p)
	}

	if l.read < l.max {
		remaining := l.max - l.read
		if int64(len(p)) > remaining {
			p = p[:remaining]
		}
		n, err := l.r.Read(p)
		l.read += int64(n)
		return n, err
	}

	var probe [1]byte
	n, err := l.r.Read(probe[:])
	if n > 0 {
		return 0, ErrSourceTooLarge
	}
	if err != nil {
		return 0, err
	}
	return 0, nil
}

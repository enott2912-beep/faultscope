package app

import (
	"bytes"
	"strings"
)

const maxRetainedWarnings = 100

type warningSummary struct {
	total     int
	samples   []string
	truncated bool
}

type warningCollector struct {
	limit   int
	pending bytes.Buffer
	summary warningSummary
}

func newWarningCollector(limit int) *warningCollector {
	if limit <= 0 {
		limit = maxRetainedWarnings
	}
	return &warningCollector{limit: limit}
}

func (c *warningCollector) Write(p []byte) (int, error) {
	c.pending.Write(p)
	for {
		data := c.pending.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSuffix(string(data[:idx]), "\r")
		c.pending.Next(idx + 1)
		c.record(line)
	}
	return len(p), nil
}

func (c *warningCollector) Flush() {
	if c.pending.Len() == 0 {
		return
	}
	line := strings.TrimSuffix(c.pending.String(), "\r")
	c.pending.Reset()
	c.record(line)
}

func (c *warningCollector) record(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	c.summary.total++
	if len(c.summary.samples) < c.limit {
		c.summary.samples = append(c.summary.samples, line)
		return
	}
	c.summary.truncated = true
}

func (c *warningCollector) Summary() warningSummary {
	out := warningSummary{
		total:     c.summary.total,
		truncated: c.summary.truncated,
	}
	if len(c.summary.samples) > 0 {
		out.samples = append([]string(nil), c.summary.samples...)
	}
	return out
}

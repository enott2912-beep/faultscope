package app

import (
	"bytes"
	"strings"
)

const maxRetainedWarnings = 100

type WarningSummary struct {
	Total     int
	Samples   []string
	Truncated bool
}

type WarningCollector struct {
	limit   int
	pending bytes.Buffer
	summary WarningSummary
}

func NewWarningCollector(limit int) *WarningCollector {
	if limit <= 0 {
		limit = maxRetainedWarnings
	}
	return &WarningCollector{limit: limit}
}

func (c *WarningCollector) Write(p []byte) (int, error) {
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

func (c *WarningCollector) Flush() {
	if c.pending.Len() == 0 {
		return
	}
	line := strings.TrimSuffix(c.pending.String(), "\r")
	c.pending.Reset()
	c.record(line)
}

func (c *WarningCollector) record(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	c.summary.Total++
	if len(c.summary.Samples) < c.limit {
		c.summary.Samples = append(c.summary.Samples, line)
		return
	}
	c.summary.Truncated = true
}

func (c *WarningCollector) Summary() WarningSummary {
	out := WarningSummary{
		Total:     c.summary.Total,
		Truncated: c.summary.Truncated,
	}
	if len(c.summary.Samples) > 0 {
		out.Samples = append([]string(nil), c.summary.Samples...)
	}
	return out
}

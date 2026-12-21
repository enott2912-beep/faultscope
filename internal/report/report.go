package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/enott2912-beep/faultscope/internal/config"
	"github.com/enott2912-beep/faultscope/internal/stats"
)

var ErrUnsupportedFormat = errors.New("unsupported report format")

type Data struct {
	Files               []string       `json:"files"`
	TotalRequestsCount  int            `json:"totalRequestsCount"`
	ResponseSizeInBytes ResponseSize   `json:"responseSizeInBytes"`
	Resources           []ResourceStat `json:"resources"`
	ResponseCodes       []ResponseCode `json:"responseCodes"`
}

type ResponseSize struct {
	Average float64 `json:"average"`
	Max     int64   `json:"max"`
	P95     float64 `json:"p95"`
}

type ResourceStat struct {
	Resource string `json:"resource"`
	Count    int    `json:"count"`
}

type ResponseCode struct {
	Status int `json:"status"`
	Count  int `json:"count"`
}

func FromAnalysis(files []string, s stats.Stats) Data {
	data := Data{
		Files:              append([]string{}, files...),
		TotalRequestsCount: s.TotalRequests,
		ResponseSizeInBytes: ResponseSize{
			Average: s.ResponseSize.Average,
			Max:     s.ResponseSize.Max,
			P95:     s.ResponseSize.P95,
		},
		Resources:     make([]ResourceStat, 0, len(s.Resources)),
		ResponseCodes: make([]ResponseCode, 0, len(s.ResponseCodes)),
	}
	if data.Files == nil {
		data.Files = []string{}
	}

	for _, resource := range s.Resources {
		data.Resources = append(data.Resources, ResourceStat{
			Resource: resource.Resource,
			Count:    resource.Count,
		})
	}
	for _, code := range s.ResponseCodes {
		data.ResponseCodes = append(data.ResponseCodes, ResponseCode{
			Status: code.Status,
			Count:  code.Count,
		})
	}

	return data
}

func Render(data Data, format string) ([]byte, error) {
	switch format {
	case config.FormatJSON:
		return renderJSON(data)
	case config.FormatMarkdown:
		return renderMarkdown(data)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
}

func renderJSON(data Data) ([]byte, error) {
	payload, err := json.MarshalIndent(normalize(data), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal JSON report: %w", err)
	}
	return append(payload, '\n'), nil
}

func renderMarkdown(data Data) ([]byte, error) {
	data = normalize(data)

	var buf bytes.Buffer
	buf.WriteString("# FaultScope Report\n\n")

	buf.WriteString("## Sources\n\n")
	for _, file := range data.Files {
		fmt.Fprintf(&buf, "- %s\n", escapeMarkdown(file))
	}
	buf.WriteString("\n")

	buf.WriteString("## Summary\n\n")
	fmt.Fprintf(&buf, "- Total requests: %d\n\n", data.TotalRequestsCount)

	buf.WriteString("## Response Size (bytes)\n\n")
	buf.WriteString("| Metric | Value |\n")
	buf.WriteString("|---|---:|\n")
	fmt.Fprintf(&buf, "| Average | %s |\n", formatDecimal(data.ResponseSizeInBytes.Average))
	fmt.Fprintf(&buf, "| Max | %d |\n", data.ResponseSizeInBytes.Max)
	fmt.Fprintf(&buf, "| P95 | %s |\n\n", formatDecimal(data.ResponseSizeInBytes.P95))

	buf.WriteString("## Top Resources\n\n")
	buf.WriteString("| Resource | Requests |\n")
	buf.WriteString("|---|---:|\n")
	for _, resource := range data.Resources {
		fmt.Fprintf(&buf, "| %s | %d |\n", escapeMarkdown(resource.Resource), resource.Count)
	}
	buf.WriteString("\n")

	buf.WriteString("## Response Codes\n\n")
	buf.WriteString("| Status | Count |\n")
	buf.WriteString("|---|---:|\n")
	for _, code := range data.ResponseCodes {
		fmt.Fprintf(&buf, "| %d | %d |\n", code.Status, code.Count)
	}

	return buf.Bytes(), nil
}

func normalize(data Data) Data {
	if data.Files == nil {
		data.Files = []string{}
	}
	if data.Resources == nil {
		data.Resources = []ResourceStat{}
	}
	if data.ResponseCodes == nil {
		data.ResponseCodes = []ResponseCode{}
	}
	return data
}

func formatDecimal(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer(
		"\\", "\\\\",
		"|", "\\|",
		"\r\n", " ",
		"\n", " ",
		"\r", " ",
	)
	return replacer.Replace(s)
}

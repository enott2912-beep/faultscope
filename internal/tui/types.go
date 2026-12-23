package tui

type Section int

const (
	SectionOverview Section = iota
	SectionStatusCodes
	SectionResources
	SectionResponseSizes
	SectionSources
	sectionCount
)

func (s Section) Title() string {
	switch s {
	case SectionOverview:
		return "Overview"
	case SectionStatusCodes:
		return "Status Codes"
	case SectionResources:
		return "Top Resources"
	case SectionResponseSizes:
		return "Response Sizes"
	case SectionSources:
		return "Sources"
	default:
		return "Unknown"
	}
}

type Data struct {
	Sources       []string
	From          string
	To            string
	TotalRequests int
	ResponseSize  ResponseSize
	Resources     []ResourceStat
	ResponseCodes []ResponseCode
	Warnings      WarningSummary
	ReportPath    string
}

type ResponseSize struct {
	Average float64
	Max     int64
	P95     float64
}

type ResourceStat struct {
	Resource string
	Count    int
}

type ResponseCode struct {
	Status int
	Count  int
}

type WarningSummary struct {
	Total     int
	Samples   []string
	Truncated bool
}

package tui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	barFilledChar = "█"
	barEmptyChar  = "░"
	wideThreshold = 76
)

type statusClassSummary struct {
	class string
	count int
}

func (m Model) render() string {
	if m.width < minFullWidth || m.height < minFullHeight {
		msg := fmt.Sprintf(
			"FaultScope\nResize terminal to at least %dx%d\nCurrent: %dx%d\nPress q to quit.",
			minFullWidth, minFullHeight, m.width, m.height,
		)
		return m.styles.emptyBox.Render(msg)
	}

	innerWidth := m.width - 2
	if innerWidth < 38 {
		innerWidth = 38
	}

	parts := []string{
		m.renderHeader(innerWidth),
		m.renderTabs(),
		m.renderBody(innerWidth),
	}
	if m.showHelp {
		parts = append(parts, m.renderHelp(innerWidth))
	}
	parts = append(parts, m.renderFooter())

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m Model) renderHeader(width int) string {
	brand := m.styles.brand.Render("FaultScope")
	dateRange := formatDateRange(m.data.From, m.data.To)
	sourceLabel := fmt.Sprintf("%d source", len(m.data.Sources))
	if len(m.data.Sources) != 1 {
		sourceLabel += "s"
	}

	metaParts := []string{dateRange, sourceLabel}
	if m.data.ReportPath != "" {
		metaParts = append(metaParts, "saved: "+truncateRunes(m.data.ReportPath, 28))
	}
	meta := m.styles.meta.Render("  " + strings.Join(metaParts, "  ·  "))

	var warnBadge string
	if m.data.Warnings.Total > 0 {
		label := fmt.Sprintf("%d warnings", m.data.Warnings.Total)
		if m.data.Warnings.Total == 1 {
			label = "1 warning"
		}
		warnBadge = m.styles.warnBadge.Render(label)
	} else {
		warnBadge = lipgloss.NewStyle().
			Foreground(m.styles.color2xx).
			Bold(true).
			Render("● 0 warnings")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, brand, meta)
	gap := width - lipgloss.Width(left) - lipgloss.Width(warnBadge)
	if gap < 2 {
		return lipgloss.JoinVertical(lipgloss.Left, left, warnBadge)
	}
	return left + strings.Repeat(" ", gap) + warnBadge
}

func (m Model) renderTabs() string {
	tabs := make([]string, 0, sectionCount)
	for sec := Section(0); sec < sectionCount; sec++ {
		label := fmt.Sprintf("%d %s", int(sec)+1, sec.Title())
		if sec == m.section {
			tabs = append(tabs, m.styles.tabActive.Render(label))
		} else {
			tabs = append(tabs, m.styles.tabInactive.Render(label))
		}
	}
	if m.width < wideThreshold {
		row1 := strings.Join(tabs[:3], " ")
		row2 := strings.Join(tabs[3:], " ")
		return lipgloss.JoinVertical(lipgloss.Left, row1, row2)
	}
	return strings.Join(tabs, " ")
}

func (m Model) renderBody(width int) string {
	panelContentWidth := width - 6
	if panelContentWidth < 30 {
		panelContentWidth = 30
	}

	var content string
	switch m.section {
	case SectionOverview:
		content = m.renderOverview(panelContentWidth)
	case SectionStatusCodes:
		content = m.renderStatusCodes(panelContentWidth)
	case SectionResources:
		content = m.renderResources(panelContentWidth)
	case SectionResponseSizes:
		content = m.renderResponseSizes(panelContentWidth)
	case SectionSources:
		content = m.renderSources(panelContentWidth)
	default:
		content = m.renderOverview(panelContentWidth)
	}

	return m.styles.panel.Width(width).Render(content)
}

func (m Model) renderEmptyNotice(label string) string {
	return m.styles.emptyBox.Render(
		fmt.Sprintf("No matching log records for %s.\nInspect the Sources tab (5) for input files and warnings.", label),
	)
}

func (m Model) renderOverview(width int) string {
	if m.data.TotalRequests == 0 {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.styles.sectionHead.Render("Overview"),
			"",
			m.renderEmptyNotice("the selected filters"),
			"",
			m.styles.muted.Render(fmt.Sprintf("Sources resolved: %d   ·   Malformed warnings: %d", len(m.data.Sources), m.data.Warnings.Total)),
		)
	}

	kpis := []struct {
		label string
		value string
		hint  string
		col   color.Color
	}{
		{
			label: "TOTAL REQUESTS",
			value: formatInt(m.data.TotalRequests),
			hint:  fmt.Sprintf("%d status codes", len(m.data.ResponseCodes)),
			col:   m.styles.color3xx,
		},
		{
			label: "AVG SIZE",
			value: formatBytes(m.data.ResponseSize.Average),
			hint:  fmt.Sprintf("%.2f B", m.data.ResponseSize.Average),
			col:   m.styles.colorAvg,
		},
		{
			label: "MAX SIZE",
			value: formatBytes(float64(m.data.ResponseSize.Max)),
			hint:  fmt.Sprintf("%d B", m.data.ResponseSize.Max),
			col:   m.styles.colorMax,
		},
		{
			label: "P95 SIZE",
			value: formatBytes(m.data.ResponseSize.P95),
			hint:  "nearest-rank",
			col:   m.styles.colorP95,
		},
	}

	var kpiRow string
	if width >= wideThreshold-6 {
		cardW := (width - 3) / 4
		if cardW < 15 {
			cardW = 15
		}
		cards := make([]string, 0, len(kpis))
		for _, k := range kpis {
			cards = append(cards, m.renderCard(k.label, k.value, k.hint, cardW, k.col))
		}
		kpiRow = lipgloss.JoinHorizontal(lipgloss.Top, cards[0], " ", cards[1], " ", cards[2], " ", cards[3])
	} else {
		cardW := width
		cards := make([]string, 0, len(kpis))
		for _, k := range kpis {
			cards = append(cards, m.renderCard(k.label, k.value, k.hint, cardW, k.col))
		}
		kpiRow = lipgloss.JoinVertical(lipgloss.Left, cards...)
	}

	classBlock := m.renderStatusClassBlock(width)
	topBlock := m.renderTopResourcesPreview(width, 5)

	var detailRow string
	if width >= wideThreshold-6 {
		leftW := (width - 4) / 2
		rightW := width - leftW - 4
		leftBox := m.renderStatusClassBlock(leftW)
		rightBox := m.renderTopResourcesPreview(rightW, 5)
		detailRow = lipgloss.JoinHorizontal(
			lipgloss.Top,
			lipgloss.NewStyle().Width(leftW).Render(leftBox),
			"    ",
			lipgloss.NewStyle().Width(rightW).Render(rightBox),
		)
	} else {
		detailRow = lipgloss.JoinVertical(lipgloss.Left, classBlock, "", topBlock)
	}

	summary := m.styles.muted.Render(fmt.Sprintf(
		"Sources: %d   ·   Unique top paths shown: %d   ·   Malformed warnings: %d",
		len(m.data.Sources), len(m.data.Resources), m.data.Warnings.Total,
	))

	return lipgloss.JoinVertical(
		lipgloss.Left,
		kpiRow,
		"",
		detailRow,
		"",
		summary,
	)
}

func (m Model) renderCard(label, value, hint string, width int, accent color.Color) string {
	valStyle := lipgloss.NewStyle().Foreground(accent).Bold(true)
	body := lipgloss.JoinVertical(
		lipgloss.Left,
		m.styles.cardLabel.Render(label),
		valStyle.Render(value),
		m.styles.cardHint.Render(hint),
	)
	return m.styles.card.Width(width).Render(body)
}

func (m Model) renderStatusClassBlock(width int) string {
	classes := groupStatusClasses(m.data.ResponseCodes)
	lines := make([]string, 0, len(classes)+2)
	lines = append(lines, m.styles.sectionHead.Render("HTTP Status Classes"))
	lines = append(lines, "")

	barW := width - 22
	if barW < 8 {
		barW = 8
	}
	if barW > 26 {
		barW = 26
	}

	for _, c := range classes {
		pct := ratioPercent(c.count, m.data.TotalRequests)
		bar := renderBar(c.count, m.data.TotalRequests, barW, m.styles.classColor(c.class), m.styles.colorTrack)
		colStyle := lipgloss.NewStyle().Foreground(m.styles.classColor(c.class)).Bold(true)
		line := fmt.Sprintf("%s  %s  %4d  %5.1f%%", colStyle.Render(fmt.Sprintf("%-3s", c.class)), bar, c.count, pct)
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderTopResourcesPreview(width, limit int) string {
	lines := make([]string, 0, limit+2)
	lines = append(lines, m.styles.sectionHead.Render("Top Resources"))
	lines = append(lines, "")

	shown := min(limit, len(m.data.Resources))
	pathW := width - 14
	if pathW < 10 {
		pathW = 10
	}
	for i := 0; i < shown; i++ {
		r := m.data.Resources[i]
		rank := m.styles.muted.Render(fmt.Sprintf("%2d.", i+1))
		path := fmt.Sprintf("%-*s", pathW, truncateRunes(r.Resource, pathW))
		count := m.styles.accent.Render(fmt.Sprintf("%5d", r.Count))
		lines = append(lines, fmt.Sprintf("%s %s %s", rank, path, count))
	}
	if len(m.data.Resources) > limit {
		lines = append(lines, m.styles.muted.Render(fmt.Sprintf("   … +%d more in tab 3", len(m.data.Resources)-limit)))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderStatusCodes(width int) string {
	header := m.styles.sectionHead.Render("HTTP Status Distribution")
	if len(m.data.ResponseCodes) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.renderEmptyNotice("status codes"))
	}

	barW := width - 35
	if barW < 8 {
		barW = 8
	}
	if barW > 40 {
		barW = 40
	}

	colHead := m.styles.tableHead.Render(fmt.Sprintf("  %-6s  %-5s  %7s  %7s  %s", "STATUS", "CLASS", "COUNT", "SHARE", "DISTRIBUTION"))
	visible := m.visibleRows()
	start := m.offset
	end := min(len(m.data.ResponseCodes), start+visible)

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		rc := m.data.ResponseCodes[i]
		class := statusClass(rc.Status)
		pct := ratioPercent(rc.Count, m.data.TotalRequests)
		colorVal := m.styles.statusColor(rc.Status)
		bar := renderBar(rc.Count, m.data.TotalRequests, barW, colorVal, m.styles.colorTrack)
		if i == m.cursor {
			rows = append(rows, m.styles.rowSelected.Render(fmt.Sprintf("> %-6d  %-5s  %7d  %6.1f%%", rc.Status, class, rc.Count, pct))+"  "+bar)
		} else {
			statusTxt := lipgloss.NewStyle().Foreground(colorVal).Bold(true).Render(fmt.Sprintf("%-6d", rc.Status))
			rows = append(rows, fmt.Sprintf("  %s  %-5s  %7d  %6.1f%%  %s", statusTxt, class, rc.Count, pct, bar))
		}
	}

	meta := m.styles.muted.Render(fmt.Sprintf("Showing %d-%d of %d status codes  ·  Total requests: %d", start+1, end, len(m.data.ResponseCodes), m.data.TotalRequests))
	return lipgloss.JoinVertical(lipgloss.Left, header, "", colHead, strings.Join(rows, "\n"), "", meta)
}

func (m Model) renderResources(width int) string {
	header := m.styles.sectionHead.Render("Top Requested Resources")
	if len(m.data.Resources) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.renderEmptyNotice("top resources"))
	}

	maxCount := 0
	for _, r := range m.data.Resources {
		if r.Count > maxCount {
			maxCount = r.Count
		}
	}

	barW := 16
	if width < wideThreshold-6 {
		barW = 8
	}
	pathW := width - barW - 28
	if pathW < 12 {
		pathW = 12
	}

	colHead := m.styles.tableHead.Render(fmt.Sprintf("  %-3s  %-*s  %8s  %7s  %s", "#", pathW, "RESOURCE", "REQUESTS", "SHARE", "RELATIVE"))
	visible := m.visibleRows()
	start := m.offset
	end := min(len(m.data.Resources), start+visible)

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		r := m.data.Resources[i]
		pct := ratioPercent(r.Count, m.data.TotalRequests)
		truncated := truncateRunes(r.Resource, pathW)
		bar := renderBar(r.Count, maxCount, barW, m.styles.color3xx, m.styles.colorTrack)
		if i == m.cursor {
			line := fmt.Sprintf("> %-3d  %-*s  %8d  %6.1f%%", i+1, pathW, truncated, r.Count, pct)
			rows = append(rows, m.styles.rowSelected.Render(line)+"  "+bar)
		} else {
			rows = append(rows, fmt.Sprintf("  %-3d  %-*s  %8d  %6.1f%%  %s", i+1, pathW, truncated, r.Count, pct, bar))
		}
	}

	selected := m.data.Resources[m.cursor]
	detail := m.styles.detailBar.Width(width).Render("Selected: " + selected.Resource)
	meta := m.styles.muted.Render(fmt.Sprintf("Showing %d-%d of %d resources  ·  Tie-broken lexicographically", start+1, end, len(m.data.Resources)))
	return lipgloss.JoinVertical(lipgloss.Left, header, "", colHead, strings.Join(rows, "\n"), "", detail, meta)
}

func (m Model) renderResponseSizes(width int) string {
	header := m.styles.sectionHead.Render("Response Size Metrics")
	if m.data.TotalRequests == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.renderEmptyNotice("response sizes"))
	}

	avg := m.data.ResponseSize.Average
	maxBytes := float64(m.data.ResponseSize.Max)
	p95 := m.data.ResponseSize.P95

	metrics := []struct {
		label string
		human string
		exact string
		val   float64
		col   color.Color
	}{
		{
			label: "AVERAGE",
			human: formatBytes(avg),
			exact: fmt.Sprintf("%.2f bytes", avg),
			val:   avg,
			col:   m.styles.colorAvg,
		},
		{
			label: "P95 (NEAREST-RANK)",
			human: formatBytes(p95),
			exact: fmt.Sprintf("%.2f bytes", p95),
			val:   p95,
			col:   m.styles.colorP95,
		},
		{
			label: "MAXIMUM",
			human: formatBytes(maxBytes),
			exact: fmt.Sprintf("%d bytes", m.data.ResponseSize.Max),
			val:   maxBytes,
			col:   m.styles.colorMax,
		},
	}

	var cardRow string
	if width >= wideThreshold-6 {
		cardW := (width - 2) / 3
		if cardW < 18 {
			cardW = 18
		}
		cards := make([]string, 0, len(metrics))
		for _, mt := range metrics {
			cards = append(cards, m.renderCard(mt.label, mt.human, mt.exact, cardW, mt.col))
		}
		cardRow = lipgloss.JoinHorizontal(lipgloss.Top, cards[0], " ", cards[1], " ", cards[2])
	} else {
		cards := make([]string, 0, len(metrics))
		for _, mt := range metrics {
			cards = append(cards, m.renderCard(mt.label, mt.human, mt.exact, width, mt.col))
		}
		cardRow = lipgloss.JoinVertical(lipgloss.Left, cards...)
	}

	barW := width - 28
	if barW < 10 {
		barW = 10
	}
	if barW > 52 {
		barW = 52
	}

	scaleLines := make([]string, 0, len(metrics)+2)
	scaleLines = append(scaleLines, m.styles.sectionHead.Render("Relative Scale (vs. Max)"))
	scaleLines = append(scaleLines, "")
	for _, mt := range metrics {
		label := "Max"
		switch mt.label {
		case "AVERAGE":
			label = "Average"
		case "P95 (NEAREST-RANK)":
			label = "P95"
		}
		bar := renderBarFloat(mt.val, maxBytes, barW, mt.col, m.styles.colorTrack)
		scaleLines = append(scaleLines, fmt.Sprintf("%-8s  %s  %s", label, bar, mt.human))
	}

	note := m.styles.muted.Render(
		"Method: big.Int/big.Rat mean · nearest-rank p95 = ceil(0.95 * N) · rounded to 2 dec.",
	)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		"",
		cardRow,
		"",
		strings.Join(scaleLines, "\n"),
		"",
		note,
	)
}

func (m Model) renderSources(width int) string {
	header := m.styles.sectionHead.Render("Sources & Malformed-Record Warnings")

	type entry struct {
		kind string
		text string
	}
	entries := make([]entry, 0, len(m.data.Sources)+len(m.data.Warnings.Samples))
	for _, s := range m.data.Sources {
		entries = append(entries, entry{kind: "SRC", text: s})
	}
	for _, w := range m.data.Warnings.Samples {
		entries = append(entries, entry{kind: "WRN", text: w})
	}

	if len(entries) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.styles.muted.Render("No sources recorded."))
	}

	visible := m.visibleRows()
	start := m.offset
	end := min(len(entries), start+visible)
	textW := width - 10
	if textW < 14 {
		textW = 14
	}

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		e := entries[i]
		truncated := truncateRunes(e.text, textW)
		if i == m.cursor {
			rows = append(rows, m.styles.rowSelected.Render(fmt.Sprintf("> [%s] %s", e.kind, truncated)))
			continue
		}
		tagColor := m.styles.color3xx
		if e.kind == "WRN" {
			tagColor = m.styles.color4xx
		}
		tag := lipgloss.NewStyle().Foreground(tagColor).Bold(true).Render("[" + e.kind + "]")
		rows = append(rows, fmt.Sprintf("  %s %s", tag, truncated))
	}

	selected := entries[m.cursor]
	detail := m.styles.detailBar.Width(width).Render(selected.text)

	summary := fmt.Sprintf("Sources: %d  ·  Warnings: %d", len(m.data.Sources), m.data.Warnings.Total)
	if m.data.Warnings.Truncated {
		summary += fmt.Sprintf(" (showing first %d)", len(m.data.Warnings.Samples))
	}
	if m.data.ReportPath != "" {
		summary += "  ·  Report: " + m.data.ReportPath
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		"",
		strings.Join(rows, "\n"),
		"",
		detail,
		m.styles.muted.Render(summary),
	)
}

func (m Model) renderHelp(width int) string {
	lines := []string{
		m.styles.sectionHead.Render("Keyboard Shortcuts"),
		"  tab / → / l    Next section       shift+tab / ← / h   Previous section",
		"  1 – 5          Jump to tab        ↑ / k  ↓ / j        Move / scroll rows",
		"  g / home       Top of list        G / end             Bottom of list",
		"  ? / esc        Toggle / close     q / ctrl+c          Quit dashboard",
	}
	return m.styles.helpBox.Width(width).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	return m.styles.footer.Render("tab/←/→ switch tabs · 1-5 jump · ↑/↓/j/k navigate · ? help · q quit")
}

func groupStatusClasses(codes []ResponseCode) []statusClassSummary {
	totals := map[string]int{
		"2xx": 0,
		"3xx": 0,
		"4xx": 0,
		"5xx": 0,
	}
	other := 0
	for _, rc := range codes {
		class := statusClass(rc.Status)
		if _, ok := totals[class]; ok {
			totals[class] += rc.Count
		} else {
			other += rc.Count
		}
	}

	order := []string{"2xx", "3xx", "4xx", "5xx"}
	out := make([]statusClassSummary, 0, len(order)+1)
	for _, class := range order {
		out = append(out, statusClassSummary{class: class, count: totals[class]})
	}
	if other > 0 {
		out = append(out, statusClassSummary{class: "other", count: other})
	}
	return out
}

func statusClass(code int) string {
	switch {
	case code >= 100 && code < 200:
		return "1xx"
	case code >= 200 && code < 300:
		return "2xx"
	case code >= 300 && code < 400:
		return "3xx"
	case code >= 400 && code < 500:
		return "4xx"
	case code >= 500 && code < 600:
		return "5xx"
	default:
		return "other"
	}
}

func renderBar(value, total, width int, fillColor, trackColor color.Color) string {
	return renderBarFloat(float64(value), float64(total), width, fillColor, trackColor)
}

func renderBarFloat(value, total float64, width int, fillColor, trackColor color.Color) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if total > 0 && value > 0 {
		ratio := value / total
		if ratio > 1 {
			ratio = 1
		}
		filled = int(ratio*float64(width) + 0.5)
		if filled == 0 {
			filled = 1
		}
		if filled > width {
			filled = width
		}
	}
	empty := width - filled

	fillStyle := lipgloss.NewStyle().Foreground(fillColor)
	trackStyle := lipgloss.NewStyle().Foreground(trackColor)
	return fillStyle.Render(strings.Repeat(barFilledChar, filled)) +
		trackStyle.Render(strings.Repeat(barEmptyChar, empty))
}

func formatDateRange(from, to string) string {
	switch {
	case from != "" && to != "":
		return from + " → " + to
	case from != "":
		return from + " → latest"
	case to != "":
		return "earliest → " + to
	default:
		return "All dates (UTC)"
	}
}

func formatBytes(b float64) string {
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GiB", b/(1024*1024*1024))
	case b >= 1024*1024:
		return fmt.Sprintf("%.2f MiB", b/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.2f KiB", b/1024)
	default:
		if b == float64(int64(b)) {
			return fmt.Sprintf("%d B", int64(b))
		}
		return fmt.Sprintf("%.2f B", b)
	}
}

func formatInt(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return s
	}
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out.WriteString(s[i : i+3])
		if i+3 < len(s) {
			out.WriteByte(',')
		}
	}
	return out.String()
}

func ratioPercent(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen == 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

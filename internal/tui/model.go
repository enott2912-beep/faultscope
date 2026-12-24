package tui

import (
	"context"
	"fmt"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

const (
	defaultWidth  = 100
	defaultHeight = 30
	minFullWidth  = 40
	minFullHeight = 12
)

type Model struct {
	data     Data
	section  Section
	width    int
	height   int
	cursor   int
	offset   int
	showHelp bool
	styles   theme
}

func NewModel(data Data) Model {
	cloned := Data{
		Sources:       append([]string(nil), data.Sources...),
		From:          data.From,
		To:            data.To,
		TotalRequests: data.TotalRequests,
		ResponseSize:  data.ResponseSize,
		Resources:     append([]ResourceStat(nil), data.Resources...),
		ResponseCodes: append([]ResponseCode(nil), data.ResponseCodes...),
		Warnings: WarningSummary{
			Total:     data.Warnings.Total,
			Samples:   append([]string(nil), data.Warnings.Samples...),
			Truncated: data.Warnings.Truncated,
		},
		ReportPath: data.ReportPath,
	}

	return Model{
		data:    cloned,
		section: SectionOverview,
		width:   defaultWidth,
		height:  defaultHeight,
		styles:  newTheme(),
	}
}

func Run(ctx context.Context, data Data, opts ...tea.ProgramOption) error {
	programOpts := make([]tea.ProgramOption, 0, len(opts)+1)
	programOpts = append(programOpts, tea.WithContext(ctx))
	programOpts = append(programOpts, opts...)

	p := tea.NewProgram(NewModel(data), programOpts...)
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("run TUI program: %w", err)
	}
	return nil
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		m.clampScroll()
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

var layoutKeyAliases = map[rune]string{
	'й': "q", 'Й': "Q",
	'р': "h", 'Р': "H",
	'о': "j", 'О': "J",
	'л': "k", 'Л': "K",
	'д': "l", 'Д': "L",
	'п': "g", 'П': "G",
}

func canonicalKey(msg tea.KeyPressMsg) string {
	k := msg.Key()
	if k.Mod&^tea.ModShift != 0 {
		return msg.String()
	}

	code := k.Code
	if k.BaseCode != 0 && (code > unicode.MaxASCII || !unicode.IsPrint(code)) {
		code = k.BaseCode
	}
	if alias, ok := layoutKeyAliases[code]; ok {
		return alias
	}
	if code != k.Code && ((code >= 'a' && code <= 'z') || (code >= 'A' && code <= 'Z')) {
		if k.Mod.Contains(tea.ModShift) || unicode.IsUpper(k.Code) {
			return string(unicode.ToUpper(code))
		}
		return string(unicode.ToLower(code))
	}

	return msg.String()
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := canonicalKey(msg)
	switch key {
	case "q", "Q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		m.clampScroll()
		return m, nil
	case "esc":
		if m.showHelp {
			m.showHelp = false
			m.clampScroll()
		}
		return m, nil
	case "tab", "right", "l":
		m.setSection((m.section + 1) % sectionCount)
		return m, nil
	case "shift+tab", "left", "h":
		m.setSection((m.section - 1 + sectionCount) % sectionCount)
		return m, nil
	case "1":
		m.setSection(SectionOverview)
		return m, nil
	case "2":
		m.setSection(SectionStatusCodes)
		return m, nil
	case "3":
		m.setSection(SectionResources)
		return m, nil
	case "4":
		m.setSection(SectionResponseSizes)
		return m, nil
	case "5":
		m.setSection(SectionSources)
		return m, nil
	case "up", "k":
		m.moveCursor(-1)
		return m, nil
	case "down", "j":
		m.moveCursor(1)
		return m, nil
	case "home", "g":
		m.cursor = 0
		m.offset = 0
		return m, nil
	case "end", "G":
		if count := m.listLength(); count > 0 {
			m.cursor = count - 1
			m.clampScroll()
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) setSection(sec Section) {
	if sec < 0 || sec >= sectionCount {
		return
	}
	m.section = sec
	m.cursor = 0
	m.offset = 0
}

func (m *Model) moveCursor(delta int) {
	count := m.listLength()
	if count == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= count {
		next = count - 1
	}
	m.cursor = next
	m.clampScroll()
}

func (m *Model) listLength() int {
	switch m.section {
	case SectionStatusCodes:
		return len(m.data.ResponseCodes)
	case SectionResources:
		return len(m.data.Resources)
	case SectionSources:
		return len(m.data.Sources) + len(m.data.Warnings.Samples)
	default:
		return 0
	}
}

func (m *Model) visibleRows() int {
	rows := m.height - 14
	if m.showHelp {
		rows -= 5
	}
	if rows < 3 {
		return 3
	}
	return rows
}

func (m *Model) clampScroll() {
	count := m.listLength()
	if count == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor >= count {
		m.cursor = count - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	visible := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
	maxOffset := count - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

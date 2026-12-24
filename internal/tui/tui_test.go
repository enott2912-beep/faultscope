package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func sampleData() Data {
	return Data{
		Sources:       []string{"testdata/sample.log", "https://example.com/access.log"},
		From:          "2025-03-01",
		To:            "2025-03-09",
		TotalRequests: 6,
		ResponseSize: ResponseSize{
			Average: 337.33,
			Max:     1024,
			P95:     1024,
		},
		Resources: []ResourceStat{
			{Resource: "/api/v1/health", Count: 1},
			{Resource: "/api/v1/orders", Count: 1},
			{Resource: "/api/v1/orders/42", Count: 1},
			{Resource: "/api/v1/payments", Count: 1},
			{Resource: "/downloads/product_1", Count: 1},
			{Resource: "/downloads/product_2", Count: 1},
		},
		ResponseCodes: []ResponseCode{
			{Status: 200, Count: 2},
			{Status: 201, Count: 1},
			{Status: 304, Count: 1},
			{Status: 404, Count: 1},
			{Status: 500, Count: 1},
		},
		Warnings: WarningSummary{
			Total:   2,
			Samples: []string{"warning: access.log (line 2): malformed log record", "warning: access.log (line 9): bad status"},
		},
		ReportPath: "out/report.json",
	}
}

func pressKey(m Model, text string) (Model, tea.Cmd) {
	msg := tea.KeyPressMsg(tea.Key{Text: text})
	switch text {
	case "tab":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyTab})
	case "shift+tab":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
	case "left":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyLeft})
	case "right":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyRight})
	case "up":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyUp})
	case "down":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyDown})
	case "home":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyHome})
	case "end":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyEnd})
	case "esc":
		msg = tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape})
	case "ctrl+c":
		msg = tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl})
	}
	updated, cmd := m.Update(msg)
	return updated.(Model), cmd
}

func TestModelNavigation(t *testing.T) {
	t.Parallel()

	m := NewModel(sampleData())
	if m.Init() != nil {
		t.Fatal("Init() should return nil")
	}

	steps := []struct {
		key  string
		want Section
	}{
		{"tab", SectionStatusCodes},
		{"right", SectionResources},
		{"l", SectionResponseSizes},
		{"tab", SectionSources},
		{"tab", SectionOverview},
		{"shift+tab", SectionSources},
		{"left", SectionResponseSizes},
		{"h", SectionResources},
		{"1", SectionOverview},
		{"2", SectionStatusCodes},
		{"3", SectionResources},
		{"4", SectionResponseSizes},
		{"5", SectionSources},
	}

	for _, step := range steps {
		m, _ = pressKey(m, step.key)
		if m.section != step.want {
			t.Fatalf("after %q: section = %v, want %v", step.key, m.section, step.want)
		}
		if m.cursor != 0 || m.offset != 0 {
			t.Fatalf("after %q: cursor/offset not reset (%d, %d)", step.key, m.cursor, m.offset)
		}
	}
}

func pressKeyMsg(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(Model), cmd
}

func TestModelShortcutsWithCyrillicLayout(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		key  tea.Key
	}{
		{name: "classic cyrillic", key: tea.Key{Code: 'й', Text: "й"}},
		{name: "base code layout", key: tea.Key{Code: 'й', Text: "й", BaseCode: 'q'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := NewModel(sampleData())
			_, cmd := pressKeyMsg(m, tea.KeyPressMsg(tc.key))
			if cmd == nil {
				t.Fatal("expected quit command")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatalf("quit command returned %T, want tea.QuitMsg", cmd())
			}
		})
	}

	m := NewModel(sampleData())
	m, _ = pressKey(m, "3")
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'о', Text: "о"}))
	if m.cursor != 1 {
		t.Fatalf("after cyrillic j: cursor = %d, want 1", m.cursor)
	}
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'л', Text: "л"}))
	if m.cursor != 0 {
		t.Fatalf("after cyrillic k: cursor = %d, want 0", m.cursor)
	}
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'р', Text: "р"}))
	if m.section != SectionStatusCodes {
		t.Fatalf("after cyrillic h: section = %v, want %v", m.section, SectionStatusCodes)
	}
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'д', Text: "д"}))
	if m.section != SectionResources {
		t.Fatalf("after cyrillic l: section = %v, want %v", m.section, SectionResources)
	}
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'П', Text: "П", BaseCode: 'g', Mod: tea.ModShift}))
	if m.cursor != len(m.data.Resources)-1 {
		t.Fatalf("after shifted base-code G: cursor = %d, want %d", m.cursor, len(m.data.Resources)-1)
	}
	m, _ = pressKeyMsg(m, tea.KeyPressMsg(tea.Key{Code: 'п', Text: "п"}))
	if m.cursor != 0 {
		t.Fatalf("after cyrillic g: cursor = %d, want 0", m.cursor)
	}
}

func TestModelHelpToggleKeepsCursorVisible(t *testing.T) {
	t.Parallel()

	data := sampleData()
	data.Resources = make([]ResourceStat, 20)
	for i := range data.Resources {
		data.Resources[i] = ResourceStat{Resource: fmt.Sprintf("/resource-%02d", i), Count: 1}
	}

	m := NewModel(data)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)
	m, _ = pressKey(m, "3")
	for range 14 {
		m, _ = pressKey(m, "j")
	}
	if m.cursor != 14 || m.offset != 5 {
		t.Fatalf("initial scroll = (%d, %d), want (14, 5)", m.cursor, m.offset)
	}

	m, _ = pressKey(m, "?")
	if m.offset != 10 {
		t.Fatalf("after opening help: offset = %d, want 10", m.offset)
	}
	m, _ = pressKey(m, "esc")
	if m.offset != 10 {
		t.Fatalf("after closing help: offset = %d, want 10", m.offset)
	}

	m, _ = pressKey(m, "G")
	m, _ = pressKey(m, "?")
	if m.offset != 15 {
		t.Fatalf("after opening help at bottom: offset = %d, want 15", m.offset)
	}
	m, _ = pressKey(m, "esc")
	if m.offset != 10 {
		t.Fatalf("after closing help at bottom: offset = %d, want 10", m.offset)
	}
}

func TestModelWarningBadgeGrammar(t *testing.T) {
	t.Parallel()

	data := sampleData()
	data.Warnings.Total = 1
	data.Warnings.Samples = []string{"warning: single"}
	content := NewModel(data).View().Content
	if !strings.Contains(content, "1 warning") || strings.Contains(content, "1 warnings") {
		t.Fatalf("expected singular warning badge, got:\n%s", content)
	}
}

func TestModelCursorAndScrollBounds(t *testing.T) {
	t.Parallel()

	m := NewModel(sampleData())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 17})
	m = updated.(Model)
	m, _ = pressKey(m, "3")

	m, _ = pressKey(m, "up")
	if m.cursor != 0 {
		t.Fatalf("cursor moved below 0: %d", m.cursor)
	}

	for range 4 {
		m, _ = pressKey(m, "j")
	}
	if m.cursor != 4 {
		t.Fatalf("cursor = %d, want 4", m.cursor)
	}
	if m.offset != 2 {
		t.Fatalf("offset = %d, want 2", m.offset)
	}

	m, _ = pressKey(m, "G")
	if m.cursor != 5 {
		t.Fatalf("after G: cursor = %d, want 5", m.cursor)
	}
	m, _ = pressKey(m, "down")
	if m.cursor != 5 {
		t.Fatalf("cursor exceeded last item: %d", m.cursor)
	}

	m, _ = pressKey(m, "g")
	if m.cursor != 0 || m.offset != 0 {
		t.Fatalf("after g: cursor/offset = (%d, %d), want (0, 0)", m.cursor, m.offset)
	}
}

func TestModelHelpAndQuit(t *testing.T) {
	t.Parallel()

	m := NewModel(sampleData())
	m, _ = pressKey(m, "?")
	if !m.showHelp {
		t.Fatal("expected help overlay to open on '?'")
	}
	if !strings.Contains(m.View().Content, "Keyboard Shortcuts") {
		t.Fatal("help overlay missing from rendered view")
	}

	m, _ = pressKey(m, "esc")
	if m.showHelp {
		t.Fatal("expected help overlay to close on esc")
	}

	for _, key := range []string{"q", "ctrl+c"} {
		_, cmd := pressKey(m, key)
		if cmd == nil {
			t.Fatalf("%q should return quit command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%q command returned %T, want tea.QuitMsg", key, cmd())
		}
	}
}

func TestModelViewsContainKeyMetrics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key  string
		want []string
	}{
		{
			key:  "1",
			want: []string{"FaultScope", "2025-03-01 → 2025-03-09", "2 warnings", "TOTAL REQUESTS", "337.33 B", "1.00 KiB", "HTTP Status Classes", "Top Resources"},
		},
		{
			key:  "2",
			want: []string{"HTTP Status Distribution", "200", "201", "304", "404", "500", "33.3%"},
		},
		{
			key:  "3",
			want: []string{"Top Requested Resources", "/api/v1/health", "/downloads/product_2", "Selected:"},
		},
		{
			key:  "4",
			want: []string{"Response Size Metrics", "AVERAGE", "P95 (NEAREST-RANK)", "MAXIMUM", "337.33 bytes", "1024 bytes", "ceil(0.95 * N)"},
		},
		{
			key:  "5",
			want: []string{"Sources & Malformed-Record Warnings", "testdata/sample.log", "https://example.com/access.log", "malformed log record", "out/report.json"},
		},
	}

	for _, tc := range tests {
		t.Run("tab_"+tc.key, func(t *testing.T) {
			t.Parallel()

			m := NewModel(sampleData())
			m, _ = pressKey(m, tc.key)
			v := m.View()
			if !v.AltScreen {
				t.Fatal("expected AltScreen = true")
			}
			for _, sub := range tc.want {
				if !strings.Contains(v.Content, sub) {
					t.Errorf("view missing %q:\n%s", sub, v.Content)
				}
			}
		})
	}
}

func TestModelResponsiveAndEmptyStates(t *testing.T) {
	t.Parallel()

	sizes := []struct {
		name   string
		width  int
		height int
		want   string
	}{
		{name: "wide", width: 140, height: 45, want: "FaultScope"},
		{name: "standard", width: 100, height: 30, want: "FaultScope"},
		{name: "narrow", width: 65, height: 24, want: "FaultScope"},
		{name: "tiny", width: 30, height: 10, want: "Resize terminal"},
	}

	for _, tc := range sizes {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := NewModel(sampleData())
			updated, _ := m.Update(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			content := updated.(Model).View().Content
			if !strings.Contains(content, tc.want) {
				t.Errorf("size %dx%d missing %q:\n%s", tc.width, tc.height, tc.want, content)
			}
		})
	}

	t.Run("empty dataset", func(t *testing.T) {
		t.Parallel()

		empty := Data{
			Sources: []string{"empty.log"},
		}
		m := NewModel(empty)
		if !strings.Contains(m.View().Content, "No matching log records") {
			t.Errorf("expected empty notice, got:\n%s", m.View().Content)
		}
		m, _ = pressKey(m, "5")
		if !strings.Contains(m.View().Content, "empty.log") {
			t.Errorf("expected source in empty dataset tab 5, got:\n%s", m.View().Content)
		}
	})
}

func TestFormatHelpers(t *testing.T) {
	t.Parallel()

	if got := formatBytes(42); got != "42 B" {
		t.Errorf("formatBytes(42) = %q", got)
	}
	if got := formatBytes(337.33); got != "337.33 B" {
		t.Errorf("formatBytes(337.33) = %q", got)
	}
	if got := formatBytes(2048); got != "2.00 KiB" {
		t.Errorf("formatBytes(2048) = %q", got)
	}
	if got := formatBytes(2 * 1024 * 1024); got != "2.00 MiB" {
		t.Errorf("formatBytes(2 MiB) = %q", got)
	}
	if got := formatInt(1234567); got != "1,234,567" {
		t.Errorf("formatInt(1234567) = %q", got)
	}
	if got := truncateRunes("abcdefgh", 5); got != "abcd…" {
		t.Errorf("truncateRunes = %q", got)
	}
}

func TestResourcesBarStaysOnSameLine(t *testing.T) {
	t.Parallel()

	m := NewModel(sampleData())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)
	m, _ = pressKey(m, "3")

	content := m.View().Content
	for _, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "/api/v1/health") && !strings.Contains(line, "Selected:") && !strings.Contains(line, barFilledChar) {
			t.Fatalf("expected relative bar on same line as resource path, got:\n%s", content)
		}
	}
}

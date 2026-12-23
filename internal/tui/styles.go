package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

type theme struct {
	brand       lipgloss.Style
	meta        lipgloss.Style
	warnBadge   lipgloss.Style
	okBadge     lipgloss.Style
	tabActive   lipgloss.Style
	tabInactive lipgloss.Style
	panel       lipgloss.Style
	card        lipgloss.Style
	cardLabel   lipgloss.Style
	cardValue   lipgloss.Style
	cardHint    lipgloss.Style
	sectionHead lipgloss.Style
	tableHead   lipgloss.Style
	rowSelected lipgloss.Style
	detailBar   lipgloss.Style
	footer      lipgloss.Style
	helpBox     lipgloss.Style
	muted       lipgloss.Style
	emptyBox    lipgloss.Style
	accent      lipgloss.Style

	colorBrand lipgloss.Style
	colorTrack color.Color
	color2xx   color.Color
	color3xx   color.Color
	color4xx   color.Color
	color5xx   color.Color
	colorOther color.Color
	colorAvg   color.Color
	colorP95   color.Color
	colorMax   color.Color
}

func newTheme() theme {
	cyan := lipgloss.Color("#22D3EE")
	sky := lipgloss.Color("#38BDF8")
	emerald := lipgloss.Color("#34D399")
	amber := lipgloss.Color("#FBBF24")
	rose := lipgloss.Color("#F87171")
	violet := lipgloss.Color("#A78BFA")
	slateText := lipgloss.Color("#E2E8F0")
	slateMuted := lipgloss.Color("#94A3B8")
	slateBorder := lipgloss.Color("#334155")
	slateSurface := lipgloss.Color("#1E293B")
	slateDark := lipgloss.Color("#0F172A")

	return theme{
		brand: lipgloss.NewStyle().
			Bold(true).
			Foreground(slateDark).
			Background(cyan).
			Padding(0, 1),
		meta: lipgloss.NewStyle().
			Foreground(slateMuted),
		warnBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(slateDark).
			Background(amber).
			Padding(0, 1),
		okBadge: lipgloss.NewStyle().
			Foreground(emerald).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(emerald).
			Padding(0, 1),
		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(slateDark).
			Background(sky).
			Padding(0, 1),
		tabInactive: lipgloss.NewStyle().
			Foreground(slateMuted).
			Background(slateSurface).
			Padding(0, 1),
		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(slateBorder).
			Padding(1, 2),
		card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(slateBorder).
			Padding(0, 1),
		cardLabel: lipgloss.NewStyle().
			Foreground(slateMuted).
			Bold(true),
		cardValue: lipgloss.NewStyle().
			Foreground(slateText).
			Bold(true),
		cardHint: lipgloss.NewStyle().
			Foreground(slateMuted),
		sectionHead: lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true),
		tableHead: lipgloss.NewStyle().
			Foreground(slateMuted).
			Bold(true),
		rowSelected: lipgloss.NewStyle().
			Foreground(slateDark).
			Background(cyan).
			Bold(true),
		detailBar: lipgloss.NewStyle().
			Foreground(slateText).
			Background(slateSurface).
			Padding(0, 1),
		footer: lipgloss.NewStyle().
			Foreground(slateMuted),
		helpBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(cyan).
			Padding(0, 2),
		muted: lipgloss.NewStyle().
			Foreground(slateMuted),
		emptyBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(amber).
			Foreground(slateText).
			Padding(1, 2),
		accent: lipgloss.NewStyle().
			Foreground(sky).
			Bold(true),
		colorBrand: lipgloss.NewStyle().
			Foreground(cyan).
			Bold(true),
		colorTrack: slateBorder,
		color2xx:   emerald,
		color3xx:   sky,
		color4xx:   amber,
		color5xx:   rose,
		colorOther: slateMuted,
		colorAvg:   sky,
		colorP95:   violet,
		colorMax:   amber,
	}
}

func (t theme) statusColor(code int) color.Color {
	switch {
	case code >= 200 && code < 300:
		return t.color2xx
	case code >= 300 && code < 400:
		return t.color3xx
	case code >= 400 && code < 500:
		return t.color4xx
	case code >= 500 && code < 600:
		return t.color5xx
	default:
		return t.colorOther
	}
}

func (t theme) classColor(class string) color.Color {
	switch class {
	case "2xx":
		return t.color2xx
	case "3xx":
		return t.color3xx
	case "4xx":
		return t.color4xx
	case "5xx":
		return t.color5xx
	default:
		return t.colorOther
	}
}

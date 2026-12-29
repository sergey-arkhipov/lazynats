// Package theme centralizes all application colors and styles.
// The idea is for a designer to modify the Palette or an external YAML file
// without touching component code—components request styles from the Theme
// rather than defining lipgloss.Color values inline.
package theme

import (
	"lazynats/internal/ui/format"

	"github.com/charmbracelet/lipgloss"
)

// Palette — a set of named colors. This is the minimum that can
// be moved to an external config for the designer (see loader.go).
type Palette struct {
	Background  string `yaml:"background"`
	Foreground  string `yaml:"foreground"`
	Border      string `yaml:"border"`
	BorderFocus string `yaml:"border_focus"`
	Accent      string `yaml:"accent"`
	Muted       string `yaml:"muted"`
	Danger      string `yaml:"danger"`
	Success     string `yaml:"success"`
	Warning     string `yaml:"warning"`
	SelectionBg string `yaml:"selection_bg"`
	SelectionFg string `yaml:"selection_fg"`
	JSONKey     string `yaml:"json_key"`
	JSONStr     string `yaml:"json_str"`
	JSONNum     string `yaml:"json_num"`
	JSONLit     string `yaml:"json_lit"`
	JSONPunc    string `yaml:"json_punc"`
	FilterMatch string `yaml:"filter_match"`
}

// DefaultPalette — default dark theme
func DefaultPalette() Palette {
	return Palette{
		Background:  "#1e1e2e",
		Foreground:  "#cdd6f4",
		Border:      "#45475a",
		BorderFocus: "#89b4fa",
		Accent:      "#89b4fa",
		Muted:       "#6c7086",
		Danger:      "#f38ba8",
		Success:     "#a6e3a1",
		Warning:     "#f9e2af",
		SelectionBg: "#313244",
		SelectionFg: "#cdd6f4",
		JSONKey:     "#7EE787",
		JSONStr:     "#A5D6FF",
		JSONNum:     "#79C0FF",
		JSONLit:     "#FF7B72",
		JSONPunc:    "#C9D1D9",
		FilterMatch: "#f9e2af",
	}
}

// Theme — ready-to-use lipgloss styles derived from the Palette.
// UI components should reference this rather than creating styles themselves.
type Theme struct {
	Palette Palette

	Base          lipgloss.Style
	PanelBorder   lipgloss.Style
	PanelBorderOn lipgloss.Style // active panel
	Title         lipgloss.Style
	ListItem      lipgloss.Style
	ListItemSel   lipgloss.Style
	StatusBar     lipgloss.Style
	StatusBarKey  lipgloss.Style
	Muted         lipgloss.Style
	Danger        lipgloss.Style
	Success       lipgloss.Style
	Warning       lipgloss.Style
	// Generic "entry name / entry meta" pair, used for detail lists
	// (consumers, and anything similar later).
	EntryName      lipgloss.Style
	EntryNameMuted lipgloss.Style
	EntryMeta      lipgloss.Style
	// SectionHeader — "State: ----", "Limits: ----" и т.п.
	SectionHeader lipgloss.Style
	// Label / Value — колонки "Messages:" / "123"
	Label lipgloss.Style
	Value lipgloss.Style
	// Выделение поиска
	FilterMatch lipgloss.Style
}

// New  Theme from Palette.
func New(p Palette) Theme {
	base := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Foreground))

	panelBorder := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.Border)).
		Padding(0, 1)

	panelBorderOn := panelBorder.
		BorderForeground(lipgloss.Color(p.BorderFocus))

	return Theme{
		Palette: p,

		Base:          base,
		PanelBorder:   panelBorder,
		PanelBorderOn: panelBorderOn,

		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent)),

		ListItem: base,

		ListItemSel: lipgloss.NewStyle().
			Background(lipgloss.Color(p.SelectionBg)).
			Foreground(lipgloss.Color(p.SelectionFg)).
			Bold(true),

		StatusBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)),

		StatusBarKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Accent)).
			Bold(true),

		Muted:     lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted)),
		Danger:    lipgloss.NewStyle().Foreground(lipgloss.Color(p.Danger)),
		Success:   lipgloss.NewStyle().Foreground(lipgloss.Color(p.Success)),
		Warning:   lipgloss.NewStyle().Foreground(lipgloss.Color(p.Warning)),
		EntryName: base.Bold(true),
		EntryNameMuted: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)).
			Bold(true),
		EntryMeta: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)).
			PaddingLeft(4),
		SectionHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent)).
			MarginTop(1),
		Label: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)).
			Width(18), // фиксированная ширина колонки — ровное выравнивание
		Value: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Foreground)),
		FilterMatch: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.FilterMatch)).
			Bold(true).
			Underline(true),
	}
}

// Default return derault theme
func Default() Theme {
	return New(DefaultPalette())
}

// Row рендерит строку "Label:  Value\n" с выравниванием лейбла.
func (t Theme) Row(label, value string) string {
	return t.Label.Render(label) + t.Value.Render(value) + "\n"
}

// Section рендерит заголовок секции с переводом строки.
func (t Theme) Section(title string) string {
	return t.SectionHeader.Render(title) + "\n"
}

// Bool рендерит true/false в Success/Warning цвете.
func (t Theme) Bool(v bool) string {
	if v {
		return t.Success.Render("true")
	}
	return t.Warning.Render("false")
}

// BoolRow — Bool + лейбл + перевод строки.
func (t Theme) BoolRow(label string, v bool) string {
	return t.Label.Render(label) + t.Bool(v) + "\n"
}

// JSONPalette returns the color set for format.HighlightJSONLine.
func (t Theme) JSONPalette() format.JSONPalette {
	return format.JSONPalette{
		Key:  t.Palette.JSONKey,
		Str:  t.Palette.JSONStr,
		Num:  t.Palette.JSONNum,
		Lit:  t.Palette.JSONLit,
		Punc: t.Palette.JSONPunc,
	}
}

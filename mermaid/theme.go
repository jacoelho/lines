package mermaid

import (
	"cmp"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

var (
	darkTheme = diagram.Theme{
		Background: diagram.RGB(0x14, 0x18, 0x21), NodeFill: diagram.RGB(0x23, 0x2a, 0x38), NodeStroke: diagram.RGB(0x8f, 0xa3, 0xc8),
		ContainerFill: diagram.RGB(0x1b, 0x20, 0x2c), ContainerStroke: diagram.RGB(0x4a, 0x56, 0x72),
		HeaderFill: diagram.RGB(0x30, 0x3a, 0x4e), RowFill: diagram.RGB(0x1b, 0x20, 0x2c), NoteFill: diagram.RGB(0x3d, 0x36, 0x20),
		Line: diagram.RGB(0x9f, 0xb0, 0xd0), Text: diagram.RGB(0xe8, 0xec, 0xf4), MutedText: diagram.RGB(0xa9, 0xb4, 0xc9),
		Series: [diagram.SeriesColors]diagram.Color{
			diagram.RGB(0x33, 0x8c, 0xed), diagram.RGB(0xe7, 0x66, 0x24), diagram.RGB(0x00, 0xa8, 0x88), diagram.RGB(0xd2, 0x8e, 0x05),
			diagram.RGB(0xe2, 0x4d, 0x8b), diagram.RGB(0x0a, 0xac, 0x23), diagram.RGB(0x98, 0x87, 0xef), diagram.RGB(0xeb, 0x62, 0x63),
			diagram.RGB(0x8b, 0x95, 0xa8),
		},
	}
	neutralTheme = diagram.Theme{
		Background: diagram.RGB(0xff, 0xff, 0xff), NodeFill: diagram.RGB(0xf2, 0xf2, 0xf2), NodeStroke: diagram.RGB(0x55, 0x55, 0x55),
		ContainerFill: diagram.RGB(0xfa, 0xfa, 0xfa), ContainerStroke: diagram.RGB(0xbb, 0xbb, 0xbb),
		HeaderFill: diagram.RGB(0xe0, 0xe0, 0xe0), RowFill: diagram.RGB(0xff, 0xff, 0xff), NoteFill: diagram.RGB(0xe8, 0xe8, 0xe8),
		Line: diagram.RGB(0x55, 0x55, 0x55), Text: diagram.RGB(0x22, 0x22, 0x22), MutedText: diagram.RGB(0x5c, 0x5c, 0x5c),
	}
	forestTheme = diagram.Theme{
		Background: diagram.RGB(0xff, 0xff, 0xff), NodeFill: diagram.RGB(0xe6, 0xf4, 0xe1), NodeStroke: diagram.RGB(0x2f, 0x6b, 0x34),
		ContainerFill: diagram.RGB(0xf6, 0xfb, 0xf4), ContainerStroke: diagram.RGB(0xa9, 0xc9, 0xa4),
		HeaderFill: diagram.RGB(0xcd, 0xe7, 0xc5), RowFill: diagram.RGB(0xff, 0xff, 0xff), NoteFill: diagram.RGB(0xff, 0xf8, 0xdc),
		Line: diagram.RGB(0x2f, 0x6b, 0x34), Text: diagram.RGB(0x1b, 0x2b, 0x1c), MutedText: diagram.RGB(0x4c, 0x61, 0x50),
	}
)

// themes holds the colours for each name that Mermaid gives to a theme. Where Mermaid has more light and dark themes
// than this library, several names share one.
var themes = map[string]diagram.Theme{
	"default": {}, "null": {}, "auto": {}, "base": {}, "classic": {}, "neo": {}, "redux": {}, "redux-color": {},
	"dark": darkTheme, "classic-dark": darkTheme, "neo-dark": darkTheme, "redux-dark": darkTheme, "redux-dark-color": darkTheme,
	"neutral": neutralTheme,
	"forest":  forestTheme,
}

// themeVariable is a colour of Mermaid that this library has as well.
type themeVariable struct {
	name  string
	color func(*diagram.Theme) *diagram.Color
}

func background(t *diagram.Theme) *diagram.Color      { return &t.Background }
func text(t *diagram.Theme) *diagram.Color            { return &t.Text }
func messageText(t *diagram.Theme) *diagram.Color     { return &t.MessageText }
func mutedText(t *diagram.Theme) *diagram.Color       { return &t.MutedText }
func line(t *diagram.Theme) *diagram.Color            { return &t.Line }
func nodeFill(t *diagram.Theme) *diagram.Color        { return &t.NodeFill }
func nodeStroke(t *diagram.Theme) *diagram.Color      { return &t.NodeStroke }
func nodeText(t *diagram.Theme) *diagram.Color        { return &t.NodeText }
func containerFill(t *diagram.Theme) *diagram.Color   { return &t.ContainerFill }
func containerStroke(t *diagram.Theme) *diagram.Color { return &t.ContainerStroke }
func headerFill(t *diagram.Theme) *diagram.Color      { return &t.HeaderFill }
func rowFill(t *diagram.Theme) *diagram.Color         { return &t.RowFill }
func noteFill(t *diagram.Theme) *diagram.Color        { return &t.NoteFill }

func series(index int) func(*diagram.Theme) *diagram.Color {
	return func(t *diagram.Theme) *diagram.Color { return &t.Series[index] }
}

// themeVariables are those of all kinds. A later one wins over an earlier one. A kind can have variables of its own, which
// replace the ones here with the same name.
var themeVariables = []themeVariable{
	{"background", background},
	{"textColor", text},
	{"textColor", mutedText},
	{"lineColor", line},
	{"primaryColor", nodeFill},
	{"primaryBorderColor", nodeStroke},
	{"primaryTextColor", nodeText},
	{"tertiaryColor", containerFill},
	{"tertiaryBorderColor", containerStroke},
	{"mainBkg", nodeFill},
	{"nodeBorder", nodeStroke},
	{"nodeTextColor", nodeText},
	{"clusterBkg", containerFill},
	{"clusterBorder", containerStroke},
	{"noteBkgColor", noteFill},
}

func (g grammar) themeVariables() []themeVariable {
	shared := slices.DeleteFunc(slices.Clone(themeVariables), func(v themeVariable) bool {
		return slices.ContainsFunc(g.colors, func(own themeVariable) bool { return own.name == v.name })
	})
	return append(shared, g.colors...)
}

func ofTheme(path []string) bool { return path[0] == "theme" || path[0] == "themeVariables" }

type themeSettings struct {
	theme  *diagram.Theme
	colors map[string]diagram.Color
}

func (t *themeSettings) apply(src source, s setting, path []string, variables []themeVariable) *Error {
	if path[0] == "theme" {
		named, known := themes[s.value]
		if !known || len(path) != 1 {
			return src.unusable(s)
		}
		t.theme = &named
		return nil
	}
	if len(path) == 1 {
		if s.unread || s.value != "" && s.value != "null" {
			return src.unusable(s)
		}
		return nil
	}
	if s.value == "null" || !slices.ContainsFunc(variables, func(v themeVariable) bool { return v.name == path[1] }) {
		return nil
	}
	color, ok := src.colorOf(s)
	if !ok || len(path) != 2 {
		return src.unusable(s)
	}
	t.colors[path[1]] = color
	return nil
}

// theme returns the colours that the settings ask for, and the settings that it cannot use, in the order of the text.
// Of two settings with one name, the last that can be used counts. Those in the section of the kind win over those for all
// kinds, and the variables win over the theme.
func (d *document) theme(g grammar) (theme diagram.Theme, ignored []*Error) {
	if !slices.ContainsFunc(d.settings, func(s setting) bool {
		path, _ := g.scope(s)
		return len(path) > 0 && ofTheme(path)
	}) {
		return diagram.Theme{}, nil
	}
	shared, own := themeSettings{colors: map[string]diagram.Color{}}, themeSettings{colors: map[string]diagram.Color{}}
	variables := g.themeVariables()
	for _, s := range d.settings {
		path, scoped := g.scope(s)
		if len(path) == 0 || !ofTheme(path) {
			continue
		}
		chosen := &shared
		if scoped {
			chosen = &own
		}
		if err := chosen.apply(d.src, s, path, variables); err != nil {
			ignored = append(ignored, err)
		}
	}
	if chosen := cmp.Or(own.theme, shared.theme); chosen != nil {
		theme = *chosen
	}
	for _, colors := range []map[string]diagram.Color{shared.colors, own.colors} {
		for _, v := range variables {
			if color, found := colors[v.name]; found {
				*v.color(&theme) = color
			}
		}
	}
	return theme, ignored
}

func (s source) colorOf(asked setting) (diagram.Color, bool) {
	value := newCursor(s, asked.valueAt, asked.valueAt+offset(len(asked.value)))
	color, known := readColor(&value)
	return color, known && value.expectEnd() == nil
}

func (s source) unusable(asked setting) *Error {
	if asked.value == "" {
		return s.refuseSetting(asked)
	}
	return s.fail(Unsupported, asked.valueAt, asked.value)
}

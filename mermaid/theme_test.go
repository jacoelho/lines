package mermaid_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
)

func themeOf(t *testing.T, text string) diagram.Theme {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	return d.Theme
}

func TestThemeVariablesSetTheColoursOfTheTheme(t *testing.T) {
	red, blue, lime := diagram.RGB(255, 0, 0), diagram.RGB(0, 0, 255), diagram.RGB(0, 255, 0)
	const flow, talk, table = "flowchart LR\n A --> B\n", "sequenceDiagram\n A->>B: hi\n", "erDiagram\n A\n"
	for name, c := range map[string]struct {
		text string
		want diagram.Theme
	}{
		"nodes": {
			"---\nconfig:\n  themeVariables:\n    primaryColor: '#f00'\n    primaryTextColor: \"#0000ff\"\n    primaryBorderColor: lime # border\n---\n" + flow,
			diagram.Theme{NodeFill: red, NodeText: blue, NodeStroke: lime},
		},
		"the exact name wins in any order": {
			"%%{init: {'themeVariables': {'mainBkg': '#ff0000', 'primaryColor': '#0000ff'}}}%%\n" + flow,
			diagram.Theme{NodeFill: red},
		},
		"the kind wins over all kinds": {
			"---\nconfig:\n  flowchart:\n    themeVariables:\n      lineColor: red\n  themeVariables:\n    lineColor: blue\n    textColor: rgb(0, 255, 0)\n---\n" + flow,
			diagram.Theme{Line: red, Text: lime, MutedText: lime},
		},
		"another kind": {"%%{init: {'er': {'theme': 'dark', 'themeVariables': {'lineColor': 'red'}}}}%%\n" + flow, diagram.Theme{}},
		"a colour of a sequence": {
			"%%{init: {'themeVariables': {'actorBkg': 'red', 'signalColor': 'blue', 'signalTextColor': 'red', 'actorLineColor': 'blue'}}}%%\n" + talk,
			diagram.Theme{NodeFill: red, Line: blue, MessageText: red},
		},
		"it is not of a flowchart": {"%%{init: {'themeVariables': {'actorBkg': 'red'}}}%%\n" + flow, diagram.Theme{}},
		"rows of a table":          {"%%{init: {'themeVariables': {'rowOdd': 'red', 'rowEven': 'blue'}}}%%\n" + table, diagram.Theme{RowFill: red, NodeFill: blue}},
		"header of a table":        {"%%{init: {'themeVariables': {'primaryColor': 'red'}}}%%\n" + table, diagram.Theme{HeaderFill: red}},
		"slices": {
			"%%{init: {'themeVariables': {'pie1': 'red', 'pie8': 'blue', 'pie10': 'lime'}}}%%\npie\n \"A\": 1\n",
			diagram.Theme{Series: [diagram.SeriesColors]diagram.Color{0: red, 7: blue}},
		},
		"a colour by hue":        {"%%{init: {'themeVariables': {'lineColor': 'hsl(-240, 100%, 50%)', 'nodeTextColor': 'hsl(480, 100%, 50%)', 'primaryColor': 'hsl(0, 100%, 50%)'}}}%%\n" + flow, diagram.Theme{Line: lime, NodeText: lime, NodeFill: red}},
		"no colour":              {"%%{init: {'themeVariables': {'lineColor': null}}}%%\n" + flow, diagram.Theme{}},
		"no theme":               {"---\nconfig:\n  theme: null\n---\n" + flow, diagram.Theme{}},
		"names without a colour": {"%%{init: {'themeVariables': {'fontSize': '9px', 'darkMode': true, 'xyChart': {'a': 'b'}, 'c': ['d']}}}%%\n" + flow, diagram.Theme{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := themeOf(t, c.text); got != c.want {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestVariablesWinOverTheThemeThatTheyChange(t *testing.T) {
	const flow = "flowchart LR\n A --> B\n"
	want := themeOf(t, "%%{init: {'theme': 'dark'}}%%\n"+flow)
	if want == (diagram.Theme{}) {
		t.Fatal("the dark theme has the built-in colours")
	}
	want.Line = diagram.RGB(255, 0, 0)
	if got := themeOf(t, "%%{init: {'themeVariables': {'lineColor': 'red'}, 'theme': 'dark'}}%%\n"+flow); got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestThemeOfTheKindWins(t *testing.T) {
	const flow = "flowchart LR\n A --> B\n"
	got, want := themeOf(t, "---\nconfig:\n  flowchart:\n    theme: forest\n  theme: dark\n---\n"+flow), themeOf(t, "---\nconfig:\n  theme: forest\n---\n"+flow)
	if got != want || got == (diagram.Theme{}) {
		t.Errorf("got %+v, want the forest theme %+v", got, want)
	}
}

func TestTextOfEveryThemeIsReadable(t *testing.T) {
	for _, name := range []string{
		"default", "dark", "auto", "base", "classic", "classic-dark", "neo", "neo-dark", "redux", "redux-dark", "redux-color",
		"redux-dark-color", "neutral", "forest",
	} {
		theme := themeOf(t, "---\nconfig:\n  theme: "+name+"\n---\nflowchart LR\n A --> B\n")
		if theme == (diagram.Theme{}) {
			continue
		}
		for text, color := range map[string]diagram.Color{"text": theme.Text, "muted text": theme.MutedText} {
			for place, fill := range map[string]diagram.Color{
				"background": theme.Background, "node": theme.NodeFill, "container": theme.ContainerFill, "header": theme.HeaderFill,
				"row": theme.RowFill, "note": theme.NoteFill,
			} {
				if got := contrast(color, fill); got < 4.5 {
					t.Errorf("%s: %s on %s has a contrast of %.1f, want 4.5", name, text, place, got)
				}
			}
		}
	}
}

func contrast(a, b diagram.Color) float64 {
	light := func(c diagram.Color) float64 {
		r, g, b, _ := c.RGB()
		return 0.2126*math.Pow(float64(r)/255, 2.2) + 0.7152*math.Pow(float64(g)/255, 2.2) + 0.0722*math.Pow(float64(b)/255, 2.2) + 0.05
	}
	return max(light(a)/light(b), light(b)/light(a))
}

func TestThemeThatCannotBeUsedIsIgnoredWithItsPlace(t *testing.T) {
	const flow = "flowchart LR\n A --> B\n"
	for text, want := range map[string]mermaid.Error{
		"---\nconfig:\n  theme: drak\n---\n":                                {Line: 3, Column: 10, Text: "drak"},
		"---\nconfig:\n  theme:\n    name: dark\n---\n":                     {Line: 4, Column: 11, Text: "dark"},
		"---\nconfig:\n  themeVariables: red\n---\n":                        {Line: 3, Column: 19, Text: "red"},
		"%%{init: {'themeVariables': {'lineColor': {'a': 'red'}}}}%%\n":     {Line: 1, Column: 50, Text: "red"},
		"%%{init: {'theme': 'x y'}}%%\n":                                    {Line: 1, Column: 21, Text: "x y"},
		"---\nconfig:\n  theme:\n---\n":                                     {Line: 3, Column: 3, Text: "theme:"},
		"---\nconfig:\n  theme: [dark]\n---\n":                              {Line: 3, Column: 3, Text: "theme: [dark]"},
		"---\nconfig:\n  themeVariables:\n    lineColor: '#12'\n---\n":      {Line: 4, Column: 17, Text: "#12"},
		"---\nconfig:\n  themeVariables:\n    lineColor: #ff0000\n---\n":    {Line: 4, Column: 5, Text: "lineColor: #ff0000"},
		"---\nconfig:\n  themeVariables:\n    mainBkg: reddish\n---\n":      {Line: 4, Column: 14, Text: "reddish"},
		"%%{init: {'flowchart': {'themeVariables': {'mainBkg': 'q'}}}}%%\n": {Line: 1, Column: 56, Text: "q"},
	} {
		want.Reason = mermaid.Unsupported
		got, err := mermaid.Parse(text+flow, mermaid.Options{})
		ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
		if !ok || len(ignored.Settings) != 1 || *ignored.Settings[0] != want {
			t.Errorf("got  %v\nwant %v in\n%s", err, &want, text)
		}
		plain, err := mermaid.Parse(flow, mermaid.Options{})
		if err != nil || !reflect.DeepEqual(got, plain) {
			t.Errorf("got  %+v\nwant %+v and no error, got %v in\n%s", got, plain, err, text)
		}
	}
}

func TestStylesThatCannotBeDrawnAreIgnoredWithTheirPlace(t *testing.T) {
	for _, tt := range []struct {
		text, plain string
		want        mermaid.Error
	}{
		{"graph\na\nstyle a fill:url(x),color:red", "graph\na\nstyle a color:red", mermaid.Error{Line: 3, Column: 9, Text: "fill:url(x)"}},
		{"graph\na\nstyle a stroke:none", "graph\na", mermaid.Error{Line: 3, Column: 9, Text: "stroke:none"}},
		{"graph\na\nclassDef default font:12px Arial, sans-serif,color:red", "graph\na\nclassDef default color:red", mermaid.Error{Line: 3, Column: 18, Text: "font:12px Arial, sans-serif"}},
		{"graph\na\nstyle a fill:red !important,color:blue", "graph\na\nstyle a color:blue", mermaid.Error{Line: 3, Column: 9, Text: "fill:red !important"}},
		{"graph\nsubgraph s [Orders]\na\nend\ns@{ shape: fork }", "graph\nsubgraph s [Orders]\na\nend", mermaid.Error{Line: 5, Column: 5, Text: "shape: fork"}},
		{"graph\na\nstyle a stroke-width:0", "graph\na", mermaid.Error{Line: 3, Column: 9, Text: "stroke-width:0"}},
		{"graph\na --> b\nlinkStyle 0 opacity:0.5", "graph\na --> b", mermaid.Error{Line: 3, Column: 13, Text: "opacity:0.5"}},
		{"stateDiagram-v2\na\nclassDef a font-style:italic", "stateDiagram-v2\na", mermaid.Error{Line: 3, Column: 12, Text: "font-style:italic"}},
		{"graph\na@{ shape: bolt, label: \"now\" }", "graph\na@{ shape: bolt }", mermaid.Error{Line: 2, Column: 18, Text: "label: now"}},
		{"---\nconfig:\n  sankey:\n    nodeColors:\n      A: sky\n---\nsankey\nA,B,1", "sankey\nA,B,1", mermaid.Error{Line: 5, Column: 10, Text: "sky"}},
	} {
		tt.want.Reason = mermaid.Unsupported
		got, err := mermaid.Parse(tt.text, mermaid.Options{})
		ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
		if !ok || len(ignored.Settings) != 1 || *ignored.Settings[0] != tt.want {
			t.Errorf("got  %v\nwant %v in\n%s", err, &tt.want, tt.text)
		}
		if plain := parse(t, tt.plain); !reflect.DeepEqual(got, plain) {
			t.Errorf("got  %+v\nwant %+v in\n%s", got, plain, tt.text)
		}
	}
}

func TestSettingsBesideAnIgnoredOneKeepTheirEffect(t *testing.T) {
	got, err := mermaid.Parse(`---
config:
  theme: dark
  themeVariables:
    textColor: transparent
    lineColor: red
    primaryColor: rgba(0, 0, 255, 0.5)
  flowchart:
    theme: drak
---
flowchart LR
 A --> B
`, mermaid.Options{})
	want := themeOf(t, "---\nconfig:\n  theme: dark\n---\nflowchart LR\n A --> B\n")
	want.Line = diagram.RGB(255, 0, 0)
	if got.Theme != want {
		t.Errorf("got  %+v\nwant %+v", got.Theme, want)
	}
	ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
	if !ok {
		t.Fatalf("got the error %v, want the ignored settings", err)
	}
	var texts []string
	for _, s := range ignored.Settings {
		texts = append(texts, s.Text)
	}
	if want := []string{"transparent", "rgba(0, 0, 255, 0.5)", "drak"}; !slices.Equal(texts, want) {
		t.Errorf("ignored %q, want %q", texts, want)
	}
}

func TestLastUsableSettingOfThemeCounts(t *testing.T) {
	first := "---\nconfig:\n  theme: dark\n  themeVariables:\n    lineColor: red\n---\n"
	want := themeOf(t, first+"flowchart LR\n A --> B\n")
	got, err := mermaid.Parse(first+"%%{init: {'theme': 'drak', 'themeVariables': {'lineColor': 'transparent'}}}%%\nflowchart LR\n A --> B\n", mermaid.Options{})
	if ignored, ok := errors.AsType[*mermaid.IgnoredError](err); !ok || len(ignored.Settings) != 2 {
		t.Errorf("got the error %v, want two ignored settings", err)
	}
	if got.Theme != want {
		t.Errorf("got  %+v\nwant %+v", got.Theme, want)
	}
}

func TestInvalidDiagramIsNotHiddenByAnIgnoredTheme(t *testing.T) {
	d, err := mermaid.Parse("%%{init: {'theme': 'drak'}}%%\nflowchart LR\n A -->\n", mermaid.Options{})
	if _, ok := errors.AsType[*mermaid.Error](err); !ok || d.Diagram != nil {
		t.Errorf("got %+v and %v, want no diagram and the place of the mistake", d, err)
	}
}

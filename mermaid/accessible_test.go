package mermaid_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

// bodies holds a small diagram of each kind, by its keyword.
var bodies = map[string]string{
	"flowchart LR":    "  A --> B\n",
	"sequenceDiagram": "  A->>B: hi\n",
	"classDiagram":    "  A --> B\n",
	"stateDiagram-v2": "  A --> B\n",
	"erDiagram":       "  A ||--|| B : has\n",
}

func parse(t *testing.T, text string) diagram.Themed {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	return d
}

func TestEveryKindHasAnAccessibleTitleAndDescription(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for keyword, body := range bodies {
		for form, c := range map[string]struct {
			text string
			want diagram.Accessible
		}{
			"one line":  {"  accTitle: Two; parts\n  accDescr : A leads to B\n", diagram.Accessible{Title: "Two; parts", Description: "A leads to B"}},
			"in braces": {"  accDescr {\n    A leads\n    to B; always\n  };\n", diagram.Accessible{Description: "A leads\nto B; always"}},
		} {
			t.Run(keyword+" "+form, func(t *testing.T) {
				s, err := parse(t, keyword+"\n"+c.text+body).Arrange(t.Context(), outline.Medium(face), diagram.Options{})
				if err != nil {
					t.Fatal(err)
				}
				if s.Accessible != c.want {
					t.Errorf("got %+v, want %+v", s.Accessible, c.want)
				}
			})
		}
		t.Run(keyword+" left open", func(t *testing.T) {
			_, err := mermaid.Parse(keyword+"\n  accDescr {\n"+body, mermaid.Options{})
			if refused, ok := errors.AsType[*mermaid.Error](err); !ok || refused.Reason != mermaid.Syntax || refused.Line != 2 {
				t.Errorf("got error %v, want a syntax error in line 2", err)
			}
		})
	}
}

func TestClassMemberCanHaveTheNameOfAnAccessibleTitle(t *testing.T) {
	d, ok := parse(t, "classDiagram\n  class A {\n    accTitle: String\n  }\n").Diagram.(class.Diagram)
	if !ok || d.Accessible != (diagram.Accessible{}) || len(d.Classes) != 1 || len(d.Classes[0].Attributes) != 1 {
		t.Errorf("got %+v, want one class with one attribute", d)
	}
}

func TestSettingsOfTheLookHaveNoEffect(t *testing.T) {
	sections := map[string]string{
		"flowchart LR": "flowchart", "sequenceDiagram": "sequence", "classDiagram": "class", "stateDiagram-v2": "state", "erDiagram": "er",
	}
	for keyword, body := range bodies {
		plain := parse(t, keyword+"\n"+body)
		for form, settings := range map[string]string{
			"front matter": "---\nconfig:\n  theme: base\n  look: handDrawn\n  layout: elk\n  themeVariables:\n    pie1: '#ff0000'\n  " +
				sections[keyword] + ":\n    useMaxWidth: false\n---\n",
			"lists and texts": "---\nconfig:\n  secure: ['a]', b] # two\n  fontFamily:\n    - Arial\n    - serif\n  themeCSS: |\n    .node { fill: red }\n\n      a: b\n  look: neo\n---\n",
			"other kinds":     "%%{init: {'secure': ['a', ['b']], 'sequence': {'messageFontSize': 9}, 'er': {'fill': 'red'}}}%%\n",
			"quotes":          "---\nconfig:\n  fontFamily: '''Open Sans'', serif'\n  altFontFamily: [Arial, Bob's, a 'b]\n---\n",
			"quoted JSON":     "%%{init: {\"fontFamily\": \"\\\"Open Sans\\\", sans-serif\"}}%%\n",
			"several lines":   "---\nconfig:\n  secure: [\n    'theme', # the list]\n    plain, # a, 'b\n    'look'\n  ] # two\n  themeVariables: {\n    'fontSize': '9px', # small\n    'fontFamily': 'Arial'\n  }\n---\n",
			"dashes in text":  "---\nconfig:\n  themeCSS: |\n    a\n    ---\n    b\n---\n",
			"indented start":  "  ---\n  config:\n    look: neo\n---\n",
			"nested object":   "%%{init: {'dompurifyConfig': {'USE_PROFILES': {'svg': true}}}}%%\n",
			"wrap":            "%%{wrap}%%\n",
			"init":            "%%{init: {'theme': 'default', '" + sections[keyword] + "': {'useMaxWidth': true}}}%%\n",
		} {
			t.Run(keyword+" "+form, func(t *testing.T) {
				if got := parse(t, settings+keyword+"\n"+body); !reflect.DeepEqual(got, plain) {
					t.Errorf("got  %+v\nwant %+v", got, plain)
				}
			})
		}
	}
}

func TestSettingOfAnotherKindHasNoEffect(t *testing.T) {
	const body = "flowchart LR\n  A --> B\n"
	if got, plain := parse(t, "%%{init: {'sequence': {'mirrorActors': false}, 'gantt': {'barHeight': 9}}}%%\n"+body), parse(t, body); !reflect.DeepEqual(got, plain) {
		t.Errorf("got  %+v\nwant %+v", got, plain)
	}
}

func TestAccessibleTitleCanFollowASemicolon(t *testing.T) {
	for text, want := range map[string]string{
		"flowchart LR\n  A --> B; accTitle: One; two\n":      "One; two",
		"flowchart LR; accTitle: One\n  A --> B\n":           "One",
		"sequenceDiagram\n  A->>B: hi; accTitle: One; two\n": "One; two",
	} {
		scene, err := parse(t, text).Arrange(t.Context(), diagram.Medium{
			Measure: func(string, diagram.TextRole) diagram.Size { return diagram.Size{Width: 10, Height: 10} },
			Gap:     diagram.Size{Width: 20, Height: 20},
		}, diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if scene.Accessible.Title != want {
			t.Errorf("got the title %q, want %q in\n%s", scene.Accessible.Title, want, text)
		}
	}
}

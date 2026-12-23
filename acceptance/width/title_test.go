package width_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/flowchart"
	"github.com/jacoelho/lines/sequence"
	"github.com/jacoelho/lines/terminal"
)

func TestTitleWrapsToTheTerminalAndDoesNotNarrowTheRest(t *testing.T) {
	const title = "one two three four five six seven eight nine ten eleven"
	message := sequence.Message{From: "A", To: "B", Text: "a rather long message that is wrapped here"}
	for name, diagram := range map[string]func(title string) lines.Diagram{
		"flowchart": func(title string) lines.Diagram {
			return flowchart.Diagram{Title: title, Nodes: []flowchart.Node{{ID: "a"}}}
		},
		"sequence": func(title string) lines.Diagram {
			return sequence.Diagram{Title: title, Steps: []sequence.Step{message}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			out, plain := render(t, diagram(title), terminal.Options{Width: 40}), render(t, diagram(""), terminal.Options{Width: 40})
			text := strings.Join(out.Lines, "\n")
			if out.Size.Width > 40 {
				t.Errorf("the drawing has %d columns, want at most 40:\n%s", out.Size.Width, text)
			}
			for word := range strings.FieldsSeq(title) {
				if !strings.Contains(text, word) {
					t.Errorf("the title has lost the word %q:\n%s", word, text)
				}
			}
			for id, want := range plain.Nodes {
				if got := out.Nodes[id]; got.Width != want.Width {
					t.Errorf("%s has %d columns with a title and %d without", id, got.Width, want.Width)
				}
			}
		})
	}
}

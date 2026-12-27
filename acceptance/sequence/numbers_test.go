package sequence_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/lines/render/terminal"
)

func TestNothingShowsBetweenANumberAndItsText(t *testing.T) {
	for _, active := range []string{"", "  activate b\n"} {
		for _, characters := range []terminal.Characters{terminal.Unicode, terminal.ASCII} {
			for length := 1; length <= 12; length++ {
				text := strings.Repeat("x", length)
				d := parse(t, "sequenceDiagram\n  autonumber\n  participant a\n  participant b\n  participant c\n"+active+"  a->>c: "+text+"\n")
				out, err := terminal.Render(t.Context(), d, terminal.Options{Characters: characters})
				if err != nil {
					t.Fatal(err)
				}
				if drawn := strings.Join(out.Lines, "\n"); !strings.Contains(drawn, "1 "+text) {
					t.Errorf("active %q, characters %d: want %q in\n%s", active, characters, "1 "+text, drawn)
				}
			}
		}
	}
}

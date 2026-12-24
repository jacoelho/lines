package entity_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/terminal"
)

const orders = "erDiagram\n  ORDER {\n    int id PK\n    int customer FK\n    date placed\n    decimal total \"with tax\"\n  }"

func arrange(t *testing.T, text string) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTableHasAHeaderAndStripedRows(t *testing.T) {
	s := arrange(t, orders)
	b := s.Boxes[0]
	var striped []string
	for _, band := range b.Bands {
		for _, text := range s.Texts {
			inside := text.Rect.Y >= b.Rect.Y+band.Top && text.Rect.Y+text.Rect.Height <= b.Rect.Y+band.Top+band.Height
			if inside && band.Kind == diagram.HeaderBand && text.Lines[0] != "ORDER" {
				t.Errorf("%q stands in the header", text.Lines[0])
			}
			if inside && band.Kind == diagram.StripeBand && text.Role == diagram.MemberText {
				striped = append(striped, text.Lines[0])
			}
		}
	}
	if b.Bands[0].Kind != diagram.HeaderBand {
		t.Errorf("the first band is %v, want a header", b.Bands[0])
	}
	if want := []string{"customer", "total"}; !slices.Equal(striped, want) {
		t.Errorf("got the striped rows %q, want %q", striped, want)
	}
}

func TestOnlyNamesOfAttributesStandOut(t *testing.T) {
	names := []string{"id", "customer", "placed", "total"}
	for _, text := range arrange(t, orders).Texts {
		want := diagram.MutedText
		switch {
		case text.Lines[0] == "ORDER":
			want = diagram.LabelText
		case slices.Contains(names, text.Lines[0]):
			want = diagram.MemberText
		}
		if text.Role != want {
			t.Errorf("%q has the role %v, want %v", text.Lines[0], text.Role, want)
		}
	}
}

func TestTerminalDrawsALineUnderTheName(t *testing.T) {
	d, err := mermaid.Parse(orders, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawing, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	lines := drawing.Lines
	name := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "ORDER") })
	if under := strings.TrimSpace(lines[name+1]); !strings.HasPrefix(under, "├──") || !strings.HasSuffix(under, "──┤") {
		t.Errorf("got %q under the name, want a line", under)
	}
}

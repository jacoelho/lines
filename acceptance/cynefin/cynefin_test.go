package cynefin_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/cynefin"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) cynefin.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(cynefin.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Cynefin framework", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d cynefin.Diagram, width int) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d diagram.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// checkApart checks that all is inside the drawing, that boxes and texts are apart, and that a line crosses no box but
// those at its ends.
func checkApart(t *testing.T, s diagram.Scene) {
	t.Helper()
	inside := func(what string, r diagram.Rect) {
		if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
			t.Errorf("%s at %v is outside %v", what, r, s.Size)
		}
	}
	for i, b := range s.Boxes {
		inside(b.ID, b.Rect)
		for _, o := range s.Boxes[i+1:] {
			card := b.ID == o.ID && b.Shape == diagram.AreaLabel
			if !card && overlap(b.Rect, o.Rect) {
				t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
			}
		}
	}
	for i, x := range s.Texts {
		inside(x.Lines[0], x.Rect)
		for _, o := range s.Texts[i+1:] {
			if overlap(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for i, to := range l.Points {
			inside(l.ID, diagram.Rect{X: to.X, Y: to.Y})
			if i == 0 {
				continue
			}
			from := l.Points[i-1]
			if from.X != to.X && from.Y != to.Y {
				t.Errorf("%s has the slanted part %v to %v", l.ID, from, to)
			}
			part := diagram.Rect{X: min(from.X, to.X), Y: min(from.Y, to.Y), Width: max(from.X, to.X) - min(from.X, to.X), Height: max(from.Y, to.Y) - min(from.Y, to.Y)}
			for _, b := range s.Boxes {
				if b.ID != l.From && b.ID != l.To && overlap(part, b.Rect) {
					t.Errorf("%s crosses %s", l.ID, b.ID)
				}
			}
		}
	}
}

// checkWords checks that a terminal drawing has every word of the texts.
func checkWords(t *testing.T, lines []string, texts ...string) {
	t.Helper()
	shown := strings.Join(lines, "\n")
	for _, text := range texts {
		for word := range strings.FieldsSeq(text) {
			if !strings.Contains(shown, word) {
				t.Errorf("the terminal does not show %q of %q:\n%s", word, text, shown)
			}
		}
	}
}

func checkRefused(t *testing.T, text string, line, column int, reason mermaid.Reason) {
	t.Helper()
	_, err := mermaid.Parse(text, mermaid.Options{})
	refused, ok := errors.AsType[*mermaid.Error](err)
	if !ok || refused.Reason != reason || refused.Line != line || refused.Column != column {
		t.Errorf("got error %v, want %v at line %d, column %d", err, reason, line, column)
	}
}

func checkCancelled(t *testing.T, d diagram.Diagram) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

var names = []string{"complex", "complicated", "clear", "chaotic", "confusion"}

const strategy = `cynefin
  title Strategy Categorization

  complex
    "Market research"

  complicated
    "Competitive analysis"

  clear
    "Standard pricing"

  chaotic
    "Crisis management"

  complex --> complicated : "Pattern identified"
  complicated --> clear : "Best practice codified"
  clear --> chaotic : "Complacency"
  chaotic --> complex : "Stabilized"
`

func TestTextBecomesAFramework(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want cynefin.Diagram
	}{
		"items and transitions": {strategy, cynefin.Diagram{
			Title: "Strategy Categorization", Complex: []string{"Market research"}, Complicated: []string{"Competitive analysis"},
			Clear: []string{"Standard pricing"}, Chaotic: []string{"Crisis management"},
			Transitions: []cynefin.Transition{
				{From: cynefin.Complex, To: cynefin.Complicated, Label: "Pattern identified"},
				{From: cynefin.Complicated, To: cynefin.Clear, Label: "Best practice codified"},
				{From: cynefin.Clear, To: cynefin.Chaotic, Label: "Complacency"},
				{From: cynefin.Chaotic, To: cynefin.Complex, Label: "Stabilized"},
			},
		}},
		"empty domains":           {"cynefin-beta\ncomplex\ncomplicated\nclear\nchaotic\n", cynefin.Diagram{}},
		"nothing but the keyword": {"cynefin:\n", cynefin.Diagram{}},
		"items beside the name":   {"cynefin\nconfusion \"A\" 'B \\'c\\'' %% note\n\n\"5 %% up\"\n", cynefin.Diagram{Confusion: []string{"A", "B 'c'", "5 %% up"}}},
		"signs of a comment in quotes": {"cynefin\nclear \"A\" \"5 %% up\" %% note\nclear --> chaotic : '9 %% sure'\ntitle Don't panic %% note\n", cynefin.Diagram{
			Title: "Don't panic", Clear: []string{"A", "5 %% up"}, Transitions: []cynefin.Transition{{From: cynefin.Clear, To: cynefin.Chaotic, Label: "9 %% sure"}},
		}},
		"second block of a domain": {"cynefin\nclear\n\"A\"\nchaotic\n\"B\"\nclear\n\"C\"\n", cynefin.Diagram{Clear: []string{"C"}, Chaotic: []string{"B"}}},
		"transition to itself":     {"cynefin\ncomplex --> complex : \"again\"\ncomplex-->clear\n", cynefin.Diagram{Transitions: []cynefin.Transition{{From: cynefin.Complex, To: cynefin.Clear}}}},
		"names and settings": {"---\ntitle: A\nconfig:\n  cynefin:\n    width: 1000\n    seed: 4\n    showDomainDescriptions: false\n---\ncynefin\ntitle B\naccTitle: Short\naccDescr: Long\n", cynefin.Diagram{
			Title: "B", Accessible: diagram.Accessible{Title: "Short", Description: "Long"}, Descriptions: cynefin.DescriptionsHidden,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			got := read(t, c.text)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"item without a domain":         {"cynefin\n  \"A\"\n", 2, 3, mermaid.Syntax},
		"item after a transition":       {"cynefin\nclear\nclear --> chaotic\n\"A\"\n", 4, 1, mermaid.Syntax},
		"item without quotes":           {"cynefin\nclear\n  A\n", 3, 3, mermaid.Syntax},
		"quote without an end":          {"cynefin\nclear\n  \"A\n", 3, 3, mermaid.Syntax},
		"capital letter":                {"cynefin\nComplex\n", 2, 1, mermaid.Syntax},
		"transition without an end":     {"cynefin\nclear -->\n", 2, 10, mermaid.Syntax},
		"transition to an unknown name": {"cynefin\nclear --> simple\n", 2, 11, mermaid.Syntax},
		"other arrow":                   {"cynefin\nclear ==> chaotic\n", 2, 7, mermaid.Syntax},
		"label without quotes":          {"cynefin\nclear --> chaotic : fall\n", 2, 21, mermaid.Syntax},
		"text after a transition":       {"cynefin\nclear --> chaotic \"fall\"\n", 2, 19, mermaid.Syntax},
		"unknown setting":               {"---\nconfig:\n  cynefin:\n    domains: 4\n---\ncynefin\n", 4, 5, mermaid.Unsupported},
		"unknown value of a setting":    {"---\nconfig:\n  cynefin:\n    showDomainDescriptions: some\n---\ncynefin\n", 4, 5, mermaid.Unsupported},
	} {
		t.Run(name, func(t *testing.T) { checkRefused(t, c.text, c.line, c.column, c.reason) })
	}
}

func TestInvalidFrameworkIsRefused(t *testing.T) {
	for name, d := range map[string]cynefin.Diagram{
		"transition to itself": {Transitions: []cynefin.Transition{{}}},
		"unknown domain":       {Transitions: []cynefin.Transition{{From: cynefin.Clear, To: 5}}},
		"negative domain":      {Transitions: []cynefin.Transition{{From: -1}}},
		"unknown descriptions": {Descriptions: 7},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
}

func TestFrameworkIsBounded(t *testing.T) {
	d := cynefin.Diagram{Clear: make([]string, 2500), Confusion: make([]string, 2501)}
	_, err := svg.Render(t.Context(), d, svg.Options{})
	if got, ok := errors.AsType[*diagram.LimitError](err); !ok || *got != (diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}) {
		t.Errorf("got error %v, want a limit of 5000 elements", err)
	}
	_, err = svg.Render(t.Context(), read(t, strategy), svg.Options{Layout: diagram.Options{MaxEdges: 3}})
	if got, ok := errors.AsType[*diagram.LimitError](err); !ok || *got != (diagram.LimitError{Quantity: diagram.Edges, Got: 4, Max: 3}) {
		t.Errorf("got error %v, want a limit of 3 edges", err)
	}
}

func TestDomainsKeepTheirPlaces(t *testing.T) {
	for name, text := range map[string]string{"with items": strategy, "empty": "cynefin\n", "other order": "cynefin\nchaotic\n\"A\"\ncomplex\n\"B\"\n"} {
		t.Run(name, func(t *testing.T) {
			n := image(t, read(t, text), 0).Nodes()
			if len(n) != len(names) {
				t.Fatalf("got the domains %v, want %q", n, names)
			}
			middle := n["confusion"]
			for _, side := range [][2]string{{"complex", "complicated"}, {"chaotic", "clear"}} {
				left, right := n[side[0]], n[side[1]]
				if left.X+left.Width >= right.X || left.Y != right.Y || left.Width != right.Width || left.Height != right.Height {
					t.Errorf("%s at %v and %s at %v are no equal neighbours", side[0], left, side[1], right)
				}
			}
			if n["complex"].Y+n["complex"].Height >= middle.Y || middle.Y+middle.Height >= n["clear"].Y {
				t.Errorf("confusion at %v is not between %v and %v", middle, n["complex"], n["clear"])
			}
		})
	}
}

func TestDescriptionsCanBeHidden(t *testing.T) {
	d := read(t, "cynefin\ncomplex\n\"Item\"\n")
	fixed := []string{
		"Probe", "Analyse", "Categorise", "Act", "Disorder", "Emergent Practices", "Good Practices", "Best Practices", "Novel Practices",
	}
	shown := strings.Join(rows(t, d, 0), "\n")
	d.Descriptions = cynefin.DescriptionsHidden
	hidden := strings.Join(rows(t, d, 0), "\n")
	for _, text := range fixed {
		if !strings.Contains(shown, text) || strings.Contains(hidden, text) {
			t.Errorf("%q is in the drawing with descriptions: %t, without them: %t", text, strings.Contains(shown, text), strings.Contains(hidden, text))
		}
	}
	if !strings.Contains(hidden, "Item") || !strings.Contains(hidden, "Confusion") {
		t.Errorf("got\n%s\nwant the names and items", hidden)
	}
}

func every(times int) cynefin.Diagram {
	d := cynefin.Diagram{Title: "Every way", Clear: []string{"one", ""}, Confusion: []string{"a longer item that needs a second line"}}
	for i := range times {
		for from := range cynefin.Domain(5) {
			for to := range cynefin.Domain(5) {
				if from != to {
					d.Transitions = append(d.Transitions, cynefin.Transition{From: from, To: to, Label: strings.Repeat(fmt.Sprintf("L%d%d%d ", i, from, to), i*3)})
				}
			}
		}
	}
	return d
}

func TestTransitionsStartAndEndAtTheirDomains(t *testing.T) {
	d := every(2)
	s := image(t, d, 0)
	nodes := s.Nodes()
	touches := func(p diagram.Point, r diagram.Rect) bool {
		return p.X >= r.X && p.X <= r.X+r.Width && p.Y >= r.Y && p.Y <= r.Y+r.Height
	}
	drawn := map[string]diagram.Line{}
	for _, l := range s.Lines {
		drawn[l.ID] = l
	}
	for i, move := range d.Transitions {
		id := names[move.From] + "->" + names[move.To]
		if i >= 20 {
			id += "#2"
		}
		l := drawn[id]
		if len(l.Points) == 0 || !touches(l.Points[0], nodes[names[move.From]]) || !touches(l.Points[len(l.Points)-1], nodes[names[move.To]]) || l.Head != diagram.ArrowMarker {
			t.Errorf("got the line %+v for %s, want an arrow between its domains", l, id)
		}
	}
}

func TestTransitionsKeepTheirOwnLanes(t *testing.T) {
	type piece struct {
		id       string
		from, to diagram.Point
	}
	var pieces []piece
	for _, l := range image(t, every(3), 0).Lines {
		for i := range l.Points[1:] {
			pieces = append(pieces, piece{l.ID, l.Points[i], l.Points[i+1]})
		}
	}
	shared := func(a1, a2, b1, b2 int) bool { return min(max(a1, a2), max(b1, b2)) > max(min(a1, a2), min(b1, b2)) }
	for i, a := range pieces {
		for _, b := range pieces[i+1:] {
			upright := a.from.X == a.to.X && b.from.X == b.to.X && a.from.X == b.from.X && shared(a.from.Y, a.to.Y, b.from.Y, b.to.Y)
			level := a.from.Y == a.to.Y && b.from.Y == b.to.Y && a.from.Y == b.from.Y && shared(a.from.X, a.to.X, b.from.X, b.to.X)
			if upright || level {
				t.Errorf("%s and %s run on each other from %v to %v", a.id, b.id, a.from, a.to)
			}
		}
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	long := strings.Repeat("many words ", 40)
	for name, d := range map[string]cynefin.Diagram{
		"every way": every(4),
		"strategy":  read(t, strategy),
		"empty":     {},
		"long":      {Complex: []string{long, strings.Repeat("x", 200)}, Confusion: []string{long, long}, Transitions: []cynefin.Transition{{From: cynefin.Clear, To: cynefin.Complex, Label: long}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 500, 1000} {
				s := image(t, d, width)
				checkApart(t, s)
				for _, x := range s.Texts {
					for _, l := range s.Lines {
						for i := range l.Points[1:] {
							a, b := l.Points[i], l.Points[i+1]
							part := diagram.Rect{X: min(a.X, b.X), Y: min(a.Y, b.Y), Width: max(a.X, b.X) - min(a.X, b.X), Height: max(a.Y, b.Y) - min(a.Y, b.Y)}
							if l.ID != "cliff" && overlap(part, x.Rect) {
								t.Errorf("%s crosses the text %q", l.ID, x.Lines)
							}
						}
					}
				}
				if again := image(t, d, width); !reflect.DeepEqual(again, s) {
					t.Errorf("at width %d a second drawing differs", width)
				}
			}
			var texts []string
			for _, items := range [][]string{d.Complex, d.Complicated, d.Clear, d.Chaotic, d.Confusion} {
				texts = append(texts, items...)
			}
			for _, move := range d.Transitions {
				texts = append(texts, move.Label)
			}
			for _, width := range []int{0, 40, 120} {
				checkWords(t, rows(t, d, width), texts...)
			}
		})
	}
}

func TestTerminalFitsItsWidth(t *testing.T) {
	for _, width := range []int{80, 100} {
		for _, line := range rows(t, read(t, strategy), width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestPlainTerminalReadsTheDescriptions(t *testing.T) {
	drawn, err := terminal.Render(t.Context(), cynefin.Diagram{}, terminal.Options{Characters: terminal.ASCII})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(drawn.Lines, "\n"); !strings.Contains(got, "Probe -> Sense -> Respond") || strings.Contains(got, "?") {
		t.Errorf("got\n%s\nwant the descriptions in plain characters", got)
	}
}

func TestCancelledDrawingStops(t *testing.T) { checkCancelled(t, every(1)) }

func TestRegionsMeetBehindConfusion(t *testing.T) {
	for _, text := range []string{"cynefin\ncomplex \"New market\"\n", strategy} {
		s := image(t, read(t, text), 0)
		middle := s.Nodes()["confusion"]
		join := diagram.Point{X: middle.X + middle.Width/2, Y: middle.Y + middle.Height/2}
		colors := map[int]bool{}
		for _, a := range s.Areas {
			if a.Finish != diagram.Wash {
				continue
			}
			touches := a.Start == join
			for _, e := range a.Edges {
				touches = touches || e.To == join
			}
			if !touches {
				t.Errorf("region %v does not reach %v", a, join)
			}
			colors[a.Style.Series] = true
		}
		if len(colors) != 4 {
			t.Errorf("got region colours %v, want four adjoining regions", colors)
		}
	}
}

func TestItemsOfConfusionLineUp(t *testing.T) {
	s := image(t, read(t, "cynefin\nconfusion\n\"Short\"\n\"A much longer item that has to continue on a second line\"\n"), 0)
	var bullets, rest []int
	for _, text := range s.Texts {
		if text.Owner != "confusion" || text.Role != diagram.LabelText {
			continue
		}
		if strings.HasPrefix(text.Lines[0], "• ") {
			bullets = append(bullets, text.Rect.X)
		} else {
			rest = append(rest, text.Rect.X)
		}
	}
	if len(bullets) != 2 || bullets[0] != bullets[1] {
		t.Errorf("bullets start at %v, want one position", bullets)
	}
	if len(rest) == 0 {
		t.Fatal("no item continues on a second line")
	}
	for _, x := range rest {
		if x <= bullets[0] || x != rest[0] {
			t.Errorf("continuation lines start at %v, want one position after the bullet at %d", rest, bullets[0])
		}
	}
}

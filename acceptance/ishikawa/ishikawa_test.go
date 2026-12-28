package ishikawa_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/ishikawa"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) ishikawa.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(ishikawa.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a fishbone diagram", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d ishikawa.Diagram, width int) diagram.Scene {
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
			if overlap(b.Rect, o.Rect) {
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
			if from.X != to.X && from.Y != to.Y && !strings.HasSuffix(l.ID, "->spine") {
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

const photo = `ishikawa
    Blurry Photo
    Process
        Out of focus
        Shutter speed too slow
        Protective film not removed
        Beautification filter applied
    User
        Shaky hands
    Equipment
        LENS
            Inappropriate lens
            Damaged lens
            Dirty lens
        SENSOR
            Damaged sensor
            Dirty sensor
    Environment
        Subject moved too quickly
        Too dark
`

func because(text string, causes ...ishikawa.Cause) ishikawa.Cause {
	return ishikawa.Cause{Text: text, Causes: causes}
}

func texts(causes []ishikawa.Cause) []string {
	var all []string
	for _, c := range causes {
		all = append(append(all, c.Text), texts(c.Causes)...)
	}
	return all
}

func TestTextBecomesAFishbone(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want ishikawa.Diagram
	}{
		"nested causes": {photo, ishikawa.Diagram{Effect: "Blurry Photo", Causes: []ishikawa.Cause{
			because("Process", because("Out of focus"), because("Shutter speed too slow"), because("Protective film not removed"), because("Beautification filter applied")),
			because("User", because("Shaky hands")),
			because("Equipment",
				because("LENS", because("Inappropriate lens"), because("Damaged lens"), because("Dirty lens")),
				because("SENSOR", because("Damaged sensor"), because("Dirty sensor"))),
			because("Environment", because("Subject moved too quickly"), because("Too dark")),
		}}},
		"unclear indents":           {"ishikawa-beta\nEffect\n      A\n  B\n    C\n", ishikawa.Diagram{Effect: "Effect", Causes: []ishikawa.Cause{because("A"), because("B", because("C"))}}},
		"effect beside the keyword": {"ishikawa Late\n  A\n", ishikawa.Diagram{Effect: "Late", Causes: []ishikawa.Cause{because("A")}}},
		"effect alone":              {"ishikawa\n  Late\n", ishikawa.Diagram{Effect: "Late"}},
		"signs are text":            {"ishikawa\nLate\n\n\n%% note\n  A[b]: \"c\" %% d\n  title E<br/>F\n", ishikawa.Diagram{Effect: "Late", Causes: []ishikawa.Cause{because("A[b]: \"c\" %% d"), because("title E\nF")}}},
		"title and settings":        {"---\ntitle: Why\nconfig:\n  ishikawa:\n    diagramPadding: 5\n    useMaxWidth: false\n---\nishikawa\nLate\n", ishikawa.Diagram{Title: "Why", Effect: "Late"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	checkRefused(t, "ishikawa\n\n", 1, 1, mermaid.Syntax)
	checkRefused(t, "---\nconfig:\n  ishikawa:\n    side: left\n---\nishikawa\nA\n", 4, 5, mermaid.Unsupported)
}

func TestInvalidFishboneIsRefused(t *testing.T) {
	for id, d := range map[string]ishikawa.Diagram{
		"effect": {Causes: []ishikawa.Cause{because("a")}},
		"1.0":    {Effect: "e", Causes: []ishikawa.Cause{because("a"), because("b", because(""))}},
	} {
		_, err := svg.Render(t.Context(), d, svg.Options{})
		if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != id {
			t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, id)
		}
	}
}

func chain(levels int) []ishikawa.Cause {
	var causes []ishikawa.Cause
	for range levels {
		causes = []ishikawa.Cause{because("x", causes...)}
	}
	return causes
}

func TestFishboneIsBounded(t *testing.T) {
	for name, c := range map[string]struct {
		causes []ishikawa.Cause
		want   diagram.LimitError
	}{
		"causes": {slices.Repeat([]ishikawa.Cause{because("x")}, 5001), diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
		"levels": {chain(201), diagram.LimitError{Quantity: diagram.Levels, Got: 201, Max: 200}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), ishikawa.Diagram{Effect: "e", Causes: c.causes}, svg.Options{})
			if got, ok := errors.AsType[*diagram.LimitError](err); !ok || *got != c.want {
				t.Errorf("got error %v, want %v", err, &c.want)
			}
		})
	}
	checkApart(t, image(t, ishikawa.Diagram{Effect: "e", Causes: chain(200)}, 0))
}

func TestCausesStandOnBothSidesOfTheSpine(t *testing.T) {
	s := image(t, read(t, photo), 0)
	nodes := s.Nodes()
	effect := nodes["effect"]
	spine := effect.Y + effect.Height/2
	for id, above := range map[string]bool{"0": true, "0.3": true, "2.0.2": true, "1": false, "1.0": false, "3.1": false} {
		if r := nodes[id]; above && r.Y+r.Height > spine || !above && r.Y < spine {
			t.Errorf("%s at %v is on the wrong side of the spine at %d", id, r, spine)
		}
	}
	if nodes["0"].X >= nodes["2"].X || nodes["2"].X >= effect.X {
		t.Errorf("got the bones at %d and %d and the effect at %d, want them from left to right", nodes["0"].X, nodes["2"].X, effect.X)
	}
	order := []string{"2", "2.0", "2.0.0", "2.0.1", "2.0.2", "2.1", "2.1.0", "2.1.1"}
	for i, id := range order[1:] {
		if before := nodes[order[i]]; before.Y+before.Height > nodes[id].Y {
			t.Errorf("%s at %v is not below %s at %v", id, nodes[id], order[i], before)
		}
	}
}

func TestEveryCauseIsJoinedToWhatItLeadsTo(t *testing.T) {
	s := image(t, read(t, photo), 0)
	lines := map[string]diagram.Line{}
	for _, l := range s.Lines {
		lines[l.ID] = l
	}
	on := func(p diagram.Point, l diagram.Line) bool {
		a, b := l.Points[0], l.Points[1]
		if a.Y != b.Y && a.X != b.X {
			dx := float64(p.Y-a.Y) * float64(b.X-a.X) / float64(b.Y-a.Y)
			if diff := float64(p.X-a.X) - dx; diff < -0.5 || diff > 0.5 {
				return false
			}
		}
		return p.X >= min(a.X, b.X) && p.X <= max(a.X, b.X) && p.Y >= min(a.Y, b.Y) && p.Y <= max(a.Y, b.Y)
	}
	for _, id := range []string{"0->spine", "1->spine"} {
		if pts := lines[id].Points; len(pts) != 2 || pts[0].X >= pts[1].X {
			t.Fatalf("bone %s must lean towards the effect, got %v", id, pts)
		}
	}
	for from, to := range map[string]string{
		"0->spine": "spine", "1->spine": "spine", "0.0->0": "0->spine", "3.1->3": "3->spine", "2.0->2": "2->spine", "2.0.2->2.0": "2.0->2", "2.1.0->2.1": "2.1->2",
	} {
		points := lines[from].Points
		if len(points) == 0 || !on(points[len(points)-1], lines[to]) {
			t.Errorf("%s with the points %v does not end on %s with the points %v", from, points, to, lines[to].Points)
		}
	}
	if spine := lines["spine"]; spine.To != "effect" || spine.Head != diagram.ArrowMarker {
		t.Errorf("got the spine %+v, want an arrow to the effect", spine)
	}
}

func dense() ishikawa.Diagram {
	d := ishikawa.Diagram{Title: "Dense", Effect: "An effect with a text of more than one line\nand a break"}
	for i := range 11 {
		first := because(strings.Repeat("kind ", i+1))
		for k := range i {
			first.Causes = append(first.Causes, because(strings.Repeat("some words ", k+1), because("inner", because("innermost\nof all")), because("next")), because("leaf"))
		}
		d.Causes = append(d.Causes, first)
	}
	return d
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]ishikawa.Diagram{
		"dense":        dense(),
		"photo":        read(t, photo),
		"effect alone": {Effect: "Late"},
		"tall effect":  {Effect: strings.Repeat("words ", 60), Causes: []ishikawa.Cause{because("a"), because(strings.Repeat("x", 200))}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 400, 1000} {
				s := image(t, d, width)
				checkApart(t, s)
				if again := image(t, d, width); !reflect.DeepEqual(again, s) {
					t.Errorf("at width %d a second drawing differs", width)
				}
			}
			for _, width := range []int{0, 40, 120} {
				checkWords(t, rows(t, d, width), append(texts(d.Causes), d.Effect)...)
			}
		})
	}
}

func TestTerminalFitsItsWidth(t *testing.T) {
	for _, width := range []int{80, 100, 120} {
		for _, line := range rows(t, read(t, photo), width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestTerminalDrawsAFishbone(t *testing.T) {
	got := rows(t, read(t, "ishikawa\nBlurry Photo\nProcess\n  Out of focus\n  Lens\n    Dirty\nUser\n  Shaky hands\n"), 0)
	want := []string{
		"           ┌─────────┐",
		"           │ Process │",
		"           └────┬────┘",
		" Out of focus ──┤",
		"      Lens ──┬──┤",
		"     Dirty ──┘  │         ╭──────────────╮",
		"━━━━━━━━━━━━━━━━┼━━━━━━━━▶│ Blurry Photo │",
		"  Shaky hands ──┤         ╰──────────────╯",
		"            ┌───┴──┐",
		"            │ User │",
		"            └──────┘",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCancelledDrawingStops(t *testing.T) { checkCancelled(t, dense()) }

func TestCausesWithoutCausesOfTheirOwnAreDrawnInATerminal(t *testing.T) {
	for _, text := range []string{
		"ishikawa\n  Late\n  People\n",
		"ishikawa\n  Late\n  People\n  Vehicles\n",
		"ishikawa\n  Late\n  People\n  Vehicles\n    Breakdowns\n",
		"ishikawa\n  Late\n  People\n    Sick\n  Vehicles\n",
	} {
		drawn := strings.Join(rows(t, read(t, text), 0), "\n")
		for _, name := range strings.Fields(text)[1:] {
			if !strings.Contains(drawn, name) {
				t.Errorf("%q: %s is missing in\n%s", text, name, drawn)
			}
		}
	}
}

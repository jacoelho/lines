package outline_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

func TestImagesAreCompactAndHaveFewCrossings(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hub", "hub-free", "reverse", "cycle", "nested", "services", "mesh", "groups"} {
		t.Run(name, func(t *testing.T) {
			d, err := mermaid.Parse(drawing.Sample(t, name), mermaid.Options{})
			if err != nil {
				t.Fatal(err)
			}
			s, err := d.Arrange(t.Context(), outline.Medium(face), lines.Options{})
			if err != nil {
				t.Fatal(err)
			}
			drawing.CheckCompact(t, name, drawing.FromScene(s))
		})
	}
}

func arrange(t *testing.T, text string) lines.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), lines.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEdgesDoNotRunOverEachOther(t *testing.T) {
	for name, text := range map[string]string{
		"hub":      "flowchart TD\n  h --> a & b & c & d & e & f\n  a --> x\n  b --> x\n  h --> x",
		"parallel": "flowchart LR\n  q -->|job| w\n  q -->|cancel| w\n  w -->|result| q\n  q -->|retry| q",
		"cycle":    "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Active : start\n  Active --> Idle : stop",
	} {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, text)
			for i, a := range s.Lines {
				for _, b := range s.Lines[i+1:] {
					if n := shared(a.Points, b.Points); n > 0 {
						t.Errorf("%s to %s and %s to %s share %d units", a.From, a.To, b.From, b.To, n)
					}
				}
			}
		})
	}
}

func TestWarningNamesEdgesThatRunOverEachOther(t *testing.T) {
	var text strings.Builder
	text.WriteString("flowchart TD\n")
	for i := range 120 {
		fmt.Fprintf(&text, "  n%d --> n%d\n", i%20, (i*i+7*i+1)%20)
	}
	s := arrange(t, text.String())
	type pair [2]string
	var want, got []pair
	for i, a := range s.Lines {
		for _, b := range s.Lines[i+1:] {
			if shared(a.Points, b.Points) > 0 {
				want = append(want, pair{a.ID, b.ID})
			}
		}
	}
	for _, w := range s.Warnings {
		if w.Defect == lines.EdgesOverlap {
			got = append(got, pair{w.IDs[0], w.IDs[1]})
		}
	}
	if len(want) == 0 {
		t.Fatal("no edges run over each other, so the graph shows nothing")
	}
	if !slices.Equal(got, want) {
		t.Errorf("the warnings name %v, want %v", got, want)
	}
}

func TestLabelInAContainerHasNoPatchOfAnotherColour(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := arrange(t, "flowchart LR\n  subgraph g\n    a -->|calls| b\n  end\n  style g fill:#ffeecc")
	picture, err := outline.Draw(s, face)
	if err != nil {
		t.Fatal(err)
	}
	covers := 0
	for _, e := range picture.Elements {
		if e.ID != s.Lines[0].ID {
			continue
		}
		for _, m := range e.Marks {
			if m.Fill.None() || !m.Stroke.None() {
				continue
			}
			if m.Fill.Color() == lines.RGB(0xff, 0xff, 0xff) {
				t.Errorf("the edge has a white patch, want the colour of its container")
			}
			if m.Fill.Color() == lines.RGB(0xff, 0xee, 0xcc) {
				covers++
			}
		}
	}
	if covers != 1 {
		t.Errorf("got %d patches in the colour of the container, want 1", covers)
	}
}

// shared returns the length of the longest stretch that two lines have in common.
func shared(a, b []lines.Point) int {
	longest := 0
	for i := range a[1:] {
		for k := range b[1:] {
			p, q, r, s := a[i], a[i+1], b[k], b[k+1]
			if p.X == q.X && r.X == s.X && p.X == r.X {
				longest = max(longest, min(max(p.Y, q.Y), max(r.Y, s.Y))-max(min(p.Y, q.Y), min(r.Y, s.Y)))
			}
			if p.Y == q.Y && r.Y == s.Y && p.Y == r.Y {
				longest = max(longest, min(max(p.X, q.X), max(r.X, s.X))-max(min(p.X, q.X), min(r.X, s.X)))
			}
		}
	}
	return longest
}

func TestLineShowsOnBothSidesOfItsLabel(t *testing.T) {
	const visible, sign, step = 18, 16, 6
	for name, text := range map[string]string{
		"class":     "classDiagram\n  direction LR\n  Animal <|-- Dog : inheritance",
		"flowchart": "flowchart LR\n  a -->|calls| b",
		"plain":     "flowchart LR\n  a ---|joins| b",
	} {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, text)
			l := s.Lines[0]
			left, right := min(l.Points[0].X, l.Points[1].X), max(l.Points[0].X, l.Points[1].X)
			for _, label := range s.Texts {
				if label.Owner != l.ID {
					continue
				}
				before, after := label.Rect.X-left, right-label.Rect.X-label.Rect.Width
				if before < visible-step/2 || after < visible-step/2 || before+after < 2*visible {
					t.Errorf("the line shows %d and %d units beside its label, want %d", before, after, visible)
				}
				if l.Tail == lines.TriangleMarker && max(before, after) < visible+sign-step {
					t.Errorf("the line shows %d and %d units, which leaves no room for its marker", before, after)
				}
			}
		})
	}
}

func TestLabelsOfParallelEdgesStandOnTheirLines(t *testing.T) {
	s := arrange(t, "flowchart LR\n  q[Queue] -->|job| w[Worker]\n  q -->|cancel| w\n  w -->|result| q")
	for _, l := range s.Lines {
		for _, label := range s.Texts {
			if label.Owner != l.ID {
				continue
			}
			if y := l.Points[0].Y; len(l.Points) != 2 || y < label.Rect.Y || y > label.Rect.Y+label.Rect.Height {
				t.Errorf("%v does not stand on its line %v", label, l.Points)
			}
		}
	}
}

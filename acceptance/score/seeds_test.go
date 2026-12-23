package score_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/flowchart"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/score"
)

func imageMedium() lines.Medium {
	return lines.Medium{
		Measure: func(text string, _ lines.TextRole) lines.Size {
			return lines.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     lines.Size{Width: 20, Height: 20},
		Padding: lines.Size{Width: 16, Height: 12},
	}
}

func arrange(t *testing.T, d lines.Diagram, m lines.Medium, o lines.Options) lines.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, o)
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

func TestBestSeedIsChosenAndItsDefectsAreReported(t *testing.T) {
	for name, d := range map[string]flowchart.Diagram{"pipeline": pipeline(), "eight nodes all joined": allJoined()} {
		t.Run(name, func(t *testing.T) {
			m := imageMedium()
			var single []lines.Scene
			var drawings []graph.Drawing
			for seed := uint64(1); seed <= 3; seed++ {
				s := arrange(t, d, m, lines.Options{Seeds: []uint64{seed}})
				checkWarnings(t, fmt.Sprintf("seed %d", seed), s)
				single = append(single, s)
				drawings = append(drawings, drawingOf(s))
			}
			best, _ := score.Best(drawings, m.Gap.Width, m.Gap.Height)
			if best < 0 || best >= len(single) {
				t.Fatalf("Best returns %d for 3 drawings", best)
			}
			for run, o := range map[string]lines.Options{
				"seeds 1, 2, 3": {Seeds: []uint64{1, 2, 3}},
				"seeds 3, 2, 1": {Seeds: []uint64{3, 2, 1}},
				"default seeds": {},
			} {
				s := arrange(t, d, m, o)
				if !reflect.DeepEqual(s, single[best]) {
					t.Errorf("%s give\n%+v\nwant the scene of seed %d, which Best picks\n%+v", run, s, best+1, single[best])
				}
			}
		})
	}
}

func pipeline() flowchart.Diagram {
	d := flowchart.Diagram{Direction: lines.Right}
	for i := 1; i <= 5; i++ {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("step%d", i)})
		if i > 1 {
			d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprintf("step%d", i-1), To: fmt.Sprintf("step%d", i), Label: "next"})
		}
	}
	for i := 1; i <= 8; i++ {
		worker := fmt.Sprintf("worker%d", i)
		d.Nodes = append(d.Nodes, flowchart.Node{ID: worker})
		d.Edges = append(d.Edges, flowchart.Edge{From: "step3", To: worker})
	}
	return d
}

func allJoined() flowchart.Diagram {
	d := flowchart.Diagram{Direction: lines.Down}
	for i := range 8 {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
		for j := range i {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[j].ID, To: d.Nodes[i].ID, Label: fmt.Sprintf("%d to %d", j, i)})
		}
	}
	return d
}

func drawingOf(s lines.Scene) graph.Drawing {
	g := graph.Drawing{Width: s.Size.Width, Height: s.Size.Height}
	for _, b := range s.Boxes {
		g.Boxes = append(g.Boxes, graph.Box{ID: b.ID, Parent: b.Parent, Rect: graph.Rect(b.Rect)})
	}
	for _, l := range s.Lines {
		e := graph.Edge{ID: l.ID, From: l.From, To: l.To}
		for _, p := range l.Points {
			e.Points = append(e.Points, graph.Point(p))
		}
		g.Edges = append(g.Edges, e)
	}
	for _, text := range edgeTexts(s) {
		g.Labels = append(g.Labels, graph.Label{Owner: text.Owner, Rect: graph.Rect(text.Rect)})
	}
	return g
}

func edgeTexts(s lines.Scene) []lines.Text {
	var found []lines.Text
	for _, text := range s.Texts {
		if slices.ContainsFunc(s.Lines, func(l lines.Line) bool { return l.ID == text.Owner }) {
			found = append(found, text)
		}
	}
	return found
}

type pair struct {
	defect        lines.Defect
	first, second string
}

func newPair(defect lines.Defect, a, b string) pair {
	return pair{defect: defect, first: min(a, b), second: max(a, b)}
}

func checkWarnings(t *testing.T, run string, s lines.Scene) {
	t.Helper()
	certain, touching := defectsIn(s)
	warned := map[pair]bool{}
	for _, w := range s.Warnings {
		if w.Defect != lines.BoxesOverlap && w.Defect != lines.TextHidden {
			continue
		}
		for i, id := range w.IDs {
			found := false
			for j, other := range w.IDs {
				p := newPair(w.Defect, id, other)
				if i != j && (certain[p] || touching[p]) {
					warned[p], found = true, true
				}
			}
			if !found {
				t.Errorf("%s: warning %+v names %s, want only elements that the positions show at fault", run, w, id)
			}
		}
		if len(w.IDs) == 0 {
			t.Errorf("%s: warning %+v names no element", run, w)
		}
	}
	for p := range certain {
		if !warned[p] {
			t.Errorf("%s: no warning names defect %d of %s and %s, warnings are %+v", run, p.defect, p.first, p.second, s.Warnings)
		}
	}
}

// defectsIn separates defects that everyone would call one from cases that the library may judge either way:
// contact without a common area, a label on an end of its own edge, and a label on another label.
func defectsIn(s lines.Scene) (certain, open map[pair]bool) {
	certain, open = map[pair]bool{}, map[pair]bool{}
	add := func(p pair, a, b lines.Rect, foreign bool) {
		if foreign && meet(a, b, 0) {
			certain[p] = true
		} else if meet(a, b, 1) {
			open[p] = true
		}
	}
	for i, a := range s.Boxes {
		for _, b := range s.Boxes[:i] {
			add(newPair(lines.BoxesOverlap, a.ID, b.ID), a.Rect, b.Rect, true)
		}
	}
	texts := edgeTexts(s)
	for i, text := range texts {
		for _, other := range texts[:i] {
			add(newPair(lines.TextHidden, text.Owner, other.Owner), text.Rect, other.Rect, false)
		}
		var own lines.Line
		for _, l := range s.Lines {
			if l.ID == text.Owner {
				own = l
				continue
			}
			for k := 1; k < len(l.Points); k++ {
				p, q := l.Points[k-1], l.Points[k]
				part := lines.Rect{X: min(p.X, q.X), Y: min(p.Y, q.Y), Width: max(p.X, q.X) - min(p.X, q.X), Height: max(p.Y, q.Y) - min(p.Y, q.Y)}
				add(newPair(lines.TextHidden, text.Owner, l.ID), text.Rect, part, true)
			}
		}
		for _, b := range s.Boxes {
			add(newPair(lines.TextHidden, text.Owner, b.ID), text.Rect, b.Rect, b.ID != own.From && b.ID != own.To)
		}
	}
	return certain, open
}

func meet(a, b lines.Rect, margin int) bool {
	return a.X < b.X+b.Width+margin && b.X < a.X+a.Width+margin && a.Y < b.Y+b.Height+margin && b.Y < a.Y+a.Height+margin
}

package score_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/score"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
}

func arrange(t *testing.T, d diagram.Diagram, m diagram.Medium, o diagram.Options) diagram.Scene {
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
			var single []diagram.Scene
			var drawings []graph.Drawing
			for seed := uint64(1); seed <= 3; seed++ {
				s := arrange(t, d, m, diagram.Options{Seeds: []uint64{seed}})
				checkDefects(t, fmt.Sprintf("seed %d", seed), s)
				single = append(single, s)
				drawings = append(drawings, drawingOf(s))
			}
			best, _ := score.Best(drawings, m.Gap.Width, m.Gap.Height)
			if best < 0 || best >= len(single) {
				t.Fatalf("Best returns %d for 3 drawings", best)
			}
			for run, o := range map[string]diagram.Options{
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
	d := flowchart.Diagram{Direction: diagram.Right}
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
	d := flowchart.Diagram{Direction: diagram.Down}
	for i := range 8 {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
		for j := range i {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[j].ID, To: d.Nodes[i].ID, Label: fmt.Sprintf("%d to %d", j, i)})
		}
	}
	return d
}

func drawingOf(s diagram.Scene) graph.Drawing {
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

func edgeTexts(s diagram.Scene) []diagram.Text {
	var found []diagram.Text
	for _, text := range s.Texts {
		if slices.ContainsFunc(s.Lines, func(l diagram.Line) bool { return l.ID == text.Owner }) {
			found = append(found, text)
		}
	}
	return found
}

type pair struct {
	kind          diagram.DefectKind
	first, second string
}

func newPair(kind diagram.DefectKind, a, b string) pair {
	return pair{kind: kind, first: min(a, b), second: max(a, b)}
}

func checkDefects(t *testing.T, run string, s diagram.Scene) {
	t.Helper()
	certain, touching := defectsIn(s)
	reported := map[pair]bool{}
	for _, d := range s.Defects {
		if d.Kind == diagram.EdgeThroughBox || d.Kind == diagram.EdgesOverlap {
			continue
		}
		for i, id := range d.IDs {
			found := false
			for j, other := range d.IDs {
				p := newPair(d.Kind, id, other)
				if i != j && (certain[p] || touching[p]) {
					reported[p], found = true, true
				}
			}
			if !found {
				t.Errorf("%s: defect %+v names %s, want only elements that the positions show at fault", run, d, id)
			}
		}
		if len(d.IDs) == 0 {
			t.Errorf("%s: defect %+v names no element", run, d)
		}
	}
	for p := range certain {
		if !reported[p] {
			t.Errorf("%s: no defect of kind %d names %s and %s, defects are %+v", run, p.kind, p.first, p.second, s.Defects)
		}
	}
}

// defectsIn separates defects that everyone would call one from cases that the library may judge either way:
// contact without a common area, a label on an end of its own edge, and a label on another label.
func defectsIn(s diagram.Scene) (certain, open map[pair]bool) {
	certain, open = map[pair]bool{}, map[pair]bool{}
	add := func(p pair, a, b diagram.Rect, foreign bool) {
		if foreign && meet(a, b, 0) {
			certain[p] = true
		} else if meet(a, b, 1) {
			open[p] = true
		}
	}
	for i, a := range s.Boxes {
		for _, b := range s.Boxes[:i] {
			add(newPair(diagram.BoxesOverlap, a.ID, b.ID), a.Rect, b.Rect, true)
		}
	}
	texts := edgeTexts(s)
	for i, text := range texts {
		for _, other := range texts[:i] {
			add(newPair(diagram.LabelsOverlap, text.Owner, other.Owner), text.Rect, other.Rect, false)
		}
		var own diagram.Line
		for _, l := range s.Lines {
			if l.ID == text.Owner {
				own = l
				continue
			}
			for k := 1; k < len(l.Points); k++ {
				p, q := l.Points[k-1], l.Points[k]
				part := diagram.Rect{X: min(p.X, q.X), Y: min(p.Y, q.Y), Width: max(p.X, q.X) - min(p.X, q.X), Height: max(p.Y, q.Y) - min(p.Y, q.Y)}
				add(newPair(diagram.EdgeCrossesLabel, text.Owner, l.ID), text.Rect, part, true)
			}
		}
		for _, b := range s.Boxes {
			add(newPair(diagram.BoxCoversLabel, text.Owner, b.ID), text.Rect, b.Rect, b.ID != own.From && b.ID != own.To)
		}
	}
	return certain, open
}

func meet(a, b diagram.Rect, margin int) bool {
	return a.X < b.X+b.Width+margin && b.X < a.X+a.Width+margin && a.Y < b.Y+b.Height+margin && b.Y < a.Y+a.Height+margin
}

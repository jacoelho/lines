package venn_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/venn"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) venn.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(venn.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Venn diagram", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d venn.Diagram) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func table(t *testing.T, d venn.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

type circle struct{ x, y, r float64 }

func circleOf(s diagram.Scene, id string) circle {
	r := s.Nodes()[id]
	half := float64(r.Width) / 2
	return circle{float64(r.X) + half, float64(r.Y) + half, half}
}

func (c circle) holds(x, y float64) bool { return math.Hypot(x-c.x, y-c.y) <= c.r }

// common counts the units that lie in both circles.
func common(a, b circle) float64 {
	count := 0
	for y := a.y - a.r; y < a.y+a.r; y++ {
		for x := a.x - a.r; x < a.x+a.r; x++ {
			if a.holds(x+0.5, y+0.5) && b.holds(x+0.5, y+0.5) {
				count++
			}
		}
	}
	return float64(count)
}

func area(c circle) float64 { return math.Pi * c.r * c.r }

// textsIn fails when a text is not completely in the circles with the given IDs and out of the others.
func textsIn(t *testing.T, s diagram.Scene, sets []string, want map[string][]string) {
	t.Helper()
	found := map[string]bool{}
	for _, text := range s.Texts {
		label := strings.Join(text.Lines, " ")
		in, known := want[label]
		if !known {
			continue
		}
		found[label] = true
		r := text.Rect
		for _, id := range sets {
			c := circleOf(s, id)
			for _, corner := range [][2]int{{r.X, r.Y}, {r.X + r.Width, r.Y}, {r.X, r.Y + r.Height}, {r.X + r.Width, r.Y + r.Height}} {
				if c.holds(float64(corner[0]), float64(corner[1])) != slices.Contains(in, id) {
					t.Errorf("%q at %v is not exactly in %q: %s is %v", label, r, in, id, c)
					break
				}
			}
		}
	}
	for label := range want {
		if !found[label] {
			t.Errorf("%q is not drawn", label)
		}
	}
}

func TestTextBecomesAVennDiagram(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want venn.Diagram
	}{
		"team overlap": {"venn-beta\n  title \"Team overlap\"\n  set Frontend\n  set Backend\n  union Backend,Frontend[\"APIs\"]\n", venn.Diagram{
			Title: "Team overlap", Sets: []venn.Set{{ID: "Frontend"}, {ID: "Backend"}},
			Overlaps: []venn.Overlap{{Sets: []string{"Backend", "Frontend"}, Label: "APIs"}},
		}},
		"sizes and brackets": {"venn\nset A[\"Alpha [1]\"]:20\nset \"B c\" [ Beta ] : +.5\nunion A , \"B c\":0.25\n", venn.Diagram{
			Sets:     []venn.Set{{ID: "A", Label: "Alpha [1]", Size: 20}, {ID: "B c", Label: "Beta", Size: 0.5}},
			Overlaps: []venn.Overlap{{Sets: []string{"A", "B c"}, Size: 0.25}},
		}},
		"texts": {"venn\nset A\n  text A1[\"React\"]\nset B\nunion A,B\n  text 1\ntext A two\ntext B,A t[Both]\n", venn.Diagram{
			Sets:     []venn.Set{{ID: "A", Items: []venn.Item{{Label: "React"}, {Label: "two"}}}, {ID: "B"}},
			Overlaps: []venn.Overlap{{Sets: []string{"A", "B"}, Items: []venn.Item{{Label: "1"}, {Label: "Both"}}}},
		}},
		"styles": {"venn\nset A\n text a\nset B\nunion A,B\nstyle A fill:#ff6b6b, color:#222\nstyle A stroke:red, stroke-width:2px\nstyle B,A fill:#ffd166\nstyle a color:#5c0000\n", venn.Diagram{
			Sets: []venn.Set{
				{ID: "A", Style: diagram.Style{Fill: diagram.RGB(0xff, 0x6b, 0x6b), Stroke: diagram.RGB(255, 0, 0), Text: diagram.RGB(0x22, 0x22, 0x22), Weight: diagram.NormalWeight}, Items: []venn.Item{{Label: "a", Color: diagram.RGB(0x5c, 0, 0)}}},
				{ID: "B"},
			},
			Overlaps: []venn.Overlap{{Sets: []string{"A", "B"}, Style: diagram.Style{Fill: diagram.RGB(0xff, 0xd1, 0x66)}}},
		}},
		"comments and descriptions": {"---\ntitle: Front\n---\nvenn %% a\naccTitle: Short\naccDescr: Long\nset A[\"%% x\"] %% b\n", venn.Diagram{
			Title: "Front", Accessible: diagram.Accessible{Title: "Short", Description: "Long"}, Sets: []venn.Set{{ID: "A", Label: "%% x"}},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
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
		"no set":                       {"venn\ntitle A\n", 1, 1, mermaid.Syntax},
		"text after the keyword":       {"venn A\n", 1, 6, mermaid.Syntax},
		"unknown statement":            {"venn\nset A\ncircle B\n", 3, 1, mermaid.Syntax},
		"union of one":                 {"venn\nset A\nunion A\n", 3, 7, mermaid.Syntax},
		"set with two names":           {"venn\nset A,B\n", 2, 5, mermaid.Syntax},
		"union with an unknown set":    {"venn\nset A\nunion A,C\n", 3, 7, mermaid.Syntax},
		"union that names a set twice": {"venn\nset A\nunion A,A\n", 3, 9, mermaid.Syntax},
		"set twice":                    {"venn\nset A\nset A\n", 3, 1, mermaid.Syntax},
		"union twice":                  {"venn\nset A\nset B\nunion A,B\nunion B,A\n", 5, 1, mermaid.Syntax},
		"negative size":                {"venn\nset A:-1\n", 2, 7, mermaid.Syntax},
		"set of size zero":             {"venn\nset A:0\n", 2, 7, mermaid.Syntax},
		"union of size zero":           {"venn\nset A\nset B\nunion A,B:0\n", 4, 11, mermaid.Unsupported},
		"union larger than a set":      {"venn\nset A:5\nset B\nunion A,B:6\n", 4, 11, mermaid.Syntax},
		"too large":                    {"venn\nset A:1000000000000001\n", 2, 7, mermaid.Unsupported},
		"bracket without an end":       {"venn\nset A[x\n", 2, 6, mermaid.Syntax},
		"markdown":                     {"venn\nset A[\"`x`\"]\n", 2, 7, mermaid.Unsupported},
		"text before a set":            {"venn\ntext a\n", 2, 6, mermaid.Syntax},
		"text in an unknown union":     {"venn\nset A\nset B\ntext A,B x\n", 4, 6, mermaid.Syntax},
		"style of an unknown element":  {"venn\nset A\nstyle B fill:red\n", 3, 7, mermaid.Syntax},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestStyleWithoutAnEffectIsReported(t *testing.T) {
	d, err := mermaid.Parse("venn\nset A\n text a\nstyle A fill:#ff6b6b, fill-opacity:1\nstyle a fill:red, color:#5c0000\n", mermaid.Options{})
	ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
	if !ok {
		t.Fatalf("got error %v, want a *mermaid.IgnoredError", err)
	}
	var places [][2]int
	for _, s := range ignored.Settings {
		places = append(places, [2]int{s.Line, s.Column})
	}
	if want := [][2]int{{4, 23}, {5, 1}}; !slices.Equal(places, want) {
		t.Errorf("got the places %v, want %v", places, want)
	}
	want := venn.Diagram{Sets: []venn.Set{{
		ID: "A", Style: diagram.Style{Fill: diagram.RGB(0xff, 0x6b, 0x6b)}, Items: []venn.Item{{Label: "a", Color: diagram.RGB(0x5c, 0, 0)}},
	}}}
	if !reflect.DeepEqual(d.Diagram, want) {
		t.Errorf("got %+v, want %+v", d.Diagram, want)
	}
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	two := []venn.Set{{ID: "A"}, {ID: "B", Size: 5}}
	with := func(o ...venn.Overlap) venn.Diagram { return venn.Diagram{Sets: two, Overlaps: o} }
	for name, c := range map[string]struct {
		diagram venn.Diagram
		id      string
	}{
		"empty":         {venn.Diagram{}, ""},
		"no ID":         {venn.Diagram{Sets: []venn.Set{{Label: "A"}}}, ""},
		"ID twice":      {venn.Diagram{Sets: []venn.Set{{ID: "A"}, {ID: "A"}}}, "A"},
		"negative":      {venn.Diagram{Sets: []venn.Set{{ID: "A", Size: -1}}}, "A"},
		"not a number":  {venn.Diagram{Sets: []venn.Set{{ID: "A", Size: math.NaN()}}}, "A"},
		"infinite":      {venn.Diagram{Sets: []venn.Set{{ID: "A", Size: math.Inf(1)}}}, "A"},
		"empty item":    {venn.Diagram{Sets: []venn.Set{{ID: "A", Items: []venn.Item{{}}}}}, "A"},
		"one set":       {with(venn.Overlap{Sets: []string{"A"}}), "A"},
		"unknown set":   {with(venn.Overlap{Sets: []string{"A", "C"}}), "A,C"},
		"same set":      {with(venn.Overlap{Sets: []string{"A", "A"}}), "A,A"},
		"overlap twice": {with(venn.Overlap{Sets: []string{"A", "B"}}, venn.Overlap{Sets: []string{"B", "A"}}), "A,B"},
		"too large":     {with(venn.Overlap{Sets: []string{"B", "A"}, Size: 6}), "A,B"},
		"overlap NaN":   {with(venn.Overlap{Sets: []string{"B", "A"}, Size: math.NaN()}), "A,B"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.diagram, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestSizeIsLimited(t *testing.T) {
	text, sets := "venn\n", []venn.Set{}
	for i := range 9 {
		text += fmt.Sprintf("set S%d\n", i)
		sets = append(sets, venn.Set{ID: fmt.Sprint(i)})
	}
	_, parsed := mermaid.Parse(text, mermaid.Options{})
	_, drawn := svg.Render(t.Context(), venn.Diagram{Sets: sets}, svg.Options{})
	_, items := svg.Render(t.Context(), venn.Diagram{Sets: []venn.Set{{ID: "A", Items: slices.Repeat([]venn.Item{{Label: "x"}}, 5000)}}}, svg.Options{})
	for _, err := range []error{parsed, drawn, items} {
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements {
			t.Errorf("got error %v, want a *diagram.LimitError for elements", err)
		}
	}
}

func TestLabelsAreInTheirRegions(t *testing.T) {
	s := image(t, read(t, "venn\nset Frontend\n text f[React]\nset Backend\nunion Frontend,Backend[\"APIs\"]\n text o[OpenAPI]\n"))
	left, right := circleOf(s, "Frontend"), circleOf(s, "Backend")
	if left.r != right.r || left.x >= right.x || left.y != right.y {
		t.Errorf("got the circles %v and %v, want equal ones from left to right", left, right)
	}
	textsIn(t, s, []string{"Frontend", "Backend"}, map[string][]string{
		"Frontend": {"Frontend"}, "React": {"Frontend"}, "Backend": {"Backend"},
		"APIs": {"Frontend", "Backend"}, "OpenAPI": {"Frontend", "Backend"},
	})

	sets := []string{"Desirable", "Feasible", "Viable"}
	s = image(t, read(t, "venn\nset Desirable\nset Feasible\nset Viable\nunion Desirable,Feasible,Viable[\"Innovation\"]\n"))
	for i, a := range sets {
		if b := sets[(i+1)%3]; common(circleOf(s, a), circleOf(s, b)) == 0 {
			t.Errorf("%s and %s have nothing in common", a, b)
		}
	}
	textsIn(t, s, sets, map[string][]string{"Desirable": sets[:1], "Feasible": sets[1:2], "Viable": sets[2:], "Innovation": sets})
}

func TestAreasMeasureSizes(t *testing.T) {
	for name, c := range map[string]struct{ a, b, both float64 }{
		"small overlap":   {20, 12, 3},
		"large overlap":   {20, 12, 10},
		"equal":           {7, 7, 1},
		"inside":          {100, 20, 20},
		"nearly the same": {10, 10, 9.9},
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, venn.Diagram{
				Sets:     []venn.Set{{ID: "A", Size: c.a}, {ID: "B", Size: c.b}},
				Overlaps: []venn.Overlap{{Sets: []string{"A", "B"}, Size: c.both}},
			})
			a, b := circleOf(s, "A"), circleOf(s, "B")
			if got, want := area(b)/area(a), c.b/c.a; math.Abs(got-want) > 0.02 {
				t.Errorf("B has %.3f of the area of A, want %.3f", got, want)
			}
			if got, want := common(a, b)/area(a), c.both/c.a; math.Abs(got-want) > 0.02 {
				t.Errorf("the overlap has %.3f of the area of A, want %.3f", got, want)
			}
			if len(s.Defects) > 0 {
				t.Errorf("got the defects %v", s.Defects)
			}
		})
	}
	s := image(t, read(t, "venn\nset A\nset B\nset C\nunion A,B:3\nunion B,C:1\n"))
	a, b, c := circleOf(s, "A"), circleOf(s, "B"), circleOf(s, "C")
	if math.Abs(a.y-b.y) > 1 {
		t.Errorf("got A at %v and B at %v, want one height", a, b)
	}
	for name, pair := range map[string]struct{ got, want float64 }{"A,B": {common(a, b), 0.3}, "B,C": {common(b, c), 0.1}, "A,C": {common(a, c), 0}} {
		if part := pair.got / area(a); math.Abs(part-pair.want) > 0.02 {
			t.Errorf("the overlap of %s has %.3f of a circle, want %.3f", name, part, pair.want)
		}
	}
}

func TestCirclesThatCannotFitAreReported(t *testing.T) {
	d := venn.Diagram{
		Sets:     []venn.Set{{ID: "A"}, {ID: "B"}, {ID: "C"}},
		Overlaps: []venn.Overlap{{Sets: []string{"A", "B"}, Size: 10}, {Sets: []string{"B", "C"}, Size: 10}},
	}
	_, err := svg.Render(t.Context(), d, svg.Options{})
	defects, ok := errors.AsType[*diagram.DefectsError](err)
	if !ok || !reflect.DeepEqual(defects.Defects, []diagram.Defect{{Kind: diagram.BoxesOverlap, IDs: []string{"A", "C"}}}) {
		t.Errorf("got error %v, want one for A and C", err)
	}
	d.Overlaps = []venn.Overlap{{Sets: []string{"A", "B"}, Size: 0.001}, {Sets: []string{"B", "C"}, Size: 0.001}, {Sets: []string{"A", "C"}, Size: 0.001}, {Sets: []string{"C", "A", "B"}, Label: "All"}}
	drawn, err := svg.Render(t.Context(), d, svg.Options{})
	defects, ok = errors.AsType[*diagram.DefectsError](err)
	if !ok || !slices.ContainsFunc(defects.Defects, func(f diagram.Defect) bool {
		return f.Kind == diagram.BoxesApart && slices.Equal(f.IDs, []string{"A,B", "C"})
	}) {
		t.Errorf("got error %v, want one for the overlap of all sets", err)
	}
	if !strings.Contains(string(drawn.Data), "All") {
		t.Error("the label of the overlap without a place is missing")
	}
}

func TestStyledOverlapHasItsOwnFill(t *testing.T) {
	s := image(t, read(t, "venn\nset A\nset B\nset C\nunion A,B[Two]\nunion A,B,C[Three]\nstyle A,B fill:#ffd166\n"))
	yellow := diagram.RGB(0xff, 0xd1, 0x66)
	fills := map[string]diagram.Color{}
	for _, a := range s.Areas {
		fills[a.ID] = a.Style.Fill
		for i, e := range a.Edges {
			from := a.Start
			if i > 0 {
				from = a.Edges[i-1].To
			}
			r := math.Hypot(float64(from.X-e.Centre.X), float64(from.Y-e.Centre.Y))
			if to := math.Hypot(float64(e.To.X-e.Centre.X), float64(e.To.Y-e.Centre.Y)); math.Abs(r-to) > 2 {
				t.Errorf("the side %d of %s runs from %v to %v around %v", i, a.ID, from, e.To, e.Centre)
			}
		}
		if last := a.Edges[len(a.Edges)-1].To; last != a.Start {
			t.Errorf("the outline of %s ends at %v, want %v", a.ID, last, a.Start)
		}
	}
	if want := map[string]diagram.Color{"A,B": yellow, "A,B,C": yellow}; !reflect.DeepEqual(fills, want) {
		t.Errorf("got the fills %v, want %v", fills, want)
	}
}

func everything() map[string]venn.Diagram {
	full := venn.Diagram{Title: "All overlaps of eight sets"}
	for i := range 8 {
		full.Sets = append(full.Sets, venn.Set{ID: string(rune('A' + i)), Label: fmt.Sprintf("Set number %d", i), Size: float64(i + 1), Items: []venn.Item{{Label: fmt.Sprintf("Item %d", i)}}})
	}
	for bits := range 1 << 8 {
		var sets []string
		for i := range 8 {
			if bits>>i&1 == 1 {
				sets = append(sets, full.Sets[i].ID)
			}
		}
		if len(sets) > 1 {
			full.Overlaps = append(full.Overlaps, venn.Overlap{Sets: sets, Label: "Overlap " + strings.Join(sets, "")})
		}
	}
	return map[string]venn.Diagram{
		"one":  {Sets: []venn.Set{{ID: "Only"}}},
		"full": full,
		"inside": {
			Sets:     []venn.Set{{ID: "Animals", Size: 100}, {ID: "Birds", Size: 20}, {ID: "Ravens", Size: 3}},
			Overlaps: []venn.Overlap{{Sets: []string{"Animals", "Birds"}, Size: 20}, {Sets: []string{"Animals", "Ravens"}, Size: 3}, {Sets: []string{"Birds", "Ravens"}, Size: 3}, {Sets: []string{"Animals", "Birds", "Ravens"}, Size: 3}},
		},
		"equal": {
			Sets:     []venn.Set{{ID: "First"}, {ID: "Second"}, {ID: "Third"}},
			Overlaps: []venn.Overlap{{Sets: []string{"First", "Second"}, Size: 10}, {Sets: []string{"First", "Third"}, Size: 10}, {Sets: []string{"Second", "Third"}, Size: 10}},
		},
		"extremes": {
			Sets: []venn.Set{
				{ID: "Huge", Size: venn.MaxSize, Label: strings.Repeat("long ", 200)}, {ID: "Tiny", Size: math.SmallestNonzeroFloat64},
				{ID: "Wide", Label: strings.Repeat("x", 400), Items: slices.Repeat([]venn.Item{{Label: "same"}}, 60)},
			},
			Overlaps: []venn.Overlap{{Sets: []string{"Huge", "Tiny"}, Size: math.SmallestNonzeroFloat64, Label: "Least"}, {Sets: []string{"Wide", "Tiny"}}},
		},
	}
}

func TestEveryTextIsDrawnInsideTheScene(t *testing.T) {
	for name, d := range everything() {
		t.Run(name, func(t *testing.T) {
			s := image(t, d)
			var shown []string
			for i, x := range s.Texts {
				shown = append(shown, x.Lines...)
				if r := x.Rect; r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
					t.Errorf("%q at %v is outside %v", x.Lines, r, s.Size)
				}
				for _, o := range s.Texts[i+1:] {
					a, b := x.Rect, o.Rect
					if a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height {
						t.Errorf("%q covers %q", x.Lines, o.Lines)
					}
				}
			}
			for _, b := range s.Boxes {
				if r := b.Rect; r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
					t.Errorf("%s at %v is outside %v", b.ID, r, s.Size)
				}
			}
			var want []string
			for _, set := range d.Sets {
				if want = append(want, set.Label); set.Label == "" {
					want[len(want)-1] = set.ID
				}
				for _, item := range set.Items {
					want = append(want, item.Label)
				}
			}
			for _, o := range d.Overlaps {
				want = append(want, o.Label)
			}
			squeeze := func(lines []string) string { return strings.Join(strings.Fields(strings.Join(lines, " ")), " ") }
			drawings := map[string]string{"image": squeeze(shown), "terminal": squeeze(table(t, d, 0))}
			for output, all := range drawings {
				for _, label := range want {
					if !strings.Contains(all, strings.TrimSpace(label)) {
						t.Errorf("%q is missing in the %s", label, output)
					}
				}
			}
			if again := image(t, d); !reflect.DeepEqual(again, s) {
				t.Error("a second drawing differs")
			}
		})
	}
}

func TestTerminalListsSetsThenOverlaps(t *testing.T) {
	d := read(t, "venn\nset A[Alpha]:20\n text a[React]\nset B[Beta]:12\nset C\nunion A,B,C\nunion B,A[AB]:3\n")
	var got []string
	for _, line := range table(t, d, 60) {
		got = append(got, strings.Join(strings.Fields(strings.ReplaceAll(line, "█", "")), " "))
	}
	if want := []string{"Alpha 20", "React", "Beta 12", "C", "Alpha & Beta: AB 3", "Alpha & Beta & C"}; !slices.Equal(got, want) {
		t.Errorf("got the rows %q, want %q", got, want)
	}
	for _, width := range []int{30, 80} {
		for _, line := range table(t, everything()["full"], width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestTerminalWritesLargeSizesInFull(t *testing.T) {
	if got := strings.Join(table(t, read(t, "venn\nset A:2500000\n"), 0), "\n"); !strings.HasSuffix(got, " 2500000") {
		t.Errorf("got %q, want the size 2500000", got)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, everything()["full"], svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

// A translucent dark set is pale on a white background, and three of them on each other are dark.
func TestLabelOfAnOverlapIsReadableOnDarkSets(t *testing.T) {
	d := read(t, "venn\nset A\nset B\nset C\nunion A,B[\"Two\"]\nunion A,B,C[\"Three\"]\n"+
		"style A fill:#1e3a8a\nstyle B fill:#14532d\nstyle C fill:#7f1d1d\n")
	image, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	inks := map[string]string{}
	for _, text := range regexp.MustCompile(`<text [^>]*fill="([^"]*)"[^>]*>([^<]*)`).FindAllStringSubmatch(string(image.Data), -1) {
		inks[text[2]] = text[1]
	}
	for label, want := range map[string]string{"A": "#1c2333", "Three": "#ffffff"} {
		if !strings.Contains(inks[label], want) {
			t.Errorf("the colour of %q is %q, want %s", label, inks[label], want)
		}
	}
}

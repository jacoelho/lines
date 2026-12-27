package figure_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

var samples = []string{"hub", "hub-free", "reverse", "cycle", "nested", "services", "mesh", "groups"}

func TestImagesAreCompactAndHaveFewCrossings(t *testing.T) {
	for _, name := range samples {
		t.Run(name, func(t *testing.T) {
			drawing.CheckCompact(t, name, drawing.FromScene(arrange(t, drawing.Sample(t, name))))
		})
	}
}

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

func TestDefectNamesEdgesThatRunOverEachOther(t *testing.T) {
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
	for _, w := range s.Defects {
		if w.Kind == diagram.EdgesOverlap {
			got = append(got, pair{w.IDs[0], w.IDs[1]})
		}
	}
	if len(want) == 0 {
		t.Fatal("no edges run over each other, so the graph shows nothing")
	}
	if !slices.Equal(got, want) {
		t.Errorf("the defects name %v, want %v", got, want)
	}
}

// shared returns the length of the longest stretch that two lines have in common.
func shared(a, b []diagram.Point) int {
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
				if l.Tail == diagram.TriangleMarker && max(before, after) < visible+sign-step {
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

const webShop = `flowchart LR
  user([Customer]) --> shop[Web shop]
  subgraph platform [Platform]
    shop --> orders[Orders]
    orders --> stock{In stock?}
    stock -->|yes| ship[Shipping]
    stock -->|no| wait[Back order]
    orders --> db[(Database)]
  end
  ship -.->|parcel| user`

func TestLinesMeetCurvedShapesWhereTheirOutlineIsNotSlanted(t *testing.T) {
	const lid = 8
	for name, text := range map[string]string{
		"line back to a stadium":      webShop,
		"stadiums beside a container": "flowchart LR\n  user([User]) --> api\n  subgraph cloud [Cloud]\n    api[API gateway] --> orders[Orders]\n  end\n  admin([Admin]) --> cloud",
	} {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, text)
			checked := 0
			for _, b := range s.Boxes {
				r := b.Rect
				var straight diagram.Size
				switch b.Shape {
				case diagram.Stadium:
					straight.Width = r.Width - r.Height
				case diagram.Cylinder:
					straight.Height = r.Height - 2*lid
				default:
					continue
				}
				for _, l := range s.Lines {
					for id, p := range map[string]diagram.Point{l.From: l.Points[0], l.To: l.Points[len(l.Points)-1]} {
						if id != b.ID {
							continue
						}
						checked++
						off, length := 2*p.X-2*r.X-r.Width, straight.Width
						if p.X == r.X || p.X == r.X+r.Width {
							off, length = 2*p.Y-2*r.Y-r.Height, straight.Height
						}
						if max(off, -off) > max(length, 1) {
							t.Errorf("%s meets %s %+v at %v, where its outline is slanted", l.ID, b.ID, r, p)
						}
					}
				}
			}
			if checked == 0 {
				t.Fatal("no line meets a curved shape, so the drawing shows nothing")
			}
		})
	}
}

func TestLineThatBendsMeetsTheMiddleOfASide(t *testing.T) {
	s := arrange(t, "flowchart LR\n  stock{In stock?} -->|yes| ship[Shipping]\n  stock -->|no| wait[Back order]\n  ship -.->|parcel| user([Customer])\n  user --> stock")
	rects := s.Nodes()
	const step = 6
	bent := 0
	for _, l := range s.Lines {
		if l.From != "stock" || len(l.Points) == 2 {
			continue
		}
		bent++
		end, r := l.Points[len(l.Points)-1], rects[l.To]
		off := end.Y - r.Y - r.Height/2
		if end.Y == r.Y || end.Y == r.Y+r.Height {
			off = end.X - r.X - r.Width/2
		}
		if max(off, -off) >= step {
			t.Errorf("%s meets %+v at %v, which is %d units from the middle of the side", l.ID, r, end, off)
		}
	}
	if bent == 0 {
		t.Fatal("no line bends, so the drawing shows nothing")
	}
}

func TestBoxesStretchSoThatLinesRunStraight(t *testing.T) {
	for name, text := range map[string]string{
		"two ways": "flowchart RL\n  start[Start] --> left[One] --> stop[End]\n  start --> right[Two] --> stop",
		"services": drawing.Sample(t, "services"),
	} {
		t.Run(name, func(t *testing.T) {
			for _, l := range arrange(t, text).Lines {
				if len(l.Points) != 2 {
					t.Errorf("the line from %s to %s bends at %v, want it straight", l.From, l.To, l.Points[1:len(l.Points)-1])
				}
			}
		})
	}
}

func TestStretchedBoxesEndLevelWithTheirNeighbours(t *testing.T) {
	s := arrange(t, "flowchart RL\n  start[Start] --> left[One] --> stop[End]\n  start --> right[Two] --> stop\n  start --> stop")
	rects := s.Nodes()
	left, right, start := rects["left"], rects["right"], rects["start"]
	top, bottom := min(left.Y, right.Y), max(left.Y+left.Height, right.Y+right.Height)
	if start.Y != top || start.Y+start.Height != bottom {
		t.Errorf("start runs from %d to %d, want %d to %d", start.Y, start.Y+start.Height, top, bottom)
	}
}

func TestBoxStandsInTheMiddleOfItsTwoBranches(t *testing.T) {
	rects := arrange(t, "flowchart TD\n  start[Start] --> left[Left] --> stop[End]\n  start --> right[Right] --> stop").Nodes()
	middle := func(r diagram.Rect) int { return r.X + r.Width/2 }
	const step = 12
	want := (middle(rects["left"]) + middle(rects["right"])) / 2
	for _, id := range []string{"start", "stop"} {
		if off := middle(rects[id]) - want; max(off, -off) > step {
			t.Errorf("the middle of %s is at %d, want within a step of %d", id, middle(rects[id]), want)
		}
		if rects[id].Height != rects["left"].Height || rects[id].Width > 2*rects["left"].Width {
			t.Errorf("%s takes %+v, want about the size of %+v", id, rects[id], rects["left"])
		}
	}
}

func TestBoxStaysInTheMiddleWhenALineCouldRunStraight(t *testing.T) {
	const step = 12
	for name, c := range map[string]struct {
		text   string
		across bool // the flow runs to the side
		box    string
		equals [2]string
	}{
		"moved box":        {text: webShop, across: true, box: "orders", equals: [2]string{"stock", "db"}},
		"stretched branch": {text: "flowchart LR\n  left[Left] --> box[Longer name]\n  right[Right one] --> box\n  one[Number one] & two[Two] & three[Three] --> right", across: true, box: "box", equals: [2]string{"left", "right"}},
		"branch with a chain": {text: "flowchart TD\n  box[w]\n  left[wwwww]\n  a[wwwwww]\n  right[www]\n  b[wwwwwwww]\n  c[wwwwwwwww]\n" +
			"  left --> box\n  a --> left\n  right --> box\n  b --> right\n  c --> left", box: "box", equals: [2]string{"left", "right"}},
	} {
		t.Run(name, func(t *testing.T) {
			rects := arrange(t, c.text).Nodes()
			middle := func(id string) int {
				if r := rects[id]; !c.across {
					return r.X + r.Width/2
				}
				return rects[id].Y + rects[id].Height/2
			}
			want := (middle(c.equals[0]) + middle(c.equals[1])) / 2
			if off := middle(c.box) - want; max(off, -off) > step {
				t.Errorf("the middle of %s is at %d, want within a step of %d", c.box, middle(c.box), want)
			}
		})
	}
}

func TestDiamondsKeepTheirProportions(t *testing.T) {
	s := arrange(t, `stateDiagram-v2
  direction LR
  state c <<choice>>
  state f <<fork>>
  s0 : x<br>more<br>more<br>more
  s1 : x<br>more<br>more
  s2 : x<br>more<br>more<br>more
  s3 : x<br>more
  s4 : x<br>more<br>more<br>more
  s1 --> c
  s3 --> s2
  s4 --> s0
  f --> c
  s1 --> s4
  s4 --> s2
  s0 --> c
  [*] --> s0
  [*] --> s1
  s2 --> [*]
  s3 --> [*]`)
	for _, b := range s.Boxes {
		if b.Shape == diagram.Diamond && b.Rect.Width != b.Rect.Height {
			t.Errorf("the choice is %d by %d, want a width that equals its height", b.Rect.Width, b.Rect.Height)
		}
	}
}

func TestBoxesThatDoNotEndLevelStaySmall(t *testing.T) {
	rects := arrange(t, webShop).Nodes()
	if orders, shop := rects["orders"], rects["shop"]; 2*orders.Height > 3*shop.Height {
		t.Errorf("Orders is %d high beside a box of the same text height that is %d high", orders.Height, shop.Height)
	}
}

func TestTablesKeepTheirRowsAtTheLeft(t *testing.T) {
	const padding = 24
	s := arrange(t, "classDiagram\n  direction TB\n  class a {\n    +m\n  }\n  class b {\n    +m\n    +n\n  }\n  class c {\n    +m\n  }\n"+
		"  class d {\n    +m\n    +n\n    +o\n    +p\n  }\n  b --> c\n  a --> b\n  a --> b\n  d --> b\n  c --> b")
	rects := s.Nodes()
	for _, x := range s.Texts {
		if r := rects[x.Owner]; x.Role == diagram.MemberText && x.Rect.X > r.X+padding {
			t.Errorf("a row of %s starts at %d, and its table at %d", x.Owner, x.Rect.X, r.X)
		}
	}
}

func TestLinesHaveFewBends(t *testing.T) {
	for name, most := range map[string]int{
		"hub": 21, "hub-free": 26, "reverse": 4, "cycle": 7, "nested": 7, "mesh": 4, "groups": 10,
		"class": 4, "entity": 0, "state": 3,
	} {
		t.Run(name, func(t *testing.T) {
			bends := 0
			for _, l := range arrange(t, drawing.Sample(t, name)).Lines {
				bends += len(l.Points) - 2
			}
			if bends > most {
				t.Errorf("the lines have %d bends, want at most %d", bends, most)
			}
		})
	}
}

func TestSelfLoopsKeepOffTheSidesOfTheFlow(t *testing.T) {
	s := arrange(t, "flowchart LR\n  subgraph g [Group]\n    a[One<br>Two<br>Three<br>Four]\n  end\n  a --> b[Next]\n  a -->|again| a\n  a -->|again| a")
	var box diagram.Rect
	for _, b := range s.Boxes {
		if b.ID == "a" {
			box = b.Rect
		}
	}
	for _, l := range s.Lines {
		if start := l.Points[0]; l.From == l.To && start.Y != box.Y && start.Y != box.Y+box.Height {
			t.Errorf("%s leaves %+v at %v, want its top or bottom side", l.ID, box, start)
		}
	}
}

func TestLinesOnOneSideOfABoxStandApart(t *testing.T) {
	const apart = 18
	s := arrange(t, "flowchart LR\n  orders[Orders] --> stock{In stock?}\n  orders --> db[(Database)]")
	a, b := s.Lines[0].Points[0], s.Lines[1].Points[0]
	if a.X != b.X {
		t.Fatalf("the lines leave different sides at %v and %v, so the drawing shows nothing", a, b)
	}
	if max(a.Y-b.Y, b.Y-a.Y) < apart {
		t.Errorf("the lines leave at %v and %v, want %d units between them", a, b, apart)
	}
}

func TestLinesThatShareABoxDoNotCross(t *testing.T) {
	for _, name := range samples {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, drawing.Sample(t, name))
			for i, a := range s.Lines {
				for _, b := range s.Lines[i+1:] {
					joined := a.From == b.From || a.From == b.To || a.To == b.From || a.To == b.To
					if p, crossed := crossing(a.Points, b.Points); joined && crossed {
						t.Errorf("%s and %s cross at %v", a.ID, b.ID, p)
					}
				}
			}
		})
	}
}

// crossing returns a point where two lines pass through each other. Lines that only touch do not cross.
func crossing(a, b []diagram.Point) (diagram.Point, bool) {
	between := func(v, p, q int) bool { return min(p, q) < v && v < max(p, q) }
	for i := 1; i < len(a); i++ {
		for j := 1; j < len(b); j++ {
			for _, pair := range [][4]diagram.Point{{a[i-1], a[i], b[j-1], b[j]}, {b[j-1], b[j], a[i-1], a[i]}} {
				across, down := pair[0], pair[2]
				if between(down.X, across.X, pair[1].X) && between(across.Y, down.Y, pair[3].Y) {
					return diagram.Point{X: down.X, Y: across.Y}, true
				}
			}
		}
	}
	return diagram.Point{}, false
}

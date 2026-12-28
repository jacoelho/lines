package swimlane_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/diagram/swimlane"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// The examples of the documentation page.
const (
	support = `swimlane LR
  subgraph Customer
    request[Request service]
    receive[Receive update]
  end

  subgraph Support
    triage[Triage request]
    answer[Send answer]
  end

  subgraph Engineering
    investigate[Investigate issue]
    fix[Prepare fix]
  end

  request --> triage
  triage -->|Known issue| answer
  triage -->|Needs code change| investigate
  investigate --> fix --> answer
  answer --> receive
`
	oneLane = `swimlane
  subgraph Sales
    lead[Qualify lead]
    quote[Prepare quote]
  end
`
	labelled = `swimlane LR
  subgraph sales [Sales team]
    lead[Qualify lead]
    quote[Prepare quote]
  end

  subgraph finance [Finance team]
    review[Review terms]
    approve[Approve quote]
  end

  lead --> quote --> review --> approve
`
	shapes = `swimlane LR
  subgraph Intake
    start([Start])
    task[Do work]
    fix[Fix issues]
  end

  subgraph Review
    decision{Ready?}
  end

  subgraph Complete
    done((Done))
  end

  start --> task --> decision
  decision -->|Yes| done
  decision -->|No| fix
  fix --> task
`
	edges = `swimlane LR
  subgraph Buyer
    choose[Choose product]
    pay[Pay invoice]
  end

  subgraph Store
    reserve[Reserve stock]
    ship[Ship product]
  end

  choose --> reserve
  reserve -->|Invoice ready| pay
  pay --> ship
`
	accessible = `swimlane LR
  accTitle: Support escalation
  accDescr: A request starts with the customer, is triaged by support, and may be escalated to engineering.

  subgraph Customer
    request[Open request]
  end

  subgraph Support
    triage[Triage]
  end

  subgraph Engineering
    resolve[Resolve]
  end

  request --> triage --> resolve
`
	order = `swimlane LR
  subgraph Customer
    submit[Submit order]
    confirm[Confirm delivery]
  end

  subgraph Store
    check[Check order]
    pack[Pack items]
  end

  subgraph Carrier
    collect[Collect package]
    deliver[Deliver package]
  end

  submit --> check --> pack --> collect --> deliver --> confirm
`
	handoffs = `swimlane LR
  subgraph Applicant
    apply[Submit application]
    sign[Sign agreement]
  end

  subgraph Reviewer
    screen[Screen application]
    decide{Approved?}
  end

  subgraph System
    create[Create account]
    notify[Send welcome email]
  end

  apply -->|Application received| screen
  screen --> decide
  decide -->|Approved| create --> notify --> sign
  decide -->|Needs changes| apply
`
	downward = `swimlane TB
  subgraph Intake
    collect[Collect request]
    validate[Validate details]
  end

  subgraph Review
    review[Review request]
    decide{Ready?}
  end

  subgraph Delivery
    schedule[Schedule work]
    complete[Complete work]
  end

  collect --> validate --> review --> decide
  decide -->|Yes| schedule --> complete
  decide -->|No| collect
`
	styled = `swimlane LR
  subgraph ops [Operations]
    intake[Receive request]
    plan[Plan work]
  end

  subgraph legal [Legal]
    review[Review contract]
  end

  intake --> plan --> review

  classDef attention fill:#fff2cc,stroke:#d6a500,color:#111;
  class review attention;
`
	decisions = `swimlane LR
  subgraph Support
    classify{Can support solve it?}
    respond[Respond to customer]
  end

  subgraph Product
    prioritize[Prioritize fix]
  end

  subgraph Engineering
    implement[Implement fix]
  end

  classify -->|Yes| respond
  classify -->|No| prioritize --> implement --> respond
`
)

func read(t *testing.T, text string) swimlane.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(swimlane.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a swimlane diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d swimlane.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d swimlane.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func cover(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(outer, inner diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// before reports whether each box ends before the next one starts, from left to right.
func before(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.X+a.Width > b.X {
			return false
		}
	}
	return true
}

// above reports whether each box ends before the next one starts, from top to bottom.
func above(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.Y+a.Height > b.Y {
			return false
		}
	}
	return true
}

func textsOf(s diagram.Scene, owner string) string {
	var all []string
	for _, x := range s.Texts {
		if x.Owner == owner {
			all = append(all, strings.Join(x.Lines, " "))
		}
	}
	return strings.Join(all, " ")
}

func lineOf(t *testing.T, s diagram.Scene, id string) diagram.Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no line has the ID %q", id)
	return diagram.Line{}
}

func TestTextBecomesADiagram(t *testing.T) {
	node := func(ids ...string) []flowchart.Node {
		var all []flowchart.Node
		for _, id := range ids {
			all = append(all, flowchart.Node{ID: id})
		}
		return all
	}
	for name, c := range map[string]struct {
		text string
		want swimlane.Diagram
	}{
		"direction and titles": {"swimlane-beta RL\naccTitle: Short\naccDescr: Long\nsubgraph a [First lane]\nend\n", swimlane.Diagram{
			Accessible: diagram.Accessible{Title: "Short", Description: "Long"}, Direction: diagram.Left, Lanes: []swimlane.Lane{{ID: "a", Label: "First lane"}},
		}},
		"direction statement": {"swimlane\ndirection BT\n", swimlane.Diagram{Direction: diagram.Up}},
		"box in a lane": {"swimlane\nsubgraph a\nx\nsubgraph b\ny\nend\nend\nz --> b\n", swimlane.Diagram{
			Lanes: []swimlane.Lane{{ID: "a", Label: "a", Nodes: node("x"), Containers: []flowchart.Container{{ID: "b", Label: "b", Nodes: node("y")}}}},
			Nodes: node("z"), Edges: []flowchart.Edge{{From: "z", To: "b"}},
		}},
		"node in two lanes": {"swimlane\nsubgraph a\nx\nend\nsubgraph b\nx\ny\nend\n", swimlane.Diagram{
			Lanes: []swimlane.Lane{{ID: "a", Label: "a", Nodes: node("x")}, {ID: "b", Label: "b", Nodes: node("y")}},
		}},
		"lane that lost its node": {"swimlane\nsubgraph a\nx\nend\nsubgraph b\nx\nend\nsubgraph c\nend\n", swimlane.Diagram{
			Lanes: []swimlane.Lane{{ID: "a", Label: "a", Nodes: node("x")}, {ID: "c", Label: "c"}},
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
	const lanes = "swimlane\nsubgraph a\nx\nend\nsubgraph b\ny\nend\n"
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"edge to a lane":      {lanes + "x --> y --> a\n", 8, 13, mermaid.Unsupported},
		"edge from a lane":    {lanes + "x --> y\n  b & x --> y\n", 9, 3, mermaid.Unsupported},
		"lane after its edge": {"swimlane\nx --> a\nsubgraph a\nend\n", 2, 7, mermaid.Unsupported},
		"direction in a lane": {"swimlane\nsubgraph a\n  direction LR\nend\n", 3, 3, mermaid.Unsupported},
		"direction in a box":  {"swimlane\nsubgraph a\nsubgraph b\ndirection LR\nend\nend\n", 4, 1, mermaid.Unsupported},
		"unknown direction":   {"swimlane XY\n", 1, 10, mermaid.Syntax},
		"lane without an end": {"swimlane\n  subgraph a\nx\n", 2, 3, mermaid.Syntax},
		"end without a lane":  {"swimlane\nend\n", 2, 1, mermaid.Syntax},
		"unknown setting":     {"---\nconfig:\n  swimlane:\n    lanes: 3\n---\nswimlane\n", 4, 5, mermaid.Unsupported},
		"click":               {lanes + "click x \"https://example.org\"\n", 8, 1, mermaid.Unsupported},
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

func TestInvalidDiagramIsRefused(t *testing.T) {
	lane := []swimlane.Lane{{ID: "a", Nodes: []flowchart.Node{{ID: "x"}}}}
	for name, c := range map[string]struct {
		d  swimlane.Diagram
		id string
	}{
		"edge at a lane":  {swimlane.Diagram{Lanes: lane, Edges: []flowchart.Edge{{From: "x", To: "a"}}}, "x->a"},
		"unknown end":     {swimlane.Diagram{Lanes: lane, Edges: []flowchart.Edge{{From: "x", To: "y"}}}, "x->y"},
		"ID used twice":   {swimlane.Diagram{Lanes: lane, Nodes: []flowchart.Node{{ID: "x"}}}, "x"},
		"turned box":      {swimlane.Diagram{Lanes: []swimlane.Lane{{ID: "a", Containers: []flowchart.Container{{ID: "b", Direction: diagram.Up}}}}}, "b"},
		"lane without ID": {swimlane.Diagram{Lanes: make([]swimlane.Lane, 1)}, ""},
		"wrong direction": {swimlane.Diagram{Direction: 9}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestLargeDiagramIsRefused(t *testing.T) {
	deep := flowchart.Container{ID: "c"}
	for i := range 101 {
		deep = flowchart.Container{ID: fmt.Sprint("c", i), Containers: []flowchart.Container{deep}}
	}
	for name, c := range map[string]struct {
		d    swimlane.Diagram
		want diagram.Quantity
	}{
		"nodes":  {swimlane.Diagram{Lanes: []swimlane.Lane{{ID: "a", Nodes: make([]flowchart.Node, 5000)}}}, diagram.Elements},
		"levels": {swimlane.Diagram{Lanes: []swimlane.Lane{{ID: "a", Containers: []flowchart.Container{deep}}}}, diagram.Levels},
		"edges":  {swimlane.Diagram{Edges: make([]flowchart.Edge, 5001)}, diagram.Edges},
	} {
		_, err := svg.Render(t.Context(), c.d, svg.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != c.want {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for %v", name, err, c.want)
		}
	}
}

func checkLanes(t *testing.T, s diagram.Scene, direction diagram.Direction, ids ...string) {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids {
		a, b := nodes[ids[max(0, i-1)]], nodes[id]
		if i == 0 {
			continue
		}
		if direction == diagram.Down {
			a, b = diagram.Rect{X: a.Y, Y: a.X, Width: a.Height, Height: a.Width}, diagram.Rect{X: b.Y, Y: b.X, Width: b.Height, Height: b.Width}
		}
		if a.X != b.X || a.Width != b.Width || a.Y+a.Height != b.Y {
			t.Errorf("the lanes %v do not lie beside each other at the same length: %v", ids, nodes)
		}
	}
}

func edgeCount(t *testing.T, s diagram.Scene) int {
	t.Helper()
	count := 0
	for _, l := range s.Lines {
		if l.Role != diagram.DividerLine {
			count++
		}
	}
	if len(s.Lines)-count != 1 {
		t.Errorf("want one lane heading divider, got %v", s.Lines)
	}
	return count
}

func TestHorizontalLaneHeadingsShareAColumn(t *testing.T) {
	for _, dir := range []string{"LR", "RL"} {
		s := image(t, read(t, strings.Replace(labelled, "LR", dir, 1)), 0)
		nodes := s.Nodes()
		sales, finance := nodes["sales"], nodes["finance"]
		divider := lineOf(t, s, "")
		if divider.Role != diagram.DividerLine || len(divider.Points) != 2 {
			t.Fatalf("want a straight divider, got %v", divider)
		}
		a, b := divider.Points[0], divider.Points[1]
		if a.X != b.X || a.Y != sales.Y || b.Y != finance.Y+finance.Height {
			t.Errorf("divider %v does not span %v and %v", divider, sales, finance)
		}
		for _, id := range []string{"sales", "finance"} {
			lane := nodes[id]
			if textsOf(s, id) == "" {
				t.Fatalf("missing %s heading", id)
			}
			for _, text := range s.Texts {
				if r := text.Rect; text.Owner == id && (r.X+r.Width >= a.X || r.Y != lane.Y+(lane.Height-r.Height)/2 || r.X != lane.X+(a.X-lane.X-r.Width)/2) {
					t.Errorf("%s heading at %v is not centered in the strip", id, r)
				}
			}
		}
		for _, id := range []string{"lead", "quote", "review", "approve"} {
			if nodes[id].X <= a.X {
				t.Errorf("%s enters heading column", id)
			}
		}
	}
}

func TestLabelOfALinkNamedLikeALaneStaysOutOfTheHeadings(t *testing.T) {
	s := image(t, read(t, "swimlane LR\n  subgraph sales\n    a\n  end\n  subgraph finance\n    b\n  end\n  a sales@-->|order| b\n"), 0)
	for _, text := range s.Texts {
		if text.Role == diagram.EdgeText && text.Rect.X > s.Nodes()["a"].X+s.Nodes()["a"].Width {
			return
		}
	}
	t.Errorf("the label does not stand after the first step: %v", s.Texts)
}

func TestLanesShareTheOrderOfTheSteps(t *testing.T) {
	s := image(t, read(t, support), 0)
	checkLanes(t, s, diagram.Right, "Customer", "Support", "Engineering")
	if !before(t, s, "request", "triage", "investigate", "fix", "answer", "receive") {
		t.Errorf("the steps are not in order: %v", s.Nodes())
	}
	if edgeCount(t, s) != 6 || textsOf(s, "triage->answer") != "Known issue" || textsOf(s, "triage->investigate") != "Needs code change" {
		t.Errorf("got the lines %v and the texts %v", s.Lines, s.Texts)
	}
	for _, b := range s.Boxes {
		if want := map[string]string{
			"request": "Customer", "receive": "Customer", "triage": "Support", "answer": "Support", "investigate": "Engineering", "fix": "Engineering",
		}[b.ID]; b.Parent != want {
			t.Errorf("%q is in %q, want %q", b.ID, b.Parent, want)
		}
	}
}

func TestIndependentInputPrecedesItsFirstUse(t *testing.T) {
	const body = `
subgraph Workshop
  check --> decide --> repair --> ship
end
subgraph Stock
  parts
end
parts -.-> ship
parts -.-> repair
`
	for _, direction := range []string{"LR", "RL", "TB", "BT"} {
		s := image(t, read(t, "swimlane "+direction+body), 0)
		nodes := s.Nodes()
		centre := func(id string) int {
			r := nodes[id]
			if direction == "LR" || direction == "RL" {
				return r.X + r.Width/2
			}
			return r.Y + r.Height/2
		}
		if centre("parts") != centre("decide") || centre("parts") == centre("check") {
			t.Errorf("%s: parts should align with the step before repair, got %v", direction, nodes)
		}
	}
}

func TestCycleLeadsBack(t *testing.T) {
	s := image(t, read(t, shapes), 0)
	nodes := s.Nodes()
	if edgeCount(t, s) != 5 || !before(t, s, "start", "task", "decision", "fix") || !before(t, s, "decision", "done") {
		t.Errorf("got the lines %v and the boxes %v", s.Lines, nodes)
	}
	if textsOf(s, "decision->done") != "Yes" || textsOf(s, "decision->fix") != "No" {
		t.Errorf("got the texts %v", s.Texts)
	}
	for _, b := range s.Boxes {
		if want, ok := map[string]diagram.Shape{"start": diagram.Stadium, "decision": diagram.Diamond, "done": diagram.Circle}[b.ID]; ok && b.Shape != want {
			t.Errorf("%q has the shape %v, want %v", b.ID, b.Shape, want)
		}
	}
	if back := lineOf(t, s, "fix->task"); back.Head != diagram.ArrowMarker || back.Points[0].X <= back.Points[len(back.Points)-1].X {
		t.Errorf("the line back is %v", back)
	}
}

func TestLinkFromAStepToItselfStaysInItsLane(t *testing.T) {
	for _, direction := range []string{"LR", "RL", "TB", "BT"} {
		s := image(t, read(t, "swimlane "+direction+"\nsubgraph a\nx\nend\nsubgraph b\ny\nend\nx --> y\nx -->|a longer text| x\n"), 0)
		lane := s.Nodes()["a"]
		for _, text := range s.Texts {
			if text.Owner == "x->x" && !holds(lane, text.Rect) {
				t.Errorf("%s: the text at %v is outside of its lane %v", direction, text.Rect, lane)
			}
		}
		for _, p := range lineOf(t, s, "x->x").Points {
			if !holds(lane, diagram.Rect{X: p.X - 1, Y: p.Y - 1, Width: 2, Height: 2}) {
				t.Errorf("%s: the line at %v is outside of its lane %v", direction, p, lane)
			}
		}
		if len(s.Defects) > 0 {
			t.Errorf("%s: got the defects %v", direction, s.Defects)
		}
	}
}

func TestLanesStandBesideEachOtherForAProcessThatLeadsDown(t *testing.T) {
	s := image(t, read(t, downward), 0)
	checkLanes(t, s, diagram.Down, "Intake", "Review", "Delivery")
	if !above(t, s, "collect", "validate", "review", "decide", "schedule", "complete") {
		t.Errorf("the steps are not in order: %v", s.Nodes())
	}
	if back := lineOf(t, s, "decide->collect"); textsOf(s, back.ID) != "No" || back.Points[0].Y <= back.Points[len(back.Points)-1].Y {
		t.Errorf("the line back is %v", back)
	}
}

func TestDirectionTurnsTheSteps(t *testing.T) {
	const body = "\nsubgraph a\nx\nend\nsubgraph b\ny\nend\nx --> y\n"
	for direction, inOrder := range map[string]func(diagram.Scene) bool{
		"LR": func(s diagram.Scene) bool { return before(t, s, "x", "y") && above(t, s, "a", "b") },
		"RL": func(s diagram.Scene) bool { return before(t, s, "y", "x") && above(t, s, "a", "b") },
		"TD": func(s diagram.Scene) bool { return above(t, s, "x", "y") && before(t, s, "a", "b") },
		"BT": func(s diagram.Scene) bool { return above(t, s, "y", "x") && before(t, s, "a", "b") },
	} {
		if s := image(t, read(t, "swimlane "+direction+body), 0); !inOrder(s) {
			t.Errorf("%s gives the boxes %v", direction, s.Nodes())
		}
	}
}

// process has a box in a box, an empty box, an empty lane, loose nodes, a cycle and edges at a box.
func process(direction diagram.Direction) swimlane.Diagram {
	return swimlane.Diagram{
		Title: "Process", Direction: direction,
		Lanes: []swimlane.Lane{
			{ID: "first", Label: "A lane with quite a long name", Nodes: []flowchart.Node{{ID: "x", Label: "Collect all of it"}, {ID: "y"}},
				Containers: []flowchart.Container{{ID: "box", Label: "Inner box", Nodes: []flowchart.Node{{ID: "r"}, {ID: "s"}}, Containers: []flowchart.Container{{ID: "void"}}}}},
			{ID: "spare", Label: "Spare"},
			{ID: "last", Nodes: []flowchart.Node{{ID: "z", Shape: flowchart.Diamond}}},
		},
		Nodes: []flowchart.Node{{ID: "loose"}, {ID: "alone", Label: "Alone"}},
		Edges: []flowchart.Edge{
			{From: "x", To: "y", Label: "goes on"}, {From: "y", To: "z"}, {From: "z", To: "box", Label: "again"}, {From: "z", To: "void"}, {From: "r", To: "s"},
			{From: "box", To: "x"}, {From: "z", To: "loose", Line: flowchart.Dotted},
		},
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]swimlane.Diagram{
		"support":    read(t, support),
		"oneLane":    read(t, oneLane),
		"labelled":   read(t, labelled),
		"shapes":     read(t, shapes),
		"edges":      read(t, edges),
		"accessible": read(t, accessible),
		"order":      read(t, order),
		"handoffs":   read(t, handoffs),
		"downward":   read(t, downward),
		"styled":     read(t, styled),
		"decisions":  read(t, decisions),
		"down":       process(diagram.Down), "up": process(diagram.Up), "right": process(diagram.Right), "left": process(diagram.Left), "empty": {Title: "Nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 300, 700} {
				s := image(t, d, width)
				if len(s.Defects) > 0 {
					t.Errorf("width %d: got the defects %v, want none", width, s.Defects)
				}
				checkInside(t, s)
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}

func checkInside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size, rects := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}, s.Nodes()
	for i, b := range s.Boxes {
		if !holds(size, b.Rect) || b.Parent != "" && !holds(rects[b.Parent], b.Rect) {
			t.Errorf("%q at %v is outside of the drawing %v or of its container %v", b.ID, b.Rect, s.Size, rects[b.Parent])
		}
		for _, o := range s.Boxes[i+1:] {
			if b.Parent == o.Parent && cover(b.Rect, o.Rect) {
				t.Errorf("%q at %v covers %q at %v", b.ID, b.Rect, o.ID, o.Rect)
			}
		}
	}
	for i, x := range s.Texts {
		if box, owned := rects[x.Owner]; !holds(size, x.Rect) || owned && !holds(box, x.Rect) {
			t.Errorf("%q at %v is outside of the drawing or of its box", x.Lines, x.Rect)
		}
		for _, o := range s.Texts[i+1:] {
			if cover(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
				t.Errorf("the line %q goes to %v, outside %v", l.ID, p, s.Size)
			}
		}
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	d := process(diagram.Right)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	narrow := rows(t, d, 95)
	for _, word := range []string{"Process", "quite", "Collect", "Inner box", "void", "Spare", "last", "loose", "Alone", "goes on", "again"} {
		for name, shown := range map[string]string{"SVG": string(page.Data), "terminal": rows(t, d, 0), "narrow terminal": narrow} {
			if !strings.Contains(shown, word) {
				t.Errorf("the %s does not show %q:\n%s", name, word, shown)
			}
		}
	}
	for line := range strings.SplitSeq(narrow, "\n") {
		if n := len([]rune(line)); n > 95 {
			t.Errorf("the row %q has %d columns, want at most 95", line, n)
		}
	}
}

func TestLanesInATerminalShareTheirBorder(t *testing.T) {
	want := strings.Join([]string{
		"┌──────────────────┐",
		"│ A                │",
		"│                  │",
		"│  ┌───┐           │",
		"│  │ x │           │",
		"│  └─┬─┘           │",
		"│    │             │",
		"├────┼─────────────┤",
		"│ B  │             │",
		"│    │             │",
		"│    │      ┌───┐  │",
		"│    └─────▶│ y │  │",
		"│           └───┘  │",
		"│                  │",
		"└──────────────────┘",
	}, "\n")
	if got := rows(t, read(t, "swimlane LR\nsubgraph A\nx\nend\nsubgraph B\ny\nend\nx --> y\n"), 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, process(diagram.Right), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestDiagramIsDrawnConcurrently(t *testing.T) {
	d := process(diagram.Right)
	want := rows(t, d, 0)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
			if err != nil || strings.Join(drawn.Lines, "\n") != want {
				t.Errorf("a concurrent drawing differs, with error %v", err)
			}
		})
	}
	all.Wait()
}

package eventmodel_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/eventmodel"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) eventmodel.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(eventmodel.Diagram)
	if !ok {
		t.Fatalf("got a %T, want an event model", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d eventmodel.Diagram) diagram.Scene {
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

func rows(t *testing.T, d diagram.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// checkPlaces refuses a scene with something outside its size or a text on another one.
func checkPlaces(t *testing.T, s diagram.Scene) {
	t.Helper()
	inside := func(what string, r diagram.Rect) {
		if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
			t.Errorf("%s at %v is outside %v", what, r, s.Size)
		}
	}
	for _, b := range s.Boxes {
		inside(b.ID, b.Rect)
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			inside("line "+l.ID, diagram.Rect{X: p.X, Y: p.Y})
		}
	}
	for i, x := range s.Texts {
		inside(strings.Join(x.Lines, " "), x.Rect)
		for _, y := range s.Texts[i+1:] {
			if overlap(x.Rect, y.Rect) {
				t.Errorf("%q at %v covers %q at %v", x.Lines, x.Rect, y.Lines, y.Rect)
			}
		}
	}
}

func frame(id string, kind eventmodel.Kind, name string, sources ...string) eventmodel.Frame {
	return eventmodel.Frame{ID: id, Kind: kind, Name: name, Sources: sources}
}

func in(namespace string, f eventmodel.Frame) eventmodel.Frame {
	f.Namespace = namespace
	return f
}

func with(f eventmodel.Frame, data ...string) eventmodel.Frame {
	f.Data = data
	return f
}

var (
	cart  = frame("01", eventmodel.UI, "CartUI")
	add   = frame("02", eventmodel.Command, "AddItem", "01")
	added = frame("03", eventmodel.Event, "ItemAdded", "02")
)

const inventory = `eventmodeling

tf 01 ui CartUI
tf 02 cmd AddItem
tf 03 evt ItemAdded

rf 04 evt External.InventoryChanged
tf 05 pcr InventoryProcessor
tf 06 cmd ChangeInventory
tf 07 evt Cart.InventoryChanged
`

func TestTextBecomesAnEventModel(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want eventmodel.Diagram
	}{
		"compact":             {"eventmodeling\n\ntf 01 ui CartUI\ntf 02 cmd AddItem\ntf 03 evt ItemAdded\n", eventmodel.Diagram{Frames: []eventmodel.Frame{cart, add, added}}},
		"relaxed":             {"eventmodeling\ntimeframe 01 ui CartUI\ntimeframe 02 command AddItem\ntimeframe 03 event ItemAdded", eventmodel.Diagram{Frames: []eventmodel.Frame{cart, add, added}}},
		"without line breaks": {"eventmodeling tf 01 ui CartUI tf 02 /* a */ cmd AddItem // b\r\n tf 03\r\n evt %% c\r\n ItemAdded", eventmodel.Diagram{Frames: []eventmodel.Frame{cart, add, added}}},
		"new flow": {inventory, eventmodel.Diagram{Frames: []eventmodel.Frame{
			cart, add, added,
			in("External", frame("04", eventmodel.Event, "InventoryChanged")),
			frame("05", eventmodel.Processor, "InventoryProcessor", "04"),
			frame("06", eventmodel.Command, "ChangeInventory", "05"),
			in("Cart", frame("07", eventmodel.Event, "InventoryChanged", "06")),
		}}},
		"several sources": {"eventmodeling\nrf 02 evt A\nresetframe 03 evt B\ntf 01 rmo C ->> 02 ->> 03 ->> 02", eventmodel.Diagram{Frames: []eventmodel.Frame{
			frame("02", eventmodel.Event, "A"), frame("03", eventmodel.Event, "B"), frame("01", eventmodel.ReadModel, "C", "02", "03"),
		}}},
		"source of a new flow": {"eventmodeling\ntf 1 evt A\ntf 01 ui B\nrf 001 readmodel C ->> 1", eventmodel.Diagram{Frames: []eventmodel.Frame{
			frame("1", eventmodel.Event, "A"), frame("01", eventmodel.UI, "B", "1"), frame("001", eventmodel.ReadModel, "C", "1"),
		}}},
		"nearest frame in another lane": {"eventmodeling\ntf 1 evt A\ntf 2 evt B\nrf 3 cmd C\ntf 4 rmo D\ntf 5 cmd N.E", eventmodel.Diagram{Frames: []eventmodel.Frame{
			frame("1", eventmodel.Event, "A"), frame("2", eventmodel.Event, "B"), frame("3", eventmodel.Command, "C"),
			frame("4", eventmodel.ReadModel, "D", "2"), in("N", frame("5", eventmodel.Command, "E", "4")),
		}}},
		"data in the line": {"eventmodeling\nrf 1 ui A { a: {b} }\nrf 2 ui B `json`{ \"a\": #35;1 }\nrf 3 ui C \"x\"y\"\nrf 4 ui D 'z'\nrf 5 ui E {}", eventmodel.Diagram{Frames: []eventmodel.Frame{
			with(frame("1", eventmodel.UI, "A"), "a: {b}"), with(frame("2", eventmodel.UI, "B"), "\"a\": #1"),
			with(frame("3", eventmodel.UI, "C"), "x\"y"), with(frame("4", eventmodel.UI, "D"), "z"), with(frame("5", eventmodel.UI, "E")),
		}}},
		"data in blocks": {"eventmodeling\nrf 1 ui A [[one]] { lost }\nrf 2 ui B [[ two ]]\ndata one {\n\n    a {\n\t  b\n    }\n\n%% c\n}\ndata two `md`{\r\n  x\r\n\r\n  y\r\n}\r\ndata three {\n}", eventmodel.Diagram{Frames: []eventmodel.Frame{
			with(frame("1", eventmodel.UI, "A"), "    a {", "      b", "    }", "", "%% c"), with(frame("2", eventmodel.UI, "B"), "x", "", "y"),
		}}},
		"titles": {"---\ntitle: Front\nconfig:\n  layout: swimlane\n  eventmodeling:\n    padding: 30\n    rowHeight: 9\n---\neventmodeling title My cart %% note\n%%{init: {}}%%\naccTitle: Cart\ntf 1 ui A { b } accDescr {\n  two\n  lines\n}\nrf 2 ui B", eventmodel.Diagram{
			Title: "My cart", Accessible: diagram.Accessible{Title: "Cart", Description: "two\nlines"},
			Frames: []eventmodel.Frame{with(frame("1", eventmodel.UI, "A"), "b"), frame("2", eventmodel.UI, "B")},
		}},
		"no frames": {"eventmodeling", eventmodel.Diagram{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestTextIsRefusedWhereItIsWrong(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want mermaid.Error
	}{
		"repeated number":         {"eventmodeling\ntf 01 ui A\nrf 01 ui B", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 4, Text: "01 ui B"}},
		"long number":             {"eventmodeling\ntf 0123 ui A", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 7, Text: "3 ui A"}},
		"unknown source":          {"eventmodeling\ntf 01 ui A ->> 1", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 16, Text: "1"}},
		"later source":            {"eventmodeling\ntf 01 ui A ->> 02\ntf 02 ui B", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 16, Text: "02"}},
		"frame as its own source": {"eventmodeling\ntf 01 ui A ->> 01", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 16, Text: "01"}},
		"unknown kind":            {"eventmodeling\ntf 01 view A", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 7, Text: "view A"}},
		"missing name":            {"eventmodeling\ntf 01 ui", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 9}},
		"name of three parts":     {"eventmodeling\ntf 01 ui a.b.c", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 10, Text: "a.b.c"}},
		"unknown data":            {"eventmodeling\ntf 01 ui A [[b]]", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 14, Text: "b]]"}},
		"open reference":          {"eventmodeling\ntf 01 ui A [[b]", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 15, Text: "]"}},
		"repeated data":           {"eventmodeling\ndata a {\n}\ndata a {\n}", mermaid.Error{Reason: mermaid.Syntax, Line: 4, Column: 6, Text: "a {"}},
		"unknown type":            {"eventmodeling\ntf 01 ui A `xml`{ b }", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 12, Text: "`xml`{ b }"}},
		"type without data":       {"eventmodeling\ntf 01 ui A `json`\ntf 02 ui B", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 1, Text: "tf 02 ui B"}},
		"open data in the line":   {"eventmodeling\ntf 01 ui A { b", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 12, Text: "{ b"}},
		"open block":              {"eventmodeling\ndata a {\n b: 1\n  }", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 8, Text: "{"}},
		"open comment":            {"eventmodeling\n/* a", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "/* a"}},
		"unknown statement":       {"eventmodeling\ntf01 ui A", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "tf01 ui A"}},
		"entity":                  {"eventmodeling\n  entity Cart.Item", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 3, Text: "entity Cart.Item"}},
		"note":                    {"eventmodeling\ntf 01 ui A\nnote 01 {\nb\n}", mermaid.Error{Reason: mermaid.Unsupported, Line: 3, Column: 1, Text: "note 01 {"}},
		"specification":           {"eventmodeling\ngwt 01 given evt A then evt B", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 1, Text: "gwt 01 given evt A then evt B"}},
		"directive after text":    {"eventmodeling\ntf 01 ui A %%{init: {}}%%", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 12, Text: "%%{init: {}}%%"}},
		"unknown setting":         {"---\nconfig:\n  eventmodeling:\n    lanes: 2\n---\neventmodeling", mermaid.Error{Reason: mermaid.Unsupported, Line: 4, Column: 5, Text: "lanes: 2"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			if got, ok := errors.AsType[*mermaid.Error](err); !ok || *got != c.want {
				t.Errorf("got %v, want %v", err, &c.want)
			}
		})
	}
}

func TestInferredRelationsCountAsEdges(t *testing.T) {
	_, err := mermaid.Parse(inventory, mermaid.Options{MaxEdges: 4})
	if want := (&diagram.LimitError{Quantity: diagram.Edges, Got: 5, Max: 4}); err == nil || err.Error() != want.Error() {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestTerminalDrawsLanesAndRelations(t *testing.T) {
	want := strings.Join([]string{
		"                    ╭────────╮",
		"UI/Automation       │   UI   │",
		"                    │ CartUI │",
		"                    ╰───┬────╯",
		"                        └────────────┐",
		"                                     ▼",
		"                                ╭─────────╮",
		"Command/Read Model              │ Command │",
		"                                │ AddItem │",
		"                                ╰────┬────╯",
		"                                     └─────────────┐",
		"                                                   ▼",
		"                                             ╭───────────╮",
		"Events                                       │   Event   │",
		"                                             │ ItemAdded │",
		"                                             ╰───────────╯",
	}, "\n")
	if got := rows(t, eventmodel.Diagram{Frames: []eventmodel.Frame{cart, add, added}}, 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func box(t *testing.T, s diagram.Scene, id string) diagram.Rect {
	t.Helper()
	i := slices.IndexFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == id })
	if i < 0 {
		t.Fatalf("frame %s is not drawn", id)
	}
	return s.Boxes[i].Rect
}

func TestLanesStandInTheOrderOfTheirBands(t *testing.T) {
	s := image(t, read(t, "eventmodeling\nrf 1 evt B.X\nrf 2 evt A.X\nrf 3 evt X\nrf 4 cmd B.X\nrf 5 rmo B.X\nrf 6 pcr X\nrf 7 ui X"))
	var headers []string
	for _, x := range s.Texts {
		if x.Owner == "" {
			headers = append(headers, x.Lines[0])
		}
	}
	if want := []string{"UI/Automation", "Command/Read Model: B", "Events", "Events: B", "Events: A"}; !slices.Equal(headers, want) {
		t.Errorf("got the lanes %q, want %q", headers, want)
	}
	var lanes []diagram.Rect
	for _, b := range s.Boxes {
		if b.Shape == diagram.Container {
			lanes = append(lanes, b.Rect)
		}
	}
	if len(lanes) != 5 {
		t.Fatalf("got %d lanes, want 5", len(lanes))
	}
	for i, ids := range [][]string{{"6", "7"}, {"4", "5"}, {"3"}, {"1"}, {"2"}} {
		for _, id := range ids {
			if lane, f := lanes[i], box(t, s, id); f.Y < lane.Y || f.Y+f.Height > lane.Y+lane.Height {
				t.Errorf("frame %s at %v is not in lane %d at %v", id, f, i, lane)
			}
		}
	}
}

func crowded() eventmodel.Diagram {
	d := eventmodel.Diagram{Title: "A model of words"}
	kinds := []eventmodel.Kind{eventmodel.UI, eventmodel.Command, eventmodel.Event, eventmodel.ReadModel, eventmodel.Processor}
	for i := range 24 {
		f := eventmodel.Frame{ID: strconv.Itoa(i), Kind: kinds[i*7%5], Name: "Name" + strconv.Itoa(i)}
		if i%3 == 0 {
			f.Namespace = "Space" + strconv.Itoa(i%2)
		}
		if i%4 == 0 {
			f.Data = []string{"some words", "    that go/on", ""}
		}
		for _, back := range []int{1, 2, 5, 11} {
			if i >= back && (i+back)%3 != 0 {
				f.Sources = append(f.Sources, strconv.Itoa(i-back))
			}
		}
		d.Frames = append(d.Frames, f)
	}
	return d
}

func TestTimeRunsFromLeftToRight(t *testing.T) {
	s, d := image(t, crowded()), crowded()
	for i, f := range d.Frames[1:] {
		if before, r := box(t, s, d.Frames[i].ID), box(t, s, f.ID); r.X < before.X+before.Width {
			t.Errorf("frame %s at %v is not right of the one before it at %v", f.ID, r, before)
		}
	}
}

func TestRelationsRunFreely(t *testing.T) {
	d := crowded()
	s := image(t, d)
	wanted := 0
	for _, f := range d.Frames {
		wanted += len(f.Sources)
	}
	if len(s.Lines) != wanted {
		t.Fatalf("got %d relations, want %d", len(s.Lines), wanted)
	}
	type level struct {
		line       diagram.Line
		start, end int
	}
	levels := map[int][]level{}
	for _, l := range s.Lines {
		from, to := box(t, s, l.From), box(t, s, l.To)
		start, end := l.Points[0], l.Points[len(l.Points)-1]
		if start.X <= from.X || start.X >= from.X+from.Width || start.Y != from.Y && start.Y != from.Y+from.Height {
			t.Errorf("%s starts at %v, away from %v", l.ID, start, from)
		}
		if end.X <= to.X || end.X >= to.X+to.Width || end.Y != to.Y && end.Y != to.Y+to.Height || l.Head != diagram.ArrowMarker {
			t.Errorf("%s ends at %v, away from %v, with the marker %v", l.ID, end, to, l.Head)
		}
		for i, p := range l.Points[1:] {
			q := l.Points[i]
			r := diagram.Rect{X: min(p.X, q.X), Y: min(p.Y, q.Y), Width: max(p.X, q.X) - min(p.X, q.X), Height: max(p.Y, q.Y) - min(p.Y, q.Y)}
			for _, b := range s.Boxes {
				if b.Shape != diagram.Container && crosses(r, b.Rect) {
					t.Errorf("%s crosses frame %s", l.ID, b.ID)
				}
			}
			if r.Height == 0 {
				levels[r.Y] = append(levels[r.Y], level{l, r.X, r.X + r.Width})
			}
		}
	}
	for _, same := range levels {
		for i, a := range same {
			for _, b := range same[i+1:] {
				if a.line.To != b.line.To && a.start <= b.end && b.start <= a.end {
					t.Errorf("%s and %s share a part of their way", a.line.ID, b.line.ID)
				}
			}
		}
	}
}

// crosses reports whether a straight line has a part inside a box, and not only on its border.
func crosses(line, b diagram.Rect) bool {
	return line.X < b.X+b.Width && line.X+line.Width > b.X && line.Y < b.Y+b.Height && line.Y+line.Height > b.Y
}

func TestIncomingAndOutgoingRelationsHaveTheirOwnPlaces(t *testing.T) {
	s := image(t, read(t, inventory))
	places := map[string][]diagram.Point{}
	for _, l := range s.Lines {
		places[l.ID] = l.Points
	}
	in, out := places["04->05"][3], places["05->06"][0]
	if in.Y != out.Y || out.X-in.X < 2 {
		t.Errorf("the relations of frame 05 meet it at %v and %v", in, out)
	}
}

func TestEveryTextIsDrawnInItsPlace(t *testing.T) {
	d := crowded()
	checkPlaces(t, image(t, d))
	words := strings.Fields("A model of words UI Processor Command Event Read Model Events: Space0 Space1 some that Name0 Name23")
	for _, width := range []int{0, 20, 200, 500} {
		got := rows(t, d, width)
		for _, word := range words {
			if !strings.Contains(got, word) {
				t.Errorf("width %d: %q is not drawn in\n%s", width, word, got)
			}
		}
	}
	document, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range append(words[4:7], ">Command/Read Model<", ">Events: Space0<", ">some words<", ">that go/on<", ">Name0<", ">Name23<", `data-id="21-&gt;23"`) {
		if !strings.Contains(string(document.Data), part) {
			t.Errorf("%s is not in the document", part)
		}
	}
}

func TestDataWrapsToTheWidth(t *testing.T) {
	d := read(t, "eventmodeling\ntf 1 ui A\ntf 2 cmd B { some words that do not fit }")
	got := rows(t, d, 50)
	for line := range strings.SplitSeq(got, "\n") {
		if len([]rune(line)) > 50 {
			t.Errorf("%q is wider than 50", line)
		}
	}
	for _, word := range []string{"some", "words", "that", "do", "not", "fit"} {
		if !strings.Contains(got, word) {
			t.Errorf("%q is not drawn in\n%s", word, got)
		}
	}
}

func TestModelWithoutWordsToWrapIsDrawnWiderThanTheWidth(t *testing.T) {
	d := read(t, inventory)
	if got, want := rows(t, d, 80), rows(t, d, 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestValueThatIsNoEventModelIsRefused(t *testing.T) {
	many := make([]eventmodel.Frame, 5001)
	for i := range many {
		many[i] = frame(strconv.Itoa(i), eventmodel.UI, "A")
	}
	invalid := func(id, reason string) error { return &diagram.InvalidError{ID: id, Reason: reason} }
	for name, c := range map[string]struct {
		frames []eventmodel.Frame
		want   error
	}{
		"no ID":           {[]eventmodel.Frame{cart, frame("", eventmodel.UI, "A")}, invalid("frame 2", "a frame has an ID")},
		"repeated ID":     {[]eventmodel.Frame{cart, cart}, invalid("01", "two frames have this ID")},
		"no name":         {[]eventmodel.Frame{frame("a", eventmodel.UI, "")}, invalid("a", "a frame has a name")},
		"no kind":         {[]eventmodel.Frame{frame("a", 0, "A")}, invalid("a", "eventmodel.Kind has no value 0")},
		"unknown kind":    {[]eventmodel.Frame{frame("a", 6, "A")}, invalid("a", "eventmodel.Kind has no value 6")},
		"later source":    {[]eventmodel.Frame{add, cart}, invalid("02", `the source "01" is not an earlier frame`)},
		"own source":      {[]eventmodel.Frame{frame("a", eventmodel.UI, "A", "a")}, invalid("a", `the source "a" is not an earlier frame`)},
		"repeated source": {[]eventmodel.Frame{cart, frame("a", eventmodel.UI, "A", "01", "01")}, invalid("a", `the source "01" is there twice`)},
		"too many frames": {many, &diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
		"too much data":   {[]eventmodel.Frame{with(cart, make([]string, 5000)...)}, &diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := svg.Render(t.Context(), eventmodel.Diagram{Frames: c.frames}, svg.Options{}); err == nil || err.Error() != c.want.Error() {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestMostRelationsAreAnOption(t *testing.T) {
	d := eventmodel.Diagram{Frames: []eventmodel.Frame{cart, add, added}}
	_, err := svg.Render(t.Context(), d, svg.Options{Layout: diagram.Options{MaxEdges: 1}})
	if want := (&diagram.LimitError{Quantity: diagram.Edges, Got: 2, Max: 1}); err == nil || err.Error() != want.Error() {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestArrangingStopsWithItsContext(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	m := outline.Medium(face)
	measure := m.Measure
	m.MaxWidth = 10
	m.Measure = func(text string, role diagram.TextRole) diagram.Size {
		cancel()
		return measure(text, role)
	}
	if _, err := crowded().Arrange(ctx, m, diagram.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}

func TestSecondDrawingIsTheSame(t *testing.T) {
	if first, second := image(t, crowded()), image(t, crowded()); !reflect.DeepEqual(first, second) {
		t.Error("the second scene differs from the first")
	}
}

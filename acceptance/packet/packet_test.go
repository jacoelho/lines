package packet_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/packet"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const tcp = `packet
0-15: "Source Port"
16-31: "Destination Port"
32-63: "Sequence Number"
64-95: "Acknowledgment Number"
96-99: "Data Offset"
100-105: "Reserved"
106: "URG"
107: "ACK"
108: "PSH"
109: "RST"
110: "SYN"
111: "FIN"
112-127: "Window"
128-143: "Checksum"
144-159: "Urgent Pointer"
160-191: "(Options and Padding)"
192-255: "Data (variable length)"
`

const register = "packet\n0-7: \"DATA\"\n8-11: \"TYPE\"\n12: \"EN\"\n13-15: \"RESERVED\"\n"

func settings(lines string) string { return "---\nconfig:\n  packet:\n" + lines + "---\n" }

func read(t *testing.T, text string) packet.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(packet.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a packet", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d packet.Diagram) diagram.Scene {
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

// textsBy returns the texts of one role, row by row and from left to right.
func textsBy(s diagram.Scene, role diagram.TextRole) []string {
	var found []diagram.Text
	for _, x := range s.Texts {
		if x.Role == role {
			found = append(found, x)
		}
	}
	middle := func(x diagram.Text) int { return x.Rect.Y + x.Rect.Height/2 }
	slices.SortStableFunc(found, func(a, b diagram.Text) int {
		if d := middle(a) - middle(b); max(d, -d) > 2 {
			return d
		}
		return a.Rect.X - b.Rect.X
	})
	var all []string
	for _, x := range found {
		all = append(all, strings.Join(x.Lines, " "))
	}
	return all
}

func TestTextBecomesAPacket(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want packet.Diagram
	}{
		"ranges, single bits and counts": {"packet\ntitle UDP Packet\n+16: \"Source Port\"\n16 - 30 : 'Length'\n31:\"Flag\"\n +8 : \"\"", packet.Diagram{
			Title: "UDP Packet", Fields: []packet.Field{{Label: "Source Port", Bits: 16}, {Label: "Length", Bits: 15}, {Label: "Flag", Bits: 1}, {Label: "", Bits: 8}},
		}},
		"comments and percent signs": {"packet-beta %% a\n%% b\n0: \"5%% \\\"up\\\"\" %% c\n+1: 'it\\'s' %% 'd'\n", packet.Diagram{Fields: []packet.Field{{Label: `5%% "up"`, Bits: 1}, {Label: "it's", Bits: 1}}}},
		"codes and breaks":           {"packet\n0: \"a<br>b #35;\"\n", packet.Diagram{Fields: []packet.Field{{Label: "a\nb #", Bits: 1}}}},
		"for people who do not see it": {"packet\naccTitle: Header\naccDescr {\n  Two\n  lines\n}\n0: \"a\"\n", packet.Diagram{
			Accessible: diagram.Accessible{Title: "Header", Description: "Two\nlines"}, Fields: []packet.Field{{Label: "a", Bits: 1}},
		}},
		"settings": {settings("    bitsPerRow: 16\n    bitOrder: descending\n    showBits: false\n    rowHeight: 40\n    bitWidth: 10\n    paddingX: 1\n    paddingY: 2\n") + register, packet.Diagram{
			BitsPerRow: 16, Order: packet.Descending, Numbers: packet.NumbersHidden,
			Fields: []packet.Field{{Label: "DATA", Bits: 8}, {Label: "TYPE", Bits: 4}, {Label: "EN", Bits: 1}, {Label: "RESERVED", Bits: 3}},
		}},
		"title of the front matter": {"---\ntitle: Front\n---\npacket", packet.Diagram{Title: "Front"}},
		"title in the text wins":    {"---\ntitle: Front\n---\npacket\ntitle Text", packet.Diagram{Title: "Text"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTextIsRefusedWhereItIsWrong(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want mermaid.Error
	}{
		"first bit is not 0":    {"packet\n1-2: \"a\"", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 1, Text: `1-2: "a"`}},
		"gap":                   {"packet\n0-15: \"a\"\n  17-31: \"b\"", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 3, Text: `17-31: "b"`}},
		"overlap":               {"packet\n+16: \"a\"\n15: \"b\"", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 1, Text: `15: "b"`}},
		"end before start":      {"packet\n+8: \"a\"\n8-7: \"b\"", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 3, Text: `7: "b"`}},
		"no bits":               {"packet\n+0: \"a\"", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 1, Text: `+0: "a"`}},
		"zero before a number":  {"packet\n+01: \"a\"", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 2, Text: `01: "a"`}},
		"label without quotes":  {"packet\n0-7: a", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 6, Text: "a"}},
		"no label":              {"packet\n0-7", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 4}},
		"text after the label":  {"packet\n0-7: \"a\" b", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 10, Text: "b"}},
		"other statement":       {"packet\n... More ...", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "... More ..."}},
		"more bits than a file": {"packet\n+99999999999999999999: \"a\"", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 2, Text: `99999999999999999999: "a"`}},
		"no bits in a row":      {settings("    bitsPerRow: 0\n") + "packet", mermaid.Error{Reason: mermaid.Unsupported, Line: 4, Column: 5, Text: "bitsPerRow: 0"}},
		"unknown order":         {settings("    bitOrder: Descending\n") + "packet", mermaid.Error{Reason: mermaid.Unsupported, Line: 4, Column: 5, Text: "bitOrder: Descending"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			if got, ok := errors.AsType[*mermaid.Error](err); !ok || *got != c.want {
				t.Errorf("got %v, want %v", err, &c.want)
			}
		})
	}
}

func TestRowsHoldTheBitsOfThePacket(t *testing.T) {
	s := image(t, read(t, tcp))
	if len(s.Boxes) != 8 {
		t.Errorf("got %d rows, want 8 of 32 bits", len(s.Boxes))
	}
	numbers := strings.Fields("0 15 16 31 32 63 64 95 96 99 100 105 106 107 108 109 110 111 112 127 128 143 144 159 160 191 192 223 224 255")
	if got := textsBy(s, diagram.MutedText); !slices.Equal(got, numbers) {
		t.Errorf("got the bits %q, want %q", got, numbers)
	}
	labels := []string{
		"Source Port", "Destination Port", "Sequence Number", "Acknowledgment Number",
		"Data Offset", "Reserved", "URG", "ACK", "PSH", "RST", "SYN", "FIN", "Window",
		"Checksum", "Urgent Pointer", "(Options and Padding)", "Data (variable length)", "Data (variable length)",
	}
	if got := textsBy(s, diagram.LabelText); !slices.Equal(got, labels) {
		t.Errorf("got the labels %q, want %q", got, labels)
	}
}

func TestEqualBitsStandBelowEachOther(t *testing.T) {
	s := image(t, read(t, tcp))
	at := map[int][]int{}
	for _, l := range s.Lines {
		at[l.Points[0].Y] = append(at[l.Points[0].Y], l.Points[0].X)
	}
	ports, flags, checksum := at[s.Boxes[0].Rect.Y], at[s.Boxes[3].Rect.Y], at[s.Boxes[4].Rect.Y]
	if len(ports) != 1 || len(flags) != 8 || len(checksum) != 1 {
		t.Fatalf("got the dividers %v, %v and %v, want 1, 8 and 1", ports, flags, checksum)
	}
	if ports[0] != checksum[0] || ports[0] != flags[7] {
		t.Errorf("bit 16 of the rows starts at %d, %d and %d", ports[0], flags[7], checksum[0])
	}
	for i, b := range s.Boxes[1:] {
		if b.Rect.X != s.Boxes[0].Rect.X || b.Rect.Width != s.Boxes[0].Rect.Width || overlap(b.Rect, s.Boxes[i].Rect) {
			t.Errorf("row %d at %v does not stand below the first at %v", i+2, b.Rect, s.Boxes[0].Rect)
		}
	}
}

func TestDescendingRowsStartWithTheirHighestBit(t *testing.T) {
	d := read(t, settings("    bitOrder: descending\n    bitsPerRow: 16\n")+register+"+4: \"NEXT\"\n")
	s := image(t, d)
	if got, want := textsBy(s, diagram.MutedText), strings.Fields("15 13 12 11 8 7 0 19 16"); !slices.Equal(got, want) {
		t.Errorf("got the bits %q, want %q", got, want)
	}
	if got, want := textsBy(s, diagram.LabelText), strings.Fields("RESERVED EN TYPE DATA NEXT"); !slices.Equal(got, want) {
		t.Errorf("got the labels %q, want %q", got, want)
	}
	full, last := s.Boxes[0].Rect, s.Boxes[1].Rect
	if last.X+last.Width != full.X+full.Width || last.Width >= full.Width {
		t.Errorf("the last row at %v does not end where the full one at %v does", last, full)
	}
}

func TestTerminalJoinsTheFields(t *testing.T) {
	want := strings.Join([]string{
		" 15      13  12  11    8 7             0",
		"┌──────────┬────┬───────┬───────────────┐",
		"│ RESERVED │ EN │ TYPE  │     DATA      │",
		"└──────────┴────┴───────┴───────────────┘",
	}, "\n")
	if got := rows(t, read(t, settings("    bitOrder: descending\n    bitsPerRow: 16\n")+register), 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestHiddenNumbersAreNotDrawn(t *testing.T) {
	d := read(t, settings("    showBits: false\n")+tcp)
	if got := textsBy(image(t, d), diagram.MutedText); len(got) > 0 {
		t.Errorf("got the bits %q, want none", got)
	}
	if got := rows(t, d, 0); strings.ContainsAny(got, "0123456789") {
		t.Errorf("got a number in\n%s", got)
	}
}

func TestEveryTextIsDrawnInItsPlace(t *testing.T) {
	long := "packet\ntitle A title of several words\n+1: \"A flag with a very long description\"\n+2: \"supercalifragilistic\"\n+90: \"first<br>second\"\n+1: \"end\"\n"
	for _, order := range []packet.Order{packet.Ascending, packet.Descending} {
		for _, perRow := range []int{1, 5, 8, 32, packet.MaxBitsPerRow} {
			d := read(t, long)
			d.Order, d.BitsPerRow = order, perRow
			checkPlaces(t, image(t, d))
			for _, width := range []int{0, 40, 100} {
				got := strings.Fields(rows(t, d, width))
				for word := range strings.FieldsSeq("A title of several words flag with very long description supercalifragilistic first second end 0 1 2 93") {
					if !slices.Contains(got, word) {
						t.Errorf("%d bits per row, width %d: %q is not drawn", perRow, width, word)
					}
				}
			}
		}
	}
}

func TestPacketFitsTheWidthWhereItsWordsDo(t *testing.T) {
	d := read(t, tcp)
	for _, width := range []int{72, 80, 100} {
		for line := range strings.SplitSeq(rows(t, d, width), "\n") {
			if n := len([]rune(line)); n > width {
				t.Errorf("width %d: %q has %d cells", width, line, n)
			}
		}
	}
}

func TestValueThatIsNoPacketIsRefused(t *testing.T) {
	one := []packet.Field{{Label: "a", Bits: 1}}
	for name, c := range map[string]struct {
		d  packet.Diagram
		id string
	}{
		"field without bits":      {packet.Diagram{Fields: []packet.Field{{Label: "a", Bits: 1}, {Label: "b", Bits: 0}}}, "b"},
		"field without a label":   {packet.Diagram{Fields: []packet.Field{{Label: "a", Bits: 1}, {Label: "", Bits: math.MinInt}}}, "field 2"},
		"negative bits per row":   {packet.Diagram{Fields: one, BitsPerRow: -1}, ""},
		"too many bits per row":   {packet.Diagram{Fields: one, BitsPerRow: math.MaxInt}, ""},
		"unknown order":           {packet.Diagram{Fields: one, Order: 7}, ""},
		"unknown kind of numbers": {packet.Diagram{Fields: one, Numbers: -1}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if got, ok := errors.AsType[*diagram.InvalidError](err); !ok || got.ID != c.id {
				t.Errorf("got %v, want an error about %q", err, c.id)
			}
		})
	}
}

func TestLargePacketIsRefusedBeforeItIsDrawn(t *testing.T) {
	for name, d := range map[string]packet.Diagram{
		"one field":             {Fields: []packet.Field{{Label: "x", Bits: math.MaxInt}}},
		"one bit in a row":      {BitsPerRow: 1, Fields: []packet.Field{{Label: "a", Bits: 1}, {Label: "x", Bits: math.MaxInt}}},
		"fields that add up":    {Fields: []packet.Field{{Label: "a", Bits: 5000 * 32}, {Label: "b", Bits: 1}}},
		"text with a big count": read(t, "packet\n+1000000000: \"x\""),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if got, ok := errors.AsType[*diagram.LimitError](err); !ok || got.Quantity != diagram.Elements || got.Max != 5000 {
				t.Errorf("got %v, want the limit of 5000 elements", err)
			}
		})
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
	m.Measure = func(text string, role diagram.TextRole) diagram.Size {
		cancel()
		return measure(text, role)
	}
	if _, err := read(t, tcp).Arrange(ctx, m, diagram.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}

func TestSecondDrawingIsTheSame(t *testing.T) {
	d := read(t, tcp)
	if first, second := image(t, d), image(t, d); !reflect.DeepEqual(first, second) {
		t.Error("the second scene differs from the first")
	}
}

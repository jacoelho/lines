package refusal_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
)

func refuse(t *testing.T, text string, o mermaid.Options) *mermaid.Error {
	t.Helper()
	_, err := mermaid.Parse(text, o)
	var refused *mermaid.Error
	if !errors.As(err, &refused) {
		t.Fatalf("got error %v, want a *mermaid.Error", err)
	}
	return refused
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for _, c := range []struct {
		name, text string
		reason     mermaid.Reason
		line       int
		column     int    // 0 when no entry states it
		whole      string // the expected Text
		start      string // the expected start of Text
	}{
		{
			name:   "click",
			text:   "flowchart LR\nuser --> api\napi --> db\napi --> cache\ndb --> log\ncache --> log\nclick api callback \"Open\"\nlog --> disk\n",
			reason: mermaid.Unsupported, line: 7, whole: `click api callback "Open"`,
		},
		{
			name:   "open bracket",
			text:   "flowchart LR\nuser --> api\napi --> [db\n",
			reason: mermaid.Syntax, line: 3, column: 9, start: "[",
		},
		{
			name:   "open bracket after wide characters",
			text:   "flowchart LR\nuser --> api\n    数据 --> [db\n",
			reason: mermaid.Syntax, line: 3, column: 12, start: "[",
		},
		{
			name:   "zenuml",
			text:   "zenuml\n  title Plan\n",
			reason: mermaid.Unsupported, line: 1, whole: "zenuml",
		},
		{
			name:   "unknown setting in init",
			text:   "%%{init: {\"flavour\": \"dark\"}}%%\nflowchart LR\napi --> db\n",
			reason: mermaid.Unsupported, line: 1,
		},
		{
			name:   "mirrorActors outside sequence",
			text:   "%%{init: {\"mirrorActors\": false}}%%\nflowchart LR\napi --> db\n",
			reason: mermaid.Unsupported, line: 1,
		},
		{
			name:   "unknown setting in front matter",
			text:   "---\ntitle: Orders\nconfig:\n  flavour: dark\n---\nflowchart LR\napi --> db\n",
			reason: mermaid.Unsupported, line: 4,
		},
		{
			name:   "unknown setting under sequence",
			text:   "---\nconfig:\n  sequence:\n    flavour: true\n---\nsequenceDiagram\nBob->>Alice: Hi\n",
			reason: mermaid.Unsupported, line: 4,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := refuse(t, c.text, mermaid.Options{})
			if got.Reason != c.reason {
				t.Errorf("got reason %v, want %v", got.Reason, c.reason)
			}
			if got.Line != c.line {
				t.Errorf("got line %d, want %d", got.Line, c.line)
			}
			if c.column != 0 && got.Column != c.column {
				t.Errorf("got column %d, want %d", got.Column, c.column)
			}
			if c.whole != "" && got.Text != c.whole {
				t.Errorf("got text %q, want %q", got.Text, c.whole)
			}
			if !strings.HasPrefix(got.Text, c.start) {
				t.Errorf("got text %q, want it to start with %q", got.Text, c.start)
			}
		})
	}
}

func textOf(size int) string {
	var text strings.Builder
	text.WriteString("flowchart LR\napi --> db\n")
	for size-text.Len() > 200 {
		text.WriteString("%% " + strings.Repeat("x", 96) + "\n")
	}
	text.WriteString("%% " + strings.Repeat("x", size-text.Len()-3))
	return text.String()
}

func everyPair(from, to int) string {
	names := func(prefix string, count int) string {
		list := make([]string, count)
		for i := range list {
			list[i] = fmt.Sprintf("%s%d", prefix, i)
		}
		return strings.Join(list, " & ")
	}
	return "flowchart LR\n" + names("a", from) + " --> " + names("b", to) + "\n"
}

func TestSizeLimits(t *testing.T) {
	for _, c := range []struct {
		size    int
		options mermaid.Options
	}{
		{50_000, mermaid.Options{}},
		{50_001, mermaid.Options{MaxBytes: 60_000}},
	} {
		text := textOf(c.size)
		if len(text) != c.size {
			t.Fatalf("the test made %d bytes, want %d", len(text), c.size)
		}
		if _, err := mermaid.Parse(text, c.options); err != nil {
			t.Errorf("%d bytes with %+v: got error %v, want none", c.size, c.options, err)
		}
	}
	checkLimit(t, textOf(50_001), diagram.LimitError{Quantity: diagram.InputBytes, Got: 50_001, Max: 50_000})

	for _, c := range []struct {
		from, to int
		options  mermaid.Options
	}{
		{50, 100, mermaid.Options{}},
		{100, 100, mermaid.Options{MaxEdges: 10_000}},
	} {
		d, err := mermaid.Parse(everyPair(c.from, c.to), c.options)
		if err != nil {
			t.Errorf("%d by %d names with %+v: got error %v, want none", c.from, c.to, c.options, err)
			continue
		}
		f, ok := d.Diagram.(flowchart.Diagram)
		if !ok {
			t.Errorf("%d by %d names: got a %T, want a flowchart.Diagram", c.from, c.to, d.Diagram)
			continue
		}
		if len(f.Edges) != c.from*c.to {
			t.Errorf("%d by %d names: got %d edges, want %d", c.from, c.to, len(f.Edges), c.from*c.to)
		}
	}
	checkLimit(t, everyPair(100, 100), diagram.LimitError{Quantity: diagram.Edges, Got: 5_001, Max: 5_000})
}

func TestNamespaceLevelsAreLimited(t *testing.T) {
	levels := func(count int) string {
		return "classDiagram\n  namespace " + strings.Repeat("a.", count-1) + "a {\n    class C\n  }\n"
	}
	if _, err := mermaid.Parse(levels(100), mermaid.Options{}); err != nil {
		t.Errorf("100 levels: got error %v, want none", err)
	}
	checkLimit(t, levels(101), diagram.LimitError{Quantity: diagram.Levels, Got: 101, Max: 100})

	beside := "---\nconfig:\n  class:\n    hierarchicalNamespaces: false\n---\n"
	if _, err := mermaid.Parse(beside+levels(101), mermaid.Options{}); err != nil {
		t.Errorf("one namespace beside no other: %v", err)
	}
	open := func(count int) string {
		return beside + "classDiagram\n" + strings.Repeat("  namespace a {\n", count) + "  class C\n" + strings.Repeat("  }\n", count)
	}
	checkLimit(t, open(101), diagram.LimitError{Quantity: diagram.Levels, Got: 101, Max: 100})
	checkLimit(t, "classDiagram\n"+strings.Repeat("namespace a {\n", 102), diagram.LimitError{Quantity: diagram.Levels, Got: 101, Max: 100})
}

func checkLimit(t *testing.T, text string, want diagram.LimitError) {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if got, ok := errors.AsType[*diagram.LimitError](err); !ok || *got != want {
		t.Errorf("got error %v (%T), want %v", err, err, &want)
	}
	if d.Diagram != nil {
		t.Errorf("got a %T beside the error, want none", d.Diagram)
	}
}

func TestStateThatCannotHoldStatesIsRefusedWithABody(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		line int
	}{
		"choice before its body": {"stateDiagram-v2\n  state c <<choice>>\n  state c {\n    a --> b\n  }\n", 3},
		"fork before its body":   {"stateDiagram-v2\n  state f <<fork>>\n  a --> f\n  state f {\n    b\n  }\n", 4},
		"join after its body":    {"stateDiagram-v2\n  state j {\n    a --> b\n  }\n  state j <<join>>\n", 5},
		"choice inside itself":   {"stateDiagram-v2\n  state c {\n    state c <<choice>>\n  }\n", 3},
	} {
		t.Run(name, func(t *testing.T) {
			got := refuse(t, c.text, mermaid.Options{})
			if got.Reason != mermaid.Unsupported || got.Line != c.line || got.Column == 0 {
				t.Errorf("got %v, want an unsupported statement on line %d", got, c.line)
			}
		})
	}
}

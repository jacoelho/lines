package railroad_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/railroad"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

type (
	seq = railroad.Sequence
	alt = railroad.Choice
)

func word(text string) railroad.Terminal    { return railroad.Terminal{Text: text} }
func name(text string) railroad.Nonterminal { return railroad.Nonterminal{Name: text} }
func special(text string) railroad.Special  { return railroad.Special{Text: text} }

func times(e railroad.Expression, least, most int) railroad.Repeat {
	return railroad.Repeat{Expr: e, Min: least, Max: most}
}

func one(e railroad.Expression) railroad.Diagram {
	return railroad.Diagram{Rules: []railroad.Rule{{Name: "r", Expr: e}}}
}

func read(t *testing.T, text string) railroad.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(railroad.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a railroad diagram", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d railroad.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d railroad.Diagram, o terminal.Options) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, o)
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func TestEachNotationBecomesItsExpressions(t *testing.T) {
	for title, c := range map[string]struct {
		text string
		want railroad.Expression
	}{
		"choice":                 {"railroad-ebnf\nr = \"+\" | '-' ;", alt{word("+"), word("-")}},
		"suffixes":               {"railroad-ebnf\nr ::= sign? digit+ x* ;", seq{times(name("sign"), 0, 1), times(name("digit"), 1, 0), times(name("x"), 0, 0)}},
		"suffix after a suffix":  {"railroad-ebnf\nr = a? digit? ;", seq{times(name("a"), 0, 1), times(name("digit"), 0, 1)}},
		"suffix of a suffix":     {"railroad-ebnf\nr = a+? ;", times(times(name("a"), 1, 0), 0, 1)},
		"brackets":               {"railroad-ebnf\nr = [ a ] , { b , c } , ( d ) ;", seq{times(name("a"), 0, 1), times(seq{name("b"), name("c")}, 0, 0), name("d")}},
		"special":                {"railroad-ebnf\nr = \"a\" ? any letter ? b ;", seq{word("a"), special("any letter"), name("b")}},
		"exception":              {"railroad-ebnf\nr = a - ( b|'c' (* d *) ) , e ;", seq{seq{name("a"), special("except ( b|'c' )")}, name("e")}},
		"exception of a special": {"railroad-ebnf\nr = a - ? é b ? , c - (d? | ? é ? e ?) ;", seq{seq{name("a"), special("except ? é b ?")}, seq{name("c"), special("except (d? | ? é ? e ?)")}}},
		"comments of EBNF":       {"railroad-ebnf\n(* a\n; *) r /* = */ = %% x ;\n  a\n%% b\n  | c ; %% end", alt{name("a"), name("c")}},
		"escapes and characters": {"railroad-ebnf\nr = \"a\\\"b\\n\\\\\" \"#35;<br/>\" ;", seq{word("a\"b\n\\"), word("#<br/>")}},
		"same rule in EBNF":      {"railroad-ebnf-beta\nr = term (('+'|'-') term)* ;", seq{name("term"), times(seq{alt{word("+"), word("-")}, name("term")}, 0, 0)}},
		"same rule in ABNF":      {"railroad-abnf-beta\nr = term *((\"+\"/\"-\") term) ;", seq{name("term"), times(seq{alt{word("+"), word("-")}, name("term")}, 0, 0)}},
		"same rule in PEG":       {"railroad-peg-beta\nr <- term (('+'/'-') term)* ;", seq{name("term"), times(seq{alt{word("+"), word("-")}, name("term")}, 0, 0)}},
		"same rule in calls": {
			"railroad-beta\nr = sequence(nonterminal('term'), zeroOrMore(sequence(choice(terminal('+'), terminal(\"-\")), nonterminal('term')))) ;",
			seq{name("term"), times(seq{alt{word("+"), word("-")}, name("term")}, 0, 0)},
		},
		"counts": {
			"railroad-abnf\nr = 2A *3B 1*C 2*5D *E 1F [ G ] 1*1H ;",
			seq{times(name("A"), 2, 2), times(name("B"), 0, 3), times(name("C"), 1, 0), times(name("D"), 2, 5), times(name("E"), 0, 0), name("F"), times(name("G"), 0, 1), name("H")},
		},
		"numeric values":           {"railroad-abnf\nr = %x41-5A / %d13.10 ;", alt{special("%x41-5A"), special("%d13.10")}},
		"comments of ABNF":         {"railroad-abnf\n; first = \"a\" ;\nr = \"a\\\" ; why\n  B ;  \n", seq{word("a\\"), name("B")}},
		"lookahead":                {"railroad-peg\nr <- !Keyword &( A/'b' )+ Letter Letter* . ; # end", seq{special("!Keyword"), special("&( A/'b' )+"), name("Letter"), times(name("Letter"), 0, 0), special("any character")}},
		"lookahead in a lookahead": {"railroad-peg\nr <- !( a # why\n  &b ) c ;", seq{special("!( a &b )"), name("c")}},
		"calls that repeat":        {"railroad\nr = sequence(optional(special('any')), oneOrMore(terminal('')), /* c */ sequence(terminal('x'))) ;", seq{times(special("any"), 0, 1), times(word(""), 1, 0), word("x")}},
		"rule beside the keyword":  {"railroad-ebnf r = a ;", name("a")},
	} {
		t.Run(title, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, one(c.want)) {
				t.Errorf("got %#v, want %#v", got, one(c.want))
			}
		})
	}
}

func TestTitlesStandBeforeTheRules(t *testing.T) {
	got := read(t, "---\ntitle: Front\nconfig:\n  railroad:\n    compactMode: true\n---\nrailroad-peg\ntitle Old\n%% c\ntitle \"A #35; B\" %% d\naccTitle: Short\naccDescr {\n  Two\n  lines\n}\n\na <- 'x' ; title <- 'y' ;\n")
	want := railroad.Diagram{
		Title: "A # B", Accessible: diagram.Accessible{Title: "Short", Description: "Two\nlines"},
		Rules: []railroad.Rule{{Name: "a", Expr: word("x")}, {Name: "title", Expr: word("y")}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := read(t, "---\ntitle: Front\n---\nrailroad-ebnf\ntitle = 'y' ;\n"); got.Title != "Front" || len(got.Rules) != 1 || got.Rules[0].Name != "title" {
		t.Errorf("got %+v, want the title Front and the rule title", got)
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for title, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"no rule":                   {"railroad-ebnf\ntitle A\n", 1, 1, mermaid.Syntax},
		"no end":                    {"railroad-ebnf\na = b\n", 2, 6, mermaid.Syntax},
		"rule without an end":       {"railroad-ebnf\na = b\nc = d ;\n", 3, 3, mermaid.Syntax},
		"no expression":             {"railroad-ebnf\na = ;\n", 2, 5, mermaid.Syntax},
		"empty choice":              {"railroad-ebnf\na = b | ;\n", 2, 9, mermaid.Syntax},
		"comma without an item":     {"railroad-ebnf\na = b , ;\n", 2, 9, mermaid.Syntax},
		"open bracket":              {"railroad-ebnf\na = ( b ;\n", 2, 9, mermaid.Syntax},
		"wrong bracket":             {"railroad-ebnf\na = [ b ) ;\n", 2, 9, mermaid.Syntax},
		"open quote":                {"railroad-ebnf\na = \"b ;\n", 2, 5, mermaid.Syntax},
		"title after a rule":        {"railroad-ebnf\na = b ;\ntitle A\n", 3, 7, mermaid.Syntax},
		"directive inside a rule":   {"railroad-ebnf\na = b %%{init: {}}%% ;\n", 2, 7, mermaid.Unsupported},
		"sign of another notation":  {"railroad-ebnf\na <- b ;\n", 2, 3, mermaid.Syntax},
		"bar in ABNF":               {"railroad-abnf\na = b | c ;\n", 2, 7, mermaid.Syntax},
		"braces in ABNF":            {"railroad-abnf\na = { b } ;\n", 2, 5, mermaid.Syntax},
		"never":                     {"railroad-abnf\na = 0B ;\n", 2, 5, mermaid.Unsupported},
		"at most never":             {"railroad-abnf\na = c *0B ;\n", 2, 7, mermaid.Unsupported},
		"least above most":          {"railroad-abnf\na = 4*2B ;\n", 2, 5, mermaid.Unsupported},
		"huge count":                {"railroad-abnf\na = 99999999999999999999*B ;\n", 2, 5, mermaid.Unsupported},
		"two rules on a line":       {"railroad-abnf\na = \"x\" ; b = \"y\" ;\n", 2, 20, mermaid.Syntax},
		"two suffixes in PEG":       {"railroad-peg\na <- b*+ ;\n", 2, 8, mermaid.Syntax},
		"two prefixes in PEG":       {"railroad-peg\na <- !&b ;\n", 2, 7, mermaid.Syntax},
		"unknown function":          {"railroad\na = maybe(terminal(\"b\")) ;\n", 2, 5, mermaid.Syntax},
		"text without its function": {"railroad\na = \"b\" ;\n", 2, 5, mermaid.Syntax},
		"function as a rule":        {"railroad\nchoice = terminal(\"b\") ;\n", 2, 1, mermaid.Syntax},
		"two for optional":          {"railroad\na = optional(terminal(\"b\"), terminal(\"c\")) ;\n", 2, 27, mermaid.Syntax},
		"reference to nothing":      {"railroad\na = nonterminal(\" \") ;\n", 2, 17, mermaid.Unsupported},
		"unknown setting":           {"---\nconfig:\n  railroad:\n    direction: up\n---\nrailroad\na = terminal(\"b\") ;\n", 4, 5, mermaid.Unsupported},
	} {
		t.Run(title, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestDeepBracketsAreRefused(t *testing.T) {
	for title, text := range map[string]string{
		"brackets":  "railroad-ebnf\na = " + strings.Repeat("(", 20000),
		"calls":     "railroad\na = " + strings.Repeat("optional(", 5000),
		"lookahead": "railroad-peg\na <- " + strings.Repeat("!(", 20000),
	} {
		_, err := mermaid.Parse(text, mermaid.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Levels {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for levels", title, err)
		}
	}
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	var missing *railroad.Terminal
	for title, c := range map[string]struct {
		d  railroad.Diagram
		id string
	}{
		"no rule":             {railroad.Diagram{}, ""},
		"rule without a name": {railroad.Diagram{Rules: []railroad.Rule{{Name: "a", Expr: word("b")}, {Name: " ", Expr: word("b")}}}, "1"},
		"no expression":       {one(nil), "0/0"},
		"pointer":             {one(missing), "0/0"},
		"empty sequence":      {one(seq{}), "0/0"},
		"empty choice":        {one(seq{word("a"), alt{}}), "0/0/1"},
		"nothing in a choice": {one(alt{word("a"), nil}), "0/0/1"},
		"empty reference":     {one(name("")), "0/0"},
		"empty special":       {one(special("\n")), "0/0"},
		"negative least":      {one(times(word("a"), -1, 0)), "0/0"},
		"negative most":       {one(times(word("a"), 0, math.MinInt)), "0/0"},
		"least above most":    {one(times(word("a"), 3, 2)), "0/0"},
		"nothing to repeat":   {one(times(nil, 0, 0)), "0/0/0"},
	} {
		t.Run(title, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestTooLargeDiagramIsRefused(t *testing.T) {
	endless := seq{word("a"), nil}
	endless[1] = endless
	wide := make(alt, 5000)
	for i := range wide {
		wide[i] = word("a")
	}
	for title, c := range map[string]struct {
		d    railroad.Diagram
		want diagram.Quantity
	}{
		"expression inside itself": {one(endless), diagram.Levels},
		"many expressions":         {one(wide), diagram.Elements},
	} {
		_, err := svg.Render(t.Context(), c.d, svg.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != c.want {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for %v", title, err, c.want)
		}
	}
}

func middle(r diagram.Rect) diagram.Point {
	return diagram.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

func TestTheTrackLeadsFromLeftToRight(t *testing.T) {
	d := read(t, "railroad-ebnf\nr = a ( b | c | \"d\" ) ? e ? ;\nnext = f ;\n")
	b := image(t, d, 0).Nodes()
	start, a, first, second, third, e, end := b["0"], b["0/0/0"], b["0/0/1/0"], b["0/0/1/1"], b["0/0/1/2"], b["0/0/2"], b["0/end"]
	for i, r := range []diagram.Rect{a, first, e, end} {
		before := []diagram.Rect{start, a, first, e}[i]
		if before.X+before.Width >= r.X || middle(before).Y != middle(r).Y {
			t.Errorf("%v does not follow %v on the track", r, before)
		}
	}
	if first.X != second.X || second.X != third.X || first.Y+first.Height >= second.Y || second.Y+second.Height >= third.Y {
		t.Errorf("got the choice at %v, %v and %v, want them below each other", first, second, third)
	}
	if next := b["1"]; next.X != start.X || next.Y <= third.Y+third.Height {
		t.Errorf("the second rule starts at %v, want it below the first", next)
	}
}

func TestLinesPassAboveAndLeadBackBelow(t *testing.T) {
	for title, c := range map[string]struct {
		least, most  int
		above, below bool
		count        string
	}{
		"optional":      {0, 1, true, false, ""},
		"any number":    {0, 0, true, true, ""},
		"one or more":   {1, 0, false, true, ""},
		"once":          {1, 1, false, false, ""},
		"at least":      {2, 0, false, true, "at least 2"},
		"at most":       {0, 4, true, true, "at most 4"},
		"exactly":       {3, 3, false, true, "3 times"},
		"range":         {2, 5, false, true, "2 to 5"},
		"largest count": {math.MaxInt, math.MaxInt, false, true, fmt.Sprintf("%d times", math.MaxInt)},
	} {
		t.Run(title, func(t *testing.T) {
			d := one(times(name("item"), c.least, c.most))
			s := image(t, d, 0)
			item := s.Nodes()["0/0/0"]
			above, below := false, false
			for _, l := range s.Lines {
				for i, p := range l.Points[1:] {
					q := l.Points[i]
					if p.Y == q.Y && min(p.X, q.X) <= item.X && max(p.X, q.X) >= item.X+item.Width {
						above, below = above || p.Y < item.Y, below || p.Y > item.Y+item.Height
					}
				}
			}
			if above != c.above || below != c.below {
				t.Errorf("got a line above %t and below %t, want %t and %t", above, below, c.above, c.below)
			}
			shown := strings.Join(rows(t, d, terminal.Options{}), "\n")
			if c.count != "" && !strings.Contains(shown, c.count) {
				t.Errorf("got\n%s\nwant %q", shown, c.count)
			}
			counted := slices.ContainsFunc(s.Texts, func(x diagram.Text) bool { return x.Role == diagram.EdgeText && x.Lines[0] == c.count })
			if counted != (c.count != "") {
				t.Errorf("got the texts %+v, want the count %q", s.Texts, c.count)
			}
		})
	}
}

func TestKindsOfExpressionsDifferWithoutColour(t *testing.T) {
	d := one(alt{word("x"), name("x"), special("x")})
	var shapes []diagram.Shape
	for _, b := range image(t, d, 0).Boxes {
		shapes = append(shapes, b.Shape)
	}
	if want := []diagram.Shape{diagram.StartDot, diagram.EndDot, diagram.Stadium, diagram.Rectangle, diagram.Hexagon}; !slices.Equal(shapes, want) {
		t.Errorf("got the shapes %v, want %v", shapes, want)
	}
	for _, o := range []terminal.Options{{}, {Characters: terminal.ASCII}} {
		var got []string
		for _, line := range rows(t, d, o) {
			if strings.Contains(line, "x") {
				got = append(got, strings.Trim(line, " ●◉*@─-┬+├┤└┘│|"))
			}
		}
		if len(got) != 3 || got[0] != `"x"` || got[1] != "x" || got[2] == "x" || got[2] == `"x"` {
			t.Errorf("got the texts %q, want three that differ", got)
		}
	}
}

func TestTextThatCannotBeSeenHasQuotes(t *testing.T) {
	for text, want := range map[string]string{"": `""`, " ": `" "`, "a ": `"a "`, "a\nb": `"a\nb"`, "\t": `"\t"`, "a b": "a b"} {
		s := image(t, one(word(text)), 0)
		if !slices.ContainsFunc(s.Texts, func(x diagram.Text) bool { return x.Lines[0] == want }) {
			t.Errorf("got the texts %+v, want %s", s.Texts, want)
		}
	}
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func crosses(p, q diagram.Point, r diagram.Rect) bool {
	if p.Y == q.Y {
		return r.Y < p.Y && p.Y < r.Y+r.Height && min(p.X, q.X) < r.X+r.Width && r.X < max(p.X, q.X)
	}
	return r.X < p.X && p.X < r.X+r.Width && min(p.Y, q.Y) < r.Y+r.Height && r.Y < max(p.Y, q.Y)
}

const mixed = `railroad-abnf
title A long title for a grammar with many parts
object = "{" [ member *( "," member ) ] "}" ;
member = 2*3( key / %x41-5A / ( "one" [ two / 4three ] four ) ) ":" *2( "a text of several words" / [ *value ] ) end ;
last-rule-with-a-long-name = 12*345x ;
`

func TestEverythingStaysInsideAndApart(t *testing.T) {
	d := read(t, mixed)
	for _, width := range []int{0, 1000, 500, 250} {
		s := image(t, d, width)
		if width > 250 && s.Size.Width > width {
			t.Errorf("at width %d the drawing is %d wide", width, s.Size.Width)
		}
		within := func(what string, r diagram.Rect) {
			if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
				t.Errorf("at width %d %s at %v is outside %v", width, what, r, s.Size)
			}
		}
		for i, b := range s.Boxes {
			within(b.ID, b.Rect)
			for _, o := range s.Boxes[i+1:] {
				if overlap(b.Rect, o.Rect) {
					t.Errorf("at width %d %s at %v covers %s at %v", width, b.ID, b.Rect, o.ID, o.Rect)
				}
			}
			for _, l := range s.Lines {
				for k, p := range l.Points[1:] {
					if crosses(l.Points[k], p, b.Rect) {
						t.Errorf("at width %d the line %v crosses %s at %v", width, l.Points, b.ID, b.Rect)
					}
				}
			}
		}
		for i, x := range s.Texts {
			within(x.Lines[0], x.Rect)
			for _, o := range s.Texts[i+1:] {
				if overlap(x.Rect, o.Rect) {
					t.Errorf("at width %d %q covers %q", width, x.Lines, o.Lines)
				}
			}
		}
		for _, l := range s.Lines {
			for _, p := range l.Points {
				within("a line", diagram.Rect{X: p.X, Y: p.Y})
			}
		}
		if again := image(t, d, width); !reflect.DeepEqual(again, s) {
			t.Error("a second drawing differs")
		}
	}
}

func TestTerminalShowsEveryTextAtItsWidth(t *testing.T) {
	d := read(t, mixed)
	words := strings.Fields(`A long title for grammar "{" "}" "," ":" member key %x41-5A "one" two three four 2 to 3 4 times at most 2 several words value end last-rule-with-a-long-name 12 345 x`)
	for _, width := range []int{0, 120, 80, 65} {
		lines := rows(t, d, terminal.Options{Width: width})
		shown := strings.Join(lines, "\n")
		for _, w := range words {
			if !strings.Contains(shown, w) {
				t.Errorf("at width %d the terminal does not show %s:\n%s", width, w, shown)
			}
		}
		for _, line := range lines {
			if n := utf8.RuneCountInString(line); width > 0 && n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestTerminalLinesMeet(t *testing.T) {
	got := rows(t, one(seq{alt{name("a"), word("b")}, times(name("c"), 0, 0)}), terminal.Options{})
	want := []string{
		"r",
		"                      ┌───────┐",
		"       ┌───┐          │ ┌───┐ │",
		"●────┬─┤ a ├───┬──────┼─┤ c ├─┼────◉",
		"     │ └───┘   │      │ └───┘ │",
		"     │ ╭─────╮ │      └───────┘",
		"     └─┤ \"b\" ├─┘",
		"       ╰─────╯",
	}
	for i := range got {
		got[i] = strings.TrimRight(got[i], " ")
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSequenceGoesOnInAFurtherRow(t *testing.T) {
	d := one(seq{name("alpha"), name("beta"), name("gamma"), name("delta")})
	got := rows(t, d, terminal.Options{Width: 30})
	for i := range got {
		got[i] = strings.TrimRight(got[i], " ")
	}
	want := []string{
		"r",
		"     ┌───────┐  ┌──────┐",
		"●────┤ alpha ├──┤ beta ├──┐",
		"     └───────┘  └──────┘  │",
		"   ┌──────────────────────┘",
		"   │ ┌───────┐  ┌───────┐",
		"   └─┤ gamma ├──┤ delta ├────◉",
		"     └───────┘  └───────┘",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRuleThatCannotFitKeepsItsNaturalSize(t *testing.T) {
	d := read(t, "railroad-ebnf\nr = a b c d ;\n")
	if got, want := rows(t, d, terminal.Options{Width: 12}), rows(t, d, terminal.Options{}); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSVGShowsEveryText(t *testing.T) {
	page, err := svg.Render(t.Context(), read(t, "railroad-ebnf\ntitle Counting\nrule = \"word\" other ? some letters ? - never ;\n"), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Counting", "rule", "word", "other", "some letters", "except never"} {
		if !strings.Contains(string(page.Data), ">"+text+"<") {
			t.Errorf("the SVG does not show %q", text)
		}
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, mixed), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestTerminalKeepsItsSpacesInANarrowDrawing(t *testing.T) {
	d := read(t, "railroad-ebnf\nr = \"SELECT  name FROM  table WHERE\" ;\n")
	shown := strings.Join(rows(t, d, terminal.Options{Width: 32}), "\n")
	if !strings.Contains(shown, "SELECT  name FROM  table WHERE") {
		t.Errorf("the text of the terminal lost a space:\n%s", shown)
	}
}

func TestBlankNameIsRefusedAtItsPlace(t *testing.T) {
	for _, text := range []string{
		"railroad\nr = nonterminal(\"<br/>\") ;\n",
		"railroad\nr = special(\"#nbsp;\") ;\n",
		"railroad-ebnf\nr = ? #32; ? ;\n",
	} {
		_, err := mermaid.Parse(text, mermaid.Options{})
		if refused, ok := errors.AsType[*mermaid.Error](err); !ok || refused.Line != 2 {
			t.Errorf("%q: got error %v, want a refusal in line 2", text, err)
		}
	}
}

func TestDifferentTerminalsLookDifferent(t *testing.T) {
	seen := map[string]string{}
	for _, text := range []string{"\n", "\\n", "", "\"\""} {
		shown := image(t, one(word(text)), 0).Texts[1].Lines[0]
		if other, taken := seen[shown]; taken {
			t.Errorf("%q and %q are both drawn as %s", text, other, shown)
		}
		seen[shown] = text
	}
}

func TestRepeatShowsTheWayBack(t *testing.T) {
	s := image(t, one(times(name("digit"), 0, 0)), 0)
	item := s.Nodes()["0/0/0"]
	mid := middle(item)
	for _, l := range s.Lines {
		a, b := l.Points[0], l.Points[1]
		if b.Y > item.Y+item.Height && b.X < mid.X && a.X > mid.X && l.Head == diagram.ArrowMarker {
			return
		}
	}
	t.Fatal("no leftward direction indicator under the repeated item")
}

package gitgraph_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/gitgraph"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) gitgraph.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(gitgraph.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a git graph", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d gitgraph.Diagram) diagram.Scene {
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

func rows(t *testing.T, d diagram.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func commit(id, branch string, parents ...string) gitgraph.Commit {
	return gitgraph.Commit{ID: id, Label: id, Branch: branch, Parents: parents}
}

const opening = "gitGraph\n   commit\n   commit\n   branch develop\n   checkout develop\n   commit\n   commit\n   checkout main\n   merge develop\n   commit\n   commit\n"

const picking = `gitGraph
    commit id: "ZERO"
    branch develop
    branch release
    commit id:"A"
    checkout main
    commit id:"ONE"
    checkout develop
    commit id:"B"
    checkout main
    merge develop id:"MERGE"
    commit id:"TWO"
    checkout release
    cherry-pick id:"MERGE" parent:"B"
    commit id:"THREE"
    checkout develop
    commit id:"C"
`

func TestTextBecomesAGitGraph(t *testing.T) {
	bare := func(n int, branch string, parents ...string) gitgraph.Commit {
		return gitgraph.Commit{ID: fmt.Sprint("commit ", n), Branch: branch, Parents: parents}
	}
	for name, c := range map[string]struct {
		text string
		want gitgraph.Diagram
	}{
		"branch and merge": {opening, gitgraph.Diagram{Branches: []string{"main", "develop"}, Commits: []gitgraph.Commit{
			bare(1, "main"), bare(2, "main", "commit 1"), bare(3, "develop", "commit 2"), bare(4, "develop", "commit 3"),
			bare(5, "main", "commit 2", "commit 4"), bare(6, "main", "commit 5"), bare(7, "main", "commit 6"),
		}}},
		"picked merge": {picking, gitgraph.Diagram{Branches: []string{"main", "develop", "release"}, Commits: []gitgraph.Commit{
			commit("ZERO", "main"), commit("A", "release", "ZERO"), commit("ONE", "main", "ZERO"), commit("B", "develop", "ZERO"),
			commit("MERGE", "main", "ONE", "B"), commit("TWO", "main", "MERGE"),
			{ID: "commit 7", Branch: "release", Parents: []string{"A", "MERGE"}, Kind: gitgraph.Picked, Tags: []string{"cherry-pick:MERGE|parent:B"}},
			commit("THREE", "release", "commit 7"), commit("C", "develop", "B"),
		}}},
		"order of branches": {"gitGraph\ncommit\nbranch test1 order: 3\nbranch test2 order: 2\nbranch test3 order: 1\n", gitgraph.Diagram{
			Branches: []string{"main", "test3", "test2", "test1"}, Commits: []gitgraph.Commit{bare(1, "main")},
		}},
		"order of the main branch": {"---\nconfig:\n  gitGraph:\n    mainBranchOrder: 2\n---\ngitGraph\nbranch test1 order: 3\nbranch test2\nbranch test3\nbranch test4 order: 1\n", gitgraph.Diagram{
			Branches: []string{"test2", "test3", "test4", "main", "test1"},
		}},
		"attributes in any order, the last one counts": {"gitGraph\ncommit tag:'a' id:\"x\" type: HIGHLIGHT tag:\"\" id:\"y\" tag: \"b\" type: REVERSE\n", gitgraph.Diagram{
			Branches: []string{"main"}, Commits: []gitgraph.Commit{{ID: "y", Label: "y", Branch: "main", Kind: gitgraph.Reverse, Tags: []string{"a", "b"}}},
		}},
		"messages": {"gitGraph\ncommit \"Fix it\"\ncommit id:\"x\" msg: \"Again\"\n", gitgraph.Diagram{
			Branches: []string{"main"}, Commits: []gitgraph.Commit{
				{ID: "commit 1", Label: "Fix it", Branch: "main"}, {ID: "x", Label: "x\nAgain", Branch: "main", Parents: []string{"commit 1"}},
			},
		}},
		"an ID of two commits": {"gitGraph\ncommit id:\"x\"\ncommit id:\"x\"\nbranch b\ncommit id:\"y\"\ncheckout main\ncherry-pick id:\"y\" tag:\"t\"\n", gitgraph.Diagram{
			Branches: []string{"main", "b"}, Commits: []gitgraph.Commit{
				commit("x", "main"), {ID: "x#2", Label: "x", Branch: "main", Parents: []string{"x"}}, commit("y", "b", "x#2"),
				{ID: "commit 4", Branch: "main", Parents: []string{"x#2", "y"}, Kind: gitgraph.Picked, Tags: []string{"t"}},
			},
		}},
		"an ID of many commits": {"gitGraph\ncommit id:\"x\"\ncommit id:\"x#2\"\ncommit id:\"x\"\ncommit id:\"x\"\n", gitgraph.Diagram{
			Branches: []string{"main"}, Commits: []gitgraph.Commit{
				commit("x", "main"), commit("x#2", "main", "x"),
				{ID: "x#3", Label: "x", Branch: "main", Parents: []string{"x#2"}}, {ID: "x#4", Label: "x", Branch: "main", Parents: []string{"x#3"}},
			},
		}},
		"names of branches": {"gitGraph\nbranch feature/x.y\nbranch \"cherry-pick\"\nbranch 'a b'\nswitch \"cherry-pick\"\nbranch commits\n", gitgraph.Diagram{
			Branches: []string{"main", "feature/x.y", "cherry-pick", "a b", "commits"},
		}},
		"header, comments and texts about the graph": {"gitGraph BT: commit id:\"a %% b\" %% c\n%% d\ntitle One\ntitle Two\naccTitle: Three\naccDescr { Four }\n", gitgraph.Diagram{
			Title: "Two", Accessible: diagram.Accessible{Title: "Three", Description: "Four"}, Direction: diagram.Up,
			Branches: []string{"main"}, Commits: []gitgraph.Commit{commit("a %% b", "main")},
		}},
		"colon and settings": {"---\ntitle: T\nconfig:\n  gitGraph:\n    mainBranchName: trunk\n    showBranches: false\n    showCommitLabel: false\n    parallelCommits: true\n    rotateCommitLabel: true\n---\ngitGraph:\ncommit id:\"x\"\n", gitgraph.Diagram{
			Title: "T", Placement: gitgraph.AfterParents, BranchNames: gitgraph.Hidden, Branches: []string{"trunk"}, Commits: []gitgraph.Commit{{ID: "x", Branch: "trunk"}},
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
		"direction without a colon":     {"gitGraph TB\ncommit\n", 1, 10, mermaid.Syntax},
		"two statements on a line":      {"gitGraph\ncommit; commit\n", 2, 7, mermaid.Syntax},
		"unknown statement":             {"gitGraph\ncommit\npush main\n", 3, 1, mermaid.Syntax},
		"ID without quotes":             {"gitGraph\ncommit id: x\n", 2, 12, mermaid.Syntax},
		"unknown type":                  {"gitGraph\ncommit type: BIG\n", 2, 14, mermaid.Syntax},
		"attribute of another command":  {"gitGraph\ncommit parent: \"x\"\n", 2, 8, mermaid.Syntax},
		"branch twice":                  {"gitGraph\nbranch a\nbranch a\n", 3, 8, mermaid.Syntax},
		"branch named as a keyword":     {"gitGraph\nbranch merge\n", 2, 8, mermaid.Syntax},
		"order with a fraction":         {"gitGraph\nbranch a order: 1.5\n", 2, 18, mermaid.Syntax},
		"order that is too large":       {"gitGraph\nbranch a order: 99999999999999999999\n", 2, 10, mermaid.Unsupported},
		"checkout of an unknown branch": {"gitGraph\ncheckout a\n", 2, 10, mermaid.Syntax},
		"merge of an unknown branch":    {"gitGraph\ncommit\nmerge a\n", 3, 7, mermaid.Syntax},
		"merge of the current branch":   {"gitGraph\ncommit\nmerge main\n", 3, 7, mermaid.Syntax},
		"merge without commits":         {"gitGraph\nbranch a\ncheckout main\nmerge a\n", 4, 7, mermaid.Syntax},
		"merge of the same commit":      {"gitGraph\ncommit\nbranch b\ncheckout main\nmerge b\n", 5, 7, mermaid.Syntax},
		"merge with a used ID":          {"gitGraph\ncommit id:\"x\"\nbranch b\ncommit\ncheckout main\nmerge b id:\"x\"\n", 6, 12, mermaid.Syntax},
		"pick without an ID":            {"gitGraph\ncommit\ncherry-pick tag:\"a\"\n", 3, 1, mermaid.Syntax},
		"pick of an unknown commit":     {"gitGraph\ncommit\ncherry-pick id:\"x\"\n", 3, 16, mermaid.Syntax},
		"pick from the same branch":     {"gitGraph\ncommit id:\"x\"\ncommit\ncherry-pick id:\"x\"\n", 4, 16, mermaid.Syntax},
		"pick of a merge":               {strings.Replace(picking, " parent:\"B\"", "", 1), 14, 5, mermaid.Syntax},
		"pick with an unknown parent":   {strings.Replace(picking, "parent:\"B\"", "parent:\"A\"", 1), 14, 35, mermaid.Syntax},
		"unknown setting":               {"---\nconfig:\n  gitGraph:\n    color: red\n---\ngitGraph\ncommit\n", 4, 5, mermaid.Unsupported},
		"order that is no number":       {"---\nconfig:\n  gitGraph:\n    mainBranchOrder: first\n---\ngitGraph\ncommit\n", 4, 5, mermaid.Unsupported},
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
	one := func(c gitgraph.Commit) gitgraph.Diagram {
		return gitgraph.Diagram{Branches: []string{"main"}, Commits: []gitgraph.Commit{commit("A", "main"), c}}
	}
	for name, d := range map[string]gitgraph.Diagram{
		"no branch":             {},
		"branch without a name": {Branches: []string{""}},
		"branch twice":          {Branches: []string{"a", "a"}},
		"unknown direction":     {Branches: []string{"a"}, Direction: 9},
		"unknown placement":     {Branches: []string{"a"}, Placement: -1},
		"unknown visibility":    {Branches: []string{"a"}, BranchNames: 2},
		"commit without an ID":  one(gitgraph.Commit{Branch: "main"}),
		"ID twice":              one(commit("A", "main")),
		"unknown branch":        one(commit("B", "b")),
		"unknown parent":        one(commit("B", "main", "C")),
		"its own parent":        one(commit("B", "main", "B")),
		"unknown kind":          one(gitgraph.Commit{ID: "B", Branch: "main", Kind: 9}),
		"picked from nothing":   one(gitgraph.Commit{ID: "B", Branch: "main", Kind: gitgraph.Picked, Parents: []string{"A"}}),
		"tag without a text":    one(gitgraph.Commit{ID: "B", Branch: "main", Tags: []string{""}}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
}

func TestTooLargeDiagramIsRefused(t *testing.T) {
	large := gitgraph.Diagram{Branches: []string{"main"}, Commits: make([]gitgraph.Commit, 5000)}
	_, err := svg.Render(t.Context(), large, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements || limit.Got != 5001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
	_, err = svg.Render(t.Context(), read(t, opening), svg.Options{Layout: diagram.Options{MaxEdges: 6}})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Edges || limit.Got != 7 {
		t.Errorf("got error %v, want a *diagram.LimitError with 7 edges", err)
	}
}

func TestLanesAndTimeFollowTheDirection(t *testing.T) {
	for header, along := range map[string]func(diagram.Rect) (time, lane int){
		"gitGraph":     func(r diagram.Rect) (int, int) { return r.X, r.Y },
		"gitGraph LR:": func(r diagram.Rect) (int, int) { return r.X, r.Y },
		"gitGraph TB:": func(r diagram.Rect) (int, int) { return r.Y, r.X },
		"gitGraph BT:": func(r diagram.Rect) (int, int) { return -r.Y, r.X },
	} {
		t.Run(header, func(t *testing.T) {
			nodes := image(t, read(t, strings.Replace(opening, "gitGraph", header, 1))).Nodes()
			last, onMain := 0, 0
			for i := range 7 {
				time, lane := along(nodes[fmt.Sprint("commit ", i+1)])
				if i == 0 {
					onMain = lane
				} else if time <= last {
					t.Errorf("commit %d is at %d, not after %d", i+1, time, last)
				}
				if develop := i == 2 || i == 3; develop != (lane > onMain) || !develop && lane != onMain {
					t.Errorf("commit %d is on the lane at %d, main is at %d", i+1, lane, onMain)
				}
				last = time
			}
		})
	}
}

func TestParallelCommitsStandSideBySide(t *testing.T) {
	text := "gitGraph\ncommit id:\"1\"\nbranch b\ncommit id:\"2\"\ncheckout main\ncommit id:\"3\"\n"
	if nodes := image(t, read(t, text)).Nodes(); nodes["2"].X >= nodes["3"].X {
		t.Errorf("got 2 at %d and 3 at %d, want them in the order of time", nodes["2"].X, nodes["3"].X)
	}
	nodes := image(t, read(t, "%%{init: {\"gitGraph\": {\"parallelCommits\": true}}}%%\n"+text)).Nodes()
	if nodes["2"].X != nodes["3"].X || nodes["1"].X >= nodes["2"].X {
		t.Errorf("got 1, 2 and 3 at %d, %d and %d, want the last two at one place", nodes["1"].X, nodes["2"].X, nodes["3"].X)
	}
}

func TestEachKindOfCommitHasItsSign(t *testing.T) {
	d := gitgraph.Diagram{BranchNames: gitgraph.Hidden, Branches: []string{"a", "b"}, Commits: []gitgraph.Commit{
		{ID: "1", Branch: "a"}, {ID: "2", Branch: "b", Kind: gitgraph.Reverse}, {ID: "3", Branch: "a", Kind: gitgraph.Highlight},
		{ID: "4", Branch: "a", Parents: []string{"3", "2"}}, {ID: "5", Branch: "b", Parents: []string{"2", "3"}, Kind: gitgraph.Picked},
	}}
	for characters, want := range map[terminal.Characters]string{terminal.Unicode: "●x█◉o", terminal.ASCII: "*x#@o"} {
		drawn, err := terminal.Render(t.Context(), d, terminal.Options{Characters: characters})
		if err != nil {
			t.Fatal(err)
		}
		var got strings.Builder
		for _, c := range d.Commits {
			at := drawn.Nodes[c.ID]
			got.WriteRune([]rune(drawn.Lines[at.Y])[at.X])
		}
		if got.String() != want {
			t.Errorf("got the signs %q, want %q in\n%s", got.String(), want, strings.Join(drawn.Lines, "\n"))
		}
	}
	var shapes []diagram.Shape
	for _, b := range image(t, d).Boxes {
		shapes = append(shapes, b.Shape)
	}
	slices.Sort(shapes)
	if got := len(slices.Compact(shapes)); got != 4 {
		t.Errorf("got %d shapes, want 4, where only the crossed commit shares that of a normal one", got)
	}
}

func TestNarrowTerminalHasOneCommitInEachRow(t *testing.T) {
	d := read(t, "gitGraph\ncommit id:\"first\"\nbranch b\ncommit id:\"second\" tag:\"v1\"\ncheckout main\nmerge b id:\"third\"\n")
	got := strings.Join(rows(t, d, 24), "\n")
	want := "main\n╎   b\n╎   ╎\n●   ╎   first\n├───┤\n│   ●   second [v1]\n├───┤\n◉   ╎   third"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// tangled has every way in which a commit can follow another one: far back on the same lane, across several lanes, past
// newer commits on both lanes, and picked twice from one place.
const tangled = `gitGraph
title A graph with many ways
commit id:"A"
branch b
checkout main
commit id:"B"
merge b id:"same lane"
branch c order: 4
commit id:"C1"
checkout main
commit id:"D"
checkout c
commit id:"C2"
checkout main
cherry-pick id:"C1"
checkout b
commit id:"X"
checkout c
merge b
commit id:"C3 with a long label that goes on" tag:"a long tag that has to be wrapped" tag:"t2"
branch d order: 2
commit id:"E" type:HIGHLIGHT
checkout b
merge main
cherry-pick id:"C1" tag:"p1" tag:"p2"
checkout d
cherry-pick id:"X"
checkout main
merge c type:REVERSE
merge d
checkout c
merge main
`

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// stretch is the rectangle around a level or upright part of a line, one unit wide.
func stretch(a, b diagram.Point) diagram.Rect {
	return diagram.Rect{X: min(a.X, b.X), Y: min(a.Y, b.Y), Width: max(a.X-b.X, b.X-a.X) + 1, Height: max(a.Y-b.Y, b.Y-a.Y) + 1}
}

func touches(p diagram.Point, r diagram.Rect) bool {
	return r.X <= p.X && p.X <= r.X+r.Width && r.Y <= p.Y && p.Y <= r.Y+r.Height
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for _, header := range []string{"gitGraph", "gitGraph TB:", "gitGraph BT:", "%%{init: {\"gitGraph\": {\"parallelCommits\": true}}}%%\ngitGraph"} {
		d := read(t, strings.Replace(tangled, "gitGraph", header, 1))
		t.Run(header, func(t *testing.T) {
			s := image(t, d)
			nodes := s.Nodes()
			whole := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
			within := func(what string, r diagram.Rect) {
				if r.X < 0 || r.Y < 0 || r.X+r.Width > whole.Width || r.Y+r.Height > whole.Height {
					t.Errorf("%s at %v is outside %v", what, r, s.Size)
				}
			}
			for i, x := range s.Texts {
				within(x.Lines[0], x.Rect)
				for _, o := range s.Texts[i+1:] {
					if overlap(x.Rect, o.Rect) {
						t.Errorf("%q covers %q", x.Lines, o.Lines)
					}
				}
			}
			for i, b := range s.Boxes {
				within(b.ID, b.Rect)
				for _, o := range s.Boxes[i+1:] {
					if overlap(b.Rect, o.Rect) {
						t.Errorf("%s covers %s", b.ID, o.ID)
					}
				}
			}
			links := 0
			for _, l := range s.Lines {
				if l.From == "" {
					continue
				}
				links++
				if !touches(l.Points[0], nodes[l.From]) || !touches(l.Points[len(l.Points)-1], nodes[l.To]) {
					t.Errorf("%s goes from %v to %v, not from %v to %v", l.ID, l.Points[0], l.Points[len(l.Points)-1], nodes[l.From], nodes[l.To])
				}
				for i, p := range l.Points[1:] {
					if p.X != l.Points[i].X && p.Y != l.Points[i].Y {
						t.Errorf("%s is slanted from %v to %v", l.ID, l.Points[i], p)
					}
					part := stretch(l.Points[i], p)
					within(l.ID, part)
					for id, r := range nodes {
						if id != l.From && id != l.To && overlap(part, r) {
							t.Errorf("%s runs through %s", l.ID, id)
						}
					}
					for _, x := range s.Texts {
						if overlap(part, x.Rect) {
							t.Errorf("%s runs through the text %q", l.ID, x.Lines)
						}
					}
				}
			}
			want := 0
			for _, c := range d.Commits {
				want += len(c.Parents)
			}
			if links != want {
				t.Errorf("got %d links, want %d", links, want)
			}
			if again := image(t, d); !reflect.DeepEqual(again, s) {
				t.Error("a second drawing differs")
			}
		})
	}
}

func TestEveryTextIsDrawn(t *testing.T) {
	d := read(t, tangled)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for name, shown := range map[string]string{
		"SVG": string(page.Data), "wide terminal": strings.Join(rows(t, d, 0), "\n"), "narrow terminal": strings.Join(rows(t, d, 30), "\n"),
	} {
		for word := range strings.FieldsSeq("main A B same lane C1 D C2 cherry-pick:C1 X C3 with a long label that goes on tag has to be wrapped t2 E p1 p2 cherry-pick:X many ways") {
			if !strings.Contains(shown, word) {
				t.Errorf("%s does not show %q", name, word)
			}
		}
	}
	for _, line := range rows(t, d, 40) {
		if n := len([]rune(line)); n > 40 {
			t.Errorf("the row %q has %d columns, want at most 40", line, n)
		}
	}
}

func TestManyBranchesAndCommitsAreDrawn(t *testing.T) {
	d := gitgraph.Diagram{Placement: gitgraph.AfterParents, Commits: []gitgraph.Commit{commit("root", "branch 0")}}
	for i := range 300 {
		d.Branches = append(d.Branches, fmt.Sprint("branch ", i))
	}
	for i := range 2000 {
		parents := []string{d.Commits[i*7/8].ID}
		if other := d.Commits[i/2].ID; other != parents[0] {
			parents = append(parents, other)
		}
		d.Commits = append(d.Commits, commit(fmt.Sprint(i), d.Branches[i*31%300], parents...))
	}
	image(t, d)
	for _, direction := range []diagram.Direction{diagram.Left, diagram.Down} {
		d.Direction = direction
		image(t, d)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, opening), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestGraphToTheLeftKeepsNamesAndLabels(t *testing.T) {
	d := gitgraph.Diagram{Direction: diagram.Left, Branches: []string{"main"}, Commits: []gitgraph.Commit{
		commit("abcdef", "main"), commit("uvwxyz", "main", "abcdef"),
	}}
	drawn := strings.Join(rows(t, d, 0), "\n")
	for _, want := range []string{"main", "abcdef", "uvwxyz"} {
		if !strings.Contains(drawn, want) {
			t.Errorf("%q is missing in\n%s", want, drawn)
		}
	}
}

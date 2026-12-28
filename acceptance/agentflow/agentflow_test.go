package agentflow_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) flowchart.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if _, ignored := errors.AsType[*mermaid.IgnoredError](err); err != nil && !ignored {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(flowchart.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a flowchart.Diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d flowchart.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d flowchart.Diagram, width int) string {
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

func inside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
	for _, b := range s.Boxes {
		if !holds(size, b.Rect) {
			t.Errorf("%q at %v is outside %v", b.ID, b.Rect, s.Size)
		}
	}
	for i, x := range s.Texts {
		if !holds(size, x.Rect) {
			t.Errorf("%q at %v is outside %v", x.Lines, x.Rect, s.Size)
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

type refusal struct {
	text         string
	line, column int
	reason       mermaid.Reason
}

func expectRefusals(t *testing.T, cases map[string]refusal) {
	t.Helper()
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestSeveralCallersGetTheSameDrawing(t *testing.T) {
	d := read(t, everything)
	want := image(t, d, 600)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if !reflect.DeepEqual(image(t, d, 600), want) {
				t.Error("a drawing differs")
			}
		})
	}
	group.Wait()
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, everything), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

const documented = "agentflow TB\n" + `  connector llm["LLM API"]
  llm@{ protocol: "http", endpoint: "https://api.example.com/chat" }

  flow coffee_team["Coffee Team"]
    city["city"]@{ shape: input, value: "Stockholm" }

    flow researcher["Researcher"]
      research["research_location"]@{ shape: tool, params: "city :: String", returns: "Report" }
      write["write_copy"]@{ shape: tool, connectorRef: "llm.chat", returns: "CoffeeCopy" }
      city --> research --> write
    end
    researcher@{ instruction: "Research the city and draft English coffee copy citing sources." }

    flow designer["Designer"]
      render["generate_html"]@{ shape: tool, connectorRef: "llm.chat", returns: "String" }
      brand["Nordic Brand Guide"]@{ shape: refdoc }
      render -.- brand
    end

    researcher --> designer
  end
`

const everything = `agentflow TB
  connector smtp["Mail server"]
  global
    guide["Tone guide for all agents"]@{ shape: refdoc }
  end
  flow triage["Triage"]
    mail["Mail"]@{ shape: input } --> sort["Sort the mail by subject"]
    sort -.- guide
  end
  flow answer["Answer"]
    search["search_orders"]@{ shape: tool } --x ask["Ask the customer"]
    search --> refund["Refund?"]@{ shape: decision }
    refund -- yes --> reply["Send reply"]@{ shape: action }
  end
  flow audit["Audit"]@{ view: collapsed }
    log --> review
  end
  sort --> search
  reply --> log
`

type node struct {
	id, label, flow string
	shape           flowchart.Shape
}

// outlineOf lists the nodes with the flow that each is in, and the flows as "parent/flow".
func outlineOf(d flowchart.Diagram) (nodes []node, flows []string) {
	var walk func(parent string, in []flowchart.Node, below []flowchart.Container)
	walk = func(parent string, in []flowchart.Node, below []flowchart.Container) {
		for _, n := range in {
			nodes = append(nodes, node{n.ID, n.Label, parent, n.Shape})
		}
		for _, c := range below {
			flows = append(flows, parent+"/"+c.ID)
			walk(c.ID, c.Nodes, c.Containers)
		}
	}
	walk("", d.Nodes, d.Containers)
	return nodes, flows
}

func expect(t *testing.T, d flowchart.Diagram, nodes []node, flows []string, edges []flowchart.Edge) {
	t.Helper()
	gotNodes, gotFlows := outlineOf(d)
	order := func(a, b node) int { return strings.Compare(a.id, b.id) }
	slices.SortFunc(gotNodes, order)
	slices.SortFunc(nodes, order)
	if !slices.Equal(gotNodes, nodes) {
		t.Errorf("got the nodes\n%+v, want\n%+v", gotNodes, nodes)
	}
	if !slices.Equal(gotFlows, flows) {
		t.Errorf("got the flows %q, want %q", gotFlows, flows)
	}
	if !slices.Equal(d.Edges, edges) {
		t.Errorf("got the edges\n%+v, want\n%+v", d.Edges, edges)
	}
}

func sequence(from, to string) flowchart.Edge {
	return flowchart.Edge{From: from, To: to, Head: flowchart.HeadArrow}
}

func reference(from, to string) flowchart.Edge {
	return flowchart.Edge{From: from, To: to, Line: flowchart.Dotted, Head: flowchart.HeadNone}
}

func failure(from, to string) flowchart.Edge {
	return flowchart.Edge{From: from, To: to, Head: flowchart.HeadCross}
}

func labelled(e flowchart.Edge, label string) flowchart.Edge {
	e.Label = label
	return e
}

func TestDocumentedExamplesAreDrawn(t *testing.T) {
	for name, c := range map[string]struct {
		text  string
		nodes []node
		flows []string
		edges []flowchart.Edge
	}{
		"basic": {
			text: `agentflow TB
  flow reviewer["Review Agent"]
    changes["Gather changes"]@{ shape: input }
    analyse["Analyse diff"]@{ shape: task }
    lint["run_linter"]@{ shape: tool }
    ok["Clean?"]@{ shape: decision }

    changes --> analyse --> lint --> ok
  end
`,
			nodes: []node{
				{"changes", "Gather changes", "reviewer", flowchart.Parallelogram},
				{"analyse", "Analyse diff", "reviewer", flowchart.Rounded},
				{"lint", "run_linter", "reviewer", flowchart.Subroutine},
				{"ok", "Clean?", "reviewer", flowchart.Diamond},
			},
			flows: []string{"/reviewer"},
			edges: []flowchart.Edge{sequence("changes", "analyse"), sequence("analyse", "lint"), sequence("lint", "ok")},
		},
		"shapes": {
			text: `agentflow LR
  brief["Brief"]@{ shape: input }
  draft["Draft copy"]@{ shape: task }
  spellcheck["spell_check"]@{ shape: tool }
  guide["Style guide"]@{ shape: refdoc }
  publish["Publish"]@{ shape: action }

  brief --> draft --> spellcheck --> publish
  draft -.- guide
`,
			nodes: []node{
				{"brief", "Brief", "", flowchart.Parallelogram},
				{"draft", "Draft copy", "", flowchart.Rounded},
				{"spellcheck", "spell_check", "", flowchart.Subroutine},
				{"guide", "Style guide", "", flowchart.LinedDocument},
				{"publish", "Publish", "", flowchart.Hexagon},
			},
			edges: []flowchart.Edge{
				sequence("brief", "draft"), sequence("draft", "spellcheck"), sequence("spellcheck", "publish"),
				reference("draft", "guide"),
			},
		},
		"edges": {
			text: `agentflow TB
  check["Tests pass?"]@{ shape: decision }
  ship["Ship it"]@{ shape: action }
  fix["Fix the build"]@{ shape: task }
  logs["Build logs"]@{ shape: refdoc }

  check -- yes --> ship
  check -- no --> fix
  fix --x check
  fix -.- logs
`,
			nodes: []node{
				{"check", "Tests pass?", "", flowchart.Diamond},
				{"ship", "Ship it", "", flowchart.Hexagon},
				{"fix", "Fix the build", "", flowchart.Rounded},
				{"logs", "Build logs", "", flowchart.LinedDocument},
			},
			edges: []flowchart.Edge{
				labelled(sequence("check", "ship"), "yes"), labelled(sequence("check", "fix"), "no"),
				failure("fix", "check"), reference("fix", "logs"),
			},
		},
		"flows": {
			text: `agentflow TB
  flow team["Content Team"]
    flow researcher["Researcher"]
      gather["Gather sources"]@{ shape: task }
    end

    flow writer["Writer"]
      compose["Compose draft"]@{ shape: task }
    end

    researcher --> writer
  end
`,
			nodes: []node{
				{"gather", "Gather sources", "researcher", flowchart.Rounded},
				{"compose", "Compose draft", "writer", flowchart.Rounded},
			},
			flows: []string{"/team", "team/researcher", "team/writer"},
			edges: []flowchart.Edge{sequence("researcher", "writer")},
		},
		"global": {
			text: `agentflow TB
  global
    corpus["Shared corpus"]@{ shape: refdoc }
  end

  flow summariser["Summariser"]
    summarise["Summarise"]@{ shape: task }
    summarise -.- corpus
  end

  flow indexer["Indexer"]
    index["Build index"]@{ shape: task }
    index -.- corpus
  end
`,
			nodes: []node{
				{"corpus", "Shared corpus", "", flowchart.LinedDocument},
				{"summarise", "Summarise", "summariser", flowchart.Rounded},
				{"index", "Build index", "indexer", flowchart.Rounded},
			},
			flows: []string{"/summariser", "/indexer"},
			edges: []flowchart.Edge{reference("summarise", "corpus"), reference("index", "corpus")},
		},
		"collapsed": {
			text: `agentflow TB
  flow intake["Intake"]
    receive["Receive request"]@{ shape: input }
  end

  flow processing["Processing"]
    validate["Validate"]@{ shape: task }
    enrich["Enrich"]@{ shape: task }
    validate --> enrich
  end
  processing@{ view: "collapsed" }

  flow output["Output"]
    publish["Publish"]@{ shape: action }
  end

  receive --> validate
  enrich --> publish
`,
			nodes: []node{
				{"receive", "Receive request", "intake", flowchart.Parallelogram},
				{"processing", "Processing\n2 steps", "", flowchart.StackedRectangle},
				{"publish", "Publish", "output", flowchart.Hexagon},
			},
			flows: []string{"/intake", "/output"},
			edges: []flowchart.Edge{sequence("receive", "processing"), sequence("processing", "publish")},
		},
		"connector": {
			text: `agentflow LR
  connector github["GitHub API"]
  github@{ protocol: "http", endpoint: "https://api.github.com" }

  title["Issue title"]@{ shape: input }
  create["create_issue"]@{ shape: tool, connectorRef: "github.create_issue" }

  title --> create
`,
			nodes: []node{
				{"github", "«connector»\nGitHub API", "", flowchart.Rectangle},
				{"title", "Issue title", "", flowchart.Parallelogram},
				{"create", "create_issue", "", flowchart.Subroutine},
			},
			edges: []flowchart.Edge{sequence("title", "create")},
		},
		"worked example": {
			text: documented,
			nodes: []node{
				{"llm", "«connector»\nLLM API", "", flowchart.Rectangle},
				{"city", "city", "researcher", flowchart.Parallelogram},
				{"research", "research_location", "researcher", flowchart.Subroutine},
				{"write", "write_copy", "researcher", flowchart.Subroutine},
				{"render", "generate_html", "designer", flowchart.Subroutine},
				{"brand", "Nordic Brand Guide", "designer", flowchart.LinedDocument},
			},
			flows: []string{"/coffee_team", "coffee_team/researcher", "coffee_team/designer"},
			edges: []flowchart.Edge{
				sequence("city", "research"), sequence("research", "write"), reference("render", "brand"),
				sequence("researcher", "designer"),
			},
		},
		"configuration": {
			text:  "---\nconfig:\n  agentflow:\n    nodeSpacing: 70\n    rankSpacing: 70\n---\nagentflow TB\n  a[\"A\"] --> b[\"B\"]\n",
			nodes: []node{{"a", "A", "", flowchart.Rounded}, {"b", "B", "", flowchart.Rounded}},
			edges: []flowchart.Edge{sequence("a", "b")},
		},
		"layout": {
			text:  "---\nconfig:\n  layout: elk\n---\nagentflow TB\n  flow tools[\"Tools\"]\n    a[\"a\"]@{ shape: tool }\n    b[\"b\"]@{ shape: tool }\n  end\n",
			nodes: []node{{"a", "a", "tools", flowchart.Subroutine}, {"b", "b", "tools", flowchart.Subroutine}},
			flows: []string{"/tools"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := read(t, c.text)
			expect(t, d, c.nodes, c.flows, c.edges)
			inside(t, image(t, d, 0))
		})
	}
}

func TestMetadataThatIsNotDrawnHasNoEffect(t *testing.T) {
	plain := read(t, "agentflow\nflow a[A]\nb[B] e1@--> c\nend\nconnector d[D]\n")
	for name, text := range map[string]string{
		"after a node": "agentflow\nflow a[A]\nb[B]@{ model: large, instruction: \"Say {hello}, end\", retry: 2 } e1@--> c\nend\nconnector d[D]\n",
		"in statements": "agentflow\nflow a[A]\nb[B] e1@--> c\nend\nconnector d[D]\n" +
			"a@{ model: large }\nb@{ value: 1 }\nd@{ protocol: http }\ne1@{ animate: true, note: x }\n",
		"a list in a line":           "agentflow\nflow a[A]\nb[B]@{ tools: [read, \"write }\"] } e1@--> c\nend\nconnector d[D]\n",
		"lists and objects in lines": "agentflow\nflow a[A]\nb[B]@{\n  tools:\n    - read\n    - label: wrong\n  retry:\n    shape: circle\n  model: large\n} e1@--> c\nend\nconnector d[D]\n",
		"a text of several lines":    "agentflow\nflow a[A]\nb[B]@{\n  instruction: |\n    Read the text.\n    label: wrong\n  model: large\n} e1@--> c\nend\nconnector d[D]\n",
		"comments between keys":      "agentflow\nflow a[A]\nb[B]@{\n  %% for all\n  model: large\n} e1@--> c %% d\nend\nconnector d[D]\n",
		"percent signs":              "agentflow\nflow a[A]\nb[B]@{ endpoint: https://example.com/%%20a, note: \"} %% x\" } e1@--> c\nend\nconnector d[D]\n",
		"comments":                   "agentflow %% agents\nflow a[A] %% a flow\nb[B] e1@--> c\nend\nconnector d[D]\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, text); !reflect.DeepEqual(got, plain) {
				t.Errorf("got\n%+v, want\n%+v", got, plain)
			}
		})
	}
}

func TestLabelAndShapeInMetadataAreDrawn(t *testing.T) {
	d := read(t, "agentflow-beta LR\nflow f@{ label: Team }\na@{\n  label: \"Read mail\"\n  shape: cyl\n}\nb{Ready?}\nend\n")
	expect(t, d, []node{{"a", "Read mail", "f", flowchart.Cylinder}, {"b", "Ready?", "f", flowchart.Diamond}}, []string{"/f"}, nil)
	if d.Direction != diagram.Right || d.Containers[0].Label != "Team" {
		t.Errorf("got direction %v and the flow label %q, want right and Team", d.Direction, d.Containers[0].Label)
	}
}

func TestCollapsedFlowTakesTheEdgesOfItsSteps(t *testing.T) {
	d := read(t, `agentflow
flow outer[Outer]@{ view: collapsed }
  flow inner[Inner]@{ view: collapsed }
    a e1@--> b
  end
  c --> inner
  outer --> a
end
x --> a & b
x --x inner
c -.- y
flow one@{ view: collapsed }
  z
end
linkStyle 3 stroke:#ff0000
`)
	styled := sequence("x", "outer")
	styled.Style = d.Edges[0].Style
	if styled.Style == (diagram.Style{}) {
		t.Error("the edge of linkStyle 3 has no style")
	}
	expect(t, d, []node{
		{"outer", "Outer\n3 steps", "", flowchart.StackedRectangle}, {"x", "", "", flowchart.Rounded},
		{"y", "", "", flowchart.Rounded}, {"one", "one\n1 step", "", flowchart.StackedRectangle},
	}, nil, []flowchart.Edge{styled, sequence("x", "outer"), failure("x", "outer"), reference("outer", "y")})
	inside(t, image(t, d, 0))
}

func TestNodeWithTheIDOfAFlowIsTheFlow(t *testing.T) {
	d := read(t, "agentflow\na[Node]\nflow a[Flow]\nb\nend\na[Node] --> c\n")
	expect(t, d, []node{{"b", "", "a", flowchart.Rounded}, {"c", "", "", flowchart.Rounded}}, []string{"/a"}, []flowchart.Edge{sequence("a", "c")})
	if got := d.Containers[0].Label; got != "Flow" {
		t.Errorf("got the flow label %q, want Flow", got)
	}
}

func TestGlobalNodeStaysOutOfFlowsThatNameItFirst(t *testing.T) {
	d := read(t, "agentflow\nflow f\na -.- g\nglobal\ng\nend\nend\n")
	expect(t, d, []node{{"a", "", "f", flowchart.Rounded}, {"g", "", "", flowchart.Rounded}}, []string{"/f"}, []flowchart.Edge{reference("a", "g")})
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	expectRefusals(t, map[string]refusal{
		"unknown shape":              {"agentflow\na@{ shape: robot }\n", 2, 5, mermaid.Unsupported},
		"unknown view":               {"agentflow\nflow a@{ view: open }\nend\n", 2, 10, mermaid.Unsupported},
		"thick line":                 {"agentflow\na ==> b\n", 2, 3, mermaid.Syntax},
		"line without an end":        {"agentflow\na --- b\n", 2, 3, mermaid.Syntax},
		"line with two arrows":       {"agentflow\na <--> b\n", 2, 3, mermaid.Syntax},
		"dotted arrow":               {"agentflow\na -.-> b\n", 2, 3, mermaid.Syntax},
		"subgraph":                   {"agentflow\n  subgraph a\nend\n", 2, 3, mermaid.Syntax},
		"click":                      {"agentflow\na\nclick a \"https://example.com\"\n", 3, 1, mermaid.Unsupported},
		"flow without an end":        {"agentflow\nflow a\nb\n", 2, 1, mermaid.Syntax},
		"flow without a name":        {"agentflow\nflow [A]\nend\n", 2, 6, mermaid.Syntax},
		"end without a flow":         {"agentflow\nend\n", 2, 1, mermaid.Syntax},
		"global without an end":      {"agentflow\nglobal\nb\n", 2, 1, mermaid.Syntax},
		"global with a name":         {"agentflow\nglobal a\nend\n", 2, 8, mermaid.Syntax},
		"flow in global":             {"agentflow\nglobal\nflow a\nend\nend\n", 3, 1, mermaid.Syntax},
		"edge of a connector":        {"agentflow\nconnector a --> b\n", 2, 13, mermaid.Syntax},
		"metadata without an end":    {"agentflow\na@{ shape: tool\n", 2, 16, mermaid.Syntax},
		"object between braces":      {"agentflow\na@{ retry: {max: 2} }\n", 2, 12, mermaid.Syntax},
		"label in Markdown":          {"agentflow\na@{ label: \"**x**\", labelType: markdown }\n", 2, 21, mermaid.Unsupported},
		"metadata that is no object": {"agentflow\na@{ tool }\n", 2, 10, mermaid.Syntax},
		"unknown setting":            {"---\nconfig:\n  agentflow:\n    agents: 2\n---\nagentflow\na\n", 4, 5, mermaid.Unsupported},
	})
}

func TestFlowsHoldTheirStepsAtEachWidth(t *testing.T) {
	d := read(t, everything)
	for _, width := range []int{0, 1200, 700, 420} {
		s := image(t, d, width)
		inside(t, s)
		at := map[string]diagram.Rect{}
		for _, b := range s.Boxes {
			at[b.ID] = b.Rect
		}
		for step, flow := range map[string]string{"mail": "triage", "sort": "triage", "search": "answer", "reply": "answer"} {
			if !holds(at[flow], at[step]) {
				t.Errorf("width %d: %s at %v is outside %s at %v", width, step, at[step], flow, at[flow])
			}
		}
		for _, flow := range []string{"triage", "answer"} {
			if cover(at[flow], at["guide"]) {
				t.Errorf("width %d: the global node is in %s", width, flow)
			}
		}
	}
}

func TestTerminalTellsRolesAndLinesApart(t *testing.T) {
	got := rows(t, read(t, everything), 100)
	for _, want := range []string{
		"▱ Mail", "▥ search_orders", "◇ Refund?", "⬡ Send reply", "▧ Tone guide", "❏ Audit", "2 steps", "«connector»", "┆", "×", "yes",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
	for _, hidden := range []string{"log", "review"} {
		if strings.Contains(got, hidden) {
			t.Errorf("%q is a step of a collapsed flow, but it is in\n%s", hidden, got)
		}
	}
}

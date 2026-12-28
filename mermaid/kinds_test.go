package mermaid_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
	"github.com/jacoelho/lines/diagram/entity"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/diagram/sequence"
	"github.com/jacoelho/lines/diagram/state"
	"github.com/jacoelho/lines/mermaid"
)

func TestParseBuildsTheDiagramThatTheTextDescribes(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want diagram.Diagram
	}{
		"class members in a block, on a line and after a colon": {
			"classDiagram\n  class A[\"The A\"] {\n    int x\n    run() bool\n  }\n  class B { int y }\n  B : stop()\n",
			class.Diagram{Classes: []class.Class{
				{ID: "A", Label: "The A", Attributes: []string{"int x"}, Methods: []string{"run() bool"}},
				{ID: "B", Attributes: []string{"int y"}, Methods: []string{"stop()"}},
			}},
		},
		"title that is only a comment": {
			"---\ntitle: # draft\n---\nclassDiagram\n  class A\n", class.Diagram{Classes: []class.Class{{ID: "A"}}},
		},
		"settings below a comment": {
			"---\nconfig: # ours\n  sequence: # rows\n    mirrorActors: false\n---\nsequenceDiagram\n  participant A\n",
			sequence.Diagram{Rows: sequence.TopOnly, Participants: []sequence.Participant{{ID: "A"}}},
		},
		"flowchart with a space before the first semicolon": {
			"graph ;A-->B",
			flowchart.Diagram{Nodes: []flowchart.Node{{ID: "A"}, {ID: "B"}}, Edges: []flowchart.Edge{{From: "A", To: "B"}}},
		},
		"class with type parameters": {
			"classDiagram\n  class Box~T~\n  Box~T~ --> Item\n",
			class.Diagram{
				Classes:   []class.Class{{ID: "Box", Label: "Box<T>"}, {ID: "Item"}},
				Relations: []class.Relation{{From: "Box", To: "Item", ToEnd: class.UsedEnd}},
			},
		},
		"class text with tildes": {
			"classDiagram\n  class Shop[\"Shop~T~\"] {\n    +List~List~int~~ all\n    +List~m²~items\n    +find() Map~K,V~\n    ~Order()\n  }\n  class `A~B~`\n",
			class.Diagram{Classes: []class.Class{
				{ID: "Shop", Label: "Shop<T>", Attributes: []string{"+List<List<int>> all", "+List<m²>items"}, Methods: []string{"+find() Map<K,V>", "~Order()"}},
				{ID: "A~B~", Label: "A<B>"},
			}},
		},
		"class notes": {
			"classDiagram\n  note \"free<br>text\"\n  note for A \"one\\ntwo\"\n  namespace n {\n    class A\n    note \"inside\"\n  }\n",
			class.Diagram{
				Namespaces: []class.Namespace{{ID: "n", Classes: []class.Class{{ID: "A"}}, Notes: []class.Note{{Text: "inside"}}}},
				Notes:      []class.Note{{Text: "free\ntext"}, {Class: "A", Text: "one\ntwo"}},
			},
		},
		"class annotation on the line of the class": {
			"classDiagram\n  class A <<interface>>\n  class B[\"The B\"] << service >> {\n    run()\n  }\n",
			class.Diagram{Classes: []class.Class{
				{ID: "A", Annotation: "interface"}, {ID: "B", Label: "The B", Annotation: "service", Methods: []string{"run()"}},
			}},
		},
		"class annotation on its own line": {
			"classDiagram\n  <<service>> A\n",
			class.Diagram{Classes: []class.Class{{ID: "A", Annotation: "service"}}},
		},
		"class relations with the sign on either side": {
			"classDiagram\n  A <|-- B\n  B --|> A\n  A \"1\" o-- \"2\" B : has\n  A ..|> B\n  A <|--|> B\n  A *.. B\n",
			class.Diagram{
				Classes: []class.Class{{ID: "A"}, {ID: "B"}},
				Relations: []class.Relation{
					{From: "A", To: "B", FromEnd: class.ParentEnd},
					{From: "B", To: "A", ToEnd: class.ParentEnd},
					{From: "A", To: "B", FromEnd: class.AggregateEnd, Label: "has", FromMultiplicity: "1", ToMultiplicity: "2"},
					{From: "A", To: "B", Line: class.Dotted, ToEnd: class.ParentEnd},
					{From: "A", To: "B", FromEnd: class.ParentEnd, ToEnd: class.ParentEnd},
					{From: "A", To: "B", Line: class.Dotted, FromEnd: class.CompositeEnd},
				},
			},
		},
		"class in a namespace after a relation names it": {
			"classDiagram\n  A --> B\n  namespace n {\n    class B\n  }\n",
			class.Diagram{
				Classes:    []class.Class{{ID: "A"}},
				Namespaces: []class.Namespace{{ID: "n", Classes: []class.Class{{ID: "B"}}}},
				Relations:  []class.Relation{{From: "A", To: "B", ToEnd: class.UsedEnd}},
			},
		},
		"class namespaces by name and by place": {
			"classDiagram\n  namespace Shop.Orders.Web {\n    class Page\n  }\n  namespace Shop {\n    namespace Orders[\"All orders\"] {\n      class Order\n    }\n    class Till\n  }\n",
			class.Diagram{Namespaces: []class.Namespace{{
				ID: "Shop", Classes: []class.Class{{ID: "Till"}},
				Namespaces: []class.Namespace{{
					ID: "Shop.Orders", Label: "All orders", Classes: []class.Class{{ID: "Order"}},
					Namespaces: []class.Namespace{{ID: "Shop.Orders.Web", Label: "Web", Classes: []class.Class{{ID: "Page"}}}},
				}},
			}}},
		},
		"class namespaces with one name in two places": {
			"classDiagram\n  namespace A {\n    namespace X {\n      class P\n    }\n  }\n  namespace B {\n    namespace X {\n      class Q\n    }\n  }\n",
			class.Diagram{Namespaces: []class.Namespace{
				{ID: "A", Namespaces: []class.Namespace{{ID: "A.X", Label: "X", Classes: []class.Class{{ID: "P"}}}}},
				{ID: "B", Namespaces: []class.Namespace{{ID: "B.X", Label: "X", Classes: []class.Class{{ID: "Q"}}}}},
			}},
		},
		"class namespaces beside each other": {
			"---\nconfig:\n  class:\n    hierarchicalNamespaces: false\n---\nclassDiagram\n  namespace Shop.Orders.Web {\n    class Page\n  }\n  namespace Shop {\n    class Till\n  }\n",
			class.Diagram{Namespaces: []class.Namespace{
				{ID: "Shop.Orders.Web", Classes: []class.Class{{ID: "Page"}}},
				{ID: "Shop", Classes: []class.Class{{ID: "Till"}}},
			}},
		},
		"class with the ID of a namespace around it": {
			"classDiagram\n  namespace Shop.Orders {\n    class Shop\n    class Order\n  }\n  Shop --> Order\n  Shop : +open()\n  style Shop fill:#ff0000\n",
			class.Diagram{
				Namespaces: []class.Namespace{{ID: "Shop", Namespaces: []class.Namespace{{
					ID: "Shop.Orders", Label: "Orders", Classes: []class.Class{
						{ID: "Shop", Methods: []string{"+open()"}, Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}, {ID: "Order"},
					},
				}}}},
				Relations: []class.Relation{{From: "Shop", To: "Order", ToEnd: class.UsedEnd}},
			},
		},
		"relation to a class with the ID of a namespace": {
			"classDiagram\n  namespace Shop {\n    class Order\n  }\n  User --> Shop\n",
			class.Diagram{
				Classes:    []class.Class{{ID: "User"}, {ID: "Shop"}},
				Namespaces: []class.Namespace{{ID: "Shop", Classes: []class.Class{{ID: "Order"}}}},
				Relations:  []class.Relation{{From: "User", To: "Shop", ToEnd: class.UsedEnd}},
			},
		},
		"class with the name of a namespace that is not drawn": {
			"---\nconfig:\n  class:\n    hierarchicalNamespaces: false\n---\nclassDiagram\n  namespace Shop.Orders {\n    class Order\n    namespace Web[\"Pages\"] {\n      class Page\n    }\n  }\n  Shop --> Order\n",
			class.Diagram{
				Classes: []class.Class{{ID: "Shop"}},
				Namespaces: []class.Namespace{
					{ID: "Shop.Orders", Classes: []class.Class{{ID: "Order"}}},
					{ID: "Shop.Orders.Web", Label: "Pages", Classes: []class.Class{{ID: "Page"}}},
				},
				Relations: []class.Relation{{From: "Shop", To: "Order", ToEnd: class.UsedEnd}},
			},
		},
		"class styles": {
			"classDiagram\n  classDef hot fill:#ff0000\n  class A:::hot\n  class B\n  cssClass \"B,Typo\" hot\n  style Typo fill:#ff0000\n",
			class.Diagram{Classes: []class.Class{
				{ID: "A", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}, {ID: "B", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}},
			}},
		},
		"entity subgraphs": {
			"erDiagram\n  direction LR\n  D ||--o{ s : uses\n  subgraph s [Sales team]\n    direction TB\n    A {\n      int id\n    }\n" +
				"    subgraph \"In stock\"\n      B\n    end\n  end\n  A ||--|| B\n  style s fill:#fff\n",
			entity.Diagram{
				Direction: diagram.Right,
				Entities:  []entity.Entity{{ID: "D"}},
				Containers: []entity.Container{{
					ID: "s", Label: "Sales team", Direction: diagram.Down, Style: diagram.Style{Fill: diagram.RGB(255, 255, 255)},
					Entities:   []entity.Entity{{ID: "A", Attributes: []entity.Attribute{{Type: "int", Name: "id"}}}},
					Containers: []entity.Container{{ID: "In stock", Entities: []entity.Entity{{ID: "B"}}}},
				}},
				Relations: []entity.Relation{{From: "D", To: "s", ToCardinality: entity.ZeroOrMore, Label: "uses"}, {From: "A", To: "B"}},
			},
		},
		"entity with an alias, keys and a comment": {
			"erDiagram\n  direction LR\n  p[\"Person\"] {\n    int id PK, UK \"the number\"\n  }\n  \"Line item\" }|..|| p : \"belongs to\"\n",
			entity.Diagram{
				Direction: diagram.Right,
				Entities: []entity.Entity{
					{ID: "p", Label: "Person", Attributes: []entity.Attribute{
						{Type: "int", Name: "id", Keys: []entity.Key{entity.PrimaryKey, entity.UniqueKey}, Comment: "the number"},
					}},
					{ID: "Line item"},
				},
				Relations: []entity.Relation{{
					From: "Line item", To: "p", FromCardinality: entity.OneOrMore, ToCardinality: entity.ExactlyOne,
					Kind: entity.NonIdentifying, Label: "belongs to",
				}},
			},
		},
		"state with a description, a note block and a nested region": {
			"stateDiagram-v2\n  state \"Doing it\" as Do\n  [*] --> Do\n  note left of Do\n    one\n    two\n  end note\n  state Do {\n    A --> B\n  }\n",
			state.Diagram{
				States: []state.State{{ID: "Do", Label: "Doing it", Regions: []state.Region{{
					States: []state.State{{ID: "A"}, {ID: "B"}}, Transitions: []state.Transition{{From: "A", To: "B"}},
				}}}},
				Transitions: []state.Transition{{From: state.StartEnd, To: "Do"}},
				Notes:       []state.Note{{State: "Do", Text: "one\ntwo", Side: state.LeftOf}}},
		},
		"sequence participants, arrows and activation signs": {
			"---\nconfig:\n  sequence:\n    mirrorActors: false\n---\nsequenceDiagram\n  title: Talk\n  participant b as Bob\n  a->>+b: hi: you\n  b--x-a:\n  a-one->b: x\n",
			sequence.Diagram{
				Title: "Talk", Rows: sequence.TopOnly, Participants: []sequence.Participant{{ID: "b", Label: "Bob"}},
				Steps: []sequence.Step{
					sequence.Message{From: "a", To: "b", Text: "hi: you"},
					sequence.Activation{Participant: "b", Change: sequence.Start},
					sequence.Message{From: "b", To: "a", Line: sequence.Dotted, Head: sequence.HeadCross},
					sequence.Activation{Participant: "b", Change: sequence.End},
					sequence.Message{From: "a-one", To: "b", Text: "x", Head: sequence.HeadNone},
				},
			},
		},
		"sequence frames, notes and numbering": {
			"sequenceDiagram\n  autonumber\n  par one\n    loop\n      a->>b: x\n    end\n  and two\n    Note over a, b: both\n    note left of a: side\n  end\n",
			sequence.Diagram{
				Numbering: sequence.Numbered, Rows: sequence.TopAndBottom,
				Steps: []sequence.Step{sequence.Frame{Kind: sequence.Par, Sections: []sequence.Section{
					{Label: "one", Steps: []sequence.Step{sequence.Frame{Kind: sequence.Loop, Sections: []sequence.Section{
						{Steps: []sequence.Step{sequence.Message{From: "a", To: "b", Text: "x"}}},
					}}}},
					{Label: "two", Steps: []sequence.Step{
						sequence.Note{Over: []string{"a", "b"}, Text: "both"},
						sequence.Note{Over: []string{"a"}, Side: sequence.LeftOf, Text: "side"},
					}},
				}}},
			},
		},
		"sequence kinds of participant and groups": {
			"sequenceDiagram\n  box Aqua The shop\n    actor A as Ann\n    participant W@{ \"type\": \"boundary\", \"alias\": \"Web\" }\n  end\n  box rgba(255, 0, 0, 0.25)\n    participant D@{ \"type\" : \"database\" } as Store\n  end\n  box transparent Rest\n    participant Q@{ 'type': 'queue' }\n  end\n",
			sequence.Diagram{
				Rows: sequence.TopAndBottom,
				Participants: []sequence.Participant{
					{ID: "A", Label: "Ann", Kind: sequence.Actor}, {ID: "W", Label: "Web", Kind: sequence.Boundary},
					{ID: "D", Label: "Store", Kind: sequence.Database}, {ID: "Q", Kind: sequence.Queue},
				},
				Groups: []sequence.Group{
					{Label: "The shop", Participants: []string{"A", "W"}, Fill: diagram.RGB(0, 255, 255)},
					{Participants: []string{"D"}, Fill: diagram.RGB(255, 0, 0), Transparency: 75},
					{Label: "Rest", Participants: []string{"Q"}, Transparency: 100},
				},
			},
		},
		"sequence regions and heads": {
			"sequenceDiagram\n  rect rgb(0, 0, 255)\n    a-)b: wrap: open\n    rect\n      a--)b: nowrap:dotted\n    end\n  end\n  a<<->>b: both\n  a<<-->>b: wrapped: text\n",
			sequence.Diagram{Rows: sequence.TopAndBottom, Steps: []sequence.Step{
				sequence.Region{Fill: diagram.RGB(0, 0, 255), Steps: []sequence.Step{
					sequence.Message{From: "a", To: "b", Text: "open", Head: sequence.HeadOpen},
					sequence.Region{Steps: []sequence.Step{
						sequence.Message{From: "a", To: "b", Text: "dotted", Line: sequence.Dotted, Head: sequence.HeadOpen},
					}},
				}},
				sequence.Message{From: "a", To: "b", Text: "both", Tail: sequence.TailArrow},
				sequence.Message{From: "a", To: "b", Text: "wrapped: text", Line: sequence.Dotted, Tail: sequence.TailArrow},
			}},
		},
		"sequence participants that appear and end": {
			"sequenceDiagram\n  a->>b: x\n  create actor c as Carl\n  b->>c: hi\n  destroy b\n  a->>b: stop\n  destroy c\n  c->>a: bye\n",
			sequence.Diagram{
				Rows:         sequence.TopAndBottom,
				Participants: []sequence.Participant{{ID: "a"}, {ID: "b"}, {ID: "c", Label: "Carl", Kind: sequence.Actor}},
				Steps: []sequence.Step{
					sequence.Message{From: "a", To: "b", Text: "x"},
					sequence.Message{From: "b", To: "c", Text: "hi", Creates: true},
					sequence.Message{From: "a", To: "b", Text: "stop", Destroys: sequence.Receiver},
					sequence.Message{From: "c", To: "a", Text: "bye", Destroys: sequence.Sender},
				},
			},
		},
		"sequence numbers that start, step, stop and go on": {
			"%%{init: {'sequence': {'showSequenceNumbers': true}}}%%\nsequenceDiagram\n  a->>b: 1\n  autonumber 10 5\n  a->>b: 10\n  autonumber off\n  a->>b: hidden\n  autonumber\n  a->>b: 20\n",
			sequence.Diagram{Rows: sequence.TopAndBottom, Numbering: sequence.Numbered, Steps: []sequence.Step{
				sequence.Message{From: "a", To: "b", Text: "1"},
				sequence.Number{Start: 10, Step: 5},
				sequence.Message{From: "a", To: "b", Text: "10"},
				sequence.Number{},
				sequence.Message{From: "a", To: "b", Text: "hidden"},
				sequence.Number{Start: 20, Step: 5},
				sequence.Message{From: "a", To: "b", Text: "20"},
			}},
		},
		"sequence participant declared after its first use": {
			"sequenceDiagram\n  A->>B: x\n  participant B\n",
			sequence.Diagram{
				Rows: sequence.TopAndBottom, Participants: []sequence.Participant{{ID: "A"}, {ID: "B"}},
				Steps: []sequence.Step{sequence.Message{From: "A", To: "B", Text: "x"}},
			},
		},
		"sequence participant declared after others are used": {
			"sequenceDiagram\n  A->>B: x\n  participant C\n",
			sequence.Diagram{
				Rows: sequence.TopAndBottom, Participants: []sequence.Participant{{ID: "A"}, {ID: "B"}, {ID: "C"}},
				Steps: []sequence.Step{sequence.Message{From: "A", To: "B", Text: "x"}},
			},
		},
		"class with a label and type parameters": {
			"classDiagram\n  class A[\"My list\"]\n  class A~T~\n",
			class.Diagram{Classes: []class.Class{{ID: "A", Label: "My list"}}},
		},
		"state note with an empty line": {
			"stateDiagram-v2\n  A --> B\n  note right of A\n\n    one\n\n    two\n  end note\n",
			state.Diagram{
				States: []state.State{{ID: "A"}, {ID: "B"}}, Transitions: []state.Transition{{From: "A", To: "B"}},
				Notes: []state.Note{{State: "A", Text: "one\n\ntwo"}},
			},
		},
		"flowchart entities": {
			"flowchart\n  a[\"#section; #35;b #lt;\"]\n",
			flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a", Label: "#section; #b <"}}},
		},
		"state directions and comments": {
			"stateDiagram-v2\n  direction LR %% all\n  A --> B %% next\n  state B { %% inner\n    direction TB\n    C --> D : 5%% off\n" +
				"    --\n    direction RL\n    E\n  } %% end\n  note right of A\n    x %% y\n  end note\n  state \"a %% b\" as F %% z\n",
			state.Diagram{
				Direction: diagram.Right,
				States: []state.State{
					{ID: "A"},
					{ID: "B", Regions: []state.Region{
						{
							Direction: diagram.Down, States: []state.State{{ID: "C"}, {ID: "D"}},
							Transitions: []state.Transition{{From: "C", To: "D", Label: "5%% off"}},
						},
						{Direction: diagram.Left, States: []state.State{{ID: "E"}}},
					}},
					{ID: "F", Label: "a %% b"},
				},
				Transitions: []state.Transition{{From: "A", To: "B"}},
				Notes:       []state.Note{{State: "A", Text: "x %% y"}},
			},
		},
		"state kinds": {
			"stateDiagram\n  state f <<fork>>\n  state j [[join]]\n  state c <<choice>>\n",
			state.Diagram{States: []state.State{
				{ID: "f", Kind: state.Fork}, {ID: "j", Kind: state.Join}, {ID: "c", Kind: state.Choice},
			}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := mermaid.Parse(c.text, mermaid.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Diagram, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestParseRefusesWhatItCannotDraw(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		reason mermaid.Reason
		line   int
	}{
		"class lollipop":                    {"classDiagram\n  A ()-- B\n", mermaid.Unsupported, 2},
		"class note without quotes":         {"classDiagram\n  note text\n", mermaid.Syntax, 2},
		"class note for no class":           {"classDiagram\n  note for \"text\"\n", mermaid.Syntax, 2},
		"class note without a text":         {"classDiagram\n  class A\n  note for A\n", mermaid.Syntax, 3},
		"class annotation left open":        {"classDiagram\n  class A <<interface\n", mermaid.Syntax, 2},
		"class link":                        {"classDiagram\n  class A\n  link A \"https://example.com\"\n", mermaid.Unsupported, 3},
		"class block without an end":        {"classDiagram\n  A --> B\n  class A {\n", mermaid.Syntax, 3},
		"namespace with an empty part":      {"classDiagram\n  namespace A..B {\n  }\n", mermaid.Syntax, 2},
		"namespace setting":                 {"---\nconfig:\n  class:\n    hierarchicalNamespaces: no\n---\nclassDiagram\n  class A\n", mermaid.Unsupported, 4},
		"class namespace direction":         {"classDiagram\n  namespace N {\n    direction LR\n  }\n", mermaid.Unsupported, 3},
		"class text after a relation":       {"classDiagram\n  A --> B C\n", mermaid.Syntax, 2},
		"entity subgraph without an end":    {"erDiagram\n  subgraph a\n  A\n", mermaid.Syntax, 2},
		"entity subgraph opened twice":      {"erDiagram\n  subgraph a\n  end\n  subgraph a\n  end\n", mermaid.Syntax, 4},
		"entity subgraph of several words":  {"erDiagram\n  subgraph Customer Domain\n  end\n", mermaid.Syntax, 2},
		"entity subgraph with rows":         {"erDiagram\n  subgraph a\n  end\n  a {\n    int id\n  }\n", mermaid.Syntax, 4},
		"entity with rows as a subgraph":    {"erDiagram\n  a {\n    int id\n  }\n  subgraph a\n  end\n", mermaid.Syntax, 5},
		"entity unknown word":               {"erDiagram\n  A one to some B : has\n", mermaid.Syntax, 2},
		"entity unknown key":                {"erDiagram\n  A {\n    int id XK\n  }\n", mermaid.Syntax, 3},
		"entity unknown sign":               {"erDiagram\n  A |x--|| B : has\n", mermaid.Syntax, 2},
		"sequence half arrow":               {"sequenceDiagram\n  a-|\\b: x\n", mermaid.Unsupported, 2},
		"sequence link":                     {"sequenceDiagram\n  participant a\n  link a: Home @ https://example.com\n", mermaid.Unsupported, 3},
		"sequence menu":                     {"sequenceDiagram\n  participant a\n  links a: {\"Home\": \"https://example.com\"}\n", mermaid.Unsupported, 3},
		"sequence unknown type":             {"sequenceDiagram\n  participant a@{ \"type\": \"robot\" }\n", mermaid.Unsupported, 2},
		"sequence box of nobody":            {"sequenceDiagram\n  box Team\n  end\n", mermaid.Unsupported, 2},
		"sequence box left open":            {"sequenceDiagram\n  box Team\n  participant a\n", mermaid.Syntax, 2},
		"sequence box around a message":     {"sequenceDiagram\n  box Team\n  a->>b: x\n  end\n", mermaid.Syntax, 3},
		"sequence participant in two boxes": {"sequenceDiagram\n  box\n  actor a\n  end\n  box\n  actor a\n  end\n", mermaid.Syntax, 6},
		"sequence box of distant columns":   {"sequenceDiagram\n  a->>b: x\n  b->>c: x\n  box\n  actor a\n  actor c\n  end\n", mermaid.Unsupported, 4},
		"sequence region left open":         {"sequenceDiagram\n  rect red\n  a->>b: x\n", mermaid.Syntax, 2},
		"sequence region of no colour":      {"sequenceDiagram\n  rect nocolour\n  end\n", mermaid.Unsupported, 2},
		"sequence created and never used":   {"sequenceDiagram\n  a->>b: x\n  create actor c\n", mermaid.Syntax, 3},
		"sequence created twice":            {"sequenceDiagram\n  a->>b: x\n  create actor b\n  a->>b: y\n", mermaid.Syntax, 3},
		"sequence other message creates":    {"sequenceDiagram\n  create actor c\n  a->>b: x\n", mermaid.Syntax, 3},
		"sequence destroyed and used":       {"sequenceDiagram\n  destroy b\n  a->>b: x\n", mermaid.Syntax, 2},
		"sequence message after the end":    {"sequenceDiagram\n  a->>b: x\n  destroy b\n  a->>b: y\n  a->>b: z\n", mermaid.Syntax, 5},
		"sequence numbers by nothing":       {"sequenceDiagram\n  autonumber 1 0\n  a->>b: x\n", mermaid.Unsupported, 2},
		"sequence numbers setting":          {"---\nconfig:\n  sequence:\n    showSequenceNumbers: maybe\n---\nsequenceDiagram\n  a->>b: x\n", mermaid.Unsupported, 4},
		"sequence frame left open":          {"sequenceDiagram\n  loop x\n  a->>b: x\n", mermaid.Syntax, 2},
		"sequence end without frame":        {"sequenceDiagram\n  a->>b: x\n  end\n", mermaid.Syntax, 3},
		"sequence else in a loop":           {"sequenceDiagram\n  loop x\n  else y\n  end\n", mermaid.Syntax, 3},
		"sequence end of no bar":            {"sequenceDiagram\n  a->>b: x\n  deactivate b\n", mermaid.Syntax, 3},
		"sequence note over nobody":         {"sequenceDiagram\n  a->>b: x\n  Note over a,: y\n", mermaid.Syntax, 3},
		"sequence message to nobody":        {"sequenceDiagram\n  a->>: x\n", mermaid.Syntax, 2},
		"title that is a text of lines":     {"---\ntitle: |\n  First\n  Second\n---\nerDiagram\n  A\n", mermaid.Unsupported, 2},
		"title that is a list of lines":     {"---\ntitle:\n  - a\n  - b\n---\nerDiagram\n  A\n", mermaid.Unsupported, 2},
		"title that is a list":              {"---\ntitle: [a, b]\n---\nerDiagram\n  A\n", mermaid.Unsupported, 2},
		"section that is a list":            {"---\nconfig:\n  er: [a]\n---\nerDiagram\n  A\n", mermaid.Unsupported, 3},
		"unknown section":                   {"---\nconfig:\n  gant:\n    a: b\n---\nerDiagram\n  A\n", mermaid.Unsupported, 4},
		"state history":                     {"stateDiagram-v2\n  A --> [H]\n", mermaid.Unsupported, 2},
		"state note without an end":         {"stateDiagram-v2\n  A --> B\n  note right of A\n    text\n", mermaid.Syntax, 3},
		"state directive after a statement": {"stateDiagram-v2\n  A --> B %%{init: {}}%%\n", mermaid.Unsupported, 2},
		"state unknown direction":           {"stateDiagram-v2\n  state A {\n    direction XY\n  }\n", mermaid.Syntax, 3},
		"state end without a start":         {"stateDiagram-v2\n  A --> B\n  }\n", mermaid.Syntax, 3},
		"state region outside":              {"stateDiagram-v2\n  A --> B\n  --\n", mermaid.Syntax, 3},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			var refused *mermaid.Error
			if !errors.As(err, &refused) {
				t.Fatalf("got error %v, want a *mermaid.Error", err)
			}
			if refused.Reason != c.reason || refused.Line != c.line {
				t.Errorf("got reason %v in line %d, want %v in line %d: %v", refused.Reason, refused.Line, c.reason, c.line, err)
			}
		})
	}
}

func TestCardinalitiesOfAnEntityRelationInWords(t *testing.T) {
	type ends struct {
		from, to entity.Cardinality
		kind     entity.Kind
	}
	for written, want := range map[string]ends{
		"one or zero to zero or one":    {entity.ZeroOrOne, entity.ZeroOrOne, entity.Identifying},
		"one or more to one or many":    {entity.OneOrMore, entity.OneOrMore, entity.Identifying},
		"zero or more to zero or many":  {entity.ZeroOrMore, entity.ZeroOrMore, entity.Identifying},
		"only one to many":              {entity.ExactlyOne, entity.ZeroOrMore, entity.Identifying},
		"one optionally to many(1)":     {entity.ExactlyOne, entity.OneOrMore, entity.NonIdentifying},
		"many(0) optionally to 1":       {entity.ZeroOrMore, entity.ExactlyOne, entity.NonIdentifying},
		"1+--0+":                        {entity.OneOrMore, entity.ZeroOrMore, entity.Identifying},
		"||..one or more":               {entity.ExactlyOne, entity.OneOrMore, entity.NonIdentifying},
		"Zero Or More to Only One":      {entity.ZeroOrMore, entity.ExactlyOne, entity.Identifying},
		"o{--}|":                        {entity.ZeroOrMore, entity.OneOrMore, entity.Identifying},
		"one or more optionally to one": {entity.OneOrMore, entity.ExactlyOne, entity.NonIdentifying},
	} {
		got, err := mermaid.Parse("erDiagram\n  A "+written+" B : has\n", mermaid.Options{})
		if err != nil {
			t.Errorf("%s: %v", written, err)
			continue
		}
		relation := entity.Relation{From: "A", To: "B", FromCardinality: want.from, ToCardinality: want.to, Kind: want.kind, Label: "has"}
		if d, ok := got.Diagram.(entity.Diagram); !ok || !reflect.DeepEqual(d.Relations, []entity.Relation{relation}) {
			t.Errorf("%s: got %+v, want %+v", written, got.Diagram, relation)
		}
	}
}

func TestClassStatementOfAFlowchartAddsNoNode(t *testing.T) {
	got, err := mermaid.Parse("flowchart LR\n  A-->B\n  classDef hot fill:#ff0000\n  class A,Typo hot\n", mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []flowchart.Node{{ID: "A", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}, {ID: "B"}}
	if f, ok := got.Diagram.(flowchart.Diagram); !ok || !reflect.DeepEqual(f.Nodes, want) {
		t.Errorf("got  %+v\nwant nodes %+v", got, want)
	}
}

func TestHistorySignInALabelIsText(t *testing.T) {
	for _, text := range []string{"A --> B : press [H] for help", "A : press [H*]", "state \"press [H]\" as A"} {
		if _, err := mermaid.Parse("stateDiagram-v2\n  "+text+"\n", mermaid.Options{}); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}

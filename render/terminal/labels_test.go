package terminal_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/terminal"
)

func TestLabelDoesNotTouchTheLineOfAnotherEdge(t *testing.T) {
	d, err := mermaid.Parse(`stateDiagram-v2
  state decide <<choice>>
  state split <<fork>>
  state together <<join>>
  [*] --> Check
  note right of Check : Runs every night
  Check --> decide
  decide --> Failed : errors
  decide --> split : clean
  split --> Copy
  split --> Index
  Copy --> together
  Index --> together
  together --> [*]
  Failed --> [*]`, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(got.Lines, "\n")
	if !strings.Contains(text, "clean") {
		t.Fatalf("the label is missing in\n%s", text)
	}
	if strings.Contains(text, "│clean") || strings.Contains(text, "clean│") {
		t.Errorf("the label touches the line of another edge in\n%s", text)
	}
}

func TestEdgeDoesNotLookLikeADividerOfAClass(t *testing.T) {
	d, err := mermaid.Parse(`classDiagram
%% title: Class: members and counts
%% check: Attributes and methods are in separate parts. The annotation is above the name, Repository shows its type parameter, and counts are at both ends of an edge.
  class Repository~T~ {
    <<interface>>
    +find(id) T
    +save(item)
  }
  class Order {
    +int id
    -Money total
    +pay() bool
  }
  class Line {
    +int quantity
    +Money price
  }
  namespace storage {
    class SqlOrders {
      -Connection db
      +find(id) Order
    }
  }
  Repository <|.. SqlOrders
  Order "1" *-- "many" Line : holds
  SqlOrders ..> Order`, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(got.Lines, "\n")
	for _, joined := range []string{"─┤┄", "─┼┄", "┄├─", "┄┼─", "▶├─", "◁├─", "─┤◁", "─┤◆"} {
		if strings.Contains(text, joined) {
			t.Errorf("an edge goes on as a divider, %s, in\n%s", joined, text)
		}
	}
}

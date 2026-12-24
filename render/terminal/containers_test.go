package terminal_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/terminal"
)

func scene(t *testing.T, text string) (diagram.Scene, terminal.Drawing) {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var s diagram.Scene
	out, err := terminal.Render(t.Context(), recorder{d, &s}, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s, out
}

const publishing = `stateDiagram-v2
  [*] --> Draft
  Draft --> Review : submit
  state check <<choice>>
  Review --> check
  check --> Published : approved
  check --> Draft : rejected
  state Published {
    [*] --> Live
    Live --> Paused : pause
    Paused --> Live : resume
  }
`

func TestTextsOfLinksStayInsideTheirContainer(t *testing.T) {
	s, _ := scene(t, publishing)
	var outer diagram.Rect
	for _, b := range s.Boxes {
		if b.ID == "Published" {
			outer = b.Rect
		}
	}
	found := 0
	for _, text := range s.Texts {
		if word := strings.Join(text.Lines, " "); word == "pause" || word == "resume" {
			found++
			if text.Rect.X <= outer.X || text.Rect.X+text.Rect.Width >= outer.X+outer.Width {
				t.Errorf("text %q at %v touches the border of %v", word, text.Rect, outer)
			}
		}
	}
	if found != 2 {
		t.Errorf("found %d of the 2 texts", found)
	}
}

func TestChoiceWithoutTextShowsItsSign(t *testing.T) {
	_, out := scene(t, publishing)
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "│ ◇ ") }) {
		t.Errorf("no choice in\n%s", strings.Join(out.Lines, "\n"))
	}
}

func TestLinesDoNotRunAlongTheBorderOfAContainer(t *testing.T) {
	s, _ := scene(t, `flowchart LR
  user([User]) --> gateway
  subgraph cloud [Cloud]
    gateway[API gateway] --> auth{Signed in?}
    auth -->|yes| orders[Orders]
    auth -->|no| login[Login page]
    subgraph data [Data]
      orders --> db[(Orders DB)]
      orders -.-> cache[(Cache)]
    end
  end
  orders ==> mail[Mail service]
`)
	for _, b := range s.Boxes {
		if b.Shape != diagram.Container {
			continue
		}
		top, bottom, left, right := b.Rect.Y, b.Rect.Y+b.Rect.Height-1, b.Rect.X, b.Rect.X+b.Rect.Width-1
		for _, l := range s.Lines {
			for i := 1; i < len(l.Points); i++ {
				p, q := l.Points[i-1], l.Points[i]
				flat := p.Y == q.Y && (p.Y == top || p.Y == bottom) && min(right, max(p.X, q.X)) > max(left, min(p.X, q.X))
				steep := p.X == q.X && (p.X == left || p.X == right) && min(bottom, max(p.Y, q.Y)) > max(top, min(p.Y, q.Y))
				if flat || steep {
					t.Errorf("line %s runs along the border of %s from %v to %v", l.ID, b.ID, p, q)
				}
			}
		}
	}
}

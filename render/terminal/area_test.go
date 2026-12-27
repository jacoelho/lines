package terminal_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/terminal"
)

type disc struct{}

func (disc) Arrange(context.Context, diagram.Medium, diagram.Options) (diagram.Scene, error) {
	return diagram.Scene{Areas: []diagram.Area{{ID: "disc"}}, Size: diagram.Size{Width: 9, Height: 9}}, nil
}

func TestSceneWithAnAreaIsRefused(t *testing.T) {
	_, err := terminal.Render(t.Context(), disc{}, terminal.Options{})
	if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != "disc" {
		t.Errorf("got error %v, want a *diagram.InvalidError for the area", err)
	}
}

func TestFilledBarHasOneColour(t *testing.T) {
	text := "stateDiagram-v2\n  classDef hot fill:#f00\n  state f <<fork>>\n  class f hot\n  [*] --> f\n  f --> A\n  f --> B\n"
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Coloring: terminal.Colored})
	if err != nil {
		t.Fatal(err)
	}
	bars := 0
	for _, line := range drawn.Lines {
		_, bar, found := strings.Cut(line, "\x1b[38;2;255;0;0m")
		if !found {
			continue
		}
		bars++
		if bar, _, _ = strings.Cut(bar, "\x1b"); strings.Count(bar, "█") < 5 || strings.Trim(bar, "█") != "" || strings.Count(line, "█") != strings.Count(bar, "█") {
			t.Errorf("got the bar %q, want one run of red blocks", line)
		}
	}
	if bars != 1 {
		t.Errorf("got %d rows with a red bar, want 1", bars)
	}
}

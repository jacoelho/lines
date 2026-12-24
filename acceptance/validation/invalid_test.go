package validation_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
}

func TestInvalidElementsAreNamedAndNothingIsDrawn(t *testing.T) {
	tests := []struct {
		name       string
		diagram    flowchart.Diagram
		wantID     string
		wantReason string
	}{
		{
			name:    "node ID used twice",
			diagram: flowchart.Diagram{Direction: diagram.Down, Nodes: []flowchart.Node{{ID: "api"}, {ID: "api"}}},
			wantID:  "api",
		},
		{
			name: "node ID used twice with another node between",
			diagram: flowchart.Diagram{
				Direction: diagram.Down,
				Nodes:     []flowchart.Node{{ID: "log", Label: "One"}, {ID: "web"}, {ID: "log", Label: "Two"}},
			},
			wantID: "log",
		},
		{
			name: "edge to a missing node",
			diagram: flowchart.Diagram{
				Direction: diagram.Down,
				Nodes:     []flowchart.Node{{ID: "api"}, {ID: "db"}},
				Edges:     []flowchart.Edge{{ID: "calls", From: "api", To: "dbb"}},
			},
			wantID:     "calls",
			wantReason: "dbb",
		},
		{
			name: "second edge to a missing node",
			diagram: flowchart.Diagram{
				Direction: diagram.Down,
				Nodes:     []flowchart.Node{{ID: "web"}, {ID: "cache"}},
				Edges:     []flowchart.Edge{{ID: "reads", From: "web", To: "cache"}, {ID: "writes", From: "web", To: "Cache"}},
			},
			wantID:     "writes",
			wantReason: "Cache",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, arrangeErr := tt.diagram.Arrange(t.Context(), imageMedium(), diagram.Options{})
			img, renderErr := svg.Render(t.Context(), tt.diagram, svg.Options{})
			for source, err := range map[string]error{"Arrange": arrangeErr, "svg.Render": renderErr} {
				invalid := invalidError(t, source, err)
				if invalid.ID != tt.wantID {
					t.Errorf("%s: error names ID %q, want %q (%v)", source, invalid.ID, tt.wantID, err)
				}
				if !strings.Contains(invalid.Reason, tt.wantReason) {
					t.Errorf("%s: Reason is %q, want it to contain %q", source, invalid.Reason, tt.wantReason)
				}
			}
			if len(img.Data) != 0 {
				t.Errorf("svg.Render returned %d bytes with its error, want none", len(img.Data))
			}
		})
	}
}

func TestEdgesAboveTheLimitAreRefused(t *testing.T) {
	tests := []struct {
		name       string
		edges      int
		options    diagram.Options
		wantReason []string
	}{
		{name: "5001 edges by default", edges: 5001, wantReason: []string{"5001", "5000"}},
		{name: "4 edges with MaxEdges 3", edges: 4, options: diagram.Options{MaxEdges: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := flowchartWithEdges(tt.edges)
			_, arrangeErr := d.Arrange(t.Context(), imageMedium(), tt.options)
			_, renderErr := svg.Render(t.Context(), d, svg.Options{Layout: tt.options})
			for source, err := range map[string]error{"Arrange": arrangeErr, "svg.Render": renderErr} {
				invalid := invalidError(t, source, err)
				for _, want := range tt.wantReason {
					if !strings.Contains(invalid.Reason, want) {
						t.Errorf("%s: Reason is %q, want it to contain %q", source, invalid.Reason, want)
					}
				}
			}
		})
	}

	t.Run("3 edges with MaxEdges 3", func(t *testing.T) {
		d, o := flowchartWithEdges(3), diagram.Options{MaxEdges: 3}
		s, err := d.Arrange(t.Context(), imageMedium(), o)
		if err != nil {
			t.Fatalf("Arrange failed: %v", err)
		}
		if len(s.Lines) != 3 {
			t.Errorf("scene has %d lines, want 3", len(s.Lines))
		}
		img, err := svg.Render(t.Context(), d, svg.Options{Layout: o})
		if err != nil {
			t.Fatalf("svg.Render failed: %v", err)
		}
		if len(img.Data) == 0 {
			t.Error("svg.Render returned no data, want an SVG")
		}
	})
}

func flowchartWithEdges(n int) flowchart.Diagram {
	const nodes = 120
	d := flowchart.Diagram{Direction: diagram.Down}
	for i := range nodes {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
	}
	for from := range nodes {
		for to := from + 1; to < nodes; to++ {
			if len(d.Edges) == n {
				return d
			}
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[from].ID, To: d.Nodes[to].ID})
		}
	}
	return d
}

func invalidError(t *testing.T, source string, err error) *diagram.InvalidError {
	t.Helper()
	invalid, ok := errors.AsType[*diagram.InvalidError](err)
	if !ok {
		t.Fatalf("%s returned error %v (%T), want *diagram.InvalidError", source, err, err)
	}
	return invalid
}

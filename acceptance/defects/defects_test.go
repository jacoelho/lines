package defects_test

import (
	"bytes"
	"context"
	"errors"
	imagepng "image/png"
	"reflect"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// marked is a diagram whose scene has the given defects.
type marked struct {
	diagram.Diagram
	defects []diagram.Defect
}

func (m marked) Arrange(ctx context.Context, medium diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	s, err := m.Diagram.Arrange(ctx, medium, o)
	s.Defects = m.defects
	return s, err
}

func outputs() map[string]func(context.Context, diagram.Diagram) (any, error) {
	return map[string]func(context.Context, diagram.Diagram) (any, error){
		"svg.Render": func(ctx context.Context, d diagram.Diagram) (any, error) { return svg.Render(ctx, d, svg.Options{}) },
		"png.Render": func(ctx context.Context, d diagram.Diagram) (any, error) { return png.Render(ctx, d, png.Options{}) },
		"png.Draw":   func(ctx context.Context, d diagram.Diagram) (any, error) { return png.Draw(ctx, d, png.Options{}) },
		"terminal.Render": func(ctx context.Context, d diagram.Diagram) (any, error) {
			return terminal.Render(ctx, d, terminal.Options{})
		},
	}
}

func twoNodes() flowchart.Diagram {
	return flowchart.Diagram{
		Nodes: []flowchart.Node{{ID: "a"}, {ID: "b"}},
		Edges: []flowchart.Edge{{From: "a", To: "b"}},
	}
}

func TestDefectsComeWithTheSameDrawing(t *testing.T) {
	defects := []diagram.Defect{
		{Kind: diagram.EdgeThroughBox, IDs: []string{"a->b", "c"}},
		{Kind: diagram.EdgesOverlap, IDs: []string{"a->b", "c->d"}},
	}
	for name, render := range outputs() {
		t.Run(name, func(t *testing.T) {
			clean, err := render(t.Context(), twoNodes())
			if err != nil {
				t.Fatalf("without defects: got error %v, want none", err)
			}
			drawn, err := render(t.Context(), marked{twoNodes(), defects})
			unclear, ok := errors.AsType[*diagram.DefectsError](err)
			if !ok {
				t.Fatalf("got error %v (%T), want a *diagram.DefectsError", err, err)
			}
			if !reflect.DeepEqual(unclear.Defects, defects) {
				t.Errorf("got the defects %v, want %v", unclear.Defects, defects)
			}
			if !reflect.DeepEqual(drawn, clean) {
				t.Error("the drawing differs from the one without defects")
			}
			if file, ok := drawn.(png.Image); ok {
				if _, err := imagepng.Decode(bytes.NewReader(file.Data)); err != nil {
					t.Errorf("the PNG file is not complete: %v", err)
				}
			}
		})
	}
}

func TestFailureIsNeverReportedAsDefects(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, render := range outputs() {
		_, err := render(ctx, marked{twoNodes(), []diagram.Defect{{Kind: diagram.EdgesOverlap, IDs: []string{"a", "b"}}}})
		if _, ok := errors.AsType[*diagram.DefectsError](err); ok || !errors.Is(err, context.Canceled) {
			t.Errorf("%s: got error %v, want only context.Canceled", name, err)
		}
	}
}

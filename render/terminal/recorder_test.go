package terminal_test

import (
	"context"

	"github.com/jacoelho/lines/diagram"
)

// recorder keeps the scene that a diagram gives to the output.
type recorder struct {
	diagram.Diagram
	scene *diagram.Scene
}

func (r recorder) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	s, err := r.Diagram.Arrange(ctx, m, o)
	*r.scene = s
	return s, err
}

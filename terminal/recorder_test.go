package terminal_test

import (
	"context"

	"github.com/jacoelho/lines"
)

// recorder keeps the scene that a diagram gives to the output.
type recorder struct {
	lines.Diagram
	scene *lines.Scene
}

func (r recorder) Arrange(ctx context.Context, m lines.Medium, o lines.Options) (lines.Scene, error) {
	s, err := r.Diagram.Arrange(ctx, m, o)
	*r.scene = s
	return s, err
}

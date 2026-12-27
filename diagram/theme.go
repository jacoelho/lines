package diagram

import "context"

// Theme sets the colours of everything that has none of its own. A zero Color keeps the built-in one, which is made for
// a light background. Text that could not be read on its fill is drawn dark or light instead of in the colour
// of the theme.
type Theme struct {
	Background      Color // also inside hollow line ends and end dots, and behind the labels of edges outside containers
	NodeFill        Color // also every other row of a table
	NodeStroke      Color // also bars, the dots of a state diagram, and the line under the header of a table
	NodeText        Color // in a node or a table; a zero Color takes Text
	ContainerFill   Color // also behind the labels of edges inside the container
	ContainerStroke Color // also the border of a note
	HeaderFill      Color // of a table
	RowFill         Color // of a table
	NoteFill        Color
	Line            Color // edges and their ends, lifelines, and the lines that divide a class, a container or a frame
	Text            Color
	MutedText       Color // labels of edges, and the less important text of a table or a class
}

// Themed is a diagram with the colours in which to draw it. A terminal keeps its own colours.
type Themed struct {
	Diagram Diagram
	Theme   Theme
}

// Arrange arranges the diagram, and sets the theme of the scene. It returns an *InvalidError when there is no diagram.
func (t Themed) Arrange(ctx context.Context, m Medium, o Options) (Scene, error) {
	if t.Diagram == nil {
		return Scene{}, &InvalidError{Reason: "there is no diagram"}
	}
	s, err := t.Diagram.Arrange(ctx, m, o)
	if err != nil {
		return Scene{}, err
	}
	s.Theme = t.Theme
	return s, nil
}

package diagram

import "context"

// Theme sets the colours of everything that has none of its own. A zero Color keeps the built-in one, which is made for
// a light background. Text that could not be read on its fill is drawn dark or light instead of in the colour
// of the theme.
type Theme struct {
	Background      Color // also inside hollow line ends and end dots, and behind the labels of edges outside containers
	NodeFill        Color // also every other row of a table, activations, and the tabs of frames
	NodeStroke      Color // also activations, forks and joins, the dots of a state diagram, and the line under the header of a table
	NodeText        Color // in a node, a table or the tab of a frame; a zero Color takes Text
	ContainerFill   Color // also behind the labels of edges inside the container
	ContainerStroke Color // also the border of a note or a tab, lifelines, and the lines that divide a container or a frame
	HeaderFill      Color // of a table
	RowFill         Color // of a table
	NoteFill        Color
	Line            Color // edges and their ends, and the lines that divide a class
	Text            Color
	MessageText     Color // and the numbers of messages; a zero Color takes Text
	MutedText       Color // labels of edges, and the less important text of a table or a class

	Series [SeriesColors]Color // of data, by the index of the series; all series from the last one on share its colour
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

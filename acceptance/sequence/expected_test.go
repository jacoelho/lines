package sequence_test

import "github.com/jacoelho/lines/acceptance/drawing"

var expected = drawing.Drawing{
	Boxes: []drawing.Box{
		{ID: "Bob", Kind: "node"},
		{ID: "Alice", Kind: "node"},
		{ID: "Carl", Kind: "node"},
		{ID: "Bob", Kind: "node"},
		{ID: "Alice", Kind: "node"},
		{ID: "Carl", Kind: "node"},
	},
	Edges: []drawing.Edge{
		{From: "Bob", To: "Alice"},
		{From: "Alice", To: "Carl"},
		{From: "Carl", To: "Carl"},
	},
	Texts: []string{"Alice", "Bob", "Carl", "Go", "Hi", "validate"},
}

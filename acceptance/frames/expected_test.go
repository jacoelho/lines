package frames_test

import "github.com/jacoelho/lines/acceptance/drawing"

var expected = drawing.Drawing{
	Boxes: []drawing.Box{
		{ID: "frame1", Parent: "frame2", Kind: "frame", Texts: []string{"[bad]", "alt", "[ok]"}},
		{ID: "frame2", Kind: "frame", Texts: []string{"loop", "[retry]"}},
		{ID: "frame3", Kind: "frame", Texts: []string{"opt", "[maybe]"}},
		{ID: "frame4", Kind: "frame", Texts: []string{"[second]", "par", "[first]"}},
		{ID: "frame5", Kind: "frame", Texts: []string{"[lost]", "critical", "[must]"}},
		{ID: "frame6", Kind: "frame", Texts: []string{"break", "[stop]"}},
		{ID: "i27", Kind: "note"},
		{ID: "i28", Kind: "note"},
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
		{From: "Carl", To: "Alice"},
		{From: "Alice", To: "Bob"},
		{From: "Alice", To: "Bob"},
		{From: "Alice", To: "Carl"},
		{From: "Bob", To: "Carl"},
		{From: "Bob", To: "Alice"},
		{From: "Bob", To: "Alice"},
	},
	Texts: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "Alice", "Bob", "Carl", "Five", "Four", "Go", "Hi", "One", "Six", "Stop", "Three", "Two", "[bad]", "[first]", "[lost]", "[maybe]", "[must]", "[ok]", "[retry]", "[second]", "[stop]", "alt", "break", "critical", "done", "hold", "loop", "opt", "par"},
}

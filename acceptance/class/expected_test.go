package class_test

import "github.com/jacoelho/lines/acceptance/drawing"

var expected = drawing.Drawing{
	Boxes: []drawing.Box{
		{ID: "billing", Kind: "container"},
		{ID: "Shape", Kind: "node"},
		{ID: "Order", Kind: "node"},
		{ID: "Circle", Kind: "node"},
		{ID: "Square", Kind: "node"},
		{ID: "Line", Kind: "node"},
		{ID: "Tag", Kind: "node"},
		{ID: "Customer", Kind: "node"},
		{ID: "Clock", Kind: "node"},
		{ID: "A", Kind: "node"},
		{ID: "B", Kind: "node"},
		{ID: "C", Kind: "node"},
		{ID: "D", Kind: "node"},
		{ID: "Invoice", Parent: "billing", Kind: "node"},
	},
	Edges: []drawing.Edge{
		{From: "Shape", To: "Circle"},
		{From: "Shape", To: "Square"},
		{From: "Order", To: "Line"},
		{From: "Order", To: "Tag"},
		{From: "Order", To: "Customer"},
		{From: "Order", To: "Clock"},
		{From: "A", To: "B"},
		{From: "C", To: "D"},
	},
	Texts: []string{"+alpha()", "+total()", "+zeta()", "1", "A", "B", "C", "Circle", "Clock", "Customer", "D", "Invoice", "Line", "List<int> items", "Order", "Shape", "Square", "Tag", "billing", "holds", "many", "«interface»"},
}

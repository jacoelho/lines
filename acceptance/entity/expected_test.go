package entity_test

import "github.com/jacoelho/lines/acceptance/drawing"

var expected = drawing.Drawing{
	Boxes: []drawing.Box{
		{ID: "CUSTOMER", Kind: "node"},
		{ID: "ORDER", Kind: "node"},
		{ID: "A", Kind: "node"},
		{ID: "B", Kind: "node"},
	},
	Edges: []drawing.Edge{
		{From: "CUSTOMER", To: "ORDER"},
		{From: "A", To: "B"},
	},
	Texts: []string{"A", "B", "CUSTOMER", "FK", "ORDER", "PK", "customer_id", "has", "id", "order number", "places", "string"},
}

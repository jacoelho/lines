package state_test

import "github.com/jacoelho/lines/acceptance/drawing"

var expected = drawing.Drawing{
	Boxes: []drawing.Box{
		{ID: "Active", Kind: "container"},
		{ID: "Idle----note-13", Kind: "note"},
		{ID: "pick", Kind: "node"},
		{ID: "split", Kind: "node"},
		{ID: "meet", Kind: "node"},
		{ID: "root_start", Kind: "start"},
		{ID: "root_end", Kind: "end"},
		{ID: "P", Kind: "node"},
		{ID: "Q", Kind: "node"},
		{ID: "Idle", Kind: "node"},
		{ID: "divider-id-1_start", Parent: "Active", Kind: "start"},
		{ID: "LampOff", Parent: "Active", Kind: "node"},
		{ID: "LampOn", Parent: "Active", Kind: "node"},
		{ID: "divider-id-2_start", Parent: "Active", Kind: "start"},
		{ID: "FanOff", Parent: "Active", Kind: "node"},
		{ID: "FanOn", Parent: "Active", Kind: "node"},
	},
	Edges: []drawing.Edge{
		{From: "root_start", To: "Idle"},
		{From: "Idle", To: "Active"},
		{From: "Active", To: "root_end"},
		{From: "divider-id-1_start", To: "LampOff"},
		{From: "LampOff", To: "LampOn"},
		{From: "divider-id-2_start", To: "FanOff"},
		{From: "FanOff", To: "FanOn"},
		{From: "Idle", To: "pick"},
		{From: "pick", To: "split"},
		{From: "split", To: "P"},
		{From: "split", To: "Q"},
		{From: "P", To: "meet"},
		{From: "Q", To: "meet"},
		{From: "Idle", To: "Idle----note-13"},
	},
	Texts: []string{"Active", "FanOff", "FanOn", "LampOff", "LampOn", "P", "Q", "Waiting for work", "go", "on", "waiting"},
}

package mermaid

import (
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/diagram/swimlane"
)

var swimlaneGrammar = grammar{read: readSwimlane, section: "swimlane", looks: flowchartGrammar.looks}

// laneReader notes what matters only where the subgraphs at the top level are lanes.
type laneReader struct {
	named map[boxIndex]cursor // the last place of each box in the text
	ends  map[boxIndex]cursor // the first place where an edge ends at a box
	short map[boxIndex]bool   // subgraphs that name a box of an earlier one
}

// join notes the ends of an edge that was read just now.
func (l *laneReader) join(ends ...boxIndex) {
	for _, i := range ends {
		if _, known := l.ends[i]; !known {
			l.ends[i] = l.named[i]
		}
	}
}

// close notes whether the open subgraph loses a box to another one.
func (l *laneReader) close(n *nest[element]) {
	last := n.open[len(n.open)-1]
	for _, i := range last.named {
		if parent := n.boxes[i].parent; parent != topLevel && parent != last.self {
			l.short[last.self] = true
		}
	}
}

// readSwimlane reads a flowchart whose subgraphs at the top level are lanes. A lane is left out when all that it names
// belongs to earlier lanes.
func readSwimlane(doc document) (diagram.Diagram, error) {
	r := newFlowchartReader(doc)
	r.lanes = &laneReader{named: map[boxIndex]cursor{}, ends: map[boxIndex]cursor{}, short: map[boxIndex]bool{}}
	if err := r.read(nil, r.statement); err != nil {
		return nil, err
	}
	var wrong *cursor
	for i, at := range r.lanes.ends {
		if r.isLane(i) && (wrong == nil || at.at < wrong.at) {
			wrong = &at
		}
	}
	if wrong != nil {
		return nil, wrong.unsupported()
	}
	inside := r.nest.inside()
	inside[topLevel] = slices.DeleteFunc(inside[topLevel], func(i boxIndex) bool {
		return r.isLane(i) && r.lanes.short[i] && len(inside[i]) == 0
	})
	nodes, containers := r.content(inside, topLevel)
	return swimlane.Diagram{
		Title: r.doc.title, Accessible: r.doc.accessible, Direction: r.direction,
		Lanes: lanesOf(containers), Nodes: nodes, Edges: slices.Clip(r.edges),
	}, nil
}

func (r *flowchartReader) isLane(i boxIndex) bool {
	return r.nest.boxes[i].parent == topLevel && r.nest.content(i).role == subgraphElement
}

func lanesOf(containers []flowchart.Container) []swimlane.Lane {
	var lanes []swimlane.Lane
	for _, c := range containers {
		lanes = append(lanes, swimlane.Lane{ID: c.ID, Label: c.Label, Nodes: c.Nodes, Containers: c.Containers, Style: c.Style})
	}
	return lanes
}

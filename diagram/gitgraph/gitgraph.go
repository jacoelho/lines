// Package gitgraph describes git graphs: the commits of a repository on their branches.
package gitgraph

import (
	"context"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a git graph. Each branch has a lane, and time runs along the lanes in the Direction, where Free means
// Right. A graph to the right or to the left that is wider than the medium runs down instead, with one commit in each row
// and its texts beside all lanes.
type Diagram struct {
	Title       string
	Accessible  diagram.Accessible
	Direction   diagram.Direction
	Placement   Placement
	BranchNames Visibility // without them the lanes have no line of their own either
	Branches    []string   // in the order of their lanes
	Commits     []Commit   // the older ones first
}

// Placement says where commits stand in time in a graph to the right or to the left. In the other directions each commit
// has a row of its own.
type Placement int

// The placements.
const (
	InTimeOrder  Placement = iota // each commit after the one before it in the list
	AfterParents                  // each commit right after its last parent, so that branches can be side by side
)

// Visibility says whether a part of the drawing is there.
type Visibility int

// The visibilities.
const (
	Shown Visibility = iota
	Hidden
)

// Commit is a dot on the lane of its branch. IDs are unique.
type Commit struct {
	ID      string
	Label   string // empty for a commit without a text
	Branch  string
	Parents []string // IDs of earlier commits, the first one is what the branch had before
	Kind    Kind
	Tags    []string
}

// Kind says what a commit is, which sets its sign. A Normal commit with several parents has the sign of a merge.
type Kind int

// The kinds of commit.
const (
	Normal Kind = iota
	Reverse
	Highlight
	Picked // a copy of its second parent on top of the first one
)

// Arrange places the git graph for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	h, err := d.history(o)
	if err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	level := d.Direction != diagram.Down && d.Direction != diagram.Up
	if level {
		if s, err = h.draw(ctx, m, d.Direction); err != nil {
			return diagram.Scene{}, err
		}
	}
	if !level || m.MaxWidth > 0 && s.Size.Width > m.MaxWidth {
		direction := diagram.Down
		if d.Direction == diagram.Up {
			direction = diagram.Up
		}
		if s, err = h.draw(ctx, m, direction); err != nil {
			return diagram.Scene{}, err
		}
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// history is a valid diagram with its commits and branches by index.
type history struct {
	Diagram
	lane    []int   // of each commit
	parents [][]int // of each commit, each one once
	links   []link
}

// link joins a commit to one of its parents.
type link struct {
	id            string
	parent, child int
	picked        bool // the child is a copy of the parent
	first         bool // the parent is what the branch of the child had before
}

func (d Diagram) history(o diagram.Options) (history, error) {
	h := history{Diagram: d}
	elements, edges := len(d.Branches)+len(d.Commits), 0
	for _, c := range d.Commits {
		elements += len(c.Tags)
		edges += len(c.Parents)
	}
	if err := limit.Elements(elements); err != nil {
		return h, err
	}
	if err := limit.Edges(edges, o.MaxEdges); err != nil {
		return h, err
	}
	if err := validate.Known(d.Direction, "", diagram.Free, diagram.Right, diagram.Left, diagram.Down, diagram.Up); err != nil {
		return h, err
	}
	if err := validate.Known(d.Placement, "", InTimeOrder, AfterParents); err != nil {
		return h, err
	}
	if err := validate.Known(d.BranchNames, "", Shown, Hidden); err != nil {
		return h, err
	}
	if len(d.Branches) == 0 {
		return h, &diagram.InvalidError{Reason: "a git graph needs a branch"}
	}
	lanes := make(map[string]int, len(d.Branches))
	for i, name := range d.Branches {
		if name == "" {
			return h, &diagram.InvalidError{Reason: "a branch has no name"}
		}
		if _, twice := lanes[name]; twice {
			return h, &diagram.InvalidError{ID: name, Reason: "name is used for two branches"}
		}
		lanes[name] = i
	}
	index := make(map[string]int, len(d.Commits))
	for i, c := range d.Commits {
		if err := c.check(); err != nil {
			return h, err
		}
		if _, twice := index[c.ID]; twice {
			return h, &diagram.InvalidError{ID: c.ID, Reason: "ID is used for two commits"}
		}
		lane, known := lanes[c.Branch]
		if !known {
			return h, &diagram.InvalidError{ID: c.ID, Reason: "the commit is on the unknown branch " + c.Branch}
		}
		h.lane = append(h.lane, lane)
		joined := make(map[int]struct{}, len(c.Parents))
		var parents []int
		for k, id := range c.Parents {
			p, earlier := index[id]
			if !earlier {
				return h, &diagram.InvalidError{ID: c.ID, Reason: "no earlier commit has the ID of the parent " + id}
			}
			if _, twice := joined[p]; twice {
				continue
			}
			joined[p] = struct{}{}
			parents = append(parents, p)
			h.links = append(h.links, link{parent: p, child: i, first: k == 0, picked: k > 0 && c.Kind == Picked})
		}
		h.parents = append(h.parents, parents)
		index[c.ID] = i
	}
	ids, err := validate.NameEdges(make([]string, len(h.links)), func(i int) string {
		return validate.EdgeName("", d.Commits[h.links[i].parent].ID, d.Commits[h.links[i].child].ID)
	})
	for i, id := range ids {
		h.links[i].id = id
	}
	return h, err
}

func (c Commit) check() error {
	if c.ID == "" {
		return &diagram.InvalidError{Reason: "a commit has no ID"}
	}
	if err := validate.Known(c.Kind, c.ID, Normal, Reverse, Highlight, Picked); err != nil {
		return err
	}
	if c.Kind == Picked && len(c.Parents) != 2 {
		return &diagram.InvalidError{ID: c.ID, Reason: "a picked commit needs two parents: the one before it and the one it copies"}
	}
	if slices.Contains(c.Tags, "") {
		return &diagram.InvalidError{ID: c.ID, Reason: "a tag has no text"}
	}
	return nil
}

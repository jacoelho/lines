// Package eventmodel describes event models: what a user sees, asks for and causes in a system, along a line of time.
package eventmodel

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is an event model with a column for each frame and a lane for each kind of frame and namespace. The box of a
// frame has its ID, and that of a lane has none.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Frames     []Frame // in the order of time
}

// Frame is one step in time.
type Frame struct {
	ID        string // unique, for the frames that name this one as a source
	Kind      Kind
	Namespace string // empty for the common lane of the kind
	Name      string
	Data      []string // lines of an example, whose indents are kept
	Sources   []string // IDs of earlier frames, which lead to this one
}

// Kind says what a frame shows.
type Kind int

// The kinds. User interfaces share their lanes with processors, and commands with read models.
const (
	UI Kind = iota + 1
	Processor
	Command
	ReadModel
	Event
)

// kindLook is how a kind is drawn. A lane further from the top has a higher band.
type kindLook struct {
	word   string
	lane   string
	band   int
	series int
}

var kindLooks = map[Kind]kindLook{
	UI:        {word: "UI", lane: "UI/Automation", band: 0},
	Processor: {word: "Processor", lane: "UI/Automation", band: 0},
	Command:   {word: "Command", lane: "Command/Read Model", band: 1, series: 1},
	ReadModel: {word: "Read Model", lane: "Command/Read Model", band: 1, series: 3},
	Event:     {word: "Event", lane: "Events", band: 2, series: 2},
}

// Lane returns the header of the lane that holds the frame, such as "Events: Cart".
func (f Frame) Lane() string {
	header := kindLooks[f.Kind].lane
	if f.Namespace != "" {
		header += ": " + f.Namespace
	}
	return header
}

// Arrange places the event model for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	p := page{medium: m, spaces: spacesIn(m)}
	if err := p.addFrames(d.Frames, o.MaxEdges); err != nil {
		return diagram.Scene{}, err
	}
	if len(p.frames) > 0 {
		if err := p.fit(ctx); err != nil {
			return diagram.Scene{}, err
		}
		p.placeColumns()
		p.assignTracks()
		p.placeLanes()
		p.draw()
	}
	p.scene.Accessible = d.Accessible
	lettering.AddTitle(&p.scene, d.Title, m)
	return p.scene, nil
}

// addFrames checks the frames, and gives each one its lane and its relations.
func (p *page) addFrames(frames []Frame, maxEdges int) error {
	parts, relations := 0, 0
	indexes := make(map[string]int, len(frames))
	lanes := make(map[string]int)
	for i, f := range frames {
		parts += 1 + len(f.Data)
		if err := limit.Elements(parts); err != nil {
			return err
		}
		relations += len(f.Sources)
		if err := limit.Edges(relations, maxEdges); err != nil {
			return err
		}
		look, err := f.check(i, indexes)
		if err != nil {
			return err
		}
		placed := card{Frame: f, look: look}
		for _, id := range f.Sources {
			placed.sources = append(placed.sources, indexes[id])
		}
		indexes[f.ID] = i
		if header := f.Lane(); lanes[header] == 0 {
			p.lanes = append(p.lanes, lane{header: header, band: look.band, common: f.Namespace == ""})
			lanes[header] = len(p.lanes)
		}
		p.frames = append(p.frames, placed)
	}
	slices.SortStableFunc(p.lanes, func(a, b lane) int {
		if a.band == b.band && a.common != b.common {
			if a.common {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.band, b.band)
	})
	for i, l := range p.lanes {
		lanes[l.header] = i
	}
	for i := range p.frames {
		f := &p.frames[i]
		f.lane = lanes[f.Lane()]
		for _, source := range f.sources {
			leaves, enters := p.sides(source, i)
			p.frames[source].leaves[leaves] = true
			f.enters[enters] = true
		}
	}
	return nil
}

func (f Frame) check(i int, earlier map[string]int) (kindLook, error) {
	if f.ID == "" {
		return kindLook{}, &diagram.InvalidError{ID: "frame " + strconv.Itoa(i+1), Reason: "a frame has an ID"}
	}
	if _, found := earlier[f.ID]; found {
		return kindLook{}, &diagram.InvalidError{ID: f.ID, Reason: "two frames have this ID"}
	}
	if f.Name == "" {
		return kindLook{}, &diagram.InvalidError{ID: f.ID, Reason: "a frame has a name"}
	}
	seen := make(map[string]bool, len(f.Sources))
	for _, id := range f.Sources {
		if _, found := earlier[id]; !found {
			return kindLook{}, &diagram.InvalidError{ID: f.ID, Reason: fmt.Sprintf("the source %q is not an earlier frame", id)}
		}
		if seen[id] {
			return kindLook{}, &diagram.InvalidError{ID: f.ID, Reason: fmt.Sprintf("the source %q is there twice", id)}
		}
		seen[id] = true
	}
	return validate.Lookup(kindLooks, f.Kind, f.ID)
}

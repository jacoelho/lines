// Package venn describes Venn diagrams: sets as circles, and what they have in common where the circles overlap.
package venn

import (
	"cmp"
	"context"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Venn diagram. In an image the area of a circle shows the size of its set, and that of the overlap of two
// circles what the sets have in common. In a terminal it is a list of the sets and their overlaps.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Sets       []Set // at most MaxSets
	Overlaps   []Overlap
}

// Set is a circle, whose fill is always translucent. Its items belong to no other set.
type Set struct {
	ID    string
	Label string  // empty for the ID
	Size  float64 // up to MaxSize; 0 means UsualSize; a circle has a minimum size, so a very small set looks larger
	Items []Item
	Style diagram.Style
}

// Overlap is what two or more sets have in common. Circles cannot show the exact size of an overlap of more than two.
// An overlap of three sets includes those of two of them, which need no value of their own.
type Overlap struct {
	Sets  []string // IDs in any order
	Label string
	Size  float64 // at most that of each of the sets; 0 means that of the smallest set divided by the square of their number
	Items []Item
	Style diagram.Style // the stroke has no effect without a fill
}

// Item is a text in a set or an overlap.
type Item struct {
	Label string
	Color diagram.Color
}

const (
	// UsualSize is the size of a set that states none.
	UsualSize = 10
	// MaxSize is the largest size of a set.
	MaxSize = 1e15
	// MaxSets is the largest number of sets, which have a colour each.
	MaxSets = diagram.SeriesColors - 1
)

// Arrange places the Venn diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	regions, err := d.regions()
	if err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	if lettering.InCells(m) {
		s = table(m, regions)
	} else if s, err = d.picture(ctx, m, regions); err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// members holds a bit for each set, by its index.
type members uint

func (m members) has(set int) bool { return m>>set&1 == 1 }

// region is a set or an overlap. The regions of the sets come first, and those of more sets later.
type region struct {
	id, label string // a set without a label has its ID
	names     string // labels of all its sets
	in        members
	size      float64
	stated    bool // the size
	items     []Item
	style     diagram.Style
}

// regions checks the diagram.
func (d Diagram) regions() ([]region, error) {
	if len(d.Sets) == 0 {
		return nil, &diagram.InvalidError{Reason: "a Venn diagram needs a set"}
	}
	if err := limit.Check(diagram.Elements, len(d.Sets), MaxSets); err != nil {
		return nil, err
	}
	index := make(map[string]int, len(d.Sets))
	var regions []region
	for i, s := range d.Sets {
		if s.ID == "" {
			return nil, &diagram.InvalidError{Reason: "a set has no ID"}
		}
		if _, twice := index[s.ID]; twice {
			return nil, &diagram.InvalidError{ID: s.ID, Reason: "ID is used for two sets"}
		}
		if !(s.Size >= 0 && s.Size <= MaxSize) {
			return nil, &diagram.InvalidError{ID: s.ID, Reason: "size is not a number from 0 to " + strconv.FormatFloat(MaxSize, 'f', -1, 64)}
		}
		index[s.ID] = i
		label := cmp.Or(s.Label, s.ID)
		style := s.Style
		style.Series = i + 1
		regions = append(regions, region{
			id: s.ID, label: label, names: label, in: 1 << i,
			size: cmp.Or(s.Size, UsualSize), stated: s.Size > 0, items: s.Items, style: style,
		})
	}
	seen := map[members]struct{}{}
	for _, o := range d.Overlaps {
		r, err := overlap(o, index, regions[:len(d.Sets)])
		if err != nil {
			return nil, err
		}
		if _, twice := seen[r.in]; twice {
			return nil, &diagram.InvalidError{ID: r.id, Reason: "the sets have two overlaps"}
		}
		seen[r.in] = struct{}{}
		regions = append(regions, r)
	}
	count := 0
	for _, r := range regions {
		count += 1 + len(r.items)
		if slices.ContainsFunc(r.items, func(i Item) bool { return i.Label == "" }) {
			return nil, &diagram.InvalidError{ID: r.id, Reason: "an item has no label"}
		}
	}
	slices.SortStableFunc(regions[len(d.Sets):], func(a, b region) int {
		return cmp.Compare(bits.OnesCount(uint(a.in)), bits.OnesCount(uint(b.in)))
	})
	return regions, limit.Elements(count)
}

func overlap(o Overlap, index map[string]int, sets []region) (region, error) {
	r := region{id: strings.Join(o.Sets, ","), label: o.Label, stated: o.Size > 0, items: o.Items, style: o.Style}
	if len(o.Sets) < 2 {
		return region{}, &diagram.InvalidError{ID: r.id, Reason: "an overlap needs two sets"}
	}
	for _, id := range o.Sets {
		i, known := index[id]
		if !known {
			return region{}, &diagram.InvalidError{ID: r.id, Reason: "set " + strconv.Quote(id) + " does not exist"}
		}
		if r.in.has(i) {
			return region{}, &diagram.InvalidError{ID: r.id, Reason: "set " + strconv.Quote(id) + " is named twice"}
		}
		r.in |= 1 << i
	}
	var ids, names []string
	smallest := float64(MaxSize)
	for i, s := range sets {
		if r.in.has(i) {
			ids, names = append(ids, s.id), append(names, s.label)
			smallest = min(smallest, s.size)
		}
	}
	r.id, r.names = strings.Join(ids, ","), strings.Join(names, " & ")
	if !(o.Size >= 0 && o.Size <= smallest) {
		return region{}, &diagram.InvalidError{ID: r.id, Reason: "size is not a number from 0 to that of the smallest of its sets"}
	}
	r.size = cmp.Or(o.Size, smallest/float64(len(ids)*len(ids)))
	return r, nil
}

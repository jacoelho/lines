// Package tracks turns the columns and rows in which boxes stand into rectangles. A column or row is a track.
package tracks

import (
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Track is a column or a row.
type Track struct {
	Size          int
	Before, After int // room for the borders of the containers that begin and end at the track
	Gap           int // before the borders at its start
	Start         int // of what stands in it
}

// Span is what an item takes of the tracks, with the room that a container needs around them.
type Span struct {
	First, Last int
	Lead, Trail int
}

// Frame gives containers the room for their borders, and for those of the containers inside them that begin or end
// where they do. The spans are by graph.ItemIndex.
func Frame(p *graph.Problem, across, down []Span) {
	for i := len(p.Items) - 1; i >= 0; i-- {
		it := p.Items[i]
		if it.Kind == graph.Container {
			frame := p.Frame(graph.ItemIndex(i))
			across[i].Lead, across[i].Trail = across[i].Lead+frame.Side, across[i].Trail+frame.Side
			down[i].Lead, down[i].Trail = down[i].Lead+frame.Top, down[i].Trail+frame.Bottom
		}
		if it.Parent != graph.NoItem {
			across[it.Parent].hold(across[i])
			down[it.Parent].hold(down[i])
		}
	}
}

func (s *Span) hold(inner Span) {
	if inner.First == s.First {
		s.Lead = max(s.Lead, inner.Lead)
	}
	if inner.Last == s.Last {
		s.Trail = max(s.Trail, inner.Trail)
	}
}

// Of returns the tracks that the spans use, with a gap before each.
func Of(spans []Span, gap int) []Track {
	count := 0
	for _, s := range spans {
		count = max(count, s.Last+1)
	}
	all := make([]Track, count)
	for i := range all {
		all[i].Gap = gap
	}
	for _, s := range spans {
		all[s.First].Before = max(all[s.First].Before, s.Lead)
		all[s.Last].After = max(all[s.Last].After, s.Trail)
	}
	return all
}

// Widen makes a track at least as large as needed.
func (t *Track) Widen(size int) { t.Size = max(t.Size, size) }

// Leave makes the gap before a track at least as long as needed. Nothing follows the last track.
func Leave(tracks []Track, i, need int) {
	if i < len(tracks) {
		tracks[i].Gap = max(tracks[i].Gap, need)
	}
}

// WidenFor makes tracks larger until a container has the length for its heading. They grow by whole steps.
func WidenFor(tracks []Track, s Span, need, step int) {
	have := s.Lead + s.Trail - tracks[s.First].Gap - tracks[s.First].Before - tracks[s.Last].After
	for _, t := range tracks[s.First : s.Last+1] {
		have += t.Gap + t.Before + t.Size + t.After
	}
	if have >= need {
		return
	}
	each := graph.RoundUp(graph.RoundUp(need-have, s.Last-s.First+1)/(s.Last-s.First+1), step)
	for i := s.First; i <= s.Last; i++ {
		tracks[i].Size += each
	}
}

// Rects puts the tracks behind each other and returns the rectangles of the items. A container covers its tracks, and
// a leaf stands in the middle of its column and row.
func Rects(p *graph.Problem, sizes []graph.Size, across, down []Span, columns, rows []Track) []graph.Rect {
	grid := graph.Grid(p.Gap)
	setStarts(columns)
	setStarts(rows)
	rects := make([]graph.Rect, len(p.Items))
	for i, it := range p.Items {
		x, y := across[i], down[i]
		first, top, last, bottom := columns[x.First], rows[y.First], columns[x.Last], rows[y.Last]
		if it.Kind == graph.Container {
			r := graph.Rect{X: first.Start - x.Lead, Y: top.Start - y.Lead}
			r.Width, r.Height = last.Start+last.Size+x.Trail-r.X, bottom.Start+bottom.Size+y.Trail-r.Y
			rects[i] = r
			continue
		}
		rects[i] = graph.Rect{
			X:     first.Start + graph.Port(first.Size, grid.X) - graph.Port(sizes[i].Width, grid.X),
			Y:     top.Start + graph.Port(top.Size, grid.Y) - graph.Port(sizes[i].Height, grid.Y),
			Width: sizes[i].Width, Height: sizes[i].Height,
		}
	}
	return rects
}

func setStarts(tracks []Track) {
	at := 0
	for i := range tracks {
		t := &tracks[i]
		if i > 0 {
			at += t.Gap
		}
		t.Start = at + t.Before
		at = t.Start + t.Size + t.After
	}
}

// Package timeline describes timelines: periods in their order, with the events of each.
package timeline

import (
	"context"
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a timeline. Its boxes have the IDs section-1, period-1-1 and event-1-1-1, which count from the first
// section, in it and in the period.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  Direction
	Sections   []Section
}

// Direction is the way in which time runs.
type Direction int

// The directions. A timeline to the right that is wider than its medium runs down when that fits.
const (
	Right Direction = iota
	Down
)

// Section is an age that holds periods. Periods outside every age are in a section without a name.
type Section struct {
	Name    string
	Periods []Period
}

// Period is a time with its events in their order.
type Period struct {
	Name   string
	Events []string
}

// Arrange places the timeline for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.check(); err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	if len(d.Sections) > 0 {
		if d.Direction == Right {
			s = d.across(m)
		}
		if d.Direction == Down || m.MaxWidth > 0 && s.Size.Width > m.MaxWidth {
			if down := d.down(m); d.Direction == Down || down.Size.Width <= m.MaxWidth {
				s = down
			}
		}
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check() error {
	if err := validate.Known(d.Direction, "", Right, Down); err != nil {
		return err
	}
	count := len(d.Sections)
	for _, section := range d.Sections {
		count += len(section.Periods)
		for _, period := range section.Periods {
			count += len(period.Events)
		}
	}
	if err := limit.Elements(count); err != nil {
		return err
	}
	for i, section := range d.Sections {
		if section.Name == "" && len(section.Periods) == 0 {
			return &diagram.InvalidError{ID: columns.SectionID(i), Reason: "a section has no name and no period"}
		}
		for k, period := range section.Periods {
			if period.Name == "" {
				return &diagram.InvalidError{ID: periodID(i, k), Reason: "a period has no name"}
			}
			for n, event := range period.Events {
				if event == "" {
					return &diagram.InvalidError{ID: eventID(i, k, n), Reason: "an event has no text"}
				}
			}
		}
	}
	return nil
}

func periodID(section, period int) string { return fmt.Sprintf("period-%d-%d", section+1, period+1) }

func eventID(section, period, event int) string {
	return fmt.Sprintf("event-%d-%d-%d", section+1, period+1, event+1)
}

func (d Diagram) named() bool {
	for _, section := range d.Sections {
		if section.Name != "" {
			return true
		}
	}
	return false
}

// Package journey describes user journeys: the tasks of people, and how content they are with each.
package journey

import (
	"context"
	"fmt"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a user journey. Its boxes have the IDs section-1 and task-1-1, which count from the first section and in it,
// and the mark of a score has the ID score-1-1. In a terminal it is a table, where a task has the rectangle of the bar for
// its score, and none when that is 0.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Sections   []Section
}

// Section is a part of the journey. Tasks outside every part are in a section without a name.
type Section struct {
	Name  string
	Tasks []Task
}

// Task is one step. Its score goes from 0, the worst, to MaxScore.
type Task struct {
	Name   string
	Score  int
	Actors []string // each once
}

// MaxScore is the best score of a task.
const MaxScore = 5

// Arrange places the journey for a medium.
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
	if lettering.InCells(m) {
		s = d.table(m)
	} else {
		s = d.picture(m)
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check() error {
	count := len(d.Sections)
	for _, section := range d.Sections {
		count += len(section.Tasks)
		for _, task := range section.Tasks {
			count += len(task.Actors)
		}
	}
	if err := limit.Elements(count); err != nil {
		return err
	}
	for i, section := range d.Sections {
		if section.Name == "" && len(section.Tasks) == 0 {
			return &diagram.InvalidError{ID: columns.SectionID(i), Reason: "a section has no name and no task"}
		}
		for k, task := range section.Tasks {
			if err := task.check(taskID(i, k)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t Task) check(id string) error {
	if t.Name == "" {
		return &diagram.InvalidError{ID: id, Reason: "a task has no name"}
	}
	if t.Score < 0 || t.Score > MaxScore {
		return &diagram.InvalidError{ID: id, Reason: fmt.Sprintf("score %d is not from 0 to %d", t.Score, MaxScore)}
	}
	actors := slices.Sorted(slices.Values(t.Actors))
	if len(actors) > 0 && actors[0] == "" {
		return &diagram.InvalidError{ID: id, Reason: "an actor has no name"}
	}
	if len(slices.Compact(actors)) < len(t.Actors) {
		return &diagram.InvalidError{ID: id, Reason: "an actor is named twice"}
	}
	return nil
}

func taskID(section, task int) string { return fmt.Sprintf("task-%d-%d", section+1, task+1) }

// actors returns the names of all actors in the order of their first task.
func (d Diagram) actors() []string {
	var names []string
	known := map[string]bool{}
	for _, section := range d.Sections {
		for _, task := range section.Tasks {
			for _, name := range task.Actors {
				if !known[name] {
					known[name] = true
					names = append(names, name)
				}
			}
		}
	}
	return names
}

package sequence

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// columnIndex is the place of a participant, from left to right.
type columnIndex int

// cast is what the steps of a diagram use: its columns and the names of its messages in time order.
type cast struct {
	columns    []Participant
	byID       map[string]columnIndex
	messageIDs []string
	texts      []string
}

func (d Diagram) cast(o diagram.Options) (cast, error) {
	c := cast{byID: map[string]columnIndex{}}
	if err := cmp.Or(
		validate.Known(d.Rows, "", TopOnly, TopAndBottom), validate.Known(d.Numbering, "", Unnumbered, Numbered),
	); err != nil {
		return cast{}, err
	}
	for _, p := range d.Participants {
		if _, twice := c.byID[p.ID]; twice {
			return cast{}, &diagram.InvalidError{ID: p.ID, Reason: "ID is used twice"}
		}
		if err := c.use(p); err != nil {
			return cast{}, err
		}
	}
	var messages []Message
	active := map[string]int{}
	if err := c.visit(d.Steps, &messages, active); err != nil {
		return cast{}, err
	}
	if err := limit.Edges(len(messages), o.MaxEdges); err != nil {
		return cast{}, err
	}
	ids := make([]string, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	var err error
	c.messageIDs, err = validate.NameEdges(ids, func(i int) string { return validate.EdgeName("", messages[i].From, messages[i].To) })
	return c, err
}

func (c *cast) use(p Participant) error {
	if p.ID == "" {
		return &diagram.InvalidError{Reason: "a participant has no ID"}
	}
	if _, known := c.byID[p.ID]; known {
		return nil
	}
	c.byID[p.ID] = columnIndex(len(c.columns))
	c.columns = append(c.columns, p)
	if p.Label == "" {
		p.Label = p.ID
		c.columns[len(c.columns)-1].Label = p.ID
	}
	c.texts = append(c.texts, p.Label)
	return nil
}

func (c *cast) visit(steps []Step, messages *[]Message, active map[string]int) error {
	for _, s := range steps {
		var used []string
		switch s := s.(type) {
		case Message:
			name := validate.EdgeName(s.ID, s.From, s.To)
			if _, err := validate.Lookup(strokes, s.Line, name); err != nil {
				return err
			}
			if _, err := validate.Lookup(heads, s.Head, name); err != nil {
				return err
			}
			used = []string{s.From, s.To}
			*messages = append(*messages, s)
			c.texts = append(c.texts, s.Text)
		case Note:
			if err := validate.Known(s.Side, "", Over, LeftOf, RightOf); err != nil {
				return err
			}
			used = s.Over
			c.texts = append(c.texts, s.Text)
			if len(s.Over) == 0 {
				return &diagram.InvalidError{Reason: fmt.Sprintf("the note %q has no participant", s.Text)}
			}
		case Activation:
			if err := validate.Known(s.Change, s.Participant, Start, End); err != nil {
				return err
			}
			used = []string{s.Participant}
			if s.Change == Start {
				active[s.Participant]++
			} else if active[s.Participant]--; active[s.Participant] < 0 {
				return &diagram.InvalidError{ID: s.Participant, Reason: "an activation ends that never started"}
			}
		case Frame:
			if err := s.check(); err != nil {
				return err
			}
			for _, section := range s.Sections {
				c.texts = append(c.texts, section.Label)
				if err := c.visit(section.Steps, messages, active); err != nil {
					return err
				}
			}
		default:
			return &diagram.InvalidError{Reason: fmt.Sprintf("a step is a %T", s)}
		}
		for _, id := range used {
			if err := c.use(Participant{ID: id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f Frame) check() error {
	if _, err := validate.Lookup(frameWords, f.Kind, ""); err != nil {
		return err
	}
	divided := slices.Contains([]FrameKind{Alt, Par, Critical}, f.Kind)
	if n := len(f.Sections); n == 0 || n > 1 && !divided {
		return &diagram.InvalidError{Reason: fmt.Sprintf("a frame of kind %s has %d sections", frameWords[f.Kind], n)}
	}
	return nil
}

var frameWords = map[FrameKind]string{
	Loop: "loop", Alt: "alt", Opt: "opt", Par: "par", Critical: "critical", Break: "break",
}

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
	groupOf    []groupIndex // by columnIndex
	groups     []span
	lives      map[string]life // of the participants that steps use
}

type groupIndex int

const noGroup groupIndex = -1

// span is the first and the last column of a group.
type span struct{ first, last columnIndex }

type life int

const (
	alive life = iota + 1
	ended
)

func (d Diagram) cast(o diagram.Options) (cast, error) {
	c := cast{byID: map[string]columnIndex{}, lives: map[string]life{}}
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
	if err := c.group(d.Groups); err != nil {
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
	if _, err := validate.Lookup(shapes, p.Kind, p.ID); err != nil {
		return err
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

// group finds the columns of each group.
func (c *cast) group(groups []Group) error {
	c.groupOf = slices.Repeat([]groupIndex{noGroup}, len(c.columns))
	for i, g := range groups {
		if len(g.Participants) == 0 {
			return &diagram.InvalidError{Reason: fmt.Sprintf("the group %q has no participant", g.Label)}
		}
		if err := checkTransparency(g.Transparency); err != nil {
			return err
		}
		s := span{first: columnIndex(len(c.columns))}
		for _, id := range g.Participants {
			at, known := c.byID[id]
			switch {
			case !known:
				return &diagram.InvalidError{ID: id, Reason: "a group names a participant that does not exist"}
			case c.groupOf[at] != noGroup:
				return &diagram.InvalidError{ID: id, Reason: "is in a group twice"}
			}
			c.groupOf[at] = groupIndex(i)
			s.first, s.last = min(s.first, at), max(s.last, at)
		}
		if int(s.last-s.first) >= len(g.Participants) {
			return &diagram.InvalidError{Reason: fmt.Sprintf("the participants of the group %q do not stand side by side", g.Label)}
		}
		c.groups = append(c.groups, s)
		c.texts = append(c.texts, g.Label)
	}
	return nil
}

func checkTransparency(t int) error {
	if t < 0 || t > 100 {
		return &diagram.InvalidError{Reason: fmt.Sprintf("a transparency of %d is no percentage", t)}
	}
	return nil
}

// maxNumber keeps the numbers of all messages within an integer.
const maxNumber = 1_000_000_000

func (n Number) check() error {
	if n.Start < 0 || n.Step < 0 || n.Start > maxNumber || n.Step > maxNumber {
		return &diagram.InvalidError{Reason: fmt.Sprintf("messages cannot count from %d by %d, both must be between 0 and %d", n.Start, n.Step, maxNumber)}
	}
	if n.Step == 0 && n.Start > 0 {
		return &diagram.InvalidError{Reason: fmt.Sprintf("messages cannot count from %d by 0", n.Start)}
	}
	return nil
}

func (m Message) check(name string) error {
	_, line := validate.Lookup(strokes, m.Line, name)
	_, tail := validate.Lookup(tails, m.Tail, name)
	_, head := validate.Lookup(heads, m.Head, name)
	return cmp.Or(line, tail, head, validate.Known(m.Destroys, name, NoParticipant, Receiver, Sender))
}

// live refuses a step that uses participants before or after their life.
func (c *cast) live(s Step, used []string) error {
	if a, ok := s.(Activation); ok && a.Change == End {
		return nil
	}
	m, message := s.(Message)
	if message && m.Creates && (m.From == m.To || c.lives[m.To] != 0) {
		return &diagram.InvalidError{ID: m.To, Reason: "is used before the message that creates it"}
	}
	for _, id := range used {
		if c.lives[id] == ended {
			return &diagram.InvalidError{ID: id, Reason: "is used after the message that ends it"}
		}
		c.lives[id] = alive
	}
	if message {
		switch m.Destroys {
		case Receiver:
			c.lives[m.To] = ended
		case Sender:
			c.lives[m.From] = ended
		}
	}
	return nil
}

func (c *cast) visit(steps []Step, messages *[]Message, active map[string]int) error {
	for _, s := range steps {
		var used []string
		switch s := s.(type) {
		case Message:
			if err := s.check(validate.EdgeName(s.ID, s.From, s.To)); err != nil {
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
		case Region:
			if err := checkTransparency(s.Transparency); err != nil {
				return err
			}
			if err := c.visit(s.Steps, messages, active); err != nil {
				return err
			}
		case Number:
			if err := s.check(); err != nil {
				return err
			}
		default:
			return &diagram.InvalidError{Reason: fmt.Sprintf("a step is a %T", s)}
		}
		for _, id := range used {
			if err := c.use(Participant{ID: id}); err != nil {
				return err
			}
		}
		if err := c.live(s, used); err != nil {
			return err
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

package sequence_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sequence"
)

func medium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * len(text), Height: 20}
		},
		Gap: diagram.Size{Width: 24, Height: 24}, Padding: diagram.Size{Width: 16, Height: 10},
	}
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func TestActivationsLeaveTheTextsOfFramesReadable(t *testing.T) {
	d := sequence.Diagram{Steps: []sequence.Step{
		sequence.Message{From: "a", To: "b", Text: "hi"},
		sequence.Activation{Participant: "a"}, sequence.Activation{Participant: "b"}, sequence.Activation{Participant: "b"},
		sequence.Frame{Kind: sequence.Alt, Sections: []sequence.Section{
			{Label: "a rather long condition", Steps: []sequence.Step{sequence.Message{From: "a", To: "b", Text: "one"}}},
			{Label: "another long condition", Steps: []sequence.Step{sequence.Message{From: "b", To: "a", Text: "two"}}},
		}},
	}}
	s, err := d.Arrange(t.Context(), medium(), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var frame, tab diagram.Box
	for _, b := range s.Boxes {
		switch b.Shape {
		case diagram.Container:
			frame = b
		case diagram.Tab:
			tab = b
		}
	}
	for _, text := range s.Texts {
		if text.Owner != frame.ID && text.Owner != tab.ID {
			continue
		}
		if text.Rect.X < frame.Rect.X || text.Rect.X+text.Rect.Width > frame.Rect.X+frame.Rect.Width {
			t.Errorf("text %q at %v leaves its frame %v", text.Lines, text.Rect, frame.Rect)
		}
		for _, b := range s.Boxes {
			if b.Shape == diagram.Activation && overlap(text.Rect, b.Rect) {
				t.Errorf("the activation %v covers the text %q at %v", b.Rect, text.Lines, text.Rect)
			}
		}
	}
}

func TestActivationsCoverTheirLifeline(t *testing.T) {
	d := sequence.Diagram{Steps: []sequence.Step{
		sequence.Message{From: "a", To: "b", Text: "hi"},
		sequence.Activation{Participant: "b"}, sequence.Activation{Participant: "b"},
		sequence.Message{ID: "back", From: "b", To: "a", Text: "one"},
	}}
	s, err := d.Arrange(t.Context(), medium(), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var bars []diagram.Box
	for _, b := range s.Boxes {
		if b.Shape == diagram.Activation {
			bars = append(bars, b)
		}
	}
	if len(bars) != 2 || !overlap(bars[0].Rect, bars[1].Rect) || bars[1].Rect.X <= bars[0].Rect.X {
		t.Fatalf("got the activations %+v, want two that overlap, the inner one further right", bars)
	}
	crossed := false
	for _, l := range s.Lines {
		for _, b := range bars {
			switch {
			case l.Role == diagram.GuideLine && l.Layer >= b.Layer:
				t.Errorf("the lifeline %+v is not under the activation %+v", l, b)
			case l.ID == "back" && l.Layer < b.Layer:
				t.Errorf("the message %+v is under the activation %+v", l, b)
			}
			at := l.Points[0].X
			crossed = crossed || l.Role == diagram.GuideLine && b.Rect.X < at && at < b.Rect.X+b.Rect.Width
		}
	}
	if !crossed {
		t.Error("no activation stands on a lifeline")
	}
}

func TestActivationLeavesTheEndOfATabVisible(t *testing.T) {
	seen := 0
	for width := 1; width < 14; width++ {
		a, b := strings.Repeat("i", width), "ll"
		s, err := sequence.Diagram{Steps: []sequence.Step{
			sequence.Message{From: a, To: b}, sequence.Activation{Participant: a}, sequence.Activation{Participant: b},
			sequence.Frame{Kind: sequence.Critical, Sections: []sequence.Section{{Steps: []sequence.Step{sequence.Message{From: a, To: b}}}}},
		}}.Arrange(t.Context(), medium(), diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, tab := range s.Boxes {
			if tab.Shape != diagram.Tab {
				continue
			}
			seen++
			end := tab.Rect.X + tab.Rect.Width
			for _, bar := range s.Boxes {
				if bar.Shape == diagram.Activation && bar.Rect.X < end && end < bar.Rect.X+bar.Rect.Width {
					t.Errorf("width %d: the activation %v covers the end of the tab %v", width, bar.Rect, tab.Rect)
				}
			}
		}
	}
	if seen != 13 {
		t.Errorf("got %d tabs, want 13", seen)
	}
}

func TestNumberStandsBeforeTheTextOfItsMessage(t *testing.T) {
	d := sequence.Diagram{Numbering: sequence.Numbered, Steps: []sequence.Step{
		sequence.Message{ID: "first", From: "a", To: "b", Text: "hi"},
		sequence.Message{ID: "second", From: "b", To: "b", Text: "wait"},
		sequence.Message{ID: "third", From: "b", To: "a"},
	}}
	s, err := d.Arrange(t.Context(), medium(), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	numbers, texts := map[string]diagram.Text{}, map[string]diagram.Text{}
	for _, x := range s.Texts {
		switch x.Role {
		case diagram.NumberText:
			numbers[x.Owner] = x
		case diagram.MessageText:
			texts[x.Owner] = x
		}
	}
	for id, want := range map[string]string{"first": "1", "second": "2", "third": "3"} {
		number := numbers[id]
		if len(number.Lines) != 1 || strings.TrimSpace(number.Lines[0]) != want {
			t.Errorf("%s has the number %q, want %s", id, number.Lines, want)
		}
		if text, ok := texts[id]; ok && number.Rect.X+number.Rect.Width > text.Rect.X {
			t.Errorf("%s: the number at %v is not before the text at %v", id, number.Rect, text.Rect)
		}
	}
	if len(texts) != 2 {
		t.Errorf("got %d message texts, want 2", len(texts))
	}
	third, alone := s.Lines[slices.IndexFunc(s.Lines, func(l diagram.Line) bool { return l.ID == "third" })], numbers["third"].Rect
	if off := 2*alone.X + alone.Width - third.Points[0].X - third.Points[1].X; off < -1 || off > 1 {
		t.Errorf("the number at %v is not in the middle of the line %v, which has no text", alone, third.Points)
	}
}

func TestInvalidDiagramsAreRefused(t *testing.T) {
	hi := sequence.Message{ID: "hi", From: "a", To: "b"}
	for name, d := range map[string]sequence.Diagram{
		"participant twice":        {Participants: []sequence.Participant{{ID: "a"}, {ID: "a"}}},
		"message twice":            {Steps: []sequence.Step{hi, hi}},
		"message without receiver": {Steps: []sequence.Step{sequence.Message{From: "a"}}},
		"note without participant": {Steps: []sequence.Step{sequence.Note{Text: "x"}}},
		"end without start":        {Steps: []sequence.Step{sequence.Activation{Participant: "a", Change: sequence.End}}},
		"frame without section":    {Steps: []sequence.Step{sequence.Frame{Kind: sequence.Alt}}},
		"loop with two sections":   {Steps: []sequence.Step{sequence.Frame{Sections: make([]sequence.Section, 2)}}},
	} {
		_, err := d.Arrange(t.Context(), medium(), diagram.Options{})
		if invalid := new(diagram.InvalidError); !errors.As(err, &invalid) {
			t.Errorf("%s: got %v, want an InvalidError", name, err)
		}
	}
}

func TestFrameEnclosesTheTextOfAMessageToOneself(t *testing.T) {
	cells := diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size { return diagram.Size{Width: len(text), Height: 1} },
		Gap:     diagram.Size{Width: 4, Height: 3}, Padding: diagram.Size{Width: 2, Height: 1},
	}
	d := sequence.Diagram{Steps: []sequence.Step{
		sequence.Message{From: "a", To: "b", Text: "hi"},
		sequence.Frame{Kind: sequence.Critical, Sections: []sequence.Section{{Steps: []sequence.Step{
			sequence.Message{ID: "loop", From: "b", To: "b", Text: "a rather long text"},
		}}}},
	}}
	for name, m := range map[string]diagram.Medium{"units": medium(), "cells": cells} {
		t.Run(name, func(t *testing.T) {
			s, err := d.Arrange(t.Context(), m, diagram.Options{})
			if err != nil {
				t.Fatal(err)
			}
			var frame, text diagram.Rect
			for _, b := range s.Boxes {
				if b.Shape == diagram.Container {
					frame = b.Rect
				}
			}
			for _, x := range s.Texts {
				if x.Owner == "loop" {
					text = x.Rect
				}
			}
			// In cells, the border takes the last column of the frame.
			if text.Width == 0 || text.X <= frame.X || text.X+text.Width >= frame.X+frame.Width {
				t.Errorf("the text %v is not inside the frame %v", text, frame)
			}
		})
	}
}

func TestNoteAndMessageDoNotShareAnID(t *testing.T) {
	d := sequence.Diagram{Steps: []sequence.Step{
		sequence.Message{ID: "note 1", From: "a", To: "b"}, sequence.Note{Over: []string{"a"}, Text: "x"},
	}}
	s, err := d.Arrange(t.Context(), medium(), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range s.Boxes {
		if b.ID == "note 1" {
			t.Errorf("a box has the ID of the message: %+v", b)
		}
	}
}

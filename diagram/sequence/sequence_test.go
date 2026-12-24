package sequence_test

import (
	"errors"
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
	var frame diagram.Box
	for _, b := range s.Boxes {
		if b.Shape == diagram.Container {
			frame = b
		}
	}
	for _, text := range s.Texts {
		if text.Owner != frame.ID {
			continue
		}
		if text.Rect.X < frame.Rect.X || text.Rect.X+text.Rect.Width > frame.Rect.X+frame.Rect.Width {
			t.Errorf("text %q at %v leaves its frame %v", text.Lines, text.Rect, frame.Rect)
		}
		for _, b := range s.Boxes {
			if b.Shape == diagram.Bar && overlap(text.Rect, b.Rect) {
				t.Errorf("the activation %v covers the text %q at %v", b.Rect, text.Lines, text.Rect)
			}
		}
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

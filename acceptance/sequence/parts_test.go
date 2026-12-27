package sequence_test

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sequence"
	"github.com/jacoelho/lines/render/terminal"
)

func textWith(t *testing.T, s diagram.Scene, word string) diagram.Text {
	t.Helper()
	for _, text := range s.Texts {
		if strings.Contains(strings.Join(text.Lines, " "), word) {
			return text
		}
	}
	t.Fatalf("no text shows %q", word)
	return diagram.Text{}
}

func messageWith(t *testing.T, s diagram.Scene, word string) diagram.Line {
	t.Helper()
	owner := textWith(t, s, word).Owner
	for _, l := range s.Lines {
		if l.ID == owner {
			return l
		}
	}
	t.Fatalf("%q belongs to no line", word)
	return diagram.Line{}
}

func inside(a, b diagram.Rect) bool {
	return a.X >= b.X && a.Y >= b.Y && a.X+a.Width <= b.X+b.Width && a.Y+a.Height <= b.Y+b.Height
}

func apart(a, b diagram.Rect) bool {
	return a.X+a.Width <= b.X || b.X+b.Width <= a.X || a.Y+a.Height <= b.Y || b.Y+b.Height <= a.Y
}

func TestGroupsStandAroundTheirParticipantsAlone(t *testing.T) {
	const text = "sequenceDiagram\n  participant Out\n  box Kitchen and dining room of the house\n    actor Ann\n    participant Bob\n  end\n  box Office\n    participant Eve\n  end\n  Out->>Ann: Hi\n  Bob->>Bob: think\n  Bob->>Eve: Go\n"
	d := parse(t, text)
	for _, width := range []int{0, 260, 420} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := imageMedium()
			m.MaxWidth = width
			s, err := d.Arrange(t.Context(), m, diagram.Options{})
			if err != nil {
				t.Fatal(err)
			}
			boxOf := func(id string) diagram.Rect {
				for _, b := range s.Boxes {
					if b.ID == id {
						return b.Rect
					}
				}
				t.Fatalf("no box %q", id)
				return diagram.Rect{}
			}
			kitchen, office := boxOf(textWith(t, s, "Kitchen").Owner), boxOf(textWith(t, s, "Office").Owner)
			for id, group := range map[string]diagram.Rect{"Ann": kitchen, "Bob": kitchen, "Eve": office} {
				for _, r := range columns(s, id)[id] {
					if !inside(r, group) {
						t.Errorf("%s at %+v is outside its group %+v", id, r, group)
					}
				}
			}
			if out := columns(s, "Out")["Out"][0]; !apart(out, kitchen) {
				t.Errorf("Out at %+v is in the group %+v", out, kitchen)
			}
			if !apart(kitchen, office) {
				t.Errorf("the groups %+v and %+v overlap", kitchen, office)
			}
			for _, b := range s.Boxes {
				if !inside(b.Rect, diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}) {
					t.Errorf("%s at %+v is outside the drawing %+v", b.ID, b.Rect, s.Size)
				}
			}
			for i, a := range s.Texts {
				if !inside(a.Rect, diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}) {
					t.Errorf("%q at %+v is outside the drawing %+v", a.Lines, a.Rect, s.Size)
				}
				for _, b := range s.Texts[:i] {
					if !apart(a.Rect, b.Rect) {
						t.Errorf("%q at %+v and %q at %+v overlap", a.Lines, a.Rect, b.Lines, b.Rect)
					}
				}
			}
		})
	}
}

func TestCreatedParticipantStandsAtItsMessageAndEndsAtItsLast(t *testing.T) {
	s := arrange(t, parse(t, "sequenceDiagram\n  a->>b: first\n  create participant c\n  b->>c: birth\n  destroy c\n  c->>a: last\n  a->>b: after\n"))
	found := columns(s, "a", "b", "c")
	if len(found["c"]) != 1 || len(found["a"]) != 2 || len(found["b"]) != 2 {
		t.Fatalf("got %d, %d and %d boxes for a, b and c, want 2, 2 and 1", len(found["a"]), len(found["b"]), len(found["c"]))
	}
	head := found["c"][0]
	birth := messageWith(t, s, "birth")
	tip := birth.Points[len(birth.Points)-1]
	if tip.X != head.X || tip.Y <= head.Y || tip.Y >= head.Y+head.Height {
		t.Errorf("the message ends at %v, want it at the left side of the box %+v", tip, head)
	}
	if _, bottom := heights(messageWith(t, s, "first")); head.Y <= bottom {
		t.Errorf("the box of c starts at %d, want it below the first message at %d", head.Y, bottom)
	}
	_, last := heights(messageWith(t, s, "last"))
	after, _ := heights(messageWith(t, s, "after"))
	crosses := 0
	for _, l := range s.Lines {
		end := l.Points[len(l.Points)-1]
		if l.Head != diagram.CrossMarker {
			continue
		}
		crosses++
		if end.X != centre(head) || end.Y < last || end.Y > after {
			t.Errorf("the cross is at %v, want it on the lifeline at %d between %d and %d", end, centre(head), last, after)
		}
	}
	if crosses != 1 {
		t.Errorf("got %d crosses, want 1", crosses)
	}
}

func TestRegionHoldsItsMessagesAndNoOthers(t *testing.T) {
	s := arrange(t, parse(t, "sequenceDiagram\n  a->>b: before\n  rect rgba(255, 0, 0, 0.5)\n    a->>b: within\n    loop again\n      b->>c: deep\n    end\n  end\n  a->>b: behind\n"))
	var region *diagram.Box
	for i, b := range s.Boxes {
		if b.Style.Fill == diagram.RGB(255, 0, 0) {
			region = &s.Boxes[i]
		}
	}
	if region == nil || region.Transparency != 50 {
		t.Fatalf("got the region %+v, want a red one of 50 percent", region)
	}
	for word, want := range map[string]bool{"before": false, "within": true, "deep": true, "behind": false} {
		if got := inside(textWith(t, s, word).Rect, region.Rect); got != want {
			t.Errorf("%q in the region: got %t, want %t", word, got, want)
		}
	}
}

func TestNumbersFollowTheirStatements(t *testing.T) {
	message := func(text string) sequence.Message { return sequence.Message{From: "a", To: "b", Text: text} }
	s := arrange(t, sequence.Diagram{Numbering: sequence.Numbered, Steps: []sequence.Step{
		message("one"), message("two"),
		sequence.Number{Start: 1_000_000_000, Step: 1_000_000_000}, message("large"), message("larger"),
		sequence.Number{}, message("none"),
		sequence.Number{Start: 0, Step: 3}, message("zero"), message("three"),
	}})
	want := map[string]string{"one": "1", "two": "2", "large": "1000000000", "larger": "2000000000", "none": "", "zero": "0", "three": "3"}
	for word, number := range want {
		got := ""
		for _, text := range s.Texts {
			if text.Owner == messageWith(t, s, word).ID && !strings.Contains(text.Lines[0], word) {
				got = strings.TrimSpace(text.Lines[0])
			}
		}
		if got != number {
			t.Errorf("message %s has the number %q, want %q", word, got, number)
		}
	}
}

func TestEveryPartShowsInEveryOutput(t *testing.T) {
	text, err := os.ReadFile("../../docs/gallery/45-sequence-parts.mmd")
	if err != nil {
		t.Fatal(err)
	}
	d := parse(t, string(text))
	labels := []string{
		"Customer", "Web", "Orders", "Ledger", "Mail queue", "Archive", "Invoice", "Worker", "Shop", "Billing",
		"10", "15", "20", "25", "30", "45", "50", "Compare prices", "Keep a copy", "Pack the order",
	}
	first, second := renderAll(t, d), renderAll(t, d)
	if !bytes.Equal(first.svg.Data, second.svg.Data) || !reflect.DeepEqual(first.terminal, second.terminal) {
		t.Error("two runs give two drawings")
	}
	picture := strings.Join(first.terminal.Lines, "\n")
	for _, label := range labels {
		if !strings.Contains(picture, label) {
			t.Errorf("the terminal does not show %q:\n%s", label, picture)
		}
	}
	shown := words(regexp.MustCompile("[^<>]+").FindAllString(string(first.svg.Data), -1))
	for word := range words(labels) {
		if shown[word] == 0 {
			t.Errorf("the SVG does not show %q", word)
		}
	}
}

func TestKindsOfParticipantDifferWithoutColour(t *testing.T) {
	for _, characters := range []terminal.Characters{terminal.Unicode, terminal.ASCII} {
		seen := map[string]sequence.ParticipantKind{}
		for kind := sequence.Plain; kind <= sequence.Queue; kind++ {
			out, err := terminal.Render(t.Context(), sequence.Diagram{Participants: []sequence.Participant{{ID: "x", Kind: kind}}}, terminal.Options{Characters: characters})
			if err != nil {
				t.Fatal(err)
			}
			picture := strings.Join(out.Lines, "\n")
			if other, twice := seen[picture]; twice {
				t.Errorf("the kinds %d and %d look the same:\n%s", other, kind, picture)
			}
			seen[picture] = kind
		}
	}
}

func TestSecondDeclarationKeepsNameAndKind(t *testing.T) {
	d, ok := parse(t, "sequenceDiagram\n  actor A as Ann\n  A->>B: hi\n  participant A\n").(sequence.Diagram)
	want := sequence.Participant{ID: "A", Label: "Ann", Kind: sequence.Actor}
	if !ok || d.Participants[0] != want {
		t.Errorf("got %+v, want %+v first", d.Participants, want)
	}
}

func TestFrameGoesAroundTheParticipantCreatedInIt(t *testing.T) {
	d := parse(t, "sequenceDiagram\n  a->>b: x\n  opt maybe\n    create participant c as Clerk\n    b->>c: q\n  end\n")
	out, err := terminal.Render(t.Context(), d, terminal.Options{Width: 120})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range out.Lines {
		if _, after, found := strings.Cut(line, "Clerk"); found && strings.Contains(line, "▶") && strings.Count(after, "│") != 2 {
			t.Errorf("no border of the frame after the box of the participant:\n%s", strings.Join(out.Lines, "\n"))
		}
	}
}

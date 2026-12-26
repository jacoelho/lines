package cancellation_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
}

type watched struct {
	diagram.Diagram
	onMeasure func()
}

func (w watched) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	measure := m.Measure
	m.Measure = func(text string, role diagram.TextRole) diagram.Size {
		w.onMeasure()
		return measure(text, role)
	}
	return w.Diagram.Arrange(ctx, m, o)
}

func TestDrawingStopsSoonAfterItsContextInEveryOutput(t *testing.T) {
	const limit = time.Second

	outputs := map[string]func(context.Context, diagram.Diagram, diagram.Options) (int, error){
		"Arrange": func(ctx context.Context, d diagram.Diagram, o diagram.Options) (int, error) {
			s, err := d.Arrange(ctx, imageMedium(), o)
			return len(s.Boxes) + len(s.Lines) + len(s.Texts), err
		},
		"svg.Render": func(ctx context.Context, d diagram.Diagram, o diagram.Options) (int, error) {
			img, err := svg.Render(ctx, d, svg.Options{Layout: o})
			return len(img.Data), err
		},
		"png.Render": func(ctx context.Context, d diagram.Diagram, o diagram.Options) (int, error) {
			img, err := png.Render(ctx, d, png.Options{Layout: o})
			return len(img.Data), err
		},
		"png.Draw": func(ctx context.Context, d diagram.Diagram, o diagram.Options) (int, error) {
			drawn, err := png.Draw(ctx, d, png.Options{Layout: o})
			if drawn.Image != nil {
				return len(drawn.Image.Pix), err
			}
			return len(drawn.Nodes), err
		},
		"terminal.Render": func(ctx context.Context, d diagram.Diagram, o diagram.Options) (int, error) {
			out, err := terminal.Render(ctx, d, terminal.Options{Layout: o})
			return len(out.Lines) + len(out.Nodes), err
		},
	}
	stops := []struct {
		name  string
		want  error
		start func(context.Context) (ctx context.Context, cancel context.CancelFunc, onMeasure func(), stopped func() time.Time)
	}{
		{
			name: "cancelled before the call",
			want: context.Canceled,
			start: func(parent context.Context) (context.Context, context.CancelFunc, func(), func() time.Time) {
				ctx, cancel := context.WithCancel(parent)
				cancel()
				at := time.Now()
				return ctx, cancel, func() {}, func() time.Time { return at }
			},
		},
		{
			name: "cancelled in the first Measure call",
			want: context.Canceled,
			start: func(parent context.Context) (context.Context, context.CancelFunc, func(), func() time.Time) {
				ctx, cancel := context.WithCancel(parent)
				var once sync.Once
				var at time.Time
				onMeasure := func() {
					once.Do(func() {
						at = time.Now()
						cancel()
					})
				}
				return ctx, cancel, onMeasure, func() time.Time { return at }
			},
		},
		{
			name: "deadline of 50 ms",
			want: context.DeadlineExceeded,
			start: func(parent context.Context) (context.Context, context.CancelFunc, func(), func() time.Time) {
				at := time.Now().Add(50 * time.Millisecond)
				ctx, cancel := context.WithDeadline(parent, at)
				return ctx, cancel, func() {}, func() time.Time { return at }
			},
		},
	}

	d, o := largeFlowchart(), diagram.Options{}
	for seed := uint64(1); seed <= 100; seed++ {
		o.Seeds = append(o.Seeds, seed)
	}
	for _, stop := range stops {
		for name, output := range outputs {
			t.Run(stop.name+"/"+name, func(t *testing.T) {
				before := runtime.NumGoroutine()
				ctx, cancel, onMeasure, stopped := stop.start(t.Context())
				defer cancel()

				n, err := output(ctx, watched{Diagram: d, onMeasure: onMeasure}, o)
				returned := time.Now()

				if !errors.Is(err, stop.want) {
					t.Errorf("error is %v, want %v", err, stop.want)
				}
				if n != 0 {
					t.Errorf("result holds %d elements or bytes, want no data", n)
				}
				if took := returned.Sub(stopped()); took > limit {
					t.Errorf("returned %v after the stop, want at most %v", took, limit)
				}
				checkGoroutinesEnd(t, before)
			})
		}
	}
}

func checkGoroutinesEnd(t *testing.T, before int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			stacks := make([]byte, 1<<16)
			stacks = stacks[:runtime.Stack(stacks, true)]
			t.Errorf("%d goroutines run a second after the return, want the %d from before the call\n%s", runtime.NumGoroutine(), before, stacks)
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func largeFlowchart() flowchart.Diagram {
	const nodes, edges = 800, 2000
	d := flowchart.Diagram{Direction: diagram.Down}
	for i := range nodes {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
	}
	for i := range edges {
		d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[i%nodes].ID, To: d.Nodes[(i*37+i/nodes+1)%nodes].ID})
	}
	return d
}

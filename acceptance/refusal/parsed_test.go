package refusal_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/terminal"
)

func FuzzParsedTextIsAValidDiagram(f *testing.F) {
	for _, pattern := range []string{"../../docs/gallery/*.mmd", "../../docs/images/*.mmd"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			f.Fatalf("list %s: %d files, error %v", pattern, len(files), err)
		}
		for _, path := range files {
			text, err := os.ReadFile(path)
			if err != nil {
				f.Fatal(err)
			}
			f.Add(string(text))
		}
	}
	f.Add("stateDiagram-v2\n  state c <<choice>>\n  state c {\n    a --> b\n  }\n")
	medium := diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
	f.Fuzz(func(t *testing.T, text string) {
		d, err := mermaid.Parse(text, mermaid.Options{MaxBytes: 4_000, MaxEdges: 60})
		if _, complete := errors.AsType[*mermaid.IgnoredError](err); err != nil && !complete {
			return
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		_, err = d.Arrange(ctx, medium, diagram.Options{Seeds: []uint64{1}})
		if invalid, ok := errors.AsType[*diagram.InvalidError](err); ok {
			t.Errorf("Parse accepts the text, and Arrange refuses its diagram: %v\n%s", invalid, text)
		}
		_, err = terminal.Render(ctx, d, terminal.Options{Width: 40, Layout: diagram.Options{Seeds: []uint64{1}}})
		if invalid, ok := errors.AsType[*diagram.InvalidError](err); ok {
			t.Errorf("Parse accepts the text, and a terminal refuses its diagram: %v\n%s", invalid, text)
		}
	})
}

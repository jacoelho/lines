package lines_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// Each operation processes the first 22 files of the gallery, so that a new file does not change the measurements.
// Rendering starts with parsed diagrams.
func BenchmarkGallery(b *testing.B) {
	files, err := filepath.Glob("docs/gallery/*.mmd")
	last := slices.Index(files, "docs/gallery/22-entity-attributes.mmd")
	if err != nil || last != 21 {
		b.Fatalf("list gallery: file 22 is at place %d, error %v", last+1, err)
	}
	files = files[:last+1]
	var sources []string
	var diagrams []diagram.Diagram
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		source := string(data)
		d, err := mermaid.Parse(source, mermaid.Options{})
		if err != nil {
			b.Fatalf("%s: %v", path, err)
		}
		sources = append(sources, source)
		diagrams = append(diagrams, d)
	}
	b.Run("parse", func(b *testing.B) {
		for b.Loop() {
			for _, source := range sources {
				if _, err := mermaid.Parse(source, mermaid.Options{}); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
	for _, format := range []string{"svg", "png", "terminal", "narrow"} {
		b.Run(format, func(b *testing.B) {
			ctx := b.Context()
			for b.Loop() {
				for i, d := range diagrams {
					var err error
					switch format {
					case "svg":
						_, err = svg.Render(ctx, d, svg.Options{})
					case "png":
						_, err = png.Render(ctx, d, png.Options{})
					case "terminal":
						_, err = terminal.Render(ctx, d, terminal.Options{})
					case "narrow":
						_, err = terminal.Render(ctx, d, terminal.Options{Width: 60, Characters: terminal.ASCII, Coloring: terminal.Colored})
					}
					if _, unclear := errors.AsType[*diagram.DefectsError](err); err != nil && !unclear {
						b.Fatalf("%s: %v", files[i], err)
					}
				}
			}
		})
	}
}

//go:build ignore

// Gallery draws each Mermaid file in its directory with every output, and writes gallery.html, which shows them on one
// page.
//
//	go run docs/gallery/gallery.go
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const directory = "docs/gallery"

type sample struct {
	Name, Title, Check, Source string
	PNG, SVG                   template.URL
	Width                      int
	Terminal                   string
	Defects                    []diagram.Defect
}

func main() {
	log.SetFlags(0)
	files, err := filepath.Glob(directory + "/*.mmd")
	if err != nil || len(files) == 0 {
		log.Fatalf("no samples in %s, run this from the top of the repository (%v)", directory, err)
	}
	var samples []sample
	for _, f := range files {
		s, err := draw(f)
		if err != nil {
			log.Fatalf("%s: %v", f, err)
		}
		samples = append(samples, s)
	}
	page, err := template.ParseFiles(directory + "/gallery.tmpl")
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.Create(directory + "/gallery.html")
	if err != nil {
		log.Fatal(err)
	}
	if err := page.Execute(out, samples); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(out.Name())
}

func draw(path string) (sample, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return sample{}, err
	}
	s := sample{Name: strings.TrimSuffix(filepath.Base(path), ".mmd")}
	for line := range strings.Lines(string(text)) {
		if title, ok := strings.CutPrefix(line, "%% title: "); ok {
			s.Title = strings.TrimSpace(title)
		} else if check, ok := strings.CutPrefix(line, "%% check: "); ok {
			s.Check = strings.TrimSpace(check)
		} else {
			s.Source += line
		}
	}
	d, err := mermaid.Parse(string(text), mermaid.Options{})
	if err != nil {
		return sample{}, err
	}
	ctx := context.Background()
	pixels, err := png.Render(ctx, d, png.Options{})
	if unclear, ok := errors.AsType[*diagram.DefectsError](err); ok {
		s.Defects = unclear.Defects
	} else if err != nil {
		return sample{}, err
	}
	vector, err := svg.Render(ctx, d, svg.Options{})
	if _, unclear := errors.AsType[*diagram.DefectsError](err); err != nil && !unclear {
		return sample{}, err
	}
	characters, err := terminal.Render(ctx, d, terminal.Options{})
	if _, unclear := errors.AsType[*diagram.DefectsError](err); err != nil && !unclear {
		return sample{}, err
	}
	s.PNG, s.SVG = inline("image/png", pixels.Data), inline("image/svg+xml", vector.Data)
	s.Width = pixels.Size.Width
	s.Terminal = strings.Join(characters.Lines, "\n")
	return s, nil
}

func inline(kind string, data []byte) template.URL {
	return template.URL("data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data))
}

//go:build ignore

// Samples draws each Mermaid file in its directory as a PNG image of the same name.
//
//	go run docs/images/samples.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
)

const directory = "docs/images"

func main() {
	log.SetFlags(0)
	files, err := filepath.Glob(directory + "/*.mmd")
	if err != nil || len(files) == 0 {
		log.Fatalf("no samples in %s, run this from the top of the repository (%v)", directory, err)
	}
	for _, f := range files {
		if err := write(f); err != nil {
			log.Fatalf("%s: %v", f, err)
		}
	}
}

func write(path string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d, err := mermaid.Parse(string(text), mermaid.Options{})
	if err != nil {
		return err
	}
	image, err := png.Render(context.Background(), d, png.Options{})
	if unclear, ok := errors.AsType[*diagram.DefectsError](err); ok {
		fmt.Printf("%s: %v\n", path, unclear)
	} else if err != nil {
		return err
	}
	return os.WriteFile(strings.TrimSuffix(path, ".mmd")+".png", image.Data, 0o644)
}

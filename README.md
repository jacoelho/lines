# lines

`lines` is a Go library and a command that draw Mermaid diagrams without a browser. The library draws SVG, PNG or terminal text, from Mermaid text or from Go values. The command turns Mermaid text into an SVG or PNG file. The only dependencies are `golang.org/x/image` and `golang.org/x/text`.

![A flowchart of a web shop, with a decision, a database and a container](docs/images/flowchart.png)

`lines` is at version 0, so the Go API and the flags of the command can change between releases.

## Install

The library and the command need Go 1.27 or later and a 64-bit processor. Add the library to a module:

```sh
go get github.com/jacoelho/lines
```

Install the [command](#use-the-command):

```sh
go install github.com/jacoelho/lines/cmd/lines@latest
```

## Draw a diagram

This program reads Mermaid text, writes `diagram.svg` and prints the same diagram:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func main() {
	ctx := context.Background()
	d, err := mermaid.Parse("flowchart LR\n  A[Read] --> B[Arrange] --> C[Render]", mermaid.Options{})
	if err != nil {
		log.Fatal(err)
	}

	image, err := svg.Render(ctx, d, svg.Options{})
	if defects, ok := errors.AsType[*diagram.DefectsError](err); ok {
		log.Print(defects) // the drawing is complete, but hard to read in places
	} else if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("diagram.svg", image.Data, 0o644); err != nil {
		log.Fatal(err)
	}

	text, err := terminal.Render(ctx, d, terminal.Options{Width: 80})
	if defects, ok := errors.AsType[*diagram.DefectsError](err); ok {
		log.Print(defects)
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Join(text.Lines, "\n"))
}
```

It prints:

```text
┌──────┐    ┌─────────┐    ┌────────┐
│ Read ├───▶│ Arrange ├───▶│ Render │
└──────┘    └─────────┘    └────────┘
```

A program can also build the diagram itself. The types that all diagrams share, such as directions and styles, are in `github.com/jacoelho/lines/diagram`. This value is a flowchart with two nodes:

```go
d := flowchart.Diagram{
	Direction: diagram.Right,
	Nodes: []flowchart.Node{
		{ID: "read", Label: "Read"},
		{ID: "ok", Label: "Valid?", Shape: flowchart.Diamond},
	},
	Edges: []flowchart.Edge{{From: "read", To: "ok", Label: "text"}},
}
image, err := png.Render(ctx, d, png.Options{Scale: 3})
```

## Use the command

After you [install](#install) it, the `lines` command draws Mermaid text from a file or from standard input:

```sh
lines -o diagram.png diagram.mmd
lines < diagram.mmd > diagram.svg
```

The extension of the `-o` file selects the format, `svg` or `png`. `-format` sets it explicitly. Without either, the command writes SVG to standard output. Flags come before the input file. Only you can read a file that `-o` creates. A file that already exists is replaced only when the new image is complete. It keeps its permissions, on Unix also its owner and group, and on Linux also its access control list. Other attributes are lost, such as Finder tags and the access control lists of macOS and Windows.

The command fails and keeps the old image when it cannot replace the file like this: when the directory does not allow new files, when you may not give a file to the old owner or group, or when the file is a mount point of its own, as in some containers. Another hard link to the file keeps the old image.

Without an input file, or with `-`, the command reads standard input. `-o -` writes to standard output. An empty file name is an error.

When the drawing has a defect, such as an edge that runs through a box, the command still writes the image and exits with status 0. It prints one warning for each defect to standard error.

## Choose a diagram

| Diagram | Package | Mermaid keyword |
| --- | --- | --- |
| Flowchart | `diagram/flowchart` | `flowchart`, `graph` |
| Sequence | `diagram/sequence` | `sequenceDiagram` |
| Class | `diagram/class` | `classDiagram` |
| State | `diagram/state` | `stateDiagram-v2`, `stateDiagram` |
| Entity relationship | `diagram/entity` | `erDiagram` |

### Sequence

![A login, with messages between a browser, a server and a database](docs/images/sequence.png)

### Class

![An interface with two classes that implement it, and a canvas that shows shapes](docs/images/class.png)

### State

![The states of a document, from draft to published](docs/images/state.png)

### Entity relationship

![Customers, orders, order lines and products as tables](docs/images/entity.png)

The Mermaid text of each image is beside it in [docs/images](docs/images).

## Choose an output

| Package | Result | Notes |
| --- | --- | --- |
| `render/svg` | SVG document | Theme colours are CSS variables that start with `--lines-`. Each node and edge has its ID in `data-id`. |
| `render/png` | PNG file, or pixels in memory | One drawing unit becomes two pixels unless `Scale` says otherwise. `Theme` sets the colours, for example for a dark background. `Draw` returns an `*image.RGBA` and the rectangle of each node in it. |
| `render/terminal` | One string for each row | `Width` sets the columns to fit. ASCII characters and colour codes are optional. |

Each output arranges the diagram again for its own text sizes. A terminal drawing that cannot fit `Width` keeps its natural size.

## Know the limits

- **Mermaid syntax:** `mermaid.Parse` refuses text that it does not support. The error is a `*mermaid.Error` with the line, the column and the statement. Settings that change only how Mermaid draws, such as `theme`, `look`, `layout` and the spacing of a kind, are read and have no effect. So are the settings of another kind of diagram.
- **Large graphs:** time depends on the graph's structure and layout direction. Many edges that end at one node can take much longer than a sparse graph with the same number of nodes. See the [performance investigation](docs/performance/README.md) for measured workloads and reference comparisons. The context passed to `Render` can stop the work. A drawing that would need too much memory, such as a chain of thousands of nodes, is refused with a `*diagram.LimitError`, which names the quantity, the amount and the limit.
- **Fonts:** Chinese, Japanese and Korean text in a PNG needs a font in `Options.Fonts`. Without one, `png.Render` and `png.Draw` return a `*png.GlyphError`.
- **Layout:** some drawings keep a defect, such as an edge that runs through a box. The output then returns a `*diagram.DefectsError`, which lists each one, together with the complete drawing. Your program decides whether to use that drawing.

## Read more

- [Architecture](ARCHITECTURE.md): phases, packages and design decisions
- [Gallery](docs/gallery): 22 diagrams that show each feature. `go run docs/gallery/gallery.go` draws them on one page, `docs/gallery/gallery.html`

Run `make check` to check formatting, lint and tests. Run `go run docs/images/samples.go` to draw the images on this page again.

## Licence

The code is under the [MIT licence](LICENSE). The emoji font has its own licence, the [SIL Open Font License](internal/typeface/emoji/OFL.txt).

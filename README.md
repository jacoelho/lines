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
	if ignored, ok := errors.AsType[*mermaid.IgnoredError](err); ok {
		log.Print(ignored) // the diagram is complete, but some of its styles are not used
	} else if err != nil {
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
| Class | `diagram/class` | `classDiagram`, `classDiagram-v2` |
| State | `diagram/state` | `stateDiagram-v2`, `stateDiagram` |
| Entity relationship | `diagram/entity` | `erDiagram` |
| Pie chart | `diagram/pie` | `pie` |
| XY chart | `diagram/xychart` | `xychart`, `xychart-beta` |
| Sankey | `diagram/sankey` | `sankey`, `sankey-beta` |
| Timeline | `diagram/timeline` | `timeline` |
| User journey | `diagram/journey` | `journey` |
| Kanban | `diagram/kanban` | `kanban` |
| Packet | `diagram/packet` | `packet`, `packet-beta` |
| Tree view | `diagram/treeview` | `treeView`, `treeView-beta` |
| Event model | `diagram/eventmodel` | `eventmodeling` |
| Gantt chart | `diagram/gantt` | `gantt` |
| Quadrant chart | `diagram/quadrant` | `quadrantChart` |
| Radar chart | `diagram/radar` | `radar`, `radar-beta` |
| Treemap | `diagram/treemap` | `treemap`, `treemap-beta` |
| Venn diagram | `diagram/venn` | `venn`, `venn-beta` |
| Mind map | `diagram/mindmap` | `mindmap` |
| Fishbone (Ishikawa) | `diagram/ishikawa` | `ishikawa`, `ishikawa-beta` |
| Cynefin framework | `diagram/cynefin` | `cynefin`, `cynefin-beta` |
| Git graph | `diagram/gitgraph` | `gitGraph` |
| Wardley map | `diagram/wardley` | `wardley`, `wardley-beta` |
| Railroad | `diagram/railroad` | `railroad`, `railroad-ebnf`, `railroad-abnf`, `railroad-peg` |
| Requirement | `diagram/requirement` | `requirementDiagram` |
| Agent flow | `diagram/flowchart` | `agentflow`, `agentflow-beta` |
| Use case | `diagram/usecase` | `usecase`, `usecase-beta` |
| Architecture | `diagram/architecture` | `architecture`, `architecture-beta` |
| Swimlane | `diagram/swimlane` | `swimlane`, `swimlane-beta` |
| Block | `diagram/block` | `block`, `block-beta` |
| C4 | `diagram/c4` | `C4Context`, `C4Container`, `C4Component`, `C4Dynamic`, `C4Deployment` |
| Info | `diagram/flowchart` | `info` |

[Kinds of diagrams](docs/diagrams.md) shows a picture of each kind, what it looks like in a terminal, and the settings that change it.

## Choose an output

| Package | Result | Notes |
| --- | --- | --- |
| `render/svg` | SVG document | Theme colours are CSS variables that start with `--lines-`, so a page can replace them. Each node and edge has its ID in `data-id`. |
| `render/png` | PNG file, or pixels in memory | One drawing unit becomes two pixels unless `Scale` says otherwise. `Draw` returns an `*image.RGBA` and the rectangle of each node in it. |
| `render/terminal` | One string for each row | `Width` sets the columns to fit. ASCII characters and colour codes are optional. |

Each output arranges the diagram again for its own text sizes. A terminal drawing that cannot fit `Width` keeps its natural size.

## Choose the colours

A Mermaid document can name a theme and change single colours, in its front matter or in an `%%{init: …}%%` directive:

```mermaid
---
config:
  theme: dark
  themeVariables:
    lineColor: "#f8b229"
---
flowchart LR
  A --> B
```

The colours are those of this library, so a drawing does not look the same as in Mermaid.

| Colours | Theme names |
| --- | --- |
| Light, the default | `default`, `null`, `auto`, `base`, `classic`, `neo`, `redux`, `redux-color` |
| Dark | `dark`, `classic-dark`, `neo-dark`, `redux-dark`, `redux-dark-color` |
| Grey | `neutral` |
| Green | `forest` |

These variables have an effect with every theme:

- **All kinds:** `background`, `textColor`, `lineColor`, `primaryColor`, `primaryBorderColor`, `primaryTextColor`, `tertiaryColor`, `tertiaryBorderColor`, `mainBkg`, `nodeBorder`, `nodeTextColor`, `clusterBkg`, `clusterBorder`, `noteBkgColor`
- **Sequence:** `actorBkg`, `actorBorder`, `actorTextColor`, `signalColor`, `signalTextColor`
- **Entity relationship:** `rowOdd`, `rowEven`
- **Pie chart:** `pie1` to `pie9`, where the slices after the eighth share the last one
- **Timeline:** `cScale0` to `cScale8`
- **User journey:** `fillType0` to `fillType7`
- **Gantt chart:** `taskBkgColor`, `activeTaskBkgColor`, `critBkgColor`, `doneTaskBkgColor`
- **Radar chart:** `cScale0` to `cScale8`
- **Venn diagram:** `venn1` to `venn8`
- **Mind map:** `git0` for the root, `cScale1` to `cScale9` for the branches
- **Git graph:** `git0` to `git7`
- **Requirement:** `requirementBackground`, `requirementBorderColor`, `requirementTextColor`, `relationColor`
- **Agent flow:** `flowContainerStroke`
- **Use case:** `usecaseBkg`, `usecaseBorder`, `usecaseBoundaryBkg`, `usecaseBoundaryBorder`
- **Architecture:** `archEdgeColor`, `archGroupBorderColor`

All kinds that colour their parts one after the other use the colours of the slices of a pie chart, in the same order. After the eighth node, a Sankey diagram starts again with the first colour. Its setting `nodeColors` gives a node a colour of its own, by name. The themes `neutral` and `forest` keep the light colours for these parts.

Other variables are read and have no effect.

A colour is a name, a hexadecimal number with three or six digits, `rgb(…)` or `hsl(…)`. Themes and styles do not support transparent colours. `box` and `rect` in a sequence diagram also take `rgba(…)`, `hsla(…)` and `transparent`. A theme name or a colour that cannot be used is ignored, and so is a property of a `style`, `classDef` or `linkStyle` statement other than `fill`, `stroke`, `color`, `stroke-width` and `stroke-dasharray`. A `stroke-width` of 0, a label on a shape without room for text and a shape for a subgraph are ignored too. `mermaid.Parse` then returns the complete diagram together with a `*mermaid.IgnoredError`, which lists each ignored part with its line and column. The `lines` command prints them as warnings. Put quotes around a colour that starts with `#` in front matter, because YAML reads `#` after a space as the start of a comment.

SVG and PNG target a contrast ratio of 4.5 to 1 for automatic text colours against the fill behind the label, and replace a text colour of the theme that misses it. Page CSS can change that contrast. Edge labels use the main text colour unless the theme sets `MutedText`. A `color` in a `style`, `classDef` or `linkStyle` statement is always kept.

A page that embeds an SVG can replace the theme colours in its CSS. Each variable is independent, so a fill or text that the page does not set keeps the colour of the theme. For a dark background, set at least:

- **Text:** `--lines-text` and `--lines-text-muted`, which edge labels also use
- **Lines:** `--lines-line`, `--lines-node-stroke` and `--lines-container-stroke`
- **Fills:** `--lines-background`, `--lines-node-fill`, `--lines-container-fill`, `--lines-header-fill`, `--lines-row-fill` and `--lines-note-fill`
- **Tinted fills:** `--lines-tint-1` through `--lines-tint-9`, for boxes in a light shade of a series colour, such as the events of a timeline

A Go program sets the colours of any diagram with `diagram.Themed`:

```go
d := diagram.Themed{Diagram: chart, Theme: diagram.Theme{Background: diagram.RGB(20, 24, 33)}}
```

`mermaid.Parse` returns this type, so assigning its `Theme` replaces the theme of the document. A terminal keeps its own colours.

## Know the limits

- **Mermaid syntax:** `mermaid.Parse` refuses text that it does not support, which includes the kinds `zenuml`, `json` and `yaml`. The error is a `*mermaid.Error` with the line, the column and the statement. Settings that change only how Mermaid draws, such as `look`, `layout`, `fontFamily` and the spacing of a kind, are read and have no effect. So are the settings of another kind of diagram. [Kinds of diagrams](docs/diagrams.md) names the settings that change the drawing.
- **Large graphs:** time depends on the graph's structure and layout direction. Many edges that end at one node can take much longer than a sparse graph with the same number of nodes. See the [performance investigation](docs/performance/README.md) for measured workloads and reference comparisons. The context passed to `Render` can stop the work. A drawing that would need too much memory, such as a chain of thousands of nodes, is refused with a `*diagram.LimitError`, which names the quantity, the amount and the limit.
- **Fonts:** Chinese, Japanese and Korean text in a PNG needs a font in `Options.Fonts`. Without one, `png.Render` and `png.Draw` return a `*png.GlyphError`.
- **Layout:** some drawings keep a defect, such as an edge that runs through a box. The output then returns a `*diagram.DefectsError`, which lists each one, together with the complete drawing. Your program decides whether to use that drawing.

## Read more

- [Architecture](ARCHITECTURE.md): phases, packages and design decisions
- [Gallery](docs/gallery): diagrams that show each feature. `go run docs/gallery/gallery.go` draws them on one page, `docs/gallery/gallery.html`

Run `make check` to check formatting, lint and tests. Run `go run docs/images/samples.go` to draw the images of the documentation again.

## Licence

The code is under the [MIT licence](LICENSE). The emoji font has its own licence, the [SIL Open Font License](internal/typeface/emoji/OFL.txt).

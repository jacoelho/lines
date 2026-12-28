# Architecture

`lines` turns a diagram, given as a Go value or as Mermaid text, into SVG, PNG or terminal text. This document records phases, packages, ownership and structural decisions. Behaviour is in the package documentation, and the tests under [acceptance/](acceptance/) check it from outside.

## Phases

```text
Mermaid text ── mermaid ──┐
                          ├─► diagram value ─► arrange for a medium ─► scene ─► output
Go code ──────────────────┘   (one kind)       (graph layout, or       (placed     (svg, png,
                                                sequence order)         elements)   terminal)
```

1. **Read.** `mermaid` turns text into a diagram value. A program that builds the value itself skips this phase.
2. **Validate.** Each kind checks its own value once: unique IDs, known edge ends, and known shapes, line ends and other named values. A kind that uses the layout also needs a medium with a gap of at least one unit. Later phases trust the result.
3. **Arrange.** The kind places its content for one *medium*, which says how large text is, how much space to leave, and how wide the drawing may be. The result is a scene.
4. **Render.** An output turns the scene into bytes, pixels or terminal lines. It makes no layout decision.

Notation and kind are separate. The four notations of a railroad diagram give the same Go value for the same rule, and `info` and `agentflow` are read into flowcharts.

Containers hold their nodes by value, so a cycle of containers cannot be written.

Arranging happens once per output, so the same diagram can have another arrangement in a terminal than in an image. A terminal scene is already in whole cells, so nothing is rounded.

## Packages

```text
lines/
├── cmd/lines/              command: Mermaid text from a file or standard input to an SVG or PNG file
├── diagram/                Diagram, Medium, Scene: the vocabulary shared by kinds and outputs
│   ├── flowchart/          value, validation, arrangement
│   ├── sequence/           value, validation, arrangement of its own
│   ├── class/              value, validation, arrangement
│   ├── state/              value, validation, arrangement
│   ├── entity/             value, validation, arrangement
│   ├── pie/                value, validation, arrangement of its own
│   ├── xychart/            value, validation, arrangement of its own
│   ├── sankey/             value, validation, arrangement of its own
│   ├── timeline/           value, validation, arrangement of its own
│   ├── journey/            value, validation, arrangement of its own
│   ├── kanban/             value, validation, arrangement of its own
│   ├── packet/             value, validation, arrangement of its own
│   ├── treeview/           value, validation, arrangement of its own
│   ├── eventmodel/         value, validation, arrangement of its own
│   ├── gantt/              value, validation, arrangement of its own
│   ├── quadrant/           value, validation, arrangement of its own
│   ├── radar/              value, validation, arrangement of its own
│   ├── treemap/            value, validation, arrangement of its own
│   ├── venn/               value, validation, arrangement of its own
│   ├── mindmap/            value, validation, arrangement of its own
│   ├── ishikawa/           value, validation, arrangement of its own
│   ├── cynefin/            value, validation, arrangement of its own
│   ├── gitgraph/           value, validation, arrangement of its own
│   ├── wardley/            value, validation, arrangement of its own
│   ├── railroad/           value, validation, arrangement of its own
│   ├── requirement/        value, validation, arrangement
│   ├── usecase/            value, validation, arrangement
│   ├── architecture/       value, validation, places from the sides of its edges
│   ├── swimlane/           value, validation, places in lanes
│   ├── block/              value, validation, places in a table
│   └── c4/                 value, validation, places in rows
├── mermaid/                text to diagram value, one file per kind
├── render/
│   ├── svg/                scene to SVG
│   ├── png/                scene to pixels and node rectangles, and to PNG
│   └── terminal/           scene to styled lines and node rectangles
└── internal/
    ├── limit/              the check of a size against its limit
    ├── validate/           checks that every kind makes, IDs of edges and tasks without one
    ├── lettering/          line breaks for a width limit, size of text, title
    ├── columns/            the row of boxes at the top of a timeline and of a user journey
    ├── figure/             boxes and edges of a graph kind to a scene, box contents
    ├── tracks/             columns and rows for boxes whose places the text decides
    ├── layout/             graph in, placed graph out: seeds, selection
    │   ├── graph/          sized nodes, containers, edges, and their positions
    │   ├── place/          structure discovery and node placement
    │   ├── route/          edge paths and edge label positions
    │   └── score/          defects, measures and weights
    ├── outline/            node shapes and edge ends as vector paths, for svg and png
    └── typeface/           font for each character, emoji, text measurement, for svg and png
```

| Package | Owns | May import |
| --- | --- | --- |
| `diagram` | The contract between kinds and outputs | Standard library |
| `diagram/flowchart`, `class`, `state`, `entity`, `requirement`, `usecase` | What the diagram means, and how a node of that kind looks | `diagram`, `internal/figure`, `internal/layout/graph`, `internal/validate` |
| `diagram/architecture`, `swimlane`, `block`, `c4` | The same, with the places of the boxes, which the text decides | `diagram`, `internal/figure`, `internal/layout/graph`, `internal/tracks`, `internal/lettering`, `internal/limit`, `internal/validate`; `swimlane` and `block` also `diagram/flowchart` |
| `diagram/sequence` | The same, with positions from order alone, without seeds or a score | `diagram`, `internal/lettering`, `internal/limit`, `internal/validate` |
| Every other kind below `diagram` | The same, with positions from the values alone | `diagram`, `internal/lettering`, `internal/limit`, `internal/validate`; `timeline` and `journey` also `internal/columns` |
| `mermaid` | Grammar and notation of text, positions in errors, the supported subset | The kinds, `diagram`, `internal/limit`, `golang.org/x/image/colornames` |
| `render/svg`, `png` | Encoding, and in `png` the colours that a caller sets | `diagram`, `internal/outline`, `internal/typeface`, `golang.org/x/image`; `png` also `internal/limit` |
| `render/terminal` | Cell width of text, box-drawing characters, colour codes | `diagram`, `internal/limit`, `golang.org/x/text/width` |
| `cmd/lines` | Flags, files, exit status and messages of the command | `diagram`, `mermaid`, `render/svg`, `render/png` |
| `internal/figure` | What the kinds with lines between boxes share: known edge ends, box contents, notes beside a box, fitting a width, scene building | `diagram`, `internal/layout` and its `graph`, `internal/lettering`, `internal/limit`, `internal/validate` |
| `internal/columns` | The boxes of sections and of their items, side by side in columns of one width | `diagram`, `internal/lettering` |
| `internal/limit` | The check of an amount or an area against its limit, and the default limits of edges and elements | `diagram` |
| `internal/validate` | What all kinds check, and the IDs of edges and tasks without one | `diagram` |
| `internal/lettering` | Line breaks, size of text in a medium, whether a medium is a terminal, the title of a scene, moving a scene, a text in the middle of a box, the width of texts in columns and of the bars in a terminal | `diagram` |
| `internal/tracks` | Columns and rows of boxes, and tables inside tables, with room for the lines between them | `internal/layout/graph` |
| `internal/layout` | Seeds, parallel attempts, choice of the winner, its improvement | `diagram`, its subpackages |
| `internal/layout/graph` | The graph to lay out, and its geometry | `diagram` |
| `internal/layout/place`, `route`, `score` | One step of the layout each | `diagram`, `internal/layout/graph`; `place` and `route` also `internal/limit` |
| `internal/outline` | Image arrangement, curves of shapes and line ends, and the medium of images | `diagram`, `internal/typeface`, `golang.org/x/image` |
| `internal/typeface` | Fonts, emoji, width of text in images | `diagram`, `golang.org/x/image` |

`imports_test.go` enforces the table. Three consequences matter most:

- A kind never imports an output.
- `terminal` never imports fonts or PNG code, which keeps a program that draws only to the terminal small. There is no convenience package that imports every output, because it would undo this.
- Only the kinds with lines between boxes link the graph layout. In every other kind, the order or the values alone give the positions.

A PNG canvas reuses stroke vertices only until that render finishes. Each stroke is rasterised before the next overwrites them. Only `png.Draw` constructs the node map. The encoded image and caller-owned pixels never share scratch storage.

## Main types

`diagram.Diagram` is the interface between kinds and outputs: `Arrange(ctx, Medium, Options) (Scene, error)`. A `Medium` holds a text measuring function, gaps, padding, the room that line ends need, where the outline of a shape leaves its rectangle, and a maximum width, all in whole units. A `Scene` holds placed areas, boxes, lines and texts, each with the ID it had in the input (a namespace with the ID of a class gets another), and the defects that remain.

SVG and PNG call `outline.Arrange` so measurement and drawing use the same fonts. It returns the scene, typeface and picture together. Each renderer finishes drawing before reporting scene defects. Keeping preparation in each renderer would let their geometry and error handling diverge.

A kind gives each area, box and line a layer, and an output draws the layers from the lowest to the highest. The kind knows whether a line runs behind a box, as an edge does, or in front of it, as the divider of a table does. An output knows only the shapes. Within one layer its order is fixed: areas, boxes, lines, and then lines with a text.

An *area* is a filled outline of straight lines and arcs, such as a slice of a pie. Cells cannot show one, so a terminal refuses a scene that has areas, and a kind that draws them has another form for a medium of cells. An element of a chart has its place in a series of data as its style, and the theme of the output has a colour for each place.

A diagram can ask for a tinted series fill with `Style.Tint`. The outline code mixes 17% of the series colour into the background once per used tint. An opaque fill keeps the lines behind a box out of its text. Explicit fill and text colours take precedence. A terminal leaves the tint out because it does not know the background.

A fill can be translucent. The scene states the transparency in percent, and `outline` chooses the colour of a text for the mix that the reader sees.

```go
d, err := mermaid.Parse(text, mermaid.Options{})
img, err := svg.Render(ctx, d, svg.Options{})
out, err := terminal.Render(ctx, d, terminal.Options{Width: 120})
```

Colours travel beside the diagram: `mermaid.Parse` returns a `diagram.Themed`, which holds a diagram and a `Theme` and is a diagram itself. It copies the theme into the scene. `outline` completes it with the built-in colours and picks readable text for each fill. SVG writes the result as the fallback values of its CSS variables, so the colours of a page still win. A terminal ignores the theme, because its background is not known.

Each kind implements the interface, and the three outputs use it. A scene names shapes ("diamond") instead of curves, so the terminal can choose its own sign for them. `outline` turns the names into curves once, which keeps SVG and PNG equal.

An image medium reserves space for built-in architecture icons. The figure places the icon with its label, and the outline code draws the icon from local paths. Mind maps supply cubic control points for image branches because overlapping orthogonal branches can hide one another’s colours. Terminals keep the orthogonal branches and icon words.

## Graph layout

Flowcharts, class, state, entity, requirement and use case diagrams reduce to one input, a `figure.Figure`: sized boxes, containers, edges, an optional direction per container and an optional width limit.

Class diagrams without a width limit or an explicit direction use vertical layers for two to five inheritance or realisation relations when every parent is written on the same end. Parent-first relations run down and parent-last relations run up. This preserves the written endpoints and puts parents above their children. Mixed relations and larger graphs keep free placement. Five children still fit a compact row in the comparison. Forcing all 64 children into one row added overlapping links. For an unlabelled connection between rigid boxes in an image, routing breaks ties toward the narrower side’s centre if it projects at least two grid steps inside the other side. Applying that preference to labelled relations crowded multiplicity labels against corners.

Multi-series radar charts and Gantt calendars use the light `Wash` finish behind outlines and task bars. The shared SVG and PNG outline uses 20% opacity for these fills. A single radar series and Sankey bands keep the 40% `Sheer` finish.

### One attempt per seed

Each seed works on its own copy of the graph:

1. **Discover** chains, trees, hubs, cycles and separate parts.
2. **Place** boxes, from the innermost container outwards. A container with a direction is placed in layers. One without is placed freely, starting from the seed. In layers, a box with exactly two edges after it, or two before it, can have two branches there: boxes in the next layer that each have only this one edge on that side. The box then stands as close to their middle as the boxes beside it allow, because its place shows that the branches are equals. A third edge on that side, also one that passes the layer, turns this rule off. When the two closest grid positions tie in an image, the facing edges of the children decide which leaves more even gaps. A box with two branches on both sides takes the middle of all four. This rule comes before a straight edge.
3. **Route** edges along horizontal and vertical segments around the boxes.
4. **Label** edges in the space that is left.
5. **Score** the drawing: compare defect counts, then overlapping edge pairs, then a weighted sum of routing cost, area and visual measures.

The defects that count are boxes that overlap, hidden text, and edges through a foreign box. When these counts tie, fewer overlapping edge pairs win. The final drawing reports any remaining overlaps as defects.

A seed is tried again with wider distances only in these cases:

- Its drawing has defects.
- Its drawing has edges that share a line, and more distance still helps.
- Its drawing is wider than the limit only because of its edges and their labels.

A seed whose boxes alone exceed the width limit is given up before its edges are routed.

### Choice between drawings

The drawings of one arrangement compare by defects, then overlapping edge pairs, then weighted sum, then lower seed. The choice comes before the improvement, so improving never replaces a drawing by one with more bends.

For directed images with a single split or merge of 3–16 links, `layout.fanDrawing` can offer one extra candidate from the first successful placement. It keeps the peer positions, centres the hub and allocates separate ports two grid steps apart. It needs an extensible hub, clear attachment points, enough space for the signs and lanes, and unlabelled links without prescribed docks. The ordinary width and drawing comparisons still apply. This adds no placement or route search. Sharing a trunk would obscure which lines enter a merge. The hub span across the flow is the larger of its placed span and twice the branch count plus two, measured in grid steps. This happens before refinement and can exceed its 2.5× stretch limit. For example, eight horizontal connections can grow a 60-pixel hub to 180 pixels tall. The extra bends and larger hub buy distinct attachment points.

### Improvement of the chosen drawing

When a bent edge has two parallel ends, one of its boxes moves until the ends face each other, or stretches until it ends level with the other box. A box with two branches on a side keeps its place and its size, and so do the branches. Shapes that never stretch may still move, because most of them take one line on each side. Only the edges of that box, those it now blocks and those that the new ways disturb are routed again.

A change is kept when it takes out bends, lowers the weighted sum, adds no defect and does not raise the number of pairs of edges that run over each other. These bounds hold:

- A box stays in its layer, in its container and beside the same neighbours.
- A box never stretches beyond two and a half times the size that its text needs. Tables, diamonds, circles and dots do not stretch, and bars only get longer.
- The drawing does not grow past the width limit.
- The step has a limit on trials and on search work, and leaves a graph with more than 100 edges as it is.

### Diagrams without a direction

A diagram that names no direction is also drawn in layers, once to the right and once downwards, with the lowest seed and the same improvement. The better layered drawing replaces the free one under the rule that an improvement has to meet: fewer bends, a lower sum, no added defect, no more overlapping pairs, and no growth past the width limit.

A layered drawing whose sum starts more than a fifth above that of the free drawing is dropped before its improvement, which would take the most time. Directions that would run along a bar are left out, and so are graphs with more than 100 edges.

### Width limit

The diagram is first drawn at its natural size, and that drawing is kept when it fits. Otherwise placement weighs the limit, first with whole labels and then with ever narrower ones. When no width of the labels gives a drawing within the limit, the whole diagram is tried downwards in the same way. When that does not fit either, the natural drawing is kept.

A drawing within the limit is taken even when it has a defect.

Free placement adds a cost for the estimated width beyond the limit, except in a connected part of more than 150 boxes. Separate parts fill rows within the limit. Inside a container, the limit is what the padding of the containers around it leaves.

### Boxes with given places

In architecture, swimlane, block and C4 diagrams the text decides where the boxes stand. The kind computes their rectangles with `internal/tracks`, and `layout.Route` adds the lines and their labels. A C4 person reserves space for a circular head above the text. The outline and connection endpoints use the same two shapes. This path has no seeds and moves no box, so a line has more bends when the text puts its two boxes far apart.

Swimlanes place independent inputs immediately before their earliest consumer. When an edge crosses a container whose flow runs across the outer flow, the router favours the outer direction more strongly, leaving the other sides free for local links. This changes the cost of existing attachment choices without adding a routing pass.

An edge can name the side of a box where it ends. A line that other boxes shut in is drawn over them and reported as a defect.

For two opposite links between aligned boxes in graphical output, the router prefers equal offsets on either side of the centreline when both ends have room and neither link specifies a dock. Only the preferred ports are exempt from the slant penalty. Straight links get centred labels when the midpoint is clear. When the labels would push the ports beyond the available side, the router keeps the spacing required by the arrowheads and tries the labels outside the pair at the same midpoint. This adds one candidate per middle label without another routing pass.

For a two-way decision, the figure records the visible destinations. When they share a rank and their centres lie beyond opposite tips of the diamond, the router favours those tips. It keeps the forward direction when it can lead straight to a destination. The preference is a cost because an obstacle can block either tip. An explicit side still takes precedence.

In a layered image with one leaf per rank and no container vertices, intermediate points on a long return link reserve space without pulling boxes out of alignment. If a decision and its next step both return to the preceding box, the router tries two clear paths at equal distances outside the three aligned boxes. Fixed return docks, blocked paths and container boundaries leave the ordinary search in control. The reserved paths still participate in normal conflict resolution.

When two outgoing decision links each have one middle label, the image router looks for parallel runs. It tests the midpoint of the overlap of their longest straight segments and up to two grid steps either way. Both labels must clear the other label and all existing obstacles. Otherwise each label uses the ordinary search. This reserves the pair together during the existing label pass.

### Visual preferences in images

The score counts aligned pairs once per pair of connected boxes and straight routes once per link. Symmetry covers mirrored reverse links and independent forks whose two targets share a rank and have no other incoming links. Spacing measures the gaps from the parent axis to the facing edges. Both fork measures allow half a grid step. A missing comparison adds no penalty. The measurements use linear work and storage in boxes and links, with no extra layouts. Refinement uses the same preferences and shares one intersection scan between its score and overlap check.

For a pair of independent same-rank branches, the score charges up to one bend for missing mirrored attachments, using the fraction of splits and merges with unequal port offsets. Centred boxes alone missed cases where one inheritance arrow used a side and the other used the bottom. This check reuses the incident links recorded during the alignment scan.

For a downward fork into a container holding two independent flexible leaves, image placement can equalise their widths and widen the source so both arrows enter at the centres clear of the heading. Growth is capped at twice the original width, and placement within a width limit leaves the sizes alone. The image router looks for mirrored offsets that clear both peers. At a sloped hub it can use opposite sides and matching elbows. A terminal sibling pair occupying the final layer can move together when the parent has no room to shift. The router reserves space for middle labels crossing container boundaries, and refinement can align an outside box on an unlabelled link with a clear entrance when that removes bends without adding defects.

For a single split or merge with at least three distinct peers on one rank, the rater charges three bends for a hub more than half a grid step from the midpoint of the outer peer centres and 1¼ bends per connection on the wrong side. A single bend per connection left the five-way split cheaper to route around both sides. The [fan comparison](docs/quality/FANS.md) records the trade-off.

The weights in `internal/layout/score` scale the alignment, symmetry, spacing and straightness penalties to less than one bend in total. For routes with bends, area outside a 2 to 1 envelope costs an additional five percent of its area charge, capped at two bends. Straight chains can remain long. A strict alignment rule added detours during refinement, and doubling the bend weight globally made more free layouts lose to their layered alternatives. Neither rule is used.

When a decision and its continuation both return to the same box, the rater checks the two forward links through the decision centre and compares the offsets of the two outside returns. The two arrows between the decision and its predecessor have different roles here, so the ordinary mirrored-pair test does not apply. The cost of missing the centre on each forward link is two bends, as is the cost of unbalanced returns, averaged over these decisions. These weights reflect the preference for an uninterrupted main path and have no user-study calibration.

Colour is common to layout candidates. When a solid first-series box carries automatic text, the default blue deepens across that series so white text clears 4.5:1 and legend swatches still match. Solid series areas with automatic labels use a deeper palette throughout the chart so default in-slice labels share white ink. Custom series colours keep their specified values. The gallery measures final ink against the resolved fill through the same code that paints the image. A numeric colour preference could allow better geometry to compensate for unreadable text, so contrast stays a separate rendering rule. Text colours in a style remain authoritative and the gallery flags any below the threshold. Those of a theme give way when they miss it. A terminal scores only crossings, shared lines, bends, length and area, but its router also applies the side preferences for decision branches and for links that cross a container border.

### Algorithms

- **Layers:** longest-path ranks followed by bounded local shortening, and barycentre sweeps for the order. Layered placement reserves one vertex per item and per intermediate layer crossed, after checking the layer limit.
- **Free placement:** it counts only strict crossings. Its bounding boxes distinguish grid coordinates from the gaps between them, so touching endpoints can be excluded without losing crossings between adjacent coordinates. Exact orientation tests decide the remaining candidates.
- **Routes:** A* over a rectangular occupancy grid with guide lines that restrict bends. Storage follows the area of the grid. The [performance investigation](docs/performance/README.md) compares this representation with sparse visibility graphs and layered routers.
- **Edge labels:** the router records proximity to end signs with each visit to a grid cell. Each candidate place checks nearby cells and their visits for bends and signs. The search starts at the preferred step and stops when distance alone costs more than the best place. Ties favour the earliest step along the path, then the first candidate at that step.

### Work that the router saves

Seeds that produce exactly the same rectangles share one routing result within the arrangement. Distinct placements still route independently. The reuse is bounded to 32 unique placements and publishes immutable drawings to waiting attempts. It does not reduce the number of seeds or change the selection policy.

During the search for one edge the guides, occupancy and target stay fixed. When a straight scan passes through an unowned cell where that heading cannot stop, the router records its cost in the distance table. A later scan that reaches the same cell in the same direction at equal or higher cost stops there. Both scans have the same continuation, and neither can incur a first-step penalty beyond that cell. These intermediate records never enter the queue or the selected path. Owned cells are excluded, because a search can start at a box door.

The queue sorts a batch of equal estimates once and keeps the search order. One buffer for waiting states serves all priorities. When the router removes a path, it releases its visits and keeps the empty step slice for the replacement. Each seed routes with private storage. Sequential refinement trials share a workspace for the grid, distances and predecessors. Each trial starts with clean cells and generations. Results own their points and labels, and the workspace expires with refinement.

Full-width distances are separate from packed predecessor and generation metadata, which holds occupancy and search storage at 72 bytes per grid cell. Metadata is cleared before a generation is reused. The [second performance investigation](docs/performance/ROUND2.md) documents the bounds, measurements and output-equivalence checks.

## Rules that hold everywhere

- **Whole numbers in layout.** Positions, sizes and scores are integers. Go may fuse floating-point operations on some processors, which would let one seed win on arm64 and another on amd64. Kinds that draw amounts, such as a pie chart or a radar chart, compute angles, lengths and areas in floating point. They round each position, so these positions are not promised to be equal either. PNG bytes are not promised to be equal, because the rasteriser in `golang.org/x/image` uses floating point.
- **Values, not shared state.** Diagrams and scenes are plain data and are not changed after they are built. Only one seed attempt ever changes a layout graph.
- **The present comes from the caller.** No package reads the clock. A Gantt chart marks today only when the Go value names the time.
- **Order is explicit.** No decision depends on map iteration or on which goroutine ends first.
- **Work is bounded.** Input size, elements of a chart, levels of nesting, number of seeds, layers that edges pass, grid squares, terminal cells, placement steps and routing steps have limits. Above a limit on size, the result is a `*diagram.LimitError`. At most one goroutine runs per seed, also while layers are tried, and none outlives the call. Cancellation is checked inside placement and routing loops.
- **Errors name their place.** Reading errors carry line and column; validation errors carry the ID. A limit has no place, so its error carries the quantity, the amount and the limit. Text that `mermaid.Parse` accepts is never an invalid diagram.
- **Defects are an error beside a complete drawing.** `Arrange` lists them in the scene as data. An output returns them as a `*diagram.DefectsError` together with the drawing, and never together with a failure. The caller must then decide whether to use the drawing. A list in the result was rejected, because a program that does not read it gets no sign of a defect.
- **A theme or a style that cannot be used is an error beside a complete diagram.** Neither changes what a diagram says, so a mistake in one does not stop the drawing. `mermaid.Parse` returns the diagram with a `*mermaid.IgnoredError`, for the same reason as with defects. Refusing the text was rejected, because Mermaid accepts more colours than this library, such as transparent ones.
- **An existing output file is replaced whole or left untouched.** `cmd/lines` writes a temporary file beside the old one and renames it. Where the new file cannot take the place of the old one, the command fails. Writing in place was rejected, because a full disk or a forced stop then leaves a damaged image. Falling back to it was rejected too, because nobody would notice that the promise is gone.

## Acceptance tests

Each directory under `acceptance` covers one capability through the exported API. `acceptance/drawing` brings a scene into a plain form, measures it, and holds the sample diagrams. The tests compare the content of a drawing with values written in the test, and hold its edge crossings and its area under fixed limits, but they never fix positions.

## Main risk: the score

A seeded search is only as good as its score. Its weights have not been checked against the choices of people, so they still need evidence:

- Keep a set of diagrams with pairs of drawings and a person's choice for each pair. The weights are fitted on one part and checked on the other.
- Until the score agrees with those choices clearly more often than chance on the part it has not seen, treat it as a tie-break between drawings without defects, and put effort into discovery and placement instead.
- Weights live in one table in `score`. Changing one is a reviewed change that reruns the check.

## Rejected alternatives

| Alternative | Why not |
| --- | --- |
| One `render` package for all outputs | Programs that draw only to the terminal would link fonts and PNG code |
| A `parse` directory around `mermaid` | There is one input format, so the directory would hold one package |
| One layout in pixels, converted to cells | Rounding breaks box sizes and ports, and a terminal width could not be met |
| One generic graph type for all kinds | Sequence diagrams are not graphs, and class or entity rules would leak into every other kind |
| A syntax tree and an intermediate form between text and diagram value | They would serve imports, variables and globs, which Mermaid does not have |
| Each Mermaid grammar inside the package of its kind | Comments, entity codes and front matter are shared, and callers who use Go values would carry the parsers |
| One ordered list of elements in a scene | Layers state the same order, and a reader that needs only the boxes would have to pick them out |
| An error for a setting that has no effect here, such as `look` | It changes nothing that a diagram says, and the program that made the text cannot do anything about it |
| A theme among the options of an output | SVG and PNG would each need it, and the theme of a document would have to pass through the caller |
| A theme in the diagram value of each kind | Every kind would repeat a field that none of them reads |
| An error for a theme variable that has no effect | The list of names would have to follow each version of Mermaid, and ordinary documents would be refused |
| Registering kinds or outputs at start-up | Hidden global state; a Go import already selects what is linked |
| Public layout interface for other engines | There is one engine, and opening it would freeze its types |
| Measures compared one at a time in a fixed order | One crossing less would justify any amount of area |
| A drawing without defects before one that fits the width | A caller that sets a width cannot use a wider drawing |
| Stretching a box just past the edge when it cannot end level with the other box | It takes out few bends, and the box looks too large beside its neighbours |
| Tables of the distance from each row and column to the target box | The search is only [slightly faster with them](docs/performance/ROUND2.md#precompute-the-same-rectangle-estimate-by-axis), which does not justify the extra router state |
| Boxes sized for their edges before placement | Boxes grow where no bend goes away |
| Routing every edge again for each improvement tried | The same drawings take several times as long |
| The parent or the whole always first in a class diagram | A diagram that names its classes in another order is turned around |
| An error for a class and a namespace with one ID | Relations join classes only, so the ID is clear, and Mermaid draws both |
| Layers whenever a diagram names no direction | A hub with many neighbours, or a mesh, is smaller and easier to follow when placed freely |
| A layered drawing chosen by the weighted sum alone | It replaces a free drawing without taking out a bend |
| Improving the drawing of every seed before the choice | It costs more, and another seed can win with more bends |
| The same arrangement in every output | A terminal has other text sizes and less room than an image |

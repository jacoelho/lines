# Kinds of diagrams

Each section shows one kind, how a terminal draws it when that differs, and the settings in the `config` of a document that change the drawing. The Mermaid text of each picture is beside it in [images](images). Other settings, such as sizes and distances, are read and have no effect.

## Flowchart

![A flowchart of a web shop, with a decision, a database and a container](images/flowchart.png)

## Sequence

![A login, with messages between a browser, a server and a database](images/sequence.png)

Participants can be actors, databases, queues and other symbols. Boxes group them, regions colour a part of the messages, and a participant can appear and end during the diagram. A terminal shows the kind of a participant as a small sign beside its name.

Settings: `sequence.mirrorActors` and `sequence.showSequenceNumbers`.

## Class

![An interface with two classes that implement it, and a canvas that shows shapes](images/class.png)

Notes stand beside their class, or alone.

Settings: `class.hierarchicalNamespaces`.

## State

![The states of a document, from draft to published](images/state.png)

A composite state can have a direction of its own.

## Entity relationship

![Customers, orders, order lines and products as tables](images/entity.png)

Subgraphs group entities, and a relation can be written in words, such as `one or more to only one`.

## Pie chart

![The parts of the time that a release takes](images/pie.png)

Percentages sit inside a slice when all four corners of the label fit with clearance. The default palette keeps all in-slice percentages white. Custom colours can change the text colour for contrast. The legend retains small values. A terminal has no circle, so it shows a bar for each part.

Settings: `pie.highlightSlice`.

## XY chart

![The orders and the target of each month of half a year](images/xychart.png)

Small integral bar scales show unit ticks when they fit. A terminal shows a table, with a bar and the exact number for each value.

Settings: `xyChart.showDataLabel` and `xyChart.chartOrientation`.

## Sankey

![The revenue of a company, split into costs and profit](images/sankey.png)

Short flows trade height for extra space between columns. A terminal shows a table of the nodes, with the flows out of each one below it.

Settings: `sankey.showValues`, `sankey.prefix`, `sankey.suffix` and `sankey.nodeColors`.

## Timeline

![How writing spread, from clay to screens, in three sections](images/timeline.png)

Coloured dots connect periods to the axis. A timeline that is too wide to the right runs downwards when that fits.

## User journey

![A first visit to a library, with a score and the people of each task](images/journey.png)

Faces show scores along the line in task order. The axis gives exact scores and dots in each task card match the participant legend below the chart. With more than nine participants, numbers distinguish the ninth and later participants. A terminal shows a table, with a bar for the score of each task.

## Kanban

![The work on a kitchen as cards in four columns](images/kanban.png)

Columns that do not fit the width continue below. `ticketBaseUrl` has no effect, because the outputs have no links.

## Packet

![The fields of a TCP header in rows of 32 bits](images/packet.png)

A field with a long label can be wider than its number of bits.

Settings: `packet.bitsPerRow`, `packet.bitOrder` and `packet.showBits`.

## Tree view

![The files and directories of a shop, with one file highlighted](images/treeview.png)

Icons are read and not drawn.

## Event model

![Screens, commands, read models and events of a shop in lanes](images/eventmodel.png)

Each frame has a column of its own, so a long model is wide. A terminal shows no lane borders and no colours; the word above the name of a frame tells its kind.

## Gantt chart

![The tasks of a website launch over March, with weekends in grey](images/gantt.png)

Labels sit inside bars when they fit and beside or above shorter tasks. Colour and text indicate task state. No line shows today, because the same text must always give the same drawing. A Go program sets `Now` to draw it. `click` is refused.

Settings: `gantt.displayMode`, `gantt.topAxis`, `gantt.axisFormat`, `gantt.tickInterval` and `gantt.weekday`.

## Quadrant chart

![Ideas by effort and value, in four quadrants](images/quadrant.png)

A point takes `color`, `radius`, `stroke-color` and `stroke-width`, from its own style or from a class. A terminal gives a number to each point without room for its label, and a list below names them.

## Radar chart

![Three phones on six axes](images/radar.png)

A terminal shows a table under each axis, with a bar and the number for each curve.

## Treemap

![The budget of a town as rectangles inside each other](images/treemap.png)

The areas of two tiles are comparable within one section only, because the headings of sections take room. Tile labels use the largest available type that fits. A tile without room for its label gets a number, and a list below names it. A terminal shows the tree as a table with bars.

Settings: `treemap.showValues` and `treemap.valueFormat`.

## Venn diagram

![Design, business and code as circles that overlap](images/venn.png)

A diagram has at most eight sets. The areas follow the sizes in the text as well as circles can. A set much smaller than the largest one has a circle of a minimum size, larger than its share. When the sizes contradict each other, the areas are a compromise. A terminal shows a list of the sets and of what they share.

## Mind map

![The plan of a community garden, with four branches](images/mindmap.png)

In images, curved branches have the colour of their topic. A topic without a specified shape uses a rounded box if it has children and plain text otherwise. In Go, this default is `mindmap.Auto`. Use `mindmap.Plain` for text alone. Icons and classes are read and not drawn.

Settings: `mindmap.colorBy`.

## Fishbone (Ishikawa)

![The causes of late parcels along a spine](images/ishikawa.png)

## Cynefin framework

![The questions of a support team in five domains](images/cynefin.png)

The four outer domains meet around Confusion. Its centre expands for items and transitions.

Settings: `cynefin.showDomainDescriptions`.

## Git graph

![Four branches that lead to a release](images/gitgraph.png)

A commit without an ID or a message has no label. When the output has a width limit, a graph that is too wide to the right runs downwards.

Settings: `gitGraph.mainBranchName`, `gitGraph.mainBranchOrder`, `gitGraph.showBranches`, `gitGraph.showCommitLabel` and `gitGraph.parallelCommits`.

## Wardley map

![The parts of a tea shop by visibility and evolution](images/wardley.png)

A note or a number moves to the nearest free place when its own is taken. Positions are numbers from 0 to 1; percentages are refused. `size`, the offset after `label` and the position of `annotations` are read and have no effect.

## Railroad

![The grammar of numbers and lists as tracks](images/railroad.png)

The four keywords are four notations of the same diagram, and each can end in `-beta`. Read a track from left to right. A line above a part passes it, and a line below leads back. A terminal breaks a long rule into rows.

## Requirement

![The requirements of a payment terminal, with labelled relations between them](images/requirement.png)

A box shows the kind and the name of a requirement or an element, and only the fields that the text gives. Each relation has its kind as a label, and only `contains` has a solid line, with a diamond at the box that contains the other.

## Agent flow

![Two flows of an agent that answers mail, with a shape for each role](images/agentflow.png)

The role of a node chooses its shape and default colour. A flow is a container. A flow with `view: collapsed` is one box with the number of its steps. Metadata that describes how an agent runs, such as `model`, `instruction` or `connectorRef`, is read and not drawn. A terminal shows a sign before the text where cells cannot draw the shape.

## Use case

![The readers and the librarian of a library, with what each of them does](images/usecase.png)

The diagram runs from left to right unless `direction` says otherwise. Every actor is the same stick figure, so the actor types `hollow` and `awesome` and the icons are ignored with a warning. A terminal shows an actor as a box with the sign ☺ before its name.

## Architecture

![The services of a web shop, with a queue that feeds three workers](images/architecture.png)

The sides in the edges decide where services stand: `a:R -- L:b` puts `b` to the right of `a`. `align row` and `align column` keep services on one line. SVG and PNG draw built-in icons for `cloud`, `database`, `disk`, `internet` and `server`. Other icons and all icons in a terminal appear as words unless the label already includes the word. Services that lines join keep their places, so a drawing can stay wider than the width limit.

## Swimlane

![The steps of a process in parallel lanes, with arrows from lane to lane](images/swimlane.png)

The syntax is that of a flowchart, and each subgraph at the top level is a lane. Horizontal lanes share a left column of upright headings in images. All lanes are equally long, and a node in no lane stands behind the last one. An independent input stands one step before its first use. An edge that ends at a lane is refused.

## Block

![The services and the storage of a shop as a table of blocks](images/block.png)

The text chooses the columns, so a wide table can stay wider than the width limit. A terminal shows a block arrow as a thick line with its text.

## C4

![The containers of a shop, with a customer and a payment service outside it](images/c4.png)

In images, people have a circular head above a rounded card with a blue tint by default and external elements have dashed borders. Elements stand in rows of four, with boundaries below them, two in a row. `UpdateLayoutConfig` changes both numbers. Only `C4Dynamic` numbers its relations. A narrow output gets shorter rows. A terminal marks a database with ⌭ and a queue with ⊃.

Settings: `c4.c4ShapeInRow` and `c4.c4BoundaryInRow`.

## Info

Draws one box with the version of the Mermaid syntax that this library follows.

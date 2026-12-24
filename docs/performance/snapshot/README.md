# Exact rendering equivalence

This command fingerprints complete returned `svg.Image` and `terminal.Drawing` values, their output data, dimensions, warnings and errors. Terminal node rectangles and row boundaries are included. A successful render alone is insufficient: the comparator requires every record and field to match the baseline.

The original `-large` corpus contains 59 records. `-expanded -large` adds 130 records, for 189 in total:

- All 22 gallery diagrams in SVG and terminal formats, including class/entity tables, state bars and dots, notes, shapes and markers.
- Generated shape/cycle graphs in free, down, up, right and left directions.
- Three levels of nested containers with their own directions, cross-container edges, edges to and from ancestors, and a terminal width of 48.
- Fifteen small deterministic generated graphs with varying shapes, loops, parallel edges, labels and directions.
- A 33-node fan-in into a diamond in each explicit direction, with mixed markers and labels.
- An additional rectangular 100-node rightward fan-in in SVG, complementing the original downward case.
- Single, multiple and duplicate/reordered seed lists.
- Labelled parallel-edge bundles, reverse bundles and self-loops.
- Preferred Go Mono and Go Bold fonts from the existing pinned `golang.org/x/image` dependency.
- ASCII, colour and custom text-width terminal modes, Unicode labels and several width constraints.
- A deterministic edge-limit refusal, counted separately from successful output.

The full corpus is deliberately broader than a speed benchmark and may take several minutes. Keep `-timeout=0` (the default) for exact comparisons; wall-clock cancellation can make results machine-dependent.

Copy the same `main.go` into both checkouts before running it. From each repository root, using the same toolchain:

```sh
GOMAXPROCS=1 go run docs/performance/snapshot/main.go -expanded -large > snapshot-expanded.json
```

Compare the two files using the included standard-library-only Python script:

```sh
python3 docs/performance/snapshot/compare.py before-expanded.json after-expanded.json --expect 189
```

The comparator exits nonzero for a missing case, duplicate case, changed field, mismatched expected count, invalid JSON or empty snapshot. Its success output distinguishes successful renders from expected errors. It does not disregard warnings, dimensions or node metadata when visible output matches.

For a mismatch, use `-filter` and `-raw` to capture complete JSON for just that case in each checkout. For example:

```sh
go run docs/performance/snapshot/main.go -expanded -filter expanded/nested/up -raw > detail.json
```

`-formats svg` or `-formats terminal` narrows the output. Font cases are SVG-only; terminal mode cases are terminal-only. The `--expect 189` count applies only to the complete `-expanded -large` run with both default formats.

These files define the experiment; equivalence is established only after both snapshots have been produced and compared. Merely adding a case does not validate it.

## Direct routing and search-count equivalence

`routes.go` is a separate command. It stores the complete `route.Result`, including every `Points` and `Texts` entry and the exact `Searched` count. Placement rectangles and per-edge flow directions are also recorded, so an input-placement change cannot silently masquerade as a router change.

The default corpus contains 96 records: ten named cases and six deterministic generated problems, each at placement seeds 1, 2 and 3 with spreads 0 and 2. Named cases cover ordinary chains, rightward and downward fan-in, the original network generator in free/down modes, labelled bundles, nested image/terminal containers, narrow targets, bars, rules and slant penalties. Generated problems vary gaps, aspect ratios, loops, labels, hierarchy, directions and upstream edges.

`-large` adds the benchmark's 100-node rightward fan-in and 200-node downward network at seed 1, spread 0 only, for 98 records. These two cases exercise long searches and queue reprioritisation. They use 100 × 60 boxes and 40 × 40 gaps, matching the direct routing benchmarks.

Copy the same file into both revisions and run from each repository root:

```sh
GOMAXPROCS=1 go run docs/performance/snapshot/routes.go -large > routes.json
python3 docs/performance/snapshot/compare.py before-routes.json after-routes.json --expect 98
```

Additional routing options are `-filter`, `-list`, `-random` (0–100), `-seeds` and `-spreads`. The two large cases retain seed 1 and spread 0 regardless of the small-case settings. This command does not record elapsed time or apply a wall-clock deadline. It checks exact results and work counts, not merely that routes can be found. The count can detect changed search work even when the winning paths remain identical. Exact queue ordering is checked independently against a flat multiset oracle.

# Diagram quality scores and regression checks

Run the complete gate from the repository root:

```sh
make quality-check
```

The gate preserves reviewed quality across 17 diagrams. It measures each fresh
Lines render and compares its geometry and native PNG with a versioned baseline.
It does not change the production layout algorithm, renderer or their runtime cost.

- [Scores and defect rates](SCORES.md): the initial per-diagram Lines profiles,
  frozen TALA profiles, and measured defect rates.
- [Regression workflow](REGRESSION.md): local commands, CI behavior and how to
  review an intentional change without weakening accepted limits.
- [Research and rating rubric](METHODOLOGY.md): what the five categories mean,
  comparison controls and limits of geometric quality measurements.
- [Machine-readable baseline](baseline.json): reviewed ratings, exact evidence
  fingerprints, per-case defect ceilings, provenance and reference observations.
- [Native golden images](golden/): the Lines outputs to which those ratings apply.

## What a pass means

Every case must preserve its authored graph, labels, shapes, hierarchy and marker
intent. The check requires complete connection, marker and node/edge-text evidence.
Fourteen enforced defect counts may not increase on any individual diagram.

A changed geometry or native PNG invalidates the current visual rating, even if
its counts improve. An explicit review must preserve or improve all applicable
1–5 categories: **Connections, Text, Structure, Routing, Balance**. Reviews retain
history and lower defect limits when improvements are accepted. CI compares a
changed baseline with the target branch to prevent silently weakening it.

The initial ratings are provisional assistant judgments from the 2026-12-24
study, not a participant study. Thirteen fixtures use controlled text reservations
and have Text=N/A; four use native text measurement and all five ratings. TALA
automatic and explicitly orthogonal profiles remain separate frozen references
at revision `14c73e93c1f779d9fdecbc7b920b4415ff1256de`. CI reruns Lines only.

The baseline includes known weaknesses. For example, the shape-text stress case
has two node text-run envelopes outside its diamond, and dense sink cases have
crossings and arrow collisions. A pass preserves the reviewed baseline; it does
not certify that all diagrams are defect-free.

The generated `current/review.html` contains before/after native images, profiles,
reference observations and metric changes. `current/summary.md` and
`current/regression.json` contain the readable and structured check results.
GitHub Actions publishes the summary and uploads evidence on success or failure.

The ordinary `make check` command remains unchanged. To make the new gate prevent
merges, add its `quality` job to the repository's required status checks.

## Visual checks for individual examples

Run `go run docs/gallery/gallery.go` to rebuild the gallery. To include additional Mermaid inputs alongside the repository examples, run
`go run docs/gallery/gallery.go -examples path/to/examples -output bin/visual-review.html` with an existing output directory.

The checks use the scene arranged for SVG. Each card shows dimensions, minimum text contrast and applicable counts for alignment, symmetry, spacing and straight routes. Colour checks include explicit text colours and exclude browser CSS overrides. Layout comparisons exclude sequence messages, loops, curves and lines without two named boxes. A low alignment count can be intentional in a branching diagram. The counts help locate examples for inspection and do not change the five reviewed ratings or the regression limits.


## Comparing fan layouts

The [fan calibration report](FANS.md) includes the capture and comparison commands for 32 rectangular splits and merges with unlabelled links, along with the measured results for both TALA modes.

# Calibrating splits and merges

Both TALA modes consistently place the hub midway across the peers and attach links on the side facing them. Lines keeps separate routes and its own colours, corners, fonts and arrows. These are manually calibrated preferences. Rendering has no dependency on TALA.

The reference harness uses its pinned D2 layout package. The first 16 inputs cover incoming and outgoing fans facing down or right with 3, 5, 6 and 8 peers at fixed sizes. The other 16 reverse direction and use native text sizes with 4, 7, 9 and 10 peers. We inspected both groups during development, so the second group checks transfer across sizes and directions without providing an independent estimate of future performance.

| Group | Layout | Centred hubs | Facing links | Polyline bends |
| --- | --- | ---: | ---: | ---: |
| Fixed | Lines before | 8/16 | 16/88 | 79 |
| Fixed | Lines now | 16/16 | 88/88 | 160 |
| Fixed | TALA automatic | 16/16 | 88/88 | 128 |
| Fixed | TALA orthogonal | 16/16 | 88/88 | 160 |
| Native | Lines before | 8/16 | 18/120 | 148 |
| Native | Lines now | 14/16 | 120/120 | 224 |
| Native | TALA automatic | 14/16 | 120/120 | 168 |
| Native | TALA orthogonal | 14/16 | 120/120 | 224 |

The comparison uses one pixel of tolerance for the hub midpoint and the facing edge. In both upward ten-way Lines drawings, the wider final label puts the exact midpoint between grid lines. The error is three pixels on a six-pixel grid. Lines had zero crossings, shared segments, duplicate attachments, unrelated box hits or missed attachments before and after. The extra bends separate the routes and keep the two halves mirrored for equal peers.

Run from the repository root to compare current output with both references. The extra fixtures are separate from the 17 reviewed regression cases.

```sh
go -C docs/performance/reference run -mod=readonly ./cmd/quality -fans -output "$PWD/bin/fans.json" -artifacts "$PWD/bin/fans"
python3 docs/quality/fans.py bin/fans.json
```

# Further routing optimisation with exact output preservation

Date: 24 December 2026. This round starts at [`4f3c347`](https://github.com/jacoelho/lines/commit/4f3c3478f9c69812e07ea726ac2d778b8ed9ffd7), the first performance patch. Its measurements compare against that already-improved revision, not the original repository baseline. The [first investigation](README.md) describes the original bottlenecks and external reference comparison.

## Contract

The objective is to make the existing routing decisions cheaper. Seeds, placement, scoring, crossing and sharing penalties, spacing retries, refinement, resource limits and search-work policies remain unchanged. The changes retain all queued occurrences, including stale entries, because queue pops affect when the existing search accelerates. Removing work from that count could change a drawing even if the underlying shortest-path reasoning looked sound.

Public API and core module dependencies are unchanged. The new storage belongs to an individual router; it introduces no shared mutable cache between layout calls.

## Changes retained

### Sort equal-priority queue batches once

The queue already groups many entries by their estimated cost. Previously, activating a bucket inserted its states into a heap, then removed them from that heap one at a time.

The replacement sorts the bucket's 32-bit states once and reads them sequentially. A small existing heap retains new entries whose estimate is at or below the current bucket. Each pop compares the next sorted entry with that heap's minimum.

The minimum still has the same `(estimate, state)` key. Equal entries remain present, and the number of pops is unchanged. Reprioritisation may enumerate waiting states in a different order, but it rebuilds the same multiset from the same current costs; total ordering makes insertion order irrelevant. Independent queue tests compare the implementation against a flat multiset, including duplicates, new lower-priority entries, resets, far buckets and reprioritisation.

### Precompute the same rectangle estimate by axis

> **Removed later.** The router computes the distance directly again. Without the tables, the 100- and 200-node renders take 1.8–4.8% longer, and allocated bytes change by at most 0.3%. That gain does not justify the extra router state. The [samples](data/axis-tables/benchstat.txt) compare [`67a6885`](https://github.com/jacoelho/lines/commit/67a6885), which has the tables, with the change that removes them: 12 interleaved runs per version with Go 1.27.5 on an Apple M2 Max with three CPUs. The text below and the measurements in this report describe the version with the tables.

For a target rectangle, the old heuristic repeatedly calculated its distance along both axes:

```text
X[x] = stepX * max(0, x0 - x, x - x1)
Y[y] = stepY * max(0, y0 - y, y - y1)
```

Those values now live in reusable column and row arrays. Each query combines the same distances, adds the same possible bend, applies the current haste multiplier, and adds the same entrance cost. The arrays are rewritten for each applicable target and require O(columns + rows) storage, not O(grid area).

This is an exact evaluation of the old formula, not the stronger heuristic rejected in the first investigation. Inward targets and positions inside the rectangle still return zero. Entrance cost is still outside the haste multiplication. Positive step costs and the bounded grid make the zero-distance shortcut equivalent to the original containment test.

An exhaustive small-grid test compares the helper with the literal old formula across all headings, narrow and degenerate rectangles, unequal strides, rectangle boundaries and interiors, multiple entrance costs, and all haste values.

### Replace the per-pop remainder with the next trigger

The old loop evaluates `n % patience` at every pop to decide when to increase haste. A counter now records the next trigger. The triggers remain at `patience`, `2*patience`, `3*patience` and `4*patience`; haste still progresses through 1, 4, 16, 64 and 256.

Stale entries continue to increment both `n` and `Searched`. Cancellation is checked at the same counted-pop cadence. This avoids repeated variable integer division without changing the search budget.

### Pack predecessor metadata, preserving full-width costs

The old state record contained an eight-byte distance, a four-byte predecessor and a four-byte generation. The new representation keeps full-width distances in one slice and packs predecessor plus generation into a four-byte metadata slice.

The predecessor plus one occupies 24 bits; zero means no predecessor. The upper eight bits hold the generation. The current grid limit permits 4,000,000 cells and four headings per cell, so the largest predecessor plus one is 16,000,000, below the 24-bit maximum of 16,777,215. A test protects that bound.

After 255 searches, metadata is cleared before the generation is reused. Old distances need no clearing: an old generation is never accepted by `improve`, and every queued current state has its distance and predecessor written first. Tests exercise 700 generations against an independent model of the original records, boundary predecessor values, full-width costs, equal-cost rejection and trace reconstruction after wrapping.

| Fixed storage | Previous PR | This round |
| --- | ---: | ---: |
| Occupancy cell | 24 bytes | 24 bytes |
| Search state, one heading | 16 bytes | 12 bytes |
| Occupancy plus four search states | 88 bytes/cell | 72 bytes/cell |
| These arrays at the 4,000,000-cell guard | 352 MB | 288 MB |

This saves 18.2% of the fixed grid/search storage, or 64 MB at the existing guard. These are decimal byte counts for those arrays, not measured peak RSS. The guard is unchanged; previously refused inputs remain refused. Queue, path, axis-table and other allocations are additional.

## Measurements

The final measurements use Go 1.27.5 on Linux/amd64, an Intel Xeon Platinum 8573C and the same shared execution host as the first investigation. Each case runs in its own process. Six before/after pairs reverse their execution order on every repetition. The main render and routing suites perform one operation per sample; shorter topology cases use a 100 ms benchmark interval. Timing values below are medians, and allocated bytes are total allocation volume per operation.

The [benchmark runner](bench.py) records exact case selections, CPU limits, repetition counts and raw output. Its metadata marks a suite complete only after every expected measurement succeeds. Refused or failed drawings are not counted as successful timing results.

### Full SVG rendering, one CPU

| Case | Before (s) | After (s) | Time change | p-value | Allocated MiB before → after |
| --- | ---: | ---: | ---: | ---: | ---: |
| Render/free/25 | 1.429 | 1.273 | -10.9% (uncertain) | 0.065 | 31.776 → 28.395 |
| Render/free/100 | 6.891 | 6.026 | -12.5% (uncertain) | 0.065 | 57.106 → 51.452 |
| Render/free/200 | 5.405 | 4.605 | -14.8% | 0.009 | 61.729 → 57.425 |
| Render/down/25 | 0.796 | 0.680 | -14.6% | 0.004 | 17.279 → 15.769 |
| Render/down/100 | 4.260 | 3.606 | -15.3% | 0.002 | 55.335 → 49.962 |
| Render/down/200 | 1.552 | 1.392 | -10.3% | 0.041 | 33.834 → 31.213 |

[Raw samples and benchstat comparison](data/round2/render/benchstat.txt).

### Routing alone, one CPU

| Case | Before (ms) | After (ms) | Time change | p-value | Allocated MiB before → after |
| --- | ---: | ---: | ---: | ---: | ---: |
| Route/fan_in/25 | 27.378 | 24.353 | -11.1% | 0.004 | 1.960 → 1.711 |
| Route/fan_in/100 | 4841.226 | 3940.850 | -18.6% | 0.002 | 15.610 → 14.058 |
| Route/network/200 | 1304.467 | 1036.875 | -20.5% | 0.015 | 18.975 → 16.771 |

[Raw samples and benchstat comparison](data/round2/routing/benchstat.txt).

### Full SVG rendering, three CPUs

| Case | Before (s) | After (s) | Time change | p-value | Allocated MiB before → after |
| --- | ---: | ---: | ---: | ---: | ---: |
| Render/free/200 | 2.126 | 2.152 | +1.2% (uncertain) | 0.589 | 61.731 → 57.427 |
| Render/down/200 | 1.463 | 1.216 | -16.9% | 0.002 | 33.837 → 31.214 |

[Raw samples and benchstat comparison](data/round2/parallel/benchstat.txt).

### Additional topologies and terminal width fitting, one CPU

| Case | Before (ms) | After (ms) | Time change | p-value | Allocated MiB before → after |
| --- | ---: | ---: | ---: | ---: | ---: |
| Topology/simple | 0.159 | 0.148 | -6.8% (uncertain) | 0.180 | 0.263 → 0.233 |
| Topology/chain/25 | 1.618 | 1.803 | +11.4% (uncertain) | 0.818 | 1.567 → 1.375 |
| Topology/chain/100 | 16.080 | 11.255 | -30.0% (uncertain) | 0.240 | 5.950 → 5.232 |
| Topology/layered/100 | 113.715 | 105.981 | -6.8% (uncertain) | 0.699 | 10.963 → 10.202 |
| Topology/fan_in/25 | 254.465 | 251.941 | -1.0% (uncertain) | 1.000 | 8.335 → 7.416 |
| Topology/fan_out/25 | 233.346 | 183.979 | -21.2% | 0.041 | 22.542 → 19.822 |
| TerminalWidth/0 | 66.189 | 68.927 | +4.1% (uncertain) | 0.589 | 3.958 → 3.412 |
| TerminalWidth/67 | 121.188 | 125.353 | +3.4% (uncertain) | 0.240 | 5.687 → 4.918 |

[Raw samples and benchstat comparison](data/round2/topology/benchstat.txt).

### What the timing results support

The one-CPU 200-node free render takes 14.8% less time. Directed renders take 10.3–15.3% less time, and the three routing-only cases take 11.1–20.5% less time. The three-CPU directed 200-node render takes 16.9% less time. All of those individual comparisons have benchstat p-values below 0.05.

Free renders with 25 and 100 nodes have lower medians but p = 0.065, and the three-CPU free 200-node render has no demonstrated time improvement. Most supplementary topology and terminal cases are also inconclusive. No timing regression reaches the per-case 0.05 threshold in these samples; that does not establish that every workload is faster.

These are nominal per-case tests without a multiple-comparison adjustment. In particular, p = 0.041 for directed 200 on one CPU and fan-out 25 is borderline evidence. Six samples on a shared host cannot support fine percentage distinctions; the raw variation is included. The geomean across the six main render cases is 13.1% lower time, but that descriptive number is not a separate significance test.

Allocated bytes fall for every measured case. The main render suite uses 7.0–10.6% fewer bytes per operation, routing uses 9.9–12.7% fewer, and the supplementary topology/terminal cases use 6.9–13.8% fewer. Allocation counts generally rise slightly: the main render suite is up 0.06% by geometric mean. Extra reusable slices trade a few allocations for much smaller fixed state storage.

[Machine-readable medians](data/round2/results.json), [environment and production-source fingerprints](data/round2/environment.json), and [candidate-screening samples](data/round2/screening.csv) accompany the raw final measurements.

The three routing-only benchmarks retain exactly 140,502, 23,299,900 and 7,370,992 searched states for fan-in 25, fan-in 100 and network 200 respectively. These are different workloads from the fixed-box public-layout reference table in the first report. Their timings must not be substituted into that table.

### Interpretation

The first patch mainly removed repeated routing across seeds. This round reduces the cost of each routing attempt, so it can help even when the seed attempts already run concurrently. The three-CPU results measure that separately; single-CPU ratios are not a promise for another CPU count or machine.

The representation still follows drawing area, and dense congestion still causes substantial search work. These changes do not introduce a sparse visibility graph or a different fan-routing policy. TALA's automatic spline strategy, explicitly orthogonal mode, and different refinement policies remain distinct workloads as documented in the first report.

## Output and correctness checks

| Check | Result |
| --- | --- |
| Expanded SVG and terminal corpus | All 189 records identical: 187 successful renders and the same two deliberate edge-limit refusals. |
| Direct-routing corpus | All 98 complete records identical; 98 successes and no errors. |
| Full race-enabled suite | `GOMAXPROCS=3 go test -race -p=3 ./...` passed. |
| Configured lint | golangci-lint v2.16.0: configuration verified, zero issues. |
| Formatting and patch hygiene | `gofmt -l .` produced no paths; `git diff --check` passed. |
| Independent source review | No blockers found in queue ordering, stale-pop accounting, estimator equivalence, trigger bounds, generation wrapping or cancellation cadence. |

The [equivalence manifest](data/round2/equivalence.json) records the success/error profiles and identical whole-snapshot fingerprints. [Rendering fingerprints](data/round2/render-fingerprints.jsonl), [routing fingerprints and work counts](data/round2/routing-fingerprints.jsonl), [comparison output](data/round2/equivalence.txt), [race-test output](data/round2/test-race.txt) and [lint output](data/round2/lint.txt) are included. The routing comparison checked full result objects before compacting them for the committed manifest.

The expanded rendering corpus covers all gallery fixtures; free, up, down, left and right layouts; shapes and markers; three-level containers and ancestor endpoints; narrow terminals; labelled parallel and reversed bundles; several seed lists; preferred Go fonts; Unicode, ASCII, coloured and custom-width terminal output; and large fan-in/network cases. It compares fingerprints of the complete returned objects and exact output bytes, together with the recorded dimensions, warnings and errors.

The separate routing corpus compares complete `Points`, `Texts`, `Rects`, `Flows` and `Searched` values over multiple placement seeds and spreads. An equal search count alone cannot prove an equal pop sequence. The independent queue oracle and the ordering argument above support exact scheduling; the routing corpus detects changed search work even when the winning paths remain identical.

Matching errors are compared deliberately. The success profile is checked separately: the rendering corpus has two intentional edge-limit refusals, and the routing corpus has no errors. Wall-clock deadlines are disabled in differential runs, because faster execution can legitimately finish before a deadline that previously expired. Cancellation behaviour is covered by the repository tests.

These checks cover a finite corpus. The preservation argument also relies on identical cost arithmetic, queue ordering, state updates and counted-pop triggers, rather than assuming that any visually plausible drawing is equivalent.

## Experiments not retained

All candidate measurements were screened before the final six-pair comparison. Small pilot samples are diagnostic; they are not significance claims or additional speedups attributed to the delivered code.

| Candidate | Result and reason for omission |
| --- | --- |
| Bounded interaction-cost memo | Cached exact sums for crowded cells with complete keys and invalidation. The lookup and invalidation machinery did not produce a consistent end-to-end benefit. |
| 512-byte interaction classification table | Preserved every arm-pair cost and sibling discount, but its timing effect was small or inconsistent across routing and full rendering. The simpler existing classification remains. |
| 48-byte state blocks grouped by cell | Kept the same memory density as the selected split arrays and reduced allocation count, but locality did not reliably improve latency. Generation wrapping also cleared three times as many bytes. |
| Tagged stale entries | Preserved every queue pop and used safe cost tags to skip some coordinate/heuristic calculations. Wrapped estimates retained the original check, and haste rebuilding retagged every occurrence. Extra packing and checks on pushes did not produce a consistent improvement. |

The tagged-entry experiment is distinct from suppressing duplicate expansions: it did not remove occurrences or change the search-work counter. Even with that stronger preservation contract, the added operations were not reliably repaid. Likewise, grouping related fields in memory was a hypothesis to measure, not an assumed optimisation.

Screening samples and variant descriptions are included with the final data. Rejected implementations are not part of the production patch.

## Reproduce

From a checkout of `ea23f04`, which has the packages at the paths below, create a checkout of the previous PR and compile both versions with the same Go toolchain:

```sh
git worktree add --detach ../lines-round2-before 4f3c3478f9c69812e07ea726ac2d778b8ed9ffd7
go test -c -o ../round2-after-flowchart.test ./flowchart
(cd ../lines-round2-before && go test -c -o ../round2-before-flowchart.test ./flowchart)
python3 docs/performance/bench.py \
  --before ../round2-before-flowchart.test --after ../round2-after-flowchart.test \
  --cases BenchmarkRender/free/25,BenchmarkRender/free/100,BenchmarkRender/free/200,BenchmarkRender/down/25,BenchmarkRender/down/100,BenchmarkRender/down/200 \
  --output docs/performance/data/local-round2-render --count 6 --cpu 1 --benchtime 1x
benchstat docs/performance/data/local-round2-render/before.txt docs/performance/data/local-round2-render/after.txt
```

For the three-CPU comparison, use `--cpu 3` and the free/down 200 cases. For topology measurements, use `--benchtime 100ms` and the exact cases listed in `data/round2/topology/commands.json`. For routing-only measurements, compile `./internal/layout/route` and select the three cases listed in `data/round2/routing/commands.json`. Use a new output directory for each run; the collector refuses to overwrite existing samples.

Copy the same expanded snapshot sources into the old checkout, then run each command in both checkouts:

```sh
cp docs/performance/snapshot/main.go docs/performance/snapshot/routes.go ../lines-round2-before/docs/performance/snapshot/
GOMAXPROCS=3 go run docs/performance/snapshot/main.go -expanded -large > render.json
GOMAXPROCS=3 go run docs/performance/snapshot/routes.go -large > routes.json
```

Compare the corresponding files with:

```sh
python3 docs/performance/snapshot/compare.py before-render.json after-render.json --expect 189
python3 docs/performance/snapshot/compare.py before-routes.json after-routes.json --expect 98
go test -race ./...
```

The [snapshot instructions](snapshot/README.md) describe the cases and failure handling in more detail. Re-run timings on the deployment machine, particularly when assessing concurrent rendering or peak memory.

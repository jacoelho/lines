# Performance investigation

Date: 24 December 2026. Baseline: [`2fa3c1f62549e42a9a350c9b7eec02039fb34036`](https://github.com/jacoelho/lines/tree/2fa3c1f62549e42a9a350c9b7eec02039fb34036).

The [second optimisation round](ROUND2.md) builds on this patch with exact queue batching, distance tables (removed later), equivalent haste triggers and smaller predecessor metadata. The measurements below remain the original experiment; the second report compares against the first patch and adds a broader equivalence corpus.

## What makes the library slow

The dominant cost is orthogonal edge routing. The baseline CPU profile of the existing 200-node, 500-edge free and downward SVG benchmarks attributes **97.0% of sampled CPU time** to `router.draw` and its callees. A separate 100-node fan-in profile attributes **99.6%** to that search. These are CPU percentages from profiling runs, not the unprofiled timings reported below.

The public benchmark includes parsing neither Mermaid nor an input file: it constructs a Go diagram before its measured loop. SVG encoding, fonts and validation together cannot explain these profiles. Optimising those phases first would leave the main bottleneck intact.

### Identical placements are routed repeatedly

The default three seeds each place, route and score their own attempt. Layered placement begins with a deterministic ordering and can finish before using its random generator. Several seeds can therefore produce exactly the same rectangles, yet the baseline still runs the complete router for each one.

A placement-only probe, with 72 × 48 boxes and 48 × 48 gaps, found one unique placement among seeds 1, 2 and 3 at every spread for chains, fan-in stars, fan-out stars and the benchmark-style 200-node directed network. The 25-node directed network produced two unique placements per spread. The actual SVG benchmarks use their normal font-based dimensions; their measured gains below are not inferred from this probe.

This is redundant search work, not a reason to reduce the number of seeds. Different placements remain useful candidates.

### Storage and traversal follow drawing area

At this experiment's baseline, the router allocates one `square` and four `reached` states for every grid cell. On the supported 64-bit architectures these occupy 24 + 4 × 16 = **88 bytes per cell**, before paths, queue entries and other bookkeeping. The four-million-cell guard therefore permits about 352 MB of these arrays in one router. Three concurrent attempts can multiply that storage. The second round reduces these arrays to 72 bytes per cell without changing the guard.

The guide lines reduce where paths may bend, but the representation is still a rectangular occupancy grid. The search walks the intermediate cells to accumulate penalties. A long or mostly empty drawing can be expensive despite having relatively few nodes. The grid-size refusal is a deliberate resource limit, not an out-of-memory exception to suppress.

### Congestion is expensive in two ways

Edges already using a cell form a linked list. `meet` scans it to distinguish crossings, shared segments and touches. Congestion both enlarges the search and makes occupied cells more expensive to evaluate. The router also reroutes disturbed edges, and layout can retry wider spacing.

Target-door lookup adds avoidable work: the baseline scans every possible door on a target box whenever the search examines a target cell. The replacement directly indexes the last door at that cell.

There is also a geometric limit. A fixed-size box has a finite number of separated attachment positions. Increasing the number of edges into that box cannot indefinitely maintain the same separation. A faster implementation must continue to report the resulting warnings; silently allowing shared edges or changing endpoint costs would change the layout policy.

### Node count alone is misleading

The existing `network` benchmark clamps each target to the last node. This creates a sink hotspot, parallel edges and self-loops. It is useful as a stress case, but it is not a uniform sparse random graph.

Work also changes at explicit thresholds. Graphs above 250 links try one spread; those above 100 links normally try two; smaller graphs may try four. Local improvement and free-to-layered alternatives stop above 100 links. Consequently, a 100-node benchmark can take longer than a 200-node one. Comparisons must state topology, edge count and the enabled search policy.

## Changes retained

1. **Reuse routing for an identical placement within a layout call.** `internal/layout/reuse.go` compares exact rectangle slices. A concurrent duplicate waits for the first result; distinct placements still run independently. Keys are copied before coordinate trimming, results are immutable after publication, cancellation is honoured, and the cache is bounded to 32 unique placements. No cache survives the call.
2. **Index target doors by cell.** The added `int32` occupies existing padding in `square`, so the grid cell remains 24 bytes. Duplicate doors preserve the original last-door-wins rule, including a last door whose heading does not match. Indices are cleared on every search exit. A container owns the cells inside it, so an edge from a box to its own container looks up a door at each of them; `BenchmarkOwnContainer` covers this case.
3. **Expand the benchmark coverage.** Public rendering benchmarks now distinguish simple diagrams, chains, fan-in, fan-out, regular layered graphs and terminal width fitting. Direct routing benchmarks report `states/op` separately from placement, seed selection and rendering.
4. **Provide reproducible comparisons.** The snapshot command checks complete SVG and terminal results. The separate reference module pins D2 and measures layout APIs without CLI startup, font measurement or encoding. Core dependencies are unchanged.

The retained implementation keeps the original seed list, scoring weights, search budgets, spacing retries, rerouting passes and improvement rules.

## Measurement method

Measurements use Go 1.27.5, Linux/amd64 and an Intel Xeon Platinum 8573C in the available shared environment. The main before/after table uses `GOMAXPROCS=1`, six independent samples per case, identical compiled benchmark inputs and alternating before/after execution order. Each large benchmark performs one render per sample. Timing values are medians; allocated bytes are total allocation volume per operation, **not peak resident memory**.

These absolute times are not a prediction for Apple Silicon or for another machine. Comparing the README's previous unqualified 0.7-second figure against this host would be invalid. Re-run the same commands on the deployment machine, especially when evaluating concurrent rendering.

### SVG render results

| Layout / nodes / edges | Before | After | Speed ratio | Allocated before | Allocated after |
| --- | ---: | ---: | ---: | ---: | ---: |
| free / 25 / 62 | 1.483 s | 1.466 s | 1.01× (not significant) | 31.77 MiB | 31.78 MiB |
| free / 100 / 250 | 6.367 s | 6.135 s | 1.04× (not significant) | 57.09 MiB | 57.11 MiB |
| free / 200 / 500 | 4.872 s | 4.656 s | 1.05× (not significant) | 61.72 MiB | 61.73 MiB |
| down / 25 / 62 | 1.020 s | 0.713 s | 1.43× | 22.28 MiB | 17.28 MiB |
| down / 100 / 250 | 6.190 s | 3.986 s | 1.55× | 79.12 MiB | 55.34 MiB |
| down / 200 / 500 | 4.111 s | 1.490 s | 2.76× | 77.08 MiB | 33.83 MiB |

All three directed improvements are significant in the `benchstat` comparison (p = 0.002, six samples each). None of the free-layout timing differences is significant. The 200-node directed case allocates about 56% fewer bytes. Free cases incur a small additional placement-key cost, about 9–15 KB per render in these measurements.

Raw samples: [before](data/before-network.txt), [after](data/after-network.txt), and [benchstat output](data/network-benchstat.txt).

### Additional workload coverage

Six samples per case, at least 100 ms per sample where the workload permits repeated iterations; `GOMAXPROCS=1`.

| Workload | Before | After | Speed ratio | Allocated before / after |
| --- | ---: | ---: | ---: | ---: |
| Topology/chain/25 | 2.406 ms | 1.390 ms | 1.73× | 3.826 / 1.566 MiB |
| Topology/chain/100 | 18.594 ms | 8.708 ms | 2.14× | 14.298 / 5.940 MiB |
| Topology/layered/100 | 170.739 ms | 93.493 ms | 1.83× | 14.298 / 10.885 MiB |
| Topology/fan_in/25 | 315.507 ms | 252.664 ms | 1.25× | 12.937 / 8.258 MiB |
| Topology/fan_out/25 | 284.755 ms | 227.294 ms | 1.25× | 27.002 / 22.465 MiB |
| TerminalWidth/0 | 79.266 ms | 70.419 ms | 1.13× (not significant) | 3.955 / 3.958 MiB |
| TerminalWidth/67 | 145.326 ms | 135.195 ms | 1.07× (not significant) | 5.682 / 5.687 MiB |

See the [full topology comparison](data/topology-benchstat.txt) for uncertainty and allocation counts.

### Three-CPU wall time

The original already routes up to three seeds concurrently. Removing duplicate work therefore has a much smaller latency effect when those workers have CPUs available. Three alternating samples per case give this indicative comparison:

| 200-node / 500-edge SVG | Before | After | Allocated before / after |
| --- | ---: | ---: | ---: |
| free | 2.459 s | 2.450 s | 61.72 / 61.73 MiB |
| down | 1.643 s | 1.616 s | 77.09 / 33.84 MiB |

There is no convincing wall-time improvement in this small, noisy three-CPU sample. The allocation reduction remains, and the single-CPU result demonstrates lower total work/capacity demand. It would be misleading to promise the single-CPU speed ratio on a machine that already runs all seeds in parallel. These runs are separate from the six-sample single-CPU significance tests.

Raw samples: [before](data/before-parallel.txt), [after](data/after-parallel.txt).

## Comparison with reference implementations

The most useful lesson from the references is how they reduce and reuse routing work. The `lines` profile does not justify replacing its crossing counter or tuning SVG string formatting first.

| Reference | Relevant design | Implication for `lines` |
| --- | --- | --- |
| D2/TALA | A compact, pointer-free CSR view of an immutable orthogonal visibility graph is built once and shared across edge searches. It also reuses search scratch storage and indexes crossing queries. | Represent reusable geometric relationships explicitly. Compact integer indices are already useful here, but indexing every spatial cell still makes memory follow area. |
| ELK Layered | Its phases retain layer and ordering information through routing. The orthogonal router uses segments, dependencies and routing slots between adjacent layers. | A specialised route for layered diagrams can exploit information that the general spatial search currently rediscovers. |
| Dagre | Layer assignment, barycentre ordering and efficient crossing counts form a compact layered pipeline. Its route geometry and constraints differ from this orthogonal router. | Use it as a directed-layout reference, not as proof of equivalent obstacle avoidance or output quality. |
| Orthogonal-routing research / libavoid | Visibility graphs and one-bend visibility graphs reduce equivalent route choices before or during shortest-path search. | The larger remaining improvement is a smaller search graph, rather than another hot-loop heuristic added to the full occupancy grid. |

### Controlled layout comparison

The reference harness uses identical graph topology and initial 100 × 60 boxes. Input construction, result inspection and JSON encoding are outside the timer. Lines and TALA are configured with seeds 1, 2 and 3; TALA's automatic dense fast path can bypass its normal multi-seed search. Dagre has no corresponding seed policy. D2 is pinned to `14c73e93c1f779d9fdecbc7b920b4415ff1256de` through its canonical module version.

This compares layout API work, not complete SVG rendering. Spacing, ports, refinement and scoring remain each engine's own defaults. The harness records output dimensions, bends (control-point turns for splines) and nonorthogonal segments so a fast but different drawing is visible in the data. The `warnings` field is the lines warning count; the reference APIs do not expose the same warning vocabulary, so their zero values must not be interpreted as a quality comparison.

| Fixed-size layout workload | Improved lines | TALA default | Dagre |
| --- | ---: | ---: | ---: |
| simple | 0.207 ms | 10.319 ms | 0.019 ms |
| fan_in/25 | 271.515 ms | 166.143 ms | 0.145 ms † |
| layered/100 | 90.564 ms | 4.339 ms † | 1.372 ms † |
| network/200 | 1,275.172 ms | 211.671 ms † | 9.251 ms † |
| fan_in/100 | 21,359.675 ms | 188.869 ms | 1.040 ms † |

Medians of three measured samples after one warm-up; `GOMAXPROCS=1`. † Returned route/control geometry contains nonorthogonal segments. These rows do not impose the same orthogonal routing requirement as lines.

The dense network has 2 self-loops, 54 repeated endpoint pairs and maximum indegree 35. TALA returned 1,958 nonorthogonal control/route segments for this network and 486 for the regular layered graph. Its pinned source explicitly switches eligible dense directed graphs to a layered/spline strategy before the normal multi-seed orthogonal search. This is a substantive difference in work, not just an implementation detail.

The fan-in rows expose a remaining weakness even without that particular shortcut: the fixed-size 100-node fan-in layout still takes roughly 21 seconds in the improved library, while default TALA takes about 189 ms and returns orthogonal geometry for this case. This workload remains a priority for a sparse router or specialised fan/layer routing. The result is not hidden by the faster directed-network benchmark.

#### Explicitly orthogonal TALA

An additional run sets D2's root layout to `orthogonal`, preventing the automatic dense spline strategy:

| Workload | Improved lines | TALA explicitly orthogonal | Returned bends: lines / TALA |
| --- | ---: | ---: | ---: |
| Layered 100 nodes / 180 edges | 90.564 ms | 11,735.842 ms | 308 / 50 |
| Network 200 nodes / 500 edges | 1,275.172 ms | Did not complete within 20 s | 1,085 / unavailable |

The layered TALA drawing is also larger (1,754 × 2,660 versus 1,360 × 1,090). It spends substantially more time to obtain far fewer bends. The network timeout occurred during warm-up, so there is no completed timing median or valid output-quality result for that cell. This is a bounded observation, not a universal claim that lines outperforms TALA. See the [explicit-orthogonal results](data/reference-tala-orthogonal.jsonl).

The reference conclusion is workload-specific: ordinary layered layout, strict orthogonal routing and high-degree fan routing are different performance regimes. Defaults that switch regimes must be identified before comparing times.

Raw results: [lines](data/reference-lines.jsonl), [TALA default](data/reference-tala.jsonl), [Dagre](data/reference-dagre.jsonl). Source for the strategy switch: [TALA dense directed routing](https://github.com/d2lang/d2/blob/14c73e93c1f779d9fdecbc7b920b4415ff1256de/d2layouts/d2talalayout/dense_directed.go).

The published D2 benchmark repository measures a CLI lifecycle including startup and rendering. Its published times and the library timings here are different experiments and must not be divided to claim a speedup.

## Experiments not retained

### A stronger target estimate

The baseline A* estimate combines the distance to the target rectangle with the cheapest entrance cost anywhere on that rectangle. Those favourable choices can refer to different doors. A four-side distance-transform experiment kept each entrance cost attached to its actual position and added admissible turn bounds. Independent tiny-grid Dijkstra tests checked the bound.

The stronger estimate did not give a consistent performance gain. In a direct routing pilot, the 100-node rightward fan-in case examined 24,421,548 states instead of 23,299,900. The 25-node case examined fewer states, 126,728 instead of 140,502, but its extra query arithmetic offset that saving. Route choices also affect congestion encountered by later edges, so a tighter estimate for one search does not guarantee a faster complete routing pass. The implementation is not included in the patch.

### Marking already-expanded states

Queue reprioritisation can assign the current best distance to old entries, allowing duplicate expansions. A candidate marked expanded distances and reopened them only when a cheaper path arrived. It preserved all 59 output snapshots, but its extra bookkeeping affected every search, including those that never reprioritised. Repeated full-render measurements caught a free-layout regression. Signed-generation and low-bit variants were compared with the simpler door-index change; the extra marker was not retained.

These experiments are reasons to measure changes independently. They are not additional speedups claimed for the delivered implementation.

## Validation

- `GOMAXPROCS=3 go test -race -p=3 ./...` passed across the full repository; [test output](data/test-race.txt).
- `golangci-lint` v2.16.0 configuration verification and the configured lint suite passed with zero issues; [lint output](data/lint.txt).
- `gofmt -l .` returned no files, and `git diff --check` passed.
- All **59 before/after snapshot records matched exactly**, with zero errors. The [equivalence manifest](data/snapshot-equivalence.json) records the identical complete-result, output and warning fingerprints, dimensions and warning counts.
- Focused tests cover exact placement keys before trimming, distinct placements, concurrent duplicate callers, cancellation, routing refusals, narrow and degenerate target boxes, duplicate-door heading semantics and goal-index cleanup on successful and cancelled searches.
- The reference harness compiled and completed its normal comparison cases. The explicit-orthogonal network timeout is recorded as an error, not a completed performance result.

The snapshot comparison includes complete returned objects, exact SVG bytes, terminal row boundaries and node rectangles, dimensions, warnings and errors. It covers the Mermaid fixtures plus generated chains, stars, layered graphs, the original 200-node free/down networks and width fitting. It is stronger than checking only that output still renders.

## Remaining work

The occupancy grid, general A* search and repeated congestion rerouting remain the main scaling limits. The current changes remove redundant work without changing drawing choices; they do not make every large free graph fast.

A subsequent architecture change should preserve ports, containers, text obstacles and warning semantics while moving to a sparse routing graph. Start with a fixed corpus containing nested containers, narrow terminals, self-loops, parallel labelled edges, dense fan-in and long chains. Record route quality and memory alongside latency. A second focused candidate is routing ordinary inter-layer edges through layer channels and keeping the general router for exceptional edges.

| Next implementation step | Concrete change | Acceptance gate |
| --- | --- | --- |
| Separate geometry from edge searches | Build an immutable graph of meaningful ports, obstacle boundaries and visibility connections once per placement. Keep integer coordinates and costs. | Measure construction separately; a smaller search graph must repay its build cost on both small and large diagrams. |
| Compress empty runs | Store weighted connections across empty space instead of four states for every spatial cell. Preserve all wall, text, clearance and existing-edge costs across a connection. | Stretch a diagram's empty spacing without making memory grow with its full rectangular area. |
| Index route interactions | Query crossings and shared stretches through compact segment indexes, updated when a route is added or removed. | Preserve the distinctions between sibling crossings, unrelated crossings, touching and shared segments. |
| Exploit layered fans | Choose port/lane order for a fan or adjacent-layer channel collectively, then route exceptions around obstacles. | Improve dense fan-in without replacing clear separate edges by unreported overlaps or exceeding the existing box-growth policy. |
| Preserve bounded work | Account for graph construction, queue work and rerouting separately; keep cancellation checks inside long operations. | Report both time and quality when a budget changes; never classify a refused or incomplete drawing as a fast success. |

These are proposed follow-up changes, not unmeasured benefits of this patch. A sparse representation is also not a guarantee of lower latency: the explicit-orthogonal TALA comparison demonstrates that refinement policy and desired drawing quality can dominate the final runtime.

Do not silently lower the seed count or search budget to win a benchmark. Those are explicit quality/work controls, unlike reuse of an identical placement.

## Reproduce

Start from a checkout of `ea23f04`, which has the packages at the paths below. Create a worktree at the baseline commit and copy the benchmark files into it, so both revisions run the same workloads:

```sh
git worktree add --detach ../lines-before 2fa3c1f62549e42a9a350c9b7eec02039fb34036
cp flowchart/bench_test.go ../lines-before/flowchart/bench_test.go
cp internal/layout/route/bench_test.go ../lines-before/internal/layout/route/bench_test.go
```

Compile each revision once. Run one case per process and reverse the before/after order on every repetition to reproduce the main table's sampling protocol:

```sh
go test -c -o ../lines-after-flowchart.test ./flowchart
(cd ../lines-before && go test -c -o ../lines-before-flowchart.test ./flowchart)
: > before-network.txt
: > after-network.txt
for direction in free down; do
  for nodes in 25 100 200; do
    for repetition in 1 2 3 4 5 6; do
      case "$repetition" in
        1|3|5) revisions="before after" ;;
        *) revisions="after before" ;;
      esac
      for revision in $revisions; do
        GOMAXPROCS=1 "../lines-$revision-flowchart.test" \
          -test.run '^$' -test.bench "^BenchmarkRender$/$direction$/$nodes$" \
          -test.benchtime=1x -test.count=1 -test.cpu=1 -test.benchmem \
          >> "$revision-network.txt" || exit 1
      done
    done
  done
done
benchstat before-network.txt after-network.txt
```

For routing-only measurements, run this in both worktrees:

```sh
go test ./internal/layout/route -run '^$' -bench '^BenchmarkRoute' -benchtime=1x -count=3 -cpu=1 -benchmem
```

The existing 800/2000-node render cases are deliberately outside this bounded comparison. Some large layouts reach the existing grid-size guard; a refusal is not a successful throughput result.

For complete-result comparison, copy the same snapshot source into the baseline, run it in each checkout, then compare the JSON files:

```sh
go run docs/performance/snapshot/main.go -large > snapshot.json
```

For the separate pinned reference experiment:

```sh
cd docs/performance/reference
go build -buildvcs=false -o layout-comparison .
GOMAXPROCS=1 ./layout-comparison -engine lines -cases simple,fan_in/25,layered/100,network/200,fan_in/100 -count 3 -warmup 1
GOMAXPROCS=1 ./layout-comparison -engine tala -cases simple,fan_in/25,layered/100,network/200,fan_in/100 -count 3 -warmup 1
GOMAXPROCS=1 ./layout-comparison -engine dagre -cases simple,fan_in/25,layered/100,network/200,fan_in/100 -count 3 -warmup 1
GOMAXPROCS=1 ./layout-comparison -engine tala-orthogonal -cases layered/100,network/200 -count 3 -warmup 1 -timeout 20s
```

## Primary references

- [Baseline routing implementation](https://github.com/jacoelho/lines/blob/2fa3c1f62549e42a9a350c9b7eec02039fb34036/internal/layout/route/route.go).
- [Baseline layout policy](https://github.com/jacoelho/lines/blob/2fa3c1f62549e42a9a350c9b7eec02039fb34036/internal/layout/layout.go).
- [TALA compact search graph, pinned revision](https://github.com/d2lang/d2/blob/14c73e93c1f779d9fdecbc7b920b4415ff1256de/d2layouts/d2talalayout/internal/routing/ovg_search_graph.go).
- [TALA crossing index, pinned revision](https://github.com/d2lang/d2/blob/14c73e93c1f779d9fdecbc7b920b4415ff1256de/d2layouts/d2talalayout/internal/routing/ovg_crossing_index.go).
- [D2 benchmark methodology](https://github.com/d2lang/d2-benchmarks).
- [ELK layered algorithm overview](https://eclipse.dev/elk/blog/posts/2025/25-08-21-layered.html).
- [ELK orthogonal edge router](https://github.com/eclipse-elk/elk/blob/master/plugins/org.eclipse.elk.alg.layered/src/org/eclipse/elk/alg/layered/p5edges/OrthogonalEdgeRouter.java).
- Marriott, Stuckey and Wybrow, [Seeing Around Corners: Fast Orthogonal Connector Routing](https://users.monash.edu/~mwybrow/papers/marriott-diagrams-2014.pdf), Diagrams 2014, pp. 31–37, [publication record](https://research.monash.edu/en/publications/seeing-around-corners-fast-orthogonal-connector-routing/).

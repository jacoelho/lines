# Diagram quality regression gate

Run this from the repository root:

```sh
make quality-check
```

The gate captures all 17 Lines fixtures, measures their geometry, and compares their native PNGs and complete captured geometry with reviewed evidence. Any changed output needs a new visual review, even when its numerical diagnostics improve. An unchanged image alone is insufficient: captured geometry must match too.

The accepted evidence is [baseline.json](baseline.json) and the PNGs in [golden/](golden/). Each case has separate **Connections, Text, Structure, Routing, and Balance** ratings, metric limits, review provenance, and frozen TALA reference ratings. There is no aggregate beauty score. The initial judgments are assistant reviews, not measured human performance.

`make check` remains the ordinary formatting, lint, and race-test command. It does not run the visual corpus.

## Run and inspect

The local gate needs Go, Git, Make, and Python 3. The Python checker uses only the standard library. The Makefile selects **Go 1.27.5**, **GOARCH=amd64**, **GOAMD64=v1** and **GOMAXPROCS=3** for both capture tests and capture. On a Mac with an Apple processor, macOS runs the amd64 program through Rosetta 2, which must be installed. Other ARM systems need amd64 emulation. Go may download that toolchain and the reference module's declared dependencies on the first run. TALA is not executed by this gate; its accepted reference ratings remain frozen.

The supported CI environment is Ubuntu 24.04 on an x64 GitHub-hosted runner. The native Lines renderer uses its Go font directly, so the gate does not require browser rendering or installed system fonts. PNG bytes and some captured coordinates differ between processor types because of floating-point rounding, so accepted evidence holds only for amd64. Preserve the pinned toolchain when reproducing a PNG difference.

| Command | Purpose |
| --- | --- |
| `make quality-test` | Run the checker tests and the focused Go capture tests. |
| `make quality-capture` | Produce fresh Lines records and native images without accepting or comparing them. |
| `make quality-check` | Run the tests, capture every case, then apply the regression gate. |

`GO` and `PYTHON` can select executable paths, for example `make quality-check PYTHON=python3`. The Go version, processor type and concurrency remain fixed by the quality recipes.

Generated results stay in the ignored `docs/quality/current/` directory:

| File | Contents |
| --- | --- |
| `summary.md` | Pass/fail status, per-case rating profiles, reference profiles, metric changes, and rates. |
| `review.html` | Standalone visual comparison containing accepted and current native images. |
| `regression.json` | Structured check results and reasons for every failure. |
| `captures.json` | The complete current capture set, including error records. |
| `records/` and `native/` | Individual records, native geometry, and Lines PNGs. |

Open `current/review.html` and inspect the changed cases at a useful text scale. A whole-diagram thumbnail is useful for composition; it cannot establish marker clearance or text fit. The gate recomputes metrics from the current captures rather than trusting a saved metrics file.

Capture failure still invokes the checker so missing or invalid evidence can be reported. The command retains a nonzero exit status even if a later step succeeds. Before starting, `quality-check` removes only its named generated capture/report files, preventing a failed run from leaving an old passing summary. It does not delete the output directory or unrelated files. Read retained images through the current report, which identifies the evidence belonging to this run.

## What is enforced

The gate checks each case independently. A gain on one diagram cannot compensate for a regression on another.

1. **The fixture remains the same.** Authored topology, IDs, labels, shapes, hierarchy, direction, marker intent, seeds, and the capture profile must match. Controlled text reservations are fixed. Native measurements and fitted node dimensions may change as an implementation improvement.
2. **The evidence is complete.** Missing cases, failed layouts, malformed geometry, missing attachments, missing marker paint, and incomplete text evidence fail the check. Missing coverage is not treated as a zero defect count.
3. **Selected defect counts do not increase.** Limits cover proper crossings, crossings between edges with a common endpoint, node-box overlap candidates, foreign-node route hits, attachment residual warnings, label/ink containment and collision warnings, marker intrusions, and marker overlaps. These are geometric diagnostics; their rendering context still matters during review.
4. **The review belongs to the current output.** A canonical geometry fingerprint and exact native PNG fingerprint bind the five ratings to the inspected evidence. If either changes, the current rating is shown as needing review. The previous rating is not silently reused.
5. **Accepted limits cannot be weakened in the same change.** CI compares the proposed baseline with the baseline from the pull request's base commit or the preceding push commit. Existing cases cannot disappear, category ratings cannot decrease, and enforced metric ceilings cannot increase.

Bends, stretch, content dimensions, alignment, port reuse, and shared-route measures are reported separately. They are not all monotonic quality objectives: a larger shape can improve text fit, and an extra bend can separate ambiguous routes. Visual review decides whether those tradeoffs preserve each rating category, while the selected defect-count limits remain enforced.

Rates include an explicit denominator. For example, marker overlap is measured per possible marker pair, and crossing events are reported per 100 edge pairs. These rates are diagnostics, not percentages of beauty or probabilities of misunderstanding. Zero-denominator rates are unavailable.

The existing baseline includes known weaknesses, including the multiline diamond text fit and dense sink readability. A passing result means the reviewed quality has been preserved; it does not certify that the diagram is defect-free. Once an accepted change reduces an enforced count, the new lower count becomes the limit.

## Rating scope and anchors

The corpus has two tracks:

| Track | Cases | Rating scope |
| --- | ---: | --- |
| Controlled layout and text reservation | 13 | Connections, Structure, Routing, Balance. Text is `null` / N/A because the supplied reservation is not normal native typography. |
| Native text measurement and shape fitting | 4 | All five categories. Cases: `shape_text_stress`, `labelled_workflow_native`, `nested_architecture_native`, `mixed_shapes_ports_native`. |

Rate each category independently. **1** means serious impairment, **3** means usable with noticeable weaknesses, and **5** means consistently clear in the inspected case. Use 2 and 4 between those anchors and explain what prevents the higher rating.

| Category | What the reviewer examines |
| --- | --- |
| Connections | Correct visible shape contacts, distinct ports, arrow direction, marker clearance, and local traceability. |
| Text | Containment in the intended region, readable padding, centering or declared anchoring, and clear ownership of edge labels. |
| Structure | Hierarchy, dominant flow, meaningful alignment, grouping, and comprehensible branches and joins. |
| Routing | Ability to trace relationships through crossings, shared runs, detours, and close parallel paths. |
| Balance | Distribution of space, shape proportions, unnecessary stretching, and whole-diagram composition. |

Inspect the actual shape outline, not just its bounding box. Compare painted arrow tips separately from shortened shafts. A child-to-ancestor connector can legitimately approach its container border from inside. Shared trunks are acceptable when branching remains clear; coincident arrows that hide relationship multiplicity are a different issue.

## Review an intentional output change

There is no automatic baseline-update target. Use the following process after implementing and inspecting a change.

1. Run `make quality-check`. Inspect every changed case in `current/review.html`, its diagnostic changes, and its native output. A numerical improvement does not supply a visual rating.
2. Create `docs/quality/current/reviews.json` containing **exactly the changed cases**. Supply all five categories, an actual reviewer identifier, an ISO date, and a concrete reason. Identify an assistant assessment as such rather than describing it as a human review. Use `null` for controlled-track Text.
3. Produce a proposal with the explicit `review` command below. It rejects lower category ratings, increased enforced counts, incomplete evidence, and changed fixture semantics. It retains review history and copies the matching PNGs.
4. Inspect the proposed JSON and images. Adopt the baseline and its `golden/` images together, rerun the gate, and include the evidence changes with the implementation for code review.

Example review entry, to be replaced with judgments about the actual changed output:

```json
[
  {
    "case": "labelled_workflow_native",
    "ratings": {
      "connections": 4,
      "text": 5,
      "structure": 4,
      "routing": 4,
      "balance": 3
    },
    "reviewer": "Reviewer name and review type",
    "reviewed_at": "2026-12-24",
    "reason": "Describe the inspected changes, affected elements, and why all five categories are preserved or improved."
  }
]
```

Create a reviewable proposal without changing the accepted files:

```sh
python3 docs/quality/regression.py review \
  --captures docs/quality/current/captures.json \
  --artifacts docs/quality/current \
  --baseline docs/quality/baseline.json \
  --review-file docs/quality/current/reviews.json \
  --output docs/quality/current/proposed/baseline.json
```

The proposal contains `current/proposed/baseline.json` and `current/proposed/golden/`. After reviewing it, copy those into `docs/quality/baseline.json` and `docs/quality/golden/`, then run `make quality-check` again. Alternatively, after completing the review, the same command can write directly to `--output docs/quality/baseline.json`. Neither command runs in CI.

Do not inflate a rating to get a pass. If a legitimate design tradeoff reduces a category or increases an enforced count, it requires an explicit policy decision outside the ordinary non-regression update. Changed fixtures also require such a decision, because the comparison with the previous baseline rejects them.

## Change the measurement code or the Go version

The baseline records a fingerprint of `measure.py` and the Go version, so neither can change without a visible edit to the baseline. The accepted limits and ratings of the previous baseline still apply after either change.

- **Measurement code:** the check fails and prints the new fingerprint. After reviewing the code change, set `measurement_sha256` in `baseline.json` to that value. A change that makes the code count fewer defects weakens the check without failing it, so review it as a policy change. The recorded counts then stay higher than the measured ones until someone lowers them by hand, with a new review reason and a history entry. A change that counts more defects on an accepted drawing fails, and needs an explicit policy decision.
- **Go version:** change the version in the Makefile, in `quality.yml` and under `profile` in `baseline.json`. If drawings change, follow the review process above.

## CI and merge protection

[quality.yml](../../.github/workflows/quality.yml) runs on pull requests, pushes to `main`, and manual dispatch. It uses read-only repository permissions, pinned action commits, no persisted checkout credentials, and no pull-request comments. The job publishes the Markdown summary and attempts to upload the current evidence even after a failed check. Evidence is retained for 14 days.

The workflow loads the trusted previous baseline with `git show` into `current/previous-baseline.json`. It passes that file as `QUALITY_PREVIOUS_BASELINE` to `make quality-check`. A manual run compares against the checked-out commit. If the previous commit genuinely has no baseline, the summary explicitly identifies the first-baseline review. An unavailable or invalid prior commit fails instead of silently disabling the comparison.

Local reviewers can apply the same extra check after extracting an appropriate prior baseline:

```sh
make quality-check QUALITY_PREVIOUS_BASELINE=/path/to/previous-baseline.json
```

To block merging when the gate fails, a repository administrator must make the `quality` job a [required status check](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches#require-status-checks-before-merging). The workflow reports the result; it does not configure repository branch rules. Baseline, measurement-policy, and workflow changes still require ordinary source review.

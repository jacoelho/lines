# Diagram quality: methodology and review rubric

This evaluation compares Lines and TALA for connection clarity, text association and structural communication. TALA is a strong design reference subject to the same checks, not ground truth.

The current work is an assistant-led audit using captured geometry, native output and provisional reviewer judgments. No participant or blinded human study has occurred. Human task performance remains separate; findings belong in the accompanying assessment.

## What the research supports

In an abstract-graph experiment, Purchase found crossings more influential than bends or symmetry; incident angles and orthogonal placement were not significant.[^purchase97] Ware and colleagues found that continuity, relevant-path crossings and branches explained shortest-path performance beyond path length.[^ware02] That length counts hops, not geometric ink.

Crossing angle differs from incident-edge angle. Huang and colleagues found larger crossing angles beneficial, especially the minimum angle on a relevant path.[^huang14] UML preferences favored orthogonality more than earlier abstract-graph performance results suggested.[^uml02] Alignment appeared in a sketching study limited to 17 participants and two experimental graphs.[^sketch10]

Recent experiments associate lower stress with preference and shortest-path accuracy, using graphs of 10, 25 and 50 nodes. Stress changes other properties, including overlaps; it is not an independently validated overall quality score for large flowcharts.[^stress25] These findings justify a diagnostic profile and separate preference questions, not universal scientific weights.

## Comparable inputs and views

Pin revisions and retain fixtures, seeds, directions, shapes, containment, labels, arrows, text metrics and initial dimensions. Report refusals, timeouts and translation limitations. Keep the two comparison tracks separate:

| Track | Shared inputs and preparation | Rating scope |
| --- | --- | --- |
| Controlled routing/reservation: 13 cases | Identical supplied node-label metrics of 80×40 units per line, edge-label metrics and Lines-derived initial shape boxes | Connections, structure, routing and balance. Text/labels is **N/A**: the 40-unit reservation differs from the native 20-unit line height. These cases do not assess normal typography. |
| Native-font sizing: 4 cases | Identical topology, labels and Go font at size 14 for nodes and 12 for edges; each engine uses its own normal text measurement, shape fitting and padding | All five categories, including text/labels, assessed against native output. Final dimensions may legitimately differ. |

The native-font cases are `shape_text_stress`, `labelled_workflow_native`, `nested_architecture_native` and `mixed_shapes_ports_native`. D2's normal `Graph.SetDimensions` preparation must run before TALA layout; supplying Lines-sized boxes alone would bypass D2's native fitting.

Keep Lines, TALA automatic and TALA explicitly orthogonal as separate conditions. Preserve curves, outlines, attachments and markers. Document engine-specific spacing, refinement and port policies.

Use both views:

- **Common style:** the viewer preserves captured positions, route shapes and attachments, while normalizing colors, strokes, fonts and paint order. Font fallback, text fitting and label masks can differ from native output. Use this reconstruction for structural comparison, not proof of glyph, marker or occlusion defects.
- **Native proof:** inspect each engine's actual output for font metrics, arrowhead offsets, rounded corners, clipping and label masks. Native evidence decides these aspects of the rating.

Inspect equal-font-scale details for text and docking, and equal-viewport diagrams for structure and footprint. Independent thumbnail fitting can conceal excessive footprint by shrinking text.

## Current automated diagnostics and their limits

The [measurement script](measure.py) reports geometric diagnostics. The capture and its metadata identify what was supplied and what was derived. A record marked `rated` means geometry was available for measurement; it is not evidence of a completed human rating.

| Current diagnostic | Interpretation and limit |
| --- | --- |
| Proper crossings, contacts and shared route pairs | Distinct geometric events. Shared segments and endpoint contacts are not interchangeable with crossings. Common endpoints are recorded separately. |
| Polyline bends and curved-edge count | Bends concern polyline geometry; cubic control points are not bends. |
| Route stretch | Rendered shaft length relative to endpoint distance, excluding self-loops from this ratio. Shorter is not automatically clearer. |
| Node-and-route bounds | Bounds of outlines and shafts alone; exclude external labels and marker extent. Do not present these as the complete diagram footprint. |
| Content bounds | Include available label, ink and marker extents. Report coverage and stroke handling; missing geometry prevents a claim of complete painted bounds. |
| Aligned-leaf fraction | Incidental center alignment is not proof of meaningful structure or symmetry. |
| Leaf bounding-box overlaps | Conservative candidates, not proof that two nonrectangular shapes intersect. |
| Foreign-leaf route hits | Routes crossing unrelated leaf interiors, with endpoint and containment exemptions. This does not certify every container-boundary interaction. |
| Exported-port residuals and separation | Captured logical attachments compared with actual outlines; distinct from painted arrow tips. |
| Painted-marker-tip residuals | Actual captured marker tips compared with outlines, with separate coverage and failures. A correct exported port does not establish visible contact. |
| Label-box containment and collisions | Allocated or reserved rectangles unless explicitly identified as glyph ink. These are warnings to inspect, not automatic proof of painted-text overlap. |
| Glyph bounding-box containment | Conservative line/run envelopes from font outlines, not device-raster ink or exact glyph silhouettes. Report font, scale and coverage; confirm protrusion in native output. |
| Filled-triangle marker diagnostics | Partial intrusion and overlap checks for captured triangle geometry. Vertex-based intrusion checks can miss intersections; they do not certify all marker/stroke interactions. |

Curves are adaptively flattened with a tolerance of 0.2 drawing units. The attachment warning threshold is `max(1, stroke_width / 2 + 0.2)`, using the attached node's border width. This is an engineering tolerance, not a perceptual threshold. Preserve settings with results. Geometric crossing counts need not equal visible crossings after strokes and masks.

Publish coverage alongside conditional diagnostics: expected and supplied attachments, markers, labels and ink runs. A zero means no detected issue in the covered geometry, not necessarily no defect. Missing geometry must be unavailable or explicitly partial, never silently zero. Restrict marker conclusions to supported filled triangles; open, hollow or other markers require different handling.

Crossing-angle analysis, formal stress, graph-aware symmetry, complete painted-ink collision testing, user performance and edit stability remain separate work. Claim additional measurements only when their implementation and output are present.

## Connection points on shapes

For each edge, first verify the intended source and target. Then compare its visible attachment with the correct shape outline. A rectangle, ellipse, diamond, hexagon and stadium have different interiors; a point on a bounding-box side need not touch the visible shape.

Boundary residual is the minimum distance to the outline. Report exported-port and painted-marker-tip residuals separately: marker placement and clipping can separate them. Never substitute an arrow-shortened shaft endpoint for either. Inspect visible gaps and unintended penetration. Internal routing pins can intentionally lie inside objects before clipping.[^pins] Orthogonal routing research separates valid object avoidance from length and bend preferences.[^routing]

A connector from a descendant can legitimately approach an ancestor container's border from inside. Exempt that marker body from owner-interior intrusion warnings; still inspect its tip, label interference and relationship clarity.

Check port identity, declared side or direction, separation, coincident attachments, arrowhead overlap and route crossings immediately outside the node. Distinguish intentional shared buses from accidental merging. Port constraints can fix sides, ordering, ratios or exact positions, and their choice affects crossing minimization.[^ports]

Do not require perpendicular incidence on every outline. An axis-aligned connector can legitimately meet a diamond's slanted side obliquely. Do not require equally spaced ports when semantic port order or intentional bundling takes precedence. Report crowding and show the affected attachment; judge whether individual relationships remain traceable.

## Text placement relative to shapes and edges

Declare whether a label belongs inside a shape, in a container header, or outside it. External text is not an interior-fit failure. Established renderers distinguish shape extent from label extent and may deliberately allow a label larger than its shape while routing edges to the shape.[^graphviz]

For internal labels, inspect each rendered line against the actual interior and declared anchor. Preserve font, size, baseline, transforms and wrapping. Reserved rectangles and conservative glyph bounding boxes are different evidence; neither is an exact painted silhouette. A protruding corner requires native confirmation. Container headers require their own region, not centering within the entire container.

Check missing or clipped characters, cramped padding, label–label collisions, contact with borders, and interference from unrelated edges or arrowheads. For edge labels, confirm that ownership and direction are unambiguous. An intentional on-edge label may interrupt its own shaft. A 48-person study supports some on-edge directional-label designs, but does not establish that every on-edge or multiline label is superior.[^labels]

Include long labels, multiple lines, tall text blocks, mixed scripts and descenders. Test a multiline diamond and tall stadium alongside rectangles, ellipses and hexagons. Confirm suspected sizing defects against native ink and outline evidence, then identify the affected lines in the assessment.

## Defect-first visual review

Review every successful capture before aggregating scores. Confirm element completeness, then inspect shape contacts and text, then trace representative routes, then assess overall organization. Record the case, engine, affected element IDs, severity and a reproducible crop or full image.

Classify a wrong endpoint, false-looking connection, missing text or unreadable overlap as a **blocking defect** when it prevents reliable interpretation. Record significant ambiguity as **major**, and cosmetic inconsistency as **minor**. Numerical warnings become confirmed defects only after checking their geometry and rendering context. Keep failures and unverified warnings separate.

The current audit is assistant-led. Hiding engine names in a gallery with fixed panel positions is not blinding. Record judgments and supporting examples, and revisit discrepancies between metrics and appearance. A randomized participant comparison is proposed below; it has not been performed.

## Anchored visual ratings: 1–5

These are provisional reviewer judgments, not probabilities of comprehension or calibrated measurements. Rate each category independently. Use **2** between the anchors for 1 and 3, and **4** between 3 and 5; explain the specific limitation that prevents the higher grade.

| Category | 1 — seriously impaired | 3 — usable with noticeable weaknesses | 5 — consistently clear |
| --- | --- | --- | --- |
| Connection clarity, including ports | Attachments or arrowheads imply wrong or indistinguishable relationships | Endpoints are identifiable, but crowding or shared runs need deliberate tracing | Shape contacts, ports and arrow direction remain distinct throughout the case |
| Text and labels | Missing, clipped or overlapping text prevents interpretation; ownership is unclear | Text is readable, with some cramped fit, inconsistent placement or avoidable ambiguity | Text fits its intended region, has comfortable clearance and unambiguous ownership |
| Structure and flow | Arrangement obscures the main sequence, groups or hierarchy | Main structure is apparent, with distracting reversals or weak grouping | Sequence, branches, containment and hierarchy are readily apparent |
| Routing continuity | Avoidable detours, turns or ambiguous crossings repeatedly interrupt tracing | Routes can be followed, but several require extra search | Routes are easy to follow with clear continuations and well-resolved interactions |
| Balance and alignment | Crowding or empty space fragments the drawing without structural purpose | Reasonably balanced, with uneven spacing or distracting misalignment | Alignment and whitespace reinforce meaningful groups at a useful viewing size |

A grade of 5 does not mean mathematically optimal or universally preferred. Dense graphs may contain unavoidable crossings. Explain why a remaining interaction is manageable rather than demanding zero crossings at any cost.

Publish profiles and defects together, with text/labels **N/A** for the 13 controlled cases and all five grades for the four native-font cases. An optional unweighted median must identify included categories, retain missing grades and stay separate by track. It cannot erase blocking defects or replace the profile. Grades are neither percentage improvements in beauty nor deductions from engine objectives.

## Recommended later human evaluation

Pilot with intended readers of varied familiarity. Predeclare corpus, tasks, exclusions and analysis. Base a later study's sample size on required precision and pilot variability, not a universal minimum.

For preference, randomize left/right positions of same-graph pairs and hide engine names. Ask separately about visual appeal and traceability; allow ties and collect reasons. Do not identify the reference.

For performance, show one version of a given graph to each participant and balance versions across participants to reduce learning. Include training examples outside the test set. Ask users to identify an edge's destination shape, match a label to its edge, count distinct incoming connections, follow a decision branch, and find a dependency path. Include both local docking/text tasks and whole-diagram tasks.

Record correctness, elapsed time and abandonment. Report successful-trial times alongside errors and timeouts; quick incorrect answers are not improved readability. Analyze paired or repeated observations appropriately, accounting for participant and graph. Report uncertainty and disclose exploratory comparisons. Reviewer ratings remain separate from participant preferences and task results.

Evaluate edit stability later with controlled changes such as adding one node, changing a label or inserting one edge. Track unchanged node IDs, displacement, ordering changes and rerouting. Keep the reading direction fixed. Stability helped orientation tasks in one experiment but did not significantly improve time or errors in a related memorability experiment, so it requires its own task and evidence.[^stability]

## Reporting and prioritization

Within each comparison track, report failures, defects, geometry, profiles and native examples by graph family: chains, trees, layers, fan-in/out, cycles, parallel/self-loop cases, nesting and shape/text stress. Numerous easy graphs must not hide crowded-endpoint failures.

Prioritize confirmed semantic and legibility defects, then recurring weaknesses. Retain inputs, captures, settings and reviewer notes for reproducible comparison. Improvements in these examples do not establish benefits for all diagrams or users.

## Primary references

[^purchase97]: Helen C. Purchase, “Which aesthetic has the greatest effect on human understanding?” (1997). [DOI and abstract](https://doi.org/10.1007/3-540-63938-1_67).

[^ware02]: Colin Ware, Helen Purchase, Linda Colpoys and Matthew McGill, “Cognitive Measurements of Graph Aesthetics” (2002). [DOI](https://doi.org/10.1057/palgrave.ivs.9500013), [full paper](https://www.cs.kent.edu/~jmaletic/cs63903/papers/Ware02.pdf).

[^huang14]: Weidong Huang, Peter Eades and Seok-Hee Hong, “Larger crossing angles make graphs easier to read” (2014). [DOI and study abstract](https://doi.org/10.1016/j.jvlc.2014.03.001).

[^uml02]: Helen Purchase, Jo-Anne Allder and David Carrington, “Graph Layout Aesthetics in UML Diagrams: User Preferences” (2002). [DOI](https://doi.org/10.7155/jgaa.00054), [full paper](https://jgaa.info/index.php/jgaa/article/download/paper54/2911).

[^sketch10]: Helen C. Purchase, Beryl Plimmer, Rosemary Baker and Christopher Pilcher, “Graph Drawing Aesthetics in User-Sketched Graph Layouts” (2010). [Author-hosted paper](https://www.cs.auckland.ac.nz/~beryl/publications/AUIC%202010%20Graph%20drawing%20aesthetics.pdf).

[^stress25]: Gavin J. Mooney, Jacob Miller, Michael Wybrow, Stephen Kobourov and Helen C. Purchase, “Stress in Graph Drawings: Perception, Preference, and Performance” (2025). [DOI, open text and supplements](https://doi.org/10.4230/LIPIcs.GD.2025.38).

[^labels]: Christoph Daniel Schulze, Nis Wechselberg and Reinhard von Hanxleden, “Edge Label Placement in Layered Graph Drawing” (2018). [Full paper](https://rtsys.informatik.uni-kiel.de/~biblio/downloads/papers/diagrams18cds.pdf), [expanded report](https://rtsys.informatik.uni-kiel.de/~biblio/downloads/papers/report-1802.pdf).

[^routing]: Michael Wybrow, Kim Marriott and Peter J. Stuckey, “Orthogonal Connector Routing” (GD 2009; proceedings 2010). [DOI](https://doi.org/10.1007/978-3-642-11805-0_22), [author-hosted paper](https://www.csse.monash.edu.au/~mwybrow/papers/wybrow-gd-2009.pdf). Algorithmic objective and validity constraints, not human validation of weights.

[^ports]: Christoph Daniel Schulze, Miro Spönemann and Reinhard von Hanxleden, “Drawing Layered Graphs with Port Constraints” (2014). [DOI](https://doi.org/10.1016/j.jvlc.2013.11.005), [author-hosted paper](https://rtsys.informatik.uni-kiel.de/~biblio/downloads/papers/jvlc13.pdf). Algorithmic treatment of rectangular ports.

[^pins]: Adaptagrams/libavoid, [official ShapeConnectionPin documentation](https://www.adaptagrams.org/documentation/classAvoid_1_1ShapeConnectionPin.html). Implementation semantics, not a perceptual study.

[^graphviz]: Graphviz, [node shapes](https://graphviz.org/doc/info/shapes.html), [fixedsize](https://graphviz.org/docs/attrs/fixedsize/) and [headclip](https://graphviz.org/docs/attrs/headclip/). Official shape, label and clipping contracts.

[^stability]: Daniel Archambault and Helen C. Purchase, “Mental Map Preservation Helps User Orientation in Dynamic Graphs” (GD 2012; proceedings 2013), [DOI](https://doi.org/10.1007/978-3-642-36763-2_42); and “The Mental Map and Memorability in Dynamic Graphs” (2012), [institutional abstract](https://eprints.gla.ac.uk/66915/).

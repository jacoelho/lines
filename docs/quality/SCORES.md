# Diagram quality regression

**PASS: 17/17 cases.**

Ratings are reviewed judgments on a 1–5 scale: connections / text / structure / routing / balance.
N/A text means controlled label reservations, not native typography. A changed image has no current rating until reviewed.
TALA profiles are frozen reference observations, not a CI target or a new reference run.

| Diagram | Status | Current Lines C/T/S/R/B | Reviewed baseline | TALA auto | TALA orthogonal |
| --- | --- | --- | --- | --- | --- |
| chain_8 | PASS | 5/N/A/5/5/5 | 5/N/A/5/5/5 | 5/N/A/5/5/5 | 5/N/A/5/5/5 |
| diamond_4 | PASS | 5/N/A/4/4/3 | 5/N/A/4/4/3 | 5/N/A/5/5/5 | 4/N/A/4/4/3 |
| tree_15 | PASS | 5/N/A/4/4/3 | 5/N/A/4/4/3 | 5/N/A/5/5/5 | 5/N/A/5/5/5 |
| fan_in_9 | PASS | 5/N/A/4/3/3 | 5/N/A/4/3/3 | 5/N/A/5/4/4 | 4/N/A/5/4/5 |
| fan_out_9 | PASS | 5/N/A/4/3/3 | 5/N/A/4/3/3 | 5/N/A/5/4/4 | 5/N/A/5/5/5 |
| layered_12 | PASS | 4/N/A/5/3/4 | 4/N/A/5/3/4 | 4/N/A/4/3/3 | 5/N/A/2/4/2 |
| cycle_8_free | PASS | 5/N/A/5/5/5 | 5/N/A/5/5/5 | 5/N/A/5/5/5 | 5/N/A/5/5/5 |
| parallel_loop | PASS | 4/N/A/5/4/4 | 4/N/A/5/4/4 | 5/N/A/5/4/4 | 5/N/A/3/4/2 |
| network_20_down | PASS | 2/N/A/3/2/2 | 2/N/A/3/2/2 | 1/N/A/4/2/3 | 3/N/A/3/3/2 |
| network_20_free | PASS | 2/N/A/4/2/4 | 2/N/A/4/2/4 | 3/N/A/3/3/2 | 3/N/A/3/3/2 |
| labelled_workflow | PASS | 4/N/A/4/4/3 | 4/N/A/4/4/3 | 4/N/A/5/4/4 | 4/N/A/4/4/3 |
| nested_architecture | PASS | 4/N/A/4/4/3 | 4/N/A/4/4/3 | 4/N/A/4/4/3 | 4/N/A/4/4/3 |
| mixed_shapes_ports | PASS | 4/N/A/4/4/3 | 4/N/A/4/4/3 | 3/N/A/4/3/4 | 3/N/A/4/3/4 |
| shape_text_stress | PASS | 4/2/4/4/3 | 4/2/4/4/3 | 5/5/5/4/4 | 4/5/2/3/2 |
| labelled_workflow_native | PASS | 4/5/4/4/3 | 4/5/4/4/3 | 5/5/5/4/4 | 5/5/4/4/3 |
| nested_architecture_native | PASS | 4/3/4/4/3 | 4/3/4/4/3 | 2/3/4/2/3 | 2/3/4/2/3 |
| mixed_shapes_ports_native | PASS | 4/5/4/4/3 | 4/5/4/4/3 | 3/5/4/3/4 | 3/5/4/3/4 |

## Measured defect rates

Each cell is count / opportunities (per 100). Crossing counts are events, so their rate may exceed 100; other rates are diagnostic, not beauty percentages.

| Diagram | Attachment errors | Text runs outside | Arrow overlaps | Crossings |
| --- | --- | --- | --- | --- |
| chain_8 | 0/14 (0.00) | 0/8 (0.00) | 0/21 (0.00) | 0/21 (0.00) |
| diamond_4 | 0/8 (0.00) | 0/4 (0.00) | 0/6 (0.00) | 0/6 (0.00) |
| tree_15 | 0/28 (0.00) | 0/15 (0.00) | 0/91 (0.00) | 0/91 (0.00) |
| fan_in_9 | 0/16 (0.00) | 0/9 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| fan_out_9 | 0/16 (0.00) | 0/9 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| layered_12 | 0/32 (0.00) | 0/12 (0.00) | 0/120 (0.00) | 5/120 (4.17) |
| cycle_8_free | 0/16 (0.00) | 0/8 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| parallel_loop | 0/16 (0.00) | 0/4 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| network_20_down | 0/100 (0.00) | 0/20 (0.00) | 5/1225 (0.41) | 43/1225 (3.51) |
| network_20_free | 0/100 (0.00) | 0/20 (0.00) | 5/1225 (0.41) | 30/1225 (2.45) |
| labelled_workflow | 0/16 (0.00) | 0/7 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| nested_architecture | 0/12 (0.00) | 0/7 (0.00) | 0/15 (0.00) | 0/15 (0.00) |
| mixed_shapes_ports | 0/18 (0.00) | 0/7 (0.00) | 0/45 (0.00) | 0/36 (0.00) |
| shape_text_stress | 0/12 (0.00) | 2/26 (7.69) | 0/15 (0.00) | 0/15 (0.00) |
| labelled_workflow_native | 0/16 (0.00) | 0/7 (0.00) | 0/28 (0.00) | 0/28 (0.00) |
| nested_architecture_native | 0/12 (0.00) | 0/7 (0.00) | 0/15 (0.00) | 0/15 (0.00) |
| mixed_shapes_ports_native | 0/18 (0.00) | 0/7 (0.00) | 0/45 (0.00) | 0/36 (0.00) |

## Failures and changes

All measured values and reviewed evidence match the baseline.

Known baseline defects remain visible. Passing means no detected regression in this corpus, not a claim that every drawing is defect-free.

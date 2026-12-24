"""Adversarial quality-gate tests, independent of the recorded study corpus.

Small captures exercise the real geometry measurement. PNG fixtures exercise
artifact validation and evidence binding; no renderer or third-party package is
needed. Every generated artifact is confined to a TemporaryDirectory.
"""

import contextlib
import copy
import io
import json
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
from types import SimpleNamespace
import unittest
import zlib

import measure
import regression


def point(x, y):
    return {"x": x, "y": y}


def path(points, closed=False):
    commands = [{"verb": "M", "points": [point(*points[0])]}]
    commands.extend({"verb": "L", "points": [point(*p)]} for p in points[1:])
    if closed:
        commands.append({"verb": "Z"})
    return commands


def outline(node, diamond=False):
    x, y, w, h = (node[k] for k in ("x", "y", "width", "height"))
    if diamond:
        vertices = [(x + w / 2, y), (x + w, y + h / 2),
                    (x + w / 2, y + h), (x, y + h / 2)]
    else:
        vertices = [(x, y), (x + w, y), (x + w, y + h), (x, y + h)]
    node["outline"] = path(vertices, closed=True)
    node["boundary_points"] = [point(*p) for p in vertices + vertices[:1]]


def text(owner, box, font_size):
    owner["label_box"] = dict(box)
    owner["label_boxes"] = [{"text": owner["label"], "kind": "label",
                             "placement_kind": "inside_center", "box": dict(box)}]
    width = len(owner["label"]) * (8 if font_size == 14 else 6)
    x = box["x"] + (box["width"] - width) / 2
    baseline = box["y"] + box["height"] / 2 + 4
    owner["text_runs"] = [{
        "text": owner["label"], "x": x, "baseline": baseline, "width": width,
        "font_size": font_size, "font_family": "Go", "font_weight": "normal",
        "font_style": "normal", "anchor": "start", "anchor_x": x,
        "ink_box": {"x": x, "y": baseline - 10, "width": width, "height": 10},
    }]


def node(ident, x, y, native):
    result = {
        "id": ident, "parent": "", "label": ident.upper(), "shape": "rectangle",
        "native_shape": "rectangle", "is_container": False,
        "x": x, "y": y, "width": 100, "height": 60,
        "stroke_width": 1.5, "border_radius": 0, "label_position": "inside_center",
    }
    outline(result)
    w, h = (8, 20) if native else (80, 40)
    text(result, {"x": x + (100 - w) / 2, "y": y + (60 - h) / 2,
                  "width": w, "height": h}, 14)
    return result


def triangle(tip, inward=False):
    x, y = tip["x"], tip["y"]
    base = x + 8 if inward else x - 8
    return {
        "kind": "triangle", "native_kind": "lines.ArrowMarker", "tip": dict(tip),
        "width": 8, "height": 8,
        "bounds": {"x": min(x, base), "y": y - 4, "width": 8, "height": 8},
        "marks": [{"path": path([(x, y), (base, y - 4), (base, y + 4)], closed=True),
                   "filled": True, "stroked": False, "stroke_width": 0}],
    }


def edge(ident, source, target, y):
    tail, head = point(100, y), point(200, y)
    result = {
        "id": ident, "from": source, "to": target, "label": "go",
        "points": [tail, head], "is_curve": False,
        "tail_attachment": dict(tail), "head_attachment": dict(head),
        "render_path": path([(100, y), (192, y)]), "stroke_width": 1.5,
        "tail_marker": {"kind": "none", "native_kind": "none", "tip": dict(tail),
                        "width": 0, "height": 0},
        "head_marker": triangle(head), "label_position": "route_label",
    }
    text(result, {"x": 143, "y": y - 24, "width": 14, "height": 16}, 12)
    return result


def capture(name, native=True):
    nodes = [node("a", 0, 0, native), node("b", 200, 0, native),
             node("c", 0, 140, native), node("d", 200, 140, native)]
    edges = [edge("e0", "a", "b", 30), edge("e1", "c", "d", 170)]
    inputs = [{k: n[k] for k in ("id", "parent", "label", "shape", "is_container")}
              | {"label_width": 8 if native else 80, "label_height": 20 if native else 40,
                 "initial_width": 100, "initial_height": 60}
              for n in nodes]
    input_edges = [{k: e[k] for k in ("id", "from", "to", "label")}
                   | {"tail": "none", "head": "triangle", "label_width": 14, "label_height": 16}
                   for e in edges]
    return {
        "schema_version": 1, "case": name, "engine": "lines", "direction": "right",
        "seeds": [1, 2, 3], "status": "ok", "error": "", "nodes": nodes,
        "edges": edges, "warnings": [], "notes": [],
        "input": {"name": name, "direction": "right", "native_metrics": native,
                  "nodes": inputs, "edges": input_edges, "notes": []},
        "metadata": {
            "lines_revision": "synthetic-before", "d2_revision": "frozen-reference",
            "go": "go-test", "goarch": "arch-test", "gomaxprocs": 1, "node_font_size": 14, "edge_font_size": 12,
            "boundary_error": 0.2,
            "sizing_mode": "native_engine_sizing" if native else "controlled_common_boxes",
            "text_metric_mode": "native" if native else "controlled",
            "native_image": f"native/lines__{name}.png",
        },
    }


def png_chunk(kind, payload):
    return (struct.pack(">I", len(payload)) + kind + payload
            + struct.pack(">I", zlib.crc32(kind + payload)))


def png(colour=(230, 235, 240, 255), *, row_filter=0, extra_pixels=b""):
    """A complete 4x3 RGBA PNG with independently constructed chunks and CRCs."""
    header = struct.pack(">IIBBBBB", 4, 3, 8, 6, 0, 0, 0)
    pixels = (bytes([row_filter]) + bytes(colour) * 4) * 3 + extra_pixels
    return (b"\x89PNG\r\n\x1a\n" + png_chunk(b"IHDR", header)
            + png_chunk(b"IDAT", zlib.compress(pixels)) + png_chunk(b"IEND", b""))


def move_text(owner, dx=0, dy=0):
    for box in [owner["label_box"], *(label["box"] for label in owner["label_boxes"])]:
        box["x"] += dx
        box["y"] += dy
    for run in owner["text_runs"]:
        run["x"] += dx
        run["anchor_x"] += dx
        run["baseline"] += dy
        run["ink_box"]["x"] += dx
        run["ink_box"]["y"] += dy


def crossing_route(record):
    e = record["edges"][1]
    points = [(100, 170), (140, 170), (140, 0), (180, 0), (180, 170), (200, 170)]
    e["points"] = [point(*p) for p in points]
    e["render_path"] = path(points[:-1] + [(192, 170)])


def expand_native_node(record):
    """A legitimate sizing change: preserve the left docking border, grow right."""
    n = record["nodes"][1]
    n["width"] = 160
    outline(n)
    move_text(n, dx=30)
    record["input"]["nodes"][1]["initial_width"] = 160


class RegressionTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.artifacts = self.root / "current"
        self.baseline_root = self.root / "baseline"
        self.records = [capture("controlled", native=False), capture("native")]
        self.baseline = self.install_baseline(self.records)

    def install_baseline(self, records):
        first = records[0]
        baseline = {
            "schema_version": regression.SCHEMA_VERSION, "engine": "lines",
            "measurement_sha256": regression.measurement_digest(),
            "hard_metrics": list(regression.HARD_METRICS),
            "categories": list(regression.CATEGORIES), "reference_revision": "frozen-reference",
            "profile": {key: first["metadata"][key] for key in regression.PROFILE_KEYS} | {"seeds": first["seeds"]},
            "cases": [],
        }
        for record in records:
            regression.validate_capture(record)
            image = self.artifacts / record["metadata"]["native_image"]
            image.parent.mkdir(parents=True, exist_ok=True)
            image.write_bytes(png())
            _, image_hash = regression.native_image(record, self.artifacts)
            ratings = {k: 4 for k in regression.CATEGORIES}
            if not record["input"]["native_metrics"]:
                ratings["text"] = None
            review = {"reviewer": "Synthetic fixture reviewer", "reviewed_at": "2026-12-24",
                      "reason": "Initial synthetic fixture review."}
            reference = {engine: {"ratings": dict(ratings), "reason": "Frozen fixture reference.",
                                  "rating_kind": "test_fixture"}
                         for engine in ("tala", "tala_orthogonal")}
            row = regression.make_case(record, regression.compact_metrics(record), ratings,
                                       review, image_hash, reference)
            baseline["cases"].append(row)
            golden = self.baseline_root / row["native_image"]
            golden.parent.mkdir(parents=True, exist_ok=True)
            golden.write_bytes(image.read_bytes())
        regression.save_json(self.baseline_root / "baseline.json", baseline)
        return baseline

    def evaluate(self, records=None, baseline=None, baseline_root=None):
        return regression.evaluate(baseline or self.baseline,
                                   self.records if records is None else records,
                                   self.artifacts, baseline_root or self.baseline_root)

    def assert_case_failure(self, report, message, case="native"):
        self.assertFalse(report["passed"])
        row = next(r for r in report["cases"] if r["case"] == case)
        self.assertFalse(row["passed"])
        self.assertIn(message, "\n".join(regression.problems(row)))
        return row

    def update_args(self, records, reviews=None):
        captures = self.root / "candidate.json"
        review_file = self.root / "reviews.json"
        regression.save_json(captures, records)
        if reviews is None:
            reviews = [{"case": "native", "ratings": dict(self.baseline["cases"][1]["ratings"]),
                        "reviewer": "Explicit test reviewer", "reviewed_at": "2026-12-24",
                        "reason": "Reviewed increased shape space and unchanged connections."}]
        regression.save_json(review_file, reviews)
        return SimpleNamespace(baseline=self.baseline_root / "baseline.json", captures=captures,
                               artifacts=self.artifacts, review_file=review_file,
                               output=self.root / "proposed" / "baseline.json")

    def reviewed(self, records, reviews=None):
        args = self.update_args(records, reviews)
        with contextlib.redirect_stdout(io.StringIO()):
            regression.reviewed_update(args)
        return regression.load_json(args.output), args.output.parent

    def test_unchanged_real_geometry_passes_with_current_ratings(self):
        report = self.evaluate()
        self.assertTrue(report["passed"], report)
        self.assertEqual(report["passed_cases"], 2)
        self.assertIsNone(report["cases"][0]["current_ratings"]["text"])
        for row in report["cases"]:
            self.assertTrue(row["review_current"])
            self.assertEqual(row["metrics"]["proper_crossings"], 0)
            self.assertEqual(row["metrics"]["marker_intrusions"], 0)
            self.assertEqual(row["rates"]["attachment_outside_tolerance"]["denominator"], 4)

    def test_analytical_measurement_contracts(self):
        square = [(0, 0), (10, 0), (10, 10), (0, 10), (0, 0)]
        self.assertTrue(measure.inside((5, 5), square))
        self.assertFalse(measure.inside((12, 5), square))
        self.assertTrue(measure.inside((0, 5), square))
        self.assertFalse(measure.inside((0, 5), square, strict=True))
        self.assertTrue(measure.route_hits_polygon([(-5, 5), (15, 5)], square))
        self.assertFalse(measure.route_hits_polygon([(-5, 0), (15, 0)], square))
        self.assertFalse(measure.route_hits_polygon([(-5, -1), (15, -1)], square))
        self.assertEqual(measure.route_meetings([(-5, 0), (5, 0)], [(0, -5), (0, 5)])[0], [(0., 0.)])
        self.assertEqual(len(measure.route_meetings([(-5, 0), (0, 0), (5, 0)], [(0, -5), (0, 5)])[0]), 1)
        self.assertFalse(measure.route_meetings([(-5, 0), (0, 0)], [(0, 0), (0, 5)])[0])
        self.assertFalse(measure.route_meetings([(-5, 0), (0, 0), (-5, 5)], [(0, -5), (0, 5)])[0])
        self.assertEqual(measure.overlap_length((0, 0), (10, 0), (5, 0), (20, 0)), 5)
        self.assertEqual(measure.overlap_length((0, 0), (10, 0), (5, 1), (20, 1)), 0)
        curve = measure.flatten_cubic((0, 0), (0, 10), (10, 10), (10, 0))
        self.assertEqual((curve[0], curve[-1]), ((0, 0), (10, 0)))
        self.assertAlmostEqual(max(p[1] for p in curve), 7.5, delta=measure.TOL)
        self.assertGreater(len(curve), 4)
        self.assertTrue(measure.polygons_overlap(square, [(9, 3), (15, 3), (15, 6), (9, 6), (9, 3)]))
        self.assertFalse(measure.polygons_overlap(square, [(10, 3), (15, 3), (15, 6), (10, 6), (10, 3)]))
        self.assertTrue(measure.polygons_overlap(square, square))

    def test_revision_and_artifact_path_changes_do_not_stale_review(self):
        records = copy.deepcopy(self.records)
        for r in records:
            r["metadata"].update(lines_revision="synthetic-after", lines_revision_source="build_vcs",
                                 build_vcs_revision="new-revision", build_vcs_modified=True,
                                 native_artifact="different/raw.json")
            old_path = self.artifacts / r["metadata"]["native_image"]
            new_path = self.artifacts / "relocated" / old_path.name
            new_path.parent.mkdir(parents=True, exist_ok=True)
            new_path.write_bytes(old_path.read_bytes())
            r["metadata"]["native_image"] = str(new_path.relative_to(self.artifacts))
        self.assertTrue(self.evaluate(records)["passed"])

    def test_equivalent_int_float_encodings_keep_evidence_current(self):
        records = copy.deepcopy(self.records)
        records[1]["nodes"][0]["width"] = 100.0
        records[1]["edges"][0]["points"][0]["x"] = 100.0
        self.assertTrue(self.evaluate(records)["passed"])

    def test_missing_record_fails_even_when_other_case_passes(self):
        report = self.evaluate(self.records[:1])
        self.assertEqual(report["passed_cases"], 1)
        self.assert_case_failure(report, "missing capture")

    def test_duplicate_case_cannot_replace_missing_case(self):
        with self.assertRaisesRegex(ValueError, "duplicate capture case"):
            self.evaluate([self.records[0], copy.deepcopy(self.records[0])])

    def test_unexpected_case_is_not_silently_ignored(self):
        report = self.evaluate(self.records + [capture("extra")])
        self.assertFalse(report["passed"])
        self.assertIn("unexpected case extra", "\n".join(report["errors"]))

    def test_duplicate_edge_ids_fail(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][1]["id"] = "e0"
        self.assert_case_failure(self.evaluate(records), "duplicate ID e0")

    def test_changed_label_in_both_input_and_output_is_not_a_new_baseline(self):
        records = copy.deepcopy(self.records)
        record = records[1]
        record["input"]["nodes"][0]["label"] = "Changed"
        record["nodes"][0]["label"] = "Changed"
        record["nodes"][0]["text_runs"][0]["text"] = "Changed"
        self.assert_case_failure(self.evaluate(records), "authored fixture/topology")

    def test_controlled_reservation_changes_are_rejected(self):
        records = copy.deepcopy(self.records)
        records[0]["input"]["nodes"][0]["label_width"] = 81
        self.assert_case_failure(self.evaluate(records), "controlled reservation changed", "controlled")

    def test_profile_and_seed_changes_are_rejected(self):
        for key in ("node_font_size", "boundary_error", "seeds"):
            with self.subTest(key=key):
                records = copy.deepcopy(self.records)
                if key == "seeds":
                    records[1]["seeds"] = [9]
                else:
                    records[1]["metadata"][key] += 1
                self.assert_case_failure(self.evaluate(records), "changed")

    def test_capture_of_another_processor_type_is_rejected(self):
        records = copy.deepcopy(self.records)
        records[1]["metadata"]["goarch"] = "other-arch"
        self.assert_case_failure(self.evaluate(records), "capture profile changed: goarch")

    def test_missing_attachment_cannot_reduce_coverage_denominator(self):
        records = copy.deepcopy(self.records)
        del records[1]["edges"][0]["head_attachment"]
        self.assert_case_failure(self.evaluate(records), "head attachment")

    def test_marker_drop_cannot_be_disguised_as_no_marker(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][0]["head_marker"] = {"kind": "none"}
        self.assert_case_failure(self.evaluate(records), "changed head marker")
        records[1]["input"]["edges"][0]["head"] = "none"
        self.assert_case_failure(self.evaluate(records), "authored fixture/topology")

    def test_invisible_marker_paint_is_incomplete_evidence(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][0]["head_marker"]["marks"][0]["filled"] = False
        self.assert_case_failure(self.evaluate(records), "marker fill")

    def test_invalid_marker_path_is_rejected(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][0]["head_marker"]["marks"][0]["path"][1]["points"] = []
        self.assert_case_failure(self.evaluate(records), "invalid path command")

    def test_missing_owner_ink_cannot_be_hidden_by_duplicate_other_run(self):
        records = copy.deepcopy(self.records)
        a, b = records[1]["nodes"][:2]
        del a["text_runs"][0]["ink_box"]
        b["text_runs"].append(copy.deepcopy(b["text_runs"][0]))
        measured_runs = sum(bool(run.get("ink_box")) for n in records[1]["nodes"] for run in n["text_runs"])
        self.assertEqual(measured_runs, len(records[1]["nodes"]))
        self.assert_case_failure(self.evaluate(records), "a text ink")

    def test_edge_text_coverage_is_required_independently_of_node_text(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][0]["text_runs"] = []
        self.assert_case_failure(self.evaluate(records), "e0: missing text runs")

    def test_nonblank_text_requires_nonzero_ink_extents(self):
        for dimension in ("width", "height"):
            with self.subTest(dimension=dimension):
                records = copy.deepcopy(self.records)
                records[1]["nodes"][0]["text_runs"][0]["ink_box"][dimension] = 0
                self.assert_case_failure(self.evaluate(records), "invalid/incomplete evidence")

    def test_two_coincident_points_do_not_count_as_a_visible_shaft(self):
        records = copy.deepcopy(self.records)
        records[1]["edges"][0]["render_path"] = path([(100, 30), (100, 30)])
        self.assert_case_failure(self.evaluate(records), "invalid/incomplete evidence")

    def test_repeated_boundary_points_do_not_count_as_a_shape(self):
        records = copy.deepcopy(self.records)
        records[1]["nodes"][0]["boundary_points"] = [point(0, 0) for _ in range(5)]
        self.assert_case_failure(self.evaluate(records), "invalid/incomplete evidence")

    def test_nonfinite_text_and_marker_geometry_fail_before_measurement(self):
        for value, field in [(float("nan"), "ink"), (float("inf"), "tip")]:
            with self.subTest(field=field):
                records = copy.deepcopy(self.records)
                if field == "ink":
                    records[1]["nodes"][0]["text_runs"][0]["ink_box"]["x"] = value
                else:
                    records[1]["edges"][0]["head_marker"]["tip"]["y"] = value
                self.assert_case_failure(self.evaluate(records), "non-finite")

    def test_json_duplicate_keys_and_overflow_are_rejected(self):
        for payload, message in [('{"case": "a", "case": "b"}', "duplicate JSON key"),
                                 ('{"value": NaN}', "non-finite"),
                                 ('{"value": 1e999}', "non-finite")]:
            with self.subTest(payload=payload):
                target = self.root / "invalid.json"
                target.write_text(payload)
                with self.assertRaisesRegex(ValueError, message):
                    regression.load_json(target)

    def test_actual_crossing_events_increase_and_rate_can_exceed_100(self):
        records = copy.deepcopy(self.records)
        crossing_route(records[1])
        row = self.assert_case_failure(self.evaluate(records), "proper_crossings: 0 -> 2")
        self.assertEqual(row["rates"]["proper_crossings"]["denominator"], 1)
        self.assertEqual(row["rates"]["proper_crossings"]["per_100"], 200)

    def test_marker_wing_intrusion_is_detected_with_a_correct_tip(self):
        records = copy.deepcopy(self.records)
        e = records[1]["edges"][0]
        e["head_marker"] = triangle(e["head_attachment"], inward=True)
        row = self.assert_case_failure(self.evaluate(records), "marker_intrusions: 0 -> 1")
        self.assertEqual(row["metrics"]["painted_marker_tip_outside_tolerance"], 0)
        self.assertEqual(row["metrics"]["attachment_outside_tolerance"], 0)

    def test_text_inside_box_but_outside_actual_diamond_fails(self):
        records = copy.deepcopy(self.records)
        n = records[1]["nodes"][0]
        n["shape"] = n["native_shape"] = "diamond"
        records[1]["input"]["nodes"][0]["shape"] = "diamond"
        outline(n, diamond=True)
        baseline = self.install_baseline(records)
        self.assertTrue(self.evaluate(records, baseline)["passed"])
        move_text(n, dx=5 - n["label_box"]["x"], dy=5 - n["label_box"]["y"])
        row = self.assert_case_failure(self.evaluate(records, baseline), "node_ink_boxes_outside: 0 -> 1")
        self.assertEqual(row["metrics"]["node_box_overlap_pairs"], 0)

    def test_same_counts_on_different_owners_still_require_review(self):
        original = copy.deepcopy(self.records)
        move_text(original[1]["nodes"][0], dy=-28)
        baseline = self.install_baseline(original)
        moved = copy.deepcopy(self.records)
        move_text(moved[1]["nodes"][1], dy=-28)
        self.assertEqual(regression.compact_metrics(original[1]), regression.compact_metrics(moved[1]))
        row = self.assert_case_failure(self.evaluate(moved, baseline), "visual ratings need a fresh review")
        self.assertFalse(row["review_current"])
        self.assertIsNone(row["current_ratings"])

    def test_changed_png_alone_invalidates_ratings(self):
        image = self.artifacts / self.records[1]["metadata"]["native_image"]
        image.write_bytes(png((100, 110, 120, 255)))
        row = self.assert_case_failure(self.evaluate(), "visual ratings need a fresh review")
        self.assertEqual(row["changes"], {})
        self.assertIsNone(row["current_ratings"])

    def test_missing_or_tampered_golden_evidence_fails(self):
        golden = self.baseline_root / self.baseline["cases"][1]["native_image"]
        golden.write_bytes(png((10, 20, 30, 255)))
        self.assert_case_failure(self.evaluate(), "golden image does not match")
        golden.unlink()
        self.assert_case_failure(self.evaluate(), "missing artifact")

    def test_corrupt_png_variants_are_not_reviewable_images(self):
        valid = png()
        bad_crc = bytearray(valid)
        bad_crc[29] ^= 1
        corrupt = {
            "signature_only": b"\x89PNG\r\n\x1a\n" + b"x" * 40,
            "truncated": valid[:-5], "crc": bytes(bad_crc),
            "trailing_data": valid + b"garbage", "row_filter": png(row_filter=5),
            "extra_pixels": png(extra_pixels=b"\x00"),
        }
        image = self.artifacts / self.records[1]["metadata"]["native_image"]
        for name, data in corrupt.items():
            with self.subTest(kind=name):
                image.write_bytes(data)
                self.assert_case_failure(self.evaluate(), "invalid/incomplete evidence")

    def test_native_artifact_cannot_escape_declared_root(self):
        records = copy.deepcopy(self.records)
        escaped = self.root / "outside.png"
        escaped.write_bytes(png())
        records[1]["metadata"]["native_image"] = "../outside.png"
        self.assert_case_failure(self.evaluate(records), "escapes its root")

    def test_zero_opportunity_rates_are_unavailable_not_clean_percentages(self):
        record = capture("one_node")
        record["nodes"] = record["nodes"][:1]
        record["input"]["nodes"] = record["input"]["nodes"][:1]
        record["edges"] = record["input"]["edges"] = []
        regression.validate_capture(record)
        rates = regression.rates(record, regression.compact_metrics(record))
        for key in ("proper_crossings", "marker_marker_overlap_pairs", "attachment_outside_tolerance"):
            self.assertEqual(rates[key]["denominator"], 0)
            self.assertIsNone(rates[key]["per_100"])

    def test_review_can_accept_native_fitting_growth_without_freezing_derived_input(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        before = self.baseline["cases"][1]
        self.assertEqual(regression.digest(regression.logical_input(records[1])), before["input_sha256"])
        row = self.assert_case_failure(self.evaluate(records), "visual ratings need a fresh review")
        self.assertGreater(row["metrics"]["content_area"], before["metrics"]["content_area"])
        updated, root = self.reviewed(records)
        self.assertTrue(self.evaluate(records, updated, root)["passed"])
        regression.validate_evolution(updated, self.baseline)
        self.assertEqual(updated["cases"][1]["history"][-1]["geometry_sha256"], before["geometry_sha256"])
        self.assertEqual(updated["cases"][1]["reference"], before["reference"])
        self.assertEqual((root / updated["cases"][0]["native_image"]).read_bytes(), png())

    def test_review_rejects_lower_ratings(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        args = self.update_args(records)
        reviews = regression.load_json(args.review_file)
        reviews[0]["ratings"]["connections"] = 3
        regression.save_json(args.review_file, reviews)
        with self.assertRaisesRegex(ValueError, "baseline lowers connections rating"):
            regression.reviewed_update(args)
        self.assertFalse(args.output.exists())

    def test_review_rejects_incomplete_provenance(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        for key in ("reviewer", "reviewed_at", "reason"):
            with self.subTest(key=key):
                args = self.update_args(records)
                reviews = regression.load_json(args.review_file)
                del reviews[0][key]
                regression.save_json(args.review_file, reviews)
                with self.assertRaisesRegex(ValueError, f"missing review {key}"):
                    regression.reviewed_update(args)
                self.assertFalse(args.output.exists())

    def test_review_rejects_new_defects_even_with_higher_ratings(self):
        records = copy.deepcopy(self.records)
        crossing_route(records[1])
        args = self.update_args(records)
        reviews = regression.load_json(args.review_file)
        reviews[0]["ratings"] = {k: 5 for k in regression.CATEGORIES}
        regression.save_json(args.review_file, reviews)
        with self.assertRaisesRegex(ValueError, "cannot accept regressions"):
            regression.reviewed_update(args)
        self.assertFalse(args.output.exists())

    def test_review_requires_exactly_changed_cases(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        for reviews in ([], [{"case": "controlled"}]):
            with self.subTest(reviews=reviews):
                args = self.update_args(records, reviews)
                with self.assertRaisesRegex(ValueError, "exactly the changed cases"):
                    regression.reviewed_update(args)

    def test_review_rejects_reused_reason_before_writing(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        args = self.update_args(records)
        reviews = regression.load_json(args.review_file)
        reviews[0]["reason"] = self.baseline["cases"][1]["review"]["reason"]
        regression.save_json(args.review_file, reviews)
        with self.assertRaisesRegex(ValueError, "new review reason"):
            regression.reviewed_update(args)
        self.assertFalse(args.output.exists())

    def test_improved_metric_ceiling_ratchets_down_after_review(self):
        original = copy.deepcopy(self.records)
        crossing_route(original[1])
        self.baseline = self.install_baseline(original)
        self.assertEqual(self.baseline["cases"][1]["metrics"]["proper_crossings"], 2)
        updated, root = self.reviewed(self.records)
        self.assertEqual(updated["cases"][1]["metrics"]["proper_crossings"], 0)
        self.assertTrue(self.evaluate(self.records, updated, root)["passed"])
        self.assert_case_failure(self.evaluate(original, updated, root), "proper_crossings: 0 -> 2")

    def test_previous_baseline_rejects_weakened_policy_or_removed_cases(self):
        mutations = [
            (lambda b: b["cases"].pop(), "removed case"),
            (lambda b: b["cases"][1]["metrics"].update(proper_crossings=1), "weakens proper_crossings"),
            (lambda b: b["cases"][1]["ratings"].update(text=3), "lowers text rating"),
            (lambda b: b["profile"].update(node_font_size=15), "capture profile changed"),
            (lambda b: b["cases"][1]["reference"]["tala"]["ratings"].update(text=1), "reference reviews changed"),
        ]
        for mutate, message in mutations:
            with self.subTest(message=message):
                changed = copy.deepcopy(self.baseline)
                mutate(changed)
                with self.assertRaisesRegex(ValueError, message):
                    regression.validate_evolution(changed, self.baseline)

    def test_measurement_or_toolchain_change_keeps_the_previous_limits(self):
        previous = copy.deepcopy(self.baseline)
        previous["measurement_sha256"] = "0" * 64
        previous["profile"]["go"] = "go1.0.0"
        regression.validate_evolution(self.baseline, previous)
        proposed = copy.deepcopy(self.baseline)
        proposed["cases"][0]["metrics"]["proper_crossings"] += 1
        with self.assertRaisesRegex(ValueError, "weakens proper_crossings"):
            regression.validate_evolution(proposed, previous)

    def test_baseline_of_other_measurement_code_is_rejected(self):
        self.baseline["measurement_sha256"] = "0" * 64
        with self.assertRaisesRegex(ValueError, "measurement implementation changed"):
            regression.evaluate(self.baseline, self.records, self.artifacts, self.baseline_root)

    def test_previous_baseline_requires_exact_prior_evidence_history(self):
        records = copy.deepcopy(self.records)
        expand_native_node(records[1])
        updated, _ = self.reviewed(records)
        updated["cases"][1]["history"][-1]["native_sha256"] = "0" * 64
        with self.assertRaisesRegex(ValueError, "prior review/evidence"):
            regression.validate_evolution(updated, self.baseline)

    def test_boolean_or_fractional_ratings_do_not_count_as_integer_grades(self):
        for value in (True, 3.5, 0, 6):
            with self.subTest(value=value):
                ratings = dict(self.baseline["cases"][1]["ratings"], text=value)
                with self.assertRaisesRegex(ValueError, "invalid text rating"):
                    regression.validate_ratings(ratings, "native_engine_sizing")
        ratings = dict(self.baseline["cases"][0]["ratings"], text=4)
        with self.assertRaisesRegex(ValueError, "must be null"):
            regression.validate_ratings(ratings, "controlled_common_boxes")

    def test_cli_previous_baseline_failure_is_nonzero_and_structured(self):
        weakened = copy.deepcopy(self.baseline)
        weakened["cases"][1]["metrics"]["proper_crossings"] = 1
        proposed = self.root / "weakened.json"
        captures = self.root / "captures.json"
        output = self.root / "result.json"
        regression.save_json(proposed, weakened)
        regression.save_json(captures, self.records)
        result = subprocess.run(
            [sys.executable, str(Path(regression.__file__)), "check", "--baseline", str(proposed),
             "--previous-baseline", str(self.baseline_root / "baseline.json"),
             "--captures", str(captures), "--artifacts", str(self.artifacts), "--output", str(output)],
            capture_output=True, text=True, timeout=10, check=False,
        )
        self.assertEqual(result.returncode, 1, result.stderr)
        report = regression.load_json(output)
        self.assertFalse(report["passed"])
        self.assertIn("weakens proper_crossings", "\n".join(report["errors"]))


if __name__ == "__main__":
    unittest.main()

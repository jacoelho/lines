#!/usr/bin/env python3
"""Check per-diagram quality and keep reviewed ratings attached to their evidence.

Only the Python standard library is required. Geometry is measured afresh; a
stored metrics file cannot stand in for the current capture. Ratings are visual
judgments, never a conversion from a defect count to a claimed beauty score.
"""

import argparse
import base64
import copy
from datetime import date
import hashlib
import html
import json
import math
from pathlib import Path
import re
import shutil
import struct
import sys
import zlib

import measure


SCHEMA_VERSION = 1
CATEGORIES = ("connections", "text", "structure", "routing", "balance")
HARD_METRICS = (
    "proper_crossings", "crossings_common_endpoint", "node_box_overlap_pairs",
    "edge_foreign_leaf_hits", "attachment_outside_tolerance",
    "node_label_boxes_outside", "label_label_overlap_pairs",
    "label_foreign_edge_hits", "label_foreign_node_hits", "node_ink_boxes_outside",
    "painted_marker_tip_outside_tolerance", "marker_intrusions",
    "marker_marker_overlap_pairs", "marker_label_overlap_pairs",
)
SOFT_METRICS = (
    "polyline_bends", "median_stretch", "content_width", "content_height",
    "content_area", "aligned_leaf_fraction", "duplicate_attachment_pairs",
    "shared_route_pairs", "unrelated_shared_route_pairs", "shared_route_pair_length",
    "max_attachment_residual", "max_painted_marker_tip_residual",
)
TRACKS = ("controlled_common_boxes", "native_engine_sizing")
NAME = re.compile(r"^[a-zA-Z0-9_-]+$")
SHA = re.compile(r"^[0-9a-f]{64}$")
PNG_SIGNATURE = b"\x89PNG\r\n\x1a\n"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def finite(value, path="capture"):
    if isinstance(value, float):
        require(math.isfinite(value), f"{path}: non-finite number")
    elif isinstance(value, dict):
        for key, item in value.items():
            finite(item, f"{path}.{key}")
    elif isinstance(value, list):
        for i, item in enumerate(value):
            finite(item, f"{path}[{i}]")


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, f"duplicate JSON key {key!r}")
        result[key] = value
    return result


def load_json(path):
    result = json.loads(Path(path).read_text(), object_pairs_hook=unique_object)
    finite(result, str(path))
    return result


def save_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    # Replace the complete file, so an interrupted writer cannot leave half a baseline.
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False) + "\n")
    temporary.replace(path)


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False,
                                     separators=(",", ":"), allow_nan=False).encode()).hexdigest()


def geometry_digest(record):
    # Do not strip small geometry changes: the exact native PNG must match too.
    # Normalize int/float encodings, but do not erase translation or paint order.
    def normalized(value):
        if isinstance(value, bool):
            return value
        if isinstance(value, (int, float)):
            return float(value)
        if isinstance(value, list):
            return [normalized(v) for v in value]
        if isinstance(value, dict):
            return {k: normalized(v) for k, v in value.items()}
        return value

    metadata = {k: v for k, v in record["metadata"].items() if k not in {
        "lines_revision", "lines_revision_source", "build_vcs_revision",
        "build_vcs_modified", "d2_revision", "d2_module", "go", "gomaxprocs",
        "native_artifact", "native_image", "sources",
        # These explain implementation, rather than specifying paint.
        "preparation", "label_geometry", "sizing_policy", "port_policy", "layout_mode",
    }}
    evidence = {k: record[k] for k in ("schema_version", "case", "engine", "direction",
                                      "seeds", "nodes", "edges", "warnings")}
    evidence["input"] = {k: v for k, v in record["input"].items() if k != "notes"}
    evidence["metadata"] = metadata
    return digest(normalized(evidence))


def logical_input(record):
    source = record["input"]
    # Native measured label dimensions and fitted initial boxes are derived
    # results: freezing them would prevent the shape-fitting fixes under study.
    node_keys = ("id", "parent", "label", "shape", "is_container", "direction")
    edge_keys = ("id", "from", "to", "label", "tail", "head")
    result = {
        "name": source["name"], "direction": source["direction"],
        "native_metrics": source["native_metrics"],
        "nodes": [{k: n.get(k, "") for k in node_keys} for n in source["nodes"]],
        "edges": [{k: e[k] for k in edge_keys} for e in source["edges"]],
    }
    if not source["native_metrics"]:
        result["controlled_label_metrics"] = {
            "nodes": [[n["id"], n["label_width"], n["label_height"]] for n in source["nodes"]],
            "edges": [[e["id"], e["label_width"], e["label_height"]] for e in source["edges"]],
        }
    return result


def indexed(items, label):
    require(isinstance(items, list), f"{label}: expected an array")
    result = {}
    for item in items:
        require(isinstance(item, dict), f"{label}: expected an object")
        ident = item.get("id")
        require(isinstance(ident, str) and ident, f"{label}: missing ID")
        require(ident not in result, f"{label}: duplicate ID {ident}")
        result[ident] = item
    return result


def numeric(value, label, positive=False):
    require(type(value) in (int, float) and math.isfinite(value), f"{label}: invalid number")
    require(value > 0 if positive else value >= 0, f"{label}: invalid extent")


def valid_point(value, label):
    require(isinstance(value, dict) and set(value) == {"x", "y"}, f"{label}: missing point")
    for axis in ("x", "y"):
        require(type(value[axis]) in (int, float) and math.isfinite(value[axis]),
                f"{label}.{axis}: invalid coordinate")


def valid_rect(value, label, positive=False):
    require(isinstance(value, dict), f"{label}: missing rectangle")
    valid_point({k: value.get(k) for k in ("x", "y")}, label)
    for dimension in ("width", "height"):
        numeric(value.get(dimension), f"{label}.{dimension}", positive)


def valid_path(commands, label):
    require(isinstance(commands, list) and commands and commands[0].get("verb") == "M",
            f"{label}: missing path")
    counts = {"M": 1, "L": 1, "Q": 2, "C": 3, "Z": 0}
    for command in commands:
        verb, points = command.get("verb"), command.get("points", [])
        require(verb in counts and isinstance(points, list) and len(points) == counts[verb],
                f"{label}: invalid path command")
        for p in points:
            valid_point(p, label)


def validate_text(owner):
    label = owner["label"]
    runs = owner.get("text_runs") or []
    if not label:
        require(not runs, f"{owner['id']}: unexpected painted text")
        return
    valid_rect(owner.get("label_box"), f"{owner['id']} label", positive=True)
    require(runs, f"{owner['id']}: missing text runs")
    painted = " ".join(run.get("text", "") for run in runs)
    require(" ".join(painted.split()) == " ".join(label.split()),
            f"{owner['id']}: missing, duplicated or changed painted text")
    for run in runs:
        valid_rect(run.get("ink_box"), f"{owner['id']} text ink",
                   positive=bool(run.get("text", "").strip()))
        numeric(run.get("font_size"), f"{owner['id']} font size", positive=True)
        require(run.get("font_family") and run.get("anchor"), f"{owner['id']}: missing font/anchor")
        for key in ("x", "baseline", "width", "anchor_x"):
            require(type(run.get(key)) in (int, float) and math.isfinite(run[key]),
                    f"{owner['id']}: invalid text {key}")


def validate_capture(record, engine="lines"):
    finite(record)
    require(record["schema_version"] == 1, "unsupported capture schema")
    require(record["engine"] == engine, f"unexpected engine {record['engine']}")
    require(NAME.fullmatch(record["case"]), "unsafe case name")
    require(record.get("status") == "ok" and not record.get("error"), "capture failed or timed out")
    require(record["case"] == record["input"]["name"], "fixture name mismatch")
    require(record["direction"] == record["input"]["direction"], "direction mismatch")
    require(record["metadata"]["sizing_mode"] in TRACKS, "unknown sizing track")
    require(record["input"]["native_metrics"] ==
            (record["metadata"]["sizing_mode"] == "native_engine_sizing"), "sizing track mismatch")
    nodes, edges = indexed(record["nodes"], "nodes"), indexed(record["edges"], "edges")
    inputs, input_edges = indexed(record["input"]["nodes"], "input nodes"), indexed(record["input"]["edges"], "input edges")
    require(nodes and set(nodes) == set(inputs), "missing, added or renamed nodes")
    require(set(edges) == set(input_edges), "missing, added or renamed edges")
    require(not set(nodes) & set(edges), "node and edge IDs must be disjoint")
    for ident, n in nodes.items():
        for key in ("label", "shape", "parent", "is_container"):
            require(n.get(key) == inputs[ident].get(key), f"{ident}: changed {key}")
        parent, seen = n["parent"], {ident}
        while parent:
            require(parent in nodes and parent not in seen, f"{ident}: invalid containment hierarchy")
            require(nodes[parent]["is_container"], f"{ident}: parent is not a container")
            seen.add(parent)
            parent = nodes[parent]["parent"]
        valid_rect(n, ident, positive=True)
        numeric(n.get("stroke_width"), f"{ident} stroke", positive=True)
        valid_path(n.get("outline"), f"{ident} outline")
        require(len(n.get("boundary_points", [])) >= 4, f"{ident}: missing boundary")
        for p in n["boundary_points"]:
            valid_point(p, f"{ident} boundary")
        require(abs(measure.polygon_area([measure.point(p) for p in n["boundary_points"]])) > measure.EPS,
                f"{ident}: empty shape boundary")
        validate_text(n)
    for ident, e in edges.items():
        original = input_edges[ident]
        for key in ("label", "from", "to"):
            require(e[key] == original[key], f"{ident}: changed {key}")
        require(e["from"] in nodes and e["to"] in nodes, f"{ident}: unknown endpoint")
        require(len(e["points"]) >= 2, f"{ident}: missing route")
        for p in e["points"]:
            valid_point(p, f"{ident} route")
        valid_path(e.get("render_path"), f"{ident} painted route")
        require(measure.length(measure.route(e)) > measure.EPS, f"{ident}: empty painted route")
        numeric(e.get("stroke_width"), f"{ident} stroke", positive=True)
        validate_text(e)
        for end in ("tail", "head"):
            valid_point(e.get(end + "_attachment"), f"{ident} {end} attachment")
            marker = e.get(end + "_marker", {})
            require(marker.get("kind") == original[end], f"{ident}: changed {end} marker")
            require(original[end] in ("none", "triangle"), f"{ident}: unsupported marker")
            if original[end] == "none":
                require(not marker.get("marks"), f"{ident}: unexpected {end} marker paint")
                continue
            valid_point(marker.get("tip"), f"{ident} {end} marker tip")
            valid_rect(marker.get("bounds"), f"{ident} {end} marker bounds", positive=True)
            require(isinstance(marker.get("marks"), list) and len(marker["marks"]) == 1,
                    f"{ident}: unsupported {end} marker marks")
            for mark in marker["marks"]:
                require(mark.get("filled") is True, f"{ident}: missing visible {end} marker fill")
                valid_path(mark.get("path"), f"{ident} {end} marker paint")
            polygons = measure.marker_polygons(marker)
            require(len(polygons) == 1 and abs(measure.polygon_area(polygons[0])) > measure.EPS,
                    f"{ident}: missing/unsupported {end} marker paint")
    return record


def capture_map(records):
    require(isinstance(records, list), "captures must be an array")
    result = {}
    for record in records:
        name = record.get("case")
        require(isinstance(name, str) and NAME.fullmatch(name), "invalid capture case name")
        require(name not in result, f"duplicate capture case {name}")
        result[name] = record
    return result


def safe_file(root, relative):
    root = Path(root).resolve()
    require(isinstance(relative, str) and relative, "missing artifact path")
    path = (root / relative).resolve()
    require(path.is_relative_to(root), "artifact path escapes its root")
    require(path.is_file(), f"missing artifact: {relative}")
    return path


def validate_png(data):
    """Validate native PNG evidence, including compressed scanlines, without Pillow."""
    require(data.startswith(PNG_SIGNATURE), "invalid native PNG signature")
    offset, header, compressed, ended, palette = 8, None, bytearray(), False, False
    while offset < len(data):
        require(offset + 12 <= len(data), "truncated PNG chunk")
        size, kind = struct.unpack(">I4s", data[offset:offset + 8])
        end = offset + 12 + size
        require(end <= len(data), "truncated PNG payload")
        payload = data[offset + 8:end - 4]
        crc = struct.unpack(">I", data[end - 4:end])[0]
        require(zlib.crc32(kind + payload) == crc, "PNG chunk CRC mismatch")
        if header is None:
            require(kind == b"IHDR" and size == 13, "missing PNG header")
            header = struct.unpack(">IIBBBBB", payload)
        elif kind == b"IHDR":
            raise ValueError("duplicate PNG header")
        if kind == b"IDAT":
            compressed.extend(payload)
        elif kind == b"PLTE":
            palette = bool(payload) and len(payload) % 3 == 0
        elif kind == b"IEND":
            require(size == 0 and end == len(data), "invalid PNG end")
            ended = True
        offset = end
    require(header is not None and ended and compressed, "incomplete PNG")
    width, height, depth, colour, compression, filtering, interlace = header
    valid_depths = {0: (1, 2, 4, 8, 16), 2: (8, 16), 3: (1, 2, 4, 8), 4: (8, 16), 6: (8, 16)}
    require(0 < width * height <= 64_000_000 and width > 0 and height > 0, "invalid PNG dimensions")
    require(depth in valid_depths.get(colour, ()) and compression == filtering == interlace == 0,
            "unsupported native PNG encoding")
    require(colour != 3 or palette, "indexed PNG has no palette")
    channels = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colour]
    stride = (width * channels * depth + 7) // 8 + 1
    expected = stride * height
    try:
        stream = zlib.decompressobj()
        pixels = stream.decompress(compressed, expected + 1)
    except zlib.error as error:
        raise ValueError(f"invalid PNG compression: {error}") from error
    require(len(pixels) == expected and stream.eof and not stream.unused_data and not stream.unconsumed_tail,
            "invalid PNG scanline payload")
    require(all(pixels[index] <= 4 for index in range(0, expected, stride)), "invalid PNG row filter")


def native_image(record, artifacts):
    path = safe_file(artifacts, record["metadata"].get("native_image"))
    require(path.suffix == ".png", "Lines evidence must be a native PNG")
    data = path.read_bytes()
    validate_png(data)
    return path, hashlib.sha256(data).hexdigest()


def compact_metrics(record):
    result = measure.measure(record)
    require(result.get("rated") is True, "unmeasurable capture")
    require(result["attachment_count"] == 2 * len(record["edges"]), "incomplete attachment coverage")
    markers = sum(e[end + "_marker"]["kind"] != "none"
                  for e in record["edges"] for end in ("tail", "head"))
    for key in ("markers_expected", "markers_measured", "painted_marker_tips_measured"):
        require(result[key] == markers, f"incomplete {key}")
    # Check every owner/run above, including edge labels; aggregate node coverage
    # alone would let one missing line be hidden by an extra line on another node.
    for metric in HARD_METRICS:
        numeric(result.get(metric), metric)
        require(type(result[metric]) is int, f"{metric}: count must be an integer")
    return {k: result[k] for k in (*HARD_METRICS, *SOFT_METRICS)}


def rates(record, metrics):
    edges, nodes = record["edges"], record["nodes"]
    markers = sum(e[end + "_marker"]["kind"] != "none" for e in edges for end in ("tail", "head"))
    ink_runs = sum(len(n.get("text_runs", [])) for n in nodes)
    label_owners = sum(bool(item["label"]) for item in nodes + edges)
    denominators = {
        "attachment_outside_tolerance": (2 * len(edges), "attachments"),
        "painted_marker_tip_outside_tolerance": (markers, "painted marker tips"),
        "node_ink_boxes_outside": (ink_runs, "node text runs"),
        "marker_intrusions": (markers, "markers"),
        "marker_marker_overlap_pairs": (math.comb(markers, 2), "marker pairs"),
        "marker_label_overlap_pairs": (markers * label_owners, "marker-label pairs"),
        "proper_crossings": (math.comb(len(edges), 2), "edge pairs; crossing events per 100 pairs"),
        "label_label_overlap_pairs": (math.comb(label_owners, 2), "label pairs"),
    }
    return {key: {"count": metrics[key], "denominator": total, "unit": unit,
                  "per_100": 100 * metrics[key] / total if total else None}
            for key, (total, unit) in denominators.items()}


def validate_ratings(ratings, track):
    require(set(ratings) == set(CATEGORIES), "ratings must include exactly C/T/S/R/B")
    for category, value in ratings.items():
        if category == "text" and track == "controlled_common_boxes":
            require(value is None, "controlled-box text rating must be null")
        else:
            require(type(value) is int and 1 <= value <= 5, f"invalid {category} rating")


def measurement_digest():
    return hashlib.sha256(Path(measure.__file__).read_bytes()).hexdigest()


def validate_baseline(baseline):
    finite(baseline, "baseline")
    require(baseline.get("schema_version") == SCHEMA_VERSION, "unsupported baseline schema")
    require(baseline.get("measurement_sha256") == measurement_digest(),
            "measurement implementation changed: audit/recompute the old evidence before migrating the baseline")
    require(baseline.get("hard_metrics") == list(HARD_METRICS), "baseline metric policy changed")
    require(baseline.get("categories") == list(CATEGORIES), "baseline rating categories changed")
    require(baseline.get("engine") == "lines", "wrong baseline engine")
    require(baseline.get("cases"), "empty baseline")
    require(baseline["profile"]["boundary_error"] == measure.TOL, "geometry tolerance changed")
    names = set()
    for item in baseline["cases"]:
        name = item.get("case")
        require(isinstance(name, str) and NAME.fullmatch(name) and name not in names,
                "missing/duplicate baseline case")
        names.add(name)
        require(item["track"] in TRACKS, f"{name}: unknown baseline track")
        validate_ratings(item["ratings"], item["track"])
        for key in ("input_sha256", "geometry_sha256", "native_sha256"):
            require(isinstance(item.get(key), str) and SHA.fullmatch(item[key]), f"{name}: missing {key}")
        for key in HARD_METRICS:
            require(type(item["metrics"].get(key)) is int and item["metrics"][key] >= 0,
                    f"{name}: invalid metric baseline {key}")
        for key in SOFT_METRICS:
            require(key in item["metrics"], f"{name}: missing diagnostic {key}")
            if item["metrics"][key] is not None:
                numeric(item["metrics"][key], f"{name}: {key}")
        for key in ("reviewer", "reviewed_at", "reason"):
            require(isinstance(item["review"].get(key), str) and item["review"][key].strip(),
                    f"{name}: missing review {key}")
        date.fromisoformat(item["review"]["reviewed_at"])
        require(set(item.get("reference", {})) == {"tala", "tala_orthogonal"},
                f"{name}: missing frozen reference reviews")
        for reference in item["reference"].values():
            validate_ratings(reference["ratings"], item["track"])
            require(isinstance(reference.get("reason"), str) and reference["reason"],
                    f"{name}: missing reference reason")
    return baseline


def validate_evolution(baseline, previous):
    """A PR cannot reset a case's thresholds by editing its baseline alongside it."""
    validate_baseline(previous)
    validate_baseline(baseline)
    require(baseline["profile"] == previous["profile"], "baseline capture profile changed")
    require(baseline["reference_revision"] == previous["reference_revision"],
            "frozen TALA reference revision changed")
    current = {row["case"]: row for row in baseline["cases"]}
    for old in previous["cases"]:
        name = old["case"]
        require(name in current, f"baseline removed case {name}")
        new = current[name]
        require(new["input_sha256"] == old["input_sha256"] and new["track"] == old["track"],
                f"{name}: baseline changed authored input or comparison track")
        require(new["reference"] == old["reference"], f"{name}: frozen reference reviews changed")
        for metric in HARD_METRICS:
            require(new["metrics"][metric] <= old["metrics"][metric],
                    f"{name}: baseline weakens {metric}: {old['metrics'][metric]} -> {new['metrics'][metric]}")
        for category in CATEGORIES:
            floor = old["ratings"][category]
            require(floor is None or new["ratings"][category] >= floor,
                    f"{name}: baseline lowers {category} rating")
        changed = any(new[key] != old[key] for key in ("geometry_sha256", "native_sha256", "ratings", "metrics"))
        if changed:
            require(new["review"]["reason"] != old["review"]["reason"],
                    f"{name}: changed baseline requires a new review reason")
            date.fromisoformat(new["review"]["reviewed_at"])
            require(any(all(entry.get(key) == old[key] for key in
                            ("geometry_sha256", "native_sha256", "ratings", "metrics", "review"))
                        for entry in new.get("history", [])),
                    f"{name}: changed baseline must retain its prior review/evidence in history")


def evaluate(baseline, records, artifacts, baseline_root):
    validate_baseline(baseline)
    current = capture_map(records)
    expected = {row["case"] for row in baseline["cases"]}
    report = {"schema_version": SCHEMA_VERSION, "passed": False,
              "errors": [], "cases": [], "policy": "Per-case non-regression plus current visual review"}
    for name in sorted(set(current) - expected):
        report["errors"].append(f"unexpected case {name}; extend the reviewed corpus explicitly")
    for old in baseline["cases"]:
        name = old["case"]
        row = {"case": name, "track": old["track"], "passed": False, "review_current": False,
               "baseline_ratings": old["ratings"], "current_ratings": None,
               "reference": old.get("reference", {}), "baseline_metrics": old["metrics"],
               "metrics": None, "rates": None, "changes": {}, "errors": []}
        report["cases"].append(row)
        if name not in current:
            row["errors"].append("missing capture")
            continue
        record = current[name]
        try:
            validate_capture(record)
            require(digest(logical_input(record)) == old["input_sha256"],
                    "authored fixture/topology or controlled reservation changed")
            require(record["metadata"]["sizing_mode"] == old["track"], "sizing track changed")
            require(record["seeds"] == baseline["profile"]["seeds"], "layout seeds changed")
            for key in ("go", "gomaxprocs", "node_font_size", "edge_font_size", "boundary_error"):
                require(record["metadata"].get(key) == baseline["profile"][key], f"capture profile changed: {key}")
            golden = safe_file(baseline_root, old["native_image"])
            require(hashlib.sha256(golden.read_bytes()).hexdigest() == old["native_sha256"],
                    "golden image does not match its reviewed hash")
            _, image_hash = native_image(record, artifacts)
            metrics = compact_metrics(record)
            row["metrics"], row["rates"] = metrics, rates(record, metrics)
            row["revision"] = record["metadata"].get("lines_revision", "unknown")
            row["geometry_sha256"], row["native_sha256"] = geometry_digest(record), image_hash
            for metric in (*HARD_METRICS, *SOFT_METRICS):
                before, after = old["metrics"][metric], metrics[metric]
                if before != after:
                    row["changes"][metric] = {"before": before, "after": after}
                if metric in HARD_METRICS and after > before:
                    row["errors"].append(f"{metric}: {before} -> {after}")
            row["review_current"] = (row["geometry_sha256"] == old["geometry_sha256"] and
                                     image_hash == old["native_sha256"])
            if row["review_current"]:
                row["current_ratings"] = old["ratings"]
            else:
                row["errors"].append("rendered evidence changed; visual ratings need a fresh review")
            row["passed"] = not row["errors"]
        except (KeyError, TypeError, ValueError, IndexError, OSError) as error:
            row["errors"].append(f"invalid/incomplete evidence: {error}")
    report["passed"] = not report["errors"] and all(row["passed"] for row in report["cases"])
    report["passed_cases"] = sum(row["passed"] for row in report["cases"])
    report["expected_cases"] = len(baseline["cases"])
    return report


def profile_text(profile):
    return "/".join("N/A" if profile[k] is None else str(profile[k]) for k in CATEGORIES)


def markdown(report):
    lines = ["# Diagram quality regression", "",
             f"**{'PASS' if report['passed'] else 'FAIL'}: {report.get('passed_cases', 0)}/{report.get('expected_cases', 0)} cases.**",
             "", "Ratings are reviewed judgments on a 1–5 scale: connections / text / structure / routing / balance.",
             "N/A text means controlled label reservations, not native typography. A changed image has no current rating until reviewed.",
             "TALA profiles are frozen reference observations, not a CI target or a new reference run.", "",
             "| Diagram | Status | Current Lines C/T/S/R/B | Reviewed baseline | TALA auto | TALA orthogonal |",
             "| --- | --- | --- | --- | --- | --- |"]
    for row in report["cases"]:
        reference = row["reference"]
        auto = profile_text(reference["tala"]["ratings"]) if "tala" in reference else "N/A"
        orth = profile_text(reference["tala_orthogonal"]["ratings"]) if "tala_orthogonal" in reference else "N/A"
        now = profile_text(row["current_ratings"]) if row["current_ratings"] else "Needs review / invalid"
        lines.append(f"| {row['case']} | {'PASS' if row['passed'] else 'FAIL'} | {now} | "
                     f"{profile_text(row['baseline_ratings'])} | {auto} | {orth} |")
    lines += ["", "## Measured defect rates", "",
              "Each cell is count / opportunities (per 100). Crossing counts are events, so their rate may exceed 100; other rates are diagnostic, not beauty percentages.",
              "", "| Diagram | Attachment errors | Text runs outside | Arrow overlaps | Crossings |",
              "| --- | --- | --- | --- | --- |"]
    for row in report["cases"]:
        values = []
        for key in ("attachment_outside_tolerance", "node_ink_boxes_outside",
                    "marker_marker_overlap_pairs", "proper_crossings"):
            rate = (row["rates"] or {}).get(key)
            values.append(rate_text(rate) if rate else "Invalid")
        lines.append("| " + row["case"] + " | " + " | ".join(values) + " |")
    lines += ["", "## Failures and changes", ""]
    for error in report["errors"]:
        lines.append(f"- {error}")
    for row in report["cases"]:
        for error in row["errors"]:
            lines.append(f"- **{row['case']}**: {error}")
        for metric, delta in row["changes"].items():
            if metric not in HARD_METRICS:
                lines.append(f"- {row['case']}: diagnostic {metric}: {delta['before']} → {delta['after']}.")
    if report["passed"] and not any(row["changes"] for row in report["cases"]):
        lines.append("All measured values and reviewed evidence match the baseline.")
    lines += ["", "Known baseline defects remain visible. Passing means no detected regression in this corpus, not a claim that every drawing is defect-free.", ""]
    return "\n".join(lines)


def rate_text(rate):
    if rate["per_100"] is None:
        return f"{rate['count']}/{rate['denominator']} (N/A)"
    return f"{rate['count']}/{rate['denominator']} ({rate['per_100']:.2f})"


def image_uri(path):
    return "data:image/png;base64," + base64.b64encode(Path(path).read_bytes()).decode()


def html_report(report, baseline, records, artifacts, baseline_root):
    old_by_name = {row["case"]: row for row in baseline["cases"]}
    by_name = {record["case"]: record for record in records}
    escape = html.escape
    sections = []
    for row in report["cases"]:
        old = old_by_name[row["case"]]
        current = by_name.get(row["case"])
        images = []
        for label, root, relative in [
            ("Reviewed baseline", baseline_root, old["native_image"]),
            ("Current output", artifacts,
             current["metadata"].get("native_image") if current and row["metrics"] is not None else None),
        ]:
            try:
                source = image_uri(safe_file(root, relative))
                images.append(f'<figure><figcaption>{label}</figcaption><div class="canvas"><img src="{source}" alt="{label}: {escape(row["case"])}"></div></figure>')
            except (ValueError, KeyError, OSError):
                images.append(f"<figure><figcaption>{label}</figcaption><p>No valid image available.</p></figure>")
        issues = "".join(f"<li>{escape(e)}</li>" for e in row["errors"])
        metric_rows = "".join(
            f"<tr><td>{metric}</td><td>{old['metrics'][metric]}</td>"
            f"<td>{row['metrics'][metric] if row['metrics'] else 'Invalid'}</td></tr>"
            for metric in (*HARD_METRICS, *SOFT_METRICS))
        reference_rows = "".join(
            f"<tr><td>{escape(engine)}</td><td>{profile_text(ref['ratings'])}</td>"
            f"<td>{escape(ref['reason'])}</td></tr>" for engine, ref in row["reference"].items())
        now = profile_text(row["current_ratings"]) if row["current_ratings"] else "No current rating: review required"
        rate_rows = "".join(f"<tr><td>{key}</td><td>{rate_text(value)}</td><td>{escape(value['unit'])}</td></tr>"
                            for key, value in (row["rates"] or {}).items())
        state = "PASS" if row["passed"] else "FAIL"
        sections.append(f"""<section id="{escape(row['case'])}">
<h2>{escape(row['case'])} <span class="{state.lower()}">{state}</span></h2>
<p><strong>Current C/T/S/R/B: {now}</strong> · Baseline: {profile_text(old['ratings'])}</p>
<p>{escape(old['review']['reason'])}</p><ul>{issues}</ul>
<div class="images">{''.join(images)}</div>
<details><summary>Ratings, rates and measured deltas</summary>
<h3>Frozen TALA reference profiles</h3><table><tr><th>Reference</th><th>C/T/S/R/B</th><th>Observation</th></tr>{reference_rows}</table>
<h3>Defect rates</h3><table><tr><th>Measure</th><th>Count/opportunities (per 100)</th><th>Opportunities</th></tr>{rate_rows}</table>
<h3>Measures</h3><table><tr><th>Metric</th><th>Baseline</th><th>Current</th></tr>{metric_rows}</table>
</details></section>""")
    navigation = " ".join(f'<a href="#{escape(row["case"])}">{escape(row["case"])}</a>' for row in report["cases"])
    return f"""<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Lines quality regression</title>
<style>body{{font:16px/1.5 system-ui,sans-serif;color:#182536;background:#f5f7fa;margin:0}}
main{{max-width:1500px;margin:auto;padding:24px}}h1,h2{{line-height:1.2}}
section{{background:white;padding:22px;margin:24px 0;border:1px solid #d8e0e8;border-radius:8px}}
nav a{{display:inline-block;margin:4px 12px 4px 0}}a{{color:#164f9b}}.pass{{color:#17633b}}.fail{{color:#a02524}}
.images{{display:grid;grid-template-columns:1fr 1fr;gap:20px}}figure{{min-width:0;margin:0}}figcaption{{font-weight:600;margin:8px 0}}
.canvas{{overflow:auto;border:1px solid #ddd;background:white;max-height:800px}}img{{display:block;max-width:100%;height:auto}}
body:has(#natural:checked) img{{max-width:none;zoom:.5}}table{{border-collapse:collapse;width:100%;font-size:14px;margin:12px 0}}
th,td{{padding:8px;text-align:left;border-bottom:1px solid #d8e0e8;vertical-align:top}}summary{{cursor:pointer;font-weight:600;margin:20px 0}}
@media(max-width:760px){{.images{{grid-template-columns:1fr}}main{{padding:12px}}}}
</style><main><h1>Diagram quality: {'PASS' if report['passed'] else 'FAIL'}</h1>
<p>{report.get('passed_cases', 0)} / {report.get('expected_cases', 0)} cases pass. Scores are reviewed on a 1–5 scale:
connections / text / structure / routing / balance. They are not automatically inferred beauty scores.</p>
<p>A changed drawing needs a fresh review even when its measured counts improve. Known baseline defects are preserved as visible debt,
not silently declared correct. Frozen TALA profiles are comparison context; TALA is not rerun by this check.</p>
<label><input id="natural" type="checkbox"> Show native drawing scale (PNG capture is 2 pixels per drawing unit)</label>
<nav>{navigation}</nav>{''.join(sections)}</main></html>"""


def make_case(record, metrics, ratings, review, native_hash, reference=None):
    return {
        "case": record["case"], "track": record["metadata"]["sizing_mode"],
        "input_sha256": digest(logical_input(record)), "geometry_sha256": geometry_digest(record),
        "native_sha256": native_hash, "native_image": f"golden/lines__{record['case']}.png",
        "source_revision": record["metadata"].get("lines_revision", "unknown"),
        "ratings": ratings, "review": review, "metrics": metrics,
        "rates": rates(record, metrics), "reference": reference or {},
    }


def initialise(args):
    require(not args.output.exists(), "refusing to overwrite an existing baseline with initialise")
    captures = load_json(args.captures)
    ratings_document = load_json(args.ratings)
    rating_map = {(r["case"], r["engine"]): r for r in ratings_document["records"]}
    lines = [r for r in captures if r["engine"] == "lines"]
    current = capture_map(lines)
    require(current, "empty Lines corpus")
    first = lines[0]
    baseline = {
        "schema_version": SCHEMA_VERSION, "engine": "lines",
        "measurement_sha256": measurement_digest(), "hard_metrics": list(HARD_METRICS),
        "categories": list(CATEGORIES),
        "profile": {key: first["metadata"][key] for key in
                    ("go", "gomaxprocs", "node_font_size", "edge_font_size", "boundary_error")},
        "reference_revision": ratings_document["d2_revision"], "cases": [],
    }
    baseline["profile"]["seeds"] = first["seeds"]
    images = []
    for record in lines:
        validate_capture(record)
        name, track = record["case"], record["metadata"]["sizing_mode"]
        prior = rating_map[(name, "lines")]
        profile = {key: prior[key] for key in CATEGORIES}
        validate_ratings(profile, track)
        references = {}
        for engine in ("tala", "tala_orthogonal"):
            ref = rating_map.get((name, engine))
            require(ref is not None, f"{name}: missing frozen {engine} review")
            ref_profile = {key: ref[key] for key in CATEGORIES}
            validate_ratings(ref_profile, track)
            references[engine] = {"ratings": ref_profile, "reason": ref["reason"],
                                  "rating_kind": ref["rating_kind"]}
        path, image_hash = native_image(record, args.artifacts)
        review = {"reviewer": args.reviewer, "reviewed_at": ratings_document["date"],
                  "kind": prior["rating_kind"], "reason": prior["reason"],
                  "baseline_reason": args.reason}
        baseline["cases"].append(make_case(record, compact_metrics(record), profile, review,
                                           image_hash, references))
        images.append((path, args.output.parent / baseline["cases"][-1]["native_image"]))
    validate_baseline(baseline)
    for source, target in images:
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
    save_json(args.output, baseline)
    report = evaluate(baseline, lines, args.artifacts, args.output.parent)
    require(report["passed"], "new baseline did not pass its own validation")
    print(f"Initialised {len(lines)} reviewed cases in {args.output}")


def reviewed_update(args):
    baseline = load_json(args.baseline)
    records = load_json(args.captures)
    report = evaluate(baseline, records, args.artifacts, args.baseline.parent)
    require(not report["errors"], "; ".join(report["errors"]))
    reviews = load_json(args.review_file)
    require(isinstance(reviews, list), "review file must be an array")
    by_review = {}
    for review in reviews:
        name = review["case"]
        require(name not in by_review, f"duplicate review for {name}")
        by_review[name] = review
    changed = {r["case"] for r in report["cases"] if not r["review_current"]}
    require(changed and set(by_review) == changed,
            "review file must cover exactly the changed cases; do not rerate unchanged evidence")
    current = capture_map(records)
    result = copy.deepcopy(baseline)
    evidence = {r["case"]: r for r in report["cases"]}
    images = []
    for i, old in enumerate(result["cases"]):
        row = evidence[old["case"]]
        if old["case"] not in changed:
            continue
        remaining = [e for e in row["errors"] if e != "rendered evidence changed; visual ratings need a fresh review"]
        require(not remaining, f"{old['case']}: cannot accept regressions or incomplete evidence: {remaining}")
        review = by_review[old["case"]]
        validate_ratings(review["ratings"], old["track"])
        for category in CATEGORIES:
            previous = old["ratings"][category]
            require(previous is None or review["ratings"][category] >= previous,
                    f"{old['case']}: {category} rating regressed")
        for key in ("reviewer", "reason"):
            require(isinstance(review.get(key), str) and review[key].strip(), f"missing review {key}")
        date.fromisoformat(review["reviewed_at"])
        record = current[old["case"]]
        path, native_hash = native_image(record, args.artifacts)
        history = old.get("history", []) + [{
            "source_revision": old["source_revision"], "ratings": old["ratings"],
            "geometry_sha256": old["geometry_sha256"], "native_sha256": old["native_sha256"],
            "review": old["review"], "metrics": old["metrics"],
        }]
        result["cases"][i] = make_case(record, row["metrics"], review["ratings"],
                                      {k: review[k] for k in ("reviewer", "reason", "reviewed_at")},
                                      native_hash, old["reference"])
        result["cases"][i]["history"] = history
        images.append((path, args.output.parent / result["cases"][i]["native_image"]))
    validate_evolution(result, baseline)
    # If proposing into another directory, carry the unchanged reviewed images too.
    for old in baseline["cases"]:
        if old["case"] not in changed:
            images.append((safe_file(args.baseline.parent, old["native_image"]),
                           args.output.parent / old["native_image"]))
    for source, target in images:
        target.parent.mkdir(parents=True, exist_ok=True)
        if source.resolve() != target.resolve():
            shutil.copyfile(source, target)
    save_json(args.output, result)
    print(f"Recorded explicit visual reviews for {len(changed)} cases; improved metric limits ratchet down.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    check = commands.add_parser("check", help="measure fresh captures and fail on regressions/stale reviews")
    review = commands.add_parser("review", help="record explicit reviews of changed, non-regressing evidence")
    initial = commands.add_parser("initialise", help="one-time import of an already reviewed corpus")
    for command in (check, review, initial):
        command.add_argument("--captures", type=Path, required=True)
        command.add_argument("--artifacts", type=Path, required=True)
        command.add_argument("--output", type=Path, required=True)
    for command in (check, review):
        command.add_argument("--baseline", type=Path, required=True)
    check.add_argument("--markdown", type=Path)
    check.add_argument("--html", type=Path)
    check.add_argument("--previous-baseline", type=Path,
                       help="trusted target-branch baseline; prevent weakened thresholds or removed cases")
    review.add_argument("--review-file", type=Path, required=True)
    initial.add_argument("--ratings", type=Path, required=True)
    initial.add_argument("--reviewer", required=True)
    initial.add_argument("--reason", required=True)
    args = parser.parse_args()
    if args.command != "check":
        try:
            (initialise if args.command == "initialise" else reviewed_update)(args)
        except (KeyError, TypeError, ValueError, IndexError, OSError) as error:
            parser.exit(2, f"Quality baseline error: {error}\n")
        return
    try:
        baseline, records = load_json(args.baseline), load_json(args.captures)
        if args.previous_baseline:
            validate_evolution(baseline, load_json(args.previous_baseline))
        report = evaluate(baseline, records, args.artifacts, args.baseline.parent)
    except (KeyError, TypeError, ValueError, IndexError, OSError) as error:
        report = {"schema_version": SCHEMA_VERSION, "passed": False, "errors": [str(error)],
                  "cases": [], "passed_cases": 0, "expected_cases": 0}
    save_json(args.output, report)
    summary = markdown(report)
    if args.markdown:
        args.markdown.parent.mkdir(parents=True, exist_ok=True)
        args.markdown.write_text(summary)
    if args.html:
        args.html.parent.mkdir(parents=True, exist_ok=True)
        if report["cases"]:
            args.html.write_text(html_report(report, baseline, records, args.artifacts, args.baseline.parent))
        else:
            args.html.write_text("<!doctype html><meta charset='utf-8'><h1>Quality check failed</h1><pre>" +
                                 html.escape(summary) + "</pre>")
    print(summary)
    sys.exit(0 if report["passed"] else 1)


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Geometry diagnostics for matched layout captures; these are not beauty scores.

Curves are adaptively flattened to 0.2 drawing units. Counts refer to geometry,
not perceived crossings after renderer masks, and label rectangles are reserved
text extents unless the capture explicitly identifies measured glyph ink.
"""

import argparse
import csv
import json
import math
from pathlib import Path
import statistics


TOL = 0.2
EPS = 1e-7


def point(p):
    return (float(p["x"]), float(p["y"])) if isinstance(p, dict) else tuple(map(float, p))


def sub(a, b):
    return a[0] - b[0], a[1] - b[1]


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1]


def cross(a, b):
    return a[0] * b[1] - a[1] * b[0]


def norm(a):
    return math.hypot(*a)


def distance(a, b):
    return norm(sub(a, b))


def lerp(a, b, t):
    return a[0] + t * (b[0] - a[0]), a[1] + t * (b[1] - a[1])


def segment_distance(p, a, b):
    v = sub(b, a)
    t = max(0, min(1, dot(sub(p, a), v) / dot(v, v))) if dot(v, v) else 0
    return distance(p, lerp(a, b, t))


def flatten_cubic(a, b, c, d, tolerance=TOL, depth=0):
    if depth >= 18 or max(segment_distance(b, a, d), segment_distance(c, a, d)) <= tolerance:
        return [a, d]
    ab, bc, cd = lerp(a, b, .5), lerp(b, c, .5), lerp(c, d, .5)
    abc, bcd = lerp(ab, bc, .5), lerp(bc, cd, .5)
    mid = lerp(abc, bcd, .5)
    return flatten_cubic(a, ab, abc, mid, tolerance, depth + 1)[:-1] + flatten_cubic(mid, bcd, cd, d, tolerance, depth + 1)


def flatten_commands(commands):
    paths, current, start = [], [], None
    for command in commands:
        verb = command.get("verb", command.get("Verb"))
        if isinstance(verb, int):
            verb = chr(verb)
        pts = [point(p) for p in command.get("points", command.get("Points", [])) or []]
        if verb == "M":
            if current:
                paths.append(current)
            current, start = [pts[0]], pts[0]
        elif verb == "L":
            current.extend(pts)
        elif verb == "C":
            current.extend(flatten_cubic(current[-1], *pts)[1:])
        elif verb == "Q":
            a, b, c = current[-1], pts[0], pts[1]
            current.extend(flatten_cubic(a, lerp(a, b, 2 / 3), lerp(c, b, 2 / 3), c)[1:])
        elif verb == "Z":
            if current and current[-1] != start:
                current.append(start)
        else:
            raise ValueError(f"Unsupported path verb {verb!r}")
    if current:
        paths.append(current)
    return paths


def segments(path):
    return [(a, b) for a, b in zip(path, path[1:]) if distance(a, b) > EPS]


def route(edge):
    if edge.get("render_path"):
        paths = flatten_commands(edge["render_path"])
        if len(paths) != 1:
            raise ValueError("A connector shaft must have one continuous subpath")
        return paths[0]
    raw = [point(p) for p in edge.get("points", [])]
    if edge.get("is_curve"):
        if (len(raw) - 1) % 3:
            raise ValueError("Curve control points are not cubic segments")
        out = raw[:1]
        for i in range(1, len(raw), 3):
            out.extend(flatten_cubic(raw[i - 1], *raw[i:i + 3])[1:])
        return out
    return raw


def rect_corners(b):
    x, y, w, h = (b[k] for k in ("x", "y", "width", "height"))
    return [(x, y), (x + w, y), (x + w, y + h), (x, y + h), (x, y)]


def boundary(node):
    if node.get("boundary_points"):
        p = [point(x) for x in node["boundary_points"]]
        return p if p[0] == p[-1] else p + p[:1]
    if node.get("outline"):
        paths = flatten_commands(node["outline"])
        return max(paths, key=lambda p: abs(polygon_area(p)))
    shape = node.get("shape", "rectangle")
    if shape in ("rectangle", "container"):
        return rect_corners(node)
    raise ValueError(f"Missing actual boundary for {shape} node {node['id']}")


def polygon_area(poly):
    return .5 * sum(cross(a, b) for a, b in zip(poly, poly[1:]))


def boundary_distance(p, poly):
    return min(segment_distance(p, a, b) for a, b in segments(poly))


def inside(p, poly, strict=False):
    if boundary_distance(p, poly) <= TOL:
        return not strict
    hit = False
    x, y = p
    for a, b in segments(poly):
        if (a[1] > y) != (b[1] > y):
            if x < (b[0] - a[0]) * (y - a[1]) / (b[1] - a[1]) + a[0]:
                hit = not hit
    return hit


def intersection(a, b, c, d):
    u, v, w = sub(b, a), sub(d, c), sub(c, a)
    den = cross(u, v)
    if abs(den) <= EPS:
        return None
    t, s = cross(w, v) / den, cross(w, u) / den
    if -EPS <= t <= 1 + EPS and -EPS <= s <= 1 + EPS:
        return lerp(a, b, t), t, s
    return None


def overlap_length(a, b, c, d):
    v = sub(b, a)
    length = norm(v)
    if not length or abs(cross(v, sub(c, a))) / length > EPS or abs(cross(v, sub(d, a))) / length > EPS:
        return 0
    low, high = sorted((dot(sub(c, a), v) / length, dot(sub(d, a), v) / length))
    return max(0, min(length, high) - max(0, low))


def length(path):
    return sum(distance(a, b) for a, b in segments(path))


def at_length(path, along):
    for a, b in segments(path):
        span = distance(a, b)
        if along <= span:
            return lerp(a, b, max(0, along / span))
        along -= span
    return path[-1]


def proper_crossing(path_a, path_b, along_a, along_b):
    # Test both sides of the intersection, including intersections at polyline vertices.
    la, lb = length(path_a), length(path_b)
    if min(along_a, la - along_a, along_b, lb - along_b) <= EPS:
        return False
    delta = min(1, along_a, la - along_a, along_b, lb - along_b) * .5
    a0, a1 = at_length(path_a, along_a - delta), at_length(path_a, along_a + delta)
    b0, b1 = at_length(path_b, along_b - delta), at_length(path_b, along_b + delta)
    return (cross(sub(a1, a0), sub(b0, a0)) * cross(sub(a1, a0), sub(b1, a0)) < -EPS and
            cross(sub(b1, b0), sub(a0, b0)) * cross(sub(b1, b0), sub(a1, b0)) < -EPS)


def route_meetings(pa, pb):
    events, contacts, shared, da = [], [], 0, 0
    for a, b in segments(pa):
        db = 0
        for c, d in segments(pb):
            shared += overlap_length(a, b, c, d)
            hit = intersection(a, b, c, d)
            if hit:
                p, t, s = hit
                collection = events if proper_crossing(pa, pb, da + t * distance(a, b), db + s * distance(c, d)) else contacts
                if not any(distance(p, old) <= 2 * TOL for old in collection):
                    collection.append(p)
            db += distance(c, d)
        da += distance(a, b)
    return events, contacts, shared


def route_hits_polygon(path, poly):
    for a, b in segments(path):
        cuts = [0., 1.]
        for c, d in segments(poly):
            hit = intersection(a, b, c, d)
            if hit:
                cuts.append(max(0, min(1, hit[1])))
        cuts = sorted(set(cuts))
        for t0, t1 in zip(cuts, cuts[1:]):
            if t1 - t0 > EPS and inside(lerp(a, b, (t0 + t1) / 2), poly, strict=True):
                return True
    return False


def polygons_overlap(a, b):
    # Every boundary in this corpus is convex. Include an interior sample so
    # coincident polygons (e.g. two arrowheads at one port) do not disappear.
    ca = tuple(sum(p[k] for p in a[:-1]) / (len(a) - 1) for k in (0, 1))
    cb = tuple(sum(p[k] for p in b[:-1]) / (len(b) - 1) for k in (0, 1))
    return (any(inside(p, b, strict=True) for p in a[:-1]) or
            any(inside(p, a, strict=True) for p in b[:-1]) or
            inside(ca, b, strict=True) or inside(cb, a, strict=True) or
            any(intersection(p, q, r, s) is not None and
                EPS < intersection(p, q, r, s)[1] < 1 - EPS and
                EPS < intersection(p, q, r, s)[2] < 1 - EPS
                for p, q in segments(a) for r, s in segments(b)))


def marker_polygons(marker):
    out = []
    for mark in marker.get("marks", []) or []:
        if mark.get("rect"):
            out.append(rect_corners(mark["rect"]))
        elif mark.get("path"):
            for p in flatten_commands(mark["path"]):
                if len(p) >= 3:
                    out.append(p if p[0] == p[-1] else p + p[:1])
    return out


def content_bounds(record):
    """Bounds including native strokes, markers and reserved/ink text boxes.

    Reserved text boxes are included deliberately: this is a conservative
    content footprint, not the exact set of painted pixels.
    """
    extents = []

    def add(points, stroke=0):
        half = stroke / 2
        for x, y in points:
            extents.extend(((x - half, y - half), (x + half, y + half)))

    for node in record["nodes"]:
        add(boundary(node), node.get("stroke_width", 0))
    for edge in record["edges"]:
        add(route(edge), edge.get("stroke_width", 0))
        for end in ("tail", "head"):
            marker = edge.get(end + "_marker", {})
            if marker.get("bounds"):
                add(rect_corners(marker["bounds"]))
            for mark in marker.get("marks", []) or []:
                stroke = mark.get("stroke_width", 0) if mark.get("stroked") else 0
                if mark.get("rect"):
                    add(rect_corners(mark["rect"]), stroke)
                elif mark.get("path"):
                    for path in flatten_commands(mark["path"]):
                        add(path, stroke)
    for obj in record["nodes"] + record["edges"]:
        if obj.get("label_box"):
            add(rect_corners(obj["label_box"]))
        for label in obj.get("label_boxes", []) or []:
            if label.get("box"):
                add(rect_corners(label["box"]))
        for run in obj.get("text_runs", []) or []:
            if run.get("ink_box"):
                add(rect_corners(run["ink_box"]))
    return (min(p[0] for p in extents), min(p[1] for p in extents),
            max(p[0] for p in extents), max(p[1] for p in extents))


def ancestors(nodes, ident):
    result = set()
    while ident in nodes and nodes[ident].get("parent"):
        ident = nodes[ident]["parent"]
        if ident in result:
            raise ValueError("Cyclic containment")
        result.add(ident)
    return result


def measure(record):
    output = {"case": record["case"], "engine": record["engine"], "error": record.get("error", "")}
    if output["error"]:
        output["rated"] = False
        return output
    nodes = {n["id"]: n for n in record["nodes"]}
    if len(nodes) != len(record["nodes"]):
        raise ValueError("Duplicate node IDs")
    edges = record["edges"]
    polys = {ident: boundary(n) for ident, n in nodes.items()}
    paths = [route(e) for e in edges]
    if any(len(p) < 2 for p in paths):
        raise ValueError("Missing route")
    for p in [p for poly in polys.values() for p in poly] + [p for path in paths for p in path]:
        if not all(math.isfinite(x) for x in p):
            raise ValueError("Non-finite geometry")
    holders = {n.get("parent") for n in nodes.values() if n.get("parent")}
    leaves = [n for n in nodes.values() if n["id"] not in holders]
    extents = [p for poly in polys.values() for p in poly] + [p for path in paths for p in path]
    xmin, xmax = min(p[0] for p in extents), max(p[0] for p in extents)
    ymin, ymax = min(p[1] for p in extents), max(p[1] for p in extents)
    node_overlaps, foreign_hits = [], []
    for i, a in enumerate(leaves):
        for b in leaves[i + 1:]:
            if (min(a["x"] + a["width"], b["x"] + b["width"]) > max(a["x"], b["x"]) + TOL and
                    min(a["y"] + a["height"], b["y"] + b["height"]) > max(a["y"], b["y"]) + TOL):
                # Report conservative rectangle overlap separately from actual outline hits.
                node_overlaps.append([a["id"], b["id"]])
    for i, e in enumerate(edges):
        exempt = {e["from"], e["to"]} | ancestors(nodes, e["from"]) | ancestors(nodes, e["to"])
        for ident, poly in polys.items():
            if ident not in exempt and ident not in holders and route_hits_polygon(paths[i], poly):
                foreign_hits.append([e["id"], ident])
    crossings, contacts, overlaps = [], [], []
    for i, e in enumerate(edges):
        for j in range(i + 1, len(edges)):
            f = edges[j]
            common = bool({e["from"], e["to"]} & {f["from"], f["to"]})
            events, touches, shared = route_meetings(paths[i], paths[j])
            for p in events:
                crossings.append({"edges": [e["id"], f["id"]], "point": p, "common_endpoint": common})
            if touches:
                contacts.append({"edges": [e["id"], f["id"]], "count": len(touches), "common_endpoint": common})
            if shared > TOL:
                overlaps.append({"edges": [e["id"], f["id"]], "length": shared, "common_endpoint": common})
    ports, port_failures, separations, duplicate_ports, marker_intrusions = {}, [], [], [], []
    all_markers = []
    marker_expected, marker_measured = 0, 0
    marker_tip_residuals, marker_tip_failures = [], []
    for e, path in zip(edges, paths):
        for end, ident, fallback in (("tail", e["from"], path[0]), ("head", e["to"], path[-1])):
            key = end + "_attachment"
            if key not in e:
                # Arrow-shortened shafts are not attachment points. Do not silently grade them.
                continue
            p = point(e[key])
            residual = boundary_distance(p, polys[ident])
            ports.setdefault(ident, []).append({"edge": e["id"], "end": end, "point": p, "boundary_residual": residual})
            tolerance = max(1., nodes[ident].get("stroke_width", 1.5) / 2 + TOL)
            if residual > tolerance:
                port_failures.append({"edge": e["id"], "end": end, "node": ident, "residual": residual, "tolerance": tolerance})
            marker = e.get(end + "_marker", {})
            marker_shapes = marker_polygons(marker)
            if marker.get("kind", "missing") != "none":
                marker_expected += 1
                marker_measured += bool(marker_shapes)
                if marker.get("tip"):
                    tip_residual = boundary_distance(point(marker["tip"]), polys[ident])
                    marker_tip_residuals.append(tip_residual)
                    if tip_residual > tolerance:
                        marker_tip_failures.append({"edge": e["id"], "end": end, "node": ident,
                                                    "residual": tip_residual, "tolerance": tolerance})
            for poly in marker_shapes:
                all_markers.append({"edge": e["id"], "end": end, "node": ident, "polygon": poly})
                other = e["to"] if end == "tail" else e["from"]
                # A child-to-ancestor connector legitimately approaches the
                # container border from inside; its arrow body belongs there.
                ancestor_approach = ident in ancestors(nodes, other)
                if not ancestor_approach and any(inside(q, polys[ident], strict=True) and boundary_distance(q, polys[ident]) > tolerance for q in poly[:-1]):
                    marker_intrusions.append({"edge": e["id"], "end": end, "node": ident})
    for ident, entries in ports.items():
        for i, a in enumerate(entries):
            for b in entries[i + 1:]:
                d = distance(a["point"], b["point"])
                separations.append(d)
                if d <= TOL:
                    duplicate_ports.append({"node": ident, "edges": [a["edge"], b["edge"]], "distance": d})
    labels = []
    label_outside, label_clearances, ink_outside = [], [], []
    node_text_runs, node_ink_runs = 0, 0
    for ident, n in nodes.items():
        if n.get("label_box"):
            box = n["label_box"]
            labels.append({"owner": ident, "kind": "node", "box": box})
            corners = rect_corners(box)[:-1]
            if "outside" not in n.get("label_position", "inside").lower():
                if not all(inside(p, polys[ident]) for p in corners):
                    label_outside.append(ident)
                label_clearances.append(min(boundary_distance(p, polys[ident]) for p in corners))
        for run in n.get("text_runs", []) or []:
            node_text_runs += 1
            node_ink_runs += bool(run.get("ink_box"))
            if run.get("ink_box") and "outside" not in n.get("label_position", "inside").lower():
                if not all(inside(p, polys[ident]) for p in rect_corners(run["ink_box"])[:-1]):
                    ink_outside.append({"node": ident, "text": run["text"], "ink_box": run["ink_box"]})
    for e in edges:
        if e.get("label") and e.get("label_box"):
            labels.append({"owner": e["id"], "kind": "edge", "box": e["label_box"]})
    label_pairs, label_edges, label_nodes, marker_labels, marker_pairs = [], [], [], [], []
    for i, a in enumerate(labels):
        ar = a["box"]
        for b in labels[i + 1:]:
            br = b["box"]
            if (min(ar["x"] + ar["width"], br["x"] + br["width"]) > max(ar["x"], br["x"]) + TOL and
                    min(ar["y"] + ar["height"], br["y"] + br["height"]) > max(ar["y"], br["y"]) + TOL):
                label_pairs.append([a["owner"], b["owner"]])
        for e, path in zip(edges, paths):
            if e["id"] != a["owner"] and route_hits_polygon(path, rect_corners(ar)):
                label_edges.append([a["owner"], e["id"]])
        exempt = {a["owner"]} | ancestors(nodes, a["owner"])
        for ident, poly in polys.items():
            if ident not in exempt and ident not in holders and polygons_overlap(rect_corners(ar), poly):
                label_nodes.append([a["owner"], ident])
        for m in all_markers:
            if polygons_overlap(rect_corners(ar), m["polygon"]):
                marker_labels.append({"label": a["owner"], "edge": m["edge"], "end": m["end"]})
    for i, a in enumerate(all_markers):
        for b in all_markers[i + 1:]:
            if (a["edge"], a["end"]) != (b["edge"], b["end"]) and polygons_overlap(a["polygon"], b["polygon"]):
                marker_pairs.append([a["edge"], b["edge"]])
    bends = 0
    stretch = []
    for e, path in zip(edges, paths):
        raw = [point(p) for p in e.get("points", [])]
        if not e.get("is_curve"):
            clean = []
            for p in raw:
                if not clean or distance(p, clean[-1]) > EPS:
                    clean.append(p)
            bends += sum(abs(cross(sub(b, a), sub(c, b))) > EPS for a, b, c in zip(clean, clean[1:], clean[2:]))
        direct = distance(path[0], path[-1])
        if e["from"] != e["to"] and direct > EPS:
            stretch.append(length(path) / direct)
    aligned = 0
    for a in leaves:
        ax, ay = a["x"] + a["width"] / 2, a["y"] + a["height"] / 2
        if any(b is not a and (abs(ax - b["x"] - b["width"] / 2) <= 1 or abs(ay - b["y"] - b["height"] / 2) <= 1) for b in leaves):
            aligned += 1
    bx0, by0, bx1, by1 = content_bounds(record)
    marker_complete = marker_expected == marker_measured
    text_expected = sum(len(n["label"].split("\n")) for n in nodes.values() if n.get("label"))
    ink_complete = node_ink_runs >= text_expected
    output.update({
        "rated": True, "nodes": len(nodes), "edges": len(edges),
        "node_route_width": xmax - xmin, "node_route_height": ymax - ymin,
        "node_route_area": (xmax - xmin) * (ymax - ymin),
        "content_width": bx1 - bx0, "content_height": by1 - by0,
        "content_area": (bx1 - bx0) * (by1 - by0),
        "leaf_box_area": sum(n["width"] * n["height"] for n in leaves),
        "proper_crossings": len(crossings), "crossings_common_endpoint": sum(c["common_endpoint"] for c in crossings),
        "shared_route_pairs": len(overlaps), "unrelated_shared_route_pairs": sum(not c["common_endpoint"] for c in overlaps),
        "shared_route_pair_length": sum(c["length"] for c in overlaps),
        "polyline_bends": bends, "curved_edges": sum(bool(e.get("is_curve")) for e in edges),
        "median_stretch": statistics.median(stretch) if stretch else None,
        "aligned_leaf_fraction": aligned / len(leaves) if leaves else None,
        "node_box_overlap_pairs": len(node_overlaps), "edge_foreign_leaf_hits": len(foreign_hits),
        "attachments_expected": 2 * len(edges), "attachment_count": sum(map(len, ports.values())),
        "attachment_outside_tolerance": len(port_failures),
        "max_attachment_residual": max((p["boundary_residual"] for ps in ports.values() for p in ps), default=None),
        "duplicate_attachment_pairs": len(duplicate_ports), "min_attachment_separation": min(separations, default=None),
        "node_label_boxes_outside": len(label_outside), "label_label_overlap_pairs": len(label_pairs),
        "label_foreign_edge_hits": len(label_edges), "label_foreign_node_hits": len(label_nodes),
        "node_text_lines_expected": text_expected, "node_text_runs": node_text_runs,
        "node_ink_runs_measured": node_ink_runs,
        "node_ink_boxes_outside": len(ink_outside) if ink_complete else None,
        "markers_expected": marker_expected, "markers_measured": marker_measured,
        "painted_marker_tips_measured": len(marker_tip_residuals),
        "painted_marker_tip_outside_tolerance": len(marker_tip_failures) if len(marker_tip_residuals) == marker_expected else None,
        "max_painted_marker_tip_residual": max(marker_tip_residuals, default=None),
        "marker_intrusions": len(marker_intrusions) if marker_complete else None,
        "marker_marker_overlap_pairs": len(marker_pairs) if marker_complete else None,
        "marker_label_overlap_pairs": len(marker_labels) if marker_complete else None,
        "details": {"crossings": crossings, "contacts": contacts, "shared_routes": overlaps,
                    "node_box_overlaps": node_overlaps, "foreign_node_hits": foreign_hits,
                    "ports": ports, "port_failures": port_failures, "duplicate_ports": duplicate_ports,
                    "node_label_boxes_outside": label_outside, "label_label_overlaps": label_pairs,
                    "label_foreign_edges": label_edges, "label_foreign_nodes": label_nodes,
                    "node_ink_boxes_outside": ink_outside, "marker_intrusions": marker_intrusions,
                    "painted_marker_tip_failures": marker_tip_failures,
                    "marker_label_overlaps": marker_labels, "marker_marker_overlaps": marker_pairs},
    })
    return output


def self_test():
    square = [(0, 0), (10, 0), (10, 10), (0, 10), (0, 0)]
    assert inside((5, 5), square) and not inside((12, 5), square)
    assert inside((0, 5), square) and not inside((0, 5), square, strict=True)
    assert route_hits_polygon([(-5, 5), (15, 5)], square)
    assert not route_hits_polygon([(-5, 0), (15, 0)], square)
    assert not route_hits_polygon([(-5, -1), (15, -1)], square)
    assert route_meetings([(-5, 0), (5, 0)], [(0, -5), (0, 5)])[0] == [(0., 0.)]
    assert len(route_meetings([(-5, 0), (0, 0), (5, 0)], [(0, -5), (0, 5)])[0]) == 1
    assert not route_meetings([(-5, 0), (0, 0)], [(0, 0), (0, 5)])[0]
    assert not route_meetings([(-5, 0), (0, 0), (-5, 5)], [(0, -5), (0, 5)])[0]
    assert overlap_length((0, 0), (10, 0), (5, 0), (20, 0)) == 5
    assert overlap_length((0, 0), (10, 0), (5, 1), (20, 1)) == 0
    curve = flatten_cubic((0, 0), (0, 10), (10, 10), (10, 0))
    assert curve[0] == (0, 0) and curve[-1] == (10, 0)
    assert abs(max(p[1] for p in curve) - 7.5) < TOL
    assert len(curve) > 4
    assert polygons_overlap(square, [(9, 3), (15, 3), (15, 6), (9, 6), (9, 3)])
    assert not polygons_overlap(square, [(10, 3), (15, 3), (15, 6), (10, 6), (10, 3)])
    assert polygons_overlap(square, square)
    print("PASS: analytical crossing, contact, overlap, boundary, occlusion and cubic checks")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("capture", type=Path, nargs="?")
    p.add_argument("--output", type=Path, default=Path("docs/quality/data/metrics.json"))
    p.add_argument("--self-test", action="store_true")
    args = p.parse_args()
    if args.self_test:
        self_test()
    if not args.capture:
        if not args.self_test:
            p.error("capture is required unless --self-test is used")
        return
    records = json.loads(args.capture.read_text())
    if isinstance(records, dict):
        records = records["records"]
    results = [measure(r) for r in records]
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps({"tolerance": TOL, "notes": [
        "No composite beauty score is inferred from these metrics.",
        "Curves use adaptive geometric subdivision, not their control polygons.",
        "Arrow attachment points are separate from trimmed shaft endpoints.",
        "Label rectangles are conservative geometry, not proof of painted-glyph overlap.",
        "Bounding-box overlap is reported separately from actual shape occlusion.",
        "Content bounds include reserved label boxes, measured ink, markers and strokes; node_route bounds do not.",
        "Missing marker or node-ink coverage produces null, not a clean zero.",
        "Marker diagnostics cover filled triangles in this corpus; vertex intrusion is not a complete polygon-intersection proof.",
        "Arrow bodies approaching an ancestor container from inside are legitimate and exempt from owner-interior intrusion warnings.",
    ], "records": results}, indent=2) + "\n")
    keys = list(dict.fromkeys(k for r in results for k in r if k != "details"))
    with args.output.with_suffix(".csv").open("w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=keys, extrasaction="ignore", lineterminator="\n")
        w.writeheader()
        for r in results:
            w.writerow(r)
    print(f"Measured {len(results)} records into {args.output}")


if __name__ == "__main__":
    main()

"""Compare -fans captures on hub alignment, facing attachments and route safety."""

import json
import sys
from collections import Counter, defaultdict

from measure import measure


def observations(record):
    hub, *peers = record["nodes"]
    axis, span, cross, breadth = "y", "height", "x", "width"
    if record["direction"] in ("left", "right"):
        axis, span, cross, breadth = cross, breadth, axis, span
    centres = [node[cross] + node[breadth] / 2 for node in peers]
    offset = hub[cross] + hub[breadth] / 2 - (min(centres) + max(centres)) / 2
    face = hub[axis] + (hub[span] if peers[0][axis] > hub[axis] else 0)
    attachments = [edge["tail_attachment" if edge["from"] == hub["id"] else "head_attachment"]
                   for edge in record["edges"]]
    metrics = measure(record)
    return Counter(
        cases=1, centred=int(abs(offset) <= 1),
        facing=sum(abs(p[axis] - face) <= 1 for p in attachments),
        links=len(attachments), bends=metrics["polyline_bends"],
        crossings=metrics["proper_crossings"], shared=metrics["shared_route_pairs"],
        duplicates=metrics["duplicate_attachment_pairs"], hits=metrics["edge_foreign_leaf_hits"],
        missed=metrics["attachment_outside_tolerance"],
    )


def main(paths):
    for path in paths:
        totals = defaultdict(Counter)
        with open(path, encoding="utf-8") as source:
            for record in json.load(source):
                if record["status"] != "ok":
                    raise ValueError((record["case"], record["engine"], record["error"]))
                split = record["case"].split("_")[0]
                totals[split, record["engine"]].update(observations(record))
        for key, counts in totals.items():
            print(path, *key, dict(counts))


if __name__ == "__main__":
    main(sys.argv[1:])

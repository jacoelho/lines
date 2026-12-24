#!/usr/bin/env python3
"""Compare every record and field of two deterministic rendering snapshots."""

import argparse
import collections
import json
from pathlib import Path
import sys


def read_snapshot(path):
    records = json.loads(path.read_text())
    if not isinstance(records, list) or not records:
        raise ValueError(f"{path}: expected a nonempty record array")
    indexed = {}
    for record in records:
        key = (record["case"], record["format"], record["max_width"])
        if key in indexed:
            raise ValueError(f"{path}: duplicate case {key!r}")
        indexed[key] = record
    return indexed


def summary(value):
    text = json.dumps(value, ensure_ascii=False, sort_keys=True)
    return text if len(text) <= 240 else text[:237] + "..."


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    parser.add_argument("--expect", type=int, help="require this many records in each snapshot")
    args = parser.parse_args()
    before = read_snapshot(args.before)
    after = read_snapshot(args.after)
    if args.expect is not None and (len(before) != args.expect or len(after) != args.expect):
        raise ValueError(f"expected {args.expect} records; found {len(before)} before and {len(after)} after")

    differences = 0
    for key in sorted(before.keys() | after.keys()):
        if key not in before or key not in after:
            location = "after" if key not in before else "before"
            print(f"DIFFERENT {key!r}: present only {location}")
            differences += 1
            continue
        left, right = before[key], after[key]
        if left == right:
            continue
        differences += 1
        print(f"DIFFERENT {key!r}")
        for field in sorted(left.keys() | right.keys()):
            if field not in left:
                print(f"  {field}: absent before; after {summary(right[field])}")
            elif field not in right:
                print(f"  {field}: before {summary(left[field])}; absent after")
            elif left[field] != right[field]:
                print(f"  {field}: before {summary(left[field])}; after {summary(right[field])}")
    if differences:
        print(f"FAIL: {differences} records differ")
        return 1

    errors = collections.Counter(r["error_kind"] for r in before.values() if r["error"])
    successful = len(before) - sum(errors.values())
    print(f"PASS: all {len(before)} complete records are identical ({successful} successes; errors {dict(sorted(errors.items()))})")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"Snapshot comparison failed: {error}", file=sys.stderr)
        sys.exit(2)

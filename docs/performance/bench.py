#!/usr/bin/env python3
"""Collect alternating before/after samples from two compiled Go test binaries."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--before", type=Path, required=True)
    parser.add_argument("--after", type=Path, required=True)
    parser.add_argument("--cases", required=True, help="comma-separated exact benchmark names, including Benchmark")
    parser.add_argument("--output", type=Path, required=True, help="new directory for raw samples and command metadata")
    parser.add_argument("--count", type=int, default=6)
    parser.add_argument("--cpu", type=int, default=1)
    parser.add_argument("--benchtime", default="1x")
    args = parser.parse_args()
    if args.count < 1 or args.cpu < 1:
        parser.error("count and cpu must be positive")
    cases = [case.strip() for case in args.cases.split(",") if case.strip()]
    if not cases or len(cases) != len(set(cases)):
        parser.error("cases must be a nonempty list without duplicates")
    binaries = {"before": args.before.resolve(), "after": args.after.resolve()}
    for binary in binaries.values():
        if not binary.is_file() or not os.access(binary, os.X_OK):
            parser.error(f"not an executable test binary: {binary}")
    args.output.mkdir(parents=True, exist_ok=False)
    paths = {name: args.output / f"{name}.txt" for name in binaries}
    for path in paths.values():
        path.touch(exist_ok=False)
    metadata = {
        "binaries": {name: str(path) for name, path in binaries.items()},
        "cases": cases,
        "count": args.count,
        "cpu": args.cpu,
        "benchtime": args.benchtime,
        "order": "one case per process; before/after order reverses every repetition",
        "completed": False,
    }
    metadata_path = args.output / "commands.json"
    metadata_path.write_text(json.dumps(metadata, indent=2) + "\n")
    environment = dict(os.environ, GOMAXPROCS=str(args.cpu))
    for case in cases:
        pattern = "/".join("^" + re.escape(part) + "$" for part in case.split("/"))
        for repetition in range(args.count):
            order = ("before", "after") if repetition % 2 == 0 else ("after", "before")
            for name in order:
                command = [
                    str(binaries[name]), "-test.run", "^$", "-test.bench", pattern,
                    "-test.benchtime", args.benchtime, "-test.count", "1",
                    "-test.cpu", str(args.cpu), "-test.benchmem",
                ]
                result = subprocess.run(command, env=environment, capture_output=True, text=True, check=False)
                with paths[name].open("a") as output:
                    output.write(result.stdout)
                if result.returncode:
                    sys.stderr.write(result.stderr)
                    raise RuntimeError(f"{name} {case} failed with exit {result.returncode}; partial data retained")
                measured = [line for line in result.stdout.splitlines() if line.startswith(case)]
                if len(measured) != 1 or "ns/op" not in measured[0]:
                    raise RuntimeError(f"{name} {case}: expected exactly one measurement; got {measured!r}")
                print(f"{name} sample {repetition + 1}/{args.count}: {measured[0]}", flush=True)
    metadata["completed"] = True
    metadata_path.write_text(json.dumps(metadata, indent=2) + "\n")


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError) as error:
        print(f"Benchmark collection failed: {error}", file=sys.stderr)
        sys.exit(1)

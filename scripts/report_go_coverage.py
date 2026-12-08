#!/usr/bin/env python3
"""Report Go statement coverage and source ranges missing from test execution."""
import argparse
import csv
import json
import re
import subprocess
from collections import defaultdict
from pathlib import Path

BLOCK = re.compile(r"^(.+):(\d+)\.(\d+),(\d+)\.(\d+)\s+(\d+)\s+(\d+)$")


def read_blocks(profile, module):
    blocks = {}
    with profile.open(encoding="utf-8") as handle:
        mode = handle.readline().strip()
        if mode not in {"mode: set", "mode: count", "mode: atomic"}:
            raise ValueError("invalid Go coverage mode")
        for line_number, line in enumerate(handle, 2):
            if not line.strip():
                continue
            match = BLOCK.fullmatch(line.strip())
            if match is None:
                raise ValueError(f"invalid coverage block at line {line_number}")
            filename = match[1].removeprefix(module + "/")
            start_line, start_column, end_line, end_column, count, hits = map(int, match.groups()[1:])
            key = filename, start_line, start_column, end_line, end_column
            old_count, old_covered = blocks.get(key, (count, False))
            if count != old_count:
                raise ValueError(f"incompatible statement counts for {key}")
            blocks[key] = count, old_covered or hits > 0
    return blocks


def source_files(root):
    try:
        result = subprocess.run(
            ["git", "-C", str(root), "ls-files", "-z", "--", "*.go"],
            check=True, capture_output=True,
        )
        paths = result.stdout.decode("utf-8").split("\0")
    except (OSError, subprocess.CalledProcessError):
        paths = [p.relative_to(root).as_posix() for p in root.rglob("*.go")
                 if not any(part in {".git", "vendor", "node_modules"} for part in p.relative_to(root).parts)]
    return sorted({path for path in paths if path.endswith(".go") and not path.endswith("_test.go")})


def write_csv(path, columns, rows):
    with path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.writer(handle)
        writer.writerow(columns)
        writer.writerows(rows)


def report(root, profile, output):
    module = next(line.split()[1] for line in (root / "go.mod").read_text().splitlines()
                  if line.startswith("module "))
    blocks = read_blocks(profile, module)
    totals = defaultdict(lambda: [0, 0])
    missing = []
    for (name, sl, sc, el, ec), (count, covered) in sorted(blocks.items()):
        totals[name][0] += count
        totals[name][1] += count if covered else 0
        if count and not covered:
            missing.append((name, sl, sc, el, ec, count))
    uninstrumented = sorted(set(source_files(root)) - set(totals))
    total = sum(item[0] for item in totals.values())
    covered = sum(item[1] for item in totals.values())
    if not total:
        raise ValueError("coverage profile contains no executable statements")
    measured = sorted(totals.items(), key=lambda item: (-(item[1][0]-item[1][1]), item[0]))
    output.mkdir(parents=True, exist_ok=True)
    write_csv(output / "files.csv",
              ["file", "statements", "covered", "uncovered", "coverage_percent", "status"],
              [(name, count, hits, count-hits, round(100*hits/count, 4) if count else "",
                "measured" if count else "no_statements")
               for name, (count, hits) in measured] +
              [(name, "", "", "", "", "not_in_profile") for name in uninstrumented])
    write_csv(output / "uncovered-blocks.csv",
              ["file", "start_line", "start_column", "end_line", "end_column", "statements"], missing)
    summary = {
        "statements": total, "covered": covered, "uncovered": total-covered,
        "coverage_percent": round(100*covered/total, 4),
        "measured_files": len(totals),
        "fully_covered_files": sum(count > 0 and hits == count for count, hits in totals.values()),
        "zero_coverage_files": sum(count > 0 and hits == 0 for count, hits in totals.values()),
        "files_not_in_profile": uninstrumented,
    }
    (output / "summary.json").write_text(json.dumps(summary, indent=2)+"\n", encoding="utf-8")
    print(f"Go statement coverage: {covered}/{total} ({summary['coverage_percent']:.2f}%)")
    print(f"{total-covered} uncovered statements in {len(missing)} blocks; "
          f"{len(uninstrumented)} source files not present in this profile")
    for name, (count, hits) in measured[:15]:
        if count > hits:
            print(f"  {count-hits:5d} uncovered  {name}")
    return summary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path("."))
    parser.add_argument("--profile", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--require-complete", action="store_true",
                        help="Exit unsuccessfully while instrumented statements remain uncovered.")
    args = parser.parse_args()
    result = report(args.root.resolve(), args.profile, args.output)
    return int(args.require_complete and result["uncovered"] > 0)


if __name__ == "__main__":
    raise SystemExit(main())

#!/usr/bin/env python3
"""Fail when the test coverage of a package is below its floor.

usage: check-coverage.py [--update] <go test -json -cover log>...

The floors are in scripts/coverage-floor.txt. Coverage may move by SLACK
between runs of the same code. --update raises floors and never lowers one.
"""
import json
import pathlib
import re
import sys

SLACK = 0.5
FLOORS = pathlib.Path(__file__).with_name("coverage-floor.txt")
MODULE = "github.com/connerohnesorge/goonix/"


def measured(paths):
    got = {}
    for path in paths:
        for line in open(path, errors="replace"):
            if not line.startswith("{"):
                continue
            event = json.loads(line)
            if event.get("Test"):
                continue
            found = re.search(r"coverage: ([\d.]+)% of statements", event.get("Output", ""))
            if found:
                got[event["Package"].removeprefix(MODULE)] = float(found[1])
    return got


def main():
    args = sys.argv[1:]
    update = "--update" in args
    got = measured(a for a in args if a != "--update")
    floors = {}
    for line in FLOORS.read_text().splitlines():
        if line and not line.startswith("#"):
            package, percent = line.split()
            floors[package] = float(percent)
    failed = False
    for package in sorted(floors.keys() | got.keys()):
        floor, now = floors.get(package), got.get(package)
        note = ""
        if now is None:
            note = "FAIL: not measured"
        elif floor is None:
            note = "FAIL: no floor, add one"
        elif now < floor - SLACK:
            note = "FAIL: below the floor"
        elif now > floor + 1:
            note = "raise the floor"
        failed |= note.startswith("FAIL")
        print(f"{package:20} {now if now is not None else '-':>6} floor {floor if floor is not None else '-':>6}  {note}")
    if update:
        head = [line for line in FLOORS.read_text().splitlines() if line.startswith("#")]
        best = {p: max(floors.get(p, 0), got.get(p, 0)) for p in floors.keys() | got.keys()}
        FLOORS.write_text("\n".join(head + [f"{p} {best[p]}" for p in sorted(best)]) + "\n")
        return 0
    return 1 if failed else 0


sys.exit(main())

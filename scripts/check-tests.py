#!/usr/bin/env python3
"""Print the failures in go test -json logs, and fail when a test was skipped.

usage: check-tests.py <go test -json log>...

With Nix 2.24.9 every test runs, so a skip means that something was not compared.
"""
import json
import sys


def main():
    output, ended, bad = {}, set(), []
    for path in sys.argv[1:]:
        for line in open(path, errors="replace"):
            if not line.startswith("{"):
                print(line, end="")
                continue
            event = json.loads(line)
            action, test = event["Action"], event.get("Test", "")
            if action == "build-output":
                print(event["Output"], end="")
                continue
            if action == "build-fail":
                bad.append(("fail", event["ImportPath"], "does not build"))
                continue
            package = event["Package"]
            if action == "output":
                output.setdefault((package, test), []).append(event["Output"])
            elif action in ("pass", "fail", "skip"):
                ended.add((package, test))
                if action == "fail" or (action == "skip" and test):
                    bad.append((action, package, test))
                if not test and action != "skip":
                    print(f"{action} {package} {event.get('Elapsed', 0):.0f}s")
    # A panic or a timeout ends the program, and then its test has no result.
    failed = {package for action, package, _ in bad if action == "fail"}
    bad += [("no result", p, t) for p, t in output if (p, t) not in ended and p in failed]
    for action, package, test in bad:
        print(f"\n{action.upper()}: {package} {test}")
        print("".join(output.get((package, test), [])), end="")
    return 1 if bad else 0


sys.exit(main())

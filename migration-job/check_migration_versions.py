#!/usr/bin/env python3
"""Checks that no two migrations share a version.

goose stops on a duplicate before it applies anything, so a release with
one never migrates (v1.12.0, 2026-12-05: two migrations numbered
20261205000002). Run from the repository root: make test.
"""
import os
import re
import sys
from collections import defaultdict

FOLDER = os.path.join(os.path.dirname(os.path.abspath(__file__)), "migrations")

versions = defaultdict(list)
for name in sorted(os.listdir(FOLDER)):
    if not name.endswith(".sql"):
        continue
    match = re.match(r"^(\d+)_", name)
    if not match:
        print(f"{name}: not named <version>_<what>.sql")
        sys.exit(1)
    versions[int(match.group(1))].append(name)

duplicates = {v: names for v, names in versions.items() if len(names) > 1}
for version, names in sorted(duplicates.items()):
    print(f"version {version} is taken by {len(names)}: {', '.join(names)}")
if duplicates:
    print("Number each migration after the last one in migration-job/migrations/.")
    sys.exit(1)
print(f"Every migration has a version of its own ({sum(len(n) for n in versions.values())}).")

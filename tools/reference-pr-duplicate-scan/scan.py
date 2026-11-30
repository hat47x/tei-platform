"""Open PRs with overlapping file sets, using the gh CLI.

This is a coordinator aid, not a CI gate: it needs network access and a
authenticated gh, so it is run before opening or merging a PR, never from a
workflow.
"""
import json
import os
import subprocess
import sys
from itertools import combinations


def gh(*args):
    gh_command = os.environ.get("PR_SCAN_GH", "gh")
    proc = subprocess.run([gh_command, *args], capture_output=True)
    if proc.returncode != 0:
        print(proc.stderr.decode("utf-8", "replace")[:400], file=sys.stderr)
        sys.exit(2)
    return proc.stdout.decode("utf-8", "replace")


def main():
    raw = gh("pr", "list", "--state", "open", "--limit", "50",
             "--json", "number,title,headRefName,files,createdAt,mergeStateStatus")
    prs = json.loads(raw)
    if not prs:
        print("no open PRs")
        return 0
    rows = []
    for pr in prs:
        files = {f["path"] for f in pr["files"]}
        rows.append({
            "number": pr["number"],
            "title": pr["title"],
            "branch": pr["headRefName"],
            "created": pr["createdAt"],
            "state": pr["mergeStateStatus"],
            "files": files,
        })
    print(f"open PRs: {len(rows)}")
    duplicates = 0
    overlaps = 0
    for a, b in combinations(rows, 2):
        shared = a["files"] & b["files"]
        if not shared:
            continue
        union = a["files"] | b["files"]
        jaccard = len(shared) / len(union)
        smaller = min(len(a["files"]), len(b["files"])) or 1
        smaller_share = len(shared) / smaller
        # A duplicate means the two PRs are doing the same work: nearly the same
        # file set both ways. A shared file with otherwise different sets is a
        # write-scope conflict risk, which is not a duplicate and must not be
        # reported as one (#6405 and #6402 both edit one workstream document and
        # are otherwise unrelated).
        if smaller_share >= 0.8 and jaccard >= 0.8:
            kind = "DUPLICATE"
            duplicates += 1
        elif smaller_share >= 0.5:
            kind = "SHARED-FILE"
            overlaps += 1
        else:
            continue
        print(f"\n[{kind}] #{a['number']} <-> #{b['number']}: "
              f"shared {len(shared)} files, smaller-set share {smaller_share:.0%}, "
              f"jaccard {jaccard:.0%}")
        print(f"  A {a['created'][:16]} {a['state']} {a['branch']}")
        print(f"    {a['title'][:90]}")
        print(f"  B {b['created'][:16]} {b['state']} {b['branch']}")
        print(f"    {b['title'][:90]}")
        for path in sorted(shared)[:8]:
            print(f"    {path}")
        if len(shared) > 8:
            print(f"    ... and {len(shared) - 8} more")
    if duplicates == 0 and overlaps == 0:
        print("no overlapping open PRs")
    else:
        print(f"\nduplicate pairs: {duplicates}; shared-file pairs: {overlaps}")
        if duplicates:
            print("A duplicate pair needs a decision: keep one and close the other "
                  "(the close is the owner's call, see AGENTS.md).")
        if overlaps:
            print("A shared-file pair is not a duplicate: check that the two edits "
                  "do not contradict, and merge in an order that keeps both.")
    return 1 if duplicates else 0


if __name__ == "__main__":
    sys.exit(main())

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


def open_prs():
    """Return the open PRs as rows with their file sets."""
    raw = gh("pr", "list", "--state", "open", "--limit", "50",
             "--json", "number,title,headRefName,files,createdAt,mergeStateStatus")
    prs = json.loads(raw)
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
    return rows


def touching(paths):
    """Report open PRs that already change any of the given paths.

    This is the question to ask BEFORE starting to fix a red check: if an open
    PR already touches the file you are about to edit, the cheapest move is to
    read that PR (or wait for it) instead of writing the same fix a second time.
    Measured twice on 2026-12-02 and 2026-12-04: a red `repository-health` was
    fixed in a worktree while an open PR already carried the same change, and
    the duplicate had to be closed (#6815 closed after #6811, and the
    `crud-gaps` fix discarded after #6974 was found).
    """
    wanted = {p.strip().lstrip("./") for p in paths if p.strip()}
    if not wanted:
        print("no paths given; pass the files you are about to change")
        return 2
    rows = open_prs()
    print(f"open PRs: {len(rows)}; paths checked: {len(wanted)}")
    hits = 0
    for row in rows:
        shared = row["files"] & wanted
        if not shared:
            continue
        hits += 1
        print(f"\n[TOUCHES] #{row['number']} {row['created'][:16]} {row['state']}")
        print(f"  {row['title'][:100]}")
        print(f"  branch {row['branch']}")
        for path in sorted(shared):
            print(f"    {path}")
    if hits == 0:
        print("no open PR touches these paths; the fix is yours to make")
        return 0
    print(f"\n{hits} open PR(s) already touch these paths.")
    print("Read them before writing the same change: a second copy has to be "
          "closed later, and both are green until someone notices.")
    return 1


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--touching":
        return touching(sys.argv[2:])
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

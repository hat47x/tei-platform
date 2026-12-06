#!/usr/bin/env python3
"""Static check that a public Skill's references resolve and stay in the repo.

WHY THIS EXISTS
---------------
`skills/` holds task instructions an agent follows. Those instructions send the
reader to other files: the design document that decides the rule, the sibling
Skill that does the neighbouring job, the catalogue of accepted ADRs. If a
target moves or is renamed, the Skill still *reads* fine and still loads, so
nothing fails — the agent follows a link to a file that is not there and either
stops or, worse, proceeds on the prose alone.

`skills/yi-tei-modeling/verify_skill.py` checks that Skill against the CLI
declarations. `skills/yi-tei-realization-scope` had no check at all: measured
2026-12-04, it carries 11 relative references and every one of them was
unverified, and the qualification workflow's `paths:` did not list the Skill, so
a change to it did not even start the job that checks the other one.

WHAT IT PROVES, AND WHAT IT DOES NOT
------------------------------------
It proves, for the files it reads:

  * every relative Markdown link resolves to a tracked path;
  * every repository path named in a code span resolves;
  * no link escapes the repository root.

It does NOT judge whether the Skill's advice is correct, whether the referenced
document answers the question the Skill points at, or whether an agent followed
it. A resolving link to the wrong document passes here. That is the same limit
the rest of the repository's link checks carry.

Usage:
  python3 -B skills/check-skill-references.py                 # every Skill
  python3 -B skills/check-skill-references.py --skill <dir>   # one Skill
"""

from __future__ import annotations

import argparse
from pathlib import Path
import re
import sys

# A Markdown link target. Angle-bracket form (<...>) is included because a path
# with a space or parenthesis is written that way.
LINK = re.compile(r"\]\(\s*<?([^)>]+?)>?\s*\)")
# A repository path written in a code span, e.g. `plan/NOW.md`.
CODE_SPAN = re.compile(r"`([^`\s]+)`")
# A code span is only treated as a path when it looks like one: it has a slash,
# or it ends in a document extension this repository uses.
PATH_EXTENSIONS = (".md", ".go", ".py", ".mjs", ".cjs", ".yml", ".yaml", ".json", ".sh", ".tei")


def repo_root() -> Path:
    return Path(__file__).resolve().parent.parent


def skill_dirs(root: Path) -> list[Path]:
    """Every directory under skills/ that holds a SKILL.md."""
    base = root / "skills"
    return sorted(p.parent for p in base.glob("*/SKILL.md"))


def markdown_files(skill: Path) -> list[Path]:
    return sorted(skill.rglob("*.md"))


def tracked_paths(root: Path) -> set[str]:
    """Tracked paths, so an untracked local file cannot make a link look valid.

    Reading git keeps this check honest on a developer machine: a file that
    exists only because it was just created but never added is exactly the case
    a reader of the committed Skill will not have.
    """
    import subprocess

    try:
        out = subprocess.run(
            ["git", "-C", str(root), "ls-files", "-z"],
            capture_output=True,
            check=True,
        ).stdout
    except (OSError, subprocess.CalledProcessError):
        # Without git the check still runs, but it can only see the filesystem.
        # The caller is told so, because "0 broken" would otherwise overstate.
        return set()
    return {p for p in out.decode("utf-8", "replace").split("\0") if p}


def looks_like_repository_path(span: str) -> bool:
    """Report whether a code span names a repository path.

    Most code spans in a Skill are values, not paths: `tei.cli.discovery/v0` is a
    schema id, `subject.kind/id` is a field pattern, `unavailable/unsupported`
    is a set of words. Treating those as paths produced six false positives on
    the first run (2026-12-04), and a check that cries wolf is switched off.

    A span is a path only when all of these hold:
      * its first segment starts like a directory this repository has
        (lowercase, no dot), so `tei.cli.discovery/v0` — which starts with a
        dotted token — is not a path;
      * it has no dotted-version tail (`/v0`, `/v1`), which is how schema ids
        end;
      * it names a top-level directory of this checkout, or ends in an
        extension a document uses.
    """
    if "/" in span and re.search(r"/v\d+$", span):
        return False
    first = span.split("/", 1)[0]
    if "." in first or not re.match(r"^[a-z][a-z0-9_-]*$", first):
        return False
    if span.startswith("-") or span.startswith("$") or span.startswith("/"):
        return False
    if any(ch in span for ch in "*{}<>|"):
        return False
    if span.endswith(PATH_EXTENSIONS):
        return True
    # `plan/NOW.md` style: the first segment must be a real top-level directory.
    return first in TOP_LEVEL_DIRECTORIES


# Filled once from the checkout so the rule above reflects the layout instead of
# a list that drifts the moment a directory is added.
TOP_LEVEL_DIRECTORIES: set[str] = set()


def strip_fences(text: str) -> list[tuple[int, str]]:
    """Yield (line number, line) outside fenced code blocks.

    A fenced block holds examples, and an example command is not a claim that a
    path exists. Links and code spans are only checked in prose, so a sample
    `curl https://example.com/...` inside a fence is not reported.
    """
    out: list[tuple[int, str]] = []
    fenced = False
    for i, line in enumerate(text.splitlines(), start=1):
        if line.lstrip().startswith("```"):
            fenced = not fenced
            continue
        if not fenced:
            out.append((i, line))
    return out


def check_file(root: Path, skill: Path, file: Path, tracked: set[str]) -> list[str]:
    problems, _ = check_file_with_references(root, skill, file, tracked)
    return problems


def check_file_with_references(
    root: Path, skill: Path, file: Path, tracked: set[str]
) -> tuple[list[str], list[str]]:
    """Check one Skill file, and also report the repository paths it names.

    The referenced paths are returned so another check can ask whether the
    workflow that runs this one is even started when one of them changes.
    Resolving them here means there is ONE rule for what a Skill reference is;
    a second implementation in another language could disagree and then the
    two checks would both be right about different sets.
    """
    problems: list[str] = []
    referenced: list[str] = []
    rel = file.relative_to(root).as_posix()

    def note(candidate: Path) -> None:
        try:
            referenced.append(candidate.relative_to(root).as_posix())
        except ValueError:
            pass

    for line_no, line in strip_fences(file.read_text(encoding="utf-8")):
        for target in LINK.findall(line):
            target = target.strip()
            if not target or target.startswith("#"):
                continue
            if re.match(r"^[a-zA-Z][a-zA-Z0-9+.-]*:", target):
                continue  # an absolute URL, not a repository path
            path_part = target.split("#", 1)[0]
            if not path_part:
                continue
            resolved = (file.parent / path_part).resolve()
            try:
                resolved.relative_to(root)
            except ValueError:
                problems.append(f"{rel}:{line_no}: link escapes the repository: {target}")
                continue
            if not resolved.exists():
                problems.append(f"{rel}:{line_no}: link target does not exist: {target}")
                continue
            note(resolved)
            if tracked:
                tracked_rel = resolved.relative_to(root).as_posix()
                # A directory is not tracked itself; accept it when any tracked
                # path lives under it.
                if tracked_rel not in tracked and not any(
                    t.startswith(tracked_rel + "/") for t in tracked
                ):
                    problems.append(f"{rel}:{line_no}: link target is not tracked: {target}")

        for span in CODE_SPAN.findall(line):
            if not looks_like_repository_path(span):
                continue
            if re.match(r"^[a-zA-Z][a-zA-Z0-9+.-]*:", span):
                continue
            for base in (file.parent, root):
                candidate = (base / span).resolve()
                try:
                    candidate.relative_to(root)
                except ValueError:
                    continue
                if candidate.exists():
                    break
            else:
                problems.append(f"{rel}:{line_no}: named path does not exist: {span}")
                continue
            note(candidate)
    return problems, referenced


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default=None, help="repository root (default: this checkout)")
    parser.add_argument("--skill", default=None, help="check one Skill directory only")
    parser.add_argument(
        "--list-references",
        action="store_true",
        help="print the repository paths the Skills name, one per line, and exit 0 "
        "(the unresolved-reference check still decides the exit code)",
    )
    args = parser.parse_args()

    root = Path(args.root).resolve() if args.root else repo_root()
    skills = skill_dirs(root)
    if not skills:
        print("no Skill directory was found under skills/; the layout changed", file=sys.stderr)
        return 1
    if args.skill:
        wanted = Path(args.skill).resolve()
        skills = [s for s in skills if s.resolve() == wanted]
        if not skills:
            print(f"{args.skill} is not a Skill directory (no SKILL.md)", file=sys.stderr)
            return 1

    tracked = tracked_paths(root)
    if not tracked:
        print("warning: git ls-files returned nothing; only the filesystem was checked", file=sys.stderr)

    TOP_LEVEL_DIRECTORIES.clear()
    TOP_LEVEL_DIRECTORIES.update(
        e.name for e in root.iterdir() if e.is_dir() and not e.name.startswith(".")
    )
    if not TOP_LEVEL_DIRECTORIES:
        print("no top-level directory was found; the layout changed", file=sys.stderr)
        return 1

    problems: list[str] = []
    checked_files = 0
    referenced: set[str] = set()
    for skill in skills:
        for file in markdown_files(skill):
            checked_files += 1
            file_problems, file_references = check_file_with_references(
                root, skill, file, tracked
            )
            problems.extend(file_problems)
            referenced.update(file_references)

    if args.list_references:
        # The paths the Skills send a reader to. A check that asks whether the
        # workflow running this one is started when a referenced file changes
        # reads this list, so both checks agree on what a reference is.
        #
        # Only the paths go to stdout: the summary line goes to stderr in this
        # mode, so a reader of stdout gets a list it can parse line by line.
        for path in sorted(referenced):
            print(path)
        if problems:
            for p in problems:
                print(p, file=sys.stderr)
            print(
                f"\n{len(problems)} unresolved reference(s) across {checked_files} file(s). "
                "A Skill that sends a reader to a file nobody can open is worse than one "
                "with no link: it reads as verified.",
                file=sys.stderr,
            )
            return 1
        print(
            f"skill references: ok ({len(skills)} Skill(s), {checked_files} file(s), "
            f"{len(referenced)} referenced path(s))",
            file=sys.stderr,
        )
        return 0

    if problems:
        for p in problems:
            print(p, file=sys.stderr)
        print(
            f"\n{len(problems)} unresolved reference(s) across {checked_files} file(s). "
            "A Skill that sends a reader to a file nobody can open is worse than one "
            "with no link: it reads as verified.",
            file=sys.stderr,
        )
        return 1

    print(f"skill references: ok ({len(skills)} Skill(s), {checked_files} file(s))")
    return 0


if __name__ == "__main__":
    sys.exit(main())

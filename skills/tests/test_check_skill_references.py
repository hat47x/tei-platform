#!/usr/bin/env python3
"""Independent regression tests for skills/check-skill-references.py.

Synthetic roots only: no real Skill, no real repository layout. The expectations
are written from what the checker is supposed to report, not from its output.

Run: python3 -m unittest discover -s skills/tests -p 'test_*.py' -v
"""

from __future__ import annotations

import importlib.util
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


def load_checker():
    path = Path(__file__).resolve().parent.parent / "check-skill-references.py"
    spec = importlib.util.spec_from_file_location("check_skill_references", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


CHECKER = load_checker()


def make_root(tmp: Path) -> Path:
    """A minimal checkout: one Skill, one doc, one unrelated directory."""
    root = tmp / "repo"
    (root / "skills" / "probe-skill").mkdir(parents=True)
    (root / "docs").mkdir()
    (root / "plan").mkdir()
    (root / "docs" / "real.md").write_text("# real\n", encoding="utf-8")
    (root / "plan" / "design").mkdir()
    (root / "plan" / "design" / "decision.md").write_text("# decision\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(root), "init", "-q"], check=True)
    subprocess.run(
        ["git", "-C", str(root), "add", "docs/real.md", "plan/design/decision.md"],
        check=True,
    )
    return root


def write_skill(root: Path, body: str) -> None:
    (root / "skills" / "probe-skill" / "SKILL.md").write_text(body, encoding="utf-8")


def run_checker(root: Path, *extra: str) -> tuple[int, str, str]:
    """Invoke the checker as the workflow does, capturing both streams."""
    import io
    import contextlib

    out, err = io.StringIO(), io.StringIO()
    argv = ["check-skill-references.py", "--root", str(root), *extra]
    import sys

    saved = sys.argv
    sys.argv = argv
    try:
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = CHECKER.main()
    finally:
        sys.argv = saved
    return code, out.getvalue(), err.getvalue()


class SkillReferenceCheckTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="skill-ref-"))
        self.root = make_root(self.tmp)

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def test_resolving_links_and_paths_pass(self) -> None:
        write_skill(
            self.root,
            "# probe\n\n"
            "[decision](../../plan/design/decision.md)\n"
            "[doc](../../docs/real.md)\n"
            "See `plan/design/decision.md` for the rule.\n",
        )
        code, out, err = run_checker(self.root)
        self.assertEqual(code, 0, err)
        self.assertIn("ok", out)

    def test_a_broken_link_is_reported_with_its_line(self) -> None:
        write_skill(self.root, "# probe\n\n[gone](../../plan/design/missing.md)\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("link target does not exist", err)
        self.assertIn("SKILL.md:3", err)

    def test_an_untracked_target_is_reported_even_though_it_exists(self) -> None:
        # A file that only exists in this working tree is not something a reader
        # of the committed Skill has. Reading git is what catches it.
        (self.root / "docs" / "untracked.md").write_text("# new\n", encoding="utf-8")
        write_skill(self.root, "# probe\n\n[new](../../docs/untracked.md)\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("not tracked", err)

    def test_a_link_escaping_the_repository_is_reported(self) -> None:
        write_skill(self.root, "# probe\n\n[out](../../../outside.md)\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("escapes the repository", err)

    def test_an_external_url_is_not_a_repository_path(self) -> None:
        write_skill(self.root, "# probe\n\n[docs](https://example.com/x.md)\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 0, err)

    def test_links_inside_a_fence_are_examples_not_claims(self) -> None:
        # A fenced block holds sample commands. A URL or path in one is an
        # example, and treating it as a claim would make the check unusable.
        write_skill(
            self.root,
            "# probe\n\n```sh\ncurl -o /nowhere/missing.md https://example.com/x\n```\n",
        )
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 0, err)

    def test_schema_ids_and_field_patterns_are_not_paths(self) -> None:
        # The first run reported six false positives of exactly this shape:
        # `tei.cli.discovery/v0`, `subject.kind/id`, `unavailable/unsupported`.
        write_skill(
            self.root,
            "# probe\n\n"
            "The report uses `tei.cli.discovery/v0` and `subject.kind/id`.\n"
            "Rows end up `unavailable/unsupported/not-run`.\n",
        )
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 0, err)

    def test_a_named_repository_path_that_does_not_exist_is_reported(self) -> None:
        write_skill(self.root, "# probe\n\nRead `plan/design/absent.md` first.\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("named path does not exist", err)

    def test_every_skill_is_checked_not_only_the_first(self) -> None:
        # The gap this closes: the CI paths listed one Skill, so a second one
        # could rot unobserved.
        other = self.root / "skills" / "second-skill"
        other.mkdir()
        (other / "SKILL.md").write_text("# second\n\n[gone](../../docs/nope.md)\n", encoding="utf-8")
        write_skill(self.root, "# probe\n\n[ok](../../docs/real.md)\n")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("second-skill", err)

    def test_a_checkout_with_no_skill_fails_instead_of_passing_empty(self) -> None:
        # "no Skill found" must not read as "all Skills are fine".
        shutil.rmtree(self.root / "skills" / "probe-skill")
        code, _, err = run_checker(self.root)
        self.assertEqual(code, 1)
        self.assertIn("no Skill directory", err)

    def test_list_references_names_the_paths_the_skill_sends_a_reader_to(self) -> None:
        # The list is what another check reads to ask whether the workflow
        # running this checker is started when a referenced file changes. It
        # has to name the resolved repository paths, not the links as written.
        write_skill(
            self.root,
            "# probe\n\n"
            "[decision](../../plan/design/decision.md)\n"
            "[doc](../../docs/real.md)\n"
            "See `plan/design/decision.md` for the rule.\n",
        )
        code, out, err = run_checker(self.root, "--list-references")
        self.assertEqual(code, 0, err)
        listed = [line for line in out.splitlines() if line.strip()]
        self.assertIn("plan/design/decision.md", listed)
        self.assertIn("docs/real.md", listed)
        # The summary line is not a path.
        self.assertNotIn("skill references: ok (1 Skill(s), 1 file(s))", listed)
        # A duplicate reference is listed once.
        self.assertEqual(listed.count("plan/design/decision.md"), 1)

    def test_list_references_reports_a_broken_reference_and_still_fails(self) -> None:
        # Listing the references must not turn the check into a report that
        # passes while a reference is broken: the exit code still says FAIL.
        write_skill(self.root, "# probe\n\n[gone](../../plan/design/missing.md)\n")
        code, _, err = run_checker(self.root, "--list-references")
        self.assertEqual(code, 1)
        self.assertIn("link target does not exist", err)

    def test_list_references_does_not_treat_schema_ids_as_paths(self) -> None:
        # The same false positives the reference check avoids must not appear
        # in the list either, or a check reading it would demand paths for
        # schema ids.
        write_skill(
            self.root,
            "# probe\n\n"
            "The report uses `tei.cli.discovery/v0` and `subject.kind/id`.\n"
            "Rows end up `unavailable/unsupported/not-run`.\n",
        )
        code, out, err = run_checker(self.root, "--list-references")
        self.assertEqual(code, 0, err)
        listed = [line for line in out.splitlines() if line.strip()]
        self.assertEqual(listed, [], f"unexpected references: {listed}")


if __name__ == "__main__":
    unittest.main()

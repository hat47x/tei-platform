package sharedacceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// This file is the #8166 PR-C measurement: does the Git integration path (Path
// B of ADR-0031) catch a semantic conflict that a line-based merge lets
// through? The Owner's plan (2026-12-10) prescribed exactly this experiment
// before any Operation vocabulary is considered.
//
// The scenario, measured here against the real regulation-governance Workspace:
//
//   - branch A amends the regulation: validTo stops being a calendar day (the
//     declaration, the day-to-day rule and its example table, and the
//     application's use of that rule all change together -- one regulation
//     change spans several declarations, which is why Path B was chosen);
//   - branch B adds a new not-after rule between two attributes that are
//     calendar days on the base;
//   - each branch alone passes `tei validate -workspace`;
//   - git merges the two branches without a textual conflict;
//   - the integrated tree FAILS validation, and the diagnostic names the new
//     rule and both attributes.
//
// The finding is positive: Path B catches the semantic conflict. If this test
// ever passes at step 7 (the integrated tree validating cleanly), the finding
// reverses -- then the gap is Path B's defect and must be filed, not papered
// over with new Operations.

// repositoryRootForPathB resolves the repository root from this file's location.
func repositoryRootForPathB(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve the test source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// runGit runs one git command in dir and fails the test on a non-zero exit.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// validateWorkspace runs the built tei validate and returns (exitOK, output).
func validateWorkspace(t *testing.T, tei, ws string) (bool, string) {
	t.Helper()
	cmd := exec.Command(tei, "validate", "-workspace", ws)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true, string(out)
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		return false, string(out)
	}
	t.Fatalf("validate: %v: %s", err, out)
	return false, string(out)
}

// The whole scenario, measured with the documented CLI surface.
func TestPathBGitIntegrationCatchesTheSemanticConflict(t *testing.T) {
	root := repositoryRootForPathB(t)
	workspaceSrc := filepath.Join(root, "examples", "regulation-governance")

	// Tools the scenario needs.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}

	// Fresh scratch repo carrying a copy of the Workspace.
	scratch := t.TempDir()
	ws := filepath.Join(scratch, "ws")
	if err := copyDirForPathB(workspaceSrc, ws); err != nil {
		t.Fatal(err)
	}
	runGit(t, scratch, "init")
	runGit(t, scratch, "config", "core.autocrlf", "false")
	runGit(t, scratch, "config", "user.email", "probe@example")
	runGit(t, scratch, "config", "user.name", "probe")
	runGit(t, scratch, "add", "-A")
	runGit(t, scratch, "commit", "-q", "-m", "base")
	defaultBranch := strings.TrimSpace(runGit(t, scratch, "rev-parse", "--abbrev-ref", "HEAD"))

	// Build the CLI once, outside the git repo: a binary committed on one
	// branch would be removed by checking out the other.
	outDir := t.TempDir()
	tei := filepath.Join(outDir, "tei"+exeSuffix())
	build := exec.Command("go", "build", "-o", tei, "./cmd/tei")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, out)
	}
	if _, err := os.Stat(tei); err != nil {
		t.Fatalf("the built CLI is missing: %v", err)
	}

	if ok, out := validateWorkspace(t, tei, ws); !ok {
		t.Fatalf("the unmodified Workspace copy does not validate:\n%s", out)
	}

	// Branch A: the regulation amendment (declaration + rule + example + use).
	runGit(t, scratch, "checkout", "-b", "type-change")
	pathBApplyRegulationAmendment(t, ws)
	if ok, out := validateWorkspace(t, tei, ws); !ok {
		t.Fatalf("branch A alone must validate:\n%s", out)
	}
	runGit(t, scratch, "add", "-A")
	runGit(t, scratch, "commit", "-q", "-m", "validTo becomes a text stamp")

	// Branch B from base: a new not-after rule between two base-date attributes.
	runGit(t, scratch, "checkout", defaultBranch)
	runGit(t, scratch, "checkout", "-b", "add-rule")
	pathBAddRule(t, ws)
	if ok, out := validateWorkspace(t, tei, ws); !ok {
		t.Fatalf("branch B alone must validate:\n%s", out)
	}
	runGit(t, scratch, "add", "-A")
	runGit(t, scratch, "commit", "-q", "-m", "a revocation may not come after the exemption ends")

	// The textual merge succeeds without a conflict.
	runGit(t, scratch, "checkout", "type-change")
	runGit(t, scratch, "merge", "add-rule")

	// The integrated tree fails, and the diagnostic names the rule and both
	// attributes: this is the semantic conflict the line-based merge let
	// through and the validation caught.
	ok, out := validateWorkspace(t, tei, ws)
	if ok {
		t.Fatalf("the integrated tree validated cleanly: Path B did NOT catch the " +
			"semantic conflict. This reverses the 2026-12-10 finding; file the gap " +
			"as Path B's defect instead of adding Operations.")
	}
	if !strings.Contains(out, "SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES") {
		t.Fatalf("the failure does not name the not-after rule code:\n%s", out)
	}
	if !strings.Contains(out, "governance.exception.revoked_on_not_after_valid_to") {
		t.Fatalf("the failure does not name the rule identifier:\n%s", out)
	}
	if !strings.Contains(out, "governance.exception.valid_to") {
		t.Fatalf("the failure does not name the changed attribute:\n%s", out)
	}
}

// pathBApplyRegulationAmendment applies branch A: validTo stops being a
// calendar day. One regulation change spans the declaration, the day-to-day
// rule and its example table, and the application's use of that rule.
func pathBApplyRegulationAmendment(t *testing.T, ws string) {
	t.Helper()
	regulations := filepath.Join(ws, "semantic", "governance", "regulations.tei")
	replaceInFileForPathB(t, regulations, map[string]string{
		"attribute validTo type std.date": "attribute validTo type std.text",
	})

	rules := filepath.Join(ws, "semantic", "governance", "governance-rules.tei.md")
	replaceInFileForPathB(t, rules, map[string]string{
		// The day-to-day rule goes with the declaration it compared.
		"rule governance.exception.valid_from_not_after_valid_to:\n  governance.exception.valid_from is not after governance.exception.valid_to\n": "",
		// Its example table goes with the rule (the mark must be followed by a
		// table, so the mark goes too).
		"<!-- tei: example of governance.exception -->\n" +
			"| validFrom | validTo | governance.exception.valid_from_not_after_valid_to |\n" +
			"| --- | --- | --- |\n" +
			"| 2026-04-01 | 2026-06-30 | satisfied |\n" +
			"| 2026-04-01 | 2026-04-01 | satisfied |\n" +
			"| 2026-07-01 | 2026-06-30 | not-satisfied |\n" +
			"| 2026-04-01 |  | undecided |\n": "",
		// The presence rule's samples become quoted text, the way a text stamp
		// is written.
		"| 2026-06-30 | satisfied |\n| 2026-12-31 | satisfied |\n| | not-satisfied |\n": "| \"2026-06-30\" | satisfied |\n| \"2026-12-31\" | satisfied |\n| | not-satisfied |\n",
	})

	// The application's use of the deleted rule goes with it.
	app := filepath.Join(ws, "applications", "exception-register", "application.tei")
	replaceInFileForPathB(t, app, map[string]string{
		"uses validation governance.exception.valid_from_not_after_valid_to\n": "",
	})

	// The evaluation-time rules introduced for #8221 read valid_to as a
	// calendar day too, so the amendment's blast radius spans them: the two
	// rules, their example tables and the decision table's derives that names
	// them go with the declaration they compared.
	replaceInFileForPathB(t, rules, map[string]string{
		"rule governance.exception.valid_from_not_after_evaluated_on:\n" +
			"  governance.exception.valid_from is not after governance.exception.evaluated_on\n": "",
		"rule governance.exception.evaluated_on_not_after_valid_to:\n" +
			"  governance.exception.evaluated_on is not after governance.exception.valid_to\n": "",
		"<!-- tei: example of governance.exception -->\n" +
			"| validFrom | evaluatedOn | governance.exception.valid_from_not_after_evaluated_on |\n" +
			"| --- | --- | --- |\n" +
			"| 2026-04-01 | 2026-05-01 | satisfied |\n" +
			"| 2026-04-01 | 2026-04-01 | satisfied |\n" +
			"| 2026-05-02 | 2026-05-01 | not-satisfied |\n" +
			"| 2026-04-01 |  | undecided |\n": "",
		"<!-- tei: example of governance.exception -->\n" +
			"| evaluatedOn | validTo | governance.exception.evaluated_on_not_after_valid_to |\n" +
			"| --- | --- | --- |\n" +
			"| 2026-05-01 | 2026-06-30 | satisfied |\n" +
			"| 2026-06-30 | 2026-06-30 | satisfied |\n" +
			"| 2026-07-01 | 2026-06-30 | not-satisfied |\n" +
			"|  | 2026-06-30 | undecided |\n": "",
	})
	coverage := filepath.Join(ws, "semantic", "governance", "exception-coverage.tei.md")
	replaceInFileForPathB(t, coverage, map[string]string{
		" derives exception_in_period from governance.exception.valid_from_not_after_evaluated_on" +
			" governance.exception.evaluated_on_not_after_valid_to": "",
	})
}

// pathBAddRule applies branch B: a new not-after rule between two attributes
// that are calendar days on the base.
func pathBAddRule(t *testing.T, ws string) {
	t.Helper()
	rules := filepath.Join(ws, "semantic", "governance", "governance-rules.tei.md")
	replaceInFileForPathB(t, rules, map[string]string{
		"rule governance.exception.requester_differs_from_approver:\n": "rule governance.exception.revoked_on_not_after_valid_to:\n" +
			"  governance.exception.revoked_on is not after governance.exception.valid_to\n" +
			"rule governance.exception.requester_differs_from_approver:\n",
	})
}

// replaceInFileForPathB applies literal replacements to a UTF-8 file and fails
// the test when any replacement's needle is absent: a silent no-op would make
// the scenario measure something other than what it claims.
func replaceInFileForPathB(t *testing.T, path string, replacements map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for needle, replacement := range replacements {
		if !strings.Contains(text, needle) {
			t.Fatalf("%s does not contain the expected text:\n%s", path, needle)
		}
		text = strings.ReplaceAll(text, needle, replacement)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// copyDirForPathB copies dir into target, preserving relative paths.
func copyDirForPathB(src, target string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}

// exeSuffix returns the executable suffix for the running platform.
func exeSuffix() string {
	if regexp.MustCompile(`(?i)windows`).MatchString(runtime.GOOS) {
		return ".exe"
	}
	return ""
}

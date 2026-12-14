package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The undecided answer of a rule is carried, not resolved: six product callers
// of `validationeval.Decide` each carry the undecided answer to a different
// destination, and none of them may rewrite it into a satisfied or
// not-satisfied answer. The design record's §15.5.2 and §15.5.5 describe the
// reasons and one caller each; nothing kept the *set* of callers recorded.
//
// Measured need: the six callers were found by scanning for
// `validationeval.Decide(` outside tests. A seventh caller added later could
// rewrite an undecided answer into a decided one (turning "nobody could tell"
// into "the business condition failed") and nothing would notice, because the
// rewrite would be a plain string or result assignment.
//
// This test scans the product source (non-test Go files) for callers of
// `validationeval.Decide` and requires each caller's file to be named in the
// design record's caller table. It reads text, not behavior: it cannot tell
// whether a caller carries the answer faithfully, only that the recorded set
// covers the callers that exist.

const (
	undecidedCallerSection  = "### 15.5.6 undecided を運ぶ呼出し側6"
	undecidedCallerDocPath  = "../../plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md"
	undecidedCallerScanRoot = "../../"
)

// skipPrefixes are the directories that are not product callers of the
// evaluator: the evaluator itself, generated targets, and the reference DSL
// plugin. Their `Decide(` occurrences are the definition or test-only callers.
//
// Deliberately NOT skipped: `internal/driver/validationread` (the real
// database's read path, a product caller) and `internal/modelcases` (the
// model verification library, also a caller). A previous version of this
// scan skipped both, which hid two of the recorded callers — the
// falsification check (removing one caller) passed while the record named
// callers the scan could not see.
var skipPrefixes = []string{
	"internal/semantic/validationeval/",
	"internal/semantic/validationgen/",
	"internal/codegen/",
	"reference/dsl-language-plugin/",
}

func TestEveryUndecidedCallerIsRecorded(t *testing.T) {
	record := readRecord(t)

	// The recorded caller files, taken from the section's table rows.
	recordedFiles := map[string]bool{}
	for _, line := range strings.Split(section(record, undecidedCallerSection), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		for _, name := range backtickedGoPaths(line) {
			recordedFiles[name] = true
		}
	}
	if len(recordedFiles) == 0 {
		t.Fatalf("the design record's %q section names no caller files", undecidedCallerSection)
	}

	callers := scanProductCallers(t)
	if len(callers) == 0 {
		t.Fatal("no product callers of validationeval.Decide were found")
	}

	for _, caller := range callers {
		if recordedFiles[caller] {
			continue
		}
		// A caller may live in a file that a recorded file's package shares;
		// match on the recorded path being a prefix of the caller path.
		covered := false
		for recorded := range recordedFiles {
			if strings.HasPrefix(caller, recorded) || strings.HasPrefix(recorded, caller) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		t.Errorf("the product caller %s is not named in the design record's caller table; an undecided answer carried to a new destination must be recorded there, or it could be rewritten into a decided answer unnoticed", caller)
	}
}

func readRecord(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(undecidedCallerDocPath))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func section(record, heading string) string {
	i := strings.Index(record, heading)
	if i < 0 {
		return ""
	}
	rest := record[i+len(heading):]
	if j := strings.Index(rest, "\n### "); j >= 0 {
		return record[i : i+len(heading)+j]
	}
	return record[i:]
}

// backtickedGoPaths returns the backticked fragments on the line that look like
// Go source paths under the repository.
func backtickedGoPaths(line string) []string {
	var out []string
	rest := line
	for {
		open := strings.Index(rest, "`")
		if open < 0 {
			return out
		}
		rest = rest[open+1:]
		close := strings.Index(rest, "`")
		if close < 0 {
			return out
		}
		fragment := rest[:close]
		rest = rest[close+1:]
		if strings.HasPrefix(fragment, "cmd/") || strings.HasPrefix(fragment, "internal/") || strings.HasPrefix(fragment, "tools/") {
			out = append(out, fragment)
		}
	}
}

// scanProductCallers returns the non-test product files that call
// `validationeval.Decide(`.
func scanProductCallers(t *testing.T) []string {
	t.Helper()
	var out []string
	root := filepath.FromSlash(undecidedCallerScanRoot)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Skip scratch and VCS noise; the scan is about the product tree.
			name := d.Name()
			if name == ".git" || name == ".scratch" || name == ".tmp" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		slash := filepath.ToSlash(path)
		for _, skip := range skipPrefixes {
			if strings.Contains(slash, skip) {
				return nil
			}
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		if !strings.Contains(text, "validationeval.Decide(") {
			return nil
		}
		caller := strings.TrimPrefix(slash, "../../")
		if strings.Contains(caller, "research/") {
			return nil
		}
		out = append(out, caller)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

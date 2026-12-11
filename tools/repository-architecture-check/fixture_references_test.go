package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// plan/fixtures/README.md states its own rule: "ファイルを移動・改名すると、
// どのワークフローも失敗せず黙って実行されなくなります。パスは変えません".
// Nothing checked that rule. The workflows and the health script name the
// fixture files by path, so a rename inside plan/fixtures/ (or a deleted
// verifier) turns a green job into a job that no longer runs the fixture — the
// job keeps passing because it never reaches the missing file, and only a
// future reader notices.
//
// This check reads the paths the repository actually names and asks whether
// each one exists. It does not run the fixtures and does not judge whether
// their expectations mean anything.

// fixturePathReference matches a fixture file named by path in a workflow or
// shell script, such as plan/fixtures/macro-m0/verify_cli.py. A bare
// plan/fixtures/<dir>/ path filter (trailing /**) is not a file reference and
// is not matched.
//
// The alternation lists the longer suffixes first: Go's regexp prefers the
// leftmost alternative, so `js` before `json` would cut every `.json` path at
// `.js` and report a file nobody named.
var fixturePathReference = regexp.MustCompile(`plan/fixtures/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+\.(py|json|mjs|js|md|sh)`)

// fixtureReferenceScopes are the files whose fixture references the check
// reads. Workflows name fixtures in path filters, blob checks and run steps;
// the health script names one directly.
func fixtureReferenceScopes(root string) ([]string, error) {
	var scopes []string
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	scopes = append(scopes, workflows...)
	health := filepath.Join(root, "tools", "repository-health-check.sh")
	if _, err := os.Stat(health); err == nil {
		scopes = append(scopes, health)
	}
	return scopes, nil
}

// checkFixtureReferences returns one message per referenced fixture file that
// does not exist under root.
func checkFixtureReferences(root string) ([]string, error) {
	scopes, err := fixtureReferenceScopes(root)
	if err != nil {
		return nil, err
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("no workflow files or health script found under %s", root)
	}
	var missing []string
	seen := make(map[string]bool)
	for _, scope := range scopes {
		raw, err := os.ReadFile(scope)
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(root, scope)
		for _, match := range fixturePathReference.FindAllString(string(raw), -1) {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(match))); err != nil {
				entry := fmt.Sprintf("%s: %s", filepath.ToSlash(rel), match)
				if seen[entry] {
					continue
				}
				seen[entry] = true
				missing = append(missing, entry)
			}
		}
	}
	sort.Strings(missing)
	return missing, nil
}

// TestEveryReferencedFixtureFileExists pins the rule plan/fixtures/README.md
// states. A missing file means a workflow or the health script names a fixture
// that no longer runs, which no other check reports.
func TestEveryReferencedFixtureFileExists(t *testing.T) {
	missing, err := checkFixtureReferences(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Fatalf("referenced fixture files are missing:\n%s\n"+
			"plan/fixtures/README.md says the paths must not change. Restore the file under the same path, "+
			"or update the workflow/script that names it in the same change.",
			strings.Join(missing, "\n"))
	}
}

// The check has to fail when a reference points at nothing, otherwise it
// cannot keep the rule true.
func TestFixtureReferenceCheckDetectsAMissingFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	workflow := "name: synthetic\non:\n  push:\n    branches: [main]\n"
	workflow += "jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n"
	workflow += "      - run: |\n          python3 -B plan/fixtures/absent-dir/verify_absent.py\n"
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "synthetic.yml"), []byte(workflow), 0o600); err != nil {
		t.Fatal(err)
	}

	missing, err := checkFixtureReferences(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 {
		t.Fatalf("missing = %v, want exactly the absent fixture", missing)
	}
	if !strings.Contains(missing[0], "plan/fixtures/absent-dir/verify_absent.py") {
		t.Fatalf("missing = %v, want the absent fixture path", missing)
	}

	// The same reference passes once the file exists at that exact path.
	if err := os.MkdirAll(filepath.Join(root, "plan", "fixtures", "absent-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plan", "fixtures", "absent-dir", "verify_absent.py"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	missing, err = checkFixtureReferences(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("a present fixture was reported missing: %v", missing)
	}
}

// A directory path filter (`plan/fixtures/<dir>/**`) is not a file reference
// and must not be reported as one.
func TestFixtureDirectoryFiltersAreNotFileReferences(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	workflow := "name: synthetic\non:\n  pull_request:\n    paths:\n      - 'plan/fixtures/dir-only/**'\n"
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "synthetic.yml"), []byte(workflow), 0o600); err != nil {
		t.Fatal(err)
	}
	missing, err := checkFixtureReferences(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("a directory filter was reported as a missing file: %v", missing)
	}
}

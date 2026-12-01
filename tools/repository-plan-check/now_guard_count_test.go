// This file checks the count plan/NOW.md states for a class of tests.
//
// The road-5 paragraph tells the reader that declaring languages in the
// reference Workspace would break the tests that assume it selects none:
//
//	`cmd/tei` には「参照Workspaceは言語を選んでいない」と仮定するガードが **29本**あり
//
// That number is a fact a reader acts on: #6507 was withdrawn because of it, and
// the next change is ordered so the migration lands before the reference
// Workspace gains a language. A test added or removed without updating the
// number would make the document state a count it no longer measures, and
// nothing else notices — the number is prose inside a table cell.
//
// The check counts the tests that carry the guard message and compares it with
// the number the document states. It reads two things: the Go test files for the
// guard, and NOW.md for the claim.
//
// The check does not judge whether the guard is the right design; it only keeps
// the stated count equal to the count that exists.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// languageGuardMessage is the sentence a test prints when the reference Workspace
// already selects a language, which is the assumption this count is about.
const languageGuardMessage = "already selects a language"

// statedGuardCountRe finds the number NOW.md states for that guard.
var statedGuardCountRe = regexp.MustCompile(`言語を選んでいない[^。\n]*?ガードが\s*(?:\*\*)?(\d+)本`)

// countLanguageGuardTests returns how many Go test files carry the guard message.
func countLanguageGuardTests(root string) (int, error) {
	dir := filepath.Join(root, "cmd", "tei")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	count := 0
	scanned := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		scanned++
		raw, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		if readErr != nil {
			return 0, readErr
		}
		if strings.Contains(string(raw), languageGuardMessage) {
			count++
		}
	}
	if scanned == 0 {
		return 0, errNoGuardTests
	}
	return count, nil
}

// statedGuardCount returns the number NOW.md states, and whether it states one.
func statedGuardCount(body string) (int, bool) {
	m := statedGuardCountRe.FindStringSubmatch(body)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

var errNoGuardTests = errorString("no Go test files in cmd/tei")

type errorString string

func (e errorString) Error() string { return string(e) }

// TestNowStatesTheRealGuardCount keeps NOW.md's claim about the language guard
// true. It has two arms:
//
//   - when the document states a count, that count must equal the measured one
//     (a count is prose in a table cell and goes stale without a signal);
//   - when the document states the claim without a count (it did from #6531 on),
//     the measured count must be non-zero, because "the guard is still there" is
//     false if the tests are gone.
//
// The second arm exists because a claim written without a number is easier to
// leave behind than one that has to be updated: the sentence survives, the
// tests may not.
func TestNowStatesTheRealGuardCount(t *testing.T) {
	root := filepath.Join("..", "..")
	actual, err := countLanguageGuardTests(root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "plan", "NOW.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkGuardClaim(nowLF(raw), actual); err != nil {
		t.Fatal(err)
	}
}

// checkGuardClaim distinguishes a measured zero from a missing claim.
// A completed migration must state its zero count; a residual-guard claim
// still requires a positive count. Removing the claim requires updating
// the check rather than silently disabling it.
func checkGuardClaim(body string, actual int) error {
	stated, ok := statedGuardCount(body)
	if ok {
		if stated != actual {
			return fmt.Errorf("plan/NOW.md: language guard count is %d, measured %d", stated, actual)
		}
		return nil
	}
	if strings.Contains(body, "言語を選んでいない前提のガードが今も残っている") {
		if actual == 0 {
			return fmt.Errorf("plan/NOW.md: residual language guards claimed, but none found")
		}
		return nil
	}
	return fmt.Errorf("plan/NOW.md: language guard claim not found; update this check when moving the claim")
}

// nowLF normalizes line endings so the pattern works on a CRLF checkout.
func nowLF(raw []byte) string {
	return strings.ReplaceAll(string(raw), "\r", "")
}

// The check has to fail when the count drifts: a fixture states a number the
// tests do not have.
func TestGuardCountDetectsAMismatch(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "cmd", "tei")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Two tests carry the guard.
	for i, name := range []string{"a_test.go", "b_test.go"} {
		body := "package main\n\n// " + languageGuardMessage + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = i
	}
	// The document says three.
	now := "| 5 | … 「参照Workspaceは言語を選んでいない」と仮定するガードが **3本**あり … |\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "NOW.md"), []byte(now), 0o600); err != nil {
		t.Fatal(err)
	}

	actual, err := countLanguageGuardTests(root)
	if err != nil {
		t.Fatal(err)
	}
	stated, ok := statedGuardCount(now)
	if !ok {
		t.Fatal("the fixture's claim was not read")
	}
	if !(stated == 3 && actual == 2) {
		t.Fatalf("stated=%d actual=%d, want 3 and 2", stated, actual)
	}
}

func TestGuardCountClaimTransitions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		claim  string
		actual int
		ok     bool
	}{
		{"explicit-zero", "言語を選んでいない前提のガードが **0本**", 0, true},
		{"reintroduced", "言語を選んでいない前提のガードが **0本**", 1, false},
		{"positive", "言語を選んでいない前提のガードが **3本**", 3, true},
		{"mismatch", "言語を選んでいない前提のガードが **3本**", 2, false},
		{"residual-positive", "言語を選んでいない前提のガードが今も残っている", 1, true},
		{"residual-zero", "言語を選んでいない前提のガードが今も残っている", 0, false},
		{"missing-zero", "別の変更", 0, false},
		{"missing-positive", "別の変更", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkGuardClaim(tc.claim, tc.actual)
			if (err == nil) != tc.ok {
				t.Fatalf("claim=%q actual=%d: got %v, want success=%t", tc.claim, tc.actual, err, tc.ok)
			}
		})
	}
}

func TestGuardCountCanMeasureZero(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "cmd", "tei")
	if _, err := countLanguageGuardTests(root); err == nil {
		t.Fatal("missing test directory was accepted")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := countLanguageGuardTests(root); err == nil {
		t.Fatal("empty test directory was accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "ordinary_test.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if actual, err := countLanguageGuardTests(root); err != nil || actual != 0 {
		t.Fatalf("actual=%d err=%v, want measured zero", actual, err)
	}
}

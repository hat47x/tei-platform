// This file keeps a committed merge conflict from reaching a reader.
//
// `plan/evidence/README.md` ended with `=======` and
// `>>>>>>> ec19344c66 (docs(evidence): ...)`: the leftovers of a conflict that was
// resolved by deleting the `<<<<<<<` line and committing the rest. A reader who
// lands there cannot tell whether the text above or below is the intended one,
// and the markers are visible garbage in a published document.
//
// The rule has to avoid a false positive that a plain "line starts with ====="
// test would report: THIRD_PARTY_NOTICES.txt uses runs of `=` as decorative
// separators on 11 lines. So a file is judged conflicted only when it holds a
// line that begins with `<<<<<<< ` or `>>>>>>> ` followed by a ref — those two
// forms carry the branch/commit text Git writes and never occur as decoration.
// The `=======` line is then reported only inside such a file, because on its own
// it is ambiguous with a separator.
//
// A line inside a `> ` blockquote is quoted text, not a marker.
package plancheck

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// conflictMarkerPrefixes are the two unambiguous marker forms.
var conflictMarkerPrefixes = []string{"<<<<<<< ", ">>>>>>> "}

// textFileExtensions are the file kinds this check reads.
var textFileExtensions = []string{
	".md", ".go", ".yml", ".yaml", ".json", ".sh", ".py", ".ps1", ".txt",
	".sql", ".tmpl", ".ts", ".js", ".mjs", ".c", ".h", ".css", ".html",
}

// conflictMarkersIn returns the 1-based line numbers of every marker line in a
// file that holds an unambiguous marker.
//
// The result is empty when the file has no `<<<<<<< ref` or `>>>>>>> ref` line,
// even if it contains decorative `=` runs.
func conflictMarkersIn(lines []string) []int {
	conflicted := false
	for _, line := range lines {
		if isQuotedProse(line) {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		for _, prefix := range conflictMarkerPrefixes {
			if strings.HasPrefix(trimmed, prefix) {
				conflicted = true
				break
			}
		}
	}
	if !conflicted {
		return nil
	}

	var numbers []int
	for i, line := range lines {
		if isQuotedProse(line) {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "<<<<<<< ") ||
			strings.HasPrefix(trimmed, ">>>>>>> ") ||
			trimmed == "=======" {
			numbers = append(numbers, i+1)
		}
	}
	return numbers
}

// conflictCandidateArgs asks git for the files that hold an unambiguous marker.
//
// The two patterns are the forms Git writes; `=======` alone is not asked for
// because decorative separators use it too.
var conflictCandidateArgs = []string{"grep", "-l", "-E", "^<<<<<<< |^>>>>>>> "}

// measureConflictMarkers returns one message per file that still holds a merge
// conflict.
//
// It asks `git grep` for candidates rather than reading every tracked file in Go:
// the same question took 258 s as a Go walk on this machine and 1.4 s through
// git, because git scans the index in one process. The decision about each
// candidate is still made by conflictMarkersIn, so the rule is unchanged.
func measureConflictMarkers(root string) ([]string, error) {
	out, err := runGitGrep(root, conflictCandidateArgs)
	if err != nil {
		return nil, err
	}

	var problems []string
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if rel == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		numbers := conflictMarkersIn(strings.Split(string(raw), "\n"))
		if len(numbers) == 0 {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s (lines %s)", rel, joinInts(numbers)))
	}
	sort.Strings(problems)
	return problems, nil
}

func hasTextExtension(name string) bool {
	for _, ext := range textFileExtensions {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

func joinInts(numbers []int) string {
	parts := make([]string, 0, len(numbers))
	for _, number := range numbers {
		parts = append(parts, fmt.Sprintf("%d", number))
	}
	return strings.Join(parts, ",")
}

// TestNoCommittedFileHoldsAMergeConflict reports every tracked file that still
// contains a merge conflict.
func TestNoCommittedFileHoldsAMergeConflict(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	problems, err := measureConflictMarkers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("%d 件のファイルにマージ衝突の痕跡が残っています:\n  %s\n"+
			"衝突を解消して commit してください（`=======` と `>>>>>>>` を残したまま統合しない）",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// A file with an unresolved conflict must be reported. Without this control the
// check could pass by never looking.
func TestConflictMarkerCheckReportsAConflict(t *testing.T) {
	dir := t.TempDir()
	body := "# a\n\n<<<<<<< HEAD\nleft\n=======\nright\n>>>>>>> feature\n"
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := measureConflictMarkers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("an unresolved conflict was not reported: %v", problems)
	}
	if !strings.Contains(problems[0], "a.md") {
		t.Fatalf("the message does not name the file: %v", problems)
	}
}

// A conflict whose opening marker was deleted — the shape actually committed to
// plan/evidence/README.md — must still be reported, because `>>>>>>> ref` is an
// unambiguous marker.
func TestConflictMarkerCheckReportsAMissingOpeningMarker(t *testing.T) {
	dir := t.TempDir()
	body := "# a\nleft\n=======\nright\n>>>>>>> ec19344c66 (docs: x)\n"
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := measureConflictMarkers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("a conflict with only the closing marker was not reported: %v", problems)
	}
}

// Decorative `=` runs are not a conflict. THIRD_PARTY_NOTICES.txt uses them as
// separators on 11 lines, so this control pins that they are not reported.
func TestConflictMarkerCheckIgnoresDecorativeSeparators(t *testing.T) {
	dir := t.TempDir()
	body := "# notices\n\n===========================\n\nA package\n\n===========================\n"
	if err := os.WriteFile(filepath.Join(dir, "NOTICES.txt"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := measureConflictMarkers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("decorative separators were reported as a conflict: %v", problems)
	}
}

// A marker line quoted inside a blockquote is prose about the markers, not a
// conflict.
func TestConflictMarkerCheckIgnoresQuotedMarkers(t *testing.T) {
	dir := t.TempDir()
	body := "# a\n\n> <<<<<<< HEAD は衝突の開始\n> =======\n> >>>>>>> branch は終了\n"
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := measureConflictMarkers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("quoted markers were reported as a conflict: %v", problems)
	}
}

// isQuotedProse reports whether a line is blockquote prose.
//
// A quoted line starts with "> " (marker plus space) or is a bare ">". A
// `>>>>>>> ref` conflict marker also starts with ">", so comparing against
// "> " rather than ">" keeps the marker visible.
func isQuotedProse(line string) bool {
	if line == ">" {
		return true
	}
	return strings.HasPrefix(line, "> ")
}

// runGitGrep runs `git grep` with the given arguments and returns its output.
//
// Exit 1 means "no match" and is not an error. A directory that is not a git
// repository (exit 128) is retried with --no-index, so the same scan works on a
// plain tree.
func runGitGrep(root string, args []string) ([]byte, error) {
	out, err, stderr := gitGrepOnce(root, args)
	if err == nil {
		return out, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return nil, nil
	}
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 128 && strings.Contains(stderr, "not a git repository") {
		noIndex := make([]string, 0, len(args)+1)
		noIndex = append(noIndex, args[0], "--no-index")
		noIndex = append(noIndex, args[1:]...)
		outNoIndex, errNoIndex, stderrNoIndex := gitGrepOnce(root, noIndex)
		if errNoIndex != nil {
			var noIndexExit *exec.ExitError
			if errors.As(errNoIndex, &noIndexExit) && noIndexExit.ExitCode() == 1 {
				return nil, nil
			}
			return nil, fmt.Errorf("git grep --no-index: %v\n%s", errNoIndex, stderrNoIndex)
		}
		return outNoIndex, nil
	}
	return nil, fmt.Errorf("git grep: %v\n%s", err, stderr)
}

// gitGrepOnce runs one `git grep` and returns its output, error and stderr.
func gitGrepOnce(root string, args []string) ([]byte, error, string) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	return out, err, stderr.String()
}

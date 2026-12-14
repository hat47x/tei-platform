package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The workspace-layout command names the kinds it assigns, and CONTRIBUTING
// publishes the same vocabulary so a reader can act on the verdict. Those two
// lists drifted once already: the command grew container/localstate/documented
// while the canonical table still named six kinds, which made the table's own
// claim that `-strict` can serve as a health step untrue. This check reads both
// sources and fails when they disagree, so the drift cannot come back silently.

// layoutKindConstants returns the values of the kind* constants in the layout
// command's source. It reads the source rather than a copy of the list so the
// expectation follows the command instead of a second hand-maintained list.
func layoutKindConstants(t *testing.T) []string {
	t.Helper()
	path := filepath.Join(repositoryRoot(t), "tools", "reference-workspace-layout", "main.go")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout command: %v", err)
	}
	// The constants are written `kindFoo = "foo"` in one const block.
	pattern := regexp.MustCompile(`kind[A-Za-z]+\s*=\s*"([a-z]+)"`)
	var kinds []string
	for _, match := range pattern.FindAllStringSubmatch(string(body), -1) {
		kinds = append(kinds, match[1])
	}
	if len(kinds) == 0 {
		t.Fatal("no kind constants found in the layout command; the source shape changed")
	}
	return kinds
}

// contributingLayoutKinds returns the kinds named in CONTRIBUTING's
// classification table: the table whose header cells are 種別 / 意味 / 規則.
// The rows are read from that table only, so a single-word first column in some
// other table does not enter this vocabulary.
func contributingLayoutKinds(t *testing.T) []string {
	t.Helper()
	path := filepath.Join(repositoryRoot(t), "CONTRIBUTING.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read CONTRIBUTING.md: %v", err)
	}
	kinds, found := layoutKindsInDocument(string(body))
	if !found {
		t.Fatal("the classification table (種別 / 意味 / 規則) was not found in CONTRIBUTING.md")
	}
	return kinds
}

// layoutKindsInDocument finds the classification table and returns the kinds in
// its first column. found is false when the header row is absent, which is a
// failure of its own: a reader would have no table to follow.
func layoutKindsInDocument(document string) ([]string, bool) {
	lines := strings.Split(strings.ReplaceAll(document, "\r\n", "\n"), "\n")
	rowPattern := regexp.MustCompile("^\\|\\s*`([a-z]+)`\\s*\\|")
	var kinds []string
	inTable := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inTable {
			if strings.HasPrefix(trimmed, "|") && strings.Contains(line, "種別") && strings.Contains(line, "規則") {
				inTable = true
			}
			continue
		}
		if !strings.HasPrefix(trimmed, "|") {
			break
		}
		if match := rowPattern.FindStringSubmatch(trimmed); match != nil {
			kinds = append(kinds, match[1])
		}
	}
	return kinds, inTable
}

// layoutKindVocabularyMismatch states what each side is missing. A mismatch that
// only says "not equal" leaves the reader to diff two lists by eye; naming the
// missing kinds on the side that lacks them says what to add and where.
func layoutKindVocabularyMismatch(command, document []string) []string {
	commandSet := map[string]bool{}
	for _, kind := range command {
		commandSet[kind] = true
	}
	documentSet := map[string]bool{}
	for _, kind := range document {
		documentSet[kind] = true
	}
	var missingInDocument, missingInCommand []string
	for _, kind := range command {
		if !documentSet[kind] {
			missingInDocument = append(missingInDocument, kind)
		}
	}
	for _, kind := range document {
		if !commandSet[kind] {
			missingInCommand = append(missingInCommand, kind)
		}
	}
	missingInDocument = uniqueSorted(missingInDocument)
	missingInCommand = uniqueSorted(missingInCommand)
	var problems []string
	if len(missingInDocument) > 0 {
		problems = append(problems, "kinds missing from CONTRIBUTING.md: "+strings.Join(missingInDocument, ", "))
	}
	if len(missingInCommand) > 0 {
		problems = append(problems, "kinds named in CONTRIBUTING.md but not assigned by the command: "+strings.Join(missingInCommand, ", "))
	}
	return problems
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// TestLayoutKindVocabularyMatchesContributing fails when the command assigns a
// kind the canonical table does not publish, or publishes a kind it never
// assigns.
func TestLayoutKindVocabularyMatchesContributing(t *testing.T) {
	problems := layoutKindVocabularyMismatch(layoutKindConstants(t), contributingLayoutKinds(t))
	if len(problems) > 0 {
		t.Fatalf("the layout vocabulary disagree:\n  %s", strings.Join(problems, "\n  "))
	}
}

// TestLayoutKindVocabularyCheckDetectsAMissingKind pins the detection itself: a
// check that cannot fail when a kind is dropped is not a check.
func TestLayoutKindVocabularyCheckDetectsAMissingKind(t *testing.T) {
	command := []string{"repo", "worktree", "container", "scratch"}
	document := []string{"repo", "worktree", "scratch"}
	problems := layoutKindVocabularyMismatch(command, document)
	if len(problems) != 1 || !strings.Contains(problems[0], "container") {
		t.Fatalf("problems = %v, want one problem naming container", problems)
	}
	if got := layoutKindVocabularyMismatch(command, command); len(got) != 0 {
		t.Fatalf("equal vocabularies reported problems: %v", got)
	}
}

// TestLayoutKindsInDocumentReadsOnlyTheClassificationTable pins that the parser
// reads the classification table and not a later single-word table row.
func TestLayoutKindsInDocumentReadsOnlyTheClassificationTable(t *testing.T) {
	document := strings.Join([]string{
		"# heading",
		"",
		"| 種別 | 意味 | 規則 |",
		"| --- | --- | --- |",
		"| `repo` | このチェックアウト | 対象外 |",
		"| `other` | 別リポジトリ | 置いてよい |",
		"",
		"| エントリ | 置き場所 |",
		"| --- | --- |",
		"| `products` | リポジトリの中 |",
	}, "\n")
	kinds, found := layoutKindsInDocument(document)
	if !found {
		t.Fatal("the classification table was not found")
	}
	if len(kinds) != 2 || kinds[0] != "repo" || kinds[1] != "other" {
		t.Fatalf("kinds = %v, want [repo other] and no rows from the later table", kinds)
	}
}

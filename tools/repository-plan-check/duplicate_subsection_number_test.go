// This check keeps numbered subsections addressable.
//
// A business reader follows a guide by its numbers: "§13.7 says ...". When a
// number appears twice in one document, the reference names two different parts
// and the reader cannot tell which one was meant. The guide carried two
// `### 13.7` sections (a derivation section and an ordering section) for a
// while, and no check named it.
//
// The check reads `docs/` only, because that is where a reader cites a number
// as a stable address. `plan/` records are history several sessions edit
// concurrently: a repository-wide run measured 42 repeated numbers there, most
// of them pre-existing, and a blanket rule would fail on content this check
// cannot judge rather than on a new defect.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// numberedSubsectionHeading matches a numbered subsection heading such as
// `### 13.7 title` or `#### 13.7.2 title`. The number is what a reader cites.
var numberedSubsectionHeading = regexp.MustCompile(`^(###+\s+)([0-9]+(?:\.[0-9]+)+)(\s.*)?$`)

// measureDuplicateSubsectionNumbers reports every document where one numbered
// subsection heading repeats.
//
// Headings inside fenced code blocks are skipped: a document may quote the
// broken shape it reports, and that quotation is not a heading.
func measureDuplicateSubsectionNumbers(root string) ([]string, int, error) {
	var problems []string
	documents := 0
	err := walkMarkdown(root, func(rel, text string) {
		documents++
		type occurrence struct {
			line  int
			level int
			text  string
		}
		seen := map[string][]occurrence{}
		inFence := false
		for i, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			match := numberedSubsectionHeading.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			seen[match[2]] = append(seen[match[2]], occurrence{line: i + 1, level: len(match[1]) - 1, text: strings.TrimSpace(line)})
		}
		var numbers []string
		for number := range seen {
			numbers = append(numbers, number)
		}
		sort.Slice(numbers, func(i, j int) bool {
			// Compare by the first occurrence so the report reads in document order.
			return seen[numbers[i]][0].line < seen[numbers[j]][0].line
		})
		for _, number := range numbers {
			occurrences := seen[number]
			if len(occurrences) < 2 {
				continue
			}
			var parts []string
			for _, o := range occurrences {
				parts = append(parts, fmt.Sprintf("%d 行目 `%s`", o.line, o.text))
			}
			problems = append(problems, fmt.Sprintf("%s: 番号 %s が %d 回（%s）",
				filepath.ToSlash(rel), number, len(occurrences), strings.Join(parts, "、")))

		}
	})
	return problems, documents, err
}

// TestMarkdownDocumentsHaveUniqueSubsectionNumbers reports every document under
// docs/ that numbers two different subsections the same way.
func TestMarkdownDocumentsHaveUniqueSubsectionNumbers(t *testing.T) {
	root := filepath.Join(repositoryRootFrom("..", ".."), "docs")
	problems, documents, err := measureDuplicateSubsectionNumbers(root)
	if err != nil {
		t.Fatal(err)
	}
	if documents == 0 {
		t.Fatal("no document was measured; the walk found nothing to judge")
	}
	if len(problems) > 0 {
		t.Errorf("%d 件の文書で小見出しの番号が重複しています:\n  %s\n"+
			"番号は読者が節を指すための名前です。同じ番号を二つの節に付けず、後ろの節を振り直してください",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// A document that numbers two subsections the same way must be reported.
// Without this control the check could pass by never looking.
func TestDuplicateSubsectionNumberCheckReportsADuplicate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# a\n\n### 1.1 first\n\nbody\n\n### 1.1 second\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, _, err := measureDuplicateSubsectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "番号 1.1 が 2 回") {
		t.Fatalf("problems = %v, want one report about 1.1", problems)
	}
}

// A quoted duplicate inside a fenced block is not a heading: an evidence record
// may quote the broken shape it reports.
func TestDuplicateSubsectionNumberCheckIgnoresQuotedHeadings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# a\n\n```\n### 1.1 first\n### 1.1 second\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, _, err := measureDuplicateSubsectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none for a quoted duplicate", problems)
	}
}

// Different numbers, and the same number at different depths, are not duplicates.
func TestDuplicateSubsectionNumberCheckAcceptsDistinctNumbers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# a\n\n### 1.1 first\n\n### 1.2 second\n\n#### 1.2.1 third\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, _, err := measureDuplicateSubsectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

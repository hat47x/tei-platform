// This file keeps a document's top-level section numbers unique.
//
// Two `## 13.` headings make `§13` ambiguous: a reader, and any generated section
// index, cannot tell which one is meant. Measured before this check existed: 11
// documents had a subsection written at the top level (`## 7.1`), which made the
// document look like it had 18 sections numbered 7, and 14 documents numbered
// their top-level sections and then started again at 1.
//
// The 11 were fixed by lowering the heading to `### N.M`: a subsection number
// belongs at subsection level, the heading text is unchanged, and the anchor
// number is unchanged (the anchor check reads `#{1,6}`). The 14 need a structural
// decision about the document, so they are listed with reasons below.
//
// A heading that starts with a date (`## 2026-11-09 ...`) is not a section number:
// its digit run is followed by a hyphen, not a dot, so it is not matched.
package plancheck

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// duplicateNumberAllowlist names the documents whose top-level numbers still
// repeat. Each entry is a decision to defer the renumbering, not a claim that the
// document is fine as it is. Remove an entry when the numbers are made unique.
var duplicateNumberAllowlist = []string{
	// Repeats the same 1..6 scheme for each SQLite path it measures; the
	// document is a record of separate measurements, not one narrative.
	"plan/evidence/STORAGE_TYPE_IS_NOT_A_PROVIDER_GUARANTEE_2026-12-07/README.md",
	// Two passes over one guide: the first reading, then the reading after the
	// guide was revised. Renumbering would break the correspondence between the
	// two passes, which is the point of the document.
	"docs/business-system-design-reading-guide.md",
	// Numbered additions appended beside an existing numbered list; the numbers
	// say which part an addition belongs to.
	"plan/design/HTTP_RESPONSE_DECISION_GRAPH_DESIGN.md",
	"plan/design/COMMAND_BOUNDARY_SAFETY_2026-11.md",
	"plan/design/ISSUE_TO_DESIGN_DOGFOOD_MVP_2026-11.md",
	"plan/design/RUNTIME_TARGET_BINARY_COMPOSITION_DESIGN.md",
	"plan/design/TEI_DESIGN_CONTEXT_TEST_HARNESS_INTEGRATION_2026-11.md",
	"plan/research/TECH_RESEARCH_INTEGRATION_2026-10.md",
	"plan/workstreams/TEI_PRODUCT_CRITICAL_PATH_2026-10.md",
	"plan/design/CRITICAL_LOWERING_CONTRACT_DESIGN.md",
	"plan/design/PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md",
	"plan/design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_ROLES_2026-11.md",
	"plan/workstreams/KNOWLEDGE_PORTABILITY_R0_BOUNDARY_2026-09.md",
}

// sectionNumberOfHeading reads the top-level section number from a `##` heading.
//
// `## 7. Title` gives "7" and `## 7.1 Title` gives "7.1", so the two forms are
// different numbers. A line that is not a numbered top-level heading reports false.
func sectionNumberOfHeading(line string) (string, bool) {
	if !strings.HasPrefix(line, "## ") {
		return "", false
	}
	rest := line[3:]
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 || end >= len(rest) || rest[end] != '.' {
		return "", false
	}
	number := rest[:end]
	// A sub-number, when present, is part of this heading's number.
	sub := end + 1
	subEnd := sub
	for subEnd < len(rest) && rest[subEnd] >= '0' && rest[subEnd] <= '9' {
		subEnd++
	}
	if subEnd > sub {
		return number + "." + rest[sub:subEnd], true
	}
	return number, true
}

// duplicateSectionNumbers returns the top-level numbers a document uses more than
// once, each with its count. Headings inside a fenced code block are skipped: a
// quoted heading is not a section.
func duplicateSectionNumbers(lines []string) map[string]int {
	counts := map[string]int{}
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		number, ok := sectionNumberOfHeading(line)
		if !ok {
			continue
		}
		counts[number]++
	}
	dups := map[string]int{}
	for number, count := range counts {
		if count > 1 {
			dups[number] = count
		}
	}
	return dups
}

// measureDuplicateSectionNumbers walks the repository and returns one entry per
// document that repeats a top-level section number.
func measureDuplicateSectionNumbers(root string) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			slash := filepath.ToSlash(rel)
			if entry.Name() == ".git" || entry.Name() == "node_modules" || slash == ".local" ||
				slash == "testdata" || strings.HasSuffix(slash, "/testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if dups := duplicateSectionNumbers(strings.Split(string(raw), "\n")); len(dups) > 0 {
			out[filepath.ToSlash(rel)] = dups
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// formatDuplicates renders one document's repeats as "13×2, 24×2".
func formatDuplicates(numberToCount map[string]int) string {
	numbers := make([]string, 0, len(numberToCount))
	for number := range numberToCount {
		numbers = append(numbers, number)
	}
	sort.Slice(numbers, func(i, j int) bool {
		if len(numbers[i]) != len(numbers[j]) {
			return len(numbers[i]) < len(numbers[j])
		}
		return numbers[i] < numbers[j]
	})
	parts := make([]string, 0, len(numbers))
	for _, number := range numbers {
		parts = append(parts, fmt.Sprintf("%s×%d", number, numberToCount[number]))
	}
	return strings.Join(parts, ", ")
}

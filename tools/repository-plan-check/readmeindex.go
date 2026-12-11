// This file checks that a directory README mentions every document in the
// directory (#2356).
//
// It only checks that each entry name appears in the README. It does not
// judge how the entry is described, and it does not read document states:
// a document's own header stays the source of its state.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// CheckReadmeMentionsEntries returns one message per entry of dir (other than
// README.md and hidden files) whose name does not appear in dir/README.md.
// A directory entry is matched by its name, with or without a trailing slash.
func CheckReadmeMentionsEntries(dir string) ([]string, error) {
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	text := string(readme)
	var problems []string
	for _, e := range entries {
		name := e.Name()
		if name == "README.md" || strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.Contains(text, name) {
			problems = append(problems, fmt.Sprintf("%s: README.md に載っていない", name))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// CheckReadmeIndexMentionsEntries is CheckReadmeMentionsEntries for a README
// that has been split into an index plus section files.
//
// It reads the names from the README **and from the Markdown files the README
// links to inside its own directory**, so an index may list a category and
// leave the entry names to the category file. That is what makes a split
// possible: the alternative is an index that repeats all 244 names, which keeps
// the file as long as the one it replaced.
//
// Only links that resolve to a file inside dir are followed. A link to a
// subdirectory (the tool's own directory) is not a section file and is skipped,
// and a page outside dir is skipped, so an index cannot pass by pointing at
// somewhere else.
//
// It also checks that every linked section exists and that a section table
// lists each direct entry at most once in its first column.
func CheckReadmeIndexMentionsEntries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, err
	}

	text := string(readme)
	sectionTexts, sectionProblems, err := readLinkedSectionFiles(dir)
	if err != nil {
		return nil, err
	}
	for _, sectionText := range sectionTexts {
		text += "\n" + sectionText
	}

	var problems []string
	for _, e := range entries {
		name := e.Name()
		if name == "README.md" || strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.Contains(text, name) {
			problems = append(problems, fmt.Sprintf("%s: README.md と索引の節のどちらにも載っていない", name))
		}
	}
	problems = append(problems, sectionProblems...)
	sort.Strings(problems)
	return problems, nil
}

// readLinkedSectionFiles returns the text of the linked Markdown sections and
// problems with their links or table entries.
func readLinkedSectionFiles(dir string) ([]string, []string, error) {
	var texts []string
	var problems []string
	targets, err := markdownLinkTargets(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, nil, err
	}
	for _, target := range targets {
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
			continue
		}
		if fragment := strings.Index(target, "#"); fragment >= 0 {
			target = target[:fragment]
		}
		if target == "" || !strings.HasSuffix(target, ".md") {
			continue
		}
		path := filepath.Clean(filepath.Join(dir, filepath.FromSlash(target)))
		// Only a file inside dir counts as a section file.
		rel, err := filepath.Rel(dir, path)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: 索引がリンクしているが実在しない", target))
			continue
		}
		texts = append(texts, string(content))
		problems = append(problems, duplicateIndexRows(dir, rel, string(content))...)
	}
	return texts, problems, nil
}

func duplicateIndexRows(dir, section, text string) []string {
	counts := make(map[string]int)
	var problems []string
	inFence := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		row, ok := strings.CutPrefix(line, "|")
		if inFence || !ok {
			continue
		}
		column, _, ok := strings.Cut(row, "|")
		match := docsPageLinkPattern.FindStringSubmatch(column)
		if !ok || match == nil {
			continue
		}
		rel, ok := resolveRepositoryPath(dir, filepath.ToSlash(section), match[1])
		if !ok || filepath.Dir(rel) != "." {
			continue
		}
		counts[rel]++
		if counts[rel] == 2 {
			problems = append(problems, fmt.Sprintf("%s: %s が同じ表の節に複数ある", filepath.ToSlash(section), rel))
		}
	}
	return problems
}

// CheckReadmeSectionCounts verifies the "（N件）" claim on each index line
// against the number of entry rows in the section file it links to. Nothing
// checked it, and it had drifted in five sections by 2026-12-10: a reader
// picking a category by size was reading a number nobody had verified.
func CheckReadmeSectionCounts(dir string) ([]string, error) {
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, err
	}
	var problems []string
	// - [label](readme-sections/<name>): description（N件）
	claim := regexp.MustCompile(`\(readme-sections/([^)]+\.md)\)[^\n]*?（(\d+)件）`)
	for _, m := range claim.FindAllStringSubmatch(string(readme), -1) {
		target := m[1]
		want, err := strconv.Atoi(m[2])
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: 件数の記載が読めない: %s", target, m[2]))
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash("readme-sections/"+target)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: 件数を照合できない: %v", target, err))
			continue
		}
		got := 0
		for _, line := range strings.Split(string(content), "\n") {
			if strings.HasPrefix(line, "| ") && strings.Contains(line, "](") {
				got++
			}
		}
		if got != want {
			problems = append(problems,
				fmt.Sprintf("readme-sections/%s: 索引の記載は %d件だが、実際は %d件", target, want, got))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

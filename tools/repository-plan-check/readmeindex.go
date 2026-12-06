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
	"sort"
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
// It also checks that every section file the index links to exists. A dead link
// in an index is the failure a split introduces, and the blanket relative-link
// check does not see it when the link is written from the section's own
// directory.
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
	sectionTexts, deadLinks, err := readLinkedSectionFiles(dir)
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
	problems = append(problems, deadLinks...)
	sort.Strings(problems)
	return problems, nil
}

// readLinkedSectionFiles returns the text of the Markdown files the README links
// to inside dir, plus one message per link that resolves to a missing file.
func readLinkedSectionFiles(dir string) ([]string, []string, error) {
	var texts []string
	var dead []string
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
			dead = append(dead, fmt.Sprintf("%s: 索引がリンクしているが実在しない", target))
			continue
		}
		texts = append(texts, string(content))
	}
	return texts, dead, nil
}

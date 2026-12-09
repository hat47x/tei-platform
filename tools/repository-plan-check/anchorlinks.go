// This file checks that an internal anchor link lands on a section that exists.
//
// A link like `../design/PLAN.md#13-source-designer` resolves to a file that
// exists, so the file-level link checks pass, but the reader still lands at the
// top of the page when the heading was renumbered or renamed. Measured: two
// links pointed at `#13-...` of a heading that had become §13 (spelling
// changed), and one pointed at `#10-...` of a heading that had become §11.
//
// Judging an arbitrary heading's fragment exactly means reimplementing GitHub's
// slug rule, including how it treats punctuation such as `・` inside Japanese
// headings. That rule is not documented to the detail this check needs, and a
// wrong approximation would report false failures on correct links. So the
// check judges the part that is unambiguous: a fragment that starts with a
// section number (`#10-...`, `#13-source...`, `#111-...`) must name a section
// number the target document actually has. Numbers are compared after dropping
// the dots, so §11.1 is `111` and §13 is `13`.
//
// A link whose path is empty (`](#13-...)`) is judged against the document that
// holds it: the target is the file itself. A heading that starts with a date
// (`## 2026-11-09 ...`) produces a numeric-looking prefix (`2026-11-09-...`) that
// is not a section number, so the prefix is only judged when it is at most three
// digits — section numbers are 1, 11, 111, 45, 447, while a year has four.
//
// A fragment with no leading section number is not judged: a heading like
// `## 結論` produces a slug this check cannot reproduce safely.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// anchorLinkPattern matches the destination of an inline markdown link.
var anchorLinkPattern = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// sectionNumberHeading matches an ATX heading that starts with a section
// number (`## 1. ...`, `### 11.1 ...`, `## 13. Source ...`).
var sectionNumberHeading = regexp.MustCompile(`^#{1,6}[ \t]+([0-9]+(?:\.[0-9]+)*)`)

// fragmentSectionNumber matches a fragment whose slug starts with a section
// number (`10-...`, `111-...`).
var fragmentSectionNumber = regexp.MustCompile(`^([0-9]+)-`)

// sectionNumbers returns the section numbers a document defines, dots removed.
func sectionNumbers(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	numbers := map[string]bool{}
	inFence := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		match := sectionNumberHeading.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		numbers[strings.ReplaceAll(match[1], ".", "")] = true
	}
	return numbers, nil
}

// anchorProblems returns one message per internal anchor link whose leading
// section number no heading in the target document has.
func anchorProblems(root string) ([]string, error) {
	var problems []string
	numberCache := map[string]map[string]bool{}
	err := walkMarkdown(root, func(rel, text string) {
		fromDir := directoryOf(rel)
		for _, line := range strings.Split(text, "\n") {
			for _, match := range anchorLinkPattern.FindAllStringSubmatch(line, -1) {
				target := match[1]
				if !strings.Contains(target, "#") || hasExternalScheme(target) {
					continue
				}
				path, fragment, _ := strings.Cut(target, "#")
				fragmentMatch := fragmentSectionNumber.FindStringSubmatch(fragment)
				if fragmentMatch == nil {
					continue
				}
				if len(fragmentMatch[1]) > 3 {
					// A four-digit prefix is a year in a slug, not a section number.
					continue
				}
				var resolved string
				if path == "" {
					// The link names a fragment of the document that holds it.
					resolved = rel
				} else {
					named, ok := resolveDocumentPath(root, fromDir, path)
					if !ok {
						continue // a missing file is reported by the link check
					}
					resolved = named
				}
				numbers, cached := numberCache[resolved]
				if !cached {
					found, numberErr := sectionNumbers(filepath.Join(root, filepath.FromSlash(resolved)))
					if numberErr != nil {
						return
					}
					numbers = found
					numberCache[resolved] = numbers
				}
				if !numbers[fragmentMatch[1]] {
					problems = append(problems, fmt.Sprintf("%s -> %s の節番号が無い", rel, target))
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(problems)
	return problems, nil
}

func hasExternalScheme(target string) bool {
	lowered := strings.ToLower(target)
	for _, scheme := range []string{"http://", "https://", "mailto:", "ftp://"} {
		if strings.HasPrefix(lowered, scheme) {
			return true
		}
	}
	return false
}

func directoryOf(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

// resolveDocumentPath resolves a link destination against the linking
// document's directory and reports whether it names a file in the repository.
func resolveDocumentPath(root, fromDir, target string) (string, bool) {
	joined := pathJoin(fromDir, target)
	if joined == "" || strings.HasPrefix(joined, "..") {
		return "", false
	}
	full := filepath.Join(root, filepath.FromSlash(joined))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return "", false
	}
	return joined, true
}

// pathJoin joins two slash-separated relative paths and cleans `..` segments
// without going above the repository root.
func pathJoin(dir, target string) string {
	var parts []string
	if dir != "" {
		parts = append(parts, strings.Split(dir, "/")...)
	}
	for _, segment := range strings.Split(target, "/") {
		switch segment {
		case "", ".":
			continue
		case "..":
			if len(parts) == 0 {
				return ".."
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, segment)
		}
	}
	return strings.Join(parts, "/")
}

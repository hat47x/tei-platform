// This file checks that every page under docs/ can be reached by following a
// markdown link from an entry document.
//
// docs/README.md states it is "読む順を示す抜粋であり、`docs/`の全ファイルを列挙
// したものではありません" — an excerpt, not a complete listing. That statement is
// honest, but nothing then checks the pages the excerpt leaves out. Two pages
// were measured to be reachable from no tracked Markdown file at all:
// docs/community.md and docs/plugin-linux-signer-admin-audit.md. A reader
// cannot find a page that nothing links to, and a page nothing links to is the
// first thing to rot.
//
// The check follows links transitively from the entry documents, so a page
// reached through another page counts. It only requires reachability, not a row
// in docs/README.md: a deliberately unlisted page is fine as long as something
// a reader starts from leads there.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// docsPageLinkPattern matches an inline markdown link destination. Anchors are
// stripped later; only the file matters for reachability.
var docsPageLinkPattern = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// docsReachabilityRoots are the documents a reader starts from. A page under
// docs/ has to be reachable from one of these, directly or through other pages.
var docsReachabilityRoots = []string{
	"README.md",
	"AGENTS.md",
	"CONTRIBUTING.md",
	"docs/README.md",
}

// docsPageProblems returns one message per page under docs/ that no chain of
// markdown links from the roots reaches.
func docsPageProblems(root string) ([]string, error) {
	pages, err := docsPages(root)
	if err != nil {
		return nil, err
	}
	reached := map[string]bool{}
	queue := append([]string(nil), docsReachabilityRoots...)
	seen := map[string]bool{}
	for len(queue) > 0 {
		rel := queue[0]
		queue = queue[1:]
		if seen[rel] {
			continue
		}
		seen[rel] = true
		targets, err := markdownLinkTargets(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, target := range targets {
			resolved, ok := resolveRepositoryPath(root, rel, target)
			if !ok {
				continue
			}
			reached[resolved] = true
			if strings.HasSuffix(resolved, ".md") {
				queue = append(queue, resolved)
			}
		}
	}
	var problems []string
	for _, page := range pages {
		if !reached[page] {
			problems = append(problems, page+": docs/ のどの入口からも辿れない")
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// docsPages lists every Markdown page under docs/, relative to root and slash
// separated.
func docsPages(root string) ([]string, error) {
	docsDir := filepath.Join(root, "docs")
	var pages []string
	err := filepath.WalkDir(docsDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		pages = append(pages, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(pages)
	return pages, nil
}

// markdownLinkTargets returns the destinations of the inline markdown links in
// one document. Links inside fenced code blocks are skipped: a document that
// quotes a link is not linking to it.
func markdownLinkTargets(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var targets []string
	inFence := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		for _, match := range docsPageLinkPattern.FindAllStringSubmatch(line, -1) {
			targets = append(targets, match[1])
		}
	}
	return targets, nil
}

// resolveRepositoryPath turns a link destination written in one document into a
// repository-relative path. External links, anchors, and paths that leave the
// repository are reported as not resolvable, so they cannot make a page look
// reachable.
func resolveRepositoryPath(root, fromRel, target string) (string, bool) {
	lowered := strings.ToLower(target)
	for _, scheme := range []string{"http://", "https://", "mailto:", "ftp://"} {
		if strings.HasPrefix(lowered, scheme) {
			return "", false
		}
	}
	if strings.HasPrefix(target, "#") {
		return "", false
	}
	path := strings.SplitN(target, "#", 2)[0]
	if path == "" {
		return "", false
	}
	joined := filepath.Clean(filepath.Join(filepath.Dir(fromRel), filepath.FromSlash(path)))
	if strings.HasPrefix(joined, "..") || filepath.IsAbs(joined) {
		return "", false
	}
	return filepath.ToSlash(joined), true
}

// docsPageProblemMessage is the one place the failure text is built, so the
// test and any future caller cannot drift apart.
func docsPageProblemMessage(problems []string) string {
	return fmt.Sprintf("docs/ の入口から辿れないページが %d 件あります:\n  %s",
		len(problems), strings.Join(problems, "\n  "))
}

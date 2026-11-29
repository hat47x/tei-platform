// This file checks the other direction of a directory README index: that every
// relative link the README writes resolves to something that exists.
//
// CheckReadmeMentionsEntries keeps an index from forgetting a document. This
// keeps it from naming one that is gone. The second direction was prose only:
// docs/README.md carried a `docs/audits/` row for a directory that does not
// exist, and tools/doc-reference-probe reported it as an unresolved warning for
// weeks. That probe states it is not a CI or integration condition, so the
// warning was free to stay. An index that names a missing document reads as a
// document that was lost rather than one that never existed, which sends the
// next agent looking for it.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// markdownLinkPattern matches an inline markdown link target. The label is not
// captured: only the destination matters here.
var markdownLinkPattern = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// CheckReadmeLinksResolve returns one message per relative markdown link in
// dir/README.md whose target does not exist on disk.
//
// A link to another place in the same repository resolves against the README's
// own directory, so `../gate/README.md` and `gate/README.md` are both checked.
// Links that carry only an anchor, and links to another host, are not relative
// paths and are left alone.
func CheckReadmeLinksResolve(dir string) ([]string, error) {
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, line := range strings.Split(string(readme), "\n") {
		for _, match := range markdownLinkPattern.FindAllStringSubmatch(line, -1) {
			target := match[1]
			if !isRelativeRepositoryLink(target) {
				continue
			}
			path := strings.SplitN(target, "#", 2)[0]
			if path == "" {
				continue
			}
			resolved := filepath.Clean(filepath.Join(dir, filepath.FromSlash(path)))
			if _, err := os.Lstat(resolved); err != nil {
				problems = append(problems, fmt.Sprintf("%s: README.md のリンク先が存在しない", target))
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// isRelativeRepositoryLink reports whether a markdown link destination is a path
// inside this repository rather than an anchor or another host.
func isRelativeRepositoryLink(target string) bool {
	if strings.HasPrefix(target, "#") {
		return false
	}
	for _, scheme := range []string{"http://", "https://", "mailto:", "ftp://"} {
		if strings.HasPrefix(strings.ToLower(target), scheme) {
			return false
		}
	}
	return !filepath.IsAbs(filepath.FromSlash(target))
}

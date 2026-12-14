// Command workspace-layout classifies every entry at the workspace root, so a
// reader can tell a GitHub repository from a scratch directory (#workspace-layout).
//
// The workspace root (the directory that holds the TEI checkout) accumulates
// entries from every session that has ever worked there. Observed in one
// workspace: 105 directories and 56 loose files, of which 74 were worktrees or
// clones of the same GitHub repository and 31 were scratch directories with no
// Git metadata at all. Nothing distinguished the two by looking, so an agent
// that wanted to know "which of these is the repository?" had to open each one.
//
// The classification is by Git metadata, which is the fact a reader needs:
//
//	repo      the TEI checkout this command ships with
//	worktree  a registered Git worktree of the TEI checkout
//	clone     a separate clone of the TEI repository (not a worktree)
//	other     a different Git repository
//	scratch   no Git metadata
//	file      a loose file at the root
//
// This command is read-only. It never removes, prunes, or writes anything; it
// prints a table and, with -json, the same facts as JSON. With -strict it exits
// 1 when an entry violates the layout rule, so a person or a health step can use
// it as a check.
//
// Usage:
//
//	go run ./tools/reference-workspace-layout [-workspace <dir>] [-json] [-strict]
//
// The workspace root defaults to the parent directory of this repository.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// kinds are the classifications this command assigns. The order is the order a
// reader cares about: the repository first, then the things that hold code,
// then the things that hold nothing.
const (
	kindRepo       = "repo"
	kindWorktree   = "worktree"
	kindContainer  = "container"
	kindClone      = "clone"
	kindOther      = "other"
	kindDocumented = "documented"
	kindLocalState = "localstate"
	kindScratch    = "scratch"
	kindFile       = "file"
)

// orientationFile names the workspace's own README. It sits beside the
// repositories so an agent that has just arrived can tell which directory is
// a checkout before it has opened one, and a file that does that is not
// detritus. The name is the convention a reader already knows from the inside
// of each repository.
//
// It is also the evidence for kindDocumented: the README is where the workspace
// states what belongs at the root, so an entry the README names is documented
// rather than debris. The check reads the README instead of hardcoding a list of
// project names, because a hardcoded list would go stale the day a new project
// is added.
const orientationFile = "README.md"

// mentionsEntry reports whether the workspace README names base as a directory
// at the root ("<base>/"). The trailing slash keeps a substring such as "algo"
// from matching "algocompose/", and the README's own links write paths that way,
// so the same text a reader follows is the evidence used here.
//
// The occurrence must also start at a path boundary. Without that check a short
// directory name can match the tail of another entry: "data/" contains "ta/",
// so a root directory named "ta" would be called documented by a README that
// only mentions "data/". Boundary characters are the ones a README puts before
// a path: whitespace, quote marks, table pipes, brackets, backticks, and "/".
func mentionsEntry(readme, base string) bool {
	needle := base + "/"
	offset := 0
	for {
		i := strings.Index(readme[offset:], needle)
		if i < 0 {
			return false
		}
		position := offset + i
		if position == 0 || isPathBoundary(readme[position-1]) {
			return true
		}
		offset = position + 1
	}
}

// isPathBoundary reports whether b can precede a path in the README's prose.
func isPathBoundary(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '(', '[', '`', '|', '"', '\'', '/', ':':
		return true
	}
	return false
}

// readOrientationFile returns the workspace README, or "" when there is none.
// A missing README is not an error: the workspace rule does not require one, and
// every entry keeps its undecorated classification when the evidence is absent.
func readOrientationFile(root string) string {
	data, err := os.ReadFile(filepath.Join(root, orientationFile))
	if err != nil {
		return ""
	}
	return string(data)
}

// recordFilePrefixes name workspace-root files that are durable records rather
// than scratch. A record is written to be read later by whoever arrives next,
// so it earns a root slot the same way README.md does; the check must not tell
// a reader to move the very log the rule is explained in. The prefix is
// matched against the base name so a dated record (TEI_REPO_HYGIENE_<date>.md)
// stays exempt when a later session starts a new one.
var recordFilePrefixes = []string{"TEI_REPO_HYGIENE"}

// scratchDirectory is the one place a scratch entry may live at the workspace
// root. Without this exemption the command reports .scratch/ itself as a
// scratch entry and tells the reader to move it into .scratch/, which is
// advice that cannot be followed.
const scratchDirectory = ".scratch"

// entry is one root entry and what it is.
type entry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Remote is the origin URL when the entry is a Git repository.
	Remote string `json:"remote,omitempty"`
	// Reason says why the entry violates the layout rule, or is empty when it
	// does not.
	Reason string `json:"reason,omitempty"`
}

// violation reports whether this entry breaks the layout rule.
func (e entry) violation() bool {
	return e.Reason != ""
}

// isRecordFile reports whether base is a durable workspace record, which is
// exempt for the same reason README.md is: the rule is explained in it.
func isRecordFile(base string) bool {
	for _, prefix := range recordFilePrefixes {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	return false
}

// classify decides what a root entry is, using only facts on disk: whether it
// has Git metadata, what its origin URL is, whether the TEI checkout registers
// it as a worktree, whether it holds registered worktrees beneath it, and
// whether the workspace README names it.
func classify(path string, isDir bool, teiRemotes map[string]bool, registered map[string]bool, containers map[string]bool, documented map[string]bool) entry {
	name := filepath.Base(path)
	if !isDir {
		// The workspace's orientation README and a dated workspace record are
		// the files that earn their root slot: one says which directory is a
		// checkout, the other is read by the next session.
		if name == orientationFile || isRecordFile(name) {
			return entry{Name: name, Kind: kindFile}
		}
		return entry{
			Name:   name,
			Kind:   kindFile,
			Reason: "a loose file at the workspace root; scratch files belong under .scratch/",
		}
	}
	// The sanctioned scratch directory is where the other scratch entries are
	// supposed to go, so it is not itself out of place.
	if name == scratchDirectory {
		return entry{Name: name, Kind: kindScratch}
	}

	gitDir := filepath.Join(path, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		// A directory that holds registered worktrees is a container, not
		// scratch: the workspace groups worktrees under a parent so the root
		// stays readable, and the parent itself is not a checkout. This is
		// decided from the worktree registry, not from the name.
		if containers[name] {
			return entry{Name: name, Kind: kindContainer}
		}
		// An entry the workspace README names is documented, not debris: the
		// README is where the workspace says what belongs at the root (it names
		// the research project it does not keep in Git, for example). The
		// evidence is the README's own text rather than a hardcoded name list.
		if documented[name] {
			return entry{Name: name, Kind: kindDocumented}
		}
		// A dot-directory is workspace-local tool or cache state (agent
		// config, build scratch, quarantines), the same convention that puts
		// .git and .scratch beside the checkouts. It is reported so a reader
		// still sees it, but it is not a working copy that belongs under
		// .scratch/. A visible-name directory with no Git metadata stays a
		// violation: that is the debris this command exists to name.
		if strings.HasPrefix(name, ".") {
			return entry{Name: name, Kind: kindLocalState}
		}
		return entry{
			Name:   name,
			Kind:   kindScratch,
			Reason: "no Git metadata; a directory that is not a repository belongs under .scratch/",
		}
	}

	remote := originURL(path)
	normalized := normalizeRemote(remote)
	entry := entry{Name: name, Remote: remote}
	switch {
	case registered[filepath.ToSlash(path)]:
		entry.Kind = kindWorktree
	case teiRemotes[normalized]:
		// A second clone of the TEI repository carries the same content as a
		// worktree but not the same branch bookkeeping: two clones can check out
		// the same branch, which a worktree cannot. This stays a violation even
		// when the README names it, because the hazard is the second checkout.
		entry.Kind = kindClone
		entry.Reason = "a separate clone of the TEI repository; use `git worktree add` so branches cannot collide"
	case documented[name]:
		// The workspace README names this entry, so it is documented rather
		// than debris. The check sits before the Git-based cases because a
		// documented project may or may not carry Git metadata (a prototype
		// kept as a local repository has Git but no origin).
		entry.Kind = kindDocumented
	case normalized != "":
		entry.Kind = kindOther
	default:
		entry.Kind = kindScratch
		entry.Reason = "git metadata without an origin remote; identify it or move it under .scratch/"
	}
	return entry
}

// originURL returns the origin remote of a repository, or "" when it has none.
func originURL(path string) string {
	out, err := exec.Command("git", "-C", path, "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// normalizeRemote reduces a clone URL to host/owner/name so an SSH and an HTTPS
// remote of the same repository compare equal.
func normalizeRemote(url string) string {
	if url == "" {
		return ""
	}
	url = strings.TrimSpace(url)
	url = strings.TrimSuffix(url, ".git")
	if strings.HasPrefix(url, "git@") {
		// git@github.com:owner/name
		at := strings.Index(url, "@")
		colon := strings.Index(url[at:], ":")
		if at >= 0 && colon >= 0 {
			host := url[at+1 : at+colon]
			rest := url[at+colon+1:]
			return host + "/" + rest
		}
	}
	for _, prefix := range []string{"https://", "http://", "ssh://"} {
		if strings.HasPrefix(url, prefix) {
			url = strings.TrimPrefix(url, prefix)
			// Drop a user name in ssh://git@host/...
			if at := strings.Index(url, "@"); at >= 0 && at < strings.Index(url, "/") {
				url = url[at+1:]
			}
			return url
		}
	}
	return url
}

// registeredWorktrees returns the absolute paths the TEI checkout registers as
// worktrees, **including the main worktree**.
//
// The main worktree has to be listed: this check is run from a worktree, and
// `git worktree list` states the main worktree first. Excluding it made the
// repository's own main checkout be classified as a separate clone and
// reported as a violation from inside every worktree (measured on
// 2026-12-06: `tei-platform` was reported as a clone while it was the
// registered main worktree). A check that condemns the canonical checkout
// cannot be the rule it claims to enforce.
func registeredWorktrees(repoRoot string) (map[string]bool, error) {
	out, err := exec.Command("git", "-C", repoRoot, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	paths := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "worktree ") {
			continue
		}
		path := strings.TrimPrefix(line, "worktree ")
		paths[filepath.ToSlash(filepath.Clean(path))] = true
	}
	return paths, nil
}

// worktreeContainers maps each root entry name that has a registered worktree
// beneath it to true. The workspace groups worktrees under a parent directory
// (tei-coord, tei-historical-runner-*), and that parent has no Git metadata of
// its own; without this set the parent is indistinguishable from scratch.
func worktreeContainers(root string, registered map[string]bool) map[string]bool {
	containers := map[string]bool{}
	rootSlash := filepath.ToSlash(filepath.Clean(root)) + "/"
	for path := range registered {
		cleaned := filepath.ToSlash(filepath.Clean(path))
		if !strings.HasPrefix(cleaned, rootSlash) {
			continue
		}
		rest := strings.TrimPrefix(cleaned, rootSlash)
		if i := strings.Index(rest, "/"); i > 0 {
			containers[rest[:i]] = true
		}
	}
	return containers
}

func main() {
	workspace := flag.String("workspace", "", "workspace root to inspect (default: the parent of this repository)")
	asJSON := flag.Bool("json", false, "print JSON instead of a table")
	strict := flag.Bool("strict", false, "exit 1 when an entry violates the layout rule")
	flag.Parse()

	repoRoot := ""
	if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		repoRoot = strings.TrimSpace(string(out))
	}
	root := *workspace
	if root == "" {
		if repoRoot == "" {
			fmt.Fprintf(os.Stderr, "error: cannot find the repository; pass -workspace\n")
			os.Exit(2)
		}
		root = filepath.Dir(repoRoot)
	}
	root = filepath.Clean(root)

	if _, err := os.Stat(root); err != nil {
		fmt.Fprintf(os.Stderr, "error: workspace %s: %v\n", root, err)
		os.Exit(2)
	}

	registered := map[string]bool{}
	if repoRoot != "" {
		registeredPaths, err := registeredWorktrees(repoRoot)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
		} else {
			registered = registeredPaths
		}
	}

	// The repository the entries are compared against is the one this command
	// ships with; every clone carrying its remote is the same code.
	teiRemotes := map[string]bool{}
	if repoRoot != "" {
		if url := originURL(repoRoot); url != "" {
			teiRemotes[normalizeRemote(url)] = true
		}
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read %s: %v\n", root, err)
		os.Exit(2)
	}

	containers := worktreeContainers(root, registered)
	// The README states what belongs at the root; an entry it names is
	// documented rather than debris.
	readme := readOrientationFile(root)
	documented := map[string]bool{}
	for _, dirent := range entries {
		if mentionsEntry(readme, dirent.Name()) {
			documented[dirent.Name()] = true
		}
	}

	var classified []entry
	for _, dirent := range entries {
		path := filepath.Join(root, dirent.Name())
		if !dirent.IsDir() && !strings.HasSuffix(dirent.Name(), "/") {
			// os.ReadDir reports the type directly; a symlink to a directory is
			// still a directory for this purpose.
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				classified = append(classified, classify(path, true, teiRemotes, registered, containers, documented))
				continue
			}
			classified = append(classified, classify(path, false, teiRemotes, registered, containers, documented))
			continue
		}
		classified = append(classified, classify(path, true, teiRemotes, registered, containers, documented))
	}

	sort.Slice(classified, func(i, j int) bool {
		if classified[i].Kind != classified[j].Kind {
			return kindOrder(classified[i].Kind) < kindOrder(classified[j].Kind)
		}
		return classified[i].Name < classified[j].Name
	})

	if *asJSON {
		payload := map[string]any{
			"workspace": root,
			"entries":   classified,
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(payload); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(2)
		}
	} else {
		printTable(root, classified)
	}

	if *strict {
		count := 0
		for _, e := range classified {
			if e.violation() {
				count++
			}
		}
		if count > 0 {
			fmt.Fprintf(os.Stderr, "\n%d entry(ies) violate the workspace layout rule\n", count)
			os.Exit(1)
		}
	}
}

// kindOrder sorts the table so the repository and the code-bearing entries come
// first and the scratch entries last.
func kindOrder(kind string) int {
	switch kind {
	case kindRepo:
		return 0
	case kindWorktree:
		return 1
	case kindContainer:
		return 2
	case kindClone:
		return 3
	case kindOther:
		return 4
	case kindDocumented:
		return 5
	case kindLocalState:
		return 6
	case kindScratch:
		return 7
	default:
		return 8
	}
}

func printTable(root string, entries []entry) {
	counts := map[string]int{}
	for _, e := range entries {
		counts[e.Kind]++
	}
	fmt.Printf("workspace: %s\n", root)
	fmt.Printf("entries: %d\n\n", len(entries))
	var kinds []string
	for kind := range counts {
		kinds = append(kinds, kind)
	}
	sort.Slice(kinds, func(i, j int) bool { return kindOrder(kinds[i]) < kindOrder(kinds[j]) })
	for _, kind := range kinds {
		fmt.Printf("  %-9s %d\n", kind, counts[kind])
	}
	fmt.Printf("\n%-9s %-46s %s\n", "KIND", "NAME", "REASON")
	for _, e := range entries {
		name := e.Name
		if len([]rune(name)) > 46 {
			name = string([]rune(name)[:45]) + "…"
		}
		fmt.Printf("%-9s %-46s %s\n", e.Kind, name, e.Reason)
	}
}

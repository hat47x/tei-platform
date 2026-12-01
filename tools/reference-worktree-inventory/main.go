// Command worktree-inventory lists every registered Git worktree of a
// repository with the facts a person needs before cleaning one up (#worktree).
//
// The repository has carried dozens of registered worktrees at once, and the
// cleanup rules (CONTRIBUTING.md "worktreeを増やしすぎない") cannot be applied
// safely with `git worktree list` alone: it says nothing about uncommitted
// changes, whether the branch already reached the base branch, or whether the
// worktree has unique commits that would be lost.
//
// This command is read-only. It never removes, prunes, or writes to any
// worktree; it prints a table and, with -json, the same facts as JSON.
//
// Usage:
//
//	go run ./tools/reference-worktree-inventory [-json] [-base origin/main] [-repo <path>]
//
// A worktree is reported as REMOVABLE only when all three hold:
//
//  1. its working tree is clean (no tracked, untracked, or ignored changes),
//  2. its HEAD is an ancestor of the base branch (nothing to lose), and
//  3. its path is not the main worktree.
//
// Everything else is KEEP with the reason spelled out, so a person can act.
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

// worktree is one registered worktree and the facts that decide what to do
// with it.
type worktree struct {
	Path     string `json:"path"`
	Branch   string `json:"branch"`
	Detached bool   `json:"detached"`
	Main     bool   `json:"main"`
	Head     string `json:"head"`
	Dirty    int    `json:"dirty"`
	Merged   bool   `json:"mergedIntoBase"`
	Unique   int    `json:"uniqueCommits"`
	Verdict  string `json:"verdict"`
	Reason   string `json:"reason"`
}

func main() {
	jsonOut := flag.Bool("json", false, "print the inventory as JSON")
	base := flag.String("base", "origin/main", "the branch a worktree's work must already have reached")
	repo := flag.String("repo", ".", "the repository to inspect")
	flag.Parse()

	worktrees, err := inventory(*repo, *base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "worktree-inventory:", err)
		os.Exit(1)
	}
	if *jsonOut {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(worktrees); err != nil {
			fmt.Fprintln(os.Stderr, "worktree-inventory:", err)
			os.Exit(1)
		}
		return
	}
	printTable(worktrees)
}

// inventory collects the facts for every worktree under repo.
func inventory(repo, base string) ([]worktree, error) {
	mainPath, err := gitOutput(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	mainRoot := filepath.Dir(strings.TrimSpace(mainPath))

	raw, err := gitOutput(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	entries := parsePorcelain(raw)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })

	for i := range entries {
		entry := &entries[i]
		if samePath(entry.Path, mainRoot) {
			entry.Main = true
		}
		dirty, err := dirtyCount(entry.Path)
		if err != nil {
			entry.Verdict = "KEEP"
			entry.Reason = "cannot read the working tree: " + err.Error()
			continue
		}
		entry.Dirty = dirty
		if entry.Head != "" {
			if _, err := gitOutput(entry.Path, "merge-base", "--is-ancestor", entry.Head, base); err == nil {
				entry.Merged = true
			}
			count, err := gitOutput(entry.Path, "rev-list", "--count", base+".."+entry.Head)
			if err == nil {
				fmt.Sscanf(strings.TrimSpace(count), "%d", &entry.Unique)
			}
		}
		entry.Verdict, entry.Reason = decide(*entry)
	}
	return entries, nil
}

// decide is the one place the removal rule lives, so the table and the JSON
// cannot disagree.
func decide(entry worktree) (string, string) {
	switch {
	case entry.Main:
		return "MAIN", "the main worktree is never removed by this tool"
	case entry.Dirty > 0:
		return "KEEP", fmt.Sprintf("%d uncommitted change(s)", entry.Dirty)
	case entry.Head == "":
		return "KEEP", "no HEAD recorded for this worktree"
	case !entry.Merged && entry.Unique > 0:
		return "KEEP", fmt.Sprintf("%d commit(s) not on the base branch", entry.Unique)
	case !entry.Merged:
		return "KEEP", "HEAD is not an ancestor of the base branch"
	default:
		return "REMOVABLE", "clean, and every commit is already on the base branch"
	}
}

// parsePorcelain turns `git worktree list --porcelain` into entries. The
// porcelain form is a blank-line separated record set with one key per line.
func parsePorcelain(raw string) []worktree {
	var entries []worktree
	var current *worktree
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			if current != nil {
				entries = append(entries, *current)
				current = nil
			}
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			if current != nil {
				entries = append(entries, *current)
			}
			current = &worktree{Path: value}
			continue
		}
		if current == nil {
			continue
		}
		switch key {
		case "HEAD":
			current.Head = value
		case "branch":
			current.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "detached":
			current.Detached = true
		}
	}
	if current != nil {
		entries = append(entries, *current)
	}
	return entries
}

// dirtyCount counts every change git reports, including ignored files, so a
// worktree holding only derived output is not mistaken for a clean one.
func dirtyCount(path string) (int, error) {
	out, err := gitOutput(path, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return 0, err
	}
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = dir
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s in %s: %w", strings.Join(args, " "), dir, err)
	}
	return string(output), nil
}

func samePath(a, b string) bool {
	left, err := filepath.Abs(a)
	if err != nil {
		left = a
	}
	right, err := filepath.Abs(b)
	if err != nil {
		right = b
	}
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}

func printTable(entries []worktree) {
	fmt.Printf("%-3s %-12s %-8s %-5s %-8s %s\n", "DIR", "VERDICT", "DIRTY", "MERGED", "BRANCH", "PATH")
	for _, entry := range entries {
		fmt.Printf("%-3s %-12s %-8d %-5t %-8s %s\n",
			strings.ToLower(string(map[bool]string{true: "MAIN", false: ""}[entry.Main])),
			entry.Verdict, entry.Dirty, entry.Merged, entry.Branch, entry.Path)
		if entry.Reason != "" {
			fmt.Printf("    reason: %s\n", entry.Reason)
		}
	}
	removable, keep := 0, 0
	for _, entry := range entries {
		if entry.Verdict == "REMOVABLE" {
			removable++
		} else {
			keep++
		}
	}
	fmt.Printf("\n%d worktree(s): %d removable, %d to keep\n", len(entries), removable, keep)
}

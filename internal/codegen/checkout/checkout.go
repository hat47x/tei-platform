// Package checkout observes the Git checkout a generation runs in, so the
// input record can name the commit it was made from and the changes that were
// not committed yet (#5774).
//
// The input record's Commit and Changes fields exist for this: a generation
// made from a working tree is not the same attempt as one made from a
// committed revision, and a reader cannot tell them apart unless the record
// says which.
//
// This package observes. It does not decide what a change means, and it never
// writes to the checkout.
package checkout

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/codegen/record"
)

// Observation is what one checkout looked like.
type Observation struct {
	// Commit is the commit the checkout was on. It is empty when the path is
	// not a Git checkout, which is not an error: a generation may run outside
	// any repository.
	Commit string
	// Changes are the uncommitted paths, sorted by path. A path whose bytes
	// are on disk has its digest; a deleted path has none.
	Changes []record.ChangedFile
}

// Observe reads the checkout at dir.
//
// It returns an empty observation when dir is not a Git checkout, so a caller
// outside a repository still gets a record. It refuses a directory that holds
// a checkout it cannot read: a checkout whose state is unknown must not be
// recorded as clean.
func Observe(ctx context.Context, dir string) (Observation, error) {
	if strings.TrimSpace(dir) == "" {
		return Observation{}, fmt.Errorf("observe a checkout: no directory was named")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return Observation{}, err
	}
	if _, err := os.Stat(root); err != nil {
		return Observation{}, err
	}
	commit, err := gitOutput(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		// A path that is not a checkout is not a failure: the record says
		// "no commit" and the caller decides whether that is acceptable.
		return Observation{}, nil
	}
	commit = strings.TrimSpace(commit)
	if !isCommitName(commit) {
		return Observation{}, fmt.Errorf("the checkout reported %q, which is not a commit name", commit)
	}
	// git reports paths relative to the top of the checkout, which may be
	// above the directory this call was given. The prefix says how to get
	// from that top to this directory, so a path can be read from here.
	prefix, err := gitOutput(ctx, root, "rev-parse", "--show-prefix")
	if err != nil {
		return Observation{}, fmt.Errorf("read the checkout's top: %w", err)
	}
	prefix = strings.TrimSpace(prefix)
	changes, err := changedFiles(ctx, root, prefix)
	if err != nil {
		return Observation{}, err
	}
	return Observation{Commit: commit, Changes: changes}, nil
}

// changedFiles lists the uncommitted paths of the directory dir, given the
// prefix that leads from the checkout's top to dir, and the digest of each
// path's bytes on disk.
//
// A path outside dir is left out: the caller asked what this directory saw,
// and a change elsewhere in the checkout is not one of them.
func changedFiles(ctx context.Context, dir, prefix string) ([]record.ChangedFile, error) {
	out, err := gitOutput(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("read the checkout's changes: %w", err)
	}
	var changes []record.ChangedFile
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if entry == "" {
			continue
		}
		if len(entry) < 4 {
			return nil, fmt.Errorf("the checkout reported a change it did not name: %q", entry)
		}
		code := entry[:2]
		path := entry[3:]
		// A rename or a copy is reported as two paths; the second one
		// follows in the next entry.
		if code[0] == 'R' || code[0] == 'C' {
			i++
		}
		state, err := changeState(code)
		if err != nil {
			return nil, err
		}
		// The recorded path is relative to the directory the caller named,
		// and a change elsewhere in the checkout is not one this directory
		// saw.
		relative, inside := strings.CutPrefix(path, prefix)
		if !inside {
			continue
		}
		if relative == "" {
			continue
		}
		change := record.ChangedFile{Path: filepath.ToSlash(relative), State: state}
		if state != record.ChangeDeleted {
			content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(relative)))
			if err != nil {
				return nil, fmt.Errorf("read the changed path %s: %w", relative, err)
			}
			sum := sha256.Sum256(content)
			change.SHA256 = "sha256:" + hex.EncodeToString(sum[:])
		}
		changes = append(changes, change)
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	if changes == nil {
		changes = []record.ChangedFile{}
	}
	return changes, nil
}

// changeState maps a porcelain status code onto the three states the input
// record knows. A code that names more than one state (a merge conflict, a
// path that is both added and modified) has no single answer here, so it is
// refused rather than reported as one of them.
func changeState(code string) (string, error) {
	added, modified, deleted := code[0] == 'A' || code[0] == '?', code[1] == 'M' || code[0] == 'M', code[0] == 'D' || code[1] == 'D'
	switch {
	case added && !modified && !deleted:
		return record.ChangeAdded, nil
	case modified && !added && !deleted:
		return record.ChangeModified, nil
	case deleted && !added && !modified:
		return record.ChangeDeleted, nil
	default:
		return "", fmt.Errorf("the checkout reported the change state %q, which this record does not name", code)
	}
}

// gitOutput runs one git command in dir and returns its standard output.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// The identity of the caller must not change what the checkout reports.
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// isCommitName reports whether text is a Git object name: SHA-1 or SHA-256.
func isCommitName(text string) bool {
	if len(text) != 40 && len(text) != 64 {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

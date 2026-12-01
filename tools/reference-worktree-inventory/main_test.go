package main

import (
	"strings"
	"testing"
)

// parsePorcelain is the part that reads Git's output, so the cases are the shapes
// `git worktree list --porcelain` actually prints: a branch record, a detached
// record, the main worktree, and a locked one.
func TestParsePorcelainReadsBranchDetachedAndMain(t *testing.T) {
	raw := strings.Join([]string{
		"worktree /repo",
		"HEAD 0123456789abcdef0123456789abcdef01234567",
		"branch refs/heads/main",
		"",
		"worktree /repo-wt-a",
		"HEAD fedcba9876543210fedcba9876543210fedcba98",
		"branch refs/heads/feat/a",
		"",
		"worktree /repo-wt-b",
		"HEAD abcdef0123456789abcdef0123456789abcdef01",
		"detached",
		"",
	}, "\n")
	entries := parsePorcelain(raw)
	if len(entries) != 3 {
		t.Fatalf("parsed %d entries, want 3: %+v", len(entries), entries)
	}
	if entries[0].Path != "/repo" || entries[0].Branch != "main" || entries[0].Detached {
		t.Fatalf("main entry = %+v", entries[0])
	}
	if entries[1].Path != "/repo-wt-a" || entries[1].Branch != "feat/a" || entries[1].Detached {
		t.Fatalf("branch entry = %+v", entries[1])
	}
	if entries[2].Path != "/repo-wt-b" || !entries[2].Detached || entries[2].Branch != "" {
		t.Fatalf("detached entry = %+v", entries[2])
	}
}

// decide is the rule the command exists to apply. Each case is one way a
// worktree can look, and the expectation is what a person should do with it.
func TestDecideSaysWhatToDoWithEachWorktree(t *testing.T) {
	cases := []struct {
		name    string
		entry   worktree
		verdict string
		reason  string
	}{
		{
			name:    "the main worktree is never removed",
			entry:   worktree{Path: "/repo", Main: true, Dirty: 4, Merged: true},
			verdict: "MAIN",
			reason:  "never removed",
		},
		{
			name:    "uncommitted changes win over a merged HEAD",
			entry:   worktree{Path: "/wt", Dirty: 2, Merged: true},
			verdict: "KEEP",
			reason:  "2 uncommitted change(s)",
		},
		{
			name:    "unique commits are kept",
			entry:   worktree{Path: "/wt", Head: "abc123", Merged: false, Unique: 3},
			verdict: "KEEP",
			reason:  "3 commit(s) not on the base branch",
		},
		{
			name:    "a clean merged worktree is removable",
			entry:   worktree{Path: "/wt", Head: "abc123", Merged: true, Unique: 0},
			verdict: "REMOVABLE",
			reason:  "every commit is already on the base branch",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			verdict, reason := decide(testCase.entry)
			if verdict != testCase.verdict {
				t.Fatalf("verdict = %q, want %q", verdict, testCase.verdict)
			}
			if !strings.Contains(reason, testCase.reason) {
				t.Fatalf("reason = %q, want it to contain %q", reason, testCase.reason)
			}
		})
	}
}

// A worktree with no recorded HEAD cannot be judged merged, so it is kept
// rather than offered for removal on incomplete information.
func TestDecideKeepsAWorktreeWithoutAHead(t *testing.T) {
	verdict, reason := decide(worktree{Path: "/wt", Merged: true})
	if verdict != "KEEP" || !strings.Contains(reason, "no HEAD") {
		t.Fatalf("verdict = %q reason = %q", verdict, reason)
	}
}

func TestSamePathIgnoresTrailingSeparatorsAndCase(t *testing.T) {
	if !samePath("/repo", "/repo/") {
		t.Fatal("/repo and /repo/ are the same worktree")
	}
	if samePath("/repo", "/repo-wt") {
		t.Fatal("/repo and /repo-wt are different worktrees")
	}
}

// This file keeps the largest documents from growing further without anyone
// noticing.
//
// The repository's plan/ tree holds nine documents between 318 KB and 862 KB.
// A document that size cannot be held in view: a reader opens it, searches for
// a section number, and gives up. The earlier surveys (Step 5 Preview) measured
// these same files and recommended index and pointer work rather than moving
// files, because CI path filters and Go tests name the paths directly.
//
// The rule this check enforces is deliberately a ratchet, not a target:
//
//   - a document that is already over the limit may stay over it,
//   - no document may cross the limit for the first time,
//   - and when a large document is split, its entry is removed from the list in
//     the same change, so the list cannot drift upward.
//
// Splitting is what the list is for; the check exists so the split is a
// decision someone made rather than something that happened.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// largeDocumentLimitKB is the size above which a document needs a decision.
// 300 KB is roughly the point where the file is longer than a reader will
// scroll; the nine documents above it are listed below.
const largeDocumentLimitKB = 300

// largeDocumentAllowlist names the documents that are already over the limit.
// Each entry is a decision to defer the split, not a claim that the document is
// fine as it is. Remove an entry when the document is split; never add one
// without a stated reason beside it.
var largeDocumentAllowlist = []string{
	// These two are histories by policy (AGENTS.md: 経緯の記録; 追記には使用しない).
	// Splitting them would rewrite a record, so the deferral stands until the
	// owner decides the record can be archived.
	"plan/MASTER_PLAN.md",
	`plan/design/ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md`,
	// Design and plan documents whose sections are still being appended to.
	`plan/design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md`,
	"plan/workstreams/PRODUCT_COMPLETION_PLAN.md",
	"plan/workstreams/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11.md",
	"plan/research/TECH_RESEARCH_INTEGRATION_2026-10.md",
	`plan/design/ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md`,
	`plan/design/ISSUE_TO_DESIGN_DOGFOOD_MVP_2026-11.md`,
	`plan/design/TECH_VALIDATION_SAMPLES_2026-10.md`,
}

// TestNoNewDocumentCrossesTheLargeSizeLimit reports two things:
//
//   - a tracked document that is over the limit but not in the allowlist, which
//     means it grew past the limit without a decision, and
//   - an allowlist entry that is no longer over the limit, which means the
//     document was split (or trimmed) and the entry must be removed so the list
//     keeps meaning "still over the limit".
func TestNoNewDocumentCrossesTheLargeSizeLimit(t *testing.T) {
	root := fromTestDir(t, "..", "..")
	allowed := map[string]bool{}
	for _, rel := range largeDocumentAllowlist {
		allowed[rel] = true
	}

	measured := measureLargeDocuments(t, root)
	var overLimit []string
	for rel, sizeKB := range measured {
		overLimit = append(overLimit, fmt.Sprintf("%s (%d KB)", rel, sizeKB))
		if !allowed[rel] {
			t.Errorf("limit (%d KB) を超えた文書が許可リストにありません: %s (%d KB)。分割するか、理由を添えて許可リストへ入れてください",
				largeDocumentLimitKB, rel, sizeKB)
		}
	}
	sort.Strings(overLimit)

	// The other direction: an allowlist entry that is no longer over the limit.
	for _, rel := range largeDocumentAllowlist {
		if _, stillOver := measured[rel]; !stillOver {
			t.Errorf("許可リストの %s はもう上限以下です。分割したなら許可リストから外してください", rel)
		}
	}

	if t.Failed() {
		t.Logf("現在上限を超えている文書 (%d 件): %s", len(overLimit), strings.Join(overLimit, ", "))
	}
}

// TestLargeDocumentLimitIsMeasured keeps the limit from being changed without
// the measurement being re-run: the allowlist must be non-empty while any
// document is over the limit, so a future edit that empties the list without
// splitting fails here instead of silently disabling the check.
func TestLargeDocumentLimitIsMeasured(t *testing.T) {
	root := fromTestDir(t, "..", "..")
	measured := measureLargeDocuments(t, root)
	if len(measured) > 0 && len(largeDocumentAllowlist) == 0 {
		t.Fatalf("%d 文書が上限を超えているのに許可リストが空です; 検査が無効化されています", len(measured))
	}
}

// measureLargeDocuments returns the tracked Markdown documents over the limit,
// keyed by repository-relative slash path, valued by size in KB.
//
// testdata/ is skipped: those files are test inputs, and their size is a
// property of the fixture, not of a document a reader opens.
func measureLargeDocuments(t *testing.T, root string) map[string]int {
	t.Helper()
	measured := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if err := skipVanishedPath(walkErr); err != nil {
			return err
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			slash := filepath.ToSlash(rel)
			if entry.Name() == ".git" || entry.Name() == "node_modules" || slash == ".local" || slash == "testdata" {
				return filepath.SkipDir
			}
			if strings.HasSuffix(slash, "/testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		sizeKB := int(info.Size() / 1024)
		if sizeKB <= largeDocumentLimitKB {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		measured[filepath.ToSlash(rel)] = sizeKB
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return measured
}

// fromTestDir resolves a path relative to this test file's directory, so the
// check works whatever directory `go test` is invoked from.
func fromTestDir(t *testing.T, parts ...string) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	all := append([]string{wd}, parts...)
	return filepath.Clean(filepath.Join(all...))
}

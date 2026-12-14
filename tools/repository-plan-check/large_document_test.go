package plancheck

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// largeDocumentAllowlist names the documents that are already over the limit.
// Each entry is a decision to defer the split, not a claim that the document is
// fine as it is. Remove an entry when the document is split; never add one
// without a stated reason beside it.
var largeDocumentAllowlist = []string{
	// These two are histories by policy (AGENTS.md: 経緯の記録; 追記には使用しない).
	// Splitting them would rewrite a record, so the deferral stands until the
	// owner decides the record can be archived.
	"plan/MASTER_PLAN.md",
	// BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11 grew past the limit on
	// 2026-12-13 when §102 (the derivation reasons and evaluated range) was
	// appended at 302 KB. The sections are a numbered record that cites each
	// other by number (§99 ↔ §102, §82.6 ↔ §101) and is navigated by the section
	// index; splitting it would break those cross-references. The deferral
	// stands while the decision-table lane keeps appending; revisit when the
	// lane's design record is closed.
	"plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md",
	// ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10 was split on 2026-12-06
	// into an index (73 KB) plus three files by date group (238/217/159 KB).
	// Its entry was removed here in the same change, as the deferral required.
	// Design and plan documents whose sections are still being appended to.
	// ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11 was split on 2026-12-07 at
	// §21/§40/§45: 187/198/74/128 KB. Its entry was removed in the same change.
	// PRODUCT_COMPLETION_PLAN was split on 2026-12-07: three heavy sections
	// (80/99/82 KB) moved to their own files, leaving 209 KB here. Its entry
	// was removed in the same change.
	// TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11 was split on 2026-12-07 at rounds
	// 49 and 112: 134/171/161 KB. Its entry was removed in the same change.
	// TECH_RESEARCH_INTEGRATION_2026-10 was split on 2026-12-07: §16 (135 KB,
	// the 2026-11-15 product-return section) moved to its own file, leaving
	// 233 KB. Its entry was removed in the same change.
	// ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11 was split on
	// 2026-12-07 at §28: 196 KB here, 134 KB in the companion file. Its entry
	// was removed in the same change.
	// ISSUE_TO_DESIGN_DOGFOOD_MVP_2026-11 was split on 2026-12-07: §15 (the
	// 2026-11-13 cross-cutting integration, 165 KB) moved to its own file,
	// leaving 161 KB here. Its entry was removed in the same change.
	// TECH_VALIDATION_SAMPLES_2026-10 was split on 2026-12-07: §4 (180 KB,
	// the per-sample design) moved to its own file, leaving 137 KB. Its entry
	// was removed in the same change.
}

// TestNoNewDocumentCrossesTheLargeSizeLimit reports two things:
//
//   - a tracked document that is over the limit but not in the allowlist, which
//     means it grew past the limit without a decision, and
//   - an allowlist entry that is no longer over the limit, which means the
//     document was split (or trimmed) and the entry must be removed so the list
//     keeps meaning "still over the limit".
func TestNoNewDocumentCrossesTheLargeSizeLimit(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	allowed := map[string]bool{}
	for _, rel := range largeDocumentAllowlist {
		allowed[rel] = true
	}

	measured, err := measureLargeDocuments(root)
	if err != nil {
		t.Fatal(err)
	}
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
	root := repositoryRootFrom("..", "..")
	measured, err := measureLargeDocuments(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(measured) > 0 && len(largeDocumentAllowlist) == 0 {
		t.Fatalf("%d 文書が上限を超えているのに許可リストが空です; 検査が無効化されています", len(measured))
	}
}

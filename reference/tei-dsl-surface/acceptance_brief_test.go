package dslsurface

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The acceptance brief carries a decision index (D1..D7) and one section per
// decision. This test keeps the two in step: a section added without an index
// row, or an index row without a section, fails here instead of leaving the
// material half-read.
func TestAcceptanceBriefIndexMatchesDecisionSections(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	text := string(raw)

	sectionsMissingRow, rowsMissingSection := decisionIndexProblems(text)
	if len(sectionsMissingRow) > 0 {
		t.Fatalf("decision section %s has no index row", sectionsMissingRow[0])
	}
	if len(rowsMissingSection) > 0 {
		t.Fatalf("index row %s has no decision section", rowsMissingSection[0])
	}
	if !strings.Contains(text, "最終確認日") {
		t.Fatalf("brief states no last-reviewed date")
	}
}

// Every decision is still undecided: the brief is material for an owner, not an
// accepted decision. A row that stops saying 未判断 must be reviewed with the
// section's evidence before this test is relaxed.
func TestAcceptanceBriefDecisionsRemainUndecided(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "## 判断材料の索引")
	if start < 0 {
		t.Fatalf("decision index section not found")
	}
	next := strings.Index(text[start+1:], "\n## ")
	if next < 0 {
		next = len(text) - start - 1
	}
	indexSection := text[start : start+1+next]
	rowPattern := regexp.MustCompile(`(?m)^\| (D[0-9]+) \| (.+) \|`)
	rows := 0
	for _, m := range rowPattern.FindAllStringSubmatch(indexSection, -1) {
		rows++
		if !containsAny(m[2], "未判断") {
			t.Fatalf("index row %s no longer reads as undecided: %s", m[1], m[2])
		}
	}
	if rows == 0 {
		t.Fatalf("no index rows found")
	}
}

func containsAny(text string, words ...string) bool {
	for _, word := range words {
		for i := 0; i+len(word) <= len(text); i++ {
			if text[i:i+len(word)] == word {
				return true
			}
		}
	}
	return false
}

// The one-page owner summary must cover every decision and point at the brief;
// a summary that drifts from the index would send a reader to the wrong place.
func TestOwnerSummaryCoversEveryDecision(t *testing.T) {
	summaryPath := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md")
	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md") {
		t.Fatalf("summary does not link the brief")
	}
	if !strings.Contains(text, "plan/NOW.md") {
		t.Fatalf("summary does not connect the NOW steps")
	}
	if !strings.Contains(text, "## 判断前確認（1コマンドずつ") {
		t.Fatalf("summary has no pre-decision confirmation section")
	}
	for _, command := range []string{"tei commands", "tei validate -workspace", "tei dsl -file"} {
		if !strings.Contains(text, command) {
			t.Fatalf("summary pre-decision section misses %q", command)
		}
	}
	if !strings.Contains(text, "## 判断を記録する書式（コピー用）") {
		t.Fatalf("summary has no decision-recording template")
	}
	for _, field := range []string{"決定日", "判断者", "選んだ選択肢", "受入条件の写し先"} {
		if !strings.Contains(text, field) {
			t.Fatalf("decision template misses %q", field)
		}
	}
	rowPattern := regexp.MustCompile(`(?m)^\| (D[0-9]+) \|`)
	seen := map[string]bool{}
	for _, m := range rowPattern.FindAllStringSubmatch(text, -1) {
		seen[m[1]] = true
	}
	for id := range map[string]bool{"D1": true, "D2": true, "D3": true, "D4": true, "D5": true, "D6": true, "D7": true} {
		if !seen[id] {
			t.Fatalf("owner summary misses %s", id)
		}
	}
}

// Each decision section must keep the three things a reader needs to decide:
// the current behaviour, the options, and either the question that must be
// answered or the acceptance conditions that would follow.
func TestEveryDecisionSectionKeepsItsParts(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	text := string(raw)
	startPattern := regexp.MustCompile(`(?m)^## (D[0-9]+)\.`)
	indexes := startPattern.FindAllStringSubmatchIndex(text, -1)
	if len(indexes) == 0 {
		t.Fatalf("no decision sections")
	}
	for i, loc := range indexes {
		id := text[loc[2]:loc[3]]
		end := len(text)
		if i+1 < len(indexes) {
			end = indexes[i+1][0]
		}
		body := text[loc[0]:end]
		if !strings.Contains(body, "現状") {
			t.Fatalf("%s states no current behaviour", id)
		}
		if !strings.Contains(body, "選択肢") {
			t.Fatalf("%s states no options", id)
		}
		if !strings.Contains(body, "判断に必要な問い") && !strings.Contains(body, "受入条件") && !strings.Contains(body, "確認事項") {
			t.Fatalf("%s states neither the deciding question nor acceptance conditions", id)
		}
		if !strings.Contains(body, "決めない場合") {
			t.Fatalf("%s states no consequence of leaving it undecided", id)
		}
	}
}

// The decision-acceptance drafts must stay in step with the decisions: every D
// gets a draft section that names a test to add and links the brief.
func TestDecisionAcceptanceDraftsCoverEveryDecision(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read drafts: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md") {
		t.Fatalf("drafts do not link the brief")
	}
	startPattern := regexp.MustCompile(`(?m)^## (D[0-9]+)`)
	indexes := startPattern.FindAllStringSubmatchIndex(text, -1)
	seen := map[string]bool{}
	for i, loc := range indexes {
		id := text[loc[2]:loc[3]]
		end := len(text)
		if i+1 < len(indexes) {
			end = indexes[i+1][0]
		}
		body := text[loc[0]:end]
		seen[id] = true
		if !strings.Contains(body, "Test") {
			t.Fatalf("%s names no test to add", id)
		}
		if !strings.Contains(body, "期待") {
			t.Fatalf("%s states no expectation", id)
		}
		if !strings.Contains(body, "変更対象") {
			t.Fatalf("%s states no files to change", id)
		}
		if !strings.Contains(body, "置換対象") {
			t.Fatalf("%s names no existing test to replace", id)
		}
		if !strings.Contains(body, "維持") {
			t.Fatalf("%s names no test to keep", id)
		}
	}
	for _, id := range []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"} {
		if !seen[id] {
			t.Fatalf("drafts miss %s", id)
		}
	}
}

// The drafts must state the execution order: which decisions are independent,
// which are chained, and that decisions touching the same file are not run in
// parallel. Every D must appear in the order section.
func TestDecisionDraftsStateTheExecutionOrder(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read drafts: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "## 実行順序")
	if start < 0 {
		t.Fatalf("drafts state no execution order")
	}
	order := text[start:]
	for _, id := range []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"} {
		if !strings.Contains(order, id) {
			t.Fatalf("execution order misses %s", id)
		}
	}
	if !strings.Contains(order, "並列実行しない") {
		t.Fatalf("execution order does not state the file-conflict rule")
	}
}

// One document owns the PASS count: the evidence record. The checklist, the
// brief and the owner summary must repeat the same number, so a test round that
// updates one file cannot leave the others claiming an older count.
func TestPassCountIsConsistentAcrossRecords(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "..", rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}
	count := func(doc, pattern, rel string) int {
		t.Helper()
		re := regexp.MustCompile(pattern)
		m := re.FindStringSubmatch(doc)
		if m == nil {
			t.Fatalf("%s has no PASS count matching %q", rel, pattern)
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return n
	}

	evidenceRel := filepath.Join("plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13", "README.md")
	checklistRel := filepath.Join("plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13", "ACCEPTANCE_CHECKLIST.md")
	briefRel := filepath.Join("plan", "design", "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md")
	summaryRel := filepath.Join("plan", "design", "DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md")

	want := count(read(evidenceRel), "`"+"--- PASS` は([0-9]+)件", evidenceRel)
	for _, doc := range []struct {
		rel     string
		pattern string
	}{
		{checklistRel, "\\*\\*([0-9]+) PASS\\*\\*"},
		{briefRel, "reference ([0-9]+) PASS"},
		{summaryRel, "reference ([0-9]+) PASS"},
	} {
		got := count(read(doc.rel), doc.pattern, doc.rel)
		if !passCountsAgree(want, got) {
			t.Fatalf("%s says %d PASS; the evidence record says %d", doc.rel, got, want)
		}
	}
}

// The evidence record must state the one-command zero-difference check, so a
// reviewer can reproduce the counts without reading scattered procedures.
func TestEvidenceStatesTheZeroDifferenceCommand(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13", "README.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read evidence: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "差分ゼロ確認の1コマンド") {
		t.Fatalf("evidence states no zero-difference command")
	}
	for _, command := range []string{"go run ./cmd/tei ael check", "go test ./reference/... -count=1 -timeout 25m", "go test ./cmd/tei -run", "go test ./tools/repository-plan-check"} {
		if !strings.Contains(text, command) {
			t.Fatalf("evidence command list misses %q", command)
		}
	}
}

// The post-decision procedure must cover every decision, name a branch per PR,
// and keep the AEL and count rules that the worktree already enforces.
func TestPostDecisionProcedureCoversTheDecisions(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read procedure: %v", err)
	}
	text := string(raw)
	for _, id := range []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"} {
		if !strings.Contains(text, id) {
			t.Fatalf("post-decision procedure misses %s", id)
		}
	}
	for _, word := range []string{"ブランチ", "PR単位", "ael check", "PASS数が一致", "未判断"} {
		if !strings.Contains(text, word) {
			t.Fatalf("post-decision procedure misses %q", word)
		}
	}
	if !strings.Contains(text, "DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md") {
		t.Fatalf("post-decision procedure does not link the drafts")
	}
}

// The remaining-work split must keep the three buckets and every decision, so a
// reader can see what is possible here, what waits for the owner, and what waits
// for an environment.
func TestRemainingWorkSplitsTheThreeBuckets(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_REMAINING_WORK_2026-12-15.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read remaining work: %v", err)
	}
	text := string(raw)
	for _, heading := range []string{"## A. 本worktreeで可能", "## B. Owner判断が前提", "## C. 環境・合意が前提"} {
		if !strings.Contains(text, heading) {
			t.Fatalf("remaining work misses %q", heading)
		}
	}
	for _, id := range []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"} {
		if !strings.Contains(text, id) {
			t.Fatalf("remaining work misses %s", id)
		}
	}
	if !strings.Contains(text, "NOT RUN") {
		t.Fatalf("remaining work does not keep the NOT RUN items visible")
	}
	if !strings.Contains(text, "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md") {
		t.Fatalf("remaining work does not link the brief")
	}
	for _, command := range []string{"go run ./cmd/tei ael check", "go test ./tools/repository-plan-check", "tei dsl -workspace", "tei validate -workspace"} {
		if !strings.Contains(text, command) {
			t.Fatalf("remaining work names no concrete command %q for its A items", command)
		}
	}
}

// decisionIndexProblems compares the decision sections with the index rows and
// returns both directions of mismatch. The live test reads the real brief; a
// synthetic test below shows that either mismatch is actually reported.
func decisionIndexProblems(text string) (sectionsMissingRow, rowsMissingSection []string) {
	sectionPattern := regexp.MustCompile(`(?m)^## (D[0-9]+)\.`)
	indexPattern := regexp.MustCompile(`(?m)^\| (D[0-9]+) \|`)
	sections := map[string]bool{}
	for _, m := range sectionPattern.FindAllStringSubmatch(text, -1) {
		sections[m[1]] = true
	}
	indexed := map[string]bool{}
	for _, m := range indexPattern.FindAllStringSubmatch(text, -1) {
		indexed[m[1]] = true
	}
	for id := range sections {
		if !indexed[id] {
			sectionsMissingRow = append(sectionsMissingRow, id)
		}
	}
	for id := range indexed {
		if !sections[id] {
			rowsMissingSection = append(rowsMissingSection, id)
		}
	}
	return sectionsMissingRow, rowsMissingSection
}

// The index guard is exercised with synthetic briefs: a section without a row
// and a row without a section must both be reported, and a consistent brief
// must report nothing.
func TestDecisionIndexProblemsFires(t *testing.T) {
	const consistent = "## 判断材料の索引\n\n| D1 | x |\n| D2 | y |\n\n## D1. one\n\n## D2. two\n"
	if a, b := decisionIndexProblems(consistent); len(a) != 0 || len(b) != 0 {
		t.Fatalf("consistent brief reported %v %v", a, b)
	}

	const sectionOnly = "## 判断材料の索引\n\n| D1 | x |\n\n## D1. one\n\n## D2. two\n"
	a, b := decisionIndexProblems(sectionOnly)
	if len(a) != 1 || a[0] != "D2" || len(b) != 0 {
		t.Fatalf("section without row reported %v %v", a, b)
	}

	const rowOnly = "## 判断材料の索引\n\n| D1 | x |\n| D3 | z |\n\n## D1. one\n"
	a, b = decisionIndexProblems(rowOnly)
	if len(a) != 0 || len(b) != 1 || b[0] != "D3" {
		t.Fatalf("row without section reported %v %v", a, b)
	}
}

// passCountsAgree is the comparison the evidence check makes; a synthetic test
// shows that a stale number is reported instead of passed.
func passCountsAgree(want, got int) bool { return want == got }

func TestPassCountMismatchFires(t *testing.T) {
	if !passCountsAgree(396, 396) {
		t.Fatalf("equal counts reported as a mismatch")
	}
	if passCountsAgree(396, 395) {
		t.Fatalf("a stale count was accepted")
	}
}

// The reliability page lists the guards and how each is shown to fire. Every
// detection exercise named there must exist as a test in this package or in
// cmd/tei, so the page cannot cite a guard that was never exercised.
func TestReliabilityPageNamesTheDetectionExercises(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read reliability page: %v", err)
	}
	text := string(raw)
	named := regexp.MustCompile("`Test[A-Za-z0-9_]+`").FindAllString(text, -1)
	if len(named) < 25 {
		t.Fatalf("reliability page names only %d tests; the guard list is thinner than the verified claims", len(named))
	}
	defined := map[string]bool{}
	for _, dir := range []string{".", filepath.Join("..", "..", "cmd", "tei"), filepath.Join("..", "..", "tools", "repository-plan-check")} {
		if err := collectTests(dir, defined); err != nil {
			t.Fatalf("collect tests in %s: %v", dir, err)
		}
	}
	var missing []string
	for _, quoted := range named {
		name := strings.Trim(quoted, "`")
		if !defined[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("reliability page names tests that do not exist: %v", missing)
	}
}

// The reliability page maps each guard to an evidence section. The cited
// sections must exist in the evidence record, so a reader can follow the page to
// the measurement instead of trusting the page alone.
func TestReliabilityPageMapsGuardsToEvidenceSections(t *testing.T) {
	pagePath := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md")
	raw, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatalf("read reliability page: %v", err)
	}
	page := string(raw)
	if !strings.Contains(page, "## 実測節への対応") {
		t.Fatalf("reliability page has no evidence mapping section")
	}
	evidencePath := filepath.Join("..", "..", "plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13", "README.md")
	evidenceRaw, err := os.ReadFile(evidencePath)
	if err != nil {
		t.Fatalf("read evidence: %v", err)
	}
	evidence := string(evidenceRaw)

	sectionPattern := regexp.MustCompile(`§(2\.[0-9]+)`)
	cited := sectionPattern.FindAllStringSubmatch(page, -1)
	if len(cited) < 8 {
		t.Fatalf("reliability page cites only %d evidence sections", len(cited))
	}
	for _, m := range cited {
		if !strings.Contains(evidence, "### "+m[1]+" ") {
			t.Fatalf("evidence has no section %q cited by the reliability page", m[1])
		}
	}
}

// The delegation record must keep both halves: reports that were adopted (after
// re-measurement) and reports that failed and were taken over. A record that
// lists only successes would overstate what delegation contributed.
func TestDelegationRecordListsBothHalves(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "## 委任の実測")
	if start < 0 {
		t.Fatalf("ledger has no delegation record")
	}
	record := text[start:]
	for _, word := range []string{"採用した報告", "無報告/失敗", "再測定"} {
		if !strings.Contains(record, word) {
			t.Fatalf("delegation record misses %q", word)
		}
	}
	// Name at least one adopted report and one failed report.
	if !strings.Contains(record, "read-musubi-map") || !strings.Contains(record, "impl-more-diag-cases") {
		t.Fatalf("delegation record does not name representative reports")
	}
}

// The delegation cost/benefit record and the continuation policy must be present
// and specific: read-only delegations only, take over failures, re-measure
// reports. A record without a policy would leave the next round guessing.
func TestDelegationPolicyIsRecorded(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	start := strings.Index(string(raw), "## 委任の費用対効果と継続方針")
	if start < 0 {
		t.Fatalf("ledger has no cost/benefit policy for delegation")
	}
	record := string(raw)[start:]
	for _, word := range []string{"採用率", "読み取り専用", "親が行う", "再測定", "引き取り"} {
		if !strings.Contains(record, word) {
			t.Fatalf("delegation policy misses %q", word)
		}
	}
}

// D5 and D6 can be examined before the owner decides: the brief must name the
// CLI invocation that lists the affected declarations for each.
func TestDecisionOptionsCanBeEnumeratedFromTheCLI(t *testing.T) {
	path := filepath.Join("..", "..", "plan", "design", "DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"tei dsl -file fixtures/sales.partial.dsl -check-projectability",
		"tei dsl -file fixtures/aggregates.demo.dsl -check-projectability",
		"tei validate -workspace",
		"tei dsl -file fixtures/concepts.demo.dsl -project",
		"tei commands",
		"tei dsl -file fixtures/data-table-columns.tei.md -project-native",
		"tei dsl -file fixtures/sales.demo.dsl -script",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("brief does not name %q", want)
		}
	}
}

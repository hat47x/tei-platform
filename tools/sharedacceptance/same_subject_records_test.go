package sharedacceptance

import (
	"encoding/json"
	"testing"

	"tei/tools/internal/changeanalysis"
)

// #4558 S2の移植試験。台帳に既にある決定のうち、この決定が触れるSubjectと同じ
// Subjectへ触れたもの、および同じ候補fingerprintを持つものを、Decisionは情報として
// 載せる。拒否はしない。
//
// E2の動機: 同じ候補をrejectして記録した後、前のreviewでacceptすると、台帳には
// 同じ候補fingerprintのrejectedとacceptedが並ぶ。時刻も連番も無いため前後は
// 決められない。accepted Decisionがrejected記録へ触れられるのは、読み手が
// 両方を見るためであり、受理を覆すものではない。

// TestSameSubjectRecordsListTheRejectedTwinOfAnAcceptedCandidateは、
// 同じ候補をrejectしてからacceptすると、accepted DecisionのSameSubjectRecordsに
// rejected記録が載ることを固定する。受理自体は覆らない（E1の仕様: 受理される）。
func TestSameSubjectRecordsListTheRejectedTwinOfAnAcceptedCandidate(t *testing.T) {
	dir := scratchWorkspace(t)
	revision := revisionOfDir(t, dir)
	candidate := unitPriceCandidate(revision)
	path := candidateFile(t, candidate)

	// 1. rejectして台帳にrejected記録を残す。
	code, _, errOut := cliRun(t, "reject", "-workspace", dir, "-candidate", path, "-reason", "下書きの受理を退ける")
	if code != 0 {
		t.Fatalf("reject code=%d err=%s", code, errOut)
	}

	// 2. 同じ候補を、reject前に取ったreviewでacceptする。BaseModelRevisionは
	// rejectでも変化しないため、同じrevisionの候補がそのまま使える。
	fingerprint := reviewFingerprintViaCLI(t, dir, path)
	accepted := acceptWithFingerprintViaCLI(t, dir, path, fingerprint)

	// 3. 受理は覆らない（E1の仕様: 受理される）。
	if accepted.Decision != "accepted" {
		t.Fatalf("decision=%q; reject済みの同じ候補でも受理は覆らないのが仕様: %+v", accepted.Decision, accepted)
	}
	// 4. 同じ候補fingerprintのrejected記録が、情報として載る。reject記録はdiffを
	// 持たないのでSubjectでは一致しないが、fingerprint一致で載る（E2）。
	if len(accepted.SameSubjectRecords) != 1 {
		t.Fatalf("sameSubjectRecords=%+v; 同じ候補のrejected記録が1件載るはず", accepted.SameSubjectRecords)
	}
	ref := accepted.SameSubjectRecords[0]
	if ref.Decision != "rejected" {
		t.Fatalf("ref.Decision=%q; 同じ候補のrejected記録であるはず: %+v", ref.Decision, ref)
	}
	if ref.CandidateFingerprint != accepted.CandidateFingerprint {
		t.Fatalf("ref fingerprint=%q; accepted自身と同じ候補であるはず: %+v", ref.CandidateFingerprint, accepted)
	}
	if ref.Path == "" {
		t.Fatal("ref.Pathが空; 読み手が台帳から該当記録を取り出せない")
	}

	// 5. 載せた参照は、実際に台帳に在る記録を指す。
	index := decisionsOf(t, dir)
	var found bool
	for _, record := range index.Records {
		if record.Path == ref.Path {
			found = true
			if record.Decision.Decision != "rejected" {
				t.Fatalf("referenced record holds decision=%q; want rejected", record.Decision.Decision)
			}
		}
	}
	if !found {
		t.Fatalf("ref.Path=%q は台帳に存在しない", ref.Path)
	}
}

// TestSameSubjectRecordsMatchingPinsTheMatcherは、一致規則を直接固定する:
// Subjectが重なる記録、および同じ候補fingerprintの記録（Subjectを持たない
// reject記録を含む）は載り、どちらでもない記録は載らない。
func TestSameSubjectRecordsMatchingPinsTheMatcher(t *testing.T) {
	touched := map[string]bool{"validation:sales.order_line.unit_price_positive": true}

	overlapAccepted := Decision{
		Decision:             "accepted",
		CandidateFingerprint: "fp-overlap",
		SemanticDiff:         []changeanalysis.SubjectChange{{Kind: "validation", ID: "sales.order_line.unit_price_positive", Change: "added"}},
	}
	twinRejected := Decision{
		Decision:             "rejected",
		CandidateFingerprint: "fp-self",
		// diffを持たない: rejectはcandidateを評価しない
	}
	disjoint := Decision{
		Decision:             "accepted",
		CandidateFingerprint: "fp-disjoint",
		SemanticDiff:         []changeanalysis.SubjectChange{{Kind: "data", ID: "sales.other", Change: "added"}},
	}
	records := []DecisionRecord{
		{Path: ".tei/decisions/overlap.json", Decision: overlapAccepted},
		{Path: ".tei/decisions/twin-rejected.json", Decision: twinRejected},
		{Path: ".tei/decisions/disjoint.json", Decision: disjoint},
	}

	refs := sameSubjectRecords(records, touched, "fp-self")
	if len(refs) != 2 {
		t.Fatalf("refs=%+v; 重なる記録とfingerprint一致の記録の2件が載るはず", refs)
	}
	if refs[0].Path != ".tei/decisions/overlap.json" || refs[1].Path != ".tei/decisions/twin-rejected.json" {
		t.Fatalf("refsの順序・内容が期待と違う: %+v", refs)
	}

	// 新しい決定自身がSubjectを持たないとき（reject等）は、fingerprint一致の
	// 記録だけが載る。
	onlyTwin := sameSubjectRecords(records, map[string]bool{}, "fp-self")
	if len(onlyTwin) != 1 || onlyTwin[0].Path != ".tei/decisions/twin-rejected.json" {
		t.Fatalf("onlyTwin=%+v; fingerprint一致の記録だけが載るはず", onlyTwin)
	}

	// 重なりが無い候補fingerprintでも、Subjectが重なる記録は載る（ Subjectが
	// 主な一致条件である）。載らないのは、Subjectの重なりもfingerprint一致も
	// 無い場合、または新しい決定自身がSubjectを持たない場合である。
	unrelatedFingerprint := sameSubjectRecords(records, touched, "fp-unrelated")
	if len(unrelatedFingerprint) != 1 || unrelatedFingerprint[0].Path != ".tei/decisions/overlap.json" {
		t.Fatalf("unrelatedFingerprint=%+v; Subjectが重なる記録は載るはず", unrelatedFingerprint)
	}
	none := sameSubjectRecords(records, map[string]bool{}, "fp-unrelated")
	if len(none) != 0 {
		t.Fatalf("none=%+v; Subjectの重なりもfingerprint一致も無い記録は載らないはず", none)
	}
}

// TestSameSubjectRecordsDoNotChangeTheDecisionKindは、一覧が情報であり、
// 受理・拒否の判定に入らないことを固定する。載った記録の種類が何であっても、
// decisionの種類は変化しない（拒否はしない）。
func TestSameSubjectRecordsDoNotChangeTheDecisionKind(t *testing.T) {
	dir := scratchWorkspace(t)
	revision := revisionOfDir(t, dir)
	candidate := unitPriceCandidate(revision)
	path := candidateFile(t, candidate)

	code, _, errOut := cliRun(t, "reject", "-workspace", dir, "-candidate", path, "-reason", "先に却下")
	if code != 0 {
		t.Fatalf("reject code=%d err=%s", code, errOut)
	}
	fingerprint := reviewFingerprintViaCLI(t, dir, path)
	accepted := acceptWithFingerprintViaCLI(t, dir, path, fingerprint)

	if accepted.Decision != "accepted" {
		t.Fatalf("decision=%q; 一覧を載せても受理の種類は変わらない: %+v", accepted.Decision, accepted)
	}
	if len(accepted.Refusals) != 0 {
		t.Fatalf("refusals=%+v; 情報の一覧はRefusalsへ入らない", accepted.Refusals)
	}
}

// acceptWithFingerprintViaCLIは、callerが確認済みのreview fingerprintを
// ExpectedReviewFingerprintとして渡してacceptする。acceptViaCLIは毎回reviewを
// 取り直すため、E1（A→B→Aの後に過去のreviewでaccept）の形を再現できない。
// このヘルパは、reviewを取った時点のfingerprintを明示的に固定してacceptする。
func acceptWithFingerprintViaCLI(t *testing.T, dir, candidatePath, fingerprint string) Decision {
	t.Helper()
	code, out, errOut := cliRun(t, "accept", "-workspace", dir, "-candidate", candidatePath,
		"-expected-review-fingerprint", fingerprint, "-format", "json")
	if code != 0 {
		t.Fatalf("accept code=%d err=%s out=%s", code, errOut, out)
	}
	var decision Decision
	if err := json.Unmarshal([]byte(out), &decision); err != nil {
		t.Fatalf("accept JSONを読めません: %v: %s", err, out)
	}
	return decision
}

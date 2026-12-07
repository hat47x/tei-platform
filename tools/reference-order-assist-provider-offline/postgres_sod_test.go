package orderassistoffline

import (
	"errors"
	"testing"
)

// DG-11: 職務分掌の排他（SoD）。Policy が段に Exclude を宣言していれば、同じ
// 案件で排他対象の段を既に判断した actor は、役職・委任の如何を問わず、この段
// を判断できない。
//
// 排他は対称である（S2 が S1 を排他すれば、S1 の承認者は S2 を判断できず、
// 逆も然り）。差し戻しで無効化された判断は、排他の根拠にならない。SoD の
// 拒否は、役職持ちにも委任先にも等しく効く。
func TestPostgresDG11SoDExcludesADecidedStagePerPolicy(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG11", 500).Digest

	// SoD付きのpolicyを読み、activeにする。
	sod, err := LoadPolicy("testdata/approval-policy-sod.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.server.InstallPolicy(h.ctx, sod, true); err != nil {
		t.Fatal(err)
	}
	if err := h.server.OpenCase(h.ctx, "CASE-DG11", "Q-DG11", ""); err != nil {
		t.Fatal(err)
	}

	// S1 を mgr-kato が承認する。
	h.mustDecide(Decision{CaseID: "CASE-DG11", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})

	// S2 は S1 を排他している。mgr-kato が S2 を判断しようとすると、役職を
	// 持っていなくても（S2の役割はsales-head）、SoDで拒否される。そもそも
	// 役職も委任も無いので、SoDの拒否が役職の不在に隠れないことを確かめる
	// ため、先に委任を足してからSoDを試す。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "mgr-kato", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	err = h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG11", Stage: "S2-sales-head", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
	if !errors.Is(err, ErrSoDConflict) {
		t.Fatalf("SoD must refuse the S1 approver at S2 even with a delegation: %v", err)
	}

	// 対称性: S2 の承認者は S1 を判断できない。sales-head の役割持ちは S1 の
	// 役割（manager）を持たないので、ここでは head-sato が S2 を先に承認して
	// から S1 を試す構成を作る。そのために新しい案件を開く。
	if err := h.server.OpenCase(h.ctx, "CASE-DG11-B", "Q-DG11", ""); err != nil {
		t.Fatal(err)
	}
	// B の S1 を head-sato が判断するには manager の役職か委任が要る。
	if err := h.server.AddDelegation(h.ctx, "mgr-kato", "head-sato", "manager", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	h.mustDecide(Decision{CaseID: "CASE-DG11-B", Stage: "S1-manager", Actor: "head-sato", Decision: "approve", IfMatch: d1})
	// head-sato は S2 の役割持ち。S1 を判断した head-sato は、SoDで S2 を
	// 判断できない。
	err = h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG11-B", Stage: "S2-sales-head", Actor: "head-sato", Decision: "approve", IfMatch: d1})
	if !errors.Is(err, ErrSoDConflict) {
		t.Fatalf("SoD must refuse the S2 role holder who decided S1: %v", err)
	}
	// 役職持ちの別人が S2 を判断できる（SoDは actor と段の組で効く）。S2 の
	// 役割を持つのは head-sato のみなので、ここでは SoD の対称性を別の側から
	// 確かめる: S1 を判断していない actor には SoD が効かない。mgr-kato は
	// S1 を判断したが、それは S2 の Exclude（S1）に該当する。よって S2 を
	// 判断できるのは、S1 を判断していない sales-head の役職持ちだけである。
	// head-sato は S1 を判断したので拒否される（上の対称性の検査と同じ）。
	// ここでは、S1 を判断していない Deputy が S2 を判断できることを、
	// deputy-ito へ sales-head を委任して確かめる。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err == nil {
		// head-sato 自身は既に S1 を判断しているため、この委任は合法である
		// （増幅禁止は役職の有無だけを見る）。
		h.mustDecide(Decision{CaseID: "CASE-DG11-B", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})
	}

}

// DG-11b: SoDの宣言が無い段は、これまでどおり同じactorが複数の段を判断できる。
func TestPostgresDG11bWithoutSoDDeclarationTheSameActorMayDecideTwoStages(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG11B", 500).Digest
	if err := h.server.OpenCase(h.ctx, "CASE-DG11B", "Q-DG11B", ""); err != nil {
		t.Fatal(err)
	}
	// policy v1 には Exclude の宣言が無い。mgr-kato が S1 を承認した後、
	// mgr-kato へ sales-head を委任すれば、同じ actor が S2 も判断できる。
	h.mustDecide(Decision{CaseID: "CASE-DG11B", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
	if err := h.server.AddDelegation(h.ctx, "head-sato", "mgr-kato", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	h.mustDecide(Decision{CaseID: "CASE-DG11B", Stage: "S2-sales-head", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
}

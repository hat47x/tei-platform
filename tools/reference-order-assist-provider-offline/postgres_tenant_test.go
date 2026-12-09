package orderassistoffline

import (
	"errors"
	"testing"
)

// DG-12: 委任のTenant軸の限定。Tenantで絞られた委任は、そのTenantの案件でしか
// 判断できない。対象外のTenantで役割持ちは判断できる（case_scope と同じ対比）。
//
// TEI Core は単一の User/Identity/Tenant 台帳を保つ。このfixtureは、委任が
// 宣言したTenantの範囲を記録し、判断がその範囲を出ないことを確かめるだけで、
// Tenantの意味を付与しない。
func TestPostgresDG12TenantScopedDelegationDoesNotTravel(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG12", 500).Digest

	// 二つのTenantに役割持ちを置く。mgr-kato は tenant-a、mgr-tanabe は
	// tenant-b の manager である。
	if err := h.server.AddPrincipalInTenant(h.ctx, "mgr-tanabe", "manager", "tenant-b"); err != nil {
		t.Fatal(err)
	}

	// tenant-a の案件を開く（OpenCase は既定で tenant-a）。
	if err := h.server.OpenCase(h.ctx, "CASE-DG12", "Q-DG12", ""); err != nil {
		t.Fatal(err)
	}

	// mgr-kato（tenant-aのmanager）が、tenant-b に絞った委任を head-sato へ
	// 出す。絞りは作成時に受理される（範囲の宣言は作成時の判断である）。
	if err := h.server.AddDelegationInTenant(h.ctx, "mgr-kato", "head-sato", "manager", "2026-10-10", "2026-10-20", 0, "", "tenant-b"); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	// head-sato は manager の役職を持たない。Tenantで絞られた委任を持つが、
	// 案件は tenant-a。絞られた委任は tenant-b の案件でしか使えないので、
	// 拒否される。
	err := h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG12", Stage: "S1-manager", Actor: "head-sato", Decision: "approve", IfMatch: d1})
	if !errors.Is(err, ErrDelegationOutOfScope) {
		t.Fatalf("a tenant-scoped delegation must not travel to another tenant: %v", err)
	}

	// 対比: 範囲を宣言しない委任は、これまでどおり使える。mgr-kato が
	// tenant-a の案件で sales-head を委任すれば、head-sato は S2 で使える
	// （S2 は sales-head の段である）。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "mgr-kato", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	h.mustDecide(Decision{CaseID: "CASE-DG12", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
	h.mustDecide(Decision{CaseID: "CASE-DG12", Stage: "S2-sales-head", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
}

// DG-12b: Tenantで絞られた委任は、そのTenantの案件では使える。
func TestPostgresDG12bTenantScopedDelegationWorksInItsOwnTenant(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG12B", 500).Digest

	// tenant-b の案件を開く。
	if err := h.server.OpenCaseInTenant(h.ctx, "CASE-DG12B", "Q-DG12B", "", "tenant-b"); err != nil {
		t.Fatal(err)
	}
	// mgr-kato（tenant-aのmanager）が tenant-b に絞った委任を head-sato へ。
	if err := h.server.AddDelegationInTenant(h.ctx, "mgr-kato", "head-sato", "manager", "2026-10-10", "2026-10-20", 0, "", "tenant-b"); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	// head-sato は tenant-b の案件を、絞られた委任で判断できる。
	h.mustDecide(Decision{CaseID: "CASE-DG12B", Stage: "S1-manager", Actor: "head-sato", Decision: "approve", IfMatch: d1})
}

// DG-12c: 空のTenant idは作成時に拒否される。範囲の宣言を空で誤魔化さない。
func TestPostgresDG12cRefusesAnEmptyTenantId(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	if err := h.server.AddPrincipalInTenant(h.ctx, "mgr-x", "manager", ""); err == nil {
		t.Fatal("a principal in a tenant needs a tenant id")
	}
	if err := h.server.OpenCaseInTenant(h.ctx, "CASE-DG12C", "Q-DG12", "", ""); err == nil {
		t.Fatal("opening a case in a tenant needs a tenant id")
	}
	if err := h.server.AddDelegationInTenant(h.ctx, "mgr-kato", "head-sato", "manager", "2026-10-10", "2026-10-20", 0, "", ""); err == nil {
		t.Fatal("a tenant-scoped delegation needs a tenant id")
	}
}

package orderassistoffline

import (
	"encoding/json"
	"testing"
)

// DG-14: 委任の監査経路の参照口。Grant・拒否・取り消しの記録を、そのprincipalに
// 関する分だけ、古い順に読める。監査表示はOwnerのままである（#5875/#2020）。
func TestPostgresDG14DelegationAuditReadsThePrincipalTrail(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}

	// mgr-kato の監査に三種の記録を残す: 成功したGrant、拒否、取り消し。
	if err := h.server.AddDelegation(h.ctx, "mgr-kato", "head-sato", "manager", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.AddDelegation(h.ctx, "head-sato", "mgr-kato", "manager", "2026-10-10", "2026-10-20", 0, ""); err == nil {
		t.Fatal("an amplification attempt must be refused")
	}
	if err := h.server.RevokeDelegation(h.ctx, "mgr-kato", "head-sato", "manager", "mgr-kato", "audit-read-test"); err != nil {
		t.Fatal(err)
	}

	rows, err := h.server.DelegationAudit(h.ctx, "mgr-kato")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("audit rows=%d want 3 (granted, refused, revoked)", len(rows))
	}
	// 古い順であること。
	if rows[0].Seq >= rows[1].Seq || rows[1].Seq >= rows[2].Seq {
		t.Fatalf("rows must be oldest first: %v", rows)
	}
	// 種別がGrant→拒否→取り消しの順に並ぶこと。
	if rows[0].Kind != "delegation-granted" {
		t.Fatalf("row0 kind=%q want delegation-granted", rows[0].Kind)
	}
	if rows[1].Kind != "delegation-refused" {
		t.Fatalf("row1 kind=%q want delegation-refused", rows[1].Kind)
	}
	if rows[2].Kind != "delegation-revoked" {
		t.Fatalf("row2 kind=%q want delegation-revoked", rows[2].Kind)
	}
	// Detailは記録されたままのJSONであり、declaredな範囲を運ぶ（DG-13の契約）。
	var detail map[string]any
	if err := json.Unmarshal(rows[0].Detail, &detail); err != nil {
		t.Fatal(err)
	}
	if detail["delegator"] != "mgr-kato" || detail["delegate"] != "head-sato" {
		t.Fatalf("granted detail=%v want the pair", detail)
	}
	if _, ok := detail["tenantScope"]; !ok {
		t.Fatalf("granted detail=%v want the tenantScope field", detail)
	}

	// 相手側（head-sato）からも読める: head-satoは拒否のdelegator（増幅を試し
	// た側）でもあり、Grantと取り消しのdelegateでもある。三つとも現れる。
	other, err := h.server.DelegationAudit(h.ctx, "head-sato")
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 3 {
		t.Fatalf("head-sato rows=%d want 3 (refused, granted, revoked)", len(other))
	}
	if other[0].Kind != "delegation-granted" || other[1].Kind != "delegation-refused" || other[2].Kind != "delegation-revoked" {
		t.Fatalf("head-sato kinds=%v", []string{other[0].Kind, other[1].Kind, other[2].Kind})
	}

	// 監査の無いprincipalは空の経路を返す。
	empty, err := h.server.DelegationAudit(h.ctx, "principal-nobody")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty trail=%v want none", empty)
	}
}

// DG-14b: 空のprincipalは実行エラーであり、全員分の経路を返さない。
func TestPostgresDG14bRefusesAnEmptyPrincipal(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if _, err := h.server.DelegationAudit(h.ctx, ""); err == nil {
		t.Fatal("an empty principal must be refused, not read as every trail")
	}
}

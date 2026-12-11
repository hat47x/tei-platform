package orderassistoffline

import (
	"testing"
)

// DG-13: 委任の拒否監査が、委任が宣言しようとした範囲を記録する。
//
// 「増幅を拒否した」だけの監査は、「この委任が成功していれば何を覆っていたか」
// に答えられない。拒否の記録は、case_scope と tenant_scope を含む。
func TestPostgresDG13RefusalAuditCarriesTheDeclaredScopes(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	before := h.countEvents("delegation-refused", "")

	// 増幅を試す: head-sato は manager を持たないので、manager の委任は拒否さ
	// れる。拒否の記録に case_scope と tenant_scope が現れることを確かめる。
	if err := h.server.AddDelegationInTenant(h.ctx, "head-sato", "mgr-kato", "manager", "2026-10-10", "2026-10-20", 0, "CASE-NO-SUCH", "tenant-b"); err == nil {
		t.Fatal("an amplification attempt must be refused even with scopes declared")
	}
	if h.countEvents("delegation-refused", "") != before+1 {
		t.Fatal("the refusal must be recorded as an event")
	}
	var reason, caseScope, tenantScope string
	if err := h.server.Pool.QueryRow(h.ctx,
		`SELECT detail->>'reason', detail->>'caseScope', detail->>'tenantScope'
		 FROM oapo.event WHERE kind='delegation-refused' ORDER BY seq DESC LIMIT 1`).Scan(&reason, &caseScope, &tenantScope); err != nil {
		t.Fatal(err)
	}
	if reason != "amplification" {
		t.Fatalf("reason=%q want amplification", reason)
	}
	if caseScope != "CASE-NO-SUCH" {
		t.Fatalf("caseScope=%q want the declared scope", caseScope)
	}
	if tenantScope != "tenant-b" {
		t.Fatalf("tenantScope=%q want the declared scope", tenantScope)
	}

	// 対比: 成功した委任の記録も範囲を運ぶ（既存の delegation-granted）。
	beforeGranted := h.countEvents("delegation-granted", "")
	if err := h.server.AddDelegationInTenant(h.ctx, "head-sato", "mgr-kato", "sales-head", "2026-10-10", "2026-10-20", 0, "", "tenant-a"); err != nil {
		t.Fatal(err)
	}
	if h.countEvents("delegation-granted", "") != beforeGranted+1 {
		t.Fatal("the grant must be recorded as an event")
	}
	var grantedScope string
	if err := h.server.Pool.QueryRow(h.ctx,
		`SELECT detail->>'tenantScope' FROM oapo.event WHERE kind='delegation-granted' ORDER BY seq DESC LIMIT 1`).Scan(&grantedScope); err != nil {
		t.Fatal(err)
	}
	if grantedScope != "tenant-a" {
		t.Fatalf("granted tenantScope=%q want tenant-a", grantedScope)
	}
}

// DG-13b: 空の範囲は空として記録される（NULLに潰れない）。範囲を宣言しなかった
// 委任と、範囲の宣言に失敗した委任を、監査が区別できること。
func TestPostgresDG13bRefusalAuditDistinguishesEmptyFromMissing(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	// 範囲を宣言しない増幅（両方とも空）。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "mgr-kato", "manager", "2026-10-10", "2026-10-20", 0, ""); err == nil {
		t.Fatal("an amplification attempt must be refused")
	}
	var caseScope, tenantScope *string
	if err := h.server.Pool.QueryRow(h.ctx,
		`SELECT detail->>'caseScope', detail->>'tenantScope'
		 FROM oapo.event WHERE kind='delegation-refused' ORDER BY seq DESC LIMIT 1`).Scan(&caseScope, &tenantScope); err != nil {
		t.Fatal(err)
	}
	if caseScope == nil || *caseScope != "" {
		t.Fatalf("caseScope=%v want an empty string (declared empty), not NULL", caseScope)
	}
	if tenantScope == nil || *tenantScope != "" {
		t.Fatalf("tenantScope=%v want an empty string (declared empty), not NULL", tenantScope)
	}
}

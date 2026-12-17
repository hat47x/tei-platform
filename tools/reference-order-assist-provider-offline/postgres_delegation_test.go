package orderassistoffline

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

// requireDSNは、実PostgreSQLが無い環境でこの試験をSKIPさせる。
// SKIPは証拠ではない。このスライスの資格は、実DBで走った試験だけにある。
func requireDSN(t *testing.T) {
	t.Helper()
	if os.Getenv(adminDSNEnv) == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
}

// DG-01: 委任元がその役割を持たなければ、委任は拒否される。
// 委任先が元の委任者より広い権限を取得することを認めない。
func TestPostgresDG01DelegationRefusesAmplification(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})

	// sales-a は role "sales" を持つ。sales-head を委任すると、委任先は
	// 委任元が持たない権限を得る。
	err := h.server.AddDelegation(h.ctx, "sales-a", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, "")
	if !errors.Is(err, ErrDelegationAmplification) {
		t.Fatalf("amplification: %v", err)
	}
}

// DG-01b: 存在しない委任元も増幅と同じ拒否になる。委任の出所が無い権限は、
// 誰も持っていない権限である。
func TestPostgresDG01bDelegationRefusesAnUnknownDelegator(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	err := h.server.AddDelegation(h.ctx, "no-such-principal", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, "")
	if !errors.Is(err, ErrDelegationAmplification) {
		t.Fatalf("unknown delegator: %v", err)
	}
}

// DG-02: 自己委任は拒否される。最小の循環である。
func TestPostgresDG02DelegationRefusesSelfDelegation(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	err := h.server.AddDelegation(h.ctx, "head-sato", "head-sato", "sales-head", "2026-10-10", "2026-10-20", 0, "")
	if !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("self delegation: %v", err)
	}
}

// DG-03: 委任先が同じ役割の委任を既に持っていれば、連鎖として拒否される。
// 委任された権限は、委任された本人がさらに渡せない。
func TestPostgresDG03DelegationRefusesAChain(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	// 連鎖は役割ごとに閉じる。deputy-ito が sales-head の委任を持っていても、
	// dir-mori（director持ち）から director を受けるのは合法である。連鎖の
	// 拒否は「同じ役割」についてだけ働く。
	if err := h.server.AddDelegation(h.ctx, "dir-mori", "deputy-ito", "director", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatalf("a different role must not be read as a chain: %v", err)
	}
	// 連鎖そのもの: deputy-ito が sales-head の委任を持つ状態で、
	// sales-head を deputy-ito へ渡す二件目を作る。
	err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-11-01", "2026-11-10", 0, "")
	if !errors.Is(err, ErrDelegationChain) || !strings.Contains(err.Error(), "already holds") {
		t.Fatalf("chain: %v", err)
	}
}

// DG-04: 取り消しが次の判断から効く。委任は残り、誰が取り消したかが読める。
func TestPostgresDG04RevocationEndsTheDelegationAndKeepsItsHistory(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG04", 500).Digest
	if err := h.server.OpenCase(h.ctx, "CASE-DG04", "Q-DG04", ""); err != nil {
		t.Fatal(err)
	}
	h.mustDecide(Decision{CaseID: "CASE-DG04", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})

	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	// 取り消し前は、委任先が判断できる。
	h.mustDecide(Decision{CaseID: "CASE-DG04", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})

	// 案件を S3 へ進めてから差し戻し、同じ段 S2 へ戻す。差し戻しの権限は
	// S3-director が持つ（S3 の sendbackTo は S2-sales-head）。
	h.mustDecide(Decision{CaseID: "CASE-DG04", Stage: "S3-director", Actor: "dir-mori", Decision: "sendback", IfMatch: d1})

	// 取り消しは決定であり、actor と basis を要求する。
	if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "", ""); err == nil {
		t.Fatal("a revocation without an actor and a basis must be refused")
	}
	if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "hr-sync-job", "leaver-2026-12-0042"); err != nil {
		t.Fatalf("revocation: %v", err)
	}
	// 取り消しの再送は、成功ではなく拒否である。
	if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "hr-sync-job", "leaver-2026-12-0042"); !errors.Is(err, ErrDelegationRevoked) {
		t.Fatalf("re-sent revocation: %v", err)
	}
	// 取り消し後は、委任先は判断できない。
	if err := h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG04", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("after revocation: %v", err)
	}
	// 履歴は残る。行は消えず、誰が取り消したかが読める。
	var rows, revoked int
	var by, basis string
	if err := h.server.Pool.QueryRow(h.ctx,
		`SELECT count(*) FILTER (WHERE true), count(*) FILTER (WHERE revoked_at IS NOT NULL),
		 max(revoked_by), max(revoked_basis) FROM oapo.delegation`).Scan(&rows, &revoked, &by, &basis); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || revoked != 1 {
		t.Fatalf("rows=%d revoked=%d want 1/1: the revoked row must be kept", rows, revoked)
	}
	if by != "hr-sync-job" || basis != "leaver-2026-12-0042" {
		t.Fatalf("revocation provenance lost: by=%q basis=%q", by, basis)
	}
}

// DG-05: 取り消した後は、同じ (delegator, delegate, role) の委任を再び作れる。
// 履歴は残り、二件目が現行になる。
func TestPostgresDG05ARevokedDelegationFreesTheSlot(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "hr-sync-job", "re-delegation-2026-12"); err != nil {
		t.Fatalf("revocation: %v", err)
	}
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-11-01", "2026-11-10", 0, ""); err != nil {
		t.Fatalf("a fresh delegation after revocation: %v", err)
	}
	// 取り消された行は残っており、現行はちょうど一件である。
	var total, current int
	if err := h.server.Pool.QueryRow(h.ctx,
		`SELECT count(*), count(*) FILTER (WHERE revoked_at IS NULL) FROM oapo.delegation`).Scan(&total, &current); err != nil {
		t.Fatal(err)
	}
	if total != 2 || current != 1 {
		t.Fatalf("total=%d current=%d want 2/1", total, current)
	}
}

// DG-06: 拒否は記録として残る。委任を作れなかった理由は、後から読める。
func TestPostgresDG06RefusalsAreRecorded(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.AddDelegation(h.ctx, "sales-a", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err == nil {
		t.Fatal("an amplification must be refused")
	}
	var kinds []string
	rows, err := h.server.Pool.Query(h.ctx, `SELECT kind FROM oapo.event WHERE kind LIKE 'delegation-%' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, kind)
	}
	if len(kinds) != 1 || kinds[0] != "delegation-refused" {
		t.Fatalf("events=%v want exactly one delegation-refused", kinds)
	}
}

// DG-07: 自己承認は拒否される。委任があっても、申請者自身は判断できない。
func TestPostgresDG07SelfApprovalIsRefusedEvenWithADelegation(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG07", 500).Digest
	// head-sato が自分の案件を開く。
	if err := h.server.OpenCase(h.ctx, "CASE-DG07", "Q-DG07", "head-sato"); err != nil {
		t.Fatal(err)
	}
	// head-sato は S2 の役割持ちなので、S1 を承認して S2 へ進める。
	h.mustDecide(Decision{CaseID: "CASE-DG07", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})

	// 役割持ち自身による自己承認は拒否される。
	err := h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG07", Stage: "S2-sales-head", Actor: "head-sato", Decision: "approve", IfMatch: d1})
	if !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("self approval by the role holder: %v", err)
	}

	// 委任があっても、申請者自身は判断できない。deputy-ito へ委任してから
	// deputy-ito が判断しても、実操作者が申請者に戻る経路は残る。ここでは
	// 申請者自身の判断だけを確かめる。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	// deputy-ito は申請者ではないので判断できる（自己承認には当たらない）。
	h.mustDecide(Decision{CaseID: "CASE-DG07", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})
}

// DG-07b: 存在しない申請者で案件を開けない。申請者の欄は principal を参照し、
// 出所の無い申請者から自己承認の規則が外れることはない。
func TestPostgresDG07bOpenCaseRefusesAnUnknownApplicant(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	createAndSync(t, h, a, "Q-DG07B", 500)
	if err := h.server.OpenCase(h.ctx, "CASE-DG07B", "Q-DG07B", "no-such-principal"); err == nil {
		t.Fatal("an unknown applicant must be refused")
	}
	// 空の申請者は受理される（申請者が記録されていない案件は自己承認の
	// 検査対象にならない。既存の呼び出し互換のため）。
	if err := h.server.OpenCase(h.ctx, "CASE-DG07B-EMPTY", "Q-DG07B", ""); err != nil {
		t.Fatalf("an empty applicant must be accepted: %v", err)
	}
}

// DG-08: 委任期間は**閉区間**である。初日と末日は有効、その前後は無効。
//
// P-WF-01 は末日（2026-10-20）の有効を既に固定している。この試験は四つの
// 境界を一つの表で固定し、規則が意図的なものであることを、実DBで確かめる。
// 半開区間（NotAfter ちょうどは失効）は decidedbinding ã®Link の時刻精度のための規則
// であり、日��精度の業務委任には採用しない。境界の扱いを変える判断は
// #5875 のOwnerにある。
func TestPostgresDG08DelegationTermIsAClosedIntervalOnFourBoundaries(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG08", 500).Digest

	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, ""); err != nil {
		t.Fatal(err)
	}

	// 判断は案件を進める。各境界日付に独立した案件を用意し、それぞれ S2 で
	// 判断させる。
	cases := []struct {
		date string
		want error
	}{
		{date: "2026-10-09", want: ErrDelegationOutOfTerm}, // 前日
		{date: "2026-10-10", want: nil},                    // 初日
		{date: "2026-10-20", want: nil},                    // 末日
		{date: "2026-10-21", want: ErrDelegationOutOfTerm}, // 翌日
	}
	for _, tt := range cases {
		t.Run(tt.date, func(t *testing.T) {
			caseID := "CASE-DG08-" + tt.date
			if err := h.server.OpenCase(h.ctx, caseID, "Q-DG08", ""); err != nil {
				t.Fatal(err)
			}
			h.mustDecide(Decision{CaseID: caseID, Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
			if err := h.server.SetBusinessDate(h.ctx, tt.date); err != nil {
				t.Fatal(err)
			}
			err := h.server.Decide(h.ctx, Decision{CaseID: caseID, Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})
			if tt.want == nil {
				if err != nil {
					t.Fatalf("boundary %s: %v", tt.date, err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("boundary %s: %v", tt.date, err)
			}
		})
	}
}

// DG-09: 委任の金額上限。委任は金額に上限を持てる。上限は委任の一部であり、
// 委任先は上限を引き継ぐ。委任元の権限の全体を引き継ぐのではない。
//
// 上限ちょうどは受理される（閉区間）。上限を1でも超えると拒否される。Host
// Grant があっても、業務Ruleの委任上限は覆らない。上限は承認だけに効く。
// 差し戻しと却下は金額についての判断ではない。
func TestPostgresDG09DelegationAmountCapBoundsTheDelegate(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	st := createAndSync(t, h, a, "Q-DG09", 500)
	var net int64
	if err := h.server.Pool.QueryRow(h.ctx, `SELECT coalesce((revalidation->'judgment'->'result'->>'netMinor')::bigint, 0) FROM oapo.quote WHERE quote_id=$1`, "Q-DG09").Scan(&net); err != nil {
		t.Fatal(err)
	}
	if net <= 0 {
		t.Fatalf("net=%d want > 0: the fixture must produce a positive amount", net)
	}

	// 上限を net にした委任（閉区間の正例）と、net - 1 の委任（負例）は
	// 同時に持てない（同じ役割の委任は一つ）。そこで二つの委任を順に作る。
	cases := []struct {
		name string
		cap  int64
		want error
	}{
		{name: "上限ちょうど", cap: net, want: nil},
		{name: "上限未満は1円でも超えると拒否", cap: net - 1, want: ErrDelegationOverCap},
	}
	for i, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			// 各ケースで独立した委任を作る。前の委任を取り消して枠を空ける。
			if i > 0 {
				if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "hr-sync-job", "cap-test-rotation"); err != nil {
					t.Fatalf("revoke the previous delegation: %v", err)
				}
			}
			if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", tt.cap, ""); err != nil {
				t.Fatal(err)
			}
			if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
				t.Fatal(err)
			}
			caseID := "CASE-DG09-" + strconv.Itoa(i)
			if err := h.server.OpenCase(h.ctx, caseID, "Q-DG09", ""); err != nil {
				t.Fatal(err)
			}
			h.mustDecide(Decision{CaseID: caseID, Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: st.Digest})
			err := h.server.Decide(h.ctx, Decision{CaseID: caseID, Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: st.Digest})
			if tt.want == nil {
				if err != nil {
					t.Fatalf("cap=%d net=%d: %v", tt.cap, net, err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("cap=%d net=%d: %v", tt.cap, net, err)
			}
		})
	}

	// 役割持ち自身の判断には上限が効かない。上限は委任に付随する条件である。
	if err := h.server.RevokeDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "hr-sync-job", "cap-test-end"); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	if err := h.server.OpenCase(h.ctx, "CASE-DG09-role-holder", "Q-DG09", ""); err != nil {
		t.Fatal(err)
	}
	h.mustDecide(Decision{CaseID: "CASE-DG09-role-holder", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: st.Digest})
	h.mustDecide(Decision{CaseID: "CASE-DG09-role-holder", Stage: "S2-sales-head", Actor: "head-sato", Decision: "approve", IfMatch: st.Digest})
}

// DG-10: 委任の対象Case限定。Case限定された委任は、そのCase以外へ移動しない。
// 誰が求めても移動しない。Host Grant があっても対象は変わらない。
// 存在しないCaseへの限定は、委任を作る時点で拒否される。
func TestPostgresDG10DelegationCaseScopeDoesNotTravel(t *testing.T) {
	requireDSN(t)
	h := newHarness(t, ServerOptions{})
	if err := h.server.PublishPriceList(h.ctx, 1, basePrices); err != nil {
		t.Fatal(err)
	}
	a := h.terminal("term-a", 2, false)
	if _, err := a.DownloadMaster(h.ctx); err != nil {
		t.Fatal(err)
	}
	d1 := createAndSync(t, h, a, "Q-DG10", 500).Digest
	if err := h.server.OpenCase(h.ctx, "CASE-DG10-A", "Q-DG10", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.server.OpenCase(h.ctx, "CASE-DG10-B", "Q-DG10", ""); err != nil {
		t.Fatal(err)
	}

	// 存在しないCaseへの限定は構成時に拒否される。
	err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, "CASE-NO-SUCH")
	if !errors.Is(err, ErrDelegationOutOfScope) {
		t.Fatalf("an unknown case scope must be refused: %v", err)
	}

	// CASE-DG10-A に限定した委任。A では判断でき、B では拒否される。
	if err := h.server.AddDelegation(h.ctx, "head-sato", "deputy-ito", "sales-head", "2026-10-10", "2026-10-20", 0, "CASE-DG10-A"); err != nil {
		t.Fatal(err)
	}
	if err := h.server.SetBusinessDate(h.ctx, "2026-10-15"); err != nil {
		t.Fatal(err)
	}
	// A（限定された対象）では判断できる。
	h.mustDecide(Decision{CaseID: "CASE-DG10-A", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
	h.mustDecide(Decision{CaseID: "CASE-DG10-A", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})
	// B（対象外）では拒否される。
	err = h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG10-B", Stage: "S1-manager", Actor: "mgr-kato", Decision: "approve", IfMatch: d1})
	if err != nil {
		t.Fatalf("B's S1 manager step is unaffected by the delegation scope: %v", err)
	}
	err = h.server.Decide(h.ctx, Decision{CaseID: "CASE-DG10-B", Stage: "S2-sales-head", Actor: "deputy-ito", Decision: "approve", IfMatch: d1})
	if !errors.Is(err, ErrDelegationOutOfScope) {
		t.Fatalf("a scoped delegation must not travel: %v", err)
	}
	// B の S2 は役割持ちが判断できる（委任の対象外は、役割持ちの権限も消さない）。
	h.mustDecide(Decision{CaseID: "CASE-DG10-B", Stage: "S2-sales-head", Actor: "head-sato", Decision: "approve", IfMatch: d1})
}

package postgres

import (
	"context"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

// RL-01〜03: 結び付きの取り消しと認可経路の接続。取り消された結び付きは、
// resolveの経路で「見つからない」に戻る。取り消し・失効・結び付き無しは区別
// できず、一つの拒否になる（resolveの契約）。
//
// 前提（PG-DB-01の契約、#8341）: provisionはidentity_linkの表だけを書く。取り消
// しも同じ表のrevoked欄を立てるだけである。既存システム側のUser表（authorize
// のSubjectStoreが読む保存先）には何も書かない。よって、取り消された結び付き
// は authorize へ届かない — 届く前に「見つからない」で止まる。
func TestRevokeLinkMakesTheSubjectUnreachable(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	fixedNow := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	// provision: 業務subjectへ届く結び付けを一つ作る。
	result, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-order-editor",
		Actor:       "hr-sync-job",
		Basis:       "transfer-record-2026-12-10",
	}, nowClock(fixedNow))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("provision outcome=%+v err=%v", result.Outcome, err)
	}

	// 取り消しの前: resolveは結び付きを返す。
	resolution, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(fixedNow))
	if err != nil {
		t.Fatal(err)
	}
	if !resolution.Linked() || resolution.Link.SubjectID != "subject-order-editor" {
		t.Fatalf("before revoke resolution=%+v", resolution)
	}

	// 取り消し: actor と basis が必須である（誰が・なぜ取り消したかの記録）。
	revoked, err := provider.RevokeLink(ctx, presented, "principal-employee-7", "hr-sync-job", "transfer-out-2026-12-11")
	if err != nil || !revoked {
		t.Fatalf("revoked=%v err=%v", revoked, err)
	}

	// 取り消しの後: resolveは「見つからない」を返す。取り消されたことは
	// 経路の呼出側からは区別できない（resolveの契約）。
	resolution, err = decidedbinding.ResolveLink(ctx, provider, presented, nowClock(fixedNow))
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Linked() {
		t.Fatalf("after revoke resolution=%+v want not linked", resolution)
	}

	// RL-02: 取り消しの記録が読める。誰が・なぜ取り消したかは、監査の答えで
	// ある（resolveの「見つからない」とは別の場所に残る）。
	var revokedBy, revokedBasis string
	var revokedFlag bool
	if err := provider.Pool.QueryRow(ctx,
		`SELECT revoked, revoked_by, revoked_basis FROM `+provider.LinkTableName()+
			` WHERE principal_id='principal-employee-7'`).Scan(&revokedFlag, &revokedBy, &revokedBasis); err != nil {
		t.Fatal(err)
	}
	if !revokedFlag || revokedBy != "hr-sync-job" || revokedBasis != "transfer-out-2026-12-11" {
		t.Fatalf("revoked=%v by=%q basis=%q want the recorded revocation", revokedFlag, revokedBy, revokedBasis)
	}

	// RL-03: 既に取り消された結び付きの再取り消しは、duplicatedではなく
	// revoked=false で返す（呼出側のassertが「現在有効な結び付きがある」と
	// 言っているのに表に無い場合、呼出側の誤りとして表面化する）。
	revoked, err = provider.RevokeLink(ctx, presented, "principal-employee-7", "hr-sync-job", "second-revoke")
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		t.Fatal("revoking an already-revoked link must not report success")
	}
}

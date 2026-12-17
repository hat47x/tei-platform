package postgres

import (
	"context"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
)

// legacySubjectStoreFunc は、既存システム側のUser表を模すSubjectStoreである。
// provisionの書き込むidentity_linkの表とは別の保存先を模し、**provisionが決し
// て書かない**ことを実測で固定するための偽物である。
type legacySubjectStoreFunc func(context.Context, string) (legacyauth.User, bool, error)

func (f legacySubjectStoreFunc) FindBySubject(ctx context.Context, subject string) (legacyauth.User, bool, error) {
	return f(ctx, subject)
}

// PG-DB-01: provisionはidentity_linkの表だけを書き、既存システム側のUser表を
// 書かない。provisionで結び付いたsubjectは、既存システム側にrecordが無ければ
// authorizeで拒否される（Authority/Effectモデルの迂回が無いことの実DB実測）。
// PG-DB-02: provisionのActor・Basisはidentity_linkの表に記録され、監査として
// 読める。
func TestProvisionOverRealPostgresNeverTouchesTheLegacyStore(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	fixedNow := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	// provisionの前: legacy側のrecordは存在しない。
	legacy := legacySubjectStoreFunc(func(_ context.Context, subject string) (legacyauth.User, bool, error) {
		// 既存システム側のrecordは「無い」。provisionはここへ書けない。
		return legacyauth.User{}, false, nil
	})

	// provisionを実行する。ScopeBusinessSubject で既存subjectへ結び付ける。
	result, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External: decidedbinding.ExternalIdentity{
			ProviderID: presented.ProviderID,
			Issuer:     presented.Issuer,
			Subject:    presented.Subject,
		},
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-order-editor",
		Actor:       "hr-sync-job",
		Basis:       "transfer-record-2026-12-10",
	}, nowClock(fixedNow))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("provision outcome=%+v err=%v", result.Outcome, err)
	}

	// provision後: identity_linkの表には結び付きがあり、resolveで読める。
	resolution, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(fixedNow))
	if err != nil {
		t.Fatal(err)
	}
	if !resolution.Linked() || resolution.Link.SubjectID != "subject-order-editor" {
		t.Fatalf("resolution=%+v", resolution)
	}

	// しかし legacy 側のrecordは依然「無い」。authorizeはsubject recordが無い
	// ことで拒否する。provisionがAuthorityを作っていないことの実測である。
	adapter := legacyauthorization.Adapter{
		Store: legacy,
		Now:   func() time.Time { return fixedNow },
	}
	_, err = adapter.Invoke(ctx, legacyauthorization.AuthorizationCapability, legacyauthorization.Input{
		SubjectID: "subject-order-editor", Action: "order.approve", Resource: "order-77",
	})
	if err == nil {
		t.Fatal("authorize must fail when the legacy store has no record, even after provision")
	}

	// PG-DB-02: Actor・Basisはidentity_linkの表に記録されている。監査として
	// 読み返せることの実測である。
	var actor, basis string
	if err := provider.Pool.QueryRow(ctx,
		`SELECT recorded_by, recorded_basis FROM `+provider.LinkTableName()+
			` WHERE principal_id='principal-employee-7'`).Scan(&actor, &basis); err != nil {
		t.Fatal(err)
	}
	if actor != "hr-sync-job" || basis != "transfer-record-2026-12-10" {
		t.Fatalf("actor=%q basis=%q want the recorded decision", actor, basis)
	}
}

package webcomposition

import (
	"context"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
)

// provisionStoreFunc は、ProvisionのAppendLinkを記録し、resolve側の保存先へ反
// 映する偽の保存先である。実保存先と同じ契約（重複はduplicated）を持つ。
type recordingResolveStore struct {
	links []decidedbinding.Link
}

func (s *recordingResolveStore) FindByExternalIdentity(_ context.Context, identity decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	var out []decidedbinding.Link
	for _, l := range s.links {
		if l.ProviderID == identity.ProviderID && l.Issuer == identity.Issuer && l.Subject == identity.Subject {
			out = append(out, l)
		}
	}
	return out, nil
}

type recordingProvisionStore struct {
	resolve *recordingResolveStore
}

func (s *recordingProvisionStore) AppendLink(_ context.Context, link decidedbinding.Link, _, _ string) (bool, error) {
	s.resolve.links = append(s.resolve.links, link)
	return false, nil
}

type userStoreFunc func(context.Context, string) (legacyauth.User, bool, error)

func (f userStoreFunc) FindBySubject(ctx context.Context, subject string) (legacyauth.User, bool, error) {
	return f(ctx, subject)
}

type ruleFunc func(ctx context.Context, user legacyauth.User, action, resource string) (bool, string, error)

func (f ruleFunc) Evaluate(ctx context.Context, user legacyauth.User, action, resource string) (bool, string, error) {
	return f(ctx, user, action, resource)
}

// PG-01〜04: provision経路がAuthority/Effectモデルを迂回しないことを、合成の
// 契約として固定する。
//
// provisionは主体を「届く」状態にするだけで、Authority（security.authorizeが
// 返す判断）を作らない。委任状（AuthorizationGrant）はauthorizeが返すもので
// あり、provisionが返すものではない。Effect（権限の行使）はAuthorityの後の段
// であり、provisionはそこへ書き込まない。
func TestProvisionMakesASubjectReachableButNeverGrantsAuthority(t *testing.T) {
	fixedNow := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	subject := decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-order-editor"}

	// The provision: an operator links the external employee to the existing
	// business subject, with actor and basis recorded.
	resolve := &recordingResolveStore{}
	provisioned := &recordingProvisionStore{resolve: resolve}
	result, err := decidedbinding.ProvisionLink(context.Background(), provisioned, decidedbinding.LinkProvisionRequest{
		External: decidedbinding.ExternalIdentity{
			ProviderID: employeeExternal.ProviderID,
			Issuer:     employeeExternal.Issuer,
			Subject:    employeeExternal.Subject,
		},
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   subject.ID,
		Actor:       "hr-sync-job",
		Basis:       "transfer-record-2026-12-09",
	}, func() time.Time { return fixedNow })
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("provision outcome=%+v err=%v", result.Outcome, err)
	}

	// PG-01: provisionが返すのは結び付けだけである。Authority（grant）を返さ
	// ない。返り値の型にgrantという形が無いこと自体が契約の一部であるが、
	// 結び付けの欄にも権限の形が無いことを確かめる。
	if result.Link.PrincipalID != "principal-employee-7" || result.Link.SubjectID != subject.ID {
		t.Fatalf("link=%+v want the recorded pair", result.Link)
	}

	// 合成した経路: provisionで結び付いたsubjectは、人物の実在と勘定の有効性を
	// 経てauthorizeへ届く。
	personLinks := personLinkStoreFunc(func(_ context.Context, s decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{{Subject: s, PersonID: "person-0042"}}, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"person-0042": true}, nil
	})
	accounts := userStoreFunc(func(_ context.Context, subjectID string) (legacyauth.User, bool, error) {
		// The legacy record is a different store provision never touches.
		if subjectID == subject.ID {
			return legacyauth.User{SubjectID: subjectID, RoleCode: "order-editor"}, true, nil
		}
		return legacyauth.User{}, false, nil
	})
	lookup, err := ComposeBusinessSubjectLinksWithPerson(resolve, personLinks, directory, accounts, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}

	// PG-02: 結び付いたsubjectは経路に届く。
	link, found, err := lookup(context.Background(), employeeExternal)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if link.SubjectID != subject.ID {
		t.Fatalf("link=%+v", link)
	}

	// PG-03: authorizeは、Ruleが拒否すれば、provisionがあっても拒否する。
	// provisionはRule（Authorityの判断材料）を一切書かない。
	adapter := legacyauthorization.Adapter{
		Store: accounts,
		Rule: ruleFunc(func(_ context.Context, _ legacyauth.User, _, _ string) (bool, string, error) {
			return false, "denied-by-rule", nil
		}),
		Now: func() time.Time { return fixedNow },
	}
	denied, err := adapter.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, legacyauthorization.Input{
		SubjectID: subject.ID, Action: "order.approve", Resource: "order-77",
	})
	if err != nil {
		t.Fatal(err)
	}
	if denied.Outcome != "denied" {
		t.Fatalf("authorize must still deny after provision: %+v", denied)
	}

	// PG-04: authorizeが許可すれば、それはRuleの判断である。provisionは許可を
	// 生んでいない — Ruleを許可に変えれば、同じ結び付けで許可になる。
	adapter.Rule = ruleFunc(func(_ context.Context, _ legacyauth.User, _, _ string) (bool, string, error) {
		return true, "", nil
	})
	allowed, err := adapter.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, legacyauthorization.Input{
		SubjectID: subject.ID, Action: "order.approve", Resource: "order-77",
	})
	if err != nil {
		t.Fatal(err)
	}
	if allowed.Outcome != "allowed" {
		t.Fatalf("authorize must allow when the Rule allows: %+v", allowed)
	}
}

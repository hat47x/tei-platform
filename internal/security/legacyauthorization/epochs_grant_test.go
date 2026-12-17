package legacyauthorization_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
)

// authorizeStoreFunc は、既存システム側のUser表を模すSubjectStoreである。
type authorizeStoreFunc func(context.Context, string) (legacyauth.User, bool, error)

func (f authorizeStoreFunc) FindBySubject(ctx context.Context, subject string) (legacyauth.User, bool, error) {
	return f(ctx, subject)
}

type ruleFunc func(ctx context.Context, user legacyauth.User, action, resource string) (bool, string, error)

func (f ruleFunc) Evaluate(ctx context.Context, user legacyauth.User, action, resource string) (bool, string, error) {
	return f(ctx, user, action, resource)
}

type epochReaderFunc func(ctx context.Context, input legacyauthorization.Input) (legacyauthorization.AuthorityEpochs, error)

func (f epochReaderFunc) ReadAuthorizationEpochs(ctx context.Context, input legacyauthorization.Input) (legacyauthorization.AuthorityEpochs, error) {
	return f(ctx, input)
}

// EG-01〜04: authorizeが返すGrantは、EpochReaderが正本から読んだ版を運ぶ。provis
// ion（Identity Linkの作成）はEpochReaderを実装せず、版を組み立てられない。
// Effect段（effectcommit）は、版が無い・ゼロのGrantを拒否する。この二つで、
// provision経路がEffect段へ届く経路が無いことを合成で固定する。
//
// 前提（PG-01〜04・PG-DB-01・02の契約）: provisionはidentity_linkの表だけを書き、
// legacy側のUser表と認可正本の表には書かない。よって、provisionだけを行った配
// 置では、EpochReaderが読む版は存在しない。
type epochFixture struct {
	link decidedbinding.Link
}

// EG-01: EpochReader無しのAdapterが返すGrantのEpochsはnilである。Effect段は
// そのGrantをvalidate()で拒否する。
// EG-02: EpochReader有りのAdapterが返すGrantのEpochsは、Readerが読んだ版そのま
// まである。provisionが組み立てた数値は入らない。
// EG-03: provision（decidedbinding.ProvisionLink）はEpochReaderインターフェースを実装
// しない。版を読む経路がprovisionに無いことの型による固定。
// EG-04: EpochReaderがErrAuthorityInactiveを返したら、authorizeはallowed=false
// の業務拒否へ変換する。版が読めないことを技術障害に化けさせない。
func TestAuthorizeGrantCarriesTheReadEpochsAndNeverAFabricatedOne(t *testing.T) {
	fixedNow := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	input := legacyauthorization.Input{
		SubjectID: "subject-order-editor", Action: "order.approve", Resource: "order-77",
	}
	store := authorizeStoreFunc(func(_ context.Context, subjectID string) (legacyauth.User, bool, error) {
		return legacyauth.User{SubjectID: subjectID, RoleCode: "order-editor"}, true, nil
	})
	rule := ruleFunc(func(_ context.Context, _ legacyauth.User, _, _ string) (bool, string, error) {
		return true, "", nil
	})

	// EG-01: EpochReader無し。
	adapterNoEpochs := legacyauthorization.Adapter{Store: store, Rule: rule, Now: func() time.Time { return fixedNow }}
	granted, err := adapterNoEpochs.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, input)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(granted.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var grantNoEpochs legacyauthorization.AuthorizationGrant
	if err := json.Unmarshal(raw, &grantNoEpochs); err != nil {
		t.Fatal(err)
	}
	if grantNoEpochs.Epochs != nil {
		t.Fatalf("an adapter without an EpochReader must not produce epochs: %+v", grantNoEpochs.Epochs)
	}

	// EG-02: EpochReader有り。Readerが読んだ版がそのままGrantに入る。
	readCalls := 0
	adapterWithEpochs := legacyauthorization.Adapter{
		Store: store, Rule: rule,
		EpochReader: epochReaderFunc(func(_ context.Context, in legacyauthorization.Input) (legacyauthorization.AuthorityEpochs, error) {
			readCalls++
			if in.SubjectID != input.SubjectID {
				t.Fatalf("epoch read for %q want %q", in.SubjectID, input.SubjectID)
			}
			return legacyauthorization.AuthorityEpochs{Source: "authorization-primary", SubjectLink: 7, Membership: 3, Policy: 5}, nil
		}),
		Now: func() time.Time { return fixedNow },
	}
	granted, err = adapterWithEpochs.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, input)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(granted.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var grantWithEpochs legacyauthorization.AuthorizationGrant
	if err := json.Unmarshal(raw, &grantWithEpochs); err != nil {
		t.Fatal(err)
	}
	if grantWithEpochs.Epochs == nil || grantWithEpochs.Epochs.SubjectLink != 7 || grantWithEpochs.Epochs.Membership != 3 || grantWithEpochs.Epochs.Policy != 5 {
		t.Fatalf("grant epochs=%+v want the read versions", grantWithEpochs.Epochs)
	}
	// 評価前後で正本版を照合するため、読みは2回走る（adapterの文書化された挙動）。
	if readCalls != 2 {
		t.Fatalf("epoch reads=%d want 2 (before and after the rule evaluation)", readCalls)
	}

	// EG-03: provision（decidedbinding.ProvisionLink）はEpochReaderではない。
	var provision any = decidedbinding.ProvisionLink
	if _, ok := provision.(legacyauthorization.EpochReader); ok {
		t.Fatal("provision must not implement the EpochReader interface")
	}

	// EG-04: 正本が明示的に失効しているとき、authorizeは業務拒否を返す。
	adapterInactive := legacyauthorization.Adapter{
		Store: store, Rule: rule,
		EpochReader: epochReaderFunc(func(_ context.Context, in legacyauthorization.Input) (legacyauthorization.AuthorityEpochs, error) {
			return legacyauthorization.AuthorityEpochs{}, legacyauthorization.ErrAuthorityInactive
		}),
		Now: func() time.Time { return fixedNow },
	}
	denied, err := adapterInactive.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, input)
	if err != nil {
		t.Fatalf("a business denial must not surface as an execution error: %v", err)
	}
	if denied.Outcome != "denied" {
		t.Fatalf("outcome=%q want denied", denied.Outcome)
	}
	var denial legacyauthorization.AuthorizationDenial
	rawDenial, err := json.Marshal(denied.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawDenial, &denial); err != nil {
		t.Fatal(err)
	}
	if denial.Reason == "" {
		t.Fatalf("denial=%+v want a reason", denial)
	}
}

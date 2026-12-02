package identitylink

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Provisionは、外部IdPの主体とアプリケーション側識別子の結び付きを、記録として
// 追加する境界である。解決（Resolve）が読取り側の境界であるのに対し、こちらは
// 結び付けを作る側であり、作った主体と根拠を残す。
//
// ここでも認証も認可もしない。結び付けを**してよい**のは誰かは、この層では決めず、
// 呼出側の現在のAuthorityが決める。この層が保証するのは次の三つだけである。
//
//  1. 結び付けは誰かの決定としてのみ作られる（actorとbasisを欠く決定を作らない）。
//  2. 主体は自分の結び付けを自分で作れない。IdPの主体を他人の業務subjectへ
//     結び付ける操作は、外部識別子を持つ本人が単独で実行できない。
//  3. 作られた結び付けと取り消しは、後から読める記録として残る。
//
// 監査記録の保存・保持期間・署名はこの層の責務ではない（#2845のOwner）。

// ProvisionRequestは、一つの結び付けを作る決定である。
type ProvisionRequest struct {
	// Externalは、外部IdPが確認した主体である。検証済みであることは呼出側の責務。
	External ExternalIdentity
	// PrincipalIDは、結び付けるアプリケーション側の主体識別子である。
	PrincipalID string
	// Scopeは、業務subjectまで届くか、principalだけで閉じるかを決める。
	Scope Scope
	// SubjectIDは、ScopeがScopeBusinessSubjectのときだけ設定する。
	SubjectID string
	// NotAfterは結び付けの有効期限である。ゼロ値は期限なしを表し、
	// 期限なしの結び付けが妥当かは案件のPolicyが決める。
	NotAfter time.Time
	// Actorは、この決定を行った主体である。空は拒否する。
	Actor string
	// Basisは、なぜこの結び付けをしてよいかの根拠である（人事の異動記録のID、
	// 本人確認の記録、管理者の承認など）。空は拒否する。
	Basis string
}

// ProvisionOutcomeは、結び付けの追加結果である。
type ProvisionOutcome string

const (
	// ProvisionCreatedは、結び付けが新たに記録されたことを表す。
	ProvisionCreated ProvisionOutcome = "created"
	// ProvisionRefusedは、現在の結び付けと衝突したため記録しなかったことを表す。
	// 実行障害ではない。
	ProvisionRefused ProvisionOutcome = "refused"
)

// RefusalReasonDuplicateは、同じ外部識別子に現在有効な結び付けが既にあることを
// 表す。黙って上書きせず、明示的な取り消しを要求する。
const RefusalReasonDuplicate = "duplicate_current_link"

// ProvisionResultは、追加の結果である。
type ProvisionResult struct {
	Outcome ProvisionOutcome
	Reason  string
	Link    Link
}

// ProvisionStoreは、結び付けの記録を追加する保存先である。
//
// AppendLinkは、同じ外部識別子に現在有効な結び付けが既にある場合、
// duplicatedをtrueで返して何も書かない。追加と一意性の確認を別の呼出しへ
// 分けると、確認と追加の間に別の決定が入り得るため、保存先の一つの操作にする。
// 保存先はActorとBasisを記録し、後から決定をたどれるようにしなければならない。
type ProvisionStore interface {
	AppendLink(context.Context, Link, string, string) (duplicated bool, err error)
}

// Provisionは、結び付けを一つ作る。
//
// 返すerrorは、要求が不完全であること、または保存先の障害である。
// 現在の結び付けと衝突したことはProvisionRefusedとして返し、errorにしない。
func Provision(ctx context.Context, store ProvisionStore, request ProvisionRequest, now func() time.Time) (ProvisionResult, error) {
	if ctx == nil {
		return ProvisionResult{}, errors.New("no context is specified to provision an identity link")
	}
	if store == nil {
		return ProvisionResult{}, errors.New("no identity link provision store is specified")
	}
	if now == nil {
		return ProvisionResult{}, errors.New("no clock is specified to provision an identity link")
	}
	if err := validateExternalIdentity(request.External); err != nil {
		return ProvisionResult{}, fmt.Errorf("the external identity to link is incomplete: %w", err)
	}

	link := Link{
		ExternalIdentity: request.External,
		PrincipalID:      request.PrincipalID,
		Scope:            request.Scope,
		SubjectID:        request.SubjectID,
		NotAfter:         request.NotAfter,
	}
	if err := validateLink(link); err != nil {
		return ProvisionResult{}, err
	}

	// 決定の主体と根拠を欠く結び付けを作らない。由来の分からない結び付けは、
	// 後から取り消してよいかを判断できない。
	if err := validateComponent("provisioning actor", request.Actor); err != nil {
		return ProvisionResult{}, fmt.Errorf("the decision has no identifiable actor: %w", err)
	}
	if err := validateComponent("provisioning basis", request.Basis); err != nil {
		return ProvisionResult{}, fmt.Errorf("the decision has no basis: %w", err)
	}

	// 外部識別子を提示できる者が、その識別子を任意のアプリケーション主体へ
	// 結び付けられてはならない。実際の本人確認や承認は呼出側のAuthorityが行うが、
	// 少なくとも「自分自身の決定」を無条件に通す構成にはしない。
	if request.Actor == request.PrincipalID {
		return ProvisionResult{}, fmt.Errorf("a subject cannot provision its own identity link")
	}

	// 期限が既に過ぎている結び付けは、作った瞬間から無効であり、
	// 記録だけが残る。作らない。
	current := now()
	if !request.NotAfter.IsZero() && !current.Before(request.NotAfter) {
		return ProvisionResult{}, fmt.Errorf("an identity link cannot be provisioned already expired")
	}

	duplicated, err := store.AppendLink(ctx, link, request.Actor, request.Basis)
	if err != nil {
		return ProvisionResult{}, fmt.Errorf("the identity link could not be recorded: %w", err)
	}
	if duplicated {
		return ProvisionResult{Outcome: ProvisionRefused, Reason: RefusalReasonDuplicate}, nil
	}
	return ProvisionResult{Outcome: ProvisionCreated, Link: link}, nil
}

// RevokeRequestは、一つの結び付けを取り消す決定である。
type RevokeRequest struct {
	External    ExternalIdentity
	PrincipalID string
	Actor       string
	Basis       string
}

// RevokeOutcomeは、取り消しの結果である。
type RevokeOutcome string

const (
	// RevokeRevokedは、結び付けが取り消されたことを表す。
	RevokeRevoked RevokeOutcome = "revoked"
	// RevokeNotFoundは、取り消すべき現在の結び付けが無かったことを表す。
	// 実行障害ではなく、同じ結果になるため再送しても安全である。
	RevokeNotFound RevokeOutcome = "not-found"
)

// RevokeStoreは、結び付けを取り消す保存先である。
// 対象の結び付けが無ければrevokedをfalseで返す。
type RevokeStore interface {
	RevokeLink(context.Context, ExternalIdentity, string, string, string) (revoked bool, err error)
}

// Revokeは、結び付けを取り消す。
//
// 取り消しは追加と同じく決定であり、ActorとBasisを要求する。
// 対象が無いことはRevokeNotFoundとして返し、errorにしない。取り消しは
// 冪等であり、再送しても状態は変わらない。
func Revoke(ctx context.Context, store RevokeStore, request RevokeRequest) (RevokeOutcome, error) {
	if ctx == nil {
		return "", errors.New("no context is specified to revoke an identity link")
	}
	if store == nil {
		return "", errors.New("no identity link revocation store is specified")
	}
	if err := validateExternalIdentity(request.External); err != nil {
		return "", fmt.Errorf("the external identity to revoke is incomplete: %w", err)
	}
	if err := validateComponent("revoking actor", request.Actor); err != nil {
		return "", fmt.Errorf("the decision has no identifiable actor: %w", err)
	}
	if err := validateComponent("revoking basis", request.Basis); err != nil {
		return "", fmt.Errorf("the decision has no basis: %w", err)
	}
	if err := validateComponent("application principal identity", request.PrincipalID); err != nil {
		return "", fmt.Errorf("the revocation does not name which link to revoke: %w", err)
	}
	if request.Actor == request.PrincipalID {
		return "", fmt.Errorf("a subject cannot revoke its own identity link without a separate decision")
	}
	if strings.ContainsAny(request.PrincipalID, "\x00\r\n") {
		return "", errors.New("application principal identity contains a control character")
	}

	revoked, err := store.RevokeLink(ctx, request.External, request.PrincipalID, request.Actor, request.Basis)
	if err != nil {
		return "", fmt.Errorf("the identity link could not be revoked: %w", err)
	}
	if !revoked {
		return RevokeNotFound, nil
	}
	return RevokeRevoked, nil
}

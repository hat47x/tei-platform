package decidedbinding

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ProvisionLinkは、外部IdPの主体とアプリケーション側識別子の結び付きを、記録として
// 追加する境界である。解決（ResolveLink）が読取り側の境界であるのに対し、こちらは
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

// LinkProvisionRequestは、一つの結び付けを作る決定である。
type LinkProvisionRequest struct {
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

// LinkProvisionResultは、追加の結果である。
type LinkProvisionResult struct {
	Outcome ProvisionOutcome
	Reason  string
	Link    Link
}

// LinkProvisionStoreは、結び付けの記録を追加する保存先である。
//
// AppendLinkは、同じ外部識別子に現在有効な結び付けが既にある場合、
// duplicatedをtrueで返して何も書かない。追加と一意性の確認を別の呼出しへ
// 分けると、確認と追加の間に別の決定が入り得るため、保存先の一つの操作にする。
// 保存先はActorとBasisを記録し、後から決定をたどれるようにしなければならない。
type LinkProvisionStore interface {
	AppendLink(context.Context, Link, string, string) (duplicated bool, err error)
}

// ProvisionLinkは、結び付けを一つ作る。
//
// 返すerrorは、要求が不完全であること、または保存先の障害である。
// 現在の結び付けと衝突したことはProvisionRefusedとして返し、errorにしない。
func ProvisionLink(ctx context.Context, store LinkProvisionStore, request LinkProvisionRequest, now func() time.Time) (LinkProvisionResult, error) {
	if ctx == nil {
		return LinkProvisionResult{}, errors.New("no context is specified to provision an identity link")
	}
	if store == nil {
		return LinkProvisionResult{}, errors.New("no identity link provision store is specified")
	}
	if now == nil {
		return LinkProvisionResult{}, errors.New("no clock is specified to provision an identity link")
	}
	if err := validateExternalIdentity(request.External); err != nil {
		return LinkProvisionResult{}, fmt.Errorf("the external identity to link is incomplete: %w", err)
	}

	link := Link{
		ExternalIdentity: request.External,
		PrincipalID:      request.PrincipalID,
		Scope:            request.Scope,
		SubjectID:        request.SubjectID,
		NotAfter:         request.NotAfter,
	}
	if err := validateLink(link); err != nil {
		return LinkProvisionResult{}, err
	}

	// 決定の主体と根拠を欠く結び付けを作らない。外部識別子を提示できる者が、その識別子を
	// 任意のアプリケーション主体へ結び付けられてはならない。実際の本人確認や承認は
	// 呼出側のAuthorityが行うが、少なくとも「自分自身の決定」を無条件に通す構成にしない。
	if err := validateDecision(request.Actor, request.Basis, request.PrincipalID); err != nil {
		return LinkProvisionResult{}, err
	}
	if err := validateNotExpired(request.NotAfter, now); err != nil {
		return LinkProvisionResult{}, err
	}

	duplicated, err := store.AppendLink(ctx, link, request.Actor, request.Basis)
	outcome, err := provisionOutcome(duplicated, err, "identity link")
	if err != nil {
		return LinkProvisionResult{}, err
	}
	if outcome == ProvisionRefused {
		return LinkProvisionResult{Outcome: outcome, Reason: RefusalReasonDuplicate}, nil
	}
	return LinkProvisionResult{Outcome: outcome, Link: link}, nil
}

// LinkRevokeRequestは、一つの結び付けを取り消す決定である。
type LinkRevokeRequest struct {
	External    ExternalIdentity
	PrincipalID string
	Actor       string
	Basis       string
}

// LinkRevokeStoreは、結び付けを取り消す保存先である。
// 対象の結び付けが無ければrevokedをfalseで返す。
type LinkRevokeStore interface {
	RevokeLink(context.Context, ExternalIdentity, string, string, string) (revoked bool, err error)
}

// RevokeLinkは、結び付けを取り消す。
//
// 取り消しは追加と同じく決定であり、ActorとBasisを要求する。
// 対象が無いことはRevokeNotFoundとして返し、errorにしない。取り消しは
// 冪等であり、再送しても状態は変わらない。
func RevokeLink(ctx context.Context, store LinkRevokeStore, request LinkRevokeRequest) (RevokeOutcome, error) {
	if ctx == nil {
		return "", errors.New("no context is specified to revoke an identity link")
	}
	if store == nil {
		return "", errors.New("no identity link revocation store is specified")
	}
	if err := validateExternalIdentity(request.External); err != nil {
		return "", fmt.Errorf("the external identity to revoke is incomplete: %w", err)
	}
	if err := validateDecision(request.Actor, request.Basis, request.PrincipalID); err != nil {
		return "", err
	}
	if err := validateComponent("application principal identity", request.PrincipalID); err != nil {
		return "", fmt.Errorf("the revocation does not name which link to revoke: %w", err)
	}

	revoked, err := store.RevokeLink(ctx, request.External, request.PrincipalID, request.Actor, request.Basis)
	return revokeOutcome(revoked, err, "identity link")
}

// Package decidedbinding は、「誰かが同じ主体だと決めた」結び付けの記録を扱う。
//
// 二つの使い方が、同じ不変条件を共有する。
//
//   - 外部IdPの主体（Provider・Issuer・Subjectの三つ組）とアプリケーションの
//     principal、および必要なら業務認可subjectの結び付き（Link）。
//   - 認可subjectと組織モデルのPersonの結び付き（PersonLink）。
//
// 共有するのは、一意性（同じ鍵に現在有効な結び付けは高々一つ）、期限（NotAfterちょうどは
// 失効）、取り消しの追記（過去の記録を消さない）、決定（ActorとBasisを要求し、自己決定を
// 拒否する）の規則だけである。主体の種類（SubjectKind）と組織の範囲（Provider・Issuer）は
// 一つの鍵へ潰さず、使い方ごとの型と表に分けたままにする。
//
// この層は認証も認可もしない。所属・役割・Membershipも導出しない。
// 設計の全体は plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md を参照。
package decidedbinding

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Outcome は、結び付きの解決結果である。
type Outcome string

const (
	// OutcomeLinked は、現在有効な結び付きが一意に決まったことを表す。
	OutcomeLinked Outcome = "linked"
	// OutcomeDenied は、結び付きを確定できなかったことを表す。実行障害ではない。
	OutcomeDenied Outcome = "denied"
)

// ProvisionOutcome は、結び付けの追加結果である。
type ProvisionOutcome string

const (
	// ProvisionCreated は、結び付けが新たに記録されたことを表す。
	ProvisionCreated ProvisionOutcome = "created"
	// ProvisionRefused は、現在の結び付けと衝突したため記録しなかったことを表す。
	ProvisionRefused ProvisionOutcome = "refused"
)

// RefusalReasonDuplicate は、同じ鍵に現在有効な結び付けが既にあることを表す。
// 黙って上書きせず、明示的な取り消しを要求する。
const RefusalReasonDuplicate = "duplicate_current_link"

// RevokeOutcome は、取り消しの結果である。
type RevokeOutcome string

const (
	RevokeRevoked RevokeOutcome = "revoked"
	// RevokeNotFound は、取り消すべき現在の結び付けが無かったことを表す。
	// 実行障害ではなく、再送しても安全である。
	RevokeNotFound RevokeOutcome = "not-found"
)

// current は、結び付きの現在有効かの判定を共有するための制約である。
type current interface {
	isCurrent(now time.Time) bool
}

// resolveCurrent は、鍵に対応する現在有効な結び付きを一つだけ決める。
// 見つからなければfound=falseを返す。保存先の不整合（別の鍵を返した、有効な行が複数）は
// 業務上の拒否ではなく実行エラーとして返す。
func resolveCurrent[K comparable, L current](
	ctx context.Context, noun string, key K,
	find func(context.Context, K) ([]L, error), keyOf func(L) K,
	now func() time.Time, ambiguous error,
) (link L, found bool, err error) {
	links, err := find(ctx, key)
	if err != nil {
		return link, false, fmt.Errorf("%s store could not be read: %w", noun, err)
	}
	var live []L
	for _, candidate := range links {
		// 保存先が要求と異なる鍵を返した場合は、その主体へ解決しない。
		if keyOf(candidate) != key {
			return link, false, fmt.Errorf("%s store returned a link for a different key", noun)
		}
		if candidate.isCurrent(now()) {
			live = append(live, candidate)
		}
	}
	switch len(live) {
	case 0:
		return link, false, nil
	case 1:
		return live[0], true, nil
	}
	return link, false, fmt.Errorf("%w for the presented key", ambiguous)
}

// validateDecision は、作成・取り消しに共通の決定の要件を検査する。
// 由来の分からない結び付けは後から取り消してよいかを判断できないため、ActorとBasisを要求する。
// self は決定の対象の主体である。外部識別子を提示できる者が自分自身の結び付けを
// 単独で決められないよう、Actorがselfと一致する決定を拒否する。
func validateDecision(actor, basis, self string) error {
	if err := validateComponent("actor", actor); err != nil {
		return fmt.Errorf("the decision has no identifiable actor: %w", err)
	}
	if err := validateComponent("basis", basis); err != nil {
		return fmt.Errorf("the decision has no basis: %w", err)
	}
	if actor == self {
		return errors.New("a subject cannot decide its own binding without a separate decision")
	}
	return nil
}

// validateNotExpired は、期限が既に過ぎている結び付けを作らない。
// 作った瞬間から無効で、記録だけが残るためである。
func validateNotExpired(notAfter time.Time, now func() time.Time) error {
	if !notAfter.IsZero() && !now().Before(notAfter) {
		return errors.New("a binding cannot be provisioned already expired")
	}
	return nil
}

// validateComponent は空値と制御文字だけを拒否する。前後の空白を削って
// 一致させることはしない。正規化は別の識別子を同じものにする。
func validateComponent(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is empty", name)
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return fmt.Errorf("%s contains a control character", name)
	}
	return nil
}

func provisionOutcome(duplicated bool, err error, noun string) (ProvisionOutcome, error) {
	if err != nil {
		return "", fmt.Errorf("the %s could not be recorded: %w", noun, err)
	}
	if duplicated {
		return ProvisionRefused, nil
	}
	return ProvisionCreated, nil
}

func revokeOutcome(revoked bool, err error, noun string) (RevokeOutcome, error) {
	if err != nil {
		return "", fmt.Errorf("the %s could not be revoked: %w", noun, err)
	}
	if !revoked {
		return RevokeNotFound, nil
	}
	return RevokeRevoked, nil
}

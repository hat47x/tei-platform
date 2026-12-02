// Package identitylink は、外部IdPが確認した識別子（発行者と主体IDの組）を、
// アプリケーションのprincipal、および必要なら既存の業務認可subjectへ結び付ける。
//
// ここで作るのは既存の二つの識別子の間の「結び付き」だけである。TEI User、
// Person、Tenant、組織モデルの第二台帳を作らない。解決は権限を付与せず、
// 所属・役割・Membershipを導出しない。認証の実現はADR-0044に従いCoreの外に置き、
// 認可の判定は既存のsecurity.authorize Capabilityへ委ねる。
//
// 一つのStoreは一つの配備境界に属する。同じStoreを複数のTenant境界で共有しない。
// Tenantは検証済みの資格情報からHostが決めるものであり、要求本文からは決めない。
package identitylink

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrAmbiguousLink は、同じ外部識別子に有効な結び付きが複数あることを示す。
// どれか一つを選ぶより、結び付けの新規作成側で一意性を直すまで拒否する。
var ErrAmbiguousLink = errors.New("more than one current identity link")

// ExternalIdentity は、外部IdPが確認した主体を、配備が選んだProvider・
// 検証済みの発行者・Subjectsの三つ組で表す。
//
// 表示名、メールアドレス、従業員番号、部署コード、アプリケーション側の
// principal識別子は、この三つ組の代わりにしない。
type ExternalIdentity struct {
	// ProviderID は、Hostが配備時に選択した認証Providerの識別子である。
	ProviderID string
	// Issuer は、トークンのiss等としてIdP自身が名乗り、Hostが検証した発行者である。
	// 末尾の"/"、既定ポート、大小文字の違いを正規化しない。別の文字列は別の発行者である。
	Issuer string
	// Subject は、そのIssuerの下で安定な主体識別子である。三つ組の一部としてだけ扱う。
	Subject string
}

// Scope は、結び付きがアプリケーションのprincipalだけで閉じるか、
// 既存の業務認可subjectまで届くかを表す。
type Scope string

const (
	// ScopePrincipalOnly は、業務subjectを持たない利用者である。
	// B2Cの消費者・ゲスト購入者など、組織のMembershipを前提としない主体に使う。
	// このScopeは業務認可へ渡すsubjectを提供しない。
	ScopePrincipalOnly Scope = "principal-only"
	// ScopeBusinessSubject は、既存の業務認可subjectへ届く結び付きである。
	// B2Bの従業員など、外部IdPの主体と業務上の主体が別に存在する場合に使う。
	ScopeBusinessSubject Scope = "business-subject"
)

// Link は、外部識別子とアプリケーション側識別子の一つの結び付きである。
// 結び付きの来歴（誰がいつ作ったか）と現在Trustは、この値の外で扱う。
type Link struct {
	ExternalIdentity
	// PrincipalID は、HostのSessionが持つアプリケーション側の主体識別子である。
	PrincipalID string
	Scope       Scope
	// SubjectID は、ScopeがScopeBusinessSubjectのときだけ設定する。
	// ScopePrincipalOnlyでは空でなければならない（subjectの取り違えを防ぐ）。
	SubjectID string
	// Revoked は、この結び付きが明示的に失効したことを示す。
	Revoked bool
	// NotAfter は、この結び付きの有効期限である。ゼロ値は期限なしを表す。
	// 期限ちょうどの時点は失効として扱う（半開区間）。
	NotAfter time.Time
}

// Store は、既存の結び付きの保存先を読む境界である。
//
// 三つ組の完全一致で検索し、発行者の正規化・subjectの大小文字変換・
// メールアドレスによる代替検索を行わない。Revokedのものも返す。失効の扱いは
// Resolveへ集約し、保存先が独自に存在を隠さないようにする。
//
// 同じ三つ組に有効な結び付きが複数ある場合は、どれかを選ばず、Resolveが
// ErrAmbiguousLinkとして拒否できる形で返す。
type Store interface {
	FindByExternalIdentity(context.Context, ExternalIdentity) ([]Link, error)
}

// Outcome は、結び付きの解決結果である。
type Outcome string

const (
	// OutcomeLinked は、現在有効な結び付きが一意に決まったことを表す。
	OutcomeLinked Outcome = "linked"
	// OutcomeDenied は、結び付きを確定できなかったことを表す。
	// 実行障害ではない。
	OutcomeDenied Outcome = "denied"
)

// ReasonUnknownIdentity は、結び付きが無い、失効した、期限が切れた、
// または別の発行者・別のsubjectだったことを、利用者へ区別せずに返す理由である。
// 存在・失効・期限の区別は、未認証の要求元へ開示しない。
const ReasonUnknownIdentity = "unknown_identity"

// Resolution は、Resolveの結果である。OutcomeDeniedのとき理由は
// ReasonUnknownIdentityに限り、どの原因だったかを区別しない。
type Resolution struct {
	Outcome Outcome
	Reason  string
	Link    Link
}

// Linked は、現在有効な結び付きが決まったかを返す。
func (r Resolution) Linked() bool { return r.Outcome == OutcomeLinked }

// Resolve は、提示された外部識別子に対応する現在の結び付きを決める。
//
// 返すerrorは実行エラーだけである。結び付きが無いこと・失効・期限切れは
// OutcomeDeniedとして返し、errorへ変換しない。
// 保存先の不整合（要求と異なる三つ組を返した、有効な結び付きが複数ある、
// 結び付きの内容が不完全）は、業務上の拒否ではなく実行エラーとして返す。
func Resolve(ctx context.Context, store Store, presented ExternalIdentity, now func() time.Time) (Resolution, error) {
	if ctx == nil {
		return Resolution{}, errors.New("no context is specified to resolve an identity link")
	}
	if store == nil {
		return Resolution{}, errors.New("no identity link store is specified")
	}
	if now == nil {
		// 時計を渡さない呼出しは、期限の判定を暗黙の現在時刻へ落とさない。
		return Resolution{}, errors.New("no clock is specified to resolve an identity link")
	}
	// 完全性のない提示値は、既定の主体や空の主体へ解決しない。
	if err := validateExternalIdentity(presented); err != nil {
		return Resolution{}, fmt.Errorf("presented external identity is incomplete: %w", err)
	}

	links, err := store.FindByExternalIdentity(ctx, presented)
	if err != nil {
		return Resolution{}, fmt.Errorf("identity link store could not be read: %w", err)
	}

	current := make([]Link, 0, len(links))
	for _, link := range links {
		// 保存先が要求と異なる三つ組を返した場合は、その主体へ解決しない。
		if link.ExternalIdentity != presented {
			return Resolution{}, fmt.Errorf("identity link store returned a link for a different external identity")
		}
		if link.Revoked {
			continue
		}
		if !link.NotAfter.IsZero() && !now().Before(link.NotAfter) {
			continue
		}
		current = append(current, link)
	}

	switch len(current) {
	case 0:
		return Resolution{Outcome: OutcomeDenied, Reason: ReasonUnknownIdentity}, nil
	case 1:
	default:
		return Resolution{}, fmt.Errorf("%w for the presented external identity", ErrAmbiguousLink)
	}

	link := current[0]
	if err := validateLink(link); err != nil {
		return Resolution{}, err
	}
	return Resolution{Outcome: OutcomeLinked, Link: link}, nil
}

func validateExternalIdentity(identity ExternalIdentity) error {
	if err := validateComponent("provider identity", identity.ProviderID); err != nil {
		return err
	}
	if err := validateComponent("issuer", identity.Issuer); err != nil {
		return err
	}
	return validateComponent("subject identity", identity.Subject)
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

func validateLink(link Link) error {
	if link.PrincipalID == "" {
		return errors.New("identity link has no application principal identity")
	}
	if strings.ContainsAny(link.PrincipalID, "\x00\r\n") {
		return errors.New("identity link principal identity contains a control character")
	}
	switch link.Scope {
	case ScopePrincipalOnly:
		// principalだけで閉じる結び付きがsubjectを持つと、呼出側が
		// そのsubjectを業務認可へ渡せてしまう。宣言と内容を一致させる。
		if link.SubjectID != "" {
			return errors.New("principal-only identity link must not carry a business subject")
		}
	case ScopeBusinessSubject:
		if err := validateComponent("business subject identity", link.SubjectID); err != nil {
			return fmt.Errorf("business-subject identity link is incomplete: %w", err)
		}
	default:
		return fmt.Errorf("identity link declares unknown scope %q", link.Scope)
	}
	return nil
}

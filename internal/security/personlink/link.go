// Package personlink は、アプリケーションの認可subjectと、組織モデルの Person とを
// 結び付ける。
//
// なぜ明示的な橋が必要か：外部IdPの主体（iss+sub）とアプリのprincipalは Identity Link
// が結ぶ。しかし組織モデルの Person は業務上の人物であり、その二つは別の識別子である。
// 氏名・メール・従業員番号・部署コードの一致から Person を同定すると、同名の別人や
// 再入社・複数アカウントの取り違えが起きる。この層は**同じ人物だと誰かが決定した
// 記録**だけを扱い、推測をしない。
//
// この層が決めないこと：
//
//   - 所属（Membership）・役職・権限の導出。Person へ結び付いたことは、その人物の
//     所属や権限を決めない。組織モデルを読むのは別のOwnerであり、この層は
//     Person 識別子を渡すだけである。
//   - 認可。Person であることは許可ではない。
//   - 認証。誰が本人かはこの層の問いではない。
//
// 設計の全体は plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md を参照。
package personlink

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tei/internal/security/identitylink"
)

// SubjectKind は、組織モデルの Person を参照する側の識別子の種類である。
//
// 同じ「subject」という語で二つのものを混ぜないために区別する。
type SubjectKind string

const (
	// SubjectAuthorization は、security.authorize が評価する業務subjectである。
	// 外部IdPの主体ではない。
	SubjectAuthorization SubjectKind = "authorization-subject"
)

// Subject は、組織モデルの Person を参照する側の識別子である。
type Subject struct {
	Kind SubjectKind
	ID   string
}

// PersonLink は、一つの Subject と一つの Person の結び付きである。
//
// 二つは多対一でも一対多でもよい（兼務・複数アカウント・再雇用のため）が、
// 一つの結び付きは「この二つは同じ人物だ」という一つの決定である。
type PersonLink struct {
	Subject Subject
	// PersonID は組織モデルの organization.person.person_id である。
	// この層は組織Dataを解釈しない。存在確認は組織モデルのOwnerが行う。
	PersonID string
	// Revoked は明示的な失効を示す。
	Revoked bool
	// NotAfter は有効期限である。ゼロ値は期限なし。
	NotAfter time.Time
}

// Store は既存の結び付きを読む境界である。
//
// Subject の完全一致で検索し、IDの正規化・大小文字変換・氏名やメールによる
// 代替検索をしない。Revokedのものも返す。失効の判断は Resolve へ集約する。
type Store interface {
	FindBySubject(context.Context, Subject) ([]PersonLink, error)
}

// Outcome は解決の結果である。
type Outcome string

const (
	// OutcomeLinked は、現在有効な Person が一意に決まったことを表す。
	OutcomeLinked Outcome = "linked"
	// OutcomeDenied は、Person を確定できなかったことを表す。実行障害ではない。
	OutcomeDenied Outcome = "denied"
)

// ReasonUnknownSubject は、結び付きが無い・失効・期限切れを区別せずに返す理由である。
// 区別すると、その subject が組織に居るかを探れてしまう。
const ReasonUnknownSubject = "unknown_subject"

// Resolution は Resolve の結果である。
type Resolution struct {
	Outcome Outcome
	Reason  string
	Link    PersonLink
}

// Linked は現在有効な結び付きが決まったかを返す。
func (r Resolution) Linked() bool { return r.Outcome == OutcomeLinked }

// ErrAmbiguousPerson は、同じ Subject に有効な Person の結び付きが複数あることを示す。
// どれか一つを選ぶより、一意性を直すまで拒否する。
var ErrAmbiguousPerson = errors.New("more than one current person link")

// Resolve は、Subject に対応する現在の Person を決める。
//
// 返すerrorは実行エラーだけである。結び付きが無い・失効・期限切れは
// OutcomeDeniedとして返す。保存先の不整合は実行エラーとして返す。
//
// **この関数は所属も権限も返さない。** Person 識別子だけを返す。
func Resolve(ctx context.Context, store Store, subject Subject, now func() time.Time) (Resolution, error) {
	if ctx == nil {
		return Resolution{}, errors.New("no context is specified to resolve a person link")
	}
	if store == nil {
		return Resolution{}, errors.New("no person link store is specified")
	}
	if now == nil {
		return Resolution{}, errors.New("no clock is specified to resolve a person link")
	}
	if err := validateSubject(subject); err != nil {
		return Resolution{}, fmt.Errorf("the subject to resolve is incomplete: %w", err)
	}

	links, err := store.FindBySubject(ctx, subject)
	if err != nil {
		return Resolution{}, fmt.Errorf("person link store could not be read: %w", err)
	}

	current := make([]PersonLink, 0, len(links))
	for _, link := range links {
		// 保存先が要求と別の Subject を返した場合、その人物へ解決しない。
		if link.Subject != subject {
			return Resolution{}, errors.New("person link store returned a link for a different subject")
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
		return Resolution{Outcome: OutcomeDenied, Reason: ReasonUnknownSubject}, nil
	case 1:
	default:
		return Resolution{}, fmt.Errorf("%w for the presented subject", ErrAmbiguousPerson)
	}

	link := current[0]
	if strings.TrimSpace(link.PersonID) == "" {
		return Resolution{}, errors.New("person link has no organization person identity")
	}
	if strings.ContainsAny(link.PersonID, "\x00\r\n") {
		return Resolution{}, errors.New("organization person identity contains a control character")
	}
	return Resolution{Outcome: OutcomeLinked, Link: link}, nil
}

func validateSubject(subject Subject) error {
	if subject.Kind != SubjectAuthorization {
		return fmt.Errorf("subject kind %q is not an authorization subject", subject.Kind)
	}
	if strings.TrimSpace(subject.ID) == "" {
		return errors.New("subject identity is empty")
	}
	if strings.ContainsAny(subject.ID, "\x00\r\n") {
		return errors.New("subject identity contains a control character")
	}
	return nil
}

// ProvisionRequest は、一つの結び付けを作る決定である。
type ProvisionRequest struct {
	Subject  Subject
	PersonID string
	NotAfter time.Time
	// Actor は決定した主体、Basis は根拠（人事記録のID、本人確認の記録、
	// 管理者の承認など）である。どちらも空は拒否する。
	Actor string
	Basis string
}

// ProvisionStore は結び付けを追加する保存先である。
// 同じ Subject に現在有効な結び付けがあれば duplicated=true で何も書かない。
type ProvisionStore interface {
	AppendPersonLink(context.Context, PersonLink, string, string) (duplicated bool, err error)
}

// ProvisionOutcome は追加の結果である。
type ProvisionOutcome string

const (
	ProvisionCreated ProvisionOutcome = "created"
	// ProvisionRefused は現在の結び付けと衝突したため記録しなかったことを表す。
	ProvisionRefused ProvisionOutcome = "refused"
)

// RefusalReasonDuplicate は、同じ Subject に現在有効な結び付けが既にあることを表す。
const RefusalReasonDuplicate = "duplicate_current_link"

// ProvisionResult は追加の結果である。
type ProvisionResult struct {
	Outcome ProvisionOutcome
	Reason  string
	Link    PersonLink
}

// Provision は結び付けを一つ作る。
//
// 氏名・メール・従業員番号のような値から Person を推測する経路は無い。
// 呼出側は「同じ人物だ」と決めた Person 識別子を渡す。
func Provision(ctx context.Context, store ProvisionStore, request ProvisionRequest, now func() time.Time) (ProvisionResult, error) {
	if ctx == nil {
		return ProvisionResult{}, errors.New("no context is specified to provision a person link")
	}
	if store == nil {
		return ProvisionResult{}, errors.New("no person link provision store is specified")
	}
	if now == nil {
		return ProvisionResult{}, errors.New("no clock is specified to provision a person link")
	}
	if err := validateSubject(request.Subject); err != nil {
		return ProvisionResult{}, fmt.Errorf("the subject to link is incomplete: %w", err)
	}

	link := PersonLink{
		Subject:  request.Subject,
		PersonID: request.PersonID,
		NotAfter: request.NotAfter,
	}
	if strings.TrimSpace(link.PersonID) == "" {
		return ProvisionResult{}, errors.New("a person link requires an organization person identity")
	}
	if strings.ContainsAny(link.PersonID, "\x00\r\n") {
		return ProvisionResult{}, errors.New("organization person identity contains a control character")
	}
	if err := validateActorBasis(request.Actor, request.Basis); err != nil {
		return ProvisionResult{}, err
	}
	// 自分の subject を自分の決定だけで Person へ結び付けられないようにする。
	if request.Actor == request.Subject.ID {
		return ProvisionResult{}, errors.New("a subject cannot provision its own person link")
	}
	current := now()
	if !request.NotAfter.IsZero() && !current.Before(request.NotAfter) {
		return ProvisionResult{}, errors.New("a person link cannot be provisioned already expired")
	}

	duplicated, err := store.AppendPersonLink(ctx, link, request.Actor, request.Basis)
	if err != nil {
		return ProvisionResult{}, fmt.Errorf("the person link could not be recorded: %w", err)
	}
	if duplicated {
		return ProvisionResult{Outcome: ProvisionRefused, Reason: RefusalReasonDuplicate}, nil
	}
	return ProvisionResult{Outcome: ProvisionCreated, Link: link}, nil
}

// RevokeStore は結び付けを取り消す保存先である。
type RevokeStore interface {
	RevokePersonLink(context.Context, Subject, string, string, string) (revoked bool, err error)
}

// RevokeOutcome は取り消しの結果である。
type RevokeOutcome string

const (
	RevokeRevoked  RevokeOutcome = "revoked"
	RevokeNotFound RevokeOutcome = "not-found"
)

// Revoke は結び付けを取り消す。取り消しも決定であり、Actor と Basis を要求する。
func Revoke(ctx context.Context, store RevokeStore, subject Subject, personID, actor, basis string) (RevokeOutcome, error) {
	if ctx == nil {
		return "", errors.New("no context is specified to revoke a person link")
	}
	if store == nil {
		return "", errors.New("no person link revocation store is specified")
	}
	if err := validateSubject(subject); err != nil {
		return "", fmt.Errorf("the subject to revoke is incomplete: %w", err)
	}
	if strings.TrimSpace(personID) == "" {
		return "", errors.New("a revocation requires the organization person identity")
	}
	if err := validateActorBasis(actor, basis); err != nil {
		return "", err
	}
	if actor == subject.ID {
		return "", errors.New("a subject cannot revoke its own person link without a separate decision")
	}

	revoked, err := store.RevokePersonLink(ctx, subject, personID, actor, basis)
	if err != nil {
		return "", fmt.Errorf("the person link could not be revoked: %w", err)
	}
	if !revoked {
		return RevokeNotFound, nil
	}
	return RevokeRevoked, nil
}

func validateActorBasis(actor, basis string) error {
	if strings.TrimSpace(actor) == "" {
		return errors.New("the decision has no identifiable actor")
	}
	if strings.ContainsAny(actor, "\x00\r\n") {
		return errors.New("the deciding actor contains a control character")
	}
	if strings.TrimSpace(basis) == "" {
		return errors.New("the decision has no basis")
	}
	if strings.ContainsAny(basis, "\x00\r\n") {
		return errors.New("the basis contains a control character")
	}
	return nil
}

// SubjectFromIdentityLink は、Identity Link の業務subjectを、この層の Subject へ写す。
//
// これは**写しであって同定ではない**。Identity Link が business-subject の
// 結び付けを返したときだけ、その SubjectID を認可subjectとして扱える。
// principal-only の結び付けには業務subjectが無いので、この関数は拒否する。
func SubjectFromIdentityLink(link identitylink.Link) (Subject, error) {
	if link.Scope != identitylink.ScopeBusinessSubject {
		return Subject{}, fmt.Errorf("a %q identity link carries no authorization subject", link.Scope)
	}
	if strings.TrimSpace(link.SubjectID) == "" {
		return Subject{}, errors.New("the identity link has no authorization subject")
	}
	return Subject{Kind: SubjectAuthorization, ID: link.SubjectID}, nil
}

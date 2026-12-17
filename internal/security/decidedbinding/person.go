// 認可subjectと、組織モデルの Person とを結び付ける使い方（PersonLink）。
//
// なぜ明示的な橋が必要か：外部IdPの主体（iss+sub）とアプリのprincipalは Link
// が結ぶ。しかし組織モデルの Person は業務上の人物であり、その二つは別の識別子である。
// 氏名・メール・従業員番号・部署コードの一致から Person を同定すると、同名の別人や
// 再入社・複数アカウントの取り違えが起きる。この使い方は**同じ人物だと誰かが決定した
// 記録**だけを扱い、推測をしない。
//
// この使い方が決めないこと：所属（Membership）・役職・権限の導出、認可、認証。
// Person へ結び付いたことは、その人物の所属や権限を決めない。

package decidedbinding

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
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

// PersonStore は既存の結び付きを読む境界である。
//
// Subject の完全一致で検索し、IDの正規化・大小文字変換・氏名やメールによる
// 代替検索をしない。Revokedのものも返す。失効の判断は ResolvePerson へ集約する。
type PersonStore interface {
	FindBySubject(context.Context, Subject) ([]PersonLink, error)
}

// ReasonUnknownSubject は、結び付きが無い・失効・期限切れを区別せずに返す理由である。
// 区別すると、その subject が組織に居るかを探れてしまう。
const ReasonUnknownSubject = "unknown_subject"

// PersonResolution は ResolvePerson の結果である。
type PersonResolution struct {
	Outcome Outcome
	Reason  string
	Link    PersonLink
}

// Linked は現在有効な結び付きが決まったかを返す。
func (r PersonResolution) Linked() bool { return r.Outcome == OutcomeLinked }

// ErrAmbiguousPerson は、同じ Subject に有効な Person の結び付きが複数あることを示す。
// どれか一つを選ぶより、一意性を直すまで拒否する。
var ErrAmbiguousPerson = errors.New("more than one current person link")

// ResolvePerson は、Subject に対応する現在の Person を決める。
//
// 返すerrorは実行エラーだけである。結び付きが無い・失効・期限切れは
// OutcomeDeniedとして返す。保存先の不整合は実行エラーとして返す。
//
// **この関数は所属も権限も返さない。** Person 識別子だけを返す。
func ResolvePerson(ctx context.Context, store PersonStore, subject Subject, now func() time.Time) (PersonResolution, error) {
	if ctx == nil {
		return PersonResolution{}, errors.New("no context is specified to resolve a person link")
	}
	if store == nil {
		return PersonResolution{}, errors.New("no person link store is specified")
	}
	if now == nil {
		return PersonResolution{}, errors.New("no clock is specified to resolve a person link")
	}
	if err := validateSubject(subject); err != nil {
		return PersonResolution{}, fmt.Errorf("the subject to resolve is incomplete: %w", err)
	}

	link, found, err := resolveCurrent(ctx, "person link", subject, store.FindBySubject,
		func(link PersonLink) Subject { return link.Subject }, now, ErrAmbiguousPerson)
	if err != nil {
		return PersonResolution{}, err
	}
	if !found {
		return PersonResolution{Outcome: OutcomeDenied, Reason: ReasonUnknownSubject}, nil
	}
	if err := validateComponent("organization person identity", link.PersonID); err != nil {
		return PersonResolution{}, fmt.Errorf("person link is incomplete: %w", err)
	}
	return PersonResolution{Outcome: OutcomeLinked, Link: link}, nil
}

// isCurrent は、取り消されておらず期限内であることを返す。期限ちょうどは失効（半開区間）。
func (l PersonLink) isCurrent(now time.Time) bool {
	return !l.Revoked && (l.NotAfter.IsZero() || now.Before(l.NotAfter))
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

// PersonProvisionRequest は、一つの結び付けを作る決定である。
type PersonProvisionRequest struct {
	Subject  Subject
	PersonID string
	NotAfter time.Time
	// Actor は決定した主体、Basis は根拠（人事記録のID、本人確認の記録、
	// 管理者の承認など）である。どちらも空は拒否する。
	Actor string
	Basis string
}

// PersonProvisionStore は結び付けを追加する保存先である。
// 同じ Subject に現在有効な結び付けがあれば duplicated=true で何も書かない。
type PersonProvisionStore interface {
	AppendPersonLink(context.Context, PersonLink, string, string) (duplicated bool, err error)
}

// PersonProvisionResult は追加の結果である。
type PersonProvisionResult struct {
	Outcome ProvisionOutcome
	Reason  string
	Link    PersonLink
}

// ProvisionPerson は結び付けを一つ作る。
//
// 氏名・メール・従業員番号のような値から Person を推測する経路は無い。
// 呼出側は「同じ人物だ」と決めた Person 識別子を渡す。
func ProvisionPerson(ctx context.Context, store PersonProvisionStore, request PersonProvisionRequest, now func() time.Time) (PersonProvisionResult, error) {
	if ctx == nil {
		return PersonProvisionResult{}, errors.New("no context is specified to provision a person link")
	}
	if store == nil {
		return PersonProvisionResult{}, errors.New("no person link provision store is specified")
	}
	if now == nil {
		return PersonProvisionResult{}, errors.New("no clock is specified to provision a person link")
	}
	if err := validateSubject(request.Subject); err != nil {
		return PersonProvisionResult{}, fmt.Errorf("the subject to link is incomplete: %w", err)
	}

	link := PersonLink{
		Subject:  request.Subject,
		PersonID: request.PersonID,
		NotAfter: request.NotAfter,
	}
	if err := validateComponent("organization person identity", link.PersonID); err != nil {
		return PersonProvisionResult{}, fmt.Errorf("a person link requires an organization person identity: %w", err)
	}
	// 自分の subject を自分の決定だけで Person へ結び付けられないようにする。
	if err := validateDecision(request.Actor, request.Basis, request.Subject.ID); err != nil {
		return PersonProvisionResult{}, err
	}
	if err := validateNotExpired(request.NotAfter, now); err != nil {
		return PersonProvisionResult{}, err
	}

	duplicated, err := store.AppendPersonLink(ctx, link, request.Actor, request.Basis)
	outcome, err := provisionOutcome(duplicated, err, "person link")
	if err != nil {
		return PersonProvisionResult{}, err
	}
	if outcome == ProvisionRefused {
		return PersonProvisionResult{Outcome: outcome, Reason: RefusalReasonDuplicate}, nil
	}
	return PersonProvisionResult{Outcome: outcome, Link: link}, nil
}

// PersonRevokeStore は結び付けを取り消す保存先である。
type PersonRevokeStore interface {
	RevokePersonLink(context.Context, Subject, string, string, string) (revoked bool, err error)
}

// RevokePerson は結び付けを取り消す。取り消しも決定であり、Actor と Basis を要求する。
func RevokePerson(ctx context.Context, store PersonRevokeStore, subject Subject, personID, actor, basis string) (RevokeOutcome, error) {
	if ctx == nil {
		return "", errors.New("no context is specified to revoke a person link")
	}
	if store == nil {
		return "", errors.New("no person link revocation store is specified")
	}
	if err := validateSubject(subject); err != nil {
		return "", fmt.Errorf("the subject to revoke is incomplete: %w", err)
	}
	if err := validateComponent("organization person identity", personID); err != nil {
		return "", fmt.Errorf("a revocation requires the organization person identity: %w", err)
	}
	if err := validateDecision(actor, basis, subject.ID); err != nil {
		return "", err
	}

	revoked, err := store.RevokePersonLink(ctx, subject, personID, actor, basis)
	return revokeOutcome(revoked, err, "person link")
}

// SubjectFromIdentityLink は、Identity Link の業務subjectを、この層の Subject へ写す。
//
// これは**写しであって同定ではない**。Identity Link が business-subject の
// 結び付けを返したときだけ、その SubjectID を認可subjectとして扱える。
// principal-only の結び付けには業務subjectが無いので、この関数は拒否する。
func SubjectFromIdentityLink(link Link) (Subject, error) {
	if link.Scope != ScopeBusinessSubject {
		return Subject{}, fmt.Errorf("a %q identity link carries no authorization subject", link.Scope)
	}
	if strings.TrimSpace(link.SubjectID) == "" {
		return Subject{}, errors.New("the identity link has no authorization subject")
	}
	return Subject{Kind: SubjectAuthorization, ID: link.SubjectID}, nil
}

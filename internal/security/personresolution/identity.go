package personresolution

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/orgperson"
)

// ReasonNoBusinessSubject は、Identity Link が業務subjectを持たないことを表す。
//
// B2Cの消費者は組織のMembershipを前提としない主体なので、組織Personを
// 求めない。誰を確かめるかが決まらないので、人物の存在確認へ進まずに
// 拒否する。実行障害ではない。
const ReasonNoBusinessSubject = "no_business_subject"

// IdentityResolver は、外部IdPの主体から組織Personまでを一続きで解決する。
//
// personresolution.Resolver は認可subjectからPersonを決める。IdentityResolver は
// その入口にIdentity Linkを置く。外部IdPの主体が業務subjectを持たない場合
// （B2Cの消費者など）は、人物の解決へ進まずに拒否する。
//
// この層が決めないこと：
//
//   - 所属（Membership）・役職・権限。人物が実在することは、その人が何をして
//     よいかを決めない。認可は既存の security.authorize（#1174）の責務である。
//   - 人物の同一性。それは decidedbinding ã®PersonLink の決定である。
//   - 組織モデルの解釈。orgperson の責務である。
//   - 認証。外部IdPの主張が検証済みであること。它は oidclogin と Host の責務で、
//     この層は検証済みの結合だけを前提とする。
type IdentityResolver struct {
	// Links は認可subjectから人物への結び付けを解決する。
	Links decidedbinding.PersonStore
	// Directory は組織モデルの人物集合を返す。
	Directory orgperson.Directory
	// Now は結び付けの期限判定に使う時計である。必須。
	Now func() time.Time
}

// ResolveLink は、解決済みの Identity Link から組織Personを決める。
//
// business-subject の結び付きだけを受け付ける。principal-only の結び付きは
// 実行エラーではなく拒否として返す。消費者は組織のMembershipを持たないので、
// 「その人物が組織モデルに実在するか」を問う対象が居ない。
//
// 返すerrorは実行エラーだけである。結び付けが無い・失効・期限切れ、および
// 人物が組織モデルに実在しないことは、OutcomeDenied として返す。
//
// **この関数は所属も権限も返さない。** 人物識別子だけを返す。
func (r IdentityResolver) ResolveLink(ctx context.Context, link decidedbinding.Link) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("no context is specified to resolve a person from an identity link")
	}
	if link.Scope != decidedbinding.ScopeBusinessSubject {
		// A principal-only link carries no business subject, so there is nobody
		// to look up. Denying here keeps the B2C path from reaching the
		// organization person directory at all.
		return Result{Outcome: OutcomeDenied, Reason: ReasonNoBusinessSubject}, nil
	}
	subject, err := decidedbinding.SubjectFromIdentityLink(link)
	if err != nil {
		// The link claims a business subject but does not carry one. That is an
		// inconsistent record, not a business decision, so it stays an execution
		// error rather than becoming a denial.
		return Result{}, fmt.Errorf("the identity link could not be read as an authorization subject: %w", err)
	}
	return Resolver{Links: r.Links, Directory: r.Directory, Now: r.Now}.Resolve(ctx, subject)
}

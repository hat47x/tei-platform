// Package personresolution は、decidedbinding ã®PersonLink の解決と orgperson の存在確認を
// 一つの答えにまとめる。
//
// 二つの層は別々の問いに答える。decidedbinding ã®PersonLink は「この認可subjectは誰か」を決め、
// orgperson は「その人物は組織モデルに実在するか」を確かめる。どちらか一方だけを
// 呼ぶと、次の二つの誤りが起きる。
//
//   - 解決だけを行い存在確認を飛ばす: 退職者・誤登録・削除済みの人物へ結び付いた
//     まま所属や権限の判断へ進む。
//   - 存在確認だけを行い解決を飛ばす: 誰の存在を確かめたのかが決まらない。
//
// この層は二つを**この順序で**呼び、両方が成立したときだけ人物を返す。
// 呼出側は順序を選べない。
//
// この層が決めないこと：
//
//   - 所属（Membership）・役職・権限。人物が実在することは、その人が何をしてよいかを
//     決めない。認可は既存の security.authorize（#1174）の責務である。
//   - 人物の同一性。それは decidedbinding ã®PersonLink の決定である。
//   - 組織モデルの解釈。orgperson の責務である。
package personresolution

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/orgperson"
)

// Outcome は、一つの解決の結果である。
type Outcome string

const (
	// OutcomeResolved は、現在有効な人物結び付けが一意に決まり、
	// その人物が組織モデルに実在したことを表す。
	OutcomeResolved Outcome = "resolved"
	// OutcomeDenied は、人物を確定できなかったことを表す。実行障害ではない。
	OutcomeDenied Outcome = "denied"
)

// 拒否の理由。利用者へは区別せずに返し、ログ・監査でだけ区別する。
const (
	// ReasonUnknownSubject は、結び付けが無い・失効・期限切れを区別せずに表す。
	// decidedbinding ã®PersonLink の ReasonUnknownSubject をそのまま使う。
	ReasonUnknownSubject = decidedbinding.ReasonUnknownSubject
	// ReasonPersonNotFound は、結び付けはあったが組織モデルに実在しないことを表す。
	// これは**設定または組織Dataの不整合**であり、退職や誤登録の両方がありうる。
	// どちらであっても業務上は「この人物は使えない」である。
	ReasonPersonNotFound = "person_not_in_organization"
)

// Result は、一つの解決の結果である。
type Result struct {
	Outcome Outcome
	Reason  string
	// PersonID は、解決して存在を確認した組織Personの識別子である。
	// OutcomeResolved のときだけ設定する。
	PersonID string
}

// Resolved は人物が決まったかを返す。
func (r Result) Resolved() bool { return r.Outcome == OutcomeResolved }

// Resolver は依存をまとめたものである。
type Resolver struct {
	// Links は認可subjectから人物への結び付けを解決する。
	Links decidedbinding.PersonStore
	// Directory は組織モデルの人物集合を返す。
	Directory orgperson.Directory
	// Now は結び付けの期限判定に使う時計である。必須。
	Now func() time.Time
}

// Resolve は、認可subjectから組織Personを解決する。
//
// 順序は固定である。
//
//  1. decidedbinding.ResolvePerson で現在有効な結び付けを一つに決める。
//  2. orgperson.Check でその人物が組織モデルに実在することを確かめる。
//
// 1で決まらなければ2へ進まない（誰の存在を確かめるかが決まらないため）。
// 2で実在しなければ、人物は返さない。
//
// 返すerrorは実行エラーだけである。結び付けが無い・失効・期限切れ、
// および人物が実在しないことは、OutcomeDenied として返す。
func (r Resolver) Resolve(ctx context.Context, subject decidedbinding.Subject) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("no context is specified to resolve a person")
	}
	if r.Links == nil {
		return Result{}, errors.New("no person link store is configured")
	}
	if r.Directory == nil {
		return Result{}, errors.New("no organization directory is configured")
	}
	if r.Now == nil {
		// 時計を渡さない呼出しは、期限の判定を暗黙の現在時刻へ落とさない。
		return Result{}, errors.New("no clock is configured to resolve a person")
	}

	// 1. 誰か。決まらなければ、存在を確かめる対象が無い。
	linkResolution, err := decidedbinding.ResolvePerson(ctx, r.Links, subject, r.Now)
	if err != nil {
		return Result{}, fmt.Errorf("person link could not be resolved: %w", err)
	}
	if !linkResolution.Linked() {
		return Result{Outcome: OutcomeDenied, Reason: ReasonUnknownSubject}, nil
	}

	// 2. その人物が実在するか。実在しなければ人物を返さない。
	personID := linkResolution.Link.PersonID
	existence, err := orgperson.Check(ctx, r.Directory, personID)
	if err != nil {
		return Result{}, fmt.Errorf("organization person could not be verified: %w", err)
	}
	if existence.Outcome != orgperson.OutcomePresent {
		return Result{Outcome: OutcomeDenied, Reason: ReasonPersonNotFound}, nil
	}

	return Result{Outcome: OutcomeResolved, PersonID: personID}, nil
}

// ResolveRequest は、複数の認可subjectを一度に解決する要求である。
type ResolveRequest struct {
	Subjects []decidedbinding.Subject
}

// ResolveAll は、複数の認可subjectを解決する。
//
// 各subjectは独立に判定する。一つが拒否されても他は止めない。
// 戻り値は入力と同じ順序で、拒否されたものは OutcomeDenied が入る。
//
// この関数は **subjectごとに decidedbinding ã®PersonLink を読む**。orgperson の
// CheckAll のように一度の読みにまとめないのは、subjectごとに結び付けの
// 有無が違い、存在確認の対象集合が読む前には決まらないためである。
// 一貫性の限界（読んでいる途中で組織Dataが変わりうる）は §5 に記録した。
func (r Resolver) ResolveAll(ctx context.Context, subjects []decidedbinding.Subject) ([]Result, error) {
	if ctx == nil {
		return nil, errors.New("no context is specified to resolve persons")
	}
	results := make([]Result, 0, len(subjects))
	for _, subject := range subjects {
		result, err := r.Resolve(ctx, subject)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

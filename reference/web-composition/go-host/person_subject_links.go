package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauthorization"
	"tei/internal/security/orgperson"
	"tei/internal/security/personresolution"
)

// NewPersonResolvedSubjectLinks は、B2Bの業務subject経路へ「組織Personの実在」を
// 差し込む合成である。
//
// 経路は次の三段で、順序は呼出側が選べない。
//
//  1. decidedbinding ã®Link: 外部IdPの主体 → 既存の業務認可subject
//  2. decidedbinding ã®PersonLink:   業務認可subject → 組織Person
//  3. orgperson:    そのPersonが組織モデルに実在するか
//
// 2と3は personresolution が一続きで行う。`internal/security/personresolution`
// は「退職者・誤登録・削除済みの人物へ結び付いたまま所属や権限の判断へ進む」
// ことを防ぐために作られた層だが、それ自体ではHostの経路に入っていなかった。
// この関数不入れば、Hostは人物の実在を知らずに認可へ進む。
//
// **この関数は許可を付与しない。** 人物の実在は通行のための条件であり、
// 権限そのものは既存の security.authorize（#1174）が決める。この関数が返すのは
// 既存の `SubjectLink` だけで、所属・役職・権限は含まれない。
//
// **B2Cの消費者はこの経路を通らない。** principal-only の結び付けは
// 業務subjectを持たないので、人物の解決へ進まずに「見つからない」になる。
// 消費者の読み取り経路は ConsumerRoute / ConsumerHandler が持ち、
// この関数はそれらを変更しない。
//
// 拒否と実行エラーを分ける。結び付きが無い・失効・期限切れ、人物が組織モデルに
// 実在しないことは、すべて「見つからない」という一つの拒否になる。保存先の障害
// は実行エラーとして残る。「この人は組織に居ない」という結論を、障害のために
// 出してはいけない。
func NewPersonResolvedSubjectLinks(
	store decidedbinding.LinkStore,
	links decidedbinding.PersonStore,
	directory orgperson.Directory,
	now func() time.Time,
) (SubjectLinkLookup, error) {
	if store == nil || links == nil || directory == nil || now == nil {
		// A missing dependency is a composition defect. Answering "no subject"
		// for it would turn an unwired deployment into a business denial.
		return nil, errors.New("person resolved subject links require an identity link store, a person link store, an organization directory and a clock")
	}
	resolver := personresolution.IdentityResolver{
		Links:     links,
		Directory: directory,
		Now:       now,
	}
	return func(ctx context.Context, source ExternalSubject) (SubjectLink, bool, error) {
		resolution, err := decidedbinding.ResolveLink(ctx, store, decidedbinding.ExternalIdentity{
			ProviderID: source.ProviderID,
			Issuer:     source.Issuer,
			Subject:    source.Subject,
		}, now)
		if err != nil {
			return SubjectLink{}, false, fmt.Errorf("identity link resolution failed: %w", err)
		}
		if !resolution.Linked() {
			// Absent, revoked and expired links are one indistinguishable denial.
			return SubjectLink{}, false, nil
		}
		link := resolution.Link

		result, err := resolver.ResolveLink(ctx, link)
		if err != nil {
			return SubjectLink{}, false, fmt.Errorf("organization person resolution failed: %w", err)
		}
		if !result.Resolved() {
			// The subject has no person link, or its person is no longer in the
			// organization model. Either way the subject must not reach
			// authorization. The two causes are not told apart to the caller.
			return SubjectLink{}, false, nil
		}
		return SubjectLink{
			PrincipalID: link.PrincipalID,
			SubjectID:   link.SubjectID,
		}, true, nil
	}, nil
}

// ComposeBusinessSubjectLinksWithPerson は、B2Bの業務subject経路を一つの呼び出しで
// 組み立てる。
//
// 段の順序は、外部IdPの主体 → 業務認可subject → 組織Personの実在 → 既存勘定の
// 現在有効性、の順である。人物が組織モデルに居ないsubjectは、勘定の有効性を
// 調べる前に止まる。:
//
//	外部IdPの主体 → Identity Link → 業務subject → 組織Personの実在 → 勘定の有効性
//
// **B2Cの配備はこの関数を使ってはならない。** 消費者に勘定記録も組織Personも
// 要求するのは、B2Cが Membership を前提にしないという条件を壊す。
func ComposeBusinessSubjectLinksWithPerson(
	store decidedbinding.LinkStore,
	links decidedbinding.PersonStore,
	directory orgperson.Directory,
	accounts legacyauthorization.SubjectStore,
	now func() time.Time,
) (SubjectLinkLookup, error) {
	resolved, err := NewPersonResolvedSubjectLinks(store, links, directory, now)
	if err != nil {
		return nil, err
	}
	return NewActiveLegacySubjectLinks(resolved, accounts, now)
}

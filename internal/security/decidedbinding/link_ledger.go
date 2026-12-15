package decidedbinding

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// LinkLedgerは、結び付けの作成と取り消しを履歴として保持する参照実装である。
//
// 履歴は追記専用で、取り消しは過去の記録を消さない。現在の結び付けは
// 「取り消されていない最新の記録」として導出する。これにより、後から
// 「いつ誰が何を根拠に結び付け、いつ誰が何を根拠に取り消したか」を読める。
//
// LinkLedgerが保証するのは次の四つである。
//
//  1. 同じ外部識別子に現在有効な結び付けは高々一つ。二つ目は拒否する。
//  2. 取り消しは次の解決から効く。取り消された結び付けを解決は返さない。
//  3. 取り消しは対象の外部識別子とprincipalの組を要求する。識別子だけを
//     知っている第三者が、別の結び付けを取り消すことはできない。
//  4. 作成・取り消しの同時実行で、現在有効な結び付けが二つになる状態を作らない。
//
// 保証しないこと：永続化（この型はメモリ上だけ）、複数プロセス間の排他、
// 監査記録の保存期間・改ざん不能性・署名（#2845のOwner）、結び付けを
// してよいかのAuthorityの判断（呼出側の現在の権限が決める）。
type LinkLedger struct {
	mu      sync.Mutex
	now     func() time.Time
	nextID  uint64
	records []ledgerRecord
}

type ledgerRecord struct {
	id       uint64
	link     Link
	actor    string
	basis    string
	recorded time.Time
	revoked  bool
	// revokedByは取り消した主体と根拠である。取り消されていない記録では空。
	revokedBy    string
	revokedBasis string
	revokedAt    time.Time
}

// LinkRecordは、履歴の一件を読取り用に写したものである。
type LinkRecord struct {
	ID           uint64
	Link         Link
	Actor        string
	Basis        string
	Recorded     time.Time
	Revoked      bool
	RevokedBy    string
	RevokedBasis string
	RevokedAt    time.Time
}

// NewLinkLedgerは空の履歴を作る。
//
// 時計は呼出側が渡す。省略時は記録時刻を暗黙の現在時刻へ落とさない。
func NewLinkLedger(now func() time.Time) (*LinkLedger, error) {
	if now == nil {
		return nil, errors.New("an identity link ledger requires a clock")
	}
	return &LinkLedger{now: now}, nil
}

// AppendLinkはLinkProvisionStoreを実装する。同じ外部識別子に現在有効な
// 結び付けがあればduplicatedをtrueで返して追記しない。この確認と追記は
// 同じ排他区間の中で行う。
func (l *LinkLedger) AppendLink(_ context.Context, link Link, actor, basis string) (duplicated bool, err error) {
	if l == nil {
		return false, errors.New("no identity link ledger is configured")
	}
	if err := validateExternalIdentity(link.ExternalIdentity); err != nil {
		return false, fmt.Errorf("ledger received an incomplete external identity: %w", err)
	}
	if err := validateLink(link); err != nil {
		return false, fmt.Errorf("ledger received an inconsistent link: %w", err)
	}
	if actor == "" || basis == "" {
		return false, errors.New("ledger received a record with no actor or basis")
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	// 期限切れでも、取り消されていない限りその外部識別子の枠を占有する。
	// 「現在有効」の判定を保存先の一意性へ持ち込むと、解決側の時計と
	// 保存先の規則が二つに分かれる。期限で外すのではなく、明示的な取り消しを
	// 要求して記録に残す。PostgreSQL実装の部分一意索引と同じ規則である。
	current := l.now()
	_ = current // 記録時刻は下の追記で使う
	for _, record := range l.records {
		if record.revoked {
			continue
		}
		if record.link.ExternalIdentity != link.ExternalIdentity {
			continue
		}
		return true, nil
	}
	l.nextID++
	l.records = append(l.records, ledgerRecord{
		id:       l.nextID,
		link:     link,
		actor:    actor,
		basis:    basis,
		recorded: current,
	})
	return false, nil
}

// RevokeLinkはLinkRevokeStoreを実装する。指定した外部識別子とprincipalの現在
// 有効な結び付けを取り消す。対象が無い、または既に取り消されていれば
// revokedをfalseで返す。
//
// 外部識別子は一致するがprincipalが異なる場合は、別の結び付けを狙った
// 要求として拒否する（error）。「対象が無い」と答えると、識別子だけを
// 知る第三者がprincipalの当たりを探れてしまう。
func (l *LinkLedger) RevokeLink(_ context.Context, external ExternalIdentity, principalID, actor, basis string) (revoked bool, err error) {
	if l == nil {
		return false, errors.New("no identity link ledger is configured")
	}
	if err := validateExternalIdentity(external); err != nil {
		return false, fmt.Errorf("ledger received an incomplete external identity: %w", err)
	}
	if principalID == "" {
		return false, errors.New("ledger received a revocation with no application principal")
	}
	if actor == "" || basis == "" {
		return false, errors.New("ledger received a revocation with no actor or basis")
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	for index := len(l.records) - 1; index >= 0; index-- {
		record := &l.records[index]
		if record.link.ExternalIdentity != external {
			continue
		}
		if record.link.PrincipalID != principalID {
			return false, errors.New("the identity link for the presented external identity names a different application principal")
		}
		if record.revoked {
			return false, nil
		}
		record.revoked = true
		record.revokedBy = actor
		record.revokedBasis = basis
		record.revokedAt = l.now()
		return true, nil
	}
	return false, nil
}

// FindByExternalIdentityはLinkStoreを実装する。取り消された記録も返す。
// 失効の判断はResolveLinkへ集約し、保存先が独自に存在を隠さないようにする。
// 履歴側で持つ取り消しの状態は、返すLinkのRevokedへ写す。写さないと、
// 取り消しが解決に反映されない。
func (l *LinkLedger) FindByExternalIdentity(_ context.Context, external ExternalIdentity) ([]Link, error) {
	if l == nil {
		return nil, errors.New("no identity link ledger is configured")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Link
	for _, record := range l.records {
		if record.link.ExternalIdentity != external {
			continue
		}
		link := record.link
		link.Revoked = record.revoked
		out = append(out, link)
	}
	return out, nil
}

// Historyは、指定した外部識別子の履歴を記録順に返す。
// 監査の読取りであり、現在の結び付けの判定ではない。
func (l *LinkLedger) History(external ExternalIdentity) []LinkRecord {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []LinkRecord
	for _, record := range l.records {
		if record.link.ExternalIdentity != external {
			continue
		}
		out = append(out, LinkRecord{
			ID:           record.id,
			Link:         record.link,
			Actor:        record.actor,
			Basis:        record.basis,
			Recorded:     record.recorded,
			Revoked:      record.revoked,
			RevokedBy:    record.revokedBy,
			RevokedBasis: record.revokedBasis,
			RevokedAt:    record.revokedAt,
		})
	}
	return out
}

// Package postgres は、外部IdPの主体とアプリケーション主体の結び付けを
// PostgreSQLの1表で保存する参照実装である。
//
// 三つの保証を、保存先の性質として実装する。
//
//  1. 同じ外部識別子に現在有効な結び付けは高々一つ。取り消されていない行だけを
//     対象にする部分一意索引で強制する。期限切れは行を消さずに新しい行を許すため、
//     「今この瞬間に有効」の判定を索引へ持ち込まない。
//  2. 作成・取り消し・解決はそれぞれ単一の文であり、読取りと判断の間に
//     別の決定が入らないよう、条件を文の中へ書く。
//  3. 取り消しは外部識別子とprincipalの組を要求する。識別子だけを知る第三者が
//     別principalの行を取り消せない。
//
// 保証しないこと：複数Host間の時計同期、監査記録の保存期間・改ざん不能性・署名
// （#2845のOwner）、結び付けをしてよいかのAuthorityの判断（呼出側の決定）、
// Issuerの真正性（実IdPの検証は別）。
//
// マイグレーションは、このパッケージが使う前置きのSQLとして置く。既存の
// Database移行基盤へ接続するのは配備の責務であり、ここから自動適用しない。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/identitylink"
)

var schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Provider は一つのスキーマに結び付けの表を持つ。
// schemaは配備が決める。要求本文からは受け取らない。
type Provider struct {
	Pool   *pgxpool.Pool
	Schema string
}

// New はProviderを作る。スキーマ名は識別子の形だけを検証し、
// それ以上の正規化をしない。
func New(pool *pgxpool.Pool, schema string) (Provider, error) {
	if pool == nil || !schemaName.MatchString(schema) {
		return Provider{}, fmt.Errorf("PostgreSQLの接続または固定スキーマ名が不正です")
	}
	return Provider{Pool: pool, Schema: schema}, nil
}

// TableName は、このProviderが使う表の完全修飾名である。
func (p Provider) TableName() string {
	return p.Schema + ".identity_link"
}

// SchemaSQL は、このProviderが要求する表と索引のSQLである。
// 配備の移行手順に埋め込む。この関数は何も適用しない。
func (p Provider) SchemaSQL() []string {
	table := p.TableName()
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + table + ` (
			id              bigserial PRIMARY KEY,
			provider_id     text NOT NULL,
			issuer          text NOT NULL,
			subject         text NOT NULL,
			principal_id    text NOT NULL,
			scope           text NOT NULL,
			business_subject text NOT NULL DEFAULT '',
			not_after       timestamptz,
			revoked         boolean NOT NULL DEFAULT false,
			recorded_by     text NOT NULL,
			recorded_basis  text NOT NULL,
			recorded_at     timestamptz NOT NULL,
			revoked_by      text NOT NULL DEFAULT '',
			revoked_basis   text NOT NULL DEFAULT '',
			revoked_at      timestamptz,
			CONSTRAINT identity_link_scope_shape CHECK (
				(scope = 'principal-only'   AND business_subject = '') OR
				(scope = 'business-subject' AND business_subject <> '')
			),
			CONSTRAINT identity_link_actor_shape CHECK (
				recorded_by <> '' AND recorded_basis <> '' AND recorded_by <> principal_id
			)
		)`,
		// 取り消されていない行だけを対象にする。期限切れの行は残すが、
		// 期限の判定はここへ持ち込まない（time と timestamptz の境界は解決側が持つ）。
		`CREATE UNIQUE INDEX IF NOT EXISTS identity_link_current_external
			ON ` + table + ` (provider_id, issuer, subject)
			WHERE revoked = false`,
		`CREATE INDEX IF NOT EXISTS identity_link_by_principal
			ON ` + table + ` (principal_id)`,
	}
}

// AppendLink は identitylink.ProvisionStore を実装する。
//
// 現在有効な行がある場合は inserted=false を返し、何も書かない。
// 確認と挿入を一つの文にし、部分一意索引で同時実行でも二行目を作らない。
// recorded_at はDBの時計で記録する。呼出側の時計と配備の時計がずれる場合、
// 「いつ記録したか」は配備の時計を正とする。解決の期限判定は呼出側の時計を
// 使うという別の選択であり、この二つを同じ値として扱わない。
func (p Provider) AppendLink(ctx context.Context, link identitylink.Link, actor, basis string) (bool, error) {
	if err := p.valid(); err != nil {
		return false, err
	}
	if actor == "" || basis == "" {
		return false, errors.New("identity link record needs a recorded-by and a basis")
	}
	var notAfter any
	if !link.NotAfter.IsZero() {
		notAfter = link.NotAfter.UTC()
	}
	var id int64
	err := p.Pool.QueryRow(ctx, `
		INSERT INTO `+p.TableName()+` (
			provider_id, issuer, subject, principal_id, scope, business_subject,
			not_after, recorded_by, recorded_basis, recorded_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		ON CONFLICT (provider_id, issuer, subject) WHERE revoked = false DO NOTHING
		RETURNING id`,
		link.ProviderID, link.Issuer, link.Subject, link.PrincipalID, string(link.Scope), link.SubjectID,
		notAfter, actor, basis,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// 一意索引に阻まれた。重複として扱う。
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("identity link row could not be inserted: %w", err)
	}
	return false, nil
}

// RevokeLink は identitylink.RevokeStore を実装する。
//
// 外部識別子とprincipalの両方で対象を絞る。取り消されていない行が無い場合は
// revoked=falseを返す。外部識別子が一致してprincipalが違う行が存在する場合は、
// 別principalを狙った要求としてerrorにする（当たり推測を防ぐ）。
func (p Provider) RevokeLink(ctx context.Context, external identitylink.ExternalIdentity, principalID, actor, basis string) (bool, error) {
	if err := p.valid(); err != nil {
		return false, err
	}
	if principalID == "" {
		return false, errors.New("identity link revocation needs an application principal")
	}
	if actor == "" || basis == "" {
		return false, errors.New("identity link revocation needs a revoking-by and a basis")
	}
	var revokedID int64
	err := p.Pool.QueryRow(ctx, `
		UPDATE `+p.TableName()+`
		SET revoked = true, revoked_by = $4, revoked_basis = $5, revoked_at = now()
		WHERE provider_id = $1 AND issuer = $2 AND subject = $3
		  AND principal_id = $6 AND revoked = false
		RETURNING id`,
		external.ProviderID, external.Issuer, external.Subject, actor, basis, principalID,
	).Scan(&revokedID)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("identity link row could not be revoked: %w", err)
	}

	// 取り消せなかった。同じ外部識別子に別principalの行があるかを確かめる。
	var foreignPrincipal string
	lookupErr := p.Pool.QueryRow(ctx, `
		SELECT principal_id FROM `+p.TableName()+`
		WHERE provider_id = $1 AND issuer = $2 AND subject = $3
		ORDER BY id DESC LIMIT 1`,
		external.ProviderID, external.Issuer, external.Subject,
	).Scan(&foreignPrincipal)
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return false, nil
	}
	if lookupErr != nil {
		return false, fmt.Errorf("identity link row could not be inspected: %w", lookupErr)
	}
	if foreignPrincipal != principalID {
		return false, errors.New("the identity link for the presented external identity names a different application principal")
	}
	// principalは一致するが既に取り消されている。冪等な結果を返す。
	return false, nil
}

// FindByExternalIdentity は identitylink.Store を実装する。
// 取り消された行も返す。失効の判断はResolveへ集約する。
func (p Provider) FindByExternalIdentity(ctx context.Context, external identitylink.ExternalIdentity) ([]identitylink.Link, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	rows, err := p.Pool.Query(ctx, `
		SELECT principal_id, scope, business_subject, not_after, revoked
		FROM `+p.TableName()+`
		WHERE provider_id = $1 AND issuer = $2 AND subject = $3
		ORDER BY id`,
		external.ProviderID, external.Issuer, external.Subject,
	)
	if err != nil {
		return nil, fmt.Errorf("identity link rows could not be read: %w", err)
	}
	defer rows.Close()

	var out []identitylink.Link
	for rows.Next() {
		var (
			principalID string
			scope       string
			subject     string
			notAfter    *time.Time
			revoked     bool
		)
		if err := rows.Scan(&principalID, &scope, &subject, &notAfter, &revoked); err != nil {
			return nil, fmt.Errorf("identity link row could not be decoded: %w", err)
		}
		link := identitylink.Link{
			ExternalIdentity: external,
			PrincipalID:      principalID,
			Scope:            identitylink.Scope(scope),
			SubjectID:        subject,
			Revoked:          revoked,
		}
		if notAfter != nil {
			link.NotAfter = notAfter.UTC()
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("identity link rows could not be read: %w", err)
	}
	return out, nil
}

func (p Provider) valid() error {
	if p.Pool == nil || !schemaName.MatchString(p.Schema) {
		return errors.New("identity link provider is not configured")
	}
	return nil
}

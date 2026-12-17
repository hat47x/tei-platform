// Package postgres は、決定された結び付け（外部IdPの主体とアプリケーション主体、
// 認可subjectと組織Person）をPostgreSQLの表で保存する参照実装である。
//
// 二つの使い方は表を分け、列も分ける。主体の種類（subject_kind）と組織の範囲
// （provider_id・issuer）を一つの鍵へ潰さない。表の宣言・追記・取り消し・読取りの
// 文は、下の table 型の一か所で作る。
//
// 三つの保証を、保存先の性質として実装する。
//
//  1. 同じ鍵に現在有効な結び付けは高々一つ。取り消されていない行だけを対象にする
//     部分一意索引で強制する。期限切れは行を消さずに新しい行を許すため、
//     「今この瞬間に有効」の判定を索引へ持ち込まない。
//  2. 作成・取り消し・解決はそれぞれ単一の文であり、読取りと判断の間に
//     別の決定が入らないよう、条件を文の中へ書く。
//  3. 取り消しは鍵と結び付け先（principalまたはPerson）の組を要求する。鍵だけを知る
//     第三者が別の結び付けを取り消せない。
//
// 保証しないこと：複数Host間の時計同期、監査記録の保存期間・改ざん不能性・署名
// （#2845のOwner）、結び付けをしてよいかのAuthorityの判断（呼出側の決定）、
// Issuerの真正性、組織モデルの解釈（person_id が組織に実在するかは確かめない。
// 外部キーを張ると、この層が組織の物理schemaへ依存する）。
//
// マイグレーションは、このパッケージが使う前置きのSQLとして置く。既存の
// Database移行基盤へ接続するのは配備の責務であり、ここから自動適用しない。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/decidedbinding"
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

// table は、決定された結び付けの一つの使い方が持つ表の宣言である。
// 決定の記録（期限・取り消し・記録者・根拠）の列は、どの使い方でも同じである。
type table struct {
	name string
	// keys は、同じ値に現在有効な結び付けを高々一つにする列である。
	keys []string
	// values は、結び付け先の列である。values[0] は、取り消しが一致を要求する列である。
	values []string
	// valuesDDL と checks は、使い方ごとの列の型と制約である。
	valuesDDL []string
	checks    []string
	// noun は、エラー文に使う使い方の名前である。
	noun string
	// currentIndex と reverseIndex は、統合前から配備にある索引の名前である。変えると再適用で二重に作られる。
	currentIndex, reverseIndex string
}

var (
	linkTable = table{
		name:   "identity_link",
		keys:   []string{"provider_id", "issuer", "subject"},
		values: []string{"principal_id", "scope", "business_subject"},
		valuesDDL: []string{
			"principal_id    text NOT NULL",
			"scope           text NOT NULL",
			"business_subject text NOT NULL DEFAULT ''",
		},
		checks: []string{
			`CONSTRAINT identity_link_scope_shape CHECK (
				(scope = 'principal-only'   AND business_subject = '') OR
				(scope = 'business-subject' AND business_subject <> '')
			)`,
			`CONSTRAINT identity_link_actor_shape CHECK (
				recorded_by <> '' AND recorded_basis <> '' AND recorded_by <> principal_id
			)`,
		},
		noun:         "identity link",
		currentIndex: "identity_link_current_external", reverseIndex: "identity_link_by_principal",
	}
	personTable = table{
		name:   "person_link",
		keys:   []string{"subject_kind", "subject_id"},
		values: []string{"person_id"},
		valuesDDL: []string{
			"person_id       text NOT NULL",
		},
		checks: []string{
			`CONSTRAINT person_link_subject_kind CHECK (subject_kind = 'authorization-subject')`,
			`CONSTRAINT person_link_identity_shape CHECK (
				subject_id <> '' AND person_id <> '' AND recorded_by <> '' AND
				recorded_basis <> '' AND recorded_by <> subject_id
			)`,
		},
		noun:         "person link",
		currentIndex: "person_link_current_subject", reverseIndex: "person_link_by_person",
	}
)

func (p Provider) qualified(t table) string { return p.Schema + "." + t.name }

// LinkTableName は、外部識別子の結び付けの表の完全修飾名である。
func (p Provider) LinkTableName() string { return p.qualified(linkTable) }

// PersonTableName は、認可subjectとPersonの結び付けの表の完全修飾名である。
func (p Provider) PersonTableName() string { return p.qualified(personTable) }

// SchemaSQL は、このProviderが要求する二つの表と索引のSQLである。
// 配備の移行手順に埋め込む。この関数は何も適用しない。
func (p Provider) SchemaSQL() []string {
	return append(p.LinkSchemaSQL(), p.PersonSchemaSQL()...)
}

// LinkSchemaSQL は、外部識別子の結び付けの表だけのSQLである。
func (p Provider) LinkSchemaSQL() []string { return p.schemaSQL(linkTable) }

// PersonSchemaSQL は、認可subjectとPersonの結び付けの表だけのSQLである。
func (p Provider) PersonSchemaSQL() []string { return p.schemaSQL(personTable) }

func (p Provider) schemaSQL(t table) []string {
	name := p.qualified(t)
	columns := append([]string{"id bigserial PRIMARY KEY"}, t.keyDDL()...)
	columns = append(columns, t.valuesDDL...)
	columns = append(columns,
		"not_after       timestamptz",
		"revoked         boolean NOT NULL DEFAULT false",
		"recorded_by     text NOT NULL",
		"recorded_basis  text NOT NULL",
		"recorded_at     timestamptz NOT NULL",
		"revoked_by      text NOT NULL DEFAULT ''",
		"revoked_basis   text NOT NULL DEFAULT ''",
		"revoked_at      timestamptz",
	)
	columns = append(columns, t.checks...)
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + name + ` (` + strings.Join(columns, ",\n\t\t\t") + `)`,
		// 取り消されていない行だけを対象にする。期限切れの行は残すが、
		// 期限の判定はここへ持ち込まない（time と timestamptz の境界は解決側が持つ）。
		`CREATE UNIQUE INDEX IF NOT EXISTS ` + t.currentIndex + `
			ON ` + name + ` (` + strings.Join(t.keys, ", ") + `)
			WHERE revoked = false`,
		// 結び付け先からの逆引き（この主体・この人物に結び付いた複数の行）のための索引。
		// 多対一は許すが、現在有効で一意なのは鍵の側だけである。
		`CREATE INDEX IF NOT EXISTS ` + t.reverseIndex + `
			ON ` + name + ` (` + t.values[0] + `)`,
	}
}

func (t table) keyDDL() []string {
	out := make([]string, len(t.keys))
	for i, key := range t.keys {
		out[i] = key + " text NOT NULL"
	}
	return out
}

func placeholders(from, count int) string {
	out := make([]string, count)
	for i := range out {
		out[i] = "$" + strconv.Itoa(from+i)
	}
	return strings.Join(out, ",")
}

// where は、鍵の列を $1.. へ結ぶ条件である。
func (t table) where() string {
	parts := make([]string, len(t.keys))
	for i, key := range t.keys {
		parts[i] = key + " = $" + strconv.Itoa(i+1)
	}
	return strings.Join(parts, " AND ")
}

func (p Provider) valid(t table) error {
	if p.Pool == nil || !schemaName.MatchString(p.Schema) {
		return fmt.Errorf("%s provider is not configured", t.noun)
	}
	return nil
}

// appendRow は、確認と挿入を一つの文にし、部分一意索引で同時実行でも二行目を作らない。
// 現在有効な行がある場合は duplicated=true を返し、何も書かない。
// recorded_at はDBの時計で記録する。呼出側の時計と配備の時計がずれる場合、
// 「いつ記録したか」は配備の時計を正とする。解決の期限判定は呼出側の時計を
// 使うという別の選択であり、この二つを同じ値として扱わない。
func (p Provider) appendRow(ctx context.Context, t table, keys, values []any, notAfter time.Time, actor, basis string) (bool, error) {
	if err := p.valid(t); err != nil {
		return false, err
	}
	if actor == "" || basis == "" {
		return false, fmt.Errorf("%s record needs a recorded-by and a basis", t.noun)
	}
	var expiry any
	if !notAfter.IsZero() {
		expiry = notAfter.UTC()
	}
	columns := append(append(append([]string{}, t.keys...), t.values...), "not_after", "recorded_by", "recorded_basis", "recorded_at")
	args := append(append(append([]any{}, keys...), values...), expiry, actor, basis)
	var id int64
	err := p.Pool.QueryRow(ctx, `
		INSERT INTO `+p.qualified(t)+` (`+strings.Join(columns, ", ")+`)
		VALUES (`+placeholders(1, len(args))+`,now())
		ON CONFLICT (`+strings.Join(t.keys, ", ")+`) WHERE revoked = false DO NOTHING
		RETURNING id`, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// 一意索引に阻まれた。重複として扱う。
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s row could not be inserted: %w", t.noun, err)
	}
	return false, nil
}

// revokeRow は、鍵と結び付け先の両方で対象を絞る。取り消されていない行が無い場合は
// revoked=falseを返す。鍵が一致して結び付け先が違う行が存在する場合は、別の結び付けを
// 狙った要求としてerrorにする（当たり推測を防ぐ）。
func (p Provider) revokeRow(ctx context.Context, t table, keys []any, target, actor, basis string) (bool, error) {
	if err := p.valid(t); err != nil {
		return false, err
	}
	if target == "" {
		return false, fmt.Errorf("%s revocation needs the bound target", t.noun)
	}
	if actor == "" || basis == "" {
		return false, fmt.Errorf("%s revocation needs a revoking-by and a basis", t.noun)
	}
	n := len(keys)
	args := append(append([]any{}, keys...), actor, basis, target)
	var revokedID int64
	err := p.Pool.QueryRow(ctx, `
		UPDATE `+p.qualified(t)+`
		SET revoked = true, revoked_by = $`+strconv.Itoa(n+1)+`, revoked_basis = $`+strconv.Itoa(n+2)+`, revoked_at = now()
		WHERE `+t.where()+` AND `+t.values[0]+` = $`+strconv.Itoa(n+3)+` AND revoked = false
		RETURNING id`, args...).Scan(&revokedID)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("%s row could not be revoked: %w", t.noun, err)
	}

	// 取り消せなかった。同じ鍵に別の結び付け先の行があるかを確かめる。
	var foreign string
	lookupErr := p.Pool.QueryRow(ctx, `
		SELECT `+t.values[0]+` FROM `+p.qualified(t)+`
		WHERE `+t.where()+`
		ORDER BY id DESC LIMIT 1`, keys...).Scan(&foreign)
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return false, nil
	}
	if lookupErr != nil {
		return false, fmt.Errorf("%s row could not be inspected: %w", t.noun, lookupErr)
	}
	if foreign != target {
		return false, fmt.Errorf("the %s for the presented key names a different binding target", t.noun)
	}
	// 結び付け先は一致するが既に取り消されている。冪等な結果を返す。
	return false, nil
}

// readRows は、鍵に対応する行を、取り消されたものも含めて記録順に読む。
// 失効の判断はResolveへ集約し、保存先が独自に存在を隠さない。
func (p Provider) readRows(ctx context.Context, t table, keys []any, scan func(pgx.Rows) error) error {
	if err := p.valid(t); err != nil {
		return err
	}
	columns := append(append([]string{}, t.values...), "not_after", "revoked")
	rows, err := p.Pool.Query(ctx, `
		SELECT `+strings.Join(columns, ", ")+`
		FROM `+p.qualified(t)+`
		WHERE `+t.where()+`
		ORDER BY id`, keys...)
	if err != nil {
		return fmt.Errorf("%s rows could not be read: %w", t.noun, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("%s row could not be decoded: %w", t.noun, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%s rows could not be read: %w", t.noun, err)
	}
	return nil
}

func utc(at *time.Time) time.Time {
	if at == nil {
		return time.Time{}
	}
	return at.UTC()
}

// AppendLink は decidedbinding.LinkProvisionStore を実装する。
func (p Provider) AppendLink(ctx context.Context, link decidedbinding.Link, actor, basis string) (bool, error) {
	return p.appendRow(ctx, linkTable,
		[]any{link.ProviderID, link.Issuer, link.Subject},
		[]any{link.PrincipalID, string(link.Scope), link.SubjectID},
		link.NotAfter, actor, basis)
}

// RevokeLink は decidedbinding.LinkRevokeStore を実装する。
func (p Provider) RevokeLink(ctx context.Context, external decidedbinding.ExternalIdentity, principalID, actor, basis string) (bool, error) {
	return p.revokeRow(ctx, linkTable,
		[]any{external.ProviderID, external.Issuer, external.Subject}, principalID, actor, basis)
}

// FindByExternalIdentity は decidedbinding.LinkStore を実装する。
func (p Provider) FindByExternalIdentity(ctx context.Context, external decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	var out []decidedbinding.Link
	err := p.readRows(ctx, linkTable, []any{external.ProviderID, external.Issuer, external.Subject}, func(rows pgx.Rows) error {
		var (
			principalID, scope, subject string
			notAfter                    *time.Time
			revoked                     bool
		)
		if err := rows.Scan(&principalID, &scope, &subject, &notAfter, &revoked); err != nil {
			return err
		}
		out = append(out, decidedbinding.Link{
			ExternalIdentity: external,
			PrincipalID:      principalID,
			Scope:            decidedbinding.Scope(scope),
			SubjectID:        subject,
			Revoked:          revoked,
			NotAfter:         utc(notAfter),
		})
		return nil
	})
	return out, err
}

// AppendPersonLink は decidedbinding.PersonProvisionStore を実装する。
func (p Provider) AppendPersonLink(ctx context.Context, link decidedbinding.PersonLink, actor, basis string) (bool, error) {
	return p.appendRow(ctx, personTable,
		[]any{string(link.Subject.Kind), link.Subject.ID}, []any{link.PersonID},
		link.NotAfter, actor, basis)
}

// RevokePersonLink は decidedbinding.PersonRevokeStore を実装する。
func (p Provider) RevokePersonLink(ctx context.Context, subject decidedbinding.Subject, personID, actor, basis string) (bool, error) {
	return p.revokeRow(ctx, personTable, []any{string(subject.Kind), subject.ID}, personID, actor, basis)
}

// FindBySubject は decidedbinding.PersonStore を実装する。
func (p Provider) FindBySubject(ctx context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	var out []decidedbinding.PersonLink
	err := p.readRows(ctx, personTable, []any{string(subject.Kind), subject.ID}, func(rows pgx.Rows) error {
		var (
			personID string
			notAfter *time.Time
			revoked  bool
		)
		if err := rows.Scan(&personID, &notAfter, &revoked); err != nil {
			return err
		}
		out = append(out, decidedbinding.PersonLink{
			Subject:  subject,
			PersonID: personID,
			Revoked:  revoked,
			NotAfter: utc(notAfter),
		})
		return nil
	})
	return out, err
}

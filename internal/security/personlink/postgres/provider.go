// Package postgres は、認可subjectと組織Personの結び付けをPostgreSQLの1表で
// 保存する参照実装である。
//
// identitylink/postgres と同じ形にしたのは、二つのlink層が同じ規則で動くためである。
// 規則が保存先ごとに分かれると、同じ入力の結果が実装によって変わる。
//
//  1. 同じSubjectに現在有効な結び付けは高々一つ。取り消されていない行だけを対象に
//     する部分一意索引で強制する。
//  2. 作成・取り消し・解決はそれぞれ単一の文であり、読取りと判断の間に別の決定が
//     入らないよう、条件を文の中へ書く。
//  3. 取り消しはSubjectとPersonの組を要求する。Subjectだけを知る第三者が
//     別のPersonの結び付けを取り消せない。
//
// この層は**組織モデルを解釈しない**。person_id は文字列として保存するだけで、
// organization.person に実在するかは確かめない。実在確認は組織モデルのOwnerの責務
// である（#2386）。ここで外部キーを張ると、この層が組織の物理schemaへ依存する。
//
// マイグレーションは、このパッケージが使うSQLとして置く。既存のDatabase移行基盤へ
// 接続するのは配備の責務であり、ここから自動適用しない。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/personlink"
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
	return p.Schema + ".person_link"
}

// SchemaSQL は、このProviderが要求する表と索引のSQLである。
// 配備の移行手順に埋め込む。この関数は何も適用しない。
func (p Provider) SchemaSQL() []string {
	table := p.TableName()
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + table + ` (
			id              bigserial PRIMARY KEY,
			subject_kind    text NOT NULL,
			subject_id      text NOT NULL,
			person_id       text NOT NULL,
			not_after       timestamptz,
			revoked         boolean NOT NULL DEFAULT false,
			recorded_by     text NOT NULL,
			recorded_basis  text NOT NULL,
			recorded_at     timestamptz NOT NULL,
			revoked_by      text NOT NULL DEFAULT '',
			revoked_basis   text NOT NULL DEFAULT '',
			revoked_at      timestamptz,
			CONSTRAINT person_link_subject_kind CHECK (subject_kind = 'authorization-subject'),
			CONSTRAINT person_link_identity_shape CHECK (
				subject_id <> '' AND person_id <> '' AND recorded_by <> '' AND
				recorded_basis <> '' AND recorded_by <> subject_id
			)
		)`,
		// 取り消されていない行だけを対象にする。期限切れの行は残すが、
		// 期限の判定はここへ持ち込まない（time と timestamptz の境界は解決側が持つ）。
		`CREATE UNIQUE INDEX IF NOT EXISTS person_link_current_subject
			ON ` + table + ` (subject_kind, subject_id)
			WHERE revoked = false`,
		// 逆引き（この人物に結び付いた複数のアカウント）のための索引。
		// 多対一は許すが、現在有効で一意なのはSubject側だけである。
		`CREATE INDEX IF NOT EXISTS person_link_by_person
			ON ` + table + ` (person_id)`,
	}
}

// AppendPersonLink は personlink.ProvisionStore を実装する。
//
// 現在有効な行がある場合はduplicated=trueを返し、何も書かない。
// 確認と挿入を一つの文にし、部分一意索引で同時実行でも二行目を作らない。
func (p Provider) AppendPersonLink(ctx context.Context, link personlink.PersonLink, actor, basis string) (bool, error) {
	if err := p.valid(); err != nil {
		return false, err
	}
	if actor == "" || basis == "" {
		return false, errors.New("person link record needs a recorded-by and a basis")
	}
	var notAfter any
	if !link.NotAfter.IsZero() {
		notAfter = link.NotAfter.UTC()
	}
	var id int64
	err := p.Pool.QueryRow(ctx, `
		INSERT INTO `+p.TableName()+` (
			subject_kind, subject_id, person_id, not_after,
			recorded_by, recorded_basis, recorded_at
		) VALUES ($1,$2,$3,$4,$5,$6,now())
		ON CONFLICT (subject_kind, subject_id) WHERE revoked = false DO NOTHING
		RETURNING id`,
		string(link.Subject.Kind), link.Subject.ID, link.PersonID,
		notAfter, actor, basis,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// 一意索引に阻まれた。重複として扱う。
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("person link row could not be inserted: %w", err)
	}
	return false, nil
}

// RevokePersonLink は personlink.RevokeStore を実装する。
//
// SubjectとPersonの両方で対象を絞る。取り消されていない行が無い場合は
// revoked=falseを返す。Subjectが一致してPersonが違う行が存在する場合は、
// 別の人物を狙った要求としてerrorにする（当たり推測を防ぐ）。
func (p Provider) RevokePersonLink(ctx context.Context, subject personlink.Subject, personID, actor, basis string) (bool, error) {
	if err := p.valid(); err != nil {
		return false, err
	}
	if personID == "" {
		return false, errors.New("person link revocation needs an organization person identity")
	}
	if actor == "" || basis == "" {
		return false, errors.New("person link revocation needs a revoking-by and a basis")
	}
	var revokedID int64
	err := p.Pool.QueryRow(ctx, `
		UPDATE `+p.TableName()+`
		SET revoked = true, revoked_by = $3, revoked_basis = $4, revoked_at = now()
		WHERE subject_kind = $1 AND subject_id = $2
		  AND person_id = $5 AND revoked = false
		RETURNING id`,
		string(subject.Kind), subject.ID, actor, basis, personID,
	).Scan(&revokedID)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("person link row could not be revoked: %w", err)
	}

	// 取り消せなかった。同じSubjectに別Personの行があるかを確かめる。
	var foreignPerson string
	lookupErr := p.Pool.QueryRow(ctx, `
		SELECT person_id FROM `+p.TableName()+`
		WHERE subject_kind = $1 AND subject_id = $2
		ORDER BY id DESC LIMIT 1`,
		string(subject.Kind), subject.ID,
	).Scan(&foreignPerson)
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return false, nil
	}
	if lookupErr != nil {
		return false, fmt.Errorf("person link row could not be inspected: %w", lookupErr)
	}
	if foreignPerson != personID {
		return false, errors.New("the person link for the presented subject names a different organization person")
	}
	// Personは一致するが既に取り消されている。冪等な結果を返す。
	return false, nil
}

// FindBySubject は personlink.Store を実装する。
// 取り消された行も返す。失効の判断は解決側へ集約する。
func (p Provider) FindBySubject(ctx context.Context, subject personlink.Subject) ([]personlink.PersonLink, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	rows, err := p.Pool.Query(ctx, `
		SELECT person_id, not_after, revoked
		FROM `+p.TableName()+`
		WHERE subject_kind = $1 AND subject_id = $2
		ORDER BY id`,
		string(subject.Kind), subject.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("person link rows could not be read: %w", err)
	}
	defer rows.Close()

	var out []personlink.PersonLink
	for rows.Next() {
		var (
			personID string
			notAfter *time.Time
			revoked  bool
		)
		if err := rows.Scan(&personID, &notAfter, &revoked); err != nil {
			return nil, fmt.Errorf("person link row could not be decoded: %w", err)
		}
		link := personlink.PersonLink{
			Subject:  subject,
			PersonID: personID,
			Revoked:  revoked,
		}
		if notAfter != nil {
			link.NotAfter = notAfter.UTC()
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("person link rows could not be read: %w", err)
	}
	return out, nil
}

func (p Provider) valid() error {
	if p.Pool == nil || !schemaName.MatchString(p.Schema) {
		return errors.New("person link provider is not configured")
	}
	return nil
}

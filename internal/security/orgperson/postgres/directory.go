// Package postgres は、組織モデルの実Dataから人物識別子の集合を読む
// orgperson.Directory の参照実装である。
//
// orgperson.World は人物の値を呼び出し側が外から渡す（PersonValues）。しかし
// 人物の集合の**供給口**を作るコードはリポジトリに存在せず、人物の実在確認は
// 実データと結ばせて初めて意味を持つ（IDENTITY_LINK_AND_ORGANIZATION_BINDING
// _2026-12 §3.11 の NOT ACCEPTED）。
//
// このProviderは、組織モデルの永続化が人物の行を保存する表（例:
// reference/org-headless-workspace の public.org_memberships.person_id）から、
// 現在読める人物識別子を一枚のSELECTで集める。**所属・役職・権限は導出しない**。
// 読める値をそのまま集合として返すだけで、存在確認の判断は orgperson.Check が
// 行う。
//
// この層が決めないこと：
//
//   - 人物の同一性。decidedbinding ã®PersonLink の決定である。
//   - 実在確認の判断。orgperson.Check の判断である。
//   - 組織モデルの解釈。表と列の名前は配備が固定する。この層はそれを読む
//     だけで、意味を付与しない。
//   - 読む表の権限。配備が接続権限を管理する。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgperson"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Directory は、一つの表・一つの列から人物識別子を読む。
//
// schema と table と column は配備が固定する。要求本文からは受け取らない。
// この3つを識別子として検証し、SQLに埋め込む。値はプレースホルダで渡す。
type Directory struct {
	Pool   *pgxpool.Pool
	Schema string
	Table  string
	Column string
}

// New はDirectoryを作る。名前は識別子の形だけを検証し、正規化しない。
func New(pool *pgxpool.Pool, schema, table, column string) (Directory, error) {
	for name, value := range map[string]string{"schema": schema, "table": table, "column": column} {
		if !identifier.MatchString(value) {
			return Directory{}, fmt.Errorf("organization person directory needs a valid %s identifier", name)
		}
	}
	if pool == nil {
		return Directory{}, errors.New("organization person directory needs a database pool")
	}
	return Directory{Pool: pool, Schema: schema, Table: table, Column: column}, nil
}

// Source は、このDirectoryが読む対象の説明である。監査と診断の表示に使う。
func (d Directory) Source() string {
	return d.Schema + "." + d.Table + "." + d.Column
}

// PersonIDs は orgperson.Directory を実装する。
//
// 一つのSELECTで現在読める識別子を集める。読みの途中の変化は防げないが、
// 一つの答えは一つの読みから作る（orgperson.CheckAll と同じ規則）。
// 空文字・制御文字を含む行は、読み取り時に実行エラーへ丸めずに読み飛ばす。
// 壊れた行が一人の不在に化けないようにするためではなく、集合として意味の
// ない値を集合に入れないためである。壊れた行の扱いは配備の監査に残すべき
// 情報であり、この層の判断ではない。
func (d Directory) PersonIDs(ctx context.Context) (map[string]bool, error) {
	if d.Pool == nil {
		return nil, errors.New("organization person directory is not configured")
	}
	rows, err := d.Pool.Query(ctx, `SELECT `+d.Column+` FROM `+d.Schema+`.`+d.Table+
		` WHERE `+d.Column+` <> '' AND `+d.Column+` NOT LIKE $1`, "%\n%")
	if err != nil {
		return nil, fmt.Errorf("the organization person table could not be read: %w", err)
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("the organization person identity could not be read: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("the organization person table could not be read: %w", err)
	}
	return out, nil
}

var _ orgperson.Directory = Directory{}

// Package postgres は、B2Cの行Scope機構 ConsumerOwnsRow が比べる「所有者」を
// 実Dataから読む参照実装である。
//
// ConsumerOwnsRow（reference/web-composition/go-host）は、検証済みprincipalと、
// resource行が記録する所有者principalを比べる機構であってpolicyではない。
// どの表・どの列が所有者を記録するかは配備が決める。このProviderは、配備が
// 固定した一つの表（schema.table）から、resource識別子を鍵に所有者列を一枚の
// SELECTで読む。
//
// **この層は認可を判定しない。** 読めた値をそのまま返すだけで、
// 「本人の行か」の判断は ConsumerOwnsRow が行う。行が読めないことは、
// この層では実行エラーであり、拒否に化けない（拒否は ConsumerOwnsRow の
// 判断である）。
//
// この層が決めないこと：
//
//   - 行Scopeの判断。ConsumerOwnsRow の判断である（#1656 のOwner）。
//   - 列Scope・開示。#1656/#2516 のOwnerである。
//   - 表と列の意味。名前は配備が固定する。この層はそれを読むだけで、
//     意味を付与しない。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// OwnerTable は、resource行の所有者を読む表である。
//
// schema と table と resource 列と owner 列は配備が固定する。要求本文からは
// 受け取らない。4つとも識別子として検証し、SQLに埋め込む。値は
// プレースホルダで渡す。
type OwnerTable struct {
	Pool           *pgxpool.Pool
	Schema         string
	Table          string
	ResourceColumn string
	OwnerColumn    string
}

// New はOwnerTableを作る。名前は識別子の形だけを検証し、正規化しない。
func New(pool *pgxpool.Pool, schema, table, resourceColumn, ownerColumn string) (OwnerTable, error) {
	for name, value := range map[string]string{
		"schema": schema, "table": table,
		"resource column": resourceColumn, "owner column": ownerColumn,
	} {
		if !identifier.MatchString(value) {
			return OwnerTable{}, fmt.Errorf("the consumer owner table needs a valid %s identifier", name)
		}
	}
	if pool == nil {
		return OwnerTable{}, errors.New("the consumer owner table needs a database pool")
	}
	return OwnerTable{
		Pool: pool, Schema: schema, Table: table,
		ResourceColumn: resourceColumn, OwnerColumn: ownerColumn,
	}, nil
}

// OwnerOf は、resource識別子に記録された所有者principalを読む。
//
// 返すerrorは実行エラーだけである。行が無いことは実行エラーではなく、
// found=false として返す。所有者が記録されていない行は「他人の行」と同じ
// 扱いであり、行の存在を探れるoracleを作らない（ConsumerOwnsRow が同じ形の
// 拒否へ畳む）。
//
// 複数の行が同じresource識別子を持つ構成では、このProviderはどれか一つを
// 選ばず実行エラーにする。「所有者が一意に決まらない行」を黙って片方に
// すると、どちらの所有者も読めるという誤った答えを作りかねない。
func (t OwnerTable) OwnerOf(ctx context.Context, resource string) (ownerPrincipalID string, found bool, err error) {
	if t.Pool == nil {
		return "", false, errors.New("the consumer owner table is not configured")
	}
	if resource == "" {
		return "", false, errors.New("no resource identity is named")
	}
	rows, err := t.Pool.Query(ctx, `SELECT `+t.OwnerColumn+` FROM `+t.Schema+`.`+t.Table+
		` WHERE `+t.ResourceColumn+` = $1`, resource)
	if err != nil {
		return "", false, fmt.Errorf("the resource owner could not be read: %w", err)
	}
	defer rows.Close()
	var owner string
	count := 0
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return "", false, fmt.Errorf("the resource owner could not be read: %w", err)
		}
		count++
		owner = o
	}
	if err := rows.Err(); err != nil {
		return "", false, fmt.Errorf("the resource owner could not be read: %w", err)
	}
	switch count {
	case 0:
		return "", false, nil
	case 1:
		if owner == "" {
			// 空の所有者は「記録が無い」と同じである。空文字を所有者として
			// 返すと、空のprincipalとの比較で偽の一致が作れる。
			return "", false, nil
		}
		return owner, true, nil
	default:
		return "", false, fmt.Errorf("the resource %q is recorded with %d owners; ownership must be unique to decide a read", resource, count)
	}
}

// Package postgres は、B2Cの列Scope機構 ConsumerColumnScope が写す「列の判断」
// を実Dataから読む参照実装である。
//
// ConsumerColumnScope（reference/web-composition/go-host）は、Ownerが報告した
// 列の答えをそのまま写す機構であってpolicyではない。どの表・どの列が列の判断
// を記録するかは配備が決める。このProviderは、配備が固定した一つの表から、
// principal と resource の組を鍵に列の判断を一枚のSELECTで読む。
//
// **この層は認可を判定しない。** 読めた列名をそのまま返すだけで、
// 「この列を読んでよいか」の判断は #1656 のOwnerが行う。行が読めないことは、
// この層では実行エラーではなく found=false であり、列を開示しない（拒否は
// ConsumerColumnScope と ConsumerOwnsRow の判断である）。
//
// この層が決めないこと：
//
//   - 列Scopeの判断。#1656 のOwnerである。
//   - 開示。#2516 のOwnerである。
//   - 表と列の意味。名前は配備が固定する。この層はそれを読むだけで、
//     意味を付与しない。
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// identifier is declared in owner_table.go and shared by both tables.

// ColumnTable は、resource行の列の判断を読む表である。
//
// schema と table と principal 列と resource 列と column 列は配備が固定する。
// 要求本文からは受け取らない。5つとも識別子として検証し、SQLに埋め込む。
// 値はプレースホルダで渡す。
type ColumnTable struct {
	Pool            *pgxpool.Pool
	Schema          string
	Table           string
	PrincipalColumn string
	ResourceColumn  string
	ColumnColumn    string
}

// NewColumnTable はColumnTableを作る。名前は識別子の形だけを検証し、正規化
// しない。OwnerTable が同じパッケージの New を占めるため、名前を変えてある。
func NewColumnTable(pool *pgxpool.Pool, schema, table, principalColumn, resourceColumn, columnColumn string) (ColumnTable, error) {
	for name, value := range map[string]string{
		"schema": schema, "table": table,
		"principal column": principalColumn,
		"resource column":  resourceColumn,
		"column column":    columnColumn,
	} {
		if !identifier.MatchString(value) {
			return ColumnTable{}, fmt.Errorf("the consumer column table needs a valid %s identifier", name)
		}
	}
	if pool == nil {
		return ColumnTable{}, errors.New("the consumer column table needs a database pool")
	}
	return ColumnTable{
		Pool: pool, Schema: schema, Table: table,
		PrincipalColumn: principalColumn, ResourceColumn: resourceColumn, ColumnColumn: columnColumn,
	}, nil
}

// ColumnsOf は、principal と resource の組に記録された列の判断を読む。
//
// 返すerrorは実行エラーだけである。行が無いこ���は実行エラーではなく、
// found=false として返す。列の判断が記録されていない資源は列を開示しない
// （ConsumerColumnScope が nil を返す）。
//
// 読めた列名は、**読めた順序のまま、重複を除かずに**返す。Ownerの判断は
// 写しであって再導出ではない（ConsumerColumnScope の契約）。同じ行に同じ列名
// が二回記録されていれば、二回返す。黙って重複を除くと、Ownerの判断を
// 書き換えることになる。
//
// 空文字の列名は読み飛ばす。集合として意味のない値を集合に入れない。
func (t ColumnTable) ColumnsOf(ctx context.Context, principalID, resource string) (columns []string, found bool, err error) {
	if t.Pool == nil {
		return nil, false, errors.New("the consumer column table is not configured")
	}
	if principalID == "" {
		return nil, false, errors.New("no application principal is named")
	}
	if resource == "" {
		return nil, false, errors.New("no resource identity is named")
	}
	rows, err := t.Pool.Query(ctx, `SELECT `+t.ColumnColumn+` FROM `+t.Schema+`.`+t.Table+
		` WHERE `+t.PrincipalColumn+` = $1 AND `+t.ResourceColumn+` = $2 AND `+t.ColumnColumn+` <> ''`,
		principalID, resource)
	if err != nil {
		return nil, false, fmt.Errorf("the column decision could not be read: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, false, fmt.Errorf("the column decision could not be read: %w", err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("the column decision could not be read: %w", err)
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out, true, nil
}

package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadTable は、resource行の本体（payload）を読む表である。
//
// ConsumerProviderRead（reference/web-composition/go-host）は、行機構が名指し
// た一つの行だけを、配備が固定した読み経路で読む機構であってpolicyではない。
// どの表・どの列が本体を記録するかは配備が決める。このProviderは、配備が固定
// した一つの表から、resource識別子を鍵に本体列を一枚のSELECTで読む。
//
// **この層は認可を判定しない。** 読めた本体をそのまま返すだけで、「この行を
// 読んでよいか」の判断は ConsumerOwnsRow が行う。行が読めないことは、
// この層では実行エラーではなく found=false であり、答えなしである。
//
// この層が決めないこと：
//
//   - 行Scopeの判断。ConsumerOwnsRow の判断である（#1656 のOwner）。
//   - 列Scope・開示。#1656/#2516 のOwnerである。
//   - 表と列の意味。名前は配備が固定する。この層はそれを読むだけで、
//     意味を付与しない。
type ReadTable struct {
	Pool           *pgxpool.Pool
	Schema         string
	Table          string
	ResourceColumn string
	PayloadColumn  string
}

// NewReadTable はReadTableを作る。名前は識別子の形だけを検証し、正規化しない。
func NewReadTable(pool *pgxpool.Pool, schema, table, resourceColumn, payloadColumn string) (ReadTable, error) {
	for name, value := range map[string]string{
		"schema": schema, "table": table,
		"resource column": resourceColumn,
		"payload column":  payloadColumn,
	} {
		if !identifier.MatchString(value) {
			return ReadTable{}, fmt.Errorf("the consumer read table needs a valid %s identifier", name)
		}
	}
	if pool == nil {
		return ReadTable{}, errors.New("the consumer read table needs a database pool")
	}
	return ReadTable{
		Pool: pool, Schema: schema, Table: table,
		ResourceColumn: resourceColumn, PayloadColumn: payloadColumn,
	}, nil
}

// PayloadOf は、resource識別子に記録された本体を読む。
//
// 返すerrorは実行エラーだけである。行が無いことは実行エラーではなく、
// found=false として返す。Providerに行が無いことは、principalについての証拠
// ではなく、Provider側の移動・削除である（ConsumerProviderRead の契約）。
//
// 本体列はbyteaまたはtextで受ける。jsonbなどの整形される型を使った場合、
// PostgreSQLは正規化した文字列を返す — それはProviderの答えであり、この層は
// それをそのまま返す。読めたままの等価性を契約にする配備は、byteaかtextの
// 列を使う。この層は型を選ばないが、読めたまま返すことは変わらない。
func (t ReadTable) PayloadOf(ctx context.Context, resource string) (payload []byte, found bool, err error) {
	if t.Pool == nil {
		return nil, false, errors.New("the consumer read table is not configured")
	}
	if resource == "" {
		return nil, false, errors.New("no resource identity is named")
	}
	err = t.Pool.QueryRow(ctx, `SELECT `+t.PayloadColumn+` FROM `+t.Schema+`.`+t.Table+
		` WHERE `+t.ResourceColumn+` = $1`, resource).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("the resource payload could not be read: %w", err)
	}
	return payload, true, nil
}

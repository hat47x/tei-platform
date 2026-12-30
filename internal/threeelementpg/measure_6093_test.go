package threeelementpg

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Measurement for #6093: what a read says about completeness when row level
// security hides a row from the reading role.
func TestMeasure6093RowSecurity(t *testing.T) {
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_THREE_ELEMENT_PG_DSN unset")
	}
	ctx := context.Background()
	owner, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	for _, statement := range []string{
		`drop table if exists tei_three_element_orders`,
		`drop role if exists m6093_reader`,
		`create table tei_three_element_orders ("orderId" text primary key, amount_cents numeric)`,
		`insert into tei_three_element_orders values ('a',1),('b',2),('hidden',3)`,
		`create role m6093_reader login password 'm6093'`,
		`grant select on tei_three_element_orders to m6093_reader`,
	} {
		if _, err := owner.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("m6093_reader", "m6093")
	reader, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	measure := func(phase string) {
		for _, limit := range []int{0, 2, 3, 100} {
			dataset, _, err := ReadRows(ctx, reader, mappedModel(), ReadOptions{RowsPerElement: limit})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("MEASURE %s limit=%d rows=%d notCovered=%s", phase, limit, len(dataset.Rows), strings.Join(dataset.NotCovered, " || "))
		}
	}
	measure("no-row-security")
	for _, statement := range []string{
		`alter table tei_three_element_orders enable row level security`,
		`create policy m6093 on tei_three_element_orders for select using ("orderId" <> 'hidden')`,
	} {
		if _, err := owner.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	measure("row-security-hides-one")
}

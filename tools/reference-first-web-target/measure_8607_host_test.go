package main

import (
	"database/sql"
	"testing"
)

// Measurement for #8607: the normal generated application and Host against a
// stored duplicate of the key it was shown.
func TestMeasure8607DuplicateKeyThroughGeneratedHost(t *testing.T) {
	db := normalStartDB(t)
	independent := guardIndependentDB(t)
	normalStartLineTables(t, db)
	chain := buildDetailGuardBinaries(t).start(t, detailGuardWorkspace(t, true, false))
	rows := func(t *testing.T, db *sql.DB) string {
		t.Helper()
		var text string
		if err := db.QueryRow(`select coalesce((select string_agg(to_jsonb(o)::text, ',' order by to_jsonb(o)::text) from public.orders o),'') || ' | ' ||
			coalesce((select string_agg(to_jsonb(l)::text, ',' order by order_line_id) from public.order_lines l),'')`).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	for _, tc := range []struct {
		name  string
		after []string
	}{
		{"both copies hold the shown version", nil},
		{"one copy holds another version", []string{`update public.orders set row_version=2 where ctid=(select max(ctid) from public.orders where order_id=1001)`}},
		{"only a partial unique index", []string{
			`update public.orders set status='closed' where ctid=(select max(ctid) from public.orders where order_id=1001)`,
			`create unique index m8607_partial on public.orders (order_id) where status<>'closed'`,
		}},
		{"control: unique key", []string{`delete from public.orders where ctid=(select max(ctid) from public.orders where order_id=1001)`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			normalStartLineTables(t, db)
			detailGuardReset(t, db)
			body := chain.guardedBody(t)
			detailGuardExec(t, db, `alter table public.orders drop constraint orders_pkey`,
				`insert into public.orders select * from public.orders where order_id=1001`)
			detailGuardExec(t, db, tc.after...)
			before := rows(t, independent)
			code, answer := chain.submit(t, chain.appURL, body)
			after := rows(t, independent)
			t.Logf("MEASURE %s: http=%d status=%s code=%s unchanged=%v\nmessage=%s\nbefore=%s\nafter=%s", tc.name, code, answer.Status, answer.Code, before == after, answer.Message, before, after)
		})
	}
}

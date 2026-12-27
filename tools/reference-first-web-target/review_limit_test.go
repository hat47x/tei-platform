//go:build !tei_order_only && !tei_repair_only

package main

import (
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// Review only (#9137): where can a limit over several lines be decided so that
// the Host answers a business refusal? Two lines 40 + 40, limit 100, two
// requests set different lines to 55.
func TestReviewLimitOverLines(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	const dropFn = `drop function if exists public.limit_total() cascade`
	t.Cleanup(func() { _, _ = db.Exec(dropFn) })
	function := func(first, code string) string {
		return `create function public.limit_total() returns trigger language plpgsql as $$ declare total numeric; begin ` + first +
			` select sum(quantity * unit_price) into total from public.order_lines where order_id = new.order_id;
			if total > 100 then raise exception 'limit' using errcode = '` + code + `'; end if; return null; end $$`
	}
	const immediate = `create trigger limit_total after insert or update on public.order_lines for each row execute function public.limit_total()`
	const deferred = `create constraint trigger limit_total after insert or update on public.order_lines deferrable initially deferred for each row execute function public.limit_total()`
	const lockHeader = `perform 1 from public.orders where order_id = new.order_id for update;`
	const holdHeader = `select 1 from public.orders where order_id = 1001 for update`
	for _, scene := range []struct {
		name    string
		guarded bool
		setup   []string
		hold    string // both requests wait for this, then go together
		rounds  int
		single  bool // one request that breaks the limit by itself
	}{
		{"A header lock by TEI, no rule", true, nil, holdHeader, 12, false},
		{"B header lock by TEI, trigger sums", true, []string{function("", "23514"), immediate}, holdHeader, 12, false},
		{"C no header lock, trigger sums", false, []string{function("perform pg_advisory_xact_lock_shared(9137);", "23514"), immediate}, `select pg_advisory_xact_lock(9137)`, 12, false},
		{"D no header lock by TEI, trigger locks the header then sums", false, []string{function(lockHeader, "23514"), immediate}, holdHeader, 12, false},
		{"E one request, plain raise P0001", true, []string{function("", "P0001"), immediate}, "", 1, true},
		{"F one request, rule deferred to commit", true, []string{function("", "23514"), deferred}, "", 1, true},
		{"G one request, 23514", true, []string{function("", "23514"), immediate}, "", 1, true},
	} {
		t.Run(scene.name, func(t *testing.T) {
			detailGuardExec(t, db, dropFn)
			detailGuardReset(t, db)
			host := buildGuardWiring(t, detailGuardWorkspace(t, scene.guarded, false), normalStartOperationID, normalStartHostAction, db, nil)
			server := httptest.NewServer(host.wiring.Handler)
			defer server.Close()
			seen := map[string]int{}
			for round := 0; round < scene.rounds; round++ {
				detailGuardExec(t, db, dropFn)
				detailGuardReset(t, db)
				detailGuardExec(t, db, `delete from public.order_lines where order_line_id = 3`,
					`update public.order_lines set quantity = 1, unit_price = 40 where order_id = 1001`)
				detailGuardExec(t, db, scene.setup...)
				var price string
				if err := db.QueryRow(`select unit_price::text from public.order_lines where order_line_id = 1`).Scan(&price); err != nil {
					t.Fatal(err)
				}
				send := func(line, value string) string {
					code, answer := host.send(t, server.URL, map[string]any{
						"order_line_id": line, "unit_price": value, "expected": map[string]string{"unit_price": price},
						"expectedVersion": "1", "workspaceRevision": host.revision,
					})
					return strings.Join(strings.Fields(fmt.Sprintf("%d %+v", code, answer)), " ")
				}
				var answers []string
				if scene.single {
					answers = []string{send("1", "61")}
				} else {
					holder, err := db.Begin()
					if err != nil {
						t.Fatal(err)
					}
					if _, err := holder.Exec(scene.hold); err != nil {
						t.Fatal(err)
					}
					got := make(chan string, 2)
					for _, line := range []string{"1", "2"} {
						go func() { got <- send(line, "55") }()
					}
					for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
						var waiting int
						if err := db.QueryRow(`select count(*) from pg_stat_activity where datname = current_database() and wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
							t.Fatal(err)
						}
						if waiting >= 2 {
							break
						}
						if time.Now().After(deadline) {
							t.Fatalf("only %d requests waited", waiting)
						}
					}
					if err := holder.Rollback(); err != nil {
						t.Fatal(err)
					}
					answers = []string{<-got, <-got}
					sort.Strings(answers)
				}
				var total string
				if err := db.QueryRow(`select sum(quantity * unit_price)::numeric(12,0)::text from public.order_lines where order_id = 1001`).Scan(&total); err != nil {
					t.Fatal(err)
				}
				seen[strings.Join(answers, " | ")+" => total "+total]++
			}
			for outcome, count := range seen {
				t.Logf("RESULT %s: %d of %d: %s", scene.name, count, scene.rounds, outcome)
			}
		})
	}
}

package command

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"tei/internal/failure"
	"tei/internal/saveunit"
)

// Expectations were written before the run, from the table in #8350 (8000124234).
func TestReview8350RefusalsOfRealSaves(t *testing.T) {
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" || os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != "tei_command_pg_e2e" {
		t.Skip("no disposable database")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	world := loadVersionedStoreWorld(t)
	for i := range world.Applications {
		for j := range world.Applications[i].Patterns {
			if world.Applications[i].Patterns[j].ID == versionTestPattern {
				world.Applications[i].Patterns[j].Relation = "sales.order.lines"
			}
		}
	}
	mappings, err := PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	invoker := Invoker{World: world, Executor: PostgresDataExecutor{World: world, Store: store}, UnitOfWork: &MemoryUnitOfWork{}, Periods: NewMemoryPeriodState(),
		Authorizer: AllowListAuthorizer{versionTestUpdate, versionTestCreate, versionTestDelete}, DurableStore: true, PersistenceObserver: PostgresPersistenceObserver{World: world, Store: store}}
	rows := func() string {
		var orders, lines string
		if err := db.QueryRow(`select coalesce(string_agg(order_id || ':' || status || ':' || revision, ' ' order by order_id, revision),'') from public.versioned_orders`).Scan(&orders); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`select coalesce(string_agg(order_line_id || ':' || order_id || ':' || quantity, ' ' order by order_line_id),'') from public.xtea_order_lines`).Scan(&lines); err != nil {
			t.Fatal(err)
		}
		return orders + " | " + lines
	}
	const (
		fk   = `alter table public.xtea_order_lines add foreign key (order_id) references public.versioned_orders(order_id)`
		noPK = `alter table public.versioned_orders drop constraint versioned_orders_pkey; insert into public.versioned_orders values (9001,'twin','2026-12-07',null,7)`
	)
	in := func(pairs ...string) map[string]string {
		m := map[string]string{}
		for i := 0; i < len(pairs); i += 2 {
			m[pairs[i]] = pairs[i+1]
		}
		return m
	}
	line := func(kind, id, quantity string) map[string]string {
		return map[string]string{"_kind": kind, "order_line_id": id, "quantity": quantity}
	}
	const (
		denied   = "COMMAND_BUSINESS_DENIED"
		conflict = "COMMAND_RESOURCE_CONFLICT"
	)
	for _, c := range []struct {
		name, before string
		request      Request
		code         string // "" = only "must not be resendable" is expected
	}{
		{"delete a parent that has lines (real foreign key)", fk, Request{Capability: versionTestDelete, Inputs: in("order_id", "9001", "expected_version", "7")}, denied},
		{"delete a stale version", "", Request{Capability: versionTestDelete, Inputs: in("order_id", "9001", "expected_version", "6")}, conflict},
		{"delete a row that is not there", "", Request{Capability: versionTestDelete, Inputs: in("order_id", "9999", "expected_version", "7")}, denied},
		{"delete when two rows hold the key", noPK, Request{Capability: versionTestDelete, Inputs: in("order_id", "9001", "expected_version", "7")}, denied},
		{"delete without a version", "", Request{Capability: versionTestDelete, Inputs: in("order_id", "9001")}, ""},
		{"update a row that is not there", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9999", "status", "closed", "expected_version", "7")}, denied},
		{"update when two rows hold the key", noPK, Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", "closed", "expected_version", "7")}, denied},
		{"update without a version", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", "closed")}, ""},
		{"update to a value too long for the column", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", strings.Repeat("x", 33), "expected_version", "7")}, ""},
		{"update a key that is not a number", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "abc", "status", "closed", "expected_version", "7")}, ""},
		{"create an existing key", "", Request{Capability: versionTestCreate, Inputs: in("order_id", "9001", "status", "open", "order_date", "2026-12-07")}, denied},
		{"create without a required column", "", Request{Capability: versionTestCreate, Inputs: in("order_id", "9002", "status", "open")}, ""},
		{"update and delete one line together", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", "closed", "expected_version", "7"),
			Rows: []map[string]string{line("update", "9101", "3"), {"_kind": "delete", "order_line_id": "9101"}}}, ""},
		{"CONTROL update one line (must save)", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", "closed", "expected_version", "7"),
			Rows: []map[string]string{line("update", "9101", "3")}}, ""},
		{"delete a line that is not there", "", Request{Capability: versionTestUpdate, Inputs: in("order_id", "9001", "status", "closed", "expected_version", "7"),
			Rows: []map[string]string{{"_kind": "delete", "order_line_id": "9199"}}}, denied},
	} {
		for _, statement := range []string{
			`drop table if exists public.xtea_order_lines, public.versioned_orders cascade`,
			`create table public.versioned_orders (order_id bigint constraint versioned_orders_pkey primary key, status varchar(32) not null, order_date date not null, payment_instruction text, revision bigint not null)`,
			`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric)`,
			`insert into public.versioned_orders values (9001,'open','2026-12-07',null,7)`,
			`insert into public.xtea_order_lines values (9101,9001,2,100)`, c.before,
		} {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(c.name, err)
			}
		}
		before := rows()
		c.request.Application, c.request.Pattern = versionTestApplication, versionTestPattern
		_, err := invoker.Invoke(ctx, c.request)
		var got *ExecutionError
		if strings.HasPrefix(c.name, "CONTROL") {
			if err != nil || rows() != "9001:closed:8 | 9101:9001:3" {
				t.Errorf("OBS %s err=%v rows=%s", c.name, err, rows())
			}
			continue
		}
		if !errors.As(err, &got) {
			t.Errorf("OBS %-50s err=%v rows=%s", c.name, err, rows())
			continue
		}
		cause := ""
		var save *saveunit.SaveError
		if errors.As(err, &save) {
			cause = save.Code
		}
		verdict := "as expected"
		if (c.code != "" && got.Code != c.code) || got.Retryable() != failure.NotRetryable || rows() != before {
			verdict = "DIFFERS"
		}
		t.Logf("OBS %-50s %-11s code=%s kind=%v retry=%v unknown=%v save=%s unchanged=%v msg=%.110s", c.name, verdict, got.Code, got.Kind(), got.Retryable(), EffectMayBeUnknown(err), cause, rows() == before, strings.ReplaceAll(got.Message, "\n", " "))
	}
}

//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Keep the coordinator's authentication database and fault-injection
// credentials out of the generated application, generator and Host.
func writerChildEnv() []string {
	var child []string
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "TEI_REVOCATION_") || strings.HasPrefix(e, "TEI_TEST_OUTSIDE_") || strings.HasPrefix(e, "TEI_TEST_LOCAL_DISPATCH=") || strings.HasPrefix(e, "TEI_OIDC_") {
			continue
		}
		child = append(child, e)
	}
	return child
}

// Only the isolated fixture's admin may inject faults. The browser always
// observes the reader's route, never this administrative connection.
func fixtureAdmin(t *testing.T, name string) *pgx.Conn {
	t.Helper()
	ctx := t.Context()
	db, err := pgx.Connect(ctx, os.Getenv(name))
	if err != nil {
		t.Fatal("isolated checkpoint unavailable")
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	var marker string
	if db.QueryRow(ctx, "select marker from public.revocation_fixture").Scan(&marker) != nil || marker == "" || marker != os.Getenv("TEI_REVOCATION_MARKER") {
		t.Fatal("wrong checkpoint fixture")
	}
	return db
}
func checkpointFault(t *testing.T, sql string) {
	t.Helper()
	db := fixtureAdmin(t, "TEI_TEST_OUTSIDE_ADMIN")
	if _, err := db.Exec(t.Context(), sql); err != nil {
		t.Fatal("cannot change checkpoint availability")
	}
}

func freshAccountChange(t *testing.T, p *writerProbe, action string, reject func(string)) {
	t.Helper()
	ctx := t.Context()
	reader, err := configuredRevocations(os.Getenv("TEI_OIDC_ISSUER"))
	if err != nil || reader == nil {
		t.Fatal("missing reader")
	}
	sender := *reader
	sender.local = os.Getenv("TEI_TEST_LOCAL_DISPATCH")
	sender.outside = os.Getenv("TEI_TEST_OUTSIDE_DISPATCH")
	before := reader.observe(ctx)
	if before.Reason != "current" {
		t.Fatalf("before %s: %s", action, before.Reason)
	}
	// Simulate restoration of just the authority head and queue. Keep
	// the actual Keycloak accounts and all browser cookies untouched.
	admin := fixtureAdmin(t, "TEI_REVOCATION_DSN")
	run := func(sql string) {
		t.Helper()
		if _, e := admin.Exec(ctx, sql); e != nil {
			t.Fatal("restore fixture failed", e)
		}
	}
	run("create temp table old_head as select * from writer_incarnation")
	restore := func(reason string) {
		t.Helper()
		beforeRestore := reader.observe(ctx)
		boot := ""
		if reason == "quarantined" {
			boot = "update writer_incarnation set admitted_boot='-infinity';"
		}
		run(`begin;
 create temp table saved_head as select * from writer_incarnation;
 create temp table saved_pending as select * from writer_pending;
 delete from writer_pending;delete from writer_incarnation;
 insert into writer_incarnation select * from old_head;` + boot + "commit")
		restored := reader.observe(ctx)
		if restored.Reason != reason || restored.Head != before.Head || sender.deliver(ctx) == nil {
			t.Fatalf("restored %s: %s", reason, restored.Reason)
		}
		reject(action + "-" + reason)
		run(`begin;delete from writer_incarnation;
 insert into writer_incarnation select * from saved_head;
 insert into writer_pending select * from saved_pending;
 drop table saved_head,saved_pending;commit`)
		verified := reader.observe(ctx)
		if verified != beforeRestore {
			t.Fatal("did not recover exact trusted state")
		}
		data, _ := json.Marshal([]revocationState{beforeRestore, restored, verified})
		t.Logf("restoration %s %s", action, data)
	}
	checkpointFault(t, "alter role writer_reader nologin; alter role writer_dispatch nologin")
	p.changeAccount(t, action)
	offline := reader.observe(ctx)
	if offline.Reason != "unreachable" || offline.Head.Number <= before.Head.Number || offline.Next.Previous != before.Head.ID || sender.deliver(ctx) == nil {
		t.Fatalf("%s did not commit independently: %s", action, offline.Reason)
	}
	reject(action + "-offline")
	checkpointFault(t, "alter role writer_reader login; alter role writer_dispatch login; alter table writer_checkpoint enable row level security")
	if reader.observe(ctx).Reason != "missing" {
		t.Fatal("invisible checkpoint treated as current")
	}
	reject(action + "-missing")
	checkpointFault(t, "alter table writer_checkpoint disable row level security")
	pending := reader.observe(ctx)
	if pending.Reason != "pending" || pending.Head != offline.Head || pending.Outside != before.Head {
		t.Fatal("unexpected pending cut")
	}
	reject(action + "-pending")
	restore("quarantined")
	if err := sender.deliver(ctx); err != nil {
		t.Fatal(err)
	}
	after := reader.observe(ctx)
	if after.Reason != "current" || after.Head != offline.Head || after.Outside != offline.Head {
		t.Fatal("not the original committed cut")
	}
	restore("stale")
	trace, _ := json.Marshal([]revocationState{before, offline, pending, after})
	t.Logf("revocation %s %s", action, trace)
}

type writerObservation struct {
	DB, Schema, Role, System string
	Orders, Lines, Audit     json.RawMessage
	Receipt, Pending         bool
}

func (p *writerProbe) observePair(t *testing.T, attempt string) []writerObservation {
	t.Helper()
	var pair []writerObservation
	for _, db := range []*sql.DB{p.selectedDB, p.otherDB} {
		table := "public.order_lines"
		if db == p.selectedDB && p.legacy {
			table = "public.legacy_items"
		}
		var row writerObservation
		err := db.QueryRow(`select current_database(),current_schema(),current_user,
 (select system_identifier::text from pg_control_system()),
 (select jsonb_agg(to_jsonb(o) order by order_id) from public.orders o),
 (select jsonb_agg(to_jsonb(l) order by to_jsonb(l)) from `+table+` l),
 (select coalesce(jsonb_agg(jsonb_build_array(prior_price,price,version) order by id),'[]') from writer_audit),
 exists(select from public.tei_update_receipts where operation_id=$1),
 exists(select from public.tei_update_receipts where operation_id=$1 and pending_owner is not null)`, attempt).
			Scan(&row.DB, &row.Schema, &row.Role, &row.System, &row.Orders, &row.Lines, &row.Audit, &row.Receipt, &row.Pending)
		if err != nil {
			t.Fatal(err)
		}
		pair = append(pair, row)
	}
	return pair
}

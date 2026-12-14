package main

// #8096 A5: the confirmed request identity names the WHOLE target (Application,
// Capability, detail Relation, typed parent key, verified rows and the stated
// digest). The cases below are measured on a real PostgreSQL (postgres-suites):
//
//	A5a: parent A and parent B both empty, same capability/operation_id/old digest/rows
//	     -> A succeeds; B conflicts (NOT replayed); A's rows and receipt and B's rows stay.
//	A5b: same request under a different Application -> conflict, not replay.
//	A5d: the same Go input called twice -> the second is replayed (the input is
//	     not rewritten), and the effect ran once (A4/A6: trigger count).
//
// TEI_COMMAND_STORE_PG_DSN / TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED gate this, like
// the existing receipt test. A missing DSN skips; SKIP is not a pass.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/receiptjournal"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

func TestTheReceiptIdentityNamesTheWholeTarget(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to rewrite the receipt fixture without the explicit disposable database confirmation")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the independent reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}

	receiptsTable := "public.xtea_a5_receipts"
	receipts, err := receiptjournal.New(receiptsTable)
	if err != nil {
		t.Fatalf("receipt table name: %v", err)
	}
	for _, statement := range []string{
		`drop table if exists public.xtea_order_lines cascade`,
		`drop table if exists public.xtea_orders cascade`,
		`drop table if exists public.xtea_a5_receipts cascade`,
		`drop table if exists public.xtea_a5_writes cascade`,
		`create table public.xtea_orders (order_id bigint primary key, status varchar(32) not null, order_date date not null)`,
		`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric, created_at timestamptz not null default now())`,
		receipts.DDL(),
		`create table public.xtea_a5_writes (id int primary key, inserts int not null, updates int not null)`,
		`insert into public.xtea_a5_writes values (1, 0, 0)`,
		`create function public.xtea_a5_count_insert() returns trigger language plpgsql as $$ begin update public.xtea_a5_writes set inserts = inserts + 1 where id = 1; return new; end $$`,
		`create trigger xtea_a5_insert after insert on public.xtea_order_lines for each row execute function public.xtea_a5_count_insert()`,
		`create function public.xtea_a5_count_update() returns trigger language plpgsql as $$ begin update public.xtea_a5_writes set updates = updates + 1 where id = 1; return new; end $$`,
		`create trigger xtea_a5_update after update on public.xtea_order_lines for each row execute function public.xtea_a5_count_update()`,
		`insert into public.xtea_orders values (9101, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9102, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9201, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9202, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9401, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9501, 'open', '2026-12-10')`,
		`insert into public.xtea_orders values (9701, 'open', '2026-12-10')`,
		`insert into public.xtea_order_lines values (7701, 9701, 1, NULL)`,
		`insert into public.xtea_orders values (9601, 'open', '2026-12-10')`,
		`create table public.xtea_a5_grandchild (id bigint primary key, order_line_id bigint references public.xtea_order_lines(order_line_id) on delete cascade)`,
		`create table public.xtea_a5_restrict (id bigint primary key, order_line_id bigint references public.xtea_order_lines(order_line_id) on delete restrict)`,
		`insert into public.xtea_order_lines values (7501, 9501, 1, 1)`,
		`insert into public.xtea_order_lines values (7502, 9501, 2, 2)`,
		`insert into public.xtea_order_lines values (7503, 9501, 3, 3)`,
		`insert into public.xtea_a5_grandchild values (1, 7501)`,
		`insert into public.xtea_a5_grandchild values (2, 7503)`,
		`insert into public.xtea_order_lines values (7601, 9601, 1, 1)`,
		`insert into public.xtea_order_lines values (7602, 9601, 2, 2)`,
		`insert into public.xtea_order_lines values (7603, 9601, 3, 3)`,
		`insert into public.xtea_a5_restrict values (1, 7603)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			`drop table if exists public.xtea_a5_grandchild cascade`,
			`drop table if exists public.xtea_a5_restrict cascade`,
			`drop table if exists public.xtea_order_lines cascade`,
			`drop table if exists public.xtea_orders cascade`,
			`drop table if exists public.xtea_a5_receipts cascade`,
			`drop table if exists public.xtea_a5_writes cascade`,
			`drop function if exists public.xtea_a5_count_insert() cascade`,
			`drop function if exists public.xtea_a5_count_update() cascade`,
		} {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	workspacePath := xteaReceiptWorkspace(t)
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		t.Fatalf("load the copied workspace: %v", err)
	}
	entry, err := writeentry.Compose(ctx, dsn, loaded.World, writeentry.WithReceiptTable(string(receipts)))
	if err != nil {
		t.Fatalf("compose the write entry: %v", err)
	}
	t.Cleanup(func() { entry.Close() })
	const capabilityID = "sales.save_order_lines"
	const operation = "order_entry.save_collection.sales.order"
	readDigest := func(parent string) string {
		t.Helper()
		digest, err := entry.Digests().StoredDigest(ctx, capabilityID, parent)
		if err != nil {
			t.Fatalf("read the detail-set digest for %s: %v", parent, err)
		}
		return digest
	}
	record := func(operationID string, parent any, digest string, rows ...map[string]any) string {
		t.Helper()
		encoded, err := json.Marshal(map[string]any{
			"sales.order.order_id": parent,
			"detail_digest":        digest,
			"operation_id":         operationID,
			"sales.order.lines":    toAny(rows),
		})
		if err != nil {
			t.Fatalf("encode the record: %v", err)
		}
		return string(encoded)
	}
	inserts := func() int {
		t.Helper()
		var n int
		if err := reader.QueryRowContext(ctx, `select inserts from public.xtea_a5_writes where id = 1`).Scan(&n); err != nil {
			t.Fatalf("read the insert count: %v", err)
		}
		return n
	}
	updates := func() int {
		t.Helper()
		var n int
		if err := reader.QueryRowContext(ctx, `select updates from public.xtea_a5_writes where id = 1`).Scan(&n); err != nil {
			t.Fatalf("read the update count: %v", err)
		}
		return n
	}
	binary := buildCLIForLifecycle(t)
	run := func(t *testing.T, args ...string) (int, string) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(), "TEI_COMMAND_STORE_PG_DSN="+dsn)
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, ok := runErr.(*exec.ExitError)
			if !ok {
				t.Fatalf("run the CLI: %v", runErr)
			}
			code = exit.ExitCode()
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q emitted stderr: %q", args, stderr.String())
		}
		return code, stdout.String()
	}
	collectionSave := func(t *testing.T, record string) (int, string) {
		t.Helper()
		return run(t, "collection-save",
			"-workspace", workspacePath,
			"-operation", operation,
			"-record", record,
			"-receipts", receiptsTable)
	}
	linesOf := func(parent int64) int {
		t.Helper()
		var count int
		if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = $1`, parent).Scan(&count); err != nil {
			t.Fatalf("read lines of %d: %v", parent, err)
		}
		return count
	}
	receiptCount := func() int {
		t.Helper()
		var count int
		if err := reader.QueryRowContext(ctx, `select count(*) from `+receiptsTable).Scan(&count); err != nil {
			t.Fatalf("read receipts: %v", err)
		}
		return count
	}
	outcomeOf := func(t *testing.T, out string) (string, bool) {
		t.Helper()
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Outcome string         `json:"outcome"`
				Payload map[string]any `json:"payload"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
		}
		replayed, _ := report.Result.Payload["replayed"].(bool)
		return report.Result.Outcome, replayed
	}

	// A5a-1: two empty parents, the same operation identity, the same empty set
	// and the same (empty-set) stated digest. A succeeds; B must NOT read A's
	// receipt as a replay of its own request.
	emptyDigestA, emptyDigestB := readDigest("9101"), readDigest("9102")
	if emptyDigestA != emptyDigestB {
		t.Fatalf("two empty detail sets must share their digest: %q vs %q", emptyDigestA, emptyDigestB)
	}
	recordA := record("op-a5a-empty", int64(9101), emptyDigestA)
	if code, out := collectionSave(t, recordA); code != 0 {
		t.Fatalf("A save exit=%d out=%s", code, out)
	}
	if lines := linesOf(9101); lines != 0 {
		t.Fatalf("A stored %d lines although it replaced with the empty set", lines)
	}
	recordB := record("op-a5a-empty", int64(9102), emptyDigestB)
	code, out := collectionSave(t, recordB)
	outcome, replayed := outcomeOf(t, out)
	if code != 0 || outcome != "conflict" || replayed {
		t.Fatalf("B reused A's operation identity: code=%d outcome=%q replayed=%v out=%s", code, outcome, replayed, out)
	}
	if linesOf(9101) != 0 || linesOf(9102) != 0 {
		t.Fatalf("B's conflict changed rows: A=%d B=%d", linesOf(9101), linesOf(9102))
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("A/B recorded %d receipts; one confirmed result is expected", receipts)
	}

	// A5a-2: the same rows for parent A and parent B (both start empty) must
	// also conflict for B, not replay.
	row := map[string]any{
		"sales.order_line.order_line_id": int64(7201),
		"sales.order_line.quantity":      "2",
		"sales.order_line.amount":        "10.0",
	}
	recordA2 := record("op-a5a-rows", int64(9201), readDigest("9201"), row)
	if code, out := collectionSave(t, recordA2); code != 0 {
		t.Fatalf("A save (rows) exit=%d out=%s", code, out)
	}
	recordB2 := record("op-a5a-rows", int64(9202), readDigest("9202"), row)
	code, out = collectionSave(t, recordB2)
	outcome, replayed = outcomeOf(t, out)
	if code != 0 || outcome != "conflict" || replayed {
		t.Fatalf("B reused A's existed identity with different parent: code=%d outcome=%q replayed=%v out=%s", code, outcome, replayed, out)
	}
	if linesOf(9201) != 1 || linesOf(9202) != 0 {
		t.Fatalf("B's conflict changed rows: A=%d B=%d", linesOf(9201), linesOf(9202))
	}

	// A5b + A5d + A4/A6: the same Go input called twice through the adapter
	// itself. The second call is a replay (same Application), so the effect ran
	// exactly once; a different Application with otherwise identical material
	// conflicts instead of replaying.
	newAdapter := func(application core.CanonicalID) *standardadapter.CollectionAdapter {
		t.Helper()
		adapter, err := standardadapter.NewCollection(loaded.World, db, standardadapter.PostgresDialect(), "")
		if err != nil {
			t.Fatalf("compose collection adapter: %v", err)
		}
		withReceipts, err := adapter.WithReceipts(receiptsTable)
		if err != nil {
			t.Fatalf("adapter receipts: %v", err)
		}
		withReceipts.Application = application
		withReceipts.OutcomeWords = standardadapter.Outcomes{Updated: "updated", Conflict: "conflict"}
		return withReceipts
	}
	input := func(parent int64, operationID, digest string, rows []any) map[string]any {
		return map[string]any{
			"sales.order.order_id": parent,
			"detail_digest":        digest,
			"operation_id":         operationID,
			"sales.order.lines":    rows,
		}
	}
	savedRow := map[string]any{
		"sales.order_line.order_line_id": int64(7301),
		"sales.order_line.quantity":      "1",
		"sales.order_line.amount":        "5.0",
	}
	payloadOf := func(result capabilityinvoke.BusinessResult) map[string]any {
		t.Helper()
		m, _ := result.Payload.(map[string]any)
		return m
	}
	first := input(int64(9401), "op-a5d", readDigest("9401"), []any{savedRow})
	roster := newAdapter("roster")
	before := linesOf(9401)
	insertsBefore := inserts()
	result, err := roster.Invoke(ctx, capabilityID, first)
	if err != nil {
		t.Fatalf("first adapter save: %v", err)
	}
	if result.Outcome != "updated" {
		t.Fatalf("first outcome=%q", result.Outcome)
	}
	// The caller's input map and its row maps are not rewritten: the parent key
	// is bound from the adapter, not added to the input (A5d).
	if _, present := first["sales.order.order_id"]; !present {
		t.Fatalf("the input map lost the key it carried: %v", first)
	}
	second, err := roster.Invoke(ctx, capabilityID, first)
	if err != nil {
		t.Fatalf("second adapter save: %v", err)
	}
	if second.Outcome != "updated" || payloadOf(second)["replayed"] != true {
		t.Fatalf("second outcome=%q payload=%v, want the stored result replayed", second.Outcome, second.Payload)
	}
	if after := linesOf(9401); after != before+1 {
		t.Fatalf("first save changed rows to %d, want one row", after)
	}
	if n := inserts(); n != insertsBefore+1 {
		t.Fatalf("the effect ran %d times (trigger count %d -> %d), want once", n-insertsBefore, insertsBefore, n)
	}
	afterReplay := inserts()
	if afterReplay != insertsBefore+1 {
		t.Fatalf("replay inserted rows (trigger count %d), the effect ran twice", afterReplay)
	}
	other := newAdapter("another_application")
	conflict, err := other.Invoke(ctx, capabilityID, first)
	if err != nil {
		t.Fatalf("different-Application save: %v", err)
	}
	if conflict.Outcome != "conflict" || payloadOf(conflict)["replayed"] == true {
		t.Fatalf("a different Application got outcome=%q payload=%v, want the conflict word", conflict.Outcome, conflict.Payload)
	}
	// A different Application must conflict, not replay: the same operation identity
	// under another owner is a different request (A5b).
	var storedDigest string
	if err := reader.QueryRowContext(ctx, `select request_digest from `+receiptsTable+` where operation_id = 'op-a5d'`).Scan(&storedDigest); err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	// The second adapter found the receipt; its outcome must be the conflict word.
	// Invoke above returns a business result, so read the receipt outcome instead.
	var storedOutcome string
	if err := reader.QueryRowContext(ctx, `select outcome from `+receiptsTable+` where operation_id = 'op-a5d'`).Scan(&storedOutcome); err != nil {
		t.Fatalf("read the stored outcome: %v", err)
	}
	if storedOutcome != "updated" {
		t.Fatalf("a different Application rewrote the stored result: outcome=%q", storedOutcome)
	}
	if n := linesOf(9401); n != before+1 {
		t.Fatalf("a different Application changed rows: before=%d after=%d", before, n)
	}
	// #8095 acceptance (a) and (b) on the real database: a replacement keeps the
	// rows whose values are unchanged (A's grandchild survives), writes only the
	// changed A and the new D, and a DELETE refused by RESTRICT fails the whole
	// transaction, leaving every row and the digest unchanged.

	collectionCode := func(err error) string {
		t.Helper()
		var refusal *standardadapter.CollectionInputError
		if !errors.As(err, &refusal) {
			return ""
		}
		return refusal.Code
	}
	diffAdapter := newAdapter("roster")
	diffInput := func(parent int64, operationID, digest string, rows []any) map[string]any {
		return input(parent, operationID, digest, rows)
	}
	createdAt := func(lineID int64) string {
		t.Helper()
		var value string
		if err := reader.QueryRowContext(ctx, `select created_at::text from public.xtea_order_lines where order_line_id = $1`, lineID).Scan(&value); err != nil {
			t.Fatalf("read created_at of line %d: %v", lineID, err)
		}
		return value
	}
	createdBefore := map[int64]string{7501: createdAt(7501), 7502: createdAt(7502)}
	digest9501 := readDigest("9501")
	insertsBeforeDiff := inserts()
	updatesBeforeDiff := updates()
	resultOne, err := diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9501), "op-diff-a", digest9501,
		append([]any{map[string]any{
			"sales.order_line.order_line_id": int64(7502),
			"sales.order_line.quantity":      "2",
			"sales.order_line.amount":        "2",
		}}, map[string]any{
			"sales.order_line.order_line_id": int64(7501),
			"sales.order_line.quantity":      "9",
			"sales.order_line.amount":        "9.0",
		}, map[string]any{
			"sales.order_line.order_line_id": int64(7504),
			"sales.order_line.quantity":      "4",
			"sales.order_line.amount":        "4.0",
		})))
	if err != nil {
		t.Fatalf("the diff save: %v", err)
	}
	if resultOne.Outcome != "updated" {
		t.Fatalf("diff outcome=%q", resultOne.Outcome)
	}
	if n := inserts(); n != insertsBeforeDiff+1 {
		t.Fatalf("the diff inserted %d rows, want only the new key (trigger %d -> %d)", n-insertsBeforeDiff, insertsBeforeDiff, n)
	}
	if n := updates(); n != updatesBeforeDiff+1 {
		t.Fatalf("the diff updated %d rows, want only A (trigger %d -> %d); B must not be written", n-updatesBeforeDiff, updatesBeforeDiff, n)
	}
	if linesOf(9501) != 3 {
		t.Fatalf("after the diff parent 9501 has %d lines, want 3 (A, B and D)", linesOf(9501))
	}
	// The kept rows' creation times are untouched (owner acceptance (a)): the
	// adapter never deletes and reinserts them, so created_at cannot be reset.
	if createdAt(7501) != createdBefore[7501] || createdAt(7502) != createdBefore[7502] {
		t.Fatal("the replacement reset created_at on a kept row")
	}
	// The rows themselves: A carries the changed values, B is unchanged, C is
	// gone and D is present. Counting rows alone does not say which write path
	// produced them.
	for _, changed := range []struct {
		lineID   int64
		quantity string
	}{
		{7501, "9"},
		{7502, "2"},
	} {
		var quantity string
		if err := reader.QueryRowContext(ctx, `select quantity::text from public.xtea_order_lines where order_line_id = $1`, changed.lineID).Scan(&quantity); err != nil {
			t.Fatalf("read line %d: %v", changed.lineID, err)
		}
		if quantity != changed.quantity {
			t.Fatalf("line %d quantity=%q, want %q", changed.lineID, quantity, changed.quantity)
		}
	}
	var gone int
	if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_line_id = 7503`).Scan(&gone); err != nil || gone != 0 {
		t.Fatalf("C (7503) survived the replacement: count=%d err=%v", gone, err)
	}
	var added int
	if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_line_id = 7504`).Scan(&added); err != nil || added != 1 {
		t.Fatalf("D (7504) is absent after the replacement: count=%d err=%v", added, err)
	}
	var grandchild int
	if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_a5_grandchild where order_line_id = 7501`).Scan(&grandchild); err != nil {
		t.Fatalf("read A's grandchild: %v", err)
	}
	if grandchild != 1 {
		t.Fatalf("A's grandchild was removed by the replacement: count=%d", grandchild)
	}
	// C is deleted, so the grandchild that pointed at C is removed by CASCADE.
	var deletedGrandchild int
	if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_a5_grandchild where order_line_id = 7503`).Scan(&deletedGrandchild); err != nil {
		t.Fatalf("read C's grandchild: %v", err)
	}
	if deletedGrandchild != 0 {
		t.Fatalf("C's grandchild survived the DELETE of C: count=%d", deletedGrandchild)
	}
	// The same replacement again writes nothing (owner test c).
	digestAfterDiff := readDigest("9501")
	insertsBeforeReplay := inserts()
	updatesBeforeReplay := updates()
	if _, err := diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9501), "op-diff-a2", digestAfterDiff,
		append([]any{map[string]any{
			"sales.order_line.order_line_id": int64(7502),
			"sales.order_line.quantity":      "2",
			"sales.order_line.amount":        "2",
		}}, map[string]any{
			"sales.order_line.order_line_id": int64(7501),
			"sales.order_line.quantity":      "9",
			"sales.order_line.amount":        "9.0",
		}, map[string]any{
			"sales.order_line.order_line_id": int64(7504),
			"sales.order_line.quantity":      "4",
			"sales.order_line.amount":        "4.0",
		}))); err != nil {
		t.Fatalf("the same-set diff: %v", err)
	}
	if n := inserts(); n != insertsBeforeReplay {
		t.Fatalf("the same set wrote %d insert(s)", n-insertsBeforeReplay)
	}
	if n := updates(); n != updatesBeforeReplay {
		t.Fatalf("the same set wrote %d update(s)", n-updatesBeforeReplay)
	}

	// (b) RESTRICT: C is referenced, so deleting it must fail and roll back
	// every change of this request.
	digest9601 := readDigest("9601")
	updatesBeforeRestrict := updates()
	// 7601 and 7602 stay as they are, and 7603 is dropped: dropping it is the
	// DELETE the RESTRICT row refuses.
	_, err = diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9601), "op-diff-restrict", digest9601,
		[]any{map[string]any{
			"sales.order_line.order_line_id": int64(7601),
			"sales.order_line.quantity":      "1",
			"sales.order_line.amount":        "1.0",
		}, map[string]any{
			"sales.order_line.order_line_id": int64(7602),
			"sales.order_line.quantity":      "2",
			"sales.order_line.amount":        "2",
		}}))
	if err == nil {
		t.Fatalf("a replacement that must delete a RESTRICT-referenced row succeeded")
	}
	if linesOf(9601) != 3 {
		t.Fatalf("the RESTRICT refusal left %d rows, want the 3 stored rows", linesOf(9601))
	}
	if readDigest("9601") != digest9601 {
		t.Fatal("the RESTRICT refusal changed the digest")
	}
	if updates() != updatesBeforeRestrict {
		t.Fatal("the RESTRICT refusal left an update behind (the transaction did not roll back)")
	}
	// Acceptance (d): a repeated key and a row without a key are refused before
	// any effect, and the stored set does not move.
	duplicateRows := []any{
		map[string]any{"sales.order_line.order_line_id": int64(7501), "sales.order_line.quantity": "1", "sales.order_line.amount": "1"},
		map[string]any{"sales.order_line.order_line_id": int64(7501), "sales.order_line.quantity": "2", "sales.order_line.amount": "2"},
	}
	linesBeforeInvalid := linesOf(9501)
	if _, err := diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9501), "op-diff-dup", readDigest("9501"), duplicateRows)); collectionCode(err) != "COLLECTION_INPUT_KEY_DUPLICATE" {
		t.Fatalf("duplicate key code=%q err=%v", collectionCode(err), err)
	}
	if linesOf(9501) != linesBeforeInvalid {
		t.Fatal("a duplicate-key refusal changed rows")
	}
	missingKeyRows := []any{
		map[string]any{"sales.order_line.quantity": "1", "sales.order_line.amount": "1"},
	}
	if _, err := diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9501), "op-diff-nokey", readDigest("9501"), missingKeyRows)); collectionCode(err) != "COLLECTION_INPUT_KEY_MISSING" {
		t.Fatalf("missing key code=%q err=%v", collectionCode(err), err)
	}
	if linesOf(9501) != linesBeforeInvalid {
		t.Fatal("a missing-key refusal changed rows")
	}

	// Acceptance (e): a detail mapping without a primary key, and one with a
	// composite primary key, are refused before the write. The World copy changes
	// only the detail mapping's key declaration; the stored table is untouched.
	// The World struct holds the persistence slice by reference; copy it before
	// changing one mapping's key declaration, or the two variants would share
	// the same backing array and the second edit would leak into the first.
	copyPersistence := func(world ir.World) ir.World {
		world.Persistence = append([]persistence.Mapping(nil), world.Persistence...)
		return world
	}
	worldWithoutKey := copyPersistence(loaded.World)
	for i := range worldWithoutKey.Persistence {
		if worldWithoutKey.Persistence[i].SemanticData == "sales.order_line" {
			worldWithoutKey.Persistence[i].PrimaryKey = nil
		}
	}
	worldWithCompositeKey := copyPersistence(loaded.World)
	for i := range worldWithCompositeKey.Persistence {
		if worldWithCompositeKey.Persistence[i].SemanticData == "sales.order_line" {
			worldWithCompositeKey.Persistence[i].PrimaryKey = []core.CanonicalID{"sales.order_line.order_line_id", "sales.order_line.order_id"}
		}
	}
	for name, world := range map[string]ir.World{"no primary key": worldWithoutKey, "composite primary key": worldWithCompositeKey} {
		adapterFor, err := standardadapter.NewCollection(world, db, standardadapter.PostgresDialect(), "")
		if err != nil {
			t.Fatalf("%s: compose adapter: %v", name, err)
		}
		withReceipts, err := adapterFor.WithReceipts(receiptsTable)
		if err != nil {
			t.Fatalf("%s: adapter receipts: %v", name, err)
		}
		withReceipts.Application = "roster"
		withReceipts.OutcomeWords = standardadapter.Outcomes{Updated: "updated", Conflict: "conflict"}
		_, err = withReceipts.Invoke(ctx, capabilityID, diffInput(int64(9501), "op-diff-key-"+name, readDigest("9501"),
			[]any{map[string]any{"sales.order_line.order_line_id": int64(7501), "sales.order_line.quantity": "1", "sales.order_line.amount": "1"}}))
		wantCode := "COLLECTION_INPUT_KEY_NOT_DECLARED"
		if name == "composite primary key" {
			wantCode = "COLLECTION_INPUT_KEY_COMPOSITE"
		}
		if collectionCode(err) != wantCode {
			t.Fatalf("%s: code=%q err=%v, want %q", name, collectionCode(err), err, wantCode)
		}
	}

	// Acceptance (f): an UPDATE row that omits the optional amount column is
	// refused rather than silently writing NULL or the stored value.
	_, err = diffAdapter.Invoke(ctx, capabilityID, diffInput(int64(9701), "op-diff-omit", readDigest("9701"),
		[]any{map[string]any{
			"sales.order_line.order_line_id": int64(7701),
			"sales.order_line.quantity":      "9",
		}}))
	if collectionCode(err) != "COLLECTION_INPUT_UPDATE_OMITS_COLUMN" {
		t.Fatalf("omitted optional column code=%q err=%v", collectionCode(err), err)
	}
	var quantity string
	var amount sql.NullString
	if err := reader.QueryRowContext(ctx, `select quantity::text, amount::text from public.xtea_order_lines where order_line_id = 7701`).Scan(&quantity, &amount); err != nil {
		t.Fatalf("read the unchanged row: %v", err)
	}
	if quantity != "1" || amount.Valid {
		t.Fatalf("the omitted-column refusal changed the row: quantity=%q amount=%v", quantity, amount)
	}
}

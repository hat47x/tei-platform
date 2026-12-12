package main

// This test is the CLI half of the Owner decision of 2026-12-12 (#8095): the
// CLI runs one save_collection through the SAME composition the Studio uses
// (operation contract detail set -> standardadapter.CollectionAdapter), so the
// detail set is REPLACED as a set, the digest is compared inside the same
// transaction, and the two entrances agree on what was stored.
//
//	TEI_COMMAND_STORE_PG_DSN='postgres://.../tei_command_pg_e2e?sslmode=disable' \
//	  TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e \
//	  go test ./cmd/tei -run TestTheCLIRunsACollectionSaveThroughTheStudioComposition -v

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

func TestTheCLIRunsACollectionSaveThroughTheStudioComposition(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.xtea_orders without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	for _, statement := range []string{
		`drop table if exists public.xtea_order_lines cascade`,
		`drop table if exists public.xtea_orders cascade`,
		`create table public.xtea_orders (order_id bigint primary key, status varchar(32) not null, order_date date not null)`,
		`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric)`,
		`insert into public.xtea_orders values (9101, 'open', '2026-12-10')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_order_lines cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_orders cascade`)
	})

	workspacePath := xteaStoreWorkspace(t)
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		t.Fatalf("load the copied workspace: %v", err)
	}

	// The composition is the Studio's: the test composes the same entry the
	// Studio's write service composes, so "the same input through both
	// entrances" is a claim about one composition rather than two.
	entry, err := writeentry.Compose(ctx, dsn, loaded.World)
	if err != nil {
		t.Fatalf("compose the write entry: %v", err)
	}
	defer entry.Close()

	const operationID = "order_entry.save_collection.sales.order"
	const capabilityID = "sales.save_order_lines"
	readDigest := func(parentKey string) string {
		t.Helper()
		digest, err := entry.Digests().StoredDigest(ctx, core.CanonicalID(capabilityID), parentKey)
		if err != nil {
			t.Fatalf("read the detail-set digest: %v", err)
		}
		return digest
	}
	recordOf := func(digest string, rows ...map[string]any) string {
		t.Helper()
		record := map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        digest,
			"sales.order.lines":    toAny(rows),
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			t.Fatalf("encode the record: %v", err)
		}
		return string(encoded)
	}
	twoLines := []map[string]any{
		{"sales.order_line.order_line_id": int64(7101), "sales.order_line.quantity": "2", "sales.order_line.amount": "10.0"},
		{"sales.order_line.order_line_id": int64(7102), "sales.order_line.quantity": "3", "sales.order_line.amount": "12.5"},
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

	t.Run("the CLI replaces the detail set", func(t *testing.T) {
		// A pre-existing line proves the save REPLACES the set: a non-deleted
		// row would remain visible if the entry appended instead.
		if _, err := db.ExecContext(ctx, `insert into public.xtea_order_lines values (7000, 9101, 1, 1)`); err != nil {
			t.Fatalf("seed a line: %v", err)
		}
		code, out := run(t, "collection-save",
			"-workspace", workspacePath,
			"-operation", operationID,
			"-record", recordOf(readDigest("9101"), twoLines...))
		if code != 0 {
			t.Fatalf("the CLI failed: code=%d out=%s", code, out)
		}
		var report struct {
			SchemaVersion string `json:"schemaVersion"`
			OK            bool   `json:"ok"`
			Result        struct {
				Outcome string `json:"outcome"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
		}
		if report.SchemaVersion != "tei.cli.collection-save/v0" {
			t.Fatalf("schemaVersion=%q", report.SchemaVersion)
		}
		if !report.OK {
			t.Fatalf("the CLI reported a refusal: %s", out)
		}

		var lines int
		if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&lines); err != nil || lines != 2 {
			t.Fatalf("stored lines=%d err=%v, want the two replacement rows", lines, err)
		}
		if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_line_id = 7000`).Scan(&lines); err != nil || lines != 0 {
			t.Fatalf("the pre-existing line survived (count=%d err=%v); the save appended instead of replacing", lines, err)
		}
	})

	t.Run("the Studio composition stores the same set and agrees on the digest", func(t *testing.T) {
		afterCLI := readDigest("9101")
		input := map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        afterCLI,
			"sales.order.lines":    toAny(twoLines),
		}
		result, err := entry.Service().Invoke(ctx, "order_entry", core.CanonicalID(capabilityID), input)
		if err != nil {
			t.Fatalf("the Studio composition refused the same set: %v", err)
		}
		if string(result.Outcome) == "" {
			t.Fatalf("the Studio composition answered no outcome: %+v", result)
		}
		var lines int
		if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&lines); err != nil || lines != 2 {
			t.Fatalf("the Studio composition stored %d lines (err=%v)", lines, err)
		}
		if readDigest("9101") != afterCLI {
			t.Fatalf("the digest changed although the set is the same")
		}
	})

	t.Run("two connections with the same old digest cannot both replace the set", func(t *testing.T) {
		// The review addendum to #8359: matching canonicalizations do not by
		// themselves remove the race where two callers read the same digest and
		// both replace the set. The parent row is locked FOR UPDATE before the
		// digest is read, so the loser reads the moved set and is refused.
		stale := readDigest("9101")
		firstRows := []map[string]any{
			{"sales.order_line.order_line_id": int64(7401), "sales.order_line.quantity": "5", "sales.order_line.amount": "1"},
		}
		secondRows := []map[string]any{
			{"sales.order_line.order_line_id": int64(7402), "sales.order_line.quantity": "6", "sales.order_line.amount": "2"},
		}
		type answer struct {
			ok      bool
			outcome string
			out     string
		}
		answers := make(chan answer, 2)
		start := make(chan struct{})
		for _, rows := range [][]map[string]any{firstRows, secondRows} {
			rows := rows
			go func() {
				<-start
				code, out := run(t, "collection-save",
					"-workspace", workspacePath,
					"-operation", operationID,
					"-record", recordOf(stale, rows...))
				answer := answer{out: out}
				if code == 0 {
					answer.ok = true
					var report struct {
						Result struct {
							Outcome string `json:"outcome"`
						} `json:"result"`
					}
					_ = json.Unmarshal([]byte(out), &report)
					answer.outcome = report.Result.Outcome
				}
				answers <- answer
			}()
		}
		close(start)
		successes, conflicts := 0, 0
		for i := 0; i < 2; i++ {
			a := <-answers
			switch {
			case a.ok && a.outcome == "updated":
				successes++
			case a.ok && a.outcome == "conflict":
				conflicts++
			default:
				t.Fatalf("one concurrent caller did not answer a business result: ok=%t outcome=%q out=%s", a.ok, a.outcome, a.out)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("concurrent same-digest callers answered successes=%d conflicts=%d, want exactly one each", successes, conflicts)
		}
		var winningLine int
		if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&winningLine); err != nil {
			t.Fatalf("independent read of the set: %v", err)
		}
		if winningLine != 1 {
			t.Fatalf("the final set has %d lines, want only the winner's single line", winningLine)
		}
		var winnerKey int64
		if err := db.QueryRowContext(ctx, `select order_line_id from public.xtea_order_lines where order_id = 9101`).Scan(&winnerKey); err != nil {
			t.Fatalf("independent read of the winner's key: %v", err)
		}
		if winnerKey != 7401 && winnerKey != 7402 {
			t.Fatalf("the final set holds unknown line %d", winnerKey)
		}
	})
	t.Run("a stale digest is refused and writes nothing", func(t *testing.T) {
		stale := readDigest("9101")
		// Move the set so the digest the caller holds is stale.
		if _, err := db.ExecContext(ctx, `insert into public.xtea_order_lines values (7103, 9101, 4, 20)`); err != nil {
			t.Fatalf("move the set: %v", err)
		}
		before := lineCountOf(t, db)
		code, out := run(t, "collection-save",
			"-workspace", workspacePath,
			"-operation", operationID,
			"-record", recordOf(stale, twoLines...))
		if code != 0 {
			t.Fatalf("the CLI failed instead of answering a business refusal: code=%d out=%s", code, out)
		}
		// A business refusal is an OUTCOME value, not an execution error: the
		// operation ran and said no.
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Outcome string `json:"outcome"`
				Payload struct {
					Digest string `json:"digest"`
				} `json:"payload"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
		}
		if !report.OK || report.Result.Outcome != "conflict" {
			t.Fatalf("a stale digest did not answer the declared conflict outcome: %s", out)
		}
		now := readDigest("9101")
		if report.Result.Payload.Digest != now {
			t.Fatalf("the refusal stated digest %q but the stored set's digest is %q", report.Result.Payload.Digest, now)
		}
		if after := lineCountOf(t, db); after != before {
			t.Fatalf("a refused stale-digest save changed the set: %d -> %d", before, after)
		}
	})

	t.Run("an operation without a detail set refuses the rows", func(t *testing.T) {
		code, out := run(t, "collection-save",
			"-workspace", workspacePath,
			"-operation", "order_entry.update.sales.order",
			"-record", recordOf(readDigest("9101"), twoLines...))
		if code == 0 {
			t.Fatalf("an operation with no detail set was accepted: %s", out)
		}
		if !strings.Contains(out, "COLLECTION_DETAIL_SET_MISSING") {
			t.Fatalf("the refusal does not name the missing detail set: %s", out)
		}
	})

	t.Run("an ambiguous declaration derives no operation to run", func(t *testing.T) {
		code, out := run(t, "collection-save",
			"-workspace", "../../reference/model-driven-pattern/workspace",
			"-operation", "roster.save_collection.school.course",
			"-record", `{}`)
		if code == 0 {
			t.Fatalf("an ambiguous operation was accepted: %s", out)
		}
		if !strings.Contains(out, "OPERATION_NOT_DERIVED") {
			t.Fatalf("the refusal does not name the underivable operation: %s", out)
		}
		var refusal struct {
			SchemaVersion string `json:"schemaVersion"`
			OK            bool   `json:"ok"`
		}
		if err := json.Unmarshal([]byte(out), &refusal); err != nil {
			t.Fatalf("invalid refusal JSON: %v (%s)", err, out)
		}
		if refusal.SchemaVersion != "tei.cli.collection-save/v0" || refusal.OK {
			t.Fatalf("refusal envelope = %+v", refusal)
		}
	})
}

// lineCountOf reads the stored line count for the fixture parent, from the
// test's own connection: the CLI writes in a separate process, so this read is
// independent of the transaction that wrote.
func lineCountOf(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(context.Background(),
		`select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&count); err != nil {
		t.Fatalf("independent read of the lines: %v", err)
	}
	return count
}

func toAny(rows []map[string]any) []any {
	out := make([]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
	}
	return out
}

var _ = fmt.Sprintf

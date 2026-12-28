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
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/studiohost"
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
		if report.SchemaVersion != "tei.cli.collection-save/v1" {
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
				answer.ok = code == 0
				var report struct {
					Result struct {
						Outcome string `json:"outcome"`
					} `json:"result"`
				}
				_ = json.Unmarshal([]byte(out), &report)
				answer.outcome = report.Result.Outcome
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
			case !a.ok && a.outcome == "conflict":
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

	t.Run("concurrent empty and non-empty sets: one wins, one conflicts", func(t *testing.T) {
		// The review addendum asks for empty/non-empty controls: the guard is a
		// comparison of the stated set's digest, so an empty replacement is a
		// value like any other, not a "no change" that slips through. The set must
		// actually MOVE for the race to be meaningful: replacing an empty set with
		// an empty set leaves the digest unchanged, and a digest guard cannot see
		// that (the recorded limit), so both callers would legitimately succeed.
		if _, err := db.ExecContext(ctx, `delete from public.xtea_order_lines where order_id = 9101`); err != nil {
			t.Fatalf("clear the fixture set: %v", err)
		}
		for _, row := range twoLines {
			if _, err := db.ExecContext(ctx,
				`insert into public.xtea_order_lines (order_line_id, order_id, quantity, amount) values ($1, 9101, $2, $3)`,
				row["sales.order_line.order_line_id"], row["sales.order_line.quantity"], row["sales.order_line.amount"]); err != nil {
				t.Fatalf("seed the current set: %v", err)
			}
		}
		stale := readDigest("9101")
		type answer struct {
			ok      bool
			outcome string
			out     string
		}
		answers := make(chan answer, 2)
		start := make(chan struct{})
		// Both replacements must MOVE the set: replacing the seeded two lines with
		// the same two lines leaves the digest unchanged, and a digest guard cannot
		// see that (the recorded limit), so both callers would legitimately succeed.
		movedLines := []map[string]any{
			{"sales.order_line.order_line_id": int64(7601), "sales.order_line.quantity": "8", "sales.order_line.amount": "4"},
		}
		go func() {
			<-start
			code, out := run(t, "collection-save",
				"-workspace", workspacePath,
				"-operation", operationID,
				"-record", recordOf(stale, movedLines...))
			a := answer{out: out}
			a.ok = code == 0
			var report struct {
				Result struct {
					Outcome string `json:"outcome"`
				} `json:"result"`
			}
			_ = json.Unmarshal([]byte(out), &report)
			a.outcome = report.Result.Outcome
			answers <- a
		}()
		go func() {
			<-start
			code, out := run(t, "collection-save",
				"-workspace", workspacePath,
				"-operation", operationID,
				"-record", recordOf(stale))
			a := answer{out: out}
			a.ok = code == 0
			var report struct {
				Result struct {
					Outcome string `json:"outcome"`
				} `json:"result"`
			}
			_ = json.Unmarshal([]byte(out), &report)
			a.outcome = report.Result.Outcome
			answers <- a
		}()
		close(start)
		successes, conflicts := 0, 0
		for i := 0; i < 2; i++ {
			a := <-answers
			if a.ok && a.outcome == "updated" {
				successes++
				continue
			}
			if !a.ok && a.outcome == "conflict" {
				conflicts++
				continue
			}
			t.Fatalf("a concurrent caller did not answer a business result: ok=%t outcome=%q out=%s", a.ok, a.outcome, a.out)
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("empty/non-empty callers answered successes=%d conflicts=%d", successes, conflicts)
		}
		// The winner's set is the final set: either the moved line or nothing.
		after := lineCountOf(t, db)
		if after != 0 && after != 1 {
			t.Fatalf("the final set has %d lines; only the winner's set may remain", after)
		}
	})

	t.Run("different parents can both replace their own sets", func(t *testing.T) {
		// The lock is per parent row, so it must not serialise two parents into
		// one: the control for the concurrency expectation.
		if _, err := db.ExecContext(ctx, `insert into public.xtea_orders values (9102, 'open', '2026-12-10') on conflict (order_id) do nothing`); err != nil {
			t.Fatalf("seed the second parent: %v", err)
		}
		if _, err := db.ExecContext(ctx, `delete from public.xtea_order_lines where order_id = 9102`); err != nil {
			t.Fatalf("clear the second parent's set: %v", err)
		}
		digestOf := func(parent string) string {
			t.Helper()
			value, err := entry.Digests().StoredDigest(ctx, capabilityID, parent)
			if err != nil {
				t.Fatalf("read the digest for %s: %v", parent, err)
			}
			return value
		}
		recordFor := func(parent int64, lineID int64) string {
			t.Helper()
			record := map[string]any{
				"sales.order.order_id": parent,
				"detail_digest":        digestOf(strconv.FormatInt(parent, 10)),
				"sales.order.lines": toAny([]map[string]any{
					{"sales.order_line.order_line_id": lineID, "sales.order_line.quantity": "7", "sales.order_line.amount": "3"},
				}),
			}
			encoded, err := json.Marshal(record)
			if err != nil {
				t.Fatalf("encode the record: %v", err)
			}
			return string(encoded)
		}
		errs := make(chan string, 2)
		start := make(chan struct{})
		for _, pair := range [][2]int64{{9101, 7501}, {9102, 7502}} {
			parent, line := pair[0], pair[1]
			go func() {
				<-start
				code, out := run(t, "collection-save",
					"-workspace", workspacePath,
					"-operation", operationID,
					"-record", recordFor(parent, line))
				if code != 0 {
					errs <- out
					return
				}
				errs <- ""
			}()
		}
		close(start)
		for i := 0; i < 2; i++ {
			if failure := <-errs; failure != "" {
				t.Fatalf("a different-parent save was refused: %s", failure)
			}
		}
		for _, pair := range [][2]int64{{9101, 7501}, {9102, 7502}} {
			var count int
			if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = $1`, pair[0]).Scan(&count); err != nil || count != 1 {
				t.Fatalf("parent %d has %d lines (err=%v)", pair[0], count, err)
			}
		}
	})

	t.Run("the Studio screen entrance saves the same set", func(t *testing.T) {
		// The screen's entrance is a different API on the same composition: a
		// Host composed from studiohost.NewReadOnly, with the write service the
		// Studio startup path installs. The digest is read through the screen's
		// own digest entrance (the value a caller states back), the operation
		// runs through the derived-write entrance, and an independent
		// connection sees the replacement.
		if _, err := db.ExecContext(ctx, `delete from public.xtea_order_lines where order_id = 9101`); err != nil {
			t.Fatalf("clear the fixture set: %v", err)
		}
		if _, err := db.ExecContext(ctx, `insert into public.xtea_order_lines values (7800, 9101, 1, 1)`); err != nil {
			t.Fatalf("seed a line the save must replace: %v", err)
		}
		host, err := studiohost.NewReadOnly([]string{workspacePath})
		if err != nil {
			t.Fatalf("compose the Studio host: %v", err)
		}
		host.Execution = entry.Service()

		digestResponse := host.StoredDerivedDigest("workspace-1", "order_entry", operationID, "9101")
		if !digestResponse.OK || digestResponse.Value == nil {
			t.Fatalf("the Studio digest entrance did not answer: %+v", digestResponse)
		}
		studioDigest := digestResponse.Value.Digest
		cliDigest, err := entry.Digests().StoredDigest(ctx, core.CanonicalID(capabilityID), "9101")
		if err != nil {
			t.Fatalf("the CLI read half failed: %v", err)
		}
		if studioDigest != cliDigest {
			t.Fatalf("the Studio and CLI read halves disagree: %s / %s", studioDigest, cliDigest)
		}

		screenRows := []map[string]any{
			{"sales.order_line.order_line_id": int64(7801), "sales.order_line.quantity": "2", "sales.order_line.amount": "10.0"},
			{"sales.order_line.order_line_id": int64(7802), "sales.order_line.quantity": "3", "sales.order_line.amount": "12.5"},
		}
		response := host.ExecuteDerivedOperation("workspace-1", "order_entry", operationID, map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        studioDigest,
			"sales.order.lines":    toAny(screenRows),
		})
		if !response.OK || response.Value == nil {
			t.Fatalf("the Studio entrance refused a valid save: %+v", response)
		}
		if response.Value.Outcome != "updated" {
			t.Fatalf("outcome = %q, want the declared updated word", response.Value.Outcome)
		}
		if count := lineCountOf(t, db); count != 2 {
			t.Fatalf("the Studio entrance stored %d lines, want the replacement set of 2", count)
		}
		var replaced int
		if err := db.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_line_id = 7800`).Scan(&replaced); err != nil || replaced != 0 {
			t.Fatalf("the seed line survived (count=%d err=%v): the screen appended instead of replacing", replaced, err)
		}

		// The digest the screen reads follows the stored set, and a stale one is
		// the declared conflict with nothing written.
		movedDigest := host.StoredDerivedDigest("workspace-1", "order_entry", operationID, "9101")
		if !movedDigest.OK || movedDigest.Value == nil || movedDigest.Value.Digest == studioDigest {
			t.Fatalf("the Studio digest did not move although the set was replaced: %+v", movedDigest)
		}
		nowDigest := movedDigest.Value.Digest
		if _, err := db.ExecContext(ctx, `insert into public.xtea_order_lines values (7803, 9101, 9, 9)`); err != nil {
			t.Fatalf("move the set: %v", err)
		}
		beforeRefusal := lineCountOf(t, db)
		stale := host.ExecuteDerivedOperation("workspace-1", "order_entry", operationID, map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        nowDigest,
			"sales.order.lines":    toAny(screenRows),
		})
		if !stale.OK || stale.Value == nil || stale.Value.Outcome != "conflict" {
			t.Fatalf("a stale digest did not answer the declared conflict: %+v", stale)
		}
		if after := lineCountOf(t, db); after != beforeRefusal {
			t.Fatalf("a refused screen save changed the set: %d -> %d", beforeRefusal, after)
		}
	})

	t.Run("a record that contradicts the declaration is refused before any write", func(t *testing.T) {
		// The review B4 rule (#8363) is part of the adopted route: the rows are
		// checked against the detail Data's declaration. A refusal names the
		// reason (the CLI's envelope carries the adapter's COLLECTION_INPUT_*
		// code inside the message) and the stored set is untouched.
		before := lineCountOf(t, db)
		cases := []struct {
			name   string
			record map[string]any
			want   string
		}{
			{
				name: "an attribute the detail Data does not declare",
				record: map[string]any{
					"sales.order.order_id": int64(9101),
					"detail_digest":        readDigest("9101"),
					"sales.order.lines": []any{
						map[string]any{
							"sales.order_line.order_line_id": int64(7901),
							"sales.order_line.quantity":      "2",
							"sales.order_line.observer_note": "x",
						},
					},
				},
				want: "COLLECTION_INPUT_UNKNOWN_ATTRIBUTE",
			},
			{
				name: "a row that names a different parent",
				record: map[string]any{
					"sales.order.order_id": int64(9101),
					"detail_digest":        readDigest("9101"),
					"sales.order.lines": []any{
						map[string]any{
							"sales.order_line.order_line_id": int64(7901),
							"sales.order_line.order_id":      int64(9999),
							"sales.order_line.quantity":      "2",
						},
					},
				},
				want: "COLLECTION_INPUT_FK_MISMATCH",
			},
			{
				name: "a required attribute that is missing",
				record: map[string]any{
					"sales.order.order_id": int64(9101),
					"detail_digest":        readDigest("9101"),
					"sales.order.lines": []any{
						map[string]any{
							"sales.order_line.order_line_id": int64(7901),
						},
					},
				},
				want: "COLLECTION_INPUT_REQUIRED_MISSING",
			},
		}
		for _, c := range cases {
			c := c
			t.Run(c.name, func(t *testing.T) {
				encoded, err := json.Marshal(c.record)
				if err != nil {
					t.Fatalf("encode the record: %v", err)
				}
				code, out := run(t, "collection-save",
					"-workspace", workspacePath,
					"-operation", operationID,
					"-record", string(encoded))
				if code == 0 {
					t.Fatalf("a record contradicting the declaration was accepted: %s", out)
				}
				if !strings.Contains(out, c.want) {
					t.Fatalf("the refusal does not name %s: %s", c.want, out)
				}
				if after := lineCountOf(t, db); after != before {
					t.Fatalf("a refused save changed the set: %d -> %d", before, after)
				}
			})
		}
	})

	t.Run("a workspace edited after the write service was composed is refused", func(t *testing.T) {
		// The 12/12 addendum to #8364: the screen derives from the World it
		// loads now, while the write service was composed from the startup World.
		// The edit here keeps the operation and capability IDs and adds
		// `receipt required`, which the old composition does not know. The
		// entrances must refuse before any effect instead of running the old
		// contract under the new identity.
		capabilityPath := filepath.Join(workspacePath, "semantic", "sales", "save-lines.tei")
		original, err := os.ReadFile(capabilityPath)
		if err != nil {
			t.Fatalf("read the capability source: %v", err)
		}
		t.Cleanup(func() { _ = os.WriteFile(capabilityPath, original, 0o644) })

		// The old composition still answers its own world; capture what it
		// would accept before the edit.
		oldDigest := readDigest("9101")
		beforeRows := lineCountOf(t, db)

		edited := strings.Replace(string(original), "    detailGuard digest\n",
			"    detailGuard digest\n    receipt required\n", 1)
		if edited == string(original) {
			t.Fatal("the test edit did not insert receipt required")
		}
		if err := os.WriteFile(capabilityPath, []byte(edited), 0o644); err != nil {
			t.Fatalf("edit the capability source: %v", err)
		}

		host, err := studiohost.NewReadOnly([]string{workspacePath})
		if err != nil {
			t.Fatalf("compose the Studio host: %v", err)
		}
		host.Execution = entry.Service()

		// The screen's digest read of the edited model is refused by the old
		// composition, so the old screen cannot adopt a digest of the new model.
		digestResponse := host.StoredDerivedDigest("workspace-1", "order_entry", operationID, "9101")
		if digestResponse.OK || digestResponse.Failure == nil || digestResponse.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a digest of the edited model was answered by the startup composition: %+v", digestResponse)
		}

		// The save is refused before any effect.
		response := host.ExecuteDerivedOperation("workspace-1", "order_entry", operationID, map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        oldDigest,
			"sales.order.lines":    toAny(twoLines),
		})
		if response.OK || response.Failure == nil || response.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a save after the workspace edit was answered: %+v", response)
		}
		if after := lineCountOf(t, db); after != beforeRows {
			t.Fatalf("a refused post-edit save changed the set: %d -> %d", beforeRows, after)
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
		if code != 1 {
			t.Fatalf("the CLI did not exit 1 for a save that stored nothing: code=%d out=%s", code, out)
		}
		// The operation ran and said no: the outcome stays, and a script that
		// reads only ok or the exit code does not take it for a save (#8350).
		var report struct {
			OK    bool `json:"ok"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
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
		if report.OK || report.Error.Code != "COMMAND_RESOURCE_CONFLICT" || report.Result.Outcome != "conflict" {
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

	t.Run("the exit code says whether the save was refused, conflicted or is unknown", func(t *testing.T) {
		host, err := studiohost.NewReadOnly([]string{workspacePath})
		if err != nil {
			t.Fatalf("compose the Studio host: %v", err)
		}
		host.Execution = entry.Service()
		drop := `drop trigger if exists cli_answer on public.xtea_order_lines`
		t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), drop) })
		type want struct {
			exit    int
			code    string
			unknown bool
			// studio is the outcome or the failure kind the screen entrance answers.
			studio string
		}
		denied := want{1, "COMMAND_BUSINESS_DENIED", false, "business_rejection"}
		conflict := want{1, "COMMAND_RESOURCE_CONFLICT", false, "conflict"}
		unknown := want{2, "COMMAND_EFFECT_UNKNOWN", true, "technical_failure"}
		wrongRow := map[string]any{"sales.order_line.order_line_id": int64(7101), "sales.order_line.no_such": "2"}
		for _, scene := range []struct {
			name, state string
			deferred    bool
			row         map[string]any
			want        want
		}{
			{"check in the statement", "23514", false, twoLines[0], denied},
			{"check at commit", "23514", true, twoLines[0], denied},
			{"serialization in the statement", "40001", false, twoLines[0], conflict},
			{"serialization at commit", "40001", true, twoLines[0], conflict},
			{"deadlock in the statement", "40P01", false, twoLines[0], conflict},
			{"deadlock at commit", "40P01", true, twoLines[0], conflict},
			{"completion unknown at commit", "40003", true, twoLines[0], unknown},
			{"a raise without a number at commit", "P0001", true, twoLines[0], unknown},
			{"an attribute the model does not declare", "", false, wrongRow, denied},
		} {
			t.Run(scene.name, func(t *testing.T) {
				statements := []string{drop}
				if scene.state != "" {
					create := `create trigger cli_answer before insert`
					if scene.deferred {
						create = `create constraint trigger cli_answer after insert`
					}
					timing := ` for each row`
					if scene.deferred {
						timing = ` deferrable initially deferred for each row`
					}
					statements = append(statements,
						`create or replace function public.cli_answer() returns trigger language plpgsql as $fn$ begin raise exception 'unique limit' using errcode = '`+scene.state+`'; end $fn$`,
						create+` on public.xtea_order_lines`+timing+` execute function public.cli_answer()`)
				}
				for _, statement := range statements {
					if _, err := db.ExecContext(ctx, statement); err != nil {
						t.Fatalf("%s: %v", statement, err)
					}
				}
				digest := readDigest("9101")
				code, out := run(t, "collection-save",
					"-workspace", workspacePath, "-operation", operationID, "-record", recordOf(digest, scene.row))
				var report struct {
					OK    bool                 `json:"ok"`
					Error cliInspectionFailure `json:"error"`
				}
				if err := json.Unmarshal([]byte(out), &report); err != nil {
					t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
				}
				if code != scene.want.exit || report.OK || report.Error.Code != scene.want.code || report.Error.EffectUnknown != scene.want.unknown {
					t.Errorf("the CLI answered exit %d %+v, want %+v", code, report, scene.want)
				}
				response := host.ExecuteDerivedOperation("workspace-1", "order_entry", operationID, map[string]any{
					"sales.order.order_id": int64(9101), "detail_digest": digest, "sales.order.lines": toAny([]map[string]any{scene.row}),
				})
				studio := ""
				if response.Value != nil {
					studio = string(response.Value.Outcome)
				} else if response.Failure != nil {
					studio = response.Failure.Kind
				}
				if studio != scene.want.studio {
					t.Errorf("the Studio entrance answered %q (%+v), want %q", studio, response.Failure, scene.want.studio)
				}
				if after := readDigest("9101"); after != digest {
					t.Errorf("a save that was not confirmed changed the set")
				}
			})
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
		if refusal.SchemaVersion != "tei.cli.collection-save/v1" || refusal.OK {
			t.Fatalf("refusal envelope = %+v", refusal)
		}
	})

	t.Run("the Studio digest binds the declared parent key type", func(t *testing.T) {
		// Independent expected bytes for a single row in declaration order.
		digestOf := func(row string) string {
			return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(row+"\n")))
		}
		const line7 = `{"sales.order_line.order_line_id":"102","sales.order_line.order_id":"7","sales.order_line.quantity":"3","sales.order_line.amount":"6"}`
		// Seed a nonempty set even when this subtest runs on its own.
		if _, err := db.ExecContext(ctx, `insert into public.xtea_orders values (7, 'open', '2026-12-10');
			insert into public.xtea_order_lines values (102, 7, 3, 6)`); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"007", "7", " 7 "} {
			got, err := entry.Digests().StoredDigest(ctx, capabilityID, key)
			if err != nil || got != digestOf(line7) {
				t.Errorf("integer parent %q: digest = %s, err = %v, want the row for 7", key, got, err)
			}
		}

		// Keep the same operation and relation, but give their keys text
		// storage in a separate copy of the workspace and separate tables.
		root := xteaStoreWorkspace(t)
		edit := strings.NewReplacer("-> order_id storage int64", "-> order_id storage varchar",
			"public.xtea_", "public.xtea_text_")
		for _, name := range []string{"order.tei", "order_line.tei", "payment.tei"} {
			path := filepath.Join(root, "databases", "sales-core", "persistence", name)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(edit.Replace(string(raw))), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.ExecContext(ctx, `
			create table public.xtea_text_orders (order_id varchar(32) primary key, status varchar(32) not null, order_date date not null);
			create table public.xtea_text_order_lines (order_line_id bigint primary key,
				order_id varchar(32) not null references public.xtea_text_orders(order_id), quantity numeric not null, amount numeric);
			insert into public.xtea_text_orders values ('007', 'open', '2026-12-10'), ('7', 'open', '2026-12-10'), (' 7 ', 'open', '2026-12-10');
			insert into public.xtea_text_order_lines values (101, '007', 2, 4), (102, '7', 3, 6), (103, ' 7 ', 4, 8)`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = db.ExecContext(ctx, `drop table public.xtea_text_order_lines, public.xtea_text_orders`)
		})
		model, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		textEntry, err := writeentry.Compose(ctx, dsn, model.World)
		if err != nil {
			t.Fatal(err)
		}
		defer textEntry.Close()
		host, err := studiohost.NewReadOnly([]string{root})
		if err != nil {
			t.Fatal(err)
		}
		host.Execution = textEntry.Service()
		for key, row := range map[string]string{
			"007": `{"sales.order_line.order_line_id":"101","sales.order_line.order_id":"007","sales.order_line.quantity":"2","sales.order_line.amount":"4"}`,
			"7":   line7,
			" 7 ": `{"sales.order_line.order_line_id":"103","sales.order_line.order_id":" 7 ","sales.order_line.quantity":"4","sales.order_line.amount":"8"}`,
		} {
			response := host.StoredDerivedDigest("workspace-1", "order_entry", operationID, key)
			if !response.OK || response.Value == nil {
				t.Fatalf("read text parent %q: %+v", key, response.Failure)
			}
			want := digestOf(row)
			if response.Value.Digest != want {
				t.Errorf("text parent %q: digest = %s, want %s", key, response.Value.Digest, want)
			}
		}
		blank := host.StoredDerivedDigest("workspace-1", "order_entry", operationID, " \t ")
		if blank.OK || blank.Value != nil || blank.Failure == nil || blank.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("blank parent key must be refused: %+v", blank)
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

//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

type claude03Answer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}

// Hand-written SAFE expectations, fixed before the first run. "row" is line 3
// after the save. A FAIL means the observed behaviour differs from "safe".
//
//	case                                  | safe expectation                | row 3 (safe)
//	A1 delete+reinsert(1002) under lock   | not applied                     | 3|1002|2|C-300|5.00|0.00||v1
//	A2 delete+reinsert(1002) before UPDATE| not applied                     | 3|1002|2|C-300|5.00|0.00||v1
//	A3 reinsert(1001,X-999) before send   | not applied (user read C-300)   | 3|1001|2|X-999|5.00|0.00||v1
//	A4 reinsert(1002) before send         | 403 TARGET_OUT_OF_SCOPE         | 3|1002|2|C-300|5.00|0.00||v1
//	A5 move, table lock, no version bump  | not applied                     | 3|1002|2|C-300|5.00|0.00||v1
//	A6 move, row lock, repeatable read    | not applied (status recorded)   | 3|1002|2|C-300|5.00|0.00||v1
//	A7 delete while waiting               | not applied (status recorded)   | absent
//	A0 control: LOCK TABLE, no change     | 200 applied                     | 3|1001|2|C-300|5.00|25.00||v2
//
// Verification only: a second transaction moves an in-scope line to another
// order while the Host's save is between its scope SELECT and its UPDATE. The
// window is held open with PostgreSQL row locking; the product is unchanged.
// Every expected row below was written by hand before the first run.
func TestClaude03ScopeCounterexamples(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order_line")
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	address := freeLoopbackAddress(t)
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	hostBinary := filepath.Join(t.TempDir(), "first-web-target")
	buildHost := exec.Command("go", "build", "-o", hostBinary, "./tools/reference-first-web-target")
	buildHost.Dir = repo
	if out, err := buildHost.CombinedOutput(); err != nil {
		t.Fatalf("build Host: %v\n%s", err, out)
	}
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
		"-declared-update-config", configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var hostStderr, appStderr bytes.Buffer
	host.Stderr = &hostStderr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_, _ = host.Process.Wait()
		t.Logf("host stderr:\n%s", hostStderr.String())
	})
	normalStartWaitHTTP(t, "http://"+address+"/healthz", 25*time.Second)

	cli := filepath.Join(t.TempDir(), "tei")
	buildCLI := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	buildCLI.Dir = repo
	if out, err := buildCLI.CombinedOutput(); err != nil {
		t.Fatalf("build tei CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-command-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("tei target envelope: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+address,
	)
	app.Stderr = &appStderr
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	// save sends the save over real HTTP to the CLI-generated app.
	save := func(lineID, newPrice, oldPrice string) claude03Answer {
		raw, err := json.Marshal(map[string]any{
			"order_line_id": lineID, "unit_price": newPrice,
			"expected": map[string]string{"unit_price": oldPrice}, "expectedVersion": "1",
		})
		if err != nil {
			return claude03Answer{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
		if err != nil {
			return claude03Answer{err: err}
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: "editor", PrincipalID: "principal-editor",
		})
		if err != nil {
			return claude03Answer{err: err}
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return claude03Answer{err: err}
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		got := claude03Answer{status: response.StatusCode, raw: strings.TrimSpace(string(body)), err: err}
		_ = json.Unmarshal(body, &got.answer)
		return got
	}

	reset := func(t *testing.T) {
		t.Helper()
		if _, err := db.Exec(`delete from public.order_lines`); err != nil {
			t.Fatal(err)
		}
		seed, err := os.ReadFile(filepath.Join(referenceWorkspacePath(t), "..", "..", "testdata", "destination-order-change", "seed.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(seed)); err != nil {
			t.Fatal(err)
		}
	}
	// rows is the hand-written full state; only lines 3 and 4 vary.
	rows := func(line3 string) string {
		return strings.Join([]string{
			"1|1001|1|A-100|2.00|100.00||v1",
			"2|1001|2|B-200|0.00|250.00||v1",
			line3,
			"4|1002|1|A-100|3.00|100.00||v1",
			"5|1002|2|B-200|12.00|250.00||v1",
			"order|1001|draft|12500.00|v1",
			"order|1002|draft|8300.00|v1",
			"order|1003|draft|6200.00|v1",
		}, "\n")
	}
	const seedLine3 = "3|1001|2|C-300|5.00|0.00||v1"

	const del = `delete from public.order_lines where order_line_id = 3`
	ins := func(order, item string) string {
		return `insert into public.order_lines (order_line_id, order_id, line_number, item_code, quantity, unit_price) values (3, ` + order + `, 2, '` + item + `', 5, 0)`
	}
	const move = `update public.order_lines set order_id = 1002 where order_line_id = 3`
	const tableLock = `lock table public.order_lines in exclusive mode`
	const moved = "3|1002|2|C-300|5.00|0.00||v1"

	exec1 := func(t *testing.T, q interface {
		Exec(string, ...any) (sql.Result, error)
	}, statements []string) {
		t.Helper()
		for _, s := range statements {
			result, err := q.Exec(s)
			if err != nil {
				t.Fatal(err)
			}
			if n, _ := result.RowsAffected(); n != 1 {
				t.Fatalf("%s changed %d rows", s, n)
			}
		}
	}

	// blocked holds a lock, waits until the Host's UPDATE waits on it, commits.
	// With tableLock the changes run only after the UPDATE is already waiting.
	blocked := func(t *testing.T, lock string, statements []string) claude03Answer {
		t.Helper()
		reset(t)
		if got := strings.Join(normalStartSnapshot(t, db), "\n"); got != rows(seedLine3) {
			t.Fatalf("seed state differs:\n%s", got)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		var blockerPID int
		if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&blockerPID); err != nil {
			t.Fatal(err)
		}
		if lock != "" {
			if _, err := tx.Exec(lock); err != nil {
				t.Fatal(err)
			}
		} else {
			exec1(t, tx, statements)
		}
		done := make(chan claude03Answer, 1)
		go func() { done <- save("3", "25", "0") }()

		var pid int
		var started string
		var query, waitType, waitEvent, xmin, waiting string
		deadline := time.Now().Add(20 * time.Second)
		for {
			err := db.QueryRow(`select a.pid, a.query, coalesce(a.wait_event_type,''), coalesce(a.wait_event,''), coalesce(a.backend_xmin::text,'none'),
				(select string_agg(l.locktype||':'||l.mode||coalesce(':'||l.relation::regclass::text,''), ',') from pg_locks l where l.pid = a.pid and not l.granted), a.backend_start::text
				from pg_stat_activity a where a.datname = current_database() and $1::int = any(pg_blocking_pids(a.pid))`,
				blockerPID).Scan(&pid, &query, &waitType, &waitEvent, &xmin, &waiting, &started)
			if err == nil {
				break
			}
			if err != sql.ErrNoRows {
				t.Fatal(err)
			}
			select {
			case early := <-done:
				t.Fatalf("the save answered before anything blocked: %d %s %v", early.status, early.raw, early.err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("no statement became blocked by the blocker")
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Logf("blocked wait=%s/%s not-granted=%s backend_xmin=%s backend_start=%s\nBLOCKED SQL: %s", waitType, waitEvent, waiting, xmin, started, query)
		if !strings.HasPrefix(strings.ToLower(query), "update ") {
			t.Fatalf("the blocked statement is not an UPDATE: %s", query)
		}
		select {
		case early := <-done:
			t.Fatalf("the save answered while its UPDATE should be blocked: %d %s", early.status, early.raw)
		case <-time.After(300 * time.Millisecond):
		}
		if during := strings.Join(normalStartSnapshot(t, db), "\n"); during != rows(seedLine3) {
			t.Fatalf("committed state while blocked differs from the seed:\n%s", during)
		}
		if lock != "" {
			exec1(t, tx, statements)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got
	}

	sequential := func(t *testing.T, statements ...string) claude03Answer {
		t.Helper()
		reset(t)
		exec1(t, db, statements)
		got := save("3", "25", "0")
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got
	}

	// check compares against the safe expectation; wantLine3 "" means absent.
	check := func(t *testing.T, name string, got claude03Answer, wantApplied bool, wantLine3 string) {
		t.Helper()
		after := normalStartSnapshot(t, db)
		line3 := "absent"
		for _, l := range after {
			if strings.HasPrefix(l, "3|") {
				line3 = l
			}
		}
		t.Logf("RESULT %s | HTTP %d | body=%s | row3=%s", name, got.status, got.raw, line3)
		want := rows(wantLine3)
		if wantLine3 == "" {
			want = strings.Replace(want, "\n\n", "\n", 1)
		}
		if applied := got.status == http.StatusOK && got.answer.Status == "applied"; applied != wantApplied {
			t.Errorf("applied=%v, safe expectation applied=%v", applied, wantApplied)
		}
		if full := strings.Join(after, "\n"); full != want {
			t.Errorf("rows differ from safe expectation:\n got:\n%s\nwant:\n%s", full, want)
		}
	}

	t.Run("A0_table_lock_control", func(t *testing.T) {
		check(t, "A0", blocked(t, tableLock, nil), true, "3|1001|2|C-300|5.00|25.00||v2")
	})
	t.Run("A1_delete_reinsert_under_row_lock", func(t *testing.T) {
		check(t, "A1", blocked(t, "", []string{del, ins("1002", "C-300")}), false, moved)
	})
	t.Run("A2_delete_reinsert_before_update_starts", func(t *testing.T) {
		check(t, "A2", blocked(t, tableLock, []string{del, ins("1002", "C-300")}), false, moved)
	})
	t.Run("A3_reinsert_same_order_other_item", func(t *testing.T) {
		check(t, "A3", sequential(t, del, ins("1001", "X-999")), false, "3|1001|2|X-999|5.00|0.00||v1")
	})
	t.Run("A4_reinsert_other_order_before_send", func(t *testing.T) {
		got := sequential(t, del, ins("1002", "C-300"))
		check(t, "A4", got, false, moved)
		if got.status != http.StatusForbidden || got.answer.Code != "TARGET_OUT_OF_SCOPE" {
			t.Errorf("status %d code %q, want 403 TARGET_OUT_OF_SCOPE", got.status, got.answer.Code)
		}
	})
	t.Run("A5_move_table_lock", func(t *testing.T) {
		check(t, "A5", blocked(t, tableLock, []string{move}), false, moved)
	})
	t.Run("A7_delete_under_row_lock", func(t *testing.T) {
		check(t, "A7", blocked(t, "", []string{del}), false, "")
	})
	t.Run("A6_move_repeatable_read_default", func(t *testing.T) {
		var name string
		var preset int
		if err := db.QueryRow(`select current_database(), (select count(*) from pg_db_role_setting s join pg_database d on d.oid = s.setdatabase where d.datname = current_database())`).Scan(&name, &preset); err != nil {
			t.Fatal(err)
		}
		if preset != 0 {
			t.Fatalf("database already has settings; refusing to overwrite")
		}
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		// New sessions only: drop every other session so both pools reconnect.
		reconnect := func() {
			db.SetMaxIdleConns(0) // the pool must not reuse a session that predates ALTER
			if _, err := db.Exec(`select pg_terminate_backend(pid) from pg_stat_activity where datname = current_database() and backend_type = 'client backend' and pid <> pg_backend_pid()`); err != nil {
				t.Fatal(err)
			}
			time.Sleep(1500 * time.Millisecond)
		}
		if _, err := db.Exec(`alter database ` + quoted + ` set default_transaction_isolation = 'repeatable read'`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec(`alter database ` + quoted + ` reset default_transaction_isolation`); err != nil {
				t.Error(err)
			}
			reconnect()
		})
		reconnect()
		var level string
		if err := db.QueryRow(`show default_transaction_isolation`).Scan(&level); err != nil || level != "repeatable read" {
			t.Fatalf("default isolation = %q %v", level, err)
		}
		var now string
		if err := db.QueryRow(`select clock_timestamp()::text`).Scan(&now); err != nil {
			t.Fatal(err)
		}
		t.Logf("new session default_transaction_isolation=%s at %s (Host backend_start must be later)", level, now)
		check(t, "A6", blocked(t, "", []string{move}), false, moved)
	})
}

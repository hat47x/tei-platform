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

type scopeRaceAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}

// A second transaction moves or replaces an in-scope line while the Host's save
// is between its scope SELECT and its UPDATE. The window is held open with
// PostgreSQL row locking. The candidate binds the verified order to the same
// UPDATE condition, so neither an order change that leaves the business version
// alone nor a delete of the line and re-create of the same key under another
// order applies the save. Every expected row below was written by hand before
// the first run.
func TestScopeRaceBetweenScopeSelectAndUpdate(t *testing.T) {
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
	hostBinary := filepath.Join(t.TempDir(), "first-web-target.exe")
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

	cli := filepath.Join(t.TempDir(), "tei.exe")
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
	save := func(lineID, newPrice, oldPrice string) scopeRaceAnswer {
		raw, err := json.Marshal(map[string]any{
			"order_line_id": lineID, "unit_price": newPrice,
			"expected": map[string]string{"unit_price": oldPrice}, "expectedVersion": "1",
		})
		if err != nil {
			return scopeRaceAnswer{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
		if err != nil {
			return scopeRaceAnswer{err: err}
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: "editor", PrincipalID: "principal-editor",
		})
		if err != nil {
			return scopeRaceAnswer{err: err}
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return scopeRaceAnswer{err: err}
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		got := scopeRaceAnswer{status: response.StatusCode, raw: strings.TrimSpace(string(body)), err: err}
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

	// blocked runs one save while blockerSQL holds the row lock of line 3.
	blocked := func(t *testing.T, blockerSQL string, commit bool) scopeRaceAnswer {
		t.Helper()
		reset(t)
		if got := strings.Join(normalStartSnapshot(t, db), "\n"); got != rows(seedLine3) {
			t.Fatalf("seed state differs:\n%s", got)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		var blockerPID int
		if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&blockerPID); err != nil {
			t.Fatal(err)
		}
		result, err := tx.Exec(blockerSQL)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := result.RowsAffected(); n != 1 {
			t.Fatalf("blocker changed %d rows", n)
		}
		done := make(chan scopeRaceAnswer, 1)
		go func() { done <- save("3", "25", "0") }()

		var pid int
		var query, waitType, waitEvent string
		deadline := time.Now().Add(20 * time.Second)
		for {
			err := db.QueryRow(`select pid, query, coalesce(wait_event_type,''), coalesce(wait_event,'')
				from pg_stat_activity where datname = current_database() and $1::int = any(pg_blocking_pids(pid))`,
				blockerPID).Scan(&pid, &query, &waitType, &waitEvent)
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
		t.Logf("blocked pid=%d blocker pid=%d wait=%s/%s\nBLOCKED SQL: %s", pid, blockerPID, waitType, waitEvent, query)
		if !strings.HasPrefix(strings.ToLower(query), "update ") {
			t.Fatalf("the blocked statement is not an UPDATE: %s", query)
		}
		select {
		case early := <-done:
			t.Fatalf("the save answered while its UPDATE should be blocked: %d %s", early.status, early.raw)
		case <-time.After(300 * time.Millisecond):
		}
		during := strings.Join(normalStartSnapshot(t, db), "\n")
		if during != rows(seedLine3) {
			t.Fatalf("committed state while blocked differs from the seed:\n%s", during)
		}
		t.Logf("committed line 3 while blocked: %s", normalStartSnapshot(t, db)[2])
		if commit {
			err = tx.Commit()
		} else {
			err = tx.Rollback()
		}
		if err != nil {
			t.Fatal(err)
		}
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got
	}

	report := func(t *testing.T, got scopeRaceAnswer) string {
		t.Helper()
		after := normalStartSnapshot(t, db)
		t.Logf("HTTP %d body=%s", got.status, got.raw)
		t.Logf("line 3 before: %s", seedLine3)
		t.Logf("line 3 after:  %s", after[2])
		t.Logf("all rows after:\n%s", strings.Join(after, "\n"))
		return strings.Join(after, "\n")
	}

	t.Run("1_moved_version_unchanged", func(t *testing.T) {
		got := blocked(t, `update public.order_lines set order_id = 1002 where order_line_id = 3`, true)
		after := report(t, got)
		if got.status != http.StatusConflict || got.answer.Code != "SAVE_EXPECTED_STATE_CONFLICT" || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Errorf("a line that left scope order 1001: status %d code %q conflict %q, want 409 SAVE_EXPECTED_STATE_CONFLICT/expected-state",
				got.status, got.answer.Code, got.answer.Conflict)
		}
		if want := rows("3|1002|2|C-300|5.00|0.00||v1"); after != want {
			t.Errorf("UNSAFE rows:\n got:\n%s\nwant:\n%s", after, want)
		}
	})
	t.Run("2_moved_version_raised", func(t *testing.T) {
		got := blocked(t, `update public.order_lines set order_id = 1002, row_version = row_version + 1 where order_line_id = 3`, true)
		after := report(t, got)
		if got.status != http.StatusConflict {
			t.Errorf("status %d, want 409", got.status)
		}
		if want := rows("3|1002|2|C-300|5.00|0.00||v2"); after != want {
			t.Errorf("rows:\n got:\n%s\nwant:\n%s", after, want)
		}
	})
	t.Run("3_blocker_rolls_back", func(t *testing.T) {
		got := blocked(t, `update public.order_lines set order_id = 1002 where order_line_id = 3`, false)
		after := report(t, got)
		if got.status != http.StatusOK || got.answer.Status != "applied" {
			t.Errorf("status %d %q, want 200 applied", got.status, got.answer.Status)
		}
		if want := rows("3|1001|2|C-300|5.00|25.00||v2"); after != want {
			t.Errorf("rows:\n got:\n%s\nwant:\n%s", after, want)
		}
	})
	t.Run("4_control_other_order_no_concurrency", func(t *testing.T) {
		reset(t)
		got := save("4", "125", "100")
		if got.err != nil {
			t.Fatal(got.err)
		}
		after := report(t, got)
		if got.status != http.StatusForbidden || got.answer.Code != "TARGET_OUT_OF_SCOPE" {
			t.Errorf("status %d code %q, want 403 TARGET_OUT_OF_SCOPE", got.status, got.answer.Code)
		}
		if want := rows(seedLine3); after != want {
			t.Errorf("rows:\n got:\n%s\nwant:\n%s", after, want)
		}
	})
	t.Run("5_deleted_and_recreated_under_another_order_with_the_same_version", func(t *testing.T) {
		got := blocked(t, `with deleted as (
			delete from public.order_lines where order_line_id = 3 returning *
		)
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on, row_version)
		select order_line_id, 1002, line_number, item_code, quantity, unit_price, shipped_on, row_version
		from deleted`, true)
		after := report(t, got)
		if got.status != http.StatusConflict || got.answer.Code != "SAVE_EXPECTED_STATE_CONFLICT" || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Errorf("a re-created line under another order: status %d code %q conflict %q, want 409 SAVE_EXPECTED_STATE_CONFLICT/expected-state",
				got.status, got.answer.Code, got.answer.Conflict)
		}
		if want := rows("3|1002|2|C-300|5.00|0.00||v1"); after != want {
			t.Errorf("UNSAFE rows:\n got:\n%s\nwant:\n%s", after, want)
		}
	})
}

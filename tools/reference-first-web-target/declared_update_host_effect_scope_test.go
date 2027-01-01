//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// The Host already has one effect-time authorization entry that takes the
// authenticated subject and the concrete target resource ("order/<id>"). This
// example composes the declared update through that same entry and confirms
// that the server-confirmed order target arrives there. It does not add a
// second permission evaluator.
func TestTheDeclaredUpdatePassesTheConfirmedTargetToTheHostEffectEntry(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	var seenSubject, seenResource string
	hostEffect := func(_ context.Context, subjectID, resourceID string) error {
		seenSubject, seenResource = subjectID, resourceID
		return nil
	}
	wiring, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, hostEffect, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)
	body, err := json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1",
		"workspaceRevision": revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+wiring.Route, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
	issued, err := csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(raw, &answer)
	if response.StatusCode != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("declared update through the Host effect entry: %d %s", response.StatusCode, raw)
	}
	if seenSubject != "subject-order-editor" || seenResource != "order/1001" {
		t.Fatalf("existing hostEffect entry received subject=%q resource=%q, want subject-order-editor / order/1001", seenSubject, seenResource)
	}
}

func TestDeclaredUpdateScopeValuesUseTheDeclaredOrderRelation(t *testing.T) {
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatal(err)
	}
	target, err := capabilityEffectData(loaded.World, core.CanonicalID(update.Capability))
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i := range loaded.World.Persistence {
		if loaded.World.Persistence[i].SemanticData == target {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("no persistence mapping for %s", target)
	}
	base := loaded.World.Persistence[index]
	expectBound := func(t *testing.T, world workspace.Result) {
		t.Helper()
		got, err := declaredUpdateScopeValues(world.World, update, "1001")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[core.CanonicalID("sales.order.order_id")] != "1001" {
			t.Fatalf("scope values=%v, want sales.order.order_id=1001", got)
		}
	}

	t.Run("declared relation and source attribute", func(t *testing.T) {
		expectBound(t, loaded)
	})

	t.Run("another relation with the same trailing name is ignored", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage = append(mapping.RelationStorage, persistence.RelationStorageMapping{
			Relation: "shipping.order.lines",
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: "shipping.order.order_id", Column: "shipping_order_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		})
		mapping.RelationStorage = append(mapping.RelationStorage, persistence.RelationStorageMapping{
			Relation: "sales.order.returns",
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: "sales.order.order_id", Column: "return_order_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		})
		world.World.Persistence[index] = mapping
		expectBound(t, world)
	})

	t.Run("different relation ID is not the order relation", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage[0].Relation = "shipping.order.lines"
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "no relation storage") {
			t.Fatalf("err=%v, want the missing order relation refused", err)
		}
	})

	t.Run("missing relation storage", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = nil
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "no relation storage") {
			t.Fatalf("err=%v, want missing relation storage refused", err)
		}
	})

	t.Run("multiple relation storage entries are ambiguous", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage = append(mapping.RelationStorage, base.RelationStorage[0])
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "2 relation storage entries") {
			t.Fatalf("err=%v, want duplicate relation storage refused", err)
		}
	})

	t.Run("missing declared source attribute", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage[0].Components = []persistence.RelationStorageComponentMapping{{
			SourceAttribute: "sales.order.customer_id", Column: "customer_id",
			Storage: persistence.StorageInt64, Nullability: persistence.Required,
		}}
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "has no component") {
			t.Fatalf("err=%v, want missing source attribute refused", err)
		}
	})

	t.Run("multiple components for the source attribute are ambiguous", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		storage := base.RelationStorage[0]
		storage.Components = append(append([]persistence.RelationStorageComponentMapping(nil), storage.Components...), storage.Components[0])
		mapping.RelationStorage[0] = storage
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "2 components") {
			t.Fatalf("err=%v, want multiple components refused", err)
		}
	})
}

type scopeRaceAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}

// A second transaction moves or replaces an in-scope line while the Host's save
// is between its scope SELECT and its UPDATE. The window is held open with
// PostgreSQL row locking.
//
// Test 1 and the guarded test's "scope-only change" subtest are the behavioral
// evidence for the scope predicate in the same UPDATE. After the other
// transaction commits, Test 1 still has the same key, mutable expected value
// and version; the scope-only subtest additionally has the same source state
// and NULL guard expectation. Only the order_id condition can reject those
// writes. Test 5 replaces the row under another order; it checks that the save
// does not overwrite the re-created row, but does not by itself prove that the
// scope predicate is present. When the row an UPDATE is waiting for is deleted,
// PostgreSQL reports zero updated rows even without an order_id condition. Test
// 2 likewise has an independent version predicate. Every expected row below was
// written by hand before the first run.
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
		var query, waitType, waitEvent, other string
		deadline := time.Now().Add(20 * time.Second)
		for {
			err := db.QueryRow(`select pid, query, coalesce(wait_event_type,''), coalesce(wait_event,'')
				from pg_stat_activity where datname = current_database() and $1::int = any(pg_blocking_pids(pid))`,
				blockerPID).Scan(&pid, &query, &waitType, &waitEvent)
			if err == nil && waitsOnTheRow(query) {
				break
			}
			if err == nil {
				// The activity snapshot is older than the lock check, so it can still
				// show the statement that ran before. Look again.
				other = query
			} else if err != sql.ErrNoRows {
				t.Fatal(err)
			}
			select {
			case early := <-done:
				t.Fatalf("the save answered before anything blocked: %d %s %v", early.status, early.raw, early.err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("neither the UPDATE nor the row lock before it became blocked; last other blocked statement: %q", other)
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Logf("blocked pid=%d blocker pid=%d wait=%s/%s\nBLOCKED SQL: %s", pid, blockerPID, waitType, waitEvent, query)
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
	// This is an overwrite control, not isolated evidence of the scope
	// condition: after the waited-on row is deleted, PostgreSQL returns zero
	// affected rows for the UPDATE even if it does not compare order_id.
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

const (
	scopeGuardOperation = "order_entry.cancel_line_reference"
	scopeGuardAction    = "order_entry.cancel_line_reference"
	scopeGuardRoute     = "/order-lines/cancel-reference"
	scopeGuardRule      = "sales.order_line.cancel_without_payment_instruction"
	scopeGuardPayment   = "sales.order_line.payment_instruction_no"
	scopeGuardStatus    = "sales.order_line.status"
)

// normalStartLineGuardedWorkspace adds a public-model transition on the
// already relation-stored order line: approved -> cancelled, fixed target from
// the transition, and one Requires guard on a nullable line column. The key is
// order_line_id and the order scope remains the existing relation storage
// sales.order.order_id -> order_id. No new declaration syntax is introduced.
func normalStartLineGuardedWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
	edit := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/order.tei",
		"    attribute version type std.integer\n}",
		"    attribute version type std.integer\n    attribute status type sales.order_status\n    attribute payment_instruction_no type std.code\n}")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.version -> row_version storage int64 required\n",
		"    column sales.order_line.version -> row_version storage int64 required\n    column sales.order_line.status -> line_status storage varchar required\n    column sales.order_line.payment_instruction_no -> payment_instruction_no storage varchar optional\n")
	edit("databases/sales-core/contracts/order-line.tei",
		"    write sales.order_line.unit_price\n",
		"    write sales.order_line.unit_price\n    write sales.order_line.status\n")
	write("semantic/sales/line-guard.tei.md", "# Order line cancellation guard\n\n```tei\nnamespace sales\n\nrule "+scopeGuardRule+":\n    "+scopeGuardPayment+" is sales.line_is_absent\n```\n")
	write("semantic/sales/line-cancel-actions.tei", `namespace sales

capability sales.order_line.cancel_reference {
    input order_line_id sales.order_line_id
    input status sales.order_status
    outcome cancelled sales.order_line
    effect update sales.order_line
}
`)
	write("applications/order-entry/patterns/line-cancel-record.tei", `pattern order_entry.line_cancel_record record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        command sales.order_line.cancel_reference {
            input order_line_id sales.order_line.order_line_id
            input status sales.order_line.status
        }
    }
}
`)
	write("applications/order-entry/patterns/cancel-line-reference.tei", `pattern order_entry.cancel_line_reference command {
    capability sales.order_line.cancel_reference
    transition sales.order_line.status from approved -> cancelled requires `+scopeGuardRule+`
    interaction {
        command sales.order_line.cancel_reference {
            input order_line_id sales.order_line.order_line_id
            input status sales.order_line.status
            bind http-api {
                route "`+scopeGuardRoute+`"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/cancel-line-reference.tei",
		"realize sales.order_line.cancel_reference with custom go\n")
	return root
}

func scopeGuardLineSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`select order_line_id||'|'||order_id||'|'||line_status||'|'||coalesce(payment_instruction_no,'NULL')||'|v'||row_version from public.order_lines order by order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type scopeGuardAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}

func scopeGuardRequest(t *testing.T, fixture guardWiringFixture, serverURL string, body map[string]any) *http.Request {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, serverURL+fixture.update.Route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, fixture.sessionKey, "editor"))
	issued, err := fixture.csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	return request
}

func scopeGuardDo(request *http.Request) scopeGuardAnswer {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return scopeGuardAnswer{err: err}
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	out := scopeGuardAnswer{status: response.StatusCode, raw: strings.TrimSpace(string(payload)), err: err}
	_ = json.Unmarshal(payload, &out.answer)
	return out
}

// TestTheOrderLineScopeAndGuardShareTheSameAtomicUpdate builds a guarded,
// versioned transition on sales.order_line through the existing public model.
// Its UPDATE must carry the complete line key, old source state, business
// version, both typed expected-state columns (the NULL guard read and the
// relation-stored order scope), and advance only the fixed transition target.
func TestTheOrderLineScopeAndGuardShareTheSameAtomicUpdate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	for _, statement := range []string{
		`alter table public.order_lines add column line_status varchar not null default 'approved'`,
		`alter table public.order_lines add column payment_instruction_no varchar`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	root := normalStartLineGuardedWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(scopeGuardOperation))
	if err != nil {
		t.Fatal(err)
	}
	if update.Transition == nil || update.Transition.Attribute != scopeGuardStatus ||
		update.Transition.From != "approved" || update.Transition.To != "cancelled" ||
		len(update.Transition.Requires) != 1 || update.Transition.Requires[0] != scopeGuardRule {
		t.Fatalf("derived guarded transition=%+v, want approved -> cancelled with %s", update.Transition, scopeGuardRule)
	}
	if !update.Versioned || len(update.Key) != 1 || update.Key[0] != "order_line_id" ||
		update.Route != scopeGuardRoute {
		t.Fatalf("derived update=%+v, want versioned order_line_id route %s", update, scopeGuardRoute)
	}
	scopeValues, err := declaredUpdateScopeValues(loaded.World, update, "1001")
	if err != nil || len(scopeValues) != 1 || scopeValues[core.CanonicalID("sales.order.order_id")] != "1001" {
		t.Fatalf("derived scope=%v err=%v, want sales.order.order_id=1001", scopeValues, err)
	}

	fixture := buildGuardWiring(t, root, scopeGuardOperation, scopeGuardAction, db, nil)
	if fixture.update.TransitionGuardReads == nil || len(fixture.update.TransitionGuardReads) != 1 ||
		fixture.update.TransitionGuardReads[0] != core.CanonicalID(scopeGuardPayment) {
		t.Fatalf("guard reads=%v, want %s", fixture.update.TransitionGuardReads, scopeGuardPayment)
	}
	server := httptest.NewServer(fixture.wiring.Handler)
	t.Cleanup(server.Close)
	independent := guardIndependentDB(t)

	reset := func(t *testing.T) {
		t.Helper()
		if _, err := db.Exec(`update public.order_lines set order_id=1001, line_status='approved', payment_instruction_no=null, row_version=1 where order_line_id=3`); err != nil {
			t.Fatal(err)
		}
	}
	body := func(version string) map[string]any {
		return map[string]any{"order_line_id": "3", "expectedVersion": version, "workspaceRevision": fixture.revision}
	}
	unchanged := func(t *testing.T, label string, want []string) {
		t.Helper()
		got := scopeGuardLineSnapshot(t, db)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("%s changed the wrong rows:\n got:\n%s\nwant:\n%s", label, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	replacedLine := func(before []string, line string) []string {
		want := append([]string(nil), before...)
		want[2] = line
		return want
	}

	t.Run("positive control applies once and advances the fixed target", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got := scopeGuardDo(scopeGuardRequest(t, fixture, server.URL, body("1")))
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.status != http.StatusOK || got.answer.Status != "applied" {
			t.Fatalf("positive guarded scoped transition: status=%d body=%s", got.status, got.raw)
		}
		unchanged(t, "positive guarded scoped transition", replacedLine(before, "3|1001|cancelled|NULL|v2"))
	})

	t.Run("old version conflicts before guard or scope can write", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got := scopeGuardDo(scopeGuardRequest(t, fixture, server.URL, body("0")))
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("old version: status=%d body=%s, want 409 row-version", got.status, got.raw)
		}
		unchanged(t, "old version", before)
	})

	blocker := func(t *testing.T, blockerSQL, version string) (scopeGuardAnswer, string) {
		t.Helper()
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := independent.BeginTx(ctx, nil)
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
			t.Fatalf("blocker changed %d rows, want 1", n)
		}
		done := make(chan scopeGuardAnswer, 1)
		request := scopeGuardRequest(t, fixture, server.URL, body(version))
		go func() { done <- scopeGuardDo(request) }()

		var pid int
		var query, waitType, waitEvent, other string
		deadline := time.Now().Add(20 * time.Second)
		for {
			err := db.QueryRow(`select pid, query, coalesce(wait_event_type,''), coalesce(wait_event,'')
				from pg_stat_activity where datname = current_database() and $1::int = any(pg_blocking_pids(pid))`,
				blockerPID).Scan(&pid, &query, &waitType, &waitEvent)
			if err == nil && waitsOnTheRow(query) {
				break
			}
			if err == nil {
				// The activity snapshot is older than the lock check, so it can still
				// show the statement that ran before. Look again.
				other = query
			} else if err != sql.ErrNoRows {
				t.Fatal(err)
			}
			select {
			case early := <-done:
				t.Fatalf("the save answered before its UPDATE blocked: status=%d body=%s err=%v", early.status, early.raw, early.err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("neither the UPDATE nor the row lock before it became blocked; last other blocked statement: %q", other)
			}
			time.Sleep(20 * time.Millisecond)
		}
		select {
		case early := <-done:
			t.Fatalf("the save answered while its UPDATE was blocked: status=%d body=%s", early.status, early.raw)
		case <-time.After(300 * time.Millisecond):
		}
		unchanged(t, "blocked save before the blocker commits", before)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got, query
	}

	// Pin the SQL predicates as well as the outcomes: scope removal must fail
	// this assertion in every subtest, even where another condition would also
	// refuse the write. The scope-only change subtest is the behavioral
	// counterexample that relies on the scope predicate alone.
	checkConditions := func(t *testing.T, query string) {
		t.Helper()
		compact := strings.Join(strings.Fields(query), " ")
		for _, condition := range []string{
			`"order_line_id" = $`,
			`"order_id" = $`,
			`"payment_instruction_no" is null`,
			`"line_status" = $`,
			`"row_version" = $`,
		} {
			if !strings.Contains(compact, condition) {
				t.Fatalf("the waiting guarded/scoped UPDATE lacks %s: %s", condition, query)
			}
		}
	}

	t.Run("guard-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set payment_instruction_no='PI-100' where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("guard-only change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "guard-only change", replacedLine(before, "3|1001|approved|PI-100|v1"))
	})

	t.Run("stored source-state change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set line_status='draft' where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("source-state change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "source-state change", replacedLine(before, "3|1001|draft|NULL|v1"))
	})

	t.Run("scope-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set order_id=1002 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("scope-only change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "scope-only change", replacedLine(before, "3|1002|approved|NULL|v1"))
	})

	t.Run("both guard and scope changes by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set payment_instruction_no='PI-100', order_id=1002 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("guard and scope change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "guard and scope change", replacedLine(before, "3|1002|approved|PI-100|v1"))
	})

	t.Run("version-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set row_version=2 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("version-only change: status=%d body=%s, want 409 row-version", got.status, got.raw)
		}
		unchanged(t, "version-only change", replacedLine(before, "3|1001|approved|NULL|v2"))
	})
}

// waitsOnTheRow recognizes the two statements of a save that may wait for the
// row: the UPDATE, and the row lock before it. Both carry the same WHERE, so the
// caller checks the same conditions on either.
func waitsOnTheRow(query string) bool {
	query = strings.ToLower(query)
	return strings.HasPrefix(query, "update ") || strings.HasSuffix(query, "for no key update")
}

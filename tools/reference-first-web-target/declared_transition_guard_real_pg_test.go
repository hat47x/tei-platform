//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	guardCancelOperation  = "order_entry.cancel_order_reference"
	guardCancelAction     = "order_entry.cancel_order_reference"
	guardCancelRoute      = "/orders/cancel-reference"
	guardRuleID           = "sales.order.cancel_without_payment_instruction"
	guardPaymentAttribute = "sales.order.payment_instruction_no"
)

// normalStartGuardedWorkspace is the public independent composition with two
// explicit actions: approve_order_reference (no Requires) and
// cancel_order_reference (approved -> cancelled, Requires one presence guard on
// the already selected builtin sales.line_is_absent -> tei.presence.is-absent).
// The guard attribute is optional. When mapPayment is false it is declared in
// the semantic Data but not mapped to a stored column, so the guard read is
// not fetched.
func normalStartGuardedWorkspace(t *testing.T, mapPayment bool) string {
	t.Helper()
	root := normalStartTransitionWorkspace(t)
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
		"    attribute version type std.integer\n    relation customer",
		"    attribute version type std.integer\n    attribute payment_instruction_no type std.code\n    relation customer")
	if mapPayment {
		edit("databases/sales-core/persistence/order.tei",
			"    column sales.order.version -> row_version storage int64 required\n",
			"    column sales.order.version -> row_version storage int64 required\n    column sales.order.payment_instruction_no -> payment_instruction_no storage varchar optional\n")
	}
	write("semantic/sales/order-guard.tei.md", "# Order cancellation guard\n\n```tei\nnamespace sales\n\nrule sales.order.cancel_without_payment_instruction:\n  sales.order.payment_instruction_no is sales.line_is_absent\n```\n")
	write("semantic/sales/order-cancel-actions.tei", `namespace sales

capability sales.order.cancel_reference {
    input order_id sales.order_id
    input status sales.order_status
    outcome cancelled sales.order
    effect update sales.order
}
`)
	write("applications/order-entry/patterns/order-cancel-record.tei", `pattern order_entry.order_cancel_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.cancel_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	write("applications/order-entry/patterns/cancel-order-reference.tei", `pattern order_entry.cancel_order_reference command {
    capability sales.order.cancel_reference
    transition sales.order.status from approved -> cancelled requires sales.order.cancel_without_payment_instruction
    interaction {
        command sales.order.cancel_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/cancel-reference"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/cancel-order-reference.tei", "realize sales.order.cancel_reference with custom go\n")
	return root
}

func guardIndependentDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	return db
}

// guardSnapshot reads every column of orders and order_lines through a
// connection that is not the Host's Store, as row JSON so no column is skipped.
func guardSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	orders, err := db.Query(`select 'order|'||row_to_json(o)::text from public.orders o order by o.order_id`)
	if err != nil {
		t.Fatal(err)
	}
	for orders.Next() {
		var line string
		if err := orders.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	orders.Close()
	rows, err := db.Query(`select 'line|'||row_to_json(l)::text from public.order_lines l order by l.order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	rows.Close()
	return out
}

// setGuardOrder puts order 1001 into the source state of cancel and sets the
// stored guard attribute. payment nil is SQL NULL; "" is an empty text value.
func setGuardOrder(t *testing.T, db *sql.DB, status string, payment any, version int) {
	t.Helper()
	var value any
	switch v := payment.(type) {
	case nil:
		value = nil
	case string:
		value = v
	default:
		t.Fatalf("unsupported payment value %T", payment)
	}
	if _, err := db.Exec(`update public.orders set status=$1, payment_instruction_no=$2, row_version=$3 where order_id=1001`, status, value, version); err != nil {
		t.Fatal(err)
	}
}

type guardWiringFixture struct {
	loaded     workspace.Result
	update     operations.DeclaredUpdate
	wiring     *declaredUpdateWiring
	sessionKey ed25519.PrivateKey
	csrfIssuer webcomposition.CSRFIssuer
	revision   string
	configPath string
	authzPath  string
}

func buildGuardWiring(t *testing.T, root string, operationID, actionID string, db *sql.DB, afterGuardRead func()) guardWiringFixture {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(operationID))
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, operationID, actionID)
	appendAuthorizationRule(t, authzPath, actionID)
	wiring, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, afterGuardRead, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return guardWiringFixture{
		loaded: loaded, update: update, wiring: wiring,
		sessionKey: sessionKey, csrfIssuer: csrfIssuer, revision: sourceindex.ModelRevision(index),
		configPath: configPath, authzPath: authzPath,
	}
}

func (f guardWiringFixture) send(t *testing.T, baseURL string, body map[string]any) (int, webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	return f.sendAs(t, "editor", baseURL, body)
}

func (f guardWiringFixture) sendAs(t *testing.T, subject, baseURL string, body map[string]any) (int, webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+f.update.Route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, f.sessionKey, subject))
	issued, err := f.csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: subject, PrincipalID: "principal-" + subject,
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
	defer response.Body.Close()
	rawResponse, _ := io.ReadAll(response.Body)
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(rawResponse, &answer)
	if answer.Status == "" {
		answer.Message = strings.TrimSpace(string(rawResponse))
	}
	return response.StatusCode, answer
}

// guardRows decodes the independent all-column snapshot into one map per row.
func guardRows(t *testing.T, db *sql.DB) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, entry := range guardSnapshot(t, db) {
		prefix, payload, ok := strings.Cut(entry, "|")
		if !ok {
			t.Fatalf("snapshot entry has no separator: %q", entry)
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(payload), &row); err != nil {
			t.Fatal(err)
		}
		key := prefix + "|"
		if prefix == "order" {
			key += fmt.Sprintf("%.0f", row["order_id"])
		} else {
			key += fmt.Sprintf("%.0f", row["order_line_id"])
		}
		out[key] = row
	}
	return out
}

func guardCopyRows(in map[string]map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for key, row := range in {
		copied := map[string]any{}
		for k, v := range row {
			copied[k] = v
		}
		out[key] = copied
	}
	return out
}

func TestTheDeclaredTransitionGuardIsDecidedFromTheStoredRowAndBoundToTheSameUpdate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, true)
	baseline := guardRows(t, independent)

	cancel := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
	if cancel.update.Transition == nil || len(cancel.update.Transition.Requires) != 1 ||
		cancel.update.Transition.Requires[0] != guardRuleID {
		t.Fatalf("cancel transition=%+v", cancel.update.Transition)
	}
	if len(cancel.update.TransitionGuards) != 1 || len(cancel.update.TransitionGuardReads) != 1 ||
		cancel.update.TransitionGuardReads[0] != guardPaymentAttribute {
		t.Fatalf("cancel guard projection=%+v reads=%v", cancel.update.TransitionGuards, cancel.update.TransitionGuardReads)
	}
	if len(cancel.update.Mutable) != 0 || len(cancel.update.FixedInputs) != 1 ||
		string(cancel.update.FixedInputs[0].Name) != "status" {
		t.Fatalf("cancel mutable=%v fixed=%+v", cancel.update.Mutable, cancel.update.FixedInputs)
	}
	approve := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil)
	if approve.update.Transition == nil || len(approve.update.Transition.Requires) != 0 || len(approve.update.TransitionGuardReads) != 0 {
		t.Fatalf("approval must stay unguarded: %+v", approve.update.Transition)
	}
	cancelServer := httptest.NewServer(cancel.wiring.Handler)
	t.Cleanup(cancelServer.Close)
	approveServer := httptest.NewServer(approve.wiring.Handler)
	t.Cleanup(approveServer.Close)

	cancelBody := func(version string) map[string]any {
		return map[string]any{"order_id": "1001", "expectedVersion": version, "workspaceRevision": cancel.revision}
	}
	assertUnchanged := func(label string, want map[string]map[string]any) {
		t.Helper()
		got := guardRows(t, independent)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s changed the database:\n got %v\nwant %v", label, got, want)
		}
	}

	t.Run("positive approval has no guard", func(t *testing.T) {
		setGuardOrder(t, db, "draft", nil, 1)
		before := guardRows(t, independent)
		code, answer := approve.send(t, approveServer.URL, map[string]any{
			"order_id": "1001", "expectedVersion": "1", "workspaceRevision": approve.revision,
		})
		if code != http.StatusOK || answer.Status != "applied" {
			t.Fatalf("approval: status=%d answer=%+v", code, answer)
		}
		want := guardCopyRows(before)
		want["order|1001"]["status"] = "approved"
		want["order|1001"]["row_version"] = float64(2)
		if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
			t.Fatalf("approval changed the wrong rows:\n got %v\nwant %v", got, want)
		}
	})

	t.Run("null text satisfies the presence guard", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		code, answer := cancel.send(t, cancelServer.URL, cancelBody("1"))
		if code != http.StatusOK || answer.Status != "applied" {
			t.Fatalf("null guard: status=%d answer=%+v", code, answer)
		}
		want := guardCopyRows(before)
		want["order|1001"]["status"] = "cancelled"
		want["order|1001"]["row_version"] = float64(2)
		if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
			t.Fatalf("null guard changed the wrong rows:\n got %v\nwant %v", got, want)
		}
	})

	t.Run("empty text is present and does not satisfy the guard", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "", 1)
		before := guardRows(t, independent)
		code, answer := cancel.send(t, cancelServer.URL, cancelBody("1"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("empty text guard: status=%d answer=%+v, want 422 TRANSITION_GUARD_NOT_SATISFIED", code, answer)
		}
		assertUnchanged("empty text guard", before)
	})

	t.Run("non-empty text does not satisfy the guard", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "PI-100", 1)
		before := guardRows(t, independent)
		code, answer := cancel.send(t, cancelServer.URL, cancelBody("1"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("present text guard: status=%d answer=%+v, want 422 TRANSITION_GUARD_NOT_SATISFIED", code, answer)
		}
		assertUnchanged("present text guard", before)
	})

	t.Run("a subject without the action grant is refused before the guard write", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		code, answer := cancel.sendAs(t, "viewer", cancelServer.URL, cancelBody("1"))
		if code != http.StatusForbidden {
			t.Fatalf("viewer guard request: status=%d answer=%+v, want 403", code, answer)
		}
		code, answer = cancel.sendAs(t, "viewer", cancelServer.URL, cancelBody("abc"))
		if code != http.StatusForbidden {
			t.Fatalf("viewer request with an unreadable version: status=%d answer=%+v, want 403", code, answer)
		}
		code, answer = cancel.sendAs(t, "viewer", cancelServer.URL, map[string]any{
			"order_id": "1001", "expectedVersion": "1", "bogus": "x",
		})
		if code != http.StatusForbidden {
			t.Fatalf("viewer request with an unknown field: status=%d answer=%+v, want 403", code, answer)
		}
		assertUnchanged("viewer guard request", before)
	})

	t.Run("stale version with a failing guard reports row-version first", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "PI-100", 2)
		before := guardRows(t, independent)
		code, answer := cancel.send(t, cancelServer.URL, cancelBody("1"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("stale version with failing guard: status=%d answer=%+v, want 409 row-version", code, answer)
		}
		assertUnchanged("stale version with failing guard", before)
		code, answer = cancel.send(t, cancelServer.URL, cancelBody("2"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("current version with failing guard: status=%d answer=%+v, want 422 TRANSITION_GUARD_NOT_SATISFIED", code, answer)
		}
		assertUnchanged("current version with failing guard", before)
	})

	t.Run("old row version is a row-version conflict", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		code, answer := cancel.send(t, cancelServer.URL, cancelBody("0"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("old version guard: status=%d answer=%+v, want 409 row-version", code, answer)
		}
		assertUnchanged("old version guard", before)
	})

	t.Run("old source state conflicts even when the guard is satisfied", func(t *testing.T) {
		setGuardOrder(t, db, "draft", nil, 1)
		before := guardRows(t, independent)
		for _, version := range []string{"1", "01"} {
			code, answer := cancel.send(t, cancelServer.URL, cancelBody(version))
			if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
				t.Fatalf("old source guard, version %q: status=%d answer=%+v, want 409 expected-state", version, code, answer)
			}
		}
		assertUnchanged("old source guard", before)
	})

	t.Run("a guard value changed before the save conflicts in the same update", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		changed := make(chan struct{}, 1)
		hook := func() {
			if _, err := independent.Exec(`update public.orders set payment_instruction_no='PI-100' where order_id=1001`); err != nil {
				t.Fatalf("change the guard with the independent connection: %v", err)
			}
			changed <- struct{}{}
		}
		raced := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, hook)
		server := httptest.NewServer(raced.wiring.Handler)
		t.Cleanup(server.Close)
		code, answer := raced.send(t, server.URL, map[string]any{
			"order_id": "1001", "expectedVersion": "1", "workspaceRevision": raced.revision,
		})
		select {
		case <-changed:
		default:
			t.Fatal("the guard-change hook did not run")
		}
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("guard changed before save: status=%d answer=%+v, want 409 expected-state", code, answer)
		}
		want := guardCopyRows(before)
		want["order|1001"]["payment_instruction_no"] = "PI-100"
		if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
			t.Fatalf("guard change conflict wrote the transition:\n got %v\nwant %v", got, want)
		}
	})

	if got := guardRows(t, independent); len(got) != len(baseline) {
		t.Fatalf("row count changed: got %d want %d", len(got), len(baseline))
	}

	// The row version is read as the UPDATE reads it (strconv.ParseInt), and a
	// stale version is answered only for a request that is itself valid.
	for _, tc := range []struct {
		name, payment, version string
		stored                 int
		extra                  map[string]any
		status                 int
		code, conflict         string
	}{
		{name: "leading zero is the stored version", version: "01", stored: 1, status: http.StatusOK},
		{name: "leading plus is the stored version", version: "+1", stored: 1, status: http.StatusOK},
		{name: "text is an input error", version: "abc", stored: 1, status: http.StatusBadRequest, code: "INVALID_COMMAND_INPUT"},
		{name: "stale with unknown field", version: "1", stored: 2, extra: map[string]any{"bogus": "x"}, status: http.StatusBadRequest, code: "INVALID_REQUEST"},
		{name: "stale with another target", version: "1", stored: 2, extra: map[string]any{"status": "draft"}, status: http.StatusUnprocessableEntity, code: "TRANSITION_TARGET_FIXED"},
		{name: "stale with failing guard", payment: "PI-100", version: "1", stored: 2, status: http.StatusConflict, code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: webcomposition.ConflictRowVersion},
		{name: "current with failing guard", payment: "PI-100", version: "2", stored: 2, status: http.StatusUnprocessableEntity, code: "TRANSITION_GUARD_NOT_SATISFIED"},
		{name: "current with unknown field and failing guard is an input error", payment: "PI-100", version: "2", stored: 2, extra: map[string]any{"bogus": "x"}, status: http.StatusBadRequest, code: "INVALID_REQUEST"},
		{name: "unreadable version and failing guard is an input error", payment: "PI-100", version: "abc", stored: 2, status: http.StatusBadRequest, code: "INVALID_COMMAND_INPUT"},
		{name: "overflowing version and failing guard is an input error", payment: "PI-100", version: "9223372036854775808", stored: 2, status: http.StatusBadRequest, code: "INVALID_COMMAND_INPUT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var payment any
			if tc.payment != "" {
				payment = tc.payment
			}
			setGuardOrder(t, db, "approved", payment, tc.stored)
			before := guardRows(t, independent)
			body := cancelBody(tc.version)
			for name, value := range tc.extra {
				body[name] = value
			}
			code, answer := cancel.send(t, cancelServer.URL, body)
			if code != tc.status || answer.Code != tc.code || answer.Conflict != tc.conflict {
				t.Errorf("status=%d answer=%+v, want %d %q %q", code, answer, tc.status, tc.code, tc.conflict)
			}
			want := guardCopyRows(before)
			if tc.status == http.StatusOK {
				want["order|1001"]["status"] = "cancelled"
				want["order|1001"]["row_version"] = float64(tc.stored + 1)
			}
			if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
				t.Fatalf("database:\n got %v\nwant %v", got, want)
			}
		})
	}
}

func TestTheDeclaredTransitionGuardRefusesAnUnfetchedRead(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, false) // declared attribute, no persistence mapping
	setGuardOrder(t, db, "approved", nil, 1)
	before := guardRows(t, independent)
	fixture := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
	if len(fixture.update.TransitionGuardReads) != 1 || fixture.update.TransitionGuardReads[0] != guardPaymentAttribute {
		t.Fatalf("guard reads=%v", fixture.update.TransitionGuardReads)
	}
	server := httptest.NewServer(fixture.wiring.Handler)
	t.Cleanup(server.Close)
	code, answer := fixture.send(t, server.URL, map[string]any{
		"order_id": "1001", "expectedVersion": "1", "workspaceRevision": fixture.revision,
	})
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_UNDECIDED" {
		t.Fatalf("unfetched guard: status=%d answer=%+v, want 422 TRANSITION_GUARD_UNDECIDED", code, answer)
	}
	if got := guardRows(t, independent); !reflect.DeepEqual(got, before) {
		t.Fatalf("unfetched guard changed the database: %v", got)
	}
}

type normalGuardChain struct {
	appURL     string
	hostStderr *bytes.Buffer
}

// startNormalGuardChain builds and starts the normal tei CLI generation and
// the normally started reference Host for the guard operation. This is the
// same process path as TestTheNormalReferenceHostCommandRunsTheDeclaredTransition...
// without an in-process handler.
func startNormalGuardChain(t *testing.T, fixture guardWiringFixture, root string) normalGuardChain {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	hostBinary := filepath.Join(t.TempDir(), "first-web-target")
	if runtime.GOOS == "windows" {
		hostBinary += ".exe"
	}
	buildHost := exec.Command("go", "build", "-o", hostBinary, "./tools/reference-first-web-target")
	buildHost.Dir = repo
	if out, err := buildHost.CombinedOutput(); err != nil {
		t.Fatalf("build the normal reference Host CLI: %v\n%s", err, out)
	}
	hostAddress := freeLoopbackAddress(t)
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", fixture.authzPath,
		"-serve-read-from-db",
		"-declared-update-config", fixture.configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var hostStderr bytes.Buffer
	host.Stderr = &hostStderr
	if err := host.Start(); err != nil {
		t.Fatalf("start the normal reference Host CLI: %v", err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_, _ = host.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+hostAddress+"/healthz", 25*time.Second, &hostStderr)

	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	buildCLI := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	buildCLI.Dir = repo
	if out, err := buildCLI.CombinedOutput(); err != nil {
		t.Fatalf("build the normal tei CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/guarded-transition-command-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", fixture.update.Operation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target guarded transition -operation: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal tei target did not answer an OK envelope: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatalf("read the CLI-generated guarded transition binary: %v", err)
	}
	operationSource, err := os.ReadFile(filepath.Join(dest, "operation.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(operationSource), `opTransitionInput = "status"`) ||
		!strings.Contains(string(operationSource), `opTransitionTo    = "cancelled"`) ||
		strings.Contains(string(operationSource), `opMutable = []string{"status"}`) {
		t.Fatalf("the generated operation did not bind the guarded transition target separately: %s", operationSource)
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
		"TEI_TARGET_HOST_URL=http://"+hostAddress,
	)
	app.Stderr = &hostStderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated guarded transition binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+appAddress+"/healthz", 20*time.Second, &hostStderr)
	return normalGuardChain{appURL: "http://" + appAddress, hostStderr: &hostStderr}
}

func TestTheNormalReferenceHostCommandEvaluatesTheDeclaredTransitionGuardFromTheStoredRow(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, true)
	fixture := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
	chain := startNormalGuardChain(t, fixture, root)
	body := func(version string) map[string]any {
		return map[string]any{"order_id": "1001", "expectedVersion": version}
	}
	assertUnchanged := func(label string, want map[string]map[string]any) {
		t.Helper()
		if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s changed the database:\n got %v\nwant %v", label, got, want)
		}
	}

	t.Run("empty text is present and fails the guard before any write", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "", 1)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("1"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("normal guarded POST empty text: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST empty text", before)
	})

	t.Run("non-empty text fails the guard before any write", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "PI-100", 1)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("1"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("normal guarded POST non-empty text: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST non-empty text", before)
	})

	t.Run("old row version conflicts before the guarded write", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("0"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("normal guarded POST old version: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST old version", before)
	})

	t.Run("stale version with a failing guard reports row-version first (normal CLI)", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "PI-100", 2)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("1"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("normal stale version with failing guard: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal stale version with failing guard", before)
		code, answer = fixture.send(t, chain.appURL, body("2"))
		if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
			t.Fatalf("normal current version with failing guard: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal current version with failing guard", before)
	})

	t.Run("invalid input is not reported as a failing guard (normal CLI)", func(t *testing.T) {
		setGuardOrder(t, db, "approved", "PI-100", 2)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("abc"))
		if code != http.StatusBadRequest || answer.Code != "INVALID_COMMAND_INPUT" {
			t.Fatalf("normal guarded POST unreadable version: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		code, answer = fixture.send(t, chain.appURL, map[string]any{
			"order_id": "1001", "expectedVersion": "2", "bogus": "x",
		})
		if code != http.StatusBadRequest || answer.Code != "INVALID_REQUEST" {
			t.Fatalf("normal guarded POST unknown field: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST invalid input", before)
	})

	t.Run("SQL NULL satisfies the guard and the real transition is applied", func(t *testing.T) {
		setGuardOrder(t, db, "approved", nil, 1)
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("1"))
		if code != http.StatusOK || answer.Status != "applied" {
			t.Fatalf("normal guarded POST: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		want := guardCopyRows(before)
		want["order|1001"]["status"] = "cancelled"
		want["order|1001"]["row_version"] = float64(2)
		if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
			t.Fatalf("normal guarded POST changed the wrong rows:\n got %v\nwant %v", got, want)
		}
	})

	t.Run("old source state still conflicts after a guarded success", func(t *testing.T) {
		// The previous subtest committed cancelled/version 2. The guard itself
		// is still satisfied (payment stays NULL), so this refuses on the
		// declared source state rather than on the guard.
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("2"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("normal guarded POST old source: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST old source", before)
	})

	t.Run("replaying the old version is a row-version conflict", func(t *testing.T) {
		before := guardRows(t, independent)
		code, answer := fixture.send(t, chain.appURL, body("1"))
		if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("normal guarded POST replayed version: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
		}
		assertUnchanged("normal guarded POST replayed version", before)
	})
}

func TestTheNormalReferenceHostCommandRefusesAGuardWhoseStoredReadWasNotFetched(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, false)
	fixture := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
	chain := startNormalGuardChain(t, fixture, root)
	setGuardOrder(t, db, "approved", nil, 1)
	before := guardRows(t, independent)
	code, answer := fixture.send(t, chain.appURL, map[string]any{"order_id": "1001", "expectedVersion": "1"})
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_UNDECIDED" {
		t.Fatalf("normal guarded POST unfetched read: status=%d answer=%+v stderr=%s", code, answer, chain.hostStderr.String())
	}
	if got := guardRows(t, independent); !reflect.DeepEqual(got, before) {
		t.Fatalf("normal unfetched guard changed the database: %v", got)
	}
}

func TestTheDeclaredTransitionGuardRefusesAnOperatorWithNoSelectedImplementation(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, true)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const selection = "  - operator: sales.line_is_absent\n    use: tei.presence.is-absent\n"
	if strings.Count(string(raw), selection) != 1 {
		t.Fatalf("manifest does not hold the line_is_absent selection once")
	}
	if err := os.WriteFile(manifest, []byte(strings.Replace(string(raw), selection, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	fixture := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
	server := httptest.NewServer(fixture.wiring.Handler)
	t.Cleanup(server.Close)
	setGuardOrder(t, db, "approved", nil, 1)
	before := guardRows(t, independent)
	code, answer := fixture.send(t, server.URL, map[string]any{
		"order_id": "1001", "expectedVersion": "1", "workspaceRevision": fixture.revision,
	})
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_GUARD_UNDECIDED" {
		t.Fatalf("unselected operator guard: status=%d answer=%+v, want 422 TRANSITION_GUARD_UNDECIDED", code, answer)
	}
	if got := guardRows(t, independent); !reflect.DeepEqual(got, before) {
		t.Fatalf("unselected operator guard changed the database: %v", got)
	}
}

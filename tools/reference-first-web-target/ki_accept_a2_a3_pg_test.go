//go:build !tei_order_only && !tei_repair_only

package main

// Independent acceptance tests for A2, A3 and the Host A control. Expected
// values come only from the handwritten expectations fixed before the repair. Database ki_a only.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/saveunit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

const (
	kiHeldOperation = "order_entry.approve_held_reference"
	kiApprove       = "sales.order.approve_reference"
)

func kiDB(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN unset")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "ki_a" {
		t.Fatal("confirmation must be ki_a")
	}
	db := guardIndependentDB(t)
	var name string
	if err := db.QueryRow(`select current_database()`).Scan(&name); err != nil || name != "ki_a" {
		t.Fatalf("database=%q err=%v", name, err)
	}
	normalStartLineTables(t, db)
	return db, guardIndependentDB(t)
}

// kiTwoSourceWorkspace adds a second transition with the same capability and the
// same fixed target but a different source state.
func kiTwoSourceWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartTransitionWorkspace(t)
	full := filepath.Join(root, "applications", "order-entry", "patterns", "approve-held-reference.tei")
	if err := os.WriteFile(full, []byte(`pattern order_entry.approve_held_reference command {
    capability sales.order.approve_reference
    transition sales.order.status from held -> approved
    interaction {
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/approve-held-reference"
                method post
                body json
            }
        }
    }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// kiInvoke binds the fixed target and states the old state the way the Host
// does: PostgresDataExecutor.FixedValues plus the Request's expectation.
func kiInvoke(t *testing.T, db *sql.DB, root, pattern string, oldState *string, typed bool) error {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	invoker := command.Invoker{
		World: loaded.World,
		Executor: command.PostgresDataExecutor{World: loaded.World, Store: store,
			FixedValues: map[core.CanonicalID]string{"sales.order.status": "approved"}},
		Authorizer: command.ReferenceAuthorizer{}, DurableStore: true,
	}
	request := command.Request{
		Application: "order_entry", Pattern: core.CanonicalID(pattern), Capability: kiApprove,
		Inputs: map[string]string{"order_id": "1001", "status": "approved", "expected_version": "1"},
	}
	if oldState != nil {
		if typed {
			request.ExpectedState = map[string]*string{"sales.order.status": oldState}
		} else {
			request.Inputs["expected:sales.order.status"] = *oldState
		}
	}
	_, err = invoker.Invoke(context.Background(), request)
	t.Logf("invoke pattern=%s old=%v typed=%v err=%v", pattern, deref(oldState), typed, err)
	return err
}

func deref(s *string) string {
	if s == nil {
		return "<none>"
	}
	return *s
}

func kiApplied(before map[string]map[string]any, target string) map[string]map[string]any {
	want := guardCopyRows(before)
	want["order|1001"]["status"] = target
	want["order|1001"]["row_version"] = float64(2)
	return want
}

func kiSame(t *testing.T, db *sql.DB, label string, want map[string]map[string]any) {
	t.Helper()
	if got := guardRows(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: rows differ\n got %v\nwant %v", label, got, want)
	}
}

func TestKiA2ExecutorPairMustMatchOneDeclaredTransition(t *testing.T) {
	db, independent := kiDB(t)
	single := normalStartTransitionWorkspace(t)
	double := kiTwoSourceWorkspace(t)
	s := func(v string) *string { return &v }
	const first, second = "order_entry.approve_order_reference", kiHeldOperation

	for _, tc := range []struct {
		name, root, pattern, stored string
		old                         *string
		typed, ok                   bool
	}{
		{"target only, source stored", single, first, "draft", nil, false, false},
		{"target only, other state stored", single, first, "cancelled", nil, false, false},
		{"single wrong pair (inputs)", single, first, "cancelled", s("cancelled"), false, false},
		{"single wrong pair (ExpectedState)", single, first, "cancelled", s("cancelled"), true, false},
		{"single correct pair control (inputs)", single, first, "draft", s("draft"), false, true},
		{"single correct pair control (ExpectedState)", single, first, "draft", s("draft"), true, true},
		{"two: first correct pair", double, first, "draft", s("draft"), false, true},
		{"two: second correct pair", double, second, "held", s("held"), false, true},
		{"two: first correct pair typed", double, first, "draft", s("draft"), true, true},
		{"two: wrong pair on first", double, first, "cancelled", s("cancelled"), false, false},
		{"two: wrong pair on second", double, second, "cancelled", s("cancelled"), false, false},
		{"two: target only", double, first, "draft", nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setGuardOrder(t, db, tc.stored, nil, 1)
			before := guardRows(t, independent)
			err := kiInvoke(t, db, tc.root, tc.pattern, tc.old, tc.typed)
			if tc.ok {
				if err != nil {
					t.Errorf("A2: correct pair refused: %v", err)
				}
				kiSame(t, independent, "A2 correct pair", kiApplied(before, "approved"))
				return
			}
			if err == nil {
				t.Errorf("A2: stored=%s old=%s accepted", tc.stored, deref(tc.old))
			}
			kiSame(t, independent, "A2 refusal", before)
		})
	}
}

type kiChain struct {
	host, app string
	stderr    *bytes.Buffer
}

// kiStart runs the normal reference Host CLI and the CLI-generated application
// for the given operations. It is startMultiOperationNormalChain, returning the
// Host URL too.
func kiStart(t *testing.T, root, authzPath string, operationIDs, configs []string) kiChain {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	bin := t.TempDir()
	for _, pair := range [][2]string{{"host", "./tools/reference-first-web-target"}, {"tei", "./cmd/tei"}} {
		build := exec.Command("go", "build", "-o", filepath.Join(bin, pair[0]), pair[1])
		build.Dir = repo
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pair[1], err, out)
		}
	}
	chain := kiChain{stderr: &bytes.Buffer{}}
	hostAddress := freeLoopbackAddress(t)
	args := []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath, "-serve-read-from-db",
	}
	for _, config := range configs {
		args = append(args, "-declared-update-config", config)
	}
	start := func(cmd *exec.Cmd, health string) {
		cmd.Stderr = chain.stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
		waitHTTPWithStderr(t, health, 30*time.Second, chain.stderr)
	}
	host := exec.Command(filepath.Join(bin, "host"), args...)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	chain.host = "http://" + hostAddress
	start(host, chain.host+"/healthz")
	dest := filepath.Join(t.TempDir(), "app")
	targetArgs := []string{"target", "-workspace", root, "-out", dest, "-module", "example.com/ki-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-build", "-no-checkout"}
	for _, id := range operationIDs {
		targetArgs = append(targetArgs, "-operation", id)
	}
	out, err := exec.Command(filepath.Join(bin, "tei"), targetArgs...).CombinedOutput()
	if err != nil {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	binaryPath := kiBinaryPath(t, out)
	raw, err := os.ReadFile(filepath.Join(dest, binaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(bin, "app.exe")
	if err := os.WriteFile(appBinary, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(), "TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"), "TEI_TARGET_HOST_URL="+chain.host)
	chain.app = "http://" + appAddress
	start(app, chain.app+"/healthz")
	return chain
}

func TestKiA2HostTwoSourcesOfOneTargetAndControl(t *testing.T) {
	db, independent := kiDB(t)
	root := kiTwoSourceWorkspace(t)
	approveFixture := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil)
	heldFixture := buildGuardWiring(t, root, kiHeldOperation, kiHeldOperation, db, nil)
	// One authorization file and one session key for both operations.
	base, authzPath, key, csrf := normalStartCommandConfig(t, root)
	configs := []string{}
	for _, id := range []string{normalStartTransitionOperation, kiHeldOperation} {
		raw, err := os.ReadFile(base)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "declared-update.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		rewriteDeclaredOperation(t, path, id, id)
		appendAuthorizationRule(t, authzPath, id)
		configs = append(configs, path)
	}
	approve := guardWiringFixture{update: approveFixture.update, sessionKey: key, csrfIssuer: csrf}
	held := guardWiringFixture{update: heldFixture.update, sessionKey: key, csrfIssuer: csrf}
	chain := kiStart(t, root, authzPath, []string{normalStartTransitionOperation, kiHeldOperation}, configs)
	body := map[string]any{"order_id": "1001", "expectedVersion": "1"}
	for _, tc := range []struct {
		name, stored string
		sender       guardWiringFixture
		ok           bool
	}{
		{"control from draft via its route", "draft", approve, true},
		{"from held via its route", "held", held, true},
		{"wrong source refused on draft route", "held", approve, false},
		{"wrong source refused on held route", "draft", held, false},
		{"undeclared source refused", "cancelled", approve, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setGuardOrder(t, db, tc.stored, nil, 1)
			before := guardRows(t, independent)
			code, answer := tc.sender.send(t, chain.app, body)
			t.Logf("status=%d answer=%+v", code, answer)
			if tc.ok {
				if code != http.StatusOK || answer.Status != "applied" {
					t.Errorf("A2 host: correct pair status=%d answer=%+v", code, answer)
				}
				kiSame(t, independent, "A2 host success", kiApplied(before, "approved"))
				return
			}
			if code == http.StatusOK {
				t.Errorf("A2 host: wrong pair accepted: %+v", answer)
			}
			kiSame(t, independent, "A2 host refusal", before)
		})
	}
}

func TestKiAControlHostDeclaredTransitionsChangeOnlyTheTargetRow(t *testing.T) {
	db, independent := kiDB(t)
	root := normalStartGuardedWorkspace(t, true)
	approveUpdate := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil).update
	cancelUpdate := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil).update
	approveConfig, cancelConfig, authzPath, key, csrf := multiOperationConfigs(t, root)
	chain := kiStart(t, root, authzPath, []string{normalStartTransitionOperation, guardCancelOperation}, []string{approveConfig, cancelConfig})
	for _, tc := range []struct {
		name, stored, target string
		sender               guardWiringFixture
	}{
		{"approve", "draft", "approved", guardWiringFixture{update: approveUpdate, sessionKey: key, csrfIssuer: csrf}},
		{"cancel with guard", "approved", "cancelled", guardWiringFixture{update: cancelUpdate, sessionKey: key, csrfIssuer: csrf}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setGuardOrder(t, db, tc.stored, nil, 1)
			before := guardRows(t, independent)
			code, answer := tc.sender.send(t, chain.app, map[string]any{"order_id": "1001", "expectedVersion": "1"})
			if code != http.StatusOK || answer.Status != "applied" {
				t.Errorf("status=%d answer=%+v stderr=%s", code, answer, chain.stderr.String())
			}
			kiSame(t, independent, "control", kiApplied(before, tc.target))
		})
	}
}

func TestKiA3VersionAndErrorOrder(t *testing.T) {
	db, independent := kiDB(t)
	root := normalStartGuardedWorkspace(t, true)
	approveUpdate := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil).update
	cancelUpdate := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil).update
	approveConfig, cancelConfig, authzPath, key, csrf := multiOperationConfigs(t, root)
	chain := kiStart(t, root, authzPath, []string{normalStartTransitionOperation, guardCancelOperation}, []string{approveConfig, cancelConfig})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)

	type op struct {
		name, source, target string
		sender               guardWiringFixture
	}
	guarded := op{"guarded_cancel", "approved", "cancelled", guardWiringFixture{update: cancelUpdate, sessionKey: key, csrfIssuer: csrf}}
	plain := op{"plain_approve", "draft", "approved", guardWiringFixture{update: approveUpdate, sessionKey: key, csrfIssuer: csrf}}

	type want int
	const (
		applied    want = iota // 200
		inputError             // 400 or 422, never 409
		stale                  // 409
		failedRule             // 422 guard
		forbidden              // 403
	)
	type c struct {
		name, subject, version string
		stored                 int
		ruleFails              bool
		extra                  map[string]any
		want                   want
		hostOnly               bool
	}
	unknown := map[string]any{"ki_unknown_field": "x"}
	mismatch := map[string]any{"status": "draft"}
	cases := []c{
		{name: "v01 current applies", version: "01", stored: 1, want: applied},
		{name: "vplus1 current applies", version: "+1", stored: 1, want: applied},
		{name: "control v1 current applies", version: "1", stored: 1, want: applied},
		{name: "abc is input error", version: "abc", stored: 1, want: inputError},
		{name: "control old version is 409", version: "1", stored: 2, want: stale},
		{name: "old version written 01 is 409", version: "01", stored: 2, want: stale},
		{name: "old version unknown field is input error", version: "1", stored: 2, extra: unknown, want: inputError},
		{name: "old version fixed mismatch is input error", version: "1", stored: 2, extra: mismatch, want: inputError},
		{name: "viewer current", subject: "viewer", version: "1", stored: 1, want: forbidden},
		{name: "viewer old", subject: "viewer", version: "1", stored: 2, want: forbidden},
		{name: "viewer abc", subject: "viewer", version: "abc", stored: 1, want: forbidden},
		{name: "viewer old unknown field", subject: "viewer", version: "1", stored: 2, extra: unknown, want: forbidden},
		{name: "viewer old fixed mismatch", subject: "viewer", version: "1", stored: 2, extra: mismatch, want: forbidden},
	}
	guardCases := []c{
		{name: "rule fails old version is 409", version: "1", stored: 2, ruleFails: true, want: stale},
		{name: "rule fails current version is 422", version: "1", stored: 1, ruleFails: true, want: failedRule},
		{name: "rule fails current version 01 is 422", version: "01", stored: 1, ruleFails: true, want: failedRule},
		{name: "rule fails current version plus1 is 422", version: "+1", stored: 1, ruleFails: true, want: failedRule},
		{name: "rule fails abc is input error", version: "abc", stored: 1, ruleFails: true, want: inputError},
		{name: "rule fails old version unknown field is input error", version: "1", stored: 2, ruleFails: true, extra: unknown, want: inputError},
		{name: "rule fails old version fixed mismatch is input error", version: "1", stored: 2, ruleFails: true, extra: mismatch, want: inputError},
		{name: "rule fails viewer old", subject: "viewer", version: "1", stored: 2, ruleFails: true, want: forbidden},
		{name: "rule fails viewer current", subject: "viewer", version: "1", stored: 1, ruleFails: true, want: forbidden},
	}
	for _, operation := range []op{guarded, plain} {
		all := cases
		if operation.name == guarded.name {
			all = append(append([]c{}, cases...), guardCases...)
		}
		// route host: the normal Host is called directly with its own wire
		// (workspaceRevision). route app: through the generated application.
		for _, route := range []string{"app", "host"} {
			for _, tc := range all {
				t.Run(operation.name+"/"+route+"/"+tc.name, func(t *testing.T) {
					var payment any
					if tc.ruleFails {
						payment = "PI-100"
					}
					setGuardOrder(t, db, operation.source, payment, tc.stored)
					before := guardRows(t, independent)
					body := map[string]any{"order_id": "1001", "expectedVersion": tc.version}
					url := chain.app
					if route == "host" {
						url = chain.host
						body["workspaceRevision"] = revision
					}
					for k, v := range tc.extra {
						body[k] = v
					}
					subject := tc.subject
					if subject == "" {
						subject = "editor"
					}
					code, answer := operation.sender.sendAs(t, subject, url, body)
					t.Logf("OBSERVED status=%d answer=%+v", code, answer)
					after := before
					switch tc.want {
					case applied:
						if code != http.StatusOK || answer.Status != "applied" {
							t.Errorf("A3 want 200 applied; got %d %+v", code, answer)
						}
						after = guardCopyRows(before)
						after["order|1001"]["status"] = operation.target
						after["order|1001"]["row_version"] = float64(tc.stored + 1)
					case inputError:
						if code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
							t.Errorf("A3 want input error 400/422; got %d %+v", code, answer)
						}
					case stale:
						if code != http.StatusConflict {
							t.Errorf("A3 want 409; got %d %+v", code, answer)
						}
					case failedRule:
						if code != http.StatusUnprocessableEntity {
							t.Errorf("A3 want 422; got %d %+v", code, answer)
						}
					case forbidden:
						if code != http.StatusForbidden {
							t.Errorf("A3 want 403; got %d %+v", code, answer)
						}
					}
					kiSame(t, independent, "A3", after)
				})
			}
		}
	}
}

func kiBinaryPath(t *testing.T, out []byte) string {
	t.Helper()
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("tei target envelope: %v\n%s", err, out)
	}
	return envelope.Result.BinaryPath
}

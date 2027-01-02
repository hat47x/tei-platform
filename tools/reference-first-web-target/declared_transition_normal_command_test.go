//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
	"tei/tools/internal/postgresdb"
	operationresultdisplay "tei/tools/reference-operation-result-display"
)

// This is the public vertical example named in the DSH-05 instruction: the
// normal tei CLI generates the transition operation, the normally started
// reference Host mounts it behind the existing session/CSRF/authorization
// boundary, and the generated application POST reaches the existing Store.
func TestTheNormalReferenceHostCommandRunsTheDeclaredTransitionFromACLIGeneratedApp(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartTransitionWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartTransitionOperation)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, normalStartTransitionOperation, normalStartTransitionAction)
	appendAuthorizationRule(t, authzPath, normalStartTransitionAction)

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
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
		"-declared-update-config", configPath,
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
		"-workspace", root, "-out", dest, "-module", "example.com/transition-command-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartTransitionOperation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target transition -operation: %v\n%s", err, out)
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
		t.Fatalf("read the CLI-generated transition binary: %v", err)
	}
	operationSource, err := os.ReadFile(filepath.Join(dest, "operation.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(operationSource), `opTransitionInput = "status"`) ||
		!strings.Contains(string(operationSource), `opTransitionTo    = "approved"`) ||
		strings.Contains(string(operationSource), `opMutable = []string{"status"}`) {
		t.Fatalf("the generated operation did not bind the transition target separately: %s", operationSource)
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
		t.Fatalf("start the CLI-generated transition binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+appAddress+"/healthz", 20*time.Second, &hostStderr)

	send := func(body map[string]any) (int, webcomposition.DeclaredUpdateAnswer) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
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
		defer response.Body.Close()
		rawResponse, _ := io.ReadAll(response.Body)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(rawResponse, &answer)
		if answer.Status == "" {
			answer.Message = strings.TrimSpace(string(rawResponse))
		}
		return response.StatusCode, answer
	}
	withoutTarget := func(orderID, version string) map[string]any {
		return map[string]any{"order_id": orderID, "expectedVersion": version}
	}
	unchanged := func(label string) {
		t.Helper()
		if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("%s changed the database: %v", label, got)
		}
	}

	// The generated route refuses a caller-supplied state field: the target is
	// a server-generated fixed binding, not an ordinary mutable input.
	free := withoutTarget("1001", "1")
	free["status"] = "cancelled"
	code, answer := send(free)
	if code != http.StatusBadRequest || answer.Code != "INVALID_REQUEST" {
		t.Fatalf("generated app free target: status=%d answer=%+v, want 400 INVALID_REQUEST", code, answer)
	}
	unchanged("generated app free target")

	code, answer = send(withoutTarget("1002", "1"))
	if code != http.StatusForbidden || answer.Code != "TARGET_OUT_OF_SCOPE" {
		t.Fatalf("generated app out-of-scope: status=%d answer=%+v, want 403 TARGET_OUT_OF_SCOPE", code, answer)
	}
	unchanged("generated app out-of-scope")

	code, answer = send(withoutTarget("1001", "0"))
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("generated app stale version: status=%d answer=%+v, want 409 row-version", code, answer)
	}
	unchanged("generated app stale version")

	// No status, no expected state and no revision are sent by the caller. The
	// generated route supplies the fixed target/revision; the Host supplies the
	// declared source state to the Store.
	code, answer = send(withoutTarget("1001", "1"))
	if code != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("generated transition: status=%d answer=%+v host stderr=%s", code, answer, hostStderr.String())
	}
	after := normalStartSnapshot(t, db)
	want := append([]string(nil), before...)
	changed := 0
	for i, row := range want {
		if strings.HasPrefix(row, "order|1001|draft|") {
			updated := strings.Replace(row, "order|1001|draft|", "order|1001|approved|", 1)
			want[i] = strings.TrimSuffix(updated, "|v1") + "|v2"
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("seed snapshot has %d draft orders for 1001, want 1: %v", changed, before)
	}
	if strings.Join(after, "\n") != strings.Join(want, "\n") {
		t.Fatalf("generated transition changed the wrong rows:\n got %v\nwant %v", after, want)
	}

	code, answer = send(withoutTarget("1001", "2"))
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
		t.Fatalf("generated transition old source: status=%d answer=%+v, want 409 expected-state", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("generated transition old source changed the database: %v", got)
	}
	t.Run("an approval that also changes the day", func(t *testing.T) { theApprovalThatAlsoChangesTheDay(t, db, cli) })
}

// theApprovalThatAlsoChangesTheDay: a transition may take other changeable items.
// Its published request, its Host and its row are held to DERIVED_CRUD_OPERATION_DESIGN
// section 2.1; the state itself is never sent.
func theApprovalThatAlsoChangesTheDay(t *testing.T, db *sql.DB, cli string) {
	root := detailGuardWorkspace(t, false, false)
	status, day := "            input status sales.order.status\n", "            input ordered_on sales.order.ordered_on\n"
	for path, edits := range map[string][]string{
		"semantic/sales/order-approval-actions.tei":                     {"    input status sales.order_status\n", "    input ordered_on std.date\n"},
		"applications/order-entry/patterns/order-transition-record.tei": {status, day},
		"applications/order-entry/patterns/approve-order-reference.tei": {status, day},
		"databases/sales-core/contracts/order.tei":                      {"    write sales.order.status\n", "    write sales.order.ordered_on\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), edits[0]) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, edits[0])
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), edits[0], edits[0]+edits[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	required, admits, _ := publishedRequest(t, root, "public.orders", normalStartTransitionOperation)
	if got := strings.Join(required, " "); got != "expected expectedVersion order_id ordered_on" || admits("status", "approved") {
		t.Fatalf("the document requires %q and admits a status: %v", got, admits("status", "approved"))
	}
	host := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil)
	server := httptest.NewServer(host.wiring.Handler)
	t.Cleanup(server.Close)
	app := detailGuardBuild{cli: cli}.generate(t, root)
	inFrontOf := func(url string) string {
		return startDetailGuardApp(t, app, detailGuardHost{address: strings.TrimPrefix(url, "http://")}).appURL
	}
	appURL := inFrontOf(server.URL)

	draft := func() {
		detailGuardExec(t, db, `update public.orders set status = 'draft', row_version = 1, ordered_on = '2026-11-05' where order_id = 1001`)
	}
	draft()
	row := func() (state string) {
		t.Helper()
		if err := db.QueryRow(`select status || ' ' || to_char(ordered_on, 'YYYY-MM-DD') || ' v' || row_version from public.orders where order_id = 1001`).Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	type object = map[string]any
	stated := publishedAnswer(t, root, detailGuardRoute, normalStartTransitionOperation)
	for _, c := range []struct {
		name           string
		change         object
		status         int
		code, conflict string
		row            string
	}{
		{"the day left out with its value", object{"ordered_on": nil, "expected": nil}, http.StatusBadRequest, "INVALID_COMMAND_INPUT", "", "draft 2026-11-05 v1"},
		{"the value that was read left out", object{"expected": nil}, http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "", "draft 2026-11-05 v1"},
		{"the state sent as well", object{"status": "approved"}, http.StatusBadRequest, "INVALID_REQUEST", "", "draft 2026-11-05 v1"},
		{"an old version", object{"expectedVersion": "0"}, http.StatusConflict, "SAVE_EXPECTED_STATE_CONFLICT", "row-version", "draft 2026-11-05 v1"},
		{"a false day", object{"expected": object{"ordered_on": "2026-11-04"}}, http.StatusConflict, "SAVE_EXPECTED_STATE_CONFLICT", "expected-state", "draft 2026-11-05 v1"},
		{"as published", nil, http.StatusOK, "", "", "approved 2026-11-06 v2"},
		{"approved already", object{"expectedVersion": "2", "expected": object{"ordered_on": "2026-11-06"}}, http.StatusConflict, "SAVE_EXPECTED_STATE_CONFLICT", "expected-state", "approved 2026-11-06 v2"},
	} {
		body := object{"order_id": "1001", "expectedVersion": "1", "ordered_on": "2026-11-06", "expected": object{"ordered_on": "2026-11-05"}}
		for name, value := range c.change {
			if body[name] = value; value == nil {
				delete(body, name)
			}
		}
		code, answer := host.send(t, appURL, body)
		raw, _ := json.Marshal(answer)
		stated(string(raw))
		if code != c.status || answer.Code != c.code || answer.Conflict != c.conflict || row() != c.row {
			t.Errorf("%s: %d %+v, the row holds %q; want %d %s %s, %q", c.name, code, answer, row(), c.status, c.code, c.conflict, c.row)
		}
	}

	// The answer cannot say what happened when no Host answers and when the Host
	// stored the change but its answer was lost; the row differs.
	lost := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		host.wiring.Handler.ServeHTTP(httptest.NewRecorder(), r)
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(lost.Close)
	// A Host of another Workspace revision than the application was generated from.
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "another-revision.tei"), []byte("namespace sales\n\ntype AnotherRevision from std.text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil)
	changed := httptest.NewServer(other.wiring.Handler)
	t.Cleanup(changed.Close)
	for _, c := range []struct {
		name   string
		sender guardWiringFixture
		url    string
		status int
		answer string
		row    string
	}{
		{"no Host answers", host, freeLoopbackAddress(t), http.StatusBadGateway, "unknown HOST_OUTCOME_UNKNOWN ", "draft 2026-11-05 v1"},
		{"another revision", other, changed.URL, http.StatusConflict, "rejected STALE_WORKSPACE_REVISION workspace-revision", "draft 2026-11-05 v1"},
		{"the answer is lost after the save", host, lost.URL, http.StatusBadGateway, "unknown HOST_OUTCOME_UNKNOWN ", "approved 2026-11-06 v2"},
	} {
		draft()
		code, answer := c.sender.send(t, inFrontOf(c.url), object{"order_id": "1001", "expectedVersion": "1", "ordered_on": "2026-11-06", "expected": object{"ordered_on": "2026-11-05"}})
		raw, _ := json.Marshal(answer)
		stated(string(raw))
		if got := answer.Status + " " + answer.Code + " " + answer.Conflict; code != c.status || got != c.answer || row() != c.row {
			t.Errorf("%s: %d %s, the row holds %q; want %d %s, %q", c.name, code, got, row(), c.status, c.answer, c.row)
		}
	}
}

func waitHTTPWithStderr(t *testing.T, url string, timeout time.Duration, stderr *bytes.Buffer) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get(url)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the server at %s did not become healthy; stderr=%s", url, stderr.String())
}

const (
	detailGuardOperation = normalStartTransitionOperation
	detailGuardRoute     = "/orders/approve-reference"
)

// detailGuardWorkspace is the transition workspace with the order list readable
// as header rows. guard adds `detailGuard digest`
// to the approval; partial adds a filter to the detail SQL.
func detailGuardWorkspace(t *testing.T, guard, partial bool) string {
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
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The header reader needs a Rule of its own to be an application's list.
	edit("semantic/sales/validation.tei", "validation sales.order_line.quantity_positive positive {",
		"validation sales.order.total_positive positive {\n    attribute sales.order.total\n}\n\nvalidation sales.order_line.quantity_positive positive {")
	edit("applications/order-entry/application.tei", "    uses validation sales.order_line.quantity_positive\n",
		"    uses validation sales.order.total_positive\n    uses validation sales.order_line.quantity_positive\n")
	edit("databases/sales-core/contracts/order.tei", "query find_by_id",
		"query find_by_id {\n        input order_id type sales.order_id\n        result sales.order many\n    }")
	write("databases/sales-core/query-realizations/order-find-by-id.sql",
		"SELECT\n    order_id,\n    status,\n    total_amount,\n    row_version\nFROM public.orders\nWHERE order_id = :order_id\nORDER BY order_id;\n")
	write("databases/sales-core/query-realizations/order-find-by-id.tei", `contract-query-sql-realization {
    database sales_core
    contract sales_core.order
    query find_by_id
    sql postgres file "order-find-by-id.sql"
    input order_id -> order_id
    result {
        column order_id -> sales.order.order_id
        column status -> sales.order.status
        column total_amount -> sales.order.total
        column row_version -> sales.order.version
    }
}
`)
	if guard {
		edit("semantic/sales/order-approval-actions.tei", "    effect update sales.order\n", "    effect update sales.order\n    detailGuard digest\n")
	}
	if partial {
		edit("databases/sales-core/query-realizations/order-line-find-by-order.sql",
			"WHERE order_id = :order_id", "WHERE order_id = :order_id AND quantity > 0")
	}
	return root
}

type detailGuardBuild struct{ cli, host string }

func buildDetailGuardBinaries(t *testing.T) detailGuardBuild {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	dir := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	out := detailGuardBuild{cli: filepath.Join(dir, "tei"+suffix), host: filepath.Join(dir, "first-web-target"+suffix)}
	for binary, pkg := range map[string]string{out.cli: "./cmd/tei", out.host: "./tools/reference-first-web-target"} {
		cmd := exec.Command("go", "build", "-o", binary, pkg)
		cmd.Dir = repo
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, raw)
		}
	}
	return out
}

// generate runs the normal `tei target` and returns an executable copy of the
// generated application.
func (b detailGuardBuild) generate(t *testing.T, root string) string {
	t.Helper()
	return b.generateOperation(t, root, detailGuardOperation)
}

func (b detailGuardBuild) generateOperation(t *testing.T, root, operation string) string {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(b.cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/detail-guard-proof",
		"-reader", "sales_core/sales_core.order/find_by_id/sql/postgres",
		"-detail-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-detail-input", "order_id=sales.order.order_id",
		"-operation", operation, "-build", "-no-checkout",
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
		t.Fatalf("tei target did not answer an OK envelope: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(app, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	return app
}

type detailGuardHost struct {
	cmd     *exec.Cmd
	address string
	stderr  *bytes.Buffer
	wiring  guardWiringFixture // session, CSRF and route for requests
}

// hostCommand prepares the normally started Host for one workspace with the
// given database DSN. It does not start it.
func (b detailGuardBuild) hostCommand(t *testing.T, root, dsn string) detailGuardHost {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, detailGuardOperation, normalStartTransitionAction)
	appendAuthorizationRule(t, authzPath, normalStartTransitionAction)
	address := freeLoopbackAddress(t)
	cmd := exec.Command(b.host,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
		"-declared-update-config", configPath,
	)
	cmd.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+dsn)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	fixture := guardWiringFixture{sessionKey: sessionKey, csrfIssuer: csrfIssuer, revision: sourceindex.ModelRevision(index)}
	fixture.update.Route = detailGuardRoute
	return detailGuardHost{cmd: cmd, address: address, stderr: stderr, wiring: fixture}
}

func startDetailGuardProcess(t *testing.T, cmd *exec.Cmd, address string, stderr *bytes.Buffer) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, stderr)
}

type detailGuardChain struct {
	app, appURL, hostURL string
	host                 detailGuardHost
}

func (b detailGuardBuild) start(t *testing.T, root string) detailGuardChain {
	t.Helper()
	app := b.generate(t, root)
	host := b.hostCommand(t, root, os.Getenv("TEI_TEST_POSTGRES_DSN"))
	startDetailGuardProcess(t, host.cmd, host.address, host.stderr)
	return startDetailGuardApp(t, app, host)
}

// startDetailGuardApp serves a generated application in front of a started Host.
func startDetailGuardApp(t *testing.T, app string, host detailGuardHost) detailGuardChain {
	t.Helper()
	address := freeLoopbackAddress(t)
	cmd := exec.Command(app, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+address,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+host.address,
	)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	startDetailGuardProcess(t, cmd, address, stderr)
	return detailGuardChain{app: app, appURL: "http://" + address, hostURL: "http://" + host.address, host: host}
}

// post sends the bytes unchanged with the session and CSRF headers. It returns
// an error instead of failing so it can run beside a lock holder.
func (c detailGuardChain) post(t *testing.T, baseURL string, raw []byte) (int, webcomposition.DeclaredUpdateAnswer, error) {
	var answer webcomposition.DeclaredUpdateAnswer
	request, err := http.NewRequest(http.MethodPost, baseURL+detailGuardRoute, bytes.NewReader(raw))
	if err != nil {
		return 0, answer, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, c.host.wiring.sessionKey, "editor"))
	issued, err := c.host.wiring.csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		return 0, answer, err
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		return 0, answer, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, answer, err
	}
	_ = json.Unmarshal(body, &answer)
	if answer.Status == "" {
		answer.Message = strings.TrimSpace(string(body))
	}
	return response.StatusCode, answer, nil
}

func (c detailGuardChain) submit(t *testing.T, baseURL string, raw []byte) (int, webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	code, answer, err := c.post(t, baseURL, raw)
	if err != nil {
		t.Fatal(err)
	}
	return code, answer
}

func detailGuardPage(t *testing.T, target string) string {
	t.Helper()
	response, err := (&http.Client{Timeout: 20 * time.Second}).Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d %s", target, response.StatusCode, raw)
	}
	return string(raw)
}

func (c detailGuardChain) detailPage(t *testing.T) string {
	t.Helper()
	return detailGuardPage(t, c.appURL+"/detail?"+url.Values{"order_id": {"1001"}}.Encode())
}

func (c detailGuardChain) listPage(t *testing.T) string {
	t.Helper()
	// A row screen offers operations for the selected row only.
	return detailGuardPage(t, c.appURL+"/?"+url.Values{"order_id": {"1001"}, "selected": {`{"sales.order.order_id":"1001"}`}}.Encode())
}

var (
	detailGuardFormTag  = regexp.MustCompile(`<form class="operation"[^>]*data-operation-id="` + regexp.QuoteMeta(detailGuardOperation) + `"[^>]*>`)
	detailGuardFormBody = regexp.MustCompile(`data-body="([^"]*)"`)
	detailGuardDigestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// shownBody is what the page's script sends for this operation: data-body.
func shownBody(t *testing.T, page string) []byte {
	t.Helper()
	tags := detailGuardFormTag.FindAllString(page, -1)
	if len(tags) != 1 {
		t.Fatalf("want one operation form, got %d:\n%s", len(tags), page)
	}
	found := detailGuardFormBody.FindStringSubmatch(tags[0])
	if found == nil {
		t.Fatalf("the form has no data-body: %s", tags[0])
	}
	return []byte(html.UnescapeString(found[1]))
}

// guardedBody is shownBody of a guarded page, checked against the contract.
func (c detailGuardChain) guardedBody(t *testing.T) []byte {
	t.Helper()
	page := c.detailPage(t)
	raw := shownBody(t, page)
	tag := detailGuardFormTag.FindString(page)
	for _, want := range []string{`action="` + detailGuardRoute + `"`, `data-target-key="`, "data-detail-guard"} {
		if !strings.Contains(tag, want) {
			t.Fatalf("the form lacks %s: %s", want, tag)
		}
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("data-body %s: %v", raw, err)
	}
	digest, _ := body["detail_digest"].(string)
	if body["order_id"] != "1001" || body["expectedVersion"] == nil || !detailGuardDigestRE.MatchString(digest) {
		t.Fatalf("data-body = %s", raw)
	}
	return raw
}

func detailGuardExec(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// detailGuardReset restores the hand-known seed: order 1001 draft version 1 with
// lines 1, 2, 3; order 1002 with lines 4, 5.
func detailGuardReset(t *testing.T, db *sql.DB) {
	t.Helper()
	detailGuardExec(t, db, `delete from public.order_lines`, `delete from public.orders`)
	fixtures := filepath.Join(referenceWorkspacePath(t), "..", "..", "testdata", "destination-order-change")
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		detailGuardExec(t, db, string(content))
	}
}

func detailGuardUnchanged(t *testing.T, db *sql.DB, before map[string]map[string]any) {
	t.Helper()
	if got := guardRows(t, db); !reflect.DeepEqual(got, before) {
		t.Fatalf("a refused save changed the database:\n got %v\nwant %v", got, before)
	}
}

// detailGuardApplied expects only the header's status and version to change.
func detailGuardApplied(t *testing.T, db *sql.DB, before map[string]map[string]any, code int, answer webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	if code != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("save: status=%d answer=%+v, want 200 applied", code, answer)
	}
	want := guardCopyRows(before)
	want["order|1001"]["status"] = "approved"
	want["order|1001"]["row_version"] = before["order|1001"]["row_version"].(float64) + 1
	if got := guardRows(t, db); !reflect.DeepEqual(got, want) {
		t.Fatalf("save changed the wrong rows:\n got %v\nwant %v", got, want)
	}
}

// detailGuardShownAs classifies the Host's real answer as the generated screen
// does; both follow one table of answers.
func detailGuardShownAs(t *testing.T, answer webcomposition.DeclaredUpdateAnswer, want operationresultdisplay.Category) {
	t.Helper()
	view, err := operationresultdisplay.Classify(operationresultdisplay.DeclaredUpdateAnswerEvidence(answer.Status, answer.Code, answer.Conflict, operationresultdisplay.ReadOutcome{}))
	if err != nil || view.Category != want {
		t.Fatalf("the screen shows %s for %+v (err=%v), want %s", view.Category, answer, err, want)
	}
}

func detailGuardConflicted(t *testing.T, code int, answer webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	if code != http.StatusConflict || answer.Status != "rejected" ||
		answer.Code != "SAVE_DETAIL_DIGEST_CONFLICT" || answer.Conflict != "" {
		t.Fatalf("save: status=%d answer=%+v, want 409 rejected SAVE_DETAIL_DIGEST_CONFLICT", code, answer)
	}
	detailGuardShownAs(t, answer, operationresultdisplay.CategoryKnownConflict)
}

// waitBlockedBy waits until some backend is waiting on a lock held by pid.
func waitBlockedBy(t *testing.T, db *sql.DB, pid int, done <-chan struct{}) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := db.QueryRow(`select count(*) from pg_stat_activity where wait_event_type='Lock' and $1 = any(pg_blocking_pids(pid))`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
			t.Fatal("the save answered while the writer still held the header lock")
		default:
		}
		if waiting > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the save was never seen waiting for the header lock")
}

func raisedIsolationDSN(t *testing.T, dsn string) string {
	t.Helper()
	if !strings.Contains(dsn, "://") {
		return dsn + " default_transaction_isolation='repeatable read'"
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
	}
	query := parsed.Query()
	query.Set("default_transaction_isolation", "repeatable read")
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func TestTheDeclaredDetailGuardRefusesASaveWhoseDetailSetChangedSinceItWasShown(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	chain := build.start(t, root)

	t.Run("list page offers no guarded operation", func(t *testing.T) {
		detailGuardReset(t, db)
		page := chain.listPage(t)
		if !strings.Contains(page, `/detail?order_id=1001`) {
			t.Fatalf("the list page did not show order 1001:\n%s", page)
		}
		if detailGuardFormTag.MatchString(page) {
			t.Fatalf("the list page offers the guarded operation:\n%s", page)
		}
	})

	t.Run("unchanged since shown applies", func(t *testing.T) {
		detailGuardReset(t, db)
		body := chain.guardedBody(t)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardApplied(t, independent, before, code, answer)
	})

	insertLine := func(id, order, lineNumber int, item string, quantity, price int) string {
		return fmt.Sprintf(`insert into public.order_lines (order_line_id, order_id, line_number, item_code, quantity, unit_price) values (%d, %d, %d, '%s', %d, %d)`,
			id, order, lineNumber, item, quantity, price)
	}
	for _, scene := range []struct {
		name           string
		before, change []string
	}{
		{name: "line detached to another order", change: []string{`update public.order_lines set order_id=1002 where order_line_id=1`}},
		{name: "line deleted", change: []string{`delete from public.order_lines where order_line_id=1`}},
		{name: "line added", change: []string{insertLine(100, 1001, 3, "D-400", 1, 10)}},
		{name: "line swapped for another with the same amount", change: []string{
			`delete from public.order_lines where order_line_id=1`, insertLine(101, 1001, 1, "A-100", 2, 100)}},
		{name: "amount moved between two lines", // 100+250 before, 101+249 after
			before: []string{`update public.order_lines set quantity=1 where order_line_id in (1,2)`},
			change: []string{`update public.order_lines set unit_price = case order_line_id when 1 then 101 else 249 end where order_line_id in (1,2)`}},
	} {
		t.Run(scene.name+" conflicts", func(t *testing.T) {
			detailGuardReset(t, db)
			detailGuardExec(t, db, scene.before...)
			body := chain.guardedBody(t)
			detailGuardExec(t, db, scene.change...)
			before := guardRows(t, independent)
			code, answer := chain.submit(t, chain.appURL, body)
			detailGuardConflicted(t, code, answer)
			detailGuardUnchanged(t, independent, before)
		})
	}

	t.Run("re-opened after a conflict applies", func(t *testing.T) {
		detailGuardReset(t, db)
		stale := chain.guardedBody(t)
		detailGuardExec(t, db, `delete from public.order_lines where order_line_id=1`)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, stale)
		detailGuardConflicted(t, code, answer)
		detailGuardUnchanged(t, independent, before)
		code, answer = chain.submit(t, chain.appURL, chain.guardedBody(t))
		detailGuardApplied(t, independent, before, code, answer)
	})

	t.Run("another order's line changed applies", func(t *testing.T) {
		detailGuardReset(t, db)
		body := chain.guardedBody(t)
		detailGuardExec(t, db, `update public.order_lines set unit_price=999 where order_line_id=4`)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardApplied(t, independent, before, code, answer)
	})

	t.Run("missing or malformed digest writes nothing", func(t *testing.T) {
		detailGuardReset(t, db)
		var shown map[string]any
		if err := json.Unmarshal(chain.guardedBody(t), &shown); err != nil {
			t.Fatal(err)
		}
		before := guardRows(t, independent)
		for _, tc := range []struct {
			name   string
			digest any
			absent bool
		}{
			{name: "missing", absent: true},
			{name: "null", digest: nil},
			{name: "empty", digest: ""},
			{name: "not a digest", digest: "nope"},
			{name: "short hex", digest: "sha256:abc"},
		} {
			body := map[string]any{}
			for name, value := range shown {
				body[name] = value
			}
			body["detail_digest"] = tc.digest
			if tc.absent {
				delete(body, "detail_digest")
			}
			for _, target := range []struct{ name, url string }{{"app", chain.appURL}, {"host", chain.hostURL}} {
				sent := map[string]any{}
				for name, value := range body {
					sent[name] = value
				}
				if target.name == "host" {
					// The generated route adds the revision; a direct caller states it.
					sent["workspaceRevision"] = chain.host.wiring.revision
				}
				raw, err := json.Marshal(sent)
				if err != nil {
					t.Fatal(err)
				}
				code, answer := chain.submit(t, target.url, raw)
				if code != http.StatusUnprocessableEntity || answer.Code != "PRECONDITION_REQUIRED" {
					t.Errorf("%s via %s: status=%d answer=%+v, want 422 PRECONDITION_REQUIRED", tc.name, target.name, code, answer)
				}
				detailGuardUnchanged(t, independent, before)
			}
		}
	})

	t.Run("zero lines applies", func(t *testing.T) {
		detailGuardReset(t, db)
		detailGuardExec(t, db, `delete from public.order_lines where order_id=1001`)
		body := chain.guardedBody(t)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardApplied(t, independent, before, code, answer)
	})

	t.Run("zero lines shown then one added conflicts", func(t *testing.T) {
		detailGuardReset(t, db)
		detailGuardExec(t, db, `delete from public.order_lines where order_id=1001`)
		body := chain.guardedBody(t)
		detailGuardExec(t, db, insertLine(100, 1001, 1, "D-400", 1, 10))
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardConflicted(t, code, answer)
		detailGuardUnchanged(t, independent, before)
	})

	// The trigger stands in for the server: it raises the codes inside the save's
	// own transaction, after the header is locked.
	for _, abort := range []struct {
		state, code string
		status      int
		shown       operationresultdisplay.Category
	}{
		{"40001", "COMMAND_RESOURCE_CONFLICT", http.StatusConflict, operationresultdisplay.CategoryKnownConflict},
		{"40P01", "COMMAND_RESOURCE_CONFLICT", http.StatusConflict, operationresultdisplay.CategoryKnownConflict},
		{"55P03", "COMMAND_EXECUTION_FAILED", http.StatusBadRequest, operationresultdisplay.CategoryFailed},
	} {
		t.Run("the database ends the save with "+abort.state, func(t *testing.T) {
			detailGuardReset(t, db)
			body := chain.guardedBody(t)
			before := guardRows(t, independent)
			const drop = `drop function if exists public.end_save() cascade`
			t.Cleanup(func() { _, _ = db.Exec(drop) })
			detailGuardExec(t, db, drop, fmt.Sprintf(`create function public.end_save() returns trigger language plpgsql as $$
				begin raise exception 'synthetic' using errcode = '%s'; end $$`, abort.state),
				`create trigger end_save before update on public.orders for each row execute function public.end_save()`)
			code, answer := chain.submit(t, chain.appURL, body)
			if code != abort.status || answer.Status != "rejected" || answer.Code != abort.code || answer.Conflict != "" || strings.Contains(answer.Message, "synthetic") {
				t.Fatalf("save: status=%d answer=%+v, want %d rejected %s", code, answer, abort.status, abort.code)
			}
			detailGuardShownAs(t, answer, abort.shown)
			detailGuardUnchanged(t, independent, before)
			detailGuardExec(t, db, drop)
			code, answer = chain.submit(t, chain.appURL, body)
			detailGuardApplied(t, independent, before, code, answer)
		})
	}

	for _, commit := range []bool{true, false} {
		for repetition := 1; repetition <= 3; repetition++ {
			t.Run(fmt.Sprintf("save waits for the header lock then writer commit=%t #%d", commit, repetition), func(t *testing.T) {
				detailGuardReset(t, db)
				body := chain.guardedBody(t)
				before := guardRows(t, independent)
				writer, err := independent.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = writer.Rollback() }()
				var pid int
				if err := writer.QueryRow(`select pg_backend_pid() from public.orders where order_id=1001 for update`).Scan(&pid); err != nil {
					t.Fatal(err)
				}
				if _, err := writer.Exec(`delete from public.order_lines where order_line_id=1`); err != nil {
					t.Fatal(err)
				}
				var (
					code   int
					answer webcomposition.DeclaredUpdateAnswer
					sent   error
				)
				done := make(chan struct{})
				go func() {
					defer close(done)
					code, answer, sent = chain.post(t, chain.appURL, body)
				}()
				waitBlockedBy(t, db, pid, done)
				if commit {
					err = writer.Commit()
				} else {
					err = writer.Rollback()
				}
				if err != nil {
					t.Fatal(err)
				}
				<-done
				if sent != nil {
					t.Fatal(sent)
				}
				if !commit {
					detailGuardApplied(t, independent, before, code, answer)
					return
				}
				detailGuardConflicted(t, code, answer)
				want := guardCopyRows(before)
				delete(want, "line|1")
				detailGuardUnchanged(t, independent, want)
			})
		}
	}

	t.Run("raised default isolation refuses to start the guarded Host", func(t *testing.T) {
		host := build.hostCommand(t, root, raisedIsolationDSN(t, os.Getenv("TEI_TEST_POSTGRES_DSN")))
		if err := host.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		exited := make(chan error, 1)
		go func() { exited <- host.cmd.Wait() }()
		select {
		case err := <-exited:
			if err == nil || !strings.Contains(host.stderr.String(), "ENVIRONMENT_PREREQUISITE_MISMATCH") {
				t.Fatalf("exit=%v stderr=%s", err, host.stderr.String())
			}
		case <-time.After(25 * time.Second):
			_ = host.cmd.Process.Kill()
			<-exited
			t.Fatalf("the Host kept running under repeatable read; stderr=%s", host.stderr.String())
		}
	})

	t.Run("isolation raised while the Host runs refuses the save until it is restored", func(t *testing.T) {
		detailGuardReset(t, db)
		raw := chain.guardedBody(t)
		dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
		if err != nil {
			t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
		}
		query := dsn.Query()
		query.Set("application_name", "detail-guard-host")
		dsn.RawQuery = query.Encode()
		host := build.hostCommand(t, root, dsn.String())
		startDetailGuardProcess(t, host.cmd, host.address, host.stderr)
		running := startDetailGuardApp(t, chain.app, host)
		var database string
		if err := db.QueryRow(`select quote_ident(current_database())`).Scan(&database); err != nil {
			t.Fatal(err)
		}
		const reconnect = `select pg_terminate_backend(pid) from pg_stat_activity where application_name='detail-guard-host'`
		t.Cleanup(func() { _, _ = db.Exec(`alter database ` + database + ` reset default_transaction_isolation`) })
		detailGuardExec(t, db, `alter database `+database+` set default_transaction_isolation='repeatable read'`, reconnect)
		before := guardRows(t, independent)
		// A request may first meet the closed connection; none of them may save.
		last := ""
		for attempt := 0; attempt < 5 && last != "ENVIRONMENT_PREREQUISITE_MISMATCH"; attempt++ {
			code, answer := running.submit(t, running.appURL, raw)
			if code == http.StatusOK || (answer.Code == "ENVIRONMENT_PREREQUISITE_MISMATCH") != (code == http.StatusServiceUnavailable) {
				t.Fatalf("status=%d answer=%+v, want no save and 503 only for the isolation", code, answer)
			}
			last = answer.Code
			if last == "ENVIRONMENT_PREREQUISITE_MISMATCH" {
				detailGuardShownAs(t, answer, operationresultdisplay.CategoryKnownRejection)
			}
			detailGuardUnchanged(t, independent, before)
		}
		if last != "ENVIRONMENT_PREREQUISITE_MISMATCH" {
			t.Fatalf("the Host never named the raised isolation, last code %q", last)
		}
		detailGuardExec(t, db, `alter database `+database+` reset default_transaction_isolation`, reconnect)
		code, answer := running.submit(t, running.appURL, raw)
		for attempt := 0; attempt < 5 && code != http.StatusOK; attempt++ {
			code, answer = running.submit(t, running.appURL, raw)
		}
		detailGuardApplied(t, independent, before, code, answer)
	})

	t.Run("without detailGuard the list form saves as before", func(t *testing.T) {
		detailGuardReset(t, db)
		unguarded := detailGuardWorkspace(t, false, false)
		plain := build.start(t, unguarded)
		body := shownBody(t, plain.listPage(t))
		if strings.Contains(string(body), "detail_digest") {
			t.Fatalf("unguarded data-body = %s", body)
		}
		detailGuardExec(t, db, `delete from public.order_lines where order_line_id=1`)
		before := guardRows(t, independent)
		var withDigest map[string]any
		if err := json.Unmarshal(body, &withDigest); err != nil {
			t.Fatal(err)
		}
		withDigest["detail_digest"] = "sha256:" + strings.Repeat("0", 64)
		raw, err := json.Marshal(withDigest)
		if err != nil {
			t.Fatal(err)
		}
		code, answer := plain.submit(t, plain.appURL, raw)
		if code != http.StatusBadRequest || answer.Code != "INVALID_REQUEST" {
			t.Fatalf("digest to an unguarded operation: status=%d answer=%+v, want 400 INVALID_REQUEST", code, answer)
		}
		withDigest["workspaceRevision"] = plain.host.wiring.revision
		if raw, err = json.Marshal(withDigest); err != nil {
			t.Fatal(err)
		}
		code, answer = plain.submit(t, plain.hostURL, raw)
		if code != http.StatusBadRequest || answer.Code != "INVALID_REQUEST" {
			t.Fatalf("digest to the unguarded Host: status=%d answer=%+v, want 400 INVALID_REQUEST", code, answer)
		}
		detailGuardUnchanged(t, independent, before)
		code, answer = plain.submit(t, plain.appURL, body)
		detailGuardApplied(t, independent, before, code, answer)

		// The same unguarded Host starts under the raised level.
		raised := build.hostCommand(t, unguarded, raisedIsolationDSN(t, os.Getenv("TEI_TEST_POSTGRES_DSN")))
		startDetailGuardProcess(t, raised.cmd, raised.address, raised.stderr)
	})

	t.Run("partial detail read offers no form", func(t *testing.T) {
		detailGuardReset(t, db)
		app := build.generate(t, detailGuardWorkspace(t, true, true))
		address := freeLoopbackAddress(t)
		cmd := exec.Command(app, "-serve")
		cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+address,
			"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"), "TEI_TARGET_HOST_URL="+chain.hostURL)
		stderr := &bytes.Buffer{}
		cmd.Stderr = stderr
		startDetailGuardProcess(t, cmd, address, stderr)
		page := detailGuardPage(t, "http://"+address+"/detail?order_id=1001")
		if detailGuardFormTag.MatchString(page) {
			t.Fatalf("a partial read offers the operation:\n%s", page)
		}
		if !strings.Contains(page, `<p class="operation-unavailable" data-operation-id="`+detailGuardOperation+`">`) {
			t.Fatalf("the page does not say the operation is unavailable:\n%s", page)
		}
	})
}

const dayFormOperation = "order_entry.update.sales.order"

// dayFormWorkspace turns the reference approval into an ordinary update of the
// order's day, offered on the list row or, with guard, from the detail header.
func dayFormWorkspace(t *testing.T, guard bool) string {
	t.Helper()
	root := detailGuardWorkspace(t, guard, false)
	status, day := "            input status sales.order.status\n", "            input ordered_on sales.order.ordered_on\n"
	for path, edits := range map[string][]string{
		"semantic/sales/order-approval-actions.tei": {
			"    input status sales.order_status\n    outcome approved sales.order\n", "    input ordered_on std.date\n    output sales.order\n"},
		"applications/order-entry/patterns/order-transition-record.tei": {status, day},
		"applications/order-entry/patterns/approve-order-reference.tei": {status, day, "    transition sales.order.status from draft -> approved\n", ""},
		"databases/sales-core/contracts/order.tei":                      {"write sales.order.status", "write sales.order.ordered_on"},
		"databases/sales-core/query-realizations/order-find-by-id.sql":  {"    status,\n", "    status,\n    ordered_on,\n"},
		"databases/sales-core/query-realizations/order-find-by-id.tei": {
			"        column status -> sales.order.status\n", "        column status -> sales.order.status\n        column ordered_on -> sales.order.ordered_on\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(edits); i += 2 {
			if strings.Count(text, edits[i]) != 1 {
				t.Fatalf("%s does not hold %q exactly once", path, edits[i])
			}
			text = strings.Replace(text, edits[i], edits[i+1], 1)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A person who changes nothing about a day saves the day the page shows, so the
// page must show it in the form the operation reads.
func theGeneratedPageShowsADayTheOperationAccepts(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	build := buildDetailGuardBinaries(t)
	for name, guard := range map[string]bool{"list row": false, "guarded header": true} {
		t.Run(name, func(t *testing.T) {
			root := dayFormWorkspace(t, guard)
			host := buildGuardWiring(t, root, dayFormOperation, normalStartTransitionAction, db, nil)
			server := httptest.NewServer(host.wiring.Handler)
			t.Cleanup(server.Close)
			chain := startDetailGuardApp(t, build.generateOperation(t, root, dayFormOperation),
				detailGuardHost{address: strings.TrimPrefix(server.URL, "http://")})
			for _, scene := range []struct{ stored, entered, compared, saved string }{
				{"2026-11-05", "", "", "2026-11-05 v1"},
				{"2026-11-05", "2026-11-06", "", "2026-11-06 v2"},
				// An application generated before this form keeps stating the moment.
				{"2026-11-05", "2026-11-06", "2026-11-05T00:00:00Z", "2026-11-06 v2"},
				{"10000-01-02", "2026-11-06", "", "2026-11-06 v2"},
				{"infinity", "2026-11-06", "", "2026-11-06 v2"},
			} {
				detailGuardExec(t, db, `update public.orders set row_version = 1, ordered_on = '`+scene.stored+`' where order_id = 1001`)
				page := chain.listPage
				if guard {
					page = chain.detailPage
				}
				form := detailGuardFormBody.FindStringSubmatch(page(t))
				if form == nil {
					t.Fatalf("stored %s: the page offers no form", scene.stored)
				}
				var body map[string]any
				if err := json.Unmarshal([]byte(html.UnescapeString(form[1])), &body); err != nil {
					t.Fatal(err)
				}
				expected, _ := body["expected"].(map[string]any)
				if body["ordered_on"] != scene.stored || expected["ordered_on"] != scene.stored {
					t.Fatalf("stored %s: the page states %v", scene.stored, body)
				}
				if scene.entered != "" {
					body["ordered_on"] = scene.entered
				}
				if scene.compared != "" {
					expected["ordered_on"] = scene.compared
				}
				code, answer := host.send(t, chain.appURL, body)
				var saved string
				if err := db.QueryRow(`select to_char(ordered_on, 'YYYY-MM-DD') || ' v' || row_version from public.orders where order_id = 1001`).Scan(&saved); err != nil {
					t.Fatal(err)
				}
				if code != http.StatusOK || saved != scene.saved {
					t.Fatalf("stored %s, entered %q: %d %+v, the row holds %s", scene.stored, scene.entered, code, answer, saved)
				}
			}
		})
	}
}

// PostgreSQL pads a char(n) value; the padding is not part of what was shown.
func TestTheDeclaredDetailGuardComparesFixedLengthText(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	detailGuardExec(t, db, `alter table public.order_lines alter column item_code type char(10)`,
		`alter table public.orders alter column status type char(8)`) // pads 'draft', holds 'approved'
	independent := guardIndependentDB(t)
	chain := buildDetailGuardBinaries(t).start(t, detailGuardWorkspace(t, true, false))

	t.Run("unchanged applies", func(t *testing.T) {
		detailGuardReset(t, db)
		body := chain.guardedBody(t)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardApplied(t, independent, before, code, answer)
	})
	t.Run("changed conflicts", func(t *testing.T) {
		detailGuardReset(t, db)
		body := chain.guardedBody(t)
		detailGuardExec(t, db, `update public.order_lines set item_code='Z-900' where order_line_id=1`)
		before := guardRows(t, independent)
		code, answer := chain.submit(t, chain.appURL, body)
		detailGuardConflicted(t, code, answer)
		detailGuardUnchanged(t, independent, before)
	})
}

// Lines holding a day and a moment are guarded too (#9009). The application's
// session runs in another time zone than the Host's, and the database is set to a
// DateStyle other than ISO for both.
func TestTheDeclaredDetailGuardComparesDaysAndMoments(t *testing.T) {
	t.Run("the generated page shows a day the operation accepts", theGeneratedPageShowsADayTheOperationAccepts)

	db := normalStartDB(t)
	normalStartLineTables(t, db)
	detailGuardExec(t, db, `alter table public.order_lines add column received_at timestamptz`)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	for path, edit := range map[string][2]string{
		"semantic/sales/order.tei": {"    attribute shippedOn type std.date\n", "    attribute receivedAt type std.datetime\n"},
		"databases/sales-core/persistence/order-line.tei": {"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
			"    column sales.order_line.received_at -> received_at storage datetime-tz optional\n"},
		"databases/sales-core/query-realizations/order-line-find-by-order.sql": {"    shipped_on,\n", "    received_at,\n"},
		"databases/sales-core/query-realizations/order-line-find-by-order.tei": {"        column shipped_on -> sales.order_line.shipped_on\n",
			"        column received_at -> sales.order_line.received_at\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), edit[0]) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, edit[0])
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), edit[0], edit[0]+edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	parsed, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
	}
	query := parsed.Query()
	query.Set("datestyle", "SQL, DMY")
	query.Set("timezone", "Asia/Tokyo")
	parsed.RawQuery = query.Encode()
	hostDB, err := postgresdb.OpenSQL(parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer hostDB.Close()
	var dateStyle string
	if err := hostDB.QueryRow("show datestyle").Scan(&dateStyle); err != nil || dateStyle != "ISO, DMY" {
		t.Errorf("the Host's DateStyle is %q (%v), want ISO output with the configured field order", dateStyle, err)
	}
	host := build.hostCommand(t, root, parsed.String())
	startDetailGuardProcess(t, host.cmd, host.address, host.stderr)
	query.Set("timezone", "America/New_York")
	parsed.RawQuery = query.Encode()
	address := freeLoopbackAddress(t)
	cmd := exec.Command(build.generate(t, root), "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+address, "TEI_TARGET_PG_DSN="+parsed.String(), "TEI_TARGET_HOST_URL=http://"+host.address)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	startDetailGuardProcess(t, cmd, address, stderr)
	chain := detailGuardChain{appURL: "http://" + address, hostURL: "http://" + host.address, host: host}

	for _, scene := range []struct {
		name, change string
		conflicts    bool
	}{
		{"day and moment unchanged", ``, false},
		{"same moment written in another zone", `update public.order_lines set received_at='2026-12-01 09:00:00.123456+09' where order_line_id=1`, false},
		{"day changed", `update public.order_lines set shipped_on='2026-12-02' where order_line_id=1`, true},
		{"moment changed by one microsecond", `update public.order_lines set received_at='2026-12-01 00:00:00.123457+00' where order_line_id=1`, true},
		{"moment cleared", `update public.order_lines set received_at=null where order_line_id=1`, true},
		{"moment before the year 1 in UTC changed", `update public.order_lines set received_at='0001-01-01 00:00:00.000001+09' where order_line_id=2`, true},
		{"moment at the end of 9999 changed", `update public.order_lines set received_at='9999-12-31 23:59:59.000001+00' where order_line_id=3`, true},
	} {
		t.Run(scene.name, func(t *testing.T) {
			detailGuardReset(t, db)
			// Line 2 holds a moment a caller could not write (year 0 in UTC); the set
			// is still compared, so it stops neither the page nor a save. Line 3 holds
			// the last second of 9999 in UTC, the year 10000 in the Host's zone.
			detailGuardExec(t, db, `update public.order_lines set shipped_on='2026-12-01', received_at='2026-12-01 00:00:00.123456+00' where order_line_id=1`,
				`update public.order_lines set received_at='0001-01-01 00:00:00+09' where order_line_id=2`,
				`update public.order_lines set received_at='9999-12-31 23:59:59+00' where order_line_id=3`)
			body := chain.guardedBody(t)
			if scene.change != "" {
				detailGuardExec(t, db, scene.change)
			}
			before := guardRows(t, independent)
			code, answer := chain.submit(t, chain.appURL, body)
			if scene.conflicts {
				detailGuardConflicted(t, code, answer)
				detailGuardUnchanged(t, independent, before)
				return
			}
			detailGuardApplied(t, independent, before, code, answer)
		})
	}
}

// A declared update of one line meets a session that holds the line's header.
// It waits only where an operation compares the lines of that header (#9368).
func TestADeclaredLineUpdateWaitsForAHeaderWhoseLinesAreCompared(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	for _, guarded := range []bool{true, false} {
		t.Run(fmt.Sprintf("compared=%t", guarded), func(t *testing.T) {
			detailGuardReset(t, db)
			host := buildGuardWiring(t, detailGuardWorkspace(t, guarded, false), normalStartOperationID, normalStartHostAction, db, nil)
			server := httptest.NewServer(host.wiring.Handler)
			defer server.Close()
			var order, price string
			if err := db.QueryRow(`select order_id::text, unit_price::text from public.order_lines where order_line_id=3`).Scan(&order, &price); err != nil {
				t.Fatal(err)
			}
			holder, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = holder.Rollback() }()
			var pid int
			if err := holder.QueryRow(`select pg_backend_pid() from public.orders where order_id=` + order + ` for update`).Scan(&pid); err != nil {
				t.Fatal(err)
			}
			code, done := 0, make(chan struct{})
			go func() {
				defer close(done)
				code, _ = host.send(t, server.URL, map[string]any{
					"order_line_id": "3", "unit_price": "777", "expected": map[string]string{"unit_price": price},
					"expectedVersion": "1", "workspaceRevision": host.revision,
				})
			}()
			if guarded {
				waitBlockedBy(t, db, pid, done)
				if err := holder.Rollback(); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				t.Fatal("the update did not finish")
			}
			var stored string
			if err := db.QueryRow(`select unit_price::numeric(12,0)::text from public.order_lines where order_line_id=3`).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if code != http.StatusOK || stored != "777" {
				t.Errorf("status=%d stored=%s, want 200 and 777", code, stored)
			}
		})
	}
}

// The detail comparison and the permission check inside the save, in one request.
func TestTheDetailGuardAndThePermissionCheckShareOneSave(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	app := build.generate(t, root)

	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("application_name", "guard-confirm-host")
	dsn.RawQuery = query.Encode()
	host := build.hostCommand(t, root, dsn.String())
	t.Setenv("TEI_WEB_READ_PG_DSN", dsn.String())

	var asked atomic.Int64
	var level atomic.Value
	answer := func() error { return nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(context.Context, string, string) error { return nil },
			confirmEffect: func(ctx context.Context, tx *sql.Tx, _, _ string) error {
				asked.Add(1)
				var got string
				if err := tx.QueryRowContext(ctx, `show transaction_isolation`).Scan(&got); err != nil {
					return err
				}
				level.Store(got)
				return answer()
			},
		}, host.cmd.Args[1:])
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	waitHTTPWithStderr(t, "http://"+host.address+"/healthz", 25*time.Second, &bytes.Buffer{})

	address := freeLoopbackAddress(t)
	cmd := exec.Command(app, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+address,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"), "TEI_TARGET_HOST_URL=http://"+host.address)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	startDetailGuardProcess(t, cmd, address, stderr)
	chain := detailGuardChain{appURL: "http://" + address, hostURL: "http://" + host.address, host: host}

	shown := func(t *testing.T) []byte {
		t.Helper()
		var body map[string]any
		if err := json.Unmarshal(chain.guardedBody(t), &body); err != nil {
			t.Fatal(err)
		}
		body["workspaceRevision"] = host.wiring.revision
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	const drop = `delete from public.order_lines where order_line_id=1`
	allow := func() error { return nil }
	revoke := func() error { return errHostEffectDenied }
	broken := func() error { return errors.New("driver text") }
	for _, c := range []struct {
		name    string
		answer  func() error
		changed bool
		status  int
		code    string
	}{
		{"allowed and unchanged", allow, false, http.StatusOK, ""},
		{"allowed and a line changed", allow, true, http.StatusConflict, "SAVE_DETAIL_DIGEST_CONFLICT"},
		{"revoked", revoke, false, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"revoked and a line changed", revoke, true, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"unreadable permission", broken, false, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			detailGuardReset(t, db)
			body := shown(t)
			if c.changed {
				detailGuardExec(t, db, drop)
			}
			before := guardRows(t, independent)
			answer = c.answer
			asked.Store(0)
			code, got := chain.submit(t, chain.hostURL, body)
			if code != c.status || got.Code != c.code || strings.Contains(got.Message, "driver") {
				t.Fatalf("status=%d answer=%+v, want %d %s", code, got, c.status, c.code)
			}
			if asked.Load() != 1 || level.Load() != "read committed" {
				t.Fatalf("asked %d times at %v, want once at read committed", asked.Load(), level.Load())
			}
			if c.status == http.StatusOK {
				detailGuardApplied(t, independent, before, code, got)
				return
			}
			detailGuardUnchanged(t, independent, before)
		})
	}

	t.Run("allowed while a writer holds the header", func(t *testing.T) {
		detailGuardReset(t, db)
		body := shown(t)
		answer = allow
		before := guardRows(t, independent)
		writer, err := independent.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = writer.Rollback() }()
		var pid int
		if err := writer.QueryRow(`select pg_backend_pid() from public.orders where order_id=1001 for update`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Exec(drop); err != nil {
			t.Fatal(err)
		}
		var code int
		var got webcomposition.DeclaredUpdateAnswer
		var sent error
		finished := make(chan struct{})
		go func() { defer close(finished); code, got, sent = chain.post(t, chain.hostURL, body) }()
		waitBlockedBy(t, db, pid, finished)
		if err := writer.Commit(); err != nil {
			t.Fatal(err)
		}
		<-finished
		if sent != nil {
			t.Fatal(sent)
		}
		detailGuardConflicted(t, code, got)
		want := guardCopyRows(before)
		delete(want, "line|1")
		detailGuardUnchanged(t, independent, want)
	})

	t.Run("isolation raised while the Host runs", func(t *testing.T) {
		detailGuardReset(t, db)
		body := shown(t)
		answer = allow
		var database string
		if err := db.QueryRow(`select quote_ident(current_database())`).Scan(&database); err != nil {
			t.Fatal(err)
		}
		const reconnect = `select pg_terminate_backend(pid) from pg_stat_activity where application_name='guard-confirm-host'`
		t.Cleanup(func() { _, _ = db.Exec(`alter database ` + database + ` reset default_transaction_isolation`) })
		detailGuardExec(t, db, `alter database `+database+` set default_transaction_isolation='repeatable read'`, reconnect)
		before := guardRows(t, independent)
		asked.Store(0)
		last := ""
		for attempt := 0; attempt < 5 && last != "ENVIRONMENT_PREREQUISITE_MISMATCH"; attempt++ {
			code, got := chain.submit(t, chain.hostURL, body)
			t.Logf("attempt %d: %d %+v", attempt, code, got)
			last = got.Code
			detailGuardUnchanged(t, independent, before)
		}
		if last != "ENVIRONMENT_PREREQUISITE_MISMATCH" || asked.Load() != 0 {
			t.Fatalf("last code %q, asked %d times; want the isolation named before the permission is asked", last, asked.Load())
		}
	})
}

//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// multiOperationConfigs derives two per-operation startup configs from one
// verified session/CSRF/links configuration. The normal Host mounts both
// routes on one server; the generated application serves both routes too.
func multiOperationConfigs(t *testing.T, root string) (
	approveConfig, cancelConfig, authzPath string, sessionKey ed25519.PrivateKey, csrfIssuer webcomposition.CSRFIssuer,
) {
	t.Helper()
	base, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	raw, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	write := func(operationID, actionID string) string {
		t.Helper()
		copy := map[string]any{}
		for key, value := range document {
			copy[key] = value
		}
		copy["operationId"] = operationID
		copy["actionId"] = actionID
		raw, err := json.Marshal(copy)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "declared-update.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	approveConfig = write(normalStartTransitionOperation, normalStartTransitionAction)
	cancelConfig = write(guardCancelOperation, guardCancelAction)
	appendAuthorizationRule(t, authzPath, normalStartTransitionAction)
	appendAuthorizationRule(t, authzPath, guardCancelAction)
	return approveConfig, cancelConfig, authzPath, sessionKey, csrfIssuer
}

// startMultiOperationNormalChain runs one normally started reference Host with
// two -declared-update-config flags and one normally CLI-generated application
// with two -operation flags. No in-process handler is used.
func startMultiOperationNormalChain(t *testing.T, root, authzPath string, configs ...string) string {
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
	hostArgs := []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
	}
	for _, config := range configs {
		hostArgs = append(hostArgs, "-declared-update-config", config)
	}
	host := exec.Command(hostBinary, hostArgs...)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	host.Stderr = &stderr
	if err := host.Start(); err != nil {
		t.Fatalf("start the normal reference Host CLI: %v", err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_, _ = host.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+hostAddress+"/healthz", 25*time.Second, &stderr)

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
	cliArgs := []string{"target",
		"-workspace", root, "-out", dest, "-module", "example.com/two-operation-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	}
	for _, operationID := range []string{normalStartTransitionOperation, guardCancelOperation} {
		cliArgs = append(cliArgs, "-operation", operationID)
	}
	cliArgs = append(cliArgs, "-build", "-no-checkout")
	out, err := exec.Command(cli, cliArgs...).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target (two -operation flags): %v\n%s", err, out)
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
		t.Fatalf("read the generated two-operation binary: %v", err)
	}
	first, err := os.ReadFile(filepath.Join(dest, "operation.go"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(filepath.Join(dest, "operation_2.go"))
	if err != nil {
		t.Fatalf("the generated app has no second operation file: %v", err)
	}
	if !strings.Contains(string(first), `opRoute     = "/orders/approve-reference"`) ||
		!strings.Contains(string(second), `opRoute_2     = "/orders/cancel-reference"`) {
		t.Fatalf("the generated files do not carry both declared routes:\n%s\n%s", first, second)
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
	app.Stderr = &stderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated two-operation binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	waitHTTPWithStderr(t, "http://"+appAddress+"/healthz", 20*time.Second, &stderr)
	return "http://" + appAddress
}

func TestOneNormalHostAndOneGeneratedAppSelectTwoDeclaredOperationsByRoute(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := normalStartGuardedWorkspace(t, true)
	approveConfig, cancelConfig, authzPath, sessionKey, csrfIssuer := multiOperationConfigs(t, root)
	appURL := startMultiOperationNormalChain(t, root, authzPath, approveConfig, cancelConfig)

	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	approve, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartTransitionOperation)
	if err != nil {
		t.Fatal(err)
	}
	cancel, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", guardCancelOperation)
	if err != nil {
		t.Fatal(err)
	}
	if approve.Route == cancel.Route {
		t.Fatalf("two operations share route %s", approve.Route)
	}
	approveSender := guardWiringFixture{update: approve, sessionKey: sessionKey, csrfIssuer: csrfIssuer}
	cancelSender := guardWiringFixture{update: cancel, sessionKey: sessionKey, csrfIssuer: csrfIssuer}

	// Start from the public seed: order 1001 is draft and the guard attribute is
	// SQL NULL. One generated app selects approval by its route.
	before := guardRows(t, independent)
	code, answer := approveSender.send(t, appURL, map[string]any{"order_id": "1001", "expectedVersion": "1"})
	if code != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("approve via generated app: status=%d answer=%+v", code, answer)
	}
	want := guardCopyRows(before)
	want["order|1001"]["status"] = "approved"
	want["order|1001"]["row_version"] = float64(2)
	if code, answer = cancelSender.send(t, appURL, map[string]any{"order_id": "1002", "expectedVersion": "1"}); code != http.StatusForbidden {
		t.Fatalf("out-of-scope cancel via generated app: status=%d answer=%+v, want 403", code, answer)
	}
	if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
		t.Fatalf("out-of-scope route changed the database: got %v want %v", got, want)
	}
	// The same app selects cancellation by its other declared route. The guard
	// is NULL-satisfied and the fixed target is supplied by the generated route.
	code, answer = cancelSender.send(t, appURL, map[string]any{"order_id": "1001", "expectedVersion": "2"})
	if code != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("cancel via generated app: status=%d answer=%+v", code, answer)
	}
	want["order|1001"]["status"] = "cancelled"
	want["order|1001"]["row_version"] = float64(3)
	if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
		t.Fatalf("two-operation app changed the wrong rows: got %v want %v", got, want)
	}

	// Old version and old source stay refused on their declared routes.
	code, answer = cancelSender.send(t, appURL, map[string]any{"order_id": "1001", "expectedVersion": "2"})
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("old cancel version: status=%d answer=%+v, want 409 row-version", code, answer)
	}
	code, answer = approveSender.send(t, appURL, map[string]any{"order_id": "1001", "expectedVersion": "3"})
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
		t.Fatalf("old approve source: status=%d answer=%+v, want 409 expected-state", code, answer)
	}
	if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
		t.Fatalf("refused second-operation requests changed the database: got %v want %v", got, want)
	}
}

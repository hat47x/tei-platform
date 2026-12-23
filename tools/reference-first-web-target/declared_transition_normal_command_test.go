//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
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

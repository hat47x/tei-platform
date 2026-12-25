//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// normalStartReadOnlyAliasWorkspace is the normal declared-update fixture
// plus a second alias to the same sales_core database whose access is read.
func normalStartReadOnlyAliasWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
	path := filepath.Join(root, "applications", "order-entry", "application.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    database master {"
	if strings.Count(string(raw), anchor) != 1 {
		t.Fatal("application.tei does not hold the master alias exactly once")
	}
	insert := "    database archive_read {\n        target sales_core\n        access read\n    }\n\n"
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), anchor, insert+anchor, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// DSH-09 #9413 control: the one way to reach a unique writer and the normal
// Command guard at the real CLI→Host→PostgreSQL boundary.
func TestDSH09FullNormalCLIReadOnlyAliasStillRefusesCommand(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartReadOnlyAliasWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace with read-only alias: %v", err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order_line")
	if err != nil {
		t.Fatalf("derive declared update: %v", err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	address := freeLoopbackAddress(t)
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	hostBinary := filepath.Join(t.TempDir(), "first-web-target")
	if runtime.GOOS == "windows" {
		hostBinary += ".exe"
	}
	buildHost := exec.Command("go", "build", "-o", hostBinary, "./tools/reference-first-web-target")
	buildHost.Dir = repo
	if out, err := buildHost.CombinedOutput(); err != nil {
		t.Fatalf("build host: %v\n%s", err, out)
	}
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var hostStderr bytes.Buffer
	host.Stderr = &hostStderr
	if err := host.Start(); err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_, _ = host.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+address+"/healthz", 25*time.Second)

	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	buildCLI := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	buildCLI.Dir = repo
	if out, err := buildCLI.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/dsh09-9413-control",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target: %v\n%s", err, out)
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
		t.Fatalf("read generated binary: %v", err)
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
	app.Stderr = &hostStderr
	if err := app.Start(); err != nil {
		t.Fatalf("start generated app: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	body, _ := json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1",
	})
	request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(body))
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
	t.Logf("normal CLI→Host→PG result: status=%d answer=%+v", response.StatusCode, answer)
	if response.StatusCode != http.StatusBadRequest || answer.Code != "COMMAND_DATASOURCE_READ_ONLY" {
		t.Fatalf("read-only alias did not produce the predicted Command refusal: status=%d answer=%+v body=%s stderr=%s",
			response.StatusCode, answer, raw, hostStderr.String())
	}
	if after := normalStartSnapshot(t, db); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("refused update changed the database: %v", after)
	}
}

func normalStartReadOnlyVersionMappingWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const pkAndVersion = "    primary-key sales.order_line.order_line_id\n    version sales.order_line.version\n"
	if strings.Count(string(raw), pkAndVersion) != 1 {
		t.Fatal("order-line writer mapping does not hold the added version line exactly once")
	}
	mapping := strings.Replace(string(raw), pkAndVersion, "    primary-key sales.order_line.order_line_id\n", 1)
	if err := os.WriteFile(path, []byte(mapping), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := strings.Replace(mapping, "persist sales_core.order_line {", "persist sales_archive.order_line {", 1)
	archive = strings.Replace(archive, "    database sales_core\n", "    database sales_archive\n", 1)
	archive = strings.Replace(archive, "    table public.order_lines\n", "    table public.order_lines_archive\n", 1)
	archive = strings.Replace(archive, "    primary-key sales.order_line.order_line_id\n", "    primary-key sales.order_line.order_line_id\n    version sales.order_line.version\n", 1)
	archive = strings.Replace(archive, "    index order_lines_order_idx on sales.order.order_id\n", "", 1)
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "databases", "sales-archive", "database.tei"), "database sales_archive {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
	write(filepath.Join(root, "databases", "sales-archive", "persistence", "order-line-archive.tei"), archive)
	appPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	appRaw, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    database master {"
	if strings.Count(string(appRaw), anchor) != 1 {
		t.Fatal("application.tei does not hold master alias exactly once")
	}
	insert := "    database archive_read {\n        target sales_archive\n        access read\n    }\n\n"
	if err := os.WriteFile(appPath, []byte(strings.Replace(string(appRaw), anchor, insert+anchor, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func dsh09WaitHTTP(url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get(url)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("did not become healthy")
}
func TestDSH09FullNormalCLIReadOnlyVersionMappingHostRefusesDuplicateMapping(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartReadOnlyVersionMappingWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace with read-only alias: %v", err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order_line")
	if err != nil {
		t.Fatalf("derive declared update: %v", err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	address := freeLoopbackAddress(t)
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	hostBinary := filepath.Join(t.TempDir(), "first-web-target")
	if runtime.GOOS == "windows" {
		hostBinary += ".exe"
	}
	buildHost := exec.Command("go", "build", "-o", hostBinary, "./tools/reference-first-web-target")
	buildHost.Dir = repo
	if out, err := buildHost.CombinedOutput(); err != nil {
		t.Fatalf("build host: %v\n%s", err, out)
	}
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var hostStderr bytes.Buffer
	host.Stderr = &hostStderr
	if err := host.Start(); err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_, _ = host.Process.Wait()
	})
	if err := dsh09WaitHTTP("http://"+address+"/healthz", 25*time.Second); err == nil {
		t.Fatal("Host started with a second mapping for the same Data; expected startup refusal")
	} else if !strings.Contains(hostStderr.String(), "SAVE_PG_DUPLICATE_MAPPING") {
		t.Fatalf("Host health: %v; stderr=%s", err, hostStderr.String())
	} else {
		t.Logf("Host refused startup before serving the generated route: %s", strings.TrimSpace(hostStderr.String()))
		return
	}

	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	buildCLI := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	buildCLI.Dir = repo
	if out, err := buildCLI.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/dsh09-9413-control",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target: %v\n%s", err, out)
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
		t.Fatalf("read generated binary: %v", err)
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
	app.Stderr = &hostStderr
	if err := app.Start(); err != nil {
		t.Fatalf("start generated app: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	body, _ := json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": "0"},
	})
	request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(body))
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
	t.Logf("normal CLI→Host→PG result: status=%d answer=%+v", response.StatusCode, answer)
	if response.StatusCode != http.StatusUnprocessableEntity || answer.Code != "PRECONDITION_REQUIRED" {
		t.Fatalf("read-only alias did not produce the predicted Command refusal: status=%d answer=%+v body=%s stderr=%s",
			response.StatusCode, answer, raw, hostStderr.String())
	}
	if after := normalStartSnapshot(t, db); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("refused update changed the database: %v", after)
	}
}

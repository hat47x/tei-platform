//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// The normal CLI must be able to start the reference First Web Target with the
// declared update route. The route uses the existing session/CSRF/canonical
// authorization composition; the config file only supplies the already
// accepted verifier settings, not a new authentication product.
func TestZZImmutable(t *testing.T) {
	for _, shape := range []string{"capability-asks", "contract-only"} {
		t.Run(shape, func(t *testing.T) { zzImmutableRun(t, shape == "capability-asks") })
	}
}

func zzImmutableRun(t *testing.T, asks bool) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartWorkspace(t)
	zzImmutable(t, root, asks)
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
	if runtime.GOOS == "windows" {
		hostBinary += ".exe"
	}
	buildHost := exec.Command("go", "build", "-o", hostBinary, "./tools/reference-first-web-target")
	buildHost.Dir = repo
	if out, err := buildHost.CombinedOutput(); err != nil {
		t.Fatalf("build the normal reference Host CLI: %v\n%s", err, out)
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
	var hostStderr bytes.Buffer
	host.Stderr = &hostStderr
	if err := host.Start(); err != nil {
		t.Fatalf("start the normal reference Host CLI: %v", err)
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
		t.Fatalf("build the normal tei CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-command-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target -operation: %v\n%s", err, out)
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
		t.Fatalf("read the CLI-generated binary: %v", err)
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
		t.Fatalf("start the CLI-generated binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	t.Logf("derived mutable=%v", update.Mutable)
	send := func(label, base, subject string, body map[string]any) (int, webcomposition.DeclaredUpdateAnswer) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, err := http.NewRequest(http.MethodPost, base+update.Route, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, subject))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: subject, PrincipalID: "principal-" + subject})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(issued.Cookie)
		req.Header.Set("X-CSRF-Token", issued.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(got, &answer)
		t.Logf("%s -> %d %s", label, resp.StatusCode, strings.TrimSpace(string(got)))
		return resp.StatusCode, answer
	}
	appURL, hostURL := "http://"+appAddress, "http://"+address
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	immutable := map[string]any{"order_line_id": "3", "item_code": "Z-999", "expected": map[string]string{"item_code": "C-300"}, "expectedVersion": "1"}
	mixed := map[string]any{"order_line_id": "3", "item_code": "Z-999", "unit_price": "25", "expected": map[string]string{"item_code": "C-300", "unit_price": "0"}, "expectedVersion": "1"}
	direct := func(in map[string]any) map[string]any {
		out := map[string]any{"workspaceRevision": revision}
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	for _, c := range []struct {
		label, base, subject string
		body                 map[string]any
		denied               bool
	}{
		{"app/editor/immutable", appURL, "editor", immutable, false},
		{"app/editor/mixed", appURL, "editor", mixed, false},
		{"app/viewer/immutable", appURL, "viewer", immutable, false},
		{"host/editor/immutable", hostURL, "editor", direct(immutable), false},
		{"host/editor/mixed", hostURL, "editor", direct(mixed), false},
		{"host/viewer/immutable", hostURL, "viewer", direct(immutable), true},
	} {
		status, answer := send(c.label, c.base, c.subject, c.body)
		if status < 400 || status >= 500 || answer.Status == "applied" {
			t.Errorf("%s: want a refusal, got %d %+v", c.label, status, answer)
		}
		if c.denied && status != http.StatusForbidden {
			t.Errorf("%s: want 403, got %d", c.label, status)
		}
		if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("%s changed the database: %v", c.label, got)
		}
	}
	page, err := http.Get(appURL + "/?order_id=1001&selected=" + url.QueryEscape(`{"sales.order_line.order_line_id":"3"}`))
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(page.Body)
	page.Body.Close()
	t.Logf("screen: item_code input=%v unit_price input=%v", strings.Contains(string(html), `name="item_code"`), strings.Contains(string(html), `name="unit_price"`))
	saved := false
	for _, c := range []struct {
		label string
		body  map[string]any
	}{
		{"price only", map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}},
		{"price with the unchanged item_code", map[string]any{"order_line_id": "3", "unit_price": "25", "item_code": "C-300", "expected": map[string]string{"unit_price": "0", "item_code": "C-300"}, "expectedVersion": "1"}},
	} {
		if saved {
			break
		}
		status, _ := send("app/editor/"+c.label, appURL, "editor", c.body)
		saved = status == 200
	}
	want := append([]string(nil), before...)
	want[2] = "3|1001|2|C-300|5.00|25.00||v2"
	stored := strings.Join(normalStartSnapshot(t, db), "\n") == strings.Join(want, "\n")
	t.Logf("RESULT price change possible=%v, only line 3 price and version changed=%v", saved, stored)
	if !saved || !stored {
		t.Errorf("no request can change the price")
	}
}

func zzImmutable(t *testing.T, root string, asks bool) {
	t.Helper()
	for _, e := range [][3]string{
		{"semantic/sales/order.tei", "    attribute itemCode type std.code", "    attribute itemCode type std.code immutable"},
		{"databases/sales-core/contracts/order-line.tei", "    write sales.order_line.unit_price\n", "    write sales.order_line.unit_price\n    write sales.order_line.item_code\n"},
		{"semantic/sales/line-actions.tei", "    input unit_price std.money\n", "    input unit_price std.money\n    input item_code std.code\n"},
	} {
		if !asks && strings.HasSuffix(e[0], "line-actions.tei") {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(e[0]))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), e[1]) != 1 {
			t.Fatalf("%s: %q count=%d\n%s", e[0], e[1], strings.Count(string(raw), e[1]), raw)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), e[1], e[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

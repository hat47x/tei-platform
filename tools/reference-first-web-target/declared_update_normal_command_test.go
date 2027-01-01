//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/referenceread"
	"tei/internal/saveunit"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// The normal CLI must be able to start the reference First Web Target with the
// declared update route. The route uses the existing session/CSRF/canonical
// authorization composition; the config file only supplies the already
// accepted verifier settings, not a new authentication product.
func TestTheNormalReferenceHostCommandServesTheDeclaredUpdateFromACLIGeneratedApp(t *testing.T) {
	t.Run("a value the operation does not take is refused", aValueTheOperationDoesNotTakeIsRefused)
	t.Run("a row-taking update is refused on the declared route", aRowTakingUpdateIsRefusedOnTheDeclaredRoute)
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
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

	// key 4 is a real line of order 1002. It is outside the server-side
	// business context (order 1001) even though it is a valid row version in
	// the same table; it must be refused before the Command can write.
	outOfScope, err := json.Marshal(map[string]any{
		"order_line_id": "4", "unit_price": "125",
		"expected": map[string]string{"unit_price": "100"}, "expectedVersion": "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	outRequest, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(outOfScope))
	if err != nil {
		t.Fatal(err)
	}
	outRequest.Header.Set("Content-Type", "application/json")
	outRequest.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
	outCSRF, err := csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	outRequest.AddCookie(outCSRF.Cookie)
	outRequest.Header.Set("X-CSRF-Token", outCSRF.Token)
	outResponse, err := http.DefaultClient.Do(outRequest)
	if err != nil {
		t.Fatal(err)
	}
	rawOut, _ := io.ReadAll(outResponse.Body)
	outResponse.Body.Close()
	var outAnswer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(rawOut, &outAnswer)
	if outResponse.StatusCode != http.StatusForbidden || outAnswer.Status != "rejected" || outAnswer.Code != "TARGET_OUT_OF_SCOPE" {
		t.Fatalf("out-of-scope line: status=%d answer=%+v body=%s", outResponse.StatusCode, outAnswer, rawOut)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("out-of-scope line changed the database: %v", got)
	}

	body := map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected":        map[string]string{"unit_price": "0"},
		"expectedVersion": "1",
	}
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
	rawResponse, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(rawResponse, &answer)
	if response.StatusCode != 200 || answer.Status != "applied" {
		t.Fatalf("normal CLI Host route: status=%d answer=%+v body=%s stderr=%s", response.StatusCode, answer, rawResponse, hostStderr.String())
	}
	after := normalStartSnapshot(t, db)
	want := append([]string(nil), before...)
	if len(want) < 3 {
		t.Fatalf("before snapshot too short: %v", before)
	}
	want[2] = "3|1001|2|C-300|5.00|25.00||v2"
	if strings.Join(after, "\n") != strings.Join(want, "\n") {
		t.Fatalf("normal CLI Host route changed the wrong rows:\n got %v\nwant %v", after, want)
	}
}

func normalStartCommandConfig(t *testing.T, _ string) (string, string, ed25519.PrivateKey, webcomposition.CSRFIssuer) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csrfKey := bytes.Repeat([]byte("z"), 32)
	issued, err := webcomposition.NewCSRFIssuer(webcomposition.CSRFConfig{Key: csrfKey})
	if err != nil {
		t.Fatal(err)
	}
	// Add the normal action's grant to the existing legacy authorization fixture.
	authzRaw, err := os.ReadFile(legacyFixturePath(t, "authorization.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(authzRaw, &document); err != nil {
		t.Fatal(err)
	}
	document["rules"] = append(document["rules"].([]any), map[string]any{
		"organization_code": "SALES", "role_code": "ORDER_EDITOR", "action": "execute", "resource": normalStartHostAction, "effect": "allow",
	})
	authzRaw, _ = json.Marshal(document)
	authzPath := filepath.Join(t.TempDir(), "authorization.json")
	if err := os.WriteFile(authzPath, authzRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{
		"operationId": normalStartOperationID,
		"actionId":    normalStartHostAction,
		"session": map[string]any{
			"headerName":      normalStartHostHeader,
			"providerId":      normalStartHostProvider,
			"issuer":          normalStartHostIssuer,
			"clientId":        normalStartHostClientID,
			"keyId":           "k1",
			"publicKey":       base64.RawURLEncoding.EncodeToString(public),
			"principalPrefix": "principal-",
		},
		"csrfKey":      base64.RawURLEncoding.EncodeToString(csrfKey),
		"links":        map[string]string{"editor": "subject-order-editor", "viewer": "subject-order-viewer"},
		"scopeOrderId": "1001",
	}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "declared-update.json")
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath, authzPath, private, issued
}

// unboundLineUpdate is the declared line update with line_number permitted by the
// Contract and no Pattern stating an input binding. rowTaking makes the
// Capability take the line as one input instead of item by item.
func unboundLineUpdate(t *testing.T, rowTaking bool) (*sql.DB, webcomposition.DeclaredUpdateHandler, string) {
	t.Helper()
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	guardedShelfEdit(t, root, "databases/sales-core/contracts/order-line.tei", "    write sales.order_line.unit_price\n", "    write sales.order_line.unit_price\n    write sales.order_line.line_number\n")
	for _, pattern := range []string{"line-update.tei", "line-update-http.tei"} {
		full := filepath.Join(root, "applications", "order-entry", "patterns", pattern)
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		unbound := regexp.MustCompile(`(?m)^ +input .*\n`).ReplaceAllString(string(raw), "")
		if unbound == string(raw) {
			t.Fatalf("%s states no binding to remove", pattern)
		}
		if err := os.WriteFile(full, []byte(unbound), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if rowTaking {
		guardedShelfEdit(t, root, "semantic/sales/line-actions.tei", "    input order_line_id sales.order_line_id\n    input unit_price std.money\n", "    input order_line sales.order_line\n")
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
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
	handler := webcomposition.DeclaredUpdateHandler{Update: update, Revision: "r1", Invoker: command.Invoker{
		World: loaded.World, Executor: command.PostgresDataExecutor{World: loaded.World, Store: store},
		Authorizer: command.ReferenceAuthorizer{}, DurableStore: true,
	}}
	if _, err := db.Exec(`update public.order_lines set unit_price = 7, line_number = 2, row_version = 1 where order_line_id = 3`); err != nil {
		t.Fatal(err)
	}
	return db, handler, update.Route
}

// aValueTheOperationDoesNotTakeIsRefused: the Contract permits line_number, the
// Capability takes only unit_price and no Pattern states a binding. The Host must
// not answer applied for a line_number it drops.
func aValueTheOperationDoesNotTakeIsRefused(t *testing.T) {
	db, handler, route := unboundLineUpdate(t, false)
	for _, c := range []struct {
		body   string
		status int
		answer string
		saved  string
	}{
		{`{"order_line_id":"3","unit_price":"25","line_number":"9","expected":{"unit_price":"7","line_number":"2"},"expectedVersion":"1","workspaceRevision":"r1"}`, http.StatusBadRequest, "field line_number is not part of this operation", "7.00|2|1"},
		{`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"7"},"expectedVersion":"1","workspaceRevision":"r1"}`, http.StatusOK, `"applied"`, "25.00|2|2"},
	} {
		before := strings.Join(normalStartSnapshot(t, db), "\n")
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, route, strings.NewReader(c.body)))
		if after := strings.Join(normalStartSnapshot(t, db), "\n"); c.status != http.StatusOK && after != before {
			t.Errorf("sent %s: a refused request changed rows:\n%s\n%s", c.body, before, after)
		}
		var saved string
		if err := db.QueryRow(`select unit_price::numeric(12,2)||'|'||line_number||'|'||row_version from public.order_lines where order_line_id = 3`).Scan(&saved); err != nil {
			t.Fatal(err)
		}
		if answer.Code != c.status || !strings.Contains(answer.Body.String(), c.answer) || saved != c.saved {
			t.Errorf("sent %s: %d %s, the row holds %s; want %d %s, %s", c.body, answer.Code, answer.Body, saved, c.status, c.answer, c.saved)
		}
	}
}

// aRowTakingUpdateIsRefusedOnTheDeclaredRoute: a request states items, never the
// row the Capability takes, so the Command refuses it and no value is dropped.
func aRowTakingUpdateIsRefusedOnTheDeclaredRoute(t *testing.T) {
	db, handler, route := unboundLineUpdate(t, true)
	before := strings.Join(normalStartSnapshot(t, db), "\n")
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, route, strings.NewReader(
		`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"7"},"expectedVersion":"1","workspaceRevision":"r1"}`)))
	if answer.Code != http.StatusBadRequest || !strings.Contains(answer.Body.String(), "INVALID_COMMAND_INPUT") ||
		!strings.Contains(answer.Body.String(), "order_line") {
		t.Errorf("a row-taking update answered %d %s", answer.Code, answer.Body)
	}
	if after := strings.Join(normalStartSnapshot(t, db), "\n"); after != before {
		t.Errorf("a refused request changed rows:\n%s\n%s", before, after)
	}
}

// The candidate read answers only an authorized person, only a lookup the page
// declares, by its complete key, and only the declared outputs; a read that
// failed is not reported as an empty answer (#1127).
func TestTheEntryPageLookupReadsOnlyWhatThePageDeclares(t *testing.T) {
	world := ir.World{Applications: []application.Application{{ID: "app", Patterns: []application.Pattern{{ID: "app.entry", Interaction: &application.Interaction{
		Items: []application.InteractionItem{{Attribute: "d.code", Lookup: &application.InteractionLookup{Pattern: "app.ref",
			Outputs: []application.InteractionLookupOutput{{SourceAttribute: "r.name", Item: "d.name"}}}}},
	}}}}}}
	view := applicationview.View{Pattern: "app.entry", Items: []applicationview.Item{{Attribute: "d.code", Input: "text"}, {Attribute: "d.name", Input: "text"}}}
	lookups := []pageLookup{{Pattern: "app.ref", Keys: []string{"d.code"}}}
	allowed, reads := true, 0
	var result referenceread.Result
	var readErr error
	handler := referenceReads{application: "app", environment: "env",
		allowed: func(context.Context, webcomposition.Principal) (bool, error) { return allowed, nil },
		read: func(core.CanonicalID, map[string]string) (referenceread.Result, error) {
			reads++
			return result, readErr
		},
	}
	ask := func(query string) (int, string) {
		w := httptest.NewRecorder()
		handler.serve(w, httptest.NewRequest(http.MethodGet, "/entry?"+query, nil), webcomposition.Principal{}, world, view, lookups)
		return w.Code, w.Body.String()
	}
	const good = "lookup=app.ref&d.code=C-1"

	allowed = false
	if code, _ := ask(good); code != http.StatusForbidden || reads != 0 {
		t.Fatalf("unauthorized: %d, %d reads", code, reads)
	}
	allowed = true
	for _, query := range []string{"lookup=app.other&d.code=C-1", "lookup=app.ref", "lookup=app.ref&d.code=", "lookup=app.ref&d.name=x", good + "&d.name=x", good + "&x=%ZZ", good + "&d.code=%ZZ", "lookup=%ZZ"} {
		if code, _ := ask(query); code != http.StatusBadRequest || reads != 0 {
			t.Fatalf("%s: %d, %d reads", query, code, reads)
		}
	}

	result = referenceread.Result{RowCount: 1, Keys: []referenceread.Key{{MatchedInRow: true}},
		Rows: []map[string]any{{"r.name": "Ada", "r.secret": "hidden"}}}
	if code, body := ask(good); code != http.StatusOK || !strings.Contains(body, `"state":"row"`) || !strings.Contains(body, `"value":"Ada"`) || strings.Contains(body, "hidden") {
		t.Fatalf("row: %d %s", code, body)
	}
	result = referenceread.Result{}
	if _, body := ask(good); !strings.Contains(body, `"state":"no-row"`) {
		t.Fatalf("no row: %s", body)
	}
	readErr = driver.ContractQueryCardinalityError{Cardinality: "one"}
	if _, body := ask(good); !strings.Contains(body, `"state":"not-loaded"`) {
		t.Fatalf("a declared row that is missing: %s", body)
	}
	readErr = errors.New("connect to secret-host failed")
	if _, body := ask(good); !strings.Contains(body, `"state":"not-loaded"`) || !strings.Contains(body, "未取得") || strings.Contains(body, "secret-host") {
		t.Fatalf("failed read: %s", body)
	}
}

func TestAReferenceItemNeedsAReferenceEnvironment(t *testing.T) {
	_, err := referenceReads{}.pageLookup(ir.World{}, applicationview.View{}, "d", "app.ref")
	if err == nil || !strings.Contains(err.Error(), "referenceEnvironment") {
		t.Fatal(err)
	}
}

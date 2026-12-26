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
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	normalStartHostIssuer   = "https://idp.example.test/tenant-a"
	normalStartHostClientID = "tei-order-entry"
	normalStartHostProvider = "corp-idp"
	normalStartHostHeader   = "X-TEI-Identity-Token"
	normalStartHostAction   = "order_entry.line_update_http"
	normalStartOperationID  = "order_entry.update.sales.order_line"
)

type normalStartBindingAdapters func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f normalStartBindingAdapters) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

// normalStartWorkspace is the same public fixture the #9289 test derives from:
// a temporary copy with a row version, a narrow write scope, and a command
// pattern whose http-api binding is the only route declaration.
func normalStartWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyWorkspaceForRuleChange(t, referenceWorkspacePath(t), root)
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
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n}", "    attribute shippedOn type std.date\n    attribute version type std.integer\n}")
	edit("semantic/sales/order.tei",
		"    attribute orderedOn type std.date\n    relation customer",
		"    attribute orderedOn type std.date\n    attribute version type std.integer\n    relation customer")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n    column sales.order_line.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    primary-key sales.order_line.order_line_id\n",
		"    primary-key sales.order_line.order_line_id\n    version sales.order_line.version\n")
	edit("databases/sales-core/persistence/order.tei",
		"    column sales.order.ordered_on -> ordered_on storage date optional\n",
		"    column sales.order.ordered_on -> ordered_on storage date optional\n    column sales.order.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order.tei",
		"    primary-key sales.order.order_id\n",
		"    primary-key sales.order.order_id\n    version sales.order.version\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column shipped_on -> sales.order_line.shipped_on\n        column row_version -> sales.order_line.version\n")
	edit("databases/sales-core/contracts/order-line.tei", "    read sales.order_line\n", "    read sales.order_line\n    write sales.order_line.unit_price\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.sql", "    shipped_on\nFROM", "    shipped_on,\n    row_version\nFROM")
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
	write("semantic/sales/line-actions.tei", `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    output sales.order_line
    effect update sales.order_line
}
`)
	write("applications/order-entry/patterns/line-update.tei", `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.unit_price
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
        }
    }
}
`)
	write("applications/order-entry/patterns/line-update-http.tei", `pattern order_entry.line_update_http command {
    capability sales.update_line
    interaction {
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            bind http-api {
                route "/order-lines/unit-price"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/update-line.tei", "realize sales.update_line with custom go\n")
	return root
}

func normalStartDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; normal-start Host evidence not run")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" {
		t.Fatalf("refusing to modify a database without the disposable confirmation tei_fixture")
	}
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

func normalStartLineTables(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`drop table if exists public.order_lines`, `drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date, row_version bigint not null default 1, payment_instruction_no varchar)`,
		`create table public.order_lines (order_line_id bigint primary key, order_id bigint not null, line_number bigint not null, item_code varchar not null, quantity numeric not null, unit_price numeric not null, shipped_on date, row_version bigint not null default 1)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines`)
		_, _ = db.Exec(`drop table if exists public.orders`)
	})
	fixtures := filepath.Join(referenceWorkspacePath(t), "..", "..", "testdata", "destination-order-change")
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("seed %s: %v", seed, err)
		}
	}
}

func normalStartSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	rows, err := db.Query(`select order_line_id||'|'||order_id||'|'||line_number||'|'||item_code||'|'||quantity::numeric(12,2)||'|'||unit_price::numeric(12,2)||'|'||coalesce(shipped_on::text,'')||'|v'||row_version from public.order_lines order by order_line_id`)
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
	orders, err := db.Query(`select 'order|'||order_id||'|'||status||'|'||total_amount::numeric(12,2)||'|v'||row_version from public.orders order by order_id`)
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
	return out
}

func normalStartToken(t *testing.T, key ed25519.PrivateKey, subject string) string {
	t.Helper()
	b64 := base64.RawURLEncoding.EncodeToString
	header, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1"})
	claims, _ := json.Marshal(map[string]any{
		"iss": normalStartHostIssuer, "sub": subject, "aud": normalStartHostClientID,
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix(),
	})
	signing := b64(header) + "." + b64(claims)
	return signing + "." + b64(ed25519.Sign(key, []byte(signing)))
}

func normalStartWaitHTTP(t *testing.T, url string, timeout time.Duration) {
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
	t.Fatalf("the server at %s did not become healthy", url)
}

func normalStartHostAndServer(t *testing.T, db *sql.DB, root string) (string, operations.DeclaredUpdate, ed25519.PrivateKey, webcomposition.CSRFIssuer) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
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
	invoker := command.Invoker{
		World:        loaded.World,
		Executor:     command.PostgresDataExecutor{World: loaded.World, Store: store},
		Authorizer:   command.ReferenceAuthorizer{},
		DurableStore: true,
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := webcomposition.TokenSessionVerifier{
		HeaderName: normalStartHostHeader,
		Config: oidclogin.Config{
			ProviderID: normalStartHostProvider, ExpectedIssuer: normalStartHostIssuer,
			ClientID: normalStartHostClientID, ClockSkew: 30 * time.Second,
			Keys: []oidcjws.Key{{Kid: "k1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return "principal-" + identity.Subject, nil
		},
		Now: time.Now,
	}
	csrfConfig := webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("n"), 32)}
	csrfVerifier, err := webcomposition.NewCSRFVerifier(csrfConfig)
	if err != nil {
		t.Fatal(err)
	}
	csrfIssuer, err := webcomposition.NewCSRFIssuer(csrfConfig)
	if err != nil {
		t.Fatal(err)
	}
	usersPath := legacyFixturePath(t, "users.json")
	users, err := legacyauth.LoadFixtureStore(usersPath)
	if err != nil {
		t.Fatal(err)
	}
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
	rule, err := legacyauthorization.LoadFixtureRule(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	adapter := legacyauthorization.Adapter{Store: users, Rule: rule}
	links := func(_ context.Context, origin webcomposition.ExternalSubject) (webcomposition.SubjectLink, bool, error) {
		if origin.ProviderID != normalStartHostProvider || origin.Issuer != normalStartHostIssuer {
			return webcomposition.SubjectLink{}, false, nil
		}
		switch origin.Subject {
		case "editor":
			return webcomposition.SubjectLink{PrincipalID: "principal-editor", SubjectID: "subject-order-editor"}, true, nil
		case "viewer":
			return webcomposition.SubjectLink{PrincipalID: "principal-viewer", SubjectID: "subject-order-viewer"}, true, nil
		}
		return webcomposition.SubjectLink{}, false, nil
	}
	authorize, err := webcomposition.NewCanonicalActionAuthorizer(
		driver.NewResolver(loaded.World), "order_entry", normalStartHostAction, links,
		normalStartBindingAdapters(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/security.authorize" {
				return nil, errors.New("unexpected authorization binding")
			}
			return adapter, nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	host, err := webcomposition.NewHost(webcomposition.Policy{
		Path: update.Route, Method: http.MethodPost, ActionID: normalStartHostAction,
		Providers: map[string]string{normalStartHostProvider: normalStartHostIssuer},
	}, webcomposition.Dependencies{
		VerifySession: verifier.VerifySession,
		VerifyCSRF:    csrfVerifier.VerifyCSRF,
		Authorize:     authorize,
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			webcomposition.DeclaredUpdateHandler{Update: update, Invoker: invoker, Revision: revision}.ServeHTTP(w, r)
		}),
		Audit: func(webcomposition.AuditRecord) {},
	})
	if err != nil {
		t.Fatal(err)
	}

	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			declaredUpdate: &declaredUpdateWiring{Route: update.Route, Handler: host},
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", usersPath, "-legacy-authorization", authzPath,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("normal Host server did not stop after context cancellation")
		}
	})
	waitForHealth(t, address, done)
	return "http://" + address, update, private, csrfIssuer
}

func TestTheNormalReferenceHostStartupServesTheDeclaredUpdateFromACLIGeneratedApp(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartWorkspace(t)
	hostURL, update, sessionKey, csrfIssuer := normalStartHostAndServer(t, db, root)

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the normal CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-start-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal CLI target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal CLI target did not answer an OK envelope: %v\n%s", err, out)
	}
	binary := filepath.Join(dest, envelope.Result.BinaryPath)
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("the normal CLI binary %s is not present: %v", binary, err)
	}
	// The published name has no platform extension; copy the CLI-generated
	// executable to an executable name this platform can start.
	contents, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, contents, 0o700); err != nil {
		t.Fatal(err)
	}

	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL,
	)
	var stderr bytes.Buffer
	app.Stderr = &stderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	// The body carries the reading from the generated /identity route (key 3,
	// displayed unit price 0, displayed version 1). The caller does not state
	// a Workspace revision; the generated operation.go adds the revision it was
	// generated from.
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
	rawResponse, _ := io.ReadAll(response.Body)
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(rawResponse, &answer)
	if response.StatusCode != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("normal-start declared update: status=%d answer=%+v body=%s", response.StatusCode, answer, rawResponse)
	}
	after := normalStartSnapshot(t, db)
	want := append([]string(nil), before...)
	if len(want) < 3 {
		t.Fatalf("before snapshot too short: %v", before)
	}
	want[2] = "3|1001|2|C-300|5.00|25.00||v2"
	if strings.Join(after, "\n") != strings.Join(want, "\n") {
		t.Fatalf("normal-start declared update changed the wrong rows:\n got %v\nwant %v", after, want)
	}
	_ = stderr
}

// The generated page shows a stored day as its first instant in UTC
// (`formatCell` of the pgx time.Time). A caller can still change that day:
// the expected value is compared as stored, while the written value stays the
// strict YYYY-MM-DD date the form accepts. This is the #9425 date regression
// that unit tests alone did not catch (C01 8085252717).
func theNormalGeneratedPageCanChangeADate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	for path, swaps := range map[string][]string{
		"semantic/sales/line-actions.tei":                        {"input unit_price std.money", "input shipped_on std.date"},
		"applications/order-entry/patterns/line-update.tei":      {"unit_price", "shipped_on"},
		"applications/order-entry/patterns/line-update-http.tei": {"input unit_price sales.order_line.unit_price", "input shipped_on sales.order_line.shipped_on"},
		"databases/sales-core/contracts/order-line.tei":          {"write sales.order_line.unit_price", "write sales.order_line.shipped_on"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), swaps[0]) {
			t.Fatalf("%s lacks %q", path, swaps[0])
		}
		if err := os.WriteFile(full, []byte(strings.ReplaceAll(string(raw), swaps[0], swaps[1])), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hostURL, update, sessionKey, csrfIssuer := normalStartHostAndServer(t, db, root)

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the normal CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-start-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal CLI target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal CLI target did not answer an OK envelope: %v\n%s", err, out)
	}
	binary := filepath.Join(dest, envelope.Result.BinaryPath)
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("the normal CLI binary %s is not present: %v", binary, err)
	}
	contents, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, contents, 0o700); err != nil {
		t.Fatal(err)
	}

	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL,
	)
	var stderr bytes.Buffer
	app.Stderr = &stderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	formTag := regexp.MustCompile(`<form class="operation"[^>]*data-operation-id="` + regexp.QuoteMeta(normalStartOperationID) + `"[^>]*>`)
	formBody := regexp.MustCompile(`data-body="([^"]*)"`)
	for _, scene := range []struct {
		name, stored, entered, wantStatus, wantRow string
	}{
		{"a date can be changed", "2026-11-05", "2026-11-06", "200", "2026-11-06 v2"},
		{"a date outside the writable years can be corrected", "10000-01-02", "2026-11-06", "200", "2026-11-06 v2"},
		{"infinity can be corrected", "infinity", "2026-11-06", "200", "2026-11-06 v2"},
		{"a date typed ambiguously is refused", "2026-11-05", "05/11/2026", "400", "2026-11-05 v1"},
		{"a change after the page was shown conflicts", "2026-11-05", "changed after shown", "409", "2026-11-07 v1"},
		{"the page's own shown date is not a writable spelling", "2026-11-05", "as shown", "400", "2026-11-05 v1"},
	} {
		t.Run(scene.name, func(t *testing.T) {
			if _, err := db.Exec(`update public.order_lines set shipped_on = $1::text::date, row_version = 1 where order_line_id = 3`, scene.stored); err != nil {
				t.Fatal(err)
			}
			target := "http://" + appAddress + "/?" + url.Values{"order_id": {"1001"}, "selected": {`{"sales.order_line.order_line_id":"3"}`}}.Encode()
			response, err := http.Get(target)
			if err != nil {
				t.Fatal(err)
			}
			page, _ := io.ReadAll(response.Body)
			response.Body.Close()
			tag := formTag.FindString(string(page))
			found := formBody.FindStringSubmatch(tag)
			if found == nil {
				t.Fatalf("the generated page did not offer the date update form (GET %d)\n%s", response.StatusCode, page)
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(html.UnescapeString(found[1])), &body); err != nil {
				t.Fatal(err)
			}
			switch scene.entered {
			case "as shown":
			case "changed after shown":
				body["shipped_on"] = "2026-11-06"
				if _, err := db.Exec(`update public.order_lines set shipped_on = '2026-11-07' where order_line_id = 3`); err != nil {
					t.Fatal(err)
				}
			default:
				body["shipped_on"] = scene.entered
			}
			raw, _ := json.Marshal(body)
			request, _ := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
			issued, err := csrfIssuer.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor"})
			if err != nil {
				t.Fatal(err)
			}
			request.AddCookie(issued.Cookie)
			request.Header.Set("X-CSRF-Token", issued.Token)
			answered, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			answer, _ := io.ReadAll(answered.Body)
			answered.Body.Close()
			var after string
			if err := db.QueryRow(`select shipped_on::text || ' v' || row_version from public.order_lines where order_line_id = 3`).Scan(&after); err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(answered.StatusCode) != scene.wantStatus || after != scene.wantRow {
				t.Fatalf("POST %s: status=%d want=%s, row=%q want=%q, body=%s", scene.entered, answered.StatusCode, scene.wantStatus, after, scene.wantRow, answer)
			}
			t.Logf("stored=%s entered=%s: %d, row %s, answer=%s", scene.stored, scene.entered, answered.StatusCode, after, answer)
		})
	}
}

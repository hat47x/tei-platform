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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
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

// A Capability input whose name is bound to another attribute is refused where
// the declaration becomes a declared update: CLI generation and Host wiring.
// The positive declaration is exercised by the existing generated-app -> Host
// tests.
func TestAMisboundDeclaredUpdateIsRefusedBeforeCLIGenerationAndHostWiring(t *testing.T) {
	root := normalStartWorkspace(t)
	patternPath := filepath.Join(root, "applications", "order-entry", "patterns", "line-update-http.tei")
	raw, err := os.ReadFile(patternPath)
	if err != nil {
		t.Fatal(err)
	}
	const original = "            input unit_price sales.order_line.unit_price\n"
	const misbound = "            input unit_price sales.order_line.quantity\n"
	if strings.Count(string(raw), original) != 1 {
		t.Fatalf("line-update-http does not hold the original unit_price binding exactly once")
	}
	if err := os.WriteFile(patternPath, []byte(strings.Replace(string(raw), original, misbound, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	// The misbound declaration still loads and validates; only the update
	// derivation refuses it, before either entry can generate or listen.
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the misbound declaration no longer reaches the derivation boundary: %v", err)
	}
	db := normalStartDB(t)
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	want := "input unit_price is bound to attribute sales.order_line.quantity"
	_, err = buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
	)
	if err == nil || !strings.Contains(err.Error(), want) ||
		!strings.Contains(err.Error(), "request field named unit_price is attribute sales.order_line.unit_price") {
		t.Fatalf("Host wiring error=%v, want the misbound Capability input refused with both attributes", err)
	}

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tei CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/misbound-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err == nil {
		t.Fatalf("CLI generated a misbound declared update: %s", out)
	}
	if !strings.Contains(string(out), want) {
		t.Fatalf("CLI generation error does not name the misbinding: %v\n%s", err, out)
	}
}

// An attribute that the Contract permits writing but no Capability input names
// is not this operation's request field. It is removed from the request
// projection, so CLI generation and Host wiring stay usable for operations
// sharing that write scope, while an explicit memo field is refused before any
// write instead of being silently dropped.
func TestAWriteScopeFieldWithoutCapabilityInputIsRemovedFromTheGeneratedRequest(t *testing.T) {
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
	// Add a writable attribute to the Contract and mapping but to no Capability
	// input or command binding. It stays a permitted Database Contract write,
	// but this operation's request must not offer it.
	edit("semantic/sales/order.tei",
		"    attribute version type std.integer\n}",
		"    attribute version type std.integer\n    attribute memo type std.text\n}")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.version -> row_version storage int64 required\n",
		"    column sales.order_line.version -> row_version storage int64 required\n    column sales.order_line.memo -> memo storage varchar optional\n")
	edit("databases/sales-core/contracts/order-line.tei",
		"    write sales.order_line.unit_price\n",
		"    write sales.order_line.unit_price\n    write sales.order_line.memo\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the write-scope declaration no longer reaches the derivation boundary: %v", err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("a shared write scope whose Capability omits memo must derive: %v", err)
	}
	if _, offered := update.Mutable["memo"]; offered {
		t.Fatalf("DeclaredUpdate.Mutable still offers memo: %v", update.Mutable)
	}
	if update.Mutable["unit_price"] != "sales.order_line.unit_price" {
		t.Fatalf("the supported mutable field unit_price is missing: %v", update.Mutable)
	}
	db := normalStartDB(t)
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	_, err = buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
	)
	if err != nil {
		t.Fatalf("Host wiring must still accept the shared write scope: %v", err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	bodyText := `{"order_line_id":"3","unit_price":"25","memo":"x","expected":{"unit_price":"0"},"expectedVersion":"1"}`
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(bodyText), &body); err != nil {
		t.Fatal(err)
	}
	if _, status, answer := webcomposition.ValidateDeclaredUpdateRequest(update, revision, body); status != http.StatusBadRequest ||
		answer == nil || answer.Code != "INVALID_REQUEST" || !strings.Contains(answer.Message, "field memo is not part of this operation") {
		t.Fatalf("explicit memo field: status=%d answer=%+v, want 400 INVALID_REQUEST naming memo", status, answer)
	}
	delete(body, "memo")
	body["workspaceRevision"], _ = json.Marshal(revision)
	if _, status, answer := webcomposition.ValidateDeclaredUpdateRequest(update, revision, body); status != 0 || answer != nil {
		t.Fatalf("the supported request without memo: status=%d answer=%+v", status, answer)
	}

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tei CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/write-scope-only-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("CLI must generate the shared-write-scope operation without memo in its request: %v\n%s", err, out)
	}
}

func declaredUpdateProjectionInputNames(t *testing.T, world ir.World) (formField, preconditionField, dialogueField, apiField bool) {
	t.Helper()
	form, err := operations.BuildOperationForm(world, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	for _, field := range form.Fields {
		if string(field.Name) == "unit_price" && !field.ReadOnly {
			formField = true
		}
	}
	for _, pre := range form.ReadPreconditions {
		for _, name := range pre.Fields {
			if string(name) == "unit_price" {
				preconditionField = true
			}
		}
	}
	channel, err := operations.BuildDialogueChannel(world, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	for _, slot := range channel.Slots {
		if string(slot.Name) == "unit_price" && !slot.ReadOnly {
			dialogueField = true
		}
	}
	api, err := operations.BuildOperationAPI(world, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	schema, _ := api.Components.Schemas[api.Operation+"Input"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props["unit_price"]; ok {
		apiField = true
	}
	return
}

func declaredUpdateBuildCLI(t *testing.T) string {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tei CLI: %v\n%s", err, out)
	}
	return cli
}

func declaredUpdateGenerate(t *testing.T, cli, root string) ([]byte, error) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "app")
	return exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/binding-contract-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
}

// A Capability input whose name differs from the attribute it is bound to is
// still that attribute's binding. The update scope and the API/Form/Dialogue/
// ReadPreconditions all name the attribute's field, but the generated route can
// only send the Capability's own input names: it is refused before generation
// and before Host wiring, not silently mis-written.
func TestACapabilityInputAliasKeepsItsAttributeInTheScopeAndTheRouteIsRefused(t *testing.T) {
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
	edit("semantic/sales/line-actions.tei", "    input unit_price std.money\n", "    input price std.money\n")
	edit("applications/order-entry/patterns/line-update.tei",
		"            input unit_price sales.order_line.unit_price\n",
		"            input price sales.order_line.unit_price\n")
	edit("applications/order-entry/patterns/line-update-http.tei",
		"            input unit_price sales.order_line.unit_price\n",
		"            input price sales.order_line.unit_price\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := operations.BuildOperationContract(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("the aliased binding lost the derived scope: %+v", contract.UpdateScope)
	}
	scoped := false
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order_line.unit_price" {
			scoped = true
		}
	}
	if !scoped {
		t.Fatalf("an input bound under another name left the update scope: %v", contract.UpdateScope.Attributes)
	}
	formField, preconditionField, dialogueField, apiField := declaredUpdateProjectionInputNames(t, loaded.World)
	if !formField || !preconditionField || !dialogueField || !apiField {
		t.Fatalf("the projections do not agree on the aliased attribute's field: form=%v expected=%v dialogue=%v api=%v",
			formField, preconditionField, dialogueField, apiField)
	}
	want := "Capability sales.update_line input price is not a Key or client-mutable field of the declared update request"
	if _, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID)); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("the alias declaration must be refused before the route can be generated: %v", err)
	}
	db := normalStartDB(t)
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	if _, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
	); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Host wiring error=%v, want the alias declaration refused before listening", err)
	}
	cli := declaredUpdateBuildCLI(t)
	out, err := declaredUpdateGenerate(t, cli, root)
	if err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("CLI generation must refuse the alias declaration and name the capability input: err=%v\n%s", err, out)
	}
}

// A Pattern may bind only some of a Capability's inputs. An unbound input keeps
// its attribute-local name, which is the request field's own attribute; the
// projections and normal generation/Host wiring agree on it.
func TestAPartiallyBoundUpdateProjectsAndGeneratesTheUnboundInput(t *testing.T) {
	root := normalStartWorkspace(t)
	patternPath := filepath.Join(root, "applications", "order-entry", "patterns", "line-update.tei")
	raw, err := os.ReadFile(patternPath)
	if err != nil {
		t.Fatal(err)
	}
	const bound = "            input unit_price sales.order_line.unit_price\n"
	if strings.Count(string(raw), bound) != 1 {
		t.Fatalf("line-update does not hold the unit_price binding exactly once")
	}
	if err := os.WriteFile(patternPath, []byte(strings.Replace(string(raw), bound, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	formField, preconditionField, dialogueField, apiField := declaredUpdateProjectionInputNames(t, loaded.World)
	if !formField || !preconditionField || !dialogueField || !apiField {
		t.Fatalf("the projections do not agree on the unbound input's attribute field: form=%v expected=%v dialogue=%v api=%v",
			formField, preconditionField, dialogueField, apiField)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatalf("a partially bound update must derive: %v", err)
	}
	if update.Mutable["unit_price"] != "sales.order_line.unit_price" {
		t.Fatalf("the unbound input did not resolve by its attribute-local name: %v", update.Mutable)
	}
	db := normalStartDB(t)
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	if _, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
	); err != nil {
		t.Fatalf("Host wiring refused a partially bound update: %v", err)
	}
	cli := declaredUpdateBuildCLI(t)
	if out, err := declaredUpdateGenerate(t, cli, root); err != nil {
		t.Fatalf("CLI refused to generate a partially bound update: %v\n%s", err, out)
	}
}

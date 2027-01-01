//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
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
	// Distinguish separate logins even when the fixture clock repeats a second.
	var tokenID [16]byte
	if _, err := rand.Read(tokenID[:]); err != nil {
		t.Fatal(err)
	}
	claims, _ := json.Marshal(map[string]any{
		"jti": b64(tokenID[:]),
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

const (
	noteOperation = "order_entry.create.sales.shelf_note"
	noteRoute     = "/shelf-notes"
	omitted       = "(the item is not sent)"
)

// shelfNoteWorkspace adds one public synthetic Data whose create the application
// declares for HTTP. extraItem is one more item of the entry page.
func shelfNoteWorkspace(t *testing.T, extraItem string) string {
	t.Helper()
	root := normalStartWorkspace(t)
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
	names := []string{"note_code", "urgent", "due", "weight", "memo", "seen"}
	types := []string{"sales.note_code", "std.boolean", "std.date", "std.decimal", "std.text", "sales.seen_at"}
	inputs, items, bindings := "", "", ""
	for i, name := range names {
		inputs += "    input " + name + " " + types[i] + "\n"
		items += "        item sales.shelf_note." + name + "\n"
		bindings += "            input " + name + " sales.shelf_note." + name + "\n"
	}
	write("semantic/sales/shelf-note.tei", `namespace sales

type NoteCode from std.code
type SeenAt from std.datetime

data ShelfNote {
    attribute noteCode type sales.note_code required
    attribute urgent type std.boolean required
    attribute due type std.date
    attribute weight type std.decimal
    attribute memo type std.text
    attribute seen type sales.seen_at
    attribute writtenBy type std.text
}

capability sales.shelf_note.add {
`+inputs+`    output sales.shelf_note
    effect create sales.shelf_note
}
`)
	write("databases/sales-core/persistence/shelf-note.tei", `persist sales_core.shelf_note {
    database sales_core
    semantic sales.shelf_note
    table public.shelf_notes

    column sales.shelf_note.note_code -> note_code storage varchar required
    column sales.shelf_note.urgent -> urgent storage boolean required
    column sales.shelf_note.due -> due storage date optional
    column sales.shelf_note.weight -> weight storage decimal optional
    column sales.shelf_note.memo -> memo storage varchar optional
    column sales.shelf_note.seen -> seen storage datetime-tz optional
    column sales.shelf_note.written_by -> written_by storage varchar optional

    primary-key sales.shelf_note.note_code
}
`)
	write("applications/order-entry/patterns/shelf-note-record.tei", `pattern order_entry.shelf_note_record record {
    data sales.shelf_note
    interaction {
`+items+extraItem+`        command sales.shelf_note.add {
`+bindings+`        }
    }
}
`)
	write("applications/order-entry/patterns/add-shelf-note.tei", `pattern order_entry.add_shelf_note command {
    capability sales.shelf_note.add
    interaction {
        command sales.shelf_note.add {
`+bindings+`            bind http-api {
                route "`+noteRoute+`"
                method post
                body json
            }
        }
    }
}
`)
	appPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	write("applications/order-entry/application.tei", strings.Replace(string(app), "application order_entry {", "application order_entry {\n    time-zone Asia/Tokyo", 1))
	write("applications/order-entry/realizations/add-shelf-note.tei", "realize sales.shelf_note.add with custom go\n")
	return root
}

func page(t *testing.T, route, token string) []byte {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, route, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(normalStartHostHeader, token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The normal Host start serves the entry page of a declared create on its own
// route, and the page's button saves what the page shows. The permission is asked
// before the save and again inside its transaction.
func TestTheNormalHostStartServesADeclaredCreatePage(t *testing.T) {
	db := normalStartDB(t)
	run := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.shelf_notes, public.note_permission; drop sequence if exists public.shelf_note_inserts; drop function if exists public.count_shelf_note_insert()`)
	})
	run(`drop table if exists public.shelf_notes, public.note_permission`)
	run(`create table public.shelf_notes (note_code varchar(6) primary key, urgent boolean not null, due date default '2000-01-01', weight numeric(6,2) default 9, memo varchar, seen timestamptz default now(), written_by varchar default 'db')`)
	run(`create table public.note_permission (subject varchar primary key, enabled boolean not null)`)
	// A sequence keeps its count through a rollback, so it tells a refusal before the
	// insert from an insert that was undone.
	run(`drop sequence if exists public.shelf_note_inserts`)
	run(`create sequence public.shelf_note_inserts`)
	run(`create or replace function public.count_shelf_note_insert() returns trigger language plpgsql as $$ begin perform nextval('public.shelf_note_inserts'); return null; end $$`)
	run(`create trigger count_insert before insert on public.shelf_notes for each statement execute function public.count_shelf_note_insert()`)
	inserts := func() (count int) {
		t.Helper()
		if err := db.QueryRow(`select case when is_called then last_value else 0 end from public.shelf_note_inserts`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	run(`insert into public.note_permission values ('subject-order-editor', true)`)
	stored := func() string {
		t.Helper()
		var rows sql.NullString
		if err := db.QueryRow(`select string_agg(concat_ws('|', note_code, urgent, coalesce(due::text,'null'), coalesce(weight::text,'null'), '['||memo||']', coalesce(to_char(seen at time zone 'UTC', 'YYYY-MM-DD HH24:MI'),'null'), written_by), ' ' order by note_code) from public.shelf_notes`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows.String
	}

	root := shelfNoteWorkspace(t, "")
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	granted, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	withoutRule := granted
	appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")
	if granted, err = os.ReadFile(authzPath); err != nil {
		t.Fatal(err)
	}

	// decided runs after the first permission answer and before the save.
	decided := func() {}
	confirmError := error(nil)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	start := func(root, authzPath, configPath string) (address string) {
		t.Helper()
		address = freeLoopbackAddress(t)
		arguments := []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
				hostEffect: func(_ context.Context, subjectID, resourceID string) error {
					if resourceID != "sales.shelf_note" {
						return fmt.Errorf("asked about %s", resourceID)
					}
					decided()
					return nil
				},
				confirmEffect: func(ctx context.Context, tx *sql.Tx, subjectID, resourceID string) error {
					if confirmError != nil {
						return confirmError
					}
					var enabled bool
					if err := tx.QueryRowContext(ctx, `select enabled from public.note_permission where subject = $1 for update`, subjectID).Scan(&enabled); err != nil {
						return err
					}
					if !enabled || resourceID != "sales.shelf_note" {
						return errHostEffectDenied
					}
					return nil
				},
			}, arguments)
		}()
		t.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("the Host did not stop")
			}
		})
		var stderr bytes.Buffer
		waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
		return address
	}
	address := start(root, authzPath, configPath)
	route := "http://" + address + noteRoute

	if raw := string(page(t, route, normalStartToken(t, sessionKey, "editor"))); !strings.Contains(raw, "seen（Asia/Tokyo）</label>") || !strings.Contains(raw, `name="sales.shelf_note.seen" type="datetime-local"`) {
		t.Fatalf("the page does not say which zone its date-time is in: %s", raw)
	}
	response, err := http.Get(route)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the page without a session: %d", response.StatusCode)
	}

	send := func(change map[string]any) shelfAnswer {
		body := map[string]any{"note_code": "N-1", "urgent": "true", "due": "", "weight": "", "memo": "", "seen": ""}
		for name, value := range change {
			if body[name] = value; value == omitted {
				delete(body, name)
			}
		}
		return shelfPost(t, route, sessionKey, csrfIssuer, "editor", body)
	}
	refused := func(name string, got shelfAnswer, status int, code, rows string) {
		t.Helper()
		if got.status != status || got.answer.Status != "rejected" || got.answer.Code != code || strings.Contains(got.raw, "SQLSTATE") {
			t.Fatalf("%s: status=%d body=%s, want %d %s", name, got.status, got.raw, status, code)
		}
		if now := stored(); now != rows {
			t.Fatalf("%s changed the table: %s, want %s", name, now, rows)
		}
	}

	if err := os.WriteFile(authzPath, withoutRule, 0o600); err != nil {
		t.Fatal(err)
	}
	refused("no rule for this create", send(nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
	if err := os.WriteFile(authzPath, granted, 0o600); err != nil {
		t.Fatal(err)
	}
	decided = func() { run(`update public.note_permission set enabled = false`) }
	refused("revoked after the decision", send(nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
	decided = func() {}
	run(`update public.note_permission set enabled = true`)
	confirmError = fmt.Errorf("directory offline")
	refused("permission cannot be read", send(nil), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "")
	confirmError = nil

	const first = "N-1|t|null|null|[]|null|"
	if got := send(nil); got.status != http.StatusOK || got.answer.Status != "applied" || stored() != first+"db" {
		t.Fatalf("create: status=%d body=%s rows=%s", got.status, got.raw, stored())
	}
	refused("the same number again", send(map[string]any{"memo": "other"}), http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", first+"db")
	refused("too long", send(map[string]any{"note_code": "N-1234567"}), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", first+"db")
	// PostgreSQL refuses the value that is too long while it plans the insert.
	attempted := inserts()
	if attempted != 2 {
		t.Fatalf("the insert counter reads %d after one save and one duplicate", attempted)
	}
	for _, tc := range []struct {
		name, item string
		value      any
		status     int
		code       string
	}{
		{"a required item is empty", "urgent", "", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"the key is empty", "note_code", "", http.StatusUnprocessableEntity, "KEY_INCOMPLETE"},
		{"a required item is missing", "urgent", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"the key is missing", "note_code", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"an optional item is missing", "due", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"null", "due", nil, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"a JSON boolean", "urgent", false, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"an item the create does not take", "written_by", "x", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"another spelling of yes", "urgent", "t", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"no such day", "due", "2026-02-30", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"not a number", "weight", "1,5", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a number only Go reads", "weight", "NaN", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a year PostgreSQL does not have", "due", "0000-01-01", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a moment before year 1", "seen", "0001-01-01T00:00", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		// Tokyo kept summer time in 1948.
		{"a time the declared zone skips", "seen", "1948-05-02T00:30", http.StatusUnprocessableEntity, "INVALID_COMMAND_INPUT"},
		{"a time the declared zone repeats", "seen", "1948-09-12T00:30", http.StatusUnprocessableEntity, "INVALID_COMMAND_INPUT"},
	} {
		got := send(map[string]any{"note_code": "N-2", tc.item: tc.value})
		refused(tc.name, got, tc.status, tc.code, first+"db")
		if now := inserts(); now != attempted {
			t.Fatalf("%s reached the insert (%d, want %d)", tc.name, now, attempted)
		}
		t.Logf("%s: %s=%v -> %d %s", tc.name, tc.item, tc.value, got.status, strings.TrimSpace(got.raw))
	}

	t.Run("no declared time zone", func(t *testing.T) {
		root := shelfNoteWorkspace(t, "")
		appPath := filepath.Join(root, "applications", "order-entry", "application.tei")
		app, err := os.ReadFile(appPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(appPath, bytes.Replace(app, []byte("    time-zone Asia/Tokyo\n"), nil, 1), 0o644); err != nil {
			t.Fatal(err)
		}
		configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
		rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
		setShelfScope(t, configPath, "")
		appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")
		route := "http://" + start(root, authzPath, configPath) + noteRoute
		if raw := string(page(t, route, normalStartToken(t, sessionKey, "editor"))); !strings.Contains(raw, `name="sales.shelf_note.seen" type="text"`) {
			t.Fatalf("the page offers a date-time without an offset: %s", raw)
		}
		send := func(seen string) shelfAnswer {
			return shelfPost(t, route, sessionKey, csrfIssuer, "editor", map[string]any{"note_code": "Z-1", "urgent": "false", "due": "", "weight": "", "memo": "", "seen": seen})
		}
		refused("a date-time without an offset", send("2027-01-31T08:15"), http.StatusBadRequest, "INVALID_COMMAND_INPUT", first+"db")
		if got, rows := send("2027-01-31T08:15:00-05:00"), first+"db Z-1|f|null|null|[]|2027-01-31 13:15|db"; got.status != http.StatusOK || stored() != rows {
			t.Fatalf("a stated offset: status=%d body=%s rows=%s", got.status, got.raw, stored())
		}
	})

	t.Run("in a browser", func(t *testing.T) {
		browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
		if browser == "" {
			t.Skip("TEI_VIEW_BROWSER_BINARY is unset; the page's button was not pressed")
		}
		run(`delete from public.shelf_notes`)
		// The proxy stands for the deployment's gateway, which adds the session
		// header, and appends the hands of the person at the page.
		target, _ := url.Parse("http://" + address)
		proxy := httputil.NewSingleHostReverseProxy(target)
		direct := proxy.Director
		proxy.Director = func(r *http.Request) {
			direct(r)
			r.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
			r.Header.Del("Accept-Encoding")
		}
		cut := false
		proxy.ModifyResponse = func(r *http.Response) error {
			hands := r.Request.URL.Query().Get("hands")
			if r.Request.Method == http.MethodPost {
				if cut {
					return fmt.Errorf("the answer is lost")
				}
				return nil
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return err
			}
			page := strings.Replace(string(raw), "</body>", "<script>const item = name => document.getElementsByName('sales.shelf_note.' + name)[0];"+hands+"</script></body>", 1)
			r.Body = io.NopCloser(strings.NewReader(page))
			r.ContentLength = int64(len(page))
			r.Header.Set("Content-Length", strconv.Itoa(len(page)))
			return nil
		}
		gateway := httptest.NewServer(proxy)
		defer gateway.Close()
		const press = "button.click();"
		full := `item("note_code").value="B-1";item("urgent").checked=true;item("due").value="2027-01-31";item("weight").value="12.50";item("seen").value="2027-01-31T08:15";item("memo").value=" <a> & \"b\" ";`
		rows := ""
		for _, tc := range []struct {
			name, hands, state, says, adds string
			cut                            bool
		}{
			{name: "all values", hands: full + press, state: "saved", says: "保存しました", adds: `B-1|t|2027-01-31|12.50|[ <a> & "b" ]|2027-01-30 23:15|db`},
			{name: "nothing but the number, pressed twice", hands: `item("note_code").value="B-2";` + press + press, state: "saved", adds: " B-2|f|null|null|[]|null|db"},
			{name: "the same number again", hands: `item("note_code").value="B-2";` + press, state: "refused", says: "COMMAND_BUSINESS_DENIED"},
			{name: "no number", hands: press, state: "not-saved"},
			{name: "a number the browser cannot read", hands: `item("note_code").value="B-3";item("weight").focus();document.execCommand("insertText",false,"1e");` + press, state: "not-saved"},
			{name: "the answer is lost", hands: `item("note_code").value="B-4";` + press, state: "unknown", says: "送り直さず", adds: " B-4|f|null|null|[]|null|db", cut: true},
		} {
			cut = tc.cut
			command := exec.Command(browser, "--headless=new", "--disable-gpu", "--no-first-run", "--no-sandbox", "--user-data-dir="+t.TempDir(),
				"--virtual-time-budget=5000", "--dump-dom", gateway.URL+noteRoute+"?hands="+url.QueryEscape(tc.hands))
			out, err := command.Output()
			if err != nil {
				t.Fatalf("%s: the browser failed: %v", tc.name, err)
			}
			got := regexp.MustCompile(`(?s)<p id="create-answer"[^>]*data-state="([^"]*)"[^>]*>(.*?)</p>`).FindStringSubmatch(string(out))
			if got == nil || got[1] != tc.state || !strings.Contains(html.UnescapeString(got[2]), tc.says) {
				t.Fatalf("%s: the page says %q, want %s %q", tc.name, got, tc.state, tc.says)
			}
			rows += tc.adds
			if now := stored(); now != rows {
				t.Fatalf("%s: the table holds %s, want %s", tc.name, now, rows)
			}
		}
	})
}

// A page that shows a value the create would lose does not start.
func TestADeclaredCreatePageThatWouldLoseAValueStopsTheStart(t *testing.T) {
	normalStartDB(t)
	root := shelfNoteWorkspace(t, "        item sales.shelf_note.written_by\n")
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	err := runCombinedWebTargetWithHost(context.Background(), webHostWiring{}, []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", freeLoopbackAddress(t),
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	})
	if err == nil || !strings.Contains(err.Error(), "sales.shelf_note.written_by, which the create does not take") {
		t.Fatalf("err=%v", err)
	}
}

// writerProbe drives an actual generated application through a relay to one of
// two normal Host processes. The independent SQL connections never use the
// application's writer selection or read route.
// A barrier holds a real Host response after its transaction, before the
// generated application can return the result to the login entry.
type writerReplyBarrier struct {
	match   string
	reached chan struct{}
	release chan struct{}
}
type writerProbe struct {
	vm                              *vmProbe
	authorities                     *authorityFixture
	directRefusal, directoryRefusal atomic.Int32
	barrier                         atomic.Pointer[writerReplyBarrier]
	failedOver, stale, revoked      atomic.Int32
	retiredA, retiredB              atomic.Int32

	oidc          map[string]string
	changeAccount func(*testing.T, string)
	// refuseAt names the Host that answers a save whose first copy is held.
	refuseAt                                atomic.Value
	held                                    chan *http.Request
	legacy                                  bool
	reboundHost, deniedHost, outOfScopeHost string
	// nextHost serves nextRevision, a later generation of the same sources.
	// regenerate puts it and the application generated with it in place.
	regenerate                                                          func()
	nextHost, nextRevision                                              string
	appURL, route, selectedHost, otherHost, selectedWriter, otherWriter string
	selectedDB, otherDB                                                 *sql.DB
	target                                                              atomic.Value
	drop                                                                atomic.Bool
	dropped, attempts                                                   atomic.Int64
	relogin                                                             func() http.Header
	headers, peerHeaders                                                http.Header
	lookupResults                                                       chan string
	assertDB                                                            func(int)
}

// Run with bash tools/reference-first-web-target/run-writer-pair.sh.
func TestGeneratedWriterPair(t *testing.T) {
	if os.Getenv("TEI_TEST_WRITER_PAIR") == "" {
		t.Skip("run with run-writer-pair.sh and disposable PostgreSQL")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" || os.Getenv("PGHOST") != "127.0.0.1" || os.Getenv("PGPASSWORD") == "" {
		t.Fatal("requires disposable pair")
	}
	// Only the test coordinator may administer the disposable realm.
	authorities := takeAuthorityFixture(t)
	secret := os.Getenv("TEI_OIDC_FIXTURE_SECRET")
	t.Setenv("TEI_OIDC_FIXTURE_SECRET", "")
	changeAccount := func(t *testing.T, action string) { t.Helper(); changeKeycloakAccount(t, action, secret) }
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	build := func(pkg string) string {
		binary := filepath.Join(t.TempDir(), "binary")
		cmd := exec.Command("go", "build", "-o", binary, pkg)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, out)
		}
		return binary
	}
	hostBinary, cli := build("./tools/reference-first-web-target"), build("./cmd/tei")
	for _, scenario := range []string{"forward", "reverse", "legacy"} {
		if os.Getenv("TEI_PROMOTION") == "1" && scenario != "legacy" {
			continue
		}
		t.Run(scenario, func(t *testing.T) { runWriterPair(t, scenario, hostBinary, cli, changeAccount, authorities) })
	}
}
func dualWriterWorkspace(t *testing.T, legacy bool) string {
	t.Helper()
	root := normalStartWorkspace(t)
	read := func(rel string) string {
		b, e := os.ReadFile(filepath.Join(root, rel))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	put := func(rel, txt string) {
		path := filepath.Join(root, rel)
		if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(txt), 0644); e != nil {
			t.Fatal(e)
		}
	}
	add := func(path, tail string) {
		body := strings.TrimSpace(read(path))
		if !strings.HasSuffix(body, "}") {
			t.Fatal("fixture syntax")
		}
		put(path, strings.TrimSuffix(body, "}")+tail+"}\n")
	}
	const a = "databases/sales-core/"
	const b = "databases/other-core/"
	for _, rel := range []string{"database.tei", "persistence/order.tei", "persistence/order-line.tei", "relation-storage/order-line.tei", "query-realizations/order-line-find-by-order.tei", "query-realizations/order-line-find-by-order.sql"} {
		put(b+rel, strings.ReplaceAll(read(a+rel), "sales_core", "other_core"))
	}
	put(b+"contracts/order-line.tei", `contract other_core.order_line v1.0 {
    read sales.order_line
    write sales.order_line.unit_price
    query find_by_order {
        input order_id type sales.order_id
        result sales.order_line many
    }
}
`)
	add("applications/order-entry/application.tei", `
    database other {
        target other_core
        access read-write
        requires {
            contract other_core.order_line ^1
        }
    }
`)
	for env, instance := range map[string]string{"development": "dev", "production": "prod"} {
		add("environments/"+env+"/environment.tei", `
    database-instance other_core.`+instance+` {
        definition other_core
        provider postgres
    }
    bind order_entry.other -> other_core.`+instance+`
`)
	}
	const bindings = "environments/development/contract-query-executors/"
	put(bindings+"other-line.tei", strings.ReplaceAll(read(bindings+"order-line-find-by-order.tei"), "sales_core", "other_core"))
	if legacy {
		rebind := func(rel string, replacements ...string) {
			put(b+rel, strings.NewReplacer(replacements...).Replace(read(b+rel)))
		}
		rebind("persistence/order-line.tei", "table public.order_lines", "table public.legacy_items", " -> order_line_id ", " -> legacy_line_id ")
		rebind("relation-storage/order-line.tei", " -> order_id ", " -> legacy_order_id ")
		rebind("query-realizations/order-line-find-by-order.tei", "column order_line_id ->", "column legacy_line_id ->")
		rebind("query-realizations/order-line-find-by-order.sql", "order_line_id", "legacy_line_id", "FROM public.order_lines", "FROM public.legacy_items", "WHERE order_id =", "WHERE legacy_order_id =")
	}
	return root
}

func readLineFromApp(t *testing.T, addr, want string) (price, version string, keys []string) {
	t.Helper()
	body, status := scopeGet(t, "http://"+addr+"/identity?order_id=1001")
	if status != 200 {
		t.Fatalf("identity answered %d: %s", status, body)
	}
	var rows struct {
		Rows []struct {
			Key []struct {
				Attribute string
				Value     *string
			} `json:"key"`
			Values []struct {
				Attribute string
				Value     *string
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows.Rows {
		key := ""
		for _, k := range row.Key {
			if strings.EqualFold(k.Attribute, "sales.order_line.order_line_id") && k.Value != nil {
				key = *k.Value
			}
		}
		keys = append(keys, key)
		if key != want {
			continue
		}
		for _, v := range row.Values {
			if v.Value == nil {
				continue
			}
			switch strings.ToLower(v.Attribute) {
			case "sales.order_line.unit_price":
				price = *v.Value
			case "sales.order_line.version":
				version = *v.Value
			}
		}
	}
	return price, version, keys
}

func scopeGet(t *testing.T, url string) (string, int) {
	t.Helper()
	r, e := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, e := io.ReadAll(r.Body)
	if e != nil {
		t.Fatal(e)
	}
	return string(b), r.StatusCode
}

func openWriterDB(t *testing.T, name string, legacy bool) *sql.DB {
	db, e := sql.Open("pgx", "dbname="+name)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	var actual, marker string
	if e = db.QueryRow("select current_database(), token from public.writer_pair").Scan(&actual, &marker); e != nil || actual != name || marker != os.Getenv("TEI_TEST_WRITER_PAIR") {
		t.Fatal("disposable marker mismatch")
	}
	normalStartLineTables(t, db)
	ddl, e := saveunit.ReceiptTableDDL("public.tei_update_receipts")
	if e != nil {
		t.Fatal(e)
	}
	ddl += "; ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS resume_request bytea"
	ddl += "; ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS pending_owner text"
	if _, e = db.Exec(ddl); e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`create table writer_audit(id bigserial primary key,prior_price numeric,price numeric,version bigint);
  create function capture_writer() returns trigger as $$ begin
    insert into writer_audit(prior_price,price,version) values(old.unit_price,new.unit_price,new.row_version); return new;
  end $$ language plpgsql;
  create trigger capture after update on order_lines for each row execute function capture_writer();`)
	if e != nil {
		t.Fatal(e)
	}
	if legacy {
		_, e = db.Exec(`alter table public.order_lines rename to legacy_items;
    alter table public.legacy_items rename column order_line_id to legacy_line_id;
    alter table public.legacy_items rename column order_id to legacy_order_id;`)
		if e != nil {
			t.Fatal(e)
		}
		t.Log("B physical table=public.legacy_items key=legacy_line_id parent=legacy_order_id")
	}
	return db
}

func runWriterPair(t *testing.T, scenario, hostBinary, cli string, changeAccount func(*testing.T, string), authorities *authorityFixture) {
	legacy := scenario == "legacy"
	selectedName, otherName := "tei_fixture_"+scenario+"_a", "tei_fixture_"+scenario+"_b"
	selectedWriter, otherWriter := "development/sales/sales_core.order_line", "development/other/other_core.order_line"
	reader := "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	if scenario != "forward" {
		selectedName, otherName = otherName, selectedName
		selectedWriter, otherWriter = otherWriter, selectedWriter
		reader = "other_core/other_core.order_line/find_by_order/sql/postgres"
	}
	selectedDB, otherDB := openWriterDB(t, selectedName, legacy), openWriterDB(t, otherName, false)
	// At the split-brain checkpoint three groups of three browsers each
	// list their attempt before the coordinator drains the observations.
	p := &writerProbe{authorities: authorities, changeAccount: changeAccount, selectedDB: selectedDB, otherDB: otherDB, selectedWriter: selectedWriter, otherWriter: otherWriter, lookupResults: make(chan string, 9), held: make(chan *http.Request, 1), legacy: legacy}
	p.refuseAt.Store("")
	base := []string{
		"1|1001|1|A-100|2.00|100.00||v1", "2|1001|2|B-200|0.00|250.00||v1", "3|1001|2|C-300|5.00|0.00||v1",
		"4|1002|1|A-100|3.00|100.00||v1", "5|1002|2|B-200|12.00|250.00||v1",
		"order|1001|draft|12500.00|v1", "order|1002|draft|8300.00|v1", "order|1003|draft|6200.00|v1",
	}
	assertDB := func(db *sql.DB, count int) {
		t.Helper()
		want := append([]string{}, base...)
		if count == 1 {
			want[2] = "3|1001|2|C-300|5.00|25.00||v2"
		}
		if count == 2 {
			want[2] = "3|1001|2|C-300|5.00|35.00||v3"
		}
		var got []string
		if legacy && db == selectedDB {
			got = legacyWriterSnapshot(t, db)
		} else {
			got = normalStartSnapshot(t, db)
		}
		var n int
		var name string
		if e := db.QueryRow("select current_database(),count(*) from writer_audit").Scan(&name, &n); e != nil {
			t.Fatal(e)
		}
		if n != count || !reflect.DeepEqual(got, want) {
			t.Fatalf("DB=%s got=%v want=%v audit=%d want=%d", name, got, want, n, count)
		}
		t.Logf("independent DB=%s key3=%s updates=%d; other 4 lines + 3 order projections unchanged", name, got[2], n)
	}

	p.assertDB = func(count int) { t.Helper(); assertDB(selectedDB, count); assertDB(otherDB, 0) }
	p.assertDB(0)
	root := dualWriterWorkspace(t, legacy)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartOperationID); err == nil {
		t.Fatal("ambiguous write accepted without selection")
	}
	selected, err := operations.SelectUpdateWriter(loaded.World, "order_entry", normalStartOperationID, selectedWriter)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(selected, "order_entry", normalStartOperationID)
	if err != nil {
		t.Fatal(err)
	}
	p.route = update.Route
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	// Give a second, distinct subject the same editor grants in this temporary
	// fixture. Its request must get past authorization but not see our attempts.
	rawUsers, err := os.ReadFile(legacyFixturePath(t, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	var accounts struct {
		Schema string           `json:"schema"`
		Users  []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(rawUsers, &accounts); err != nil {
		t.Fatal(err)
	}
	for _, user := range accounts.Users {
		if user["subject_id"] == "subject-order-viewer" {
			user["role_code"] = "ORDER_EDITOR"
		}
	}
	usersPath := filepath.Join(t.TempDir(), "users.json")
	rawUsers, err = json.Marshal(accounts)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(usersPath, rawUsers, 0600); err != nil {
		t.Fatal(err)
	}
	sessionHeaders := func(subject string) http.Header {
		t.Helper()
		request := &http.Request{Header: http.Header{}}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, subject))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: subject, PrincipalID: "principal-" + subject,
		})
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		return request.Header
	}
	p.headers = sessionHeaders("editor")
	rawConfig, e := os.ReadFile(configPath)
	if e != nil {
		t.Fatal(e)
	}
	start := func(writer, expected, dsn, mismatch, scope, grants string) string {

		address := freeLoopbackAddress(t)
		var cfg map[string]any
		if e := json.Unmarshal(rawConfig, &cfg); e != nil {
			t.Fatal(e)
		}
		cfg["writer"] = writer
		cfg["scopeOrderId"] = scope
		cfg["writerDatabase"] = expected
		source := selectedDB
		if expected == otherName {
			source = otherDB
		}
		var systemID string
		if e := source.QueryRow("select system_identifier::text from pg_catalog.pg_control_system()").Scan(&systemID); e != nil || systemID == "" {
			t.Fatal("cannot identify DB system", e)
		}
		if mismatch == "other server" {
			if systemID == "1" {
				systemID = "2"
			} else {
				systemID = "1"
			}
		}
		cfg["writerSystemId"] = systemID
		c, e := json.Marshal(cfg)
		if e != nil {
			t.Fatal(e)
		}
		configPath := filepath.Join(t.TempDir(), "writer.json")
		if e := os.WriteFile(configPath, c, 0600); e != nil {
			t.Fatal(e)
		}
		host := exec.Command(hostBinary,
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", usersPath,
			"-legacy-authorization", grants,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		)
		host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+dsn)
		var hostStderr bytes.Buffer
		host.Stderr = &hostStderr
		if err := host.Start(); err != nil {
			t.Fatalf("start the normal reference Host CLI: %v", err)
		}

		stopped := make(chan error, 1)
		go func() { stopped <- host.Wait(); close(stopped) }()
		t.Cleanup(func() { _ = host.Process.Kill(); <-stopped })
		deadline := time.After(30 * time.Second)
		for {
			select {
			case e := <-stopped:
				if mismatch != "" && e != nil && strings.Contains(hostStderr.String(), "WRITER_TARGET_MISMATCH") {
					t.Logf("Host startup refused %s: WRITER_TARGET_MISMATCH", mismatch)
					return ""
				}
				t.Fatalf("unexpected startup exit writer=%s, error=%v: %s", writer, e, hostStderr.String())
			case <-deadline:
				t.Fatalf("timeout starting %s", writer)
			case <-time.After(75 * time.Millisecond):
				resp, err := (&http.Client{Timeout: time.Second}).Get("http://" + address + "/healthz")
				if err == nil {
					resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return "http://" + address
					}
				}
			}
		}
	}

	p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)
	p.otherHost = start(otherWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
	for _, negative := range []struct{ name, dsn string }{
		{"wrong database", "dbname=" + otherName},
		{"other server", "dbname=" + selectedName},
		{"read-only session", "dbname=" + selectedName + " default_transaction_read_only=on"},
	} {
		if start(selectedWriter, selectedName, negative.dsn, negative.name, "1001", authzPath) != "" {
			t.Fatalf("Host accepted %s", negative.name)
		}
		p.assertDB(0)
	}
	p.target.Store(p.otherHost)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		save := r.URL.Path == p.route
		if save {
			p.attempts.Add(1)
		} else if r.URL.Path != p.route+"/result" {
			t.Errorf("unexpected route %s", r.URL.Path)
			http.Error(w, "unexpected", 404)
			return
		}
		if got := r.Header.Values("X-Tei-Writer"); len(got) != 1 || got[0] != selectedWriter {
			t.Errorf("generated writer must replace caller header, got %v", got)
		}
		target := p.target.Load().(string)
		if refuser := p.refuseAt.Load().(string); save && refuser != "" {
			raw, e := io.ReadAll(r.Body)
			if e != nil {
				t.Error(e)
				return
			}
			first, e := http.NewRequest(r.Method, target+r.URL.RequestURI(), bytes.NewReader(raw))
			if e != nil {
				t.Error(e)
				return
			}
			first.Header = r.Header.Clone()
			p.held <- first
			target, r.Body = refuser, io.NopCloser(bytes.NewReader(raw))
		}
		req, e := http.NewRequest(r.Method, target+r.URL.RequestURI(), r.Body)
		if e != nil {
			t.Error(e)
			http.Error(w, "request", 500)
			return
		}
		req.Header = r.Header.Clone()
		resp, e := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if e != nil {
			t.Error(e)
			http.Error(w, "forward", 500)
			return
		}
		defer resp.Body.Close()
		data, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Error(e)
			return
		}
		var reply webcomposition.DeclaredUpdateAnswer
		if e = json.Unmarshal(data, &reply); e != nil && resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Error(e)
			http.Error(w, "unexpected response", 500)
			return
		}
		if !save {
			if r.Header.Get("X-Tei-Lookup") != "1" {
				t.Error("result requests need lookup marker")
			}
			result := reply.Code
			if reply.Status == "pending" || reply.Status == "acknowledged" {
				result = reply.Status
				if reply.Status == "acknowledged" && (r.Header.Get("X-Tei-Attempt") == "" || r.Header.Get("X-Tei-Attempt") != resp.Header.Get("X-Tei-Attempt")) {
					t.Error("acknowledgment does not match attempt")
				}
			}
			select {
			case p.lookupResults <- fmt.Sprintf("%d %s", resp.StatusCode, result):
			default:
				t.Error("unexpected repeated lookup")
			}
		}
		t.Logf("normal Host reply HTTP %d status=%s", resp.StatusCode, reply.Status)
		if barrier := p.barrier.Load(); barrier != nil && resp.StatusCode == 200 &&
			(reply.Status == barrier.match || reply.Code == barrier.match) && p.barrier.CompareAndSwap(barrier, nil) {
			close(barrier.reached)
			select {
			case <-barrier.release:
			case <-r.Context().Done():
				return
			case <-time.After(15 * time.Second):
				t.Error("response barrier timeout")
				return
			}
		}
		if save && p.drop.Load() {
			if r.Header.Get("X-Tei-Resume-Required") != "2" {
				t.Error("browser save must support pending discovery")
			}
			if resp.StatusCode != 200 || reply.Status != "applied" {
				t.Error("response was not an applied result")
			}
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			p.dropped.Add(1)
			_ = conn.Close()
			return
		}
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(data)
	}))
	defer relay.Close()
	address := strings.TrimPrefix(relay.URL, "http://")
	generate := func(root string) []byte {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "app")
		out, err := exec.Command(cli, "target",
			"-workspace", root, "-out", dest, "-module", "example.com/normal-command-proof",
			"-reader", reader,
			"-operation", normalStartOperationID, "-writer", selectedWriter, "-build", "-no-checkout",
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
		return generated
	}
	// The browser keeps one address while the application behind it is replaced.
	var served atomic.Pointer[url.URL]
	front := httptest.NewServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(served.Load())
		r.Out.Host = r.In.Host
	}})
	defer front.Close()
	appAddress := strings.TrimPrefix(front.URL, "http://")
	serve := func(generated []byte) {
		t.Helper()
		behind := freeLoopbackAddress(t)
		appBinary := filepath.Join(t.TempDir(), "app.exe")
		if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
			t.Fatal(err)
		}
		app := exec.Command(appBinary, "-serve")
		app.Env = append(os.Environ(),
			"TEI_TARGET_ADDR="+behind,
			"TEI_TARGET_PG_DSN=dbname="+selectedName,
			"TEI_TARGET_HOST_URL=http://"+address,
		)
		app.Stderr = os.Stderr
		if err := app.Start(); err != nil {
			t.Fatalf("start the CLI-generated binary: %v", err)
		}
		t.Cleanup(func() {
			_ = app.Process.Kill()
			_, _ = app.Process.Wait()
		})
		normalStartWaitHTTP(t, "http://"+behind+"/healthz", 20*time.Second)
		served.Store(&url.URL{Scheme: "http", Host: behind})
	}
	generated := generate(root)
	serve(generated)

	t.Logf("fixed generated binary sha256=%x route=%s", sha256.Sum256(generated), update.Route)
	read := func(price, version string) map[string]any {
		p, v, keys := readLineFromApp(t, appAddress, "3")
		if p != price || v != version || len(keys) != 3 {
			t.Fatalf("GET identity %s,%s,%v", p, v, keys)
		}
		t.Logf("GET identity order=1001 key=3 price=%s version=%s", p, v)
		return map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": p}, "expectedVersion": v}
	}
	p.appURL = "http://" + appAddress
	p.peerHeaders = sessionHeaders("viewer")
	post := func(headers http.Header, body map[string]any, status int, want, code string) {
		t.Helper()
		before := p.attempts.Load()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header = headers.Clone()
		request.Header.Set("X-Tei-Writer", otherWriter)
		response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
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

		if code != "" && answer.Code != code {
			t.Fatalf("want %s got %+v", code, answer)
		}
		t.Logf("generated HTTP %d status=%s code=%s", response.StatusCode, answer.Status, answer.Code)
		if response.StatusCode != status || answer.Status != want || p.attempts.Load() != before+1 {
			t.Fatalf("unexpected result %d %+v", response.StatusCode, answer)
		}
	}
	body := read("0", "1")
	post(p.headers, body, 409, "rejected", "WRITER_MISMATCH")
	p.assertDB(0)
	p.target.Store(p.selectedHost)
	post(p.headers, body, 200, "applied", "")
	p.assertDB(1)
	read("25", "2")
	// Conflict (not forbidden) proves the peer has write access to this row.
	post(p.peerHeaders, body, 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
	p.assertDB(1)
	// Force the receipt insert to fail after a valid UPDATE. Even the audit
	// trigger must roll back. This control uses a separate attempt.
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts add constraint refuse_receipts check (false)"); err != nil {
		t.Fatal(err)
	}
	probe := read("25", "2")
	probe["unit_price"] = "31"
	raw, err := json.Marshal(probe)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := http.NewRequest("POST", p.appURL+p.route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	failed.Header = p.headers.Clone()
	failed.Header.Set("X-Tei-Attempt", strings.Repeat("a", 32))
	failed.Header.Set("X-Tei-Resume-Required", "1")
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(failed)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode < 400 {
		t.Fatal("confirmed a save without its receipt")
	}
	// Sequence increments survive abort. Prove the UPDATE reached the trigger
	// before the receipt failure, ruling out a pre-write refusal.
	var sequence int
	if err := p.selectedDB.QueryRow("select last_value from public.writer_audit_id_seq").Scan(&sequence); err != nil || sequence != 2 {
		t.Fatalf("receipt failure did not exercise rollback: audit sequence=%d err=%v", sequence, err)
	}
	p.assertDB(1)
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts drop constraint refuse_receipts"); err != nil {
		t.Fatal(err)
	}
	t.Logf("receipt failure: HTTP %d, price and audit rolled back", response.StatusCode)
	// Simulate a deployment with the previous schema. The Host must refuse
	// a resumable save before the UPDATE, even if an ordinary save could run.
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts rename column resume_request to old_column"); err != nil {
		t.Fatal(err)
	}
	unavailable, err := http.NewRequest("POST", p.appURL+p.route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	unavailable.Header = failed.Header.Clone()
	unavailable.Header.Set("X-Tei-Attempt", strings.Repeat("b", 32))
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(unavailable)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected the refusal without a receipt column, got %d", res.StatusCode)
	}
	if err := p.selectedDB.QueryRow("select last_value from public.writer_audit_id_seq").Scan(&sequence); err != nil || sequence != 2 {
		t.Fatalf("update reached trigger without resume column: sequence=%d err=%v", sequence, err)
	}
	p.assertDB(1)
	t.Log("missing resume column: refused before UPDATE")
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts rename column old_column to resume_request"); err != nil {
		t.Fatal(err)
	}
	// The protocol controls above use the original EdDSA setup. In the
	// Keycloak lane every Host used from the first browser save onward
	// instead verifies ID tokens from the disposable realm.
	if os.Getenv("TEI_OIDC_ISSUER") != "" {
		rawConfig = p.startOIDC(t, configPath)
		p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)
		p.otherHost = start(otherWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
		p.target.Store(p.selectedHost)
	}
	// Reusing a writer identifier after deployment must not move the
	// authority to confirm a save. A copied receipt alone does not suffice.
	if !legacy {
		p.reboundHost = start(selectedWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
	}
	p.deniedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", legacyFixturePath(t, "authorization.json"))
	p.outOfScopeHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1002", authzPath)
	p.relogin = func() http.Header { return sessionHeaders("editor") }
	checkWriterRecovery(t, p)
	read("35", "3")
	p.assertDB(2)
	if p.attempts.Load() != 6 || p.dropped.Load() != p.expectedDrops() {
		t.Fatalf("unexpected writes=%d or lost replies=%d", p.attempts.Load(), p.dropped.Load())
	}
	// Giving an attempt up is checked with the signed headers of the other lane.
	// The login entry accepts none of them.
	if p.oidc == nil {
		root = dualWriterWorkspace(t, legacy)
		source := filepath.Join(root, "databases", "sales-core", "database.tei")
		raw, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		regenerated, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		index, err := workspace.BuildSourceIndex(root, regenerated)
		if err != nil {
			t.Fatal(err)
		}
		p.nextRevision = sourceindex.ModelRevision(index)
		p.nextHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)
		next := generate(root)
		p.regenerate = func() {
			t.Helper()
			p.target.Store(p.nextHost)
			serve(next)
			t.Logf("the application was generated again: sha256=%x", sha256.Sum256(next))
		}
		checkWriterRelease(t, p)
	}
}

// A refusal may answer the second copy of a POST while the first is still on
// its way. Giving the attempt up must not write twice, whether the first copy
// arrives after the next save, before the release, or before the lookup. One
// that arrives after the release is found again through the list.
func checkWriterRelease(t *testing.T, p *writerProbe) {
	t.Helper()
	headers, cookies := map[string]string{}, map[string]string{}
	for name := range p.headers {
		if !strings.EqualFold(name, "Cookie") {
			headers[name] = p.headers.Get(name)
		}
	}
	for _, c := range (&http.Request{Header: p.headers}).Cookies() {
		cookies[c.Name] = c.Value
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", "writer_release.mjs"))
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	send := func(value any) {
		t.Helper()
		if err := json.NewEncoder(input).Encode(value); err != nil {
			t.Fatal(err)
		}
	}
	const missing = "LOOKUP_NOT_RECORDED"
	send(map[string]any{"url": p.appURL, "route": p.route, "headers": headers, "cookies": cookies, "cases": []map[string]string{
		{"name": "after", "from": "35", "version": "3", "old": "45", "lookup": missing, "shown": "35", "shownVersion": "3", "next": "50"},
		{"name": "before release", "from": "50", "version": "4", "old": "55", "lookup": missing, "shown": "55", "shownVersion": "5", "next": "60"},
		{"name": "before lookup", "from": "60", "version": "6", "old": "65", "lookup": "LOOKUP_CONFIRMED", "shownVersion": "7"},
		{"name": "other writer", "from": "65", "version": "7", "old": "75", "lookup": missing, "shown": "70", "shownVersion": "8", "next": "75"},
		{"name": "database failure", "from": "75", "version": "9", "old": "85", "lookup": missing, "shown": "75", "shownVersion": "9", "next": "80"},
		{"name": "after release", "from": "80", "version": "10", "old": "90", "lookup": missing, "shown": "80", "shownVersion": "10", "unlisted": "before release", "nextVersion": "11"},
		{"name": "commit failure", "from": "90", "version": "11", "old": "95", "lookup": missing, "answer": "unknown", "next": "100"},
	}})
	events := json.NewDecoder(output)
	// Each step names the row and the number of committed updates an
	// independent connection must see before the browser goes on.
	at := func(phase, price, version string, updates int) {
		t.Helper()
		var event struct{ Phase string }
		if err := events.Decode(&event); err != nil || event.Phase != phase {
			t.Fatalf("browser at %q, want %q: %v (context: %v)", event.Phase, phase, err, ctx.Err())
		}
		table, key := "public.order_lines", "order_line_id"
		if p.legacy {
			table, key = "public.legacy_items", "legacy_line_id"
		}
		var gotPrice, gotVersion string
		var n int
		if err := p.selectedDB.QueryRow("select trim_scale(unit_price)::text, row_version::text, (select count(*) from public.writer_audit) from "+table+" where "+key+"=3").Scan(&gotPrice, &gotVersion, &n); err != nil {
			t.Fatal(err)
		}
		if gotPrice != price || gotVersion != version || n != updates {
			t.Fatalf("%s: row %s/v%s after %d updates, want %s/v%s after %d", phase, gotPrice, gotVersion, n, price, version, updates)
		}
		t.Logf("browser: %s, row %s/v%s, %d committed updates", phase, price, version, updates)
	}
	deliver := func(want string) *http.Request {
		t.Helper()
		first := <-p.held
		response, err := (&http.Client{Timeout: 30 * time.Second}).Do(first)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var answer webcomposition.DeclaredUpdateAnswer
		if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%d %s", response.StatusCode, answer.Status); got != want {
			t.Fatalf("the held copy was answered %s %s, want %s", got, answer.Code, want)
		}
		t.Logf("the held first copy arrives: %d %s %s", response.StatusCode, answer.Status, answer.Code)
		return first
	}
	acknowledged := 0
	looked := func(want string) {
		t.Helper()
		got := <-p.lookupResults
		for ; got == "200 acknowledged"; got = <-p.lookupResults {
			acknowledged++
		}
		if got != want {
			t.Fatalf("Host answered the lookup %q, want %q", got, want)
		}
	}
	const absent, present = "409 LOOKUP_NOT_RECORDED", "200 LOOKUP_CONFIRMED"

	at("after ready", "35", "3", 2)
	p.refuseAt.Store(p.outOfScopeHost)
	send("after ready")
	at("after refused", "35", "3", 2)
	p.refuseAt.Store("")
	send("after refused")
	at("after looked", "35", "3", 2)
	looked(absent)
	send("after looked")
	at("after released", "35", "3", 2)
	send("after released")
	at("after saved", "50", "4", 3)
	deliver("409 rejected")
	send("after saved")

	at("before release ready", "50", "4", 3)
	p.refuseAt.Store(p.deniedHost)
	send("before release ready")
	at("before release refused", "50", "4", 3)
	p.refuseAt.Store("")
	send("before release refused")
	at("before release looked", "50", "4", 3)
	looked(absent)
	deliver("200 applied")
	send("before release looked")
	at("before release released", "55", "5", 4)
	send("before release released")
	at("before release saved", "60", "6", 5)
	send("before release saved")

	at("before lookup ready", "60", "6", 5)
	p.refuseAt.Store(p.outOfScopeHost)
	send("before lookup ready")
	at("before lookup refused", "60", "6", 5)
	p.refuseAt.Store("")
	deliver("200 applied")
	send("before lookup refused")
	at("before lookup looked", "65", "7", 6)
	looked(present)
	send("before lookup looked")

	at("other writer ready", "65", "7", 6)
	table, key := "public.order_lines", "order_line_id"
	if p.legacy {
		table, key = "public.legacy_items", "legacy_line_id"
	}
	if _, err := p.selectedDB.Exec("update " + table + " set unit_price=70, row_version=row_version+1 where " + key + "=3"); err != nil {
		t.Fatal(err)
	}
	send("other writer ready")
	at("other writer refused", "70", "8", 7)
	send("other writer refused")
	at("other writer looked", "70", "8", 7)
	looked(absent)
	send("other writer looked")
	at("other writer released", "70", "8", 7)
	send("other writer released")
	at("other writer saved", "75", "9", 8)
	send("other writer saved")

	// The receipt cannot be written, so the whole save is undone and answered
	// as failed.
	at("database failure ready", "75", "9", 8)
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts add constraint refuse_receipts check (false) not valid"); err != nil {
		t.Fatal(err)
	}
	send("database failure ready")
	at("database failure refused", "75", "9", 8)
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts drop constraint refuse_receipts"); err != nil {
		t.Fatal(err)
	}
	send("database failure refused")
	at("database failure looked", "75", "9", 8)
	looked(absent)
	send("database failure looked")
	at("database failure released", "75", "9", 8)
	send("database failure released")
	at("database failure saved", "80", "10", 9)
	send("database failure saved")

	// Nothing is left in the browser when this copy writes. The receipt alone
	// brings the save back, to this generation and to no other.
	at("after release ready", "80", "10", 9)
	p.refuseAt.Store(p.outOfScopeHost)
	send("after release ready")
	at("after release refused", "80", "10", 9)
	p.refuseAt.Store("")
	send("after release refused")
	at("after release looked", "80", "10", 9)
	looked(absent)
	send("after release looked")
	at("after release released", "80", "10", 9)
	late := deliver("200 applied").Header.Get("X-Tei-Attempt")
	receipt := func(change string) (row string) {
		t.Helper()
		if err := p.selectedDB.QueryRow("select (to_jsonb(r) || $2::jsonb)::text from public.tei_update_receipts r where operation_id=$1", late, change).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	const acknowledgedOnly = `{"pending_owner":null}`
	kept, want := receipt("{}"), receipt(acknowledgedOnly)
	if kept == want {
		t.Fatal("the late save is not a candidate for the list")
	}
	checkNextGeneration(t, p, late)
	if receipt("{}") != kept {
		t.Fatal("the next generation changed the receipt")
	}
	send("after release released")
	at("after release listed", "90", "11", 10)
	looked("200 pending")
	send("after release listed")
	at("after release confirmed", "90", "11", 10)
	looked(present)
	if receipt("{}") != want {
		t.Fatal("the acknowledgement changed more than the pending owner")
	}
	send("after release confirmed")
	at("after release left the list", "90", "11", 10)
	looked("200 pending")
	send("after release left the list")

	// The same record is refused by the COMMIT itself. The Host cannot tell
	// whether that landed, so the attempt stays and cannot be given up.
	at("commit failure ready", "90", "11", 10)
	if _, err := p.selectedDB.Exec(`create function public.refuse_commit() returns trigger language plpgsql as $$ begin raise exception 'refused at commit'; end $$;
create constraint trigger refuse_commit after insert on public.tei_update_receipts deferrable initially deferred for each row execute function public.refuse_commit()`); err != nil {
		t.Fatal(err)
	}
	send("commit failure ready")
	at("commit failure refused", "90", "11", 10)
	if _, err := p.selectedDB.Exec("drop trigger refuse_commit on public.tei_update_receipts; drop function public.refuse_commit()"); err != nil {
		t.Fatal(err)
	}
	send("commit failure refused")
	at("commit failure looked", "90", "11", 10)
	looked(absent)
	// The person returns to a screen generated from changed sources. The save
	// that "before release" gave up did write, and this one lists it no more.
	p.regenerate()
	send("commit failure looked")
	at("commit failure new tab saved", "100", "12", 11)
	looked(absent)
	looked("200 pending")
	send("commit failure new tab saved")
	_ = input.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("browser: %v", err)
	}
	for len(p.lookupResults) != 0 {
		if got := <-p.lookupResults; got != "200 acknowledged" {
			t.Fatalf("extra lookup: %s", got)
		}
		acknowledged++
	}
	// Five saves and two lookups were confirmed. A refusal, a failure or giving
	// an attempt up is no confirmation and must not clear the pending list.
	if len(p.held) != 0 || acknowledged != 7 {
		t.Fatalf("extra save, or %d acknowledgements instead of 7", acknowledged)
	}
	var others int
	if err := p.otherDB.QueryRow("select count(*) from public.writer_audit").Scan(&others); err != nil || others != 0 {
		t.Fatalf("the other database was updated %d times: %v", others, err)
	}
}

// checkNextGeneration asks the Host of a regenerated screen about a save that an
// earlier one confirmed. The receipt is bound to the revision that made it, so
// the save is neither listed nor confirmed. That is no proof that it failed.
func checkNextGeneration(t *testing.T, p *writerProbe, attempt string) {
	t.Helper()
	ask := func(id string, body map[string]any, want string) {
		t.Helper()
		body[operations.DeclaredUpdateWorkspaceRevisionField] = p.nextRevision
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, p.nextHost+p.route+"/result", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header = p.headers.Clone()
		request.Header.Set("X-Tei-Writer", p.selectedWriter)
		request.Header.Set("X-Tei-Lookup", "1")
		if id != "" {
			request.Header.Set("X-Tei-Attempt", id)
		}
		response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		answer, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%d %s", response.StatusCode, strings.TrimSpace(string(answer))); got != want {
			t.Fatalf("the next generation answered %s, want %s", got, want)
		}
		t.Logf("next generation: %s", want)
	}
	const absent = `409 {"status":"unknown","code":"LOOKUP_NOT_RECORDED"}`
	ask("", map[string]any{"pending": true}, `200 {"status":"pending","attempts":[]}`)
	ask(attempt, map[string]any{"resume": true}, absent)
	ask(attempt, map[string]any{"acknowledge": true}, absent)
	ask(attempt, map[string]any{"order_line_id": "3", "unit_price": "90", "expectedVersion": "10", "expected": map[string]string{"unit_price": "80"}}, absent)
}

func legacyWriterSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	rows, err := db.Query(`select legacy_line_id||'|'||legacy_order_id||'|'||line_number||'|'||item_code||'|'||quantity::numeric(12,2)||'|'||unit_price::numeric(12,2)||'|'||coalesce(shipped_on::text,'')||'|v'||row_version from public.legacy_items order by legacy_line_id`)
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

// The browser stops between lookups. Change only the relay or the test data
// across a reload and then a new tab on a different order with no form.
func (p *writerProbe) expectedDrops() int64 {
	if p.oidc != nil && os.Getenv("TEI_WRITER_NODE") != "" {
		return 0
	}
	return 1
}

func checkWriterRecovery(t *testing.T, p *writerProbe) {
	t.Helper()
	before := p.attempts.Load()
	inFlight := p.oidc != nil && os.Getenv("TEI_WRITER_NODE") != ""
	// Trigger the logout from the test goroutine, never in an HTTP handler.
	hold := func(match string) func() {
		b := &writerReplyBarrier{match, make(chan struct{}), make(chan struct{})}
		p.barrier.Store(b)
		return func() {
			t.Helper()
			defer close(b.release)
			select {
			case <-b.reached:
			case <-time.After(75 * time.Second):
				t.Fatalf("no Host success for %s", match)
			}
			p.assertDB(2)
			p.changeAccount(t, "logout")
			t.Logf("Host %s completed; logged out before returning response", match)
		}
	}
	var savedReply func()
	if inFlight {
		savedReply = hold("applied")
	}
	p.drop.Store(!inFlight)

	credentials := func(h http.Header) map[string]any {
		headers := map[string]string{}
		for name := range h {
			if !strings.EqualFold(name, "Cookie") {
				headers[name] = h.Get(name)
			}
		}
		cookies := map[string]string{}
		for _, c := range (&http.Request{Header: h}).Cookies() {
			cookies[c.Name] = c.Value
		}
		return map[string]any{"headers": headers, "cookies": cookies}
	}
	timeout := 2 * time.Minute
	if p.oidc != nil {
		timeout = 4 * time.Minute
		if os.Getenv("TEI_PARTITION_NODE") != "" {
			timeout = 7 * time.Minute
		}
	}
	if p.vm != nil {
		timeout = 10 * time.Minute
		if os.Getenv("TEI_CUSTODIAN_VM") == "1" {
			// Keep the browser through sixteen guest images and the extra HTTP probes.
			timeout = 50 * time.Minute
		} else if os.Getenv("TEI_LEDGER_VM") == "1" {
			// Ten guest images and three physical checkpoint restores.
			timeout = 30 * time.Minute
		} else if os.Getenv("TEI_VOLUME_VM") == "1" {
			// Seven guests, full archive checks and isolated device teardown.
			timeout = 20 * time.Minute
		} else if os.Getenv("TEI_ISSUER_VM") == "1" {
			// The browser remains open through six guest snapshots and restores.
			timeout = 13 * time.Minute
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", "writer_recovery.mjs"))
	// Do not pass database credentials, provider configuration or test
	// passwords in the environment inherited by Node and Chromium.
	cmd.Env = []string{}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "XDG_RUNTIME_DIR", "TEI_PLAYWRIGHT_ROOT", "TEI_BROWSER_BINARY"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	send := func(value any) {
		t.Helper()
		if err := json.NewEncoder(input).Encode(value); err != nil {
			t.Fatal(err)
		}
	}
	persistent := p.oidc != nil && os.Getenv("TEI_PERSISTENT") == "1"
	partition := !persistent && p.oidc != nil && os.Getenv("TEI_PARTITION_NODE") != ""
	rollback := os.Getenv("TEI_ROLLBACK") == "1"
	initial := map[string]any{"custodian": os.Getenv("TEI_CUSTODIAN_VM") == "1", "vm": p.vm != nil, "rollback": rollback, "partition": partition, "inFlight": inFlight, "url": p.appURL, "route": p.route, "rebound": p.reboundHost != ""}
	if p.oidc != nil {
		initial["oidc"], initial["initial"], initial["peer"] = p.oidc, "editor", "viewer"
	} else {
		initial["initial"], initial["peer"] = credentials(p.headers), credentials(p.peerHeaders)
	}
	send(initial)
	if inFlight {
		savedReply()
	}
	events := json.NewDecoder(output)
	var attempt string
	read := func(phase string) {
		t.Helper()
		var event struct{ Phase, Attempt string }
		if err := events.Decode(&event); err != nil || event.Phase != phase {
			t.Fatalf("browser at %q, want %q: %v", event.Phase, phase, err)
		}
		if attempt == "" {
			attempt = event.Attempt
		}
		if event.Attempt != attempt || !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(attempt) {
			t.Fatal("browser did not preserve its save attempt")
		}
		if p.attempts.Load() != before+1 || p.dropped.Load() != p.expectedDrops() {
			t.Fatal("missing save, retry, or response not dropped")
		}
		p.assertDB(2)
	}
	read("lost")
	p.drop.Store(false)
	t.Log("browser: one POST, HTTP 502 HOST_OUTCOME_UNKNOWN; reopening shows 35/v3, still unknown")
	const record = "select to_jsonb(r)::text from public.tei_update_receipts r where operation_id=$1"
	var saved string
	if err := p.selectedDB.QueryRow(record, attempt).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	var acknowledged string
	if err := p.selectedDB.QueryRow(`select (to_jsonb(r) || '{"pending_owner":null}'::jsonb)::text
		from public.tei_update_receipts r where operation_id=$1 and pending_owner is not null`, attempt).Scan(&acknowledged); err != nil {
		t.Fatalf("the committed save must be discoverable before any lookup: %v", err)
	}
	// Use the whole stored row, including timestamp and payload, as the
	// counterexample. No reconstruction of the Host's binding in this test.
	insert := func(db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("insert into public.tei_update_receipts select * from jsonb_populate_record(null::public.tei_update_receipts,$1::jsonb)", saved); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(db *sql.DB) {
		t.Helper()
		var deleted string
		if err := db.QueryRow("delete from public.tei_update_receipts r where operation_id=$1 returning to_jsonb(r)::text", attempt).Scan(&deleted); err != nil || deleted != saved {
			t.Fatalf("expected identical receipt: %v", err)
		}
	}
	expectedReceipt := saved
	expect := func(db *sql.DB, present bool) {
		t.Helper()
		var got string
		err := db.QueryRow(record, attempt).Scan(&got)
		if !present && err == sql.ErrNoRows {
			return
		}
		if !present || err != nil || got != expectedReceipt {
			t.Fatalf("unexpected receipt, want present=%v: %v", present, err)
		}
	}
	checkHost := func(phase, want string) {
		t.Helper()
		select {
		case got := <-p.lookupResults:
			if strings.TrimSpace(got) != want {
				t.Fatalf("%s: Host answered %q, want %q", phase, got, want)
			}
		default:
			t.Fatalf("%s: lookup never reached Host", phase)
		}
	}
	lookup := func(phase, want string, original, other bool) {
		t.Helper()
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
		send(phase)
		read(phase)
		checkHost(phase, want)
		t.Logf("browser: %s, Host %s, selected/other receipt present=%t/%t, no save retry", phase, want, original, other)
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
	}
	// The receipt names the row, which its applied change already does, and
	// stands a digest in for the price, the price read and the version.
	var kept string
	if err := p.selectedDB.QueryRow("select convert_from(resume_request,'UTF8') from public.tei_update_receipts where operation_id=$1", attempt).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\{"key":\{"order_line_id":"3"\},"requestDigest":"[0-9a-f]{64}"\}$`).MatchString(kept) {
		t.Fatalf("the receipt keeps more than the key and a digest: %s", kept)
	}
	// ask sends a lookup without the browser, with the headers of the signed lane. The generated endpoint answers it.
	askRow := func(body map[string]any, wantStatus int, want string) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequestWithContext(ctx, "POST", p.appURL+p.route+"/result", strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header = p.headers.Clone()
		r.Header.Set("X-Tei-Attempt", attempt)
		r.Header.Set("X-Tei-Lookup", "1")
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		select {
		case status := <-p.lookupResults:
			if response.StatusCode != wantStatus || strings.TrimSpace(status) != want {
				t.Fatalf("lookup %v: %s / %s, want %d / %s", body, response.Status, status, wantStatus, want)
			}
		default:
			t.Fatal("the lookup did not reach Host")
		}
	}
	ask := func(body map[string]any, wantStatus int, want string) {
		t.Helper()
		askRow(body, wantStatus, want)
		p.assertDB(2)
	}
	stated := func() map[string]any {
		return map[string]any{"order_line_id": "3", "unit_price": "35", "expectedVersion": "2", "expected": map[string]string{"unit_price": "25"}}
	}
	if p.oidc == nil {
		// Replay neither the update nor its current version. Each negative probe
		// asks the real generated endpoint for a differently bound attempt.
		for field, value := range map[string]any{
			"unit_price": "36", "expectedVersion": "3", "expected": map[string]string{"unit_price": "26"},
		} {
			body := stated()
			body[field] = value
			ask(body, http.StatusBadGateway, "409 LOOKUP_NOT_RECORDED")
			t.Logf("changed %s with same attempt refused", field)
		}
	}
	p.target.Store(p.otherHost)
	lookup("same-tab", "409 WRITER_MISMATCH", true, false)
	p.target.Store(p.outOfScopeHost)
	lookup("same-tab-scope", "403 TARGET_OUT_OF_SCOPE", true, false)
	p.target.Store(p.otherHost)
	lookup("other", "409 WRITER_MISMATCH", true, false)
	checkHost("other list", "409 WRITER_MISMATCH")
	t.Log("browser: closed original tab, resumed the same attempt on order 1002 without a form or plaintext business input")
	insert(p.otherDB)
	lookup("copy", "409 WRITER_MISMATCH", true, true)
	// A valid deployment of the original writer against a different database
	// passes the route check. Its identical receipt must still be insufficient.
	if p.reboundHost != "" {
		p.target.Store(p.reboundHost)
		lookup("rebound", "409 LOOKUP_NOT_RECORDED", true, true)
	}
	p.target.Store(p.selectedHost)
	remove(p.selectedDB)
	lookup("missing", "409 LOOKUP_NOT_RECORDED", false, true)
	checkHost("missing list", "200 pending")
	insert(p.selectedDB)
	remove(p.otherDB)
	// Preserve the stored identity, owner and result. Only what a resumed
	// lookup reads is changed, to another line of the same order.
	alter := func(path, value string) {
		t.Helper()
		if err := p.selectedDB.QueryRow(`update public.tei_update_receipts r
			set resume_request=convert_to(jsonb_set(convert_from(resume_request,'UTF8')::jsonb,
				$2::text[], to_jsonb($3::text), false)::text,'UTF8')
			where operation_id=$1 returning to_jsonb(r)::text`, attempt, path, value).Scan(&expectedReceipt); err != nil || expectedReceipt == saved {
			t.Fatalf("could not change the stored %s: %v", path, err)
		}
	}
	restore := func() {
		t.Helper()
		if _, err := p.selectedDB.Exec(`update public.tei_update_receipts
			set resume_request=(jsonb_populate_record(null::public.tei_update_receipts,$2::jsonb)).resume_request
			where operation_id=$1`, attempt, saved); err != nil {
			t.Fatal(err)
		}
		expectedReceipt = saved
	}
	alter("{key,order_line_id}", "4")
	lookup("altered", "409 LOOKUP_NOT_RECORDED", true, false)
	restore()
	// The login entry takes no identity header, so these direct probes and the
	// signed-out one belong to the lane without it.
	if p.oidc == nil {
		resume := map[string]any{"resume": true}
		alter("{requestDigest}", strings.Repeat("0", 64))
		ask(resume, http.StatusBadGateway, "409 LOOKUP_NOT_RECORDED")
		restore()
		readme, err := os.ReadFile("README.md")
		if err != nil {
			t.Fatal(err)
		}
		// Clearing the column after a retention period ends the lookup from another
		// tab. It never says that the save did not happen, and the original request
		// still confirms it from the rest of the receipt.
		if _, err := p.selectedDB.Exec("update public.tei_update_receipts set resume_request=null where operation_id=$1", attempt); err != nil {
			t.Fatal(err)
		}
		ask(resume, http.StatusBadGateway, "409 LOOKUP_NOT_RECORDED")
		ask(stated(), http.StatusOK, "200 LOOKUP_CONFIRMED")
		// The cleared row is still a candidate. It must neither be listed nor hide
		// the rest of the list behind a failure.
		list := func(want ...string) {
			t.Helper()
			r, err := http.NewRequestWithContext(ctx, "POST", p.appURL+p.route+"/result", strings.NewReader(`{"pending":true}`))
			if err != nil {
				t.Fatal(err)
			}
			r.Header = p.headers.Clone()
			r.Header.Set("X-Tei-Lookup", "1")
			response, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var got struct{ Attempts []string }
			if err := json.NewDecoder(response.Body).Decode(&got); err != nil || response.StatusCode != http.StatusOK || strings.Join(got.Attempts, ",") != strings.Join(want, ",") {
				t.Fatalf("pending list: %s %v, want %v: %v", response.Status, got.Attempts, want, err)
			}
			if status := <-p.lookupResults; status != "200 pending" {
				t.Fatalf("pending list: Host answered %s", status)
			}
		}
		list()
		// The documented cleanup leaves a recent row alone. It also finishes a row
		// whose request alone was cleared before, and keeps the rest of the receipt.
		_, cleanup, _ := strings.Cut(string(readme), "~~~sql\nUPDATE public.tei_update_receipts SET resume_request")
		cleanup, _, documented := strings.Cut(cleanup, "~~~")
		if !documented {
			t.Fatal("README.md does not state the cleanup")
		}
		clean := func(want int64) {
			t.Helper()
			done, err := p.selectedDB.Exec("UPDATE public.tei_update_receipts SET resume_request" + cleanup)
			if err != nil {
				t.Fatal(err)
			}
			if n, err := done.RowsAffected(); err != nil || n != want {
				t.Fatalf("documented cleanup changed %d rows, want %d: %v", n, want, err)
			}
		}
		clean(0)
		if _, err := p.selectedDB.Exec("update public.tei_update_receipts set recorded_at=recorded_at-interval '31 days' where operation_id=$1", attempt); err != nil {
			t.Fatal(err)
		}
		clean(1)
		clean(0)
		var kept bool
		if err := p.selectedDB.QueryRow(`select to_jsonb(r)-'recorded_at' = ($2::jsonb-'recorded_at') || '{"resume_request":null,"pending_owner":null}'
			from public.tei_update_receipts r where operation_id=$1`, attempt, saved).Scan(&kept); err != nil || !kept {
			t.Fatalf("documented cleanup must empty the two columns and nothing else: %v", err)
		}
		ask(stated(), http.StatusOK, "200 LOOKUP_CONFIRMED")
		if _, err := p.selectedDB.Exec(`update public.tei_update_receipts r set recorded_at=s.recorded_at, pending_owner=s.pending_owner
			from jsonb_populate_record(null::public.tei_update_receipts,$2::jsonb) s where r.operation_id=$1`, attempt, saved); err != nil {
			t.Fatal(err)
		}
		restore()
		list(attempt)
		// Without the row its scope cannot be decided. The save is then neither
		// confirmed nor called unrecorded, and one such row does not fail the list.
		table, key := "public.order_lines", "order_line_id"
		if p.legacy {
			table, key = "public.legacy_items", "legacy_line_id"
		}
		var line string
		if err := p.selectedDB.QueryRow("delete from " + table + " l where " + key + "=3 returning to_jsonb(l)::text").Scan(&line); err != nil {
			t.Fatal(err)
		}
		askRow(resume, http.StatusBadGateway, "403 TARGET_OUT_OF_SCOPE")
		askRow(stated(), http.StatusBadGateway, "403 TARGET_OUT_OF_SCOPE")
		list()
		if _, err := p.selectedDB.Exec("insert into "+table+" select * from jsonb_populate_record(null::"+table+",$1::jsonb)", line); err != nil {
			t.Fatal(err)
		}
		list(attempt)
		ask(resume, http.StatusOK, "200 LOOKUP_CONFIRMED")
		t.Log("cleared resume_request: another tab gets no result, the original request still confirms")
		lookup("signed-out", "401", true, false)
	}
	p.target.Store(p.deniedHost)
	lookup("revoked", "403", true, false)
	p.target.Store(p.outOfScopeHost)
	// A resume request has no row key. A changed scope already fails the
	// receipt owner check, before the original row could be reconstructed.
	lookup("scope", "409 LOOKUP_NOT_RECORDED", true, false)
	p.target.Store(p.selectedHost)
	lookup("listed", "200 pending", true, false)
	read("browser-exited")
	if p.oidc != nil {
		send("editor")
		t.Log("original Chromium exited; a separate browser must authenticate again through Keycloak")
	} else {
		relogin := p.relogin()
		if relogin.Get(normalStartHostHeader) == p.headers.Get(normalStartHostHeader) {
			t.Fatal("relogin must use a fresh signed session")
		}
		send(credentials(relogin))
		t.Log("original Chromium exited; issued a new signed session for a separate browser process")
	}
	// No local state remains. Even a caller who knows the exact attempt ID
	// must not learn the result or remove it from the owner's pending list.
	refuse := func(phase, host, list, known string, copied bool) {
		t.Helper()
		p.target.Store(host)
		expect(p.selectedDB, true)
		expect(p.otherDB, copied)
		send(phase)
		read(phase)
		checkHost(phase, list)
		checkHost(phase, known)
		checkHost(phase, known)
		expect(p.selectedDB, true)
		expect(p.otherDB, copied)
		t.Logf("browser: %s, no IDs disclosed (%s), known ID lookup and acknowledgement refused (%s), receipts unchanged", phase, list, known)
	}
	if p.oidc != nil {
		p.target.Store(p.selectedHost)
		if inFlight {
			lookup("before-outage", "200 pending", true, false)
			func() {
				resume := pauseBrowserNode(t)
				defer resume()
				send("outage")
				read("outage")
				if len(p.lookupResults) != 0 {
					t.Fatal("unavailable IdP forwarded a lookup")
				}
				expect(p.selectedDB, true)
				expect(p.otherDB, false)
			}()
			t.Log("browser-node paused: pending, resume and acknowledgement returned 503 before forwarding; both DBs unchanged")
			lookup("restored", "200 pending", true, false)
			release := hold("LOOKUP_CONFIRMED")
			send("late-lookup")
			release()
			read("late-lookup")
			checkHost("late-lookup", "200 LOOKUP_CONFIRMED")
			if len(p.lookupResults) != 0 {
				t.Fatal("unexpected acknowledgement after loss of identity")
			}
			expect(p.selectedDB, true)
			expect(p.otherDB, false)
			t.Log("late lookup: no confirmation disclosed and no acknowledgement")
		}
		rejectSessions := func(phase string) {
			t.Helper()
			send(phase)
			read(phase)
			if len(p.lookupResults) != 0 {
				t.Fatalf("%s: revoked request reached Host", phase)
			}
			expect(p.selectedDB, true)
			expect(p.otherDB, false)
			if rollback {
				switch phase {
				case "logout":
					phase = "directory-rollback"
				case "disable":
					phase = "two-writers"
					if os.Getenv("TEI_RESTORE") == "1" {
						phase = "account-only"
						if os.Getenv("TEI_EPOCH") == "1" {
							phase = "all-records"
						}
					}
				case "enable":
					phase = "recovered-old"
				case "dormant":
					phase = "recovered-dormant"
				}
			} else if os.Getenv("TEI_PROMOTION") == "1" {
				switch phase {
				case "disable":
					phase = "promoted-unapproved"
				case "enable":
					phase = "approved-old"
				case "dormant":
					phase = "approved-dormant"
				}
			}
			status := 401
			if p.vm != nil && (phase == "all-records" || phase == "combined" || phase == "partial" || phase == "missing-row" || phase == "offline") {
				status = 503
			}
			t.Logf("Keycloak %s: pending, resume and acknowledge each returned %d; no Host lookup, both DBs unchanged", phase, status)
		}
		for _, action := range []string{"logout", "disable", "enable"} {
			if action != "enable" {
				phase := action + "-ready"
				send(phase)
				read(phase)
				count := 3
				if action == "disable" {
					if rollback {
						count += 3
					}
					count += 3 // Keep the second group idle until after re-enabling the account.
				}
				for i := 0; i < count; i++ {
					checkHost(phase, "200 pending")
				}
				if len(p.lookupResults) != 0 {
					t.Fatalf("%s: extra Host lookup", phase)
				}
				expect(p.selectedDB, true)
				expect(p.otherDB, false)
				t.Logf("Keycloak %s: %d independent owner sessions listed the same attempt", phase, count)
			}
			if rollback && p.authorities != nil {
				if action == "logout" {
					p.testRollback(t, rejectSessions)
				} else if action == "disable" {
					if os.Getenv("TEI_RESTORE") == "1" {
						p.testRestore(t, rejectSessions)
					} else {
						p.testSplit(t, rejectSessions)
					}
				}
				continue
			}
			if p.authorities != nil {
				if action == "logout" {
					p.delayedReplay(t, rejectSessions)
				} else if action == "disable" {
					if os.Getenv("TEI_PROMOTION") == "1" {
						p.promoteStale(t, rejectSessions)
					} else {
						p.directoryOnly(t, rejectSessions)
					}
				}
				continue
			}
			if persistent && action != "enable" {
				func() {
					beforeA, beforeB := p.retiredA.Load(), p.retiredB.Load()
					if action == "disable" {
						restore := writerNetworkFault(t, "split", "heal")
						defer restore()
					}
					p.changeAccount(t, action)
					rejectSessions(action)
					if p.retiredA.Load()-beforeA != 3 || p.retiredB.Load()-beforeB != 3 {
						t.Fatalf("%s: stale A/B decisions %d/%d, want 3/3", action, p.retiredA.Load()-beforeA, p.retiredB.Load()-beforeB)
					}
					t.Logf("%s: both UserInfo nodes returned 200 for the original subject and view on all three requests; persisted online session absent", action)
				}()
				continue
			}
			if partition && action == "logout" {
				func() {
					resume := writerNetworkFault(t, "outage", "restore")
					defer resume()
					send("failover")
					read("failover")
					if p.failedOver.Load() != 3 || len(p.lookupResults) != 0 {
						t.Fatalf("expected three refusals before Host with a live alternative, got %d", p.failedOver.Load())
					}
					expect(p.selectedDB, true)
					expect(p.otherDB, false)
				}()
				t.Log("failover: primary unavailable, peer accepted all three; edge returned 503, no Host lookup")
				rejectSessions("recovered")
			}
			if partition && action == "disable" {
				func() {
					heal := writerNetworkFault(t, "split", "heal")
					defer heal()
					before := p.revoked.Load()
					p.changeAccount(t, action)
					rejectSessions(action)
					if p.revoked.Load()-before != 3 {
						t.Fatal("expected three independent denials on admin node")
					}
					t.Logf("partition: admin-node denied all three; browser-node still accepted %d", p.stale.Load())
				}()
				continue
			}
			p.changeAccount(t, action)
			rejectSessions(action)
		}
		if p.authorities == nil {
			rejectSessions("dormant")
		}
		if os.Getenv("TEI_PROMOTION") == "1" {
			t.Log("promotion: three dormant contexts first sent their original cookies after admission")
		} else {
			t.Log("Keycloak: three owner contexts made zero requests during disable; first requests after enable sent their original cookies")
		}
	}
	refuse("peer", p.selectedHost, "200 pending", "409 LOOKUP_NOT_RECORDED", false)
	refuse("wrong", p.otherHost, "409 WRITER_MISMATCH", "409 WRITER_MISMATCH", false)
	insert(p.otherDB)
	refuse("copied", p.otherHost, "409 WRITER_MISMATCH", "409 WRITER_MISMATCH", true)
	if p.reboundHost != "" {
		refuse("moved", p.reboundHost, "200 pending", "409 LOOKUP_NOT_RECORDED", true)
	}
	remove(p.otherDB)
	refuse("denied", p.deniedHost, "403", "403", false)
	p.target.Store(p.selectedHost)
	lookup("discover", "200 pending", true, false)
	// A list is not a grant. Revoke access before the user opens the
	// listed result. The browser must not acknowledge a refused lookup.
	p.target.Store(p.deniedHost)
	lookup("revoked-after-list", "403", true, false)
	p.target.Store(p.selectedHost)
	var ackReply func()
	if inFlight {
		ackReply = hold("acknowledged")
	}
	send("original")
	if inFlight {
		ackReply()
	}

	read("original")
	checkHost("original", "200 LOOKUP_CONFIRMED")
	checkHost("acknowledge", "200 acknowledged")
	expectedReceipt = acknowledged
	expect(p.selectedDB, true)
	expect(p.otherDB, false)
	t.Log("browser: fresh login confirmed the original attempt, automatic acknowledgement changed pending_owner to NULL only")
	lookup("empty", "200 pending", true, false)
	_ = input.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("browser: %v", err)
	}
	if p.attempts.Load() != before+1 || len(p.lookupResults) != 0 {
		t.Fatal("extra save or lookup")
	}
	t.Log("browser: only authorized lookup on original target confirmed the saved operation; reopening order 1001 showed 35 without a pending lookup")
}

// startOIDC pins the public signing key selected by run-oidc-writer.sh
// and shares that exact session configuration with every browser-facing Host.
// Only the browser receives the synthetic login credentials, via stdin.
func (p *writerProbe) startOIDC(t *testing.T, configPath string) []byte {
	t.Helper()
	required := func(key string) string {
		t.Helper()
		value := os.Getenv("TEI_OIDC_" + key)
		if value == "" {
			t.Fatalf("missing TEI_OIDC_%s", key)
		}
		return value
	}
	decode := func(name string) *big.Int {
		t.Helper()
		raw, err := base64.RawURLEncoding.DecodeString(required(name))
		if err != nil {
			t.Fatalf("invalid RSA parameter %s", name)
		}
		return new(big.Int).SetBytes(raw)
	}
	exponent := decode("E")
	if exponent.BitLen() > 31 {
		t.Fatal("invalid RSA exponent")
	}
	der, err := x509.MarshalPKIXPublicKey(&rsa.PublicKey{N: decode("N"), E: int(exponent.Int64())})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := readDeclaredUpdateStartupConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Session.Issuer = required("ISSUER")
	cfg.Session.ClientID = required("CLIENT_ID")
	cfg.Session.Algorithm = "RS256"
	cfg.Session.KeyID = required("KID")
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(der)
	editor, viewer := required("EDITOR_SUB"), required("VIEWER_SUB")
	if editor == viewer {
		t.Fatal("fixture requires distinct Keycloak subjects")
	}
	cfg.Links = map[string]string{editor: cfg.Links["editor"], viewer: cfg.Links["viewer"]}
	parsed, err := url.Parse(required("REDIRECT_URI"))
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" || parsed.Port() == "" || parsed.Path != "/callback" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		t.Fatal("expected the disposable loopback callback")
	}
	issuer, err := url.Parse(cfg.Session.Issuer)
	if err != nil || issuer.Scheme != "http" || issuer.Hostname() != "127.0.0.1" || issuer.Port() == "" || issuer.Path != "/realms/writer" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		t.Fatal("expected the disposable Keycloak realm")
	}
	origin := "http://" + parsed.Host
	peer := ""
	if os.Getenv("TEI_PARTITION_NODE") != "" {
		peer = required("ADMIN_PORT")
	}
	live := os.Getenv("TEI_LIVE_MERGE") == "1"
	var auth *writerAuthority
	if p.authorities != nil {
		auth = p.authorities.primary
		t.Cleanup(auth.continuity.close)
	}
	handler, err := newAuthorityBrowser(cfg, origin, p.appURL, peer, live, &identityObserver{
		authority: func(pair, direct int) {
			if direct == 401 {
				p.directRefusal.Add(1)
				if pair == 200 {
					p.directoryRefusal.Add(1)
				}
			}
		},
		retired: func(peer bool) {
			if peer {
				p.retiredB.Add(1)
			} else {
				p.retiredA.Add(1)
			}
		},
		checked: func(a, b int) {
			if a != 200 || b != 200 {
				t.Logf("edge identity decision primary=%d peer=%d", a, b)
			}
			if a == 503 && b == 200 {
				p.failedOver.Add(1)
			}
			if b == 401 {
				p.revoked.Add(1)
				if a == 200 {
					p.stale.Add(1)
				}
			}
		}}, auth)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TEI_VM") == "1" {
		p.vm = startVM(t, vmConfig{Config: cfg, Origin: origin, App: p.appURL, Peer: peer, Identity: auth.identity, Directory: auth.directory, Standby: auth.peer, Witness: auth.witness, Proof: auth.proof})
		handler = &p.vm.gate
		if p.vm.silent {
			handler = p.vm.next
		}
	}
	listener, err := net.Listen("tcp", parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	if server.URL != origin {
		t.Fatal("browser listener does not match registered redirect")
	}
	if p.vm != nil && p.vm.edge != nil {
		p.vm.checkStartup(t, origin)
	}
	p.appURL = origin
	p.oidc = map[string]string{"issuer": cfg.Session.Issuer, "editor": required("EDITOR_PASSWORD"), "viewer": required("VIEWER_PASSWORD")}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Pause only the dedicated browser node of this run. No account operation
// or cookie change is involved. A failed assertion must still resume the node.
func pauseBrowserNode(t *testing.T) func() {
	t.Helper()
	id := os.Getenv("TEI_WRITER_NODE")

	port, err := url.Parse(os.Getenv("TEI_OIDC_ISSUER"))
	if err != nil || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) || port.Hostname() != "127.0.0.1" || os.Getenv("TEI_OIDC_ADMIN_PORT") == "" {
		t.Fatal("expected isolated Keycloak nodes")
	}
	run := func(args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, "docker", args...).Output()
		if err != nil {
			t.Fatalf("docker %s: %v", args[0], err)
		}
		return strings.TrimSpace(string(output))
	}
	if run("inspect", "-f", `{{.Config.Hostname}}:{{index .Config.Labels "tei.writer-test"}}`, id) != "browser-node:in-flight" || run("port", id, "8080/tcp") != port.Host {
		t.Fatal("not the isolated browser node")
	}
	run("pause", id)
	return func() { run("unpause", id) }
}

// changeKeycloakAccount changes only the editor of the disposable writer
// realm. Keep the management token here, out of the browser and its logs.
func changeKeycloakAccount(t *testing.T, action, secret string) {
	t.Helper()
	issuer, err := url.Parse(os.Getenv("TEI_OIDC_ISSUER"))

	if err != nil || issuer.Scheme != "http" || issuer.Hostname() != "127.0.0.1" ||
		issuer.Port() == "" || issuer.User != nil || issuer.Path != "/realms/writer" ||
		issuer.RawQuery != "" || issuer.Fragment != "" || secret == "" ||
		os.Getenv("TEI_OIDC_EDITOR_SUB") != "00000000-0000-4000-8000-000000000101" {
		t.Fatal("requires the disposable writer realm on loopback")
	}
	// In the cluster lane use A for login, grants, UserInfo and observations.
	// Only administrative changes go to B. Both serve the same public issuer.
	adminPort := os.Getenv("TEI_OIDC_ADMIN_PORT")
	if os.Getenv("TEI_PERSISTENT") == "1" {
		port := os.Getenv("TEI_AUTHORITY_PORT")
		if port == "" || port == adminPort {
			t.Fatal("requires isolated management fixture")
		}
		adminPort = port
	}
	if adminPort != "" {
		n, err := strconv.Atoi(adminPort)
		if err != nil || n < 1024 || n > 65535 || strconv.Itoa(n) != adminPort || adminPort == issuer.Port() {
			t.Fatal("expected a distinct disposable Keycloak node on loopback")
		}
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	var grant struct {
		Token string `json:"access_token"`
	}
	call := func(method, path, body string, status int, result any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+issuer.Host+path, strings.NewReader(body))
		if err != nil {
			t.Fatal("invalid fixture request")
		}
		if grant.Token == "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req.Header.Set("Authorization", "Bearer "+grant.Token)
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
		}
		if adminPort != "" && os.Getenv("TEI_PARTITION_NODE") != "" {
			req.Host = issuer.Host
			req.URL.Host = net.JoinHostPort("127.0.0.1", adminPort)
		} else if adminPort != "" && grant.Token != "" && method != http.MethodGet {
			req.Host = issuer.Host
			req.URL.Host = net.JoinHostPort("127.0.0.1", adminPort)
			t.Logf("Keycloak %s through admin-node, session observations through browser-node", action)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Keycloak %s %s failed", method, path)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("Keycloak %s %s: HTTP %d, want %d", method, path, resp.StatusCode, status)
		}
		if result != nil && json.NewDecoder(resp.Body).Decode(result) != nil {
			t.Fatalf("invalid Keycloak response to %s %s", method, path)
		}
	}
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {"writer-fixture"},
		"client_secret": {secret},
	}
	call(http.MethodPost, "/realms/writer/protocol/openid-connect/token", form.Encode(), http.StatusOK, &grant)
	if grant.Token == "" {
		t.Fatal("Keycloak did not return a fixture grant")
	}
	const editor = "/admin/realms/writer/users/00000000-0000-4000-8000-000000000101"
	var user struct {
		ID            string `json:"id"`
		Username      string `json:"username"`
		FirstName     string `json:"firstName"`
		LastName      string `json:"lastName"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"emailVerified"`
		Enabled       *bool  `json:"enabled"`
	}
	observe := func() (bool, int) {
		t.Helper()
		user.Enabled = nil
		call(http.MethodGet, editor, "", http.StatusOK, &user)
		if user.ID != "00000000-0000-4000-8000-000000000101" || user.Username != "editor" || user.Enabled == nil {
			t.Fatal("unexpected editor representation")
		}
		var sessions []json.RawMessage
		call(http.MethodGet, editor+"/sessions", "", http.StatusOK, &sessions)
		if sessions == nil {
			t.Fatal("missing Keycloak session list")
		}
		return *user.Enabled, len(sessions)
	}
	enabled, count := observe()
	if os.Getenv("TEI_PERSISTENT") == "1" {
		assertIdentityFixture(t, action+" before", enabled, count)
	}
	switch action {
	case "logout":
		if count == 0 {
			t.Fatal("no live editor session to log out")
		}
		call(http.MethodPost, editor+"/logout", "", http.StatusNoContent, nil)
	case "disable", "enable":
		if action == "disable" && count < 6 {
			t.Fatal("expected three active and three dormant sessions before disabling")
		}
		if enabled == (action == "enable") {
			t.Fatalf("editor already in requested state for %s", action)
		}
		// Include the existing profile in PUT so that changes to required
		// fields cannot force an unrelated profile update at the next login.
		*user.Enabled = action == "enable"
		body, err := json.Marshal(user)
		if err != nil {
			t.Fatal(err)
		}
		call(http.MethodPut, editor, string(body), http.StatusNoContent, nil)
	default:
		t.Fatalf("unknown editor action %q", action)
	}
	after, remaining := observe()
	if os.Getenv("TEI_PERSISTENT") == "1" {
		assertIdentityFixture(t, action+" after", after, remaining)
	}
	t.Logf("Keycloak editor %s: enabled %t -> %t, sessions %d -> %d", action, enabled, after, count, remaining)
	if action == "logout" {
		if after != enabled || remaining != 0 {
			t.Fatal("logout did not clear editor sessions while preserving account state")
		}
	} else if after == enabled || remaining != 0 {
		t.Fatalf("%s did not change account state or retained old sessions", action)
	}
}

// Independent observer. The generated app and Host never receive the
// identity connection used by the optional browser authority check.
func assertIdentityFixture(t *testing.T, phase string, enabled bool, count int) {
	t.Helper()
	id := os.Getenv("TEI_IDENTITY_FIXTURE")
	if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) {
		t.Fatal("expected disposable identity database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	label, err := exec.CommandContext(ctx, "docker", "inspect", "-f", `{{index .Config.Labels "tei.writer-db"}}`, id).Output()
	if err != nil || strings.TrimSpace(string(label)) != "identity-fixture" {
		t.Fatal("unexpected identity database")
	}
	const query = `select u.enabled::text, count(s.user_session_id)
 from user_entity u join realm r on u.realm_id=r.id
 left join offline_user_session s on s.realm_id=r.id and s.user_id=u.id and s.offline_flag='0'
 where r.name='writer' and u.id='00000000-0000-4000-8000-000000000101' group by u.enabled`
	raw, err := exec.CommandContext(ctx, "docker", "exec", id, "psql", "-XAt", "-U", "postgres", "-d", "identity", "-c", query).Output()
	if err != nil || strings.TrimSpace(string(raw)) != fmt.Sprintf("%t|%d", enabled, count) {
		t.Fatalf("identity SQL disagreed with %s: expected enabled=%t online=%d", phase, enabled, count)
	}
	t.Logf("identity SQL %s enabled=%t online=%d", phase, enabled, count)
}

func writerNetworkFault(t *testing.T, start, end string) func() {
	t.Helper()
	run := func(action string) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", "testdata/writer-partition.sh", action)
		out, err := cmd.CombinedOutput()
		t.Logf("Keycloak %s: %s", action, out)
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	run(start)
	return func() { run(end) }
}

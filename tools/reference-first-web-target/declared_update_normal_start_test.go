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
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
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
	operationresultdisplay "tei/tools/reference-operation-result-display"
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

// normalStartHandler is the declared update's Host without the session around it.
func normalStartHandler(t *testing.T, db *sql.DB, root string) (operations.DeclaredUpdate, webcomposition.DeclaredUpdateHandler) {
	t.Helper()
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
	return update, webcomposition.DeclaredUpdateHandler{Update: update, Revision: "r1", Invoker: command.Invoker{
		World: loaded.World, Executor: command.PostgresDataExecutor{World: loaded.World, Store: store},
		Authorizer: command.ReferenceAuthorizer{}, DurableStore: true,
	}}
}

// publishedAnswer returns a check that a JSON answer is one the document of the
// operation states. A create may be posted to the Host itself, which also refuses
// in plain text; the generated application answers in JSON only.
func publishedAnswer(t *testing.T, root, route, operation string) func(raw string) {
	t.Helper()
	api, err := operations.OperationAPIWorkspace(root, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"schema": api.Components.Schemas[operation+"Output"], "paths": api.Paths})
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Schema struct {
			Required   []string
			Properties map[string]struct {
				Type string
				Enum []string
			}
		}
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	content := document.Paths[route]["post"].Responses["default"].Content
	if _, plain := content["text/plain"]; plain != (operation == noteOperation) {
		t.Fatalf("the route %s answers in plain text: %v", route, plain)
	}
	if got := content["application/json"].Schema.Ref; got != "#/components/schemas/"+operation+"Output" {
		t.Fatalf("the route %s answers %q", route, got)
	}
	return func(raw string) {
		t.Helper()
		var answer map[string]string
		if err := json.Unmarshal([]byte(raw), &answer); err != nil {
			t.Errorf("the answer %s is no object of texts: %v", raw, err)
		}
		for _, name := range document.Schema.Required {
			if answer[name] == "" {
				t.Errorf("the answer %s has no %s, which the document promises", raw, name)
			}
		}
		for name, value := range answer {
			stated := document.Schema.Properties[name]
			if stated.Type != "string" || stated.Enum != nil && !slices.Contains(stated.Enum, value) {
				t.Errorf("the document does not state %s=%q of the answer %s", name, value, raw)
			}
		}
	}
}

// publishedRequest is what a caller reads to write a request: the items to send
// and, for each, the values its schema admits and the attribute it writes. That
// attribute must be the one the persistence declares for the column read back.
func publishedRequest(t *testing.T, root, table, operation string) (required []string, admits func(item, value string) bool, attribute func(item string) string) {
	t.Helper()
	api, err := operations.OperationAPIWorkspace(root, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(api.Components.Schemas[operation+"Input"])
	if err != nil {
		t.Fatal(err)
	}
	type values struct {
		Type, Pattern, Format string
		MinLength             int
		MaxLength             *int
		AnyOf                 []values
		Attribute             string `json:"x-tei-attribute"`
	}
	var schema struct {
		Required   []string
		Properties map[string]values
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]string{}
	for _, mapping := range loaded.World.Persistence {
		if mapping.Table == table {
			for _, column := range mapping.Columns {
				declared[column.Column] = string(column.Attribute)
			}
		}
	}
	for item, property := range schema.Properties {
		if (declared[item] != "" || property.Attribute != "") && property.Attribute != declared[item] {
			t.Errorf("%s: the document names the attribute %q, the column of %s holds %q", item, property.Attribute, table, declared[item])
		}
	}
	var admit func(v values, value string) bool
	admit = func(v values, value string) bool {
		layout := map[string]string{"date": time.DateOnly, "date-time": time.RFC3339}[v.Format]
		if _, err := time.Parse(layout, value); layout != "" && err != nil {
			return false
		}
		return regexp.MustCompile(v.Pattern).MatchString(value) && len([]rune(value)) >= v.MinLength &&
			(v.MaxLength == nil || len([]rune(value)) <= *v.MaxLength) &&
			(v.AnyOf == nil || slices.ContainsFunc(v.AnyOf, func(one values) bool { return admit(one, value) }))
	}
	return schema.Required, func(item, value string) bool {
		return schema.Properties[item].Type == "string" && admit(schema.Properties[item], value)
	}, func(item string) string { return schema.Properties[item].Attribute }
}

// notWritten is the expectation of a value that must not be written.
const notWritten = "not written"

// checkPublishedValue holds the document, the Host and the database each to the
// expectation written by hand from ATTRIBUTE_OPERATION_CONTRACT section 3.2, so
// that a mistake the document and the Host share does not pass as agreement.
func checkPublishedValue(t *testing.T, item, attribute, value, want string, admitted bool, status int, stored string) {
	t.Helper()
	took := status == http.StatusOK
	if admitted != (want != notWritten) || took != admitted || took && stored != want || !took && stored != notWritten {
		t.Errorf("%s=%q (%s): want %q; the schema admits it: %v, the Host answers %d, the database holds %q", item, value, attribute, want, admitted, status, stored)
	}
}

func thePublishedUpdateRequestIsWhatTheHostTakes(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	update, handler := normalStartHandler(t, db, root)
	required, admits, attribute := publishedRequest(t, root, "public.order_lines", normalStartOperationID)
	send := func(change func(map[string]any)) (int, string) {
		t.Helper()
		if _, err := db.Exec(`update public.order_lines set unit_price = 7, row_version = 1 where order_line_id = 3`); err != nil {
			t.Fatal(err)
		}
		known := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "7"}, "expectedVersion": "1"}
		// The generated application's route adds the Workspace revision.
		body := map[string]any{"workspaceRevision": "r1"}
		for _, name := range required {
			body[name] = known[name]
		}
		change(body)
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, update.Route, bytes.NewReader(raw)))
		var stored string
		if err := db.QueryRow(`select unit_price::text from public.order_lines where order_line_id = 3`).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored == "7" {
			stored = notWritten
		}
		return answer.Code, stored
	}
	for item, values := range map[string]map[string]string{
		"unit_price": {"25": "25", ".5": "0.5", "5.": "5", "+1": "1", "-1": "-1", "0": "0",
			"": notWritten, "1e3": notWritten, "1,5": notWritten, "NaN": notWritten, ".": notWritten},
		"order_line_id": {"3": "25", "": notWritten, "x": notWritten},
	} {
		for value, want := range values {
			status, stored := send(func(body map[string]any) { body[item] = value })
			checkPublishedValue(t, item, attribute(item), value, want, admits(item, value), status, stored)
		}
	}
	for _, name := range required {
		if status, stored := send(func(body map[string]any) { delete(body, name) }); status == http.StatusOK || stored != notWritten {
			t.Errorf("without the required %s the Host answers %d, the database holds %q", name, status, stored)
		}
	}
}

// A create refuses an empty required text, so an update must not empty one. A
// row that already holds an empty text can still be saved unchanged.
func aRequiredTextCannotBeEmptied(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	for path, edit := range map[string][2]string{
		"semantic/sales/order.tei":                               {"attribute itemCode type std.code\n", "attribute itemCode type std.code required\n"},
		"semantic/sales/line-actions.tei":                        {"unit_price std.money", "item_code std.code"},
		"applications/order-entry/patterns/line-update.tei":      {"unit_price", "item_code"},
		"applications/order-entry/patterns/line-update-http.tei": {"unit_price", "item_code"},
		"databases/sales-core/contracts/order-line.tei":          {"write sales.order_line.unit_price", "write sales.order_line.item_code"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), edit[0]) {
			t.Fatalf("%s does not hold %q", path, edit[0])
		}
		if err := os.WriteFile(full, []byte(strings.ReplaceAll(string(raw), edit[0], edit[1])), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	update, handler := normalStartHandler(t, db, root)
	for _, c := range []struct {
		stored, sent string
		applied      bool
		saved        string
	}{
		{"C-300", "", false, "C-300|1"},
		{"C-300", "D-400", true, "D-400|2"},
		{"", "", true, "|1"},
	} {
		if _, err := db.Exec(`update public.order_lines set item_code = $1::text, row_version = 1 where order_line_id = 3`, c.stored); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]any{"order_line_id": "3", "item_code": c.sent,
			"expected": map[string]string{"item_code": c.stored}, "expectedVersion": "1", "workspaceRevision": "r1"})
		if err != nil {
			t.Fatal(err)
		}
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, update.Route, bytes.NewReader(raw)))
		var saved string
		if err := db.QueryRow(`select item_code||'|'||row_version from public.order_lines where order_line_id = 3`).Scan(&saved); err != nil {
			t.Fatal(err)
		}
		if (answer.Code == http.StatusOK) != c.applied || saved != c.saved {
			t.Errorf("stored %q, sent %q: %d %s, the row holds %s", c.stored, c.sent, answer.Code, answer.Body, saved)
		}
	}
}

// generatedApp generates the application that serves operation with the normal
// CLI, starts it in front of the Host and returns its address.
func generatedApp(t *testing.T, root, operation, hostURL string) string {
	t.Helper()
	cli := declaredUpdateBuildCLI(t)
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-start-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", operation, "-build", "-no-checkout",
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
	return appAddress
}

func TestTheNormalReferenceHostStartupServesTheDeclaredUpdateFromACLIGeneratedApp(t *testing.T) {
	t.Run("a required text cannot be emptied", aRequiredTextCannotBeEmptied)
	t.Run("the published request is what the Host takes", thePublishedUpdateRequestIsWhatTheHostTakes)
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartWorkspace(t)
	// A second item, held as an integer, may change as well.
	guardedShelfEdit(t, root, "databases/sales-core/contracts/order-line.tei", "    write sales.order_line.unit_price\n", "    write sales.order_line.unit_price\n    write sales.order_line.line_number\n")
	guardedShelfEdit(t, root, "semantic/sales/line-actions.tei", "    input unit_price std.money\n", "    input unit_price std.money\n    input line_number std.integer\n")
	guardedShelfEdit(t, root, "applications/order-entry/patterns/line-update.tei", "        item sales.order_line.unit_price\n", "        item sales.order_line.unit_price\n        item sales.order_line.line_number\n")
	for _, pattern := range []string{"line-update.tei", "line-update-http.tei"} {
		guardedShelfEdit(t, root, "applications/order-entry/patterns/"+pattern, "            input unit_price sales.order_line.unit_price\n", "            input unit_price sales.order_line.unit_price\n            input line_number sales.order_line.line_number\n")
	}
	hostURL, update, sessionKey, csrfIssuer := normalStartHostAndServer(t, db, root)

	appAddress := generatedApp(t, root, normalStartOperationID, hostURL)

	required, _, _ := publishedRequest(t, root, "public.order_lines", normalStartOperationID)
	if got := strings.Join(required, " "); got != "expected expectedVersion line_number order_line_id unit_price" {
		t.Fatalf("the document requires %q; the Host takes a request only with both items, also when one keeps its value", got)
	}
	stated := publishedAnswer(t, root, update.Route, normalStartOperationID)
	type object = map[string]any
	read := func(price, number string) object { return object{"unit_price": price, "line_number": number} }
	// send posts what the document asks for, with the reading of the generated
	// /identity route (key 3, unit price 0, line number 2, version 1). The caller does not state a
	// Workspace revision; the generated operation.go adds its own.
	send := func(subject string, csrf bool, change object) (int, webcomposition.DeclaredUpdateAnswer, string) {
		t.Helper()
		known := object{"order_line_id": "3", "unit_price": "25", "line_number": "2", "expected": read("0", "2"), "expectedVersion": "1"}
		body := object{}
		for _, name := range required {
			body[name] = known[name]
		}
		for name, value := range change {
			if body[name] = value; value == omitted {
				delete(body, name)
			}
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
		if subject != "" {
			request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, subject))
		}
		if csrf {
			issued, err := csrfIssuer.Issue(webcomposition.Principal{
				ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
				Subject: subject, PrincipalID: "principal-" + subject,
			})
			if err != nil {
				t.Fatal(err)
			}
			request.AddCookie(issued.Cookie)
			request.Header.Set("X-CSRF-Token", issued.Token)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		rawResponse, _ := io.ReadAll(response.Body)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(rawResponse, &answer)
		stated(string(rawResponse))
		return response.StatusCode, answer, string(rawResponse)
	}
	const conflict = "SAVE_EXPECTED_STATE_CONFLICT"
	// The answers are written by hand from DERIVED_CRUD_OPERATION_DESIGN section 2.1.
	t.Run("a refusal says why and writes nothing", func(t *testing.T) {
		for _, c := range []struct {
			name, subject  string
			csrf           bool
			change         object
			status         int
			code, conflict string
		}{
			{"no session", "", false, nil, http.StatusUnauthorized, "HOST_REFUSED", ""},
			{"no proof of the page", "editor", false, nil, http.StatusForbidden, "HOST_REFUSED", ""},
			{"no permission", "viewer", true, nil, http.StatusForbidden, "HOST_REFUSED", ""},
			{"no permission and an old version", "viewer", true, object{"expectedVersion": "0"}, http.StatusForbidden, "HOST_REFUSED", ""},
			{"no version", "editor", true, object{"expectedVersion": ""}, http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", ""},
			{"an item left out with its value", "editor", true, object{"line_number": omitted, "expected": object{"unit_price": "0"}}, http.StatusBadRequest, "INVALID_COMMAND_INPUT", ""},
			{"an item left out", "editor", true, object{"line_number": omitted}, http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", ""},
			{"no item at all", "editor", true, object{"unit_price": omitted, "line_number": omitted, "expected": object{}}, http.StatusUnprocessableEntity, "NOTHING_TO_SET", ""},
			{"a version that is no counter", "editor", true, object{"expectedVersion": "x"}, http.StatusBadRequest, "INVALID_COMMAND_INPUT", ""},
			{"no value that was read", "editor", true, object{"expected": object{}}, http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", ""},
			{"a price that cannot be read", "editor", true, object{"expected": read("x", "2")}, http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", ""},
			{"an integer that cannot be read", "editor", true, object{"expected": read("0", "x")}, http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", ""},
			{"an old version", "editor", true, object{"expectedVersion": "0"}, http.StatusConflict, conflict, "row-version"},
			{"a version not reached yet", "editor", true, object{"expectedVersion": "2"}, http.StatusConflict, conflict, "row-version"},
			{"an old version and a false price", "editor", true, object{"expectedVersion": "0", "expected": read("8", "2")}, http.StatusConflict, conflict, "row-version"},
			{"a false price", "editor", true, object{"expected": read("8", "2")}, http.StatusConflict, conflict, "expected-state"},
			{"a false integer beside a true price", "editor", true, object{"line_number": "7", "expected": read("0", "9")}, http.StatusConflict, conflict, "expected-state"},
			{"no such row", "editor", true, object{"order_line_id": "999"}, http.StatusConflict, conflict, "missing"},
		} {
			status, answer, raw := send(c.subject, c.csrf, c.change)
			if status != c.status || answer.Status != "rejected" || answer.Code != c.code || answer.Conflict != c.conflict {
				t.Errorf("%s: %d %s, want %d %s %s", c.name, status, raw, c.status, c.code, c.conflict)
			}
			if now := normalStartSnapshot(t, db); !slices.Equal(now, before) {
				t.Fatalf("%s changed the rows:\n got %v\nwant %v", c.name, now, before)
			}
		}
	})
	if len(before) < 3 {
		t.Fatalf("before snapshot too short: %v", before)
	}
	want := slices.Clone(before)
	applied := func(change object, row string) {
		t.Helper()
		if status, answer, raw := send("editor", true, change); status != http.StatusOK || answer.Status != "applied" {
			t.Fatalf("normal-start declared update: status=%d body=%s", status, raw)
		}
		want[2] = row
		if after := normalStartSnapshot(t, db); !slices.Equal(after, want) {
			t.Fatalf("normal-start declared update changed the wrong rows:\n got %v\nwant %v", after, want)
		}
	}
	applied(nil, "3|1001|2|C-300|5.00|25.00||v2")
	// The same request again carries the version before its own change.
	if status, answer, raw := send("editor", true, nil); status != http.StatusConflict || answer.Conflict != "row-version" {
		t.Fatalf("the same request again: %d %s", status, raw)
	}
	applied(object{"line_number": "7", "expected": read("25", "2"), "expectedVersion": "2"}, "3|1001|7|C-300|5.00|25.00||v3")
	// The values already stored are no change: the version stays, so the same
	// request is answered the same way again.
	for range 2 {
		applied(object{"line_number": "7", "expected": read("25", "7"), "expectedVersion": "3"}, "3|1001|7|C-300|5.00|25.00||v3")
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
    attribute memo type std.text value "as usual" max-length 20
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
	stated := publishedAnswer(t, root, noteRoute, noteOperation)
	refused := func(name string, got shelfAnswer, status int, code, rows string) {
		t.Helper()
		stated(got.raw)
		if got.status != status || got.answer.Status != "rejected" || got.answer.Code != code || strings.Contains(got.raw, "SQLSTATE") {
			t.Fatalf("%s: status=%d body=%s, want %d %s", name, got.status, got.raw, status, code)
		}
		if now := stored(); now != rows {
			t.Fatalf("%s changed the table: %s, want %s", name, now, rows)
		}
	}

	if response, err := http.Post(route, "application/json", strings.NewReader("{}")); err != nil {
		t.Fatal(err)
	} else if response.Body.Close(); response.StatusCode != http.StatusUnauthorized || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("a create without a session: %d %s", response.StatusCode, response.Header.Get("Content-Type"))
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
	} else {
		stated(got.raw)
	}
	// PostgreSQL repeats the refused key in its error; the Host log must not.
	var logged bytes.Buffer
	log.SetOutput(&logged)
	duplicate := send(map[string]any{"memo": "other"})
	log.SetOutput(os.Stderr)
	refused("the same number again", duplicate, http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", first+"db")
	if text := logged.String(); strings.Contains(text, "N-1") || !strings.Contains(text, "SQLSTATE 23505") {
		t.Fatalf("the log of a refused duplicate: %s", text)
	}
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
		{"an item with an initial value is missing", "memo", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"null", "due", nil, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"a JSON boolean", "urgent", false, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"an item the create does not take", "written_by", "x", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"another spelling of yes", "urgent", "t", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"no such day", "due", "2026-02-30", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"not a number", "weight", "1,5", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a number only Go reads", "weight", "NaN", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"longer than its attribute declares", "memo", strings.Repeat("あ", 21), http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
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

	t.Run("the published request is what the Host takes", func(t *testing.T) {
		required, admits, attribute := publishedRequest(t, root, "public.shelf_notes", noteOperation)
		send := func(column string, change func(map[string]any)) (int, string) {
			t.Helper()
			body := map[string]any{}
			for _, name := range required {
				body[name] = map[string]string{"note_code": "S-1", "urgent": "true"}[name]
			}
			change(body)
			got := shelfPost(t, route, sessionKey, csrfIssuer, "editor", body)
			stored := notWritten
			if err := db.QueryRow(`select coalesce(` + column + `, 'null') from public.shelf_notes where note_code <> 'N-1'`).Scan(&stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
				t.Fatal(err)
			}
			run(`delete from public.shelf_notes where note_code <> 'N-1'`)
			return got.status, stored
		}
		for item, values := range map[string]map[string]string{
			"note_code": {"S-1": "S-1", "": notWritten},
			"urgent":    {"true": "true", "false": "false", "": notWritten, "t": notWritten, "TRUE": notWritten},
			"due":       {"2027-01-31": "2027-01-31", "": "null", "2026-02-30": notWritten, "31/01/2027": notWritten},
			"weight": {"12.50": "12.50", ".5": "0.50", "5.": "5.00", "+1": "1.00", "-1": "-1.00", "0": "0.00", "": "null",
				"1e3": notWritten, "1,5": notWritten, ".": notWritten},
			"memo": {"x": "x", "": "", strings.Repeat("あ", 20): strings.Repeat("あ", 20), strings.Repeat("あ", 21): notWritten},
			"seen": {"2027-01-31T08:15:00+09:00": "2027-01-30T23:15:00Z", "": "null", "x": notWritten},
		} {
			column := item + "::text"
			if item == "seen" {
				column = `to_char(seen at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`
			}
			for value, want := range values {
				status, stored := send(column, func(body map[string]any) { body[item] = value })
				checkPublishedValue(t, item, attribute(item), value, want, admits(item, value), status, stored)
			}
		}
		for _, name := range required {
			if status, stored := send("note_code", func(body map[string]any) { delete(body, name) }); status == http.StatusOK || stored != notWritten {
				t.Errorf("without the required %s the Host answers %d, the database holds %q", name, status, stored)
			}
		}
	})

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
		notePath := filepath.Join(root, "semantic", "sales", "shelf-note.tei")
		note, err := os.ReadFile(notePath)
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.NewReplacer(
			"type SeenAt from", "type Mark from std.text values { \"red\" \"blue\" }\ntype SeenAt from",
			"memo type std.text value \"as usual\" max-length 20", "memo type sales.mark",
			"weight type std.decimal", "weight type std.decimal value \"2.50\"",
			"urgent type std.boolean required", "urgent type std.boolean value \"true\" required",
			"noteCode type sales.note_code required", "noteCode type sales.note_code required immutable",
		).Replace(string(note))
		if err := os.WriteFile(notePath, []byte(changed), 0o644); err != nil {
			t.Fatal(err)
		}
		configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
		rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
		setShelfScope(t, configPath, "")
		appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")
		route := "http://" + start(root, authzPath, configPath) + noteRoute
		raw := string(page(t, route, normalStartToken(t, sessionKey, "editor")))
		if !strings.Contains(raw, `name="sales.shelf_note.seen" type="text"`) {
			t.Fatalf("the page offers a date-time without an offset: %s", raw)
		}
		if !strings.Contains(raw, `name="sales.shelf_note.memo"><option value=""></option><option value="red">`) {
			t.Fatalf("a choice nobody made has a value: %s", raw)
		}
		if !strings.Contains(raw, `name="sales.shelf_note.note_code" type="text" value="" required>`) {
			t.Fatalf("an item that may not change later cannot be entered: %s", raw)
		}
		if !strings.Contains(raw, `name="sales.shelf_note.weight" type="number" value="2.50">`) || !strings.Contains(raw, `name="sales.shelf_note.urgent" type="checkbox" checked>`) || strings.Count(raw, `<span class="lookup">初期値</span>`) != 2 {
			t.Fatalf("a declared initial value is not shown as one: %s", raw)
		}
		send := func(seen string) shelfAnswer {
			return shelfPost(t, route, sessionKey, csrfIssuer, "editor", map[string]any{"note_code": "Z-1", "urgent": "false", "due": "", "weight": "", "memo": "", "seen": seen})
		}
		refused("a date-time without an offset", send("2027-01-31T08:15"), http.StatusBadRequest, "INVALID_COMMAND_INPUT", first+"db")
		if got, rows := send("2027-01-31T08:15:00-05:00"), first+"db Z-1|f|null|null|[]|2027-01-31 13:15|db"; got.status != http.StatusOK || stored() != rows {
			t.Fatalf("a stated offset: status=%d body=%s rows=%s", got.status, got.raw, stored())
		}
	})

	inABrowser := func(t *testing.T, address string) {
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
		cut, replaced := false, ""
		proxy.ModifyResponse = func(r *http.Response) error {
			hands := r.Request.URL.Query().Get("hands")
			if r.Request.Method == http.MethodPost {
				if cut {
					return fmt.Errorf("the answer is lost")
				}
				if replaced != "" {
					r.StatusCode, r.Status = http.StatusBadRequest, ""
					r.Body, r.ContentLength = io.NopCloser(strings.NewReader(replaced)), int64(len(replaced))
					r.Header.Set("Content-Length", strconv.Itoa(len(replaced)))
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
			replaced                       string // what the page hears instead of the Host's answer
		}{
			{name: "all values", hands: full + press, state: "saved", says: "保存しました", adds: `B-1|t|2027-01-31|12.50|[ <a> & "b" ]|2027-01-30 23:15|db`},
			{name: "nothing but the number, pressed twice", hands: `item("note_code").value="B-2";` + press + press, state: "saved", adds: " B-2|f|null|null|[as usual]|null|db"},
			{name: "the initial value is emptied", hands: `item("note_code").value="B-3";item("memo").value="";` + press, state: "saved", adds: " B-3|f|null|null|[]|null|db"},
			{name: "the same number again", hands: `item("note_code").value="B-2";` + press, state: "refused", says: "COMMAND_BUSINESS_DENIED"},
			{name: "no number", hands: press, state: "not-saved"},
			{name: "a number the browser cannot read", hands: `item("note_code").value="B-3";item("weight").focus();document.execCommand("insertText",false,"1e");` + press, state: "not-saved"},
			{name: "the answer is lost", hands: `item("note_code").value="B-4";` + press, state: "unknown", says: "送り直さず", adds: " B-4|f|null|null|[as usual]|null|db", cut: true},
			{name: "a failure after the save began", hands: `item("note_code").value="B-5";` + press, state: "unknown", says: "送り直さず", adds: " B-5|f|null|null|[as usual]|null|db", replaced: `{"status":"rejected","code":"UNDECLARED_COMMAND_EFFECT"}`},
		} {
			cut, replaced = tc.cut, tc.replaced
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
	}
	t.Run("in a browser", func(t *testing.T) { inABrowser(t, address) })
	t.Run("from a generated application", func(t *testing.T) {
		app := generatedApp(t, root, noteOperation, "http://"+address)
		if raw := string(page(t, "http://"+app+"/", "")); !strings.Contains(raw, `<a href="`+noteRoute+`">New: `+noteOperation+`</a>`) {
			t.Fatalf("the list page does not lead to the entry page: %s", raw)
		}
		if raw := string(page(t, "http://"+app+noteRoute, "")); strings.TrimSpace(raw) != "authentication required" {
			t.Fatalf("the entry page without a session: %s", raw)
		}
		run(`delete from public.shelf_notes`)
		appRoute := "http://" + app + noteRoute
		body := map[string]any{"note_code": "G-1", "urgent": "true", "due": "", "weight": "", "memo": "", "seen": ""}
		refused("a caller without the permission", shelfPost(t, appRoute, sessionKey, csrfIssuer, "viewer", body), http.StatusForbidden, "HOST_REFUSED", "")
		body["due"] = "2026-02-30"
		refused("no such day", shelfPost(t, appRoute, sessionKey, csrfIssuer, "editor", body), http.StatusBadRequest, "INVALID_COMMAND_INPUT", "")
		confirmError = fmt.Errorf("directory offline")
		body["due"] = ""
		if got := shelfPost(t, appRoute, sessionKey, csrfIssuer, "editor", body); got.status != http.StatusBadGateway || got.answer.Status != "unknown" || stored() != "" {
			t.Fatalf("a Host that could not decide: status=%d body=%s rows=%s", got.status, got.raw, stored())
		}
		confirmError = nil
		base := map[string]any{"note_code": "G-1", "urgent": "true", "due": "", "weight": "", "memo": "", "seen": ""}
		post := func(subject string, change map[string]any) shelfAnswer {
			t.Helper()
			sent := map[string]any{}
			for name, value := range base {
				sent[name] = value
			}
			for name, value := range change {
				if sent[name] = value; value == omitted {
					delete(sent, name)
				}
			}
			return shelfPost(t, appRoute, sessionKey, csrfIssuer, subject, sent)
		}
		refused("the name of a column the create does not take", post("editor", map[string]any{"written_by": "x"}), http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
		refused("the attribute name instead of the item", post("editor", map[string]any{"noteCode": "G-1", "note_code": omitted}), http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
		refused("the full attribute name", post("editor", map[string]any{"sales.shelf_note.memo": "x"}), http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
		refused("a reserved name", post("editor", map[string]any{"workspaceRevision": "r1"}), http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
		refused("a required item is missing", post("editor", map[string]any{"urgent": omitted}), http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
		refused("the key is empty", post("editor", map[string]any{"note_code": ""}), http.StatusUnprocessableEntity, "KEY_INCOMPLETE", "")
		if err := os.WriteFile(authzPath, withoutRule, 0o600); err != nil {
			t.Fatal(err)
		}
		refused("no rule for this create", post("editor", nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
		if err := os.WriteFile(authzPath, granted, 0o600); err != nil {
			t.Fatal(err)
		}
		run(`update public.note_permission set enabled = false`)
		refused("revoked for this target", post("editor", nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
		run(`update public.note_permission set enabled = true`)
		if got := post("editor", nil); got.status != http.StatusOK || got.answer.Status != "applied" || stored() != "G-1|t|null|null|[]|null|db" {
			t.Fatalf("the same request with nothing wrong: status=%d body=%s rows=%s", got.status, got.raw, stored())
		}
		refused("the same number again", post("editor", nil), http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", "G-1|t|null|null|[]|null|db")
		inABrowser(t, app)
	})
}

// The entry page may say "refused" only for a code the shared classification
// holds to be answered before anything is written.
func TestTheEntryPageRefusesOnlyWhatIsAnsweredBeforeAWrite(t *testing.T) {
	_, list, _ := strings.Cut(declaredCreateScript, "const refusals = [")
	list, _, found := strings.Cut(list, "]")
	codes := regexp.MustCompile(`"([A-Z_]+)"`).FindAllStringSubmatch(list, -1)
	if !found || len(codes) == 0 {
		t.Fatal("the page lists no refusals")
	}
	for _, code := range codes {
		view, err := operationresultdisplay.Classify(operationresultdisplay.DeclaredUpdateAnswerEvidence("rejected", code[1], "", operationresultdisplay.ReadOutcome{}))
		if err != nil || view.Category != operationresultdisplay.CategoryKnownRejection && view.Category != operationresultdisplay.CategoryKnownConflict {
			t.Errorf("%s: %s %v", code[1], view.Category, err)
		}
	}
}

// A page that shows a value the create would lose does not start.
func TestADeclaredCreatePageThatWouldLoseAValueStopsTheStart(t *testing.T) {
	normalStartDB(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	for _, tc := range []struct{ name, extraItem, writtenBy, want string }{
		{"an item the create does not take", "        item sales.shelf_note.written_by\n", "", "sales.shelf_note.written_by, which the create does not take"},
		{"a required attribute nobody fills", "", " required", "does not take the required or key attribute sales.shelf_note.written_by"},
		{"a key nobody fills", "", "\n    candidate-key Writer {\n        field sales.shelf_note.written_by\n    }", "does not take the required or key attribute sales.shelf_note.written_by"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := shelfNoteWorkspace(t, tc.extraItem)
			notePath := filepath.Join(root, "semantic", "sales", "shelf-note.tei")
			note, err := os.ReadFile(notePath)
			if err != nil {
				t.Fatal(err)
			}
			const writtenBy = "writtenBy type std.text"
			if err := os.WriteFile(notePath, []byte(strings.Replace(string(note), writtenBy, writtenBy+tc.writtenBy, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
			rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
			setShelfScope(t, configPath, "")
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			err = runCombinedWebTargetWithHost(ctx, webHostWiring{}, []string{
				"-workspace", root, "-application", "order_entry",
				"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
				"-target-revision", testTargetRevision, "-listen", freeLoopbackAddress(t),
				"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
				"-serve-read-from-db", "-declared-update-config", configPath,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

// Only a standard update can name its writer. A create that names one must stop
// the start, not serve a page that saves without the check it asked for.
func TestADeclaredCreateThatNamesAWriterStopsTheStart(t *testing.T) {
	root := shelfNoteWorkspace(t, "")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ writer, want string }{
		{`"writer":"development/sales/sales_core.shelf_note","writerDatabase":"orders","writerSystemId":"1",`, "does not select the standard update " + noteOperation},
		{"", "needs the Host's PostgreSQL connection"}, // without a writer the same create gets past the check
	} {
		if err := os.WriteFile(configPath, []byte("{"+tc.writer+strings.TrimPrefix(string(raw), "{")), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
			legacyFixturePath(t, "users.json"), authzPath, nil, nil, nil, nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("writer %q: err=%v, want %q", tc.writer, err, tc.want)
		}
	}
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

// The published request of a create names exactly the items its Host takes: the
// attributes the record pattern binds, whatever the inputs are called.
func TestThePublishedCreateRequestNamesWhatTheHostTakes(t *testing.T) {
	const record, route, note = "shelf-note-record.tei", "add-shelf-note.tei", "shelf-note.tei"
	const stored = "databases/sales-core/persistence/shelf-note.tei"
	const memo, taken = "            input memo sales.shelf_note.memo\n", "due memo note_code seen urgent weight"
	bindings := ""
	for _, name := range []string{"note_code", "urgent", "due", "weight", "memo", "seen"} {
		bindings += "            input " + name + " sales.shelf_note." + name + "\n"
	}
	renamed := strings.Replace(memo, "input memo", "input remark", 1)
	for _, c := range []struct {
		name  string
		edits [][3]string
		want  string
	}{
		{"as declared", nil, taken},
		{"an input named unlike its attribute", [][3]string{
			{note, "    input memo std.text\n", "    input remark std.text\n"}, {record, memo, renamed}, {route, memo, renamed},
		}, taken},
		{"the route binds more than the Host takes", [][3]string{
			{route, memo, memo + "            input written_by sales.shelf_note.written_by\n"},
		}, taken},
		{"a required item no pattern binds stays", [][3]string{
			{note, "    attribute writtenBy type std.text\n", "    attribute writtenBy type std.text required\n"},
		}, taken + " written_by"},
		{"a candidate key no pattern binds stays", [][3]string{
			{note, "    attribute writtenBy type std.text\n", "    attribute writtenBy type std.text\n    candidate-key Writer {\n        field sales.shelf_note.written_by\n    }\n"},
		}, taken + " written_by"},
		{"a primary key no pattern binds stays", [][3]string{
			{note, "    attribute noteCode type sales.note_code required\n", "    attribute noteCode type sales.note_code\n"},
			{stored, "-> note_code storage varchar required", "-> note_code storage varchar optional"},
			{record, "            input note_code sales.shelf_note.note_code\n", ""},
		}, taken},
		{"no pattern binds an input", [][3]string{{record, bindings, ""}, {route, bindings, ""}}, taken + " written_by"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := shelfNoteWorkspace(t, "")
			// Another Database keeps the same Data by another key. The application does
			// not use it, so it says nothing about what this create takes.
			for path, content := range map[string]string{
				"database.tei": "database note_archive {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n",
				"persistence/shelf-note.tei": `persist note_archive.shelf_note {
    database note_archive
    semantic sales.shelf_note
    table public.archived_notes

    column sales.shelf_note.written_by -> written_by storage varchar required

    primary-key sales.shelf_note.written_by
}
`,
			} {
				full := filepath.Join(root, "databases", "note-archive", filepath.FromSlash(path))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, edit := range c.edits {
				path := filepath.Join(root, "applications", "order-entry", "patterns", edit[0])
				switch edit[0] {
				case note:
					path = filepath.Join(root, "semantic", "sales", note)
				case stored:
					path = filepath.Join(root, filepath.FromSlash(stored))
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(string(raw), edit[1]) != 1 {
					t.Fatalf("%s does not hold %q once", edit[0], edit[1])
				}
				if err := os.WriteFile(path, []byte(strings.Replace(string(raw), edit[1], edit[2], 1)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			api, err := operations.OperationAPIWorkspace(root, "order_entry", noteOperation)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(api.Components.Schemas[noteOperation+"Input"])
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]any `json:"properties"`
				Required   []string       `json:"required"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(schema.Required, " "); got != c.want || len(schema.Properties) != len(schema.Required) {
				t.Fatalf("required %q with %d properties, want %q", got, len(schema.Properties), c.want)
			}
		})
	}
}

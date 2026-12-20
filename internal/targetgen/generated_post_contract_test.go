package targetgen_test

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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/targetgen"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	generatedUpdatePattern    = "order_entry.order_line_unit_price_update"
	generatedUpdateCapability = "sales.update_order_line_unit_price"
	generatedUpdateRoute      = "/api/order-lines/unit-price"
)

// destinationOrderLineWorkspace copies the public reference Workspace and adds
// only the declarations the one-line update needs: the displayed version, the
// update capability and one command pattern with a declared http-api binding.
func destinationOrderLineWorkspace(t *testing.T) (string, workspace.Result) {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "reference", "workspace"), root)

	edit := func(path, old, added string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, old+added, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n", "    attribute version type std.integer\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    primary-key sales.order_line.order_line_id\n",
		"    version sales.order_line.version\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column row_version -> sales.order_line.version\n")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlRaw, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlOld = "    shipped_on\nFROM public.order_lines"
	const sqlNew = "    shipped_on,\n    row_version\nFROM public.order_lines"
	if strings.Count(string(sqlRaw), sqlOld) != 1 {
		t.Fatalf("order-line-find-by-order.sql does not hold its shipped_on select once")
	}
	if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(sqlRaw), sqlOld, sqlNew, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "semantic/sales/order-line-update-actions.tei", `namespace sales

capability update_order_line_unit_price {
    input order_line_id sales.order_line_id
    input unit_price std.money
    outcome updated sales.order_line
    effect update sales.order_line
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/order-line-unit-price-update.tei", `pattern order_entry.order_line_unit_price_update command {
    capability sales.update_order_line_unit_price
    interaction {
        command sales.update_order_line_unit_price {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            bind http-api {
                route "/api/order-lines/unit-price"
                method post
                body json
            }
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/realizations/order-line-price-update.tei", `realize sales.update_order_line_unit_price with custom go
`)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the destination order-line workspace: %v", err)
	}
	return root, loaded
}

func TestTheGeneratedPostRouteCarriesOneDeclaredCommandToTheExistingHostAndStore(t *testing.T) {
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines cascade`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines cascade`) })
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint not null primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date,
		row_version bigint not null default 1
	)`); err != nil {
		t.Fatalf("create the public order_lines fixture table: %v", err)
	}
	seed, err := os.ReadFile(filepath.Join(repositoryRoot(t), "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("seed the public order_lines fixture: %v", err)
	}

	root, loaded := destinationOrderLineWorkspace(t)
	operation, err := targetgen.Generate(targetgen.Options{
		Root:             root,
		Rules:            []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID:         "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		CommandPatternID: generatedUpdatePattern,
	})
	if err != nil {
		t.Fatalf("generate the declared command route: %v", err)
	}
	if operation.CommandOperation == nil || operation.CommandOperation.Route != generatedUpdateRoute ||
		operation.CommandOperation.Method != http.MethodPost || operation.CommandOperation.Pattern != generatedUpdatePattern ||
		operation.CommandOperation.Capability != generatedUpdateCapability {
		t.Fatalf("command operation=%+v, want the declared route/pattern/capability", operation.CommandOperation)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: operation,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/generated-post-proof",
	})
	if err != nil {
		t.Fatalf("build the generated application with its POST route: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}

	hostURL, editorToken, viewerToken := startExistingSessionHost(t, db, loaded.World, operation.CommandOperation)
	before := orderLineRows(t, db)

	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the generated application: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the generated application did not answer: %v\n%s", err, stderr.String())
	}

	// The generated identity route supplies the complete key and the displayed
	// version. The key is order_line_id=3, not the row position or the shared
	// line_number=2.
	version, expectedPrice, ok := identityRow(t, "http://"+addr+"/identity?order_id=1001", "3")
	if !ok || version != "1" || expectedPrice != "0" {
		t.Fatalf("generated identity for key 3: version=%q unit_price=%q ok=%v", version, expectedPrice, ok)
	}

	postBody := map[string]any{
		"operation":       generatedUpdatePattern,
		"key":             map[string]string{"sales.order_line.order_line_id": "3"},
		"inputs":          map[string]string{"unit_price": "25"},
		"expectedVersion": version,
		"expectedState":   map[string]string{"sales.order_line.unit_price": expectedPrice},
	}
	raw, err := json.Marshal(postBody)
	if err != nil {
		t.Fatal(err)
	}
	post := func(token, csrf string, body []byte) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, "http://"+addr+generatedUpdateRoute, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("X-TEI-Identity-Token", token)
		}
		if csrf != "" {
			req.Header.Set("X-Synthetic-CSRF", csrf)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		response, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, response
	}

	resp, response := post(editorToken, "matching", raw)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("generated POST answered %d: %s", resp.StatusCode, response)
	}
	var completed struct {
		Result  *command.Result `json:"result"`
		Failure *struct {
			Code string `json:"code"`
		} `json:"failure"`
	}
	if err := json.Unmarshal(response, &completed); err != nil {
		t.Fatalf("decode generated POST result: %v\n%s", err, response)
	}
	if completed.Failure != nil || completed.Result == nil || completed.Result.Outcome == nil ||
		string(completed.Result.Outcome.Name) != "updated" ||
		completed.Result.Persistence != command.PersistenceResourceObserved {
		t.Fatalf("generated POST result=%s", response)
	}
	after := orderLineRows(t, db)
	requireOnlyOrderLineChanged(t, before, after, "3", "25", "2")

	type operationFailureView struct {
		Code          string `json:"code"`
		Kind          string `json:"kind"`
		Retryable     string `json:"retryable"`
		EffectUnknown bool   `json:"effectUnknown"`
	}
	type operationResultView struct {
		Result  *command.Result       `json:"result"`
		Failure *operationFailureView `json:"failure"`
	}
	decode := func(body []byte) operationResultView {
		t.Helper()
		var view operationResultView
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatalf("decode generated POST response: %v\n%s", err, body)
		}
		return view
	}
	makeBody := func(operation, version, inputPrice, expectedPrice string) []byte {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"operation":       operation,
			"key":             map[string]string{"sales.order_line.order_line_id": "3"},
			"inputs":          map[string]string{"unit_price": inputPrice},
			"expectedVersion": version,
			"expectedState":   map[string]string{"sales.order_line.unit_price": expectedPrice},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	// A stale displayed version is a business conflict, not an unknown failure.
	resp, response = post(editorToken, "matching", makeBody(generatedUpdatePattern, "1", "30", "25"))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale version answered %d: %s", resp.StatusCode, response)
	}
	view := decode(response)
	if view.Result != nil || view.Failure == nil || view.Failure.Code != "SAVE_EXPECTED_STATE_CONFLICT" ||
		view.Failure.Kind != string(failure.BusinessRejection) || view.Failure.Retryable != string(failure.NotRetryable) ||
		view.Failure.EffectUnknown {
		t.Fatalf("stale version result=%s", response)
	}
	if now := orderLineRows(t, db); !equalOrderLineRows(now, after) {
		t.Fatalf("stale version changed the rows: %+v", now)
	}

	// The expected state is also consulted with a matching current version.
	resp, response = post(editorToken, "matching", makeBody(generatedUpdatePattern, "2", "25", "0"))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("mismatched expected state answered %d: %s", resp.StatusCode, response)
	}
	view = decode(response)
	if view.Failure == nil || view.Failure.Code != "SAVE_EXPECTED_STATE_CONFLICT" || view.Failure.EffectUnknown {
		t.Fatalf("mismatched expected state result=%s", response)
	}
	if now := orderLineRows(t, db); !equalOrderLineRows(now, after) {
		t.Fatalf("mismatched expected state changed the rows: %+v", now)
	}

	// An explicit operation id that does not match this route is refused before
	// the Command is built.
	resp, response = post(editorToken, "matching", makeBody("order_entry.order_update", "2", "30", "25"))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("the wrong operation id answered %d: %s", resp.StatusCode, response)
	}
	if now := orderLineRows(t, db); !equalOrderLineRows(now, after) {
		t.Fatalf("the wrong operation id changed the rows: %+v", now)
	}

	// A verified viewer is denied by the existing canonical authorization; a
	// missing session never reaches the Host's Invoke handler.
	resp, response = post(viewerToken, "matching", makeBody(generatedUpdatePattern, "2", "30", "25"))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("the viewer answered %d: %s", resp.StatusCode, response)
	}
	resp, response = post("", "matching", makeBody(generatedUpdatePattern, "2", "30", "25"))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the anonymous request answered %d: %s", resp.StatusCode, response)
	}
	if now := orderLineRows(t, db); !equalOrderLineRows(now, after) {
		t.Fatalf("a rejected request changed the rows: %+v", now)
	}
}

func TestTheDeclaredHttpApiBindingBecomesOneGeneratedPostRoute(t *testing.T) {
	root, _ := destinationOrderLineWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:             root,
		Rules:            []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID:         "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		CommandPatternID: generatedUpdatePattern,
	})
	if err != nil {
		t.Fatalf("generate with one declared command: %v", err)
	}
	if app.CommandOperation == nil || app.CommandOperation.Route != generatedUpdateRoute ||
		app.CommandOperation.Method != http.MethodPost || app.CommandOperation.Pattern != generatedUpdatePattern {
		t.Fatalf("command operation=%+v, want the declared POST route", app.CommandOperation)
	}
	generated := false
	for _, file := range app.Files {
		if file.Path == "app.go" && bytes.Contains(file.Content, []byte(`mux.HandleFunc("`+generatedUpdateRoute+`"`)) {
			generated = true
		}
	}
	if !generated {
		t.Fatal("the generated app.go does not carry the declared http-api POST route")
	}
	if _, err := targetgen.Generate(targetgen.Options{
		Root:             root,
		Rules:            []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID:         "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		CommandPatternID: "order_entry.not_a_pattern",
	}); err == nil || !strings.Contains(err.Error(), "is not declared by an application") {
		t.Fatalf("unknown command pattern error=%v, want a refusal", err)
	}
}

type hostAdapterResolver func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f hostAdapterResolver) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

func writeOrderLineAuthorizationFixture(t *testing.T) string {
	t.Helper()
	source := filepath.Join(repositoryRoot(t), "reference", "legacy-auth", "authorization.json")
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Schema string              `json:"schema"`
		Rules  []map[string]string `json:"rules"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document.Rules = append(document.Rules, map[string]string{
		"organization_code": "SALES",
		"role_code":         "ORDER_EDITOR",
		"action":            "execute",
		"resource":          generatedUpdatePattern,
		"effect":            "allow",
	})
	out, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "authorization.json")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func startExistingSessionHost(t *testing.T, db *sql.DB, world ir.World, operation *targetgen.CommandOperation) (string, string, string) {
	t.Helper()
	var selected application.Pattern
	found := false
	for _, applicationValue := range world.Applications {
		for _, pattern := range applicationValue.Patterns {
			if pattern.ID == operation.Pattern {
				selected = pattern
				found = true
			}
		}
	}
	if !found || selected.Interaction == nil {
		t.Fatalf("the generated command pattern %s is not in the loaded World", operation.Pattern)
	}
	var keyAttribute core.CanonicalID
	for _, mapping := range world.Persistence {
		if mapping.SemanticData == "sales.order_line" && len(mapping.PrimaryKey) == 1 {
			keyAttribute = mapping.PrimaryKey[0]
		}
	}
	if keyAttribute == "" {
		t.Fatal("the order line persistence mapping has no single primary key")
	}
	var keyParameter string
	nonKeyParameters := map[string]bool{}
	for _, command := range selected.Interaction.Commands {
		if command.Capability != operation.Capability {
			continue
		}
		for _, binding := range command.Inputs {
			if binding.Attribute == keyAttribute {
				keyParameter = binding.Name
			} else {
				nonKeyParameters[binding.Name] = true
			}
		}
	}
	if keyParameter == "" {
		t.Fatal("the declared command interaction has no input bound to the order line key")
	}

	usersPath := filepath.Join(repositoryRoot(t), "reference", "legacy-auth", "users.json")
	authorizationPath := writeOrderLineAuthorizationFixture(t)
	resolver := driver.NewResolver(world)
	fixtureStore, err := legacyauth.LoadFixtureStore(usersPath)
	if err != nil {
		t.Fatal(err)
	}
	issuer := "https://idp.example.test/tenant-a"
	clientID := "tei-order-entry"
	providerID := "corp-idp"
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	signToken := func(subject string) string {
		t.Helper()
		header, err := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "ed-1"})
		if err != nil {
			t.Fatal(err)
		}
		claims, err := json.Marshal(map[string]any{
			"iss": issuer, "sub": subject, "aud": clientID,
			"exp": now.Add(time.Hour).Unix(), "iat": now.Add(-time.Minute).Unix(),
		})
		if err != nil {
			t.Fatal(err)
		}
		encode := func(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }
		input := encode(header) + "." + encode(claims)
		return input + "." + encode(ed25519.Sign(private, []byte(input)))
	}
	editorToken, viewerToken := signToken("oidc-editor"), signToken("oidc-viewer")
	sessionVerifier := webcomposition.TokenSessionVerifier{
		HeaderName: "X-TEI-Identity-Token",
		Config: oidclogin.Config{
			ProviderID: providerID, ExpectedIssuer: issuer, ClientID: clientID,
			ClockSkew: 30 * time.Second, Keys: []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			switch identity.Subject {
			case "oidc-editor":
				return "employee-1", nil
			case "oidc-viewer":
				return "employee-2", nil
			}
			return "", fmt.Errorf("no application principal for %s", identity.Subject)
		},
		Now: func() time.Time { return now },
	}
	links := func(_ context.Context, subject webcomposition.ExternalSubject) (webcomposition.SubjectLink, bool, error) {
		if subject.ProviderID != providerID || subject.Issuer != issuer {
			return webcomposition.SubjectLink{}, false, nil
		}
		switch subject.Subject {
		case "oidc-editor":
			return webcomposition.SubjectLink{PrincipalID: "employee-1", SubjectID: "subject-order-editor"}, true, nil
		case "oidc-viewer":
			return webcomposition.SubjectLink{PrincipalID: "employee-2", SubjectID: "subject-order-viewer"}, true, nil
		}
		return webcomposition.SubjectLink{}, false, nil
	}
	links, err = webcomposition.NewActiveLegacySubjectLinks(links, fixtureStore, func() time.Time { return now })
	if err != nil {
		t.Fatalf("compose the existing active legacy subject links: %v", err)
	}
	adapters := hostAdapterResolver(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
		if binding.Identity() != "order_entry/security.authorize" {
			return nil, fmt.Errorf("unexpected authorization binding %s", binding.Identity())
		}
		store, err := legacyauth.LoadFixtureStore(usersPath)
		if err != nil {
			return nil, err
		}
		rule, err := legacyauthorization.LoadFixtureRule(authorizationPath)
		if err != nil {
			return nil, err
		}
		return legacyauthorization.Adapter{Store: store, Rule: rule}, nil
	})
	authorize, err := webcomposition.NewCanonicalActionAuthorizer(
		resolver, "order_entry", operation.Pattern, links, adapters,
	)
	if err != nil {
		t.Fatalf("compose the existing canonical action authorizer: %v", err)
	}

	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the command mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatalf("build the existing PostgreSQL store: %v", err)
	}
	invoker := command.Invoker{
		World:               world,
		Executor:            command.PostgresDataExecutor{World: world, Store: store},
		Authorizer:          command.AllowListAuthorizer{operation.Capability},
		PersistenceObserver: command.PostgresPersistenceObserver{World: world, Store: store},
		DurableStore:        true,
	}

	type operationRequest struct {
		Operation       string             `json:"operation"`
		Key             map[string]string  `json:"key"`
		Inputs          map[string]string  `json:"inputs"`
		ExpectedVersion *string            `json:"expectedVersion,omitempty"`
		ExpectedState   map[string]*string `json:"expectedState,omitempty"`
	}
	type operationFailure struct {
		Code          string `json:"code"`
		Message       string `json:"message"`
		Kind          string `json:"kind"`
		Retryable     string `json:"retryable"`
		EffectUnknown bool   `json:"effectUnknown"`
	}
	type operationResponse struct {
		Result  *command.Result   `json:"result,omitempty"`
		Failure *operationFailure `json:"failure,omitempty"`
	}
	writeFailure := func(w http.ResponseWriter, err error) {
		t.Helper()
		var typed failure.Failure
		var conflict *saveunit.ExpectedStateConflict
		if errors.As(err, &conflict) {
			typed = conflict
		} else if found, ok := failure.AsFailure(err); ok {
			typed = found
		} else {
			http.Error(w, "command failed without a typed failure", http.StatusInternalServerError)
			return
		}
		status := http.StatusInternalServerError
		switch {
		case typed.FailureCode() == "SAVE_EXPECTED_STATE_CONFLICT" ||
			typed.FailureCode() == "COMMAND_RESOURCE_CONFLICT":
			status = http.StatusConflict
		case typed.Kind() == failure.BusinessRejection:
			status = http.StatusUnprocessableEntity
		case typed.HasEffectUnknown():
			status = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(operationResponse{Failure: &operationFailure{
			Code: typed.FailureCode(), Message: typed.FailureMessage(),
			Kind: string(typed.Kind()), Retryable: string(typed.Retryable()),
			EffectUnknown: typed.HasEffectUnknown(),
		}})
	}
	invoke := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		decoder.DisallowUnknownFields()
		var request operationRequest
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "invalid operation request: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			http.Error(w, "the operation request must contain one JSON document", http.StatusBadRequest)
			return
		}
		if request.Operation != string(operation.Pattern) {
			http.Error(w, "the operation id does not match the declared route", http.StatusBadRequest)
			return
		}
		if len(request.Key) != 1 {
			http.Error(w, "the request must state exactly the complete business key", http.StatusBadRequest)
			return
		}
		keyValue, ok := request.Key[string(keyAttribute)]
		if !ok || keyValue == "" {
			http.Error(w, "the request must state the complete business key "+string(keyAttribute), http.StatusBadRequest)
			return
		}
		inputs := map[string]string{keyParameter: keyValue}
		for name, value := range request.Inputs {
			if !nonKeyParameters[name] {
				http.Error(w, "undeclared operation input "+name, http.StatusBadRequest)
				return
			}
			inputs[name] = value
		}
		result, err := invoker.Invoke(r.Context(), command.Request{
			Application:     operation.Application,
			Pattern:         operation.Pattern,
			Capability:      operation.Capability,
			Inputs:          inputs,
			ExpectedVersion: request.ExpectedVersion,
			ExpectedState:   request.ExpectedState,
		})
		if err != nil {
			writeFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(operationResponse{Result: &result})
	})

	hostHandler, err := webcomposition.NewHost(webcomposition.Policy{
		Path: operation.Route, Method: http.MethodPost, ActionID: string(operation.Pattern),
		Providers: map[string]string{providerID: issuer},
	}, webcomposition.Dependencies{
		VerifySession: sessionVerifier.VerifySession,
		VerifyCSRF: func(r *http.Request, _ webcomposition.Principal) bool {
			return r.Header.Get("X-Synthetic-CSRF") == "matching"
		},
		Authorize: authorize,
		Invoke:    invoke,
		Audit:     func(webcomposition.AuditRecord) {},
	})
	if err != nil {
		t.Fatalf("compose the existing webcomposition.NewHost boundary: %v", err)
	}
	server := httptest.NewServer(hostHandler)
	t.Cleanup(server.Close)
	return server.URL, editorToken, viewerToken
}

type orderLineRow struct {
	ID, OrderID, LineNumber, ItemCode, Quantity, UnitPrice, ShippedOn, RowVersion string
}

func orderLineRows(t *testing.T, db *sql.DB) map[string]orderLineRow {
	t.Helper()
	rows, err := db.Query(`select order_line_id::text, order_id::text, line_number::text, item_code,
		quantity::text, unit_price::text, coalesce(shipped_on::text, ''), row_version::text
		from public.order_lines order by order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := map[string]orderLineRow{}
	for rows.Next() {
		var row orderLineRow
		if err := rows.Scan(&row.ID, &row.OrderID, &row.LineNumber, &row.ItemCode, &row.Quantity, &row.UnitPrice, &row.ShippedOn, &row.RowVersion); err != nil {
			t.Fatal(err)
		}
		result[row.ID] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func requireOnlyOrderLineChanged(t *testing.T, before, after map[string]orderLineRow, id, price, version string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("row count changed: before=%d after=%d", len(before), len(after))
	}
	wantChanged := before[id]
	wantChanged.UnitPrice = price
	wantChanged.RowVersion = version
	if after[id] != wantChanged {
		t.Fatalf("order line %s after=%+v want %+v", id, after[id], wantChanged)
	}
	for key, row := range before {
		if key == id {
			continue
		}
		if after[key] != row {
			t.Fatalf("an order line outside the requested key changed: %s before=%+v after=%+v", key, row, after[key])
		}
	}
}

func equalOrderLineRows(a, b map[string]orderLineRow) bool {
	if len(a) != len(b) {
		return false
	}
	for key, row := range a {
		if b[key] != row {
			return false
		}
	}
	return true
}

func identityRow(t *testing.T, url, key string) (string, string, bool) {
	t.Helper()
	body, status := getScreen(t, url)
	if status != http.StatusOK {
		t.Fatalf("the generated identity route answered %d: %s", status, body)
	}
	var document struct {
		Rows []struct {
			Key []struct {
				Attribute string  `json:"attribute"`
				Value     *string `json:"value"`
			} `json:"key"`
			Values []struct {
				Attribute string  `json:"attribute"`
				Value     *string `json:"value"`
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(body), &document); err != nil {
		t.Fatalf("decode the generated identity route: %v", err)
	}
	for _, row := range document.Rows {
		matches := false
		for _, field := range row.Key {
			if field.Attribute == "sales.order_line.order_line_id" && field.Value != nil && *field.Value == key {
				matches = true
			}
		}
		if !matches {
			continue
		}
		var version, price string
		for _, field := range row.Values {
			if field.Value == nil {
				continue
			}
			switch field.Attribute {
			case "sales.order_line.version":
				version = *field.Value
			case "sales.order_line.unit_price":
				price = *field.Value
			}
		}
		return version, price, true
	}
	return "", "", false
}

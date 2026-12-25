package remotesupply

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// TestSupplyInquiryAndBuyerPurchaseStaySeparateAgainstRealPostgres crosses
// separate supplier/consumer processes, the derived supplier API, the shipped
// external-call and view CLIs, the declared buyer Pattern, and a real local
// PostgreSQL write. Supplier POST acceptance and GET observation do not write
// the buyer relation. The buyer performs a distinct, explicitly mapped create.
// The GET response body is not in the OpenAPI contract; its interpretation is
// a buyer-side decision, not a fact derived from the 202 response.
func TestSupplyInquiryAndBuyerPurchaseStaySeparateAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_supply_buyer_e2e"
	dsn := os.Getenv("TEI_SUPPLY_BUYER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SUPPLY_BUYER_PG_DSN unset")
	}
	if os.Getenv("TEI_SUPPLY_BUYER_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify database unless TEI_SUPPLY_BUYER_PG_CONFIRM_ISOLATED=%s", databaseName)
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open disposable buyer DB: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}

	// Physical Expected is authored independently from the TEI mapping. Never
	// adopt a pre-existing table; cleanup drops only a table this invocation
	// created and marked.
	const tableMarker = "tei:reference-remote-supply-buyer-postgres-test"
	const tableMarkerQuery = `SELECT obj_description(c.oid, 'pg_class') FROM pg_class c
		JOIN pg_namespace n ON n.oid=c.relnamespace
		WHERE n.nspname='public' AND c.relname='supply_coverage_purchase_requests' AND c.relkind='r'`
	var priorMarker sql.NullString
	markerErr := db.QueryRowContext(ctx, tableMarkerQuery).Scan(&priorMarker)
	if markerErr != nil && !errors.Is(markerErr, sql.ErrNoRows) {
		t.Fatalf("inspect the buyer test relation before use: %v", markerErr)
	}
	if markerErr == nil {
		t.Fatalf("refusing to adopt existing public.supply_coverage_purchase_requests (marker=%q)", priorMarker.String)
	}
	tableCreated := false
	t.Cleanup(func() {
		if !tableCreated {
			return
		}
		var marker sql.NullString
		err := db.QueryRowContext(context.Background(), tableMarkerQuery).Scan(&marker)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			t.Errorf("inspect buyer fixture marker before cleanup: %v", err)
			return
		}
		if marker.String != tableMarker {
			t.Errorf("refusing to remove buyer table whose ownership marker changed: %q", marker.String)
			return
		}
		if _, err := db.ExecContext(context.Background(), `DROP TABLE public.supply_coverage_purchase_requests`); err != nil {
			t.Errorf("drop buyer-owned disposable fixture: %v", err)
		}
	})
	if _, err := db.ExecContext(ctx, `CREATE TABLE public.supply_coverage_purchase_requests (
		request_id text PRIMARY KEY,
		item_code text NOT NULL,
		unit text NOT NULL,
		requested_version text NOT NULL,
		quantity bigint NOT NULL CHECK (quantity > 0),
		sourced_from text NOT NULL
	)`); err != nil {
		t.Fatalf("create independently stated Expected table: %v", err)
	}
	tableCreated = true
	if _, err := db.ExecContext(ctx, `COMMENT ON TABLE public.supply_coverage_purchase_requests IS 'tei:reference-remote-supply-buyer-postgres-test'`); err != nil {
		t.Fatalf("mark the newly created test table: %v", err)
	}

	token := os.Getenv("TEI_SUPPLY_BUYER_FIXTURE_TOKEN")
	if token == "" {
		token = "fixture-token-local-only"
	}
	address, methods := startSupplyProcess(t, token, "")
	binary := buildCLIBinary(t)
	work := t.TempDir()
	document := filepath.Join(work, "supplier.openapi.json")
	if err := os.WriteFile(document, publishedDocumentFromDerivation(t, binary), 0o600); err != nil {
		t.Fatalf("write fresh derived supplier API document: %v", err)
	}
	binding := writeBinding(t, work, address)
	journal := filepath.Join(work, "supplier-attempts.jsonl")
	base := []string{"external-call", "-document", document, "-binding", binding,
		"-operation", "POST:/supply/answers", "-journal", journal, "-idempotency-key", "Q-PG-1"}
	send := append(append([]string(nil), base...), "-input", "inquiry_id=Q-PG-1", "-input", "item_code=A-100", "-input", "requested_quantity=4")
	env := []string{callerCredentialEnv + "=" + token}

	dryRun, code := runExternalCall(t, binary, env, append(append([]string(nil), send...), "-dry-run")...)
	if code != 0 || !dryRun.envelope.OK || dryRun.envelope.Result.Outcome != "not-sent" || dryRun.envelope.Result.ExternalEffect != "unknown" {
		t.Fatalf("dry-run did not remain local: code=%d result=%+v", code, dryRun.envelope.Result)
	}
	if got := buyerRequestCount(t, ctx, db); got != 0 {
		t.Fatalf("dry-run reached buyer relation: %d rows", got)
	}

	// A result inquiry for a key this receiver never received is not a send
	// outcome and is not a write. It is reported as lookup-not-found, and the
	// caller must not read that as "nothing was sent" or as "the buyer applied".
	t.Run("an inquiry for a never-sent key is neither a send nor a write", func(t *testing.T) {
		neverJournal := filepath.Join(work, "never-sent.jsonl")
		neverArgs := []string{"external-call", "-document", document, "-binding", binding,
			"-operation", "POST:/supply/answers", "-journal", neverJournal,
			"-idempotency-key", "Q-PG-NEVER", "-lookup"}
		run, code := runExternalCall(t, binary, env, neverArgs...)
		if code != 0 || !run.envelope.OK || run.envelope.Result.Outcome != "lookup-not-found" ||
			run.envelope.Result.ExternalEffect != "unknown" || run.envelope.Result.Lookup == nil ||
			run.envelope.Result.Lookup.Status != http.StatusNotFound {
			t.Fatalf("a never-sent key was not reported as lookup-not-found: code=%d result=%+v", code, run.envelope.Result)
		}
		assertSupplierMethods(t, methods, http.MethodGet)
		if got := buyerRequestCount(t, ctx, db); got != 0 {
			t.Fatalf("a never-sent lookup reached the buyer relation: %d rows", got)
		}
	})

	accepted, code := runExternalCall(t, binary, env, send...)
	if code != 0 || !accepted.envelope.OK || accepted.envelope.Result.Outcome != "accepted-pending" || accepted.envelope.Result.ExternalEffect != "unknown" || accepted.envelope.Result.Response == nil || accepted.envelope.Result.Response.Status != http.StatusAccepted {
		t.Fatalf("inquiry acceptance was misreported: code=%d result=%+v", code, accepted.envelope.Result)
	}
	if got := buyerRequestCount(t, ctx, db); got != 0 {
		t.Fatalf("supplier acceptance implicitly wrote buyer purchase: %d rows", got)
	}
	assertSupplierMethods(t, methods, http.MethodPost)

	lookupArgs := append(append([]string(nil), base...), "-lookup")
	observed, code := runExternalCall(t, binary, env, lookupArgs...)
	if code != 0 || !observed.envelope.OK || observed.envelope.Result.Outcome != "lookup-observed" || observed.envelope.Result.Lookup == nil || observed.envelope.Result.Lookup.Status != http.StatusOK || observed.envelope.Result.ExternalEffect != "unknown" {
		t.Fatalf("lookup observation was misreported: code=%d result=%+v", code, observed.envelope.Result)
	}
	assertSupplierMethods(t, methods, http.MethodGet)
	if got := buyerRequestCount(t, ctx, db); got != 0 {
		t.Fatalf("lookup observation implicitly wrote buyer purchase: %d rows", got)
	}

	// The public contract does not declare a response schema for GET. A
	// project-specific buyer mapping explicitly reads this fixture Host's own
	// vocabulary; it does not map quote_revision to the demanded product version.
	quoteBody := readSupplierAnswerBody(t, address, token, "Q-PG-1")
	assertSupplierMethods(t, methods, http.MethodGet)
	observedAt := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	agreed := quotationMapping{supplier: "process-supplier", item: "A-100", unit: "piece", version: "v2"}
	quote, ok := agreed.read(quoteBody, observedAt)
	if !ok || quote.Quantity != 2 || quote.SupplierName != "process-supplier" {
		t.Fatalf("explicit consumer mapping did not accept fixture quote: %+v ok=%v", quote, ok)
	}
	if err := quotationValidity(quote.ValidUntil.Format(time.DateOnly), observedAt); err != nil {
		t.Fatalf("consumer's explicit quote-validity check: %v", err)
	}

	// The consumer's own agreement chooses the unit and the requested version.
	// Reading the answer under that agreement does not verify them; the explicit
	// identity comparison does. An answer about another item, unit or version,
	// and an expired quotation, are refused instead of being read into the
	// purchase.
	t.Run("a quotation for another identity or period is refused", func(t *testing.T) {
		demand := demandIdentity{Item: "A-100", Unit: "piece", RequestedVersion: "v2"}
		if err := matchQuotationIdentity(demand, quotationIdentity{Item: quote.Item, Unit: quote.Unit, RequestedVersion: quote.Version}); err != nil {
			t.Fatalf("the agreed quotation was not matched: %v", err)
		}
		for _, tc := range []struct {
			name      string
			quotation quotationIdentity
		}{
			{"another item", quotationIdentity{Item: "B-200", Unit: "piece", RequestedVersion: "v2"}},
			{"another unit", quotationIdentity{Item: "A-100", Unit: "box", RequestedVersion: "v2"}},
			{"another requested version", quotationIdentity{Item: "A-100", Unit: "piece", RequestedVersion: "v3"}},
		} {
			if err := matchQuotationIdentity(demand, tc.quotation); err == nil {
				t.Fatalf("%s was accepted as this demand's quotation", tc.name)
			}
		}
		if err := quotationValidity(quote.ValidUntil.Format(time.DateOnly), quote.ValidUntil.AddDate(0, 0, 1)); err == nil {
			t.Fatal("an expired quotation was accepted")
		}
		if got := buyerRequestCount(t, ctx, db); got != 0 {
			t.Fatalf("a refused quotation reached the buyer relation: %d rows", got)
		}
	})

	shortage, err := Shortage(ShortageInput{Demand: intPtr(9), Stock: intPtr(3), Receipt: intPtr(2)})
	if err != nil || shortage != 4 {
		t.Fatalf("independent buyer shortage Expected=4; got %d err=%v", shortage, err)
	}
	remainder, err := OrderRemainder(&shortage, intPtr(quote.Quantity))
	if err != nil || remainder != 2 {
		t.Fatalf("independent buyer remainder Expected=2; got %d err=%v", remainder, err)
	}

	buyerRoot, err := filepath.Abs(filepath.Join("..", "..", "examples", "supply-coverage", "buyer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBuyerCreateOperation(t, binary, buyerRoot); err != nil {
		t.Fatal(err)
	}
	projection := runBuyerOperationAPI(t, binary, buyerRoot)
	if projection.Operation != "buyer_desk.create.purchase.purchase_request" ||
		projection.SchemaVersion != "tei.operations.operation-api/v0" ||
		projection.Effect != "read-only" || len(projection.Paths) != 0 ||
		!containsAll(projection.InputRequired, []string{"request_id", "item_code", "unit", "requested_version", "quantity", "sourced_from"}) {
		t.Fatalf("buyer API projection did not derive the declared request fields: %+v", projection)
	}
	// The rule this buyer applies below is not restated here: the same rule
	// identity the operation projection names is read from the Workspace.
	rule := buyerDeclaredRule(t, buyerRoot, "purchase.purchase_request.quantity_positive")
	if rule.Kind != semantic.ValidationPositive || rule.Attribute != "purchase.purchase_request.quantity" {
		t.Fatalf("buyer quantity rule=%+v, want a positive rule over the purchase quantity", rule)
	}
	if !containsAll(projection.QuantityChecks, []string{string(rule.ID)}) {
		t.Fatalf("buyer operation projection quantity checks=%v, want declared rule %s", projection.QuantityChecks, rule.ID)
	}

	runBuyer := func(requestID string, quantity int, extra ...string) (int, string, string) {
		t.Helper()
		args := []string{"view", "-workspace", buyerRoot, "-application", "buyer_desk", "-pattern", "buyer_desk.request_purchase",
			"-command", "purchase.purchase_request.request", "-input", "request_id=" + requestID,
			"-input", "item_code=A-100", "-input", "unit=piece", "-input", "requested_version=v2",
			"-input", fmt.Sprintf("quantity=%d", quantity), "-input", "sourced_from=process-supplier",
			"-execute", "-postgres-store", "-format", "json"}
		args = append(args, extra...)
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		cmd.Env = append(os.Environ(), "TEI_COMMAND_STORE_PG_DSN="+dsn)
		err := cmd.Run()
		code := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			} else {
				t.Fatalf("buyer's declared create invocation: %v", err)
			}
		}
		return code, stdout.String(), stderr.String()
	}
	// The buyer applies the rule its Workspace declares before it writes. The
	// shipped view command does not evaluate declared validations before
	// executing, so the consumer performs that check here instead of assuming
	// the write path did it.
	t.Run("a shortage of zero is not a purchase act", func(t *testing.T) {
		zeroShortage, err := Shortage(ShortageInput{Demand: intPtr(3), Stock: intPtr(2), Receipt: intPtr(1)})
		if err != nil || zeroShortage != 0 {
			t.Fatalf("independent buyer shortage Expected=0; got %d err=%v", zeroShortage, err)
		}
		zeroRemainder, err := OrderRemainder(&zeroShortage, intPtr(0))
		if err != nil || zeroRemainder != 0 {
			t.Fatalf("independent buyer remainder Expected=0; got %d err=%v", zeroRemainder, err)
		}
		if decision := decideQuantityRule(t, rule, intPtr(zeroRemainder)); decision.Result != validationeval.ResultNotSatisfied {
			t.Fatalf("declared rule %s did not refuse a zero purchase: %+v", rule.ID, decision)
		}
		if decision := decideQuantityRule(t, rule, nil); decision.Result != "" || decision.Undecided == nil ||
			decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
			t.Fatalf("declared rule %s answered an unread quantity as %+v, want undecided", rule.ID, decision)
		}
		if got := buyerRequestCount(t, ctx, db); got != 0 {
			t.Fatalf("a refused zero purchase reached the buyer relation: %d rows", got)
		}
	})
	if decision := decideQuantityRule(t, rule, intPtr(remainder)); decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("declared rule %s did not accept the composed quantity %d: %+v", rule.ID, remainder, decision)
	}
	if code, stdout, stderr := runBuyer("PR-Q-PG-1", int(remainder)); code != 0 || stderr != "" {
		t.Fatalf("buyer's declared create via shipped CLI: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// A second create under the same business key must not add a row or replace
	// the first one. The test states the refusal and the unchanged row; the
	// command boundary's own error code is recorded in the failure message
	// rather than declared here as business meaning.
	t.Run("the same business key is refused, not replaced", func(t *testing.T) {
		code, stdout, stderr := runBuyer("PR-Q-PG-1", int(remainder)+1)
		if code == 0 || stderr != "" {
			t.Fatalf("the same business key was accepted twice: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		var envelope struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("decode the duplicate refusal envelope: %v (%q)", err, stdout)
		}
		if envelope.OK {
			t.Fatalf("a refused duplicate reported ok: %q", stdout)
		}
		if got := readBuyerRequest(t, ctx, db, "PR-Q-PG-1"); got.Quantity != 2 {
			t.Fatalf("a refused duplicate changed the stored quantity to %d", got.Quantity)
		}
		if count := buyerRequestCount(t, ctx, db); count != 1 {
			t.Fatalf("a refused duplicate changed the row count to %d", count)
		}
	})

	// A caller the allow-list does not permit must be refused before the
	// declared effect reaches the database.
	t.Run("an operation outside the allow-list does not write", func(t *testing.T) {
		code, stdout, stderr := runBuyer("PR-Q-PG-DENIED", int(remainder)+1, "-allow-capability", "purchase.unrelated.operation")
		if code == 0 || stderr != "" {
			t.Fatalf("an unauthorized create ran: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		var envelope struct {
			OK    bool `json:"ok"`
			Error *struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("decode the authorization refusal envelope: %v (%q)", err, stdout)
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != "COMMAND_UNAUTHORIZED" {
			t.Fatalf("the refusal did not name an unauthorized command: %q", stdout)
		}
		if count := buyerRequestCount(t, ctx, db); count != 1 {
			t.Fatalf("an unauthorized create changed the row count to %d", count)
		}
	})

	// The physical Expected also refuses non-positive rows. This distinguishes
	// database constraint refusal from the separate semantic validation that is
	// currently read-only in the shipped view command.
	if _, err := db.ExecContext(ctx, `INSERT INTO public.supply_coverage_purchase_requests
		(request_id,item_code,unit,requested_version,quantity,sourced_from)
		VALUES ('PR-Q-PG-ZERO','A-100','piece','v2',0,'process-supplier')`); err == nil {
		t.Fatal("the independently expected positive-quantity constraint accepted zero")
	} else {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Fatalf("zero quantity refusal came from an unexpected DB error: %v", err)
		}
	}

	got := readBuyerRequest(t, ctx, db, "PR-Q-PG-1")
	want := buyerPurchase{RequestID: "PR-Q-PG-1", Item: "A-100", Unit: "piece", RequestedVersion: "v2", Quantity: 2, Supplier: "process-supplier"}
	if got != want {
		t.Fatalf("stored buyer request=%+v, want independent Expected %+v", got, want)
	}
	if count := buyerRequestCount(t, ctx, db); count != 1 {
		t.Fatalf("one explicit purchase should create one row, got %d", count)
	}
	// The explicit buyer-side operation is local; its commit uses the buyer
	// application's declared Postgres mapping, not the supplier connection.
}

type buyerPurchase struct {
	RequestID        string
	Item             string
	Unit             string
	RequestedVersion string
	Quantity         int64
	Supplier         string
}

func readSupplierAnswerBody(t *testing.T, baseURL, token, inquiryID string) map[string]any {
	t.Helper()
	u := baseURL + "/supply/answers/" + url.PathEscape(inquiryID)
	request, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("explicit consumer result inquiry: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("explicit consumer result inquiry status=%d", response.StatusCode)
	}
	var answer map[string]any
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer); err != nil {
		t.Fatalf("explicit consumer answer decode: %v", err)
	}
	return answer
}

type buyerAPIProjection struct {
	SchemaVersion string                     `json:"schemaVersion"`
	Effect        string                     `json:"effect"`
	Operation     string                     `json:"operation"`
	Paths         map[string]json.RawMessage `json:"paths"`
	Components    struct {
		Schemas map[string]struct {
			Required   []string `json:"required"`
			Properties map[string]struct {
				Checks []string `json:"x-tei-checks"`
			} `json:"properties"`
		} `json:"schemas"`
	} `json:"components"`
	InputRequired  []string `json:"-"`
	QuantityChecks []string `json:"-"`
}

func runBuyerOperationAPI(t *testing.T, binary, workspace string) buyerAPIProjection {
	t.Helper()
	cmd := exec.Command(binary, "operation-api", "-workspace", workspace,
		"-application", "buyer_desk", "-operation", "buyer_desk.create.purchase.purchase_request")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("derive buyer operation-api: %v stderr=%q", err, stderr.String())
	}
	var projection buyerAPIProjection
	if err := json.Unmarshal(stdout.Bytes(), &projection); err != nil {
		t.Fatalf("decode derived buyer operation-api: %v", err)
	}
	projection.InputRequired = projection.Components.Schemas["buyer_desk.create.purchase.purchase_requestInput"].Required
	projection.QuantityChecks = projection.Components.Schemas["buyer_desk.create.purchase.purchase_requestInput"].Properties["quantity"].Checks
	return projection
}

// buyerDeclaredRule reads one validation rule from the Workspace the buyer
// application is declared in. The rule's kind and attribute are read here rather
// than restated, so this test's expectation is the declaration itself.
func buyerDeclaredRule(t *testing.T, root, ruleID string) semantic.Validation {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the buyer workspace: %v", err)
	}
	var found []semantic.Validation
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			if string(rule.ID) == ruleID {
				found = append(found, rule)
			}
		}
	}
	if len(found) != 1 {
		t.Fatalf("the buyer workspace declares %d rules named %s, want exactly one", len(found), ruleID)
	}
	return found[0]
}

// quantityRuleSource reports the state of one purchase quantity to the
// evaluator. It answers for that attribute only: a rule that asks about another
// attribute is a reader error, not an undecided answer.
type quantityRuleSource struct {
	attribute core.CanonicalID
	state     validationeval.ValueState
	value     *big.Rat
}

func (s quantityRuleSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	if attribute != s.attribute {
		return validationeval.NumberReading{}, fmt.Errorf("the rule read %s, but the purchase quantity is %s", attribute, s.attribute)
	}
	return validationeval.NumberReading{State: s.state, Value: s.value}, nil
}

func (s quantityRuleSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, fmt.Errorf("rule reads relation %s/%s, which a purchase quantity does not have", relation, attribute)
}

// decideQuantityRule evaluates the declared rule for one stated quantity. A
// nil quantity is "not read", which the rule must answer as undecided rather
// than as zero.
func decideQuantityRule(t *testing.T, rule semantic.Validation, quantity *int) validationeval.Decision {
	t.Helper()
	source := quantityRuleSource{attribute: rule.Attribute, state: validationeval.ValueNotFetched}
	if quantity != nil {
		source.state = validationeval.ValuePresent
		source.value = new(big.Rat).SetInt64(int64(*quantity))
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{})
	if err != nil {
		t.Fatalf("evaluate the declared rule %s: %v", rule.ID, err)
	}
	return decision
}

func validateBuyerCreateOperation(t *testing.T, binary, workspace string) error {
	t.Helper()
	cmd := exec.Command(binary, "operations", "-workspace", workspace, "-application", "buyer_desk")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("buyer operation surface: %w stderr=%q", err, stderr.String())
	}
	var surface struct {
		Operations []struct {
			ID      string   `json:"id"`
			Effects []string `json:"effects"`
			Inputs  []string `json:"inputs"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &surface); err != nil {
		return err
	}
	wantInputs := []string{"purchase.purchase_request.request_id", "purchase.purchase_request.item_code", "purchase.purchase_request.unit", "purchase.purchase_request.requested_version", "purchase.purchase_request.quantity", "purchase.purchase_request.sourced_from"}
	for _, operation := range surface.Operations {
		if operation.ID == "buyer_desk.create.purchase.purchase_request" {
			if containsAll(operation.Inputs, wantInputs) && containsAll(operation.Effects, []string{"create:purchase.purchase_request"}) {
				return nil
			}
			return fmt.Errorf("derived buyer operation=%+v, not the declared PurchaseRequest", operation)
		}
	}
	return fmt.Errorf("derived buyer PurchaseRequest create operation is missing")
}

func containsAll(have, want []string) bool {
	set := map[string]bool{}
	for _, value := range have {
		set[value] = true
	}
	for _, value := range want {
		if !set[value] {
			return false
		}
	}
	return true
}

func buyerRequestCount(t *testing.T, ctx context.Context, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM public.supply_coverage_purchase_requests`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func readBuyerRequest(t *testing.T, ctx context.Context, db *sql.DB, requestID string) buyerPurchase {
	t.Helper()
	var got buyerPurchase
	if err := db.QueryRowContext(ctx, `SELECT request_id,item_code,unit,requested_version,quantity,sourced_from
		FROM public.supply_coverage_purchase_requests WHERE request_id=$1`, requestID).Scan(
		&got.RequestID, &got.Item, &got.Unit, &got.RequestedVersion, &got.Quantity, &got.Supplier); err != nil {
		t.Fatalf("independent purchase read: %v", err)
	}
	return got
}

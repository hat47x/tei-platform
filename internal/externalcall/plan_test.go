package externalcall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
)

func loadFixtureContract(t *testing.T) operations.ExternalContract {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "external-api", "order-api.json"))
	if err != nil {
		t.Fatalf("read the fixture document: %v", err)
	}
	contract, err := operations.ReadExternalContract(body)
	if err != nil {
		t.Fatalf("read the fixture contract: %v", err)
	}
	return contract
}

func loadFixtureBinding(t *testing.T) Binding {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "external-api", "binding.json"))
	if err != nil {
		t.Fatalf("read the fixture binding: %v", err)
	}
	binding, err := ReadBinding(body)
	if err != nil {
		t.Fatalf("read the fixture binding: %v", err)
	}
	return binding
}

func TestBuildPlanConvertsDeclaredTypesWithoutLosingDecimalDigits(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	plan, err := BuildPlan(contract, binding, "POST:/v1/orders",
		[]string{"customerId=C1", "quantity=3", "unitPrice=12.50", "currency=JPY"},
		nil, nil, nil, "K1")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if got := string(plan.Body); got != `{"currency":"JPY","customerId":"C1","quantity":3,"unitPrice":12.50}` {
		t.Fatalf("body = %s", got)
	}
	if plan.Conformance.Status != Conforms {
		t.Fatalf("request conformance = %s (%+v)", plan.Conformance.Status, plan.Conformance.Findings)
	}
	if plan.BodyDigest == "" {
		t.Fatal("the plan states no body digest")
	}
	wantHeaders := []string{"Accept", "Authorization", "Content-Type", "Idempotency-Key"}
	if strings.Join(plan.HeaderNames, ",") != strings.Join(wantHeaders, ",") {
		t.Fatalf("header names = %v, want %v", plan.HeaderNames, wantHeaders)
	}
	if plan.Idempotency.Key != "K1" || plan.Idempotency.Header != "Idempotency-Key" {
		t.Fatalf("idempotency = %+v", plan.Idempotency)
	}
	if plan.URL != "http://127.0.0.1:18080/v1/orders" {
		t.Fatalf("url = %s", plan.URL)
	}
}

func TestBuildPlanRefusesMissingRequiredField(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "currency=JPY"}, nil, nil, nil, "")
	if Code(err) != "REQUEST_FIELD_REQUIRED" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_REQUIRED", Code(err), err)
	}
}

func TestBuildPlanRefusesUnknownField(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=1", "currency=JPY", "discount=5"},
		nil, nil, nil, "")
	if Code(err) != "REQUEST_FIELD_UNKNOWN" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_UNKNOWN", Code(err), err)
	}
}

func TestBuildPlanRefusesInvalidDeclaredType(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=three", "unitPrice=1", "currency=JPY"},
		nil, nil, nil, "")
	if Code(err) != "REQUEST_FIELD_INVALID" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_INVALID", Code(err), err)
	}
}

func TestBuildPlanRefusesValueOutsideDeclaredEnum(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=1", "currency=EUR"},
		nil, nil, nil, "")
	if Code(err) != "REQUEST_FIELD_INVALID" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_INVALID", Code(err), err)
	}
}

func TestBuildPlanSubstitutesPathParameter(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	plan, err := BuildPlan(contract, binding, "GET:/v1/operations/{idempotencyKey}", nil,
		[]string{"idempotencyKey=a b"}, nil, nil, "K1")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.URL != "http://127.0.0.1:18080/v1/operations/a%20b" {
		t.Fatalf("url = %s", plan.URL)
	}
	if len(plan.Body) != 0 {
		t.Fatalf("a GET plan carries a body: %s", plan.Body)
	}
}

func TestBuildPlanRefusesMissingPathParameter(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	_, err := BuildPlan(contract, binding, "GET:/v1/operations/{idempotencyKey}", nil, nil, nil, nil, "")
	if Code(err) != "PATH_PARAMETER_MISSING" {
		t.Fatalf("error code = %q (%v), want PATH_PARAMETER_MISSING", Code(err), err)
	}
}

func TestBuildPlanUsesWholeRequestBodyAndChecksIt(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	body, _ := json.Marshal(map[string]any{
		"customerId": "C1",
		"quantity":   3,
		"unitPrice":  1.25,
		"currency":   "JPY",
	})
	plan, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil, body, "")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.Conformance.Status != Conforms {
		t.Fatalf("conformance = %s (%+v)", plan.Conformance.Status, plan.Conformance.Findings)
	}
}

func TestBindingRefusesCredentialSmugglingAndUntransmittedKeys(t *testing.T) {
	binding := loadFixtureBinding(t)
	binding.BaseURL = "http://user:password@127.0.0.1:1"
	if err := binding.Validate(); err == nil {
		t.Fatal("a base URL with userinfo was accepted")
	}

	binding = loadFixtureBinding(t)
	binding.Credential = &Credential{Scheme: "api-key-header", Env: "TOKEN", Header: "Idempotency-Key"}
	if err := binding.Validate(); err == nil {
		t.Fatal("a credential header colliding with the idempotency header was accepted")
	}

	binding = loadFixtureBinding(t)
	binding.Lookup = &LookupBinding{Method: "GET", Path: "/v1/operations"}
	binding.Idempotency = nil
	if err := binding.Validate(); err == nil {
		t.Fatal("a lookup path with no key placeholder and no idempotency header was accepted")
	}

	binding = loadFixtureBinding(t)
	binding.DefaultHeaders = map[string]string{"Authorization": "Bearer smuggled"}
	if err := binding.Validate(); err == nil {
		t.Fatal("a default header that sets Authorization was accepted")
	}
}

func TestBuildPlanRefusesAKeyTheBindingCannotTransmit(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	binding.Idempotency = nil
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=1", "currency=JPY"}, nil, nil, nil, "K1")
	if Code(err) != "IDEMPOTENCY_KEY_WITHOUT_TRANSMISSION" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestBuildPlanRefusesWholeBodyMissingRequiredField(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	body, _ := json.Marshal(map[string]any{"customerId": "C1", "quantity": 3, "currency": "JPY"})
	_, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil, body, "")
	if Code(err) != "REQUEST_FIELD_REQUIRED" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_REQUIRED", Code(err), err)
	}
}

func TestBuildPlanRefusesWholeBodyUnknownField(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	body, _ := json.Marshal(map[string]any{
		"customerId": "C1", "quantity": 3, "unitPrice": 1, "currency": "JPY", "discount": 5,
	})
	_, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil, body, "")
	if Code(err) != "REQUEST_FIELD_UNKNOWN" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_UNKNOWN", Code(err), err)
	}
}

func TestBuildPlanRefusesWholeBodyWrongDeclaredType(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	body := []byte(`{"customerId":"C1","quantity":"three","unitPrice":1,"currency":"JPY"}`)
	_, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil, body, "")
	if Code(err) != "REQUEST_FIELD_INVALID" {
		t.Fatalf("error code = %q (%v), want REQUEST_FIELD_INVALID", Code(err), err)
	}
}

//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/saveunit"
	webcomposition "tei/reference/web-composition/go-host"
)

// A byte-for-byte journal copy, even under the same login and alias, must
// never certify a different database or a later use of the same business key.
func TestDeclaredReceiptOwnerBindsOriginalAttempt(t *testing.T) {
	cfg := declaredUpdateStartupConfig{
		Writer: "dev/sales/order_line", WriterDatabase: "sales", WriterSystemID: "42",
		OperationID: "update_price", ScopeOrderID: "1001", ActionID: "edit",
	}
	principal := webcomposition.Principal{Issuer: "test", Subject: "user"}
	req := command.Request{Application: "order_entry", Pattern: "edit", Capability: "update",
		Inputs: map[string]string{"line": "3", "price": "35", "expected:price": "25", "expected_version": "2"}}
	owner := func() string { return declaredReceiptOwner(cfg, principal, "linked", "attempt", "rev1", req) }
	original := owner()
	for label, field := range map[string]*string{
		"database": &cfg.WriterDatabase, "cluster": &cfg.WriterSystemID, "writer": &cfg.Writer,
		"scope": &cfg.ScopeOrderID, "action": &cfg.ActionID, "operation": &cfg.OperationID,
		"issuer": &principal.Issuer, "subject": &principal.Subject,
	} {
		saved := *field
		*field += "2"
		if owner() == original {
			t.Errorf("%s change ignored", label)
		}
		*field = saved
	}
	for field, value := range req.Inputs {
		req.Inputs[field] = value + "1"
		if owner() == original {
			t.Errorf("input %s ignored", field)
		}
		req.Inputs[field] = value
	}
	// What a caller states as a precondition must be bound. A field added to
	// Request later fails here until it is bound or named as Host-made below.
	hostMade := map[string]bool{
		"ExpectedState":   true, // stored values the Host reads for transition guards
		"ExpectedVersion": true, // this route carries the version in Inputs
		"Rows":            true, // this route accepts no detail rows
		"Inputs":          true, // each entry is checked above
	}
	fields := reflect.ValueOf(&req).Elem()
	for i := range fields.NumField() {
		name, field := fields.Type().Field(i).Name, fields.Field(i)
		if hostMade[name] {
			continue
		}
		if field.Kind() != reflect.String {
			t.Errorf("Request.%s is neither bound to the receipt nor named as Host-made", name)
			continue
		}
		saved := field.String()
		field.SetString(saved + "2")
		if owner() == original {
			t.Errorf("Request.%s ignored", name)
		}
		field.SetString(saved)
	}
	if owner() != original {
		t.Fatal("same attempt did not reproduce its identity")
	}
	for _, parts := range [][3]string{{"other", "attempt", "rev1"}, {"linked", "next", "rev1"}, {"linked", "attempt", "rev2"}} {
		if declaredReceiptOwner(cfg, principal, parts[0], parts[1], parts[2], req) == original {
			t.Errorf("ignored subject, attempt or revision change: %v", parts)
		}
	}
}

func TestDeclaredAttemptModeChecksBothPathAndMarker(t *testing.T) {
	for _, c := range []struct {
		path          string
		markers       []string
		lookup, valid bool
	}{
		{"/change", nil, false, true},
		{"/change", []string{"1"}, false, false},
		{"/change", []string{""}, false, false},
		{"/change/result", nil, true, false},
		{"/change/result", []string{"1"}, true, true},
		{"/change/result", []string{"1", "1"}, true, false},
		{"/change/result", []string{"0"}, true, false},
		{"/change%2Fresult", []string{"1"}, false, false},
	} {
		r := httptest.NewRequest("POST", c.path, nil)
		for _, value := range c.markers {
			r.Header.Add("X-Tei-Lookup", value)
		}
		if lookup, valid := declaredAttemptMode(r, "/change"); lookup != c.lookup || valid != c.valid {
			t.Errorf("%+v: lookup=%t valid=%t", c, lookup, valid)
		}
	}
}

// The owner is compared for a lookup, so what the wire states must reach it.
// The bound call must also keep the Executor it came with: what one request puts
// on it (its scope, its permission check inside the save) is lost with another.
func TestBindingAnAttemptKeepsTheCallAndEveryPrecondition(t *testing.T) {
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	update := operations.DeclaredUpdate{
		Application: "app", Pattern: "edit", Capability: "update", Route: "/change", Key: []string{"id", "part"},
		Mutable: map[string]string{"price": "price"}, Versioned: true, DetailRelation: "lines",
	}
	bind := func(change map[string]any) (owner string, status int, code string) {
		body := map[string]any{
			operations.DeclaredUpdateWorkspaceRevisionField: "rev", "id": "1", "part": "2", "price": "35",
			operations.DeclaredUpdateExpectedField:        map[string]string{"price": "25"},
			operations.DeclaredUpdateExpectedVersionField: "2", operations.DeclaredUpdateDetailDigestField: digest("a"),
		}
		for name, value := range change {
			body[name] = value
			if value == nil {
				delete(body, name)
			}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		call := command.Invoker{Executor: command.PostgresDataExecutor{
			Store:       &saveunit.PostgresStore{},
			ScopeValues: map[core.CanonicalID]string{"order": "1001"},
		}}
		host, err := webcomposition.NewHost(webcomposition.Policy{
			Path: "/change", Method: http.MethodPost, ActionID: "edit", Providers: map[string]string{"p": "issuer"},
		}, webcomposition.Dependencies{
			VerifySession: func(*http.Request) (webcomposition.Principal, error) {
				return webcomposition.Principal{ProviderID: "p", Issuer: "issuer", Subject: "user", PrincipalID: "p:user"}, nil
			},
			VerifyCSRF: func(*http.Request, webcomposition.Principal) bool { return true },
			Authorize:  func(context.Context, webcomposition.Principal, string) (bool, error) { return true, nil },
			Audit:      func(webcomposition.AuditRecord) {},
			Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				bound, ok := bindDeclaredAttempt(w, r, false, declaredUpdateStartupConfig{Writer: "w"}, update, "rev", "subject", call)
				if !ok {
					return
				}
				executor := bound.Executor.(command.PostgresDataExecutor)
				if executor.ScopeValues["order"] != "1001" {
					t.Error("the attempt was bound to another Executor")
				}
				owner = reflect.ValueOf(executor.Store).Elem().FieldByName("attempt").Elem().FieldByName("owner").String()
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/change", strings.NewReader(string(raw)))
		r.Header.Set("X-Tei-Attempt", strings.Repeat("a", 32))
		w := httptest.NewRecorder()
		host.ServeHTTP(w, r)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(w.Body.Bytes(), &answer)
		return owner, w.Code, answer.Code
	}
	original, status, code := bind(nil)
	if original == "" {
		t.Fatalf("the attempt was not bound: %d %s", status, code)
	}
	if again, _, _ := bind(nil); again != original {
		t.Fatal("the same request did not reproduce its owner")
	}
	for name, value := range map[string]any{
		"id": "9", "part": "9", "price": "36",
		operations.DeclaredUpdateExpectedField:        map[string]string{"price": "26"},
		operations.DeclaredUpdateExpectedVersionField: "3",
		operations.DeclaredUpdateDetailDigestField:    digest("b"),
	} {
		if owner, status, code := bind(map[string]any{name: value}); owner == "" || owner == original {
			t.Errorf("another %s: owner %q, %d %s", name, owner, status, code)
		}
	}
	for _, value := range []any{nil, "", "sha256:short"} {
		owner, status, code := bind(map[string]any{operations.DeclaredUpdateDetailDigestField: value})
		if owner != "" || status != http.StatusUnprocessableEntity || code != "PRECONDITION_REQUIRED" {
			t.Errorf("detail_digest %v: owner %q, %d %s", value, owner, status, code)
		}
	}
}

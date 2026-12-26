//go:build !tei_order_only && !tei_repair_only

package main

import (
	"net/http/httptest"
	"testing"

	"tei/internal/command"
	"tei/internal/operations"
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

func TestResumeRequiresExplicitWriterAndAttempt(t *testing.T) {
	h := httptest.NewRequest("POST", "/change", nil).Header
	if !validResumeMode(h, false, "") {
		t.Fatal("legacy writer was changed")
	}
	h.Set("X-Tei-Resume-Required", "1")
	if validResumeMode(h, false, "writer") {
		t.Fatal("no attempt")
	}
	h.Set("X-Tei-Attempt", "0123456789abcdef0123456789abcdef")
	if !validResumeMode(h, false, "writer") || validResumeMode(h, true, "writer") || validResumeMode(h, false, "") {
		t.Fatal("only a bound save can opt in")
	}
	h.Add("X-Tei-Resume-Required", "1")
	if validResumeMode(h, false, "writer") {
		t.Fatal("ambiguous opt-in")
	}
}

func TestDeclaredResumeChecksOwnerBeforeScope(t *testing.T) {
	cfg := declaredUpdateStartupConfig{Writer: "primary", WriterDatabase: "sales"}
	principal := webcomposition.Principal{Subject: "user"}
	update := operations.DeclaredUpdate{Application: "order_entry", Pattern: "edit", Capability: "update", Key: []string{"id"}, Mutable: map[string]string{"price": "line.price"}, Versioned: true}
	req := command.Request{Application: "order_entry", Pattern: "edit", Capability: "update", Inputs: map[string]string{"id": "3", "price": "35", "expected:line.price": "25", "expected_version": "2"}}
	owner := declaredReceiptOwner(cfg, principal, "linked", "attempt", "rev1", req)
	material := []byte(`{"id":"3","price":"35","expected":{"price":"25"},"expectedVersion":"2","workspaceRevision":"rev1"}`)
	valid := func() bool {
		return matchesDeclaredMaterial(material, owner, cfg, principal, "linked", "attempt", "rev1", update)
	}
	if !valid() {
		t.Fatal("a matching receipt did not restore the original request")
	}
	cfg.WriterDatabase = "other"
	if valid() {
		t.Fatal("accepted a copy on another database")
	}
	cfg.WriterDatabase = "sales"
	principal.Subject = "stranger"
	if valid() {
		t.Fatal("accepted a different principal")
	}
	principal.Subject = "user"
	material = []byte(`{"id":"3","price":"36","expected":{"price":"25"},"expectedVersion":"2","workspaceRevision":"rev1"}`)
	if valid() {
		t.Fatal("accepted changed input")
	}
}

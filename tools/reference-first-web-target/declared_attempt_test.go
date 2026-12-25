//go:build !tei_order_only && !tei_repair_only

package main

import (
	"net/http/httptest"
	"testing"

	"tei/internal/command"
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

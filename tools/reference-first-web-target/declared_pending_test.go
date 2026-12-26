//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/operations"
	webcomposition "tei/reference/web-composition/go-host"
)

func TestPendingAttemptRequiresBoundSave(t *testing.T) {
	h := make(http.Header)
	h.Set("X-Tei-Attempt", "0123456789abcdef0123456789abcdef")
	for _, version := range []string{"1", "2", "3", ""} {
		h.Set("X-Tei-Resume-Required", version)
		if validResumeMode(h, false, "writer") != (version == "1" || version == "2") || validResumeMode(h, true, "writer") || validResumeMode(h, false, "") {
			t.Errorf("wrong handling of version %q", version)
		}
	}
}

func TestDeclaredPendingOwnerSeparatesDeploymentAndPrincipal(t *testing.T) {
	cfg := declaredUpdateStartupConfig{Writer: "dev/sales/lines", WriterDatabase: "sales", WriterSystemID: "42", ActionID: "edit", ScopeOrderID: "1001", OperationID: "set_price"}
	principal := webcomposition.Principal{Subject: "user", Issuer: "issuer"}
	update := operations.DeclaredUpdate{Application: "order_entry", Pattern: "edit", Capability: "update"}
	revision, subject := "v1", "linked"
	owner := func() string { return declaredPendingOwner(cfg, principal, subject, revision, update) }
	original := owner()
	for _, field := range []*string{&cfg.Writer, &cfg.WriterDatabase, &cfg.WriterSystemID, &cfg.ActionID, &cfg.ScopeOrderID, &cfg.OperationID,
		&principal.Subject, &principal.Issuer, &subject, &revision, &update.Application, &update.Pattern, &update.Capability} {
		saved := *field
		*field += "2"
		if owner() == original {
			t.Errorf("index ignored change to %q", saved)
		}
		*field = saved
	}
	if owner() != original {
		t.Error("relogin as same subject did not reconstruct index")
	}
}

func TestPendingCandidateRequiresConfirmedResume(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	r := httptest.NewRequest("POST", "/change/result", nil)
	r.Header.Set("X-Tei-Lookup", "1")
	r.Header.Set("X-Tei-Writer", "dev/sales/lines")
	for _, c := range []struct {
		status        int
		code, echo    string
		include, fail bool
	}{
		{200, "LOOKUP_CONFIRMED", id, true, false},
		{200, "LOOKUP_CONFIRMED", "other", false, false},
		{200, "", id, false, false},
		{403, "TARGET_OUT_OF_SCOPE", id, false, false},
		{409, "LOOKUP_NOT_RECORDED", id, false, false},
		{503, "LOOKUP_UNAVAILABLE", id, false, true},
	} {
		handler := http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			var body map[string]any
			if q.Method != "POST" || q.URL.Path != "/change/result" || q.Header.Get("X-Tei-Attempt") != id || q.Header.Get("X-Tei-Lookup") != "1" ||
				q.Header.Get("X-Tei-Writer") != "dev/sales/lines" || json.NewDecoder(q.Body).Decode(&body) != nil || len(body) != 2 || body["resume"] != true || body["workspaceRevision"] != "v1" {
				t.Fatal("candidate lookup must use the same protected route and only the resume envelope")
			}
			w.Header().Set("X-Tei-Attempt", c.echo)
			if c.status != http.StatusOK {
				w.WriteHeader(c.status)
			}
			_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "applied", Code: c.code})
		})
		include, err := verifyPendingAttempt(r, handler, "v1", id)
		if include != c.include || (err != nil) != c.fail {
			t.Errorf("case %+v: include=%t err=%v", c, include, err)
		}
	}
	if r.Header.Get("X-Tei-Attempt") != "" {
		t.Fatal("mutated original request")
	}
	if ok, err := verifyPendingAttempt(r, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Fatal("untrusted candidate reached lookup") }), "v1", ""); ok || err != nil {
		t.Fatal("invalid candidate")
	}
}

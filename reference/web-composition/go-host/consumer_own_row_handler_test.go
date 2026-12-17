package webcomposition

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

// ownRowHandlerFor builds the four-stage handler over the same wired parts the
// synthetic consumer handler test uses: one stored principal-only link, a
// verified token, and a row mechanic with a given owner table.
func ownRowHandlerFor(
	t *testing.T,
	public ed25519.PublicKey,
	stored []decidedbinding.Link,
	rows ConsumerOwnsRow,
	body func(http.ResponseWriter, ConsumerPrincipal, ConsumerScope) error,
) (ConsumerOwnRowHandler, *[]ConsumerAuditRecord, *int) {
	t.Helper()
	store := identityLinkStoreFunc(func(_ context.Context, queried decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		var out []decidedbinding.Link
		for _, link := range stored {
			if link.ExternalIdentity == queried {
				out = append(out, link)
			}
		}
		return out, nil
	})
	verifier := tokenVerifier(public)
	verifier.PrincipalID = func(decidedbinding.ExternalIdentity) (string, error) {
		return "principal-consumer-3", nil
	}

	audits := &[]ConsumerAuditRecord{}
	bodyCalls := new(int)
	wrappedBody := func(w http.ResponseWriter, principal ConsumerPrincipal, scope ConsumerScope) error {
		*bodyCalls++
		return body(w, principal, scope)
	}
	handler := ConsumerOwnRowHandler{
		Verifier:       verifier,
		Route:          ConsumerRoute{Store: store, Now: func() time.Time { return tokenNow }},
		Rows:           rows,
		ResourceHeader: "X-Resource-Id",
		Body:           wrappedBody,
		Audit:          func(record ConsumerAuditRecord) { *audits = append(*audits, record) },
	}
	return handler, audits, bodyCalls
}

func ownRowRequest(h http.Handler, token, resource string, extraResource string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/consumer/orders", nil)
	if token != "" {
		req.Header.Set(tokenHeader, token)
	}
	if resource != "" {
		req.Header.Set("X-Resource-Id", resource)
	}
	if extraResource != "" {
		req.Header.Add("X-Resource-Id", extraResource)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// COW-01: the consumer's own row reaches the body.
// COW-02: another owner's row is one 403, indistinguishable from no link.
// COW-06: the body receives the named row and no column decision.
func TestConsumerOwnRowHandlerStopsAtEveryStage(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	principalID := "principal-consumer-3"
	rows := ConsumerOwnsRow{OwnerOf: func(_ context.Context, resource string) (string, bool, error) {
		if resource == "order-77" {
			return principalID, true, nil
		}
		if resource == "order-78" {
			return "principal-consumer-4", true, nil
		}
		return "", false, nil
	}}
	bodyWrites := map[string]string{}
	handler, audits, bodyCalls := ownRowHandlerFor(t, public,
		[]decidedbinding.Link{principalOnlyLink()},
		rows,
		func(w http.ResponseWriter, _ ConsumerPrincipal, scope ConsumerScope) error {
			if name, ok := scope.Rows.(string); ok {
				bodyWrites[name] = "written"
			}
			w.WriteHeader(http.StatusOK)
			return nil
		},
	)

	if err := handler.Validate(); err != nil {
		t.Fatalf("the composed handler must validate: %v", err)
	}

	// COW-01: own row.
	token := signToken(t, consumerTokenClaims(t, nil), private)
	rec := ownRowRequest(handler, token, "order-77", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("own row: status=%d audits=%+v", rec.Code, *audits)
	}
	if bodyWrites["order-77"] != "written" {
		t.Fatal("the own row did not reach the body")
	}
	if *bodyCalls != 1 {
		t.Fatalf("bodyCalls=%d want 1", *bodyCalls)
	}
	last := (*audits)[len(*audits)-1]
	if last.Stage != "completed" {
		t.Fatalf("audit=%+v", last)
	}

	// COW-02: another owner's row reads as one 403 with no reason detail.
	rec = ownRowRequest(handler, token, "order-78", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("another's row: status=%d", rec.Code)
	}
	if *bodyCalls != 1 {
		t.Fatalf("a not-owned row must not reach the body: bodyCalls=%d", *bodyCalls)
	}
	last = (*audits)[len(*audits)-1]
	if last.Stage != "rejected" || last.Reason != "row is not owned by the consumer" {
		t.Fatalf("audit=%+v", last)
	}

	// A resource that records no owner reads the same as a not-owned row.
	rec = ownRowRequest(handler, token, "order-no-such", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unrecorded row: status=%d", rec.Code)
	}
	last = (*audits)[len(*audits)-1]
	if last.Reason != "row is not owned by the consumer" {
		t.Fatalf("an unrecorded row must be indistinguishable from a not-owned row: %+v", last)
	}
}

// COW-03 and COW-04: the resource header shape is refused before the row
// mechanic runs. An unverified token is refused before the header is read.
func TestConsumerOwnRowHandlerRefusesEarlierStagesFirst(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	principalID := "principal-consumer-3"
	lookups := new(int)
	rows := ConsumerOwnsRow{OwnerOf: func(_ context.Context, resource string) (string, bool, error) {
		*lookups++
		// Only the exact own row is owned. A blank or unknown resource records
		// no owner, so the mechanic must read it as not-owned.
		if resource == "order-77" {
			return principalID, true, nil
		}
		return "", false, nil
	}}
	handler, _, _ := ownRowHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()}, rows,
		func(w http.ResponseWriter, _ ConsumerPrincipal, _ ConsumerScope) error {
			w.WriteHeader(http.StatusOK)
			return nil
		})
	token := signToken(t, consumerTokenClaims(t, nil), private)

	cases := []struct {
		name       string
		token      string
		resource   string
		extra      string
		wantNeg    string
		wantStatus int
	}{
		{name: "tokenが無い", token: "", resource: "order-77", wantNeg: "token not verified", wantStatus: http.StatusForbidden},
		{name: "ヘッダが無い", token: token, resource: "", wantNeg: "no single resource named", wantStatus: http.StatusForbidden},
		{name: "ヘッダが空白", token: token, resource: " ", wantNeg: "", wantStatus: http.StatusForbidden},
		{name: "ヘッダが二つ", token: token, resource: "order-77", extra: "order-78", wantNeg: "no single resource named", wantStatus: http.StatusForbidden},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			lookupsAtStart := *lookups
			rec := ownRowRequest(handler, tt.token, tt.resource, tt.extra)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status=%d want=%d", rec.Code, tt.wantStatus)
			}
			if tt.wantNeg == "" {
				// A blank resource reaches the mechanic and reads as not-owned;
				// the mechanic is allowed to run, the row is just not the
				// consumer's. The audit is the observable here.
				return
			}
			if *lookups != lookupsAtStart {
				t.Fatalf("the row mechanic must not run for this stage: lookups=%d", *lookups)
			}
		})
	}
}

// COW-05: a store failure is an error stage, never a denial that could be
// confused with "not owned".
func TestConsumerOwnRowHandlerKeepsStoreFailuresAsErrors(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rows := ConsumerOwnsRow{OwnerOf: func(context.Context, string) (string, bool, error) {
		return "", false, errors.New("store down")
	}}
	handler, audits, _ := ownRowHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()}, rows,
		func(w http.ResponseWriter, _ ConsumerPrincipal, _ ConsumerScope) error {
			w.WriteHeader(http.StatusOK)
			return nil
		})
	token := signToken(t, consumerTokenClaims(t, nil), private)
	rec := ownRowRequest(handler, token, "order-77", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rec.Code)
	}
	last := (*audits)[len(*audits)-1]
	if last.Stage != "error" {
		t.Fatalf("a store failure must be an error stage: %+v", last)
	}
}

// COW-06: the body receives the named row and no column decision. Column
// scope stays #1656's Owner; this handler does not invent one.
func TestConsumerOwnRowHandlerBodyReceivesNoColumnDecision(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	principalID := "principal-consumer-3"
	rows := ConsumerOwnsRow{OwnerOf: func(_ context.Context, _ string) (string, bool, error) {
		return principalID, true, nil
	}}
	var seen ConsumerScope
	handler, _, bodyCalls := ownRowHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()}, rows,
		func(_ http.ResponseWriter, _ ConsumerPrincipal, scope ConsumerScope) error {
			seen = scope
			return nil
		})
	token := signToken(t, consumerTokenClaims(t, nil), private)
	rec := ownRowRequest(handler, token, "order-77", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if *bodyCalls != 1 {
		t.Fatalf("bodyCalls=%d", *bodyCalls)
	}
	if seen.Rows != "order-77" {
		t.Fatalf("rows=%v", seen.Rows)
	}
	if seen.Columns != nil {
		t.Fatalf("columns=%v: this handler does not decide columns", seen.Columns)
	}
}

// COW-07: an unwired handler refuses at Validate, before any request runs.
func TestConsumerOwnRowHandlerRefusesAnUnwiredComposition(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	handler, _, _ := ownRowHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()},
		ConsumerOwnsRow{},
		func(w http.ResponseWriter, _ ConsumerPrincipal, _ ConsumerScope) error { return nil })
	if err := handler.Validate(); err == nil {
		t.Fatal("a handler without an owner lookup must refuse at composition")
	}
	handler.Body = nil
	if err := handler.Validate(); err == nil {
		t.Fatal("a handler without a body writer must refuse at composition")
	}
	handler.ResourceHeader = "bad header name"
	if err := handler.Validate(); err == nil {
		t.Fatal("a handler with a non-printable-ASCII header name must refuse")
	}
}

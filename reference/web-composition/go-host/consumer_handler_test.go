package webcomposition

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

// consumerTestIdentity is the consumer the token will describe.
var consumerTestSubject = "oidc-consumer-3"

func consumerTokenClaims(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	claims := map[string]any{
		"iss": tokenIssuer,
		"sub": consumerTestSubject,
		"aud": tokenClientID,
		"exp": tokenNow.Add(time.Hour).Unix(),
		"iat": tokenNow.Add(-time.Minute).Unix(),
	}
	if mutate != nil {
		mutate(claims)
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// consumerHandlerFor builds a wired B2C handler over one stored link.
func consumerHandlerFor(
	t *testing.T,
	public ed25519.PublicKey,
	stored []decidedbinding.Link,
) (ConsumerHandler, *[]ConsumerAuditRecord, *int) {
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
	clock := func() time.Time { return tokenNow }
	verifier := tokenVerifier(public)
	verifier.PrincipalID = func(decidedbinding.ExternalIdentity) (string, error) {
		return "principal-consumer-3", nil
	}

	audits := &[]ConsumerAuditRecord{}
	bodyCalls := new(int)
	handler := ConsumerHandler{
		Verifier: verifier,
		Route:    ConsumerRoute{Store: store, Now: clock},
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			return ConsumerScope{Rows: "own-orders", Columns: "public-only"}, nil
		},
		Body: func(w http.ResponseWriter, principal ConsumerPrincipal, scope ConsumerScope) error {
			*bodyCalls++
			if scope.Rows != "own-orders" {
				t.Fatalf("body received scope %+v", scope)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"rows":"own-orders"}`))
			return nil
		},
		Audit: func(record ConsumerAuditRecord) { *audits = append(*audits, record) },
	}
	return handler, audits, bodyCalls
}

func principalOnlyLink() decidedbinding.Link {
	return decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{
			ProviderID: tokenProvider,
			Issuer:     tokenIssuer,
			Subject:    consumerTestSubject,
		},
		PrincipalID: "principal-consumer-3",
		Scope:       decidedbinding.ScopePrincipalOnly,
	}
}

func consumerRequestWith(token string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/consumer/orders", nil)
	if token != "" {
		request.Header.Set(tokenHeader, token)
	}
	return request
}

// The whole B2C chain: a verified token, a principal-only link and an Owner
// scope produce one allowed read, and the body sees the Owner's scope.
func TestConsumerHandlerRunsTheWholeChain(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	handler, audits, bodyCalls := consumerHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()})
	if err := handler.Validate(); err != nil {
		t.Fatalf("a fully wired handler must validate: %v", err)
	}

	token := signToken(t, consumerTokenClaims(t, nil), private)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, consumerRequestWith(token))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", recorder.Code)
	}
	if *bodyCalls != 1 {
		t.Fatalf("bodyCalls=%d want 1", *bodyCalls)
	}
	if len(*audits) != 1 || (*audits)[0].Stage != "completed" {
		t.Fatalf("audits=%+v", *audits)
	}
	// The response must not echo the token.
	if strings.Contains(recorder.Body.String(), token) {
		t.Fatal("the response echoed the token")
	}
}

// A badly signed token never reaches the link store or the Owner. This is the
// chain's whole point: the order cannot be inverted.
func TestConsumerHandlerStopsAtAnUnverifiedToken(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, attacker, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	storeRead := 0
	ownerCalled := 0
	base, _, bodyCalls := consumerHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()})
	// Wrap the store and the Owner so the test can prove neither ran.
	wrapped := base
	wrapped.Route.Store = identityLinkStoreFunc(func(ctx context.Context, q decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		storeRead++
		return base.Route.Store.FindByExternalIdentity(ctx, q)
	})
	wrapped.OwnerScope = func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
		ownerCalled++
		return ConsumerScope{}, nil
	}

	recorder := httptest.NewRecorder()
	wrapped.ServeHTTP(recorder, consumerRequestWith(signToken(t, consumerTokenClaims(t, nil), attacker)))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", recorder.Code)
	}
	if storeRead != 0 {
		t.Fatalf("the link store was read for an unverified token: %d", storeRead)
	}
	if ownerCalled != 0 {
		t.Fatalf("the Owner was consulted for an unverified token: %d", ownerCalled)
	}
	if *bodyCalls != 0 {
		t.Fatalf("the body ran for an unverified token: %d", *bodyCalls)
	}
}

// A business-subject identity is refused by the consumer chain. It must not be
// served as a consumer, and it must not reach the Owner.
func TestConsumerHandlerRefusesABusinessSubjectIdentity(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	business := decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{
			ProviderID: tokenProvider,
			Issuer:     tokenIssuer,
			Subject:    consumerTestSubject,
		},
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
	}
	handler, audits, bodyCalls := consumerHandlerFor(t, public, []decidedbinding.Link{business})
	ownerCalled := 0
	handler.OwnerScope = func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
		ownerCalled++
		return ConsumerScope{}, nil
	}

	token := signToken(t, consumerTokenClaims(t, nil), private)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, consumerRequestWith(token))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", recorder.Code)
	}
	if ownerCalled != 0 {
		t.Fatalf("the Owner was consulted for a business-subject identity: %d", ownerCalled)
	}
	if *bodyCalls != 0 {
		t.Fatalf("the body ran for a business-subject identity: %d", *bodyCalls)
	}
	if len(*audits) != 1 || (*audits)[0].Stage != "error" {
		t.Fatalf("a business-subject link on a consumer route is a route defect: %+v", *audits)
	}
}

// An unauthenticated request and an authenticated consumer without a link get
// the same status, so the response is not an oracle for token validity. The
// audit still distinguishes them for operators.
func TestConsumerHandlerUsesOneStatusForBothRefusals(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	// Unauthenticated: no token at all.
	noLink, noLinkAudits, _ := consumerHandlerFor(t, public, nil)
	recorder := httptest.NewRecorder()
	noLink.ServeHTTP(recorder, consumerRequestWith(""))
	unauthStatus := recorder.Code

	// Authenticated but no consumer link.
	withLink, linkAudits, bodyCalls := consumerHandlerFor(t, public, nil)
	recorder = httptest.NewRecorder()
	withLink.ServeHTTP(recorder, consumerRequestWith(signToken(t, consumerTokenClaims(t, nil), private)))
	noLinkStatus := recorder.Code

	if unauthStatus != noLinkStatus {
		t.Fatalf("statuses differ: unauthenticated=%d no-link=%d", unauthStatus, noLinkStatus)
	}
	if unauthStatus != http.StatusForbidden {
		t.Fatalf("status=%d want 403", unauthStatus)
	}
	if *bodyCalls != 0 {
		t.Fatalf("the body ran without a link: %d", *bodyCalls)
	}
	// The audit does distinguish them, which is where the difference belongs.
	if len(*noLinkAudits) != 1 || (*noLinkAudits)[0].Reason != "token not verified" {
		t.Fatalf("unauthenticated audit=%+v", *noLinkAudits)
	}
	if len(*linkAudits) != 1 || (*linkAudits)[0].Reason != "no current consumer link" {
		t.Fatalf("no-link audit=%+v", *linkAudits)
	}
}

// A misconfigured handler refuses rather than serving a default. Validate finds
// the same defect at composition time.
func TestConsumerHandlerRefusesWhenIncomplete(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	good, _, _ := consumerHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()})

	cases := []struct {
		name     string
		mutate   func(*ConsumerHandler)
		validate bool
	}{
		{name: "Ownerが無い", mutate: func(h *ConsumerHandler) { h.OwnerScope = nil }},
		{name: "Bodyが無い", mutate: func(h *ConsumerHandler) { h.Body = nil }},
		{name: "storeが無い", mutate: func(h *ConsumerHandler) { h.Route.Store = nil }},
		{name: "routeの時計が無い", mutate: func(h *ConsumerHandler) { h.Route.Now = nil }},
		{name: "headerが無い", mutate: func(h *ConsumerHandler) { h.Verifier.HeaderName = "" }},
		{name: "principal対応が無い", mutate: func(h *ConsumerHandler) { h.Verifier.PrincipalID = nil }},
		{name: "検証の時計が無い", mutate: func(h *ConsumerHandler) { h.Verifier.Now = nil }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			handler := good
			tt.mutate(&handler)
			if err := handler.Validate(); err == nil {
				t.Fatal("Validate accepted an incomplete handler")
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, consumerRequestWith(signToken(t, consumerTokenClaims(t, nil), private)))
			if recorder.Code == http.StatusOK {
				t.Fatal("an incomplete handler served a request")
			}
		})
	}
}

// The Owner can refuse a consumer the token and link both allow. A refusal is
// not an error, and the body does not run.
func TestConsumerHandlerLetsTheOwnerRefuse(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	handler, audits, bodyCalls := consumerHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()})
	handler.OwnerScope = func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
		return ConsumerScope{}, errNoPrincipal
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, consumerRequestWith(signToken(t, consumerTokenClaims(t, nil), private)))

	if recorder.Code == http.StatusOK {
		t.Fatal("an Owner refusal served a read")
	}
	if *bodyCalls != 0 {
		t.Fatalf("the body ran after an Owner refusal: %d", *bodyCalls)
	}
	if len(*audits) != 1 || (*audits)[0].Stage != "error" {
		t.Fatalf("an Owner defect is an operator error: %+v", *audits)
	}
}

// An expired token stops working with no session state to invalidate.
func TestConsumerHandlerReVerifiesEveryRequest(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var current = tokenNow
	handler, _, bodyCalls := consumerHandlerFor(t, public, []decidedbinding.Link{principalOnlyLink()})
	handler.Verifier.Now = func() time.Time { return current }
	handler.Route.Now = func() time.Time { return current }

	token := signToken(t, consumerTokenClaims(t, nil), private)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, consumerRequestWith(token))
	if recorder.Code != http.StatusOK {
		t.Fatalf("before expiry status=%d", recorder.Code)
	}

	current = tokenNow.Add(2 * time.Hour)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, consumerRequestWith(token))
	if recorder.Code == http.StatusOK {
		t.Fatal("the same token still served a read after expiry")
	}
	if *bodyCalls != 1 {
		t.Fatalf("bodyCalls=%d want 1", *bodyCalls)
	}
}

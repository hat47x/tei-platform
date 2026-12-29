package browserbff

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	bffTestIssuer    = "https://idp.example.test/bff"
	bffTestClient    = "tei-bff-reference"
	bffTestProvider  = "corp-idp"
	bffTestAuthorize = "https://idp.example.test/bff/authorize"
)

type recordedRequest struct {
	method     string
	path       string
	header     http.Header
	body       string
	csrfValues []string
}

func bffTestToken(t *testing.T, key ed25519.PrivateKey, subject string, expires time.Time) string {
	t.Helper()
	b64 := base64.RawURLEncoding.EncodeToString
	header, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1"})
	claims, _ := json.Marshal(map[string]any{
		"iss": bffTestIssuer, "sub": subject, "aud": bffTestClient,
		"iat": time.Now().Add(-time.Minute).Unix(), "exp": expires.Unix(),
	})
	signing := b64(header) + "." + b64(claims)
	return signing + "." + b64(ed25519.Sign(key, []byte(signing)))
}

func bffTestServer(t *testing.T, private ed25519.PrivateKey, upstream string, now func() time.Time, ttl time.Duration) (*Server, *httptest.Server) {
	t.Helper()
	target, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	public := private.Public().(ed25519.PublicKey)
	authorize, err := url.Parse(bffTestAuthorize)
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(Config{
		Upstream:     target,
		AuthorizeURL: authorize,
		VerifyToken: oidclogin.Config{
			ProviderID: bffTestProvider, ExpectedIssuer: bffTestIssuer, ClientID: bffTestClient,
			ClockSkew: 30 * time.Second,
			Keys:      []oidcjws.Key{{Kid: "k1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return "principal-" + identity.Subject, nil
		},
		CSRF:           webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("k"), 32)},
		IdentityHeader: "X-TEI-Identity-Token",
		Now:            now,
		SessionTTL:     ttl,
	})
	if err != nil {
		t.Fatal(err)
	}
	return server, httptest.NewServer(server)
}

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func bffTestStartLogin(t *testing.T, serverURL string) (string, *http.Cookie, *url.URL) {
	t.Helper()
	client := noRedirectClient()
	start, err := client.Get(serverURL + defaultLoginPath + "/start?return_to=" + url.QueryEscape("/?order_id=1001"))
	if err != nil {
		t.Fatal(err)
	}
	start.Body.Close()
	if start.StatusCode != http.StatusSeeOther {
		t.Fatalf("login start status=%d, want 303", start.StatusCode)
	}
	authorize, err := url.Parse(start.Header.Get("Location"))
	if err != nil || authorize.Scheme == "" || authorize.Host == "" {
		t.Fatalf("login start location=%q", start.Header.Get("Location"))
	}
	state := authorize.Query().Get("state")
	loginCookie := findCookie(start.Cookies(), defaultLoginCookieName)
	if state == "" || loginCookie == nil {
		t.Fatalf("login start did not set state/cookie: state=%q cookies=%#v", state, start.Cookies())
	}
	return state, loginCookie, authorize
}

func bffTestLoginCallback(t *testing.T, serverURL, token, state, origin, referer, cookie string) *http.Response {
	t.Helper()
	body := url.Values{"id_token": {token}, "state": {state}}.Encode()
	req, err := http.NewRequest(http.MethodPost, serverURL+defaultLoginPath, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	response, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func bffTestLogin(t *testing.T, serverURL, token string) *http.Response {
	t.Helper()
	state, loginCookie, authorize := bffTestStartLogin(t, serverURL)
	return bffTestLoginCallback(t, serverURL, token, state,
		authorize.Scheme+"://"+authorize.Host, authorize.String(),
		loginCookie.Name+"="+loginCookie.Value)
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func cookiePair(cookies []*http.Cookie, names ...string) string {
	parts := []string{}
	for _, name := range names {
		if cookie := findCookie(cookies, name); cookie != nil {
			parts = append(parts, cookie.Name+"="+cookie.Value)
		}
	}
	return strings.Join(parts, "; ")
}

// The BFF serves the token only to a session, never adds the header itself,
// and replaces a browser-supplied internal identity header with the token held
// in its own server-side session.
func TestBFFDeliversTheTokenAndForwardsOnlyTheBrowsersCSRFHeader(t *testing.T) {
	var mu sync.Mutex
	var seen []recordedRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, recordedRequest{
			method: r.Method, path: r.URL.RequestURI(), header: r.Header.Clone(), body: string(body),
			csrfValues: append([]string(nil), r.Header.Values("X-CSRF-Token")...),
		})
		mu.Unlock()
		_, _ = io.WriteString(w, `{"status":"applied"}`)
	}))
	defer upstream.Close()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	idToken := bffTestToken(t, priv, "editor", time.Now().Add(time.Hour))
	login := bffTestLogin(t, server.URL, idToken)
	login.Body.Close()
	if login.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status=%d, want 303", login.StatusCode)
	}
	cookies := login.Cookies()
	session := findCookie(cookies, defaultSessionCookieName)
	csrfCookie := findCookie(cookies, "tei-csrf")
	if session == nil || csrfCookie == nil || !session.HttpOnly || !session.Secure || !csrfCookie.HttpOnly || !csrfCookie.Secure {
		t.Fatalf("login did not set protected cookies: %#v", cookies)
	}
	if gotoPath := login.Header.Get("Location"); gotoPath != "/?order_id=1001" {
		t.Fatalf("login redirect=%q", gotoPath)
	}

	// The token endpoint is an authenticated, uncached read.
	tokenReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	tokenReq.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	tokenResp, err := http.DefaultClient.Do(tokenReq)
	if err != nil {
		t.Fatal(err)
	}
	rawToken, _ := io.ReadAll(tokenResp.Body)
	tokenResp.Body.Close()
	if tokenResp.StatusCode != http.StatusOK || tokenResp.Header.Get("Cache-Control") != "no-store" ||
		tokenResp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("token response: status=%d cache=%q cors=%q", tokenResp.StatusCode, tokenResp.Header.Get("Cache-Control"), tokenResp.Header.Get("Access-Control-Allow-Origin"))
	}
	var delivered struct{ Header, Token string }
	if err := json.Unmarshal(rawToken, &delivered); err != nil {
		t.Fatalf("token json: %v %s", err, rawToken)
	}
	if delivered.Header != "X-CSRF-Token" || delivered.Token == "" {
		t.Fatalf("token delivery=%+v", delivered)
	}

	// The browser sends the CSRF proof, but an old session assertion is forged.
	// Only the server-side ID token may reach the generated application.
	post := func(csrf bool, headers []string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/orders/update", strings.NewReader(`{"unit_price":"25"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf")+"; "+defaultLoginCookieName+"=fake-login-transaction")
		req.Header.Set("X-TEI-Identity-Token", "forged-by-browser")
		if csrf {
			for _, value := range headers {
				req.Header.Add("X-CSRF-Token", value)
			}
		}
		reply, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	ok := post(true, []string{delivered.Token})
	if ok.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("authenticated proxied response cache-control=%q, want no-store", ok.Header.Get("Cache-Control"))
	}
	ok.Body.Close()
	if ok.StatusCode != http.StatusOK {
		t.Fatalf("proxied POST status=%d", ok.StatusCode)
	}
	missing := post(false, nil)
	if missing.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("authenticated proxied refusal cache-control=%q, want no-store", missing.Header.Get("Cache-Control"))
	}
	missing.Body.Close()
	if missing.StatusCode != http.StatusOK {
		t.Fatalf("proxied no-CSRF POST status=%d (upstream is a fake, Host verifies separately)", missing.StatusCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 {
		t.Fatalf("upstream saw %d requests, want 2", len(seen))
	}
	for i, request := range seen {
		if got := request.header.Values("X-TEI-Identity-Token"); len(got) != 1 || got[0] != idToken {
			t.Fatalf("request %d identity header=%q, want exactly the server-side ID token", i, got)
		}
		if !strings.Contains(request.header.Get("Cookie"), "tei-csrf="+csrfCookie.Value) {
			t.Fatalf("request %d did not pass the CSRF cookie: %q", i, request.header.Get("Cookie"))
		}
		if strings.Contains(request.header.Get("Cookie"), defaultSessionCookieName+"=") ||
			strings.Contains(request.header.Get("Cookie"), defaultLoginCookieName+"=") {
			t.Fatalf("request %d forwarded a BFF-only cookie upstream: %q", i, request.header.Get("Cookie"))
		}
	}
	if got := seen[0].csrfValues; len(got) != 1 || got[0] != delivered.Token {
		t.Fatalf("first upstream CSRF header=%q, want the browser's token", got)
	}
	if got := seen[1].csrfValues; len(got) != 0 {
		t.Fatalf("BFF added a CSRF header to a browser request that had none: %q", got)
	}
}

func TestBFFLogoutNeedsTheSameCSRFProofAndEndsTheSession(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	login := bffTestLogin(t, server.URL, bffTestToken(t, priv, "editor", time.Now().Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	tokenReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	tokenReq.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	tokenResp, _ := http.DefaultClient.Do(tokenReq)
	var delivered struct{ Header, Token string }
	_ = json.NewDecoder(tokenResp.Body).Decode(&delivered)
	tokenResp.Body.Close()

	logout := func(withCSRF bool) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, server.URL+defaultLogoutPath, nil)
		req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf"))
		if withCSRF {
			req.Header.Set(delivered.Header, delivered.Token)
		}
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	refused := logout(false)
	refused.Body.Close()
	if refused.StatusCode != http.StatusForbidden {
		t.Fatalf("logout without CSRF=%d, want 403", refused.StatusCode)
	}
	done := logout(true)
	done.Body.Close()
	if done.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout=%d, want 303", done.StatusCode)
	}
	after, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	after.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	reply, _ := http.DefaultClient.Do(after)
	reply.Body.Close()
	if reply.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token after logout=%d, want 401", reply.StatusCode)
	}
	if upstreamCalls != 0 {
		t.Fatalf("logout reached the generated UI %d times", upstreamCalls)
	}
}

func TestBFFDoesNotFollowOrRetryAProxiedPost(t *testing.T) {
	var mu sync.Mutex
	counts := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		counts[r.URL.Path]++
		mu.Unlock()
		if r.URL.Path == "/redirect" {
			w.Header().Set("Location", "/destination")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		if r.URL.Path == "/fail" {
			http.Error(w, "not now", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	login := bffTestLogin(t, server.URL, bffTestToken(t, priv, "editor", time.Now().Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	tokenReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	tokenReq.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	tokenResp, _ := http.DefaultClient.Do(tokenReq)
	var delivered struct{ Header, Token string }
	_ = json.NewDecoder(tokenResp.Body).Decode(&delivered)
	tokenResp.Body.Close()
	for _, path := range []string{"/redirect", "/fail"} {
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(`{}`))
		req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf"))
		req.Header.Set(delivered.Header, delivered.Token)
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if path == "/redirect" && resp.StatusCode != http.StatusTemporaryRedirect {
			t.Fatalf("redirect status=%d, want 307", resp.StatusCode)
		}
		if path == "/fail" && resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("upstream failure status=%d, want 503", resp.StatusCode)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if counts["/redirect"] != 1 || counts["/destination"] != 0 || counts["/fail"] != 1 {
		t.Fatalf("BFF followed or retried a POST: %#v", counts)
	}
}

func TestBFFSessionEndsAtItsDeadlineWithoutACSRFTokenWrite(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	_, server := bffTestServer(t, priv, upstream.URL, func() time.Time { return now }, time.Minute)
	defer server.Close()
	login := bffTestLogin(t, server.URL, bffTestToken(t, priv, "editor", now.Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	now = now.Add(2 * time.Minute)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/orders/update", strings.NewReader(`{}`))
	req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf"))
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || upstreamCalls != 0 {
		t.Fatalf("expired session status=%d upstreamCalls=%d", resp.StatusCode, upstreamCalls)
	}
}

// An unauthenticated cross-site request must not be able to make a refusal
// clear the cookies of a different, currently signed-in browser session.
func TestBFFUnauthenticatedRefusalsDoNotSetClearingCookies(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, defaultCSRFTokenPath},
		{http.MethodPost, defaultLogoutPath},
		{http.MethodPost, "/orders/update"},
	} {
		req, _ := http.NewRequest(tc.method, server.URL+tc.path, nil)
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s status=%d, want 401", tc.method, tc.path, resp.StatusCode)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s refusal cache-control=%q, want no-store", tc.method, tc.path, resp.Header.Get("Cache-Control"))
		}
		if len(resp.Cookies()) != 0 {
			t.Fatalf("%s %s refusal set cookies: %#v", tc.method, tc.path, resp.Cookies())
		}
	}
}

type bffRoundTripFunc func(*http.Request) (*http.Response, error)

func (f bffRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// A proxy POST must be a one-attempt request. The generated operation has a
// body, but an empty POST must also not become Transport-replayable.
func TestBFFProxyGivesAnEmptyPostANonReplayableBody(t *testing.T) {
	var (
		calls int
		seen  *http.Request
	)
	transport := bffRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		seen = request
		return nil, io.ErrUnexpectedEOF
	})
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	public := priv.Public().(ed25519.PublicKey)
	authorize, _ := url.Parse(bffTestAuthorize)
	server, err := New(Config{
		Upstream:     target,
		AuthorizeURL: authorize,
		VerifyToken: oidclogin.Config{
			ProviderID: bffTestProvider, ExpectedIssuer: bffTestIssuer, ClientID: bffTestClient,
			ClockSkew: 30 * time.Second,
			Keys:      []oidcjws.Key{{Kid: "k1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return "principal-" + identity.Subject, nil
		},
		CSRF:           webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("k"), 32)},
		IdentityHeader: "X-TEI-Identity-Token",
		Transport:      transport,
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	login := bffTestLogin(t, httpServer.URL, bffTestToken(t, priv, "editor", time.Now().Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	tokenReq, _ := http.NewRequest(http.MethodGet, httpServer.URL+defaultCSRFTokenPath, nil)
	tokenReq.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	tokenResp, _ := http.DefaultClient.Do(tokenReq)
	var delivered struct{ Header, Token string }
	_ = json.NewDecoder(tokenResp.Body).Decode(&delivered)
	tokenResp.Body.Close()
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/empty", nil)
	req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf"))
	req.Header.Set(delivered.Header, delivered.Token)
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || calls != 1 {
		t.Fatalf("proxy result status=%d calls=%d, want 502 and one attempt", resp.StatusCode, calls)
	}
	if seen == nil || seen.GetBody != nil || seen.Body == nil || seen.Body == http.NoBody {
		t.Fatalf("empty POST was replayable to the transport: %#v", seen)
	}
}

// Token reads and logout can overlap. No request may report a server failure,
// a pre-logout token read may only return the session's one token, and every
// fresh token read after logout has completed must be refused.
func TestBFFConcurrentTokenReadsAndLogoutFailClosed(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	login := bffTestLogin(t, server.URL, bffTestToken(t, priv, "editor", time.Now().Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	tokenReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	tokenReq.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	tokenResp, _ := http.DefaultClient.Do(tokenReq)
	var delivered struct{ Header, Token string }
	_ = json.NewDecoder(tokenResp.Body).Decode(&delivered)
	tokenResp.Body.Close()

	const readers = 24
	type result struct {
		kind   string
		status int
		token  string
	}
	results := make(chan result, readers+1)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
			req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				results <- result{kind: "token", status: -1}
				return
			}
			defer resp.Body.Close()
			var body struct{ Token string }
			_ = json.NewDecoder(resp.Body).Decode(&body)
			results <- result{kind: "token", status: resp.StatusCode, token: body.Token}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		req, _ := http.NewRequest(http.MethodPost, server.URL+defaultLogoutPath, nil)
		req.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName, "tei-csrf"))
		req.Header.Set(delivered.Header, delivered.Token)
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			results <- result{kind: "logout", status: -1}
			return
		}
		resp.Body.Close()
		results <- result{kind: "logout", status: resp.StatusCode}
	}()
	close(start)
	wg.Wait()
	close(results)
	logoutStatus := 0
	for result := range results {
		if result.status < 0 || result.status >= 500 {
			t.Fatalf("%s request failed: status=%d", result.kind, result.status)
		}
		if result.kind == "logout" {
			if result.status != http.StatusSeeOther {
				t.Fatalf("concurrent logout status=%d, want 303", result.status)
			}
			logoutStatus = result.status
			continue
		}
		switch result.status {
		case http.StatusOK:
			if result.token != delivered.Token {
				t.Fatalf("concurrent token read returned a different token")
			}
		case http.StatusUnauthorized:
		default:
			t.Fatalf("concurrent token read status=%d, want 200 or 401", result.status)
		}
	}
	if logoutStatus != http.StatusSeeOther {
		t.Fatalf("logout was not observed: %d", logoutStatus)
	}
	after, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	after.Header.Set("Cookie", cookiePair(cookies, defaultSessionCookieName))
	reply, err := http.DefaultClient.Do(after)
	if err != nil {
		t.Fatal(err)
	}
	reply.Body.Close()
	if reply.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token read after concurrent logout=%d, want 401", reply.StatusCode)
	}
	if upstreamCalls != 0 {
		t.Fatalf("token/logout requests reached the generated UI %d times", upstreamCalls)
	}
}

func TestBFFRejectsAnAmbiguousSessionCookie(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	login := bffTestLogin(t, server.URL, bffTestToken(t, priv, "editor", time.Now().Add(time.Hour)))
	cookies := login.Cookies()
	login.Body.Close()
	session := findCookie(cookies, defaultSessionCookieName)
	csrfCookie := findCookie(cookies, "tei-csrf")
	if session == nil || csrfCookie == nil {
		t.Fatal("login did not create the expected cookies")
	}
	tokenResp, _ := http.DefaultClient.Do(mustRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, cookiePair(cookies, defaultSessionCookieName), nil))
	var delivered struct{ Header, Token string }
	_ = json.NewDecoder(tokenResp.Body).Decode(&delivered)
	tokenResp.Body.Close()
	ambiguous := "__Host-tei-bff-session=" + session.Value + "; __Host-tei-bff-session=" + session.Value +
		"; tei-csrf=" + csrfCookie.Value
	req := mustRequest(http.MethodPost, server.URL+"/orders/update", ambiguous, map[string]string{delivered.Header: delivered.Token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || upstreamCalls != 0 {
		t.Fatalf("ambiguous session cookie status=%d upstreamCalls=%d, want 401 and no proxy", resp.StatusCode, upstreamCalls)
	}
}

func mustRequest(method, url, cookies string, headers map[string]string) *http.Request {
	req, _ := http.NewRequest(method, url, strings.NewReader(`{}`))
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	return req
}

// A login callback is accepted only with the exact synthetic-IdP Origin and a
// Referer from that origin, plus the one-time state carried in the server-side
// transaction and the matching HttpOnly login cookie. A state is single-use;
// malformed or unbound callbacks must not establish a session.
func TestBFFLoginRequiresBoundOriginRefererAndOneTimeState(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, server := bffTestServer(t, priv, upstream.URL, time.Now, time.Hour)
	defer server.Close()
	token := bffTestToken(t, priv, "editor", time.Now().Add(time.Hour))

	state, loginCookie, authorize := bffTestStartLogin(t, server.URL)
	if !loginCookie.HttpOnly || !loginCookie.Secure || loginCookie.SameSite != http.SameSiteNoneMode {
		t.Fatalf("login transaction cookie is not HttpOnly/Secure/SameSite=None: %#v", loginCookie)
	}
	origin := authorize.Scheme + "://" + authorize.Host
	loginCookieHeader := loginCookie.Name + "=" + loginCookie.Value

	reject := func(name, useState, useOrigin, useReferer, useCookie string) {
		t.Helper()
		resp := bffTestLoginCallback(t, server.URL, token, useState, useOrigin, useReferer, useCookie)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: status=%d, want 403", name, resp.StatusCode)
		}
		if findCookie(resp.Cookies(), defaultSessionCookieName) != nil ||
			findCookie(resp.Cookies(), "tei-csrf") != nil {
			t.Fatalf("%s: invalid login set session cookies: %#v", name, resp.Cookies())
		}
	}
	reject("wrong Origin", state, "https://evil.example.test", authorize.String(), loginCookieHeader)
	reject("wrong Referer", state, origin, "https://evil.example.test/authorize", loginCookieHeader)
	reject("missing Origin", state, "", authorize.String(), loginCookieHeader)
	reject("missing Referer", state, origin, "", loginCookieHeader)
	reject("missing state", "", origin, authorize.String(), loginCookieHeader)
	reject("wrong state", state+"x", origin, authorize.String(), loginCookieHeader)
	reject("missing login cookie", state, origin, authorize.String(), "")

	// The rejected requests did not consume or replace the browser's state:
	// the exact original callback is still valid once.
	resp := bffTestLoginCallback(t, server.URL, token, state, origin, authorize.String(), loginCookieHeader)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid callback status=%d, want 303", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if findCookie(cookies, defaultSessionCookieName) == nil || findCookie(cookies, "tei-csrf") == nil {
		t.Fatalf("valid callback did not issue the session and CSRF cookies: %#v", cookies)
	}
	replay := bffTestLoginCallback(t, server.URL, token, state, origin, authorize.String(), loginCookieHeader)
	replay.Body.Close()
	if replay.StatusCode != http.StatusForbidden || findCookie(replay.Cookies(), defaultSessionCookieName) != nil {
		t.Fatalf("replayed login state status=%d cookies=%#v, want 403 and no session", replay.StatusCode, replay.Cookies())
	}
	if upstreamCalls != 0 {
		t.Fatalf("login requests reached the generated UI %d times", upstreamCalls)
	}
}

func TestBFFLoginExpiryAndExistingSessionBoundary(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer upstream.Close()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	_, server := bffTestServer(t, priv, upstream.URL, func() time.Time { return now }, time.Hour)
	defer server.Close()
	token := bffTestToken(t, priv, "editor", now.Add(time.Hour))

	// Establish an existing valid BFF session.
	login := bffTestLogin(t, server.URL, token)
	login.Body.Close()
	first := login.Cookies()
	firstSession := findCookie(first, defaultSessionCookieName)
	if firstSession == nil {
		t.Fatal("first login did not create a session")
	}
	firstTokenReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	firstTokenReq.Header.Set("Cookie", cookiePair(first, defaultSessionCookieName))
	firstTokenResp, err := http.DefaultClient.Do(firstTokenReq)
	if err != nil {
		t.Fatal(err)
	}
	firstTokenResp.Body.Close()
	if firstTokenResp.StatusCode != http.StatusOK {
		t.Fatalf("existing session token=%d, want 200", firstTokenResp.StatusCode)
	}

	// A bad login callback must not clear or replace that existing session.
	state, loginCookie, authorize := bffTestStartLogin(t, server.URL)
	origin := authorize.Scheme + "://" + authorize.Host
	both := firstSession.Name + "=" + firstSession.Value + "; " + loginCookie.Name + "=" + loginCookie.Value
	bad := bffTestLoginCallback(t, server.URL, token, state, "https://evil.example.test", authorize.String(), both)
	bad.Body.Close()
	if bad.StatusCode != http.StatusForbidden || findCookie(bad.Cookies(), defaultSessionCookieName) != nil {
		t.Fatalf("bad login status=%d cookies=%#v, want 403 and untouched session", bad.StatusCode, bad.Cookies())
	}
	still, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	still.Header.Set("Cookie", cookiePair(first, defaultSessionCookieName))
	stillResp, err := http.DefaultClient.Do(still)
	if err != nil {
		t.Fatal(err)
	}
	stillResp.Body.Close()
	if stillResp.StatusCode != http.StatusOK {
		t.Fatalf("existing session after refused login=%d, want 200", stillResp.StatusCode)
	}

	// The same unexpired state can be used once; valid login replaces the old
	// session rather than leaving two live sessions for this browser.
	good := bffTestLoginCallback(t, server.URL, token, state, origin, authorize.String(), both)
	good.Body.Close()
	if good.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid re-login status=%d, want 303", good.StatusCode)
	}
	second := good.Cookies()
	secondSession := findCookie(second, defaultSessionCookieName)
	if secondSession == nil || secondSession.Value == firstSession.Value {
		t.Fatal("valid re-login did not issue a new session cookie")
	}
	oldReq, _ := http.NewRequest(http.MethodGet, server.URL+defaultCSRFTokenPath, nil)
	oldReq.Header.Set("Cookie", cookiePair(first, defaultSessionCookieName))
	oldResp, _ := http.DefaultClient.Do(oldReq)
	oldResp.Body.Close()
	if oldResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after successful re-login=%d, want 401", oldResp.StatusCode)
	}

	// Expired one-time login state is refused.
	expiringState, expiringCookie, expiringAuthorize := bffTestStartLogin(t, server.URL)
	now = now.Add(defaultLoginTTL + time.Minute)
	expired := bffTestLoginCallback(t, server.URL, token, expiringState,
		expiringAuthorize.Scheme+"://"+expiringAuthorize.Host, expiringAuthorize.String(),
		expiringCookie.Name+"="+expiringCookie.Value)
	expired.Body.Close()
	if expired.StatusCode != http.StatusForbidden || findCookie(expired.Cookies(), defaultSessionCookieName) != nil {
		t.Fatalf("expired login state status=%d cookies=%#v, want 403 and no session", expired.StatusCode, expired.Cookies())
	}
}

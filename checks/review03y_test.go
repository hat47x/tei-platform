//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). What the sign-in entrance answers when a session
// ends, when sign-ins are only started, and when two tabs sign in at once.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestReview03YEntrance(t *testing.T) {
	const origin = "https://app.example"
	encode := base64.RawURLEncoding.EncodeToString
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	var cfg declaredUpdateStartupConfig
	cfg.Session.HeaderName, cfg.Session.KeyID, cfg.Session.ProviderID = "X-Session", "fixture", "fixture"
	cfg.Session.ClientID, cfg.Session.PrincipalPrefix, cfg.Session.PublicKey = "browser", "principal-", encode(pub)
	cfg.CSRFKey = browserRandom()
	nonce, lifetime := "", 2*time.Second
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{"iss": "http://" + r.Host, "sub": "owner", "azp": "browser", "aud": "browser", "iat": now.Unix(), "exp": now.Add(lifetime).Unix(), "nonce": nonce})
		data := encode([]byte(`{"alg":"EdDSA","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": data + "." + encode(ed25519.Sign(priv, []byte(data)))})
	}))
	defer issuer.Close()
	cfg.Session.Issuer = issuer.URL
	reached := 0
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached++; w.WriteHeader(204) }))
	defer app.Close()
	start := func() http.Handler {
		h, err := newOIDCBrowser(cfg, origin, app.URL)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	do := func(h http.Handler, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	begin := func(h http.Handler) (*http.Cookie, url.Values) {
		w := do(h, "GET", "/")
		u, _ := url.Parse(w.Header().Get("Location"))
		return w.Result().Cookies()[0], u.Query()
	}
	finish := func(h http.Handler, c *http.Cookie, q url.Values) *httptest.ResponseRecorder {
		nonce = q.Get("nonce")
		return do(h, "GET", "/callback?code=x&state="+q.Get("state"), c)
	}
	h := start()
	c, q := begin(h)
	w := finish(h, c, q)
	var session *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "tei_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session", w.Code)
	}
	t.Logf("RESULT save while signed in: %d, reached the application %d", do(h, "POST", "/save", session).Code, reached)
	time.Sleep(2500 * time.Millisecond)
	late := do(h, "POST", "/save", session)
	t.Logf("RESULT save after the session ended: %d %q %q, reached the application %d", late.Code, late.Header().Get("Content-Type"), late.Body.String(), reached)

	// One browser, two tabs: the second start replaces the cookie of the first.
	lifetime = time.Minute
	h = start()
	_, first := begin(h)
	second, q2 := begin(h)
	one := finish(h, second, first).Code
	t.Logf("RESULT two tabs, one cookie: first tab %d, then second tab %d", one, finish(h, second, q2).Code)

	h = start()
	n := 0
	for ; n < 5000 && do(h, "GET", "/").Code == 302; n++ {
	}
	t.Logf("RESULT sign-ins only started: %d, then a new person gets %d", n, do(h, "GET", "/").Code)
}

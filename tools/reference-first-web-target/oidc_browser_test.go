//go:build !tei_order_only && !tei_repair_only

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestOIDCBrowserBindsLoginAndOrigin(t *testing.T) {
	var cfg declaredUpdateStartupConfig
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(pub)
	cfg.Session.KeyID = "key"
	cfg.Session.HeaderName = "X-Test-Session"
	cfg.Session.ClientID = "browser"
	cfg.Session.ProviderID = "test"
	cfg.Session.Issuer = "https://idp.example/realms/test"
	cfg.CSRFKey = browserRandom()
	const origin = "https://app.example"
	const app = "http://127.0.0.1:8082"
	for _, bad := range []string{"http://app.example", "https://someone@app.example", "https://app.example/path", app} {
		if _, err := newOIDCBrowser(cfg, bad, app); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	h, err := newOIDCBrowser(cfg, origin, app)
	if err != nil {
		t.Fatal(err)
	}
	login := httptest.NewRecorder()
	h.ServeHTTP(login, httptest.NewRequest("GET", origin+"/?order_id=1001", nil))
	loc, err := url.Parse(login.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	if login.Code != 302 || loc.Host != "idp.example" || q.Get("redirect_uri") != origin+"/callback" || q.Get("code_challenge_method") != "S256" || q.Has("code_verifier") || q.Has("order_id") {
		t.Fatal("unexpected authorization request")
	}
	for _, key := range []string{"nonce", "state", "code_challenge"} {
		if len(q.Get(key)) != 43 {
			t.Fatal(key)
		}
	}
	c := login.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Value == q.Get("state") {
		t.Fatal("invalid login cookie")
	}
	for i, state := range []string{q.Get("state"), "invalid", q.Get("state")} {
		req := httptest.NewRequest("GET", origin+"/callback?code=unused&state="+state, nil)
		if i != 0 {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatal("accepted unbound or replayed callback")
		}
	}
	for from, status := range map[string]int{"": 403, "https://foreign.example": 403, origin: 401} {
		r := httptest.NewRequest("POST", origin+"/operation/result", nil)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", from)
		r.Header.Set(cfg.Session.HeaderName, "untrusted")
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal("unexpected POST status", w.Code)
		}
	}
}

// The issuer signs both responses. A valid signature alone cannot bind a
// response to the browser that initiated this authorization.
func TestOIDCBrowserNonceAndForwarding(t *testing.T) {
	const origin = "https://app.example"
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	var cfg declaredUpdateStartupConfig
	cfg.Session.HeaderName = "X-Session"
	cfg.Session.KeyID = "fixture"
	cfg.Session.ProviderID = "fixture"
	cfg.Session.ClientID = "browser"
	cfg.Session.PrincipalPrefix = "principal-"
	cfg.Session.PublicKey = encode(pub)
	cfg.CSRFKey = browserRandom()
	type transaction struct{ nonce, challenge string }
	auth := make(chan transaction, 1)
	answers := make(chan string, 1)
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/protocol/openid-connect/userinfo" {
			if r.Header.Get("Authorization") != "Bearer live" || r.Method != "GET" {
				t.Error("wrong UserInfo credentials")
			}
			select {
			case answer := <-answers:
				if answer == "offline" {
					w.WriteHeader(503)
					return
				}
				if answer == "redirect" {
					http.Redirect(w, r, "/other", 302)
					return
				}
				_, _ = w.Write([]byte(answer))
			default:
				t.Error("unexpected UserInfo request")
				w.WriteHeader(500)
			}
			return
		}
		tx := <-auth
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if r.Method != "POST" || r.URL.Path != "/protocol/openid-connect/token" || r.PostFormValue("redirect_uri") != origin+"/callback" || encode(sum[:]) != tx.challenge {
			t.Error("invalid PKCE exchange")
			w.WriteHeader(400)
			return
		}
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{"iss": "http://" + r.Host, "sub": "owner", "azp": "browser", "aud": "browser", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": tx.nonce})
		data := encode([]byte(`{"alg":"EdDSA","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "live", "id_token": data + "." + encode(ed25519.Sign(priv, []byte(data)))})
	}))
	defer issuer.Close()
	cfg.Session.Issuer = issuer.URL
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || strings.Count(r.Header.Get("X-Session"), ".") != 2 || r.Header.Get("X-Tei-Writer") != "" || r.Header.Get("X-Tei-Lookup") != "1" || strings.Contains(r.Header.Get("Cookie"), "tei_session") || r.Header.Get("X-CSRF-Token") == "" {
			t.Error("invalid edge forwarding")
		}
		w.WriteHeader(204)
	}))
	defer app.Close()
	h, err := newOIDCBrowser(cfg, origin, app.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []bool{true, false} {
		login := httptest.NewRecorder()
		h.ServeHTTP(login, httptest.NewRequest("GET", origin+"/?order_id=1002", nil))
		loc, err := url.Parse(login.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		q := loc.Query()
		nonce := q.Get("nonce")
		if bad {
			nonce = "different"
		}
		auth <- transaction{nonce, q.Get("code_challenge")}
		callback := httptest.NewRequest("GET", origin+"/callback?code=valid&state="+q.Get("state"), nil)
		callback.AddCookie(login.Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, callback)
		if bad {
			if w.Code != 401 {
				t.Fatal("accepted wrong nonce")
			}
			continue
		}
		if w.Code != 303 || w.Header().Get("Location") != "/?order_id=1002" {
			t.Fatal("login failed", w.Code)
		}
		post := httptest.NewRequest("POST", origin+"/save/result", nil)
		for _, c := range w.Result().Cookies() {
			if c.Name == "tei_session" {
				post.AddCookie(c)
			}
		}
		post.Header.Set("Content-Type", "application/json")
		post.Header.Set("Origin", origin)
		post.Header.Set("X-Session", "spoof")
		post.Header.Set("X-Tei-Writer", "spoof")
		post.Header.Set("X-Tei-Lookup", "1")
		for _, test := range []struct {
			answer string
			status int
		}{
			{`{"sub":"owner"}`, 204}, {"offline", 503}, {"redirect", 503}, {"{}", 503}, {`{"sub":"owner"} trailing`, 503},
			{`{"sub":"owner"}`, 204}, {`{"sub":"peer"}`, 401}, {"", 401},
		} {
			if test.answer != "" {
				answers <- test.answer
			}
			result := httptest.NewRecorder()
			h.ServeHTTP(result, post)
			if result.Code != test.status || len(answers) != 0 {
				t.Fatalf("UserInfo %q: got %d, want %d", test.answer, result.Code, test.status)
			}
		}
	}
}

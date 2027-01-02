//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tei/tools/reference-first-web-target/internal/revocation"
)

// Review fixture for #9670, never merged. The real browser handler, the real
// revocation SQL and two real databases; only the identity provider and the
// application are stand-ins. TEI_LATE_DSN names a disposable server.
type lateWorld struct {
	t                 *testing.T
	h                 http.Handler
	local, outside    string
	nonce             atomic.Value
	hold              atomic.Pointer[lateHold]
	forwarded, tokens atomic.Int64
	wrong             atomic.Bool
}
type lateHold struct{ asked, release chan struct{} }

const lateOrigin = "https://app.example"

func newLateWorld(t *testing.T) *lateWorld {
	admin := os.Getenv("TEI_LATE_DSN")
	if admin == "" {
		t.Skip("TEI_LATE_DSN unset")
	}
	w := &lateWorld{t: t}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	issuer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/userinfo") {
			if hold := w.hold.Swap(nil); hold != nil {
				close(hold.asked)
				<-hold.release
			}
			_, _ = rw.Write([]byte(`{"sub":"owner"}`))
			return
		}
		w.tokens.Add(1)
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{"iss": "http://" + r.Host, "sub": "owner", "azp": "browser", "aud": "browser", "iat": now.Unix(), "exp": now.Unix() + 60, "nonce": w.nonce.Load()})
		data := encode([]byte(`{"alg":"EdDSA","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
		_ = json.NewEncoder(rw).Encode(map[string]string{"access_token": "live", "id_token": data + "." + encode(ed25519.Sign(priv, []byte(data)))})
	}))
	t.Cleanup(issuer.Close)
	app := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		w.forwarded.Add(1)
		rw.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(app.Close)

	const origin, anchor = "00000000-1111-4444-8000-000000000001", "00000000-2222-4444-8000-000000000001"
	w.exec(admin, "drop database if exists late_identity with (force)")
	w.exec(admin, "drop database if exists late_outside with (force)")
	w.exec(admin, "create database late_identity")
	w.exec(admin, "create database late_outside")
	dsn := func(db string) string {
		u, err := url.Parse(admin)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + db
		return u.String()
	}
	w.local, w.outside = dsn("late_identity"), dsn("late_outside")
	w.exec(w.local, `create table user_entity(id text primary key, enabled boolean not null);
 create table offline_user_session(user_session_id text, offline_flag text);
 insert into user_entity select 'u' || n, true from generate_series(1, 9) n`)
	for db, path := range map[string]string{w.local: "revocations", w.outside: "checkpoint"} {
		b, err := os.ReadFile("keycloak/" + path + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		w.exec(db, strings.NewReplacer(":'issuer'", "'"+issuer.URL+"'", ":'origin'", "'"+origin+"'", ":'anchor'", "'"+anchor+"'").Replace(string(b)))
	}
	t.Setenv("TEI_REVOCATION_ORIGIN", origin)
	t.Setenv("TEI_REVOCATION_LOCAL", w.local)
	t.Setenv("TEI_REVOCATION_OUTSIDE", w.outside)

	var cfg declaredUpdateStartupConfig
	cfg.Session.HeaderName, cfg.Session.KeyID, cfg.Session.ProviderID = "X-Session", "fixture", "fixture"
	cfg.Session.ClientID, cfg.Session.PrincipalPrefix, cfg.Session.Issuer = "browser", "principal-", issuer.URL
	cfg.Session.PublicKey, cfg.CSRFKey = encode(pub), browserRandom()
	if w.h, err = newOIDCBrowser(cfg, lateOrigin, app.URL); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *lateWorld) exec(dsn, sql string) {
	w.t.Helper()
	ctx := context.Background()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		w.t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.PgConn().Exec(ctx, sql).ReadAll(); err != nil {
		w.t.Fatal(err)
	}
}

// revoke commits a revocation of someone else; deliver lets the edge see it.
func (w *lateWorld) revoke(user string) {
	w.exec(w.local, "update user_entity set enabled=false where id='"+user+"'")
}
func (w *lateWorld) deliver() {
	w.t.Helper()
	source, err := revocation.Configured(w.issuerOf())
	if err != nil {
		w.t.Fatal(err)
	}
	if err := source.Deliver(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}
func (w *lateWorld) issuerOf() (issuer string) {
	w.t.Helper()
	db, err := pgx.Connect(context.Background(), w.local)
	if err != nil {
		w.t.Fatal(err)
	}
	defer db.Close(context.Background())
	if err := db.QueryRow(context.Background(), "select issuer from writer_incarnation").Scan(&issuer); err != nil {
		w.t.Fatal(err)
	}
	return issuer
}

func (w *lateWorld) send(method, path string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, lateOrigin+path, strings.NewReader("{}"))
	for _, c := range cookies {
		if c.Value != "" {
			r.AddCookie(c)
		}
	}
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", lateOrigin)
	}
	got := httptest.NewRecorder()
	w.h.ServeHTTP(got, r)
	return got
}

// finish answers a login the way the provider and the browser would.
func (w *lateWorld) finish(login *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	w.t.Helper()
	to, err := url.Parse(login.Header().Get("Location"))
	if err != nil || login.Code != http.StatusFound {
		w.t.Fatal("no login", login.Code)
	}
	w.nonce.Store(to.Query().Get("nonce"))
	return w.send("GET", "/callback?code=valid&state="+to.Query().Get("state"), login.Result().Cookies())
}
func (w *lateWorld) signIn() []*http.Cookie {
	w.t.Helper()
	done := w.finish(w.send("GET", "/", nil))
	if done.Code != http.StatusSeeOther {
		w.t.Fatal("login failed", done.Code)
	}
	return done.Result().Cookies()
}

// late starts a request of the old session and stops it at UserInfo. The
// returned function lets it go on.
func (w *lateWorld) late(method, path string, cookies []*http.Cookie) func() *httptest.ResponseRecorder {
	w.t.Helper()
	hold := &lateHold{make(chan struct{}), make(chan struct{})}
	w.hold.Store(hold)
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- w.send(method, path, cookies) }()
	select {
	case <-hold.asked:
	case <-time.After(5 * time.Second):
		w.t.Fatal("the request did not reach UserInfo")
	}
	return func() *httptest.ResponseRecorder { close(hold.release); return <-result }
}

func TestALateRequestOfARetiredGeneration(t *testing.T) {
	t.Run("the new generation keeps its login and session", func(t *testing.T) {
		w := newLateWorld(t)
		old := w.signIn()
		release := w.late("GET", "/?order_id=1", old)
		w.revoke("u1")
		w.deliver()
		session := w.signIn()
		pendingLogin := w.send("GET", "/", nil)
		late := release()
		if w.forwarded.Load() != 0 {
			t.Fatal("the late request reached the application")
		}
		t.Logf("late GET answered %d, login cookie %t", late.Code, strings.Contains(strings.Join(late.Header().Values("Set-Cookie"), ";"), "tei_login="))
		if got := w.send("POST", "/save", session); got.Code != http.StatusNoContent || w.forwarded.Load() != 1 {
			t.Fatal("the new session was lost", got.Code)
		}
		if got := w.finish(pendingLogin); got.Code != http.StatusSeeOther {
			t.Fatal("the new login was lost", got.Code)
		}
		if got := w.send("POST", "/save", old); got.Code != http.StatusUnauthorized || w.forwarded.Load() != 1 {
			t.Fatal("the old session came back", got.Code)
		}
	})
	// Either answer is right: a refusal, or a login that can be completed.
	t.Run("a late GET gets no login that can only fail", func(t *testing.T) {
		w := newLateWorld(t)
		release := w.late("GET", "/?order_id=1", w.signIn())
		w.revoke("u1")
		w.deliver()
		w.signIn()
		late := release()
		if late.Code != http.StatusFound {
			t.Logf("refused with %d", late.Code)
			return
		}
		before := w.tokens.Load()
		if got := w.finish(late); got.Code != http.StatusSeeOther {
			t.Fatalf("the user was sent to the provider and the answer is %d (token requests %d)", got.Code, w.tokens.Load()-before)
		}
	})
	// Control: nobody else has shown the handler the new generation yet.
	t.Run("a late GET before the handler saw the new generation", func(t *testing.T) {
		w := newLateWorld(t)
		release := w.late("GET", "/?order_id=1", w.signIn())
		w.revoke("u1")
		w.deliver()
		late := release()
		if late.Code != http.StatusFound {
			t.Logf("refused with %d", late.Code)
			return
		}
		if got := w.finish(late); got.Code != http.StatusSeeOther {
			t.Fatalf("the user was sent to the provider and the answer is %d", got.Code)
		}
	})
	t.Run("a login without any revocation completes", func(t *testing.T) {
		w := newLateWorld(t)
		release := w.late("GET", "/", w.signIn())
		if got := release(); got.Code != http.StatusNoContent || w.forwarded.Load() != 1 {
			t.Fatal("an unchanged generation was refused", got.Code)
		}
	})
}

func TestAnOrdinarySaveIsHeldToTheSameFreshness(t *testing.T) {
	w := newLateWorld(t)
	old := w.signIn()
	expect := func(name string, got *httptest.ResponseRecorder, code int, sent int64) {
		t.Helper()
		if got.Code != code || w.forwarded.Load() != sent || (code != http.StatusNoContent && got.Body.String() != `{"status":"rejected","code":"HOST_REFUSED"}`) {
			t.Fatalf("%s: %d %s, forwarded %d; want %d, forwarded %d", name, got.Code, got.Body, w.forwarded.Load(), code, sent)
		}
	}
	expect("current", w.send("POST", "/save", old), 204, 1)
	release := w.late("POST", "/save", old)
	w.revoke("u1")
	expect("committed, not delivered", w.send("POST", "/save", old), 503, 1)
	expect("revoked while the provider was asked", release(), 503, 1)
	w.deliver()
	expect("delivered, old session", w.send("POST", "/save", old), 401, 1)
	expect("delivered, new session", w.send("POST", "/save", w.signIn()), 204, 2)
	release = w.late("POST", "/save", w.signIn())
	w.revoke("u2")
	w.deliver()
	late := release() // ended or retry: both say that nothing was sent
	if late.Code != 401 && late.Code != 503 {
		t.Fatal("a retired session was answered", late.Code)
	}
	expect("delivered while the provider was asked", late, late.Code, 2)
}

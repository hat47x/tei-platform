//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tei/internal/security/identitylink/oidclogin"
	webcomposition "tei/reference/web-composition/go-host"
)

// The reference edge knows only the Keycloak login flow. All writer selection,
// discovery, authorization and acknowledgement remain behind the generated app.
func runOIDCBrowser(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("oidc-browser", flag.ContinueOnError)
	path := fs.String("declared-update-config", "", "same verifier configuration as the Host")
	origin := fs.String("origin", "", "public browser origin")
	app := fs.String("app", "", "private generated application origin")
	durable := fs.Bool("require-vm-generation", false, "bind login and session to the external writer generation")
	strict := fs.Bool("require-writer-authority", false, "require primary session and external directory on every request")
	live := fs.Bool("require-cluster-view", false, "require the signed two-node Keycloak view to remain current")
	var peer string
	fs.Func("userinfo-peer-port", "second required Keycloak node on loopback (same issuer)", func(port string) error {
		if port == "" || peer != "" {
			return errors.New("expected one non-empty peer port")
		}
		peer = port
		return nil
	})
	addr := fs.String("listen", "127.0.0.1:8081", "loopback listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || host != "127.0.0.1" || fs.NArg() != 0 {
		return errors.New("expected loopback listener and named flags")
	}
	cfg, err := readDeclaredUpdateStartupConfig(*path)
	if err != nil {
		return err
	}
	if *durable && !*strict {
		return errors.New("VM generation requires writer authority")
	}
	var auth *writerAuthority
	if *strict {
		auth, err = configuredAuthority(*live)
		if err != nil {
			return err
		}
	}
	if auth != nil {
		defer auth.continuity.close()
	}
	handler, err := newAuthorityBrowser(cfg, *origin, *app, peer, *live, nil, auth)
	if err != nil {
		return err
	}
	if *durable {
		handler = guardWriterVM(handler, auth, cfg.Session.Issuer)
	}
	srv := &http.Server{Addr: *addr, Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: time.Minute}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	return srv.ListenAndServe()
}

type browserLogin struct {
	ticket                              uint64
	generation                          int64
	expires                             time.Time
	state, verifier, nonce, destination string
}
type browserSession struct {
	ticket              uint64
	generation          int64
	loginID             string
	expires, deadline   time.Time
	token, access, view string
	principal           webcomposition.Principal
	onRetired           func(bool)
}

func browserRandom() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func browserURL(raw string, issuer bool) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "127.0.0.1")) &&
		(issuer || u.Path == "") && raw == u.Scheme+"://"+u.Host+u.Path && !strings.HasSuffix(raw, "/")
}

func exchangeLogin(ctx context.Context, client *http.Client, cfg oidclogin.Config, callback, code string, tx browserLogin) (browserSession, error) {
	var empty browserSession
	invalid := errors.New("invalid login")
	body := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {cfg.ClientID}, "redirect_uri": {callback}, "code_verifier": {tx.verifier}}
	req, err := http.NewRequestWithContext(ctx, "POST", cfg.ExpectedIssuer+"/protocol/openid-connect/token", strings.NewReader(body.Encode()))
	if err != nil {
		return empty, invalid
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return empty, invalid
	}
	defer resp.Body.Close()
	var tokens struct {
		ID     string `json:"id_token"`
		Access string `json:"access_token"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokens) != nil || tokens.Access == "" {
		return empty, invalid
	}
	now := time.Now()
	verified, err := oidclogin.Verify(tokens.ID, cfg, time.Now)
	if err != nil {
		return empty, invalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(tokens.ID, ".")[1])
	var claims struct {
		Nonce, Azp string
		SID        string `json:"sid"`
		View       string `json:"tei_writer_view"`
	}
	if err != nil || json.Unmarshal(raw, &claims) != nil || claims.Nonce != tx.nonce || claims.Azp != cfg.ClientID || !verified.ExpiresAt.After(now) {
		return empty, invalid
	}
	return browserSession{ticket: tx.ticket, generation: tx.generation, loginID: claims.SID, view: claims.View, expires: verified.ExpiresAt, deadline: now.Add(verified.ExpiresAt.Sub(now)), token: tokens.ID, access: tokens.Access, principal: webcomposition.Principal{ProviderID: cfg.ProviderID, Issuer: cfg.ExpectedIssuer, Subject: verified.Identity.Subject}}, nil
}

// Check the access token from the same code exchange against the configured
// Keycloak realm. No positive cache: even an acknowledgement after a successful
// lookup must pass its own check. Never send this token to the app or browser.
func (s browserSession) checkIdentity(ctx context.Context, client *http.Client, peer string) int {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.principal.Issuer+"/protocol/openid-connect/userinfo", nil)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	if peer != "" {
		// A second transport address for this issuer, never a different realm.
		req.Host = req.URL.Host
		req.URL.Host = net.JoinHostPort("127.0.0.1", peer)
	}
	req.Header.Set("Authorization", "Bearer "+s.access)
	req.Header.Set("Cache-Control", "no-store, no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return http.StatusUnauthorized
	}
	if resp.StatusCode != 200 {
		return http.StatusServiceUnavailable
	}
	const max = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	var info struct {
		Subject string `json:"sub"`
		View    string `json:"tei_writer_view"`
		Online  *bool  `json:"tei_writer_online"`
	}
	if err != nil || len(raw) > max || json.Unmarshal(raw, &info) != nil || info.Subject == "" {
		return http.StatusServiceUnavailable
	}
	if info.Subject != s.principal.Subject || (s.view != "" && info.View != s.view) {
		return http.StatusUnauthorized
	}
	if s.view != "" {
		// A current view and matching subject cannot prove the session still exists.
		if info.Online == nil {
			return http.StatusServiceUnavailable
		}
		if !*info.Online {
			if s.onRetired != nil {
				s.onRetired(peer != "")
			}
			return http.StatusUnauthorized
		}
	}
	return http.StatusOK
}

func newOIDCBrowser(config declaredUpdateStartupConfig, origin, app string) (http.Handler, error) {
	return newPairedOIDCBrowser(config, origin, app, "", false, nil)
}

// The preferred node can change, but a successful check requires every
// revocation authority. Never count a fallback twice or reuse a prior vote.
type identityPair struct {
	port       string
	preferPeer atomic.Bool
	observe    func(int, int)
}

func (pair *identityPair) verify(ctx context.Context, client *http.Client, session browserSession) int {
	if pair.port == "" {
		return session.checkIdentity(ctx, client, "")
	}
	first, second := "", pair.port
	switched := pair.preferPeer.Load()
	if switched {
		first, second = second, first
	}
	a := session.checkIdentity(ctx, client, first)
	b := session.checkIdentity(ctx, client, second)
	if a == http.StatusServiceUnavailable && b != http.StatusServiceUnavailable {
		pair.preferPeer.Store(!switched)
	}
	if switched {
		a, b = b, a
	}
	if pair.observe != nil {
		pair.observe(a, b)
	}
	if a == 401 || b == 401 {
		return http.StatusUnauthorized
	}
	if a != 200 || b != 200 {
		return http.StatusServiceUnavailable
	}
	return http.StatusOK
}

type identityObserver struct {
	authority func(int, int)
	checked   func(int, int)
	retired   func(bool)
}

func newPairedOIDCBrowser(config declaredUpdateStartupConfig, origin, app, peer string, live bool, observe *identityObserver) (http.Handler, error) {
	return newAuthorityBrowser(config, origin, app, peer, live, observe, nil)
}

func newAuthorityBrowser(config declaredUpdateStartupConfig, origin, app, peer string, live bool, observe *identityObserver, auth *writerAuthority) (http.Handler, error) {
	cfg, err := declaredSessionConfig(config)
	if err != nil {
		return nil, err
	}
	if !browserURL(origin, false) || !browserURL(app, false) || !browserURL(cfg.ExpectedIssuer, true) || origin == app {
		return nil, errors.New("invalid browser, application or Keycloak URL")
	}
	key, err := base64.RawURLEncoding.DecodeString(config.CSRFKey)
	if err != nil {
		return nil, err
	}
	csrf, err := webcomposition.NewCSRFIssuer(webcomposition.CSRFConfig{Key: key})
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	callback := origin + "/callback"
	public, _ := url.Parse(origin)
	if peer != "" {
		issuer, _ := url.Parse(cfg.ExpectedIssuer) // validated by browserURL above
		n, err := strconv.ParseUint(peer, 10, 16)
		primary, primaryErr := strconv.ParseUint(issuer.Port(), 10, 16)
		if issuer.Scheme != "http" || issuer.Hostname() != "127.0.0.1" ||
			primaryErr != nil || primary == 0 || n == primary ||
			err != nil || n == 0 || strconv.Itoa(int(n)) != peer ||
			app == "http://127.0.0.1:"+peer || origin == "http://127.0.0.1:"+peer {
			return nil, errors.New("expected a distinct loopback Keycloak port")
		}
	}
	if live && peer == "" {
		return nil, errors.New("cluster view requires both Keycloak nodes")
	}
	pair := identityPair{port: peer}
	if observe != nil {
		pair.observe = observe.checked
	}
	var mu sync.Mutex
	logins := map[string]browserLogin{}
	sessions := map[string]browserSession{}
	// Never hold the session lock across the IdP round trip. Another request
	// may have retired the same session while UserInfo was in flight.
	check := func(ctx context.Context, sid string, session browserSession) int {
		status := pair.verify(ctx, client, session)
		if auth != nil {
			decision := auth.verify(ctx, session)
			if observe != nil && observe.authority != nil {
				observe.authority(status, decision)
			}
			if status == 200 {
				status = decision
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if _, ok := sessions[sid]; !ok || !session.expires.After(time.Now()) || !session.deadline.After(time.Now()) || status == http.StatusUnauthorized {
			delete(sessions, sid)
			return http.StatusUnauthorized
		}
		if peer != "" && status != http.StatusOK {
			// Do not resurrect an inconclusive session when connectivity returns.
			delete(sessions, sid)
		}
		return status
	}
	const limit = 4096
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		// reject answers only what never reached the generated application. A
		// screen reads a plain answer to its save as an unknown outcome, and the
		// row then waits for a receipt that cannot exist. Say that it was refused.
		reject := func(status int) {
			if r.Method != http.MethodPost {
				http.Error(w, http.StatusText(status), status)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"status":"rejected","code":"HOST_REFUSED"}`)
		}
		if r.Host != public.Host || r.URL.RawPath != "" || (r.Method != http.MethodPost && (r.Method != http.MethodGet || (r.URL.Path != "/" && r.URL.Path != "/callback"))) {
			reject(403)
			return
		}
		if r.Method == "POST" && (len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != origin || strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]) != "application/json") {
			reject(403)
			return
		}
		cookie := func(name string) string {
			if c, e := r.Cookie(name); e == nil {
				return c.Value
			}
			return ""
		}
		set := func(name, value string, expires time.Time) {
			http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: public.Scheme == "https", Expires: expires})
		}
		now := time.Now()
		mu.Lock()
		for k, v := range logins {
			if !v.expires.After(now) {
				delete(logins, k)
			}
		}
		for k, v := range sessions {
			if !v.expires.After(now) {
				delete(sessions, k)
			}
		}
		sid := cookie("tei_session")
		session, ok := sessions[sid]
		if r.Method == "GET" && r.URL.Path == "/callback" {
			id := cookie("tei_login")
			tx, found := logins[id]
			delete(logins, id)
			mu.Unlock()
			set("tei_login", "", time.Unix(1, 0))
			q := r.URL.Query()
			if !found || len(q["state"]) != 1 || q.Get("state") != tx.state || len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") || (q.Has("iss") && q.Get("iss") != cfg.ExpectedIssuer) {
				reject(401)
				return
			}
			value, e := exchangeLogin(r.Context(), client, cfg, callback, q.Get("code"), tx)
			if e != nil {
				reject(401)
				return
			}
			if live {
				if observe != nil {
					value.onRetired = observe.retired
				}
				if len(value.view) != 64 || strings.Trim(value.view, "0123456789abcdef") != "" {
					reject(401)
					return
				}
			} else {
				value.view = ""
			}
			value.principal.PrincipalID = config.Session.PrincipalPrefix + value.principal.Subject
			sid := browserRandom()
			mu.Lock()
			if len(sessions) >= limit {
				mu.Unlock()
				reject(503)
				return
			}
			delete(sessions, cookie("tei_session"))
			sessions[sid] = value
			mu.Unlock()
			set("tei_session", sid, value.expires)
			http.Redirect(w, r, tx.destination, http.StatusSeeOther)
			return
		}
		if ok {
			mu.Unlock()
			status := check(r.Context(), sid, session)
			if status == http.StatusServiceUnavailable {
				reject(status)
				return
			}
			mu.Lock()
			_, ok = sessions[sid]
		}
		if !ok {
			if r.Method != "GET" {
				mu.Unlock()
				reject(401)
				return
			}
			if len(logins) >= limit {
				mu.Unlock()
				reject(503)
				return
			}
			var generation int64
			var ticket uint64
			if auth != nil {
				mu.Unlock()
				var valid bool
				generation, ticket, valid = auth.login(r.Context(), cfg.ExpectedIssuer)
				if !valid {
					reject(503)
					return
				}
				mu.Lock()
				if len(logins) >= limit {
					mu.Unlock()
					reject(503)
					return
				}
			}
			id := browserRandom()
			tx := browserLogin{ticket: ticket, generation: generation, expires: now.Add(5 * time.Minute), nonce: browserRandom(), state: browserRandom(), verifier: browserRandom(), destination: "/"}
			if r.URL.RawQuery != "" {
				tx.destination += "?" + r.URL.RawQuery
			}
			logins[id] = tx
			mu.Unlock()
			set("tei_login", id, tx.expires)
			challenge := sha256.Sum256([]byte(tx.verifier))
			q := url.Values{"client_id": {cfg.ClientID}, "redirect_uri": {callback}, "scope": {"openid"}, "response_type": {"code"}, "prompt": {"login"}, "nonce": {tx.nonce}, "state": {tx.state}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}}
			http.Redirect(w, r, cfg.ExpectedIssuer+"/protocol/openid-connect/auth?"+q.Encode(), http.StatusFound)
			return
		}
		mu.Unlock()
		// Copy only the generated protocol fields. Never accept an identity,
		// CSRF proof, destination or writer from browser headers.
		upstream, e := http.NewRequestWithContext(r.Context(), r.Method, app+r.URL.RequestURI(), r.Body)
		if e != nil {
			reject(400)
			return
		}
		if r.Method == "POST" {
			upstream.Header.Set("Content-Type", "application/json")
			for _, name := range []string{"X-Tei-Attempt", "X-Tei-Lookup", "X-Tei-Resume-Required"} {
				for _, v := range r.Header.Values(name) {
					upstream.Header.Add(name, v)
				}
			}
			issued, e := csrf.Issue(session.principal)
			if e != nil {
				reject(500)
				return
			}
			upstream.AddCookie(issued.Cookie)
			upstream.Header.Set("X-CSRF-Token", issued.Token)
		}
		upstream.Header.Set(config.Session.HeaderName, session.token)
		resp, e := client.Do(upstream)
		if e != nil {
			// The save may have been applied. The screen must keep it unknown.
			http.Error(w, http.StatusText(502), 502)
			return
		}
		defer resp.Body.Close()
		// The application can already have committed. Buffer the bounded command
		// response before its final identity check. Release neither headers nor
		// receipt data on failure, and never describe this as a pre-dispatch refusal.
		var body []byte
		if r.Method == http.MethodPost {
			const limit = 1 << 20
			body, e = io.ReadAll(io.LimitReader(resp.Body, limit+1))
			if e != nil || len(body) > limit || check(r.Context(), sid, session) != http.StatusOK {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				if strings.HasSuffix(r.URL.Path, "/result") {
					_, _ = io.WriteString(w, `{"status":"unknown","code":"LOOKUP_UNAVAILABLE"}`)
				} else {
					_, _ = io.WriteString(w, `{"status":"unknown","code":"HOST_OUTCOME_UNKNOWN"}`)
				}
				return
			}
		}
		for _, name := range []string{"Content-Type", "X-Tei-Attempt", "Content-Security-Policy", "X-Content-Type-Options"} {
			if v := resp.Header.Get(name); v != "" {
				w.Header().Set(name, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if r.Method == http.MethodPost {
			_, _ = w.Write(body)
			return
		}
		_, _ = io.Copy(w, resp.Body)
	}), nil
}

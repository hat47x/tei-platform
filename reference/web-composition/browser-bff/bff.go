// Package browserbff is a minimal, reference-only browser backend for the web
// composition Host.
//
// It keeps a server-side login session, obtains one signed double-submit CSRF
// token for that session through the existing go-host CSRFIssuer, serves the
// token only to an authenticated same-origin browser, and proxies the browser's
// operation request to the generated UI application. It is NOT an OIDC login
// implementation and is NOT production authentication or session storage.
//
// In particular this reference does not implement Authorization Code exchange,
// PKCE, nonce, discovery/JWKS refresh, or a production session store. It does
// implement the browser-bound login handshake a synthetic IdP needs: a
// one-time state value tied to an HttpOnly cookie, Origin/Referer checks on the
// callback, and single-use consumption. The synthetic IdP still issues the ID
// token by a test form. A production adapter would replace that form with an
// actual OIDC authorization-code flow.
package browserbff

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidclogin"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	defaultSessionCookieName = "__Host-tei-bff-session"
	defaultLoginCookieName   = "__Host-tei-bff-login"
	defaultIdentityHeader    = "X-TEI-Identity-Token"
	defaultSessionTTL        = 15 * time.Minute
	defaultLoginTTL          = 5 * time.Minute
	defaultLoginPath         = "/_bff/login"
	defaultLogoutPath        = "/_bff/logout"
	defaultCSRFTokenPath     = "/_bff/csrf-token"
)

// Config describes one browser-facing reference BFF. Upstream is the generated
// UI origin. The generated UI still forwards to the existing Host itself.
type Config struct {
	// Upstream is the internal generated UI application origin.
	Upstream *url.URL
	// VerifyToken is the same deployment expectation the Host uses for the
	// ID token it will verify on the forwarded request.
	VerifyToken oidclogin.Config
	// PrincipalID maps a verified external identity to the application
	// principal. It must agree with the Host's TokenSessionVerifier mapping.
	PrincipalID func(identitylink.ExternalIdentity) (string, error)
	// CSRF uses the existing go-host issuer and verifier. Key, purpose, cookie
	// name and header name must match the Host verifier's configuration.
	CSRF webcomposition.CSRFConfig
	// IdentityHeader is the host-configured session assertion header. A value
	// sent by the browser is removed and replaced with the session's ID token.
	IdentityHeader string
	// Now defaults to time.Now.
	Now func() time.Time
	// SessionTTL is the maximum BFF session lifetime before the ID token's exp.
	SessionTTL time.Duration
	// SessionCookieName defaults to __Host-tei-bff-session.
	SessionCookieName string
	// LoginCookieName defaults to __Host-tei-bff-login.
	LoginCookieName string
	// AuthorizeURL is the trusted synthetic IdP page the login start redirects
	// to. Its origin is the only Origin/Referer accepted on the login callback.
	// The BFF adds the one-time state query parameter.
	AuthorizeURL *url.URL
	// LoginTTL is the lifetime of a one-time login transaction; default 5m.
	LoginTTL time.Duration
	// Paths may be left empty; the defaults begin with /_bff/.
	LoginPath     string
	LogoutPath    string
	CSRFTokenPath string
	// Transport defaults to http.DefaultTransport. It is never allowed to
	// follow a redirect; the handler uses RoundTrip once.
	Transport http.RoundTripper
}

type sessionRecord struct {
	principal  webcomposition.Principal
	idToken    string
	csrfToken  string
	csrfCookie *http.Cookie
	expiresAt  time.Time
}

// Server is one reference BFF. Its session table is in memory and is only for
// an independently runnable reference; it is not a production store.
type Server struct {
	upstream       *url.URL
	verifyToken    oidclogin.Config
	principalID    func(identitylink.ExternalIdentity) (string, error)
	now            func() time.Time
	sessionTTL     time.Duration
	sessionCookie  string
	loginCookie    string
	csrfCookie     string
	csrfHeader     string
	identityHeader string
	loginPath      string
	loginStartPath string
	logoutPath     string
	csrfTokenPath  string
	transport      http.RoundTripper
	csrfIssuer     webcomposition.CSRFIssuer
	csrfVerifier   webcomposition.CSRFVerifier
	authorizeURL   *url.URL
	loginOrigin    string
	loginTTL       time.Duration

	mu          sync.Mutex
	sessions    map[string]*sessionRecord
	loginStates map[string]loginAttempt
}

type loginAttempt struct {
	returnTo  string
	expiresAt time.Time
}

// New composes a fail-closed reference BFF.
func New(config Config) (*Server, error) {
	if config.Upstream == nil || config.Upstream.Scheme == "" || config.Upstream.Host == "" {
		return nil, errors.New("browser bff needs a complete generated UI origin")
	}
	if config.VerifyToken.ProviderID == "" || config.VerifyToken.ExpectedIssuer == "" ||
		config.VerifyToken.ClientID == "" || len(config.VerifyToken.Keys) == 0 {
		return nil, errors.New("browser bff needs complete ID token verification settings")
	}
	if config.PrincipalID == nil {
		return nil, errors.New("browser bff needs a principal mapping")
	}
	if config.AuthorizeURL == nil || config.AuthorizeURL.Scheme == "" || config.AuthorizeURL.Host == "" {
		return nil, errors.New("browser bff needs a complete synthetic IdP authorize origin")
	}
	issuer, err := webcomposition.NewCSRFIssuer(config.CSRF)
	if err != nil {
		return nil, fmt.Errorf("browser bff CSRF issuer: %w", err)
	}
	verifier, err := webcomposition.NewCSRFVerifier(config.CSRF)
	if err != nil {
		return nil, fmt.Errorf("browser bff CSRF verifier: %w", err)
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	ttl := config.SessionTTL
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	sessionCookie := config.SessionCookieName
	if sessionCookie == "" {
		sessionCookie = defaultSessionCookieName
	}
	identityHeader := config.IdentityHeader
	if identityHeader == "" {
		identityHeader = defaultIdentityHeader
	}
	loginPath := config.LoginPath
	if loginPath == "" {
		loginPath = defaultLoginPath
	}
	loginStartPath := strings.TrimSuffix(loginPath, "/") + "/start"
	loginCookie := config.LoginCookieName
	if loginCookie == "" {
		loginCookie = defaultLoginCookieName
	}
	loginTTL := config.LoginTTL
	if loginTTL <= 0 {
		loginTTL = defaultLoginTTL
	}
	authorize := *config.AuthorizeURL
	loginOrigin := canonicalOrigin(&authorize)
	logoutPath := config.LogoutPath
	if logoutPath == "" {
		logoutPath = defaultLogoutPath
	}
	csrfTokenPath := config.CSRFTokenPath
	if csrfTokenPath == "" {
		csrfTokenPath = defaultCSRFTokenPath
	}
	for _, path := range []string{loginPath, loginStartPath, logoutPath, csrfTokenPath} {
		if !strings.HasPrefix(path, "/") {
			return nil, errors.New("browser bff routes must be absolute paths")
		}
	}
	if loginPath == logoutPath || loginPath == csrfTokenPath || logoutPath == csrfTokenPath ||
		loginStartPath == loginPath || loginStartPath == logoutPath || loginStartPath == csrfTokenPath {
		return nil, errors.New("browser bff routes must be distinct")
	}
	transport := config.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	csrfCookie := config.CSRF.CookieName
	if csrfCookie == "" {
		csrfCookie = "tei-csrf"
	}
	csrfHeader := config.CSRF.HeaderName
	if csrfHeader == "" {
		csrfHeader = "X-CSRF-Token"
	}
	return &Server{
		upstream:       config.Upstream,
		verifyToken:    config.VerifyToken,
		principalID:    config.PrincipalID,
		now:            now,
		sessionTTL:     ttl,
		sessionCookie:  sessionCookie,
		loginCookie:    loginCookie,
		csrfCookie:     csrfCookie,
		csrfHeader:     csrfHeader,
		identityHeader: identityHeader,
		loginPath:      loginPath,
		loginStartPath: loginStartPath,
		logoutPath:     logoutPath,
		csrfTokenPath:  csrfTokenPath,
		transport:      transport,
		csrfIssuer:     issuer,
		csrfVerifier:   verifier,
		authorizeURL:   &authorize,
		loginOrigin:    loginOrigin,
		loginTTL:       loginTTL,
		sessions:       map[string]*sessionRecord{},
		loginStates:    map[string]loginAttempt{},
	}, nil
}

// ServeHTTP serves the login/logout/token routes and otherwise proxies to the
// generated UI. It never adds, rewrites or removes the browser's CSRF header.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// This reference exposes no public-asset class: every response is a BFF
	// session operation or authenticated generated-screen/result response.
	// Refusals and redirects must not be cached either.
	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case s.loginPath:
		s.login(w, r)
	case s.loginStartPath:
		s.loginStart(w, r)
	case s.logoutPath:
		s.logout(w, r)
	case s.csrfTokenPath:
		s.deliverCSRFToken(w, r)
	default:
		s.proxy(w, r)
	}
}

// loginStart creates one browser-bound, single-use login transaction and sends
// the browser to the configured synthetic IdP authorize page. The expected
// IdP origin and callback are deployment settings, not browser input.
func (s *Server) loginStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	state, err := newSessionID()
	if err != nil {
		http.Error(w, "login unavailable", http.StatusInternalServerError)
		return
	}
	now := s.now()
	expires := now.Add(s.loginTTL)
	attempt := loginAttempt{returnTo: localReturnPath(r.URL.Query().Get("return_to")), expiresAt: expires}
	s.mu.Lock()
	for oldState, old := range s.loginStates {
		if !now.Before(old.expiresAt) {
			delete(s.loginStates, oldState)
		}
	}
	s.loginStates[state] = attempt
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: s.loginCookie, Value: state, Path: "/", HttpOnly: true,
		Secure: true, SameSite: http.SameSiteNoneMode, Expires: expires,
	})
	target := *s.authorizeURL
	query := target.Query()
	query.Set("state", state)
	target.RawQuery = query.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	if !s.acceptLoginSource(r) {
		http.Error(w, "login origin verification failed", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid login request", http.StatusBadRequest)
		return
	}
	state := r.PostForm.Get("state")
	cookieState, ok := singleCookie(r, s.loginCookie)
	if !ok || state == "" || subtle.ConstantTimeCompare([]byte(cookieState), []byte(state)) != 1 {
		http.Error(w, "login state verification failed", http.StatusForbidden)
		return
	}
	attempt, ok := s.takeLoginState(state)
	if !ok {
		http.Error(w, "login state verification failed", http.StatusForbidden)
		return
	}
	token := r.PostForm.Get("id_token")
	verified, err := oidclogin.Verify(token, s.verifyToken, s.now)
	if err != nil {
		if oidclogin.IsRejection(err) {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		http.Error(w, "authentication unavailable", http.StatusInternalServerError)
		return
	}
	principalID, err := s.principalID(verified.Identity)
	if err != nil || strings.TrimSpace(principalID) == "" {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	principal := webcomposition.Principal{
		ProviderID:  verified.Identity.ProviderID,
		Issuer:      verified.Identity.Issuer,
		Subject:     verified.Identity.Subject,
		PrincipalID: principalID,
	}
	issued, err := s.csrfIssuer.Issue(principal)
	if err != nil {
		http.Error(w, "CSRF protection unavailable", http.StatusInternalServerError)
		return
	}
	now := s.now()
	expires := verified.ExpiresAt
	if limit := now.Add(s.sessionTTL); limit.Before(expires) {
		expires = limit
	}
	if !expires.After(now) {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	sid, err := newSessionID()
	if err != nil {
		http.Error(w, "session unavailable", http.StatusInternalServerError)
		return
	}
	// Re-login replaces the old session of this browser. The old token must not
	// silently become the newly logged-in account's token.
	if old, ok := singleCookie(r, s.sessionCookie); ok {
		s.mu.Lock()
		delete(s.sessions, old)
		s.mu.Unlock()
	}
	csrfCookie := *issued.Cookie
	csrfCookie.Expires = expires
	record := &sessionRecord{
		principal:  principal,
		idToken:    token,
		csrfToken:  issued.Token,
		csrfCookie: &csrfCookie,
		expiresAt:  expires,
	}
	s.mu.Lock()
	s.sessions[sid] = record
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookie, Value: sid, Path: "/", HttpOnly: true,
		Secure: true, SameSite: http.SameSiteLaxMode, Expires: expires,
	})
	http.SetCookie(w, &csrfCookie)
	http.SetCookie(w, &http.Cookie{
		Name: s.loginCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteNoneMode,
	})
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", attempt.returnTo)
	w.WriteHeader(http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	record, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	if !s.csrfVerifier.VerifyCSRF(r, record.principal) {
		http.Error(w, "request origin verification failed", http.StatusForbidden)
		return
	}
	if sid, ok := singleCookie(r, s.sessionCookie); ok {
		s.mu.Lock()
		delete(s.sessions, sid)
		s.mu.Unlock()
	}
	s.clearCookies(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", "/")
	w.WriteHeader(http.StatusSeeOther)
}

// deliverCSRFToken returns the one token issued for this browser session. It is
// an authenticated, same-origin read; it never issues a new token and never
// makes a previously opened tab's cookie obsolete.
func (s *Server) deliverCSRFToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	record, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"header": s.csrfHeader,
		"token":  record.csrfToken,
	})
}

func (s *Server) proxy(w http.ResponseWriter, r *http.Request) {
	record, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	target := *s.upstream
	target.Path = joinPath(s.upstream.Path, r.URL.Path)
	target.RawPath = ""
	target.RawQuery = r.URL.RawQuery
	out := r.Clone(r.Context())
	out.URL = &target
	out.RequestURI = ""
	out.Host = s.upstream.Host
	out.Header = forwardedRequestHeader(r.Header, s.identityHeader)
	// The BFF session/login cookies are for this BFF only. The generated app and
	// its forwarding operation still need the browser's CSRF cookie, but never
	// the BFF session cookie or the login transaction cookie.
	if cookieHeader := s.forwardedCookies(r); cookieHeader == "" {
		out.Header.Del("Cookie")
	} else {
		out.Header.Set("Cookie", cookieHeader)
	}
	out.Header.Set(s.identityHeader, record.idToken)
	out.ContentLength = r.ContentLength
	// The caller's body is not replayable. Go's Transport treats a nil/NoBody
	// request as replayable for idempotent methods, so give an empty POST an
	// opaque empty body as well instead of letting the transport resend it.
	out.GetBody = nil
	if r.Method == http.MethodPost && (out.Body == nil || out.Body == http.NoBody) {
		out.Body = io.NopCloser(strings.NewReader(""))
	}

	// RoundTrip is called once. There is no http.Client redirect policy here and
	// no retry loop: a 307/308 is returned to the caller without replaying.
	res, err := s.transport.RoundTrip(out)
	if err != nil {
		http.Error(w, "generated UI unavailable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	copyResponseHeader(w.Header(), res.Header)
	// Every proxied response requires this BFF session and may contain business
	// data. Do not let a browser cache or an intermediary reuse it across a
	// logout, account switch, or a later request with another session.
	w.Header().Set("Cache-Control", "no-store")
	if res.StatusCode == http.StatusOK && strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
		body, err := io.ReadAll(res.Body)
		if err != nil {
			http.Error(w, "generated UI unavailable", http.StatusBadGateway)
			return
		}
		body = injectCSRFDelivery(body, s.csrfTokenPath)
		w.Header().Del("Content-Length")
		w.WriteHeader(res.StatusCode)
		_, _ = w.Write(body)
		return
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}

// injectCSRFDelivery adds the non-secret location of the authenticated token
// endpoint to the generated screen. The token itself is never put in the HTML.
func injectCSRFDelivery(body []byte, tokenPath string) []byte {
	const marker = "</head>"
	meta := []byte(`<meta name="tei-csrf-delivery" content="` + html.EscapeString(tokenPath) + `">` + "\n")
	i := strings.Index(string(body), marker)
	if i < 0 {
		return body
	}
	out := make([]byte, 0, len(body)+len(meta))
	out = append(out, body[:i]...)
	out = append(out, meta...)
	out = append(out, body[i:]...)
	return out
}

func (s *Server) currentSession(r *http.Request) (*sessionRecord, bool) {
	sid, ok := singleCookie(r, s.sessionCookie)
	if !ok {
		return nil, false
	}
	s.mu.Lock()
	record, found := s.sessions[sid]
	if found && !s.now().Before(record.expiresAt) {
		delete(s.sessions, sid)
		found = false
	}
	s.mu.Unlock()
	return record, found
}

func (s *Server) clearCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: s.csrfCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: s.loginCookie, Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteNoneMode,
	})
}

func (s *Server) acceptLoginSource(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || !sameOrigin(origins[0], s.loginOrigin) {
		return false
	}
	referers := r.Header.Values("Referer")
	if len(referers) != 1 {
		return false
	}
	parsed, err := url.Parse(referers[0])
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	return sameOrigin(canonicalOrigin(parsed), s.loginOrigin)
}

func (s *Server) takeLoginState(state string) (loginAttempt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	attempt, found := s.loginStates[state]
	delete(s.loginStates, state)
	if !found || !s.now().Before(attempt.expiresAt) {
		return loginAttempt{}, false
	}
	return attempt, true
}

func sameOrigin(got, want string) bool {
	return got != "" && strings.EqualFold(got, want)
}

func canonicalOrigin(u *url.URL) string {
	if u == nil {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func (s *Server) forwardedCookies(r *http.Request) string {
	parts := []string{}
	for _, cookie := range r.Cookies() {
		if cookie.Name == s.sessionCookie || cookie.Name == s.loginCookie {
			continue
		}
		parts = append(parts, (&http.Cookie{Name: cookie.Name, Value: cookie.Value}).String())
	}
	return strings.Join(parts, "; ")
}

func singleCookie(r *http.Request, name string) (string, bool) {
	found := ""
	count := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name != name {
			continue
		}
		count++
		found = cookie.Value
	}
	if count != 1 || found == "" {
		return "", false
	}
	return found, true
}

func newSessionID() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func localReturnPath(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
		return "/"
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return "/"
	}
	return raw
}

func joinPath(base, request string) string {
	base = strings.TrimSuffix(base, "/")
	if base == "" {
		return request
	}
	if !strings.HasPrefix(request, "/") {
		request = "/" + request
	}
	return base + request
}

func forwardedRequestHeader(in http.Header, identityHeader string) http.Header {
	out := make(http.Header, len(in))
	connection := make(map[string]bool)
	for _, value := range in.Values("Connection") {
		for _, token := range strings.Split(value, ",") {
			connection[http.CanonicalHeaderKey(strings.TrimSpace(token))] = true
		}
	}
	hop := map[string]bool{
		"Connection": true, "Proxy-Connection": true, "Keep-Alive": true,
		"Proxy-Authenticate": true, "Proxy-Authorization": true, "Te": true,
		"Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
		"Content-Length": true, "Host": true,
	}
	for name, values := range in {
		canonical := http.CanonicalHeaderKey(name)
		if hop[canonical] || connection[canonical] || strings.EqualFold(canonical, identityHeader) {
			continue
		}
		for _, value := range values {
			out.Add(canonical, value)
		}
	}
	return out
}

func copyResponseHeader(out, in http.Header) {
	connection := make(map[string]bool)
	for _, value := range in.Values("Connection") {
		for _, token := range strings.Split(value, ",") {
			connection[http.CanonicalHeaderKey(strings.TrimSpace(token))] = true
		}
	}
	hop := map[string]bool{
		"Connection": true, "Proxy-Connection": true, "Keep-Alive": true,
		"Proxy-Authenticate": true, "Proxy-Authorization": true, "Te": true,
		"Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
		"Content-Length": true,
	}
	for name, values := range in {
		canonical := http.CanonicalHeaderKey(name)
		if hop[canonical] || connection[canonical] {
			continue
		}
		for _, value := range values {
			out.Add(canonical, value)
		}
	}
}

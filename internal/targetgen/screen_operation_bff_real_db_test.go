package targetgen_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	browserbff "tei/reference/web-composition/browser-bff"
	webcomposition "tei/reference/web-composition/go-host"
)

// The reference BFF test deliberately sits outside the generated app. The
// browser gets the BFF session and CSRF cookies from actual HTTP responses. It
// gets the CSRF token from the BFF's authenticated same-origin endpoint and
// sends it as X-CSRF-Token. The generated app and the existing Host see only
// that browser request; Playwright adds no auth headers or cookies.
func TestTheGeneratedScreenSavesThroughTheReferenceBFFWithBrowserCSRF(t *testing.T) {
	db := realReaderDatabase(t)
	// Observe committed rows through a second independent pool, not the pool
	// used by the Host's executor.
	observerDB := realReaderDatabase(t)
	versionedLineTables(t, db)
	for _, statement := range []string{
		`update public.order_lines set unit_price = 100, row_version = 11 where order_line_id = 1`,
		`update public.order_lines set unit_price = 2, row_version = 7 where order_line_id = 2`,
		`update public.order_lines set unit_price = 5, row_version = 3 where order_line_id = 3`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed the screen operation fixture: %v", err)
		}
	}
	root := screenOperationMaterialWorkspace(t)
	host := startDeclaredHost(t, db, root)
	app := startScreenOperationMaterialApp(t, root, host.URL)
	bffURL := ""
	idp := startSyntheticBFFIdP(t, host, &bffURL)
	bffServer := startBFFForScreenTest(t, host, app, time.Hour, nil, idp.URL+"/authorize")
	bffURL = bffServer.URL

	line3Body := `{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"5"},"expectedVersion":"3"}`
	t.Run("only the BFF-proxied page carries the token marker", func(t *testing.T) {
		selected, _ := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
		directPath := "/?" + url.Values{"order_id": {"1001"}, "selected": {string(selected)}}.Encode()
		body, status := getScreen(t, "http://"+app+directPath)
		if status != http.StatusOK || !strings.Contains(body, `<form class="operation"`) {
			t.Fatalf("direct generated screen status=%d, no operation form", status)
		}
		if strings.Contains(body, `<meta name="tei-csrf-delivery"`) {
			t.Fatal("the direct generated screen carries the BFF-only CSRF delivery marker")
		}
	})
	t.Run("HTTP negative checks do not write", func(t *testing.T) {
		before := snapshotLines(t, observerDB)
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		client := tlsJarClient(bffServer, jar)
		loginBFFForTest(t, client, bffURL, host.token(t, "editor", host.Key))
		editorCookies := jarCookies(t, jar, bffURL)
		sessionValue := cookieNamed(t, editorCookies, "__Host-tei-bff-session")
		csrfValue := cookieNamed(t, editorCookies, "tei-csrf")
		token := bffTokenForTest(t, client, bffURL)
		allCookies := "__Host-tei-bff-session=" + sessionValue + "; tei-csrf=" + csrfValue
		raw := rawBFFClient(bffServer)

		post := func(cookieHeader string, headers ...string) (int, hostAnswer) {
			t.Helper()
			req, err := http.NewRequest(http.MethodPost, bffURL+host.Route, strings.NewReader(line3Body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if cookieHeader != "" {
				req.Header.Set("Cookie", cookieHeader)
			}
			for _, value := range headers {
				req.Header.Add("X-CSRF-Token", value)
			}
			resp, err := raw.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			rawBody, _ := io.ReadAll(resp.Body)
			var answer hostAnswer
			_ = json.Unmarshal(rawBody, &answer)
			return resp.StatusCode, answer
		}

		cases := []struct {
			name    string
			cookies string
			headers []string
		}{
			{name: "missing CSRF header", cookies: allCookies},
			{name: "duplicate CSRF header", cookies: allCookies, headers: []string{token, token}},
			{name: "missing CSRF cookie", cookies: "__Host-tei-bff-session=" + sessionValue, headers: []string{token}},
			{name: "missing both CSRF values", cookies: "__Host-tei-bff-session=" + sessionValue},
		}
		for _, tc := range cases {
			status, answer := post(tc.cookies, tc.headers...)
			if status != http.StatusForbidden || answer.Status != "rejected" || answer.Code != "HOST_REFUSED" {
				t.Fatalf("%s: status=%d answer=%+v; want Host refusal 403 HOST_REFUSED", tc.name, status, answer)
			}
			if got := snapshotLines(t, observerDB); !reflect.DeepEqual(got, before) {
				t.Fatalf("%s changed the database:\nbefore=%v\nafter=%v", tc.name, before, got)
			}
		}

		// The same valid CSRF proof is bound to the currently verified Principal.
		// Present it with a viewer's valid session; the Host must refuse before
		// authorization or the change, and the stored row must stay as it was.
		viewerJar, _ := cookiejar.New(nil)
		viewerClient := tlsJarClient(bffServer, viewerJar)
		loginBFFForTest(t, viewerClient, bffURL, host.token(t, "viewer", host.Key))
		viewerSession := cookieNamed(t, jarCookies(t, viewerJar, bffURL), "__Host-tei-bff-session")
		status, answer := post("__Host-tei-bff-session="+viewerSession+"; tei-csrf="+csrfValue, token)
		if status != http.StatusForbidden || answer.Code != "HOST_REFUSED" {
			t.Fatalf("wrong-principal token: status=%d answer=%+v; want 403 HOST_REFUSED", status, answer)
		}
		if got := snapshotLines(t, observerDB); !reflect.DeepEqual(got, before) {
			t.Fatalf("wrong-principal token changed the database:\nbefore=%v\nafter=%v", before, got)
		}

		// Logging in again for the same principal replaces the session cookie and
		// the issued CSRF cookie/token. An old tab has the old token with the new
		// cookies, so the Host sees a principal match but a signature mismatch.
		loginBFFForTest(t, client, bffURL, host.token(t, "editor", host.Key))
		newToken := bffTokenForTest(t, client, bffURL)
		if newToken == token {
			t.Fatal("a fresh login did not rotate the CSRF token")
		}
		status, answer = post(bffJarCookieHeader(t, jar, bffURL), token)
		if status != http.StatusForbidden || answer.Code != "HOST_REFUSED" {
			t.Fatalf("old tab token after re-login: status=%d answer=%+v; want 403 HOST_REFUSED", status, answer)
		}
		if got := snapshotLines(t, observerDB); !reflect.DeepEqual(got, before) {
			t.Fatalf("re-login stale token changed the database:\nbefore=%v\nafter=%v", before, got)
		}

		// Logout itself needs the CSRF proof. Once it succeeds, neither the token
		// endpoint nor an old loaded tab can reach the generated app.
		logout := func(withToken bool) int {
			t.Helper()
			req, _ := http.NewRequest(http.MethodPost, bffURL+"/_bff/logout", nil)
			if withToken {
				req.Header.Set("X-CSRF-Token", newToken)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			return resp.StatusCode
		}
		if got := logout(false); got != http.StatusForbidden {
			t.Fatalf("logout without CSRF proof=%d, want 403", got)
		}
		if got := logout(true); got != http.StatusSeeOther {
			t.Fatalf("logout with CSRF proof=%d, want 303", got)
		}
		req, _ := http.NewRequest(http.MethodGet, bffURL+"/_bff/csrf-token", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("token after logout=%d, want 401", resp.StatusCode)
		}
		if got := snapshotLines(t, observerDB); !reflect.DeepEqual(got, before) {
			t.Fatalf("logout checks changed the database:\nbefore=%v\nafter=%v", before, got)
		}
	})

	// A short BFF session TTL is independent of the still-valid ID token. The
	// expired browser session must be refused before the Host is reached.
	t.Run("expired BFF session does not write", func(t *testing.T) {
		before := snapshotLines(t, observerDB)
		now := time.Now()
		short := startBFFForScreenTest(t, host, app, time.Minute, func() time.Time { return now }, idp.URL+"/authorize")
		jar, _ := cookiejar.New(nil)
		client := tlsJarClient(short, jar)
		loginBFFForTest(t, client, short.URL, host.token(t, "editor", host.Key))
		token := bffTokenForTest(t, client, short.URL)
		now = now.Add(2 * time.Minute)
		req, _ := http.NewRequest(http.MethodPost, short.URL+host.Route, strings.NewReader(line3Body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expired BFF session POST=%d, want 401", resp.StatusCode)
		}
		if got := snapshotLines(t, observerDB); !reflect.DeepEqual(got, before) {
			t.Fatalf("expired BFF session changed the database:\nbefore=%v\nafter=%v", before, got)
		}
	})

	t.Run("real Chrome normal path and negative cases", func(t *testing.T) {
		playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
		if playwrightRoot == "" {
			t.Skip("TEI_PLAYWRIGHT_ROOT is unset; reference browser handoff not observed")
		}
		browser := screenBrowserBinary(t)
		if browser == "" {
			t.Skip("no browser binary; reference browser handoff not observed")
		}
		node, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not available; reference browser handoff not observed")
		}
		attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Another origin</title></head><body><h1>Another origin</h1><p id="attacker">No authenticated browser context belongs to this origin.</p></body></html>`)
		}))
		t.Cleanup(attacker.Close)
		attackerURL := strings.Replace(attacker.URL, "://127.0.0.1:", "://localhost:", 1)
		tokenJSON, _ := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
		pagePath := "/?" + url.Values{"order_id": {"1001"}, "selected": {string(tokenJSON)}}.Encode()
		input, _ := json.Marshal(map[string]any{
			"bff": bffURL, "idp": idp.URL, "pagePath": pagePath,
			"attacker":            attackerURL,
			"expectRereadRefresh": os.Getenv("TEI_BFF_EXPECT_REREAD_REFRESH") == "1",
			"browser":             browser, "playwrightRoot": playwrightRoot,
		})
		command := exec.Command(node, filepath.Join("testdata", "screen_operation_bff_browser.mjs"))
		command.Env = append(os.Environ(), "TEI_SCREEN_OPERATION_BFF_INPUT="+string(input))
		var stdout, stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("real-browser BFF observation failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		var report struct {
			Checks []struct {
				Name string `json:"name"`
				OK   bool   `json:"ok"`
			} `json:"checks"`
			PageErrors     []string `json:"pageErrors"`
			Failure        string   `json:"failure"`
			OperationPosts []string `json:"operationPosts"`
			TokenRequests  int      `json:"tokenRequests"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("browser adapter returned invalid JSON: %v\n%s", err, stdout.String())
		}
		if report.Failure != "" || len(report.PageErrors) != 0 {
			t.Fatalf("browser observation failed: %s %v", report.Failure, report.PageErrors)
		}
		if len(report.Checks) == 0 {
			t.Fatal("browser adapter reported no checks")
		}
		for _, check := range report.Checks {
			if !check.OK {
				t.Fatalf("browser check failed: %s", check.Name)
			}
		}
		t.Logf("%d browser checks passed; %d token reads; operation POST paths=%v",
			len(report.Checks), report.TokenRequests, report.OperationPosts)
		if report.TokenRequests == 0 {
			t.Fatal("the browser never read the authenticated CSRF token endpoint")
		}
		// The successful writes are 25/v4 and 26/v5; every later write attempt
		// through the BFF was independently refused.
		if got := snapshotLines(t, observerDB); !strings.Contains(strings.Join(got, "\n"), "3|1001|") ||
			!strings.Contains(strings.Join(got, "\n"), "|26.00|") || !strings.Contains(strings.Join(got, "\n"), "|v5") {
			t.Fatalf("final database does not show only the two successful writes: %v", got)
		}
		assertScreenOperationDB(t, observerDB, 3, "26", 5)
	})

	t.Run("known limitation: Host alone does not bind CSRF to a BFF session instance", func(t *testing.T) {
		// BFF session A is ended by logout. A new BFF session B for the same
		// external subject exists and a valid ID token for that principal is
		// available. BFF's normal path would now use B's new cookie and token.
		//
		// If the old session A's signed CSRF cookie/token are instead presented
		// directly to Host together with a valid ID token for the same principal,
		// the existing Host verifies the Principal and HMAC only and accepts it.
		// This records the documented Principal-vs-session-instance boundary; it
		// is not a successful BFF/browser path and the BFF session remains ended.
		jarA, _ := cookiejar.New(nil)
		clientA := tlsJarClient(bffServer, jarA)
		editorToken := host.token(t, "editor", host.Key)
		loginBFFForTest(t, clientA, bffURL, editorToken)
		oldCSRF := cookieNamed(t, jarCookies(t, jarA, bffURL), "tei-csrf")
		oldToken := bffTokenForTest(t, clientA, bffURL)
		logoutReq, _ := http.NewRequest(http.MethodPost, bffURL+"/_bff/logout", nil)
		logoutReq.Header.Set("X-CSRF-Token", oldToken)
		logoutResp, err := clientA.Do(logoutReq)
		if err != nil {
			t.Fatal(err)
		}
		logoutResp.Body.Close()
		if logoutResp.StatusCode != http.StatusSeeOther {
			t.Fatalf("old BFF session logout=%d, want 303", logoutResp.StatusCode)
		}
		jarB, _ := cookiejar.New(nil)
		clientB := tlsJarClient(bffServer, jarB)
		loginBFFForTest(t, clientB, bffURL, editorToken)
		if bffTokenForTest(t, clientB, bffURL) == oldToken {
			t.Fatal("the same-principal replacement BFF session reused the old CSRF token")
		}

		var price string
		var version int
		if err := observerDB.QueryRow(`select unit_price::text, row_version from public.order_lines where order_line_id=3`).Scan(&price, &version); err != nil {
			t.Fatal(err)
		}
		revision, _ := json.Marshal(host.Revision)
		body := fmt.Sprintf(`{"order_line_id":"3","unit_price":"27","expected":{"unit_price":%q},"expectedVersion":"%d","workspaceRevision":%s}`, price, version, revision)
		direct, _ := http.NewRequest(http.MethodPost, host.URL+host.Route, strings.NewReader(body))
		direct.Header.Set("Content-Type", "application/json")
		direct.Header.Set("Cookie", "tei-csrf="+oldCSRF)
		direct.Header.Set("X-CSRF-Token", oldToken)
		direct.Header.Set(hostHeader, editorToken)
		resp, err := http.DefaultClient.Do(direct)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var answer hostAnswer
		_ = json.NewDecoder(resp.Body).Decode(&answer)
		if resp.StatusCode != http.StatusOK || answer.Status != "applied" {
			t.Fatalf("direct Host with old principal pair: status=%d answer=%+v; documented limitation not reproduced", resp.StatusCode, answer)
		}
		assertScreenOperationDB(t, observerDB, 3, "27", version+1)
	})
}

func startBFFForScreenTest(t *testing.T, host hostWorld, app string, ttl time.Duration, now func() time.Time, authorizeURL string) *httptest.Server {
	t.Helper()
	upstream, err := url.Parse("http://" + app)
	if err != nil {
		t.Fatal(err)
	}
	authorize, err := url.Parse(authorizeURL)
	if err != nil || authorize.Scheme == "" || authorize.Host == "" {
		t.Fatalf("parse synthetic IdP authorize URL %q: %v", authorizeURL, err)
	}
	public, ok := host.Key.Public().(ed25519.PublicKey)
	if !ok {
		t.Fatal("host signing key is not Ed25519")
	}
	server, err := browserbff.New(browserbff.Config{
		Upstream:     upstream,
		AuthorizeURL: authorize,
		VerifyToken: oidclogin.Config{
			ProviderID: hostProvider, ExpectedIssuer: hostIssuer, ClientID: hostClientID,
			ClockSkew: 30 * time.Second,
			Keys:      []oidcjws.Key{{Kid: "k1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return "principal-" + identity.Subject, nil
		},
		CSRF:           webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("k"), 32)},
		IdentityHeader: hostHeader,
		SessionTTL:     ttl,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("compose the reference BFF: %v", err)
	}
	serverHTTP := httptest.NewTLSServer(server)
	serverHTTP.Config.ErrorLog = log.New(io.Discard, "", 0)
	t.Cleanup(serverHTTP.Close)
	return serverHTTP
}

func startSyntheticBFFIdP(t *testing.T, host hostWorld, bffURL *string) *httptest.Server {
	t.Helper()
	tokens := map[string]string{
		"editor": host.token(t, "editor", host.Key),
		"viewer": host.token(t, "viewer", host.Key),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/authorize" {
			http.NotFound(w, r)
			return
		}
		state := r.URL.Query().Get("state")
		if state == "" || *bffURL == "" {
			http.Error(w, "missing login state", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="referrer" content="origin"><title>Synthetic IdP</title></head><body><h1>Synthetic IdP</h1><p>Choose a test subject. This is a test form, not an OIDC provider.</p>`)
		for _, subject := range []string{"editor", "viewer"} {
			_, _ = fmt.Fprintf(w, `<form method="post" action="%s/_bff/login"><input type="hidden" name="state" value="%s"><input type="hidden" name="id_token" value="%s"><button id="login-%s" type="submit">Sign in as %s</button></form>`,
				html.EscapeString(strings.TrimRight(*bffURL, "/")), html.EscapeString(state),
				html.EscapeString(tokens[subject]), html.EscapeString(subject), html.EscapeString(subject))
		}
		_, _ = fmt.Fprint(w, `</body></html>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func tlsJarClient(server *httptest.Server, jar http.CookieJar) *http.Client {
	base := server.Client()
	return &http.Client{
		Transport: base.Transport,
		Jar:       jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func rawBFFClient(server *httptest.Server) *http.Client {
	base := server.Client()
	return &http.Client{
		Transport: base.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func loginBFFForTest(t *testing.T, client *http.Client, bffURL, idToken string) {
	t.Helper()
	start, err := client.Get(bffURL + "/_bff/login/start?return_to=" + url.QueryEscape("/"))
	if err != nil {
		t.Fatal(err)
	}
	start.Body.Close()
	if start.StatusCode != http.StatusSeeOther {
		t.Fatalf("BFF login start=%d, want 303", start.StatusCode)
	}
	authorize, err := url.Parse(start.Header.Get("Location"))
	if err != nil || authorize.Scheme == "" || authorize.Host == "" {
		t.Fatalf("BFF login start location=%q", start.Header.Get("Location"))
	}
	state := authorize.Query().Get("state")
	if state == "" {
		t.Fatalf("BFF login start did not include state: %q", start.Header.Get("Location"))
	}
	body := url.Values{"id_token": {idToken}, "state": {state}}.Encode()
	req, err := http.NewRequest(http.MethodPost, bffURL+"/_bff/login", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", authorize.Scheme+"://"+authorize.Host)
	req.Header.Set("Referer", authorize.String())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("BFF login=%d, want 303", resp.StatusCode)
	}
}

func bffTokenForTest(t *testing.T, client *http.Client, bffURL string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, bffURL+"/_bff/csrf-token", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var delivery struct{ Header, Token string }
	if err := json.NewDecoder(resp.Body).Decode(&delivery); err != nil {
		t.Fatalf("read BFF CSRF token: %v", err)
	}
	if resp.StatusCode != http.StatusOK || delivery.Header == "" || delivery.Token == "" {
		t.Fatalf("BFF CSRF token response: status=%d delivery=%+v", resp.StatusCode, delivery)
	}
	return delivery.Token
}

func jarCookies(t *testing.T, jar http.CookieJar, bffURL string) []*http.Cookie {
	t.Helper()
	parsed, err := url.Parse(bffURL)
	if err != nil {
		t.Fatal(err)
	}
	return jar.Cookies(parsed)
}

func cookieNamed(t *testing.T, cookies []*http.Cookie, name string) string {
	t.Helper()
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	t.Fatalf("cookie %s not in jar: %v", name, cookies)
	return ""
}

func bffJarCookieHeader(t *testing.T, jar http.CookieJar, bffURL string) string {
	t.Helper()
	parts := []string{}
	for _, cookie := range jarCookies(t, jar, bffURL) {
		parts = append(parts, cookie.Name+"="+cookie.Value)
	}
	return strings.Join(parts, "; ")
}

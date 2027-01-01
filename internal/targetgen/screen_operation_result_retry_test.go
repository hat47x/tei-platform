package targetgen_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"tei/internal/command"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	screenOperationRetryAllow int32 = iota
	screenOperationRetryDenied
	screenOperationRetryUnavailable
)

// screenOperationRetryAuthorizer is the per-target decision the Command
// Invoker consults, separately from the Host's outer Action authorizer. The
// browser retry test changes it after the first attempt has committed.
type screenOperationRetryAuthorizer struct {
	mode atomic.Int32
}

func (a *screenOperationRetryAuthorizer) set(mode int32) { a.mode.Store(mode) }

func (a *screenOperationRetryAuthorizer) Authorize(context.Context, command.Request) error {
	switch a.mode.Load() {
	case screenOperationRetryDenied:
		return errors.New("fixture: the subject is not authorized for this target")
	case screenOperationRetryUnavailable:
		return fmt.Errorf("%w: fixture: the target permission store is unavailable", webcomposition.ErrTargetPermissionUnavailable)
	default:
		return nil
	}
}

type screenOperationRetryAttempt struct {
	Status     int    `json:"status"`
	Code       string `json:"code"`
	Stage      string `json:"stage"`
	RemoteAddr string `json:"remoteAddr,omitempty"`
}

// screenOperationRetryProxy is a real HTTP hop in front of the generated app.
// For the first operation POST it reads the app's complete answer (so the
// Host has already committed), changes the Host's next authorization decision,
// and answers the browser with 421 Misdirected Request and Connection: close.
// Chromium's transport, not the page script, transparently retries the same
// POST once on another connection.
type screenOperationRetryProxy struct {
	target            *url.URL
	client            *http.Client
	server            *httptest.Server
	afterFirstApplied func()

	mu        sync.Mutex
	firstTake bool
	attempts  []screenOperationRetryAttempt
	proxyErr  string
}

// screenOperationHostReplyObserver is a transparent hop between the generated
// app and the Host. It records the actual Host status and operation answer for
// each POST; the app may conservatively map a Host 5xx to its own 502 unknown.
// With blankRetry it drops the body of the second answer, as a gateway would.
type screenOperationHostReplyObserver struct {
	server     *httptest.Server
	blankRetry bool
	mu         sync.Mutex
	posts      []screenOperationRetryAttempt
}

func newScreenOperationHostReplyObserver(t *testing.T, hostURL string) *screenOperationHostReplyObserver {
	t.Helper()
	target, err := url.Parse(hostURL)
	if err != nil {
		t.Fatal(err)
	}
	o := &screenOperationHostReplyObserver{}
	reverse := httputil.NewSingleHostReverseProxy(target)
	reverse.ModifyResponse = func(response *http.Response) error {
		if response.Request.Method != http.MethodPost {
			return nil
		}
		raw, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return err
		}
		o.mu.Lock()
		if o.blankRetry && len(o.posts) == 1 {
			raw = nil
			response.ContentLength = 0
			response.Header.Set("Content-Length", "0")
		}
		var answer struct {
			Status string `json:"status"`
			Code   string `json:"code"`
		}
		_ = json.Unmarshal(raw, &answer)
		o.posts = append(o.posts, screenOperationRetryAttempt{Status: response.StatusCode, Code: answer.Code, Stage: "host-answer"})
		o.mu.Unlock()
		response.Body = io.NopCloser(bytes.NewReader(raw))
		return nil
	}
	o.server = httptest.NewServer(reverse)
	t.Cleanup(o.server.Close)
	return o
}

func (o *screenOperationHostReplyObserver) URL() string { return o.server.URL }

func (o *screenOperationHostReplyObserver) snapshot() []screenOperationRetryAttempt {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]screenOperationRetryAttempt(nil), o.posts...)
}

func newScreenOperationRetryProxy(t *testing.T, app string, afterFirstApplied func()) *screenOperationRetryProxy {
	t.Helper()
	target, err := url.Parse("http://" + app)
	if err != nil {
		t.Fatal(err)
	}
	p := &screenOperationRetryProxy{
		target: target,
		client: &http.Client{
			Transport: &http.Transport{Proxy: nil, DisableCompression: true},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		afterFirstApplied: afterFirstApplied,
	}
	p.server = httptest.NewServer(http.HandlerFunc(p.serveHTTP))
	t.Cleanup(func() {
		p.server.Close()
		p.client.CloseIdleConnections()
	})
	return p
}

func (p *screenOperationRetryProxy) URL() string { return p.server.URL }

func (p *screenOperationRetryProxy) snapshot() ([]screenOperationRetryAttempt, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]screenOperationRetryAttempt(nil), p.attempts...), p.proxyErr
}

func (p *screenOperationRetryProxy) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		p.mu.Lock()
		take := !p.firstTake
		if take {
			p.firstTake = true
		}
		p.mu.Unlock()
		if take {
			p.retryFirstPost(w, r)
			return
		}
	}
	p.forward(w, r)
}

func (p *screenOperationRetryProxy) requestForUpstream(r *http.Request, body []byte) (*http.Request, error) {
	out, err := http.NewRequestWithContext(r.Context(), r.Method, p.target.Scheme+"://"+p.target.Host+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.Header = r.Header.Clone()
	for _, name := range []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		out.Header.Del(name)
	}
	out.ContentLength = int64(len(body))
	out.Host = p.target.Host
	return out, nil
}

func (p *screenOperationRetryProxy) retryFirstPost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		p.fail(w, "read browser request: "+err.Error())
		return
	}
	out, err := p.requestForUpstream(r, body)
	if err != nil {
		p.fail(w, "build upstream request: "+err.Error())
		return
	}
	response, err := p.client.Do(out)
	if err != nil {
		p.fail(w, "first upstream POST: "+err.Error())
		return
	}
	raw, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		p.fail(w, "read first upstream response: "+readErr.Error())
		return
	}
	var answer struct {
		Status string `json:"status"`
		Code   string `json:"code"`
	}
	_ = json.Unmarshal(raw, &answer)
	p.mu.Lock()
	p.attempts = append(p.attempts, screenOperationRetryAttempt{Status: response.StatusCode, Code: answer.Code, Stage: "first-attempt-committed-before-browser-421", RemoteAddr: r.RemoteAddr})
	p.mu.Unlock()
	if response.StatusCode != http.StatusOK || answer.Status != "applied" {
		p.fail(w, fmt.Sprintf("first upstream POST was not an applied answer: status=%d body=%s", response.StatusCode, string(raw)))
		return
	}
	p.afterFirstApplied()
	w.Header().Set("Connection", "close")
	http.Error(w, "the connection is no longer current; retry on a new connection", http.StatusMisdirectedRequest)
}

func (p *screenOperationRetryProxy) forward(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		p.fail(w, "read browser request: "+err.Error())
		return
	}
	out, err := p.requestForUpstream(r, body)
	if err != nil {
		p.fail(w, "build upstream request: "+err.Error())
		return
	}
	response, err := p.client.Do(out)
	if err != nil {
		p.fail(w, "upstream request: "+err.Error())
		return
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		p.fail(w, "read upstream response: "+err.Error())
		return
	}
	if r.Method == http.MethodPost {
		var answer struct {
			Status string `json:"status"`
			Code   string `json:"code"`
		}
		_ = json.Unmarshal(raw, &answer)
		p.mu.Lock()
		p.attempts = append(p.attempts, screenOperationRetryAttempt{Status: response.StatusCode, Code: answer.Code, Stage: "forwarded", RemoteAddr: r.RemoteAddr})
		p.mu.Unlock()
	}
	for name, values := range response.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(raw)
}

func (p *screenOperationRetryProxy) fail(w http.ResponseWriter, message string) {
	p.mu.Lock()
	p.proxyErr = message
	p.mu.Unlock()
	http.Error(w, message, http.StatusBadGateway)
}

// The browser, not the page script, retries a POST that Chromium sees as
// retryable. The first attempt has already committed and the second is then
// denied or temporarily unavailable. The screen must not turn the first
// commit into "nothing was written", must offer no resend, and a refresh must
// remain a GET. Real generated app, Host, PostgreSQL and Chrome are used; the
// test controls the per-target authorization decision and the HTTP retry
// signal, not the generated operation answer.
func TestTheGeneratedScreenDoesNotConfirmNoWriteAfterTheBrowserRetriesAPost(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; a browser auto-retry is not observed")
	}
	browser := screenBrowserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; a browser auto-retry is not observed")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; a browser auto-retry is not observed")
	}

	cases := []struct {
		name             string
		mode             int32
		blankRetry       bool
		hostStatus       int
		hostCode         string
		browserStatus    int
		browserCode      string
		expectedCategory string
		expectedWrite    string
	}{
		{
			name: "per-target-denied-on-retry", mode: screenOperationRetryDenied,
			hostStatus: http.StatusForbidden, hostCode: "COMMAND_UNAUTHORIZED",
			browserStatus: http.StatusForbidden, browserCode: "COMMAND_UNAUTHORIZED",
			expectedCategory: "known-rejection", expectedWrite: "not-established",
		},
		{
			name: "temporary-permission-unavailable-on-retry", mode: screenOperationRetryUnavailable,
			hostStatus: http.StatusServiceUnavailable, hostCode: "TARGET_PERMISSION_UNAVAILABLE",
			// The Host says it refused the retry before the change. That settles
			// the retry, not the first attempt, so no write is ruled out.
			browserStatus: http.StatusServiceUnavailable, browserCode: "TARGET_PERMISSION_UNAVAILABLE",
			expectedCategory: "known-rejection", expectedWrite: "not-established",
		},
		{
			name: "unexplained-unavailable-on-retry", mode: screenOperationRetryUnavailable, blankRetry: true,
			hostStatus:    http.StatusServiceUnavailable,
			browserStatus: http.StatusBadGateway, browserCode: "HOST_OUTCOME_UNKNOWN",
			expectedCategory: "outcome-unknown", expectedWrite: "unknown",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := realReaderDatabase(t)
			versionedLineTables(t, db)
			if _, err := db.Exec(`update public.order_lines set unit_price = 5, row_version = 3 where order_line_id = 3`); err != nil {
				t.Fatal(err)
			}
			root := screenOperationMaterialWorkspace(t)
			host := startDeclaredHost(t, db, root)
			hostObserver := newScreenOperationHostReplyObserver(t, host.URL)
			hostObserver.blankRetry = tc.blankRetry
			app := startScreenOperationMaterialApp(t, root, hostObserver.URL())
			proxy := newScreenOperationRetryProxy(t, app, func() {
				host.CommandAuthorizer.set(tc.mode)
			})

			principal := webcomposition.Principal{
				ProviderID: hostProvider, Issuer: hostIssuer, Subject: "editor", PrincipalID: "principal-editor",
			}
			issued, err := host.csrf.Issue(principal)
			if err != nil {
				t.Fatal(err)
			}
			tokenJSON, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
			if err != nil {
				t.Fatal(err)
			}
			pageURL := proxy.URL() + "/?order_id=1001&selected=" + url.QueryEscape(string(tokenJSON))
			input := map[string]any{
				"base": proxy.URL(), "url": pageURL,
				"browser": browser, "playwrightRoot": playwrightRoot,
				"headers": map[string]string{
					hostHeader:     host.token(t, "editor", host.Key),
					"X-CSRF-Token": issued.Token,
				},
				"cookie":           map[string]string{"name": issued.Cookie.Name, "value": issued.Cookie.Value},
				"expectedCategory": tc.expectedCategory, "expectedWrite": tc.expectedWrite,
			}
			inputRaw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			command := exec.Command(node, filepath.Join("testdata", "screen_operation_result_retry_browser.mjs"))
			command.Env = append(os.Environ(), "TEI_SCREEN_OPERATION_BROWSER_INPUT="+string(inputRaw))
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			runErr := command.Run()
			if runErr != nil {
				attempts, proxyErr := proxy.snapshot()
				t.Fatalf("real-browser auto-retry observation failed: %v\nstdout:\n%s\nstderr:\n%s\nproxy attempts=%+v proxyErr=%q",
					runErr, stdout.String(), stderr.String(), attempts, proxyErr)
			}
			var report struct {
				Checks []struct {
					Name string
					OK   bool
				}
				PageErrors  []string
				Failure     string
				JSPostCalls int
				Result      map[string]any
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
			if report.JSPostCalls != 1 {
				t.Fatalf("the page script issued %d POST fetch calls, want exactly 1", report.JSPostCalls)
			}
			attempts, proxyErr := proxy.snapshot()
			if proxyErr != "" {
				t.Fatal("proxy error: " + proxyErr)
			}
			if len(attempts) != 2 {
				t.Fatalf("the browser made %d POST attempts to the generated app, want 2: %+v", len(attempts), attempts)
			}
			if attempts[0].Status != http.StatusOK || attempts[0].Code != "" {
				t.Fatalf("first POST should have committed upstream, got %+v", attempts[0])
			}
			if attempts[1].Status != tc.browserStatus || attempts[1].Code != tc.browserCode {
				t.Fatalf("browser-facing retry answer = %+v, want status %d code %q",
					attempts[1], tc.browserStatus, tc.browserCode)
			}
			hostPosts := hostObserver.snapshot()
			if len(hostPosts) != 2 {
				t.Fatalf("Host received %d POSTs, want first write plus one browser retry: %+v", len(hostPosts), hostPosts)
			}
			if hostPosts[0].Status != http.StatusOK || hostPosts[0].Code != "" {
				t.Fatalf("Host first POST = %+v, want 200 applied", hostPosts[0])
			}
			if hostPosts[1].Status != tc.hostStatus || hostPosts[1].Code != tc.hostCode {
				t.Fatalf("Host retry answer = %+v, want status %d code %q",
					hostPosts[1], tc.hostStatus, tc.hostCode)
			}
			if reached := host.Reached.Load(); reached != 2 {
				t.Fatalf("Host reached the operation boundary %d times, want first write plus retried authorization decision = 2", reached)
			}
			var price string
			var version int
			if err := db.QueryRow(`select unit_price::text, row_version from public.order_lines where order_line_id = 3`).Scan(&price, &version); err != nil {
				t.Fatal(err)
			}
			if strings.TrimRight(strings.TrimRight(price, "0"), ".") != "42" || version != 4 {
				t.Fatalf("after the retried response the row is price=%s version=%d, want 42/4 (written once, by the first attempt)", price, version)
			}
		})
	}
}

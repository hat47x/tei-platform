//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The browser stops between lookups. Change only the relay or the test data
// across a reload and then a new tab on a different order with no form.
func checkWriterRecovery(t *testing.T, p *writerProbe) {
	t.Helper()
	before := p.attempts.Load()
	p.drop.Store(true)
	credentials := func(h http.Header) map[string]any {
		headers := map[string]string{}
		for name := range h {
			if !strings.EqualFold(name, "Cookie") {
				headers[name] = h.Get(name)
			}
		}
		cookies := map[string]string{}
		for _, c := range (&http.Request{Header: h}).Cookies() {
			cookies[c.Name] = c.Value
		}
		return map[string]any{"headers": headers, "cookies": cookies}
	}
	timeout := 2 * time.Minute
	if p.oidc != nil {
		timeout = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", "writer_recovery.mjs"))
	// Do not pass database credentials, provider configuration or test
	// passwords in the environment inherited by Node and Chromium.
	cmd.Env = []string{}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "XDG_RUNTIME_DIR", "TEI_PLAYWRIGHT_ROOT", "TEI_BROWSER_BINARY"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	send := func(value any) {
		t.Helper()
		if err := json.NewEncoder(input).Encode(value); err != nil {
			t.Fatal(err)
		}
	}
	initial := map[string]any{"url": p.appURL, "route": p.route, "rebound": p.reboundHost != ""}
	if p.oidc != nil {
		initial["oidc"], initial["initial"], initial["peer"] = p.oidc, "editor", "viewer"
	} else {
		initial["initial"], initial["peer"] = credentials(p.headers), credentials(p.peerHeaders)
	}
	send(initial)
	events := json.NewDecoder(output)
	var attempt string
	read := func(phase string) {
		t.Helper()
		var event struct{ Phase, Attempt string }
		if err := events.Decode(&event); err != nil || event.Phase != phase {
			t.Fatalf("browser at %q, want %q: %v", event.Phase, phase, err)
		}
		if attempt == "" {
			attempt = event.Attempt
		}
		if event.Attempt != attempt || !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(attempt) {
			t.Fatal("browser did not preserve its save attempt")
		}
		if p.attempts.Load() != before+1 || p.dropped.Load() != 1 {
			t.Fatal("missing save, retry, or response not dropped")
		}
		p.assertDB(2)
	}
	read("lost")
	p.drop.Store(false)
	t.Log("browser: one POST, applied reply dropped, HTTP 502 HOST_OUTCOME_UNKNOWN; reload shows 35/v3, still unknown")
	const record = "select to_jsonb(r)::text from public.tei_update_receipts r where operation_id=$1"
	var saved string
	if err := p.selectedDB.QueryRow(record, attempt).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	var acknowledged string
	if err := p.selectedDB.QueryRow(`select (to_jsonb(r) || '{"pending_owner":null}'::jsonb)::text
		from public.tei_update_receipts r where operation_id=$1 and pending_owner is not null`, attempt).Scan(&acknowledged); err != nil {
		t.Fatalf("the committed save must be discoverable before any lookup: %v", err)
	}
	// Use the whole stored row, including timestamp and payload, as the
	// counterexample. No reconstruction of the Host's binding in this test.
	insert := func(db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("insert into public.tei_update_receipts select * from jsonb_populate_record(null::public.tei_update_receipts,$1::jsonb)", saved); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(db *sql.DB) {
		t.Helper()
		var deleted string
		if err := db.QueryRow("delete from public.tei_update_receipts r where operation_id=$1 returning to_jsonb(r)::text", attempt).Scan(&deleted); err != nil || deleted != saved {
			t.Fatalf("expected identical receipt: %v", err)
		}
	}
	expectedReceipt := saved
	expect := func(db *sql.DB, present bool) {
		t.Helper()
		var got string
		err := db.QueryRow(record, attempt).Scan(&got)
		if !present && err == sql.ErrNoRows {
			return
		}
		if !present || err != nil || got != expectedReceipt {
			t.Fatalf("unexpected receipt, want present=%v: %v", present, err)
		}
	}
	checkHost := func(phase, want string) {
		t.Helper()
		select {
		case got := <-p.lookupResults:
			if strings.TrimSpace(got) != want {
				t.Fatalf("%s: Host answered %q, want %q", phase, got, want)
			}
		default:
			t.Fatalf("%s: lookup never reached Host", phase)
		}
	}
	lookup := func(phase, want string, original, other bool) {
		t.Helper()
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
		send(phase)
		read(phase)
		checkHost(phase, want)
		t.Logf("browser: %s, Host %s, selected/other receipt present=%t/%t, no save retry", phase, want, original, other)
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
	}
	if p.oidc == nil {
		// Replay neither the update nor its current version. Each negative probe
		// asks the real generated endpoint for a differently bound attempt.
		for _, change := range []struct{ field, value string }{
			{"unit_price", "36"}, {"expectedVersion", "3"}, {"expected", "26"},
		} {
			body := map[string]any{"order_line_id": "3", "unit_price": "35", "expectedVersion": "2", "expected": map[string]string{"unit_price": "25"}}
			if change.field == "expected" {
				body["expected"] = map[string]string{"unit_price": change.value}
			} else {
				body[change.field] = change.value
			}
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r, err := http.NewRequestWithContext(ctx, "POST", p.appURL+p.route+"/result", strings.NewReader(string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			r.Header = p.headers.Clone()
			r.Header.Set("X-Tei-Attempt", attempt)
			r.Header.Set("X-Tei-Lookup", "1")
			response, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			select {
			case status := <-p.lookupResults:
				if response.StatusCode != 502 || status != "409 LOOKUP_NOT_RECORDED" {
					t.Fatalf("altered %s confirmed or wrong refusal: %s / %s", change.field, response.Status, status)
				}
			default:
				t.Fatal("altered input did not reach Host")
			}
			p.assertDB(2)
			t.Logf("changed %s with same attempt refused", change.field)
		}
	}
	p.target.Store(p.otherHost)
	lookup("same-tab", "409 WRITER_MISMATCH", true, false)
	p.target.Store(p.outOfScopeHost)
	lookup("same-tab-scope", "403 TARGET_OUT_OF_SCOPE", true, false)
	p.target.Store(p.otherHost)
	lookup("other", "409 WRITER_MISMATCH", true, false)
	t.Log("browser: closed original tab, resumed the same attempt on order 1002 without a form or plaintext business input")
	insert(p.otherDB)
	lookup("copy", "409 WRITER_MISMATCH", true, true)
	// A valid deployment of the original writer against a different database
	// passes the route check. Its identical receipt must still be insufficient.
	if p.reboundHost != "" {
		p.target.Store(p.reboundHost)
		lookup("rebound", "409 LOOKUP_NOT_RECORDED", true, true)
	}
	p.target.Store(p.selectedHost)
	remove(p.selectedDB)
	lookup("missing", "409 LOOKUP_NOT_RECORDED", false, true)
	insert(p.selectedDB)
	remove(p.otherDB)
	// Preserve the stored identity, owner and result. Only the request used
	// to recover the original input is changed to another valid unit price.
	const alterPrice = `update public.tei_update_receipts r
		set resume_request=convert_to(jsonb_set(convert_from(resume_request,'UTF8')::jsonb,
			'{unit_price}', '"36"'::jsonb, false)::text,'UTF8')
		where operation_id=$1 and convert_from(resume_request,'UTF8')::jsonb->>'unit_price'='35'
		returning to_jsonb(r)::text`
	if err := p.selectedDB.QueryRow(alterPrice, attempt).Scan(&expectedReceipt); err != nil || expectedReceipt == saved {
		t.Fatalf("could not change the stored unit price: %v", err)
	}
	lookup("altered", "409 LOOKUP_NOT_RECORDED", true, false)
	if _, err := p.selectedDB.Exec(`update public.tei_update_receipts
		set resume_request=(jsonb_populate_record(null::public.tei_update_receipts,$2::jsonb)).resume_request
		where operation_id=$1`, attempt, saved); err != nil {
		t.Fatal(err)
	}
	expectedReceipt = saved
	if p.oidc == nil {
		lookup("signed-out", "401", true, false)
	}
	p.target.Store(p.deniedHost)
	lookup("revoked", "403", true, false)
	p.target.Store(p.outOfScopeHost)
	// A resume request has no row key. A changed scope already fails the
	// receipt owner check, before the original row could be reconstructed.
	lookup("scope", "409 LOOKUP_NOT_RECORDED", true, false)
	read("browser-exited")
	if p.oidc != nil {
		send("editor")
		t.Log("original Chromium exited; a separate browser must authenticate again through Keycloak")
	} else {
		relogin := p.relogin()
		if relogin.Get(normalStartHostHeader) == p.headers.Get(normalStartHostHeader) {
			t.Fatal("relogin must use a fresh signed session")
		}
		send(credentials(relogin))
		t.Log("original Chromium exited; issued a new signed session for a separate browser process")
	}
	// No local state remains. Even a caller who knows the exact attempt ID
	// must not learn the result or remove it from the owner's pending list.
	refuse := func(phase, host, list, known string, copied bool) {
		t.Helper()
		p.target.Store(host)
		expect(p.selectedDB, true)
		expect(p.otherDB, copied)
		send(phase)
		read(phase)
		checkHost(phase, list)
		checkHost(phase, known)
		checkHost(phase, known)
		expect(p.selectedDB, true)
		expect(p.otherDB, copied)
		t.Logf("browser: %s, no IDs disclosed (%s), known ID lookup and acknowledgement refused (%s), receipts unchanged", phase, list, known)
	}
	if p.oidc != nil {
		p.target.Store(p.selectedHost)
		rejectSessions := func(phase string) {
			t.Helper()
			send(phase)
			read(phase)
			if len(p.lookupResults) != 0 {
				t.Fatalf("%s: revoked request reached Host", phase)
			}
			expect(p.selectedDB, true)
			expect(p.otherDB, false)
			t.Logf("Keycloak %s: pending, resume and acknowledge each returned 401; no Host lookup, both DBs unchanged", phase)
		}
		for _, action := range []string{"logout", "disable", "enable"} {
			if action != "enable" {
				phase := action + "-ready"
				send(phase)
				read(phase)
				count := 3
				if action == "disable" {
					count += 3 // Keep the second group idle until after re-enabling the account.
				}
				for i := 0; i < count; i++ {
					checkHost(phase, "200 pending")
				}
				if len(p.lookupResults) != 0 {
					t.Fatalf("%s: extra Host lookup", phase)
				}
				expect(p.selectedDB, true)
				expect(p.otherDB, false)
				t.Logf("Keycloak %s: %d independent owner sessions listed the same attempt", phase, count)
			}
			p.changeAccount(t, action)
			rejectSessions(action)
		}
		rejectSessions("dormant")
		t.Log("Keycloak: three owner contexts made zero requests during disable; first requests after enable sent their original cookies")
	}
	refuse("peer", p.selectedHost, "200 pending", "409 LOOKUP_NOT_RECORDED", false)
	refuse("wrong", p.otherHost, "409 WRITER_MISMATCH", "409 WRITER_MISMATCH", false)
	insert(p.otherDB)
	refuse("copied", p.otherHost, "409 WRITER_MISMATCH", "409 WRITER_MISMATCH", true)
	if p.reboundHost != "" {
		refuse("moved", p.reboundHost, "200 pending", "409 LOOKUP_NOT_RECORDED", true)
	}
	remove(p.otherDB)
	refuse("denied", p.deniedHost, "403", "403", false)
	p.target.Store(p.selectedHost)
	lookup("discover", "200 pending", true, false)
	// A list is not a grant. Revoke access before the user opens the
	// listed result. The browser must not acknowledge a refused lookup.
	p.target.Store(p.deniedHost)
	lookup("revoked-after-list", "403", true, false)
	p.target.Store(p.selectedHost)
	send("original")
	read("original")
	checkHost("original", "200 LOOKUP_CONFIRMED")
	checkHost("acknowledge", "200 acknowledged")
	expectedReceipt = acknowledged
	expect(p.selectedDB, true)
	expect(p.otherDB, false)
	t.Log("browser: fresh login confirmed the original attempt, automatic acknowledgement changed pending_owner to NULL only")
	lookup("empty", "200 pending", true, false)
	_ = input.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("browser: %v", err)
	}
	if p.attempts.Load() != before+1 || len(p.lookupResults) != 0 {
		t.Fatal("extra save or lookup")
	}
	t.Log("browser: only authorized lookup on original target confirmed the saved operation; reopening order 1001 showed 35 without a pending lookup")
}

// startOIDC pins the public signing key selected by run-oidc-writer.sh
// and shares that exact session configuration with every browser-facing Host.
// Only the browser receives the synthetic login credentials, via stdin.
func (p *writerProbe) startOIDC(t *testing.T, configPath string) []byte {
	t.Helper()
	required := func(key string) string {
		t.Helper()
		value := os.Getenv("TEI_OIDC_" + key)
		if value == "" {
			t.Fatalf("missing TEI_OIDC_%s", key)
		}
		return value
	}
	decode := func(name string) *big.Int {
		t.Helper()
		raw, err := base64.RawURLEncoding.DecodeString(required(name))
		if err != nil {
			t.Fatalf("invalid RSA parameter %s", name)
		}
		return new(big.Int).SetBytes(raw)
	}
	exponent := decode("E")
	if exponent.BitLen() > 31 {
		t.Fatal("invalid RSA exponent")
	}
	der, err := x509.MarshalPKIXPublicKey(&rsa.PublicKey{N: decode("N"), E: int(exponent.Int64())})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := readDeclaredUpdateStartupConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Session.Issuer = required("ISSUER")
	cfg.Session.ClientID = required("CLIENT_ID")
	cfg.Session.Algorithm = "RS256"
	cfg.Session.KeyID = required("KID")
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(der)
	editor, viewer := required("EDITOR_SUB"), required("VIEWER_SUB")
	if editor == viewer {
		t.Fatal("fixture requires distinct Keycloak subjects")
	}
	cfg.Links = map[string]string{editor: cfg.Links["editor"], viewer: cfg.Links["viewer"]}
	parsed, err := url.Parse(required("REDIRECT_URI"))
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" || parsed.Port() == "" || parsed.Path != "/callback" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		t.Fatal("expected the disposable loopback callback")
	}
	issuer, err := url.Parse(cfg.Session.Issuer)
	if err != nil || issuer.Scheme != "http" || issuer.Hostname() != "127.0.0.1" || issuer.Port() == "" || issuer.Path != "/realms/writer" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		t.Fatal("expected the disposable Keycloak realm")
	}
	origin := "http://" + parsed.Host
	handler, err := newOIDCBrowser(cfg, origin, p.appURL)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	if server.URL != origin {
		t.Fatal("browser listener does not match registered redirect")
	}
	p.appURL = origin
	p.oidc = map[string]string{"issuer": cfg.Session.Issuer, "editor": required("EDITOR_PASSWORD"), "viewer": required("VIEWER_PASSWORD")}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

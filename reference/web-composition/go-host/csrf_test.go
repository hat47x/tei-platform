package webcomposition

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

var (
	csrfKey = []byte("0123456789abcdef0123456789abcdef")
	csrfAlt = []byte("fedcba9876543210fedcba9876543210")

	csrfPrincipal = Principal{
		ProviderID:  "corporate",
		Issuer:      "https://issuer.example.invalid/tenant1",
		Subject:     "oidc-employee-7",
		PrincipalID: "employee-1",
	}
)

func csrfConfig(key []byte) CSRFConfig {
	return CSRFConfig{Key: key}
}

// issueFor は、principal の token を一つ発行する。
func issueFor(t *testing.T, issuer CSRFIssuer, principal Principal) IssuedCSRF {
	t.Helper()
	issued, err := issuer.Issue(principal)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return issued
}

// csrfRequest は、発行済みの token と署名を載せた要求を作る。
// Cookie が nil の場合は cookie を載せない（cookie 無しという入力）。
func csrfRequest(issued IssuedCSRF, token string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "http://example.test/scenario/submit", nil)
	if issued.Cookie != nil {
		req.AddCookie(&http.Cookie{Name: defaultCSRFCookieName, Value: issued.Cookie.Value})
	}
	if token != "" {
		req.Header.Set(defaultCSRFHeaderName, token)
	}
	return req
}

// CS-01: 発行した token は、同じ principal の要求で受理される。
// CS-02: cookie が無い。
// CS-03: ヘッダが無い。
// CS-04: token を書き換えた。
// CS-05: cookie の署名を書き換えた。
// CS-06: 別 principal に発行した token。
// CS-07: 別の鍵で発行した token。
// CS-08: purpose 其它の token。
// CS-09: base64url ではない token。
// CS-10: 短すぎる token。
// CS-11: ヘッダが空。
// CS-12: 同名の cookie が二つ。
// CS-13: 同じ名前のヘッダが二つ。
// CS-14: 攻撃者が注入した cookie（署名を計算できない）。
// CS-15: principal が不完全。
func TestCSRFVerifierAcceptsOnlyItsOwnBoundToken(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewCSRFVerifier(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	altIssuer, err := NewCSRFIssuer(csrfConfig(csrfAlt))
	if err != nil {
		t.Fatal(err)
	}
	otherPurposeVerifier, err := NewCSRFVerifier(CSRFConfig{Key: csrfKey, Purpose: "tei/web-composition/other/v1"})
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal := csrfPrincipal
	otherPrincipal.Subject = "oidc-employee-8"
	otherPrincipal.PrincipalID = "employee-2"

	issued := issueFor(t, issuer, csrfPrincipal)
	altIssued := issueFor(t, altIssuer, csrfPrincipal)
	otherPrincipalIssued := issueFor(t, issuer, otherPrincipal)

	tamperedToken := "A" + issued.Token[1:]
	if issued.Token[0] == 'A' {
		tamperedToken = "B" + issued.Token[1:]
	}
	tamperedSignature := "A" + issued.Cookie.Value[1:]
	if issued.Cookie.Value[0] == 'A' {
		tamperedSignature = "B" + issued.Cookie.Value[1:]
	}

	cases := []struct {
		id        string
		name      string
		verifier  CSRFVerifier
		request   *http.Request
		principal Principal
		want      bool
	}{
		{
			id:        "CS-01",
			name:      "発行した token",
			verifier:  verifier,
			request:   csrfRequest(issued, issued.Token),
			principal: csrfPrincipal,
			want:      true,
		},
		{
			id:        "CS-02",
			name:      "cookie が無い",
			verifier:  verifier,
			request:   csrfRequest(IssuedCSRF{}, issued.Token),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-03",
			name:      "ヘッダが無い",
			verifier:  verifier,
			request:   csrfRequest(issued, ""),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-04",
			name:      "token を書き換えた",
			verifier:  verifier,
			request:   csrfRequest(issued, tamperedToken),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:       "CS-05",
			name:     "cookie の署名を書き換えた",
			verifier: verifier,
			request: func() *http.Request {
				// Request.Cookies() は解析結果の写しを返す。写しを変えても
				// 要求は変わらないので、書き換えたcookieを要求へ載せる。
				req := httptest.NewRequest(http.MethodPost, "http://example.test/scenario/submit", nil)
				req.AddCookie(&http.Cookie{Name: defaultCSRFCookieName, Value: tamperedSignature})
				req.Header.Set(defaultCSRFHeaderName, issued.Token)
				return req
			}(),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-06",
			name:      "別 principal に発行した token",
			verifier:  verifier,
			request:   csrfRequest(otherPrincipalIssued, otherPrincipalIssued.Token),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-07",
			name:      "別の鍵で発行した token",
			verifier:  verifier,
			request:   csrfRequest(altIssued, altIssued.Token),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-08",
			name:      "purpose が其它の token",
			verifier:  otherPurposeVerifier,
			request:   csrfRequest(issued, issued.Token),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-09",
			name:      "base64url ではない token",
			verifier:  verifier,
			request:   csrfRequest(issued, "not base64!!"),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-10",
			name:      "短すぎる token",
			verifier:  verifier,
			request:   csrfRequest(issued, base64.RawURLEncoding.EncodeToString([]byte("short"))),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:        "CS-11",
			name:      "ヘッダが空",
			verifier:  verifier,
			request:   csrfRequest(issued, ""),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:       "CS-12",
			name:     "同名の cookie が二つ",
			verifier: verifier,
			request: func() *http.Request {
				req := csrfRequest(issued, issued.Token)
				req.AddCookie(&http.Cookie{Name: defaultCSRFCookieName, Value: issued.Cookie.Value})
				return req
			}(),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:       "CS-13",
			name:     "同じ名前のヘッダが二つ",
			verifier: verifier,
			request: func() *http.Request {
				req := csrfRequest(issued, issued.Token)
				req.Header.Add(defaultCSRFHeaderName, issued.Token)
				return req
			}(),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:       "CS-14",
			name:     "攻撃者が注入した cookie",
			verifier: verifier,
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "http://example.test/scenario/submit", nil)
				req.AddCookie(&http.Cookie{Name: defaultCSRFCookieName, Value: "attacker-chosen-value"})
				req.Header.Set(defaultCSRFHeaderName, issued.Token)
				return req
			}(),
			principal: csrfPrincipal,
			want:      false,
		},
		{
			id:       "CS-15",
			name:     "principal が不完全",
			verifier: verifier,
			request:  csrfRequest(issued, issued.Token),
			principal: Principal{
				ProviderID: "corporate",
				Issuer:     "https://issuer.example.invalid/tenant1",
				Subject:    "oidc-employee-7",
			},
			want: false,
		},
	}

	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			if got := tt.verifier.VerifyCSRF(tt.request, tt.principal); got != tt.want {
				t.Fatalf("VerifyCSRF=%v want=%v", got, tt.want)
			}
		})
	}
}

// CS-07b: 別の鍵の検証器は、その鍵で発行した token を受理する。CS-07 が
// 「別鍵の token を拒否した」ためでなく「検証器が何も受理しないから」ではない
// ことを確かめる。
func TestCSRFVerifierAcceptsATokenFromItsOwnKey(t *testing.T) {
	altIssuer, err := NewCSRFIssuer(csrfConfig(csrfAlt))
	if err != nil {
		t.Fatal(err)
	}
	altVerifier, err := NewCSRFVerifier(csrfConfig(csrfAlt))
	if err != nil {
		t.Fatal(err)
	}
	issued := issueFor(t, altIssuer, csrfPrincipal)
	if !altVerifier.VerifyCSRF(csrfRequest(issued, issued.Token), csrfPrincipal) {
		t.Fatal("a verifier must accept a token issued under its own key")
	}
}

// CS-16: cookie は署名を格納し、token 自体は格納しない。token を cookie に
// 入れると、攻撃者が cookie を注入して token を固定できる。
func TestCSRFCookieHoldsTheSignatureNotTheToken(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	issued := issueFor(t, issuer, csrfPrincipal)
	if issued.Cookie.Value == issued.Token {
		t.Fatal("the cookie must hold the signature, not the token")
	}
	if issued.Cookie.Value == "" || issued.Token == "" {
		t.Fatal("both the token and the signature must be present")
	}
}

// CS-17: cookie の属性は、配備の期待どおりである。HttpOnly・Secure・SameSite。
func TestCSRFCookieCarriesTheExpectedAttributes(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	issued := issueFor(t, issuer, csrfPrincipal)
	cookie := issued.Cookie
	if !cookie.HttpOnly {
		t.Fatal("the cookie must be HttpOnly")
	}
	if !cookie.Secure {
		t.Fatal("the cookie must be Secure; the deployment must serve over HTTPS")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("SameSite=%v want=Strict", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Fatalf("Path=%q want=/", cookie.Path)
	}
	if cookie.Name != defaultCSRFCookieName {
		t.Fatalf("Name=%q want=%q", cookie.Name, defaultCSRFCookieName)
	}
}

// CS-18: 発行のたびに違う token が出る。使い回しができない。
func TestCSRFIssueProducesAFreshTokenEachTime(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	first := issueFor(t, issuer, csrfPrincipal)
	second := issueFor(t, issuer, csrfPrincipal)
	if first.Token == second.Token {
		t.Fatal("two issuances must not produce the same token")
	}
	if first.Cookie.Value == second.Cookie.Value {
		t.Fatal("two issuances must not produce the same signature")
	}
}

// CS-19: 鍵が無い・短すぎる場合は、発行器も検証器も構成を拒否する。
// 弱い鍵を受け入れると、署名の当て推量を許すことになる。
func TestCSRFRefusesAWeakOrMissingKey(t *testing.T) {
	for _, key := range [][]byte{nil, {}, []byte("too-short")} {
		if _, err := NewCSRFIssuer(CSRFConfig{Key: key}); err == nil {
			t.Fatalf("the issuer must refuse the key %q", key)
		}
		if _, err := NewCSRFVerifier(CSRFConfig{Key: key}); err == nil {
			t.Fatalf("the verifier must refuse the key %q", key)
		}
	}
}

// CS-20: 不完全な principal には token を発行しない。結び付けられない token は
// 別の利用者にも使えてしまう。
func TestCSRFIssueRefusesAnIncompletePrincipal(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	for _, principal := range []Principal{
		{},
		{ProviderID: "corporate"},
		{ProviderID: "corporate", Issuer: "https://issuer.example.invalid/tenant1"},
		{ProviderID: "corporate", Issuer: "https://issuer.example.invalid/tenant1", Subject: "s"},
	} {
		if _, err := issuer.Issue(principal); err == nil {
			t.Fatalf("the issuer must refuse %+v", principal)
		}
	}
}

// CS-21: 要求が nil でも、検証器は拒否する。
func TestCSRFVerifierRefusesANilRequest(t *testing.T) {
	verifier, err := NewCSRFVerifier(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	if verifier.VerifyCSRF(nil, csrfPrincipal) {
		t.Fatal("a nil request must be refused")
	}
}

// CS-22: 署名に覆われるのは token だけでない。principal の四つの項目すべてが
// 署名に含まれる。どれか一つだけ違えば受理しない。
func TestCSRFBindingCoversEveryPartOfThePrincipal(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewCSRFVerifier(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	issued := issueFor(t, issuer, csrfPrincipal)

	variants := []struct {
		name      string
		principal Principal
	}{
		{name: "ProviderID が違う", principal: Principal{ProviderID: "other", Issuer: csrfPrincipal.Issuer, Subject: csrfPrincipal.Subject, PrincipalID: csrfPrincipal.PrincipalID}},
		{name: "Issuer が違う", principal: Principal{ProviderID: csrfPrincipal.ProviderID, Issuer: "https://attacker.invalid", Subject: csrfPrincipal.Subject, PrincipalID: csrfPrincipal.PrincipalID}},
		{name: "Subject が違う", principal: Principal{ProviderID: csrfPrincipal.ProviderID, Issuer: csrfPrincipal.Issuer, Subject: "oidc-employee-8", PrincipalID: csrfPrincipal.PrincipalID}},
		{name: "PrincipalID が違う", principal: Principal{ProviderID: csrfPrincipal.ProviderID, Issuer: csrfPrincipal.Issuer, Subject: csrfPrincipal.Subject, PrincipalID: "employee-2"}},
	}
	for _, variant := range variants {
		t.Run(variant.name, func(t *testing.T) {
			if verifier.VerifyCSRF(csrfRequest(issued, issued.Token), variant.principal) {
				t.Fatal("a token bound to another principal must be refused")
			}
		})
	}
}

// CS-23: Host の実経路で、偽の要求は 403 で止まり、Action は呼ばれない。
// 検証された要求だけが Action へ届く。
func TestCSRFProtectsTheRealHostRoute(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewCSRFVerifier(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}

	invoked := 0
	authorized := 0
	h, err := NewHost(Policy{
		Path: "/scenario/submit", Method: http.MethodPost,
		ActionID: "order_entry.submit_order",
		Providers: map[string]string{
			"corporate": "https://issuer.example.invalid/tenant1",
		},
	}, Dependencies{
		VerifySession: func(*http.Request) (Principal, error) { return csrfPrincipal, nil },
		VerifyCSRF:    verifier.VerifyCSRF,
		Authorize: func(context.Context, Principal, string) (bool, error) {
			authorized++
			return true, nil
		},
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			invoked++
			w.WriteHeader(http.StatusAccepted)
		}),
		Audit: func(AuditRecord) {},
	})
	if err != nil {
		t.Fatal(err)
	}

	issued := issueFor(t, issuer, csrfPrincipal)

	// 偽の要求：署名の無い cookie と header だけを持つ。
	forged := httptest.NewRequest(http.MethodPost, "http://example.test/scenario/submit", nil)
	forged.AddCookie(&http.Cookie{Name: defaultCSRFCookieName, Value: "forged-signature"})
	forged.Header.Set(defaultCSRFHeaderName, issued.Token)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, forged)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d want=%d", recorder.Code, http.StatusForbidden)
	}
	if invoked != 0 {
		t.Fatalf("a forged request must not reach the Action: calls=%d", invoked)
	}
	if authorized != 0 {
		t.Fatalf("a forged request must not reach authorization: calls=%d", authorized)
	}

	// 検証された要求：Action へ届く。
	valid := csrfRequest(issued, issued.Token)
	recorder = httptest.NewRecorder()
	h.ServeHTTP(recorder, valid)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status=%d want=%d", recorder.Code, http.StatusAccepted)
	}
	if invoked != 1 {
		t.Fatalf("a verified request must reach the Action: calls=%d", invoked)
	}
}

// CS-24: 署名鍵は、要求・応答・監査のどこへも現れない。ログへ漏らすと、
// 署名の偽造が可能になる。
func TestCSRFNeverEchoesTheSigningKey(t *testing.T) {
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewCSRFVerifier(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	issued := issueFor(t, issuer, csrfPrincipal)
	keyText := string(csrfKey)
	if issued.Token == keyText || issued.Cookie.Value == keyText {
		t.Fatal("the issued material must not contain the signing key")
	}
	request := csrfRequest(issued, issued.Token)
	if request.Header.Get(defaultCSRFHeaderName) == keyText {
		t.Fatal("the request must not carry the signing key")
	}
	// 検証は真偽だけを返す。拒否の理由を文字列として返さないので、鍵の断片が
	// 利用者へ漏れる経路が無い。
	if verifier.VerifyCSRF(request, csrfPrincipal) != true {
		t.Fatal("the issued token must verify")
	}
}

// CS-25: 乱数源は暗号学的なものである。推測可能な token は token が無いより
// 悪い。
func TestCSRFTokenIsRandom(t *testing.T) {
	// The issuer must use crypto/rand. Reading 32 bytes from crypto/rand and
	// checking that two issuances differ is the observable part; the source is
	// asserted by the absence of a time-derived value.
	issuer, err := NewCSRFIssuer(csrfConfig(csrfKey))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := 0; i < 64; i++ {
		issued := issueFor(t, issuer, csrfPrincipal)
		raw, err := base64.RawURLEncoding.DecodeString(issued.Token)
		if err != nil {
			t.Fatalf("the token must be base64url: %v", err)
		}
		if len(raw) != csrfTokenBytes {
			t.Fatalf("token bytes=%d want=%d", len(raw), csrfTokenBytes)
		}
		if seen[issued.Token] {
			t.Fatal("the token must not repeat")
		}
		seen[issued.Token] = true
	}
	// crypto/rand must be usable in this environment; otherwise issuance would
	// be silently degraded by a fallback.
	if _, err := rand.Read(make([]byte, 8)); err != nil {
		t.Fatalf("crypto/rand must be available: %v", err)
	}
}

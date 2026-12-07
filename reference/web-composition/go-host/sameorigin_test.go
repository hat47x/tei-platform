package webcomposition

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

// tlsConn は、http.Request.TLS に入れる最小のスタブである。
type tlsConn struct{}

func soRequest(origin, host string, useTLS bool) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "http://example.test/scenario/submit", nil)
	req.Host = host
	if useTLS {
		req.TLS = &tls.ConnectionState{}
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	return req
}

// SO-01: same-origin。SO-02: cross-origin。SO-03: Origin無し（既定では受理）。
// SO-04: 大小文字の違いは同一オリジン。SO-05: path付きのOriginは拒否。
// SO-06: 信頼されたオリジン。SO-07: RequireOriginでOrigin無しを拒否。
// SO-08: HTTPSの要求にHTTPのOriginは不一致。SO-09: Originの重複は拒否。
func TestSameOriginVerifierAcceptsAndRefuses(t *testing.T) {
	verifier, err := NewSameOriginVerifier(SameOriginPolicy{
		TrustedOrigins: []string{"https://partner.example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	strict, err := NewSameOriginVerifier(SameOriginPolicy{RequireOrigin: true})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		id       string
		name     string
		verifier SameOriginVerifier
		req      *http.Request
		want     bool
	}{
		{id: "SO-01", name: "same-origin", verifier: verifier, req: soRequest("http://example.test", "example.test", false), want: true},
		{id: "SO-02", name: "cross-origin", verifier: verifier, req: soRequest("http://attacker.test", "example.test", false), want: false},
		{id: "SO-03", name: "Origin無しは既定で受理", verifier: verifier, req: soRequest("", "example.test", false), want: true},
		{id: "SO-04", name: "大小文字は同一オリジン", verifier: verifier, req: soRequest("http://EXAMPLE.TEST", "EXAMPLE.TEST", false), want: true},
		{id: "SO-05", name: "path付きのOriginは拒否", verifier: verifier, req: soRequest("http://example.test/path", "example.test", false), want: false},
		{id: "SO-06", name: "信頼されたオリジン", verifier: verifier, req: soRequest("https://partner.example", "example.test", false), want: true},
		{id: "SO-07", name: "RequireOriginでOrigin無しを拒否", verifier: strict, req: soRequest("", "example.test", false), want: false},
		{id: "SO-08", name: "HTTPS要求にHTTPのOriginは不一致", verifier: verifier, req: soRequest("http://example.test", "example.test", true), want: false},
		{id: "SO-09", name: "scheme違いの信頼オリジンは不一致", verifier: verifier, req: soRequest("http://partner.example", "example.test", false), want: false},
		{
			id: "SO-10", name: "Originの重複は拒否", verifier: verifier,
			req: func() *http.Request {
				req := soRequest("http://example.test", "example.test", false)
				req.Header.Add("Origin", "http://attacker.test")
				return req
			}(),
			want: false,
		},
		{id: "SO-11", name: "nilの要求は拒否", verifier: verifier, req: nil, want: false},
	}

	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			if got := tt.verifier.VerifySameOrigin(tt.req); got != tt.want {
				t.Fatalf("VerifySameOrigin=%v want=%v", got, tt.want)
			}
		})
	}
}

// SO-12: 不正な信頼オリジン（path付き等）は構成時に拒否される。
func TestSameOriginVerifierRefusesAnInvalidTrustedOrigin(t *testing.T) {
	for _, bad := range []string{
		"http://example.test/path",
		"http://example.test?query=1",
		"http://example.test#fragment",
		"http://user:pass@example.test",
		"example.test",
	} {
		if _, err := NewSameOriginVerifier(SameOriginPolicy{TrustedOrigins: []string{bad}}); err == nil {
			t.Fatalf("the invalid trusted origin %q must be refused", bad)
		}
	}
}

package webcomposition

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"strings"
)

// CSRF は、ブラウザからの要求が、ある利用者が認証した要求であることを保証する。
//
// この実装は**署名付きダブルサブミット**である。サーバーは乱数 token を発行し、
// その token の HMAC だけを HttpOnly cookie に格納する。token 自体は本文やヘッダで
// 利用者に渡し、次の要求でヘッダから読み戻す。サーバーは cookie の HMAC と
// ヘッダの token から計算した HMAC を**定数時間**で比べる。
//
// **cookie に token 自体を格納しない**のは、攻撃者が別オリジンから cookie を
// 注入してtokenを固定できる穴を避けるためである。注入できるとしても、その
// cookie の HMAC を鍵なしで計算できないので、要求は拒否される。
//
// token は**検証済みの principal に結び付ける**。別セッションの token を別の
// principal が送っても受理しない。
//
// この型が保証しないこと：
//
//   - 認証。「誰か」を決めるのは Host の VerifySession（token_session.go）である。
//   - 認可。許可を決めるのは security.authorize（#1174）である。
//   - 同一性（Origin / Referer）の検査。別途必要なら配備が加える。
//   - 一回限りの使用。token は再利用できる。一次性にするには保存先が必要で、
//     その保存先はこの型の外である。
//   - 鍵の配布・更新・失効。配備の責務であり、#5840のOwnerである。
//
// #1043 のOwner。「実ブラウザ・実IdP・実Sessionストアを伴うE2E」は NOT RUN。

const (
	// csrfTokenBytes は、乱数 token のバイト数である。
	csrfTokenBytes = 32
	// minCSRFKeyBytes は、署名鍵の最小バイト数である。SHA-256と同じ長さで、
	// 短い鍵を受け入れると総当たりが容易になる。
	minCSRFKeyBytes = 32
)

const (
	defaultCSRFCookieName = "tei-csrf"
	defaultCSRFHeaderName = "X-CSRF-Token"
	defaultCSRFPurpose    = "tei/web-composition/csrf/v1"
)

// sameSiteUnset は、CSRFConfig.SameSite の零値（未設定）を表す。
//
// http.SameSiteDefaultMode は 1 であり、「SameSite属性を付けない」ことを
// 明示した指定である。零値とは別の意味を持つので、混同しない。
const sameSiteUnset http.SameSite = 0

// CSRFConfig は、配備の CSRF の設定である。
//
// Key は配備が保持する秘密である。環境変数や資格情報ストアから読み、
// コードへ埋め込まない。ログやエラーへ出さない。
type CSRFConfig struct {
	// Key は署名鍵である。32バイト以上を要求する。必須。
	Key []byte
	// CookieName は、署名値を格納する cookie 名である。空なら既定名を使う。
	CookieName string
	// HeaderName は、token を持ち回るヘッダ名である。空なら既定名を使う。
	HeaderName string
	// Purpose は、この署名、別の用途との区別である。空なら既定値を使う。
	// 値を変えると、それまでの token はすべて無効になる。
	Purpose string
	// CookiePath は、cookie を送る path である。空なら "/" を使う。
	CookiePath string
	// SameSite は、cookie の SameSite 属性である。零値（未設定）なら Strict
	// を使う。http.SameSiteDefaultMode（属性を付けない）を明示した指定は
	// そのまま尊重する。
	SameSite http.SameSite
}

// csrfSettings は、既定値を埋めた設定である。
type csrfSettings struct {
	key        []byte
	cookieName string
	headerName string
	purpose    string
	cookiePath string
	sameSite   http.SameSite
}

func resolveCSRF(config CSRFConfig) (csrfSettings, error) {
	if len(config.Key) < minCSRFKeyBytes {
		// A short or missing key would make the signature guessable. Refuse at
		// composition time rather than accepting requests with a weak key.
		return csrfSettings{}, errors.New("csrf protection requires a signing key of at least 32 bytes")
	}
	settings := csrfSettings{
		key:        config.Key,
		cookieName: config.CookieName,
		headerName: config.HeaderName,
		purpose:    config.Purpose,
		cookiePath: config.CookiePath,
		sameSite:   config.SameSite,
	}
	if settings.cookieName == "" {
		settings.cookieName = defaultCSRFCookieName
	}
	if settings.headerName == "" {
		settings.headerName = defaultCSRFHeaderName
	}
	if settings.purpose == "" {
		settings.purpose = defaultCSRFPurpose
	}
	if settings.cookiePath == "" {
		settings.cookiePath = "/"
	}
	if settings.sameSite == sameSiteUnset {
		settings.sameSite = http.SameSiteStrictMode
	}
	return settings, nil
}

// IssuedCSRF は、発行された一つの CSRF token である。
type IssuedCSRF struct {
	// Token は、利用者がヘッダで持ち回る値である。
	Token string
	// Cookie は、サーバーが応答で設定する cookie である。
	// 署名を格納し、token 自体は格納しない。
	Cookie *http.Cookie
}

// CSRFIssuer は、認証済みの principal に結び付いた CSRF token を発行する。
type CSRFIssuer struct {
	settings csrfSettings
}

// NewCSRFIssuer は、token 発行器を作る。
//
// 署名鍵，其它の設定の不備はここで拒否する。設定の不備を残した発行器は、
// 「誰も検証できない token」を配る状態になる。
func NewCSRFIssuer(config CSRFConfig) (CSRFIssuer, error) {
	settings, err := resolveCSRF(config)
	if err != nil {
		return CSRFIssuer{}, err
	}
	return CSRFIssuer{settings: settings}, nil
}

// Issue は、principal に結び付いた token を一つ発行する。
//
// principal が不完全なら拒否する。結び付けられない token は、違う利用者にも
// 使えてしまうからである。
func (i CSRFIssuer) Issue(principal Principal) (IssuedCSRF, error) {
	if err := validateCSRFPrincipal(principal); err != nil {
		return IssuedCSRF{}, err
	}
	raw := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		// A predictable token is worse than no token.
		return IssuedCSRF{}, errors.New("csrf token could not be generated")
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, i.settings.key)
	mac.Write(csrfMessage(i.settings.purpose, principal, token))
	signed := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return IssuedCSRF{
		Token: token,
		Cookie: &http.Cookie{
			Name:     i.settings.cookieName,
			Value:    signed,
			Path:     i.settings.cookiePath,
			HttpOnly: true,
			// The deployment must serve over HTTPS. This reference does not
			// downgrade the cookie for a local HTTP server.
			Secure:   true,
			SameSite: i.settings.sameSite,
		},
	}, nil
}

// CSRFVerifier は、要求に付された CSRF token を検証する。
type CSRFVerifier struct {
	settings csrfSettings
}

// NewCSRFVerifier は、token 検証器を作る。
//
// 検証器は発行器とは独立である。別の段が発行した token を検証する配備もある。
// 設定の不備はここで拒否する。
func NewCSRFVerifier(config CSRFConfig) (CSRFVerifier, error) {
	settings, err := resolveCSRF(config)
	if err != nil {
		return CSRFVerifier{}, err
	}
	return CSRFVerifier{settings: settings}, nil
}

// VerifyCSRF は、Host の VerifyCSRF 境界を実装する。
//
// 受理する条件は次の六つすべてである。
//
//  1. 要求と principal がどちらも完全である。
//  2. 署名を格納する cookie が**ちょうど一つ**ある。
//  3. token を運ぶヘッダが**ちょうど一つ**ある。
//  4. token が base64url で復号でき、十分な長さがある。
//  5. cookie の署名が、token・principal・purpose から計算した署名と**定数時間**で一致する。
//
// どれか一つでも欠ければ拒否する。拒否の理由を利用者へ区別しないのは
// Host 側の責務であり、この関数は真偽だけを返す。
//
// **この関数は副作用を持たない。** 状態の更新も、保存先への記録もしない。
// 拒否された要求が後続の認可へ進まないことは、Host の順序が保証する。
func (v CSRFVerifier) VerifyCSRF(request *http.Request, principal Principal) bool {
	if request == nil {
		return false
	}
	if err := validateCSRFPrincipal(principal); err != nil {
		return false
	}
	signed, ok := v.readSignedCookie(request)
	if !ok {
		return false
	}
	values := request.Header.Values(v.settings.headerName)
	if len(values) != 1 {
		// A missing header and a duplicated header are both refused. Taking the
		// first of several values hides a caller that is confused.
		return false
	}
	token := values[0]
	if token == "" {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) < csrfTokenBytes {
		return false
	}
	expected := base64.RawURLEncoding.EncodeToString(v.sign(principal, token))
	// Constant-time comparison. A byte-by-byte compare would leak how much of
	// the signature matched.
	return hmac.Equal([]byte(signed), []byte(expected))
}

// readSignedCookie は、署名を格納する cookie を探す。
//
// 同じ名前の cookie が複数あれば拒否する。先着を黙って採ると、呼び出し側の
// 混乱や探りを見逃す。
func (v CSRFVerifier) readSignedCookie(request *http.Request) (string, bool) {
	found := ""
	count := 0
	for _, cookie := range request.Cookies() {
		if cookie.Name != v.settings.cookieName {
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

func (v CSRFVerifier) sign(principal Principal, token string) []byte {
	mac := hmac.New(sha256.New, v.settings.key)
	mac.Write(csrfMessage(v.settings.purpose, principal, token))
	return mac.Sum(nil)
}

// csrfMessage は、署名が覆うメッセージを組み立てる。
//
// 各項目は長さで区切る。「a|b」と「ab|c」を同じ署名にしないためである。
func csrfMessage(purpose string, principal Principal, token string) []byte {
	var buf bytes.Buffer
	writeCSRFField(&buf, purpose)
	writeCSRFField(&buf, principal.ProviderID)
	writeCSRFField(&buf, principal.Issuer)
	writeCSRFField(&buf, principal.Subject)
	writeCSRFField(&buf, principal.PrincipalID)
	writeCSRFField(&buf, token)
	return buf.Bytes()
}

func writeCSRFField(w io.Writer, value string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = w.Write(length[:])
	_, _ = io.WriteString(w, value)
}

func validateCSRFPrincipal(principal Principal) error {
	if principal.ProviderID == "" || principal.Issuer == "" || principal.Subject == "" || principal.PrincipalID == "" {
		return errors.New("csrf protection requires a complete verified principal")
	}
	if strings.ContainsAny(principal.ProviderID+principal.Issuer+principal.Subject+principal.PrincipalID, "\x00\r\n") {
		return errors.New("csrf protection refuses a principal with a control character")
	}
	return nil
}

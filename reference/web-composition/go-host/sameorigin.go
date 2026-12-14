package webcomposition

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// SameOriginVerifier は、要求が Host と同じオリジンから来たかを検査する。
//
// CSRF token（csrf.go）が「要求が認証済み利用者の意図によるものか」を確かめる
// のに対し、この層は「要求が Host 自身のオリジン外から発せられていないか」を
// 確かめる。二つは別の問いである。トークンは stolen token に効かず、
// same-origin 検査は token なしの単純要求（GET由来のform等）に効く。
// 二つを一つにまとめないのは、防御の単位が違うためである。
//
// この層が決めないこと：
//
//   - 認証。Host の VerifySession の責務である。
//   - 認可。security.authorize（#1174）の責務である。
//   - CSRF token の検査。csrf.go の責務である。
//   - プロキシ配備での scheme 復元。X-Forwarded-Proto は信頼しない。
//     プロキシは信頼されたサーバー設定で scheme を正規化してから届ける。
//
// #1043 のOwner。実ブラウザを伴うE2Eは NOT RUN。

// SameOriginPolicy は、same-origin 検査の設定である。
type SameOriginPolicy struct {
	// TrustedOrigins は、Host と等価として受理するオリジンの集合である。
	// 空なら Host 自身の要求オリジンだけを受理する。要素は "scheme://host"
	// の形で、path・query・fragment・userinfo を含んではならない。
	TrustedOrigins []string
	// RequireOrigin が true のとき、Origin ヘッダが無い要求を拒否する。
	// false（既定）なら、Origin 無しは「same-origin である古いクライアント
	// からの単純要求」として受理する。CSRF token 検査と併用する配備では、
	// token が不在・不一致の要求は別の層で止まるため、この緩和は安全である。
	RequireOrigin bool
}

// SameOriginVerifier は、same-origin 検査を行う。
type SameOriginVerifier struct {
	trusted map[string]bool
	require bool
}

// NewSameOriginVerifier は、same-origin 検査器を作る。
//
// 設定の不備（不正なオリジン形式）はここで拒否する。検査時に初めて不正が
// 見つかる構成にすると、配備の不備が「要求の拒否」として現れ、障害と業務
// 拒否を混同する。
func NewSameOriginVerifier(policy SameOriginPolicy) (SameOriginVerifier, error) {
	v := SameOriginVerifier{trusted: make(map[string]bool, len(policy.TrustedOrigins)), require: policy.RequireOrigin}
	for _, o := range policy.TrustedOrigins {
		u, err := url.Parse(o)
		if err != nil {
			return SameOriginVerifier{}, errors.New("a trusted origin must be a valid URL")
		}
		if u.Scheme == "" || u.Host == "" || u.User != nil ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
			strings.ContainsAny(o, "?#") {
			return SameOriginVerifier{}, errors.New("a trusted origin must be scheme://host with no path, query, fragment or userinfo")
		}
		v.trusted[u.Scheme+"://"+strings.ToLower(u.Host)] = true
	}
	return v, nil
}

// VerifySameOrigin は、要求が Host 自身のオリジン（または明示的に信頼された
// オリジン）から来たことを確かめる。Host の VerifyCSRF 境界へ差し込める形で、
// 真偽だけを返す。
//
// Origin ヘッダの値は、 要求元のブラウザが付けたものである。Referer は検査
// しない。Referer は経路や履歴を運ぶ別のヘッダであり、same-origin の判定を
// それへ委ねると、ブラウザの Referrer-Policy に判定が依存する。
//
// 拒否の理由は利用者へ区別しない。Host が403で返すのは Host の責務である。
func (v SameOriginVerifier) VerifySameOrigin(request *http.Request) bool {
	if request == nil {
		return false
	}
	origin := request.Header.Get("Origin")
	if origin == "" {
		// An absent Origin is a simple request from an old client or a
		// same-origin form POST. It is accepted unless the deployment requires
		// one. This is the same reading the SUI action boundary makes; the
		// CSRF token check stands independently of it.
		return !v.require
	}
	// Duplicate Origin headers cannot be told apart by net/http (they are
	// joined), so the joined value must parse as exactly one origin.
	values := request.Header.Values("Origin")
	if len(values) != 1 {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
		strings.ContainsAny(origin, "?#") {
		return false
	}
	presented := u.Scheme + "://" + strings.ToLower(u.Host)
	if v.trusted[presented] {
		return true
	}
	// Same-origin: the presented origin must equal the request's own host and
	// scheme. A cross-origin request that names no trusted origin is refused.
	return presented == v.requestOrigin(request)
}

// requestOrigin は、要求自身の scheme と Host を組み立てる。
func (v SameOriginVerifier) requestOrigin(request *http.Request) string {
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + strings.ToLower(request.Host)
}

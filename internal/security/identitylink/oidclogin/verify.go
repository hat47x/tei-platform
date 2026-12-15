// Package oidclogin は、OIDCのIDトークンを受け取り、署名の検証とclaimの照合を
// **この順で**行う一つの入口を提供する。
//
// oidcjws と oidcclaim は別々の問いに答えるが、呼出側が順序を誤ると意味が壊れる。
// 例えば claim だけを照合して署名を飛ばすと、攻撃者が任意の iss/sub を名乗れる。
// このパッケージはその順序を一箇所に閉じ込め、呼出側が順序を選べないようにする。
//
// 扱わないこと：JWKSの取得と更新、Discovery、Authorization Code + PKCE、
// state/nonce、Session/Cookie、ログイン画面。ADR-0044に従い、これらはCoreの外の
// 認証Provider接続の責務である（#3412/#5840）。鍵集合と期待値は配備が与える。
//
// このパッケージが保証しないこと：発行者が信頼できること、鍵が現在Trustされて
// いること、Sessionが確立したこと。成功は「この鍵でこの署名が正しく、claimが
// 期待に合う」ことだけを意味する。
package oidclogin

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidcclaim"
	"tei/internal/security/identitylink/oidcjws"
)

// Config は、この配備が固定する検証条件である。
type Config struct {
	// ProviderID は、配備が選んだ認証Providerの識別子である。
	// 検証結果の ExternalIdentity にそのまま入る。
	ProviderID string
	// ExpectedIssuer は、選択したIdPの発行者である。完全一致だけを受理する。
	ExpectedIssuer string
	// ClientID は、このRPの client_id である。
	ClientID string
	// ClockSkew は時刻判定の許容幅である。負値は拒否する。
	ClockSkew time.Duration
	// Keys は、この配備が信頼する検証鍵の集合である。
	// 空の集合は配備の不備として拒否する（トークンの拒否ではない）。
	Keys []oidcjws.Key
}

// Verified は、検証に成功した結果である。
type Verified struct {
	// Identity は、decidedbinding.ExternalIdentity へそのまま渡せる。
	Identity decidedbinding.ExternalIdentity
	// ExpiresAt はトークンの exp である。Sessionの寿命をこの値に合わせるかは
	// HostのPolicyが決める。このパッケージは決めない。
	ExpiresAt time.Time
	// Audience は、照合したaudである。監査に使えるようそのまま返す。
	Audience []string
}

// Verify は、compact形式のIDトークンを検証する。
//
// 順序は固定である。
//
//  1. jwt を解析する（署名はまだ見ない）
//  2. 署名を検証する（oidcjws）
//  3. claim を照合する（oidcclaim）
//
// 2を飛ばして3だけを行う経路は、このパッケージには無い。
//
// 返すerrorの型は三段階に分かれる。
//
//   - oidcjws.Rejection: トークン形式・alg・鍵・署名の問題。認証失敗。
//   - oidcclaim.Rejection: claimが期待と合わない。認証失敗。
//   - それ以外: 配備の不備（鍵集合が空、期待発行者・client_idの欠落など）。
//
// 呼出側は前者二つを認証失敗として扱い、後者を配備の障害として扱う。
func Verify(token string, config Config, now func() time.Time) (Verified, error) {
	if now == nil {
		return Verified{}, errors.New("id token verification requires a clock")
	}
	if config.ProviderID == "" {
		return Verified{}, errors.New("id token verification requires a provider identity")
	}
	// 鍵集合の空を「トークンの拒否」に丸めない。配備が鍵を持っていないことは
	// 配備の不備であり、利用者の認証失敗ではない。
	if len(config.Keys) == 0 {
		return Verified{}, errors.New("id token verification requires at least one verification key")
	}

	// 1. 解析。
	parsed, err := oidcjws.Parse(token)
	if err != nil {
		return Verified{}, err
	}

	// 2. 署名。ここを飛ばすと claim は誰でも名乗れる。
	if err := oidcjws.Verify(parsed, config.Keys); err != nil {
		return Verified{}, err
	}

	// 3. claim。署名が正しいトークンの中身だけを、期待値と照合する。
	var claims oidcclaim.Claims
	if err := json.Unmarshal(parsed.Claims, &claims); err != nil {
		// 署名は通ったが中身が読めない。これはトークンの拒否として扱う
		// （配備の不備ではない）。oidcclaim と同じ分類に揃える。
		return Verified{}, oidcclaim.Rejection{Code: "malformed_claims"}
	}
	claimVerified, err := oidcclaim.Verify(claims, oidcclaim.Config{
		ExpectedIssuer: config.ExpectedIssuer,
		ClientID:       config.ClientID,
		ClockSkew:      config.ClockSkew,
	}, now)
	if err != nil {
		return Verified{}, err
	}

	return Verified{
		Identity: decidedbinding.ExternalIdentity{
			ProviderID: config.ProviderID,
			Issuer:     claimVerified.Issuer,
			Subject:    claimVerified.Subject,
		},
		ExpiresAt: claimVerified.ExpiresAt,
		Audience:  append([]string(nil), claimVerified.Audience...),
	}, nil
}

// IsRejection は、errorが認証の失敗（業務上の拒否）かを判定する。
// 配備の不備はfalseになる。呼出側は、拒否と配備の障害で応答を変える。
func IsRejection(err error) bool {
	if _, ok := oidcjws.IsRejection(err); ok {
		return true
	}
	if _, ok := oidcclaim.IsRejection(err); ok {
		return true
	}
	return false
}

// RejectionCode は、拒否の分類を返す。監査・ログにだけ使い、
// 利用者へ返す文言には使わない（どの条件で落ちたかを漏らさない）。
// 拒否でなければ空文字列を返す。
func RejectionCode(err error) string {
	if rejection, ok := oidcjws.IsRejection(err); ok {
		return rejection.Code
	}
	if rejection, ok := oidcclaim.IsRejection(err); ok {
		return rejection.Code
	}
	return ""
}

// Describe は、運用者向けの短い説明を返す。拒否・配備不備を区別する。
// 利用者へそのまま返さない。
func Describe(err error) string {
	if err == nil {
		return "verified"
	}
	if code := RejectionCode(err); code != "" {
		return fmt.Sprintf("token rejected: %s", code)
	}
	return fmt.Sprintf("deployment defect: %v", err)
}

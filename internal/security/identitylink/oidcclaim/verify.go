// Package oidcclaim は、OIDCのIDトークンが持つclaimを、配備が固定した期待値と
// 照合する境界である。
//
// ここで行うのは**claimの照合**だけである。署名の検証、JWKSの取得と鍵の更新、
// Discovery、Authorization Code + PKCE、state/nonce、Session/Cookieは扱わない。
// それらは選択したIdP接続の責務であり、ADR-0044に従ってCoreの外に置く
// （#3412の認証方式Provider適合契約）。
//
// このパッケージが決めるのは「検証済みのトークンだと主張するclaimの組を、
// 配備が期待する発行者・対象・時刻に照合して、ExternalIdentityとして使えるか」だけである。
// 署名を検証していない入力をここへ渡してはならない。呼出側は、署名検証済みの
// claimだけを渡す。この前提を型で強制することはできないため、呼出側の契約として明記する。
package oidcclaim

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
)

// ClockSkew は、exp・iat・nbf の判定に許す最大のずれである。
// 配備が決める。このパッケージは既定値を与えない。
type Config struct {
	// ExpectedIssuer は、配備が選択したIdPの発行者である。
	// 末尾の"/"、既定ポート、大小文字を正規化しない。完全一致だけを受理する。
	ExpectedIssuer string
	// ClientID は、このRPの client_id である。audに含まれることを要求する。
	ClientID string
	// ClockSkew は時刻判定の許容幅である。負値は拒否する。
	ClockSkew time.Duration
}

// Claims は、署名検証済みのトークンから取り出したclaimである。
//
// AudとAzpのJSON表現は、仕様上 aud が文字列または文字列配列でありうるため
// Audience型で受ける。それ以外の項目は素直な型で受ける。
type Claims struct {
	Iss string   `json:"iss"`
	Sub string   `json:"sub"`
	Aud Audience `json:"aud"`
	Azp string   `json:"azp"`
	Exp int64    `json:"exp"`
	Iat int64    `json:"iat"`
	Nbf int64    `json:"nbf"`
}

// Audience は、JWTの aud が文字列でも配列でも受け取れるようにする。
type Audience []string

// UnmarshalJSON は、文字列・文字列配列・null を受け取る。
// それ以外の型は拒否する。空配列は「audienceが無い」として扱い、呼出側で拒否する。
func (a *Audience) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		return errors.New("audience is empty")
	}
	if string(data) == "null" {
		*a = nil
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*a = Audience{single}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return fmt.Errorf("audience must be a string or an array of strings: %w", err)
	}
	*a = Audience(many)
	return nil
}

// Rejection は、claimの照合が成立しなかった理由である。
// これは業務上の拒否であり、実行エラーではない。
type Rejection struct {
	// Code は、配備のログや監査に残す短い分類である。
	// 利用者へ返す文言にしない（どの条件で落ちたかを漏らさない）。
	Code string
}

func (r Rejection) Error() string { return "oidc claim rejected: " + r.Code }

// 拒否の分類。利用者へは区別せずに返し、ログ・監査でだけ区別する。
const (
	ReasonIssuerMissing     = "issuer_missing"
	ReasonIssuerMismatch    = "issuer_mismatch"
	ReasonSubjectMissing    = "subject_missing"
	ReasonAudienceMissing   = "audience_missing"
	ReasonClientNotAudience = "client_not_in_audience"
	ReasonAzpRequired       = "azp_required"
	ReasonAzpMismatch       = "azp_mismatch"
	ReasonExpired           = "expired"
	ReasonIssuedInFuture    = "issued_in_future"
	ReasonNotYetValid       = "not_yet_valid"
	ReasonExpiryMissing     = "expiry_missing"
	ReasonIssuedAtMissing   = "issued_at_missing"
)

// Verified は、照合に成功した結果である。IssuerとSubjectはclaimの値をそのまま持つ。
// 正規化しない。decidedbinding.ExternalIdentity へそのまま渡せる。
type Verified struct {
	Issuer  string
	Subject string
	// Audience は、照合したaudである。呼出側が監査に使えるようそのまま返す。
	Audience Audience
	// ExpiresAt はトークンのexpである。Sessionの寿命をこの値へ合わせるかは
	// HostのPolicyが決める。このパッケージは決めない。
	ExpiresAt time.Time
}

// Identity は、検証済みclaimをIdentity Linkの外部識別子へ写す。
// ProviderIDは配備が選んだ認証Providerの識別子であり、このパッケージは知らない。
func (v Verified) Identity(providerID string) decidedbinding.ExternalIdentity {
	return decidedbinding.ExternalIdentity{
		ProviderID: providerID,
		Issuer:     v.Issuer,
		Subject:    v.Subject,
	}
}

// Verify は、署名検証済みのclaimを配備の期待値と照合する。
//
// 返すerrorは二種類に分かれる。
//
//   - Rejection（errors.Asで取り出せる）: claimが期待に合わないという業務上の拒否。
//   - それ以外: 配備の構成不備（期待発行者・client_id・時計の欠落、負のClockSkew）。
//
// 「トークンが不正」と「この配備が照合できない」を混ぜない。
func Verify(claims Claims, config Config, now func() time.Time) (Verified, error) {
	if now == nil {
		return Verified{}, errors.New("oidc claim verification requires a clock")
	}
	if config.ExpectedIssuer == "" {
		return Verified{}, errors.New("oidc claim verification requires an expected issuer")
	}
	if config.ClientID == "" {
		return Verified{}, errors.New("oidc claim verification requires a client identity")
	}
	if config.ClockSkew < 0 {
		return Verified{}, errors.New("oidc claim verification requires a non-negative clock skew")
	}
	current := now()

	// 発行者は完全一致だけを受理する。正規化は別の発行者を同じものにする。
	if claims.Iss == "" {
		return Verified{}, Rejection{Code: ReasonIssuerMissing}
	}
	if claims.Iss != config.ExpectedIssuer {
		return Verified{}, Rejection{Code: ReasonIssuerMismatch}
	}
	if claims.Sub == "" {
		return Verified{}, Rejection{Code: ReasonSubjectMissing}
	}

	// audは必須である。空のaudを「このclient向け」と解釈しない。
	if len(claims.Aud) == 0 {
		return Verified{}, Rejection{Code: ReasonAudienceMissing}
	}
	clientInAudience := false
	for _, audience := range claims.Aud {
		if audience == config.ClientID {
			clientInAudience = true
			break
		}
	}
	if !clientInAudience {
		return Verified{}, Rejection{Code: ReasonClientNotAudience}
	}
	// audが複数ある場合、azpは必須であり、client_idと一致しなければならない。
	// 単一audではazpは不要であり、あっても照合しない（仕様どおり）。
	if len(claims.Aud) > 1 {
		if claims.Azp == "" {
			return Verified{}, Rejection{Code: ReasonAzpRequired}
		}
		if claims.Azp != config.ClientID {
			return Verified{}, Rejection{Code: ReasonAzpMismatch}
		}
	}

	// 期限は必須である。expの無いトークンを無期限として受理しない。
	if claims.Exp == 0 {
		return Verified{}, Rejection{Code: ReasonExpiryMissing}
	}
	expiry := time.Unix(claims.Exp, 0).UTC()
	// expは「この時刻より後は無効」である。ClockSkewの分だけ遅れて判定する。
	if !current.Before(expiry.Add(config.ClockSkew)) {
		return Verified{}, Rejection{Code: ReasonExpired}
	}

	// iatは必須である。発行時刻の無いトークンを受理しない。
	if claims.Iat == 0 {
		return Verified{}, Rejection{Code: ReasonIssuedAtMissing}
	}
	issuedAt := time.Unix(claims.Iat, 0).UTC()
	// 未来の発行時刻は、時計のずれの範囲を超えていれば拒否する。
	if issuedAt.After(current.Add(config.ClockSkew)) {
		return Verified{}, Rejection{Code: ReasonIssuedInFuture}
	}

	// nbfは任意である。ある場合は、その時刻より前を拒否する。
	if claims.Nbf != 0 {
		notBefore := time.Unix(claims.Nbf, 0).UTC()
		if current.Add(config.ClockSkew).Before(notBefore) {
			return Verified{}, Rejection{Code: ReasonNotYetValid}
		}
	}

	return Verified{
		Issuer:    claims.Iss,
		Subject:   claims.Sub,
		Audience:  append(Audience(nil), claims.Aud...),
		ExpiresAt: expiry,
	}, nil
}

// IsRejection は、errorが業務上の拒否かを判定する。
// 呼出側は、拒否と実行エラーを別の応答へ写す。
func IsRejection(err error) (Rejection, bool) {
	var rejection Rejection
	if errors.As(err, &rejection) {
		return rejection, true
	}
	return Rejection{}, false
}

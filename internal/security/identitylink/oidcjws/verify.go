// Package oidcjws は、JWS形式のOIDC IDトークンの**署名**を検証する境界である。
//
// 隣のパッケージ oidcclaim がclaimの意味を照合するのに対し、こちらは「そのclaimが
// 主張された発行者の鍵で署名されているか」だけを確かめる。二つを一つの関数に
// まとめないのは、署名の失敗とclaimの不一致で、利用者・運用者へ伝える意味も、
// 調べる場所も違うためである。
//
// 扱わないこと：JWKSの取得と更新、Discovery、nonce、Authorization Code + PKCE、
// key rotationの猶予、鍵の失効伝播。鍵の集合は配備が与える。ADR-0044に従い、
// これらはCoreの外の認証Provider接続の責務である（#3412/#5840）。
//
// このパッケージは**暗号学的な検証だけ**を行う。成功は「この鍵でこの署名が正しい」
// ことを意味し、発行者が信頼できること、tokenが現在有効であること、claimの意味が
// 正しいことを意味しない。呼出側は成功後に oidcclaim.Verify を通し、
// 現在のTrust Policyで鍵が許可されていることを確かめる。
package oidcjws

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Algorithm は、この境界が受理するJWSのalgである。
//
// "none"を含め、ここに無いalgはすべて拒否する。algの選択を呼出側の自由にすると、
// 鍵の種類と署名方式の取り違え（alg confusion）を許す。
type Algorithm string

const (
	AlgRS256 Algorithm = "RS256"
	AlgRS384 Algorithm = "RS384"
	AlgRS512 Algorithm = "RS512"
	AlgES256 Algorithm = "ES256"
	AlgES384 Algorithm = "ES384"
	AlgES512 Algorithm = "ES512"
	AlgEdDSA Algorithm = "EdDSA"
)

// supported は、この実装が実際に検証できるalgだけを並べる。
// 追加するときは verifySignature の分岐と対で足す。
var supported = map[Algorithm]bool{
	AlgRS256: true,
	AlgRS384: true,
	AlgRS512: true,
	AlgES256: true,
	AlgES384: true,
	AlgES512: true,
	AlgEdDSA: true,
}

// Key は、配備が信頼する検証鍵の一つである。
//
// KidはJWSヘッダーのkidと完全一致で照合する。空のkidを持つ鍵を、kidを名乗る
// ヘッダーへ適用しない。鍵の選択はkidで行い、algの一致で絞る。
//
// Public は alg に対応する型でなければならない（*rsa.PublicKey / *ecdsa.PublicKey /
// ed25519.PublicKey）。型がalgと合わない鍵は、その鍵を使う時点で拒否する。
type Key struct {
	Kid    string
	Alg    Algorithm
	Public any
}

// Header は、JWSの保護ヘッダーである。
// この実装が読む項目だけを持つ。未知の項目があっても拒否しない（仕様上許される）。
type Header struct {
	Alg  Algorithm `json:"alg"`
	Kid  string    `json:"kid"`
	Typ  string    `json:"typ"`
	Crit []string  `json:"crit"`
}

// Token は、解析済みのJWSである。
type Token struct {
	Header Header
	// Claims は検証済みのペイロードの生byteである。
	// 呼出側が oidcclaim で解釈する。
	Claims []byte
	// signingInput は署名対象のbyte列（base64(header) + "." + base64(payload)）である。
	signingInput []byte
	signature    []byte
}

// Rejection は、トークンが受け入れられなかった理由である。
// 業務上の拒否であり、実行エラーではない。
type Rejection struct {
	Code string
}

func (r Rejection) Error() string { return "oidcjws rejected: " + r.Code }

// 拒否の分類。利用者へは区別せずに返し、ログ・監査でだけ区別する。
const (
	ReasonMalformed       = "malformed_token"
	ReasonUnsupportedAlg  = "unsupported_alg"
	ReasonCriticalHeader  = "unsupported_critical_header"
	ReasonKeyNotFound     = "verification_key_not_found"
	ReasonKeyAlgMismatch  = "verification_key_alg_mismatch"
	ReasonKeyTypeMismatch = "verification_key_type_mismatch"
	ReasonBadSignature    = "bad_signature"
)

// Parse は、compact形式のJWSを解析する。**署名は検証しない。**
// 署名まで確かめるには Verify を使う。
//
// 返すerrorは、文法の誤り（業務上の拒否）だけである。nilの入力、部分が欠けた
// トークン、base64の誤り、ヘッダーのJSON不正を拒否する。
func Parse(token string) (Token, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Token{}, Rejection{Code: ReasonMalformed}
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Token{}, Rejection{Code: ReasonMalformed}
	}
	var header Header
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return Token{}, Rejection{Code: ReasonMalformed}
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Token{}, Rejection{Code: ReasonMalformed}
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Token{}, Rejection{Code: ReasonMalformed}
	}
	return Token{
		Header:       header,
		Claims:       claims,
		signingInput: []byte(parts[0] + "." + parts[1]),
		signature:    signature,
	}, nil
}

// Verify は、トークンの署名を、配備が信頼する鍵のいずれかで検証する。
//
// 受理の条件は三つである。
//
//  1. algがこの実装の対応一覧にある。
//  2. crit に未知の拡張が無い（理解できない拡張を無視しない）。
//  3. kidとalgの両方に一致する鍵で署名が正しい。
//
// 鍵が一つも一致しなければ ReasonKeyNotFound、署名が合わなければ ReasonBadSignature。
// どちらも業務上の拒否であり、実行エラーではない。
func Verify(token Token, keys []Key) error {
	if len(keys) == 0 {
		return errors.New("oidcjws verification requires at least one trusted key")
	}
	if !supported[token.Header.Alg] {
		return Rejection{Code: ReasonUnsupportedAlg}
	}
	// crit は「実装が理解しなければならない拡張」を名指す。理解できないものを
	// 黙って無視すると、意味を変えても気づかない。この実装はどの拡張も
	// 理解しないため、crit が一つでもあれば拒否する。
	if len(token.Header.Crit) > 0 {
		return Rejection{Code: ReasonCriticalHeader}
	}

	// kidMatched は、kidが一致する鍵が存在したかである。
	// algまで一致した鍵が一つも無い場合、ReasonKeyNotFound（配備がこのkidを
	// 知らない）と ReasonKeyAlgMismatch（kidは知っているがalgが違う）は
	// 運用者の調べどころが違うため、区別して返す。
	kidMatched := false
	matched := false
	for _, key := range keys {
		if key.Kid != token.Header.Kid {
			continue
		}
		kidMatched = true
		if key.Alg != token.Header.Alg {
			// kidは合うがalgが違う。署名方式の取り違えを試みる攻撃と、
			// 鍵の設定誤りの両方がありうるので、署名を試さずに不一致として記録する。
			continue
		}
		matched = true
		if err := verifySignature(key.Public, token.Header.Alg, token.signingInput, token.signature); err != nil {
			if errors.Is(err, errKeyTypeMismatch) {
				return Rejection{Code: ReasonKeyTypeMismatch}
			}
			// この鍵では合わなかった。同じkidの別鍵があるかもしれないので続ける。
			continue
		}
		return nil
	}
	if !matched {
		if kidMatched {
			return Rejection{Code: ReasonKeyAlgMismatch}
		}
		return Rejection{Code: ReasonKeyNotFound}
	}
	return Rejection{Code: ReasonBadSignature}
}

var errKeyTypeMismatch = errors.New("verification key type does not match the declared algorithm")

// verifySignature は、algごとに署名を検証する。
// algは supported で確認済みであることを前提とする。
func verifySignature(public any, alg Algorithm, signingInput, signature []byte) error {
	switch alg {
	case AlgRS256, AlgRS384, AlgRS512:
		key, ok := public.(*rsa.PublicKey)
		if !ok || key == nil {
			return errKeyTypeMismatch
		}
		hashed, hash, err := hashFor(alg, signingInput)
		if err != nil {
			return err
		}
		if err := rsa.VerifyPKCS1v15(key, hash, hashed, signature); err != nil {
			return fmt.Errorf("rsa signature does not verify: %w", err)
		}
		return nil

	case AlgES256, AlgES384, AlgES512:
		key, ok := public.(*ecdsa.PublicKey)
		if !ok || key == nil {
			return errKeyTypeMismatch
		}
		// algと曲線の対応を確かめる。ES256をP-384の鍵で検証すると、
		// ハッシュ長と曲線が予想と違う組み合わせになる。
		if err := checkCurve(alg, key.Curve); err != nil {
			return err
		}
		hashed, _, err := hashFor(alg, signingInput)
		if err != nil {
			return err
		}
		if !ecdsa.VerifyASN1(key, hashed, signature) {
			return errors.New("ecdsa signature does not verify")
		}
		return nil

	case AlgEdDSA:
		key, ok := public.(ed25519.PublicKey)
		if !ok {
			return errKeyTypeMismatch
		}
		// EdDSAはハッシュを使わず、署名対象のbyte列をそのまま渡す。
		if !ed25519.Verify(key, signingInput, signature) {
			return errors.New("ed25519 signature does not verify")
		}
		return nil

	default:
		return Rejection{Code: ReasonUnsupportedAlg}
	}
}

// hashFor は、algに対応するハッシュ関数を返す。EdDSAはハッシュを使わないため
// ここへ来ない（呼出側が先に分岐する）。
func hashFor(alg Algorithm, input []byte) ([]byte, crypto.Hash, error) {
	switch alg {
	case AlgRS256, AlgES256:
		sum := sha256.Sum256(input)
		return sum[:], crypto.SHA256, nil
	case AlgRS384, AlgES384:
		sum := sha512.Sum384(input)
		return sum[:], crypto.SHA384, nil
	case AlgRS512, AlgES512:
		sum := sha512.Sum512(input)
		return sum[:], crypto.SHA512, nil
	default:
		return nil, 0, Rejection{Code: ReasonUnsupportedAlg}
	}
}

// checkCurve は、ECDSAのalgと曲線の対応を確かめる。
func checkCurve(alg Algorithm, curve elliptic.Curve) error {
	want, ok := map[Algorithm]elliptic.Curve{
		AlgES256: elliptic.P256(),
		AlgES384: elliptic.P384(),
		AlgES512: elliptic.P521(),
	}[alg]
	if !ok || curve != want {
		return errKeyTypeMismatch
	}
	return nil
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

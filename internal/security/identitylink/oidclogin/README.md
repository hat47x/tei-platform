# identitylink oidclogin

OIDCのIDトークンを受け取り、**署名の検証 → claimの照合**をこの順で行う一つの入口である。

## なぜ一つの入口にするか

`oidcjws` と `oidcclaim` は別々の問いに答えるが、呼出側が順序を誤ると意味が壊れる。**claimだけを照合して署名を飛ばすと、攻撃者が任意の `iss` / `sub` を名乗れる。** このパッケージはその順序を一箇所に閉じ込め、呼出側が順序を選べないようにする。

```
Verify(token, config, now)
  1. oidcjws.Parse          — 形式を読む（署名はまだ見ない）
  2. oidcjws.Verify         — 署名を検証する
  3. oidcclaim.Verify       — claimを期待値と照合する
```

2を飛ばして3だけを行う経路は、このパッケージには無い。

## 使い方

```go
verified, err := oidclogin.Verify(token, oidclogin.Config{
    ProviderID:     "corp-idp",
    ExpectedIssuer: "https://idp.example.test/tenant-a",
    ClientID:       "tei-order-entry",
    ClockSkew:      30 * time.Second,
    Keys:           keys, // 配備が信頼する鍵集合
}, time.Now)

switch {
case err == nil:
    // verified.Identity を identitylink へ渡す
case oidclogin.IsRejection(err):
    // 認証失敗。oidclogin.RejectionCode(err) をログ・監査へ。
default:
    // 配備の不備。認証失敗として利用者へ返さない。
}
```

## 拒否と配備の不備

| 区分 | 例 | 扱い |
| --- | --- | --- |
| 拒否（`IsRejection`がtrue） | 形式不正・未対応alg・鍵不一致・署名不一致・issuer/aud/exp/subの不一致 | 認証失敗 |
| 配備の不備 | 鍵集合が空、`ProviderID`/期待発行者/`client_id`/時計の欠落 | 配備の障害。認証失敗として報告しない |

`RejectionCode` はログ・監査にだけ使い、**利用者へ返す文言に使わない**（どの条件で落ちたかを漏らさない）。

## ペイロードの入れ替えを拒否する

署名は `base64(header) + "." + base64(payload)` に対して行われる。このパッケージは**署名が覆ったbyte列**をclaimの照合に渡すため、署名後にpayloadだけを差し替えたトークンは拒否される（`TestVerifyRefusesAPayloadSwap`）。

## 変異試験で確認したこと

署名検証の呼出しを無効化する変異（`err != nil && false`）を入れると、**三つの試験が独立に落ちる**：

- `TestVerifyRefusesAGoodClaimWithABadSignature`（信頼されない鍵で署名）
- `TestVerifyRefusesMalformedAndUnsupportedTokens/alg_none`
- `TestVerifyRefusesAPayloadSwap`

順序を守っていることを、一つの試験ではなく複数の角度から支えている。

## このパッケージが保証しないこと

- **発行者が信頼できること**。署名が正しいことは「この鍵でこの署名が正しい」ことだけを意味する。
- **鍵が現在Trustされていること**。鍵の採用可否は呼出側のPolicyが決める（[#5840](https://github.com/hat47x/tei-platform/issues/5840)）。
- **JWKSの取得・更新・失効伝播**。鍵集合は配備が与える。
- **Discovery、Authorization Code + PKCE、state/nonce、redirect URI**（[#3412](https://github.com/hat47x/tei-platform/issues/3412)）。
- **Session/Cookie/CSRF**（[#1043](https://github.com/hat47x/tei-platform/issues/1043)）。
- **SAML**（別Owner）。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
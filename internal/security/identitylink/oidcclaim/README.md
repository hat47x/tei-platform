# identitylink oidcclaim

OIDCのIDトークンが持つclaimを、配備が固定した期待値と照合する境界である。

## ここで行うこと・行わないこと

**行うこと**：署名検証済みのclaimを、期待する発行者・client_id・時刻に照合し、`identitylink.ExternalIdentity` として使えるかを決める。

**行わないこと**：署名の検証、JWKSの取得と鍵の更新、Discovery、Authorization Code + PKCE、state/nonce、Session/Cookie、ログイン画面。これらは選択したIdP接続の責務であり、[ADR-0044](../../../../plan/adr/0044-authentication-not-a-core-concern.md) に従ってCoreの外に置く。

**このパッケージは署名を検証しない。** 呼出側は、署名検証済みのclaimだけを渡さなければならない。この前提は型では強制できない。

## 照合する項目

| 項目 | 規則 | 拒否code |
| --- | --- | --- |
| `iss` | 期待発行者と**完全一致**。末尾`/`、既定ポート、大小文字を正規化しない | `issuer_missing` / `issuer_mismatch` |
| `sub` | 非空。空のままidentitylinkへ渡さない | `subject_missing` |
| `aud` | 非空で、`client_id` を含む | `audience_missing` / `client_not_in_audience` |
| `azp` | `aud` が複数のとき必須で、`client_id` と一致 | `azp_required` / `azp_mismatch` |
| `exp` | 必須。`now >= exp + skew` を期限切れとする（半開区間） | `expiry_missing` / `expired` |
| `iat` | 必須。`now + skew` より未来の発行時刻を拒否 | `issued_at_missing` / `issued_in_future` |
| `nbf` | 任意。あるとき `now + skew < nbf` を拒否 | `not_yet_valid` |

`ClockSkew` は配備が決める。このパッケージは既定値を与えない。

## 拒否と実行エラーの区別

- **拒否**（`IsRejection` がtrue）：トークンのclaimが期待に合わない。業務上の拒否であり、呼出側は認証失敗として扱う。`Code` はログ・監査に残すが、利用者へ返す文言にしない（どの条件で落ちたかを漏らさない）。
- **実行エラー**：配備の構成不備（期待発行者・`client_id`・時計の欠落、負のskew）。これは「トークンが不正」ではない。呼出側は拒否として報告してはならない。

## 使う側の契約

```go
verified, err := oidcclaim.Verify(claims, config, now)
if rejection, ok := oidcclaim.IsRejection(err); ok {
    // 認証失敗。rejection.Code はログへ。
}
if err != nil {
    // 配備の不備。認証失敗として扱わない。
}
identity := verified.Identity("corp-idp") // identitylink へそのまま渡せる
```

`verified.Issuer` / `verified.Subject` はclaimの値をそのまま持つ。正規化しない。`ProviderID` は配備が選んだ認証Providerの識別子であり、このパッケージは知らない。

## NOT RUN / NOT ACCEPTED

- **署名検証**（`alg`の許可、鍵の選択、JWKSの取得・更新・失効）。未実装。
- **実IdPとの接続**。Discovery、Authorization Code + PKCE、state/nonce、redirect URI。未実装（[#3412](https://github.com/hat47x/tei-platform/issues/3412)）。
- SAML Assertionの署名・Audience・Recipient・InResponseTo・Replay。**別のOwner**。
- Session・Cookie・CSRF（[#1043](https://github.com/hat47x/tei-platform/issues/1043)）。
- トークンの失効・再認証の間隔・鍵更新の猶予（[#5840](https://github.com/hat47x/tei-platform/issues/5840)）。
- `nonce` / `at_hash` / `c_hash` / `acr` / `amr` の照合。必要になった時点で別途。

このパッケージの合成Go試験は、claim照合の規則だけを固定する。実IdPのトークンで通したという意味ではない。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。

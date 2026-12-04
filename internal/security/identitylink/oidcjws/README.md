# identitylink oidcjws

JWS形式のOIDC IDトークンの**署名**を検証する境界である。

## 隣のパッケージとの分担

| | `oidcjws`（このパッケージ） | `oidcclaim` |
| --- | --- | --- |
| 問い | このclaimは、主張された発行者の鍵で署名されているか | このclaimは、配備の期待する発行者・対象・時刻に合うか |
| 見るもの | `alg` / `kid` / `crit` / 署名 | `iss` / `sub` / `aud` / `azp` / `exp` / `iat` / `nbf` |
| 拒否の意味 | 鍵で検証できない | claimの意味が期待と合わない |

二つを一つの関数にまとめない。署名の失敗とclaimの不一致では、利用者・運用者へ伝える意味も、調べる場所も違う。

**呼出順**：`Parse` → `Verify`（署名）→ `oidcclaim.Verify`（claim）。

## 受理するalg

`RS256` / `RS384` / `RS512` / `ES256` / `ES384` / `ES512` / `EdDSA` の7つだけ。

`none`、`HS256`、`PS256`、および未知のalgは**すべて拒否**する。algの選択を呼出側の自由にすると、鍵の種類と署名方式の取り違え（alg confusion）を許すため、対応表はこのパッケージが持ち、呼出側から変えられない。

## 鍵の選択

`Key{Kid, Alg, Public}` の集合を配備が与える。受理の条件は三つ。

1. `alg` が対応一覧にある
2. `crit` に拡張が無い（この実装はどの拡張も理解しないため、`crit` が一つでもあれば拒否）
3. `kid` と `alg` の**両方**に一致する鍵で署名が正しい

`kid` は完全一致で照合する。空の `kid` を持つ鍵を、`kid` を名乗るヘッダーへ適用しない。

**`kid` が一致して `alg` が違う鍵は、署名を試さず不一致として扱う。** 署名方式の取り違えを試みる攻撃と、鍵の設定誤りの両方がありうるため。

同じ `kid` の鍵が複数ある場合（鍵更新の移行期間）、正しい鍵が見つかるまで試す。

## 鍵の型とalgの対応

| alg | 鍵の型 | ハッシュ |
| --- | --- | --- |
| `RS256` / `ES256` | `*rsa.PublicKey` / `*ecdsa.PublicKey` (P-256) | SHA-256 |
| `RS384` / `ES384` | 同上 / P-384 | SHA-384 |
| `RS512` / `ES512` | 同上 / P-521 | SHA-512 |
| `EdDSA` | `ed25519.PublicKey` | なし（入力をそのまま検証） |

ECDSAはalgと曲線の対応も確かめる。`ES256` を P-384 の鍵で検証すると、ハッシュ長と曲線が予想と違う組み合わせになるため、`ReasonKeyTypeMismatch` として拒否する。

## 拒否と実行エラー

- **拒否**（`IsRejection` がtrue）：`malformed_token` / `unsupported_alg` / `unsupported_critical_header` / `verification_key_not_found` / `verification_key_alg_mismatch` / `verification_key_type_mismatch` / `bad_signature`。業務上の拒否であり、認証失敗として扱う。`Code` はログ・監査にだけ残す。
- **実行エラー**：鍵集合が空（配備の不備）。拒否として報告してはならない。

## このパッケージが保証しないこと

- **発行者の信頼**。署名が正しいことは「この鍵でこの署名が正しい」ことだけを意味する。鍵が現在Trustされているかは呼出側のPolicyが決める。
- **トークンの現在性**。`exp` / `iat` / `nbf` の判定は `oidcclaim` の責務である。
- **JWKSの取得・更新・失効伝播**。鍵集合は配備が与える。`#3412` / `#5840` のOwner。
- **Discovery、Authorization Code + PKCE、state/nonce、redirect URI**。`#3412`。
- **Session/Cookie/CSRF**。`#1043`。

## 変更履歴に残すべきこと

実装中、RSAの署名検証を無効化する変異（`err != nil && false`）を入れても**全試験が通った**。RSAの「署名が合わない」経路を試験していなかったためである。`TestVerifyRejectsABadRSASignature` と `TestVerifyRejectsABadECDSASignature` を足した後、同じ変異が試験で捕捉されることを確認した。

署名検証の試験は、**正しい署名が通ること**と**壊れた署名が落ちること**を対で持たなければ意味がない。片方だけでは、検証を丸ごと外しても緑になる。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
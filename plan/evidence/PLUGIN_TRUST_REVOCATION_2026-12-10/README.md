# 鍵台帳と失効一覧を、実バイト列で通す（2026-12-10）

- 対象: 設計 [PLUGIN_TRUST_DIRECTORY_2026-12-09.md](../../design/PLUGIN_TRUST_DIRECTORY_2026-12-09.md)（実装済み）と [PLUGIN_REVOCATION_2026-12-10.md](../../design/PLUGIN_REVOCATION_2026-12-10.md)（実装済み）が定める経路
- 位置づけ: **実CLIの観測**。前の証跡 [PLUGIN_SIGNATURE_INSTALL_2026-12-09](../PLUGIN_SIGNATURE_INSTALL_2026-12-09/README.md) が署名と導入を通したのに続き、**鍵台帳の束縛と失効の拒否**を実材料化したSB-1バイト列と実CLIで通す
- 観測した版: `723f3b9f4`（origin/main、trust-directory と revocation の両実装を含む）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（この実行では Windows PowerShell で同じ手順を踏んだ。手順は等しい）

## 何を確かめたか

**呼び手が台帳で保証した鍵の署名は束縛され、失効一覧に載った鍵の署名は拒否される**ことを、実材料化したSB-1パッケージと実CLIで通す。台帳・失効一覧・sidecar の3文書は、証跡観測用の小さな補助プログラム（[evidencegen](evidencegen/main.go)）が `plugin.MaterializePluginPackage`・`plugin.SignPluginPackage`・`plugin.EncodePluginTrustDirectory`・`plugin.EncodePluginRevocationList` を呼んで作ったものであり、**製品CLIには手書きのJSONを渡していない**。

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `plugin-package-verify -trusted-keys`（台帳） | `signature.status:"verified"`＋**`keyBinding.status:"bound"`**＋`trustedCount:1`＋`boundTo.publisher:"publisher.trust"`。束縛の答えが台帳の項目を名指す | [`raw/01-verify-directory-bound.json`](raw/01-verify-directory-bound.json) |
| `plugin-package-verify -revocations`（署名鍵を載せていない一覧） | **`signature.status:"verified"` のまま**——失効一覧は過剰に拒否しない。載せる鍵として署名鍵と**別の鍵**を生成したので、この観測の正直さは作り込みではない | [`raw/02-verify-unlisted-key-verifies.json`](raw/02-verify-unlisted-key-verifies.json) |
| `plugin-package-verify -revocations`（署名鍵を載せた一覧） | **`signature.status:"refused"`＋`SIGNATURE_KEY_REVOKED`**。exit 0——拒否は完了した観測。**失効は有効性に優先する** | [`raw/03-verify-revoked-refused.json`](raw/03-verify-revoked-refused.json) |
| 台帳と反復フラグに同じ組 | **入力失敗（exit 2）**: `the pair … appears in both -trusted-keys and -trusted-key; the caller's intent must be readable one way` | [`raw/04-both-sources-refused.json`](raw/04-both-sources-refused.json) |

## 観測で見つかったことがら

**失効は束縛より先に答えられる。** 設計（§3）のとおり、失効の検査は束縛の前に置かれており、載った鍵の `keyBinding` 欄は現れない（`03` で `signature` 内に `keyBinding` が無いことを観測済み）。**使えない鍵の束縛は答えとして現れない**——呼び手が束縛を読むとき、bound と読めた鍵は使える鍵である。

**台帳・失効一覧のどちらも供給しなければ、両方の問いは聞かれない。** `01` では失効一覧を供給していないので `revocation-freshness` は答えられず、署名証拠の天井に残る。問いと答えと天井の対応は、前の証跡の語彙判断（§9）と同じ規則である。

## 確立したこと・残すこと

- 確立した: 台帳の束縛観測・失効の拒否観測・過剰拒否でないことの観測・二重供給の拒否観測。**いずれも実材料化したバイト列と実CLIである**
- 残す: 実PostgreSQL・実Providerでの往復、**計画の適用**（別の資格ある操作）、実行時の起動。`notEstablished[]` の語彙（`trust-directory`・`revocation-freshness`・`install-or-enable`）は変わらず列挙される

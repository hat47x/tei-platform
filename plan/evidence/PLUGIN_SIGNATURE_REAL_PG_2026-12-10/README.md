# Publisher署名・当時の導入Plan経路を実PostgreSQL読みと並べた観測（2026-12-10）

> Historical CLI evidence from before #7155 Plan v1. `raw/07-plan-install.json` and the README’s install-plan reference describe that old result contract; raw JSON is retained as historical evidence, not as a current fixture.

- 対象: 設計 [PLUGIN_SIGNATURE_VERIFY_2026-12-08.md](../../design/PLUGIN_SIGNATURE_VERIFY_2026-12-08.md)・[PLUGIN_TRUST_DIRECTORY_2026-12-09.md](../../design/PLUGIN_TRUST_DIRECTORY_2026-12-09.md)・[PLUGIN_REVOCATION_2026-12-10.md](../../design/PLUGIN_REVOCATION_2026-12-10.md) が定める経路
- 位置づけ: **実環境での往復証跡**。前の証跡（[PLUGIN_SIGNATURE_INSTALL_2026-12-09](../PLUGIN_SIGNATURE_INSTALL_2026-12-09/README.md)・[PLUGIN_TRUST_REVOCATION_2026-12-10](../PLUGIN_TRUST_REVOCATION_2026-12-10/README.md)）はローカルの実CLI観測だった。この証跡は、**実PostgreSQLの使い捨てデータベースから行を読む経路と同じWorkspace・同じCLIバイナリで**、署名・鍵台帳・失効一覧・導入計画を通す
- 観測した版: `bbdae9844`（origin/main）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)。CIでは [tei-plugin-signature-real-pg-ci.yml](../../../.github/workflows/tei-plugin-signature-real-pg-ci.yml) がサービスコンテナで同じ手順を実行する
- **実PostgreSQL試験**: `cmd/tei/plugin_signature_real_pg_test.go`（DSN未設定ならskip、SKIPは失敗として扱う）

## 何を確かめたか

**署名・鍵台帳・失効一覧・導入計画の経路と、実PostgreSQLから宣言したQueryを通して行を読む経路が、同じWorkspace・同じCLIバイナリ・同じ版で並んで成立する**こと。プラグイン経路は読み取り専用であり、観測の前後で実DB読みが同じ3行を返すことも確かめた（**プラグイン経路が実DB読みを乱さない**）。

3文書（パッケージ・sidecar・台帳・失効一覧）は、証跡観測用の小さな補助プログラム（[evidencegen](evidencegen/main.go)）が `plugin.MaterializePluginPackage`・`plugin.SignPluginPackage`・`plugin.EncodePluginTrustDirectory`・`plugin.EncodePluginRevocationList` を呼んで作ったものであり、**製品CLIには手書きのJSONを渡していない**。

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `desired-schema`（実DB読みの前提） | 宣言からDDLを生成（3,052バイト） | [`raw/01-desired-schema.sql`](raw/01-desired-schema.sql) |
| `view`（実PostgreSQL読み） | `ok:true`、**3行**（Seedどおり order_id 1001〜1003） | [`raw/03-real-db-read.json`](raw/03-real-db-read.json) |
| `plugin-package-verify`（署名なし） | `verified:true`、**`signature` 欄は現れない** | [`raw/04-verify-no-signature.json`](raw/04-verify-no-signature.json) |
| `plugin-package-verify -signature -trusted-keys` | `signature.status:"verified"`＋**`keyBinding.status:"bound"`**（`trustedCount:1`）。台帳の項目が束縛の答えを名指す | [`raw/05-verify-directory-bound.json`](raw/05-verify-directory-bound.json) |
| `plugin-package-verify -revocations`（署名鍵を載せていない一覧） | **`signature.status:"verified"` のまま**——失効一覧は過剰に拒否しない | [`raw/06-verify-unlisted-key-verifies.json`](raw/06-verify-unlisted-key-verifies.json) |
| `plugin-plan -action install -package` | **実Workspaceの宣言に足したとき**、`action:"install"`、`additional[]` に `tei.evidence.realpg`、`confirmationRequired:true` | [`raw/07-plan-install.json`](raw/07-plan-install.json) |

**実DB読みとプラグイン経路の往復**: 観測の前後で `view` が返す行は同一（Seedで固定した3行）。プラグイン経路は読み取り専用であり、実DB読みを乱さない。

## 確立したこと・残すこと

- 確立した: **実環境（実PostgreSQL・実Providerの環境での実DB読みと並べて）**での署名・台帳・失効・導入計画の往復。CIで毎回走る試験（`cmd/tei/plugin_signature_real_pg_test.go`）として固定した
- 残す: **計画の適用**（#2550/#2553 の資格ある入口）、**Consumer採用**（#1104/#1105/#2604/#951）、**実行権限の発行**（同左）、実行時の起動。`notEstablished[]` の語彙（`trust-directory`・`revocation-freshness`・`install-or-enable`）は変わらず列挙される

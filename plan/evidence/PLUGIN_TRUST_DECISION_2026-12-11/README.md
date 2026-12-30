# 信頼の材料を、当時の決定入口へ渡した観測（2026-12-11）

> Historical CLI evidence from before #7155 Plan v1. The rows showing `plugin-plan -action install` describe that prior command/result contract; current package verification and eligibility belong to `plugin-package-verify` and `plugin-package-adoption`. Raw result JSON is preserved as observed.

- 対象: 設計 [PLUGIN_TRUST_INTO_DECISION_2026-12-11.md](../../design/PLUGIN_TRUST_INTO_DECISION_2026-12-11.md)（実装済み）
- 位置づけ: **実CLIの観測**。前の証跡（[PLUGIN_SIGNATURE_INSTALL_2026-12-09](../PLUGIN_SIGNATURE_INSTALL_2026-12-09/README.md)・[PLUGIN_TRUST_REVOCATION_2026-12-10](../PLUGIN_TRUST_REVOCATION_2026-12-10/README.md)・[PLUGIN_SIGNATURE_REAL_PG_2026-12-10](../PLUGIN_SIGNATURE_REAL_PG_2026-12-10/README.md)）は検査入口と実PostgreSQLを扱った。この証跡は、**決定の入口**（導入判断・導入計画）が同じ信頼材料を受け、**問われて拒否された署名の下で計画を作らない**ことを通す
- 観測した版: `9bce44853`（origin/main）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（材料の生成は前の証跡の `evidencegen` を再利用し、同じ生成コードの複製を作らない）

## 何を確かめたか

**「問われて拒否された署名の下で決定を作らない」ことと、「問われていない署名は拒否でも通過でもない」ことを、実CLIで通す。** あわせて、決定と実PostgreSQLの読みが同じWorkspace・同じバイナリで並んで成立することを見る。

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `plugin-plan -action install`（材料なし） | 計画が作られ、`additional` に `tei.evidence.realpg`。`snapshot.incoming.trust` は **`signature:"not-asked"`・`revocationAsked:false`**。署名者と束縛の欄は**現れない**——問いを省いた計画が署名済みに見えない | [`raw/01-plan-install-unasked.json`](raw/01-plan-install-unasked.json) |
| `plugin-plan -action install -signature -trusted-keys` | 計画が作られ、trust は **`signature:"verified"`・`publisher:"publisher.realpg"`・`publicKeyFingerprint`・`keyBinding:"bound"`**。`incoming` に `definitionFingerprint` と `artifactDigest`（実際に読んだバイト列の digest） | [`raw/02-plan-install-verified-bound.json`](raw/02-plan-install-verified-bound.json) |
| `plugin-plan -action install -signature -revocations`（署名鍵を載せた一覧） | **計画は作られない**。`reasons[]` に `incoming-signature-refused`。`additional[]` は空。trust は `signature:"refused"`・`revocationAsked:true`、**`keyBinding` 欄は現れない**（使えない鍵の束縛は答えとして現れない） | [`raw/03-plan-install-refused.json`](raw/03-plan-install-refused.json) |
| `plugin-package-adoption`（材料なし） | `verification` に **`signature` 欄が現れない**（問いが無い） | [`raw/04-adoption-unasked.json`](raw/04-adoption-unasked.json) |
| `plugin-package-adoption -signature -revocations` | `verification.signature.status:"refused"` が載り、**`adoption` の答えは材料なしのときと同一**（`blockers` のコードが同じ `ADOPTION_ENVIRONMENT_DOES_NOT_SELECT`）——「誰が署名したか」と「この環境で解決するか」は別の問い | [`raw/05-adoption-refused-signature.json`](raw/05-adoption-refused-signature.json) |
| `view`（実PostgreSQL読み、同じWorkspace） | `ok:true`、**3行**（Seedどおり） | [`raw/06-real-db-read.json`](raw/06-real-db-read.json) |

## 観測で見つかったことがら

**拒否された署名は、計画の理由として名前を持つ。** 失効した鍵のパッケージはバイト列としては正しいので、「バイト水準の拒否」に合流させると**正しいバイト列を不可とする理由が消える**。設計（§2）のとおり、計画語彙に `incoming-signature-refused` を一つ足して区別した。

**問いの記録と答えが分かれて読める。** `signature:"not-asked"` は問いの記録であり、`verified`／`refused` は答えである。適用側（#2550/#2553）は、`not-asked` と `verified` を**同じ「署名済み」と読まない**——スナップショットは事実であり許可ではない。

## 確立したこと・残すこと

- 確立した: install 計画と導入判断が同じ信頼材料を受け、拒否された署名で計画を作らないこと。`PlanSnapshot.incoming.trust` の語彙と、実PostgreSQL読みとの並立
- 残す: **計画の適用**（#2550/#2553 の資格ある入口。この証跡は事実集合を渡すだけで適用しない）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）

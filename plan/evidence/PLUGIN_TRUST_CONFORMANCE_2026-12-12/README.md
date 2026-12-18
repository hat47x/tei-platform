# 適合性と切替に、信頼の段を置いた観測（2026-12-12）

> Historical CLI evidence from before #7155 Plan v1. This report’s stated `plugin-plan -action install` admission boundary is retired. The raw Conformance and Switch observations remain valid for those separately versioned commands; this README is not current Plan guidance.

- 対象: 設計 [PLUGIN_TRUST_IN_CONFORMANCE_2026-12-12.md](../../design/PLUGIN_TRUST_IN_CONFORMANCE_2026-12-12.md)（実装済み）
- 位置づけ: **実CLIの観測**。前の証跡（[PLUGIN_TRUST_INTO_DECISION の証跡](../PLUGIN_TRUST_DECISION_2026-12-11/README.md)）は検査入口と決定の入口を通した。この証跡は、**総合判断の入口（適合性レポート）と切替**が同じ信頼材料を受け、署名の段が正直に出ることを通す
- 観測した版: `2976e32f53`（origin/main）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（材料の生成は前の証跡の `evidencegen` を再利用し、同じ生成コードの複製を作らない）

## 何を確かめたか

**総合判断の入口が、問いの有無と答えを区別して署名を返す**こと、**適合性の語彙を増やしていない**こと、**天井が問いの有無で動かない**こと、**切替は信頼の事実を別欄で報告し `switchable` を動かさない**ことを、実CLIで固定する。

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `plugin-package-conformance`（材料なし） | `stages[]` は **`bytes:passed`・`signature:not-attempted`・`declaration:passed`・`environment:failed`・`comparison:not-applicable`**。`checked[]` に `signature` は入らず `notChecked[]` に入る。`firstFailure:"environment"`（**署名は失敗として名指されない**） | [`raw/01-conformance-unasked.json`](raw/01-conformance-unasked.json) |
| `plugin-package-conformance -signature -trusted-keys` | **`signature:passed`**、要約は `the signature verified for publisher publisher.realpg and the key binding is bound` | [`raw/02-conformance-verified-bound.json`](raw/02-conformance-verified-bound.json) |
| `plugin-package-conformance -signature -revocations`（署名鍵を載せた一覧） | **`signature:failed`**・コードは **`SIGNATURE_KEY_REVOKED`**（適合性の新コードではない）・**`firstFailure:"signature"`**・`conformant:false` | [`raw/03-conformance-refused.json`](raw/03-conformance-refused.json) |
| `plugin-package-switch`（材料なし） | `targetTrust` 欄は**現れない**（問いが無い）。`switchable:false`（同一バイト列のため `SWITCH_SAME_BYTES`） | [`raw/04-switch-unasked.json`](raw/04-switch-unasked.json) |
| `plugin-package-switch -signature -revocations`（target に失効した署名） | **`targetTrust.signature:"refused"`**・`publisher`・`publicKeyFingerprint`・`revocationAsked:true`、**`switchable` は 04 と同一（false）** | [`raw/05-switch-target-trust-refused.json`](raw/05-switch-target-trust-refused.json) |

**天井（`notEstablished[]`）** は材料なしの 01 でも `publisher-signature`・`publisher-key-binding`・`revocation` を含む。**問いの有無で天井は動かない。**

## 観測で見つかったことがら

**適合性の語彙は増えていない。** 拒否の段は署名の証拠が返した `SIGNATURE_KEY_REVOKED` をそのまま載せている。段を一つ足しても語彙が一つも増えないことは、入口を増やしても語彙が増えないという既存の約束を守っていることの実測である。

**`switchable` は信頼で動かない。** 05 の `targetTrust.signature:"refused"` は切替の事実（喪失・追加・再起動）を止めず、`switchable` は 04 と同じ値を返す。**止める資格は導入の入口が持つ**（`plugin-plan -action install` は拒否する）——切替の問いは「何が変わるか」である。

## 確立したこと・残すこと

- 確立した: 適合性レポートの `signature` 段（順序・語彙の据え置き・天井の固定）と、切替の `targetTrust`（`switchable` 不変）
- 残す: 計画の適用（#2550/#2553 の資格ある入口）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）

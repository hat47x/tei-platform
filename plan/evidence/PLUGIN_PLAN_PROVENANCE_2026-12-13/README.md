# 当時のPlanに事実の出所を追加した観測（2026-12-13）

> Historical pre-Plan-v1 CLI evidence. The origin/target-lock principles remain in the current Plan v1 snapshot, but the old incoming-trust comparison vocabulary in raw Recheck outputs is retired. Raw JSON remains untouched and is not current Recheck v1 response data.

- 対象: 設計 [PLUGIN_PLAN_FACT_PROVENANCE_2026-12-13.md](../../design/PLUGIN_PLAN_FACT_PROVENANCE_2026-12-13.md)（実装済み）
- 位置づけ: **実CLIの観測**。前の証跡（[PLUGIN_PLAN_RECHECK_2026-12-13](../PLUGIN_PLAN_RECHECK_2026-12-13/README.md)）で照合の入口を作った。この証跡は、**その入口が代用ではなく拒否で答える**ことを通す
- 観測した版: origin/main を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)

## 何を確かめたか

**事実を記録するときに出所も記録する**こと、**照合は記録が名指す入力を要求し、代用を拒否する**こと、**update の diff を支える二つ目の lock も記録・要求される**ことを、実CLIで固定する。

## 観測した結果

| 観測 | 結果 | 生データ |
| --- | --- | --- |
| 01 manifest から作った計画 | `snapshot.sourceFingerprintProvenance:"manifest"`。**出所が事実の一部として記録される** | [`raw/01-plan-manifest-provenance.json`](raw/01-plan-manifest-provenance.json) |
| 02 Source Index から作った計画 | 同じ `sourceFingerprint` 欄に index の digest が入り、**`provenance:"source-index"`**。**一つの欄が二つの出所を運ぶ**ことが読み手に見える | [`raw/02-plan-index-provenance.json`](raw/02-plan-index-provenance.json) |
| 03 二つの lock から作った update 計画 | **`pluginLockFingerprint` と `targetLockFingerprint` の両方**が記録される。計画の `diff` はこの二つから作られる | [`raw/03-plan-update-two-locks.json`](raw/03-plan-update-two-locks.json) |
| 04 manifest の記録に index を渡した照合 | **`INVALID_ARGUMENT`**「came from the Workspace manifest; do not pass -source-index, which would compare a different fact」。**代用は移動ではない** | [`raw/04-recheck-substituted-provenance.json`](raw/04-recheck-substituted-provenance.json) |
| 05 index の記録に index を渡さなかった照合 | **`INVALID_ARGUMENT`**「came from a Source Index; recheck requires -source-index」。**再構築できない** | [`raw/05-recheck-missing-index.json`](raw/05-recheck-missing-index.json) |
| 06 記録の出所をそのまま渡した照合 | `ok:true`・**`matches:true`**。`checked[]` に **`source-fingerprint-provenance`** が並ぶ | [`raw/06-recheck-index-matches.json`](raw/06-recheck-index-matches.json) |
| 07 二つの lock の記録に `-target-lock` を渡さなかった照合 | **`INVALID_ARGUMENT`**「was made from a target lock; recheck requires -target-lock」。**diff を支える事実が欠ける** | [`raw/07-recheck-missing-target-lock.json`](raw/07-recheck-missing-target-lock.json) |
| 08 記録した二つの lock を渡した照合 | `ok:true`・**`matches:true`**。`checked[]` に **`target-lock-fingerprint`** が並ぶ | [`raw/08-recheck-two-locks-matches.json`](raw/08-recheck-two-locks-matches.json) |

## 観測で見つかったことがら

**出所を省いた照合は「動いていないものを動いた」と報告し得た。** 04 は、manifest の記録に index を渡すと `sourceFingerprint` が違う値になり、**移動として報告されていたはず**である。しかし実際には何も動いていない——**記録の出所と違う出所で比べただけ**である。だから照合は、移動ではなく**入力エラー**として拒否する。

**update の diff は二つの lock から作られる。** 03 の `diff` は `pluginLockFingerprint` と `targetLockFingerprint` の両方に依存する。07 が示すように、記録が target lock を持つのに照合がそれを受けなければ、**その diff はもはや同じ事実を述べていない**。

**拒否の文言が、何が掛けているかを名指す。** 04・05・07 のメッセージはどれも、欠けている入力と、代用が何を壊すかを述べる。**呼び手は次の一手を知る**。

## 確立したこと・残すこと

- 確立した: `sourceFingerprintProvenance`（`manifest`／`source-index`）と `targetLockFingerprint` の記録、語彙の12語から14語への拡張（決定論的な順）、記録が名指す入力の要求と代用の拒否
- 残す: **計画の適用**（#2550/#2553 の資格ある入口。この証跡は事実を比べるだけで適用しない）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）

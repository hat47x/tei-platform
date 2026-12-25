# 当時の計画snapshotを照合した観測（2026-12-13）

> Historical CLI evidence from before #7155 Plan/Recheck v1. Rows 04/05 record the old install/incoming recheck contract, and all raw JSON remains unchanged as dated output. Current Recheck v1 versions the changed six-word report; it rejects v0 plan envelopes as unsupported.

- 対象: 設計 [PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md](../../design/PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md)（実装済み）
- 位置づけ: **実CLIの観測**。前の証跡（[PLUGIN_TRUST_DECISION_2026-12-11](../PLUGIN_TRUST_DECISION_2026-12-11/README.md)・[PLUGIN_TRUST_CONFORMANCE_2026-12-12](../PLUGIN_TRUST_CONFORMANCE_2026-12-12/README.md)）は信頼の材料を計画と総合判断へ通した。この証跡は、**計画が記録した事実集合が今も同じか**を答える入口を通す
- 観測した版: `ecd158db32`（origin/main）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)

## 何を確かめたか

**適用の前に、記録した事実集合が今も同じかを読み取り専用で照合できる**こと、**移動は拒否ではなく「適用すると危うい理由」として返る**こと、**計画自身の digest が一致しない記録は照合の入口で拒否される**ことを、実CLIで固定する。

## 観測した結果

| 観測 | 結果 | 生データ |
| --- | --- | --- |
| 01 同じ事実での照合 | `ok:true`・**`matches:true`**・`moved:[]`。`checked[]` は `declaration-fingerprint`・`permission`・`plugin-lock-fingerprint`・`settings-version`・`source-fingerprint` の5語。`notEstablished[]` に **`apply`**・`permission-grant`・`runtime-authority`・`consumer-adoption`・`install-or-enable` | [`raw/01-recheck-matches.json`](raw/01-recheck-matches.json) |
| 02 manifest が動いた後の照合 | **`matches:false`**・`moved[]` に **`source-fingerprint`**（`recorded: sha256:c770586a…`／`current: sha256:3da9dd51…`）。**`ok:true` のまま**——移動は拒否ではない | [`raw/02-recheck-moved.json`](raw/02-recheck-moved.json) |
| 03 digest を書き換えた記録 | **`ok:false`・`INVALID_PLAN_DIGEST`**（終了コード2）。計画として作られたものではないので、事実を比べる前に拒否する | [`raw/03-recheck-digest-refused.json`](raw/03-recheck-digest-refused.json) |
| 04 install の記録に `-package` を渡さない | **`ok:false`・`INVALID_ARGUMENT`**「the recorded plan was made from an incoming package; recheck requires -package」。**入力の問題であり、移動ではない** | [`raw/04-recheck-install-without-package.json`](raw/04-recheck-install-without-package.json) |
| 05 同じ入力を渡した install の照合 | `ok:true`・**`matches:true`**・`moved:[]`。`checked[]` は**12語すべて**（incoming の7語を含む） | [`raw/05-recheck-install-matches.json`](raw/05-recheck-install-matches.json) |

## 観測で見つかったことがら

**移動と入力の問題が別の答えになる。** 02 は「動いた」（`ok:true`＋`matches:false`）、04 は「作り直せない」（`ok:false`＋`INVALID_ARGUMENT`）であり、**同じ入口が二つのことを同じ欄で述べない**。移動を入力エラーに混ぜると、呼び手は「事実が動いた」と「渡し忘れた」を区別できない。

**`matches:true` は適用の許可ではない。** 01 と 05 の `notEstablished[]` は `apply` を名指したまま返る。**事実が同じであることは、適用してよいことではない**——適用は #2550/#2553 の資格ある入口に残る。

**install の照合は、同じ入力を要求する。** 05 は `-package` を渡したので incoming の7語まで比べられる。**04 のように入力を省いた照合が「動いていない」と答えるとしたら、それは事実の比較ではなく作り話である**。

## 確立したこと・残すこと

- 確立した: 12語の閉じた語彙・決定論的な順の照合、同じ経路での現在の事実の組み立て、計画自身の digest 検査、移動と入力の問題の区別、「照合は適用ではない」ことを語彙と `authorityLimits` で示すこと
- 残す: **計画の適用**（#2550/#2553 の資格ある入口。この証跡は事実を比べるだけで適用しない）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）

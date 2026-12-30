# 事実の出所を記録しない事実集合は、照合できない（2026-12-13、v0 Plan/Recheck history）

> **現行のPlan v1/Recheck v1 contractではありません。** #7155 PR2でPlanはincoming package/設定versionを含まず、Recheckは6語（宣言・Source fingerprint/出所・current/target Lock fingerprint・permission）を比較します。v0保存Planのdigest/input移行は行わず、このファイルとraw証拠は当時の設計・観測として残します。

Issue: [#2550](https://github.com/hat47x/tei-platform/issues/2550)・[#2553](https://github.com/hat47x/tei-platform/issues/2553)・[#4377](https://github.com/hat47x/tei-platform/issues/4377)

## 1. 現在地と、この設計が決めること

[PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md](PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md) で、記録した `PlanSnapshot` と現在の事実を項目ごとに比べる入口を作った。しかし、**記録した値だけでは再構築できない事実が2つ残っていた**。

1. **`sourceFingerprint` は一つの欄で二つの出所を運ぶ。** `cmd/tei/cli_plugin_plan.go` は `-source-index` があれば Source Index の digest を、無ければ Workspace manifest の SHA256 を、同じ欄に入れる。**照合が出所を省くと、manifest の digest を index の digest と比べて「動いた」と報告する**——実際には何も動いていないのに
2. **update の計画は2つの lock から作られるのに、事実集合は1つしか記録しない。** `Diff` は `Lock` と `TargetLock` の両方から作られ、計画の `digest` に含まれる。しかし snapshot が記録するのは `pluginLockFingerprint` だけだった。**`-target-lock` を省いた、あるいは別の target lock を渡した照合が `matches:true` を返す**——その diff はもはや同じ事実を述べていないのに

この設計が決めること:

1. **事実を記録するときは、その事実を再構築するのに要る出所も記録する**
2. **照合は、記録が名指す出所の入力を要求する。** 別の出所で代用しない——代用は「動いていないものを動いた」と「動いたものを動いていない」の両方を生む
3. 欠落は**入力エラー**であり、移動ではない

## 2. 決定1: 出所は事実の一部である

- `PlanSnapshot` に `sourceFingerprintProvenance`（`manifest`／`source-index`）と `targetLockFingerprint` を足す
- **値が無いときは欄を出さない**（`omitempty`）。計画が manifest から作られていない場合は provenance が無く、target lock から作られていない場合は target lock 指紋が無い。**「無い」を「空」として欄に書かない**
- 出所は**閉じた2語**（`manifest`・`source-index`）。第三の出所が要るときは、語を足す判断をここでする

**捨てた選択肢**: digest の形で出所を見分ける（`sha256:` の後ろを比べる等）。**形は出所を語らない**——manifest と index はどちらも同じ形の digest を返す。出所は記録するほかない。

## 3. 決定2: 照合は記録が名指す入力を要求し、代用を拒否する

- 記録の provenance が `source-index` なら **`-source-index` を要求**する。無ければ `INVALID_ARGUMENT`
- 記録の provenance が `manifest` なら **`-source-index` を拒否**する。渡されれば、それは**別の事実**を比べることになる
- 記録が `targetLockFingerprint` を持つなら **`-target-lock` を要求**する（`-plugin-lock` を要求する既存の規則と同じ形）
- **拒否の文言は、欠けている入力と、代用が何を壊すかを名指す**

## 4. 決定3: 記録の出所が導入される前の計画は、そのまま読める

- 出所の欄が無い**古い記録**（この増分より前に作られた計画）は、**出所を持たない事実集合**として読む。照合は provenance を比べない（記録にも現在にも欄が無いので移動しない）が、**`sourceFingerprint` は比べる**
- これは後方互換のための譲歩であり、**「出所が無い記録は照合できない」という規則の例外ではない**——出所が無ければ provenance の移動は報告できないが、digest の移動は報告できる。**記録を新しく作れば出所が入る**

## 5. 決定4: 照合の答えは変わらない

- 移動は依然として `ok:true` のまま `matches:false` で返る。**出所の移動も同じ扱い**である
- `notEstablished[]` に `apply` を残す。**出所が揃ったことは適用の許可ではない**

## 6. 何を確立し、何を残すか

確立する:

- `sourceFingerprintProvenance`・`targetLockFingerprint` の記録と、12語から14語への閉じた語彙の拡張（決定論的な順）
- 記録が名指す入力の要求と、代用の拒否
- 拒否が「何が掛けているか」を名指すこと

残す（他Owner）: 適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）。

## 7. 試験で観測すること

- manifest から作った計画を index 付きで照合すると `INVALID_ARGUMENT`（「別の事実を比べる」）
- index から作った計画を index 無しで照合すると `INVALID_ARGUMENT`（「再構築できない」）
- index から作った計画を同じ index で照合すると `matches:true`、`checked[]` に `source-fingerprint-provenance`
- target lock 付きの update 計画を `-target-lock` 無しで照合すると `INVALID_ARGUMENT`、両方渡すと `matches:true`、`checked[]` に `target-lock-fingerprint`
- 出所が違えば `moved[]` に移動として現れる（`recorded` と `current` つき）

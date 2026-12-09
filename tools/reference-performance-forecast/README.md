# reference-performance-forecast

作業量の宣言（件数・分布・列幅・集計方式・並列度・メモリ上限）と実測レシートから、
処理時間・CPU・ピークメモリ・論理I/Oを予測する参照ツールです。**製品受入・SLO・
実Provider性能の証拠ではありません。**

接続条件は [#8009](https://github.com/hat47x/tei-platform/issues/8009) に整理しています。
このツールは新しいEngine・Registry・Gate・台帳を作らず、既存の参照ツールと同じ
「独立Expected付きの参照検証」に限定します。

## 何を確かめるか

- 宣言だけから予測できる（実測ゼロの解析prior）。
- 実測レシートで校正すると残差が小さくなる（ridge回帰）。
- 区間は out-of-fold 残差の conformal 分位（80%: q10–q90、95%: q025–q975）で作る。
- 構成（集計方式×並列度）ごとの残差・負荷補正を持てる。
- **予測値を実測Observationとして受け入れない**。`Receipt.Validate()` は
  checksum / rows / measurement method を持たない値を拒否する。
- 横断関心（concern）ツールの実出力は Join/Record の来歴としてのみ取り込む。
  `durationMs` は貢献ハンドラの所要時間であり、操作latency・provider時間ではない。
  `AsMeasuredOutcome()` は常に拒否する。

## 実測との関係、限界

- 予測の wall 点は「非競合（最小周回）」の推定です。共有マシンの待ちは区間で扱い、
  単発実行の保証ではありません。
- 実DB・実Provider・実通知・同時実行・queue・tail latencyは未接続/未測定です。
- 予測値・校正値から、製品合格・実測PASS・SLO達成を主張しません。
- 実測レシートは別ツールが観測したものを使います。このツール自身は処理を実行しません。

## 使い方

```sh
# 1) 実測レシート（JSONL）からモデルを校正する
go run ./tools/reference-performance-forecast calibrate \
  -receipts tools/reference-performance-forecast/testdata/receipts.jsonl \
  -out /tmp/artifact.json -method hybrid

# 2) 宣言済み作業量を予測する
go run ./tools/reference-performance-forecast predict \
  -profile tools/reference-performance-forecast/examples/workload.json \
  -model /tmp/artifact.json -out /tmp/prediction.json

# 3) ホールドアウトの実測レシートで評価する
go run ./tools/reference-performance-forecast evaluate \
  -receipts tools/reference-performance-forecast/testdata/receipts.jsonl \
  -model /tmp/artifact.json

# 4) 実際のconcernツール出力を、観測済みレシートへJoinする（性能値は変えない）
go run ./tools/reference-performance-forecast join-concern \
  -receipts tools/reference-performance-forecast/testdata/receipts.jsonl \
  -concern tools/reference-performance-forecast/testdata/concern/read.json \
  -out /tmp/joined.jsonl
```

## 入力

- `workloadspec.Workload`: 作業量の宣言。`Version`、`ID`、`Data`（件数・列幅・分布・seed）、
  `Pipeline`（filter/aggregate/write）、`Resources`（CPU数・メモリ上限・並列度）。
- `Receipt`: 1実行の観測値。`Outcome`（wall/cpu/peak RSS/論理I/O/行数/checksum）と
  `Measurement`（method/OS/arch/CPU数/時刻）が必須。予測だけの値は拒否する。
- `concern` ツール出力: `tools/reference-concern-chain` が印刷するJSON
  （`mode`/`operation`/`records`/`failure`）。`testdata/concern/` は実際の出力を
  読み取り専用で取得したものです。

## 独立Expectedの試験

```sh
go test ./tools/reference-performance-forecast/...
```

含まれるもの: priorの手計算値、ridgeの既知係数復元、conformal分位の有限標本補正、
予測だけのレシート拒否、実際のconcern出力が観測へ昇格できないこと、CLIの
calibrate→predict→evaluate→join-concern の一連。

## 既存実装との関係

- `internal/concern` の Record 語彙に合わせ、`workloadspec` は閉じた語彙・
  Join・Record・CountDeclaration を保持する。宣言の正本は concern 側にある。
- 予測モデルの実装は perf-forecast（作業ワークスペースの独立参照実装）から移植した
  最小版で、このツール専用です。製品の `internal/` へ第二の正本を追加しません。

## 関連

- [#8009](https://github.com/hat47x/tei-platform/issues/8009): 性能予測・資源見積を
  設計段階の実装選択と実測Evidenceへ接続する条件
- [#6068](https://github.com/hat47x/tei-platform/issues/6068): 未選択機能の負荷の測り方
- [PR #8001](https://github.com/hat47x/tei-platform/pull/8001): 横断関心の計測Record
- [#4410](https://github.com/hat47x/tei-platform/issues/4410): ETL/Batchの実測レシート接続（未接続）。
  `tools/reference-etl-batch-slice` の `run.json` は件数・段状態・digest・試行を持つが、
  wall/CPU/ピークRSSの実測欄を持たない。接続するには同じ実行を独立に計測したレシートが
  別途必要であり、このツールはその測定を実行しない。

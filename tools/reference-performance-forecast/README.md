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
  -receipts tools/reference-performance-forecast/testdata/train.jsonl \
  -out /tmp/artifact.json -method hybrid

# 2) 宣言済み作業量を予測する
go run ./tools/reference-performance-forecast predict \
  -profile tools/reference-performance-forecast/examples/workload.json \
  -model /tmp/artifact.json -out /tmp/prediction.json

# 3) 校正に使っていないホールドアウトの実測レシートで独立評価する
go run ./tools/reference-performance-forecast evaluate \
  -receipts tools/reference-performance-forecast/testdata/holdout.jsonl \
  -model /tmp/artifact.json

# 3b) 校正と同じレシートを明示的なin-sample診断として見る（独立評価ではない）
go run ./tools/reference-performance-forecast evaluate \
  -receipts tools/reference-performance-forecast/testdata/train.jsonl \
  -model /tmp/artifact.json -in-sample

# 4) 実際のconcernツール出力は、run/attempt identityがない限り関連資料として扱う
go run ./tools/reference-performance-forecast join-concern \
  -concern tools/reference-performance-forecast/testdata/concern/read.json \
  -related-only -out /tmp/related.json

# 4b) 同一runのidentity（実測レシートのJoinと同じもの）が渡された場合だけ実来歴として結合する
#     1つのidentityは1つのreceiptにしか付かない。既存Join/Concernは上書きしない。
go run ./tools/reference-performance-forecast join-concern \
  -receipts /tmp/one-matching-receipt.jsonl \
  -concern tools/reference-performance-forecast/testdata/concern/read.json \
  -identity tools/reference-performance-forecast/examples/concern-identity.json \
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

## 指標と同一性（レビュー反映・PM-B対応済み）

- 主指標 `MedAPE` は **median |pred - actual| / max(pred, actual, ε)** で、通常のAPE
  （実測分母）ではない。通常APEは `med_ape_actual_denom` / `mean_ape_actual_denom` として
  別欄に報告する。モデル選択の事前登録値は主指標の定義で読む。
- 数値の有無は `measured_targets` と `measurement.targets` で明示する。欠損は unknown /
  unmeasured であり、0とは別。欠損targetは校正から除外し、十分な測定がないtargetは
  priorを使う（n=0の警告を残す）。`logical_temp_mb` の測定された0は明示的に含める。
- 校正用と独立評価用のレシートはプロファイルID・workload fingerprint・run IDで重複を
  拒否する。同一ファイル・同一workload・同一runの再評価は独立評価ではない。
- 測定環境（machine/method/os/arch/cpu）の fingerprint が一致しない比較は拒否する。
  明示的に許す場合も `comparable=false` として報告する。
- concern出力はOperation名だけでは実行同一性を証明しない。run/attempt identityが
  照合した1 receiptにだけ結合し、identity不足の出力は `related-only` で未照合資料として
  保存する。`durationMs` はハンドラ時間、`AsMeasuredOutcome` は常に拒否する。
- 単発実行用wall区間の被覆は反復間相関を持つため、Wilson区間だけでなくプロファイル単位の
  cluster評価を併記する（このツールのCLI評価はprofile単位のholdoutを対象にする）。
- per-target選択（M3）も他の校正方式と同じ学習来歴束縛を持つ。来歴の無いartifactは
  独立評価として扱えない（PM-B1）。
- `measured_targets` に宣言したtargetの数値欄はJSON上に実在しなければならない。
  欠落・nullは拒否され、明示された0だけが実測0として受理される（PM-B2・R2-B1）。
  この検査はファイル読込とJSONL読込が共有する `DecodeReceipt` が行い、CLIの各入口が
  検査を迂回できない。
- Receiptの `run_id` と `join.run_id` は一致し、埋込concernは `join` の4項目
  （operation_name・request_id・attempt・run_id）がすべて一致しなければならない。
  欠落したrun identityはワイルドカードではなく、receiptのjoinが無い埋込も拒否する。
  `AttachConcern` と `Receipt.Validate` は同じ照合を使う（PM-B3・R2-B3）。
- 測定環境fingerprintは指標別のunit/method/boundaryを含む。同一workload fingerprintを
  別名profileにしても別groupにはならない（PM-B4）。
- 主指標（wall + peak RSS）が共通母集団で測定されていない評価は、方式選択の判定を
  行わない（部分評価は診断としてのみ有効、PM-B5）。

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

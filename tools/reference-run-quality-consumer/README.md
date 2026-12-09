# reference-run-quality-consumer

公開済み ETL/Batch artifacts を**Consumerとして読む**参照実装（#2604の範囲）。

## 何をすること

公開ディレクトリ（`run.json`・`summary`・`manifest.json`）を消費者として読み、**別の資格**としての読取結果を返します。

1. **公開一式の整合を、生産側の共通検査で確かめる。** `etlbatchslice.VerifyPublished` を呼びます（manifestのdigest再計算・memberの存在とdigest/byte数・`run.json`と`manifest.json`の世代一致・`run.json`の`Summary`欄とmanifestの束縛・recordの由来からの`inputRevision`導出）。**同じ規則を消費者側で書き直さない**——二つ目の写しは生産側からずれるためです。整合しない一式は「読めた」ことの証明にならないため、消費者はそこで止まります。
2. `run.json` の**`quality` 欄**（rule別の行数）・**`relationQuality` 欄**（relationスコープの答え）・**`inputClosed` 欄**（入力の閉包断言）を、消費者自身のdecodeで読み、報告します。

## 何をしないこと

- 入力TSVを再読して品質を再計算し**ません**。消費者の答えは公開されたartifactsから読んだ値であり、再計算ではありません（再計算は生産者側の資格）。
- summary を業務受理し**ません**。digestの一致は意味の受理ではない（authority limitsに明記）。
- 公開ディレクトリに**何も書き込みません**。

## 負例（実測で固定している拒否）

| 仕込み | 消費者の答え |
| --- | --- |
| `run.json` の改変（digest不一致） | 拒否（member名とmanifestの主張を名指す） |
| `manifest.json` の改変（digest再計算の不一致） | 拒否 |
| member の欠落（summaryの削除） | 拒否（欠落member名を名指す） |
| member の改変（公開後のsummaryへの追記） | 拒否（改変member名を名指す） |
| 別revisionの `manifest.json` の差し替え（世代混在） | 拒否（`generation` を名指す） |
| `run.json` の `Summary` 欄だけを別digestへ書き換え、manifestを作り直した組 | 拒否（recordとmanifestのsummary不一致を名指す） |

負例はすべて、検収ゲート（`VerifyPublished` の結果）を無効化する変異で**落ちることを実測**しています（ゲートを素通りさせると6件すべてFAIL）。

## 使い方

```text
tei-run-quality-consumer -dir <published output directory> [-json]
```

## 終了コード

| コード | 意味 |
| --- | --- |
| 0 | 検収（manifest・member・世代・記録束縛）と quality欄の読取がすべて成功 |
| 1 | 読取または検証の失敗。`problems` に不一致が名前で並ぶ |
| 2 | 引数の誤り |

## 出力（JSON、`-json` 既定）

| 欄 | 内容 |
| --- | --- |
| `manifestVerified` | manifestのdigestがmember一覧と一致するか |
| `runRecordDigestMatches` | `run.json` と manifest が一式の内容について一致するか（digest・byte数・member名、または両側ともsummary無し） |
| `generationMatched` | `run.json` と `manifest.json` が同じinput revisionを名指すか |
| `problems` | 検収が見つけた不一致（memberの欠落/改変、世代混在、summary不一致など） |
| `quality` / `relationQuality` / `inputClosed` / `unchecked` | 消費者が読んだ値（再計算しない） |
| `authorityLimits` | この答えが何を主張しないか |

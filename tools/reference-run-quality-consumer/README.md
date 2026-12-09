# reference-run-quality-consumer

公開済み ETL/Batch artifacts を**Consumerとして読む**参照実装（#2604の範囲）。

## 何をすること

公開ディレクトリ（`run.json`・`summary`・`manifest.json`）を消費者として読み、**別の資格**としての読取結果を返します。

1. `manifest.json` を読み、**digest を再計算して検証**する（`Manifest.Verify` と同じ規則）。検証できない manifest は「読めた」ことの証明にならないため、消費者はそこで止まります。
2. manifest の member として名指された `run.json` の digest を再計算し、manifest の主張と照合する。
3. `run.json` の**`quality` 欄**（rule別の行数）・**`relationQuality` 欄**（relationスコープの答え）・**`inputClosed` 欄**（入力の閉包断言）を読み、消費者が読んだ値として報告する。

## 何をしないこと

- 入力TSVを再読して品質を再計算し**ません**。消費者の答えは公開されたartifactsから読んだ値であり、再計算ではありません（再計算は生産者側の資格）。
- summary を業務受理し**ません**。digestの一致は意味の受理ではない（authority limitsに明記）。
- 公開ディレクトリに**何も書き込みません**。

## 使い方

```text
tei-run-quality-consumer -dir <published output directory> [-json]
```

## 終了コード

| コード | 意味 |
| --- | --- |
| 0 | manifest検証・member照合・quality欄の読取がすべて成功 |
| 1 | 読取または検証の失敗（manifest破損、member不在、digest不一致） |
| 2 | 引数の誤り |

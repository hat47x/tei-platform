# reference-adoption-plan-consumer

公開された `tei adoption-plan` の JSON を、**消費者として読む**参照実装（#6964 増分B）。

## 何をすること

1. 保存済みの計画 JSON（`tei adoption-plan … > plan.json` の出力、`tei.cli.adoption-plan/v0` の封筒）を読む。
2. 封筒の `schemaVersion` と `ok` を確かめ、`result` の計画（`tei.adoption.plan/v0`）を読む。
3. 消費者が読んだ値として報告する：
   - `totals`（状態別の表数）と、`tables` の状態別の内訳
   - 各表の `owner[]` handoff のうち **`followable: true`** のもの（そのまま辿れる参照）と、**`followable: false`** のもの（`prerequisite` が指す前置きが要る）
   - `authorityLimits`（計画自身が述べる非主張）

## 何をしないこと

- **計画を再計算しません。** 被覆状態・次の一手は生産者（`tei adoption-plan`）の資格であり、消費者が同じ計算を繰り返すと「消費者が読めた」と「生産者が決めた」が同じ主張になります。
- **受理・適用を主張しません。** handoff を辿れることは、その先の受理・移行が済んだことではありません。`authorityLimits` をそのまま持ち、consumer 自身の限界も `authorityLimits` に足します。
- 公開ディレクトリに**何も書き込みません**。

## 使い方

```text
tei adoption-plan -workspace <ws> -observed <snapshot.json> > plan.json
tei-adoption-plan-consumer -plan plan.json [-json]
```

## 終了コード

| コード | 意味 |
| --- | --- |
| 0 | 封筒と計画を読み、報告を作れた |
| 1 | 読取または契約の照合の失敗（JSONでない、`ok:false`、版が違う、`result` が無い） |
| 2 | 引数の誤り |

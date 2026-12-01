# 矛盾する内容で宣言された cross-reference が、警告も診断もなく黙って無視される問題を直した（2026-12-02、第116ラウンド）

- 解消: [#6548](https://github.com/hat47x/tei-platform/issues/6548) を**同ラウンドで起票して実装解消**
- 前段: [第115ラウンド](../TEI_DOGFOODING_ROUND115_REA_T1A_D2_CORRECTION_2026-12-01/README.md)
- 状態: **宣言された role が投影と食い違うとき、警告で両方を並記するようになった。**

## 1. 目的

未使用の面 `three-element cross-reference` / `three-element validate` を使い、#6472 の未完の完了条件「宣言と導出が食い違ったときの見せ方」を実測した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `531ffee52`（`origin/main`） |
| 修正前CLI | `sha256:1bb21fd62f5d064cb409cc04cf69df1ecf3fd5098f2db9dddea212b6f20cba3a` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（修正前）

`order-system` の `order -> customer` は DataRelation `order-customer`（`directed: true`）として存在します。この辺を**自称も矛盾もする内容で宣言**したモデルを作りました。

```json
{"id":"xref-role-conflict","kind":"data-to-data",
 "fromKind":"data","fromId":"order","toKind":"data","toId":"customer",
 "role":"invented-role","directed":false}
```

```text
validate      -> ok:true, warnings=0, errors=0, diagnostics=[]
cross-reference -> dataData は derived の値を出す
                   {sourceId:order,targetId:customer,kind:many-to-one,directed:true}
grep 'invented-role' -> 0 件
```

**宣言は完全に黙って無視されます。**

## 4. 原因

`model.go:596-609` の `DECLARED_CROSS_REF_NOT_PROJECTED` は endpoint のみのキーで derived edge を引いていました。

```go
if derivedEdges[crossReferenceEdge{ref.Kind, ref.FromID, ref.ToID}] {
    continue   // 辺が存在する → 警告しない
}
```

**`CrossReference.Directed`・`CrossReference.Role`（`model.go:170-171`）は一度も比較されません。**

## 5. 修正

`derivedCrossReferenceEdges` を endpoint + 比較可能な属性の map に拡張し、`DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED`（warning）を追加した。message は宣言値と derived 値を並記し、`subjectIds` に宣言IDと両端点を載せる。**投影は変えない**（derived が正本）。

## 6. 実装中に2回、自分の修正が偽陽性を出すことが実測で判明した

| # | 誤った比較 | 結果 |
| --- | --- | --- |
| 1 | `directed` を含めて比較 | `tei-self-model` の7宣言が一斉に警告。`function-to-data` / `business-to-function` の投影に `directed` 欄が無いため |
| 2 | `directed` を《kind-aware》にした上で比較 | `omitempty` のため「書いていない」と `false` が区別できず、**何も書いていない宣言が「directed=false と宣言」と誤って報告される** |

**`CrossReference.Directed` は `json:"directed,omitempty"` なので、値が無いことと `false` を model は区別できない。** これを比較すると作者が言っていない矛盾を報告する。

最終的な比較は次の2条件を両方満たすときだけ:

- derived 側の投影がその欄を持つ kind（`data-to-data`）である
- **author が role を実際に書いている**（空なら未宣言）

`role` は string で空文字が「未宣言」を一意に表すため、この比較は曖昧さを残しません。

## 7. 変異試験（3件、すべて FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 衝突報告を丸ごと無効化（出荷時の defect） | **FAIL** 宣言が名指されない |
| M2 | role 未宣言のときも報告 | **FAIL** 合意する宣言を警告 |
| M3 | 全 kind を comparable に | **FAIL** `function-to-data` を誤警告 |

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./internal/threeelement` | ok（closed-set・reachability 両方を更新） |
| `./cmd/tei`（full） | 実行中 |
| 出荷 Fixture 2件 | 警告0・診断0（変更前と同じ） |

**closed-set の guard を3つ**（`diagnostic_coverage_test.go` の map・declared 配列・`diagnostics_reachability_test.go` の cases）更新した。新しい diagnostic code を 1 つ足すと 39→40 になる。

## 9. NOT RUN

- `directed` の比較（model が欠損と false を区別できないため）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 10. 位置付け

**「自分が実装した診断が、作者が書いていない矛盾を報告する」を2回実測で見つけた回**である。#6548 を直す途中で、同じ class の偽陽性を自分で作り、その都度比較を狭くした。**診断は「実測した defect」ではなく「作者が実際に述べたこと」に対してだけ出る**べきで、それを自分に課した。

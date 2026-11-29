# `three-element diff` は属性の中身も関係の種も見ておらず、コメントが「見ている」と嘘をついている（2026-11-29、第108ラウンド）

- 起票: 新規 [#6170](https://github.com/hat47x/tei-platform/issues/6170) を起票
- 前段: [第107ラウンド](../TEI_DOGFOODING_ROUND107_THREE_ELEMENT_VALUE_RANGE_2026-11-29/README.md)
- 状態: **前ラウンドの測定を現mainで測り直し、`#6162` が一部を解消したことを確認。その先に別の欠陥を見つけた。**

## 1. 目的

前ラウンドで測った「三要素モデルの列挙値が検査されない」が、**現mainでまだ真か**を測り直した。**本ラウンドの main は `daebbf996`、前ラウンドは `554066f0a`。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `daebbf996`（`origin/main`） |
| CLI実行物 | `sha256:be5df5c0eef195b2bc5d4711d444ae550d438040cc89387dbe068375caa263d8` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 前ラウンドの指摘は、一部が既に解消していた

`0224e55c9`（**PR #6162**、#6113 の TE-MS-01）が `DataRelation.Kind` と `CrossReference.Kind` の語彙検査を足していた。**私の前ラウンドのコメントを起点に別の作業が進んだ**ことになる。

| フィールド | 前ラウンド | 現main |
| --- | --- | --- |
| `DataRelation.Kind` | ok / 0 error | **`UNKNOWN_RELATION_KIND`（warning）** |
| `CrossReference.Kind` | ok / 0 error | **`UNKNOWN_CROSS_REF_KIND`（error）** |
| `DataAttribute.Type` | ok / 0 error | ok / 0 error（**未解消**） |
| `BusinessElement.Role` | ok / 0 error | ok / 0 error（**未解消**） |
| `ThreeElementModel.Effect` | ok / 0 error | ok / 0 error（**未解消**） |

**`#6162` の commit message は残り3つを「自由記述のままにする（表示にしか使われず、閉じると移行を壊す）」と明記している。**

## 4. その主張を検証した（信じず測る）

**`Role` / `Type` / `Effect` の未知値は、どの three-element 出力にも現れなかった**（`validate`・`crud`・`crud-snapshot`・`cross-reference` のすべてで `frobnicate` は出ない）。**「表示にしか使われない」は、少なくとも three-element の出力では正しい。**

ただし `Effect` については**誰も読んでいない**（`const EffectReadOnly` と構築時の代入だけ）。**モデルに `effect: "write-allowed"` と書いても `validate` は ok を返し、それを報告もしない。** これは「表示にしか使われない」のではなく**「書かれた値がどこにも現れない」**である。**起票の対象としては記録するが、本ラウンドの主欠陥ではない。**

## 5. 本ラウンドの欠陥: `diff` が属性の中身と関係の種を見ていない

`internal/threeelement/diff.go:239` の `equalData` はこう書かれている:

```go
if len(a.Attributes) != len(b.Attributes) || len(a.Relations) != len(b.Relations) {
    return false
}
return true // conservative: treat attribute/relation content changes as changed via JSON summary
```

**「属性・関係の中身の変更は JSON summary 経由で changed として扱う」と主張している。** 実測:

| 編集 | diff の検出 |
| --- | --- |
| **属性の中身**（`nullable` false→true） | **0件**（未検出） |
| **属性の名前**（`id`→`order_id`） | **0件**（未検出） |
| 属性の**個数** | 1件 |
| **関係の種**（`one-to-many`→`many-to-one`） | **0件**（未検出） |
| 関係の**個数** | 1件 |
| データ要素の**名前** | 1件 |

**`summarize()` は `Changed` を組み立てるときだけ呼ばれる**（`diff.go:281`）。`equalData` が `true` を返せば `Changed` は作られず、**`summarize` は決して呼ばれない。** つまり**コメントの主張は偽**であり、**属性の中身と関係の種の変更は diff に現れない。**

**これは「diff が使えない」ことを意味する。** 「モデルを変えたのに `changed: null` が返る」ため、**著者は自分の変更が比較結果に出ないことを知らない。**

## 6. 起票

**#6170** として起票した。**修正は次ラウンド以降**（`equalData` の比較対象を広げるのは**挙動の変更**であり、既存の `identical-fingerprints-are-not-guaranteed-by-empty-diff` という authority limit との整合を決める必要がある）。

## 7. NOT RUN

- 修正・正負試験。
- `crud-cell`・`rea-*` の各サブコマンド。
- 実DB・実Provider・実Host、HTTP・Desktop。
- **Step 3.7 Flash / Step 5 Preview への委任は、前ラウンドで `--no-tools` を渡したために子がファイルを読めず打ち切られていた。今回その誤りを特定したが、委任は本ラウンドでは実行していない**（測定は自身の実行）。

## 8. 位置付け

**「前ラウンドの指摘が既に解消されていたことを確認し、その先へ進んだ」回**である。`#6162` は**私のコメントを起点にしている**が、**残り3つを「表示専用」として閉じた**。私は**その主張を測って、three-element の出力では正しいことを確認した**。そして**より大きな穴（diff が見ていない）**を見つけた。**コメントが実装について嘘をついている**という、これまでのラウンドと同じ類型である。

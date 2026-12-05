# 8つの docs PR の conflict を解消し、その途中で「main の版を採ると自分の本文が消える」ことを実測した（2026-12-05、第148ラウンド）

- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜147ラウンドの証拠は PR #6980・#6985・#6993・#6996・#7000・#7010・#7039 上にあり main には未着）（第139〜146ラウンドの証拠は PR #6980・#6985・#6993・#6996・#7000・#7010 上にあり main には未着）
- 状態: **#7026 の conflict を解消した。途中で本文を失い、再追加した。**

## 1. 目的

第147ラウンドで「8つの docs PR が main の51コミットと conflict。次ラウンドで解消する」と記録した。**その解消を実行した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `ab9ada454`（後に `d88f63e64` で merge） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測: main に載っている私の記録はごく一部

| ラウンド | main の evidence ディレクトリ |
| --- | --- |
| 139〜144 | **0** |
| 145 | 1 |
| 146・147 | **0** |

**plan のセクション番号も `132`・`133`・`134`・`136`・`137`・`145` のみ**（139〜144・146・147 は無い）。

**8つの docs PR が未着のため、私の記録の大半は main に存在しない。**

## 4. conflict の解消（#7026 で実行）

### 手順

```bash
git merge --no-edit origin/main       # conflict: plan/evidence/README.md と plan/workstreams/...
git checkout --theirs <両ファイル>      # main の版を採る
# → 自分の本文を再追加
git add -A && git commit
```

### 途中で起きたこと

**`git checkout --theirs` で main の版を採ると、私の本文が丸ごと消えた。**

```text
=== my plan section 146 text still in the file? ===
  occurrences: 0
```

**当然である。** `--theirs` は**ファイル全体を main の版で置き換える**ので、私が加えたセクションも索引行も失われる。**conflict の「自分の追加分」だけを残す機能ではない。**

### 再追加

**plan のセクション番号を機械的に調べ**（`## N.` を正規表現で拾い最大値を取る）、**145 の次である 146 として再追加した。** 索引行も再追加した。

```text
plan: 2 occurrences
index: 1
```

**（`plan: 2` は見出しと本文中の言及の2回であり、重複ではない。）**

### 結果

```text
=== my diff vs main ===
  plan/evidence/README.md                            |  1 +
  .../00-head.txt                                    |  1 +
  .../50-cli-results.txt                             | 30 +++++++
  .../README.md                                      | 91 ++++++++++++++++++++++
  plan/workstreams/...                               | 42 ++++++++++
  5 files changed, 165 insertions(+)
```

**docs のみ、165行追加、conflict なし、behind=0。**

### 検査

```text
TestMarkdownRelativeLinksResolve            ok
TestReadmeLinksResolveToSomethingThatExists ok
```

## 5. 教訓

**`git checkout --theirs` は「conflict を解決する」ではなく「相手の版で置き換える」である。** 自分が加えた行は失われる。

**失った後に「本文が消えた」ことを測った**（`grep -c '第146ラウンド'` が 0）ので、**再追加できた。** 測らずに commit していたら、**記録の本文が無いのに索引行だけある PR** ができていた。

**そして、計画のセクション番号を機械的に求めた**（正規表現で最大値）。**記憶で「146 のはず」と決めると、main が先に 146 を使っていた場合に重複する。**

## 6. NOT RUN

- 残り7つの docs PR（#6980・#6985・#6993・#6996・#7000・#7010・#7039）の conflict 解消（**本ラウンドでは #7026 のみ**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。

## 7. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 8. 位置付け

**「conflict の解消は、本文を失う操作であり得る」ことを実測した回**である。

**`--theirs` は解決ではなく置換である。** そして**失ったことを測ったから復旧できた。** **測らずに commit すれば、索引行だけあって本文が無い PR ができていた** —— それは `TestReadmeLinksResolveToSomethingThatExists` を通り、**読者だけが困る**種類の壊れ方である。

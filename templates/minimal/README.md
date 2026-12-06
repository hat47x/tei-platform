# minimal — 最小の作業領域

意味の定義だけを持つ、いちばん小さい作業領域です。`tei validate` と `model catalog` が通ることを確かめるために使います。

## 含むもの

```text
minimal/
  tei.workspace.yaml    workspace: change-me / formatVersion: 1 / sources: [semantic]
  semantic/example.tei  namespace change_me / data Example（属性2つ）
```

## 使い方

```sh
go run ./cmd/tei validate -workspace templates/minimal
go run ./cmd/tei model catalog -workspace templates/minimal
```

## 確かめられること

- `tei validate` が `ok` を返す（実測：終了コード0）
- `model catalog` が `entries` を返す。`semantic` / `change_me`、`semantic-data` / `change_me.example`、`semantic-attribute` / `change_me.example.example_id` と `.name`（実測：17件、うち標準定義 `std` が13件）
- 宣言名がCanonical IDへ変換される（`Example` → `change_me.example`）

## 確かめられないこと

- テーブルの生成や接続。データベースの宣言を持たないため、`desired-schema` は表を出しません
- 画面の生成、データの登録・照会・更新・削除

## 次に進む

表を作りたい場合は[with-database](../with-database/README.md)へ、プラグインを選びたい場合は[with-plugin](../with-plugin/README.md)へ進んでください。
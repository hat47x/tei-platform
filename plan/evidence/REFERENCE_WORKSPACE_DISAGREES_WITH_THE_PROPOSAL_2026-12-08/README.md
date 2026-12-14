# 参照 Workspace は提案と4箇所で食い違い、そのうち3つは識別子を整数で保存している

- 日付: 2026-12-08（JST）
- 対象: `main` `407d3f93ec`。作業領域は `origin/main` の worktree。
- 実環境: `tei type-storage -workspace reference/workspace`（読み取り専用）と、PostgreSQL 17.12 の使い捨てDB `tei_id_probe`。
- 目的: TEI が**出荷している参照 Workspace** の宣言が、TEI 自身の提案とどこで食い違うかを測る。**意味の受理や製品受入ではない。**

## 1. 測ったこと: 提案と宣言の食い違い

```powershell
tei type-storage -workspace reference/workspace
```

`workspace.storedButNotProposed` に**4件**出た。属性は `22` 件答えた。

| 属性 | 宣言された保存の型 | 提案 | 意味の分類 |
| --- | --- | --- | --- |
| `sales.order.customer_id` | `int64` | `varchar` | `declared-convention` |
| `sales.order.external_id` | `varchar` | `text` | `declared-convention` |
| `sales.order.order_id` | `int64` | `varchar` | `declared-convention` |
| `sales.order_line.order_line_id` | `int64` | `varchar` | `declared-convention` |

**4件すべて `declared-convention` であって `exact` ではない。** つまりコマンドは「意味が保たれるか」の不一致ではなく、「著者が表が提案しない保存の型を選んだ」ことを報告している。

**3つの識別子（`customer_id`・`order_id`・`order_line_id`）は `int64` で宣言されている。** 表の `std.identifier` × `int64` の備考はこう書いている:

> an identifier is kept only when its written form is a decimal integer within the int64 range; a leading zero, a letter or a separator is not representable

## 2. 測ったこと: `int64` の識別子が表せないもの

PostgreSQL 17.12 の使い捨てDB で、その備考が現実に何を意味するかを測った。

```sql
CREATE TABLE probe (order_id int8);
SELECT '007'::int8;   -- 7
SELECT 'A-42'::int8;  -- ERROR: "bigint"型の入力構文が不正です: "A-42"
```

| 書いた識別子 | `int8` 列の結果 |
| --- | --- |
| `007`（先頭ゼロ付き） | **`7`**（先頭ゼロが黙って落ちる。エラーは出ない） |
| `A-42`（区切り付き） | **拒否**（`invalid input syntax for type bigint`） |

**先頭ゼロは黙って失われる。区切り付きは拒否される。** どちらも備考のとおりである。

**だから何が言えるか**：**TEI の出荷する参照 Workspace は、先頭ゼロ付きの識別子も、数字以外を含む識別子も保持できない。** これは表の `declared-convention` が述べている制限そのものであり、参照 Workspace はその制限を受け入れた選択をしている。

**これは「参照 Workspace が悪い」という話ではない。** その選択は正当である（連番の主キーは普通の設計である）。記録したいのは、**出荷している例が、意味を完全には保てない保存の型を使っているという事実**である。読者が「TEI の例は意味を全部保つ」と読むと過大主張になる。

## 3. 検査へ変えた

`cmd/tei/type_storage_reference_drift_test.go`（新規）が、**食い違いがちょうど4件**であること、各件の宣言・提案・分類を固定する。**分類が `exact` になったら失敗する**——`exact` は「その保存の形が意味をそのまま保つ」と言うことであり、上の実測と矛盾する。

## 4. この記録が言うこと / 言わないこと

**言う**
- 参照 Workspace の宣言と提案の食い違いは4件（実測）。
- 4件すべて `declared-convention`（表の分類）。
- `int64` の識別子は先頭ゼロを黙って落とし、区切り付きを拒否する（PostgreSQL 17.12 で実測）。

**言わない（未確認）**
- **参照 Workspace を `varchar` へ直すべきか**は決めていない。著者の選択であり、Owner の判断である。
- 他の Workspace（`reference/model-driven-pattern` など）の食い違いは測っていない。**参照 Workspace は1つだけ測った。**
- 実際に `007` や `A-42` を TEI の書き込み経路で書いたときの挙動は測っていない（列に直接キャストした測定である）。

## 5. 後始末

`tei_id_probe` は測後に削除した。作業用 worktree は削除した。

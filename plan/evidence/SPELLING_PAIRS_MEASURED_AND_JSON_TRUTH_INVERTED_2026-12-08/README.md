# 綴りで意味を運ぶ組を実列で測った（5組）と、JSON の真偽の主張が逆だった（2026-12-08）

- 日付: 2026-12-08（JST）
- 対象: `main` `a471f8310e`。作業領域は `origin/main` の worktree。
- 実環境: PostgreSQL 17.12 の使い捨てDB `tei_cov_probe`（`varchar(64)`・`text`・`jsonb` の実列）。
- 目的: 対応表が「綴りで意味を運ぶ」と分類している組を実列で測り、実測被覆を上げる。**意味の受理や製品受入ではない。**

## 1. 測った組（`declared-convention` 5組）

| 組 | 主張（表の備考） |
| --- | --- |
| `std.boolean` × `varchar` | a truth is kept only as the words true or false; the reader refuses any other spelling instead of reading it as false |
| `std.boolean` × `text` | 同上 |
| `std.date` × `varchar` | a day is kept only in the form YYYY-MM-DD; the reader refuses any other spelling instead of converting it |
| `std.date` × `text` | 同上 |
| `std.boolean` × `json` | a JSON true/false keeps the truth, but the reader takes JSON back only as a value of an `any` input |

## 2. 測ったこと: `std.boolean` × `varchar` / `text`

`varchar(64)` と `text` の実列に書いた値が、そのまま戻ることをまず確かめた（両列とも書いたとおりに戻った）。その戻った値を製品の読み手（`internal/driver/validationread`）に渡した。

| 書いた値 | 列が戻す値 | 真偽の読み手 |
| --- | --- | --- |
| `true` | `true` | **true として読む** |
| `false` | `false` | **false として読む** |
| `True` | `True` | **拒否**「true か false で書かれていない」 |
| `TRUE` | `TRUE` | **拒否** |
| `t` / `f` | `t` / `f` | **拒否** |
| `1` / `0` | `1` / `0` | **拒否** |
| `yes` | `yes` | **拒否** |
| `" true"`（先頭空白） | `" true"` | **拒否** |
| `"true "`（末尾空白） | `"true "` | **拒否** |

**備考は正確である。** 列は綴りをそのまま保ち、読み手は `true`・`false` だけを受け付ける。**`True` や `1` を false として読む道は無い**（備考が言うとおり「false として読まずに拒否する」）。

## 3. 測ったこと: `std.date` × `varchar` / `text`

| 書いた値 | 列が戻す値 | 暦日の読み手 |
| --- | --- | --- |
| `2026-03-31` | `2026-03-31` | **2026-03-31 として読む** |
| `2026-3-31` | `2026-3-31` | **拒否** |
| `04/01/2026` | `04/01/2026` | **拒否** |
| `2026-02-30`（暦に無い日） | `2026-02-30` | **拒否** |
| `2026-03-31T00:00:00Z`（瞬間） | そのまま | **拒否** |
| `" 2026-03-31"`（先頭空白） | そのまま | **拒否** |

**備考は正確である。** 列は綴りをそのまま保ち、読み手は `YYYY-MM-DD` だけを読む。**他の綴りを暦日に変換する道は無い。**

## 4. 測ったこと: `std.boolean` × `json` — **表の主張が逆だった**

`jsonb` の実列に JSON の `true`・`false` を入れると、列は `true`・`false` を保つ（`"` を付けた文字列 `"true"` は `"\"true\""` として別物になる）。

**問題は読み手である。** `jsonb` の列が Go の呼び手へ渡すのは **`[]byte`（中身は素の `true`）** だった。その値を製品の読み手に渡すと:

| 読み手 | 結果 |
| --- | --- |
| `ReadTruth` | **true として読む**（state present） |
| `ReadAny` | **拒否**「`"true"` はテキストとしても真偽としても読める。`any` 入力の値は引用符で型を言う」 |

**表の備考は「JSON の真偽は真偽を保つが、読み手は JSON を `any` の値としてしか読まない」と書いていた。実測は逆である**——**真偽の読み手が読み、`any` が拒む**。`any` が拒む理由も備考が言う理由（「JSON として読む経路が無い」）ではなく、**素の語がテキストと真偽の両方に読めるため曖昧**だからである。

**だから備考を実測に合わせて直した。** 分類（`declared-convention`）は変えない——真偽が保たれること自体は備考の前半のとおり正しい。

## 5. 実測被覆の更新

これまでに実PostgreSQLの実列で測った組は **13組**だった。今回 5組を足して **18組**（96組中）。

**8つの `exact` の組は依然すべて含まれる。** `declared-convention` 24組のうち、実列で測ったのは今回の5組を含めて **10組**になる。

## 6. 検査へ変えた

`internal/driver/validationread/truth_text_spelling_test.go`（新規）が、
- `std.boolean` × `varchar`/`text` の 11 綴り（受け付け2つ・拒否9つ）を固定する。
- `std.boolean` × `json` の **`ReadTruth` が読む・`ReadAny` が拒む**ことを固定する（表の旧主張の逆）。

**検査が本当に効くことを確かめた**：`True` の期待を「受け付ける」に、JSON の `true` の期待を「false」に反転すると、それぞれ `"True" is the accepted spelling but was refused: … "True" is not written true or false` と `"true" read as true, want false` で落ち、戻すと通る。

## 7. この記録が言うこと / 言わないこと

**言う**
- 上の5組を実列で測った（`varchar`・`text`・`jsonb` の実列）。
- `std.boolean` × `varchar`/`text` と `std.date` × `varchar`/`text` の備考は**正確**（綴りは保たれ、他の綴りは拒否される）。
- `std.boolean` × `json` の備考は**逆だった**（真偽の読み手が読み、`any` が拒む）。**直した。**

**言わない（未確認）**
- **`text` 列の日付について、列が綴りを保つことを個別に表示してはいない**（`varchar` 列で表示し、`text` 列は真偽の節で同じ挙動を示した）。同じ `text` 型なので同じだが、日付について `text` 列の戻り値を個別に測ったわけではない。
- `ReadAny` が JSON の真偽を拒む理由を、**他の型（数・日付）でも同じ「曖昧」で拒むか**は測っていない。
- **残る `declared-convention` 14組は実列で測っていない。**
- 意味の受理、製品受入、Owner の確認。

## 8. 後始末

`tei_cov_probe` は測後に削除した。作業用 worktree は削除した。

# 瞬間・JSON・識別子・コードの5組を実列で測り、瞬間の備考を直した（2026-12-09）

- 日付: 2026-12-08〜09（JST）
- 対象: `main` `91232ac51`。作業領域は `origin/main` の worktree。
- 実環境: PostgreSQL 17.12 の使い捨てDB `tei_cov3_probe`（`varchar(120)`・`text`・`numeric(12,3)`・`int8` の実列）。
- 目的: 対応表の `declared-convention` の残りから5組を実列で測る。**意味の受理や製品受入ではない。**

## 1. 測った組

| 組 | 結果 |
| --- | --- |
| `std.datetime` × `varchar` | **備考が弱すぎた**（下記） |
| `std.json` × `varchar` | 書いた JSON のテキストがそのまま保たれ、読み手はテキストとして返す。**備考は正確** |
| `std.json` × `text` | 同上（`varchar` と `text` の両列で確認） |
| `std.identifier` × `decimal` | 先頭ゼロは戻らない（`7` を `007` として書いても `7.000`）。**備考は正確** |
| `std.code` × `int64` | `A-42`・`C-100-X` は**拒否**、`0042` は **42**（先頭ゼロが落ちる）。**備考は正確** |

## 2. `std.datetime` × `varchar` — **備考が弱すぎた（10件目）**

備考は「a moment is kept only as text that **states its zone** (ISO-8601 with an offset); no reader in this program takes it back yet」と書いていた。

| 何を | 結果 |
| --- | --- |
| `2026-03-31T12:34:56+09:00`（時差付き）を `varchar` へ | 書いたとおりに保たれる |
| **`2026-03-31T12:34:56`（時差なし）を `varchar` へ** | **これも保たれる** — 列は時差を要求しない |
| `ReadDate`（`std.datetime` の属性に） | **拒否**「暦日として宣言されていない」 |
| `ReadText` | 保存されたテキストを返す |
| `ReadAny` | `text` として返す（瞬間としては読まない） |
| 瞬間の読み手（`ReadMoment`） | **存在しない**（読み手は Presence・Attempt・Number・Date・RelationText・RelationNumbers・RelationValues・Text・Truth・Any・RelationKeys） |

**備考の2つの主張のうち、前半が弱すぎた。** 「時差を述べるテキストとしてだけ保たれる」は**列が時差なしを拒否する**という意味に読めるが、**列は受け付ける**。時差を要求するのは**意味の側**であり、列ではない。後半（「この製品に瞬間を読み戻す読み手は無い」）は**正しい**——読み手の集合に瞬間の読み手が無いことをコードで確認し、`ReadDate` の拒否と `ReadText`/`ReadAny` のテキスト返却を実測した。

**だから備考を直した**：列は時差の有無を問わずテキストを保つ（意味が時差を要求するが列は強制しない）、読み戻す読み手は無い（`ReadText`・`ReadAny` はテキストを返し `ReadDate` は拒否する）。分類（`declared-convention`）は変えない。

## 3. `std.json` × `varchar` / `× text`

```
書いた文書: {"b":1,"a":2}
varchar が保つ: "{\"b\":1,\"a\":2}"   （書いたとおり）
text が保つ:    "{\"b\":1,\"a\":2}"   （書いたとおり）
読み手（ReadText）が返す: "{\"b\":1,\"a\":2}"   （テキストとして）
読み手（ReadAny）の型: text
```

**備考は正確である。** JSON はテキストとして保たれ、**テキストとしてしか読み戻せない**（JSON の読み手は存在しない）。

## 4. `std.identifier` × `decimal`

| 何を | 結果 |
| --- | --- |
| `007` を数値として `numeric(12,3)` へ | `7.000` で戻る——**先頭ゼロは戻らない** |
| `A-42` を `numeric(12,3)` へ | **拒否** `"numeric"型の入力構文が不正です (SQLSTATE 22P02)` |

**備考は正確である。** 識別子が数として保たれる条件（数の範囲に収まること）と、**先頭ゼロが戻らないこと**の両方が成り立つ。

## 5. `std.code` × `int64`

| 書いた符号 | 結果 |
| --- | --- |
| `42` | 42 |
| `-7` | -7 |
| `A-42` | **拒否** |
| `C-100-X` | **拒否** |
| `0042` | **42**（先頭ゼロが落ちる） |

**備考は正確である。** 「書かれた形が int64 の範囲の十進整数であるときだけ保たれ、符号が認識する形（接頭辞・ダッシュ・検査文字）は表せない」——`A-42`・`C-100-X` の拒否と、`0042` の先頭ゼロ喪失がそのとおりである。

## 6. 実測被覆の更新

実PostgreSQLの実列で測った組は **21組 → 26組**（96組中）。8つの `exact` の組は依然すべて含まれる。`declared-convention` 24組のうち実列で測ったのは18組、**残る6組は未測定**。

## 7. 検査へ変えた

`internal/driver/validationread/moment_and_json_readers_test.go`（新規）が、
- `std.datetime` × `varchar`/`text`：時差付きと**時差なし**の両方が列に保たれること、`ReadDate` が拒否すること、`ReadText` がテキストを返すこと、`ReadAny` が `text` 型で返すことを固定する。
- `std.json` × `varchar`/`text`：JSON のテキストが `ReadText` でそのまま返り、`ReadAny` が `text` 型で読むことを固定する。

**検査が本当に効くことを確かめた**（時差なしの値で `ReadDate` が通ると主張する形に反転すると落ちる）。

## 8. この記録が言うこと / 言わないこと

**言う**
- 上の5組を実 `varchar`・`text`・`numeric(12,3)`・`int8` 列で測った。
- `std.datetime` × `varchar` の備考は**弱すぎた**（列は時差なしも保つ）。**直した。**
- `std.json` × `varchar`/`text`・`std.identifier` × `decimal`・`std.code` × `int64` の備考は**正確**。
- 読み手の集合に**瞬間の読み手も JSON の読み手も無い**（コードで確認）。

**言わない（未確認）**
- **`std.datetime` × `text` を個別に測っていない**（同じ分岐だが `text` 列の戻り値を個別表示していない）。
- **`std.code` × `decimal` を測っていない。**
- **`std.date` × `json` を測っていない。**
- 意味の受理、製品受入、Owner の確認。

## 9. 後始末

`tei_cov3_probe` は測後に削除した。作業用 worktree は削除した。

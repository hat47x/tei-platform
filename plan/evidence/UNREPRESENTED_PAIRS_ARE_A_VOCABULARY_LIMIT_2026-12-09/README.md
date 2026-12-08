# `unrepresented` の16組を測り、「表せない」が語彙の限界であることを実測した（2026-12-09）

- 日付: 2026-12-09（JST）
- 対象: `main` `83ffa56d7`。作業領域は `origin/main` の worktree。
- 実環境: PostgreSQL 17.12 の使い捨てDB `tei_cov6_probe`（`bytea`・`time`・`text` の実列）。
- 目的: `unrepresented` 16組（`std.binary` 8組・`std.time` 8組）の「表せない」を、**主張どおりの意味で**測る。**意味の受理や製品受入ではない。**

## 1. この分類の主張は何を言っているか

備考は「the closed storage vocabulary has no binary type; there is no spelling this program reads bytes back from」／「the closed storage vocabulary has no time-of-day type; a time can only be written into text as a spelling no reader takes back」。

**「TEI の閉じた保存語彙にその型が無い」という主張であり、「Provider が保持できない」という主張ではない。** その区別を実測で確かめた。

## 2. Provider は両方を保持できる（実列）

| 測ったこと | 結果 |
| --- | --- |
| `bytea` 列に `'\x00410042ffff'` | **6バイトをそのまま保つ**（`00 41 00 42 ff ff`。**NUL と `0xff` を含む**） |
| `time` 列に `12:34:56` | **そのまま保つ** |
| `time` 列に `23:59:59.999999` | **そのまま保つ**（マイクロ秒まで） |
| `time` 列に `00:00:00` | **そのまま保つ** |

**PostgreSQL は両方を保持できる。** だから「表せない」は **TEI の語彙の限界**である。

## 3. TEI の語彙には無い（実装から数えた）

閉じた保存語彙は **8名**:

```
boolean, date, datetime-tz, decimal, int64, json, text, varchar
```

**binary も time-of-day も無い。** だから TEI のワークスペースは `bytea` や `time` の列を宣言できない。

## 4. 読み手も戻さない

| 値 | 読み手の答え |
| --- | --- |
| バイト列（`[]byte{0x00,0x41,0x00,0x42,0xff,0xff}`） | テキストの読み手は**テキストとして描画**し、**この測定では6バイトがそのまま文字列で戻った**。`any` の読み手は **`text`** と呼ぶ |
| `"12:34:56"` | 暦日の読み手は**拒否**する。テキストの読み手は綴りをそのまま返す |

**読み手の集合に「バイナリを返す読み手」も「時刻を返す読み手」も無い。** だからバイト列はテキストとして、時刻は綴りとして残り、**その型の意味は表されない**。

## 5. 結論

**16組の備考は正確である。** ただし**この記録は「Provider も保持できない」とは言っていない**——実測はその逆を示している。**語彙を広げれば（`bytea` と `time` を語彙に足せば）この16組は `unrepresented` でなくなる**、という形で限界の所在が分かった。

## 6. 被覆

実列で測った組は **38 → 54**（96組中）。**残る未測定は `lossy` 42組のみ。** 8つの `exact`・`declared-convention` 24組・`unrepresented` 16組は全数測定済み。

## 7. 検査へ変えた

- `internal/typemapping/vocabulary_has_no_binary_test.go`（新規）: 語彙が8名であり binary・time を含まないことを固定する。**語彙に binary か time が増えたら落ちる**（そのとき `unrepresented` 16組の再測定が要る）。`std.binary`・`std.time` の全組が `unrepresented` であることも固定する。
- `internal/driver/validationread/unrepresented_pairs_readers_test.go`（新規）: バイト列が `text` として描画されること・時刻の綴りを暦日の読み手が拒否しテキストの読み手が返すことを固定する。

## 8. この記録が言うこと / 言わないこと

**言う**
- `unrepresented` 16組の「表せない」を測った（54/96）。
- PostgreSQL は `bytea` と `time` で両方を保持できる。**「表せない」は TEI の語彙の限界である。**
- 読み手にバイナリも時刻も返すものが無い。

**言わない（未確認）**
- **`lossy` の残り42組は実列で測っていない。**
- **バイト列がテキストとして「そのまま戻った」のはこの6バイトの観測であり、任意のバイト列で往復するとは言っていない。**
- **Oracle の実データベースでの往復**は、この開発環境にインスタンスが無いため未実施。
- 意味の受理、製品受入、Owner の確認。

## 9. 後始末

`tei_cov6_probe` は測後に削除した。作業用 worktree は削除した。

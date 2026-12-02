# 「宣言されている」を確かめる試験は「到達できる」を保証しない（変異試験で証明）（2026-12-03、第136ラウンド）

- 関連: [#6758](https://github.com/hat47x/tei-platform/issues/6758)（`SAVE_PG_*` 28件が未被覆）・[#6804](https://github.com/hat47x/tei-platform/pull/6804)・[#6781](https://github.com/hat47x/tei-platform/pull/6781)
- 前段: [第133ラウンド](../TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)（第135ラウンドの証拠は PR #6805 上にあり main には未着）
- 状態: **並行セッションの PR #6804 の試験が、到達できないコードを通すことを変異試験で証明した。**

## 1. 目的

3つのセッションが同じ `SAVE_PG_*` 未被覆問題に着手していた。**#6804 が「試験を足して緑にする」と主張していたため、その試験が実際に何を保証するかを変異試験で測った。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `b910333a9` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. #6804 の試験（そのまま写した）

```go
func TestPostgresDiagnosticCodesAreDeclared(t *testing.T) {
    source, err := os.ReadFile("postgres.go")
    ...
    declared := string(source)
    for _, code := range []string{"SAVE_PG_DECIMAL_WIDTH", ...28件...} {
        if !strings.Contains(declared, `"`+code+`"`) {
            t.Errorf("postgres.go no longer declares %s", code)
        }
    }
}
```

**`postgres.go` をテキストとして読み、リテラルが在るかを `strings.Contains` で見る。** 到達可能性は見ていない。

## 4. 変異試験

### M1: リテラルごと消す（#6804 が捉える変異）

`SAVE_PG_NO_DATA` の return を別コードへ置き換える:

```text
postgres_codes_test.go:27: postgres.go no longer declares SAVE_PG_NO_DATA
FAIL
```

**これは捉える。** しかし M1 は「リネーム・削除」であり、#4032 が問題にした「到達できない」ではない。

### M2: リテラルは残し、分岐を死にする（#6804 が捉えない変異）

```diff
-	if entry.Mapping.SemanticData == "" {
+	if false && entry.Mapping.SemanticData == "" {
 		return &ConfigError{Code: "SAVE_PG_NO_DATA", Message: "..."}
 	}
```

**リテラルはバイト単位で残る。`SAVE_PG_NO_DATA` はどの経路からも放出できない。**

```text
$ go test ./internal/saveunit -run TestPostgresDiagnosticCodesAreDeclared -count=1
ok  	tei/internal/saveunit	0.007s
```

**PASS。** **放出できないコードを「宣言されている」と認める。**

## 5. 何が問題か

`tools/repository-plan-check` の当該テストのコメント:

> A diagnostic code is a contract: a caller branches on it, and a reader treats it as something that can be returned. **A code that no test mentions cannot be shown to be reachable**, and the run-time value then means less than its name suggests (#4032).

**求められているのは「到達できる」ことであり、#6804 が確かめるのは「テキストに在る」ことである。**

#6804 の PR 本文もこう自認している:

> 各コードが実際に**到達可能**かは検証していません。この試験が固定するのは「宣言されていること」です。

**この自認は正直である。問題は、緑になったことで #6758 が閉じられ「到達可能性は未検証」という事実が消えることにある。**

## 6. #6781 との比較

| PR | 手法 | M2 で落ちるか |
| --- | --- | --- |
| #6804 | `postgres.go` のテキスト検索 | **落ちない**（上記実測） |
| #6781 | 15コードは**実際に呼ぶ**（`validatePostgresMapping`・`NewPostgresStore`・`parseKeyString`・`ApplyChanges`・`mappingFor`）、残り13件は実DBが要り**ラチェット上限5で許可リストに入れられない** | 15コードは落ちる |

**#6781 は 28 → 13 で緑にならない。** それは弱さではなく、**緑にならないことを明示する**という主張である。

## 7. 両 PR に実測を残した

- [#6804 へのコメント](https://github.com/hat47x/tei-platform/pull/6804#issuecomment-7360419423)
- [#6781 へのコメント](https://github.com/hat47x/tei-platform/pull/6781#issuecomment-7360420202)

**選択肢を3つ提示した**: (a) #6804 を採りテストの意味を「宣言されている」へ弱める、(b) #6781 を採り main は赤いまま、(c) **#6804 を採ったうえで #6758 を「到達可能性は未検証」として開いたまま残す**。(c) を推した。

## 8. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- 残り13件の到達試験（実DBが必要）。
- #6804 の変異 M2 を CI で再現すること（ローカルのみ）。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「緑になる試験」が「何を保証するか」を変異試験で確かめた回**である。**M1（削除）は捉えるが M2（到達不能化）は捉えない**という非対称を実測で示した。

**緑は主張である。** 「緑になった」と「保証したいことが保証された」は別であり、**その差は変異試験でしか見えない。** 私は #6804 の honest な「未確認」節を評価しつつ、**緑によってその但し書きが消えること**を問題として指摘した。

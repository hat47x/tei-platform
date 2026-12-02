# rea-compare が候補集合の schema と effect を1文で拒否し、読んだ値も期待値も言わなかった（2026-12-02、第123ラウンド）

- 解消: [#6577](https://github.com/hat47x/tei-platform/issues/6577) を**同ラウンドで起票して実装解消**
- 前段: [第122ラウンド](../TEI_DOGFOODING_ROUND122_DDCANDIDATE_REVIEW_PINS_2026-12-02/README.md)
- 状態: **2つの欠陥が別の文になり、それぞれ読んだ値と期待する値を名指しするようになった。**

## 1. 目的

未使用の面 `three-element rea-candidates` / `rea-compare` を使い、**候補集合を作って比較するCLI経路**を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `acf69f34b`（`origin/main`） |
| 修正前CLI | `sha256:ce7db3255f9c8284e858be6b2e616f6342b9244bb78d94af1403537a3b9d870d` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 先に確認した「成立していた」経路

| 操作 | 結果 |
| --- | --- |
| 完全な graph を持つ Evidence から `rea-candidates` | ok、候補集合を書く |
| **その候補集合を `rea-compare` の `-before`/`-after` へ** | ok、reviewPacket を返す（**round trip 成立**） |
| 候補の内容を改竄した集合 | `candidate set fingerprint does not match its content` で拒否 |
| Evidence 自体を渡す | `unsupported candidate set schema or effect` で拒否 |
| 2つ目のJSON文書を持つファイル | `decode candidate set: invalid character '{' after top-level value` |
| 存在しないファイル | `read candidate set: open ...: no such file or directory` |

**内容の完全性（指紋）・入力の単一性・読めること、すべて守られていた。**

## 4. 見つけた欠陥

候補集合の `schemaVersion` を `tei.rea.candidate-set/v9` に変えたものと、`effect` を `read-write` に変えたものを、それぞれ `-before` に渡した:

```text
両方とも:
  {"ok":false,"error":{"code":"BEFORE_CANDIDATE_SET_INVALID",
   "message":"unsupported candidate set schema or effect"}}
```

**2つの違う欠陥が同じ文になり、どちらが悪いかも、読んだ値も、期待する値も判らない。**

### 同じ repository の他の面は両方を言う

| 面 | 診断 |
| --- | --- |
| `three-element validate` | `REA graph schema %q is not the interpreted schema %q` |
| `business-procedure` | `procedure schemaVersion %q is not %q` |
| `knowledge-data-design-candidate-review` | 照合値ピン: `expected=... current=...` |

**`rea-compare` だけがこの規則から外れていた。**

### なぜ既存試験は通ったか

`TestThreeElementREACompareRejectsUnqualifiedInputs` は**終了コードとエラーコードしか見ておらず、メッセージの内容は見ていなかった**。そのため1文のままでも PASS した。

## 5. 修正

`cmd/tei/cli_three_element_rea_compare.go` の1文を2つに分け、それぞれ読んだ値と期待する値を名指しするようにした。schema リテラルは `reaCandidateSetSchemaVersion` として命名し、拒否がそれを引用できるようにした。

## 6. 実測（修正後）

| ケース | 結果 |
| --- | --- |
| `schemaVersion` を v9（`-before`） | `candidate set schemaVersion "tei.rea.candidate-set/v9" is not "tei.rea.candidate-set/v0"` |
| `effect` を `read-write`（`-before`） | `candidate set effect "read-write" is not "read-only"` |
| `schemaVersion` を v9（`-after`） | 同じ文（`AFTER_...` コード） |
| 候補を改竄 | `candidate set fingerprint does not match its content`（従来どおり） |
| `rea-candidates` の stdout（envelope） | `schemaVersion "tei.cli.three-element.rea-candidates/v0" is not "tei.rea.candidate-set/v0"` |
| 正しい集合 | ok |

**最後の1件は副産物である。** envelope を渡した利用者に「あなたが渡したのは CLI の envelope で、期待するのは裸の集合」と**読んだ値で判るようになった。**

## 7. 変異試験

1文に戻すと、追加した試験が**両方の不満**を挙げて FAIL（`does not name "write"`・`the two members are still one sentence`・`does not name the schema it read`）。

## 8. 併せて足した試験

`cmd/tei/cli_rea_compare_schema_effect_message_test.go`:

1. schema と effect が**別の文**になり、それぞれ読んだ値と期待する値を名指しすること
2. 1文に戻っていないこと（`unsupported candidate set schema or effect` を含まないこと）
3. CLI stdout を渡したとき、**読んだ schema を名前で判別できる**こと

## 9. NOT RUN

- 実REAツール実行、実DB・実Provider・実Host、HTTP・Desktop。
- `rea-intake -before` の比較経路（`REA_COMPARISON_UNAVAILABLE` で fail-closed であり、比較しない）。

## 10. 位置付け

**「同じ repository の他の面が守っている規則に、1面だけ従っていない」非対称を見つけた回**である。指紋・単一性・読めることは全て守られていたが、**「何を期待するか」の伝え方だけが外れていた。** そして、その欠陥は**メッセージを見ない試験**のため見過ごされていた。

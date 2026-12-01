# rea-intake の -output が、自分が読んだ -evidence を無警告で上書きしていた（2026-12-02、第117ラウンド）

- 解消: 新規 Issue を起票し、同ラウンドで実装解消
- 前段: [第116ラウンド](../TEI_DOGFOODING_ROUND116_DECLARED_CROSSREF_CONFLICT_2026-12-02/README.md)
- 状態: **入力の bytes を壊さない writer になった。**

## 1. 目的

未使用の面 `three-element rea-intake` / `rea-candidates` / `rea-compare` を使い、REA Evidence の受領から比較までのCLI経路を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `55936a66d`（`origin/main`） |
| 修正前CLI | `sha256:3f5e55d691f2e4b11ec0ea4f6bec6d4b93b7994af3f0b36d09ffd6f4428abedc` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 先に確認した「成立していた」経路

合成の REA Evidence（解釈 graph と semantic graph の両方を持つ）を作り、3コマンドを順に通した。

| 操作 | 結果 |
| --- | --- |
| `rea-intake` | ok。証拠・候補・qualification・carrier gap を運ぶ |
| `rea-candidates` | ok。candidate 3件（data-element 2・cross-reference 1）。`qualification: partial`（limitation 宣言があるので正しい） |
| `rea-candidates -relation-id r_1` | ok。`relationQuestion` が direction・observedKind・basis を返す |
| `rea-compare`（同一） | ok。`unchanged=3` |
| `rea-compare`（relation を writes→reads に変更） | ok。**`observed-facts-changed=1`・`unchanged=2`** |
| `rea-compare` / `rea-candidates` の `-output` 上書き | `ok:false` で拒否 |

## 4. 見つけた欠陥

`rea-intake -output` だけが **`os.WriteFile`** を使っていた。

```go
if err := os.WriteFile(parsed.output, raw, 0o644); err != nil {
```

`-output` に `-evidence` と同じパスを渡すと:

```text
ok:true            ← 成功と答える
evidence digest: 07b9d66f... -> d3c87ba2...   ← 入力が消えている
```

**`rea-candidates` は同じ操作を拒否する。** 入力の bytes は receipt・digest が指す原本で、再生成できない。消すと来歴が壊れる。

## 5. 修正

`writeReaIntakeReviewPacket` を追加した:

1. `-output` が `-evidence` / `-model` / `-mapping` / `-before` のいずれかと同じパスなら拒否（**パスを clean + abs して比較**するので `./ev.json` と `ev.json` も同一と判別する）
2. すでに存在するファイルには書かない（`O_EXCL`）
3. 新しいパスには従来どおり書く

## 6. 実測（修正後）

| ケース | 結果 |
| --- | --- |
| `-output` = `-evidence` | `OUTPUT_WRITE_FAILED`「is the evidence this command read」・**digest 不変** |
| 同じファイルを別表記（`evidence.json` / `./evidence.json`） | 拒否・digest 不変 |
| 無関係な既存ファイル | `OUTPUT_WRITE_FAILED`「already exists」・**内容保持** |
| 新しいパス | ok・packet 書込（`schemaVersion` あり） |

## 7. 追加検証: 経路照合がすり抜けても入力は壊れない

入力パス照合は `filepath.Clean` + `Abs` で、**symlink・hardlink・大文字小文字は解決しない**。そこで意図的に経路照合をすり抜ける destina tion を試した。

| destina tion | 結果 | evidence |
| --- | --- | --- |
| evidence への hardlink | `OUTPUT_WRITE_FAILED`「already exists」 | digest 不変 |
| evidence への symlink | `OUTPUT_WRITE_FAILED` | digest 不変 |
| 既存ディレクトリ | `OUTPUT_WRITE_FAILED`「already exists」 | — |

**この3件は入力パス照合ではなく `O_EXCL` が防いでいる。** すなわち保護は二重になっていて、経路照合は「より良いメッセージ」、`O_EXCL` は「実際に書かない」担当である。M2（無条件上書き）の変異が evidence を破壊したことは、この二重構造の後者だけが data safety を持つことを示す。

## 8. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1a | 入力パス検査を削除 | 最初は **PASS**（テストが件数とパス名しか見ていなかった）。**試験を強化**（「is the evidence this command read」を含み「already exists」を含らないことを確認）してから **FAIL** |
| M2 | 無条件上書きに戻す | **FAIL** |
| M1（不成立） | 同上を別構文で書いた | build failed。**壊れた変異は証拠にならない**ため作り直した |

**M1a が最初 PASS したことは、自分の試験が「なぜ拒否したか」を見ていなかったことを示す。** 拒否の*理由*まで見るようにしてから FAIL した。

## 9. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `go build ./...` / `go vet ./cmd/tei` | clean |
| rea / three-element 集中試験 | ok |
| `./cmd/tei`（full） | 実行中 |
| CI gate（`--fast`） | PR作成前に実行 |

## 10. NOT RUN

- 実REAツール実行、実DB・実Provider・実Host、HTTP・Desktop。
- `rea-intake -mapping` / `-workspace` binding 経路。

## 11. 位置付け

**「入力を壊す writer」を見つけた回**である。3コマンドのうち2つは入力を守り、1つだけが守っていなかった。**同じ種のフラグ（`-output`）が3コマンドで違う意味**になっていることも、この欠陥を見つけたきっかけである。

# 実行記録の観測（executionobservation）

実行ジャーナル（`internal/runlog`が書くJSON Lines）を**読んで、書かれていることを報告する**だけの小さな読み取り専用パッケージです。実行は開始せず、停止も再開もせず、データベースとの照合もしません。壊れた行があれば全体を失敗として返し、部分的な答えを完全な答えと取り違えられないようにします（[実行計画](../../docs/status.md)、`internal/runlog`）。

## 何をするか

```go
observation, err := executionobservation.Observe(path)
run, found := observation.Lookup(runKey)
```

- レコードを`runKey`ごとにまとめ、**それぞれのキーが最初に現れた順**に`Observation.Runs`へ並べます。二つのキーを一つの実行へ混ぜません。
- 実行の`PlanID`・`Key`・`Attempt`・`FenceEpoch`・`Status`・`Steps`は、そのキーの**最新レコード**から取ります。`Records`は行数、`History`は全行を`RecordSummary`（試行・状態・段階数）として**ファイル順**に並べたものです。
- ファイルが無い場合は空として読み、`Complete`は`true`です。

## Runが返す項目

`Run`は、そのキーの**最新レコード**の項目を返します。

| 項目 | 意味 |
| --- | --- |
| `steps` | その試行が完走させた操作 |
| `unresolved` | 前の試行が「効果が適用されたか分からない」まま終えた操作。**完走したstepと混ぜません**。runnerは、照会が答えるまでこれを繰り返しません（適用されたかもしれない書込みを繰り返すのが重複の作り方です） |
| `planRevision` | その試行が動いた宣言の版。記録していない呼出し元では空 |
| `sourceRevision` | その試行が読んだSource Indexの版。記録していない呼出し元では空 |
| `history` | そのキーの全行（試行・状態・段階数）を**ファイル順**に並べたもの |
| `stepResults` | 各操作が**最新の試行で答えたこと**。`outcome`はrunnerの三値（`resolved`・`blocked`・`failed`）で、**レコードの状態語彙とは別**である。`detail`はrunnerが答えについて述べたこと。`reads`はstepが読んだ宣言済み入力と、読んだときの値（`unread`は「読んでいない」であり、空として読んだこととは別）。`steps`にあって`stepResults`にない操作は、この項目が存在する前に記録されたものであり、「未記録」であって成功ではない |

`stepResults`の`outcome`を知らない値で返すjournalは、読み取りが**失敗**します。推測した結果を返しません。

## 五つの進捗値

`Progress`は最新レコードの`Status`から決まります。

| 値 | 意味 |
| --- | --- |
| `not-started` | 記録が無い。`Lookup`が返す値で、`Complete`が`true`のときだけ「開始していない」という事実として読めます |
| `running` | 未完了のまま動いている |
| `completed` | 完了した |
| `blocked` | 前提条件が満たされずに止まった。**失敗ではありません**（何も試行していません） |
| `failed` | 操作が失敗した |

`blocked`を`failed`へ読み替えません。知らない`Status`は**エラー**であり、推測した進捗を返しません。

## Complete と未記録のキー

- `Complete`はジャーナル全体を読めたとき（欠けたファイルを含む）に`true`です。
- 壊れた行や知らない状態があると、`Observe`はエラーを返し、`Complete`を`false`にし、**実行を一件も返しません**。部分的な答えを完全な答えと取り違えないためです。
- `Lookup`は記録の無いキーに対して`found=false`と`Progress: not-started`を返します。これを「開始していない」と読めるのは`Complete`が`true`のときだけです。`Complete`が`false`なら読み取りが不完全であり、未記録は事実ではありません。

## 境界（主張しないこと）

`AuthorityLimits()`は次の6文を固定で返します。

- 記録された内容を報告するだけで、その値が正しいとは主張しません。
- データベースとの照合をしません。
- 段階の効果が実際に起きたことを証明しません。
- `blocked`は失敗ではありません（何も試行していません）。
- ブレークポイントや実デバッガではなく、実行を停止・再開できません。
- 読み取り専用であり、実行を再開しません。

## テスト

`observation_test.go`が、欠けたファイル、実行中→完了の二行、`blocked`（`failed`でないこと）、`failed`、二つの`runKey`の分離、壊れた行（エラー・`Complete=false`・実行ゼロ）、知らない状態の拒否、観測前後でジャーナルのバイト列が変わらないこと、`Lookup`の三つの場合、`AuthorityLimits`が6件であることを検査します。

```bash
go test ./internal/executionobservation/ -count=1
```
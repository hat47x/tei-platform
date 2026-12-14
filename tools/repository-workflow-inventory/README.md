# ワークフローの索引（生成と照合）

`.github/workflows/README.md` を、ワークフローファイルから**生成**し、コミット済みの内容と**照合**します。

**このツールは README だけを書きます。** ワークフロー本体には触れません。

## なぜ生成なのか

索引は「110本のワークフローファイルに索引が無く、どのワークフローがどのパスを検査するかを1つずつ開いて確かめていた」状態を直すために作りました。ところが**置いたその日に2回ずれて**います。あるセッションがワークフローを1本足し、別のセッションが既存の契機を変え、どちらも表を前の木のままにしました。

「README にファイル名が載っているか」だけを見る検査は**1つ目のずれは捕まえますが、2つ目は見ません**。`name:` を変えても行は残るので、表は載っているのに間違っている状態になります。だから**全体を生成物として突き合わせます**。

## 使い方

```bash
# 生成した README を表示
go run ./tools/repository-workflow-inventory

# 作り直す
go run ./tools/repository-workflow-inventory -write

# ずれていれば exit 1（CI の段として使える）
go run ./tools/repository-workflow-inventory -check
```

## 何を読むか

| 列 | 読み元 |
| --- | --- |
| ファイル | ディレクトリの `.yml` |
| 名前 | そのファイルの `name:` |
| 実行契機 | `on:` の下、**2スペースの深さ**にあるキー |
| パスで絞る | ファイルに `paths:` があるか |

**何を検査するかの説明は生成しません。** ファイルから導けない文章は推測になり、推測した説明は無いより悪いからです。本体と検査対象の文書を正とします。

## 検査

`TestWorkflowReadmeMatchesTheWorkflowFiles` が、コミット済みの README と生成物の一致を検査します。

**負例で固定しています**（どれも「生成物が変わる」ことを確かめるもの）:

| 試験 | 何を固定するか |
| --- | --- |
| `TestRenderChangesWhenAWorkflowIsAdded` | 新しいワークフローで生成物が変わる |
| `TestRenderChangesWhenANameChanges` | `name:` の変更で生成物が変わる（ファイル名の検査では見えないずれ） |
| `TestRenderChangesWhenATriggerIsAdded` | `on:` の追加で生成物が変わる |
| `TestMatchesDetectsDriftAndToleratesLineEndings` | 古い README は一致しない／CRLF は一致する |
| `TestEventsOfReadsTheOneLineForm` | `on: [push, pull_request]` の1行形式も読む |
| `TestFieldValueReportsAMissingName` | `name:` が無いファイルは `(no name field)` |
| `TestRenderSortsByFileName` | 並びはファイル名順（ディレクトリ順に依存しない） |

## 限界

- **`paths:` の中身は載せません**（有無だけ）。どのパスで起動するかは各ファイルを読む必要があります。
- **`on:` の入れ子（`paths`）をイベントと誤読しないための規則は「2スペースの深さ」**です。`on:` を別の書き方（アンカー付き YAML など）にすると読めません。
- **`workflow_dispatch` の入力や `schedule` の cron は載せません。**

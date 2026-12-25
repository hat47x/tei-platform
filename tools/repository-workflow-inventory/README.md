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

## 振る舞い仕様（README駆動BDD）

この節は、コミット済みの索引が**ワークフローからの生成物と一致したときだけ `ok` を出し、ずれを成功と読ませない**ことを、実行可能な例で固定する。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme tools/repository-workflow-inventory/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| V1 | `.github/workflows/README.md` が現在のワークフローからの生成物と一致したときだけ `ok` を出し、終了コード0で終わる | §使い方の「ずれていれば exit 1」と§検査の `TestWorkflowReadmeMatchesTheWorkflowFiles`（2026-12-15に実測: 標準出力1行 `ok`・終了コード0） |
| V2 | 索引は生成物であり、手で編集しないことと、作り直すコマンドを索引自身が述べる | §なぜ生成なのかと、生成物の冒頭（2026-12-15実測: 冒頭が `# GitHub Actions のワークフロー`、`この表は手で編集しません`・`-write` の記述を含む） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "V1-index-matches-workflows",
  "constraint": "V1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./tools/repository-workflow-inventory", "-check"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "ok"
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "V2-index-says-it-is-generated",
  "constraint": "V2",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./tools/repository-workflow-inventory"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutContains": ["# GitHub Actions のワークフロー", "この表は手で編集しません", "repository-workflow-inventory -write"]
  }
}
```

`-check` が0で終わることは「索引が最新である」ことだけを言う。索引は生成物であり、**ワークフローが実際に何を検査するかは索引に載らない**（§限界のとおり `paths:` の中身・`on:` の入れ子・入力・cron は載せない）。ここでの `ok` を、CIの網羅性や各ワークフローの正しさの証明と読んではならない。

## 限界

- **`paths:` の中身は載せません**（有無だけ）。どのパスで起動するかは各ファイルを読む必要があります。
- **`on:` の入れ子（`paths`）をイベントと誤読しないための規則は「2スペースの深さ」**です。`on:` を別の書き方（アンカー付き YAML など）にすると読めません。
- **`workflow_dispatch` の入力や `schedule` の cron は載せません。**

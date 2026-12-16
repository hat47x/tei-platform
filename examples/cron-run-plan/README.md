# 通常の cron から計画を起動する例（独自スケジューラを持たない）

この例は、**既存の Host や cron が起動を担当し、TEI は実行の同定と記録を担当する**という分担を、出荷CLIで確かめるための小さな作業領域です。TEI 自身は常駐スケジューラを持ちません。

## 何を確かめられるか

1. 同じ業務日付で二度起動しても、**二度目は実行しない**。cron の重複起動・再試行・手動再実行は、run key が同じなので「完了済み」として拒否される。
2. 初回起動は `runnable: true`（`decision` は「開始」）。
3. 業務日付が違えば別の run key になり、**取りこぼした回を勝手に補わない**（catch-up は Host の判断であり、TEI は「いま渡された日付」だけを扱う）。

## 分担

| 担当 | 何を決めるか |
| --- | --- |
| Host・cron | **いつ**起動するか（間隔・営業日・休日・期限・再試行）。 |
| TEI（`tei run-plan`） | **どの実行か**（run key。計画＋業務キー）、**何をするか**（preflight の判定）、**何を残すか**（run journal・生涯記録）。 |

TEI は起動時刻を持たないため、`-business-date` で渡された日付から run key を導出します。この例では暦（`calendar sales.fiscal`）と期間（`period sales.month`）が業務日付を業務キー（会計月）へ写します。

```sh
# cron はこれを毎日（または毎営業日）呼ぶ
tei run-plan -workspace examples/cron-run-plan/workspace \
  -run-plan sales.monthly_close \
  -business-date "$(date +%F)" -time-zone Asia/Tokyo \
  -run-log /var/lib/tei/run.jsonl -execute -application app
```

`-execute` は `-application` と、宣言された効果を書く先（実DBなら `-store-dsn`）を必要とします。この例は**宣言だけ**を持ち、実行先の DB を含まないため、`-execute` は段で失敗します（この例が示すのは起動の同定と重複の拒否までです）。

## 構成

| ファイル | 内容 |
| --- | --- |
| `workspace/tei.workspace.yaml` | 意味だけを読む作業領域 |
| `workspace/semantic/sales/close.tei` | 計画・期間・暦・能力 |
| `run-log-completed.jsonl` | **同じ run key が完了済み**であることを表す固定の記録（重複起動の再現用） |

`run-log-completed.jsonl` の `runKey` は、`-business-date 2026-10-15` からこの暦が導出する値（`sales.monthly_close` と会計月 `2027-07`）です。業務日付の導出規則が変われば、この記録は一致しなくなり、試験が落ちます。

## この例が示さないこと

- **実行そのもの**（実DBへの作用、外部への送出）。`-execute` には実DBとアプリケーションが必要です。
- 期限・営業日・休日の判定（Host の責務）。
- 取りこぼした回の補完（catch-up）や、別の業務キーへの振り替え。**回復は未完了 run の再開か、作用の照会**で行います。

## 振る舞い仕様（README駆動BDD）

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | 同じ業務日付の二度目の起動は実行しない（完了済みとして拒否し、段は `not-reached`） | run key が計画＋業務キーで決まること、完了済みの再実行を拒否する規則 |
| C2 | 記録が無い初回起動は `runnable: true` で開始と答える | 同じ規則の「まだ始まっていない」側 |
| C3 | 業務日付が違えば別の run key になり、取りこぼした回を勝手に補わない | run key は渡された業務日付だけから導出される |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-second-tick-is-refused",
  "constraint": "C1",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/cron-run-plan/workspace", "-run-plan", "sales.monthly_close", "-business-date", "2026-10-15", "-time-zone", "Asia/Tokyo", "-run-log", "examples/cron-run-plan/run-log-completed.jsonl"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": false,
          "decision": "the run is already completed; repeating it needs a different business key"
        }
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C2-first-tick-starts",
  "constraint": "C2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/cron-run-plan/workspace", "-run-plan", "sales.monthly_close", "-business-date", "2026-10-15", "-time-zone", "Asia/Tokyo"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": true,
          "action": "start"
        }
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C3-another-date-is-another-run",
  "constraint": "C3",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/cron-run-plan/workspace", "-run-plan", "sales.monthly_close", "-business-date", "2026-11-15", "-time-zone", "Asia/Tokyo", "-run-log", "examples/cron-run-plan/run-log-completed.jsonl"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": true,
          "action": "start"
        }
      }
    }
  }
}
```

この節が言うのは観測した範囲の一致だけです。実行・期限・休日・catch-up は上の「示さないこと」に残ります。

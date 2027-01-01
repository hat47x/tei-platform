# 通常の cron から計画を起動する例（独自スケジューラを持たない）

この例は、**既存の Host や cron が起動を担当し、TEI は実行の同定と記録を担当する**という分担を、出荷CLIで確かめるための小さな作業領域です。TEI 自身は常駐スケジューラを持ちません。

## 何を確かめられるか

1. 同じ run key の**完了済み記録**があれば、preflight は再実行を拒否する。前回が未完了なら同じ判断にはならない。
2. 実行記録を渡さない初回の対照では `action: start`・`runnable: true` と答えるが、実行枠の予約ではなく、同時実行の検査も未実施である。
3. 別の**会計月**を指す日付は別の run key になる。同じ会計月の日付は異なっていても同じ run key になる。取りこぼした回を補うかは Host が決める。

## 分担

| 担当 | 何を決めるか |
| --- | --- |
| Host・cron | **いつ**起動するか（間隔・営業日・休日・期限・再試行）。 |
| TEI（`tei run-plan`） | **どの実行か**（run key。計画＋業務キー）、**何をするか**（preflight の判定）、**何を残すか**（run journal・生涯記録）。 |

TEI は起動時刻を持たないため、`-business-date` で渡された日付から run key を導出します。この例では暦（`calendar sales.fiscal`）と期間（`period sales.month`）が業務日付を業務キー（会計月）へ写します。

```sh
# Host のスクリプトから、確定した業務日付を引数で渡す（この例は実行前の照会のみ）
tei run-plan -workspace examples/cron-run-plan/workspace \
  -run-plan sales.monthly_close \
  -business-date "$1" -time-zone Asia/Tokyo \
  -run-log /var/lib/tei/run.jsonl
```

実行に使う Host は、実行可能な Application の束縛と、業務作用に必要な Provider を別途構成します。同一 journal の検査は検査時点の観測であり、開始と一体の排他ではありません。並行起動を防ぐ必要がある場合は、Host が実行全体を排他する仕組みを用意します。終了コード 0 は preflight の応答が得られたという意味で、実行完了ではありません。

## 構成

| ファイル | 内容 |
| --- | --- |
| `workspace/tei.workspace.yaml` | 意味だけを読む作業領域 |
| `workspace/semantic/sales/close.tei` | 計画・期間・暦・能力 |
| `run-log-completed.jsonl` | **同じ run key が完了済み**であることを表す固定の記録（重複起動の再現用） |

`run-log-completed.jsonl` の `runKey` は、`-business-date 2026-10-15` からこの暦が導出する値（`sales.monthly_close` と会計月 `2027-07`）です。業務日付の導出規則が変われば、この記録は一致しなくなり、試験が落ちます。

## この例が示さないこと

- **実行そのもの**（実DBへの作用、外部への送出）。この例には実行用の Application の束縛がありません。
- 期限・営業日・休日の判定（Host の責務）。
- 取りこぼした回の補完（catch-up）や、別の業務キーへの振り替え。**回復は未完了 run の再開か、作用の照会**で行います。

## 振る舞い仕様（README駆動BDD）

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | 同じ会計月に完了済み記録があれば、別の日付を渡しても preflight は再実行を拒否する | 10月15日と10月20日は同じ会計月。完了済みの再実行を拒否する規則 |
| C2 | 記録を渡さない対照では `runnable: true` で開始と答えるが、同時実行は未検査 | 同じ規則の「まだ始まっていない」側と、journal 未指定 |
| C3 | 別の会計月を指す日付は別の run key になる | 4月始まりの暦で11月は会計年度の第8月 |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-second-tick-is-refused",
  "constraint": "C1",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/cron-run-plan/workspace", "-run-plan", "sales.monthly_close", "-business-date", "2026-10-20", "-time-zone", "Asia/Tokyo", "-run-log", "examples/cron-run-plan/run-log-completed.jsonl"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": false,
          "action": "refuse",
          "keyValues": ["2027-07"],
          "steps": [{"operation": "sales.close", "status": "not-reached"}]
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
          "action": "start",
          "keyValues": ["2027-08"]
        }
      }
    }
  }
}
```

この節が言うのは観測した範囲の一致だけです。実行・期限・休日・catch-up は上の「示さないこと」に残ります。

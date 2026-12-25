# 宣言を満たせない実行環境では、計画が段の手前で止まる例

この例は、能力が**束縛への要求**を宣言したとき、`tei run-plan` がその要求をどう扱うかを、出荷CLIで確かめるための最小の作業領域です。

## 何を確かめられるか

1. `tei validate -workspace examples/guarded-detail-plan/workspace` が `ok`。能力 `sales.customer.save_all` が `detailGuard digest`（明細集合のダイジェストを比較すること）と `receipt required`（試行の同一性と確定結果の記録）を宣言する。
2. `tei run-plan` の答えが、**その二つを満たせない実行環境では計画を開始しない**と述べる。
   - `runnable: false`
   - `stopAt` は宣言した能力の段
   - `declaredRequirements` が `receipt` と `detailGuard` を、`supplied: false` と理由つきで名指す
3. 存在しない計画を名指すと拒否され、空の答えで成功を装わない。

## なぜ止まるか

`detailGuard digest` と `receipt required` は、能力の性質ではなく**束縛（実行環境）への要求**です。満たせないまま走らせて成功を報告すると、明細の取り違えを見ないまま書いたこと、または再試行・照会のために必要な記録が無いことを、黙って受け入れてしまいます。だから TEI は「満たせない」を**名指して止まる**のであって、既定値で補いません。

満たせる実行環境の側（`saveunit` の明細ダイジェスト比較、`command` の生涯記録）は、この例の範囲外です。整備は [#8359](https://github.com/hat47x/tei-platform/issues/8359) と [#8095](https://github.com/hat47x/tei-platform/issues/8095) で追跡しています。

## 実行

```sh
go run ./cmd/tei validate -workspace examples/guarded-detail-plan/workspace
go run ./cmd/tei run-plan -workspace examples/guarded-detail-plan/workspace -run-plan sales.customer.save_plan -input customer_id=C-1
```

## 実行を求めた場合も同じ場所で止まる

`-execute` を付けて実行を求めても、**段の手前で止まり、その段は走りません**。run の判定は「開始」で、その後の段が `blocked` になります。

```sh
go run ./cmd/tei run-plan -workspace examples/guarded-detail-plan/workspace \
  -run-plan sales.customer.save_plan -input customer_id=C-1 \
  -run-log run.jsonl -application app -execute
```

`run.jsonl` には、開始の記録（`running`）と、段を実行しなかった記録（`blocked`、理由は宣言名）が残ります。**能力を呼ぶ記録（`resolved`）は残りません。** この挙動は `cmd/tei/cli_run_plan_requirements_test.go` が固定しています。

## 構成

| ファイル | 内容 |
| --- | --- |
| `workspace/tei.workspace.yaml` | 意味だけを読む最小の作業領域 |
| `workspace/semantic/sales/customer.tei` | `Customer` の Data 一件、要求を宣言する能力一つ、その能力を段に持つ計画一つ |

## この例が示さないこと

- **要求を満たす実行環境での実行**（`detailGuard` の digest 比較、生涯記録の書き込み）は示しません。この例は満たせない場合の停止だけを扱います。
- 実DB・実Provider・EKI への接続はありません。
- 「止まる」ことは**認可の確認**ではありません。止める理由は宣言の不足だけです。

## 振る舞い仕様（README駆動BDD）

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | 要求を満たせない実行環境では、計画は段の手前で止まり、満たせない宣言を名指す | 能力の `detailGuard digest`・`receipt required` の宣言 |
| C2 | 存在しない計画は拒否し、空の計画や既定の答えで成功を装わない | 未知の計画IDは計画を作れない |
| C3 | 同じ作業領域の検証は通り、宣言そのものは受理される（拒否されるのは実行だけ） | `tei validate` の成功条件 |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-unmet-requirement-stops-the-plan",
  "constraint": "C1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/guarded-detail-plan/workspace", "-run-plan", "sales.customer.save_plan", "-input", "customer_id=C-1"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": false,
          "stopAt": "sales.customer.save_all"
        }
      }
    },
    "stdoutJSONArrayContains": [
      {
        "path": "result.preflight.declaredRequirements",
        "match": {"operation": "sales.customer.save_all", "requirement": "receipt", "supplied": false}
      }
    ],
    "stdoutContains": ["detailGuard digest", "receipt required"]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C2-unknown-plan-is-refused",
  "constraint": "C2",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/guarded-detail-plan/workspace", "-run-plan", "sales.customer.nonexistent", "-input", "customer_id=C-1"],
  "timeoutSeconds": 180,
  "expect": {
    "exitNonZero": true,
    "stdoutNotContains": ["\"runnable\": "]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C3-declaration-itself-validates",
  "constraint": "C3",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "validate", "-workspace", "examples/guarded-detail-plan/workspace"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "ok"
  }
}
```

この節が言うのは観測した範囲の一致だけです。要求を満たす側の実行、実DB、認可は上の「示さないこと」に残ります。

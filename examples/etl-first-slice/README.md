# ETLの最初の一巡

この例は、入力TSVを宣言から読んで期待TSVと同じ結果にする、最小の一巡です。

## 1. 中身

```text
examples/etl-first-slice/
├── input/orders.tsv      入力（受注の明細）
├── input/rates.tsv       宣言データとして読む変換表
├── workspace/            TEIの宣言だけを置いた作業領域
│   ├── tei.workspace.yaml
│   └── semantic/etl/order-row.tei   入力行の意味・品質rule
│   └── semantic/etl/rate-row.tei    変換表の意味・品質rule
│   └── semantic/etl/batch.tei       3段のcapability・出力Data・run-plan
└── expected/order-summary.tsv  手で決めた期待（実装から独立）
```

## 2. 状態

**試験だけ。** この例は、参照実装 [`tools/reference-etl-batch-slice`](../../tools/reference-etl-batch-slice/README.md) によって実際に走ります。固定TSVを型付きで読み、`accepted` だけを通し（Filter）、通貨をJPYへ直し（Convert）、顧客ごとに数量と金額を集計して（Aggregate）、決定的な出力を書きます。

**実DB・外部API・メッセージからの取得は未実施**です。出力digestの一致は意味の受理でも業務確定でもありません。

## 3. 実行方法

リポジトリのルートから実行します。

```sh
go test ./tools/reference-etl-batch-slice -count=1

go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -rates examples/etl-first-slice/input/rates.tsv \
  -rate-fiscal-year 2026 -rate-month 4 -rate-base-currency JPY \
  -out <書き込み先の空ディレクトリ> \
  -expected examples/etl-first-slice/expected/order-summary.tsv
```

`-workspace` は**この例の作業領域**を指します。`reference/workspace` は `etl.order_row` を宣言していないため使えません。`-rates` と基準期の三つも必須で、変換表無しの実行を既定にしません。

出力は `order-summary.tsv`（列順 `customer, quantity, amount_jpy`・LF改行・金額は十進scale 3）、`run.json`（段ごとの状態・件数・出所）、`manifest.json`（出力のSHA-256とmember集合）です。`order-summary.tsv` は上の `expected/order-summary.tsv` と全行一致します。

## 4. この例で確かめられること

- 列名を宣言した `semantic.Data` から読み、二つ目の列一覧を持たないこと。
- `accepted` 以外の行を通さないこと（入力の `draft` と `cancelled` は集計に入りません）。
- 通貨ごとの変換表でJPYへ直し、**変換できない通貨を0円へ置換しない**こと。
- 顧客ごとの数量・金額を、丸めを最後に一度だけ行って十進で出すこと。
- 空セル（NULL）・取得できなかった行・0件の成功を**別の結果**として返すこと。
- Workspaceが宣言した品質rule（`quantity_positive`）を読取った行に適用し、ゼロや負の数量で**要約を公開しない**こと。空セルは読取側の`undecided`のままで、0として評価されません。
- 3段が`capability`、出力が`data`、意味が`run-plan etl.first_slice.batch`として**同じWorkspaceに宣言**され、`tei validate`が通り、参照実装がその宣言（操作順・`resume`・同時実行・業務キー・出力）を読み取り前に突き合わせること。食い違えば走らず、一致すれば宣言のIDと指紋が`run.json`に残ります。
- 出力を一時領域から公開し、途中で失敗したときに部分ファイルを残さないこと。

## 5. この例で確かめられないこと

- REST/OData・メッセージからの取得。入力は固定のTSVと、SQLite/実PostgreSQLからの読取（DSNゲート試験）です。
- チャンク・ストリーミング・差分・増分（設計上の比較のみ。チャンクの有資格mergeは試験だけ）。
- 再開・回復は**純粋変換級の判定と入口まで**（`-resume`はfencingの証明が無い限り`attempt-fence`で拒否）。失敗回復の照会（Receipt lookup）、他の三級、外部Effect（W7）、EKI・既存Hostへの委任（W8）は未実施。
- CLIサブコマンド名は**正式採用していません**。実行入口は上の `go run` だけで、製品CLIの `acceptedCommands` には入れていません。

## 6. 関連する文書

- [実行できる例の入口](../README.md)
- [参照実装のREADME](../../tools/reference-etl-batch-slice/README.md)（変換段・規則・独立Expectedの詳細）
- [ETL・Batch設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)（§12・§14のW1/W2/W3/W5）
- [TEIを動かす](../../docs/getting-started.md)
## 振る舞い仕様（README駆動BDD）

この例の計画（3段の純粋変換）について、`tei run-plan` が**各段を委譲できるか**を宣言から答えること、**答えを出すだけで実行しない**ことを実argvで固定します。期待は宣言と設計から書いたもので、実装の出力を写したものではありません。

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | データ作用を宣言しない3段は、いずれも `class: pure-computation` かつ `eligible: true`（答えが結果そのもので、後から観測する効果が無い） | 3 capability が `effect` を宣言しないこと |
| C2 | `tei run-plan` は preflight であり、**実行も記録もしない**。実行の欄は現れず、段は `ready` のまま | サブコマンド名と、`-execute` を付けていないこと |
| C3 | 存在しない計画は拒否し、空の計画や既定の答えで成功を装わない | 未知の計画IDは計画を作れない |
| C4 | 記録の保存先を渡していない実行は、**何も残らない**と文で述べる（欄を空にして記録があると思わせない） | `-run-log`・`-lifecycle`を渡していないこと |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-pure-computation-steps-are-delegable",
  "constraint": "C1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/etl-first-slice/workspace", "-run-plan", "etl.first_slice.batch", "-input", "order_id=1001"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONArrayContains": [
      {
        "path": "result.preflight.delegation",
        "match": {"operation": "etl.filter_orders", "class": "pure-computation", "eligible": true}
      },
      {
        "path": "result.preflight.delegation",
        "match": {"operation": "etl.convert_to_jpy", "class": "pure-computation", "eligible": true}
      },
      {
        "path": "result.preflight.delegation",
        "match": {"operation": "etl.aggregate_by_customer", "class": "pure-computation", "eligible": true}
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C2-answer-is-not-a-run",
  "constraint": "C2",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/etl-first-slice/workspace", "-run-plan", "etl.first_slice.batch", "-input", "order_id=1001"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "runnable": true
        }
      }
    },
    "stdoutNotContains": ["\"run\": "]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C3-unknown-plan-is-refused",
  "constraint": "C3",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/etl-first-slice/workspace", "-run-plan", "etl.first_slice.nonexistent"],
  "timeoutSeconds": 180,
  "expect": {
    "exitNonZero": true,
    "stdoutNotContains": ["\"delegation\": "]
  }
}
```

この節が言うのは観測した範囲の一致だけです。委譲の実行、EKIへの送出、結果照会、実DBへの作用は、下の「確かめられないこと」に残ります。

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C4-nothing-is-recorded",
  "constraint": "C4",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/etl-first-slice/workspace", "-run-plan", "etl.first_slice.batch", "-input", "order_id=1001"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "preflight": {
          "evidence": {
            "journal": false,
            "lifecycle": false
          }
        }
      }
    },
    "stdoutContains": ["no run journal was supplied", "no durable lifecycle was supplied"]
  }
}
```
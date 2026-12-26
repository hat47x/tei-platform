# 遠隔に公開した供給回答をTEIの業務Operationから呼ぶ例

この例は、**TEIの業務Operationひとつ**を、供給側が本体を開示しないまま遠隔サービスとして提供し、利用側が同じ経路で呼べることを、出荷CLIと実HTTPで確かめます。

PR #8808 で統合した外部連携経路（`external-contract` 取込み → `external-call` 実送出 → `-lookup` 照会 → `-rerun` 再実行）を、TEIの業務Operationと `composition` の実現方式の選択へ接続します。新しいCore概念・Capability→外部呼出しの結合機構は足しません（U13〜U18の未決判断を推測で埋めない）。

## 確かめられること

1. `tei validate -workspace examples/remote-supply` が `ok`。capability `supply.answer.request` と command pattern、`bind http-api`、environmentの `resource secret`、database永続化が受理される。
2. 派生されたcreate操作 `remote_supply.create.supply.inquiry` は `origin=overridden`（overriddenBy=pattern）。`tei operations` で読める。
3. `tei operation-api -operation remote_supply.create.supply.inquiry` が**公開文書**を導出する:
   - `paths`: `POST /supply/answers`（経路は結合宣言からだけ）
   - request/response schema: 宣言された型（`x-tei-type: std.code|std.integer|std.identifier` 付き。十進数・金額は文字列の規約に従う欄はこの例に無い）
   - `x-tei-transport.security`: `supply-api-credential`——**方式名だけ**。秘密値はenvironmentが `inject environment "TEI_SUPPLY_CREDENTIAL"` で配信する
   - `authorityLimits`: 文書は実行権限・配備・Owner受理ではない
4. `published/supply-answers.openapi.json` は導出結果そのもの。`tools/reference-remote-supply` の同和試験が、公開文書と導出の食い違いを負例で捕まえる。
5. `tei external-contract -document published/…json` が1操作を取込む。`tei external-utilization` が、起点URLと資格情報を**blocking**、timeout・再試行・冪等を**unspecified**として返す——文書が業務上の意味（単位、期間、相手先、有効期限）を述べていないことを名指す。
6. `tei external-call` が、呼出し元のBinding（起点URL・credentialの**環境変数名**・timeout・冪等ヘッダー・照会経路）で実HTTP送出する:
   - `-dry-run` はサーバへ接触しない
   - 202 は `accepted-pending`。**外部効果は常に `unknown`**——2xxは外部効果の証拠ではない
   - `-lookup` は受信側の応答を**観測**として返す。業務完了の判定ではない
   - 終了コード0でも、`result.outcome` が `lookup-error` なら照会は成功していません。[ローカル試験](https://github.com/hat47x/tei-platform/issues/1174#issuecomment-7732508213)で照会が拒否されたときの応答の抜粋です。
     ```json
     {"result":{"outcome":"lookup-error","lookup":{"status":403},"externalEffect":"unknown"}}
     ```
     未適用とみなして再送せず、照会が許可されてから同じキーで照会し直します。
   - `-rerun` はjournalの記録で判定する: 受信済みは照会を要求、拒否済みは再送を拒否、結果不明（server-error・transport-error）は**記録済みの照会 not-found** があるときだけ同じキーで許される
   - 秘密値はstdout・`-out`・URL・エラーへ出ない
7. `tools/reference-remote-supply` は、**公開文書だけ**を読む供給側の実装（自社の在庫モデルは非開示）。同一契約を `composition` のRegistryで local実装と遠隔実装として宣言すると、消費側の要求（Contract）は不変のまま、実現方式の選択だけが変わることを試験で固定する。未pinningの選抜は**曖昧**として拒否され、pinningは候補＋検証対象を返す——選択は消費者（Owner）の判断である。

## 実行

```sh
go test ./tools/reference-remote-supply
```

この1本が縦断を実行します。出荷CLIを実バイナリとして `go build` し、ローカルの実HTTPサーバに対して実argv・実終了コードで検査します。手でも確かめるなら:

```sh
go run ./cmd/tei validate -workspace examples/remote-supply
go run ./cmd/tei operations -workspace examples/remote-supply -application remote_supply
go run ./cmd/tei operation-api -workspace examples/remote-supply -application remote_supply -operation remote_supply.create.supply.inquiry
go run ./cmd/tei external-contract -document examples/remote-supply/published/supply-answers.openapi.json
go run ./cmd/tei external-utilization -document examples/remote-supply/published/supply-answers.openapi.json
```

`external-call` の実送信は試験の中でだけ行います（相手はローカルに立てた参照サーバ）。第三者サービスへの実接続はこの例の範囲ではありません。

## 構成

| ファイル | 内容 |
| --- | --- |
| `semantic/supply/supply.tei` | `Inquiry`・`Answer` の2 Data と capability |
| `applications/remote-supply/application.tei` | アプリケーションとdatabase束縛 |
| `applications/remote-supply/patterns/answer-request.tei` | command pattern と `bind http-api`（経路・動詞・body・secret名） |
| `databases/supply-core/…` | database宣言と Inquiry の永続化（派生create操作のために必要） |
| `environments/dev/environment.tei` | database-instance・bind・`resource secret` |
| `published/supply-answers.openapi.json` | 出荷CLIが導出した公開文書（手で編集しない。同和試験が守る） |

## 振る舞い仕様（README駆動BDD）

この例の実行面（`operation-contract` の `execution`）が、結合宣言と作用宣言から何を導出し、何を導出しないかを実argvで固定します。期待は宣言から書いたもので、実装の出力を写したものではありません。

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | 宣言された遠隔bindingが実行面に載り、経路・動詞・secret名（値ではない）が契約から読める | `patterns/answer-request.tei` の `bind http-api` の値 |
| C2 | 作用と遠隔の両方を一語で隠さない。効果が不明なときの扱いは共有語彙の `lookup-first`、再試行の級は境界が決め試行回数は未宣言 | capability の `effect create supply.inquiry`、外部呼出しの不明効果の規約、実行境界の失敗分類 |
| C3 | 存在しない操作は拒否し、空の契約や既定の答えで成功を装わない | 未知の操作IDは契約を作れない |
| C4 | 計画の答えが、その段を**業務作用かつ外部呼出し**として載せ、委譲不可と述べ、照会の三語を名指す | capability の `effect create` と pattern の `bind http-api` |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-declared-binding",
  "constraint": "C1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "operation-contract", "-workspace", "examples/remote-supply", "-application", "remote_supply", "-operation", "remote_supply.create.supply.inquiry"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "execution": {
        "delegation": {
          "mode": "declared",
          "entry": "http-api",
          "route": "/supply/answers",
          "method": "post",
          "secretRef": "supply-api-credential"
        }
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C2-effect-and-class",
  "constraint": "C2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "operation-contract", "-workspace", "examples/remote-supply", "-application", "remote_supply", "-operation", "remote_supply.create.supply.inquiry"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "execution": {
        "class": "business-effect+external-call",
        "effect": {
          "mode": "declared",
          "kind": "create",
          "unknownPolicy": "lookup-first"
        },
        "retry": {
          "policy": "boundary-classified",
          "attempts": "not-declared"
        }
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C3-unknown-operation",
  "constraint": "C3",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "operation-contract", "-workspace", "examples/remote-supply", "-application", "remote_supply", "-operation", "remote_supply.create.supply.nonexistent"],
  "timeoutSeconds": 180,
  "expect": {
    "exitNonZero": true,
    "stdoutEmpty": true
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C4-plan-answer-carries-delegation",
  "constraint": "C4",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "run-plan", "-workspace", "examples/remote-supply", "-run-plan", "supply.answers", "-input", "inquiry_id=Q-1"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONArrayContains": [
      {
        "path": "result.preflight.delegation",
        "match": {
          "operation": "supply.answer.request",
          "class": "business-effect+external-call",
          "eligible": false,
          "entry": "http-api",
          "lookup": {
            "kind": "external-call-lookup",
            "observed": "lookup-observed",
            "notFound": "lookup-not-found",
            "error": "lookup-error"
          }
        }
      }
    ]
  }
}
```
この節が言うのは観測した範囲の一致だけです。遠隔への実送出・受領・結果受理、配備、認可、および実行面を委譲の許可として使えることは、下の「示さないこと」に残ります。

## この例が示さないこと

- **外部効果の成立**: 2xx・照会応答は外部で何が起きたかの証拠ではありません。確定結果の意味受理はOwnerの判断です。
- **業務上の意味の可搬性**: 公開文書は構造と型を述べますが、単位・期間・相手先・見積期限は述べません。それらを結ぶのはU15〜U18の未決判断であり、`external-utilization` が欠落として名指すまでです。
- **security方式名の運搬**: 導出文書は方式名を `x-tei-transport.security` 拡張に置きます。OpenAPI標準の `security`/`securitySchemes` 欄は書かず、`external-contract` の取込み投影が運ぶsecurityは空です——**公開文書と取込みの間のこの隙間は現在の状態**であり、試験がその事実を固定しています。
- **Capability→外部呼出しの結合機構**: 業務capabilityの実装を遠隔呼出しへ束ねる宣言（U14/U18の草案段階）はありません。遠隔呼出しは呼出し元のBindingとCLIで行われます。
- **照会応答の本文**: `external-call` の照会結果は状態・digest・適合を返し、本文は運びません。業務回答の値を読むのは呼出し側です（試験の remote adapter がその形を示します）。
- **第三者サービス・TLS・流量制御・課金**: 試験はローカル実HTTPのみです。

## 計画の段としての照会（run plan の照会と外部呼出しの結線）

`semantic/supply/supply.tei` は、この操作を段に持つ実行計画 `supply.answers` も宣言する。段の効果が不明なまま前回の実行が終わったとき、`tei run-plan` は同じ冪等キーで供給者へ**実照会**を行い、外部呼出しの既存の語で答えを分ける。

- `lookup-not-found`: そのIDで何も送られていない。段は `ready` になり、再実行してよい。
- `lookup-error`: 照会が答えられなかった（拒否・通信断・終了0でも403等）。段は `blocked` になり、境界の言葉が detail に載る。**終了0や結果JSONの有無を照会成功と読み替えない。**
- `lookup-observed`: 受信者が答えた、というだけ。適用済みかは呼出し元の明示判断（`-lookup-observed-means applied|not-applied`、既定は未決で `blocked`）があるときだけ決まる。

```sh
tei run-plan -workspace examples/remote-supply -run-plan supply.answers \
  -input inquiry_id=Q-1 -run-log run.jsonl \
  -lookup-binding binding.json \
  -lookup-document examples/remote-supply/published/supply-answers.openapi.json \
  -lookup-operation remote_supply.create.supply.inquiry \
  -lookup-key-template 'attempt-{attempt}/{operation}'
```

`binding.json` は呼出し元の選択（起点URL・資格情報の環境変数名・タイムアウト・照会経路）であり、公開文書はそれを運ばない。資格情報の値は環境変数（例の `environment.tei` の `TEI_SUPPLY_CREDENTIAL`）から読む。行動は `tools/reference-remote-supply/plan_lookup_test.go` が実CLI・実HTTPで固定する。
この例の `run.jsonl` には、作用が不明な段 `supply.answer.request` の送出試行 `1` が `unresolvedAttempts` に記録されているものとする。最新が照会だけの試行 `2` でも、上のテンプレートは送出時と同じ `attempt-1/supply.answer.request` を問う。下の `-dry-run` はキーの形を示すだけで、送出も run の記録も作らない。

`{attempt}` は**実際に送出した試行**（run の記録の `unresolvedAttempts`）に置き換わる。直前の試行ではない——照会だけを行って止まった試行は送出していないので、その試行を問うと未発見から「未作用」と読み、送出済みの仕事を再実行してしまう。送出した試行を記録から特定できないときは、照会は行わず段で止まる。

## 再送の同一性は、公開文書が何を宣言しているかで決まる

同一キーの再送は「照会が `lookup-not-found` を記録したときだけ」に限定されているが、その判断は**受信者が呼出し元の冪等ヘッダーを読む**ことに依存する。`tei external-call` の応答は `retry.keyBasis` で、その根拠がどこから来るかを証拠つきで答える。

- `declared-by-contract`: 公開文書の操作が、Binding が使うヘッダーをパラメータとして宣言している。
- `caller-asserted`: 文書はそのヘッダーを宣言していない。**同一性は呼出し元の主張**であり、契約の陳述ではない。
- `contract-names-another-key`: 文書は別名の冪等ヘッダーを宣言している。Binding のヘッダーは受信者が読むと文書化されていない。
- `no-caller-key`: Binding が冪等ヘッダーを名指していない。

この例の公開文書は **ヘッダーを一つも宣言していない** ため、`Idempotency-Key` の扱いは `caller-asserted` になる（サーバは実際に読むが、開示文書はそう述べていない）。`-rerun` はこの4語のうち**矛盾**（`contract-names-another-key`）だけを送信前に拒否し、文書の沈黙は禁止と読まずに呼出し元の判断へ残す。

```sh
tei external-call -document examples/remote-supply/published/supply-answers.openapi.json \
  -binding binding.json -operation remote_supply.create.supply.inquiry \
  -input inquiry_id=Q-1 -input item_code=A-100 -input requested_quantity=3 \
  -idempotency-key attempt-1/supply.answer.request -dry-run
```

行動は `tools/reference-remote-supply/key_basis_cli_test.go` が実CLIで固定する（dry-run は受信0回で `caller-asserted`、文書変種が別名の冪等ヘッダーを宣言すると `RERUN_KEY_NOT_DECLARED_BY_CONTRACT`）。

## 補償は契約から導けない

この公開文書は「何を・どこへ・どの型で送るか」と受理の状態コードを述べるが、**取消・補償の操作は宣言していない**。文書自身も `unresolved` で「成功時の答えは導出していない」と述べている。しかも取込み（`tei external-contract`）は、その文書自身の未解決を運ばない — 取込みの `unresolved` は「取り込めなかった欄」だけを並べるため、**取込みの沈黙は「文書が outcome を述べている」証拠にならない**。

したがって、受理（202）だけを観測した段で「取消できる」と読むことはできない。補償を実行するか・何を戻すかは消費側の業務判断であり、この契約から条件を導かない。この非対称は `tools/reference-remote-supply/compensation_gap_test.go` が、公開文書と取込みの両方を読んで固定する。

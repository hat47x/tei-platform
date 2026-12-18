# 外から使える入口

この文書は、TEIの外にいる開発者が、自分のプログラムや道具からTEIを使うときに**現在公開されている入口は何か**を一度に示します。将来のSDKを約束する文書ではありません。いま何が使えて、何が使えないかを、利用の判断に必要な範囲で書きます。

## 結論

**現時点で、外部のGoプログラムから import して使えるSDKはありません。**

`go.mod` のモジュール名は `tei` で、外部のモジュールから参照する名前になっていません。製品の中核の型は `internal/` の下にあります（`internal/operations`、`internal/plugin`、`internal/semantic`、`internal/workspace` など）。`core/` は `internal/` の外にありますが、これは「外部利用のための公開面」として切り出したものではなく、コアとプラグインのサブプロジェクト化（[ADR-0033](../plan/adr/0033-core-and-plugin-subprojects.md)）の途中の配置です。

公開されている入口は、次の三つです。

| 入口 | 何ができるか | 状態 |
| --- | --- | --- |
| `tei` コマンド | 読み取り専用の操作（`validate`・`model catalog`・`inspect`・`trace` など）と、一部の構築・配備操作 | 動く。`tei commands` で公開している読み取り操作と引数を確認できる |
| MCP の参照アダプタ | MCP のクライアントから、同じ読み取り操作を呼ぶ | 参照実装（[`tools/reference-mcp-readonly-adapter`](../tools/reference-mcp-readonly-adapter/README.md)）。製品採用は未決定 |
| 生成される成果物 | TEIの宣言から作る実行ファイル・Web・プラグインのパッケージ | 一部が動く。TEI共通Hostを必要としない構成を目指す。外部でのビルド・保守の確認範囲は成果物によって異なる |

## `tei` コマンドを外部から使う

端末・CI・生成AIの道具から呼ぶ場合の入口です。JSON を返す操作は、結果の形と `schemaVersion` を持ちます（[CLI JSON出力の契約](../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)）。

```bash
go build -o tei ./cmd/tei
./tei version -json
./tei commands
./tei validate -workspace reference/workspace -json
```

`tei commands` は**すべてのコマンドの一覧ではありません**。既定の `scope` が `selected-read-only-commands` の場合は、読み取りや事前確認に使える入口を選んだ一覧です。同じコマンドのすべての実行モードが読み取り専用とは限りません。全dispatch語は `tei commands -all`（`tei.cli.discovery/v1`）と `tei command-catalog`（`tei.cli.command-catalog/v0`、名前空間・動詞・型付き出力・終了コード表）で読めます。各コマンドの引数は `tei <command> -h`、名前空間ごとの語の一覧は `tei help <namespace>`（例: `tei help plugin`）で確認してください。

`tei -h` と `tei help` は全体のヘルプを標準出力へ出して終了コード0を返します（[#6612](https://github.com/hat47x/tei-platform/issues/6612)）。新しい作業領域を作る場合は `tei init -h` を参照してください。

## 自分のプログラムから使う

**Goのプログラムから `import` する方法は、いま提供されていません。** 次のいずれかを使います。

1. `tei` を子プロセスとして起動し、JSON を受け取る。もっとも安定した経路です。
2. MCP のクライアントから、参照アダプタを経由して呼ぶ。
3. 生成された成果物（実行ファイル・Web・プラグイン）を、自分のアプリケーションに組み込む。

1 の場合、結果の `schemaVersion` を確認し、`ok` と終了コードの両方を見てください。`ok:true` でも警告が残ることがあります。2 は参照実装であり、製品としての採用は決まっていません。3 は、TEI独自の共通Hostを必須としない構成を目指します（[ADR-0043](../plan/adr/0043-target-native-artifacts-without-tei-host.md)）。外部ビルド・保守の確認範囲は次節を参照してください。

## 生成物を外部の案件で使い続ける

TEIの共通Hostなしで実行できること、生成したソースを別の案件で通常の開発環境からビルドできること、TEIを使わずにそのソースを修正・検証できることは、それぞれ別の確認事項です。

正値を判定するGoの規則を生成する例では、TEIのリポジトリ外の新しいモジュールで、標準ライブラリだけを使ったビルド・試験・vetが確認されています（[#5787](https://github.com/hat47x/tei-platform/pull/5787)）。これは生成する規則のパッケージについての結果であり、WebやAPI全体の外部ビルドや保守を保証するものではありません。参照APIに残る内部パッケージへの依存は[#6963](https://github.com/hat47x/tei-platform/issues/6963)で解消を進めています。案件固有の変更を維持した再生成や、TEIを離れた後の修正・再導入についても、利用する成果物ごとに確認する必要があります。

## よくある誤解

- **「`core/` が公開パッケージだ」**: `core/` は `internal/` の外にありますが、外部向けの安定した API として設計されたものではありません。互換性の約束もありません。
- **「`effect: "read-only"` ならどの引数でも書き込まない」**: 一覧が対象とする読取り・事前確認の範囲の説明です。すべての引数の組合せが無書き込みであることや、情報開示・実行の許可は表しません。`writeFlags` はファイルを書き得るフラグを示す任意欄です。欄の省略だけでは無書き込みと判断せず、実行モードと引数も確認してください。例えば `run-plan` は既定でプレビューを返し、`-run-log` を渡しても既存ログを読むだけです。`-execute` ではログを書き得ます。実DBへの反映には別の明示指定と確認が必要です。
- **「MCP アダプタが製品の入口だ」**: 参照実装です。`internal/operations` を CLI と同じ形で呼ぶ薄い層で、第二の解釈や権限モデルを作りません。
- **「生成物を使うにはTEIが必要だ」**: TEIの共通Hostを前提としないことが設計方針です。外部でのビルド・保守の確認範囲は上記のとおりです。

## 将来

外部のGoプログラムから使えるSDKを出すかは、**決まっていません**。決まっているのは、CLI・MCP・HTTP API・Web・Desktopで共通の操作契約を使うという方針（[ADR-0048](../plan/adr/0048-shared-application-api-and-transport-adapters.md)、[#3419](https://github.com/hat47x/tei-platform/issues/3419)）です。SDKはその一つの入口になり得ますが、この文書はその約束をしません。

## 振る舞い仕様（README駆動BDD）

この節は、上の入口の約束を**実行可能な例**で固定する。外部の道具や生成AIは、ここに書いた戻りを `tei` の契約として読んでよい。方法と限界は[README駆動BDD](readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme docs/public-surface.md
```

例は `go run ./cmd/tei` で起動する。この文書が示す `./tei`（ビルド済みバイナリ）と同じ引数で、同じ応答を返す。`go run` は子プロセスの非0終了を終了コード1に写すため、**終了コードの値そのものは固定せず、非0であることだけを固定する**。

`world` の生JSONや `commands` の一覧、`help` のテキストは封筒形式とは別の契約です。`ok: true` でも警告が残る場合があり、終了コードだけから業務上の意味を判断しません。

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| E1 | 封筒形式を宣言するJSON入口は、`schemaVersion` と `ok` を返す。成功だけでなく拒否時の `ok` と終了状態も確認する | 本節「`tei` コマンドを外部から使う」と[CLI JSON出力の契約](../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)。2026-12-15に `version -json` と `validate -workspace reference/workspace -json` で実測。`version -json -x` の拒否は同契約の #6961 と `TestVersionCommandRejectsUnknownArguments` に基づく |
| E2 | `tei commands` は全コマンド一覧ではない。`validate` の必須引数・`effect`・`schemaVersion` と、`view` の必須フラグ・`effect`・ファイルを書き得るフラグ（`writeFlags`）を案内する | 本節「よくある誤解」と[CLI JSON出力の契約](../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)、実測（`scope`・`validate`・`view` の各欄、2026-12-15） |
| E3 | `tei help` は全体のヘルプを標準出力へ出し、終了コード0で終わる | 本節の記述と #6612（2026-12-15実測: 標準出力15行・終了コード0） |
| E4 | 未知のコマンドは受理されず、標準出力へ結果を出さない | 本節「よくある誤解」の裏返しと実測（2026-12-15: 標準出力0行・stderrが未知の名前を名指す） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E1-version-envelope",
  "constraint": "E1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "version", "-json"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.version/v1",
      "ok": true,
      "result": {
        "schemaVersion": "tei.cli.version/v0",
        "effect": "read-only"
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E1-validate-envelope",
  "constraint": "E1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "validate", "-workspace", "reference/workspace", "-json"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.validate/v0",
      "ok": true
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E1-version-refusal-envelope",
  "constraint": "E1",
  "kind": "error",
  "cwd": ".",
  "argv": [
    "go",
    "run",
    "./cmd/tei",
    "version",
    "-json",
    "-x"
  ],
  "timeoutSeconds": 180,
  "expect": {
    "exitNonZero": true,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.version/v1",
      "ok": false,
      "error": {
        "code": "INVALID_ARGUMENT"
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E2-commands-discovery",
  "constraint": "E2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "commands"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.discovery/v0",
      "scope": "selected-read-only-commands"
    },
    "stdoutJSONArrayContains": [
      {
        "path": "commands",
        "match": {
          "name": "validate",
          "effect": "read-only",
          "required": ["exactly one of -workspace or -world"],
          "requiredFlags": ["workspace", "world"],
          "schemaVersion": "tei.cli.validate/v0"
        }
      },
      {
        "path": "commands",
        "match": {
          "name": "view",
          "effect": "read-only",
          "requiredFlags": ["workspace", "application"],
          "writeFlags": ["-operation-log", "-lifecycle-state"]
        }
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E3-help-is-success",
  "constraint": "E3",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "help"],
  "timeoutSeconds": 180,
  "expect": {
    "exitCode": 0,
    "stdoutContains": ["usage: tei ", "Run a command with `-h` to read its own flags"]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "E4-unknown-command-is-not-accepted",
  "constraint": "E4",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "definitely-unknown-command"],
  "timeoutSeconds": 180,
  "expect": {
    "exitNonZero": true,
    "stdoutEmpty": true,
    "stderrContains": ["unknown command", "definitely-unknown-command"]
  }
}
```

## 関連する文書

- [実行できる例](../examples/README.md)：手を動かして確かめる例
- [はじめてTEIを知る方へ](for-readers.md)：TEIが何を目指すか
- [全体構成](architecture.md)：現在の実装の構造
- [プラグインと配布一式](plugins.md)：プラグインを配布する単位として扱う仕組み
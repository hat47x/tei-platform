# AEL宣言と検査

このディレクトリは、TEI自身の構成・依存関係・実装規約・設計制約・検証条件を宣言するAELの入口です。

- 宣言の正本: [`tei.ael.json`](tei.ael.json)
- 宣言形式と検査の説明: [docs/ael.md](../docs/ael.md)
- 採用した検査設計と限界: [plan/design/AEL_TEI_SELF_DEVELOPMENT_ADOPTION_2026-12.md](../plan/design/AEL_TEI_SELF_DEVELOPMENT_ADOPTION_2026-12.md)
- 実装: [`internal/ael`](../internal/ael)、CLI: [`cmd/tei/cli_ael.go`](../cmd/tei/cli_ael.go)

`tei ael check`は宣言とGoソースを読み、`tei ael verify`は宣言したcommand条件を実行します。健康確認はcheckを常時、verifyをCI（`TEI_AEL_VERIFY=1`）で実行します。宣言を変えるときは、意味を固定する試験も同じ変更で直します。このREADMEと`docs/ael.md`は、理由や使い方の説明が変わる場合だけ同じ変更で直します。

## 振る舞い仕様（README駆動BDD）

この節は、AELが「宣言に反する状態を成功として報告しないこと」と「TEI自身の宣言が現在のソースと一致すること」を、実行可能な例と独立Expectedで固定します。方法と限界は[README駆動BDD](../docs/readme-driven-bdd.md)を参照してください。

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| A1 | TEI自身の宣言が、現在のソースと一致したときだけ`status: clean`を返す | 統合済み`origin/main`で実測した`tei ael check -root .`の結果（2026-12-15）。この例は`errors=0`・`warnings=0`・`findings=0`を固定し、パッケージ総数や将来増える構成数を固定しない |
| A2 | 宣言が所有しないパッケージがあるとき、終了コード1と`status: violations`で報告し、成功と読ませない | `AEL_PACKAGE_NOT_IN_COMPONENT`の定義と、`ael/fixtures/undeclared`に置いた独立fixture（所有パッケージ0、未所有パッケージ1） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "A1-repository-clean",
  "constraint": "A1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "ael", "check", "-root", "."],
  "timeoutSeconds": 600,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "kind": "tei.ael.check/v0",
      "status": "clean",
      "summary": {
        "errors": 0,
        "warnings": 0,
        "findings": 0
      },
      "findings": []
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "A2-undeclared-package",
  "constraint": "A2",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "ael", "check", "-root", "ael/fixtures/undeclared", "-declaration", "ael/fixtures/undeclared/declaration.json"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 1,
    "stdoutJSONSubset": {
      "kind": "tei.ael.check/v0",
      "status": "violations",
      "summary": {
        "errors": 1,
        "warnings": 1,
        "findings": 2
      }
    },
    "stdoutJSONArrayContains": [
      {
        "path": "findings",
        "match": {
          "code": "AEL_PACKAGE_NOT_IN_COMPONENT",
          "severity": "error",
          "rule": "components",
          "package": "tei/loose",
          "file": "loose"
        }
      },
      {
        "path": "findings",
        "match": {
          "code": "AEL_COMPONENT_EMPTY",
          "severity": "warning",
          "rule": "components",
          "component": "owned"
        }
      }
    ]
  }
}
```

`domain → reference` の構成単位間の許可は、参照実装を比較対象とする試験に必要です。別の制約 `domain-must-not-import-reference-in-non-test-files` と `domain-must-not-import-examples-in-non-test-files` により、`domain` の非テストGoファイルから `tei/reference` 以下と `tei/examples` 以下へのimportを拒否します。A1はこの制約を適用した実リポジトリで、既存の試験用importを許す側も確認します。

検査は読み取り専用です。A1は「この版・この環境で宣言とソースが一致した」ことだけを述べ、意味受理やOwnerの判断ではありません。Windowsでは`verify`のcommand条件を実行できない場合があるため、このBDDは静的検査（check）だけを対象にしています。

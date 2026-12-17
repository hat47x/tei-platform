# 設計資産をフィーチャ単位へ広げる三つの段階

状態: `tei project-index` の読み取りを、一つの `*.tei.md` から索引付きの作業領域まで並べた例。意味の受理・Build・実行の証明ではない。

## 何を比べるか

同じ規約を、索引を足すだけで段階的に広げられることを確かめる。三つは独立したWorkspaceで、互いにimportしない。

| 段階 | ディレクトリ | 索引 | 期待する `mode` | 初見者が得るもの |
| --- | --- | --- | --- | --- |
| S0 | [`single-file/`](single-file/) | なし | `unindexed` | 管理対象ファイルの件数だけ。索引は任意である |
| S1 | [`one-feature/`](one-feature/) | `semantic/index.tei.md` 一枚 | `indexed` | 一つの単位の目的・最初に読む文書・所有ファイル |
| S2 | [`nested/`](nested/) | 親子三枚 | `indexed` | `design` → `customer` → `sales` の読み順、`sales` から `customer.customer` への宣言・観測参照、`-trace sales` の経路 |

## 実行

リポジトリのルートから:

```sh
go run ./cmd/tei project-index -workspace examples/project-index/single-file
go run ./cmd/tei project-index -workspace examples/project-index/one-feature -format text
go run ./cmd/tei project-index -workspace examples/project-index/nested
go run ./cmd/tei project-index -workspace examples/project-index/nested -format text
go run ./cmd/tei project-index -workspace examples/project-index/nested -trace sales
```

`nested` の `-trace sales -format text` は、`design` から `sales` への階層、`order.tei.md`、`customer.customer` への参照、読み順の3番目を返す。

## 索引を足すときに変わるもの

- `semantic/order.tei.md` は動かさない。`semantic/index.tei.md` を足すと、そのディレクトリの文書が一つの単位として読める。
- 子の索引はディレクトリの親子から物理階層を作る。`parent` を宣言すると、ファイルを動かさずに意味上の親を変えられる。
- `entry` はその単位で最初に読む文書、`requires` は単位または意味IDへの依存を宣言する。
- 索引が無い状態は失敗ではない。`unindexed` のまま `validate` も他の投影も使える。

## 振る舞い仕様（README駆動BDD）

この節は、上の表の三つの段階が**索引の有無だけで変わり、索引の無い状態も失敗ではない**ことを、実行可能な例で固定する。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme examples/project-index/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| I1 | 索引の無い段階（`single-file`）は `result.mode: unindexed` を返し、管理対象1件・所有0件である。失敗ではない | §何を比べるかのS0行と§索引を足すときに変わるものの「索引が無い状態は失敗ではない」（2026-12-15実測） |
| I2 | 索引を一枚足した段階（`one-feature`）は `result.mode: indexed` を返し、管理対象2件・所有2件である | §何を比べるかのS1行（2026-12-15実測） |
| I3 | 親子三枚の段階（`nested`）は読み順 `design` → `customer` → `sales` と、`sales` から `customer.customer` への宣言・観測の一致した参照を返す | §何を比べるかのS2行と§実行の「読み順の3番目」、`semantic/*/index.tei.md`（2026-12-15実測） |
| I4 | 実在しないフィーチャを `-trace` で名指すと、空の地図ではなく `PROJECT_INDEX_FEATURE_UNKNOWN` で拒否する | §実行の約束と実測（2026-12-15: `ok:false`・`error.code PROJECT_INDEX_FEATURE_UNKNOWN`・標準出力はJSON封筒） |
| I5 | 顧客の定義を変更するとき、`-trace customer` は、営業の能力が顧客を入力として読む箇所をファイルと行で示す | [`input customer customer.customer` の宣言](nested/semantic/sales/capability.tei#L5) |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "I1-unindexed-is-not-a-failure",
  "constraint": "I1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "project-index", "-workspace", "examples/project-index/single-file"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.project-index/v0",
      "ok": true,
      "result": {
        "mode": "unindexed",
        "coverage": {"managedFiles": 1, "ownedFiles": 0},
        "workspace": {"name": "project_index_single_file", "formatVersion": 1}
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "I2-one-index-makes-one-unit",
  "constraint": "I2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "project-index", "-workspace", "examples/project-index/one-feature"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "ok": true,
      "result": {
        "mode": "indexed",
        "coverage": {"indexedRoots": ["semantic"], "managedFiles": 2, "ownedFiles": 2, "unowned": []}
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "I3-nested-reading-order-and-reference",
  "constraint": "I3",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "project-index", "-workspace", "examples/project-index/nested"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "mode": "indexed",
        "coverage": {"managedFiles": 6, "ownedFiles": 6, "unowned": []},
        "startHere": [
          {"id": "design", "depth": 0, "file": "semantic/index.tei.md"},
          {"id": "customer", "depth": 1},
          {"id": "sales", "depth": 1, "file": "semantic/sales/index.tei.md"}
        ]
      }
    },
    "stdoutJSONArrayContains": [
      {
        "path": "result.references",
        "match": {"from": "sales", "to": "customer.customer", "kind": "subject", "declared": true, "observed": true}
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "I4-unknown-feature-is-refused",
  "constraint": "I4",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "project-index", "-workspace", "examples/project-index/nested", "-trace", "nope"],
  "timeoutSeconds": 300,
  "expect": {
    "exitNonZero": true,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.cli.project-index/v0",
      "ok": false,
      "error": {"code": "PROJECT_INDEX_FEATURE_UNKNOWN"}
    }
  }
}
```

`I1`・`I2` は**索引の有無だけ**を変えた二つの独立した作業領域を比べる。同じ作業領域を編集して比べるのではないため、片方の結果から他方を導けない。`I3` の `startHere` は配列全体を列挙して**読み順**まで固定する（順序がこの段階の主張だから）。`I4` は「見つからない対象を空の地図で表さない」失敗条件である。

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "I5-customer-impact-source-location",
  "constraint": "I5",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "project-index", "-workspace", "examples/project-index/nested", "-trace", "customer"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {"ok": true},
    "stdoutJSONArrayContains": [
      {
        "path": "result.readers",
        "match": {
          "subject": "customer.customer",
          "feature": "sales",
          "artifactPath": "semantic/sales/capability.tei",
          "role": "usage",
          "hasRange": true,
          "range": {"start": {"line": 5}}
        }
      }
    ]
  }
}
```

`I5` は Source Index が観測した参照の根拠を確かめる。実行時の利用箇所や、再検証すべき例の全件を示すものではない。

## この例で確かめないこと

- 意味の受理、Data/Functionの正しさ、Build、実行、Effect。
- 実案件の規模での性能、索引の自動更新、移動・改名への追随提案。
- Studio／Webの表示。CLIの読み取りだけである。

形式と未決事項は[設計資産のフィーチャ単位モジュール化](../../plan/design/PROJECT_INDEX_AND_FEATURE_MODULES_2026-12.md)、使い方は[設計資産をフィーチャ単位に分ける](../../docs/project-index.md)にある。

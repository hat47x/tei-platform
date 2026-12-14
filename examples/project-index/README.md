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

## この例で確かめないこと

- 意味の受理、Data/Functionの正しさ、Build、実行、Effect。
- 実案件の規模での性能、索引の自動更新、移動・改名への追随提案。
- Studio／Webの表示。CLIの読み取りだけである。

形式と未決事項は[設計資産のフィーチャ単位モジュール化](../../plan/design/PROJECT_INDEX_AND_FEATURE_MODULES_2026-12.md)、使い方は[設計資産をフィーチャ単位に分ける](../../docs/project-index.md)にある。

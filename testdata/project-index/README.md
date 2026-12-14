# フィーチャ索引の固定的な例

このディレクトリは、`tei project-index` の読み取りと、フィーチャ索引の
段階的な導入を固定するための作業領域です。三つは独立した Workspace で、
互いに import しません。

| ディレクトリ | 状態 | 期待する `mode` |
| --- | --- | --- |
| `single-file/` | 索引なし。`semantic/order.tei.md` が一枚だけ。 | `unindexed` |
| `one-feature/` | 索引一枚。そのディレクトリの二文書を所有。 | `indexed` |
| `nested/` | 親子の索引三枚。sales が customer を参照。 | `indexed` |

各 Workspace は `tei.workspace.yaml` と `semantic/` だけを持ちます。
`tei authoring` の言語は `tei.authoring/v1` です。

## 読む順

`nested/` の `tei project-index` は、`startHere` を
`design` → `sales` → `customer` の順で返します（根は `design` 一つ）。
`sales` の `entry` は `order.tei.md`、`requires` は `customer.customer` です。
`customer.customer` は `customer/customer.tei.md` が宣言し、
`sales/capability.tei` の capability が入力を読むため、`references` は
`declared: true, observed: true` になります。この観測は Source Index の
`usage` であり、実行時に依存が満たされたことの証明ではありません。

## この例が示さないこと

- 意味の受理、Build、実行の成功
- 実案件の規模での性能
- 索引の自動更新

例は読取りの固定であり、製品の完成度の証拠ではありません。

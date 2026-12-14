# TEI 構文の参照（宣言の置き場所）

この文書は `internal/syntax/parser.go` の `topLevelDeclarations` から生成しています。手で編集しないでください。
`tei validate` が「この語はここに置けない」と述べるときの配置も、同じ表を読みます。

| 宣言 | 何を宣言するか | 置き場所 | 例 |
| --- | --- | --- | --- |
| `application` | an application | `applications/` | `<application>/application.tei` |
| `application-release` | an application release | `applications/<application>/releases/` | `<application>/releases/<version>.tei` |
| `bundle` | a bundle | `bundles/<bundle>/<version>/` | `<bundle>/<version>/bundle.tei` |
| `calendar` | a semantic calendar | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `capability` | a semantic capability | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `contract` | a contract | `databases/<database>/contracts/` | `<database>/contracts/<id>.tei` |
| `data` | a semantic data declaration | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `database` | a database | `databases/` | `<database>/database.tei` |
| `database-release` | a database release | `databases/<database>/releases/` | `<database>/releases/<version>.tei` |
| `effect-rule` | a semantic effect rule | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `environment` | an environment | `environments/<environment>/` | `<environment>/environment.tei` |
| `migration` | a migration | `databases/<database>/migrations/` | `<database>/migrations/<id>.tei` |
| `migration-provider` | a migration provider | `databases/<database>/migrations/` | `<database>/migrations/<provider>.tei` |
| `namespace` | a semantic namespace | `semantic/` | `<namespace>/namespace.tei` |
| `pattern` | an application pattern | `applications/<application>/patterns/` | `<application>/patterns/<id>.tei` |
| `period` | a semantic period | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `persist` | a persistence mapping | `databases/<database>/persistence/` | `<database>/persistence/<data>.tei` |
| `plugin` | a plugin | `plugins/<plugin>/<version>/` | `<plugin>/<version>/plugin.tei` |
| `query` | a query | `applications/<application>/queries/` | `<application>/queries/<id>.tei` |
| `realize` | a realization | `applications/<application>/realizations/` | `<application>/realizations/<capability>.tei` |
| `run-plan` | a semantic run plan | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `solution-release` | a solution release | `solutions/<solution>/releases/` | `<solution>/releases/<id>.tei` |
| `type` | a semantic type | `semantic/<namespace>/` | `<namespace>/<name>.tei` |
| `validation` | a semantic validation | `semantic/<namespace>/` | `<namespace>/<name>.tei` |

生成: `go run ./tools/reference-syntax-reference -out docs/syntax-reference.md`

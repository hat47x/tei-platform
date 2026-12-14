# 合成（composition）経路の実測

- 対象リポジトリ: `D:\GIT\hat47x\.scratch\wt-p03-base`
- HEAD: `d19cbcde4f1730674cded36de69476eaf9113d56`
- ビルド: `go build -o .tmp-comp-tei.exe ./cmd/tei` → 成功（exit 0）。測定はすべてこのバイナリで実行した。
- SB-1 パッケージ: `plan/evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/tei-memo-store-package.json`
  - `plugin.id=tei.memo.store`, `version=1.0.0`, `runtime.kind=builtin`, `artifact={}`
  - `provides=[{kind:"database-provider", id:"database.memo", databaseProviders:["postgres"]}]`
  - `requires` 宣言は無い（この点が以下の closure/coupling の結果を決めている）。
- 使用ワークスペース: `examples/first-plugin`（workspace 名 `plugin_guide`）、`reference/workspace`（workspace 名 `tei_reference`）

## 実測結果（コマンド別）

| # | コマンド | exit | ok | 主要フィールド |
| --- | --- | --- | --- | --- |
| 1 | `plugin-candidate-set -workspace examples/first-plugin -package <pkg> -capability-kind database-provider -capability-id database.memo` | 0 | true | `result.environment=""`、`requirements[]` 1件（`plugin:"database.memo"`, `major:0`, `capability:"database-provider database.memo"`, `candidates:[tei.memo.store@1.0.0 fingerprint 4dd64a6e…]`, `ambiguous:false`, `missing:false`）、`ambiguousRequirements:[]`、`missingRequirements:[]` |
| 2 | `plugin-dependency-closure -workspace examples/first-plugin -package <pkg>` | 0 | true | `package.verified:true`（`bytesDigest sha256:a9e1d5ec…`, `bytesLength:452`, `findings:[]`, `checked:[]`）、`closure.root:"tei.memo.store"`, `closure.version:"1.0.0"`, `closure.complete:true`, `closure.nodes:[]`, `closure.direct:0`, `closure.transitive:0`, `closure.missing:[]` |
| 3 | `plugin-dependency-closure -workspace examples/first-plugin`（`-package` 無し） | 2 | false | `error.code:"INVALID_ARGUMENT"`, `error.message:"plugin-dependency-closure requires -package"` |
| 4 | `plugin-dependency-coupling -workspace examples/first-plugin -package <pkg>` | 0 | true | `closure` は #2 と同一（`complete:true`, `nodes:[]`, `direct:0`, `transitive:0`）。`coupling.root:"tei.memo.store"`, `coupling.rows:[]`, `unresolvedRows:[]`, `capabilityCount:0`, `directCount:0`, `transitiveCount:0` |
| 5 | `plugin-inventory -workspace reference/workspace -environment development` | 0 | true | `environment:"development"`, `scanState:"complete"`, `settingsVersion:null`, `confirmed:false`, `resolver:{resolved:true}`, `rows` 8件（各 `reasonCodes:["grant-unverified","runtime-unverified"]`, `remediation:["supply-plugin-lock"]`, `impact:"unknown"`, `notModelled:["install","enable","init-failure","invocation","effect"]`）、`totals:{pluginsDeclared:8,pluginsSelected:8,pluginsResolved:8,pluginsWithGaps:8,pluginsTotal:8}` |
| 6 | `plugin-resolve -workspace reference/workspace -environment development` | 0 | true | `environment:"development"`, `plugins` 8件（すべて `1.0.0`）, `capabilities` 12件。`resolver` という鍵は**無い**（`notEstablished` も無い） |
| S1（補助） | `plugin-candidate-set -workspace examples/first-plugin -package <pkg>`（能力フラグ無し） | 0 | true | `requirements:[]`, `ambiguousRequirements:[]`, `missingRequirements:[]`（フラグを付けないと空） |
| S2（補助） | `plugin-inventory -workspace reference/workspace -environment development -plugin-lock reference/workspace/.tei/plugin-lock.json` | 0 | true | 各 row の `reasonCodes:null`, `impact:"resolved"`, `totals.pluginsWithGaps:0`。ただし `confirmed:false` と `settingsVersion:null` は不変。`levels` の `editor.database_workbench` は `unsupported`/`feature-not-provided` のまま |
| S3（補助） | `plugin-candidate-set -workspace reference/workspace -package <pkg> -capability-kind database-provider -capability-id database.absent` | 0 | true | 該当候補なしの実測: `requirements[0]` が `plugin:"database.absent"`, `major:0`, `capability:"database-provider database.absent"`, `candidates:[]`, `ambiguous:false`, `missing:true`、`missingRequirements:["database-provider database.absent"]` |

### #1 の要点（合成の「候補」）

- `requirements[]` の中身は **CLI の `-capability-kind` / `-capability-id` から作られている**（`cmd/tei/cli_plugin_candidate_set.go:33-54`）。`result.environment` は空文字で、環境を参照していない。補助実行 S1 の通り、フラグ無しでは `requirements:[]`。つまり candidate-set は「環境が何を要求しているか」を列挙する入口ではなく、**呼び手が名指した能力1件に対する候補集合**を返す入口である。S3 でも、要求オブジェクトの `plugin` 欄は名指した能力 ID（`database.absent`）・`major` は 0 で作られ、フラグが唯一の出所であることが確認できた。
- SB-1 パッケージは「候補」として加わる側で、その `provides`（`database-provider database.memo` + `databaseProviders:["postgres"]`）が名指した能力に一致したため `candidates[]` に入った。
- `ambiguous:false` / `missing:false`。`ambiguous:true` は「複数の提供元が名乗っており、どれを選ぶか未決」を表すフラグであり、ここでは候補が1件なので立たない。S3 では候補 0 件で `missing:true` と `missingRequirements:["database-provider database.absent"]` を実測した。
- `notEstablished[]` に 9 項目（`environment-selection`, `provider-binding-coverage`, `build-execution`, `publication-or-origin`, `publisher-signature`, `contract-conformance`, `consumer-adoption`, `runtime-authority`, `install-or-enable`）が明示されている。

### #2 / #4 の要点（依存閉包と結合）

- どちらも `-package` を**必須**にする（#3 の拒否がその実測）。`cmd/tei/cli_plugin_dependency_closure.go:14-18` のコメントと実装の通り、**渡したパッケージ自身の宣言済み依存**を、ワークスペースのカタログ（`internal/plugin` の `Catalog{Plugins, Bundles}`）に対して `plugin.ResolveDependencyClosure` で辿る。
- SB-1 の `definition` は `requires` を持たないため、`closure.complete:true` かつ `nodes:[]`・`direct:0`・`transitive:0`・`missing:[]` になる。「依存が全部そろった」ではなく「**依存が1件も宣言されていない**」の意味である。
- coupling は closure の結果を入力に、依存先 ID が引き連れる能力集合を並べる投影（`internal/plugin/dependency_coupling.go:8-40`）。依存 0 件なので `rows:[]`・`capabilityCount:0`・`directCount:0`・`transitiveCount:0`。`notEstablished[]` は closure の 9 項目に `alternative-provider-availability` と `capability-requirement-declaration` を足した 11 項目。

### #5 の要点（inventory の合成ビュー）

- `rows[]` 8件は `reference/workspace` の 8 プラグイン全て。`declared:true` / `envSelected:true` / `resolved:true` が揃う一方、全 row が `reasonCodes:["grant-unverified","runtime-unverified"]` と `remediation:["supply-plugin-lock"]` を持ち、`impact:"unknown"`。
- `levels[]` は**環境の要求と提供の対応**を表す。実測値は4件:
  - `database-instance master_data.dev` → `provider:"oracle"`, `providers:["tei.database.oracle"]`, `status:"provided"`, `requires:1`, `covered:1`
  - `database-instance sales_core.dev` → `provider:"postgres"`, `providers:["tei.database.postgres"]`, `status:"provided"`, `requires:1`, `covered:1`
  - `feature editor.database_workbench` → `status:"unsupported"`, `reasonCodes:["feature-not-provided"]`（どのプラグインも提供していない）
  - `feature editor.sql_analysis` → `providers:["tei.editor.intelligence.sql"]`, `status:"provided"`, `requires:1`, `covered:1`
- `totals`: `pluginsDeclared:8`, `pluginsSelected:8`, `pluginsResolved:8`, `pluginsWithGaps:8`, `pluginsTotal:8`（lock 未指定のため 8件すべてが gap 付き）。
- `roles[]` は能力種別を合成上の役割へ対応づけるが、8件中3件が `role-contract-not-adopted`（`language-plugin`, `operator`, `test-diagnostic`）。`target-generator` は `build-input-axis`（プラグイン行とは別軸）、`ui-studio-extension` は `partial`、`external-integration` は `external-requirement`。`represented` は2件で、`data-provider`（`database-provider`/`contract-query-executor`）と `deployment-runtime`（`deployment-executor`/`observation-provider`/`evidence-provider`/`migration-provider`）。
- `authorityLimits[]` が明示的: 「installation and the enabled setting are not modelled; a row does not mean enabled」「real invocation, current grant and real effect are outside this inventory」「resolved does not mean conformance-observed or owner-accepted」。
- 補助 S2（`-plugin-lock` 指定）では `reasonCodes:null`・`impact:"resolved"`・`pluginsWithGaps:0` に変わるが、`confirmed:false` と `settingsVersion:null` は残る。

### #6 の要点（plugin-resolve の合成ビュー）

- `plugins[]` 8件（`tei.database.observer.reference`, `tei.database.oracle`, `tei.database.postgres`, `tei.editor.intelligence.sql`, `tei.health.reference`, `tei.migration.atlas`, `tei.runtime.reference`, `tei.traffic.reference` 各 `1.0.0`）は、development 環境が選ぶ解決済み集合。`capabilities[]` 12件は各プラグイン→能力（`contract-query-executor`, `database-provider`, `deployment-executor`, `editor-intelligence`, `evidence-provider`, `migration-provider`, `observation-provider`）の対応。
- この応答は **`ok:true` が「Resolver が拒否しなかった」**ことを意味するのみで、`resolver` フィールドも `notEstablished` フィールドも持たない。inventory 側の `resolver:{resolved:true}` が同じ解決を指す。

## 束（bundle）と環境宣言が合成をどう表すか

- 束の実体: `reference/workspace/bundles/tei-reference-providers/1.0.0/bundle.tei`
  ```
  bundle tei.reference.providers v1.0.0 {
      plugin tei.runtime.reference ^1
      plugin tei.traffic.reference ^1
      plugin tei.health.reference ^1
      plugin tei.database.observer.reference ^1
      plugin tei.migration.atlas ^1
      plugin tei.database.postgres ^1
      plugin tei.database.oracle ^1
  }
  ```
  → 束は**プラグイン ID とメジャー版の集合**として合成を宣言する。能力・提供の対応はここには書かず、プラグイン宣言側の `provides` に委ねる。
- 環境の実体: `reference/workspace/environments/development/environment.tei`
  - 束の選択: `bundle tei.reference.providers ^1`（2行目）
  - 束の外の直接選択: `plugin tei.editor.intelligence.sql ^1`（3行目）
  - 合成の結び付け: `database-instance sales_core.dev { provider postgres }` / `master_data.dev { provider oracle }`、`bind order_entry.sales -> sales_core.dev` 等
  - 役割への充当: `deployment-executor … -> migration.atlas` / `-> runtime.reference` / `-> traffic.reference`、`observation-provider … -> runtime.observer` / `database.observer`、`evidence-provider rollout-health -> health.reference`、`grant …`、`lease-policy …`
  - `production`（`reference/workspace/environments/production/environment.tei`）も同じ束を選ぶが `tei.editor.intelligence.sql` の直接選択は無い。
- 解決結果の記録: `reference/workspace/.tei/plugin-lock.json` が environment 毎の解決集合を固定している（development 8件、production 7件）。これは「合成の結果」を保存したものだが、本実測で inventory は既定ではこれを読んでおらず（`confirmed:false`・`settingsVersion:null`・全 row `supply-plugin-lock`）、`-plugin-lock` を明示したときだけ解決済みとして扱った。他の5コマンドがこの lock を既定で読むかは本実測では確かめていない。
- 要求↔提供の突き合わせは environment 宣言の `database-instance`/`feature` と `plugin-inventory` の `levels[]` で観測できる。一方 `plugin-resolve` は「選ばれた集合」を返すが、どの環境要求がどの能力で満たされたかは列挙しない。

## 確認したこと

1. **候補集合**: `plugin-candidate-set` は、呼び手が `-capability-kind/-capability-id` で名指した能力1件について、ワークスペース内の宣言済みプラグインから候補を返す。候補が複数なら `ambiguous:true` と `ambiguousRequirements[]`、無ければ `missing:true` と `missingRequirements[]` になる。本実測（memo.store 1件）ではどちらも false、S3（存在しない能力）では `missing:true` を実測した。パッケージは「候補に加える側」であり、パッケージ自身の `requires` は自動列挙されない（フラグ無し実行 S1 が `requirements:[]`）。
2. **依存閉包**: `plugin-dependency-closure` は `-package` 必須で、そのパッケージの宣言済み依存だけを、ワークスペースの plugins+bundles カタログに対して辿り、`complete`/`nodes`/`direct`/`transitive`/`missing` を一括で返す。memo.store は依存 0 件なので `complete:true`・`nodes:[]`（「依存なし」であって「環境の全要求が充足」ではない）。`-package` 省略は `INVALID_ARGUMENT`（exit 2）。
3. **結合の大きさ**: `plugin-dependency-coupling` は closure の解決結果から、依存 ID が引き連れる能力集合（`rows[].capabilities`）と未解決行（`unresolvedRows`）、`capabilityCount` を返す。依存 0 件なので全 0。`notEstablished` は 11 項目。
4. **環境水準の合成**: `plugin-inventory` は development で 8 プラグイン全てを declared/selected/resolved とし、`levels[]` で `database-instance` 2件を provided（requires 1 / covered 1）、`feature editor.sql_analysis` を provided、`feature editor.database_workbench` を `unsupported`（feature-not-provided）と報告した。`roles[]` で能力種別→役割の対応（`data-provider`, `deployment-runtime` は represented、`language-plugin`/`operator`/`test-diagnostic` は role-contract-not-adopted）を示す。
5. **解決の成否**: `plugin-resolve` は development の解決済み 8 プラグインと能力 12 件を返し、`ok:true`（Resolver 非拒否）だった。
6. **合成の宣言形**: 束は `bundle.tei` に plugin ID ^メジャーを列挙し、環境は `bundle <id> ^1` と直接 `plugin <id> ^1` を併用し、`database-instance`/`bind`/`deployment-executor`/`observation-provider`/`evidence-provider` で能力を名指しの対象へ結び付ける。lock は environment 毎の解決集合を保持する（development 8 / production 7）。
7. **各応答が自ら限界を申告**: candidate-set は 9 項目、closure は 9 項目、coupling は 11 項目の `notEstablished[]` を返し、inventory は `authorityLimits[]` と `notModelled[]`、各 row の `notModelled:["install","enable","init-failure","invocation","effect"]` を返す。

## 確認していないこと

1. **提供元が実際にロード・起動・実行されたこと**。inventory の `notModelled` に `invocation`/`effect` があり、candidate-set/coupling の `notEstablished` に `runtime-authority`/`install-or-enable` がある。`resolved:true` は宣言と解決の水準だけを指す（inventory の `authorityLimits` も「resolved does not mean conformance-observed or owner-accepted」と明記）。
2. **束が実際にビルド/成果物化されたこと**。closure/coupling は既存の SB-1 パッケージを入力に取るだけで、束からパッケージを生成しない。本実測では束のビルドコマンドを実行していない。
3. **環境の選択が権威ある確定であること**。lock 未指定の inventory は `confirmed:false`・`settingsVersion:null`・全 row `grant-unverified`/`runtime-unverified`・`pluginsWithGaps:8` であり、`-plugin-lock` を与えても `confirmed:false` は残った。環境の選択を権威として確定する経路は本測定では確認していない。
4. **環境の要求を自動列挙した合成**。candidate-set の `requirements[]` はフラグ由来であり（`environment:""`）、環境やパッケージの `requires` を自動で列挙しない。closure は「渡したパッケージの依存」のみで、environment 全体の要求閉包は測っていない。
5. **能力要求の充足関係の列挙**。`plugin-resolve` が `ok:true` なのは Resolver が拒否しなかったという事実で、どの宣言済み `requires capability` がどの提供元で満たされたかの一覧は返さない（当該ワークスペースのプラグイン宣言に `requires` 自体が無い）。
6. **複数提供元の曖昧さの実測**。development の `database-provider` は `database.postgres`/`database.oracle` と ID が分かれており、候補は各1件。`ambiguous:true` / `ambiguousRequirements[]` の非空実例は本測定では出していない（実測した candidate-set 3回はいずれも `ambiguous:false`）。missing 側（候補 0 件）は S3 で実測した。
7. **production 環境の合成**。inventory/resolve は development のみ実行。production は `environment.tei` と lock の記述を読んだだけで、コマンドでは測っていない。
8. **権限・grant・lease の合成が実際に許可されていること**。inventory は `grant-unverified` を返し、`permission-missing`/`permission-unknown` の確定は lock 前提とされる。grant の実地確認はしていない。
9. **合成の正しさ・受入**。conformance/consumer-adoption は各 `notEstablished` に含まれ、本測定は合成の「記述と解決」の水準に留まる。

## 再現コマンド

作業ディレクトリ: `D:\GIT\hat47x\.scratch\wt-p03-base`（PowerShell）

```powershell
go build -o .tmp-comp-tei.exe ./cmd/tei

$pkg = 'plan\evidence\PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14\tei-memo-store-package.json'

# 1) 候補集合（exit 0 / ok true）
.\.tmp-comp-tei.exe plugin-candidate-set -workspace examples\first-plugin -package $pkg `
  -capability-kind database-provider -capability-id database.memo

# 2) 依存閉包（exit 0 / ok true, complete:true, nodes:[]）
.\.tmp-comp-tei.exe plugin-dependency-closure -workspace examples\first-plugin -package $pkg

# 3) -package 無しの拒否（exit 2 / INVALID_ARGUMENT）
.\.tmp-comp-tei.exe plugin-dependency-closure -workspace examples\first-plugin

# 4) 結合（exit 0 / ok true, rows:[]）
.\.tmp-comp-tei.exe plugin-dependency-coupling -workspace examples\first-plugin -package $pkg

# 5) inventory（exit 0 / ok true, pluginsWithGaps:8, confirmed:false）
.\.tmp-comp-tei.exe plugin-inventory -workspace reference\workspace -environment development

# 6) resolve（exit 0 / ok true, plugins 8件, capabilities 12件）
.\.tmp-comp-tei.exe plugin-resolve -workspace reference\workspace -environment development

# 補助 S1: 能力フラグ無しの candidate-set（requirements:[]）
.\.tmp-comp-tei.exe plugin-candidate-set -workspace examples\first-plugin -package $pkg

# 補助 S2: lock 付き inventory（pluginsWithGaps:0 / impact resolved, confirmed:false のまま）
.\.tmp-comp-tei.exe plugin-inventory -workspace reference\workspace -environment development `
  -plugin-lock reference\workspace\.tei\plugin-lock.json

# 補助 S3: 存在しない能力を名指す candidate-set（missing:true / missingRequirements[]）
.\.tmp-comp-tei.exe plugin-candidate-set -workspace reference\workspace -package $pkg `
  -capability-kind database-provider -capability-id database.absent
```

参照した宣言ファイル:

- `reference/workspace/bundles/tei-reference-providers/1.0.0/bundle.tei`
- `reference/workspace/environments/development/environment.tei`
- `reference/workspace/environments/production/environment.tei`
- `reference/workspace/.tei/plugin-lock.json`
- `examples/first-plugin/environments/development/environment.tei`（`plugin tei.memo.store ^1` + `database-instance memo_core.dev { provider postgres }`）
- `examples/first-plugin/plugins/tei-memo-store/1.0.0/plugin.tei`
- `examples/first-plugin/tei.workspace.yaml` / `reference/workspace/tei.workspace.yaml`（`sources` に `bundles` を含むのは reference 側）

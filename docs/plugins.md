# プラグインと配布一式

> **構成に関する判断**：[ADR-0032](../plan/adr/0032-composition-kernel-replacement.md)は契約中心の合成を扱います。後続の[ADR-0043](../plan/adr/0043-target-native-artifacts-without-tei-host.md)により、TEI独自の共通Hostの構築は前提から外れました。この文書の固定された`CapabilityKind`、既存のPlugin実行・固定機構、`Host`という実装名は現行実装・参照経路の説明です。
>
> `internal/composition/`の試作を、すべての成果物に必須の本番実行基盤とはみなしません。既存の権限・副作用・結果伝播の検証証拠は、その接続範囲に限って有効です。


TEIでは、プラグインを業務上の意味を表す最小単位とはせず、**機能の実装を配布する単位**として扱います。

## 五つの管理対象と、選択が起きる場所（#951 / #8784 / 2026-12-16）

[#951](https://github.com/hat47x/tei-platform/issues/951) の委任にもとづく設計判断（2026-12-16）で、**`CapabilityKind` は 7 値のまま**とする。Language Plugin・Operator Contract/Provider・Data Provider・Target Generator・横断 Plugin の五対象について、`CapabilityKind` に値を足す案（案A）は採らず、**それぞれの選択が実際に起きる経路を各 Owner のまま正とする案C** を採った。

| 管理対象 | 選択が起きる場所 | Lock への固定 | plugin CLI から読めるか |
| --- | --- | --- | --- |
| Data Provider | `internal/plugin.ResolveEnvironment`（`CapabilityKind` = `database-provider`・`contract-query-executor`） | **載る**（`plugins[]`） | **読める** |
| Target Generator | `internal/targetgen.Resolve`。生成器の実行物ピンは CLI の `cmd/tei/cli_target_shared_lock.go` が Lock の `generationInputs` から照合する | **載る**（`generationInputs[]`） | **読める** |
| Operator | `internal/semantic/validationeval.ResolveImplementations`（`BuiltinImplementations`）。`internal/plugin` を import しない | **載らない** | **inventory が名指す** |
| Language | `internal/workspace.resolveAuthoringLanguages`（`loader.go` が呼ぶ）。`internal/plugin` を import しない | **載らない** | **inventory が名指す** |
| 横断 Plugin | `CapabilityKind` = `editor-intelligence`（UI Kit は別軸・#997） | **載る** | **読める** |

**したがって P0-3 の完了条件は、つぎのとおりに改める。** 「五対象それぞれについて、選択が実際に起きる場所を `plugin-inventory` の台帳が名指し、未採用のものは未採用と示す」。**現在の `TestUnadoptedRolesNameWhereTheChoiceActuallyHappens` が、その検収になっている。** 第二の Resolver・第二の Capability enum は作らない。

`plugin-inventory` の `roles[]` は**選択の経路を名指す**。`language-plugin`・`operator` の note は選択が起きる関数名を示し、`target-generator` は `targetgen.Resolve` と Lock のピン照合を示す。`test-diagnostic` にはプラグイン契約に種別が無い。

### 選択の経路は一本にしないが、重複した述語も作らない

四つの経路を一つの resolver へ統合するわけではない。ただし**同じ問い（この環境はこの plugin を選ぶか）に対する答え方が、経路ごとにばらついてはならない**。環境の plugin 選択は `internal/plugin.Catalog.SelectedRequirements` の一箇所が答える（直接要求と bundle 展開の両方を含む）。`DefinitionsSelectedBy`・`ResolveEnvironment`・adoption・semantic-binding はすべてこの規則を読む。

**この不変条件は試験で守られている**（`TestSelectionExpansionLivesInOnePlace`）。bundle を見ない私有の述語が三箇所（semantic-binding・adoption・building）にあったのを、このサイクルで直した。あとから bundle-blind な述語を足すと、この試験が落ちる。

プラグインの実現方式と最適化を検討するときは、[Target別の実現・最適化要件（2026-11、設計候補）](../plan/design/PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md)を参照します。Contract/Provider選択、物理Artifact、実行時のAuthority、性能測定を別々に確認し、未実装・未実行の提案を現行Runtimeの保証とみなしません。

> **名前空間の設計候補（2026-10-26）**：予約ルートを`tei.*`とし、`tei.std.*`・`tei.experimental.*`・`tei.contrib.*`を区別する案を[設計候補](../plan/design/PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md)に整理しています。これは現行の`std.*`や`tei.migration.*`の実装IDを変更した報告ではありません。既存ID、Lock、Consumerの移行は未実施で、契約・公開権限の正本は引き続き#951・ADR-0032の境界に従います。

## 識別子を分ける

次の三つの識別子は、それぞれ異なるものを表します。

- 業務上の意味を識別する値。例：`sales.order`
- 機能を識別する値。例：`migration.atlas`
- プラグインのパッケージを識別する値。例：`tei.migration.atlas`

環境では、必要な機能とその実装を対応付けます。業務モデルに特定のパッケージ名を埋め込むことはしません。

## プラグインの実装を固定する

環境が要求するプラグインや配布一式について、互換性のあるメジャーバージョンから実装を選びます。プラグインの実装固定情報には、厳密なバージョンと記述情報の照合値を記録します。

開発時と本番環境で、意図せず別の実装が選ばれることを防ぎます。

実装固定情報が定めるのは、実行時に利用するプラグインです。ソースから再構築する際に必要な入力まで、同じ情報にまとめません。

既存の形式2では、プラグインのバージョン、記述情報の照合値、必要に応じて成果物の照合値を固定します。ソースから構築した実行用の実装を採用する場合は、正確な構築計画の照合値を実装固定情報に追加し、構築履歴を追跡できる形式3へ移行します。

構築計画に含まれるソース一式、構築器、依存関係、引数の詳細は`BuildArtifactLock`側に残します。実行時の実装固定情報には`buildPlanFingerprint`と`artifactDigest`を持たせ、選択した実装から使用した構築条件まで追跡できるようにします。複数の論理的なプラグインが同じ物理的な成果物を共有しても、各プラグインの構築計画の照合値は保持します。

形式2との読み取り互換性は維持します。形式3へ移行しただけで、構築履歴のない既存プラグインまで自己構築済みとはみなしません。

## 利用する機能の解決

現在の構成検証では、データベースの接続、移行、配備の実行、状態の観測、検証根拠の取得、SQLの解析などに用いる機能の提供実装を、明示的に選びます。

候補が見つからない場合や、同じ優先度の候補が複数ある場合は、推測で選ばずエラーとします。

検査する範囲は、環境が宣言する結び付け（配備実行・状態観測・検証根拠・データベースインスタンス・移行・機能）ごとに決まります。このうち**環境の機能は、いま `editor.sql_analysis` だけを能力と突き合わせています**。`editor.database_workbench` は既知の機能として受理されますが、対応する能力が無くても診断は出ません。この差は[実行記録](../plan/evidence/FEATURE_SELECTION_CHECK_ASYMMETRY_2026-11-08/README.md)にあります。検査を広げるかどうかは未決です。

## 配布一式

配布一式は、互換性のあるプラグインの要求をまとめるための単位です。配布一式そのものを、意味を扱う中核の新しい概念種別にはしません。

配布一式やプラグインの論理的な識別子を、物理的な成果物、プロセス、Wasmモジュールの単位と一致させる必要はありません。一つの実行先向け成果物に複数のプラグイン実装をまとめたり、一つの成果物を複数の論理的なプラグインから参照したりできる構造を保ちます。

実行先ごとの配布形態では、意味や機能の識別、バージョン、固定された構成、出所を保ちます。そのうえで、未使用実装の除外、対象環境が既に提供するRuntime・ライブラリの利用、成果物の重複排除、静的リンク、Wasmへの統合、必要時の読み込みなどを選べる構造を目指します。

実装をまとめても、プラグイン間の論理的な境界は残ります。診断結果、検証根拠、変更の影響、権限については、最適化後も元のプラグインや機能まで追跡できる必要があります。

## SQL Dialect Plugin

`internal/database/sqlgen` は、データベースごとのSQL方言を共通契約へ移植する参照実装です。

### 利用方法

- `DialectRegistry` から `postgres` / `sqlite` を取得できます。**`mysql` は既定の registry には登録されません** — `internal/database/sqlgen/mysql` に adapter は在りますが、`NewDialectRegistry` が選ぶのは PostgreSQL と SQLite だけで、MySQL を使うには呼出し側が `Register` する必要があります（`SampleMySQLPlugin.Register` がその形を示します）。移行SQLの描画も PostgreSQL 以外を明示的に拒否します（#2561）。**この文は `TestTheDefaultRegistryRegistersExactlyPostgresAndSQLite` が機械で照合します。**
- 各 adapter は `Dialect` インタフェースを満たし、アプリケーションは具象SQLに依存せずに実行計画を組み立てられます。**`Dialect` が要求するのは次の 13 メソッドです**（私は `internal/database/sqlgen/dialect.go` の `type Dialect interface` を読んで数えました）。
  - **`Dialect` 自身の 7 つ**: `PlaceholderStyle`・`Name`・`BeginTransaction`・`IsUniqueViolation`・`IsForeignKeyViolation`・`IsNullViolation`・`IsCheckViolation`。
  - **埋め込まれた `TypeMapper` の 2 つ**: `PhysicalType`・`CanStore`。
  - **埋め込まれた `SQLBuilder` の 4 つ**: `Select`・`Insert`・`Update`・`Delete`。
  **`PlaceholderStyle` / `PhysicalType` / `Select` / `Insert` / `Update` / `Delete` の 6 つだけを実装すると、`Dialect` を満たしません** — **残る 7 つが足りないため、`DialectRegistry.Register` へ渡すコードはコンパイルできません。**

### 拡張方法

1. `internal/database/sqlgen/<dialect>/<dialect>.go` を実装し、`Dialect` インタフェースを満たします。
2. `DialectRegistry.Register(name, dialect)` で追加します。既存APIの変更は不要です。

## ビルドとセルフビルド

プラグインの記述情報をTEIで定義できることと、プラグインの実装そのものをTEIで再構築できることは別です。

現行の`artifact`では、完成した成果物の照合値、署名、出所を記述できます。ただし、それだけでは構築に使ったソース、構築器、依存関係、実行先、引数をリポジトリから再現できません。

プラグインの自己構築では、次の経路を独立した構築契約として扱います。

```text
プラグイン / 実装のソース
  -> 構築に必要な入力
  -> 構築器（Builder）
  -> 構築の検証根拠（Build Evidence）
  -> 成果物
  -> プラグインの実装固定情報（Plugin Lock）
  -> 実行環境（Runtime）
```

実行時に必要な依存関係と、構築時に必要な依存関係も分けます。コンパイラ、生成器、開発用の道具などを`requires plugin`に混ぜ、実行時に不要な依存関係まで残す設計にはしません。

自己構築は三つの段階に分けて評価します。

- SB-1：TEIのソースからプラグインのパッケージを再構築できる
- SB-2：プラグインの実行用成果物を再構築できる
- SB-3：初期構築用の基底実装からTEI自身の構築器を作り、その構築器で再構築して収束を確かめられる

初期構築に使った基底実装を隠しません。その識別情報と信頼の境界を構築の検証根拠に残します。

TEIで実装したプラグインを優先して参照事例にしますが、Go、Rust、JavaScript、WebAssemblyなどによる実装も認めます。言語ごとに別のプラグインモデルを作らず、構築器への接続部品を切り替えて、同じソース・構築・成果物の契約を使います。

構築に成功したこと、成果物を受理済みのプラグインの実装固定情報へ採用できること、実行時に機能を呼び出せることは、それぞれ異なる権限に基づきます。構築の成功を、採用の承認や実行権限が得られたこととみなしません。

### SB-1パッケージ構築の入力の受理契約

プラグインの記述情報には、`provides`、`requires`、`externalRequirements`、`runtime.args`、機能ごとの`actions`・`observations`・`evidence`・`databaseProviders`・`migrationTools`・`features`・`permissions`という、空のときに省略される配列があります。Goの実装では、これらがnilでも空の配列でも、同じ記述情報、同じ照合値、同じパッケージのバイト列になります。

TEIで書いた構築器（`plugin-package-v1.transform.json`）は、入力のJSONに現れる項目の有無と順序をそのまま使って記述情報の照合値を再計算し、構築計画の値と照合します。そのため、次のとおり扱います。

- 受理する入力は、空の配列を省き、Goの`json.Marshal`と同じ項目順で書いたものです。Goの経路は、nil、空の配列、省略のいずれからも同じバイト列を出します。
- `"provides":[]`のように空の配列を明示した入力は、上の十一項目のどれについても、照合値の不一致（`assert-equal failed`）で拒否します。出力は作られません。
- 項目順だけが異なる入力も、同じ理由で拒否します。
- これらの不一致を、構築器が黙って補正することはありません。

空の配列を省く汎用の演算を足して意味を揃える方法は、現時点では採りません。固定されたセルフビルドの実行エンジンは、未知の演算を実行前に拒否します。また、構築器のソースを書き換えると、そのソースの照合値と、過去のSB-3の検証根拠が指す構築器が変わるためです。必要になった場合は、新しいプロファイルまたは実行エンジンの版に束縛した正規化として、旧版の検証を保ったまま導入します。この正規化はまだ実装していません。受理・拒否の対応は、`internal/plugin/transform/plugin_empty_array_input_matrix_test.go`が現状のまま固定しています。

実行できる検証例と、現在確認できている範囲は[プラグインの自己構築の参照事例](../reference/plugin-self-build/README.md)を参照してください。

### コマンドから実行する

上の経路は`tei self-build`で一度だけ実行し、その試行が何を観測したかをJSONで受け取れます。まず`tei self-build -h`で実際の文法を見てください。

```bash
tei self-build \
  -workspace <workspace> \
  -intent-file <宣言.json> \
  -build-catalog <catalog.json> \
  -build-catalog-digest sha256:<catalogのdigest> \
  -build-source-root <宣言のsource参照を解決する根> \
  -child <構築器の実行物> \
  -child-arg '["-plan","<plan.json>"]' \
  -state <隔離state> \
  -output <成果物のパス>
```

計画の導出は二経路あり、**呼び手が名指しした方を一つだけ**使います。resolver childを起動する`-intent-resolver`か、catalogを名指ししてTEI自身が導く`-build-catalog`・`-build-catalog-digest`・`-build-source-root`の3点セットです。両方は指定できません。

**どちらか一方は必須です。** どちらも渡さないと、試行は`ok:false`・終了コード1で終わり、`l2b.unmet`の先頭が`no plan was derived for this attempt`になります（実測）。宣言はあっても、そこから計画を導く手段が無いためです。

`-strong`は、再現の確認を有効にし、**in-process経路（catalog 3点セット）を要求**します。経路が無いと**終了コード2**で拒否し、JSONレポートを出しません（実測）。**設計文書§4.34は「`-strong`は採らない」と記録しており、実装と食い違っています**（[設計](../plan/design/SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md)の同節の追記を参照）。`-strong`を渡さなくても、catalogを名指しすれば二回目のbuildは既定で走ります（§4.30）。

`-expected-plan-fingerprint`を渡すと、導出した計画の`planFingerprint`がその値と一致することを要求できます。**手元に別経路で得た計画があり、その計画でだけ構築したいとき**に使います。

一致しないときは、試行は**終了コード2**で止まり、`error.code`は`SELF_BUILD_PLAN_MISMATCH`、`error.message`は`the plan derived in this process differs from the caller-declared expectation`になります（実測）。**この場合`l2b`の欄は出力されません**——構築の観測まで進んでいないためです。

`-build-catalog`を渡すと、**二回目の構築が既定で行われます**（`-rebuild-check=false`で断れます）。二回の成果物が同じバイト列になったときだけ、その計画がその成果物を生んだという観測が成立します。

出力のうち、この段階の主張を担うのは次の欄です。

| 欄 | 意味 |
| --- | --- |
| `l2b.claimed` | 五つの条件が**すべて**成立したときだけ`true` |
| `l2b.unmet` | 成立しなかった条件を**すべて**列挙する |
| `l2b.boundary` | この主張が**言っていないこと** |

`qualified`は常に`false`です。**構築が成功したこと、受理されたこと、実行権限を得たことは別**であり、`l2b.claimed`が`true`でも受理を意味しません。判断の中身は[自己構築の再入場契約](../plan/design/SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md)を参照してください。

観測したのは`linux/amd64`（native）・`windows/amd64`・`linux/arm64`（qemuによるエミュレーション）です。**`arm64`は実機ではなくエミュレーションであり、`l2b.claimed=true`に到達することを実測しています**（[記録](../plan/evidence/TEI_GO_SELF_BUILD_ARM64_L2B_CHAIN_2026-11-10.md)）。**`darwin`は未観測です**（macOSの実行環境が無い）。

### 固定と棚卸しを、四つのコマンドで読む

**`plugin-lock`・`plugin-inventory`・`plugin-runtime-plan`・`plugin-package-materialize` は、プラグインの「いま何が固定され、何が選ばれ、実行時に何が渡るか」を読取り専用で返します。****どれも適用・切替・実行の権限はしません。**

| コマンド | 何を返すか |
| --- | --- |
| `plugin-lock` | **解決済みの Plugin Lock**（`formatVersion`・`environments[]` の各 `plugins[]` が `id`・`version`・`fingerprint`）。`-environment` で1環境に絞る。**書き込みは `-out` で行い、`<workspace>/.tei/plugin-lock.json` を名指す必要があります**（**私は別パスの `-out` が `must name the Workspace lock .tei/plugin-lock.json` で拒否されることを実測しました**）。**`-out` は `-world`・`-environment`・位置引数と併用できません**（**実測: `-out requires -workspace and does not accept -world, -environment or positional arguments`**）。**`-pin-generator go\|c` は生成器の実行物をピン留めします**（**`-out` を要し、実測では Linux procfs を要するため Windows では `requires Linux procfs` で拒否**）。 |
| `plugin-inventory` | **環境の棚卸し**（`rows[]` の `pluginId`・`version`・`declared`・`envSelected`・`resolved`・`runtimeKind`・`roles`・`capabilities`・`reasonCodes`、`resolver.resolved`、`scanState`）。`-plugin` で1件の詳細、`-diagnose` で理由コードを持つ行だけに絞る。 |
| `plugin-runtime-plan` | **実行時に何が渡るか**の計画。`-environment` と `-plugin-lock`（解決済み Lock の JSON）を要する。 |
| `plugin-package-materialize` | **SB-1パッケージの正規バイト列**（`-build-intent`・`-build-catalog`・`-out`）。`-write false` は検証だけする dry run。**構築の実行でも公開でも実行権限でもない。** |

`standard-bindings` は、プラグインが提供する標準業務部品の項目群・Context・標準機能を、案件ApplicationのSemantic属性へ結ぶ読み取り専用のコマンドです。Workspaceの `standard-components`/`standard-bindings` 宣言を既定で読み、`-components`/`-bindings` のJSONを渡した場合はそちらを使います。`resolved`/`partial`/`unresolved`と診断を返し、`unresolved`のBindingが無く診断0件なら終了コード0、`unresolved`があれば1、入力不備なら2です（`partial`は必須項目とContextが揃っており0側です）。`-form` は注入された標準機能が利用者に求める入力を型付き欄で投影します。欄は入力群の宣言から作るので未結合項目も候補を伴って残り、`type` は案件属性の宣言型、`control` はその型が示す操作で、レンダラは Semantic モデルを知る必要がありません。CRUD の `operation-form` とは別投影です。**プラグインの選択・導入・実行・Effect・意味受理は行いません。** 設計と境界は[標準業務部品の意味的バインディング](../plan/design/PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md)を参照してください。

**Lock は Runtime の解決結果と生成時の pin を同居させます（ADR-0050）。** **私は main で実測しました:**

| 欄 | 形 | 何を固定するか |
| --- | --- | --- |
| `environments[]` | 既存の `plugins[]`（`id`・`version`・`fingerprint`） | 各環境が解決した Runtime の Plugin |
| **`generators[]`** | `id`・`version`・**`sourceDigest`**（`sha256:<hex>`） | **生成時部品の Source バイト列**。`plugin.ResolveLockedGenerator` が、評価するバイト列の digest を照合し、**Runtime Plugin の項目で生成時の pin を満たすことは拒否します** |
| **`generationInputs[]`** | **`kind`**・`id`・`version`・**`digest`**（`sha256:<hex>`） | **生成の入力**。`kind` は **`authoring`（様式）・`target-contract`（ターゲット契約）・`go-target`・`generator-executable`（生成器の実行物）の4種**で、語彙外は `internal/plugin/lock_codegen.go` が拒否します |

**`-pin-generator go|c` が書くのは `generationInputs[]` の `generator-executable` 1件です**（**実装 `cmd/tei/cli_plugin_lock_write.go` を読みました**）:
- **`id`** は `<生成器ID>/<GOOS>/<GOARCH>` の形（`platformGeneratorPinID` が `runtime.GOOS + "/" + runtime.GOARCH` を付ける）
- **生成器ID** は Go が `tei.targetgen/go-application/v0`、C が `tei/target-generator-c`（版はいずれも `1.0.0`）
- **`digest`** は起動中の生成器の実行物イメージの `sha256:<hex>`（Linux procfs から読む）

通常の `tei target -target go|c -workspace …` は既定の共有ロックから対象生成器・OS・CPUに対応する実行物ピンを探し、存在すれば生成前に照合します。照合したピンは発行時の `input-record.json` の `externalInputs` に記録されます。`-generator-lock <path>` は旧C99専用の入口であり、対象の共有ピンとは併用できません。移行は [Getting Started](getting-started.md) の手順に従います。 **併用は引数の検査で拒否されます**（**実装 `cmd/tei/cli_target.go:183-184`**）: **`INVALID_ARGUMENT`: `Workspace generator pin and -generator-lock cannot be used together`・終了コード 2 で、出力の発行物は作られません**。**この拒否は Linux 専用の試験 `TestTargetUsesTheSharedGeneratorExecutablePin`（`cmd/tei/cli_target_shared_lock_test.go:191-201`）が固定しています**（**Linux 以外では procfs を要するため skip**）。**Windows では、この拒否より先に `generator executable verification requires Linux procfs` で止まることを私は実測しました**（**共有 pin のある Workspace に `-generator-lock` を付けて実行**）。**つまり Windows では併用拒否の文言は観測できません。**
**ただし、CLI が書ける生成pinは `generator-executable` の1件だけです。** **私は本番コードを全数検索して確認しました**
（**テストを除く全パッケージで、Lock の生成pinへ代入する箇所は `cmd/tei/cli_plugin_lock_write.go:144` の
`updated.GenerationInputs = pins` の1箇所だけでした**）:

| pin | CLI が書くか | 読む側 |
| --- | --- | --- |
| `generationInputs[]` の `generator-executable` | **`plugin-lock -out -pin-generator go\|c`（Linux のみ）** | Go・C99共通の `cmd/tei/cli_target_shared_lock.go`（旧C99専用入口は `cmd/tei/cli_target_c.go`） |
| `generationInputs[]` の `authoring`・`target-contract`・`go-target` | **書く本番経路がありません**（**代入箇所は上の1つのみ**） | `tools/reference-generator-selection/`（`transform_generator_lock.go`・`transform_target_build.go`） |
| `generators[]`（`sourceDigest`） | **書く本番経路がありません** | `tools/reference-generator-selection/transform_generator_lock.go`（`plugin.ResolveLockedGenerator`） |

ロックを保存・更新する際の `generationInputs[]` の一意キーは `(kind, id, version)` です。[実測記録](https://github.com/hat47x/tei-platform/issues/8454#issuecomment-7643652756) では、異なる版の候補を保持した更新は成功し、同一版の重複は `INVALID_PLUGIN_LOCK` で拒否されています。これは一回の発行で複数版を利用できることを示すものではありません。[2026-12-12の判断](https://github.com/hat47x/tei-platform/issues/8454#issuecomment-7642621312) は一回の発行で同じ `kind`・`id` の複数版を使うことを当面拒否する方針です。現行の実行物照合では、対象生成器・プラットフォームの複数版がロックにある場合も拒否します。その他の生成入力の製品経路は #7155 / #8454 の実装対象です。**私はこの拒否を main で実測しました**（**`reference/workspace` の複製の `<ws>/.tei/plugin-lock.json` に、同じ `generator-executable` ID `tei.targetgen/go-application/v0/windows/amd64` の `1.0.0` と `2.0.0` を置き、`tei target -workspace <複製> -target go -out <出力先>` を実行**）: **`INVALID_PLUGIN_LOCK`: `multiple generator executable versions for tei.targetgen/go-application/v0/windows/amd64`** で止まり、**出力先のディレクトリは作られませんでした**（**拒否は書き込みより前に起きます**）。**対象生成器・OS・CPU に対応する pin が1件だけなら、照合の段まで進みます**（**Windows では `generator executable verification requires Linux procfs` で止まります**）。

**つまり、Lock に `authoring`・`target-contract`・`go-target`・`generators[]` の pin が在る場合、
それらはこの CLI ではなく別の手順（または手書きの固定）が作ったものです。**
**`plugin-lock` を走らせても、これらの pin は生まれません。**
**さらに、これらの pin を読む側もテストからしか呼ばれません**（**`GenerateFromTransformSource` と
`BuildLockedTransformTarget` の非テスト呼び出し元は0件、`LockedTransformGenerator` を組み立てるのも
テスト1箇所だけです**）。**pin 入りの Lock は `transform_generator_lock_test.go` が
`formatVersion 4` と `generators[]`・`generationInputs[]` をインライン JSON で組み立てて作っており、
照合の拒否（`not in the lock`・`digest differs from the lock`・`target-contract input`・
`authoring input`）もその試験が固定しています。**
**そして `plugin-lock -out` の更新は、`formatVersion 4` の Lock なら生成pinと未知の最上位欄を保ったまま再発行します**（**私の実測**）。


**`plugin-inventory` は三つの形を持ちます。私は `reference/workspace` の `development` で実測しました。**
- **既定（`mode` 空）** — `rows[]` が全プラグインを1行ずつ返します（**実測: 8行**）。
- **`-diagnose`（`mode: diagnose`）** — **`reasonCodes` を持つ行だけに絞ります。** **実測: この例の8行は全て `grant-unverified` と `runtime-unverified` を持つため、絞っても8行**です。**絞り込みが効くのは、理由コードを持たない行が混ざったときです。**
- **`-plugin <id>`（`mode: detail`）** — **`rows[]` ではなく `row`（単数）を返し、`remediation`・`impact`・`recheck`・`evidence`・`notModelled` と `documentReadPreflight` を伴います。** **`documentReadPreflight` は `selectionStatus`（実測 `lock-unknown`）・`resolvedVersion`・`lockPinned`・`sourceBinding`（実測 `unbound`）・`disclosure`（実測 `not-checked`）・`readEligibility`（実測 `not-assessed`）で、「この行を読む前なら何が分かるか」を答えます。** **`notModelled` はこの投影が扱わない語（`install`・`enable`・`init-failure`・`optional-dependency`・`retained-data`・`invocation`・`effect`・`settings-version`）を列挙します。**
  **`notModelled` は2箇所に在り、語数が違います。** **私は5つのプラグインで実測し、どちらも毎回同じ語でした。** **結果直下の `notModelled` は8語（固定の天井）**、**`row.notModelled` は5語（`install`・`enable`・`init-failure`・`invocation`・`effect`）**です。 **行の側が3語（`optional-dependency`・`retained-data`・`settings-version`）を落とします。** **私はそのうち2語について、行の外に答えがあることを確かめました** — **`settingsVersion` は結果直下の欄に在り、任意依存は `plugin.ProjectOptionalDependencies` が答えます。** **`retained-data` については、行の外に答えがあることを私は確かめられていません**（**`plugin-plan` も `delete-data`・`convert-data` のときだけ `retained-data` を `notModelled` に足すので、TEI にはこの語を答える投影が無い可能性があります**）。 **つまり行の5語は、行ごとに変わる計算ではなく固定の部分集合です。**
  **`plugin-plan` はまた別の集合を持ちます。** **私は4つの `-action` で実測しました** — **`disable` と `update` は6語**（`effect`・`enable`・`install`・`invocation`・`optional-dependency`・`settings-version`）、**`delete-data` と `convert-data` は7語**（**`retained-data` が加わります**）。 **`plugin-plan` の6語には `init-failure` が無く、`management` の8語には `optional-dependency` が在ります** — **つまり投影ごとに `notModelled` の集合が違い、一つの語彙へ畳めません。** **私は `internal/operations/plugin_plan.go` の `base` を読み、`retained-data` が `PlanActionDeleteData` と `PlanActionConvertData` のときだけ足されることを確かめました。**

**`plugin-lock` と `plugin-inventory` は同じ問いに別の深さで答えます。** **`plugin-lock` は「固定は何か」、`plugin-inventory` は「環境から見て何が宣言され・選ばれ・検証済みか」です。** **`plugin-inventory` の `reasonCodes` は検証が足りなかった理由であり、実行権限の granted ではありません。**


**私は `plugin-runtime-plan` の正常系を実測しました。**`plugin-lock` の出力を`-plugin-lock`へ渡すと、`result`は3つの欄に分かれます。
- **`pluginLockFingerprint`** — 渡した Lock の指紋（私の実測では `c30e5404…`）。
- **`runtimePolicyFingerprint`** — 実行方針の指紋（`6c3e7e92…`）。
- **`plugins[]`** — 固定された各プラグインの `plugin`（`id`・`version`）・`descriptorFingerprint`・`boundary`（`in-process` 等）・`trust`（`host-trusted` 等）・`artifact`。

**この三つは、後の実行が照合する値です。** **`plugin-runtime-plan` は計画を返すだけで、実行の許可も資源の対応付けも行いません**（計画そのものを実行権限の根拠としない、という本文書 §実行時の扱い の原則と同じです）。

`examples/first-plugin` の `build-intent.json` と `build-catalog.json` で、SB-1 の生成と読み戻し検証を試せます。生成した SB-1 は `plugin-candidate-set` の入力に使えます。

**`plugin-runtime-plan` は `plugin-lock` の出力を `-plugin-lock` に受け取ります。** **先に固定を得てから、その固定を渡すのがこの三つの順序です。**

### 固定と現在の宣言の差を読む

`plugin-lock-status` は、以前に発行した Plugin Lock と、現在の宣言が解く選択を読み取り専用で比べます。現在の側は Lock の発行と同じ scoped 解決（`ResolveEnvironmentScoped`）を使うので、比較と発行が同じ宣言を別々に解釈することはありません。

| 差 | 意味 | 私が実測した条件と文言 |
| --- | --- | --- |
| `plugin-version-moved` | Lock が固定した版と、現在の宣言が解く版が違う | 同一 ID の 2 版を宣言し、選択を `^1` から `^2` へ変えた → **`status: stale`**・`lockedVersion: 1.0.0`・`reason: "the current declaration resolves this plugin to another version"` |
| `plugin-not-selected` | Lock が固定したプラグインを、現在の宣言が選ばない | 環境から `plugin tei.editor.intelligence.sql ^1` を外した → **`status: stale`**・`lockedVersion: 1.0.0`・`reason: "the current declaration no longer selects this plugin"`（**修復候補が1件出る**） |
| `plugin-not-locked` | 現在の宣言が選ぶプラグインを、Lock が固定していない | `development` の Lock を `production` で比べた → **`status: stale`**・`reason: "the current declaration selects this plugin and the lock does not pin it"`（**7件並んだ**） |
| `plugin-fingerprint-moved` | 同じ ID・版のプラグイン定義（fingerprint）が変わった | `tei.health.reference` の定義本体を書き換えた → **`status: stale`**・`reason: "the definition behind the same plugin identity changed"` |
| `plugin-artifact-digest-moved` | 同じ ID・版の artifact digest が変わった | `tei.editor.intelligence.sql` の `artifact { digest ... }` を書き換えた → **`status: stale`**・`reason: "the artifact behind the same plugin identity changed"`（**artifact digest を変えると定義の指紋も変わり、`plugin-fingerprint-moved` と2件並ぶ**） |
| `locked-plugin-not-in-catalog` | Lock が固定した同一性が Catalog に無い | `tei.database.postgres` の宣言を 1.0.0 から 2.0.0 へ置き換えた（bundle は `^1` のまま） → **`status: unresolved`**・`lockedVersion: 1.0.0`・`reason: "the locked plugin identity is not in the catalogue"`（**`current-selection-unresolved` と2件並ぶ**） |
| `lock-environment-missing` | Lock に比較対象の環境の項目が無い | `development` の Lock を `production` で比べた → **`status: stale`**・`reason: "the lock has no entry for environment production"` |
| `current-selection-unresolved` | 現在の宣言が選択を解決できない（現在の側が無い） | 上と同じ（bundle が `^1` を要求し 1.0.0 が消えた） → **`status: unresolved`**・`current.resolved: false`・`reason: "no plugin tei.database.postgres compatible with major 1"`（**このとき修復候補は0件**） |

**修正候補は `issue-new-plugin-lock` だけです。** 現在の宣言が解決できるとき、差ごとに「新しい Lock を発行して現在の固定を記録する」候補を返します。解決できないときは、Lock を発行しても現在の固定が存在しないため、差ごとに理由を返します。**`plugin-lock` では既存 Lock を渡す `-plugin-lock` が引数の検査で拒否され**（**実測: `plugin-lock does not accept -plugin-lock`**）、**ライブラリの再発行（`ReissueLock`・`ReissueLockScoped`）は Runtime の固定内容が変わると拒否する**ので、候補は前の Lock を渡さずに発行する経路を指します。

**候補は提案であり、実行ではありません。** この読み取りは Lock を発行せず、ホストが何を導入・有効化・読込したかも観測しません。`status: current` は Lock と現在の選択が一致したことであり、実行許可・ホスト状態・意味の受理ではありません。

**私は main で「一致する」場合の応答を実測しました**（**`reference/workspace` の `development` で `plugin-lock` の出力を `-plugin-lock` に渡し、同じ環境を比べました**）:

**私は `reference/workspace` の複製で3つの状態を実測しました**（**Lock を発行してから、宣言を1箇所ずつ変えて比べる**）:

| 状態 | `comparison.status` | `comparison.current.resolved` | `drifts[]` | `remediation.candidates[]` |
| --- | --- | --- | --- | --- |
| 一致 | `current` | `true` | **`null`** | **0件** |
| 選択を1つ外した | **`stale`** | `true` | **1件**: `{kind: "plugin-not-selected", plugin: "tei.editor.intelligence.sql", lockedVersion: "1.0.0", reason: "the current declaration no longer selects this plugin"}` | **1件**: `{driftKind, plugin, kind: "issue-new-plugin-lock", why, caveats[]}` |
| 定義の版を 1.0.0 → 2.0.0 に変えた | **`unresolved`** | **`false`** | **2件**: `{kind: "current-selection-unresolved", reason: "no plugin tei.database.postgres compatible with major 1"}` と `{kind: "locked-plugin-not-in-catalog", plugin, lockedVersion, reason: "the locked plugin identity is not in the catalogue"}` | **0件** |

**`drifts[]` の各要素は `kind`・`plugin`・`lockedVersion`・`reason` を持ちます**（**`kind` は上の差の語彙**）。
**`remediation.candidates[]` の各要素は `driftKind`・`plugin`・`kind`・`why`・`caveats[]` を持ちます**（**`caveats[]` は「新しい Lock は明示的な構成変更であり、この読み取りは発行も置換もしない」「`plugin-lock -plugin-lock` は再発行であり変わった固定を設計上拒否する」「Lock は構成を記録し、ホストが何をしたかではない」など**）。
**現在の宣言が解決できない（`unresolved`）ときは、修復候補は0件です**（**Lock を発行しても現在の固定が存在しないため**）。
`result` は **`comparison`・`remediation` の2つ**で、**`comparison.status: "current"`・`comparison.drifts: null`**・
**`comparison.locked` は `{formatVersion: 2, environments: 1, plugins: 8}`**・
**`comparison.current` は `{resolved: true, plugins: 8}`** でした。
**`remediation` は `candidates: []`・`notDerived: []`・`unchecked[]`**（**Lock を発行・読込み・ホスト観測しないことを述べる注記つき**）です。
**差が無いとき `drifts` は `null` であり、空配列ではありません。**
**`comparison` と `remediation` はどちらも「候補は提案であり実行ではない」ことを注記で述べています。**

### 配布されたパッケージを受け取る前に確かめる

`plugin-package-verify`は、**手元にある実バイト列が正規のSB-1パッケージか**だけを観測します。受け取ったJSONをMaterializePluginPackageが同じ定義から作るのと同じ正規バイト列か、manifestが宣言する指紋が同梱の定義と一致するか、呼び手が既に持っている期待値と一致するかを、次の順で確かめます。

```bash
tei plugin-package-verify \
  -package <パッケージのパス> \
  -expected-build-plan-fingerprint <依頼時に受け取った値> \
  -expected-definition-fingerprint <依頼時に受け取った値> \
  -expected-artifact-digest sha256:<パッケージのdigest>
```

結果は`verified`・`findings[]`・`checked[]`・`deferred[]`・`notEstablished[]`で返ります。**パッケージ自体が拒否されても終了コードは0**です。バイト列は読めて、その内容を拒否したという観測だからです。`ok:true`と`verified:false`を分けて読み、`findings[].code`（`PACKAGE_*`）で理由を判別します。`expected-*`を渡したのにバイト列が先に拒否された場合、その期待値は`checked[]`ではなく`deferred[]`に載ります。**確かめていない期待値を、確かめたように扱いません。**

`notEstablished[]`は、このコマンドが**言っていないこと**を毎回列挙します。現時点では、構築が実行されたこと、申告Sourceと実Build入力の対応、公開・出所、Publisherの署名の失効状態を除く署名の資格、契約の意味的な適合、Consumerの採用、実行権限、導入・有効化のいずれも含みません。**失効一覧の消費は、`-revocations` で実装されています**（**この旗を受け付けるのは `plugin-package-verify`・`plugin-package-adoption`・`plugin-package-conformance`・`plugin-package-switch`・`plugin-plan-recheck` と `plugin-plan install` の6コマンドです**——**私は6コマンドとも旗を受理することを実測しました**。**うち5コマンドは `loadPluginTrustMaterial` を呼んで実際に一覧を読み、`plugin-plan` は `-action install` のときだけ読みます**（**実装 `cmd/tei/cli_plugin_trust_material.go:56` の呼出し6箇所を確認**））**`plugin-plan` では `-action install` 以外で `-revocations` を渡すと拒否されます**（**実測: `disable`・`update`・`remove` のいずれでも `INVALID_ARGUMENT: trust material belongs to -action install: no other action reads an incoming package to check`**。**同じ呼び出しから旗を外すと `ok=true`**）  **`plugin-plan` では `-trusted-key`・`-trusted-keys` も同じく `-action install` 限定です**（**実測: `disable` で渡すと `-revocations` と同じ `trust material belongs to -action install` の拒否**）。  **そして trust 材料（`-trusted-key`・`-trusted-keys`・`-revocations`）は `-signature` を要求します**（**実測: 有効な SB-1 パッケージに `-trusted-key` だけを付けると `INVALID_ARGUMENT: plugin-package-verify requires -signature when -trusted-key, -trusted-keys or -revocations is given`**。**`-trusted-keys` でも同じ文面で、旗を外した verify は `ok=true`**）（**実測: 失効一覧に載せた署名鍵の署名は `signature.status: "refused"` になり、`verified: true`・終了コード 0 の完了した観測として返ります**。**失効は署名の成立より先に勝つ、という設計（§3）に従います**）。**ただし `revocation` は `signature.notEstablished[]` の天井から外れません**: **`signature.notEstablished` は `-revocations` を渡しても `publisher-key-binding`・`revocation`・`install-or-enable` の3語のままで、`revocationAsked: true` が「問いを立てた」ことだけを記録します**（**実装 `internal/plugin/signature.go` のコメント: 渡された一覧は「世界の現在状態についての主張ではない」**）。**トップの `notEstablished[]`（8語）には `revocation` が元から入っていません。**

  **失効した鍵の現れ方は、3コマンドで違います**（**私は同じ署名済みパッケージと失効一覧で3つとも実測しました**）:

  | コマンド | 失効した鍵を載せた一覧を渡したとき |
  | --- | --- |
  | `plugin-package-verify` | **`verified: true`・`signature.status: "refused"`**（終了コード 0 の完了した観測。パッケージのバイト列自体は検証済み） |
  | `plugin-package-adoption` | **`verification.signature.status: "refused"`**、`verification.signature.findings[0]` が **`code: "SIGNATURE_KEY_REVOKED"`・`message: "the signing key appears in the supplied revocation list, so the signature is unusable regardless of its validity"`**、`revocationAsked: true` |
  | `plugin-plan -action install` | **計画を作りません**: `reasons[0]` が **`code: "incoming-signature-refused"`・`message: "the incoming package's signature was checked and refused; the plan is not built under a refused signature"`**、`additional[]`・`candidates[]`・`optionalFeaturesGained[]`・`restartRequired[]` は空、`confirmationRequired: false`、`snapshot.incoming.trust.signature: "refused"`・`revocationAsked: true` |

  **`plugin-plan` が計画を作らないのは、拒否された署名の下で計画を立てないためです**（**実測: 一覧を渡さない同じ呼び出しでは
  `additional`/`candidates` にパッケージが並び `confirmationRequired: true`**）。 **ただし「誰が失効を承認したか」の承認 record は未実装です**——**registry で `revoked` を宣言した鍵の拒否だけが動き、承認と registry 編集の分離は ADR-0040（ADR-0045 へ統合を提案）で扱います。**`verified:true`は「これらの資格を持つ」という意味ではありません。

依存関係と版の互換は、このコマンドでは解決しません。パッケージの`requires`は宣言として結果に写すだけです。実際に選べるかは`tei plugin-resolve`と`tei plugin-plan`の既存の解決結果で確認してください。**この二つを混ぜないこと**が、配布物の受け取りと実行時選択を別の資格として保つ境界です。

### 配布されたパッケージを、自分の環境へ導入できるか確かめる

バイト列が正規でも、そのパッケージを自分の環境へ導入できるとは限りません。`plugin-package-adoption`は、**そのパッケージをCatalogへ足したら既存のResolverがまだ解決するか**と、**環境がそのパッケージの宣言する権限を既に付与しているか**を、読取り専用で返します。
**私は能力要求を持つパッケージで、この判定の3つの場合を実測しました。** **構築の入力から `requires capability` を宣言するプラグインのパッケージを作り、`reference/workspace` とその複製に対して走らせました。**

| 場合 | `adoption.adoptable` | `adoption.blockers[].code` |
| --- | --- | --- |
| 環境がそのプラグインを**選んでいない** | **`false`** | `ADOPTION_ENVIRONMENT_DOES_NOT_SELECT`（**能力の充足以前に、環境が選んでいないため**） |
| 環境が選び、能力を**別のプラグインが提供している** | **`true`** | なし |
| 環境が選び、能力を**誰も提供していない** | **`false`** | `ADOPTION_DEPENDENCY_UNRESOLVED`（2件：能力の不足と、要求元を名指すもの） |

**つまり導入判断は、環境が選んだプラグインの能力要求を同じ規則で解きます。** **そして「環境が選んでいない」は、能力の充足より手前の理由として先に出ます** （**私は「能力を別のプラグインが提供していても、環境がそのプラグインを選ばなければ`adoptable` は `false`」を実測しました**）。

**この3つの場合の一時ディレクトリは削除しました。** **`reference/workspace` は変更していません**（**複製の環境宣言に1行足して対照を作りました**）。
**そして私は `optional` の有無だけを変えて、同じ能力（誰も提供しない）を要求するパッケージを環境が選ぶ場合を実測しました。**

| 宣言 | `adoption.adoptable` | `blockers[]` |
| --- | --- | --- |
| `requires capability optional editor-intelligence editor.absent` | **`true`** | **なし** |
| `requires capability editor-intelligence editor.absent` | **`false`** | **`ADOPTION_DEPENDENCY_UNRESOLVED` が2件** |

**`optional` の意味は導入判断にも伝わります。** **満たされない `optional` は`adoptable` を false にしません。**

**そして `blockers[]` の件数は、Resolver が返す診断の件数です。** **私は `internal/plugin/adoption.go` の `for _, diagnostic := range ResolveDiagnostics(resolveErr)` を読みました** — **診断1件につき blocker 1件を積みます。** **つまり2件出たのは、Resolver が2つの診断を返したためであり、導入判断が件数を増やしたのではありません。**



```bash
tei plugin-package-adoption \
  -package <パッケージのパス> \
  -workspace <作業領域> \
  -environment development
```

結果は`verification`と`adoption`の**別々の欄**で返ります。`verification`は上の`plugin-package-verify`と同じバイト列の観測、`adoption`は導入可否の判定です。**二つを一つの真偽値へまとめません。** バイト列が正規で`verified:true`でも、`adoption.adoptable`が`false`になることはあります。

`adoption.blockers[]`は次の`ADOPTION_*`の閉じた値で理由を返します。

| コード | 意味 |
| --- | --- |
| `ADOPTION_PACKAGE_REFUSED` | バイト列が検証を通らなかったので、その定義から何も導かない |
| `ADOPTION_PACKAGE_ALREADY_DECLARED` | 同じID・版が既にCatalogにある。どちらを採るかはこの検査が決めない |
| `ADOPTION_ENVIRONMENT_DOES_NOT_SELECT` | 環境がそのIDを選んでいない。パッケージを足しても何も変わらない |
| `ADOPTION_MAJOR_INCOMPATIBLE` | 環境が要求するメジャーとパッケージの版が合わない |
| `ADOPTION_DEPENDENCY_UNRESOLVED` | 依存の候補が見つからない |
| `ADOPTION_DEPENDENCY_CYCLE` | 依存が循環している |
| `ADOPTION_TRANSITIVE_INCOMPATIBLE` | 推移的な依存が、既に確定した別のメジャーと衝突する |
| `ADOPTION_REQUIREMENT_INVALID` | 依存宣言そのものが不正 |
| `ADOPTION_PERMISSION_NOT_GRANTED` | 宣言した権限を環境が付与していない |
| `ADOPTION_RUNTIME_UNSUPPORTED` | 宣言した実行方式をこのHostが扱わない |

Resolverが返した拒否は`blockers[].resolverCode`に**そのまま**並べます。導入可否の語彙と解決の語彙を混ぜず、どちらも書き換えません。

`adoption.notChecked[]`は、このコマンドが**調べていない**範囲を毎回列挙します。現時点では`provider-binding-coverage`（Database Instance・Feature・Executor・Providerの結び付け）と`workspace-declaration`を含みます。**前者はWorkspace検証の規則であり、ここで再導出すると第二の規則エンジンになるため、意図的に評価しません。** 実際にプラグインをWorkspaceへ宣言し、`tei validate`で確認してください。

`adoption.notEstablished[]`は、`build-execution`・`publication-or-origin`・`publisher-signature`・`contract-conformance`・`consumer-adoption`・`runtime-authority`・`install-or-enable`を毎回挙げます。`adoptable:true`は「導入できる見込みがある」であり、**導入した・有効化した・実行を許可した、のいずれでもありません。**

## 実行時の扱い

別プロセスで動作するプラグインには、実装固定情報だけでなく、実行許可、資源の対応付け、隔離環境の設定、資源の利用権、実行管理者の所有権と世代確認などの境界も適用します。

別プロセスでの実行は実現方式の一つであり、プラグイン化しただけでプロセス分離が必要になるわけではありません。ブラウザなどプロセス実行ができない環境では、組込み・リンク済み実装、ブラウザ対応のWebAssembly、JavaScriptによる実行環境との連携など、その実行先で利用できる方式を選べる必要があります。実行先が必要とする機能を満たせない場合は、別方式へ暗黙に切り替えて意味を変えません。構築や準拠性確認の段階で、未解決または非対応として扱います。

汎用的な機能契約をアプリケーションの実行基盤で使う場合も、実装の選択機構そのものには実行権限を与えません。参照事例では、汎用的な提供実装を既存の環境計画にある機能へ明示的に対応付け、実際の呼出しは本番用実行基盤の登録機構へ戻します。この構成によって、汎用的な呼出しから実行許可、資源の利用権、成果物の検証、隔離環境などの既存の境界を迂回できないことを検証しています。

この接続は移行用の参照事例であり、本番環境の`CapabilityKind`を置き換えたものではありません。また、本番の実行基盤が返す呼出しの来歴を、汎用的な呼出しの共通の検証根拠として渡す仕組みは未確定です。

汎用的な機能の呼出しを実際の通信手段へ載せる際も、プロセス間の通信規約をすべての実装に共通するバイナリ規約とはしません。課題`ISSUE-000086`の参照事例では、既存のプロセス起動機構と、合成したローカルのHTTP通信という二つの方式を用います。どちらでも、契約、提供実装、実行先、データ形式の識別を通信手段から独立して保てるか確認しています。

通信機構が要求内の識別情報をそのまま権限の根拠としないよう、両方式とも上流の`TransportDispatchPlan`と送信時の識別情報を照合します。一致しない場合は、プロセス起動やHTTP送信の前に停止します。受領記録には計画の照合値を残します。ただし、計画そのものを機能の準拠性や実行権限の根拠とはしません。

現行のプロセス間の要求・応答では、最上位の識別情報として従来の`CapabilityKind`と`CapabilityID`を前提としています。HTTPによる参照事例にも本番用実行基盤の権限はありません。上流で機能を選択し、実行権限を確認してから計画を導出する一連の処理も、まだ実証していません。そのため、汎用的な機能を本番の通信機構へ統合できたとはみなしません。

詳しくは[安全性と信頼の境界](security.md)を参照してください。


### 版を切り替える前に、何が変わるか確かめる

新しい版のパッケージを手に入れても、切り替えてよいかは別の問いです。`plugin-package-switch`は、**現在のパッケージから対象のパッケージへ環境を移したら何が変わるか**を、読取り専用で返します。両方のバイト列を検証したうえで、対象側を既存の導入可否検査へ通し、宣言の差分を並べます。

```bash
tei plugin-package-switch \
  -current <現在のパッケージ> \
  -target <対象のパッケージ> \
  -workspace <作業領域> \
  -environment development
```

結果は`current`・`target`（各バイト列の観測）・`targetAdoption`（導入可否）・`switch`（差分）の**別々の欄**です。`switch.switchable`は差分の判定であり、切替を実行した意味ではありません。

**同じバイト列のときにどうなるかを、私は実測しました**（**`examples/first-plugin` の同じパッケージを
`-current` と `-target` の両方に渡し、`reference/workspace` の `development` で実行**）:
**`scanState: "complete"`・`switch.switchable: false`**・
**`switch.findings[0]` が `code: "SWITCH_SAME_BYTES"`・`blocking: true`・
`message: "the two packages are the same bytes; there is nothing to switch to"`**・
**`switch.capabilitiesLost: []`・`switch.permissionsAdded: []`**・
**`switch.rollback.declarationReversible: true`・`capabilitiesLostOnRollback: null`**・
**`rollback.notChecked[]` に `data-written-by-the-target` などが残る**です。
**`current` と `target` は同じ `bytesDigest`（`sha256:a9e1d5ec…`）を返します。**

`switch.findings[]`は`SWITCH_*`の閉じた12値で事実を返します。`blocking`が`true`のものは切替を止める事実、`false`のものは記録すべき事実です。

| コード | 意味 | 止めるか |
| --- | --- | --- |
| `SWITCH_CURRENT_REFUSED` | 現在のパッケージが検証を通らない。比較の基準が不明 | はい |
| `SWITCH_TARGET_REFUSED` | 対象のパッケージが検証を通らない。信頼できる切替先が無い | はい |
| `SWITCH_SAME_BYTES` | 二つのパッケージが同じバイト列。切り替える先が無い | はい |
| `SWITCH_IDENTITY_CHANGED` | 別のプラグインを指している。版の切替ではない | はい |
| `SWITCH_TARGET_NOT_ADOPTABLE` | 対象をこの環境へ導入できない（理由は`targetAdoption.blockers[]`） | はい |
| `SWITCH_CAPABILITY_LOST` | 現在版が提供し、対象版が提供しない機能がある | はい |
| `SWITCH_PERMISSION_ADDED` | 対象版が新たに要求する権限がある | いいえ |
| `SWITCH_DEPENDENCY_CHANGED` | 実行時の依存宣言が変わる | いいえ |
| `SWITCH_PROVIDER_CHANGED` | 機能の提供元の宣言が変わる | いいえ |
| `SWITCH_RESTART_REQUIRED` | 組み込み実装はHost再起動まで有効にならない | いいえ |
| `SWITCH_REGENERATION_REQUIRED` | 構築入力が動いたので再生成も要る | いいえ |
| `SWITCH_DOWNGRADE` | 対象が現在版より前の版である | いいえ |

`switch.rollback`は、**現在版へ戻すときに何が残るか**を分けて返します。`declarationReversible`は宣言の水準で戻せることだけを言います。`capabilitiesLostOnRollback[]`は対象版が追加する機能であり、戻すと失われます。`rollback.notChecked[]`は、対象版が書き込んだデータ、適用した移行、起こした外部作用であり、**この投影からは観測できないため判定しません**。

**切替は、切替の前後で進行中の処理がどちらの版で完了するかを決めません**（#6075）。適用済みの移行を戻せるかも決めません（#6076）。どちらも`switch.notEstablished[]`に載ります。`switchable:true`は「宣言と解決の水準で切替を妨げる事実が見つからなかった」であり、切替を実行した・再起動した・戻せる、のいずれでもありません。

**切替の入口も、対象（`-target`）の署名・鍵台帳・失効の材料を受けます**（`-signature`／`-trusted-key`／`-trusted-keys`／`-revocations`）。材料を渡すと、対象の信頼の事実が **`switch.targetTrust`** に載ります（`signature`＝`not-asked`／`verified`／`refused`、`publisher`、`publicKeyFingerprint`、`keyBinding`、`revocationAsked`）。**`switchable` は材料で動きません**——切替の問いは「何が変わるか」であり、「対象を信頼できるか」ではありません。**拒否された署名でも切替の事実（喪失・追加・再起動）は返り続け、止めるかどうかは呼び手が `targetTrust.signature` を読んで決めます**。止める資格は導入の入口（`plugin-plan -action install` は拒否する）が持っています。


### 採用する前に、何が宣言されているかを探す

外部作者のプラグインを含め、どのプラグインが何を宣言しているかを探す入口が`plugin-catalog-search`です。**探すのは宣言であり、その環境で選ばれるかではありません。** 選択は`plugin-resolve`、変更計画は`plugin-plan`の責務のままです。
  **この対比を、#7988 のインフラ構成の例で実測しました**（**2026-12-10、main**）:

  | 環境 | `plugin-resolve` | `plugin-catalog-search` |
  | --- | --- | --- |
  | `minimal`（**bundle を選ばない**） | **`ok: true`・`plugins: []`**（何も解決しない） | **`totalMatched=3`**（宣言は3件見つかる） |
  | `development`（bundle を選ぶ） | 3件を解決 | **`totalMatched=3`**（同じ） |

  **search の `notEstablished[]` には `environment-selection` と `dependency-resolution` が載り、
  「選択と解決を答えない」ことを機械的に明示します。**
  **つまり選ばれていないプラグインでも、宣言は探せます。**

```bash
tei plugin-catalog-search -workspace <作業領域>
tei plugin-catalog-search -workspace <作業領域> -capability-kind database-provider
tei plugin-catalog-search -workspace <作業領域> -database-provider postgres -runtime builtin
tei plugin-catalog-search -workspace <作業領域> -requires-plugin tei.database.postgres
tei plugin-catalog-search -workspace <作業領域> -term executor -catalog-limit 5
```

選べる条件は次のとおりです。指定した条件はすべて同時に満たすものだけが返ります（和集合ではありません）。

| 条件 | 意味 |
| --- | --- |
| `-plugin` | プラグインIDの完全一致 |
| `-version` | 版の完全一致 |
| `-capability-kind` / `-capability-id` | その機能種別／IDを宣言している |
| `-plugin-feature` | その環境機能を宣言している |
| `-database-provider` | そのDB提供元を宣言している |
| `-permission-kind` | その種別の権限を宣言している |
| `-runtime` | その実行方式を宣言している |
| `-requires-plugin` | そのIDへの依存を宣言している |
| `-term` | プラグインIDと機能IDに対する大文字小文字を区別しない部分一致 |
| `-catalog-limit` | 返す件数の上限 |

`matches[]`の各行は`id`・`version`・`runtime`・`artifactBound`・`capabilities[]`・`requires[]`・`external[]`・`permissions[]`・`providesFeatures[]`・`providesDatabaseProviders[]`を持ちます。**宣言を平坦化したもので、受理や選択ではありません。**

`catalog-limit`で切った場合も、`totalMatched`は切る前の一致件数を保ち、`omitted`が返さなかった件数を示します。**頁を全体と読み違えないようにするためです。** 一致0件は成功応答であり、失敗ではありません。Workspaceが動かなかっただけです。

`notEstablished[]`は、この検索が言っていないこと（環境選択・依存解決・提供元の被覆・構築・公開・署名・適合・採用・実行権限・導入）を毎回列挙します。


## 外部で作ったプラグインを渡す・受け取る

TEIの外でプラグインを作る作者と、それを受け取る利用者の手順を、**同じ五つの入口**で揃えます。どれも読取り専用で、結果は許可ではありません。

### 作者側：渡す前に自分で確かめる

1. **宣言を書く。** `plugin <id> v<major>.<minor>.<patch> { ... }` に`runtime`・`provides`・`requires plugin <id> ^<major>`を書きます。**`requires capability <kind> <id>`（と`requires capability optional <kind> <id>`）も書けます** — **ID を名指す代わりに「必要な能力」を名指し、どの実装が満たすかは Resolver が決めます**（下の「能力による依存」と「任意依存」）。IDは`tei.contrib.*`など、自分が所有すると宣言できる範囲にします。
2. **`tei validate -workspace <自分の作業領域>`を通す。** 宣言の誤りはここで出ます。
3. **パッケージを作る。** SB-1の構築経路（`tei self-build`）で作った成果物、または同じ正規形で作ったシリアライズが対象です。
4. **`tei plugin-package-verify -package <自分のパッケージ>`で読み直す。** `verified:true`でも、`notEstablished[]`に並ぶ「構築の実行」「Source対応」「公開・署名」「契約の意味適合」「実行権限」「導入」は**まだ確かめていません**。作者が保証できるのは、渡すバイト列が正規形であることだけです。
5. **`-expected-*`を添えて渡す。** 受け取る側が同じ期待値で照合できるよう、BuildPlan指紋・定義指紋・バイトのdigestを添えます。
6. **自分の鍵で署名する。** `tei plugin-package-sign` が、正規のSB-1バイト列にだけ sidecar を作ります。渡す前に、`plugin-package-verify -signature` で自分の側でも読み直せます。

```bash
# 作者の ed25519 鍵（32バイトseed か 64バイト秘密鍵の hex）で sidecar を作る
tei plugin-package-sign \
  -package <自分のパッケージ> -publisher <自分のPublisher名> \
  -key <秘密鍵のファイル> -out <sidecarの書き先>
```

- **正規形でないバイト列には署名しません**（署名は正確なバイト列に対するものであり、どの検証も通らないパッケージに保証を添えると利用者を誤らせます）。拒否は `INVALID_ARGUMENT` で、検証の拒否コードを名指します
- **秘密鍵は決して出力されません。** 応答が返すのは公開鍵の**指紋**だけです。`-key` は**ファイルのパス**であり、内容は読み取るだけで、引数やログに残しません
- **既存の sidecar は置き換えません。** 利用者が既に握っている写しを黙って替えると、その記録が指す中身が変わります（`INPUT_LOAD_FAILED`「refusing to write … (remove it first to replace it)」）
- `-signed-at`（RFC3339）は任意で、省略時は現在UTCです。**記録であり、検査ではありません**——どの検査でも時刻は比較されません
- **鍵の生成と保管はこの入口の仕事ではありません。** 運用で用意した鍵を渡します

**私は main で実測しました**: 署名 → `plugin-package-verify -signature` が `verified` と `publisher` を返し、同じ sidecar に `-trusted-keys`（作者の鍵を台帳に載せたもの）を付けると `keyBinding.status:"bound"` になりました。正規形でないパッケージは `INVALID_ARGUMENT` で sidecar を作らず、長さの違う鍵は「a 32-byte seed or a 64-byte private key is expected」で拒否され、既存の `-out` は `INPUT_LOAD_FAILED` で置き換えませんでした。

### 利用者側：受け取ってから導入するまで

1. **`tei plugin-package-verify`** で、受け取ったバイト列が正規形か、宣言する指紋が同梱定義と合うか、作者の期待値と合うかを確かめます。拒否は終了コード0の`ok:true`＋`verified:false`で返るので、`findings[].code`を読みます。
2. **`tei plugin-package-adoption -environment <自分の環境>`** で、その環境へ足したときに既存のResolverがまだ解決するか、権限が既に付与されているかを見ます。`ADOPTION_*`が止める理由です。**`notChecked[]`の`provider-binding-coverage`は`tei validate`の責務**なので、実際にWorkspaceへ宣言して確認します。
3. **`tei plugin-package-switch`** で、いま使っている版から切り替えると何が変わるかを見ます。機能の喪失は止める理由、権限の追加・依存の変化・再起動・再生成は記録する理由です。`rollback`は戻したときに何が残るかを示します。
4. **`tei validate`** で、宣言したうえでWorkspace全体の整合を確かめます。ここで初めて提供元の被覆が判定されます。
5. **`tei plugin-plan -action update`** で、変更計画を得ます。**計画は適用ではありません。** 適用は別の適格操作です。

### 五つが言わないこと

五つの入口は、どれも**実行権限を発行しません**。失効一覧（revocation list）の読みと署名検査への消費は実装されています。署名の検証の残り、実Build入力との対応、公開・readback、契約の意味的な適合、Consumerの採用、実行権限、導入・有効化は、それぞれ別のOwner（#2589・#1104・#1105・#2604・#951・#2044 S2〜S5）に属します。**`verified:true`・`adoptable:true`・`switchable:true`は、これらの資格の代わりになりません。**

### 信頼の材料を、検査だけでなく決定の入口にも渡す（2026-12-11）

`-signature`／`-trusted-key`／`-trusted-keys`／`-revocations` は、`plugin-package-verify` だけでなく **`plugin-package-adoption` と `plugin-plan -action install`** でも使えます。同じバイト列について同じ問いを、同じ読みで答えるためです。

```bash
# 導入してよいかを、署名・台帳・失効の材料と一緒に問う
tei plugin-package-adoption -package <パッケージ> -workspace <作業領域> \
  -environment development -signature <sidecar> \
  -trusted-keys <台帳JSON> -revocations <失効一覧JSON>

# 導入計画を、同じ材料の下で作る
tei plugin-plan -workspace <作業領域> -environment development \
  -action install -package <パッケージ> -signature <sidecar> \
  -trusted-keys <台帳JSON> -revocations <失効一覧JSON>
```

- **問われて拒否された署名の下では、計画を作りません。** 失効した鍵のパッケージはバイト列としては正しいので、拒否理由は `reasons[]` の `incoming-signature-refused` として名指されます。**署名を供給しなければ計画はこれまでどおり作られ、`publisher-signature` は `notEstablished[]` に残ります**——問いを省いたことは、通ったことにも拒否されたことにもなりません。
- 計画の `snapshot.incoming.trust` に、**問いの記録**（`signature` = `not-asked`／`verified`／`refused`、`revocationAsked`）と**答え**（`publisher`・`publicKeyFingerprint`・`keyBinding`）が載ります。問われていない束縛の欄は現れません。**これは適用側が再照合するための事実であり、導入の許可ではありません。**
- 導入判断（adoption）では、材料は `verification` の半分にだけ届きます。**`adoption` の答えと天井は変わりません**——「誰が署名したか」と「この環境で解決するか」は別の問いです。
- **信頼の証拠は Lock に載りません。** 信頼は呼び手に相対的で、Lockは共有されるからです（[設計 §5](../plan/design/PLUGIN_TRUST_INTO_DECISION_2026-12-11.md)）。

入口の分担と語彙の境界は[プラグイン管理の共通契約 §11](../plan/design/PLUGIN_MANAGEMENT_CONTRACT_2026-11.md)に定めています。

### 自分の信頼集合と失効一覧を、正準文書として作る（2026-12-14）

`-trusted-keys`／`-revocations` に渡す文書は**正準形**（コンパクトJSON＋末尾1改行）であることが要求されます。**人がエディタで書いた整形式JSONは拒否されます**——同じ中身でも形が違えば使えない、というのが正準性の規約です（私は main で実測しました: 同じ1組を整形式で渡すと `TRUST_DIRECTORY_NOT_CANONICAL`、正準形で渡すと `keyBinding.status:"bound"`）。

そのため、**道具が正準形を作ります**。

```bash
# 鍵台帳: 既存の正準台帳（-from は任意）に、Publisher と鍵の組を足す
tei plugin-trust-directory \
  -entry publisher.example=<64桁のhex公開鍵> \
  -out <台帳JSONの書き先>
# 既にある台帳を育てる
tei plugin-trust-directory -from <既存の台帳> -entry <組> -out <新しい台帳>

# 失効一覧: 既存の正準一覧（-from は任意）に、失効した鍵を足す
tei plugin-revocation-list -revoked-key <64桁のhex公開鍵> -out <一覧JSONの書き先>
tei plugin-revocation-list -revoked-key publisher.example=<hex公開鍵> -out <一覧>
```

- **書く前に、製品の読みで受理されることを確かめます。** 製品の読みが拒否する文書を製品が作りません
- **既にある組・鍵は拒否されます。** 黙って重複を解消すると、呼び手が「一つ足した」のか「二つ足した」のか読めなくなります
- **既存のファイルは置き換えません。** 台帳・一覧は利用者が他の入口へ渡す配布物であり、黙って替えると、その写しを根拠にした記録が指す中身が変わります
- `-added-at`／`-revoked-at`（RFC3339）は任意で、省略時は現在UTCです。**記録であり、検査ではありません**
- **道具は信頼を決めません。** 記録するのは呼び手の主張であり、`notEstablished[]` に `publisher-key-binding`・`revocation`／`revocation-freshness`・`trust-directory`・`install-or-enable` が並びます

**私は main で実測しました**: 道具が作った台帳を `-trusted-keys` に渡すと `bound`、道具が作った失効一覧を `-revocations` に渡すと `signature.status:"refused"` になりました——**作った文書がそのまま下流で効きます**。


### 段を一度に確かめる（適合性レポート）

ここまでの入口を一つずつ呼ぶ代わりに、**この一つのパッケージが、この環境で、宣言どおり使えるか**を段の順で返す入口が`plugin-package-conformance`です。新しい規則は足さず、既にある投影を順に呼んで並べるだけです。

```bash
tei plugin-package-conformance \
  -package <パッケージのパス> \
  -workspace <作業領域> \
  -environment development
# 版を切り替える場合は、比較の基準になる現在のパッケージも渡す
tei plugin-package-conformance \
  -package <新しいパッケージ> -current <現在のパッケージ> \
  -workspace <作業領域> -environment development
# 署名・鍵台帳・失効の材料も渡せる（欠くと同じ問いは聞かれない）
tei plugin-package-conformance -package <パッケージ> -workspace <作業領域> \
  -environment development -signature <sidecar> \
  -trusted-keys <台帳JSON> -revocations <失効一覧JSON>
```

`stages[]`は次の順で返ります。**上から読み、最初に`failed`になった段を直します。** それが`firstFailure`です。

| 段 | 確かめること | 拒否コードの出所 |
| --- | --- | --- |
| `bytes` | 正規のSB-1直列化か、指紋が同梱定義と合うか | `PACKAGE_*` |
| `signature` | 署名が通り、鍵が台帳に束縛され、失効していないか | `SIGNATURE_*` |
| `declaration` | 宣言と依存が、このCatalogで解決するか | `ADOPTION_*`のうち宣言・解決に関するもの |
| `environment` | この環境が選んでいるか、権限を付与しているか | `ADOPTION_*`のうち選択・権限に関するもの |
| `comparison` | 現在のパッケージから切り替えると機能を失わないか | `SWITCH_*`のうち止めるもの |

**`signature`段はバイト列の後、宣言の前です。** 正規形でないバイト列への署名は意味を持たず、鍵が使えないパッケージの宣言適合を先に読ませるべきではありません。

**各段の`verdict`は`passed`・`failed`・`not-attempted`・`not-applicable`のいずれかです。** 認められなかった段より下は**導出しません**。バイト列が拒否されたら`signature`・`declaration`・`environment`は`not-attempted`になり、`notChecked[]`に名前が残ります。**trust材料を渡さなければ`signature`は`not-attempted`** で、`notChecked[]`に載り、`conformant`は変わりません——**問いを省いたことは、通ったことにも拒否されたことにもなりません**。現在のパッケージを渡さなければ`comparison`は`not-applicable`です。**空の成功応答を「全部確かめた」と読ませないための区別です。**

`codes[]`は既存の語彙をそのまま持ちます。**第五の拒否語彙を作らないこと**が、入口を増やしても語彙が増えない境界です。**`signature`段のコードは署名の証拠が報告した`SIGNATURE_*`をそのまま載せ、適合性の語彙は作りません。** `notEstablished[]`は合成した投影（byte検証・署名・採用・切替）の天井の和集合で、`publisher-signature`・`publisher-key-binding`・`revocation`を含みます。**天井は封筒の中身で動きません**——`signature`段は問われなくてもレポートに居るので、署名の天井は常に和集合に入ります。

**私は `examples/first-plugin` から作った SB-1 パッケージを `reference/workspace` の `development` で実測しました:**
`conformant: false`・`firstFailure: "environment"`・**`stages[]` は `bytes: passed`・`signature: not-attempted`・`declaration: passed`・
`environment: failed`・`comparison: not-applicable`**・`checked[]` は `bytes`・`declaration`・`environment`・
`notChecked[]` は `signature`・`comparison` です。**`notEstablished[]` は14語**で、`publisher-signature`・`publisher-key-binding`・`revocation` を含みます（**実測: `examples/first-plugin` のパッケージと `reference/workspace` の複製で `plugin-package-conformance` を走らせ、`applied-data-migration-reversal`・`build-execution`・`consumer-adoption`・`contract-conformance`・`in-progress-invocation-version`・`install-or-enable`・`provider-binding-coverage`・`publication-or-origin`・`publisher-key-binding`・`publisher-signature`・`revocation`・`runtime-authority`・`source-to-build-binding`・`workspace-declaration` の14語を確認**）。

### 依存の閉包を、導入前に全部見る

`plugin-package-adoption`は「この環境で解決するか」を答え、最初の拒否で歩みを止めます。導入を決める前に**足りない依存を全部知りたい**ときは`plugin-dependency-closure`を使います。

```bash
tei plugin-dependency-closure -package <パッケージのパス> -workspace <作業領域>
```

**パッケージのバイト列を持たない場合は `-plugin <ID>` で、Workspace が既に宣言しているプラグインの閉包を読みます。** `-package` と `-plugin` は**どちらか一方だけ**を指定します（両方指定は `INVALID_ARGUMENT`・exit 2。両者は同じ walk への別の入力なので、混ぜると何を歩いたか決まらない）。 **同じ ID を複数版で宣言している Workspace では `-version <版>` で起点を選びます。** 省略時は**唯一の宣言だけを許容**し、複数版は曖昧として `INVALID_ARGUMENT`・exit 2 で拒否します（**カタログの配列順では選びません**。`-workspace` はloaderが順序を正規化しますが、`-world` は復号した配列の順序をそのまま保つためです）。`-version` は **`-plugin` とだけ**使え、`-package` と併用すると拒否されます（**バイト列は既に版を固定しており、黙って無視しない**）。 **宣言モードは Workspace の宣言（Catalog）を読み、Plugin Lock は読みません。** Lock は環境が解決した集合であり、`-plugin` が歩くのは宣言だからです（**実装に Lock の読込みが無いことを確認**）。

```bash
tei plugin-dependency-closure -workspace <作業領域> -plugin <プラグインID>
```

結果の `source` が**どちらの入力を歩いたか**を言います（`package-bytes` または `declared-plugin`）。`declared-plugin` のときは `declaredPlugin`（`id`・`version`・`fingerprint`）が入り、`package` は出ません（**パッケージ検証をしていないので、したように見せない**）。**どちらのモードも同じ walker（`plugin.ResolveDependencyClosure`）と同じ Workspace catalog を使い、第二の解決器や第二の版選択規則を追加しません**（**私は実装 `cmd/tei/cli_plugin_dependency_closure.go` の `findDeclaredPlugin` と `plugin.ResolveDependencyClosure` 呼出しを読みました**）。**環境の選択はどちらのモードでも行いません**（`closure.notEstablished[]` が `environment-selection` を名指します）。

**Workspace が宣言していない ID を `-plugin` に渡すと `INVALID_ARGUMENT`・exit 2 です**（**空の閉包を返すと「依存が無い」と読めるため**）。

結果は`closure.nodes[]`に、そのパッケージが宣言する依存の閉包を**幅優先の順**で返します。各行は次の欄を持ちます。

| 欄 | 意味 |
| --- | --- |
| `plugin` / `major` | 要求しているIDとメジャー |
| `state` | `satisfied`／`missing`／`ambiguous`／`incompatible`／`cycle`／`invalid` |
| `version` | Catalogが選んだ版（選ばれた場合） |
| `requiredBy` | その要求を宣言したプラグイン（直接の要求なら空） |
| `depth` | 根からの距離。1が直接の依存 |
| `resolverCode` | 拒否したときのResolver自身のコード |
| `message` | Resolver自身の文言（書き換えない） |

**版の選択は既存Resolverの`resolvePlugin`をそのまま使います。** 第二の選択アルゴリズムを作らず、ここで選ばれた版は環境解決でも同じ版が選ばれます。この入口が足すのは**歩み方**だけです。Resolverは最初の拒否でエラーを返しますが、導入を決める読み手には**満たされない要求をすべて同時に**見せる必要があります。

`state`が`incompatible`の行は、別の経路が先に同じIDの版を確定したため、この要求のメジャーを満たせないことを示します。`message`が確定済みの版を名指しします。`cycle`は循環、`ambiguous`は同じIDと版の宣言が複数ある状態です。
**`ambiguous`は「同じIDと版の宣言が複数ある」ことだけを見ており、内容の一致を見ていません。**
**そして私は、能力による要求が2つのプラグインで満たせるとき、三つの入口がそれぞれ違うことを実測しました。** **`examples/first-plugin` を複製し、同じ `editor-intelligence editor.sqlglot` を提供する2つのプラグインを足し、`plugin-candidate-set` にはその能力を名指す旗を付けて走らせました**（**私は main で再現しました: `-capability-kind editor-intelligence -capability-id editor.sqlglot`**）。**旗を付けないと `requirements: []`・`ambiguousRequirements: []` です**（**この入口は「名指した能力」の候補を返すのであり、パッケージの能力要求を自動で列挙しません。パッケージの定義に `requires capability` が在っても、旗を付けなければ空のままです**）。

| 入口 | 実測 |
| --- | --- |
| `plugin-resolve` | **同じ最新版の提供元が2つある場合は拒否します**: **`ok: false`・`PLUGIN_RESOLVE_FAILED`**、メッセージは `plugin <要求したプラグイン> requires capability ...: plugin <候補のID> version <版> is declared more than once`**（**`PLUGIN_RESOLVE_DUPLICATE_PLUGIN_VERSION`**）。**版が違えば新しい版が勝ち、`ok: true` で解決します**（**私は 1.0.0 と 2.0.0 の提供元で実測し、`plugin tei.cap.needy@1.0.0`・`plugin tei.editor.beta@2.0.0`・`plugin tei.memo.store@1.0.0` の3件を解決しました**）。 |
| `plugin-candidate-set` | **`ambiguous: true`、`ambiguousRequirements: ['editor-intelligence editor.sqlglot']`。** |
| `plugin-dependency-closure` | **`complete: true`、`nodes` 0。** **私は `examples/first-plugin` のパッケージで実測し、これらが `closure` の下に在ることを確認しました**（**トップの鍵は `schemaVersion`・`source`・`package`・`closure` で、`closure.complete: true`・`closure.nodes: []`・`closure.direct: 0`・`closure.transitive: 0`・`closure.missing: []`**）。**`-package` に渡したパッケージが依存を宣言しないためです。** **`source` は `package-bytes` / `declared-plugin` のどちらを歩いたかを言い、`-plugin` のときは `package` が出ず代わりに `declaredPlugin`（`id`・`version`・`fingerprint`）が出ます**（**両モードを実測**）。 |

**私が実測した `plugin-candidate-set` の応答（2提供元・同一能力）:**

**`plugin-candidate-set` も `-plugin <ID>` を受け付けます**（`plugin-dependency-closure`・`plugin-dependency-coupling` と同じ形）。**同じ ID を複数版で宣言している場合は `-version <版>` で宣言を選びます**（省略時は唯一の宣言だけを許容し、複数版は曖昧として拒否。`-package` との併用は拒否）。`-package`（SB-1バイト列）と `-plugin`（Workspaceが既に宣言しているプラグイン）は**どちらか一方だけ**で、結果の `source` が `package-bytes` / `declared-plugin` を言います。**宣言モードでは `package` を出さず、代わりに `declaredPlugin`（`id`・`version`・`fingerprint`）を出します**。**どちらのモードも同じ `ResolveCandidates` と同じ Workspace catalog を使い、第二の解決器や第二の候補選択規則を追加しません**（**私は `ResolveCandidates` が `Definition` と `Catalog` を取ることを実装で確認しました**）。**この結果形は既存の鍵（`requirements[]` など）をそのまま保ち、`source` を足しただけです**（**埋め込み構造体の平坦化。私は両モードの鍵を実測しました: package モード `schemaVersion`・`environment`・`requirements`・`ambiguousRequirements`・`missingRequirements`・`notEstablished`・`source`・`package`／宣言モード 同 `source`・`declaredPlugin`、`package` 無し**）。

```json
requirements = [{
  "plugin": "editor.sqlglot", "major": 0,
  "capability": "editor-intelligence editor.sqlglot",
  "candidates": [
    {"plugin": "tei.editor.intelligence.alt", "version": "1.0.0", "provides": ["editor-intelligence editor.sqlglot"]},
    {"plugin": "tei.editor.intelligence.sql", "version": "1.0.0", "provides": ["editor-intelligence editor.sqlglot"]}],
  "ambiguous": true, "missing": false}]
ambiguousRequirements = ["editor-intelligence editor.sqlglot"]
```

**つまり `plugin-resolve` は「選ぶ」入口です。****選ぶ規則は「環境が名指した実装 → 新しい版」の順で、同じ最新版の候補が2つ残るときだけ拒否します**（**実装 `internal/plugin/capability_resolve.go:57-62`**）。**`plugin-candidate-set` は「選ぶ前」を見る入口であり、同じ版の候補が2つあることを `ambiguous: true` で見せます。** **同じ能力要求でも、どの入口に聞くかで答えが変わります。**

**そして `database-provider` では別の検査が先に止めます。** **私は2つのプラグインが同じ `database-provider database.memo` を提供する Workspace で実測し、`DATABASE_PROVIDER_PLUGIN_AMBIGUOUS: environment development instance memo_core.dev provider postgres is provided by 2 resolved plugins` で止まることを確認しました。** **つまり能力の重複は、能力の解決より前に環境の束縛検査が捕まえる場合があります。**

**私は2つの場合を実測しました（一時試験を走らせ、削除しました）。**

| 場合 | `resolverCode` | `message` |
| --- | --- | --- |
| 2つの宣言が**同一内容**（`DefinitionFingerprint` が同じ） | `PLUGIN_RESOLVE_DUPLICATE_PLUGIN_VERSION` | `plugin <id> version <v> is declared more than once` |
| 2つの宣言が**内容違い**（`DefinitionFingerprint` が異なる） | **同じコード** | **同じ文言** |

**つまり読み手は「同じ宣言が二度書かれた」と「二つのCatalogが同じ版について違う内容を返している」を区別できません。** **後者なら出所を確かめる必要がありますが、文言は前者を示します。**

**そして実Workspaceのプラグイン宣言は`artifactDigest`を持ちません**（**私は`reference/workspace/plugins/`を走査して0件を確かめました**）。**`Artifact.Digest`は`omitempty`であり、空でも`Validate`は通ります。****宣言の同一性は`DefinitionFingerprint`（正規化した定義のSHA-256）で測られており、それは`Artifact`も含みます。**

**この区別をどう扱うかは未決です**（**要求は`#6055`が持っています**）。**この投影がするのは、いま何が起きるかを測れるようにすることだけです。**



**私は `examples/first-plugin` から `plugin-package-materialize` で作った SB-1 パッケージでこのコマンドを実走しました。** `result` は二つの部分に分かれます。`package` は受け取ったバイト列の検証結果、`closure` は依存の閉包です。

```
package:  schemaVersion tei.plugin-package.verify/v0, verified true,
          bytesDigest sha256:a9e1d5ec..., bytesLength 452, formatVersion 1,
          plugin tei.memo.store@1.0.0, findings [], checked []
closure:  root tei.memo.store, version 1.0.0, complete true,
          nodes [], direct 0, transitive 0, missing []
```

**そして `notEstablished[]` が二箇所に在り、中身が同じではありません。** **これは私が実測で見つけた区別です。**

| 場所 | 語数 | 語 |
| --- | --- | --- |
| `package.notEstablished[]` | **8** | `build-execution` / `source-to-build-binding` / `publication-or-origin` / `publisher-signature` / `contract-conformance` / `consumer-adoption` / `runtime-authority` / `install-or-enable` |
| `closure.notEstablished[]` | **9** | 上の8語から `source-to-build-binding` を除き、`environment-selection` と `provider-binding-coverage` を加えたもの |

**つまり `package` 側は「このバイト列を検証したことの天井」（Source と構築の対応を含む）を、`closure` 側は「この閉包を歩いたことの天井」（環境選択と提供元の被覆を含む）を示します。** **片方を他方の代用にできません。**

`missing[]`はCatalogに存在しないIDの一覧です。**`complete:true`は「宣言された閉包がこのCatalogで満たされた」という意味だけ**で、環境選択・提供元の被覆・公開・署名・適合・実行権限の資格ではありません。`notEstablished[]`にその天井を毎回列挙します。

パッケージのバイト列が拒否された場合、閉包は歩きません。結果は`closure`を持たず、`reason`で理由を示します。**拒否されたバイト列から依存を読まない**ためです。


### 版が合うかを、軸ごとに確かめる

プラグインの「版」は一つではありません。SB-1パッケージの形式、同梱する定義、BuildPlanの形式、Builderの契約、実行方式がそれぞれ別に版を持ちます。`plugin-version-compatibility`は、**そのパッケージが主張する版を、このビルドが扱える版と軸ごとに比べます**。

```bash
tei plugin-version-compatibility -package <パッケージのパス>
```

**このコマンドには `-plugin`（宣言済みプラグイン）のモードを意図的に足していません。** `plugin-dependency-closure`・`plugin-dependency-coupling` は `-plugin` を持ちますが、このコマンドは持ちません。理由は**比べる6軸がすべてパッケージのバイト列に由来する**ためです（パッケージ形式・payload・Builder契約・BuildPlan形式・実行方式・環境のメジャー）。宣言だけでは形式を読めず、`-plugin` を足すと**バイト列を見ずに「互換」と答える**経路が生まれます。**足さないのは未実装ではなく、資格の無い入力で答えないための境界です**（実装 `CheckVersionCompatibility` が `PackageVerification` を要求することを私は確認しました）。

`rows[]`は次の6軸を、宣言した順で返します。

| 軸 | 確かめること | 規則 |
| --- | --- | --- |
| `package-format` | SB-1の形式版 | ホストの形式版と**一致**すること |
| `payload-definition` | 同梱するプラグイン定義の版 | ホスト比較の対象外（環境が選ぶ事実） |
| `builder-contract` | 構築したBuilderの契約版 | — |
| `build-plan-format` | BuildPlanの形式版 | — |
| `runtime-kind` | 宣言する実行方式 | ホストが**その種類を扱える**こと |
| `environment-major` | 環境が要求するメジャー | ホスト比較の対象外（選択の事実） |

各行は`axis`・`packageSide`・`hostSide`・`verdict`・`rule`・`message`を持ちます。`verdict`は`compatible`・`incompatible`・`unknown`・`not-applicable`のいずれかです。**軸ごとに規則が違うので、一つの「版判定」に畳みません。** 形式版は一致が必要、実行方式は集合への所属、というように直し方も違います。

`builder-contract`と`build-plan-format`は、**SB-1のmanifestがその欄を持たないため`not-applicable`**になります。これは「互換である」でも「不明である」でもありません。manifestが指紋しか運ばない以上、比べる対象が無いのです。`notChecked[]`に名前が残ります。**持っていない欄を「合格」と読ませないため**の区別です。

`unknown`は、値は在るが読めなかった場合に限ります。パッケージのバイト列が拒否されれば、版の軸は`unknown`になり`compatible:false`です。

`notEstablished[]`は、この投影が言っていないこと（構築の実行・Source対応・公開・署名・契約の意味適合・採用・実行権限・導入）を毎回列挙します。


### 依存が何を連れてくるかを見る

`requires plugin <id> ^<major>` は **IDを名指しする形式**です。加えて、**能力による依存**と**任意依存**が書けるようになりました（下の「能力による依存」と「任意依存」）。そのIDが提供する能力の集合ごと、そのベンダーに結び付きます。`plugin-dependency-coupling`は、**その結び付きの大きさを測れるようにします**。

```bash
tei plugin-dependency-coupling -package <パッケージのパス> -workspace <作業領域>
```

**`plugin-dependency-closure` と同じく、パッケージのバイト列を持たない場合は `-plugin <ID>` で Workspace が既に宣言しているプラグインの結び付きを読みます。** **同じ ID の複数版は `-version <版>` で選びます**（省略時は唯一の宣言だけ、複数版は曖昧として拒否、`-package` との併用は拒否）。 両旗は**どちらか一方だけ**です（両方指定は `INVALID_ARGUMENT`・exit 2）。結果の `source` が `package-bytes` / `declared-plugin` を言い、宣言モードでは `declaredPlugin`（`id`・`version`・`fingerprint`）が入り **`package` は出ません**（パッケージ検証をしていないので、したように見せない）。**どちらのモードも同じ walker と投影を使い、第二の解決器を追加しません。**

結果は`closure`（依存の閉包）と`coupling`（各依存が何を持ち込むか）の**別欄**です。`coupling.rows[]`の各行が、解決された依存1件について次を返します。

| 欄 | 意味 |
| --- | --- |
| `plugin` / `version` | 解決された依存（**Resolverが選んだ版**） |
| `state` | 閉包での状態 |
| `depth` / `requiredBy` | 直接依存か推移的か、誰が要求したか |
| `capabilities[]` | **その依存が提供する能力の集合**（`kind id`） |
| `externalRequirements[]` | その依存が外部に要求するもの |

`capabilityCount`は解決された依存が持ち込む**能力の種類数**です。この数が大きいほど、一つのIDを名指しすることで受け入れる範囲が広いことを示します。


`directCount`と`transitiveCount`は、`rows[]`を深さで分けた件数です（**直接依存と推移的依存**）。**私は `plugin-dependency-coupling` の応答でこの2欄を実測しました**（**依存の無いパッケージでは `0` と `0`**）。

**そして能力による要求は、この2欄のどちらにも入りません。** **私は `requires capability database-provider database.postgres` を宣言するパッケージで実測しました** — **`rows[]` は空で、その要求は `unresolvedRows[]` に1件載りました** （**`capability-requirement-declaration` と `alternative-provider-availability` が `notEstablished[]` に並びます**）。 **環境の選択が無い状態では、どの実装が満たすかが決まらないためです** （**`environment-selection` も `notEstablished[]` に在ります**）。
`unresolvedRows[]`は解決できなかった依存です。**版が決まっていない依存について「何を提供するか」を書くと、選ばれなかった定義を説明することになる**ため、`rows[]`とは分けています。未解決の依存は`capabilities[]`を空で返し、`capabilityCount`にも数えません。


**私は「宣言」と「解決」を実測で区別しました。** **混同すると、実装の現在地を読み違えます。**

| 層 | 現在地（2026-12-07 に私が実測） |
| --- | --- |
| **宣言言語**（`.tei` に能力要求を書けるか） | **書けない。** `internal/semantic/model.go` の `ValidationKind` は6種類で、能力要求の構文は無い。 |
| **解決の関数**（環境が選んだプラグインの要求だけを解く） | **在る。** `Catalog.ResolveEnvironmentScoped`・`Catalog.BuildLockScoped`。**変異（無限定版へ差し替え）で2つの試験が落ちることを私は確認した。** |
| **製品経路**（`tei plugin-lock` が何を呼ぶか） | **旧来の `plugin.BuildLock` を呼ぶ**（`cmd/tei/cli_result.go:440`）。**`BuildLockScoped` は製品コードから0回しか呼ばれない**（`git grep` で全呼び出しを列挙して確認）。 |

**この表は #7565 の検証時点（2026-12-07）の記録です。** **その時点では、能力要求は「関数としては実装され、試験で固定されている」が、「製品経路には入っていない」という状態でした。** **現在は、この表の後に更新された（下の「製品経路の現在地」に記した7つの入口）を通じています。**
**この記述は 2026-12-07 に更新されました。** **`fa10f5a154`（#7565）が、四つの製品経路をスコープ付き解決へ切り替えました。**

**私は `git grep` で製品からの呼び出しを数え直しました:**
**そして呼び出しは `cmd/tei` だけではありません。** **私は最初 `cmd/` だけを検索し、`internal/operations` の経路を見落としました。** **数え直した結果、四つの入口が次のようになっています。**

| 入口 | Scoped を使う箇所 |
| --- | --- |
| `plugin-resolve` | `cmd/tei/cli_result.go:390`・`:471` |
| `plugin-lock` | `cmd/tei/cli_result.go:446`（`BuildLockScoped`） |
| `plugin-plan` | **`internal/operations/plugin_plan.go:718`**（`activePluginIDs` が `catalog.ResolveEnvironmentScoped(env)` を呼ぶ） |
| `plugin-runtime-plan` | **`internal/plugin/runtime/model.go:114` の `BuildPlan` が `c.ResolveEnvironmentWithLock(env, lock)` を呼ぶ**（Lock が固定した実装が正であり、再解決しない） |
**私は `plugin-runtime-plan` の経路を `cmd/tei/cli_result.go` で追って確かめました。** **`plugin-runtime-plan` は `case "plugin-resolve", "plugin-runtime-plan":` の分岐に入りますが、内側の `if command == "plugin-resolve"` に入らないため、`ResolveEnvironmentScoped` も `ResolveEnvironmentWithLock` も `cli_result.go` では呼びません。**

**代わりに `pluginruntime.BuildPlan(catalog, env, lock)` を呼び、その中（`internal/plugin/runtime/model.go:114`）で `c.ResolveEnvironmentWithLock(env, lock)` が走ります。** **つまり「`WithLock` のまま」は正しいのですが、呼び出しは `cli_result.go` ではなく`internal/plugin/runtime/model.go` に在ります。**

**そして `plugin-runtime-plan` は `-plugin-lock` を必須とするので、この `WithLock` の経路を必ず通ります**（**`cli_result.go:452` の `command == "plugin-runtime-plan" && pluginLockPath == ""` が引数エラーになる**）。
**そして私は、Lock のスコープが `plugin-runtime-plan` まで伝播することを実測しました。** **`examples/first-plugin` を複製し、環境が選んでいないプラグインに、誰も提供しない能力を要求させて走らせました。**

| 場合 | `plugin-lock` |
| --- | --- |
| そのプラグインを**選択しない** | **`ok: true`（exit 0）。** **`BuildLockScoped` が選ばれていない要求を解決しないため。** |
| そのプラグインを**選択する** | **`PLUGIN_LOCK_FAILED`（exit 1）。** `environment development: plugin tei.unselected requires capability editor-intelligence editor.absent: no plugin provides capability editor-intelligence editor.absent` |

**つまり同じプラグインの同じ宣言が、環境が選ぶかどうかだけで Lock の成否を変えます。** **`plugin-lock` の `conflicts` ではなく**解決そのもの**が、選ばれた範囲に閉じています。**

**そして選ばれていない場合に作られた Lock を `plugin-runtime-plan` に渡すと、それも `ok: true` で、`plugins` 1件・`capabilities` 1件を返しました。** **`BuildPlan` は `c.ResolveEnvironmentWithLock(env, lock)` で解決し、`out.Capabilities` を `resolved.Capabilities` から作るので、Lock が持っている範囲がそのまま計画の能力一覧になります**（`internal/plugin/runtime/model.go:114-172`）。




**`activePluginIDs` のコメントが理由を述べています:**

```
// activePluginIDs returns the plugin ids resolved for the environment. It reuses
// the existing resolver exactly once; when the resolver refuses (a cycle or a
// version conflict elsewhere) it falls back to the declared selections so the
// plan can still name the target, and the graph analysis reports the refusal.
```

**つまり解決が拒否されたときは宣言された選択へ退避し、計画は対象を名指せるようにしています。**
**そして私は `multipleProviderConflicts` の実装と実走を確かめました。** **これは `internal/operations/plugin_plan.go:764` に在り、`ResolveEnvironmentScoped` を呼んで、同じ能力を2つ以上が提供する場合に計画の `conflicts[]` へ1件を積みます。**

**私は `examples/first-plugin` を複製し、同じ `editor-intelligence editor.sqlglot` を提供する2つのプラグインを足して `plugin-plan -action disable` を走らせました:**

```
conflicts: 1
   kind:     multiple-providers
   subject:  editor-intelligence editor.sqlglot
   ids:      ['tei.editor.intel.a', 'tei.editor.intel.b']
   code:     contract-incompatible
   message:  capability editor-intelligence editor.sqlglot is provided by more than one plugin
```

**`ok: true` のまま計画は返り、競合は `conflicts[]` に並びます。** **私は main で再現しました**（**`examples/first-plugin` を複製し、`editor-intelligence editor.sqlglot` を提供する2つのプラグインを足し、`-action disable -plugin tei.memo.store` を実行**）。**再現条件は「2つの提供元が環境で選択されていること」です**: **足すだけで環境が選んでいない場合、`conflicts` は `[]` のままでした**（**`conflicts[]` の各行は `kind`・`subject`・`ids`・`code`・`message` を持ち、`code` は `contract-incompatible` でした**）。**`plugin-plan` は曖昧を止めずに並べる入口です。****`conflicts[]` は `-action install` でも同じ形で出ます**（**私は、環境が2つの提供元を選択している Workspace に、その能力を要求するパッケージを `-action install` で渡して実測し、`disable` と同じ1件（`ids` に両方・`code: contract-incompatible`）を得ました**）。**両 action の `result` の鍵は同じ25個です**（`schemaVersion`・`action`・`environment`・`requested`・`candidates`・`additional`・`unchanged`・`optionalFeaturesLost`・`optionalFeaturesGained`・`optionalDependencyNotModelled`・`unresolved`・`cycles`・`conflicts`・`reasons`・`confirmationRequired`・`restartRequired`・`regenerationRequired`・`sourcesPreserved`・`dataPreserved`・`selectionChanged`・`standardEditorAvailable`・`snapshot`・`digest`・`authorityLimits`・`notModelled`）。**同じ曖昧でも、提供元が環境で選択されているかで現れる欄が変わります**（**私は同じ構成の2通りで実測しました**）: **提供元が環境で選択されている場合は `conflicts[]` に1件（`ids` に両方）・`reasons: []`**、**選択されていない場合は `conflicts: []`・`reasons[]` に `dependency-unresolved` が2件**（**`resolverCode: PLUGIN_RESOLVE_INVALID_REQUIREMENT`、`subject` は要求元のプラグインと候補の片方で、`message` は `... version 1.0.0 is declared more than once`**）。**つまり「曖昧が計画に影響するか」は選択状態で決まり、影響するときは `conflicts[]`、影響が解決の失敗として現れるときは `reasons[]` に出ます。****`conflicts[]` の `kind` は2つで、`code` と `ids` の形がそれぞれ違います**（**私は両方を main で実測しました**）: **`multiple-providers` は `code: contract-incompatible`・`ids` に提供元の ID を並べる**、**`duplicate-declaration` は `code: dependency-unresolved`・`resolverCode: PLUGIN_RESOLVE_DUPLICATE_PLUGIN_VERSION`・`ids` に `tei.health.reference@1.0.0` の形（同一性1件）で、`message` は `plugin tei.health.reference@1.0.0 is declared more than once`** でした（**同じ宣言を2つのファイルに置いた Workspace で `-action disable` を実行**）。**どちらも `ok: true` のまま返ります。**

**同じ「2つが同じ能力を提供する」状態が、入口ごとに違う形で現れます:**

| 入口 | 現れ方 |
| --- | --- |
| `plugin-resolve` | **拒否しない**（`ok: true` で解決が進む） |
| `plugin-candidate-set` | **`ambiguous: true`**・`ambiguousRequirements[]` に要求のキー |
| `plugin-plan` | **`conflicts[]` に `multiple-providers`**・`ids[]` に両方のプラグイン |

**`plugin-plan` だけが両方のプラグイン ID を名指します。** **`plugin-candidate-set` は要求のキーだけを返します。** **どの入口が「どちらを選ぶか」に近い情報を出すかが、この違いです。**

**そして `multipleProviderConflicts` は解決が拒否されたとき `nil` を返します**（**`if err != nil { return nil }`**）。**つまり能力の競合は、解決が成功したときにしか並べられません。**

 **拒否そのものはグラフ分析が報告します。**



| 関数 | 製品（`cmd/tei`）からの呼び出し |
| --- | --- |
| `ResolveEnvironmentScoped` | **`cmd/tei/cli_result.go:390`・`:471`（2件）** |
| `BuildLockScoped` | **`cmd/tei/cli_result.go:446`（1件）** |

**`cli_result.go:386-390` のコメントが意図を述べています:**

```
// The scoped path honors the capability requirements the plugins
// THIS environment selects declare. A requirement declared by an
// unselected plugin is not this environment's dependency.
resolved, resolveErr = catalog.ResolveEnvironmentScoped(env)
```

**従って、能力要求は宣言から解決まで通り、製品経路にも入っています。** **私は前の記述をここで訂正します。** **そして `Lock` が指定されたときは `ResolveEnvironmentWithLock` のままです** （**Lock が既に固定した実装を優先するため**）。

 **この3語のどれでも表せないので、私は分けて書きました。**
**`capability_scoped.go` のコメントは「This is the product path」と書いていますが、これは現時点の事実ではありません**（**私は `cmd/tei/cli_result.go:440` を読んで確かめました**）。
**製品経路へ接続されれば、この行は「動く」に変わります。**
**この投影は能力依存の宣言を提案しません。** **しかし私は、宣言言語が既に能力要求の構文を持っていることを実測しました**（下記）。この入口がするのは、現在の形が何を縛るかを**測れるようにする**ことだけです。

**宣言言語は `requires capability <kind> <id>` を持っています。**
**そして私は宣言から解決までを通しました。** **`examples/first-plugin` を複製し、`requires capability database-provider database.memo` を宣言する2つ目のプラグインを足して走らせました:**

```
tei validate -workspace <複製>            → ok（exit 0）
tei plugin-resolve -workspace <複製> -environment development
                                         → ok、2プラグインを解決
```

**`database.memo` を提供しているのは複製元の `tei.memo.store` です。** **つまり能力による要求は宣言から解決まで通り、別のプラグインが提供する能力で満たされました。**
**これは私の実測です**（**複製は一時ディレクトリで、走らせた後に削除しました**）。
**私は `internal/syntax/parser.go` の `case "requires":`（L1239-1290）を読み、既存の試験 `TestCapabilityRequirementIsParsedIntoItsOwnField` を走らせて PASS を確認しました。**

```
plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability database-provider database.any
    requires plugin tei.runtime.other ^1
}
```

**2つの形がモデルで別の欄に保たれます**（**`RequiresCapabilities` と `Requires`**）。**`requires plugin <id> ^<major>` は実装を1つ名指し、`requires capability <kind> <id>` は**必要**を名指し、どの実装が満たすかは Resolver が決めます。** **`optional` は「その必要性なしで動かせる」ことを示し、満たされない `optional` はエラーになりません。**
**私は `optional` の意味を対照実験で確かめました。** **`examples/first-plugin` を複製し、誰も提供しない能力を要求するプラグインを足して、`optional` の有無だけを変えて走らせました。**

| 宣言 | `plugin-resolve` の結果 |
| --- | --- |
| `requires capability optional editor-intelligence editor.absent` | **`ok: true`（exit 0）。** |
| `requires capability editor-intelligence editor.absent` | **`PLUGIN_RESOLVE_FAILED`（exit 1）。** `plugin tei.runtime.optional_needs requires capability editor-intelligence editor.absent: no plugin provides capability editor-intelligence editor.absent` |

**つまり `optional` は、満たされない要求を**成功のまま通す**のではなく、**その要求を拒否の対象から外します。** **`optional` を外すと同じ宣言が解決を止めます。**
**`validate` も `optional` ありで `ok` でした。**

**そして満たされない `optional` は、要求が消えるわけではありません。** **私の実測では `plugin-resolve` は2プラグインを解決し、要求した能力を提供するプラグインはその中に居ませんでした。** **つまり「無くても動く」であって「満たされた」ではありません。**



**従って `coupling.notEstablished[]` の `capability-requirement-declaration` は、「宣言の構文が無い」ことを意味しません。** **私はこの語が何を指すかを`internal/plugin/dependency_coupling.go:70` で確認しましたが、**その語の意図（結合の投影が扱わないこと、か、宣言が未実装なのか）は、私には確定できていません。**
**この行の以前の記述（「能力依存は未実装」）は、少なくとも**宣言の構文**については誤りでした。私はそれを訂正します。**



### まだ選んでいない選択肢を見る

依存の候補は、**選ぶ前の状態**と**選んだ後の状態**で別の問いです。`plugin-candidate-set`は「選ぶ前」を見ます。

```bash
# このパッケージの宣言した依存に、どのプラグインが候補になるか
tei plugin-candidate-set -package <パッケージのパス> -workspace <作業領域>

# ある機能を提供するプラグインは，どれがあるか
tei plugin-candidate-set -package <パッケージのパス> -workspace <作業領域> \
  -capability-kind database-provider -capability-id database.any
```

`requirements[]`の各行が、要求1件について次を返します。

| 欄 | 意味 |
| --- | --- |
| `plugin` / `major` | IDで指定された要求なら、そのIDと要求メジャー |
| `capability` | 機能による要求なら、その `kind id` |
| `candidates[]` | 候補（プラグイン・版・指紋。機能要求なら提供機能つき） |
| `ambiguous` | 候補が複数残っていて、版を選べない |
| `missing` | 候補が一つもない |

**IDによる要求と機能による要求で、曖昧の意味が違います。** IDによる要求の候補が複数でも、**版が違うなら新しい版が選ばれる**ので曖昧ではありません（`resolvePlugin`と同じ規則）。同じ版が二つあるときだけ曖昧です。機能による要求では、**版が違う別々のベンダーが候補になる**ため、最新版という規則が意味を持ちません。**どちらのベンダーを選ぶかは、その規則がまだ無いため、曖昧のまま残します。
**私は `ambiguous: true` の実例を作って確かめました。** **`reference/workspace` を複製し、`tei.database.postgres` と同じ `database-provider database.postgres` を提供する2つ目のプラグイン（`tei.database.postgres.alt` v1.0.0）を足して走らせました:**

```
同一の能力を提供するプラグインが2つある場合:

candidates:   2件
  tei.database.postgres      1.0.0
  tei.database.postgres.alt  1.0.0
ambiguous:    true
missing:      false
ambiguousRequirements: ['database-provider database.postgres']
```

**候補が2件あると `ambiguous: true` になり、要求のキー（`kind id`）が `ambiguousRequirements[]` に載ります。** **`missing` は false のままです** — **候補は在るが、どれを選ぶかの規則が無い、という区別です。**

**対照として、`reference/workspace` そのままでは候補1件・`ambiguous: false`・`ambiguousRequirements: []` でした。****つまりこの欄は「たまたま候補が一つだった」ではなく「本当に複数在る」ときだけ true になります。**

**

次のコマンドで、候補が一つある場合、候補がない場合、依存を宣言していない場合を確認できます。リポジトリのルートで実行してください。

```bash
dir=$(mktemp -d)
tei plugin-package-materialize \
  -build-intent examples/first-plugin/build-intent.json \
  -build-catalog examples/first-plugin/build-catalog.json -out "$dir/memo.sb1"
tei plugin-candidate-set -package "$dir/memo.sb1" -workspace reference/workspace \
  -capability-kind database-provider -capability-id database.postgres
tei plugin-candidate-set -package "$dir/memo.sb1" -workspace reference/workspace \
  -capability-kind database-provider -capability-id database.any
tei plugin-candidate-set -package "$dir/memo.sb1" -workspace reference/workspace
```

**能力による要求（`-capability-kind database-provider -capability-id database.postgres`）は、候補1件を返しました:**
```
plugin:      database.postgres
major:       0
capability:  database-provider database.postgres
candidates:  [{plugin: tei.database.postgres, version: 1.0.0,
               fingerprint: c65392bbeaeb2a69…,
               provides: [contract-query-executor database.query.postgres,
                          database-provider database.postgres]}]
ambiguous:   false
missing:     false
```
**候補が一つ見つかった場合、`missing` も `ambiguous` も false です。** **`provides[]` はその候補が提供する能力の全てで、要求した能力だけではありません** — **`tei.database.postgres` は要求された `database-provider database.postgres` に加えて `contract-query-executor database.query.postgres` も提供します。**

**存在しない能力を要求すると `missing: true`・`candidates: []` になります。** **私は `database.any` と `database.memo` で実測しました**（**`reference/workspace` にはどちらを提供するプラグインも無いため**）。

**パッケージが依存を宣言していない場合、`requirements[]` は空です。** **私は `examples/first-plugin` から `plugin-package-materialize` で作った SB-1 パッケージで実測しました**（**`requirements` 0件・`ambiguousRequirements` 0件・`missingRequirements` 0件**）。**この場合でも `notEstablished[]` は 9 語を返します**（**`environment-selection`・`provider-binding-coverage`・`build-execution`・`publication-or-origin`・`publisher-signature`・`contract-conformance`・`consumer-adoption`・`runtime-authority`・`install-or-enable`**）。**つまり「候補を出した」ことは、環境選択も構築も公開も適合も導入も実行権限も済んだ、という意味ではありません。**

この投影は**何も選びません**。解決は既存のResolverが担い、候補の提示はこの入口が担います。**選ぶ場所は一つ増やさない**ための分離です。解決済みの集合（`ResolvedSet`）とは別の型なので、既存の呼び出し元は候補が複数という状態に晒されません。


### 能力による依存

特定のベンダーのIDではなく、**そのプラグインが提供する機能**で依存を書けます。外部作者が「DB提供元の機能を持つプラグインならどれでもよい」と書くための形です。

```text
requires capability database-provider database.any
```

- `kind` は `plugin.CapabilityKinds` に挙げられた種類（`database-provider`・`observation-provider` など）でなければなりません
- `id` は提供側の `provides` が名指す能力のIDです
- **Resolverがどの実装を選ぶか**は、次の順で決まります。環境が明示的に選んだプラグインがその能力を提供していれば、それに従います。そうでなければ、新しい版を選びます。同じ版が二つ以上あれば停止します。**黙って選びません**
- 誰もその能力を提供しなければ、解決全体が停止します。必要を満たせないパッケージは動かないためです

解決の結果は、直接名指しされた依存と同じく **プラグインIDとして** Lockに記録されます。Lockの形式と既存の意味は変わりません。

### 任意依存

「あれば使う、無くても動く」依存は `optional` を capability の前に置きます。**この「任意」は宣言の中の旗（`optional`）のことであり、環境が bundle を選ぶ/選ばないという選択の任意性とは別の概念です**——bundle を選ばない環境では、その bundle のプラグイン群は解決の対象にすら入りません（[インフラ構成の例](../examples/infrastructure-composition/README.md)がこの選択の任意性を使います）。

```text
requires capability optional observation-provider observation.extra
```

- **満たされない任意依存はエラーになりません。** パッケージはそれなしで動き、呼び手は得るものが少ないだけです。解決は続行します
- 満たされた任意依存は、通常の解決済みプラグインとして解決に参加します  **この「参加」を、2つのプラグイン間の要求と提供で実測しました**（**2026-12-09、main**）。
  **`requires capability editor-intelligence editor.sqlglot` を宣言するプラグイン A と、
  `provides editor-intelligence editor.sqlglot { feature editor.sql_analysis }` を宣言する
  プラグイン B を用意し、環境が両方を選ぶ Workspace で `plugin-resolve` を走らせました**:

  ```json
  "plugins": ["tei.cap.needy", "tei.cap.other", "tei.memo.store"]
  ```

  **要求元（`tei.cap.needy`）と提供元（`tei.cap.other`）が両方解決に参加し、
  例の元のプラグイン（`tei.memo.store`）も保持されます**。
  **提供元が加わるのは、環境がその提供元を選んでいたからです**
  （**選ばれていない提供元は、この環境の依存ではありません**）。
- 満たされているかは、環境ごとに `plugin-optional-dependency` 相当の投影（`ProjectOptionalDependencies`）で確かめられます。満たされた場合に何を得るかも同じところに現れます
- `optional` を plugin-ID 依存に付けることはできません。plugin-ID依存の任意依存には、今日のResolverが担える意味が無いためです
  **書いた場合は構文エラーになります。** **私は `requires plugin optional <id> ^<major>` を宣言した Workspace で実測しました。** **修正前は `unexpected token "tei.runtime.absent"` という、著者が書いていない位置を名指すメッセージで拒否されていました** （**`optional` が plugin ID として読まれ、その次の `^` を期待した位置で落ちていたため**）。 **修正後は `` `optional` applies only to a capability requirement (`requires capability optional <kind> <id>`); a plugin id requirement is always required `` と、書いた語と正しい形を名指します。** **そして `requires capability optional <kind> <id>` は引き続き `ok` です** （**`internal/syntax/optional_id_requirement_test.go` の2つの試験が固定しています**）。

validate は、kind が未知のとき `INVALID_PLUGIN_CAPABILITY_REQUIREMENT_KIND`、IDが正規IDでないとき `INVALID_PLUGIN_CAPABILITY_REQUIREMENT_ID` を返します。**任意の要求でも、IDの誤りは拒否されます。** Resolverの許容は環境についてのものであって、作者の綴りについてのものではありません。


### 導入と有効化を計画する（2026-12-09）

外部から来たパッケージを環境に**加える**計画（install）と、選択から外れているプラグインを選択に**戻す**計画（enable）は、`plugin-plan` の閉じた動作集合に加わっています。**計画は読み取り専用であり、自分を適用しません**——適用は別の資格ある操作です。

#### install——Workspace外のパッケージを加える

```bash
tei plugin-plan -workspace <作業領域> -environment <環境> \
  -action install -package <SB-1パッケージ>
```

- **コマンドが読んだバイト列を検証し**、その計画を返します。検証を通らないパッケージからは計画を作りません
- 対象は**パッケージ自身から決まります**。`-plugin` は既に宣言されたプラグインを名指す欄であり、installでは書きません
- `additional[]` に、解決に新しく加わるプラグイン（パッケージ自身＋その依存と能力要求の答え）が出ます。`optionalFeaturesGained[]` に、環境が**得る**能力が出ます
- パッケージと同じIDがWorkspaceに既に宣言されていれば拒否します。**計画は重複宣言のどちらかを選ばない**からです。**私は main で両方を実測しました**: **宣言していない Workspace（`reference/workspace`）では `additional: ["tei.memo.store"]`・`candidates: ["tei.memo.store"]`・`reasons: []`・`confirmationRequired: true`**、**既に宣言している Workspace（`examples/first-plugin`）では `additional: []`・`candidates: []`・`reasons: [{code: "plan-tampered", message: "plugin tei.memo.store is already declared at 1.0.0; install would repeat the declaration"}]`・`confirmationRequired: false` で、`ok` は true のままです**（**拒否は理由コードで表され、コマンドの失敗にはなりません。enable の `env-not-selected` と同じ形です**）。

#### enable——選択から外れているプラグインを戻す

```bash
tei plugin-plan -workspace <作業領域> -environment <環境> \
  -action enable -plugin <プラグインID>
```

- 対象はカタログにいることが前提です。**既に選択されている場合、`reasons[]` に `env-not-selected` を載せ、`selectionChanged` は false になります**——変化しないことの報告であり、`ok` は true のままです
- `optionalFeaturesGained[]` は、**失うもの（`optionalFeaturesLost[]`）とは別の欄**です。同じ欄に混ぜると、呼び手はどちら向きの変化かを読めなくなります

#### どちらの計画も

- **`confirmationRequired` は、変化がある計画で true です**。計画は自分を適用しない。適用は別の資格ある操作であり、実行時の起動も別です。**変化しない計画（既に選択されているプラグインへの enable）では false になります**——適用すべき変化が無いためです
- `additional[]`・`unresolved[]`・`reasons[]` は、Resolverと同じ語彙で返ります。**同じ宣言が、どの入口から見ても同じ答えになる**規則は、計画でも保たれます
  **私が install の応答で実測した値**（**2026-12-10、main**）：
  ```json
  "additional": ["tei.memo.store"],
  "candidates": ["tei.memo.store"]
  ```
  **`additional[]` は、install で解決に新しく加わるプラグイン（パッケージ自身と、
  その依存・能力要求の答え）を名指します。** **`candidates[]` は、計画が比較した
  候補の集合です。** **いずれも `id` の並びであり、Resolver が返す語彙と同じです。**
### 計画の事実集合を、適用の前に照合する（2026-12-13）

`plugin-plan` の計画は `snapshot` に「その計画を作った事実」を持ちます。適用側は、**適用する前にその事実が今も同じか**を `plugin-plan-recheck` で確かめます。

```bash
# 1. 計画を作り、保存する
tei plugin-plan -workspace <作業領域> -environment development \
  -action disable -plugin <プラグインID> > plan.json

# 2. 適用の前に、記録した事実が今も同じかを照合する
tei plugin-plan-recheck -workspace <作業領域> -plan plan.json
```

- **答えは `matches` と `moved[]` です。** `moved[]` の各行は `field`・`recorded`・`current` を持ち、**どの事実が・何から何へ動いたか**を読めます
- **比べる語は閉じた集合**です（`settings-version`・`declaration-fingerprint`・`source-fingerprint`・`plugin-lock-fingerprint`・`permission`、そして install の計画なら `incoming-definition-fingerprint`・`incoming-artifact-digest`・`incoming-trust-signature`・`incoming-trust-publisher`・`incoming-trust-key-fingerprint`・`incoming-trust-key-binding`・`incoming-trust-revocation-asked`）。並びは決まっているので、同じ記録と同じ現在の事実からは毎回同じ答えが出ます
- **移動は拒否ではありません。** 事実が動いても応答は `ok:true` のまま返り、`matches:false` と `moved[]` で「適用すると危うい理由」を示します
- **計画自身の `digest` が一致しない記録は拒否されます**（`INVALID_PLAN_DIGEST`）。計画として作られたものではないものを照合すると、事実を比べる対象が別物になるためです
- **install の計画を照合するときは、同じ `-package` と信頼材料を渡します。** 渡さなければ `INVALID_ARGUMENT` であり、**入力の問題です**（「動いていない」ではありません）
- **`matches:true` は適用の許可ではありません。** `notEstablished[]` に `apply`・`permission-grant`・`runtime-authority`・`consumer-adoption`・`install-or-enable` が並びます。**適用は別の資格ある操作**です

**私は main で実測しました**: 同じ事実では `matches:true`・`moved:[]`、Workspaceのmanifestが動いた後は `matches:false` で `moved[]` に `source-fingerprint`（`recorded` と `current` の両方つき）、`digest` を書き換えた記録は `INVALID_PLAN_DIGEST`、`-package` を省いた install の照合は `INVALID_ARGUMENT` でした。
- **事実の出所も記録されます。** `sourceFingerprint` は**一つの欄で2つの出所**（Workspace manifest の digest と、渡した Source Index の digest）を運びます。そこで計画は `sourceFingerprintProvenance`（`manifest`／`source-index`）を記録し、update は `targetLockFingerprint`（diff を支える二つ目の lock）も記録します
- **照合は記録が名指す入力を要求します。** 記録が `source-index` なら `-source-index` を、`manifest` なら `-source-index` を**拒否**します（別の事実を比べることになるため）。記録が target lock を持つなら `-target-lock` を要求します。**どれも欠落は `INVALID_ARGUMENT` であり、移動ではありません**——代用は「動いていないものを動いた」と「動いたものを動いていない」の両方を生みます

**私は main で実測しました**: manifest の記録に `-source-index` を渡すと `INVALID_ARGUMENT`（「do not pass -source-index, which would compare a different fact」）、index の記録に index を渡さないと `INVALID_ARGUMENT`（「recheck requires -source-index」）、記録の出所をそのまま渡すと `matches:true` で `checked[]` に `source-fingerprint-provenance`、二つの lock の記録に `-target-lock` を渡さないと `INVALID_ARGUMENT`、両方渡すと `matches:true` で `checked[]` に `target-lock-fingerprint` が並びます。
### 製品経路の現在地（2026-12-08）

能力依存と任意依存は、**入口ごとに別の規則ではなく、Resolverの規則一つを全入口が共有する**形で製品経路に入っています。

- **`plugin-resolve`**: 環境が選んだプラグインの能力要求だけを解決します（選ばれていないプラグインの要求は、この環境の依存ではありません）。`-diagnostic-candidates` を付けると、選択された各プラグインの任意依存が `optionalDependencies` に出ます。満たされているか、満たされた場合に何が得られるかを呼び手が読めます  **旗を付けると応答は `mode: unvalidated-candidates` になり、`ok` は false で
  `error.code` は `UNVALIDATED_CANDIDATES` を返します**（**diagnostic であり、
  検証も実行の承認もされていないことを、封筒自体が名指すためです**）。
  **私は `optional` の任意依存を宣言するプラグインを環境が選ぶ Workspace で実測しました**（**2026-12-10、main**）:

  ```json
  "mode": "unvalidated-candidates",
  "ok": false,
  "result": {
    "optionalDependencies": [{
      "plugin": "tei.diag.opt", "version": "1.0.0",
      "optional": [{"capability": "editor-intelligence editor.absent",
                     "satisfied": false, "gain": []}],
      "satisfiedCount": 0, "unsatisfiedCount": 1
    }]
  }
  ```

  **選択されたプラグインの任意依存が `satisfied` と `gain` 付きで現れる、という主張どおりです。**
  **旗なしの通常の resolve は `ok: true` で解決だけを返し、`optionalDependencies` は付きません。**
  **`-diagnostic-candidates` と `-plugin-lock` の併用もできます**
  （**私は Lock を作った Workspace で実測しました**——**`mode: unvalidated-candidates` で
  `UNVALIDATED_CANDIDATES` を返し、Lock 経由の解決も同じ封筒で返ります**）。
  **Lock を渡した場合は Lock に記録された解決が候補に入ります**。
  **`result.workspaceValidated` は、diagnostic モードでは常に false になります**
  （**私は `validate` を先に通した Workspace でも false を受け取りました**——
  **diagnostic モードは validate を再実行しないため、この欄は「この応答の中で検証されたか」の
  報告であり、true になる条件は現行実装ではありません**）。
  **validate は別途 `tei validate` で実行してください。**
- **`plugin-lock`**: 作成も再発行も、Lockを作ったのと同じ解決で行われます。能力依存を含むLockは、解決が同じなら生き残ります。**生成pinの扱いは、経路によって2つに分かれます**（**私は main で両方を実測しました**）:**(A) CLI の `-out`（`<workspace>/.tei/plugin-lock.json` を書く唯一の入口）は、`formatVersion 4` の Lock なら生成pin（`generators`・`generationInputs`）と未知の最上位欄を保ったまま再発行します**（**実測: v4 に3つを注入して `-out` を再実行し、3つとも保持・`ok=true`**）。**`formatVersion 2`・`3` の Lock に生成pinが在る場合は `plugin lock format N cannot contain generation pins` で拒否され、既存ファイルは無変更で残ります**。**(B) ライブラリの再発行（`plugin.ReissueLock`・`ReissueLockScoped`）に `Sources` を渡さない場合、生成pinを持つ Lock は拒否されます**（**実測: `plugin lock has 1 generator and 0 generation input pins that cannot be verified without their Sources`。pin の無い Lock は同じ条件で成功**）。**ただしこの経路は CLI からは呼ばれません**——**`plugin-lock` に既存ロックを指定する `-plugin-lock` は引数の検査で拒否され**（**実測: `plugin-lock does not accept -plugin-lock`**）、**ADR-0050 も「再発行するライブラリ関数があっても、この入口からは呼ばれません」と述べています**。**さらに、`GenerationPinSource` を実装する型は本番コードにありません**（**テスト用の `internal/plugin/lock_reissue_test.go` の `pinSources` だけです**。**私は `GeneratorSource`・`GenerationInput` のメソッド定義を全数検索して確認しました**）。**つまり `Sources` を非 nil で渡す再発行は、テスト以外では一度も走りません。**
- **`plugin-plan`**: 計画が見る環境の構成も、同じ解決から来ます。閉じた動作集合は7語で、`enable` と `install` が加わりました。install は `-package` で渡したパッケージを検証しその計画を返し、enable は既に選択されている場合、`reasons[]` に `env-not-selected` を載せて変化しないことを報告します
- **`plugin-package-adoption`**: 導入可否の判断も同じ解決で行われます。誰も満たせない要求は Resolverの診断を伴って拒否され、**満たされない任意要求は導入を妨げません**
- **`plugin-dependency-closure`**: 能力要求も同じ幅優先 walk で辿ります。誰も満たせない要求は Resolver自身のコード付きで `missing` に現れ、任意要求は missing になりません
- **`plugin-runtime-plan`**: **Lock を必須とするため再解決しません**（`BuildPlan` が `ResolveEnvironmentWithLock` を呼ぶ）。意味では同じ解決ですが、それは Lock に記録されたものです
- **`plugin-dependency-coupling`**: 解決された依存の結合の大きさを測る投影です。能力要求は `unresolvedRows[]` に現れ、`capability-requirement-declaration` と `alternative-provider-availability` が `notEstablished[]` に並びます
- **`plugin-candidate-set`**: 能力要求の候補を返し、複数の実装が提供するときは `ambiguous: true` を名指します

**同じ宣言が、どの入口から見ても同じ答えになります。** 入口ごとに規則がずれていたら、作者はどれを信じて書けばよいかわからない。

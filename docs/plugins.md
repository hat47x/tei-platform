# プラグインと配布一式

> **構成に関する判断**：[ADR-0032](../plan/adr/0032-composition-kernel-replacement.md)は契約中心の合成を扱います。後続の[ADR-0043](../plan/adr/0043-target-native-artifacts-without-tei-host.md)により、TEI独自の共通Hostの構築は前提から外れました。この文書の固定された`CapabilityKind`、既存のPlugin実行・固定機構、`Host`という実装名は現行実装・参照経路の説明です。
>
> `internal/composition/`の試作を、すべての成果物に必須の本番実行基盤とはみなしません。既存の権限・副作用・結果伝播の検証証拠は、その接続範囲に限って有効です。


TEIでは、プラグインを業務上の意味を表す最小単位とはせず、**機能の実装を配布する単位**として扱います。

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

- `DialectRegistry` から `postgres` / `sqlite` / `mysql` を取得できます。
- 各 adapter は `PlaceholderStyle` / `PhysicalType` / `Select` / `Insert` / `Update` / `Delete` を提供し、アプリケーションは具象SQLに依存せずに実行計画を組み立てられます。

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

`notEstablished[]`は、このコマンドが**言っていないこと**を毎回列挙します。現時点では、構築が実行されたこと、申告Sourceと実Build入力の対応、公開・出所、Publisherの署名、契約の意味的な適合、Consumerの採用、実行権限、導入・有効化のいずれも含みません。`verified:true`は「これらの資格を持つ」という意味ではありません。

依存関係と版の互換は、このコマンドでは解決しません。パッケージの`requires`は宣言として結果に写すだけです。実際に選べるかは`tei plugin-resolve`と`tei plugin-plan`の既存の解決結果で確認してください。**この二つを混ぜないこと**が、配布物の受け取りと実行時選択を別の資格として保つ境界です。

### 配布されたパッケージを、自分の環境へ導入できるか確かめる

バイト列が正規でも、そのパッケージを自分の環境へ導入できるとは限りません。`plugin-package-adoption`は、**そのパッケージをCatalogへ足したら既存のResolverがまだ解決するか**と、**環境がそのパッケージの宣言する権限を既に付与しているか**を、読取り専用で返します。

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


### 採用する前に、何が宣言されているかを探す

外部作者のプラグインを含め、どのプラグインが何を宣言しているかを探す入口が`plugin-catalog-search`です。**探すのは宣言であり、その環境で選ばれるかではありません。** 選択は`plugin-resolve`、変更計画は`plugin-plan`の責務のままです。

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

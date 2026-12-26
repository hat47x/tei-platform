# 非機能要件からのアプリケーション・インフラ構成 参照スライス

一つの固定した非機能要件シートから、決定的な構成案・構成図・対象別の生成物を作り、既存のインフラ資産を読み戻す参照実装です。**製品の実行基盤ではなく、参照スライスです。** 配置の判定・生成の成功・取り込みの結果を、受理済みの意味、測定済みの非機能性能、配備の成立、実行権限のいずれにも昇格させません。

対象と到達点の整理は[設計文書](../../plan/design/INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md)を正とし、この README はこのスライスが実際に何を読み・何を書くかだけを述べます。

## 実行する

```bash
go run ./tools/reference-infrastructure-composition plan \
  -sheet examples/infrastructure-composition/sheets/order-entry.sheet.json \
  -out /tmp/plan.json

go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/plan.json -format mermaid -out /tmp/infra.mmd

go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/plan.json -format svg -out /tmp/infra.svg

go run ./tools/reference-infrastructure-composition generate \
  -plan /tmp/plan.json -target aws -generator terraform -out /tmp/infra-tf

go run ./tools/reference-infrastructure-composition generate \
  -plan /tmp/plan.json -target aws -generator pulumi -out /tmp/infra-pulumi

go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.json \
  -out /tmp/legacy-observation.json

# YAML形式のCloudFormationテンプレートも同じ写像で読む
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.yaml

go run ./tools/reference-infrastructure-composition reconcile \
  -plan /tmp/plan.json -observation /tmp/legacy-observation.json -target aws

# 複数の保存元を一度に比べる（-observation は繰り返せる）
go run ./tools/reference-infrastructure-composition import \
  -format terraform-state \
  -file examples/infrastructure-composition/existing/terraform/state.json \
  -out /tmp/state-observation.json
go run ./tools/reference-infrastructure-composition reconcile \
  -plan /tmp/plan.json \
  -observation /tmp/legacy-observation.json \
  -observation /tmp/state-observation.json \
  -target aws

# Kubernetesマニフェスト（複数文書YAML）も読む
go run ./tools/reference-infrastructure-composition import \
  -format kubernetes-manifests \
  -file examples/infrastructure-composition/existing/kubernetes/manifests.yaml

# Docker Composeの宣言キーも読む
go run ./tools/reference-infrastructure-composition import \
  -format docker-compose \
  -file examples/infrastructure-composition/existing/compose/docker-compose.yaml

# Terraformの計画（terraform show -json の plan）も読む
go run ./tools/reference-infrastructure-composition import \
  -format terraform-plan \
  -file examples/infrastructure-composition/existing/terraform/plan.json

# TEIの環境がこの群を選んでいるかを、各コマンドで確かめる
go run ./tools/reference-infrastructure-composition generate \
  -plan /tmp/plan.json -target aws -generator terraform -out /tmp/infra-tf \
  -workspace examples/infrastructure-composition -environment development

# 書き出した生成物を、record と importer で読み戻す
go run ./tools/reference-infrastructure-composition verify -out /tmp/infra-tf
```

出力はどの副コマンドも`tei.cli.infrastructure-composition/v0`の封筒で返します。成功は`ok:true`、拒否は`ok:false`と閉じた`error.code`です。生成は出力先へファイルと`record.json`を書き、**record が名指すファイルを読み戻して digest を照合した後**にだけ record を書きます。

`serve`は改行区切りJSONのプロセス入出力です。`describe`・`plan`・`diagram`・`generate`・`import`・`reconcile`を受け、同じ封筒を1行ずつ返します。`diagram`は要求の`target`で一つの対象に絞れます。このプロトコルはこのスライスのものであり、製品の通信規約を確定しません。

### TEIの宣言どおりに起動する（`invoke`）

```bash
go run ./tools/reference-infrastructure-composition invoke \
  -workspace examples/infrastructure-composition -environment development \
  -plugin tei.infra.composition.generators \
  -request examples/infrastructure-composition/requests/describe.json \
  -workdir .
```

`invoke`は、環境が選んだプラグインの定義から`runtime process`のコマンドと引数を読み、そのプロセスを一度だけ起動して`serve`形式の要求を一つ送ります。**環境が選んだプラグインが群の単位（対象・生成器・取込み器）である場合、`capability-candidate`の投影からdispatch metadata（contractId/version/fingerprint・provider identity・operation・request/result schema・payload digest）を作り、要求へ添えて送ります。hostはoperationが候補の宣言するoperation集合と一致しなければ`CAPABILITY_OPERATION_NOT_PROJECTED`で送信前に拒否します（`describe`はプロトコル発見でありContract operationに含めない）。プラグインは受け取った実bytesからpayload digestを再計算し、不一致は`CAPABILITY_PAYLOAD_DIGEST_MISMATCH`、operation不一致は`CAPABILITY_OPERATION_MISMATCH`で拒否します。echoは未知fieldを拒否し、全field（非主張リストを含む）を比較し、欠落・差分は`CAPABILITY_ECHO_MISSING`/`CAPABILITY_ECHO_MISMATCH`です。digestの正規化は「objectを`UseNumber`で読み、重複keyは最後の出現、`encoding/json`でcompact」であり、payload digestは要求objectの`capability.payloadSha256`を空にしたbytesを覆います。**このechoが言うのはidentity metadataが輸送中に変わらなかったことだけであり、Conformance Evidence・実行権限・意味の受理ではありません。選択は`internal/plugin`の解決結果で確認し、`runtime builtin`のプラグインや、`sandbox required`を宣言していないプロセスは拒否します。応答の`ok:false`はプラグインのコードをそのまま返し、このツールが新しい拒否コードを作りません。**この参照輸送はプロセスのsandboxを適用・検証せず、実行権限・Grantも扱いません。** `sandbox required`の確認はOS隔離の適用ではなく、失敗時のstderrは先頭行の短縮であってredactionではありません。 一度の起動で一往復だけを行い、再試行しません。`-workdir`を省略すると、起動元の現在ディレクトリでプロセスを開始します。

`TestSelectedPluginsHandOffTheTypedPlan` は、参照 Workspace が選んだ二つの論理プラグインを別々の子プロセスとして呼びます。`targets` の `plan` 応答に入っていた Plan を作り直さず、`generators` の `generate` に渡します。シートの Web 台数を 2 から 5 に変えると、返された雛形の Web 台数も 2 から 5 に変わり、バッチは 1 のままであることを確認します。二つのプラグインは同じ `serve` 実装を使います。この試験は製品 Lock の照合、実行権限の付与、生成物の配備を行いません。

### 任意Capabilityの候補を導出する（`capability-candidate`）

```bash
go run ./tools/reference-infrastructure-composition capability-candidate \
  -workspace examples/infrastructure-composition -environment development
```

環境が選んだプラグインの宣言と群の表面から、unit family（対象プロファイル・生成器・取込み器）ごとのContract/Provider候補を**一方向に投影**します。返すのは`contractId`・`contractVersion`・`contractFingerprint`、`fingerprintScope`（`surface-description-only`。Contract meaningの完全な指紋ではない）、`operations`（そのunitが宣言するoperation集合）、request/result schema、tool scopeの`effect`（read-only/local-write）、provider（Plugin ID/version・宣言runtime・artifact digestの有無）、selection（environment）、`projectionSource`（選択済みプラグイン宣言と環境宣言のfingerprint。保存済み候補と宣言の差を比較できるが、消費時のstale拒否は未成立）、`notEstablished`（Contract meaningの指紋未確立・消費時のstale検出未成立・Conformance Evidence未発行・production dispatch plan未構築・invocation context slot未定義・Owner未採用・artifact digest未固定）です。**候補であり、production schema・`CapabilityKind`・Lock・Grant・実行権限のいずれも変更しません。** 選択されていない環境（例: `minimal`）は`CAPABILITY_PLUGIN_NOT_SELECTED`で拒否します。

### 既存資産から構成候補のドラフトを作る（`adopt`）

```bash
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.json \
  -out /tmp/legacy-observation.json
go run ./tools/reference-infrastructure-composition import \
  -format terraform-state \
  -file examples/infrastructure-composition/existing/terraform/state.json \
  -out /tmp/state-observation.json
go run ./tools/reference-infrastructure-composition adopt \
  -observation /tmp/legacy-observation.json \
  -observation /tmp/state-observation.json \
  -target aws
```

`adopt`は、取り込み済みの観測が持つ**区分と候補ID**を対象（aws/gcp/onprem）のドラフトにまとめます。区分は取り込み器の写像をそのまま使い、このコマンドは区分を選び直しません。ドラフトは`tei.infrastructure.adoption-draft/v0`で、`sources`（資産ファイルのformat・digest・asset数）、`categories`（区分ごとの候補ID）、`unresolvedCodes`、`notDerived`を持ちます。**要件・配置サービス・台数・同一性・設定・関係・現在性を導出せず、計画でも受理でもありません。`internal/adoption`の契約を置き換えません。** 未マップの資産は区分の候補にならず、取り込み器の`unresolved`に残ります。同じ観測の繰り返しは候補を増やさず、同じformat・digestの観測が異なるasset数を報告した場合は`ADOPT_OBSERVATION_CONFLICTING_PIN`、同数で資産のID/Type/Category/Originまたは未解決診断（Code/Subject/Reason）が異なる場合は`ADOPT_OBSERVATION_CONTENT_CONFLICT`で拒否します。順序とSource.Pathの相違は内容衝突としません。原典digestの構文不正・欠落は`ADOPT_OBSERVATION_UNREADABLE`です。原典の再読取り・真正性の検証は行いません。

## 何を読むか

### 非機能要件シート

入力は1枚のJSONで、`tei.infrastructure.nfr-sheet/v0`を名乗ります。未知の項目は拒否し、既定値で補いません。現在読むのは次の四つです。

| 区分 | 内容 |
| --- | --- |
| `components[]` | アプリケーションの処理単位。`kind`は`service`・`worker`・`scheduler`だけ |
| `stores[]` | 保存先。`kind`は`relational`・`object`・`cache`だけ |
| `requirements[]` | 非機能要件。`preferredTier`は`cost-tier`だけが読む構造化フィールド（`usage-based`・`capital`・`reserved`）。`category`は`availability`・`data-residency`・`secret-storage`・`throughput`・`observability`・`audit-retention`・`backup`・`latency`・`security-compliance`・`capacity`・`cost-tier`だけ |
| `requiredTargets[]` | 必ず成立させたい対象。空なら拒否する。**このスライスは対象を選ばない** |

要件の`statement`は散文です。数値が要る区分では、書かれた値を読みます（`throughput`と`capacity`は数値、`latency`は`ms`が付く値）。数値が無ければ推測せず`unresolved`にします。`observability`・`audit-retention`・`backup`・`security-compliance`は仕組みの宣言だけを見ます。`cost-tier`は散文を解析せず、`preferredTier`と宣言された課金モデルだけを比べます。**計画の`summary`は`targets[]`の四値の数え上げであり、独立した判定ではありません。****監査記録の保存先・保持期間、backupの復旧目標の実値、暗号化の方式はこのスライスでは扱いません。**

### 対象の宣言表

`aws`・`gcp`・`onprem`の三つは**コード内の宣言表**です。表が持つのは、配置に使う仕組みと、その仕組みが宣言する上限だけであり、観測ではありません。

| 対象 | 可用性の仕組み / 宣言値 | 秘密情報 | スループットの仮定 | ラテンシの仮定 | 容量の仮定 | 課金モデル | セキュリティ | 可観測性 | 監査保持 | バックアップ |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `aws` | multi-availability-zone / 99.99% | managed | 500 rps/service | 50 ms/service | 100 instances/service | usage-based | managed-encryption-at-rest | cloudwatch-otel-managed | managed-log-retention | managed-backup |
| `gcp` | multi-zone-regional / 99.95% | managed | 400 rps/service | 60 ms/service | 100 instances/service | usage-based | managed-encryption-at-rest | cloud-observability-managed | managed-log-retention | managed-backup |
| `onprem` | **未宣言** | **外部 vault が必要（未宣言）** | 100 rps/service | 20 ms/service | 20 instances/service | capital | **外部鍵管理が必要（未宣言）** | **外部可観測基盤が必要（未宣言）** | **外部アーカイブが必要（未宣言）** | **外部バックアップが必要（未宣言）** |

`onprem`は可用性の仕組みも秘密情報の置き場所も宣言しません。そのため、それらを求める要件は`unsatisfied`ではなく`unresolved`になります。**宣言が無いことを「満たせない」と読み替えない**ための区別です。

## 判定の語

一つの対象に対する一つの要件の答えは、`satisfied`・`unsatisfied`・`unsupported`・`unresolved`の四値だけです。判定は`measured:false`と`basis`（`profile-declared-availability-tier`など）を伴い、**測定値ではありません**。対象全体の判定は要件の最悪値です。

## 生成する

生成は`-target`と`-generator`を**呼び手が明示**します。既定値も自動選択もありません。組の外は`GENERATOR_TARGET_NOT_APPLICABLE`、未評価の対象は`TARGET_NOT_IN_PLAN`、`unsatisfied`の対象は`GENERATION_TARGET_UNSATISFIED`で拒否します。

| 対象 | 生成するもの | 主な未確立 |
| --- | --- | --- |
| `aws` | `cloudformation/aws.template.json` | AWS CloudFormationの`validate-template`、資源間参照・IAM・ネットワーク、配備 |
| `aws` | `cdk/app.ts`・`bin/app.ts`・`cdk.json`等 | constructの配線と生成物ごとの`cdk synth`（代表fixtureのsynth成功は個別生成物のsynth受理ではない） |
| `aws` | `pulumi/index.ts`・`package.json`・`Pulumi.yaml` | `pulumi up`、資源宣言 |
| `aws` | `terraform/main.tf`・`terraform/variables.tf` | 状態・backend、`plan`/`apply`、providerでの実行 |
| `gcp` | `terraform/main.tf`・`terraform/variables.tf` | 同上 |
| `onprem` | `onprem/deploy-plan.yaml` | ホスト割当、unit内容、vault、backup |

生成物は**配置の骨格**です。planが持つ事実（プロファイルが選んだサービス種別、宣言した台数、relationalのengine名、宣言されたmulti-AZ）だけを書き、足りない必須属性は`# not derived:`のコメントと`variables.tf`の変数、`record.json`の`notEstablished`に列挙します。**生成はビルドでも配備でもありません。**

**外部ツールでの確認（2026-12-09、この環境で実行）。** 生成したTerraform（`aws`・`gcp`）は`terraform fmt -check`と`terraform validate`（Terraform v1.17.3、`init -backend=false`の後）を通りました。order-entryシートに加え、**全プロファイルサービス（service・worker・scheduler・relational・object・cache）を網羅するシート**でも同様に通りました。生成したCloudFormationは`cfn-lint` 1.62.0で指摘0件でした。生成したCDKアプリはTypeScript 7.0.2とaws-cdk-lib 2.278.0で`tsc --noEmit`を通りました。生成したCDKプロジェクトはCDK CLI 2.1149.0で**代表fixtureの`cdk synth`**に成功しました（合成結果は`CDKMetadata`のみで、配置資源は宣言していない）。この成功は生成物ごとのsynth受理ではなく、各生成記録は`app-is-not-synthesized`を天井として維持します。生成したPulumiプログラムはTypeScript 7.0.2と`@pulumi/pulumi` 3.279.0・`@pulumi/aws` 7.56.0で`tsc --noEmit`を通りました。生成したPulumiプロジェクトはPulumi CLI v3.279.0の**代表fixtureの`pulumi preview`**（ローカルbackend、`npm install`後）を通りました（資源を宣言していないため provider 登録のみ。`pulumi up`は未実施）。この成功は生成物ごとのpreview受理ではなく、各生成記録は`program-is-not-previewed`を天井として維持します。**この確認が言うのは構文・型・スキーマ水準の受理だけであり、配備可能性・意味の適合・IAM/ネットワークの妥当性ではありません。** `aws cloudformation validate-template`、`pulumi up`、`terraform plan`/`apply`、実providerでの実行は未実施です。生成CDKは空テンプレートを合成するだけで、配置資源を宣言していません。

`record.json`は`planFingerprint`・`targetVerdict`・`generator`・各ファイルの`sha256`・`notEstablished`・`authorityLimits`を持ちます。同じplanから作った複数の生成物は同じ`planFingerprint`を名指します。

### 書き出した生成物を読み戻す

`verify -out <生成先>`は、`record.json`が名指す各ファイルを読み、digestを照合します。読めたが一致しない場合は`verified:false`と`mismatches[]`を返し、拒否（`ok:false`）とは区別します。CloudFormationとTerraformでは、生成物を対応するimporterでもう一度読み、**写せる区分だけ**の資産数と`unresolved`のコードを返します。**この読み戻しは生成物の意味の証明ではなく、記録とバイト列・importerの写像の一致だけを言います。** 記録の`notEstablished`は変わりません。

## 取り込む

既存資産は**保存されたローカルファイル**だけを読み、観測を返します。元ファイルは書き換えません。観測は`assets[]`と`unresolved[]`を持ち、`authorityLimits`を必ず伴います。

| 形式 | 写すもの | 写さないもの |
| --- | --- | --- |
| `cloudformation` | JSONまたはYAMLテンプレートの`Resources`の論理IDと型（既知の型だけ区分へ写す） | Properties・Parameters・Mappings・Conditions・Outputs |
| `terraform` | 行単位の部分集合。`resource "TYPE" "NAME"`と既知の型、`module "NAME"`の識別子（`module.<name>`） | 属性値・参照式・入れ子block。`provider`・`data`等は`IMPORT_CONSTRUCT_NOT_MAPPED`、moduleのsourceと展開先は`IMPORT_MODULE_SOURCE_NOT_READ` |
| `terraform-state` | `terraform show -json`の`values`にあるmoduleとresourceのaddress・mode・type | 属性値・sensitive値・依存・outputs・providerメタデータ。`data` modeは資産ではなく`IMPORT_STATE_DATA_SOURCE_NOT_ASSET` |
| `terraform-plan` | `terraform show -json`のplanにある`planned_values`のmoduleとresource、および`resource_changes`のaction | 計画されたactionは意図であり資産ではない（`IMPORT_PLAN_ACTION_NOT_COMPARED`）。差分・outputs・依存・providerメタデータは読まない |
| `kubernetes-manifests` | 複数文書YAMLの`kind`と`metadata.name`（既知のkindだけ区分へ）。`kind: List`は`items`を展開する（深さ上限4） | `spec`・labels・containers・env・volumes・ingress rules・annotations。未知のkindは`IMPORT_KIND_NOT_MAPPED`、空のList・深すぎる入れ子・重複ID・namespaceをまたぐ同名衝突（`IMPORT_MANIFEST_NAMESPACE_COLLISION`）も名指しで残す |
| `docker-compose` | `services`・`networks`・`secrets`・`volumes`の宣言キー（`service.<name>`等のIDへ。services=compute、networks=network、secrets=secret） | images・ports・environment・build・deploy・healthcheck・dependency graph・extension。volumesは区分を推測せず`IMPORT_COMPOSE_VOLUME_ROLE_NOT_DERIVED`に残す。非scalarキーは`IMPORT_COMPOSE_KEY_NOT_SCALAR`、重複キーは`IMPORT_COMPOSE_DUPLICATE_ID` |
| `onprem-inventory` | `hosts[]`の`name`と`role`だけ | site・サイジング・到達性・所有 |

未知の型・役割は落とさず、**空の区分のまま`unresolved`に名前を残します**。`import`の成功は権威の移転でも、既存資産がTEIの意味へ受理されたことでもありません。**Helmの`values.yaml`は構成値であり資産の宣言ではないため、取込み器にしません**（レンダリング済みマニフェストは`kubernetes-manifests`で読めます）。**取込みの識別子は局所的な観測です。** Kubernetesの`kind`と`name`、Composeの宣言キー、Terraformの行指向subset、CloudFormationのlogical IDは、資産の完全な同一性・namespace・scope・現在性を証明しません。重複・非scalarキー・namespace衝突は`unresolved`で名指しし、黙って統合しません。

### 計画と既存資産を突き合わせる

`reconcile`は、計画の対象と、保存済みの観測を**区分だけで**突き合わせます。`-observation`は繰り返せ、複数の保存元（CloudFormationとTerraform状態など）を一度に比べられます。各配置は`candidate`（同じ区分の資産が観測にある）・`absent`（観測のバイト列にその区分が無い）のどちらかであり、`present`とは言いません。**同じ区分の資産が、その配置を実際に担っているかは比較しない**ため、`notCompared`に明記します。候補のIDは区分ごとの観測の和集合で、同一区分の同名IDは表示上の一候補にまとめます。別区分の同名IDは消しません。資産の同一性や件数は確定せず、**どのファイル由来かは比較しません**（`candidate-asset-to-observation-provenance`）。観測にあって計画が使わない区分の資産と、区分の無い資産は`unmappedAssets`に残します。

`absent`は保存されたバイト列に無いことであり、環境に無いことの証明ではありません。`reconcile`は計画も観測も変更しません。

## 何を確かめたか

`go test -count=1 ./tools/reference-infrastructure-composition`で確かめたのは次です（実クラウド・実配備は未実施）。

- 三つの対象の判定値と、`unsatisfied`と`unresolved`を混ぜないこと
- Mermaid・DOT・ASCII・SVGが同じplanから同じbytesを出し、planのfingerprintが読み元のパスに依存しないこと。`-target`は一つの対象だけを描き、計画全体のfingerprintを保つこと
- 六つの組の生成と、組の外・未評価・`unsatisfied`の拒否
- 生成したCloudFormationを読み戻すと、写した4資源だけが写り、未写の型が現れないこと
- 既存のCloudFormation・Terraform（設定・`show -json`の状態・計画）・Kubernetesマニフェスト・Docker Compose・オンプレ台帳が、未知の型・構文・役割・kind・mode・actionを`unresolved`に残すこと。Terraformの`module`は`module.<name>`の識別子だけを資産として読み、sourceと展開先を読まないこと
- `reconcile`が区分だけで`candidate`・`absent`を返し、同一性・設定・関係を`notCompared`に残すこと
- `-workspace`/`-environment`を渡したとき、TEIの解決結果で群の選択を確かめ、`minimal`のような未選択の環境を拒否すること
- `invoke`が環境の選択と宣言された`runtime process`からプロセスを起動し、`describe`の応答とプラグイン自身の拒否をそのまま運ぶこと。`sandbox required`の無いプロセスを起動しないこと
- `invoke`が群の単位には`capability-candidate`のdispatch metadataを添え、プラグインのechoと照合する。echo欠落・差分を拒否し、echoをConformance EvidenceやRuntime Authorityと読まないこと
- `verify`がrecordのdigest照合とimporterの写像を分けて返し、変更・欠落を`verified:false`として報告すること
- `capability-candidate`がEnvironmentの選択と宣言runtimeからunit familyごとのContract/Provider候補を一方向投影し、絶対パスを含めず決定的に返すこと。projection元の宣言fingerprintを`projectionSource`として返し、環境や宣言が変わればpinが変わること。未選択環境・未知環境の拒否と、artifact digest・Conformance Evidence等の未確立の列挙
- `cost-tier`が`preferredTier`と宣言された課金モデルの比較だけを行い、`preferredTier`が無ければ推測せず`unresolved`にすること
- `docker-compose`が`services`・`networks`・`secrets`の宣言キーを区分へ写し、`volumes`は区分を推測せず名指しで残すこと
- `adopt`が既存資産の観測から区分候補のドラフトを作り、要件・配置・計画を持たないこと（`planFingerprint`・`requirements`・`placements`がJSONに存在しない）。複数観測の和集合・候補IDの決定的順序・未知targetの拒否
- 出力ファイルを読み戻してdigestを照合してから`record.json`を書くこと
- 生成Terraformの`var.`参照が`variables.tf`に宣言されていること、providerが受け付ける名前の形、`terraform fmt`の整列
- 生成CDKアプリの型検査で通った形（imports・interface・stackの継承・全配置の列挙）と、記録が`cdk synth`を天井として残すこと
- 生成Pulumiプログラムの型検査で通った形（imports・配置・SDKの資源クラス参照）と、記録が`pulumi preview`を天井として残すこと

**外部ツールでの確認（2026-12-09、この環境で実行）:** Terraform v1.17.3の`fmt -check`と`validate`（`init -backend=false`後）が`aws`・`gcp`双方で成功し、`cfn-lint` 1.62.0が生成CloudFormationに指摘0件でした。この確認が言うのは構文・スキーマ水準の受理だけです。

## 何を確かめていないか

- 実AWS・実GCP・実オンプレ環境への適用、`aws cloudformation validate-template`・生成物ごとの`cdk synth`・`terraform plan`/`apply`の成功
- 生成した骨格が配備可能なこと、資源間の参照・IAM・ネットワーク・秘密情報の配線
- 参照スライスの外での実行、既存資産の現在性・完全性、取り込みの意味受理
- 可用性・スループットの実測。判定は宣言表の値だけに基づく

## 任意プラグイン群としての位置づけ

このスライスは`describe`で、対象・生成器・取り込み器・図形式の一覧を返します。呼び手はその中から**明示的に**組を選び、無い組は拒否されます。**暗黙の代替はしません。**

`-workspace`と`-environment`を両方渡すと、各コマンドは**TEI自身のプラグイン解決**（`internal/plugin`の`ResolveEnvironment`）で、その環境が群のプラグインを選んでいるかを確かめます。選ばれていない群を使うと`SELECTION_GROUP_NOT_SELECTED`で拒否し、片方だけを渡すと`SELECTION_INCOMPLETE`で拒否します。どちらも渡さなければ、単独利用として選択検査をしません。**この検査は選択の確認であり、実行権限でも配備の許可でもありません。**

TEIの側では、[`examples/infrastructure-composition/`](../../examples/infrastructure-composition/README.md)が三つの`runtime process`プラグインと一つの`bundle`を宣言し、`development`環境がbundleを選び、`minimal`環境は何も選びません。`development`では三つの群を使え、`minimal`では三つとも`SELECTION_GROUP_NOT_SELECTED`になります。`invoke`は`development`の解決結果と宣言されたruntimeから実際にプラグインを起動できるため、**作業領域の宣言が実行の入口になっています**。ただしこれは参照輸送であり、sandboxの適用・Grant・製品の実行権限は持ちません。**TEIの製品実行時がこの群を呼ぶことは未実装**です。現在の`CapabilityKind`は閉じた七値であり、生成・取り込みを指す種別が無いため、製品側の接続には種別の追加か既存の汎用呼出しへの接続が必要です。追加判断は[設計文書](../../plan/design/INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md)の「未実装」に分けてあります。

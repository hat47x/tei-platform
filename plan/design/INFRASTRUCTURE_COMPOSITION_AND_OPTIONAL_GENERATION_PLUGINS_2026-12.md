# 非機能要件からのアプリケーション・インフラ構成と任意生成プラグイン群（2026-12）

- **状態:** 設計と参照実装。実装したのは[`tools/reference-infrastructure-composition/`](../../tools/reference-infrastructure-composition/README.md)の参照スライスと、[`examples/infrastructure-composition/`](../../examples/infrastructure-composition/README.md)の作業領域宣言だけである。**mainへ統合済み（PR #7988、merge commit 81297a582）。製品の実行時経路・配備・実クラウドには接続していない。**
- **対象:** 固定した非機能要件シートから構成案を作り、構成図と対象別の生成物を出し、既存のインフラ資産を読み戻す一連の境界。
- **関連:** RQ-005・RQ-006・RQ-019・RQ-021・RQ-024・RQ-029・RQ-037、[製品品質の層](../../docs/product-quality-architecture.md)、[ADR-0032](../adr/0032-composition-kernel-replacement.md)、[ADR-0033](../adr/0033-core-and-plugin-subprojects.md)、[任意Capability合成の設計候補](PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md)、[Plugin Management契約](PLUGIN_MANAGEMENT_CONTRACT_2026-11.md)、[既存資産からの段階取込み](STAGED_ADOPTION_FROM_EXISTING_ASSETS_2026-12.md)、[Capability Contract影響分析](INFRASTRUCTURE_COMPOSITION_CAPABILITY_CONTRACT_IMPACT_2026-12.md)。

## 1. 何を決め、何を決めないか

非機能要件（性能・可用性・データ所在・秘密情報など）は、業務の意味とは別の水準にある。TEIの現在の正本は、それを**環境のBinding・Provider・Realizationとして表せること**を求めるが（RQ-005）、表された配置が実際に要件を満たすかは別の問いである。

本稿が決めるのは次の三つだけである。

1. 非機能要件シートという**一つの入力**から、決定的な構成案を作る手順。
2. 対象（AWS・GCP・オンプレミス）ごとに、**宣言した配置の仕組みと、要件への答え（四値）**を返す境界。
3. 生成器と取り込み器を、**呼び手が明示的に選ぶ任意の単位**として扱い、選ばれなかった・成立しなかったときに暗黙の代替をしない規則。

決めないのは、実クラウドへの配備、生成物の意味・配備可能性（CloudFormation・Terraform・CDKの構文とスキーマは外部ツールで確認したが、配備はしていない）、既存資産の現在性、要件の実測、そして**TEIの実行時がこの群を呼ぶこと**である。後者は §7 の未実装に分けた。

## 2. 既存の正本と重複させないこと

このスライスは、次の既存の担当を置き換えない。**第二の正本を作らない**ために、読む対象と作る対象を分けた。

| 既存の担当 | 本稿の扱い |
| --- | --- |
| `internal/environment`の`database-instance`・Binding・機能 | 読まない。配置案はシートと宣言表だけから作る。DBの実接続は別の担当 |
| `internal/deployment`の配備意図（`application-start`など） | 生成物は配備意図を実行しない。`record.json`が「生成はビルドでも配備でもない」と明示する |
| `internal/resource`のsecret・network・filesystem Binding | 秘密の置き場所は宣言表の仕組み名まで。値・注入・更新は扱わない |
| `internal/externalanalysis`・`internal/adoption`の取込み | 同じ形（固定バイト・型付き中間・`unresolved`・権威限界）を踏襲する。第二の取込み契約は作らない |
| `internal/plugin`の`ResolveEnvironment` | 群の選択確認にだけ使う。第二の選択器を作らない。解決の拒否コードは書き換えない |
| `docs/product-quality-architecture.md`のQuality Envelope | 判定語を借りるが、新しい要件ID・固定の品質スキーマは作らない |
| [ADR-0032](../adr/0032-composition-kernel-replacement.md)のContract中心合成 | 本稿はCapabilityKindを増やさない。増やす判断は#951/#2044の担当 |

**取り込みの成功・生成の成功・配置の判定を、一つの真偽値へまとめない。** これは既存の取込み（[`docs/architecture.md`](../../docs/architecture.md)の「読み取りの成功は権威の移転ではない」）と同じ境界である。

## 3. 構成案の入力と答え

入力は1枚のJSON（`tei.infrastructure.nfr-sheet/v0`）で、`components[]`・`stores[]`・`requirements[]`・`requiredTargets[]`だけを読む。未知の項目・未知の種別・空の必須対象は拒否し、既定値で補わない。要件の`statement`は散文であり、数値が要る区分では書かれた値を読む（`throughput`と`capacity`は数値、`latency`は`ms`が付く値）。`cost-tier`は散文を解析せず、構造化フィールド`preferredTier`（`usage-based`・`capital`・`reserved`）を読む。**値が無ければ推測しない。**

一つの対象に対する一つの要件の答えは四値である。

| 答え | 意味 |
| --- | --- |
| `satisfied` | 対象の宣言表が、その要件に使う仕組みを宣言している |
| `unsatisfied` | 仕組みは宣言しているが、宣言した上限を要件が超える |
| `unsupported` | 宣言表にその要件の置き場所が無い |
| `unresolved` | シートの記述が足りない、または宣言表が仕組みを宣言していない。**推測で埋めない** |

判定は`measured:false`と`basis`（`profile-declared-availability-tier`など）を伴う。**これは測定値ではない。** 対象全体の答えは要件の最悪値であり、`unsatisfied`と`unresolved`を同じ扱いにしない。計画は`targets[]`に加えて`summary`（評価した対象数と四値の件数）を持ち、件数は`targets[]`の数え上げであって独立した判定ではない。

## 4. 対象の宣言表

`aws`・`gcp`・`onprem`はコード内の宣言表である。表が持つのは、配置に使う仕組みと、その仕組みが宣言する上限だけであり、観測ではない。

| 対象 | 可用性 | 秘密情報 | スループットの仮定 | ラテンシの仮定 | 容量の仮定 | 課金モデル | セキュリティ | 可観測性 | 監査保持 | バックアップ |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `aws` | multi-availability-zone / 99.99% | managed | 500 rps/service | 50 ms/service | 100 instances/service | usage-based | managed-encryption-at-rest | cloudwatch-otel-managed | managed-log-retention | managed-backup |
| `gcp` | multi-zone-regional / 99.95% | managed | 400 rps/service | 60 ms/service | 100 instances/service | usage-based | managed-encryption-at-rest | cloud-observability-managed | managed-log-retention | managed-backup |
| `onprem` | **未宣言** | **外部vaultが必要（未宣言）** | 100 rps/service | 20 ms/service | 20 instances/service | capital | **外部鍵管理が必要（未宣言）** | **外部可観測基盤が必要（未宣言）** | **外部アーカイブが必要（未宣言）** | **外部バックアップが必要（未宣言）** |

`onprem`が可用性の仕組みも秘密の置き場所も宣言しないのは、**宣言が無いことを「満たせない」と読み替えない**ためである。この二つの要件は`unresolved`に留まる。オンプレミスの可用性・秘密管理は案件ごとの運用宣言であり、このスライスが仮定してはならない。可観測性・監査保持・バックアップ・セキュリティも同じ扱いで、オンプレミスは外部の可観測基盤・アーカイブ・バックアップ・鍵管理を必要とするが、この表はその所在を宣言しないため`unresolved`になる。ラテンシは宣言した仮定（aws 50ms・gcp 60ms・onprem 20ms）との数値比較だけで、測定ではない。**可観測性の仕組み名は宣言であり、記録先・相関ID・Run IDのような記録契約はこのスライスが決めない。**

## 5. 任意の生成器・取り込み器

生成は`target`と`generator`を呼び手が明示する。既定値・自動選択・代替への切替は無い。組の外は`GENERATOR_TARGET_NOT_APPLICABLE`、計画が評価していない対象は`TARGET_NOT_IN_PLAN`、`unsatisfied`の対象は`GENERATION_TARGET_UNSATISFIED`で拒否する。

| 対象 | 生成器 | 出力 | 宣言する未確立 |
| --- | --- | --- | --- |
| `aws` | `cloudformation` | `cloudformation/aws.template.json` | AWS `validate-template`・資源間参照・IAM/ネットワーク・配備 |
| `aws` | `cdk` | `cdk/app.ts`・`bin/app.ts`・`cdk.json`等 | constructの配線と生成物ごとの`cdk synth`（代表fixtureのsynth成功は個別生成物の受理ではない） |
| `aws` | `pulumi` | `pulumi/index.ts`・`package.json`・`Pulumi.yaml` | `pulumi up`・資源宣言・生成物ごとの`pulumi preview`（代表fixtureのpreview成功は個別生成物の受理ではない） |
| `aws` | `terraform` | `terraform/main.tf`・`variables.tf` | 状態/backend・`plan`/`apply`・providerでの実行 |
| `gcp` | `terraform` | 同上 | 同上 |
| `onprem` | `onprem-manifest` | `onprem/deploy-plan.yaml` | ホスト割当・unit内容・vault・backup |

生成物は**配置の骨格**である。計画が持つ事実（宣言表が選んだサービス種別、宣言した台数、relationalのengine名、宣言されたmulti-AZ）だけを書き、それ以外はコメントと`record.json`の`notEstablished`に列挙する。**生成はビルドでも配備でもない。** `record.json`は`planFingerprint`・`targetVerdict`・各ファイルの`sha256`を持ち、出力前に読み戻して照合する。

取り込みは保存されたローカルファイルだけを読む。

| 形式 | 写す | 写さない |
| --- | --- | --- |
| `cloudformation` | JSONまたはYAMLテンプレートの`Resources`の論理IDと型（既知の型だけ区分へ） | Properties・Parameters・Mappings・Conditions・Outputs |
| `terraform` | 行単位の部分集合。`resource "TYPE" "NAME"`と既知の型、`module "NAME"`の識別子（`module.<name>`） | 属性値・参照式・入れ子block。`provider`・`data`等は`IMPORT_CONSTRUCT_NOT_MAPPED`、moduleのsourceと展開先は`IMPORT_MODULE_SOURCE_NOT_READ` |
| `terraform-state` | `terraform show -json`の`values`にあるmoduleとresourceのaddress・mode・type | 属性値・sensitive値・依存・outputs・providerメタデータ。`data` modeは`IMPORT_STATE_DATA_SOURCE_NOT_ASSET` |
| `terraform-plan` | `terraform show -json`のplanにある`planned_values`のmoduleとresource、`resource_changes`のaction | 計画されたactionは意図であり資産ではない。差分・outputs・依存は読まない |
| `kubernetes-manifests` | 複数文書YAMLの`kind`と`metadata.name`（既知のkindだけ区分へ）。`kind: List`は`items`を深さ上限4まで展開する | `spec`・labels・containers・env・volumes・ingress rules・annotations。未知のkind・空List・深すぎる入れ子・重複IDは`unresolved`に名指しで残す |
| `docker-compose` | `services`・`networks`・`secrets`・`volumes`の宣言キー（services=compute、networks=network、secrets=secret） | images・ports・environment・build・deploy・healthcheck・dependency graph・extension。volumesは区分を推測せず`unresolved`に残す |
| `onprem-inventory` | `hosts[]`の`name`と`role` | site・サイジング・到達性・所有 |

未知の型・構文・役割は落とさず、**空の区分のまま`unresolved`に名前を残す。** 取り込みは権威の移転でも、既存資産がTEIの意味へ受理されたことでもない。**Helmの`values.yaml`は構成値であり資産の宣言ではないため、取込み器にしない。** キーを資産IDへ写すには値の意味を推測する必要があり、このスライスはそれをしない。既存のHelmチャートが宣言するKubernetes資産を読みたい場合は、レンダリング済みマニフェストを`kubernetes-manifests`で読む。

計画と観測の突き合わせ（`reconcile`）は**区分だけ**で行う。`-observation`は繰り返せ、複数の保存元を一度に比べられる。各配置は`candidate`（同じ区分の資産が観測にある）または`absent`（観測のバイト列に無い）であり、`present`とは言わない。同一性・設定・関係・現在性は`notCompared`に列挙する。候補IDは観測の和集合で、同じIDは一度だけ載るが、**どのファイル由来かは比較しない**（`candidate-asset-to-observation-provenance`）。`absence`は保存されたバイト列に無いことであり、環境に無いことの証明ではない。

**群の選択はTEIの解決結果で確かめる。** `-workspace`と`-environment`を渡したとき、各コマンドは`internal/plugin`の`ResolveEnvironment`でその環境が群のプラグインを選んでいるかを確認し、選ばれていない群を`SELECTION_GROUP_NOT_SELECTED`で拒否する。このスライスはプラグインを第二の規則で選ばない。**確認できるのは選択であり、実行権限・配備の許可ではない。**

**選択と宣言されたruntimeからの起動も参照輸送で確かめる。** `invoke`は、環境が選んだプラグインの定義から`runtime process`のコマンドと引数を読み、そのプロセスを一度起動して`serve`形式の要求を一つ送る。`runtime builtin`や`sandbox required`を宣言しないプロセスは拒否し、プラグインの`ok:false`はそのコードのまま返す。**この輸送はsandboxを適用・検証せず、Grant・実行権限も扱わない。** 宣言が実行の入口になることと、製品の実行権限が与えられたことは別である。

## 6. 決定性と来歴

- 構成案の`planFingerprint`は、読み元のパスを含めない。同じバイト列を別パスから読んだ二つの計画は同じ指紋になる（`TestPlanFingerprintIsStableAcrossPaths`）。
- Mermaid・DOT・ASCII・SVGは同じ計画から同じバイト列を出す（`TestDiagramIsDeterministic`）。SVGは描画器もネットワークも要らない単体文書である。対象の順序・配置の順序・ノードIDは計画の値から決まる。`-target`は一つの対象だけを描く表示の絞り込みであり、計画全体の`planFingerprint`を保つ（`TestPlanForTargetRestrictsOneDrawing`）。
- 生成は複数の組でも同じ`planFingerprint`を名指す（`TestGeneratedArtifactsShareOnePlanFingerprint`）。
- すべての公開出力は`authorityLimits`を持つ。

## 7. 現在地（実装・試験・未実装）

**実装（試験だけ）。** 次のテストが通る。実クラウド・実CDK・実配備は未実施。

- `TestTerraformVariablesCoverEveryReference`・`TestTerraformProviderNamesAreValidIdentifiers`・`TestTerraformAttributeAlignmentIsCanonical`・`TestTerraformRecordDoesNotClaimValidationIsMissing`：生成Terraformが外部実行で通った性質（変数参照の被覆、providerが受ける名前、`fmt`の整列、記録の天井）を、CIで再現できる形で固定する。
- `TestCDKAppShapeAndRecordCeiling`・`TestCDKAppListsEveryPlacement`・`TestCDKProjectFilesAndSynthCeiling`・`TestH04CDKGenerationKeepsPerArtifactSynthCeiling`：生成CDKアプリが型検査で通った形と全配置の列挙を固定し、記録が`cdk synth`を天井として残すことを確かめる。
- `TestPulumiProgramShapeAndRecordCeiling`・`TestPulumiProgramCoversEveryPlacementAndService`・`TestPulumiProjectFilesAreReadable`・`TestPulumiIsOnlyDeclaredForAWS`：生成Pulumiプログラムが型検査で通った形、SDKの資源クラス参照、プロジェクトファイル、AWS以外への拒否を固定する。
- `TestComposeFullCoverageSheet`・`TestTerraformCoversEveryProfileService`・`TestTerraformFullCoverageVariablesAreDeclared`：全コンポーネント種別・全store種別に対する配置と生成資源種別、外部validateで通った変数の宣言。

- `TestComposeOrderEntrySheet`・`TestComposePlanSummary`・`TestComposeStrictSheetSeparatesUnsatisfiedFromUnresolved`・`TestComposeObservabilityAndAuditCategories`・`TestComposeBackupCategory`・`TestComposeLatencyAndSecurityCategories`・`TestComposeCapacityCategory`・`TestComposeCostTierCategory`・`TestComposeCostTierWithoutPreferredTierIsUnresolved`・`TestComposeCostTierValidation`：三つの対象の四値と、`unsatisfied`と`unresolved`の区別、可観測性・監査保持・バックアップの宣言の有無。
- `TestASCIIDiagramOfOrderEntrySheet`・`TestSVGDiagramOfOrderEntrySheet`・`TestSVGDiagramIsDeterministic`・`TestAllFourDiagramFormatsShowTheSamePlacements`・`TestPlanForTargetRestrictsOneDrawing`・`TestPlanForTargetRefusesUnknownTarget`・`TestRunDiagramTargetFilter`：四つの描画形式が同じ計画の同じ配置を持ち、SVGがwell-formedで決定的であること。
- `TestGenerateCloudFormationSkeleton`・`TestGenerateTerraformForAwsAndGcp`・`TestGenerateCDKSkeleton`・`TestGenerateOnPremManifest`：骨格の内容と未確立の宣言。
- `TestGeneratorSelectionRefusals`・`TestGenerateRefusesUnsatisfiedTarget`・`TestGenerateRefusesTargetThePlanDidNotEvaluate`：明示選択と拒否。
- `TestWriteArtifactsRecordsAndReadsBack`・`TestVerifyReadsBackAWrittenGeneration`・`TestVerifyDetectsAChangedFile`・`TestVerifyReportsAMissingFileWithoutRefusing`：読み戻し照合の後に`record.json`を書くこと、`verify`がdigest照合とimporterの写像を分けて返し、変更・欠落を偽の成功にしないこと。
- `TestExampleLegacyCloudFormationKeepsUnmappedTypes`・`TestImportCloudFormationReadsYAMLTemplates`・`TestImportCloudFormationYAMLPropertiesAreNotRead`・`TestImportCloudFormationYAMLRefusalsAndDeterminism`・`TestExampleLegacyTerraformKeepsConstructsUnresolved`・`TestImportTerraformModuleIsAnIdentityAsset`・`TestImportTerraformStateMapsModulesAndModes`・`TestImportTerraformPlanReadsPlannedValuesAndActions`・`TestImportKubernetesManifestsMapsKindsAndExpandsLists`・`TestImportDockerComposeMapsDeclarations`・`TestImportDockerComposeRefusalsAndDeterminism`・`TestImportDockerComposeKeepsUnreadableSection`・`TestReconcileAgainstDockerCompose`・`TestImportKubernetesManifestsKeepsIdentityProblems`・`TestImportKubernetesManifestsListBounds`・`TestExampleOnPremInventoryMapsRoles`・`TestAdoptBuildsCategoryDraftFromCloudFormation`・`TestAdoptUnionsObservationsDeterministically`・`TestAdoptRefusals`・`TestRunAdoptWritesTheDraft`：未知の型・構文・役割・kind・mode・actionを残すこと、`terraform show -json`の状態と計画、Kubernetesマニフェストのkindの写像。
- `TestReconcileCandidateRowsAgainstLegacyCloudFormation`・`TestReconcileCandidateRowsAgainstTerraformState`・`TestReconcileAgainstGCPPlanAndTerraformState`・`TestReconcileAgainstOnPremPlanAndInventory`・`TestReconcileAgainstKubernetesManifests`・`TestReconcileMergesSeveralObservations`・`TestRunReconcileAcceptsSeveralObservationFlags`・`TestReconcileReportsAbsentWhenTheObservationHasNoCategory`・`TestReconcileRefusesUnknownTargetAndService`：区分だけの突き合わせ、`absent`と`unmappedAssets`、複数観測の和集合とprovenance未比較、対象・区分の拒否。
- `TestLoadSelectionReadsTheDeclaredGroup`・`TestSelectionWithoutGroupRefusesEveryGroup`・`TestGenerateUsesTheEnvironmentSelection`・`TestGroupPluginIdentifiersMatchTheExampleDeclarations`：TEIの解決結果による群の選択確認、未選択環境の拒否、識別子の一致。
- `TestInvokeStartsTheDeclaredPluginAndCarriesDescribe`・`TestInvokeCarriesThePluginsRefusal`・`TestLoadPluginRuntimeRefusals`・`TestRunInvokeCarriesOneRequest`：環境が選んだプラグインの宣言runtimeからの起動、`describe`応答の運搬、プラグイン自身の拒否の透過、未選択・builtin・sandbox未宣言の拒否。
- `TestExampleWorkspaceDeclaresAnOptionalGroup`：三つの`runtime process`プラグイン・一つの`bundle`・`development`が選択し`minimal`が何も選ばないこと。

**実環境で確かめたこと（この変更の時点）。** `tei validate -workspace examples/infrastructure-composition`は`ok`。`tei plugin-resolve`は`development`で三つを解決し、`minimal`で`plugins: null`を返す。**これは作業領域の宣言が任意であることの確認であり、TEIの実行時がこの群を呼ぶことの確認ではない。**

**外部ツールで確かめたこと（2026-12-09）。** 生成Terraform（`aws`・`gcp`）はTerraform v1.17.3の`fmt -check`と`validate`（`init -backend=false`後）を通った。order-entryシートと、全プロファイルサービス（service・worker・scheduler・relational・object・cache）を網羅するシートの双方で通った。生成CloudFormationは`cfn-lint` 1.62.0で指摘0件だった。生成CDKアプリはTypeScript 7.0.2とaws-cdk-lib 2.278.0で`tsc --noEmit`を通った。生成CDKプロジェクトはCDK CLI 2.1149.0で**代表fixtureの`cdk synth`**に成功した（合成結果は`CDKMetadata`のみで、配置資源は宣言していない）。この成功は生成物ごとのsynth受理ではなく、各記録は`app-is-not-synthesized`を天井として維持する。生成PulumiプログラムはTypeScript 7.0.2と`@pulumi/pulumi` 3.279.0・`@pulumi/aws` 7.56.0で`tsc --noEmit`を通った。生成PulumiプロジェクトはPulumi CLI v3.279.0の**代表fixtureの`pulumi preview`**（ローカルbackend、`npm install`後）を通った（資源を宣言していないため provider 登録のみ）。この成功は生成物ごとのpreview受理ではなく、各記録は`program-is-not-previewed`を天井として維持する。**これは構文・型・スキーマ水準の受理であり、配備可能性・資源間参照・IAM・ネットワーク・意味の適合ではない。** この実行はCIではなく、この環境の一時ディレクトリで行った。生成器の整列・変数・名前は、外部実行で見つかった差分（providerが拒否する名前、必須属性、`fmt`の整列）を直した後の結果である。

**未実装。**

1. **TEIの実行時経路への接続。** 選択の確認は`internal/plugin`の解決結果を使い、宣言された`runtime process`からの起動は参照輸送`invoke`で確かめた。ただし製品の実行権限・sandbox適用・`CapabilityKind`への接続は未実装であり、群の呼出し（生成・取り込み）はスライスのCLIと`serve`が担う。現在の`CapabilityKind`は閉じた七値（[`internal/plugin/model.go`](../../internal/plugin/model.go)）であり、生成・取り込み・対象プロファイルを指す種別が無い。種別の追加は[ADR-0032](../adr/0032-composition-kernel-replacement.md)の「固定CapabilityKindの将来制約」と#951/#2044の判断を要する。
2. **配備可能性と意味の妥当性。** `aws cloudformation validate-template`・`pulumi up`・`terraform plan`/`apply`・実providerでの実行は未実施。生成CDKは空テンプレートを合成するだけで、配置資源を宣言していない。代表fixtureの`cdk synth`成功は、個別生成物のsynth・配備・資源配線の受理ではない。生成物は骨格であり、資源間参照・IAM・ネットワーク・秘密情報の配線を持たない。
3. **取り込みの広さ。** Terraformは設定をHCLとして行単位の部分集合で読み、`terraform show -json`の状態はmoduleとresourceのaddress・mode・typeだけを読む。HCL全体・変数展開・参照解決・属性値・依存・sensitive値・outputsは読まない。CloudFormationはJSONまたはYAMLの`Resources`の型だけを読む。既存資産の現在性・完全性・所有は判定しない。
4. **実測。** 可用性・スループット・費用の実測は無い。RQ-024が求める測定条件（Target/Provider/Toolchain、負荷、cache、p50/p95）を扱わない。
5. **計画と既存資産の突き合わせの深さ。** `reconcile`は区分の有無だけを比べる。資産の同一性・設定・関係・現在性は比較しない。取り込んだ観測から**区分候補のドラフト**を作る`adopt`は実装したが、要件・配置サービス・台数を導出せず、計画を作り直す・差分を反映する段は実装していない。二つの権威を黙って混ぜないため、意図的に分けた。

## 8. 要求との対応

| 要求 | この設計・実装が扱うこと | 扱わないこと |
| --- | --- | --- |
| RQ-005 配置差 | 対象ごとの宣言表と配置案を分けて返す | 法令・組織責任の判定、既存資産による配置差の自動決定 |
| RQ-006 As-IsとDesired | 取り込み観測と計画を別の欄・別の入口に分ける | As-IsからDesiredへの自動昇格 |
| RQ-019 権威・資源 | 秘密の仕組み名までを返し、値を扱わない | secretの注入・更新・grants |
| RQ-021 検証範囲 | 各出力が`authorityLimits`と`notEstablished`を持つ | 完了・成立の主張 |
| RQ-024 性能 | 宣言したスループット・ラテンシ・容量仮定との比較だけを行い、`measured:false`とする | 実測・SLO・p50/p95 |
| RQ-029 インフラ対応知見 | 宣言表・生成器・取り込み器を、選択と未確立を伴う単位として扱う | 知見の自動昇格、案件横断の再利用判定 |
| RQ-037 検証済み合成BOM | 計画指紋・生成記録・読み戻し照合 | BOMの署名・公開・採用 |

## 9. この設計を採る条件と、改める条件

- 採る条件: 生成器・取り込み器を増やしても、呼び手の明示選択・拒否コード・`notEstablished`の形が変わらない。計画と観測を混ぜない。実装から独立した期待値で試験が通る。
- 改める条件: 実クラウドでしか分からない差（対象ごとの必須属性、検証器の拒否）が骨格の形を変える。または、TEIの実行時経路へ接続する判断（CapabilityKindの追加）が#951/#2044で決まる。前者は生成器の`notEstablished`を実測で置き換え、後者は§7の1を実装に変える。

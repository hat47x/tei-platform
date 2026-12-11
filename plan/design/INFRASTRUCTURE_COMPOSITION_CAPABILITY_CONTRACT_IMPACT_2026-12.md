# インフラ構成プラグイン群のCapability Contract影響分析（2026-12）

- **状態:** 設計影響分析。production schema・Runtime Authority・`CapabilityKind`は変更しない。採用判断は#951のOwnerに残す。
- **対象:** mainへ統合済みの[非機能要件→インフラ構成プラグイン群](../../tools/reference-infrastructure-composition/README.md)（対象プロファイル・生成器・取込み器・図・reconcile・invoke）。
- **関連:** #951（Plugin Capability contractをCore固定enumから拡張可能なInterfaceへ分離する）、#2044（install-or-enable）、[Generic Capability移行設計](GENERIC_CAPABILITY_MIGRATION_DESIGN.md)（評価待ち・未採用）、[任意Capability合成の設計候補](PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md)、[Plugin Management契約](PLUGIN_MANAGEMENT_CONTRACT_2026-11.md)、[インフラ構成の設計](INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md)。

## 1. 結論

1. この群の単位は**Application Runtime Capabilityではない**。生成・取込み・図・突き合わせは**authoring/build toolingのAuthority scope**に属し、実行時のPrincipal・Tenant・Resource Grantを必要としない。したがって`contract-query-executor`のようなRuntime Capabilityの移行経路（L0→G1）とは別に評価する。
2. 現状の群は、`CapabilityKind`を追加せず、**EnvironmentのPlugin選択と宣言runtime（`runtime process`）で動く参照実装**である。[Generic Capability移行設計](GENERIC_CAPABILITY_MIGRATION_DESIGN.md)§11の「新しいTool CapabilityはReferenceでgeneric contractとして評価できる」に該当する。
3. 将来productionへ接続するときの第一候補は、**generic Tool Capability ContractをReferenceで定義し、既存のEnvironment選択・Plugin宣言・`invoke`輸送から一方向projectionする**案（下記Option A）。`CapabilityKind`へ`infrastructure-*`を足す案（Option B）は、§11の採用候補規則「新しいCapabilityKindの追加は原則停止」と衝突するため、Referenceで表現不能な具体的gapが確認されるまで採用しない。
4. 現時点で足りないのは、Contract identity/version/fingerprint、Providerのexact artifact、発行済みConformance Evidence、production dispatch plan、invocation contextの最小契約である。これらは群の外（#951 / #943 / #1116）の担当である。

## 2. 群のAuthority scope

| 単位 | する | しない | Authority scope |
| --- | --- | --- | --- |
| 対象プロファイル | 配置の仕組みと上限を宣言する | 実配備・実測・Host権限 | authoring (read-only) |
| 生成器 | 計画からローカル成果物を書く | ビルド・配備・資源変更 | build tooling（ローカル書込み） |
| 取込み器 | 保存ファイルを読み観測を返す | 元ファイル変更・権威移転 | authoring (read-only) |
| 図（Mermaid/DOT/ASCII/SVG） | 計画の表示を出す | 計画の再計算・受理 | authoring (read-only) |
| `reconcile` | 区分だけの突き合わせ | 同一性・現在性・意味受理 | authoring (read-only) |
| `verify` | recordのdigest照合とimporter写像 | 生成物の意味の証明 | authoring (read-only) |
| `invoke` | 選択済みPluginの宣言runtimeを起動し一往復 | sandbox適用・Grant・実行権限 | **参照輸送**（Authorityを持たない） |

実行時Authorityは`internal/environment`のPlan、Permission、Resource、Sandbox、Artifact Verificationが持つ。この群はそれらを迂回せず、**持っていない**ことを`authorityLimits`と`notEstablished`で明示している。

## 3. 五つの面への対応（[Generic Capability移行設計](GENERIC_CAPABILITY_MIGRATION_DESIGN.md)§3）

| 面 | 現状 | 候補（Referenceで評価する形） | 未確立 |
| --- | --- | --- | --- |
| Contract meaning | `serve`のJSON要求/応答、閉じた拒否コード、record/observation schema | 単位ごとのcontract ID・version・request/result/failure semantics・effect区分・shape fingerprint | 正式なContract definition Authority（#951）とshape artifactのAccepted Evidence |
| Provider realization | Plugin ID/version＋`runtime process`のcommand/args＋宣言sandbox | Provider identity（Plugin ID/version、implementation ID、exact artifact digest）、realization Target | exact artifact digest（宣言に`artifact`は前提にできない）、Conformance Evidence |
| Authority | Environment選択＋参照輸送。runtime Grantなし | tool-scopeのselection identity（workspace/environment/plugin lock fingerprint） | production dispatch plan、Permission/Resource/Lease/Sandboxへの到達（tool-scopeでは不要と明示） |
| Invocation Context | 必要なContextなし（Principal/Tenantを使わない） | `planFingerprint`・`source sha256`・選択環境をprovenanceとして要求へ載せる | context slot契約（#951評価中）に接続するか、tool-scopeでは不要と確定するか |
| Physical transport | stdio改行JSONの`serve`（参照輸送`invoke`は素のexec） | 既存[Capability Transport Reference](../../tools/reference-capability-transport/README.md)の`StdioProcessLauncher`＋dispatch planへ寄せる | dispatch planに載せるContract/Provider/Target/Shape identity、payload codec、echo照合 |

§11の新しいCapability規則（採用候補）:

> 新しいCapabilityKindの追加は原則停止し、generic contractでは表現できない具体的なAuthority / execution gapがReferenceで確認された場合だけ例外として再検討する。

この群は現状、次の二点で「CapabilityKindに押し込む」よりも「Tool Capability Contractで表現する」方が自然である。

- 実行時Principal/Tenant/Grantを必要としない（認証・認可の第二正本を作らない）。
- 生成・取込みの結果はローカル成果物と観測であり、Runtime Effectの原子性・補償を要求しない。副作用はbuild toolingのローカル書込みとして扱える。

## 4. #951の移行状態への位置づけ

この群には旧`CapabilityKind`の正本がない。したがってL0（legacy正本）から始める移行ではなく、**新規Tool CapabilityのReference評価**として扱う。候補の段階は次の通り。

| 段階 | この群での意味 | 現在 |
| --- | --- | --- |
| R0 | 群の参照実装だけがあり、generic Contractは無い | PR #8085の修正前（R1/R2実装で置き換え済み） |
| R1 | 既存のPlugin宣言・Environment選択・`serve` schemaから、generic Contract/Provider候補を一方向projectionする。projection元fingerprintを保持し、Source変更でstaleにする | **実装済み（`capability-candidate`）。`projectionSource`に宣言fingerprintを返し、保存済み候補との比較でstale判定が可能。surface-description限定のfingerprintとContract meaningの完全な指紋は未確立** |
| R2 | generic dispatch planを参照輸送で運び、identityのecho・drift検出を行う（Authorityは既存のまま） | **実装済み（`invoke`の参照輸送。payload digestは送信bytesを覆い、operation結合・非主張比較・未知field拒否を含む。Authorityなし）** |
| P1 | production dispatch planとConformance Evidenceが成立し、Ownerがtool-scopeの接続を受理する | 未実装・Owner判断 |

## 5. AV-01〜05への対応

| 負例 | この群の扱い | 状態 |
| --- | --- | --- |
| AV-01 任意文字列IDからRuntime Authorityを生成しない | 群は実行時Authorityを持たず、`invoke`も選択済みPluginの宣言runtimeを起動するだけ。Runtime Grantを生成しない | 設計上満たす（試験で選択・拒否を固定） |
| AV-02 fingerprint/artifact/Targetのdrift検出 | `planFingerprint`・source sha256・plugin lockで計画側のdriftは検出する。Provider artifact digestは未固定 | 一部未確立 |
| AV-03 同一Capabilityの二経路Grant | 群はGrantを扱わない。`invoke`の選択とruntime Grantを混ぜない | N/A（tool scope） |
| AV-04 認証Plugin不在時の保護 | 群はPrincipalを扱わず、no-authの下落経路も作らない。認証はTarget/Host側の責務 | N/A（tool scope） |
| AV-05 意味が同じでEffect Targetが違う例 | 生成物はローカル、取込みはread-onlyとして分離し、`record.json`/observationの`authorityLimits`にEffectを明記 | 設計上満たす（Effectの型付き宣言は未実装） |

## 6. R1 Reference（実装済み: `capability-candidate`）

`capability-candidate`を群の参照実装に追加し、R1の一方向projectionを出力する。

- 単位ごとに`contractId`・`contractVersion`・`contractFingerprint`（群の閉じたsurfaceのcanonical JSON）・`requestSchema/resultSchema`・`effect`（read-only / local-write）を返す
- `provider`はPlugin ID/versionと宣言command/args・Sandbox、`artifactDigest`は宣言が固定していなければ空として`notEstablished`に残す
- `selection`はEnvironmentの解決結果（environment/選択Plugin identity）。workspaceの絶対パスは含めない
- `notEstablished`にartifact digest・Conformance Evidence・production dispatch plan・context slot・Owner adoptionを列挙し、単位固有の未確立（生成のrequest shapeがtarget/generatorを引数として持たない、取込みのrequest shapeが未宣言）も加える
- 出力は**候補**であり、production schema・Lock・Grant・実行権限のいずれも変更しない
- 選択されていない環境は`CAPABILITY_PLUGIN_NOT_SELECTED`、未知の環境は`CAPABILITY_ENVIRONMENT_UNKNOWN`で拒否する
- 出力はworkspaceの絶対パスを含めず、同じ環境の二回実行で同じbytesになる
- 試験: `TestCapabilityCandidateProjectsTheGroup`・`TestCapabilityCandidateIsDeterministicAndPathFree`・`TestCapabilityCandidateRefusals`・`TestRunCapabilityCandidateCarriesTheSet`

このReferenceが成立した後に、既存[Capability Transport Reference](../../tools/reference-capability-transport/README.md)のdispatch plan形式へ寄せるかを#951で評価する。

### 6.1 R2 Reference（実装済み: `invoke`のdispatch echo）

`invoke`は、選択された群の単位について`capability-candidate`の投影から`tei.infrastructure.capability-dispatch/v0`を作り、要求へ`capability`として添える。hostはrequestの`op`が候補の宣言する`operations`に含まれることを送信前に確認し（`describe`はプロトコル発見としてoperation集合に含めない）、不一致は`CAPABILITY_OPERATION_NOT_PROJECTED`で拒否する。プラグインは受け取った実bytesからpayload digestを再計算し、operation不一致は`CAPABILITY_OPERATION_MISMATCH`、digest不一致は`CAPABILITY_PAYLOAD_DIGEST_MISMATCH`で拒否する。payload digestは「objectを`UseNumber`で読み、重複keyは最後の出現、`encoding/json`でcompact」という正規化のうえで、要求objectの`capability.payloadSha256`を空にしたbytesを覆う（digestが自分自身を覆わないための明示規則）。hostはechoの全field（`notAuthority`を含む）をcanonical JSONで比較し、未知fieldを拒否する。`CAPABILITY_ECHO_MISSING`・`CAPABILITY_ECHO_MISMATCH`で拒否し、dispatchには`dispatch-is-not-an-accepted-contract`・`echo-is-not-conformance-evidence`・`echo-is-not-runtime-authority`・`transport-success-does-not-establish-the-effect`を必ず列挙する。**echoが確立するのはidentity metadataが輸送中に変わらなかったことだけであり、Conformance Evidence・Authority・Effectの成立ではない。** 試験: `TestCapabilityDispatchEchoVerification`・`TestPrepareCapabilityDispatchKeepsTheRequest`・`TestServeEchoesCapabilityDispatch`・`TestRunInvokeCarriesCapabilityEcho`・`TestH01ServeRejectsPayloadDigestNotCoveringSentBytes`・`TestH01PayloadDigestPreservesLargeNumbers`・`TestH02VerifyRejectsNotAuthorityDrift`・`TestH02RejectsUnknownCapabilityField`・`TestH03InvokeRefusesOperationOutsideProjectedUnit`・`TestH03ServeRejectsOperationMismatch`。

このReferenceを既存[Capability Transport Reference](../../tools/reference-capability-transport/README.md)のdispatch plan形式・`StdioProcessLauncher`へ寄せるかを#951で評価する。

## 7. Ownerへ残す判断

- generic Tool Capability Contractの採用（#951。ADR化の条件は[Generic Capability移行設計](GENERIC_CAPABILITY_MIGRATION_DESIGN.md)§17）
- `CapabilityKind`を増やさないという採用候補規則の正式化（§11）
- Tool scopeのCapability identityをPlugin Lockとどの粒度で結ぶか（§12のLock分離を前提）
- install/enable計画との接続（#2044。[install-or-enable設計](PLUGIN_INSTALL_ENABLE_PLAN_2026-12-09.md)）

## 8. 非主張

- この文書は、generic Capability Contractの採用・production Runtime Authorityの接続・`CapabilityKind`の削除・既存Lockの変更を主張しない。
- 外部ツール（Terraform・CloudFormation・CDK・Pulumi）での構文/スキーマ検証は、Contract Conformance Evidenceではなく、この群の参照実装の構文水準の確認である。
- `invoke`の成功は、Runtime Authority・sandbox適用・Grant・受理済み意味のいずれも意味しない。

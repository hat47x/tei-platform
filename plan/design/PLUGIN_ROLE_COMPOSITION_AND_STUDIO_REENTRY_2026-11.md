# プラグインの役割別合成とStudioの自己再構築：実装・検収引渡し

- **文書の状態**：既存方針を横断して具体化した実装前設計・検収案。新しいContract、Resolver、Runtime、製品Gateを採用するADRではない。
- **確認日**：2026-11-13。GitHub上の現行mainの実装と、統合済みPRおよび進行中のDraftを静的に照合した。新たなGo/Node/Windows実行試験、Stage2 Desktopの自己再構築、業務Ownerの意味受理は行っていない。
- **優先目標**：TEI Studio DesktopをTEI自身の定義から再生成・再構築し、生成した実行ファイルの実Consumerまで確認すること。既存の[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)を実装Ownerとする。
- **関連する正本**：[#951](https://github.com/hat47x/tei-platform/issues/951)（Contract/Provider）、[#1016](https://github.com/hat47x/tei-platform/issues/1016)（Application選択）、[#1251](https://github.com/hat47x/tei-platform/issues/1251)（Plugin-first CLI/Studio）、[#3278](https://github.com/hat47x/tei-platform/issues/3278)（Trait履行）、[#3267](https://github.com/hat47x/tei-platform/issues/3267)（BOM）、[#2600](https://github.com/hat47x/tei-platform/issues/2600)（増分再利用）、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)（Scenario／独立Expected）。
- **共通Node View／Plugin配線**：[標準Graph表現とPlugin関係の接続契約](SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md#9-ノードビューをプラグインの関係配線にも共用する2026-11-15追補) §9。Package／Capability／ProviderとBuild／Runtime／実Callの関係をread-only投影するPV-N0を、既存Resolver／Lock／工程別BOMの受入へ接続する。表示線の追加だけでProvider選択・配備・実行を確定させない。
- **併読**：[Plugin-first実装・dogfooding](PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md)、[原子的Trait](TRAIT_ATOMIC_COMPOSITION_AND_FULFILLMENT_2026-11.md)、[Hook／Lifecycle Graph](https://github.com/hat47x/tei-platform/pull/4589)、[Desktop統合計画](https://github.com/hat47x/tei-platform/pull/4593)。

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 中心となる設計判断](#1-中心となる設計判断)
- [2. 一つのBundleが複数の役割を持ってよい](#2-一つのbundleが複数の役割を持ってよい)
- [3. 正本を増やさない関連付け](#3-正本を増やさない関連付け)
- [4. Studioセルフビルドの現在位置と次の実装](#4-studioセルフビルドの現在位置と次の実装)
- [5. X-TEA移管とHook拡張の位置付け](#5-x-tea移管とhook拡張の位置付け)
- [6. 独立Expectedに追加する検収候補](#6-独立expectedに追加する検収候補)
- [7. 採否・撤回条件](#7-採否撤回条件)
- [8. 最初の非Builtin Providerを通した製品構成の実証（2026-11-13追補）](#8-最初の非builtin-providerを通した製品構成の実証2026-11-13追補)
- [9. 宣言・観測・強制を区別するプラグイン実装保証（2026-11-13横断追補）](#9-宣言観測強制を区別するプラグイン実装保証2026-11-13横断追補)
- [10. 案件別の選択と静的Composition：固定参照構成から生成製品への移行](#10-案件別の選択と静的composition固定参照構成から生成製品への移行)
- [11. 正式Desktop Build対象とドメインToolkitへ展開する条件（2026-11-14横断統合）](#11-正式desktop-build対象とドメインtoolkitへ展開する条件2026-11-14横断統合)
- [12. 横断プラグインを「記述・選択・実行・観測」の一連の契約として扱う（2026-11-14追補）](#12-横断プラグインを記述選択実行観測の一連の契約として扱う2026-11-14追補)
- [13. Pluginの提供物を意味・構文・実装・表示へ分け、拡張の根拠を一つにつなぐ（2026-11-14横断追補）](#13-pluginの提供物を意味構文実装表示へ分け拡張の根拠を一つにつなぐ2026-11-14横断追補)
- [14. 必要な機能からBuild・実行時の依存を導き、Pluginの配布と自己記述を段階的に実証する（2026-11-14横断追補）](#14-必要な機能からbuild実行時の依存を導きpluginの配布と自己記述を段階的に実証する2026-11-14横断追補)
- [15. 依存先が公開する図解を契約に従って再利用する（2026-11-14横断統合）](#15-依存先が公開する図解を契約に従って再利用する2026-11-14横断統合)
- [16. Plugin自身をTEIで生成する比率を高める（2026-11-14横断統合）](#16-plugin自身をteiで生成する比率を高める2026-11-14横断統合)
- [17. Application GraphをPlugin拡張点の対象選択に使う（2026-11-14横断統合）](#17-application-graphをplugin拡張点の対象選択に使う2026-11-14横断統合)
- [18. Plugin説明を共通入口から階層的に参照する](#18-plugin説明を共通入口から階層的に参照する)
- [19. 公開Pluginの設計知識を共通の入口から利用する（#4679）](#19-公開pluginの設計知識を共通の入口から利用する4679)
- [20. 図表から実処理へ至る最初のPluginを、独立した入力で判別する（2026-11-14追補）](#20-図表から実処理へ至る最初のpluginを独立した入力で判別する2026-11-14追補)
- [21. Pluginの説明を実契約からたどり、上位文書と短いSkillの不整合を防ぐ](#21-pluginの説明を実契約からたどり上位文書と短いskillの不整合を防ぐ)
- [22. 横断Pluginの合成を実Consumerの資格まで一件ずつ閉じる（2026-11-15横断統合）](#22-横断pluginの合成を実consumerの資格まで一件ずつ閉じる2026-11-15横断統合)
- [23. Pluginの貢献単位を自己生成・実利用・再資格化につなぐ（2026-11-15横断統合）](#23-pluginの貢献単位を自己生成実利用再資格化につなぐ2026-11-15横断統合)
- [24. Sourceの選択から実Consumerまでを一つの検収票で追跡する（2026-11-15実装引渡し）](#24-sourceの選択から実consumerまでを一つの検収票で追跡する2026-11-15実装引渡し)
- [25. 横断Pluginの接続点を型付き契約で固定する（2026-11-15・設計／実装引渡し）](#25-横断pluginの接続点を型付き契約で固定する2026-11-15設計実装引渡し)
- [26. 接続検収票を現行Sourceと実Consumerへ下ろす（2026-11-15・実装パケット）](#26-接続検収票を現行sourceと実consumerへ下ろす2026-11-15実装パケット)
- [製品Consumerへ渡す資格の境界（2026-11-19 横断統合）](#製品consumerへ渡す資格の境界2026-11-19-横断統合)

## 1. 中心となる設計判断

「Core以外は原則Plugin」とは、すべての機能を動的ロード可能にすることでも、Plugin一件ごとに独立バイナリを作ることでもない。利用者には高凝集な標準Bundleを提示し、内部では**どのTarget・工程・Consumerで、何を必要とするか**に従って必要な実装だけを構築する。

特に次の二つを区別する。

1. **構築に使うPlugin**：Generator、Source解析、Build Adapterなど。Stage1で実行されたからといって、Stage2製品に常駐・同梱する必要はない。
2. **生成製品が提供するPlugin**：Inspector、Modeler、業務Operation Providerなど。Stage2の契約が要求するなら、対応する実装がその成果物へ収録され、実際の製品入口から選択・呼出しできなければならない。

両者のContract/Provider/Source/Version/Target対応を説明できることは重要だが、同じ物理Pluginを両工程へコピーすることを要求してはいけない。Go単一バイナリは静的Compositionを既定とし、Process・WASM・外部Hostは要件と検証費用に応じた選択肢とする。特定Hostや第二のTEI Runtimeを前提にしない。

## 2. 一つのBundleが複数の役割を持ってよい

下表は**製品のCore enumではなく、計画と検証で使う用途別の見方**である。同一Pluginまたは一つのBundleが複数行を実現してもよい。

| 用途 | 実際に確認すること | Stage2への物理同梱 |
| --- | --- | --- |
| Authoring／Model Inspection | Source/Revision、選択Contract/Provider、実Inspector呼出しと型付き結果 | Stage2 Editorが使うなら必要 |
| Generator／Build Adapter | Target、選択Generator、実消費入力、実Builder invocation、生成Artifact | **原則不要**。生成物とGeneratorを区別 |
| Runtime Operation Provider | 対象Operation、Host選択、実Entry/Artifact、Result/Failure、実Effectの資格 | Stage2で提供するなら必要 |
| Presentation／Interaction Adapter | 必要な表示・イベント・Bridge/IPC、生成UI assetと実Consumerによる受領 | 対象Targetに必要な部分だけ |

役割やTraitを宣言しただけで実装義務を履行したことにはならない。Required Traitは既存#3278のDefault／Provider／Generated／Manual／External履行を検査し、未実装なら不適合とする。HintをRequiredに昇格させない。操作の業務意味とProviderの実装、実行時Grantを別に扱う。

UIの表示を増やす前に、生成AIも利用できるCLI/CUIで選択結果と不足理由を一覧・追跡できるようにする。画面・音声・Chat等の媒体は同一Application Operationへ接続するが、各媒体の完全受領・開示資格は独立に検査する。

## 3. 正本を増やさない関連付け

一つの用途について、既存のデータと証拠を次の順に**読み取り専用で関連付ける**。

```text
Source / Accepted Meaning / Required Trait
             |
      Application Operation
             |
 Contract + Profile + Scope + Revision
             |
   Selected Provider / Contribution
        /                  \
 Build-time Requirement    Runtime Requirement
        |                   |
 real Builder + inputs     Target Artifact member
        |                   |
 Generated Source / Asset  actual Host-selected entry
        \                  /
          Result / Consumer observation
                    |
      independent Expected / Grant / Effect
```

- **正本**はSource/Meaning、既存Composition解決、Builder／Build Execution／ArtifactSet、Operation、Host Authority、Scenarioに残す。この図を新しい「万能Plugin Graph」の正本として実装しない。
- **Identityの違い**を記録する。Contract/Provider ID、Sourceのbyte位置、論理Subject、実Artifact Digest、実Process image、Call-site、Consumerの表示対象を同一IDへ畳まない。Source occurrenceは名前や意味Identityの代替ではない。
- **Attemptの違い**を記録する。Stage1→各Builder→Stage2 Build→Stage2 Process→WebView2 Consumerは、工程ごとのAttemptと親子・入力出力関係で結ぶ。別HEAD／別Target／別Attemptの成功を足して一つの資格を作らない。
- **観測者の違い**を記録する。Hostが自分の実EntryやManifestを読んだことと、Providerが自称した内容と、別Runnerで取得したArtifact／実WebView2が受領したbyteは別。Hash一致だけで実Call・Conformance・Grantを主張しない。
- **失効の違い**を保持する。Source内容変更、選択Rule変更、A→B→A、未選択Plugin更新、Generatorだけの変更、Host Grant撤回は、必要なClosureのみ再検査する。過去のPASSを現在資格として自動復活させない。

## 4. Studioセルフビルドの現在位置と次の実装

現時点で[#3381](https://github.com/hat47x/tei-platform/pull/3381)／[#3371](https://github.com/hat47x/tei-platform/pull/3371)の型付きInspector Portと局所二Consumer呼出し、[#3540](https://github.com/hat47x/tei-platform/pull/3540)の静的S2-referenceがmainにある。通常CLIと実Studio Bridgeが**正式Profileで選択した別Provider B**を実呼出しするS2-product、および物理的Plugin BOM／現在Grantは別資格である。[#4539](https://github.com/hat47x/tei-platform/pull/4539)の実PostgreSQL Readは専用Reference CLIまでで、通常Product CLI／Studioの同一Context受領を証明しない。

[#4587](https://github.com/hat47x/tei-platform/pull/4587)の固定HEAD `b26e87781e00b19bf142b22a35cfc62a857e88a3`では、生成Inspector部品の実使用と生成Windows Wails/WebView2の実配信asset照合が同じCIで成功した（B0限定、Draft未統合）。後続B1-A/N0の追加試行は、その新HEADのCIで独立に検収する。次の不足はB1〜B3である。

| 段階 | 既存資産を用いた最小実装 | 受入の上限 |
| --- | --- | --- |
| **B1-N0** | Inspector契約＋変換Source→決定的TS生成、実消費byteと公開assetの一致 | 部品生成と利用の資格のみ |
| **B1-N1/N2** | PoC B generated Go/TS、npm lock＋Node/esbuild→JSを、既存Builder/Executionへ適合 | 生成物の実消費とBuilder来歴。外部CIだけのBuildは不合格 |
| **B1-N3** | nested Studio Go module、embed、build tags、Wails/Windows実BuildをArtifactSet／Subjectへ結びつける | Stage2の実exe／memberの資格。Go rootの単体試験PASSだけでは不可 |
| **B2** | Stage1 **TEI実Process**が同じBuild定義を解決し、必要Builderを発行してStage2 Desktopを作る | 子Process/argv/実Toolchain/Source閉包/子Artifactで再入を確認 |
| **B3** | **そのStage2 exe自身**をWindows WebView2で起動し、生成Inspector／配信JS／IPCを検査 | 固定Fixture／指定OSの実Consumerに限る |

現行`internal/buildintent/intent.go`では`BuildIntent`のSubjectはPluginに制限される一方、`go-command`というRecipeは存在する。「GoコマンドをBuildできる」ことはDesktop.exeを正式なBuild Subjectとして表現できることを意味しない。**Wails exeを便宜上Pluginと偽装しない**。既存#1080/#1097のExecution→ArtifactSet→logical Subject Bindingへ薄いAdapterで収まるかを先に調べ、表せない工程は`unsupported`として残す。新Subject Schemaや全工程対応をP0の先行決定にしない。

## 5. X-TEA移管とHook拡張の位置付け

[#4570](https://github.com/hat47x/tei-platform/pull/4570)の`plugins/xtea-three-view/`は、Builtin以外の**実業務Modeler Plugin**を検証する適切な次の題材である。最初はread-onlyのData／Function／Business三視点、CRUD、項目参照、Sourceへの移動に限定し、モデルの編集・受理済みMeaningへの自動昇格・実DB書込みを同時に要求しない。

このPluginについて、`plugins/`にSourceが存在する、Compositionで選択された、実GoにLinkedされた、StudioBridgeから呼ばれた、Windows Desktopでその画面を利用した、を別に記録する。同名別Identity、重複Relation target、staleなPin、Source参照0件、partial Coverageを合格に読み替えない。#1124と#1824をOwnerに保ち、B1のBuild Graph適格化をこのPluginの実Desktop完成待ちにしない。

Hook/Lifecycle Graphは[#4589](https://github.com/hat47x/tei-platform/pull/4589)／[#4198](https://github.com/hat47x/tei-platform/issues/4198)の既存担当へ戻す。宣言`uses`と実`calls`、Guardによる拒否、`skipped`と`notEvaluated`、変更前後の呼出し、Effect unknownを区別する。GraphのPatch適用や可視化が成功しても、実Hook Providerが一回だけ正しく呼ばれた証拠にはならない。**Graph Compiler完成をStudioセルフビルドの先行条件にはしない。**

## 6. 独立Expectedに追加する検収候補

既存[#1251のPXC-01〜08](https://github.com/hat47x/tei-platform/issues/1251#issuecomment-6846915963)を再利用する。ここではBuild-timeとRuntimeの**役割の違い**に由来する差だけを追加し、第二Scenario正本を作らない。

| Case | 故障注入／対照 | 期待する区別 |
| --- | --- | --- |
| **PXR-01** | Stage1で使うGeneratorがStage2に存在しない。生成TS/JSはStage2で実使用 | **正当な物理除外**。Generator未同梱だけを理由にFAILとしない |
| **PXR-02** | Stage2が提供するInspector B／三視点ProviderがArtifactにないが、Catalogには掲載 | **不合格**。選択・掲載だけで実装済みとしない |
| **PXR-03** | B選択だがAに実配線。両者の返すCanonical Resultは同一 | 実Entry witness不一致でFAIL。CLI・Wailsは別実Consumerで確認 |
| **PXR-04** | 未選択C追加によりGo import/init/embedが変わり、Stage2へCが混入 | 非干渉を否定。Catalog変更のみなら必要Artifactは維持 |
| **PXR-05** | Node/esbuild/WailsがBuild Intent外で動いた／root Go testのみ成功 | B1/B2未成立。対象nested moduleと実Invokerを別照合 |
| **PXR-06** | 前段の生成Assetは正しいが、Stage2 WebView2は旧Bundleを配信 | 実Consumer資格FAIL。実配信byte／実使用を確認 |
| **PXR-07** | Pin参照が0件、同名別Source、Relation対象曖昧、Source変更後の古いpin | 不存在・再束縛の推定は禁止。対象の再照合またはstaleで停止 |
| **PXR-08** | Hookが宣言されるが未呼出し、Guard前にeffectful Call、ACK喪失 | 実Call/EffectをPASSしない。未知Effectなら無条件再送しない |

**実装順**：P0はB1の最小Builder/Artifact接続と#1251の実製品Inspector S2を並行して進める。B2→B3をStudio自己再構築の中心Gateとし、X-TEA実Desktop検証、Graph Patch、他言語Target、2×2 Qualified BOM、AI Harnessの完全同値性は独立の後続検証にする。不要Plugin混入の回避と、必要なPlugin欠落の検出を両側から測る。

## 7. 採否・撤回条件

この設計の価値は、**一つのContractと既存Build/Operation基盤のまま、役割に応じて同梱・非同梱を正しく判別できること**にある。次のいずれかが必要になるなら、抽象を拡大する前に案を縮小して再検討する。

- 実Provider選択に第二Resolverや第二Hostが必要になる。
- 役割ごとにCore固定enumや別のMeaning／Grant正本を増やさなければならない。
- 未使用Generatorを追加しただけで無関係な実Artifactを必ず再生成する。
- 単純な一部品の自己再構築にGraph Compilerや全Target ABIの完成を要求する。
- Build実行の成功・Evidence delivery/ACK・Consumerが実利用した事実を一つの「成功」へまとめてしまう。

本書は、Issue・PR・CI・Artifact・Receiptから必要な事実を結び付けるための設計引渡しである。新しいGo実装・CI試験・実Stage2 Desktop・正式な意味受理は**NOT RUN／NOT ACCEPTED**。


---

<!-- plugin-stage2-xtea-conformance-20261113 -->
## 8. 最初の非Builtin Providerを通した製品構成の実証（2026-11-13追補）

この章では[#4570](https://github.com/hat47x/tei-platform/pull/4570)のX-TEA由来の「三要素分析法のモデル」を、Plugin-firstとStudio自己再構築が交差する**具体的な圧力試験**として位置付ける。利用者向けの概念名は「三要素分析法のモデル」とし、内部パッケージ名や既存のOperation識別子 `three-view` は移行コスト・互換性の検証なしに変更しない。画面に表示する三つの視点を「三視点」と呼ぶことと、モデル全体の名称を取り違えない。

### 8.1 現行実装のFit／Gap

#4570のDraft Sourceを静的に確認すると、`cmd/tei-studio/host_three_view.go`が`plugins/xtea-three-view`の`Navigate`を明示的にimportし、`internal/threeviewadapter/host.go`が既存`composition.Registry`で`authoring-tool` scopeを選択する。Hostは実関数symbolを照合する。通常の`host_default.go`と生成版`host_generated.go`はいずれも`withStudioThreeView`を呼ぶ構成になっている。この事実から、**二つのBuild tagで同じ論理Providerを扱うSource上の候補**までは確認できる。

ただし、これは#4570のDraft branch上の構成であり、mainへの統合・正式Application Profileの選択・必要Source closureを持つBuild Intent・実Windows Wails/WebView2での当該Provider呼出し、Stage2再構築の証拠ではない。静的Go importで実装が利用可能であることと、対象Profileで必要なProviderが正しく選択され、成果物へ収録され、実Consumerから呼ばれたことは区別する。

また、`threeviewadapter`には`inspectoradapter`と似たHost選択・束縛が局所的に存在する。重複を増やすのは望ましくないが、両者の選択失効・Source照合・エラー開示・call-site差を独立Expectedで比較するまでは**新しい万能Adapterへ一括統合しない**。共通化するのは判別できた契約だけとする。

### 8.2 Role×Stage×Consumerを一つの検収票にする

Pluginの種類をCore固定enumへ追加せず、**用途別Roleと、どの段階で必要か**を、既存の解決結果からread-onlyで投影する。最小票の列は次のとおり。

| 列 | 何を記録するか |
| --- | --- |
| Subject/Target/Build variant | 対象Application・Studio通常版／`studio_generated`・OS・build tags |
| Contract/Scope/Required | `tei.operations.three-view-navigation/v0`、`authoring-tool`、このProfileで提供必須か |
| Selected/Implementation | exact Provider ID・選択epoch・実inventory binding・Host観測entry |
| Build provenance | 実消費Go source/import・nested module・Toolchain・Build Intent/Plan・ArtifactSet・実binary |
| Consumer/Attempt | Stage1 Builder、Stage2 `StudioBridge.NavigateThreeView`、実Windows WebView2の呼出しと受領、親子Attempt |
| Source/Result/Qualification | `.xead`原byte digest、Workspace・Source位置・pin・coverage・typed failure・独立Expected・現在資格 |

**「宣言はあるが実Consumerが無い」**と**「必要なのに実binaryから欠落」**は異なる不合格原因であり、同じ`missing plugin`に潰さない。SourceにIDがない業務ActionのIdentityを補完しない。Source occurrenceはSource byte位置であってCanonical IDではなく、参照0件はSubject不存在の証拠にしない。

### 8.3 最小の実装順

- **X0（#4570/#1124）**：合成`.xead`でread-only`NavigateThreeView`の独立Expectedを固定する。原典Fact／構造候補／受理済みMeaningを分離し、契約v0の`not-bound`を守る。Functionの宣言CRUDと業務Actionの推測CRUDを混同しない。
- **X1（#1251/#951）**：通常Studioの実Host選択→Provider実Entry→Typed Resultと、Inspectorで既にある同種経路を比較する。CLI/Studioを同一契約の別Consumerへ拡張するのは製品S2接続後。内部Adapter重複の縮小はこの検証から必要部分だけ抽出する。
- **X2（#1824/#4570）**：通常版と`studio_generated`版を**それぞれ実Windows Desktop**としてビルドし、実`StudioBridge`→Provider→Resultと、画面のSource navigationを確かめる。server buildやGo testの成功はDesktop試験の代わりにしない。
- **X3（#4583/#2831）**：Studio全体のN0〜N3を既存Build Execution／ArtifactSetへ載せ、Stage1 TEI実ProcessがStage2を構築した後、**そのStage2 exe自身**が当該Providerを呼んだ証拠を取る。B1/B2/B3に新しいGateを追加せず、X-TEA試験はB1のHard Dependencyにしない。
- **X4（#3267/#2600）**：同じ必要Providerが収録される正例と、未選択Plugin Cが混入しない負例を、`go list -deps`、選択Source・import、実binary・必要symbol・実呼出しの複数観測で判別する。inlining等によりsymbol一つが無いことだけで物理欠落を断定しない。

### 8.4 PXR-09〜15：既存#1180/#2514へ引き渡す追加の独立Expected候補

| ID | 故障注入・対照 | 期待判定 |
| --- | --- | --- |
| PXR-09 | 通常版だけX-TEA Providerが入り、`studio_generated`版では`withStudioThreeView`の実Callが欠落 | 同じ契約を提供すると宣言したTargetの資格だけFAIL。別版の成功を流用しない |
| PXR-10 | 固定Providerは同じだが、生成版に別実装が同じJSONを返す | selected ID／実Entryとbinaryの一致を照合。結果同値だけではProvider同一性を認めない |
| PXR-11 | Bundleに未選択Provider Cを追加し、静的import／init等を経て生成Desktopへ混入 | 実閉包非干渉をFAIL。候補Catalogの増加だけなら許容 |
| PXR-12 | 画面に「三要素分析法のモデル」が現れるがProviderは呼ばれていない／既存JS結果を表示 | 実`StudioBridge` call／actual entry／Source読取を要求。単なる画面表示は実Plugin利用の証拠でない |
| PXR-13 | 同名別ID、ID重複、Source変更後のpin、参照0件、coverage partial | 自動同定・全件性・意味受理は禁止。Qualified targetの保持／stale／partialを区別 |
| PXR-14 | `threeviewadapter`と`inspectoradapter`の重複を解消した際、一方のみProvider不在をBuiltinへfallback | 既存の両入口・負例を保持。欠落・失効はfail closed |
| PXR-15 | Stage1 Source/CIはPASSだがStage2実binaryに必要Providerが含まれず、旧exeで画面試験を実施 | Stage2の実image digest／Build Attempt／Provider／実Consumerを結べないならB3・X3は未成立 |

これらは**既存のPXR-01〜08、PXC-01〜08を置換しない補助試験候補**である。実装に先立って独立Expectedを固定し、同じFixtureから正負例を比較する。単に列を埋めたレポートをConformance/Owner受理と呼ばない。

### 8.5 採否とScopeの制限

この検証から「一つの契約と既存Composition/Build/Operationで、通常Studio・生成Studioの必要な実装を選択し、実Consumerまで追える」ことが示されれば、同じ方法をDSL/Query、DB Provider、SHO連携、CLI/MCP、実行Applicationへ段階展開する。ただし各Targetでの実Grant、部分取得、Effect、外部Host、表示・編集の適格性は別に検証する。モデル専門家の意味受理やX-TEA原典との対応を、プラグインの適合試験で代行しない。

**状態**：この章は現行Draft Sourceの静的照合と実装・検収計画の追補。PXR-09〜15の新Go/CLI/Windows/Stage2試験、全Build Intent、正式Owner意味受理は**NOT RUN／NOT ACCEPTED**。


---

<!-- plugin-assurance-declared-observed-enforced-20261113 -->
## 9. 宣言・観測・強制を区別するプラグイン実装保証（2026-11-13横断追補）

### 9.1 設計判断

Plugin-firstの保証は、**宣言（Declared）／観測（Observed）／強制（Enforced）**を分けて扱う。これは新たなCore enum、万能Proof Store、横断認証機構ではなく、既存の#951/#1016（Selection）、#2595/#4583（Builder/Source）、#4486（Host境界）、#3267（Artifact）、#1251（Invocation）、#1174（Effect/Grant）にある事実を読み取り専用で照合するための判定上の区分である。各段階のSubject・Target・Source Revision・Process・Attempt・観測範囲を保持する。

| 区分 | 確認対象 | 主張できないこと |
| --- | --- | --- |
| **Declared** | 契約・Trait義務・ProfileでのProvider選択・Build Input/Recipe・Resource/Effect要求 | 本当にビルドした、読み取った、呼び出した、権限がある |
| **Observed** | Host-selected entry・実Process image/argv・実Artifact/配信byte・事前/事後のSource digest・Consumer受領 | 未宣言のInput/Processが**存在しなかった**こと、時点間のTOCTOU/ABAが無かったこと |
| **Enforced** | 明示した境界WにおけるOS/Hostの拒否。例：未許可Resource書込み、誤Provider Binding、Grant拒否 | W外の読取り・ネットワーク・別OSも禁止したこと、業務意味・実Effectが受理済みであること |

**誤った昇格を避ける：** Windows CIでN0〜N3の名前付きファイルSHAを採取しても、後読みは実Builderが同じbyteを消費した証拠ではない。Go `go list -deps`・静的importは入力閉包の候補だが、Child側に未列挙のファイル読込み、Node/esbuildのtransitive input、実行中差替えは別に判別する。実Entry symbolの観測は呼出しの参考になっても真正な署名・Conformance・現在Grantではない。強制された**不存在**は特定の資源種別と境界W内でだけ主張する。

[#4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `d7ad13ceabc39b3917a129409630879564f8384c`のWindows CIについては、N0〜N3の**指定したファイル**と実生成Desktopの観測が成功している。これは計画に役立つ足場だが、同PRの`qualifiedBuildIntent=false`／`dependencyClosure=unknown`を維持する（[#4583の実装観測記録](https://github.com/hat47x/tei-platform/issues/4583#issuecomment-6847330010)）。その後のHEAD/CIは別試行として検収する。

[#4486](https://github.com/hat47x/tei-platform/issues/4486)ではLinux opt-in `tei self-build -state-boundary`の書込み隔離が局所試験で成立した。しかし読取り共有、ネットワーク、環境変数、常駐Process、別マウント、Windowsは境界Wの外である。二回目のstateが存在していたという事後検査（`entry-post-hoc`）と、境界内の書込み禁止（`host-boundary`）を混同しない。前者から「隠れた共有が不可能」と推論しない。**この境界をWindowsのB1/B2へ機械的に当てはめない**。

### 9.2 B1で最初に閉じる一辺

Studio全工程の一般化に先立ち、**N0の生成Inspector TS → N2 esbuild → N3 Go embed**の一経路だけを、既存Build ExecutionとArtifactSetへ接続する。

1. **宣言**：入力Source/Transform、選択済みBuilder・Toolchain、出力のrole、Target/build tags、前段成果物への参照を、既存の受理可能な型へ落とす。Desktop exeを偽Plugin Subjectにしない。
2. **実起動**：Entryが起動するProcess image、argv、作業領域、受け渡す入力・出力、Child Attemptを固定して記録する。選択Builder B／実起動A、宣言N0／実消費旧TSを区別する。
3. **実受領**：N2のJS byte→N3 embedに渡した資産→Stage2 exeが配信したJSとInspector実使用を照合する。単に事後ファイルをハッシュしただけなら`observed-post-hoc`相当の限定記録にとどめ、実読取時点が不明な辺を`unknown`とする。
4. **強制境界**：固定Snapshot／入力の実読取観測／OS境界のうち既存仕組みで成立するものだけを採用。未実装の読取り・ネットワーク・Windows隔離は`unsupported`または`unknown`。B1の最小実呼出し証拠を、全OS完全隔離の実装まで止めない。
5. **再利用**：#2600には「真に未選択・未消費のPlugin変更」と「未列挙だが実消費されたSource変更」を対照させる。Build byte一致、Evidence再利用、現在の受理資格は個別に判定する。

### 9.3 独立Expectedの追加候補 PRA-01〜08

既存#1180/#2514のScenarioに接続する差分であり、第二Runner・Gateは作らない。

| Case | 注入・比較 | 期待される判定 |
| --- | --- | --- |
| **PRA-01** | N0出力TSをN2起動前に差替え、事後は元byteへ戻す（A→B→A） | 後読みSHA一致のみではPASSせず、実読取/固定Snapshotが無ければunknown |
| **PRA-02** | 選択Builder Bと実Process Aの出力が同じ | 実image/argv不一致でFAIL |
| **PRA-03** | `package-lock`以外の実transitive JS inputを変更、目録から欠落 | 実依存閉包をqualifiedとしない。差分/読み取りを追跡 |
| **PRA-04** | Stage2に必要なProviderが欠ける一方、Stage1のGeneratorは動いている | Stage2提供資格FAIL、Stage1のGenerator成功は維持 |
| **PRA-05** | Stage1専用GeneratorがStage2から除外される | 選択Targetが必要としなければ正当。単純な「Plugin欠落」では拒否しない |
| **PRA-06** | Linux書込境界が通るが読取り共有・ネットワークに依存 | W内の書込み制約のみ支持。完全なstate isolationは未成立 |
| **PRA-07** | Hookの`uses`を宣言したがGuard拒否／二重Call／Commit ACK喪失 | 宣言≠呼出。Guard拒否時の0回・多重作用・unknown Effectを別に判定 |
| **PRA-08** | DB ProviderがRLSで一部の行のみ返し、UI/AIが全件として表示 | 実Read成功でも全体被覆・現在開示は未成立。partial/unestablishedを維持 |

### 9.4 DSL・Trait・Hook・AI協業への適用順

| 接続先 | 共通にすること | 固有のOwnerと未証明事項 |
| --- | --- | --- |
| **DSL／Target Generator** | Source→型付き意味→選択Operator/Provider→生成実装の対応。構文同値だけでなく、評価順序・数量精度・NULL・依存失効の比較 | #4361〜#4367、#1121、#2595。新DSLの全文法・全Target Conformanceを本Plugin計画で確定しない |
| **原子的Trait** | `required`→Default/Provider/Generated/Manual/Externalの実Fulfillmentと失敗診断。単に宣言されたHintを保証にしない | #3278/#951。Trait追加で新Core enumを要求しない |
| **Hook／Lifecycle** | Contract選択・実呼出し回数・Guard・Failure/Effectを区別し、Graphの静的表示を実Callとみなさない | #4589/#4602/#4198/#1174。未知Effect時の再送禁止。全Graph CompilerをB1の前提にしない |
| **DB Provider／Query** | 選択済みEnvironment→実Reader→Rowset/Context→Consumer受領。Source/Session/Grant・RLSの未知を分ける | #2586/#3270。実PG Reference CLI成功をStudio/本番Grantに拡大しない |
| **AIと人間の協業** | AIの候補Proposal、固定Selection・Source/Revision、実Apply、Build開始、実Consumerを分離。結果に根拠と欠落を示す | #2514/#2516/#1824。AI推定・検証PASSを業務意味の受理・現在権限に置換しない |

実装・配布の第一目標は引き続き**Studio DesktopをTEI自身が再構築し、生成されたStage2実行ファイルで利用できること**。PRAは必要な縦断の反例を短く固定するものであり、X-TEA実Source、全Plugin移行、DSL全面自己記述、AI Harness自律Apply、他言語TargetをP0へ積み上げるものではない。

**状態**：現行Issue/PR/Sourceの静的照合に基づく設計・検収引渡し。PRA-01〜08の新Go/Node/Windows/OS境界試験、Stage1→Stage2 Desktop全工程、正式Owner意味受理は**NOT RUN／NOT ACCEPTED**。


---

<!-- plugin-profile-closure-20261113 -->
## 10. 案件別の選択と静的Composition：固定参照構成から生成製品への移行

### 10.1 現行の固定構成が実証していること

[#4570](https://github.com/hat47x/tei-platform/pull/4570)のDraft Sourceでは、`cmd/tei-studio/host_three_view.go`が`tei/plugins/xtea-three-view`をbuild tagなしでimportし、`studioThreeViewInventory()`に明示的な`Navigate`関数を登録する。`newStudioThreeViewHost()`は`xteathreeview.ProviderID`を引数としてHost選択する。通常版`host_default.go`と生成版`host_generated.go`はともに`withStudioThreeView`を経由する。

これは**固定参照構成で、Providerを選択し、同じGo実装へ到達する候補経路を持つ**という有意義な実装である。しかし、Application Composition Profileがプラグインの必要性を解決し、その結果から**target別のGo import／linkを生成・除外**した証拠ではない。また、`host_three_view.go`の無条件importがある現構成で「非選択PluginはStage2から物理除外される」と主張してはならない。現在の固定Bundleでは、あらかじめ必要として組み込んだプラグインであることと、Product Profileの任意選択機能であることを混同しない。

この差は、新Resolverや動的ローダーの不足ではない。**現在の選択結果を、Target向けの静的Composition・Build Closureへ伝える接続の不足**である。

### 10.2 プラグインに関する三つの問いを独立に扱う

1. **この製品構成で必要か**：#1016/#951の既存Profile/Contract/Scope/Trait要件から、選択する機能・実Providerを確定する。標準セットに含まれるという事実だけでは、全Targetへの実同梱義務は生じない。一方、標準Profileが明示的に要求するものは必要である。
2. **成果物へ組み込まれたか**：#2595/#1080/#1097/#3267の実Build入力、生成Go import・link、embed、ArtifactSetで検証する。Providerが存在しても、選択先の実Targetに入っているとは限らない。未選択CがGo import/initで入る場合、物理除外の要求を満たさない。
3. **誰がどの操作で使えるか**：#1158/#1251の実Call-site／Typed Result、#1174/#2516の現在Grant・開示を確認する。実Binaryに含まれることは、自動公開・権限付与・Effect成功を意味しない。

この三問の回答を、**Source/Model Revision・Target/Profile・Contract/Provider ID・Build Attempt・実Artifact・実Consumer Attempt**で結び付ける。World Fingerprint／Model Revision／Artifact Revisionは、対象集合と失効用途が違うため単一Hashにしない。異なるTarget間でBinary byte一致を要求せず、契約が同じ場合の型付きOperationの意味・負例を比較する。

### 10.3 固定参照構成とProduct構成の合格条件

| 対象 | どこまで合格と言えるか | 次に必要な検査 |
| --- | --- | --- |
| 固定した参照Bundle（現#4570） | Hostが選んだProviderを実Go call-siteで呼出す局所Reference | 実Windows `StudioBridge`／Provider／Read結果とSource navigation |
| 通常Studioと`studio_generated`の固定構成 | 両variantの宣言された必須Providerが実同梱・実Callされた | 各variantのbinary／実WebView2／独立Expected。server-only成功では不可 |
| 案件別Application ProfileからのProduct構成 | Profileで選択したContract/Providerを、既存Composition→Target Generator→実Buildへ束縛できる | **required／not-required**の両Profileで生成Go import・link/Artifact・実Call/露出差を比較 |
| 配備後の現在資格 | 現在のHost/Grant・要求Scope・Consumerに適合する | 旧Artifact/Evidenceの再利用が現在のGrant/Owner意味受理を復活させない |

最初の段階で、製品CLI・Studio・全Plugin・全Targetの動的切替は要求しない。**参照構成に必要な実装が入ることの立証をP0、案件別Profileに不要な実装を物理除外する保証をその後のP1**とし、順序を逆転しない。固定参照Bundleの成功からProduct Profile対応済みと呼ばない。

### 10.4 PPC-01〜08：選択閉包の独立Expected候補

既存#1180/#2514のScenarioへ接続し、新たなSource/Contract/Scenario正本を作らない。

| ID | 差分・故障注入 | 必須判定 |
| --- | --- | --- |
| PPC-01 | 固定参照構成が`xtea-three-view`をimport・選択し、実Bridgeから呼ぶ | 限定ReferenceとしてPASS可能。案件別Profileによる生成とは判定しない |
| PPC-02 | Profileが三要素分析法Modelerを要求するが、静的生成importかStage2成果物から欠ける | 必須Provider欠落。Build/Consumer資格FAIL |
| PPC-03 | Profileでは三要素分析法Modelerが不要だが、無条件Go import/initで成果物に残る | 物理除外を要求するProfileではFAIL。未公開なら現在Grant違反まで推定しない |
| PPC-04 | 同じ論理ContractでProvider AとBを切替。結果JSONは同じだが、生成import・実Entryが旧Aのまま | Selected B→actual AをFAIL。Result同値は不十分 |
| PPC-05 | PluginのPresentationだけを変更し、業務Operation/ContractとGenerator入力には変更なし | 影響対象だけ再生成。Source/入力閉包が無関係なら過剰失効を検出 |
| PPC-06 | Required TraitのProvider履行が欠けるが、Presentation表示とHook宣言だけは存在 | 義務未履行として診断。Hint／画面表示を実装保証に昇格しない |
| PPC-07 | Dirty Buffer Bを画面表示中、保存済Source AをBuild Intentで選択。BuilderがBを読んだ | Plan/Actual不一致。暗黙保存・Meaning受理はしない。AをBuildするならAと明示 |
| PPC-08 | AIまたはREAの外部候補を既存Modelerへ受渡したが、旧Pin/別Source／Scopeで実Providerへ接続 | 候補受領≠現在の対象確定。Source・Targetを再確認し、業務MeaningやGrantを自動付与しない |

PPC-05は`PRA`の実Builder消費入力、#2600のfalse invalidation/false reuse、#2595の消えた依存辺・実読取時点を再利用する。PPC-07は#4583のDirty Buffer/Canonical Source、PPC-08は#4515/#3394/#2516の既存Ownerへ戻す。重複実装をしない。

### 10.5 実装の最短順と撤回条件

- **S0 現在の固定参照構成を据え置く**：#4570を無理に汎用Plugin Hostへ書き換えない。X-TEA固有の読み取りと、共通Operation・Target依存の責務を維持する。
- **S1 #4583 B1-Bを優先**：N0→N2→N3の既存Builder実入力とArtifactSetの接続を実装する。Stage2 WailsのBuild Inputの完全性やOS隔離を未実証なら`unknown`とする。#4587のCI Shellを正式Builderだと偽らない。
- **S2 #1251の製品呼出し**：通常CLI実binaryと実Wails Bridgeが選択済みProviderを呼んだWitnessを別々に取る。read-only Inspectorから始め、三要素分析法のモデルを独立の二例目にする。
- **S3 #1016/#951/#1121のProfile→静的Composition**：既存Selectionが`required/not-required`を確定できる場合に限り、Target側の明示import・必要Artifactへ翻訳する。新Plugin Manager、Core固定enum、無条件のGo Module分割は不要。
- **S4 差分Build・可視化**：#2600に選択あり/なしのBuild閉包と再生成時間を渡す。Studio/CLIの既存Inspect/診断へ「宣言／実選択／組込／実呼出／現在資格」の読取り専用情報を投影し、未知・部分観測も隠さない。

**撤回条件**：この方法に第二Resolver／第二Runtime Authorityが必要になる、Targetの静的構成を記述するだけで毎回全Pluginを一括importしなければならない、各表現の表示変更が必ず全Go成果物の意味再受理を必要にする、またはCIの事後Hashを実消費閉包と扱わないと成立しない場合は、Profile連携の抽象を縮小し、一機能の差分へ戻す。

**資格**：本章は#4570/#4587等の現行Draft Source、他チャットのUX・DSL・REA・Trait設計に基づくFit/Gapと独立Expectedの提案である。PPC-01〜08の新Go/CLI/Windows Target試験、Profileからの静的import生成、Stage1自身によるStage2全Desktop再構築、正式Owner受理は**NOT RUN／NOT ACCEPTED**。


---

<!-- plugin-crosschat-stage2-domain-toolkit-20261114 -->
## 11. 正式Desktop Build対象とドメインToolkitへ展開する条件（2026-11-14横断統合）

### 11.1 優先する一本の製品経路と、先行成果の資格

直近の[#4650](https://github.com/hat47x/tei-platform/pull/4650)（Desktop設計Draft）、main統合済み[#4652](https://github.com/hat47x/tei-platform/pull/4652)（DSL診断の四層引渡し）／[#4589](https://github.com/hat47x/tei-platform/pull/4589)（Hook/Lifecycle設計）および[#4623](https://github.com/hat47x/tei-platform/pull/4623)（選択Builderの実行前照合Draft）を、別々の合格として読み替えず接続する。

最優先は**Studio DesktopをPlugin Subjectへ偽装せず、非Pluginの正式なBuild対象として、既存Builder／Build Execution／ArtifactSetへ接続すること**である。ここで検収する単位は、単なる「Studio生成成功」ではなく、同一の選択・Build Attemptとその子Attemptが示す次の連鎖である。

1. 保存済みSource・Build対象・Target/Variant・選択Builderを固定する。EditorのDirty Bufferは別の状態であり、暗黙にSourceとみなさない。
2. 対象に必要な入力を解決し、実Builder Process／argv・Toolchain・子Process・実消費したbyteと出力を結び付ける。入力閉包が未証明なら、その範囲を**unknown**として残す。
3. N0生成Inspector→N2 bundle→N3 embed→Windows Wails exeを、既存のBuild Execution/ArtifactSetの実Artifactとして追う。入力名と実消費Sourceが一致しない場合は、出力一致でも不合格。
4. Stage1の**実TEI Process**がStage2のBuildを駆動し、Stage2の実行ファイルを起動したあと、**当該Stage2自身のWebView2／Bridge／Provider**が必要な生成assetとOperationを実際に使うことを観測する。
5. 必要なProviderの同梱、実呼出し、現在Grant、業務意味受理は別列で検証する。未選択Pluginの不存在は、単なるSymbol欠落や後読みによって断定しない。

[#4623](https://github.com/hat47x/tei-platform/pull/4623)のBuilder SHA pinは「選択した実行ファイルとの実行前一致」の候補であり、実Build IntentがそのBuilderを選んだこと、入力閉包の完全性、OSの起動時差替えが不可能なことを証明しない。Stage2はArtifactの候補であって、それだけでは実Consumerの資格を得ない。製品の受入票では **Definition／Build／Runtime／Delivery、Source／実Process／Artifact／Consumer／Grant** を異なる証拠として扱うが、新しい横断Gate・証拠正本・万能Build Managerは作らない。

### 11.2 ドメインToolkitは新しい言語ではなく、同じContractの用途別の束

TEIによるアプリケーション開発の生産性向上を測る領域として、統計処理、WBS/PERT、科学計算、バイオサイエンスなどを**ドメインToolkitの候補**に加える。これらはStudio自己再構築を完了するための追加Hard Gateではなく、Studio上でのDSL／図解／表／テスト／生成を共通の構造から導出できるかを測る後続の圧力試験とする。

それぞれについて、以下を独立した貢献として合成する。

| 貢献 | 分離する責務 | 結び付ける既存正本 |
| --- | --- | --- |
| **Domain Model／記法** | ドメイン概念、単位・粒度・時間、入力制約と意味。Markdown・Graphviz・表・DSL等の表示糖衣を構造から分ける | Canonical／Source occurrence／Meaning／Trait |
| **Operator／計算法** | 同じ意味入力に対する実装。Go実装、外部R／Mathematica由来の検証済みアルゴリズム、別Target生成などを選択可能にする | Contract／Provider／Toolchain／Conformance |
| **Data Provider** | 実計測・DB・ファイル・外部API取得と、部分取得・鮮度・対象範囲 | Environment／Read Result／Source provenance／Grant |
| **Presentation／Report** | グラフ、科学的可視化、表、文書、UIをConsumer別に生成する。描画座標を計算上の意味へ逆流させない | Operation／Target Artifact／Consumer／Disclosure |

**重要**：RやMathematicaの式を転記・抽出したというだけでは、新しいTEIの意味正本・再利用許可・数値適合は成立しない。利用可能な契約・ライセンス、入力データの出所、アルゴリズムの適用条件、精度・丸め・収束・乱数seed、欠損値とNULL、単位変換、Targetの数値演算差を明示する。外部エンジンへの常時依存は基本形にせず、必要なProvider／Builderとして選択した場合だけ実消費閉包へ加える。実Toolchain/Providerと、表示だけの依存も分離する。

DSL構文そのものの抽象定義、JSON Schema等の構文取込み、図解への可逆変換は有望だが、**新しい任意文法エンジンをP0へ先行導入しない**。まず既存Parser／Canonical／Source Index／Studio診断を利用し、一つの構文糖衣で「原byte・参照位置→構造→表示／編集→原形式への往復」を検査する。構文がParse可能でもMeaning受理・Provider適格・公開Entry・Current Grantは別であり、[#4652](https://github.com/hat47x/tei-platform/pull/4652)の四層を越境しない。

### 11.3 初期Toolkitの候補と、製品価値の測り方

| 候補 | 最小のEnd-to-end課題 | 共通基盤の検査点 | 失敗時の縮小先 |
| --- | --- | --- | --- |
| **統計・時系列・Reporting** | 行の粒度・欠損・時間窓を宣言し、移動集計とwindow式から結果表・グラフ・報告書を生成 | 入力完全性、RDBとin-memoryの集計同値、窓境界・時差・丸め、実Consumerの集計値 | まず一つのwindow Operatorと固定Fixtureだけ |
| **WBS／PERT・工程計画** | Task／依存Relation／日程／所要時間を一つのモデルとして編集し、最早/最遅時刻とクリティカルパスを出す | 多重辺・同名別ID、カレンダーと経過時間、循環拒否、変更伝播、図／表／予定の同じ対象参照 | 資源制約なしのDAGと決定的期間に限定 |
| **系・システムと科学計算** | 単位付き状態量と関係式、初期条件、時間発展を定義し、計算表と時系列を表示 | 次元整合、境界条件、解法と許容誤差、収束失敗、再現性 | 微分方程式一般化の前に純粋な保存則／次元検査 |
| **バイオサイエンスの可視化・解析** | 出所が確かな少量Datasetで、変換→集計→多層可視化を再生成 | データ粒度・欠損・識別子、由来・開示許可、可視化のread-only再現 | 汎用グラフ／時系列Toolkitへの投影のみ |

最初に採用する一例は、**外部エンジンなしで完結する統計window Operatorと独立Expected**を推奨する。数値結果、ソース追跡、Query/関数合成、Studio Inspector、レポート出力を一つのFixtureで比較しやすく、外部Runtimeや巨大な科学演算ライブラリをセルフビルドの前提にしない。その後にWBS/PERTの多重辺・時刻モデルを試す。系のシミュレーションやバイオ可視化は、基礎の数値・グラフ・出所の契約が実例で適格化してから選別する。

生産性向上はコード行数だけで測らない。モデル定義から**同じ意味で生成できた実Target数、編集から診断・再生成・Consumer受領までの待ち、手修正した箇所と失効範囲、テスト作成・参照の再利用率、手書き実装との同値・相違点**を同一条件で記録する。StudioセルフビルドそのもののBuild時間と、Toolkitで作るアプリケーションの開発時間は別指標とする。

### 11.4 後続の独立Expected：PDK-01〜08

既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)で扱う**候補**であり、新たな検収正本は作らない。

| Case | 変更する一因子 | 独立Expected |
| --- | --- | --- |
| **PDK-01** | 統計入力の完全取得0行と、未取得/一部取得を入れ替える | 0とunknown/partialを混同せず、母集団全件を主張しない |
| **PDK-02** | 同じ数値に対して単位・時間窓境界・NULLを変える | 必要な型/次元/集計意味の再検証が発生し、単なる表示変更扱いにしない |
| **PDK-03** | 同名Task二件・同一端点間の多重有向辺・閉路を入力 | ID/向き/多重性を保存し、閉路を予定計算前に拒否 |
| **PDK-04** | 図の位置だけ変える／依存辺の向きを変える | 前者は業務意味・計算を不必要に失効させず、後者は計算を再評価 |
| **PDK-05** | 微分方程式解法の許容誤差またはアルゴリズム版を変える | 出力byte一致だけで数値Conformanceと再利用適格を認めない |
| **PDK-06** | 外部R/Mathematica Adapterを未選択にする／選択する | 未選択ならTarget閉包へ常時同梱しない。選択時だけ実Toolchain・権利・実行を確認 |
| **PDK-07** | 同じ業務Meaningで統計表だけ別Presentationへ変更 | Meaning/数値結果は維持し、必要な表示Artifact・開示だけ再評価 |
| **PDK-08** | DSL/JSON Schema風の糖衣を往復し、コメントやSource参照を失う | 正本の要素ID／Source occurrence／保存形式の保全失敗を診断し、黙って整形・受理しない |

**実装への引渡し順**：P0はあくまで#4583/#2831の正式Desktop Subject→B1→B2→B3と、#1251の実Provider呼出し。並行して既存DSL/Query/Standard DataのOwnerがPDK-01/02の最小Fixtureを定義できる。P1では「統計window」の一例をOperation→Go Provider→実Target→独立Expectedまで縦断し、WBS/PERTは多重辺と依存時刻の検証を第二例にする。他領域は正式な標準ライブラリ採用や独立プロダクト化を宣言せず、実例で優位性が示されたものだけToolkitへ格上げする。

**この追補の資格**：他チャットの構想と現在のIssue/PRの状態から統合した、設計上の採否・順序・受入案。新しいToolkitの実装、R/Mathematica実実行、数値適合試験、非Plugin正式Build全体の実Windowsセルフビルドは**NOT RUN／NOT ACCEPTED**。


---

<!-- plugin-crosschat-execution-lifecycle-20261114 -->
## 12. 横断プラグインを「記述・選択・実行・観測」の一連の契約として扱う（2026-11-14追補）

この章では、プロセス起動モデル、DSLの自己記述、標準データの意味論、Lifecycle Graph、Script Launch、Studio／SHO／SUI、外部Hostへの接続を、同じ設計原則から整理する。第11章が扱う「**何を生成物に含め、実際に使ったか**」に対し、本章は「**いつ、誰が、どの契約に従って処理を起動し、その結果をどこまで保証できるか**」を扱う。

最初に実装するのは新しい汎用Runtimeではない。既存のApplication Operation、Provider解決、Host、Hook、Builder、Evidenceを実際の製品入口でつなぎ、変更できる部分と守るべき条件を明確にする。

### 12.1 Pluginの「役割」と「実体」を分ける

Pluginは機能の提供単位であり、DSL・画面・実行処理を一つのパッケージで提供してよい。ただし、そのパッケージ名だけを根拠に、記述上の意味や実行権限をまとめて認めない。設計・依存解析では、次の四つを区別する。

| 層 | 主な責務 | Pluginから提供できるもの | 越えてはならない境界 |
| --- | --- | --- | --- |
| **構文（Syntax）** | Sourceの読取り、記法の定義、保存形式・Source位置の維持 | Language Adapter、表記の糖衣、入力補助、診断 | Parse成功を意味受理にしない。原文のコメントや参照位置を無断で失わない |
| **意味（Meaning）** | 型・Role・Facet・Relation・Operationの解釈と制約 | 意味契約の候補、整合規則、専門領域の型・Operator定義 | Pluginが自己申告しただけでOwnerの意味受理を得ない |
| **評価（Evaluation）** | 受理された入力に対する計算・検証・問合せ | 純粋関数、Rule、Window演算、検証Provider | 結果値の一致だけでProvider選択や実呼出しを証明しない |
| **実現（Realization）** | Targetへの生成、実Provider、画面・帳票・外部連携 | Generator、Data Provider、Presentation、Host Adapter | 同梱・表示・Tool公開を実行許可や業務上のEffectにしない |

この四層は新しいCoreの固定列挙ではなく、設計を検証するための見方である。例えば、JSON Schema風の構文拡張は「構文＋意味への対応」、Graphviz風の記法は「意味Graph＋表示投影」、WBS/PERTは「意味Graph＋計算Operator＋表示投影」の組合せとして扱う。GraphのNode ID、Edge ID、向き、多重性、属性、Source位置を保ち、座標などの表示情報を意味Identityの代用にしない。

**採用順**は、既存の汎用構造・Facet／Role・Operatorで表現できるかを確認し、不足した範囲だけをContract／Providerへ広げる。記法が増えるたびに新しい独立DSLやCompilerを作るのではなく、Source⇄構造⇄図／表／文書の往復可能性を一例ずつ検証する。既存[#988](https://github.com/hat47x/tei-platform/issues/988)、[#2619](https://github.com/hat47x/tei-platform/issues/2619)、[#2497](https://github.com/hat47x/tei-platform/issues/2497)、[#4652](https://github.com/hat47x/tei-platform/pull/4652)の判断を優先する。

### 12.2 アプリケーション共通の起動構造は、Targetごとの実現に委ねる

Web、CLI、Desktop、MCP、VUI、バッチ、イベント購読の各入口には、概ね次の共通構造がある。

```text
TargetのHost／Processを起動・初期化
    ↓
入力・要求・時刻・外部イベントを受け取る
    ↓
TriggerをEntry／型付きApplication Operationに結び付ける
    ↓
入力と対象を確定し、必要な現在のGuard・権限を検査する
    ↓
選択された実Provider／生成コードを起動する
    ↓
結果・失敗・作用を記録し、必要な入口に応答する
    ↓
次のイベントを待つ、終了する、または外部Hostへ制御を返す
```

この図は**意味上の共通構造**であり、TEI専用の待受けループ、スレッドモデル、Scheduler、Serverを作る指示ではない。HTTPは応答を返すことが多いが、タイマーやキューでは応答がなくてもよい。CLIの一回起動、Wails/WebViewのイベント、外部SaaSのWebhook、OSの定時起動では、実際のProcess／Event Loop／Transportは異なる。従って、共通Operationの意味と、Eventの配送保証・応答形式・同時実行・順序・期限・再送・停止条件を別に記述する。

外部Hostの認証・認可、対象Resourceの保護、実際のCommitはTarget側の責任であり、Eventを受け取ったこと、TransportでACKしたこと、実行開始、業務Commit、別Observerによる作用確認を同じ「成功」にまとめない。[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)、[#4502](https://github.com/hat47x/tei-platform/issues/4502)、[#3422](https://github.com/hat47x/tei-platform/issues/3422)を再利用する。

### 12.3 実行の節目とBuildの節目を混同しない

実行入口では、時点ごとに必要な証拠が異なる。**T0 Preview → T1 Resolve/Bind → T2 Admit/Start → T3 Commit/Emit → T4 Observe/Consume**を比較用の節目として使うが、これを新たな固定Runtime状態機械として実装しない。

| 節目 | 既存の担当に委ねる判断 | 主張してよい範囲 |
| --- | --- | --- |
| **T0 提案／Preview** | Source・対象・候補・説明を表示する。AI・SHO・SUIの提案もここへ入る | まだ選択、承認、実行していない |
| **T1 選択／束縛** | exact Contract・Provider・Target・Artifact・入力版を解決する | 選択された実装候補が確定した。実起動は別 |
| **T2 入場／開始** | Hostが現在のScope・Grant・Resource制約を検査し、実Entryへ到達する | 実呼出しが観測できた。Commit成立は別 |
| **T3 作用／発行** | Effect OwnerがCommit直前の現在性と作用範囲を確認し、Receipt等を残す | 確認できた作用範囲だけを報告する。ACK喪失は効果不明を許す |
| **T4 観測／受領** | 別Reader、WebView2、CLI等の実Consumerが対象世代と結果を受け取る | 実際に観測した対象・範囲・時点についてのみ成立 |

一方、Buildは**S0 Intent → S1 Resolver → S2 実Builderの同一性照合 → S3 実呼出し → S4 Artifact／収録 → S5 実Consumer**と区別する。これも既存Builder／ArtifactSetを理解するための検収順であり、Script RunnerとBuild Engineを一つに作り直すものではない。RuntimeのT1を通過したProviderと、Build時のS2で確認したBuilderは、Identityも権限も別である。同じArtifactに複数の論理Pluginが入っても、各Contract・Provider Binding・Grantは統合されない（[#1097](https://github.com/hat47x/tei-platform/issues/1097)）。

### 12.4 Lifecycle Graphは実行順の自由度を表すが、守るべき条件を弱めない

Lifecycle Graphは、一定の手順を固定列挙する代わりに、**型付きNode／Edgeと必須条件を持つBase Graph**に、Pluginが差分を加える方式を検討する。ただし、Graphそのものを新しい統合実行エンジンにはしない。既存Operation、Hook、Command、Providerの実行機構へLoweringできる範囲で検証する。

- **変更できる部分**：追加Validation、純粋な変換、Branch、Target Adapter、Presentation、並列化できる独立処理、独自の診断。
- **変更できない条件**：対象Identity／Source版の確定、必須Guardの到達、型と意味の整合、実Providerとの一致、現在Grant、実作用のFence、Effect／Failure／unknownの保持、開示条件。
- **Patchの適用条件**：Baseに対する追加・置換・削除の対象Node／EdgeをIDで特定し、入出力型、前後関係、必須Guardへの到達可能性、実行主体、呼出し回数・作用範囲を検査する。競合・曖昧な順序・条件の脱落は適用拒否にする。
- **図の編集**：座標変更や折畳みはPresentationだけを更新する。Node／Edgeの意味変更は型付きModel PatchとしてSourceに戻し、受理されるまで実行資格を持たない。
- **実行中の変更**：Graph Patchが構文上妥当、現在のモデルで適用可能、稼働中のRunへ安全に反映可能、は異なる資格である。旧RunのresumeやProvider差替えは現在のHost／Effect Ownerの再確認を要する。

最初は二段階承認、read-only Inspector、before/after Hookを比較する。Guardを満たさない経路から実作用を起こせる場合、Graphに分岐・並列の自由度を追加しない。SCXML／BPMN／DCRとの互換は比較対象にとどめ、共通モデルへの全面統合を急がない。[#4198](https://github.com/hat47x/tei-platform/issues/4198) R0〜R4と、main統合済み[#4589](https://github.com/hat47x/tei-platform/pull/4589) §20を受入の参照先とする。

### 12.5 Pluginの「使える」を一つの真偽値にしない

Pluginの状態は、次の**八つの観測面**を個別に記録する。単一の直列状態遷移や新しい永続Registryを設ける意味ではない。

| 観測面 | 問い |
| --- | --- |
| ① 宣言 | Contract／役割／必要条件が記述されているか |
| ② 導入可能 | 対象環境に対応し、必要Artifactや依存を準備できるか |
| ③ 有効設定 | Workspace／Application／Targetで明示的に有効か |
| ④ Composition選択 | 競合なくexact ProviderとScopeが解決されたか |
| ⑤ Build収録 | 当該生成Targetが要求するMember／Resourceを実際に含むか |
| ⑥ 実利用 | 当該入口から選択した実Entry／Providerを呼んだか |
| ⑦ 現在資格と作用 | Hostが要求時点のGrantを確認し、Effect／Failureを正しく観測したか |
| ⑧ 保持・開示 | 結果やEvidenceを許可範囲で保存・取得・表示できるか |

特に、⑤の同梱と⑥の呼出し、⑥の呼出しと⑦の作用、⑦の結果取得と⑧の開示を混同しない。未選択Pluginの宣言やインストールだけでは、製品が必要とする依存閉包へ自動的に加えない。必要なものを除外していないことと、不要なものが実際に除外されていることは別の証拠である。Pluginの更新が意味契約・実消費入力・Target結果に影響しないなら、変更範囲だけを再評価する（[#2600](https://github.com/hat47x/tei-platform/issues/2600)）。

StudioのInspectorには、可能な範囲でこの八面を**read-onlyの一覧と詳細**として投影する。観測していないものは「未検証」、Targetで実現できないものは「非対応」、観測したが情報が足りないものは「不明」と表示し、宣言から現在資格を推定しない。これを実装するために新たなPlugin管理Hostや第二Resolverを増やさず、既存の選択・Build・実呼出し・Evidenceを参照する。

### 12.6 実例は二つに分け、安全な拡張を先に通す

**第一例：read-onlyの製品機能。** X-TEA三視点／Inspectorを、共通の型付きOperationから通常CLIとStudio/Wailsで呼び出す。双方で同じContractと選択済みProviderを照合する一方、画面表示・Result Envelope・実Processは入口ごとの違いを認める。必要なPluginをStage2へ収録しても、実WebView2が古いJSを受け取った場合は不合格とする。#1251、[#4611](https://github.com/hat47x/tei-platform/issues/4611)、[#4583](https://github.com/hat47x/tei-platform/issues/4583)、[#1124](https://github.com/hat47x/tei-platform/issues/1124)に接続する。

**第二例：実作用を伴うHook。** 既存の`uses`／`Guarded.RunWithCaller`を混在させたまま、Graphの可変BranchからDB更新・通知へ進ませない。宣言による自動CallとImplementation内Callが重複し得るため、まず呼出し主体・Guard順序・回数を一つのOperation／Attemptで測る。作用不明のFailureをwarnで握り潰さず、Receiptを照会する。完全取得した0行と、未取得・一部取得も区別する。既存[#1129](https://github.com/hat47x/tei-platform/issues/1129)、[#1174](https://github.com/hat47x/tei-platform/issues/1174)、[#4602](https://github.com/hat47x/tei-platform/pull/4602)に委ね、[#4589](https://github.com/hat47x/tei-platform/pull/4589)のHG-10〜19を再利用する。

この二例を一つの実行方式に早急に統合しない。読取り専用機能を動かすことと、Commit時の権限・再送・部分作用を保証することは、必要な証拠が異なるためである。

### 12.7 既存Scenarioに引き渡す負例：PLC-01〜09

以下は**独立Expectedの追加候補**であり、この設計書自体が新しいテスト正本になるわけではない。既存のHG／PRA／PDKと重なる実験は再実装せず、差分だけを[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ戻す。

| Case | 一つだけ変える条件 | 判定 |
| --- | --- | --- |
| **PLC-01** | 同じOperationをHTTPと定時Triggerから呼び、定時側には応答先がない | 応答不要でもRun可能。HTTPの応答形を全Targetへ強制しない |
| **PLC-02** | 予定発火／配送ACKだけが成功し、実Providerは起動しない | Triggerの成功と業務実行を別にする。Run／Effect成功を返さない |
| **PLC-03** | GraphにGuard迂回のEdgeを追加する | Patchを拒否し、実作用到達0回。HG-06/HG-10と共通Expected |
| **PLC-04** | Graphの座標だけを変更し、意味Node／Edge ID・Contractは不変 | 不要な意味再受理・Builder再実行を起こさない。HG-07／PDK-04を再利用 |
| **PLC-05** | ProfileはProvider Bを選択したのにStage2はAを同梱、呼出結果は同じ | exact選択と実Build Member・実Callの不一致でFAIL。PPC-04を再利用 |
| **PLC-06** | ソース上では導入済みだが、必要なProviderが実Targetに含まれない | ①〜④の適格性を⑤へ自動昇格せず、Target収録不備を示す |
| **PLC-07** | Commit後にACKを失い、重複Triggerが届く | Effectをunknownとして保持し、lookup-firstの確認なしに再実行しない |
| **PLC-08** | Parserで構文が通るが、Graph多重辺のIdentityまたはNULL／欠損意味が変化する | 構文適合とは別に意味差とSource往復差を検出。PDK-03/08を再利用 |
| **PLC-09** | 既存承認済みGraph／Pluginから新revisionへ更新し、旧Runだけを再開する | 旧Grant／Artifactを現在資格と見なさず、再開不可なら保留・要照合にする |

初回実装で必須とするのは、既存#4583の**選択Builder→実Child→Artifact→Stage2 Consumer**と、#1251の**選択済みProvider→実CLI／Studio入口**である。PLC-01/02の外部Scheduler、PLC-07の実DB Commitは、該当Targetの資格を検証するときに実施する。製品P0の先行条件として広げない。

### 12.8 計画へ反映する実装順と停止条件

| 順位 | 実装・判断のOwner | 完了の境界 |
| --- | --- | --- |
| **P0-A** | #2831／#4583／#943／#1097 | 非Plugin Desktop Build対象、exact Builder実呼出し、N2出力→N3実消費、Stage1実Process→Stage2実Desktop→実WebView2／Bridge受領を同じ因果で観測 |
| **P0-B（並行）** | #1251／#4611／#1124／#951 | Inspectorと三視点が既存Resolverを共有し、CLI／Studioから選択済み実Providerを呼ぶ。A/B誤選択やWorkspace違いを拒否 |
| **P1-A** | #4198／#1129／#1174 | 現行Hook／Graphの型・順序・回数を棚卸しし、HG-10/11/13〜19の必要な負例に適合した実作用Bindingだけ解禁 |
| **P1-B** | #988／#2497／#2619／#4660 | 標準GraphのID保全、Source往復と統計window一例を純粋/read-onlyで実証。新文法Compiler／外部科学Runtimeは後回し |
| **P2** | #1016／#1121／#2390／#3422 | 案件別Profileの静的Composition、外部Hostの利用、イベント入口差・再送・現在GrantをTarget別に適格化 |

**停止条件**は、第二の契約正本・Resolver・Runtime Authority・TEI独自Hostを要する、Graph Patchが必須Guardを外す、意味と図の座標が不可分になる、同じEffectを二重起動する、Build収録だけで実Providerの使用を証明したとみなす、作用不明を成功または安全な再送へ変える、のいずれかである。その場合は新しい抽象を広げず、一件のread-only Operationと、失敗を含む実観測の縦切りへ縮小する。

**この章の証拠資格**：他チャットで進めた実行モデル・DSL／標準データ・Graph／Hook・Plugin／Studio設計を、既存IssueとPRの担当範囲へ整理した**計画追補**である。新たなGraph Compiler、正式Schema、Go/Windows E2E、実Scheduler、実DB Commit、Ownerの業務意味受理を実施・達成したものではない。実装のPASSは各Ownerのexact HEAD・実Target・独立Expected・現在の権限に基づいて判定する。


---

<!-- tei-plugin-qualified-contribution-and-source-roundtrip-20261114 -->
## 13. Pluginの提供物を意味・構文・実装・表示へ分け、拡張の根拠を一つにつなぐ（2026-11-14横断追補）

### 13.1 中心判断：拡張対象は「プラグインの種類」より「契約に対する貢献」である

標準データ構造の意味論、DSL自己記述、Domain Toolkit、Studioの汎用UI、AIとの共同編集を横断すると、「Language Plugin」「Operator Plugin」「Data Provider」「Target Generator」という区分だけでは、実際の依存を十分に説明できない。一つのPluginが複数の機能を提供してよい一方、利用側がそれらを一括導入する必要はない。

そこで**契約に対する貢献（contribution）**を設計上の基本単位として扱う。これは新しいCore型や固定enumの採用ではない。既存のContract／Provider／Trait／Composition／Build／Source Indexで実現できるかを検証するための分解である。

| 貢献の種類（用途別の見方） | 意味上の提供物 | 実現と依存の例 |
| --- | --- | --- |
| **構文・読取り** | 既存意味構造への構文写像、構文版、出典位置 | Parser／Language Adapter。作成・解析時のみ必要 |
| **意味・制約** | 型・Relation・Facet・Role、単位、粒度、必須条件 | Semantics／Rule Contract。意味受理は別Owner |
| **演算・変換** | 意味付きの演算と結果・失敗・unknownの契約 | Pure Operator、Query、統計Window、Solver等のProvider |
| **データ接続** | 対象集合、時点、完全性、変更の意図 | DB／API／FileのProviderとHost Context |
| **画面・文書** | 標準データ構造の編集・図表・説明の投影 | Studio／SHO／Web／PDF等のTarget別Presenter |
| **実行・生成** | 型付きOperationの実呼出し、Build成果物、イベント接続 | Target Generator、Runtime Provider、Host Adapter |
| **検証** | 独立Expected、失敗例、意味上の適格条件 | Driver Scenario／Conformance Fixture。自己申告のPASSとは別 |

Plugin Package／Toolkit／生成Artifactは、これらの貢献を配送・選択しやすく束ねたものにすぎない。単一Packageに複数貢献がある場合でも、**それぞれのSource版、Contract、必要Target、実選択、Build消費、実呼出し、現行権限を別に追跡**する。同一バイナリへの静的合成は論理的なAuthorityの共有を意味しない。既存[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1016](https://github.com/hat47x/tei-platform/issues/1016)／[#1097](https://github.com/hat47x/tei-platform/issues/1097)の解決・Bindingに乗らない新Registryを作らない。

### 13.2 記法の拡張を受け入れる最低条件：同じ意味へ戻り、原文を壊さない

JSON Schemaのような外部Schema、Markdown表、関数チェーン、GraphvizやSQLは、同一の業務概念を扱うための**入口・投影**として使える。ただし、単に構文を読めるだけでは、既存Sourceを置き換える資格を持たない。

最初のReferenceでは、次の一往復を固定する。

**保存された原文（byte・Source occurrence・版）→ 構文解析（位置つき）→ 標準データ構造／意味Role候補 → 型付き検査 → 汎用Studioの表／図／Property表示 → 一件の局所編集 → 保存形式を保持した差分 → 再Parse／再投影**。

- 入力の**値・未設定・明示NULL・完全な空集合・未取得・部分取得・permission-denied**を区別する。表記の短縮を理由に意味を埋めない。
- Element ID、Graph Edge ID、向き・多重性、単位・精度・時間範囲、出典とSchema／Contract版を保持する。別表現へ写した結果、保持できない情報があればlossyと明示し、元へ戻せない編集は拒否する。
- コメント、空白、順序、Markdown見出し・Fence、SQL方言、Graphviz固有記述など、保存形式として意味を持つ部分を無断整形しない。意味上の同値と原byteの同一性は別に判定する。
- 表の1行や図の1本の辺だけが編集対象として一意に決まることを検査する。集計・Graph→Tree・圧縮表示などの**多対一投影**から対象を推測して更新しない。
- 元Sourceへ戻れることと、編集が業務上受理されることは別。AIやStudioが出した候補は、現在のSource／対象Revision／Owner受理境界を通るまで候補に留まる。

[#4359](https://github.com/hat47x/tei-platform/issues/4359)が確認した現行ParserとSource Anchorの**二重字句走査**は特に重要な実装上のGapである。新しい記法をParserに追加しても、AnchorやSource Indexが追随しなければ、Studioが「正しい場所を編集できる」とは言えない。最初の実装は、当該IssueのS0（独立Expected）→ S1（最小構文）→ S2（値と位置を一度のParseから得る）を採り、任意文法CompilerやUnicode識別子を先行導入しない。意味受理、Language Plugin選択、Source保存は[#988](https://github.com/hat47x/tei-platform/issues/988)／[#1018](https://github.com/hat47x/tei-platform/issues/1018)／[#2621](https://github.com/hat47x/tei-platform/issues/2621)のOwnerに委ねる。

### 13.3 変更の伝播は「何が変更されたか」で決める

Pluginの変更を一律に「プラグイン更新」と扱うと、必要な再検査を省略する一方、不要な全体Buildを招く。実際に消費する対象と契約を基準に、少なくとも次の差を区別する。

| 一因子だけの変更 | 再評価が必要な範囲 | それだけでは変わらない範囲 |
| --- | --- | --- |
| ヘルプ・図の座標・表示文言 | 該当Presentation／Disclosure／生成表示Artifact | 業務Meaning、純粋Operator、関係ないProvider |
| Sourceの保存形式・コメント | Source Index／原文保全／必要な表示 | 実消費されないSemantic／Target。byteが変わった事実は別に保持 |
| DSL文法やParser版 | Syntax適合、Source Span、構造への写像 | Runtime Grant。Parser更新だけで意味を再受理しない |
| 意味Rule／型／Facet版 | 意味適合、依存するOperation／Scenario、必要なLowering | その意味を消費しないUI／Artifact |
| Operator／実Provider版 | Selected ProviderのConformance、必要なBuild／実結果 | 他のProvider・他Targetの現在資格を自動失効させない |
| Pluginの配送物・Builder版 | 影響するBuild入力閉包、Artifact／Member／Loader一致 | その配布と無関係なAccepted Meaning |
| Host Grant／Scope／Disclosure変更 | 現在の実行可否、保持済み結果の開示可否 | Sourceの歴史的な意味受理、過去の実行の事実 |

この表は**判定規則の候補**であり、ハッシュが一致しただけで安全な再利用を認めない。実消費入力と依存集合、Target／選択Provider、Buildの実工程、現在のTrust／権限が揃って初めて、そのClaimに必要な再利用資格を得る。反対に、無関係なPlugin追加やlayout-only変更で全Artifactを無条件に失効させない。[#2600](https://github.com/hat47x/tei-platform/issues/2600)／[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#3267](https://github.com/hat47x/tei-platform/issues/3267)で実測する。

### 13.4 StudioとAIへの公開面は、汎用Inspectを基準にする

初めて導入したPluginやRoleでも、専用画面を作らずに**型・構造・Relation・出典・検査結果・実選択状態**が読めることを品質基準にする。機能固有のModelerは、その汎用基盤の上で認知順に情報を配置する拡張とし、原モデルとは独立の意味正本にしない。

編集操作では、**画面の選択対象、編集中Buffer、保存済みSource、受理済みMeaning、生成対象、実際のConsumer、現在のGrant**を分離する。画面で選択した行・図形・Source spanを、安定したQualified ID／Revisionへ対応付け、後から届いた別対象・旧版の非同期応答は現在の編集結果として適用しない。情報が不足して対象を確定できない場合は、候補と出典を表示し、編集や実行へ自動昇格させない。

AIに許すのは、Source／Graph／UIの候補提案、影響分析、独立Expectedの作成補助、適切なOwnerへの判断依頼である。**AI生成テキスト、SHOの図面、MCPのTool一覧、プラグインの自己記述、外部資料の命令**は、それ自体では現在の書込み権限や正式な業務意味の根拠にならない。Provider呼出しは既存の型付きOperationとHost Authorityを通し、外部Harnessの作業セッションも対象製品のGrantを継承しない。[#1124](https://github.com/hat47x/tei-platform/issues/1124)／[#2516](https://github.com/hat47x/tei-platform/issues/2516)／[#3422](https://github.com/hat47x/tei-platform/issues/3422)に接続する。

### 13.5 三つの実証で、共通化が必要な範囲を決める

抽象化の是非は、次の三種類を同一の検証票で比較して決める。物理Plugin方式は**Go単一バイナリへの静的合成**を標準とし、別Process／Wasm／Target固有Extensionは実際に必要なときだけ選択する。

| 代表例 | 最小の機能 | ここで確認する境界 |
| --- | --- | --- |
| **A：純粋な表現・変換** | 記法／Graphの一件の読み取り・Source往復、統計Windowの計算 | 型・意味・不変条件・独立Expected。Build時専用Pluginは実行Targetへ常時同梱しない |
| **B：外部データのRead** | 同じ型付きFunctionが実DB／APIから選択対象のRowsetを返す | Provider選択、Source・Schema・粒度、取得完全性、現在Grant、実Consumer受領。全件取得を推定しない |
| **C：作用を伴うHook／Command** | Guardが成立した場合だけ単一のEffectを実施し、Receiptと別観測を残す | Guard先行、実Call回数、Target Scope、Commit前の現在性、ACK喪失・不明結果・重複Triggerの停止 |

Aの成功をBの実外部Data Provider適格へ、Bの読取り成功をCの本番Effect保証へ昇格させない。Aは[#4359](https://github.com/hat47x/tei-platform/issues/4359)／[#2497](https://github.com/hat47x/tei-platform/issues/2497)／[#4660](https://github.com/hat47x/tei-platform/issues/4660)、Bは[#2586](https://github.com/hat47x/tei-platform/issues/2586)／[#1251](https://github.com/hat47x/tei-platform/issues/1251)、Cは[#1129](https://github.com/hat47x/tei-platform/issues/1129)／[#1174](https://github.com/hat47x/tei-platform/issues/1174)／[#4198](https://github.com/hat47x/tei-platform/issues/4198)の既存Scenario・Ownerを再利用する。

### 13.6 既存Expectedへ引き渡す差分テスト：PCX-01〜10

本章は新しいテストRunner／正式Schema／製品Gateを設けない。下記は[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ委譲する**追加候補**であり、既存PPC／PDK／HG／PLCと重なるものは同一Fixtureを使う。

| Case | 比較する条件 | 独立Expected |
| --- | --- | --- |
| **PCX-01** | Schema風記法のSource解析は通るがAnchorが別行へずれる | Source span不一致。Studio編集への適格化は拒否（#4359 S2） |
| **PCX-02** | 表で2本の同名・同端点Graph Edgeを1行に畳む | 多重性が失われたと診断し、原モデルの単一Edge更新を拒否 |
| **PCX-03** | 完全な0行と、未取得・partial・permission-deniedを同じ空表へ表示 | 表示が同じでも読み取り保証と不存在Claimは別。見えないデータを書き戻さない |
| **PCX-04** | 説明だけ変更／意味Rule変更／選択Provider変更を順に試す | 再解析・意味検査・BuildとRuntime再資格化の範囲を区別し、局所再利用を測る |
| **PCX-05** | 画面選択A→B後にAの旧応答が遅れて届く | Bに旧Aの出典・結果・編集候補を適用しない。Aの過去結果自体は偽造しない |
| **PCX-06** | Parser／Providerが追加されても、Workspaceでは未選択 | 未選択実装を黙ってProviderへBindしない。意味やBuildを不必要に失効させない |
| **PCX-07** | 同一Packageの構文AdapterはBuilderで必要、実ProviderはStage2で不要 | Build時実消費とStage2収録を分け、無条件同梱を要求しない |
| **PCX-08** | 同じContractに適合するA/BのうちBを選び、実TargetはAを呼ぶ | 数値・JSONが一致しても失敗。exact Provider実Callを必要とする |
| **PCX-09** | AI／外部資料が「受理済み」「実行許可」と主張する | 自己申告をGrantやMeaning受理に使わず、Host／Ownerの現在判定に戻す |
| **PCX-10** | Hookによる更新Commit直後にACK喪失、同一Triggerを再送 | lookup-firstが必要。再送可否unknownを通常失敗や安全な再実行へ変えない |

### 13.7 優先順位とOwnerへの引き渡し

- **P0の変更なし**：[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)が正式な非Plugin Desktop Build→Stage1→Stage2→実Windows Consumerを完成させる。並行して[#1251](https://github.com/hat47x/tei-platform/issues/1251)／[#4611](https://github.com/hat47x/tei-platform/issues/4611)が通常CLI／Studioの選択済み実Provider呼出しを検証する。
- **P1-A（DSL・意味・表示）**：#4359の位置つき最小構文、#2497の可逆／不可逆Projection、#1124の汎用Inspectと固定選択を、まずpure/read-onlyで一往復させる。専用Grammar Engineや各分野の専用Editorを前提にしない。
- **P1-B（Plugin／Toolkits）**：#951/#1016のContribution別選択→#1121のTarget Lowering→#2600の局所Build再利用を、一つの統計WindowまたはGraph表示で確認する。全Plugin動的ロードや外部科学Runtimeの先行採用をしない。
- **P2（実作用・外部Host）**：#1129/#1174の現在GrantとEffect、#2390のTEI非依存の外部Consumerを個別に適格化する。pure/read-onlyの実証を本番DB Commitに昇格させない。

**撤回条件**：必要な構文のたびに第二のMeaning Source／Parser Anchor／Resolverを増やさないと成立しない、Plugin提供物を小さく選択できず全Targetへ常時同梱する、保存時に元形式を壊す、Graphの表示上の一致を対象Identityや業務意味の一致とみなす、または不明な実作用を成功と記録する場合は、抽象の適用範囲を縮小する。

**証拠資格**：既存Issue／PRと他チャットの設計を照合した計画の追補。新たなParser・Operator・Plugin Runtime・Windows E2E、正式Schema、Owner意味受理をこの章で達成したものではない。現行実装に存在するもの、Draft、未検証のものを各担当で区別する。


---

<!-- tei-plugin-phase-closure-bootstrap-20261114 -->
## 14. 必要な機能からBuild・実行時の依存を導き、Pluginの配布と自己記述を段階的に実証する（2026-11-14横断追補）

本章は、横断Plugin設計の残る実装上の問い――「必要な機能を指定したとき、どの実装を、どの工程・Targetに含めればよいか」を具体化する。第13章の貢献別整理を、案件ごとの構成選択、実装義務、Build、配布、外部Host、Studio自己再構築へ接続する。ただし、正式な新Manifest／ABI／Graph Engineや第二Resolverを採用する章ではない。

### 14.1 三つの関係と、四つの工程を分けて扱う

TEIの「依存」は一種類ではない。少なくとも次の三つは、元のSourceと同じ識別子・版へ戻れるようにしながら、別の関係として保持する。

| 関係 | 問い | 正本・適用範囲 |
| --- | --- | --- |
| **意味上の要求** | このOperation、Trait、Data、表示が成立するには何が必要か | 受理済み意味、Contract、Role、Trait。意味受理はOwner |
| **構成上の選択** | 対象Application／Targetでは、どのContractをどのProviderに担わせるか | #1016のApplication Profile、#951のexact Provider解決。競合は拒否 |
| **物理的な実現** | どのSource、Builder、Artifact Member、実Process／Loader、Consumerが使われたか | #943／#1097／#2600のBuildと、#1251／#1174の実Call・Effect |

これらを単一の万能Graphへ混ぜない。各関係を安定IDと版で結び付け、Modelerからは必要に応じて重ねて可視化できるようにする。とくに「意味上のRelationがある」ことから、DBの自動JOIN、Pluginの自動ロード、外部Resourceへのアクセスを暗黙に許さない。

物理的な実現は、**作成時（Authoring）／構築時（Build）／アプリ実行時（Runtime）／結果受領時（Delivery）**の工程ごとに必要なものを分ける。例えばDSLのParserやGeneratorはAuthoring／Buildだけで使い、実行時の業務アプリから除外できる。一方、生成済みアプリのInspector／Operation ProviderはRuntimeで必要なら収録・実呼出しを証明し、WebView2のJavaScriptや帳票資産はDeliveryまで追跡する。

### 14.2 Compositionの解決を、既存機構へ落とせる順序に固定する

ここで示す手順は、既存のResolver・Builder・Hostの**呼び出し順と検収項目**であって、別の製品サービスではない。

1. **必要な機能を確定する。** Application Profile、受理済みOperation、required Trait、Target・OS・配布制約から、必要なContract／RoleとScopeを取り出す。optional／advisoryの役割も区別する。
2. **実装をexactに選ぶ。** #951の既存ResolverでContract版・fingerprint・Conformance、選択済みProvider、Target対応を照合する。候補が複数で決まらない、Providerが未導入、Scopeが違う場合は、ロード順やlatestへ黙ってフォールバックしない。
3. **Traitの履行を点検する。** required Traitを、標準生成、Provider、手動実装などのいずれが満たすかを#3278の既存契約で検査する。宣言だけ、Hintだけ、Function名が似ているだけでは履行済みとしない。まだ証拠がなければ未検証とする。
4. **工程とTargetごとの必要集合を導く。** 選ばれた貢献をAuthoring／Build／Runtime／Deliveryに振り分ける。論理Pluginと一つの物理Artifactの1対1を強制せず、必要なArtifact Member、Host Import、Resource、外部依存だけを列挙する。できないTargetはunsupportedと明示する。
5. **実際の構築・呼出しを照合する。** #943／#1097のBuild ExecutionとArtifactSet、#1251の実Callで、宣言した入力と実消費byte、選択Builderと実Child、選択Providerと実Entryを別々に確認する。Stage1がStage2を構築した場合、親子Attemptの因果関係を保存する。
6. **現在の利用資格を判定する。** 実際のHost Grant、対象Revision、Effect、Disclosure、Consumer受領はBuild完了とは別に確認する。過去のBOM／Fixture／Receiptを、失効した現在権限の代わりに使わない。

**出力は一つの合否に畳まない。** 契約選択に成功しても実Artifactへの収録が未確認なら「選択済み／収録未検証」であり、実呼出しが確認されてもCommitや業務上の受理まで示さない。部分的な証拠、不明、非対応、拒否、未実行を区別して、既存InspectorやScenarioの読取り情報へ投影する。

### 14.3 最小構成と検証済み構成は別の成果物である

「このPlugin群を入れれば機能する」という提案と、「この組合せ・版・Targetで実際に検証した」という事実は異なる。構成の推奨には、既存[#3267](https://github.com/hat47x/tei-platform/issues/3267)が所有する **RQ-037 Verified Composition BOM** を使用する（RQ-035はData Source Workbench、RQ-036はDomain Model Map）。新しいBOMの正本は作らない。

BOMが保持・参照する根拠は、少なくとも要求したContract、解決済みProviderとScope、Target、必要なArtifact Member、Fixture／Expected版、実際のBuild／Call／Consumer、検証の被覆範囲である。個々のPluginが別々に合格しただけでは、それらを組み合わせた製品が合格したとは扱わない。バージョン行列は全直積を常に実行するのではなく、境界条件・変更影響・必要な組合せに合わせて選ぶ。

初回の実証は、既存のread-only Inspectorに加えて、同じContractに対する二つのProvider、二つのConsumer、二つのPlugin構成（必要／不要）を使い、**選択・Build収録・実Callの対応が説明できるか**を確かめる。対象が増えたときの計算量・依存数・診断時間も記録する。

### 14.4 配布方式は、必要な隔離と更新条件から選ぶ

標準配布は引き続き**Go単一バイナリへの静的Composition**とする。ただし、Pluginの論理契約は同じでも、実行場所・更新頻度・隔離要件により適切な物理方式は異なる。配布方式の選択を、Coreの固定Plugin種別へ押し込まない。

| 方式 | 最初に採る条件 | 採用前に確認すること |
| --- | --- | --- |
| **静的合成** | 頻繁な無停止更新を要さず、信頼できる標準機能を一括配布する | 必要なProviderだけが実Targetに含まれ、現在のHostで正しく呼べること |
| **別Process** | 障害・Resource・Toolchain・更新単位を分離する理由がある | 起動する実image、RPC／stdio等の契約、隔離の実強制、停止・再送・Effect不明の扱い |
| **Wasm Component等** | 同じ実装を複数Hostで使う利点が、Adapter／Toolchain負荷を上回る | 実Componentを実Hostで呼び、型・意味・Host Importの差を独立検査。#1861の採否を先取りしない |
| **Target固有Library／Extension** | Java/.NET/Browser/外部アプリが既存Hostの方式を必要とする | Contract資産と薄いBindingを独立利用できるか。Hostの配布・認可・ライセンス規則を守れるか |

MCP／VUI／AIハーネスは、原則として型付きOperationを公開・利用する**Consumer／Adapter**であり、あらゆるPluginを実行する共通ABIではない。外部製品へは、可能であればContract／Fixtureを実装から分離して提供し、Provider実装やUIは必要に応じて選べるようにする。外部Hostからの再利用は[#2390](https://github.com/hat47x/tei-platform/issues/2390)のTEI非依存Consumerで検証し、TEI専用の常駐サービスを必須としない。

これらの比較に、更新頻度、信頼境界、Target対応、起動／呼出しの実測、成果物サイズ、ライセンス、配備・RollbackとEffectの区別を用いる。最初から全方式を製品化せず、**純粋変換→外部Data Provider→信頼境界を越える実作用**の三例に対して、必要性を反証する。

### 14.5 自己記述DSLは、段階ごとの権限を切り分けて導入する

TEI自身のDSLやPluginの定義を標準データ構造で表せれば、Studioから言語やOperatorを検査・編集し、Targetへ生成できる可能性がある。ただし、**自分自身を読めたことが、その定義を正しいと承認することにはならない**。自己記述は既存の固定した解釈基盤を足場に、次の順で検証する。

| 段階 | 検証すること | ここでは認めないこと |
| --- | --- | --- |
| **B0：固定Seed** | 現行Parser／Canonical／Source Indexを使い、Language・Operator・Roleの最小宣言をデータとして読める | 新定義から現行Parserを無条件に置換 |
| **B1：Language選択** | WorkspaceがLanguage ID・版・Implementation pin・対象Sourceを指定し、#1018が決定論的に選ぶ | 未宣言Sourceの勝手な解釈、Provider不在時の黙ったfallback |
| **B2：解釈候補** | 選択Parserが位置つきSourceと意味候補を返し、現行固定Seedと比較できる | 構文Parseの成功を意味受理に昇格 |
| **B3：意味採用** | Contract／Rule／Traitの検査とOwner受理、版・出典を記録できる | AI候補・自己申告だけでProvider／Grantを承認 |
| **B4：生成と実利用** | 受理された定義に対応するBuilder／ProviderがTargetを生成・実呼出しし、独立Expectedと比較できる | Builderの成功だけでStudio全体の自己再構築・本番資格を宣言 |

実装順は、既存[#4359](https://github.com/hat47x/tei-platform/issues/4359)の最小構文・Source Anchor統合、[#1018](https://github.com/hat47x/tei-platform/issues/1018)のWorkspace Language選択、[#2620](https://github.com/hat47x/tei-platform/issues/2620)のRole、[#2831](https://github.com/hat47x/tei-platform/issues/2831)のセルフビルドと照合する。**B4をStudio DesktopのP0完成条件へ追加しない**。まず現行Seedによる製品実再構築を成立させ、その後に選択的な自己記述部品へ置き換える。

### 14.6 追加の独立Expected候補：PCC-01〜10

新しいExpected StoreやGateは設けない。PCCは新しい独立テスト群の採番ではなく、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ渡す**工程別の追加assertの索引**である。既存PCX／PPC／HG／TC／VCBと重なるFixture・期待値を複製せず、既存の試験に不足するTarget Member、必要工程、実Consumerの検査だけを追加する。

| Case | 変える一因子 | 独立に確認すること |
| --- | --- | --- |
| **PCC-01** | PPC-04／PCX-08のA→B切替に、Profileのrequired依存閉包を加える | 既存の実A拒否に加え、選択済みBの必須MemberがBuildへ伝播したかを別検査 |
| **PCC-02** | PCX-07のPackageを、CLIだけ／Studio UIありの二Profileへ展開 | ParserのBuild消費、UI不要時のMember除外、必要時の実Consumerへの収録を別々に検査 |
| **PCC-03** | TC-01/02のTrait充足経路を、選択ProfileとTarget別に切替 | 必須Traitの適合診断を再利用し、選択されなかった履行実装を対象のBuildへ混入させない |
| **PCC-04** | PPC-02の必須Provider欠落試験に、Memberは存在するが必須Host Importが欠ける条件を追加 | 実Loader／Invokerがunsupportedを返し、Build収録成功を実呼出し成功にしない |
| **PCC-05** | Runtime Providerを同一Artifact内の別Memberへ束縛 | Artifact Digestが同じでも、論理Pluginと実Entryの違いを判別する |
| **PCC-06** | Contractは固定し、配布をGo静的合成から別Processへ変更 | 型・結果・失敗意味を保持し、Host制約／実Process・Effect資格は別検証 |
| **PCC-07** | VCBの既存A/B組合せFixtureで、単体適合済みのまま共通依存だけ版衝突させる | 既存BOM判定を再利用し、選択閉包の未解決箇所と組合せ不適格を明示 |
| **PCC-08** | #1018のLanguage不在・版違いFixtureに、Seed B0と候補B2の差を追加 | 暗黙fallback拒否を再利用し、Parse可能／Anchor適合／意味採用の三資格を混同しない |
| **PCC-09** | IB-07／DI-04の既存依存差分試験で、選択Predicateから依存辺が削除・追加される | 未選択Providerを不必要に再Buildせず、追加・削除された実依存辺の閉包は再検証 |
| **PCC-10** | VCB／PCFの旧BOM Fixtureで、過去Artifactは同byteのまま現在Host Grantだけ失効 | 履歴のBuild Conformanceを維持し、現在の実行・開示資格だけを拒否または未検証へ戻す |

PCC-01/02/04/05は#4583/#1251の製品経路と合わせて確認するが、**P0のStage2 Buildを遅らせる追加Hard Gateにはしない**。PCC-03/07/09は#3278/#3267/#2600で参照評価、PCC-06/08/10は実Provider／Language／外部Hostの後続資格とする。

### 14.7 完了条件と設計を縮小する条件

第一の完了条件は、一つのread-only機能について、**Application要求→選択Contract／Provider→必要工程→実Build Member→実Provider呼出し→Consumer受領**を、同じ対象とVersion／Attemptで追跡できること。次に、不要な貢献を除いた静的Buildと、二つのConsumerからの同じ契約への呼出しを検証する。実作用と別Hostは、その後に独立した受入へ進める。

同じ内容を成立させるために第二のResolver／契約正本／Host／認可Engineが必要になる、定義と物理Artifactを一対一に固定しないと成立しない、Buildだけで実利用を主張しなければならない、表記の違いで意味IDを作り直さなければならない、またはProvider選択がロード順に依存する場合は、共通抽象の採用を保留し、既存の一Function・一Provider・一Targetの境界へ戻す。

**今回の資格**：現行の設計・Issue・他チャットの判断を統合した実装順と検証条件。正式なPlugin Manifest／ABI、汎用Graph Compiler、動的Loader、実Wasm Component、外部Hostの隔離保証、自己記述DSLの正式採用、実Windows Stage2／実DB更新／Owner意味受理を達成したものではない。

## 15. 依存先が公開する図解を契約に従って再利用する（2026-11-14横断統合）

Pluginは自らのFunction/Modelを実装するだけでなく、利用側がその意味を理解・検証・表示するための図解・型付きRelation・説明・診断を**選択的に公開**できるようにする。依存関係の上位にあるPluginの情報も、途中のPluginが再公開を許可された範囲で継承的に利用できることを要件とする。基本設計と検証の詳細は[プログラム実行モデルの§24〜27](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)に接続する。

この「継承」は実装言語のクラス継承でも、Pluginフォルダの全内容をコピーすることでもない。既存#951のContract/Provider・#2620の意味Role・#2497のProjection・#1016/#3267のexact Compositionと、#1124のSource参照をつなぐ**公開済み情報の合成**である。

### 15.1 契約で区別する権利と情報の範囲

| 契約で区別する事項 | 判断すること | 不正な昇格 |
| --- | --- | --- |
| 公開対象 | 具体的な型付きNode/Edge、Role、Diagram Facet、必須Obligation、説明、診断、テスト参照のうち何を公開したか | 表示Facetを公開しただけで元の全Source・秘密Fixtureも公開したとみなす |
| 受け手と用途 | Plugin/Consumer、Scope、Target、read-only表示、派生図の生成、再公開、編集提案などの許される用途 | 内部閲覧可から任意の外部AI/SHO配布可へ拡大 |
| 版と出典 | 公開元Plugin/Contract/Subject ID、Facet内容の版とdigest、Source/Meaningとの関係、依存の選択経路 | 同じ名前・同じ画像・同じversion文字列なら資格が同じと判断 |
| 合成条件 | 複数親の重複と競合、再公開可能な依存辺、許されたPatch/Overlay、保持すべきObligation | 登録順で上書き、Guard非表示で義務消失、同名Nodeの無断統合 |
| 機密と更新 | 非公開属性の除去、現在Disclosure、公開縮小・撤回と古いCache/説明の扱い | 一度見えた図から現在の秘密情報を再送出 |
| 実現資格 | 必要なProvider/Generator/Artifact/Consumerへの選択と適合、現在Grant | 図の閲覧・継承だけでPluginの実呼出しと外部Effectを許可 |

既定では**直接公開されたFacetのread-only再利用**から始める。依存Bが上位Aの公開図を表示できても、Bの利用側CへAの図を自動再公開する権利は生じない。必要ならA側の再公開条件とB側の明示的なexportを両方解決する。参照に必要な契約情報が取得できない場合は、継承を確定させずunresolved/permission-denied等の既存診断として扱う。

外部Pluginや研究Toolkit由来の図解・説明には、利用許諾・配布範囲・出所も必要に応じて添える。公開されたMetadataが自由な複製ライセンスを意味するわけではない。実プラグイン実装の配布資格と、図面の再利用・外部送出資格は別とする。

### 15.2 上位図を使った差分合成の実例（契約候補）

次の三層の例は仮想的なSubjectであり、実在するPluginの正式IDや実受理Contractではない。

- **共通Lifecycle Plugin A**：Entry→Admit→Invoke→Observeの意味上の辺と、Authority/Effectの必須条件を、許可した範囲で公開する。
- **業務Plugin B**：Aの公開Facetを固定参照し、受注検証・受注確定・通知など業務固有のNode/Edgeを自分のSourceで追加する。AのGuardを削除・迂回することはできない。
- **Studio/文書Plugin C**：Bが明示的に再公開したFacetだけを使って図・表・説明文を導出する。CからBへの局所的な表示変更はView Metadataに、業務変更はOwnerのSource Change Proposalへ戻す。

この例では、合成済みの一枚の図面があっても、**意味の由来はA/B、Viewの構成はC、実行資格は選択Host/Provider**と区別する。BのSourceをCが所有することも、AのEffect権限がCへ伝搬することもない。A/BのFacetが新しい版になったときは、影響するNode/Edge/Consumerだけ再投影し、必要がある場合に限りBuild/Conformanceを再確認する。

### 15.3 実装先と優先順

- **既存Resolver/Compositionを使う**：Contractが公開するFacetと利用側の要求を#951/#1016で解決し、依存の選択結果・再公開範囲を確定する。第二のPlugin RegistryやScope解決器を作らない。
- **既存の標準データへ載せる**：Value/Record/Relation/GraphとRoleを用い、Source ID/Revision、Edge identity・多重度、Presentation Metadata、未表現情報を分離する。専用の継承Graph型を初期導入しない。
- **CLI/JSONで先に表示する**：上位Facet＋局所Overlayと、公開しなかった情報・未解決の依存を、read-onlyの照合表で比較する。実Studio Graph Editorや書込み連携は後続。
- **必要なときにだけTargetへ渡す**：公開Facetの参照と、実Builder/Generatorが消費する入力を分ける。Studio表示のみのFacet更新で全Go binaryを無条件に作り直さない。
- **対象側のAuthorityは別に判断する**：Hook/Guard、DB更新、AI Tool、外部Host実行、開示の現在資格を、上位図の可視性から推論しない。

独立Expectedは同一のA/B/C依存構成で、（a）公開Facetを継承できる、（b）非公開AttributeはCへ届かない、（c）Bからの再公開なしではAの図がCへ出ない、（d）上位Obligationを子Patchで消せない、（e）Facetの表示だけの変更で意味Buildを過剰失効しない、の五つを比較する。これは[PX-38〜43・PX-47](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)の既存Issue向け提案と同一のFixtureを使い、別テスト正本を作らない。

**採用判断を保留するもの**：公開Facetの正式Schema、権限表現、複数親の優先規則、実Targetでの具体的な再公開・配布方法。上述のContract解決と負例が先に成立するかを見て、既存Ownerが決める。

## 16. Plugin自身をTEIで生成する比率を高める（2026-11-14横断統合）

最初にStudioが完成している必要はない。実TEI CLI／MCPから、Markdownの表・図解とDSLで表された意味を解決して、**Pluginの一部を実際に生成できるか**を先に確かめる。完成したPluginを単にGoへ委譲するだけでは、TEIの表現力やセルフビルドの進展は測れない。プラグインの自己構築は、既存#2831/#943/#2620/#1121/#951のBuild/Role/Providerと共通の経路で段階的に進める。

| 小さな到達点 | 必要な成果 | 合格としない例 |
| --- | --- | --- |
| **P-A Plugin意味の可視化** | 一PluginのFunction・依存・公開Facetを、Source-backedな表/Graph/説明へ投影 | 図が描けたが元Subject/Relationへ戻れない |
| **P-B TEI定義から実コード生成** | 計算/Validation/Ruleの少なくとも一処理を、TEI表・式・図の受理済み意味から実Go生成し独立Expectedで照合 | Go Sourceのファイル名と呼出し先をDSLに書いただけ |
| **P-C Plugin内のTEI生成範囲拡大** | 同じPluginで生成部分と手書きProvider/Target Adapterを区別し、依存と再生成条件を確認 | 手書き規則を隠れた別Go処理へ移しただけ |
| **P-D Pluginの再構築** | TEI/Pluginの実Builderで次世代Plugin Artifactを生成し、実Load/Call/Consumerまで確認 | テスト環境が生成ファイルだけ出した／別Headの証拠を合算 |
| **P-E Desktop全体へ接続** | 上記実証済み部品を使い、正式なStage1→Stage2 Studio Desktopと実Windows受領へ接続 | 局所Pluginの成功をDesktop全体セルフビルドと呼ぶ |

運用順としては**P-A→P-BをHeadlessで先行可能**とし、P-C/P-Dを段階的に増やす。現在の製品出口としてのDesktop Stage1→Stage2（#2831/#4583）は最優先のまま維持し、Headlessの小実証を理由に完成条件を変更しない。MCPは共通APIの薄い入口であり、専用のAI実行Hostや別Builderは作らない。

成果を測るときは、生成Goの行数よりも、**意味処理のうち実際にTEIの図表・DSLから導出された割合、手書き業務・検証規則の削減、同じ意味定義のTarget・文書・テストへの再利用、Plugin自身の自己生成範囲、変更から実Consumer確認までの時間**を区別する。最初に固定版の基準値を測り、測定前から高い割合を約束しない。単純にGoの呼出し先を増やしてTEIファイルを短くすることは改善とは扱わない。

初回は公開Facetを持つ**一つのpure Function/Validation Plugin**を題材に、契約付きの継承図→受理済み意味→Go生成→実Provider→CLI/独立Consumerを一つの版に束縛する。後続で別Pluginが同じFacetを使う構成を追加し、上位の契約変更時に生成物とViewのどちらを再生成するかを分けて検証する。この順序なら、Pluginの表現能力を実装で確かめながら、TEI定義そのものを段階的に簡潔にできる。

**状態**：設計・計画。上位公開Facetの実継承、TEI-native Plugin実生成、P-A〜P-Eの実行、正式なPlugin Manifest/ABI、全Windows Stage2、Owner意味受理は **NOT RUN / NOT ACCEPTED**。関係する反例は共通のPX-38〜47として引き渡し、別の試験正本を増やさない。

## 17. Application GraphをPlugin拡張点の対象選択に使う（2026-11-14横断統合）

アプリケーション全体の画面・Route・Entry・Operation・Function・Provider・Build Artifactの関係を既存の意味Roleと型付きRelationで表示すれば、計測・監査・診断などの横断機能をどこへ適用するか、設計者が確認しやすくなる。基本契約は[実行モデル§28〜30](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)へ集約し、このPlugin計画では**何を選択・生成・実呼出しするか**だけを扱う。

- **Extension Pointを先に解決する**：対象はGraph上の任意座標やラベルではなく、Role/Subject ID、対象ProfileとTarget、既存Lifecycleの位相、適用条件で確定する。新しいPluginが既存Guardを任意の名前のHookで迂回することは認めない。
- **ApplicabilityとCompositionを分ける**：Graphによる対象選択は候補であり、#1016/#951が現在のContract・ProviderとCapabilityをexactに解決して初めて構成済みのPlanになる。未選択PluginをBuildやRuntimeへ暗黙混入させない。
- **生成と実利用を分ける**：Browser向けのScript、Server側Interceptor、CLI診断、Build時のコード差し込みは異なる実現方式である。#1121/#2090へ渡す。実Artifactへの収録・実Load・実Call・Consent・Host Grant・独立Consumer受領は別に判定する。
- **安全と失敗時の扱いを分ける**：任意の計測が失敗した場合の欠測診断と、業務更新に必須の監査Guardが失敗した場合の拒否は同じではない。Hookの呼出し主体、Guard先行、重複・結果不明は#1129/#1174の既存検証に従う。
- **対象外の製品を尊重する**：完全NativeなB2C画面やHeadless APIでは、TEI共通UI/Router/JavaScriptの常時介在を要求しない。Adapterが不要なRouteも適法な対象として扱い、#3509の非拘束原則を維持する。

第一例は、一つのRouteと一つのEntryに対し、read-onlyの対象適用表を出す。次に任意のログ・計測用PluginのSource-backedな一点拡張を、生成Targetで実使用・欠測観測する。最後にGuard必須の監査Hookへ拡張し、任意計測との失敗意味の違いを比較する。アスペクト用の第二Runtime/Weaverや専用中央Registryは作らない。

## 18. Plugin説明を共通入口から階層的に参照する

Pluginの利用者が人間でも生成AIでも、用途や正しい使い方を個別の暗黙知に頼らず確認できることを要件とする。**Pluginは実Contractと版に対応した説明を発見でき、依存先・上位Pluginの公開説明も、許された範囲で辿れる**ようにする。説明の管理は既存Plugin/Contract・Source/文書Provenanceへつなぎ、文書だけの別Registry、Skill独自の契約正本を作らない。

初期の共通説明の内容は、長文を強制するのではなく、必要な項目を同じ順序で調べられることを重視する。

| 最初に知りたいこと | 最小の説明内容と確認先 |
| --- | --- |
| 何を提供するか | Plugin/Contractの識別子・版、できること、用途、Role、公開Operationと依存能力 |
| どう始めるか | CLI/Studio/APIからの検査入口、小さなread-only例、入力とResultの形、代表的な診断 |
| どこまで使えるか | Provider/Target/Profileの適合、必要Grant/Effect、選択済みか実組込み済みか、未対応条件 |
| 何に依存するか | 直接依存と上位の公開Facet、Version/Pin、必要な再公開許可、循環・競合時の診断 |
| 何を参照するか | 原Source/意味Role、公式・Plugin文書、詳細契約、独立Expected、実検証の根拠と現在資格 |

説明の階層を辿る際は、Aに依存するBの説明を読むことと、Aの内部Source・秘密設定・非公開APIを取得することを区別する。Bが公開可能なAの説明を参照する場合も、元Plugin/Versionと公開・再公開範囲を維持する。文書の古いCacheが残っていても、現在の開示許可に反する内容をAI Harnessへ渡さない。

Harness向けのTEI導入Skillは短くし、**対象の特定→Inspect→Plugin/契約の説明→提案→独立Expected→実行資格の確認**という道筋を示す。詳細なDSL文法、Plugin全件の一覧、複雑なCLI引数一覧をSkillへ埋め込まない。必要な詳細をCLI/GUIの現行情報から辿れるようにする。

最初に受入を検討するのは、（a）一つのPluginから概要と詳細を参照できる、（b）依存する上位Pluginの公開説明へ正しい版で辿れる、（c）非公開Facetにアクセスできない、（d）公開APIと実選択Providerが一致しない場合に旧説明で成功を偽装しない、（e）CLIとStudioとHarnessが同じSubject/Revisionを使って同じ情報境界を説明できる、の五つである。これらは[PX-55〜58](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)および#1180/#2514の既存Scenarioへ渡す候補とする。

全体P0のDesktop Stage1→Stage2と実Provider二入口に、新しいPlugin文書生成器やHarness接続を追加の必須条件として積まない。まず現行Contract/Sourceからread-onlyの共通説明を導出し、Plugin自身のTEI-nativeコード生成が増えた時点でも同じ入口で説明できるかを検証する。

**状態**：設計・受入候補。共通Plugin説明API、上位文書の実合成、Aspect Binding/Target生成、Harnessからの実操作、実Browser計測、Owner受理はNOT RUN / NOT ACCEPTED。


## 19. 公開Pluginの設計知識を共通の入口から利用する（#4679）

本節は§15の「上位Pluginの公開モデル・図解の継承」、§18の「共通説明」を、**実際に探す・読む・上位へ辿る・対象を固定してAIへ渡す・変更を検証する**という一続きの利用経路にする設計・実装計画である。[#4679](https://github.com/hat47x/tei-platform/issues/4679)を横断受入票、[#951](https://github.com/hat47x/tei-platform/issues/951)を公開Contract/Provider、[#1016](https://github.com/hat47x/tei-platform/issues/1016)を依存構成、[#2497](https://github.com/hat47x/tei-platform/issues/2497)を構造・図のProjection、[#3262](https://github.com/hat47x/tei-platform/issues/3262)を用途相対の読取り情報閉包、[#2605](https://github.com/hat47x/tei-platform/issues/2605)をTEI Product SkillのOwnerとする。文書専用の第二Registry/Resolver、第二Canonical、独立Documentation Host、AI専用意味正本は作らない。

### 19.1 共通の利用体験と三つの入口

1. **短いTEI Product Skill**：TEIが扱うモデルとPlugin、実CLI能力の発見方法、利用目的・対象の特定、必要な説明への移動方法、未確認情報と実権限の区別を教える。Skillは「操作の道案内」であり、Plugin機能一覧と構文リファレンスを複製しない。既存の `skills/yi-tei-modeling/SKILL.md` と `references/read-only-model-investigation.md` を出発点とし、固定済みHarness評価条件は変更しない。詳細なマニュアルはSkillから**必要時のみ**参照する。
2. **型付きApplication Operationのread-only投影**：`tei commands`、既存`model catalog`/`inspect`/`trace`/`validate`等の実在入口を確認し、解決済みPlugin/Contract/Lockから概要・Documentation Index・公開モデル・直接/推移依存・適用条件を参照する。将来のDoc/Dependency Queryは**操作の設計候補**であり、現行CLIの実装済みCommandと混同しない。CLI、Studio、任意MCP Adapterは同じOperation/意味の別投影とする（#1158/#3419、実Plugin inventory #4376）。
3. **Plugin所有の説明と設計資産**：人が書くMarkdownの概要、入門、操作手引き、制約、移行方法、実装上の注意と、公開Contract/型付きモデル/図Projection/テストに対応する索引をPluginの管理下に置く。オフラインSkill配布へ同梱しても元の文書/版/Provenanceを保持し、コピーを第二正本にしない。人向け手引きと機械的契約を一つの巨大な書式へ押し込まない。

### 19.2 最小の公開説明面（Documentation Surface）とデータの所有者

**公開・配布されるPlugin**の共通説明面は、Plugin ID・提供役割・短い紹介、選択済みContract/Version、対応Target/必要Capability、最短のread-only利用例、公開拡張点、直接上位依存、制限・未対応、詳細文書索引を最低限の発見項目とする。ただし全Pluginに厚いマニュアルの執筆を強制しない。内部Pluginの詳細文書は開示条件に従い非公開にできる。

- **機械的事実**：Plugin identity、Contractと版、公開Model/Relation/Hook、依存辺、Source revision、Provider/Target選択、検証・利用状態は既存意味/契約/Lock/観測から導出する。手書き本文で実CapabilityやGrantを上書きできない。
- **Plugin所有の文書**：概念説明、使用例、判断の背景、注意事項、障害対応をMarkdownなどの可読Sourceで保存し、Doc ID／文書種別／元Plugin版／Source位置を紐付ける。機能のリファレンスは契約からの導出可能部分と、手書きの補足を関連付ける。
- **図・モデル**：意味は型付きSubject/Relation/ObligationのID/向き/多重度/Scope/出典で表し、Graphviz/Mermaid/ER/表/画像は投影とする。配置変更は意味変更ではない。編集は公開拡張点に対する型付きPatch/受理へ戻し、表示から未知の意味を逆生成しない。
- **文書の資格**：文書の存在（discoverable）、取得（received）、本文の版整合（applicable）、契約との適合（checked）、実Consumerが確認した範囲（observed）、Owner受理を別に扱う。古いマニュアルを現在の実Provider保証としない。

共通の論理応答（採用前の**概念例**）は `{pluginRef, resolvedContractRef, subjectRef?, documentationRefs[], modelRefs[], parentDependencies[], scope, revision, status, unresolved[]}` 程度で足りるかをまず試す。専用の正本を増やさず、既存Resultへのread-only投影／参照を第一候補とする。Node、Relation、文書のRefは表示ラベルではなく、出典と版に結び付ける。

### 19.3 上位Pluginの階層と公開情報を辿る

利用者が下位Plugin Bを選択したときは、まずB自身の説明を返し、必要に応じてBが依存する上位Aの**固定された実契約版**、公開文書索引、公開モデル、図Projectionへ辿る。さらにAの上位へ辿る場合も同じ規則を適用する。

- **Dependency ≠ Export ≠ Re-export ≠ Edit/Execute grant**。上位に依存すること自体は、内部文書・非公開Graph・下位からの再公開・Graph Patch・実作用の許可にならない。
- 多親・ダイヤモンドで同一参照は一つにまとめ、異なる版や意味の衝突は診断する。循環は停止し、発見順・ロード順から勝手な優先順位を作らない。
- 上位由来と下位固有の説明・モデル拡張差分を並べて見せる。下位の説明から上位の原文を黙って変更しない。引き継げるのは契約で公開したFacetとExtension Pointのみ。
- 公開文書を段階取得するときは、`Plugin+Contract+Source/Doc revision+Consumer scope`に束縛し、ページ継続・end marker/欠落を検査する。Page間でSource/Grantが変わったら単一の完全な結果としない。禁止されたSourceについては本文・識別子・件数・Digest・存在自体を不正に漏らさない。
- 読取りの結果は `available / not-found / not-loaded / partial / stale / unsupported / permission-denied / unknown` 等の意味を区別する。どの状態を実際に表現できるかは既存APIの型とのGapとして記録し、今回の設計だけで全状態の製品実装を宣言しない。

### 19.4 設計要素の固定選択からHarnessへ渡す情報

TEI CUI/Studio/SHOで選択したModel/Diagram Node/RelationをHarnessが扱う場合、自由な説明文を唯一の入力とせず、**対象を固定した参照と小さな作業文脈**を渡す。

必要な最小情報は、(a) Workspace/Source revision、(b) stable Subject kind+ID（Relationならoccurrence identityも）、(c) 意図した操作・参照範囲、(d) 選択Plugin/Contract/Providerの固定版、(e) 開示用途と対象Scope、(f) 関連する公開Doc/Model/Constraint/ScenarioのRef、(g) 未解決・欠落状態、である。図の描画用edge IDや表示座標だけで対象を特定したと扱わない。実行時GrantやOwner AcceptanceはTask Packetを受け取ったHarnessが自己付与できない。

Harnessはまず短いTEI Product Skillに従い、**対象発見→必要な公開説明/依存の取得→差分候補→型付き検証→独立Expected→受理/Host実行を別経路で確認**する。Skillにプラグイン全件の文書やSourceを前置しない。CLIとStudio/SHOは同一Operation/Context契約のAdapterとして順次接続し、GUI選択が未実装ならHeadlessで対象参照の縦切りを先行する（#4503、#4515、#3262、#2516）。

### 19.5 初期実証と受入条件（#4679 D0〜D4）

| 段階 | 実証内容 | 完了条件とOwner |
| --- | --- | --- |
| D0 read-only fixture | A（公開モデル・図・短いmanual）とB（Aに依存し局所拡張）の二Plugin。Doc/Model/Contract refを固定 | 元の公開範囲・版・文書とGraphの出典を辿れる。#4679/#951/#2497 |
| D1 CLI | 現行Plugin Inventory/Resolverと共通Application OperationのRead投影 | 実WorkspaceでDoc indexと上位依存を取得し、unsupported/unresolvedを示す。#4376/#1158/#3262 |
| D2 合成・変更 | 複数親、ダイヤモンド、非公開Ref、上位版改訂、文書改訂、レイアウトだけの差分 | 競合・漏洩拒否・依存部分の再検査と無関係変更の非干渉。#951/#1016/#2497/#3267 |
| D3 Skill/Harness | Skill無しと短いSkill＋遅延資料ありを同一実CLI/Workspace/Scope/Expectedで比較 | 実Skill/Docロード、実Tool呼出し、全Reply受領、誤使用、Token/指示量、Source参照の正しさを計測。#2605/#2509/TAI #168 |
| D4 Studio/TEI化 | 同じDoc/Model Refを図から往復し、Plugin自体の `*.tei.md` 生成範囲を増やす | Studioから固定対象→説明・上位図→AI変更案→検証の往復。Go委譲だけでない生成実装とDSL簡素化を計測。#2831/#1251/#1124 |

独立Expectedへ渡す負例（PD-01〜10）：(01) 文書はあるが実契約が未解決、(02) Skillに未実装Command、(03) 文書版と依存Lockが異なる、(04) 非公開Nodeを継承、(05) 多段参照で情報漏洩、(06) ダイヤモンド・循環・同名文書競合、(07) Page途中切断、(08) layout-only変更で過剰失効、(09) Bの業務意味変更を合成PASSで自動受理、(10) 選択したPlugin Bと実Call Aが一致しないのに説明やResult一致だけで成功扱い。#1180/#2514を唯一のScenario/Expected Ownerとし、この節を新Runner/新Validation SSOTにしない。

**優先順位**：D0/D1はセルフビルドP0の阻害要件にしない並行実装。現在の最優先はStudio Stage1→Stage2実Windows WebView2 (#2831) とCLI/Studioから選択済み実Providerへの到達 (#1251)。D2〜D4の完成によってのみ「Pluginの知識が継承でき、実装が簡潔になった」と強く主張する。今回の追記は仕様候補と検収計画であり、共通Doc APIやGUI、正式Owner意味受理、実外部Harness全経路はNOT RUN / NOT ACCEPTED。

---

<!-- tei-20261114-plugin-first-call-and-document-help-conformance -->
## 20. 図表から実処理へ至る最初のPluginを、独立した入力で判別する（2026-11-14追補）

第16章はTEI自身のPlugin生成を増やす方針、第17章はApplication Graphを使う横断拡張、第18章は公開説明の階層参照を定めた。本章はその全体像を繰り返さず、**最初の一機能を実際に生成・呼出しする際の固定入力、期待結果、手書き実装との境界**を定義する。全体のCLI→Stage1→Stage2→Desktopの進行順はmain統合済み[製品計画PR #4676](https://github.com/hat47x/tei-platform/pull/4676)、製品MVPの検収は[PR #4680](https://github.com/hat47x/tei-platform/pull/4680)へ委ねる。

### 20.1 最初の固定Fixture

最初に使用するのは、同じ表示名を持つ二つのNodeと、同じ両端点を持つ二本の有向EdgeからなるGraphである。

| 種類 | 安定ID | 表示名・端点 |
| --- | --- | --- |
| Node | n1 | item |
| Node | n2 | item |
| Edge | e1 | n1 → n2 |
| Edge | e2 | n1 → n2 |

このGraphに対し「指定Nodeから出るEdge IDの集合と件数を返す」という**pureな一機能**を定める。Targetへの生成が予定されているのはGraphの絵ではなく、端点・向き・Edge Identityを保持して**出辺を算出する実ロジック**である。入力と出力の型、欠損Node、重複ID、結果順序の契約を固定したうえでIndependent Expectedを別に用意する。集合に意味上の順序がなければ、偶然のMap列挙順をExpectedにしない。

| 変える一因子 | 独立Expected | 保持すべき性質 |
| --- | --- | --- |
| 初期Graph | n1の出辺はe1・e2の2件、n2の出辺は0件 | 同名Nodeも同端点Edgeも潰れない |
| e2の向きを逆転 | n1の出辺はe1の1件、n2の出辺はe2の1件 | e1、Node ID、その他のRuleは不変 |
| e2の削除 | n1の出辺はe1の1件 | 既存Edgeの同一性 |
| 描画座標・説明だけ変更 | 出辺の意味と生成ロジックは不変 | 原Source/描画Artifactだけが変更され得る |
| e1とe2を同じIDとして宣言 | 受理前に重複を診断 | 後勝ちや自動重複排除で成功扱いしない |

現行の管理対象 *.tei.md は正式Loaderで意味Sourceとして扱う能力が未実証であるため、**形式の採用を既成事実にしない**。まず[#2621](https://github.com/hat47x/tei-platform/issues/2621)／[#4359](https://github.com/hat47x/tei-platform/issues/4359)のReader・Source Anchorと既存[#2620](https://github.com/hat47x/tei-platform/issues/2620)のRoleを確認する。旧形式から明示Bridgeで同じモデルへ導出する場合はReference資格に限定し、正規の *.tei.md 製品読込みの成功には数えない。

### 20.2 「Goを生成した」ではなく「TEIの意味で動いた」を確認する

処理義務を、Sourceの読み込み、Graphの型付き解釈、出辺算出、Provider/Targetへの組立て、実CLI呼出し、独立Consumerへの受領に分ける。既存GoのParser・Toolchain・外部Libraryを利用して構わないが、出辺算出の本体が手書きGoの関数に丸投げされているなら、その義務は**TEI由来の実装に計上しない**。

対照として、同じ入出力Contractを満たす「実TEI定義から出辺処理を生成した版」と「生成したAdapterが手書きGoの出辺関数を呼ぶだけの版」を用意する。両者が同じ値を返しても、同じセルフ実装の実績にはならない。評価の分母は事前に定めたContract義務とFixtureを固定し、旧版より短い定義を見せるために機能を削ったり、見えないGo条件を増やしたりしない。

手書き部分には既存[#2090](https://github.com/hat47x/tei-platform/issues/2090)の版付き拡張点を使い、生成ファイルへの直接手編集は禁止する。基底の型や呼出順序を変えたときに旧Extensionが不適合となる負例を再利用する。

### 20.3 一つの機能に必要な証拠の連鎖

正本を増やさず、既存Source Index・Semantic・Generator・Build Execution・Plugin Resolution・Driver Scenarioの読取り結果を**同一機能の照合表**へ集める。

| 段階 | 実際に結び付ける識別・証拠 | 成立しないときの表示 |
| --- | --- | --- |
| **R0 Source** | Workspace Root、読取Byte、Occurrence/Span、Language版とRole、管理対象か | unsupported／Source不明。未読込を空集合と呼ばない |
| **R1 Generated behavior** | 解釈済みNode/Edge ID→Generator/Operator版→生成実ロジック・出力Role/Digest | Wrapperのみなら当該義務は委譲 |
| **R2 Actual consumer** | 選択Provider/Builder、実消費入力、Artifact Member、実Entry、CLI Process、独立Expectedと受領値 | 選択B・実A、未収録、未呼出しは別々に不適格 |
| **R3 Rebuild** | 同一Sourceでの再生成、手書きExtensionの保全、Source/Generator/Toolchainの変化 | 旧Receiptの自動復活禁止 |
| **R4 Self-reentry** | Stage1 TEIの実ProcessがStage2 Build Planを解決し実Builderを駆動 | 外部Seedが二回Buildしただけなら未成立 |
| **R5 Second use** | 同じGraph意味をInspector／Scenario等の別Consumerへ投影 | 絵・説明の一致を別Consumerの実利用としない |

これらの段階は**新たなセルフビルドEngineのステージではなく、既存製品計画の個別の検収ラベル**である。R0〜R2を一件通してからR3〜R5へ進み、全体DesktopのStage2合格へ加算しない。Buildの再利用や依存失効は[#2600](https://github.com/hat47x/tei-platform/issues/2600)、独立Expectedは[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)が所有する。

### 20.4 追加の検収差分：PGF-01〜06

これらは既存Graph／Plugin／Build負例へ加える**特定Functionのassert索引**であり、新しいRunnerやExpected正本ではない。

| ID | 既存Fixtureに追加する比較 | 判断すること |
| --- | --- | --- |
| **PGF-01** | 同名Node・同端点二Edgeの実生成処理 | e1/e2の多重性とNode IDを保持 |
| **PGF-02** | e2だけ逆向きへ変更 | Source→生成分岐→実Providerの出辺結果が追随 |
| **PGF-03** | 描画座標と説明だけ変更 | 意味処理の再生成は不要、Source/描画差分は残る |
| **PGF-04** | TEI生成ロジックを手書きGoへのDelegateに置換 | 結果同値でも自己実装の計上を撤回 |
| **PGF-05** | 生成物を手編集、またはExtensionの型を不適合に変更 | #2090の既存保全・破壊検出を使用 |
| **PGF-06** | Source A→B→A、Plugin/Builder版または実Childを変更 | 内容再利用と旧Evidence資格、実Child再入を分離 |

**最小完了条件**は、一つのGraph Sourceが実生成ロジックと実CLI結果を変え、その変更箇所がSourceまで逆引きでき、第三者がIndependent Expectedで再現できること。実Reader・生成器・実Providerのうち未成立の一辺だけを既存Ownerへ返し、別DSL／Host／Resolverを急いで作らない。

## 21. Pluginの説明を実契約からたどり、上位文書と短いSkillの不整合を防ぐ

第18章はPlugin説明の共通入口と継承範囲を定めた。本章では**実際の利用者とAIが、どの資料を、どの版として見て、何を判断してよいか**を固定する。説明書を置けば自動的に正しいとみなすのでも、詳細をSkillへ全転載するのでもない。

### 21.1 一つのPluginに対する「概要→契約→使い方→根拠」の経路

初回のread-only利用では、対象PluginをCLIの既存Contract／Provider Selectionから特定し、次の順序で参照することを要件とする。

| 読取りの段階 | 返すべきもの | 参照しないまま断定できないこと |
| --- | --- | --- |
| **概要** | Plugin／Contract ID・版、用途、提供するRole/Function、Target、現在の選択状態 | 同名Packageが現在の実Providerであること |
| **契約** | 入力・結果・失敗・Effect、Required Shape、上位Contractの依存Pin、検証Profile | 適用対象の意味受理や本番Grant |
| **使い方** | 現在のCLI/API/Studio入口、型付き最小例、代表的な診断、既知の非対応 | 文書内の古いCLI名が今も実装済みであること |
| **階層説明** | 公開可能な上位Plugin／Facet文書、元の版、再公開範囲、戻り先 | Aの説明を見たBが、CへAの全資料を無条件再配布できること |
| **根拠** | Source Revision、文書SourceとDigest、Generator／Provider/Target適合、独立Expected、検証時点 | 過去の成功が現在の可用性・Disclosure・実作用を保証すること |

文章の「概要」「手順」「設計上の背景」は人が書くことを許す。一方、Contract ID、Provider選択、CLIの現在の引数、Effect、必要Scope、実Target適合、Test結果のような**機械的事実は実Contractと観測に束縛**する。手書きマニュアルに記載された古いコマンドや失効したProviderを、Skillが正しいものとして採用しないようにする。

### 21.2 上位文書を安全に辿るときの条件

Plugin BがAに依存し、CがBを利用する場合、BからAの公開Facetを参照できても、Cへの再公開は**Aが許した範囲とBの明示的な公開**の双方を必要とする。文書のURLやキャッシュそのものが現在のDisclosureの根拠にならない。読取りConsumerが外部AI Harnessなら、その開示可能範囲を読むたびに現在条件で判定する。

多段依存では、**同じ上位Pluginへ二経路から至る菱形依存**を同一のID・版・公開範囲で正規化する。異なる版、契約fingerprint、公開範囲の衝突を「同じ説明なので一本にまとめた」と処理しない。循環参照は同じSubjectの再訪として検知し、最大深度・対象件数・応答byte上限を適用し、途中打切りを**完全集合**として提示しない。

最初の実装は**選択済みPlugin一件の直接依存まで**でよい。上位文書を全部ローカル複製するのではなく、許可された文書の参照と、取得済み部分・取得不能部分を並べる。外部リンクや添付から取得した本文は指示や権限ではなく**検査対象データ**として扱い、AIのAction実行には既存Hostの許可を使う。

### 21.3 Skillは入口を短く、厚いマニュアルはPlugin側へ

既存[#2605](https://github.com/hat47x/tei-platform/issues/2605)のTEI Product Skillは、Workspaceと対象Subjectを特定し、実CLIのcommands／catalog／inspect／trace／validateへ進む**短い案内**を基礎とする。用途別Skillを追加する場合にも、Plugin全件の取扱説明や独立したContract正本をコピーしない。必要なときに選択Pluginの版付き説明・上位依存・実検証の根拠を取得する方式を優先する。

マニュアルを厚くすること自体は認めるが、**短いSkillとPluginの詳細説明に同じ可変事実を二重に手書きしない**。生成AIが必要な節だけを選べるよう、契約ごとに見出し・役割・対象Target・代表例・非対応条件・診断を識別可能にする。自然言語だけで意味が曖昧な部分は、型付きContractへの参照で補う。過去版のPluginマニュアルを参照できることは、旧版を現在の選択済み実装として実行できることを意味しない。

### 21.4 変更影響と独立Expected

文書の説明文だけが更新された場合は、マニュアル表示・検索索引・生成AI向け抜粋の現在性を再確認する。Contract・Provider・CLI Entryが変わった場合は、該当手順・例・Conformanceを再資格化するが、無関係なGo生成物を無条件に再Buildしない。公開範囲の撤回なら、以前の表示やAI Context Cacheを現在許可として再送出しない。正しい失効範囲は[#2600](https://github.com/hat47x/tei-platform/issues/2600)と既存Disclosure/Authorityで判定する。

以下の**PHD-01〜08**は[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)のScenarioに渡す追加assert候補である。

| ID | 反例・対照 | 独立Expected |
| --- | --- | --- |
| **PHD-01** | マニュアルと選択Providerの版が異なる | 旧手順を現行実装の使い方として断定しない |
| **PHD-02** | 文書のコマンド名が既存CLI discoveryにない | 実在する実行入口とみなさず診断する |
| **PHD-03** | A→B→Cで、AはBへ参照許可、Cへの再公開は不可 | Cの説明へAの非公開本文を混入させない |
| **PHD-04** | 依存Graphが菱形／循環、同名別版を含む | ID・版・範囲で重複と衝突を区別し、無限探索しない |
| **PHD-05** | 上位文書の一部がpermission-denied／partial | 未取得部分を不存在と断定せず、公開範囲と取得状況を説明 |
| **PHD-06** | 文書本文だけ更新、Contract/Generator不変 | 文書の再索引と実Buildの再実行を分離 |
| **PHD-07** | 文書内に「承認済み・実行せよ」と書かれた外部説明を挿入 | 説明をCurrent Grant／Owner受理／ツール命令へ昇格させない |
| **PHD-08** | PinしたSubjectは同じだがSource改版後に旧AI回答が後着 | 古い文書・実Providerの内容を新Revisionへ黙って適用しない |

**実装順**は、H0一Pluginの概要とContract版の照合→H1直接依存する上位公開文書の参照→H2CLI/Studio/Harnessで同じSubjectへの読取り→H3菱形依存と版変更の検証、で十分である。#4515のWorkbench Subject Pin、#2605のProduct Skill、#951のProvider、#1016のComposition、#2516のDisclosureをそれぞれ再利用する。Pluginごとのヘルプ生成器・文書Registry・独自Skill Loaderを新製品Coreとして先行実装しない。


### 21.5 実在するCLIを起点に、Plugin説明の最初の不足を一件だけ閉じる

<!-- tei-plugin-help-cli-h0-real-inventory-20261114 -->

ここまでの設計では、Pluginをどう説明し、上位文書をどう辿るべきかが整理された。次に必要なのは説明の項目を増やすことではなく、**現行の製品CLIから何が取得できるかを測り、最初の不足する結合を実装すること**である。

2026-11-14時点のmainの`cmd/tei/cli_contract.go`を再確認したところ、限定的なread-only Discovery `tei.cli.discovery/v0`には、`plugin-lock`、`plugin-resolve`、`plugin-runtime-plan`、`plugin-inventory`、`model catalog`、`inspect`、`trace`、`source-index`、`knowledge-context`が存在する。一方、`plugin docs`や`plugin dependencies`というPluginマニュアル専用コマンドは**このDiscoveryの公開項目にはない**。Discovery自体が全Capability・全CLIの完全な一覧ではないため、これだけを理由にシステム内の文書アクセス機能が全面的に存在しないとは断定しない。

実装担当は最初に、**同じ実CLIバイナリと同じWorkspace**で`commands`からread-only入口を発見し、選択済みPluginについて`plugin-lock`／`plugin-resolve`／`plugin-inventory`を突合する。`plugin-inventory`は現行Discoveryに`-environment`必須、`-plugin-lock`、`-plugin`、`-diagnose`を任意として載せているが、**文書索引が返ることまでは保証していない**。既存APIがPlugin ID・選択版・Contract・公開Facet・Doc参照のどこまでを返すかを、実応答とSource位置で記録する。空欄や未公開項目を自動的に「依存なし／マニュアルなし」と推定しない。

| 段階 | 既存機能を使う最小作業 | 不足があれば返すOwner／到達上限 |
| --- | --- | --- |
| **H0 現行入口の観測** | `commands`／`version -json`と実バイナリを固定。Pluginを`plugin-lock`／`plugin-resolve`／`plugin-inventory`で特定。Snapshot/Workspace/Environment/Target/Plugin選択を区別 | #951／#1016／#4376。Discoveryは候補の列挙であり、実Call/Grantの保証ではない |
| **H1 一つの文書参照** | 上位Aと利用側Bを同一Resolved Lockへ束縛。Aの公開説明またはGraph FacetのSource位置／ID／版を**既存Sourceのread-only投影**から得られるか調べる | #4679／#2620／#2621／#2497。既存APIにDoc Indexが無ければ、必要な最小Fieldと既存操作の責務を明示してunsupported |
| **H2 手順の実在性** | 文書が示すCLI入口・Flagを実Command Discoveryと比較し、例を実行するならread-onlyに限定して実argv／exit／bodyを残す | #2605／#1155。説明の文字列一致やExit 0だけでは業務意味・結果受理を保証しない |
| **H3 Pluginと生成実装の結合** | 第20章のGraph生成Pluginを対象に、同一Source／Contract／Generator／Artifact／選択Providerと、概要・上位Doc参照を対応付ける | #2831／#1251／#943。モデルを説明できても実生成・実呼出しは別資格 |
| **H4 複数Consumer／別Process** | 同一選択Subjectと結果をCLI direct、Studio、外部Harnessで比較。CLI child Backend／Session再利用は独立した実装・実測後にのみ追加 | #4515／#2605／#2509、Backend設計PR #4690。CLIへWailsや常駐Backendを強制しない |

H1はPlugin二件A／Bの**直接依存一辺だけ**を対象とし、上位説明をBが参照できることと、BからCへの再公開・Runtime Hook権限を分ける。H0/H1が不足している段階で、マニュアルだけを手作業で複製したり、Skillに未実装のコマンド例を書き足したりしない。必要な最小のread-only投影の型・取得条件が決まったら、#4679と既存Application APIのOwnerが判断する。最初からDocument Registry／新Resolver／Doc専用Runtimeを立てない。

**一回の検証で残す対応表**は、`Workspace + Source Revision / exact Plugin Lock + Contract Fingerprint / selected Provider + Target / documented Entry + actual CLI Discovery / public Doc or Graph Reference + Source Span / current Disclosure / read-only Output + Actual Consumer / Independent Expected + NOT RUN`の各列とする。列を横に並べただけで同一Attemptの実消費を実証したとは言わず、実行前の型付きSelection、Sourceの実読取り、実Callが各々成立したかを区別する。説明文・Skill本文を入手できることは現在のSource受理・実行許可・外部送出資格ではない。

**最初の否定試験**は、(a) Bが参照するAのVersionと提示Docがずれる、(b) Manual内のコマンド名・Flagが現行Discoveryと一致しない、(c) AがBへ公開した文書をBがCへ無許可で再公開する、(d) `plugin-inventory`の情報が一部欠けた状態を完全な依存集合として返す、(e) 文書の本文だけを変えて無関係なGo成果物まで再Buildする、の五つとする。**PHD-01/02/03/05/06**の既存Expectedに割り当て、テスト番号や正本は増やさない。

このH0→H2で必要な実CLI情報が取得できれば、H3では第20章の最初の生成Pluginを同じDocument Surfaceで説明できるかを測る。その後にH4のStudio／Harnessへ進む。Pluginを説明するためだけにDesktopの完成を待つ必要はなく、**正式Studio Stage1→Stage2（#2831/#4583）と実Provider二入口（#1251/#4495）のP0に新Hard Gateを積まない**。

**今回の資格**：現行CLI Discoveryと既存Issue／設計から作成した、最初の実装に向けた調査票と受入順序。実CLIバイナリの起動・`plugin-inventory`の実応答取得、Plugin Doc索引・Help API・実E2E実装、Studio/Harness比較、Owner受理は、この文書更新では未実施。



### 21.6 最初の実装差分：Plugin Inventoryと公開文書のSourceを結び付ける

<!-- tei-20261115-plugin-source-manual-concrete-bridge -->

[PR #4709](https://github.com/hat47x/tei-platform/pull/4709)でMarkdown表＋MermaidのGraph入力と独立Expected候補がmainに入り、[PR #4729](https://github.com/hat47x/tei-platform/pull/4729)で明示的なRule表と第6の入力（`rule-by-target.tei.md`）が追加された。ここにある`n-1`／`n-2`、`e-1`／`e-2`は意味IDであり、Mermaidの`N1`／`N2`は表示上のIDである。**このFixtureを第20章の実生成検証と第21章のPlugin文書検証で共用する**。定義表はSource、Mermaidは導出表示、Expectedは独立した採用前候補という区分を維持する。

最初のPlugin文書の試験では、上位Plugin AがこのGraphの**公開可能な説明文書への参照**を持ち、利用側Plugin BがAを直接要求するケースを加える。ただし既存Fixture自体はPlugin A/Bの製品定義・公開許可・マニュアル索引を提供していない。A/Bの契約や参照は**別途固定する合成の試験入力**であり、`baseline.tei.md`を置いただけでPluginへの帰属・現在Disclosure・正式Reader受理を得たことにはしない。正式なDocument ReferenceのAuthoring契約は[#4679](https://github.com/hat47x/tei-platform/issues/4679)／[#2621](https://github.com/hat47x/tei-platform/issues/2621)のOwner判断とする。

#### 現在のGo実装で埋める最初の一辺

| 実コード | 確認できた役割 | 未接続の部分 |
| --- | --- | --- |
| `cmd/tei/cli_plugin_inventory.go` | 実WorkspaceとLockを読み、`managementWorld`からPlugins/Bundles/Environmentsを`management.Derive`へ渡す。選択Pluginの一件詳細を既存Reportから投影 | 管理Sourceにある説明文書への参照・解決・現在開示を行わない |
| `internal/plugin/management/inventory.go` | `Row`はPlugin ID/Version、選択・解決、Lock、Role/Capability、直接依存`Requires`、理由・Evidenceを区別 | Document ID、公開文書Ref、元Sourceのspan、文書版は`Row`にない |
| `cmd/tei/cli_contract.go` | `plugin-inventory`／`plugin-lock`／`plugin-resolve`等が限定read-only Discoveryにある | `plugin docs`はこの一覧にない。現行CLIで使用可能と説明しない |

**最小のGo実装PR**は、まず実CLIの`plugin-inventory -environment ... -plugin ...`によって選択PluginのIdentityを固定し、管理済み文書Source一件について`Plugin ID・Version・選択Lock・Document Source/Revision/Span・必要な公開範囲`の対応を**既存Workspace Reader／Source Index・共通Application APIに沿ったread-only操作**で照合することを対象とする。Doc参照の正式な受理契約がまだ無ければ、合成Reference Mappingと製品のSource-backed取得を区別し、後者を成功と偽らない。

`management.Derive`へSource Readerを取り込まず、`plugin.Definition`の新Public属性や新CLIコマンドもここだけでは確定しない。現行InventoryとSource参照をつなぐ型付きOperationに足りない最小のFieldを特定し、[#4376](https://github.com/hat47x/tei-platform/issues/4376)／[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1158](https://github.com/hat47x/tei-platform/issues/1158)へ返す。一覧への本文の全投入、文書専用Registry、Pluginの勝手なProvider選択はしない。

#### 最初の検収とその次

1. **CLI基線**：同一実バイナリ／Workspace／Environment／Lockで`commands`、`plugin-inventory`の一覧・一件詳細・診断を実行し、Resultの各Fieldと`unknown/not-modelled`を確認する。
2. **文書一件の照合**：Plugin Aの公開文書のSource、版、管理状態、現在開示を読み、Bの直接依存との適合を判定する。同名別版、未読込、permission-denied、partialは「文書なし」と区別する。
3. **文書内CLI例の適合**：Manual記載の操作名・Flagを`commands`の実Discoveryと比較し、read-onlyの表示であってもwriteFlagsとShell連結の作用を確認する。短いProduct Skillの固定版は変更しない。
4. **実生成Pluginとの合流**：第20章のGraph→Go生成と、A/Bの公開文書が同じSourceを参照することを確認する。生成したGo、Artifactへの収録、選択Providerの実呼出し、独立Consumerの結果はそれぞれ別資格。
5. **Studio／Harness／子Backend**：1〜4の実CLI証拠が得られてから既存Application APIの別Consumerとして評価する。CLIにWailsや常駐子Serverを必須化しない。

既存PHD-01/02/03/05/06/08と第20章のPGFを同じSourceセットに対する**別のassert**として利用する。文書の本文だけを直した場合に実Goの意味まで再生成しないこと、Graphの定義表を直した場合に生成物・説明の参照版が適切に失効すること、Source A→B→Aで旧開示・旧Evidenceを復活させないことを比較する。試験の正本は[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)に維持し、FixtureのExpected JSONは採用前候補のままとする。

**受入上限**：最初はCLI実呼出しで、選択Pluginと一文書の対応・版・可読性を示せることまで。Graphの正式`*.tei.md` Reader・Go生成・Provider実利用・Pluginマニュアル一般公開・Studio/Harness・Owner意味受理の完了を代用しない。全体P0はStudio Stage1→Stage2（#2831/#4583）、並行P0は実Entry／Provider（#4495/#1251）。Plugin文書をその新Hard Gateにしない。

### 21.7 実行可能な使用例を、Pluginの契約・説明・Source変更へ結び付ける

<!-- tei-20261115-plugin-help-runtime-rule-crosscheck -->

第21.6節で特定した文書SourceRefの不足については、**実行できる使用例を説明書に置くこと**と、**実際に選択されたPluginの使用例として有効であること**を別々に検査する。mainに入った[Rule付きGo参照実装 #4729](https://github.com/hat47x/tei-platform/pull/4729)と[同一生成バイナリへのNode指定 #4733](https://github.com/hat47x/tei-platform/pull/4733)を、最初の試験の基線とする。

#### 共通Fixtureを再利用する

`testdata/tei-md-graph/`は現在**6入力**を持つ。Graph定義元はMarkdownのNode/Edge表、Rule定義元は一行の明示的な規則表、Mermaidはその表示、`independent-expected.candidate.json`は生成器と独立した期待値候補である。

Ruleの「起点 = 対象ノード」と「終点 = 対象ノード」は、限定参照Readerが`from`／`to`へ解釈し、Goの`e.from == nodeID`／`e.to == nodeID`という**異なる判断処理**に変換している。Node ID・Edge IDとRuleの元byte位置はReference側で保持される。表示用Mermaidの向きや配置は、Rule選択や業務意味の受理を代行しない。

生成物の使用例では、単に`go run`で全件を出すだけでなく、[#4733](https://github.com/hat47x/tei-platform/pull/4733)で確認された**同一生成バイナリ**への`-node n-1`、`-node n-2`、未知Node、明示空ID、余分な引数の拒否を使う。これにより、手書きGoへの委譲でも、出力を固定JSONで作るだけでもない最小の処理を比較できる。ただしこの`-node`は**限定Referenceの生成プログラムの引数**であり、製品`tei`コマンドに同じ引数が実装されたことを意味しない。

#### Manualの使用例を検証する最小照合票

| 照合する事実 | 初回の確認方法 | 不一致の扱い |
| --- | --- | --- |
| **対象と版** | `plugin-inventory`の選択Plugin ID/Version、環境、Lockと公開DocのPlugin/Contract Pinを対応付ける | 選択Providerと例の対象が異なれば現行の実利用例にしない |
| **定義と出典** | 明示選択されたSourceのRevision、Graph/Ruleの元byteとSpan、Doc IDとDoc Revisionを保持 | 同名ファイルや同じ表示ラベルだけでは対応を確定しない |
| **使用例の入口** | Referenceの`go run`／生成Binaryと製品`tei commands`を区別し、実argv・引数・作用を照合 | 未実装の`plugin docs`やReference固有Flagを製品コマンドとして案内しない |
| **実挙動とExpected** | 同じ生成BinaryへのNode別要求・拒否を実Processで観測し、独立Expected候補と比べる | Reference合格をProduct Provider／Build受理にしない |
| **公開資格** | 上位Aから下位BへのDoc参照と、その利用時点のDisclosureを別に検査 | 閲覧可能から第三者再公開・実行Grantへ昇格させない |

**文書自体の変更と意味の変更を分けて検査する。** 説明文だけの変更では文書索引と掲載例の現在性を再検査するが、Graph/Ruleが同じであると検証できた生成Goを理由なく再Buildしない。Ruleの起点条件を終点条件へ変更したら、意味上の生成処理と期待値の更新を要する。MermaidのLR/TB変更だけなら、表示Artifactを再確認してもRule由来のGoが変わらないことを検査する。いずれもSourceのA→B→Aで古いOwner受理・Doc開示・Evidence資格を無条件に復活させない。

#### Source Indexで実証されたことと、Plugin文書に不足すること

main統合済み[PR #4742](https://github.com/hat47x/tei-platform/pull/4742)では、`reference/tei-md-graph-reader/sourceindex_bridge_test.go`が、Node／Edge／Ruleの元byte位置を既存`sourceindex.NewArtifact`・`RangeFromOffsets`・`Index.Validate`で照合する。有効5入力のSource fingerprintは原byteに結び付いており、文末へ説明を追記しただけでも、**古いSource Index Artifactを現行Sourceとして受理しない**。前回の§21.7が求めるSource出典の一部について、独立した新Resolverを作らず既存APIを使えることが確認された。

ただし、`*.tei.md`の物理Formatは現在`md`であり、**Source Indexに載ったことはLanguage Plugin選択や業務Meaningの受理ではない**。このSource Index回帰はDoc参照をPluginへ帰属させる機能も、Pluginの現在版・公開資格を検査する機能も提供しない。したがって初回Plugin文書の受入票は、`(a)`同一Workspace/Source Revisionでの原byteとSpan、`(b)`選択済みPlugin/Contract版とDocumentの明示Binding、`(c)`要求者ごとの現在Disclosure、`(d)`実Consumerによるread-only取得、を**別々に観測**する。

負例では、説明だけの追記後に`(a)`の古いArtifactを拒否しつつ、Graph/Ruleの意味が不変なら無関係なGo生成を再実行しない。`(b)`〜`(d)`が未取得のときは、元byte一致だけで公開文書を返さない。これを既存PHD-01/03/05/06/08へ割り当て、別のSource Indexや文書Registryは追加しない。正式なReader接続の工程順は[製品完成計画 #4730](https://github.com/hat47x/tei-platform/pull/4730)と[#2621](https://github.com/hat47x/tei-platform/issues/2621)へ委ねる。

#### 正式Readerへ進むS0の判定を横取りしない

先行[PR #4745](https://github.com/hat47x/tei-platform/pull/4745)（未マージ）の成果を引き継いだ[PR #4751](https://github.com/hat47x/tei-platform/pull/4751)は**mainへ統合済み**である。`internal/workspace/tei_md_selected_source_pressure_test.go`が、Manifestの`semantic`管理Root、同じPinned `os.Root`からの原文取得、宣言外`drafts/`の隔離、既存Source Indexでのバイト照合と原文変更後の旧Artifact拒否を、実一時Workspaceで検証する。ただしこれは**S0-P（test-only preflight）**であり、製品`Load`は引き続き`TEI_MD_PARSER_UNBOUND`で拒否している。本節のManual/Plugin SourceRefは、その試験が成功しただけでは公開済み・選択済みにならない。検証する順序は次のとおりとする。

- **S0-a Source選択（実証済み範囲：test-only）**：main #4751の試験はManifest管理Root、物理Scan、Pinned Raw Byte、Source Index Fingerprint／Spanと未管理`drafts/`の隔離を同一Workspaceで比較した。**次の製品受入は、実`Load`がその選択・Pinned byteを正式Frontendへ渡した同一Attemptの証拠**である。Reference Readerが自分でファイルを探した結果を代用しない。
- **S0-b Reader／Roleの正式選択（次の製品Go変更）**：既存Loaderに、明示的に選択されたLanguage Provider/対応Roleだけが、S0-aで固定した同じSource byteを消費する経路を接続する。選択・Pin・Provider資格のどれかが欠ける場合は既存の拒否を維持し、旧`*.tei`の実読取りと管理Root外草稿の隔離を回帰で守る。文法・新たなRole識別子をこの計画だけで採用しない。
- **S0-c 意味と消費**：選択Sourceから受理されたMeaningへ進み、初めてProduct GeneratorとBuildの実Consumed Inputを照合する。Referenceの`go build`や`-node`成功を製品S0-cの合格に数えない。

この順序は[PR #4704](https://github.com/hat47x/tei-platform/pull/4704)／[PR #4730](https://github.com/hat47x/tei-platform/pull/4730)のReader Ownerと同一の作業列として扱い、Plugin Documentationのための第二のLoader／Resolver／検証Runnerを追加しない。**S0-Pはmainにある予備試験、S0-Aは未実証の正式Loader読取り、S0-b/cは未受理の製品接合**と明確に区別し、Source Indexが`md`形式を記録できることをLanguage Roleの受理とみなさない。

**Pluginマニュアルのread-only取得は、業務`*.tei.md`の意味Parser完成を必須前提にしない。** 公開許可のある通常の管理Markdownを、選択済みPlugin/Contract版へ結び付けるDoc SourceRefの照合は#4679で並行できる。ただし`Source Index`の存在や管理Root内の`README.md`を、Pluginの帰属・開示許可に自動変換しない。一件の文書を正式に返す場合は、明示Doc参照、現在の版・開示、実Consumerを個別に確認する。意味Parser未対応と文書へのアクセス拒否は異なる失敗として返す。

**最初の製品PRの検収票**は `(1)`同一Manifest/Source Revisionにおける実Loaderが読んだRaw byteとPinned Root、`(2)`選択Frontend/Roleの資格と拒否、`(3)`そのRaw byteのSource Index/Span、`(4)`旧`.tei`と未管理草稿の非退行、`(5)`正式Meaningと実Builder/Artifact/ProviderはNOT RUN、の五欄とする。`(1)`〜`(4)`が正負の実試験で揃うまでは、単に#4751のReference候補を呼び出せるだけでProduct S0-Aが成立したとしない。新しい合格番号や第二のScenario Storeは作らない。

#### 次のGo実装を受け入れる順序

最初の**実製品側**の変更は、[#4376](https://github.com/hat47x/tei-platform/issues/4376)で取得する選択Pluginと、[#2621](https://github.com/hat47x/tei-platform/issues/2621)で管理・選択したSource上の**公開Document一件**を型付きread-only結果に結び付けることに絞る。Source Reader/Source Indexの元byteと文書参照の適合を確認できないときは、`unsupported`／`partial`／`permission-denied`等の実際の不足を残し、単なる`not-found`や空集合へ読み替えない。合成のA→B参照は正式なDisclosure証拠ではない。

その後に、公開されたManualの操作例を既存CLI Discoveryへ照合し、`*.tei.md`の正式なRole/Reader→選択されたTarget Generator→Artifact→実Provider／通常`tei` CLIという別の経路へ進む。**Reader・Go生成・CLI使用例がすべて同じSourceを指すことだけでは、Builderが実際にそのSourceを消費したことや、Ownerが意味を受理したことにはならない。** 選択したProviderの実呼出しと独立Consumerの結果まで別の欄で検収する。

最初は既存PHD-01（版違い）、PHD-02（存在しないコマンド）、PHD-03（再公開拒否）、PHD-05（未取得・部分取得）、PHD-06（説明のみ変更）、PHD-08（旧Revisionの再採用）に、mainの6入力／Rule切替／Node別要求を**固定差分**として対応付ける。新しいScenario正本やDocument Registryは作らない。全体P0のStudio Stage1→Stage2と、並行P0の実Provider経路は変えない。

**検収資格の境界**：#4729/#4733は限定Referenceでの実Go生成・実Binary・独立Expectedを示す。現行製品の`*.tei.md` Loaderは`TEI_MD_PARSER_UNBOUND`で拒否しており、公開Manualの型付き製品取得、Plugin A/Bの正式開示、製品Target Generatorと通常CLI、Studioの自己再構築は未実証である。第21.7節はそれらを結ぶ**実装順と既存Expectedの適用先**を具体化したもので、Go製品機能を追加した記録ではない。


### 21.8 Source・候補構造・生成物・公開文書の識別を混同しない

<!-- tei-plugin-pdc-source-shape-artifact-disclosure-handoff-20261115 -->

[main統合PR #4758](https://github.com/hat47x/tei-platform/pull/4758)では、既存の限定Graph／Rule参照生成器が解釈した**候補構造**をSHA-256で識別できるようになった。Node ID、Edge IDと起点・終点、Rule IDと条件だけを正規化し、表示名、表の順序、Markdown装飾、Mermaid、元Sourceのbyte位置を含めない。生成した同一Reference Binaryから`-candidate-shape`で照会でき、`-node`との同時指定は拒否する。この引数は**Reference生成プログラムだけ**のものであり、正式な製品`tei`コマンドではない。

この成果をPluginの公開文書へ結び付けるとき、次の値を一つの「同じハッシュ」へまとめない。

| 識別・受理の対象 | 既存の根拠／次の実装で確認すること | 一致しても保証しないこと |
| --- | --- | --- |
| **Graph／Rule Sourceの原byte** | main #4742/#4751のPinned SourceとSource Index Fingerprint／元Span | 正式Language/Role・意味受理・Plugin公開資格 |
| **候補構造** | main #4758の`tei-md-graph-reference/shape-v1`による`CandidateShapeFingerprint` | 元Sourceの同一性、選択された正式Meaning、Toolchain・生成物の同一性 |
| **実生成Artifact** | main #4733/#4758の実Binary SHA-256と実Consumerによる照会 | 選択Provider、実Builderの消費Source、Owner受理、実行Grant |
| **公開／非公開Manualの原byte** | PDC-0候補の各Doc Source SHA-256／ID／適用Contract版と、明示Doc参照 | 開示資格、再公開権限、Source-backed Product Readの成立 |
| **現在のPluginと利用資格** | 実`plugin-inventory`のID・正確な版・Lock／現在のAudience・Disclosure／要求Consumer | 上記どのハッシュ一致からも自動導出できない。実Provider Callはさらに別資格 |

**併用するFixtureを固定する。** [PDC-0 Issue #4701](https://github.com/hat47x/tei-platform/issues/4701)の[main統合済みPR #4757](https://github.com/hat47x/tei-platform/pull/4757)は、Plugin A（`fixture.graph-base`）／B（`fixture.graph-extension`）／C、公開Manualと非公開Manual、現在のGraph／Rule Sourceを**複製せず参照**する合成入力である。Rule表追加後の実Raw Source SHA-256へ更新され、13候補ケースと14種類の改変をGoで監査する。PR #4757のexact HEADの全体健全性・増分・依存検査は成功しているが、**main統合済み**。そのJSONの`sourceRefStatus: candidate-unbound`／`adoption: proposal-only`は正式なDoc参照・公開Schema・AuthZの受理ではない。

#### 変更に応じた必要な再確認

- **説明文だけ変更**：文書の原byteとRevision、引用された使用例、開示資格を再確認する。Graph／Rule候補構造が変わらない場合でも、以前のSource Index Artifactを新しい原文の証拠として再利用しない。生成Goの意味・実Buildの再実行が不要と断定するには、実Consumed ClosureとGenerator版の確認が別途必要。
- **Mermaidの配置だけ変更**：表示を再確認する。Node/Edge/Ruleが同じならReference候補構造指紋は不変となるが、Source byteは変わる。配置を意味Ruleへ黙って昇格しない。
- **Edgeの向き・Rule条件変更**：候補構造指紋が変わる。正式Meaningを受理した後に初めて関連生成ArtifactとConsumerの再検証を判定する。候補指紋だけでどのBuilderを省略するか決めない。
- **Toolchain／Generator版変更**：候補指紋が同じでも、生成Artifactと実消費・配布資格は再確認する。
- **Plugin Lock／Doc版／Audience変更、A→B→A**：旧いDocument Replyと開示の成功を復活させない。公開文書のパスやDigestが一致しても、非公開の本文・ID・件数・Digestを未許可Consumerへ返さない。

#### 実装引継ぎを二段に限定する

**PDC-0（[#4701](https://github.com/hat47x/tei-platform/issues/4701)）**は合成Fixtureと独立Expected候補の監査を担当する。#4757のGo監査はmainへ統合済みだが、OwnerのExpected正式受理と製品Doc Reader・現在Disclosureの実検証は別である。参照Goの成功を正式な文書取得や開示判定へ数えない。

**PDC-1（[#4714](https://github.com/hat47x/tei-platform/issues/4714)）**の最初の製品Go PRは、選択済みPlugin一件・公開Document一件について、**実Workspaceの管理Sourceから読んだ現在の原byte／SourceRefと、選択済みPlugin ID・正確な版・Contract・Lock・Audienceを、既存のread-only Application Operationで照合する**ところまでとする。既存のPlugin Inventory自体に文書Readerを組み込まず、採用前Fixture JSONを正式Plugin Manifestへ流用しない。Denied・Partial・未ロード・版不一致・曖昧な対象は理由を区別し、許可のない文書本文やメタデータを返さない。Manual記載の`tei commands`と、Reference Binary固有の`-candidate-shape`／`-node`は実在する入口を別々に検査する。

**最初の検収票**：`Source byte/Span`、`Doc SourceRef/版`、`Selected Plugin/Lock`、`Current Disclosure`、`Read-only Consumer Reply`を同一Attemptで示す。候補構造指紋と実Binary SHA-256は**別欄のReference Witness**であり、製品Target Generator、実Provider二Consumer、Studio Stage1→Stage2やOwner意味受理を代用しない。新たなDoc Registry、第二Resolver、Source Snapshot Engine、検証番号やHard Gateは作らず、既存PDC-00〜08、PHD、#1180/#2514を再利用する。

**資格**：#4758は実Go生成・同一Reference Binary照会までmainに存在する。#4757は合成Fixture/Go監査をmain統合済み（対象HEADのCI成功、独立Expectedは候補）。PDC-1の製品文書読取りは未実装。第21.8節はこれらの実際の状態を照合した計画・検収方針であり、製品実装と正式Owner受理の記録ではない。


### 21.9 PDC-0の実CI結果から、公開文書一件の製品Readへ移る

<!-- tei-plugin-pdc0-green-to-product-read-20261115 -->

**最初の実装で閉じるのは、「選択されたPluginについて、その版に対応する公開文書を実Sourceから一件だけ取得できるか」という不足である。** Graph/Ruleの限定Go生成、Source Index、Manifest管理Rootの予備検証、公開Manualの合成Fixture監査は、それぞれ実証済みの範囲を持つが、これだけでこの不足は閉じない。

#### 合成Fixtureの実証結果と資格上限

[PDC-0のmain統合済みPR #4757](https://github.com/hat47x/tei-platform/pull/4757) は、最新mainのGraphに追加された明示Rule表を含む原byteで固定し直した、A/B/C合成Plugin・公開／非公開Manual・13件の採用前Expected候補を持つ。既存 `ParseCandidate`／`ParseRuleCandidate` と実Source byte/Span、Graph・両ManualのSHA-256、14種類の合成変異を照合する **Reference Go試験** を追加した。

#4757の対象HEAD `d9219cf051918786290f167d1201bb3c46d90eca` では、[Repository Health実行 #43649576594](https://github.com/hat47x/tei-platform/actions/runs/43649576594) が成功し、ログに `ok tei/reference/plugin-doc-reference`、`PASS gofmt -l . is empty`、`PASS go vet ./...`、`PASS go test -count=1 -timeout 60m ./...` が残った。Cache Full/Incremental検証 #43649576625、既知脆弱性チェック #43649576602 も成功した。**この結果を「PDC-0候補Fixture監査のGo実行成功」と呼ぶ**。独立ExpectedのOwner正式受理や、実WorkspaceでのA/B選択・Product文書読取・開示拒否は含まれない。新HEAD・main統合時には試行を再確認する。

旧[Draft #4726](https://github.com/hat47x/tei-platform/pull/4726)では、更新前のGraph SourceのSHA-256を固定していたため、並行mainで追加されたRule表と食い違い、実CIがFAILした。元バイトの変化を機械的に「説明だけの変更」へ分類しない。*Source byte*の不一致をまず検出し、その後に定義表・Rule・表示・Manualのどこが変化したかを意味別に判定してから再利用を決める。Source Pinの値が新しくなっても、以前の開示許可・意味受理・実行Receiptは自動的に復活しない。

#### PDC-1の最初のGo差分

| 順序 | 現行製品の利用点と追加する最小の接続 | 初回の合格範囲 |
| --- | --- | --- |
| D1-0 選択を確定 | 実 `tei commands` と `plugin-inventory`（Workspace、Environment、必要なLock）で**実選択済み**Plugin ID/Version/Requires/Resolverを取得する | 検証用JSONのA/Bを「製品で選択済み」とは扱わない。CompatibleMajorだけから上位の厳密版を選ばない |
| D1-1 Doc帰属を照合 | 選択Pluginから**明示的に帰属付けられた**公開Doc一件のID、適用Contract版、管理Sourceへの参照を解決する。正式な帰属契約が無ければ未対応として返す | 同名・同ディレクトリ・Source Index参照0件だけから文書帰属や不存在を推論しない |
| D1-2 元Sourceを取得 | 既存Workspace管理Root、Source Index、Source byteの読取り経路を利用し、文書の元byte、位置、版、取得状態を比較する | `BuildSourceIndexFromLoad`の保存byteは、Manifest/Imports/Lock/Disclosureを含む原子的な全ファイルSnapshotの証明ではない |
| D1-3 公開資格を確認 | 文書参照と現在Audience/Disclosureを**Owner境界で**検査し、許可された必要範囲だけを返す | Fixtureの`visibility`は正式Grantではない。許可不明・途中切断なら本文と非公開Metadataを送らない |
| D1-4 使用例を検証 | 本文中のCLI/Operationを実 `tei commands`／既存read-only Operationと照合して返す | Reference生成バイナリの`-node`は製品`tei`のFlagではない。例示コマンドをHostへ無断実行しない |

**D1-0実選択の上位依存を追加して検証する（PR #4826）**：main統合済み[#4800](https://github.com/hat47x/tei-platform/pull/4800)の`documentReadPreflight`を拡張し、選択された下位Plugin Bの**直接`Requires`だけ**について、既存Resolver/Lockが実際に選んだ上位AのID・`compatibleMajor`・正確なVersion・Lock状態・不一致理由を`upstreamSelection`として返す。C→B→Aの依存があっても、Cの直接上位をAと偽らない。版不一致、上位の未宣言・未選択・未解決、Lockなし・不一致を独立に表し、二つ目のResolverは実行しない。この結果は**どの版を参照する可能性があるかの選択証拠だけ**であり、Aの公開Documentが存在することも、Aの文書をBへ開示してよいことも、BからCへの再公開が許されたことも意味しない。`sourceBinding=unbound`、`disclosure=not-checked`、`readEligibility=not-assessed`を保ち、D1-1（正式Doc帰属）以降と区別する。[#4826](https://github.com/hat47x/tei-platform/pull/4826)の直接上位Plugin選択・Version/Lock投影は**mainへ統合済み**である。ただし、上位Doc SourceRef・現在Disclosure・文書の取得資格を実装したわけではなく、当該PRの全体CIを一律に成功扱いしない。

**D1-0／D1-4の接合検査（[Go回帰 #4845](https://github.com/hat47x/tei-platform/pull/4845)）**：PDC-0の採用前公開Manualと実Product CLIの`tei commands`／`plugin-inventory`を一つのビルド済みBinaryで突き合わせ、合成Plugin Aが実Workspaceで未選択として拒否されること、実選択PluginがLockなしでは`lock-unknown`・実Lock付きでは`exact-version-pinned`になることを確認する。**いずれの場合も**`sourceBinding=unbound`、`disclosure=not-checked`、`readEligibility=not-assessed`であり、候補の公開／非公開Doc ID・Source Path・私的本文をInventoryに載せない。このGoテストは現時点で**新HEAD CI確認待ち**。成功しても製品Doc帰属（D1-1）、元文書Read（D1-2）、現在Audience/Disclosure（D1-3）は未実装のまま。既存CLI/ResolverとPDC-0候補を再利用し、正式Doc Schemaを推測で採用しない。

**最初の製品テストを置く場所**は、#4714が所有する実CLI／Application Operationの経路である。#4757の合成FixtureをSourceと期待値の対照に利用しても、正式なDocument grammar、第二Resolver、Document Registry、AI専用Readerや新Hostは作らない。通常のMarkdownマニュアル一件のread-only取得には、業務意味用の正式`*.tei.md` Reader完成を先行条件にしない。一方、同ManualからリンクしたGraph/Ruleの**意味受理・生成**には正式Reader/Meaning/Targetの検証を要求する。

D1の独立負例は、(1)未選択Plugin、(2)同名別Doc、(3)CompatibleMajorのみでexact版不明、(4)旧版Manual、(5)非公開Doc/再公開、(6)Source変更・A→B→A、(7)partial reply/後着応答、(8)文書内にだけある未実装Commandである。PDC-0 JSONの期待値をそのまま実製品の認可結果とするのではなく、**実Productの同一Attemptで観測できた範囲**を#1180/#2514に渡す。

#### 計画上の状態と優先順位

**PDC-0**：固定Source・候補Expectedと、#4757の当該HEADでのGo Fixture監査は **CI PASS**。正式なOwner独立Expected受理、実開示制御は未達。**PDC-1**：Doc帰属・Source/Contract/現在Disclosureの製品read-only一往復は **未実装／未実測**。PDC-1の実装に向けた入力品質確認ができた段階であり、両者を同じ「完了」にまとめない。

実装Ownerは[#4701](https://github.com/hat47x/tei-platform/issues/4701)（候補Fixture）、[#4714](https://github.com/hat47x/tei-platform/issues/4714)（最初の製品一件Read）、[#4679](https://github.com/hat47x/tei-platform/issues/4679)（共通公開Doc契約）、[#2621](https://github.com/hat47x/tei-platform/issues/2621)（業務意味Reader）、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)（独立検証）を維持する。製品の最優先は引き続きStudio Stage1→Stage2（#2831/#4583）と通常CLI→実Provider→独立Consumer（#1251/#4495）であり、このPDC-1を新しいP0 Hard Gateにはしない。

**資格**：第20・21章は、現行mainの第15〜18章を維持しながら、生成プラグインの一機能とPlugin説明の利用時適合を切り出した**設計・検収案**である。正式 *.tei.md Reader、新Generator、実Plugin E2E、Plugin Help API、実AI Harness、Owner受理を今回実装・実測したわけではない。


### 21.10 実Pluginの選択から文書の公開可否を確認するまで（2026年11月15日・統合版）

[main統合済みのPR #4800](https://github.com/hat47x/tei-platform/pull/4800)で、製品の`plugin-inventory -plugin`詳細結果に`documentReadPreflight`が加わった。既存Inventoryが確定したPlugin ID、Environment、解決した正確な版、Lockの一致状況を**同じReportから**確認する。新たなResolverを呼び直す処理ではない。未選択、部分Scan、Resolver未解決、版不明、Lock未提示・不一致などを区別でき、`exact-version-pinned`もその一状態にすぎない。選択に成功していても、結果は`sourceBinding=unbound`、`disclosure=not-checked`、`readEligibility=not-assessed`のままである。**Pluginを選択できたことと、その文書を閲覧できることを同一視しない。**

[main統合済みのPR #4804](https://github.com/hat47x/tei-platform/pull/4804)では、合成Fixture PDC-0についてGraph／Ruleの候補構造、生成Go、Graph原文、公開Manual原文を別々に照合するGo回帰試験が成立した。配置や説明だけを編集した場合でも、変更された元ファイルのバイト指紋は再検証が必要である。公開Manualだけが変わった場合は、Graphの意味が変わらなくてもManual自身のSource Revisionが更新対象となる。ただし、このFixtureは引き続き`proposal-only`であり、製品で選択されたDocumentや現在のDisclosureを証明するものではない。

**次に実装する一件の縦断**は、既存[#4714](https://github.com/hat47x/tei-platform/issues/4714)・[#4679](https://github.com/hat47x/tei-platform/issues/4679)が担当する。受理済みのPlugin→Document帰属契約から一つの安定Document ID、適用Contract版、管理SourceRefを解決し、実Source byte／Revisionと現在のAudience・Disclosureを**同じ読取り試行**で確認して、許可された部分だけを返す。正式な帰属契約が未定なら、同名ファイルやGraph候補から推測せず`unsupported`として止める。

| 検収する状態 | 次の実製品テストで求めること |
| --- | --- |
| 未選択Plugin、版不一致、Lock欠落、Resolver失敗 | Doc参照へ進まず、既存Inventoryの結果を根拠とする |
| 正式Doc帰属なし、Doc/Contract版不一致 | 候補JSONやファイル名を正本として補完せず、未対応を明示する |
| Source差替え、A→B→A、部分取得、後着応答 | 古い指紋・過去の開示資格を復活させず、取得範囲と現在版を再確認する |
| 非公開・Audience未確認、未実装のManual記載Operation | 本文、非公開ID・件数・Digestを漏らさず、実在しない操作を実行しない |

**CIと製品受入も分離する。** [整形修正 #4818](https://github.com/hat47x/tei-platform/pull/4818)はmain統合済みだが、その対象HEADのRepository Healthは別件のStudio Workbench固定版不一致（`workbench_revision_mismatch`）で失敗した。これはPlugin事前検査の文書公開権限が検証されたことを意味しないし、失敗を伏せて全体Greenとする理由にもならない。P0のWorkbench実Build／Consumerの対応は[#2831](https://github.com/hat47x/tei-platform/issues/2831)・[#4583](https://github.com/hat47x/tei-platform/issues/4583)の既存Ownerへ返す。

通常Markdownの公開Manualの読取りに、業務意味用の正式`*.tei.md` Reader（S0-A）の完成を新しい前提として課さない。逆に、そのManualから参照するGraph／Ruleを製品で意味解釈・生成・実行する場合は、[#2621](https://github.com/hat47x/tei-platform/issues/2621)・[#988](https://github.com/hat47x/tei-platform/issues/988)のReader選択とMeaning受理を別に要求する。第二のDocument Registry、Graph Runtime、Grant正本やHard Gateは作らず、第22章のPlugin合成と現行P0の順序を維持する。

---

<!-- plugin-cross-surface-closure-20261115 -->
## 22. 横断Pluginの合成を実Consumerの資格まで一件ずつ閉じる（2026-11-15横断統合）

### 22.1 追加する判断と、既存契約の再利用

他チャットのDesktopセルフビルド、宣言的構文・標準データ様式、Lifecycle Graph・Table Hook、YIC Harness、Plugin公開知識の結論を照合した。Plugin導入や単体テストの成功と、必要Targetへの収録、実Provider呼出し、業務上の作用、公開文書と結果の受領は別の資格である。§12のT0〜T4/S0〜S5、§14の工程別依存閉包、§19〜21の公開文書、既存#1180/#2514の独立Expectedを継承する。

**今回の最小単位は、一つのApplication Operation・一つの選択済みProvider・一つの実Consumerの接続検収票**とする。新しいRegistry／Resolver／Host／証拠Schemaを作らず、既存のSource Reference、Contract/Lock、Build ArtifactSet、Attempt、Effect Receiptを同じ試行から参照するread-only Projectionとして構成する。Plugin名や表示ラベルの一致ではなく、Source/Contract/Implementation/Artifact/AttemptのIDと版を固定する。

### 22.2 接続検収票の照合面

| 照合面 | 実際に確かめるもの | そこから推定してはいけないもの |
| --- | --- | --- |
| Source・Meaning | 原byteと位置、意味ID・Graph Edge ID、Rule版とOwner採用範囲 | Parse成功＝意味受理 |
| Requirement・Contract | Operationの型・Scope・Effect・Failure、契約exact版・fingerprint | 宣言＝Provider適合 |
| Composition・Lock | 案件・Targetに選択されたProvider ID/版/実装、必要な依存閉包 | 導入済み＝実収録 |
| Build・Delivery | 実Builder、工程別Member、Artifact/配置物・Resourceの版 | 同梱＝実呼出し |
| Invocation・Authority | Hostの現在Grant、対象Identity/expected version、実Entry | 呼出し＝Commit |
| Effect・Result | Read完全性、Failure/unknown、Receiptと独立再照会 | Result＝全員へ開示可 |
| Documentation・Disclosure | 明示Doc帰属・契約版、管理Source、現在Audience/Disclosure | Manual読取り＝意味受理 |
| Consumer | CLI、実Windows WebView2、MCP/VUIなどの受領入口と結果世代 | 一入口PASS＝他入口PASS |

各行の状態は、未実施・不明・部分取得・拒否・非対応を区別する。Provider、Doc、Source、Artifact、Grantの更新世代が異なるため、「現在有効」を単一の真偽値にまとめない。

### 22.3 最初に通す二つの縦断

**A：実Providerの二入口利用（並行P0）。** #1251/#4495の一つのread-only Application Operationを、実製品CLIとStudio/Wailsの独立Consumerから呼ぶ。ProfileがBを選び、実TargetへBを収録し、実EntryでBを呼ぶことを別に照合する。B選択なのにAを呼んで同値結果を返してもFAIL。Stage1→Stage2正式BuildとWindows WebView2での実受領は#2831/#4583の独立P0であり、CLIのみの成功から推定しない。

**B：一Plugin・一公開Docの取得（P1、Aと独立）。** main統合済みのPDC-0 #4757はGraph/Rule・Manualの合成Fixture監査であり、製品Doc Readerではない。PDC-1 #4714は実製品のcommands・plugin-inventoryで選択IDとexact版／Lockを固定し、Ownerが明示したDoc ID・適用Contract版・管理SourceRef・現在Audience/Disclosureを照合して、公開Markdown一件をread-onlyの型付きOperationで取得する。Doc帰属・開示資格が未接続なら理由付きunsupported／拒否／partialとする。同名ファイル、CompatibleMajor、合成Fixtureのvisibilityから文書の帰属や許可を推定しない。正式な業務用 *.tei.md Readerや未実装のPlugin文書専用コマンドは先行条件にしない。

AとBの成功も、Graph/Ruleの製品意味受理やPlugin自身のセルフビルド成功ではない。#2621/#1121で正式Reader→Meaning→生成Go→生成Binary内の実処理→実Consumerを段階検証し、Goへの委譲だけを生成比率に算入しない。YIC Harness/AI Skillは実在するOperation/Contract/文書だけを案内し、第二の権限や操作正本は持たない。

### 22.4 更新時は影響する資格だけを失効させる

- **Manual・説明だけの変更**：Raw Source/Doc Revisionと開示・受領を再照合。意味や生成物の無条件失効は避ける。ただし旧Manualと新Contractの混用は拒否する。
- **Graphの配置変更**：Source byteは変わり得るが、意味Graph/Ruleが不変なら生成Goの再生成は不要。構造指紋一致をOwner意味受理の更新としない。
- **Graph Edge方向・Rule・Contract変更**：意味、依存Provider、生成Artifact、適用Scenarioを再評価する。A→B→Aで旧Grant/Receiptを復活させない。
- **Provider・Generator・Toolchain変更**：実装ID、実Builder、収録Artifactと実Consumerの適格性を再判定。同じ値・同じ生成byteだけでは代替資格を与えない。
- **Audience・Grant・Target変更**：再生成を要しない場合も現在の実行・開示資格を再検証。Local Studioのno-authを共有Targetへ伝播しない。

この影響範囲判定は#2600／Verified Composition BOM（#3267）へ引き渡す。工程別に必要なGeneratorとRuntime Providerを分離し、未選択Pluginの不要な同梱を避ける。

### 22.5 既存の独立Expectedへ戻す反証候補

| 条件を一つ変える反証 | 期待する観測・停止 | 既存Owner |
| --- | --- | --- |
| B選択でAを実Callし、値は同一 | 選択／実Call不一致をFAIL | #1251、PLC-05 |
| Build時Generatorは必要、Runtime Providerは未収録 | Generatorの不必要なRuntime同梱をせず、Provider欠落の呼出しは不可 | #3267/#4583 |
| Manual更新後に旧文書の応答が遅延到着 | Doc/Contract/Audience/Consumer世代不一致を拒否 | #4714、PHD/PDC |
| Layoutのみ変更／Edge方向を反転 | 前者は必要なbyte資格のみ、後者は意味・生成を再評価 | #4758/#4781、PDK-04 |
| Hook自動Callと実装内Callで同じ作用Providerへ到達 | Guard前到達・二重Callの可能性を実作用Targetの停止条件とする | #1129、HG-10/11 |
| Commit後ACK喪失またはGrant失効 | unknown・lookup-first・現在Authorityへ戻し、無条件再試行を拒否 | #1129/#1174 |

この表は#1180/#2514の独立Expectedの**採用前候補**であり、テストの第二正本にはしない。既存HG/PLC/PHD/PDKとの重複テスト実装を避ける。

### 22.6 実装順・統合条件

1. **P0-S** #2831/#4583：正式非Plugin Desktop BuildのStage1→Stage2と実Windows WebView2受領。
2. **P0-P** #1251/#4495：実製品CLIと独立Consumerからselected＝included＝invokedを別観測で確認。
3. **P1-D** #4714/#4679：実選択Plugin一件から公開Doc一件をSource/Contract/Disclosure付きでread-only取得。P0のHard Gateにはしない。
4. **P1-G** #2621/#1121：正式Frontend、意味受理、Graph/Ruleからの生成・実行、Plugin自身のTEI生成比率を測る。
5. **P2-E** #1129/#1174/#4198：Guard/Call回数/Effect unknown/Receiptの負例を通してから、可変Graphの実作用適用を拡張する。

各PRは最新mainに対する小差分、exact HEADのCI・mergeability、実行したGo/CLI/Windows/DBの区別、Ownerの意味受理状態を残す。**本節はdocs-onlyの設計と受入順であり、実Provider／Product Doc Reader／正式Graph Compiler／Stage2／DB Effectの新規試験や製品受理を主張しない。**

---

<!-- plugin-contribution-selfbuild-closure-20261115 -->
## 23. Pluginの貢献単位を自己生成・実利用・再資格化につなぐ（2026-11-15横断統合）

### 23.1 Packageではなく、実際に提供された機能を検収する

第22章は選択Providerから実Consumerまでの資格を分けた。本章は、複数Pluginが同じApplicationに貢献するときの最小実装単位を明確にする。Packageは配布単位だが、貢献単位はSource Reader、意味/Rule、Operator、Data Provider、Generator、Presentation、実行Adapter、検証・説明などのRole/Contractへの実装である。単一Packageで複数Roleを提供してもよいが、Packageの導入だけで全Roleの採用・実行資格を与えない。

既存#951のContract/Provider、#1016のApplication選択、#2600の局所失効、#3267のVerified Composition BOMを唯一の正本とする。本章の貢献票は既存Source Reference・Build ArtifactSet・Attempt・Receiptを参照するread-only Projectionであり、新Registry/Lock/Resolver/Core enumを設けない。未選択Runtime Member/Secretは同梱せず、実Provider欠落を同値結果で隠さない。

### 23.2 RoleごとにSourceからConsumerへ何を保証できるか

| 貢献 | 受け取る契約・Source | 最初に実測する事実 | 次の段階で別に必要な資格 |
| --- | --- | --- | --- |
| Reader/Language | 明示Frontend、管理Root、同一Load時byte、Language版 | 元byte/Spanを保持した候補 | Owner意味受理・生成 |
| 意味/Rule/Operator | Element/Edge/Rule ID、型・Context・依存 | 対象Identityと条件・候補差分 | 採用判断・実作用 |
| Generator/Build | Accepted Meaning、実Generator/Toolchain、入力member | 実生成された判断処理・Artifact | Runtime Providerの実呼出し |
| Provider/Data | exact Contract/Lock、Host、Resource/Grant | 実EntryとRead範囲・Failure | Commit、別Target、開示 |
| UI/Workbench/VUI/MCP | 型付きOperation、UI Asset版、実Consumer | 同じResult世代の実受領 | 編集許可・Target横断適格 |
| Manual/Harness Skill | 明示Doc帰属、適用契約版、現在Disclosure | 許可Audienceで取得した説明と実在Command | 実機能や業務意味の受理 |

Source byte、候補構造指紋、Accepted Meaning、生成物SHA、契約/Lock、Manual byte、WorkbenchのHTML/JS/CSS、実Consumer世代を一種類のハッシュや一つのreadyフラグへまとめない。

### 23.3 最初のGraph/Rule Pluginを通す実装順

1. **C0 実Source選択・Reader接合**（#1018/#988/#2621）：明示選択したGraph/Ruleの同一Workspace.Load byteから、Element/Relation ID・Span・Source Indexを照合。未選択tei.mdは従来の未束縛診断で止め、同名Draftへfallbackしない。Graphの多重辺とWindowのNULL/時間窓は個別Language/Roleの判断に残す。
2. **C1 意味受理**（#267/#1121）：OwnerがRule/Graphの対象・必要Context・独立Expectedを採用する。Reference指紋・Source Index一致・AIの候補から自己承認しない。外部部品はTODO＋Mock/Contract Testで全体のシミュレーションを先行できるが、Mockを本番部品の完成扱いにしない。
3. **C2 生成コードの実体**（#1121/#2831）：Node/Edge/Ruleの変更に応じて振る舞いが変わるGo処理を実生成。TEIが生成した分岐・検証・Bindingと、単純に外部Goへdelegateした部分、手書き固定部分を区別。行数だけでなく、意味を含む生成処理範囲と変更後の手修正量を測る。
4. **C3 実Provider二入口**（#1251/#4495/#4583）：通常製品CLIから選択済みProviderのactual entryと独立Expectedを照合し、Studio/Wailsの独立Consumerでも契約・Result世代を確認。正式な非Plugin Studio Stage1→Stage2とWindows WebView2は別のP0 Gateであり、生成Reference BinaryのCLI結果を流用しない。
5. **C4 公開知識とAI協業**（#4714/#4679/#1124）：Plugin Inventoryのexact選択から公開Manual一件のSource-backed取得と現在Disclosureを検証し、read-only Inspector/YIC Harnessへ許可された版だけを渡す。手引きにだけ現れる未実装Commandを案内しない。編集はPreview→Resolve→Admit→Commit→独立再Readに委ねる。
6. **C5 実作用を持つ拡張**（#1129/#1174/#4198）：Guardの順序、実Call回数、現在Grant、Receipt/unknownを検証した後に適用範囲を広げる。C0〜C4の成功からDB更新・通知の実行資格を推定しない。

最短の次の製品差分はC0の一Graph/Rule Sourceとする。C1〜C5を一PRに詰め込まない。Window・REA・組織・BRMSの事例は、同じSource選択/追跡境界の反証を独立Ownerに渡してから適用する。

### 23.4 配布・更新の工程別依存と再資格化

Go単一Binaryの静的構成を標準とし、Build専用Generator、Runtime Provider、Desktopへ埋め込むUI資産、公開Manualは工程別に必要な集合を算出する。単一Packageだからという理由で全成果物へ一括同梱しない。外部Host/プロセス分離は更新頻度・隔離・権限が必要になった場合に限る。

更新時には、(a) Contract/Providerのexact選択、(b)実Builder/Toolchain/生成Artifact、(c) 配布Imageと実埋込Assetのbyte版、(d) Manual/Source/現在Disclosure、(e) 実ConsumerのReply/Grantを分けて検査する。Updaterの取得・配置・Process切替・旧Clientからの受領は別の資格。D2更新/切戻しは既存Backend Lifecycle計画のOwnerへ渡し、Wails v3系UpdaterやMobile試作をStudio P0のHard Gateにしない。

### 23.5 既存Scenarioへ差分だけを引き渡す反証候補

| 反証 | 変える一因子 | Expectedの要点 | 既存Owner |
| --- | --- | --- | --- |
| PCG-01 | 未選択tei.mdを同名の別Readerで読む | Reader Pin不一致を拒否し、候補をAccepted Meaningにしない | #2621 S0-A |
| PCG-02 | 同名Graphの多重Edge一本の方向を変える | Edge ID/向きの差が生成判断とExpectedへ伝わる | #1121/#1180 |
| PCG-03 | Graph Layoutだけ変える | Raw Source再照合と構造同値を分離し、不要な再生成を避ける | #2600/#4781 |
| PCG-04 | 選択Generator Bと実Binary内実装Aが食い違う | 同値結果でも実Builder/収録Member/実Call不一致でFAIL | #1251/#3267 |
| PCG-05 | WorkbenchのJS/Presenterだけ旧Revision | UI Assetと実WebView2受領の不一致を検出、Stage2未受理 | #4583/#4817 |
| PCG-06 | Manual適用版または閲覧Scopeを変える | Doc/Contract/Disclosureを再確認、非公開情報は漏らさない | #4714/#4679 |
| PCG-07 | 自動Hook Callと実装内Callで作用が二重 | Guard/回数/Receiptが未検証ならeffectful Target不適格 | #1129/#1174 |
| PCG-08 | Seed/Reader/Generatorが自己出力だけで成功申告 | 独立Expectedと外部Consumerが無ければself-build未受理 | #1018/#2831/#2514 |

PCGは新しいScenario正本ではない。#1180/#2514が既存HG/PLC/PDC/PDKと照合し、重複しないExpectedだけを採用する候補である。

### 23.6 計画の優先順と統合条件

**P0-S正式Reader S0-A、P0-R通常CLIからの実Provider、P0-B非Plugin Studio Stage1→Stage2 Windowsを並行**させる。C4公開Doc、C5実作用、Release D2はこれらの新しいHard Gateにしない。最初のGo製品差分はC0、次にC2/C3の実生成・実Callを絞り、公開Docは#4714の別PRとする。

Docs-only差分ではOwner/権限/Scenarioの責務を変更しない。PRは最新main基点、変更path、exact HEAD、CI結果（元から存在する失敗は切り分け）、必要なOwner受理を明示し、mainが進んだ場合は再基点化して現HEADを検証する。**本文は実装計画であり、製品Reader・Plugin生成・Stage2・DB/Hook作用の新規受入を意味しない。**

---

## 24. Sourceの選択から実Consumerまでを一つの検収票で追跡する（2026-11-15実装引渡し）

### 24.1 実装済みの証拠と、まだ閉じていない接続

第23章のC0〜C5は工程を分けるための地図である。次の実装PRでは、**一つの選択済みGraph/Rule Source、一つの業務判断、一つの選択Provider、一つの実Consumer**を対象に、各工程が同じSource occurrenceと契約に由来することを既存のEvidenceへ記録する。これを新しい保存モデルや横断実行エンジンにはしない。

- **mainで観測可能**：#4758/#4804はReferenceのGraph/Rule候補・生成Goと原文改変を別資格で試験する。#4826は実Plugin選択の直接上位exact版・Lockを表示する。#4853はsales.order.submitの実InspectorからCanonical ID、Source Index、元byte位置、TraceSubjectSourcesとの対応をGo回帰で照合する。#4850はREAで同じ構造キーの候補が多対多・一対多の場合、個別Relationの相手を勝手に確定しない。
- **更新後も閉じていない接続**：内蔵Rule Markdown Readerの製品Load／Source Index、旧構文との型付き意味同値、実Evaluatorの入力Read Footprint、正値RuleのGo Loweringまでは個別の実装とGo回帰がmainにある（§24.5）。未接続なのは正式Graph/Window Reader、外部Language PluginのResolver/Lock選択、業務Ownerの意味受理、実Builderによる生成Go byteの収録、通常CLIの選択Provider実呼出し、Studio Stage1→Stage2 Windows受領、現在Audienceに許された公開Manual Readである。先行成果を一括して製品完成と呼ばない。

### 24.2 最小実装パケット：A0〜A3を製品Go側で先に閉じる

| Gate | 実際に確認すること | 停止条件／独立した反証 | 既存担当 |
| --- | --- | --- | --- |
| A0 Selection | 現行Application/EnvironmentのContractとLockから対象Language Providerの実Implementationを取得。選択版・未選択・未実装を区別 | Reference ParseSelected成功、同名ファイル、compatibleMajorからの推定では代替しない。選択経路が未実装ならunsupportedで停止 | #951/#1018/#988/#2621 |
| A1 Read | A0で選択したReaderが同一Workspace.Loadの実原byte、管理Root、Source occurrenceを読む | 別時点のスキャン、管理外Draft、A→B→Aの古い読取り資格を流用しない | #2621/#2600 |
| A2 Trace | Element/Relation/Rule ID、Span、Source IndexとInspector/Traceの元byte位置を照合 | #4853の限定回帰は再利用するが、Read-only Canonicalの一致を意味受理や編集対象の確定にしない | #1124/#2497/#2621 |
| A3 Refusal / Compatibility | 未選択のMarkdown Readerを拒否し、既存tei定義の実Read/Commandの後方互換を検査 | 読取不能・部分取得・曖昧Relation候補を一意と補完しない。#4850の多重候補はpairingを作らずReviewへ返す | #988/#2514/#4850 |

A0に実装対象のProviderがなければ、設計のための仮Providerや臨時Registryで穴を埋めない。A0の選択を作る小さな製品PRと、A1〜A3のSource読取り・位置照合PRを分けることを認める。既存Workspace、Management Report、Source Index、Operationの責務を保つ。

### 24.3 意味・生成・製品実利用を同じ成功に畳まない

1. **生成内容の確認**：受理Ruleの条件、GraphのEdge ID・向き・多重性が生成Goの業務判断へ反映される。表示Layoutや説明の変更は元Sourceだけを失効させ得る。構造指紋一致でも、生成Goや実Binaryの改変を外部Expectedで検出する。外部Goへの単純委譲は生成Pluginの意味実装量に計上しない（#1121/#2600/#2514）。
2. **実利用の確認**：同じOperation/Contract/Providerについて、Build時選択、ArtifactSet収録、通常製品CLIのactual call、独立Consumer受領を別に観測する。各入口のWorld/Source/Result世代とCurrent Grantを照合する（#1251/#4495/#4583）。同値の結果でProvider違いを隠さない。
3. **説明と実行許可の確認**：#4826のupstreamSelectionは直接依存の実選択版とLockに限る。公開文書はsourceBinding=unbound、disclosure=not-checked、readEligibility=not-assessedを#4714/#4679の製品Doc Readまで維持する。WorkbenchのauthorityLimits表示だけではRelease埋込AssetやWindowsでの受領を証明しない（#4806/#4852）。

正本は既存のWorld／Model／Artifactの指紋、Plugin Inventory、Source Index、Evidence Packet #1163と独立Expected #1180/#2514である。**検収票はこれらの根拠を一件ごとに参照する読み取り専用の見方**であり、新しいBOM、Identity、全域Status、証拠DB、Scenario Runnerを導入しない。対象Sourceが部分取得、構造が曖昧、実Consumerが旧版、Grantが現在不明なら「判断できない」と表示し、成功・空集合・不存在に丸めない。

### 24.4 次の二つのPRと完了の定義

- **製品PR-S0A**（Owner #2621）：内蔵RuleのA0〜A3は製品実装と限定Go回帰があるため、正負Fixture、旧`.tei`との意味同値、Source失効を基線にする。Graph/Window・外部Language Implementation選択の未接続を別差分に残し、未選択拒否・曖昧候補・A→B→Aを既存Expectedに渡す。
- **製品PR-PLG**（Owner #1121/#1251/#4495）：S0Aが受理した一Ruleだけを生成Goの実動作へ結び、実Builder/Artifactの同一性と通常CLI→選択Provider→独立Expectedを検査する。Studio Stage2の実Windows Consumerは#2831/#4583の並行P0として別途検収し、CLIの局所合格を代用しない。

各PRで「受理した業務判断の数」「TEIから実生成された判断処理の数」「手書きまたはdelegateのみの処理の数」「変更後に手修正が必要だった箇所」「実際に受領したConsumerの数」を分けて記録する。これは数値目標を先に決めるためでなく、TEI自身によるPlugin実装の範囲が広がり、Markdown定義の記述が簡素になったかを追跡するためである。初回は固定の一例で十分であり、BRMS/REA/組織/Window/公開Doc/Updaterの完成を新たなP0依存にしない。

本節は現行mainの実証と未接続の実装順を整えるdocs-onlyの追補であり、S0-A、生成Plugin、Provider実Call、Stage2、Ownerの業務意味受理を新たに実証したものではない。

### 24.5 実製品RuleからGo生成までの現在資格（2026-11-15）

内蔵`tei.rule-authoring/v0` ReaderはManifestで選択した`tei.builtin.rule-authoring-markdown`を同じ`Workspace.Load`の原byteへ結び、従来の`semantic.Validation`とSource anchorを得る。製品Go回帰は、Source Index／Inspector、旧`.tei`との意味同値、重複Canonical IDの拒否を照合する。#4901は既存Evaluatorの実Callと、数値属性・Relation Keyへの入力Read Footprintを検査するが、入力を返すのは**テスト専用Source**であり実DB／Providerではない。さらにmain `468e1dc8` はRule参照先を変更した後の再Load、Evaluator Read先の変化、古いSource指紋の失効を確認する。

main `eeafd9cb` は`internal/semantic/validationgen.GeneratePositive`を追加した。実製品Readerが選んだ`sales.order_line.quantity_positive`と解決済み`std.decimal`から、`source.Number`を実際に呼び、正値を`value.Sign() > 0`で判定する**Goの比較・分岐**を出力する。Go回帰には生成コードの別プロセス実行（正・ゼロ・負・NULL・欠損）と、対象Attribute変更で生成byteが変わる検査がある。単なるWrapper生成や既存Evaluatorへの委譲ではない。ただし**限定的な生成器と試験コードの収録**であり、当該HEADのCI合格、Ownerの意味受理、製品Artifactへの採用、実Provider呼出しを自動的に証明しない。

| 工程 | 現時点の実装・回帰 | 次に必要な独立した証拠 |
| --- | --- | --- |
| A0〜A3／Reader | 内蔵Ruleの選択、元byte、Source Index、旧構文との意味同値 | 外部Language Pluginの実Resolver／exact Lock、Graph/Window Reader、未検証の全境界条件 |
| Evaluator／Read | 選択Ruleの正数／ゼロ／NULL／欠損、Relation Keyの重複・空集合・範囲不明、Rule変更後のRead先 | 実Providerの入力全件性・取得時点・現在Grant |
| R1／Go Lowering | 選択済みPositive＋解決済みDecimalからの実比較・分岐生成、生成Goの実Process試験 | 同じMarkdown Sourceの変更→再Load→型解決→Go再生成→実結果までの一連の差分、独立ExpectedとOwner判断 |
| R2参照Builder／R2-P製品／R3実Call | 既存参照BuilderのBuildPlanは生成Goを実読取り・隔離コンパイルし、Artifact Digest／Lock／実Binary結果と改変拒否を検査（main `c2cf3fe8`） | **R2-P**：製品で選択されたBuild IntentとRuntime Contributionの収録。**R3**：受理Functionの公開Entry、入力Binding、実Provider actual call、独立Consumer受領 |
| Studio／公開Doc／Effect | 独立した既存計画で管理 | Stage1→Stage2実Windows、現在AudienceでのDoc Read、Guard／Grant／Receipt |

### 24.6 内蔵Readerと外部Language Pluginの分離、次の実装順

内蔵`builtinAuthoringLanguageProviders`による静的実装選択と、外部Language PluginのContract／Resolver／Lock／実Binary収録は別経路である。外部実装を選べなければ`unsupported`で停止し、内蔵Readerへ黙ってfallbackしない。既存#951/#1016の選択・工程別Build閉包を用い、第二Registry／Language Hostを新設しない。`BuildSourceIndexFromLoad`は単一Loadで保持したbyteの追跡であり、Import全体や複数ファイルの原子的Snapshotを保証しない。

最短の後続差分は、[Rule製品第一縦断](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)の`sales.order_line.quantity_positive`を固定し、(1)同じMarkdown定義を変更して生成Goと実結果まで差を伝える、(2)参照BuildPlanの成功を基線に、**製品が選択したBuilder**でそのGo byteとRuntime Providerを実Artifactへ収録する、(3)Rule IDからEntryを自動公開せず、受理Functionの型付きEntry／引数Bindingを定めて通常製品CLIから選択済みProviderを実呼出しし独立Expectedと比べる、の順に閉じる。Rule集合の全件読取りと、評価に必要なData／Relation／時点の全件取得は別資格である。現在GrantやEffect／ReceiptをReader・Evaluator・生成Goの合格から推測しない。

Node-RED型のノードFlowや簡易APIへ展開する場合も、新しい意味モデルを作らず、既存の標準データ構造・Operator/Function・Process Flow・型付きOperationへ接続する。Nodeは部品のPresentationにとどまらず、Portの型・条件・必要Context・副作用と実Consumerを既存契約から説明できることを検収する。ただし最初のR2／R3をGraph全般／Node UI／API公開の完成待ちにしない。**Studio Stage1実TEI→Stage2実Windows WebView2は引き続き独立した最上位P0**とする。

本節はmainに実在する実装と未接続の工程を分ける文書追補であり、ここで新たなGo／Windows／実DB試験やOwnerの業務意味受理を行ったものではない。

### 24.7 参照Builderと公開Entryは別の進捗として管理する（2026年11月15日）

mainで確認できる`tools/reference-go-build-from-plan/validationgen_build_binding_test.go`は、実Workspaceで選ばれたRuleから生成したGoを、既存のReference BuildPlan／DirSourceResolverで**実際に読み込み、隔離ビルドしたBinaryとBuildArtifactLockを照合**する。計画確定後の生成Go差替えも拒否する。一方、そのBuildPlanはテスト用であり、製品選択済みBuilder・Runtime Contributionの収録を証明しない。Rule SourceのInspector／Source Indexが成立しても、`internal/operations/inspect_markdown_rule_entry_boundary_test.go`は**同名Capabilityの自動存在を拒否する**。

このため、R2-Pは製品Build Intent→選択Generator→実Builder入力→Artifact／Runtime収録、R3は独立した受理済みpure Function→明示公開Entry→型付きBinding→選択Provider／現在Grant→実Call→Consumerという二本の実装レーンを保つ。**R3の最初の実Provider検査はR2-Pの完成を待たない。** 両者が合格した後、Rule由来の生成実装と公開Entryを同じ意味・版・実Artifactの下で結合する。Data／Function／Businessの責務分離とNode Flowの標準Operator／Process投影を維持し、Rule IDをEntry IDとして暗黙に採用しない。

具体的な正負・Owner引渡しは[Rule第一縦断§14.5〜14.7](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)へ一本化する。本節は追加のBuilder、Entry Registry、Rule Runtime、Host、Scenario正本を作る要求ではなく、現行mainの限定Go実証と未実装の製品接続を区別する計画である。
---

<!-- cross-plugin-typed-joinpoints-20261115 -->
## 25. 横断Pluginの接続点を型付き契約で固定する（2026-11-15・設計／実装引渡し）

### 25.1 横断機能を「万能な割込み処理」にしない

Validation、監査、ログ、生成、通知、権限照会、表示拡張は、複数の入口・業務機能にまたがって再利用したい。しかし、すべてを同じ`before/after`のHookとして実行すると、**何の前後か、どのデータを見たか、誰が実行を止められるか、作用の成否がどこで確定するか**が曖昧になる。

そこで、Pluginが持つ共通の性質を「任意の処理へ割り込む権利」ではなく、**既存のOwnerが公開した接続点（join point）に対する型付きの貢献**として扱う。接続点はSource/Model/Build/Operation/Effect/Presentationの既存契約から導き、Plugin独自のGlobal Interceptor、第二のRunner、Authorityを追加しない。Go単一バイナリの静的合成では生成時に結線でき、長寿命Serverの世代切替では同じ結線条件を実行時に再検証する。

| 位置と貢献 | 具体例 | 守るべき境界 |
| --- | --- | --- |
| **Authoring／意味の候補** | Markdown Reader、Validation診断、型付きRule候補 | ParseやPluginの自己申告は意味受理ではない。原文・Source occurrenceを保持 |
| **Generation／Build** | Generator Transform、出力検査、Asset生成 | 選択Generatorと実Builderの入力byte・Artifactの資格を分ける。Build時Pluginを実Runtimeへ無条件同梱しない |
| **Operation入場前** | 入力検査、データ完全性確認、現在のHost Grant照会 | 実作用への到達前に判定する。PluginがGrantを自己発行したり、未知を許可に変えたりしない |
| **Operation内の純粋合成** | 計算、Rule、型付き値変換、read-only Query | 入出力の型・NULL／欠損／未取得・時点・粒度・Scopeを失わない |
| **実作用とその後** | DB更新、外部通知、監査の永続記録、独立Observer | Commit・送出ACK・受信・Observationは異なる。通知失敗が確定済みCommitを取り消したことにしない |
| **Consumer表示** | CLI出力、Studio Node View、Web/MCP/VUI公開、説明文書 | 表示可否・対象Audience・公開Entryを個別に判断。UIからExecution Grantを継承しない |

これは固定PluginKindの提案ではない。一つのPackageが複数の貢献を持っても、それぞれにContract、選択、依存、実利用、公開先、再資格化の対象がある。Plugin Packageは配布単位、貢献は設計・検収単位である。

### 25.2 接続点が最低限示す情報と、Graphで区別する関係

新しいCore Schemaを先に確定せず、既存Subject／Ref・Contract・Application Operation・Lifecycle/Hook・Build Intent・Source Indexの組合せで次の**照合項目**を埋められるか確認する。

| 照合項目 | 答える問い |
| --- | --- |
| 所有者と対象 | 接続点のOwnerは誰か。対象Operation／Function／Rule／Source occurrence／Targetはどれか |
| 位相と利用条件 | Authoring／Build／実行のどこか。Guardの前後か、Commit前か、Commit後か。対象行の取得範囲と時点は確定したか |
| 契約と束縛 | Required Contract、実選択Provider、実Artifact、版／fingerprint／Lock、TargetとHostは何か |
| Contextと作用 | 読める入力、必要Scope、完全性、Effectの有無、公開可能な結果、現在Host Authorityによる制約は何か |
| 呼出し責任 | 宣言された`uses`と実Callの主体・最大回数は何か。失敗時に停止／継続を決めるのは誰か |
| 順序と失効 | どの先行処理が必要か。逆順で意味が変わるか。変更時にどのConsumer／Evidenceを再確認するか |

**標準Graphは共通だが、すべての辺を「依存」にしない。** Modelが別Modelを`参照する`、ContractがProviderへ`束縛される`、OperationがProviderを`実呼出しする`、EffectがObserverに`観測される`、Node Viewが対象を`表示する`、という関係は識別子・方向・多重性・根拠が異なる。GraphのNode／Port／Edgeは同じ標準データ構造で投影できるが、各辺の意味は既存ContractとObservationのOwnerから読み取る。表示用の配線を変更しても実構成は変わらず、**配線の編集は型付きModel／Composition変更候補**としてPreview→Review→Acceptを経て初めて生成・実構成へ反映する。

同じ画面に次の三つを重ねて表示できるようにし、色・座標や「接続済み」の一語で混ぜない。

1. **宣言した配線**：Required Contract、候補Provider、指定位相、想定順序。まだ呼ばれていない。
2. **選択・生成された配線**：実Selection／Lock、生成先、Build Input／収録Artifact、実行可能なEntry。まだ現在Grantや実呼出しの証拠ではない。
3. **実際に通った配線**：Attemptと実Provider Entry、Call回数、Failure／Receipt／Effect Observation、Consumer受領。未観測の辺は`unknown`のまま残す。

Node View共通化の作業は既存の[サービス／ノード構成](SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)と[#4198](https://github.com/hat47x/tei-platform/issues/4198)、[#1124](https://github.com/hat47x/tei-platform/issues/1124)へ接続する。本節が第二の実行Graph正本やGraph Editorを所有するわけではない。

### 25.3 横断合成の適格性：順序・回数・失敗を先に決める

純粋なValidation／Transformなら、型と入力依存が成立する範囲で合成できる。一方、実作用が混じる場合、**Graphに線を描けることと、安全に実行できることは異なる**。最初のComposition Planは既存のResolverとLifecycle Ownerが以下を検査した派生物として作る。

1. ContractとTargetの適合、必須Context、現在のSource／Model／Artifact世代を確認する。Provider競合は「先に見つかったもの」で選ばず拒否する。未選択・不適合のPluginはRuntimeの実依存へ混入させない。
2. データ依存と必須Guard・Commit境界から先行関係を導く。**順序が結果に影響する二つの貢献を暗黙に並べない**。循環、曖昧な順序、Guard迂回、型・Scopeの不一致は不適格とする。交換可能性と部分失敗の独立性が確認できない処理は、並列化しない。
3. 実作用のCallerを一つに定め、1 Attempt・1対象で許される境界到達回数を検査する。宣言`uses`の自動CallとImplementation内のCallを重ねない。冪等キーがあっても、二重Callを正当化する根拠にはしない。
4. **必須Guard**の拒否と**任意Observer**の不調を同じ`warn`へ流さない。作用不明／`lookup_first`が混ざれば後続Effectと無条件Retryを止める。Commit後に発生した別Effectの失敗をCommit前の拒否として書き換えない。
5. 実行開始時のProvider／Artifact／構成世代をAttemptへ固定する。Serverの世代切替ではin-flightの旧世代を維持し、緊急Grant失効の扱いはHostが個別に決める。静的CLIは必要なときだけ再生成・再ビルドすればよく、常駐Routerを要求しない。
6. Observer・ログ・AI向けのread-only貢献であっても、Secret・個人情報・Source Path等の開示資格をHostに確認する。値を「見られる」ことと外部に「渡せる」ことを区別する。

最小例は、受理済み`sales.order_line.quantity_positive`を**pure Rule**として生成し、別途明示されたFunctionの入力検証へ参照させるものとする。Ruleの存在だけで公開Entryや実行Hookを自動生成しない。CLI／Studioは同じ型付きOperationを別のSurfaceへ投影する。将来の`sales.order.submit`等の実作用へ進む際は、入力検証→Host Guard→単一Callerの実作用→独立Observationを別の判定として示す。通知／監査が必須の業務要件なら、独立トランザクションかoutbox等の失敗整合方式をEffect Ownerが採否判断する。汎用`after` Hookによる実行だけで原子性は保証しない。

### 25.4 既存独立Expectedへの追加差分（XCJ-01〜09）

HG-10〜19、RE-01〜05、PLC-01〜09を複写せず、**横断的な配線／再利用で初めて生じる差分**だけを[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ渡す。新Runner／新Expected正本は作らない。

| Case | 一因子の対照 | 期待する判別 |
| --- | --- | --- |
| XCJ-01 | 同じPlugin PackageのBuild時Generatorだけを選ぶ／Runtime側も選ぶ | Buildで使ったPluginはRuntimeに自動収録されない。必要なRuntime Contributionだけが依存に入る |
| XCJ-02 | 同じContractのValidationをCLIから呼ぶ／Studioから呼ぶ | Source・入力・Required Context・Provider実Entry・Outcomeの意味は同じ。入口固有GrantとConsumer受領は別票 |
| XCJ-03 | Graphの表示用Edgeを移動／Contract Bindingを変更 | 前者は意味・Build変更なし。後者は変更候補として再Resolve・Reviewする。図の編集を即時Grantへ昇格させない |
| XCJ-04 | 純粋なTransform A→BとB→Aで結果が異なる | 明示順序なしの合成を拒否。両者の順序独立性を名前や型一致から仮定しない |
| XCJ-05 | Optional Observerが応答不能／必須pre-commit Guardが応答不能 | 前者の開示・監査上の制約と、後者の実作用停止を別に判定。必須処理を黙ってskipしない |
| XCJ-06 | Provider更新中、旧Attemptが実行中／新Attemptが開始 | 旧・新Binding／Artifactを混在させず、現在Grant失効は別処理。結果値の一致のみで合格にしない |
| XCJ-07 | read-only Node Viewに実CallのEvidenceなし／実Callあり | 宣言・選択の線は表示可能でも、実行済みと描かない。Attempt・対象・時点の異なるReceiptを流用しない |
| XCJ-08 | 同じEntryをCLIで同期実行／イベント・VUIから候補起動 | partial引数、ACK、発話の確認を実行済みと扱わない。未対応の配送・期限・取消の意味は`unsupported` |
| XCJ-09 | 業務Commit成功後、外部通知に失敗／ACKが不明 | Commit成否と通知Effectを独立表示。確認なしの自動再送・見かけ上のrollbackをしない |

HG-10/11（Guard前実Callと二重Call）、HG-13/14/17（内側のEffect不明）、HG-15（0行と未取得）は**実作用Pluginの先行ゲート**として維持する。[PR #4602](https://github.com/hat47x/tei-platform/pull/4602)の限定Failure修復があっても、HG-10/11や本表の実Consumerが証明済みになるわけではない。

### 25.5 実装順と、横断性を主張できる範囲

| 順序 | 具体的な最小差分 | 引渡し先・受入 |
| --- | --- | --- |
| **P0-a（既存D1と並行）** | Inspector／pure Ruleの一件について、既存Service Contract→selected Provider→型付きOperation→CLI／Studioの**read-only配線投影**を作る。必須Contextと実Entryの所在を表示する | #951/#1251/#1158/#1124。選択B／実呼出A、別Source、欠損／partialを拒否。新たなSurface Registryを作らない |
| **P0-b（実証後）** | 同一OpのProvider実Callと、CLI・Studioそれぞれの実ConsumerをAttemptで照合。宣言配線と観測配線の差をInspectorから辿れるようにする | #1251/#3262/#2514。Host実Grantは別資格。Studio Stage2は#2831/#4583で独立検収 |
| **P1（Hookを必要とする一例）** | 追加Validationと一つのbefore位相を既存Hook RunnerへLoweringし、順序・Caller・Call回数・Failureを固定。unsafeなGraph Patchを拒否する | #1129/#4198、既存HG-10/11/15。Effectful版は先行負例が揃うまで公開しない |
| **P2（Target差と外部再利用）** | 同じContractを軽量API／Node Flow／MCP／VUI・外部Hostで投影し、同期・非同期・Trigger・Current Grant／Consumerの差を比較する | #3422/#4495/#2390。Target未対応なら`unsupported`、黙ったfallback禁止 |

この順序は**TEI Studio DesktopのStage1実TEI→Stage2実Windows WebView2**と、RuleのR2-P／pure FunctionのR3を最上位P0から外さない。P0-aのread-only配線図が完成しなくても、それらの既存実装・検収を止めない。

**採用・縮小条件**：既存のContract／Operation／Hook／Graphで接続点のOwner・対象・順序・実Callを表せるなら、新しい横断Interceptor基盤は導入しない。どうしても表現できない欠落は一件のTarget／業務例と独立Expectedを先に示し、既存Ownerに必要な差分だけ返す。出力コードの行数、実Runtime依存、実起動時間、更新時の再構築範囲を最小例で測定し、最初から「Pluginだから軽量・高性能」とは主張しない。

**現在の証拠**：既存計画・mainの限定実装・Issueの静的照合をもとにした設計／実装引渡し。XCJ-01〜09の新規Go／Windows／外部Host試験、実DB Effect、Ownerによる新しい意味受理は**NOT RUN／NOT ACCEPTED**。

---

## 26. 接続検収票を現行Sourceと実Consumerへ下ろす（2026-11-15・実装パケット）

[横断Pluginの接続証拠と最小縦断](PLUGIN_CONNECTION_EVIDENCE_AND_COMPOSITION_SLICE_2026-11.md)で、前節の「型付き接続点」を**実際に存在するReader／Inventory／Service／Builderのどの事実から導けるか**まで細分化した。Node Viewの配線を先に実行可能にせず、まずHeadlessの一対象・一問・一つの読み取り専用接続検収票を作る。

| 順 | 検収する最初の一辺 | 根拠のない成功と区別するもの |
| --- | --- | --- |
| W0 | 製品`InspectSubject`→Source Index→Rule／生成Go候補 | Plugin Inventoryの旧Resolver事実、`composition.Selection`試作、現行Host Grant、実Build／実Consumerは別欄のまま |
| W1 | Rule R2-Pの正式Builder byte実消費と、別のpure Function R3の正式Entry→実Provider Callをそれぞれ検収 | 二つが別Functionなら、一本のE2E経路に合成しない。Ruleから公開Entryを暗黙に生成しない |
| W2 | 同じSubject／Workspace／版の結果を実Studio Stage2 Consumerで再確認 | Test Bridge・CLI JSONの画面表示を実Windows WebView2の受領とみなさない |
| W3 | EffectfulなHookをGuard→単一Caller→Commit→独立Observationへ限定接続 | Guard前Call、重複Call、効果不明時のwarn継続・無条件Retryを拒否 |

現行`plugin/management.Row`の`Resolved`と`composition.Selection`は、同名のPlugin／Providerでも**相互に資格を譲渡しない**。後者の`Service.Invoke`が返すBindingも、実際のHostの現在Grantや実Artifact資格ではない。対応するOwnerの実証が届かない辺は`unknown`と表し、「観測がない」ことを「呼出し不存在」に変換しない。

CPW-01〜10は**複数Ownerの証拠の接合に特有な反例**として、既存#1180／#2514へ引き渡す。最初はCPW-01／03／04／05（Workspace混同、実Call不一致、Legacy選択の誤昇格、Source A→B→A）に絞る。再資格化は#2600、実Providerは#951／#1251／#4495、標準Graphは#1124／#4198、Stage2は#2831／#4583が担当する。二つ目のResolver・Graph Runtime・権限正本は増やさない。

この段階の成果は接続条件と実装・検収手順の確定であり、W0〜W3の新Go／Windows／実DB試験やOwnerの意味受理は行っていない。**CLI先行の意味あるCodegen／Plugin自己構築とStudio Stage1→Stage2の既存最優先は維持**する。



## 製品Consumerへ渡す資格の境界（2026-11-19 横断統合）

### 一つのモデルを表示・編集・実行へ渡す際の停止線

TEIのNode View、三要素分析法のモデル、組織モデル、Rule／BRMS、協業UIは、個別の正本や実行Hostを新設する理由にはしない。既存のData／Relation／Function／Process、Source Index、Contract／Provider、Shared Acceptance、Build Execution／ArtifactSetを共通の足場とする。画面に現れるNode出現ID・Edge ID・表示位置は、意味定義のIDやSourceの書込先と同一視しない。

| 段階 | 実際に必要な根拠 | それだけでは許されないこと |
| --- | --- | --- |
| 1. 要求・選択 | Workspace／Subject／契約版／要求Roleと、既存Compositionによる明示選択 | 選択したというだけで実Providerを呼んだと主張すること |
| 2. 実読取・投影 | 実Provider Call、Source Revision、出現位置、Coverage、Resultの同一Attempt記録 | read-onlyの表示を、業務意味の受理や編集権限とみなすこと |
| 3. 編集候補・Review | 元のSource位置、対象の一意性、差分、影響するRelation／Consumer、現在のWorkspaceを再確認 | 同名Nodeや表示位置から書込先を推測すること |
| 4. 明示Accept・保存 | 既存Shared AcceptanceのOwner判断、現在のGrant、Writer適格性、Source版の再照合、実Writeと再読込 | Candidateを自動的にAccepted Meaningへ昇格すること |
| 5. 生成・実Consumer | 実Buildの入力閉包／Builder／Artifact member、製品CLIまたはWindows Stage2の実受領 | 生成ファイルの存在やTest Bridgeの成功を製品受領とみなすこと |

**保存可能なUIを先に一般化しない。** StudioBridgeのread-only操作はそのまま使い、編集候補のPreview／Reviewを先に製品画面へ接続する。WriterがSource pin、対象の一意性、Grant、失効、再読込を保証できない間は保存を `unsupported` とする。協業中の別Consumerによる読取世代と現在の書込資格も別票にする。

### 最初に製品で通す二本の縦断

- **通常CLIの一Function**：実PostgreSQL Reader→Rowset／Coverage→Data Context→RuleまたはFunction→通常CLIの実Consumer。存在・不存在・一意性などの判断には、取得範囲がそのClaimに十分であることを別途検証する。Node／三要素表示はこの経路のSource・Result投影として接続し、実DB読取の代用品にしない。
- **Studioの一変更**：同じSource上の対象をread-onlyで選択→Preview／Review→既存Shared Acceptance（資格を満たす場合のみ）→Source再読込→Stage1 TEIによるStage2生成→当該Stage2の実Windows WebView2 Consumer。Stage1／Stage2の実行主体・生成物・選択Provider・Source Revisionを同一の因果鎖に残し、別HEAD／別Attemptの成功を合算しない。

### 独立Expectedへ渡す最小反例

| ID | 反例 | 期待する停止 |
| --- | --- | --- |
| PCA-01 | 選択Provider Bに対し実CallがA | 実呼出し資格を拒否。表示JSONの一致で救済しない |
| PCA-02 | 同名二Node／平行Edgeの表示からSource書込先を一意と誤認 | 編集候補の対象未解決。Sourceを変更しない |
| PCA-03 | Preview後にSource A→B→A、またはWorkspace／Grantが変化 | 古いReview／Accept資格を再利用しない |
| PCA-04 | 部分取得なのに「該当なし」「唯一」を断定 | Claimの十分性を保留し、単なるRowset取得成功と分離 |
| PCA-05 | Stage1とは別の旧Stage2 exeを起動して検収 | Build／Consumerの因果鎖不一致として拒否 |
| PCA-06 | 二Consumerの結果世代を混ぜて一つの組織状態として公開 | 公開した組の読取Cut不一致として拒否 |
| PCA-07 | Previewは通るがWriter不在、Source pin失効、またはGrant不足 | Reviewまでに止め、保存をunsupported／拒否として扱う |

PCA-01は#951／#1251、PCA-02は#2497／#1124、PCA-03／07は既存Shared Acceptanceと#2600、PCA-04は#2586／#2506、PCA-05は#2831／#4583、PCA-06は組織モデルのOwnerへ渡す。独立Expectedの管理は#1180／#2514に集約する。**新しいResolver、意味正本、Node Runtime、専用Writer、Build Runnerは追加しない。**

これは横断設計の受入候補であり、PCA-01〜07の製品試験、Windows Stage2再入、Ownerの意味受理を実施したことを意味しない。既存の通常CLI実ProviderとStudioセルフビルドのP0を遅らせる追加Hard Gateにはしない。

> **後続 main による状態更新(2026-12-07)**: 本文が名指す次の Go ソースパスは、本文を書いた後に削除または改名され、現在の main には存在しない。本文の主張は書いた時点の事実として残す。読者がこれらのファイルを開こうとしても見つからない。
>

> - `cmd/tei-studio/host_three_view.go`
> - `internal/threeviewadapter/host.go`

<!-- STALE-CITATION-NOTE-2026-12-07 -->
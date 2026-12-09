# 実Role・業務規則・標準型Prelude・生成AI生成器・Desktop自己構築の接続

§21〜39（2026-11-08〜11-14）。このファイルは [TEI Everything is Data — 最小Bootstrap・Role解釈循環・利用資格の接続計画](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md) の一部です。状態・読み方はその入口を正とします。節番号は移しても変えていません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [21. 2026-11-08：実Roleを使う業務規則・Ontology判断根拠・外部REA候補の受理境界（実Go差分とO0計画）](#21-2026-11-08実roleを使う業務規則ontology判断根拠外部rea候補の受理境界実go差分とo0計画)
- [22. 2026-11-08：Role定義・行観測・原資料改訂の三つの時計を実Workspaceで分離](#22-2026-11-08role定義行観測原資料改訂の三つの時計を実workspaceで分離)
- [23. 2026-11-12：標準型Preludeの自己記述と、Import/実Provider/Consumerの根拠連鎖を段階接合](#23-2026-11-12標準型preludeの自己記述とimport実providerconsumerの根拠連鎖を段階接合)
- [24. 2026-11-12：自己記述の合格を「同名の定義」から「一用途で実消費した証拠」へ進める](#24-2026-11-12自己記述の合格を同名の定義から一用途で実消費した証拠へ進める)
- [24. 2026-11-13 横断統合：自己記述の製品価値・適格性・第二の意味正本を作らない実証順](#24-2026-11-13-横断統合自己記述の製品価値適格性第二の意味正本を作らない実証順)
- [25. 2026-11-13 横断深化：自己記述と生成AIによる生成器生成を接続する](#25-2026-11-13-横断深化自己記述と生成aiによる生成器生成を接続する)
- [26. 2026-11-13 製品縦断への収束：自己記述・生成器・Function起動・セルフビルドを結ぶ](#26-2026-11-13-製品縦断への収束自己記述生成器function起動セルフビルドを結ぶ)
- [27. 2026-11-13 Desktop自己構築を最優先にする実装計画と最小自己記述](#27-2026-11-13-desktop自己構築を最優先にする実装計画と最小自己記述)
- [28. 2026-11-13 Generated Desktopを最初の接合対象とする：既存CIの断線を最小化](#28-2026-11-13-generated-desktopを最初の接合対象とする既存ciの断線を最小化)
- [29. 2026-11-13 最初の実装PR：生成Workbenchを実Windows Wails Desktopで使用する](#29-2026-11-13-最初の実装pr生成workbenchを実windows-wails-desktopで使用する)
- [30. 2026-11-13 横断更新：部品再入と生成Desktopを実Build Intentへ接合する](#30-2026-11-13-横断更新部品再入と生成desktopを実build-intentへ接合する)
- [31. 2026-11-13 同一HEAD生成Desktop検収：B0実証とB1の実入力断線](#31-2026-11-13-同一head生成desktop検収b0実証とb1の実入力断線)
- [32. 2026-11-14 横断統合：DSL文法・意味・Studio・実Buildの自己記述を一つの受渡し計画へ（設計のみ）](#32-2026-11-14-横断統合dsl文法意味studio実buildの自己記述を一つの受渡し計画へ設計のみ)
- [33. 2026-11-14 言語自己記述の有限核とStudio実行配置の分離（横断設計・未実装）](#33-2026-11-14-言語自己記述の有限核とstudio実行配置の分離横断設計未実装)
- [34. 2026-11-14 DSL自己記述の次の接合：評価意味・Trait義務・検証義務・製品入口（設計・NOT RUN）](#34-2026-11-14-dsl自己記述の次の接合評価意味trait義務検証義務製品入口設計not-run)
- [35. 2026-11-14 自己記述DSLの版互換・安全な編集・DBとStudioの時点資格を接続（計画／NOT RUN）](#35-2026-11-14-自己記述dslの版互換安全な編集dbとstudioの時点資格を接続計画not-run)
- [36. 2026-11-14 自己記述からStudio実受領までの最小実証票と実行配置の独立（計画と限定CI資格）](#36-2026-11-14-自己記述からstudio実受領までの最小実証票と実行配置の独立計画と限定ci資格)
- [37. 2026-11-14 自己記述の製品受入：宣言・選抜・実行・実読取・Consumer受領を分ける（横断統合）](#37-2026-11-14-自己記述の製品受入宣言選抜実行実読取consumer受領を分ける横断統合)
- [38. 2026-11-14 Current／Frozenの版別自己記述とReader実行主体の資格を分離する（横断設計・限定CI観測）](#38-2026-11-14-currentfrozenの版別自己記述とreader実行主体の資格を分離する横断設計限定ci観測)
- [39. 2026-11-14 自己記述の実装境界を四軸に収束：意味同一性・段階別Contribution・読取被覆・Toolchain実体（実装引継ぎ）](#39-2026-11-14-自己記述の実装境界を四軸に収束意味同一性段階別contribution読取被覆toolchain実体実装引継ぎ)

## 21. 2026-11-08：実Roleを使う業務規則・Ontology判断根拠・外部REA候補の受理境界（実Go差分とO0計画）

**今回採用する範囲**：既存mainの`currency-rate-fallback`という具体的なRole→行値→業務規則の実実装を、SD-2/3への限定的な圧力事例として使用する。§17〜20のSource/Independent Required/actual Provider資格を上書きしない。[Ontology構想 #3475](https://github.com/hat47x/tei-platform/issues/3475)のO0静的Fit/Gapだけを自己記述へ接続し、実Digital Twin/Sim/SDK/SEI Hostは現在のP0実装に追加しない。REAの外部原資料→観測Evidence→TEI Candidateも別経路として保持し、役割・業務同義・現在Grantを自動受理しない。

### 21.1 mainに存在する最初の具体的な『Role宣言＋Data値でRuleを決める』Reference

[main統合 #3410](https://github.com/hat47x/tei-platform/pull/3410) の `internal/currencyrate/fallback_declaration.go` は `RoleFallback = "currency-rate-fallback"` を導入し、既存 `ir.World.Semantics`内の `Attribute.Role` を `ResolveFallback` で参照する。行値を`FallbackRows`で読むことにより`none`/`annual`という規則候補を選び、知らない文字列・空文字・複数行の規則不一致を拒否する。`internal/validation`にRoleを追加し、5 Go Testの対象を固定。X-TEAの旧動的ランタイムに埋もれた月次0比較を、少なくとも**モデル宣言と行値の組合せで観測できる**有限なProduct実装である。

ただしこれは**ドメイン実装が固定Role名と値を理解する**実績であり、[Draft #2860](https://github.com/hat47x/tei-platform/pull/2860) のtest-only `ParseSelected`が選択した汎用Role Interpreterや、Plugin-first D1のactual Providerを通じた自己記述実行ではない。`RoleFallback`はコードに定数として存在し、汎用Descriptor定義から意味契約を生成した事実はない。この実装をSD-1/SD-2の実用的な入口とし、SD-3『自分で定義したRoleを選択済み実Interpreterが解釈』の受入上限を越えない。

**既存実コードから判別できる見落とし候補（まだ不具合認定しない）**：`FallbackRows`は `[]map[CanonicalID]string` を受けるが、引数に実Read/Completeness/Scope/Source/AsOfがない。Roleが指定されたDataでも`len(rows)==0`では現実装が`FallbackNone`を返す。`row[d.Attribute]`は未存在Keyと明示空値をGoの同じ空文字として読む。現在の5試験では、全行取得済みの本当の0件と部分取得/非開示での0件、未存在とNULL相当と明示空、同じ値だが別Scope/Providerの比較、旧Rate Revision改訂の再資格化を実証していない。**行0件⇒フォールバック無しを一般的な真の結論とするには、用途別独立Read/Completeness証拠が必要**。変更要否は業務Owner/Rate機能の別判断であり、ここで失敗コード・新Loader・必須APIを直接変更しない。

### 21.2 世界の一部分を決定へ渡すときの自己記述Roleは、完全性の説明も必要

[Ontology DSL・Decision Twin #3475](https://github.com/hat47x/tei-platform/issues/3475)がO0で求めるのは、判断に必要なSubject/Relation/State/Rule/Sourceの**用途相対の切出し（Decision Context Slice）**。必要集合はモデル候補/AI自身が`required=[]`と宣言して確定させず、#3262の独立Required・#2514の独立Expectedに束縛する。取得できた集合・取得できなかった必要集合・取得不能の理由・粒度・観測時刻/有効期間・改訂・現在Disclosureを分ける。

同じSource/Modelでも Observation、Inferred、Desired、Committed、Predictedは異なる意味Roleであり、表示・外部SDKの同型値を使うことがあっても無音で同一状態に変換しない。Caseとして『在庫18と見える古い記録、現物10、確保6、未確定入荷8』のような、見かけの同一値に対し時点・権限・未確定性が異なる外部資料を使えるが、具体的な業務Expectedは#3475/SEI #677が所有し、#2620で第二Decision Engine/シミュレーション/主体性を生やさない。

**自己記述のDecision/Action役割もCandidateに留める**。現場の即応・局所手続きでさえ、Role=Action宣言は現在のHost実行資格を与えない。SEI側へ渡すときは `Inquiry`（判断要求）、`Delivery/Reply`（通信）、`Decision`（主体の判断）、`Operation`（実行意図）、`Receipt`（外部Effect証跡）、`Outcome`（観測）のIdentity/Attemptを別に管理する。TEIにSEIの目的・記憶・承認を置き換える万能Hostは作らない。現状は**O0の設計比較・read-only ContextのFit/Gapのみ**。実Ontology DSL・SDKは後続O1、実Twin/Simは#3475で定めたセルフビルドとSUI基本機能完成後のGateを維持する。

### 21.3 REA由来SourceとSHO/SUI文書では、同じRole文字列でも意味の根拠が違う

リバースエンジニアリングで発見された旧SQL・実テーブル・転記文書・DB観測は、最初は外部Evidence/Structural Candidateである。TEIの型/Relation/Roleと同名でも、原版、取得手法、Source位置、Identity/Temporal Grain、暗黙条件、NULL/部分集合、Ownerが許した受理範囲を保存しない限り正式Semanticや更新対象へ昇格させない。REAの正本/Adapterは既存#950/#3394系、Authoring・`*.tei.md` Readerは#2621/#988/#2823、SHOのSource backlink/ProvenanceはSHO固有Ownerへ委譲する。

通常MarkdownからRoleのような文字列を読めても、Loaderの `ManagedFiles.ReadByLoader=false` なら意味として未解釈である。[Issue #3346](https://github.com/hat47x/tei-platform/issues/3346) は**closed**だが、閉鎖を `*.tei.md` 正式Loader/Parserが成立した証明としない。[Draft #3031](https://github.com/hat47x/tei-platform/pull/3031) は未対応Sourceを拒否する限定Guard、正式Readerは未接続。同一Item/SubjectのCanvas表示Occurrenceと原文/Meaning受理は別、表示ProjectionのLossから逆編集先を推測しない（#2497）。OntologyのSDK/SHO文書を生成できても、Source相対のMeaningと現在Host資格は再検証する。

### 21.4 増分再生成と自己ビルド：ついにcmd/teiの実Stage2再入、ただしG4とは別

前§20時点では driver 自身の限定再入だけを参照したが、[main統合 #3433](https://github.com/hat47x/tei-platform/pull/3433)で `tei self-build`の薄いchild起動入口、[main統合 #3440](https://github.com/hat47x/tei-platform/pull/3440)で**cmd/tei自身のstage0→stage1→stage2物理再入実測**に進んだ。stage1 Artifactの実digestがstage2 Invoker digestと一致し、同一child/Artifact比較が成立する限定証拠が記録されている。さらに[main統合 #3463](https://github.com/hat47x/tei-platform/pull/3463)はWorkspace/State/Outputを明示した呼出外形とFail-closedを追加した。

ただし #3463 の `-intent` はまだ**記録のみで実Build Intent解釈をしない**。`qualified=false`を維持し、実Source Closure既定資格はrejected、Seed Trust/供給Trust/Owner受理は別。従って **SB-C1物理L3の限定的成功≠TEI標準ModelのBuild Intentを自己解釈して全体を再構築したG4成功**。Role/DSL自体の自己解釈SD-3も、物理再入によって成立したとはしない。SDK/Role DefinitionからGenerated Artifactへの変更影響はSource/Model/Toolchain/Provider/Target別に必要な範囲のみ失効させる。新Build Host/Registryを追加しない。

### 21.5 追加する限定反例 ESD-38〜44（独立Scenarioへの委譲、現時点NOT RUN）

| Case | 一軸を変える観測 | 必要な判別／Owner |
| --- | --- | --- |
| ESD-38 | RoleなしRate Data vs `currency-rate-fallback`付与、双方2行完全取得 | 宣言無いときのみ明示規則なし。Roleの有無と行値の妥当性は別。実mainの#3410局所Referenceを使用。#2620/#2514 |
| ESD-39 | Role宣言済・0行完全取得 vs 部分取得/権限で見えない0行 | `FallbackRows`の現戻値が同じでも、用途相対の確定規則は未保証。独立Read Completenessがない場合はunknown。Rate Owner/#2586 |
| ESD-40 | 指定Role行Keyを欠落、明示空、NULL相当とする | Go map lookupの空文字同値を意味上の同値としない。Missing/NULL/Explicit Emptyの受入をRate/Standard Data Ownerに確認。#2495/#2514 |
| ESD-41 | 同じ正しいRule文字列だが、Role/Plugin/World/AsOfの一つだけ変更 | 旧Conformance/SDK/生成物の現在資格を無条件再利用しない。無関係なSourceは過剰失効しない。#2600/#951 |
| ESD-42 | REAから同名Data/Roleを採取し、旧SQLにのみ更新条件を発見 | 構造候補を保持し、独立ExpectedとOwner受理までTEI Action/Source Patch/実Commitを認めない。#950/#267 |
| ESD-43 | Role付きSubjectを判断Contextへ渡すが、必要な負の制約Ruleだけ未Loaded | Rule不在ではなく判断Context partial/unknown。SEIへ存在断定/Decision/Grantを自動伝播しない。#3262/#3475 |
| ESD-44 | cmd/teiのStage2再入は成功、Build Intentは未解決／sourceClosure rejected | SB-C1物理再入の限定成功とG4未資格を併記。Role SD-3・Target実行認可を付与しない。#2831 |

### 21.6 新規実Go ReferenceとCIの再資格化

**追加テスト（保存済・実CI判定前）**：`reference/dsl-language-plugin/self_description_workspace_boundary_test.go`に `TestSelfDescriptionRawDocumentRevisionIsNotSemanticRoleRevision` を追加。同じ`semantic/probe.tei`＋Workspace Manifestを固定し、未解釈 `docs/design.md` のRole風文字列だけA→Bへ改訂して**別々の実 `workspace.Load`→`BuildSourceIndexFromLoad`**を実行する。独立Expectedは、原文Artifact fingerprintは改訂で変化、Manifest digest・Parsed World・Semantic Source/Referenceは変化なし、Raw DocumentにはSemantic Definition Referenceが発生しないこと。これはWorld/Source Fingerprintの対象範囲を区別する局所回帰であり、Raw文書の開示許可、正式Role Parser、決定能力、非公開二世界Noninterferenceの証明ではない。

**CI真偽とベース差異**：前§20のコミット `e0a60786ffe84bc68c4e27bfa59c37a1944cb241` の[Health #42396595545](https://github.com/hat47x/tei-platform/actions/runs/42396595545)はcompleted/**failure**。実ログで Go test/vet/tei validateはPASS、gofmt FAILが指すファイルは `tools/reference-plugin-capability-coverage/coverage_test.go` で、当PRのGo新Testではなく並行mainから仮統合に含まれたもの。依存の脆弱性検査はsuccess。新テスト追加の現在HEADについてGo/Healthの合格を未確認のままにし、他レーンのFormatting失敗を自分のRole Testの意味不一致と誤報しない。既存mainの整形修正は該当Ownerが対応し、本Draftでは無関係ファイルを巻き取らない。

**実装上の次手**：まず既存CLI/Studio [Draft #3381](https://github.com/hat47x/tei-platform/pull/3381)/[#3371](https://github.com/hat47x/tei-platform/pull/3371)の型付きInspector注入点を同一Contractへ整合させ、#951のexact Selected Provider→実Call siteをTraceする。Role/Rate値の一般化は選択済Interpreterを介した実受入が成立した後の比較とし、現在のmain #3410を過大一般化しない。OwnerとTargetを変更しない第二Resolver/Host/Meaning Writer/BOM Engineは作らない。今回のOntological/REA/SEI横断はO0設計・有限Fixtureだけであり、将来のO2/O3/O4を現P0の直列Hard Gateにしない。

---

<!-- tei-role-domain-source-row-triangle-20261108 -->
## 22. 2026-11-08：Role定義・行観測・原資料改訂の三つの時計を実Workspaceで分離

### 22.1 今回の実装Sliceと受入の位置

main[#3410](https://github.com/hat47x/tei-platform/pull/3410)の為替フォールバックは `Attribute.Role="currency-rate-fallback"` と行値で業務規則を選ぶ最初の具体的な実用例である。前§21ではDomain `ir.World` をGoで合成した既存ReferenceとRaw文書改訂のProduct API試験を区別していた。今回は既存[Draft #2860](https://github.com/hat47x/tei-platform/pull/2860)の `reference/dsl-language-plugin/self_description_workspace_boundary_test.go` に **`TestSelfDescriptionWorkspaceRoleFeedsExistingCurrencyFallback`** を追加。実`.tei`ファイル→実`workspace.Load`→同一LoadからSource Index→`currencyrate.ResolveFallback`→`FallbackRows`の有限接続をコードに固定した（追加元[commit 84e77bc4](https://github.com/hat47x/tei-platform/commit/84e77bc4857d948c49d2becc3651bc7d75c5f32b)、別Data値対照[commit a55f973a](https://github.com/hat47x/tei-platform/commit/a55f973acd7905ff83f6b11c297e45521c6eb848)）。**Go Test実行/CIはこのコード追加時点NOT VERIFIED**。本試験は`-workspace`を通したParsed Worldを業務専用Go処理へ渡すもので、実DB/Providerの行取得・汎用Language Pluginのexact選択・正式Role Required Shape/Owner受理ではない。

同じ実行で以下の非同値を識別する：(i) `.tei`にRoleあり＋2行`annual`→`annual`、(ii)同じRole Sourceで2行`none`→`none`、(iii)未知行値／同一Data内の規則混在→拒否、(iv)同じ行値でもSourceからRole注釈除去→`none`。さらにRoleがあるのにRows未取得(`nil`)の場合も現Domain APIは`none`となるという**観測値**を固定するが、Read Completenessなしにその出力を『実世界で代替規則が不要』というAccepted Meaningへ昇格しない。

### 22.2 三つのRevisionと資格の失効を混同しない

| 変更内容（固定対照） | 原Source/Index revision | Parsed World/Role meaning candidate | 実Rowset/Domain result | 独立して確認する資格 |
| --- | --- | --- | --- | --- |
| **Raw `.md` 文面A→Bのみ** (§21の実Test) | Raw Artifact Fingerprintは変化 | Semantic World/Referenceは同一 | 未観測・影響不明 | Context PacketのSource Index Pinはstale候補。意味計算の再利用候補と別 |
| **`.tei` のRole付与を外す** (§22の実Test) | Source Artifactは改版 | 同Data IDでもRole意味が異なる | 同じ行で`annual`→`none` | Domain規則の再計算が必要。Role解釈に必要なVersion/Ownerを再検査 |
| **Role Source固定・行値`annual`→`none`** (§22の実Test) | Source/Role定義は固定 | Parsed Worldは同一 | Domain resultが変化 | 実Read completeness・Provider/Scope/AsOfが無ければ現在の業務結論は未資格 |
| **選択Provider/Rule/Toolchain改版**（既存#1251/#2600の設計負例） | Sourceが同じ場合もある | Role Descriptorが同じ場合もある | 解釈/結果の同義は未保証 | selected→actual call、Conformance、Build/Owner Evidenceの再資格化が別途必要 |

Source Fingerprint一致だけでは現在のResult同値を保証しない。また**Semantic Worldが同一でもSource Indexが改版されたら、旧Context Packetを現在の出典証拠として使い回せない**。main統合[PR #3477](https://github.com/hat47x/tei-platform/pull/3477)が実CLI Context→ScenarioでWorld同一・SourceIndex変更（LF追記）の旧Packet拒否を検証済み。逆にRaw文書の文面変更だけで**依存していない全計算を必ず再実行する**必要もない。『意味上の再計算候補』と『現在のSource/Packet資格』を別々の依存判定として扱う。#2600が再生成、#1163がEvidence Packet、#3262がDesign Contextの既存正本。

### 22.3 Context Required拡張はmainで進行：申告の存在はFunction Invokeではない

本節執筆時の[main統合 #3482](https://github.com/hat47x/tei-platform/pull/3482)は、固定 `sales.order.submit` Capability/`order_entry` Application/Source・3 Rule・DB申告を既存**単一Context Consumer**に追加した。対象PR exact HEADの[専用CI #42462672188](https://github.com/hat47x/tei-platform/actions/runs/42462672188)およびmerge後mainの[push専用CI #42462861657](https://github.com/hat47x/tei-platform/actions/runs/42462861657)がcompleted/success：**13実read-only CLI Reply／42限定的なConsumer Controls**。同World/SourceIndexのContext Packet freshnessと6 Pinned Scenario＋既知T1-Aの局所検証を保持する。C1/NFR/外部H3/未知T1-Bは対象外であり、全Repository HealthやOwner受理と同義ではない。

最重要の非主張は、`Capability`/`Application`/`uses semantic sales`等が揃っても**Function Invocation Binding、Query/Provider actual Read、Host Grant/Effectが `not-observed`**ということ。`sales.order`の宣言閉包と今回の`fx.rate`専用Role試験は**異なるSubject/用途/Attempt**であり足し合わせて『一Function→Role Interpreter→Provider実行』の成功としない。Role専用の第二Context Readerを増設せず、#3262のRequiredSet・#951のactual Provider/ABI・#2586実Function Read・#2514独立Expectedにそれぞれ引き渡す。

### 22.4 収束させる最短受入、二重正本と過剰計画を排除

**S0（今回実装・CI判定待ち）**：一つの`fx.rate`実SourceのRoleあり/なしと、同じSourceの異なる行値を固定独立Expectedで判別する。これがGreenでも『Domain-specific `ResolveFallback`実行』まででSD-3汎用Interpreter合格ではない。部分/非開示Readゼロと`FallbackRows(nil)`の差は#2586/Rate Ownerで将来のRowset completeness入力を検討する。Rate APIの現在動作をここで黙って変更しない。

**S1（main基線を再利用）**：#3482の13実CLI・42限定Controlに同一用途の必要Role/Value/Operator Source Closureが加えられる場合だけ、Source/World/Context PacketのRevisionを比較する。新しいRole受入は元`fx.rate`とは別fixtureであり、旧 `sales.order`へのRole付与を勝手に行わない。

**S2（先行Draftとの接合）**：[CLI Service seam #3381](https://github.com/hat47x/tei-platform/pull/3381)と[Studio Host seam #3371](https://github.com/hat47x/tei-platform/pull/3371)の両DraftにあるInspector注入口を、既存#951のexact Provider selectionへ一Consumerずつ実配線する。B選択→A actual callをResult同値でも拒否、Plugin構造の説明だけで成功認定しない。Role Interpreterへの接続はread-only Inspectorのactual-providerが成立した後。

**後続**：`*.tei.md`の意味Source読取は#2621（[closed #3346](https://github.com/hat47x/tei-platform/issues/3346)は未読込が明示されるProduct挙動の限定合格、正式Parserではない）、REA/SHO由来EvidenceのCandidate採用は#3394/#267、SEI判断は[Ontology #3475](https://github.com/hat47x/tei-platform/issues/3475)のO0設計比較に留める。セルフビルドの物理L3とBuild Intent解釈/G4は#2831で別審査。現行Critical Path G0〜G4を変更せず、Raw資料の存在やRole文字列からRuntime権限・SEI Decision・DB更新を生成しない。

**追加独立反例（Scenario正本への提案・この節で実行しない）**：ESD-45 同Role Source・異Row値、ESD-46 同Row値・Role除去、ESD-47 Source-only改訂でWorld同一の旧Packet不正流用、ESD-48 Capability/Application全宣言有りでも実Invoke欠落、ESD-49 Rate規則Rows0件のcomplete/partial/非開示区別。新Runner/Registry/文法/Host、第二Evidence SSOTは作らない。

---

<!-- role-self-description-prelude-import-consumer-20261112 -->
## 23. 2026-11-12：標準型Preludeの自己記述と、Import/実Provider/Consumerの根拠連鎖を段階接合

**本節の位置**：#2620が意味Roleと自己記述の正本、#988が有限Language/Bootstrap、#4350/#4351〜4353が標準Facet/Mapping/表現型の段階実装、#3262が用途相対Required Context、#1251/#951がPlugin選択・実呼出、#2586が実Function Read、#2831が自己Build、#2514が独立Expectedを所有する。本節はその接合と停止条件の最小差分。既存G0〜G4、Core最小/Plugin-first、Go単一バイナリ、業務専門家可読なDSLを変更しない。新Type Registry/Role Resolver/Host/全体Gateを追加しない。

### 23.1 `std.*`の『意味があるのにSourceがない』を初回Bootstrap圧力にする

現main `internal/stdlib/semantic.go` の `SemanticNamespace()`は`std.binary`〜`std.time`の12 primitiveをGoで作るM0 in-process Preludeである。実CLIの観測では`model catalog`に`prelude:true`と`sourceStatus:not-indexed`が併存し、`inspect std.text`にはCanonical型があるがArtifact/Referenceがない（#2620のCLI実測）。これは意図的な現状であって、`sourceStatus:not-indexed`を『型が存在しない』とするのも、『Sourceが揃った』とするのも誤り。型名を`.tei.md`へ機械的に移しただけでは実Loader受理・Primitiveの意味・現Binaryの型実装を証明しない。

**有限Bootstrap候補**：K0=Parser/型識別の最小固定Seed・バイナリ中の標準Preludeを明記、K1=同じ12型を標準データ/選択済みLanguage ReaderでSourceとして記述できる候補、K2=既存Preludeと別途固定ExpectedによりID・型・NULL/欠損/数量精度・Source span/Revision/依存閉包を対照、K3=Sourceを正式に解釈した版のみStandard Library実体へ切替。K0をK1の自己申告だけで消さず、eagerな自己参照を拒否しdeferredな型参照とは区別。名称・型数・見かけのCanonical一致だけでK3に進めない。正式Package/Plugin分離方法は#988/#951の受入事項とし新方式を先決めしない。

**Source由来の二値化を避ける**：`builtin/prelude (compiled-in)`、`indexed/loaded (Source+Reader+Revision)`、`candidate (Raw/未受理)`、`unknown/unavailable`は観測上異なる。Preludeに架空のArtifact path/Source spanを付けない。Build Artifactのdigestはコード込みPreludeを固定する助けにはなるが、可読なDSL Source/Owner Accepted Meaningの代用品にはならない。

### 23.2 Imported ProviderのVersionはConsumer World/Indexとは別の根拠

main統合[#3477](https://github.com/hat47x/tei-platform/pull/3477)は同WorkspaceのWorld不変・Source Index改訂時に旧Context Packetを拒否する有限実試験。main統合[#3479](https://github.com/hat47x/tei-platform/pull/3479)の局所Go反例は、**Import先Providerの原文やManifestが変更されてもConsumer World/Indexが変わらない場合がある**ことを示す。従って用途Requiredの閉包が外部Providerに達する場合、Consumer Manifest/World/Indexだけでcompleteとしない。Provider Manifest Identity、実Source occurrence/元byte、Import binding、実Reader消費と同AttemptのSource/Scopeを別Claimとして要求する。

Provider Source/Manifestがunchangedでも、選択Language/Role Operator/Plugin Build/Host Grantが変われば実解釈・受入資格は失効し得る。一方、Required外のProviderの変更で無関係なFunction全体を過剰失効させない。Fingerprint同値はA→B→Aの履歴や同一原子Snapshotも保証しない。Provider Rawは観測できてもRoleが未解析なら`not-loaded/unsupported`、ScopeやSecretで開示不可なら内部不足理由を許可外Audienceへ漏らさない。独立Required Rの定義をCandidate自身の`required=[]`へ委ねない。

### 23.3 Shared Application APIと実Provider呼出を一つの試験で混ぜない

採用済み[ADR-0048](https://github.com/hat47x/tei-platform/blob/main/plan/adr/0048-shared-application-api-and-transport-adapters.md)の`catalog/inspect/trace/validate`は共通Application Operationが意味判定を所有し、CLI/MCP/Web/Studioは輸送・表現を分離する。main [#3403](https://github.com/hat47x/tei-platform/pull/3403)のMCP参照Adapterとmain [#3540](https://github.com/hat47x/tei-platform/pull/3540)の通常CLI/Studio Inspector呼出はそれぞれ有限実装。だが`ok:true`/同Canonical応答から、Input Schema/validate診断の完全同値、外部Tool Reply終端受領、Current Disclosure、正式Profile選択Provider Bの実Binary・正しいSemantic Sourceの消費を一括合格としない。

最新#1251のComposition監査ではHost側がID→Entry→Manifestを照合する局所接合がある一方、自己整合した偽Entryや同一Manifest・異Semantic Sourceは見逃し得る。これを新Resolver/Registryで隠さず、既存#951選択→実Artifact/Entry→**同じLoadの必要Source**→実Call→Receiver取得のWitnessで検証する。GUI/AI向け固定Selectionは`meaningSubjectId/occurrence/revision/scope/source reference/view/allowed operation`をPinし、画面上の一時的選択解除を対象変更と扱わない（#1124/#3262）。Source/Grant失効時は編集・実Operationを再確認する。

### 23.4 実Functionと自己Buildの優先順位は変えない

初回の製品縦断は#2586の`order_entry.recent_orders`で **Function→Query/SQL→選択済み実Provider→実Rowset→Mapper→Data Context→Consumer** を一Source/Scope/Attempt・手書きExpectedで測る。`sales.order.submit`の13実CLI/42 bounded Context Controlsは別Functionの局所実績であり、この実Read資格へ転記しない。UI/SEI/SHO/KON/Ontology/Twinや表現型全対応を前提とせず、標準型Prelude/Roleの検証はこのP0-Rと並行する独立レーンとする。

main [#3760](https://github.com/hat47x/tei-platform/pull/3760)では明示Build Catalog+digest+source-rootから`tei self-build` entryがin-process Planを導出し、参照Planとのfingerprint一致を記録した。しかし`qualified=false`/G4 UNQUALIFIEDが正である。後続のL2-b試験では実Disk Artifact byteの再ハッシュで虚偽申告は拒否できたが、Proxy背後のBuilder同一性、childが実際に使用したstate、Source trustまで確認できるとは限らない。Self-build ArtifactがRole意味や`std.*`のSource受理を自動承認しない。

### 23.5 追加の独立反例 ESD-50〜57（設計候補、今回NOT RUN）

| Case | 独立Expected・拒否条件 | Owner |
| --- | --- | --- |
| ESD-50 | `std.text`は`prelude:true/not-indexed`。存在自体は真、Source全件完備は未成立。ユーザーDataの`indexed`と分離 | #2620/#988 |
| ESD-51 | 同名`std.decimal`をRaw/未選択Sourceで再定義。名前一致でPreludeを上書きしない・循環Seed受理しない | #988/#2514 |
| ESD-52 | Standard Source版の型/単位を変えたがGo固定Preludeが同じ。差分を未解釈/不一致として診断し、IR一致だけでMeaning採用しない | #2620/#4351 |
| ESD-53 | Import Providerの原文A→B、Consumer World/Source Index不変。依存Requiredの現在Source充足はunknown/stale | #3479/#3262 |
| ESD-54 | Provider Manifestのみ変更、Consumer Revision不変。Provider側Manifest Revを別Pinし、無関係Providerは過剰失効しない | #3479/#2600 |
| ESD-55 | 選択Provider BのManifestは正しいが実Entry A、または同Manifest異Semantic Source。Result同値でも選択/Source Consumption未証明 | #951/#1251 |
| ESD-56 | CLI/MCPのCanonical同値、validateの意味診断/Tool受領に差。Operation成功と診断・配送資格を分ける | #3419/#3420/#3262 |
| ESD-57 | Role正しくParse、Rowset 0件/partial/非開示、またはGUI選択が旧Revision。結果/表示成功を完全Read・操作資格へ昇格させない | #2586/#1124/#2514 |

**最小Exit**：E0 Preludeの実CLI現状と固定12型を再現、K0/K1/K2の失効・衝突を手書きExpectedで評価（新Proto APIは不要）。E1 #3479外部Provider Source/Manifest版の差を用途Requiredへ結び、必要なProviderだけunknownに落とす。E2 #2586一Function実Readと#951正しいProvider Entry/Sourceを**同一Attempt**で照合。E3 ADR-0048共通APIのCLI/MCP受領結果を検証。全ケースが局所PASSしてもOwner Meaning/正式Provider S2-product/全Source原子性/盲検T1-B/外部H2/H3/実DB Commit/G4は別資格。既存#1119 G0〜G4と#1180/#2514 Scenario正本は不変。

---

<!-- tei-role-one-function-actual-use-and-observer-trust-20261112 -->
## 24. 2026-11-12：自己記述の合格を「同名の定義」から「一用途で実消費した証拠」へ進める

**今回の増分判断**：§23は標準Prelude、Imported Provider鮮度、共通APIの**候補と必要条件**を整理した。本節は、11/12の他レーンで確認された実Sourceと敵対的なBuild観測を使い、**Source／Meaning／Realizationの同値性が一致しない場合に、どこで止めるか**を一Functionの最短受入に固定する。新たなCore型・独自Host・第二Resolver・Reader・Test Runnerは作らない。実際の採否は#2620と関連Ownerに委ねる。

### 24.1 三種類の同値性を独立に判定する

| 同値性 | 一致に必要なもの | 一致しても不足するもの |
| --- | --- | --- |
| **名称・構造** | Workspace/Subject/Role/Query ID、型、宣言Shape、Version | Sourceの参照先、物理SQL、適用時点、業務意味 |
| **意味** | 独立RequiredとExpected、単位・NULL/欠損・粒度・関係・時間・Scope、Ownerが受理した適用範囲 | 実選択Provider、実DB Read、実Host権限 |
| **実消費・観測** | exact Source occurrence／Manifest／Dependency closure、選択Plugin/Provider/Artifact／実Entry／Invocation Attempt、実RowsetとConsumer受領 | 未受理のMeaning、現在Grant・最終Effect／Outcome |

これらのいずれか一つがUnknownなら**その列のみUnknown**とする。Source bytesが同じ、Semantic Worldが同じ、Build成果物のbytesが同じ、CLIとMCPの返却JSONが同じ、という観測はそれぞれ別Claimであり、横断の同一性は自動的に成立しない。存在を否定する場合、当該Universe/Scopeが**閉じている証拠**が必要。未ロード・未選択・権限不足・途中切断・欠けたRequiredの条件では「不存在」を返さない。

### 24.2 同名Queryの実際の食い違いを、自己記述Roleの最初の異種Domain試験とする

現mainでは二つのWorkspaceが**同じ** `order_entry.recent_orders` を別Sourceとして定義する。[main #4258](https://github.com/hat47x/tei-platform/pull/4258)/[#4344](https://github.com/hat47x/tei-platform/pull/4344)により、Reference側は `public.orders` / `:from` / 5列、X-TEA側は `sales."order"` / `:status` / 2列とSource-staticに区別される。Reference SQLが`:from`を要求するのにQuery宣言に `input from` がないことも、Runtime Input Bindingとしては未解決。同じQuery ID・結果ID・似た業務説明から **同一Selection／同一SQL／意味同等**とは言えない。

[旧Draft #4076](https://github.com/hat47x/tei-platform/pull/4076)はclosed/unmerged。#2586の11/12 current-main監査では旧Draftの `ExecuteBrowseQueryInEnvironment` と `internal/functioncontext` の該当製品パスを確認できず、旧Branchの実PG試験PASSを現在mainのProduct R0に加算できない。[Draft #4482](https://github.com/hat47x/tei-platform/pull/4482)／[Draft #4484](https://github.com/hat47x/tei-platform/pull/4484) は最初の未接続辺を一Functionで直す入場計画。自己記述側は、この既存P0-Rを置換せず、同一IDでも `Workspace Root → exact Query Source → SQL asset → declared Input → selected DB Alias/Instance → actual Rowset → Function Context → Consumer` を判別するRead-only契約だけを追加する。正例の全Rowset・0件・partial/NULL・実Provider B/A取り違えは#2586/#2514の独立Expectedが所有。

### 24.3 Inspectorの実装済み範囲と、証明していない実装同一性

main統合[#3381](https://github.com/hat47x/tei-platform/pull/3381)/[#3371](https://github.com/hat47x/tei-platform/pull/3371)/[#3540](https://github.com/hat47x/tei-platform/pull/3540)により、CLIとStudioへHost-owned read-only Inspectorの接合点は存在する。ただし現行の局所Go Call・Host Inventory・実関数Entry記録だけでは、**正式Profile/Contractが選んだ外部Providerの独立Build/Link、同一Load Source、現在Grant、二Consumer実製品資格**まで立証されていない。#1251の[main #4258](https://github.com/hat47x/tei-platform/pull/4258)関連試験で、B選択→B Entryという局所正例と、Inventoryの一貫した虚偽／同Manifest異Semantic Sourceという残留負例は別扱い。結果JSONやProvider IDが一致しても、実ConsumeされたSourceを再確認する。

Roleを第一級のDataとして表現できることは、Provider ConformanceやOwner Meaningを**自己承認することではない**。`std.*`固定PreludeをSourceへ移すK0〜K3も同様に、現Go実装の12型と可読な候補定義の型名一致をIndependent Expectedにしない。必要な場合は異型/NULL/精度・依存循環の負例を挟み、既存#988 Bootstrap/Language Selectionと#4350 Facet・Mapping工程を使用する。

### 24.4 『選ばれた対象』と『実際に使った状態』を検査の主語にする

Studio/AI対話では、ユーザーが固定した `meaningSubjectId / occurrence / source reference / revision / scope / selected view / allowed operation` を**一つの作業Contextとして保持**する。図面切替、Canvas再配置、別Sourceに同名Subjectがある、後から届いたReply、別Provider版への解決変更だけでは、AIの編集対象を無音切替しない。Source/Revision/Policyが失効したら対象の再束縛・Previewと独立再Readを要求する。UI表示上のSource pathや隠しRoleの存在を開示権限の代わりにしない。Ownerは#3262/#1124/#2516/#267。

この原則はBuildにも適用する。[Issue #4486](https://github.com/hat47x/tei-platform/issues/4486)の11/12実測では、self-build childが渡されたstate Pathを**申告だけ正しく書き戻し実際には共有**していても、現行申告比較は `l2b.claimed=true` に到達し得る。空ディレクトリを作るだけで事後確認もすり抜ける。一方、Linux user/mount namespaceで書込を境界制約した限定実験では負例を停止できた。ただし実験コードは未コミット、他OS/本番Entrypoint/Source Closure/G4は未検証。**自己申告・後検査・Host強制**を Evidence basis 別に表示し、同じ`claimed`を独立観測と呼ばない。OS境界をRole自己解釈や一Function P0の新Hard Gateにせず、#2831/#4486に委譲する。

### 24.5 一軸の独立反例 ESD-58〜65（#1180/#2514に委譲・NOT RUN）

| ID | 独立に変える要因 | 必要なExpected／Owner |
| --- | --- | --- |
| ESD-58 | 同じQuery ID、別Workspaceの `public.orders` と `sales."order"` | 同名の宣言は別Source/SQL/Parameter・別Expected。Source-static対照を#2586へ引渡し |
| ESD-59 | Reference SQLの`:from`だけが必須、QueryにInput宣言なし | Sourceとして読めてもRuntime Input Closureは未成立。暗黙Bindを拒否。#2586/#4359 |
| ESD-60 | SourceもResultも同型だが、Selected=B/実Entry=A | 実Profile→Artifact/Entry/Source/Invocationを比較し、値一致でもFAIL。#1251/#951 |
| ESD-61 | InspectorのHost Inventoryは一貫するが同Manifest・異Semantic Source | Hostの自己報告ではSource実消費を証明できない。独立Source witnessを要求。#1251/#3479 |
| ESD-62 | 同名・同位置の別SubjectへCanvas遷移後、旧AI Replyが届く | PinされたIdentity/Revision/Occurrenceが一致しない編集Intentは再束縛／拒否。#3262/#1124 |
| ESD-63 | Requirementの対象集合がpartialで未読込の唯一Ruleだけ不足 | `required=[]`・0件・正常JSONを全件不在にしない。独立Required／Scopeを明示。#3262/#2514 |
| ESD-64 | self-build childが二回の共有stateを別Pathと自己申告し成果物は一致 | 申告ベースの成功とHost強制の隔離を分け、G4に昇格しない。#4486/#2831 |
| ESD-65 | 同じ12 Prelude型名・同じCanonical投影だがNULL/Precision/Role依存の意味差 | 文字列・構造同値を受理済みMeaningとしない。K0〜K3独立Expectedで段階停止。#988/#2620 |

### 24.6 最短の実行順と終了条件

**E0（自己記述側）**：現main `std.*` Preludeの固定12型とSourceなし状態を実CLIで取得する既存§23のExitを再利用し、Ownerが受け入れる意味Expectedを列挙。新Parserへの移設は最初のPoCでは求めない。**E1（P0-R、横断最優先）**：#2586が `recent_orders` のRoot/SQL/Parameter差をSource-staticで固定し、1件の実PG Provider Read→Rowset→Function Context→通常CLIへ一Attemptで到達できる最初の不足辺を修正。**E2（S2-product）**：#1251/#951が正式Provider Selection・実Artifact/同一Load Source・通常CLI/Studio Call-site一致を反証可能にする。**E3（Consumer/Build）**：ADR-0048 CLI/MCPのMeaning診断/完全受領と、#2831のBuilder/State観測基盤を個別に確認し、同一Attemptの十分なWitnessのみ#1163へ渡す。

**停止条件**：前段の局所PASSを相互に足し合わせて全Function/全Required/Owner受理/G4とは呼ばない。実Function Read、OS強制隔離、全Prelude Source化、未知Rule T1-B、正式Meaning/Authorityを、この文書追補の時点で完了扱いしない。UI固定Selectionと共通APIは実Provider未結線の代替ではない。過去のPR・Issueの実測と、今回のESD-58〜65の未実行提案を区別する。

## 24. 2026-11-13 横断統合：自己記述の製品価値・適格性・第二の意味正本を作らない実証順

本節は、#2620 の既存SDX/ESD、#4536 の最小Role実装、#4359 のDSL表層比較、#4350 の標準データ様式、#1124 の統合Modeler、#2514 の独立検証基準、#1251 のPlugin実Provider、#2831 のTEI全体セルフビルドを**一つの製品像と実装順へ照合する追補**である。上記のIssueの正本・受入権限を移さない。本節の追加は設計であり、新Product E2E、正式Role Definition/Interpreter、Owner意味受理は行っていない。

### 24.1 到達像と、同じ「自己」を混同しないこと

TEIの自己記述は「開発者がTEIの言語・型・Role・Operator・Generatorの意味と依存関係を標準構造で読め、変更候補を検証・再生成できること」を最優先価値とする。利用者のためには、簡潔な業務記述・三視点の相互参照・逆引き・影響分析・保存後再検査につながることが重要である。Go ASTや現行Semanticの制約は実現性・互換性を調べる対象であって、目指す仕様そのものの上限ではない。

| 到達段階 | 何ができれば成立するか | それだけでは成立しないもの |
| --- | --- | --- |
| D0 定義を読める | Role/Function/Test/Generatorなどの記述を通常データとして読め、Source occurrenceと安定Subjectを追跡できる | 意味適合・実行資格 |
| D1 意味を解釈できる | 明示選択したInterpreter/OperatorとRequired Shapeで型付き候補・診断を得る | 別Targetの動作同値・Owner意味受理 |
| D2 表現を往復できる | 表・式・図・DSLなどから必要なIdentity/Relation/NULL/grain等を損失表示付きで投影・必要なら逆写像する | 自動Writable・意図しないSource書換え |
| D3 安全に改版できる | 固定された旧意味・Source/版と候補新意味を独立Expected・差分・必要再資格化で比較できる | 変更の自動承認・現在Host Grant |
| D4 自分自身を構築できる | #2831のTEI Build Intent→実Builder→実Artifact→Stage2再入を同一実際の経路で観測できる | 定義自己解釈(D1)の証拠からセルフビルド合格を推論すること |

D0〜D4は機能の大まかな到達像であり、すべてを同時に要求する共通Gateではない。Product用途ごとに必要な段階と観測を明示し、最初のRead-only実証をGUIやセルフビルドの完成待ちにしない。

### 24.2 最小Bootstrapと自己記述可能領域の境界

**固定の最小根**は既存Workspace/Sourceの読取り、基本値・Record/Sequence/Refの構造識別、版と実装の既存選択、必須入力の検査を行う。標準データで記述される領域は「型とFacet」「Role Required Shapeと適用条件」「Operator/Plugin契約」「Function/Rule/Test/Projection/Build定義」。これらは既存の意味OwnerやResolver/Builderへ明示bindingして初めて意味候補となる。記述の自己申告から新しい実行能力を生み出さない。

「Roleを標準Recordで記述できること」と「そのRecordを実Role契約として評価できること」は異なる。契約が存在しない箇所は unsupported と記録し、その不足を満たす最小拡張を #988/#951/#2620 へ渡す。万能なMeta Interpreter、第二Role Registry、別のSource Writer、新Hostを前提にしない。

自己参照のGraph/Refは遅延参照として残せるが、解釈を実行するのに未解釈の自分自身を必要とする eager閉路は拒否する。改版候補Bは**現在資格を持つ旧Interpreter A**で隔離して検査し、Source/Contract/Implementationのexact Pin、独立Expected、Ownerの通常開発相当のレビューを経たうえで切り替える。A→B→Aとsource byte一致だけで過去の受理・Current Grantを復活させない。

### 24.3 意味と表現の境界：同一Shapeでも同じ意味とは限らない

標準構造（Value/Record/Sequence/Relation/Graph/Ref/Expression）と、その構造へ適用する意味Role、型/Facet、Operator、表示表現は別の関心事とする。「同じRole」という語でも、Semantic Role、業務Actor/手続き上の担当、実装Pluginの選択、Runtime Principal/Grantは相互に変換しない。

三要素分析法のデータモデル・機能モデル・業務モデルは原典の用語・図法・相互参照を尊重する。同じGraph等で格納できても、三種のRoleを並べるだけで原典再現と呼ばない。正本の意味IDと、Source occurrence、図の表示ID、Relationのoccurrence、CRUDセル、時間条件、Identityを区別する。三視点の逆引き・参照数・未使用項目は同じ依存グラフの用途別投影とし、専用Editor正本を複製しない。

Projection PとClaim Qについて、異なる原状態A/Bが P(A)=P(B) だが Q(A)≠Q(B) となる場合、PだけではQを判断できない。Graphの多重辺、SQL由来の重複、NULL/未取得/非開示/完全0件、部分取得の否定依存、数量の単位・丸め位相、履歴時点などを**当該Claimに必要な範囲で**損失として明示する。表示が等しいことからMeaning/編集/実行の適格性を推定しない。#2495/#2497/#2500/#2544のOwnerで扱う。

### 24.4 AI・Studio・OKFとの接合

Studio/CLI/外部AI Harnessは、カーソル上の一時選択とは別に、**固定Subject（Workspace/Meaning ID/Source occurrence/Revision/用途）**を明示的に保持する。Source改版・A→B→A・遅延Reply・Current Disclosure変更時に、選択意図は維持しても現在の適格性は再評価する。図の描画edge IDを意味Relationとして自動採用しない。画面上のPreviewやAI提案からSourceへ反映する場合は、既存Typed Operation・Preview/Diff・Conditional Save・保存後独立Readを再利用する。AI Harnessは等価なAdapter候補であり、特定製品をTEIの意味正本にしない。

OKF等の文書管理、SHO文書、Git/NAS/S3等の外部Evidence保管は出典の追跡とレビューを支えるが、Readerが解釈できた事実からMeaning受理・正しさ・実行資格を保証しない。AI生成による誤った設計の混入を検出しやすくすることを重視し、承認単位はファイルまたは意味のある要素・Role単位、人的判断は通常開発相当とする。AI生成Test/Expectedの自己追認は#2514の独立期待値で防ぐ。

### 24.5 Claim相対の最小観測票（第二Schema/証拠ストアではない）

| 列群 | 最初に収集する実際の情報 | 不明のときの扱い |
| --- | --- | --- |
| 対象・出典 | Workspace / Subject identity / Source occurrence・span・raw digest・Revision・Manifest raw | 対象を仮の同名Subjectへ付け替えない |
| Requiredと実読 | 外部根拠付きRequired Source、Declared Source、Loader実読、実Parser/Interpreter/ConsumerのConsumed | 自己申告required=[]を完全性の根拠にしない。未読込はunknown |
| 解釈 | Source表層、Role use-site、Shape、Semantic/Facet、Language/Role/Operator実選択・推移pin、型付きCandidate/診断 | Role文字列/Type ID一致だけで汎用解釈や意味同値を宣言しない |
| 利用条件 | Target/Artifact/実Builder・実Provider/実Consumer、現在Scope/Grant/Disclosure、Effects/Receipt | read-only/preview、Build success、過去の受理を実行許可にしない |
| 検証 | 独立Expected revision、既知Mutant、Actual、負例、Coverage分母、Claim上限、同一Attempt識別 | skippedをPASSにしない。別Attempt・別Subjectの緑を加算しない |

内部の照合は用途ごとに Required(C) / Observed(C) / Undischarged(C) を分け、Claimに必要なSource/実装/Consumerのどこが最初に未証明かを特定する。Source/World/Artifactの指紋が同じでもManifest必須Root、外部原文、実Provider消費、現在権限が同じとは限らない。観測不足なら unknown、契約欠落なら unsupported、反証に成功した場合は FAIL/insufficient を独立に記録する。

### 24.6 実装計画：Roleの局所成功から汎用化へ進む条件

**P0a（#4536：実Go Fit/Gap）**：mainの既存fx.rate、Role重複拒否、Source Index、既存Language Plugin Selection/Workspace Loaderから一つのSubjectの読取経路を再現し、上の観測票を記載。既存テストを再利用し、全Managed Sourceを読んだと推測しない。現行Goの限界は理想仕様の否定ではなく最小Gapとして扱う。

**P0b（#4536：独立Expected）**：Role有無と同Role異行値の対照に、必須Source未読込、同Role/型でも異なるNULL・partial・完全0件の一因子反例を加える。ただし現行Rate APIがそれらを区別できない場合は黙って既定値を修正せず未対応と記録。実Source/同Revision/同Attemptの範囲を固定し、#1180/#2514の既存Scenario/Expectedを使用。

**P0c（#4536：汎用化の最低条件）**：標準Record/RefのRole Descriptorを、専用データ項目名をハードコードせず**既存の解釈/選択契約へ明示bindingできるか**を調査。単一ドメイン専用関数の成功を汎用Interpreter成功にしない。必要なRequired Shapeやimplementation pinが欠ける場合は、不足フィールドと実消費点を示して#988/#951/#2620へ返す。

**P1（異質な第二Subject）**：fx.rateだけに最適化された構造を避けるため、既存Validation（例：sales.order_line.quantity_positive）等、意味・型・必要Sourceの異なる**一つのSubject**に同じ解釈手順を適用する。元のRoleと無関係なSubjectを同一Attemptと称しない。#4359の新rule糖衣はそのParser/anchor/既存Validationへの変換が独立に成立した後で比較し、旧構文を無断移行しない。

**P2（異種Consumerの限定往復）**：同じ受理済みMeaning/RevisionをCLI JSONとStudio/SHOの二種の表現へ投影し、元Source位置・参照・必要なIdentity・診断・Claim相対の情報損失を確認。編集可能性とHost実行権限は別の検証とする。Product Inspector/実Providerは#1251、実DB Readは#2586、Modelerは#1124、全体セルフビルドは#2831がOwner。

**性能の検収**：P0の既存Read-only baselineと比べて、余分なSource scan、再Lex、未選択Pluginのload、依存全走査、増分再検証範囲、CLI応答時間・メモリを計測する。最初から数値目標を仮定しない。Source位置/影響追跡に必要な情報を減らして高速化しない。IDE/Studioに新たな解決エンジンを持たせず、既存Go Application ServiceとCLIを共用する。

**完了の停止線**：#4536の実Go接合は局所P0の完了、#4359は表層と意味変換、#1251/#2586は実Provider/Read、#2831は実TEI再入をそれぞれ独立審査する。旧#1119 G0〜G4に新しい全件必須Gateを追加しない。今回のESD/SD-S0の拡張Caseの新規実装・実行、Product Role Descriptor Interpreter、Studio/SHO、Current Grant、実Target/セルフビルド資格は **NOT RUN / NOT PROVEN**。
## 25. 2026-11-13 横断深化：自己記述と生成AIによる生成器生成を接続する

本節は§24のD0〜D4を置き換えず、標準データに記述した意味から**生成器を選択・合成・必要なら生成AIで拡張する**際の最小契約を補う。実装責務は [#4544](https://github.com/hat47x/tei-platform/issues/4544)（G1/G3）、[#1063](https://github.com/hat47x/tei-platform/issues/1063)（生成時DSL）、[#2016](https://github.com/hat47x/tei-platform/issues/2016)（既存生成器選抜Reference）、[#2595](https://github.com/hat47x/tei-platform/issues/2595)（検査／実消費Source）、[#951](https://github.com/hat47x/tei-platform/issues/951)（Plugin実選択）、[#2514](https://github.com/hat47x/tei-platform/issues/2514)（独立検証）に維持する。§24のRole自己解釈 #4536 と平行に進め、双方の完了を互いのP0のHard Dependencyにしない。

### 25.1 既存実装を先に使い、未接続の意味だけを検証する

2026-11-13時点のmain `tools/reference-generator-selection/README.md`で確認できる範囲は、受理済み`line-amount`契約／固定fixture、複数Generator candidateの比較、Go/Python/JavaScript/Java/WASM/WASI候補のテンプレート生成、外部AI候補のSource/Prompt/Context記録、Registry/失効、宣言Sourceを検査後に一時snapshotへ渡す実装である。これらを再び新規Generator Engineとして設計しない。**宣言Sourceのsnapshot読取は、Buildに含まれる全file・import/require・toolchain・network等の必要閉包や実OS権限を証明しない**。#2595/#1370へ実行帰属を渡す。

生成器生成の製品価値は、生成AIが毎回すべての実装を作り直すことではない。標準／ドメイン／案件別Pluginの既存部品を第一候補とし、**再利用→TEI-native Transform合成→不足部の固有Plugin→通常の独自コード**の順に比較する。これは唯一の適格な方式を固定する優先順位ではなく、費用・柔軟性・Target制約・意味の保持で候補を比較する順序である。ローコード採用と通常のコーディングを排他的にしない。

### 25.2 四つの正しさは別のClaim

| 項目 | 固定するもの | それだけでは証明できないこと |
| --- | --- | --- |
| 意味契約 | Accepted Subject/Role/Type/Facet/Operation、NULL/未取得、Precision/Unit、Effect/Scopeと独立根拠 | 実Generatorの適合・Target利用資格 |
| Generation Intent | Target Profile、既存Operator/Generatorの選択、必要な合成順序、解消できないGap | 選んだ実装がその通り実行されたこと |
| Generator Candidate | Template／手書き／AI生成の由来、実Source/依存/Implementation exact Pinと契約 | Generated Artifact全入力・挙動の意味同値 |
| Generated Artifact/Consumer | 実Builderが消費したSource/Toolchain、Build Artifact、実Consumer Read・Invoke/Effect | 入力契約全体の独立正しさ・現在の認可 |

**Generator DefinitionやRole Descriptorを標準Record/Relation/Refで表現できる範囲**を最初に調べる。正式な新Core型・公開Grammarを必要と断定しない。Descriptorが申告する`pure`/`safe`/`required=[]`、AIの説明文、`build ok`は実挙動と必要Source閉包の証拠にならない。明示Pinと既存Provider/Build/Hostの実観測を用いる。

### 25.3 実行順：G1 → G3 → G2

1. **G1：生成規約（最初の縦断）**。一つの受理済み`line-amount`契約とTarget Profileに対して、標準Generatorで足りる場合、TEI-native Transform合成で足りる場合、固有Plugin/通常コードが必要な場合を分類する。分類は候補の提案であり、適合・権限の確定ではない。生成AIは不明なNULL・丸め・履歴・単位を推測して埋めない。
2. **G3：意味的Conformance（G1の直後）**。既存#2016の固定Fixtureと#2514の独立Expectedを使う。正常入力、0/missing/null/未取得、丸め位相・境界値、集合の重複・順序・粒度、Targetが表現できない契約を区別する。対象契約に存在しない状態を架空に受理させず、`unsupported`／`unknown`と表現可能範囲を報告する。結果一致だけではテストの判別力を示せないため、NULL→0やhalf-even→half-upなど既知Mutantを落とす。
3. **G2：Generator/Plugin合成（必要性判明後）**。二つのTransform/Operatorの結合について、入力出力型、`A→B`と`B→A`の順序、部分失敗、実選択されたProviderと実Call、Effect/Target制約、同名同版の実装差を対照する。合成可能であることから交換可能・副作用なし・すべてのTargetで同値という結論を導かない。汎用の合成代数や新Selectorを先行開発しない。

### 25.4 独立反証と実装境界

最小ケースは #4544 の GG-01〜10を参照。**第一受入の範囲はGG-01/02/03/06**と、現行Meaning/Target契約が持たない情報のFit/Gapに限定する。GG-04/05/07/08/09/10は既存Ownerの後続試験へ渡し、全件を最初の生成器PoCの合格要件にしない。

特に次の二つの失敗を重視する。

- **同じテストを生成器と生成AIが共通の誤理解から作る**：FixtureやExpectedを候補自身に生成・修正させて合格を評価しない。正負例と独立Expected、既知Mutantの判別力を#1180/#2514から固定する。過剰な大量の生成テストより、異なる誤りを発見できる少数の検査を優先する。
- **自動生成と手書きコードの境界を壊す**：生成対象file・拡張hook/Plugin・人が保守するSourceを明示してDiffと所有範囲を確認する。候補Sourceの再生成は既存のAccepted Meaningや人が編集したコードを無条件に書き換えない。再生成時の衝突はPreview/停止にし、Source正本と派生Artifactを分離する。

### 25.5 開発体制、成果物と停止線

高度なデータ／業務モデリングは開発者が主導し、必要に応じてドメイン専門家と協業する。基盤担当者は標準PluginとGenerator契約を整備し、生成AIは標準部品の選択・接続、差分提案、検証Caseの増補、狭い固有実装を支援する。**人の意味受理は通常開発相当**とし、毎回別の形式的な承認機構を追加しない。Source文書はOKF/SHO等の出典・変更追跡で支援できるが、文書を読めた事実をMeaning Acceptanceへ昇格させない。

具体的な引渡しは、#4544（G1/G3候補選抜）、#2595（実Build input closure）、#1121（Target-neutral Lowering）、#943/#1370（Artifact/実行同一性）、#2600（増分再資格化）、#2831（TEI全体セルフビルド）。最初の実証はCLI/headlessを先行し、Studio/SHO/Web/EKIなどの完成を必須にしない。TEIの通常Go単一バイナリ配布と、必要に応じた外部Java/.NET/WASM Targetの方針を維持する。

**Evidence：本§25は設計書への追補のみ。** 現行mainの参照生成器READMEと#2016/#2595/#1063等を静的に照合した。GG-01〜10の新規Go/Target/AI候補試験、Descriptor→Generatorの製品縦断、再生成の実Artifact、正式Owner意味受理は **NOT RUN / NOT PROVEN**。既存#1119のG0〜G4を変更しない。

## 26. 2026-11-13 製品縦断への収束：自己記述・生成器・Function起動・セルフビルドを結ぶ

§24のD0〜D4、§25のG1→G3→G2は、**成立を区別するための段階**であり、それぞれに別の製品エンジンを設ける意味ではない。Studio・Function起動・データ様式・AI Harness・Self-Buildの議論を踏まえると、最上位の製品目標は**TEI Studio Desktopを構築し、その実成果物をTEI自身の定義・実行経路で再構築できること**である。実Functionの起動は製品機能を先に検証する独立レーンであり、Desktopセルフビルドそのものではない。GUIが完成するまで製品CLI/共通APIの実証を止めない。

本節は既存の[#4495](https://github.com/hat47x/tei-platform/issues/4495)（Function→Entry→実Invoke）、[#4536](https://github.com/hat47x/tei-platform/issues/4536)（Role読取）、[#4544](https://github.com/hat47x/tei-platform/issues/4544)（Generator構成・Conformance）、[#2831](https://github.com/hat47x/tei-platform/issues/2831)（全体Self-Build）を**別Ownerのまま接続**する。新Coordinator、第二Resolver/Registry/Host、新しいG0〜G4 Gateは作らない。

### 26.1 実験対象は異なる。同名・同値を同一契約とみなさない

| 対象 | 既存の成立範囲 | まだ主張できないこと |
| --- | --- | --- |
| fx.rate（#4536） | 実WorkspaceのRole表層、Source Index、ドメイン専用Fallback解釈 | 汎用Role InterpreterやGeneratorへの接続 |
| line-amount（#2016/#4544） | 固定Contract・Fixture、多言語Generator候補と選抜Reference | 製品Function Entryと同一Meaning/版であること |
| #4495 pure Function（例：数量2×単価300＝600） | 共通APIと製品CLI二入口からの実Provider Invokeを目指す最小計画 | 同じ結果のline-amountを意味同一と判定すること、self-build |

**最初の製品結合対象は#4495のAccepted Function/Entry一件**とする。#4544のGenerator CandidateをそのFunctionの同じMeaning/Contractに束縛できるかは、Identity/入力・出力型/NULL・丸め/Target Profile/Source revisionを比較してから決める。異なる参照Fixtureの成功を同一Attemptの合格に加算しない。束縛不能なら明示unsupported/Gapで止め、Generatorを恣意的に作り替えない。

### 26.2 最短の実証順と並走の境界

| 順序・Owner | 最小検証と成立した場合の上限 |
| --- | --- |
| **P0-X #4495（Function実行レーンの最優先）** | pure/read-only Function一件を同じEntryから直接Typed Application APIと実tei CLIで起動。Source/Meaning/Entry/selected Provider/loaded implementation/actual Invoke/Resultを一改訂で追跡。結果一致でもB選択A実行は拒否。Product Function起動の局所資格まで |
| **P0-S #4536（並行）** | fx.rateの独立Required Sourceと実Reader/Role解釈を接合。汎用GeneratorやGUIを待たずにGapを特定 |
| **P0-G #4544（並行）** | 既存line-amount Contractで標準Generator選択・意味的Conformance・既知Mutantを検査。参照Generator合格をP0-Xに足さない |
| **P1-J #4495×#4544** | 同じAccepted Function/ContractをInputにできる場合のみ、Generator構成→生成したEntry/Provider→製品CLI実Invokeを一Attemptで比較。Contract Fit不成立ならjoinも不成立 |
| **P1-B #2831（並行）** | TEI Build Intent→実Builder入力→実Artifact、さらにStage1実プロセス自身によるStage2 Build呼出しを分離実証。二回Go buildしただけでは再入成功にならない |
| **P2-UI #1124/#3422** | 同一Subjectの固定選択をStudio/図表へ投影し、CLI・Typed APIと出典/失効/結果を比較。GUI完成はP0-Xの必須条件ではない |

#4198の型付きLifecycle Graphは不変Obligation＋可変Hookの候補だが、Graph Compiler完成を初回pure Function起動の前提にしない。最初は既存APIで型/選択/実Invoke/現在資格/Resultを検査する。業務Effect・DB更新の実証は#1129/#1174等へ委譲し、合成pure成功を更新権限へ拡大しない。TEI Studioは一つの意味正本と図表/DSL/SQL/テストから実システムにつながることを優先する。

### 26.3 既存Scenario正本へ渡す独立反例（仮ID／未実装）

| ID | 一因子変更 | 期待する停止線 |
| --- | --- | --- |
| SJ-01 | Product FunctionとGenerator候補の出力値を同じに保ち、Meaning/NULL/丸め/Contract revisionだけ変更 | 同一契約としてjoinせず、unsupported/不一致を表示 |
| SJ-02 | Selected Generator/Provider B、実Loaded/Invoked A（結果は同値） | 実Identity不一致でFAIL |
| SJ-03 | 自称Required空、しかしManifest rootまたは実Consumed依存が欠落 | 完全性はunknown、空の検査成功としない |
| SJ-04 | Meaning不変でGeneratorだけ変更／未選択Pluginだけ変更／レイアウトだけ変更 | 必要な部分のみ再資格化。旧Artifactの不当再利用と全域無駄ビルドの両方を検出 |
| SJ-05 | Stage1/Stage2 digestは同じだが、外部Launcherが二度Build | Stage1自身の実Process／Stage2実Invokeが無ければSelf-Build L3不成立 |
| SJ-06 | Studio/AIが固定した対象のWorkspace/Source/Grant改版後に旧Replyが到着 | 旧対象への誤再束縛・旧Grantの現在利用を拒否 |
| SJ-07 | 同一表示Graph/CRUDに異なるRelation多重度・Source occurrenceが潜む | 投影の一致から元Meaning/逆編集/実行資格を推論しない |

SJ-01/02はP1-Jで優先、SJ-03/04は#2600/#2595、SJ-05は#2831、SJ-06/07は#1124/#2497/#2516へ引き渡す。独立Expectedの正本は#1180/#2514に置き、実装候補自身や生成AIによる正解の自己作成を避ける。

### 26.4 必要な証拠はClaim相対の最小列でつなぐ

**Source/Meaning**＝Workspace/Subject/Source occurrence・raw byte/revision、Manifest/独立Required集合、Role/Operator/Facet、Accepted Meaning・Contract revision。

**Composition/Build/Runtime**＝Target、Selected Generator/Provider/Pluginとactual bytes、build-onlyとruntime dependency、実Builder消費入力、Artifact/Process image、Entry/Operation/Attempt/実Invoke。

**独立検証/Consumer**＝独立Expected・Mutant・Actual Result/Failure、現在Host Grant、開示に適格なConsumer、Claim上限、未確認/未対応/未実施。CLIとAPIは外側のJSON bytesではなく、型付きOutcomeとFailure/出典の意味を比較する。

**性能・失効**＝Role/Generator/Plugin改版から実際に再解析・再生成した範囲、所要時間・メモリ。非選択Pluginやlayout-only変更によって無関係な意味を無効化せず、必要なSource/Build/Host改版は見落とさない。

これは既存Source Index/Scenario/Receiptの**照合票**であり、新しい公開Schema・Proof Storeではない。欠けた入力を既定値補完せずunknown/unsupported/not-run/failedで区別する。ドメイン専門家による業務意味の確認は通常開発相当とし、生成AIの誤解を独立Expected・出典管理（SHO/OKF等）・レビューで検出する。

### 26.5 今回の状態

#4495/#4536/#4544/#2831と既存設計を静的に照合した設計追補のみ。SJ-01〜07の新Go/CLI/Studio/Builder実行、同じMeaningのRole→Generator→Function→製品Invoke結合、TEI Stage1実プロセスからのStage2再入、Owner意味受理は **NOT RUN / NOT PROVEN**。既存#1119のG0〜G4は変更しない。
## 27. 2026-11-13 Desktop自己構築を最優先にする実装計画と最小自己記述

### 27.1 製品の目的と、各レーンの優先度を補正する

**製品全体の第一目標は、TEI Studio Desktopの実構築と、TEI自身によるDesktop再構築である。** §26のFunction起動 #4495 は、稼働システムとの接合を確かめるFunctionレーン内の先行実証である。Role自己解釈 #4536、Generator選抜 #4544、DesktopのWails利用 #1824、全体Self-Build #2831を一つの新しい完了Gateにはせず、既存実装を接続しながら並行して進める。X-TEA三要素/Modeler/Data ScriptのDesktop Plugin移管は第二の製品柱だが、最初のSelf-BuildのHard Dependencyにはしない。

2026-11-13のmainでは cmd/tei-studio/go.mod は独立Go module（go 1.26.11、Wails v3.0.0-beta.29、root TEIへのreplace）。cmd/tei-studio/main.go の StudioBridge は既存 studiohost.ReadOnly のList/Catalog/Validate/Inspect等へ委譲する。**BridgeやrootのGoテストの存在を、実Desktopバイナリ、WebView、モデル駆動生成の合格と読み替えない。** 実OS向けTarget、選択済みnested moduleのgo.mod/go.sum、Wails/Node/Go依存と実成果物を別に確認する（#1251/#1824）。

### 27.2 自己記述・生成・実Desktopの必要閉包を分ける

| 閉包 | 必要な情報と確認 | 成立しない主張 |
| --- | --- | --- |
| 定義 | 実WorkspaceのSource raw/occurrence、独立Required Root、Meaning/Role/Operator/Generator Contract、Language/Implementation pin | データとして読めた＝受理済みMeaning・全Required完備、ではない |
| Build | 実Builderが消費したSourceと生成file、nested module・Toolchain、外部Seed、Stage1実image、Stage2実call、Artifact digest | Build成功・go.sumの存在だけで全依存や再入を証明しない |
| Consumer | Desktop/Wailsの実Process・WebView、共通API/Provider・Result・Current Grant、OS/Target依存 | CLIやReferenceのPASSは実Desktop製品完成ではない |

Build Graph外の未宣言状態が**存在しない**という主張は、事後列挙やchild自己申告で証明できない。#4486の実測に従い、観測境界Wを限定し、必要な資源についてOS側の強制と独立した観測を組み合わせる。Linuxの隔離結果をWindows Desktopの完全保証へ転用しない。強制できない環境では当該完全性をunknown/unperformedとする。現行tei self-build outerは実Childの参照入口であって、qualified=false等の未受入境界を消さない。

### 27.3 Desktop構築の最短4段階

| 段階・Owner | 最小実装・受入 | 成立Claimの上限 |
| --- | --- | --- |
| DS0 現行Desktop Seed（#1824） | 実Target OSでWails AppをBuild・起動し、Process/WebViewとCatalog/Inspectの実一往復を確認。Nested moduleを含む | 通常Desktopが動作した。TEIからの生成を意味しない |
| DS1 生成部品の一件接合（#1824/#4544） | 同じMeaning/Revisionのread-only View/Typed Operation一件を既存Generator/Transformから生成し、実Wails asset/Bridgeへ組み込む。生成物と人が所有するSourceを区別 | 一つのTEI駆動部品が実Desktopへ届く。Desktop全体生成ではない |
| DS2 TEI Build Intent（#2831/#943） | TEI標準Build定義から既存Builderに実入力を渡し、Studio nested Go依存・Toolchain・Target・生成物digestを束縛 | 範囲付きL2。TEI生成image自身による再入は未証明 |
| DS3 Stage1自身の再入（#2831） | Stage1で生成したTEIの実Process image/argvがStage2 Build Intentを解決し実Builderを呼び、Stage2 Desktop Artifactに到達 | 実験範囲のL3。外部Launcherによる二度Buildは不可 |

DS0とDS2は早期に並行し、DS1では最小のread-only部品だけを選ぶ。DS3で不足するのがTEIの実入口なら、既存Build AdapterやTyped Operation/CLIに薄く接続する。新しいHost、万能Meta Interpreter、全面DSL移行、新Build Engine/Source Writerは先行開発しない。Studio GUI/WebViewの検収はHeadless結果とは別に実施する。

### 27.4 直近mainの進捗を接合する

**実Read #2586**：[main統合PR #4539](https://github.com/hat47x/tei-platform/pull/4539)は、order_entry.recent_ordersのPostgreSQL 16.15実Read（Environment→SQL→Rowset→Function Data Context）と別プロセス tools/reference-browse-read のJSON受領を実証した。**通常tei CLI、Studio、Harnessの受領は未実行**。R0b通常CLI→R0c同じFunction/RowsetをStudioへ接続し、必要なProvider/Source/Scope/NULL・0件の情報を保持する。R0bはDS0/DS2と並走してよい。RLS/全件・不存在や現在性を推論しない。

**三要素分析法 #1124**：[main統合PR #4534](https://github.com/hat47x/tei-platform/pull/4534)はCRUD矛盾の全件報告と、構造OKとレビュー資格の分離を改善した。Data/Function/Businessの原典意味・CRUD/参照・図面をStudioへ投影する際、この既存Go構造検査を再利用する。構造検査PASSや描画IDからMeaning受理・編集権限を自動生成しない。

**AI/SHO/OKF**：#4515/#4503の固定Pinは操作対象の意図を維持するものであり、現在のRead/Share/Write/Run権限の永久保存ではない。Source/Workspace/Grant改版後も対象を勝手に付け替えず、現行資格とDisclosureを再確認する。許可されたContextだけHarnessへ共有し、SHO等の保存済み文書は出典と再読取で確認する。外部Harness/CloudがなくてもLocal Desktop利用を可能にする。

### 27.5 最初の反証と実測列（既存Scenario/Expectedへの引渡し）

| ID | 変更・故障 | 期待 |
| --- | --- | --- |
| DS-N01 | root Go Build成功、Studio nested moduleの依存不足 | Desktop合格とはしない。実Target dependencyを報告 |
| DS-N02 | CLI Catalog PASS、実Wails ProcessまたはWebView未起動 | DS0未成立。GUI未確認をPASS扱いしない |
| DS-N03 | 選択したGenerator Bと実Buildに使われた旧実装Aが同じ表示結果 | Input/Selected Pin不一致でFAIL |
| DS-N04 | Stage1/Stage2 digest一致、実際は外部Launcherが二度Go Build | Stage1実ProcessがStage2を起動しなければDS3不成立 |
| DS-N05 | state非共有をchild申告/事後一覧だけで評価 | #4486のOS強制境界がなければ隔離のClaimはunknown |
| DS-N06 | 実PG Reference Read成功、通常tei CLI/Studioには未接続 | Reference、CLI、StudioのClaimを独立に評価 |
| DS-N07 | CRUD構造OKでもBusiness意味・Function責務が未確認 | Accepted MeaningやSource書戻しを認定しない |
| DS-N08 | PinしたSubject Aの旧ReplyがSource/Grant変更後に到着 | Pin意図を保持し、旧Replyから現在利用資格を復活させない |

DS-N01〜04をDS0〜3の初回優先反例とする。観測列は Exact HEAD、Target/OS、Manifest・Source closure、実Build input、nested dependency、Stage1/Stage2 Process、Selected/Actual Builder、Artifact digest、Desktop実Consumer、独立ExpectedとClaim ceiling。第二のFixture/Receipt/Proof Registryは作らず#1180/#2514/#943/#2831の正本を参照する。

**状態**：今回の追補はmainのWails Studio module/Bridge/self-build outerとmain統合済み#4539/#4534、既存#4486・#1824・#2831および関連チャットとの静的照合に基づく設計更新のみ。DS0〜3の実Build、Stage2再入、OS境界、通常tei CLI→Studio実PG受領、X-TEA Desktop Plugin E2Eは新たに実行していない（NOT RUN / NOT PROVEN）。#1119 G0〜G4を変更しない。
## 28. 2026-11-13 Generated Desktopを最初の接合対象とする：既存CIの断線を最小化

### 28.1 確認できる二つの実試験と、両者の間に残る具体的なEdge

現在mainの `.github/workflows/tei-studio-wails-poc-a-ci.yml` の `generated-current-workbench-browser` は、PoC Bのfixture/Go staticservices/UIを生成→`connect-workbench.mjs`で現行Workbenchを固定Pin照合→`main.generated.ts`をesbuildでDesktop埋込先の `cmd/tei-studio/assets/workbench/main.js`へ出力→`studio_generated,server` tag付きGo HostをBuild→loopbackのChromiumでGraph/Command操作を検証する。Sourceと生成bundle等のdigestも記録する。**これは生成Workbenchを含むserver-modeの実Browser/Host Sliceであり、Windows Wails Desktop WebView2の実行ではない。**

別の `.github/workflows/tei-studio-wails-desktop-webview-smoke.yml` はWindows 2022/Go 1.26.11で通常の `cmd/tei-studio` Wails DesktopバイナリをBuildし、`test/desktop_webview_smoke.py`を使ってWebView2を実操作する。現行JobのBuildは `go build -mod=readonly -o ... .` で、**生成候補専用の `studio_generated` tagと直前のPoC B/Workbench生成を含まない**。したがってこの二つのGreenを足して『生成したWorkbenchを実Desktopで使った』と主張しない。現行CIの完全な今次実行結果は別途exact HEADで確認し、Workflowコードの存在だけでGreenとしない。

なお、`cmd/tei-studio/main.go`は `//go:embed assets` によって生成済みassetsを実バイナリへ収録する形式である。生成assetが存在すること、Buildがどのasset byteを取り込んだか、WebView2が実際にそのassetを表示したことは**三つの別観測**とする。`reference/tei-studio-workbench/build.mjs`にはesbuildの依存metafileとTHIRD_PARTY_NOTICES出力があるが、現行generated-current-workbenchジョブはesbuild直呼出しのため、配布時に必要な依存・ライセンス情報の保持範囲を別途照合する。

### 28.2 最初の縦断試験を既存Jobの差分として実装する（#1824 Owner）

| Step | 実変更・観測 | 明示的な失敗条件 |
| --- | --- | --- |
| **GD-0 現行主線を保存** | ordinary Windows WebView2実行とgenerated server Browserのそれぞれのexact HEAD、build tag、Go/Node/Wails版、実artifact/画面結果を保存 | 片方の成功を他方に転用しない |
| **GD-1 原Sourceを固定して生成** | 既存`reference-studio-static-composition`→`compose-ui.mjs`→`connect-workbench.mjs`を**同一checkout/固定fixture**で実施。現行`main.ts`/Command/Responses/GraphのPin、生成Source/JS/Go blobとdigestを採取 | Unknown Workbench revision、依存不一致、改変済みderived output、pin bypassを拒否 |
| **GD-2 生成assetを実Desktopへ** | GD-1で生成した `assets/workbench/main.js` と `services.generated.go` を保持し、Windows Wailsで **`studio_generated`（serverは付けない）** を付けて実exeをBuild。実Build image/Go module sum/asset digest/Targetを結び付ける | Windows/nested dependency失敗、Selected bundle Bなのに実exeがAを収録、通常Desktopを誤流用 |
| **GD-3 実WebView2/IPC受領** | 同じexeを既存`desktop_webview_smoke.py`の入口で起動し、固定WorkspaceのGraph/Command等の**生成版だと識別できる表示・IPC呼出し・結果**を採取。read-only意味は既存`studiohost`へ委譲する | 画面だけ表示、偽Host、方法未登録、未知Failure、旧Process/旧assetへの接続、未実施をPASSにしない |
| **GD-4 Self-Buildへ引渡し** | GD-2の実入力閉包を #2831 Build Intent/actual Builderへ接続し、Stage1 TEI image→Stage2生成Desktop exeの同一Attemptを追う | 外部スクリプトによる二度Buildや同digestだけではL3にならない |

GD-1〜3は**既存PoC BとWindows smokeの組合せに限定した小PR**として #1824 が所有する。専用Runtime/Resolver/Host/CI Runnerを新設しない。Source PinやTargetに不整合がある場合は理由を記録し、無制限に新しいPinを受理させてGreenにしない。既存Jobが同じ範囲を既に実行していた場合は重複実装せず、そのexact HEAD/Attemptを採用して不足だけ補う。

### 28.3 自己記述すべき最小のBuild関係（新DSL/Schemaではない）

最初の自己記述は、LanguageやGeneratorの一般再帰定義ではなく、**特定のDesktop部品一件を構築する際の依存と選択の説明**とする。既存のBuild Intent/Target-neutral Planと、Source Index/Selection/Artifact Lockに、次の情報が届くかをread-onlyに調べる。

| 既存の何を参照するか | 最低限追跡する識別子・関係 |
| --- | --- |
| Source / Definition | Workspace・Meaning/Subject・原WorkbenchのSource occurrenceとbyte/Revision、固定PinとRequired閉包 |
| Plugin/Generator Selection | PoC B Generatorと実選択Implementation、入力fixture・Go/TSの契約と出力、未選択Pluginの非干渉 |
| Transform / Derived Source | fixture→staticservicesとui.generated→main.generated.ts→esbuild JS、各入力/出力digestと実toolchain |
| Target Build | Desktop target OS、nested Go module/go.sum、build tag studio_generated、実embed対象、actual builder実入力・exe image |
| Consumer | 実Wails process/WebView2、呼出したStudioBridge method/typed API、固定Subjectと返答。read-onlyとCurrent Grantを別資格 |

**接合点が無ければ新型を発明するのではなく、最初に不足した既存契約の入力・出力欄を明記する。** 例えば生成Sourceを実Builderの入力として外部から観測できないなら、Build Intentだけを正しい意味で書けたとしてもDS2に昇格しない。Derived UIのSource code/byteが同じでも、別Toolchain/asset packaging/実Host imageなら同じ成果物とは認定しない。

### 28.4 最初の反例、他レーンの進捗、性能

| Case | 変更 | 独立Expected / Claim上限 |
| --- | --- | --- |
| GD-N01 | Generated server browser成功、ordinary Desktop smoke成功、生成Desktop試験は未実行 | `generated-desktop`はNOT RUN。PASS加算禁止 |
| GD-N02 | main.tsだけ更新・Command/Responses/Graph Pinが古い／生成bundleだけ古い | Pin/依存改版不一致を拒否。旧assetを実Desktopへ流さない |
| GD-N03 | Go Serviceは生成版、JS assetは通常版（または逆） | 実Binary/asset/IPCの同一Selection/Revisionを証明できずFAIL |
| GD-N04 | Linux server tag成功、Windows Desktop targetでnested dependency不備 | Windows Desktopの成功に昇格しない |
| GD-N05 | Build graph宣言と実Build入力が異なる／build state非分離 | #4486の強制境界Wで観測できた範囲以外はunknown、SelfBuild L3不成立 |
| GD-N06 | 生成したUI上のGraphだけ一致、意味Relation・Pin・Selected Providerが異なる | 表示同一からMeaning/実作用を推論しない |

直近mainでは[#4550](https://github.com/hat47x/tei-platform/pull/4550)のRequired Consumerの間接依存探索、[#4552](https://github.com/hat47x/tei-platform/pull/4552)の実PG→Function Context計画反映が統合済み。前者はCaller申告Graph内の閉包に限られ、全Source universe証明ではない。後者は既存[#4539](https://github.com/hat47x/tei-platform/pull/4539)の実PG Reference成功を更新した計画で、製品`tei` CLI／Wails IPC実受領ではない。**GUIをBuildしてもDB/Relationの業務意味を勝手に自動受理しない。**

X-TEAは参照元の歴史的名称として必要な範囲で使い、新規実装のPlugin/Capability命名はTEI体系へ揃える。三要素分析法（データモデル／機能モデル／業務モデル）はRole名三つに還元せず、Source位置・CRUD・参照多重度と原典の意味を保持。これらの本格Plugin移管、REA/SHO/AI連携、実PG/Wails双ConsumerはGD-1〜3のHard Dependencyではなく、同じSource/Typed Operation/Plugin契約へ段階的に追加する。

性能検収では、generated server版とDesktop版のBuild時間・JS生成時間・不要Pluginの組込・manifest依存・差分変更時の再生成範囲を**実測後に比較**する。未計測の速度改善、全OS再現性、GUIの正式品質を約束しない。正式DSL字句文法／Unicode識別子／新Target ABIもここで採用しない。

**今回の確認範囲：GitHub mainの既存2 Workflows、Workbench pin/adaptor、Studio Go embed/Bridge、Build Intent outer、他Issue/PRの静的読取と設計追補。** GD-1〜4の新規実Windows Wails Build／WebView2/生成Desktop/Stage2実行、Go/Node CI実行、Ownerの意味受理は **NOT RUN / NOT PROVEN**。#1119 G0〜G4変更なし。
## 29. 2026-11-13 最初の実装PR：生成Workbenchを実Windows Wails Desktopで使用する

### 29.1 §28の設計から実装への接続

第27節GD-1〜3を、[#4579 Draft](https://github.com/hat47x/tei-platform/pull/4579)（`ci/generated-wails-desktop-webview2-20261113`）で具体化した。**従来のordinary Windows WebView2 Jobは残し**、同じWorkflowに独立の`generated-desktop-webview2-smoke` Jobを追加している。このJobは#1824に既存のPoC B `reference-studio-static-composition`／`compose-ui.mjs`／`connect-workbench.mjs`と、既存`desktop_webview_smoke.py`を呼ぶため、新しい生成器・Desktop Host・WebDriver/Runnerを実装しない。

GD-1はexact PR HEADのSource/Command/Responses/Graph Pinと同一fixtureからGenerated Go `services.generated.go`／UI／Workbench TypeScript／esbuild JavaScriptの実byteを記録する。GD-2はWindowsの独立Studio Go module/Toolchainを使用し、**`studio_generated`だけを指定して（`server`は付けず）**native Wails Desktop exeをBuildする。GD-3は同一exeを既存WebView2 smokeで実起動し、Graph/Command、`StudioBridge.CatalogWorkspace`、`InspectSubject`、`ValidateWorkspace`等の結果を実画面で比較する。

さらに、生成時 `cmd/tei-studio/assets/workbench/main.js` のSHA-256をJob環境へ渡し、実WebView2がsame-origin `/workbench/main.js` から再取得したbyteのSHA-256と一致しない場合はFAILとする。この検査は生成版Jobでのみ有効化し、通常版Desktop smokeの合格条件を変えない。**Source byte→生成asset→WebView2配信byte**を同一Jobで照合するが、実生成Goサービスの全命令・全Plugin呼出、バイナリ内Embed自体の独立検査、完全Builder input closureや配布依存の認定までは主張しない。

### 29.2 独立する次の成果と並行レーン

| Owner/PR | 既に進んだ範囲と今回の停止線 |
| --- | --- |
| #1824／#4579 | 生成Workbenchのnative Windows WebView2・実Bridgeを検証する初回CI。Workflow committed≠CI Green。負例はsource pin不一致、生成bundleと実配信bundleの不一致、実Wails/IPC失敗 |
| #2831 | #4579で観測する生成Source／nested module／Target／実exeを、既存Build IntentとStage1実プロセスのStage2再入へ接続。#4579自体はL3の証拠ではない |
| #1124／[Draft #4570](https://github.com/hat47x/tei-platform/pull/4570) | 三要素分析法のread-only PluginをStudioBridgeから到達させる別レーン。現時点ではserver UI試験まで、Windows native Desktopは別資格。#4579の生成asset CIと混ぜてOwnerの編集領域を競合させない |
| #1121／[Draft #4559](https://github.com/hat47x/tei-platform/pull/4559) | 実Query `recent_orders` のSource束縛Function生成Referenceは、入力parameterの正式宣言・SQL Source Index等が未完了。生成UIのGreenを実Function生成やDBの完結に昇格しない |
| #4536／#4544 | Role自己記述／Generator契約のProduct汎化は独立研究。PoC B固定Fixtureでの生成Desktop成功により万能Interpreter完成と主張しない |

### 29.3 CIの最初の資格と次の判定

新しいJobを含む[#4579](https://github.com/hat47x/tei-platform/pull/4579) HEAD `5b9fb2a5300ac0b2b33476ade753596693c3407e`について、2026-11-13のPR Open後に`TEI Studio Wails Desktop WebView smoke`などのGitHub Actionsがqueued/in_progressであることを確認した。**本段階ではCI successは未確認**。正確なWorkflow run／Job step／exact HEAD／生成bundle digest／実WebView2 snapshot／失敗時のlogを取得して検収する。`server`版Green、ordinary Desktop Green、生成版native Desktop Greenは別Claimとする。直接確認できないものはNOT VERIFIEDと表示し、推測したPASSにしない。

**今回の追加は設計§29と実CI Draft PRの新設であり、セルフビルドStage1→Stage2、X-TEA native Desktop実受入、実DBのStudio受領はまだ完了していない。** 既存#1119 G0〜G4／#1180独立Expectedを変更せず、Source/Build/Consumerを連鎖させる最初の狭い実証を優先する。
### 29.4 2026-11-13 実Windows Generated DesktopのCI観測（PR #4579 exact HEAD）

[TEI Studio Wails Desktop WebView smoke Run #43361607881](https://github.com/hat47x/tei-platform/actions/runs/43361607881) において、[Draft PR #4579](https://github.com/hat47x/tei-platform/pull/4579) HEAD `5b9fb2a5300ac0b2b33476ade753596693c3407e` の**新規 generated-desktop-webview2-smoke Jobは completed/success**。同Runの ordinary `desktop-webview2-smoke` Jobも completed/success。重要なのは、二つのGreenを加算したのではなく、**新Job一件の中で生成Source→native Windows Wails exe→実WebView2を接続して合格した**ことである。

実Jobログで確認した限定証拠：Windows上の固定PoC B／Workbench生成・Pin／Go/TypeScriptの型・テスト・esbuild、`studio_generated`（`server`なし）Desktop exe Build、実WebView2テストがsuccess。`generated-workbench-asset-verified` は `/workbench/main.js` **681,264 bytes、SHA-256 `351bedd94693e80d08baca611625368c05ff59450f27c79c5a6ebc0c6e247d63`**を報告し、生成時SHAと実WebView2から再取得したbyteの一致を確認した。`workbench-catalog-inspect-validate-verified` はCatalog **72件**、初期`sales.order`→`sales.order.order_id` Inspect、検証表示**エラー0・警告3**、実画面パス`/workbench/`を記録。参照Editorはread-only、実WebView2キーボード検査も成功。これらは**このHEAD／固定Workspace／このRunnerの有限な正例**である。

**今回更新できるClaim**：§28のGD-1〜3、§27のDS1について「固定PoC B Generated WorkbenchをWindows Wails実Desktopへ収録し、実WebView2/IPC/Hostから利用できた」ことの限定実証。DS0 ordinary Desktopも同一Runの別Jobで成功。`#4559`のFunction生成や`#4570`の三要素Plugin、DB Provider、Role Interpreter一般化の資格は付随しない。**DS2/GD-4 Build IntentからのTEI駆動BuilderとDS3/L3 Stage1自身によるStage2再入は依然NOT RUN/NOT PROVEN**。Buildに含まれる全依存、OS境界W、全Platform、現在Host Grant・業務Ownerの意味受理も証明しない。

**次の実装引渡し**：#2831は今回の生成Source/Toolchain/Build Target/実Exe digestを`BuildIntent→actual Builder input→Stage1 Process→Stage2 Desktop Artifact`に接続し、Runnerが外部から2回buildする偽L3と区別する。#1824はこの実WebView2 smokeを退行基線として維持し、#4570の三視点Pluginは同じConsumer契約へ接続する際に別途実検収する。新規Registry、Proof Store、E2E Runnerを作らない。

## 30. 2026-11-13 横断更新：部品再入と生成Desktopを実Build Intentへ接合する

### 30.1 前節で未成立だった二つの辺が別々のDraftで前進した

**前提は変更せず、観測された到達点のみ更新する。** #2831の最終目標はTEI自身によるStudio Desktop全体の再構築であり、#4495のpure Function起動やGenerator自己記述は別の重要レーンである。

| Subject・PR | 実証済みの狭いClaim | 未成立・統合時の停止線 |
| --- | --- | --- |
| [#4579](https://github.com/hat47x/tei-platform/pull/4579) HEAD 5b9fb2a（2026-11-13） | [Windows Actions #43361607881](https://github.com/hat47x/tei-platform/actions/runs/43361607881) completed/success。同一JobのPoC B固定Source→generated Workbench＋Go services→native Wails studio_generated（serverなし）→WebView2 real IPC。生成JSと実WebView2配信JSのSHA-256一致（681,264 bytes、351bedd94693e80d08baca611625368c05ff59450f27c79c5a6ebc0c6e247d63） | TEI Build Intentに登録されたBuildではない。Stage1自身のStage2 Desktop build・全Source closure・全OS・実業務Meaningの受理ではない |
| [#4572](https://github.com/hat47x/tei-platform/pull/4572) HEAD be403a6（2026-11-13） | Inspector reader一つのContract＋deterministic-transform Source→生成TS→esbuild/Go embed→実Windows WebView2使用を局所実測。Linux/WSL2の stage_reentry.py では**Stage1のTEI実ProcessがStage2でGo生成器と部品を再構築**し reentryObserved=true。CI #43342784405/#43342784377/#43342784325 はexact HEADでsuccess | **Stage2にWails Desktopは含まれない。** Node/esbuildとWailsの工程はBuild Graph外。Stage2のGo childはStage0 seed由来。local実測とCI成功の対象試験も別。L2-b/G4/総合Desktop再入を主張しない |
| [#4559](https://github.com/hat47x/tei-platform/pull/4559) HEAD c5fcc1d（2026-11-13） | order_entry.recent_orders Sourceからread-only Go CLIを生成し、実PostgreSQLと既存参照Readerを比較する限定実測 | input from未宣言、SQL Source Index外、Host/Environmentと全Consumerの同一性は未資格。Studio再入の合格に足さない |
| [#4570](https://github.com/hat47x/tei-platform/pull/4570) HEAD 4d89ad0（2026-11-13） | X-TEA**三要素分析法のモデル** Data/Function/Business・CRUDのread-only Bridgeを合成Workspace/server UIから到達 | 実Native WebView2と実X-TEA原典Sourceは未確認。業務意味受理とTEI独自拡張を区別 |

いずれもDraft／未mergeである。#4579の成功した固定PoC Bと、#4572のInspector部品は異なるSubject・生成方式・コミット・実行Attemptなので、各成功を単に足してDS3合格としてはならない。

### 30.2 次に作る最小の実装差分は「Builderを管理する一本の縦断」である

**P0接続**：#2831の既存 self-build outer／Build Catalog／Build Intentに、#4572のdeterministic part transform、#4579のWorkbench/UI＋Go service composition、TypeScript→esbuild→実embed、独立cmd/tei-studio moduleでのnative Windows Wails executable Buildを**既存Plan/Builder Adapterの範囲で**表現できるかFit/Gapを先に実コードで確認する。新DSL/汎用Stage Engineを起票の前提にしない。

対象の一本は、固定されたMeaning/Source/生成器を持つread-only Inspector操作、固定PoC B fixture、同じ生成Desktop Targetを選ぶ。Source Contractと手書き比較Oracleを共有させず、両Draftの成果を実際に統合した**単一のexact HEAD**で検証する。PoC B由来の生成Go ServiceとInspector readerは別由来としてPinを保持し、どちらかを暗黙に書き換えない。

最初の実装単位：
1. **B0 枝の統合基線と反例を固定**：#4572/#4579の合流で共通cmd/tei-studio/test/desktop_webview_smoke.pyの*両方の判別条件*を保持。#4572差分のPython __pycache__/*.pyc二件は追跡不要な生成物として除外・再混入防止。両者のGo/Node/Python/WinToolchainやbundle digestが異なるため、過去別HEADのdigestを統合HEADのExpectedとして流用しない。
2. **B1 定義→Transform→Bundle→Target Buildを計画へ接合**：実Source raw/Generator Source/Contract Revision、各中間生成物、esbuild/Go embed、cmd/tei-studio独立go.mod/go.sum、Wails build tags（studio_generated、serverなし）、Toolchain・OSの入力集合を列挙。既存Build Catalog表現不能のNodeは明示unsupportedにして追加の最小Adapterを別途評価する。
3. **B2 Stage1実Process→Stage2 Desktop**：Stage1のTEI image digest/argv/execution Attempt、実Builderへの入力・Target・Artifact digestを保ち、**Stage1自身がStage2 Desktop Buildを起動した**ことを観測。Stage0/外部Python/Workflowが二度Wails buildした場合は拒否。OS跨ぎで実ビルド不能ならremote実行を暗黙採用せず、対応Target/実Gatewayの契約と認可・Outputを別検証する。
4. **B3 Stage2実Desktop Consumer**：Stage2のexeをそのexact HEADの実Windows WebView2で起動。生成partが使われた証拠、実取得bundleのbyte/digest、Catalog/Inspect/Graph/Hostの実応答を再取得し、Stage1とStage2それぞれのConsumer資格を比較。数値・digestの一部分一致を全体再現性とはしない。

### 30.3 独立した拒否条件、証拠と優先順位

| ID | 故障・一因子変更 | 期待する判定 |
| --- | --- | --- |
| BD-01 | #4572/#4579を別HEADのまま二つのGreenで合算 | Product結合未成立。単一統合HEADで実行が必要 |
| BD-02 | 合流時にWebView2 PythonからInspector使用検査またはgenerated JS digest検査を落とす | 少なくとも片方の既知負例を検出しないため不合格 |
| BD-03 | Catalogで選択したTransform Bに対してBuilderがAを実行、または旧bundleをembed | 実Consumed Source/Builder/asset identity不一致でFail。画面が同じでも拒否 |
| BD-04 | Build IntentにNode/esbuild/Wails工程が無いのに全体Builtと主張 | Build-closure不成立。未表現工程をunknown/unsupportedとする |
| BD-05 | Linux/Windows Toolchain、nested module sum、Wails tagsやGo/Node版を無断変更 | Target/Profile違いの別Attempt。過去digestの流用禁止 |
| BD-06 | Stage2 DesktopをStage0/Runnerが起動し、Stage1は部品だけ生成 | 自己再入の部分成立とDesktop全体DS3の不成立を区別 |
| BD-07 | Stage2 exe成功・WebView/IPCが未起動、または旧契約のInspector dataset | DS3のBuild Attemptと実Consumer資格を別に判定 |
| BD-08 | Build stateの宣言外読み書きをchild自己申告のみで否定 | #4486の観測境界W内にOS側の強制がない限り当該非干渉を認定しない |

実証票は Source/Contract Revision、Generation Intent・selected Generator、actual Builder bytes、Build Target OS/Toolchain、nested module、Intermediate artifact hash、Stage1 process/Stage2 invocation、Stage2 native exe、実WebView2 readback/IPC、独立Expected・negative test・Scopeを**同一exact HEAD/Attemptの参照**として並べる。既存Receipt・#1180/#2514を再利用し、第二のRegistry・Host・Provenance Storeは作らない。

**次に解く順序**：#2831 B0/B1を実装着手の主線に置く。#1824は既存Windows generated-desktop jobを継続基線とし、#4572/#4579の合流後も反例を削らない。#1124の三要素分析法のモデルPluginと#2586/#4559の実Function・DB受領は並走させるが、Desktop Self-Buildの新Hard Gateにしない。#4544 G1/G3/G2で生成器自体をAIに作らせる研究をB0〜B3の先行条件にしない。

**この§30の状態**：PR #4579 CI success、#4572 exact HEAD CI successおよびbranchの局所reentry実測、#4559/#4570のDraft試験報告を静的照合した計画更新。**統合HEADのBuild Intent→Stage1 TEI→Stage2 native Windows Desktop→実WebView2というB0〜B3の新試験はNOT RUN**。Owner受理・全Platform G4も未証明。
## 31. 2026-11-13 同一HEAD生成Desktop検収：B0実証とB1の実入力断線

### 31.1 初めて成立した限定的な同一HEAD実証

[統合検証用Draft PR #4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `b26e87781e00b19bf142b22a35cfc62a857e88a3`を、#4572のInspector契約Source/Transform/Generated readerをSeedとして、#4579の独立Windows生成Desktop Jobとsame-origin JS digest検査を接続して作成した。元PRの各HEADやmainを書き換えず、重複mergeを防ぐため**一時的な統合検証PR**とする。#4583のB0がOwner。

[Windows Actions #43368714294](https://github.com/hat47x/tei-platform/actions/runs/43368714294)では、生成版 `generated-desktop-webview2-smoke` **completed/success**、通常版 `desktop-webview2-smoke` **completed/success**。生成版一JobでPoC B Go/TypeScript生成→esbuild→Windows native Wails studio_generated（serverなし）→実WebView2/StudioBridge検査へ到達。統合Python smokeは、契約から生成したInspector readerの実WebView digest/受理回数（初回/Graph後）と、実配信JSのbyte hashを**同時に失敗条件**とする。後続ログに`generated-workbench-asset-verified`が出たので、その前のInspector判定もこのJobで通過した。

実WebView2配信bundleは **682,327 bytes／SHA-256 `755e5e85f8487d4e5361fe4262c77595c3ebc048068f2647b0b27862de804299`**。#4579単独の681,264 bytes／SHA-256 `351b...`とは**別HEAD・別生成Sourceに対応する別Artifact**であり旧digestを持ち越さない。Catalog 72件、`sales.order`からGraph `sales.order.order_id`、エラー0・警告3などをログで確認。Embedded Bundle、Incremental、Independent Consumer、依存脆弱性の同HEAD CIもsuccess（全CIの終了一覧は別確認）。

統合に際して、#4572に混入していた追跡済みPython bytecode（`.pyc`）2件を**統合ブランチから除去**、`.gitignore`に__pycache__/と*.py[cod]を追加。これを正式#4572が自動的に修正済みとは扱わない。合流時は元ordinary Desktop、Generated Desktop、Inspector使用、実WebView2配信hashの四条件を一つも削除しない。

**成立Claim**＝『この固定Source/Windows Runner/Toolchain/PoC B/Contractに対し、生成Inspectorと生成Desktopを一つのexact HEADで実WebView2が消費した』。**未成立**＝#4583 B1 BuildIntentからの全Node実Builder実行、B2 Stage1生成TEI自身がStage2 DesktopをBuild、B3そのStage2 exe実WebView2、Host OS境界Wでのstate非干渉、全OS配布/Plugin/Owner受理/G4。B0の局所成功からDS2/DS3を昇格させない。

### 31.2 次のB1を構成する実Nodeと、既存APIで足りない境界

main `cmd/tei/cli_self_build_inprocess.go` は実Build Catalog raw/digest/rootを読み、`buildintent.ParseBuildCatalog`と既存解決経路を呼ぶ。一方#4572 `tools/reference-studio-part-generator/main.go` は**単一TypeScript部品のchild**を実現するだけで、`stage_reentry.py`の説明にもNode/esbuildとWails BuildはGraph外と明記されている。#4579のWindows Jobは実生成・Bundle・Wailsを行うが、**GitHub Actions Runnerが順序を管理する**。これは新Builderを作るべき根拠ではなく、まず既存BuildIntent/Build CatalogのFit/Gapを実消費工程で照合するべき根拠である。

| Build Node候補 | 必要な実Producer/Consumer・失効入力 | 現在の境界 |
| --- | --- | --- |
| N0 Inspector契約→TS | 契約raw、Transform Source/Engine、生成TSのexact bytes | #4572 childで実証。Catalog/Intent全体のNodeは未接続 |
| N1 PoC B生成Go/TS | 固定fixture、Composition Generator/Source、生成services/entry TS | #4579 Runner上で実行。TEI BuildIntentの実Nodeではない |
| N2 Bundle | N0/N1のTS＋既存Workbench/Command/Graph、npm lock・Node/esbuild、生成JS/assetのbyte | 実esbuildはWindows Jobで呼ぶが、TEI Graph外 |
| N3 Desktop Binary | N2 JSの実embed、Studio nested go.mod/go.sum、Go/Wails/Target/tags、実exe digest | Windows Jobでnative build、TEI Graph外 |
| Consumer検証 | N3実Process/WebView2、N2 served JS、Inspector使用、IPC | #4587 B0は実検証済み。ただしStage2生成物ではない |

**実装順**：B1a実Job/NodeのRead-only inventoryとBuildCatalogに表現可能なinput/output/orderingの表作成 → B1b最初に未表現のNode/Adapterだけ既存Build契約へ加える → B1c TEI自身のactual resolved plan/consumed byteとCI/OS側actualを比較 → B2 Stage1自身の実ProcessがN0〜N3を経由したStage2実exeを構築 → B3新Stage2 exeをWindows WebView2が受領。WindowsでStage1再入に直接到達できない場合は`unsupported`とし、Linuxで部品だけ再入できた過去実績を流用しない。

**次の独立負例**：生成契約のみ変更してN2の旧assetを流用／npm lockまたはnested moduleだけ変更してN3を再利用／N1 Go servicesの旧版とN0新Inspectorを混在／CI RunnerがN3を直接BuildしてStage1実Processは非参加／二回Buildのstateが宣言外共有、を一因子ごとに分離する。Expectedの正本は#1180/#2514、Build Ownerは#2831、Desktop実Consumer Ownerは#1824、B0〜B3接合は#4583。新DSL・Host・Meta Interpreter・第二CI Runnerなし。

**本節の状態**：#4587 exact HEADのWindows native Job二本成功は実証済み。B1 Build Catalog/Intent実合成、B2 Stage1→Stage2 Desktop、B3 Stage2実WebView2、正式Meaning/Owner受理は **NOT RUN / NOT PROVEN**。PR #4541は設計Draft、PR #4587もDraft／main未merge。

<!-- tei-self-description-language-contract-20261114 -->
## 32. 2026-11-14 横断統合：DSL文法・意味・Studio・実Buildの自己記述を一つの受渡し計画へ（設計のみ）

### 32.1 定義データが自己解釈・自己実行を保証しない

対象Ownerは #2620/#4536（Role自己記述）、#988/#1018/#4359（Language・構文）、#4544（Generator）、#2497（写像損失）、#1124/#1824（Studio）、#2831/#4583（自己構築）、#1180/#2514（独立Expected）。新Core Schema、Registry、Meta Interpreter、Host、Gate、Scenarioの第二正本は追加しない。第23節のD0〜D4もそのまま維持する。

自己記述の最小対象を既存のRecord/Relation/Ref/Rule/Expressionで表現できるか、次の4分類でFit/Gap評価する。**分類名は設計上の観測項目であり、新たな正式API名ではない**。

| 対象 | 宣言で表す内容 | 宣言以外に必要な成立証拠 |
| --- | --- | --- |
| Source/Surface | Language ID/版/root、token・quote・comment・identifier、元UTF-8 byte位置、糖衣表現 | 実選択されたParser/Source Reader。Grammarをデータとして読めるだけではParse成功ではない |
| Semantic Binding | syntax occurrence→既存Semantic/Role/Rule/Operatorへの対応、型・Facet・NULL・Scope・Required、正確なSelection・推移pin | 実Validator/Interpreter、独立Required Closure、独立Expected、Owner意味受理。候補自身の`required=[]`や`pure`は資格ではない |
| Projection/Editing | CLI/Studio/SHO/SUIへの形、Identity・多重性・順序・Source span、損失・可逆性 | 実Consumer read、固定Subject、revision、書戻し対象一意性、Preview/Review/再読取。read-onlyと編集可能を区別 |
| Generator/Conformance | Target、Generation Intent、選択済みGenerator、実Builder、生成Artifact、独立Known Mutant | 実選択と実Process・実消費byte・ArtifactSet・実Consumerの対応。Generator自称合格はBuild/Host資格ではない |

**自己記述の停止線**：`Descriptorを記述できる`≠`そのDescriptorに従う実Parserが選択・起動された`≠`正しいMeaning`≠`Owner accepted`≠`実Build/実Hostで利用できた`。K0〜K6の有限Seedを保ち、新版候補を旧版固定Interpreterで解釈できる場合だけ差分評価する。旧版にない構文は`unsupported`として新Parser実装・独立比較へ渡し、自己申告によるLanguage更新・fallbackを認めない。

### 32.2 一本の製品経路にするが、独立レーンを強制直列化しない

| 順 | 最小接続・実証 | Scope・Owner |
| --- | --- | --- |
| **L0** | 実`fx.rate`の同一Source・Subject・Revisionで、Roleあり/なしと行値、実Loader/Parsed/Anchor/Required/Selected/Domain Readerを突合 | #4536 P0a/b/c。`currencyrate`のドメイン固有成功は汎用Role Interpreter合格ではない |
| **L1** | 異質な既存`semantic.Validation`（例`sales.order_line.quantity_positive`）を第二Subjectとして同じ必要閉包/意味観測票へ | #4536 P1-A/#988。Go専用コード二つを並べただけでは汎用化と呼ばない |
| **L2** | 従来`validation ... positive`と提案`rule ...: ... is positive`、Markdown表を既存SemanticへLower。Source byte/spanは各表現で保持、意味同値は独立Expectedで比較 | #4359 S0→S1→S2→S3/#2621。提案`rule`は未採用、`*.tei.md`を黙ってparseしない。専門家用DSLへGo `struct/func/import`を露出しない |
| **L3** | 同一MeaningをCUI/Studio Inspector/SHOへ投影、fixed subject/Revision・構造損失・Current Disclosureを検査。no-op保存はbyte不変 | #2497/#1124/#2621。read-only Inspectorの成功はWritable Source span・意味受理ではない |
| **L4** | Accepted Meaningから実選択Generator→generated Inspector→BuildIntent/実Builder→Windows Wails/WebView2 Consumerまでの一Attemptを照合 | #4544/#2831/#4583/#1824。Role/Grammar自己記述の完了をDesktop B1/B2/B3の新Hard Gateにしない |

**今の実装優先順位**：#4583のB1-B→B2→B3（実Studio Desktop Self-build）を第一実装線に置き、#4536 S0の実接合と#4359のS0構文比較を並走。標準Meta Grammar/汎用Generator AI設計は、この二経路の不足契約が具体化してから。#1119 P0/G0〜G4のGateは変更しない。

### 32.3 2026-11-14 時点の現物・Claim ceiling

- #2638/#2639/#2898/#2860/#3028はmainにmerge済み。ただし限定synthetic/Reference/Go試験を一体のRole自己解釈合格へ合算しない。
- #4587の固定Source・同一exact HEAD Windows CIでは生成Inspectorと生成Workbenchの実WebView2消費（B0）が限定実証された（第30節）。
- #4583の2026-11-14記録では、実TEI `self-build -child`からN0 Generatorを起動し、実disk再読取したTSと実Child報告のdigestを比較した限定PASSがある。またN2 esbuildで選択されたrepo入力24件、N3 Goの選択303件、native WebView2まで一Job内で観測された。しかし`qualifiedBuildIntent=false`、全外部依存閉包/OS強制はunknownであり、N1〜N3はCI Workflowが実Invokerである。
- #4623の旧HEADはCaller指定Child digestの事前pinに関する8/8 CI成功。新HEAD `-bind-resolved-builder`の変更と最新CI結果、non-Plugin Desktop PlanとStage1→Stage2実再入は**別確認**。古いHEADのGreenを新実装・Windows・L3へ移さない。
- 現行名は`tei.workspace.yaml`、`.tei`、`std.*`等を維持。#4371のLanguage宣言Schemaや#4359のDSL新構文は未採用。

### 32.4 独立反例（仮ID。実装・追加実行はすべてNOT RUN）

| ID | 一因子だけ変更 | 独立Expected／停止線 |
| --- | --- | --- |
| SD-L01 | 表層別で値が等しく、NULL/Operator pinのみ異なる | 意味同値と断定せず、Evaluation契約の差を報告 |
| SD-L02 | Grammar descriptor同じで実Parser A→B／選択B・実呼出A | 宣言≠選択≠実消費。Identity/推移pin違反はFAIL |
| SD-L03 | 純粋なRule糖衣に副作用を付与 | 構文から実行権限へ昇格させず拒否 |
| SD-L04 | BOM/CRLF/quoted Role/Role重複 | 正確なSource byte anchor。同属性重複は第二Role位置で拒否、引用は非宣言 |
| SD-L05 | 同Label二Node・多重有向辺をTree/Graph表示 | 視覚的辺≠意味上のEdge ID。非可逆投影の自動書戻し不可 |
| SD-L06 | Required Root一件未読込、候補は`required=[]` | 独立Required閉包不成立。Role absentの判定不可 |
| SD-L07 | Source A→B→AまたはGenerator/Toolchainのみ更新 | Source/Meaning/World/Artifact/Reviewを別Revision/再資格化 |
| SD-L08 | Draft保存成功だがRole値Writable span・base revision不明 | 原文保全≠Accepted Meaning変更。read-only/Reviewへ停止 |
| SD-L09 | 新Inspector契約に旧bundleをembed | 実WebView2 readback byte/生成Artifact/Contract不一致で拒否 |
| SD-L10 | CIが二回BuildしStage1実ProcessがDesktop Builderを呼ばない、またはnon-Plugin DesktopをPluginと偽装 | B2/L3は不成立。N0限定成功はそのまま保持 |
| SD-L11 | Semantic Roleと業務ActorとHost Principalが同名 | 互いの業務担当・実Grantの根拠にならない |
| SD-L12 | 完全な0件とpartial/hidden/unavailableの0件 | 不存在/完全性を推論せずunknown/unsupported |

Expected/Mutantは#1180/#2514の**既存正本へ差分として**渡す。`structural/semantic/consumer/builder`の各Claimの独立観測列を既存Evidenceに結び、実Provider Read/OSアクセス/Current Grantの未観測部分はunknownとして残す。

### 32.5 Studio実装方式・将来SaaSへの制約

Go単一バイナリ＋Wails/WebViewをDesktop実装基準とする。ReactはDSL自己記述から必然的に決まらない。標準Record/Relation/Tree/Graphの意味Projectionと実Rendererを分離し、Web Components/Lit等Web標準寄りの構成と比較できるようにする（フレームワーク採用・全面移行は未決）。生成AIのコード生成効率より、専門家の認知順・低ノイズな日常DSLを優先する。

SaaS将来対応では複数Git branch・DB alias・Workspace/session・Build attemptを区別し、現在のHost/Providerの認証認可、資源所有・隔離をRuntime/Execution境界に置く。Source Meaning/Build Intent/Rendererに固定のローカルPath・現在のPrincipalを意味正本として埋め込まない。現Desktop一Workspaceの成功を複数ユーザーSaaSの隔離成功へ昇格しない。KON/SUI/SHO連携も新たなTEI固有Hostや第二Policy Engineを前提にしない。

### 32.6 引継ぎ・判定

P0-A #4536は実`fx.rate`の最初の未成立EdgeだけをGo/Workspace現物で判別する。P0-B #2831/#4583は同一Build IntentのN0〜N3 actual Builder/actual Consumer接合へ進める。P1 #4359/#988は旧Validationを使う低ノイズ構文のS0比較（Ownerの構文採用を待つ）、#4544は既存`line-amount`とG1→G3→G2を並走。P2 #2497/#1124/#2621は損失を表明できる投影とRev付きSource Patch候補を後続実証する。新しい横断Issue・Validator/Resolver/Hostは起こさない。

**達成資格を個別報告**：記述Dataとしてinspect可／実Parser・Role解釈／独立意味Expected／Source/Consumer往復／Generator実選択とBuilder実消費／Stage1→Stage2 Studio artifactとWindows実受領。各段階の同一Source/HEAD/Attemptを結ばない限り上位資格へ昇格しない。ここに記した新SD-L試験、正式Grammar/Role ABI、Product一体Run、Owner意味受理、B2/B3は**NOT RUN / NOT ADOPTED**。

<!-- tei-self-description-grammar-transport-20261114 -->
## 33. 2026-11-14 言語自己記述の有限核とStudio実行配置の分離（横断設計・未実装）

### 33.1 追加する設計原則：言語意味はTransport・プロセス配置から独立

他チャットのStudio DesktopとServerの分離、ローカル従属プロセス、将来SaaS、AI Harness、専門家可読DSL、増分Buildを、#2620/#4536/#988/#1018/#3421/#1824/#4583の既存Ownerへ接続する。既存[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)の依存方向を維持し、新しいTEI Hostや第二Resolver/Registryを作らない。

| 境界 | 固定する意味上の契約 | 配置・実現によって変わるもの |
| --- | --- | --- |
| Authoring | Source byte/occurrence/Revision、Language、Role、Token/span、独立Required | Editor、Markdown/Graphviz/表、File/Remote Source reader |
| Semantic | Canonical Subject、型/Facet/Operator、Meaning、診断、共通Operation | CLI/IPC/HTTP/MCPの呼出し形態 |
| Realization | PinされたGenerator/Provider/Builder、Target、Source closure、Artifact | 実BuilderのProcess、Toolchain/OS、local/remote環境 |
| Authority | Host確定Workspace/Principal/Scope、現在Grant、Disclosure/Effect | 本地Desktop、従属Local Server、共有Web/SaaSの隔離と認証 |

Language/Role InterpreterやApplication APIはWails window/HTTP route/MCP tool名に依存しない。DesktopのGo単一バイナリ配布は既定のまま。UIを薄くしてローカル従属ServerへBuild/Git/DBを置く案は**候補**であり、正式採用していない。同じ型付きRequest/Result/Failureをin-process・Wails IPC・Windows named pipe/Unix domain socket・loopback HTTP・remote HTTPで比較し、HTTPより速い等の未測定の保証は置かない。Transport失敗≠Operation失敗≠Owner受理≠Effect不確定。

### 33.2 自己記述Grammarの最小Kernel：説明データと実Parserの切断

現mainの`reference/dsl-language-plugin/selection.go`は`Selection{LanguageID, ContractVersion, ContractFingerprint, ImplementationID, ImplementationFingerprint}`という**既受理exact pinを要求するReference**。`ParseSelected`が返すのはCandidateであって意味受理ではない。`internal/workspace/loader.go`はManifest bytesのIdentity、`ManagedFile.ReadByLoader`、Load時Source snapshotを持つが、現Productのdomain rootは固定dispatchされる。**データ記述されたGrammarを、実製品が選択したParserで読む経路は未確認**であり、#988/#1018のFit/Gapとする。

有限核の最小責務（新ABI/実装Packageの宣言ではない）：

1. **K0 Seed**：固定された旧Parser/Reader・基本Value/Record/Sequence/Ref・source bytes。信頼はDescriptorから取得しない。
2. **K1 Select**：Workspace/Language/Operatorの契約版と実Implementation/推移依存をexact pin。不在・曖昧・変更時は拒否。
3. **K2 Parse**：実Parserを呼び、Source byte anchor/診断/構文候補を返す。Grammarにはtoken/quote/comment、choice/sequence/repeat、Ref、priority/associativity、Unicode識別子Policy等を**データとして表現する可能性**があるが、実Parser未対応なら`unsupported`。曖昧・無限/無進行再帰・資源上限を黙って解決しない。
4. **K3 Interpret**：候補を既存Semantic/Role/Operatorへ結ぶ。意味解釈のEager dependency cycleを拒否、deferred Graph/Tree Refの循環は別扱い。NULL・missing・unavailable・partial・complete emptyを区別。
5. **K4 Qualify**：独立Required/Expected、実Selected/Consumed、Owner通常Reviewを照合。`required=[]`や`trusted`/`pure`の自己申告を資格にしない。
6. **K5 Realize/Observe**：既存#1063/#4544 Generator・#2595実Build入力・#2831実Artifact/Consumer・外部Hostへ渡す。Grammar自己記述≠自己生成≠自己Build。

改版では旧Interpreterが解釈可能なN+1候補だけを旧版固定で評価し、独立Expected・Review・Lock更新を経て新Parserへ切替。旧版が読めない新構文は別実装と独立比較を要求。A→B→Aで旧受理を自動復活させない。Load時Source読取は、Importや外部Providerを含む完全なatomic snapshotを意味しない。

### 33.3 Claimを同一試行で追跡し、増分の過不足を判定する

| 観測 | 最小Evidence列 | 禁止する昇格 |
| --- | --- | --- |
| Required/Declared | 独立Required Root、manifest byte ID、Source occurrence、Role/Grammar 宣言 | managed=parsed、自己申告 required=[]=完全集合 |
| Selected/Actual | Language/Operator契約・実Parser exact pin、推移Lock、実Parser入力・byte anchor | インストール済み=選択済み、選択済み=実消費 |
| Typed/Accepted | Semantic ID/Type/Facet/NULL、独立Expected/known mutant、Owner Acceptance、Revision | 同じ値/同じRole名=意味同値、CI Green=Owner受理 |
| Build/Consumer | Current Disclosure、実Builder image/argv/Target、actual input/Artifact、実WebView2/Host | Build Intent存在=実Build、2回Build=Stage1再入、旧Grant=現在Grant |

#2600のIncrementalではSource移動・内容変更・A→B→A、Operator/Parser/Generator pin更新、beforeから削除されたDependency edge、未選択Plugin、非出力Predicateを一因子ずつ比較する。Meaning再評価、Artifact再生成、Evidence再受入、Current Grant再検査を同一Cache Hitで代用しない。false reuseと不要な過剰失効を別に測る。

### 33.4 Studio・AI Harness・安全なWeb公開の受渡し

- Studio/CLI/SHO/SUI/AIには同じ受理済みMeaningから、損失を明示したread-only投影を渡す。Source編集は#2497/#2621/#1124の対象一意性・Writable span・base revision・Preview/Review/独立Reloadを満たす範囲のみ。Graph多重辺のUI表示から元Edge IDを推定しない。
- AI HarnessのSkill/Tool候補は`選択済み契約→実Operation API`に基づき生成する。使用可能なToolの提示はCurrent Grantや実呼出し資格ではなく、非公開Source/Expectedを勝手にLLMへ開示しない。個々のHarnessへ第二のSemantic Interpreterを実装しない。
- 現`cmd/tei-studio/main.go`の`StudioBridge`には`ExecuteCommand*`やSHO操作も登録され、local serverは127.0.0.1のPoCに限定。#4627のexported-method inventoryは公開面の差分検査であって認証・認可・開示の実保証ではない。#3421/#1043/#1824のHostに適切な実Policy/Resource隔離を委譲し、現Bridgeをそのまま共有Webへ公開しない。
- 開発サーバーのBuild/Git/DB/AI処理ではworkspace/branch/db alias/session/attempt/Principalの結合を**実Host/Execution**に置く。DSLの意味へOS raw Pathや認証情報を埋め込まない。Remoteから切断した際にlocal Builder/Providerへ黙ってfallbackしない。

### 33.5 追加の反証Case（既存#1180/#2514へ委譲、全件NOT RUN）

| ID | 一因子の差 | 独立に判別すること |
| --- | --- | --- |
| SD-T01 | 同Pin Source、Parser Providerロード順を反転 | pin一致実装だけを選択、重複は曖昧拒否 |
| SD-T02 | Grammar descriptorを定義、新`rule`未実装 | `unsupported`。黙ったGo/旧Parser fallbackなし |
| SD-T03 | 意味Eager依存A→B→Aとdeferred Graph Ref A↔B | 前者拒否、後者Refとして保持 |
| SD-T04 | Parser/Grammar改版、Source byte同じ／A→B→A | Old Acceptance/Review/Artifactの現在資格を自動復活しない |
| SD-T05 | 旧DSLと糖衣構文の値だけ一致、NULL/短絡Read footprint相違 | Value同値≠Evaluation同値。実Provider I/O未観測はunknown |
| SD-T06 | Direct Go/CLI/IPC/loopback HTTPを同Source・Revision・Host方針で比較 | 共通Failure/診断/Meaning同値を比較。未実装TransportはNOT RUN |
| SD-T07 | IPC/HTTP失敗、Provider側のCommit成否不明 | Timeout=RollbackではなくEffect unknown、無条件再送拒否 |
| SD-T08 | 15 exported Wails Bridge methodsをWeb公開 | Method inventory合格≠公開/認可/情報開示の資格 |
| SD-T09 | 未選択PluginやPrivate RoleをAI Skill候補に含める | Discovery・Current Disclosure・Grantを分離 |
| SD-T10 | Source以外のGrammar pinまたは削除依存辺だけ変更 | 正しい局所再評価と過剰失効を独立Expectedで測る |
| SD-T11 | Local server死活/Workspace ID/DB aliasが変化し旧UI返信が後着 | 新Sessionへ旧結果を表示せず、Resource ownershipを検査 |
| SD-T12 | Stage1はN0部品生成のみ、CI RunnerがN2/N3を起動 | #4583のN0限定成功は保持、B2/G4の自己再入は不成立 |

### 33.6 反映した優先順位と停止線

**P0-A** #4536の`fx.rate`同一Source・Revision実観測と、#988/#1018におけるReference Language Selection→製品Workspace固定LoaderのGap。新Meta Schema/Parser ABIは先行採用しない。

**P0-B** #2831/#4583のnon-Plugin Desktop BuildIntent/Builder→N0/N2/N3実工程→Stage1自身がStage2を構築→Windows WebView2受領。#4623/#4624の別PR/HEADの局所試験を一体PASSとみなさない。

**P1** #4359/#2621で旧Validationと低ノイズな構文・Markdown/GraphvizのSource-faithfulness/専門家読解/独立Expected、#3421/#1824でDirect/IPC/local HTTPの共通操作・p50/p95・プロセス死活・Web公開面を別検証。数値性能目標は測定後に決定。

**P2** #4544/#2600の生成器自己記述と増分再生成、#1124/SHO/SUI/AI Harnessへの複数Consumer投影・限定編集。いずれもP0 Desktop Self-buildの新Hard Dependencyにしない。

**状態**：本節は現Sourceと他チャット議論の整合を記述したDraft設計更新。新Product Grammar/Language Adapter、ローカル従属Server、IPC比較、実Windows/Go検証、Stage2、正式Owner Meaning AcceptanceはNOT RUN/NOT ADOPTED。#1119既存G0〜G4や独立Expected正本を変更しない。

<!-- tei-self-description-obligations-20261114 -->
## 34. 2026-11-14 DSL自己記述の次の接合：評価意味・Trait義務・検証義務・製品入口（設計・NOT RUN）

### 34.1 Grammar自己記述を「実行意味の自己承認」と混同しない

この節は、第31〜32節の固定Language/Role/実Parser/Host分離に、他チャットで進んだ[#4599](https://github.com/hat47x/tei-platform/pull/4599)（構文・振る舞い・Model of Computation・Source逆写像）、[#3278](https://github.com/hat47x/tei-platform/issues/3278)/[#3279](https://github.com/hat47x/tei-platform/issues/3279)（原子的Trait/実装義務）、[#4361](https://github.com/hat47x/tei-platform/issues/4361)（独立Expected）、[#2514](https://github.com/hat47x/tei-platform/issues/2514)（Claim別Conformance）、[#4515](https://github.com/hat47x/tei-platform/issues/4515)（Studio Subject Pin）を接続する。**新しいCore Meta Schema／Trait Resolver／Oracle Generator／State Engine／Build Runnerは設けない。**

| 自己記述で参照する対象 | 既存構造へ接続する内容 | 表現できたことから主張してはならないこと |
| --- | --- | --- |
| Source/Grammar | Language exact selection、syntax occurrence、quoted/UTF-8/span、糖衣表現と元byte、Role適用 | Sourceを描画できた＝実Parserが解釈した、またはMeaning受理された |
| Structural Meaning | Subject、Type/Facet、Identity、Relation多重性、Data Context、Rule/Operator契約 | Shape同一＝意味同値、非単射Projectionの安全な逆編集 |
| **Evaluation/Time** | 純粋計算と評価順序/短絡、NULL/欠損/未取得、State transition、Event order、時点・期間、deferred/eager依存 | 宣言したRuleだけで実実行順・取得の不存在・外部Effectを保証した |
| **Trait Obligation** | Atomic Trait Definition → Requirement/Binding → method（provided/generated/manual-required/external）→ Fulfillment → Conformance | Traitラベル＝機能提供済み、Provider自己申告＝Target合格、Conformance＝Host Grant |
| Test/Proof Obligation | Claim/Subject/Requirement/Source・版/独立Expectedの参照/実RunnerとObservation | 定義から自動生成したExpected＝独立Oracle、予定したテスト＝実行済み証拠 |
| Realization/Consumer | 選択済みPlugin/Generator/Builder、Target Profile、実消費Input/ArtifactSet、CLI/Studio/SHO | 実装候補・Artifact bytes一致＝現在実行/開示資格やセルフビルドG4 |

ここでの**Evaluation/Time**は領域ごとに必要なModel of Computationを区別するための*記述上の分類*であり、TEI Coreに共通Scheduler/State Machineを設置する提案ではない。業務Function、イベント駆動UI、ゲーム・ロボティクス等の異質Domainでも、構文面の糖衣ではなく**選択した評価契約**が同値性を規定する。

### 34.2 「必要なテストを導出する」ことと「正解値を作る」ことを分離

自己記述されたType/Role/Operator/Trait/Targetから、検査が必要な項目を列挙することは有用。ただし、期待する結果まで実装候補から自動生成すると同じ誤りを共有してしまう。既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)のScenario/独立Expectedを唯一の正本とする。

**最小検収票（新共有Schemaではない）**：次の項目を既存記録への参照として一行ずつ結ぶ。

- **Target**：固定Workspace/Subject/Role/Source occurrence/Meaning Revision（同一IDでも別Workspace・旧Sourceなら別対象）
- **Obligation**：必要Source/Scope/Completeness、型・Facet・Evaluation/Time・Trait要求・未選択Provider、対象Target/Consumer
- **Independent Expected**：事前に定めた基準と根拠、正負・既知Mutant、必要Caseの集合、未実装/unknownの扱い
- **Execution**：実Parser/Interpreter/Provider/Generator/Builder/Consumer、exact Implementation/Toolchain/Attempt/actual consumed bytes
- **Assessment**：各Caseのtested/untested/unsupported/failed/stale、Claimへの充足、Observed Result、Owner Meaning Acceptance/Current Authorityの別判定

Rule宣言から`quantity > 0`の正常系・ゼロ・負・NULL等の**検査論点**を列挙できても、採用すべき丸め・NULL・時刻・空集合意味を自動決定してはならない。未決事項は`unresolved`としてOwnerの既存レビューへ送る。手動で定められた独立Expectedと既知Mutantで判別力が成立した部分だけ資格の根拠とする。

### 34.3 直近Product入口は局所Parser候補を「完全World」にしない

[#4405](https://github.com/hat47x/tei-platform/pull/4405)には、低ノイズ`rule`の限定Parser/Lowering、既存`semantic.Validation`とEvaluatorによるGoテスト、Source Anchorと局所Formatterの実装候補がある。**PRは未merge**、`workspace.Load`の正式Language選択と通常Source保存/Studio編集は未接続。[#4607](https://github.com/hat47x/tei-platform/pull/4607)は#4405依存の積上げDraftで、独立Expected目録/Case数の差を検査する方向。旧HEADのGo PASSから積上げHEADの合格を推定しない。

**最初の製品受入は一つの既存Validation Ruleに限定する**：

1. **S0 Coverage**：[#4361](https://github.com/hat47x/tei-platform/issues/4361)のSF-A〜D／EX-01〜09等の独立Expectedと、実Go TestがどのCaseを実際に読んだかの台帳を突合する。未消費のExpectedを`PASS`と集計しない。SF-DはRule identity未宣言なので、`check ... with std.op.positive@1`からRule IDを暗黙生成せず`NOT ESTABLISHED`。
2. **S1 Product Boundary**：新`rule`のParseが構文候補を部分生成しても、Workspaceに重複ID/欠落Source/未知pin/部分Loweringがあれば**完全なWorldとして受理・公開しない**。診断・元SourceはDraftとして残してよい。旧新ファイル間の重複IDは順序で選択しない。#4359/#988/#1018の所有境界。
3. **S2 Evaluation**：量が正かのような純粋Validationを固定Evaluatorで評価し、`satisfied/not-satisfied/error/unknown`、完全空集合/未取得、短絡・潜在Requiredと実Read Footprintを分離。実Provider Readがない試験を実取得/非取得の証拠としない。#988 EQ0〜EQ3を再利用。
4. **S3 Source Fidelity**：正常な局所Formatter候補があっても通常Save Writerではない。base Revision/選択Occurrence/元Syntax/非対象byte/Role anchorを照合してPreview Diff→明示Apply→独立Reloadする。no-opはzero-write。曖昧・stale・非可逆Projectionはread-only/Review。
5. **S4 Independent Consumers**：同じAccepted RuleをCLI InspectとStudio Inspector/SHOから参照し、`Subject Pin`/Current Disclosure/遅着拒否、実Reader/Consumerの差を記録。Studio側表示だけではOwner Meaning変更の資格を得ない。

S0〜S4は新たなCritical-Path Gateではなく、#4359/#4361/#4515/#2514の既存工程の**実装可能な最初の範囲**。#4536の`fx.rate` Role S0と#4583のDesktop B1-B→B2→B3は引き続き並走する。

### 34.4 Trait・時間規則とCompiler/Generatorの接続条件

Trait Definitionからの**実装義務は拘束力を持つ**。例えば`manual-required`のmemberが欠ければ`unfulfilled`、対応Providerがなく読めていなければ`unknown/not-loaded`、宣言された実装があっても未検証なら`provided-but-unverified`、Targetの独立試験が成立して初めてそのScopeの`conformance-observed`。開発時FulfillmentはRuntime Host Grant/業務受理と別。

複数Traitの合成順は、要求集合の合成として順序非依存を基本とするが、**副作用のあるOperator/Hookの実行順を勝手に可換とみなさない**。Trait A+Bを同一Targetへ実現するとき、要求するFunction/Plugin/Implementation/ABI/Target/Effectの互換性を別に確認し、競合は#3278/#3279/#951へ返す。

時間・イベント系のDSLを自己記述する場合も、正しさは`same terminal value`のみではない。State変更の因果、Event順序、重複と再送、異周期のCheckpoint、NULL・decimal roundingの位相、HostでCommitした後のReceipt/Unknownを必要に応じてClaimへ含める。モデルごとのModel of Computationを明示し、純粋なFunctionやValidatorに共通のEvent Runtimeを強制しない。実Provider/Host/Targetの効果資格は#1129/#1174/#1121、Generator選抜は#4544へ委譲。

### 34.5 追加する反証と期待Claim（提案・今回新規NOT RUN）

| Case | 一つの変更・故障 | 合格の判別条件 |
| --- | --- | --- |
| SD-O01 | Ruleの表層を変え、結果/IDは同じだがOperator/NULL policyを変更 | 構文同値と評価意味同値は別。IDや値一致だけではPASS不可 |
| SD-O02 | S0 JSONにExpected Case追加、Go Testはまだ未消費 | Required Test件数/Consumed件数を分けて未検証を明示 |
| SD-O03 | SF-D表層にRule identityを宣言しない | 名前・行順・位置から補完せずMeaning ID同値を未確立とする |
| SD-O04 | 新`rule`候補が一部有効でも、同Workspaceに旧構文同IDと不正Ruleが混在 | Diagnostic保持可、World完全受理/Build/Consumer公開は禁止 |
| SD-O05 | 同じResultでも短絡が異なりsecret/別Providerを先読みする | Valueのみ一致、Evaluation/Read/Disclosure一致を主張しない |
| SD-O06 | Trait`manual-required`が宣言され実装1 member欠落、またはProvider未ロード | unfulfilled/unknown。注記に縮退させず誤PASSを拒否 |
| SD-O07 | Traitの実装は`generated`、Generator実装だけ変更・旧Artifact再利用 | Semantic同一でもArtifact/Evidence再資格を別に判定 |
| SD-O08 | 同じ状態最終値、Event順/重複/Checkpoint/時点が異なる | 選択したModel of Computationに応じた独立Expectedが必要 |
| SD-O09 | 原Sourceの同じ`role` optionがWriter未対応、UIだけ編集可能 | UI Draft/PreviewとMeaning変更を区別し、zero-writeで停止 |
| SD-O10 | 一つのSource RevisionをStudio/AIで非同期表示中にScope/Grantのみ失効 | Pin intentは保持、旧表示/AI disclosureの現在資格は別判定 |
| SD-O11 | 選択されたGenerator Bに対して実BuilderはA/古いBundleを消費 | Typed MeaningやテストPASSとは別にBuild/Consumerの不一致をFAIL |
| SD-O12 | テスト義務をAIが自動列挙し、Expectedも同じ候補から作る | 検証義務の提案は許可、独立Oracleの資格は不成立 |

**これらは既存のEX/DTQ/DSL-I/TR/TC/BD/PINケースの対応表であり、新しいFixtureの第二正本ではない。** 重複するCaseは新しいテストを書かず既存#1180/#2514へ参照付けする。実装時の完了条件は、反例が本当に実Reader/Executorのどの境界まで到達したかを毎Caseで明示すること。

### 34.6 既存計画へ組み込む順序とPR境界

| 優先 | 最小差分の単位 | 受入／担当 |
| --- | --- | --- |
| **P0（DSL局所）** | #4361のExpected／Case目録と実Go消費を同一固定HEADで照合。SF-D未ID・NULL/empty/missing/unknown・重複を検査 | #4359/#4361/#2514、既存#4405/#4607を再利用。新Parser/第二Expectedを作らない |
| **P0（Role）** | #4536の`fx.rate`同一Source/Required/Role/Domain Reader S0 | #2620/#988。新汎用Role InterpreterはGap確認まで作らない |
| **P0（Studio Build）** | #4583 B1-B→B2→B3。non-Plugin Desktop実Builder/Stage2実Process/実Windows Consumerを同一Attemptで接合 | #2831/#1824。DSL新構文/新Traitを先行Hard Gateにしない |
| **P1** | 新Rule Product入口のfail-closed、Source局所Patch/no-op、Studio固定対象/後着を一Ruleで検証 | #4359/#4366/#1124/#4515/#2497、実適用・Meaning受理を別判定 |
| **P1（Trait）** | #3279原子Traitの`manual-required`/`generated`で実装義務・Target独立Conformanceを一Provider/一Consumerへ | #951/#3278/#3279、既存#1180/#2514。新Trait Registryなし |
| **P2** | 状態遷移/イベント系の異質Domain、生成AI/Test Obligation自動提案、複数Target/Provider・増分影響比較 | #4599/#4193/#4544/#2600。新Core Scheduler/Host/Validatorなし |

**合格の上限**：構造を読めた・構文候補を得た・意味が評価できた・Traitが履行された・独立Expectedを実消費した・OwnerがMeaningを受理した・生成物が実Consumerで使用された、をそれぞれ別Claimとして保持する。`#4405の局所GoテストPASS`を`Workspace新DSL正式採用`に、`#3279の計画`を`Trait Runtime製品化`に、`#4583 B0/N0`を`Stage2 Self-build完了`に読み替えない。

**状態**：#4541の既存設計への追補・関連Issueの引継ぎのみ。新Go/CLI/Node/Windows/DB実走、Trait Fulfillment実装、Source Writer、Product新Rule Workspace、Owner意味受理、Stage2/G4は今回NOT RUN / NOT ADOPTED。

<!-- tei-self-description-change-qualification-20261114 -->
## 35. 2026-11-14 自己記述DSLの版互換・安全な編集・DBとStudioの時点資格を接続（計画／NOT RUN）

### 35.1 今回の差分：構文が読めることと、変更できることの間の「時点」を明示

第31〜33節の有限Bootstrap／Role／Trait／独立Expectedに対し、Studio/Web・AI Harness、SHO/SUI文書、DB Workbench、Native SQL、データ/スキーマ移行、Desktopセルフビルドから受け取る**変更時の再資格化**を接合する。既存[#4367](https://github.com/hat47x/tei-platform/issues/4367)形式互換、[#4366](https://github.com/hat47x/tei-platform/issues/4366)zero-write、[#2497](https://github.com/hat47x/tei-platform/issues/2497)Projection逆写像、[#4515](https://github.com/hat47x/tei-platform/issues/4515)Subject Pin、[#4496](https://github.com/hat47x/tei-platform/issues/4496)Data Workbench、[#2514](https://github.com/hat47x/tei-platform/issues/2514)Expected、[#1163](https://github.com/hat47x/tei-platform/issues/1163)Evidenceに引き渡す。**新しいSource Writer／Transaction Coordinator／Policy Engine／Migration Engineを作らない**。

- **形式可読**：選択済みParserが旧/新表層を読めること。
- **意味互換**：同じSubject/Role/Operator/型/NULL・空集合/評価時点/Scopeのもとで、独立Expectedから意味の保持が判定できること。
- **変更可能**：一意なWritable Source occurrenceまたはDBの実行可能な対象Key+Versionを持ち、競合・損失・権限を実操作に束縛できること。
- **現在利用可**：対象・Parser/Provider/Generator/Hostの現在の資格が実Consumer時点で成立すること。

これらは直線的な単一`PASS`ではない。同じ意味を読めても元Sourceへの安全な逆写像が不明ならread-only。局所編集成功でも出力Artifactの現行資格、現在の開示資格やCommit結果を自動承認しない。

### 35.2 形式版と意味契約の直交性（版選定はOwner判断を維持）

実`internal/formatversion/formatversion.go`は、Definition formatを中央表現`Document/Element/Attribute`へDecode/Encodeする既存境界で、属性の`Absent/Empty/Value`を区別し、同一版変換identity、要素単位の損失診断、未知版の全体拒否を要求する。これらの**Source形式上の三値**は、SQLの`NULL`／未取得／非開示と同じ分類ではない。異なる意味領域を同じenumへ安易に統合しない。

[#4367](https://github.com/hat47x/tei-platform/issues/4367)の候補C1（Workspace formatVersionを明示更新）/C2（Language Contract pinで新構文を選択）は**未決定**。C3（版未宣言の自動併存）は黙った再解釈のため推奨されない。**本節ではC1/C2を選ばない**。どちらでも必要な互換確認：

| 軸 | 固定・比較内容 | 禁止する推論 |
| --- | --- | --- |
| 形式版 | Workspace formatVersion、内包Semantic header、Codec、旧new構文の受理条件 | Format一致＝同じLanguage実装／新`rule`を旧版で自動解釈 |
| Language pin | Parser契約・実Implementation・選択経路・Toolchainと選択時Source | 先頭で見つかったPlugin／latest Parserが適格 |
| 意味版 | Semantic Role/Operator/Facet/Requirements、NULL/decimal/grain/Time、独立Expected | 同じSource byte/Subject ID/Value＝Meaning同値 |
| Projection版 | Markdown/Graph/Tree/SHO/StudioのReader、lossとinvertibility、原文EOL/BOM | 見た目の一致＝Raw byte一致、非単射View＝更新対象一意 |
| Realization | Target/Generator/Builder、実Artifact/実Input、Host/Provider ABI | 以前のArtifact PASS＝現在のRunner/Grant資格 |

現mainでは`workspace.Load`のmanifest/実読取byteが区別され、`*.tei.md`管理rootの正式Parserは未束縛なら拒否される。SHOでMarkdown草稿を保存できることと、Product意味Sourceとして`*.tei.md`を採用できることは別。旧版のSource→新Codecの変換は、原文損失/Element単位の診断と**明示操作**なしに自動上書きしない。異なる版のSemantic Parse成功を「自動Migrated」と呼ばない。

### 35.3 変更操作は五つの観測点で検収（新State Machine/APIではない）

Studio／AIがSourceまたはDB Rowの編集候補を作るとき、次の**同一Operation Attemptに対する監査・検収ポイント**を既存Operation/SourceIndex/Host/Effect Receiptに参照付けする。これは共通Application APIに巨大な共通Envelopeや新Coordinatorを追加する仕様ではない。

| 時点 | Source変更の場合 | DB/Provider作用の場合 | 観測しない限り昇格できない資格 |
| --- | --- | --- | --- |
| **T0 Preview** | 元Source byte/occurrence/selected Subject/base revision、差分・非対象byte、原糖衣保持 | Native SQL/Rowset/Selection、実Row identity・row-version・Pending Changes、Query/Read Scope | 表示だけで「編集対象が一意」としない |
| **T1 Resolve** | 現Workspace/Manifest/Language pin・対象Occurrence/Source span・Read/Requiredを再解決 | 実Provider/DB alias/Instance、Query/dialect/Bind/Selected Key+Version、Grantの出所 | CandidateのProvider名・UI label・SQL row番号をIdentityにしない |
| **T2 Admit** | Apply直前にbase byte/RevisionのCAS、Meaning/Rule/独立Expected、対象範囲とWritable判定 | Effect直前のCurrent Grant/Scope/Row version/Schema drift/Operation id/再送条件 | T0時点の成功・旧GrantでApplyを許可しない |
| **T3 Commit** | 実際に書いたSource byte/identity・Conflict/no-op zero-write・書込み後Revision、途中失敗 | Providerの実Commit/拒否/部分効果/operation identity、Receiptと不確定状態 | API応答`OK`や通信成功＝持続確定とはしない |
| **T4 Observe** | 独立再読取→Parse/Source Index/Meaningと差分の照合、Studio/SHO/SUIの受領 | 独立Row Read/履歴Provenance/Consumer receipt、実公開Policy/見える範囲 | 旧キャッシュやClient表示だけで実保存・更新完了としない |

Source editとDB Updateの**物理Atomicity/rollback保証はProvider/FSの実能力次第**であり、五時点に区切るだけでは保証されない。部分失敗/response lostなら`effect unknown`を保持し、同じOperation Identityで既存の適格Receipt Lookup/独立Readを優先。無条件Retryを認めない。Source/DB両方を変える操作のall-or-nothingは別の製品要件で、共通のTransaction Managerをここに導入しない。

### 35.4 Source/Subject/RowとAI文脈のIdentityを混同しない

- **Source**：Stable Semantic ID、実Source occurrence（file/span/raw byte）、Workspace manifest Identity、Source Revision、読み込まれたRoot/Plugin/Import closureは別。`source-index`のTrace参照0件やDisplay labelから不存在・対象一意を主張しない。選択Intentは`#4515`のSubject Pinに保持できても**Current Grant・Source/Meaningの現在性**は自動復元しない。
- **Row/DB**：業務membership identity、業務Key、実Physical PK、record-version、query Selection、DB Instance/Aliasを混同しない。実Read後のJOIN/aggregate/virtual Key/partial Rowsetは表示できても安全な逆Update対象とは限らず、User/AIがSQL表示セルを指しただけでDML適用しない。Source意味モデルとDB schema/historyを別記録する。
- **AI/SHO/SUI**：Editor selection/SHO span/SUI Card/Graph描画edgeは**参照意図**であって自動的なSource writable identityではない。Graph同ラベル多重辺、説明文の同文字列別Occurrence、SHO/Markdown OS間CRLF変換を情報損失として検査。Candidateが元Source/Roleを一意に逆写像できなければPreviewとread-onlyで停止。許可を失った場合は既描画DOM/ARIA・AI payload/Tool ContextもCurrent Disclosureと別に再検査する。
- **時間的有効性**：`reference/tei-studio-workbench/responses.ts`の`responseScope`は**UI返信順序**を管理するのみであり、Source/Grant/Policyの変更検知・古いDOM消去・Host authorizationではない。T0〜T4のSource/Grantの更新観測がない場合、即時失効を保証せず`unknown`とする。観測された失効後に旧Replyを新ContentとしてPublishすることは拒否する。

### 35.5 Native SQL・型付きQueryの限定成果と次の接合

[#4496](https://github.com/hat47x/tei-platform/issues/4496)のNative SQL→選択→保留差分→単一Row CAS→実再読取を既存Ownerとして維持。Native SQLはDB方言・NULL・JOIN多重度・order・Provider Read Scopeを含み、TEI標準Query候補への変換を**自動意味同値の保証**としない。複雑集計をNativeに残す選択を許容し、DB clientとしてのStudioの実用性を阻害しない。

現[#4631](https://github.com/hat47x/tei-platform/pull/4631)の積上げDraftは、宣言済みBrowse Queryの`std.datetime`に限る厳格な型検査を既存共通Executor到達前で実行し、欠損/型違い/NULL等を拒否する限定RA-1。PR記載の同一HEAD専用Go Workflow成功は**型付き入力前置検査**の資格であり、隔離PostgreSQLからのactual Row Read、Provider/Native二Consumer、実DB履歴・更新資格、Owner意味受理の成功とは別。今後のS0実Read→S1固定Selection→S2 Pending Delta→S3単一Row CAS/Receipt→S4 Studio/CLI/Harnessの受領は#4496/#2586/#2500/#1174へ渡し、DSL Meta Parser完了をHard Gateにしない。

Migration/Historyでは、**履歴がSource/旧DBに存在することと新Targetに再現したこと**、業務IDとrecord-version、schemaの過去状態/現状態、old Reader/Writer互換を分離。欠けた過去を便宜上生成しない。`History unknown`や`DDL drift`はApply直前に停止。移行は実隔離DBの独立Readerでold/new as-ofを照合できた範囲のみ限定PASSとする。

### 35.6 独立反例（SD-C01〜12：既存OwnerのCaseへ参照対応、新テスト未実行）

| Case | 変更・故障の一因子 | 独立Expected／停止線 |
| --- | --- | --- |
| SD-C01 | 同Source/VersionだがLanguage pin/実Parser A→B、またはOperator ABI変更 | 形式Reader PASSと意味同値・実Parser選択の資格を分離 |
| SD-C02 | 旧Validationと新Rule同ID、どちらか一方だけ旧Version | 重複・Unsupportedを拒否、先勝ち/後勝ち・自動改版なし |
| SD-C03 | Format Codecが`Absent`と`Empty`を潰す、または`NULL`へ無根拠対応 | Element損失診断。Source presenceとDB NULLは別 |
| SD-C04 | 空のno-op Saveや別OriginのLF→CRLF/BOM変換 | byte不変・zero-write、明示Patch以外のformatter side effectを拒否 |
| SD-C05 | Source A→B→Aで同span/IDへ遅着AI Patch | base version/byte/manifest/Pinを照合。旧Intentを暗黙再資格化しない |
| SD-C06 | Graph/SHO/KJ Viewが異なるSource occurrenceを同Labelに潰す | non-injective逆写像の自動Applyはunsupported/read-only |
| SD-C07 | Query Resultの行番号は同じだが実DB alias/PK/row versionが変化 | Preview→Admit時にRow CAS/Resourceを再解決、別対象へretarget禁止 |
| SD-C08 | JOIN/aggregate/partial/hidden Rowsetから一つのセル編集を要求 | 閲覧可と更新可能を分離、完全集合や実Key未確認ではDMLなし |
| SD-C09 | Snapshot一致でもGrant/Schema/Provider ImplementationがT2直前に失効 | Preview PASSからApply許可を推定せず拒否/unknown |
| SD-C10 | Commit後HTTP/IPC Reply紛失、Rowは実更新済みか不明 | 無条件再送せずOperation idとReceipt Lookup/独立Readで再確認 |
| SD-C11 | Source/Meaningは一致、旧履歴Sourceなしで新DB Historyを補填しようとする | 「過去不明」を維持。業務IDと履歴版を分けてas-of確認 |
| SD-C12 | Stage1生成成功後にLanguage/Generator/Builder pinか実N2 dependency変更 | Source/Meaning資格とArtifact/実Consumer再Build資格を独立失効。B2/G4偽PASS拒否 |

既存#4366 F、#4367 C、#2497 MP、#4515 PIN、#4496 WCE、#2514 Q、#2600 DI、#4583 BDを対応させる。新Test Runner・Case SSOT・全体Permission Engineは作らない。未実行/実Consumer未到達のケースは`NOT RUN`/`unknown`。

### 35.7 計画に組み込む優先順・実装判断

| 優先 | 成熟した受入条件の引渡し | Owner |
| --- | --- | --- |
| **P0主線** | non-Plugin Desktop Build B1-B/C→Stage1実Builder→Stage2→Windows実WebView2受領。実Source/Builder/Artifact/Headが一つのAttemptでつながるか | #2831/#4583、既存#1119 Gate。不必要なDSL移行を新Hard Gateにしない |
| **P0並走** | 旧Rule/新RuleのS0独立Expected・Case消費、旧/新FormatとLanguage pinの**版未採用の互換性票**、Sourceの無変更Save zero-writeと失敗原子性 | #4361/#4366/#4367/#4359/#2514。既存#4405/#4607を再利用 |
| **P0並走** | `fx.rate` Role S0でSource/Role/必要Reader/実消費の同一Subject束縛 | #4536/#2620/#988 |
| **P1** | Read-only Subject PinとStudio/SHO/AI/Graph投影のSource/Grant失効、T0〜T4の条件付きPatch/独立再Parse | #4515/#1124/#2497/#2621/#2516。安全な単一Occurrenceが先 |
| **P1** | Typed Query`std.datetime`の既存限定検査を、実Provider Row Read→Key/Version Pin→一行CAS/Receipt/独立Readへ接続 | #4631/#4496/#2586/#2500/#1174。実DB入場は別 |
| **P2** | DSL/Grammar改版×Target Generator×History migration×Incrementalの正しい再資格化・元Reader/Writer互換、SaaS multi-Workspace/DB隔離 | #2600/#4544/#2497/#2892/#4125。Source/DB履歴を捏造しない |

**今回の事実／資格**：Sourceの現Go `formatversion`中央変換・`workspace.Load`実Reader・`responses.ts`表示順序、既存#4366/#4367/#4496の計画、#4631の限定Go実装報告を照合して本Draftを更新する。現Productの新`rule`/`*.tei.md`全体導入、Source Writer/Studio条件付き実Apply、Native SQL→実DB Write/History Migration、Stage2 Desktop、Current Host Grantの新E2Eは本節では**NOT RUN/NOT ADOPTED**。現行契約を超えるMigration/Schema/Execution権限はOwner判断まで付与しない。

<!-- tei-self-description-single-attempt-20261114 -->
## 36. 2026-11-14 自己記述からStudio実受領までの最小実証票と実行配置の独立（計画と限定CI資格）

### 36.1 今回追加する判断：自己記述に必要なのは「定義の再帰」ではなく「選択・実消費の証拠連鎖」

本節は第31〜34節の抽象境界を、[#4536](https://github.com/hat47x/tei-platform/issues/4536) Role S0、[#4359](https://github.com/hat47x/tei-platform/issues/4359)/[#4405](https://github.com/hat47x/tei-platform/pull/4405) DSL第一規則、[#4607](https://github.com/hat47x/tei-platform/pull/4607)/[#4608](https://github.com/hat47x/tei-platform/pull/4608) 独立Expected/実Read Demand、[#4634](https://github.com/hat47x/tei-platform/pull/4634) Build選択の統合PR、[#4583](https://github.com/hat47x/tei-platform/issues/4583) Desktop Self-build、[#4635](https://github.com/hat47x/tei-platform/issues/4635) Studio配置4候補に基づく**実装可能な検収票**へ落とす。

目標は「Grammar/Role/Generatorの定義体が標準データとして保存され、固定した選択を通じて実Interpreter/Generator/Builderに実際に利用されたことを、独立Expectedと同一Source/Attemptで確かめる」。記述できたこと、自分で自分を解釈したこと、自分が自分をビルドしたことを同一の`self-describing`合格にしない。**新しいMeta Parser／統一Receipt Engine／第二Meaning Storeは導入しない。**

### 36.2 具体的な縦断ケース：独立した二つのSemantic対象と一つのStudio Consumerをつなぐ

| Slice | 固定する実対象・入口 | 最初の観測／停止線 | 使用する既存Owner |
| --- | --- | --- | --- |
| **R0 Role** | 実Workspaceの`fx.rate`と選択されたRole宣言 | 実Source byte/manifest/root→Parsed/Anchored→Required/Consumed→Domain Readerを同一Snapshotで照合。候補が自己申告する`required=[]`は証拠にしない | #4536/#2620。旧Role Referenceは再実装しない |
| **R1 Validation** | 既存`sales.order_line.quantity_positive`の旧`validation`表層と新`rule`候補（別版・別Fixtureで検証） | Typed `semantic.Validation`、NULL/欠損・評価結果、Scope、Source位置、Role/Operator契約、暗黙Rule ID禁止を比較。新構文未選択ならProduct Loadでは拒否 | #4359/#4361/#988/#4405 |
| **R2 Evaluation Read** | `validationeval.Source.Number(attribute)`と`RelationKeys(relation,attribute)`を固定Probeへ | 同結果値でも**要求した対象・順序・回数**を確認。Probe呼出し≠実DB行/物理Provider read／short-circuit完全証明 | #4608/#2586/#2514 |
| **R3 Studio Read** | 既存`InspectSubject`、生成Inspector TS、Workbench/Wails WebView2 | Subject/Workspace/Source Revision・実Contract digest・実JS受領・Current Disclosure・新旧返信を別観測。Client描画ID/Subject PinをMeaning IDの証拠にしない | #4572/#4579/#4587/#4515/#1824 |
| **R4 Build Selection** | BuildIntentのSource/Builder/Deps宣言→Resolved Builder→実子process image | 契約/選択/起動前digestが同一checkoutで検査された範囲のみ合格。全Targetとread-time input closureは別 | #4623/#4624/#4634/#4583 |
| **R5 Product Self-build** | 実Non-Plugin StudioのN0 Inspector TS→N1 Go/TS→N2 esbuild→N3 Go/Wails→実Windows WebView2 | 各工程の`actual consumed`と生成Stage1 imageによるStage2起動を同一Attemptに固定し、Stage2 exe自体が受領されて初めてB2/B3。CI Runnerによる別build成功は不可 | #2831/#4583/#2514 |

**接合の正しい順番**：R0とR1/R2を独立にS0/P0で進め、R3は現Desktopの同一HEAD限定成功を保持。R4を既存Build選択に接続してR5の不足を埋める。異なるFixtureのR0とR1や、別PRのR2とR3とR4を**一つの自動受理済み製品Trialと称しない**。共通検収票は既存Source Index/Build Receipt/Scenarioを参照し、観測できない欄を`unknown`とする。

### 36.3 統合PRの最新CIを正確に反映し、次の断線を狭くする

2026-11-14現時点に以下を直接確認した。詳細な固定CI IDはそのPR・既存Ownerの証拠を参照する。

1. **[#4623](https://github.com/hat47x/tei-platform/pull/4623) exact HEAD `f1e219a25976946bcc8a19ef57f5490333ec8a84`**：GitHub ActionsのPR Workflowが**8/8 completed/success**。既存`tei self-build`が明示`-bind-resolved-builder`から`Plan.Builder.ArtifactDigest`と実Child SHAを起動前に照合し、Selected B/Actual Aを副作用起動前に拒否する**Plugin主体の限定結線**に対するCI。
2. **[#4634](https://github.com/hat47x/tei-platform/pull/4634) exact HEAD `653d0d9a1d0125631aec4379550d2bce20364207`**：このTurnで`fetch_commit_workflow_runs`から**8/8 PR Workflow completed/success**を直接確認。Self-build workflow `43548771542`、Repository Health `43548771555`もsuccess。旧PR本文の`統合HEADのCI結果未確認`は照合時点の履歴であり、現在は**同一HEADの限定Go/CI検証資格が成立**。#4624の`BuildIntent宣言→Resolver応答の拒否`と#4623の`Resolved Builder→実Child起動前Pin`の交差影響を同Checkoutで試験した範囲に限定。
3. **[#4608](https://github.com/hat47x/tei-platform/pull/4608) HEAD `6a49b12069c8ca18af76ecc7ad93b9c9a6547811`**：`Number`/`RelationKeys`のRead Demandを観測する一テストファイルの積上げDraft。取得できたWorkflow `43410961578`はIssue-to-Design dogfood 1件のみsuccess。これを新Go Probeテストの全CI PASS、Sibling #4607と同一HEAD、実Provider read合格へ昇格しない。
4. **[#4587](https://github.com/hat47x/tei-platform/pull/4587)**：生成InspectorとWindows WebView2を同一HEADで接続した既存H1/B0/N0の限定CI成功を参照する。[#4634]のBuildIntent→Child Pin成功を合算して**Studio B2/B3**を成立させない。

**次の一辺（B1-B/C）**：正式Non-Plugin Desktop SubjectのSource/Builderを、現在のPlugin主体`BuildIntent`で虚偽のPluginへ化けさせず、既存`Build Execution/ArtifactSet`の単位で**N0→N2の実TS消費、N2→N3のJS embed入力、N3実Go/Wails toolchain**を表現して観測する。選択時digest・OS loader read時byte・Transitive deps/Node module/Go embed/OS tagを同一の検査で証明したことにしない。#4634の限定PASSを保持したまま#4583が実Consumerまで結線する。

### 36.4 Studio配置4案でも同じ自己記述Meaningを使用する

[#4635](https://github.com/hat47x/tei-platform/issues/4635)で明示された四案を使い、**DSL Semantic/Operation契約の変更を必要としないか**を配置比較の第一条件とする。

| 配置 | 配布とプロセス境界 | 自己記述側の受入で変化してはいけない内容 |
| --- | --- | --- |
| **A Native** | Wails UIとGo Serviceが同一Process | Language/Role/Operator固定pin、Workspace/Subject/Result/Failure/Source診断 |
| **B0 Self-spawn** | 同じGUI実行fileからWorker子Processを起動＋local IPC。**一ファイル配布と二Go Runtime/二memory spaceは両立しうる** | 選択Language/実Readerの意味、対象・Resultを維持。Process image/argv/peer/parent-child/停止・更新は新たな実行証拠 |
| **B1 Wails Server HTTP/WS** | 別`-tags server` Wails Server artifactの子Processを起動 | 同じOperation型と失敗分類。Server Host/URL/WSとWeb公開面の権限/秘密開示は別 |
| **B2 Wails Server Pipe/UDS** | 別Server artifact＋Windows Named Pipe／Unix Domain Socket（OS依存） | 同じOperation型。JSがpipeに直接触れる前提なし。Native Bridge→薄いGo IPC Client→Child Serviceで接続 |

A/B0/B1/B2は**配置方式の比較用識別子**であり、#4583の**DesktopセルフビルドB0/B1/B2/B3**とは無関係。同じ記号を進捗欄に混在させない。正式採用は未決で、現実のNative Desktop/Go単一バイナリ配布を基準にする。

同Source・同Operation・同Host方針のread-only`ListWorkspaces/ValidateWorkspace/InspectSubject`について、Semantic結果・Source/Workspace Identity/diagnosticsの同値を比較する。数百byte RPC、数十KB一覧、MB級Graph、長時間Build/進捗を別系列として、p50/p95/p99、起動・初回描画・合計メモリ・CPU・serialize・子Process障害/再接続を**実測**しない限り速度優位を宣言しない。B0のself-spawnは**Wails Server Buildを自動利用したことにならない**。

安全性：子Process peer本人性/endpoint専有/ACL、version handshake、古いReply、Parent crash/orphan、同exe更新競合、Build/DB/AI Effect unknown、未保存Editor Buffer/Pin、Wails Server 15 exported methodsと実Web公開権限の分離。Current Grant再確認前に新Sessionへ旧結果を流さない。remote通信断でlocalへ無断fallback／作用不確定のblind retryをしない。多ユーザー公開・SaaS isolationは#3421/#1043/#4635が別Owner。

### 36.5 優先作業と独立負例（旧Caseを再利用、新Test SSOTなし）

| 優先 | 薄い実装・実証 | 必ず分離する境界 |
| --- | --- | --- |
| **P0 Role** | #4536 S0a/b/c `fx.rate`の実Workspace/Role宣言/Required closure/Domain Reader/独立Expectedを1 Subjectで接続。次に旧`semantic.Validation`を第二Subjectとして比較 | Sourceに見えるRole＝実Reader消費／意味受理ではない。新Ruleを依存条件にしない |
| **P0 DSL** | #4405の`rule`候補、#4607 Expected JSON消費、#4608 Read Demandを**ひとつの積上げHEAD**で試験し、SF-D IDなし/旧新同ID/NULL/partial/fail-closedを検査 | sibling Draft別HEADのCI成功を足さない。Probe要求≠実DB read、完全なSource closureでもない |
| **P0 Build** | #4634の限定統合CI成功を基点に、#4583正式Non-Plugin BuildExecution→Stage1→Stage2→Windows WebView2を接続 | selected/actual child/actual N0 N2 N3/actual consumerを一Attemptで結ぶ。外部CI二回Buildを再帰成功としない |
| **P1 Studio** | #4635 A/B0/B1/B2を同一Fixture/Operationで順に比較し、Native BridgeとHost Disclosureを維持 | 配置比較をP0 Self-buildのHard Gateにしない。HTTP vs Named Pipeは測定後判断 |
| **P2 役割/Generator** | #4544の実Generator選択と自己記述可能なContract/Intentの局所実証、#2600局所再利用、Studio/AI/SHO/SUI限定Projection | 履歴Evidence/Artifact Byte/Owner Meaning/Current Grantを自動昇格しない |

独立反証の最小再利用群：#4536の`SD-S0-01/02/05/06`、#4361の`EX`/`SF`、#4608の誤Number/Relation要求、#4583`BD-03〜06`、#4635のChild crash/peer/version/ACL、#4515の異Workspace/遅着`PIN`、#2514のEvidential monotonicity、#2600のdeleted edge/ABA。1つのCaseに対する`declared / selected / observed demanded / actual consumed / verified / current qualified / consumer received`を一枚で比較し、観測外は`unknown`。新Test Runner/Registry/Authorityは不要。

**状態**：本`35は既存Source・Issue・PR・固定Commitに基づく計画反映。#4634の8/8 successはGitHub Actionsにある**既存CIの直接確認**であり、今回新しいGo/Windowsテストを実行したのではない。#4608のGo Probe実行、#4634の正式main merge、Non-Plugin Studio Builder全工程、Windows Stage2、A/B0/B1/B2通信性能・障害試験、正式Grammar/Role/Owner受理は**NOT RUN / NOT ADOPTED**。

<!-- tei-self-description-product-witness-20261114 -->
## 37. 2026-11-14 自己記述の製品受入：宣言・選抜・実行・実読取・Consumer受領を分ける（横断統合）

### 37.1 追加の判断：自己記述の完成条件は「再帰的に書けること」ではなく「実消費の証拠連鎖」

第31〜35節の境界に、最新の[#4641](https://github.com/hat47x/tei-platform/pull/4641) Generator選抜→実Builder/Artifact/Consumer、[#4634](https://github.com/hat47x/tei-platform/pull/4634) BuildIntent統合、[#4587](https://github.com/hat47x/tei-platform/pull/4587) Desktop H0/H1、[#4637](https://github.com/hat47x/tei-platform/pull/4637) Local REA Evidence実byte読取、[#4638](https://github.com/hat47x/tei-platform/pull/4638) 隔離PGの実Browse Read、[#4636](https://github.com/hat47x/tei-platform/pull/4636) Script Launch事前宣言拒否を接合する。

いずれも「同じデータ構造を自己記述できる／同じ最終Valueを得た」ことをもって実Implementation/Providerの使用資格を自動承認しない。既存[#1163](https://github.com/hat47x/tei-platform/issues/1163) Evidence Packet、[#2514](https://github.com/hat47x/tei-platform/issues/2514) Independent Expected、[#1180](https://github.com/hat47x/tei-platform/issues/1180) Scenario、[#2600](https://github.com/hat47x/tei-platform/issues/2600) Incrementalを参照して、**同一対象・同一Attemptで読める最小の検収票**を定義する。新たな共通Core Schema、Owner承認Engine、Receipt/Proof Store、第二Registry、万能Source Readerは作らない。

| Claim（既存証拠への参照） | 何を実際に記録するか | 代表的な誤昇格 |
| --- | --- | --- |
| **D Declarative** | 原byte、実Source/Manifest/Subject occurrence、選択Language/Role/Generator/Build Contract、独立Required | 宣言だけ存在＝実装・選択・意味受理 |
| **S Selected** | exact Provider/Implementation/Builder/Artifact pin、Resolver応答と宣言の整合、Target/Stage/Role | 選択B＝実Aを暗黙許可／未選択Pluginを代用 |
| **I Invoked** | 実Parser/Reader/Adapter/Generator/Child processのInvoke対象、Attempt/OS/Toolchain/args | 予定Recipe＝実Child/Go Providerを起動した |
| **R Read/Produced** | 実入力Byte/Path/Role、実Query bind・Provider instance、実Graph member・Artifact digest、処理時点/Scope | 同Digest＝同Provenance、Providerの呼出要求＝物理Read |
| **V Verified** | 実Runnerと独立Expected/Negative Mutant、source/consumer/targetごとの判定、Unknown/Skipped | Test caseの宣言＝実行成功、別HEAD CIの合算＝同Trial合格 |
| **C Consumed** | 実CLI/Studio/WebView2/SHO/外部Hostの識別と受領内容/Version/表示またはEffect receipt | Artifactが存在＝Consumer利用、画面描画＝Owner受理／現在Grant |

D/S/I/R/V/Cは**観測の分類軸**であって新しいパイプラインAPIや直列Gateではない。Rが独立に観測できない場合はunknownのまま。Cでの開示・Current Grant・外部Effectの受理はHost/Ownerが別途判定し、D/Vの成功では補えない。Claimごとに実Subject・Source Revision・Scope・Attemptを固定し、一つの共通「完全証明」へまとめない。

### 37.2 同一モデルの論理Graphと物理Build/Read Graphを混同しない

[#4641](https://github.com/hat47x/tei-platform/pull/4641)はGenerator選抜→実Builder→成果物実消費を段階別の資格として整理し、最適化で論理Graphと物理Graphの一対一対応が崩れる場合の反証を既存GCX-01〜08に委譲している。本節の実装上の結論は：

- **論理側**：Subject/Role/Function/Operator/Generator Contract/Required Sourceと、Target要求・Output Roleが同じ意味で何を作るかを規定。Sourceの糖衣/文書投影/三要素分析法の図が異なってもMeaning ownerを増やさない。
- **物理側**：一つの実Builderが複数Outputを出す、一Outputを複数段・最適化・Embed・Link経由で作る、あるLogical memberが消滅する等は、**実行されたTransform/Stage/Manifest**とSource→Output→Consumerの対応で検証。単一の生成物ファイル名とLogical IDの1対1対応を仮定しない。
- **不明な辺**：`BuildInput closure`、Node esbuild selected Source、Go embed/member、OS build tags、実Provider Reader scope、Current Host Grantは互いを代替しない。1つの実Read traceだけで将来短絡条件やNOT EXISTS、Source追加を含むPotential/Required依存の完全性を証明しない。
- **実Targetが作れない時の停止線**：現行`BuildIntent`のPlugin主体Subject制約を回避するため、Studioを偽のPlugin Subjectとして登録しない。既存[#1080](https://github.com/hat47x/tei-platform/issues/1080)/[#1097](https://github.com/hat47x/tei-platform/issues/1097)のBuildExecution/ArtifactSetを経由し、非Plugin Targetの最初の未表現辺から埋める。形式ばかり新設せず既存Contractに薄いTarget Adapterで接続する。

### 37.3 最新Actionsからの実証評価と現在の不足（対象HEADを厳守）

GitHubの該当HEADとWorkflow/Job結果を直接読み、次を確認した。

| 対象・exact HEAD | 直接観測できた事実 | 今回の主張の上限 |
| --- | --- | --- |
| [#4634](https://github.com/hat47x/tei-platform/pull/4634) `7d6a1238e6efbd83fb2bd4cfda9667c181567920` | **8/8 GitHub Workflow completed/success**。Self-build `43554149464`・Health `43554149442`等。前HEAD `653d0d9`の8/8に加え**新Docs HEAD自体**を確認 | Plugin主体のBuildIntent宣言/Resolverと実Child起動前pinの限定統合検証。Studio正式N0～N3/Stage1→Stage2は未実証 |
| [#4587](https://github.com/hat47x/tei-platform/pull/4587) `357345d73b3ab74d67ec8bda675fcd63768e9c48` | **12 Workflow中11 success・1 failure**。Windows WebView2 `43554075677`のJob `generated-desktop-webview2-smoke`はsuccess、`desktop-webview2-smoke`はfailure | 通常Desktop失敗はJob logで`powershell.exe -NoProfile -NonInteractive -Command '[System.Environment]::OSVersion.VersionString'`が**15秒Timeout**（`SMOKE_RESULT=FAIL`）。生成版Job successを旧版＋新H0全面PASSへ昇格させず、通常版故障の再現・切分を残す。正式Stage1→Stage2でもない |
| [#4637](https://github.com/hat47x/tei-platform/pull/4637) `170f9be5907cea4af981582ab4c11c5dafb91e87` | **12/12 Workflow completed/success**。Host allowlistのSelectorと上限4MiB付きLocal REA evidence byte readのGo境界 | Wails Bridge/MCP/Browser/AI Agentへの公開・Current Principal/Grant/Source現在性・開示先/Consumer receiptは未検証 |
| [#4638](https://github.com/hat47x/tei-platform/pull/4638) `0ce3a52f070314741f72462982ff940a1f791a28` | 実使い捨てPostgreSQL専用Workflow `43553849861` **1/1 success**。PR本文は7ケース全PASS・Skip0と報告 | `tools/reference-browse-read`の隔離PG実Readのみ。通常Product `tei` CLI、Standard/Native二Consumer、Host Grant、Owner Meaning受理は未成立 |
| [#4636](https://github.com/hat47x/tei-platform/pull/4636) `da807abc65d560134e9a6aa4c4f7b8d92d3b2fef` | mainへ**merged**。宣言Inputs重複/不正Effect/nil ContextのGo Adapter前拒否に限定 | 宣言の構造上の不正を拒否する能力。公開Entry/意味的pure/Host選択Provider実Call/Result Consumer/Effectは別 |
| [#4641](https://github.com/hat47x/tei-platform/pull/4641) `1abbc17635cc75d9db0e209684d3b91d427d2b38` | Generator契約文書の`8`、GCX-01〜08、論理/物理Graph接合を追加したdocs Draft。照合時点の2 Workflowは`1 success・1 in_progress` | Go/生成・実Builder/Consumerの新試験は未実施。CI未完了を全件PASSとしない |

[#4587](https://github.com/hat47x/tei-platform/pull/4587)のWindowsログで**生成Desktop Jobがsuccess**だったことと**通常Desktop JobがOS情報取得Timeout**でfailureだったことは、同一Workflow内でも別の観測事実。単なる環境推定からWorkflow全体をPASSへ書き換えない。発生したTimeoutを新DSLの意味不整合やGenerator不具合の証拠とすることもできない。

### 37.4 最初に書くべき「製品縦断」試験の採点粒度

従来`35のR0〜R5を実行単位に切り直す。新Test SSOTを立てず、各Ownerへ次の**一連の小差分**だけ渡す。

**Slice A — DSL / Role / Evaluation**（#4536/#4359/#4405/#4607/#4608）
- `fx.rate`の一Source・一SubjectでD（Role宣言・Option anchor）→S（選択Interpreter）→I/R（Domain ReaderとSource Required実読取）→V（独立Expected）を、既存WorkspaceとGo read-onlyで照合。まず有/無Role、同Role別Source、未読込rootの一因子対照。
- 別Fixtureの`quantity_positive`で既存Validationと`rule`候補のTyped Value/ID/Scopeと実`validationeval.Source.Number/RelationKeys`の要求を比較する。#4608のProbeは**requested**であって物理DB実Readではない。旧/新Ruleの製品採否をここで先取りしない。

**Slice B — Generator / Desktop Self-build**（#4544/#4641/#4583/#4634/#4587）
- **次の一辺はN0→N2→N3**。生成`Inspector TS`のoutput role/Producer/Selected esbuild input raw byte/選択member、生成JS→実Go embed/Toolchain/OS tagsを個別に固定し、B（別Builder/Path/Role）や古いbyteを受け取らないことを試験する。
- 次に非Plugin Desktop N1/N2/N3を`BuildExecution/ArtifactSet`の**実Invoker**に接続し、Plugin主体の`BuildIntent`資格と区別。選択Plan/実Child pinは統合#4634の限定実績を再利用するが、Non-Pluginが現行Resolveを使えないときは`unsupported`として第一Gapを記録。
- 同一Attemptで**実Stage1 TEI imageがStage2 Windows Desktopを生成**し、Stage2の実exe/Source・BundleをWindows WebView2で消費するところまで到達した場合だけB2/B3を申請。#4587生成版success＋#4634 builder successを合算しない。

**Slice C — Host Evidence / Provider and AI**（#4503/#4637/#4638/#2586/#4495/#3422）
- #4637の固定Allowlistから実byteをReaderが返すことは`R`の限定証拠。Source/Revision/Principal/Workspace/Grant/Audience/ReceiverとT0〜T4を再確認できないため、Browser・AI Harness・SHOへ当該Readerの公開入口を増やさない。Skillの能力候補はOperator/API契約から生成してよいが**現在の送出許可**はHostで決める。
- #4638の実PostgreSQL限定成功はReference Readerとして保持。**Product `tei` CLI/Function Data Context/Native＋標準二Consumer**から当該Providerが実行されたことはまだ独立に観測が必要。`readDemand`・`realDBRead`・`disclosed Slice`・`endConsumerReceived`を別列にする。
- #4636 mainの入力/Effect宣言事前拒否はScript Launchの静的停止線であり、未宣言Effect＝pure、静的PASS＝Provider実起動・Commitを意味しない。Hostが選んだProviderと実Called Implementation/Receiptを次段で照合する。

### 37.5 統一する反証ではなく、「同じ間違いを各Ownerで見抜く」検収

| 対照ID（既存Case参照） | 異常の一因子 | 失敗すべき誤判定 |
| --- | --- | --- |
| **WIT-A** #4536 SD-S0／#4608 Read Demand | 同値を返す別Attribute/Relation／Role欠落 | Value一致で必要Readerを誤認しない |
| **WIT-B** #4641 GCX／#4634 child pin | Builder Contract B選択、実Child A、またはOutput role/Pathのみ変化 | Caller申告と同File Hashのみで対象選抜を保証しない |
| **WIT-C** #4587 H0／#4583 BD | N0 byteは同じだがN2 select metadata・N3 Embedで別versionを消費 | Stage1/2/Windows全成功を偽装しない |
| **WIT-D** #4637／#4503／#2516 | Host Local Reader PASS、非許可Principal/Workspace/外部Audienceへ送出 | Reader成功を外部開示許可にしない |
| **WIT-E** #4638／#2586 WCE | 実PGのReference Reader PASS、Product Entryは未接続 | 隔離DB Read成功をProduct実Consumer成功にしない |
| **WIT-F** #4636／#4495／#1174 | Effect宣言空、Adapter応答欠損／ACK loss | pure/Commit/Retry資格を自動生成しない |
| **WIT-G** #4635／#3421 | Native→self-spawn/Server移行、古いreply・別Peer・元Host Grant消失 | Transport互換からCurrent AuthZ/Disclosure合格を作らない |
| **WIT-H** #2600 DI／#2595 | A→B→A/非選択Source追加/依存辺削除と実Build再利用 | 同一byte/ResultだけでEvidenceを復活させない |

WIT-A〜Hは既存各Caseの**横断索引**であり、第二のFixture/テストRunnerではない。OwnerはそのCaseの実Scopeとfixed HEAD/Attempt/Build/Consumerを記録する。よく似たSource・別Provider・別PRの結果を結合して新しいPASSを作らない。

### 37.6 Planへの反映と統合判断

**P0最優先**：#4583/#2831で非Plugin Studioの`N0→N2→N3`実Source/Builder/Artifact/Consumer連結を行い、Windows正常/生成Desktop別Jobの合否を保持しつつStage1→Stage2へ進める。#4634統合HEADの実CI成功は再利用するが、正式main merge判断・新ビルド方式採用はOwnerと既存Gateに従う。

**P0並走**：#4536 Role S0（`fx.rate`）と#4359/#4405/#4607/#4608 DSL S0/S1は、限定した実Source・Reader要求・独立Expectedの差を先に検出。正式Grammar拡大、`*.tei.md`製品Reader、AIにSource書戻し権限を付与することはここではしない。

**P1**：#4641 Generator選択/実Builder/物理Graph Witness、#4637 REA Host実Read→適格Disclosure→別Consumer、#4638 reference PG→実Product Operation/標準+Native二Consumer、#4635 Studio配置比較を、対象ごとの実証に限定する。現行のGo単一実行ファイルとNative Studioを標準基準とし、IPC/別Wails Server/SaaSを自己構築の前提Gateにしない。

**実装責務**：この設計文書は既存Ownerへの依存条件を明文化するだけ。Registry/Meta Interpreter/Host/Policy/Oracle/Scenario Engineの新設、Plugin偽装、Ownerレビューの新階層を作らない。

**状態**：第36節はGitHub固定PR/実Actions/一件のWindows失敗Jobログに基づく**docs-only計画追補**。今回新たなGo・Node・Windows・PostgreSQL実行や実Provider統合テストは行っていない。PR #4587の現HEAD 11/12と#4634の現HEAD 8/8、#4637 12/12、#4638専用1/1を**別の証拠範囲**として保持。正式Source Role/Grammar Owner意味受理、MainでのStudio自己構築、外部Host現在開示・効果資格は未完了。

<!-- tei-self-description-current-frozen-20261114 -->
## 38. 2026-11-14 Current／Frozenの版別自己記述とReader実行主体の資格を分離する（横断設計・限定CI観測）

### 38.1 問題設定：同じQuery IDを現在のSourceと歴史Snapshotの双方で使うとき

第31〜36節の「Source byte／Meaning／Selected Implementation／実Reader／実Consumerの分離」に、[#4626](https://github.com/hat47x/tei-platform/pull/4626) RA-0の実際の赤緑を接続する。実`reference/workspace/applications/order-entry/queries/recent_orders.tei`で`input from std.datetime`を追加し、同じ`order_entry.recent_orders`でも**現在のSourceと旧固定Sourceでは意味契約とReader能力が異なる**ことがCIで顕在化した。

- **Current World**：現在選ばれたWorkspace/Manifest/Source/Parser/Operator/Query/Owner資格を、現在のGoldensと独立Expectedで検査する。旧Goldenを現在のQueryへ当てない。`input from std.datetime`がSourceに存在し`:from`が明示宣言済みであることを、実`workspace.Load`・Query shapeと照合する。
- **Frozen Historical World**：歴史受入に必要な当時のRaw Source byte・旧Manifest・旧Parser/Runner/期待値を、**固定commit/Raw SHAに束縛した隔離Workspace**でのみ扱う。現在のSourceを破壊・書戻ししない。旧Runnerが新Grammarを読めないことを、新Grammarの製品不適格と短絡しない。
- **Requalification**：いずれかのWorldで`PASS`しても、他方のSource受理、現Provider実呼出、現在Owner Meaning、Current Host Grant、生成Target/Artifact/Runtime、Stage2に自動昇格させない。Fingerprint一致はA→B→Aの途中変化や元Attemptの実読取・Grant/Generator版を再生しない。

**実観測（#4626）**：初期のSource変更で歴史R0 Revisionと新Query Source Revisionが不一致になり、Old Runnerが新`input`文法を読めず停止。後続HEAD `94876821f784d5fa9f71b15a05ac4156221b2bc8`ではCurrent `reference/world.json`・Current Query/FP期待値と、固定旧commit `e888bb8f…`／旧Query raw SHA`a7c1c4f6…`を使うFrozen Worktreeを分離する変更を追加。歴史Scratchに変更するパスは旧Manifest 2件＋旧Query Source 1件の計3件と固定。**これは現在のProduct Meaning Acceptanceではなく、Current/Frozenを混ぜないための実装修正**。

### 38.2 Source解釈・操作・Receiptの「三つの時点」を明記（新時計Engineは作らない）

| 時点の種類 | 束縛する対象 | 資格と停止線 |
| --- | --- | --- |
| **Definition Epoch** | World/Model/Source Revision、選択Format/Language/Parser/Role/Query、Required Root/Import、独立Expectedの版 | 同じID・Sourceに見える`from`・型付きValueの一致だけではSemantic同値／選択Reader適格性にならない |
| **Execution Attempt** | 実Reader/Builder/Provider/Host Process identity、Source実読取Byte・Input Scope・actual selected deps、Output/Receipt、独立試験 | Fixed historical byteへ後から戻しても、以前のAttemptがそのbyteを消費した証明にはならない。別HEAD/別Attemptの成功を合算しない |
| **Current Consumer/Grant Epoch** | 実Consumer、Principal/Workspace/Worktree、Audience/Disclosure、現在Source・Permission、Response/Effect Receipt | Read成功・Test子ProcessのReceived＝製品Studio/SHO/AI Recipientへ現時点で開示許可されていること、ではない |

これは第34節T0〜T4の**操作中の確認時点**と、第36節D/S/I/R/V/Cの**観測分類**に追加する**履歴と現在の比較キー**であって、新Core型・Clock/Version Registry・Approval Workflowではない。文書／Scenario／既存Evidence Packetが保持する値だけを参照し、観測されないEpochは`unknown`で停止する。

### 38.3 本当に成熟した現HEADの成果／未確定結果を区別

| Subject／PRの実HEAD | 検査した事実 | 合格資格の上限 |
| --- | --- | --- |
| **RA-0 [#4626](https://github.com/hat47x/tei-platform/pull/4626)** `94876821f784d5fa9f71b15a05ac4156221b2bc8` | 18 Workflowの取得時点で**16 success／1 failure／1 in_progress**。失敗はBrowser→JSON API専用Binaryの`tei/internal/database/sqlgen` 2 symbol依存検出（[#1182](https://github.com/hat47x/tei-platform/issues/1182)）。Current/Frozen分離修正後のHealth/Self-build結果も対象HEADで追跡 | RA-0新Query Sourceの試験と歴史Runner再現の限定修正。実APIリンク依存失敗は未解消。RA-1/#4631やRA-2/#4638の旧base成功は新RA-0同一checkout PASSではない |
| **REA Local Reader [#4637](https://github.com/hat47x/tei-platform/pull/4637)** `f9e355d5ccdc96bf4a25ff939fca444a18de1942` | 新Test子OS Processを追加したHEADは取得時点で**12 Workflow中11 success／1 in_progress**。旧HEAD `170f9be5`の12/12 successを引き継がない | Host管理Selector／Workspace-relative Path、最大4MiB Raw byteのLocal Reader、Childが固定Binding→実Read→型付き投影→親へReceiptを返す**テスト専用Process**。製品Studio外部Consumer、Disclosure権限、Current Principal認可は未実証 |
| **Builder統合 [#4634](https://github.com/hat47x/tei-platform/pull/4634)** `7d6a1238e6efbd83fb2bd4cfda9667c181567920` | **8/8 PR Workflow completed/success** | Plugin主体BuildIntent宣言・Resolver・実Child起動前Pinの限定成功。非Plugin N0/N2/N3、実Stage1→Stage2 Windows Wailsは別 |
| **Generator設計 [#4641](https://github.com/hat47x/tei-platform/pull/4641)** `1abbc17635cc75d9db0e209684d3b91d427d2b38` | **2/2 Workflow completed/success**、設計MarkdownのみのDraft | 生成器選抜→Builder→Artifact→Consumerと論理/物理Graphの受入設計。Go実装／正式Target資格は未証明 |
| **Script Launch/Evidence計画 [#4642](https://github.com/hat47x/tei-platform/pull/4642)** `74a60495dfb5fabe6c5b9a700772fb051d1cf705` | **mainへmergedのdocs-only PR**。RA-2 PG、Windows生成/通常Job、署名付きRelease実HTTP検査の別資格を既存Script Launch文書へ反映 | docsのmain採用は新Product Function・実PGの通常CLI二Consumer・Stage2実構築・権限受理と同義ではない |

最新情報を古い`36`の既存HEAD実績で上書きしない。`#4637`旧12/12成功と**新11成功＋1未完了**、`#4626`18中1実失敗、`#4634`現8/8、`#4641`現2/2は**異なるSource/実行資格**として同一段落内でも識別する。時間経過でCIが変わるため、検証者は再度exact HEAD/Run/Attemptを確認する。

### 38.4 言語・Role・AI Skillを履歴の再生権限で混同しない

第35節の`fx.rate` Role S0と既存`semantic.Validation`の二Subjectに、Current/Frozen対応を**必要な場合にだけ**追加する。`*.tei.md` Readerや汎用Meta Interpreterの採用、全Roleに歴史Runnerを要求することはP0の前提ではない。

- **Role/Grammar**：現在Sourceの`Option anchor／Required closure`を実Readerへ束縛する。歴史Writer/Parserで当時Sourceを再解析する場合は旧選択Language pin・旧Script/Operator・raw byteを別に保持。Sourceを旧Formatに戻しただけで現在のSource indexやOwner受理を返さない。
- **Generator/Builder**：ToolchainやBuild Catalogが新しい現在版へ進んだ場合、歴史Artifactを再利用できることと現在Stage2を生成できることを分離。#4641 GCXと#4583 BDを流用し、選択Builderと実Go/Node/esbuild/OS Loaderの読取閉包を段階別に確認する。
- **Agent Skill／Harness**：他チャットの横断成果を**Instruction/Package（何ができると記述したか）／Subject/Information（どのSource/Evidenceへアクセスできるか）／Capability/Authority（当該Operationを今のHostが許可したか）**の三閉包として参照する。Skill/AIの説明は契約候補・操作候補であり、旧Sourceにアクセスできること、現在のSubject全体が利用可能であること、外部API実Call・開示・実Effectが許可済みであることを自認させない。既存[#4503](https://github.com/hat47x/tei-platform/issues/4503)、[#2516](https://github.com/hat47x/tei-platform/issues/2516)、[#3422](https://github.com/hat47x/tei-platform/issues/3422)の権限・送出・受領を再利用し、独自Agent/Skill Runtime、秘密情報のGitHub/外部送信を新設しない。

**REA Processの具体例**：#4637では選択Pathを呼出ユーザーから受けず、Hostだけが固定Selector→相対Path/Raw DigestをBindし、呼出にPath/ReadAtを渡さない。別OSテスト子Processに限定したReceiptでも「実Readerが子で動いた」証拠にはなるが、Product StudioBridge/Web/AI RecipientへのDisclosure・独立Delivery・Current Grantの証拠ではない。現在のAPIへ安易に公開しない。

### 38.5 最小反証セット（既存SSOTの組み合わせ、第二Fixtureなし）

| CW-ID | 比較する一因子差 | Independent Expectedと停止点 | 引渡し |
| --- | --- | --- | --- |
| **CW-01** | 同Query ID、旧Sourceの未宣言`:from` vs現在`input from std.datetime` | Current Readerは現Query shape、Frozen Runnerは旧Raw/旧Manifestのみで再現。旧解析成功→現Meaning受理を推定しない | #4626/#4536/#4359 |
| **CW-02** | Frozen旧Queryのraw byteは同値だがParser/Runner選択が変化 | 読み手のPin不一致は要再資格。固定byteだけで互換性合格としない | #988/#4367/#2514 |
| **CW-03** | Current Sourceは改版済みだが旧Golden/Source FPのみ流用 | 期待値を現在のSourceに強引に合わせるのではなく、Current GoldenとFrozen独立Expectedを別で検証 | #4626/#2600/#1180 |
| **CW-04** | 別の未利用QueryをCurrent Worldへ追加／削除 | 過剰な全体失効と不足したRequired/Negative依存失効を別計測 | #3262/#2600 |
| **CW-05** | Browser API Binaryに想定外`sqlgen` Symbolが混入 | Linked Go実依存監査は失敗を保持。型付きQuery Source変更が原因と確証する前にallowlist緩和／CI SKIPしない | #1182/#4626 |
| **CW-06** | Host Raw EvidenceのA→B→A変更、同Selector/最終Digestに復帰 | Old Read AttemptのReceiptを現在へ復活させず、Root/Revision/Reader Attemptの独立観測が必要 | #4637/#4503/#2514 |
| **CW-07** | REA Child Processに正しいReceiptがあるがCurrent Principal/Recipientは別 | テストProcessの成功はProduct Client受領/Disclosureではない。開示不明なら外部送出0 | #4637/#2516/#1824 |
| **CW-08** | Build selected/actual Childが正しくても、N2実memberかStage1→Stage2が未観測 | #4634の8/8を#4587 Windows成功と合算してSelf-build B2/B3 PASSにしない | #4583/#4641/#2514 |

### 38.6 計画へ落とす実装順序：現行・歴史・実Reader・Consumerを別入口で狭く検証

**P0-A Current/Frozen Reference（#4626/#1182/#2514）**：既存`recent_orders`を一対のSource例として、現行Query Source/Goldensと歴史旧commit/旧Manifest/旧Runnerを実byteで分離。現在のWorkspace/Referenceの手直しを旧Runnerだけのために行わない。まず現HEAD #4626のHealth/Self-build完了結果と`sqlgen`失敗を固定し、真のリンク元と変更影響を特定。対応する最新RAFT検証を独立Expectedへ戻す。P0新Meta version Engineは不要。

**P0-B DSL/Role（#4536/#4405/#4607/#4608）**：`fx.rate`一実SourceでRole/Required/Reader要求、次に既存Validationの第二Subjectを、現在選択されたParser/OperatorとSource Indexへ接続。Rule新構文/Markdown/新Converterの製品採用は独立。歴史Queryの失敗をDSL汎用Parserの再実装要件としない。

**P0-C Desktop（#4583/#2831/#4634/#4587）**：Plugin主体の実Builder Pin統合8/8を利用して、非PluginのN0 TS→N2 esbuild→N3 Wails Embedを`BuildExecution/ArtifactSet`の実Invokeへ接続。Stage1がStage2を構築し、当該Stage2 Windows WebView2で実入力/出力を検証するまでSelf-build L3/G4は未達。既存の通常Desktop PowerShell OSVersion Timeoutと生成Desktop Job成功は別Caseのまま。

**P1-D Evidence Reader（#4637/#4503/#2516）**：Host-owned Selectorによる実byte ReadとTest子Process証拠を、実Product Studio/CLI/SHOの適格Consumerへ渡す前にWorkspace/Principal/Grant/DisclosureとReceiptを照合する。Current/T0〜T4を必ず別確認。Child起動成功を外部Recipient許可にしない。

**P1-E Product Read（#4626→#4631→#4638→#2586）**：RA-0 typed Query Source、RA-1 Executor前Input Guard、RA-2 disposable PG16、RA-3通常Product CLI→Function Context→Standard/Native二Consumerを、各PRが現行Source基線へ積上がるたびに**同一checkout/同一Attempt**で再確認。実Provider Selector/actual Instance、Native SQL方言/NULL/JOIN/Scope/Grantと、CUI/Studio受領は別資格。

**状態**：この節は、他チャット・現行Issue/PR・GitHub Actionsの直接取得に基づく設計Draft更新。新Go/Windows/PG/子Process試験を本節で実施したわけではなく、Source形式、Semantic Role、History復元、AI Skill実行権限、Studio Public Web、Stage2 Self-buildの**正式採用／Owner意味受理は未実施**。主計画は#4583 Desktop P0を維持し、History Runner修正とHost Reader/Skill正規化を新Hard Gateにしない。

<!-- tei-self-description-contribution-coverage-toolchain-20261114 -->
## 39. 2026-11-14 自己記述の実装境界を四軸に収束：意味同一性・段階別Contribution・読取被覆・Toolchain実体（実装引継ぎ）

### 39.1 今回の追加は「さらに一般化すること」ではなく、既存の意味を実用の四軸で取り違えないこと

第31〜37節で列挙したRole/Grammar/意味/Build/Source/Evidenceの軸は維持する。今回の他チャットで実装・検収が進んだ[#4646](https://github.com/hat47x/tei-platform/pull/4646)（段階別Plugin Contribution）、[#4647](https://github.com/hat47x/tei-platform/pull/4647)（Function Data Context実Read Scope）、[#4648](https://github.com/hat47x/tei-platform/pull/4648)（Builder Toolchainの実体観測）、[#4644](https://github.com/hat47x/tei-platform/pull/4644)（修復済RA-0/RA-1/RA-2の一HEAD試験）、[#4559](https://github.com/hat47x/tei-platform/pull/4559)（read-only Function生成）を踏まえ、**DSL自己記述の最初の製品出口**を次の四軸で限定する。

| 軸 | 不変・独立に比較する内容 | 誤った短絡と停止条件 | 実装／判断Owner |
| --- | --- | --- | --- |
| **M：Meaning Identity** | Subject kind/ID、Meaning version/fingerprint、Role/Operator/Type/Facet/Expected、Current/Frozen Sourceの区別 | 同ID／同Result／同byte＝Owner意味受理・旧新互換、とはしない | #2620/#4536/#988/#2514 |
| **P：Phase Contribution** | Editor／Build／Runtime／Testごとに必要なContract/Scope/Target/Provider/Artifactの適格な提供。必要な段階が欠ければ全体適用不可 | 同MeaningだからRuntime用PackageをEditorへ自動流用、候補一覧順でPluginを選抜、とはしない | #951/#4646/#3279/#1251 |
| **R：Read Coverage** | Required Scope、実Provider/Instance、宣言Query/Bind、実読取と観測可能なRLS/Limit/Join/View、partial/unestablished/unknown、Result列由来 | 実結果0行＝完全に不存在、メタ情報で見えた範囲に制限なし＝complete、とはしない | #2586/#4647/#4644/#4496 |
| **T：Toolchain/Target** | Selected Builder、Toolchain実体/版/Path byte、Go/Node/Target OS/タグ、実Build入力・Artifact byte・Stage2 Consumer | 同Planで生成Byte同一／Builder申告matched＝OS exec/trust/G4、とはしない | #2831/#4648/#4583/#2595 |

M/P/R/Tは**既存のSource/Contract/BuildExecution/Evidenceへの検収の観点**であり、共通Coreに`MP RT`なる新Schema、万能Trait Resolver、第二Version Registryを追加しない。正規化やキャッシュは真の要求を満たす最小の層に留める。

### 39.2 Phase Contribution：Meaningの同一性と段階固有の実装要求は独立

[#4646](https://github.com/hat47x/tei-platform/pull/4646) exact HEAD `77463edb17642d6400202d0229f33ec69db23b90`は既存[#951](https://github.com/hat47x/tei-platform/issues/951)のContract Resolverを使い、**一つのMeaning ID/version/fingerprintとEditor／Build／Runtime／Test別Contract**を対応付けるread-only Referenceを追加した。四段階、Runtime Packageだけ版が異なる例、Target/Scope/Provider/Artifact等の不一致12種類、曖昧候補と明示wiring、Editor-only・Runtime欠落、候補列挙順を比較する。**実コードのロード、正式Target同値、権限/Provider実Invoke、永続Lock、Artifact bytesは検証していない**。

自己記述の判断：同一Meaningを扱うEditor用PackageとRuntime用Packageは、**一つの実装配布物を常に共有する必要はない**。一方、必要な段階のContractが揃わなければ「全段階で適格」とはしない。Coreは意味IDと契約解決を保ち、Target/Stage別のRequired Contributionは選択されたProfileの責務とする。Phase別のContractの不整合に対して**部分的な全体成功Plan**を返さない。Atomic Traitの`required/provided/manual-required/fulfillment`と現在Host Grantは別軸。

次の局所検証は、`fx.rate`（Role）と既存`Validation`を同じMeaning/Subjectで別段階へ**無理に配布したことにしない**。まず一つのread-only Function/Rule Subjectを選び、既存Contract解決による`Editor read／Build projection／Runtime evaluation／Test Expected`の四段階に必要なContributionを列挙し、必要段階欠落・別Target/Scope・別Provider・順序並べ替えを反例にする。#4646のReference成功をProduct Studio/Target採用へ昇格しない。

### 39.3 Read Coverage：Native SQLから完全性を捏造しないことを製品契約に含める

[#4647](https://github.com/hat47x/tei-platform/pull/4647) exact HEAD `a962a3f6b13c58d93ad740998e5d94728c53e88d`は既存`internal/functioncontext`へ、PostgreSQL Readの観測可能な制約を**保守的に`partial`へ落とす**限定実装を追加。RLS、LIMIT、宣言と違うRelation、View/partition/foreign table/function scanを観測できた場合に非完全性を返す。SQLの述語・STABLE関数などは不可視になり得るため、`complete`や`EmptyJustified=true`を出さず、`unestablished/open`として保持する。独立対照では表3行・関数適用後2行となる隠れた述語を再現し、誤った完全性への昇格を拒否。7 Mutantが検出されるという同PRの試験報告あり。

**受入の変化**：DSL/Roleの`Required Source`は、Function Data Contextの実読取結果だけから逆算して確定させない。`requested`／`observed restrictions`／`returned rows`／`disclosed slice`／`independently complete`を分離し、未知は`unestablished`に残す。NULLの`stored`起源や`entity`粒度、列単位の出所・OID/attnumは同PRで**W4未実装**。SQL`sql.Tx`では列出所を得られず、必要ならProvider固有のpgx接続境界で局所実証を行う。W4を全Source型・全DB ProviderのHard Gateにしない。

現HEADのActions **7/7 completed/success**を確認したが、実製品CLI／外部Host/Grant／構造化Queryでの完全被覆は別。実PG Reference Reader[#4644](https://github.com/hat47x/tei-platform/pull/4644)の7ケースや`#4608`の要求Probeを#4647の完全性証拠へ無条件に合算しない。

### 39.4 Toolchain：同じBuild Planから異なるArtifact bytesが生まれる実例を正本へ反映

[#4648](https://github.com/hat47x/tei-platform/pull/4648) exact HEAD `64fb0f9abdf1a8cf947a844a973eb6d48685623f`で、**同一Plan／Go1.26.11とGo1.27.0**の2条件は双方`l2b.claimed=true`・`toolchainObservation.state=matched`を返したが、**生成ArtifactのSHA-256は別**（PR実測は`b3b54142…`／`fc29a6d0…`）。現行Build PlanはGo Toolchainを正式に指名しておらず、今回の追加は実体観測・報告のみ。GitHub Actionsは同HEADで**8/8 completed/success**。ただしSeed Trust／OS Loader実行したPath Byte／Target別完全閉包／Stage2再入／G4は実証していない。

**Ownerに残す選択**：
- Toolchain pinをBuild Planの入力にするか、選択Builder契約／Build Executionの検証・Qualification専用に置くか。
- `go version`文字列だけか、実`go` executable digest・GOROOT distribution・依存の再現単位まで固定するか。実`go` Path byteの読取一致だけで、OS execやSeed Trustを証明したことにはしない。
- Cacheにおける`World Fingerprint`・`Model Revision`・`Artifact Revision`と、`Selected Toolchain`の版差をどこで失効させるか。**Artifact再利用／Build省略／Evidence再利用を別判定**し、同Plan異Artifactを誤ってCASに上書きしない。

この判断をする前に`#4648`の`matched`を「Goの意味や最適化が同じ」「別版コンパイラの成果物が同byte」とは呼ばない。元PlanがToolchain非指定である以上、両版成功は現行仕様の説明であり、仕様をPin型へ改定した後の試験結果ではない。性能（Toolchain Source全部のdigest再読取コスト）と出荷配布のGo単一バイナリ標準も独立評価する。

### 39.5 一度だけ行うべきQuery受入の積上げ：RA-0/1/2 Reference成功とProduct生成のずれ

[#4644](https://github.com/hat47x/tei-platform/pull/4644) exact HEAD `b5c23044ebaf8671d73a140da92fc9c4d74edff4`では、修正済み[#4626](https://github.com/hat47x/tei-platform/pull/4626) RA-0（`input from std.datetime`／現行SourceとFrozen旧Runnerを分離）＋[#4631](https://github.com/hat47x/tei-platform/pull/4631) RA-1（Executor前Typed Input拒否）＋[#4638](https://github.com/hat47x/tei-platform/pull/4638) RA-2（隔離PG16親＋7 subtest非SKIP）が、**同一積上げHEADの専用Workflow 3/3 completed/success**。これはReferenceと限定Goの実証であり、RA-0単独HEAD `9eecf2b9`の**18中17 success・1 failure**（API Binary`sqlgen`依存閉包検査[#1182](https://github.com/hat47x/tei-platform/issues/1182)）を消さない。RA-0のHistory/Health成功もCurrent Meaning Owner受理にはならない。

さらに[#4559](https://github.com/hat47x/tei-platform/pull/4559)は`order_entry.recent_orders`をSource→read-only Go Function Binaryへ生成し、使い捨てPGとの限定比較を行っているが、**そのPRが基にするSourceでは`input from`が未宣言**であり、SQL`:from`を暫定Source-of-Truthにしている旨を記録している。`#4644`は**明示宣言済み`from`を含む別Source改訂**。同じFunction ID/SQLのように見えても、**両ブランチの生成器・Query型・Source Revisionをそのまま一つのAccepted Functionと呼ばない**。

**次のProduct Exit（#2586/#1121）**：現Source/Format/Typed Queryを先に一つへ揃える→`actual selected Query/Provider/DB Instance + typed :from`を固定→Sourceから生成したread-only Functionの実Builder/Artifact/Entryを選択→通常`tei` CLI/共通Application APIから呼び出す→Provider実Row ReadとFunction Data ContextのScope（partial/unestablished）、独立Expected、Standard/Native異質二Consumerの受領を別々に証拠化。`#4559`の古い`undeclared` fallbackを正式Productへ流用せず、Ownerによる意味/公開Entry/Host Grantを独立判定。作り直すのは必要な接合点だけで、DSL/Query Engine/Providerを複製しない。

### 39.6 「何を次に実装するか」をOwnerごとに一枚へ収束

| 優先/既存Owner | 最小の具体的な次タスク | 独立Expected／停止条件 |
| --- | --- | --- |
| **P0 #2831/#4583** | Non-Plugin DesktopのN0/N1/N2/N3を実BuildExecution/ArtifactSetで結線。Go/Node/esbuild/Embed/Toolchainの実消費と実Stage1→Stage2→Windows WebView2を一Attemptで取得 | #4634 Builder選抜8/8、#4648 Toolchain実体8/8は別証拠。#4587旧HEADの通常Windows失敗は履歴として残し、新HEAD `9b58533d`の全12 Workflow successをB0限定の実績として区別する。正式Stage1→Stage2はなお未検証 |
| **P0 #4536/#4359/#988** | `fx.rate` Role S0に既存Validation第二Subjectを追加し、Schema/Parser/Reader要求/独立Expectedの「実適用可能なContribution」を#4646 Referenceと照合 | Required/readDemandの一致は物理Provider read・Full Meaning/Grant合格でない。新`rule`/`*.tei.md`の正式採用を先に要求しない |
| **P1 #951/#3279/#4646** | Meaning ID/Version/FPとEditor/Build/Runtime/Testの必要Contributionを小Product Subjectで受理前検査。Runtime-only Package版違いを含む12反例 | 未要求Stageの欠落で全体失敗にしない一方、要求Stage不足はFail closed。Layout/Package版＝Meaning版としない |
| **P1 #2586/#4647/#4496** | Function Contextの`partial/unestablished`を実ReadからConsumerへ運び、W4列出所を必要な1 Providerで確認する。RA-2P/RA-3 Product入口を別PRへ | 0行/SQL Plan/RLS監査だけで`complete/EmptyJustified`、stored NULL、行粒度Entityを認定しない |
| **P1 #1121/#4559/#4644** | `recent_orders`の新型付きSourceを生成read-only Functionへ再接合し、実Provider/二Consumer/独立Expectedを照合 | 旧`#4559`の未宣言`:from` fallback・別Source Revisionを現在受理Sourceと混ぜない |
| **P2 #2600/#2595/#2831** | 同Plan異Toolchain、Toolchain更新A→B→A、選択Builder実体差、別Artifact生成をFull/Incremental/Stage2の試験へ反映 | Toolchain観測`matched`や同Source ByteをBuild省略・Evidence復活・Seed Trust/G4へ昇格させない |

**次に新しい設計節を増やす前の受入ライン**：上記P0のいずれか一つについて、既存Ownerの実Source/実コード/独立Expectedを同一HEAD・同一Attemptで試験し、`declared / selected / actual invoked / actual read-or-produced / verified / consumer received`のうち本当に観測された欄だけをPASSにする。Source Writer、Role Interpreter、Builder、Provider/Host/Registryを新設して迂回しない。独立Expectedの第二正本、新Hard Gateを作らない。

**状態**：本節は既存PRの変更内容と該当exact HEADのActions結果を照合した**docs-only統合・実装引継ぎ**。#4646 3/3、#4647 7/7、#4648 8/8、#4644 3/3の各限定CI成功を同一製品E2Eに合算しない。正式Studio Stage1→Stage2、Source新Rule/Markdown正式Reader、W4実Consumer、RA-2P/RA-3 Product CLI二Consumer、Owner意味受理、新Go/PG/Windows実行は本更新で**NOT RUN / NOT ACCEPTED**。

<!-- tei-self-description-four-layer-compiler-diagnostic-20261114 -->

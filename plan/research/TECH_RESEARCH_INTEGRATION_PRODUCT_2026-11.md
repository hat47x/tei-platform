# 研究成果を汎用能力と製品実証へ還元する（2026-11-15）

このファイルは [技術研究の統合](TECH_RESEARCH_INTEGRATION_2026-10.md) の §16 を分けたものです。位置づけ・節番号はその入口を正とします。§1〜15 は入口のファイルにあります。

## 16. 2026-11-15：研究成果を汎用能力と製品実証へ還元する

**判断**：研究からすぐに採用するのは、比較方法、異分野による反証、実証順序である。新しいCore型、研究専用Runtime、第二Registry、Verifier、Host、意味受理機関は導入しない。研究機能は既存DSL・標準データ構造・標準Operator・Pluginの順に表現し、利用目的別のToolkitはその組合せとして定義する。TEI Studio Desktopのセルフビルドを最優先とする。

### 16.1 業務と研究に共通する能力へ整理する

| 対象 | 共通化する最小能力 | 分野固有として残すもの | 判断 |
| --- | --- | --- | --- |
| Analytics／Reporting | Query、表、時系列、集計、図・帳票の表現 | SQL方言、Renderer、統計Provider | 標準表現から二Consumerへの実投影を先行 |
| WBS／PERT／CPM／Project Planning | Task依存Graph、期間、制約、表と図の相補投影 | スケジューリング、最適化Operator | SUIとの共通性を検証。Task専用Coreは保留 |
| Statistics／DOE／Simulation | 単位、配列、実験入力、乱数条件、Result、独立Expected | 統計推定、分布、シミュレーションProvider | 最初はread-onlyの再現可能な小Fixture |
| Solver／Optimization | 変数、制約、目的関数、Scenario、結果の来歴 | Solver Adapter／Operator | 最適性証明と業務Meaning受理を分離 |
| CSW | Input、Run、Candidate、作者Decisionと来歴 | 創造的な問い・解釈・著者による採否 | 受渡し境界のみ限定実証済み |
| VSクマ | 観測、身体状態、意思決定、時系列Scenario | Godot物理、描画、CPU認知と運動実装 | 契約のread-only鏡は限定実証済み |

[main統合済みPR #4289](https://github.com/hat47x/tei-platform/pull/4289)は、CSW 7件・VSクマ14件の初回Go試験、各Workspaceのvalidate成功（宣言37件・68件）を報告する。ただしCSW実執筆・著者受理、VSクマの実Godot動作、モデルからの実GDScript／Go生成は未検証である。範囲、finite、時間窓、状態遷移、欠如、配列の表現不足は、既存[#2495](https://github.com/hat47x/tei-platform/issues/2495)・[#2501](https://github.com/hat47x/tei-platform/issues/2501)・[#4193](https://github.com/hat47x/tei-platform/issues/4193)のPressure Corpusへ戻す。二例の共通部分だけから標準型を追加しない。

**ToolkitとPluginは異なる**。前者は目的に沿って既存モデル・Scenario・表示・Operatorを組み合わせたもの。後者は生成、接続、実行、Target対応の拡張。Python Target Generatorは研究上の相互運用候補として維持するが、Go単一バイナリ・外部Host・Studioセルフビルドの必須条件にはしない。

### 16.2 2026年研究の製品への適用先と限界

- [LLM in Model-Driven Engineeringの体系的マッピング研究](https://link.springer.com/article/10.1007/s10664-026-10921-4)は、モデル生成に比して移行・DSL設計・Metamodelingや比較基準の研究が少ないと報告する。TEIでは生成の一回成功でなく、元Sourceの保持・安全な局所変更・再生成・参照解決を[#2621](https://github.com/hat47x/tei-platform/issues/2621)の検収対象とする。
- [From Text to DSL](https://arxiv.org/abs/2605.15865)は構文の妥当性、意味の充足、モデル間参照整合を分けて評価する。ParserのPASSを、Ownerの意味受理や実Target適合へ昇格しない。AIのモデル規模と費用対効果は同一入力・同一Expectedで比較する。
- [TestSuiteBench](https://arxiv.org/abs/2610.13065)と[Req2Test-Bench](https://arxiv.org/abs/2610.36584)は、生成テストの実行成功と仕様違反の検出能力が異なることを示す。[#2514](https://github.com/hat47x/tei-platform/issues/2514)と[#1180](https://github.com/hat47x/tei-platform/issues/1180)で独立Expected、要求ごとのMutant、実行成功率、判別力、母集団完全性を別票にする。論文の成功率をTEI自身の実測値へ転用しない。
- [EvoGenUI-Bench](https://aclanthology.org/2026.emnlp-main.1158/)と[FlowEval](https://machinelearning.apple.com/research/floweval-ui-evaluation)は、生成UIの単発の外見だけでなく、複数回の変更後の動作・状態維持・操作経路を評価する。Studio／SHO／SUIのSource変更→局所Patch→保存→再読込→再生成→実操作を同じ対象版で追跡する。論文の評価装置をそのまま新製品Harnessへ導入するわけではない。

### 16.3 研究成果の四段階資格

| 資格 | 昇格条件 | 止めるべき誤認 |
| --- | --- | --- |
| R0 概念適合 | ID、意味Role、単位、粒度、時間軸、依存と不足の記述 | AI候補や図から自動的に意味を受理 |
| R1 独立Pressure | 固定された元Source、正負例、独立Expected、実試験記録 | 合成Fixtureの成功を実対象の成功とする |
| R2 製品実行 | 正式Reader・標準Model・意味を担う生成Go・実Provider・独立Consumer | delegateだけの生成、選択B／実Invoke A、Source位置の喪失 |
| R3 継続再生成 | 変更前後のWorld／Model／Artifact版、実Process、Stage1→Stage2、同一実行根拠 | 二回の同一Buildや別試行の成功を完全セルフビルドと呼ぶ |

各Evidenceには元Source・実消費byte／span、Operator・Plugin版、選択Provider、Host・Grant、Expectedの出自、実Attempt、範囲と失効条件を付ける。R0〜R3は研究内の適格性であり、[#1119](https://github.com/hat47x/tei-platform/issues/1119)の製品Gate、[#2831](https://github.com/hat47x/tei-platform/issues/2831)のG4、業務Ownerの判断を置き換えない。

### 16.4 実装順：研究を一本のProduct縦断に接続する

**P0-S／Source**：[#2621](https://github.com/hat47x/tei-platform/issues/2621)の正式Readerで、一つの明示選択したMarkdown TEI SourceのGraph／Ruleを元byte・span・Role付きで読み、曖昧な部分や旧新形式の衝突は拒否する。全Grammar完成を待つ必要はない。

**P0-G／Generator**：[#1121](https://github.com/hat47x/tei-platform/issues/1121)で一つのRule・Relation・Data Contextを実Goへ生成し、Goへのdelegateだけの方式と比較する。生成行数よりも、意味を担う箇所、原Sourceとの対応、変更の局所性、独立試験で評価する。

**P0-R／ProviderとConsumer**：[#2586](https://github.com/hat47x/tei-platform/issues/2586)・[#1251](https://github.com/hat47x/tei-platform/issues/1251)・[#1163](https://github.com/hat47x/tei-platform/issues/1163)で、Function選択→Query／実Provider→通常CLI→Studio読取Consumerを同一Attemptへ接続する。Full／Top-1、NULL／欠損、非出力Predicate、取得範囲、selected／actual Provider、Disclosureを別のClaimとする。

**P0-B／セルフビルド**：[#2831](https://github.com/hat47x/tei-platform/issues/2831)で生成されたService／WorkbenchとStage1の実TEIによるStage2再入を一つのexact HEADで統合検証する。過去の別CIにおけるWindows UI成功と部分Stage2成功を合算しない。

**並行Pressure**：[#2514](https://github.com/hat47x/tei-platform/issues/2514)の要件別Mutantと[#2501](https://github.com/hat47x/tei-platform/issues/2501)の異種構造を、上記四段階へ少数ずつ追加する。CSW・VSクマのPoCは製品P0のブロッカーにしない。

### 16.5 採用・差戻し・マージの基準

- 異なる用途で同じ意味要素を実Providerまたは実Consumerに再利用できることは、汎用Coreへの昇格を検討する有力な根拠となる。ただし、似た構造のモック二例では不足する。単一分野に固有の要件は、まず専門OperatorやPluginで実現可能かを確認する。
- 元Sourceの逆参照・NULL／空集合・時間／粒度・選択Provider・現在Grantが欠落した場合、見かけの一致があってもR2を認めない。
- 新しいRuntime／Host／Registry／受理機関が必要だという提案は、既存Plugin・Generator・外部Providerで解けない理由を独立に比較する。
- GitHub上では古いDraftを重複Mergeしない。現mainへ最小差分で移し、CI・差分・Readbackを確認して短期で統合する。研究で得た結論とOwnerによる製品採用は別の記録とする。
- 改善指標は論文件数やDSL行数ではなく、ドメイン専門家が記述する負担、意味を持つ生成割合、独立に検出した欠陥、Source変更から実Consumer確認までの所要時間。まず基準値を測り、改善率は実測後に判断する。

**未達・再基準化**：内蔵Rule Readerの限定的なSource→Validation接続は§16.9で区別する。正式Graph／Markdown表／Window Reader、意味を担うGo生成、実Providerと二Consumerの同一Attempt、Studio全体のStage2セルフビルド、CSW作者採否、VSクマGodot実連携、業務Ownerの正式意味受理は、この計画更新では成立しない。

### 16.6 何を共通化するか――意味・表現・実行を分けて考える

DSL自己記述、三要素Modeler、REA、組織、BRMS、Lifecycle Graph、SUI・SHO、科学技術領域の検討を、次の三層で照合する。

| 層 | TEIで共通に扱うもの | 意図的に分けるもの | 反証例 |
| --- | --- | --- | --- |
| 意味とSource | Subject、Role、Relation、Rule、単位・粒度・時間、参照元 | 作者判断、経済的意味、業務Ownerの受理 | 同名別Subject、組織の二時点、未受理候補 |
| 表現と編集 | Markdown・表・Graph・数式・Timelineの投影、元Sourceへ戻せる変更 | 画面座標、説明文、表示上の省略 | 同じSubjectの二Canvas、同一端点の多重辺、layout-only変更 |
| 生成と実行 | 型付きModel→Operator／Generator→選択Provider、結果の追跡 | Godotの物理、統計Solver、CPU認知、外部Hostの権限 | 選択B・実呼出しA、RuleをGoへ丸投げ、古いArtifact |

同じGraph構造を利用できても、REAの資源移転、組織の所属履歴、ゲームの状態遷移、CSWの創造的仮説が同じ意味を持つわけではない。標準構造と分野別のRole／Operatorの組合せで表し、同一の実行意味へ無理に統合しない。Graphviz・Markdown・関数チェーンの糖衣表現は、出典と保存時の形式を保持する。新Core型や新Hostを増やすのは、既存表現では情報を失う反例を確認してから判断する。

### 16.7 三方式の比較実験：同じ一Ruleから成果を測る（計画・NOT RUN）

最初の実験は新しいDemoではなく、[#2621](https://github.com/hat47x/tei-platform/issues/2621)の正式Readerが明示的に選択する一つのTEI Markdown Sourceと、そこに含まれる既存Rule／Relationを対象にする。未受理の受注業務Mappingを正解扱いしない。

| 方式 | 実行内容 | 判断したい差 |
| --- | --- | --- |
| A：現行Go | 現行Go実装→Provider→CLI | 現実の修正・検証コストの基準 |
| B：記述のみTEI | TEIに宣言を置き、実処理は既存Goへ委譲 | 設計書・参照の効果と、生成能力の不足 |
| C：意味を含むTEI生成 | Rule／Relation／Data Contextから実動するGoを生成→同じProvider→CLI／Studio | 宣言変更が実動作へ追随するか、委譲部分と再作業を減らせるか |

三方式で共通に固定するのは、期待動作、Dataset、独立Expected、Provider、TargetとHost条件。BとCでは同じTEI Sourceのbyte・span・意味IDも固定する。AはTEI Sourceを消費しない対照群とし、その相違を評価票に残す。比較する指標は、専門家が維持する意味定義の量、生成Goが担うRule／Relationの範囲、Source変更から実Consumerの再確認までの時間、出典へ戻れない箇所、Mutant検出力、生成・実行コストである。行数や初回生成速度だけでは採用を判断しない。

**共通の拒否例**：
1. 宣言Sourceが実Loader／Generatorに渡っていないのに、構文合格だけで受理する。
2. Goへの単純委譲を、意味を含むコード生成とみなす。
3. 同名Node、多重辺、辺の向き、別Canvas出現を潰す。
4. NULL・空集合・partial・未知範囲・非表示Predicateを暗黙に完全扱いする。
5. 選択したProviderと実呼出しProviderが異なるのに、結果が同じため合格する。
6. Source移動、A→B→A、Plugin版変更、layout-only変更をすべて同じ失効とみなす。
7. AI候補や図面の局所変更を、Owner受理と独立再読込なしで意味正本にする。
8. 別々のBuild・Windows画面・Stage2の成功を足して、同一Attemptのセルフビルドと呼ぶ。

試験票とExpectedは既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)に置く。生成は[#1121](https://github.com/hat47x/tei-platform/issues/1121)、実Readは[#2586](https://github.com/hat47x/tei-platform/issues/2586)、Provider実選択は[#1251](https://github.com/hat47x/tei-platform/issues/1251)、Studio Stage1→Stage2は[#2831](https://github.com/hat47x/tei-platform/issues/2831)が引き続き担当する。研究専用Runnerや第二のEvidence正本は作らない。

### 16.8 専門PluginとCore昇格の判断、実装への引渡し

- 一つの専門領域にしか現れない要求でも、必要性が明確で標準構造に無理なく接続できるなら、Operator・Plugin・外部Providerとして提供できる。異分野での再利用は**汎用Coreへ昇格する際の有力な根拠**だが、専門実装を許さない条件にはしない。
- 異分野で同じ振る舞いが観測された場合でも、同じ意味・時点・Scope・Authorityであることを反証付きで示せるまで、共通の意味契約へ昇格しない。Core追加より既存の型／Role／Operatorで済むかを先に確かめる。
- [#4198](https://github.com/hat47x/tei-platform/issues/4198)のLifecycle Graphは、型付きGraphを生成入力にする研究候補として進める。正式Markdown ReaderとDesktop Stage2をGraph Compilerの完成待ちにしない。
- 最初のStudioセルフビルドは非PluginのBuild Subjectとして検収する。Pluginの宣言・選択・Build収録・実Loader・実呼出し・Grant・Effectはそれぞれ別資格。Plugin ManualやUpdaterの配送完成をセルフビルドの前提にしない。
- SUI／SHOは追加のread-only Consumer候補、CSW・VSクマは不足を検出する独立Pressure、Python／Solver／DOEは後続Target・Operator候補とする。いずれも当面のProduct P0を止めない。

**次の実装判断**：まずS0-A正式Readerで一Sourceの実消費を確認し、A／B／Cの同一Expected比較へ進む。CがAより複雑で実動作や変更追随の改善を示せなければ、共通化を広げずSource Fidelity・Generator・Provider資格の不足を直す。比較が成立しても、Stage2全体・業務Owner意味受理・外部Effectの合格は別途必要である。

### 16.9 製品Rule Readerの成立点を研究計画の基線にする（2026-11-15）

[main 7921b005](https://github.com/hat47x/tei-platform/commit/7921b005a44d325983d24ca2b8b58b0737dd778d)に統合された内蔵Language Readerを、§16.4のP0-Sに対する**最初の限定的な製品実装**として位置付ける。実コード（internal/workspace/authoring_language.go、rule_authoring_markdown_loader.go、internal/syntax/rule_authoring_markdown.go）で確認できる経路は、Workspace manifestの言語選択→ちょうど一つの内蔵実装を選択→同じLoadで得た原文からteiコードフェンスを解析→既存semantic.Validationへの登録→Source Indexの原文byte範囲の保持である。

未選択ReaderはTEI_MD_PARSER_UNBOUND、複数のReaderによる取り合いはTEI_MD_PARSER_AMBIGUOUSとし、規則ID重複・解析不能・未解決参照を曖昧な成功へ変換しない。PlanRuleSubjectEdit／ApplyTextEditの局所編集は原文Fingerprintとbyte範囲を照合して古い編集を拒否するが、**ファイルを保存したこと、意味が受理されたこと、生成物と実行を更新したこと**までは保証しない。

| 限定的に確認した実装 | 同じものとみなさない未成立事項 |
| --- | --- |
| 内蔵tei.rule-authoring/v0の明示選択・同一Load読取 | 外部Language PluginのLock解決・実ロード・実選択 |
| teiコードフェンス内の規則→既存Validation | Markdown表・Mermaid Graph全体の正式Reader、Window/SQL意味型 |
| 原文byte範囲・Source Index・局所編集計画 | Ownerの意味受理、保存後再取得、すべての表現形式の可逆編集 |
| Rule Sourceの構造的な照合 | Rule→Go生成、実Provider呼出し、CLI・Studio二Consumer、Stage2セルフビルド |

従前の「正式Readerの製品縦断は全面未実証」という記述は、この限定的成立点で読み替える。一方、§16.3のR2全体、P0-G／P0-R／P0-B、Graph Reader、Owner Meaning受理は未成立のまま保持する。既存[#2621](https://github.com/hat47x/tei-platform/issues/2621)、[#988](https://github.com/hat47x/tei-platform/issues/988)、[#1018](https://github.com/hat47x/tei-platform/issues/1018)が次のReader受入を担当し、新しいReader Registryや第二の意味正本を設けない。

### 16.10 A／B／C比較の第一実験を「変更に何が追随するか」で判定する

§16.7のA＝Go直接実装、B＝TEI記述＋Go委譲、C＝TEIから意味を持つGo生成を、まず既存Rule一件で比較する。AはTEI Sourceを消費しない対照であり、三方式の公平な共通条件は**同じ期待動作・入力・独立Expected・Target条件**である。B/Cだけは同じ選択済みTEI Source byte・意味ID・Reader版を固定する。Ruleは初回の生成差分と実動作を測るために使い、Graphの多重辺とWindowの移動集計は別の第二実験として扱う。

| 変更と負例 | Source／意味の予想される関係 | 実測で判定すること |
| --- | --- | --- |
| T1 説明や配置だけの変更 | 原文byteは変わり得る。受理済みRuleの意味変更とは限らない | 意味に無関係な変更で生成動作が変わらないか。Artifact再利用資格は別に確認 |
| T2 Ruleの対象属性・条件変更 | 意味変更候補 | Cで生成処理・独立Expectedの判定結果が追随するか。変更したbyte範囲から逆参照できるか |
| T3 入力Dataだけの変更 | Source／生成SQL・Goを変える必要がない場合がある | 同じArtifactで異なる実Resultを観測できるか。Read Scopeと時点を記録 |
| T4 同じ名前の別Subject・同端点の別Edge | 同じ表示名でも意味ID・関係Occurrenceが違う | 同一化・非表示を理由に誤ったRule／Relationを選ばないか |
| T5 Provider・Plugin版／現在Grantの変更 | Sourceが同じでも実行資格が変わり得る | 実際のselected／loaded／invoked／authorizedを別々に照合するか |
| T6 Source移動・内容変更後に元へ戻す | 同一byteになっても変更履歴と実Attemptが同じとは限らない | Source再解決と依存更新・再資格化を別票で確認できるか |
| T7 Reader未選択／曖昧、Rule二重定義 | 対象Sourceが確定できない | 部分的なLoadを成功として扱わず、明示的に拒否するか |
| T8 Stage1生成物とStage2実Processの不一致 | Buildの観測版が違う | 二回Build一致や別試行の実行結果をセルフビルド成功に合算しないか |

**計測項目**は、専門家が更新する意味の記述量、意味を担う生成済みRuleの件数／対象Rule総数、委譲の範囲、Source位置から生成処理・実行結果まで追跡できる割合、変更後の再検証時間、Mutantの検出件数／評価対象数、生成・実行の資源消費とする。分母が未知なら割合を算出せず、部分測定と表示する。同一結果が出たことだけでは、同じSource／選択Provider／作用を経由した証明にはならない。

標準Scenario正本は[#1180](https://github.com/hat47x/tei-platform/issues/1180)、独立Expectedと判別力は[#2514](https://github.com/hat47x/tei-platform/issues/2514)、Source失効は[#2600](https://github.com/hat47x/tei-platform/issues/2600)、Generatorは[#1121](https://github.com/hat47x/tei-platform/issues/1121)が担当する。この表は既存Ownerへの受入候補であり、新しいテスト実行基盤を採用するものではない。

### 16.11 調査範囲が不完全なときに証明できること

BRMSのUnique／No Match、組織二時点Query、REA関係、Windowの集計結果は、いずれも**規則・関係の対象集合**と**入力Dataの取得範囲**を区別しなければならない。ここで必要なのは、巨大な共通Closed World Engineではなく、既存Function Data ContextとRead Resultのどの欄が不明なのかを明示することである。

- 観測済みの二つの適用Ruleが確定し、両方が独立に検証できれば、その範囲で競合の存在を証明できる場合がある。ただしRule集合全体が不明なまま、唯一該当・該当なしを断定しない。
- 一件のRowを取得できても、全件集計やWindowのFrameに必要なRowが揃ったとは限らない。TOP1やページ取得をCompleteと呼ばず、必要集合と取得根拠を別に記録する。
- 既存[#4660](https://github.com/hat47x/tei-platform/issues/4660)のSQLite Window回帰は、生成したSQLと実DB結果の独立Expectedを照合するC0の証拠である。Windowを正式Markdownから意味解析し、生成SQLへLoweringしたC1/C2ではない。
- 実行結果の一致とSource同一性、Provider選択と実呼出し、Receipt取得とResourceの独立再読込、表示済みと操作可能な配布UIは、それぞれ別のClaimで扱う。資料やPRに成功と書かれていても、exact HEAD／実Attemptと現在版を結び付けてから利用する。

必要Ruleの母集団、必要Input集合、対象時点、取得結果の粒度、未知／欠損／非開示、実Consumerへ届いた情報を既存[#2586](https://github.com/hat47x/tei-platform/issues/2586)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)の評価に添付する。情報が不十分な判定はunknown／partialのままにし、「不存在」「同値」「完了」を推測で作らない。

### 16.12 第一受入と第二受入を分ける実行順

1. **第一受入（Rule）**：内蔵tei.rule-authoring/v0の選択済みSourceについて、Load時の原文、Rule ID、意味Role、Source Index、局所変更、既存Validationの実評価を一つの固定Workspaceと負例で照合する。まずReaderが実際に何を消費したかを確定し、その後にCのRule→Go実生成を追加する。
2. **第二受入（Window）**：[#4660](https://github.com/hat47x/tei-platform/issues/4660)の既存七行SQLite C0をそのままExpectedとして使う。正式な表／WindowのRoleとPartition・Order・Frame・NULLの意味が受理された場合に限り、生成SQL／実SQLite／結果表への接続を検収する。ReaderがRuleしか読まない現状をWindow C1達成としない。
3. **第三受入（独立Consumer）**：[#1251](https://github.com/hat47x/tei-platform/issues/1251)・[#2586](https://github.com/hat47x/tei-platform/issues/2586)により、通常CLIの実Provider・実Consumerへ接続する。Studioのread-only Inspectorは同一Source／Scopeの独立表示として対照する。SUI・SHO・MCPは必要性が実証されるまでP0のHard Gateにしない。
4. **Desktopの別受入**：[#2831](https://github.com/hat47x/tei-platform/issues/2831)・[#4583](https://github.com/hat47x/tei-platform/issues/4583)で、生成Inspector・配布Asset・Wails WebView2実画面・Stage1→Stage2を一つのexact HEAD／実行根拠へ接続する。Reader／Window研究の成果をStage2の完了証拠に合算しない。

**停止条件**：BとCの差が「Go呼出しを生成した」だけにとどまり、TEI Sourceの意味変更が生成処理と独立検証結果へ反映されない場合は、Cの研究評価を保留する。範囲・時点・対象集合・選択Providerが不明ならR2へ昇格せず、最小の不足を既存Ownerへ返す。

**今回追記の状態**：製品内蔵Rule Readerと既存SQLite C0のコード・履歴を根拠に、研究計画を再基準化する。A/B/C比較の実測、Rule→Go生成とProduct Consumer同一Attempt、Window C1/C2、全体CIの成功、Studio Stage2、Owner Meaning受理はこの文書追記では**NOT RUN／NOT PROVEN**である。

### 16.13 Product Rule Readerと独立Consumerの成立点を再基準化する（2026-11-15）

内蔵tei.rule-authoring/v0の実装に加え、main統合済み[PR #4890](https://github.com/hat47x/tei-platform/pull/4890)は製品Workspace.LoadでReaderの選択・実消費・二つの規則・同一Load由来のSource IndexをGo回帰として固定した。説明文だけの変更による旧Index失効、未選択・不明版の拒否も扱う。[PR #4891](https://github.com/hat47x/tei-platform/pull/4891)は同一Loaded Resultの正規化ValidationからInspector／Traceの原文位置までを比較し、text説明ブロックの第三の規則を正式な意味として扱わない。**mainへの統合と、最終HEADに対する各試験・リポジトリ全体CIの合格は別々の事実である。**

| 既存の実証 | 次に閉じるべき境界 | 引渡しOwner |
| --- | --- | --- |
| 選択済みMarkdown Rule→Validation→Source Index（#4890） | 同じSource Ruleを実Generatorが消費した記録 | #2621／#1121／#4544 |
| Source→Inspector／Traceの一貫性（#4891） | 正しい参照位置から意味を含む生成処理と実行結果へ到達 | #1121／#1163／#1251 |
| SQLite WindowのSQL生成と独立実DB観測（#4660） | 正式Markdown表／WindowのRole・Frameを受理し、既存SQL GeneratorへLowering | #988／#2387／#2586 |

RuleのReaderが成立しても、それは公開Function Entryの生成・選択Pluginの実Invoke・意味のOwner受理・Studio Stage2を保証しない。正式Graph Readerも別の受入である。#4890と#4891の似た試験結果は二つの独立した製品能力として足し算せず、共通のSource ID・byte・Rule ID・Scopeを一致させて利用する。

### 16.14 三方式A／B／Cの比較は「改訂が実動作を変えるか」から始める

§16.7のA（現行Go）、B（TEI定義＋Go委譲）、C（TEI定義→判断処理を含むGo生成）は、**実装上の起点が異なる対照群**である。AにTEI Sourceの実消費を求めず、三方式で期待動作、入力Dataset、Target条件、独立Expectedを一致させる。B/Cに限って同じ選択済みMarkdown Source、Rule ID、Reader Contract版をPinする。比較する前に、BとCで生成／委譲した範囲をコード・依存関係から分類する。

**最初の対象**は既存Fixtureのsales.order_line.quantity_positive。数量が正である正例と、0／負数を区別する独立Expectedを使用する。NULL・欠損・未取得は現行Ruleの意味が未定義なら自動で0やfalseへ潰さず、別に未対応として記録する。第二段はsales.order.lines.line_number_uniqueを使い、同一受注内の重複と別受注の同番号を混同しない。Graph多重辺・Window計算・実DBは最初のRuleが実生成／判別できた後に別Pressureとして加える。

| 一因子対照 | 意味／生成に対する期待 | 必要な実観測 |
| --- | --- | --- |
| 説明文だけを編集 | Source byteとSource Indexは変化・失効し得る。Ruleの意味と実計算は不変の候補 | 新Indexへの再取得、不要な意味変更の不在、Artifact再利用の別資格 |
| positive Ruleの属性・条件を変える | 対応する意味処理が変化すべき候補 | 元Rule→Generator入力→生成Go byte→独立テストの結果差分 |
| 実行Inputだけを変える | 同じSource・ArtifactのままResultが変わり得る | 実Read／入力粒度・時点／OutputとProviderの実Invocation |
| Generatorだけを差し替える | Meaningは不変でもArtifactと資格は変化し得る | Generator版と選択Candidate、実行された生成物、独立Expected |
| 同じ結果を返す別Providerを選ぶ | 値の一致は選択契約の一致ではない | selected／loaded／invoked／authorizedを別に観測 |
| SourceをA→B→Aと変更する | 現在byte一致で旧Attemptの証拠が自動復活しない | 更新履歴、依存Closure、現在Grant／Toolchainの再資格化 |

Cの成立には、**変更したRuleの意味から少なくとも一つの判断処理が生成され、その処理が実際の実行経路で使用され、意味変更に対応する独立テストの結果が変わる**ことを要求する。Goの関数呼出しだけを生成して元の業務ロジックへ委譲するBを、Cへ数えない。正しいコードを生成したことと、現在Hostの権限で実Providerを使用したことも分ける。

### 16.15 研究の評価票は成果・対象・検証能力を直交させる

各比較の記録は新しいEvidence Storeでなく、既存[#1163](https://github.com/hat47x/tei-platform/issues/1163)の実Attempt、[#1180](https://github.com/hat47x/tei-platform/issues/1180)のScenarioと[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedを参照して構成する。少なくとも次を別欄にする。

| 欄 | 必須の記録 | 禁止する推定 |
| --- | --- | --- |
| 対象・Source | Workspace／Rule ID／元byte・span／Role／Reader版 | 出現したファイル名だけで実消費済みとする |
| 意味・生成 | Ruleの受入状態、Generation Intent、Candidateと実Generator版、Generated／Delegated範囲 | Parser合格・AI候補・文書説明をOwner受理とする |
| 実行・提供 | Artifact byte／Toolchain、selected／actual Provider、Host、Grant、Attempt | 値が同じなら実行経路も同じとする |
| 独立Expected | 由来、Scope、正例／負例、Mutant、必要な対象集合、分母 | 実装から正答を自己生成する／未取得を合格に数える |
| Consumerと失効 | Consumerが受領したSource・版・Result、unknown／partial、依存変更後の再資格 | 内部Go試験だけで製品全体・Studioの合格とする |

測定するのは単純な生成行数ではなく、**意味を実生成できたRuleの件数／明示的に選んだRuleの総数、独立に殺せた非等価Mutant／実施対象、Source→生成処理→実Consumerへ追跡可能な対象、改訂から再確認までの工数**とする。母集団不明なら割合は出さない。評価者、実装者、Expectedの作成者が同じAI Sessionの場合には独立性を自己申告で保証せず、事前固定したExpected／未開示Holdoutを別管理する。少数例の初回成功を製品全分野の正しさへ一般化しない。

### 16.16 分野横断への昇格は「同じ構造」と「同じ意味」を区別する

第一縦断のRuleが成立した後、独立の二つのPressureで一般化を検討する。

- **Graph／設計モデル**：同名別IDのNode・別ID多重有向辺・向き反転と表示Layoutを使い、Source同一性とProjectionの非単射性を検証する。図が似ていてもRelation identityや業務上の意味が同じとは限らない。三要素Modeler・REA・SUIの既存Ownerへ引き渡す。
- **Window／数理Toolkit**：既存七行SQLite C0のFrame変更・NULL・計算の入力集合を、正式Role／Operator→Generator→実SQLへ接合する。Frameの変更で計算結果が変わることと、表示だけの変更で意味が変わらないことを独立Expectedで検証する。専用Solver／Python Target／NoSQLを最初の必須条件にはしない。

二つのPressureが同一の標準構造を利用できても、業務上の意味・時点・Scopeが異なるなら同一Core意味契約へ自動統合しない。専門Plugin／Toolkitで実用性を満たせる場合はそこに残す。新Coreへの昇格は、既存型・Role・Operatorでは情報を失う反例と、専門実装では解消できない理由を示した後に[#2495](https://github.com/hat47x/tei-platform/issues/2495)／[#4350](https://github.com/hat47x/tei-platform/issues/4350)のOwnerが判断する。

### 16.17 次の最小PRとCIの取扱い

**次に閉じる一件（§16.22〜16.23で更新）**は、main #4911の局所Rule→生成Goを、既存Builderの実消費とArtifact／独立Expectedへ接続するR2である。既存Generator候補[#2016](https://github.com/hat47x/tei-platform/issues/2016)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)を再利用し、汎用Generator DSLや新Selectorを先に作らない。生成Goを通常CLI／実Providerへ繋ぐPRと、Studio Stage1→Stage2のPRは、第一Ruleの静的検証から分けて実行してよい。両経路を一本の成功に合算する前にSource／Toolchain／Artifact／Provider／Consumerの対応を実測する。

**停止線**：Readerだけ通ってGeneratorが選択されない、Goのdelegateしか生成しない、元Rule改訂と出力の対応が分からない、Unknown/partialの必要条件を満たしていない、実Providerが未呼出し、独立Expectedの由来がない、これらの場合は不成立の段を明記して次のOwnerへ返す。Studioの正式Wails配布Asset・Windows画面・Stage2実Processは別の製品Exitであり、研究評価のために全体P0を変更しない。

なお、[PR #4885](https://github.com/hat47x/tei-platform/pull/4885)のexact HEADのCache CIは成功、Repository Healthは失敗であった。直近の[#4890](https://github.com/hat47x/tei-platform/pull/4890)のCIでもCache成功に対し一部Studio／Self-build系が失敗し、全Workflowの確定を待つものがあった。これを本研究計画のPASSとせず、実コードPRを統合する際には、そのPRのHEADでGo build・対象テスト・必要な製品入口を確認し、別レーンの失敗原因と分離する。未接続db-introspect入口の修正候補[#4895](https://github.com/hat47x/tei-platform/pull/4895)／[#4896](https://github.com/hat47x/tei-platform/pull/4896)は**競合する別方針**であり、本計画で一方を勝手に採用・重複マージしない。

**この追補の性格**：既存研究計画に具体的な比較実験と受入判定を引き渡す。新しいRule→Go生成の実行、通常CLI／実Provider、Graph Reader、Window C1/C2、独立Consumer E2E、Stage2全体、業務Owner Meaning受理は**今回NOT RUN／NOT PROVEN**。

### 16.18 ノードベースの構成を標準Operatorとプロセスモデルへ接続する

Wailsの[ESP Studio紹介](https://wails.io/docs/community/showcase/espstudio/)と[Node-REDの基本概念](https://nodered.org/docs/user-guide/concepts)・[ノード開発](https://nodered.org/docs/creating-nodes/)は、視覚的な接続と再利用可能な処理部品がIoT／イベント駆動アプリケーションに有効な設計例である。一方、ノード専用の新言語・新Runnerを作ると、通常のTEI Function／Process Flow／CLI／Generatorと別体系になる。この用途では**ノードを意味の正本とせず、標準Operator／Function／Entryなどの型付き契約をGraphに投影する**方向を研究採用候補とする。具体的なNode-RED互換、ESP Studio採用、Cloud運用は未決定。

既存の標準データ構造（Record、Collection、Relation、Graph、Event、時系列等）と[#2495](https://github.com/hat47x/tei-platform/issues/2495)のFacet、[#2620](https://github.com/hat47x/tei-platform/issues/2620)の意味Roleを先に使う。Nodeは対象を参照するOccurrenceであり、**Operatorの定義**（入力／出力／型／Error／Effect／実装候補）と、**Flow内のNode配置**（識別子／Port binding／接続）と、**Canvas上の見た目**（座標／折畳み／色）を分離する。あるOperatorをFlowから外しても、Function、Script、通常API、表形式の関数チェーンから同じ契約で利用できることを第一の再利用条件とする。

Graphには構造上のEdgeと意味上のEdgeを混同させない。少なくともデータ依存、制御遷移、イベント配送、状態参照、Effectの順序制約はRoleで区別する。同じ有向Graphでも、DAGとしての処理、循環を持つ状態機械、長寿命のイベントストリーム、業務の承認Flowは異なる実行規則を持つ。閉路を一律禁止／許可せず、採用されたFlow Roleと実行契約に基づき検査する。多重辺・同名Node・Portごとのcardinality／順序・NULL／missing／unfetched・Error経路を勝手に一つへ潰さない。

### 16.19 最小の再利用単位と、Service／Node群の導入順

| 部品群 | Nodeとして提供する候補 | Nodeを使わない再利用先 | 導入時の確認事項 |
| --- | --- | --- | --- |
| 純粋変換 | 型付き入力、Map／Filter／Join、Rule評価、単位換算 | TEI Function、Query、Generator、CLI | 決定性、NULL／欠損、範囲、順序、多重度、Source span |
| Flow制御 | 分岐、結合、反復の明示条件、エラー分岐 | 業務Process、Script、Scenario | 条件評価・未解決Branch・閉路／停止条件・再入 |
| Event／状態 | Manual／Schedule／Webhook／MQTT起動、Timer、状態読書き | Entry／Trigger Provider、状態遷移モデル、Batch | 時刻・順序・配送回数・状態のScopeと永続性。Broker／SchedulerをCoreに内蔵しない |
| 外部Connector | HTTP、DB、File／Object Store、外部API、Message Broker | Data Provider、ETL／MFT、共通Application API | Version／Lock／credentialの帰属、Retry安全性、partial取得、外部Effect |
| 公開と観測 | Response、Webhook Entry、ログ・Metric、独立Test／Inspect | CLI／Web／Desktop／MCP Consumer、監査 | Entry公開と内部Functionの差、権限・Source秘匿・実Output／Effect受領 |

最初から全てのNode群を実装しない。初期対象は**純粋変換を含む二〜三Operatorの読取り専用Flow**とし、Graphで選んだOperatorが通常のFunction入口からも同じ契約で使えるかを比較する。簡易API・マッシュアップ・IoT・クラウドFlowは有力な製品用途だが、通信・認証・秘密情報・長期実行を含むので、読取り専用の実Provider縦断と型付きEntry公開が成立してから拡張する。用途別のNode Palette／Toolkitは、既存Plugin Contractと公開Manualの組合せで提供できるかを先に確かめ、専用Registryを作らない。

### 16.20 ノードFlowの第一Headless実験と独立反例（計画・NOT RUN）

第一実験は既存の選択済みMarkdown Ruleを、入力→型付き変換→Rule判定→Resultという**明示的なGraphの一経路**へ接続する。各Nodeが参照する既存Operator／FunctionのID、Source byte、契約版、入力・出力Port、Dependency、Target生成物を固定する。同じ処理をノード図なしの通常Functionチェーンでも実行し、[#1121](https://github.com/hat47x/tei-platform/issues/1121)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)の生成選抜と[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedを共有する。実製品Readerがまだ解釈できないGraph記法はReference候補として明示し、正式受理を装わない。

| 反例 | 不適格となる振る舞い |
| --- | --- |
| NF-01 同名の二Node・同端点の別Edge | Node／EdgeのOccurrenceを暗黙に統合、片方の処理を消失 |
| NF-02 出力Portの型／単位／cardinalityと次入力が不一致 | 暗黙変換で意味を変える、欠落Portを適当な既定値で補う |
| NF-03 Data EdgeをControl／Event Edgeとして実行 | Source順でたまたま成功しただけで、必要条件を満たしたと誤認 |
| NF-04 未指定の循環／無限反復、並列Mergeの順序不明 | 停止条件・順序の意味を説明せず成功とする |
| NF-05 Node表示の位置・色だけ変更 | 意味Revisionや生成コードが不必要に変化する |
| NF-06 Operatorの版・Source・Plugin Lock変更 | 旧Artifactや旧Consumer Outcomeを無条件に現在のPASSへ再利用 |
| NF-07 選択Connector=B、実呼出し=A、同じ結果 | Selectedとactualの不一致を値一致で見逃す |
| NF-08 Event再送／Timeout／Effect unknown | 非冪等Effectを承認なしで再実行し、二重処理を生じさせる |
| NF-09 外部Actorが公開Entry／Scope／Grantを偽装 | 内部Nodeの存在を公開許可に読み替え、Hostの現在認可を迂回 |
| NF-10 Sourceの局所変更とCanvas Patchが競合 | 古いbyte範囲・間違ったSubjectを上書きし、そのままBuildする |

**初回の合格条件**：同じRule／同じInputについて、Node Graphと通常のFunctionチェーンが同じ独立Expectedを満たし、同時にNode／Edge identity・型・実選択Operator・Source参照の差異を隠さないこと。Graphの配置だけを変えた場合は意味結果を維持し、意味を変えるPatchでは生成結果の局所変化を確認する。実Provider／Cloud Endpoint／Studio Canvasへの展開は、この初回合格から独立した後続段階で判定する。

### 16.21 Flowから実サービスへ進む順序とOwner境界

1. **N0 構造と意味契約の棚卸し**：既存Graph・Process Flow・Function／Operator・Lifecycle GraphのID／Source／Roleと不足を照合。[#4198](https://github.com/hat47x/tei-platform/issues/4198)がLifecycleとGraph Patch、[#2495](https://github.com/hat47x/tei-platform/issues/2495)／[#4350](https://github.com/hat47x/tei-platform/issues/4350)が標準構造の分類、[#988](https://github.com/hat47x/tei-platform/issues/988)がOperator意味を担当する。新Core Graph型の採用は保留。
2. **N1 CLI-firstの型付きGraph確認**：Ruleを含む二〜三Operatorのデータ経路をHeadlessで解釈・検査し、通常Functionチェーンと同一意味を比較。未対応のSource Grammarはunsupportedとし、既存[#2621](https://github.com/hat47x/tei-platform/issues/2621)のReaderへ必要最小限の差分を引き渡す。
3. **N2 Generator／実Consumerへ接続**：Graphから選択済みOperatorを実TargetへLoweringし、Goへの単純委譲だけでない生成処理と通常CLIの呼出し・独立Expectedを追跡。[#1121](https://github.com/hat47x/tei-platform/issues/1121)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)／[#2586](https://github.com/hat47x/tei-platform/issues/2586)の既存Ownerを用いる。
4. **N3 Studio編集は既存ModelのProjectionとして実装**：[#1824](https://github.com/hat47x/tei-platform/issues/1824)のWails UIでNode／Edgeの選択・移動・接続を型付きPatchとして表現し、保存後再読込・Source位置・競合を照合する。UIの実装によって独立したFlow意味正本を作らない。全体P0の非Plugin Stage1→Stage2（[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)）を阻害しない。
5. **N4 外部Trigger／API／クラウドサービスへ展開**：[#4495](https://github.com/hat47x/tei-platform/issues/4495)のEntry／Trigger／Invocation、[#3422](https://github.com/hat47x/tei-platform/issues/3422)の共通API・Host受理、[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1251](https://github.com/hat47x/tei-platform/issues/1251)のPlugin実選択に接続する。Webhook／MQTT／Scheduler／DB書込みは必要なProvider・認可・Effect／Retry資格が証明されたものから採用。Node-REDやenebularに似たサービス機能を最初からTEI内蔵Cloud Hostとして実装しない。

**評価と採否**：別用途（APIマッシュアップ、IoT、B2C、科学実験、業務Workflow）を拡大するのは、N1／N2で同じ標準OperatorがNode外から再利用でき、型・対象・権限・Effectの不一致を独立に検出できた後とする。第二のRunner／Registry／Scheduler／Hostを新設する提案は、既存のOperator、Target Generator、Plugin Provider、外部Hostで解決できない最小反例を示してから検討する。N0〜N4は**研究から製品へ渡す段階案**であり、正式Node Flow DSL・Runner・Editor・Cloud Hostの実装完了を示さない。

### 16.22 Rule生成Goの実装を研究評価の基線へ昇格する

[main統合済みPR #4911](https://github.com/hat47x/tei-platform/pull/4911)（merge `eeafd9cbea42b2dd430029c628ac0a5e3cf292d1`）により、§16.14の「C：TEIの意味を担うGo生成」は、**一種類のRuleに限って実装が存在する**状態となった。実装は`internal/semantic/validationgen/positive.go`の`GeneratePositive`で、製品`Workspace.Load`が選択・正規化した`semantic.Validation`と解決済みの`std.decimal`型を引数に、`value.Sign() > 0`という判断処理を含むGo Sourceを生成する。既存`validationeval.Source/Result`を共有し、`validationeval.Evaluate`を呼ぶだけの委譲ではない。

同PRのGo試験は、既存の選択済みMarkdown SourceからRule ID・元byte範囲・属性型を照合し、生成Goを別Processの`go run`で実行して、正値／ゼロ／負値／NULL／欠損を固定Expectedと比較する設計である。属性の変更で生成Goが変わること、未対応Kind／型／Relationを拒否することも試験対象に含む。**コードと試験のmain統合は確認済みだが、当該exact HEADの全体CIとFocused Testの成功は別途確認する。** PR実装が出現しただけで実試験PASSやR2を宣言しない。

| 到達点 | 現在の範囲 | 混同しない次の資格 |
| --- | --- | --- |
| R0 Product Source／意味 | `tei.rule-authoring/v0`選択、正規化Validation、Source Index、Inspectorの限定経路 | Ownerが業務意味を正式受理したという主張 |
| R1 局所Go Lowering | `positive`＋`std.decimal`の判断分岐生成、別Process試験コード | 製品Builderへの収録、選択Generator／Pluginの実使用 |
| R2 製品Build | **未確認**：実BuildIntent→Generator→Generated Source→ArtifactSet | 外部の試験用`go run`のみでBuild済みとする主張 |
| R3 通常CLIと実Provider | **未確認**：Entry・実選択Provider・実Invocation・Result | 参照Source／模擬Providerだけで製品実行完了とする主張 |
| R4 Studio／Stage2 | **未確認**：配布Asset、実Windows、Stage1→Stage2再入 | Go単体・別CIのUI成功を合算する主張 |

このR0〜R4は**研究縦断の作業段階**であり、§16.3の研究資格や[#1119](https://github.com/hat47x/tei-platform/issues/1119)の正式製品Gateを置き換えない。

### 16.23 R2で必要なものを「生成コードが使われた証拠」に絞る

次の最小実装は、別のGeneratorや専用Runnerの作成ではなく、**既存Builderに`GeneratePositive`の出力を実際に消費させる一往復**とする。対象を`sales.order_line.quantity_positive`一件、Sourceを既存の選択済み`internal/workspace/testdata/tei-md-rule`に固定し、以下の証拠を同じBuild Attemptにまとめる。

| 証拠 | 必要な観測 | 拒否する偽陽性 |
| --- | --- | --- |
| Source／Meaning | ManifestのLanguage ID／版、読取時の原文SHA・byte span、Rule ID／属性型、意味受理状態 | ファイルが存在するだけ／別時点のParse結果を流用 |
| Generator選抜 | 選択Candidate ID／版、実呼出し実装、InputにしたValidation、未対応Kindの拒否 | 選択Bだが実際はAを呼ぶ、手書きGoにすり替える |
| Build入力 | 生成したGoの実byte・hash、Builderへ渡したfile／package／依存閉包、Toolchain版 | 生成しただけでBuilderが読まない、別SourceをBuild |
| Artifact／実行 | Builderのactual read、成果物byte・Build Attempt、別Processによる生成処理の呼出し | 同等の値を返す別実装／前回Artifactを成功とする |
| 独立Expected | 正値・ゼロ・負値・NULL・欠損、および意味を変えたMutantの検出 | 実装からExpectedを生成する、試験が0件／SkipでもPASS扱い |

**一因子の変化**は、(1) 説明文だけの変更、(2) 対象属性の変更、(3) Generator版のみの変更、(4) SourceをA→B→Aと戻す、(5) 実Artifactを古いbyteへ差し替える、の五つを最初に固定する。原文Indexが失効しても意味上同じ場合があるが、再利用資格が自動復活するわけではない。変更によって必要なBuilder／Artifactだけが再評価されるかを[#2600](https://github.com/hat47x/tei-platform/issues/2600)へ渡す。Build入力とSource Closureは[#2595](https://github.com/hat47x/tei-platform/issues/2595)、Loweringは[#1121](https://github.com/hat47x/tei-platform/issues/1121)、生成器候補の構成は[#4544](https://github.com/hat47x/tei-platform/issues/4544)を正本とする。

**R2合格条件**は、実Builderが選択済みRuleから生成したGo byteをそのBuild Attemptで消費し、そのArtifactから実行した判断が独立Expectedを満たし、Source／Generator改訂時の失効と再生成を実測できること。StoreへのPutやCode Generation Previewは、実Buildの代替にはならない。未解決のTarget／Provider／Lockを黙って補完せず、必要な最小不足を返す。

### 16.24 R3／R4へ進む際も、業務機能とUI／Nodeの入口を増やさない

R2が成立したら、既存[#4495](https://github.com/hat47x/tei-platform/issues/4495)の公開Entry／型付きInvocation、[#1251](https://github.com/hat47x/tei-platform/issues/1251)のPlugin／Provider実選択、[#2586](https://github.com/hat47x/tei-platform/issues/2586)のFunction Data Context／実Readを通じて、**通常`tei` CLIがその生成Artifactを使った**ことを確認する。内部Ruleが読めることと外部に公開できることは別であり、未公開のRuleを自動的にAPI／Webhook Entryへ昇格しない。選択・ロード・実呼出し・現在Grant・実Resultを各々観測し、通信成功・業務判断・永続Effectを取り違えない。

Node-RED型Graph、BRMSの判断表、Wagby型の入力検査、三要素Modeler上のRule表示は、**同じ意味契約への異なるAuthoring／Projection／Composition**として扱う。ノード構成で使うために第二Rule Engine、保存用の新意味正本、専用HTTP Host、別の認可器を増設しない。Node Flowの最小受入N1／N2（§16.20〜16.21）では、このR2／R3の実行契約を再利用する。Graph用Readerや動的Event配送・Cloud APIは、既存Rule Generatorの成功から自動的には成立しない。

Studio側のR4は[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)が既存の非Plugin Stage1→Stage2に沿って検収する。生成Workbench・埋め込みAsset byte・実Windows WebView2・Stage1実ProcessのStage2再入を同一対象版へ結ぶ。新Rule生成機能をStudio構築の追加Hard Gateとはせず、採用する場合に必要なSource／Generator／Artifactの追跡義務を既存Buildへ渡す。

### 16.25 他分野への反映は「先に責務を収め、次に比較する」

他領域で新しく必要とされた能力は、表現形式や製品名によって別の正本を作らない。例えば[Wagby 11機能とのアウフヘーベン PR #4907](https://github.com/hat47x/tei-platform/pull/4907)の責務分類を横断研究に適用し、重複を避ける。

| 需要 | まず収める既存責務 | 新方式が必要になる場合の反証 |
| --- | --- | --- |
| 入力規則、条件付き必須、BRMS決定表 | Validation／Rule、Expression、Data Context、独立Expected | 単なる表示制御では実判定・取得範囲が表現できない |
| Node Flowの結線・Web API公開 | 標準Graph＋Role、Function／Entry、Operation／Provider | 既存契約でPortの型・Scope・実行順・Effectが失われる |
| REA・組織・時点・複合参照 | Entity／Relation／Occurrence、時点Facet、Mapping／Query | 同じキーでも異なるOccurrence／時点の意味が失われる |
| UI・帳票・KaTeX／Markdown表 | 意味モデルからのProjection、元Sourceへ戻る編集契約 | Rendererの都合で業務意味や数式評価が変化する |
| Studio・SHO・SUI・MCP | 共有Operation／Read-only Inspect、各Consumerの適正なAuthority | 同一対象・版・Scopeなのに入口別に検証を迂回できる |

最初にCoreへ昇格させるのではなく、既存のStandard Type／Role／Operator／Pluginで説明できる範囲と損失を、[#2495](https://github.com/hat47x/tei-platform/issues/2495)／[#4350](https://github.com/hat47x/tei-platform/issues/4350)へ具体的な反例として返す。数学・統計Toolkit、Nodeサービス、Wagby比較の別途P0を増やさない。

**今回の受入状態**：PR #4911で局所Go Loweringのコード・試験はmainへ入ったが、当該exact HEADの全CI、R2／R3／R4、正式Graph Reader、実Provider／外部Effect、Ownerの意味受理、異分野での汎用Core採用は**NOT PROVEN**。その不足を埋める次の差分は、新しい形式の追加より**既存Builderが実生成Goを読んだか**の実証を優先する。

### 16.26 実装・文書・成果物を往復させる研究の現在位置（2026-11-15）

前節のR2着手順は維持するが、**何が既にできているか**を次のように訂正する。[PR #4911](https://github.com/hat47x/tei-platform/pull/4911)の局所Rule→Go生成に加え、mainには`tools/reference-go-build-from-plan/validationgen_build_binding_test.go`が収録されている。これは選択済みMarkdown Ruleから生成Goを作り、既存参照Builderの`-isolate`経路でGo package／moduleを実読込して成果物・Lock・実バイナリの結果を照合する**参照Build検査コード**である。正式製品BuilderがManifest上のMarkdown Source・選択Generator・生成Goの因果関係を同じBuild Attemptで束縛した証拠ではない。[製品R2の正本§14.5〜14.8](../design/PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)を参照し、新しいBuildPlan正本は作らない。

並行して[実装→モデルのドッグフーディング](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)、[文書手法とアプリケーション抽象の合成](../design/APPLICATION_ABSTRACTION_DOCUMENT_METHOD_WEAVING_2026-11.md)、[宣言の合成とNode投影](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)がmainへ統合された。これらは**設計・実証計画**であり、Go→Graph／DSLの自動逆変換や正式Node Editorが既に製品実装されたことを示さない。新しい研究実験は、三文書の検証番号（I2M／DW／DC）を参照し、第二の独立Expected・採用Gateを作らない。

### 16.27 「同じ意味」と「同じ証拠」は別の等価性として評価する

二つのSourceが同じ型付きRuleを表現しても、同じSourceではない。逆に同じ図の形や同じテスト結果であっても、意味や実行したコードが同じとは限らない。既存のWorld／Model／Artifact RevisionおよびSource Index／Attemptの証拠を、以下の**比較観点**に分ける。新しい共通SchemaやFingerprint方式は提案しない。

| 比較する関係 | 判定に必要なもの | 成立しても保証しないこと |
| --- | --- | --- |
| Source同一性 | Reader選択、原byte、Source位置、当該Workspaceの版 | 内容が正しいこと・Owner意味受理・実行許可 |
| 意味同値 | 解決したType／Rule／Scope／Operator意味、NULL・欠損・時点・粒度の条件 | Source IndexやRevision、可逆編集の同一性 |
| 生成物同値 | 選択したGeneratorとTarget、実生成byte・依存／Toolchain | 別のBuild Attemptの入力完全性・現在利用資格 |
| 実行結果同値 | 実Artifact／実Providerの呼出し、Input集合・時点、独立Expected | 同じ生成元・同じGrant・永続Effect／外部受領 |
| 表現・編集同値 | 対象・Role・Source Slot・Loss、Projectionの変更可能範囲 | 表示IDやGraph配置から元意味を一意に逆算できること |

最初の対照は次の三組とする。**(E1)** 明示選択したMarkdown Ruleと従来の`.tei` Validationを別々にProduct Loadし、解決済みRule・属性型・生成Goが同値でもSource指紋・位置は独立に保持する。**(E2)** Markdownの説明文だけを変えると、旧Source Indexは失効するが、再Loadした意味・生成Goは変化しない。**(E3)** Ruleの参照属性や条件を変えた場合は、実Read先・生成分岐・独立Expectedの関係が変わる。**実装状況の更新（§16.30）**：E1／E2の回帰は`internal/semantic/validationgen/positive_surface_identity_test.go`、E3の型付きRule→Read先変更・別Process対照は`positive_mutation_product_test.go`等として**現在のmainにファイルが存在する**。先行PR #4973／#4970は未マージのまま終了しているため、それらのPRを「統合済み」とは扱わない。main収録と、対象試験のexact HEAD実行・成功は別途確認する。

ここでSourceの字句差異が無条件に「意味不変」となるのではない。**同じ意味と判定できるReader／Role／型・Scopeの契約が固定されているときだけ**、該当する生成物の再利用候補とする。Sourceの改訂やA→B→Aが起きた後のOwner受理・Grant・実Attemptは、出力Go byteが同じでも自動復活しない。

### 16.28 文書の抽象化をアプリの機能へ編み込む、二つの保存条件

第一は**意味の保存**。文章の説明、Markdown表、Graph、Rule／Functionチェーン、Node Viewは、それぞれDefinition／例示／候補／試験／投影といったRoleを明示する。引用表や`text` Fenceを自動でRule化しない。同じSubjectの表現間変換で、Type・Relation identity・Cardinality・集合の完全性・時点・Operator版に不足があるなら、表示は可能でも実行へ昇格せず`lossy`／`unsupported`とする。とくにNodeの見かけ上の接続、文書内の矢印、Source内の文字列一致を、Pluginの実配線・Providerの実Callとして扱わない。

第二は**編集の責任の保存**。read-only投影が見られることと、そこから正本を編集できることは別である。編集候補を許すのは、対象のCanonical ID／Source occurrence、正本Revision、局所byte span、元表現へ戻せる一意Slot、現在の編集権限がそろった場合だけとする。複数のSourceが同じモデルへ写る場合、表示側から元Sourceを勝手に選ばない。変更提案→Review→安全なSource Patch→再Load→再投影→実生成の順を保ち、Dirty buffer・別版Pin・Layout-only更新を同じ操作にしない。文書編集の扱いは[#2621](https://github.com/hat47x/tei-platform/issues/2621)、投影損失は[#2497](https://github.com/hat47x/tei-platform/issues/2497)、Studioは[#1824](https://github.com/hat47x/tei-platform/issues/1824)を正本とする。

この二条件を**成果物要求と計算粒度**にも適用する。[標準Service Flow](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)をBatch／ETLの成果物要求に照らすと、同じ値が一行に出ても「明細ごと」「受注ごと」「期間ごと」は異なる結果契約であり、FlowのPort結合／Window／帳票へ同じOperatorを再利用する際にはGrain・Partition・入力範囲を固定する。図表／文書の見やすさが計算の完全性を保証するわけではない。

### 16.29 次の実験を二つの独立した縦断へ分ける

**縦断A：既存Goの責務をTEIへ戻す。** 現行`validationgen.GeneratePositive`（コード生成Function）と、その出力`EvaluateSelected`（判断Function）を区別する。mainには`positive_ast_projection_test.go`として実生成GoのGo ASTからRead対象・一回の呼出し・正値分岐・Error Guard・元byte範囲を抽出する**I2M-0相当のread-only観測コード**が入った（§16.30）。これはまだ自動Diagram／DSL生成ではない。次はこの観測→既存Validation／Operatorへの意味対応→専門家が読めるMarkdown・表・Graphの投影→独立Expected→再生成比較と進める。動的Dispatch／IO／権限・Effectで静的抽出できない部分はOpaqueとして保持し、AIの推測で確定しない。確認する価値は「DSLに置き換えた行数」ではなく、手書き判断の削減、変換後のSourceの読みやすさ、総定義量、変更時の修正箇所、テスト判別力である。採否と実装は[ドッグフーディングI2M-0〜4](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)に返す。

**縦断B：TEI定義から実製品の成果物を作る。** §16.23のR2-Pに沿い、選択済み`quantity_positive`→実生成Go byte→既存製品Builder実入力→ArtifactSet→別Consumer結果を一つのBuild Attemptで証明する。その後、公開pure FunctionのR3（型付きEntry／現在Grant／実Provider／通常CLI）を別に成立させ、最後に接合する。参照Builderの成功は足場であり、正式R2の完了としない。Studioの正規埋込Assetは[PR #4945](https://github.com/hat47x/tei-platform/pull/4945)でmainに収録されたが、W0-BのSource／配布byte照合、Windows実画面のW0-C、Stage1→Stage2のW0-Dは別受入であり、生成Go縦断と合算しない。

**統合の判断**：AとBを同じRule ID・Independent Expected・変更ケースで比較し、モデルからの再生成を増やすほど、手書き責務が実際に減るのか、逆にPlugin・設定・Target別例外が増えていないかを確認する。Graph／Window／組織／REA／API／B2Cへ拡張する前に、既存Rule一件のE1〜E3と製品R2の「意味保存・証拠非同一・実消費」の三条件を満たす。実証が不足していれば専門Plugin／read-only Viewにとどめ、Coreへの昇格は[#2495](https://github.com/hat47x/tei-platform/issues/2495)／[#4350](https://github.com/hat47x/tei-platform/issues/4350)へ具体的な反例を返す。

**状態・優先度**：既存研究統合計画の実装判断を更新するのみ。二本の新しいGo／Windows／DB試験、Ownerの意味受理、正式Builder／Provider／Stage2は**今回NOT RUN／NOT PROVEN**。全体P0のStudio実セルフビルドと通常CLI実Provider／独立Consumerを変更せず、追加のHard Gate、新Host・Runner・Meaning Store・Verifier・Generator Registryを設けない。

### 16.30 実Go・製品CLI・文書抽象の接続を現在のmainで再確認する（2026-11-15）

前節までの研究案に対応する次の**コードの収録**をmainで確認した。旧PRのClosed／Unmerged表示と、同趣旨のGoファイルが別の経路でmainに収録された事実を混同しない。コードがmainに存在することと、CI・業務Meaning・Target適格性は別である。

| 収録済みの最小Witness | mainで確認したファイル・内容 | 資格の上限 |
| --- | --- | --- |
| **異表現→同一Go・出典別** | [`positive_surface_identity_test.go`](../../internal/semantic/validationgen/positive_surface_identity_test.go)：`*.tei.md`と従来`.tei`を別々にProduct Load→型付きValidationを比較→`GeneratePositive`出力byteを比較。説明文変更では旧Source Index失効・Go byte不変を検査 | 意味同値／Source非同一の**Go試験コード**。双方のOwner受理・生成Artifactの再資格化ではない |
| **Rule変更→実判断変更** | [`positive_mutation_product_test.go`](../../internal/semantic/validationgen/positive_mutation_product_test.go)：同じRule IDの参照属性を一因子変更し、生成Goと別Process結果・Read先を対照 | R1改版追随の局所検証。製品Build／実Provider呼出しではない |
| **実Go→構造候補** | [`positive_ast_projection_test.go`](../../internal/semantic/validationgen/positive_ast_projection_test.go)：実生成GoのASTを解析し、`Source.Number`、`Sign()>0`、NULL／Read Error Guard、元Go byte範囲を観測。説明コメント変更・Attribute変更・`>=0`改変等を反証 | **I2M-0／C0構文観測**。構造を業務Meaningに受理、Graph／DSLへ自動逆変換、実Builderへ配備した証拠ではない |
| **製品CLIの公開境界** | [`cli_inspect_rule_markdown_process_test.go`](../../cmd/tei/cli_inspect_rule_markdown_process_test.go)、[PR #4980](https://github.com/hat47x/tei-platform/pull/4980)：実`tei inspect`別ProcessでRule Source／位置を照合し、同名Capabilityと説明用Ruleを`SUBJECT_NOT_FOUND`で拒否 | read-only Inspectの入口。公開Function Entry・実Invocation・Host Grant／Effectの証拠ではない |

とくにI2M-0のAST観測は、**生成器のGoコード**と、**生成されたGo判断Function**を異なる対象として扱っている。局所的な`if`や呼出しの存在を実行経路の網羅性や業務意味の保証へ昇格させない。新しい正本・Go解析Engineを先行導入せず、[I2Mドッグフーディング](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)のI2M-1（型付き対応候補）→I2M-2（表現・再生成）→I2M-3以降（実Consumer）の各Ownerへ橋渡しする。

**CIの読み方**：[PR #4980](https://github.com/hat47x/tei-platform/pull/4980)のexact HEADではAction Surface実CLI、Cacheなど複数のWorkflowがsuccessだがRepository HealthとDesktop Smokeはfailure。個々のテスト名が実行・PASSしたかはジョブの実ログとHEADで確認し、上表を全体Greenとしない。直接mainに収録されたAST試験についても、旧[PR #4986](https://github.com/hat47x/tei-platform/pull/4986)の未マージ状態をそのまま成功票にしない。

### 16.31 「対象を読めたか」を意味の等価性と独立した契約にする

[PR #4981](https://github.com/hat47x/tei-platform/pull/4981)では、Data Derivationの読取り専用Referenceで、`AsScalar`が`optional-one`の未取得0件をNULL扱いできる問題が修正された。現実の関係先が存在しないことと、**そもそも必要な集合を観測していないこと**は違う。修正は既存`Completeness == complete`を要求し、`unfetched`／`partial`を`ErrIncomplete`で拒否する範囲に限る。正式DB／実Provider／Consumerでの全件取得が確立したとは主張しない。

| 読取条件 | 単値／任意1件・集約を評価する判断 | 検証上の短絡 |
| --- | --- | --- |
| complete、0件（optional-one） | 契約上のNULLを返し得る | 必須1件の参照と混同しない |
| partial、0件／1件 | 単値・集計の成立を主張しない | 目の前の行だけで「一意」「不存在」と断定しない |
| unfetched、0件 | NULLではなく未取得を保持 | 未取得を0件の観測結果に変換しない |
| complete、複数件 | 対象OperatorのCardinality・重複意味で判定 | Bag／Set／Relationの違いを暗黙に潰さない |

この入力閉包は、Ruleだけでなく、Window、Node Port、API Mashup、Data Context、組織・REA、B2Cの結果へ共通する**検証上の必要条件**とする。ただし全Domainへ同じNULL／集約規則を押し付けず、各Operator／Relation／FunctionのGrain・Scope・時点・Cardinalityと組み合わせる。これらの結果を同一の標準データ構造で表現できても、対象集合と観測資格が異なれば同値としない。責務は[#1706](https://github.com/hat47x/tei-platform/issues/1706)／[#1637](https://github.com/hat47x/tei-platform/issues/1637)／[#2586](https://github.com/hat47x/tei-platform/issues/2586)と独立Expected[#2514](https://github.com/hat47x/tei-platform/issues/2514)に返す。

### 16.32 次に閉じる製品の一件はR2-Pの実Build入力であり、I2M-0やInspectを代用しない

**最短の未接続点は、生成Goが通常`tei self-build`を通った実績（§16.33）を、元のMarkdown Source／選択Reader／実Generator資格へ同一Attemptで束縛すること**である。参照Builder、実CLIによる生成Go Build、AST観測、実`tei inspect`はそれぞれ実コードとして進んだが、**合算しても製品R2-Pの完全なSource資格やR3のProvider実Invocationにはならない**。

第一実装PRで、既存のSource Index／Generation Intent／BuildIntent／ArtifactSet／Evidenceを使い、`Rule Source byte／Reader pin／Rule ID・Type／実Generator identity／生成Go byte／実Builderが読んだSource／Toolchain／成果物`を、**実際に消費された入力**で突き合わせる。これらは新しいメタモデルの属性案ではなく、既存Witnessの照合項目である。

受入の反例は次の五つへ絞る。B1：選択したRuleと別Ruleから生成したGoを混入、B2：説明文だけ変更した旧Source資格を自動復活、B3：Rule条件改版後も古い生成Goを収録、B4：Generator／Pluginの選択Bに対し実Call A、B5：実Builderが生成Goを読まず手書き実装へ委譲。実Artifactと独立Expectedが一致してもB1／B4／B5は不合格。最小R2-Pは[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)、変更失効は[#2600](https://github.com/hat47x/tei-platform/issues/2600)へ引き渡す。

**並行P0を維持する**：R3の公開pure Function→現在Grant→実Provider→通常製品CLI／独立Consumer（[#4495](https://github.com/hat47x/tei-platform/issues/4495)／[#1251](https://github.com/hat47x/tei-platform/issues/1251)）はR2と独立に進め、後で両者を接合する。Studioは[W0-B埋込Asset再同期 #4983](https://github.com/hat47x/tei-platform/pull/4983)、[通常Windows WebView2でのPin A→閲覧B→A再確認→解除の限定成功 #5002](https://github.com/hat47x/tei-platform/pull/5002)を**別のHEADに紐づく限定資格**として扱う。生成DesktopのPin不一致、後着Reply／Dirty等の未試験条件、Stage1→Stage2実再構築（[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)）は未解決のまま明示する。

本節の更新は**main実コードの静的再読取と研究→実装Ownerへの検収手渡し**であり、新しいGo／DB／Wails／正式Builderの実行結果やOwnerの意味受理は今回**NOT RUN／NOT PROVEN**である。

### 16.33 通常`tei self-build`による生成Goの実消費を、新しい基線へ昇格する

[main統合済みPR #5009](https://github.com/hat47x/tei-platform/pull/5009)で`cmd/tei/cli_self_build_generated_rule_go_test.go`が追加された。実`Workspace.Load`の選択済み`tei.rule-authoring/v0`／`quantity_positive`から`GeneratePositive`の判断Goを作り、テスト用のGo Command Packageへ配置する。続いて既存`writeFullChainDeclaration`／`buildintent.Resolve`／通常製品`tei self-build`／`reference-go-build-from-plan -isolate`を通し、Plan Cross-check、生成Goの実Entry Source、Artifact Binding、L2-b、依存閉包、再現性、完成Binaryの五入力結果を照合する**実CLI経路のGo回帰**である。従来の参照Builder直呼出しから一段前進した。

ただしこの試験では、**選択済みRuleからGoを作り、Go Command用Build Intentを組む接続をテストコードが担う**。元`*.tei.md`の原byte・選択Reader／Language版・意味Rule・`GeneratePositive`の実装資格と、実Builderが読んだGo／最終Artifactは、正式な製品経路の一つのBuild Intent／Artifactとしてまだ閉じていない。実CLIの`self-build`成功≠当該Ruleの正式Generator／Plugin選択済み配布資格である。またLinux/amd64・通常テストモードを前提とし、`testing.Short`や別PlatformのSkipをPASSにしない。Go試験ファイルがmainへ入ったことと、その名前のテストがexact HEADで実行・合格したことを別票に記録する。

**次の最小製品差分（R2-P残差）**：Reader／Source Indexの現在Snapshotと実Generator Contract／実Implementationを、既存Build Intent→Builderの入力へどこで渡すかを[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)が確定する。Go Commandが実消費された証拠は引き継ぐが、テスト用Source準備の段階を「製品がRule Sourceを解決した」と読み替えない。前節B1〜B5を使い、Rule IDを差し替えた生成Go、同じGo byteの旧Source資格、実Generator A／選択B、過去Artifactの再利用を独立に拒否する。第二Builderや専用Runnerは作らない。

### 16.34 Operatorの宣言・実装選択・実呼出しを分け、意味適合は別に受け入れる

[main統合済みPR #5007](https://github.com/hat47x/tei-platform/pull/5007)は、`*.tei.md`に宣言された`sales.non_negative`を使うRuleについて、Workspace manifestの`implementations:`から`tei.number.non-negative`／`tei.number.non-zero`を選び、ScenarioのValidation評価で選択した組込み実装を呼んだ結果を`validationImplementations`へ記録する。未選択、利用不能、同名実装の曖昧性を拒否するコードと試験がmainへ入った。**意味上のOperator宣言と実装選択が別状態であること**を製品の限定経路で確認する一歩である。

`0`に対し「非負」と「非ゼロ」は結果が異なる。同じ`takes number`を満たし、選択した実装が実際に呼ばれたとしても、**宣言された`non_negative`という意味に`non-zero`が適合するわけではない**。現在の実装は型カテゴリの一致を中心に調べるもので、業務意味適合や独立したProvider Conformanceを保証していない。この差を新たなOperator Registryで埋めず、[#951](https://github.com/hat47x/tei-platform/issues/951)のContract／Conformance、[#1251](https://github.com/hat47x/tei-platform/issues/1251)の実選択、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedへ返す。

| 比較 | 反証と必要な結果 | 現時点の資格 |
| --- | --- | --- |
| 宣言A、選択B、実呼出しB | Bを呼んだ事実は保持するが、Aの意味契約への適合は別判定 | 組込み二実装のScenario評価 |
| 実装選択だけ変更・Rule原文不変 | 意味Worldは不変でも実Result／実装呼出し／実行Artifact資格は変わり得る | 選択値の旧生成物失効は未接続 |
| 未選択／不在／重複実装 | 実Evaluator前に拒否。登録順による暗黙選択をしない | 限定試験コードあり |
| 公開Entry→Plugin実Provider | 現在Grant、Artifact／Lock、Host実呼出し、独立Consumer受領まで別に観測 | **R3未成立** |

特に、既存Scenarioの評価関数を呼ぶGoテストを「製品`tei scenario run`の別OS Process E2E」や「正式外部Plugin ABI適合」とは扱わない。次のR3では、選択B・Actual Aの値一致負例だけでなく、**選択B・Actual Bでも意味契約に不適合な場合**を拒否する。Plugin間の配線図は、Declared／Selected／Built／Observedを区別したread-only Projectionとし、描画Edgeを実Authorityへ昇格させない。

### 16.35 文書表をData定義へ使う条件と、実記録の表を混同しない

元の[PR #5010](https://github.com/hat47x/tei-platform/pull/5010)は未マージで閉じたが、現在のmainには組込み`tei.authoring/v1`の選択経路、`data_table_authoring.go`とその試験が存在する。`*.tei.md`の明示`<!-- tei: data … -->`領域にある**項目定義表**を、既存`semantic.Data`へ変換する限定的な製品読込経路が進んだ。題材は組織の異動申請`TransferRequest`で、`personId`等の項目・型・必須・表示・説明をMarkdownで記述する。表は**レコードの形を定める定義**であり、実際の所属・異動履歴の一行一行を保存するデータではない。後者は既存Data Provider／Query／Temporal契約の対象である。これは「文書の表を標準データ構造に使える」ことと「表の行を業務データとして自動取込みできる」ことを区別する具体例となる。

採否は[#2621](https://github.com/hat47x/tei-platform/issues/2621)／[#988](https://github.com/hat47x/tei-platform/issues/988)／[#1018](https://github.com/hat47x/tei-platform/issues/1018)へ返す。比較すべきは、従来の`data`宣言との型付き意味同値、`display`／`description`の表現上のRole、セル原byte範囲・診断位置、明示Reader版の拒否、Scope／Identityの保持、未対応`immutable`／`role`／`value`／Relation／候補キーの欠落である。**定義内容が部分的にしか書けない表を、従来Dataの完全な逆編集形式とみなさない**。Featureを表へ追加するときは、同一Source・同一意味・再読込・安全なSlot・複合キー等の反例が成立してから拡張する。

#5010のPR自体はClosed／未マージだが、同趣旨のReader／Parser／試験ファイルはmainに収録済みである。**ファイルの存在、選択済みLanguage経路の実装、対象Goテストのexact HEAD PASS、Query／DB／Generator／Ownerの正式受理はそれぞれ別資格**とする。元の`tei.rule-authoring/v0`と`tei.authoring/v1`が二系統の名前になる点も、早期に一律統合せず、既存Readerとの選択・互換・Source Indexの差を対照してからOwnerが判断する。

### 16.36 研究の次段は「完成した限定経路の未接続だけ」を実装する

[実Windows Pinの検収 #5002](https://github.com/hat47x/tei-platform/pull/5002)により、通常Wails WebView2で**Pin A固定→GraphからB閲覧→A再確認→解除しBを保持**するW0-Cの限定的な実測が追加された。正規埋込AssetのW0-Bとは別のexact HEAD資格を維持し、生成Desktop側の旧Snapshot不一致、後着応答／Dirty状態／Root切替、非Plugin Stage1自身によるStage2再構築は未成立とする。W0-Cを再度「未実装」と書かず、[#1824](https://github.com/hat47x/tei-platform/issues/1824)／[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)が次の未接続だけを扱う。

次の実装順は並列三本とし、新しい横断P0を増やさない。**Builder：** #5009の実CLI self-buildから、Markdown Reader／Rule／Generatorの資格を既存Build Attemptへ束縛してR2-Pを閉じる。**実行：** #5007の組込みOperator選択・実Callを参照しつつ、受理されたpure Functionの公開Entry・実Provider・現在Grant・通常CLI／独立ConsumerをR3として別に閉じる。**Desktop：** 通常W0-Cを基線に、正規埋込Assetの版とStage1→Stage2の実Windows再入を閉じる。三本を合流したあとに限って、標準Node Flow／文書表／Plugin自己記述を製品の第二異種Consumerとして使えるかを評価する。

**停止条件**：手書きGoや参照Builderの結果を正式Source資格にすり替える、Operator実装の呼出し一致を意味Conformanceへ読み替える、Markdown表の項目定義と実記録を混同する、旧Windows成功を別HEADのStage2へ転用する場合は進めない。本節は**研究から既存Ownerへ渡す判断**であり、新Go／Windows／DB／正式Providerの実行やOwnerの意味受理は今回**NOT RUN／NOT PROVEN**である。

### 16.37 I2M-1の実装は原文と生成Goを対応付けたが、意味受理と再生成の同値性は残る

[PR #5020](https://github.com/hat47x/tei-platform/pull/5020)は、mainの`positive_surface_identity_test.go`に、同一Workspace Loadから得たRule原文のDefinition Range・Fingerprint、型付きValidation、`GeneratePositive`の生成Goと`observeGeneratedPositiveGo`のRead先・厳密な正値判定・Go側byte spanを**一試行で照合するI2M-1回帰**を加えた。Markdownと従来`.tei`を独立ロードし、同じ意味・生成Goでも原Source／位置・版が別であることを保持する。Go側だけのAttribute改変と`>0`→`>=0`の偽対応を拒否する。

この実証で証明できたのは、**一つのRuleについて、原文・型・生成Goの構造を根拠付きで結び付けられること**である。任意Goからの業務意味逆解析、Graph／DSLの安全な書戻し、Ownerの意味受理、製品Builderが元SourceとGeneratorを同じAttemptに束縛したことは未成立。次のI2M-2は既存[dogfooding計画](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)の正本を使用し、読込元のRole・Source位置を失わないread-only Projectionと、独立Expectedでの再生成比較から始める。

### 16.38 実装選択が変われば、意味Worldが変わらなくても実行資格は失効する

mainの`cmd/tei/scenario.go`が生成Scenarioコマンドへ固定するのは、現在のScenario、型付きWorld、Plugin Lock、Fixtureの各指紋である。一方、[PR #5007](https://github.com/hat47x/tei-platform/pull/5007)の`implementations:`によるOperator選択は意味Worldの外にあり、同一Worldのまま`tei.number.non-negative`から`tei.number.non-zero`へ変更できる。入力0に対する結果は異なる。**選択した実装の変更を旧生成コマンドの失効条件に含めない現在の断点**を、[自己記述§49のSD-O1](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)・[#2600](https://github.com/hat47x/tei-platform/issues/2600)の具体的な次実装として引き渡す。

| 変更・観測 | 合格条件 | 禁止する短絡 |
| --- | --- | --- |
| Manifest実装選択A→B、Rule／World／Fixture不変 | 旧生成Scenarioコマンドの現在資格を拒否。再生成してB実Call・入力0の結果差を観測 | World Hash不変だから旧コマンド可とする |
| 選択B、実Call A | 実Callerで選抜と呼出しが不一致と判明し、結果が偶然同じでも拒否 | Result一致を実選択の証拠にする |
| 選択B、実Call B、業務Operator意味に不適合 | 型・実Callの成立とは別に、Owner／独立ExpectedのConformanceを拒否 | `takes number`だけで業務正当性を推測 |
| A→B→A、旧Receipt・Artifact再利用 | 現在の選択・対象・版・Attemptを再照合 | 同じ値やbyteへ戻れば旧資格が復活する |

既存Scenario／Lock／Build Intentの適切な入力閉包をOwnerが決める。**Model Revisionへ実装選択を混ぜて意味版を偽装しない**。新Fingerprint体系・別Registryを作らず、実行資格と意味同値を独立に追跡する。変更への追随は[#988](https://github.com/hat47x/tei-platform/issues/988)／[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)に返す。

### 16.39 異なる読込表現・実画面・時点モデルへ広げる際の停止条件

**Markdown Data表**は内蔵`tei.authoring/v1`の読込と従来Data文法との型付き比較を足場とする。項目定義の行を実業務記録として扱わず、表で欠けるRelation／候補キーや安全な逆編集は未対応と表示する。新言語を旧`tei.rule-authoring/v0`の別名として無条件に統合せず、manifestで両方を選んだときの競合拒否を維持する。追加の普通コメント拒否・設計§15は[PR #5030](https://github.com/hat47x/tei-platform/pull/5030)で別途審査中であり、PRの未マージと本体Reader収録を分離する。

**StudioのPin**は[PR #5025](https://github.com/hat47x/tei-platform/pull/5025)の同一Workspace再読込→旧観測失効→明示再確認を、通常Windows W0-Cの限定テストとして扱う。別WorkspaceのA→B→A、遅着Reply、実Source改版、Stage1→Stage2の成立と混同しない。**組織の二時点**は実試験が進んでも、valid-timeとknown-timeの交差、Providerのrecorded-at、観測時刻、業務判断時点を同じ一つの「現在」へ潰さない。組織C1のOwnerが単一値性を受理するまでTemporal Engineの仕様へ昇格しない。

**Wailsショーケース**の40事例を標準表現／Capability候補として整理する[PR #5034](https://github.com/hat47x/tei-platform/pull/5034)は、第三者アプリの機能調査とTEI本体の実装証拠を区別して評価する。Node／Plugin／Canvasの表現を既存Graph／Operator／Operationに接続する反証資料として扱い、新しいHost／Runner／専用Graph EngineやStudioセルフビルドの追加P0を正当化しない。

### 16.40 日本語の設計正本を壊さず、研究判断を継続して更新する

[PR #5021](https://github.com/hat47x/tei-platform/pull/5021)はRule縦断設計書の文字化けを原byteから復元し、既存`tools/repository-plan-check`にUTF-8／制御文字の負例検査を追加した。同じ事故で研究の判断・検証条件が読めなくなることを防ぐため、今回**研究統合計画自身**にも既存`readableMarkdownBytes`を再利用したGo回帰を追加する。日本語の文書タイトル・§16の連番／一意性を確認するが、本文全体の文章品質や意味の正しさをこの自動検査だけで保証するとは主張しない。

**残る最優先**は、(1)元Rule・Reader・Generator資格と通常`tei self-build`が消費したGo／Artifactを同じAttemptに束縛するR2-P、(2)受理済みpure Functionの公開Entry→選択済み実Provider→通常CLI・独立ConsumerのR3、(3)TEIによるStage1→Stage2 Desktop実再構築。Scenario選択鮮度とI2M-2は既存Ownerへ並行引渡しとし、新しい横断Gate、Runtime、Meaning Store、Plugin Registryを導入しない。**今回追加するのは研究計画とその文書健全性回帰だけ**であり、Go製品コード・Windows／DB・実Providerの新しい機能検証は行わない。

### 16.41 関係を「線が引けたこと」と同一視しない――REA・組織・Node Flowの共通点

[REA実Evidence検証 #5038](https://github.com/hat47x/tei-platform/pull/5038)（main統合 `c5e09384`）では、Graph中の任意のNode IDとRelation IDを組にする誤りを修正した。現在の`selection_from_evidence`は、Producerが発行したRelationの`source_node_id`／`target_node_id`と、**同じGraphで観測したNode ID**が一致するときだけ、限定的な観測対象を選ぶ。どちらの端点も観測できない場合やGraph自体がない場合、候補投影は`NOT RUN`とし、存在しない関係を補わない。重複するNode／Relation IDも拒否する。これは**参照整合の改善**であり、REA業務意味の受理・Graph全件取得・実View受領の成功ではない。

同じ失敗は異なる姿で起こる。標準Node Flowでは「同名のNodeがある」と「そのOccurrenceのPortへ特定RoleのEdgeが接続している」は異なる。組織モデルでは「同じMembership IDがある」と「指定した`validAt`・`knownAt`でその関係版が有効」は異なる。[隔離PostgreSQL検証 #5027](https://github.com/hat47x/tei-platform/pull/5027)（main統合 `a8d3c4f8`）が確認したのは、旧新版の共存と二軸の重なり・別Membershipの同時成立という**試験用の物理候補**であり、正式な履歴Persistenceではない。Plugin配線では「Operatorを宣言した」「実装Bを選択した」「実装Bを呼んだ」「宣言した業務意味に適合した」の四つが別の事実である。Manifest選択変更後の旧Scenarioコマンド拒否は[PR #5054](https://github.com/hat47x/tei-platform/pull/5054)で審査中であり、製品完成とは記さない。

この違いを新しい万能Graph型に押し込まず、既存Data／Relation、標準GraphのOccurrence／Edge Role、Function／Operator、Query／Context、Provider／Host Authorityの**どの契約が何を証明するか**を分ける。Graph上のEdgeの存在から、実行順、業務上の帰属、現在Grant、外部Effectの発生を自動推論しない。

### 16.42 横断的な反例を「参照の成立→適用範囲→意味→実行」に分解する

| 反例 | 成立するもの／不足するもの | 最初に結果を確かめる既存の場所 |
| --- | --- | --- |
| XR-01 無関係なNodeとRelationが同じGraph内にある | IDは双方存在するが端点接続なし。観測対象の組としては不成立 | [#5038](https://github.com/hat47x/tei-platform/pull/5038)のVerifier／反例。Graph一般化は[#4198](https://github.com/hat47x/tei-platform/issues/4198) |
| XR-02 同名二Node、多重Edge、片端点だけ観測 | Occurrence／Edge IDは別。片端点の観測だけでは全Graphや不存在を証明できない | [#2495](https://github.com/hat47x/tei-platform/issues/2495)・[#4350](https://github.com/hat47x/tei-platform/issues/4350)、§16.20 NF-01 |
| XR-03 同一Membershipの二版、二時点区間の重なり | 行の保存／時点指定の一致だけでは単一の有効関係を証明しない。別Membershipの兼務は一律に拒否しない | [#2386](https://github.com/hat47x/tei-platform/issues/2386)・[#1126](https://github.com/hat47x/tei-platform/issues/1126)の意味判断、[#5027](https://github.com/hat47x/tei-platform/pull/5027)の隔離DB |
| XR-04 ManifestのOperator実装をA→Bへ変更 | RuleとWorldが同じでも旧実行資格は変わる。実呼出しBでも宣言意味への適合は別 | [#5054](https://github.com/hat47x/tei-platform/pull/5054)／[#2600](https://github.com/hat47x/tei-platform/issues/2600)、[#951](https://github.com/hat47x/tei-platform/issues/951) |
| XR-05 CLIと共通Operationが同じInspectionを返す | read-onlyな対象・出典・結果の同値は示せるが、子Backendの本人性、現行Grant、Build／Effectは未証明 | [#5037](https://github.com/hat47x/tei-platform/pull/5037)（main統合 `eb0ccf05`）、[#4635](https://github.com/hat47x/tei-platform/issues/4635) |
| XR-06 Graphの線から公開EntryとEffectを推定 | Edgeの型と接続が正しくても、公開資格・現在認可・実Provider／Effect Receiptは別 | [#4495](https://github.com/hat47x/tei-platform/issues/4495)・[#3422](https://github.com/hat47x/tei-platform/issues/3422)、§16.20 NF-08／09 |

受入票では、少なくとも **(a) 主体と関係の識別、(b) 観測した範囲と欠落、(c) Role・型・多重度、(d) 有効／認識時点、(e) 独立Expectedに対する意味適合、(f) 版・選択実装・実呼出し、(g) Hostの現在許可と実Effect**を、該当する用途に限って別々に照合する。全用途へ七欄を必須実装するのではない。該当しない欄は「成功」と偽装せず非適用、必要なのに取得できない欄は未確立として扱う。**NULL／空集合／未取得／権限拒否／観測範囲外を同じ『無い』へ潰さない。**

### 16.43 既存の実装を三つの縦断で再利用し、新しい共通Engineは作らない

第一縦断は**Relationの限定的な観測**である。REA #5038の実Verifierが拒否した無関係な端点・重複IDを、Node Flowの標準Graphへ一般化するときの反例に使う。Node／Edge／Port／Roleの意味契約を[#4198](https://github.com/hat47x/tei-platform/issues/4198)の既存Ownerへ戻し、read-onlyなGraphの二表現が同じOccurrenceを指せるかを照合する。Producerが示していない端点、作用、業務意味を補わない。

第二縦断は**時点を伴うRelationの判定**である。#5027の隔離DB結果を[#2386](https://github.com/hat47x/tei-platform/issues/2386)／[#1126](https://github.com/hat47x/tei-platform/issues/1126)の受理待ちケースとして保持し、同一Membershipの旧新二版を正式Persistenceへ保存・再読込し、`validAt`／`knownAt`を指定した実Provider→独立Consumerまで進める。行の`recorded-at`、外部観測の`observed-at`、Owner判断時点は、Queryの二時点と混同しない。

第三縦断は**意味に適合する実呼出し**である。#5054の選択実装鮮度を検証した後でも、`non-negative`の宣言へ`non-zero`実装を結ぶ反例（入力0）を[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedで拒否できるか、実Provider実行の縦断と分けて確かめる。CLI／Studio／Node Viewの表示結果が一致しても、Provider選択と意味適合の証拠を合算しない。

これらをひとつの巨大な結合試験へ直ちにまとめない。既存のREA Verifier、隔離PostgreSQL試験、Scenarioの選択Pinと共通Operationを各Ownerで検収し、**既に合格した限定経路に不足する接続**だけを追加する。標準Graph、Source Index、独立Expected、Build Attempt／Receiptを再利用し、新たなRelation Engine、Temporal Engine、実装選択Registry、Graph Runner、認可器を作らない。

**優先順位は据え置く。** 製品Ruleからの生成Goを実Builderの入力と結ぶR2-P（[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)）、通常CLIと実ProviderのR3（[#2586](https://github.com/hat47x/tei-platform/issues/2586)／[#4495](https://github.com/hat47x/tei-platform/issues/4495)）、TEI StudioのStage1→Stage2実Desktop再構築（[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)）を並列P0とする。本節は**mainの実装と検証の静的照合による研究・検収計画**であり、XR-01〜06すべての製品実装・実行PASS、正式Graph DSL、組織業務意味のOwner受理、Windows Stage2の完成を示さない。

### 16.44 解釈実行と生成実行の比較は、表示のOccurrenceから独立させる

[宣言的構文§27](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)で、既存汎用Operatorによる**パラメータ実行P**、Targetコード生成G、外部実装委譲Dを分けた。さらに[成果物中心の構成§11〜12](../design/DECLARATIVE_RESULT_PROCESS_COMPOSITION_2026-11.md)で、同一の型付き意味から直接評価／Go生成／Query Pushdown／外部Hostという複数の実現先を比較する順序が明確になった。ここで統合すべきなのは「どの画面から呼んだか」ではなく、**何の意味を、どのBindingと実装で、どこまで実行したか**である。

同じRuleをMarkdownの説明、表の条件欄、Node Viewの一Occurrence、CLIのInspect結果として表示できても、**同じSource byteや同じ編集Slotを持つとは限らない**。また、同じOperatorに属する二つのNode occurrenceは、別のPort binding・Input・実行時点を持ち得る。Data／Interpretation／Functionと、Tree／Graph／Table／Canvas上の表示Occurrenceを分離し、標準構造を増殖させず、次の対応だけを既存のSource Index・Meaning・Graph・Operationへ保持する。

| 対応する事実 | 同じである必要がある条件 | 同一視しないもの |
| --- | --- | --- |
| **Subject／Meaning** | RuleのCanonical ID、Kind、型、独立Expectedが指定する意味 | 同名Node・表示ラベル、表やMermaidの座標、元Source位置 |
| **Occurrence／Binding** | 対象、Port／Attribute／Parameter、Role、多重度、適用時点・Scope | Operator定義そのもの、別Occurrenceの入力、Graph Edgeの見た目 |
| **実現方式** | Pの実Operator／選択版・実Call、Gの実Generator／生成byte・Builder消費、委譲先の実Provider | 生成Goが存在するだけ、Pの引数説明だけ、SelectedとActualの値一致 |
| **Consumer／Evidence** | 同一対象・版・入力に関する独立Expected、Sourceの現在性、実Result／Error | CLIとStudioの表示一致からの自動Grant、原文同梱からの無断開示 |

この対応を一つの新たなMeta Schemaとして採用するのではなく、**最初の比較試験で必要な既存証拠の照合順**として用いる。判断表やGraphの意味属性を追加する場合も、実装に必要な気づきとして表現を豊かにする一方、業務意味・Target配置・Source開示・UIレイアウトを同じ属性へ押し込まない。

### 16.45 並走するG／P試験は、同じ成功を重複計上せず実装段階へ配置する

2026-11-15時点の並行実装には、目的の近い三つの経路がある。**PRの審査・CI結果・main統合を区別し、以下の役割へ整理した上で採用する。** 状態は確認時点のSnapshotであり、後続の統合時に再取得する。

| 先行・並行する経路 | 独自に証明できるもの | その試験だけでは証明できないもの |
| --- | --- | --- |
| [PR #5073](https://github.com/hat47x/tei-platform/pull/5073)（main統合済み） | 参照Transform Generatorと既存Evaluatorを選択済みMarkdown Ruleで対照する**Go回帰コード**を追加。別Process生成Binaryと独立Expectedを照合する | 製品`GeneratePositive`の正式Generator資格・BuilderのSource閉包・外部Provider適合は証明しない |
| [PR #5074](https://github.com/hat47x/tei-platform/pull/5074)（main統合済み・文書変更） | 設計Projection／実行版／移行の計画に、解釈・生成・委譲を区別する検証条件を追加。**当該PR自体はGoテストを追加していない** | 製品P/Gの局所Go比較は`cmd/tei/cli_self_build_generated_rule_go_test.go`等の別実装・実行結果で検証する |
| [PR #5080](https://github.com/hat47x/tei-platform/pull/5080)（Closed／未マージ） | 同趣旨の`internal/operations/inspect_markdown_data_table_rule_evaluation_test.go`は**現在のmainに収録**。選択済みMarkdown Data表＋Ruleの型付き読込からEvaluatorと`GeneratePositive`へ同じ意味を渡すGo回帰コードがある | 元PRのマージ成功と同義ではなく、生成Goの実Builder受領・Data表の完全逆編集・実所属データ取込は別 |
| [PR #5056](https://github.com/hat47x/tei-platform/pull/5056)（main統合） | 選択済み生成Goと実Builderに配置したGoのbyte取り違えを**Builder前に拒否**するGo回帰 | 元Reader／Generator版・Source Revision／正式Build Intentの全閉包 |
| [PR #5059](https://github.com/hat47x/tei-platform/pull/5059)（main統合） | 実`tei self-build`からNode/esbuild子Processを起動する生成Workbench N2経路 | TEI生成Stage1自身によるStage2 Desktop再構築、全Targetの実現方式 |

採用順は、**現在の製品P/G比較を実際に行う`cmd/tei/cli_self_build_generated_rule_go_test.go`を基線**に置く。参照Transformの#5073は別Generatorによる独立比較、文書追加の#5074は検証条件の整理、Data表とRuleの同一読込試験は現在のmainにある別Source表現の比較として扱う。これらを並べても、正式R2-PのSource／Generator資格やR3の実Provider呼出しが自動的に成立するわけではない。**PR状態、Goファイルの収録、exact HEADでの実試験PASS、Owner受理は別票で記録する。** Error分類・Read footprint・Source byteの反例を削除せず、同一Meaningと同一出典の取り違えを拒否する。

### 16.46 比較試験の出口を「同じ結果」だけでなく、再利用できる設計判断にする

第一の実験は`sales.order_line.quantity_positive`の`std.decimal`を固定し、**正値／ゼロ／負値／NULL／未取得**を共通の独立Expectedへ照合する。実Readは要求されたAttributeに限定し、数値が返ったことと必要なRead集合が満たされたことを分ける。P経路では実評価関数・Binding・Param Revision、G経路では実Generator・生成判断Go・実Builder入力、双方で失敗理由／実Resultを確認する。PとGのエラー名やJSON Adapterの差は、観測範囲と対応付けて評価し、文字列完全一致を無根拠に同値条件へ採用しない。

次に**同じMeaningを二つの異なる表現で指す**試験を加える。従来Rule Markdownと項目定義表から得る型付きValidationが対応しても、Source File・原byte位置・Reader版・意味受理状態は別である。表示の座標・説明のみを改めた場合は、意味結果の不変とSource Indexの再資格化を別々に検査する。Graphで同名Nodeを二個配置した場合は、二つのOccurrenceとEdge IDを保存し、宣言したOperatorが一種類だからという理由でBindingを統合しない。

最後にQuery Pushdownや別Targetを比較する場合は、**Resultの粒度・重複・順序、NULL／missing、時間とScope、Provider実選択、現在Grant**のうち用途に必要な意味を保てることを先に検査する。SQLが同じ数値を返しても、部分取得・JOIN fanoutやDB依存演算が異なればP/Gの代替として受理しない。Query／PushdownのOwnerは[#2622](https://github.com/hat47x/tei-platform/issues/2622)／[#2586](https://github.com/hat47x/tei-platform/issues/2586)、Graphは[#4198](https://github.com/hat47x/tei-platform/issues/4198)、独立Expectedは[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)を再利用する。

**次の製品差分の受入単位は増やさない**。#5056の生成Go取り違え負例を基線として、元RuleのSource／Reader／Generator資格と通常Builderの実消費を同じAttemptへ結ぶR2-P（[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)）を最初に閉じる。実Provider→通常CLI／独立ConsumerのR3（[#4495](https://github.com/hat47x/tei-platform/issues/4495)）と、非Plugin Studio Stage1→Stage2（[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)）は並列P0のまま。**今回の節は既存PRの受入整理であり、新しい製品G/Pテスト、Graph Reader、DB／Windows試験やOwnerの正式受理を実施したものではない。**

### 16.47 実現方式を比較する単位は「手書きから移せた判断」である

図表・Rule／Operatorを使う方式として、**汎用Functionによる解釈（P）**、**Target-nativeのコード生成（G）**、**既存Provider／外部Hostへの委譲（D）**、およびそれらを組み合わせた実現がある。同じMeaningを表せるからといって、実装方式・実行資格・Target／配布の責務まで同一になるわけではない。方式選択はまず適合性と必要なデータの完全性を判定し、利用可能な実Provider／Generator・Hostの実体を照合した後、費用・保守性を比較する。解決できない条件を暗黙の別方式へFallbackしない。[図表実現計画PR #5070](https://github.com/hat47x/tei-platform/pull/5070)が検討するI/G/D/Hの分類は**検証上の見方**として再利用し、製品Coreへ固定の方式列挙や第二Runtimeを先に追加しない。

| 比較するもの | 必須の実証 | 過大評価しないもの |
| --- | --- | --- |
| P：既存汎用関数 | Accepted Rule／型付き入力から実Evaluatorを呼び、Read先・NULL／未取得・判定を独立Expectedで比較 | Goを生成しないことを未実装と扱わない。試験Fixtureの値を実Provider受領と呼ばない |
| G：Go／他Target生成 | 選択Generatorの実Call、生成byteとステージングbyte一致、実BuilderのInput、Artifact／実Consumerの呼出しを追跡 | コンパイル成功をSource資格／現在Grant／業務意味受理と同一視しない |
| D：外部実装へ委譲 | 選択Provider／Target／Scope、実Invoker、入出力の型・粒度・欠損、Effect／Receiptを別々に観測 | 出力値一致だけで実装者・Authority・観測完全性を保証しない |
| 混合：P＋G／D | 機能境界ごとに上記Witnessを接続し、各生成物・実Caller／Providerの責任範囲を明示 | 一部の生成GoやNode表示をアプリ全体のTEI自己実装へ加算しない |

評価する対象は**生成したGoの行数**ではない。固定した判断義務ごとに、(1)手書きの業務判断を実際に廃止・置換した数、(2)Ownerが維持するTEI定義・Target設定・Hook・手書きコードの総量、(3)一因子の仕様変更で修正した箇所と影響したArtifact、(4)独立Expectedで識別できた誤実装、(5)追加Targetや別Consumerへ再利用できた契約、(6)実行時間／配布サイズなど必要な運用費を比較する。行数が減っても対応するTarget例外・Hook・設定が増え、保守対象や検証範囲が拡大した場合は成果として扱わない。Source／Designer／Resource／生成物の物理分離は、変更の所有者と再生成の範囲を明確にするために使うが、新しいMeaning正本にはしない。

### 16.48 最初の自己置換を、実Rule一件の実装義務で判定する

[自己記述ドッグフーディングPR #5093](https://github.com/hat47x/tei-platform/pull/5093)で採用された対象は、現行`GeneratePositive`が手書きで検査する**Rule ID・Attributeの必須性と余分なRelationの拒否**である。この一機能は業務Ruleの`positive`判定自体ではなく、生成器が受け付ける入力形状を検査する別の責務である。次の実装では、既存Data表ReaderやRule／Operatorからその条件を読み取り、現在の手書きGo検査と独立Expectedで比較した後、**手書きの検査分岐を一箇所実際に置換**して同じ不正入力を拒否できるかを確かめる。単にMetadata表を表示し、従来分岐と二重実行しただけなら置換とは呼ばない。

検収は[dogfooding計画§15](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)のM0＝出典と意味候補、M1＝TEI定義による実検査、M2＝旧Go判断の実置換、M3＝再生成したStage1からStage2で実使用、の既存区分へ返す。新しいM段階や製品Hard Gateは作らない。初回の負例を**(a)空Rule ID、(b)存在しないAttribute、(c)余分なRelation、(d)Attributeの非Decimal型、(e)説明文のみ改版、(f)旧生成物の再使用**に限定し、どの段階で何を拒否したかを別票で記録する。

この比較が成立すれば、同じ標準OperatorをNode／Flow／CLI／Studioで再利用する価値を、見た目や生成行数ではなく**TEIが責任を持つ判断の移転**として評価できる。一方、純粋な正値判定を既存汎用関数で安定して実行できるなら、Targetコードを生成しない選択も正当である。生成を選ぶのは、配布Target・静的性能・型安全性・外部Host制約など、具体的な利益を実証できる場合に限る。

**実装上の優先順位**は変えない。元Rule Source／Reader／Generatorを正式Builderの実入力へ束縛するR2-P、公開pure Function→選択Provider→通常CLI／独立ConsumerのR3、StudioのStage1→Stage2実セルフビルドを並行P0とする。API／Wails Hostの公開・Node配線・B2C商品Headの結果をそれぞれ別Consumer／Target資格で受け入れ、P/G実験の局所成功を転用しない。これらの評価は設計と実装引渡しの更新であり、M1〜M3の実行PASS、製品Builder／Provider／Stage2全体、Ownerの新たな意味受理を**今回新規に実証するものではない**。

### 16.49 生成メソッド名ではなく、意味上の経路と状態不変条件を検証する

[自己記述の抽象経路 #5110](https://github.com/hat47x/tei-platform/pull/5110)、[アプリケーション抽象のテスト #5111](https://github.com/hat47x/tei-platform/pull/5111)、[プロセス実行図の検証 #5112](https://github.com/hat47x/tei-platform/pull/5112)はmainに統合され、Goの生成関数名やUI上のNode名を試験の安定識別子にしない方針が揃った。コード生成が分割・統合・インライン化しても、専門家が要求した**判断の経路**と**途中で保持すべき条件**は変わらないためである。

最小の検収票は、既存Scenario／Independent Expectedの中で、**Test ID、SubjectのCanonical ID、入力とPhase、必須／禁止する抽象通過点、適用ScopeとRead対象、選択実現方式と実際のCall、途中で保つ状態、出力／Effect、証拠のAttempt**を対応付ける。これは新しい製品Path DSLやTrace Engineの定義ではなく、既存のSource Index／Typed Meaning／Operator／BuildPlan／実Caller／Resultを照合する順番である。

「経路を確かめた」を四つに分ける。(1) **構造**：型付きRef／Relation／Portの接続可能性、(2) **実通過**：そのSubject／Inputに対するActual CallとRead対象、(3) **状態保存**：Reader・Generator・Operator選択・Scope・欠損／取得完全性・現在Grantの条件、(4) **実受領**：独立したConsumerが同じArtifact／Invocationから結果やEffectを受け取った事実。静的なGraphが描けたことを実通過と呼ばず、実行結果が合ったことを出典や途中の状態保存の証明へ昇格させない。実行できない範囲は`unknown`として残す。

### 16.50 結果が同じでも失敗となる反例を、既存の実Go試験から育てる

次の反例は、新しい検査基盤を作るための一覧ではない。**既存試験で既に観測した事実**と、**次の受入に残る仮説**を分け、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へそのまま渡せるようにする。

| 反例と意味上の違い | 実Goの到達点・未達 | 次に守る条件 |
| --- | --- | --- |
| **AX-01** Plan解決後に生成Goへコメントを追記。正値判定は同じ | [#5109](https://github.com/hat47x/tei-platform/pull/5109)はmainにGo回帰を収録。旧Planでの通常`self-build`拒否とArtifact非生成を要求 | 判断結果の同値と、実Builderが消費したbyte／Attemptの一致を分ける |
| **AX-02** 同じ値を返す別属性を読んだため、結果は同じ | [#5118](https://github.com/hat47x/tei-platform/pull/5118)はmainにData表由来Ruleの汎用評価／生成Go実Binary・Read ID／回数比較を収録。読取先だけを`allocation`から`person_id`へ替える負例あり | Resultだけでなく、要求した属性ID／一回のRead／NULL／未取得を照合する。実DB Providerの全件取得とは区別 |
| **AX-03** 宣言とWorldは同じまま、Operatorの実装選択A→B | [#5114](https://github.com/hat47x/tei-platform/pull/5114)は現在審査中。旧生成Scenarioコマンドを実行前に拒否し、参照Planとの同値を回復する実装候補 | World Revisionと実装選択の現在性を別に照合。旧argvの偶然の結果一致を許さない |
| **AX-04** `non-negative`を要求したが`non-zero`を選択。入力5なら結果が同じ | [#5113](https://github.com/hat47x/tei-platform/pull/5113)は審査中。宣言の近くの例表で入力0などの区別可能な値を検査する候補 | 例の合格は有限個の反証を通過した証拠であり、全入力・Owner意味受理の証明ではない |
| **AX-05** 組織Relationの表示名を保ち、Target／Key／適用時点だけを変える | [#5115](https://github.com/hat47x/tei-platform/pull/5115)の型付き抽象経路試験は審査中 | 表示名や生成メソッド名ではなく、Relation identity・向き・多重度・Query／時点／Result属性を照合 |
| **AX-06** Go/Node子Processが実際に起動し、生成Workbenchが実画面へ届く | [#5059](https://github.com/hat47x/tei-platform/pull/5059)のN2はmainに統合済み | N2の実Child証拠を、TEI生成Stage1自身によるStage2再構築／実Windows受領へ転用しない |

AX-01／02の**main収録**と、実行したexact HEAD／対象TestのPASSは別に扱う。AX-03〜05は審査中の変更であり、そのPRの変更を今回のmain実装として記載しない。AX-04の例は期待を記述する根拠の一つだが、型付きOperator Lawそのものを有限行のテスト表で置き換えない。成功例だけで検証しにくい場合は、結果が一致する入力と結果が異なる入力を両方含める。

### 16.51 最初の製品実験を増やさず、抽象経路の検収を三つのOwnerに引き渡す

**第一にBuilder**。AX-01／02を既存R2-Pの根拠とし、元Rule／Reader／Generator、選択したGo、BuildPlan、実Builder入力、Artifactを**同じAttempt**に束縛する。二段階の改変負例（配置前のbyte取り違えとPlan解決後の差替え）を残し、A→B→AやGenerator版変更で旧Source資格を復活させない。担当は[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#4544](https://github.com/hat47x/tei-platform/issues/4544)／[#2600](https://github.com/hat47x/tei-platform/issues/2600)。

**第二に実行・意味適合**。AX-03の実装選択Pinと、AX-04の有限な区別例を**独立した検査**として扱う。選択した実装の現在性、Actual Call、Operator契約への意味適合、現在Grantをそれぞれ確かめ、公開pure Function→通常CLI→実Provider→独立ConsumerのR3へ進める。抽象経路を表示する際も`Declared／Selected／Invoked／Observed`を結んでよいのは実証できた関係だけとする。担当は[#951](https://github.com/hat47x/tei-platform/issues/951)／[#1251](https://github.com/hat47x/tei-platform/issues/1251)／[#4495](https://github.com/hat47x/tei-platform/issues/4495)。

**第三に自己記述とDesktop**。AX-05の型付き経路を、TEI自身のRequired Shape検査の一箇所置換（M1→M2）へ適用する。安定するのはSubject／義務／前提／不変条件であり、生成Goのメソッド名ではない。置換した判断を次のTEIが実使用したこと（M3）は、Studio Stage1→Stage2の再入と独立Consumerで受け入れる。担当は[dogfooding計画](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)、[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#4583](https://github.com/hat47x/tei-platform/issues/4583)。

いずれも、**新しいRuntime、Path Engine、テスト正本、Plugin Registry、Hostを先に作らない**。直接解釈P、生成G、Provider委譲Dのうち、現行の一Ruleで既に成立した証拠を再利用する。QueryのBag／Grain／NULL、組織の二時点、Nodeの同名別Occurrence、APIの開示Scopeを第二例として適用する場合は、最初のRuleと異なる**反証**を一件追加できることをCore昇格の判断材料にする。今回の研究計画統合で、正式R2-P／R3、Ownerの意味受理、Windows Stage2、AX-03〜05のPR統合や実行PASSを新たに主張しない。


### 16.52 差を露呈する入力と、変換後にも守る性質を研究から取り込む（2026-11-16）

§16.46〜16.51の直接解釈P／コード生成G／外部委譲Dの比較には、**一因子を変えたとき、保たれる性質と変わる性質を独立Expectedで区別する**試験を加える。単なる結果一致では、別のAttributeを読んだ、部分取得を全件と呼んだ、旧Builder入力を使った欠陥を見逃す。新しいテストDSL／Runnerを追加するのでなく、既存#1180／#2514の期待値とFocused回帰に反例を渡す。

参考となる研究は三件。(1) Mokav（*Journal of Systems and Software*, 2025、[DOI:10.1016/j.jss.2025.112571](https://doi.org/10.1016/j.jss.2025.112571)）の差分露呈入力、(2) モデル変換の性質保存に関する体系的レビュー（同誌2025、[DOI:10.1016/j.jss.2025.112508](https://doi.org/10.1016/j.jss.2025.112508)）の変換境界別検査、(3) LLMによるメタモルフィックテスト支援（*Information and Software Technology*, 2026、[DOI:10.1016/j.infsof.2026.108150](https://doi.org/10.1016/j.infsof.2026.108150)）の入力変形・期待関係の候補生成。いずれもTEIへの適合を証明する論文ではなく、**研究手法の採用候補**である。AIが提案した性質はOwner受理と独立Expectedを経て試験に用いる。

最初の対象は、mainの#5118で直接評価P／生成Go実Binaryの局所比較があるpositive Ruleと、#5142の状態付き判定`Decide`・#5143の記録例・#5146の暦日Ruleの範囲に限定する。`Decide`が存在しても、あらゆるRuleの生成Goや実Query Providerが状態を正しく扱えるとは限らない。#5148の複数行期間Rule、#5149のQuery行を読む状態付きReaderは審査中のため別資格とする。

| 反例 | 一因子だけ変える操作 | 成立・拒否・保留の判断 |
| --- | --- | --- |
| **MR-01 読取先の相違** | 同じ数値の別Attributeを読む | 結果が一致してもCanonical Read ID／回数が異なる実装は拒否。#5118の既存負例を基線とする |
| **MR-02 取得範囲の相違** | 無関係なRelation Coverageをcompleteからpartialへ | 局所値で確定するRuleを一律に未確定としない。全件を要するRuleでは未取得を全件とみなさない |
| **MR-03 既知反例と未知行** | 観測済みの違反を保持したまま残行の取得状態を変える | 既知反例で不成立を確定できる規則と、未知行のため成立を断定できない規則を区別 |
| **MR-04 NULLと未取得** | nullをnot-fetchedへ変更し、別の試験でif presentの有無を切り替える | Rule固有のsatisfied／not-satisfied／undecidedを固定する。NULLと未取得の一律同値化も、すべて未確定とする処理も拒否 |
| **MR-05 意味を変えない原文改版** | Ruleの説明だけを変更する | 意味上のResultが不変でも旧Source Index／旧BuildPlanの資格は失効。#5129の原文改版拒否を足場にする |
| **MR-06 Operatorの境界値** | non-negative要件にnon-zero実装を選び、入力5と0を比較 | 5の結果が同じでも0で差を露呈する。実装選択Pin／実Call／Law適合を独立に照合 |

MR-01〜06は**試験候補の識別子**であって、製品に新しく追加するRule種別や標準Statusではない。成功例だけを増やさず、既知の誤実装Mutantを検出したか、正しい実装を誤って拒否しなかったか、未知を成立に昇格させなかったかをそれぞれ数える。独立Expectedを実結果に合わせて後から書き換えない。

### 16.53 研究成果を三つの実装Packetへ引き渡す

**Packet A：P／GとSource・Builderの反証**。MR-01／05を既存positive RuleのFocused回帰へ追加する。固定するのはSubject、Source版、型付きRule、Canonical Read ID／回数、生成Go byte、BuildPlan、実Binary受領、独立Expected。結果一致と旧Planの拒否を別票で確認する。元Rule→Reader／Generator→Builder実入力を同じAttemptへ正式に束縛するR2-Pは未成立部分を残し、#2595／#4544／#2514の既存Ownerへ返す。

**Packet B：状態付きReadの判断範囲**。MR-02〜04を既存`validationeval.Decide`で検証する。局所Rule、記録内の暦日比較、複数行にわたるRelation Ruleは、必要な値・範囲・未取得の扱いが異なる。対応する生成器や実Providerがない種別をG／DのPASSと数えず`unsupported`と記録する。#5149のReaderが受理された後に、実Read Attemptの値・Presence・Coverage・Source→Rule→独立Consumerの連鎖へ進む。#2586／#2622／#4495／#2514が担当。

**Packet C：実装選択と意味適合**。MR-06を選択A→B→A、旧Scenarioコマンド、actual Call、境界値0で試す。Worldが同じでも実装選択は別の現在性を持ち、選択が正しくてもOperatorのLaw適合は自動成立しない。mainの既存選択Pinを用い、#5150の指紋一本化は独立した実装候補として検収する。#951／#2600／#1180／#2514が担当。

共通の評価票には、**Subject・Source Revision・Read ID／Coverage・Expected・変更因子・方式の適用可否・選択版と実Call・Builder／Consumer実受領・Mutant検出・再実行費用**を記録する。方式選択では、まず意味と必要Readの適合、次にTarget配布・保守対象（定義、Generator、Hook、手書きGo）・変更波及・実行費を比較する。生成行数が多いこと、あるいは解釈のみであること自体に優劣を付けない。

**現在の資格**：研究文献の方法と現行mainに存在する限定実装を照合した計画。MR-01〜06の追加製品試験、実ProviderのRead Coverage、正式R2-P／R3、Ownerの意味受理、非Plugin Windows Studio Stage1→Stage2は**NOT RUN／NOT PROVEN**。既存P0の順序を変更せず、新Runtime／Registry／Graph Runner／第二Expected正本を導入しない。


### 16.54 実SQLの取得範囲をRuleの判断資格へつなぐ（2026-11-17）

前節までの研究上の反例を、他の設計レーンで具体化した**DPC-16〜20**へ引き渡す。#5148（期間非重複Rule）、#5149（SQL Executorの行を読む`validationread`）、#5150（Operator選択指紋の一本化）はmainへ統合済みである。§16.52〜16.53に残る「審査中」は執筆時点の記録である。一方、SQL Executor→Readerの局所試験は、通常の製品CLIから実Providerを呼び、同一AttemptのRule結果を独立Consumerへ届けたことを意味しない。

**最初の研究成果の実装先は「取得範囲の根拠」**とする。実際には4行あるRelationから2行だけを返すSQLで、Callerが`CoverageComplete`を申告しても、全件性を保証した証拠がなければRuleの成立を認定しない。Read値が正しいことと、必要な範囲を読めたことは別の性質である。既知の二行が同じ組・時点で重複していれば`no-overlap`の不成立は部分取得でも確定できるが、重複が見つからないだけでは全件の成立を確定できない。単一値の`positive`や同一記録の`not-after`に、無関係なRelationのpartialを機械的に伝播させない。

検査を次の四つの既存Ownerへ分ける。**DPC-16**はQuery／Function Data Contextから全件性を申告できる根拠と、虚偽completeの拒否。**DPC-17／18**はSQL NULLと未選択列、decimalに不適切なREALを渡す場合の精度・型の拒否。**DPC-19**はWhole Record／明示Field／任意Field Projectionで失われるPresence／Coverageを`lossy`として示し、公開Grantへ昇格させない。**DPC-20**は期間重複Ruleの確定・未確定を通常CLIの実Read→独立Consumerまで同一Attemptでつなぐ。既存の[製品完成計画のDF-P4a〜d](../workstreams/PRODUCT_COMPLETION_PLAN.md)と[標準フロー設計§12.11〜12.13](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)を正本として再利用し、第二の実装計画を作らない。

| 反例 | 読取・意味の境界 | 独立Expectedが確認すること |
| --- | --- | --- |
| MR-02／03 | 2/4行だけを読むSQL、同じ行集合でcompleteを虚偽申告 | 未観測行を「存在しない」とみなさない。既知反例による不成立だけは保持 |
| MR-04 | SQL NULL、SELECTで未取得の列、数値0 | NULL／not-fetched／presentの区別を保持し、Rule固有の判断理由を出す |
| MR-01 | 同値の別Attribute、Whole／Field投影 | 値が一致してもRead ID・必要な状態・対象Scopeが違えば同一実装とみなさない |
| MR-05／06 | 原文改版、実装選択A→B→A | 結果の一致と旧Planの現在性、Operatorの意味適合を別に検収 |

### 16.55 研究成果をCoreへ昇格させる条件と停止線

研究成果の扱いは、**(1)既存のData／Rule／Process／Operatorで表せる、(2)標準型・関係・状態の不足として複数領域に共通する、(3)Provider／Target固有の事情である**の順に判定する。(1)は既存の構成要素を利用する。(2)は少なくとも二領域の独立反例を示し、意味・Identity・多重度・Scope・時点・失効の保存条件を定義したうえでCore拡張を審査する。(3)はPlugin／Adapter／Target Generatorに閉じ込める。Node配線、REA、三要素CRUD、組織の二時点、API公開Scopeを、形が似ているというだけで一つの汎用Engineへ統合しない。

実装方式P（直接解釈）／G（生成）／D（外部委譲）の比較では、**手書きから移管できた実際の判断**を計測する。最初の検収対象はDataに記述されたRule一件とし、選択済みSource→実Read→判断→実Consumerの実行事実を確かめる。Gを採用するなら生成byteとBuilder実入力、Dを採用するならProvider実CallとGrantを追加検証する。単にGoのメソッド名が一致する、図表が表示できる、生成行数が増えることを成功条件にしない。

2026-11-17時点の周辺PR #5187（X-TEAの条件付き必須）、#5190（三要素CRUDの相反）、#5200（Markdown Readerの無言の読み飛ばし）、#5202（セルフビルドの書込境界）は**統合状況と実証範囲をそれぞれ確認してから**比較対象へ取り込む。研究計画の更新だけでは、実SQLの全件性保証、通常CLI→Provider→Consumer、正式R2-P、Ownerの意味受理、非Plugin Windows Studio Stage1→Stage2は**未実証**である。これらのP0を優先し、新Runner、Host、Expected正本、汎用Query Engineを先行追加しない。

### 16.56 Rule正規形の採用判断を、実Queryの全件性保証と混同しない（2026-11-17）

[Rule正規形・Operator署名の設計決定](../design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md)では、Ruleを「一つのOperatorと名前付き入力の割当て」として扱い、**必要な入力の型・粒度・値／有無・Relationの全行・部分観測で反証できるか**を署名へ集約する。これは移行の設計判断であり、現行六種のValidationがすべて正規形へ移行したことを意味しない。Query束縛の`covers`は、選択したQueryが供給する範囲についての**宣言**であって、実SQLがその範囲を取得した証明ではない。

宣言だけから全件取得を認定する実装候補[PR #5341](https://github.com/hat47x/tei-platform/pull/5341)では、宣言を変えずにSQLが明細一行を落とすと、一意性違反を見逃して「成立」と判断できる負例が確認された。このPRは**closed／unmerged**であり、完成した機能として計上しない。採用するのは「宣言と資格を分ける」という反証から得た境界である。Callerが`CoverageComplete`を渡せることも資格にはしない。

[標準フロー設計§12.14〜12.16](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)のDPC-16a〜dを、§16.54のMR-02／03に対する**実装順と独立Expected**として用いる。初手はD1の4行に対してfirst_pageが2行を返す一因子を固定し、同じ実SQL結果でCallerの申告だけを変えて、根拠のないcompleteをReaderへ渡さないことを検査する。次に既知の重複違反は確定、見えない行の一意性成立は保留、別Scope／Bindingの資格流用を拒否、0行だけで不存在を認定しない、の順に検証する。

| 検収する関係 | 反例または未立証時の扱い | 資格の上限 |
| --- | --- | --- |
| Operator要求→Query宣言 | Relation／親Identity／Scope／時点のずれ、必要な全行の未宣言 | 静的な契約適合に限定 |
| Query宣言→実Provider取得 | 宣言を残したまま一行落とす、ページ中断、異なるBinding／Snapshot | Qualifiedな取得範囲を別途確認 |
| 実取得→Rule判断 | 既知の反例は不成立、未観測の成立は保留。NULLと未取得も別理由 | Ruleごとの判断理由に限定 |
| Rule結果→実Consumer | 宣言・Inspector表示・生成HTMLの一致だけで独立受領を主張しない | 同一Attemptの実受領と独立Expectedが必要 |

既存`validationeval.Coverage`の二値は維持する。証拠不足は検収票では`unknown`、Rule入力では保守的に`partial`とするが、**未立証と実際の部分取得は同義ではない**。一般SQLの全件性証明、全Providerへの拡張、新しいCoverage Engineを初回の合格条件に加えない。

### 16.57 表現型の横断利用では、意味・投影・実行・書戻しの資格を分ける

[標準フロー設計§12.15および§13](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)と[三要素Method図面契約](../design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)を、研究成果の第二の適用例とする。Dataの同じ値を表・Graph・Node・生成Viewへ表示できても、意味Identity、Relation／Edgeの個別Occurrence、向き・多重性、値の状態・精度、Coverage、Scope／時点、Source版が保たれた証拠にはならない。同名Nodeを結合する描画やField投影で状態を落とすことは、read-onlyの表示選択として許容できても、元Sourceの編集対象や公開Grantを確定させない。

ここでの試験は**同じD1の実Readに対する表示経路の追加観測**とし、新Graph Runnerや独立データ正本を作らない。まずDF-P4aのCaller拒否を満たし、その後にProjectionで失った状態を`lossy`として示し、Qualified Subject／Occurrence／Source Revisionを再解決してから編集を許す。Ruleが`undecided`でも図やHTMLが描けることと、Ruleの成立・公開許可は区別する。

[実DBの行キー・Relation判定をHTMLへ渡すPR #5346](https://github.com/hat47x/tei-platform/pull/5346)などの変更は、統合状態と実Consumerの受入を確認してから証拠へ加算する。ここでの研究計画追補は**docs-only**であり、DPC-16aの製品Caller、実PostgreSQL→通常CLI→独立Consumer、Source編集往復、R2-P、R3、Windows Stage1→Stage2、Ownerによる意味受理の新規PASSを主張しない。

### 16.58 実製品の到達点で研究成果の適用先を更新する（2026-11-21）

§16.54〜16.57は2026-11-17時点の判断と反例を残す。現在の受入と次の対象は、優先順位の正本 [plan/NOW.md](../NOW.md) で判断する。研究計画は第二の開発順序やGateを作らない。

- **取得と判断**：mainへ統合された #5571 は第一Webの実PostgreSQL Readと同一トランザクションで対象Query・Relation・物理表／RLSの資格を判定し、可能な範囲で Relation Rule の成立を認める。#5583 は非所有者RLSで重複行を隠した負例を実DBで検査し、見かけの一意性を `satisfied` にしない。これらは「特定の実DB／Query／Roleで検査した取得資格」であって、全SQL・全Providerの完全性定理ではない。
- **Consumerまでの受領**：#5492 の実Chrome DOM、#5633／#5642 の公開手順・出荷フォーム、#5687／#5708 のValidation早期停止は、実Readと表示・制御の限定した縦断を実証した。手書きReference Web画面をTEI Generatorが生成した証明、業務Commit／Receipt、初回利用者自身の0〜5手順完走ではない。
- **Studio編集の境界**：#5630 は実EdgeのReference編集→Preview／Review／Accept→Source一セル保存→生成したWindows Stage2の可視差を同一試行で確認した。#5669 は製品Wails上で未審査編集候補の実クリックと失効を検証した。しかし製品Studio自身の正式Source保存入口、Review／Accept／Writer、次のStudioへの一往復は未成立（#4583、[plan/NOW.md](../NOW.md)）。
- **Source改版**：#5691 はOperator宣言のファイル移動で意味同値でも旧Source Indexを再利用しない実Go回帰。協調しない書込みの原子的CASとA→B→Aの履歴証明は別であり、現行のbyte照合を万能な競合防止としない。

研究上の『結果を評価できる』と、製品として『利用者が変更を完遂できる』は別である。以後の比較単位は単発のOperator／生成成果物数ではなく、**同じSource改版と同じ対象を束縛した、意味Read→判断→Consumer受領／編集候補→Review・Accept→保存→再読込→再生成の観測辺**とする。検査ごとに、どちらの経路を実際に通したかを明記する。

### 16.59 研究を既存P0に渡す最小反例と採用条件

未完の研究項目を次の既存Ownerへ渡す。新しいResearch Runner・Core Lens Engine・Expected正本・第二Hostは作らない。

| 検査 | 反例と独立Expected | 受け渡し／現在の扱い |
| --- | --- | --- |
| RAI-01 観測十分性 | 同じ表示2行でも、実4行のうち残り2行が未取得なら一意性の肯定は保留。観測済み重複の不成立は確定。0行も全件の不存在と同一視しない | #2586／#2514。#5571／#5583の実DB試験は再利用し、別Scope・Snapshotの流用だけを未検査差分として追加 |
| RAI-02 編集の無変更性 | 表／Graph／Studioで見た目を保存し直しても、変更していないSource・隠れた値・Relation occurrenceを更新しない。単なる表示一致では合格にしない | #4583／#2621／#2514。製品Studio保存入口が無ければ `unsupported` と判定 |
| RAI-03 編集の一意な書戻し | 同名二Node・多重Edge・集約表示、別Source版、部分取得、複数Writer競合で編集対象が一意でなければ保存候補を正式Acceptへ進めない。成功時はSourceを別読込し、指定した一セル以外の不変を照合 | #4583／#2497／#2500。Reference成功を製品Writerの資格へ転記しない |
| RAI-04 実行と効果の分離 | Web画面の `completed` やHTTP 200、合成Commandの到達を実DB Commit／Receiptと数えない。Validation拒否ではAuthorize／Effect呼出0を独立Spyで確認 | #1119／#1174／#2514。#5687／#5708の限定試験を再利用 |
| RAI-05 汎用Operator拡張 | `within(value, low, high)` の入力名を別文書・異なる読込順で束縛。NULL／未取得／欠けた入力とRule正規形の誤接続を独立Expectedで拒否 | #4359。初回利用者の手順0〜5完走より先に新DSLを要求しない |

**理論からの適用**：問い合わせの「certain answers」や相対的完全性の研究は、未観測行があっても確定できる主張とできない主張を分ける検査の参考になる（[Relative information completeness, ACM TODS 35(4), 2010](https://doi.org/10.1145/1862919.1862924)）。2026年の [Lenses for Partially-Specified States](https://doi.org/10.1007/978-3-032-22723-2_2) は複数Viewの部分的な更新意図を扱う。TEIでは `get/put` の数学的性質をそのまま製品保証とせず、未指定Field、隠れたデータ、同一対象束縛、無変更保存、競合拒否を **RAI-02／03 の反例**として採用する。論文がTEIの保存を実証したことにはならない。

**採用の順序**：まず [plan/NOW.md](../NOW.md) の初回利用者0〜5完走、次に製品Studio自身の編集→Source正式保存→Stage2 Windows可視差を既存 #4583 で一巡する。独立Expected・権限・Source版・実Consumerを保持した上で、二領域以上で同じ意味上の不足が再現した場合のみCore拡張を審議し、それ以外は標準OperatorかPluginへ留める。研究の整理だけで到達点を変更しない。

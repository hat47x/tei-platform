# 製品診断・外部宣言の投影・説明/図解/実行の展開・コード生成

§40〜44（2026-11-14）。このファイルは [TEI Everything is Data — 最小Bootstrap・Role解釈循環・利用資格の接続計画](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md) の一部です。状態・読み方はその入口を正とします。節番号は移しても変えていません。

## 40. 2026-11-14 自己記述DSLの第一製品診断：四層の拒否位置と独立Expectedを実装する（設計・実装引渡し）

### 40.1 P0の次の小実装：同一の不正Capabilityを「読めた／意味を決めた／起動を止めた／公開可能」に混同しない

第31〜38節の自己記述契約に、[#4652](https://github.com/hat47x/tei-platform/pull/4652)のDSL診断／Capability実行前拒否の四層、[#4653](https://github.com/hat47x/tei-platform/pull/4653)の実Consumerまでの横断検収を接続する。対象は、**既存Grammarで表現できる一つのCapability宣言**。新`rule`構文、`*.tei.md` Reader、第二のParser/Validatorを先に正式採用しない。

現行mainの`internal/semantic/capabilityinvoke/invocation.go`には`validateInvocationDeclaration`があり、`validateResultContract`の結果整合、およびInput名・型参照・Effect宣言の構造を、`adapter.Invoke`へ進む前に検査する。この実装には、実Sourceのbyte span、全Workspace参照解決、現在Host Grant、公開Entry、Provider真正性、値／NULL／業務意味受理は含まれない。この**できることとできないこと**をStudio/CLI/AIへ同じ診断として投影する。

| 層 | 正本・実行入口 | 受入条件 | 意図的に断定しないこと |
| --- | --- | --- | --- |
| **L1 Authoring Syntax** | 現Source byte→既存Language Plugin/Parser→既存Anchor/diagnostic | Sourceに実在する異常の位置を示す。byte span・Occurrence・Workspace Revisionを保持。未読込Source、旧Frozen Source、`*.tei.md`未結線はfail-closed | Syntax Parse成功＝Semantic受理。SourceのないRuntime errorへ偽のspanを合成 |
| **L2 Workspace Semantic** | 実`workspace.Load`/`validation.Validate`、Canonical identity/TypeRef/Relation/Source Index | ID重複、未解決TypeRef、異なるScopeや正本の不足を、当時のWorkspace実入力と照合。局所の無関係Subjectは閲覧継続 | 全Workspace valid＝実Entry公開、Required完全取得、Current Grant |
| **L3 Pre-dispatch** | main`capabilityinvoke.Invoke`の宣言静的検査→実Adapter | Input名重複、Input名／型欠落、Output/Outcome両立不備、Effect形式不正、nil contextを**実Adapter call=0**で停止。すでに検出する既存Validatorがある場合は重複実装しない | 宣言`Effect=nil`を業務pureと認定。実Adapter呼出結果やProvider／DBの意味適合 |
| **L4 Product Admission** | 公開Entry/Host選択Provider/現在Principal・Grant・Target・Source Revision | 通常製品入口から選択された実Providerへ呼び出す前に、現在のHost/Source/Artifact/Scopeを再評価。未公開／失効／選択B→実Aならcall0 | L1〜L3 PASSが公開許可やEffect/Commit Receipt。通常CLIや外部Consumerが実受領したという推論 |

**責務の接合**：L1/L2は[#4359](https://github.com/hat47x/tei-platform/issues/4359)/[#4361](https://github.com/hat47x/tei-platform/issues/4361)、L3はmain統合済み[#4629](https://github.com/hat47x/tei-platform/pull/4629)/[#4636](https://github.com/hat47x/tei-platform/pull/4636)と[#4495](https://github.com/hat47x/tei-platform/issues/4495)、L4は[#3422](https://github.com/hat47x/tei-platform/issues/3422)/#4495/#1174が所有。四層の結果を取りまとめるための独自判定器は作らない。Source診断とGo Runtime errorは対象/Source Revision/Scopeが合うときだけ連結し、後者にない位置を創作しない。

### 40.2 既存の反証を「誤りの起きる場所」で分割する

新しい独立Expectedの第二正本を作らず、[#4652](https://github.com/hat47x/tei-platform/pull/4652)のACD-01〜08、#2514の較正、#1180のScenarioへ参照を追加する。実装最初のケースは、既存Sourceで到達できる**ACD-02／ACD-03**を優先する。

| 組み合わせ | 意図した一因子差 | 必ず確認すること |
| --- | --- | --- |
| **ACD-02/03** | 宣言内Input名重複、ResultのOutput/Outcome不正併記 | L1で実spanを保持できる範囲とL2の既存検出Fit/Gapを実測。L3では宣言不備→`adapter.Invoke` call0を実試験し、他層のPASSを代用しない |
| **ACD-05** | 形式は正しいがTypeRef参照先がない | L1 Parse成功は許すがL2で要素と解決対象の不一致を検出。L3の単純な`type != ""`のみで意味的TypeRef存在を捏造しない |
| **ACD-06** | Effect欄が省略された | 静的に不正でないことと、業務pure/Runtime無作用/Host side effect未発生を分ける。業務pureの推定なし |
| **ACD-07/08** | SourceにないCanonical ID、改版前後で同IDの別内容 | L1は存在しないSource spanを捏造しない。Current/Frozen/Revisionsを固定し、旧診断や旧Pinned Subjectが現在の別Meaningへ自動移行しない |
| **Owner／Host対照** | 上記の構造的な宣言は正常だが、Entry未公開または現在Grant失効 | L1/L2/L3がPASSでもL4は拒否し、Providerの実呼出しは0。`pure`と認可を混同しない |

**実証可能な最小PR**：同じSource byte/Subjectについて`ParseSelected/Workspace Validate/Capability Pre-dispatch`が既存APIでどう扱われるかを、既存Go testに局所追加して比較する。既存L1/L2診断がない場合はその空欄を`unsupported/unbound`と記録し、Runtime文字列へ架空のspan/diagnostic codeを付け足さない。新規Grammar採用やSource Writerを先行条件にしない。

### 40.3 実RunnerでExpectedが誤っていた事例を使い、独立検証を強くする

[#4637](https://github.com/hat47x/tei-platform/pull/4637)のHost-owned REA実Readerでは、**同じProducer Evidence IDを二つのRootで扱う試験**が追加された。初回Expectedは「Root Bの改変Rawに合わせてBinding digestを変更すれば正常Candidateを返せる」だったが、実Go testは`OPERATION_FAILED`を返した。**Raw digestが合っても、正規Producer deliveryが証明されない**ためであり、Provider/Reader側の制約を緩めてExpectedへ合わせるのは誤り。修正版ではA/Bの両Rootを未改変同一Rawで正常化し、その後の改変Bは負例へ分離。BのDigestを更新しても改変後のProducer deliveryを受理しない。

この事例をDSL自己記述にも適用する：**テストから独立したExpected**は「固定JSONが存在する」ことと同義ではない。前提に反するExpectedは修正し、その一因子差と観測を履歴として残す。Source/byte一致、Producer/Parser申告、Role名、Candidate generated resultを**それ自身の正解**として自己採点しない。READ→Project→Deliverの各境界に独立根拠がなければUnknown/Unacceptedを維持。L1のByte spanとL3のAdapter call0も、それぞれの独立対照を持つ。

新REA実Readerの**現PR HEAD`9b8f5ca9b50d34040cfa0682f026f4fc29090f01`**では、Actions取得時点で**12 Workflowすべてcompleted/success（旧・中間判定11件成功／Health実行中は履歴として区別）**。別Process Readerや二Rootテストの限定成功も、Studio/Wails/MCP/AI Recipientへの正式配送・Current Principal/Grant/Disclosureを証明しない。#4503/#2516への既存引渡しを維持する。

### 40.4 最新Studio CIの回復を正確に反映し、P0を前へ進める

[#4587](https://github.com/hat47x/tei-platform/pull/4587)の旧HEAD`357345d7`では、Windows通常Desktop JobでOS情報取得のPowerShellが15秒Timeoutとなったが、生成Desktop Jobは成功していた。新HEAD`9b58533df8764a74c578d478d8c6ee92a382642e`はOS版記録だけをPython`sys.getwindowsversion()`へ変更して外部PowerShell実行への依存を除いた。対象[Windows Workflow #43572235468](https://github.com/hat47x/tei-platform/actions/runs/43572235468)の**generated-desktop-webview2-smokeとdesktop-webview2-smokeの両Jobがcompleted/success**であることを直接確認した。新HEAD全12 Workflowは、その後**12/12 completed/success**まで直接再確認できた。途中の9件成功・3件実行中は履歴上の中間値であり、最新の判定ではない。

この局所修正でWindows**B0/H0/H1のCI再検証範囲**は改善したが、Non-Plugin`BuildExecution/ArtifactSet`で`N0→N2→N3`を実起動し、**Stage1 TEI image自身がStage2 Studio Windows exeをBuild→そのStage2 exeでWebView2を受領**するP0/B2/B3は別。テスト前のOS診断プロセスが不要な単なるPreflightにならないことは製品品質上の改善だが、実Builder/Artifact/Toolchainの完全閉包に読み替えない。

### 40.5 次の着手・担当・計画への組込み

| 優先／Owner | 最小の着手単位 | 合格と不合格の境界 |
| --- | --- | --- |
| **P0 #4359/#4361＋#4495** | 旧Capability SourceのACD-02/03についてL1/2/3の既存Go入口を実比較。現mainの`validateInvocationDeclaration`とSource/Workspace Validatorを再利用 | Runtime`adapter.Invoke`を0で停止するが、Sourceにないspanを作らない。L4公開・Grant/実Providerを別試験 |
| **P0 #2831/#4583** | #4587新Windows両Job successを基線に、選択されたNon-Plugin Build Intentの`N0→N2→N3`と実Stage1→Stage2を結線 | 同HEADの実Stage2 Windows WebView2到達だけをB2/B3申請。新Windows両Job successをStage2自己構築とは呼ばない |
| **P1 #2514/#1180** | ACD-01〜08を既存Expected/Scenarioへ接続し、改版・Source不在・TypeRef未解決・Effect未宣言の一因子反証を保持 | Invalid Expectedに合わせてReader/Interpreterを弱めない。旧Source/未取得をCurrent Positiveへ昇格させない |
| **P1 #4503/#2516** | REA二Root・子Processの実ReadからCurrent Principal/Workspace/Recipient別Disclosureまで段階検証 | Test Child ReceiptとProducer Delivery/Current Grant/外部Consumer受領を別に評価し、許可前のWeb/MCP公開は行わない |
| **P1 #4653/#2620** | 新Consumer横断計画を**正本追加ではなく既存Ownerへ戻す参照索引**として利用し、Definition/Binding/Authority/Execution/Acquisition/Delivery/Acceptanceの各既存Receipt位置を対応付ける | 専用Universal Validator/新Proof Engineを作らない。どこが未観測か分かるようにする |

**本節で成熟した判断**：DSLの自己記述を「定義できた」「文法的に正しい」「実行宣言を静的に検査できた」「実Providerを呼べた」「権限を得た」に分け、それぞれ既存の実コードと独立Expectedを使う。新しく実装する必要があるのは**同一Subjectと同一RevisionでのL1/L2/L3比較という小さな接続試験**であり、新Meta Schemaや「すべてを知る」診断器ではない。

**状態**：`39はGitHub現mainの実コード、Draft #4652/#4653、既存Actions・REA反例に基づく**Docs-only追加**。今回新しいGo/Windows/E2E・Parser/Studio/Child testを実行したものではない。#4587新HEAD両Windows Job成功も全Workflow/正式Stage2/Owner Meaning受理を証明しない。

<!-- tei-self-description-schema-view-20261114 -->
## 41. 2026-11-14 外部の宣言を読みやすく投影し、安全に編集するための実装順

### 41.1 まず実現するのは、構文の自由化よりも「理解できる表示」

第38・39節では、意味の同一性、段階ごとの実装、実読取範囲、Toolchain、構文診断と実行直前の拒否を切り分けた。次に必要なのは、それらの情報をドメイン専門家が**普段は簡潔に読み、必要なときに根拠へ戻れる**形にすることだ。

[協業UX Draft #4605 第32節](https://github.com/hat47x/tei-platform/pull/4605)と、[宣言的構文 #4359](https://github.com/hat47x/tei-platform/issues/4359)、[Language Plugin #1018](https://github.com/hat47x/tei-platform/issues/1018)、[投影と逆写像 #2497](https://github.com/hat47x/tei-platform/issues/2497)を共通の実装線に置く。最初の対象は**公開した固定JSON Schema一つ**とし、独自DSLの文法を何でも定義できる仕組みを先に作らない。

利用者が最初に見るものは、業務上の名前、属性、参照先、必須条件、制約の概要でよい。`$defs`／`$ref`の解決経路、原文位置、型・制約・Operatorの細部、版と実装の選択、未解決の理由は、Inspector・ツールチップ・ジャンプ・診断から必要に応じて確認できるようにする。この「情報を減らす」操作は**画面上の折り畳み**であり、元のSourceや意味情報を削除することではない。

### 41.2 意味の特性は、構文と表示形式の中間に置く

新しい大きな共通Schemaではなく、TEIが持つ標準データ構造・Role・Facet・型付き参照の上に、必要な**意味特性**を明示的に束縛する。

| 観点 | 区別して保存・検査するもの | 誤った実装 |
| --- | --- | --- |
| **識別** | Source occurrence、Qualified Subject、意味ID、Graph node/edge ID、表示ラベル | 同名属性や画面上の座標を同じ実体とみなす |
| **関係** | 参照方向、多重性、所有関係、関係自体の属性、適用条件 | Graphの見た目だけで意味上の関係を決める |
| **順序・集合** | 意味上の順序、表示の並び、重複許容、単位・精度、NULL／欠落／未知 | 並べ替えや表示上の省略で意味まで変更する |
| **制約** | 型、必須性、選択肢、条件付き制約、適用Scope、制約を検査した実Operator | 外部Schemaを構文解析しただけで制約が成立したと認める |
| **投影** | 元の要素・参照先、変換の損失、曖昧性、逆写像の可否、Source版 | 図に出せなかった情報を無かったことにする |

JSON Schemaでは特に、`$ref`、`$defs`、`oneOf`／`anyOf`、配列、追加Keyword、未知の拡張を、**読み取れたもの／未解決のもの／TEIの標準構造に写せないもの**として分ける。`oneOf`は「複数の候補を自由に選べる」という表示へ単純化しない。外部参照の所在や権限が不明なら、勝手に取りに行ったり意味を補ったりしない。

ここでいう意味特性は、外部仕様をTEIの業務モデルへ無断変換する許可ではない。構文木から得た候補と、検証・受理済みの意味は引き続き区別する。Graph・Tree・Table・属性カードは**同じ対象についての別の見方**であり、それぞれ第二のSource正本にならない。

### 41.3 読取・説明・入力支援・編集・実行を別の達成段階にする

最初から双方向編集や新言語の実行を一括で実装しない。既存Workbench、Reader、Validator、Source Writer、Operationと権限の境界を利用する。

| 段階 | まず確認すること | 許されない近道 |
| --- | --- | --- |
| **V0 原文を読む** | 選択したReader/版、Raw byte、対象のOccurrenceと原文位置が実在すること | Parser成功を意味受理とする |
| **V1 分かりやすく説明する** | Tree・属性表・制約一覧・Inspectorが同じ対象へ戻ること。非対応や未取得を区別できること | 見えない`$ref`や制約を無音で捨てる |
| **V2 入力を支援する** | 既存L1構文診断とL2 Workspace検証の根拠が原文位置へ戻ること | Runtime側に存在しないSource位置を作る |
| **V3 一項目だけ編集する** | 逆写像が一意な項目に限り、対象ID/元Revision/原文差分を固定してPreview→条件付きWriter→独立再Read | 非可逆Graphや古いAI案から自動保存する |
| **V4 実際に使用する** | 選択された実装、実Consumer、現在Grant、Provider/Effect Receiptを用途別に検証 | 表示・診断・保存成功から実行許可を推定する |

V0～V2の閲覧は**最初の小実証**。V3は#2497/#1124のSource Writer契約が既に対応できるときだけ一項目で試す。V4は#39のL3/L4および既存Host/Provider側の資格であり、JSON Schema表示実装からは自動で開かない。原文のコメント、改行、キー順、未知Keywordなどは、特定のWriterが安全に保持できると確認できるまで、原文を自動整形しない。

人間とAIには同じ「対象・元版・差分・検証結果」を見せる。AIの提案は候補であって承認済みの変更ではない。Editorの未保存内容と保存済Source、表示中の対象とPinned対象を区別し、背景の再検査によって選択や未保存編集を壊さない。最初の画面結線は[#4605](https://github.com/hat47x/tei-platform/pull/4605)の既存**UX-PIN／UX-DIAG／UX-READ**へ割り当て、新たな第四のUX実行票を作らない。

### 41.4 構文自体の自己記述は、有限なBootstrapから段階的に行う

TEI DSLの構文定義を通常のデータとして保持し、図や入力支援もそこから生成する構想は維持する。ただし、初めてその定義を読むParserまで自己記述へ置き換えると起動根拠が循環する。

初期段階では**既存の有限Seed Readerと、明示選択されたLanguage Plugin／Parser実装**を使う。採用候補の文法記述を固定Parserで読み、構文候補→標準データ構造→意味の型・Role・Operatorへ落とし、旧版Readerと独立Expectedで検査する。記述されたGrammarが自身を承認したことにはしない。ANTLR／Tree-sitter／PEGなどは、Source位置の精度、エラー回復、決定性、版Pin、対象Target、編集との相性を比較してから選択する。

「自由な構文」を最終目標とする一方、**最初の製品成果は、外部Schemaを安全に読むこと**とする。業務DSLに`struct`／`func`やGo型引数を表出させない。入力順は業務専門家の認知順を優先し、Markdown/Graphviz/関数チェーンは、標準構造の糖衣表現として元形式を保つ。

### 41.5 独立Expectedに渡す、最初の八つの反例

下表は[#4605 第32節](https://github.com/hat47x/tei-platform/pull/4605)のSX-01〜08を、自己記述の既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ**重複させず参照するための実装順**である。新Test SSOTやRenderer Registryは作らない。

| 受入対象 | 最初の一因子差 | 正しく停止・表示すべきこと |
| --- | --- | --- |
| SX-01／V0-V1 | `$ref`／`oneOf`／未知Keyword | 読めた範囲だけを説明し、未知要素・損失を明示する |
| SX-02／V1 | 同名属性が別Occurrenceに存在する | 表示名だけでは編集対象を確定しない |
| SX-03／V2 | Parserは通ったが参照先Role・Type・Operatorが未解決 | 構文成功と意味検証の未達を別に診断する |
| SX-04／V3 | 元SourceがR0→R1→R0、あるいはDirty Bufferと競合 | 古い位置情報から自動Patchせず再確認する |
| SX-05／V1 | Source一部が未取得・非開示 | その存在・件数を不適切に漏らさず、取得範囲を不明として扱う |
| SX-06／V0 | 同じLanguage名で別Parser版・未選択の自己記述 | 明示Pinなしに実装を選ばず、起動循環を拒否する |
| SX-07／V1 | 同じSourceをCLIとStudioで別表示 | 対象ID、制約、既知の損失を照合し、画面の成功をRuntime成功へ流用しない |
| SX-08／V2 | Background診断・後着AI応答・Focus移動 | 現行選択とPin・未保存編集を変更しない |

最初の実装Caseは**固定JSON Schema一件のV0/V1と、Source位置に戻るV2の診断一件**までとする。逆編集V3と任意文法V4は後続。数学・統計・WBS/PERT・科学Toolkit（[Draft #4663](https://github.com/hat47x/tei-platform/pull/4663)）にも投影の仕組みは再利用し得るが、数値計算の正しさや単位・精度・時系列等の適合は各専門Operatorの独立試験が必要であり、Rendererの合格を領域計算の受理にしない。

### 41.6 最新の実装状況を踏まえた、次の変更単位

**第一優先：Studio Desktopの自己構築（#4583/#2831）**。[#4587](https://github.com/hat47x/tei-platform/pull/4587) 現HEAD `9b58533df8764a74c578d478d8c6ee92a382642e`は**12/12 GitHub Workflow completed/success**。通常・生成のWindows WebView2両Jobも同じHEADで成功した。ただしこれは**生成された部品・Desktop B0の実利用**まで。Non-Plugin BuildExecutionでN0→N2→N3を実駆動したことや、Stage1がStage2 Windows Studioを生成し、そのStage2を起動したB2/B3は未実証である。#4634のBuilder pin成功や#4648のToolchain観測を合算しない。

**並行する最小診断：CapabilityのSourceから実拒否まで（#4359/#4495）**。[#4654](https://github.com/hat47x/tei-platform/pull/4654)現HEAD `a7a9aec8a2450be1f3fa9bd2c4aa19826c01fa98`は**7/8 Workflow success・Repository Health failure**。実ログでは`internal/syntax/capability_authoring_preflight_boundary_test.go`の`gofmt`差分が失敗要因で、Goの全テスト自体はPASS。[#4655](https://github.com/hat47x/tei-platform/pull/4655)現HEAD `3261d172a573ba95e56236291b5a572fd7dbc9e4`も**7/8 success・Health failure**。実ログでは`internal/validation/capability_input_parity_test.go`の`gofmt`差分に加え、mainへ統合された設計文書`CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md`が`plan/design/README.md`索引に載っていないため、`TestPlanReadmesMentionEveryEntry`が失敗。これは**Source→Parser→Workspace Validator→Adapter前拒否**の論理が実装不能という証拠ではなく、まず整形・索引を正しいブランチ上で修正して同一HEADのCIを再実行するべき状態である。成功した一部テストをPR全体PASSとは記さない。

**既存REA試験の更新**。[#4637](https://github.com/hat47x/tei-platform/pull/4637)現HEAD `9b8f5ca9b50d34040cfa0682f026f4fc29090f01`は**12/12 Workflow success**。Hostが固定したSelectorからbyteを読んだ実績と、許可されたStudio/SHO/AI Consumerへの現在時点の開示は別である。Raw Digestを変更してもProducerによる元の配送が証明されない場合は受理しない独立Expectedを保つ。

**実装の切り分け**：P0は①#4583 Stage1→Stage2の実Build、②既存CapabilityのL1/L2/L3診断の復旧と一結線。P1は③JSON Schema V0/V1/V2の限定read-only UX、④実Provider/独立Consumer、⑤一意に戻せる編集V3。P2は⑥Language Grammarの自己記述、⑦数理・科学Toolkit等への広げ方。外部JSON Schema対応、AI協業、独自Syntax PluginをStudioセルフビルドの新Hard Gateにしない。

**状態**：本節は現行GitHubのSource/Issue/PR、実CI、協業UX Draftの設計を反映した**計画更新**。JSON Schema製品Reader/図解、逆編集、Grammarコンパイル、Go/Node/Windowsの新規E2E、正式Owner意味受理、Stage2再構築は本節の作業では**未実施**。

<!-- tei-self-description-execution-projection-20261114 -->
## 42. 2026-11-14 業務の意味から説明・図解・実行を展開する：自己記述DSLの最小実装境界

### 42.1 今回の結論：実行方法ではなく「何が起きるか」を表す

第40節では、外部SchemaやDSLの構文を、原文に戻れるTree・属性表・図・診断へ投影する方針を定めた。次に、業務の手順や実行の流れも同じ方式で扱えるようにする。

2026-11-14に**mainへ統合された設計**である[実行モデルの図解・Target移植 #4665](https://github.com/hat47x/tei-platform/pull/4665)と[Process/Trigger/Operation意味整理 #4666](https://github.com/hat47x/tei-platform/pull/4666)は、TEI独自のEvent LoopやHostを必要としない、実行環境に依存しない意味の分離を提案している。ここではその成果を**DSLの自己記述・図解・文章化の適用条件**に絞って取り込む。mainへの文書統合を、正式DSL文法・共通Runtime・Target間の動作同値の受理とはしない。

区別する最小の意味は次のとおり。

| 概念 | 利用者に説明したいこと | 別物として保持するもの |
| --- | --- | --- |
| **Lifecycle** | アプリケーションやHostは、いつ準備・待機・停止・復旧するか | 一件のInvocation、起動要求を発した利用者 |
| **Trigger** | 何が処理開始のきっかけになるか | Eventの宣言と実際の到来、公開Entryと呼出許可 |
| **Entry・Invocation** | どの操作へ、どの対象・入力・版・期限で依頼するか | 対象発見、Hostの現在Grant、実行Attempt |
| **Operation・State** | 業務上どの条件を検査し、どの値・状態候補を求めるか | 実Providerの選抜、実入力取得、DB Commit |
| **Effect・Outcome** | 何が保存・通知・更新され、業務上どう判定されたか | 要求された作用、作用の確認Receipt、不確実な作用 |
| **Response・Observation** | 呼出元や利用者に何が返り、何を独立に確認できたか | HTTP/CLIの返答、永続化、配送、Recipientの実受領 |

例えば「受注を確定する」という業務操作を、HTTP要求・画面操作・CLIのいずれからでも起動できる。異なるのはTrigger、Host、公開Entry、応答方式であって、共有すべき業務意味そのものではない。ただし二つの入口が同じFunction IDを示しただけで、**実際に同じProvider・権限・Input/Effectを使った**とは認めない。

### 42.2 説明文・図解・テストは同じ意味に戻れるようにする

設計書を生成する際は、Data・Function・Businessの業務記述から、読者に自然な日本語として伝えられる文章を作る。説明のためだけに実行順、業務上の条件、通知の時点を補わない。元の記述に不足があれば、文章へ仮定を紛れ込ませず、**確認すべき条件**として明示する。

| 投影先 | 主な問い | 必要なSource参照と検査 |
| --- | --- | --- |
| **業務手順の説明** | 誰が何を、どの条件で行うのか | Accepted MeaningのSubject／版、条件／例外、当該文の出典Occurrence |
| **処理フロー・状態図** | どこで分岐し、どの状態へ移るのか | Typed GraphのNode/Edge identity、方向、多重度、Guard、未知の依存、図上での損失 |
| **イベント・相互作用図** | どの契機で呼び出され、誰に返るのか | Triggerの発生、Entry、Invocation/Attempt、Responseの受領者を別Identityで保持 |
| **Data・Effect図** | 何を読み、どの保存・通知を要求するのか | Required/実Read、Effect要求/Commit/Receipt、Access ScopeとDisclosure |
| **実行Trace・検査票** | 何が実際に起き、何がまだ不明か | Source・Selected実装・Attempt・Result・独立Expected・Consumer受領 |

見た目だけの差異（Graph配置、折畳み、ラベル、表示順序）を、業務意味の改版や再Buildの理由にしない。説明文・図・Markdown・Graphvizを編集する場合も、**元のSource位置と意味対象が一意に解決できる部分だけ**既存Writerへ変更候補を渡す。生成した日本語説明が自然でも、Sourceに存在しない条件を逆書込みしてはならない。実行Traceを設計上の正常フローと混同しない。

この観点は[協業UX Draft #4605](https://github.com/hat47x/tei-platform/pull/4605)のUX-PIN/UX-DIAG/UX-READと共通である。閲覧中のBを保ったまま固定対象Aを裏で再確認する場合、BのFocus・Graph・Dirty Bufferは変えない。AIが説明や修正候補を返す場合も、限定したSource／Meaning／Scopeを明示し、古い応答や未保存編集を自動適用しない。

### 42.3 TODO・Mockで通した設計と、実Providerが動いた製品を分ける

外部処理の正式実装がまだない時点でも、業務手順・Input/Output・例外・許されるEffectの契約はTEIに記述できるようにする。設計の初期段階では、その契約に基づく**TODO／Mock**と独立したテストパターンを使って全体をシミュレーションすることは有効である。

ただし、Mockの応答は**実DB保存・通知・外部API・権限の確認結果ではない**。また、Mockが期待値を自分自身から作ると、誤った意味・順序・境界を検出できない。受注確定例の最小受入を次のように分ける。

| 段階 | 最初に確かめる内容 | 合格としない内容 |
| --- | --- | --- |
| **S0 Meaning／設計** | 受注確定の条件、入力型、業務結果、必要な外部機能と不変条件を既存DSL/Roleで記述し、文・図・テスト対象へ参照できる | 実DB更新、通知送信、業務上のOwner受理 |
| **S1 Mock Simulation** | 固定入力・独立Expectedで、正常・Guard拒否・Provider未接続・Timeoutを判別 | Mock正常応答から実Effectの成功を主張する |
| **S2 実Entry／実Provider** | 公開済みの通常製品入口、Host選択Providerと実Called Go実装、現在のGrant、実Inputの読取・型を同一Attemptで照合 | 選択の申告やreadDemandだけで物理Read／許可を証明する |
| **S3 実Effect／受領** | Commit/外部通知の実Receipt、再読取、Recipientへの配送と未確認の作用を区別 | ACK喪失・部分応答を自動成功、または安全な再実行可能とする |
| **S4 異質Target** | 同じ受理済み業務意味をCLI／Desktop／Webなどで比較し、Target Binding/Hostの差を明示 | 同じ図や戻り値だけで並行性・実行順・権限・Target同値を認定する |

これらのS0〜S4は**この節での説明用の検収順**であり、既存Self-buildのS0〜S5やStudio B0/B1/B2/B3の新しい名称ではない。正式な実行・権限・副作用の判断は[#4495](https://github.com/hat47x/tei-platform/issues/4495)、[#1158](https://github.com/hat47x/tei-platform/issues/1158)、[#1129](https://github.com/hat47x/tei-platform/issues/1129)、[#1174](https://github.com/hat47x/tei-platform/issues/1174)、独立Expectedは[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)に委ねる。新しいWorkflow Runner/Approval Engine/業務Hostは設けない。

### 42.4 最初の実証は「一つの受注操作」を三つの見方で比べる

最初から汎用Lifecycle Graph CompilerやSchedulerを作らない。既存の一Function／一Trigger／一つのread-only説明を題材に、次だけを実施する。

1. **意味の読み取り**：実Sourceに存在する業務操作・型付きEntry・Guard・必要なData/Effectを、既存Reader/Role/型付きGraphへ読み、対象ID・Source位置・不明点を保持する。SourceにないTriggerやEffectは作らない。
2. **図と文章の照合**：処理説明・Event/Call図・Data/Effect表の各表示が同じ意味Subjectへ戻ることを検査する。GraphのLayoutだけ変えても意味Revision・実Build入力を変更しない。複数Edgeが同じ両端を持っても、Edge identityと業務上の関係を落とさない。
3. **契約に基づく限定Mock**：未接続のDB／通知はTODOに残し、固定された独立ExpectedとMockで、Guard拒否、Effect未確認、Response喪失、重複Triggerを判別する。**この実験は設計の検証であり、製品の実Effect/実Consumer資格ではない**。
4. **製品入口との接続判定**：既存[#4495](https://github.com/hat47x/tei-platform/issues/4495)/[#2586](https://github.com/hat47x/tei-platform/issues/2586)が実Entry・Provider・Reader/Receiptを取得した段階で、Mockを一つずつ実実装へ置き換えて再試験する。実装のないまま図と文章の見た目だけを完成扱いしない。

代表的な反証は、[PX-01〜12](https://github.com/hat47x/tei-platform/blob/main/plan/design/PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)および[Lifecycle設計](https://github.com/hat47x/tei-platform/blob/main/plan/design/PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md)をそのまま索引とする。優先するのは**Event到来≠実行許可**、**同じ結果≠同じRead/Effect**、**Commit前通知／ACK喪失**、**Source改版後の古い図／古いAI応答**、**図Layout変更≠意味改版**の五対照。新たなCase番号や第二のFixture正本は作らない。

### 42.5 P0を変えずに計画へ反映する

**P0-A Studio Desktop**：[#4583](https://github.com/hat47x/tei-platform/issues/4583)/#2831のnon-Plugin BuildExecution→実N0/N2/N3→実Stage1がStage2 Windows Desktopを生成→当該Stage2を実WebView2で使用する経路を最優先する。[#4587](https://github.com/hat47x/tei-platform/pull/4587)現HEAD `9b58533df8764a74c578d478d8c6ee92a382642e`の12/12 Workflow成功は**B0の生成/通常Windows Consumer**の資格であり、Stage1→Stage2の完成ではない。

**P0-B 既存DSL診断**：[#4654](https://github.com/hat47x/tei-platform/pull/4654)/[#4655](https://github.com/hat47x/tei-platform/pull/4655)は現HEADとも8 Workflow中7 success・Health 1 failure。実ログで確認した`gofmt`不一致、#4655の設計索引欠落を各Ownerが修正し、同一新HEADの正式Healthを再実行する。その後、Source位置に戻るSyntax/Workspace診断とRuntime Adapter call0を小さく結ぶ。外部Schemaや今回の図解の実装を、その修復に先行させない。

**P0-C 通常Entry／実Provider**：[#4495](https://github.com/hat47x/tei-platform/issues/4495)/[#2586](https://github.com/hat47x/tei-platform/issues/2586)の通常`tei` CLI→選択した実Go Provider/実Read→Function Context→独立Consumerを並行P0として継続する。モック、Reference PG、別HEADの個別成功を一つの製品E2Eに足さない。

**P1 表現と検証**：第40節V0〜V2の固定JSON Schema閲覧・原文位置へのジャンプと、本節の一Function/Triggerのread-only説明・図・Mock比較を、同じSource-backed UI技術として利用する。実装基準は**まずデータを正しく読めること、次に意味と表現の差を示せること**。JSON Schema/科学Toolkit/汎用文法対応をDesktop Stage2のHard Gateにしない。

**P2 高度な自己記述と移植**：Grammar自体の自己記述、異言語Target、状態機械の統一、数理・統計・WBS等専門Toolkitは、既存Role/Operator/Providerと受理済み意味の実比較で段階的に採否を決める。数式/単位・精度、Event順序、Effectの独立Expectedを各Ownerが所有し、図解の成功を科学計算やTarget実行の正しさへ昇格させない。

<!-- tei-self-description-generated-readonly-effect-20261114 -->
### 42.6 「読むだけ」の定義を、生成アプリケーションの実行前後でも守る

**統合後の状態（2026-11-14）**：以下は旧mainのSourceで見つかった反証の記録であり、現在の実装状態ではない。[統合PR #4683](https://github.com/hat47x/tei-platform/pull/4683)の取り込み後、現mainの`tools/reference-application-binary/templates/main.go.tmpl`はDB不要の`validate`を分離し、通常`query/command`の暗黙`applyMigrations`を除去している。実行バイナリの無作用・全Providerでの安全性は、修正Sourceの読取ではなく[#4657](https://github.com/hat47x/tei-platform/issues/4657)の対象別実試験で判断する。

自己記述DSLが「データを読む」「検証する」と説明したOperationについて、**生成された実行ファイルが予期しないデータ変更を起こさないこと**は、構文や意味の正しさとは別に確認する必要がある。

この問題は想定上の危険ではない。2026-11-14のmainで実Sourceを確認すると、`tools/reference-application-binary/templates/main.go.tmpl`では`query`、`command`、`validate`が共通で`sql.Open("sqlite", cfg.DSN)`→`Ping`→**`applyMigrations`**を経てから個々の処理へ進む。`migrations.go.tmpl`は生成されたMigrationの`SchemaSQL`を`db.ExecContext`で順次実行する。現在の実装は、問合せや検証の入口からもDDL等へ到達し得る構造である。

一方、`generator_test.go`の既存二試験は`public.`を含むPostgreSQL方言のMigrationに対し`Skip`する。`tools/reference-application-binary/internal/appgen/model.go`の`ctx.Databases = world.Databases`／`ctx.Migrations = world.Migrations`は対象ApplicationのRequired DBへ絞っていない。`config.go.tmpl`の`TEI_ENVIRONMENT`は値として保持するが接続は`TEI_DSN`による一つのSQLite DBである。これは**Reference生成器の現状**であり、すべてのTEI製品Targetで同じ挙動が確認されたという意味ではない。詳細なSourceと修正対象は既存[生成Binary RB0 #4657](https://github.com/hat47x/tei-platform/issues/4657)／[Migration #4234](https://github.com/hat47x/tei-platform/issues/4234)が所有する。

この実例から、意味と生成物の契約を次のように接続する。

| 確認する境界 | 必要な区別 | 最初の到達条件 |
| --- | --- | --- |
| **DSL・意味** | Query/Validationの業務上の目的、宣言Effect、許されたRead Scope | SourceにEffectが書かれていないことだけで実行が無作用だとは認定しない |
| **Generator・Target** | 選択Application/Environment/Providerと、生成Entry/依存Migration/実Target方言 | 読取・検証の通常入口から暗黙Applyへの経路を除き、PostgreSQL SQLをSQLiteへ無条件に渡さない |
| **実行前の入場** | 必要なSchema/Historyの読取り、現在Grant、未初期化／不一致／未確認 | 適合しなければ`not-initialized`／`unknown`／`unsupported`で停止し、自動修復しない |
| **実行中の効果** | Query実Provider、接続モード、DBが実際に行ったDDL/DML/更新と結果 | 「Migrationを呼ばなかった」は一つの必要条件。SQL内関数等の作用まで否定するには別の制約／実観測が必要 |
| **成果物と利用先** | 実Generated Binary、Toolchain、Source Revision、Consumer Attemptと独立再読取 | Generator成功や`exit 0`だけで、無変更・現在資格・Consumer受領としない |

**最初のI0修正**は、通常の`query/command/validate`から暗黙のMigration Applyを取り除き、既存SQLiteを壊さず、未存在ファイルを必要以上に作らないことである。`validate`がDBを必要としない場合は接続そのものを省く。必要なDBをまだ初期化していなければ、暗黙に初期化せず理由を返す。明示的なSchema管理Operationの適合、Version/History、方言・複数DB選択、GrantとRollback/Receiptは#4234の後続で検収する。**「読取処理である」という宣言から、任意SQLの副作用が完全にないと推論することはしない。**

既存[RBM反証 #4657](https://github.com/hat47x/tei-platform/issues/4657)を、Source定義→Generator→実Binaryという一つの検証線に使う。

- **未存在SQLiteの通常Query**：別Processで生成Binaryを起動し、実DBファイル作成0、Migration Apply 0、DDL 0で`not-initialized`等の失敗を受領する。`Ping`やConnection初期化による副作用も含めて確認する。
- **既存SQLiteのQuery／DB不要Validation**：二度呼んでもMigration由来DDL/DML 0、Schema/行/Historyの実Read差分なし。接続が必要ないValidationではDB接続0を確認する。
- **Provider・Dialect・対象DBの違い**：`sql postgres`をSQLiteへ渡さず、無関係な別ApplicationのMigrationを選択しない。必要Target/Scopeが確定できなければ`unknown/unsupported`とする。
- **テストの実効性**：`public.`による`Skip`をMigration合格として数えない。別のSQLite適合Fixtureで生成した実バイナリを**非SKIPで起動**し、前後のSchema・データを独立に比較する。予期せぬ変更を検出するため、生成器自身が出したResultを正解の唯一の根拠にしない。

**Source／Artifactの現在資格も混同しない。** 現`model.go`の`sourceRevision`はRoot直下のエントリ名から作る簡易的な値で、ファイル内容の変化を証明するFingerprintではない。また`tools/reference-application-binary/internal/appgen/generator.go`は必要な`BuildArtifactDigest`がない場合に`sha256:PLACEHOLDER`を入れる。この値を実生成Binaryの真正なdigestと呼ばない。実Artifact DigestはBuild完了後の外部Receipt/Manifestへ記録し、World/Model/Artifactの再利用・失効は[#2600](https://github.com/hat47x/tei-platform/issues/2600)の判断に戻す。自分のバイナリに自分の最終Hashを埋めることを自己記述の必須条件にはしない。

### 42.7 処理の抽出・移植でも、実際の契約を保てる範囲だけ変換する

同日mainへ統合された[実行モデルの契約保存変換 #4673](https://github.com/hat47x/tei-platform/pull/4673)は、第41節の図解を**実際のリファクタリングへ適用する際の境界**を具体化した。図の一部分をFunctionとして切り出すとき、見た目のまとまりだけでは独立した業務処理にならない。

まず変換の性質を分ける。

| 変換 | 最初に確認すること | 必ず残す条件 |
| --- | --- | --- |
| **表示だけを変える** | Tree/Graph/Layout/説明文の表示差分 | Source/意味Revisionと実Buildを不要に変更しない |
| **糖衣構文を変える** | 変更前後のSource位置、解釈Parser・Role・Required | 同じ構造候補でも原文同一・Owner意味受理と同一視しない |
| **処理単位を切り出す** | 境界を横切る型付き値、Read依存、例外、評価順、時点、状態所有 | Context/Grant/Transaction/Effectの必要部分が欠けたら実変換しない |
| **別Targetへ移す** | Targetが要求順序・精度・NULL・Effect/復旧を満たせるか | 実CallとConsumer受領を別々に確認し、同値Resultのみで合格にしない |
| **意図的に仕様を変える** | 変更理由・新Expected・Ownerの判断 | 従来の意味保存変換と偽らず、意味の受理からやり直す |

具体例は、受注確定の処理図から「受注情報を読む→検証する」部分を抽出してread-only Functionへ移す場合である。抽出前後で同じ受注データが返っても、**生成Binaryが先にMigration DDLを発行するなら実効果は同じではない**。Read Scope、必要なEntry/Grant、DB Connection/Transaction、実作用、Response/Receiptを比較する。Codeの一部やDiagramが移動しただけではBuild/Provider/Effectの旧資格を引き継がない。

変換後の再検証も一律ではない。Layoutのみなら表示とSource-back navigation、型・意味を変えたら関係するMeaning/Operator、TargetやBuilderを変えたら実ArtifactとConsumer、Execution境界を変えたら実Provider/Effect/Receiptをそれぞれ確認する。ただしSourceや実ProviderのA→B→Aを、旧Attemptの証拠の復活としない。対象と依存の把握が`partial`なら、その範囲でのみ再利用候補を示す。

初期の実装試験は**同じpure Functionを小さく切り出す一例**と、**戻り値が同じでも前段MigrationやProvider Readが異なる負例一例**に絞る。既存[#4673](https://github.com/hat47x/tei-platform/pull/4673)のPX-23〜29を[#4198](https://github.com/hat47x/tei-platform/issues/4198)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ参照し、新しいGraph Compiler、Migration Engine、第二のExpected正本は作らない。

**計画への割当**：生成Binaryの通常起動の安全性は#4657の**I0**として先に修正・実検証し、明示Migration管理は#4234に残す。DSLのSource→実行前拒否と通常Product Providerの検収は#4359/#4495/#2586、再Build・Artifactは#2831/#2600、Graph変換と表示は#4198/#2497を維持する。全体で最優先の**TEI Studio非Plugin Stage1→Stage2 Windows Desktopセルフビルド**は変えず、新しいフローチャート／汎用文法が完成するまでP0を止めない。

**状態**：第41.6・41.7節はmainの実Source、#4657の既存計画、main統合済み#4673を照合した**文書による引継ぎ**である。現行Referenceの暗黙Migration Callはコード上確認したが、今回そのGoコードを修正したり、実Generated Binary／SQLite／PostgreSQL／Windows／E2Eを新たに実行したわけではない。I0のPASS、全SQL read-only、安全なMigration適用、Owner意味受理、正式な製品Entry/Consumerは**未確認／未受理**。

**状態**：本節はmainに統合済みの[#4665](https://github.com/hat47x/tei-platform/pull/4665)/[#4666](https://github.com/hat47x/tei-platform/pull/4666)、協業UX Draft、既存DSL/Buildの実CIを踏まえた**docs-only計画追補**。新規Go/Node/Windows/DB/Runtime/Mock E2E、Graph Compiler、公式Grammarの採用、Owner意味受理、Stage2 Desktopセルフビルド実行は**NOT RUN / NOT ACCEPTED**。運用上の正本は既存`MASTER_PLAN`と各Owner Issueであり、この章は横断参照と最小実装順を示す。

<!-- tei-self-description-projection-qualification-slice-20261114 -->
## 43. 2026-11-14 意味を保つ対応付けを、最初の小さな実装と受入へ収束する

### 43.1 表示の便利さと、意味の保存は別に判断する

前節までに、外部Schemaからの構造表示、原文位置へのジャンプ、業務プロセスの説明・図解と実行の資格を整理した。この構想を実装する際に残る核心は、**一つの構造を別の形へ見せたとき、どの意味が保持され、どの情報が落ちたか**を利用者と開発者が判断できることにある。

[標準構造の意味的対応付け Draft #4667](https://github.com/hat47x/tei-platform/pull/4667)は、Identity／Relation／Collection／Presence／Quantity／Time／Scope／Authorityを、すべての対象に押し付ける新しい型階層ではなく、**必要な操作の前提条件**として比較する方式を提案している。ここでは[#2495](https://github.com/hat47x/tei-platform/issues/2495)の標準構造・Facet、[#2544](https://github.com/hat47x/tei-platform/issues/2544)のLaw、[#2497](https://github.com/hat47x/tei-platform/issues/2497)のProjection、[#2620](https://github.com/hat47x/tei-platform/issues/2620)の意味Roleをそのまま使い、実装に必要な対応だけを確かめる。

次の三つは同じ「一致」ではない。

| 比較するもの | 確認できること | そこから言えないこと |
| --- | --- | --- |
| **原文の一致** | Raw byte、Source位置・版、選択Readerを特定できる | 同じ業務意味である、現在受理済みである |
| **指定した観測についての一致** | 指定したNode/Edge/属性/順序などを二つのViewで同じ対象として追跡できる | 省略した属性・制約を復元できる、すべての編集が可逆である |
| **意味・実行の適合** | Ownerに受理されたMeaningと、対象Operator・Target・実Consumerについて個別に検証できる | ほかのTargetや時点でも自動的に有効である |

「同じDataからTreeもGraphも作れる」という主張は、**各Viewで何を観測できるか**と切り離せない。表現間の変換は、埋め込み・部分射影・集約・近似・意味解釈を区別する。例えばTreeにNode/Edgeの元IDを付けて表示できても、共有Node・複数親・循環や多重Edgeを編集結果から元どおり復元できるとは限らない。画面上の「編集できそうな形」を、Writerが対応できる証拠にしない。

### 43.2 最初の実装は、特定のGraphとSchemaで二段階に分ける

**第一段階：既存のGraph／Tree読取**。同じラベルを持つ二Node、同じSource/Targetを結ぶ二つの有向Edge、Edge固有の属性、別の親からの参照を含む、**一つの小さな固定Graph**を使う。既存Reader/構造・IDで元データを確認し、Tree/Propertyへread-only投影する。各表示に元Node/Edge identityと取得Scopeを結び、表示しきれない辺・属性・共有関係を明示する。Treeで描けたことは「Graphの全情報を保って編集できる」ことの証拠ではない。循環・孤立Nodeはこの同じ固定題材の限定変種で比較する。

**第二段階：固定JSON Schemaの説明**。第40節V0〜V2と[#4667](https://github.com/hat47x/tei-platform/pull/4667)の構造特性を、**明示した一つのDialect**へ限定して使う。`$schema`・`$id`・`$defs`／`$ref`、`oneOf`と`anyOf`の相違、条件付き制約、`default`などの注釈、未知Keywordを構文・制約・表示注釈として区別する。`$dynamicRef`などの評価環境依存機能を既存Readerが扱えない場合は、実装済みと装わず`unsupported`または未評価として扱う。

JSON Schemaは**JSONの値が満たす条件を記述する言語**である。Schemaの`properties`をRecordの全項目が実在すると読み替えたり、`default`を自動保存すべき入力値とみなしたりしない。`oneOf`は指定された候補のうち**一つだけ**が成立する制約で、`anyOf`と同じ「選べる候補一覧」にはできない。`unevaluatedProperties`等の適否が不明なら、構造だけを読んだ状態に留める。

まずHeadlessのSource位置・構造・診断を照合し、その後必要な部分だけをStudioとCLIの実Consumerへ表示する。存在しないSchema Readerを作ったことにして、GUI実装を先に進めない。新Parser/Grammar IR/Renderer Registryの必要性は、既存[#988](https://github.com/hat47x/tei-platform/issues/988)／#1018のReader/Language Pluginで対応できない具体的な差が見つかった場合に限って検討する。

### 43.3 逆編集の適否を、表示結果ではなく変更対象で決める

Studioで一項目の変更を提案する際は、次を別々に扱う。

- **現在の対象**：Qualified Subject、元のSource occurrence／Revision、どのVersion・Language実装で読んだか。
- **投影の条件**：元のNode／Edge／属性／Schema Keywordと表示先の対応、落ちた情報、共有参照、取得範囲。
- **変更の条件**：当該操作で対象が一意か、既存Writerがその変化を表せるか、未保存Bufferや後着AI候補と競合しないか。
- **保存後の確認**：Preview→差分→元Revision確認→既存Writer→独立再Read。意味受理、DB更新、Host Grantや実Target利用は別資格。

初期実装で確認するのは**read-onlyの対象ジャンプと、一意な項目だけの局所Patch候補**まで。GraphをTreeへ射影して多重辺・共有参照が落ちた場合、共有`$ref`の先を複数画面が使う場合、SourceがR0→R1→R0と戻った場合は、自動保存せず対象選択と現在版の再確認に戻る。Designerが「原文に戻れる」と表示しても、未対応のSource Writerがあれば保存操作は`unsupported`のままにする。

これは[協業UX Draft #4605](https://github.com/hat47x/tei-platform/pull/4605)のUX-PIN／UX-DIAG／UX-READへ吸収し、新しい第四のUXフローや承認機構を作るものではない。自然文・Graph・Property・原文のどこから操作しても、同じ対象に戻れることを重視する。

### 43.4 一つの検証票で区別する五つの状態

[#4667](https://github.com/hat47x/tei-platform/pull/4667)のSM-01〜14、[#4605](https://github.com/hat47x/tei-platform/pull/4605)のSX-01〜08と既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)を、**新Fixtureの第二正本を作らず**次の限定試験として結び付ける。

| 証明したい状態 | 固定入力と一因子差 | 独立Expectedで確かめること |
| --- | --- | --- |
| **Read** | 同名Node／並行有向Edge／別親を持つGraph | Readerが二Node・二Edge・各IDと関係属性を区別し、未取得は空と扱わない |
| **Project** | 同じGraphからProperty/Treeへ変換 | 戻れる位置と消失情報を明示し、read-only表示は許容する |
| **Diagnose** | Schemaの`oneOf`／`anyOf`、未知Keyword、未解決`$ref` | 取り込んだ構文・適用可能な制約・未評価を区別し、存在しないSource位置を作らない |
| **Propose** | 一意な単一Keyword対、共有`$ref`先・古いRevision | 前者だけ条件付きPatch候補、後者は曖昧／staleとして自動書込0 |
| **Consume** | 同じSubjectをCLIとStudioへ投影 | 各実Consumerが受領したことを独立に確認。見た目一致だけでMeaning・Grant・Writer・Buildを受理しない |

記録する最小限の情報は`Subject/Source Revision、選択Reader、Projection/Target、Scope、preserved/omitted、独立Expectedの根拠、実Consumer/Attempt`とする。既存EvidenceとScenarioの**適用先を明確にする記録欄**であって、新しいCore構造、Version Registry、万能Projection Engineは不要である。どの項目を実際に観測できたかを示し、未観測欄は`unknown`とする。

### 43.5 最新の進捗と、実装の優先順位

- **設計上の進展**：[構造対応付け #4667](https://github.com/hat47x/tei-platform/pull/4667) HEAD `d5039dd048fb552f4462b6ebc12d1709d22d0e21`はDraft/未mergeで、確認時のGitHub Actionsは**1 success／1 in_progress**。SM-01〜14とS0〜S5は受入計画であって、実試験の合格ではない。[実行モデル追補 #4668](https://github.com/hat47x/tei-platform/pull/4668)はmainへ統合されたdocs-only設計であり、Target移植の実機検証を示さない。
- **近接する設計**：[数理・計画Toolkit #4670](https://github.com/hat47x/tei-platform/pull/4670)は、移動平均→WBS/CPM→Solver/DOEの独立Expectedの順と、Schema→Source位置→限定編集のStudio実証を提案するDraft。これらを**Rendererができたから数値的にも正しい**と扱わない。[Plugin Role/Stage #4671](https://github.com/hat47x/tei-platform/pull/4671)は同一Meaningに対する段階別Contribution/Source往復を整理した新Draftで、確認時**1 success／1 in_progress**。Editorで読めることとRuntime/Stage2へ必要なContributionが提供されたことを分離する。
- **P0は変更しない**：[#4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `9b58533df8764a74c578d478d8c6ee92a382642e`の12/12 Workflow成功は生成・通常DesktopのB0実績に限定する。正式な非Plugin Build Intent→Stage1がStage2を生成→そのStage2がWindows WebView2で実行される検証は[#4583](https://github.com/hat47x/tei-platform/issues/4583)/#2831の最優先。通常製品CLI→選択した実Provider→独立Consumerも[#4495](https://github.com/hat47x/tei-platform/issues/4495)/#2586の並行P0とする。Capability Sourceの検査[#4654](https://github.com/hat47x/tei-platform/pull/4654)/[#4655](https://github.com/hat47x/tei-platform/pull/4655)は各現HEAD**7/8 CI success、Health failure**（Go整形、#4655は設計索引も不足）を修正後に再検収する。
- **P1の最短実装**：#2497/#2514による**一GraphのRead→二View→loss診断**を先に通し、次に#988/#2620/#1124で固定DialectのJSON Schema V0〜V2を試す。逆編集・宣言的View・Grammar自身の自己定義は、必要なSource同一性とWriter可否が実証されてから個別に判断する。

**実装判断の基準**は、同じ表示結果を作れたことではない。**意味を保持する条件を説明でき、失われた情報を隠さず、戻せない編集を停止できること**である。これを一つの小さな試験で確認し、足りない契約だけを既存Ownerが補う。

**状態**：本節は直近の他チャット・Issue・GitHub PR/Actionsの読取りによる**docs-only計画の追補**。SM/SXの新しい実試験、Graph/Schema ReaderやGUIの追加、Go/Windows/Provider/DBの実行、Owner意味受理、Stage2の新セルフビルドは行っていない。正式なMeaning Schema/Grammar IR/Plugin ABIの採用をここで宣言しない。

<!-- tei-self-description-cli-native-self-build-20261114 -->
## 44. 2026-11-14 CLIを起点とする意味あるコード生成とPluginの自己構築

### 44.1 残っていた課題：「TEIで組み立てた」と「TEIから実装を生み出した」は違う

自己記述DSLの到達点は、`*.tei.md`がGoの既存関数へ処理を委ねることだけではない。業務・構造の**意味を持つ図、表、Rule、条件**をTEI側で解釈し、実際の検証・計算・選択処理を生成できる領域を広げる。そのための最初の実証は、完成したStudio GUIを必要としない。通常のTEI CLIを起点とし、必要なら既存CLI/APIを薄く公開するMCPからも同じ操作を扱う。

この判断は[Plugin自己生成の計画 Draft #4675](https://github.com/hat47x/tei-platform/pull/4675)、[CLI-firstの製品完成計画 Draft #4676](https://github.com/hat47x/tei-platform/pull/4676)に具体化された。また、[公開図解の継承 #4677](https://github.com/hat47x/tei-platform/pull/4677)と[PluginのRole/Stage適合 #4671](https://github.com/hat47x/tei-platform/pull/4671)は**mainへ設計文書として統合済み**である。

ここで定義する初期の成果は、**TEI定義が本当に実装ロジックを決定し、その生成物を選択されたPluginが実行し、その結果を独立したConsumerが受け取れること**とする。固定JSONを吐く、未解釈のGoを呼ぶ、Goを二度ビルドする、Stage1と名付けた外部スクリプトを走らせる、といった振る舞いだけでは成立しない。

### 44.2 同じ小さなGraphを、表示・生成・Plugin・セルフビルドで使い通す

第42節の固定Graphを、この検証の入力として再利用する。識別子`n-1`、`n-2`を持つ二Nodeは、表示名をどちらも`item`とする。`e-1`、`e-2`は異なるEdge IDを持ち、初期状態ではどちらも`n-1→n-2`を向く。各Edgeの意味属性と向きを、配置座標とは別に保持する。

**生成する最初の処理**は「指定Nodeから出るEdge IDの列とその件数を求める」ことに絞る。入力のStable IDを参照し、同名の表示ラベルではNodeを同定しない。出辺の順序は、Sourceで明示されない限り業務意味の一部にしない。独立Expectedは出辺の集合・件数を固定する。

| 一因子差 | 期待する実動作 | 合格とはしない近道 |
| --- | --- | --- |
| 初期Graph | `n-1`の出辺は`e-1,e-2`の2本、`n-2`は0本 | 固定値`2`を返すだけ、同名Nodeを併合 |
| `e-2`だけ逆方向へ変更 | `n-1`の出辺は`e-1`の1本、`n-2`は`e-2`の1本 | 既存Go側の表だけ手修正して結果を合わせる |
| `e-2`を削除 | `n-1`の出辺は`e-1`の1本 | 表示から消しただけで生成結果を変更しない |
| 図の座標のみ変更 | Generated Rule/実ロジック・意味結果は不変 | Layout差分をMeaning/Codeの変更と扱う |
| Edge IDを重複させる | 診断の上で採用・生成を拒否 | 最初のEdgeで上書き／後勝ち採用 |

最初の生成内容は、単なるGraph Viewerや定数テーブルではなく、**GraphのID・方向・重複制約を評価するコード**とする。この限定例なら、Source変更と生成された処理の因果関係を追いやすい。`Graphviz`の配置図やMarkdown表が使われても、それ自体を意味正本として自動昇格させず、既存Source ReaderとRole Bindingで解釈対象・位置・版を確定する。現在の`*.tei.md`に正規のLoader/Readerが存在しない場合は`unsupported`と報告し、暫定変換やテスト用Bridgeを正式な読込み成功とは扱わない。

### 44.3 合格を五つに分け、再帰セルフビルドを最後まで追う

| 到達段階 | 検証する実際の境界 | 不合格・未実証となる例 |
| --- | --- | --- |
| **R0 Source解釈** | `*.tei.md`の実byte、図表のOccurrence、明示Role、Required Sourceと選択Language/Parserを実Readerで結ぶ | 説明上のMarkdownを無検証の手書きGoへ委譲 |
| **R1 意味のあるコード生成** | Rule/Graphの意味からEdge判定処理を生成し、変更で生成処理が変わる | コードに意味上の条件が現れないWrapper-only |
| **R2 実Plugin呼出し** | 生成コードを既存Builder/ArtifactSetから実Binaryに組み込み、選択Providerを通常CLIで実呼出し・受領 | Build successだけで実Invokeを省略、選択Provider Bに対し実Aを呼ぶ |
| **R3 再生成と次段の実利用** | Stage1の実TEI Processが同じ定義からStage2 TEI/Pluginを構築し、Stage2自身が生成Pluginを実使用 | 外部Go Buildを二回しただけ、Stage2は古いArtifact |
| **R4 第二用途・Desktopへ展開** | 同じ意味をCLI以外のread-only Inspectorや、最終的なWindows Wails/WebView2でも受領 | Testだけ通し、実Studio/第二Consumerを未起動 |

R0〜R4はこの節での**検収の見通し**であり、[製品計画 #4676](https://github.com/hat47x/tei-platform/pull/4676)のSB-0〜4、[Plugin計画 #4675](https://github.com/hat47x/tei-platform/pull/4675)のR0〜R5、StudioのB0〜B3を改名・統合する正式工程表ではない。実装Ownerは各PRの既存工程を維持する。**最初に実行するのはR0〜R2**で、R3を通らない段階は「生成Pluginの局所的な成立」と明記する。既存BuildIntent・Builder・ArtifactSet・Source/Dependency/Generatorの実装を再利用し、別のBuild Engineを設けない。

生成したGoは原則として再生成可能な成果物であり、手書きによる後付け修理を成功の証拠にしない。拡張点が必要な場合は[#2090](https://github.com/hat47x/tei-platform/issues/2090)のSource保全と契約上の境界へ戻す。

### 44.4 Plugin自己構築の進歩を測る方法

「TEI化率」を単一の見栄えのよい数字にしない。**比較対象のFunction、Rule、条件分岐、Plugin Roleと実装義務の集合を先に固定**し、次の四観点を独立に測る。

| 観点 | 測るもの | 評価上の注意 |
| --- | --- | --- |
| **意味処理の生成範囲** | 固定した実装義務のうち、TEI Sourceから実ロジックを生成したもの／Goへ委譲したもの／手書きGoのみ／未実装を分類 | Goへの委譲ラッパーをTEI生成による実装完了と数えない |
| **Buildの自己制御** | 実Reader、Generator、Builder、Artifact/Member、Stage1→Stage2のどの辺をTEI自身が選択・起動・照合したか | 外部Launcherや二度のGo Buildを再帰成功としない |
| **Plugin自身の再生成** | Pluginの処理・Validator・Generatorのうち、次の版のTEI定義から再生成でき、実選択・呼出しされた範囲 | 実Pluginを呼ばず、成果物のファイル数だけ数えない |
| **定義・保守の簡素化** | 同じIndependent Expectedを満たす前後で、重複したRule/設定、補助Go、手修正箇所、改版に必要な変更箇所と確認負担 | DSL行数だけを減らし、隠れたGoや外部設定へ複雑さを移したら改善としない |

最初の測定では比率の目標値を先に決めず、**対象集合と観測値を提示する**。Graphの向き変更時に手書きGoの修正が残るなら、その残りを改善候補として示す。反対にDSLの宣言が長くても、二つの用途で同一の意味を安全に再利用でき、既存のGo分岐を減らせたなら価値を評価する。成果物byte・生成Go行数・CIのGreen件数は、上記の分子・分母の代用にならない。

### 44.5 上位Pluginから公開された図解を、契約どおりに再利用する

[main統合済み#4677](https://github.com/hat47x/tei-platform/pull/4677)では、依存する上位Pluginから、型付きGraph、公開Diagram、Relation、Guard、Trait/Obligation、検証参照を**契約で許された範囲に限り継承的に活用**する方針が整理された。これはクラス継承ではなく、既存Plugin依存・Contract参照・Projection合成による利用である。

例えば共通Lifecycleを公開するPlugin A、Aを使う業務Plugin B、Bの図を使うUI Plugin Cの三段階で、CがAの非公開情報まで見られるわけではない。A→BとB→Cの双方について、公開範囲と**再公開の許可**を明示的に照合する。依存関係が成立しても、現在のSource閲覧・書戻し・生成・実行・外部AIへの送出が自動で許可されることはない。

最初のread-only比較は、**上位Plugin Aが公開した一Graph、Bがそこへ局所差分を重ねたView、CLIが表示した型付き表**の三つで行う。元Node/Edge/Role/ID/版、公開Scope、失われた情報、追加Overlayの所有者が一致することを確認する。同名Nodeや多重辺をラベルで統合しない。親の必須Guardを子が図上で消しても、実ExecutionのObligationは消えない。親の意味を修正する場合は親OwnerのSource Change Proposalへ返し、子は自身のOverlayだけを変更する。

**受理を分ける**：公開図面の受領、派生Viewの合成、契約に基づく再公開、独立した実Provider呼出し、Host Grant、生成Targetでの利用は別々の結果とする。公開Facetの版が変わった場合も、実際に選択・消費した依存先だけ再評価し、古いViewやAI要約を現在のDisclosure資格として再利用しない。反例は既存[#4677のPX-38〜47](https://github.com/hat47x/tei-platform/pull/4677)を[#951](https://github.com/hat47x/tei-platform/issues/951)/[#2497](https://github.com/hat47x/tei-platform/issues/2497)/[#2516](https://github.com/hat47x/tei-platform/issues/2516)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ紐付け、新しい公開Facet Registryを作らない。

### 44.6 次に着手する実装と、現時点の到達上限

**統合後の状態（2026-11-14）**：この節でDraftと記した[#4541](https://github.com/hat47x/tei-platform/pull/4541)と[#4676](https://github.com/hat47x/tei-platform/pull/4676)は、[#4683](https://github.com/hat47x/tei-platform/pull/4683)経由でmain統合済み。[#4675](https://github.com/hat47x/tei-platform/pull/4675)は取得時点では設計Draft。#4683/#4684の対象PR HEADはそれぞれ14/14 Workflow successだが、CLIでのTEI-native Plugin生成やStage2 Desktop完成の証明ではない。以降の歴史的CI記録を現状判定へ流用しない。

1. **最初の実装PR**：#2621/#4359/#2620が、上記の固定Graphを`*.tei.md`から**正規のReaderで読めるか**を実Sourceで検査する。読めないなら具体的な不足箇所だけをLanguage Plugin #988/#1018へ返し、代替JSON等を正式TEIの成功としない。読める範囲だけをSource/Role/Ruleとして固定する。
2. **次の実装PR**：#4544/#951/#1121/#1251の既存Generator/Builder/Providerで出辺の検証・選択処理を実生成し、通常CLIの実呼出し・独立Expectedへつなぐ。最初はEdge反転、削除、Layout-only、重複IDの正負を一つのFixtureで判別する。
3. **再帰への接続**：#2831/#4583のStage1実ProcessからStage2実Artifactを構築し、同じPluginをStage2でも実使用する。非Plugin Studio BuildとPluginの生成比率は**別のClaim**。CLIによる局所実証を早めても、正式Windows Desktop Stage1→Stage2を置換しない。
4. **第二用途と簡素化の評価**：CLIの結果をread-only Inspector/Studioに持ち込み、Plugin A/Bの公開View合成と局所Overlayを検証する。同一Expectedを保ったまま、重複Rule・手書き分岐・補助Goの変化を実測する。

**取得時のGitHub状態**：#4675 HEAD `5fe713138f7d9a5d31001261dd82346594408ebf`は**docs-only Draft、2/2 Workflow success**。#4676 HEAD `b27c493c2d101c6f8b29ce7aa342b562d99a2459`も**docs-only Draft、2/2 success**。#4671と#4677は**mainへ統合済みの設計文書**であり、生成Plugin/公開Facet継承の実装成立ではない。[#4587](https://github.com/hat47x/tei-platform/pull/4587)のB0 Windows CI 12/12 successもStage2自己構築の証拠ではない。

**全体のP0は変更しない。** Studio DesktopをTEI自身がStage1→Stage2まで構築し、生成されたWindows Wails/WebView2で使用する製品出口と、通常CLIからの実Entry→実Provider→独立Consumerの検収を維持する。一方、CLIで先に試せるGraph/RuleからのPlugin自己生成は、その製品目標を早める**並行する小さな実装**とする。新Host/Parser Registry/Runner/万能Graph Compiler/意味正本は設けない。

**状態**：本節は他チャットの成果と実GitHubのPR・main設計・Actionsを照合した計画更新である。`*.tei.md`の正式Graph Reader、Graph Ruleのコード生成、Plugin実行、Stage1→Stage2 CLI/Windows、Plugin自己生成比率・定義削減の実測、公開Facet合成の実テスト、Owner意味受理は今回**NOT RUN / NOT ACCEPTED**。設計の採用候補と、完成した製品機能を混同しない。

<!-- tei-self-description-docs-generated-graph-20261114 -->
### 44.7 生成Pluginの機能と説明を、同じ定義から辿る

第44.2節の同名二Node・有向多重Edgeを用いる**出辺ID集合／件数の生成Plugin**を、Plugin文書の最初の共通実証にも使う。専用の別Fixtureや新しいPlugin文書正本を増やすのではなく、**一つの業務上の意味から生成した実装と、その使い方を調べる経路**が一致していることを検証する。

[Plugin文書契約 #4679](https://github.com/hat47x/tei-platform/issues/4679)と[既存Plugin設計の第18節](https://github.com/hat47x/tei-platform/blob/main/plan/design/PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)を受入Ownerとする。Plugin Aは固定した公開Graph/Ruleと短い説明を提供し、Plugin BはAの公開Contractに依存して出辺処理を生成する、という二Pluginで始める。

最初に利用者へ示す説明は、Plugin ID・用途、Contract/Version、公開Input/Output、選択Target/必要条件、最短のread-only例、直接依存、制限、マニュアル索引とする。契約から確定できる署名・版・公開モデル・選択Providerは**実ContractとSourceから導出**する。説明文・使用方法・設計意図・故障対応は**Plugin自身が所有するMarkdownマニュアル**を使い、必要なときだけ辿る。説明を複製して別のCapability正本としない。

対象の固定には、`Plugin/Contract ID・解決済みVersion・Dependency Lock・Source occurrence/Revision・Doc ID/Page Ref・公開Scope・Consumer/Attempt`を用いる。これは既存のContract、Source、Projection、Disclosureの参照を照合するための欄であり、新しいDocs Registryや万能Schemaではない。文書が読めることは、Readerが業務DSLを理解したこと、実Pluginが組み込まれたこと、現在のGrantや再公開許可があることを保証しない。

### 44.8 初回試験で「コード・文書・上位参照」のずれを検出する

| 一つだけ変える条件 | 生成処理と文書の期待結果 | 停止・未受理にすること |
| --- | --- | --- |
| 初期Graph／A v1→Bの固定依存 | TEI定義から出辺`e-1,e-2`を評価する実Pluginが選択され、Bの概要からA v1の公開Graph・マニュアルへ辿れる | 固定JSON出力・Go Wrapperのみ、A別版の説明を現行扱い |
| `e-2`だけ逆向き | 生成ロジック／CLI受領が各Nodeの出辺1本へ変わり、利用例・説明の適用版を再照合する | Source変更前の文書・Plugin Artifact・旧Expectedをそのまま採用 |
| 配置・説明文だけ変更 | 表示と文書の版差を記録し、意味上の出辺Rule・実Buildへの不必要な失効を避ける | Layout変更を意味変更と誤認し、無関係な実装を再Build |
| Aの公開範囲を縮める | Bは新しい公開Scopeで参照し直し、必要時はpartial/deniedと表示する | 古い文書CacheやAI要約から非公開Node・件数・RefをCへ再公開 |
| 上位依存を増やす | 直接/推移参照とStable ID・Versionを保持し、複数親、循環、同名文書を診断 | 登録順winner、循環の無限探索、アクセス不能を「依存なし」と確定 |
| 未実装のDocs CLI操作をSkillが提示 | 実`tei commands`/現行Inventoryで使用可能性を再発見する | 架空の`plugin docs`コマンドを実在する例として実行・配布 |

最初の作業順は**同一実CLIバイナリによる現行コマンド/Source Readerの確認→A/Bの公開Facetと一ページのread-only参照→同じGraph定義から出辺ロジックを生成しBの実Callを受領**とする。`*.tei.md`の正規Readerが未実装なら、その範囲は`unsupported`とし、手変換や代替JSONを正式なTEI-native生成合格にしない。

外部Harness向けの[既存Product Skill](https://github.com/hat47x/tei-platform/blob/main/skills/yi-tei-modeling/SKILL.md)は比較Baselineとして変更しない。新版は短い入口に留め、詳細は`references/`とPlugin所有の文書へ遅延参照する。Tool-onlyとSkill＋詳細参照を、同じ実Binary・Task・Workspace/Scopeで比べ、実Tool argv・Reply受領・文書版・誤呼出し・Context費用を別測定する。Skillへ全Plugin資料を常時同梱しない。

**引渡し先**：Documentation Surfaceと依存参照は[#4679](https://github.com/hat47x/tei-platform/issues/4679)、Source/Roleは#2621/#988/#2620、Pluginの選択・再公開は#951/#1016、Graph逆写像は#2497、実生成は[#4544](https://github.com/hat47x/tei-platform/issues/4544)/#1121、CLI実呼出しは#1251、Disclosureは#2516、Skill比較は#2605/#2509、独立Expectedは#1180/#2514。最終製品のStage1→Stage2 Windows Desktopは#4583/#2831を最優先とし、この小実証を新しいHard Gateにしない。

**現時点の受理上限**：mainの#4683/#4684の各14/14 GitHub Workflow成功とReference生成Binaryの通常Migration呼出し修正は実装進捗として記録する。しかし、A/B文書階層の実CLI取得、Graph由来の生成Plugin実Call、短いSkillの改善、Studio文書ナビゲーション、Stage2 Desktopはこの追補による新実証ではない。**本節は設計・受入手順の更新であり、新しいGo/Windows/CLI/AI実行試験やOwnerの正式意味受理を実施したものではない。**

<!-- tei-self-description-executable-contract-20261115 -->

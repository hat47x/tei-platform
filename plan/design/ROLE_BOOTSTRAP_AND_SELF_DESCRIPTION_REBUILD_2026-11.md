# 「読める仕様」から「再構築できる実装」へ、説明・公開・実行の検収

§45以降（2026-11-15）。このファイルは [TEI Everything is Data — 最小Bootstrap・Role解釈循環・利用資格の接続計画](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md) の一部です。状態・読み方はその入口を正とします。節番号は移しても変えていません。

## 45. 2026-11-15 自己記述を「読める仕様」から「再構築できる実装」へ接続する最小契約（計画・実証待ち）

### 45.1 新たに固定する判断：自己記述の五つの到達点は同一ではない

本節は第1〜44節の設計を置き換えず、第44節のGraph→Rule→生成Pluginの実証を、TEI DSL自身の自己記述／自己拡張／自己生成／CLI再入へ接続するための**実装順と合否**を明確にする。Studio Desktop Stage1→Stage2（#2831/#4583）と通常`tei` CLIからの実Provider Read（#2586）のP0は変更しない。新たな汎用Interpreter、Parser Registry、Semantic正本、Build Runner、Host、横断Gateは追加しない。

- **D1 記述可能**：Language/Role/Operator/PluginのRequired Shape、契約版、依存、診断を既存標準データ構造で記せる。記述可能でもParserが採用したことにはならない。
- **D2 解釈可能**：B0の有限Seedと既存Selection/Extension Lockで実Providerを固定し、元SourceとAnchorを保持したTyped Candidateを得られる。自己申告の`trusted`／`pure`から意味受理や権限を作らない。
- **D3 拡張可能**：同じ固定入口で明示したLanguage/Role/Operatorを追加・交換できる。Loader未接続を`Reference Plugin PASS`で代用しない。
- **D4 生成可能**：TEIのRuleから、実際の業務判断／検証分岐を担うGo等の実装を生成し、Pluginとして実呼出しする。Go Wrapperから既存手書きロジックへの委譲だけを生成成果に数えない。
- **D5 再構築可能**：Stage1のTEI生成物がStage2のTEI CLI/Plugin、最後にStudio Desktopを再生成し、独立Consumerが結果を受領する。Go二度BuildやファイルCopyだけではD5を満たさない。

### 45.2 有限Seed B0〜B4を保ち、自己記述の実行範囲を増やす

| 段階 | 既存基盤に残す固定責務 | TEI記述に移せる候補／必須証拠 |
| --- | --- | --- |
| **B0 Seed** | 原Source byte、Workspace manifest、最小Value/Record/Sequence/Ref、有限なReaderとExtension Lockへの入口 | Seedの依存を列挙し、自己記述を読むために自己記述を先に実行するeager閉路を拒否。Seedの縮小は目標でも、ゼロにはしない |
| **B1 Selection** | 現行Plugin resolverとexact ID/version/implementation・推移Pin照合 | Language・Role・OperatorのDescriptorを**データとしてinspect**する。未選択／競合／不一致は利用不可 |
| **B2 Parse/Source** | Reader境界、元の表・DOT・式・DSL Source、byte span/occurrence/fingerprint、未対応時の明示診断 | `*.tei.md`を正式入口へ繋ぐ際はRead→Parse→Source Indexを同じSourceで証明。現行の`TEI_MD_PARSER_UNBOUND`を無断回避しない |
| **B3 Meaning** | 既存Type/Relation/Validation/Role/OperatorとOwner受理、独立Expected | descriptorのRequired Shape・依存・Effect・Trait義務を**既存意味構造へ**写し、Raw/Typed/Accepted/current-qualificationを分離 |
| **B4 Realization** | 既存Lowering/Generator/Build/Host/Consumer境界 | Type/Rule/Graphから生成した実コードをPlugin／CLIへ結合。Toolchain・Generator・出力Artifactと実Consumerの証拠を固定 |

B0を自己記述の例外として秘匿するのではなく、**実装されている最小Kernelとして公開・検査**する。B0がB3の受理規則を自称して循環的に正当化することも、B3のDescriptorがB1のProvider選択を勝手に変更することも認めない。遅延参照（deferred）によるモデル上の循環は、解釈の完了に先立って必要なeager依存の循環と別に扱う。

### 45.3 Descriptorは一つの意味正本ではなく、既存契約の検査可能なViewにする

最初に表示・検査するDescriptorは、**既存標準データ構造から投影するread-only View**とし、新Core Schemaや第二Registryを設けない。少なくとも次を別々に辿れることを要件にする。

1. **定義の所在**：Source path/occurrence、原byte/span、Revision、Canonical ID。表・式・Graphvizの糖衣は保存時に保持し、同一labelのGraph Nodeや並行Edgeを勝手に併合しない。
2. **契約**：Language/Role/OperatorのID＋contract version、Required Shape、input/output型・多重度・粒度、NULL/欠損/未取得/空集合/部分取得、精度・単位・順序、Effect、Trait obligations、診断。未決事項を暗黙の既定値で埋めない。
3. **実装の選択**：実Interpreter/Generatorのimplementation fingerprint、推移依存、Target適合、Selection/Lock。Descriptorの説明文・同名・同versionだけでProviderの同一性を推定しない。
4. **意味の資格**：Raw authoring→Typed candidate→Accepted Meaning→用途別の実行資格・現在のGrant／Disclosure。Roleを読めたことは受理・実行・公開のいずれの許可でもない。
5. **実現と観測**：Source/World/Model/Artifactの版、Build Attempt、生成GoのうちTEIが生成した実判断部分、実Consumer入力・結果・独立Expected・Receipt（Effectを扱う場合のみ）。

`Source同一性`、`意味同値性`、`振る舞い同値性`、`生成物のbyte同一性`、`現在の利用資格`は異なる判定である。環境依存の非決定的なBinary byte一致を自己再構築の唯一の合格条件とせず、Toolchain等を固定できる場合だけbyte比較を追加する。SourceのA→B→Aや同byteの移動でも現在資格は再点検する。

### 45.4 初回の同一Fixtureは既存の「二Node・二Edge」Graphと第二Validationに限定

第44節と`testdata/tei-md-graph/`にある同じGraphを再利用する。同名だが異なるIDの二Node`n-1`/`n-2`、二つの異なるEdge`e-1`/`e-2`を区別し、出辺ID集合と出辺数を判定するRuleをTEI Sourceから生成する。`e-2`の向きだけを反転したとき、**Graph表示ではなく生成された処理の実結果**が変わることを独立Expectedで検証する。正確なfixture IDと値は既存テストSourceを先に読み直して確定する（本節の記号は説明用）。

第二のValidationは型・NULL/欠損・ゼロ・境界値・decimal/単位を持つ別の意味を対象にし、Graph専用のGeneratorが偶然成功しただけで一般化を主張しない。Native SQLを用いる場合はSQL原文の正本性を保つ。別の言語構文で表現した同じ意味の比較では、型・Role・Operator pin・評価結果（NotSatisfiedとerrorの違い）・診断とSource位置まで見る。

**最初の重要な負例**：必須Sourceがmanagedだが未Read、Parser対応外、Role重複、実Provider Pin不一致、eager循環、未決NULL/丸め、Edge ID重複、見た目だけの変更、出辺反転、Source移動/ABA、Formatterの非対象byte変更、生成Goへの単純Delegate、旧Plugin/文書Cacheの再利用、Stage1で生成したものをStage2自身が実消費していない、という各条件。これらは既存#1180/#2514の独立Expectedへ対応付け、第二のFixture正本や自動採用Oracleを増やさない。

### 45.5 実装順・担当と停止線

| 優先 | 差分を最小化した実装 | 主な担当と合格範囲 | 未成立なら停止すること |
| --- | --- | --- | --- |
| **P0-A** | 現行`tei`の実コマンド・現行`.tei`のLoader/Source Indexを一つのAttemptで再確認。`*.tei.md`は正式Readerが無ければunsupportedと記録 | #1018/#988/#2621/#2823。Source Read・Language Selection・アンカーの実入口 | 合成Parser PASSをProduct Markdown Reader成立とみなさない |
| **P0-B** | 既存GraphのTEI SourceからTyped CandidateとRole/Operator exact Pinを得る。Source値・出典・Graph identityが一対一で辿れるか確かめる | #2620/#988/#4359/#2497。Raw→Typedの限定縦断 | Candidateの存在をAccepted Meaning・Writer権限に昇格させない |
| **P1** | 出辺処理をTEI RuleからGo Pluginへ生成し、通常CLIから実Call。反転・重複・不在・非対象変更を同じExpectedで比較 | #1121/#4544/#951/#1251。生成された判断ロジック＋Plugin実Consumer | Wrapper/手書きの既定分岐は自己生成率に算入しない |
| **P2** | PluginのRequired Shape／診断／実現に関する限定部分を`*.tei.md`で記述し、そのPlugin自体のGeneratorをTEI側へ移す | #2620/#988/#951/#1121。実装義務ごとのTEI生成／委譲／手書き／未実装の分類と差分 | Descriptor自己申告だけで実Interpreter再生成を認めない |
| **P3** | Stage1`tei`→Stage2`tei`の再入、その後に正式Studio Desktop Stage1→Stage2→Windows Wails/WebView2実受領を別々に記録 | #2831/#4583/#1824。各Stageの正確なSource/Pin/Toolchain/Artifact/Consumer | CLI再構築成功からDesktop再構築成功を推定しない |

P0-A/BとP1の実行はStudio GUIやMCP Serverの完成を待たない。CLIで先に検証し、MCP/Studioは同じApplication Operation・Source/Meaning/Current資格を別入口から利用する。特定Target/Platformの内部実装（Go AST、Wails等）は利用者DSLの表面文法へ露出させない。

### 45.6 成果の定量比較とOwner判断

実装・Definitionの簡素化は、Plugin数、生成コード行数、Greenテスト数ではなく、**同一の独立Expectedを守るために維持する手書き意味処理、重複契約、Source定義、変更波及、修正・Review費用**で比較する。比較Baselineと測定対象のSource revision・Toolchain・Target・実Consumerを固定し、改善していない項目も示す。

初回の解釈と実装方式は#4359の構文候補比較を使う。専門家の認知順（対象→条件→判定→結果）、少ない記述ノイズ、元Source維持を優先し、Go式ASTは明示した式位置の**内部実装候補**に限る。DSL→Go生成はFrontend候補と対立する文法方式ではなく、型付き意味が成立した後のTarget実現である。`formatVersion`の新番号、完全Grammar、Graph汎用Core型、Role Interpreter全面刷新はこの計画の採用事項に含めない。

**合格の報告形式**は、`(実Source／Read範囲／Reader・Language/Role/Operator Pin／Typed/Accepted Meaning／Generator・Toolchain／Attempt／実Artifact／実Consumer／独立Expected・Actual／未成立Claim)`の一行を最小単位とする。試験が未実行なら`NOT RUN`、能力が未接続なら`UNSUPPORTED`、現在資格が足りなければ`UNQUALIFIED`と記す。

**状態（2026-11-15）**：本節はGitHub既存Issue・設計資料と他領域の判断を結んだ**計画追補のみ**。新Parser/Role Interpreter、正式`*.tei.md` Reader、Rule由来Plugin実生成、TEI→TEI再入、Studio Desktop Stage2、独立Expected実行、Owner意味受理はこの追補で**NOT RUN / NOT PROVEN**。`#1119`の既存GateとDesktop P0を変更しない。


<!-- tei-self-description-generated-decision-readset-20261115 -->
### 45.7 他レーンの成熟した成果を「一つの実証」に収束する

11月15日時点でmainに統合された[BRMS決定表統合設計](BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md)を踏まえ、第45.4節のGraph/Validationに加える第三の大型モデルを先に作らず、**一つのRuleのSource→型付き意味→実生成Go→実Consumer→独立Expected**を横断の基準とする。BRMSは判断の競合・部分観測を、#4544は生成器の実装由来とConformanceを、#4583は非Plugin Studioの実Build工程を、それぞれ所有する。自己記述レーンはこれらの証拠を同一Subject/Revisionで参照し、各Ownerの仕様を複製しない。

第一の製品差分として、現在実在するCLIのSource/Selection/診断入口を棚卸しし、正式に選ばれたLanguage/Role/OperatorとそのSource occurrenceを**読取り専用で辿れるか**を確認する。新しい`tei self-description`コマンドや万能Descriptor Readerを先に増設しない。`*.tei.md`は現行Product Readerの未接続区間を`unsupported`とし、限定Referenceの事前変換を正式採用の証拠に数えない。文法の評価は「専門家が対象→条件→判定→結果の順で読める」「Go宣言を露出しない」「Sourceの糖衣を保存できる」を優先し、Frontendの構文候補とBackendのGo生成方式を混同しない（#4359/#988/#2621）。

**最小の実証票（独立Expectedは#1180/#2514の既存正本へ接続）**：

| ID | 一つの実測・変更 | 合格するClaimと停止条件 |
| --- | --- | --- |
| **SDX-24** | 同一Source occurrenceを実Reader→Parser→Source Index→Typed Candidateで追う | 同一ID・Type・Role/Operator exact Pin・元Source位置を保持。未読込・未対応・競合を「存在しない」「空集合」と断定しない |
| **SDX-25** | 二表層（DSL／表・Graph）から同じ型付きRuleを読む | 意味同値性を型・粒度・NULL・順序・Effectまで比較。表の行順やGraph labelから隠れた優先順位・Node identityを作らない |
| **SDX-26** | Ruleの一条件／Edgeの方向だけ変更 | 実生成コードの**判断部分**とCLIから実呼出しした結果が独立Expectedに従い変化。固定JSON、Go delegate、表示だけの更新は不合格 |
| **SDX-27** | Unique判定でcompleteな二行の競合／partialな一行一致・零件を比較 | 確定した二行の競合は検出可能。一行だけ・零件は取得完全性の証拠なしにUnique／不存在と確定しない。No-match／Unavailable／NotSatisfied／Errorを潰さない |
| **SDX-28** | Descriptor／Generator／Toolchain／Source pathのうち一因子だけ変更 | Model意味が不変でもBuild資格・Artifact／Readerの現在資格を独立再判定。A→B→Aや実選択B・実呼出しAを旧PASSで通さない |
| **SDX-29** | Editorの表示からSourceの一箇所だけ変更し、保存後に別Readerで再読込 | Source occurrence/Revision/Role option spanの一意性がなければzero-write。Draft保存／Preview／Meaning受理／Target実装採用を段階別に記録 |
| **SDX-30** | Plugin Aの公開契約・文書をPlugin Bから参照 | 実選択版／Source／開示範囲／実Consumerを固定。古い文書やAIの説明だけで現在のCapability/実行権限を主張しない |
| **SDX-31** | Stage1生成CLIとStage2 CLI、さらにStage2 Studio Windows EXEを別々に実利用 | 同一Attemptの実Builder/argv/input/ArtifactとConsumerを照合。Stage1が起動していない外部Build・未宣言Node/esbuild・Plugin偽装によるDesktop Buildは不合格 |

SDX-24〜31は**既存の独立Expectedに対応付ける候補名**であり、新Runner、新Scenario正本、全件一括Hard Gateを作らない。初回の最短縦断ではSDX-24/26を優先し、同じSource/PinのままSDX-27のBRMS反証・SDX-28の生成器反証を追加する。#4544にある`line-amount`と#2016のGenerator Referenceは第二Validationの再利用候補であり、契約・精度・丸めの整合を確認してから使う。

### 45.8 自己記述率ではなく、実装責務と保守負担の移動を検収する

PluginのDescriptorがTEIで書けても、実際のValidator/Generator処理が手書きのままなら「実装まで自己生成」とはしない。機能ごとに、**(a) TEIのRuleから生成される判断、(b) 標準Operatorの実利用、(c) 外部Go等への委譲、(d) 保守する手書き実装、(e) 未実装**を別々に集計する。ビルドを二回実行した件数や生成Goの行数だけを自己生成の進捗率にしない。

一つの意味変更に対して、編集したTEI定義、修正した手書き意味分岐、重複する契約、再生成とレビューの手間、予期しないSource差分、独立Expected合否を変更前後で比べる。先にTEI生成可能となった範囲が小さくても、**同じ意味を保って手書き判断の保守を減らせたか**を改善の根拠とする。逆にTEI定義が増え、説明用のGoラッパーと別正本の実装も増えたなら改善とは呼ばない。

標準Prelude（`std.*`）については、現在Go内にある固定Primitiveの自己記述とSource-backed定義への移行を**B0のSeed最小化候補**として継続検証する。Preludeを同名の`.tei`へコピーするだけではSource・Meaning・fingerprint・Reader資格は保存されない。移行は#2620と既存Source/Format VersionのOwnerが有限Seed→候補Standard Source→独立意味比較→Owner切替の順で進め、初回Graph/Rule生成やStudio Desktop P0の前提条件にはしない。

**採用と実行の境界**：本第45.7〜45.8節は成熟した他レーンの契約を第45節の実装順へ接続する計画更新のみ。SDX-24〜31、新`*.tei.md` Product Reader、新Go/Plugin実生成・実呼出し、Studio Stage2、Source安全書戻し、Owner意味受理の新実証は**NOT RUN**。既存mainの限定Referenceや別HEADで成立したWindows CIを同一Attemptの製品PASSへ合算しない。


<!-- tei-self-description-product-s0a-observed-binary-20261115 -->
### 45.9 次の製品差分を「Sourceを実際に選んで読めた」ことへ絞る（2026-11-15）

**この節の新しい実装判断は一つだけ**。§45のD1〜D5を同時に実装せず、初回の製品Go変更は[製品完成計画のS0-A](../workstreams/PRODUCT_COMPLETION_PLAN.md)に合わせ、**明示的に選択・版固定された一つの`*.tei.md` Sourceを、製品Workspaceの同じLoadで読んで出典付き候補まで到達できるか**に限る。これを自己記述DSLの「最初の製品入口」とし、実生成・実Plugin呼出し・Owner意味受理を同一PRの成功条件にしない。

現行mainの静的な実装境界は次のとおり（作業開始時に再取得すること）。
- `internal/workspace/loader.go`は`scanManagedFiles`直後に`rejectUnboundTEIMarkdownSources`を実行し、`*.tei.md`があると`TEI_MD_PARSER_UNBOUND`で停止する。Rootに存在することと、Domain Loaderがそのbyteを実解釈したことは別。
- `ManagedFile.ReadByLoader`は**Load中にDomain Loaderが元byteを消費した**という観測であって、構文受理・意味受理・必要Source閉包の保証ではない。`Result.sourceSnapshot`と`sourceManagedExtra`は区別され、管理対象のbyte保持だけを「解析済みSource」に読み替えない。
- `internal/sourceindex/model.go`の`NewArtifact`は物理拡張子から`Format`を決めるので、`*.tei.md`は`md`となる。`RoleDefinition/RoleAuthoring/RoleImplementation/RoleDerived`は**Source上の出典役割**であって、意味Role/Operator契約ではない。Format値やIndex Artifactの追加でLanguage選択を省略しない。
- main統合済みの限定Reference #4729/#4742/#4751/#4758は、Graph/Rule候補、元byte位置、実Go条件分岐、候補指紋を扱うが、製品`Workspace.Load`でのParser選抜・正式Source IndexへのSemantic Reference登録・Accepted Meaningを実証したものではない。

初回PRの最小変更案は、**既存Language Plugin選択境界（#988/#1018）を通り、Manifest/Root/suffix/Language ID・契約Version・実装Pinが一致する一ファイルだけを対象に、既存ReaderとSource Indexへつなぐ**こと。現行のProduct Resolverでその選択ができない間は、そこで`unsupported`／`TEI_MD_PARSER_UNBOUND`として停止する。例示用Reference ReaderをHostに直結して「製品Parser選択済み」と偽装しない。選択したReader自身にもCanonical MeaningやHost Grantを発行させない。

このPRが成立したと判定するために必要なのは次の組合せであり、個別の局所PASSの加算ではない。

| 観測点 | 同一試行で確かめること | 不足時の扱い |
| --- | --- | --- |
| **選択** | Managed Root/実Manifest＋明示Language/Provider契約VersionとImplementation exact Pin。旧`*.tei`は従来のReaderのまま | 未指定・版不一致・曖昧な選択は**拒否**。登録順winnerは不可 |
| **読取** | 管理対象一件の実byteを、既存Root containmentとReader境界に従い一度確定。解析用・出典用・検証用に同じLoad時byteを使用 | 後から別ファイルを再読して成功した形にはしない。未Readは`absent`ではない |
| **候補** | GraphのNode/Edge/Rule ID、独立した多重Edge、条件セルのbyte spanを保ち、診断を元Sourceの位置に戻す | 引用/Fence中の例、同Label別Node、欠落/重複ID、BOM/CRLFを勝手に正規化しない |
| **索引** | 選択した元byteから既存Source Index Artifact/Rangeを構築し、変更後に旧Source Indexが失効する。Subject Referenceが未成立なら未成立と表示 | `Format=md`や`Role=definition`を業務Role受理に換算しない |
| **公開結果** | Typed Candidate、Source Index、Load状態、診断を用途別に区別し、すべて成立しない限り完全なWorldとして公開しない | 未対応・矛盾時にはfail-closed。Draft保存と意味受理を混ぜない |

ここでは新しい全Markdown Grammarや新`formatVersion`、Graph専用のSemantic Core型、第二Parser Registryを採用しない。最初の実Go PRが`Reader選択→Load時byte→候補と出典`に達することが目標であり、正式Grammarの採否は#2621/#988/#4359の判断に従う。

### 45.10 「候補指紋の自己申告」から「外部の実消費証拠」への段階差

前節で生まれた候補を生成・自己構築へつなぐ場合、**Sourceの同一性、候補構造の同一性、実生成Goの同一性、実Artifactの同一性、実Consumerでの振る舞い**は混同できない。

| 既存の証拠 | 識別する対象 | それだけでは証明できないこと |
| --- | --- | --- |
| 元Source SHA／Source Index Fingerprint | 元のMarkdown、注釈、配置、CRLF等を含むbyte | 解釈候補・意味の成立 |
| `CandidateShapeFingerprint` | 固定ReferenceにおけるNode ID・Edge IDと向き・Rule IDと条件（表示名やSource spanは除外） | 業務Meaning、Selected Language/Provider、現在のSource Index |
| 実生成Go byte／digest | 当該Generator出力の実Source | BuilderがそのSourceを使ってBuildしたこと |
| 実Binary digestとBuilder／Toolchain／入力 | 特定Attemptで観測したArtifactと実際のBuild経路 | 指紋の自己申告と実行ロジックの一致、別ConsumerがそのBinaryを使ったこと |
| 実Consumerのimage/argv・入力・実結果 | 実行された対象とその観測出力 | Ownerの業務意味受理、権限・Effect成功、将来の利用資格 |

特にmain #4761の`fingerprint_observation_test.go`は、生成Goの`e.from == nodeID`を`e.to == nodeID`に**生成後差し替えても**、埋め込まれた`-candidate-shape`の自己申告は一致し、実Binary digestと実Node結果は変化することを確認する負例である。#4759は、説明／LayoutのみのSource変更でも旧Source Indexを再利用できないことを固定している。これらの局所Reference反例を、製品の万能Attestation機構・新資格発行APIへ拡大しない。

**したがって、生成器自己記述の最初の受入は「生成器のDescriptorが同じ文字列を返した」ではなく、同一Subject／Source Revision／選択Language・Role・Operator／Generator・Toolchain／Build Attemptに対し、実Builderが消費したSource memberと、実Consumerが呼び出したArtifact／結果を既存Build・Source・Evidence境界で突合すること**とする。実際のBuilder入力閉包が不明な工程は`unknown`、不一致は`fail`とし、正しい結果を一度返しただけで`qualified`へ上げない。

### 45.11 既存の製品計画・検証Ownerへ渡す最短の作業順

新たな親Issue、第二Expected、拡張用の万能Hostを追加する代わりに、同一Graph/Rule Fixtureで既存の担当を順に満たす。

1. **S0-P（成立済みReference）→ S0-A（次の製品コードPR）**：#4751のPinned Root予備検証、#4742のSource Indexと#4729のRule候補を実Sourceのまま使い、#1018/#2621/#988で明示選択→Load時byte→候補＋原Source診断を実証。未選択`*.tei.md`の拒否、旧`*.tei`維持、引用/Fence、Root外、重複ID、Load後の一因子変更を負例にする。
2. **S1（意味解釈・生成）**：選択済み候補を、Ownerが受理した標準Data/Relation/Role/Operator契約の**表現可能な部分**だけLoweringし、#4544/#1121のGenerator選抜と独立Expectedへ接続する。Graph表示同値・Source同値だけでMeaning同値としない。正式意味受理が無ければ`candidate`に留める。
3. **S2（実生成・実呼出し）**：Rule条件一件とEdge反転の結果を実生成Goから得て、選択Generator／実Source／実Artifact／実Plugin・CLI Consumerを一つのAttemptで照合。main #4761の改変Mutantを見逃す自己申告チェックだけでは不合格とする（#1251/#2595/#2514）。
4. **S3（自己再構築）**：TEIで生成した判断の担当範囲を定量比較したうえでCLI Stage1→Stage2、正式Desktop Stage1→Stage2→Windows WebView2へ進む。Desktopは`plugin`の偽装Subjectに押し込まず、#4583/#2831の非Plugin Build／実Consumerの独立受入に従う。

合格記録は既存の`Source/Model/Artifact Revision`、Selection/Implementation Pin、Observed Read、Builder・Consumer Attemptと独立Expectedを**用途ごとに**参照する。`Required`の空宣言は全入力を読んだ証拠ではなく、`Observed`一回分も将来の否定依存・未読込Requiredを免除しない（#2582/#2600）。外部Source/Providerの失効やSource A→B→A後の旧Receiptを現在の実行許可に復活させない。

**今回の成果の上限**：ここで確認したGo Sourceおよびmain統合済みReferenceの契約に基づく**製品Go実装の引継ぎ条件**である。今回新たな`Workspace.Load`の選択Parser実装、`*.tei.md`正式Reader、Runtime/Go/Windows一体試験、実Plugin、Owner Meaning Acceptance、Studio Stage2合格を得たわけではない。全体P0である**Studio Desktop Stage1→Stage2**と並行P0の**通常`tei` CLI→実Provider Read→独立Consumer**を変更しない。


<!-- tei-self-description-cross-domain-admission-20261115 -->
## 46. 2026-11-15 自己記述の製品入口をGraphとWindowで比較し、共通契約だけを固定する（実装引継ぎ）

### 46.1 今回の差分：構文の共通化と意味の共通化を混同しない

第45節までで、自己記述は有限Bootstrap／Language・Role・Operatorの選抜／Sourceを保つ候補生成／独立Meaning受理／実生成・Consumer受領へ分けた。ここでは新しいメタモデルを増やさず、**同じReader選択と出典保存の仕組みを、異なる二つの記述様式で使えるか**を、次の製品実装の比較条件へする。

- **Graph/Rule**：`testdata/tei-md-graph/`の固定6例。明示Rule条件で出辺IDを求める限定Referenceは、条件分岐付きGo生成・Source Index対照・候補構造指紋・自己申告指紋への反証までmainにある（#4729/#4742/#4758/#4759/#4761）。正式製品`Workspace.Load`に接続されたMeaningではない。
- **Window**：`testdata/tei-md-window/`の固定5例。main #4776で基準とFrame変更の2例を検証し、その後mainへ入った#4792では、重複観測ID・古い派生表示・未選択Draftの負例を含む5例すべてについて、Manifest/Pinned SourceとSource IndexのS0-Pを検証した。Windowの型付きSQL生成やC0実SQLite試験があっても、正式Markdown ReaderやGraphと同じMeaningを取得した証拠ではない。
- **共通境界**：Manifest／Source Rootの管理範囲、実読取byte、Language ID・contract version・implementation pin、元byteのspanと出典、診断とSource Index、必要なSource closureは共通化する。Graphの多重Edge、WindowのFrame・NULL・時系列順序はそれぞれの意味契約へ残す。`sourceindex.Role`を業務Meaning Roleと取り違えない。

「二つの例で同じReaderが成功した」ことを、一つの巨大なGrammarや万能Semantic Interpreterの採用理由にはしない。意味の解釈はRole／Operator／Trait実装義務へ委譲し、形式が違ってもSourceの選抜・観測・資格分離の規則だけを共有する。


### 46.2 内蔵Ruleの製品Readerを基線に、Graphと外部Languageへ広げる

2026-11-15のmainには、内蔵`tei.rule-authoring/v0`が既にある。Manifestの`languages:`で明示選択し、`Workspace.Load`が`*.tei.md`の`tei`定義領域を、既存`semantic.Validation`と元Source位置へ変換する。旧`rejectUnboundTEIMarkdownSources`は削除され、`resolveAuthoringLanguages`→`admitTEIMarkdownSources`→`loadAuthoringSources`が現在の実経路である。**「Markdownの製品Readerは全面的に未実装」とする旧記述は、この内蔵Rule一件について訂正する。**

ただしこれは、製品がすべてのLanguage Pluginを受理したことではない。Manifestが指定するのはLanguage IDと契約版であり、実装は当該バイナリに組み込まれた`tei.builtin.rule-authoring-markdown`に限る。E1 Referenceの`ParseSelected`が要求するContract／Implementation Fingerprintを、製品が外部Plugin Lockから選んだ実績はない。選択の具体性を同じ「A0」の一語でまとめず、**内蔵版選択済み／外部実装Pin未接続**と分ける。

Graphの6つの固定原文は、Node/Edge/RuleのMarkdown表から意味候補を取る別のLanguage契約である。`tei` FenceのRule Readerを選んだだけでGraphの表が定義として受理されるわけではない。Windowの5例もSource追跡までは製品Goで検査されているが、正式Window Readerではない。次の一件は、既存のRule成功例を保ちつつ、**Graph原文を正しいLanguageで明示選択→同一Load時の原byte→Node/Edgeのidentity・向き・多重性とRule→出典付き候補**へ接続する。外部Language Pluginの選抜は#988/#1018の別Ownerで、既存Plugin Resolver／Lockへつなぐまで`unsupported`として扱う。

内蔵Ruleの製品Source→型付き`semantic.Validation`が通ったことを、OwnerによるMeaning受理や生成Goの実Build・Pluginの実Callへ昇格させない。反対に、既にできた内蔵読取をもう一度汎用Parserとして作り直す必要もない。WindowはGraphの追加Hard Gateにせず第二圧力試験とする。

### 46.3 一因子変更で、構文／意味／実装／利用資格の別々の結果を観測する

次表は新しいFixture正本ではなく、既存Graph6例・Window5例と既存#1180/#2514の独立Expectedに対応させる**引継ぎ比較票**である。Readerが例示的に「読める」ことと、その業務上の意味が「正しい」ことを独立に検査する。

| 変える条件 | Graph側の観測 | Window側の観測 | 共通の停止条件 |
| --- | --- | --- | --- |
| 表示・説明だけ変更 | 元Source fingerprintは変わるが、固定Referenceの候補構造指紋と生成Goは不変となる例を対照 | Layout-onlyでも元byteは別として扱う。意味の同値は別に判定 | 旧Source Indexを流用しない。意味差が無いことから新Readの省略を推定しない |
| 意味条件だけ変更 | Edge逆向き、Ruleの`from/to`切替を別々に試す | `ROWS BETWEEN 2 PRECEDING`→`1 PRECEDING`などFrameのみ変更 | Source値の差→選択Reader→意味契約→生成結果の各段階を混同しない |
| 不適格・競合する原文 | 重複Node/Edge ID、曖昧Rule、引用・Fenceの例示 | 観測ID重複、古い派生表示、NULLと未取得の区別 | **不適格でもSourceは選択・追跡可能**だが、Meaning受理や正しいQuery/実行へ昇格させない |
| 未選択の同拡張子Draft | Manifestの管理外`drafts/*.tei.md` | 同名だが別byteの`drafts/window.tei.md` | 同名・近接・表の形から優先Sourceを推測しない。公開範囲とRootを保つ |
| 解釈・生成器の変更 | 生成Goの`e.from`条件だけ改変し、自己申告指紋を維持するmain #4761の反例 | 将来のWindow Operator／SQL方言・Null/Frame解釈の版変更を別契約で検証 | 候補指紋の一致だけで実Builder入力・実Artifact・実結果・現在Grantを認定しない |

Windowの5例へのS0-P拡張はmainの実Goテストで確認できるが、`Workspace.Load`の未束縛拒否は維持されている。Source追跡の成立と、正式Frontend/Meaningの成立は別に判定する。既存Graphの意味処理とWindowのSQL実現が同一だという主張は行わない。

### 46.4 自己記述から導出するのは説明・診断・テスト候補であり、正解と権限ではない

意味Role/OperatorのRequired Shapeや実装義務が標準データとして読めるなら、Studio/SHO/AI向けに**「対象は何か→どの条件が必要か→何を判定するか→結果・未決事項は何か」**という説明を、同じSource・意味IDに基づいて生成できる。説明を別の業務意味正本として保存しない。説明文・Markdown見出し・AIの要約をそのままExecutable Ruleに変換しない。

同様に、型・NULL・多重度・粒度・時点・Effect・Trait履行条件から検査候補や不足条件を提示しても、**独立Expectedの正解値やOwner意味受理を自動生成したことにはならない**。実装が未選択・未使用ならTraitを充足と扱わず、データがpartialなら不存在や唯一性を確定しない。これをGraphとWindowの両例で示し、Read-only Inspector→局所編集→正式受理→実Target/Consumerを別資格のまま維持する。

### 46.5 次の担当・実装差分・受入順

| 順序 | 次に作る実際の差分 | 担当／合格を認める対象 |
| --- | --- | --- |
| **A** | 一つのGraph/Rule文書について、既存選抜経路から`Workspace.Load`の実Readerへ結び、Source byte/span・Source Indexを一致させる最小製品Go実装と正負テスト | #1018/#988/#2621。**Product S0-Aのみ**。既存`TEI_MD_PARSER_UNBOUND`負例を「未選択は拒否／正しく選択した一件のみ候補」として更新 |
| **B** | Window5例のS0-PとGraph S0-Aを、同じ共通Source契約の観点で対照する | #4660/#4792と#2620。Graphの完成を待たせない。必要なFrontend・Operatorは別選抜 |
| **C** | 同一Graph Ruleを受理済みMeaning→Generator→実Builder/実Consumerへ渡し、`#4761`型の自己報告だけでは検出できない改変を外部証拠で見抜く | #4544/#1121/#2595/#1251。実Goの判断とConsumer実結果、独立Expectedを確認。Referenceの生成成功を製品成功にしない |
| **D** | Plugin自身のGenerator/判断処理のTEI生成領域と、手書きGo・委譲・標準Operatorを分けて再測定する | #2620/#951/#2831。実装義務と保守負担が移ったかを測り、CLI再入から正式Desktop Stage1→Stage2は別検収 |

変更を記録するときは、`Source occurrence／実Read byte／選択Language・Role・Operatorと推移Pin／型付きMeaning候補・Accepted Meaning／実Generator・Build入力・Toolchain／Artifact／実Consumer／Independent Expected`のうち、**そのAttemptが実際に取得・検証できた欄だけ**を資格付きで提示する。空欄を`passed`で埋めない。新しいReceipt Store、Parser Registry、Meta Interpreter、Run Hostは作らず、既存EvidenceとOwnerへ接続する。

**資格・優先順位**：本第46節はmainと別PRの実装範囲を照合した**設計／実装引継ぎの追補**であり、この変更による製品S0-Aの実Reader接続、Windowの正式Meaning、実Target/実DB、Stage2 Studio、OwnerのMeaning受理は**NOT RUN／NOT PROVEN**。既存P0のStudio Desktop Stage1→Stage2と、並行P0の通常`tei` CLI→実Provider Read→独立Consumerは変更しない。


<!-- tei-self-description-disclosure-and-consumption-20261115 -->
## 47. 2026-11-15 自己記述を「説明できる」「公開できる」「実行できる」に分けて検収する

### 47.1 自己記述の読取成功は、公開・編集・利用の許可ではない

第45〜46節はGraph/RuleとWindowでSourceの選択・出典・意味候補を検査する手順を固定した。今回新たに一つの受入境界を足す。**同じSubjectの自己記述から導いた説明が正しくても、その説明を現在の利用者に公開できるか、編集できるか、実際のPluginや業務Functionを呼び出せるかは別の判断**である。

mainにある`reference/plugin-doc-reference/shape_source_separation_test.go`（#4804）では、Graph/Ruleの元Source・候補構造・生成Goと、Pluginの公開Manual Sourceを別々に照合する。しかしPDC-0の合成Fixtureは`proposal-only`／`candidate-unbound`であり、製品の一Plugin・一文書取得、Current Audience/Disclosure、Host Grantは未実証（#4714）。したがって、Manualが存在することや`plugin-inventory`でPluginがresolvedになったことを、現在公開可能／呼出し可能の証拠にしない。

Studio E-READ（#4806/#4809）では`InspectSubject.authorityLimits`のような参照上の制限をWorkbenchへ渡す方向が進むが、**UIソースのテスト、配信JSの正規Build、Wailsへの埋込byte、実Windows WebView2の受領を別々に検収**する。参照制限が表示された場合も、それはAuthorityを新たに与える操作ではない。過去のInspect ReplyをWorkspace/選択/Source Revision変更後へ持ち越さない。

### 47.2 一つのSubjectに対する三つの回答を、既存の根拠から組み立てる

Studio／CLI／SHO／AIに提示する説明は、用途ごとの質問に必要な根拠だけを既存のInspector・Source Index・Plugin Inventory・Build Evidenceから読み取る。新しい`self-description status`や中央Registryを正本として追加しない。

| 質問 | 参照する既存の根拠 | 言ってはいけないこと |
| --- | --- | --- |
| **何が定義されているか** | 実LoadのSource occurrence、元byte/span、Language・Role/Operatorの契約とexact Implementation Pin、読取範囲 | 未読込・非開示を「存在しない」、表層一致を「意味同値」とする |
| **今、何を説明・公開できるか** | 当該Audienceに許された説明Source/版、Plugin/Manual Source Revision、Current Disclosure、Inspectorの現在ReplyとauthorityLimits | 内部で読めたSourceを外部AIや一般利用者へ無条件に開示する。`read-only`を編集許可に換算する |
| **今、何を実行・再利用できるか** | Accepted Meaning、選択済みProvider/Generatorと実BuildのSource member・Toolchain、Artifact、実Consumer/Current Grant | 候補指紋・Manual・過去のGreen CIから、現在の実呼出し・Effect成功を保証する |

業務担当者が自然に読める説明は、原則「対象→条件→判断→結果／判断不能」の認知順で表示する。Sourceから生成した説明の出典を辿れるようにし、説明だけを変更して意味Sourceを暗黙に書き換えない。安全な変更が必要なら**Preview→Resolve→Admit→Commit→別Readerによる再Read**を使い、変更対象の元Source位置が一意でないときはzero-writeで停止する（#2497/#1124/#2621）。

### 47.3 実装に追加するのは新しい機構でなく、一因子変更の照合

第45節のSDX-24〜31と独立Expected #1180/#2514へ、次の変化を**同一Subject、同一試行の根拠**として結び付ける。個別の新Scenario正本を作らない。

| 一つだけ変える条件 | 保持すべき判定 |
| --- | --- |
| Graphの説明・配置だけ変更 | Raw SourceとSource Indexは失効／再取得。固定Referenceの候補構造と生成Goは不変となり得る。全Artifactの無差別再Buildも、旧Source Indexの無条件再利用も認めない |
| Graph Rule/Edge方向だけ変更、Manualは旧版のまま | 生成する判断と結果の差を独立Expectedで検査する。古いManualが新しい判断を説明できるとは断定せず、文書の依存とDisclosureを再評価 |
| 公開Manualだけ更新、Graph Ruleは不変 | Manualの元byte/Revisionと現在の公開範囲は再確認する。GeneratorがManualを読まないなら生成Goが変化するとは仮定しない |
| 同名の選択Sourceを管理外Draftへ差替え、またはSource A→B→A | Manifest/Root・実Read byte・Selectionを再照合。古い候補、Index、公開Reply、Build/Grantの資格を名前やハッシュの一致だけで復活させない |
| 古いInspect Reply、欠落したauthorityLimits、公開先のAudience変更 | 表示は拒否または現在の適格なReplyだけを表示。非公開Subjectの存在・件数・Source pathを制限文から漏らさない |
| 生成Binaryが候補指紋を正しく自己申告するが、判断Goを改変 | #4761の反例どおり、実Builderの消費SourceとArtifact digest、実Consumerの振る舞いを外部から対照。自己報告値だけで資格を与えない |

### 47.4 実装計画への引継ぎと停止線

**P0-S（製品Reader）は引き続き最初の一件**。#1018/#988/#2621が明示選択したGraph/Ruleを製品`Workspace.Load`で同じ原byteから解釈し、出典付き候補を既存Source Indexへ結び付ける。main #4792のWindow5例は、これを待たせない第二の検査材料とする。

**PDC-1（製品Plugin公開文書の一件Read）は別の最小実装**。#4714/#4701のOwnerが、選択済みPlugin版と実取得した公開Manualの元Source/Disclosureを、製品のRead-only入口と利用側へつなぐ。#4804の合成Fixture回帰を入口の成功へ読み替えず、Pluginの実Call/Grantはさらに別資格とする。

**E-READ（Studio参照制限）の製品検収も独立**。#4806/#4809/#2831/#4583の既存経路で、現在のInspector Replyと拒否条件→正規UI Build→実埋込byte→Windows WebView2を段階別に確認する。公開説明や編集提案の成功をStudio Stage1→Stage2セルフビルドの成功へ昇格させない。

S0-A、PDC-1、E-READは**同一Subject/Revision/Scopeを安全に説明できるための異なる入口**であり、相互の先行Hard Gateではない。全体製品P0のStudio Stage1→Stage2、並行P0の通常`tei` CLI→実Provider Read→独立Consumer、Rule→Go実生成Pluginの検証を妨げない。今回は新しいProduct Reader／実Doc取得／正式Studio実表示／実Plugin・Owner意味受理／Windows Stage2を追加実装したものではなく、**設計の受入とOwner引継ぎのみ**である。


<!-- tei-self-description-product-selection-gap-20261115 -->

### 47.5 A0〜A3の現状を内蔵RuleとGraph／外部Languageで分ける

`46.2の当初の停止条件は、現在のmainでは**内蔵Rule一件に限って部分的に解消済み**である。現行`Workspace.Load`の入口を次の実装の基線に使い、外部Language用の第二Registryや、選択なしのParser fallbackを作らない。

| 接続点 | 内蔵Ruleで存在する製品経路 | 次の差分と、そこで守る停止条件 |
| --- | --- | --- |
| **A0 選択** | Manifest`languages: tei.rule-authoring/v0`→組込実装`tei.builtin.rule-authoring-markdown`をID・版で選ぶ | Graphの明示契約と、外部LanguageのContract／実Implementation Fingerprint・既存Plugin Lockは別に結ぶ。ID／版だけを外部実装の完全Pinと偽らない |
| **A1 実Reader** | 管理Rootの`*.tei.md`を実`Workspace.Load`で同一Load時byteから読み、`tei` FenceのRuleを抽出する | Graphの表／Ruleを独立Domain Readerで解釈。選択した表層が違えば`unsupported`、未読取を空の成功Worldにしない |
| **A2 出典** | `semantic-validation`の元Rule ID byte Rangeと`Source Index`を同じLoadから作れる | GraphのNode／Edge／Ruleそれぞれの安定ID・属性・原位置を対象別に照合。物理`Format=md`や`ReadByLoader`だけで意味受理としない |
| **A3 正負回帰** | 2 Rule・2 Fence、原文説明変更で旧Index失効、Manifestの未選択／未知版拒否の実Goテストがmainにある | Graphの多重有向辺・同Label別ID・Rule方向変更、不正原文、未選択Draft、旧`*.tei`互換を独立Expectedと一因子変更で検査 |

内蔵Ruleの`AuthoringSourceRead`（実装ID、定義領域数、定義数）は**そのLoadの観測記録**であり、Ownerの意味受理票ではない。`testdata/tei-md-graph`の表は`tei.rule-authoring`の自動入力にはならず、`reference/tei-md-graph-reader`の解析成功も製品Graphの受理ではない。今後は「すべてのS0-Aが未実装」と書かず、**内蔵Rule Product Readの実装済み部分とGraph／外部Language／生成Consumerの未接続部分**を票ごとに記録する（#2621/#988/#1018/#1180/#2514）。

### 47.6 自己記述の次の圧力試験をPluginの「選択済み」と、Windowの「結果一致」に置く

**Plugin**：main #4800の`documentReadPreflight`、後続#4826の`upstreamSelection`は、既存Resolver/Lockから**選択された直接依存先の正確な版**を示すためのGo実装である。しかし依存先のDocument ID、元Manual byte、現在のAudience/Disclosure、閲覧許可、実Provider呼出しまで取得してはいない。自己記述の説明に「Plugin Aの版が分かる」と書けても、**「Aのマニュアルを公開できる」にはならない**。次の製品PDC-1は#4714の一件Source-backed Document Readで独立検収する。

**Window**：main #4822の実SQLite負例は、入力値を`NULL`→`0`→行削除と変えると、集計結果の見かけが同じ値に戻っても、元の行集合とNULLの意味は同一ではないことを示す。GraphのCandidate Shapeと同様、Windowでも**観測結果が一致したことと、必要な原本・行・時点をすべて取得したこと**を分ける。この反例はGraphのS0-Aの追加前提にせず、第46節の第二圧力試験から#4660/#2586/#2514の独立Expectedに引き渡す。

**最優先のまま維持すること**：製品S0-Aの明示選択→同一Load byte→候補と出典、通常`tei` CLIの実Provider Read／独立Consumer、Studioの非Plugin Stage1→Stage2 Windows実ビルドは三つの別資格である。E1 Reference、Plugin Preflight、Window C0の局所PASSを合わせても、この三つの製品合格にはならない。

今回追加したのは現行Go Sourceと統合済みPRに基づく**接続条件と計画上の訂正**のみ。新しいProduct Go実装、正式Language/Meaning受理、Manual本文取得、Stage2再入およびHost/DBの実受領は**NOT RUN／NOT PROVEN**。


<!-- tei-self-description-e1-product-rejection-regression-20261115 -->
### 47.7 Referenceの選択成功を製品のReader受理と誤認しない回帰

Graphの製品S0-Aへ進む際は、限定Referenceと通常Workspaceの境界を**同一Graph/Rule原文を用いた実Goテスト**として固定する。対象は `reference/dsl-language-plugin/workspace_admission_boundary_test.go`。固定した `baseline.tei.md` について、明示した合成PinのE1 `ParseSelected` がGraph/Rule候補と元byte位置を返しても、実 `workspace.Load` は選択済みLanguage/実装契約が**製品側に渡されていない**ため `TEI_MD_PARSER_UNBOUND` で拒否することを前後二回確認する。

同じテストで未指定Pin、異なる実装Fingerprint、Provider重複は、いずれもReference Parserを呼ばずに拒否する。これは**このGraph SourceのA0欠落を検出する回帰**であって、合成Pinを受理済み契約として発行したり、製品の新Reader／Meaningを実装したりするものではない。

Graph／外部LanguageのA0〜A3が本実装された際は、このテストを無効化して済ませず、**未選択／競合／誤Pinでは拒否し、製品自身が正しく選択した一Sourceだけを同一Load時byteとSource Indexで扱う**正負対照へ置き換える。E1側の成功をそのまま製品の受理証拠に移してはならない。

**この追補の範囲**：新しいGo回帰と設計上の引継ぎ。Goテストの合否は該当PRのexact HEAD CIで判定する。Reader実接続、業務Meaning受理、実Provider/CLI Consumer、Studio Stage1→Stage2について、新たな製品合格を主張しない。


<!-- tei-self-description-ci-evidence-handoff-20261115 -->
### 47.8 Go回帰をmainに取り込んだ事実と、製品受入のCI合格を分ける

第47.7節のE1→Workspace未束縛拒否のGo回帰はmainにある。ただし、元PR #4857の**exact HEAD**ではCache検証が成功し、Repository Healthとルートの脆弱性検査は失敗した。両者のログが示した直接のビルド阻害は、当時のCLIの未使用変数である。このため、当該HEADでGraph Readerの正負対照が合格したとも、テスト自体が失敗したとも認定しない。新たなHEADで実行した結果だけを採用する。

同じログでは、RA-1 workflowのtop-level `concurrency`欠落と、REA workflow二ジョブのGo版直指定が検査契約に違反していた。現在mainの該当ファイルでは、PR単位の並列実行制御と`go-version-file: go.mod`の二箇所への適用を確認できる。しかし、**設定の静的な整合、Workflowの実行成功、製品Goの検証完了は別の合格項目**である。既存のWorkflow OwnerによるPRと、この設計書の記録も別々に扱う。

**次の製品実装・受入順**は変えない。A0で実際のLanguage契約／Implementation Pinの供給元を決め、A1で同じLoad時byteをReaderが消費し、A2で元位置をSource Indexに結び、A3で未選択拒否と旧形式を回帰する。Goの全体ビルドが別Ownerの変更で止まった場合は、その試行のProduct S0-A・Provider・Stage2の結果を`inconclusive`として残し、Cacheの成功や過去の合格から製品PASSを補わない。

本追補は**検査結果の読み方と実装計画への引継ぎ**であり、新Reader、Semantic Meaning受理、実Plugin呼出し、通常CLIの実Provider Read、Studio Stage1→Stage2の合格を示すものではない。独立Expectedは引き続き#1180/#2514、Language選択は#988/#1018、自己記述は#2620、Build/Consumerは既存Ownerが担当する。


<!-- tei-self-description-builtin-rule-product-next-witness-20261115 -->
### 47.9 内蔵Ruleの実装事実と、まだ示していない資格

mainの`internal/workspace/authoring_language.go`／`rule_authoring_markdown_loader.go`（実装コミット`7921b005`）を、Referenceの合成Pinではなく**製品Readerの限定的な実績**として扱う。Manifestの明示選択、組込実装の一意解決、同じLoad時byteのRead、`syntax.ScanTEIMarkdown`と`ParseRuleAuthoringAnchored`、既存`semantic.Validation`への変換、元byte Span・Source Indexまでは実装されている。`tei` Fenceを一つも含まないSourceを`ScanTEIMarkdown`が拒否するため、Graphの表だけを置いたMarkdownをRule定義の成功へ読み替えない。

mainに存在する`internal/workspace/tei_md_rule_product_read_test.go`（#4890）は、製品`Load`で二つのRule定義領域と二つのValidation、Source IndexのRule ID位置、説明文変更による旧Index失効、未選択・未知版の拒否を直接検査する。**テストがmainに存在することと、当該版のCIが合格したことは別に記録する。** それ以前の`reference/dsl-language-plugin/workspace_admission_boundary_test.go`は、Graph原文を言語未選択のWorkspaceが拒否する負例として引き続き有効だが、すべてのProduct Markdown Readerが不在だったという証拠には使わない。

`AuthoringLanguageBinding`が示すのはLanguage ID・Contract Version・組込Implementation IDである。実BinaryのDigest、外部Pluginの厳密なLock、OwnerのMeaning採用、Build時に使ったGeneratorの資格、RuntimeのGrantは含まれない。**内蔵言語を選べたことから外部Pluginが選べるとは推定しない。**

### 47.10 次の実証は「実際に動くRule」と「Graphの定義能力」の二つに分ける

製品化の不確実性を減らすため、Readerの追加だけを待つ直列計画にはしない。

| 並行して通す小さな縦断 | 次に確認する実成果 | 合格と呼ばないもの |
| --- | --- | --- |
| **R：内蔵Rule→実Go判断**（#4359/#1121/#4544/#2595） | main #4911では`quantity_positive`一規則・解決済み`std.decimal`を実条件分岐`value.Sign() > 0`のGoにLoweringし、別Processで正値・0・負値・NULL・未取得を合成入力で検査するR1まで実装済み。**次は元Markdownの編集→再Load→生成Goと結果の追随**、その後に既存Builderが実際に消費したSource・Artifact digest・独立Consumerを一試行で確認する | R1の`go run`を正式Build／Plugin実選択／通常CLI実Provider／Owner意味受理へ読み替えない。`relation-unique`は取得Scopeの完全性を別検収 |
| **G：Graphの正式Reader→Rule→生成**（#2621/#988/#1018/#951） | 同Labelの別Node ID、同端点の多重有向Edge、起点／終点の条件切替、重複Edge ID拒否を、Manifestで**別Languageとして選択した実製品Source**から出典付きで生成へ渡す | 内蔵`tei.rule-authoring`による表の黙認、Reference単体の`GenerateGo`、Root外DraftのRead、未選択時の空World |
| **L：外部Language Pluginの実選択**（#988/#1018/#1251） | 既存Pluginの契約／Lockからexact実Implementationを決め、Source→Readerの実ロード資格を照合。必要なCapabilityが未実装ならその段階で明示停止 | 組込ProviderのID一致、Reference`ParseSelected`の合成Pin、Plugin一覧でのresolvedだけ |

RとGは同一のRuntime Hostや第二Generatorを要求しない。Rでは最初に`tei`から生成した判断が本当に振る舞いを変えるか確認し、GではGraphのidentity・方向・多重性が表現間で失われないことを確かめる。どちらも実Consumer／Owner受理／Build再利用資格を個別に検収する。`tei`の実行可能性が高まっても、Graphを形式上の図面だけで済ませるわけではない。

### 47.11 Studioセルフビルドと利用者向け説明への接続

製品Readerが返す`AuthoringSources`と`Source Index`を、Studio・SHO・CLI・AIの参照説明へ投影する場合は**現在の選択言語・原文版・対象Subject・開示範囲**を揃える。定義領域を読めても、本文全体が業務定義となるわけではない。`tei` Fence以外の文章・Mermaid・Markdown表は説明Sourceとして保持され、意味への変換は別のLanguage契約が選ばれるまで行わない。Source上の位置を編集・公開する場合は、元byteとAnchorを再照合し、旧Replyを流用せず、非公開Subjectの存在を漏らさない。

全体P0の**Studio Stage1自身によるStage2実Windows生成・起動**（#2831/#4583）と、並行P0の**通常`tei` CLI→実Provider Read→独立二Consumer**（#1251/#4495）は維持する。内蔵Rule Product Read、実Go生成、実Plugin Call、Studio Stage1→Stage2は**独立した到達点**であり、いずれの局所成功も他の資格を代行しない。今回の更新は最新mainに実在するSource/Goテストを設計へ反映したもので、R/G/Lの新Go生成・実Provider・Owner意味受理・Stage2を実行したものではない。


<!-- tei-self-description-rule-evaluator-read-closure-20261115 -->
### 47.12 製品で選んだRuleの意味同値とEvaluatorの実呼出しを、生成コードの証拠から分離する

最新mainには、内蔵`tei.rule-authoring/v0`を選んで`Workspace.Load`したRuleと、旧`validation`の別Workspaceで読み取ったRuleの**型付き値を比較するGo回帰**（#4900）がある。Rule IDだけでなくSymbol・Kind・Attribute・Relationの一致を照合し、同一IDを旧新両形式で宣言した場合は拒否する。異なる書き方が同じ`semantic.Validation`に至るという局所成果だが、二つのSourceは別々の元byteとSource Indexを持ち、同じ実行資格にはならない。

さらにmainの`internal/operations/selected_rule_markdown_evaluator_read_footprint_test.go`（#4901）では、選択したMarkdown Rule→`InspectionFromLoad`→既存`validationeval.Evaluate`の経路を実Goテストとして結んでいる。入力`validationeval.Source`は合成の読取りProbeであり、以下の8例を区別する。数量は**正の数／0／NULL／未取得**、明細番号は**重複なし／重複あり／取得範囲が完全な空集合／取得範囲不明**。要求したAttribute・Relationと読取回数を観測し、未取得を0や空集合へ置き換えない。

この二つはSource選択・型付き意味・既存Evaluatorの動作を結ぶ**検収材料**である。しかし**Ruleから新しいGo判断コードを生成した証拠ではない**。Providerが実DBを読んだ事実、値の取得範囲、独立したConsumerの受領、Ownerによる意味受理も含まない。Reader実装を再作成する代わりに、この既存回帰を次の生成・消費比較の基線として再利用する。

### 47.13 実Go生成を最小の一規則から始め、集合を使うRuleは取得範囲の検収後へ分ける

当初の最小対象`quantity_positive`から**実判定Goを生成するR1はmain #4911で実装済み**である。製品`Workspace.Load`で得た`semantic.Validation`と同じLoadのSource Index、解決済みAttribute型`std.decimal`を照合し、`GeneratePositive`が`value.Sign() > 0`を含むGoを出力する。既存`validationeval.Source/Result`を再利用し、生成コードを別Processの`go run`で実行する局所検査も存在する。ただし**製品Builder／正式Generator選択・Lock／ArtifactSet／通常CLI実Providerには接続していない**。入力のNULL／未取得は明示的な評価不能として保ち、生成関数が正式な業務意味・実行Authorityを獲得したとは扱わない。

比較対象は①現在の既存Go／Evaluator、②TEI宣言を読んで既存Evaluatorへ委譲するだけの薄いGo、③TEIのRuleから判定条件を生成したGoの三つとする。①②③の出力一致だけで③の自前生成を認めず、**生成された条件分岐の実Byte、実Builderに渡したByte、Toolchain、Artifact digest、別Process Consumerの実結果**を揃える。Sourceの条件のみを変更して生成Goと結果に差が現れる正例、説明文のみ変更してSourceの改版だけが発生する対照、生成Binaryが古い実装のまま指紋だけ合わせた負例を既存#1180/#2514のExpectedへ接続する。

`sales.order.lines.line_number_unique`は別段階とする。Relationの全対象行・キー・時間条件が揃ったと分からなければ、重複が見つからない結果は合格ではない。完全空集合と取得不能を別物として保つ第47.12節のProbeを基線に、実Providerがどの範囲を読んだかを独立Consumerで確認してから生成対象を広げる。これにより、最初の`positive`の生成・Buildを不必要に遅らせず、集合閉包の難しさも隠さない。

### 47.14 Ruleの存在から公開Function／Capabilityを自動生成しない

`semantic-validation:sales.order_line.quantity_positive`がSource IndexとInspectorで見えることは、同名の`semantic-capability`、公開Function Entry、実Provider、現在Grantの存在を意味しない。mainにある`internal/operations/inspect_rule_markdown_source_evidence_test.go`（#4902の後継負例）は、**同一Load・Source Indexで別KindのSource参照0件と`SUBJECT_NOT_FOUND`を確認するGo試験**を持つ。Source文字列検索で実行入口を合成しない。このGo試験の存在・過去HEADの結果を、実Providerや公開Capabilityの合格として扱わない。

公開Function／CLIへの実接続は#4495/#1251が、現行のContract/Provider/Grantを使って独立に実証する。全体P0のStudio Stage1自身によるStage2 Windows起動（#2831/#4583）、Graphの正式Reader（#2621/#1018）、外部Language PluginのLock（#988/#1018）も従来どおり並行する。

**今回の検収範囲**はmainに現存するRule型付き同値・合成入力によるEvaluator読取のGo回帰と、次の製品Go実装順の計画化である。新たなGo生成、DB Providerの実Read、通常CLI／独立二Consumer、Studio Stage2、OwnerのMeaning受理は**この変更ではNOT RUN／NOT PROVEN**。


<!-- tei-self-description-positive-code-rebuild-from-source-20261115 -->
### 47.15 R1は実Go生成済み。次の正負対照は原文変更から生成結果までを貫く

現行mainの`internal/semantic/validationgen/positive.go`は、新しい汎用Rule Engineではなく、製品`semantic.Validation`と解決済み`std.decimal`に限定した`GeneratePositive`を持つ。条件分岐をGoへ生成し、`validationeval.Evaluate`への単純な委譲を避ける。`positive_product_test.go`（#4911）は実`Workspace.Load`からRule・型・Source位置を確かめ、生成Goを別Processで実行して正値／0／負値／NULL／未取得と一回の読取を比較する。**ここまでがR1の限定的な実装事実**であり、正式Builderがそのbyteを使用したことは未確認である。

並行mainの#4913では、同じRule ID・同じ入力値のまま、Source本文のAttribute参照を`quantity`から`line_number`へ変更すると、旧Source Indexが失効し、既存EvaluatorのRead先と結果が変わる負例を追加した。これは**Reader→型付き意味→既存Evaluator**の変更追随である。`GeneratePositive`の既存テストにある「型付きValidationのAttributeを直接変更すると生成Goが変わる」は、その手前のSourceを再Loadしたわけではない。両方の局所試験を組み合わせてR1→R2の縦断が完成したと扱わない。

この間を一件で検査する追加回帰は`internal/semantic/validationgen/positive_source_edit_test.go`とする。既存の選択済みRule Fixtureを隔離し、同じ`std.decimal`型の第二Attributeだけをテスト準備時に追加する。その後は原文を一因子ずつ変更する。

| 変更条件 | Source Indexと型付きRule | 生成Goと実行観測 |
| --- | --- | --- |
| **初期**：`quantity is positive` | 選択Manifest→同じLoadのRule ID／元byte位置・Decimal型 | 生成Goが`Number(quantity)`を一回読み、合成quantity=0で不成立 |
| **説明文だけを変更** | 旧Indexは失効。再Loadした型付きRuleは同一 | 再生成Goのbyteは同一。古いIndexの再利用は不可 |
| **Ruleの参照先だけ変更**：`discount is positive` | Rule IDは維持。再Loadで`Number(discount)`へ参照変更、直前のIndexも失効 | 再生成Goのbyteと読取先が変わり、同じ合成入力quantity=0／discount=2で成立へ変化 |

この追加試験も`go run`する生成Goは**テスト専用入力を持つ別Process**であり、独立した正式Builder／業務Provider／製品CLI Consumerではない。今後R2では、このR1で生成したGoのbyteを既存BuildIntent／Builderへ引き渡し、ビルド時の実入力・Toolchain・Artifact digest・受領したConsumerの実結果を同一Attemptに束縛する。R3では通常`tei` CLIから選択Providerの実呼出しへ進み、Current GrantとInput Scopeを別資格で照合する。Studio Stage1→Stage2 Windowsは並行P0のまま維持し、Graph/外部Language PluginやNode Flow用の新RunnerをR2の前提に追加しない。

**この回帰の現在位置**：`positive_source_edit_test.go`はmainに入り、PR #4935の対象HEAD `9755a51487fe108ae97c310fba457a269a7ad8e7`に対するRepository Healthログでは`tei/internal/semantic/validationgen`パッケージのGoテストが成功した。ただし、全体Healthは別パッケージのコンパイル・テスト・整形等で失敗している。局所Goテストの成功を正式Builder・Provider・CLI・Windows・Owner Meaning受理のPASSにはしない。


<!-- tei-self-description-r1_5-reference-builder-product-r2-20261115 -->
### 47.16 生成コードから実バイナリまでの検証が進んだ範囲

現在のmainには、第47.15節の「説明文だけ変えるとGoの生成byteは不変、Ruleの参照先を変えると読取先・実結果が変わる」という回帰に加え、次の二つの段階がある。

| 検証経路 | 実コードによる観測 | まだ確認していないこと |
| --- | --- | --- |
| **R1.5：直接Go Build** | `internal/semantic/validationgen/positive_mutation_binary_test.go`。同じRule IDのAttribute参照を変更し、選択済みProduct Sourceから異なるGoを再生成。Goツールチェーンで**二つの実バイナリ**を作成して別々に実行し、読取先・判断・生成物の差分を確認する | TEI製品が選択したBuild Intent／Builderの実入力であること |
| **R2の参照実証：既存BuildPlan Builder** | `tools/reference-go-build-from-plan/validationgen_build_binding_test.go`（#4934）。Product `Workspace.Load`→型付きRule／Source Index→`GeneratePositive`→既存`DirSourceResolver`と`plugin.BuildPlan`→参照Builderの`-isolate`実行。実Source Digest、Artifact Digest、`BuildArtifactLock`、生成Binaryの五つの出力を照合し、Plan確定後の生成Go改変をBuild前に拒否する | 正式製品CLIが選択したBuilder／Generator Lock、公開Pluginの収録、実Provider・独立Consumerの受領 |

これらは、手書きGoに判断を委譲せず、生成したbyteが実行される範囲を広げた重要な証拠である。一方、**実Goツールチェーン／既存参照Builderがコンパイルした事実と、製品の正式なBuilder選択・Artifact採用は同一ではない**。参照試験のPlanはテスト自身が組み立てており、そのまま製品のBuild入力閉包や現在の実行資格に昇格しない。詳しい試験とR2受入票は既存の[Plugin Rule製品縦断計画§12・§14.2〜14.4](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)を正本とし、ここに第二のBuild設計は作らない。

**CIの確認済み範囲**：PR #4935のexact HEADのRepository Healthでは、`tei/internal/semantic/validationgen`が`ok`、`tei/tools/reference-go-build-from-plan`もパッケージとして`ok`、Cache検証は成功した。他方、全体Healthとセルフビルドは失敗した。主な別原因には`cmd/tei/rea_evidence_test.go`の旧フィールド・`Candidates`参照によるコンパイル停止、別ツールの未解決Import、他パッケージのテスト・Go整形不一致が含まれる。**このHEADが後続の参照Builder追加試験を実際に含んでいたとは、パッケージの`ok`だけでは断定しない**。PR #4934の厳密な実試験合格はその試験を含む対象HEADのログで別に判定する。

### 47.17 次のR2は「製品が選んだBuilderによる使用」を一件で示す

次の実装PRは新しいBuilderを作るのではなく、第47.16節の**同じ生成Go byte**を、製品の現行Build Intent／Builder選択経路に引き渡す最小接続とする。正式に選択したGenerator実装・版と、同じAttemptのSource／Manifest識別、Build計画の実Source member・Toolchain、実Builderが再読したbyte、生成Artifactと受領側の観測をつなぐ。NameやDigestを二箇所で自己申告して一致させるだけでは足りず、生成Sourceの差替え・旧Artifact再利用・選択Builderと実Builderの不一致を拒否できる必要がある。

特に、製品の`workspace.BuildSourceIndexFromLoad`は**一つのLoadに由来する管理対象ファイルのbyteを保持するが、Workspace全ファイルの原子的Snapshotではない**。ImportsのSourceはこの経路では束縛されず、Manifest自体のIdentityも別である。したがって、R1側の「同一Load」だけでR2の全Build入力閉包が成立したと判定しない。既存`buildintent.DirSourceResolver`による実対象Source集合の検証、Manifest／Imports、必要な依存・生成器資格を製品の既存Planに結び、足りない条件は明示して停止する。生成Goは現状`tei/internal/semantic/validationeval`をImportするため、最初は**TEI Goモジュール内部の静的合成**に限定する。外部Host向け公開API／Target変換は別の受入とする。

R2を受け取るOwnerは#4544／#2595／#943、Providerの実Callと通常CLI・独立Consumerは#4495／#1251、正式Language／Pluginの版選択は#988／#1018、独立Expectedは#1180／#2514を維持する。全体最優先のStudio Stage1→Stage2 Windows（#2831／#4583）は別の実証であり、R2完了の代用にならない。ここでの追記は**mainのコード・CIログを計画へ反映したもの**で、新しい製品Builder接続、実Provider、Windows Consumerを実行して合格にしたものではない。


<!-- tei-self-description-meta-replacement-gate-20261115 -->
## 48. 2026-11-15 自己記述を「仕様の説明」から「手書き意味処理の置換」へ進める（実装引継ぎ・未検証）

### 48.1 次の判断：何を自己記述したかではなく、何を自己記述から実現したかを検収する

現在mainにある`internal/workspace/authoring_language.go`の組込Language選択、`rule_authoring_markdown_loader.go`の同一Load byte・Source Index、`internal/semantic/validationgen/positive.go`の`std.decimal`限定Go生成、および生成Goを実バイナリにするR1.5／参照Builderの検証は、それぞれ異なる限定的成果である。特に`GeneratePositive`の`ValidationPositive`判別、Attribute必須、Relation禁止、型`std.decimal`限定は現状**Goの手書き判定**であり、Descriptorの文章をTEI Sourceに書き写すだけでは自己記述から生成された処理とは呼ばない。

自己記述の次の小さな対象を**既存の`sales.order_line.quantity_positive`一規則の「Required Shape／診断／Lowering適合条件」**に固定する。ここに新Core、共通Meta Interpreter、第二Parser/Registry、Runtimeを先行追加しない。既存の標準Value／Record／Sequence／Typed Refと型付き`semantic.Validation`を使って表せない情報は`unsupported`として残し、意味RoleやOperatorの新たな権限を捏造しない。

| 区別する到達点 | 当面の検収内容 | この段階で主張しないこと |
| --- | --- | --- |
| **M0 説明できる** | 同一選択済みRuleのID・Kind・Attribute・Relation・解決型・Source Anchorを既存データ／Inspectorからread-onlyで表示する | 表示Descriptorが意味の正本であること、実装の自己生成 |
| **M1 検査に使える** | 明示PinされたDescriptor候補のRequired Shapeから既存型付きRuleを検査し、独立Expectedと比較する | 既存Goの検査分岐を削除できたこと、Owner意味受理 |
| **M2 実装を置換できる** | 採用した記述から検査／診断の**実処理**を生成・選択し、該当する手書き意味分岐を一箇所減らす。手書き比較器を残す場合は実利用経路から分離する | 全Ruleの一般化、`positive`判定Go自体の全面自己生成、実Provider利用 |
| **M3 製品が実使用する** | 製品側の選択Generator／既存Build Intentから生成byte→実Builder入力→Artifact→独立Consumerを一Attemptで辿る | 説明用のfingerprintや参照Builder実行による製品資格の代行 |
| **M4 自身の次版を組み立てる** | 改版したDescriptorの採用結果が、次段のTEI CLI／Pluginの実判断と独立Expectedを変える。最後にStage1→Stage2 Studioの実利用を別途検収 | 同一コードを二度Go Buildしただけの自己ホスティング認定 |

M0→M2では、`Syntax Source`／`Typed Meaning`／`実装選択`を必ず分離する。M2の生成物は既存Language/Role/Operatorの宣言からしか正式選択されず、Meta-Descriptor自身の文字列`trusted`・`pure`・`allowed`でHost Grant、公開Entry、Owner受理を生まない。M3は第47.17節と`PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md` §14の**同じR2-P**を使用する。専用のセルフビルドBuildPlanを作らない。

### 48.2 有限Seedの縮退を安全に測る

自己記述の再帰を全面化するのでなく、B0が必ず担う`原byte取得→有限の構造デコード→明示Selection→循環検出`を保持したまま、B1〜B4の**置換可能な手書き意味判断**を順に狭める。Seedと生成された検査処理は同一Oracleにしない。新旧比較で双方が同じ誤りを通す事態を防ぐため、受理済みの独立Expected・異常系・実Consumerを残す。実行に先立ち必要なeager依存は有向非循環であることを確認し、Graphや`Ref<Node>`の遅延参照循環とは区別する。記述されたDescriptorが自身の受理資格を発行する循環も拒否する。

**最初の変更単位**は`positive`一種に限り、以下の順とする。

1. 実Product `Workspace.Load` と解決済み`semantic.Validation`／Source Indexから、M0のread-only契約投影を既存Inspector上で取得する。ここでは新しい文法版を採用しない。
2. Shapeを既存標準構造のデータとして表せる範囲だけ固定し、現在の`GeneratePositive`と別に、exact Pin・型・必須項目・禁止項目・診断範囲を検査する**限定的なM1試作**を行う。参照テスト成功だけで製品Selectionを称さない。
3. 独立Expectedで正負を照合し、型検査／診断の重複する手書き分岐が本当に減らせると確認できた一箇所だけM2へ切り替える。新旧意味が同値でも、Source／Generator実装Pinと生成Go digestは別々に記録する。
4. M2の生成結果を既存製品R2-Pの実Builder・Consumerへ渡し、Source改版／Provider不一致／古いArtifactの再利用を拒否する。Studio Stage2と外部Language Plugin全体はこれに先立つHard Gateとしない。

### 48.3 最初の独立反例と終了条件

| 一因子差 | 必ず観測・判定すること |
| --- | --- |
| Ruleが`positive`、Attributeが`std.decimal`、Relationなし | M0の契約表示とM1のShape検査が一致。生成判定は既存R1の期待値と独立に比較 |
| Attribute欠損／Relation余分／型が非Decimal | 原Source位置付き拒否。未決値を0やNULLへ補完しない。M1の許容集合を手書きGoだけから自己追認しない |
| Required Shapeだけを改版し、実Generator／検査器は旧版 | Descriptor版の一致だけで実装切替を認めず、旧Artifactを現在の検査資格へ流用しない |
| Markdown説明文のみ変更 | Source／Indexは失効。型付き意味・生成Goが同じ可能性と、旧Evidence／編集資格の失効を別判定 |
| Rule参照Attributeの変更／生成Goだけ差替え | Typed Meaning→生成判断→実Builder入力→実Consumerの変更追随と改変拒否を独立に検査 |
| eager自己依存／未選択実装／同ID競合 | 説明データとしての読取可能性と、解釈可能・実行可能の資格を分離して停止。deferred Ref閉路は即座に違法としない |

**Owner／既存正本**：#2620はM0〜M2の切り分け、#988/#1018はLanguage/Providerの厳密選択、#1180/#2514は独立Expected、#2595/#4544とPlugin Rule製品縦断計画はM3、#2831/#4583はM4のStage2受入を担当する。DSLの完全Grammar、新`formatVersion`、汎用Graph Schema、Meta Interpreter、Go以外のTarget生成方式はこの追補で採用しない。評価指標は**置換して削除できた手書き意味分岐・重複契約・変更時の手動修正数**と、回帰の独立性。行数やDescriptor件数は代替指標にしない。

**状態**：設計と実装引継ぎのみ。M0の新Projection、M1/M2の生成検査処理、M3製品R2-P、M4 Stage2は**この変更ではNOT RUN／NOT PROVEN**。既存mainにある限定R1／R1.5と参照Builderの局所結果を昇格させない。

<!-- tei-self-description-selected-operator-closure-20261115 -->
## 49. 2026-11-15 自己記述を宣言・実装選択・実呼出しの一貫性へ接続する（横断設計）

### 49.1 今回の進歩と残された断点

本節は§48のM0〜M4を置き換えず、別の性質を持つOperatorにも同じ評価基準を適用する。現行mainでは、Ruleの製品Load・型付き解釈・限定Go生成（R1/R1.5）に加え、PR #5007によってOperator宣言→Workspace manifestでの実装選択→Scenario評価関数による選択済み組込み実装の実呼出しが接続された。後者は internal/workspace/operator_implementation.go、internal/semantic/validationeval/operator_selection.go、cmd/tei/scenario_operator_implementation_test.go に実装されている。

ただし、両者は**異なるSemantic subjectと実証経路**であり、局所的な成功を足して「同じRuleが自己記述で生成され、Pluginとして実行された」とは主張しない。

| 既存の実証 | 活用できる成熟成果 | 残る接続 |
| --- | --- | --- |
| quantity_positive：Rule→型付きValidation→Go生成→実Binary | Required Shape・診断・Lowering適合条件を手書きGoから移すM1/M2の比較基線 | Descriptor由来の実検査、正式Builder／Provider |
| sales.non_negative：宣言→manifestのimplementations選択→組込み判定実Call | 宣言・選択・使用が別であること。入力0でnon-negativeとnon-zeroの結果が分かれる独立反証 | 外部Plugin Lock／実装byteの固定、宣言意図との適合、通常のシナリオCLI全体 |
| 二表層Rule／生成GoのAST観測 | 同じ型付きRuleとGo byteでも出典は別。Go構造のRead先と分岐を観測可能 | 任意Goからの自動DSL化、元Sourceと生成Goの位置の統合 |

特にOperator実装を non-negative から non-zero に選び直しても、読込まれたWorldは同一であり得る。一方、0に対する結果と実Callの対象は変わる。自己記述では「何を定義したか」「どの実装を選んだか」「実際に誰が判定したか」「どの入力で何が返ったか」を別々に説明する。値の一致や型の一致だけで、選択された実装が宣言の意味を実現しているとは認めない。

### 49.2 共通化するのはDescriptorの保存形式ではなく、必要な根拠の対応

M0/M1の説明・検査票は、既存の標準データ構造・型付き意味・選択・Builder・Consumerの記録を**読み取り専用で対応付ける**。新Core MetaSchema、第二Registry、共通Evidence Store、万能Ready APIは作らない。

| 確認したい問い | 必要な根拠と区別 | 不足時の停止線 |
| --- | --- | --- |
| 定義は何か | 元Source occurrence／byte／span、ID、型、Role/Operator、NULL・欠損・単位・粒度 | 未Read・未対応を空集合や不在と決めない |
| 何を要求するか | Required Shape、入力/出力、評価範囲、意味契約、必要Read、Effect | 型やPortの形が合っても業務上の適合とはしない |
| 何が選択されたか | Manifestの選択、Contract版、実装ID、既存Lock、実装Fingerprint／依存（提供された範囲） | 組込み名を外部Pluginのexact Pinとみなさない |
| 何が実際に使われたか | ImplementationCall、生成byte、Builder実入力、Provider Entry、Consumer受領を段階別に照合 | SelectedとInvoked、GeneratedとBuiltを同一視しない |
| 現在も使えるか | Source／Selection／Model／Artifactの各改版、現在Grant／Disclosure、必要ならEffect Receipt | A→B→Aや旧Result一致で資格を復活させない |

宣言的合成設計§14〜17の「成立を裏付ける／矛盾／判定材料が不足」を**構造・評価意味・Source・Build・現在権限・Effect／Consumerの軸ごと**に扱う。全軸を単一の真偽値へ圧縮しない。純粋なRuleの説明にDelivery Receiptを要求するなど、問いに無関係な資格を新しい共通Hard Gateにはしない。

### 49.3 最初の二つの実装Packetは並行できる

**SD-M1：自己記述に基づく形の検査。** 既存quantity_positive一規則に限定し、ID必須・Attribute必須・Relation禁止・解決済みstd.decimal型を、標準構造のRequired Shape候補として既存Inspectorからread-onlyで示す。GoのGeneratePositiveが持つ現行の手書き条件と、別の独立Expectedによる欠損・余分なRelation・型不一致・Descriptor改版を比較する。説明をTEI側に移すだけではM2ではない。**実際の検査分岐を一箇所置換し、手書きの重複が消えた場合にだけ、狭いM2成功**と認める。

**SD-O1：Operator実装選択の変更追随。** PR #5007の同じ宣言・同じ入力0のまま、manifestの選択だけを tei.number.non-negative から tei.number.non-zero に変える。World同値、選択先、実Call、判定結果をそれぞれ照合する。さらに**生成済みScenarioコマンドは現状manifestの実装選択変更を失効条件に含めていない**という未解決点を、旧コマンドを使う負例で固定する。必要入力閉包を既存のScenario／#2600のOwnerへ渡し、新しいFingerprint体系は追加しない。

| 反証ID | 一因子変更 | 必須の観測・停止 |
| --- | --- | --- |
| SD-49-01 | positiveのAttribute欠損／Relation余分／非Decimal | 既存検査とM1候補を独立Expectedで比較。Go手書き削減前にM2合格としない |
| SD-49-02 | Markdown説明文のみ／Rule参照Attributeのみ変更 | 前者はSource Index失効、後者は意味・生成Go・Read先変更。旧資格を継承しない |
| SD-49-03 | Operator選択non-negative→non-zero、入力0 | World同値でも選択・実Call・結果が変化。実装の業務意味適合は別 |
| SD-49-04 | 選択を変えて旧生成Scenarioコマンドを利用 | manifest版が生成コマンドの資格に含まれない現状を検出。修復前に正常とはしない |
| SD-49-05 | 未選択、同名実装二件、入力種別のみ一致 | 未選択・競合を拒否。Input種別一致を意味適合と取り違えない |
| SD-49-06 | Graphの同名別Node・多重Edgeの表示／配線変更 | ID・方向・多重性を保持。Node Viewの線から実行順・Providerを作らない |
| SD-49-07 | 生成GoのRead先、比較条件 >0 を >=0 へ変更 | ASTによるGo側の位置・実構造を確認。元DSLの位置や意味受理を捏造しない |
| SD-49-08 | Rule結果をOperation Triggerへ接続 | 元Ruleに追加された因果・公開・Effectを別受理。現在Grantと実Providerを別に確認 |

反証は既存#1180／#2514のIndependent Expectedに割り当て、第二のテスト正本は作らない。SD-M1とSD-O1の局所成功は、Graph製品Reader、外部Pluginの完全Lock、正式製品R2／R3、StudioのStage2再入の代用ではない。

### 49.4 Node・文書・Studio・ドッグフーディングへ適用する境界

同じSource・型付き意味からCLI Inspector／Studio／SHO向けの表・Tree・Graph・文章を投影する。Node ViewのDeclared／Selected／Built／Observedは**表示上の層**であり、業務RelationやRuntimeの新たな正本ではない。編集はSource occurrenceと対象Slotの一意性、Lossのない写像、現在Revisionと既存Writer資格が揃う場合だけ認める。AI Skillは実Schema・選択版・現在の開示範囲を超えて利用可能と説明しない。

I2Mでは元DSLのSource spanと生成Go AST spanを**異なる座標**として保持する。生成GoのASTからRead先・判定を観測できても、自動の逆DSL編集やOwnerによる意味受理へ昇格させない。Graphの同名別Nodeと多重Edge、QueryのBag／NULL、組織・REAの時点／業務Keyは、第二Domain以降の反証として利用するが、SD-M1の前提作業にはしない。

### 49.5 実装順とOwner

(1) SD-M1の形・診断のread-only表示と独立Expected、(2) SD-O1のmanifest選択改版・Actual Call負例、(3) 手書き検査一箇所の実置換（M2）、(4) 既存R2-Pで生成byte→正式Builder入力→Artifactの同一Attempt、(5) 受理済みpure Functionの公開Entry→実Provider→独立Consumer（R3）、(6) Stage1→Stage2 CLI／Studioの実再入。R2-PとR3は相互の完了を待たずに進める。最優先の非Plugin Studio Desktop Windows実受領は変えない。

#2620／#4359はSD-M1と読みやすい構文、#988／#1018はLanguage・Operatorの選択と外部Plugin、#2600とScenario OwnerはSD-O1の失効、#2497／#1124はProjection／安全編集、#1121／#4544／#2595はBuilder、#4495／#1251は実Provider、#2831／#4583はStage2、#1180／#2514は独立Expectedを担当する。

**状態**：既存製品Go・局所試験に基づく横断設計と実装引継ぎ。新しいDescriptor検査、手書き処理置換、生成Scenarioの失効修正、外部Plugin、正式Builder／Provider、Stage2実Windowsはこの変更ではNOT RUN／NOT PROVEN。

<!-- tei-self-description-conformance-and-build-handoff-20261115 -->
## 50. 2026-11-15 自己記述を実契約・実装の適合・製品実消費へ進める（第49節の次段）

### 50.1 現行の実装に合わせて、初回対象を狭く更新する

第48〜49節のM0〜M4とSD-M1／SD-O1は維持する。最新mainでは、明示的に選んだ組込みMarkdown ReaderによりRuleに加えて**印付きData項目定義表**も既存の型付きsemantic.Dataへ変換できる。実装はinternal/syntax/data_table_authoring.goとinternal/workspace/tei_md_data_table_test.goにあり、組込み言語はtei.rule-authoring/v0とtei.authoring/v1から一つを選ぶ。両者を同じSourceへ同時選択すると曖昧さとして拒否する。表の印がない実例や業務記録を定義として読まない。

これとは別に、PR #5009のcmd/tei/cli_self_build_generated_rule_go_test.goは、製品Workspaceが選択したpositive Ruleから生成したGoを**通常tei self-buildのBuild Intent経路で実ビルドし、生成Binaryの判断を確認する限定回帰**である。PR #5020では同じ原RuleのSource位置と生成Go ASTのRead／分岐を一つの試行で照合する回帰がmainに入った。これらを従来の「参照Builderだけ」の段階に戻して説明しない。一方、**元Markdown・Reader・Generator実装の出典とBuild Intentの実入力を同一Attemptで束縛した正式R2-P全体**はまだ成立していない（実装Ownerは#4544／#2595、詳細はPlugin Rule製品縦断§14・I2M§12）。

この進歩から分かるのは、単に自己記述DSLの表記形式を増やしても最後の断点を埋められないということである。次に増やすべきなのは新Grammarではなく、**定義された契約のどの義務が実装によって果たされ、実際のConsumerまで届いたかを、同じ問い・同じ試行で確認する能力**である。

### 50.2 形の自己記述と、演算の意味の自己記述を分ける

意味Roleを付けられる標準データ構造は共通化する。ただし、対象の形を定義できることと、選択した演算が業務上正しいことは同じではない。

| 自己記述する内容 | 既存の正本／確認先 | 成立を示す最小の条件 |
| --- | --- | --- |
| **Shape**：ID・Attribute・Relation・型・必須性 | semantic.Validation／semantic.Data、Source Index、型Validator | 必須項目・禁止項目・型解決を元Source位置付きで説明できる。印付きData表はDataの形であり、Runtimeの実データではない |
| **Law**：positiveは厳密に0より大きい、non-negativeは0以上などの判断意味 | 既存Rule／Operator契約と#1180／#2514の**独立Expected** | 0・負値・正値、NULL／欠損、エラーで差が出る例を、実装の返値から逆算せず用意する |
| **Binding**：どの実装を使用するか | Workspace manifest、Language／Operator選択、既存Plugin Resolver／Lock | 同じWorldでも選択変更で使う実装が変わり得る。選択IDだけを外部Pluginの実byte Pinとしない |
| **Realization**：判断や検査を何が生成・実行したか | GeneratePositive、実Build Intent、Builder実入力、Artifact、実Call | 生成・実ビルド・実受領を区別し、Reader／Generator／Sourceの出典連続性を別途照合する |

ここで、tei.authoring/v1のData項目定義表を**メタ契約DSLの完成した構文**として流用しない。現行の表はDataの型・属性を宣言するもので、Validationの禁止Relation、OperatorのLaw、実装のEffect／現在Grantを表現するものではない。必要な情報を既存型付き意味からread-onlyで投影できる範囲を先に評価する。表現できない要件はunsupportedとし、同じ列名の表を置いただけでRuntimeへ意味を追加しない。

### 50.3 M1からM2へ進む判定：手書きの検査を実際に減らす

最初の一件は既存のsales.order_line.quantity_positiveから動かさない。実現方式を次の三案で比較し、**Cを第一候補**とする。

| 案 | 長所 | 採用判断 |
| --- | --- | --- |
| A：新しい汎用Meta Interpreterを導入 | 様々なDescriptorに対応しやすい可能性 | 現状の一件に対して二重の選択／意味／実行経路が必要となる。初回は採らない |
| B：Goの手書き検査を維持し、Markdownへ説明だけ追加 | 安定した既存経路を保てる | M0止まり。手書き意味判断の保守を減らさず、M2として採用しない |
| **C：既存の型付きRule／標準構造から、限定的な検査処理を生成して差し替える** | Reader・Semantic・Buildの既存契約を利用し、置換した一義務を特定できる | 最初にID必須／Attribute必須／Relation禁止／std.decimal型のうち、独立Expectedで検証できる一義務だけを置換する。生成器自身のGoやB0の最小Kernelは残す |

M1の実装は、既存Inspector／Typed Meaningから**読取り専用のRequired Shape候補と不足理由**を返すところまで。M2へ進むときは、選択された契約から検査に寄与する実コードが生成され、既存のGoの同じ義務を担当する分岐を**実利用経路から一箇所取り除けること**を要求する。検査の元となる契約を、その検査結果自身で正当化しない。独立Expectedは旧Goの出力を複製するだけでなく、対象となる正負条件を別に固定する。検査の失敗はモデル上の不成立やfalseへ変換しない。

生成検査の入力となった型付きRule、契約の版・実装Pin、適用先のSource occurrenceは、既存のSelectionとSource Indexへ結ぶ。もし現行構造でRequired Shapeを十分表現できなければ、その項目を未実装のまま残し、新しいSource構文や二番目の意味モデルを条件付きで導入することはしない。

### 50.4 R2-Pの最後の断点を、自己記述でも実証する

生成Goの通常tei self-build成功を尊重し、次は一つのAttemptで次の対応を証明する。

1. **A／Authoring**：Workspaceの明示Language選択、Rule原文の実byteとSource Index、型解決、必要なManifest／Imported Sourceの範囲を確認する。単一Loadで全Workspaceが原子的Snapshotになったとは主張しない。
2. **B／Generation**：選択したRuleとGenerator実装版からGoを生成し、生成Goの実byteと元Source・Generatorへの関係を照合する。GoのAST Spanは原Markdown Spanの代わりにしない。
3. **C／Build**：既存Build Intentの正規go-package／go-module memberとして実Goを渡す。元Markdownをビルドが読まないgo-packageに偽装せず、**Authoring→Generatorの依存証拠**を既存OwnerのAttemptと突き合わせる。
4. **D／Observe**：選択したBuilderが実際に読んだGo byte、Artifactと実Binary、独立Consumerの結果を確認する。生成関数のDigest自己申告だけでは不十分とする。

A〜Dは検査項目を一度に合格させるための新しいEvidence DBではなく、**同一Attemptに属する既存証拠を照合する作業順**である。実際のSourceの一条件変更、説明文だけの変更、Generatorだけの更新、選択したBuilderと実Builderの食い違いを別々の負例にする。生成結果のbyte一致が得られてもSource Indexの現行性・Owner受理・実行Grantは復活させない。

### 50.5 演算実装の適合と生成Commandの鮮度は、別の証明

PR #5007で、同一Operator宣言に対してmanifestだけを切り替え、組込みnon-negative／non-zeroを呼び分けられる。これは選択・実Callの証拠であり、**業務上のLawへの適合**ではない。入力0では前者true・後者falseなので、単にnumber型を受け取ることを根拠に両者を同値と認めない。

さらに生成済みScenario Commandは現在manifestの実装選択改版を固定していない。元のRule・Worldが同じでも実装Bを選んだ後に旧Command Aを使える状態を、再利用資格の欠落として扱う。現在のmanifest選択を実行時に使ったか、生成時に選択を束縛したか、現在の実装版・実Callが何かを別に観測し、旧Commandの無条件な正当化をやめる。修正は既存のScenario／#2600のCurrent Selection入力閉包へ渡し、新Fingerprint体系や第二Resolverを作らない。

### 50.6 独立反例と完了条件（既存Expectedへ引渡し）

| ID | 一因子変更 | 合格させるもの／止めるもの |
| --- | --- | --- |
| SD-50-01 | 同じMarkdownに印付きData定義表と無印の記録表 | 選択tei.authoring/v1だけが定義を読取り、無印の記録行をData宣言へ昇格しない |
| SD-50-02 | 同一Sourceへv0とv1の二Language選択 | 先勝ち・後勝ちしない曖昧拒否。旧構文の黙ったfallbackもしない |
| SD-50-03 | positiveのRelation追加、属性欠損、非Decimal | M1候補と既存Go／独立Expectedを分離照合し、実分岐削減までM2を認定しない |
| SD-50-04 | Operatorの意味Lawはnon-negative、実装だけnon-zero | 入力0の型／Call成功とLaw不適合を区別し、業務意味の受理を拒否する |
| SD-50-05 | Worldを変えずmanifest実装選択A→B→A | 古い生成Scenario Command・旧実装Pin・旧Grantを現在資格へ自動復活しない |
| SD-50-06 | 原RuleのAttributeのみ改変し、生成Go／Buildを旧版で実行 | 元Source→型付き意味→生成Go→実Builder入力の連鎖が不一致なら停止 |
| SD-50-07 | 説明文のみ改変／Generator実装のみ改版 | Source現行性・意味同値・Artifact再利用・Generator資格を個別に再判定 |
| SD-50-08 | Go内のRead先や正値比較だけを改変 | Go ASTの差分と原Rule／独立Expectedとの不整合を見つける。元Source Spanへ誤結合しない |
| SD-50-09 | Studio／Node View／SHOのread-only表から逆編集 | LossのないSource Slot・現在Revision・既存Writer/Grantがなければ書戻しを認めない |

この反証は#1180／#2514の既存Expectedへ割り当てる候補であり、この文書の追加だけで試験を実施したことにはならない。**最初のGo実装PacketはSD-50-03のM1 read-only候補、並行してSD-50-05のScenario Selection鮮度**。正式R2-Pの出典閉包は#4544／#2595、公開pure FunctionのR3は#4495／#1251、Stage1→Stage2の実Windows Studioは#2831／#4583で並行する。Data表のSyntaxとLanguageは#988／#1018／#2621、I2M位置照合は#1121／#1824、書戻しは#2497／#1124が担当する。

**この追補の資格**：現存Go／テストの到達点と未接続の境界を更新した設計・実装引継ぎ。新しいM1/M2の実装、Scenario Command鮮度修正、A〜Dの正式Build同一Attempt束縛、実Provider、Owner意味受理、Stage2 Desktopの新しい完了を主張しない。

<!-- tei-self-description-positive-baseline-and-source-disclosure-20261115 -->
## 51. 2026-11-15 自己記述への実装移管を、独立基線・原文消費・開示の三点から絞り込む

### 51.1 今回の実装はM2ではなく、M1/M2を判定するための独立基線である

第50節では自己記述からRequired Shape検査を生成する方式Cを第一候補とした。その前段として、現行validationgen.GeneratePositiveが受理するpositive一規則の**固定された期待形**をGoの focused 回帰として追加する。対象はinternal/semantic/validationgen/positive_shape_obligation_baseline_test.goのTestPositiveRuleShapeIndependentBaseline。正常な「Rule ID・単一Attribute・Relationなし・std.decimal」を固定し、ID欠損・Attribute欠損・余分なRelation・非対応Kind・型違い・未知型の六つを一因子ずつ拒否する。Go package名の不正はDSLの形ではなく、Target Lowering固有の条件として別の負例で拒否する。拒否した入力からGoを出力しないことも調べる。

この試験は、生成する検査器のExpectedを**既存Generatorから動的に作らない**ための基線である。現在のGoの正答をすべて受理済みの業務Lawとみなさず、後続のOwner評価に渡す。元Ruleの製品Reader・Source位置・生成Go実行・実Builder消費は既存の別試験が担当する。したがって、focused testがPASSしても**M0の説明／M1のDescriptor由来検査／M2のGo分岐置換は一つも新たに実装されたことにはならない**。新しい形の検査器に入る際は、この独立基線の正常・負例を使って比較し、Go手書きの該当一義務が本当に減ったかを確認する。

M2を急ぐあまり新しいGrammarや汎用Meta Interpreterを設けるのではなく、まず一つの義務を正確に移す。型やRelationの適合だけで、positiveという業務演算の結果・NULL／欠損のLaw・実Providerの取得完全性まで認めない。

### 51.2 最新mainで進んだR2-Pの「原文の実消費」を正しく位置付ける

第50節のR2-Pの説明時点から、mainのcmd/tei/cli_self_build_generated_rule_go_test.goはさらに前進した。コミット8c27de4e37では、選択したMarkdown原文の現行byteと同一LoadのSource Indexを照合し、生成Goと同じGo packageへsource.tei.mdをコピーする。Go標準のembedを通して**完成したCLIビルドの実Binaryがその原文byte列からSHA-256を計算して報告する**。説明文だけの変更でBuildPlan/Source Closureの指紋が変わる負例も加わった。以前の「生成Goだけがビルドされた」に据え置いて評価しない。

ただし、ここで観測したのは**試験内で選択した原文のコピーがGo packageに収録され、そのbyteを完成Binaryが持つこと**である。このコピーは元WorkspaceのReader/Generator選択証拠を正式なBuild Intent依存として自動受理したわけではなく、Generator自体の実装版やRuleとの意味適合を実Buildが再検証したわけでもない。特に、次を区別する。

| 問い | 現行の観測 | 残る資格 |
| --- | --- | --- |
| 元DSLが実選択されたか | Workspace.Load・選択Reader・Source Index・byte現行性 | 完全なManifest/Import閉包と選択の今の資格 |
| 原文byteがビルド成果物へ入ったか | テスト内の同一コピーとembed、実Binaryによるbyte Hash報告 | 実行対象が**その原文の意味を解釈・受理**したという主張 |
| Goの判断を誰が作ったか | GeneratePositiveの実出力・ASTでRead先と分岐を観測 | Generator実装の版・純粋な契約・Buildまでの選択済み出典 |
| 生成Ruleが公開利用されたか | Binary局所実行で判断を確認 | 正式Function Entry→選択実Provider→通常Consumer、現在Grant |

**「原文を内包する」「原文を解釈する」「原文から生成したコードを実使用する」は、三つの異なる事実**である。最初の一つだけで自己記述・自己構築の完成を主張しない。次の実装は、既存Build Intentのgo-package Definition Sourceを変更せず、Workspace相対の原文ID、Reader・Generatorの選択と実装資格、生成Go byte、Builderが読んだbyteの対応を一Attemptの既存証拠で接続することに絞る。

### 51.3 原文同梱は証拠の強化になる一方、公開してよいことの証明ではない

原文byteの埋込みは、**試験Fixtureの証拠**としては有効である。しかし本番の配布Artifactへ任意の*.tei.mdや添付・業務記録を無条件に含めると、Binaryの解析から非公開Sourceが読めてしまう。内包したデータが暗号化されていると仮定しない。SourceのSHA-256を示す場合も、識別子・組織情報・短い機密値などの公開適格性をHashだけで自動認定しない。

そのため当面は**テスト専用の小さな公開可能Fixture**を対象とし、本番配布、MCP／AI Harnessの利用可能情報、Studio／SHO表示、Pluginの別Host配信では、既存のDisclosure／Artifact公開契約を通す。原byteの同梱、byte Hashだけの出力、出典表示、非公開に保つことは別々の選択肢とする。必要な監査証拠を残すことと配布物へ原文を載せることを同じ実装義務にしない。新しいPolicy EngineやSource Storeの導入を正当化するものでもない。

### 51.4 進める順番と別系統の実証

1. **最小の独立基線**：本PRのpositive Shape負例をfocused Goで実行してから、Ownerが期待条件を確認する。試験コード自体はM1ではない。
2. **自己記述M1→M2**：既存の型付きRule／Source／InspectorからRequired Shape候補をread-onlyで投影し、一条件をデータ由来の検査処理として実生成・実呼出しへ移す。同じ条件の手書きGo分岐が削減され、負例が保たれたときだけM2。
3. **正式R2-P**：原文埋込みの実証に重ねて、Reader／Generatorの実選択と実装版、生成byte、Builder実消費byteの同一Attemptを束縛する。原文だけ同じで生成コードが別、または生成元が違うのに結果値だけ同じ、という反例を拒否する。
4. **選択変更の鮮度**：Operator実装のmanifest選択変更後の旧Scenarioコマンド拒否は、並行PR #5054と既存Scenario Ownerで検証する。本PRで同じGo修正を複製しない。実装IDの現在性、演算Law適合、Plugin実装byteのPin、現在Grantは依然として別。
5. **製品の出口**：PR #5042/#5052で生成Wails Studio PoC Bの通常・生成Windows WebView2 Jobが同一HEADで成功した成果を認める。一方**TEI自身がStage1の生成物を使ってStage2 Studioを再構築した実証**と、R3公開pure Functionの実Provider呼出しは別途P0とする。

今回の反証IDをSD-51-01（Shape単一不正のGo出力拒否）、SD-51-02（原文同梱・Generator不一致）、SD-51-03（原文の無断Disclosure）、SD-51-04（Operator旧選択実行）、SD-51-05（生成Windows PoC B成功をStage2再帰と誤認）として既存#1180／#2514へ引き渡す。#2620／#4359がM1/M2、#1121／#4544／#2595がR2-P、#988／#1018／#2600が実装選択、#1124／#1824が表示、#4495／#1251が実Provider、#2831／#4583がStage2のOwnerを維持する。

**今回の実装上限**：追加したGoは固定されたShapeの検査基線のみ。元Sourceをビルドする既存試験、Windowsの成功、Scenario鮮度改善をこのGoテストの成果に加算しない。M1/M2製品実装、Generator版の正式Build束縛、実Provider、現在Grant、Stage1→Stage2の再帰的Self-buildは未実証。

<!-- tei-self-description-validation-data-witness-20261115 -->
## 52. 2026-11-15 TEIでTEIの検査規則を記述する最小実験と、その意味上の限界

### 52.1 最初の自己記述資産を、現行製品Readerで読める形にする

第51節で独立Expectedを固定した後、次に確かめることを**「TEIが自分自身の検査規則の構造を、普段使うData表現で説明できるか」**へ絞る。初回は新Grammar、Role Interpreter、自己解釈Hostを作らない。既存の組込み言語 tei.authoring/v1、印付きMarkdown項目定義表、semantic.Data、Source Indexをそのまま使用する。

実装Fixtureは internal/workspace/testdata/tei-md-self-description/semantic/tei/validation-declaration.tei.md、Go回帰は internal/workspace/tei_md_self_description_test.go の TestTEIValidationDeclarationSelfDescriptionIsOnlyData とする。ここではRuleの**定義を記録するDataの形**として、規則ID／種類／対象属性を必須、対象関係を任意と記述する。実Workspace.LoadがReaderの選択と一つの定義領域を観測し、既存Validatorがそのsemantic.Dataを検査でき、各項目のSource位置に戻れることを確かめる。

| 何ができるか | 今回の実証で確認すること | そこからは言えないこと |
| --- | --- | --- |
| **自己記述D1：表現** | 自分の検査規則のメタデータの形を、TEIのData項目定義表で記述できる | TEI CoreのValidation型定義を正式に置換したこと |
| **通常のDataとしての解釈** | 選択Reader→既存semantic.Data→Validator／Source Indexが働く | 記述したDataが自動的にValidationのメタ契約として採用されたこと |
| **読取と表示** | 元Sourceの項目位置とCanonical IDを読み取り専用で追跡できる | Sourceの編集・開示・実行、独立Expectedへの自動昇格 |
| **制約の表現限界** | required=yes/noとTypeRefが記述できる | Relation指定禁止、positiveの厳密な0超過、Operator Law、NULL／欠損、時点・Grantを検査できること |

特に**「Relationが必須でない」と「Relationを指定してはいけない」は異なる**。現行Data表のrequired=noを禁止制約へ読み替えると、誤って不正なpositive Ruleを受理する。この違いを理由に初回から新しい否定制約DSLや汎用Meta Evaluatorを設けるのではなく、表で表現できる範囲と未表現の義務を別々に記録する。

また、自己記述したDataを**通常の業務Recordと混同しない**。そのData型の定義をLoadしただけでは、個々のRule宣言の実行時RecordやValidator実装は作られない。対象となるsemantic-validationやsemantic-capabilityが自動生成されていないことを負例にする。

### 52.2 二つの自己記述を一つの成熟度に足さない

本例の到達点は「TEI表層で自分自身のSchema相当の一部を宣言でき、既存Data Readerが扱える」ことである。先行するquantity_positiveは「独立Expectedで形を固定し、現行の手書きGeneratorが実Goの判断を出力できる」ことである。**別々の機能について別々の事実を示しただけ**であり、両者を組み合わせた「自己記述から実装生成済み」という評価はしない。

次の実装は、新Data表に独自の実行意味を足す前に、既存の標準Data／Facet／Validation／Operator表現のどれで、対象Attributeの必須性・Relation禁止・型解決の独立条件を記述できるかを確認する。未表現の条件をGo手書きに残す場合は、残した義務数と理由を記録する。いずれかの一条件をTEIで表現し、**その定義を実Readerが読み、その契約から検査コードが生成され、既存GeneratePositiveの重複するGo分岐が実際に消えた**場合だけ、その条件についてM2と認める。標準のデータ様式を表現するために、業務専門家へGoのstruct／func／型引数やGeneratorの内部構造を見せない。

### 52.3 次に再利用する三つの異質な反証

| 反証 | 一因子変更 | Ownerへ渡す問い |
| --- | --- | --- |
| SD-52-01 | Data表のrelationIdをoptionalにする | optionalがforbiddenへ誤変換されず、positiveのRelation禁止は未実装のまま表示できるか |
| SD-52-02 | 印なしの説明表を置く、または未選択Languageを使う | 文書の説明／定義／業務記録を混ぜず、選択Readerがない場合に黙って受理しないか |
| SD-52-03 | Self-description表のSourceを改版し、旧Index・旧生成Go・旧Commandを残す | Source改版／型付きMeaning／生成Artifact／実装選択の失効を分離できるか |
| SD-52-04 | Graphの多重Edge／組織の二時点関係／Operatorの変更を追加する | 一つのData表で表せない関係・粒度・Lawを無理に押し込んでいないか |

SD-52-01〜04は既存#1180/#2514の独立Expectedへ渡す候補とする。本例のfocused GoはData読込・出典・非Rule化だけを対象とし、これらのすべてを実行した証拠とはしない。Reader・Language版は#988/#1018/#2621、意味役割とMeta構造は#2620/#4359、Generatorの実置換は#1121、Builder消費は#4544/#2595、Studio／SHO／Node投影は#1124/#1824/#2497へ渡す。実Providerと非Plugin Studio Stage1→Stage2は従来どおり独立P0。

**今回の受入上限**：TEIのData表でTEI検査規則の一部を記述し、既存製品ReaderとSource Indexで扱う**小さな自己記述実験**。positive RuleのRequired Shapeをその表から自動検査する製品M1、Goの手書き分岐を置き換えたM2、実Plugin契約、実Provider、再帰的Studioセルフビルドは未達。表を収録したことも、CIの実行結果を確認するまではテストPASSを意味しない。

<!-- tei-self-description-obligation-path-witness-20261115 -->
## 53. 2026-11-15 自己記述した実装義務を、抽象経路と状態不変条件で検収する（横断統合）

### 53.1 自己記述の対象は「どのメソッドか」より「どの義務を果たしたか」

第48〜52節のD1／M0〜M4に対し、今回追加する中心概念は**実装義務の検収経路**である。TypeやRuleの定義をTEIで表現できても、実現方式が違えば呼出し先・生成関数名・Goファイル位置・実行方法が変わる。そのためテストの意味上の識別子にTargetメソッド名を使わない。基準とするのは**正規Subject（Kind＋Canonical ID）、義務の識別、前提、通過すべき意味上の境界、保持すべき不変条件、独立Expected、観測された実Attempt**である。

メソッド名やGo ASTの位置は、特定Targetで確認できた実装上の対応先として記録する。生成時に名前が変わっても意味上の対象を移動させず、一方で元Ruleと違うRead先を生成した場合は対象の対応が破綻したと判断する。Graph Node／Edgeは同名であっても occurrence identityを保持し、Node Viewの表示IDをCanonical Subjectと同じものにしない。業務OperationのIDと、その一回のInvocation／Build Attemptも同一視しない。

この検収の最初の表は既存#1180／#2514のIndependent Expected、Source Index、Scenario／Operation／Build証拠を**一問に合わせて参照する一時的な試験仕様**とする。新しいPath DSL、Core Test ID型、汎用Trace Engine、第二のExpected Registryを導入しない。必要な経路が現製品で観測できない場合は、その辺を未観測として残す。

### 53.2 経路の三つの問いを別々に検査する

| 検査する問い | 具体的な意味 | 誤認・未成立時の扱い |
| --- | --- | --- |
| **静的な接続** | 明示選択したSourceから型付きRule／Operator／Portを解決し、要求と保証が適合するか | 同名・同型だけで接続しない。Schema・Cardinality・粒度・NULL／Unknown・Read Scopeを別に照合 |
| **実際の通過** | 選んだ直接解釈P、コード生成G、Provider委譲Dの経路で、所定の実装／Builder／Consumerが呼び出されたか | 値が一致しても選択A／実Call B、生成したが未Build、未選択Adapterを拒否する |
| **通過中の不変条件** | Subject、入力Snapshot／時点、必要なRead Footprint、評価Law、作用の有無、開示Scopeが指定どおり保持されたか | 余分なRead、partialを完全とする変換、Data EdgeをTriggerへ読み替える変換、旧資格の復活を拒否する |

「必ず通る抽象経路」は固定のGo呼出し階層ではなく、**用途に応じた意味上の経由点の集合と順序制約**と定義する。たとえばPは選択済みTyped Rule→現行Evaluator→結果・Read観測、Gは同じTyped Rule→選択Generator→生成byte→Builder実入力→完成Binary→結果・Read観測でよい。両方式が同じメソッドや同じ中間ファイルを通る必要はない。順序を求めない依存Graphと、順序を要求するProcess／Effectを同じEdgeとして扱わない。

### 53.3 最初の一例：positive RuleのP経路とG経路

最初の検収対象は sales.order_line.quantity_positive 一規則だけとする。既存PR #5073／#5087の直接Evaluatorと生成Go Binaryの比較、および#5009／#5056の通常CLI／生成Go配置byteの実証を再利用する。新しく比較するのは、**同じ評価対象を選択した後に、どの抽象経路を実際に通ったかという証拠**であり、既存の結果一致テストを複製しない。

| 項目 | 固定するもの |
| --- | --- |
| 意味上の対象 | semantic-validation の正規ID、対応するSource occurrence、選択Reader／Source Revision |
| 前提 | Attributeの解決型はstd.decimal、Relationなし、選択済みRuleのShape適合、入力の取得状態が明示されている |
| Pの経路 | 製品Load→型付きValidation→既存validationeval.Evaluate→Result／Number Read観測 |
| Gの経路 | 同じ型付きValidation→GeneratePositive→生成Go実byte→既存tei self-build→実Binary→Result／Number Read観測 |
| 共有の不変条件 | 同じRule／入力Snapshot、評価対象Attribute、Read一回、Relation Readなし、NULL／未取得をfalseとしない、判定以外のEffectなし |
| 独立Expected | 正値ならsatisfied、ゼロ／負値ならnot-satisfied、NULL／未取得はそれぞれ評価不能・失敗として区別する |
| 証拠上限 | 現存するP/G比較は局所試験・論理Read／限定CLI Build。正式R2-P全閉包、実Provider、現在Grant、Stage1→Stage2は別の受入 |

この一RuleでPとGの結果が等しくても、**実現方式の選択A→実際の使用B**を検出する試験は別に必要である。実装方式は業務意味の正本に埋めず、Target／配布／選択構成から決める。既存のRule評価を使えば済む場面では生成を省略できるが、生成が必要な義務やTEI Studioセルフビルドまで省略できたと認定しない。第48〜52節で第一候補とした**M2の生成検査一箇所置換**は引き続き実装課題とする。将来、同じ義務の手書きGoが選択済み汎用Evaluatorへの実束縛で不要になった場合も、削除した分岐と実利用の証拠を示せる範囲だけ別方式の置換候補として検討する。

### 53.4 型付きPlugin接続を通る場合は、Mappingそのものの義務を検査する

他チャットのPlugin配線では、複合型を丸ごと受け渡す方法、必要Fieldだけ接続する方法、明示Adapterで変換する方法を、標準Data／Mappingの**受渡し粒度と変換方式の別軸**として整理した（PR #5101）。Node Viewの全体Port展開・折畳みは同じMappingの異なる表示であり、実配線の書換えではない。

抽象経路検査は、**PortのShape→Mappingの対応先→Adapterの選択／実Call→Consumerが読んだ値と範囲**を別の観測点とする。WholeとChildの二重Binding、必須Field欠損、非公開Fieldの漏洩、Collection/GraphのLoss、単位・精度／NULL・Unknownの暗黙変換を負例にする。純粋Adapterの評価成功は、Effectfulな外部Providerの実呼出しや現在Grantとは別資格である。初回は#5101のT0／T1 read-only契約検査を再利用し、今回新しいPort Runtimeを要求しない。

### 53.5 Source・Designer・Resource・Generator・生成物を、拡張子ではなく所有責務で分ける

Visual Studio/.NETのSource／Designer／Resource／Generated Source分離から採るのは、**編集の正本、表示用の投影、外部資源、生成規則、生成出力、案件固有の拡張、配布Artifactを混同しない**という原則である。TEIの標準拡張子を増やすことや、.NETのDesignerファイル方式を採用する決定ではない。

| 役割 | TEIでの扱い | 検収上の禁止事項 |
| --- | --- | --- |
| **Authoritative Source** | 既存 .tei／*.tei.md と選択Language／Source Index、元byte | 説明文・図の表示だけで意味を受理しない |
| **Designer／Projection** | Studio／SHO／Node Viewが既存Meaning・Sourceを用途別に表示 | Lossのある表示を原Sourceへ無条件に逆編集しない |
| **Resource／Asset** | Targetが必要とする静的AssetとDisclosure、版・実消費 | 原文埋込みと公開許可を同一視しない |
| **Generator Definition** | 既存のGenerator実装・契約版・選択をOwnerが管理 | 実際に使用した生成器と生成Goの出典が未接続でも成功にしない |
| **Generated Source／Build Artifact** | 既存生成出力・Build Intent・実Builder入力・Artifactを段階別に照合 | 生成ファイルを手編集の正本にせず、旧Artifactを現行とみなさない |
| **Custom Extension** | 既存Plugin／Hook／Adapterの明示契約・実選択で接続 | 再生成時に任意の後書き修正や無許可Effectを注入しない |

生成AIに任せるのも、入力・型・Target・Extension Point・独立Expectedが固定された**閉じた定型的な実装課題**に限る。これはPR #5070の図表実現方式・Hook・Skillと整合させる対象であり、同PRがまだmainへ統合されていない場合にその提案を採用済み契約とみなさない。

### 53.6 実証順、反証、終了条件

| ID | 意図した一因子変更 | 求める判断 |
| --- | --- | --- |
| SD-53-01 | 同じRule／入力でPとGだけを切替 | 結果・Read数・NULL／Errorの保証を比較し、通った実経路は別に観測する |
| SD-53-02 | Gを選択したがPを呼ぶ、またはその逆 | 結果が一致しても選択と実Calledの不一致を拒否する |
| SD-53-03 | 生成GoのFunction名だけ変更しRule ID・判断は保持 | Target名変更を新しい業務Ruleとしない。実Entry連携の破損は別に検出する |
| SD-53-04 | G経路の生成Goだけ旧byte／別Read先へ差替え | 結果値が偶然同じでもSource・Generator・Builderの出典不一致を拒否する |
| SD-53-05 | 型付きPortをWhole→Field Mappingへ変更 | Required／Disclosure／Multiplicity／Snapshotの保証を欠落・二重割当てさせない |
| SD-53-06 | DataからTriggerへ図のEdgeを変更 | 静的な配線適格と実行因果・Grant・Effectの追加義務を区別する |
| SD-53-07 | 同じ意味を保つ原Markdown説明変更／Generator版更新 | Source・意味・実装資格・Artifact再利用可否を別判定。A→B→Aで旧受理を復活させない |
| SD-53-08 | 同じメソッド名の別Target／同名二Node・多重Edge | Target Symbol／表示ラベル一致で別Subject・別Occurrenceを混同しない |
| SD-53-09 | Assetや元DSLをBinaryへ同梱し別Consumerへ配布 | byte内包と実際の使用・Disclosure・現在Grantを別検収する |

**実装順**：第一Packetは既存Rule比較試験からSubject／入力／PとGの論理Read・実観測を一問の表へ集約し、SD-53-02の選択と実使用不一致を負例にする。第二Packetは#5097の自己記述Data Fixtureが独立CIで受理された後にだけ、そこで記述されたShapeとpositiveのRequired Shapeを比較する。required=noをRelation禁止と見なさず、生成された検査一義務で実際の手書き分岐を削除して初めてM2へ進む。第三Packetは既存R2-P／R3とStudio Stage1→Stage2の別P0を結ぶ。

独立Expectedは#1180／#2514、Source/Languageは#988／#2621、Rule／Generatorは#1121／#4544、Port／Pluginは#951／#1223、実Builderは#2595、実Providerは#4495、UI編集は#2497／#1124、Windows Stage2は#2831／#4583へ渡す。**今回の状態は設計・引継ぎのみ**。新しい実経路検査、M1/M2実置換、型付きPort Runtime、正式R2-P全閉包、実Provider、Stage2再帰実行をこの文書追記で完成としない。

<!-- tei-self-description-symbol-independent-obligation-witness-20261115 -->
## 54. 2026-11-15 生成関数名が変わっても、自己記述した義務の同一性を保つ

### 54.1 設計上の識別子と、Target上の呼出し名を分けて実測する

第53節では、テストの対象をGoのメソッド名ではなく、Subject・実装義務・前提・抽象経路・状態不変条件・独立Expectedで特定する方針を定めた。これを既存の製品Readerと生成Go Binaryで反証可能にする。対象は `organization.transfer_request.allocation_positive`、元Sourceは印付きData項目定義表と隣接Ruleを含む `tei.authoring/v1` の同一Workspaceである。

現在のmainの `TestMarkedDataTableRuleRealGoAndEvaluatorReadParity`（PR #5118）は、型付きRuleをP（既存Evaluator）とG（生成Go Binary）で評価し、結果だけでなく実Read先・回数を照合している。また、生成Goが別Attributeを読んで**結果だけ同じになる反例**も既にある。今回の差分は、この試験にもう一つ、**生成Goの関数名だけを変更する正例**を加える。元Rule IDと判断、対象Attribute、Read一回、入力と独立Expectedは一切変更しない。

| Go側の実現 | 意図した違い | 独立に確かめること |
| --- | --- | --- |
| `EvaluateSelected` | 現行Generatorの出力 | 選択済みRule、対象Attributeへの一回のRead、入力別の結果・エラー |
| `EvaluateRenamed` | Targetの関数名だけ異なる | Ruleの意味ID・Read先・結果は同じ。関数名変更だけで新しいRuleにしない |
| `EvaluateMisbound` | 関数名とRead先が異なる | 入力値と結果が一致しても、異なるAttributeを読んだ実装は不適合 |

同じ六入力（正値・ゼロ・負値・負のゼロ・NULL・未取得）を別Processの実Binaryに与える。独立Expectedの下で三つの実現それぞれの結果／Error／Read先／回数を記録する。ただし、この試験は**手書きのTest Driverが三つのGo関数を明示的に呼び分ける**ものであり、製品がP/G/Dを選択するRuntime機構や自動的な実経路Traceを実装したわけではない。関数名を変えた際に実Entryを正しく結線し直すことは依然として必要で、呼出し名を実行上不要とする趣旨ではない。

### 54.2 「同じ意味」を、観測同値・出典同値・利用資格に分ける

| 検収軸 | 今回の局所試験が直接示すもの | 別に確かめる必要があるもの |
| --- | --- | --- |
| **意味上の対象** | 元Rule ID／Source occurrence、型付きAttribute、同じLaw | 別Source・別業務Contextの同名Ruleを同一Subjectとしない |
| **観測された振舞い** | Result・Error・一回のNumber ReadとそのID。名前だけ変更した正例／誤Read負例 | 物理DB Read、取得完全性、複数Provider・Effectを含む経路 |
| **生成とビルド** | テスト用Go packageを実コンパイルし、三関数を同じ別Processで実行 | 選択済みBuilder・正式Build Intent・Artifactを一Attemptで閉じたR2-P |
| **現在の資格** | 同条件の独立Expectedに照らした局所的な判断 | Reader／Generator版、実装選択、Source Revision、Owner受理、現在Grant、公開適格性 |

PR #5056の生成Go配置前byte不一致拒否に加え、PR #5109がmainに取り込んだのは、**BuildPlan解決後に生成Goのbyteが変更されたら、通常の `tei self-build` が旧Planでの構築を拒否し、Artifactを残さない**という別の反例である。生成関数名が変わっても判断が同じという今回の局所正例は、同じBinaryやArtifactを流用してよいという許可にはならない。Target名の変更はGoの生成byteを変えるため、Build側のSource／Artifact資格は別に再照合する。

こうして「意味の同一性」「実Readの同一性」「Builderが消費したbyteの同一性」「現在使える資格」は互いに独立した検収対象とする。メソッド名や生成ファイル名はTarget上のLocatorであり、意味IDや独立Expectedの正本にはしない。

### 54.3 次の自己記述M1／M2へ持ち込む具体的な境界

自己記述したValidation宣言のData表は、Rule ID・Kind・Attribute IDなど**定義情報の形**を表す。表を読めても、`positive`の禁止Relation、厳密な0超過、評価不能と不合格の区別までは自動検査されない。特に `relationId` の `required=no` は「指定不要」であり「指定禁止」ではない。

まず、(a) 現行 `GeneratePositive` の独立Shape基線、(b) TEIで読んだ定義情報、(c) 実Readerが選択した型付きRuleを、**どの義務が記述可能／未表現／未検査なのか**で対応付ける。次に一つの義務について、Data／Rule／Facetなど既存の意味モデルを用いた検査器を実生成・実呼出しし、旧Goの重複分岐を製品経路から削除する。生成ファイルを作っただけ、あるいは試験Driver内だけで評価しただけではM2としない。初回の自己記述FixtureとGo回帰はPR #5097で別途審査中であり、本節では受理済みの製品機能として数えない。

他チャットの「抽象経路を所定の状態のまま通るか」という検査には、今回の三関数の観測を**局所的なP/G経路の実証部品**として渡す。実現方式の選択と実Callの不一致（SD-53-02）、Owner承認済みのLaw、実Provider、Studio Stage1→Stage2は、証拠が揃った段階で独立した実装Packetとする。選択機構をテストのためだけに第二Runtimeとして作らない。

### 54.4 今回の完了条件と作業引渡し

1. **このPRのGo回帰**：実際に生成したGoの関数名変更だけでは同じRuleのResult／Readが変わらず、誤Readした別実装は結果が同じでも区別できること。Focused Go／exact HEAD CIで検証する。
2. **M1→M2**：PR #5097のReader回帰は独立して確定させ、現行positive Shape基線と照合。既存Meaningから検査一義務を実生成し、実使用・旧Go一分岐削除まで進める。最優先の実装Ownerは#2620／#1121／#1180／#2514。
3. **R2-P／実装選択**：#5109のPlan後Source変更拒否を足場に、Reader／Generatorの選択・Source現行性を正式Builderの実入力まで接続する。Operatorの旧生成Scenario Command失効は並行PR #5114のexact HEADで別検収し、本PRで重複実装しない。
4. **製品出口**：通常CLI→実Providerの選択・呼出しと、TEI自身が生成したStudio Stage1からのStage2 Windows再構築は、いずれも独立したP0を維持する。

**この変更の上限**：既存試験への局所的なGo正例の追加と、自己記述への受入境界の反映。正式なRuntime実現方式選択、Targetをまたぐ一般的な意味同値、M1／M2手書き実装置換、R2-P全出典閉包、R3実Provider、Stage2再帰セルフビルドを実証したものではない。

> **後続 main による状態更新(2026-12-07)**: 本文が名指す次の Go ソースパスは、本文を書いた後に削除または改名され、現在の main には存在しない。本文の主張は書いた時点の事実として残す。読者がこれらのファイルを開こうとしても見つからない。
>

> - `internal/appgen/generator.go`
> - `internal/appgen/model.go`

<!-- STALE-CITATION-NOTE-2026-12-07 -->

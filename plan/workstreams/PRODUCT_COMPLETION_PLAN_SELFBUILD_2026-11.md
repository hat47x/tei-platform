# CLIを起点とするTEIセルフビルドとPluginの段階的な自己構築

このファイルは [理想の利用像を製品の受入へつなぐ計画](PRODUCT_COMPLETION_PLAN.md) の一部です。状態・作業と評価の入口・関連する正本は、その入口を正とします。

## CLIを起点とするTEIセルフビルドとPluginの段階的な自己構築（2026年11月14日）

TEIのセルフビルドは、最終的にはTEI Studio Desktopを含むTEI開発基盤自身をTEIで構築することを目指す。ただし**最初の実証にStudioの画面は必要ない**。既存のTEI CLIを起点として、TEIの定義から次の世代のCLIと小さなPluginを生成し、生成されたCLI自身が同じ仕事を続けられるかを先に確かめる。MCPは同じ型付き操作へ接続する別の入口として利用できるが、MCP Serverの完成をセルフビルドの必須条件にはしない。DesktopのStage1→Stage2と実WebView2は、このHeadlessな実証で得た証拠を引き継いで後から接続する。

**Goで書いた既存関数を呼び出すだけの`*.tei.md`は、セルフビルドの成功例とは数えない。** TEI定義に書いた条件や関係が、図表を含む意味モデルとして読まれ、実Goコードや設定へ生成され、成果物の振る舞いを変えることが必要である。手書きGoは当面のSeed、Target依存部品、複雑な計算の実装として許容し、TEIが担う部分と委譲する部分を明示する。Plugin自身についても同じ基準で実装範囲を広げ、定義を簡素化できたかを継続的に確かめる。

### 最初に通す五つの工程

| 工程 | 行うこと | 検収すること |
| --- | --- | --- |
| **SB-0 固定Seed** | 現行Go製TEI CLIを起点として、Source、Target、Builder、依存の版と入力を固定 | 既存Plugin Buildの正常・拒否テストを維持。非PluginのCLI／Studioを架空Plugin IDへ押し込まない |
| **SB-1 意味のある定義** | 一つのread-only Inspectorまたは純粋変換Pluginを選び、`*.tei.md`に処理・関係の**図**と、入力・出力・分岐・制約の**表または構造化宣言**を置く | 図のNode／Edge、表の項目、Source occurrence、意味候補、受理済み意味を対応付ける。未実装の正式DSL文法を捏造しない |
| **SB-2 実コード生成** | 同じ定義から必要なGoコードと契約情報を生成し、実CLIで読み・検査・実行する。TEI側の条件を変更したとき実際の生成内容・結果が変わる一例を作る | 実コンパイル入力と生成SourceのRole／Digest、選択したProviderの実Call、独立Expected。委譲用ラッパーだけなら未達 |
| **SB-3 CLI再入とPlugin自己構築** | SeedがStage1 CLIを生成し、その**Stage1実Process**がStage2 CLIを生成する。同じ仕組みで少なくとも一つのPluginをTEIから生成してCLIへ組み込み、実呼出しする | 親子Build Attempt、実Child・Toolchain・入力Byte・成果物・Entry／実Consumerの関係。Stage0が別々に二回Buildしたものを自己再構築と数えない |
| **SB-4 Studioへ展開** | 検証済みSource／Operation／PluginをStudioと生成Windows Desktopから使用する | 同じ意味と各Targetの実Artifact／実Consumerを照合。WebView2のB0成功をStage1→Stage2の自己再構築へ自動昇格しない |

最初から大きなDSL処理系を作らず、既存Markdown・Markdown表・Mermaid（必要に応じてGraphviz）・標準データ構造・Language／Operator／Target Generatorの機能をできるだけ使う。図の座標や説明文を実行意味の第二正本にはしない。外部で実装する部品はTEI側に型付きInput／Output／Effect／Failure／Provider契約とTODO／Mockを持たせるが、Mock成功と実Provider成功は区別する。Coreに新しい共通Runner、第二Resolver、専用Hostを増やさない。

### 同じ宣言を実現する方式は、生成Goと既存の汎用Operatorから選ぶ（2026年11月15日）

**TEI定義を実際の動作へ変換する手段は、コード生成だけではない。** 標準Graphの出辺列挙、表の型付き変換、既存Ruleの評価など、受理された意味・型・パラメータを既存の汎用Operatorが実行できる場合、Modelを入力としてそのOperatorを呼べば、用途ごとのGoソース生成・コンパイルを省ける。ただし、宣言の構文を読めたことと、正しいパラメータを渡して製品の実Operatorが動いたことは別の資格である。Targetに該当Operatorが存在しなければ、新Engineを自動生成したことにせず、Target向けGo生成／明示委譲／unsupportedから選ぶ。

SB-2の**実コード生成**はセルフビルドにおける独立した必須の実証対象として維持する。一方、通常のアプリ生成では「生成G」「既存汎用Operatorによるパラメータ実行P」「外部コード委譲D」を、対象の機能上の義務ごとに区分する。Pで意味ある処理ができたことはTEIの機能対応範囲へ数えてよいが、**生成した実装の比率やPlugin自身の自己構築率には加算しない**。GとPは同じSource／型付きMeaning／独立Expectedで比較し、PはBinary不変のパラメータ改版、Gは生成Go・実Builder・Artifactの改版をそれぞれ実際に観測する。更新・再Buildの時間、性能、保守負担、Target適合と失効範囲を測り、一律にGを選ばない。

最初の比較は、mainに限定実装がある`sales.order_line.quantity_positive`について、`GeneratePositive`で生成するGと既存`validationeval`系で型付きValidationを実行するPを同じ5入力（正値、0、負値、NULL、欠損）で対照する。これは**今後の比較計画**であり、Pの製品実CallとG/Pの同一Attempt E2Eを実証済みとは扱わない。Node/Edge/PortのGraph汎用関数は別の候補であり、正式Reader／実Operatorが未対応ならunsupportedを維持する。方式別の受入条件とGP-01〜06は[宣言的構文・Node表現の設計§27](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)を正本とする。

**実装順は変更しない**：第一にRuleの生成Goを正式R2-P Builderへ接続し、並行して通常CLI実ProviderのR3と非Plugin Studio Stage1→Stage2を進める。P/Gの比較は既存Operator／Build／Scenario／Expectedの実装Ownerへ渡し、第二Runner・Host・Registryを追加しない。

### 最初の実装PRを、一つのGraph／Ruleから始める

S0〜S4を一度に実装しない。**固定6入力に対するGraph/RuleのGo生成と別Process実行は限定Referenceとしてmainで実証済み**である。次の製品コードPRはS0の正式なSource選択・Reader・Source Index接続に絞り、製品Meaningからの生成（S1）、選択Plugin実呼出し（S2）、Stage再構築と定義変更による再生成（S3/S4）は同じFixtureで別に検証する。

最初に固定する例は、**同じ表示名を持つNode `n-1` と `n-2`、`n-1 → n-2`のEdge `e-1` と `e-2`、Edge IDの重複を拒否する検査規則**である。初期のAuthoringでは**Markdown表を関係の定義元とし、MermaidをGitHubでも読める導出図**とする。Graphviz等の別表層は後続の対応範囲とし、Role／Identity／向き／多重性／規則のうち実装上意味を持つ部分を、実Readerがどこから取得したか追跡する。架空のTEI構文はここでは定めない。

| 固定する対照 | 独立Expectedと合格の上限 |
| --- | --- |
| 元の定義：Nodeは2件、同じ向きの別ID Edgeは2件 | 生成処理でNode IDを区別し、両Edgeを保持した検査／参照結果を返す。**Node名や端点だけで重複排除しない**。書き出しただけの静的JSONではなく、定義から生成した検証／選択ロジックが動いたことを確認する |
| `e-2`の向きだけを逆にする | 実生成コードの該当判断・実Plugin出力が変わり、正方向のEdgeは1件、逆方向は1件になる。外部の固定Go処理へ全部委譲していれば不合格 |
| `e-2`のIDを`e-1`と重複させる | Reader／Validator／生成された規則の担当境界を明示したうえで、実行前または実検査時に不適格を報告する。誤ったGraphを「Edge 1件」として黙って正規化しない |
| Mermaidの配置や文書説明だけを変える | Source byte／表示の変更は残す。意味上のGraphと生成すべきロジックが同じなら、その範囲を不要に再Buildしない。ただしCache／Evidenceの再利用資格は別に判定する |
| Stage1が生成したPluginを次Stageの実Buildへ渡す | Stage1実Process ID／Input closure／選択Builder／生成Artifact／Stage2での実Plugin Callを照合する。**Seedが二回Buildしただけでは達成としない** |

**限定的なGraph／Rule→Go生成実証**：[reference/tei-md-graph-reader](../../reference/tei-md-graph-reader/README.md) では、6入力のMarkdown表からNode/Edgeと明示したRule候補を読み、元byte位置と重複IDを検査する。生成器はRuleの「起点／終点」を実Goの条件式へ展開し、**別Processでコンパイル・実行した結果**を独立Expected候補と比較する。Edge反転とRule条件変更は生成Goが変わり、MermaidのLR/TB変更だけなら生成Goが一致する。ただし、これは**製品外のReferenceコード生成**であって、受理済みTEI Meaningに基づく製品Generator、選択済みPlugin/Providerの実Call、通常CLI Consumerを証明しない。正式`*.tei.md` Reader・Language Plugin/Role/Owner意味受理は未接続で、現行`TEI_MD_PARSER_UNBOUND`を維持する。

**同じ生成成果物への実行時要求（限定検証）**：前記Referenceの生成Goに、従来の全件JSONに加え`-node`で一Nodeを選ぶ入力を追加した。有効な各Fixtureを一度だけコンパイルし、**同一BinaryのSHA-256を固定したまま**全件・二Node・未知Node・明示空ID二方式・余分な引数・候補指紋の単独照会・Nodeと指紋の同時要求拒否の9通りを実行する。選択Nodeの結果は独立Expectedと照合し、未知Node、明示空ID、余分な引数は非ゼロ終了で拒否する。**Node指定なしの全件取得**と、空文字列を指定した要求の区別を保つ。これはS1の**実行時入力に応じた生成処理の局所証拠**であり、製品`tei` CLIが実Providerを選択・呼出したS2の証拠、Stage1によるStage2再BuildのS3の証拠には加算しない。次のP0は既存#4495/#1251/#951の**同じ選択Providerを実CLIと別Consumerで呼ぶ経路**であり、新しいRunnerや独立Hostは設けない。

**生成Artifactと候補構造の対応を確認する補助証拠**：Graph／Rule限定Referenceに、Node ID・Edge ID／向き・Rule条件だけを正規化した`CandidateShapeFingerprint`を追加する。生成Binaryの`-candidate-shape`から同じ値を取得し、基準とMermaid配置変更は一致、Edge向きとRule条件の変更では異なることを回帰で確認する。**Raw Source SHA-256／候補構造指紋／実Binary SHA-256は別の指標**である。いずれの一致も受理済みMeaning、現在のProvider/Grant、実Build入力閉包・Owner受理の代用品にはしない。Referenceの実行時要求を製品`tei` CLIの新たな公開コマンドとして追加するものでもない。実ProviderやStage2のP0は維持する。

**指紋の自己申告を信用しない反例**：生成GoのEdge判定だけを事後差替えしても、Binary内に埋めた`-candidate-shape`の報告値は元のままにできる。両Binaryの実出力と実byte SHA-256は別であることをGo負例で検査する。S1のReference構造指紋は、**実Builderが消費した生成Source memberのbyte／外部で確認した実Artifact／実Consumerが実行した処理**を代替しない。B1〜B3では#4583/#2831の既存Build Intent・ArtifactSet・同一Attempt証拠で選択と実現の差を照合し、自己申告と一致しただけのStage2再入をPASSとしない。

**固定した入力と期待結果**：[testdata/tei-md-graph](../../testdata/tei-md-graph/README.md)に、基準、`e-2`反転、Mermaidのレイアウト変更、Edge ID重複、表と導出図の不一致に、規則の起点→終点切替を加えた**6例**を通常の`*.tei.md`で置き、Graph出辺と生成コードの実行結果の期待値を別の`independent-expected.candidate.json`に記録した。これらは**既存#1180/#2514に採用を引き渡す候補**であり、`*.tei.md`を実Loaderが読めるという意味ではない。管理Source Rootの未対応Guard `TEI_MD_PARSER_UNBOUND`はReaderが正式に接続されるまで維持する。最初の技術課題は、選択した表・Fenceの元byte位置を保存し、Role／意味IDに結び付けること。MermaidのN1/N2やEdgeラベルを実Relation IDへ黙って昇格させない。

**実装担当へ渡す受入票**：最初に「Edge同一性の保持」「重複IDの拒否」「方向別の抽出」など対象の機能上の義務を固定する。義務ごとに、(a) TEIのどのSource/Ruleが実装を規定したか、(b) 生成したGoのどこが挙動を担うか、(c) 外部Goが担当する境界、(d) 実Builderが読み込んだByteとArtifact、(e) 選択Pluginの実Callと独立Expected、(f) 定義変更前後の手修正・重複記述・再検証作業を記録する。**未観測の項目は未達とし、比率の分母を試験後に縮めない**。

最初のプルリクエストで`*.tei.md`が正式にLoadできなければ、結果をunsupportedと明示し、#2621/#4359の**既存Reader/Source索引を通る最小対応**だけを追加する。旧`*.tei`や手動変換を使うReference経路は分けて記録する。文法全体、Studio GUI、汎用Graph Compiler、DB Provider、独立Hostを初回の完成条件に加えない。


### 最新の実コードを踏まえたGraph定義の製品接続条件（2026年11月15日）

**検証済みの範囲を更新する**：[main #4709](https://github.com/hat47x/tei-platform/pull/4709)のGraph/Rule固定6入力、[main #4722](https://github.com/hat47x/tei-platform/pull/4722)の元byte位置付きReaderに加え、[main #4729](https://github.com/hat47x/tei-platform/pull/4729)で**明示的なMarkdown規則表→実Go条件分岐生成→別Go Process実行→独立Expected候補との比較**が成立した。Edgeの方向、Ruleの「起点／終点」切替では生成Goの処理と結果が変わり、Mermaidの配置変更では意味上の生成Goが変わらない。これはReferenceの実成果だが、規則表の日本語見出しは正式な日本語DSLの採用ではない。製品の`internal/workspace/loader.go`は引き続き未選択`*.tei.md`を`TEI_MD_PARSER_UNBOUND`で拒否しており、**製品Meaning/Target Generator/Plugin/通常CLI/Studioへの接続は別作業**である。

<!-- tei-product-generated-rule-ci-admission-20261115 -->
**限定実装の到達点とCIの現在性（2026-11-15）**：[main #4729](https://github.com/hat47x/tei-platform/pull/4729)のGraph/Rule→実Go分岐生成→別Process実行と、[main #4733](https://github.com/hat47x/tei-platform/pull/4733)の同一生成Binaryへ実行時Nodeを渡す試験は、正式`*.tei.md` Readerや製品Pluginの受理とは別の**限定Reference成果**である。#4733当時の全体CI失敗について、SQLの古いOpaqueテストは[main #4741](https://github.com/hat47x/tei-platform/pull/4741)、Graph生成試験のgofmtは[main #4742](https://github.com/hat47x/tei-platform/pull/4742)で修正済みとなった。#4742では既存Source IndexのRaw-byte/Spanを照合するReference試験も追加されているが、`workspace.Load`へ新形式を正式に接続した証拠ではない。

残る`SeverityUnsupported`の古い語彙TODOは、[旧PR #4449](https://github.com/hat47x/tei-platform/pull/4449)の広範なPostgreSQL実行試験・Query語彙テスト計画と重なる。このため最新mainで未変更の**当該一行だけ**を暫定的に解消する[後継PR #4743](https://github.com/hat47x/tei-platform/pull/4743)を作成し、競合した[#4736](https://github.com/hat47x/tei-platform/pull/4736)は二重マージ防止のため未マージで閉じた。#4449の本来の実PG/語彙検収は省略せず、後続のmain追随時に同じ行を再適用しない。**#4743のexact HEAD CIとmain統合は現時点で未確認**。旧#4736ではRepository Healthが成功してもWindows WebView2 smokeが接続拒否・タイムアウトで失敗しており、これは別のDesktop実機資格として[#4583](https://github.com/hat47x/tei-platform/issues/4583)・[#4635](https://github.com/hat47x/tei-platform/issues/4635)へ引き渡す。製品Reader／Meaning／実Provider／Stage1→Stage2の未接続は以上のCI修復とは独立して残る。

#### 定義変更と実行時入力を別々に検証する（#4733反映）

[main統合済み#4733](https://github.com/hat47x/tei-platform/pull/4733)は、#4729のGraph/Rule→実Go生成をもう一段進めた。**一度だけビルドした同じ生成Binary**に実行時Node IDを渡し、Nodeごとの出辺/入辺結果を独立Expected候補で確認する。引数なしは全Nodeの出力、既知NodeはそのNodeの結果、未知Node・明示空ID・余分な位置引数は非ゼロ終了として区別し、試行前後のBinary SHA-256が変わらないことを検査している。これは「生成したコードに実行時入力が効く」限定的な実証であり、製品Function InvocationやPlugin実Call、業務上の認可を示すものではない。

ここで**Sourceを変更すること**と**生成済みFunctionへ入力を渡すこと**を混同しない。前者はSource/Meaning/Generator/Artifactの再検証資格、後者は実Invokeの型・値・結果・失敗の資格として扱う。最初の実装PRでは既存Fixtureに次の直交比較を追加できるよう、検証票を残す。

| 一つだけ変更するもの | 生成と実行の期待 | 不適格な省略・推論 |
| --- | --- | --- |
| **GraphのEdge方向／Rule条件** | 受理済みMeaningの変更なら生成処理に反映し、再生成Goと独立Expectedの差を確認 | 以前のBinaryで結果が出たから新Sourceにも適合すると推測 |
| **実行時Node ID** | 同一Binary・同一Source/Meaningのまま、選択したNodeの結果を返す | Node選択のたびにコード再生成・再ビルドする、入力を固定JSONへ置き換える |
| **Node IDの省略／明示空／未知／既知だがEdge 0本** | 省略＝契約で定めた全件、明示空・未知＝失敗、既知で該当Edge 0本＝正常空配列を別扱い | 入力誤りを正常0件に変換、無指定を空文字指定として扱う |
| **Mermaidの表示配置のみ** | 元Sourceの変更は記録しつつ、意味不変なら生成Goは同byteであることを比較 | Source再確認をせず旧Evidenceを無条件再利用、図のラベルを意味IDへ昇格 |
| **選択Plugin/Target/Host/Consumer** | 同じRuleでも選択・同梱・Load・Invoke・現在Grant・実Consumerを別証拠で検査 | 参照BinaryのSHA-256不変や出力一致を実Providerの呼出し証拠にする |

**Readerの負例もGraphとRuleを一緒に扱う。** [main統合 #4725](https://github.com/hat47x/tei-platform/pull/4725)は、限定ReferenceのGraph表だけでなく、**Rule表の抽出にも共通のFence判定を利用する修正と負例**を提案している。バッククォート/チルダ、長いFence、インデントコードの例示表を実Ruleとして取得しないこと、未閉鎖Fenceを成功にしないことを、両方の表で同じ元byteを使って検証する。この修正は限定ReferenceのGo試験としてmainに統合済みだが、正式製品Markdown Readerの合格とは扱わない。将来の製品Frontend接続時も、この区別を保持して既存#2621/#988/#4704の受入へ引き渡す。

**今後の引渡し**：#4733によって「Caller入力が生成Goの実際の判断を変える」部分はReferenceで確認できた。したがって次の製品コードPRではこのReferenceを再発明せず、**明示的に選択した`*.tei.md`の実Read→元byte/span→既存Source Index/Role候補**の断点を先に解消する。正式Meaning・Operator/Rule適合、Product GeneratorへのLowering、Plugin A/Bの実選択・呼出しは別PR・別Attemptで証拠を取る。試験IDと採否は#1180/#2514のIndependent Expectedに従い、第二のExpected正本を作らない。

#### 既存Source Indexとの実照合後に残るWorkspace選択境界（main #4742）

[main #4742](https://github.com/hat47x/tei-platform/pull/4742)で新設された`reference/tei-md-graph-reader/sourceindex_bridge_test.go`は、固定6入力のうち**有効な5入力**について、`ParseRuleCandidate`のNode/Edge/Rule原byte位置を既存`sourceindex.NewArtifact`／`RangeFromOffsets`／`Index.Validate`に照合する。原文に説明行を追記すれば、意味上のGraphが同じでも元のArtifact fingerprintが変わり、**古いIndexの`Validate`は失敗する**。これは、位置換算やbyte整合性のために第二のSource Indexを増設する必要がないことを示す局所的な証拠である。

ただし、この試験は**テストが指定した`semantic/graph.tei.md`のbyteから`Index{Artifacts: ...}`を直接作る**もので、実`Workspace.Load`がManifest／選択Frontendに従って読んだ証拠ではない。現行のIndexへ**意味Subjectの`References`を登録した試験でもない**。Graphの仮Node IDを正式Subjectへ読み替えたり、`Index.Validate`が通ったことをParser選択・Owner Acceptance・Generator実消費へ昇格させたりしない。

次の製品S0を、既存のReader/Source Indexを拡張する前に、**選択と実Readの一致**に絞る。

| 一つの検証条件 | 合格するには | 防ぐ誤判定 |
| --- | --- | --- |
| **指定したWorkspaceとSource** | 実Manifest/Root/Source pathと選択済みLanguage/Frontend/版を一意に固定し、実Loaderの**同じAttempt**が読んだbyteをSource IndexのArtifactへ渡す | テスト内で直読みした別コピー、または拡張子`.md`だけによる自動採用 |
| **指定していない`*.tei.md`** | 対応Frontend未選択、未対応表、契約版不一致は`TEI_MD_PARSER_UNBOUND`等の適切な明示拒否を維持。既存`*.tei`の通常Loadを壊さない | Guardを全解除してファイルを無視、管理一覧だけで`ReadByLoader=true`とする |
| **定義領域と表示・説明領域** | Node/Edge/Ruleの選択表だけを原byte/spanで読取り、Mermaid/引用/Fenceの例示部分を定義へ混入させない。#4725の負例は未統合として後続Ownerで適格化 | 見た目の図を意味正本にする、例示したRule条件で生成Goが変わる |
| **読取り後のSource変更** | 現在のLoadが消費したSnapshotとSource Index fingerprintを結び、再検証時の不一致を明示。A→B→Aでも旧Owner受理/Grant/Bundle受領は自動復活させない | ディスク再読で別byteを黙って混ぜる、同fingerprintだけで以前の実証資格を継承 |
| **Candidateと意味Subject** | Parserの候補ID/Span、Source Index Artifact、意味Role/Qualified Subject Reference、Owner受理を段階別に提示。未受理の段階では正式Referenceを捏造しない | Indexの物理`format=md`をTEIの選択Profileや意味Roleとして利用 |
| **Build/Consumerへの引渡し** | 正式Meaningが受理された後、Generator選択・実Builder消費byte・実Artifact・Plugin/Consumerを独立に照合 | `Index.Validate`成功や参照`go build`だけで製品Plugin実Callを合格とする |

**実装担当への一番小さい変更依頼**：#2621/#988と[Reader移行Draft #4704](https://github.com/hat47x/tei-platform/pull/4704)の範囲で、**明示選択した一つの`*.tei.md`を`Workspace.Load`の実Source Snapshotへつなぎ、既存Source IndexのArtifact/byte/spanと同じ試行で照合する正例と、未選択・変更後byte・未対応Syntaxの負例**を先に作る。Meaning Subject Referenceの登録、正式Go Target生成、PluginのLoad/InvokeはS0の検査項目とは分け、必要な意味契約をOwnerが受理した段階で実装する。既存[Plugin使用例Draft #4735](https://github.com/hat47x/tei-platform/pull/4735)で`-node`等のReference実行例を案内する場合も、製品`tei` CLIの実コマンドとして誤表示しない。

ここで確認するのは**現行の選択と消費の断点**であり、Graph対象の新Registry、別Parser/Runtime、第二Acceptance、全Markdown構文対応、Studio依存のHard Gateを新設する理由にはならない。独立Expectedの採否は既存#1180/#2514に委ねる。

<!-- tei-declarative-implemented-rule-to-product-selection-20261115 -->
#### 実装済みの低ノイズRule候補を、製品Language選択から切り離して評価する

[main統合済み #4405](https://github.com/hat47x/tei-platform/pull/4405)で、`rule <id>: <attribute> is positive`／`is unique per <relation>` の**低ノイズ構文候補**が、`internal/syntax/rule_authoring.go`の`ParseRuleAuthoringFile`、`rule_authoring_validation.go`の`RuleNamespace`、`rule_authoring_anchor.go`の`ParseRuleAuthoringAnchored`として実装された。候補は既存`semantic.Validation`へ写され、既存Validator/Evaluatorを使う独立Expectedとの局所比較・元byte span・明示Formatterの意味不変検査がある。旧`validation`のParserは変更されず、`rule`の正式Grammar採用、`Workspace.Load`での新Frontend選択、OwnerのMeaning受理、実Generator／Host実行は**行われていない**。旧HEAD #4405のRepository Health／Cacheはfailure、focused Go等の成功を最新mainの全体PASSに読み替えない。

ここで混同しやすい**別の二つの入口**を、同じタスクで実装済みにしない。

| 入り口 | 現在確かめられること | 次の実装責務 |
| --- | --- | --- |
| `*.tei`向け低ノイズ`rule`候補 | 直接呼ばれた専用候補Parser→従来`semantic.Validation`、単一ParseからのAnchor、局所Evaluator／Formatter比較 | 正式構文の採否は#4359。Language／`formatVersion`と従来Loaderへの参加を決めるまで、通常Sourceで自動受理しない |
| `*.tei.md`のGraph／Rule／Window候補 | Manifest／Pinned Root／Source IndexのS0-Pと限定Graph/Rule生成、Window5原本のbyte追跡 | **最初の製品S0-AはGraph／Rule一Source**。実`Workspace.Load`で受理済みLanguage Selectionに基づくReaderを呼び、同じbyte／Span／Indexを照合する |
| Language Plugin選択の限定Reference | `reference/dsl-language-plugin/selection.go`の`ParseSelected`は、**既に受理されたexact Selection**とProvider候補を比較できる | 製品Manifest／既存Plugin Contract／LockからそのSelectionを得るOwner接続は未実装。Referenceの`Resolve`を製品Registryだと仮定しない |

**最初のコードPRをさらに小さく分割する**（[自己記述§47.5](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)、#988/#1018/#2621、第二Resolverは作らない）。

- **A0：実選択の供給元を確定**。Workspace／Source Root／pathに対し、既存の受理済みLanguage Contract・Provider実装・版／Lockを現在の製品APIから取得できるかを調べる。供給不能・競合・版不一致なら`TEI_MD_PARSER_UNBOUND`または明示unsupportedで停止する。新しいManifest fieldや暫定auto-selectは採用しない。
- **A1：同一Load内のSource実消費**。A0が成立した**選択済みGraph／Rule一原本**のみ、既存`scanManagedFiles`／Pinned Root／`ReadByLoader`の区別を保ち、製品Readerへ元byteを渡す。テスト専用`readPinnedWorkspaceFile`の呼出しはS0-Pに留まる。
- **A2：意味候補と元位置**。同じLoadのSource Index／byte rangeと、Parserが実際に読んだNode／Edge／Ruleの候補を照合する。Source Indexの`Format=md`、`RoleDefinition`等を選択済みLanguageや業務Meaning受理へ昇格させない。
- **A3：負例と旧版回帰**。未選択／同名の管理外Draft／Provider版不一致／Fence中の例示／重複ID／旧Index／A→B→Aを個別拒否し、既存`*.tei`の正常Loadを回帰する。失敗時に部分的な`World`や実行可能Subjectを返さない。

**手戻りを防ぐ優先順**：先にA0の**実製品APIの不足**を明らかにし、未解決ならそこで停止してOwnerへ戻す。A0を突破できないことを理由にReference Parserを`Workspace.Load`へ直接結線しない。A1〜A3の後に、同じ独立Expectedを使って正式Meaning→一Ruleの実Go分岐→実Builder Source member／Artifact／通常CLI・Plugin／別Consumerへ進む（#4544/#2595/#1251）。[main #4822](https://github.com/hat47x/tei-platform/pull/4822)のNULL・0・行不在で同じ集計値になる実DB負例は、後続のQuery／意味同値検収へ回し、A0〜A3の新Hard Gateにはしない。

**評価の軸**：読者の「対象→条件→判断→結果」という認知順、記述量・重複、既存Validationとの意味同値、元位置・診断の品質、製品Loaderでの実消費と、変更時に手書き処理が減った割合を**別々に記録**する。構文が短いだけで自己構築済みとは数えない。全体P0のWindows Stage1→Stage2と通常`tei`実Provider／独立Consumerを独立して継続する。

<!-- tei-a0-reference-negative-to-product-positive-20261115 -->
**A0の実装で更新する正負テスト（既存Reference回帰を継承）**：現行mainの[Language境界Goテスト](../../reference/dsl-language-plugin/workspace_admission_boundary_test.go)は、`baseline.tei.md`を実Manifestの管理Rootに置き、合成Pinで`ParseSelected`がGraph/RuleのNode二件・別ID Edge二件・元byte spanを読めても、同じ原文に対する製品`Workspace.Load`は`TEI_MD_PARSER_UNBOUND`で拒否することを検証している。Pin欠落、実装指紋不一致、同一Pinの重複ProviderではReferenceのParser呼出し自体を拒否する。このテストの存在を正式A0実装やProduct Reader成功とみなさない。原PR #4857はclosed/unmergedであり、今回確認したのは**mainに実ファイルが存在すること**である。

A0を製品に接続する変更では、既存の拒否証拠を消すのではなく、**選択なしのWorkspaceと、受理済み選択ありのWorkspaceを別入力として**次の結果を確かめる。

| 既存証拠から変える一因子 | 製品に必要な結果 | 誤ったPASSの例 |
| --- | --- | --- |
| 同じ管理Source、正式Language選択なし | `Workspace.Load`は従来の未束縛拒否を維持する | Referenceの合成Pinを製品選択として流用 |
| 同じSource、実Workspaceに対応する受理済みLanguage/実装Pinあり | **実Loader**から選ばれたReaderが同じLoadの元byteを消費し、Source位置・Indexへ接続する | TestがReaderを直呼びし、Productの`ReadByLoader`を推定する |
| 同じSource、実装欠落・版/指紋不一致・複数Provider | 解析前に拒否し、部分的に受理済みのWorldや実行資格を返さない | 先に見つかったProviderや旧選択へfallback |
| Source/Manifest・Selection・Load Attemptの一つだけ変更 | 古い候補とIndex/Reader消費の対応を再確認し、旧AcceptanceやGrantを自動再利用しない | 元byte一致やReference指紋一致だけで再受理 |
| 管理外Draftと従来`*.tei`を同時に置く | Draftの同名原文を読まず、従来`*.tei`の正常Loadを維持する | ファイル名・拡張子による暗黙のFrontend選択 |

**移行時のテスト方針**：最初のReader実装で従来の一律拒否が条件付き拒否へ変わるなら、既存の負例は「未選択の世界」に残し、正式に選択された世界の肯定例を**同じFixtureを共有する別テスト**で追加する。拒否テストの一括削除や`TEI_MD_PARSER_UNBOUND`の全面解除はしない。A0のSelection供給は#1018/#988、A1〜A3の実読取・Source Indexは#2621/#1017/#1180/#2514へ引き渡す。新Registry、暫定Manifest拡張、第二Reader、独立Expected正本を作らず、Studio Stage1→Stage2と通常CLI実Providerの独立P0を維持する。

<!-- tei-builtin-rule-md-product-reader-20261115 -->
**製品コードへの初接続を確認する検査**：mainの[内蔵Rule Markdown実装](../../internal/workspace/authoring_language.go)／[Rule Reader](../../internal/workspace/rule_authoring_markdown_loader.go)と実Fixture `internal/workspace/testdata/tei-md-rule`を検収基線とする。選択された`tei.rule-authoring/v0`は、Markdown内の二つの`tei`定義領域を既存`semantic.Validation`と同じSubjectへ写し、`AuthoringSources`に実Readと定義件数を記録する。定義外の説明・`text`例示は読み取らず、元byteをSource Indexに保持する。追加する[製品回帰](../../internal/workspace/tei_md_rule_product_read_test.go)では、Product `Load`の実読取・二Rule IDの正確なbyte Range・同じLoadからのIndex、説明だけの変更時の旧Fingerprint失効、未選択と版違いの拒否を一緒に照合する。**テストのコード追加はCI成功と同義ではない**ため、exact HEAD結果を別途記録する。

次の一歩は新しい普遍Parserではなく、**この実装を一つの契約として確実に検収したうえで**、(a)外部Language Pluginの実Resolver/Lockとの連携、(b)Graph/Windowの異なるSource様式、(c)受理済みMeaningから製品Generatorによる一Rule実Go生成と実Builder／通常CLI Consumerを、それぞれ別のOwnerへ渡すこと。Readerが型付きValidationを作ったことは、業務Ownerの意味受理・Plugin選択・実Provider/Effect・Windows Stage2を意味しない。新Registry／Host／Expected正本は増設しない。

<!-- tei-rule-native-markdown-semantic-equivalence-20261115 -->
**次のS0検収は異なる書式から同じ意味へ至ることを確かめる**：内蔵Rule Markdownの製品入場後は、「二件読めた」だけではなく、**従来の`validation`と`rule`の表記が、同じ`semantic.Validation`へ収束するか**を実`Workspace.Load`同士で比較する。[Go回帰](../../internal/workspace/tei_md_rule_surface_equivalence_test.go)は既存の`reference/workspace/semantic/sales/validation.tei`と内蔵Ruleの実Fixtureを用い、二つのRule IDについてSymbol・Kind・Attribute・Relationを含む型付き値を独立に照合する。同じMeaningでも表層ごとのSource Artifact／元byte範囲／Language選択記録は異なり、同じWorkspaceで両表層から同一IDを二重宣言すれば、読み順で一方を採らず拒否する。

ここから次の二つを切り分ける。(1) **構文上の意味同値**：正の数量検査と受注明細番号の一意性が、旧・新表層のどちらでも同じ型付きValidationになること。(2) **製品としての利用資格**：言語Contractと具体的なSourceが選択され、既存のSource Indexで原文位置を追跡し、Ownerが意味を受理した後に生成器が実際に利用すること。前者のテスト成功だけで後者をPASSにしない。これを#4359のS0比較と#2621/#988のReader受入に戻し、次は#4544/#2595で一Ruleの実Go分岐を生成・実Builderへ渡す。新しいRule Engine、第二Parser／Expected正本を作らず、全体P0の実Provider二ConsumerとStudio Stage1→Stage2を維持する。

#### S0予備検証と正式Reader接続を分け、生成物の実消費までつなぐ（2026年11月15日）

**S0-PのGraph／Window予備検査はmain統合済み。内蔵`tei.rule-authoring/v0`については、選択された`*.tei.md`の製品Loadと`semantic.Validation`／Source anchorへの接続がmainに実装された（2026年11月15日更新）。** ただし、Graph／Windowの製品Reader、外部Language Pluginの実選抜／Lock、Ownerによる意味受理、生成Pluginの実使用は未成立。 [#4751](https://github.com/hat47x/tei-platform/pull/4751)では、実Workspace Manifestの`semantic` Root、未宣言`drafts`の除外、同一Pinned Rootからの元byte、固定されたGraph/Rule候補、既存Source IndexのFingerprint/Span、原文変更時の旧Index拒否を**テスト専用の事前検査**として接続した。旧[#4745](https://github.com/hat47x/tei-platform/pull/4745)は未マージでクローズされ、同内容の実Go試験が#4751からmainへ入った。現行の`Workspace.Load`は未選択`*.tei.md`に`TEI_MD_PARSER_UNBOUND`を返し続ける。これは意図した安全な境界であって、予備検査の成功により製品Readerを解放する理由にはならない。

**CIの資格も分ける**：#4751のexact HEAD（`699ac0bd025a953d2a7a0e7dea2dbe9f1c19a67f`）では複数のWorkflowが成功した一方、[Repository Health](https://github.com/hat47x/tei-platform/actions/runs/43644037417)は失敗している。旧#4745の[Repository Healthログ](https://github.com/hat47x/tei-platform/actions/runs/43641434912)はSQLite Window試験の`gofmt`ずれと`SeverityUnsupported`の旧TODOを示したが、**旧HEADの原因や成功を、新HEADや最新mainに無条件転用しない**。最新main全体の状態は同一HEADのCIで別途判定し、修正済み・全体合格の主張を先取りしない。

**次の実装は三つの資格を別々に満たす**。初回にすべてを一PRへ詰め込まない。

| 段階 | 入力と実際の証拠 | 現在の資格と次の断点 |
| --- | --- | --- |
| **S0-P：Pinned Source予備検査** | Manifest `semantic` Root、非宣言`drafts`除外、Pinned Root読取り、候補Graph/Rule、Source Index fingerprint/Span、変更後の旧Index拒否 | [main #4751](https://github.com/hat47x/tei-platform/pull/4751)へテストが統合済み。ただし読取りはテスト側で明示しており、製品LoaderのFrontend選択は未接続 |
| **S0-A：製品Reader Admission** | 実`Workspace.Load`の同一Attemptに対して、型付きで選択されたFrontend/版、Manifest Root、実際にReaderが消費したbyte/Span、Source Index Artifact/必要なRole候補を対応付ける | **内蔵Rule Markdownの限定経路はコード接続済み**。同一Loader／Indexと正負回帰を検収し、Graph／Window・外部Pluginは別途実装。未選択は従来どおり拒否。管理済み≠Read済み≠Parse済み≠Owner受理 |
| **S1/S2：意味Go・実Plugin** | Owner受理済みMeaning/Rule→Target Generatorの条件ロジック→生成Go→実Builder/Target→選択Pluginの組込み/Call→実Consumer | 限定ReferenceのGo条件分岐と同一Binary実入力は成功済みだが、製品Targetでの実消費は未成立 |
| **Artifactの再入力／Studio** | 生成Source Memberが次Buildの**実入力byte**になり、生成JS等がWails埋込みへ渡る場合も、Builder/ArtifactSetの同じAttemptと子Process/受領先を照合 | [Generator契約Draft #4748](https://github.com/hat47x/tei-platform/pull/4748)の未実証Fit/Gapに接続。生成物の存在だけで次工程が消費したとみなさない |

**次に変更すべき製品境界**：現在の`internal/workspace/loader.go`は`scanManagedFiles`の後、Manifestの`languages:`から内蔵Contract／版を`resolveAuthoringLanguages`で解決し、`admitTEIMarkdownSources`でSourceごとにReaderを選ぶ。選択済みのRule Markdownは従来の`semantic` Loaderの後に`loadAuthoringSources`で同じLoadの元byteを読む。これは**内蔵`tei.rule-authoring/v0`に限った製品接続**であり、GraphのMarkdown表、Window、外部Language Pluginを読める証拠ではない。次は選択あり／なしの両世界でLoader・`AuthoringSources`・Source Index／旧`.tei`を独立照合する。未選択・契約版不一致・実装曖昧性はfail-closedを維持し、`sourceindex.Artifact.Format="md"`だけをFrontend選択の根拠にしない。

**内蔵Ruleの後続実証（2026年11月15日）**：mainで、製品Reader／Source Index／InspectorのGo回帰（#4890/#4891）に加え、旧`.tei`とMarkdownから同じ型付き`semantic.Validation`を作る試験（b89209a2）、選択済みRuleを既存Evaluatorへ渡して入力Read Footprintを観測する試験（#4901）が収録された。数量の正値判定、Relation Keyの重複・完全な空集合と取得範囲不明を区別できるが、Evaluator入力はテスト用Sourceであり、実DB/実Providerの全件取得や時点・権限の受理ではない。次は固定Rule`sales.order_line.quantity_positive`から実Go比較・分岐を生成し、Rule条件変更で生成物と実Consumer結果が変わることを独立Expectedで検査する（#1121/#4544）。実Builder/Artifactへの収録、通常CLIのProvider actual call（#1251/#4495）、Studio Stage1→Stage2 Windows（#2831/#4583）は、それぞれ後続・並行の別Gateを保つ。詳細は[Rule第一縦断§12](../design/PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)と[横断Plugin§24.5〜24.6](../design/PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)。

**最小の完了証拠**：同じ一回の`Workspace.Load`で、(a)選択に使ったManifest/Frontend/Source Revision、(b)Root内にある実Sourceの読み取りbyte、(c)Node/Edge/Rule候補の元byte Span、(d)既存Source IndexのArtifact/Fingerprint、(e)`ReadByLoader`の真偽と解析・意味受理の**未達状態**を矛盾なく照合する。Source Indexの`RoleDefinition`等は参照種別であり、業務意味RoleやOwner Acceptanceとは別である。テストコードが`readPinnedWorkspaceFile`を直接呼んだだけの証拠はS0-Pのままとし、**実Loader内のReader消費を確認して初めてS0-A**と呼ぶ。

**S0-Aの最小負例集合**：未選択Frontend、非宣言Rootの同名ファイル、通常`README.md`の説明用表、対応外Profile/版、Fence/引用内の見かけ上の定義、解析対象の重複ID、Load後の元byte改版を別々に拒否または非対象として示す。旧`*.tei`の通常Loadは回帰成功を維持する。型付きFrontendや意味Roleを選ぶ権限がない場合に候補の表示だけはできても、**正式Subject登録・Go生成・選択Plugin/実Provider起動は不可**とする。Source A→B→Aで同byteに戻っても、以前のOwner Acceptance・Current Grant・実Consumer受領は自動回復しない。

S0-Aで最初に提示すべき**独立した正負**は、同一Source Snapshotからの1選択・1Reader・1Artifact整合、未選択Frontend・Root外ファイル・未対応構文・旧`*.tei`への退行・原文変更後の旧証拠再利用・暗黙のReader fallback拒否である。Rootを固定して読んだことは、複数Sourceの**原子的Snapshotを保証するわけではない**ため、取得したbyteと検証に使った版が一致する範囲だけをClaimとする。Owner意味受理前のGraph/Rule候補IDはSource Indexの正式Subjectへ勝手に登録しない。

この順序を守れば、Pluginの説明文書や使用例の資格も整理できる。[main統合済みのPlugin公開文書計画 #4750](https://github.com/hat47x/tei-platform/pull/4750)の`-node`例は、現状では**限定Reference Binary向け**であり、通常の`tei` CLIで呼べる公開Operationではない。将来A PluginのManual/ContractをB Pluginが参照する場合、Source/Doc/Contract/Plugin版の一致、現在のDisclosure、実選択・実Builder消費・実Invocationを分けて検収する。公開文書を読めることを、Pluginが同梱されたことや実行できる資格とみなさない。

**P0/P1の扱い**：本件は#2621/#988/#4704の正式Reader・Source Index接合を進めるP1の小縦断として扱う。全体P0のStudio Stage1→Stage2実Windows再構築（#2831/#4583）と、通常`tei`から実Provider→独立二Consumer（#2586/#1251）を遅らせる新Hard Gateを作らない。S0-Pの参考実装をそのまま製品の第二Loader/第二Registryに発展させず、S0-Aの差だけ既存のWorkspace契約へ移す。GC/GQの既存Expected・受入Ownerを再利用する。

#### 原文・候補構造・生成物の三つの同一性を別々に扱う（main #4758）

[main統合済みのGo実装 #4758](https://github.com/hat47x/tei-platform/pull/4758)では、Node ID集合、Edge ID・起点・終点、明示Rule ID・`from/to`条件を正規化し、`tei-md-graph-reference/shape-v1`という**限定Reference専用のドメイン**に結び付けたSHA-256を計算する`CandidateShapeFingerprint`が加わった。生成Goにはその候補指紋が埋め込まれ、同じ参照Binaryに`-candidate-shape`を渡して照会できる。`-node`との同時指定は拒否し、既存のNode別実行は維持する。#4758のexact HEADはRepository Healthと増分検証に成功した。これを一般的なTEI Meaning Fingerprintや製品CLIの新Commandに昇格させない。

| 同一性と目的 | 何を変えると変化するか | 一致しても成立しない資格 |
| --- | --- | --- |
| **Raw Source／Source Index Artifact** | 原文のMarkdown説明、BOM・改行・図の配置を含む**byte差** | パース成功、業務意味同値、Owner Acceptance |
| **Reference Candidate Shape** | この限定実装ではNode ID、Edge ID／向き、Rule ID／条件 | Sourceの現在性、任意Domainの意味同値、Selected Language/Operator/Provider、正式Model Revision |
| **Generated Go／Binary byte** | 実Generator/Toolchain/Build入力・出力に依存する実ファイルの変化 | どの実Source/意味受理から作成したか、次Builderや実Consumerが選択・使用したか |
| **現在の意味・実行資格** | Subject/受理済みRole、Source/World/Model・Artifact Revision、Plugin/Host Grant、Disclosure、実Target/Consumerの状態 | 一つのハッシュには包含されない。既存Authority・Build Evidenceで個別に確認 |

**限定的な構造同値と元Source失効の衝突を実負例にする**：[main統合済みのGo回帰 #4759](https://github.com/hat47x/tei-platform/pull/4759)は既存`sourceindex_bridge_test.go`へ、(a)基準と`layout-only`、(b)原文説明だけの追記は**Source fingerprintが変わるがCandidate Shapeは同じ**、(c)Edge方向／Rule条件の変更は両方変わる、を追加する。さらに各入力から生成する**Goソースの実byte**も比較し、候補構造が同じ場合は生成Goが一致し、Edge・Ruleを変えた場合には生成Goも変化することを要求する。いずれも**旧Source Indexは失効**し、新byteで作るIndexだけを検証できることを期待する。この試験はmain統合済みの限定Reference回帰であり、正式Readerや通常CLIの実証ではない。

**差分Buildの判断を二段階に分ける**：最初に実消費Raw Sourceと現在のSelection/Role/Owner資格を検証し、続いて生成器が実際に使う**受理済み意味・Rule・Plugin/Target依存閉包**が不変かを調べる。Referenceの候補構造指紋は、後者の局所的な補助観測にはなり得るが、**それだけでGo再生成のskip、Artifact／Evidenceの再利用、A→B→A後のGrant復活を許可しない**。逆にMarkdownの表示や説明だけが変わったときに、実生成ロジックまで常に作り直す必要があるかは既存[#2600](https://github.com/hat47x/tei-platform/issues/2600)の実消費入力と計測で判定する。

この考え方はGraph以外のDeclarative DSLにも適用する。ただし、業務のラベル、数量・単位、NULLと欠損、時間・対象Scopeなどが**意味に関係するDomain**では、#4758の限定指紋の除外項目を流用しない。既存[#4359](https://github.com/hat47x/tei-platform/issues/4359)／[宣言的構文の統合Draft #4756](https://github.com/hat47x/tei-platform/pull/4756)のOwnerが各表層と受理済み意味を明示し、Markdown/Graphviz/Mermaid/数式/Native SQLの意味上の選択と表示変更を分離する。新しい万能構造Fingerprint、意味正本、再利用判定器をこのために設けない。

**Plugin・Studioへの引渡し**：[mainのPlugin Manual計画 #4750](https://github.com/hat47x/tei-platform/pull/4750)はReference `-node`と製品`tei`のコマンドを別資格とし、[main統合済みのPlugin公開文書A/B Fixture #4757](https://github.com/hat47x/tei-platform/pull/4757)は公開範囲・版・Sourceを検査する限定候補である。文書や構造指紋の一致からPluginの選択・Build同梱・Load・Invoke・現在Disclosureを推測しない。Studio編集では元byte・Source位置の再解決を先に行い、Graph図のレイアウトと実Relation IDを混同しない。次の正式Reader S0-A／Product Generator S1／Plugin S2／Artifact GQ-06／Studio Stage2の**既存段階とP0順**を維持する。

#### 次の製品実装PRで確定すること

1. **明示されたFrontendの選択**：Workspaceの正規化済みSource path、Root、選択済みLanguage/Role Profile、選択Plugin/契約版、実Source byte/Revisionをそろえる。拡張子だけで「実行可能な意味定義」を認定しない。`internal/sourceindex/model.go`の`NewArtifact`は現状`path.Ext`で形式を得るため、`*.tei.md`のArtifact Formatは一般`md`と同じになる。これは**現在のSource Indexの書式分類**であり、選択FrontendやTEI宣言資格の証拠ではない。Formatフィールドを無断で変更して従来Consumerを壊すより、まず選択条件を別の既存契約から明示して負例で比較する。
2. **抽出された候補とMeaningの切断**：Referenceの`Node/Edge/GraphRule`はbyte位置付きの**候補**。Source Indexの`RoleDefinition/RoleAuthoring/RoleImplementation/RoleDerived`はSource参照の役割であり、Graph Ruleの業務的意味Roleや受理済みOperator契約と**同じ型ではない**。SourceIndexにReferenceを登録した事実を、Meaningの受理・生成許可とみなさない。Selection→read→parse candidate→Role/Contract qualification→Owner acceptance→実Generator消費は別資格として表示する。
3. **読取りの正直さ**：`managed`と`ReadByLoader`は既存でも別の属性。`ReadByLoader=true`はSource byteの消費を示すだけで、Parserの成功でもRole承認でもない。元のUTF-8 byte/span、BOM/CRLF、Source Revision、元の表見出し・CellのlocatorをReferenceと製品側で照合する。未対応/未選択の`*.tei.md`は引き続き明示拒否し、従来`*.tei`の正常Loadを破壊しない。
4. **安全なMarkdownの部分解釈**：本文・引用・インデントコード・バッククォート/チルダのFence・長いFence・未閉じFenceを含むとき、見かけ上の「ノードの定義」見出しを意味対象として誤抽出しない。[ReferenceのFence修正Draft #4725](https://github.com/hat47x/tei-platform/pull/4725)の負例を既存Reader Ownerへ引き渡す。既存の限定Readerをそのまま汎用Markdown Parserと宣言しない。読めない場合は`unsupported`または該当診断を返し、推測で行を補完しない。
5. **生成の実消費と意味の説明**：正式Meaningと解決したRuleから出辺/入辺の条件付きGo処理を生成する工程を、局所Reference生成から製品Target Generatorへ段階的に移す。選択したGenerator、Source/Meaning/Artifact Revision、実Builderの消費byte、生成コードの該当条件、独立Expected、実Plugin/Consumerを結ぶ。生成Goの実行結果だけで選択Provider/Plugin利用やOwner受理を証明しない。

| 一つの入力に対する受入の問い | 現在の上限 | 次のOwnerと証拠 |
| --- | --- | --- |
| **Graphの同名Node・多重Edge・Source span** | #4722の限定read-only Reference | #2621/#988/#4704：製品Workspace選択済みSourceの実byte/spanとLoader/Index結果 |
| **Ruleの起点／終点による生成Goの分岐** | #4729の限定Go生成・別Process実行 | #2620/#951：受理済みMeaning/Operatorからの正式Target GeneratorとPlugin実Call |
| **Markdown表示・規則・不正構文の境界** | 6 Fixture＋候補Expected。Fence負例は#4725で限定Referenceに統合済み | #2621/#2514：参照Readerの否定例と製品Reader/SourceIndexの差、未選択拒否 |
| **Selectorの全件適用・Bundle実現** | mainのProgram Execution Model §33〜39およびGQ-06は設計/受入候補 | #4198/#3509/#2600：Route Universeの閉包、Hook Binding、実Bundle Member、実Consumer |
| **AI/Studioの設計対象引渡しと編集** | #4515/#267/#1124の限定選択とProposal/Review契約 | PinとFocusの区別、古い非同期応答の棄却、受理前候補の生成混入拒否 |

**同一Fixtureを利用し、余分な正本を作らない**：基準、`e-2`反転、重複Edge ID、layout-only、表/派生図の不一致に加え、**Graph不変でRule条件だけを起点→終点へ変更する第6例**を、各段の独立Expected候補として使う。資料写真/会議/CSV/既存画面から得るStructure Candidateは[#267](https://github.com/hat47x/tei-platform/issues/267)と[#1124](https://github.com/hat47x/tei-platform/issues/1124)のSource/Revision/Disclosure付きread-only Proposalへ渡し、受理前にGenerator/Selectorへ混入させない。BRMS的な「Ruleの適用条件、競合、判断理由」は[Rule統合Draft #4723](https://github.com/hat47x/tei-platform/pull/4723)と既存#2620/#2514に返し、別BRMS/Graph Runtime/意味正本を作らない。

**作業の順番と優先度**：まず正式Frontend選択とSource byteを`Workspace Loader→既存Source Index`で一つのFixtureへ結び付ける小Go PRを#2621/#988/#4704へ返す。次に#4729で実証済みの限定生成ルールを**受理済みMeaning**から呼ぶ製品Generatorとし、選択Pluginの実Call、必要ならGQ-06のGraph Selector→実Artifact→二Consumerへ進む。全体P0のStudio実Stage1→Stage2 #4583/#2831、並行P0の通常`tei`→実Provider→二Consumer #2586/#1251は変えず、Graphの製品接続を新Hard Gateにしない。

**資格**：既存ReferenceのCodegenがmainに入ったことは検証済み。今回追加した正式Frontend/Role/SourceIndex接続、製品Go生成、実Plugin/Host Consumer、Pin/Browser、Owner業務意味受理は **NOT RUN / NOT ACCEPTED**。

### 「TEIで実装できた範囲」と「定義を簡素化できたか」を測る

| 観測 | 記録方法 | 成功とみなさない例 |
| --- | --- | --- |
| **意味実装の内訳** | 最初に機能・分岐・検証規則の対象集合を固定し、①TEI定義からの生成、②TEIから外部Goへ委譲、③手書きGoのみ、④未対応に分類する。PluginについてもRole・Targetを分けて分母と未対応を残す | 一行の委譲コードを生成しただけでFunction全体をTEI実装済みと数える |
| **生成物の実消費** | Source／Model Revision、Generator／Toolchain版、出力Role／Digest、実Child／Builder、実Entry／受信結果を連結する | ファイルの存在や同じJSON結果だけで、選択・コンパイル・実使用が証明できたとする |
| **定義の簡素化** | 同じ独立Expectedで、保守するTEI定義、補助Go、重複設定、例外指定、手修正、意味理解のための行き来を改訂前後で比較する | 行数が減っても隠れたGo条件や暗黙の既定値へ意味を移しただけの場合 |
| **変更への耐性** | 一つの表行／有向関係／Plugin契約を変え、生成差分→再Build→独立Expected→実Consumerを検証する | 旧Artifactの再利用、同名別Subject、A→B→Aの旧Evidenceを現在適格とする |
| **Pluginの自己構築割合** | 先に列挙したPlugin機能集合を対象に、TEIが生成して実呼出しまで確認できた機能数と、外部実装へ委譲した機能数を併記し、改訂ごとに比較する | Packageを一つ生成したので、内部の全OperatorとProviderが自己構築されたと数える |

初期段階に恣意的な百分率目標は置かない。**まず一機能で、TEI定義の変更が実行結果へ反映され、手書きGoの増加なしに正負の独立Expectedが通ること**を証明する。次に性質の異なるPluginへ拡大し、同じ基準で比率と保守量の変化を測る。数値だけを良くするために機能分割や委譲箇所を変更しない。

### セルフビルドの進歩を、実装範囲と保守負担の両面で判定する（2026年11月15日）

既存SB-0〜4とGraph/Ruleの固定Fixtureを、**継続的なドッグフーディングの測定手順**へつなぐ。[自己記述とコード生成の第44節](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)、[Pluginの役割・生成・実利用設計](../design/PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)を再利用し、新しい工程表、Runtime、Registry、独立Expected正本は追加しない。

**判断の基準**：Go単一バイナリや既存Go部品の再利用は妨げない。ただし「TEIに記述したどの条件が、生成した実装のどの判断を決めたか」を説明できなければ、TEI主導の実装とは数えない。Goの呼出し契約の自動生成と、判断・検証ロジック自体の生成を区別する。

#### 同じ一機能について、改訂前後に残す記録

| 記録面 | 固定・比較する内容 | 改善と数えない条件 |
| --- | --- | --- |
| **機能上の義務** | Node/Edge同一性、向き、多重性、出辺選択、ID重複拒否を固定したIndependent Expected。第二例では型・NULL・境界値を持つRule | 成功しやすい義務だけを後から分母に残す、機能を小分けにして率を水増しする |
| **TEIによる実装** | 義務IDごとに①TEI由来の意味ロジック生成、②TEIから外部実装へ委譲、③手書き実装のみ、④未実装を分類。実生成箇所はSource occurrence・Role/Operator・Generator版へ戻れるようにする | Wrapper生成のみ、固定JSONの出力、手書きGo側の条件を直して結果を合わせる |
| **Plugin自身の自己構築** | Descriptor、実装ロジック、Validator/Generator、Build依存、実Provider呼出しを**別々の対象**として観測し、TEI由来の生成処理が実行された義務を記録 | Pluginを梱包できただけで、内部のOperatorやGeneratorまでTEI化できたと宣言する |
| **実際に消費された成果物** | Source/Meaning/Artifact Revision、Build Intent、Builder/Toolchain、入力閉包、生成Go Digest、Stage1/Stage2の実Invoker、選択Pluginの実Call、Consumerを各段階で固定 | 同じ値やCI Greenから実Builder入力、実Plugin利用、Stage1再入を推定する |
| **保守負担** | 保守する定義、重複Rule/契約、補助Goの手修正、例外設定、修正が必要な箇所、独立検収までの作業、AIへ渡す文脈と再質問を前後比較 | DSLの行数だけ減らし、隠れたGo分岐や暗黙の既定値、Promptへ複雑さを移す |
| **可読性・再利用性** | 業務専門家が図・表から入力→条件→結果を追えるか、CLIと第二Consumerで同じ意味を再利用でき、Sourceへ局所的に戻して変更できるか | 短くても難解な独自記号が増え、結局生成Goを読まないと判断できない |

**比率**：最初は固定した義務を一件ずつ列挙し、「TEI定義から判断ロジックを生成し、実Consumerの独立Expectedまで通った義務数／固定した義務総数」を示す。委譲、手書き、未実装の件数と分母を併記し、事後に義務の重みを変えない。Pluginでも実行された**実装義務**を単位とし、Plugin数・生成ファイル数・Go行数で代用しない。新規機能で分母が増えたときは、既存範囲の改善と新規範囲の拡大を別に報告する。実測前に恣意的な目標比率は設けない。

**簡素化**は一つの得点にまとめない。少なくとも手書きGoの変更箇所、意味の重複、変更対象のSource/設定数、独立検収に要した実作業を別に記録し、未計測は`unknown`とする。NULL/欠損・順序・Effect/Failureが変化したものを同じ機能の簡素化とみなさない。生成AIを使った比較は、課題・Harness・利用モデル等の条件差と、Token/費用・再試行の実測を分けて示す。

#### 最初の二回の改訂実験

1. **Graphからの実ロジック生成**。既存`testdata/tei-md-graph`で、同名二Nodeと別IDの多重有向Edgeから出辺の判断ロジックを生成する。`e-2`の反転、ID重複、配置のみ変更について、`*.tei.md`の最小修正→Source/意味診断→生成差分→実Builder入力→Plugin実Call→独立Expectedを一続きで照合する。正規Readerが未対応なら`TEI_MD_PARSER_UNBOUND`／`unsupported`を維持し、手変換したJSONを正式成功にしない。
2. **性質の異なるValidation**。既存Validation/Generator Referenceから、数量の正値など、**型・NULL・ゼロ・境界値**を含む処理を同じ方式で生成する。Graph専用の特別処理で終わっていないかを、Role/Generator/Pluginの再利用範囲と、追加で必要となった手書きGoの実測で判断する。丸め・欠損・型不適合の扱いを推測で埋めない。

両例の生成が通った後で、**Plugin自身のGenerator/Validatorの一部分**をTEI定義へ移す。Descriptor生成だけ、実ロジックの生成、Generator自身のTEI由来実装、Stage1の実CLIがStage2へPluginを渡して使ったことは別に記録する。実装順は「Reader不足の最小解消→Graph実ロジック生成→CLI実Plugin Call→第二Rule→GeneratorのTEI化→Stage1実Process再入」。既存#943/#951/#1121/#1251/#2620/#2831へ引き渡し、Studio GUIやMCP Serverを初回の前提にしない。**正式Windows Desktop Stage2（#4583）は並行する最上位の製品出口として維持する**。

生成AIによる開発は、`tei commands`で**実在する操作**を確かめ、対象Subject/Revisionを固定し、Source差分を提案・検証して、既存Build/Provider/Scenarioを動かす。MCPは同じ型付きOperationの別の入口とし、SkillやPluginマニュアルに未実装Commandや古いPlugin版を現在の操作として書かない。生成AIの提案、Build成功、Host Grant、Owner意味受理は別資格である。

**各改訂の報告**は、同一Subjectについて「義務の固定分母と生成／委譲／手書き／未実装の内訳」「Source→生成コード→Builder→実Call→Consumer」「変更前後の手修正・重複・確認作業」「Stage別の成立・未成立」「次にTEI側へ移せる処理」を一枚にまとめる。既存#1180/#2514のIndependent Expectedへ戻し、成功と負例を併記する。各改訂でこの記録を更新できることを、TEIがTEIの開発を段階的に改善しているかの継続判定とする。

**資格**：比較方法と次の実装順の追補であり、Graph/Validationの製品Go生成、実Plugin呼出し、Generatorの自己構築、CLI Stage1→Stage2、定義削減、Studio Stage2の新実測ではない。

### 図表の実現方法を比較し、TEIが担う意味を増やす（2026年11月15日）

セルフビルドで増やしたいのは**生成されたGoの行数**ではなく、TEIの図表・Rule・標準データ構造が責任を持つ**実装上の判断**である。別のコード生成設計では、図表のパラメータを既存の汎用関数が直接解釈する方が簡潔な場合もある。この選択肢は保持し、コード生成をすべての演算に強制しない。ただし「図表を解釈して動作した」と「図表からコードを生成して構築した」は別々に検収する。

| 実現方法 | TEI側に保持すべきもの | 合格として記録する範囲 |
| --- | --- | --- |
| **生成型** | 型付きData／Graph／Rule、意味Role、Operator契約、Generator入力と版 | TEIから出力した実判断コードをBuilderが消費し、選択されたArtifact／Consumerの動作がSource変更に追随した義務。**コード生成・Self-buildの証拠** |
| **解釈型** | 同じ意味のGraph／Ruleと、版固定した汎用Interpreter／Evaluatorの契約 | 固定したGraphの辺の向きやRuleの閾値を変えると、手書きGoの変更なしに実結果が変わる義務。**TEIモデル駆動の証拠**だが、コード生成の証拠ではない |
| **委譲型** | 外部Go／SDK／ProviderへのInput・Output・Failure・Effect・Capability契約 | TEI側で呼出し・構成・観測できたこと。処理の判断条件が外部の手書き実装にあるなら、**意味ロジックのTEI化率には算入しない** |

[型付きPlugin入出力Mapping§19](../design/PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md)では、**複合型全体をまとめて渡す／必要なFieldだけつなぐ／明示Adapterで変換する**ことを、実現方式とは別の接続設計として扱う。最初は同じRecordで全体接続と二Field Mappingのread-only適格性を比較し、その後に一つの純粋Adapterを確認する。全体Portの折畳みとField展開は同一Mappingの表示であり、二重Callerや非公開Fieldの配送を許可しない。PIO-01〜10を既存#1180/#2514に引き渡し、#1223/#951/#2497の既存型・対応付けを再利用する。**この検討をStudio Stage1→Stage2／通常CLI実Providerの新しい先行Gateにはしない。**
**接続先で判断できる範囲まで確認する（[Plugin I/O §21](../design/PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md)）**：main済み#5142の値状態と関係の取得範囲を、PluginのRecord全体／二Field Mapping／一段pure Adapterの受入条件へ渡す。実行パケットは①TypeRefと必要Field・Source IDのread-only照合、②NULL／未取得／partialを一因子で変える独立Expected、③ProviderまたはEvaluatorによる実Read IDと`undecided`理由の観測、④変換Loss・Disclosureの比較の順とする。main済み#5143のRule例検査と#5146の暦日比較は局所の意味検証、#5147の診断名被覆は到達証拠そのものではない。Draft #5148の期間非重複は未受理とし、正式Provider／Builder／Stage2 Windowsの既存P0を変更しない。


この三方式は優劣の固定順ではなく、**同じ意味契約の異なる実現手段**である。生成型と解釈型を比べる場合は、同じ受理済みSubject、独立Expected、入力・NULL／欠損・失敗・Effectの条件を使う。生成型が対象Sourceの変更による再Buildを必要とするのに対し、解釈型は一般にその変更をデータの再読込みで扱える。ただし、InterpreterやOperatorの変更、古い選択版、現在Grantの失効を「Build不要」と混同しない。実装方式に応じてSource/Meaning/Artifact/実ConsumerのRevisionを別々に照合する。

**最初の比較は既存の二題材に限る。** 同名Nodeと多重有向Edgeの出辺選択は、既存Graphの一つのMeaningから(a)生成Goによる出辺処理、(b)共通Evaluatorによる同じ出辺処理を作り、Edge反転・削除・レイアウト変更・ID重複の対照で実結果と再構築範囲を比較する。数量のpositive Ruleは、現行の生成Goから実CLI Build・Binaryまで到達した[PR #5009](https://github.com/hat47x/tei-platform/pull/5009)を**限定基線**とし、型・NULL・ゼロ・負値・未取得の既存Expectedを使う。両題材の差を通じて、共通Operator／Providerを再利用できたか、Graphだけの特別実装を増やしていないかを判断する。既存の[Source原文同梱と実Binary照合](../design/PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md#1413-原文byte列もbuildplanの入力へ含め実binaryから読取りを確認する)は「原文の実消費」であって、Reader／Generatorの意味受理や本番配布への原文公開許可ではない。

**方式の採否は機能ごとに測る。** 同じテストで実際に修正したTEI定義／補助Go／設定の箇所数、手動で直した生成物の有無、独立検収までの作業、cold/warmの生成・起動・評価時間、Target依存、再利用できるPlugin契約を残す。実速度や保守負担を測らずに、必ず生成型が速い、または必ず解釈型が簡単とは決めない。可読な図表・表の表現を保持し、意味を隠す一行マクロを単純化の成功に数えない。

**Plugin自身にも同じ区分を適用する。** DescriptorやBuildPlanの生成、Pluginの実判断処理の生成、生成器の自己記述、Pluginを利用した次段のBuildはそれぞれ別の実装義務である。特に、解釈型で動くPluginをTEIが構成できたことだけから、Generator自身の自己ビルドが成立したとは判定しない。最初のセルフビルド合格には**意味のあるコード生成の実経路を少なくとも一つ**残し、Stage1のTEI実ProcessがStage2を構築して同じPluginを実利用したことを別に確認する。Source変更で生成Goと実Builder入力を取り違える負例は[PR #5056](https://github.com/hat47x/tei-platform/pull/5056)の独立検証が統合・再検収されるまで既存達成に数えない。

**既存の担当と次の差分**：#2620/#988/#1018がSource/Roleの読取り、#1121/#4544が生成、#951/#1251が実Plugin選択・呼出し、#943/#2831がBuildとStage再入、#1180/#2514が独立Expected、#2600が失効・再利用、#4583がWindows Desktopを受け持つ。次の実装はGraph生成型と解釈型を別Targetで並行構築することではなく、**同じ固定Graph／Ruleの意味IDから二方式を選び、既存Operator／Generator／Providerの実出力と最小負例を比較**する小さな差分にする。MCP／Studioは同じ型付きOperationの投影とし、CLI先行・Go単一バイナリ・外部Hostを独自に置き換えない。新しい万能Interpreter、Graph Compiler、Host、Registry、第二Build Engineを初回の前提にしない。

<!-- tei-product-direct-generated-first-experiment-20261115 -->
**既存実装の再利用**：[Plugin実現方式§10](../design/PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md)の第一例 `sales.order_line.quantity_positive` は、main `84c335b` の `cmd/tei/cli_self_build_generated_rule_go_test.go` で、**汎用評価と通常`tei self-build`による生成Goの実結果を、同一Rule・正値／ゼロ／負値／nil／取得不能の固定ExpectedとRead回数で比較**する局所実装まで進んだ。このGo回帰を新しいテストへ複写せず、既存の意味契約を直接評価する場合とコード生成する場合の基線として活用する。なお、main収録とexact HEAD CIの成功・正式Builder入力閉包・実Providerの選択資格は別の判定である。

**次の検収**は、同じRule／Functionについて、実現方式Aを選んでいるのに実CallerがBへ到達する不一致を、値が同じでも拒否できるか（RZM-04）。コード生成を省く場合も、Runtimeで使用するモデルbyte・版・Scope・必要Contextの現在性を確認する。#951/#1251が実選択／実呼出し、#2595がBuild入力、#1180/#2514が独立Expectedを担当する。**R2-P出典閉包、R3公開Entry、Studio Stage1→Stage2のP0は引き続き独立**とし、全域用のInterpreter／第二Resolverを設けない。

**現時点の資格**：現行mainにはRuleから生成したGoを通常TEI CLIのBuild経路で実Binaryへ収録する限定的な実証と、原文コピーの実BinaryによるHash照合がある。一方、同一意味のGraphを生成型・解釈型で実比較した結果、Generator自身のTEIによる実再構築、正式Function Entry→選択Providerの製品実Call、Stage1→Stage2のTEI CLI／Windows Studio完全セルフビルド、定義簡素化の定量実測は本節では**NOT RUN／NOT ACCEPTED**。この追補は実装方式を選ぶための計画であり、達成済みという主張ではない。

### Pluginの型付き貢献を、実現方式と配置から独立に検収する（2026年11月16日）

[Pluginの貢献・配置・適格性設計](../design/PLUGIN_PORTABLE_CONTRIBUTION_CONFORMANCE_2026-11.md)と[PC-0〜5の小PR計画](PLUGIN_PORTABLE_CONTRIBUTION_EXECUTION_2026-11.md)に、全体Port／Field Mapping／明示Adapter、解釈／生成／委譲、静的Go／独立Process／Remote、CLI direct／Wails公開を**別軸**として接続した。まず既存Rule／Inspectのread-onlyな接続票から始め、正式Builderと通常CLI actual Providerの成立をそれぞれ確かめる。HTTPの公開資格、Audience、Grant、実Consumerはその次の別票とする。

PCON-01〜09は既存#1180／#2514へ渡す未実行の独立Expected候補であり、Node Viewの線から実行を作る、Plugin Packageを一つのRuntime単位に固定する、第二Resolver／Host／Registryを追加することはしない。**Stage1→Stage2 Windows実受領、R2-Pの実Builder、R3の通常CLI実ProviderというP0を維持**し、プラグイン自身のTEI化は「一つの意味ある義務が生成Go／実Provider／次段Buildで実際に使われたか」で段階判定する。API Pluginの未統合PR #5096のCIや別HEADの成果を達成済みとして算入しない。

**PC-1の最初の実コード差分**：既存`internal/plugin/transform`による全体Record／二Fieldだけの出力を比較するmain統合済み[#5156](https://github.com/hat47x/tei-platform/pull/5156)のGo回帰で、内部項目の非選択・必須項目の欠損拒否・明示NULL保持を確認する（[PC-1a〜c](PLUGIN_PORTABLE_CONTRIBUTION_EXECUTION_2026-11.md)）。これは出力Valueの整形試験であり、Contract Field ID、取得完全性、HostのDisclosure／Grant、通常CLIからの非Builtin Provider呼出しを証明しない。PC-1bの型・取得範囲、PC-1cの明示Adapterを別Ownerと独立Expectedへ渡す。main済み#5147のPlugin Resolver診断コード負例も再利用し、新しい診断正本を作らない。
**PC-1bの着手境界（11月17日）**：[Plugin入出力設計§23](../design/PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md)と[PC-1b小PR計画§7](PLUGIN_PORTABLE_CONTRIBUTION_EXECUTION_2026-11.md)に、同じAttemptのQuery／Relation／Attribute Ref→実行結果行→`validationread`→`validationeval.Decide`の負例を整理した。mainの#5148の期間重複Ruleと#5149由来のReaderは既存の局所実装だが、Callerの`coverage=complete`を全件の観測証明にしない。#5184の実PG反例は、投影行が等しくても非投影のPerson対応は決まらないことを示す。最初はPC-1b-0の実Read ID・NULL／未取得を一対象で固定し、PC-1b-1でQueryのScope・時点・Pagingを裏付ける。#5160／#5197／#5201／#5204のPlugin解決負例は別Ownerで扱い、曖昧と不在やLockと適合不一致を同じ案内にしない。いずれも正式Provider R3、Builder R2-P、Stage2実Windowsの完了へ繰り入れない。

**並行設計の取り込み（11月16日）**：main済み#5162／#5163の「未取得部分があっても結論を確定できる場合と、保留すべき場合」の区別を[PC-1bの一因子Fixture](PLUGIN_PORTABLE_CONTRIBUTION_EXECUTION_2026-11.md)へ結び付ける。接続可能性・Ruleの判断可能性・Consumerへの配送可能性を三段階として示し、PIO-17〜23／DPC-09〜13の既存Expectedを再利用する。ここでの文書接合とPC-1aのpure Transformテストを、実Runtime Provider／Host公開・正式Builder・Stage2の達成とは数えない。

### 検査義務を一つTEIへ移し、次のTEIで使う（2026年11月15日）

[実装からモデルへのdogfooding §15](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)に、`GeneratePositive`の**ID／Attribute必須・Relation禁止のRequired Shape一義務**を、既存標準構造・Ruleによる検査へ移す最初の自己置換手順を定めた。M0（出典・独立基線）→M1（TEI由来の実検査）→M2（実製品経路の旧Go分岐削減）→M3（Stage1実TEIによるStage2構築・当該機能の実利用）を**別々の合格**として扱う。M1は生成・解釈のどちらでもよいが、セルフビルドの実証には意味あるコード生成と実Builder消費を別途要求する。Target固有のGo package名検査やNULL評価のLawを初回の一義務へ混ぜない。

次の実装PRは**M1の一条件だけ**に絞り、既存`TestPositiveRuleShapeIndependentBaseline`の独立Expectedを守る。TEIによる実検査と旧Go分岐の二重保守、旧実装への黙ったfallbackは前進と数えない。追加後は実Goからの判断削減と定義・確認負担を比較してM2へ進む。Graphの6入力、正式Reader未接続、#5054/#5056の別PR、R3実Provider、Windows Studio Stage2は各Ownerの独立検収を維持する。**計画のみであり、M1〜M3と簡素化の実測は未実施。**

### 既存Expectedへ引き渡す負例

SBX-01：図のレイアウト変更では意味が変わらず、関係の向きや多重度を変更すれば生成内容・結果が正しく変わる。SBX-02：TEIの表の条件を変えてもGoの固定処理しか動かない場合は「委譲のみ」として失格。SBX-03：生成GoのDigestが一致しても、Builderが別Sourceや未選択Pluginを実消費すれば失格。SBX-04：Stage0が別々に二つのBinaryをBuildしただけではStage1→Stage2再入不適格。SBX-05：Plugin A→B→Aの後に旧Binding／Grant／Receiptが自動復活すれば失格。SBX-06：定義を短くした結果、NULL／欠損／評価順／Effect・Failureが変われば不適格。これらは[#1180](https://github.com/hat47x/tei-platform/issues/1180)・[#2514](https://github.com/hat47x/tei-platform/issues/2514)の既存Independent Expectedへ渡し、新しいScenario正本は作らない。

### 既存計画との関係

**CLI先行はDesktopセルフビルドの最終目標を撤回するものではない。** 最初の検証をCLIで軽量化しつつ、[#2831](https://github.com/hat47x/tei-platform/issues/2831)・[#4583](https://github.com/hat47x/tei-platform/issues/4583)のBuildExecution／ArtifactSet／親子Attemptを共通化する。現行BuildIntentの`Subject.Kind=plugin`制約は[#1080](https://github.com/hat47x/tei-platform/issues/1080)・[#1097](https://github.com/hat47x/tei-platform/issues/1097)で非Plugin Build Subjectの不足として扱う。Plugin選択・段階別Contributionは[#951](https://github.com/hat47x/tei-platform/issues/951)・[#1251](https://github.com/hat47x/tei-platform/issues/1251)、自己記述Languageと糖衣形式は[#988](https://github.com/hat47x/tei-platform/issues/988)・[#1018](https://github.com/hat47x/tei-platform/issues/1018)の責務とする。

CLI／MCP／Studioは同じ型付きApplication Operationを異なる入口から使うものであり、入口の共通化はHost認可や実効果の証拠を省く理由にならない。Runtimeで使わないGenerator／Editor専用Pluginは、必要のない生成成果物に無条件同梱しない。本節は実装順と測定方法の合意案であり、TEIが生成したGoによるCLI／Plugin再構築、定義の簡素化、Stage1→Stage2製品成功を**実証済みとはしない**。

### 一つの変更を、生成・実行・再検証まで追跡する

SB-1/SB-2で導入するGraph/Ruleの固定例について、**初回から変更前後を同じ独立Expectedで比較**する。最初の実装PRは新しい汎用Graph Compilerや増分Cacheを要求しないが、将来#2600で正しい再利用を行うため、何が変わったかと、どの工程を実行したかを取り違えず記録する。詳細な契約は[実行モデル§37〜39](../design/PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)に集約する。

| 比較する入力 | 最初に見る意味・生成の差 | 実行・再利用上の停止条件 |
| --- | --- | --- |
| 基準：同名Node二件・別IDの同向Edge二本 | 出辺ID・件数の計算とID重複の拒否が、TEIのRuleから生成される | 固定JSONや外部Goへの丸投げは自己生成実装として扱わない |
| `e-2`の方向だけ反転 | `n-1`からの出辺が二本→一本、`n-2`から零本→一本 | Graph表示だけ更新して実Go処理・実Provider結果が旧状態なら不合格 |
| `e-2`を重複IDへ変更 | 一意性違反をReader/Validator/生成規則の適切な位置で拒否 | 同名や同端点を理由にEdgeを黙って統合しない |
| 図の配置・注釈だけ変更 | 意味上の計算は不変、Source/表示の変更は追跡 | Raw Source再確認を省略したと偽らず、無関係な下流再Buildだけを省略可能か検査 |
| Provider/Builderの選択やSourceのA→B→A | 結果が同じでも選択先・実消費byte・現在資格が変化し得る | 旧ArtifactやReceiptを現在の実Provider使用・Owner受理へ自動昇格しない |

記録の最小単位は**一つのSubject、固定したSourceとRole、選択Provider/Generator、Build Attempt、実Artifact、実Consumer**である。未接続ならその境界を明示する。各工程でParser/意味解決/生成/Go Build/Plugin実行に費やした時間、実行を省略した理由、未観測の入力も残す。Source/Meaning/Artifactの三種のRevisionを一つのFingerprintへまとめない。

初回の実Go生成は、意味処理の実装部分と手書きの補助Goを分けて検証し、生成定義から出辺IDの判定が実際に変わることを確かめる。通常`tei` CLIと独立Consumerの実Call、Stage1 CLIによるStage2 CLI再入、正式Studio DesktopのStage1→Stage2は、**異なる到達点として順番に実証**する。部分的な成功を足して全体成功と呼ばない。

この比較はSBX-01〜06と#1180/#2514、#2595の実消費Source、#2600の再利用、#4495/#1251の製品Provider、#2831/#4583の実セルフビルドの担当へ引き渡す。新たなScenario正本やRuntimeは設けない。**状態：実証手順の追補。新Go生成・増分skip・実CLI再入・正式Desktop再入の合格は未確認。**

# 完成と判断する単位（G項目の判定基準）

このファイルは [理想の利用像を製品の受入へつなぐ計画](PRODUCT_COMPLETION_PLAN.md) の一部です。状態・作業と評価の入口・関連する正本は、その入口を正とします。

## 完成と判断する単位

一つの案件で、必要な設計を人が読み、許された範囲を変更し、選んだ実装で実行し、利用側の結果を独立に確認できることを判定する。案件に必要な導入、失敗時対応、更新、引継ぎも受入に含める。

受注では確定した値、公開では利用側から読める版、外部連携では相手側で観測した状態を確認する。受付、コード生成、単体試験、参照実装の成功は、それぞれ確認した範囲として保持する。案件の必須条件を満たした結果と結び付けてから成立に数える。

### 統合後、次の実装で確かめること（2026年11月14日）

**横断の受入境界**：Source/意味/生成Artifact/実Provider/Consumerの各PASSを同一製品成功に合成する条件、変更後の選択的失効、Graph/Ruleから実コードへ至る最小試験、Plugin自己構築率・定義簡素化の測定は[横断統合受入境界](../design/CROSS_CUTTING_ACCEPTANCE_BOUNDARIES_2026-11-12.md)を参照する。この参照は下表の優先順・各Owner・実行済み証拠の資格を変更しない。

[横断統合 #4683](https://github.com/hat47x/tei-platform/pull/4683)と[実対象の回帰試験統合 #4684](https://github.com/hat47x/tei-platform/pull/4684)によって、以前の計画・一部の生成コード・安全性試験はmainに入りました。ただし、**統合できたコード、通常の製品入口から動いた機能、実際に利用先が受け取った結果**は別々の成果です。以前のDraftの状態をそのまま現在の実装状況として読まないため、直近の着手先を以下に固定します。

| 優先順位と着手先 | 最初に通す実装・検証 | 合格と呼ぶ前に残すもの |
| --- | --- | --- |
| **全体P0：Studioの実セルフビルド**（#2831／#4583） | 非PluginのStudio Build Subjectを既存BuildExecution／ArtifactSetへ結び、**Stage1の実ProcessがStage2 Desktopを生成**し、そのStage2をWindows WebView2で起動する | [Windows部品試験 #4587](https://github.com/hat47x/tei-platform/pull/4587)の成功だけではStage2再構築とみなさない。実Child、Builder、Toolchain、生成物のByteと受領先を同一の試行で照合 |
| **並行P0：通常製品入口の実Read**（#2586／#1251） | RA-0／1／2RのReference結果を入口の基線とし、RA-2Pで通常`tei`→選択Provider／実DB／SQL・型付き引数→Function Data Contextを実行。RA-3でTableとAggregate等の異なる二Consumerへ渡す | [RA-0 Draft #4626](https://github.com/hat47x/tei-platform/pull/4626)のE1 `sqlgen`依存拒否（#1182）を残し、参照PGの成功やContextの`partial`を実Consumer・全件取得の成功に読み替えない |
| **CLI先行の小実証：TEI自身による生成**（#2621／#951／#2831） | 既存の[CLI先行計画 #4676](https://github.com/hat47x/tei-platform/pull/4676)を使い、同名Node二つ・別IDの多重有向EdgeとRuleを、Sourceから**実際の判定ロジック**へ生成。向き変更／ID重複／レイアウトのみの変更を対照にする | `*.tei.md`の正式Readerが未対応なら`unsupported`。Goへの委譲だけを自己実装と数えない。選択Pluginの実Call、生成コードの由来、固定した義務の分母、再生成・保守負荷を別記録 |
| **P1：Plugin説明と公開モデルの探索**（[#4679](https://github.com/hat47x/tei-platform/issues/4679)／#951） | 上位A・利用側Bの二Pluginを固定し、Aが公開したContract／Graph／Manual索引へ、Bのread-only Inspectから正しい版で辿る。短いProduct Skillは既存の実コマンドの発見方法だけを案内 | 非公開文書・図・上位依存の存在情報を漏らさない。閲覧可を再公開可・実行可へ昇格させない。新Docs Registry／未実装CLIコマンドを前提にしない |
| **P1：横断Concernと専門計算の適合**（#4198／#3509／#4660） | main統合済みの[Application Graph設計 #4681](https://github.com/hat47x/tei-platform/pull/4681)では、まず一つのRoute／Entryに対するread-only適用表を作る。計算側は[SQLite Window実DB試験 #4670](https://github.com/hat47x/tei-platform/pull/4670)を基線に、必要な入力範囲とProvider能力を調べる | 計測の挿入・同意・二重発火、外部Solver、NoSQLでの同等性、通常CLIの実計算・Consumer受領は未検証。新Aspect Weaverや第二Query Engineを導入しない |

### Web表示の共通契約を、現在のInspector一件で検査する（2026年11月16日、P1）

[Web標準UI横断設計 §§18〜19](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)で、表示技術の比較に先立って **WEB-P1a：検証済みInspectionからread-only ViewModelを導出する** 最小実装を定めた。出発点は現行 `reference/tei-studio-workbench/main.ts` の選択Event→Catalog資格→`responses.run("inspection")`→実Host Inspect→`readInspection`→表示である。TypeScriptの純粋なPresenterと既存テストだけを先に変更し、Wails Bridgeの追加、Source Readerの再実装、Litへの置換、業務Meaningの新正本を同時に行わない。

**WEB-P1aの合格条件**は、同一Subject／Catalog／Host応答から表示文書・版・Source状況・利用制限が変わらず導出され、異Kind・Source Index版不一致・Reader error・部分取得・偽Grantを誤って合格へ変換しないこと。**WEB-P1b**はFocus／Pinの応答laneとEditorの未保存状態を保護する。Source位置の `source-locations.ts` は既存のread-only検証を再利用するが、画面表示と原文再取得・書戻しの資格を分ける。Node試験、Browser、実Windows WebView2、生成Stage2の受入は別票で記録する。

**WEB-P1a実装差分と配布への停止線**：既存`readInspection`を変更せず、別ファイル`inspector-presentation.ts`に表示専用の`presentInspection`と局所試験を追加した（WEB-P1a-1）。現段階ではWorkbenchの`main.ts`から未接続。`presentation.ts`を更新すると生成PoC Bが固定した歴史的な依存ClosureのGit blobに一致せず、Windows CIが`workbench_closure_revision_mismatch`で停止することを確認した。この失効を回避するために旧Pinを上書きせず、今回の差分は独立ファイルへ切り出す。WEB-P1a-2は新Closureを明示的に資格化し、Node24試験／型検査／esbuild、正規JS／HTML／CSS／第三者通知、Wails埋込Bundleのbyte一致、実Consumerを別々に検証する。Focus／Pin、Source実Open、公開Web、Stage1→Stage2は独立した受入とする。

**WEB-P1a-2の実装準備と検証の区切り**：[Web横断設計 §20](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)で、前回PR #5173のCI事実（埋込Bundle・Windows Smoke成功／Host・全体健全性の一部失敗）を資格別に整理し、旧`WORKBENCH_NATIVE_CLOSURE`を保護したまま新Presenterを実画面へ接続する手順を確定した。まず既存Readerと独立Presenterの組合せに、同名異Kind・別Workspace・同版異Subject・明示NULL・partial／unfetchedを検査する局所回帰を加える。画面接続は別PRとし、Node24、実esbuild、Wails埋込JS／HTML／CSS／第三者通知のbyte一致、Static Compositionの新閉包、通常／生成Consumerを同HEADで再資格化する。局所Presenter試験では新Workbenchの配布をPASSとしない。#5168のFocus／Pin独立Expectedを再利用し、内部Inspectorの本文をHTTP公開する際はAudience／Disclosureが別途受理されるまでは転送しない。

**WEB-P1a-2aの具体的な検収**：[Web横断設計 §22](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)に基づき、過去のPinを改変せず、`inspector-candidate.mjs`が元`main.ts`・Reader・独立PresenterのGit blobを一致検査した後、Catalogの適格性検査と表示を一体化した`readInspectorPresentation`を成功時の経路へ接続した別Sourceを導出する。出力の上書きは禁止し、入力改版・固定Closure不整合を拒否する。Workbench埋込CIでは正規Bundleの一致検査を残したまま、候補の型検査・別esbuild・実依存入力・旧埋込JSとの差分を確認する。ここまでを**候補ビルド**とし、実画面の採用判断、新しいSource Closureの正式資格、通常／生成WailsでのConsumer受領はWEB-P1a-2bに分離する。SL-1a（Source位置Presenter #5212）やPin/後着#5168は独立のConsumer課題として再利用し、内部Inspectorの内容はAudience／Disclosureの現在資格なしにWeb公開しない。

**WEB-P1a-1bのコード受入**：[Web横断設計 §21](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)の`readInspectorPresentation`を既存の独立Presenterに追加し、Catalog不在・曖昧、同名異Kindの応答、非read-only、Source Index旧版、制限欠落、表示先Workspaceの入力不正を、既存`presentation.test.mjs`のNode回帰で拒否する。検証済み結果だけを別Subjectへ表示し直す誤配線を防ぐため、現在の選択Contextと検証を同じ関数に渡す。これはread-onlyの局所受入であり、現行`main.ts`・歴史的`presentation.ts`・正規Bundle・旧Closureは変更しない。Source位置Presenter #5212とPin/Focus後着 #5168を別の既存Evidenceとして使い、WEB-P1a-2の実画面・Source閉包・生成Bundle・Windows Consumerと公開Web Disclosureは未検収のまま維持する。

**生成Inspector Readerの未接続を別Gateとして扱う**：PR #5303の同一HEADではWorkbenchの正規Node24 Build／埋込byte一致はsuccessだが、複数の`cmd/tei-studio` Go Jobが`TestEmbeddedWorkbenchCarriesTheCurrentGeneratedInspectionReader`で停止した。既存テスト・生成Reader・埋込JS・`main.ts`・`build.mjs`のGit blobは分岐元と同じであり、今回のPresenter変更が直接原因ではない。WEB-P1a-2ではSource契約のDigest→生成Reader一件→実呼出し→正規Bundle→通常／生成Consumerの順に受入する。配布byte一致のみを生成部品の実組込みに昇格させず、既存Goテストの拒否を回避しない（[Web横断設計 §21.3](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)）。

**WEB-P1a-2bの受入順序：Reader同値化を先行**：[Web横断設計 §23](../design/WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md)の現行コード照合では、手書きReaderにある必須authorityLimitsの検証が生成Contract・生成Readerに無く、sourceStatusの型検査にも差がある。まずW-Rで生成元Contract／既存Transform／生成TSを同じ保証へ揃え、同一Fixtureの正負例で確認する。次にW-Bで一体型Presenterと生成Readerを単一実行経路へ接続し、過去の固定Closureを保存したまま正規Bundle・Digest・Marker・重複Reader不在・埋込byteを新HEADで検査する。最後にW-Cで通常・生成Studio・実Windows WebView2を独立に受領する。#5303／#5306の局所達成をW-R/B/C、Source Open、HTTP Disclosure、正式Stage1→Stage2、実Providerへ流用しない。#1180／#2514、#997／#1824、#2831／#4583の既存Ownerで検収し、新Host・第二正本・新Hard Gateは作らない。

後続の**WEB-P2**はCLI direct／Studio Host／HTTPの同一Operationを一つのread-only実Consumerで比較し、Actor／Audience／Disclosureと現在Providerの選択を別資格で検査する。**WEB-P3**は公開可能なB2C説明Facet一件をTarget Head Slotと実Asset Memberへ接続する。両者をUI Framework選定やDesktopセルフビルドの前提条件にしない。担当は#997／#1824／#1158／#951／#3509、反証は既存#1180／#2514。ここでの追記は実装引渡しであり、製品の新しいE2E試験合格ではない。

### 図解のP1：定義・生成・実Attemptを証拠つきで比較する（2026年11月15日）

[プロセス実行図の因果・意味保存・証拠照合](../design/PROCESS_EXECUTION_CAUSAL_PROJECTIONS_2026-11.md)の§10〜61に、他の標準Data・Node／Plugin配線・業務Process／REA・Rule・セルフビルドの議論を接続した。異なる図を一つの実行エンジンで統一するのではなく、**Sourceからの投影、Targetへの生成、実際の呼出し、独立した受領の間にどの根拠が必要か**を、対象に応じて切り出す。部分取得から「不存在」や「すべて成功」と推測する図は不合格とする。

**方式の選択と証拠の表示（§40〜44）**：既存の型付きRuleを評価する汎用Functionと、RuleからGoを生成する方式は対立しない。判断・実Read・NULL／未取得・エラーが同じ意味を守れる範囲で比較し、解釈ならEvaluatorの実装版と今回読んだモデル、コード生成ならGenerator／Build Input／実Artifact、外部Providerなら実Called／Grant／Effectを別に確認する。最初は固定`quantity_positive`の一Ruleで既存`validationeval.Evaluate`と`validationgen.GeneratePositive`の局所結果・Read先を比較する。main済み#5051の原文同梱・#5058の実CLI inspectは限定成果として保持し、ScenarioのOperator選択Pinは現行mainのPlan／CLIに実在する。Builder入力取り違え#5056とN2実TEI起動#5059も、各々の限定された受入範囲で扱う。**新Interpreter／Optimizer／Hostを製品P0へ追加しない**。

**実装用の反証と保存・通知の段階（§45〜47）**：main済み#5051で実Source byteを原文コピーとしてBuild Sourceへ収録し、実Binary内Hashまで確認できた事実と、main済み#5056の生成Go／Builder入力の取り違え拒否、#5042/#5052の11依存Sourceを固定した生成Workbench実Windows Consumerを、**別々の受渡しの証拠**として扱う。原文コピーの正しさ、Builder実消費、Binary内同梱byte、Consumerが実際に利用したArtifactの同一性を確認するまでは一つのE2Eに結ばない。画面・保存処理は定義→取得・表示→編集→保存前検査→トランザクション→Commit→非同期→開示をProcess／Operation／Effectで説明し、段階を跨ぐGrantやReceiptを捏造しない。EC-01〜08の反例（別Source、説明改版、生成Go差替え、同Resultでの実装変更、Binary Hashの資格、旧Workbench依存、汎用評価との差、ACK喪失）を既存#1180/#2514と該当Ownerへ渡す。新Engine／Graph Store／Expected正本を作らず、通常CLI実Provider R3・正式Builder R2-P・Stage1→Stage2実WindowsのP0を優先する。

**抽象経路による不変条件検査（§48〜52）**：生成後の関数名やNodeの描画IDではなく、既存#1180/#2514の安定Test ID、Qualified Subject、Guard／Preconditions、経路上のInvariants、独立Expectedからテスト対象を定める。まずmain済み#5087の`quantity_positive`に対する汎用Evaluatorと生成Go Binaryの五入力・実Read一回、および#5056の生成Go／Builder配置不一致拒否をAP-01〜08へ読み取り専用で対応付け、同じ試験を再実装しない。到達可能性、実際の通過、状態・Effectの保存、実Consumer受領を分離し、静的GraphやASTだけで未観測の作用を成功・不在と判定しない。次に#5101の複合Port／Field／AdapterのIdentityと秘匿範囲、#5103の粒度・分類・完全性の変化を、同一抽象経路の不変条件として既存Fixtureで検査する。旧生成Scenarioの選択Pinは現行mainの実装を根拠とし、A→B→Aの履歴失効や正式Provider／Host Grantは別に検収し、Studioの正式Stage1→Stage2／通常CLIのactual Providerを別P0とする。新Test Runner、Graph Engine、メソッド名Registry、Trace Store、第二Expected正本を設けない。

**実Read対象を含む経路資格（§53〜56）**：main済み#5118では、`tei.authoring/v1`のData項目定義表と隣接Ruleを同じLoad／Source Indexから選び、汎用Evaluatorと通常`go build`でコンパイルした生成Goの別Process Binaryを比較した。正値・0・負値・負の0・NULL・未取得についてResult・Error・Read ID・回数を観測し、**同じResultと同じRead回数でも、`allocation`ではなく`person_id`を読んだ実装は不合格**とする負例を設けた。この限定的な実証を#5087の別Ruleに対する`tei self-build`実証と一つのE2Eへ合算しない。次はQ-1〜5として、実Read IDと独立Expected、現行mainの組織型付きRelation回帰、Scenario Operator選択Pin、実CLI／直接Operation／Studio Hostの三入口試験、およびmain #5101とService Flow §12の型付きPort／Field／Adapterの取得ScopeとDisclosureを既存Ownerの小さな反証へ分ける。P1の照合図は確認済み／不一致／不足を区別し、実Provider／正式Builder／Audience／Effectを偽装しない。追加のRead Trace Storeや万能Graph Runtimeを設けず、正式R2-P、通常CLI実Provider R3、非Plugin Studio Stage1→Stage2実WindowsのP0を優先する。

**実装用の反証と保存・通知の段階（§45〜47）**：main済み#5051で実Source byteを原文コピーとしてBuild Sourceへ収録し、実Binary内Hashまで確認できた事実と、main済み#5056の生成Go／Builder入力の取り違え拒否、#5042/#5052の11依存Sourceを固定した生成Workbench実Windows Consumerを、**別々の受渡しの証拠**として扱う。原文コピーの正しさ、Builder実消費、Binary内同梱byte、Consumerが実際に利用したArtifactの同一性を確認するまでは一つのE2Eに結ばない。画面・保存処理は定義→取得・表示→編集→保存前検査→トランザクション→Commit→非同期→開示をProcess／Operation／Effectで説明し、段階を跨ぐGrantやReceiptを捏造しない。EC-01〜08の反例（別Source、説明改版、生成Go差替え、同Resultでの実装変更、Binary Hashの資格、旧Workbench依存、汎用評価との差、ACK喪失）を既存#1180/#2514と該当Ownerへ渡す。新Engine／Graph Store／Expected正本を作らず、通常CLI実Provider R3・正式Builder R2-P・Stage1→Stage2実WindowsのP0を優先する。

**抽象経路による不変条件検査（§48〜52）**：生成後の関数名やNodeの描画IDではなく、既存#1180/#2514の安定Test ID、Qualified Subject、Guard／Preconditions、経路上のInvariants、独立Expectedからテスト対象を定める。まずmain済み#5087の`quantity_positive`に対する汎用Evaluatorと生成Go Binaryの五入力・実Read一回、および#5056の生成Go／Builder配置不一致拒否をAP-01〜08へ読み取り専用で対応付け、同じ試験を再実装しない。到達可能性、実際の通過、状態・Effectの保存、実Consumer受領を分離し、静的GraphやASTだけで未観測の作用を成功・不在と判定しない。次に#5101の複合Port／Field／AdapterのIdentityと秘匿範囲、#5103の粒度・分類・完全性の変化を、同一抽象経路の不変条件として既存Fixtureで検査する。旧生成Scenarioの選択Pinは現行mainの実装を根拠とし、実Provider／Owner意味受理へは拡張せず、Studioの正式Stage1→Stage2／通常CLIのactual Providerを別P0とする。新Test Runner、Graph Engine、メソッド名Registry、Trace Store、第二Expected正本を設けない。

**方式の選択と証拠の表示（§40〜44）**：既存の型付きRuleを評価する汎用Functionと、RuleからGoを生成する方式は対立しない。判断・実Read・NULL／未取得・エラーが同じ意味を守れる範囲で比較し、解釈ならEvaluatorの実装版と今回読んだモデル、コード生成ならGenerator／Build Input／実Artifact、外部Providerなら実Called／Grant／Effectを別に確認する。最初は固定`quantity_positive`の一Ruleで既存`validationeval.Evaluate`と`validationgen.GeneratePositive`の局所結果・Read先を比較する。main済み#5051の原文同梱・#5058の実CLI inspectは限定成果として保持し、選択鮮度#5054は未統合であり、Builder入力取り違え#5056とN2実TEI起動#5059はmainに統合済みとして各々の受入範囲を分ける。**新Interpreter／Optimizer／Hostを製品P0へ追加しない**。

**値の状態と部分取得を守る検収（§57〜61）**：main済み#5142は`validationeval.Decide`で`present`／`null`／`not-fetched`とRelationの`complete`／`partial`を区別し、追加Readで結論が変わり得る場合は理由付きの「判定できない」とする。一方、取得済み二行で確定した一意性違反は、未取得行があっても不成立と判定できる。#5143の記録例表は`tei validate`のExpectedの照合に用いるもので、例の行を実DBの完全取得・実Providerの受領へ転用しない。#5146の暦日`not-after if present`と、審査中#5148のRelation期間重複は別の意味・取得範囲・Group Keyで検証する。次はKD-01〜07を既存`Decide`、`CheckRuleExamples`、Source Index、生成Go実Build回帰へ対応付け、**Read ID／値の状態／Coverage／Scope／Expected／Actualを示す小さな読取専用の照合**に絞る。生成Goの正値Rule局所同値を、状態付きRule・日付Rule・実DB Providerまで一律に広げない。正式R2-P、通常CLIのactual Provider R3、非Plugin Studio Stage1→Stage2実Windowsは独立P0に残す。

最初の実装担当は#1124／#2497／#4198（読取専用図解）と#988／#1121（選択済みRule・Go生成）である。固定した一Ruleの現在のSource／型／Read範囲をCLI/Headlessで表示し、未接続のBuilder・Provider・Effectを未確認のまま示す。同じ入力・Rule IDで参照Attributeを一因子変更し、生成Go／実Read／判断と旧Evidenceの失効を既存#1180／#2514へ返す。Generator自身のGo構造をTEIの意味候補へ戻すP1 dogfoodingは別Subjectとして進める。**Go AST・図の一致、Mock、別HEADのCI成功を、通常CLIの実Provider／Stage2実Windows受領へ加算しない。**

**今回の実装引渡し**：§16〜19では、Rule→Guard、Event→Batch、Effect→通知という異種境界で、型・粒度・時点・配送・現在Grant・Receiptの保証を勝手に繰り上げない。C0/C1は既存Rule読取・生成Goの一因子変更、C2/C3は合成のpartial入力・Effect unknown・Provider取り違えを反証、C4は同じSubjectをCLI/Studioへ読み取り専用で投影する。最初の票は一問・一Subject・現在のSource/観測範囲と不足の理由に限定する。合成のEffect反例は実DB Commitや実通知の成功根拠にしない。既存#4198/#1130/#1174/#4495/#1180/#2514へ受入を返す。

**新たに明確にした受入条件（§20〜24）**：次のOperationを「実行可能」と表示する前に、定義・入力Contextの取得範囲・選択Provider・現在Grant・先行Effect・Audienceを各Ownerの根拠に照合する。非同期のJoin／Batchでは業務時点、Read Snapshot、実Attempt、受領時点を混同せず、問いに必要な原因がそろった範囲だけを説明する。中断後は純粋計算の再評価、Checkpointからの継続、外部Effectの照会と再試行、補償、結果の再配送を別の操作とする。**最初の製品差分はC0〜C1のRule一件**で、同一Source・型・Read・生成Goのread-only照合と一因子変更の反証を既存CLI／Inspectorへ加える。C2〜C3の部分入力・Provider不一致・Effect unknownはまず合成Fixtureで止め、実DB／通知成功へ昇格させない。C4の実Consumer受領は#4495/#1251/#1824/#2831/#4583へ分けて検収する。独立Expectedは#1180/#2514を用い、新Scenario正本・Runner・全般Ready APIは追加しない。

**現行製品に基づく最短のP1差分（§25〜29）**：mainに統合済み#4980の実`tei inspect`正負試験を出発点に、`semantic-validation:sales.order_line.quantity_positive`のSource位置、元byte／Fingerprint、型付き属性、Authority Limitsを、CLI JSON／Inspector／小さなNode図の同一Subjectとして照合する。**同じRule IDの未公開Capabilityと、`text` Fence内だけのRuleを正式な定義へ昇格させない。** `ReadWorkspaceSubject`が同一Loadで取得するModel Revisionと、現行CLIの`worldFingerprint`／`sourceIndexFingerprint`は別物であり、製品CLIに存在しない版を想像して「同じSnapshot」と扱わない。まずread-only／現行契約のFit/Gapと同名異Kind・古いPin・Source改版の独立Expectedを一件で示し、Read Footprintと生成Go、正式Builder消費、実Provider呼出し、別Consumer受領は各Ownerの証拠を順に結ぶ。実Builder／Provider／Effect未接続を成功扱いせず、新Core型・Runner・公開API・Hard Gateを追加しない（#1124/#2621/#988/#1121/#4544/#4495/#1824/#1180/#2514）。

**実装基線の更新（§30〜34）**：#4980の実`tei inspect`とは独立に、#5007で選択済みOperator実装の局所Call、#5009で選択済み`quantity_positive`由来Goの通常製品`tei self-build`・Build Intent・実Binary判断がmainへ追加された。これらを同じRule／Attemptの縦断E2Eと合算しない。まず**Manifestの実装選択A→Bだけが変わり、Canonical Worldは変わらない場合に、旧生成Scenario Commandが古い選択で起動されることを拒否または再資格化する**E1を#4359/#951と並行PluginのCPW-11へ渡す。入力0で`non-negative`と`non-zero`の結果が異なる独立Expectedを用い、World Fingerprint一致を現在の実装選択資格に転用しない。E2のRule→Go→Buildは実Binaryの局所成功と元Markdown／Generator版の正式Build Plan束縛を別票にし、手書きDriverを自己構築の生成部分に数えない。E3の組織MembershipはvalidAt／knownAt、recordedAt／observedAtと二Occurrenceの並存を区別し、隔離PostgreSQL候補と製品正式Queryの受入を分ける。E4のCLI／Studio／AI表示では古いPin・開示・Audienceを維持する。新しく共通Runtime／証拠Storeを作らず、P0を優先する。

**証拠の照合資格と現行製品の受入（§35〜39）**：次の実行図P1は、既存`tei inspect`のQualified Subject・Source byte／位置・型・Authority Limitsから、確実に言えるEdgeと未確認Edgeを区別するread-only表示に限定する。#5037の実CLIと直接Operationの結果一致は共通ReaderのTransport同値であり、独立ExpectedやProvider実Callではない。#5038のREA実Evidence端点照合は技術的参照整合であって業務Relation／Effectの受理ではない。#5027の組織二時点隔離PG候補はOccurrence／validAt／knownAtを区別し、正式Query・Grantを代行しない。#5025の実WebView2 Pin再読込負例は現在観測の再資格化を示すが、Stage1→Stage2受領ではない。**選択A→Bで旧生成Scenarioを拒否するGo実装は#5054が審査中**のため、mainでの既定保護として数えない。新規共通証拠Store・万能Status APIを作らず、同一Load・同一Subject・実Producer・取得範囲・選択鮮度・Audienceを既存Ownerの証拠から照合する。検収結果は既存#1180/#2514と#4198/#1124/#951/#1824へ返し、通常CLI R3／正式R2-P／Stage2実Windowsの既存P0を優先する。

**実現方式と証拠の受渡し（§40〜44）**：標準Rule／型付きSourceは、既存`validationeval.Evaluate`による汎用評価と、`validationgen.GeneratePositive`による生成Goの二経路を別々に実証できる。コード生成が必要な場合と単純なパラメータ評価で足りる場合を選べる余地を残すが、これを口実に新Evaluator／Runner／DSL選択構文を先行しない。main済み#5051では原Markdown byteの同一Load検査、`//go:embed`付きSource Closure、実Binary内SHA-256の確認まで到達した。ただし元LocatorとReader／Generator実装資格の正式Build Plan束縛は未受理。生成Goをコンパイル可能な別byteへ入れ替える#5056と、選択A→B後に旧Scenario Commandを拒否する#5054は**未マージPR**として継続し、mainの合格としない。#5042/#5052の11依存Source／Lockを固定した生成Workbench PoC Bの実Windows受領は限定的に検証されたが、Rule Binaryと同一Artifactの一往復でも正式Stage1→Stage2でもない。次の実装差分は既存テスト内部のEC-01〜08（別Source、同Go／説明改版、生成Go／実Builder不一致、同Resultの実装切替、Binary原文Hashの限界、UI旧依存、汎用評価との比較、Effect unknown）を#1180/#2514へ渡し、定義→Read→編集→保存前→DB操作→Commit→通知→開示を別資格として表す小さなread-only照合票を作る。Source出典の再確認・Artifact再利用・現在Grantを分離し、正式R2-P／R3とWindows Stage2を引き続きP0とする。

P0は引き続き、#4495の公開pure Entry→actual Provider→通常CLIの実二入口と、#2831/#4583のStage1実TEI→Stage2実Windows WebView2を優先する。図解・編集・REA・BRMS・ETLの全対象対応をP0の新しい前提にしない。

### TEI自身の実装をモデル・図・DSLへ折り返すdogfooding（P1、既存P0と並行）

[実装コードの意味保存と自己記述dogfooding](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)では、**現在動いているTEI自身のGoコードを観測し、既存の標準Data／Function／Business・Rule／Processへ対応付けて、図表・DSL候補を導出する**ことを検証対象に加える。単にDSLからGoを生成したり、構文木を図にしたりするだけでは合格としない。業務判断、Read／Failure、Generator自身の責務、Plugin／Build／実Consumerの証拠を分け、元Sourceへの対応と未理解の実装範囲を示す。

最初の対象は実在する`validationgen.GeneratePositive`（**生成Function**）と、そこから生まれた`EvaluateSelected`（**評価Function**）の二つである。まずGo AST・型と実Go結果からread-onlyの構造候補を抽出し、既存`quantity_positive`のDSLとGraphvizの対応を照合する。その後、正値／0／負値／NULL／未取得、Rule条件変更、説明文だけの変更を独立Expectedで比較し、実生成byte→正式Builder→実Providerへ段階的に接続する。**コードから推測した意味や図をOwner受理・実行許可に昇格させない。** TEIで実際に置換できた判断・実装責務、残る手書きGo、変更時の労力・性能を測る。新しい逆コンパイルEngine、第二Meaning正本、汎用Runnerは追加しない。

このP1は通常CLIの実Provider／独立Consumerと、Studio Stage1→Stage2実Windows受領の**P0を待たせるHard Gateではない**。既存#2619/#2620（構造）、#988/#2621（DSL）、#1121/#4544（Generator/Builder）、#1180/#2514（独立Expected）、#2831/#4583（Studio）へ分担する。現段階は設計・検収条件であり、実Code→DSLの製品機能を実装済みとはしない。

### 宣言の役割を見分けるP1（2026年11月15日）

[文書手法からアプリケーション抽象への横断設計§8〜12](../design/APPLICATION_ABSTRACTION_DOCUMENT_METHOD_WEAVING_2026-11.md)をP1の検証入口とする。文書の記述Role、MeaningのShape／Law、実装のBindingを分ける方針は維持する。main済み#5118/#5132はData表由来RuleのP（直接評価）／G（生成Go）を六入力で実Binary比較し、**関数名を変えても同じRuleを評価できるが、同じ結果で別Attributeを読んだ場合は不適格**と示した。今回の追加Go回帰は、その一実Binaryの出力に試験内のCase IDとRead State（present／null／not-fetched）を加え、メソッド名変更・誤参照・NULL／未取得を独立Expectedで区別する。§11〜12のDW-17〜21を既存#1180/#2514へ引き渡し、正式なScenario ID生成機能や状態付きDecideのG/P同値、実Provider／Effectの成立は主張しない。正式R2-P、通常CLI R3、Studio Stage1→Stage2のP0は維持し、新Engineや追加Hard Gateを設けない。

[宣言的構文の合成契約§18〜20](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)の実装引渡しは、**表面が同じでも定義・事実・要求・実現選択・実観測を混ぜない**ことから始める。最初の対象は、選択済みMarkdown Rule一件と、その元Source・型・論理Readである。Data項目定義表のPR #5010は採用・統合確認後に対照へ使い、業務記録の表を自動的にData定義へ変えない。

| 小さな受入単位 | 得るもの | 失格となる短絡 |
| --- | --- | --- |
| **P1-A：ReaderとRole**（#2621／#988） | 同一Rule IDの定義Occurrence、元byte／Reader、既存Typed Meaning。追加のData表は受理された実経路からだけ読む | 表の列名だけで意味を確定、同一IDの二重Definitionを黙殺、他Workspaceと合一 |
| **P1-B：接続理由のread-only投影**（#1124／#2497／#4198） | 既存Source／型／Readと、不足しているProvider・Builder・権限の理由を一問一対象で表示 | 「構造適合」を「実行可能」へ昇格、partialから不在を断定、描画Edgeを実Dispatchにする |
| **P1-C：実Builder／実Callの別検収**（#4544／#4495／#951） | R2の生成Go実byte→実Builder消費→Artifact／Consumerと、R3の選択Provider→実CLI Callを別々に観測 | 別AttemptのPASS合算、選択B／実Call A、A→B→Aの旧証拠復活 |

正例・負例はDC-21〜26を既存#1180／#2514へ引き渡し、実装から期待値を逆算しない。P1の診断表示が完成しても、既存P0の通常製品CLI・実ProviderおよびStage1→Stage2実Windows受領の完了を宣言しない。追加のGrammar・Writer・Hostを着手前提にしない。

### P1：構文汎化を実製品の出典照合につなぐ（2026年11月15日追補）

[宣言的構文の合成契約§21〜23](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)を、前節のP1-A〜Cへ追加する**実装判断**として接続する。現行mainには印付きData項目定義表の製品Load回帰、Operator実選択／局所Call（#5007）、生成Ruleの通常tei self-build（#5009）、原DSL Sourceと生成Go ASTの同時照合（#5020）が存在する。ただし、Data表の原提案PR #5010は未マージであり、実在するコードの所在と提案PRの状態を混同しない。

| 既存の実装担当に渡す問い | 最初の確認方法 | 受理しない短絡 |
| --- | --- | --- |
| **P1-A／Reader・Role**（#2621／#988／#1018） | 現行の明示選択Readerで一つのDefinitionを読み、印のない表を説明として残し、旧DSLと既存Meaning／Source位置を比較 | Data表を読めたという理由で業務記録も定義化、選択Languageを自動推測 |
| **P1-B／Operator Law・選択の鮮度**（#988／#4359／#2514） | 非負と非ゼロの実装を境界値0で区別し、実装の選択・実Call・意味的適合を別Expectedで確認。manifest変更後の旧Scenario Commandを拒否 | 型適合とCall成功だけで業務Rule適合を承認 |
| **P1-C／Build出典**（#1121／#4544／#2595） | 一Ruleの元Markdown・Reader・Generator・生成Go・Build Intent・Builder実入力・最終Artifactを同一Build Attemptで照合 | #5009の実Binary試験だけから元Source/Generatorの完全束縛を推定 |
| **Studio投影**（#1124／#1824／#4583） | 既存Inspectで確認できる欄だけから一問一Subjectのread-only表示を作り、未取得・不一致・古いPinを区別 | GUI表示だけでSource編集や実Provider・Windows Stage2実行を認定 |

DC-27〜32は#1180／#2514の既存独立Expectedへ引き渡す。最初に実装するのは既存Reader／Ruleの検査可能な経路であり、汎用Node Editor、Markdown表の全面Writer、第二のPlugin Resolverは作らない。全体のP0は通常CLIの公開pure Function→実Provider→独立Consumerと、Stage1によるStage2 Desktop実Windows再構築のままとする。


### P1：Data定義表の製品Inspectを最小実装で確認（2026年11月15日）

[宣言的構文設計§24](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)を受け、既存Data項目定義表のWorkspace Loadから**一つのSource、三つのSubject（Data／Attribute／Rule）、製品Inspector、Source Indexの原byte位置**までを追加のGo回帰で照合する。内部のReader選択記録とInspectorの出典表示を同じLoadから確認し、Studioがまだ公開していないLanguage列を架空のUI機能として扱わない。

実装票はinternal/operations/inspect_markdown_data_table_source_evidence_test.go。印のない例表からDefinitionを生成しないこと、Ruleから公開Capabilityを推測しないこと、説明段落だけを変えた場合に型付き意味を保ちながらSource revisionが変わること、A→B→Aで旧Grantを復元できないことを独立の問いとして扱う。テストファイルの存在とexact HEADのCI合格を区別し、他のReader・SQL／Query・Persistence・生成Artifact・外部Providerへ合格を拡大しない。

このP1の次段は、Product Inspectorが実際に返せるSourceと意味の列だけを使ったread-only診断である。R2-Pの元宣言→実Builderへの出典束縛、R3の公開Entry→実Provider、Studio Stage1→Stage2実Windowsは従来の並行P0とする。新たなGrammar／Reader Registry／Graph Runtime／Writerは前提にしない。


### P1：Data定義表の実CLIと共通Operationを一致させる（2026年11月15日追補）

[宣言的構文設計§25〜26](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)の具体化として、cmd/tei/cli_inspect_markdown_data_table_process_test.goに**実OS Processでのtei inspect→既存operations.InspectSubject結果との一致**を検査するGo試験を追加する。main済み#5037のRule実CLI／直接Operation照合と対になる、別表層Data項目定義表の最初の製品Consumer確認である。

試験ではData／Attribute／RuleのCanonical、Source Roleと原byte位置、権限制約を照合する。印のない例表やRuleと同じIDのCapabilityはNot Foundで拒否し、説明文だけを変更した後は同じMeaningのまま新Source Fingerprintを返す。**CLIのread-only出典と、公開Function／Plugin Providerの実Callは別資格**とし、Studioが実行・編集・外部開示を許されたと推測しない。

並行する#5051は選択元Markdownのbyteコピーを生成Goの実Build入力に含める限定試験、#5052は生成PoC Bの実Windows WebView2成功を記録したもの。前者は正式R2-Pの元ファイルLocator・Reader・Generator出典閉包全体を、後者は非Plugin Studio Stage1→Stage2セルフビルドを保証しない。次に製品として受け入れる一件は、**元宣言→実Build入力と実Consumerの対応を同じAttemptで証明**することであり、通常CLI実Provider／Stage2を並行P0に保つ。

この追補に伴う新試験の実合否はexact HEADのCIで別途確認する。DC-33〜38は既存#1180／#2514の独立Expected候補へ引き渡し、新しいGrammar／Graph Runtime／Registry／Hostは作らない。


### P1：Data表とRuleの汎用評価・生成を同じ意味で照合（2026年11月15日）

[宣言的構文の合成契約§27〜28](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)のG（コード生成）／P（パラメータ実行）／D（外部委譲）の区別を、既存Data定義表と隣接Ruleの実装票へつなぐ。internal/operations/inspect_markdown_data_table_rule_evaluation_test.goに2つのFocused試験を追加し、同じ製品Loadから一つの型付きValidationを解決する。

Pは既存validationevalで正値・0・負値・NULL・未取得の五入力と論理Read先を確認する。Gは同じRuleから既存validationgenで生成したGoの参照先と条件を検査する。ただし**今回の生成Goを実ビルド／起動して比較する試験ではない**。Data項目表のallocation型をdecimal→textへ変える一因子負例では、Validatorの拒否とGo生成拒否、Source／World版の変更を別に確認する。

DC-39〜40を既存#1180／#2514の独立Expectedへ接続し、DC-41は実BinaryとのRead Footprint一致を要求する次段候補とする。元宣言→Generator→実Builder入力→Artifactの正式R2-P、通常CLI実ProviderのR3、Studio Stage1→Stage2 Windows受領は並行P0であり、Pの評価成功をGの自己生成達成率へ加算しない。対象HEADでGoテストとRepository Healthを確認するまで新たなPASSを主張しない。

### P1：Data表のRuleを実Binaryまで二方式で照合する（2026年11月15日）

[宣言的構文の合成契約§29](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)の最小実証として、印付きMarkdown Data項目表のallocationと隣接Ruleを同一Workspace Load／Source Indexから選択し、既存汎用Evaluator（P）と、既存生成器が作ったGoの実Binary（G）の正値・0・負値・負の0・NULL・未取得を独立Expectedで照合するFocused試験を追加する。実装票：internal/operations/inspect_markdown_data_table_rule_binary_parity_test.go。

**結果の一致と読取対象の一致を分ける。** 生成Goの参照先だけをallocationからperson_idへ変更し、同じテスト値を返した場合でも、Binaryが観測したNumberの読取ID不一致で同値を拒否する。これはGraph・Plugin配線の型付きPortを接続する際にも重要な反証である。ただし、今回のSourceはテスト用のpure Sourceであり、実Provider・DB・開示範囲を検証したものではない。

G／P／Dの分類は図表実現の解釈・生成・混合・Hookの配置方法とは別軸に置き、方式切替え後の旧Artifact再利用、現在Grant、Ownerの意味受理を同じPASSへ統合しない。DC-42〜45を既存#1180／#2514へ接続し、今回の実行可能な対象はDC-42／43のみとする。**追加テストのGoビルドとCI合格はexact HEADで別途確認**する。

次の受入は正式Build Intent→Builder実入力→Artifact→独立Consumerの同一Attemptと、通常CLIの公開Entry→実Provider、Studio Stage1→Stage2の実Windows再構築である。新しいInterpreter／Graph Runner／第二意味正本やP0 Hard Gateを増やさない。

### P1：BuildPlan確定後のMarkdown改版を実self-buildで拒否する（2026年11月15日）

[宣言的構文の合成契約§30](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)の実装として、既存の選択済みRule→生成Go→通常tei self-buildの縦断回帰に、**BuildPlan解決後に同梱元Markdownの説明だけを変更する**一因子の負例を追加する。生成Goのbyteは固定し、旧plan.json／Intentを用いた実CLIがビルドを拒否し、L2-bを主張せず、成果物も公開しないことを検証する。元Markdownを戻したらSource Closure／Plan Fingerprintの記述的な一致を再確認し、既存の正常な実Builder・実Binary確認へ進む。

この追加は、#5109の「Plan確定後にgenerated.goだけを変更する」試験とは独立の検証である。Sourceだけ変わる場合と生成Goだけ変わる場合の**二つの異なる失効原因**を区別する。生成Gと既存Evaluator Pが同じ結果を返しても、旧Planで現在のBuild入力を消費してよいとはしない。型付きPluginのWhole／Field／Adapter配線、実装選択のPin、外部開示・現在Grantも別途確認する。

**今回のGo試験の合否はexact PR HEADのCIで判定**する。正式R2-Pに必要な元Locator／Reader／Generator版の完全なAttempt閉包、R3の通常CLI公開Entry→実Provider、Studio Stage1→Stage2実Windowsは未解決の独立P0を維持する。DC-46〜49のうち今回追加する実回帰はDC-46のみ。DC-48／49は#1180／#2514へ渡し、新Builder／Runtime／Evidence Storeを作らない。

### P1：Rule種別ごとのG／P対応と三値判定を区別する（2026年11月16日）

[宣言的構文の合成契約§31](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)を、mainへ入った#5142（NULL／未取得／部分取得を区別するDecide）、#5143（記録例の独立Expected）、#5146（暦日二項目のnot-after Rule）と接続する。新しいRule種別をMeaningへ採用しても、既存のGeneratePositiveが同種別を生成できると推測しない。

Focused試験 internal/operations/inspect_markdown_data_table_date_rule_realization_test.go では、既存の印付きMarkdown Data表と同じteiコードフェンスに、テスト専用の暦日比較Ruleを追加する。製品Reader／Inspectorから同じSourceへ結び付け、PのDecideで日付の順序、if present、NULL／未取得の区別、二Attributeへの実Read要求を検証する。**同じ文書内でpositiveの生成Gは可能、not-afterの生成Gは明示的にunsupported**とする。std.dateをstd.datetimeへ変更した場合はValidatorの型検査で拒否する。

今回のDC-50〜52はFocused Go試験へ、DC-53〜54は#1180／#2514の独立Expected候補へ引き渡す。現行Pの評価能力、製品Gの生成能力、外部Dの選択・実Call・現在Grantを独立した欄として扱い、P成功によるG／Dへの無音Fallbackを禁止する。実Builder／正式R2-P、通常CLI実Providerと独立Consumer、Studio Stage1→Stage2は引き続き別P0とし、追加のRule種別を新P0 Hard Gateにしない。

### P1：同じMarkdownの定義・記録例・診断を別の証拠として扱う（2026年11月16日）

[宣言的構文の合成契約§32](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)に従い、既存の異動申請のData項目定義表＋正値Ruleと同じMarkdownへ、記録例と期待値を明示して追加するFocused Go回帰を置く。実装票は`internal/operations/inspect_markdown_data_table_rule_example_validation_test.go`であり、新しいReader／Generator／Runtimeは作らない。

対象の4行は、正値・0・NULL・負値。記録例を追加しても**既存Data／RuleのCanonical WorldとDefinitionの位置は変わらない**こと、Source Indexは元byteの変更として更新されること、期待を0の1セルだけ誤らせると`RULE_EXAMPLE_MISMATCH`を例の期待セルへ返すことを検証する。さらに、値が空のNULLと、項目列を持たない未取得は別の判定不能理由として扱う。CLI／Studioが同じ診断を表示する場合も、Rule定義の編集位置と例の期待値の位置を混ぜない。

DC-55〜57をFocused試験のExpected、DC-58を#1180／#2514へ渡す。今回の判定範囲は実製品のReader、Source Index、Inspector、Rule例の評価と診断であり、実DB Reader、外部Provider、Gの実生成・Build、Dの実Call、取得範囲・Audience・現在Grant、Studioの実編集／Stage2を成功とはしない。並行する期間Rule／Contract Query Reader／Operator選択／Plugin Field投影のPRは、main統合と実Consumer確認後にだけ計画上の到達済みへ移す。通常CLI実ProviderとStage1→Stage2のP0を維持する。

### P1：観測が足りないClaimを、型が合うだけで成立させない（2026年11月17日）

[宣言的構文の合成契約§33](../design/DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)のDC-59〜66を、既存DF-P4a／DPC-16aとPlugin PC-1b／組織C1の受入へ接続する。成果物の値と型、Ruleの判定、実Readの範囲、公開Grant、実Consumerの受領は別々に確かめる。mainへ統合済みの#5148／#5149／#5156／#5166／#5168／#5181／#5210はそれぞれ異なる局所試験であり、この接合自体が製品で実行済みという意味ではない。

最初のPRは**DC-59／60だけ**を対象とする。SQLite上のRelationに四行を用意し、既存Contract Queryの二行だけを受け取るCallerが無根拠なcompleteを拒否すること、同じpartialでも既知の重複違反なら不成立を確定し、違反が見えないだけなら成立を保留することを、既存Decideと独立Expectedで照合する。Source／Query／Ruleの意味ID・Scope・時点・実Readと申告根拠を同一Attemptで比較する。Callerによる根拠検査が現実に実装されるまでは**NOT RUN／未受理**とする。

DC-61のPerson二世界、DC-62のWhole／Field Loss、DC-63のG／P／D適合、DC-64の古いStudio応答、DC-65の例による全件性誤認、DC-66のSource改版後Artifactは再実装せず、既存のOwner・Fixtureへ接続して結果を再利用する。検収は各変更HEADの実Go／DB／必要なConsumerで別々に判断する。R2-P、通常CLI実Provider→独立Consumer、Studio Stage1→Stage2実Windowsは引き続き独立P0であり、今回のP1を新しい前提条件にしない。

### P1で接続する業務判断・設計入力・数式（2026年11月15日）

これらは新しい製品P0の前提ではなく、既存の標準Data/Rule/Expression・Function Data Context・表現型を実案件に近づける**受入作業**とする。一般の保証境界は[横断統合受入境界](../design/CROSS_CUTTING_ACCEPTANCE_BOUNDARIES_2026-11-12.md)、KaTeXの具体的な受入例は[数理Toolkit計画§25](../design/CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md#25-katexの表示とteiの式意味を分ける受入契約2026-11-19)を参照する。

| 対象 | 次に確認する最小経路 | 失格となる短絡・Owner |
| --- | --- | --- |
| **BRMS相当の業務判断** | 明示RoleのMarkdown Decision Table→既存Rule/Context→生成Target結果。条件重複、未定義、partial/NULL、有効時点、Rule改訂を独立Expectedと比較 | 暗黙の行順による優先決定、Ruleの説明だけで実Commit成功を主張。#2621/#4370/#1126/#2506/#951/#2514 |
| **多様な設計入力** | 手描き業務図の写真とCSV/Excelを出典位置付き候補として取り込み、三要素分析法のモデルへ人間がReview。会議録・帳票・既存画面は経路別の観測境界を維持 | 画像解釈・列名・画面表示を受理済み意味に昇格、同名別Entityを統合。#1124/#2621/#267/#3394/#2497 |
| **KaTeX数式と演算** | [数理Toolkit計画§25](../design/CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md#25-katexの表示とteiの式意味を分ける受入契約2026-11-19)のKTX-01〜12に従い、式Source／Occurrence／Role→KaTeX描画と既存Expression／Operator／Contextへの意味束縛を別経路で検収する。マクロ、単位、精度、定義域、NULL／欠損、時点、版と出力先を区別する | 描画一致を意味受理・Go生成・実Target計算・編集許可に昇格しない。#4370/#4350/#4353/#2495/#2621/#2514 |

独立したBRMS実行Host、全資料の中央取込サービス、数式専用DBは新設しない。未取得の外部資料や未接続のReader/生成器/Consumerについて、完了を主張しない。

最初の各PRには、**既存のSourceと対象版、具体的な正例・反例、実行された入口・Builder／Provider、独立Expected、確認できたConsumer、未検証の範囲**を短い一枚の引渡しとして残す。Ownerの意味受理、現在のHost Grant、外部Effect、実DB Migrationは別資格とし、推測による補完はしない。図面・Markdown表・Graphvizは標準データへの可読な表現として使い、表示上の変更を意味や実行権限へ昇格させない。

### Script LaunchとBackend配置の製品受入：目標構成と現在の基線を分ける（2026年11月14日）

11月14日の横断検討では、Studio Desktopの**将来の設計目標**を「Wails ClientがローカルBackend子プロセスを管理し、IPCで共通Operationを利用する」構成として整理した。一方、現在の**製品P0の検証基線**は、Wails Nativeの同一プロセス構成である。[Studio配置比較 #4635](https://github.com/hat47x/tei-platform/issues/4635)と、mainへ取り込まれた[Script Launch設計 #4688](https://github.com/hat47x/tei-platform/pull/4688)／[Backend設計 #4690](https://github.com/hat47x/tei-platform/pull/4690)（[後続統合 #4706](https://github.com/hat47x/tei-platform/pull/4706)）は、この二つを混同せず、子Backend採用を新しいStage1→Stage2の必須Gateにしない。設計文書のmain統合は、子Backendの実装、製品Entryの実起動、Stage2セルフビルドの成功を意味しない。

**CLIではADR-0048のin-process既定を維持**する。Wailsには依存させず、軽量・短命の操作は共通Go Application APIを直接呼ぶ。Plugin隔離や長時間処理が必要な場合の同一実行ファイル子Backend、Harness向けの明示Session再利用、接続先を指定したRemote CLIは比較対象であり、既定の変更ではない。Remoteで使うPluginと現在Grantは接続先Serverが所有する。CLI側へ同じPlugin版を要求したり、通信断でLocalへ黙って切り替えたりしない。

| 実証単位 | Ownerと着手対象 | 最小の合格条件／拒否条件 |
| --- | --- | --- |
| **SL-0：現行基線** | #1158／#1824／ADR-0048。通常tei CLI・Native Wails・共通Go Operation | ListWorkspaces／InspectSubject／ValidateWorkspaceのSource、Subject、Revision、Failureを同一Fixtureで照合。CLIのWails非依存と直接実行の維持 |
| **SL-1：Product Function実呼出し** | #4495／#4502。Owner受理済みpure Entry一件 | Typed API→Host-selected actual Go Providerと、通常tei実Process→同じ意味Contractを独立Attemptで検証。Reference実行やMock／宣言だけのProviderでは不合格 |
| **SL-2：配置の比較** | #4635／#3419〜#3421。Native一体と明示local child | 実Child image／argv／親子所有、専有Endpoint／Peer、Protocol／Operation Contract／Server世代、同一Sourceの診断を比較。同一exe Worker、loopback、Pipe／UDSの優劣は実測で判定 |
| **SL-3：Pluginの実利用** | #951／#1251／#2044。Server側Composition／Load | Discovery→Lock→選択→実ロードProvider→actual Callを同一Attemptで照合。Clientが送るPlugin名／Role／Grantは実行資格ではない。RemoteはServer側選択版を正本とする |
| **SL-4：Session・復旧** | #4635／#1174／#1129。短命CLI Child／明示Session／Studio子Backend | Process Instance、Server generation、Session、Invocation、Attempt、Operation、Effect Receipt、Consumer応答を混同しない。Child Crash後の未保存BufferとPin保持、旧世代返信の拒否 |
| **SL-5：TEIの自己生成** | #2831／#4583／#2621。CLI実Codegen→Stage1→Stage2 | SourceのGraph／Ruleが生成コードと動作を決定。Stage0による二度Build、Go委譲のみ、Builderの自己申告を除外。Windows WebView2受領は独立Gate |
| **SL-6：異質Consumer** | #1158／#3421／#2586／#4679。MCP／Remote／Studio／Browser | 意味が同一でもAudience、Host Grant、Read Scope、Plugin版、Service Generationを個別に再確認。Manualの閲覧可をEntryの実行権限にしない |

**子プロセスの生存と、業務Operationの完了は別**である。親はChildの起動・監視・終了と孤児化防止を担当し、子は選択済みPlugin／Providerの実利用とHostによる現在資格の確認を担う。Childの再起動は、前のInvocationを再送する許可ではない。更新・切断・取消・Commit後ACK喪失で外部作用が不明なら、既存FailureのeffectUnknown／lookup_firstに従い、Operation IDとReceiptの独立照合まで自動再送しない。Read-onlyの再取得でもSource RevisionとAudienceを再固定し、旧Cacheを現在の情報として表示しない。

最低限の反例は、(a)別Child／再利用Endpoint、(b)Handshake後のPlugin Lock変更、(c)選択Provider B・実呼出A、(d)親終了による孤児Child、(e)作用後Crash・ACK消失、(f)再起動後の旧Resultが別Subjectへ届く、(g)Remote接続断後の暗黙Local fallbackである。既存#1180/#2514のExpectedへ引き渡し、第二Scenario正本・万能Session Registryを追加しない。

**優先順位と判定上限**：全体P0のStudio Stage1→Stage2、並行P0の実DB Function Read、CLI先行のTEI意味Codegenは変えない。SL-1の製品pure Entryは#4495の並行課題とし、SL-2〜4の子Backend比較・Session復旧を先行Hard Gateにはしない。今回の追補は計画・実装引渡しのみであり、Child IPC／Session再接続／Product Function実Call／Plugin更新／CLI2再構築の新しい試験は**NOT RUN／NOT ACCEPTED**。

**起動契機から実受領までの横断接続（2026年11月15日、[起動契約§30](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：Script Launchは、CLI／Desktop／Web／定時処理／AI Harnessなどの**入口が異なっても、受理する業務Entry・現在のOperation資格・実Provider・Effect／Consumerを別々に確かめる**計画とする。Trigger到着・Window表示・AI Proposal・Plugin Discoveryだけで実行許可を与えず、現行Pin／Source Revision・DisclosureとHost側の現在Grantを照合する。Node Viewと標準Processは関係を読みやすく表すProjectionとして再利用し、描画Edge IDやAIの候補を業務Meaningの正本にしない。実証上は2026-11-15にmain統合済みの[PR #5037](https://github.com/hat47x/tei-platform/pull/5037)がSL-0の`inspect`正常／拒否を直接Operationと実CLI別Processで一致させた。該当HEADのAction Surface実CLI workflowはSUCCESS。ただし**子Backend・実Provider・変更操作・Stage2を実証したものではない**。

**配置・配布の採否を分ける**：SL-2のA／B0／B1／B2はProcess／IPC方式、D1 Remote接続・D2単一Image・D3別Server同梱はRelease形態であり、実行方式Aを「D1」と呼ばない。まずSL-0のResult／Failure基線を用い、#4635がCLI B0 read-only一往復→Windows Wails Bridgeを独立に比較する。B0 WorkerとWails Updater Helperは同じexeの別Roleになり得るため、#1824で通常GUI／Worker／Helperの誤分岐、実Image・Peer／Session、旧Reply、Update中の未知Effect、User設定非上書きを負例として確かめる。Wails beta.29→安定版へのexact Pin移行、D2署名付き更新・D3配布・Mobile探索はSL-1の公開Function実呼出しや非Plugin Stage1→Stage2の**先行条件にしない**。必要な独立Expectedは既存#1180/#2514へ差分を渡す。


**起動時に選択する実装と実際に使った実装の照合（[起動契約§31](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：main統合済み#5051は選択Ruleの原Markdownを生成Goと同じBuild入力に収録し、実BinaryのSHA-256が元byteと一致した限定実証である。#5054はOperator実装A→B変更後に旧Scenarioコマンドを拒否する修正候補であり、未マージのまま製品資格に加算しない。起動後の実選択Provider・現行Grant・実CallをSource／生成byteの一致から推測しない。定義済みRuleを**既存Evaluatorで解釈する**方式と**Goを生成する**方式は、同じ意味と独立Expectedで比較できるが、前者を自己コード生成の成果と数えない。#5042/#5052の生成PoC B Windows実受領と、非Plugin Stage1→Stage2実再構築も別に検収する。新Interpreter／Hostを作らず、B0とR3を独立Ownerへ引き渡す。

**SL-0のCLI／Studio Host三入口基線（[起動契約§32](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：既存#5037の通常製品`tei inspect`別OS Processと`operations.InspectSubject`の同値試験に、Wailsに依存しない`studiohost.ReadOnly.InspectSubject`を追加する。同じ内蔵Markdown Ruleについて、正規化意味・元Source／Workspace Identity／`authorityLimits`を含む`SubjectInspection`全体を照合。同名非公開Capabilityと偽Ruleの`SUBJECT_NOT_FOUND`、未許可Workspaceの`WORKSPACE_NOT_ALLOWED`、`business_rejection`／`not_retryable`／`effectUnknown=false`を実Go試験で確認する。これは**Studio Host Go境界の検証**であってWebView／HTTP公開・現在Grant／正式Provider Callではない。旧#5096のAPI Plugin設計は閉鎖済みのため、AP-1の薄いWails Server公開Adapterを#1158/#1824の次の小差分として扱い、CLIへのWails・HTTP依存を加えない。LoopbackへのbindのみでSourceの開示許可を得たとは扱わない。#5059のN2実CLI子Process／Windows成功はBuild一往復の実証であり、B0常駐Backendや正式Stage1→Stage2の成立と区別する。現行mainのGoソースには三入口テストが収録済み（旧#5119/#5137は未マージ閉鎖）で、main版の検証は別に確認し、P0のStudio再入#2831/#4583・通常CLI実Provider#4495を維持する。


**SL-0から実Provider／実公開へ進む検収列（[起動契約§33](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：現行mainの内蔵Rule`inspect`三入口Goテストを局所基線とする。旧#5119/#5137は閉鎖済みで、Goソースのmain収録とHTTP／B0の実受入を混同しない。main統合済み#5118は異動申請Data表の型付きRuleを既存Evaluatorと生成Go実Binaryで比較し、値が等しくてもRead ID／回数が異なる負例を検出する。main統合済み#5109は実`tei self-build`のBuildPlan確定後のGo byte変更を旧Planで拒否する。両者は実Rule／Buildにおける局所的な証拠であり、正式Provider選択・HTTP Disclosure・Studio Stage1→Stage2の完了ではない。実装選択A→Bの旧Scenario失効を扱った後継#5114は未マージ閉鎖であり、現行製品への適用は実コードと試験で別に確認する。

**AP-1：ローカルHTTPの実装と検収**（[PR #5349](https://github.com/hat47x/tei-platform/pull/5349)）：Wails Serverに`InspectSubject`の読み取り専用GETを、明示的なローカルTokenで有効化する。実処理は既存`studiohost.ReadOnly`へ委譲し、通常CLIと共通OperationにHTTP／Wails依存を加えない。独立HTTP Clientによる正常結果と、未認証・異Origin・未許可Workspace・未公開Subject・非GETの拒否をGo試験と実Wails Server CIで確かめる。既存の公開Service監査は、追加した一Routeだけを条件付きで許容し、未知Serviceの追加は拒否する。**Wailsでの実HTTP成功は正式な利用者認証、項目ごとの開示資格、旧Snapshot失効、非Builtin Providerの実Callではない**。これらは#1158／#1824／#951／#1251／#1180／#2514で別に検収する。優先順位は[現行NOW](../NOW.md)の実PostgreSQL→同一Readの規則評価→生成WebとStudioの自己構築を維持し、AP-1を新たなHard Gateにしない。

**SL-0→AP-1→実Providerを通す際の時点固定（[起動契約§34](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：実装の検収は、Source選択（S）・BuildPlan確定から実Builder入力（B）・実Provider呼出し直前（I）・Consumer受領（C）の四時点を区別する。main #5129では、BuildPlan確定後に同梱原Markdownの**説明だけ**を変えた場合も通常`tei self-build`が旧PlanでのBuildを拒否しArtifactを残さないことを試験に追加した。main #5109の生成Go変更後拒否とは別の負例であり、いずれも正式R2-Pの全出典閉包や実Providerを保証しない。LA-09〜15は既存#1180/#2514へ渡し、説明を戻したA→B→Aのハッシュ一致を以前のOwner受理／Grantの復活根拠にしない。

**次の着手**：mainに収録された実CLI／直接Operation／Studio Host三入口Goテストを現行版で確認し、旧#5119/#5137を再マージしない。AP-1では（旧#5096は未マージ閉鎖）HTTPの公開Audience／Scope／Source位置を呼出し時と返答時に確認し、同じ結果を返せることと開示してよいことを分離する。B0 #4635では実Process世代／Peer／旧Replyの比較を行う。実Provider #4495および非Plugin Stage1→Stage2 #2831/#4583のP0を優先維持し、UIのFocus／Pinについてはmainの実WebView2検査#5012/#5025を基線とし、Dirty Buffer／遅延Replyは未実証として扱う（旧#5122は未マージ閉鎖）。新AdmissionTicket Schema／第二Runtime／汎用Ready APIは追加しない。

**SL-0のBuilder・ToolchainとRule未判定を実際の受入票に接続（[起動契約§35](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：現行mainの`builderBinding`は計画のBuilder Digestと起動前に読んだ`-child`ファイルを比較し、違えばL2-bを保留する。Go toolchainは任意の`go.toolchain.closureDigest`で名指しでき、指定と異なるBuildは停止する。ただしProcess Imageの原子的同一性やToolchain全閉包の独立確認は未完であり、SB-C0の`qualified=false`／G4 `UNQUALIFIED`を維持する。Ruleの状態付き判定（main #5142）はNULL・未取得・partialと理由付き未判定を分け、Plugin Resolver診断被覆（main #5147）は現在Grantや実Providerの呼出し証拠ではない。LA-16〜21を既存#1180/#2514へ渡し、別Builder／Toolchain違い／部分取得／診断原因連鎖／Consumer世代を独立に検収する。API公開#1158/#1824、B0比較#4635、P0の実Provider#4495・非Plugin Stage1→Stage2#2831/#4583の優先順位は不変。

**SL-0でRuleの実現可否とPlugin版の真因を分離（[起動契約§36](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：main #5166の実Go試験では、Markdownの`not-after ... if present` Ruleを既存Readerから選択でき、P（`validationeval.Decide`）では日付順序・NULL・未取得を評価するが、G（`GeneratePositive`）では未対応として生成を拒否する。Sourceと意味の受理だけで全方式を実行可能にせず、G→P／Dの無言Fallbackを認めない。main #5160では不正なCatalog版が`NO_COMPATIBLE_PLUGIN`と報告される現行挙動がテスト化されたが、真の不在／Major非互換／版不正の改善方針はOwner未決とする。LA-22〜28は既存#1180/#2514へ渡し、P/Gの実選択／実Call・Provider Grant・Audienceを分離する。Operator指紋一本化#5150は、旧HEADで整形検査が停止した後、修正HEADでは専用Scenario CI成功を確認してmainへ統合済み。ただし同HEADのRepository Health／Self-buildは失敗しており全体合格には算入しない。Plan Checkを修正したmain #5151もProvider／Stage2のE2E保証ではない。通常製品CLI actual Provider #4495/#1251・正式Stage1→Stage2 #2831/#4583のP0を維持する。

**SL-0でSnapshotの前提と実行資格を分離（[起動契約§37](../design/STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)）**：main #5188はCLI／Studioの実入口が同じSubject・意味・Sourceを扱うGo試験を補強し、#5205は未選択`*.tei.md`に利用可能なLanguageと指定方法を示す診断を追加してWorkspaceのimport cycleを解消した。#5204のPlugin `Supports*`は宣言値の厳密な所属検査であり、Provider実Callや現在Grantではない。#5201は古いLock経由でResolverの原因Codeが失われることを固定したが修正方式は未決。未統合#5198は読取りコマンドのSnapshot前提を揃える実装候補であり、Snapshot一致はSource CAS、A→B→Aの履歴、Owner受理、Audience開示資格に代わらない。未統合#5202のLinux書込境界は二回目Buildの書込隔離候補で、読取共有やG4受理を示さない。#5194の入れ子Go Module検査も候補とし、検査対象化・試験実行・製品合格を分ける。LA-29〜36は既存#1180/#2514へ渡し、AP-1／B0は通常CLI実Provider#4495とStage1→Stage2#2831/#4583のP0と独立して検証する。
### SL-1の最初の実コード差分と、受理可能な証拠（2026年11月15日）

Script Launch §25、ADR-0048、#4495に基づき、最初は**公開済みのpure Function一件を直接Go APIから実Go Providerへ呼ぶ**差分を閉じる。次に、同じ意味契約を通常の製品tei実行ファイルの別OSプロセスから呼ぶ。これは二つの独立Attemptであり、プロセス・Request IDが同じであると仮定しない。Stage1→Stage2セルフビルド、実PostgreSQL Function Read、Studio子Backend/IPC、MCP、外部Effectはそれぞれの別Gateに残す。

**実装の着手前条件**：Ownerが受理したFunction ID、公開Entry/Contract Version、入力の意味型（不在／明示NULL／0を区別）、純粋性を保証する依存範囲、対象Host/選択Go Provider、Independent Expectedを一つの票に固定する。数量2×単価300＝600などの例は候補であり、公開・純粋性・現在Grantが未受理なら製品実装のPASSに使用しない。適格候補が無ければ「公開Entry未受理」と明示してOwnerへ返す。

| 最小差分 | 使う既存Goの接合位置 | 新たに確認すること |
| --- | --- | --- |
| **SL-1a：直接API→実Provider** | 既存のComposition/Host選択、typed Application API、internal/semantic/capabilityinvoke.Invoke | Source/Meaning/Entryと、実ロードArtifact・selected Provider・actual Invoke・BusinessResultを同じAttemptで照合。Generic AdapterのPayload anyを業務値の型検証やHost Grant発行に使わない |
| **SL-1b：通常tei CLI別Process** | cmd/teiの既存起動分岐、#1158のTransport-neutral Operation | 製品Entryから同じ意味契約へ到達し、入力／出力Body・Failureを独立Expectedと比較。cmd/tei/cli_view.goのReferenceExecutor/MemoryUnitOfWorkの成功、実行ファイルのexit0、JSONの値一致だけでは不合格 |
| **SL-1c：負例と実Call位置** | 既存#4495 ELケース、capabilityinvokeのGo focused test、#1180/#2514 | Entry非公開・Grant失効・不正な実InputはAdapter call=0。selected B/actual Aを結果同値でも拒否。実Adapter call=1後の未定義Outcome等はResult契約違反とし、外部Effect不在や安全Retryと判定しない |

**現在の実装証拠と未接続部分**

| 検証範囲 | 実際に確認できたこと | 製品に残る不足 |
| --- | --- | --- |
| **Adapterの呼出し境界**（[#4712](https://github.com/hat47x/tei-platform/pull/4712)） | 事前拒否はcall=0。実Adapter呼出し後の未宣言Outcome・異Capability・Mode不一致・取消はcall=1でResultを拒否 | 公開Entry・Host現在Grant・selected／actual Provider・実Effectは未検証 |
| **Source候補とIndex**（[#4722](https://github.com/hat47x/tei-platform/pull/4722)／[#4742](https://github.com/hat47x/tei-platform/pull/4742)） | Graph／Rule表のNode・Edge・Rule ID、byte spanと原文Fingerprint、旧Indexの失効を既存Source Indexで照合 | Source Indexで物理Formatが`md`であることと、業務上のLanguage／Role／Meaningが選択・受理されたことは別 |
| **管理Rootの予備検証**（[#4751](https://github.com/hat47x/tei-platform/pull/4751)） | ManifestのSource Root、Pinned byte、候補とIndexの一致を実WorkspaceのGo試験で確認 | 実`Workspace.Load`は`TEI_MD_PARSER_UNBOUND`を返す。Readerが製品内部で候補を取得したわけではない |
| **Graph／Ruleから実Go**（[#4729](https://github.com/hat47x/tei-platform/pull/4729)／[#4733](https://github.com/hat47x/tei-platform/pull/4733)） | 条件に応じたGo制御分岐を生成。同じ生成BinaryをNode入力を変えて複数回呼び、独立Expectedと突き合わせる | 正式Target Generator、BuildIntent、Host選択済みProvider、製品`tei` CLI／Stage2には未接続 |

**次のS0のGo差分**：既存WorkspaceのManifest／Source Rootが選択したFrontendと、実Loaderが読んだ同一Source byte／Revisionを、既存Source Indexのspan・fingerprintに接続し、**出典付きのread-only候補まで**を独立に検証する。未選択Frontend、契約版不一致、別Rootの同名Source、古いRevision、曖昧な候補は失敗として扱う。候補の取得をCanonical Meaning／業務Roleの受理、Generator実消費、Provider実Callへ昇格させない。Reader未選択の`*.tei.md`は引き続き`TEI_MD_PARSER_UNBOUND`で拒否する。

**Code Fenceの誤読を防ぐ**：[参照Reader修正PR #4725](https://github.com/hat47x/tei-platform/pull/4725)はチルダ・長いバッククォート・インデント付きコード・未閉じFenceにある例示Graph／Ruleを宣言と誤認しないための候補であり、製品Readerの正式採用とは別である。製品化前にその実Go負例とOwner判断を確認する。SourceのA→B→Aで旧受理／Grantを自動復活させない。Rule変更は生成処理と結果を変え得る一方、Node入力だけの変更は同じArtifactで別Invocation、表示だけの変更はSource byteが変化しても意味処理は不変となり得る。これらを既存#1180/#2514の独立Expectedで別々に検収する。

**次のSL-1のGo差分**：Reader作業を待たず、Owner受理済みのpure Function一件について、既存Composition／Hostが公開Entryと現在Grantを確認し、**実際に選択されたGo Provider**を型付きApplication APIから呼び出す。次に通常の`tei`製品バイナリを別OS Processで起動して同じMeaningを検証する。`BusinessResult.Payload any`や参照Executorの値一致を業務型・実Providerの資格とは扱わない。後続のChild Backend、Plugin Hot Reload、実DB Commitは別の受入とする。

**Task受付と結果の受領は別資格**：mainの[EKI Task結果取得 #4749](https://github.com/hat47x/tei-platform/pull/4749)は、送信受理後の未準備応答を待ち、元Task IDを保ったまま型付きFailureへ渡す局所Adapter証拠である。受理メタデータの取得は成果物bytesの確認、業務意味の受理、外部Effectの確定を意味しない。Script Launchでも、ACK喪失・取消後の再試行判断はHostのReceipt照合に戻し、Task IDを失った新規送信で代用しない。

**証拠の記録**：どのPRにも正確なHEAD、Source／Contract／Generator／Artifact版、選択Providerと実Provider、AttemptとCall Witness、入力の不在・NULL・空集合・0の区別、Result Bodyと独立Expected、Consumer、Effect／未確認事項を短い一枚で残す。別のSource／Build／Host正本やRunnerを設けず、実際に使われた契約の証拠から追跡する。Graph／Rule生成の局所PASSをStudio Stage1→Stage2や製品Entryの成功には数えない。

**CIとPR統合**：過去の#4702 HEADで全体Healthが失敗した要因は、GraphのGo整形（main #4742）、SQL `Opaque`旧期待（main #4741）、Query語彙の試験登録（main #4711）、SQLite Window参照試験のGo整形（main [#4749](https://github.com/hat47x/tei-platform/pull/4749)）として、いずれも別のmain統合で対応済みである。ただし、先行HEADの`go test`／`go vet`成功や修正の統合事実だけで**本PRの全体CIが成功したとは判断しない**。最新mainとの仮統合HEADでCacheとRepository Healthの両方が成功してから、製品完成計画を統合する。mainに統合された[SQLite Window入力検証 #4754](https://github.com/hat47x/tei-platform/pull/4754)は、固定7行のID／系列／順序／整数／明示NULLと独立Expectedを照合する別分野の実Go・実SQLite検査である。入力の欠落と明示NULL、0、指数表記、53bit超整数を混同しない反例を、Script Launchの業務Input契約を設計する際の参考とする。ただし、正式Markdown Readerや製品Providerの業務型受理にそのまま転用しない。

### SL-1：事前確認を実行資格に読み替えない（2026年11月15日）

11月15日にmainへ統合された実装から、**事前確認と実行許可が別の資格であること**を、製品の最初の一機能にも適用する。新たなAdmission Engineや実行状態Schemaを導入するのではなく、既存のSource／Plugin／Host／Consumerで確認済みの範囲を越えて成功と表示しないための実装受入条件である。

| 現行の実装と根拠 | 確認できること | Product Entryへ持ち込めない主張 |
| --- | --- | --- |
| [Plugin文書の事前検査 #4800](https://github.com/hat47x/tei-platform/pull/4800) | 選択PluginのVersionとLock一致。exact-version-pinnedでもSourceはunbound、開示は未検査、Read適格性は未判定 | 文書閲覧権限、Plugin実ロード、業務Functionの公開Entry・実行Grant。**文書用Preflightを業務Executionの判定器として再利用しない** |
| [Studio Inspectorの参照制限 #4806](https://github.com/hat47x/tei-platform/pull/4806) | InspectSubjectのauthorityLimitsを保持・表示し、古いReplyやWorkspace切替で以前の表示を無効化 | 選択対象への書込み・実行・公開権限、実Windows配布物の同一性。Workbench／Bundle同期は別検証（#4812） |
| internal/semantic/capabilityinvoke/invocation.go | 宣言の不正・呼出し前取消でAdapter call=0、呼出し後の不正BusinessResultでcall=1。ResultのMode/Outcomeを検査 | 入力実値の業務型、公開Entry、実Provider選択、Host現在Grant、Payload anyの内容の正当性 |
| [Script Launch設計§27〜28](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md) | Prepare／Admit／Invoke／Observeと、TEI内評価／Mock／実Providerの証拠を分離 | Product実Go Provider／通常製品tei CLIが実行できたこと。Mock成功・CLI exit 0は代替にならない |

**次の実装票は三つに絞る。**

1. **起動候補のRead-only票**（#4495）：固定Source／Accepted Meaning、Functionと公開Entry、型付き入力、対象・期待Revision、選択Contract／Provider／Artifactの所在を明示。未選択・未受理・Source unboundならそのまま停止し、Plugin文書のPreflightやStudio Inspect成功で補わない。
2. **実起動のAdmission／Call票**（#4495／#951）：既存Hostが現在Principal／Scope／Grant、Entry公開、選択Provider／Artifactを確認してから、型付きAPIで実Providerを呼ぶ。call=0の拒否、selected B／actual Aの同値Result、call=1後の不正Resultを既存ELと独立Expectedで区別。Payload anyの実値やNullabilityの受理は選択Adapter／業務契約側で担い、generic形状検査へ意味受理を移さない。
3. **別ProcessのCLI／Consumer票**（#4495／#1158／#1180）：同じMeaningを通常製品teiの別OS Processで実行。Direct APIとは別Attemptを記録し、実Body／Failure／現在Audienceを検収する。参照view -execute、Mock、Plugin Lock、Studio InspectのPASSを製品実呼出しのPASSへ合算しない。

データ依存を持つFunctionでは、どこか一つのEnvironmentでDB Aliasが結合していることと、今回選んだTarget／Environmentで実際に接続できることも区別する。未結合DB要件の警告を追加する[PR #4811](https://github.com/hat47x/tei-platform/pull/4811)は現時点で検証中の候補であり、**マージ前に製品の既存保証として数えない**。実DB Read、部分取得・NULL、HostのRow Scopeは#2586/#2622が別に受理する。

**優先順位は据え置く**。全体P0はStudio Stage1→Stage2セルフビルド（#2831/#4583）、並行P0は一つの公開pure Entryの実Go Provider→通常tei CLI（#4495）。Local Child/Remote、Trigger、Updater、Plugin文書の正式Read、新Mock Runtimeは先行依存としない。新Go Product E2E、実Windows配布物、外部DB Effect、Ownerの業務意味受理は本追補ではNOT RUN。

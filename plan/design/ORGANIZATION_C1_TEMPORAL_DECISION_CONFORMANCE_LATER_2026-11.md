# 組織C1 補遺（続き）：2026-11-15以降の設計判断

このファイルは [組織C1：二時点保存・判断候補・Consumer接合の横断受入補遺](ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md) の §28 以降を分けたものです。状態・到達点・主計画・意味Ownerは、その入口を正とします。節番号は移しても変えていません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [28. 複数入力から得た組織関係候補を、三要素分析法とSourceへつなぐ（2026-11-15）](#28-複数入力から得た組織関係候補を三要素分析法とsourceへつなぐ2026-11-15)
- [29. 候補判断を決定表で説明し、実Reader・実生成Goで検証する（2026-11-15）](#29-候補判断を決定表で説明し実reader実生成goで検証する2026-11-15)
- [30. 候補判断の確定範囲を「確認できた人物」と「全件性」に分ける（2026-11-15）](#30-候補判断の確定範囲を確認できた人物と全件性に分ける2026-11-15)
- [31. 二つの実Contextを同じ業務判断に用いるための受入契約（2026-11-15）](#31-二つの実contextを同じ業務判断に用いるための受入契約2026-11-15)
- [32. 業務判断の説明・事前シミュレーション・実行を同じ意味に結ぶ（2026-11-15）](#32-業務判断の説明事前シミュレーション実行を同じ意味に結ぶ2026-11-15)
- [33. 正の候補経路から実データに基づく判断へ移る最小の製品試験（2026-11-15）](#33-正の候補経路から実データに基づく判断へ移る最小の製品試験2026-11-15)
- [34. 組織・REA・案件処理を横断するとき、同じ人物と責任をどう確かめるか（2026-11-15）](#34-組織rea案件処理を横断するとき同じ人物と責任をどう確かめるか2026-11-15)
- [35. 人物との関係と履歴版を先に確定し、組織の実Readを検証可能にする（2026-11-15）](#35-人物との関係と履歴版を先に確定し組織の実readを検証可能にする2026-11-15)
- [36. 二時点Queryの入力名と実SQLの参照を一致させる（2026-11-15）](#36-二時点queryの入力名と実sqlの参照を一致させる2026-11-15)
- [37. 同じ所属の訂正前後を保存できない現行主キーの限界を、実DBで確認する（2026-11-15）](#37-同じ所属の訂正前後を保存できない現行主キーの限界を実dbで確認する2026-11-15)
- [38. 訂正版を保存できる候補と、同時に複数版が有効になる危険を別に検証する（2026-11-15）](#38-訂正版を保存できる候補と同時に複数版が有効になる危険を別に検証する2026-11-15)
- [39. 二時点の版競合を「有効期間×認識期間」の重なりで捉える（2026-11-15）](#39-二時点の版競合を有効期間認識期間の重なりで捉える2026-11-15)
- [40. 実PostgreSQLの検証結果から、正式な所属履歴と業務判断へ進む（2026-11-15）](#40-実postgresqlの検証結果から正式な所属履歴と業務判断へ進む2026-11-15)
- [41. 二時点の単一値制約をDBで守る方式と、Provider間の受入境界（2026-11-15）](#41-二時点の単一値制約をdbで守る方式とprovider間の受入境界2026-11-15)
- [42. 同時更新で二時点制約が破られないことを、別接続の実PostgreSQLで確かめる（2026-11-15）](#42-同時更新で二時点制約が破られないことを別接続の実postgresqlで確かめる2026-11-15)
- [43. 生成コードの名前ではなく、業務上の経路と保持すべき状態を検査する（2026-11-16）](#43-生成コードの名前ではなく業務上の経路と保持すべき状態を検査する2026-11-16)
- [44. 同じ実Query結果から人物数を確定できないことを、二世界の反例で検査する（2026-11-16）](#44-同じ実query結果から人物数を確定できないことを二世界の反例で検査する2026-11-16)

## 28. 複数入力から得た組織関係候補を、三要素分析法とSourceへつなぐ（2026-11-15）

> **位置付け**：別チャットで成熟した「三要素分析法・REA・自然なMarkdown/Mermaid・AI支援の入力チャネル」を、組織C1の**読取専用Candidate→人による意味採否**へ接続する受入計画。新しいTEI専用OCR、会議認識エンジン、Ontology Core、Meaning Store、Source以外の第二Authorityは採用しない。本節のケースは設計案であり、製品入力・AI推論・Owner採否・保存・実Providerの実験は未実施。

### 28.1 入力チャネルごとに証拠の種類を認め、意味モデルは共通にする

業務上の要件定義では、完成したER図だけでなく、顧客と一緒に描いた**三要素分析法のホワイトボード写真**、口頭・会議の文字起こし、CSV/Excel/帳票、既存業務画面・システム、REA等の外部解析、設計書が混在する。最初からTEI専用構文の入力を要求せず、それぞれを**観測されたRaw資料とそこから抽出した候補**に分けて扱う。

| 入力チャネル | 最初に得られる事実と出典位置 | 組織モデルへ渡すものと留保 |
| --- | --- | --- |
| 白板写真／手描き図 | 画像、領域座標、撮影時刻、図中の文字・線の推定 | Data/Function/Businessの要素・関係候補。線の向きや同名記号に不確実性があれば未解決 |
| 会議・音声の文字起こし | 発話区間、発話者を明示できる範囲、記録の版 | 「D1が申請を扱う」「部門長が承認」等の**主張**。役割・責任・実Grantの確定事実へ直接昇格しない |
| CSV/Excel・帳票 | 実ファイル、表・列・行・Sheet、値・単位、集計粒度、欠損、抽出条件 | Person/OrgUnit/Membership/期間の**データ候補**。列名一致だけでPK・業務キー・人物同定を採用しない |
| 既存画面・旧モデル・SQL/API | ViewやQuery/Codeの保存版、対象DB/環境、当該実行の観測範囲 | 画面操作・Query・参照Relationの候補。表示内容から更新可能性、非表示依存、業務権限を推定しない |
| REA／外部解析 | Raw Payload・Producer/Tool版・Raw Digest、Semantic Graph/Application Graph等の区別 | Node/Relation/Function/Businessの独立Candidate。外部の同名IDや異なるGraphのEdge IDを自動同一視しない |
| 既存 `*.tei.md`／Mermaid／Markdown | 原文byte・span・版・糖衣形式、表の行/セル、明示Link | 直接Authoring可能な部分だけ既存Reader/Language/Meaningへ。未対応は`unsupported`、引用文や説明図を実行定義にしない |

**生の根拠は置換しない**。画像・音声・CSV等は原始資料として保存先とアクセス資格を管理し、候補にSource Ref／領域・行・発話区間／Version／Producer／実取得Scopeを付ける。外部の記録時刻が不明ならTEIの`knownAt`へ転用しない。機械的に得られたDataが業務意味としてAcceptedされたか、実DBへ保存されたか、実HostでEffectを発生させたかは別である。

### 28.2 三要素分析法を「図法」ではなく業務意味の照合の足場にする

組織を例にすると、**Data**はPerson、OrgUnit、Membership、Position、RoleAssignment、Responsibility、Caseとその識別・関係・期間を指す。**Function**は所属一覧、異動登録、担当者候補照会、承認・移管、FTE集計などの操作である。**Business**は、誰が何をいつ何の目的で扱い、どの判断・移管・確認を必要とするかという業務ルール・出来事・責任である。

入力がどのチャネルであっても、抽出結果をこの三視点へ**候補として配置**し、視点をまたぐ関係を出典付きで示す。「D1の部門長がC1を承認」と書かれているだけでは、Position/Occupancy→Person、対象Duty/Case C1、現在のHost Grantは確定しない。DataとFunctionをもつ図面だけでBusiness上の責任や承認を決めない。

REAの二つの意味も区別する。**Resource–Event–Agent**は業務現象の整理に使う意味的な視点、**Reverse Engineer Anything**は外部資料の取得・候補抽出チャネルである。後者の解析結果はSourceとMeaningの採否を省略できない。[REA三要素候補 Draft #4693](https://github.com/hat47x/tei-platform/pull/4693)で扱うR2の「選択Observation＋Relation」とreacandidateの「一Attempt全体のCandidate/ReviewPacket」は範囲が異なり、外部の`semantic_graph`と`graph`のIDも一致を仮定しない。Candidate IDを実際の受理済みRelation Occurrence IDと同一視しない。

### 28.3 「同じものだ」という推測こそ、実務では検証が必要

三つの入力チャネルから、以下のような**説明用の未受理Candidate**が得られたとする。

- 白板では、部門D1の「部門長」に案件C1の確認線がつながる。
- 会議発言では「P2は来月D2へ異動し、C1の引継ぎは改めて協議する」と述べられた。
- CSVでは、P2に対応しそうな名称とD1/D2の所属行が複数見つかる。

この情報だけでは、**部門長のPerson ID、実際の異動日、D1とD2のSource identity、P2の複数所属Occurrence、C1の正式責任者、引継ぎ承認の有無**が定まらない。画像・会議・CSVが同じラベルを持っていても、「一致した候補」と「受理済みの同一業務対象」は別である。

Candidateの照合では**一致しそうな主体・Relation・期間・Dutyごと**に根拠を並べ、支持／反証／出典の欠落／異なる時点・Scope／相互矛盾を可視化する。採否は既存Candidate Review/Shared Acceptance/Owner判断に返し、新しい組織固有の承認ワークフローを実装しない。正しいSource IDがなければ、D1の同名部署や人物名による自動JOINを禁止する。実情報がなく「わからない」と表明できることを正例に含める。

### 28.4 Markdown・Mermaidで読める業務定義と、実際に解釈される意味を分ける

`*.tei.md`は、TEI専用Readerがなくても**普通のMarkdown文書として人間に理解できること**を表層の採否条件にする。組織階層の説明はインデント付きリスト、関係やRuleの候補はMarkdown表、図はMermaid `erDiagram`／`flowchart`／`sequenceDiagram`等、件数の多い実データはCSVや別ファイルへの明示参照を優先する。難しい表現のみ明示`tei`領域へ逃がし、Go構文を業務用DSLに露出しない。

Mermaid直接Authoringは[main統合 #4697](https://github.com/hat47x/tei-platform/pull/4697)および[専用追補Draft #4694](https://github.com/hat47x/tei-platform/pull/4694)の図型別・Key/FD/親子関係の保存条件に従う。渡辺式Modelerの親左・子右、複数親、識別／非識別線、Entity宣言順による列内上下順、元Sourceのコメント・spanを保持する。説明用Mermaidと直接のMeaning Sourceを混ぜず、図から失われるEdge IDやVersionは明示的にloss/unknownとする。

**現時点の製品実装に関する停止線**：mainの`*.tei.md` LoaderはGuard `TEI_MD_PARSER_UNBOUND` を持ち、通常Markdown表やMermaidを業務DSLとして正式解釈できるという証拠はない。初回は[#4704](https://github.com/hat47x/tei-platform/pull/4704)のMR-0〜3（拒否境界→限定raw span→既存Parser→正式Loader/Index）と[main統合 #4709](https://github.com/hat47x/tei-platform/pull/4709)の同Label別Node・多重有向Edge・layout-only・stale図面の独立Fixtureを利用し、正規Reader・Go生成・Plugin実Callを各別資格とする。新しいMarkdown Parser/Registryを組織機能側に作らない。

### 28.5 一つのSource系列で人間・AIが候補を修正する最小の往復

初期の製品縦断は**読取専用の候補確認**に絞り、承認・DB Commit・Host Effectを付けない。これをStudio GUI完成前にCLI/Headlessから検証できるようにする。

1. **取得**：一つの公開合成World（例：org-staged-axisの実Source、r7の独立Expectedは別Sourceと記載）と一つの入力資料を固定する。Raw/Revision、Actor/Producer、抽出Scope、必要なSource片を記録する。資料自体が提供されていない段階では画像や音声を実処理したとみなさない。
2. **Candidate抽出**：既存のREA三要素／Authoring Source/Graph Candidate経路でData/Function/Businessの候補と元参照を出す。自動採用・Current Grant付与・実Rowset取込はしない。
3. **同定／照合**：OrgUnit/Person/Position/Role/Responsibility/CaseのID、関係の向き・多重度・valid/known・出典Scopeを比較。参照やMeaningが不十分なら`candidate`／`unresolved`等の既存結果で止め、曖昧なJOINをしない。
4. **共通の表示**：CLI／Studio／SHO／AIが**同じ受理済みSource版・出典位置・候補Revision・開示Scope**から読み取り、Tree/Graph/Table/文章の差をLoss Report付きで表示。未保存GUI Buffer、Selection、旧AI ReplyはAccepted Sourceとは独立。
5. **Owner採否／Source反映**：利用者が一つのCandidateの採否を明示し、許された場合だけ受理済みModelへの一意なPatch/Preview/再読取を検査。元のRawや他のMeaningを上書きしない。これは後続の別実装Gateで、初回read-only成功に含めない。
6. **用途別実証**：受理済みの関係・RuleがQueryや生成Goの**実処理**を変え、通常Product CLI→実Provider→Consumerが結果を受領するところまで別Attemptで検証。Goラッパーへの丸投げ、文書表示だけ、Fixture一致だけではTEI-native実装としない。

**Context/Disclosure**：初回は資料・候補・必要なDependent Sourceを読み取れる権限と、AI/SHOに外部送信してよい開示資格を分離する。保護対象は個人属性・Tenant・業務上の秘密など用途に応じて決め、通常の部門・人数を一律に秘匿しない。接続されていないEvidence、permission-denied、partial/unavailable/stale/unknownを単に空集合や「候補なし」にしない。

### 28.6 新たに試す正負ケースとOwnerへの引渡し

| 参照ラベル | 独立Expectedへ渡す検査 | 主担当／既存受入先 |
| --- | --- | --- |
| **OCI-1** | 同名D1が別のSource/Versionに存在。画像ラベル・CSV列名だけでは同一OrgUnitと確定しない | #2386/#1120/#1126、#1180 |
| **OCI-2** | 白板に部門長→C1の線があっても、Person・Occupancy・Duty/Caseの正式Relationがないと承認者はunresolved | #4490 BEH-04、§26 CR-07 |
| **OCI-3** | 会議の「異動する」とDirective/DB実Commit済みを区別。knownAtを収録/録音時刻から補わない | #4490 BEH-03/06、#4501 |
| **OCI-4** | CSVにP2が二行あってもMembership A2/A3を人物IDの単一行へ集約しない。partialな抽出で全件候補を確定しない | #2510 r7、#4490 BEH-01/02、§27 ORX-1 |
| **OCI-5** | REA semantic_graphとgraphの同名/同形ID、BOM差・別Raw Digestを同じ受理済みRelationへ変換しない | #3394/#1120、Draft #4693 J-01/02 |
| **OCI-6** | Mermaidの配置だけ変更してもMeaning/生成Ruleは変わらない。関係の向き/ID・Keyを変更したときは再解釈・独立Expected照合 | #2497/#2621、main #4709 |
| **OCI-7** | 未保存Buffer/旧AI Replyや異版Pluginマニュアルに基づく候補を、最新Sourceへ無検査でPatch/承認しない | #4515/#3262/#2516/#4679 |
| **OCI-8** | 同じ候補の「構造表示PASS」と「Owner受理」「実Provider読取」「Host Grant/Effect」を異なる資格として示す | #4490/#4501/#2586/#2514 |

OCIは**補遺の検査観点ラベルに過ぎず、新規Scenario／第二Expectedを増やさない**。最初は公開合成SourceのOCI-1/2/4でCandidate→read-only表示の一往復を確認し、OCI-5/6で外部EvidenceやMarkdown/MermaidのReader適格性を既存Ownerに引き渡す。OCI-3/7/8の保存・受理・実行は実機構と権限の検収後に行う。

**優先順位・資格**：通常`tei` CLIの最初の実Provider Read #2586、non-Plugin StudioのStage1→Stage2 #2831/#4583を製品P0として先行させる。組織入力チャネルの完成・REA外部Parserの拡張・Mermaid Writer・StudioのGUI保存を新Hard Gateにしない。§28は設計と実装引渡しのみであり、実白板解析／音声／CSV Import、正規`*.tei.md` Reader、AI/SHO/Studio独立受領、正式Meaning/DB Commit、実Provider/Host E2Eはいずれも未実行・未受理。


## 29. 候補判断を決定表で説明し、実Reader・実生成Goで検証する（2026-11-15）

> **適用範囲：§26 CR-00〜08と§27 ORXを、TEI既存のRule/Function/Sourceへつなぐ実装用受入仕様。** [BRMS統合設計（main統合済みPR #4765）](https://github.com/hat47x/tei-platform/pull/4765)の決定表、重複・未網羅診断、説明・依存・生成を組織固有の使用例として参照する。設計文書の統合は製品機能や業務意味の採用を示すものではない。第2のRule Engine/Decision Store/認可Runtime/DSL Parserは追加しない。

### 29.1 「関係を取得できた」と「業務上の判断ができる」を別票にする

仮の要求は「部門D1に関する役割R1を持つ人物候補を求める」とする。現SourceにはRoleAssignment→Person/Role、Responsibility→Person/OrgUnitが存在するが、**その人がCase C1を承認するという正式Meaning**、Role/Responsibilityの期間、Role AssignmentのScope、Case→Duty/Responsibilityは**存在しない**。このため、次の表は候補を導く**限定合成Ruleの説明**であり、Owner採用前の権限・業務判断を確定する定義ではない。

| Rule ID（説明用） | RoleAssignmentでR1を確認 | ResponsibilityでD1を確認 | Person同定・必要Readの資格 | 読取専用の扱い |
| --- | --- | --- | --- | --- |
| OR-D01 | 同じPに存在 | 同じPに存在 | complete、結合Keyが解決済み | Pを候補に含め、双方のOccurrence Pathを残す |
| OR-D02 | なし | あってもよい | complete、検索範囲が確定 | Pを候補に含めない |
| OR-D03 | あってもよい | なし | complete、検索範囲が確定 | Pを候補に含めない |
| OR-D04 | 一部だけ判明 | 一部だけ判明 | 必要Readがpartial/unestablished | 可視Pの候補表示は可能でも**不在・唯一・全件を確定しない** |
| OR-D05 | 同名で見つかる | 同名で見つかる | Source Key/Person Link未解決 | `unresolved`。名称から同一人物としない |

**この表は、D01〜D05をそのままTEIのunique-hit決定表として実行できると主張するものではない。** 「あってもよい」という条件は意図的に重なる場合があり、complete-one/none/manyは単一行の一致結果ではなく、Relation集合を結合したあと**対象Personごとに**求まる。先にRaw Read/Key Join/ScopeとCompletenessを解決し、その事実を入力とする純粋な決定処理としてLoweringする。行重複や例外を順序で勝手に処理せず、採用するHit Policy、No Matchの意味、Field Type/NULL、入力粒度を明示できなければ表を実行定義にしない。

最初に確認する型付きRuleは、完全に取得できた**合成関係集合**からPerson単位の候補集合とOccurrence Pathを得る**read-only導出**である。必要Readが不完全なら結果を確定せず、未取得という事実と足りないRequired Setを持ち越す。候補数が0件でも、全件性を示せなければ`complete-none`を返さない。

### 29.2 判断に必要な入力集合と説明を、結果列以外からも求める

最低限、対象OrgUnit/Role、RoleAssignment/Responsibility両側のPerson ID・Relation Occurrence ID・参照先Key、Person Keyの解決状況、Read Scope/Cohort、Source/Meaning/Rule版が**独立した必要情報**となる。RoleAssignment/Responsibilityの存在を確認するWHERE/EXISTSは、出力のPerson IDに現れなくても判断の意味と結果件数を変えられる。条件の否定（該当なし）は、必要集合がcompleteであるときだけ意味を持つ。

現行`internal/functioncontext/functioncontext.go`の`From`は、Cursorの`FullyRead=true`と別に、Native SQLの取得範囲を`CoverageUnestablished`とし、`EmptyJustified=false`を維持する。**結果を最後まで読み取ったことと、意思決定に必要な母集団が完全であることは異なる。** 実QueryからPerson P1が1行返っただけでは「唯一の承認候補」と宣言できない。RLS/limit/Join脱落/別Provider/未解決Person対応は、画面上の行数で検出できない。

説明は「P1が候補になった根拠」だけでなく「P2を候補外とした理由」「判定不能なPersonの有無」「比較したRule行・Source span・版・必要Read・完全性」を必要な開示範囲で示す。非候補者全員の詳細を公開してよいという意味ではない。Rule/表/AI説明に同一ScopeのCurrent Grantを付与することも禁止する。

### 29.3 競合・未網羅・版差を、組織C1固有の反例にする

| 参照ラベル | 固定する変更／反例 | 独立Expectedと製品資格 |
| --- | --- | --- |
| **ODR-1** | P1はR1とD1双方のOccurrenceを持ち、P2はR1だけを持つ。全Required Readがcomplete | Candidate P1、P2除外理由と両Pathを説明。ただし**Case C1承認者は未確定** |
| **ODR-2** | P2にもD1責任が追加された。両候補の条件が等しい | Candidate二人。任意のfirst/priorityで一人を自動選任しない |
| **ODR-3** | ODR-1と同じ表示行だが、Responsibility Readがpartial/unestablished | 単独候補確定を拒否し、必要Read不足を表示。Cursor FullyReadのみではcompleteにしない |
| **ODR-4** | Roleの条件を二つの表行が同時に満たす（unique指定） | 両行ID/Source spanを提示して競合診断。表の順番で選択しない |
| **ODR-5** | 条件に一致しない未知Role、NULL、missing、失効Known、0件を入力 | 未評価・NULL・No Match・完全なnone・型不適合を区別する。default許可はしない |
| **ODR-6** | 人物P1に同じRoleの二つのAssignment Occurrenceがある | Person候補は一人、根拠Pathは二つ。Joinの行数で2人としない |
| **ODR-7** | Role Ruleのしきい／対象OrgUnit/適用時点を変える | Queryの非出力依存/必要Reader/Rule・Generator・Consumerのどこが失効したかを示す。Source A→B→Aで旧Artifact/Decisionを無条件再利用しない |
| **ODR-8** | P1候補とRule一致を得たがCurrent Grant失効、またはCase C1正式Linkなし | Read-only候補は保持。HostのActual EffectとCase承認は拒否／未決、Receiptは独立 |
| **ODR-9** | Markdown表のRule/Relationの意味行を変更し、Mermaidのレイアウトだけも別に変更 | 意味行は実生成Go分岐・独立Expectedを変え、レイアウトだけでは変えない。Go Delegate-onlyは不合格 |
| **ODR-10** | CLI読取、Studio表示、AI説明で一つのSource/Rule/Contextを使う | 同じMeaning版を参照しつつ、各Consumerの実受領・開示範囲・Source Pin一致は別に検収 |

ODRは**既存#4490 ORG-BEH-04、#1180/#2514、BRMS設計（#4765、旧Draft #4723）のT1〜T8、Graph Fixture #4709への引渡し用参照名**であり、新しいExpected SSOT・Schema・Engineを定義するものではない。Case C1とr7を実データとして一つに結合する受入ではない。

### 29.4 最初の実コード変更を、入力が変わるとGoの判断が変わる一点に絞る

1. **S0（現行資格）**：mainのWorkspace Loader/Source Index、現行RoleAssignment/Responsibility、Function Context（`CoverageUnestablished`）と[限定Markdown Reader #4722](https://github.com/hat47x/tei-platform/pull/4722)を固定。#4722はGraph表のbyte span／多重Edge等を読める**read-only Reference**であり、正式`*.tei.md` Reader・Rule/Generatorを実装済みにしない。
2. **S1（最初のGo PR候補）**：既存BRMS/DSL/Operator Owner #988/#1637、Source Reader #2621/#3030が採用した**狭いIF/RuleまたはMarkdown表の一条件**を、実型付き式→実Go判断分岐へLoweringする。まず合成Rowset/Person Keyの明示値でODR-1/2/4/5を比較し、表のRule行や条件を変更すると実生成ロジックと結果が変わることを確認。製品Reader未実装なら当該入力は`unsupported`とし、暫定手書きGoはReferenceにしか数えない。
3. **S2（実Readの接続）**：BEH-01/02の必要ReadとCoverage、実Provider→Function Contextの境界を確認してから同じRuleを接続。ODR-3の**見かけ上1人でも未確定**を最重要負例として実行し、結果とObserved/Expectedを同じAttemptで比較する。Native SQLのcursor終端だけを独立Read完了へ昇格させない。
4. **S3（実Product Consumer）**：通常`tei` CLI・独立ConsumerでSource/Rule/Plugin Artifactと結果/理由を実受領する。Studio/AI/SHOはSource Pin・開示・実受領を独立に確認。Capability/Host Grant/Effectは別Ownerの実契約へ渡す。
5. **S4（汎化と自己生成）**：同じ条件の表から別のDomainのIF/Constraintへ展開し、TEI生成／外部Delegate／手書きGo／未対応の義務分母と、定義簡素化を同じ独立Expectedで評価する。CLI Stage1→Stage2とDesktop Stage2の受入を混同しない。

**優先度**：製品主線のStudio Stage1→Stage2（#2831/#4583）および通常`tei` CLI実Provider/独立Consumer（#2586/#4495）がP0。BRMSの設計文書は[#4765](https://github.com/hat47x/tei-platform/pull/4765)でmain統合済みだが、製品実装と業務意味の採否は別判断、TEI-native Graph/Rule生成は#2621/#951/#1121のCLI-first実証。組織Ruleは**第二の実用例**とし、P0を妨げる新Hard Gateを設けない。

**停止条件／証拠上限**：本節はドキュメントのみ。正式Decision Table Schema・hit policy・Rule Language・Reader/Generator・実組織Provider/CLI・Host Effect・Owner意味受理は実装済みと主張しない。Caseに不存在な承認規則、Rule/RoleからのGrant、Nullable/Partialの無言でのfalse化、Page図面からの業務意味決定、DecisionだけでのDB Commitを禁止する。


## 30. 候補判断の確定範囲を「確認できた人物」と「全件性」に分ける（2026-11-15）

> **今回の結論**：§26/§29の「不完全Readでは唯一／ゼロ件を確定しない」を、**何が肯定できて何が未確定なのか**まで精密化する。現行`functioncontext.From`は`Rowset.FullyRead`と`CoverageUnestablished`を別管理し、[main統合 #4729](https://github.com/hat47x/tei-platform/pull/4729)はMarkdown Graph/Rule候補の一条件を**Goの実分岐へ生成して別プロセスで実行**できるReference段階に達した。これは意味のある新実績だが、組織C1の二Relation Join/実Provider/必要Read閉包/Current Grantが完成したことを示さない。本節は設計と実装引渡しであり、新コードや製品実行は行っていない。

### 30.1 候補に関する主張は、一つの4値Enumでは足りない

合成D1/R1のread-only規則で「PがR1のRoleAssignmentを持ち、D1へのResponsibilityを持つ」と言える根拠は、**同じ正式Person IDへ結合できる二つのRelation Occurrence**にある。必要なReadが部分的でも、各Occurrenceの存在・同定・時点・Scopeが真正と確認できれば「P1に正の一致経路を観測した」とは言える。一方、取得した集合全体が部分的なら「P1だけである」とは言えない。

- **Observed positive paths**：確認できたPerson IDごとに、RoleAssignment/ResponsibilityのOccurrence ID、Source位置・版、Role/OrgUnit Key、実Row/QueryとRead Cohortを保持する。独立した複数Pathを一人のPersonへ集約しても、経路と版を捨てない。単なる同名はpositive pathに含めない。
- **Universe/Required Read closure**：その要求Ruleに必要な集合と、WHERE/EXISTS/NOT EXISTS、期間、Scope、RLS、Limit、別Providerの未取得・Snapshot一貫性・Person同定までが**すべて閉じた**と確認できるかを別に判定する。必須情報を記述できない場合も`unestablished`であり、ゼロ件を完全としない。
- **Rule qualification**：存在を要する正条件だけならObserved Pathは成立し得るが、**不存在を要する例外条件、自己承認禁止、失効、例外Role、Case関連**が追加されれば、関連する否定条件のRead閉包なしに「正式な適格者」とは言えない。業務上の意味Ownerが未採用の規則を「適格条件」として推定しない。
- **Action qualification**：上記すべてが確定してもCurrent Host GrantとCase Revision/実Effect/Receipt/ACKは独立。Candidate集合と承認実行を一体のGo関数・Permission結果へ縮約しない。

**§26のcomplete-none/one/many/incomplete-or-unknownは画面・Scenario向けの結果分類**として維持するが、実装の説明には「確定した正の経路と候補者集合」「必要集合の完全性」「判断できる主張の種類」を分けて提示する。新しい製品共通Result型やRule Engineを採用する提案ではない。

### 30.2 同じObservedを持つ2軸の判定表

以下は**合成の正条件のみ、Person IDと各正のPathが妥当**な場合のExpectedである。役割・責任を確認できていない場合、そもそも正の候補へ数えない。列中の`complete`は**必要Source/Relationship/時点/Scope/Read Cohortが独立に十分と認められた場合**を指す。現行Native SQL Cursorの読了だけでは満たさない。

| 観測された正のPerson数 | Required Readがcomplete | Required Readがpartial／unestablished |
| --- | --- | --- |
| **0人** | **0人と確定可能**。検索Scopeと否定条件を含むRead証拠が必要 | **0件に見えるだけ**。候補なしを宣言できない |
| **1人** | **唯一の候補と確定可能**（採用済みRuleの範囲内） | **P1の正の経路だけ確認**。唯一性・全件性は不明 |
| **2人以上** | **複数候補と全件集合が確定可能**。業務RuleがuniqueならConflictを報告 | **少なくとも複数の正の経路を確認**。唯一候補という主張は**既に反証できる**が、全候補の人数と集合は不明 |

**非対称性**：部分取得で2人が確認できた場合、これから追加で観測する候補が増えることはあっても、既に確認済みの異なるPerson IDが同一だったことにはならない（本人同定に異論がない場合）。したがって「唯一候補ではない」は言えても、「候補はこの2人だけ」は言えない。0人/1人から唯一性や不存在を肯定することはできない。RLS等によって同じPersonと見えた別Identityが後から解決し直される場合は、前提のPerson同定が失われるため上の推論自体をやり直す。

また、正の経路が見えても**後から不適格条件が判明し得るRule**では、候補の正当性は単調に増加しない。肯定の単調性が成り立つのは、固定された明示的な正条件と、その証明済みSource/Identity/時点の範囲内に限る。一般の業務適格性・認可へ拡大しない。

### 30.3 現行機構を使う最初の小PRの境界を、実ファイルと断線箇所で指定する

**既存の実績を再利用し、組織専用Coreを作らない。**

| 既存機構・固定証拠 | 既にできること | 次のPRで実際に接続・検証すること |
| --- | --- | --- |
| [#4729](https://github.com/hat47x/tei-platform/pull/4729) `reference/tei-md-graph-reader/rule.go` と `rule_test.go` | 限定Markdown表→Source byte spanを保つGraphRule→`e.from/e.to == nodeID`の**実Go条件分岐**→別`go run`→独立Expected。BOM/CRLF、逆辺、layout-only等 | Readerの一般化を先に行わない。組織のRelation/Ruleを適用するなら**正条件のPerson同定・二関係Joinが未対応**と明記し、ReferenceのGraph一辺処理をCandidate判断と偽称しない |
| `internal/operations/org_staged_approval_candidate_test.go` | RoleAssignment/Responsibilityの実Source存在と、構造からのHost権限・副作用非導出 | まず§26/§29の合成Ruleと必要Relation/Person/ReadのGapを同一Sourceでassert。構造Presence PASSをRule実評価とは呼ばない |
| `internal/functioncontext/functioncontext.go` と既存`TestCoverageCeilingDoesNotMoveWithTheRowset` | 実Browse Query投影でCursor終端と母集団全件性を明確に分離。0/1/多行でも`CoverageUnestablished`／`EmptyJustified=false` | 追加のConsumer向け断言禁止：**0/1/2人の観測集合に対する上の判定表**を、独立Expectedと実Coverageから検証。単なる関数のテスト再掲では合格にしない |
| `internal/query/derived_qx27_nonvalue_dependency_test.go` | WHERE/EXISTSの**出力値へのLineageに現れない必要Field/Relation**が実Go IRへ残ることを限定確認 | 必要Read閉包の候補と価値Lineageを区別。Native SQL解析が完全・権限上全件取得済みと暗黙に宣言しない |
| `reference/org-semantic-views/scenario-fixture.json` のr7／[#4567](https://github.com/hat47x/tei-platform/pull/4567)の限定実PG案 | r7の合成人数/配賦/時点Expected、Native as-of実PG限定結果（当該Draftの固定HEAD） | 組織Person Link、A2旧新物理版の同一DB保持、実Query→Function Context→独立Consumerが未接続のままなので**Product全件資格**は別PRとし、C1 Caseと合成r7のSourceを混ぜない |

**実コードPRの候補順は二つだけ**：
1. **PR-A：確定できる主張の境界**。既存#4490 BEH-01/02の実時点・非出力依存に並行し、同じ合成D1/R1/Source IDでCR-00〜04／ODR-1〜3の**正の経路・distinct Person・必要Read/Coverageの状態**を検証。Expectedは#1180/#2514が管理する既存Scenarioへ追加し、Go側でExpectedを生成しない。実Rule/ReaderのMechanism CalledとSourceが追えなければ`Reference-only`に留める。
2. **PR-B：Ruleの実生成と実Consumer**。上のRead/Key/Rule版が固定された一条件だけを、既存#4729のGraph/Rule実Go生成経路から**より一般的な型付き関係の正条件へ橋渡しできるかFit/Gap検証**。実装できた場合に初めて別プロセスGoの結果・変更前後のSource byte span・Independent Expected・通常製品CLIの実受領を各々記録。正式`*.tei.md` Loaderは#2621/#3030の選択・実受理を待ち、手書きGo Relation JoinをTEI生成済みロジックへ計上しない。

この二PRは提案上の最小分割であり、**既存#4490の正式順序（BEH-01/02が先）と、製品P0 #2586/#2831を変更しない**。Source名、Rule、Identity、時点、Scope、Read completeness、Generator/Plugin/Target版、実ProcessとConsumer、独立Expected ID、Evidence SHAを同一試験の束縛項目として記録する。実Go Referenceの成功を実組織Provider・正式Reader・Host認可の成功に拡大しない。

### 30.4 継続検証で必要な変異と停止線

既存CR/ODRの番号を増やす代わりに、以下の**メタモルフィックな対照**を重ねる。

- **可視集合を固定しCoverageだけcomplete→partialへ変更**：正のP1 Pathは消えないが「唯一・全件」の主張だけ消える。現行`Function Context`だけでcompleteへ上げる実装は失格。
- **partialの正のP2 Pathを追加**：1人→少なくとも2人で唯一性の否定は可能になる。ただし完全な候補集合にはならない。複数Pathの同Personを追加しても人数は増えない。
- **関係の否定例外（`NOT EXISTS`等）を後から追加**：正の二関係Pathが残っても「業務適格」とは主張できなくなり、必要Read集合を更新。出力値のLineage・Row Countに差が出ない変更も影響として検出する。
- **Graph Layoutだけ変更／Relationの向き・ID変更**：Layoutだけは実生成Ruleの意味結果に影響させず、Relationの意味変更は生成GoとExpectedの差分で検出。Source byte不変とMeaning不変を同一視しない。
- **Case C1・Host Grant/Principal・旧Receiptを追加**：別Source・別Authorityの未受理関係はCandidateの正の経路へ暗黙結合しない。見つかった正の候補だけでCurrent Grant、EffectやACKを発行しない。

**停止線**：partialをnone/uniqueへ昇格、複数観測だけで全件と断言、否定条件の未取得をfalse扱い、RoleAssignmentだけで承認適格・Host Grant発行、r7とC1の無断Person対応、Graph Referenceの一辺Go生成を正式な組織Decision Engine完成とすること。§30は既存設計の実装計画補正であり、製品用Goの新実装・CI/Provider/Host/Owner受理は**NOT RUN**。


<!-- org-candidate-go-actual-shape-20261115 -->
### 30.5 最初のGo回帰をDraftとして着手した実証範囲（2026-11-15）

[コードDraft PR #4737](https://github.com/hat47x/tei-platform/pull/4737)で、`internal/operations/org_staged_candidate_positive_witness_test.go`を追加し、**文書の想定のみだった§26/§30の最小正例・反例を実Goテストの対象へ移した**。追加先は既存`operations`のテストで、第二のProduct Engine/Parser/Expected Storeや既存Sourceの変更はない。

- **正式Sourceの実読込**：`workspace.Load("reference/org-staged-axis")`から、RoleAssignment→Person/RoleおよびResponsibility→Person/OrgUnitのTarget/RelationKeyを実IR上で照合する。現SourceにCase C1のData/Rule/権限が存在すると想定しない。
- **合成Positive Join**：固定R1/D1条件でPerson IDが同一の二Relation Occurrenceだけを候補経路とし、異Person IDのラベル一致、欠損Person ID、重複/別Path、異なるRead Cohortを区別する。取得範囲が`partial`でも確認済み正経路は残し、可視0/1人を全件・唯一へ昇格しない。異なる2人の確かな正経路は唯一性の反証に限って利用する。
- **独立Expectedの位置**：Goテストの静的リテラル期待値10ケース（実装結果から生成しない）を暫定とする。正式Expected/Conformanceの採否は既存#1180/#2514へ返す。テストだけの`closed`は明示的なSynthetic Closed World前提で、Product Native SQL Cursorの読了や`functioncontext.From`の`CoverageUnestablished`から取得しない。
- **実Contextを二つ接続する限定検査**：合成`BrowseQueryEnvironmentExecution`のRoleAssignment行とResponsibility行を、**それぞれ製品コードの`functioncontext.From`へ通す**。二つのContextから、別々のテスト用Consumerが各Relation Occurrence ID・Person ID・Role/OrgUnitを取り出し、正のPerson経路を照合する。両Queryは異なるSynthetic Query IDとSource Digestに束縛し、**「同じQueryを二度読んだ」「同じ出典版である」ことを捏造しない**。各ContextのCursor読了と`CoverageUnestablished`を分け、Person IDがNULLなら候補ゼロ件へ変換せず拒否。0/1/2人の正の一致は確認できても、必要Reader全件の資格は認めない。
- **資格の限界**：関係のSource Target/Keyは実Workspace IRから確認するが、二つのContextへの入力行は合成であり、**本当の同一DB Snapshot／Read Cohortは成立していない**。コード内の`test-fixture-cohort`はテストの外部仮定に限る。二つの実Context投影とテスト用Joinを、TEIが正式Relation Join/RuleをLoweringした証拠や、実Provider/SQL・Case C1承認・Current Grant・Host Effect/Receipt/ACKの証拠にしない。

**実装の次段**：PR #4737の同一HEAD CIでSource/IR RelationKey、合成Positive Join、実`functioncontext.From`の0/1/2行・NULLを通した`TestOrgStagedPositiveCandidateActualFunctionContextCoverage`とNULL同定拒否の実PASSを検証し、成功した場合も「実Source＋合成Context/Consumerの限定PASS」にとどめる。その後、#4490 BEH-01/02の実時点・非出力依存・Read取得の実証を先行し、実Query→Function Context→独立Consumerで同じExpected/Attemptを照合する。最終的なRuleの実Codegenは#4729/#4733のGraph/Rule生成Referenceから別途接続する。

**Source Pinに関する次の橋渡し**：[main統合済みGraph/Ruleの管理Source原文・Index照合 #4751](https://github.com/hat47x/tei-platform/pull/4751)は、管理Rootから実ReaderのSource byte/span・Source Index同一性・変更後の旧Artifact失効を**Markdown Graph Reference**として実検査した。これを組織C1のReader/Rule出所への再利用候補とする。ただし、実`org-staged-axis`のRelation、二つの合成Query Digest、Function ContextのSourceRevision=`unknown`を**自動的に同一のAccepted Source Pinへ束縛できるわけではない**。次のProduct試験では、`Source/World/Rule/Query/Provider Mapping/Read Cohort/Consumer`をそれぞれ証拠として照合し、Source Indexが存在するだけでMeaning Acceptanceや実Read完全性へ昇格させない。

**CIの実証上限と失敗の帰属**：初回HEAD `99341c5d`の[Health #43639067283](https://github.com/hat47x/tei-platform/actions/runs/43639067283)は**failure**。追加Goと当時のmainのGraph Ruleファイルのgofmt、別領域のSQL/定数検査で失敗。後続HEAD `61513ae2`の[Health #43641147796](https://github.com/hat47x/tei-platform/actions/runs/43641147796)も**failure**。追加Goと当時のmainのSQLite Windowテストのgofmt、別領域の定数検査で失敗した。各ログにおいて`go vet`は成功し、`go test ./...`の失敗を**組織候補の回帰テスト自体の不合格とは断定しない**。以後、追加ファイルの整形と新mainの取り込みを進めているが、**これらの古いHEADの成否を最新HEADへ引き継がない**。

**現時点**：PR #4737はDraft／未マージ。Go 1.26実CIの新HEAD完了前にPASSは主張しない。本追記もドキュメント更新であり、Owner Meaning受理と製品E2Eには進んでいない。


<!-- org-c1-cohort-proof-to-product-20261115 -->
## 31. 二つの実Contextを同じ業務判断に用いるための受入契約（2026-11-15）

### 31.1 何を確かめれば「同じ候補集合」と呼べるか

§30.5 / [コードDraft #4737](https://github.com/hat47x/tei-platform/pull/4737)では、RoleAssignmentとResponsibilityの行を**それぞれ実`functioncontext.From`に投影**できるところまで進んだ。しかし入力は合成であり、二つのQuery ID・Source Digestがあることは、両者が**同じ業務時点・同じDB Snapshot・同じ取得対象**である証拠にはならない。次はテスト用の`test-fixture-cohort`を製品資格へ持ち込まず、実Providerが確認できる最小の一往復に限定する。

候補判断の前に、既存のSource/Query/Provider/Function Context/Attemptの証拠を次の観点で突合する。新しい組織専用Envelope、Snapshot Store、Rule Engineは作らない。

1. **意味と同定**：両Sourceの正式なPerson Key、Relation Occurrence、Role/OrgUnit、適用Scopeと採用されたMappingが一致すること。同名・画面Label・取得順から人物を推定しない。正式SourceにないCase C1→Person/Responsibilityの接続は行わない。
2. **時点の一致**：`validAt`、`knownAt`、必要な発効・失効条件をQueryごとに保持し、両方の業務判断に適合する時点であることを示す。r7のA2旧新版の実DB共存が未成立の間、二時点人物一覧を実証済みとはしない。
3. **観測集合の整合**：実Provider/Database Instance、Read Snapshotまたはそれに相当する同一性の根拠、Query/params、行Scope、RLS/Limit/Partition、Rowset取得状況を照合する。**同じ接続先・同じTransaction名・両Cursor終端だけでは同一Snapshotや全件性を推認しない**。単一Queryで両Relationを取得する方式も比較対象とし、二Query方式との意味同値を独立Expectedで試す。
4. **必要Readの閉包**：正のRelation二本だけでなく、Ruleが参照する否定例外、委任、役割の有効性、非出力依存など、採用したRuleのRequired Setを用途相対に閉じる。`Rowset.FullyRead`と`CoverageUnestablished`を同一視せず、未取得・部分取得・読取拒否はそれぞれ未確定として残す。
5. **結果と実行資格の分離**：確認済みの正のPath（下限証拠）、業務適格な候補集合の全件性、Case責任、現在Principal/Grant、Effect/Receipt/ACKは別々に判定する。完全な一人候補が得られても、承認・代理操作・送信はHostの現在資格とCase Revisionがなければ実行しない。

この契約の重要な性質は**単調な正の証拠と、閉じた集合を要する否定の証明を区別する**ことにある。部分Readでも、Person Keyと正のRelationを確認できればそのPathを記録できる。異なる二人の正のPathが揃えば「正の一致が一人しかいない」は否定できる。ただし、否定例外や適格性を決める条件が未取得なら、二人が**業務上の承認適格者**だとは言えない。可視行だけで候補0/唯一/全数を宣言しない。

### 31.2 最初の製品試験に追加する反例（既存Expectedへ割り当てる）

| 検査 | 入力の差分 | 許容する主張・拒否する主張 |
|---|---|---|
| OCC-01 | 同一の実Read範囲で二Relation・人物同定・必要条件が閉じ、1人一致 | 候補1人。なおCase責任・Host Grantは別 |
| OCC-02 | 同条件で一致0人、必要Readが完全 | 該当なし。単なる可視0行とは区別 |
| OCC-03 | 可視1人のままCoverageのみpartialに変更 | 正のPathは保存、候補唯一性はunknown |
| OCC-04 | partialでも異なる2人の確認済み正Path | 正の一致は複数と反証可能、全候補集合・適格性はunknown |
| OCC-05 | 同じPersonの異なるOccurrence/複数Path | 人数を水増ししない。Occurrence自体は消さない |
| OCC-06 | 片方のPerson KeyがNULL/未受理Mapping | 0人へ変換せずidentity unresolved |
| OCC-07 | 二つのQueryでSnapshot/時点/Scopeの証拠が不一致または欠落 | 同一Cohortによる候補確定を拒否 |
| OCC-08 | RLS/Limit/権限拒否・未取得のNOT EXISTS依存 | 全件性・業務適格性を拒否。非開示情報を診断に漏らさない |
| OCC-09 | r7同一validAtのknownAtを07-01→07-03へ変更 | 4→3所属、3→3人、3.0→2.4 FTEを独立に照合。Case C1と自動結合しない |
| OCC-10 | Case移管、旧Grant、後着Response、D1→D2→D1 | 旧Revision/Receiptから再承認・再実行をしない |

OCCは**既存#4490 ORG-BEH-01/02/04、#4501 CX、#1180/#2514の検査観点の索引**であり、新しいExpected ID体系・Scenario正本ではない。Providerの完全性を立証できないケースは、想定値が1人でも`unknown`を期待する。

### 31.3 実装順とOwner

- **OCP-0：コードDraftの資格確定**。#4737の最新固定HEADで局所Go Test・全体CIを分けて確認。既存の合成二Contextは正経路・NULL・CoverageのReference証拠に限定する。失敗したHEADの結果を後続へ持ち越さない。
- **OCP-1：BEH-01/02を先行**（#4490）。正式なPerson Link/履歴版、as-of条件、非出力依存、必要ReadとCoverageを選定する。現SourceのMembership→Person、Occupancy→Person、RoleAssignment/ResponsibilityのTemporal Gapは#2386 Ownerの採否を待ち、仮の結合を正式Sourceへ書き込まない。
- **OCP-2：実Read Cohortを一つ実証**（#2586/#4495/#4490）。実Provider/SQLの一往復で、Source→選択Query→params/Rowset→`functioncontext.From`→独立read-only Consumerを同じAttemptに記録する。単一Query構成と二Query同一Snapshot構成を比較し、証拠のない方式は`unestablished`のまま停止する。
- **OCP-3：生成側の同値**（#2621/#1121/#4729/#4733、BRMS設計#4765）。採用済みのRelation/RuleだけをTEI-native Sourceから型付き条件・Go分岐へつなぎ、Rule変更・Relationの向き変更で生成Codeと結果が変わり、レイアウト変更だけなら意味が変わらないことを検査する。単なるGo Delegateは達成に含めない。
- **OCP-4：Case/Host/表示へ段階送達**（#4501/#1174/#2516/#1124）。同じ受理された判断結果をCLI・Studio/SHOのread-only投影と照合してから、Case Revision、Current Grant、Effect、ACKを各Ownerの別ゲートで検証する。複数画面で同じ候補を表示できても実行資格を与えない。

**完了条件**：一つの選択済み業務Sourceに対し、二つのRelationの人物同定・時点・取得範囲・否定依存が説明でき、OCC-01〜10で「観測事実」「全件候補判断」「現在の実行資格」を混同しないこと。実データReadが未成立なら、その原因と不足証拠を同一Attemptに残して停止する。

**資格と優先順位**：ここで追加したのは設計・検査計画だけ。PR #4737の合成Function Context実装は実Provider/同一Snapshot/受理Rule/Host Effectの証拠ではない。今回の新Go/PG/CLI/Windows/Studio/Host試験とOwner Meaning Acceptanceは**NOT RUN / NOT ACCEPTED**。全体P0の通常製品`tei` CLI初回実Provider Read #2586とStudio Stage1→Stage2セルフビルド #2831は独立維持し、組織C1を新しいHard Gateにしない。

<!-- org-c1-decision-explain-simulation-20261115 -->
## 32. 業務判断の説明・事前シミュレーション・実行を同じ意味に結ぶ（2026-11-15）

### 32.1 BRMSの設計統合を、組織C1の実装資格と混同しない

[BRMS統合設計#4765](https://github.com/hat47x/tei-platform/pull/4765)はmain統合済みで、部分観測下のUnique判断、業務説明、Mockによる早期シミュレーション、型付きMeaningからのコード生成を整理した。これを§31の組織Read Cohort契約へ適用する。ただし、**BRMS設計がmainにあること、Graph Rule ReferenceがGoへ生成できること、組織の合成Contextが二つ作れたこと**は、組織C1の業務判断が製品経路で完成したことを意味しない。

初期業務例は、合成D1/R1の「ある組織に対して必要な役割と責任の両方が確認された人物の一致経路を列挙する」とする。人物とRelation Occurrenceの識別、Role・OrgUnitのKey、時点条件、対象Tenant/Scope、必要Readの閉包、否定例外、業務判断の出力を**同じAccepted Sourceから解釈・生成**する。ここで「正の一致経路を列挙する」ことと「承認できる人物を決定する」ことは、まだ別の業務仕様である。Case C1固有のResponsibility RuleやPerson Linkが正式Sourceにない間は、説明・Mock・Rule表のいずれでも推定して埋めない。

三要素分析法では、**データモデル**がPerson/RoleAssignment/Responsibility/Relation occurrenceと時点の意味を、**機能モデル**がRequired Query/候補判断/理由の導出を、**業務モデル**が対象Case・職務・後続アクションの責任を、それぞれ示す。Studio/SHOの図表と文章は同じ意味モデルのProjectionであって、独立の正本ではない。SUIや会議・画像・CSVから抽出された候補は、Source/Scope/位置・意味Ownerの採用が済むまで組織事実に昇格しない。

### 32.2 一つの業務Sourceから得る成果と、それぞれの判定

| 同じ意味モデルから派生させる成果 | まず証明すること | 成立したと扱わないこと |
| --- | --- | --- |
| 業務説明・判断理由 | Rule ID、参照したRelation/時点/欠測、元Source位置を追える | 推測で補った説明の正式受理、現在の実行資格 |
| 決定表・Gap/Overlap診断 | 有限Domainと必要入力に限定した一致・矛盾・不足 | 未取得の候補がいないこと、全Tenant・全時点への一般化 |
| 事前シミュレーション | 契約が明記されたMockと独立Expectedで0/1/複数/partial/NULLを区別 | 実ProviderのSnapshot/Row Scope、実DB保存・外部Effect |
| 生成Go・Target結果 | Accepted Rule変更が生成条件と結果を変えることを同一Source/Generator版・別Processで確認 | Sourceから手書きGoへdelegateしただけのセルフビルド達成 |
| CLI・Studio・SHO表示 | 同一Source/Attempt/判断理由の用途別Projectionと非開示条件が保たれる | 図面選択がCase移管やHost Grantを発生させること |
| Hostへの実Action | Case RevisionとCurrent Principal/Grant、実Effect Receipt、必要ACKを照合 | 旧Revision・旧Grant・事前Mock結果による再実行許可 |

説明文は規則と業務の記述をほぼ直訳できる範囲で作り、独立した自然文の意味正本は設けない。説明とテスト結果が一致していても、元Source・採用Meaning・生成器入力が食い違えば不合格とする。新しいRule Server/Simulation Engine/Scenario Storeや日本語DSLを増設しない。

### 32.3 変更の伝播と再受入の境界

**変更の種類を区別する**。Source説明・図の配置のみ変更した場合、原byte/Source Indexの再検証は必要だが、業務Ruleの意味が不変である可能性を残す。Relationの向き、Person Key、時点、Decision Rule、Provider/Operator版を変えた場合は、該当する意味依存・生成物・Consumer/独立Expectedを再資格化する。Case Revision、Current Grant、Document Disclosure、Plugin Lockは、その現在資格を別に確認する。World Fingerprint／Model Revision／Artifact Revisionを混同しない。A→B→Aで旧Receiptや旧受入を自動復活させない。

**Studioの編集資格も同様**である。同じP2が複数のMembership/Role/Responsibility Occurrenceを持っていても、Tree/Graph/Table/Temporal Viewでそれらを一つの行へ潰さない。逆編集はSourceへの一意の対応付けと版の確認を要し、表示候補や集計を直接書き戻さない。

### 32.4 次の作業を小さなProduct試験へ集約する

- まず#4490のBEH-01/02を満たすRead条件と#2386 OwnerによるPerson/Role/責任の意味選定を確定する。これは通常製品CLI初回実Read #2586を妨げない。
- #4737の正のPathと二Context合成回帰を、**一つの実Provider Read Cohort・実Context・独立Consumer**に段階接続する。OCC-01〜10では、実Source/Query/DB Snapshot/Scope/Required Set/時点を明示できないとき、判断をunknownのまま保持する。
- #4765のBRMS説明/有限Unique分析と#4729/#4733の限定Go生成を、正式な `*.tei.md` Reader・採用Meaning・既存Generatorへつなぐ最小一Ruleで比較する。説明・Mock・Go実行の三者が同じRule/Sourceを使うことを測り、生成器の実コード消費と単なるdelegateを分ける。
- 同じ判断理由をCLIと将来のStudio/SHOへ用途別に提示する。現在のRead/Disclosure Grantを確認せず非公開Person/件数/理由を出力しない。Case C1の移管と承認実行は#4501/#1174の別検収とする。

**計画上の完了ライン**：一つの受理された業務Ruleについて、出典・必要Read・候補Path/判断保留理由・説明/Mock/生成コードを追跡でき、実Readと実Actionの不足を過大評価しないこと。使い回したGo実装や画面ごとの二重Ruleを削減できるかも計測する。

**現在の資格**：#4765は設計がmainに統合済み、#4729/#4733のReference生成は限定実績、#4737は合成入力Go Draftで製品実Read Cohortを立証していない。本節で新しい実Go/PG/CLI/Windows/Host/Studio試験とOwner Meaning Acceptanceは**NOT RUN / NOT ACCEPTED**。全体P0は #2586 と #2831 のまま変更しない。

<!-- org-c1-read-cohort-first-product-20261115 -->
## 33. 正の候補経路から実データに基づく判断へ移る最小の製品試験（2026-11-15）

### 33.1 合成Go回帰を、到達点と未達点の両方から評価する

既存の[組織候補コードDraft #4737](https://github.com/hat47x/tei-platform/pull/4737)では、実WorkspaceのRelation Keyと、二つの**合成Read**を実製品関数`functioncontext.From`へ投影した結果を、独立したテスト用Consumerで検査した。人物IDのNULLを「該当者なし」に変えないこと、同一人物への複数経路を別人物として数えないこと、partialの正の一致があっても唯一性を確定しないことを検証対象としている。一方、同一DB Snapshotや必要Readの閉包は試験内の仮定にとどまる。初回HEAD `4f0ea3e`のRepository Healthは全Go TestとvetがPASS、整形検査がFAIL（組織テスト自身と、当時mainにあった別のSQLiteファイル）。後続の組織テスト整形修正は**新しいHEADのCIで独立判定**し、古い結果から合格を継承しない。

この成果を「実組織の判断機能が完成した」とは表現しない。次の製品試験は、単に実SQLを2回呼ぶのでなく、**観測された業務Relationと、その観測から言える結論の範囲**を同じAttemptで示す。

### 33.2 実Queryへの最短接続と選択基準

最初は、既存の実Providerと`functioncontext.From`を使い、**一つの選択されたDB環境で一つの業務Queryを実行する**。実際のRoleAssignment/Responsibilityを読むためのQuery、引数、Scope、実行時点、Rowset、Relation Occurrence IDとPerson Keyを、Readerと別Consumerへ同一Attemptで引き渡す。通常の`tei` CLIからの実選択・実Invokeは#2586/#4495がOwnerであり、先行する受注Queryの成功を組織の成功とは数えない。

二つの関係を読む実装方式は、次の順に比較する。

1. **一つのQueryの中で条件を閉じる案**：RDBで対象の関係を結合・絞り込み、同じSQL評価内の行を得る。ただしQueryそのもののSnapshot整合と、RLS・Limit・否定条件・有効時点を含む母集団の完全性は別に確かめる。Inner Joinで不可視・欠落した片側Relationを、存在しないことの証明にしてはいけない。
2. **二つのQueryを同じ読取範囲にそろえる案**：Providerの実接続・トランザクション隔離・Snapshot・選択環境・時点・Scopeが共通であることを証拠に残し、片側だけ再読取・RLS差・途中変更の反例を作る。トランザクション名や二つのQueryのSource Digestをそろえるだけでは同一Snapshotを証明しない。
3. **共通の観測範囲を保証できない案**：観測した正の一致経路は、出典が確かな範囲でそのまま残す。ただし、全件候補・唯一性・「誰もいない」という判断は`unknown`に止める。型付きResultを新設せず、既存Function ContextのCoverage/Claimと独立Expectedで区別する。

最初の正例に採用する方式は実Providerの能力とQueryの意味に応じてOwnerが選ぶ。単一Query方式も全件性の万能な証明ではない。Native SQLで結果が得られた事実を、業務上のRequired Setが閉じた証拠へ格上げしない。

### 33.3 判断に必要なものを先に宣言し、説明を後から作る

判断する内容を「D1に対するR1の正の関係を持つ人物の列挙」に限定した場合と、「C1を承認できる人物の確定」に広げた場合では、**必要な読取集合も受理Ownerも異なる**。後者にはCase→OrgUnit/Responsibilityの正式な意味、時点・委任・除外・職務分離・承認禁止条件・現在Grantが必要になり得る。その採否は#2386および#4490/#1174へ返し、Rule表やAIの説明から暗黙補充しない。

決定表、自然な業務説明、Mock、生成Goは、**受理された業務上の意味と必要Read集合を共有する派生物**にする。例えば「P1に正の関係がある」と「P1が唯一の承認者である」は異なる文であり、partial/未取得条件の下では後者の説明を生成しない。人が読める説明文の修正だけで実際のRule・生成コードを変更せず、Rule変更なら生成Goの分岐と独立Expectedに差が現れることを検査する。

SourceのRaw byte、候補の構造指紋、採用Meaning、生成Sourceの実Builder消費、実行時のQuery/Provider/Rowset、Current Grant/Effect/Receiptは別の証拠である。どれか一つのSHA一致や画面の同一表示で残りを代用しない。A→B→Aの再出現でも旧Read/Grant/Effectを無条件に再利用しない。

### 33.4 次の最小PRと受入票

| 実装単位 | 既存Owner | 受入時に必要な対照 | 不合格・保留条件 |
| --- | --- | --- | --- |
| **実Read-1**：一つのOrg Queryを実Provider→Context→独立read-only Consumerへ | #2586/#4495/#4490 | 選択Environment/Instance、実SQL/args、実Rowset、Source/時点/Scope/Attempt、NULL・0行・拒否の独立Expected | Mockや参考ツールのReadを通常製品CLIの実Readと数える |
| **実Read-2**：二Relationの一致経路とCoverageを同じ観測範囲で検査 | #4490/#2506/#2386 | OCC-01〜08の0/1/2人、同一人物の複数Occurrence、partialと完全、RLS/Limit、非出力依存、Snapshotずれ | 同名PersonやCursor終端だけで同一性・全件性を認定 |
| **生成-1**：選定した一つの正の関係Ruleを正式Reader→型付きMeaning→生成Goで実行 | #2621/#988/#1121/#4544 | Rule・Edge方向・有効時点の変更と生成条件・独立結果を対応付け、Builderが生成Sourceを実消費 | Goにルールを二重記述しただけのdelegate成功 |
| **表示-1**：判断理由とSourceをCLI・Studio/SHO向けに再投影 | #1124/#2516/#4501 | Sourceに戻れるRelation ID、時点、Coverage、未受理Case接続の保留、現在の開示Scope | 不完全な候補を確定者として表示、Private件数・理由の漏えい |

これらは新しいExpected/Scenario体系を作るためのIDではなく、§31のOCP-0〜4とOCC-01〜10を**実コードPRに渡す作業単位**である。既存#1180/#2514の独立ExpectedとDriver Scenarioを再利用する。

**停止条件とP0**：正式Person/Case関係が受理されていない、DB版が共存しない、観測範囲を保証できない、または現在Grantが未確認なら、それぞれ該当する段階で保留する。最初から全ての組織業務機能を一度に実装しない。通常製品`tei` CLIの初回実Provider Read #2586とStudio Stage1→Stage2 #2831の優先順位は不変。ここに書いた実組織DB/CLI/Reader/Host/Studio試験は**未実施**で、Owner Meaning Acceptanceも**未受理**である。

<!-- org-c1-cross-view-identity-20261115 -->
## 34. 組織・REA・案件処理を横断するとき、同じ人物と責任をどう確かめるか（2026-11-15）

### 34.1 三つの視点は接続するが、同一人物・同一権限を推定しない

既存の組織C1は、人物の所属・役割・責任を読む**組織の視点**である。REAのEconomic Agent/Resource/Event/Commitmentは、業務資源と経済的な参加・交換の**業務事実の視点**である。CaseのHandling Unit・Responsibility・Handoffは、対象案件の受渡しと現在の手続を扱う**案件の視点**である。同じ名前、IDの文字列、あるいは画面上の近接だけで三者を結合しない。

例えば「D1の役割R1を持つP1が、イベントE1の当事者で、案件C1の承認者でもある」という説明を生成するには、三つの事実それぞれにAccepted Source・時点・Scopeがあり、**P1⇄REA Agent、Agent⇄Event、Case⇄担当責任**の意味ある対応をOwnerが受理している必要がある。REAのAgentと組織Personを同一型として一律に扱わない。REAの関係からCaseの現在Grantを導出しない。現状の`org-synthetic-r7`とCase C1の別Fixtureを同じ実業務Worldとして混ぜない。

この接続は、新しい共通Schemaや汎用Organization/REA Runtimeを追加するためではない。組織・REA・プロセスの各Sourceが示す意味を既存標準Data/Function/Businessモデルで参照し、受理済みの関係だけを既存Query・Rule・Generatorへ渡す。

### 34.2 四つの時点と実行資格を独立に確かめる

| 対象 | 何を示すか | 代用してはいけないもの |
| --- | --- | --- |
| **有効時点（validAt）** | その組織関係や業務事実が有効だった時点 | その値をDBから読んだ時刻 |
| **認識時点（knownAt）** | 遡及訂正を踏まえて、どの版の事実を知っているか | 二Queryの同一DB Snapshot |
| **観測範囲（Read Cohort / Attempt）** | どのProvider・Instance・Isolation・Snapshot・Tenant/Scopeで何を取得したか | 正式な業務意味の受理、母集団の全件性 |
| **現在の実行資格（Current Grant）** | 今、誰がそのActionを実行できるか | 過去の所属・REA参加・Case担当の一致 |

**観測した事実・確定できる業務判断・実行できるActionは別段階**とする。Role変更やCase移管の途中で、同じP1が過去の責任経路に残っていても、旧Grantや既存Receiptが復活することはない。A→B→Aで同じ値が再び現れても、Snapshot・Source Revision・現在Grantを再確認する。

### 34.3 横断判断を安全に再利用できる最小の試験

| 反例ID | 一因子の変更 | 正しく保留・拒否する判断 |
| --- | --- | --- |
| **OXV-01** | 組織Person P1とREA Agentの同名・ID形式のみ一致 | 正式Linkのない同一主体認定 |
| **OXV-02** | 二Relationは同じvalidAtだがknownAtが異なる | 遡及訂正前後の関係を同時に正当化 |
| **OXV-03** | knownAtは等しいが実Read Snapshot/Scopeが違う | 一つの完全な候補集合として結論する |
| **OXV-04** | Personには複数のRelation Occurrenceがある | 人物・REA Agentを二人分と誤計数 |
| **OXV-05** | 正の参加・所属経路があり、除外／非出力条件が未取得 | 「唯一」「承認可能」「該当者なし」の確定 |
| **OXV-06** | CaseのHandling Unitが移管され、旧Grant/Receiptが存在する | 過去の担当者による再実行の許可 |
| **OXV-07** | 構造上のData関係は読めるがFunction/BusinessのMeaningが未受理 | 「この機能がこのDataを業務上利用する」との断定 |
| **OXV-08** | Studio/SHOで候補Path・人数・理由を表示するが現在の開示資格がない | 非公開のPerson ID・件数・判断理由の漏えい |

ここで列挙したOXVは**既存独立ExpectedとDriver Scenarioへ渡す検証観点**であり、第二のExpected Store、汎用証明サービス、永続Result Enumではない。部分取得でも異なる二人物の正の経路が確かなら唯一性を反証できるが、REAの当事者資格・案件承認資格の証明は別に必要である。図からの編集でも、多重Occurrence・版・Source位置が一意に確定しない限り自動Commitしない。

### 34.4 実装Ownerへ渡す順序

まず**組織Read-1/2（§33、#4490/#2586）**で同一Read Cohort・必要Read集合を実証し、**#2386**でPerson/Role/Responsibility/Case Linkの意味を受理する。その後、**REA既存Owner（#3394）**の受理済みAgent/Participationと最小の一関係だけを対応付ける。正式`*.tei.md` Reader・型付きRule・実GeneratorのOwner（#2621/#988/#1121）がその関係を生成Goへ反映したことを既存#1180/#2514のExpectedで照合する。Caseの状態変更・Host Grant/Effectは#4501/#1174の別検収に残す。

Studio/SHOは、同じSource位置・時点・判断理由・欠測の区別を表示する**読取側のProjection**として始める。安全な編集はPreview→Resolve→Admit→Commit→独立再Readを既存UI/操作Ownerへ返し、候補Graphからの不可逆な逆編集を禁止する。Sourceの説明文・構造指紋・生成Go・実Read・Runtime Grant・Effect Receiptは別の証拠で扱う。

**計画上の停止線**：この§34はREA・組織・案件の既存設計を横断する採用前の検収条件である。現時点で同一実DB Worldからの統合実Read、REA AgentとPersonのOwner Link受理、Case C1の正式Rule、Product `*.tei.md` Reader、生成Go、実Host Grant、Studio E2Eを実証・受理したわけではない。全体P0の#2586・#2831は維持する。

<!-- org-c1-person-record-version-20261115 -->
## 35. 人物との関係と履歴版を先に確定し、組織の実Readを検証可能にする（2026-11-15）

### 35.1 「二時点Queryが書ける」と「同じ所属の改訂版を保存できる」は別の達成

組織の合成例 `org-synthetic-r7` は、同じ有効時点について認識時点を変えるとMembership数・FTEが変わること、P2が複数の所属経路を持つことを独立Expectedとして示す。しかし、**保存する行の同一性と版の同一性はまだ製品で解決されていない**。既存の[履歴GAP特性試験 #4633](https://github.com/hat47x/tei-platform/pull/4633)は、現在のMembershipがPersonへの正式Linkを欠くこと、物理Persistenceの単独 `membership_id` 主キーでは同一所属の訂正前後を共存させられないこと、現行Queryの結果だけでdistinct Personを確定できないことを検査する。これは問題の**検出**であり、解決済みとの主張ではない。

[二時点Query・物理Mapping修正 #4567](https://github.com/hat47x/tei-platform/pull/4567)は、物理表 `public.org_memberships`、有効時点・認識時点の半開区間、`valid_to` / `known_to` の対応を試す。使い捨てPostgreSQLでのopt-in試験も用意しているが、局所的なSQL実行が通っても、同じMembership occurrenceの複数認識版が保存できたことや、Personと結び付いた人数・FTEの計算の正しさは保証しない。#4566と#4567はmainへ統合済みだが、独立した二つの正本として採用しない。

### 35.2 三つの意味判断を先にOwnerへ返す

| 判断すること | 最小の選択肢・確認点 | 選択前に禁止する推論 |
| --- | --- | --- |
| **MembershipとPersonの関係** | Membership→Personの直接関係、またはEmployment/Affiliationを介した関係。複合キー・有効期間・多重性・兼務の扱いを#2386/#1126で受理する | Membershipを数えただけで実人数とすること、Person列が存在すると仮定すること |
| **Membership occurrenceと訂正版の識別** | 業務上のMembership IDと行・版のIDを分けるか、複合キー／履歴表などを用いるか。訂正・削除・再入と時間区間の重なりを明記する | `membership_id`単独PKのまま同じIDの旧新2行を共存できると宣言すること |
| **Queryが必要とするReadの閉包** | 必要なPerson Link、関連する全Membership版、validAt/knownAt、Tenant/Scope、非出力依存・RLS・Limit・Snapshotを一つのAttemptで示す | Cursor EOFや単独SQLの0行から「所属なし」「承認者なし」と断定すること |

採用する具体的な物理方式は現段階で固定しない。単純な一時点所属だけを必要とするアプリに、全履歴Schemaや新Temporal Engineを一律に強制しない。正式採用はMeaning Ownerが行い、AIの提案・Graphの可視化・テスト用Fixtureを採否の代わりにしない。

### 35.3 次の一巡で比較する独立Expected

| 検証 | 必要な証拠 | 未達のときの扱い |
| --- | --- | --- |
| **MVR-01：人物同定** | 実Workspaceの受理済みPerson LinkとSource位置、複数MembershipでもPersonを重複計数しない対照 | 行数のみはMembership数。実人数は判定保留 |
| **MVR-02：旧新版の共存** | 同一Membership occurrenceの訂正前／後の行を隔離DBに保存し、両版を独立に再読込できる | SQLの時点条件のみの成功は履歴保存PASSにしない |
| **MVR-03：二時点結果** | 同一validAtでknownAtを変えた実Provider結果を、r7独立ExpectedのMembership/FTE/Personへ対照 | 合成Go計算や別Snapshotの結果を流用しない |
| **MVR-04：物理・業務Keyの衝突** | 同一業務ID・別履歴版、複数所属・複数Person、NULL、重複行を一因子ごとに試す | 未受理のJoinを自動補完しない |
| **MVR-05：業務判断への接続** | 上記と§33 RoleAssignment/ResponsibilityのRead Cohortを同じ採用World/時点に束縛 | 合成r7とCase C1の別Sourceを便宜上Joinしない |

MVRは既存#1180/#2514および#4490のBEHに渡す**試験観点**であり、新しいExpected Storeや永続Result Schemaではない。

### 35.4 実装順とブランチ統合の停止線

最初に#2386/#1126で関係と版識別を受理し、#4633のGAP検査を「存在しないことを確認する試験」から「採用された関係・保存・再読取が成立する試験」へ置き換える。続いて#4567のQuery/Mappingと使い捨てDB実行を現在のmain上で再検証し、実Provider→Function Context→独立Consumer（#2586/#4495）と二Relationの同一Read Cohort（#4490）へ接続する。型付きRuleと実Go生成・実Builderの接続は正式Reader Owner（#2621/#988/#1121/#4544）へ渡す。

[組織候補Go後継PR #4796](https://github.com/hat47x/tei-platform/pull/4796)はmainへ統合済み。合成二Contextの正のPath・partial・NULLを検査する回帰であって、実Provider Read Cohortや承認適格者の確定ではない。過去HEADの整形・全体健全性失敗を消さず、当該コードの現在資格は統合時のHEADと独立CIで別途判断する。#4633/#4567は既にmainへ統合済み。ただしGAP特性試験と局所的な物理Query試験であり、人物Linkや旧新版共存の実装・受理を証明するものではない。

**優先順位と限界**：通常`tei` CLIの初回実Read #2586とStudio Stage1→Stage2 #2831は独立P0として維持する。§35は未解決の意味・物理保存・受入経路を収束させる計画であり、今ここで新しいDB版保存、実組織Provider E2E、正式業務Rule、Host Grant、Owner Acceptanceを実装・受理したものではない。

<!-- org-c1-asof-input-contract-20261115 -->
## 36. 二時点Queryの入力名と実SQLの参照を一致させる（2026-11-15）

### 36.1 合成試験で見逃した実際の不一致
組織の`as_of_membership.tei`は`input valid_at`と`input known_at`を宣言している一方、main上のSQLは`:valid_from`と`:known_from`を参照していた。さらに、物理Queryテストと使い捨てPostgreSQLテストは旧名の引数を与えており、構造試験は新名を期待していた。**同じ製品入口を検査するテスト同士が、異なる入力契約を正としていた**。実行経路の結果が合って見えても、宣言と実呼出しの不一致を見逃す構造だった。

修正対象を**宣言済みの評価時点名**にそろえる。データ列`valid_from`・`known_from`は「区間の開始」、引数`valid_at`・`known_at`は「いつの値を求めるか」であり、同じ名称へ潰さない。半開区間の判定は `from <= at AND (to IS NULL OR at < to)` を維持する。Datasource、SQL Dialect、物理テーブル、Result Mapping、業務上のMembership IDは変更しない。

### 36.2 三つの独立対照と失敗の扱い

| 検証対象 | 期待する事実 | なお証明しないもの |
| --- | --- | --- |
| **宣言・SQL照合** | `valid_at/known_at/allocation_min`がQuery入力とSQL Placeholderで一致。旧名を引数として渡すことを拒否 | Person Link、旧新版の履歴共存 |
| **実Query Binder・Result Mapping** | 同じ入力を実バインダへ渡し、引数の取り違え・未宣言入力・別DBを拒否。列順に依存せず結果を解釈 | 実DBの内容・Snapshot/Coverageの完全性 |
| **隔離PostgreSQL Read** | valid/known両境界とNULL上端を、独立Expectedで評価。Skipは実Read PASSとしない | 同一Membershipの複数版保存・二Relation同一Read Cohort・現在Grant |

CLI・Studio・生成Goから再利用する際も、**単一の受理済みSourceにあるQuery Inputを契約の正本**とし、呼出し元が任意のAliasを追加して互換とみなさない。Sourceの列名変更とInput名変更は別の変更であり、Consumerとテストを追随させずに旧Evidenceを再使用しない。

### 36.3 実装範囲と次の停止線
今回のコード修正は、既存`*.tei` Queryと既存Go回帰の引数を一致させる**限定的な製品修正**である。§35の意味Owner選択（Membership→Person）と版識別・同一Occurrenceの実DB二版保存は依然未完了。#2586の通常CLI実Provider受領、#4490の二Relation同一Cohort、#2621/#988の正式`*.tei.md` Reader→Rule生成Go、#2831のStudio Stage2を自動達成したとしない。独立Expectedは既存#1180/#2514を利用し、新Query Engine、Alias Registry、第二テスト正本を作らない。

**実装の合格条件**：修正後の固定HEADでGo構造試験・実バインダ試験・使い捨てPostgreSQL opt-in試験の実行結果を分けて報告する。Go静的検査や一般のRepository Health成功だけで後者をPASSとしない。使い捨てDBを用意できなければDB実証は未実施と記す。

<!-- org-c1-real-pg-duplicate-revision-20261115 -->
## 37. 同じ所属の訂正前後を保存できない現行主キーの限界を、実DBで確認する（2026-11-15）

### 37.1 実測する対象を「二時点検索」と「履歴版の共存」に分ける

§36の隔離PostgreSQL試験は、`valid_at/known_at`と半開区間による**別々のMembership occurrence**の検索を実証した。一方、§35のMVR-02は、**同一Membership occurrenceの訂正前後を保存したまま、異なる認識時点から再読込できること**を要求している。現行の`membership_id`単独主キーでは両者は同じ達成ではない。

ここでは、製品の`org-staged-axis`が示す単独主キーと一致した隔離DBに、まず所属A2（配賦0.60、認識開始2027-04-01）を保存する。次に**同じA2**として後の認識版（配賦0.90、認識開始2027-07-03）を追加しようとし、PostgreSQLの`unique_violation`（SQLSTATE `23505`）で拒否されること、元のA2が変更されず一行だけ残ることを独立に検査する。単に「エラーになった」だけでは、接続障害等を主キー制約違反と誤認するため、SQLSTATEも照合する。

### 37.2 正例・負例を異なる資格として保持する

| 検証 | 実際に確認すること | そこから認めない結論 |
| --- | --- | --- |
| **Query宣言／SQL照合** | 実Workspaceが読み込んだInput集合とSQL Placeholder集合が一致し、未宣言の追加Placeholderを拒否する | SQL全方言での構文解析／実DBのRow Coverage |
| **隔離DB二時点検索** | 異なるMembership IDの行がvalidAt/knownAtの各境界で絞り込まれる | 人物の実人数、同一Membershipの旧新版保存 |
| **隔離DB版共存の負例** | A2を同一IDで二度挿入すると`23505`で拒否され、旧行は残る | 履歴機構の完成、版の識別方式の決定 |
| **将来のMVR-02正例** | 意味Ownerが受理した識別・保存方式で旧新版を両方再読込できる | そのままCase承認・実Host Grantまで許可 |

負例の成功は「**現在の保存方式では訂正版を共存できない**」ことの実測であり、「訂正履歴に対応した」という合格ではない。時点別に異なるデータを見せたいからといって、業務Membership IDに適当な枝番を付け、同一の所属かどうかを曖昧にしない。変更後の行だけ残す上書きも、過去の認識を再現する履歴保存とは異なる。

### 37.3 次に受理すべき設計と実装順

#2386/#1126は、Membership occurrenceの業務同一性、訂正・取消・再所属、Person Link、兼務・多重性を先に選択する。物理化は、業務IDと版IDを分離する方式、複合キー、履歴表等を比較し、採用方式に応じてQuery・Persistence Mapping・独立Expectedを同時に更新する。特定の保存方式や全アプリへの二時点Schema義務化は、Owner受理前に決めない。

既存#1180/#2514/#4490のMVR-01〜05、#2586の実Provider→Function Context→Consumer、正式Reader/Generator、Studio Stage1→Stage2は引き続き別票とする。今回の追加試験は既存の隔離DB opt-in Workflowを利用する。CIが`SKIP`した場合やGoビルドで停止した場合は、**この負例を実測済みと報告しない**。全体Repository Healthが他領域で失敗しても、試験単位の実PASSと製品全体のPASSは分離する。

<!-- org-c1-realpg-23505-evidence-20261115 -->
### 37.4 隔離PostgreSQLで確認した失敗と、残る正例（2026-11-15）

固定HEAD `8cf10feb5677ea8e97dec364eb1954a041b76455` の[実PostgreSQL試験 run 43681066038](https://github.com/hat47x/tei-platform/actions/runs/43681066038)は**completed/success**。ジョブログで、`TestOrgAxisAsOfActualPostgresOptIn`の新しい「同一Membership occurrenceの訂正版を共存できない」負例と、従来のvalidAt/knownAt境界4例がすべて**明示PASS**した。対象Goファイルの`gofmt`検査と隔離DB作成も成功し、SKIPをPASSに読み替えていない。

この試験ではA2の二度目の挿入がPostgreSQL SQLSTATE `23505`で拒否され、元行が一行のまま保持される。**確認できた結論は現行PKの保存制約であり、訂正版の保存・復元を実現したことではない**。Source/意味/Provider Dataset/Consumer/Grantの資格は別票に残す。なお、[PR #4866](https://github.com/hat47x/tei-platform/pull/4866)はGitHub上`closed/unmerged`であり、PR自体をマージ済みとは記録しない。現在mainのGoテスト2件と本設計§37のblobが当該固定HEADの内容と一致することを確認したうえで、計画の引渡しだけをこの節で確定する。

次の**MVR-02正例**は、#2386/#1126がMembership業務同一性と履歴版の識別を受理した後、同一所属の旧新版を実際に共存保存し、同じvalidAtに対するknownAtの違いで両版を再読込する試験である。現行PK拒否の負例だけを増やしても、この正例には進まない。

<!-- org-c1-revision-key-candidate-probe-20261115 -->
## 38. 訂正版を保存できる候補と、同時に複数版が有効になる危険を別に検証する（2026-11-15）

### 38.1 否定された単独主キーの代わりを、実装前の比較対象として扱う

§37で、現行`membership_id`単独主キーでは同一所属A2の旧新2版を保存できないことが、隔離PostgreSQLで確認された。次の実験では、**製品のPersistence MappingやQueryを変更せず**、既存の使い捨てPostgreSQLに一時テーブルだけを作り、物理主キー候補`(membership_id, known_from)`を試す。A2旧版（knownFrom=2027-04-01、knownTo=2027-07-03、配賦0.60）と新版（knownFrom=2027-07-03、上端なし、配賦0.90）が共存し、境界の直前／ちょうど境界で読み分けられるかを検証する。

ただし「二版を保存できる」と「**任意のknownAtで一つの版に解決できる**」は別の性質である。第三のA2（knownFrom=2027-06-01、knownTo=2027-08-01、配賦0.70）も複合主キー上は異なる行なので挿入できる。既存の新版と重なるknownAt=2027-07-03で複数の版が同時に該当することを試験で確認する。**複合主キーだけでは時間区間の非重複も、訂正の意味も保証されない**。複数行を黙って最後の一行に縮退させず、業務上の裁定前は曖昧な候補として扱う。

### 38.2 方式比較で確かめる点

| 比較する保存方式 | 期待できる点 | 残る契約・検証 |
| --- | --- | --- |
| 業務ID＋認識開始時点の複合PK | 異なるknownFromの同一所属版を共存できる可能性 | knownFrom重複、区間重なり、同時訂正、時点粒度、取消・再所属 |
| 業務IDと版IDの分離 | 版を明示し、訂正経路を追いやすい | どの版がどの時点に有効か、自然キー・制約・参照整合性 |
| 現在行＋履歴表などの分離 | 履歴不要アプリと現在値を分けられる可能性 | 原子的な移行、過去値の再読込、二Queryの同一Snapshot、障害復旧 |

どれか一つをTEI共通方式として採用したわけではない。時間区間の非重複、同時更新・競合、上端NULL、既存Membership関係との後方互換、実Query/Provider/Migrationでの再読込、異種Consumerに渡すIdentity／Version／Coverageの分離を、#2386/#1126の意味受理と#2586のProduct検収に対応付けて比較する。

### 38.3 今回の試験資格と次の製品検収

同じ隔離DBの`TestOrgAxisAsOfRevisionKeyCandidateOptIn`は**実験用の一時テーブル**だけを使い、トランザクション終了時にはロールバックする。独立Expectedは（1）同じA2の二版が保存される、（2）境界前後では各一版を返す、（3）区間の重なる第三版を加えると二つの異なる配賦が同時に該当する、の三条件である。SQL実行に成功しても、正式`*.tei.md`のMeaning、Product Persistence/Query生成、Person Link、実Provider Read Cohort、Host Grantには受理を広げない。

試験が実CIで成功した後、意味Ownerの選択に沿って**製品`*.tei`のPersistenceとQueryを更新し、同じvalidAt・異なるknownAtから二版を実Provider経由で独立Consumerへ渡す正例**へ進める。複合PK採用を試験結果だけで固定しない。Product CLI初回実Read #2586、Desktop Stage1→Stage2 #2831は引き続き独立P0とする。

<!-- org-c1-revision-probe-pass-20261115 -->
### 38.4 実PostgreSQLでの比較結果と、採用をまだ決めない理由（2026-11-15）

[PR #4880](https://github.com/hat47x/tei-platform/pull/4880)をmainへ統合（`c6ebebf273b4f3aa4bfc5c694d4f28f0537ff9c4`）。固定HEAD `6fe73a1a8344ddc415f80b2f1ca402657d8bff45`の[隔離PostgreSQL専用CI run 43684287479](https://github.com/hat47x/tei-platform/actions/runs/43684287479)は**completed/success**。ログに`TestOrgAxisAsOfRevisionKeyCandidateOptIn`と境界前／境界一致の2サブケースが明示PASSし、試験本体内で二版共存と重複時点の異なる二版の検出も成功した。既存の実Query試験、対象Goの`gofmt`、明示必須PASSチェックも通った。Cache Full vs Incrementalは[run 43684287449](https://github.com/hat47x/tei-platform/actions/runs/43684287449)で成功。全体Repository Healthの合否と実Provider→Consumerは別に判断する。

**得られた結論**：単独PKの保存拒否に対し、複合キー候補は一時表上で二版を保存し境界で読み分けられた。しかし重なる第三版も格納でき、knownAtだけでは一版に定まらない。つまり複合キーが十分条件ではない。Ownerが訂正、取消、再所属、時点区間の非重複または競合の表示・解消方法を受理する前に、標準のPersistence Mappingへ反映しない。

次の製品差分は、意味Ownerが選んだ方式と制約を実`*.tei` Source/物理Mapping/Queryへ反映した**同一Membershipの二版保存・実Provider Read・独立Consumer正例**である。今回の実験の一時テーブルやSQLをそのまま製品実装として流用しない。

<!-- org-c1-bitemporal-rectangle-20261115 -->
## 39. 二時点の版競合を「有効期間×認識期間」の重なりで捉える（2026-11-15）

### 39.1 一つの時間軸だけで履歴の正否を判定しない

§38の複合キー候補は旧新の版を保存できても、同じ認識時点で二版が該当する危険が残った。ただし、`known_from/known_to`が重なる二行を無条件に不正とすれば、**同じ認識時点に把握されているが、有効期間は前後に分かれる**正当な変更履歴まで排除してしまう。訂正・異動・取消を一律の「known期間非重複」へ押し込めない。

単一のMembership occurrenceについて「指定されたvalidAtとknownAtにおける属性値は一つに決まる」という意味をOwnerが選ぶ場合、競合を判定する候補は、二行の**有効期間も認識期間も重なること**である。各版は二つの半開区間の直積領域として比較する。これは物理制約の提案であり、すべての組織関係に単一値性を強制する新Core仕様ではない。異なるMembership occurrence、兼務、複数の役割は同一人物について重なってよい。

### 39.2 追加する独立対照（ORG-BT-01〜05）

| 受入観点 | 合成入力と期待 | 禁止する推論 |
| --- | --- | --- |
| ORG-BT-01 訂正時の境界 | 同一A2旧版と新版はvalid期間が同じでもknown境界の前後で一版ずつ | 履歴版が共存しただけで実Providerが正しく使えるとは言わない |
| ORG-BT-02 正当な有効期間の交替 | 同一A3の二版はknown期間が同じでも、valid期間が隣接し重ならないため、各validAtで一版 | known期間の重複だけを制約違反にしない |
| ORG-BT-03 二軸が交差する競合 | A2の第三版がvalidとknownの両軸で新版に重なると、同一評価点で二版を返す | 主キーが異なるからといって一意性を保証しない |
| ORG-BT-04 片軸だけ外れた時点 | 第三版のvalid終了・known終了、valid開始前では元の新版だけに戻る | 区間端点の排他を曖昧にしない |
| ORG-BT-05 所属と人物の粒度 | 異なるMembership IDや同一Personの兼務は、上記の単一Occurrenceの版競合とは別に数える | Membership版数・Membership数・Person実人数を同一視しない |

`TestOrgAxisAsOfBitemporalRectangleCandidateOptIn`は既存の隔離PostgreSQL `tei_org_axis_e2e` に接続し、トランザクション内の一時テーブルでORG-BT-01〜04を検証する。既存製品のPersistence・Query・Ruleや正本fixtureは変更しない。CIでは試験名の明示PASSを必須とし、未実行（SKIP）を実証済みにしない。ORG-BT-05のうち、**別Membership occurrenceが同一validAt/knownAtで共存する正例**を隔離DBで確認する。複数Membershipを同一Personに対応付けて実人数を計数する検証は、人物の正式Relation/Owner意味受理が必要なため今回のSQL試験には含めない。

### 39.3 物理実装前に分ける判断

- **業務意味**：同一Occurrence、訂正、実際の所属変更、取消・再所属、別Occurrence、複数値を許す関係の区別は#2386/#1126が選ぶ。訂正イベントの有効日と記録日は新しい二人・二所属の証拠にはならない。
- **保存制約**：単独・複合PK、版ID、二次元区間重なり検査、同時Writerの競合、境界・NULL上端・遅延訂正を比較する。制約を将来のPostgreSQL実装へ寄せるか、他Providerにも移せる検証とするかは既存DB/Provider Ownerの仕事であり、検証用一時テーブルの振る舞いを標準DDLとしない。
- **読み取りと利用**：一意に読めても、Person Link、Source Revision、Read Cohort、Scope/全件性、Business Rule、現在Host Grantは独立。二行が返った際の`LIMIT 1`やソート先頭採用を、業務判断の解決に使わない。

### 39.4 次の実装ゲート

候補SQLの実測後は、#2386/#1126による単一値性・訂正と異動・Occurrence/版IDの意味受理を条件として、採用方式を正式`*.tei`の保存・Queryへ反映し、同一A2の旧新二版を実Provider→Function Context→二Consumerで同一World/Snapshotから再読込するMVR-02/03正例へ進める。競合の検出だけでなく、**正しい履歴が拒否されず、実際の競合が黙殺されない**ことを両面から確認する。

この§39は比較試験と受入条件の拡張であり、採用済みTemporal Engine、組織別Authorization、製品MVR-02合格、Owner意味受理、Studio/Host E2Eを意味しない。通常CLI実Providerの#2586とDesktopセルフビルド#2831を先行P0に保つ。

<!-- org-c1-realpg-product-gates-20261115 -->
## 40. 実PostgreSQLの検証結果から、正式な所属履歴と業務判断へ進む（2026-11-15）

### 40.1 合格した範囲を確定する

[PR #5027](https://github.com/hat47x/tei-platform/pull/5027) は main に統合済み（squash commit a8d3c4f8ef47f1ca4ffc431165d9f4d52c943a5f）。[隔離PostgreSQL run 43707188012](https://github.com/hat47x/tei-platform/actions/runs/43707188012) は completed/success であり、次の3テストが同じrunに明示PASSした。

- TestOrgAxisAsOfActualPostgresOptIn：現行単独membership_id主キーでは同一所属A2の訂正前後を保存できず、SQLSTATE 23505で拒否される。一方、既存の二時点Queryで異なる所属IDの半開区間を読める。
- TestOrgAxisAsOfRevisionKeyCandidateOptIn：試験用複合キーでは旧新二版を共存させられるが、認識期間が重なる第三版まで自動的に拒否されない。
- TestOrgAxisAsOfBitemporalRectangleCandidateOptIn：known期間が重なりvalid期間が隣接する正当な交替、同じA2の訂正境界、別所属A4の同時共存、二軸が交差する版競合、片軸の交差が消えた時点を区別できる。

**ただし二版共存・二軸競合の正負例は隔離DBの一時テーブルによる物理実験**である。正式なTEI Persistence/Queryが二版保存を実現したわけではない。現行の reference/org-staged-axis/databases/org-store/persistence/membership.tei は membership_id 単独主キー、as_of_membership.tei は valid_at / known_at / allocation_min を受け、結果は membership_id / org_unit_id / allocation の3列のまま。Personへの正式Link、履歴版ID、distinct Person・FTEの製品実計数は未実証。

同じPRの全体Repository Health [run 43707188006](https://github.com/hat47x/tei-platform/actions/runs/43707188006) は failure。他のREA・Studio・各領域の失敗を含む。**対象の実PG PASSと全体Healthの不合格を両方記録し、互いに読み替えない**。

### 40.2 三つの同一性と五つの時点を分ける

| 区別 | 意味・受入上の要点 |
| --- | --- |
| Membership occurrence | 一つの業務上の所属関係。兼務、異動、再所属を同一・別Occurrenceのどちらとするかは業務Ownerが選ぶ。Person/部門IDや表示行を代用しない |
| Assertion/record revision | 同じ所属について、どの認識時点に何を主張していたかの版。旧新の訂正履歴を同じ業務IDに結ぶ |
| Provider physical row | RDB/APIの物理保存場所・PK・版列。物理行の同一性だけで業務上の所属の同一性を確定しない |
| valid-time | 関係が業務上いつ有効か |
| known-time | その内容がいつ認識されていたか |
| recorded-at | Providerが実際に書き込んだ時刻。known-timeの開始ではない |
| observed-at / evaluated-at | 外部Sourceの取得・観測と、Query/Ruleの評価時刻。業務上の有効期間とも現在Grantとも異なる |

この区別はS3など履歴を使うProfileに適用し、S1の簡潔な組織モデルへ全列・履歴Engineを強制しない。validAtとknownAtの評価点で単一値を期待するという制約も、適用する関係とScopeをOwnerが受理した場合だけ用いる。

### 40.3 業務単一値性と読取結果の全件性は別条件

同じMembershipの二版について、valid区間とknown区間が**ともに交差する場合**、同じ評価点で競合し得る。ただし区間非重複はPKだけでは保証されない。PostgreSQLのrange/exclusion constraintはDB Provider側の比較候補だが、技術的に書ける制約をそのままTEI標準DDLや全組織の業務規則へ昇格させない（[PostgreSQL Range Types](https://www.postgresql.org/docs/current/rangetypes.html)）。

また、実Providerから一版だけ取得しても、別版が存在しないとは限らない。Source Revision、Provider Alias、Snapshot/Cohort、Scope/RLS、必要なRelation・Field、Filter、Limit、Cursor、非出力依存の取得と完全性を照合する。SQLの1行／0行、Cursor EOF、LIMIT 1、同一表示のいずれも、単一候補・不存在・唯一の承認者を確定する証拠ではない。

### 40.4 次の製品縦断を一つの業務世界で検収する

| Gate | 実際に結ぶもの | 独立した完了条件 |
| --- | --- | --- |
| O-P1 業務意味 | #2386/#1126、Membership→Personと訂正・異動・再所属、Occurrence ID・版ID、単一値性 | Ownerが関係・多重性・時間条件を受理。直接Person LinkかEmployment/Affiliation経由かを暗黙補完しない |
| O-P2 永続履歴 | 正式なTEI Persistence/Schema差分・Migration・実Provider | 同じA2の旧新二版を正式Sourceに基づいて同時保存し、再起動後に両版を読み戻す。実験用一時テーブルを流用しない |
| O-P3 二時点Query | 正式as_of_membership、Postgres Binder/Result Mapping、Function Context | 同じvalidAt・異なるknownAtで独立Expectedに一致。Source版・Scope・Read Cohort・Coverage・allocation_min等の非出力依存を照合 |
| O-P4 二Consumerと業務Rule | #2586/#2506のFunction Context、#2497/#2516の投影、既存BRMS/Case Owner | CLI・Studio・SHO等の異なるConsumerへ同じ受理済み関係・版・未確定を渡す。候補の0/1/複数・partial・競合を区別し、判断理由を追える |
| O-P5 実行 | #2499/#1174のHost Authority・Effect/Receipt | 候補・通知・委任・現行Grant・実操作対象・Commit/Receiptを別資格で実測。過去の組織版から現在の許可を導出しない |

O-P2/3の合格をO-P4/5へ昇格させない。通常CLIの初回実Provider Read #2586とStudio Desktopセルフビルド #2831は並列の先行P0に保ち、組織C1の高度機能を新たなHard Gateにしない。

### 40.5 次に必ず残す反例とExpected

- **MVR-02/03**：同一所属の旧新二版を正式Persistenceへ保存・再読込する。org-synthetic-r7のA2（既存の2027-07-02境界）と隔離PG候補のA2（2027-07-03境界）を混合せず、それぞれのSourceと独立Expectedを保持。
- **ORG-BT-02/03/05**：known期間だけが重なる正当な交替、二軸が重なる版競合、異なるMembershipの同時共存。候補PG成功後、正式QueryとProviderへ移した時点で再検証。
- **取得漏れ**：partial、RLS、別Alias/Replica、未取得Person Link、NULL、Limitにより0件・1件だけ見えていても、唯一性や人物不存在を確定しない。
- **計数の粒度**：Membership件数、distinct Person、配賦FTE、役職在任、Case責任は別の値。二つの所属にいるP2を二人と数えない。
- **変更影響**：knownAt、validAt、allocation_min、非表示Filter、Source/Rule revision、Read Cohortが変われば旧Claimの再利用資格を再判定する（#2582/#2600）。
- **REA／AI／SHO**：外部Candidate、Source位置、observed-at、Owner採否を分け、Person/REA Agent/Account/Principalを自動同一視しない。図の表示優先やAI提案は業務上の本務・責任・Grantを作らない。

既存#1180/#2514/#4490のExpected/Scenario/Attemptを利用し、二つ目のExpected Store、新しい組織Core、Temporal Engine、Workflow/Authorization Runtimeを増やさない。新しい受入票ではSource/World版、Occurrence/Revision、validAt/knownAt、Provider/Snapshot/Scope/Coverage、Consumer、Expected/Observed、Owner意味受理と実Effect資格を別欄に保持する。

<!-- org-two-axis-exclusion-20261115 -->
## 41. 二時点の単一値制約をDBで守る方式と、Provider間の受入境界（2026-11-15）

### 41.1 読取時の曖昧さ検出と、保存時の競合防止は別の能力

§39〜40の実PostgreSQL検証では、一つの所属A2に対して有効時点と認識時点の両方が交差する第三版を**読取時に複数行として発見**できた。しかし、複合主キーだけではその版の挿入を防げない。保存側で単一値性を保証するには、Ownerが受理した「同じMembership occurrenceでは、任意の validAt と knownAt の組に対して高々一版」という業務Ruleを、Providerの同時Writerを含めてどう守るかを決めなければならない。

PostgreSQLには、スカラーMembership IDの等値比較と二つの時間Rangeの重なりを組み合わせる **GiST EXCLUDE制約** がある（[PostgreSQL公式Range Types](https://www.postgresql.org/docs/current/rangetypes.html)）。今回の候補は btree_gist と tstzrange を使い、半開区間の「境界で接する二版」を許しつつ、**同一Membershipの valid区間・known区間がともに交差する挿入**をSQLSTATE 23P01（exclusion_violation）で拒否する。

この制約の採否は、実装可能性とは独立した業務Owner #2386/#1126の判断である。単一値性が不要な関係・別Occurrenceの兼務・複数の関係軸へ一律に適用しない。org-staged-axis の正式Persistence、共通DSL、Graph Core、認可機構にはこの実験から新しい制約を自動追加しない。

### 41.2 隔離PostgreSQLの追加候補試験と期待する差分

新しい TestOrgAxisAsOfExclusionConstraintCandidateOptIn は、既存CIの使い捨て tei_org_axis_e2e DB内で、rollbackされる単一トランザクションを用いる。トランザクション内で btree_gist を準備し、TEMP TABLEと二軸EXCLUDE制約を定義する。正式テーブル・既存Data・拡張の永続インストールは行わない。

| 試験 | 独立期待 | 取り違えてはならない意味 |
| --- | --- | --- |
| A2の訂正 | 同じvalid区間でもknown期間が境界で接すれば旧版・新版を保存し、knownAtで読み分ける | 旧版の物理行消去や別Occurrence発行ではない |
| A3の有効期間交替 | 同じknown期間でもvalid期間が隣接すれば保存し、validAtで読み分ける | known期間だけの重複を一律禁止しない |
| 別所属A4 | A2と同じ二時点で別Membershipが存在しても拒否しない | 異なる所属を同一人として確定したわけではない |
| A2の第三版 | 同一Occurrenceで二軸がともに交差する版を投入すると、制約名付き23P01で拒否する | 23505（単なる重複PK）や任意のProvider失敗と混同しない |
| 失敗後の再読込 | SAVEPOINTを戻した後、旧新の正しい版が残り、Queryが動く | 実HostのACK/Receiptや障害復旧を立証したわけではない |
| A5の訂正更新 | 同じDBトランザクション内で旧known区間を閉じ、境界から新版を追加すると両版が保存可能 | 正式業務処理のCommit、別接続同時更新・再試行の安全性は未実測 |

対象CIにはこの候補を必須PASSとして追加する。実行しなかったTestのskipを成功として扱わず、Go formatting・DB名確認・実SQLSTATE・受理された行の再読込を別々に検査する。**PRの固定HEADにおける実CI成功が確認されるまでは、この表はExpectedでありObservedではない。**

### 41.3 Provider中立の意味と、PostgreSQL固有の制約を混ぜない

| 方式 | 利点と制約 | 採否を決める観測 |
| --- | --- | --- |
| 候補A：DB-native EXCLUDE | PostgreSQLの競合排除機構を使える。btree_gistの有無・DDL/Migration・GiST Index・同時Writer/lock・メンテナンスを伴う | 同一時点の競合防止、正当な境界許容、同時コミット、訂正順序、SQLSTATEと復旧。Provider限定で明示採用するか |
| 候補B：Provider/Operationの事前読取→検証 | Provider種別をまたぎやすいが、読取後から書込までに別Writerが挿入できる。単なるSELECT後INSERTでは競合を防げない | SERIALIZABLE/対象範囲Lock等で競合を閉じる実証、lost update・再試行・Receiptの扱い |
| 候補C：版保存とSnapshot投影を別テーブル・文書に分割 | 監査履歴と現在表示を区別しやすいが、二重正本・部分更新・再計算の失敗が発生し得る | Transaction/Outbox/再構築・対象キー・二Consumerの同一Snapshotを確認 |

どの方式でも、**意味的に単一値であること**、**物理保存に競合が入らないこと**、**Read Cohortが必要な全版を取得したこと**、**Ruleの判断に利用してよいこと**は独立している。Queryで0/1件になってもRLSやpartial取得を通じて欠けた版がないとは言えず、当該集合の完全性を別に立証する。SQLのORDER BY/LIMIT 1によって業務上の競合を解消したことにはしない。

### 41.4 BRMS・REA・標準Graph・Studioへの引渡し

- **Rule/BRMS**：Uniqueな担当・承認者・部署を求めるRuleは、所属関係の単一版制約だけでは合格しない。Personへの正式Relation、必要Read集合、Rule版、単位・粒度、部分取得・permission-deniedと現在のHost Grantを別に判定し、0件・1件・複数・未取得／競合を区別する。User-facing説明で複数候補をソート先頭の一人へ黙って縮約しない。
- **標準Graph/ノード表示**：Membership occurrence、Assertion revision、Provider row、投影上のNode/Edge IDは別。表示で一つの部署へ集約されても、元Relation、複数経路、訂正前後とSourceを失わない。Treeへの投影で第二の親を消去しない。
- **REA/外部Source**：取得時点（observed-at）と業務側のknown-timeを同一視せず、外部Agentの同名・ID一致でPersonへLinkしない。外部候補は正式Relationの意味受理を経て初めて製品Sourceへ接続する。
- **Studio/SHO/AIとPlugin**：表・図・説明が同じvalidAt/knownAt/Source版を表していても、それだけで実行GrantやCommit/Effectの資格を作らない。Source pin、Provider/Rule版、配布と実Composition、対象Consumer・開示Sliceを固定し、変更時は既存Preview・再読込の手順を利用する。

この方式比較は§40のO-P1〜5に従属する。次の製品実装はOwnerが意味を選択した正式Persistenceで旧新二版を保存し、実Provider→Function Context→二Consumerへ同じWorld/Read Cohortから渡すこと。DB-nativeの実験がPASSしても、TEI専用Temporal Engine・独自Host・業務専用Authorization・第二Expected Storeを導入しない。#2586の通常CLI実Readと#2831のDesktopセルフビルドを独立P0のまま維持する。


<!-- org-two-writer-acceptance-20261115 -->
## 42. 同時更新で二時点制約が破られないことを、別接続の実PostgreSQLで確かめる（2026-11-15）

### 42.1 前回の検証で確定した範囲

[PR #5063](https://github.com/hat47x/tei-platform/pull/5063)はmainへ統合済み（squash `27a0baf89200485e1fdb50ebab4e2099b4453d69`）。固定HEADの[隔離PostgreSQL CI #43724543096](https://github.com/hat47x/tei-platform/actions/runs/43724543096)で、`TestOrgAxisAsOfExclusionConstraintCandidateOptIn` とその正負のサブテストが**明示PASS**した。Cache Full vs Incrementalも成功したが、全体Repository Healthは別領域の失敗を含むため成功していない。

この試験で確認したのは、同一DBトランザクション内で二時点の除外制約（Membership IDの等値条件、有効期間・認識期間の両方の重なり）が競合版の挿入を拒否し、正当な訂正、期間交替、別Membershipの共存を許すことである。SQLSTATE 23P01、失敗後のSAVEPOINT復旧、旧認識期間を先に閉じた場合の新版追加も確認した。

ただし**接続をまたぐ同時Writer、互いの未確定行への待機、片方のCommit後の競合判定**は、PR #5063の一接続・一トランザクション内試験の合格範囲外である。現行の正式`org_store.membership`への採用やHostのCommit／Receiptも引き続き未受理。

### 42.2 別接続での二Writer競合を、使い捨てDBだけで検収する

次の候補 `TestOrgAxisAsOfTwoWriterExclusionCandidateOptIn` は、CIで明示確認した `tei_org_axis_e2e` DBに限定する。二つの独立したSQL接続で同じ所属A2へvalid×knownの両期間が重なる版を書き込み、一方の行が未確定の間にもう一方がDB内のLock待機へ入ったことを`pg_stat_activity`で観測する。最初のWriterをCommitし、第二Writerが**除外制約のSQLSTATE 23P01で拒否**されることを独立Expectedとする。

| 一因子対照 | 期待する結果 | 合格とみなさないもの |
| --- | --- | --- |
| 同一A2、両時間区間が重複、別接続の二Writer | 第二WriterのLock待ちを実観測し、第一Commit後に除外制約名つき23P01。Commit済みA2は一行のみ | 単に二つのGo goroutineを開始しただけ、同じSQL文の別名、同一Tx内の二INSERT |
| 競合に負けたWriterのRollback | DBの当該所属に勝者一版だけ残り、失敗した版の行は存在しない | Hostの外部副作用取消、ACK喪失、再試行Receiptの同一性 |
| 正しい境界に接する認識期間 | 同じA2の新版を別Transactionで追加でき、二時点Queryで旧新を読み分けられる | 未確定のビジネス単一値性、歴史的に正しい訂正のOwner受理 |
| 別Membership A4 | 同じ二時点で共存できる | A4とA2のPerson同一性、業務兼務の意味受理 |

二接続のため試験用テーブルをセッション専用TEMP TABLEにはできない。専用Schemaの作成前に**既存Schemaがないことを検査**し、テスト終了時に削除する。PostgreSQLの`btree_gist`を使用するのは検証用の隔離DBだけであり、正式DBへのExtension導入・Migration・制約採否を意味しない。

隔離PGの専用CIには新テストを明示指定し、実行がSKIPになっていないこと、Go整形、固定Test名のPASS、テスト後の変更がないことを確認する。**実測更新**：[PR #5099](https://github.com/hat47x/tei-platform/pull/5099)はmain統合済み（squash commit `347d7d244d4f3c2d08f94d582d82f097e842c377`）。[隔離PostgreSQL run 43727567803](https://github.com/hat47x/tei-platform/actions/runs/43727567803) で `TestOrgAxisAsOfTwoWriterExclusionCandidateOptIn` と二つのサブテストが明示PASSした。第二WriterのLock待ち、第一Writer確定後の23P01拒否、勝者のみ残存、境界で接する訂正版・独立Membership共存は**隔離DBの候補方式でObserved**となった。製品Migration/正式Provider/他DBでの保証やOwner受理は未達のまま。

### 42.3 競合防止が成功した後も残る四つの意味境界

**業務上の同一性**：二つのWriterが同じ`membership_id`を使ったからといって、それが業務上同一Occurrenceかは別。再所属・兼務・異動・訂正、PersonとのLink、単一値性の適用範囲は#2386/#1126が判断する。時点付きFDの意味と、DBの除外制約は対応させて検収するが、一律に同一視しない。

**取得の閉包**：DBで競合が保存されない場合でも、Read Cohort、Alias/Replica、RLS、Providerのpartial、必要Field・Relation、非出力Filterを読み切ったとは言えない。二時点Queryの一行は承認RuleでのUnique候補の証拠ではない。

**現在の実行資格**：WriterのCommitを確認できても、業務Guard→Host Grant→外部Effect→Receiptまで成功したとは限らない。DB制約違反と一時的なDB技術障害、通信途絶・Commit ACK Unknownを区別し、既存のEffect Fenceと再試行契約を使う。

**各Consumerの説明と再確認**：Studio/SHO/Graph/AIが示すMembership occurrence・版・Source Revision・有効／認識時点・Rule版と、実ProviderのObservedを結び付ける。Graphで線を引くこと、Node名が一致すること、外部REA Agentが同名であることを、Source変更・Person Link・現在Grantの成立としない。

### 42.4 製品化の実装順

①隔離PGで二Writerの競合を実測する、②Ownerが同一点単一値性の対象を選ぶ、③正式`*.tei` Persistenceの版IDとProvider・Migrationに採用方式を反映する、④二版保存／訂正／同時Writerを正式Product経路で再実測する、⑤同一World/Read CohortからFunction Context→二Consumerの一致、必要Readの閉包とBRMS／Hostの別資格を検査する。

この順序は[ORG-W1〜5](../workstreams/PRODUCT_COMPLETION_PLAN.md)とO-P1〜5に接続する。実PostgreSQLの特定方式を全Providerの標準DDLとして固定せず、読みやすい宣言的DSLにDB固有のIndex/Extension構文を強制しない。標準Data・Relation・Queryで表した意味を起点に、必要な物理制約はProviderが実装する。新しいTemporal Core、別Host、組織専用ACL、Expected Storeは作らず、通常CLI実Read #2586とDesktopセルフビルド #2831の独立P0を維持する。


<!-- org-abstract-route-ids-20261116 -->
## 43. 生成コードの名前ではなく、業務上の経路と保持すべき状態を検査する（2026-11-16）

### 43.1 抽象経路をテスト単位として使う理由

組織C1では、所属履歴のQueryから人数や担当候補を得るまでに、標準Data・Relation・Query、Function Data Context、Rule、Pluginの型付き入出力、Studio表示、外部Host実行が段階的に関わる。テスト対象を**生成されたGoのメソッド名やSQLの別名**に固定すると、GeneratorやTargetが変わるだけでテストが壊れ、逆に必要なRelationや時間条件が落ちてもメソッドの呼出し自体は成功し得る。

そこで検査単位を、**意味上の出発点と到達点、通るべき型付きの辺、経路を通る前後で保持すべき条件**として記述する。これは標準Data/Function/Business/CaseとGraph/Node/Pluginで共有する受入観点であり、新しい業務実行Engineや固定ASTを増やす提案ではない。既存#1180/#2514/#4490のScenario/Expectedに経路条件を添える。

| 経路で照合する要素 | 組織C1の例 | 換用してはいけないもの |
| --- | --- | --- |
| Source上の意味ID・版 | `organization.membership`、Occurrence A2、Assertion revision、Source/World revision | Goメソッド名、UIラベル、RDBの物理行ID |
| 型付きRelationと入出力 | `organization.membership.unit` → `organization.org_unit`、関係キー、向き・多重性。Pluginのport接続は端点型と必要ならAdapterを検証 | 同じフィールド名・似た表示形状というだけの配線 |
| Query/Functionの選択 | `org_axes_view.as_of_membership`、Datasource `org_read`、`valid_at` / `known_at` / `allocation_min` と結果属性 | 対象を問わない任意のQuery、たまたま同じ3列を返すSQL |
| 読取と判断の状態 | 同じScope/Read Cohort、完全性、validAt/knownAt、Rule revision、partial/unknown、候補0/1/複数 | 一行取得・同じデータ画面・ソート先頭を唯一候補とすること |
| 編集・実行の境界 | 元Relation occurrence、Source span/selection epoch、現行Grant、Effect/Receipt | Graph上のEdge、AIの推定Link、古い承認候補、生成ファイルの一致 |

**重要な限界**：現行の `as_of_membership` は所属データの3属性を返すだけであり、OrgUnit行へのRelation traversal自体は実行していない。上の「所属→部門」は**現Sourceに宣言された型付き経路の前提**であって、Queryが自動JOINした証拠でも、Membership→Person、責任移管やGrantの証拠でもない。

### 43.2 最初のGo回帰はSource→型付きIR→Query投影だけを測る

`internal/operations/org_c1_abstract_route_contract_test.go` の `TestOrgC1AbstractUnitReadPathUsesStableSemanticIDs` は、実際の `reference/org-staged-axis` を通常のWorkspace Loaderで読み、次を照合する。

1. 宣言済みMembershipの型付き `unit` Relationが、OrgUnitへ正しい向き・多重性・Semantic Keyで向かうこと。
2. 実 `as_of_membership` QueryのID・Datasource、三つの**名前付き入力と型**、三つの**生列名→Semantic属性**の対応を照合すること。入力と結果の宣言順だけの変更は許容する。
3. Relationの表示向けSymbolだけを変更しても、意味IDで識別する経路の合否が変わらないこと。
4. TargetをPersonへ変更、Relation Keyを逆転・脱落、結合方式を変更、Query ID・Datasource・knownAtの型を変え、非出力依存のallocation_minと出力のallocationを脱落・誤対応させた場合に、経路検査が**失敗する**こと。
5. MembershipからPersonへの未受理Linkは引き続き存在しないこと。部門への正の経路から、人物同定や実行権限を導出しないこと。

これは**候補の局所的なIR契約テスト**。Compiler/Generatorの出力、Builderへの実入力バイト、DB実呼出し、Function Contextへの受信、Studio/SHO/Hostの実受領は測っていない。CIが未実行ならPASSを記載せず、Go単体のPASS後も製品の抽象経路全体を完了としない。

### 43.3 生成・解釈の双方に同じExpectedを使うための受入順

| Witness段階 | 実証したい性質 | 反例・停止条件 |
| --- | --- | --- |
| AR-1 Source/IR | 元のSemantic/Relation/Query ID・型・多重性・KeyとSource位置が一致する | ラベルの同名化、Relationの向き違い、未受理Person Link |
| AR-2 実現方式 | Generatorによるコード生成でも図表パラメータの汎用解釈でも、選択したFunction/Queryと入力・非出力依存の対応を追える | メソッド名だけ同じ、委譲Goが動いただけ、Generator版／入力を特定できない |
| AR-3 実Provider | 実SQL/実パラメータ/Result Mapping/必要RelationのRead Cohortと完全性がExpectedに一致する | Query別名で成功、Limit/partial/旧Replicaで0/1を誤確定 |
| AR-4 状態の保持 | A2のOccurrence・版、validAt/knownAt、Source/Rule revision、unknown/partialがFunction Contextと二Consumerで変質しない | View/Treeへの非単射投影、Target差で人物数・FTEや責任を暗黙変更 |
| AR-5 業務判断とEffect | Rule根拠、候補の多重性、現行Grant、Host Effect/Receiptを独立した観測として照合する | 単一候補=承認、過去の上長=現行Grant、Commit不明の無条件再実行 |

**検査項目は経路条件に結び付け、生成実装のメソッド名には依存させない**。実装で生成コードのどの箇所を観測するかは、現行Build/Artifact/Evidenceの逆参照・Source MapやOperatorの実選択情報を利用する。標準のMeaningとは別のTrace正本を作らず、実際の生成物と入力・生成器資格を検証してから結び付ける。

この型付き経路検査は、Graphの同名Node/多重Edge、Node-RED型のPlugin配線、BRMSのRule前提、REAからの観測候補、Studio/SHOの可視化にも適用可能である。ただし**推論上の類似性と業務OwnerのRelation採用は別**。同じTEI Worldでモデル・実Read・表示・Effectの各資格を独立に合格させ、#2586通常CLI実Readと#2831 Desktopセルフビルドを優先P0のまま保つ。

### 43.4 静的な経路、実行時に通った経路、途中状態の保持を別々に検収する

別レーンの[Markdown項目定義表から型付きRuleと生成Goを検証したPR #5077](https://github.com/hat47x/tei-platform/pull/5077)、[汎用評価と生成Goの同値性を検査したPR #5087](https://github.com/hat47x/tei-platform/pull/5087)はmain統合済み。これらから組織C1へ引き継ぐのは、生成メソッド名ではなく、**同じ意味定義と条件を、異なる実現方式に対する独立Expectedで検収する手法**である。各PRの局所試験を組織C1のProvider実行証拠に合算しない。

| 資格 | 保持する条件 | 今回の受入範囲 |
| --- | --- | --- |
| 静的な経路成立 | Source由来のSemantic ID、Relation Keyの方向・多重性、Query ID・Datasource、名前付きInputとResult Mapping | AR-1の局所Goテスト。実JOINを通ったとはいえない |
| 実際に通った経路 | 選択したGenerator/Interpreter・Build Artifact、Query実パラメータ・Provider実Call-site・Read Cohort | AR-2/3は未検証。同じAttemptでの実Source→実Provider経路を#2586等の既存仕組みで検収 |
| 途中状態の保持 | Membership occurrence、Assertion revision、validAt/knownAt、Source/Rule revision、partial/unknown、Scope | AR-4は未検証。Source/IR一致だけで途中状態が維持されたと判定しない |
| 実現方式の同値性 | 汎用関数評価と生成Goが、NULL・欠損・時点境界・件数・エラー分類で同じExpectedを満たす | PR #5087は手法の先例。組織C1で実Rowと二Consumerを改めて試験する |

既存Scenario/Test ID・Source位置・Canonical ID・入力版・選択実現方式・使用Artifact・Expected/Observedを受入票へ対応付ける。生成メソッド名は診断用の派生情報であり、テストのPrimary IDにはしない。ある条件で通るべき経路が**必要な状態を保ったまま**通ったことと、経路が静的に存在することは別の合格資格である。部分失敗・Reader未接続・A→B→Aを、局所成功だけで合格にしない。

型付きportを使うPlugin/Nodeにもこの検査を再利用できる。明示Adapterによる型変換、Graphでの関係宣言、Studioでの表示、実行時のData Flowは、それぞれ別の証拠として扱う。

<!-- org-ar1-realpg-cohort-20261116 -->
### 43.5 型付きの宣言と実Provider読取を、同じ試行で照合する（2026-11-16）

§43.2のAR-1は通常のWorkspace Loaderを通した静的契約である。ここからAR-3へ進む際は、**別々の成功ログを合算しない**。実PostgreSQL試験 `TestOrgAxisAsOfActualPostgresOptIn` が使う同じ `loaded.World` と `q` に対し、実際のSQL実行に先立って `orgC1StableUnitReadPath` を適用し、同じQueryの結果を既存の手書きExpectedと比較する。静的宣言側と実Queryが一致していない場合はProviderへ進めない。追加のテスト用Readerや組織専用Operatorは作らない。

| 検査する境界 | 今回測れること | 引き続き測れないこと |
| --- | --- | --- |
| 正本Source→IR | Membership→OrgUnitのRelation ID、Source/Target Key方向、単数性、Queryの名前付き入力・型・結果のSemantic属性対応 | Personへの正式Relation、業務Ownerの意味受理 |
| IR→実PostgreSQL | 上記の合格を条件に、**同じ実DB接続・Query ID・Datasource**を使ってvalidAt/knownAt/allocationMinをBinderへ渡し、時点境界・件数を照合 | OrgUnitへの自動JOIN、同じA2旧新二版の正式Persistence保存、異なるConsumerでの再読込 |
| Provider→Consumer | 実ProviderのResult Mappingを用いたReadが既存のテストExpectedと一致する | Function Contextへの実受領、Studio/CLI二Consumerへの同じCohort転送、現在Host Grant |

このテストは既存`TEI_ORG_AXIS_PG_DSN`と`tei_org_axis_e2e`隔離DBに限定し、CIは対象テストの明示PASSと非SKIPを別々に確認する。**Source→IRの経路をチェックしてProviderを呼び出した**ことと、**そのRelationを実際に辿った**ことは区別する。現行QueryはMembership行だけを読み、部門の実JOINを実行していない。別MembershipをPersonの兼務として数えない。

次に生成系と解釈系で同値比較するときは、同じSource/Rule/Generator版・Provider Alias・Read Cohort・Input/Resultの型を渡し、Goコード生成の出力と汎用Evaluatorの観測を別Attemptで記録した上で、既存Expectedとの同値性を照合する。Plugin/NodeのPort→Adapter→Provider→Consumerも**選択・含有・呼出し・受信**の4段階に分ける。CLI/MCP/Desktopの各入口にMeaningの正本を複製せず、実行HostのGrant/Effectはさらに別受入とする。

**停止条件**：当該PRの実PostgreSQL CIが未PASSなら本節の経路接続は未実証。AR-2の生成Artifact/BuilderとAR-4の途中状態・二Consumer受領は今回の対象外。#2586の通常CLI実Reader・#2831のStudio Desktopセルフビルドを独立P0として維持する。

<!-- org-ar1-realpg-observed-20261116 -->
**実測結果（2026-11-16）**：[PR #5155](https://github.com/hat47x/tei-platform/pull/5155)をmainへ統合した（squash commit `0f5b239033c038c7906e9a1fefda6e795bd559df`）。[実PostgreSQL CI run 43859032163](https://github.com/hat47x/tei-platform/actions/runs/43859032163)は**completed/success**で、`TestOrgC1AbstractUnitReadPathUsesStableSemanticIDs` と、同一Workspace内の型付きSource/Query契約を実行直前に照合する `TestOrgAxisAsOfActualPostgresOptIn` の明示PASSを確認した。専用CIのGo整形・必須PASS・非SKIP検査も通過。旧PR #5115の整形失敗はこの固定runで解消された。

**受入済みの上限**は「実Workspaceの型付きRelationと選択Queryの名前付き入出力が一致し、その**同じQuery**が隔離PostgreSQLから既存Expectedどおりに行を返す」まで。Relation traversalによるOrgUnit JOIN、Person識別、同一A2の正式二版保存、生成Go/汎用Interpreterの実行同値、Function Context→二Consumer、業務Rule・現在Grant・Host Effectは未検証。全体Self-buildの別CIには `cmd/tei/cli_self_build_*_test.go` の整形確認ステップの失敗が残り、組織PGの局所合格を全体製品合格へ昇格させない。

<!-- org-two-world-person-sufficiency-20261116 -->
## 44. 同じ実Query結果から人物数を確定できないことを、二世界の反例で検査する（2026-11-16）

### 44.1 今回反証する誤った推論

§43.5で、`org-staged-axis`のSource→型付きIR→同一Attemptの実PostgreSQL Readを限定実証した。ここで、**Queryが正しく実行されたこと**と、**その結果が人物数・唯一承認者を識別するのに十分であること**は別問題になる。現行`as_of_membership`の公開Resultは`membership_id`、`org_unit_id`、`allocation`の3属性であり、Personの識別子と正式Relationは含まれない。

他レーン#2514のObservational Sufficiency（同じ観測から異なる正解を許すなら、その観測だけでClaimを確定できない）を用いる。`TestOrgAxisAsOfActualPostgresOptIn`に追加した反例は、隔離DBで実Queryの**同じ4所属の行全体**を比較し、そのQueryに含まれない人物対応だけが異なる二つの候補世界を作る。

| 入力・観測 | 仮想世界A | 仮想世界B |
| --- | --- | --- |
| 実Queryの評価点 | validAt=2027-06-15、knownAt=2027-07-03、allocationMin=0.40 | 同左 |
| 実際に返る所属 | A1、A3、A4、A7（Membership/OrgUnit/Allocationの完全なQuery投影が一致） | 同左 |
| **仮想的な**Membership→Personの対応 | A1=P1、A3=P2、A4=P3、A7=P4 | A1=P1、A3=P2、A4=P2、A7=P3 |
| 仮想対応表に対する`COUNT(DISTINCT person_id)` | **4** | **3** |
| 現行Queryだけから許される結論 | 所属の観測は成立。人物数は**未確定** | 同左 |

この表の対応は**実験用の別候補世界**であり、`org-synthetic-r7`のPersonリンク、業務上の実際の従業員、正式な関係Sourceではない。とくにr7のA2旧新のknown境界（2027-07-02）と実PG候補の境界（2027-07-03）を混合しない。外部Personの対応を勝手に推定したり、兼務を一律禁止する意図もない。

### 44.2 実テストの範囲と続く受入

同一の隔離`tei_org_axis_e2e`上で、固定の実Membership Queryを再実行し、二つの候補世界で**全Result Rowが一致すること**を確認する。人物対応の差はセッション限定の`pg_temp`表に保持し、実PostgreSQLの`COUNT(DISTINCT person_id)`で3/4人の違いを確認する。候補表は試験終了時に削除し、正式SchemaやSemantic DSLを変更しない。**実測更新**：[PR #5184](https://github.com/hat47x/tei-platform/pull/5184)はmain統合済みだが、その固定HEADの[CI #43871100089](https://github.com/hat47x/tei-platform/actions/runs/43871100089)はGo整形検査で停止し、反例のGo試験を実行していない。修正[PR #5210](https://github.com/hat47x/tei-platform/pull/5210)はmain統合済み（commit `10a6c107`）。その固定HEADの[隔離PostgreSQL CI #43900533159](https://github.com/hat47x/tei-platform/actions/runs/43900533159)はcompleted/successで、二世界の各サブテスト、Go整形、必須PASS・非SKIP検査が成功した。**同じQueryの全投影と同じ所属集合が一致する一方、仮想Personのdistinctは4人と3人に分かれることをObservedとして受理**する。

ここで区別する資格は、(a)実Readの構文・結果適合、(b)独立した人物Relationの存在とOwner受理、(c)必要な人物情報の完全取得、(d)distinct Personの計算と用途別開示。aが成立してもb〜dを推論しない。`COUNT(Membership)`、`COUNT(DISTINCT Person)`、配賦FTE、役職数、Case責任者・承認候補はそれぞれ別Claimであり、粒度・時点・Scope・必要Readの閉包が異なる。

次の製品縦断では、#2386/#1126で受理したPerson Relationを正式Persistence/QueryとFunction Contextへ接続し、人物数が実Readで決まる場合だけその資格を上げる。一方、Person Link未確定・RLS/partial・異なるRead Cohort・失われたGraph Edgeがあれば人数・唯一性を**unknown**に保つ。#2586は同じAttemptの実Provider→一Consumer、#2516は用途別Disclosure、#2497は情報損失、#4490は業務Rule、#2831はStudioセルフビルドをそれぞれ別Ownerの受入として扱う。

この原理はPluginの複合型port、Adapter変換、Graph/Treeの多重Edge、REA/SHO/AIの候補関係にも適用する。見た目やRow数の一致、型の一致だけで失われたRelationや人物同一性を再構成せず、**Shape・Law・Binding・Read Coverage**をそれぞれ確認する。新しいObservability EngineやOrg固有ACL・Expected Storeは導入しない。

<!-- org-claim-observation-sufficiency-20261117 -->
### 44.3 観測結果から何を主張できるかを、Claimごとに判断する

二世界の実PG反例は**人物数を計算できない仕組みの証明**ではなく、**現在のQueryの3列だけでは人物数を一意に決められないという反証**である。今後Personを含む正式Relationや別Providerの結果が増えれば、その新しい入力の下で改めて判断する。Queryが同じ結果を返す二世界があり、目的のClaimだけが異なるとき、そのClaimを確定するには観測にない情報が必要になる。

| Claim | 現行実Readで言えること | 次に必要な証拠 |
| --- | --- | --- |
| 所属行の観測 | 指定されたvalidAt/knownAt・allocationMinで、取得したMembershipのID/部門/配賦はExpectedに合致 | 全母集団・別Tenant/Replicaまで取得できたとは主張しない。必要ならSource版、Read Scope、完全性を別に検査 |
| 重複しない人物数 | 4件の所属行から3人または4人が成立し得る。**未確定** | Owner受理済みのMembership occurrence→Person関係、時点、必要なIdentity集合の閉包、用途別開示 |
| 配賦FTE・部署別集計 | Queryは配賦列を返すが、人物の重複除去や単位・集計粒度・完全性を保証しない | Claimが要求する配賦定義・時点・同一Occurrenceの版・全件性、SUM/再集計の独立Expected |
| 責任者・承認候補 | 所属数・人物数・RoleAssignmentやCase責任を同一視できない | Rule/Policy版、Person/Role/Responsibilityと委任の必要Read、候補0/1/複数/unknown、現在Grantはさらに別 |
| Graph/Tree/Pluginの表示と出力 | 3列の型・形が保たれても、Person同一性や隠れたEdgeが自動的に復元されるわけではない | 元Relation occurrence、Portの型と意味Law、明示Adapter、Loss-aware投影、Consumerの実受領とScope |

**判断の単位**は、Source/World版、受理済みRelationとIdentity、Query/実Provider、条件・時点・粒度、Read Cohort/Completeness、Claimの必要情報、ConsumerへのDisclosureを対応付けた既存Scenario/Expectedである。生成されたコード名、SQLの列数や成功応答、UIの一致だけで「確定」を付与しない。情報不足・部分取得・未観測・閲覧不可は用途に応じて既存の`unknown`/`unestablished`等へ接続し、新しい汎用Decision Engineや一律の組織ACLは追加しない。

次の縦断テストは、#2586で通常CLIのFunction選択→実Query/Provider→**一Consumerの実受領**を同じAttemptで証明し、#2506/#2516でRead Cohortと開示を保ったかを確認する。その後、Ownerが受理したPerson Linkの取得がそろったときだけ人物Claimを確定させる。二Consumer同版・業務Rule・Host Grant/Effect、Desktop自走 #2831は引き続きそれぞれ別の検収とする。

<!-- org-quantifier-coverage-20261117 -->
### 44.4 部分取得でも確定できる主張と、閉じた対象集合を要する主張を分ける

§44.1〜44.3の二世界反例を受け、**取得が完全かどうかだけを一律に合否としない**。既存[#2514](https://github.com/hat47x/tei-platform/issues/2514)のClaim相対の片側結論と標準Data/Query・Function Data Context・Rule/Validationの必要Readを組み合わせ、判断に必要な情報を明示する。組織専用Evaluatorや第二Conformance正本は導入しない。

#### 対象集合と量化

次の表は、**同一validAt/knownAt・同一Scope・同一Query条件で、観測したMembership occurrenceのIDが重複なく確定している**場合に限る。取得集合Rが対象母集団Lの部分集合であると確認でき、「complete」はLの取得範囲が閉じていることを指す。SQL成功や4行取得だけでは全件性は成立しない。

| Claim（Membership occurrenceの件数） | R=0・partial | R=1・partial | Rが2件以上・partial | completeな場合 |
| --- | --- | --- | --- | --- |
| 1件以上存在する | unknown | **真**（証人あり） | **真** | Lの件数に従い確定 |
| 高々1件である | unknown | unknown | **偽**（異なる2 IDが反例） | Lの件数に従い確定 |
| ちょうど1件である | unknown | unknown | **偽** | Lの件数に従い確定 |
| 0件である | unknown | **偽** | **偽** | Lが空なら真、それ以外は偽 |

- RがLの一部と確認できない場合（権限による欠落、途中失敗、対象条件のずれ等）は、上表の片側結論も転用しない。部分取得0件を不存在、1件を唯一性とみなさない。
- as_of_membershipのallocationMinは母集団を絞る条件であり、条件内の証人を全社員・全所属・他Tenantへ広げない。SQL bag重複、履歴の旧新版、異なるIdentityを先に区別する。
- 表の一意性はMembership occurrence IDのもの。Person数の一意性ではない。§44.1の同じ4所属で3人/4人となる反例は変わらず、distinct Personには受理済みMembership→Person Relation・時点・Scope・取得閉包が必要。
- 「有効な承認候補が1人いる」にはRoleAssignment・Responsibility・Case・Rule版とその必要Readが要る。自己承認・失効・除外などの**否定条件**が未取得なら、候補を1件見つけただけでは真とはならない。候補の確定からHostのPrincipal/現在GrantやEffectを導出しない。

#### 既存Ownerへの引渡し

| 段階 | 既存資産による検査 | 誤った合格 |
| --- | --- | --- |
| Q1 母集団 | #2586/#2506でQuery ID、条件、時点、Scope/Cohort、Result Mapping、取得状態を同一Attemptに結合 | 行数一致＝全件 |
| Q2 片側結論 | #2514の独立Expectedへ上表の0/1/2件とcomplete/partialを対に渡す | 取得途中で不存在・唯一性を宣言 |
| Q3 意味粒度 | #2386/#1126が受理するPerson Linkと版を用い、Membership件数・distinct Person・配賦FTEを別Claimにする | 仮想Person対応やJOIN fanoutを正式集計に使用 |
| Q4 業務・表示 | #4490の候補0/1/複数/unknown、#2497/#2516の投影損失・開示を照合 | 表示の一致＝Person/Grantの復元 |

同じRaw Rowでも、**対象範囲・量化・否定条件・粒度・時点・必要Relation**が異なれば結論は変わる。既存Scenario/Expected、Function Context、Claim相対の説明・Evidenceで記録し、新しい常設証明Schemaは作らない。

**次の製品Exit**：通常CLIで選択したFunction→実Query/Provider→一Consumerを同一Attemptで実行し、「何を確定し何をunknownとしたか」を手書きExpectedと照合する。次いで正式Person Linkと十分なReadを追加した際の結論変化を独立に検査する。二Consumer、業務Rule、現在Grant/Effect、Desktop Stage2は別受入とし、#2586/#2831のP0へ新しいHard Gateを加えない。**本節は設計・未実施、Owner意味受理はNOT ACCEPTED。**

# TEI自身を題材とするIssue→設計文書ドッグフーディング（P0縦切り）

- 状態：**探索・受入条件候補**。本書の作成自体はTEI CLI/MCP実行、全設計情報の取得、意味受理、自己構築成立を意味しない。
- 作成日：2026-11-07（JST）
- Issue要件：[#3262](https://github.com/hat47x/tei-platform/issues/3262)（2026-11-07 08:28:31 UTC観測）、[#2605](https://github.com/hat47x/tei-platform/issues/2605)、[#1119](https://github.com/hat47x/tei-platform/issues/1119)、[#2831](https://github.com/hat47x/tei-platform/issues/2831)。
- 比較したmain：`96d276b74d338f47b2027d66a6dc7eedb24faa45`。比較した具体的Sourceは `cmd/tei/cli_contract.go`（blob `f1c167c56005da7f204f310078d3f2c3853d6848`）、`skills/yi-tei-modeling/SKILL.md`（blob `a49c111ff318fc83987de5f95e07d02dd86ff10d`）、`docs/status.md`（blob `ab349b8ea778adb550be4600c17c99de21821fc4`）。
- 関連する既存計画：[#3223](https://github.com/hat47x/tei-platform/pull/3223)はテスト生成前のDesign Contextを担当するDraft。本文の§14を置き換えない。本書は**TEI自身のIssueから設計票を作る一件**と工程上のBlockerを扱う。

## 節の索引

各節はこの文書の一番上の見出しです。欄外の節は追補として同じ文書に続きます。

- [1. このドッグフーディングで実際に解く課題](#1-このドッグフーディングで実際に解く課題)
- [2. ユーザー要求→設計義務→既存Owner](#2-ユーザー要求設計義務既存owner)
- [3. 実行できる範囲の最小手順](#3-実行できる範囲の最小手順)
- [4. 発見された初期阻害点と直近の対処](#4-発見された初期阻害点と直近の対処)
- [5. 独立Expectedと圧力ケース（同じ実CLIの結果から自明に作らない）](#5-独立expectedと圧力ケース同じ実cliの結果から自明に作らない)
- [6. クリティカルパスと一回ごとの受入](#6-クリティカルパスと一回ごとの受入)
- [7. 計測と撤回条件](#7-計測と撤回条件)
- [8. 初回の事実資格](#8-初回の事実資格)
- [9. 段階的な実証記録（時点ごとに上書きしない）](#9-段階的な実証記録時点ごとに上書きしない)
- [10. テスト能力そのもののドッグフーディング（#2514 / #1180 / #3223）](#10-テスト能力そのもののドッグフーディング2514--1180--3223)
- [11. テスト能力の初回実行記録（2026-11-07、Run単位で区別）](#11-テスト能力の初回実行記録2026-11-07run単位で区別)
- [12. テストが存在しても起動されない問題（CI Trigger Closure）](#12-テストが存在しても起動されない問題ci-trigger-closure)
- [13. 横断設計の成熟判断とテスト生成前の資格ゲート（2026-11-07）](#13-横断設計の成熟判断とテスト生成前の資格ゲート2026-11-07)
- [14. 横断設計取込：Raw Itemから意味候補・実Consumerまで（2026-11-08）](#14-横断設計取込raw-itemから意味候補実consumerまで2026-11-08)
- [14. 現行mainの設計取込・実Consumer接続に必要な最小資格（2026-11-08）](#14-現行mainの設計取込実consumer接続に必要な最小資格2026-11-08)
- [13. T1に進むための最小実証：未カバー設計義務から新しいScenario負例を作る（2026-11-07）](#13-t1に進むための最小実証未カバー設計義務から新しいscenario負例を作る2026-11-07)
- [15. TEI MVP dogfoodingの実行順と製品資格（2026-11-13 横断統合）](#15-tei-mvp-dogfoodingの実行順と製品資格2026-11-13-横断統合)

## 1. このドッグフーディングで実際に解く課題

**要求入力**：「Issue #3262 の『対象Scopeに必要な設計情報を確実に読めること』を、最短の一Subjectで示し、足りない機能・証拠を設計文書と既存Issueへ戻す」。

**固定実例**：公開合成Reference `reference/workspace` と、`semantic-data:sales.order`。最初はTEI自身のCLIとProduct Skillの動作確認に限定し、対象Domain全件やIssue全件・実顧客データは使わない。Function/Business/Rule/Procedureの存在・不存在や意味受理は、Data Subjectが一件読めたことから推定しない。

**期待する成果物**：要求と根拠が紐付く設計票（本書）、一度ビルドした実TEI CLIからの読み取り結果と閉包診断（CIのStep Summary）、未充足条件を担当Issueへ戻す差分、およびG1/G2/G4へ至る到達基準。JSONをMarkdownへ整形しただけで設計完成としない。

## 2. ユーザー要求→設計義務→既存Owner

| 義務 | 必ず区別するもの | 今回の結果・担当 |
| --- | --- | --- |
| ID-01 要求の同定 | Issue URL/観測時刻/要求Scopeと、モデル内Subject ID | 本書に固定。現在のIssue全件を取り込んだとは主張しない。#3262 |
| ID-02 Sourceの到達 | 宣言されたroot、管理Inventory、実Loader Read、Parser/Role/Accepted Meaning | 現行`workspace-files`の`readByLoader`と`validate`診断は利用可能。Parser完了・Required全件は別。#2822/#2823/#2620 |
| ID-03 同一版参照 | CLI実行物のbyte/checkout、Workspace、World/SourceIndex fingerprint、Tool受領 | 単一実行物で限定比較。fingerprint一致だけでWorkspace全Byteの同時Snapshotは言えない。#2354/#2605 |
| ID-04 三視点と依存閉包 | Data/Function/Business、manual、Rule、隠れたPredicate、Relation、Requirement | 初回Dataのみ実取得し、それ以外は`unknown/not-queried`。依存先推測は禁止。#3262/#1125/#1132/#2582 |
| ID-05 開示・配送 | local read-only、外部Harness送出許可、全Reply、page end | CLI smokeは外部受信資格でない。8,192 byte途中切断・56/55が既知の負例。#2509/#2516 |
| ID-06 設計文書の採否 | Source-backed事実、生成AIの推論、未決、Ownerの意味受理 | 文章化は候補、正式意味受理は別。#1803/#1124/#2514 |
| ID-07 再入力と差分 | 旧結果、新Source、変更影響、再資格化 | fixed refからの再収集・差分が必要。#1119/#2600 |
| ID-08 セルフビルド接続 | 実行Graph、実消費byte、生成Artifact、再入可能な実TEI Process | 文書生成とGo buildは全体Self-Buildではない。#2831 |

## 3. 実行できる範囲の最小手順

既存の `tei.cli.discovery/v0` は `selected-read-only-commands` のみ。外部に使えるTool/認可全体を示さない。`version -json` は通常の `ok/result` EnvelopeではなくIdentity形、`world` はraw、`source-index` はmode依存である。全結果を無条件で同一JSON schemaと仮定しない。

このPRの `.github/workflows/tei-issue-design-dogfood.yml` で、一つのcheckoutからTEIを一度ビルドして次を実行する（新しいTEIコマンドは追加しない）。

1. `tei commands` と `tei version -json` で公開範囲・実Binaryを確認する。
2. `tei workspace-files -workspace reference/workspace` でInventory/Loader読取区別を残す。
3. `tei model catalog` から `semantic-data:sales.order` の曖昧でない存在を検査する。
4. `tei inspect` と `tei source-index` を同じSubjectに実行してSourceと意味要素を**別の観測**として保持する。
5. `tei trace` の公開合成Relationと `tei requirements` を補助観測し、`tei validate -json` のWarning/diagnosticsも出す。
6. 既存 `skills/yi-tei-modeling/verify_skill.py` と14件の合成静的試験も同じcheckoutで実行する。**Product Skillの文書整合検証であり、AI HarnessがSkillを実Loadしたことではない。** 必須なfingerprint位置と型を照合し、欠落/不一致なら失敗。取得していないFunction/Business/Requirement coverageを`complete`にしない。
7. CI Step Summaryへ「要求→実観測→未解決→追加Issue」を機械作成する。外部AI Harnessや実MCPを呼んだと主張しない。

これは**P-1aの限定実装**であり、P-1bの製品共通Design Context Queryそのものではない。Pythonで補助的に行う比較は既存CLIの内部Resolverを再実装せず、試験用の消費者検査のみとする。

## 4. 発見された初期阻害点と直近の対処

| 阻害点 | 診断・反例 | 最短の対処 | Exit |
| --- | --- | --- | --- |
| B1 宣言件数を完全性と誤認 | empty Workspaceでも`validate.ok=true`、builtin Catalogのみ、managedかつ未Load | `workspace-files.readByLoader`と宣言数・必要なSubjectを照合。未解析はunknown | Required集合に対する欠落が診断に残る。#3262/#2822/#2823 |
| B2 Command別JSON形の差 | version identity、mode、raw world | Discoveryの`jsonContract/successShape/modes`に従う。共通Responseを捏造しない | 誤Envelope・schema変更を検出。#2354 |
| B3 Tool受領欠落 | 切断・Reply欠落・stderr混入 | CIでは実Byte/Exit/JSONを別保存。Harnessでは分割・terminal markerを後続実証 | 欠落時`delivery-complete=false`。#2509/#2605/#3262 |
| B4 Issue→正本の飛躍 | AI生成文の「受理済み」偽装 | Source-backed/推論/未取得/Owner判断の独立列を保持 | 採否をAIが偽装しない。#2514/#1124 |
| B5 自己記述から自己構築への飛躍 | Go build/Plugin SB-3のみでG4合格と誤る | #2831のL1/L2/L3、SB-A/B/Cに成果物を渡す | stage1実TEI Processがstage2を駆動する独立証拠。#2831 |
| B6 Skillは設計情報を閉包しない | 現行`yi-tei-modeling`はcatalog/inspect/trace/validate中心 | この実験を既存Skillへ参照追加するのは#2605で行う。新Core Readerを追加しない | 同一TaskのH2/H3比較で未カバー/誤答と呼出負荷を測定 |
| B7 Skill検査がcheckoutを汚す可能性 | #42357274048はSkill静的14/14合格後、clean working tree検査で停止 | `PYTHONDONTWRITEBYTECODE=1`を適用。検査前後の状態と実行物を区別 | #42357337108で再試験成功。OS副作用全体の不存在は未確認 |

## 5. 独立Expectedと圧力ケース（同じ実CLIの結果から自明に作らない）

| Case | 操作 | 判定 |
| --- | --- | --- |
| DF-01 正常 | 固定Public Workspaceで`sales.order`をcatalog→inspect | Subject ID一致、非曖昧、World/SourceIndex照合。これだけで三視点完成とはしない |
| DF-02 必須対象欠落 | 独立Requiredに記したSubjectをCatalog投影から消す（合成Mutation） | 欠落を`incomplete`。空の意味モデルとして成功扱いしない |
| DF-03 版不一致 | inspectのSourceIndex fingerprintだけを別値にする（合成Mutation） | 異版接合拒否。古い説明を継承しない |
| DF-04 非照会領域 | Business/Functionを取得しない | `not-queried/unknown`。未存在と確定しない |
| DF-05 受領切断 | JSON受領を8,192 byteで切断 | JSON parse/terminal失敗をdelivery不適格へ分離。実Harness試験は#2509 |
| DF-06 欠落意味 | NOT EXISTS・手作業・Ruleが出力列に現れない | 欠けた意味/非出力依存を`none`へ正規化しない。#2582/#3262 |
| DF-07 二重の権限 | read-only Commandが実行可能、現開示Grantは未確認 | Tool成功から外部開示の正当性を推定しない |
| DF-08 自己構築 | stage1/stage2のdigestが一致、Stage1実TEI再入場未確認 | L2/L3を混同しない。#2831 |
| DF-09 必須Source未読込 | Required Source `semantic/sales/order.tei`をInventoryに残し、`readByLoader`だけfalseへ変える合成Mutation | Loader消費が失われた事実を`not-loaded`と検出。Parser受理や全閉包には拡大しない。#3262/#2823 |

DF-02/03/09はこのPRのCIで**JSON投影に対する合成Mutation**として実装する。DF-04は明示的にunknownで出力。その他は要求として記録し、実行したか否かを分ける。

## 6. クリティカルパスと一回ごとの受入

| 順 | 実行面 | 通過条件 | 次の担当 |
| --- | --- | --- | --- |
| D0 | Issue要求を仕様義務へ翻訳 | 各義務にSource、既存Owner、独立ExpectedとUnknownがある | #3262 |
| D1 | 実TEI read-only CLI | 1 binary、限定Subject、9結果、独立SourceのLoader確認、世界/入力元指紋の比較、意図的破壊3件検出 | #3262/#2605 |
| D2 | Product Skillが同じ調査を指示 | CLI実出力と同じ報告、欠けた情報・Scopeを隠さずH2/H3で測定 | #2605/#2509、TAI #168 |
| D3 | Issue→採否待ち設計文書 | Data/Function/Business・Requirementsの出典と未取得を表示、意味候補を正本にしない | #1803/#1124 |
| D4 | 一件のSource変更→再検査 | Preview/Acceptance/再解析/影響/Driver/独立Observationが同版で接続 | #1119 G1/G2、#1124、#1180 |
| D5（並行） | TEI全体Build Graph | Graph→実消費→TEI Binary Artifact（L1/L2）→Stage1実TEIの再入場（L3） | #2831 G4 |

**D5はD1〜D4のハード前提ではない**。D1で得た実Binary/Source Fingerprint・使用ツール版は、#2831でBuild Artifactと設計根拠を結合するための入力にできるが、G4の結果へ自動昇格はしない。TEIのGo単一バイナリ配布を基本とし、Go toolchain自体のself-hostingや専用TEI Hostを必要条件にしない。

## 7. 計測と撤回条件

- 実CLI呼出回数、失敗/Warning、未取得義務件数、CLI応答byte、生成する設計票のSource対応率・誤ったcomplete宣言数を記録する。
- H2/H3では実Tool呼出・Skill読込・Token/時間・独立Expected一致を別計測（既存TAI #168/#2018の分母を使う）。AIが答えを書いただけではTool実行済みとしない。
- 初回は**TEI実CLIだけを使用**。整形投影が既存Reader出力だけで成り立てば新Product Queryは後続圧力まで見送る。不足が具体的に観測された範囲だけ、#3262で共通Reader投影を増やす。
- 独立Requiredを満たせない場合、空結果を成功にしない。誤った外部開示・別版混合・Issue意味受理の捏造を検出したら、その成果物の適格性を撤回する。
- 完了区分は**実装・合成試験・実CLI CI・実Harness・Owner受理・製品G1/G2/G4**を別々に記録する。

## 8. 初回の事実資格

2026-11-07の設計前調査では、GitHub接続を使って上記IssueとCLI契約・Skill・既存CIを読み、設計のFit/Gapを作成した。**この時点でGitHub文書に対するread-only調査は実施済み**だが、接続はTEI CLI/MCPの実行口ではないため、本書の起票時点では新しい実TEI CLI・MCP/Harness・Self-Build/Host/Provider試験を実行したとは主張しない。CIを実行した場合は、対象Run・exact commit・結果を本書の歴史的な本文へ上書きせず、PR/Issueへ追加記録する。

## 9. 段階的な実証記録（時点ごとに上書きしない）

- **初回の限定実CLI結果**：Draft [PR #3264](https://github.com/hat47x/tei-platform/pull/3264) head `4677b56d1093eccbaac53873c59ed55ee575b156`、[実CI #42356836861](https://github.com/hat47x/tei-platform/actions/runs/42356836861) Job `128356649098` が `completed/success`。実checkoutはPR仮統合 `2d7b6d642e11a7a0b8575cfebc1fb1b62bafbb1b`、Go `1.26.10`、実TEI Binary SHA256 `c9f745982a616fac0e7c0a996b24192b70b04a4070615477fc9a176a7dcd9071`。9種類のread-only JSON、DF-02/DF-03合成負例がPASS、Validate診断3件、Claim=partial。**当該RunにSkill静的検査とDF-09は含まない**。
- **第二段階（実CI成功）**：既存Product Skill静的チェッカーと14件の合成テスト、独立Required Source `semantic/sales/order.tei` のInventory/実Loader読取、DF-09未読込Mutationを追加。[修正後実CI #42357337108](https://github.com/hat47x/tei-platform/actions/runs/42357337108)／Job `128358194403` は **completed/success**。対応PR Head `470cc8c167fc3beca3bf90af528e8eac323ce9d3`、実checkout（PR仮統合）`64b1f98c9b43959b2e040085a4de2c128cf84006`、実CLI Binary SHA256 `7c881ddd9dbe454d345f3c2bcc4f123e3b97a5a9a45fd5f39b1927eef4485860`。14/14静的負例PASS、9件の実CLI応答、DF-02/03/09すべて検出。固定Sourceの `readByLoader:true` を確認したが、Parser/Owner Meaningや全Requiredは未証明。
- **途中失敗の負例**：[CI #42357274048](https://github.com/hat47x/tei-platform/actions/runs/42357274048)ではSkill静的検査・14テストはPASSしたが、その後の実CLI工程でexit 1。ログ上は `git status` の清潔性確認後、Go buildに達する前に停止。Python testが作る`__pycache__`による作業ツリー汚染を有力原因とみて `PYTHONDONTWRITEBYTECODE=1` を追加し、再試験が成功した。失敗時の`git status`実行出力は未保存のため汚染ファイルの実名までは断定しない。AI Harness/Skillの読取り宣言でも検査補助過程の副作用を独立に点検する必要がある。
- **未実行**：実HarnessのSkill Loader、外部MCP、実OS/Disclosure、全SourceのParsed/Meaning/Rule依存閉包、Stage1実TEI Process再入場はこのCIの受入外。


## 10. テスト能力そのもののドッグフーディング（#2514 / #1180 / #3223）

**動作するテストが存在するだけでは、必要な不具合を発見できるとは限らない。** Issue→Design Context→Scenario/Case候補→実行→独立Expected→Mutant判別→未カバー逆引きまでを独立したProduct能力として検証する。今回は既存のScenario CLIと公開合成Sourceだけを用い、新Test Runner/Scenario SSOT/Oracle Engine/Hostは増設しない。

### 10.1 テスト能力を検証する四つの別の主張

| 能力 | この実験の最小確認 | 合格と取り違えないこと |
| --- | --- | --- |
| 発見・Coverage要求 | Issue #3262 / #1180 / #2514から既知の6 Scenario stepと追加負例を独立義務として固定 | 6 stepの実行をTEI全機能/全要求/非機能の100% Coverageとしない |
| 生成・実行 | Scenario SSOTから生成したCLI argvと各Source/World/Lock/Fixture pinを実ビルド済み`tei`別プロセスから実行 | 単なる`scenario verify`、in-process Go test、synthetic実行を実DB/Web/Host副作用としない |
| 判別力 | 正常／業務拒否と、故意の誤データ・誤Expected・古いpin・改変Planを別の検証基準で識別 | exit非0の件数だけではバグを検出した証拠でない。理由/対象Rule/期待差を照合する |
| 範囲・費用・再資格化 | C0相当のGo statement coverageの局所値、C1未計測、要件/NFR未検証、binary+source hash、失敗理由を記録 | C0をC1と呼ばない。未知の要件分母、未取得Rule、実Provider/開示資格を0件として処理しない |

### 10.2 独立Expectedと既知Mutantの最小試験

`reference/driver-scenarios/order-entry-pattern-smoke.json`はScenario正本の**公開Reference**であり、検証の唯一の正答供給元にはしない。独立Expectedとして、数量>0、行番号>0、同一Relation内の行番号一意を、固定既知ケースに対して別の簡易Property判定と具体的なExpectedにする。これらは製品の業務意味Owner受理ではなく、限定的な合成独立検証基準。

| ID | 意図的な差分 | 必須の判別 |
| --- | --- | --- |
| TA-01 | 有効Fixture（数量2.5、行番号1、Key 1/2） | **実CLI**の版固定`validate-positive`で3 Rule satisfied |
| TA-02 | 数量0、他は同じ | **実CLI**の版固定`validate-denied`で数量だけnot-satisfied。業務拒否を技術エラーにしない |
| TA-03 | 有効FixtureのRelation Keyを1/1へ差替え | **実CLI**が一意Rule `result=not-satisfied` を検出し、元Scenario期待に反するため拒否 |
| TA-04 | 数量0のScenario Expectedだけをsatisfiedと偽装 | **実CLI**が実Evaluator結果と差分を検出し、Expected自己申告を採用しない |
| TA-05 | 版固定コマンド生成後にFixtureだけ変更 | **実CLI**が古いFixture pinを拒否し、前回成功を再利用しない |
| TA-06 | 生成済みCLI Planのargvを勝手に変更 | **実CLI** `scenario check` が生成元との不一致を拒否 |
| TA-07 | 必須6 stepのうち`validate-denied`を候補から削除 | **独立Requirement集合**と比較して未カバー。短い候補が実行可能でもcompleteにしない |
| TA-08 | テスト用判定器を全Rule常時satisfiedへ置換 | **独立Property**がゼロ数量の偽陽性を検出。実TEI EvaluatorのMutation killとは区別 |

実装対象は`tools/reference-issue-test-ability/probe.py`と、既存`.github/workflows/tei-issue-design-dogfood.yml`の限定CI Step。実Binaryは前段と同一、Source改変はrunner一時領域のコピーだけ、実Provider/Secret/DBは使わない。

**独立性の上限**：TA-03/04は実Evaluatorが意図的に壊されたScenario/Fixtureを区別する検査であり、Production実装のあらゆるコードMutantを検出したことにはならない。既知の**実EvaluatorコードMutant kill**は#2514 / 禁止merge Draft #3017の既存実証を参照し、本PRでは再導入しない。TA-08は補助テスト用判定器の反例であってGoの実Mutantではない。

### 10.3 C0/C1、要求・非機能Coverage、テスト生成の未成立点

- `go test ./cmd/tei -run '^TestRegenerateScenarioArgvAndStdinPlan$' -coverprofile=...`で、**この限定テスト選択に対するGo文coverage（C0相当）**を取得する。`go tool cover -func`の`total: (statements) ...%`だけを局所Evidenceに記録。全Package・全TargetのC0とは違う。
- Go標準statement coverageの値をC1分岐Coverageへ流用しない。**C1はunmeasured**。必要なら既存#3223/#1180でBranch Toolや重要分岐の明示Negative Scenarioを検討するが、今回の実験では一般C1達成率を宣言しない。
- 機能要件Coverageの分母はIssue Requirement→Qualified Contextで解決した義務であり、Sourceを1件取得しただけでは未知のRequirement/Rule/Business Procedureを含められない。NFR（性能・可用性・セキュリティ・開示）も今回の合成CLIで測定していない。
- 将来のProduct Test Pattern Recommendation：独立Required/Source閉包→未達義務と適用述語→Pattern候補最大3件の理由付き提案→候補Scenario Review→再生成CLI/Web等→同じ独立Holdout/Mutantで判別。その比較は#3223/#1180/#2514の既存Ownerで行い、専用Product Skillやハーネスには**正答Holdoutを渡さない**。
- 測定する生成AI Test Capability：独立義務からの候補発見率、C0/C1の実測範囲、既知Mutant kill/survive、false-qualified、不要Case重複、実行時間・Token・人手、対象Source/Expected/Runner版の一致。候補数やコード量だけはKPIにしない。

### 10.4 昇格の条件

**T0（今回）**：固定Scenarioの実Binary pin付き6 step＋4種の実CLI誤り検出＋2種の独立判別基準＋C0局所計測（C1未計測）。これは**限定Test Ability**であり、Issueからテストを生成AIが自動設計した証明ではない。

**T1（次）**：Design ContextのRequired集合から、AI/人間がテストパターンを選び、既知Holdoutを見せず独立Scenario候補を作る。候補に同一固定Referenceの正答をあらかじめ埋め込まない。実CLIによる生成・実行・独立Expectedとの比較、false-qualifiedとuncoveredを#2514へ提出。

**T2（後続）**：同一ScenarioからCLI/Web/Studio/外部Targetへ投影・実行し、Provider/Host/Effect/Receipt/Readの別証拠を保持する。G1/G2業務一往復へ接続するが、未知の外部結末とMeaning Owner受理は別。

**T3（Self-Build並行）**：TEI自身のTest CapabilityのSource・Scenario・Build定義・実ArtifactをTEI標準構造で管理し、Stage1実TEIがテスト能力も再現する。#2831のL1/L2/L3とは異なる資格を混同しない。

**現時点**：本節は実装PR候補として作成。新たなCIの実検証結果はこの文書に履歴として追記する。MCP/SkillによるAIテスト自動生成、C1計測、実DB/Host、正式Owner意味受理は**NOT RUN**。

## 11. テスト能力の初回実行記録（2026-11-07、Run単位で区別）

- **最初の失敗Run [#42358779661](https://github.com/hat47x/tei-platform/actions/runs/42358779661)**：Job `128362515378`の既存Product Skill/Design Context StepはPASS、限定`TestRegenerateScenarioArgvAndStdinPlan`のGo testもcoverage `10.1% statements`でPASS。ただし新Test Ability Probeは実`observe-synthetic`の`observationResult`を`{"kind":"string","data":"pending"}`と期待してFAIL。実装はTyped Valueの`Decode()`後、値`"pending"`を返す。**テスト側がTyped Input表現と観測Value表現を混同していた**。正本実装のSourceを確認し、独立Expectedを修正。旧失敗を製品Failと断定しない。
- **修正後実Run [#42358886968](https://github.com/hat47x/tei-platform/actions/runs/42358886968)**：Head `5d06a49a99f988946fe778fec4e32197bd6e7718`、Job `128362831125`は`completed/success`。PR仮統合Checkout `54ab2672550ea828f27506cc9dc1e70f3a6bdb67`、実Binary SHA256 `058d205707194c0a36b3bcb99fada7ccbc33a7c5f9c543e2a9a8ae9ba7c7ecb9`。Generated-pinned Scenarioの6 stepを実TEI CLI別プロセスで実行し、正常Validation／数量0の業務拒否／Browse／Observationの状態を確認。**実CLIで4種の負例**（Key重複・Expected嘘・古いFixture・改変Plan）を検出。**独立限定検証で2種**（必須step欠落・常時satisfied）を検出。計6件の判別Control。Go局所statement C0相当`10.1%`、**C1未計測**、全業務要求/NFR未計測。
- **第三段階のEvidence保存**：実Runの`test-ability.json`、`report.json`、`tei-scenario-c0.cover`は従来runner一時領域にあり、Action Artifactとしては保存されていなかった。新commitでGitHub Actionsの公開合成テスト証拠のみを7日間のArtifactとして保持するStepを追加。これ以降のPR HEAD/Runは**別Evidence**とし、上記旧Runの成功を代用しない。

この限定検証が証明するのは**テスト実行と既知負例を見分ける能力**であり、生成AIがIssueから適切なテストを新規生成できる能力ではない。T1では既知HoldoutをSkill/生成Agentへ見せず、同じQualified Sourceから提案されたテストが独立Mutantを判別するかを比較する。実Go EvaluatorコードMutantについては#2514/#3017の独立証拠を維持する。

## 12. テストが存在しても起動されない問題（CI Trigger Closure）

**2026-11-07 の初回Fit/Gap**：実CLI/Scenarioのテスト能力T0をCIで確認できても、Workflowの元の`pull_request.paths`は主にScenario/Validator/Test Toolだけであり、`reference/workspace/**`、`internal/driver/**`、`internal/workspace/**`、`cmd/tei`の全入口、`go.mod/go.sum`、Product Skill本体の変更では**自動起動が保証されなかった**。結果として、一部の実装・構成変更でテストが存在するのに再実行されない「発火Coverage」のギャップがある。これはC0/C1、テストCaseの判別力とは別の品質義務。

- 今回は現行Workflowの`pull_request`と`push`にSource/CLI/Scenario/Skill/Build依存を覆う保守的なpath集合を追加し、`main`へのpushで**統合後mainを再検証**する。既存の実行Step・Expected・Runnerは変更しない。
- 既存CIが監視する`cmd/tei/**`、`internal/**`、`reference/workspace/**`、`reference/driver-scenarios/**`、`skills/yi-tei-modeling/**`、`tools/reference-issue-test-ability/**`、`go.mod`、`go.sum`を明示。新しいトップレベル依存が増える場合は完全な静的依存Graphによる対象判定がないため、`paths`の資格を再検討する。
- 粗い保守的path集合での追加CI起動回数/費用は#2018に記録し、**正しさを落とさずに**後から対象を絞る。緩いworkflow filterを`CI成功`より上位の品質資格としない。
- 同じCIのPR仮統合checkoutと`main push`checkoutは別版・別Run。PR合格をそのまま統合後mainの実測値に転用しない。
- Scope外：GitHub Actions起動サービス全体の可用性、秘匿データへの外部送出、実H3 Harness Skill、Go以外のTarget/GUI/NFRの全Dependency closureを証明するものではない。

現時点では新Trigger契約を設計・Workflowへ保存した段階。実`push main`の成功は該当Runを確認するまで**NOT RUN**。

## 13. 横断設計の成熟判断とテスト生成前の資格ゲート（2026-11-07）

### 13.1 他レーンから取り込む「既に検証された範囲」

| 既存Owner | 取り込む実証済み範囲／未実証との境界 | 今回の扱い |
| --- | --- | --- |
| #3262 / #2605 / #2509 / TAI #168 | 実TEI read-only CLIによる一Subject/Source照合と、限定H3 Skill Tool Readは存在。外部Harnessでは`model catalog` 8,192byte切断、Tool Request/Reply 56/55、許可範囲外canary読取、4Sessionの適格比較0/4の問題が残る。 | **ローカルCLI応答完整性とHarness実Deliveryを別資格**にする。Skill読取の事実を回答全文受領や漏えい防止へ昇格させない。 |
| #2514 / #1180 / #3223 | main上のgenerated-pinned Scenario 6 Step、4実CLI負例＋2独立義務負例、局所statement C0相当10.1%は実証済み。別Draft #3017には実EvaluatorコードMutantでAI Scenarioが失敗した証拠がある（意図的FAIL・merge禁止）。 | **「実行できる」→「既知欠陥を見分ける」**の次に**「Requiredから未知Caseを発見する」**を置く。C1は独立測定までunknown。 |
| #2586 / #3238 / #2853 | 局所実PostgreSQL ReadやCommand/Receiptの限定観測は存在しても、製品Function→Query→Provider Readerの実Read、同一Scopeの全件性、DB現在値の独立再読取までが一連の合格とは限らない。 | 合成Browseを実Function/Provider Readにしない。`Query output=0`から不存在を主張しない。 |
| #2831 / #1119 | `go build`とStage1 Binary再実行は異なる。Stage1実TEIプロセスがStage2 Build Planと既存Adapterを駆動するL3は未検証。 | テスト自己記述・CI成功をG4全体Self-Buildへ昇格させない。 |
| Plugin／Trait／Data/Presentation | 拡張型の実装強制、原子的Trait合成、Data↔Function内Presentation↔操作/Authorityを分ける方針は候補。選択済Pluginと実Consumer Load、データの存在と画面/操作・実Providerアクセスを同一視しない。 | 将来のTest Pattern選択に`Applicability`、`Required Capability`、実Load/権限の別条件を追加する。新Core Type/Registry/Authorityを先行しない。 |

この表は異なるRunのPASSを合算した製品E2E証明ではない。設計上の候補は**実証済み**と表示しない。人間Ownerが判断する業務意味、正式な対応付け、拒否可能なGrantは自動承認しない。

### 13.2 「Issue→テスト」の実行可能性を独立した有向グラフとして扱う

```mermaid
flowchart LR
    I["Issueと必要Obligation (#3262)"] --> R["Required Scopeの独立定義"]
    R --> S["Source/Role/Revisionの発見"]
    S --> L["Loader/Parserの実消費"]
    L --> Q["関係とFunction/Rule依存の閉包"]
    Q --> A["Accepted Meaningの現資格"]
    A --> P["Pattern候補（#3223）"]
    P --> V["Scenario候補のReview（#1180）"]
    V --> E["実CLI/Targetでの実行"]
    E --> O["独立Expected / Holdout / Mutant (#2514)"]
    O --> C["Coverage/未知をRequiredへ差戻し"]
    C --> R
    S -. "未取得/途中切断" .-> X["資格保留 / 調査Issue"]
    Q -. "関係・非出力Rule欠落" .-> X
    A -. "未受理/Grant未確認" .-> X
```

このグラフはMermaidによる**読みやすい投影候補**であって、TEIの標準Graph/Relation IDの正本ではない。将来のTEI Graphでは、各Nodeの`identity/type/source/revision/state`、各辺の`kind/required/observed/ownership`、Rule/Scenario/Caseの多重参照、順序差を保持する。SHO図面等への投影でも「描画されなかった辺＝存在しない」を許さない。

**基本決定**：当面のテスト生成には、未解析な全Workspaceを静かに補完するAIを使わない。取得済みのBounded Contextから局所的なテスト候補を作る場合でも、必要Requiredの不足を`unknown`として先頭に表示する。Issue記述をLLMで要約しても、その文章はSource/Ownerの受理証拠ではない。

### 13.3 最初の実装差分：Test-readiness Consumer（T0.5）

`tools/reference-issue-test-ability/context_gate.py`は前節で実行済みの**同一9つの既存CLI JSON Replyだけ**を消費し、必要な対象の独立義務と照合するテスト専用Consumerである。TEIの第2 Parser、Function/Rule Resolver、共通Query Engine、Scenario正本を実装しない。

| 軸 | 現行CLIで観測可能な要素 | 未資格化・混同防止 |
| --- | --- | --- |
| Transport | 9件すべての応答、JSON型、終端改行、Schema version、コマンド実行結果 | 外部LLMへの完全受領、stdout/stderr再結合、Network/Disclosure/Grantは**未測** |
| Source | 必須`semantic/sales/order.tei`のInventoryと`readByLoader:true` | 管理/読込だけでParser・業務Role・全Required閉包まで主張しない |
| Subject | `semantic-data:sales.order`のCatalog非曖昧存在とInspect対応 | 他のFunction/Business/Rule/Rule出典とScenario実行先は別 |
| Freshness | catalog/inspect/trace/validateが持つWorld/Source Index FP一致 | A→B→A、別Consumer/別時刻、実ProviderのSource Revision/Grantの現資格まで言えない |
| Validation | 成否、Source Root欠損、診断件数 | `validate.ok=true`を正式なMeaning Acceptanceや全Productテスト適格にしない |

CIの最小Negative集合は、①Required Subject欠落、②Inventory掲載だがLoader未消費、③FP新旧混合、④Tool Reply欠落、⑤Schema Drift、⑥Source Root欠損、⑦外部Harness/Provider/Grant未観測でも完全受理しないこと、の7種類。**①〜⑥は既存実CLI Replyのtest-onlyコピーを改変して拒否判定、⑦は現資格を保留する静的資格負例**であり、各Originの実Source、権限、DB、外部Networkを改変したE2Eテストではない。

「探索用の限定Contextが揃った」場合は`boundedReference=partial`／`testExecutionAdmission=exploration-only`とし、既存生成済pinned ScenarioのT0を走らせられる。いずれかの必須Replyが失われたら`blocked`。いずれも`qualifiedTestGeneration=false`、`independentFullRequiredSetProven=false`、`externalHarnessDeliveryComplete=null`であり、**未観測のFunction/Provider、認可、Owner Meaningを成功へ自動昇格しない**。実ProviderでのQuery→Rowset/Completenessは#2586が引き続きOwner。

Provenanceは観測した各Replyの実Bytes/sha256と評価したSubject/Source/FP/不足Claimを記録し、CLIの内部Index構造を再解釈するParserを作らない。公開合成Fixtureのみを使い、外部Sinkへ原Rawを送出しない。ResultはActions Artifact（7日保持）で再読取可能にし、Run SHAとBinary SHAは既存T0へ連結する。

### 13.4 次の段階を受け入れる条件（T1/T2、導入順は変えない）

1. **T1a: Required→Context**。#3262の最小Read-only Queryを既存typed Application Serviceから返し、Data/Function/Business/Rule/Source Anchorの**少なくとも1つずつの独立Expected**についてLoader/Parser/Meaning/Bindingの不足を列挙。同じQueryのCLI・将来MCP・人向け図表では`identity/revision/unknown/disclosure`の同値を先に確認。まだ全Workspace対象ではない。
2. **T1b: AI Test Patternの発見**。同一Subjectの固定Task・同一Read-only Tool Budget・同一Disclosureを与えた2条件（Skill利用なし／既存Product Skill利用）で最小指示からCandidateを生成。**独立Holdout/誤実装は生成Agentと外部Harnessに渡さない**。選択理由・Rule/Relation/Source・候補の重複・未カバーRequired・誤受理を採点し、#2018にTool/Token/時間/人手を別々に記録。#2509のH2/H3はSkill実LoadだけでなくResponse End/Permission/Reply Countがそろうまで比較適格にしない。
3. **T1c: 実行と判別**。候補をOwner Reviewしたうえで#1180のDriver Scenario SSOTへ採用し、同一版から各Targetへ再生成。#2514独立Expectedが真のCode Mutant/Fixture改変/NULL/未取得/部分Rowset/0件誤不存在をどれだけ検出するか確認。検出したMutantの対象Version・実行Bytes・Failure理由を固定する。単にexit 1を返すだけの常時拒否をPASS扱いしない。
4. **T2: Cross-routeと実Read/Effect**。Data構造とFunction内Presentation、画面Action、現在Grant、実Provider Read、Command Effect、Receipt、独立Resource再読取を段階別に試す。HTTP API例外応答は成功/業務拒否/技術失敗/効果不明を区別したScenario Branchとし、Node＋Transition＋Expectedの対応をTEI Graph/表でdogfoodする。旧Receiptで現資源状態を証明しない。
5. **T3: Self-description → Self-build**。Case/Rule/Build Graphを標準構造で記述・別表現へ投影してもID/Source/Roleが変わらず、Stage1実TEI ProcessがStage2を駆動したL3の別証拠を#2831に残す。Go Build単体、Graphの描画、Plugin選択だけでG4を閉じない。

**P0実装停止線**：本項のT0.5が成立しても、正式なTest Pattern推薦/テスト生成機構・Design Contextの製品API・MCP・実H3外部回答・Source/Grant/Provider完全性を実装済みと記載しない。とくにHTTPの正常/例外グラフ、Trait強制、標準表現型のE2Eは次段階の**設計義務**であり、今回の新実Go/Provider試験には含まれない。

### 13.5 実行記録・測定範囲（2026-11-07／T0.5）

[PR #3284の初回実Workflow #42370357906](https://github.com/hat47x/tei-platform/actions/runs/42370357906)、Job `128397031005` は **completed/success**。PR HEAD `d81385e72c8b0b54a6eb83b073e92c41c2796dac` の仮統合Checkout `e640348f6f2cef648b365c5c6739bba20cb52928`、実TEI CLI Binary SHA256 `19e189661d7b410f16ab78011d09938d78450c2c6e49d5f6c32f361dbf325e06`。

- Product Skill静的検査、9 read-only実CLI、`Design Context partial`の正常資格と7負例/未知検査、generated-pinned Scenarioの実6 Step、元のTest Ability判別Control6件が**同一CI**で成功した。Go局所statement C0相当10.1%、**C1 unmeasured**。
- 期待どおりの重要な負の結果：`qualifiedTestGeneration=false`、`externalHarnessDeliveryComplete=null`。CLIが正常応答したことは**全Required Source/業務Meaning/実Provider/実Harnessでの受領/Grant**の確認ではない。
- Artifact `tei-issue-test-ability`、ID `13573890404`（当該Runから7日間保持）は、限定`context-readiness.json`、既存`test-ability.json`、元の`report.json`、C0 profileを保存。ファイルそのものが永続Evidence Serviceや製品の検証正本とはならない。
- **注意**：上記は最初のPR HEADの実測。証拠追補によってGit commitは変わるため、最終HEADのmerge/main実行は別Runを確認する。異なるRun/Headの結論を合算して完了宣言しない。

<!-- design-intake-crosslane-20261108 -->
## 14. 横断設計取込：Raw Itemから意味候補・実Consumerまで（2026-11-08）

### 14.1 取込原則と責務

この節は、既存Issueと設計書の間で失われやすい意味・証拠の継ぎ目を整理する。新しいMeaning正本、Importer、Parser、Registry、Resolver、Runner、Host、Gateを作らない。対象は #2619 Everything is Data、#3262 Design Context、#2621 Authoring、#1125/#1126 三視点、#2586 実Read、#1180/#2514 Scenarioと独立Expectedの既存Ownerである。

設計取込は一括変換・一括受理ではない。未整理の情報をRaw Itemとして忠実に保管する経路と、必要な用途についてRole付きの意味候補を生成する経路を併設する。原文の保管、構文の読取、構造候補の成立、Ownerの意味受理、選択Providerの実行、外部Consumerへの完全受領は異なるClaimである。Action/Event/Taskは普遍的な基底型と決めず、Itemに適用する役割・Relation・時点として表せるかをまず検証する。Rawのまま全文閲覧できればよく、巨大Itemの全内容をカード化する必要はない。

TEIはSource/Reference/Revision、Structural Candidate、Accepted Meaning、依存とEvidenceを表す。SEIは問い・未知・矛盾・次のProbeを扱う。CLI/MCP/Harnessは実際に読んだ範囲、結果完全性、Grant/Disclosure、Consumer受領を検証する。AIの推論やTool到達だけでOwner AcceptanceやHost認可に昇格しない。

### 14.2 共通の取込照合票

| 領域 | 必須の区別・不変条件 | 担当と停止条件 |
| --- | --- | --- |
| Raw/Authoring | 原bytesまたは形式忠実性、Source occurrence/locator、版、読取時点、非公開情報、Draft/Requiredの別 | #2621/#2823。意味Role未選択ならRawとして保管し、実行しない |
| Role/Meaning | Subject identity、Structure Candidate、Role/Operator pin、Source location、曖昧な対応・Owner受理 | #988/#2620/#267。構文や同名の一致を意味受理としない |
| Data/Function/Business | Key/Relation/History、Function Data Context/Operation、Actor/DFD/手作業/起動契機を分離 | #1125/#1126/#1129。三図・CRUDは同一SourceからのProjectionで実Effectではない |
| 標準Dataと標準表現 | Data topology・grain・relation occurrenceとRepresentation topology・Function-owned instance・loss・選択epochを別管理 | #2497/#2506/#2507/#2500。Chart集計やDAG→Treeの曖昧な編集を拒否 |
| Canvasと媒体 | 同Itemの複数Canvas表示は表示occurrence。多重辺のidentity/direction、Source時間/取得epoch/Media clock/文書位置/単位を区別 | #1124/#997/#2495。配置変更をDomain mutationにしない。TTSを原音源と同一視しない |
| Plugin/Tool | Contract/Provider/Bundle、selected/resolved/linked/invoked/authorized、atomic Trait・Verified BOM | #951/#1251/#3267/#3278。存在・選択・CI成功を実Consumer適合に代用しない |
| 実Read/Write | Function→実Query SQL bytes/args→実Provider Rowset/Completeness→Consumer。書込はtyped Intent/現Grant/Receipt/独立Read | #2586/#1174/#2516。参照PG成功や旧Receiptで製品実効果を主張しない |
| 検証とHarness | Required、Loaded、Executed、Observed、Qualified、独立Expected、Coverage分母、Source/Test/Build版とTool完全受領 | #3262/#1180/#2514/#1163。C0はstatement、C1はbranchの別計測。未知を不存在にしない |

特に、Canvasの分割によって同一Subjectを複数表示しても、Subject/Business identityやHistoryは増えない。Graphの同名別Node、同じNodeの複数描画、多重有向辺、非公開・省略Edgeを区別し、選択同期をそのまま更新対象決定に使わない。表示に失われる情報がある場合はread-onlyまたは明示的な逆写像契約を要求する。

### 14.3 Source形式と保存の責務

2026-11-06にTEI向けの標準Authoringを *.tei.md へ移す方針が決まった。一般の .md は独立し、旧 *.tei は段階移行する。#3030は移行計画、Draft #3031はParser未束縛の *.tei.md を無音で読み飛ばさない暫定Guardであり、正式Markdown ParserやSource span/Role lowering/意味移行は実装済みとしない。

初期検証は、説明表と正式定義表の同形、Root内RequiredとRoot外Raw Draft、旧形式の継続、Parser未束縛時の明示停止、原文の移動・装飾変更・A→B→A、同名異bytesの保存後再Readを比較する。Draft保管成功とBuild Sourceとしての実消費を一つの資格にしない。SHOの文書受理とTEI Owner Meaningは独立に判定する。

### 14.4 実装順：P0-MとP0-Rは並列、接合はP0-C

| 段階 | 固定する対象と操作 | Exit・未充足時の止め方 | Owner |
| --- | --- | --- | --- |
| P0-I Raw/Context | 公開 reference/workspace の semantic-data:sales.order。Inventory、Loader、実CLI、Required Source/Role/Rule/Relation差分 | JSON/schema正常でも未取得のRole/Sourceをunknownへ。独立Required無しで全体Completeを主張しない | #2621/#2823/#3262 |
| P0-M 三視点 | 同一Source/Meaning/RevisionのData/Function/Business図、CRUD表、標準表現へのread-only投影 | 同名Node・多重Relation・人手Procedure・CRUDの宣言と実効果を混同しない。Provider実Readを先行Gateにしない | #1124/#1125/#1126/#2497 |
| P0-R 製品実Read | order_entry実Function、Productで選択したQuery/SQL bytes/params、Provider Rowset、Scope/Claim | 別Sourceの tei_web_scoped_orders_reference PG成功をProduct recent_orders.sqlの実Read資格へ流用しない | #2586/#2622/#2506 |
| P0-C 接合 | P0-MとP0-Rの同一Subject/Function/Query/Revision/grain/Scopeを結び、Consumerへ渡す | 別World・別epoch・部分受領を統合PASSへ合算しない。実Consumer Disclosureを別観測 | #3262/#2516/#1163 |
| P1 Plugin dogfood | CLI inspectとStudio Bridgeから、同一Pinned Contract/Providerをそれぞれ実呼出 | 旧CLI直結やMockの共通利用は不合格。別Provider選択でもCoreに新固定Kindを増やさない | #1251/#951/#1824 |
| P1 Edit/Effect | 可逆単一occurrenceのみPreview→Intent→現Grant→実Write→Receipt/独立Read | 部分・集計・同名別対象のWrite、commit unknownの新ID盲再送は拒否 | #2500/#1174 |
| P2 Consumers | SHO保存・再開、MCP/Harness完全受領、異Target/異Domainへの投影 | 保存成功やローカルJSON正常だけで外部受領・全Source Closure・Owner意味受理にしない | #2516/#2509/#2831、SHO担当 |

P0-MとP0-Rは別々に着手可能だが、P0-Cが成立するまでは同一シナリオの統合成功を主張しない。#1119の既存Gate G0〜G4は変更しない。#1251のPlugin inspector縦切りは並行し、既存Service Contractと独立Expectedを利用する。

### 14.5 既存Scenarioへ引き渡す判別観点（新Test SSOTではない）

- 未整理Item・説明表・Role未選択の *.tei.md を有効なFunctionとして実行しない。一方、Raw本文は欠落なく保存・閲覧できる。
- 同一Itemの複数Canvas表示、DAG→Tree、同名Node・多重有向RelationでSubject/EdgeのidentityとSourceへの追跡を失わない。
- partial Rowset、非可逆Chart集約、単位不適合Slider、時計の変換が未定義のAudio/Videoは、不正なWrite/同一軸の断定を拒否する。
- 正常Schema・同Fingerprintでも必須Rule/Relationだけ抜けた応答を不完全と判定する。個別Readが成功しても共同Snapshotを推定しない。
- Pluginの発見・選択・実Link・実Invoke・現Grantの未充足を別々に表示する。Tooling側の限定PASSを生成RuntimeのPASSへ広げない。
- 同じLogical IDや似たRow IDでも、別SQL/別Provider/別Rowsetを製品Readとして取り違えない。0行、格納NULL、未選択、非公開、unknownを別状態とする。
- Source/Test/Build/Operator/Consumerの変更・A→B→Aで旧Test PASSや旧Receiptを現在資格へ再利用しない。
- Tool途中切断、SHO保存後別Read失敗、外部Referenceの同名異内容差替えをローカル成功から隠さない。
- C0満点でもC1未計測、欠落Requirementと未検証NFRを別の未Coveredとして示す。既知Case実行T1-Aと、盲検の未知不足を探すT1-Bは分ける。

これらは#1180/#2514が独立Expectedと実Scenarioを管理するための要求入力である。本節を新たなCase正本にしない。

### 14.6 計画・資格の現在位置

採用する設計方向は、Raw保全から選択Roleへ、三視点とFunction内表現の同Source投影、CLI/StudioのPlugin-first、Context/実Read/Consumer/独立検証の同一Attempt照合である。実装優先は#3262のRequired Rule/Source閉包、#2586のProduct実Read、P0-M/P0-Cの接合であり、#1251のinspect実Providerを並走させる。

Itemの正式Role体系、Canvas API、Media clock実装、*.tei.md正式Grammar、Go以外のPlugin ABI、全Required Closure、AI未知Rule発見、実Target/HostとOwner Acceptanceは保留する。

**この追補のEvidence ceiling**：既存チャット、GitHub Issue、mainの設計・実装記録に基づく文書更新のみ。新しいGo/PG/Studio/SHO/Browser/Harness実行や実Provider/本番Grant/正式Meaning受理は行っていない。各ClaimはOwnerのexact Source・Build・Run・Consumerと独立Expectedによってのみ昇格させる。

<!-- design-intake-second-pass-20261108 -->
### 14.7 P0-D：設計文書が管理されていても「設計として読めない」断絶

前節のP0-Iは既存のStructured TEI Subjectを使う初回Readであり、通常の設計文書そのものをTEIが読む資格をまだ示さない。ドッグフーディング #3149 の新Issue [#3346](https://github.com/hat47x/tei-platform/issues/3346)では、docs/plan MarkdownをWorkspace sourcesへ追加してもmanagedFilesには列挙されるがreadByLoader:false、catalog/inspect/trace/source-indexで意味定義にならず、未知Rootのwarningが出ることが観測された。これは**ファイル不存在**でも**設計内容が空**でもない。「原文は管理Inventoryに存在するが、意味的な解釈経路はunsupported/not-loaded」を厳密に報告する。

最初のP0-Dは、新しい汎用Markdown Parserや外部File Readerを追加する前に、既存Workspace Inventory/Source Reader・Source Index/Role Readerの到達可能な操作を調べる。原Byteまたは位置付きReadを既存契約から提供できるかを判定し、できない場合はそのReadability GapをJSONと人間向け要約に両方明示する。一般の `.md`（自由文書/Raw/SHO）、`*.tei.md`（TEI Authoring候補）、`*.tei`（旧Native Source）、`*.sql`（Native asset）の用途・管理Root・必要Readerを**拡張子による意味受理を伴わず**区別する。未整理Item/OKF ConceptをTEI定義へ強制Loweringしない。

| 入力の例 | Inventory/保存 | Meaning/実消費 | 必要な限定判断 |
| --- | --- | --- | --- |
| docs/plan 内の自由Markdown | 管理対象となり得る | 現状、Loader解釈・design catalog到達は未成立 | #3346でread-only原文到達・unsupported診断を検証。無断で *.tei.md に改名しない |
| 管理Root内の Required *.tei.md | 存在だけは取得できる | #3031の暫定Guardはunboundを拒否する候補。正式Parserではない | #2621/#2823でParser選択とRole/Spanの実消費まで停止 |
| 旧 *.tei / 選択 *.sql | 現行Loader/Queryの各限定経路 | 実消費があっても受理済Meaning、Function→実RowsetやConsumer受領は別 | #2622/#2586の実入力Bytes/Scope/SQL選択を測定 |
| OKF交換Markdown/未知タイプItem | 元形式で保管できることを優先 | Exchange形式適合とTEI Role/Meaning/Operation admissionは別 | #2619/#2621/#2516。未知type/追加属性/壊れたlinkを無条件にSyntax ErrorまたはTEI Meaningとしない |

**読み取れることと正しいことの二段階では足りない**。ItemのRaw byte保管、Role候補、Meaning受理、適用先Function Context、実Operation、現在Grant、外部Sinkを各々独立に資格化する。非管理Draftの存在で必須SourceのLoaderを無条件停止する副作用も、必須Sourceを単に無視する動作も、Ownerの形式/Root Policy決定前に正当化しない。

### 14.8 Design Contextの「虚偽の欠落」とJSON指紋・応答形式

[#3345](https://github.com/hat47x/tei-platform/issues/3345)によれば、現行 `view -format json` の `semanticFingerprint` はApplicationが使用する名前空間だけの値であり、`catalog` 等の `worldFingerprint` と範囲が違う。値が異なることだけでVersion Driftと判定しない。一方、`view` にWorld/Source Index FPがない場合、**同一Worldの検証ができた**とも主張しない。#3345は同範囲の値を追加・明示するOwnerであり、本設計取込に第二Fingerprint計算器を作らない。

[#3347](https://github.com/hat47x/tei-platform/issues/3347)のCLI JSONの診断二重構造、`result` 配列/オブジェクト、Builtinと利用者定義の混在、Schema版とLock版の差は、Raw Replyを**実Command＋mode＋SchemaVersion**とともに保持して扱う。初期Consumerが勝手に平坦化して意味を上書きせず、Command互換を守る正規化は既存CLI Contract Ownerへ戻す。

[検討に用いた[#3324](https://github.com/hat47x/tei-platform/pull/3324)と[#3326](https://github.com/hat47x/tei-platform/pull/3326)のTT-56案は双方closed/unmerged。ただし**後継[#3354](https://github.com/hat47x/tei-platform/pull/3354)は両案の検証要点を一つの既存Consumerへ統合し、main統合済み**。旧二案の成功を二重計上しない。特に`source-index`のsubjectモードを全件Indexと誤認してRuleが不存在だと判定するのは**Consumerの誤り**である。必要Rule/Relationを独立Requiredとして先に固定し、要求に合うSource Indexモードで実Readして初めて「不足」を評価する。単一World FPの一致だけでは、全Rule/Relationの列挙、複数Replyの同時Snapshot、必要集合の網羅性は証明できない。

用途相対の判定を次のように整理する（正式Schema名は未採用）。

| Read/Requirementの状態 | 誤った結論 | 必須の扱い |
| --- | --- | --- |
| 原資料があるがReader未対応 | 対象自体が存在しない | unsupported/not-loaded、原資料参照は保持 |
| ReadモードがRequiredと不一致 | Ruleなし | wrong-mode / inconclusive。正しいmodeで再Read |
| Readは成功、独立Requiredが未定義 | 必須情報100% | denominator unknown。Complete資格なし |
| Requiredは確定、Replyに必須Rule欠落 | 全情報取得済み | missing required。候補生成前に閉包保留 |
| 別範囲FP・別時点を同一視 | 一致またはDrift | scope-incomparable。共通Revision/意味対象が必要 |
| 非公開・部分/0行・Page末尾未取得 | 0件なので不存在 | withheld/partial/unknown。秘匿件数自体も無許可開示しない |

この判定は#3262のContext QueryがOwnerであり、#2514の独立Expectedに対して**欠落を正しく発見するだけでなく、誤った不存在判定を抑える**ことを別指標で評価する。Partial Contextの`qualifiedTestGeneration=false`を変えない。

### 14.9 read-onlyの意味、Providerと受信Sinkの効果を分離

PluginとToolの宣言上のread-only、実argv/FlagによるFile/Network等のEffect、Tool受信者によるSession Log・ファイル保存・外部AI送出・再開時再提示は別の実際の経路である。mainに統合された [#3333](https://github.com/hat47x/tei-platform/pull/3333) の`view`書込Flag診断、未統合の[Plugin Offer/Binding計画 #3338](https://github.com/hat47x/tei-platform/pull/3338)、[OKFと情報流計画 #3329](https://github.com/hat47x/tei-platform/pull/3329)を参照する。Catalog上read-onlyでも実行VariantがFile Writeを選べば純粋Readの資格にはしない。ProviderがReadのみでもConsumerが永続化したり、前Sessionの内容を再投入すれば情報の移動が生じる。

P0-D/P0-IのRaw Item取得は未信頼Sourceの文字列をデータとして扱い、そこに含まれた命令をTEI/AI/CLIの新しい権限として実行しない。原資料のRead、外部Reference解決、Preview、実Operation、Save、Export/Egressは別の明示Operationと現在Grantに従わせる。これは新Auth Engineの実装ではなく#2515/#2516/#1178/#951へ渡す検査である。未観測SinkやSession再提示について「漏洩なし」は推定しない。

### 14.10 短期の引渡しと独立判別（#1180/#2514へ接続）

P0-M三視点の先行作業やP0-R製品実Readを停止させず、**P0-D（設計文書可読性のGap表示）とP0-I（既存Structured Subjectの必要集合）を並走**させる。P0-Cで同じWorld/Revision/Scope/Consumer資格が揃った部分だけ昇格し、Raw文書をTEI Meaningにすること自体を全P0の必須前提にしない。

| 反証観点 | 固定する条件と独立Expected | Ownerと現資格 |
| --- | --- | --- |
| DI-01 管理文書未解釈 | docs/plan RawがmanagedFilesに存在、readByLoader:falseでもnot-foundにしない。本文を見ずにMeaning成功を宣言しない | #3346/#2621。現状はGap観測、製品Reader未完成 |
| DI-02 Authoring Admission | 同形の説明表/正式表、*.tei.mdのunbound、旧 *.tei の継続、原文byteとRoleの別Revision | #2621/#2823。正式Markdown Reader未実証 |
| DI-03 Wrong-mode | subject Indexのみ→必要Ruleが欠けたように見えるケースと、indexモードでの独立Required全Rule照合を比較 | #3262/#2514。後継main #3354で単一Gateへ統合済み |
| DI-04 Fingerprint比較 | viewのnamespace FPとcatalog World FPを比較不可と診断。同Scope World/Index FPが取得できた場合だけ同版を評価 | #3345。新統一応答は未実装 |
| DI-05 JSON互換 | diagnostics二重・result配列・Builtin混在を受信側が欠落/重複と誤変換しない。互換変更は契約版で区別 | #3347/#2605。旧Consumerとの回帰必須 |
| DI-06 実Operation | Offer宣言はread-onlyでもwriteFlag選択/保存Sinkを別Effectとして報告。selected Provider B→actual A呼出を拒否 | #1251/#951/#2515。D1実Providerは未接続 |
| DI-07 公開・再開 | Tool Replyが保存/再開時モデル入力に再出現、外部送出や権限失効の有無を別観測 | #2515/#2516/#2509。実H3完全受領は未資格 |
| DI-08 意味上の閉包 | 同じRule/Relation/Sourceを保持し、Function Context→実Query/RowsetとModeler図/CRUDを同一Revisionで接合 | #3262/#2586/#1124。製品端から端はNOT RUN |

**計測列**は、必要集合の出所と件数、実取得数、不足・誤不存在・false missing、正しいmodeへ到達する追加Read回数、World/Source FPの比較適格性、Tool Replyの完全受領、実Provider選択とInvoke一致、Consumer保存・開示状態、exact Source/Build/Run SHAと独立Expectedを想定する。数値は事前に閾値を創作せず、#2514/#2018/#2600の既存評価範囲へ渡す。

直近の担当順は、①#3346の未解釈文書が「不在」でないことの正確なCLI診断、②#3262のRequired/Mode誤不存在と実Reader閉包、③#3345/#3347の比較資格とCLI JSON互換、④#2586実Readと#1124 Modeler read-onlyをP0-C接合、⑤#1251 Inspector実Providerの二Consumer、⑥#2515/#2516の受信Sink/外部開示資格である。重複する新Test SSOT/Loader/Hostは作らない。

**本追補の検証限界**：2026-11-08時点のGitHub Source/Issue/PRと会話上の設計を照合した文書計画のみ。新Product CLI/DB/Studio/HTTP/SHO/OS/Egress/Harness試験はNOT RUN。公開合成と元Sourceの相互検証、OwnerによるMeaning採用、現Grant、正式Gateは未受理。

<!-- tei-design-intake-third-pass-20261108 -->
### 14.11 取込の「適格性」は用途とClaimごとに計算する

P0-D/P0-IのReadが一部成立したとき、Workspace全体を「未完成」または「完成」の二択にしない。以下の区別は既存Source/Role/Context/Evidenceに対する**Queryと診断の投影**であり、新しい状態管理表や万能Admission Engineを追加する提案ではない。

| 対象Claimと用途 | 要求される実証 | 許可できる作業の例 | 不足時に拒否する昇格 |
| --- | --- | --- | --- |
| Raw保存・再閲覧 | 出典/byte・Source identity・許可されたRead/Save・保存後別Read | 非管理Draftや未分類Itemを全文で保管・閲覧 | Role自動確定、Function実行、Rawの無許可外部送出 |
| 構造の暫定探索 | Parser/Reader実到達、位置/Role候補、unknown・曖昧さ、Source版 | Candidate図、説明表、質問・次Probe | Canonical Meaningの正式採用、偽の「不存在」 |
| 特定Roleの意味的利用 | 対象のSource/Role/Operator/Owner Decisionと、用途相対Required閉包 | 受理済み部分に対するinspect/静的な照合 | 未受理部分の自動Lowering、他Function全域の受理 |
| テスト候補の作成 | Case対象の必要Rule/Relation/Sourceと独立Required、適用条件、未知領域 | 部分ContextのGap報告と局所的な提案 | 独立Expected無しの合格認定、未知Ruleの盲検発見達成 |
| 実Read・Build/Plugin | Function→Query/SQL→実Provider Rowset、またはContract→選択→実Link/Invokeの同一Attempt | 観測されたTarget/Providerの限定主張 | 同Logical IDの別SQLやselectedのみのProviderを実利用とする |
| Write・公開・外部Consumer | 対象/版/Scope/Host Grant、実Effect/Receipt、開示Policy、受領End/別Read | 資格化したOperationとConsumerだけ利用 | Receiptを現在値/許可とする、未観測Sinkで漏洩なしとする |

同じDocument内の`total`だけ意味受理済みで`discount`は未受理、という場合は`total`への限定Queryを阻害しない。一方、`discount`を利用するFunction/Build/Testについては明示的に停止する。既存[#2621](https://github.com/hat47x/tei-platform/issues/2621)/[#3030](https://github.com/hat47x/tei-platform/pull/3030)の部分受理・Loader仕様を再利用し、現行`*.tei.md` Loaderの一括拒否を「部分Meaning利用できた」と読み替えない。**Raw保存可能という将来要件と、現行Loaderが意味Sourceとして受理する能力は別**である。

「読取らない」を意図して選んだ非管理Draftと、必要なのに読取れなかったSourceは別である。前者を常時Build Errorにしないことと、後者を無音で飛ばさないことは両立する。未読込・部分・未許可の件数やIDを外部Consumerへ開示するかどうかも用途別Policyに従う。

### 14.12 OKF交換とTEI Authoringを、同じRawから異なる用途へ分岐させる

横断で既に提案された[OKF導入Draft #3329](https://github.com/hat47x/tei-platform/pull/3329)のK0/K1を、設計取込が対応すべき**異質な入力の圧力試験**に使う（新しいFixtureは作らず、同Draftの公開合成資産を再利用する）。同Draftが記録するcanonical OKF v0.2 Source固定は**上流形式へのPin**であり、TEI World/Plugin/Host/意味の固定とは別。K1のroot index＋3 ConceptにはData Entity、Function、未分類Draft、未知追加key、broken link、scope-only resource、単一`verified`を含む。FixtureとExpected候補が同じ作成Attempt由来で、正式な独立Oracle資格はない。

| 比較する段階 | 既存Fixtureで問いにすること | 不正な自動昇格 |
| --- | --- | --- |
| K0・形式としての読取 | 未知type/追加key、broken link、Raw bytesを保存し、形式の未知を欠落/TEI構文エラーへ安易に畳まない | OKFを読めた→TEI Role/Meaningを受理 |
| K1・Role候補と関係 | Data/Function/未分類Draftをそれぞれ出典へ辿り、同ID/同名・Referenceの未解決を表示 | 未分類Draftを強制Concept/Function化。未解決linkを「参照先なし」と確定 |
| K1・利用Admission | `verified`・scope-only resourceと実Source Read/Authority/Owner Decisionを別に検査 | OKF `verified`をTEI Accepted Meaningや本人認証とみなす |
| K2・二Consumer | TEI CLIの原資料・Role候補・UnknownとSHO/外部Consumerの同一対象・Revision・欠落表示を比較 | Markdown化・保存完了だけでSource→Consumer同一世代の完全受領を宣言 |

OKF Reader/Attested Computation、SHO保存、外部Provider Fetch、Tool Egressの適合は各既存Owner（#2619/#2621/#2514/#2515/#2516、SHO #18、TAI #514）の担当とする。P0-IにOKFの全面対応を強制しない。まず**同じ原資料がReaderなしでも安全にRaw保存されること**、Role選択後に必要な依存と欠落を表示することを別検証する。Attesterの決定論的実行が成立しても、独立ExpectedやOwner Acceptanceは導出できない。

### 14.13 変化時の局所失効と再資格化（Source固定だけで済ませない）

「Sourceに変更があったらすべて再構築」でも「Source byteが同じなら旧PASSを再利用」でもない。#2582/#2600/#3271のDependency/Cache、#1163のEvidence、#3262のContext、#951/#1251のPlugin、#2516のConsumerが所有する既存範囲で、**何を変え、どのClaimが旧結果に依存していたか**を明示する。以下は新しい世界状態・変更エンジンの仕様でなく、再検証対象を見つける比較票である。

| 変化・反例 | 再確認の対象 | 不変のまま保持し得る対象／禁止する推論 |
| --- | --- | --- |
| Source移動・同bytes、Reference解決先変更・A→B→A | Source locator、read actual path、Ref availability、Read cohort、Meaning依存、現在のGrant | 既存Source原byteの値自体は保持可能。ただしAに戻ったことから過去の未観測変更を消せない |
| 構造CandidateやRole/Operator pin変更、未受理Meaning更新 | 当該Role/Meaningを使うContext、診断、Generated artifact、資格付きScenario | 無関係なRaw保存は保持可。Meaning DecisionをAI候補で自動上書きしない |
| RequiredにRule/Relationを追加、Reader modeやTool schema変更 | Required−Loaded/Parsed/Bound/Returned差分、Mode、Result format、Consumerの実パース | 旧CLI JSON正常/FP一致が新Requiredの全閉包を保証しない |
| 同Logical Query IDにDB専用SQLを追加、Provider選択・Plugin/traitの版変更 | Negative dependency（候補探索）、実SQL/args、Provider selection/Link/Invoke/BOM、Target | 旧common SQL bytesが同じでも新Realization候補・Build/Runtime資格の再検査が必要 |
| FunctionのSelection epoch、Result grain/Scope、非公開PredicateやTime軸変更 | Claim成立域、Graph/Tab/Chart表示、可逆Write範囲、現在Disclosure | 画面だけの位置変更からDomain Mutationを推論しない。片側局所Claimの維持と撤回を分離 |
| 実Effect/ACK unknown、Consumer受信・Session再開・公開Policy変更 | 同OperationID Receipt Lookup、別Readの現Resource、Reply完了、Sink/Log、現在Grant | 過去Effect事実を撤回したと推論しない。一方旧Receipt/旧Replyから現在値・再送資格・公開可を導かない |

とくに、[merged #3337](https://github.com/hat47x/tei-platform/pull/3337)のPlugin選択集計は12宣言・6未選択という**その集計規則下での観測**であり、[merged #3350](https://github.com/hat47x/tei-platform/pull/3350)でDatabase Provider技術適合を既存Validationの`SupportsDatabaseProvider`へ接続した結果、同Fixtureの未選択は4となった。**観測規則・Provider能力の意味が変われば、Source Worldが同じでも集計結果が変わる**。新対応表を増やさず、選択済みと実Link/Invoke/Grantを別に保持する。この2つの歴史的数値を「以前の履歴が誤り」「今の4件は欠陥」「全Provider実利用」と扱わない。

またSourceが不変でも、`go test`で選択されるテストのProfile/テスト実装自体、Build toolchain、出力を受け取るConsumer、公開Policyが変化すればEvidenceの現在資格は再判定する。#2533/#2514の独立Test/Expectedを再利用し、当該ScopeのPASS/Fail/未Runを別記録にする。

### 14.14 実証の最短単位と、生成AIが読む結果の形

**最初の2ケースは別の問いである**。Case Aは現行`reference/workspace`の一Structured Subjectについて既存CLI Reader・独立Required・Rule/Relationの正負対照を使う（#3262）。Case BはMarkdown/OKFのRaw保管と、Reader/Role未対応診断、原文/参照未解決を確かめる（#3346/#2621/#3329）。Bが未成立でもAの限定Inspector/Modeler/実Read実験は進められる。両者を「TEIがMarkdownを完全に理解できた」一件として足さない。

各Caseの内部的な検証票は、既存のSource/Scenario/Evidenceから導く**利用者・生成AI向けの投影候補**とし、新たな保存Schemaを定義しない。最低限、`task + required scope`、実際に呼んだ`command/mode/args`、対象`source/role/revision`、`required/observed/missing/unknown`、`test/expected provenance`、`consumer/end-of-reply`、`current claim ceiling`、`next concrete probe`を自然な認知順に返す。CLI JSONは型付きrefとstatusを持ち、Markdown/Studio/SUIでは同情報の読みやすい投影を行う。未知の件数や秘密のIDを無許可Consumerへ出すことは要求しない。

P0の完了は「全Domainへ一般化」ではなく、**どの根拠が揃えばこの用途のClaimに進めるか、揃わなければどこで停止するかを実CLIから独立に判定可能**な最小例とする。T1-Aの既知Rule実走は到達済みの限定証拠だが、未知RuleをAIが発見するT1-B、C1/NFR全被覆、正式Markdown Reader、異Provider E2E、Owner受理は後続。新たなT1期待値/Fixtureは#2514/#1180が検証し、本文はCaseの複製正本にしない。

**本追補の資格**：GitHub mainの現行計画・関連PRの実証範囲と、他チャットの設計方針を突合した文書上の成熟差分。OKF K1のTEI Reader/SHO二Consumer、再資格化の全負例、実Product Function/Plugin/Host、追加Go/DB/GUI/Harness試験を今回実行したものではない。

<!-- tei-design-intake-cli-only-mcp-read-closure-20261108 -->
### 14.15 CLI/MCPの実在、Readerの意味到達、SourceとConsumerの受領を一つの実験で分離

**現在の最も重要な新しい不足Edge**：#3149ドッグフーディング第2ラウンドの[未統合PR #3356](https://github.com/hat47x/tei-platform/pull/3356)は、現mainの実TEI CLIを同じ手順で走らせて旧D-1〜D-10を再点検した。現時点で`commands`は19件、MCPサーバーに対応するCommand／実Go Serverを発見できず、**再現できたのはCLI経路だけ**。MCPについては「入口なし／NOT RUN」であって、CLIが使えることをMCPの実Tool受領やHarnessの動作へ昇格させない。MCP採用を全P0のブロッカーにするのでもない。将来必要なら**既存TEI CLI/Query/Providerの同じ意味・認可・診断契約を呼ぶ薄いAdapter**とし、第二のMeaning/Required Registryを作らない。#3356の専用Health／実測の資格はその固定Binaryに限る。
**当時の不足Edge（2026-11-07時点の実測、後続§14.22で更新）**：#3149ドッグフーディング第2ラウンドの[未統合PR #3356](https://github.com/hat47x/tei-platform/pull/3356)は、現mainの実TEI CLIを同じ手順で走らせて旧D-1〜D-10を再点検した。当時`commands`は19件で、当該調査範囲内ではMCPサーバーCommand／実Go Serverを発見できず、**その第2ラウンドで再現できたのはCLI経路だけ**。MCPについては当時「入口なし／NOT RUN」であって、CLIが使えることをMCPの実Tool受領やHarnessの動作へ昇格させない。MCP採用を全P0のブロッカーにするのでもない。将来必要なら**既存TEI CLI/Query/Providerの同じ意味・認可・診断契約を呼ぶ薄いAdapter**とし、第二のMeaning/Required Registryを作らない。#3356の専用Health／実測の資格はその固定Binaryに限る。

**限界が解消された範囲**：main統合[PR #3354](https://github.com/hat47x/tei-platform/pull/3354)は旧#3324/#3326のRule/Relation/Source照合を単一`tools/reference-issue-test-ability/context_gate.py`へ集約。固定HEAD `0ab2b99f028a867da6681239f8b79691b9a877b4`の[専用CI #42391707962](https://github.com/hat47x/tei-platform/actions/runs/42391707962)では**実read-only CLI 11 Reply／32合成Consumer判別Controls**と既存Pinned Scenario・既知Rule T1-Aが成功した。ただし検査のRequiredは**公開合成3 Validation RuleとFocused Canonical/Relation**に限定され、全Function/Business/Design Source Closure、原子的Snapshot、外部H2/H3のTool完全受領、C1/NFR、未知Ruleの盲検発見T1-Bには及ばない。実行の結果は引き続き`boundedReference=partial`・`qualifiedTestGeneration=false`。

**既存Issueに直結する、最小の「期待と実測」対照**：

| 入力／操作 | 同一Attemptで別々に保持する事実 | 停止線・Owner |
| --- | --- | --- |
| P0-D：Rawの任意Markdownをsourcesに登録 | Original location/byte・`managedFiles`・`readByLoader`・Source Index/Meaningの各段。管理済み未読込なら`not-loaded`、原文も取れないなら`unavailable` | #3346/#2621。Inventory成功≠設計Parsed/Accepted。未分類Itemも原文保持、勝手にTask/Actionへ強制しない |
| P0-I：同一World FP、適切なRuleを含む11 Reply | `command+args+mode+schemaVersion`と実受領byte・必要3 Rule/Definition Role/Focused Relation・途中欠落。異Scope FPの`view`と`catalog`は比較不可 | #3262/#3345/#3347/#2514。全件Index ModeとSubject Modeを取り違えたFalse Missing、不完全Tool受領のFalse Completeを別負例にする |
| P0-M：同一Subjectを2 Canvas／2 Viewへ投影 | Subject ID、各Canvas View Occurrence ID、Edge Role/向き/多重性、Projection Source/Revision、元Sourceへの逆参照、Consumer実受領 | #3263/#1124/#2497。Viewが複数でも根拠Subjectは増えない。Graph→Tree/Chartの非単射から書込対象を逆推定しない |
| P0-R：`recent_orders`のProduct SQL/args→Provider | Environment/Provider宣言、selected、**actual invoked binary/instance**、SQL原byte+`:from`、Rowset/Field/Scope/Read Cohort、Function Context、実受領 | #2586/#1251/#951。main[#3350](https://github.com/hat47x/tei-platform/pull/3350)のCapability未選択6→4補正は**選択計算の成果**だけ。隔離PG Reference成功やPlugin selectedはProduct E2の証拠でない |
| P1：CLI`view`／将来MCP／Studioから操作・保存 | 読取命令・`-execute`等の実Variant、`writeFlags`、OSファイル、Provider効果、Session/Tool Sink、独立再Read、現在Grantをそれぞれ別に観測 | #3182/#2515/#1174。read-onlyは業務意味の非変更であり、Named Output／外部転送の不存在を保証しない。MCP入口がない現状は`unsupported` |
| P1：CLI`view`／将来MCP／Studioから操作・保存 | 読取命令・`-execute`等の実Variant、`writeFlags`、OSファイル、Provider効果、Session/Tool Sink、独立再Read、現在Grantをそれぞれ別に観測 | #3182/#2515/#1174。read-onlyは業務意味の非変更であり、Named Output／外部転送の不存在を保証しない。当時のProduct MCP入口は`unsupported`（現在の参照Adapterは§14.22を参照） |
| Handoff／Completion：対象0件のBusiness Procedure | `Targets=[]`、Expected Coverageの根拠、`EmptyJustified`、`HandoffConfirmed`、実Receiver Receipt、Business Effectの実証を区別 | [main統合 #3353](https://github.com/hat47x/tei-platform/pull/3353)/#2386。空集合+Handoff未確認時のCompletionUnverifiedへの限定修正であり、実Receiverの独立Receiptや組織業務完了の資格に流用しない。Caller確認フラグは受信者の独立観測ではない |

**到達順は変更しない**：P0-D/Raw Source ReadとP0-I/実CLI Contextを並走し、その証拠を使用してP0-M三図・CRUDとP0-R一Function実Product Readを並行する。接合P0-CはWorld/Source/Role/Scope/Read Epochが一致したときだけ。P1のCLI/Studio共通Inspectorの**selected Provider＝actual Invoke**試験を次のPlugin-first縦切りとし、MCP/SHO/H3は利用できる入口と完全受領が観測できる場合だけ独立判定する。P0-M／P0-RをMCPや新Markdown Parserの完成待ちにしない。

**判定原則**：存在しないSource、存在するがReaderが読んでいないSource、Requiredを設定していないSource、Requiredだが受領不足のSource、権限で非公開のSource、意味採用されないSourceは互いに異なる。成功を示すのは、用途と範囲を明示したRequiredから**初めて欠ける受渡し辺までを検査した実Witness**であって、ファイル数・JSON正常・Fingerprints一致・旧CI成功のいずれか単独ではない。正式API/Status enum/第二Runner/Source Registry/Host/Proof Storeの追加は行わない。

**この節の証拠上限**：main統合PR・専用限定CIと#3356の公開合成CLIドッグフーディング記録を照合して追加したdocs-onlyの受入順。新Go/CLI/MCP/PG/Studio/SHOの製品E2E、外部H3、生Provider Write/Read、Ownerの正式Meaning受理は**今回NOT RUN**。

<!-- tei-intake-physical-to-meaning-inspector-coverage-20261108 -->
### 14.16 物理DB観測から三視点への受渡しと、Inspectorの実呼出しを別々に完成させる

**実コードで見つかった二つの最初の不足辺（ともにDraft、未統合）**：

- [Workbench #3372](https://github.com/hat47x/tei-platform/pull/3372) は、従来の`physical.SchemaSnapshot`に存在しながら`databaseworkbench.SchemaView`へ転送されていなかった**FK/UNIQUE／CapturedAt／Fingerprint**をread-only Projectionへ追加する。Fake PostgreSQL Catalog→既存`Introspect`→`index.Derived`→Workbenchという実Go経路のテストを含むが、実PG接続ではない。Schemaを含む`QualifiedName`、複合FKの列順、同じ二端点間の複数Relation、Source slice非aliasを維持する。これは**Physical Observationの受渡し成功**であり、業務Key・Function CRUD・Modeler Accepted Relationには自動昇格しない。
- [Studio Inspector #3371](https://github.com/hat47x/tei-platform/pull/3371) は、非nil`ServiceFactory`を受けても従来の直接`operations.InspectSubject`へ逸れる経路を閉じ、Host側`RootServices.Inspection`を選択した場合はそこからのみ取得し、未登録/誤Subject/誤Schema/Effect/Fingerprintを拒否する候補。Factory=nilの旧PoCは維持。**Hostの型付きServiceまでのルーティング**であり、実Plugin Provider B選択→B実Invoke、CLIとStudio二Consumer、Host Grant、実DB Resultの証拠ではない（#1251/#951/#1824）。

**同じ受入Fixtureへ繋ぐ最初の一回**：`public.orders`/`reporting.orders`同名別Schema＋独立した二FKを持つ限定カタログと、明示Sourceで受理済みのData Relation/Function Operationを**別の根拠**として用意する。①物理CatalogのObserved Source/Provider/Principal/CapturedAt/取得Scope、②Workbenchに保持した複合Constraint・観測Revision、③別受理されたData Key/Relation/Function CRUDと未解決候補との差、④三視点Projection上のEdge ID/Relation Role/CRUD Cell Source、⑤CLI/Studio InspectorのRequest・実選択Service・Reply完全受領を、それぞれ独立Expectedで照合する。途中が未接続なら**最初の欠けた辺**で止め、FK=0を業務Relation=0、見えたNodeを更新可能Object、Inspectorが応答したことを実Plugin Invokeとしない。

同時に、CLI JSON契約の部分改良候補[PR #3366](https://github.com/hat47x/tei-platform/pull/3366)（`view`へのWorld/SourceIndex FP追加）と[PR #3370](https://github.com/hat47x/tei-platform/pull/3370)（`requirements.result`の配列ShapeをDiscoveryで明示）は**別の互換性判断**とする。`semanticFingerprint`の用途範囲とWorld Fingerprintを混同せず、未指定Shapeをobjectと推論せず、同じ`v0`でも旧Consumerの実JSON Decodeを要検証（#3345/#3347/#2824）。これらのCI成功はTool Replyが完全配送された証拠ではない。
同時に、CLI JSON契約の後続統合成果[main #3366](https://github.com/hat47x/tei-platform/pull/3366)（`view`へのWorld/SourceIndex FP追加）と[main #3370](https://github.com/hat47x/tei-platform/pull/3370)（`requirements.result`の配列ShapeをDiscoveryで明示）は**別の互換性判断**とする。`semanticFingerprint`の用途範囲とWorld Fingerprintを混同せず、未指定Shapeをobjectと推論せず、同じ`v0`でも旧Consumerの実JSON Decodeを要検証（#3345/#3347/#2824）。これらのCI成功はTool Replyが完全配送された証拠ではない。

### 14.17 「未観測」と「未テストを確定」を分けるCoverageの受入

[Draft #3365](https://github.com/hat47x/tei-platform/pull/3365)のTT-105/106は、実CLI pinned Scenarioの受領済み6 Stepを対象に、**局所観測済みStepの肯定**を保持しつつ、受領目録が部分的なときの未出現Stepを`untestedConfirmed`へ格上げしない限定対照。固定PR HEADの専用Dogfood CI/Healthは成功しているが、実Harness途中切断、全Requirement/Function Coverage、C1、未知Rule T1-Bの達成ではない。Source digest・受領終端・独立Required Step IDがそろわないなら全体Coverageは`unknown`に留める。

この列は#3262のRequired Contextと#1180/#2514の独立Scenario/Expectedの**既存分母**へ接続するだけで、新しいCoverage正本・Rule Registryは作らない。P0-Mの三図/CRUD、P0-RのProduct `recent_orders`、Inspector D1の実Provider選択にそれぞれ**実Attemptと適切なExpectedの組**ができたときのみ、局所Coverageを追加する。参照実装の合成Controlsの個数をProduct Mutation Killや業務完了率へ転換しない。

**この追補のEvidence ceiling**：GitHub上の既存実装差分、担当PR試験、fixed-head CI結果を比較した計画接続。#3372/#3371/#3366/#3370は確認時点未統合で、新たなGo/PG/CLI/Studio/SHO/外部Harnessの製品横断E2E、Owner正式意味受理は**NOT RUN**。#3372の物理Catalog Test・#3365の限定Scenario Controlを、Diagram/CRUD製品合格やR1 E2に加算しない。
**この追補のEvidence ceiling**：GitHub上の既存実装差分、担当PR試験、fixed-head CI結果を比較した計画接続。#3372/#3371は当該節の確認時点未統合（#3366/#3370は後続main統合済み）で、新たなGo/PG/CLI/Studio/SHO/外部Harnessの製品横断E2E、Owner正式意味受理は**NOT RUN**。#3372の物理Catalog Test・#3365の限定Scenario Controlを、Diagram/CRUD製品合格やR1 E2に加算しない。

<!-- tei-intake-projection-proof-selection-discovery-20261108 -->
### 14.18 部分的に分かっている設計を保持する：三視点・CRUDのOpen-world検収

**今回追加する設計判断**：欠けた設計定義があるとき、対象Model全体を空にすることも、欠けた行・関係を「存在しない」と断定することもしない。**観測済みの肯定的事実はSource/Role/Revision付きで保持し、未列挙の関係は用途相対にunknownとする**。一方で、公開・実行・自動編集には必要集合の閉包が成立するまで進めない。これは「すべてを強制Stop」でも「部分知識から全体を推測」でもない。

三視点の[Draft #3263](https://github.com/hat47x/tei-platform/pull/3263)は、Entity 9／Relation 7／Function 4／Business Action 3／Canvas 2・9 occurrenceの合成JSON、既知CRUDのRを残したまま欠けた宣言をunknownにするGo Fixture Auditと破損負例を持つ。これは**正式TEI Sourceから製品Parser/Loader経由でGraph/CRUDを導出した証拠ではない**。当該PRの最新HEADでCIが失敗/取消になっていても、Fixture観測の意味を製品合格へ強めず、最新HEADのJob/統合後mainを別確認する。

| 推論する内容 | 十分な根拠／必要な観測 | 根拠が不足した時の正しい扱い |
| --- | --- | --- |
| Data/Function/Businessの既知Node・Relation・Business Action | 受理できた個々のSource宣言と参照、Read mode、Meaning Role/Version | **既知宣言は維持**。未読込Rootや他分野の全宣言を空とみなさない |
| CRUDのR/C/U/Dセル | 対象FunctionとDataが同一Meaning Contextで宣言したDependency/操作と、その根拠 | 宣言されたRは残す。未列挙セルはunknown。Declared Rを実DB Read Receiptとしない |
| そのFunctionが特定データを「使わない」 | 対象Functionの必要Dependencyが用途相対に完全、Scope/Revisionと否定根拠が一致 | 0件やempty Tableからnegative membershipを導かない |
| 1 Subjectを2 Canvasへ表示 | Semantic Subject ID、Canvas内Occurrence ID、View/選択epoch、Source locator | 表示複製はSubject複製でない。片方を閉じてもSource Delete/業務Deleteにならない |
| 多重Edge／同名Node | Source Relation Identity、向き・端点・Multiplicity、各表示Projectionの対応 | 現製品のEdgeに独立Stable IDが無ければ「ある」と偽装せず不足として報告 |
| Business Task/Procedureの完了 | 受理済業務条件、必要依存、空集合正当性、独立Receiver/Effect観測 | [main #3353](https://github.com/hat47x/tei-platform/pull/3353)のHandoffFlag修正だけでは実Receiver Receiptにならない |

**P0-Mの最小縦断（#1124/#1125/#1126/#3263）**：既存の実TEI Structured Sourceを一件固定し、(1) Source/Loader実Read → (2) Semantic Identity/Role/Relationの既存Queryで確認 → (3) 同じSourceからData/Function/BusinessとCRUDのread-only headless Projection → (4) 元のSource位置への逆参照 → (5) 意図的な未読込Relation／同名Node／二Canvasを加えた差分検査、の順で進める。段階(3)で製品の対応実装がなければ**first missing edge = Source→Graph/CRUD Projection**として停止し、#3263の合成期待値を実装済みReaderと称さない。既存Fixtureは試験入力候補であり、独立Expectedとしての資格は#2514 Owner判断待ち。

**P0-Cの接合基準（#2586/#3262）**：CRUD RのSourceと実Product `order_entry.recent_orders` Query/SQL/args/Provider Rowsetの実際のSource・Function Context・Scope・Read epochを照合する。Query ID同名、Reference PostgreSQL成功、Graph生成だけでは一件の接合にならない。データの一部のみ分かる場合、局所的な肯定Claimは保持してよいが、全件不存在、全体完了、Write eligibilityは推論しない。

### 14.19 Plugin選択の実測を、Inspector実InvocationとVerified BOMへ過大転記しない

[main #3363](https://github.com/hat47x/tei-platform/pull/3363)は既存`Capability.Supports*`を使い、参照Workspaceの6種類の環境Bindingを一括して評価した。公開Fixtureの内訳は**24 Binding／selected 22／missing 2／ambiguous 0**。missingはdevelopment/productionそれぞれの`editor.database_workbench`だが、現製品Validatorは`editor.sql_analysis`だけ能力適合を照合し、`editor.database_workbench`にはKnown値検査のみを適用している。この**参照調査と製品Validationの検査対象差**を無条件の設定欠陥と判定しない。今回の参照工具は診断のOwnerではない。

この結果は[main #3337](https://github.com/hat47x/tei-platform/pull/3337)/[#3350](https://github.com/hat47x/tei-platform/pull/3350)の「12宣言・未選択6→4」という別の問い（宣言Capabilityがどの環境でも選択されない）と分母が違う。**前者24はBinding数、後者12はCapability宣言数**であり、22 selectedを12/12のProvider Conformanceと合算しない。

P1 Inspectorでまず判別するのは、①Contractと対象Operationの宣言、②同Scopeの実Binding選択（複数候補はambiguous）、③CLIとStudio Hostそれぞれが同じPinned Provider実装に到達したこと、④actual Handler/IOのInvoke/Result/Effect、⑤現GrantとConsumer Disclosure、の別々のWitness。Provider B selectedでもactual Aが呼ばれたら出力が同じでも不適格。選択されないPluginをBuild Artifactから物理除外できたかは#1251/#2831側の別テストである。

#3267のVerified Composition BOMはさらに**組合せのexact tuple**（Contract/Provider/Consumer/Target/Source/Build/Test独立Expected）に束縛する。今回の24/22/2一覧からVerified BOM行を生成しない。最小の2 Provider版×2 Consumer版を同じExpectedで実行し、4件それぞれのPASS/FAIL/SKIP/NOT-RUN・actual Artifact/Runtime Invokeを検収するまではCandidateのままにする。参照選択表が多少拡張されても第二Resolver/Validation Authorityは作らない。

### 14.20 CLI Discoveryの応答型と、設計Contextを読むConsumerの契約を合わせる

[#3347](https://github.com/hat47x/tei-platform/issues/3347)から切られた[Draft #3370](https://github.com/hat47x/tei-platform/pull/3370)は、実`requirements`の`result`が**配列**であることを`commands` Discoveryの任意`resultShape: "array"`として明記する狭い実装案である。未指定のCommandは**object確定ではなくunspecified**として扱う。JSONの外Envelope、Command固有result Shape、実Reply bytes、意味的なRequired Closure、Consumer最後までの受領は互いに独立のClaim。
[#3347](https://github.com/hat47x/tei-platform/issues/3347)から切られた[main統合 #3370](https://github.com/hat47x/tei-platform/pull/3370)は、実`requirements`の`result`が**配列**であることを`commands` Discoveryの任意`resultShape: "array"`として明記する狭い実装案である。未指定のCommandは**object確定ではなくunspecified**として扱う。JSONの外Envelope、Command固有result Shape、実Reply bytes、意味的なRequired Closure、Consumer最後までの受領は互いに独立のClaim。

| 圧力試験 | Consumerがすべきこと | 禁止する判断 |
| --- | --- | --- |
| `requirements`で`result: []` | 実Command/mode/Schemaと、検証したDiscovery shapeに従って配列と解釈 | 空配列=世界にRequirementがない、JSON失敗 |
| `validate.diagnostics`のラップ | 現v0契約の形を保持し、互換変更かv1移行かOwnerが決める | 受信側の独自平坦化で診断件数・出典を破損 |
| `model catalog`の組込定義混在 | builtin/user-declaredを区別できる既存欄・Source参照を照合 | builtinの件数を業務Model完全性とみなす |
| `view`のnamespace fingerprint | namespace使用範囲とWorld/Index Scopeを別に記録 | 文字列不一致だけでstale、出力成功だけでWorld一致 |
| JSON受信の成功と11 CLI Replies | 生byte/取得mode/Response Shape/Requiredの積み重ねを比較 | HTTP/Tool Deliveryが途中切断していてもcomplete |

#3370の`resultShape`は、**実CLI追加Testとexact HEAD CIが成功し、Ownerがv0互換を認めた場合のみ**現行製品契約として扱う。提案中のoptional Hintを、CLI実行やMCP実装、Context完全性の証拠へ昇格しない。#3354の11 Reply/32 Controlsは継続利用できるが、Discoveryが返すShapeとConsumerの実Read/受領にずれがあればQualified Test Generationは保留する。
#3370の`resultShape`はmainのCLI Discoveryに統合済み。ただしoptional Hintを個別Commandの実Reply／MCP実装／Context完全性の証拠に昇格しない。v0の受け手で実Decodeを再確認する。#3354の11 Reply/32 Controlsは継続利用できるが、Discoveryが返すShapeとConsumerの実Read/受領にずれがあればQualified Test Generationは保留する。

### 14.21 次の一件に絞った実装・検収引渡し

対象は新規全機能の一括実装ではなく**既存一Structured Functionで、最初に欠ける受渡し辺を計測すること**。着手順は以下とし、既存OwnerのIssue/Fixture/SSOTを利用する。

1. **Context Reader（#3262）**：main #3354の11 Repliesと3 Rule独立Requiredを基点に、#3370の`requirements`配列が実Consumerで誤欠落にならないか（または未統合として保留）を実CLIで再検査。unknownとfalse-missingを別カウント。
2. **三視点（#3263/#1124）**：同一Sourceの観測済みData/Function/Business/CRUDをRead-onlyで照合。合成Fixtureではなく実Parser/Loader→Graph/CRUDへの未接続Edgeを明示し、Unknown Cellでも既知CRUD Rを失わない。
3. **実Provider（#2586）**：別Reference SQLではなくProduct `recent_orders`の実Byte/params/Environment/Read Scope→Rowset→Function Contextに到達したかを判別。到達していなければUnsupported/Not-runを返す。
4. **Plugin Inspector（#1251）**：#3363のBinding参照表の限界を保ったまま、CLI/Studioの同一Provider実Invokeに対するselected B/actual A負例を実行。BOMのverifiedへはまだ昇格しない。
5. **Cross Consumer（#2516/#2509）**：同Source/Role/World Scopeと同Consumer受領の範囲でP0-Cを構成。MCP入口がない時点ではCLIを検証入口とし、将来MCP/SHO/AI HostへClaimだけ移送しない。

試験結果の対人表示は、**何が分かったか→何が分からないか→使ってよい用途→最初のMissing Edge→次に必要なProbe**の順を推奨する。既知情報を消さず、ただし未資格な使用を進めない。既存の#1180/#2514のScenario/独立Expected、#1163のEvidence、#1119のGateに属し、新統一Test Engine/BOM Authority/Graph Storeは設けない。

**今回のEvidence ceiling**：この§14.18〜14.21はmain #3353/#3354/#3363とOpen Draft #3263/#3370、関連Issueの限定観測に基づくdocs-only追補。合成FixtureのGo Test、実Provider/CLI/Studioの新Call、Cross-view Product E2E、独立Oracle・Owner業務意味の受理は今回NOT RUN。開いているDraftをmerge済みと扱わず、各exact HEADのCIとmainの互換を別検証する。
<!-- tei-intake-currentmain-mcp-source-import-sho-rea-20261108 -->
## 14. 現行mainの設計取込・実Consumer接続に必要な最小資格（2026-11-08）

**採用範囲と正本**：旧[設計取込Draft #3355](https://github.com/hat47x/tei-platform/pull/3355) §14.1〜14.21の成熟内容を、現行mainで成立した実装と突き合わせて**最短の受入順**に凝縮する。詳細履歴を再挿入しない。TEIの既存Source/Reference、Semantic Model、Function Context、Plugin Contract、Host/Consumer、#1180 Scenario、#2514独立Expectedを再利用する。**Rawの所在、Structural Candidate、Ownerが受理したMeaning、Build/Hostでの現在実行資格、Tool/保存後の実効果**を異なるClaimとして保持し、第二Meaning Store・Reader Registry・Resolver・Host・Test Runner・Policy Engineを作らない。

### 14.1 成立した実観測と、その厳密な上限

| 現行mainの根拠 | 成立した範囲／禁止する推論 |
| --- | --- |
| [#3354](https://github.com/hat47x/tei-platform/pull/3354) Design Context Gate | 同一実CLIの**11 read-only Reply**、公開3 Validation RuleとFocused Source/Relation、32合成Consumer対照が成立。全Data/Function/Business Required閉包、全Test Coverage、T1-B未知Rule発見、実外部Tool配送は未実証。 |
| [#3403](https://github.com/hat47x/tei-platform/pull/3403) MCP参照Adapter＋[#3439](https://github.com/hat47x/tei-platform/pull/3439) ADR-0048 | 現在は**MCPのread-only 4 Toolの参照実入口がある**。旧「MCP入口なし」は#3356以前の歴史的観測。ADRはCLI/MCP/API/Web/Desktopが**共通Application APIを呼ぶ**方針を採用。全Transportの同値・製品MCP Host・現認可・外部Harness完全受領は未成立。 |
| [#3458](https://github.com/hat47x/tei-platform/pull/3458) CLI↔MCP `validate` | 最上位診断/エラー文字列/意味エラーの成否を共通投影に統一し、実CLIとAdapterで局所対照。残る`catalog/inspect/trace`や異版・部分配送・外部Grantを全件同値と扱わない。 |
| [#3366](https://github.com/hat47x/tei-platform/pull/3366)・[#3370](https://github.com/hat47x/tei-platform/pull/3370) | `view`にWorld/Source Index Fingerprint、`requirements.result`の**array shape**をDiscoveryへ追加。Application範囲の`semanticFingerprint`とWorld全体を比較しない。`resultShape`未指定をobject確定へ変換しない。旧ConsumerのJSON解釈は別検証（#3345/#3347/#2824）。 |
| [#3477](https://github.com/hat47x/tei-platform/pull/3477) 同一Workspace Source-only失効 | Canonical Worldが同じでも原文だけ変わる場合、実CLI/Source Indexの版ずれを限定検出。ただし**importされた別Provider原文**はConsumer Indexの二指紋だけでは監視できない。[Draft #3479](https://github.com/hat47x/tei-platform/pull/3479)の独立負例は未統合。A→B→A履歴、複数Sourceの同時Snapshot、現在Grantを証明しない。 |
| [#3372](https://github.com/hat47x/tei-platform/pull/3372) Workbench Draft＋[#3371](https://github.com/hat47x/tei-platform/pull/3371) Inspector Draft | 前者は物理Catalogの複合FK/UNIQUE/Index・CapturedAtを**構造観測として**保持する候補。後者はStudioのHost選択Inspection Serviceへの強制Routing候補。いずれも**現main製品E2E完成ではない**。物理FK→業務Relation/CRUD自動採用、Service到達→selected Pluginの実Provider呼出しは飛躍。 |

### 14.2 最初の一Subject・一Revision・一Attemptで測る受入順

| 順位 | 同じ証拠に束縛する実作業と負例 | Owner／停止条件 |
| --- | --- | --- |
| **P0-D Raw/Source** | 一般Markdown・未分類Raw Item・旧`*.tei`・TEI Authoring候補`*.tei.md`・SQL・外部リバースEvidenceを**元byte/Location/Revision/Reader資格**付きで保持。管理Inventoryにあるが`readByLoader=false`のMarkdownを「存在しない」と表示しない。 | #3346/#2621/#2823。原資料の読取とParsed Role/Accepted Meaningは別。外部REA等のReverse解析はPlugin由来の**Observation→Candidate**まで、業務意味はOwner受理が必要。正式`*.tei.md` Readerは未完了。 |
| **P0-I Scope相対のDesign Context** | `Subject/用途/必要Rule/Relation/Function/Source/Actor/Scope`を独立Requiredで固定。CLIとMCP 4操作の共通意味・Raw Reply/Mode/Schema/各FP・Source Range・受信終端を確認。さらに**import先Provider Sourceの原byte/位置/改訂**をConsumerのWorld/Indexとは別に照合。 | #3262/#2514/#3479/#3420。wrong-mode、未読込、permission-denied、部分配送、Scope違いをnot-found/zero/completeに縮約しない。MCP参照実装の成功から外部Harnessの完遂を主張しない。 |
| **P0-M 三視点・標準表現** | 同一Accepted Data/Function/Business Sourceから三図とCRUD、Functionに束縛されたForm/Tableをread-onlyで投影。物理FK・UNIQUE・Index・ログ関係は**別色の観測候補**に留め、同名別Subject、二Canvas occurrence、多重有向辺、部分CRUDの既知Rと未知セル、Edge/CellのSource逆引きを保持。 | #1124/#1125/#1126/#3263/#3372/#2507。physical PK≠業務Key、同名Node≠同一Entity、描画できた≠実更新可能、Source未列挙≠Relationなし。三図の実TEI Loader→Consumer E2Eは未受入。 |
| **P0-R 実Function Read** | `order_entry.recent_orders`のFunction→**実際に選んだQueryとSQL原byte+bind `:from`**→選択Instance/Plugin/physical Provider**実Invoke**→Rowset/Field Presence/Scope/Cohort→Function Data Contextを同一Attemptで比較。 | #2586/#2611/#1251/#951。Isolation PG Reference・DB Capability selected・Schema投影・合成ResultだけでProduct E2をPASSにしない。複数Aliasに曖昧な選択があれば拒否。 |
| **P0-C Crossview接合** | P0-MとP0-Rの**Source/Meaning Revision/Subject/Occurrence/Function/Scope/Read Epoch/Consumer Disclosure**が比較可能な部分だけ接合。Provider Row1件と画面上Node1個のIdentityを無根拠に同一化しない。 | #3262/#2507/#2516/#2582。同じWorld Fingerprintだけで外部Provider Source変更や現在権限を承認しない。旧Receiptの再読取≠業務Recordの現在値再読取。 |
| **P1 Inspector・編集／SHO** | 同じPinned Tooling ContractをCLIとStudioの**別の実Call Site**で使い、選択B→実呼出Aを結果同値でも拒否。SHOではEditorのSource byte-span、差分候補/明示承認、Working Copy実書込み/別Open再読取、Owner/Source Revisionを独立に検証。 | #1251/#1824/#1174、SHO [Draft #25](https://github.com/hat47x/sho-composer/pull/25)。SHO G2-W1は**別名Working Copyの限定試験**。本番Writer、原子的Publish、A→B→A検出、保存後Source資格、TEI意味採用・SUIとの連携は別受入。 |
| **P2 他Domain／複数Transport** | 原資料のRaw保管と、ItemのTask/Action/Event等の**複数Role**、Canvas上の表示Occurrence、SHO本文の位置、実Execution/Event/Receiptを分離。異DomainのSource→Candidate→受理→独立Consumerを再利用検証する。 | #2619/#2620/#2516/#1180。SUI探索からTEI Meaningへの自動昇格なし。SEI判断・Host実EffectとTEIモデルの関係はProposal/Grant/Outcomeで別途検証。 |

**判別に必要な独立負例を新Case番号なしで渡す**：同一World/別Provider raw改訂（#3479）、管理ファイルだがLoader未読込（#3346）、正しいRequiredが一件欠けた正常JSON（#3354）、同名別Schema/二つのFKで物理Relationから業務CRUDを過大合成（#3372）、選択B/実Invoker A（#1251）、部分Scenario目録から未試験を確定（#3365）、CLI/MCP `validate`の成否分岐（#3458）、Working Copyの同bytes異FileとA→B→A（SHO #25）。**#1180のScenario正本と#2514独立Expectedの既存Ownerにのみ試験採否を返す**。

**最短の次の実行**：P0-DとP0-Iを並列、P0-MとP0-Rも並列とし、**最初に不足する接続辺**（Source/Provider/Tool/Consumer）を1つずつ閉じる。P0-Cは先行する両方の実証が揃った後だけ。外部Parser、全UI、全MCP Tool、分散SEI、BOM完全組合せ、Generated Runtime Self-build完成をP0-Rの前提に増やさない。正式Owner Meaningと現在Host Grantは各々別Claim。これは**現行main根拠を整理したdocs-only計画**であり、新Go/実DB/Studio/SHO/外部H3実行・本番認可・製品E2E・Owner正式受理は**今回NOT RUN**。
<!-- tei-dogfood-t1-new-test-20261107 -->
## 13. T1に進むための最小実証：未カバー設計義務から新しいScenario負例を作る（2026-11-07）

### 確認したT0の到達点と、T1の非同一性

[#3264](https://github.com/hat47x/tei-platform/pull/3264)、[#3266](https://github.com/hat47x/tei-platform/pull/3266)、[#3268](https://github.com/hat47x/tei-platform/pull/3268)はmain統合済み。main exact SHA 69a2996187852a036057b7155d6e847527b67346 の[Push CI #42359610226](https://github.com/hat47x/tei-platform/actions/runs/42359610226)は completed/success。同一checkoutで、9件のread-only CLI、Skill静的14件、既存6 Stepの生成済みpinned実CLI、4件の実CLI拒否・2件の独立義務負例を照合した。Go文Coverageは一つの選択テストに対するC0相当10.1%、C1は未計測。これは**限定T0の実績**であり、全設計取得・新規AIテスト生成の成功ではない。

**T1の新しい合格条件**は、Issueと設計から未カバー義務を特定→独立Expectedを先に別担当で固定→許可されたSource ContextだけでAIが候補を提案→Scenario候補のレビュー→既存の生成器でpinned CLIを生成・実行→独立判別・未カバー差分を示すこと。既存の固定Step再実行や、[#2901](https://github.com/hat47x/tei-platform/pull/2901)で実証した既知Candidateの直接実行だけではこの合格条件を満たさない。

### 最小実例：行番号の正数制約について「正常は検証済、ゼロの拒否は未実証」

- 対象は公開合成の sales.order_line.line_number_positive。既存の6 Step Scenarioは、行番号1の正常を確認し、数量0による拒否は別のRuleで確認する。行番号0による業務拒否の実行は既存T0には含まれていない。
- P-1aでIssue・Ruleと元Source、実Loader/Parser、Role/Operator Pin、対象Source revisionを読取る。取得されなかったRule・未読込のSource・非公開対象はunknownとし、要求0件と扱わない。read-only Skillの説明文だけでSource closure completeとは判定しない（Owner [#3262](https://github.com/hat47x/tei-platform/issues/3262)）。
- 独立Expectedを作成担当が事前に固定する：数量は正で数量Rule=satisfied、行番号0なので行番号正数Rule=not-satisfied、Relation Keyは重複せず一意Rule=satisfied。このPropertyは公開合成Referenceの有限範囲であり、業務意味のOwner受理ではない。
- 候補生成担当AIへは、実取得できた設計Context・未カバーの義務・合法なBaselineだけを渡す。Expected/Mutant holdoutや実Evaluator出力を与えず、新規FixtureおよびScenario候補と「なぜその値・Ruleを選んだか」を生成する。AIがToolを呼んだことは実ログで証明し、人間が作った場合はhuman-authoredと記録する。
- Candidateは受理済みDriver Scenario SSOTを上書きせず、[#1180](https://github.com/hat47x/tei-platform/issues/1180)の verify → generate → check → 実pinned argv で検査。Case中の自己申告Expectedを独立Expectedの代わりにしない。採否後だけScenario ID/Revisionを固定してCLI/Webを再生成。
- 実CLIでは業務拒否と技術エラー、Rule別Resultと独立Expected、stdout/stderr/exit、実Binary・Source/Fixture digest、Tool replyの完全受領を別Witnessとする。Host/Provider/Consumer/Current Grantの合格には昇格しない。

### 判別用の最小Case（新規テストSSOTを作らない）

| ID | 注入と照合 | 拒否する誤った合格 |
| --- | --- | --- |
| TG-01 | 行番号0・数量正・Key一意の新Candidate。実CLIでRule別に独立Expectedと比較 | 単にValidation全体がfailedなら正しいRuleを検出したとみなす |
| TG-02 | 当該新Candidateを採用候補集合から除外 | Scenario実行成功を未カバー義務の消滅とみなす |
| TG-03 | 当該Ruleだけ常時satisfiedにする既知Mutant、Expectedのみ反転させるCandidateも対照 | AI生成Expectedの自己整合、またはテストを壊すだけで独立Mutant Killと宣言 |
| TG-04 | Source/Operator Pinを変える、またはA→B→Aで元Byteに戻す | 同じScenario JSON・同じ末尾Byteから旧Evidenceを自動復活 |
| TG-05 | 対象Rule/Sourceが未Load、Tool Replyが途中切断、別Snapshot pageが混在 | 未発見＝不存在、Tool exit0＝完全受領、部分Scope＝全Scope |
| TG-06 | Quantity分岐だけでなく行番号の正負を実行 | 実Branch Coverage計測なしにGo C1の網羅率を宣言 |

「新Caseを増やした」と認めるのは**対象の未カバー義務に紐付く新しい入力差分と、旧Suiteでは区別できなかった誤りを独立Expectedで判別した場合**に限定する。Productコードに意図的なMutationを入れる実験は[#2514](https://github.com/hat47x/tei-platform/issues/2514)の隔離手順を適用し、Mutantをmainへmergeしない。テスト手法・パターンの比較は[Draft #3223](https://github.com/hat47x/tei-platform/pull/3223)に委譲する。

### 成果物と資格の分離

一つのCaseの証拠票は、Issue Requirement/Source exact revision、Requiredと読めた集合・不明集合、未カバーObligation、AI/人間のCandidate作成者とPrompt/Input Scope、Ownerレビュー、独立Expectedの固定根拠、Scenario/Fixture/Artifact Lock、実CLI Invocation/Exit/Result、Known Mutant検出、残るC0/C1/機能/NFR/Host/Consumer未実施を並記する。これは**既存[#2514](https://github.com/hat47x/tei-platform/issues/2514)／[#1163](https://github.com/hat47x/tei-platform/issues/1163)の検証・Evidenceへの受渡し形式**であり、新しい中央Oracle/Registry/Runner/Hostの導入ではない。

**最初の実装順**：① #3262で当該Ruleの実Source/Required Closureを照合→② 候補1件＋誤期待/未Loadの負例→③ #1180の実pinned CLIで実行・独立Expected/Mutant対照→④ 既存Suiteに採択するかOwnerが判断→⑤ #2018で人手手作業B0とAI+CLI/Skill B1の指示数・誤合格・費用・追加判別力を比較。実H2/H3 Harnessのモデル・Tool受領差は[#2509](https://github.com/hat47x/tei-platform/issues/2509)/TAI #168で別途測定する。

**Evidence ceiling**：本節は既存mainのT0実証を反映した、T1の具体的受入計画。TG-01〜06の新規試験、AIからの新Candidate、実H2/H3、C1、Web/実DB/Provider、Owner正式意味受理は**NOT RUN**。G1/G2業務一往復とG4 TEI Self-Buildに新しいHard依存を増やさない。
1. **Context Reader（#3262）**：main #3354の11 Repliesと3 Rule独立Requiredを基点に、#3370の`requirements`配列が実Consumerで誤欠落にならないかを実CLIで再検査。unknownとfalse-missingを別カウント。
2. **三視点（#3263/#1124）**：同一Sourceの観測済みData/Function/Business/CRUDをRead-onlyで照合。合成Fixtureではなく実Parser/Loader→Graph/CRUDへの未接続Edgeを明示し、Unknown Cellでも既知CRUD Rを失わない。
3. **実Provider（#2586）**：別Reference SQLではなくProduct `recent_orders`の実Byte/params/Environment/Read Scope→Rowset→Function Contextに到達したかを判別。到達していなければUnsupported/Not-runを返す。
4. **Plugin Inspector（#1251）**：#3363のBinding参照表の限界を保ったまま、CLI/Studioの同一Provider実Invokeに対するselected B/actual A負例を実行。BOMのverifiedへはまだ昇格しない。
5. **Cross Consumer（#2516/#2509）**：同Source/Role/World Scopeと同Consumer受領の範囲でP0-Cを構成。参照MCP Adapter #3403がある現状でもCLIを根拠の基線とし、実Tool delivery／外部Harness／SHO／AI HostへのClaimを無根拠に移送しない。

**今回のEvidence ceiling**：この§14.18〜14.21はmain #3353/#3354/#3363とOpen Draft #3263とmain統合 #3370、関連Issueの限定観測に基づくdocs-only追補。合成FixtureのGo Test、実Provider/CLI/Studioの新Call、Cross-view Product E2E、独立Oracle・Owner業務意味の受理は今回NOT RUN。開いているDraftをmerge済みと扱わず、各exact HEADのCIとmainの互換を別検証する。

<!-- tei-intake-rebaseline-imported-source-mcp-crossboundary-20261108 -->
### 14.22 現行mainへの再基準化：CLI・MCPの実到達を新しい証拠に更新

旧§14.15の「MCP入口なし」は[#3356](https://github.com/hat47x/tei-platform/pull/3356)で実測した**その時点のCLIとGo Sourceの範囲**である。後続で[main #3403](https://github.com/hat47x/tei-platform/pull/3403)は既存Operationを用いる独立の**read-only MCP参照Adapter**を提供した。これは`cmd/tei`の全製品MCP公開、外部Harness H3、Trusted Hostでの実Grantを意味しない。4 Tool（model catalog/inspect/trace/validate）の同一`reference/workspace`でCLI/MCPの選択フィールドは局所的に一致し、write/accept/deploy/grant/executeは公開していない。従って現状は「MCP全経路が無い」でも「実外部MCP Consumer完成」でもない。

同じ期間に[main #3366](https://github.com/hat47x/tei-platform/pull/3366)は`view -format json`へWorld/SourceIndex Fingerprintを追加し、[main #3370](https://github.com/hat47x/tei-platform/pull/3370)は`requirements.result`の配列を`commands` Discoveryの任意`resultShape=array`で広告した。一方、[Open #3469](https://github.com/hat47x/tei-platform/pull/3469)のSource Index空参照`null→[]`は未統合の局所提案である。未指定Shapeはobjectと断定せず、`null`／空集合／未取得／対象外／非公開をConsumer独自の共通置換で混同しない。

| 観測境界 | 現時点の成果 | 残る実証・停止条件 |
| --- | --- | --- |
| CLI Design Read | main #3354の11実Reply/32合成対照、#3366の同Scope比較可能FP、#3370の配列形状広告 | Scope相対Required、実Replyの`command/mode/args`、Source意味閉包、同一Snapshotは別 |
| MCP Reference Adapter | main #3403の4 read-only Toolと限定CLI同値 | 実Host/外部HarnessのRequest/Reply終端、Scope/Grant/Disclosure/秘密開示はNOT RUN |
| Typed APIの変更・実行 | [ADR-0048／#3422](https://github.com/hat47x/tei-platform/issues/3422)でCLI/MCP/HTTP/IPC共通境界を検証対象にする | read-only Tool一致からChange Acceptance、Command Receipt、Host認可を自動公開しない |

<!-- tei3483-validate-cli-mcp-parity-specific-20261108 -->
**CLI/MCPで何が一致したか**：[main統合 #3458](https://github.com/hat47x/tei-platform/pull/3458)は`validate`の実CLI JSONを共通`WorkspaceValidationReport`から投影し、MCP参照Adapterでも同じ**最上位のdiagnostics、World/Source Index Fingerprint、文字列error.code、意味不成立の`ok:false/isError:true`**を限定試験した。正常・Load失敗・重複宣言の三系統が対象で、旧「MCPはValidate失敗も成功のように返す」状態はこの範囲で改善済み。ただし他3 Toolの全Body同値、SDKの互換、外部HarnessでのReply End/Grant、HTTP/Desktop Client Reactionには一般化しない。

第一の製品縦断ではCLIと参照MCPを**同一実Source/Role/Revisionの二つのRead Consumer**として比較できる。ただし出力Bodyが等しいだけではTool配送完全性・秘匿・実Provider接続を証明しない。MCP採用はP0-M／P0-Rの前提にしない。

### 14.23 取込Providerの原文変更が、Consumer二指紋から見えない反例

[main #3477](https://github.com/hat47x/tei-platform/pull/3477)では、**同一Workspace内**のSource-only変更（`validation.tei`末尾改行のみ）に対して、World FPが不変でもSource Index FPの差によって古いDesign Context→Scenario引渡しを拒否する限定実Go/CLI経路が統合された。これは「二指紋で外部Sourceも検出できる」ことの証明ではない。

[main統合 #3479](https://github.com/hat47x/tei-platform/pull/3479)（旧Draft #3386はclosed/unmerged）は、`workspace.Load`でimportする**別ProviderのRaw Source**だけを改版した場合、ConsumerのWorld／Semantic Digest／Source Index Artifact・Reference・ModelRevisionが不変になり得る一方、Provider Raw SHAと`LocateImportedSource`の現行Fingerprintは変わる、という再現試験を新たに提案した。現行`BuildSourceIndexFromLoad`の`ErrImportsNotBound`も、Consumer IndexがProvider全入力を覆わないことの区別に使う。**同PRの固定HEAD Health #42474407926はcompleted/success**。ただし実外部Import Consumerへの統合Source鮮度通知、原子的Nested Load、実BOM／Host資格は未実装・未受理。

| 外部Referenceの変化 | Context/意味Claim | 引用・再利用の資格 |
| --- | --- | --- |
| 同一Workspace内Rawのみ改版 | main #3477の同一Scope Source Indexでは失効を検知した限定例 | 古いContextを拒否。A→B→Aで旧Hash復帰しても中間履歴／現在Grantは未証明 |
| Imported Provider Rawだけ改版・Consumer二指紋不変 | Consumer側のFP一致はMeaning不変の限定根拠にしかならない | 必要なProvider occurrence/実Read Digest/Import mappingを独立に確認。現在のSource引用・合成Bundle/Runnable Claimに旧証拠を流用しない |
| Provider未取得／offline／権限拒否／部分read | 既知の過去観測・既受理意味の履歴まで自動消去はしない | 現在のSource fresh、現在のProvider使用・Build/Runtime admission、公開資格はunknown/保留。秘匿Subjectの存在や件数も漏らさない |
| 別Source版で同じMeaningに解釈された | Semantic EqualとSource Occurrence Equalは別 | 原文引用とSHO文書Anchor、実Context、BOM各Tupleの根拠を個別再検証。必要な範囲のみ失効 |

**既存#3262/#2600/#1163/#1251/#3267へ返す最小Expected**：Imported Provider Rawの末尾改行差、同名異byte、Source移動、Source A→B→A、Required Provider不達、同一Sourceから複数Consumerを固定し、`Consumer World/Index`、`Provider Raw/LocateImportedSource`、`actual loaded/parsed/used`、`independent Required`、`output/receipt`の不一致を別票にする。新たな中央Registryや万能なSource FPを導入しない。Source-only driftにより全Artifactを常に再ビルドする案も、Digest一致だけで過去Claimを自動復活する案も採用しない。

### 14.24 実コードで特定できた3つの異なる「最後の未接続辺」

1. **三視点の可逆同定**：Draft [#3263](https://github.com/hat47x/tei-platform/pull/3263)は合成Graphを実`internal/modelref.Graph/Validate/Diff`へ渡す局所Go試験に進んだが、現`modelref.Edge`は独立`EdgeID`が無く、同端点・同型の2本から元のSource Relationを一意逆参照できない。Diffによる欠落検出≠書戻し対象の決定。新Core IDを即追加せず、既存Graph/Relation identityの別経路を#1124/#2497で比較する。
2. **Inspectorの実呼出**：Draft [#3371](https://github.com/hat47x/tei-platform/pull/3371)はStudio Host選択`RootServices.Inspection`へ到達させる候補だが、CLIの直結`inspectWorkspaceJSON`、selected Plugin Providerの実Composition、CLI/Studio同一Pinned Providerのactual Invokeが残る。[main #3435](https://github.com/hat47x/tei-platform/pull/3435)／[#3446](https://github.com/hat47x/tei-platform/pull/3446)の依存・呼出し箇所の静的調査では`servicehost`の非試験importerや`NewSelectedServiceCarrierInvoker`実組立てが0。**接続されていない構成**と**既存Service Carrier部品がない**ことを混同しない。
3. **配備ExecutorのBinding実消費**：[main #3468](https://github.com/hat47x/tei-platform/pull/3468)／[#3474](https://github.com/hat47x/tei-platform/pull/3474)の静的調査では、環境`deployment-executor` Bindingは検証・実行計画までで、非試験の`routing.Router`組立てやBindingからExecutorを解決して実Executeへ進む製品経路は観測されない。参照実装の直指定Capabilityでの実行は、そのBinding選択の実利用資格と別。ただしIntentに応じ外部Hostへ委任する設計かはOwner判断であり、直ちに欠陥とはしない。

これらは同じ「Plugin-first不足」でも実装Owner・負例が異なる。先にD1 Inspector一Operationの**selected B→actual A**拒否を実試験し、別途Graphの元Relation同定と配備Executor実Host／Scopeの接続を計測する。三件を同じDemoやCI Greenから一括で合格させない。認証方式は[Issue #3412](https://github.com/hat47x/tei-platform/issues/3412)のPlugin適合／Host認証に委譲し、Provider選択を認証／業務許可の取得に置換しない。

### 14.25 SUI／TEI／SEI／SHOの境界を設計取込の受入に接続する

[SUI情報統合 #3401](https://github.com/hat47x/sui-sensemaking/issues/3401)および[意味形成 #3400](https://github.com/hat47x/sui-sensemaking/issues/3400)は、未整理Raw、複数Sourceの対象同定**候補**、矛盾・違和感・仮説、Viewの変化をまず保存し、早期に確定させない製品方向を具体化している。TEI側は**観測資料→Structural Candidate→Owner Accepted Meaning→Function/Rule/Action候補**の既存境界を尊重し、SUIの配置／クラスタ／同名Entityを業務同一性やTEIのAccepted Relationへ自動昇格しない。SUIの製品価値の採用権限はSUI側ADRに残す。

そのうえでTEIのOntology/REA Role候補（Resource/Event/Agentや業務Relation）を使う場合でも、外部RDBのPK/FK/時点観測（#3372）はPhysical Observationであり、Business Event・経済的意味・代理権限ではない。受理済みRoleと条件がある部分だけ、TEI標準Data/Function/Businessと実Read/Scenarioの候補へ接続する。**逆設計書を出力できたこと自体は業務意味受理でも実DB移行成功でもない**。

意思決定や予測の提案はSEI等の外部主体の責務とし、TEIから引き渡すのはSource/Role/Scope/Revision/Uncertainty/Allowed Actionの型付き根拠まで。実Operationは現在のHost/Provider/EKI等の権限・Idempotency/Receiptに従う。SHOの文章・Diagram引用OccurrenceにはSource版/現在の開示/保存後Readを保持し、保存済文書の意味をTEIが無断更新しない。SUI→TEI→意思決定→実Effect→新Observationの一往復は提案の検証軸であり、現行の製品E2E合格ではない。

<!-- tei3483-sho-g2w1-workingcopy-evidence-20261108 -->
**SHO編集とTEI Meaningの受入を分ける独立Writer境界**：[SHO Draft #25](https://github.com/hat47x/sho-composer/pull/25)では、G1b Reader/G2-Pの固定Source byte spanとSHAを利用し、**別名のWorking Copy**へ実書込み→close→別FD再Open→独立Expectedによるbyte照合をUbuntu/Windowsで限定実証した。移動後に同bytesの別ファイルへ置換された場合のSource File Identity差と、出力を別Open前に改変する負例は検出可能な範囲がある。一方、同一File内A→B→Aは最終SHA/FD Identityが一致して**中間改訂を証明できない**。これは正式Editor Save/atomic publish/fsync/CAS/Grant/Source History、TEI Accepted Meaning更新、二Consumerの保存後実Readまでの資格ではない。P1 Writer実証は#25のOwnerに残し、TEI P0-DのSource Location/byte、P0-Cの引用Revision/Scopeの再照合と必要なときだけ接続する。SUIのRaw ItemやCanvas Occurrenceと文書Spanを同じIdentityとして黙って扱わない。

**判別する一件**：同名だが異なる対象がSUIに2件、関係候補が複数、外部RDBに同端点を持つ2 FK/Relation、TEI Meaningは片方だけ受理済みというFixture。TEI三視点/CRUDでは既知肯定だけを示し、未受理Role・多重Edgeをunknown/Source参照付きで残す。SEIの提案と実Action/Host Receiptの差を保ち、SHOへ出すときに引用と情報損失を明示する。#1180/#2514の独立Expectedを通すまで実行資格を与えない。

### 14.26 直近の検収順・止まる場所・証拠上限（最新版）

| 順 | 実対象 | 当面のDone条件 | 停止線・Owner |
| --- | --- | --- | --- |
| C0 | main #3354/#3477 + #3366/#3370から11 CLI ContextとSource-only失効、参照MCP #3403で同一Read Scopeを照合 | 同一Workspace/Mode/Requiredの限定KnownとFalse-Missingを正確に分類 | Import ProviderのSource-only driftは#3479/#3262へ別資格。外部Tool配送・T1-B・全C1は未合格 |
| S0 | 既存Structured Source→実ModelRef/Graph→三図/CRUDとSource locator | 同一Sourceで既知CRUD R保持、Edge identityとunknownの正直な表示。最初の未接続Edgeを実コードで特定 | #1124/#3263/#2497。合成Fixture/ModelRef Go TestをProduct Graph/CRUD E2Eにしない |
| R0 | Product `order_entry.recent_orders` Function→Query/SQL bytes/args→Provider Read→Data Context | 別Reference Queryではなく製品同一Attemptの実RowsetとScope・粒度 | #2586/#2506。実Provider未接続ならNOT RUN |
| P0 | CLI/Studioが同ScopeでPinned Inspector Providerを実Invoke | B selected→A actualの負例拒否、Host/Scope/実Handler/Resultの一致 | #1251/#951/#3371。Studio Host Service経由だけでConformanceを認めない |
| X0 | 上記の資格済み結果だけを2 Consumerと検証済みBOM候補へ接続 | 必要なSource/Plugin/Build/Test/Consumerのexact tupleと独立Expected | #2514/#1180/#3267/#2516。Main G0〜G4のGateは新設・変更しない |

**受領・表示契約**は「分かったこと／unknownの理由／許可された用途／first missing edge／次のProbe／引用元Version」の順。C0/S0/R0/P0は並行実験が可能だが、X0で同一Source/World/Role/Scope/Read Cohort/実Consumerの関係が成立した部分以外を一括PASSにしない。Open Issues/Draftsを統合実装とみなさない。現在はDesign Context一部/CLI・MCP参照/Go型試験/物理Workbench Candidateに有限の証拠があり、実Modeler三図/CRUD、実Product Function Read、CLI/Studio同一Plugin、二Target Verified BOM、Owner正式受理は未資格。

**今回の変更の資格**：本節は2026-11-08時点の現行main/既存Issue・PRの新事実を、以前の§14.1〜14.21の上に付加する**計画文書**。本作業自体は新しいGo/PG/Studio/MCP/SHO/外部Host H3/Owner試験を実施していない。実Go TestやCLI/HTTP/CIの成功は各該当PRのexact HEADと既存Ownerの範囲に限定し、別系統の成果を加算しない。旧Draft #3355を後継へ移す場合、その差分/PR状態と新CIを別に確認する。

<!-- tei-intake-legacy-decision-role-proof-20261108 -->
### 14.27 REA移行で比較する三つの世界を、同じ「現行仕様」に畳まない

[REA外部逆解析Owner #3394](https://github.com/hat47x/tei-platform/issues/3394)と横断計画#2667の成熟判断を受け、設計取込から移行の比較票へ引き渡すのは**Legacy Observed Actual／Owner Accepted Desired／Target Observed Actual**の三つの別世界とする。さらに、LegacyやTargetを観測するためのRaw Source/REA Evidence・TEIのStructural Candidate・SHO文書Occurrenceを別レイヤーとする。REAの出力を`*.tei.md`へ改名するだけではTEI正式Sourceにならず、Legacyの実動作（バグ・一時的運用・旧仕様を含み得る）をDesiredへ自動昇格しない。

| 比較対象 | 必要なSource／観測／判断 | 進めてよいことと停止条件 |
| --- | --- | --- |
| Legacy Observed Actual（現状） | 原Binary/SQL/DB Snapshot、実観測の入力・出力・時点/範囲/未知、REA Provider版と実Call、Raw byte/Source locator | 証拠のある振舞いを記述。静的SQLのUPDATE発見は潜在的CRUDであり、実DB更新Receiptではない |
| Owner Accepted Desired（移行後の意図） | 明示された変更要求、Owner Decision/受理Scope、TEI Role/Rule/Context・意味版、未解決差分 | Legacyから維持する部分と意図的に変更する部分を分ける。未受理のRoleやKeyを「旧新同値」の基準にしない |
| Target Observed Actual（移行後の実装） | 受理済みTarget版、実Provider/Host/Schema/Grant、同等入力・Scope、実Rowset／Effect Receipt／別Read | LegacyとTargetの同一入力比較と、Desiredとの別比較を行う。Generated Code完成やSHO保存だけで移行成功としない |

**三つの比較は別判定**：Legacy↔Targetの実振舞い同値、Desired↔Targetの要求適合、Legacy↔Desiredの変更差分を独立Expectedで扱う。例：旧実装が割引の誤丸めを持つ場合、Targetが誤丸めを再現してもDesired適合は不合格となり得る。逆に意図的に修正したTargetはLegacyと不一致でもDesired適合になり得る。REAの解析結果と異Source同名の対応・部分SQLite Snapshot／未観測行、業務有効日と観測日が異なるケースを`unknown`に留める。三視点/CRUDの既知肯定Relationを維持しつつ、Physical FKとBusiness Relationの間にはOwner受理が必要。

初手は#3394既存T0→T2と#3263/#1124のRead-only図面に**実REA Source/実TEI Sourceの二つの出典を同じCaseで並べる**こと。REA未実行ならExternal ObservationはSynthetic候補であると明示し、実解析・旧Runtime・移行Target・SHO二Consumerの合格に偽装しない。新Importer/Grammar/Reverse Engine、第二Meaning正本、独立Test SSOTは作らない。

### 14.28 TEIからSEIへ「判断の問い」を渡す際の受信・判断・実効果の分離

[Ontology/Decision Twinの長期Owner #3475](https://github.com/hat47x/tei-platform/issues/3475)とSUI/SEI/SHO連携の成熟成果を、**P0-CがConsumerへ渡す証拠の検収条件**だけに還元する。SUIはRaw・矛盾・複数仮説を保持、TEIはOwnerが受理したData/Function/Business・Rule・State/Action候補と根拠を提供し、SEIは主体としての記憶・知識照合・判断を担う。外部Host/Provider/EKIは現在の権限のもと実Operation/Deliveryを担当し、SHOは説明・引用・改訂履歴を表示する。KON Dataspaceは必要時のData Provider/共通データ基盤であり、P0-Cの必須Host/判断正本にはしない。

| 境界 | 最低限別々に検証すること | 禁止する昇格 |
| --- | --- | --- |
| TEI→SEI Decision Handoff | question/目的、Subject/Scope、Source/Meaning/Role/Rule版、観測/推論/提案、必要Evidence・unknown、allowed response、current disclosure | TEI Rule合格／生成AI回答をSEI自身の採用判断とみなさない |
| Message Delivery→SEI受信 | Sender/recipient identity、Message/Attempt identity、送信・到達・受領・順序/期限/重複、受信側が実ReadしたEvidence範囲 | EKI送信ACK／キュー格納だけでSEIの根拠確認・判断済みとはしない |
| SEI判断→Operation Offer/Host | 採用/差戻し/保留/拒否のDecision ID・理由・対象Revision、Hostの現在Grant/Target/Precondition | 判断採用を実行許可やProvider Commitとみなさない。古いGrant・別Scopeで再利用しない |
| Host Effect→独立Observation | Operation ID/Attempt/EffectUnknown/Receipt、独立Read、Consumerの実受領・開示と次のSource Revision | HTTP 202/Audit終了・旧Receipt・表示UpdatedからBusiness完了を推定しない |

**二つの偽陽性を先に潰す**：①SEIが同一メッセージを二度受信し、二度採用しても同一操作の多重効果を許可しない（#1174のOperation Identity/Fenceを利用）、②TEIの元Sourceが保持されたままRequired/Provider Raw・Policy・Grantが失効したとき、旧SEI Decisionの採用結果を現在のAction Eligibilityへ復活させない。実SEI Message受信、EKI再送、Host Effect/Receiptは本計画では未実行であり、仮のJSON同値やSource digestだけでは資格化しない。

Ontology DSL／Decision Twin／外部シミュレーションSDKの本格製品化は#3475が明示する**TEI全体セルフビルドとSUI基礎完成後**の研究・後続工程に置く。神経反射的な現場即応が必要な場合も、既存Hostの明示的なScope/Authority/Guardと独立安全試験に委ね、TEIから中央判断を無条件に迂回する新しい実行経路をP0へ持ち込まない。

### 14.29 Trait履行・情報完全性・Self-buildの3つを「存在した」だけで合格にしない

[main ADR-0048 #3439](https://github.com/hat47x/tei-platform/pull/3439)はCLI/MCP/HTTP/Desktopが**同じApplication Operation契約を異なるAdapterで公開**する方針を採用した。[main #3480](https://github.com/hat47x/tei-platform/pull/3480)は原子的Required Trait→既存Contract/Composition/Provider選択→Default/Generated/Manual/External履行→actual Invoke→独立Expectedの足りない辺を計画へ結合した。Operation/Resultの入口同値は、Traitの実実装、Host Current Grant、Provider Effectを証明しない。

意味役割の既存実装についても、特定RoleがGoの業務固有処理へ接続されていても、任意のRole/Operatorを汎用Interpreterが実行可能という意味ではない。Readerが返した型付き値と、その**集合の母数/粒度/完全性・未取得/NULL/非公開**を別に扱う。空集合0行を「この対象は存在しない」、一部取得のRuleを「全体で成立」としない。構造/型一致から単位・丸め・業務受理・実Permissionを導かない。

一方[main #3440](https://github.com/hat47x/tei-platform/pull/3440)/[#3463](https://github.com/hat47x/tei-platform/pull/3463)は`tei self-build`の子Process・Artifact実測とCLI外形を進めたが、**Build Intentの意味的解釈、Supplyの完全照合、独立環境、G4資格は未成立**。Buildが再現可能でもProvider実Invocationの資格やTrait Manual Required履行を代替しない。

| 対照ケース（#2514/#1180へ引渡し、ここにTest SSOTを複製しない） | 独立Expected／停止線 |
| --- | --- |
| Required Trait宣言、Provider能力選択済み、Manual実装なし | 必要Impl missingを拒否。HintやDefault候補があっても手動義務を暗黙充足しない（#3278/#3480） |
| CLI/MCPのInspector Result一致、selected B／actual A | 結果が同値でもD1不適格。実Provider/Version/Artifact/Scopeと二Consumer受領の同一Attemptを要求（#1251/#951） |
| Function結果0行、Source/Providerはpartialまたはwithheld | 局所0行は保持。全域不存在、CRUD none、Test Coverage completeは未証明（#2586/#3262） |
| Self-build stage0→1→2 artifact同値、Intent未解決 | 限定Build witnessは保持、TEI-defined build/Source closure/G4を不合格・未資格のまま表示（#2831） |
| Imported Provider Rawのsource-only改変、Consumer二Fingerprint一致 | #3479が検証するProvider occurrence/実Readを再照合。旧Accepted Meaningそのものを自動抹消・再受理しない（#3262/#2600） |

### 14.30 次の実証を「一Functionの条件付き比較」に限定する

**受入Fixtureは一つに絞り、Owner別の実験を合算せず接合する**。対象は既存のProduct Query `order_entry.recent_orders`を使用する一Functionと、そのData/Function/Businessの必要Source/Relationを明示した限定Read Scenario。外部REA観測・SEI判断委譲は**別入力として任意に追加できる**が、先行するP0-M／P0-R／Plugin D1の実装前提にはしない。

- **A：Design側**：main #3354の11実CLI/限定Requiredから（後続main #3482の13実CLIは`sales.order.submit`宣言専用の追加2検査として別計上し、`recent_orders`へ横流ししない）Source/Role/Relationと欠落を取得し、Source IndexとImported Provider occurrenceが必要な場合は別照合。図面/CRUDで既知Rとunknownを保ち、同じSource locatorへ逆参照。Reader unsupportedなら最初の欠けた辺を止める（#3262/#3263）。
- **B：Runtime側**：同じFunctionが選んだProduct SQL原byte/params/実Provider/Rowset/grain/scopeを取得し、AのData Contextと比較する。別Reference SQLのPG成功はProduct R0の代用にならない（#2586）。
- **C：Plugin側**：ADR-0048共通Operationの`inspect`一件について、CLI/Studioからexact selected Provider Bをactual Invokeできたかを照合し、A呼出し/暗黙Builtin fallbackを拒否。Trait manual-required欠落は別資格（#1251/#3480/#3267）。
- **D：Consumer側**：実CLI/参照MCP/SHO等のうち、**実際に存在し同一Source/ScopeのReplyを完全受領したConsumer**だけ比較に入れる。Source版混合、未許可情報の件数漏れ、受信終端欠落、保存後別Readの不在を未合格にする（#2516/#2509）。
- **E：将来の移行・意思決定側**：同じSubjectについてLegacy Actual・Owner Desired・Target Actualと、SEI Handoff/Decision/Host Effectを別Attemptとして記録する。各段階に必要な独立Expectedと実Receiverがなければ探索候補までに止める（#3394/#3475）。

**Exitの最小単位**は、`actual observed Source/World/Role/Scope/Reader mode + required+observed+missing + exact consumed implementation/Result + independent Expected + Claim ceiling + first missing edge`の組である。これを既存Evidence #1163／Test SSOT #1180/#2514と既存Gate #1119へ引き渡す。新Test Runner・認可Engine・Runtime Host・Registry・グラフ正本・万能Reasonerを追加しない。

**本追補の資格**：2026-11-08の他チャットで成熟した判断とGitHub各Issue/PRの現在状態を照合した設計・計画追補。新REA実行、SEI/EKI Message Delivery、実Plugin Runtime、Product recent_orders実DB/Studio、異Target Verified BOM、セルフビルド再実証、Owner正式Meaning受理、外部H2/H3完全受領は**今回NOT RUN**。本追補のCIもexact HEADごとに別確認。

<!-- tei-intake-submit-versus-recent-import-manifest-20261108 -->
### 14.31 既知Functionの設計充足と、別Functionの製品Readを連続成功として数えない（2026-11-08）

**mainで新たに限定実証された範囲**：[PR #3482](https://github.com/hat47x/tei-platform/pull/3482)は既存の`context_gate.py`で`semantic-capability:sales.order.submit`の入力`order:sales.order`／出力`sales.order`、`application:order_entry`の`uses semantic sales`・必要Validation 3・`sales_core` DB requirementを、Source Location/Definition Roleと独立Requiredで突き合わせた。従来11に同じ`inspect`を2件追加した**13実CLI Reply／42限定Consumer Controls**が[main push専用CI #42462861657](https://github.com/hat47x/tei-platform/actions/runs/42462861657)で成功した。Local Go statement C0相当9.4%、C1/NFR・全Business/Function Closure・外部Tool完全受領は未測定。**`uses semantic sales`はCapabilityの具体的なInvocation Bindingではない**。Business Ruleの用途・依存が見えるだけでは選択Queryや実Providerへ到達しない。

**別Claimのまま保持する対象**：P0-Rの`order_entry.recent_orders`（実SQL byte／`:from`／physical Provider／Rowset/Scope/Function Data Context）は上記`sales.order.submit`と同じFunction IDでない。両者が同じ`order_entry` Applicationや`sales.order`に関係しても、#3482の13 Replyを`recent_orders`のRequired閉包／実Read合格へ無音で再利用しない。必要なら**別独立Required Slice・別Attempt**で追加し、#2586に一番早い未接続辺を示す。

| 現物からつなぐ辺 | すでに確認できた範囲 | 受入の次の負例と停止線 |
| --- | --- | --- |
| **宣言→Function Entry**（#3262/#2586） | main #3482の`sales.order.submit` Source/Role/Required限定照合 | 同名Namespaceが`uses`にあっても、呼出し先Capability Entryが未Bound／別Capabilityなら拒否。Build・Host/Grant・実Effectは未実証 |
| **別Function→実Read**（#2586） | Product `recent_orders`の業務SQL/Providerを現物で一連に繋ぐ受入条件がある | 別`submit` Requiredが合格でも`recent_orders`のSQL実選択・`:from`・実Rowsetが無ければR0は未成立 |
| **Imported Provider Source/Manifest→Consumer**（#3479/#3262/#2600） | main #3477は同一Workspace SourceIndex改版を検出。main統合#3479の限定Source-only／Manifest-only Go反例は固定HEAD Health成功 | Imported ProviderのRaw Source末尾改行だけ／Manifest末尾改行だけ変えても、Consumer World/Source Index FPが不変となる反例を別々に固定。Provider Source raw fingerprint、Manifest identity、実Nested Readを混ぜずに追跡。#3479固定HEAD Health #42474407926は成功、Product自動失効は未実装 |
| **E1 Plan Route/Action→Go Host**（#3274/#3485） | main統合[#3485](https://github.com/hat47x/tei-platform/pull/3485)はNodeのE1 PlanとGo Hostのmethod/path/actionIdという**独立の宣言**を合成Fixtureで対照する | 二側が個別PASSでもペア不一致なら統合PASSとしない。これはTest-onlyのRouteペア判別であり、実Hostが選択したProviderのInvoke、HTTP Client Reaction、DB Effect/Receiptは未証明 |
| **Physical Schema→Meaning/Diagram**（#3270/#3486） | [Draft #3486](https://github.com/hat47x/tei-platform/pull/3486)は旧#3372を置換し、Workbenchへ物理FK/UNIQUE/Index・観測版を伝える候補。Fake Catalog経路のTestに限定 | 物理FKやIndexから業務Relation／Function CRUDを自動受理しない。別Accepted Meaning Sourceが無いならGraph/CRUDの未確定Roleはunknown、実PG/Studio/SHOのE2EはNOT RUN |

**判別の単位**：`exact subject/function ID + Required Purpose + source occurrence + imported provider raw/manifest revision + invoked implementation/target + read cohort/scope + consumer receipt + independent Expected`を既存#1163/#1180/#2514の証拠と比較する。必要な情報が一つでも不足した辺で`partial/unknown`として停止。これを**一つの巨大な新しい公開Status SchemaやTest Harnessへ実装せず**、既存Ownerの判定列に分配する。先行P0-M/R/DとP1 Inspector D1を並行で進め、実SEI／SHO・異Targetへの転記は該当Consumer受領とOwner受理が可能な段階まで保留する。

**本節の上限**：main #3482の限定専用CI／#3485の合成Route Test、#3479のmain統合済み局所Go反例と#3486の未統合候補を照合した計画更新。実Go/CLI/PG/Studio/HTTP/MCP/SHO/H3の新規Product E2E、実Provider Rowset・現在Grant、Legacy/Target実比較、Owner Meaningの正式受理は**今回NOT RUN**。

<!-- tei3483-m1a-typed-subject-handoff-20261108 -->
### 14.32 実Workspaceの「二つのSubjectを読めた」を、一つのFunctionの依存・実Readと取り違えない

**新たに確認された最小M1a入口**：[置換Draft #3492](https://github.com/hat47x/tei-platform/pull/3492)は旧#3263を現行mainへ移植し、`reference/diagram-crossref/real_workspace_admission_test.go`を追加した。既存`operations.InspectSubject`で**`query:order_entry.recent_orders`**と**`semantic-relation:sales.order.lines`**を各々実Workspaceから読み、Canonical JSON／Source refs／Workspace identity／World・Source Index FPを検査する限定Goテストである。これはSynthetic Graphだけではない**実Source Readerの入口**だが、当該Draftの**最新HEAD CIはまだ未確定**。仮に局所Goテストが成功しても、以下は別の未成立Claimとなる。

**Identityを先に型で分ける**：`semantic-capability:sales.order.submit`（#3482でRequired/Source宣言を確認）、`application:order_entry`、`query:order_entry.recent_orders`、`semantic-relation:sales.order.lines`はそれぞれ**異なる種類・異なるIDのSubject**である。Applicationの`uses semantic sales`は名前空間の使用宣言であり、特定Capability→特定Query→Relation pathの実Bindingを立証しない。`recent_orders`は**Query Subject**であって、存在するFunction Instanceや実行Entryと自動的に同一視しない。#3482の13実CLI/42局所Controlと#3492の2実Inspectを足して「一Functionの全Designが揃った」とは言えない。

| 接続辺／別々の問い | 証拠候補と独立Expected | 不足時の停止・次の実証Owner |
| --- | --- | --- |
| **M1a: Subject実Read** | 同一既知WorkspaceのQuery/Relationそれぞれの`InspectSubject`、原Source ref、Reader mode、実取得byte/FP | #3492/#3262。各Subjectの限定肯定事実は保持。別々のRead＝原子的同時Snapshot／必要Closureではない |
| **M1b: Function→Query/Relation** | 対象**Function stable ID**・実Function Data Context・Query Bindingと必要Relation Role/Path・Accepted Meaning/依存を明示的に解決 | #2586/#2506/#1124。名前・Namespace・Applicationが似るだけなら`unbound/unknown`。ここが現段階の最初の実証不足辺 |
| **M2: Graph/CRUD Projection** | M1bで確認したSource/Roleに沿うTyped Edge、方向/多重性/RoleとStable Source locator、宣言Rと未列挙unknownの別表示 | #3492/#1124/#2497。合成Graphで元の多重Relation IDを逆引きできないならSource-edit/writeback不可 |
| **R0: 実Product Read** | 実Bindingが選択した`recent_orders` SQL原bytes/`:from`引数・Target Provider/Scope・Rowset/Grain/Completeness・同AttemptのContext | #2586/#2622。Query静的解析や他SQLのPG成功は不可。実Provider接続以前は`NOT RUN` |
| **X0: Cross-view/Consumer** | M1a/M1b/M2/R0の実際に一致したRevision/Source occurrence/Scope/Read cohort・完全受領・独立Expected | #3262/#2516/#1163/#2514。世界FPの文字列一致だけでは別Reader時点の原子性を宣言しない |

この連結には**誤陽性と過剰拒否の両方の反例**を置く。①`submit`が完全に宣言されても`recent_orders`のFunction→Query Bindingが無ければX0へ進めない、②Query/RelationのSource refsが両方存在してもそれらのRelation Roleが当該Queryで本当に使用されたとは言えない、③Relation Sourceが移動・変更／Imported ProviderのRaw・Manifestだけ改版した場合、現在のRead cohort/引用資格だけを影響に応じ再評価し、無関係なAccepted Meaningを自動抹消しない、④当該Contextに必要なRule/Relationがないという**独立に閉じたRequired**が提示されている場合に限り、非該当を確定できる。否定証拠がなければ既知の肯定Edgeは維持し、未取得部分はunknownにする。

**最小実験の順**は、mainで合格済みの`submit`限定13 Reply/42 controlsはDesign側のSource構造回帰として維持しつつ、#3492のM1a限定実Readを別実験として計測→#2586でFunction stable IDと`recent_orders`の明示Binding有無を実コード・Sourceで確認→あれば同一Contextの三図/CRUDと実Product SQL Readへ、無ければ**このBindingの不足をfirst missing edgeとしてOwnerへ返す**。新しい共通Provider/Query Resolver、証明エンジン、Graph SSOTは作らず、#1180/#2514の独立Expectedと既存Scenarioにのみ検査を引き渡す。

**資格上限**：今回の追補は#3492のDraft実装内容、main #3482の限定CLI証拠、既存#2586/#3262の実装計画を照合したdocs-only。新しいGo/CLI/Provider/Studio/MCP/DB実走・原子的多Reader Snapshot、Owner Meaning受理は**今回NOT RUN**。#3492の新HEAD専用CIがPASSになるまではM1a局所Goも未合格として扱う。

<!-- tei3483-modelmap-query-host-qualified-20261108 -->
### 14.33 全体Model Map・実Query・実Host分岐を別々の局所証拠から接続する（2026-11-08）

**標準要求と実装資格を分ける**：[main統合 #3505](https://github.com/hat47x/tei-platform/pull/3505)／RQ-036はData/Function/Businessに加え、Event Group・State/Lifecycle・Operation/Pattern/Rule・Provider/Target/Pluginを**利用者が全体像から相互探索できる図表**として標準化した。固定／設定可／Hook拡張可／案件置換可／観測のみの位置を凡例で分け、標準フロー・改訂差分・合成後の実効フローを示す。「全体」はWorld・Source・Scope・Consumerに相対的であり、未取得/非公開/未実装を不存在と扱わない。

[Draft #3518](https://github.com/hat47x/tei-platform/pull/3518)の**read-only typed Model Map M0**は、既存World/Source Index/CatalogからPattern→Data/Query/Capability、Relation/Field、Navigationの型付き参照を導出する実Goの初期片である。Resolved＝Catalogに一意の宣言があるだけで、OwnerのMeaning受理・Provider実Call・現在Grantではない。UnresolvedとAmbiguousを保持し、Coverageは常にpartial-projectionでEvent/State/実Hook/Receipt/Disclosureは未収録。最新HEADの一部限定CI成功は、Repository Healthの完了やRQ-036のMAP-01〜16全実装・Studio/SHO/CLIの全容表示の合格ではない。

**実Readの一段進展**：[Draft #3500](https://github.com/hat47x/tei-platform/pull/3500)は実TEI組織CaseのNative Browse Pattern→既存Postgres Executor→名前付き引数→明示Result Mappingを、合成instrumented SQL Connectorで観測する局所Go試験へ接続した。[専用CI #42469646869](https://github.com/hat47x/tei-platform/actions/runs/42469646869)と[Health #42469646964](https://github.com/hat47x/tei-platform/actions/runs/42469646964)は固定HEADでsuccess。ただし隔離実PostgreSQLのオプトイン試験はSKIPであり、Tenant/Host Grant・実DB行・Function Data Contextは未資格。別SubjectのCase C1→D1から、#2586のorder_entry.recent_orders製品SQLのRead成功を推論しない。

**実Actionの一段進展**：[main統合 #3506](https://github.com/hat47x/tei-platform/pull/3506)と[#3516](https://github.com/hat47x/tei-platform/pull/3516)は、実WorkspaceのPattern/Capability/Go Bindingから、既存Go Host Handler→Canonical Authorizer→Driver→合成Adapter実Callの有限7経路を検証した。#3516の[専用CI #42474818698](https://github.com/hat47x/tei-platform/actions/runs/42474818698)はsuccess、同HEADの[Health #42474818899](https://github.com/hat47x/tei-platform/actions/runs/42474818899)はfailure。202やAudit completed／合成Adapter到達は、本番Provider実行・Business Commit・現在のHost Grant・Client完全受領の証拠にならない。

| 最初に埋める受渡し辺 | 最小の正負対と停止線 | 既存Owner |
| --- | --- | --- |
| **Model Map M0→M1と三視点** | 同名別Subject・多重Edge・Target未宣言・Partial CRUDを保持。M0でDeclaredが解決しても元Relation/Source Occurrenceを特定できなければSource reverse editingは不可。Event/State/実効Hookが抜けたMapを全容図と呼ばない | #1124/#2497/#3263/#3518 |
| **Native Query→Physical Provider** | 実TEI Query/SQL byte/Alias/bind/明示Mapping、合成Connector到達と実PG SKIPを別欄に。別Functionの成功をrecent_ordersのR0へ横流ししない | #2586/#3500/#2622 |
| **HTTP Host→Effect/Consumer** | Canonical認可拒否、Adapter前後例外、202後の不確実、Client未受領とReceiptを別々に判定。実Go HostテストからProduct DB/Runtime Permissionを推測しない | #3274/#1174/#1656/#2516 |
| **AI性能改善の観測Consumer** | [main #3520](https://github.com/hat47x/tei-platform/pull/3520)の19合成Join対照（Source/World/Scope、Selected対Invoked申告、Grant/Window、Reply parts）は後段Packetの**入力整合**まで。本当にProvider Bが呼ばれた実Host Witness、独立Benchmark、実Collectorと性能改善はNOT RUN | #3271/#2582/#2514 |

**利用者向けの共通Navigation契約**：各図表のNode/Edge/Actionから、Source Occurrence→Required/Observed/Missing→Accepted Meaning Revision→選択実装と実Call→Effect/Consumer→独立Expectedへ段階的に辿れるようにする。宣言だけのResolved、実行可能性、取得済みResult、業務効果を単一の「動作中」へ縮約しない。標準フロー・変更差分・実効フローの3面を保持し、変更できない固定部分と正当なPlugin Hookだけを明示する。M0→M1をP0-Mとして、同一Function実ReadのP0-Rと並列に進め、P0-Cは同Source/Scope/Revision/Read Cohort/実Consumerの一致する部分のみ接合する。

**Evidence ceiling**：採用済みRQ-036とmain #3516/#3520、未統合#3518/#3500の実装・限定CI記録を既存計画へ反映したdocs-only更新である。新Go/実PG・Studio/SHO UI・Product実Provider/Grant/Effect・AI Benchmark・外部H3・正式Owner受理は今回NOT RUN。新Diagram正本・万能Resolver/Host/Runnerや独立Expectedの第二正本は作らない。

<!-- tei3483-qualified-m1b-s2-20261108 -->
### 14.34 M1bの欠落を「Model Map解決」と「Inspector実呼出し」で埋めたことにしない（2026-11-08）

直近の他Ownerの実装は、M1b/R0を進める**別々の足場**として扱う。[main統合 #3381](https://github.com/hat47x/tei-platform/pull/3381)と[main #3531](https://github.com/hat47x/tei-platform/pull/3531)により、既存Compositionが選んだInspector BとHost登録Go Bの局所実Call、CLI型付きHelper・Studio Host APIの6 Subject×2 call-site、B選択→A登録/Scope/Epoch/Host撤回時の拒否が**Go実装としてmainに存在する**。ただし、通常CLI dispatch／実Wails BridgeのProduct配線は**S2未実証**であり、実Plugin Artifact/Current Grant/Qualified BOMではない。旧Draft #3517はclosed/unmergedで、別の実装成果として二重計上しない。

一方[採用済みRQ-036 #3505](https://github.com/hat47x/tei-platform/pull/3505)の全体Model Map要件に対し、[Draft #3518](https://github.com/hat47x/tei-platform/pull/3518)は`MapWorkspace/MapWorld`で**同一Load/Source Indexから**Data/Query/Pattern/Relation等のread-only typed linkを導くM0候補を実装した。`resolved`はCatalog内の宣言先発見であって、Accepted Meaning／Function Data Context Binding／Provider Invoke／全体Closureではない。`unresolved/ambiguous/partial-projection`を残し、Event/State/Hook・全体ナビ・Generatorは後段とする。#3518はDraftであり、exact-head CIとmain統合は別確認。

さらに[Draft #3500](https://github.com/hat47x/tei-platform/pull/3500)は、**別の`org_view.case_browse`**についてNative Pattern→既存Driver Resolver→Postgres Executor→明示Semantic mappingをinstrumented Connectorで局所接続した。専用Go CIは成功したが、isolated PostgreSQL opt-inは**SKIP**。これは`order_entry.recent_orders`のFunction Binding／実PG Rowset／Consumer実Readではない。別Function/別WorkspaceのReferenceをR0の合格に転用しない。

| 既存成果を受ける境界 | 今回採用する判定 | 追加する一つの反証 |
| --- | --- | --- |
| M1a→M1b：Source/Model Map | #3492の二Subject個別Readと#3518のtyped Linkは**宣言・投影の局所肯定**。Function stable ID→Query/Relationの必要Context/Bindingは#2586の別Expected | `MapWorld`が`resolved`でもFunction Data ContextにQuery Bindingが無ければ`unbound`。同名ApplicationやPatternでは補完しない |
| M1b→R0：Native Query/Driver | #3500のCase Browse instrumented Callbackは異SubjectのE1f候補。Product `recent_orders`のSQL原byte/`:from`/Provider/Scope/Rowsetを#2586で独立計測 | `org_view.case_browse`がPASSしても`recent_orders`は`NOT RUN`。opt-in PGのSKIPを実DB成功にしない |
| M1b→P1-P：Plugin D1 | main #3381のSelected B→Host Go Bの局所実Invokeは採用。通常CLI/Studio Product S2は#1251/#1824のOwnerで検収 | 同じ結果を返すBuiltin Aを通常CLIが使っても、選択BのProduct Invokeと認めない。実Wails Bridgeが未接続ならStudio S2未合格 |
| Source鮮度→Consumer | main [#3479](https://github.com/hat47x/tei-platform/pull/3479)のConsumer FP不変でもProvider raw/Manifest driftの負例は採用。[Draft #3524](https://github.com/hat47x/tei-platform/pull/3524)のprivate same-Load parsed-byte/Manifest witnessは未統合の実装候補 | 別Loadの二fingerprint一致をatomic Snapshotと呼ばない。private witnessを外部CLI/MCP/SHOへ無条件公開しない |
| Graph/Hook/性能の横断 | main [#3525](https://github.com/hat47x/tei-platform/pull/3525)/[#3530](https://github.com/hat47x/tei-platform/pull/3530)の全Path Obligation、WIT-01〜09、AI T0〜T4/AT-01〜24は既存Ownerで受入。#3507はDraftのGraph Patch計画 | Lifecycle DiagramやAI統計が一致しても実Target Path・Current Grant・Provider Call/Effectは別。P0-M/R/S2を新Graph Engineの完成待ちにしない |

**実装への最短引渡し**：まず#2586で`order_entry.recent_orders`の**Function stable IDとQuery Bindingの有無**を実Source/Operationから判定する。存在しない場合は`first missing edge = Function→Query`として止める。存在する場合だけ、その同じFunction/Scopeで実SQL/Provider Rowsetを読み、#3492/#3518のMap/Graph候補へSource locator付きで逆照合する。並行して#1251のS2では通常CLIと実Studio Bridgeから**同じ選択済みB**を実呼出ししたかを別Attemptで検証し、双方の実Consumerを満たした部分だけX0へ引き渡す。既存#1180/#2514の独立Expected、#1163のEvidence、#1119のGateを使い、新しいResolver/Runner/Host/Registry/Graph正本を作らない。

**本節の資格上限**：GitHub上のmerged/Draft・Go限定CI・SKIP・docs-onlyを区別した計画更新。新Go/PG/Studio/Wails/CLI/MCP/外部Consumer/Plugin Artifact/Host Grantの製品E2E、Owner Meaning受理は**今回NOT RUN**。本Draftのexact HEAD CIは別確認し、既存局所成功を横断PASSへ加算しない。

<!-- tei3483-p0-contract-one-attempt-20261108 -->
### 14.35 「一Functionの実証」を操作・設計・実Read・受領の一Attempt契約に収束する（2026-11-08）

直近[main #3532](https://github.com/hat47x/tei-platform/pull/3532)は、Inspector局所Go 2 Consumerを原子的Trait履行の**製品S2未成立**として更新した。[Draft #3486](https://github.com/hat47x/tei-platform/pull/3486)は物理Schema FK/Indexのread-only Workbench保持と同一Function M1bの受入境界を定義したが、実PostgreSQL・DDL Apply・Owner Meaningは未実証。したがって、図面・Workbench・Trait・Inspector・実Queryを別々に進めても、**一つのFunctionにおける実行・受領の一貫した資格**を失わないよう、既存#2586/#1251/#3262の共通引渡しを次の最小契約に固定する。

| 一Attemptで確認する項目 | 必須の観測 | 成功と見なさない代替 |
| --- | --- | --- |
| **F：Function Identity** | Stable Function ID、Application/Operation、実SourceとAccepted Meaning Role、必要Dependencyの独立Required | `sales.order.submit`の宣言成功を`recent_orders`のFunction成功へ流用 |
| **M：Model Binding** | 当該Function→Query/Relationの明示型付きLink、Source locator、Context Scope/Revision、unknown/ambiguousの診断 | Model Mapの`resolved`、同名Application、物理FKからの業務Relation推測 |
| **S：Source Cohort** | Reader実取得Source bytes/Index mode/外部Provider parsed Source・Manifest revisionと同Load資格、変化時の局所失効 | World/Source Index FP文字列一致、別Loadの原文を一時点Snapshotと呼ぶ |
| **P：Provider実Invoke** | Contract/Operation/Selection/Scope/Epoch、実Provider B/Host Callback、実SQL byte・bind・RowsetとCompleteness | 選択Bだけ、Builtin A同値出力、instrumented別Case Query、PG opt-in SKIP |
| **C：Consumer/Effect** | 通常CLI／実Studio Bridgeの各受信・部分Reply/失効Grant・Disclosure・Read/Effect種別、同Attempt Receipt | Go helperだけの2 call-site、HTTP送信成功、画面表示、Observer統計だけ |
| **E：Independent Expected** | #1180/#2514の独立Expectedと失敗負例、未実行と不合格の区別、#1163への引用 | 合成SourceからExpectedを自己生成、別Function/別HEADの成功の合算 |

**必要な反例**：①`M`がunboundならPを走らせず、既知F/Sourceを保持してX0を不適格とする。②選択Bに対し通常CLIがBuiltin Aを使えば結果同値でもS2失敗。③Provider Manifestのみ改訂されても旧P/Cの再利用資格を再判定する。④物理FKがあるだけで業務RelationやCRUD Rを受理しない。⑤`provided/manual-required` Traitは手動履行の独立証拠がなければ未充足。⑥Consumerが途中切断された場合、Provider成功を完全受領に昇格しない。⑦実Rowset 0件は適切なScope/Required Closureがなければ不存在証拠でない。

**実装優先順**：まず既存`order_entry.recent_orders`に対するF→Mの有無を#2586の実Source/Operationで調べる。Mがあれば同一Functionに限りPとCを追加し、三視点/CRUDは同じF/M/Sのread-only Projectionに限定する。Mがなければ**first missing edge = Function→Query Binding**を返し、別の`org_view.case_browse`のGo局所成功で埋めない。並行する#1251の製品S2は、通常CLI dispatchと実Wails Bridgeで**selected B = actual B**を独立Expectedで実証する。実Product二Consumerが成立する前にVerified BOM、Effect許可、AI判断移譲の完了を宣言しない。

**記録の最小単位**：既存Evidence/RunLog/Source Indexに、`Attempt ID／Function ID／Query ID／Source Cohort／Selection Epoch／actual Provider／Consumer／Required Closure／Expected ID／Result(PASS|FAIL|SKIP|NOT-RUN|UNKNOWN)`を**read-onlyで照合**する。これは新しい共通Ledger・Schema・Runnerを義務化するものではない。証拠が複数Attemptに分散する場合は一Attemptと偽装せず、比較可能な範囲だけ引用する。

**今回の資格上限**：#3532はmain統合済みの設計更新、#3486はDraftの実装候補。ここで追加したのはdocs-onlyの検収契約であり、新Go/CLI/Wails/実PG/Provider/Receipt/Owner意味受理は**NOT RUN**。本PRのexact-head CI/現在mainとの整合を別途検証する。

<!-- tei3483-optional-headless-kon-sho-consumer-20261108 -->
### 14.36 標準UIを必須としないConsumerと、KON・SHO・B2Cの任意連携を受入に接続する

**採用する製品境界**：TEIは受理済みData/Function/Businessの意味、型付きOperationと共通Application APIを提供するが、エンドユーザーの標準Form/Panel/Table採用を要求しない。RQ-036の全体Model Mapは設計・理解・診断の標準であって、個別の高付加価値B2C画面にTEI WebViewやTEI/KON JSを組み込む義務ではない。完全Headless/独自UX・独自Design System・頻繁なExperimentは第一級のConsumerとして受入対象にする。Experience Intent、Conversion指標と業務Meaning/Current Grant/実Effectは別々に評価する。B2C詳細の正本は[Issue #3509](https://github.com/hat47x/tei-platform/issues/3509)、[設計Draft #3512](https://github.com/hat47x/tei-platform/pull/3512)、[横断Draft #3529](https://github.com/hat47x/tei-platform/pull/3529)に残す。

**基盤の非強制性**：KON Dataspaceは必要時に選べるStorage/Version/Publish/Data Providerであり、TEIの必須Host/中央Meaning Registryではない。SHO ComposerはSource引用を保持する文書構成Consumerであり、TEIの解析・意味受理を上書きしない。CLI→Git→静的Artifact配信はKONなしで独立受入でき、非技術者向けWeb画面が必要な場合も編集・Preview・Revision・公開操作だけを既存共通Application APIと選択Adapterから提供する。全TEIをWebアプリ化すること、第二Parser・第二TEI Runtime・第二Auth Engineの先行実装は避ける。詳細は[横断Draft #3528](https://github.com/hat47x/tei-platform/pull/3528)／#943に委譲。

| 消費経路 | 必要な独立Expected・負例 | 先行条件と停止線 |
| --- | --- | --- |
| CLI生成→静的配信 | 実Artifact byte/配備Revision/外部Consumer再取得を区別。Git Push/Publish ACK成功でも実配信Byteが違えば不合格。外部Provider原文改版とCache旧版を拒否 | #943/#1163/#3479/#2516。KON/Studio/全TEI Web化は前提にしない |
| 完全Headless B2C | 独自UIで同じOperation/Scope/Grant/実Readを利用、TEI UI部品ゼロでも成立。A/B結果、Conversion/CVRを独立Experimentで比較。別Audienceの非公開情報流用を拒否 | #3509/#3512、ADR-0048、#1251。実CVR上昇は未検証 |
| 任意KON付きWeb編集 | Document Storage byte/Revision/条件付き更新/公開権限とTEI Source・Meaning版を分離。KON未接続のCLI Routeを不当に拒否しない。版競合と取消を別判定 | KON Dataspace／#1124。正式KON実Service APIの存在を仮定しない |
| SHO文書出力・引用 | Original Source location/byte span、文書Occurrence、Working Copy、別Open再Read、Publisher/開示Scopeを分離。SHO Draft #25の限定保存を正式Publishとしない | [SHO #25](https://github.com/hat47x/sho-composer/pull/25)／#2621。正式Writer・Source再資格は別 |

**初回一Functionの優先順位は不変**：#2586の実Function→Query→Provider Read、#1124の三視点Source/Meaning、#1251の通常CLI・実Wails S2を並走し、同じActor/Scope/Source Revision/Read Cohortが確認された部分だけP0-Cで接合する。静的公開／KON／B2C／SHO／AI性能改善は任意のPressure/Consumer試験であり、初回Product R0のHard Gateに追加しない。標準表現の変更とBusiness Meaning/Effectの変更を自動同一化しない。

**資格上限**：#3505/#3439の採用設計と#3528/#3529/#3512の未統合Draftから抽出した受入境界のみ。新Web/KON/静的配信/B2C商用Checkout/SHO正式Writer/Browser/実CVRの製品E2E・Owner Meaning受理は今回NOT RUN。新独立Expected正本、万能Gateway、専用Runner、Auth/Runtimeを追加しない。

## 15. TEI MVP dogfoodingの実行順と製品資格（2026-11-13 横断統合）

### 15.1 このdogfoodingで最終的に示す価値

TEIを使ってTEI自身の設計を読み、必要な変更を検証し、TEI Studioの代表部品を生成し、さらにTEI自身が次段のStudioを構築できることを目指す。Go単一バイナリ配布を標準としつつ、実Buildには明示的に選択されたGo/Node/esbuild/Wails等のtoolchainを用いてよい。「単一バイナリで配布する」と「すべての生成工程が外部ツール無しで完結する」は別要件である。

専門家可読のSource／DSLを正本とし、Go特有の構文を日常記述へ強制しない。Everything is Data／Role／Plugin-firstを利用しても、Sourceの保存、構造候補、業務意味の受理、実Provider選択、実呼出し、実行許可、成果物の再利用資格を同一の事実として扱わない。

初回は完全なTEI製品全体ではなく、一つのSource-backed Inspector部品と一つの実Read Functionを選ぶ。これらは**別のSubject・別のAttemptで実証済み**なので、接続後に同一Attemptで観測し直すまでは一件の製品E2E合格に合算しない。既存#1119のG0〜G4と#1163のEvidence Packetを維持し、本節独自のGate／Runner／意味正本は作らない。

### 15.2 2026-11-13に確認できる実績とその上限

| 系統 | 既存結果 | 製品として残る断線・判断 |
| --- | --- | --- |
| CLI自己調査 | #3149の実測記録と`plan/workstreams/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11.md`第78ラウンドまで。古い証拠、孤児テスト、赤が常態化する問題を再現 | TEI自身の全設計をCLIから完全発見・編集可能とはしない。未対応Kindと存在しないSubject、Tool返答欠落を区別 |
| 実Function Read | #2586 / merged PR #4539：`order_entry.recent_orders`を明示Environment→実PostgreSQL→Rowset→一時Function Data Contextへ。参照CLIと実Reader試験の限定成功 | 通常の製品`tei` CLI／Studioにはまだ未接続。取得結果のclosed-world資格、現在Grant、業務意味受理は未成立 |
| 生成Inspector | Draft PR #4572：Source→決定論的Inspector reader→Windows WebView2で実使用、局所Stage1実Process→Stage2部品再生成 | Node/esbuildとnested Wails Buildが同一TEI Build Graphの外。Stage2 Desktopの一巡ではない |
| 生成Desktop・Inspector同居 | Draft PR #4587 の固定HEAD `b26e87781e00b19bf142b22a35cfc62a857e88a3` で、Windows native WebView2上の生成Inspector契約／使用回数と、実配信JS byte（682,327 bytes、SHA-256 `755e5e85f8487d4e5361fe4262c77595c3ebc048068f2647b0b27862de804299`）を**同じgenerated Job**で検証。ordinary JobもPASS | **B0限定PASS（Draft未統合）**。後続B1-A/N0追加コミットのCI、TEI Build Intent全工程、Stage1起動のStage2 Desktopは別資格 |
| Studio全体セルフビルド | #2831/#4583に既存B0〜B3とI0〜I3の実装・受入順あり | 単一Build IntentのStage1 TEI実ProcessがStage2 Studio artifactの実Builderを発行し、実Windows Consumerが受け取る証拠はNOT RUN |

### 15.3 既存P0で進める最小接続順

| 作業順・既存Owner | 実際に接続するもの | 受入時に必ず観測するもの |
| --- | --- | --- |
| **A／自己調査（#3149終了分の再利用、#3262／#3419）** | TEI CLIのcatalog→inspect→trace／source-index→元Sourceへの復帰。Studioも同一Application Operationへ | Subject kind/id、Workspace実Root、Source location、World/Index版、未対応／not-found／unknown／partial。0件を不存在としない |
| **B／製品実Read（#2586、#1251、#951）** | `order_entry.recent_orders`のFunction→Query Source→Environment/選択Provider→実Invoke→SQL/params→Rowset→Context→製品`tei` CLI実受領 | 選択Providerと実Invoke先が一致。実Query byteと選択時点、RowsetのNULL/0件/拒否、Contextの`unestablished`を保持。B選択時A実行を失敗にする |
| **C／実Desktop（#1824、#1251、#3419）** | Windows Wails Studio→実IPC→共通型付きOperation／Source-backed Inspector→画面表示 | 実WebView2のRPCと同一Workspace/Source/Subject、生成JS byte、旧応答残留拒否。CLI側の同一JSON・Error意味との比較は実際に両Consumerを走らせてから |
| **D／Studio再生成（#4583／#2831）** | #4572+#4579の統合HEAD→既存Build Intent／Builder→Stage1 TEI実Process→Stage2 Studio exe→実WebView2 Consumer | 宣言Build Graphと実消費input／toolchain／nested module／embed／artifactの一致、Stage1実Process/argv/child builder、Stage2 exeと配信JSのSHA、生成Inspector実使用。外部Launcherの二重buildは不合格 |
| **E／利用者体験の再帰dogfood（#1124、#1163）** | 出来上がったStudioから同じTEI Source-backed Subjectをinspect／参照元へ移動し、変更差分と診断を確認。編集・再生成は実経路が整った後に段階拡張 | 説明や図だけでなく元Sourceへ移動できること。編集候補、保存実Effect、Owner受理を混同しない。TEI全体の設計が既にモデル化されているとは主張しない |

A/B/Cは独立に実証を進める。DをMVP最優先の到達目標とするが、Bの業務Readや通常CLIの利用をD完成まで停止しない。Eの本格的なModeler編集、SHO正式保存、実DB Write、外部Harness／MCP完受を初回Dの先行条件にはしない。

### 15.4 反例は既存Scenario／独立Expectedへ渡す

新しいTest SSOTは起こさず、#1180のDriver Scenarioと#2514の独立Expectedで次を判別する。

- **対象・Source**：同名別Workspace、Source位置移動、A→B→A、0件／未取得／NULL／permission-denied／unsupported、読込前の見かけ上の成功。
- **Provider・Read**：選択Bなのに実呼出しA、Environment/Provider未結合、SQL raw byte変更、SQL/params不一致、Provider結果未到着を空集合として表示する誤り。
- **Consumer**：同じSourceでもCLIとDesktopが異なるWorkspace／版を使用、旧RPC受領、生成済みbundleや契約digestの不一致、Tool途中切断・stderr混入・recipient側未受領。
- **Build**：Node/esbuild/nested `go.mod/go.sum`／Wails／embed／build tagがGraph外、Stage2のBuilderをStage0 seedから直接起動、実WindowsでないServer-only検証、Source一致だがtoolchain/engineが異なる。
- **許可・資格**：read-only説明でも指定出力先へファイルを書いた場合、Allow表示でも実Provider Commit未確認、旧Evidence／Cache hitから現行Grant・Owner受理を復活させる誤り。

対象Revisionに対する既存Expectedと実観測を別に保つ。正しい限定PASSを残しながら、接続されていない辺はNOT RUN／UNKNOWN／FAILのいずれかに分類する。失敗した試験を安易に常態的な許容赤として扱わず、未統合実装／テスト先行／実退行を切り分ける。

### 15.5 同一Attemptで残す検収票（#1163を使い、第二Ledgerを作らない）

各実行について、目的のClaim、exact repo/PR HEAD、実行OS/arch、Go/Node/Wails/WebView2版、選択Workspaceのrealpath、Source/World/Index identity、required集合／解決範囲、選択Contract/Provider/Plugin／lockと実Invoke、SQL/params／Raw Rows／Context、Build Intent/実input／Toolchain／Stage identity、artifact digest、実Consumer request/response、Independent Expected、負例結果、SKIP/NOT RUN、現在のGrant／Owner意味受理の有無を**そのClaimに必要な範囲で**記録する。

収集できない欄を架空の値で埋めない。実行されたCLI・Server・Windows・PG・Harness等の**別Attemptの局所PASSを加算して最終製品合格にしない**。生成されたソースのbyte一致はBuildの閉包、Studio実使用、Seed Trust、正式Meaningのいずれの代理証明でもない。

### 15.6 今回の反映と実装引渡し

1. #4583のB0は#4587の固定HEADで**限定合格**。後続HEADを再検証してから継承し、B1で現Build Catalog／GraphへNode/esbuild・Wails/nested moduleを収録する。B2/B3でStage1起動と**Stage2生成物の**Windows Consumerを接続する。#2831/#1824の既存Ownerを変更しない。
2. #2586のmain実Read Referenceを通常`tei` CLIの**実Product Operation**から起動できる最短Adapterでつなぐ。Provider選択と実Invokeを#951/#1251の既存経路で照合する。新Query Engine、第二Source Storeは追加しない。
3. #3262ではAの設計Context/Required/Source/Result statusを同一Subjectで確認し、CのStudioとの比較は実Consumerを通した場合にのみ資格を付ける。
4. 完了報告は#1163の既存Packetで統合。#1119既存G0〜G4を再定義せず、セルフビルド、製品実Read、Studio表示、現在の作用許可を別Claimとする。

**現時点の判定**：今回の追補はGitHub既存main・Issue・Draft PRの結果を踏まえた**設計計画の再基準化**。この追補に伴う新しいGo/Node/実PG/Windows/Studio/Harnessの実行、単一AttemptのE2E、製品Build Graphの閉包、Owner意味受理は実施していない。実測値は既存PR/Issueが示す限定対象にのみ帰属する。

### 15.7 第2次横断実証：B0の限定成立から、B1の「実消費」に焦点を移す（2026-11-13）

**更新された事実**：#4587の固定HEAD `b26e87781e00b19bf142b22a35cfc62a857e88a3` に対応する[Windows Workflow #43368714294](https://github.com/hat47x/tei-platform/actions/runs/43368714294)は、`generated-desktop-webview2-smoke`と元`desktop-webview2-smoke`がともにsuccess。生成版1 Job内で生成Inspector契約／usage count、same-origin JS配信byte、StudioBridge／Graphを確認した。#4572と#4579の別HEADでのPASSを単純加算した状態から**前進した**。ただしmain未統合のDraftであり、#4587が後から追加したB1-A/N0再生成の**新HEAD**に旧HEADの合格は転用しない。

**次の断線は、単一のRecipe名ではなく、実際に動いた多工程の入力・出力・Invokerにある。** 現`internal/buildintent/intent.go`／`resolve.go`／`catalog.go`と`internal/plugin/build.go`、`cmd/tei/cli_self_build_outer.go`は、単一Recipe／Outputを扱う現行機構と、Node/esbuild→embed→nested Wails Windows exeの全工程に差がある。#4593の`MASTER_PLAN`更新Draftと#4583のB1-A〜Cを**実装計画の主線**とし、本節はdogfoodingの観測と接合判断だけを所有する。

| 既存#4583の作業 | 現在の固定された対象 | 何を確認したら次へ進めるか |
| --- | --- | --- |
| **B0（済、固定HEAD限定）** | #4587 `b26e877`の生成Inspector＋生成Workbench同一実Windows WebView2 | 古いbundle・別契約・pyc混入の負例とordinary smokeを保存し、後続HEADでは再CI |
| **B1-A（最初の実装圧力）** | N0: Inspector契約／Transform→実TS、N1: PoC B Go/TS、N2: Node24／lock／esbuild→JS、N3: nested Go 1.26.11／Wails／embed／build tag→Windows exe | 各Nodeの**宣言Source、実際に読んだbyte、実Invoker、Output role、Digest、依存Edge**を、同一Attemptで対照。N0だけのbyte一致はN1〜N3の閉包ではない |
| **B1-B（不足Adapter）** | 既存BuildIntent／BuildPlanとArtifactSet／BuilderへN0〜N3をFit/Gap | Graph外・unsupportedを隠さず、必要な薄いTarget Adapterのみ導入。CI shell手順を「正式Build Plan」と名前だけで置換しない |
| **B2（再入）** | Stage1生成TEIの**実プロセス**が同じBuild Planを解決し、Stage2 Windows Studioの実Builderを発行 | Stage0が2回ビルドしただけでは不合格。Process image/argv、actual child、Build Input／Output／Stage identityを照合 |
| **B3（再使用）** | B2で出来た**Stage2 exe**をWindows WebView2で起動 | Stage2実Artifact digest／配信JS byte／Source-backed Inspector実使用を照合。B0の別exeを代用しない |

N0〜N3のClosureには実行時に消費されるnested `go.mod/go.sum`、Go build tag、Node lock、Toolchain、`//go:embed`の対象byteを含める。宣言Graphの完全性と、実生成Artifactの一致・Runtimeの稼働・現在の実行権限は別Claimである。Wails v3 beta.29を使った旧版実機再現と安定版更新S0-Uは#1824の別レーンであり、B0が配布資格を認めたわけではない。

### 15.8 Dogfoodを「利用できたこと」で評価する三つの実作業

1. **設計調査dogfood（既存#3149／#3262／#2605）**：開発担当の生成AIが通常`tei` CLIから、自分が修正するTEI Subjectの宣言・参照・依存・Source位置を発見する。書き換えたSourceへ戻り同一版を再解決する。実Toolの部分切断・`source-index`の参照0件・`inspect`によるSubject不存在を区別し、見かけの`ok:true`だけで対象が実在するとしない。#4577/#4584の回帰は正式採用まで別資格。
2. **実Function dogfood（#2586／#1251）**：mainへ入った#4539の`order_entry.recent_orders`実PostgreSQL Readを、通常製品`tei` CLI→選択Provider実Invoke→Query Source/params→Rowset→Function Contextまで繋ぐ。#4559の別Draftは同Functionの**生成read-only Go CLI**でSource→Target実行を検証した有用な対照群だが、Environment経由の実Provider選択・製品CLI結線・実Write拒否の動的検証・Owner受理は別。二経路の「同じ行数」をProvider同一性の代用にしない。
3. **Studio利用dogfood（#1824／#4515／#1124）**：固定SubjectをCLI/Studioから同じSource-backed `inspect`で確認する。#4597はPin/Unpin/Undo/ABAの**純粋状態モジュールだけ**で、`main.ts`のPin操作や実Windowsでの復帰・Grant/Source資格は未接続。#4570のX-TEA三視点Pluginは実Server／合成Workspaceの三視点→CRUD→Source位置ナビゲーション候補であり、Windows実Desktop、原典実Source、製品受理は未実証。両者はB1/B2を阻害しない後続dogfoodとして実Targetまで追う。

**MVPの最小利用単位**は、ひとつの実修正作業について「対象を見つける→必要Sourceを読む→変更候補と影響を確かめる→元Sourceへ戻る→実Builderまたは実Providerを呼ぶ→結果を同じSubject／Scopeで再確認する」。GUIやAIの説明だけで完了とせず、実Process／Consumer受領の観測値を使う。Studioの編集・保存・外部送出・SHO文書作成を、このread-only利用の必要条件にはしない。

### 15.9 信頼できる検収のための回帰衛生

CLI自己dogfood第78ラウンドと[Issue #4455](https://github.com/hat47x/tei-platform/issues/4455)では、`rea-evidence`を呼ぶ二つのテストだけがmainに入り、コマンド実装と依存パッケージは未統合ブランチに残ったことを実測した。この状態を「既知の赤」として恒久的に許容すると、Studio/Builderの実退行を識別できなくなる。実装統合かテストの一時隔離かは当該Ownerが決める。スタブを置いて「動く」ように見せて合格させない。

- **同一HEADの試験表**：GitHub上のPR CI、実行環境でのGo/Node/Windows/PG、mainの`repository-health`をそれぞれHEAD・Workflow／Case・失敗理由付きで分ける。未実行とskipをPASSに数えない。
- **失敗の原因**：実装欠落／テスト先行／Fixture Drift／Toolchain環境差／本来の回帰を分け、親Gateを不当に再定義しない。
- **Required集合と合格分母**：#1180/#2514のCase／独立Expectedを再利用。実行したCase 100% PASSでも、未読込Source、Required外に追い出した試験、Tool Reply切断、実Consumer未受領があれば上位Claimは未成立。
- **変更の品質**：Owner以外のブランチに混在させず、`main`との差分、exact HEAD、ドキュメント・実装・テストの採用状態を同時に明記する。PR #4598と#4593は管理対象が異なり、同じ受入条件の二重正本を作らない。

### 15.10 次の実装引渡しと製品化の停止線

**最短作業票**：

- **第1手：#4583／#4587**。B1-AでN0〜N3のSource→actual consumed input→Invoker→Artifact対応票を採り、追加されたN0生成同値検査の**新HEAD** CIを確かめる。B0の履歴的Greenで代替しない。
- **第2手：#4583／#2831**。B1-Bで既存Build Provider/Adapterの不足だけ実装。B2をStage1 TEI imageの実呼出しから起動し、B3のStage2 exeを実WebView2で確認する。外部Launcher二重Build・Graph外Node・古いbundleを独立負例にする。
- **並行第1手：#2586／#1251／#951**。実Readの通常`tei` CLI接続を最小の一Function／一Providerで行う。生成CLI #4559は別Targetの対照、X-TEA三視点 #4570はStudio Pluginの任意Consumerとして並走。既存Application API／Resolverを再使用する。
- **並行第2手：#3262／#3419／#4515**。同一Subjectを実CLI→Studioで再照合し、Pin Intent／再解決済みSource資格／実返信受領の寿命を別に確認。未評価、同名別Root、Workspace ABA、描画edge IDを意味Relation IDとする誤りを拒否する。
- **最終横断：#1163／#1119**。上記のうち同一Attemptで観測されたClaimをEvidence Packetへ。Stage1→Stage2 Desktopの製品資格と、Function実Provider Read／三視点Modeler／AI Harness／正式Owner Meaningを別々に示す。

**依存を増やさない**：AI生成Generatorの一般規約（G1）は既存担当の検討とし、dogfooding側で第二のGenerator標準を作らない。X-TEA移管、SHO、KON、外部Harness、B2C、全Target配布を初回StudioセルフビルドのHard Gateに追加しない。標準データ構造・Role/DSLの改良は、上記の実Source/Build/Readから実際に表現不能が見つかった場合だけ#2620/#988へ差分を返す。自然な認知順とノイズの少ない専門家可読表記を評価し、Goの内部実装都合でDSLを複雑化しない。

**判定（本追補）**：#4587の**旧固定HEAD B0**に加えて**新HEAD `708ca27e`／Windows CI #43385876034でN0のSource実再生成・使用TSのbyte一致・同Job実WebView2配信Byte検査が限定PASS**。#4539 mainの実Read、#4559の別Draftによる実PG生成CLI、#4570のServer／合成GUIは別々の限定実証。B1全工程BuildIntent、B2 Stage1実Process→Stage2 Windows exe、B3 Stage2実Consumer、通常`tei` CLI実Read、Studio Pin製品実装、X-TEA実Source、Owner意味受理は**今回NOT RUN／未資格**。計画の更新だけで実行・採用・配布を宣言しない。

<!-- tei-mvp-dogfood-20261113-loop-witness-review-v1 -->
### 15.11 再基準化：生成Inspector N0の現行実Windows PASSとB1の残り

[Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) の**新HEAD `708ca27eb39ae31a039565429876f214a421ca52`**で、[Windows Actions #43385876034](https://github.com/hat47x/tei-platform/actions/runs/43385876034)の生成版・通常版WebView2 Jobがともにcompleted/success。生成版JobではSourceに基づくInspector N0再生成と使用TSのbyte一致（SHA-256 `6d3dfe806ef758dc4746ccc34b5ae646533eb056b78cbbc098630993d384586b`）、実配信JS検査（682,327 bytes、SHA-256 `755e5e85f8487d4e5361fe4262c77595c3ebc048068f2647b0b27862de804299`）が同一Jobで確認されている。**この限定N0＋実Windows ConsumerはPASS**。旧B0だけの証拠ではない。ただしDraft未統合、同HEADでのTEI BuildIntentによるN0〜N3実駆動とStage1→Stage2 Desktopは未実施である。

B1の次の検収票では工程を**正本Source／実入力／実起動者／出力Artifact／実Consumer**の五列で固定する。N0=Inspector契約・transform→生成TS、N1=PoC B生成Go/TS、N2=Node24・固定lock・esbuild→JS、N3=nested `cmd/tei-studio` Go module・Wails・embed→Windows exe。現行`tei self-build`の単一Recipe/Output表現とCIの多工程を混同せず、既存BuildIntent/Build Execution/ArtifactSetへ接合可能なもの、薄いTarget Adapterが必要なもの、未表現・未観測のものを分ける。Source変更・生成器変更・依存lock変更・生成JSだけの旧版混入を個別に拒否する。

工程票の完成は製品PASSそのものではない。B2では**Stage1で構築したTEIの実Process imageが**Stage2のPlan解決と既存Builderへの要求を駆動したことを確認し、B3ではそのStage2実exeから同一生成部品を実Windows WebView2が消費する。外部CI・Pythonが二回のビルドを手配しただけならB2不成立。

### 15.12 dogfoodingの単位を「実際の作業一往復」にする

dogfoodingをコマンド一覧の操作確認で終わらせず、開発者や生成AIがTEI自身の設計・変更・検証を進められたかを見る。ただし、異なるSubject・別Attemptの成果を一件の一往復に合算しない。

| 仕事 | 一往復の開始・完了の形 | 初回に実証しないもの | 主担当 |
| --- | --- | --- | --- |
| **SELF-R：自分の設計を読む** | TEI自身のCLI契約の宣言・文書・実コマンドを固定実行物で発見→inspect/trace/source-index→原Source位置へ戻り、差分・診断を記録。既知Subjectと未対応Kindを別診断 | リポジトリ内の全MarkdownがTEI Roleとして読めること、全設計の意味受理 | #3149の既存実測を継続利用、#3262/#3419 |
| **SELF-G：部品を変えて自分で使う** | Inspector契約Sourceに非破壊変更→N0再生成→N2/N3生成→実Windows Consumerが新Byteを使用。B1成立後はStage1 TEIがStage2全体を構築し、同じ変更を再検証 | 初回から全Studio UIの自己記述、Goコンパイラの自作、すべてのPlatformでの配布適格 | #4583/#2831/#1824 |
| **SELF-D：一Functionで実DBを読む** | `order_entry.recent_orders`のQuery Source/明示Environment/選択Provider→通常`tei` CLIの実Invoker→typed params/実SQL/Rowset/Contextを受領。独立Readで同じ対象範囲を比較 | DB Commit、全レコード不存在、X-TEA別Queryとの同一視、Studio全CRUD | #2586/#1251/#951 |
| **SELF-S：Studioで固定対象を調べる** | 明示Subject Pin意図→Host `InspectSubject`実再解決→Source-backed Inspector→Source参照。Workspace A→B→Aと後着返信で現在資格を取り戻さない | 描画用edge IDの意味Relation化、PinによるGrant/AI外部送信許可 | #4515/#1824/#2516 |

SELF-Rは既存`.tei`とCLI実契約を先に扱い、`*.tei.md`の一般Markdown管理・Loader読取・Role解析を同一視しない。SELF-Gは現在実証済みのN0を第一対象にし、IDE全機能の完成を待たない。SELF-Dの実Read Referenceがmain統合済みである事実と、製品CLI実受領の未接続を区別する。

全仕事で、操作回数・最初の有用な応答までの時間・再試行回数・対象へ戻れなかった理由・Source改版時の誤成功・必須試験のSKIPと未実行を記録する。速度の基準値は事前に固定せず、正しさの検証と実測性能を別表にする。Cache/Incrementalのcold/warm比較と不正skip検知は#2600の既存Ownerへ渡し、初回B1/B2のHard Gateにはしない。

### 15.13 Build Graphの完全性を三種類の証拠に分ける

[#4486](https://github.com/hat47x/tei-platform/issues/4486)が示したとおり、**子Processの申告と成果物digestだけでは、未宣言の工程やstate共有の不存在は証明できない**。最初に主張する範囲W（OS、Process、Read/Write/Network、実toolchain、対象Workspace）を明記する。

| 証拠区分 | 確認できること | それだけでは言えないこと |
| --- | --- | --- |
| Declared | Build Graphの型・選択・依存・Output roleが整合する | 現実にすべてのInputを消費したこと |
| Observed | entryがbyteを読み実Processを起動した、実Artifact/Consumerが一致した | 監視していない子Process・隠れた入力／書込が無かったこと |
| Enforced（限定W内） | OS等の境界によって、指定資源への未宣言アクセスを実際に禁止した | 観測・隔離していない読取、ネットワーク、別OSでの同等保証 |

#4486のLinux user/mount namespaceで負例が落ちた**限定実測**は、Windows WailsのBuild全体に自動移転しない。B1/B2で境界を強制できない場合は`unknown/unperformed`として保持し、Stage1→Stage2の**実再入**と、Build閉包の**強制保証**を別々に判定する。新Sandbox Engineや全OS同時実装をMVPの追加必須課題にしない。OS境界を使用した場合はObserver/Process/Artifactのexact版とscopeを#1163 Packetに記録する。

既存のL1/L2/L3は再定義しない。Stage1 Image digestと実Process Imageの一致、選択Builderと実Invoker、Nested module、実生成Desktop、Source Closureに未知が残る場合は、限定PASSと未確認を併記する。内容一致、Graphの整合、Stage再入、Seed Trust、実Host利用許可は異なる主張である。

### 15.14 誤成功を修正対象として循環させる：MVPドッグフードの運用

一つのdogfooding Attemptで見つけた不具合は、**再現のための固定入力→実Observed→独立Expected→最初に途切れた辺→既存Owner→次の確認試験**の順に切り分ける。新しいTriage Ledgerは作らず、既存#3149の実測記録と#1163のEvidence Packet、修正先Issueへ残す。

[#4455](https://github.com/hat47x/tei-platform/issues/4455)のように**テストだけがmainに入り実Commandが未統合で常時赤になる例**は、Baseline failureとして出典と現在性を固定し、全体をGreenと偽称しない。実装なしの成功スタブ、既知赤の無条件SKIP、別PRのPASS合算は禁止。修正Ownerは、対象実装を統合するか、未実装の契約をテスト対象から明示的に除外するかを選び、変更後のmain exact HEADで再検証する。dogfooding担当が独断で機能の意味を確定しない。

Studioの#4597 Pin stateは状態遷移だけのDraftであり、実`main.ts`/Inspector/Windowsへ接続されていない。Pinしたというユーザー意図はSourceが改版しても残せるが、旧Reader Replyや元の現在資格を復活させない。SELF-Sを今後実装する際も、実Root/Subjectを再解決したこと・当該Source改版を観測したこと・現在のDisclosure/Grantを確認したことはそれぞれ別に示す。

**近接する実行順**は、(1) #4587の現HEAD限定PASSを#4583 B1-Aの入力証拠として固定、(2) B1-Bの既存Builder/Adapter Fit/Gapと製品CLI実Readを並行、(3) B2/B3の実Desktop再入、(4) SELF-R/SELF-G/SELF-D/SELF-Sの利用実績を既存Packetで比較、の順である。#4359のDSL構文選定、#2620の自己記述、#2600のCache性能は**実際に表現できない事象や誤再利用が判明した場合の既存改良先**とする。Source表現の可読性は専門家の認知順を最優先し、Go構文に引きずられた改変は求めない。

**この追補の証拠上限**：#4587の新HEAD/Windows CIを既存PRから参照し、#4486/#4455/#4597等の現行Issue/PRとのFit/Gapを整理した計画変更。今回独自のGo/Node/Windows/実PG/実Sandbox/Studio/Harness/Owner意味受理試験は**NOT RUN**。既存の限定PASSは保持し、単一BuildIntent Stage1→Stage2 Windows Desktopは未資格。

<!-- tei-dogfood-20261113-b1-observation-role-ux-nextpass -->
### 15.15 新B1-A実測から次の一手を決める（2026-11-13、PR #4587固定HEAD）

[Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) exact HEAD `d7ad13ceabc39b3917a129409630879564f8384c` の [Windows CI #43388804188](https://github.com/hat47x/tei-platform/actions/runs/43388804188) では、generated/ordinary WebView2 Jobsがsuccess。生成版では `b1-stage-input-observation.json` をArtifactとして出力し、N0 Inspector Source/Transform/Generated TS、N1 PoC B fixture/生成Go+TS、N2 Node lock/生成JS、N3 root+nested Go module/JS+生成Go/実Windows exeの**指定ファイル**のSHAを実測した。実exe SHA-256 `9c86cd2b4e3894eb9dcca1f5c7fd5a7ed18d0c274af068a83406e9f25967f437`、配信JS SHA-256 `755e5e85f8487d4e5361fe4262c77595c3ebc048068f2647b0b27862de804299`。これらの「指定ファイル観測＋WebView2実受領」は限定PASSとして保持する。

**ただしこの観測票の `qualifiedBuildIntent=false`／`dependencyClosure=unknown`／`ownerAcceptance=not-evaluated` を維持する。** CIが実行した外部Go/Node/Wails、間接import/lock/CAS/Embed、Process image、OS境界、外部入出力をすべて網羅したという主張ではない。#4486の観測・強制区分と結合せず、指定SHAの存在をGraph完全性に昇格しない。

**次の一件（B1-B）**：新しい中間Graph Schemaを先に設計せず、#2831/#4583の既存 `BuildIntent → Resolve → Builder`、#1080/#1097のBuild Execution・ArtifactSet・subject bindingを調査する。まずN0だけで、(i)選ばれたBuild Subject/Source/Toolchain、(ii)実Invocation/入力、(iii)生成TS artifact/member、(iv)N2の実消費の同一性を**同じAttempt**で接続する。既存型が受け付けないN1〜N3は `unsupported` と分類し、解消すべき最小Target Adapter一件を特定してから実装する。`tools/reference-build-execution-binding/main.go` の `package main` の参照型を直接製品ライブラリとしてimportできると仮定しない。必要な抽出／Adapter移行はOwnerが差分で決める。

**B1-C→B2→B3**：N0〜N3の因果・Source/Artifact role・実Invokerが一つのBuild Attemptで接続されてから、WindowsでStage1 TEI **実Process image**にStage2計画の解決・Builder実発行を担わせる。Stage2 exeを別AttemptのWindows smokeへ渡し、そのexeが同じ生成Inspectorを実使用することを検証する。初回は実行可能な一つのWindows構成に対象を限定し、multi-OS、全Plugin配布、汎用Cache最適化をHard Gateにしない。旧bundle、未宣言Node step、選択B/実A、Stage0 Launcherが2回builderを起動するだけの各負例は#1180/#2514の既存Expectedへ引き渡す。

### 15.16 Plugin-firstで「作るための部品」と「動く成果物」を分ける

[Draft #4601](https://github.com/hat47x/tei-platform/pull/4601)の用途別Role分離を、MVP利用体験の**選択・実使用の比較対象**として採用候補にする。Authoring／Generator／Runtime Provider／Presentationは新しいCore固定enumではなく用途ごとの役割であり、一つのBundleが複数役割を担ってよい。**Stage1のGeneratorがStage2の配布実行物に必ず含まれる必要はない**。逆にStage2の実行に必要なRuntime Provider・資産が欠落したときは、Generatorのビルド成功だけで配布可能としない。

| 判別する構成 | 最低限の確認 |
| --- | --- |
| GeneratorのみStage1で選択 | 生成したbytesとsource/transform pinを照合。Stage2に不必要なGenerator実装が同梱されなくても実Consumerが動作する |
| Runtime ProviderをStage2が実選択 | Contract/BOM上の選択と実Process/Call site、artifact member、Host側の現在利用資格を区別 |
| Build Subject=Studio exe | 非PluginのTarget実行ファイルを偽Plugin IDで束縛せず、BuildIntent→ArtifactSetに実Targetを持たせる |
| X-TEA三視点Plugin | #4570の合成/Serverの成功は実Windows native Pluginの製品受入ではない。原典のData/Function/Business・CRUD・項目逆引きを#1124で別途検収 |

この整理で、Everything is Pluginの**実装・構成原則**と、すべてをStudio実行物に詰め込む誤解を切り離す。Plugin選択#951/#1016、CLI/Studio実Invoke#1251、Build#2831/#4583、X-TEA#1124のOwnerを変更しない。Plugin Role名を増やしただけでは実Target/Grantの資格は生まれない。

### 15.17 人間・生成AI双方の「実作業」を、AIなしでも再現できる基線から評価する

[協業UX計画 Draft #4605](https://github.com/hat47x/tei-platform/pull/4605)のHuman-only／AI-only／Human+AIを、SELF-R/SELF-Sの利用環境別観測に接続する。**最初にAIや外部Harnessなしで同一Subjectを発見→Inspectorで確認→参照元へ戻る**最短操作を成立させる。次いでPin Intent、Task/Activity、用途限定Handoff、AI差分候補、通常の開発レビューへ段階拡張する。Focus（一時対象）/Pin（明示意図）/Activity（作業文脈）/Review（変更の採否）は異なる。新たなTask正本、Approval Engine、Agent Hostは作らない。

最小圧力試験は、同じ `Workspace/Subject kind/id/Source Revision` について（a）CLIだけ、（b）実Wails UI、（c）任意AI Harnessの三経路から、**同一意味の必要情報へ辿り着けるか**を比較する。ただし同一Subject・Source範囲・Grant・実Reader受領が揃った経路のみ比較適格。CLIの合格をAIの情報完全受領へ、Pinの合格を変更適用資格へ転用しない。描画用Relation edge IDを意味IDに昇格せず、複合キー・多重Relation・参照0件／未読込を区別する。

**REA/X-TEAの追加圧力**：[main統合済みREA R1/R2](https://github.com/hat47x/tei-platform/pull/4548)と[Draft #4603](https://github.com/hat47x/tei-platform/pull/4603)のR3独立Consumer検収を、将来のSELF-R/SELF-Sへ**任意の現実的題材**として接続する。同一EvidenceのObservation 1＋有向Relation 1を通常CLIと独立Studio/Transport Consumerが実際に受信できるまで二Consumer合格とは呼ばない。未確認の旧新Function対応、手作業とFunctionの違い、原典三要素分析法の意味を推測で埋めない。SHO保存再開・KON・B2C・実DB Writeはセルフビルドの先行条件ではない。

### 15.18 Failure・実Read・Evidenceの一往復を止める条件

実Readの製品CLI接続（#2586/#1251）では `Query Source→明示Environment→選択Provider→実Invoker→typed SQL/params→Rows→Function Context→Consumer` を同Attemptで照合する。Rowset 0件、NULL、部分取得、権限拒否、未取得は別結果。#4559の生成read-only CLI成功は通常 `tei` の実Read資格の代替にしない。将来の編集操作はPending ChangesとCommit/Receipt/独立再Readを分離し、初回Read-only dogfoodのGateにしない（#4496）。

[Draft #4602](https://github.com/hat47x/tei-platform/pull/4602)のHook Failure保全を横断の**拒否条件候補**として再利用する。内側の `effectUnknown`／`lookup_first` を `warn` や業務不成立へ降格させず、照会前の自動再試行・後続Effect継続を禁止する。これは局所Failure変換のPRであり、実Command/DB/Receipt/全Lifecycleの検証済み資格ではない。#1129/#1174に判断・試験を委ねる。

各dogfood結果は#1163の既存Evidence Packetで `Source/Subject/Required/Selection→actual invocation→Consumer receipt→independent expected→first missing edge` をClaim相対に突合。Source閲覧の可読性、読取完結までの操作数・所要時間、偽成功、ビルド待ち時間のcold/warm計測は別指標として保持。外部根拠（OKF等）の版・引用、AI候補、通常のOwnerレビュー、実実行権限は別管理とし、生成AIの誤推測対策として承認階層を増殖させない。

**この追補の上限**：#4587新HEADのWindows実測、#4601/#4605/#4603/#4602等の既存PR記録を**文書に反映**したもの。今回この文書を用いたGo/Node/Windows/PG/実Harness/OS分離・実Stage2セルフビルド試験はNOT RUN。mainへの自動統合、正式DSL採用、Owner意味受理・配布資格の付与は行わない。

<!-- tei-dogfood-20261113-causal-consumption-and-operator-loop-v1 -->
### 15.19 B1-Aの更新：「検査済みTSを配置した」から「内容が使われた」へ（2026-11-13）

[Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `7babc6ad889960c5e75c1c3cbdd00a1518adeec5` の [Windows CI #43394244960](https://github.com/hat47x/tei-platform/actions/runs/43394244960)では、N0 Generator実行→一時TS生成→チェックイン版とのbyte照合→**生成した実ファイルを`inspection-reader.generated.ts`へCopy-Itemで配置**→配置後hash再照合→後続Node/esbuild、生成版Wails Desktop/WebView2へ到達。生成版と通常版Jobがcompleted/success。N0 SHA-256 `6d3dfe806ef758dc4746ccc34b5ae646533eb056b78cbbc098630993d384586b`、生成bundleは682,327 bytes/SHA-256 `755e5e85f8487d4e5361fe4262c77595c3ebc048068f2647b0b27862de804299`、当該HEADの生成exe SHA-256は`ef545b98746a97dac27aff587b61dada206df959f034f97ad07d8397ca2b7cf0`。以前の`d7ad13ce` HEADのexe digestを流用しない。

この限定実証で、N0生成とWorkbench入力配置の**実file handoff**は先行した「チェックイン版との一致検査のみ」から進んだ。ただし、`Copy-Item`先をesbuild内部が期待どおり読み、変更したN0意味がbundle→embed→実UIへ**因果的に伝播すること**、Go/Nodeのtransitive dependency closure、TEI BuildIntentのN0〜N3実駆動、Stage1再入／Stage2 Desktopは別Claimである。

**次の局所介入実験案（Owner #4583、Scenario #1180／独立Expected #2514）**：
- **DF-C01 基線**：同一exact HEAD／同一Source Contract／同一生成TS／N2 JS／N3 exe／実Windows WebView2のhash・実Consumer応答を一Attemptへ束縛。既存B1-A票を使い、新Ledgerを設けない。
- **DF-C02 正方向の変更**：受理済みSourceを改変せず、一時隔離FixtureにInspector契約の互換性を保った**観測可能な変更**を与え、事前にExpected変更箇所を固定。N0生成TSの差→N2 bundle実差→N3 exeの実再構築→Inspector実応答の差が同じ原因から説明できるか確認する。出力hashだけ変わり実応答が変わらない場合は意味伝播PASSとしない。
- **DF-C03 負方向の混入**：古い生成TS、古いbundle、実Consumerが読むAssetのどれか一つを別版へ置換し、誤って一致・成功と判定しないか確かめる。Buildタグ、nested Go module、外部Node/esbuild stepの欠落も既存BD負例と突合する。
- **DF-C04 因果の範囲**：実使用した入力・Processを追跡できた範囲でのみObservedと記録。未宣言入力の不存在は、指定範囲Wで実際に強制した場合だけEnforcedとする。試験が利用しない隠れた分岐や未読込Sourceまで完全としない。

DF-C01〜04は**新たなテスト実行結果ではなく、次の実装・テストへ渡す独立Expected案**。B1-Bの最小Adapterで、一つのN0→N2辺の実Builder選択/起動と生成結果の因果関係を確認してからN1/N3へ拡げる。

### 15.20 最小の利用者仕事を、Sourceへ復帰できるかで測る

人間とAIは同じread-only Operation/Readerを使い、**利用体験の合格を出力JSONの成立だけで代替しない**。まずAI OFFで一つの実Subjectを起点に `commands → catalog → inspect → trace/source-index → Source位置へ戻る` を再現する。StudioではSource/Graph/Inspectorの一時Focusと明示Pinを分け、移動後の再Inspectで同じQualified Subjectを確認する。外部Harnessはその後の限定Context受領だけを独立評価し、Host Permission・Accepted Meaning・実Applyを付与しない。

| Probe | 起点・独立Expected | Reject / 保留 |
| --- | --- | --- |
| **DF-R01 既存Subject** | `order_entry.recent_orders`等、実Sourceに存在する既知IDを固定し、実Source/Span/Source Index版まで復帰。CLI側とStudio側が別Attemptなら別票 | 単なる`ok=true`、同名別Rootへの再束縛、Index一致だけで現在Grant |
| **DF-R02 不存在 vs 参照0件** | 現mainに統合された[#4584](https://github.com/hat47x/tei-platform/pull/4584)の修正を用い、改名後の旧IDは`SUBJECT_NOT_FOUND`／exit 1、存在するが参照0のSubjectは空参照を正しく区別。Unsupported Kindはexit 2 | `references=[]`をSubject不存在とする、または不存在なのにsuccess |
| **DF-R03 表層Sourceの可読性** | 同じ意味の既存DSL／Markdown糖衣候補を専門家の認知順で読めるか比較し、元表層・byte span・NULL/未知を保持。新`rule`構文は[#4405](https://github.com/hat47x/tei-platform/pull/4405)の独立Draftとして評価 | 未採用文法を通常`workspace.Load`の実受理とみなす、保存時に自動整形する |
| **DF-R04 AIへの限定Handoff** | 人間が固定したSubjectと用途相対Required SourceのみをAIが参照し、提示するSource引用/差分候補を通常レビューへ戻す。AIなしで同等の事実へ到達できる経路を先に確認 | 未解決Source/Policyを補完して回答、古いReply、AI候補の自動適用 |

測定は「最初の有用な根拠までの時間」「必要な画面/CLI操作数」「正しい元Sourceへの到達」「不存在・Unknown・未取得の誤成功数」「人間の候補採否」とし、頭数の多い架空ベンチマークを作らない。対照は同じSource版と問い相対Required集合でのみ比較し、AI/GUIの成功をCLI資格へ合算しない。

### 15.21 B1-Bの現行実装Fit/Gap：何が製品型にあり、まだ無いか

現行mainの`internal/buildintent/intent.go`と`resolve.go`、`catalog.go`、`cmd/tei/cli_self_build_outer.go`、`tools/reference-build-execution-binding/main.go`、#4587のWindows Workflowを静的照合した。

| 実在する入口 | 確認できる範囲 | MVPに残る断線 |
| --- | --- | --- |
| `buildintent.ParseIntent/Resolve` | Source Resolver／Builder Resolver／Dependency Resolver／Target Catalogのportから、exact Planを導出する。Command recipeの概念はある | 現行`BuildIntent.Validate`はSubject kindを`plugin`に限定。**Studio exeを仮のPlugin IDで通すことはしない** |
| `tei self-build`外側 | 明示`-child`実行とIntent／Resolver／Planの限定照合。qualifiedはfalse | Stage1 TEI imageがN0→N3を自ら解決・実行する完成した製品入口ではない |
| `reference-build-execution-binding` | ArtifactSet/BuildExecution/Subject BindingのReference例を保持 | `package main`の参照実装をそのまま`internal`の製品APIとしてimportできない |
| Windows Workflow #4587 | N0実生成・N2ファイル配置・外部Node/esbuild・nested Wails・実WebView2試験 | CIスクリプト自体はTEI BuildIntent/正式BuilderによるN0〜N3の実駆動ではない |

既存#2831/#4583のOwnerが、**一成果物のBuilder接続を最小実装して通す経路**を優先する。Subject一般化・Target Adapterが必要なら既存Build Execution/ArtifactSetとの整合を差分に限って示し、先に巨大な多工程Graph ABIを採用しない。非PluginのexeとStage1時のみ必要なGenerator、Stage2 Runtime Providerの役割を区別する（#4601）。今回の静的確認は製品実Buildの成功ではない。

### 15.22 実装受入の停止条件と引渡し

一つの機能に対して、**Source/宣言を見た→実Processが読んだ→成果物が変わった→実Consumerが受領した→ユーザーが元Sourceへ戻れた**を同一Attemptないし因果で明示した連続Attemptで確認する。異なるAttemptをつなぐ場合、親Child関係・Stage1 image digest・再使用したArtifact/Workspaceの版と完全な受渡しを明示し、単純なhash等値だけでは因果としない。Stage1とは別の外部Launcherが二回Buildした場合、Stage2 L3は不成立。

**Stop / 未資格**：Subject不在または曖昧、必要Source未ロード、Build選択Bと実Invoker A、N0旧TS／N2旧bundle、後着Reader Replyの現在資格不明、独立Expected未固定、必須Case SKIP、Build Graph外工程、実DB selectedとactual instance不一致、`effectUnknown`の無条件再試行。どれも単にwarnに落として全体PASSを返さない。新たな製品Gateではなく既存#1119/#1180/#2514の判定へ渡す。

**既存Ownerへの最短引渡し**：#4587の実N0→N2ファイル受渡しを#4583 B1-Bの入力証拠とし、#2831がStage1の実Plan/Builder呼出しを引き受ける。Source復帰の誤判定は#3262/#4515と#4584の既存CLI契約に沿って評価。AI協業のFocus/Pin/Activity/Reviewは#4605へ、Rule表層・Formatter/zero-writeは#4359/#4366へ、実PG Readは#2586へ、それぞれ別の受入票として渡す。シナリオとExpectedは#1180/#2514、実Evidenceは#1163、性能は#2600へ置き、第二の管理体系を作らない。

**今回の資格**：#4587固定Windows CI、現行main Source、他DraftのSource/Planを読み直した**docs-onlyの計画更新**。DF-C01〜04/DF-R01〜04は未実行の次段試験案であり、実Go/Windows/Node/DB/Harness、Owner業務意味受理、B1-B/C・B2・B3、配布品質、Stage2資格は**NOT RUN / UNKNOWN**。

<!-- tei-dogfood-20261114-actual-use-product-boundary-v1 -->
### 15.23 現在の製品資格を再基準化する（2026-11-14）

§15.1〜15.22は**それぞれの当時のHEADと試験結果を示す履歴**であり、この節と以降を現時点の判断基準とする。新しい局所PASSを、旧HEADの結果や別PRの成功へ足し合わせてMVP完成とはしない。実行されていないCaseは従来どおりNOT RUN／UNKNOWNで記録する。

| 現在の境界／受入材料 | 2026-11-14に確認できる限定実績 | 製品・統合への未成立 |
| --- | --- | --- |
| **H0/H1 Studio** #4587 | HEAD `357345d73b3ab74d67ec8bda675fcd63768e9c48`で12 Workflow中**11 success／1 failure**。H0はN0生成TSからN2 esbuild選択入力へのRole/byte/同Attempt handoffを導入。失敗はWindows WebView Smoke Workflow側で、既存生成版局所ログの成功を保持 | このHEADでordinary＋generated両Jobを一括PASSとはできない。BuildIntent駆動N0〜N3、Stage1→Stage2／B3は未実施。前HEADのGreenを新HEADへ移転しない |
| **N0実Child** #4587/#4583 | 別HEAD `24bfaed8`の[Windows CI #43450255223](https://github.com/hat47x/tei-platform/actions/runs/43450255223)は7 Workflow success。実`tei self-build` CLIから別ProcessのN0 Generatorを起動し、生成TSと報告/実disk digestを比較 | 指定`-child`は正式なBuildIntent選択Builderではない。Stage1で生成されたTEI imageによる実再入でもない |
| **宣言→Resolver→実Child Pin** #4634 | HEAD [`7d6a1238`](https://github.com/hat47x/tei-platform/commit/7d6a1238e6efbd83fb2bd4cfda9667c181567920)の**8/8 Actions success**。既存Builderの宣言整合、Resolved Builderの実起動前Digest検査を同一HEADに集約 | Plugin主体の限界があり、非Plugin Studio Subjectの正式BuildExecution/ArtifactSet、N1/N2/N3実Builder起動は未受入。CallerのCatalog Trust、OS Loader read瞬間、完全依存閉包を保証しない |
| **実PG Browse RA-0/1/2** #4644 | 統合試験HEAD `b5c23044`でQuery入力宣言、Executor前の型拒否、使い捨てPostgreSQL16の参照Readが**3/3 workflow success**。RA-2は親＋7 subtest非SKIP | 積上げDraftでありmain製品`tei` CLI実Readや二つの異質Consumerの資格ではない。基底RA-0のBrowser→API Binary依存除外は別Job失敗（#1182/`sqlgen`）を残す |
| **Function Context被覆** #4647 | 実PGで観測した`ACCESS SHARE`、`EXPLAIN`、`row_security_active`、関係選択等の制限を**観測できた範囲だけpartial**にするW1〜W3の実装/テスト。Draftの同HEAD限定CI報告あり | Native SQLに隠れた述語が残るため`complete`／`EmptyJustified=true`を推論しない。W4/結果列由来、製品CLI、Owner Grantは別 |
| **Toolchain / Staged Contribution** #4648/#4646 | Go1.26.11と1.27.0で同一Planの成果物bytesが異なり得ること、及び同一MeaningにEditor/Build/Runtime/Test固有契約を段階別に対応させるReferenceを別々に実証 | toolchain申告の照合≠実OSによる実行時pin／Seed Trust。共通Meaning版一致≠Stage2実配布／実Plugin Loader。いずれも初回P0へ新Hard Gateを足さない |

**現時点の最重要未接続辺**は、正式な**non-Plugin Studio Build Subject**を既存BuildIntent/BuildExecution/ArtifactSetへ結び、同一AttemptでH0 N0生成TS→N2選択esbuild入力→H1 N2 JS→N3 embed→実Builder Childを検証し、**生成Stage1 TEIがStage2 Desktopを実Buildし、そのStage2 exeがWindows WebView2で利用される**ところである。異HEADの局所Pass、CI Job全体のfailure、Draft未統合を一つの「実現済み」に丸めない。

### 15.24 最短の実装縦切り：non-Plugin Studioを架空Pluginにしない

#4583/#2831をP0、#1080/#1097を既存Build Execution/ArtifactSet境界として、工程を次の一手ずつ実証する。現在の`BuildIntent.Subject.Kind=plugin`や`plugin.BuildPlan.Plugin`は**非Plugin Studioの正式契約としては不足**する。CLIの`go-command` recipeが存在することだけではnon-Plugin Build Subjectが受理されたことにならない。新しいRunner/Registry/独自Host/一般化した第2Graph Engineを作らず、まず既存契約が受け取れない部分を明示して最小Adapterを決める。

| 連番 | 既存Ownerに渡す最小差分 | 同じAttemptの独立Expectedと拒否 |
| --- | --- | --- |
| **DG-0** | 非Pluginの`Studio Desktop executable`を正式Target/Subjectとして表現し、選択Catalog→Plan/BuildExecution→ArtifactSetの既存契約とのFit/Gapを固定 | `Subject.Kind=plugin`へ仮IDを割り当てた成功、Subject未解決、誤Targetを拒否。Owner未決なら`unsupported` |
| **DG-1** | #4634の選択Builder pinを再利用し、N0生成結果→N2入力選択を実行前後で照合。#4587 H0のRole/Path/HEAD/Attempt/Metafileを利用 | 正しいSHAでも別role/path/Attempt、旧TS、Selected B/Actual Aを拒否。変更した入力がConsumerの観測可能な差になるかは別介入DF-C02 |
| **DG-2** | N2のNode24/lock/esbuild→JSとN3のnested Go/Wails/module/tag/embed→Windows exeを実Builder、選択Artifact、消費したbyteで照合 | 旧JS、別go.sum、Plan外step、別build tag、出力とEmbedが異なる場合は不合格。Toolchain固定を含める範囲は#2831/#1119 Owner判断 |
| **DG-3** | 生成されたStage1 TEI **実Process image**自身が、Stage2 Studio用Plan解決→Builder実呼出しを行い、Stage2実Artifactを産出 | Stage0 Shell/Pythonが2回Builderを呼ぶだけ、Stage1 imageが別物、Stage2の実Builderが未観測ならL3不成立 |
| **DG-4** | DG-3で生成した**そのStage2 exe**をWindows WebView2で起動し、同Stageの実Inspector/JS/Bridge受領を独立Expectedで検証 | H0/H1で起動した別exe、旧JS、Server成功だけ、未起動/タイムアウトをStage2 PASSに転用しない |

各工程で`Declared / Observed / Enforced`の区分を保持する。Process起動前のChild byte照合は有効だが、OS Loaderの実読込瞬間の一致、未観測のread/write/network、暗黙のNode/Go依存、外部資産の完全閉包まで成立したわけではない（#4486/#2595）。Env/Toolchain/OSを明示し、実際に強制できない部分は`unknown`として残す。Go単一バイナリの**配布方針**は、明示Toolchainが必要な**build実行時**と矛盾しない。

### 15.25 一Functionの実Readを、被覆・現在権限・実Consumerへ接続する

SELF-Dの最短実装を`order_entry.recent_orders`に固定する。#4644で得た**RA-0 Source宣言／RA-1 Executor前の型拒否／RA-2実PG16 Reader**は、#2586の次段**Product CLI R0**へ渡す入力証拠であり、Referenceの合格を製品適格へ昇格させない。

R0の受入は同一問合せ・同一Source/Environment/Target・選択/実Provider/Instanceの下で、`Source Query→typed input→実SQL/Bind→実Rowset→Function Data Context→通常tei CLIの応答`まで一往復させる。最初はread-onlyで、Commit/Row Edit/Workbench SQL Console/正式GRANTは別Ownerへ置く。独立Readerは利用可能な場合に参照するが、違うFixture／SQL／RLS scopeの結果を同一Expectedとしない。

**被覆の保守性をdogfood品質とする**：RLS、View、Relationの変化、LIMIT、パーティション、取得条件を実観測できれば`partial`と理由を残す。Native SQLの関数やSession設定に隠れた述語、宣言外の読み、未取得があり得る範囲は`unestablished/open`。取得0行、NULL、権限拒否、実Provider timeoutは別種の応答。0件を「全体に該当なし」、Providerで読めたことを「現在開示可能」とはしない。#4647のW1〜W3を実装Referenceとして再利用し、W4と現在Grant/用途別Disclosureは別検証にする。

同じFunctionをCLI・Studio・将来のHarnessへ投影するときは、実Reader・Source/Query Revision・Row Scope・Provider/Instance・Context occurrence・開示範囲を各Consumerについて確認する。CLI一Consumerの成功をWeb/Studio二Consumer成功へ合算しない。実DB書込は#4496/#1174のCommit/Receipt/独立再Readへ分離する。Browser→API Binaryの既存依存監査失敗（#1182）は別Gateで可視化し、Scopeを限定したRA-2 Greenで隠さない。

### 15.26 人間・AI双方の一往復を実装側の負例へ降ろす

SELF-R/SELF-Sの初回合格は**AIなし**で、一つの固定`Workspace/Subject/Source Revision`から `catalog→inspect→trace/source-index→元Source位置`へ戻り、根拠・未解決・Source版を確認できること。次に実Wails Studioで同じSubjectをRoot/Hostから再解決して調べる。AI/TAI/DSHは、実際に解決できた**限定Contextを人間が選択して渡す**追加Consumerとして試す。外部Harnessの起動・AI候補・採否・Apply/Effect/Receiptは別段階とする。

Focus（一時選択）、Pin（対象への意図）、Activity（作業文脈）、Review（採否）を分ける。Pin意図はSource改版後も残してよいが、現在のSource/Authority/Disclosure資格は再検査が必要。#4597のlocal stateだけで実`main.ts`/Wails Host/現在Grantの受入とはしない。描画Graphの`parent:`等は意味Relationのoccurrence IDではない。同名別Root、複合キー、参照0件／Subject不存在、Graph多重辺、後着Reply、A→B→Aを既存#4515/#3262/#2516の負例で切り分ける。

利用性は`(1) 正しい元Sourceへ戻れたか、(2) 最初の有用な証拠までの時間、(3) 操作数、(4) 対象取り違え/未解決の偽成功数、(5) 有用な候補を人間が採否できたか`を同Subjectで比較する。数値目標やAI優越を事前に捏造しない。Go要素をDSL表層に露出させず、専門家が読む順（対象・条件・判定・結果）でSourceを確認する。Markdown/Graphviz/chain/SQL糖衣の保存byte、Meaning ID、Source spanを混同せず、未採用の#4359/#2620を製品Grammarとして扱わない。

### 15.27 横断の停止線・計画引渡し・CI再資格

- **最優先の手順**：#4587の現在Windows failureをexact HEAD/Job/失敗理由ごとに修復・再走査→#4583 DG-0→DG-1（N0→N2）→DG-2（N2→N3）→#2831 DG-3（実Stage1→Stage2）→DG-4（Stage2実Windows WebView2）。#4634のPlugin主体検証は前段の既存実装に再利用するが、別HEAD間の結合をせず一Attemptで再検収する。
- **並行の手順**：#2586のRA-0/1/2基線→通常製品`tei` CLI実Read→#4647被覆Observationの限定連結、#3262/#4515の固定Subject再解決とread-onlyの実作業。#4646の段階別ContributionはPlugin適合のReferenceとして利用し、最初のStudio Buildの必須完了条件にしない。
- **既存責務を維持**：#1180 Scenario SSOT、#2514独立Expected/盲検、#1163 Evidence Packet（exact HEAD＋Attempt＋Source/World/Artifact/Toolchain＋実Consumer）、#1119 Gate、#2595実消費閉包、#2600増分性能。各レーンのRepo/Owner/Current Authorityを勝手に統合しない。
- **誤成功を拒否**：必須CaseがSKIP、別HEADのCI成功の流用、Runnerが生成Artifactを読んだという自己申告のみ、Child実起動前pin一致からOS Loadと現在Trustを推論、`EmptyJustified=true`の無根拠な付与、古いSource/Grantの自動復権、`effectUnknown`の黙示再実行、baseline赤(#4455)を無条件合格とする、外部Launcher二回buildをStage2実再入とすることを禁止する。
- **依存の増殖を防ぐ**：X-TEA/REA、SHO、KON、B2C、実Releaseの外部Readback、全Target配布、全OS Sandboxing、Studioの外観Themeや全AI Harnessの完成を初回セルフビルドのHard Gateに追加しない。必要な成熟要件はそれぞれのOwner/別Claimへ渡す。

**本§15.23〜15.27の資格**：新規Go/Node/Windows/PG/OS isolation/Agent試験を実行した報告ではない。既存PRとexact HEADのCI、機能Ownerの現行記録から、dogfooding計画の現在の境界・独立Expected・最短着手順を再基準化した**docs-only提案**である。B1非Plugin全工程、Stage1→Stage2 Desktop、Stage2実WebView2、通常`tei` CLI実PG、Studio実Pin/現在Grant、Owner意味受理は本追補では**NOT RUN/UNQUALIFIED**。


<!-- tei-dogfood-20261114-dg0-codefit-qualification-v1 -->
### 15.28 最新のWindows検収：外部OS Probeと製品操作を切り分ける（2026-11-14）

[Desktop Draft #4587](https://github.com/hat47x/tei-platform/pull/4587)の旧HEAD `357345d7`では**12 Workflow中11成功／Windows Workflow 1失敗**だった。ただし失敗は通常版JobのGUI操作前にあるPowerShellのOS Version文字列取得での15秒Timeoutであり、生成版Windows WebView2 Jobは成功していた。これを「通常版GUIが不正」とも「全WebView2成功」とも判定しない。

新修正HEAD [`9b58533df8764a74c578d478d8c6ee92a382642e`](https://github.com/hat47x/tei-platform/commit/9b58533df8764a74c578d478d8c6ee92a382642e)は、**OS版の診断取得だけ**を外部PowerShellからPython `sys.getwindowsversion()`へ置換。2026-11-14の照合時点でこのHEADの`TEI Studio Wails Desktop WebView smoke` Workflowは**completed/success**、全12 Workflowは**10成功／2 in_progress**。実Windows GUI/WebView2 Workflow成功は当該新HEADの限定PASSだが、全CI Greenではなく、Builder・Stage1→Stage2 Desktop・G4までの昇格を意味しない。新HEADの未完了CIは完了後に再確認する。

**dogfoodingの判断**：診断用子ProcessのTimeoutは「必要な観測が完了しなかった」という試験Attempt失敗を示す。製品GUI動作の故障とは区別する一方、GUI成功を推測で補完してはならない。修正の影響をOS Probeのみに局所化し、既存Inspectorの動作、生成JS digest、Bridge/IPC、実exe、WebView2の検収条件が保持されたかを確認する。OS記録もEvidenceの実取得方法を示すが、Build ToolchainやSource完全閉包の証明にはならない。次の実装優先はCIが完全Greenになること自体ではなく、#4583のnon-Plugin DG-0→DG-4である。

### 15.29 DG-0を実Go型に即して再定義する：RecipeはGo Command対応でも、SubjectはまだPlugin

現mainの実コード（2026-11-14）に対し、**「go-commandが無いからStudioを構築できない」という古い説明は採らない**。代わりに次の表の通り、受け入れ済みの部分と未成立の意味束縛を分離する。

| 実Sourceと確認点 | 現在利用できる機能 | DG-0に残る具体的な断線 |
| --- | --- | --- |
| `internal/buildintent/intent.go` の`RecipeKindCommand="go-command"`、`sourceKindCommandDefinition="go-package"`、`validateDefinitionSourceKind` | Command recipeではPlugin宣言の代わりにGo Packageを**定義Source**として指定でき、別種の定義Sourceは拒否できる | `BuildIntent.Validate`は`Subject.Kind != "plugin"`を拒否する。Command recipeが読めることはStudioの正式な`command`/non-Plugin Subject受理ではない |
| `internal/buildintent/resolve.go` の`RecipeKindCommand`分岐 | Command定義Fingerprintを実`definitionSource`のBuildSourceから導出し、Plugin構文Parseを避ける | 最終的な`plugin.BuildPlan`は依然`Plugin: plugin.Identity{ID,Version}`と`PluginDefinitionFingerprint`へ埋め込む。RecipeとSubjectの意味を分離していない |
| `internal/buildintent/catalog.go` | Callerが指定したRootのファイルをPath/byteで解決し、Source ClosureをFingerprint化できる | この解決対象が実Builderの全Read、Node/esbuild transitive dependency、Wails embedの必要Sourceを網羅するとは限らない |
| `cmd/tei/cli_self_build_outer.go`と#4634 | Intent/Plan/実Builder Childの限定照合、選択Builderの起動前Pinと結果Receiptを保持 | その`-child`がN0/N2/N3の正式non-Plugin Studio Builderとして選択・実駆動されること、Stage1の実TEI再入は別 |
| `tools/reference-build-execution-binding/main.go` | Referenceの`BuildExecutionPlan`は**Plugin Identityを含まず**、`BuildExecutionResult`/ArtifactSet/Plugin・RuntimeEngine・Builder固有Bindingを分離 | `package main`のReference形をそのまま製品`internal`へimportできない。非Plugin StudioのSubject Bindingを製品にどう適合させるかはOwner判断が要る |

**採るべき実装判断の順序**：

1. **まず受理すべきSubjectを選ぶ**：`Studio Desktop executable`はPluginそのものではなくTarget成果物。既存の`go-command` recipeの定義Source `go-package`、Target、OutputKindは再利用する。Command用`BuildIntent.Subject`とその意味を運ぶBuildExecution/ArtifactSetの接点に不足する最小差分を、#4583/#2831/#1080/#1097のOwnerが一件として定義する。
2. **強制検証と後方互換を分ける**：`Subject.Kind="plugin"`のままCommandを擬装してもDG-0合格とはせず、Plugin受入は現行契約と負例を維持。Command対象にPlugin定義を読ませない。新Graph Engine、第二Builder Catalog、総称DSL/ABI刷新は不要。
3. **真正の実行と配布へつなぐ**：成立したnon-Plugin BuildPlan/ExecutionのOutput Roleを、N0の生成TS／N2のesbuild選択TSとJS／N3のEmbed memberとWindows exe／Stage1→Stage2実Processへ、各実ArtifactとInvokerで接続する。Bindingが成立してもその時点で`qualified=false`を維持する。

これによりDG-0は「BuildIntentにcommandという語を入れる」ではなく、**Pluginの意味IDを捏造せず、実Builderが実GoパッケージからTarget exeを構築し、型付きの成果物Bindingまで到達する**という小さな製品縦断になる。

### 15.30 DG-0の最小反証群：正しいGo Command定義と誤ったSubjectを区別する

既存#1180 Scenario・#2514独立Expectedに、次の**実装着手前の検収候補**を引き渡す。現時点ではテストを作成・実行していない。失敗理由はSource不適格／Subject未対応／Builder違い／Artifact違いを混ぜず、それぞれの境界で表す。

| Case | 問い相対の入力差分 | 期待結果と検証対象 |
| --- | --- | --- |
| **DG0-01** | `Recipe.Kind="go-command"`、`DefinitionSource.Kind="go-package"`、`Subject.Kind="plugin"` | 現行ReferenceのCommand分岐が動く可能性はあるが、**non-Plugin Studio Buildの合格とは判定しない**。実際の`Validate/Resolve`結果とPlugin意味ID混入を別記 |
| **DG0-02** | 明示したnon-Plugin Command Subject、同じGo PackageとRecipe | **現行`BuildIntent.Validate`では未対応として拒否**。Ownerが追加する最小差分の正例は、Command版に限ってTyped BuildExecution＋ArtifactSetへ到達すること |
| **DG0-03** | `go-command`に`plugin-definition` Source、またはPlugin Recipeに誤って`go-package` Source | `validateDefinitionSourceKind`が誤定義Sourceを拒否。実行後のReceiptだけで定義Sourceを遡及的に補わない |
| **DG0-04** | Builder Bを指定し、実Child image Aへ切替 | #4634の起動前pinと既存独立Expectedで**Effect/子起動前に拒否**。Digest照合のみからOS Loader read-time一致を宣言しない |
| **DG0-05** | N0→N2のTSを別role/path/HEAD/Attemptへ差替え | #4587 H0のSelector/Metafile/Roleを再利用し、N2実入力の一致と誤選択拒否を観測。N2が変更内容を消費したかはDF-C02へ |
| **DG0-06** | N2のNode lock/esbuild依存かN3のnested module/Embed JSを変える | 必須入力を実Observed Closureへ残し、必要な再Buildを省略しない。完全な暗黙依存の不存在はEnforced境界なしに主張しない |
| **DG0-07** | Stage0外部Launcherが二回ビルドしStage1実TEIを起動しない | Stage2 Artifactのbyte一致や`l2b.claimed=true`ではL3不合格。Stage1 image/argv→Stage2 actual builder呼出しを別検査 |
| **DG0-08** | 異なるToolchainで同じPlanを生成 | #4648の差分実測を利用し、異Byteを直ちに破損とは断定しない。`namedByPlan=false`ならPin未決として表示し、Seed Trust/Current Qualifiedを自動付与しない |

最初のコード化は**DG0-01〜04（Subject・Builder）**だけで十分。DG0-05〜08はH0/H1、N2/N3、L3と対応する元のIssueへ渡す。機能実装の成功判定を新しい独立LedgerやGateに複製せず、既存#1163 Evidence Packetに固定HEAD/World/Source→実Invoker/Artifact→独立Expected/最初の断線を記録する。

### 15.31 Source診断から実利用までの四層をdogfoodingに適用する

[Authoring/Capability横断 Draft #4652](https://github.com/hat47x/tei-platform/pull/4652)と、main統合済み#4629/#4636の構造Preflightを、SELF-R/SELF-Dの**失敗時にどこまで説明できたか**の評価へ接続する。四層は(1) Source Parserとbyte span、(2) Workspace Meaning整合、(3) Adapter実行前のCapability宣言拒否、(4) Product Entry/Hostでの現在利用資格である。

例えばInput名重複やOutput/Outcome混在では、構文Parseだけを「定義受入」とせず、可能なら元Source位置へ戻る診断を出す。その後、既存`capabilityinvoke`の拒否が**Adapter call=0**を保証したか、Product Entryはそもそも公開・現在Grantを持つかを別々に評価する。Source spanが無い実行時の診断から架空のSource位置を作らない。Effectの未宣言をpureと推認しない。

同様に`order_entry.recent_orders`ではRA-0のSource入力型、RA-1のExecutor前拒否、RA-2の実PG Reader、W1〜W3の被覆理由、RA-2P製品`tei` CLIとConsumer受領を階層別にする。Referenceの3/3や構造Preflightを正式Provider実行・公開・現在Grantへ飛び越させない。異質なConsumer側のAudience/Source Revision/Deliveryを検収する場合は[横断受入 Draft #4653](https://github.com/hat47x/tei-platform/pull/4653)と既存#2516へ引渡し、dogfood文書が第二Policy/Consumer正本にならないようにする。

**本節の限界**：実Go Source照合＋新HEADの既存CI観測と、実行Ownerへ渡すDG0/Source診断の設計追補である。今回、新しいGoテスト・Windows E2E・Stage1→Stage2 Desktop・実PostgreSQL Product CLI・Owner意味受理は**NOT RUN**。#4651はdocs-only Draftを維持し、旧HEADの局所実績と新HEADの現在CIを取り違えない。

<!-- tei-studio-20261114-cross-discussion-integration-v1 -->
### 15.32 Studioの横断設計を「同じ意味への複数の入口」として統合する（2026-11-14）

他の設計レーンで成熟した方針を、Studio固有の第二正本へコピーせず、一つの利用者仕事から観測可能な契約へ引き戻す。StudioはData/Function/Business・関係・処理・Source・文書・試験の**共通Workbench**だが、表示形式やEditorが業務意味のAuthorityを獲得するわけではない。既存CoreのLanguage Plugin→Semantic Model→Source Index→Lowering/Generator→Scenario、共通Application/Operation APIを利用し、Web/Desktop/CLI/MCPの入口差はAdapterに閉じ込める。

| 層 | Studioが行うこと | 原則として行わないこと／既存Owner |
| --- | --- | --- |
| **Sourceと構文** | 原文byte・Occurrence・Parser/Language版・Source span・未対応要素を保全し、該当箇所へ復帰する | GUI内第二Parser・自動整形による糖衣原文破壊。言語宣言→Provider選択は#988/#1018、Source読取は#2621/#3262 |
| **意味と参照** | stable Subject、関係の向き/多重性、Revision、受理済み/候補/不明を区別し表示する | 描画用IDや説明文からMeaning/Authorityを自動承認。#1124/#2495/#2497/#4350 |
| **Projection** | Tree/Property/Table/Graph/SQL/Markdown/Process Diagramを**同一Sourceの用途別投影**として出す。保存される情報と失われる情報を示す | Projection用の第二Semantic Model、全表現の可逆性という一律保証。#2497/#2500/#4133 |
| **OperationとTarget** | Preview/Resolve/Admit/Commit/Observeの各境界を元のOperation/Hostに照らし、実Consumer結果を区別する | Editorの「Ready」、AIの採用、Provider選択済みだけで現在Grant・Effect・Commitを証明すること。#4502/#1174/#2516 |
| **Evidence/Build** | Source→Plan→選択Builder→実Invoker→Artifact→実Consumer→独立Expectedの最初の断線を表示する | UI専用Ledger/Gate、B0/H1成功からのB2/B3推論。#4583/#2831/#1163/#1180/#2514 |

**初回の読み取り契約候補**は「固定Workspace/Subject＋Source occurrence＋Source Revision/World＋意味の受理状態＋表示Projection/粒度/完全性＋変換の損失・未解決＋実Consumer/証拠の所在」。既存Reader・Source Index・Model Map/Inspectorが返す範囲だけを集約表示し、存在しないFieldを新しい公開ABIとして固定しない。例えば同名二Nodeと同端点の複数有向Edgeは、個別Occurrence/方向/属性を読み取れるまでGraph閲覧のみとする。Graphのparent表示EdgeでRelationのCRUDを起動しない（#4515）。

**編集は読み取り表示の逆再生ではない。** ProposalをSource occurrenceと現在Revisionに結び、変更可能なFieldだけSource Patch→Diff→再Parse→再Validate→影響診断→再Inspectへ戻す。Graph→Treeで失った第二親、集計表で失った行粒度、Native SQLで保持した元byte、Markdown/Graphviz/関数チェーンの糖衣書式を勝手に補完・書換えしない。非可逆Projectionはread-only、変更の意味を明示できる場合だけ特定Operationを提示する。未保存Buffer・保存Source・Meaning受理・Build入力・Artifact・実使用Artifactの版も別表示とする。まず#2497/#2500のread-only Referenceを先行させ、広範な双方向Editorを初回Hard Gateにしない。

### 15.33 画面・操作を製品の実Consumer資格へ接続する

Studioの最小画面構成は、左のWorkspace/Subject/Source探索、中央のModeler・DSL・表・Graph・SQL・文書の切替、右のInspector（Identity/Source/Meaning/Evidence/Actions）、下部の診断・Build/Run・Expectedの参照でよい。画面構造は実装候補であり、同じ情報をCUIから観測できることを優先する。巨大なDesigner、独自Text Editor、全文AI Chat、KONの常駐接続は必須にしない。

UI操作では**Focus（一時選択）／Pin（利用者が固定した対象意図）／Activity（作業文脈）／Review（候補の採否）**を独立させる。初回#4515はSubject Pinに限り、同名別Root・Workspace切替・Source A→B→A・後着Reply時に旧対象を自動再束縛せずneeds-requalification/unknownを保持する。IME・Esc・Graph背景クリックでPinを誤解除しない。Source版不明のPinをready/authorizedとしない。AIへ渡すContext Shelfは現在表示を無制限にコピーする場所ではなく、選択したSubject/必要Source/Disclosureだけを渡す準備面とする（#4605/#2516）。

一つのSubjectで次の**同じ仕事**を人間単独とAI補助で比較する：①対象発見、②元Sourceの特定、③意味/依存/不明点を確認、④必要に応じProposalとDiff、⑤診断と実Artifact/受信結果を確認、⑥正しいSourceへ復帰。比較軸は正しい復帰率、不要な操作数、最初の有用Evidenceまでの時間、誤対象への変更数、未確認を成功と表示した回数とする。数値目標は実測Baseline確定後に設定し、AI候補やUIスナップショットを正式受理とはしない。

WailsはDesktop UI/OS Adapterであり業務Hostではない。共通Go Application OperationをCLIとGUIで再利用し、Native WebView2受信を実Consumerとして検収する。Wails exported methodの増加はWeb Server/外部Origin公開面を拡げ得るため、同じmethodを安易に追加しない（#1824/#4627）。外部REA Evidenceのような機微な原文は、Native限定Reader、固定Root、限定Projection、別Consumer資格を先行し、Rendererへ任意FS Pathや内部Storage Locatorを渡さない（#4661）。

### 15.34 自己記述DSL・プロセス図解・専門Toolkitを、Studioの後続能力として収束する

**DSL自己記述**は構文・Semantic Candidate・意味受理・評価/時間・Target実現を分離する。JSON Schema、SQL、Markdown、Graphviz、外部Grammarを「読める構文」として受容することと、TEIの業務意味として受理することは別。既存#988/#1018のLanguage Provider選択とSource provenanceを使い、D0構造定義→D1構文記述→D2意味写像→D3検査→D4生成→D5自己記述、K0 Seed→K5 Realizeの段階でFit/Gapを記録する。新しい正式DSL Grammarや自己コンパイル完了をDG-0〜4の前提にしない。未知・不完全・意味未確定のSourceはbyte保持と構造編集資格を分ける。

**プログラミングモデルの図解**は、Bootstrap/資源初期化→Entry/Trigger→Invocation→Handler/Operator→Result/Effect→Observe/終了・次Eventという概念Projectionとして扱う。常駐HTTP Server、CLI一回実行、Serverless、スケジュール、SaaS Eventを同一の固定「待受ループ」へ押し込まない。イベント発生≠実行権限、Request受領≠Commit、Run終了≠外部効果の確認。処理構造の表示を#4502のEntry/Trigger/Invocation/Run/Effectと#4198のLifecycle Obligationへ接続し、図面や説明文から第二Runner/Host/状態機械を作らない。最初は既存Operation/Generated Goの観測可能な部分のみread-onlyで図示する。

**標準データ構造と専門Toolkit**は意味的な汎化を先行し、Analytics/Window・WBS/PERT/CPM・Solver/DOE・科学/Bioは#4350/#4660でTarget/Provider/ToolkitとしてFit/Gapを判断する。WBS Treeと依存DAG、時系列集合の完全性、Window Frame/NULL、物理量の単位・精度、計算のexact/approximate/unknownを混同しない。Studioは設計書の入力と同じ意味から専門画面・業務アプリを生成できることを長期目標とするが、最初のStudio Self-Buildに分野別Solver実装を混入させない。外部アルゴリズムは契約・Mock・独立Expectedで全体シミュレーションを可能にし、Mock PASSと実Provider受入を区別する。

**SHO/SUI/KONとの関係**：SHOは文書Source・引用・Occurrenceと保存後再解決のConsumer、SUIはカード/Tree/KJ/PERT等の空間Projection、KONは選択可能なDocument/Attachment Providerとする。TEI Meaning RevisionやHost AuthorityをKON・SHO・SUIへ移譲せず、同一SubjectとSourceの保存/再読取/他Consumer受領を別々に検収する。最初のStudio作業はKONなしのローカルWorkspaceで成立すること。

### 15.35 着手順と、既存Issueへ戻す最小の縦断

| 順位・並行関係 | 次の具体的な検収 | 既存Ownerと停止線 |
| --- | --- | --- |
| **P0-A（最優先）** | DG0-01〜04でnon-Plugin Studio Subject→実Builder/ArtifactSetを実装し、DG-1/2のN0→N2→N3へ接続。同じ実Stage1がStage2をBuildし、そのStage2を実Windows WebView2で操作 | #4583/#2831/#1824/#1080/#1097。#4587 Windows局所成功や複数HEADの緑をL3へ流用しない |
| **P0-B（P0-Aと並行）** | 一Subjectを固定してCLIとStudioからcatalog→inspect→Source span→元Sourceを再解決。Focus/Pin/後着Replyを含め同じExpectedとFirst Missing Edgeを記録 | #3262/#4515/#1124/#1180/#2514。Wails GUIの静的スクリーンショットのみで実IPC成功としない |
| **P0-C（P0-Aと並行）** | order_entry.recent_ordersでSource宣言→型付き入力→実PG Query→通常tei CLI受信へ一往復。Coverage partial/unknownと取得0件を区別 | #2586/#4647/#4496。参考Go/PG成功から製品CLI/Studio更新・実Commitを主張しない |
| **P1-D（P0-Bの後）** | 同SubjectのDSL/Tree/Table/Graph/Source投影をread-onlyで照合し、Loss/Identity/Multiplicity/編集可否を示す。小さな逆写像一件をDiff→再Parseまで検証 | #2497/#2500/#4350/#4359。非可逆Graphの編集を許可しない |
| **P1-E（独立Pressure）** | 一FunctionのEntry/Trigger/Run/Effectを観測情報からProcess図に投影し、実行実績のない辺は宣言/候補と表示 | #4502/#4198/#4495。図の構造から起動許可やEffectを推定しない |
| **P2-F（P0のHard Gateにしない）** | DSL自己記述、SHO引用、SUI空間表示、REA Native二Consumer、Analytics/Planning Toolkit、KON任意Providerを既存共通Source/Operationへ順次接続 | #1018/#4661/#4660ほか。専用Host/Registry/Meaning SSOTや広域GUI先行を避ける |

**生成アプリのDB起動安全性は別の実装停止条件**：#4657が記録したReference生成Binaryの「通常query/command/validate入口で無条件Migration Apply」問題は、Studioの閲覧成功では正当化できない。生成Targetの通常起動は副作用なしのRead-only Preflightを先行し、Applyは現在Grantを備えた明示管理Operationへ分離する。これをDG-0〜4のBuilder契約完成と混同せず、生成BinaryにDB Operationを接続する段階で検収する。

### 15.36 今回の採否と次の反証

**この計画で採用する判断**は、(1) 単一Semantic/Source正本からの複数Projection、(2) 表示/意味受理/編集可否/実行権限の分離、(3) CUI優先で同じApplication Operationを実Wails Consumerへ接続、(4) Lossを明示した最小Source Patch、(5) Processor/Event図はread-only Meaning Projection、(6) Studioセルフビルドと拡張Toolkitの工程分離、である。採用とは設計方針として次の実装に渡す意味で、現行Product実装・Owner業務意味受理の報告ではない。

最初の反証は**同じ固定SubjectをCLIと実Windows Studioで開き、source occurrenceとrevisionへ正しく復帰できるか**、および**同じnon-Plugin StudioをStage1実TEIが再生成しStage2でそのSourceを検査できるか**に絞る。対象の同一性、実消費Byte、実Consumer、独立Expected、失効理由を一Attemptまたは明示因果のある複数Attemptで追跡する。別Workspace同名、Graph多重辺、古いPin、Source欠落、non-PluginをPluginと誤認、生成JS未消費、実Stage1未起動、現在Grant不明を負例にする。計画上の成功条件を実装しないまま「設計完了＝製品完成」と表示しない。

**Evidence ceiling**：今回の追補は他設計Issue・Draftと既存Source/試験記録の読み合わせによる**docs-onlyのStudio統合設計**。新Go/Node/Windows/実PG/Browser/Stage1→Stage2/実Source Patch/GUI/AI検収はNOT RUN、Owner意味受理はNOT ACCEPTED。Stage2 Desktop完成と全CI Greenも主張しない。既存#1119/#1163/#1180/#2514の責務・認可・独立Expectedを保持し、新しい管理正本を作らない。

<!-- tei-dogfood-20261114-cli-first-native-selfbuild-v1 -->
### 15.37 実証の入口はCLIに置き、最終的な出口はStudio Desktopに置く

2026-11-14の他レーン（[CLI-first計画 #4676](https://github.com/hat47x/tei-platform/pull/4676)、[Plugin実生成候補 #4678](https://github.com/hat47x/tei-platform/pull/4678)、mainに取り込まれた[公開Facet/Plugin自己生成設計 #4677](https://github.com/hat47x/tei-platform/pull/4677)、#2831/#4583）を踏まえ、従来の§15.35のP0-Aは**最終製品の優先順位**として保持する。ただし最初の技術的な反証には、Studio GUIを作ってからでなく、**実TEI CLIから意味のある生成・Plugin呼出し・再入を通す**経路を選ぶ。必要な場合のみMCPを同じOperationの別入口として使い、MCP/外部Harnessを必須化しない。

この変更は「Desktopの目標をCLIへ切り下げる」ものではない。完成条件は**TEI Studio Desktopの生成Stage1からStage2への実再構築と、そのStage2を実Windows WebView2で使用すること**のまま。CLI-firstでは、その前提となる意味・生成・実Consumer・再入の因果関係を、UIなしで短い試行として証明する。Stage0外部Goによる二度のBuild、単なる`go run`の委譲、モデルに無関係な生成ファイルの存在だけでは合格しない。

| 段階 | 今回固定する一往復 | 合格の最低条件／停止条件 |
| --- | --- | --- |
| **SB-D0：Seedと入力集合の固定** | Seed TEI CLIの実ProcessとToolchain、`*.tei.md`原文、Plugin契約・独立Expected、Generator/Targetの選択を指定 | 何をTEI自身が生成するのかを**実装前に列挙**。Seedは明示的な外部前提であって自己生成率に含めない |
| **SB-D1：意味あるTEI Source→Go生成** | 図／表／Ruleの実SourceをTEIの受理Readerで読み、同じ意味からGo本体・型/契約・テスト対象を生成 | Reader/Grammarが未対応なら`unsupported`。Markdown文中の例やGoの貼付けを`*.tei.md`正式受理と偽らない |
| **SB-D2：Pluginの実使用** | 生成したGoを選択Builderがビルドし、選択Providerの**実Call**と独立したCLI Consumerの観測結果を得る | 契約選抜だけ、ダミーGo Wrapperだけ、未使用Artifact、Mock応答の成功で製品Plugin実使用とはしない |
| **SB-D3：Plugin自身の次段生成** | Stage1の**実TEI Process image**が同じTEI Source/Pluginの次Stage生成とBuild要求を発行し、そのStage2 Plugin/CLIの呼出しまで到達 | Stage0 Shellが2回Build、Stage1は起動したがBuildを発行しない、同Byteのみで因果を推定したら不合格 |
| **SB-D4：正式Desktopへの合流** | 同じBuild Subject/Selected Source/Artifact/Contractを#4583 DG-0〜DG-4へ接続し、Stage2 Windows Wails/WebView2の実使用を観測 | CLI/Pluginの証拠をGUI/IPC実受領やOwner意味受理へ流用しない。StudioがBuildの必須前提になっていないことも確認 |

**入口の二段階を並行可能にする**：既存生成Inspector N0→N2→N3とWindows実Consumerの検証（#4587/#4583）は継続し、別経路で**TEI-native小型Plugin**を作る。双方を同じBuildIntent/BuildExecution/ArtifactSetへ合流させる際には、Plugin Subjectとnon-Plugin Studio executableを区別し、第二Builder/Runner/Host/Source正本を増やさない。

### 15.38 最初のTEI-native実装課題：Graphの意味をコード生成に直接効かせる

初回はDB Write・GUI・外部Agentを含まない**純粋な有向多重Graphのread-only Operation**を選ぶ。既存標準データ様式・Graph ID・Source Index・Graphviz/Markdown糖衣・Generator契約の境界を、実際の入出力で検証できるためである。初めから汎用Graph Compiler、独自Graph DSL文法、最適化IRを増やす理由にはしない。

**固定Fixture**：ID `A` と `B` の2ノードは表示Labelが同じ、別の2有向Edge `E1`/`E2` はいずれも `A→B`、逆方向Edge `E3` は `B→A` とする。各Edgeは固有IDを保持し、Label同値や同端点を理由に統合しない。生成対象の最小Operationは「指定Nodeの**出辺IDの集合**と件数を取得する」で、独立Expectedは`A→{E1,E2}, count=2`、`B→{E3}, count=1`と固定する。順序が非意味的なら安定比較用にソートするが、Graphの向き・多重性・意味属性は変えない。

**実装経路**：受理済みの`*.tei.md` Readerが図表/Ruleを既存の標準Meaningへ対応付ける→Generatorが出辺検査/件数計算の**実Go処理**を生成する→固定Toolchain/BuilderでArtifactを作る→Pluginとして実選択・呼出し→通常CLIで期待出力を取得する。Graphvizを表示しただけ、Graphの値をGoに埋め込んで手書き関数に丸投げしただけなら`not-TEI-native`と記録する。既存[Plugin試験候補 #4678](https://github.com/hat47x/tei-platform/pull/4678)のR0〜R5・PGL負例と一つのFixtureを共有し、この文書から第2テスト正本を新設しない。

このFixtureで少なくとも三つの変更を試す。(a) **レイアウトだけ変更**してもMeaning/Operation結果は不変、(b) `E2`の向きだけ変更すると生成Go・実Callの結果が期待どおり変わる、(c) 生成Goを手修正してSourceと乖離させると検出できる。さらに未選択の旧Pluginや正しい名前の別Artifactを実行した場合は、選択/actual invoker不一致として拒否する。生成されたGoのテキスト差だけでは意味伝播が成立したとしない。

**第二の用途はread-only Data/Inspector Plugin**とし、最初のGraph PluginからMeaning/Relation/Source参照機構を再利用できるか比較する。ただし実PostgreSQL、権限、Queryの取得完全性、RLSは別のProduct Read P0-Cに属する。二用途への展開を一Pluginの純粋計算と誤認しない。

### 15.39 自己構築率と定義の簡素化を別々に測る

「TEIで実装した割合」は、生成ファイル数・Go行数・文書文字数では測らない。実験の前に`GraphのNode ID識別／Edge方向／多重Edge保持／出辺導出／件数計算／型・契約照合／欠損・誤入力拒否／Source位置への復帰`などの**意味上の義務を固定集合として列挙**し、各義務を`TEI意味定義から生成`、`外部Goへ委譲`、`手書きGo`、`未対応`に分類する。式の分母と項目が試行前後で同じことを必須にし、能力を増やしたときの新義務は別版として増分を示す。

次の四指標は混ぜない。

| 指標 | 分母・証拠 | 合格と見なさない例 |
| --- | --- | --- |
| **意味実装のTEI由来範囲** | 事前固定したMeaning義務のうち、実TEI Sourceから生成された処理が独立Expectedを満たす義務 | 既存Go関数を呼ぶだけの生成Wrapper、実行されない宣言 |
| **TEIが制御したBuild工程の範囲** | 実BuildのN0/N1/N2/N3やPlugin Buildの工程集合と、TEIが選択・発行・実Invokerまで照合した工程 | 外部CIが代行した工程、Artifact digestが合うだけの工程 |
| **再入して自己構築した範囲** | Stage1実Processが次Stageを生成・Builder起動した対象Plugin/Command集合 | Stage0 Launcherの2回ビルド、生成元Go Toolchain自体のself-hostingを当然視 |
| **記述・保守の簡素化** | 同一Expected・同一機能範囲での原TEI定義、補助Go、重複設定、手修正・変更箇所、専門家の元Sourceへの復帰 | 定義文字数だけ削って複雑さをGo/Generatorへ移す、CASE/NULL/Effectを暗黙に変更 |

**比較実験の形**：Baselineを`外部Go中心`、Candidateを`TEIが意味を保持してGo生成`とし、同一Graph Fixture・同じIndependent Expected・同じConsumer上で編集1件、再生成、失効検出、再テストまでを計測する。編集対象Source数、変更したファイル数、Generator/Parser例外の追加、ビルド時間（cold/warm別）、レビューに必要な根拠・操作数を残す。量的目標を仮置きして数値を整えることはしない。

上位Pluginの契約で公開された図解や関係を子Pluginが参照する場合は、[main採用の公開Facet設計 #4677](https://github.com/hat47x/tei-platform/pull/4677)を基準に**Contract/Version/Source範囲、Loss、再公開条件**を確認する。Parent Graphの読取可能性は子Pluginの編集権限、Host Grant、内部Source開示、Runtime Provider実使用を自動的には付与しない。B2Cの横断計測などのAOP候補（#4678 §17）はその上に重ねる**後続Pressure**であり、初回CLI Plugin生成の必須条件にしない。

### 15.40 dogfoodingの一往復を、Source変更→再生成→実Consumerで閉じる

前節までの`SELF-R/SELF-G/SELF-D/SELF-S`、DG0/DF-Cの試験計画を、**どの変更が何を動かしたか**という実作業へ接続する。AIによるDiff提案、Studioでの表示、生成コードの存在、Go Compiler成功は中間結果であり、最後に必要なのは**実行された対象の意味の変化と、元Sourceへ戻れる証拠**である。

| 使用場面 | まず測る一往復 | 別Ownerに渡す部分 |
| --- | --- | --- |
| **Pluginを自分で作る** | `*.tei.md`のGraph/Rule変更→実Reader→生成Goの意味差→Plugin実Build→実Call→CLI Consumer→Source/生成位置照合 | #4676/#4678/#951/#2831。Generator実装・正式Reader・Build Layerの型FitはそれぞれのOwnerへ |
| **TEI自身を再構築する** | Stage1実TEI image/argv→BuildIntent/Builder actual call→Stage2 Plugin/CLI再生成→同Expectedの再実行 | #2831/#4583/#1080/#1097。`go-command` recipe対応とnon-Plugin Subject対応の差を保持 |
| **実DBを読む** | `order_entry.recent_orders`→型付き入力→実選択PostgreSQL→Rowset/部分被覆→正式`tei` CLI Consumer | #2586/#4495/#1251。Reference PGの成功や`complete`推測をProductへ転用しない |
| **Studioで設計を調べる** | 固定Subject→Catalog/Inspector/Source→実Wails Reader→同じ元Source位置へ復帰 | #3262/#4515/#1824。Focus/PinとCurrent Authority、Source Projectionと編集可能性を分離 |
| **Harness/SHO/SUIへ渡す** | Human/AIが見た根拠を固定Source Revision/Scope/Consumerへ渡し、独立受領を確認 | #4596/#2509/#2621。read-only Handoffから実Build/Effect/Owner Acceptanceを推測しない |

**Sourceと実行物の失効**はA→B→Aを含めてRevision/World/Artifact/Toolchain/Selection/Attemptを分ける。Build成功と現在の実行権限、Plugin契約公開と秘密の開示、DB Schemaの検査とMigration Apply、Graphの表示と意味改変をそれぞれ別票にする。ひとつの受注履歴QueryやPlugin実験から、未実施のWindows Stage2と現在Grantを合格扱いしない。

### 15.41 最初のコード化への引渡しと現時点の合格上限（2026-11-14）

**最初の実装PRで閉じる辺を一つに絞る**：初めに#2621/#4359/#2620の既存`*.tei.md`ロード経路を調べ、**受理ReaderがGraph/RuleのMeaningを取り出せるか**を実テストする。なければ新しい独立Parserを急造するのではなく、既存Language/Operator/Standard Dataへの最小Reader/AdapterをOwnerが決定し、`unsupported`を保ったまま差分を提示する。次に生成Inspectorで培ったGenerator/Source handoffを転用して、§15.38の出辺Operationを生成Goで実行できるようにする。**図解の内容と生成処理の因果**を一箇所で反証してから、Plugin実Build・CLI実Call・Stage1再入へ拡げる。

**既存Expectedの初回必須ケース**は「重複表示Labelでも別Node」「同端点のEdge ID多重保持」「逆方向の区別」「layout-onlyは意味不変」「Rule/Graph変更は生成処理と実Resultに伝播」「Sourceと生成コードの乖離を検出」「未選択Providerを実行しない」「Stage1を起動しない2回Buildは再入不成立」。原Fixtureと期待表は#1180/#2514に一つだけ保持し、ここには目的とOwnerを示す。Graphの描画画像・読取JSON・同Byte再現性の単独PASSを最終受入へ上げない。

**最新の局所Windows実績**：[#4587](https://github.com/hat47x/tei-platform/pull/4587) exact HEAD `9b58533df8764a74c578d478d8c6ee92a382642e`の**12 Workflowはすべてcompleted/success**（同HEADで通常版と生成版の実Windows WebView2 Jobが成功）。これは§15.28時点の「10成功・2進行中」から更新された後続観測であり、**Studio Stage1→Stage2完成ではない**。Plugin Builder #4634の限定8/8、実PG RA-0/1/2 #4644の限定3/3、[SQLite CTE/Window #4670](https://github.com/hat47x/tei-platform/pull/4670)の専用sqlgen CI成功は、すべて**各HEAD固有の別Claim**。#4662の通常Query/Commandから暗黙Migration Applyを止める実装は別Draftであり、main製品全般の安全性としては未受理。

**実行順**は「CLI-firstの小Graph Pluginで**意味のある生成と実呼出し**を一つ確認」→「Stage1 TEIによる同Plugin/CLIの次Stage再生成」→「既存BuildExecution/ArtifactSetでnon-Plugin Studioを正式選択」→「Stage2 Desktopと実Windows Consumer」とする。既存Desktop側DG-0〜DG-4は並行して前進させるので、Graph Pluginの全汎化をStudioの追加Hard Gateにはしない。Product ReadとAIなしSource復帰は独立した並行P0を維持する。

**資格の上限**：この節は既存PR/実Source/同HEAD CIを照合し、dogfooding計画を現在のCLI-first方針と一致させる**docs-onlyの設計採用**。本追補では新`*.tei.md` Reader、生成Graph Go Plugin、実CLI Plugin Consumer、Stage1→Stage2 Plugin/CLI、Stage1→Stage2 Desktop、実PG Product CLI、外部Harness Effect、Owner意味受理を**実装・実行していない**。新しいRunner/Host/Registry、第二Meaning正本、別Scenario/Independent Expectedを作らない。


<!-- tei-dogfood-20261114-integration-review-executable-slice -->
### 15.42 main統合後の計画基準：局所CIの成功より、独立レビューの未解決を優先する

本節以降は、§15.1〜15.41の検討と11月14日夕方のmain統合後の状態を区別するための**現在の作業基準**である。[統合PR #4683](https://github.com/hat47x/tei-platform/pull/4683)は37件の履歴と本dogfooding計画（旧#4680）をmainへ取り込み、[後続PR #4684](https://github.com/hat47x/tei-platform/pull/4684)は別の5件のテスト・修正を統合した。#4684の統合前HEADでは21 checks成功の記録がある。ただし、それだけで新しいSource Reader、TEI-native Plugin、実Provider、Studio Stage2の製品受入が成立したとはみなさない。

**統合レビューで除外された三つの実装差分は、計画上も未解決に戻す。**

| 対象 | 独立レビューが指摘した具体的な問題 | 既存Ownerに返す検収 |
| --- | --- | --- |
| **#4634 Builder pin** | 再現性比較の**2回目のChild起動**へ選択Builderのpinが伝わらない。前段の実行前SHA一致が成功していても、次の実起動に同じ制約が適用されたことにはならない | #2831/#4583で強い再Buildを含む**全Child起動**に選択Builder/Artifact Pinを渡し、2回目だけ別Childへの置換・不一致を**子Process起動前に拒否**する負例。修正後の同HEADで再検査する |
| **#4647 Function Context被覆** | 取得できなかったRelationを「RLSが無効」と扱う分岐がある。**観測不能**から**制限なし**を推論すると、部分取得の証拠を誤る | #2586でRelation/カタログ/EXPLAIN/権限に失敗したときは`unknown/unestablished`として保全。既存の`partial`と実Queryの結果を混同せず、未取得Relationでも`complete`/空集合の正当化を禁止する |
| **#4538 Source-backed編集** | Sourceの変更後に記録処理が失敗したとき、変更がない場合の拒否と同じ扱いになる | #2497/#4515で「未変更」「変更後の記録失敗」「反映済みだが現在性不明」を区別し、復旧と再照合を必要とする。DGの前提ではなくSELF-S/編集の別Owner課題 |

従来の#4634の8/8や#4647の局所PG試験が事実だったことは取り消さないが、**mainに適用できる安全な全経路の合格証拠ではない**。旧§15.23〜15.41のPR状態・進行中CIはその時点の履歴。新しい統合HEAD、変更後の実Child起動、実Query、実Consumerの受入は別Attemptで判定する。Builderの問題を黙って無効化したり、Function Contextの観測失敗をWarnだけで通してはならない。

### 15.43 最初に解消するReader断線：管理対象と実際に読めるSourceを区別する

[既存実装 #3031](https://github.com/hat47x/tei-platform/pull/3031)の`internal/workspace/tei_md_source_guard.go`をmainの実Sourceで確認した。現在の`rejectUnboundTEIMarkdownSources(managed []ManagedFile)`は、管理Rootで見つかった`*.tei.md`に対し`TEI_MD_PARSER_UNBOUND`を返す**暫定の明示拒否**であり、Markdownの意味を読み込むParserではない。従来`*.tei`と通常`README.md`、管理Root外の未完成Draftは別の正例として回帰試験に存在する。

したがって§15.38のGraph Fixtureを管理Rootへ置いても、**現行Loaderでそのまま実生成できるとは仮定しない**。最初の実装は[移行設計 #3030](https://github.com/hat47x/tei-platform/pull/3030)と#2621/#988/#1018/#2620の既存担当に、次の最短段階で渡す。

| 順序 | 実際に閉じる一辺 | 正例／拒否 |
| --- | --- | --- |
| **MD-0** | 既存GuardとRoot/Selectionの実動作を固定する | 未束縛`*.tei.md`は明示拒否、管理外Draftは通常Markdownのまま保持、旧`*.tei`の既存Consumerは維持。ファイル検出や`validate ok`を意味受理にしない |
| **MD-1** | 管理Rootで**明示選択された1件**の`*.tei.md`を既存Language/Loader経路の選択Parserへ結ぶ | Parser/Format版/Roleが不明なら`TEI_MD_PARSER_UNBOUND`相当で停止。全Markdownを無条件にTEI DSLと解釈しない |
| **MD-2** | 原文byte、Fence/表/GraphのSource span、型付きMeaning/Relation IDを対応付ける | 同じ表示Labelでも別Node/Edgeを保持し、Markdownでの説明・例示を実行用宣言へ勝手に昇格しない。CRLF/BOM・位置移動・旧新同Subject衝突を無視しない |
| **MD-3** | **選択された**意味要素を既存Source Index/Operation/Generatorの入力へ渡す | 必須Role/構造が欠けた場合は`unsupported`／診断。Sourceが管理下に存在するだけで`actual build consumed`としない |

**最初のコードPRの範囲**はMD-0の固定回帰を保持し、MD-1/2で選択1件を「原文→Parser→既存Meaning/Source位置」まで実通過させること。Graphの出辺Go生成、正式Plugin実Build、GUI、Writer、全旧形式移行は**別PR**にする。新しい並列Parser/Metadata Registryを急造せず、既存Source/Languageの選択・バージョンに差分を集中させる。正式なMarkdown Containerの構文はOwner判断が必要であり、この計画が未採用のFence/表構文を製品Grammarとして確定しない。

### 15.44 Graph Pluginの生成を、一つの意味変更と実Callで反証する

Readerが1件通った次のPRで、§15.38の固定Fixture（同Labelの別Node、同端点の多重Edgeと逆方向Edge）から、出辺ID集合と件数の**実Go実装**を生成する。最初は純粋・read-onlyで、Data Provider/DB/外部File更新は不要。既存[Plugin生成案 #4678](https://github.com/hat47x/tei-platform/pull/4678)のR0〜R5を実装作業へ引き渡し、Graph専用の第二Compiler/Runtime/受入票を増設しない。

実装を分割する基準は「一つのPRでどの因果辺を新しく実証するか」である。

| PRスライス | 新しく実証する対象 | 独立Expectedと失敗注入 |
| --- | --- | --- |
| **G-1 Reader** | `*.tei.md`原文→型付きNode/Edge ID/Role→Source位置（MD-1/2） | label重複、多重Edge、逆向き、未選択Sourceの混入、曖昧な表を拒否 |
| **G-2 Generator** | 正規化済みGraph Meaning＋Rule→Go実処理（出辺ID/件数）の生成→同じMeaningを反映したテスト | A→Bの2 EdgeとB→Aの1 Edgeを保持。**レイアウトだけ変更**は意味/結果不変、E2の向き変更は生成処理の結果も変わる。固定文字列を吐くだけのGeneratorを拒否 |
| **G-3 Build/CLI** | 選択Builderによる生成Goの実Build→Artifact pin→選択Plugin Providerの**実呼出し**→通常CLI Consumer | Sourceは正しくても古いGo/別Pluginが実行される、Pluginが選ばれるだけで実Callなし、成功Mockで代用する場合は未合格 |
| **G-4 再入** | Stage1 TEIの実ProcessがG-2/3を次Stageとして再実行し、生成Stage2を実CLIで呼ぶ | Stage0 Launcherが二度Build、2回目のBuilder pin欠落、別Attemptの同byteを因果と偽称したら不合格 |
| **G-5 Studioへ合流** | 既存のDG-0〜4／B1〜3に再利用し、Stage2 Desktop exeの実WebView2を別途検収 | G-4 CLIが成功してもDesktop完了とはしない |

**生成・委譲の判定**は、Graphの向き・ID・多重性を扱う処理がTEI Meaning/Ruleから実コード化されているかで行う。Goへの単純委譲、定数JSONの埋込み、コード上の表面だけが変化した例は「処理生成を実証した」とは認めない。定義が短くなっても、必要なMeaning義務をGoの手書きへ移したら自己実装率を増やさない。Plugin説明や公開Facetを再利用する際は、図面やContractの閲覧とCurrent Grant/実Provider/秘密の開示を分離する（#4677/#4681）。

### 15.45 実装の優先順と、統合レビュー後の受入上限

**同時に完成させる必要はない。** 最初の二本は(1) #2621/#988/#3030のMD-1/2、(2) #2831/#4583のBuilder再現性2回目Pinとnon-Plugin Subjectの実型接続とし、両者を独立したOwnerのPRへ分割する。Readerが通ればG-2→G-3→G-4を進め、Desktop側は既存#4587のH0/H1とDG-0〜4を別の実Windows Consumerまで進める。さらに#2586のFunction Context「未観測≠制限なし」修正と通常`tei` CLIの実PG Readは**並行P0**として保つ。

| 今回の成果を渡す先 | 必要な次の実試験 | 今回行っていないこと |
| --- | --- | --- |
| **#2621/#988/#3030** | Reader選抜・Source span/Role、未束縛Guardの正負回帰 | `*.tei.md`正式Readerの実装・採用 |
| **#4678/#1121/#951** | 一Graph→生成Goの意味変化、実Plugin Build/Call/CLI実Consumer | 新Graph Plugin/Generatorの製品実生成 |
| **#2831/#4583/#1119** | 全Child（再現性2回目も）へのpin、non-Plugin Build Subject、Stage1実Process→Stage2→Windows Consumer | 自己再構築L3/Studio B2/B3 |
| **#2586/#4647/#1251** | 未取得Relationのunknown保持、型付き実PG Read→通常製品CLI→独立Consumer | Function Contextの完備性、RA-2P、二Consumer適格 |
| **#2497/#4515/#1180/#2514** | 編集済みだが記録失敗したEffect、独立Expected、A→B→Aでの再資格 | Source Writerの全回復・Owner意味受理 |

**今回の採用範囲**：#4683/#4684のmain統合実績と独立レビューの未解決三件、mainの`*.tei.md`拒否Guard、既存のCLI-first/Graph/Plugin/DG計画を**実装順へ並べ直したdocs-onlyの計画更新**。新Go/Node/Windows/実PG、Graphコード生成、CLI Stage1→Stage2、Studio Stage2、Readerの新たな実装・実試験、正式Owner受理は**NOT RUN / NOT ACCEPTED**。修正済み・main統合済み・製品実Consumer資格を混同せず、既存#1163 Evidence Packet／#1180 Scenario／#2514 Independent Expectedの正本を一つずつ利用する。


<!-- tei-dogfood-20261115-implementation-bridge -->
### 15.46 限定的な実証を、正式な製品経路へつなぐ（2026-11-15）

ここからは§15.42〜15.45の実装順を更新する。技術検討の対象を増やすのではなく、**今ある成果を、実際に使う製品の一往復へつなぐ**ことに集中する。次の表の「確認済み」は各PRの限定的な結果であり、TEI全体の合格を意味しない。

| mainで確認した接続点 | ここまで言えること | 次に確認しなければならないこと |
| --- | --- | --- |
| [Graph/Rule候補と生成Go #4758](https://github.com/hat47x/tei-platform/pull/4758)、[Source失効 #4759](https://github.com/hat47x/tei-platform/pull/4759)、[Binary改変反例 #4761](https://github.com/hat47x/tei-platform/pull/4761) | 候補の構造指紋、原Sourceの指紋、生成Go、実Binary、実行結果を分けて検査できる。Binaryが正しい指紋を自己申告していても、処理が改変され得ることも実証した | 正式Readerが選んだMeaningから生成し、**外部から照合した実Artifact**を選択Pluginとして製品CLIが呼んだか |
| [Graphと公開Manualの交差回帰 #4804](https://github.com/hat47x/tei-platform/pull/4804)、[Plugin文書の事前検査 #4800](https://github.com/hat47x/tei-platform/pull/4800) | 候補GraphとManualの元byteを別々に追え、選択Pluginの版・Lockを文書取得前に点検する入口がある | 公開Documentの正式SourceRef、現在Disclosure、本文取得、実Provider Call。事前検査だけでは文書の読取許可も実使用も証明できない |
| [WindowのPinned Source回帰 #4792](https://github.com/hat47x/tei-platform/pull/4792)、[自己記述の製品S0-A契約 #4801](https://github.com/hat47x/tei-platform/pull/4801) | 正例と意味上の負例を含め、候補Sourceの原文を追跡できる。GraphとWindowに共通する選択・読取・出典の境界を整理した | 正式に選択した一つの `*.tei.md` を、実`Workspace.Load`が**同じbyte列**から解釈し、Source位置つきのMeaningへ渡すこと |
| [Workbenchの参照制限表示 #4806](https://github.com/hat47x/tei-platform/pull/4806) | `InspectSubject`の制限をread-only画面へ伝える実装と負例がある | 実際に配布されたHTML/JSと埋込Asset、現在のHost応答、実Windows WebView2受領を同じ版で確かめる。[配布資産の固定修正 #4812](https://github.com/hat47x/tei-platform/pull/4812)の未統合試験を製品合格として先取りしない |

特に、現行`internal/workspace/tei_md_source_guard.go`の`TEI_MD_PARSER_UNBOUND`は、未束縛の管理対象Sourceを黙って無視しないための**正しい暫定拒否**である。このGuardを外して形式的な成功を作らない。現行`internal/buildintent/intent.go`には`go-command`と`go-package`に関する定義があっても、`BuildIntent`の正式な非Plugin Subjectが製品の実Buildを通ったことにはならない。いずれも§15.43のReader実装と#4583のDesktop実装で、独立に断線を閉じる。

### 15.47 最初の製品実証は、一つの定義から生成した操作をCLIで確かめる

最初の対象には§15.38の有向多重Graphを選び、既存`testdata/tei-md-graph/`のFixtureと独立Expectedを再利用する。画面、DB、AI、外部Workflowを前提とせず、一つの定義から生成した操作を通常の`tei` CLIで呼び、結果を確かめる。各工程の成立を、前工程の試験成功だけで推測してはならない。

| 順序と実装Owner | 最小の実装差分 | 合格と停止条件 |
| --- | --- | --- |
| **D-A：S0-A製品Reader**（#2621/#988/#1018） | 明示的に選択したGraph/Rule Source一件を、既存`Workspace.Load`とLanguage選択経路から同じ原byte・Source span・Node/Edge ID・Rule候補へ渡す | 選択なし、Parser版不明、管理対象外のSource混入、同Label別IDの潰れを拒否。未選択の`*.tei.md`は従来の拒否を保持する。候補からAccepted Meaningへの昇格はOwner判断 |
| **D-B：実Go処理の生成**（#1121/#4678） | 選択済みGraph/Ruleの意味から、出辺ID・件数を求めるGo処理を生成し、同一Expectedの前後比較に使う | レイアウトのみの変更では結果不変、Edge反転・Rule変更で結果が変わる。固定JSONの表示、既存の手書きGoへの単なる委譲、指紋の自己申告だけでは未合格 |
| **D-C：選択Pluginの実Buildと実Call**（#951/#1251/#2831） | 既存Resolver/Builderを通してArtifactを得て、実選択Provider Aを通常CLIのConsumerから呼び、出力と実Invokerを照合する | Provider Aを選んでBを実行する、旧Artifactを使う、Lockだけ一致する、Mockを返す、実Callなしで終了する経路を拒否。Source・選択・Artifact・実Callを同じAttemptに結ぶ |
| **D-D：Stage1による再入**（#2831/#4583） | Stage1の**実TEI Process**から次のBuildを要求し、Stage2で生成された同じ操作を再実行する | Stage0の二度Buildを自己再構築と数えない。再現性確認の**二度目のChild起動を含む全Child**にBuilder/Artifact pinを伝え、異なる実体を起動前に拒否 |
| **D-E：Studio製品へ合流**（#1824/#4583） | 非PluginのStudio Subjectを既存Build/ArtifactSetへ接続し、Stage2の実Windows Wails/WebView2で対象のInspect/操作を受領する | D-DのCLI成功や過去のWindows Smokeを流用しない。配布Asset、実Binary、応答版、選択Subject、実Consumerを確認して初めてDesktopのClaimを出す |

この順番は、すべてを一本の巨大PRにする指示ではない。**最初の実装PRはD-A一辺に限定する**。同時に、D-D側のBuilder pinと非Plugin Subjectの修正は独立して進められる。D-Aが未成立でも、既存の限定ReferenceでD-BのGeneratorの反例を先に洗い出すことはできる。ただし、その結果を正式Reader経由の製品合格とは呼ばない。

### 15.48 「TEIで作った」を、実装の負担と変更の伝播まで測る

§15.39の四指標は保持し、最初の一往復では記録方法を次のように具体化する。開始前に、GraphのID識別、辺の方向、多重性、出辺抽出、件数、誤入力、Source復帰という**意味上の義務**を固定する。各義務ごとに「TEIの意味から生成」「TEIは呼出し先を指定するだけ」「外部Goで実装」「未対応」を記録する。Goの生成行数が増えても、Go Wrapperに処理を逃がした義務は前進と数えない。

同じFixtureと独立Expectedを使い、外部Go中心の実装とTEI-native生成を比較する。少なくとも、(1) Edge方向の一変更、(2) Layoutだけの変更、(3) 説明だけの変更、(4) 生成Goの事後改変、(5) A→B→AのSource復帰を試す。**原Sourceの再確認、候補意味の同値、生成物の再利用、実行結果の再利用、現在の使用許可**をそれぞれ別の判断にする。

測定するのは定義の文字数だけではない。専門家が変更したSourceの数、修正が必要だったGo・設定の箇所、再生成と再検査の回数、元Sourceへ戻る操作、Cold/Warm Buildの時間を残す。実測のない改善率は書かない。将来、TEIがPlugin自身を生成する割合を増やす場合も、同じ義務の分母を固定した比較を継続し、新たに対応した機能は別版として数える。

### 15.49 他レーンから取り込むものと、初回には持ち込まないもの

**BRMS・業務DSL**：Markdownの説明・決定表・Graphは共通の意味への入口だが、説明文やMockを意味の正本にしない。初回はGraph出辺操作だけを実Go生成で確認し、後続の決定表は競合・一意性・未確定を独立Expectedで検査する（#988/#1121/#2514）。

**REA・組織・Query/DB**：関係ID、向き、多重性を失わないGraphの成果は再利用する。ただし業務主体の同定、時間条件、部分取得、NULL、RLS、現在Grantを純粋Graphの成功で受理しない。通常`tei` CLIによる一Functionの実PostgreSQL Readと「未観測Relation≠制限なし」の修正は、#2586/#4495の並行P0として続ける。

**Studio・SHO・SUI・外部Harness**：同じSubject/Source Revisionと元位置を利用者がたどれることを先に確認する。AI OFFのread-only経路を基線に、FocusとPin、候補Diffと正式Apply、公開ContractとDisclosure、Document RawとAccepted Meaningを分離する。CLI/MCP/Harness間の受渡しが成功しても、実Window受領・Source書戻し・外部Effectの資格へ自動昇格させない。

**Pluginの自己構築**：Language／Operator／Data Provider／Target Generator／Lifecycle Hookを一度に自己生成しない。最初の純粋Graph Pluginで「意味ある処理の生成」と「実選択Artifactの使用」を証明し、次のread-only Inspector Pluginで再利用できる共通部分を確認する。新しいHost、第二Resolver/Registry、Graph専用Compiler、別のScenario正本は設けない。

### 15.50 着手判断・証拠の上限・引渡し

まず**D-Aの正式Readerで一件を通し、並行してD-Dに必要な全Childのpin伝播と非Plugin Subjectを実装する**。そのうえでD-B→D-C→D-Dを接続し、最後にD-Eの実Desktopで確かめる。これまでの#1163 Evidence Packet、#1180 Scenario、#2514 Independent Expectedをそのまま使い、Source/Meaning/Build/Runtime/Consumerの担当Ownerへ試験を返す。試験は原則として同一Source版、選択、Toolchain、実Process、Artifact、Attemptを照合し、外部Consumerの観測を残す。

本節の追補は、mainの実Go Sourceと統合済みPR・並行PRを確認した**設計・計画更新のみ**である。新たなGo/Node/Windows/実PostgreSQLの実行、正式`*.tei.md` Parser、製品Plugin Invoke、Stage1→Stage2 Desktop、現在Grant、Ownerによる業務意味の受理は**今回実施していない**。個別Reference試験の成功を製品資格へ転用せず、実装PRごとにexact HEADのCIと独立Expectedを確認する。

<!-- tei-dogfood-20261115-reader-product-exit -->
### 15.51 一つのReader差分に必要な実装・試験・証拠を固定する

§15.46〜15.50は[PR #4824](https://github.com/hat47x/tei-platform/pull/4824)でmainへ統合された。本節では同じ工程を増やさず、最初のD-A（S0-A）を**実装PRとして完了できる大きさ**に落とす。目標は、管理対象の`*.tei.md`を見つけたという報告ではなく、**明示的に選んだGraph/Rule一件の原文が、実Workspaceの読取境界を通って、元位置を保った型付き候補へ到達した**という実証である。正式な意味受理と生成物の実使用は、さらに別の受入とする。

本節を起草した時点では`internal/workspace/tei_md_source_guard.go`が管理Rootの`*.tei.md`を`TEI_MD_PARSER_UNBOUND`で停止していた。その後、内蔵Rule Readerが製品Loaderへ接続され、この旧Guardは廃止された。現在の選択・未束縛拒否は`internal/workspace/authoring_language.go`で扱う。実装済みの範囲と次工程は§15.61に整理する。さらにmain統合済みの[自己記述設計 #4834](https://github.com/hat47x/tei-platform/pull/4834)が確認したとおり、`reference/dsl-language-plugin/selection.go`の`ParseSelected`は**選択済みの入力を解釈するReference**であり、製品のManifest/LockからLanguage Providerを選ぶ入口ではない。存在しない製品選択機能を前提にGuardを外すことはできない。

当初のA0は、**製品がLanguageと実装を明示選択できるか確認し、選択がなければ理由付きで止める**という問題だった。内蔵`tei.rule-authoring/v0`ではManifest選択が実装済みだが、外部Language PluginのResolver/Lock接続やGraph Readerの正式選択は別途必要となる。A0が成立した場合に限り、A1：`readPinnedWorkspaceFile`等の同一Load時原byteを実Readerに渡す、A2：Source Indexで元位置を照合する、A3：未選択拒否と旧`*.tei`互換を検査する。新しい選択RegistryやManifest構文を便宜的に作らない。この小さな分割は#4834のS0-Aと一致させ、#2621/#988/#1018/#2823へ実装を引き渡す。

| 実装境界 | 通過したと認める最小の観測 | 止める入力 |
| --- | --- | --- |
| **選択** | Workspaceの管理Source一覧から、指定した一ファイルとそのRole・Language/Parser版を一意に解決 | 未選択、複数一致、Parserが未束縛、管理外Draftを暗黙に昇格 |
| **読取** | 同一Loadで得た原byte列、正規化前の位置、実Source Revisionを保持し、Parserが受け取ったbyteとの一致を外部から照合 | 検査時と解析時で別byte、同名ファイル差替え、古いSource Indexの再利用 |
| **解釈** | Node ID・有向Edge ID・RuleのRoleを、既存の型付き候補へLossを明示して渡す | 同じ表示名のNodeの融合、多重Edge消失、説明文・図を無断で実行用宣言に変換 |
| **Source復帰** | 候補の出典を現在のRoot/Revisionと照合し、元byteの範囲へ戻れる | CRLF/BOM/非ASCII位置の混同、Source位置だけの一致を現在の原文再取得と偽称 |
| **後段への引渡し** | 実Buildに渡した入力memberと選択候補の対応を記録する。まだBuilderを呼んでいない場合は「未実行」と明示 | Candidate生成だけでAccepted Meaning・Product Generator・Build資格を立てる |

試験には既存`testdata/tei-md-graph/`の同Label・多重有向Edge・逆向きEdgeを使い、Root外のDraft、未選択Source、旧`*.tei`の現行Consumer、旧新同Subject衝突を負例に含める。新しいMarkdown Grammarを独断で標準化しない。**最初の実装PRの終了条件は「選択一件が既存Load経路から候補とSource位置まで実際に通り、それ以外は正しく止まる」**である。Product Provider Invokeや正式Meaning受理の合格をこのPRに含めない。

### 15.52 出力が一致しても「同じSourceから正しく生成した」証拠にはならない

他のレーンから得た反証を、初回GraphのGenerator・Builder検収にそのまま適用する。Mainの[#4758](https://github.com/hat47x/tei-platform/pull/4758)は候補構造指紋を生成Binaryから照会できるようにし、[#4759](https://github.com/hat47x/tei-platform/pull/4759)は構造が同じでもSource Indexの旧Revisionを拒否した。[#4761](https://github.com/hat47x/tei-platform/pull/4761)では、Binaryが同じ候補指紋を自己申告していてもGoの実判定が変わり得ることを確認した。したがって**Raw Source、解釈された候補、生成Go、Builderが実際に読んだmember、Binary、Consumerが得た結果**を、相互に置換できる指紋として扱わない。

| 一因子変更 | 独立に確かめる結果 | それだけでは言えないこと |
| --- | --- | --- |
| Graphの配置・表示だけを変更 | Raw byte版は変わり、出辺の意味・生成判断・Consumer結果は不変 | 元Sourceの再確認を省略できること |
| `E2: A→B`を`B→A`へ変更 | 基準の`A={E1,E2}`、`B={E3}`から、`A={E1}`、`B={E2,E3}`へ変化 | 生成Goの差分だけで実Plugin呼出しも済んだこと |
| 生成Goの条件を事後改変 | 自己申告の候補指紋が一致しても、実Binary digest・結果が異なれば不一致を検出 | Binaryの自己申告によって実行ロジックが保証されること |
| 公開Manualだけを変更 | Manualの元Sourceは失効し、Graph候補の処理は必要以上に再生成しない | 選択Pluginの版・Lockが一致すればManualを開示できること |
| WindowのNULLを0または行欠落へ変更 | 行ID・NULL/0/不在・取得件数を別々に検査する。Mainの[#4822](https://github.com/hat47x/tei-platform/pull/4822)は平均値が同じでも入力が欠け得ることを実DBで示した | 結果値の同値によって入力集合・Coverageが完全だったこと |

この比較に使うFixtureと独立Expectedは#1180/#2514に一つだけ保持する。Generator検収#4544は、**TEI意味から判断処理を生成したか**を確認する。生成したJSONの表示、Go Wrapperによる手書き関数への委譲、実行されない生成物は生成範囲へ算入しない。正式Readerから生成した結果と、限定Referenceだけで生成した結果も別のClaimにする。

### 15.53 Product CLIと自己再構築に必要な因果の証拠を一行ずつ残す

初回Graph Pluginの実使用は、「選択した」「ビルドした」「呼び出した」を分けて確かめる。#951/#1251の既存Resolver/Providerと#2595/#2831のBuild Executionを利用し、同じSource/Generator/Target/Toolchain/Artifactの選択が、**実際のInvokerとConsumerで使われた**ことを確認する。選択B／実起動A、旧Pluginの使い回し、同じ出力を返す別Binaryは、結果が正しくても失敗である。

Stage1→Stage2でも同じ方法を使う。固定した外部SeedはStage0として明示し、Stage1の**実行Process image・起動引数・発行したBuild要求・全Childへのpin・実Builder・生成Stage2 ArtifactSet・Stage2 Consumer結果**を一つのAttemptに結ぶ。再現性確認の二度目のChildにもpinが届かなかった#4634の問題を未解決の負例として保持する。Stage0が二度Buildした事実や、同じbyteのStage2が存在することだけではStage1再入と判定しない。

現行`BuildIntent`には`go-command` Recipeと`go-package` Source Kindがある一方、non-Plugin Studio Subjectの正式なBuild処理には断線が残る。#4583では架空のPluginを登録して回避せず、既存Build Execution/ArtifactSetの正式な非Plugin Subjectに接続する。N0生成TS→N2実esbuild→N3 Go/Wails実exe→Windows WebView2の各入力memberと実使用を照合する。これはCLI先行のGraph Plugin実証と**並行して進める製品P0**であり、GUIの完成をD-A〜D-Dの着手条件にはしない。

Plugin文書については、mainの[#4800](https://github.com/hat47x/tei-platform/pull/4800)と[#4826](https://github.com/hat47x/tei-platform/pull/4826)から実選択版・Lock・直接上位Pluginの選択を確認できる。しかし文書の帰属SourceRef、本文、Audience、現在Disclosure、Grantはまだ別資格である。#4714/#4679の通常Markdown Manual一件の読取を、業務`*.tei.md`の正式Reader完了に従属させない。

### 15.54 人間・AIの一往復と、main統合を認める品質の境界

Studioで元のSource位置を表示するS-LOCと、現在のWorkspace/Source Revision/Disclosureを照合して**原文を開き直すS-OPEN**は別作業である。Main統合済みの[Desktop Source復帰設計 #4823](https://github.com/hat47x/tei-platform/pull/4823)を利用し、Locatorの表示成功をSourceの再取得・編集許可へ昇格させない。AI OFFの読取操作を先に成立させ、HarnessやSHO/SUIへ渡す場合も、固定した対象・開示範囲・実受領を別々に確認する。GUI上の表示名、描画用Edge ID、後着した古いReplyを意味IDとして採用しない。

**CIと統合の扱いもdogfoodingの一部とする。** [PR #4824](https://github.com/hat47x/tei-platform/pull/4824)はmain統合済みだが、当該HEADのRepository Healthはfailureで、ログには`internal/plugin/management/document_preflight.go`のgofmt差分と`workbench_revision_mismatch`がある。前者の修正[#4818](https://github.com/hat47x/tei-platform/pull/4818)はmain統合済み。後者の修正候補[#4812](https://github.com/hat47x/tei-platform/pull/4812)は**closed/unmerged**であり、同PRの過去CIを現在mainの成功とみなさない。ここでHealthの失敗を、docs-onlyだからといって合格へ書き換えない。

次のコードPRはD-Aの「選択一件・同一byte・候補とSource位置・負例」だけとし、Ownerの#2621/#988/#2823へ渡す。Generatorは#4544、実Pluginは#951/#1251、自己再構築は#2831/#4583、実PG Function Readは#2586/#4495がそれぞれ責任を持つ。各PRの実行可否は**そのPRのexact HEAD、現在mainとの競合、独立Expectedと実Consumer**で判断する。本文の追加だけでは実Go/Windows/実DB/正式Reader/実Plugin/Stage2/Owner意味受理を新たに合格としない。新Host・第二Parser/Resolver/Registry・Scenario正本を増やさない。

<!-- tei-dogfood-20261115-actual-reader-and-ci-triage -->
### 15.55 Reader選択を作り込みすぎず、二つの実利用経路を先に開通する

§15.51のA0〜A3は、自己記述[#4834](https://github.com/hat47x/tei-platform/pull/4834)の「Reference `ParseSelected`は製品Language Provider選択を行わない」という実コード確認を出発点とした。後に内蔵`tei.rule-authoring/v0`のManifest選択とLoadがmainに実装されたため、今後は内蔵Readerと外部Language Pluginを分けて判定する（§15.61）。最初から汎用Language Registryや第二Parserを作るのではなく、既存のContract／Profile／Lock／Workspaceをどこまでつなげば**選択された一Readerだけ**を利用できるかを調べる。構文・Roleが未確定なら、その部分は候補または`unsupported`として残す。専門家にとって読みやすいMarkdownの記述形式を、初期のGeneratorやGo内部型に合わせて固定しない。

**最初のReader PR**は、選択Sourceの原byteとReaderが実際に受け取ったbyteの同一性、Source位置とRole、GraphのNode/Edge IDおよび方向と多重性、未選択・重複・非管理の拒否に範囲を絞る。読めた候補をOwner受理済みMeaningと同一視せず、`*.tei.md`を管理対象にしただけで旧Guardを無条件に解除しない。Builderへの入力接続とコード生成は次の別PRにする。

Readerの実装が完了する前でも、二つの仕事は独立して前へ進められる。

- **実CLI/Providerの一往復**（#4495/#1251）：公開された一つのpure Entryに対して、現在のSelection／型付きInput／Provider実体／実Invocation／Consumer結果を同一Attemptで検証する。Mainの既存Capability InvocationやHost Carrierをそのまま業務Entryの公開・認可と読み替えない。[Script Launch検討 #4837](https://github.com/hat47x/tei-platform/pull/4837)は実装箇所の案であり、製品実Callの合格ではない。
- **Studioの生成・実受領**（#2831/#4583）：既存の生成Inspector/Workbenchを非Plugin Build Subjectで扱い、N0→N2→N3の実入力member、Stage1の次Stage要求、実Windows WebView2受領を別々に追う。[Bootstrap整理 #4839](https://github.com/hat47x/tei-platform/pull/4839)のとおり、#4812は旧HEADで実CIが成功していても**closed/unmerged**である。Assetを現行mainへ取り込む作業と実Consumerの受入は分ける。

そのうえでGraph/Rule生成を、限定Referenceの成功から正式Reader由来の実Builder／実Providerへ接続する。BRMSのUnique判断は[main設計 #4835](https://github.com/hat47x/tei-platform/pull/4835)に従い、**Rule集合が確定したか**と**条件に必要なData/Relationが取得できたか**を別に検証する。局所的な矛盾検出はできても、未取得のRuleがある状態で唯一解・該当なしを保証しない。Windowで見つかったNULL／0／行不在の違いも同じ「出力だけでは必要な入力を証明できない」という反証に利用する。

### 15.56 dogfooding計画自身も、失敗を原因別に追える形で統合する

[PR #4836](https://github.com/hat47x/tei-platform/pull/4836)の初回HEAD `9d191fc` では、差分は本設計書への追記だけで、Cache Full/Incrementalは成功、Issue-to-DesignとRepository Healthは失敗した。実ログで確かめた原因には、`internal/jsonl.ReadBytes`の重複宣言、Studioの`workbench_revision_mismatch`、Workflowの版／concurrency設定、設計索引とMarkdown相対リンクの不整合がある。このPRの追記を検証済み製品実装と取り違えない一方、既存mainの失敗を「計画だけだから無視」とも扱わない。

重複`ReadBytes`は[PR #4844](https://github.com/hat47x/tei-platform/pull/4844)で、既存`jsonl.go`の実装を残して重複ファイルを削除し、main統合された。これはコンパイル上の一障害の修正であり、WorkbenchやWorkflow／索引の別障害まで修正した証拠ではない。#4812の未統合Workbench修正を旧版から無条件にコピーしない。今後のCLI検収では、実バイナリのBuild失敗をSource/Meaning/Providerの不合格と混同せず、まず阻害した工程と実際に起動できた工程を分けて残す。

**docs-onlyの統合判断**では、対象HEADの差分が既存計画の追記だけであること、既存§15.1〜15.54を保持すること、Markdown見出し・表・リンクが整合すること、既存mainの失敗と変更に起因する新しい失敗を区別することを確認する。全体CIの不合格をPASSに書き換えず、必要な修正を各Ownerへ返す。実装PRの資格はこれより厳しく、対象HEADでReaderの実Source読取、独立Expected、実CLI／Provider／Consumer、Stage1→Stage2実Processをそれぞれ検査し、未実行は未実行のまま示す。計画をマージすることは、それらを製品として受理することではない。

<!-- tei-dogfood-20261115-admission-controls -->
### 15.57 同じSourceを扱っても、Referenceの成功と製品の受理は別に確かめる

§15.51のA0〜A3を実装へ渡す前に、**現行製品で通っている読取り、限定Referenceで通っている解釈、未実装の製品Markdown読取り**を三つの対照として固定する。これは新しい入場ゲートではなく、既存#988/#1018/#2621と#1180/#2514の正負試験に共通の観測条件を渡すものである。

| 対照 | 実際に確かめること | 未確認のまま残すこと |
| --- | --- | --- |
| **現行製品の正例** | mainの[Go実装 #4853](https://github.com/hat47x/tei-platform/pull/4853)が扱う`reference/workspace`の`semantic-capability:sales.order.submit`について、`InspectSubject`のCanonical ID・read-only制限、`semantic/sales/order.tei`の元byte/Source Index/Range、`TraceSubjectSources`との対応を確認する | Entry公開、Provider起動、業務Effect、別形式のReader |
| **限定Referenceの正例** | `testdata/tei-md-graph/baseline.tei.md`を、明示した合成Language PinとE1 `ParseSelected`で候補として読み、Node/Edge ID・Ruleの元byte位置を確認する | 製品Manifest/LockによるReader選択、WorkspaceへのMeaning受理 |
| **現行製品の拒否例** | 同じGraph Markdownを管理Rootに置き、製品`workspace.Load`が`TEI_MD_PARSER_UNBOUND`で止まることと、未管理Draftを意味入力に数えないことを確認する | Product S0-Aの正例成立 |

最後の二つを同一Graph原文で照合する試験案は[PR #4857](https://github.com/hat47x/tei-platform/pull/4857)にある。ただし同PRは**closed/unmerged**である一方、`reference/dsl-language-plugin/workspace_admission_boundary_test.go`のGoファイル自体は現在のmainに存在する。**PRのマージ状態、Blobの収録、対象HEADでのGoテストPASSは別の事実**として記録する。内蔵Ruleの正例を追加するときも、外部Graph Markdownの未選択拒否を消さない。Reference解析の成功をもって製品Guardを解除しない。製品選択元のA0を先に確定できなければ、意図的な`unsupported`で止める。

### 15.58 Sourceの位置・正式な同一性・編集対象を一つのIDへ押し込まない

[製品Inspectorの実Go回帰 #4853](https://github.com/hat47x/tei-platform/pull/4853)は、Source Indexの参照0件だけではCanonical Subjectの不存在を確定できず、存在しない`sales.not_declared`は製品`InspectSubject`の`SUBJECT_NOT_FOUND`と別に扱うことを固定した。Sourceの存在、型付き意味ID、Provider実選択、現在の実行権限は互いの代用品ではない。

さらに[REAの並行Relation修正 #4850](https://github.com/hat47x/tei-platform/pull/4850)では、同じ構造キーに複数候補があるときに配列順で勝手な一対一対応を作らず、個々の相手側Source/Attemptを空のまま曖昧な候補群として報告するようになった。これをGraph dogfoodingの負例へ戻す。**同じLabelのNode、同型のEdge、同じ関係の再取得、Source位置の一致から、正式Relation IDや編集対象を決めてはならない**。一対一を証明できないときは、新旧の候補集合と必要なOwner判断を示す。

[Studio S-LOCの試験案 #4854](https://github.com/hat47x/tei-platform/pull/4854)は`source-locations.ts`でRole・相対Path・byte offset・Artifact指紋を保持する限定テストを用意したが、**closed/unmerged**であり現在のWorkbench実画面に入った証拠ではない。[mainの製品計画 #4846](https://github.com/hat47x/tei-platform/pull/4846)が記録する局所7試験PASSも、埋込JS・Pin UI・Windows Consumerの受入とは別である。Source位置を表示できても、その位置から原文を再取得するS-OPEN、編集書戻し、AIへの送出を許可しない。byte offsetを日本語文字数やEditorのUTF-16列位置に暗黙変換しない。

### 15.59 次の製品実装PRは、境界一つにつき独立して検証する

Readerの次のPRでは、内蔵`tei.rule-authoring/v0`のManifest選択・同一Load読取りという成立済みの経路と、外部Language PluginのContract/Lock選択という未接続の経路を分け、**実際に選択を供給するAPIと入力版**を明示する。E1 Referenceの`Selection`を合成して成功させるだけでは不十分である。A0が未実装と確定したら、未束縛を維持したまま必要な最小の製品契約接続をOwnerへ返し、独自のResolverや選択Registryを追加しない。A1〜A3は、A0で実際に選択された一件について次を通す。

- Readerへ渡った原byteがWorkspaceの同一Loadで取得されたものであること。Source Index、候補の元byte範囲、同Label別Nodeと多重EdgeのID・方向を照合する。
- 選択Sourceを欠く、未束縛、複数選択、選択版不一致、旧新同Subject競合、Source A→B→A、Root外Draftの各拒否が実際に働くこと。通常`*.tei`の現行読取は退行させない。
- Parser Candidate／Accepted Meaning／実Builder Input／実PluginのRuntime／外部Consumerは、各工程が未到達なら`NOT RUN`と記録すること。一次ソース・独立Expected・実観測の版を相互に流用しない。

**実Goを一度に全部変更しない。** 最初の検収はA0の選択可否と拒否の実装位置、次にA1〜A3の同一Source byteからの候補・Source位置、次に§15.52の意味付きGo生成と実Consumerで切る。すでにあるReference試験・計画・独立Expectedを第二の正本として複製しない。

### 15.60 通常CLIの実ProviderとStudioセルフビルドは並行して止まらず進める

[組織Queryの修正 #4847](https://github.com/hat47x/tei-platform/pull/4847)は、宣言された`valid_at`／`known_at`とSQL／実Binderの入力名を合わせた。これは製品の公開Entryにも通じる反証である。Source上で同じ意味を宣言していても、**受理Input→実Typed Request→実Binder→実Provider引数**が一致しなければ、呼出しの成功を主張しない。未宣言Alias・欠落/NULL/未取得・時点やRead Scope不一致は、意味の省略に進む前に止める。

Plugin文書の実CLI対照は[#4845](https://github.com/hat47x/tei-platform/pull/4845)で検討された。公開Manualの存在と、実製品`tei commands`／`plugin-inventory`／`plugin-lock`で発見できる版・Lockは別資格である。#4845は**closed/unmerged**であり、通常Markdown文書のProduct Readや実Plugin Invokeまで成立したとは扱わない。正式`*.tei.md` Readerの完成を、この並行作業の新しい開始条件にしない。

Studioも同様に、非Pluginの実Build Subject→Stage1自身のBuild要求→全Child/Builder pin→Stage2 ArtifactSet→Windows WebView2受領へ進める。未統合S-LOC投影や古いWorkbench Bundleの合格を、この経路の代用にしない。P0-S（Reader）、P0-R（実Provider）、P0-B（Stage1→Stage2）は相互に必要な共通機構を使うが、初回の実証を阻む新Hard Dependencyとして結合しない。

**統合時の品質判断**は、対象HEADと現在mainの比較、差分が意図した範囲だけであること、実行した試験と実行していない試験の区別、独立Expectedの改変有無を一組として残す。mainのHealthが既存障害で失敗する場合も失敗を隠さず、変更に起因した新しい問題と切り分ける。コードPRで製品の実Call/Consumerを要求する場合は、全体Healthの説明だけで実試験を省かない。この追補自体は設計・計画であり、新しいGo/Node/Windows/DB検証、正式Reader、Owner意味受理の完了を意味しない。

<!-- tei-dogfood-builtin-rule-reader-product-rebaseline-20261115 -->
### 15.61 製品に入った最初の内蔵Rule Readerを基線とし、未実装の領域を狭める

2026年11月15日のmain統合コミット[`7921b005`](https://github.com/hat47x/tei-platform/commit/7921b005a44d325983d24ca2b8b58b0737dd778d)によって、製品`workspace.Load`が`*.tei.md`を一律拒否する段階は終了した。現在の`internal/workspace/loader.go`と`internal/workspace/authoring_language.go`には、**Workspace Manifestの`languages:`で`tei.rule-authoring/v0`を選び、組込みの`tei.builtin.rule-authoring-markdown`で読む経路**がある。従前の§15.51〜15.60は検討・実装に至る履歴として保持するが、現状判断は本節を優先する。

実装が確立した境界は次のとおりである。

| 段階 | 現行製品で確認できる実装 | 残す検収 |
| --- | --- | --- |
| **A0：明示選択** | ManifestのLanguage ID／Contract Versionを受け、内蔵実装を一意に解決する。未選択・実装欠落・重複選択・複数実装による曖昧性は拒否する | 外部Language Pluginの実Resolver／Lock／実装digestまでの版拘束 |
| **A1：同一Loadの原文** | 管理Rootの`*.tei.md`一件を選択Readerへ渡す。定義領域は正確な`tei`コードフェンスだけ。Markdown本文・表・例示用フェンスを意味へ変換しない | Graph/Decision Table/KaTeXなど別Roleの正式Reader、外部Provider実Load |
| **A2：型付きRuleとSource位置** | `ParseRuleAuthoringMarkdown`→既存`semantic.Validation`へ接続し、`AuthoringSources`に読取観測を残す。Source IndexはLoad時のbyte anchorを使い二度目の異なるParseを避ける | 独立Expectedによる正負・版失効、実BuilderのInput member確認 |
| **A3：旧形式と拒否** | 未選択Markdownは`TEI_MD_PARSER_UNBOUND`。誤ったLanguage版、競合するRule ID、読めない定義領域は成功として通さない。旧`*.tei`のLoaderは残す | BOM／CRLF／非ASCII byte位置、同名・同ID競合、A→B→Aの製品回帰 |

`languages:`で指定できることは、Ownerが業務意味や実行権限を受理したことを示さない。`AuthoringSources`の件数は**読んだ定義領域・定義数の観測**であり、業務データ・Rule集合・必要Relationをすべて取得したという意味ではない。実装済みのReaderは**内蔵Rule表記の限定経路**であって、外部Language Pluginの一般機構やGraphの正式Markdown Readerではない。

### 15.62 次の製品PRを「実Loader回帰」と「意味付き生成」に分ける

直近の優先PRは、新しいLanguage Registryの構想ではなく**実際に収録された内蔵Readerの縦断回帰**とする。既存のManifest／Rule Markdown Fixtureを使用し、通常`workspace.Load`の実Result、`AuthoringSources`、`World.Semantics.Validations`、Source Indexのbyte rangeを同一Loadで突き合わせる。別に、Language未指定・誤版・重複Provider・二重Rule・閉じない定義フェンス・Markdown例示との混同で成功させない。外部GraphのReference正例と未束縛の製品拒否も**別Fixtureのまま保持**する。

その次のPRでは、内蔵Readerから得た一つのRuleを**実Target Generatorが読んだ入力**へ接続し、意味を含むGo判定ロジックを生成する。比較対象は次の三方式であり、少なくとも同一の機能例、独立Expected、Toolchain／Target、Source版、Consumer条件を揃える。

- **A：Goを直接実装**。既存方式の性能・可読性・保守量の基準値とする。
- **B：TEIで宣言してGo実装へ委譲**。宣言できた範囲と手書きGoへ依存する範囲を分離する。
- **C：TEIの意味からGo判定を生成**。生成コードの分岐を実Consumerが利用し、Rule変更に伴う差分と再生成を測定する。

[研究統合 #4872](https://github.com/hat47x/tei-platform/pull/4872)の比較を採用するが、Cの文字数や生成ファイル数だけで優位性を決めない。**業務記述の読みやすさ、手書き実装から移せた判断、変更後の修正箇所、検証工数、実行性能、正しい再生成・失効**を測る。同じ入力から生成しただけのJSON、生成Goからの手書き処理の単純委譲、実行されないコードを自己生成の実績へ算入しない。新しいGenerator専用Hostや第二Expected正本は作らない。

### 15.63 横断成果を「次に進めるための負例」へ変換する

Sourceの変更については、mainの[Capability回帰 #4870](https://github.com/hat47x/tei-platform/pull/4870)が、改行のみを変えてもCanonical/Worldが不変な一方でSource Revision/Index/Artifactが変わり、A→B→Aで同じbyteに戻っても旧Grantが復活しないことを検証対象とした。この**Source版と意味版の分離**をRule Markdown読取り・生成物再利用・Studio Pinにも適用する。Source位置があるだけでは現在のRaw Openや開示を許可しない。

REAの[Review要約修正 #4863](https://github.com/hat47x/tei-platform/pull/4863)は、曖昧な多重Relationを要約からも落とさず、未知Statusを成功へ丸めない。組織の[実PG負例 #4877](https://github.com/hat47x/tei-platform/pull/4877)は、同一Membershipの訂正版を保存・再読込できるという**正例ではなく、現制約の拒否**を確認した。Wagby比較の[共有表・複合キー整理 #4874](https://github.com/hat47x/tei-platform/pull/4874)と合わせ、**業務Identity／関係Occurrence／物理PK／表示Edge／訂正履歴**をGraphの一つのIDや物理行に押し込まない。初回Rule GeneratorのHard Gateにはせず、既存#1180/#2514へ拡張時の反証として残す。

Studioでは[Desktop契約 #4879](https://github.com/hat47x/tei-platform/pull/4879)が、実Capability→Inspect/Trace→S-LOC→Pin→正規Bundle→Windows WebView2→Stage1→Stage2を段階分離した。#4869のHost制限Fixture修正に続き、Pin操作の旧Controller整理[#4920](https://github.com/hat47x/tei-platform/pull/4920)と正規WorkbenchのWails埋込Asset同期[#4945](https://github.com/hat47x/tei-platform/pull/4945)がmainへ統合された。参照TypeScriptの成功を、埋込`main.js`／`index.html`の一致や実Windowsでの動作に昇格しない。**Studioセルフビルドと通常CLIの実Provider呼出しは内蔵Readerの追加検収を待たずに並行P0を継続**する。

この追補はmain上のGo Sourceとマージ履歴を読んで反映した**計画更新**であり、新Go/Node/Windows/PGの実行、内蔵Readerのexact HEAD回帰成功、正式Graph Reader、外部Language Plugin、Generator・Provider実Call、Stage2、Owner意味受理は本変更では実施していない。CIの不合格は別Ownerの原因を分類し、文書のマージを製品の受入票に転用しない。

<!-- tei-dogfood-cli-introspect-reader-ci-20261115 -->
### 15.64 実Readerの回帰を集約し、CLIの起動阻害を製品単位で解消する

[内蔵Rule Readerの製品Go対照 #4891](https://github.com/hat47x/tei-platform/pull/4891)はmainに統合された。`workspace.Load`の選択結果を既存`semantic.Validation`とSource Index／Inspector／Traceへ結び付け、説明用`text`フェンス内のRuleを未宣言として扱う。この局所的な**実コード・実試験の収録**と、そのHEADでの全体CI成功やOwnerの意味受理は別資格である。[Workspace回帰 #4890](https://github.com/hat47x/tei-platform/pull/4890)はmain統合済みで、内蔵Readerの二定義・未選択と版不一致の拒否・Source Index失効を実Go試験へ追加した。ただしそのHEADの実行結果は別途確認する。類似範囲を扱う[#4893](https://github.com/hat47x/tei-platform/pull/4893)はDraftであり、同じ正負試験を無条件に重複マージせず、**mainの既存Fixtureと独立Expectedへ固有の検証だけを戻す**。Graphと外部Language Pluginの正式Readerは未検収のままとする。

[前回dogfooding PR #4881](https://github.com/hat47x/tei-platform/pull/4881)のexact HEADでは、Issue-to-Designの製品CLIビルドが`cmd/tei/main.go`の未使用`dbIntrospectSemanticFlag`で止まった。コードを照合すると、既存の`db-introspect`はコマンドとして認識され、`runDBIntrospect`にはPostgreSQL／SQLiteの物理Schema読取りと、明示`-semantic`時の`schematosemantic.Project`が実装されている一方、正規`main`から呼ぶ分岐が欠けていた。そこで本作業では、未使用フラグを削って機能を隠すのではなく、**既存のread-only処理をWorkspace／Worldロード前に接続**する。必須Provider／DSNと余分な位置引数を先に検査し、未指定ならDBへ接続せず拒否する。

ただし`db-introspect -semantic`が返すのは**物理DB Schemaから推定した意味候補**であって、Ownerが受理したData/Relation/業務Keyではない。実DBの観測・Read Scope・Snapshot・部分取得・時点、SourceとTargetへの対応、現在Grantを別々に記録する。CLIが起動することと、実DBの成功・業務Meaning・Graph/Rule生成・実Provider・Windows Stage2を混同しない。

この小修正の受入は、(1) 対象HEADで`cmd/tei`がコンパイルされる、(2) 通常CLIで`db-introspect`がWorkspaceなしに既存関数へ到達する、(3) 引数不備・非対応Providerで正しく拒否する、(4) `-semantic`の指定なしに意味投影しない、の四点に限定する。他パッケージの既存CI障害は失敗のまま切り分け、#2621内蔵Reader、#4495実Provider、#2831/#4583非Plugin Stage1→Stage2の並行P0を変更しない。

<!-- tei-dogfood-rule-evaluation-meaning-generation-20261115 -->
### 15.65 同じ意味の二表記とEvaluatorの実Readから、生成Goの最初の義務を固定する

[製品Go回帰 #4900](https://github.com/hat47x/tei-platform/pull/4900)では、旧`validation`宣言と内蔵Markdown `rule`宣言が**同じ型付き`semantic.Validation`**へ収束することを、`quantity_positive`と`line_number_unique`のID・Kind・Attribute・Relationを含めて検査する。Source Indexのbyte範囲と文書の出典は表記ごとに残し、旧新二重宣言は拒否する。これは「表記を変えても意味が等しい」という基線であって、生成コードが動いた証拠ではない。

[実Evaluator接続 #4901](https://github.com/hat47x/tei-platform/pull/4901)では、実Workspaceで選択したRuleを同じLoadのInspector/Source Indexで照合し、既存`validationeval.Evaluate`へ渡すGo試験がmainに入った。数量の正値／0／NULL／未取得と、明細番号の非重複／重複／明示された空集合／未取得Scopeという**8つのExpected**を用いて、`Number`／`RelationKeys`が要求した読取りを確かめる。ただし値を供給するのはテスト専用の合成Sourceであり、実DB／Providerから取得した保証にはならない。これらの試験コードのmain収録と、exact HEADの全体CI PASSも別々に記録する。

次のR1製品実装を、同一RuleのSource→型付きValidation→Generator→実Go判断の**一本の経路**に限定する。入力値だけを変える試験では生成コードを固定し、読取の不在・NULL・0・正値で判定が変わることを照合する。Rule条件を変える試験では入力とToolchainを固定し、**生成Goの判断箇所と実Consumerの結果がともに変わること**を確かめる。検収では次を分ける。

| 比較対象 | 固定するもの | 独立に確かめるもの |
| --- | --- | --- |
| **旧表記とMarkdown表記** | Ruleの意味ID、型、必須Read、対象Consumer | 同じ生成意味と実結果。ただしRaw SourceとSource Indexは別版 |
| **同じRuleで入力のみ変更** | 受理Meaning、生成Go、Toolchain | 値・NULL・欠損・空集合とRead Footprint、独立Expectedへの一致 |
| **同じ入力でRule条件のみ変更** | Source対象、Target、入力、Toolchain | 生成判断と結果の双方の差分、旧Artifactの正しい失効 |
| **Provider／Consumer接続** | 契約IDと版、選択Artifact、Read Scope | 実Provider呼出し、実Readの充足、別Consumer受領。合成Evaluatorでは代用不可 |

この義務は[Plugin縦断計画 #4887](https://github.com/hat47x/tei-platform/pull/4887)のR1〜R3へ返し、生成Goの行数・手書き処理への委譲・単なる値の一致を自己生成成果に数えない。Graph／Windowの正式Reader、外部Language Plugin、Stage1→Stage2は引き続き独立P0／後続検収とする。

### 15.66 CIの失敗を、現行のどの境界が止まったかで分類する

前回の`db-introspect`実行入口PR[#4896](https://github.com/hat47x/tei-platform/pull/4896)では、Goビルドを含むAction SurfaceとThree-viewの**実CLI試験が当該HEADで成功**した。Cacheと依存脆弱性チェックも成功した一方、Issue-to-DesignとRepository Healthは失敗した。実ログでは`cmd/tei/rea_evidence_test.go`が現行`reaEvidenceOuterArgs`／`reaEvidenceResult`にない`observationID`、`relationID`、`Candidates`を参照しており、同じpackageのGo testをコンパイルできない。さらに`tools/reference-application-binary`の旧module importなど、別原因がある。**新しいCLIテスト5ケースは未実行であり、実CLIビルド成功からそのPASSを推定しない。**

現行CLIの起動阻害に対しては、既存`runDBIntrospect`への接続と`-provider`／`-dsn`必須検査を採用し、未使用`-semantic`宣言を単に消す案[#4895](https://github.com/hat47x/tei-platform/pull/4895)とは一つに絞る。実DBの物理Schema取得／意味候補投影ができたという受入には、別の実行試験を要求する。新しいRunner・第二の意味Store・独自Resolverを設けず、現行`AGENTS.md`の「変更範囲に必要な検査」と各Ownerの独立Expectedへ返す。

この追補ではmainへ入ったGoテストと旧HEADのCIログを根拠として記録した。**新しいPR HEADのGo test／実DB／通常CLI実Provider／Windows Stage2／Owner意味受理を今回実行したものではない**。統合する場合も、その差分によるCLI起動回復と、現在mainに残る失敗を区別する。

<!-- tei-dogfood-generated-rule-edit-and-build-handoff-20261115 -->
### 15.67 局所的な実Go生成の成立を受け、Source改訂→生成結果の因果を試す

mainに[実Go生成 #4911](https://github.com/hat47x/tei-platform/pull/4911)が統合された。既存の内蔵Rule Readerで選択した`quantity_positive`から、解決済み`std.decimal`と型付き`semantic.Validation`を入力に、実際の`value.Sign() > 0`を含むGoを生成する`internal/semantic/validationgen.GeneratePositive`が加わった。別Go Processで正値／0／負値／NULL／欠損を実行する試験コードも存在する。未対応Kind／型／Relationを拒否し、既存`validationeval.Source/Result`を用いるため、第二EvaluatorやDSLへのGo構文露出を増やさず、**単なる手書きEvaluatorへの委譲を越えるR1の局所実装**となった。ただし、PRのマージと、その正確なHEADに対するGoテスト成功、製品Builderによる生成物消費は別資格である。

後続の[Rule原文改版回帰 #4932](https://github.com/hat47x/tei-platform/pull/4932)と[生成バイナリ対照 #4930](https://github.com/hat47x/tei-platform/pull/4930)がmainに統合された。両者は、**隔離したWorkspaceのMarkdown原文でRuleの参照属性だけを変更**し、同じManifest・Rule ID・入力・型`std.decimal`を保ちながら、実`Workspace.Load`→Source Index→型解決→Go再生成→別Go Process／実コンパイル済みBinaryの読取先と判定差分を検査する。旧Source Indexは改版後のRaw byteを拒否する。第二の`std.decimal`属性は両試行で同じ一時Data定義へ追加し、元のFixtureを変えない。`std.integer`・`std.money`への暗黙変換や、同一IDを根拠とする旧生成物の再利用は引き続き受理しない。

この回帰は、実SourceのReaderと実Go生成器を**テスト関数が接合した**局所R1の証拠である。[#4978対象HEADのRepository Health](https://github.com/hat47x/tei-platform/actions/runs/43699354375)では`tei/internal/semantic/validationgen`のパッケージ試験が成功したが、全体Healthは別の失敗により不合格だった。Generatorが正式な製品Builderへ選択されたこと、Build IntentへSource/Toolchain/Targetを束縛したこと、Plugin Runtimeへ収録したこと、通常製品CLIからProviderが呼ばれたこと、Ownerが業務意味を受理したことには昇格させない。

### 15.68 R2へ渡す最小の実装契約と、失格になる再利用

R2では、`GeneratePositive(rule, attributeType, packageName)`の戻りbyteだけで実装を採用しない。この関数は現在、**Readerの選択元、Source occurrence、Language/Generator版、Owner受理、実Build Contextを引数に持たない純粋Lowering**である。この簡潔さは維持し、選択・権限・Buildの責務を生成関数へ重複させず、既存Builder/Build Intentの呼出し側で証拠を結び付ける。

| R2に必要な実証 | 確認する内容 | 失格となる条件 |
| --- | --- | --- |
| **入力閉包** | 選択Manifest/Language版、管理Sourceの原byteと位置、Rule／Attributeの型、独立Expected、TargetとGenerator版を実Builderの入力として固定 | テストで合成した`semantic.Validation`だけを製品生成元と呼ぶ |
| **生成・Build閉包** | 実`GeneratePositive`のbyteとdigest、Builderが読んだ同じbyte、Goコンパイラ／依存版、生成ArtifactとWorld／Model／Artifact Revisionを別々に記録 | 同値別Go、旧生成物、手作業で置いた`generated.go`を生成済みとして再利用 |
| **変更追随** | 条件・参照Attribute変更なら実Go判断・Read Scope・実Consumer結果を再検収。Markdown説明文の変更ならSourceの再確認と意味不変を別票にする | Source A→B→Aで古い受理票・Grant・Build資格を自動復活 |
| **Runtime閉包** | 選択Providerと実Entry、許可された入力Read、結果・Effect/Receipt、通常製品CLIと独立Consumerの実観測 | Build成功やGenerated Goの単独`go run`を実Provider Callへ昇格 |

現在のmainには`tools/reference-go-build-from-plan/validationgen_build_binding_test.go`もあり、生成Goの実byteを既存の**参照BuildPlan Builder**が読み込む試験を収録している。[#4978対象HEADのRepository Health](https://github.com/hat47x/tei-platform/actions/runs/43699354375)では`tei/tools/reference-go-build-from-plan`のパッケージ試験が成功した。これはR2の前段となる実消費の根拠であり、**製品CLIが選んだ正式Builder／Build Intent・Plugin Lock／Runtime Providerの資格ではない**。初回の正式R2はpureな数量判定一件に限定する。新Registry／Host／独自Runner／第二意味正本を増やす前に、既存Build Intentから生成byte／Source版／Generator版／選択Builder／実Artifactをどこまで一Attemptで束縛できるかをOwner #4544／#1121へ返す。R2の実ArtifactとR3の実Provider/CLI、R4のStudio Stage1→Stage2はそれぞれ実消費の証拠を持つ。Node Flowや簡易APIも同じOperator/Function/Processの投影として後続で検証し、初回Rule生成PRのHard Gateへは追加しない。

<!-- tei-dogfood-rule-language-boundary-after-r0-product-20261115 -->
### 15.69 宣言を読めないときも、言語選択・Source位置・修正先を区別する

[Rule Reader専用CIと誤配置診断の修正 #4997](https://github.com/hat47x/tei-platform/pull/4997)がmainに統合された。通常の`*.tei`に`rule`を書いた際、従来は「type、data等を期待」という汎用構文エラーだけだったが、`syntax.ParseSemanticFile`が**Rule Authoringの宣言を誤配置した**と語句位置つきで説明する。正しい入口は、Manifestで`tei.rule-authoring/v0`を明示選択した`semantic/`配下の`*.tei.md`と`tei`コードフェンスである。既存`validation`へ勝手に変換したり、未選択Readerで解釈したりしない。廃止された`tei_md_source_guard.go`を参照していた専用CIも、現行`rule_authoring_markdown_loader.go`とParser／実テストへ更新された。

この到達点を三つの義務として次の受入へ残す。

1. **認識できないことを説明する**：Syntax Errorと配置ミスを分け、管理対象Sourceのpath・原byteの`rule`四字・読み取るべきLanguage/Versionを診断する。未知トークンをRule候補に格上げせず、従来の未知語診断も保つ。
2. **意味保存を推定しない**：旧`validation`とMarkdown `rule`が同じ型付き`semantic.Validation`になり得ても、原文とSource Indexの版は異なる。診断からQuick Fixを提案する将来のStudioでは、ユーザー確認の前にファイルを移動・改稿せず、再Load・旧Index失効・独立Expectedを改めて検査する。
3. **実装到達と試験結果を分ける**：既存`internal/syntax/rule_placement_test.go`と`internal/workspace/rule_placement_source_diagnostic_test.go`のfocused Go試験に加え、修正された`tei-md-parser-unbound-ci.yml`の**正確なHEAD**で結果を照合する。CI設定の修正・PRのマージだけでは、正式R2 Builder選択、R3実Provider/CLI、Stage1→Stage2、Ownerの意味受理は成立しない。

これは[Plugin縦断設計§14.9](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)のR0入口に対応する**dogfooding上の検収索引**であり、新しいLanguage Registry、Reader、意味Store、Error体系を作る計画ではない。今後のGraph/Node/Windowや文書表現へ広げる際も、選択されたSourceのみに正式意味を与え、宣言として読めない部分を黙って成功させない。

<!-- tei-dogfood-real-cli-build-and-operator-pins-20261115 -->
### 15.70 実CLIから生成Goをビルドできた次に、出典と実装選択を同じ試行へ束縛する

[PR #5009](https://github.com/hat47x/tei-platform/pull/5009)がmainへ統合され、実`Workspace.Load`で選択した`tei.rule-authoring/v0`の`quantity_positive`を`GeneratePositive`へ渡し、生成Goを**通常の`tei self-build`入口**でビルドする回帰が追加された。既存`buildintent.Resolve`、`reference-go-build-from-plan`、実Build Catalog、Plan Cross-check、Artifact Binding、再現性、隔離Go依存閉包を通し、完成Binaryを実起動して正／ゼロ／負／NULL／未取得の独立期待に照合する。これは「テストから参照Builderを直接呼ぶ」段階を越えるが、**テストが生成Goを一時packageへ配置し、そのbyteをBuild Intentへ渡している**点が重要である。元Markdown原byteと選択Reader／Generatorの版・資格が同一Build Intentの入力として証明されたわけではない。実行条件はLinux/amd64であり、試験の追加・マージとexact HEADでのGoテスト成功は別に扱う。

また、[PR #5007](https://github.com/hat47x/tei-platform/pull/5007)で、宣言済みOperatorの実装選択をWorkspaceの`implementations:`から`scenario evaluate-validations`へ接続した。選択された組込み数値実装の呼出しが証拠の`validationImplementations`に現れ、0に対する`non-negative`と`non-zero`で別の判断を返す。これは**選択がWorldの業務意味と同一ではない**ことの実例でもある。現在の生成Scenario CommandはScenario／World／Plugin Lock／Fixtureを照合するが、Operator実装の選択だけを変更しても旧Commandが失効する保証は未実装である。名称と実際の呼出しの一致だけで、実装の業務意味受理や現在Grantを認めない。

| 次の検収 | 同一Attemptで確かめること | 拒否すべき負例 |
| --- | --- | --- |
| **R2の入力出典** | 選択したRuleのRaw byte・Source位置・Language版・型付きMeaningとGenerator版を、`GeneratePositive`の出力byteおよび製品BuildPlanのInput Closureへ接続する | RuleだけA→B→A、旧Source receiptで同じ生成Goを流用、別Generatorで同一Go byteを資格共有 |
| **生成Commandの現在性** | Operator実装の選択・実装識別値／版を、Scenarioの生成時と実行時に一致させる。既存のManifest/Lock/Command Pin機構を再利用する | WorldとPlugin Lockが同じまま実装A→Bに変わる、旧argvでBを実行して旧Expectedの合格にする |
| **R3の実Call** | 選択した公開Function Entry／Provider実装と、実際のCLI/Consumer Call・Read Scope・結果を同一Artifactまで追う | Build済みBを置いたのにEntryが旧Aを呼ぶ、`static-response-v1`の固定応答を業務判定とみなす |
| **Desktop継続** | Stage1が生成した**同一Artifact**をStage2 Windows WebView2で起動し、配信Bundle／Inspectorの実消費を確認する | 旧Bundle／別exeのUI成功をStage2セルフビルドの合格へ足す |

実装順は、既存の`Scenario`生成CLIにおけるOperator選択の失効負例、Source→BuildPlan束縛、正式Function Providerの実Callを、独立した検収単位として並行させる。新しいDSL構文、第二Generator、独自HostやRegistryは先に増やさない。Designerが読みやすいMarkdown/Ruleから実装へ至る道筋と、Ownerが意味を受理する道筋を同じとみなさず、証拠が成立するまで保留する。

<!-- tei-dogfood-operator-selection-generated-scenario-pin-20261115 -->
### 15.71 Operator実装選択が変わった後、古い生成Scenarioを実行しない

[実装選択による規則評価 #5007](https://github.com/hat47x/tei-platform/pull/5007)は、Manifestの`implementations:`で選択した組込みOperator実装をScenarioの規則評価へ渡し、実際に呼んだ実装を`validationImplementations`へ記録する。一方、現行の生成Scenario Commandが照合するScenario、World、Plugin Lock、Fixtureの指紋だけでは、**Operator実装の選択がAからBへ変わっても古いCommandが実行できる**。選択はCanonical Worldと別であり、組込み実装の選択はPlugin Lockの変更を必ずしも伴わない。

最小の修正は、`Scenario`の既存Plan／CLI Pin経路へ`operatorSelectionSha256`を追加し、**同じWorkspace.Loadの実装選択一覧を正規順序に並べたbyte**をSHA-256で束縛することである。生成したCommandには`-operator-selection-sha256`を含め、`scenario run`は既存のScenario／World／Plugin Lock／Fixtureとあわせ、評価処理に入る前に一致を確認する。`scenario check`は保存済みPlanと再生成Planの比較で古い選択を拒否する。片方のPinだけを付けた疑似的な「生成済み実行」は拒否する。従来の明示的な未Pinの探索実行は、区別できる`exploratory-unpinned`として残す。

| 独立Expected | 確認する内容 | 合格してはならない状態 |
| --- | --- | --- |
| 選択A→B | 同じScenario／World／Plugin Lock／Fixture、同じ入力値2で両実装が`satisfied`を返しても、旧Aの生成CommandはBを呼ぶ前に失効 | 出力結果が同じだから旧Commandを受理 |
| Pin完全性 | 正しく再生成したBのCommandのみBの呼出し証拠を返す。選択Pinを欠落・改変したCommandは拒否 | 新しいPinなしで`generated-pinned`と主張 |
| Plan再生成 | Aで保存したPlanはBのWorkspaceで`scenario check`に失敗し、Bで再生成したPlanは通る | World Revisionだけを根拠に旧Planを再利用 |
| 正規化 | Manifestの実装選択一覧の順番だけなら識別値の集合が同一であるため、同じPinを再生成する | リストの並び順を意味変更と誤認 |

これは**選択識別値の現在性だけ**を証明する。実装バイナリのbyte、Plugin Lockの厳密な実装受理、Providerの実Invocation、Host Grant／Effect／Receipt、Ownerの業務意味受理は別の資格である。Source A→B→Aで過去の受理票が自動復活しないことも、同じ選択指紋だけでは保証できず、Source RevisionとAttempt IDの管理を引き続き必要とする。追加のResolver、Registry、Evaluator、意味Storeは作らない。正式R2-PのSource→Generator→Build Intent同一試行と、R3の公開Function→Provider実Call、Windows Stage1→Stage2は優先順位を維持する。

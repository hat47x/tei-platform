# 運用手順書を知識資産として扱う：双方向整合性・仕様発掘・試験生成・生成AI運用支援

**位置づけ**：実装済みの一断面（2026-12-09）。`tei operations-manual` は読取り専用で、手順書を**知識資産として識別**し、Workspace が宣言する意味と**双方向に突き合わせ**、仕様の候補を提案し、既存の `tei-scenario-md` として試験案を生成し、生成 AI が依拠してよい**根拠**を返す。検査・候補・生成試験はすべて提案であり、Owner の意味受理、実行権限、Shared Acceptance ではない。

**対象Issue**：[#7965](https://github.com/hat47x/tei-platform/issues/7965)（初版の目的・実装・独立Expected・主張しないこと）

**関連**：[OKF 読取り](TEI_SHO_OKF_DOMAIN_LINT_DOCUMENT_UNIT_2026-11.md)（文書の形式適合とドメイン整合の分離）、[運用タイムラインと復旧診断](OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md)、[操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md)、[操作ダイアログ](OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md)、[CLI JSON 出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md)、[実装状況](../../docs/status.md)

## 1. 目的と結論

運用手順書・運用マニュアルは、設計文書にも DB にも現れない**運用の事実**（どの操作を、どの条件で、どの観察結果を期待して行うか）を持つ。TEI はこの事実を、意味の正本を複製せずに次の五つへ接続する。

| 問い | この実装が返すもの | 返さないもの |
| --- | --- | --- |
| 手順書はどの設計要素に対応するか | 各 step の `citation`（宣言された操作・規則・クエリと、宣言されていないこと） | 手順書から意味の受理、設計要素の自動生成 |
| 手順書と設計はどちらが欠けているか | 双方向の `checks`（`manual-to-design` と `design-to-manual`） | 欠落の欠陥判定、どちらを直すべきかの決定 |
| 手順書だけが述べている仕様は何か | `specificationCandidates`（条件・未設計アクション） | 要求への昇格、Issue の自動起票 |
| 手順書からどんな試験が作れるか | `generatedScenarios`（`tei-scenario-md`、解析済み） | 試験の実行、合否、受理 |
| 生成 AI は何を根拠に答えられるか | `context`（`declared` な citation、`notDerived`、`refusalPolicy`） | 実行指示、未知の事実の推測 |

**結論**：手順書を**第二の意味正本にしない**まま、運用知識を設計へ戻す入口ができた。戻す操作は読み取りと提案だけで、受理は既存の Owner・Acceptance 経路に残す。

## 2. 正本性の境界

| 対象 | 正本 | この実装が扱う内容 | 推論・昇格しない内容 |
| --- | --- | --- | --- |
| 操作・規則・クエリ | Workspace の Source と受理済み意味 | 手順の step が名指す ID の解決、宣言の有無 | 手順書の記述からの意味の生成 |
| 運用手順書 | 著者の Markdown 原文（`*.ops.md`） | 原文の digest、`manualRevision`、step の引用 | 手順書の内容の意味受理、原文の書き換え |
| 業務結果（outcome） | 操作契約 | `expect=outcome:<name>` と契約の照合 | 手順書の期待からの契約の改変 |
| 試験 | シナリオ試験の既存語彙 | `tei-scenario-md` への描画と解析 | 実行結果、合否、合否からの意味受理 |
| 生成 AI の回答 | この `context` と引用 | `declared` な事実だけを答えの根拠にする | 未宣言の事実、未知の補完、実行の許可 |

**変更方向**：手順書（人・SHO が書く）→ 読取りと提案 → 人が必要なら設計・規則・Issue へ戻す。逆方向（設計変更 → 手順書の更新）は、`design-to-manual` の `manual-gap` が**更新の候補点**を示すだけで、手順書を自動で書き換えない。

## 3. 手順書の形式

手順書は `*.ops.md` の Markdown 文書である。frontmatter は次のキーを読む（未知のキーは `unknownFrontmatterKeys` に載せ、拒否しない）。

| キー | 意味 | 必須 |
| --- | --- | --- |
| `manual` | 知識資産としての安定 ID（英小文字・数字・`-`・`_`） | 必須 |
| `title` | 表示名 | 任意 |
| `application` | 比較対象の Application ID | 任意（無い場合は比較不能として報告） |
| `status` | 手順書自身の状態（`current` など。TEI の受理状態ではない） | 任意 |
| `verified-by` / `verified-at` | 手順書自身の確認の記録（TEI Review ではない） | 任意 |

本文の `## ` 見出しが手順（procedure）を切り、`tei-ops-step` でタグ付けしたフェンスの中の Markdown 表が step を宣言する。

| 列 | 内容 |
| --- | --- |
| `step id`（必須） | 手順書内で一意。引用・生成試験の step ID の元になる |
| `action`（必須） | `<kind>:<target>`。`kind` は `operation`・`query`・`rule`・`manual`・`screen`・`ui`・`job` |
| `expect` | `ok`、`outcome:<name>`、`-`（期待なし） |
| `note` | 手順が依拠する条件・観察（仕様発掘の材料）。`-` は記載なしとして扱う |

**散文の参照**：`tei-ops-step` 表の外の散文は、**文として解釈しない**。ただし、インラインコードで書かれた**canonical形のID**（小文字のドット区切り、`operation:`/`query:`/`rule:` の接頭辞は任意）だけを `proseReferences` として拾い、Workspace の宣言と照合する。ファイル名・拡張子・ハイフン・スラッシュ・コロンを含む綴りは参照として扱わない。解決できない参照は `unresolved-prose-reference` として報告する。散文の言明（条件・手順の意図）は解釈しないので、これは「その綴りが文書にある」という事実の記録であって、手順がその対象を**操作している**ことの証拠ではない（`manual-gap` を埋めない）。
**閉じた失敗**：未知の列、解釈できない action、重複 step ID は、その表の行を取り込まずに `diagnostics` としてファイル・行番号付きで報告する。「読めなかった行を読んだことにする」ことをしない。次の構造も拒否し、理由を残す：閉じないフェンス（`fence-unclosed`）より後の構造は読まない、最初の `##` より前の表（`step-table-outside-procedure`）は procedure に帰属させない、同じ manual ID の 2 冊目（`manual-id-duplicate`）は別資産として読まない。step ID の一意性は**手順書内**（表をまたぐ）で判定する。セル内の `|` は `\\|` と書く。`tei-ops-step` 以外のフェンスとフェンス外の散文は解釈しない（散文からの仕様抽出はこの断面では行わない）。

## 4. 双方向の整合性検証

`tei operations-manual -root <手順書dir> -workspace <Workspace>` は二つの方向を別々の `checks` として返す。方向を混ぜないのは、片方の答えを他方の根拠に使わないためである。

| 方向 | コード | 意味 |
| --- | --- | --- |
| `manual-to-design` | `unresolved-operation` | step が名指す操作を、Application の導出操作面が持たない |
| `manual-to-design` | `unresolved-query` | step が名指すクエリを、どの World Source も宣言しない |
| `manual-to-design` | `unresolved-rule` | step が名指す規則（validation）を宣言する Source が無い |
| `manual-to-design` | `expectation-not-declared` | `expect=outcome:<name>` を契約が宣言しない（手順書と契約の食い違い） |
| `manual-to-design` | `unresolved-prose-reference` | 散文のインラインコードが canonical形のIDを名指すが、どの World Source も宣言しない |
| `manual-to-design` | `unknown-application` | 手順書が名指す Application を Workspace が宣言しない |
| `manual-to-design` | `manual-without-application` | Application を宣言しないため比較できない |
| `design-to-manual` | `manual-gap` | 導出操作をどの手順も扱わない（**更新の候補点**であり欠陥判定ではない） |

`manual-gap` は操作面の全導出操作を対象にする。手順書が扱わない操作（例：明細行だけを画面で扱わない運用）は正当に存在しうるため、これは「手順書を更新する候補」であって「手順書の欠陥」ではない。操作を「扱っている」と数えるのは `action=operation` の step がその操作 ID を名指す場合だけで、同じ業務を `query` や `manual` の step で行っていても `manual-gap` は残る（操作面の操作と step の action は別の語彙であるため）。`design-to-manual` は、その手順書群が対象と宣言した Application についてだけ報告する（手順書の無い Application の未操作は、この手順書群の gap ではない）。`checks` の件数・対象は独立した Expected で固定する（§8）。
### 4.1 規程ガバナンスとの接続（2026-12-09 追加）

手順書の承認・期限付き例外・統制は、TEI の Application 操作ではなく**規程ガバナンスの記録**である。このため任意の `-governance-workspace`（例: `examples/regulation-governance`）を追加で読み取り専用に読み、次の二つを同じ比較に載せる。

- **宣言**: 規程・条項・方針・統制・適用範囲・例外・承認の意味モデルと、判定を述べる決定表（`governance.regulation_applies`・`governance.exception_coverage`・`governance.change_reverify`）、記録の形を縛る規則（`governance.exception.*`）。決定表は operator ID で宣言されるので、手順書の `decision:<operator-id>` がそのまま解決先になる。
- **語彙の追加**: `decision:` は TEI の宣言済み対象（決定表）。`approval:`・`exception:`・`control:` は、規程ガバナンスが**記録**として述べるが実行可能な subject としては公開していない運用 kind として扱う。

| 方向 | コード | 意味 |
| --- | --- | --- |
| `manual-to-design` | `unresolved-decision` | step が名指す決定表をどの読みも宣言しない。`-governance-workspace` 未指定なら「読んでいない」と明示する |
| `manual-to-design` | `unresolved-rule`（既存） | 規則は比較対象 Workspace と規程 Workspace の両方から解決する。citation の `declaredIn` がどちらかを示す |
| `design-to-manual` | `governance-decision-gap` | 規程 Workspace が宣言した決定表を、どの手順も `decision:<id>` で名指さない（手順を足す候補点。欠陥判定ではない） |
| （提案） | `undeclared-control-step` | `approval`・`exception`・`control` の step。統制の根拠を宣言するか、TEI の外の運用として記録するかを決める |

**規則の gap は列挙しない**：規程の規則は決定表が読む事実を形作るもので、すべてに個別の手順を要求すると「記録の形を確かめる手順」が手順書の一覧を埋めてしまう。判定（決定表）だけを gap の単位にする。

**この接続が言わないこと**：承認・例外・統制の実権限・署名・Grant・失効の現在性は観測しない（#8018 の境界）。`approval`・`exception`・`control` の step を「承認済み」と読まない。決定表の評価もこの初版では実行しない。`governance-decision-gap` は手順書または宣言を更新する候補点であり、どちらが正しいかを決めない。

**比較の対象範囲**は §4.2 末尾の通り（決定表参照は workspace-wide。手順書ゼロ件では棚卸しを実行せず `governance-inventory-not-run` を出す）。

独立Expectedは `internal/opsmanual/check_governance_test.go` が固定する（規程 Workspace の決定表3件と規則の読取り、fixture 手順書9 step での checks 4件・候補3件、`-governance-workspace` 未指定時の `unresolved-decision` 3件、`context.notDerived` の `governance-not-read` と `consistency.notEvaluated` の `governance-workspace-not-read` の区別、citation の `declaredIn` と `SourceFile`）、`check_report_test.go`（`testdata/template-fill` の print-template 3件、checks 5件、`reports` の3手順被覆、`mediaTemplate`、template を宣言しない Workspace での `report-media-not-declared`）、`check_recovery_test.go`（effect 操作4件、checks 4件と manual-gap、`failureProcedures` の被覆・`recordKinds`、`timeline-not-read`、effect 操作が無い Workspace での `no-effect-operation`）。対象Issueは [#8125](https://github.com/hat47x/tei-platform/issues/8125)、関連は規程ガバナンスの [#8017](https://github.com/hat47x/tei-platform/issues/8017)–[#8020](https://github.com/hat47x/tei-platform/issues/8020)。
### 4.2 帳票・媒体との接続（2026-12-09 追加）

帳票の発行・再発行・訂正は、Workspace が宣言する**帳票パターンと print-template** に対して行う運用である。手順書の三つの action kind を追加し、二つの方向を分けて報告する。

| action kind | 参照先 | 方向 |
| --- | --- | --- |
| `report-issue:<pattern-id>` | print-template を宣言する pattern | 発行手順 |
| `report-reissue:<pattern-id>` | 同上（任意の被覆） | 再発行手順 |
| `report-correct:<pattern-id>` | 同上（任意の被覆） | 訂正手順 |

| 方向 | コード | 意味 |
| --- | --- | --- |
| `manual-to-design` | `unresolved-report` | step が名指す pattern をどの application も宣言しない |
| `manual-to-design` | `report-without-template` | pattern は宣言済みだが print-template が無い（**手順はあるが媒体が無い**） |
| `design-to-manual` | `report-issue-procedure-gap` | print-template を持つ pattern を発行する手順が無い（**媒体はあるが発行手順が無い**） |

- `consistency.reports` に、pattern・application・template・`issueCovered`・`reissueCovered`・`correctCovered` を出す。被覆は手順書の事実であって、発行の実行結果ではない。
- **gap の単位は発行だけ**にする。再発行・訂正の欠落は任意の運用被覆として `reports` に記録し、欠陥とも必須手順ともしない。
- 比較対象 Workspace が print-template を一つも宣言しない場合は `notEvaluated` に `report-media-not-declared` を出し、媒体 gap を捏造しない。
- 発行（`%TEI-REPORT-ISSUANCE/1` の envelope、実 XLSX/PDF の生成）はこのコマンドでは実行しない。`citation` は pattern・print-template・宣言元を示すが、「発行済み」を意味しない。
- **比較の対象範囲（2026-12-10 追加）**：pattern 参照は比較 Workspace の**全 application** から解決する（`rule`・`decision` と同じ workspace-wide 契約。規程や媒体は一つの application の面に留まらない）。一方 `operation` 参照は手順書の `application` 内で解決する。application を宣言しない・未知の手順書の step は解決されず、帳票の被覆も立てない（検査・被覆・citation は同じ契約）。各帳票stepに `report-comparison-unestablished`、検査とcitationに既存の `semantic.Coverage` による `comparisonCoverage:unestablished` を返す。citationは `declared:false` とし、媒体が存在しないとの判断ではなく比較対象外を示す。比較可能なstepの既存の否定結果とは区別する。手順書がゼロ件のときは棚卸し（どの手順がどの決定表/媒体を名指すか）を実行せず、`notEvaluated` に `governance-inventory-not-run`・`report-inventory-not-run` を出す。

独立Expectedは `internal/opsmanual/check_report_test.go` が固定する（`testdata/template-fill` の4 pattern のうち template を宣言する3件・fixture 7 step での checks 5件（媒体なし1・未宣言1・発行手順gap1・operation gap2）・candidate 0件・`reports` の被覆・citation の `mediaTemplate`、template を宣言しない Workspace での `report-media-not-declared`）、`check_recovery_test.go`（effect 操作4件、checks 4件と manual-gap、`failureProcedures` の被覆・`recordKinds`、`timeline-not-read`、effect 操作が無い Workspace での `no-effect-operation`）。対象Issueは [#8153](https://github.com/hat47x/tei-platform/issues/8153)、関連は帳票・媒体の [#3815](https://github.com/hat47x/tei-platform/issues/3815)・[#7156](https://github.com/hat47x/tei-platform/issues/7156)。
### 4.3 復旧・失敗時と operations-timeline の接続（2026-12-09 追加）

手順書の失敗時・復旧ステップを、`operations-timeline` が読む**記録種別**（`opstimeline.Sources`: run-log・effect-journal・access-journal・issue-log・operation-log）と対応付ける。

| action kind | 参照先 | 意味 |
| --- | --- | --- |
| `fail:<operation-id>` | 導出操作 | その操作の失敗時の記載。失敗したという主張ではない |
| `recover:<record-kind>:<operation-id>` | 導出操作＋記録種別 | どの記録種別を読んで復旧を決めるか |

| 方向 | コード | 意味 |
| --- | --- | --- |
| `manual-to-design` | `unknown-record-kind` | 記録種別が `opstimeline.Sources` に無い（別名を作らない） |
| `manual-to-design` | `unresolved-operation`（既存） | `fail`/`recover` が名指す操作が導出操作面に無い |
| `manual-to-design` | `recovery-without-failure` | 復旧 step はあるが、その操作の `fail:` step が無い（片側だけ） |
| `design-to-manual` | `failure-procedure-gap` | effect を持つ操作に、失敗時・復旧のどちらの step も無い（手順を足す候補点） |

- `consistency.failureProcedures` に、operation・application・effects・`failureCovered`・`recoveryCovered`・`recordKinds` を出す。被覆は手順書の事実であり、失敗・復旧の実行結果ではない。
- **gap の単位は effect を持つ操作**にする（`Operation.Effects` が非空）。effect の無い操作の失敗手順を要求しない。
- 記録種別の語彙は `opstimeline.Sources` 一つにする。新しい別名・言い換えをここで作らない。
- 生成AIの根拠では、`citation` が operation・effects・`recordKinds` を示し、`notDerived` に `timeline-not-read`（journal を読んでいないので観測された事実は無い。根拠は手順の期待だけ）を加える。**期待と観測を同じ欄に混ぜない。**
- journal の読み取り・復旧の実行・結果不明からの照会/再送（#5818 の判断）はこのコマンドでは行わない。

独立Expectedは `internal/opsmanual/check_recovery_test.go` が固定する（reference Workspace の effect 操作4件、fixture 9 step、checks 4件（`unknown-record-kind`・`unresolved-operation`・`recovery-without-failure`・`failure-procedure-gap`）と manual-gap、`failureProcedures` の被覆と `recordKinds`、`timeline-not-read`、effect 操作が無い Workspace での `no-effect-operation`）。対象Issueは [#8157](https://github.com/hat47x/tei-platform/issues/8157)、関連は結果不明・復旧・障害調査の [#5818](https://github.com/hat47x/tei-platform/issues/5818)・[#5876](https://github.com/hat47x/tei-platform/issues/5876)・[#6082](https://github.com/hat47x/tei-platform/issues/6082)。

### 4.4 生成試験の実行（実CLIのpinned plan、2026-12-10 追加）

生成した `tei-scenario-md` は、既存の CLI 経路で**実行する**。手順書から生成 → 翻訳 → 計画 → 実行の一巡を、統合試験（`cmd/tei/operations_manual_execution_test.go`）が実バイナリで回す。

1. `tei operations-manual` の `generatedScenarios[].markdown` を書く。
2. `tei scenario translate -scenario-md ... -workspace ...` で Scenario JSON にする。
3. `tei scenario generate -scenario ... -workspace ...` が `tei.cli-scenario-plan/v0`（`scenarioSha256`・`worldSha256` などの pin と、step ごとの実行 argv）を返す。
4. 計画の各 argv を実バイナリで実行する。結果は `executionMode:"generated-pinned"`・`evidence[].verified:true`・`evidenceNature:"canonical-pattern-resolution-only"` を持ち、`scope` に **`no Auth/Command/Web E2E`** と書かれている。
5. 手順書の `expect: ok` は **pattern 解決の範囲で**満たされる。実DB・Auth・Command・Web E2E の差は未観測として残す（`verified:true` を業務期待の成立と読まない）。

独立Expectedは、計画の step 集合が生成 step 集合と一致すること、pin が空でないこと、各実行の evidence が verified かつ canonical-pattern-resolution-only であること、scope が E2E の不在を明示することを固定する。**実DBの行に対する挙動は実行していない**（§4.5）。

生成物が既存 CLI に受理されることも実測した（§8）：描画した Markdown を `tei scenario translate` に渡すと Scenario 文書が生成され、`tei scenario verify` で 3 step すべてが `verified:true`（`executionMode: static-verification`）。これは静的検証であり、実行結果の受理ではない。

### 4.5 実DB経路での期待⇔挙動（2026-12-10 追加）

生成試験の実行（§4.4）は pinned 静的経路（pattern解決）まで。実DBの行に対する挙動は、既存の実PostgreSQL受入の流儀で別に観測する。

- `cmd/tei/operations_manual_real_db_test.go` は `TEI_VIEW_PG_DSN` と `TEI_VIEW_PG_CONFIRM_ISOLATED` でゲートする（未設定は skip。CI は DSN 名指しの skip を失敗させる）。
- 宣言由来の DDL（`desired-schema`）と Seed（`testdata/destination-order-change/`）を投入し、`tei view -application order_entry -pattern order_entry.recent_orders` を**実DB**で実行する。
- 期待は Seed と Query の `ORDER BY ordered_at DESC` から**手で決めた独立Expected**（3行・順序・status・total）。CLI 出力からコピーしない。
- 手順書を `opsmanual.Read` で読み、step ごとの期待を実DBの観測と対応づける。**観測された step は観測範囲を明示し、観測されなかった step は「not observed in this read-only browse path」として差を記録**し、沈黙を満たされた期待と読まない。受注運用手順書は 11 step であり、CI実行では 4 step が観測される（`list-orders`：一覧読取り、`browse-orders`：名指したqueryのpattern読取り、`read-order`：受注1件のheader-detail読取り（`order_entry.order_lines`。record pattern は query を宣言しないため行読取経路はなく、受注自身の record 項目は未観測と記録）、`check-quantity`：名指した規則 `sales.order_line.quantity_positive` が実行で答えた（line 2 が not-satisfied、Seed が意図的に quantity 0 と line_number 重複を置いているため per-relation の一意性も not-satisfied。観測であって欠陥判定ではない））、他の 7 step が未観測。
- 観測するのは**一覧（browse）の読取り経路だけ**。作成・更新・Effect・通知・外部作用は実行しない。

独立Expectedは `cmd/tei/operations_manual_real_db_test.go` が固定する（行の値・順序・perRow、入力の `list-orders` step の期待成立、他の step すべての未観測記録）。CIは `.github/workflows/tei-operations-manual-postgres-ci.yml` が使い捨てPostgreSQLで実行し、DSN未達のskipを失敗させる。対象Issueは [#8227](https://github.com/hat47x/tei-platform/issues/8227)。

## 5. 仕様発掘（提案）

`specificationCandidates` は、手順書が述べていて設計が宣言していない事柄を**提案**にする。受理でも要求でもない。

| 種別 | 条件 | 提案の内容 |
| --- | --- | --- |
| `undeclared-condition` | 宣言済みの操作を扱う step に `note` がある | その条件を validation／effect rule として宣言するか、step に宣言済み規則を注記するかを決める |
| `undesigned-action` | step の action が `manual`・`screen`・`ui`・`job` | 宣言済み capability・画面・ジョブにすべきか、TEI の外の運用として記録するかを決める |
| `undeclared-control-step` | step の action が `approval`・`exception`・`control` | 規程ガバナンスが記録として述べる統制の根拠を宣言するか、TEI の外の運用として記録するかを決める（§4.1） |

未解決の操作を名指す step には条件候補を出さない。設計に対応する要素が無いため、条件を付ける先が無い（`unresolved-operation` が既に報告している）。候補 ID は種別ごとに `candidate-condition-<manual>-<step>`（`undeclared-condition`）と `candidate-action-<manual>-<step>`（`undesigned-action`）で安定し、根拠（manual・procedure・step・行）を必ず持つ。

### 5.1 手動点検の記録様式（独立レビューD13、2026-12-11 追加）

`specificationCandidates` と gap（`governance-decision-gap`・`report-issue-procedure-gap`・`failure-procedure-gap`・`recovery-without-failure`・`undeclared-control-step`）は、**候補**であり、自動的に欠陥や要求へ昇格しない。運用に取り込む初手は、人（またはOwner判断代行のレビュー）が候補を一つずつ点検し、次の様式で記録する。

| 項目 | 内容 |
| --- | --- |
| 候補ID / コード | `candidate-*` または check コードと subject（決定表・pattern・操作のID） |
| 根拠 | manual・procedure・step・行（`tei operations-manual` の出力が manual・procedure・step・行を明示する）と、Workspace 側の宣言（ファイル） |
| scope | どの適用範囲の話か（実運用の適用範囲なら手順書追補、廃止/誤宣言なら設計修正、内部/自動媒体は理由付き適用外） |
| 担当 | 手順書のOwner・設計のOwner・規程担当・SHO担当（D12 の分担に従う） |
| 分類 | **手順書修正** / **設計修正** / **理由付き非採用** / **保留**（理由を必ず書く） |
| 版 | 点検日・対象の `manualRevision` と Workspace fingerprint（点検対象を固定する） |

記録は Issue または点検文書に残し、`tei operations-manual` の再実行で再現できる。**自動修正・自動起票はしない**（§9）。

### 5.2 手順書の文・規則・期待値が食い違うとき（2026-12-30、実測・試験）

#6668 の判断（2026-12-12）は、文書と規則・試験を照合し、どちらも自動で上書きせず、食い違いを表示して人が直すと定めた。既存の入口でどこまで表示できるかを、「承認後に数量を変えても再承認は不要」と書いた手順書と、「数量は承認した数量と同じ」という規則の一例で確かめた。

| 食い違い | 今の表示 |
| --- | --- |
| 規則と期待値（例の行） | `tei validate` が例の行の場所を示し、`RULE_EXAMPLE_MISMATCH` で止まる。どちらが誤りかは決めない |
| 手順書の文と規則（`operation:` の step の `note`） | 条件の候補（`undeclared-condition`）が出る。食い違いとは言わない |
| 手順書の文と規則（`rule:` の step の `note`、散文） | **何も出ない**。`note` は、`declared:true` の規則と並んで `context` に載る |

**決めたこと（暫定）**：文の意味を推測する検査は足さない。人が手順書の文を例の行に書き直せば、既存の `tei validate` が食い違いを示す。手順は[利用者向けの説明](../../docs/operations-manual.md#手順書の文と規則の食い違いを確かめる)に書いた。

- 前提：文を例の行に書き直せること。値の決まらない文（「適宜確認する」など）は、この方法では確かめられない。
- 見直す条件：書き直しの漏れで、食い違ったまま運用された実例が出たとき。そのときは、`rule:` の step の `note` も候補として出すかを先に検討する。

段落の移動は `manualRevision` を変えるが、比較の結果は変えない。文書の中の命令文は、比較の結果も `authorityLimits` も変えない。

試験は `cmd/tei/operations_manual_contradiction_test.go` で、期待は上の業務文から手で書いた。確かめていないこと：保存単価と現行単価のどちらを正とするかの例、金額の上限、実DBの行、変更の保存を実際に止めること。

## 6. 試験生成（提案）

`generatedScenarios` は、手順の step を既存の**シナリオ試験の語彙**（`tei-scenario-md` の `resolve-pattern`）に写す。次の写像だけを行う（推測で補わない）。`expect` が `ok`・`-`・空の step だけを生成対象にし、`outcome:<name>` など他の期待は生成しない（契約の outcome を Pattern の観測に読み替えないため）。

| step の action | 条件 | 生成 |
| --- | --- | --- |
| `operation`（`kind=list`） | 対象 Data を読む `browse` Pattern があり、その Pattern が `query` を宣言している | `pattern=<Pattern ID>`、`expect=browse:<data>,query:<Pattern の query>` |
| `operation`（`kind=read`） | 対象 Data を読む `record` Pattern がある | `pattern=<Pattern ID>`、`expect=record:<data>` |
| `query` | そのクエリを束ねる `browse` Pattern があり、その Pattern が `data` を宣言している | `pattern=<Pattern ID>`、`expect=browse:<data>,query:<query>` |

生成物は `tei-scenario-md` のフェンス付き表として描画し、**既存のシナリオ読者（`internal/scenariotest`）で解析できたかを `parsed` に出す**。表の前に `# sourced from <manual>/<step> (procedure: <title>)` のコメント行を置き、生成試験がどの手順から来たかを描画物自身が持つ（シナリオ読者は `#` 行を無視するので受理は変わらない）。解析できない描画は生成器の不具合であり、`parsed:false` と `parseError` のまま同じ一覧に残して提案として使わない（自動で別の表に作り直さない）。生成しなかった step は `notGenerated` に理由（`operation-kind-not-pattern-capable`・`no-record-pattern`・`no-browse-pattern-for-query`・`unresolved-operation`・`expectation-is-not-a-pattern-observation`・`scenario-step-id-collision` など）を必ず出し、黙って落とさない。描画の step ID は `<manual>-<step>` で、両方に `-` を含められるため連結は単射でない。衝突した step は生成せず `scenario-step-id-collision` として報告する。読み取りの拒否（`diagnostics`）は `notGenerated` に混ぜず、`consistency.diagnostics` にそのまま出す。**このコマンド自身は実行していない**（`notEvaluated` に `tests-not-run`）。描画物の実行と静的検証の結果は §4.4 に記す。

## 7. 生成AIによる運用支援

`context` は生成 AI が運用の質問に答えるための**根拠**である。回答可能性を上げるのではなく、**答えの根拠と、答えない範囲**を明示する。

- 各 step は `citation` を持ち、`operation`・`query`・`rule`・`decision` は `declared` と、宣言内容（操作の kind・target・preconditions・outcomes、Pattern・Data、規則の有無、決定表の Source と `declaredIn`）を出す。散文の参照は `proseReferences` として `declared` と理由を出す（参照が宣言済みでも、その step を操作している証拠ではないと扱う）。`approval`・`exception`・`control` は「規程ガバナンスが記録として述べる対象で、実行可能な subject ではない」と明示する（`declared=false` と理由）。`manual`・`screen`・`ui`・`job` は「TEI が宣言する対象ではない」と明示する。`report-*` は pattern・print-template・宣言元を示し、「発行済み」を意味しない。
- `notDerived` は、この根拠が**持たない**事実を列挙する：操作の transport（route・verb・media type・security）は導出されない、実行時状態は観測しない、連絡先・当番は Workspace に無い、散文は解釈しない、outcome を宣言しない操作の一覧。規程 Workspace を読まなかったときは `governance-not-read`、読んだときは `governance-execution-not-observed`（承認・例外・統制の付与/署名/失効の現在性は観測しない）を加える。復旧・失敗時では `timeline-not-read`（journal を読んでいないので観測された事実は無い）を加え、手順の期待と観測を別の事実として示す。
- `refusalPolicy` は、`declared=false` や `notDerived` に当たる事実を**推測せず未知と答える**こと、操作を実行した・試験が通った・意味が受理されたと言わないこと、実行を指示しないことを、回答の規範として**渡す**（回答を強制・検証する機構は持たない）。手順書が 0 冊のときは `no-manual-read` を `notDerived` に加える。
- `authorityLimits` は、この根拠が read-only で、実行権限・受理・受入れではないことを固定する。

## 8. 実装と独立Expected

- 実装：`internal/opsmanual`（`manual.go` 読み取りと資産識別、`check.go` 双方向検査・候補・生成・規程ガバナンスの接続、`context.go` 根拠）、`cmd/tei/ops_manual.go`（`tei operations-manual`、任意の `-governance-workspace`）、`testdata/operations-manual/order-entry/order-entry.ops.md`・`testdata/operations-manual/governance-exception/governance-exception.ops.md`・`testdata/operations-manual/report-issuance/report-issuance.ops.md`・`testdata/operations-manual/recovery/recovery.ops.md`（試験用の手順書）。
- 独立Expected：`internal/opsmanual/manual_test.go`（読み取り・拒否の各局面。期待は形式の規則から手で書いた）、`internal/opsmanual/check_test.go`（参照 Workspace と試験用手順書の突き合わせ。検査の集合・方向・対象、候補、生成 step の Pattern と expect、`citation` の `declared` を**実装の出力からではなく**手順書と Workspace の宣言から決めた）、`cmd/tei/operations_manual_test.go`（CLI 封筒・`ok`・Workspace の同定・失敗時の `INVALID_ARGUMENT`）、`manual_boundary_test.go`（2つ目のフェンス・procedure前の表・未閉フェンス・表をまたぐstep ID重複・manual ID重複・`\\|`）と`check_direction_test.go`（未知Applicationのstepを未解決として報告しない・scenario step ID衝突）、`check_sho_test.go`（SHOの手順書を未モデリングの運用として読む）、`check_governance_test.go`（規程 Workspace の決定表/規則の読取り、fixture での checks 4件・候補3件、`-governance-workspace` 未指定時の `unresolved-decision` 3件、`context.notDerived` の `governance-not-read` と `consistency.notEvaluated` の `governance-workspace-not-read` の区別、citation の `declaredIn`・`SourceFile`）、`operations_manual_test.go`の`TestGeneratedScenarioIsAcceptedByTheScenarioCLI`（生成Markdownを実バイナリの`scenario translate`と`scenario verify`に通し、`static-verification`のevidenceがすべて`verified:true`であることを固定）。
- 実測（2026-12-09、この checkout）：`go test ./internal/opsmanual` = ok、`go test ./cmd/tei -run 'TestOperationsManualCommand'` = ok、`go test ./cmd/tei -run 'TestSharedFlagNamesFollowTheDispatchTable|TestAcceptedCommandsMatchDiscovery|TestCommandCatalogReadOnlyDiscovery|TestDiscoveryAdvertisesTheCommandsOwnSchemaVersion|TestContractDocumentCoversEveryAdvertisedCommand'` = ok、`go test ./cmd/tei -run 'TestDiscoverySchemaVersionsMatchActualResponses|TestAdvertisedOutputAgreesWithJSONContract|TestTextDefaultsDoNotEmitTheJSONEnvelope|TestEmptyStringArgumentsAreRejected|TestOmittedArgumentsKeepTheirDefault'` = ok。
- 実 CLI の実測（復旧・失敗時接続）：`tei operations-manual -root testdata/operations-manual/recovery -workspace reference/workspace` は `ok:true`、手順書1冊・step 9、checks 14（`failure-procedure-gap` 1・`recovery-without-failure` 1・`unknown-record-kind` 1・`unresolved-operation` 1・manual-gap 10）、`failureProcedures` 4件（3件は fail+recover 被覆、1件は未被覆）、`notDerived` に `timeline-not-read`。
- 実 CLI の実測（帳票・媒体接続）：`tei operations-manual -root testdata/operations-manual/report-issuance -workspace testdata/template-fill` は `ok:true`、手順書1冊・step 7、checks 5（`report-without-template` 1・`unresolved-report` 1・`report-issue-procedure-gap` 1・operation gap 2）、`reports` 3件（`order_entry.lines` は issue+reissue、`order_entry.record` は issue+correct、`order_entry.record_gap` は未被覆）、`report-media-not-declared` を出さない。template を宣言しない Workspace（`reference/workspace`）では同 manual が `report-media-not-declared` を出し、媒体 gap を出さない。
- 実 CLI の実測（規程ガバナンス接続）：`tei operations-manual -root testdata/operations-manual/governance-exception -workspace reference/workspace -governance-workspace examples/regulation-governance` は `ok:true`、手順書1冊・step 9、checks 4（`manual-without-application`・`unresolved-rule`・`unresolved-decision`・`governance-decision-gap`）、候補3（`undeclared-control-step` 2・`undesigned-action` 1）、規程の決定表3件を読み、封筒要約の `notEvaluated` に `governance-not-read` を出さない（`consistency.notEvaluated` の `governance-workspace-not-read` も出ない）。`-governance-workspace` なしでは `unresolved-decision` 3件、封筒要約と `context.notDerived` の `governance-not-read`、`consistency.notEvaluated` の `governance-workspace-not-read` を出し、決定表の gap は出さない。
- 実 CLI の実測（既存の初版）：`tei operations-manual -root testdata/operations-manual/order-entry -workspace reference/workspace` は `tei.cli.operations-manual/v0` の封筒で `ok:true`、手順書 1 冊・step 11、`checks` 8（`manual-to-design` 4・`design-to-manual` 4）、候補 5、生成シナリオ 1（3 step、`parsed:true`）、`notGenerated` 8 を返した。生成 Markdown を `tei scenario translate` に渡すと `tei.driver-scenario/v0` の Scenario 文書が返り、Pattern は参照 Workspace の実在 Pattern（`order_entry.recent_orders`・`order_entry.order_record`）を指した。その Scenario を `tei scenario verify` に渡すと 3 step すべてが `verified:true`（`evidenceNature: canonical-pattern-resolution-only`、`executionMode: static-verification`）で、静的検証（Pattern 解決のみ）は通る。実DB・Auth・Command・Web の E2E、手順書の期待の実挙動確認は未実施。

## 9. 未実装・限界

- **実行時状態は観測しない**：現在の受注件数・在庫・デプロイ状態はこの根拠に無い。手順の「今どうなっているか」を答えるには既存の `operations-timeline`・`deployment-status` 等と組み合わせる。
- **散文は文として解釈しない**：`tei-ops-step` 表の外の文章（背景説明・注意書き）から条件・意図は抽出しない。インラインコードの canonical形IDだけを `proseReferences` として拾い、未宣言参照を報告する。散文からの条件抽出は §10 の次の段階。
- **意味受理はしない**：候補・検査・生成試験のいずれも Acceptance ではない。設計への反映は既存の Source 編集・受理経路を通す。
- **SHO との writer 連携は未実装**：SHO が書く文書をこの形式で読むところまで。SHO の編集画面・保存単位・引用 Occurrence との対応は別段階。
- **SHO の既存手順書の読取り（2026-12-09 実装・試験）**：SHO リポジトリの `docs/sho-authoring-walkthrough-2026-12.md` は `test/runbook.test.cjs` が手順を実行して主張を検証している、実行可能な運用手順書である。同じ手順を `tei-ops-step` に写した `testdata/operations-manual/sho-walkthrough/sho-walkthrough.ops.md` を `internal/opsmanual/check_sho_test.go` が読むと、Application を宣言しない 1 冊として `manual-without-application` を 1 件、TEI がモデル化しない 8 step を `undesigned-action` の候補 8 件として返し、生成シナリオは 0 件、`notGenerated` 8 件（`manual-application-not-comparable`）になる。SHO の手順を TEI の意味として取り込まず、**運用の事実**として発掘する経路が、別製品の実手順書で動くことを固定した。
- **OKF との関係**：この形式は OKF v0.2 の Concept そのものではなく、運用支援のための閉じた列を持つドメイン形式である。OKF の形式適合（F0）・完全性の判定はこの実装では行わない（`tei okf-bundle` の担当）。
- **自動起票はしない**：候補は Issue へ自動で書かない。人が選ぶ。
- **このコマンド自身は試験を実行しない**：生成シナリオの解析・提案まで。実行は §4.4 の統合試験が実CLIのpinned planで行う（pattern解決のみ。実DB・Auth・Command・Web E2Eは未実行）。
- **帳票の発行は実行しない**：発行 envelope・実 XLSX/PDF の生成、再発行・訂正の実操作はこのコマンドでは行わない。
- **journal は読まない・復旧は実行しない**：run/effect/access/issue/operation log の読み取り、復旧・再送・照会（#5818 の判断）は行わない。`fail:` が無い操作を「失敗しない」と読まない。`reports` の被覆は手順書の事実であり、発行の実行結果ではない（#8153）。
- **規程ガバナンスは記録までを読む**：宣言（意味モデル・決定表・規則）は読むが、承認・例外・統制の実権限・署名・Grant・失効の現在性、決定表の実記録への適用はこのコマンドでは行わない（#8018 の境界）。`approval`・`exception`・`control` の step を「承認済み」と読まない。
- **複数 Application の照合**：手順書 1 冊は 1 Application を名指す。複数 Application にまたがる手順は、冊子を分けるか `manual-gap` として扱う。

## 10. 次の段階

1. 参照 Workspace の手順書を実運用の手順書へ置き換え、`manual-gap` の候補点から実際に手順書を更新する。
2. 生成シナリオを `tei scenario verify` で実行し、手順書の期待（`ok`／`outcome`）と実挙動の差を記録する。この断面では**実行していない**ことを先に固定してから行う。→ **2026-12-10: pinned CLI plan での実行を §4.4、実DB経路を §4.5 として実装済み。実DBの書込み・Effect方向は未実施。**
3. SHO の Writer と接続し、手順書の編集・レビュー・固定版を知識資産の identity として扱う。
4. `note` 以外の散文からの条件抽出を、意味受理を伴わない提案として設計する（OKF の `Project` と同様に `admission=candidate` を付ける）。
5. 規程ガバナンスの決定表を実記録（実DB）で実行し、手順書の期待（`control-required` など）と実挙動の差を記録する（#8017・#8125）。
6. 復旧・失敗時の step を `operations-timeline` の記録種別と対応付け、生成AI根拠で「観測された事実」と「手順の期待」を分ける（#5818・#5876・#6082）。→ **2026-12-09 実装済み（§4.3）**。次は実 journal を読んだ観測事実を根拠へ足す。
7. 帳票の発行 envelope と再発行・訂正を実CLIで実行し、手順の期待と実挙動の差を記録する（#8153）。
8. 実DB経路を一覧の読取りから作成・更新・Effectへ広げ、手順書の期待と実挙動の差を記録する（#8227）。

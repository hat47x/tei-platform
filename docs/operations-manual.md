# 運用手順書を知識資産として扱う（`tei operations-manual`）

運用手順書・運用マニュアルを、設計情報と突き合わせて使うための読み取り専用コマンドである。設計は[運用手順書を知識資産として扱う設計](../plan/design/OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md)を参照。

## 節の索引

- [何をするか](#何をするか)
- [手順書の書き方](#手順書の書き方)
- [受付](#受付)
- [生成AIに渡す例](#生成aiに渡す例)
- [生成シナリオを実行する（pinned CLI plan）](#生成シナリオを実行するpinned-cli-plan)
- [復旧・失敗時と operations-timeline を突き合わせる](#復旧失敗時と-operations-timeline-を突き合わせる)
- [比較の対象範囲](#比較の対象範囲)
- [帳票・媒体と突き合わせる（`report-issue` など）](#帳票媒体と突き合わせるreport-issue-など)
- [規程ガバナンスと突き合わせる（`-governance-workspace`）](#規程ガバナンスと突き合わせる-governance-workspace)
- [SHO の手順書も同じ形で読める](#sho-の手順書も同じ形で読める)
- [変更手順書も同じ形で読める](#変更手順書も同じ形で読める)
- [実DB経路で手順の期待を確かめる](#実db経路で手順の期待を確かめる)
- [結果の読み方](#結果の読み方)
- [手順書の文と規則の食い違いを確かめる](#手順書の文と規則の食い違いを確かめる)
- [生成 AI に渡すときの注意](#生成-ai-に渡すときの注意)
- [検査と限界](#検査と限界)
- [関連](#関連)
## 何をするか

```bash
tei operations-manual -root <手順書のディレクトリ> -workspace <Workspace>
```

一つの JSON 封筒で、四つを返す。

| 欄 | 内容 |
| --- | --- |
| `result.reading` | 手順書の読取り。`manualRevision`（読んだ手順書の集合の同一性）、各 manual の `artifactDigest`・`status`・procedure・step、拒否した行の `diagnostics` |
| `result.design` | 比較した Workspace の `worldFingerprint`・`sourceIndexFingerprint`・`modelRevision` と、宣言された Application の一覧 |
| `result.consistency` | 双方向の `checks`、仕様発掘の `specificationCandidates`、生成した `generatedScenarios` と `notGenerated` |
| `result.context` | 生成 AI が答えに使ってよい根拠。`declared` な citation、`notDerived`、`refusalPolicy` |

`ok:true`・終了コード 0 は「読めて比較できた」だけを言う。検査・候補・生成試験は**提案**であり、受理でも実行結果でもない。

## 手順書の書き方

`*.ops.md` の Markdown 文書を手順書のディレクトリに置く。

````markdown
---
manual: desk-operations
title: 窓口の手順
application: order_entry
status: current
verified-by: desk
verified-at: 2026-12-01
---

## 受付

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| receive | operation:order_entry.create.sales.order | ok | 締め前のみ |
| browse | query:order_entry.recent_orders | - | - |
```
````

- `manual` は必須。英小文字・数字・`-`・`_` だけを使う。
- `application` を書くと、その Application の導出操作面と比較する。書かないと比較できない（`manual-without-application`）。
- `## ` 見出しが手順（procedure）を切る。`tei-ops-step` フェンスの中の表が step。
- `action` は `<kind>:<target>`。`operation`・`query`・`rule` は Workspace の宣言と照合される。`manual`・`screen`・`ui`・`job` は TEI が宣言しない運用として扱われ、仕様発掘の候補になる。
- `expect` は `ok`・`outcome:<name>`・`-`。`outcome:<name>` は操作契約の outcome と照合される。
- 散文は文として解釈しない。ただし、インラインコードで書かれた canonical形のID（例 `` `order_entry.recent_orders` ``）は `proseReferences` として拾い、Workspace が宣言していなければ `unresolved-prose-reference` として報告する。ファイル名やフラグの綴りは参照として扱わない。
- 未知の列・解釈できない action・重複 step ID は、その行を取り込まずに `diagnostics` に残る。**行番号付きで**残るので、直す場所が分かる。
- step ID は手順書内（表をまたぐ）で一意にする。`manual` ID はディレクトリ内で一意にする（重複した2冊目は `manual-id-duplicate` で読まない）。
- 閉じないフェンス（`fence-unclosed`）より後は構造として読まない。最初の `##` より前の表は procedure に属さないので `step-table-outside-procedure` として拒否する。
- セルに `|` を書きたいときは `\|` と書く。
## 生成AIに渡す例

生成AIには `result.context` **だけ**を渡し、回答には `manual`・`step`・`citation.subject` を引用させる。

質問例: 「締め後の取消はどうすればよいか」

- 参照できる事実: 手順書 `order-entry-operations` の procedure「取消と帳票」の step `cancel-after-close` は `operation:order_entry.update.sales.order` を名指し、その citation は `declared:true`（kind `update`、target `sales.order`）。
- 未確認として答える事実: 同じ step の `expect: outcome:completed` は操作契約が outcome を宣言していないため、`expectation-not-declared` として「契約と食い違っている」と答える（手順書が正しいとも契約が正しいとも決めない）。
- 不明として答える事実: 実行時状態・デプロイ状態・連絡先・当番は `notDerived` にあるので「この根拠には無い」と答える。操作の実行を指示しない。
- 散文の参照: `sales.order.cancel` は `proseReferences` で `declared:false` なので、その操作が存在するかのように答えない。

回答の形は `refusalPolicy` に従う。**この根拠は実行権限も意味受理も与えない。**

**変更の手順書を渡す場合。** 初回と二回目の変更は[変更手順書の対](#変更手順書も同じ形で読める)として同じディレクトリにあり、次のコマンドで利用者と同じ入口の事実を渡せる。

```bash
tei operations-manual \
  -root testdata/operations-manual/destination-order-change \
  -workspace reference/workspace
```

- 手順書は2冊（`destination-order-change-first-change` 21 step、`destination-order-change-second-change` 16 step）。両方とも `application: order_entry` で比較する。
- `unresolved-rule` は、初回が足す規則 `sales.order_line.unit_price_positive` と、二回目が書き換える規則 `sales.order_line.unit_price_non_negative` に限られる。**これは手順書の誤記ではなく、変更の対象**である。回答では「まだ宣言されていない」と「宣言されていないので変更する」を区別する。
- 散文に書かれた規則名は `proseReferences` で `declared:false` なので、宣言済みとして答えない。
- `generatedScenarios` は0件で、`notGenerated` が全37 step について `action-kind-not-pattern-capable` を返す。**変更手順書は操作やQueryを名指さないため、シナリオを生成できたと答えない。**
- 実行の可否・実DBの状態は `notDerived` にあるので、根拠に無いものとして答える。
## 生成シナリオを実行する（pinned CLI plan）

生成した試験案は、既存のCLI経路で実行できる。

```bash
# 1. 生成シナリオのMarkdownを保存し、Scenarioへ翻訳する
tei scenario translate -scenario-md <生成Markdown> -scenario-id <id> -workspace <Workspace>
# 2. 実行計画（pin付きargv）を作る
tei scenario generate -scenario <Scenario JSON> -workspace <Workspace>
# 3. 計画の各argvを実行する（-scenario-sha256/-world-sha256などのpinを含む）
tei scenario run -scenario <Scenario JSON> -workspace <Workspace> -step <stepId> -scenario-sha256 <...> -world-sha256 <...> -plugin-lock-sha256 <...> -operator-selection-sha256 <...>
```

結果は `executionMode:"generated-pinned"`・`evidence[].verified:true`・`evidenceNature:"canonical-pattern-resolution-only"` で、`scope` に **`no Auth/Command/Web E2E`** と書かれる。

**読み方**：`verified:true` は「patternを解決できた」ことだけを言う。手順書の `expect` が実環境の業務挙動で成立したことではない。実DB・Auth・Command・Web E2E の差は未観測として残る（pinned静的経路）。
## 復旧・失敗時と operations-timeline を突き合わせる

失敗時の把握と復旧の手順を、`operations-timeline` が読む記録種別（run-log・effect-journal・access-journal・issue-log・operation-log）と対応付ける。

- `fail:<operation-id>`: その操作の失敗時の記載（失敗したという主張ではない）。
- `recover:<record-kind>:<operation-id>`: 復旧を決めるために読む記録種別。

| 結果 | 意味 |
| --- | --- |
| `unknown-record-kind` | 記録種別が `operations-timeline` の語彙に無い |
| `recovery-without-failure` | 復旧 step はあるが、その操作の失敗時の記載が無い（片側だけ） |
| `failure-procedure-gap` | effect を持つ操作に、失敗時・復旧のどちらの step も無い（候補点） |

`consistency.failureProcedures` に operation・effects・被覆・読む記録種別を出す。**gap の単位は effect を持つ操作**で、effect の無い操作の失敗手順を要求しない。生成AIの根拠では `citation` が effects・`recordKinds` を示し、`notDerived` の `timeline-not-read` で「観測された事実は無く、手順の期待だけ」と明示する。

journal の読み取り・復旧・再送・照会はこのコマンドでは行わない。`fail:` が無いことを「失敗しない」と読まない。
## 比較の対象範囲

比較は二つの読み（手順書・Workspace、任意の規程 Workspace）に対して行う。参照の解決範囲は種別ごとに異なる。

| 参照 | 解決範囲 |
| --- | --- |
| `operation` | 手順書の `application` の導出操作面 |
| `query`・`rule` | Workspace 全体（全 World Source） |
| `report-issue:` などの pattern | Workspace 全体（全 application の pattern） |
| `decision:` | 規程 Workspace 全体（operator ID） |

- application を宣言しない・Workspace が宣言しない手順書の step は、解決も帳票の被覆も行わない（`manual-without-application`・`unknown-application` を報告）。**検査・被覆・生成AI向け引用は同じ契約**に従う。帳票の各stepは `report-comparison-unestablished` と `comparisonCoverage:unestablished` を返し、対応する `citation` も同じ被覆状態と `declared:false` を返す。対象外を媒体の不存在と読まない。
- 手順書がゼロ件のときは、棚卸し（どの手順がどの決定表・媒体を名指すか）を実行せず、`notEvaluated` に `governance-inventory-not-run`・`report-inventory-not-run` を出す（`no-manual-read` も併せて出す）。
- 手順書 1 冊は 1 application を名指す。複数 application にまたがる運用は冊子を分ける。

## 帳票・媒体と突き合わせる（`report-issue` など）

帳票の発行・再発行・訂正の手順は、Workspace が宣言する pattern と print-template に対して行う。

- `report-issue:<pattern-id>`: 発行。print-template を宣言する pattern を名指す。
- `report-reissue:<pattern-id>`: 再発行（任意の被覆）。
- `report-correct:<pattern-id>`: 訂正（任意の被覆）。

| 結果 | 意味 |
| --- | --- |
| `unresolved-report` | 名指した pattern をどの application も宣言しない |
| `report-without-template` | pattern はあるが print-template が無い（**手順はあるが媒体が無い**） |
| `report-issue-procedure-gap` | print-template はあるが、発行する手順が無い（**媒体はあるが発行手順が無い**） |

`consistency.reports` に pattern・template・issue/reissue/correct の被覆を出す。**gap の単位は発行だけ**で、再発行・訂正の欠落は任意の被覆として記録し、欠陥としない。比較対象 Workspace が print-template を一つも宣言しない場合は `notEvaluated` に `report-media-not-declared` を出し、媒体 gap を捏造しない。発行 envelope・実 XLSX/PDF の生成はこのコマンドでは実行しない（「発行済み」とは読まない）。print-template から TEI が作る XLSX・PDF は版面の見本で、業務の帳票を発行する手段ではありません（[#7156](https://github.com/hat47x/tei-platform/issues/7156)）。現行の CLI には、媒体に発行時刻の行を付ける `-report-issued-at` が残っていますが、#7156 の方針で除く対象で、業務の発行の記録ではありません。手順の発行が何で行われるかは、この照合では確かめません。
## 規程ガバナンスと突き合わせる（`-governance-workspace`）

承認・期限付き例外・統制の手順は、TEIのApplication操作ではなく**規程ガバナンスの記録**である。任意の `-governance-workspace` を渡すと、規程の意味モデル・決定表・規則を二つ目の読みとして照合する。

```bash
tei operations-manual -root <手順書ディレクトリ> -workspace <Workspace> -governance-workspace <規程のWorkspace>
```

- `decision:<operator-id>`: 決定表を名指す。決定表は operator ID で宣言される（例: `governance.exception_coverage`）。
- `rule:<validation-id>`: 比較対象 Workspace と規程 Workspace の両方から解決する。`citation.declaredIn` がどちらで宣言されたかを示す。
- `approval:`・`exception:`・`control:`: 規程ガバナンスが**記録**として述べるが実行可能な subject ではない運用。`undeclared-control-step` の候補になり、「統制の根拠を宣言するか、TEI の外の運用として記録するか」を人に委ねる。

| 結果 | 意味 |
| --- | --- |
| `unresolved-decision` | 名指した決定表をどの読みも宣言しない。`-governance-workspace` 未指定なら「読んでいない」と明示する |
| `governance-decision-gap` | 規程 Workspace が宣言した決定表を、どの手順も名指さない（手順を足す候補点。欠陥判定ではない） |

`-governance-workspace` を渡さない場合、**同じ「読んでいない」が2つのフィールドに別のコードで入る**（契約試験 `TestGovernanceNotReadCodesDistinguishTheirFields`）：`consistency.notEvaluated` には `governance-workspace-not-read`（比較が規程参照を解決できなかった）、`context.notDerived` と封筒の要約 `notEvaluated` には `governance-not-read`（根拠が規程の事実を持たない）。決定表の gap は報告しない。「読んでいない」と「宣言が無い」を混ぜない。

規程の宣言を読んだ場合は `context.governance` にも既存の規程Workspaceの三指紋を保持する。`consistency` と `context` の `governanceVersionCoverage` は手順書の `manualRevision` と規程Workspaceの三指紋の識別がそろった範囲だけを示す。片方の版が欠ければ `unestablished` とし、対象となる規程のstepは比較結果・citationの `comparisonCoverage:unestablished` を返し、citationを宣言済みにしない。規程Workspace未指定の決定表の理由コードは従来のまま。`complete` は版の識別に限り、実際の規程の版・条項・Bindingの取得や実行を意味しない。規程記録を読んでいないことを `governance-clause-records-not-read` で明示する。散文のインライン参照も、規程Workspaceだけで解決できる場合は同じ版の条件に従い、未確立時は `comparisonCoverage:unestablished` とする。主Workspaceで解決できる参照にはこの条件を課さず、散文を手順の被覆には数えない。

**この接続が言わないこと**：承認・例外・統制の実権限・署名・Grant・失効の現在性は観測しない。`approval` などの step を「承認済み」と読まない。決定表の評価もこのコマンドでは実行しない。
## SHO の手順書も同じ形で読める

SHO の `docs/sho-authoring-walkthrough-2026-12.md` は、SHO リポジトリの `test/runbook.test.cjs` が手順を順に実行して主張を検証している実行可能な手順書である。同じ手順を `tei-ops-step` に写した例が `testdata/operations-manual/sho-walkthrough/sho-walkthrough.ops.md` で、`internal/opsmanual/check_sho_test.go` が次を固定している。

- Application を宣言しない 1 冊として `manual-without-application` を 1 件返す（SHO の CLI・画面は TEI の Application ではない）。
- TEI がモデル化しない 8 step を `undesigned-action` の候補 8 件として返す（SHO の操作を TEI の意味として取り込まず、運用の事実として発掘する）。
- 生成シナリオは 0 件、`notGenerated` は 8 件（`manual-application-not-comparable`）。

SHO Writer との保存・レビュー単位の連携は未実装（[sho-composer#61](https://github.com/hat47x/sho-composer/issues/61)）。

## 変更手順書も同じ形で読める

[初回の変更](first-change.md)（規則の追加）と[二回目の変更](second-change.md)（既存規則の書換え）を、`tei-ops-step` に写した例が `testdata/operations-manual/destination-order-change/` の `first-change.ops.md` と `second-change.ops.md` である。二つは一つの資産の対であり、`internal/opsmanual/change_manual_test.go` が次を固定している。

- 初回の手順書は 21 step で読まれ、診断は無い。表と初期データの用意、写しの作成、編集前の読取り、三つのSourceの編集、検証と読み直し、生成Webの6 step、参照フォームの2 step、CLIの移行適用を含む。生成Webの6 stepは出典つきの `undesigned-action` の候補であり、解決済みのTEI操作や実行済みの手順ではない。
- 二回目の手順書は 16 step で読まれ、診断は無い。生成Webの生成・照合・起動・3受注の画面確認を本線の6 stepに置き、参照フォームの2 stepは補足とする。
- **初回の手順書の procedure の並びは、写した公開手順の番号付きの段と順に一致する。**公開手順の段が増減・改名されれば試験が落ちる（初回は7段）。二回目の手順書の procedure は、二回目の公開手順の段をその読取りに合わせて分けたもので、16 step の並びを試験が明示的に固定している。

三つの状態で、二つの手順書が名指す規則の解決が入れ替わる。

| 状態 | 初回の手順書が未解決にする規則 | 二回目の手順書が未解決にする規則 |
| --- | --- | --- |
| `reference/workspace` の写し（変更なし） | `unit_price_positive` | `unit_price_positive`・`unit_price_non_negative` |
| 初回の変更を終えた | なし | `unit_price_non_negative` |
| 二回目の変更も終えた | `unit_price_positive` | `unit_price_positive` |

**`reference/workspace` そのものと照合すると、両方の規則が `unresolved-rule` になる。** 初回の規則は初回の変更の後だけに存在し、二回目の規則は二回目の変更の後だけに存在するためである。したがってこの例は、**手順書が扱う状態をそれぞれ作って**比較する。片方の状態だけで「手順書が名指す規則が解決した」と読まない。

`unresolved-rule` は、ここでは**追加・書換えの対象**を指す更新の候補点である。手順書の誤記でも、設計の漏れでもない。この区別は[結果の読み方](#結果の読み方)のとおりで、手順書を意味の第二正本にしない。

## 実DB経路で手順の期待を確かめる

一覧（browse）の読取りは、実PostgreSQLに対して観測できる（読み取り専用）。

- `TEI_VIEW_PG_DSN` と `TEI_VIEW_PG_CONFIRM_ISOLATED` を設定した使い捨てDBで、`cmd/tei/operations_manual_real_db_test.go` を実行する。DSN未設定はskipで、CIはDSN名指しのskipを失敗させる。
- テストは宣言由来のDDLとSeedから独立Expected（行の値・順序）を手で決め、製品CLIの実DB読取りと比較する。
- 手順書の期待を実DBの観測と対応づける。受注運用手順書（11 step）では `list-orders`（一覧読取り）・`browse-orders`（名指したqueryのpattern読取り）・`read-order`（受注1件のheader-detail読取り。record pattern は行読取経路が無い）・`check-quantity`（名指した規則が実行で答えた）の 4 step が観測され、**他の 7 step は「not observed in this read-only browse path」として差を記録**し、満たされた期待と読まない。規則の答え（例：quantity_positive の not-satisfied）は観測であって欠陥判定ではない。
- 観測範囲は一覧の読取りのみ。作成・更新・Effect・通知・外部作用は未実行。
## 結果の読み方

- `design-to-manual` の `manual-gap` は「その操作をどの手順も扱っていない」という**更新の候補点**である。手順書の欠陥判定ではない。
- `manual-to-design` の `unresolved-*` は、手順書が名指した対象が Workspace に無いことを言う。手順書の誤記か、設計の漏れかを人が決める。
- `expectation-not-declared` は、手順書の期待と操作契約の食い違いを言う。どちらが正しいかは決めない。
- `specificationCandidates` は提案である。条件（`undeclared-condition`）や未設計アクション（`undesigned-action`）を、要求へ昇格させるかは人が決める。
- `generatedScenarios[].markdown` は `tei-scenario-md` として描画された試験案である。表の前の `# sourced from <manual>/<step> (procedure: <title>)` は生成元の手順を示すコメントで、シナリオ読者は無視する。生成対象は `expect` が `ok`・`-`・空の step だけで、`outcome:<name>` などは生成しない。`parsed` は「既存のシナリオ読者が解析できた」ことだけを言い、実行はしていない。`parsed:false` は提案として使わない。実行するなら `tei scenario verify` など既存の経路を使う。
- 生成しなかった step は `notGenerated` に理由付きで残る。読み取りの拒否は `consistency.diagnostics` に別に残る。
- `context` は生成 AI への入力である。`declared:false` の citation と `notDerived` に当たる事実は、**推測せず未知と答える**。この根拠は実行権限も受理も与えない。

## 手順書の文と規則の食い違いを確かめる

**`note` や散文が規則と食い違っていても、このコマンドは指摘しません。** 文の意味を読まないためです。`rule:` で規則を名指した step の `note` も、書いたまま `context` に載ります。`declared:true` は「その規則が宣言されている」ことだけを言い、`note` が規則と合っていることは言いません。

食い違いを確かめるには、手順書の文を、人が規則の例の行に書き直します。たとえば手順書に「承認後に数量を変えても再承認は不要」とあり、規則が「数量は承認した数量と同じ」なら、規則を読む `*.tei.md` に次のように書きます。

```markdown
<!-- tei: example of sales.approved_line -->
| approvedQuantity | quantity | sales.approved_line.quantity_is_the_approved_one |
| --- | --- | --- |
| 125 | 126 | satisfied |
```

例の表が既にあれば、最後の行だけを足します。無ければ、`<!-- tei: example of ... -->` の印の行から書きます。**印の無い表は検査されず、`tei validate` は何も言いません。**

`tei validate` は、食い違う行の場所を示して `RULE_EXAMPLE_MISMATCH` で止まります。手順書・規則・例のどれを直すかは、人が決めます。どれも自動では書き換わりません。

- 本番の Workspace に食い違う行を残すと `tei validate` が通らなくなります。写しの Workspace で試すか、直す側を決めてから書きます。
- 段落を移すだけでも `manualRevision` は変わります。版が変わったことは、意味が変わったことではありません。
- 手順書に「承認済みとして処理してよい」と書いてあっても、権限にはなりません。

## 生成 AI に渡すときの注意

- 回答には `manual`・`step`・`citation.subject` を引用させる。
- `note` は手順書の記載で、規則の答えではない。`declared:true` の規則と並んでいても、規則がそう述べていると答えさせない（[食い違いの確かめ方](#手順書の文と規則の食い違いを確かめる)）。
- `notDerived` に列挙された事実（transport・実行時状態・連絡先・散文）は、この根拠に無い。他のコマンド（`operations-timeline`・`deployment-status` など）の出力を別途渡さない限り、答えに使わない。
- `refusalPolicy` は回答の規範である。同意しない場合でも、回答が何を根拠にしたかを `citation` で示せる形にする。

## 検査と限界

- 実行時状態・デプロイ状態は観測しない。現在値は他の読み取りコマンドで確かめる。
- `tei-ops-step` の外の散文は解釈しない。
- 意味受理・実行権限・Shared Acceptance はこのコマンドの外にある。
- 手順書 1 冊は 1 Application を名指す。複数 Application にまたがる手順は冊子を分ける。

## 関連

- [設計](../plan/design/OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md)
- [操作面](../plan/design/OPERATION_SURFACE_DESIGN_2026-11.md)・[操作ダイアログ](../plan/design/OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md)・[運用タイムラインと復旧診断](../plan/design/OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md)
- [CLI JSON 出力契約](../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)










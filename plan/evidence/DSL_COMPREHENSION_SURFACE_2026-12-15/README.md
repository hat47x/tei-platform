# DSL説明面（Comprehension Surface）の受入 — 2026-12-15

対象: branch `feat/dsl-comprehension-20261215`（base: `feat/p0-4-dsl-surface` tip `5f8d84644e`）の
`reference/tei-dsl-surface` への追加。worktree `tei-wt-dslcog`。

## 何を確かめたか

評価基準は「**初見の専門家が生成AIの作成した記述を理解し、誤りを発見し、修正を指示できる**」。
説明面はこの基準への答えとして、文法を足さずに既存機構（reader forms・Role・Rule・
Implementations・型のvalues/underlying・マクロtrace・診断）を1つの説明構造へ集めた。

| 面 | 状態 | 根拠 |
| --- | --- | --- |
| Reader forms（著者の書いた通り・macro展開前・行/列付き） | PASS | `TestExplainSourceNamesTheReaderForms`。`macro:1`・`defline:1`（呼び出し）・`data:1`（Ticket のみ。生成 data は著者の見た form ではない）を独立 Expected で照合 |
| Rules（subject・operator・implementation・scope・入力、canonical ID付き） | PASS | `TestExplainSourceShowsRuleMeaning`。`demo.ticket.qty_at_most` = `demo.at_most`/`tei.number.at-most`、入力 `value=demo.ticket.qty limit=demo.ticket.cap`、`demo.line.qty_at_most` の scope `demo.ticket.lines` を手書き Expected で照合 |
| Macro provenance（どの呼び出しがどの宣言をどの回に生成したか） | PASS | `TestExplainSourceRecordsMacroProvenance`・`TestExplainWorkspaceWithoutFormsIsStillUseful`。`defline` が回0で `data` を生成、生成 form は呼び出し span を継承。`Workspace.AuthoredForms`（macro展開前）を `Lower` が新たに保持し、`ExplainWorkspace` はそこから trace を再計算する |
| Types（values・underlying chain・cycle） | PASS | `TestExplainSourceShowsTypeChainsAndValues`。`demo.grade` values A,B、chain `std.text` |
| 拒否された Source も説明する | PASS | `TestExplainSourceKeepsDiagnosticsForARefusedSource`・`TestShellExplainARefusedFileKeepsTheDiagnostics`・`TestDslCommandExplainsARefusedSource`。診断は行・列付き（`| 4 | 24 | E_ATTRIBUTE_MODIFIER |`）で exit 1 |
| Markdown パケットの決定性と完全性 | PASS | `TestExplainMarkdownIsDeterministicAndComplete`。同一 Source から byte 一致。節構成・確認用の問い雛形を含む |
| Shell 入口 `:explain [file]` | PASS | `TestShellExplainShowsTheReviewPacket`・`TestShellExplainARefusedFileKeepsTheDiagnostics`・`TestShellHelpListsEveryCommand`（help行との一致） |
| 製品 CLI 入口 `tei dsl -explain [-json]` | PASS | `TestDslCommandExplainsASource`・`TestDslCommandExplainsARefusedSource`・`TestDslCommandExplainJSONWritesThePacket`。著者の見た form（`defline` 12行目）と展開 trace（12行目→data）が**別々の欄**で対応することを実バイナリで確認 |
| 診断コードの被覆 | PASS | `TestDiagnosticCatalogueIsClassified`。説明面の防御分岐 `E_READ`/`E_LOWER` は `diagnosticNotYetExercised` に理由付きで掲載（Read/Lower は常に *Diagnostics を返すため実入力からは到達しない） |
| AEL | PASS | `go run ./cmd/tei ael check -root . -format text` — findings=0, status clean |

## 意味の決定（Owner判断の前置き）

- 説明面は**新文法を追加しない**。表・Graph・数式・関数チェーンの「統合可能性」は、
  まず既存 carrier が説明できるかで確かめるべきであり、未採用構文を既成事実化しないための
  順序である。本面はその最初の一歩（既存 carrier の説明可能性）を実装したものである。
- `Workspace.Forms`（macro展開後）の契約は変えず、`AuthoredForms`（macro展開前）を追加した。
  「元のSourceと編集位置を保持する」規約への対応である。
- 説明面は read-only であり、採用判断（製品入口への統合・#1251/#6105）は既存の
  `tei dsl` と同じ Owner 判断に残る。

| 3つの綴り（indented/parenthesized/macro）の意味一致 | PASS | `TestExplainSurfaceSpellingsAgreeOnTheMeaning`。同じ carrier の3綴りが同じ規則表（rule ID・operator・implementation）にloweringされることを独立Expectedで照合。macro綴りは展開traceでその過程を示す。統合可能性（表・マクロ・型チェーン・関数チェーンが1つの説明面で読める）の実証 |

| 製品 Workspace（`reference/workspace` namespace sales）の説明 | PASS（境界明記） | `tei dsl -workspace ... -explain` が規則3件の ID・subject を canonical で答え、operator 未運搬を `(not selected)`・位置不明を line 0 と**推測せずに**名指す。READMEに境界を記録 |

| 製品 Source Index の引用（第二の正本回避） | PASS | `TestExplainWorkspaceCitesTheCanonicalIndex`・`TestVerifyProvenanceReportsStaleContent`・`TestSourceIndexCiteIsAbsentForAnUnknownSubject`・`TestCitationAgreesWithTheCanonicalIndex`。artifact パス・byte fingerprint・byte range・role を引用し、Surface 自身の行・列は `source-index` パスでは 0 のまま。未知 subject は近似せず absent。変更された artifact は `STALE_FINGERPRINT` を返す |
| operator の contract＋implementation 同時表示 | PASS | `TestExplainShowsOperatorImplementationsFromTheWorkspace`。実 Workspace の `sales.code_at_most_length` に `tei.text.at-most-length` と canonical 引用（`semantic/sales/predicates.tei.md`）を確認 |
| reader パスの position は自前のまま | PASS | `TestExplainSourceKeepsReaderPositionsOnTheReaderPath`。`citations=reader` で行・列を持ち、index 引用を作らない。拒否 Source でも出典を書く |
| usage 数で編集影響を示す | PASS | `TestExplainWorkspaceCitesDataSubjectsAndUsages`。属性の usage を index から数え、引用の usage 数と一致させる |
| 引用の provenance 照合（Shell・CLI） | PASS | `TestShellExplainVerify*` 5件＋`TestDslCommandVerifyAWrittenPacketFindsStaleCitations`。`-explain -json` で書いたパケットを後から `-verify` し、escape path を拒否。CLI は起動ごとに index と bytes を読み直すため「書いた時点のパケット vs 今の Workspace」は `-packet` 経路のみ |
| 宣言一覧に data/type/operator を含む | PASS | `TestExplainWorkspaceCitesDataSubjectsAndUsages`（data）。role モデルは minimal のまま（`TestLoadWorkspaceRolesAreMinimalByDesign` が既有契約を固定）、説明面側で補う |

## 未実施・未確認

- 数式・Graph・関数チェーンを**1つの carrier で**表す合成 fixture は未作成（次の作業）。
  表（data/例示表）とマクロと型チェーンは既存 fixture で実証済み。
- Lean 4 等の形式検証への接続は未実施。意味保存の証明対象（lowering の単射性など）を
  選ぶ必要があるため、まず製品側の意味検査（`validate`）との対応を観察する段階。
- `:explain` の JSON 出力は Shell 側に未実装（CLI の `-explain -json` のみ）。
- 初見の専門家による実際のレビュー（人間の受領）は未実施。

## 仕様への還元すべき洞察（統合可能性の結論）

検証の結果、統合可能性は**新構文を足すことではなく、既存 carrier が既に持つ構造の説明**として成立する:

- **数式** は自由な式の構文ではなく、型付き operator（`within low: 0 high: 100` のような
  名前付き定数束縛）と選択済み implementation として現れる。説明面がこれを1行で示すので、
  初見の専門家は「どの計算がどこで宣言され、どの実装が選ばれたか」をコードを読まずに
  確認し、誤り（例：範囲の low/high の取り違え）を見つけて修正を指示できる。
- **関数チェーン** は rule → operator → implementation の鎖であり、説明面の規則表が
  この鎖を1行で示す。型チェーン（underlying）も同じ表の形式で示す。
- **Graph** は relation と `per` scope であり、規則表の scope 欄が関係の向きを示す。
- **表** は data と例示表として既に carrier の第一級であり、macro がそれを量産する。
  説明面は「どの表が macro から来たか」を示すことで、生成AIが量産した表の見落としを
  レビュー可能にする。

つまり「統合」の正しい形は、これらを1つの面で**読める**ことにあり、1つの構文に
圧縮することではない。説明面は既存の宣言とその出典を結び付ける読み取り面であり、
別の正本や判定処理を導入しない。

Lean 4 等の形式検証は、この説明面が示す「意味の対応」（規則 ↔ canonical ID ↔
implementation）を検証対象として選ぶ段階で初めて意味を持つため、Owner判断を待つ。

## Source Index 協調の結論（#8902・#8904 との関係）

#8902（Markdown 規則の副オペランドから原文を辿る）と #8904（規則の名前付き入力を項目から逆引き）は、
いずれも「正本はどこか」を問う修正である。説明面は同じ問いへ答えるため、**自分で位置を持たない**。

- 位置・identity の正本: `internal/sourceindex`（artifact fingerprint・Reference・Role・Range.Validate）
- 説明面の仕事: その引用を、rule・operator・implementation・inputs・macro provenance・型 chain・診断と
  同じパケットに並べ、初見のreaderが1回の読まれで済むようにすること
-  したがって説明面は Viewer であり Registry ではない。VerifyProvenance は「パケットが bytes と
  合っているか」を返すだけで、Source の正否は判断しない

追試: `tei dsl -explain -json` と `tei source-index -subject-kind/-subject-id` を別々の実 CLI プロセスで実行し、参照 Workspace で artifact・byte range・role・usage 数の一致を確認した（`TestExplainCitationAgreesWithTheSourceIndexCommand`、`a228b45e25`）。

## Graph の描画観測（2026-12-17）

`6036eccca9` からビルドした CLI（SHA-256 `85663c0cd7376ffb4dbb08873ed96e54aa8dd6cc5ad2312cc4a5cbbe1e940ef0`）で、`graph -workspace reference/workspace -figure network -layout grid -width 1200 -height 900` を実行し、応答の `result.placement` を UTF-8 BOM なしで保存した。既存の [Node ブリッジ](../../../reference/tei-studio-graph/renderer-bridge.mjs) は 81 ノード、107 辺を受け付けた。続いて既存の [ブラウザプローブ](../../../reference/tei-studio-graph/placement-browser.py) を TypeScript 5.9.3、Playwright、Windows の実 Chrome（headless）で実行した。

SVG に 81 個の円があり、配置結果の 81 座標と過不足なく一致した。ページエラーはなかった（プローブ終了 0）。これは参照 Workspace の配置から SVG の DOM までの観測であり、辺の描画、選択・編集、画面上の可読性、意味保存の証明、業務判定は確認していない。TEI DSL に別の Graph や描画機構は追加していない。

## KaTeX の単体出力観測（2026-12-17）

上記と同じ CLI で `dsl -file reference/tei-dsl-surface/fixtures/integration.demo.dsl -explain -json` を実行し、`demo.ticket.qty_at_most` の `comparison` が `demo.ticket.qty <= demo.ticket.cap` であることを確認した。その比較に対応する固定の表示例 `\texttt{demo.ticket.qty} \le \texttt{demo.ticket.cap}` を、製品外の Node 24.19.0 とキャッシュ済み KaTeX 0.18.10 で `renderToString` に渡した。`trust: false`、`strict: 'error'`、`throwOnError: true`、`output: 'htmlAndMathml'` の組み合わせで、HTML 表示部、MathML の `≤`、左右の項目名の一致を確認した（終了 0）。

この試行は固定の TeX 例の出力確認であり、任意の式の変換器、ブラウザでの CSS・フォント表示、製品への依存追加、式の評価や意味保存の証明ではない。読解負担については [合成例の準備試行](../../../docs/dsl-explanation-measurement-protocol.md#準備試行上限の束縛を読み違えた規則) の範囲に留まる。専門家による本測定と Lean 4 による証明は未実施。

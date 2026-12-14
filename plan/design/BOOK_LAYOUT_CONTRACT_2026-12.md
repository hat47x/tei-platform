# 書籍版面の契約（2026-12-09）

- **状態**：実装済みの契約を一つの設計としてまとめる文書。章番号・頁番号・目次・索引・奥付・継続の各契約と、それらを一走りの版面計算から答える契約が動く。索引の**印字**、前付・柱、複数文書を束ねる判断は未実装。
- **対象**：#3815（確定データからの多媒体発行）の書籍版面、#1130（帳票・バッチの標準Capability）
- **正本との関係**：媒体中立の文書と各媒体の位置づけは[標準データ構造から各媒体へ展開する帳票基盤の設計](REPORT_MEDIA_EXPANSION_FROM_STANDARD_DATA_2026-12.md)であり、優先順位は[NOW](../NOW.md)。この文書は§5.5の「書籍」の版面契約としての独立した設計である。
- **何を主張しないか**：実プリンタでの出力、実PDF閲覧器で設定される頁の割付け、複数文書を一冊へ束ねる製品判断、索引語彙の業務的な取捨はいずれも主張しない。以下で「動く」と書いた範囲は、単体試験と`tei view -report-book`の実CLIで確かめた範囲に限る。

## 1. 解く問題

一つの帳票を書籍として読むとき、読者は三つの番号で案内される。章の番号、頁の番号、そして「この語は何頁にあるか」という索引である。番号を各 Renderer が自分で数えると、二つの媒体が別の答えを出し、どちらが正しいかを読者が確かめる手段がない。目次に「3頁」と書いたのに本文の foot が「5頁」を印字していれば、帳票は自分自身と食い違う。

## 2. 決めたこと

### 2.1 付番は一か所から、一度だけ

`LayoutContractOf`が文書を一度だけ版面計算し、章番号・頁番号・索引を**同じ走り**から答える。番号を計算する箇所が複数あれば、文書が変わったときに食い違うからである。`BookNumberingOf`と`BookIndexOf`はその走りの部品であり、PDFの描画も同じ計算を使う。

### 2.2 章番号は見出しを持つ節だけに、文書の順に

章番号は、見出しを持つ節だけを文書の順に1から振る。見出しの無い節は章ではなく、番号を持たない。見出しの無い節を数えないのは、番号が読者の引用する単位（見出し）でなければならないからである。見出しが一つも無い文書の章一覧は空である。

### 2.3 頁番号は表紙を1面とした通しで、目次と本文が同じ番号を持つ

頁番号は表紙を1面とした通しである。目次に印字する番号と、頁の foot に印字する番号が一致する。章番号は**本文の見出しにも印字**され（`ChapterHeading`）、目次の行と本文の見出しが同じ文字列を持つ。読者が「2. 見出し」と引用したとき、目次と本文のどちらを見ても同じ章を指す。

### 2.4 索引は文書のテキストから計算する

索引（`BookIndexOf`）は、描画されたバイト列からではなく**文書のテキスト**から計算する。頁の区切りは`PageTexts`が答え、これはPDFの描画が使うのと同じ版面計算である。語は頁ごとに整理され、同じ頁に二度出ても一度だけ載り、頁は昇順、語は昇順に並ぶ。索引を計算しないRendererにも同じ契約が使える——自らの出力を検索できないRendererに索引を許さないより、計算を一か所に置く方が良い。

### 2.5 継続は章の連番だけを受け渡す

複数巻にわたる帳票（月次の締め帳票、分冊の手引き）では、巻ごとの章番号を**前巻の最終章から続ける**（`BookContinuation`・`ContinueFrom`）。頁番号は巻ごとに1から振り直す——読者が手にしている巻の外の頁は開けないからである。章を持たない巻（空の巻）は連番を進めない。継続は巻の行為ではなく**系列の事実**であり、前巻がどこで終わったかは系列の記録が持つ。

### 2.6 奥付は最終頁に、版の事実を繰り返す

奥付（`writeColophon`）は最終頁に置き、その冊が**どの意味の版から、どの様式資産で、どの書体で**組まれたかを繰り返す。奥付を最終頁に置くのは、目次が約束した頁番号を動かさないためである。文書が運ばない事実は既定値で埋めず、載せない。

### 2.7 版面は意味ではない

版面の選択（書籍版面、横置き、書体）は文書の値を変えない。同じ文書から、版面の選択を変えても値は同じであり、版面が変わったことは発行の記録が示す（使用書体は`Rendered.Face`が、様式は`Source.Template`の照合値が名指す）。版面の変更は意味の変更ではないので、意味の受理を要求しない。

### 2.8 予測は同じ計算から、描画の前に

`PlanLayout`は描画の前に頁数と各章の開始頁を答える。予測は描画が使うのと同じ版面計算から出るので、計画と実ファイルの頁数が食い違う構造を持たない。予測は予測であって約束ではない——ファイルを生むのは描画であり、計画はバイトの正しさについては何も述べない。

## 3. 何を確かめたか

| 確かめたこと | 試験 |
| --- | --- |
| 見出しの無い節は章番号を持たず、 headed な節だけが1から振られる | `TestBookNumberingSkipsUnheadedSections` |
| 見出しの無い文書の章一覧は空である | `TestBookNumberingOfAnUnheadedDocumentIsEmpty` |
| 章番号が本文の見出しに印字され、目次と一致する | `TestChapterHeadingPrependsTheNumber`、`TestRenderedBookNumbersTheBodyAndTheContentsAlike`、`TestRenderedBookContentsCarryTheNumberedHeadings` |
| 書籍版面が表紙・目次・本文・奥付の順に組み、奥付が最終頁に置かれる | `TestPDFBookAddsACoverAndContentsWithPageNumbers` |
| 索引が語ごとに全頁を昇順で載せ、一頁に一度しか載せない | `TestBookIndexListsEveryPageATermAppearsOn`、`TestBookIndexIsSortedByTerm`、`TestBookIndexListsAPageOnce` |
| 索引と描画されたPDFの頁が同じ語・同じ頁で一致する | `TestBookIndexAgreesWithTheRenderedPages` |
| 一走りの計算が章番号・頁番号・索引を一致させて答える | `TestLayoutContractAnswersAllThreeFromOneRun`、`TestLayoutContractChapterPagesAgreeWithTheIndex` |
| 版面契約と計画が決定的で、継続を運ぶ | `TestLayoutContractIsDeterministic`、`TestLayoutContractCarriesAContinuation` |
| 前巻の最終章から次巻の章番号が続き、空の巻は進めない | `TestContinuationCarriesTheChapterSequence`、`TestAnEmptyVolumeDoesNotAdvanceTheSequence`、`TestLastChapterIsWhatTheNextVolumeContinuesFrom` |
| 予測が実ファイルと同じ頁数と章の開始頁を返す | `TestPlanLayoutPredictsTheRenderedPageCount`、`TestPlanLayoutNamesTheChaptersInOrder`、`TestPlanLayoutCarriesAContinuation`、`TestPlanLayoutAgreesWithTheContract` |
| `-report-book`が表紙・目次・本文を作り、頁の並びを持たない媒体は拒否する | `TestViewPDFBookAddsACoverAndContents`、`TestReportBookIsRefusedForXLSX` |
| 目次がIndex行で索引の開始頁を約束し、章の頁番号をずらさない | `TestRenderedBookContentsListTheIndex`、`TestTheIndexLineDoesNotShiftTheChapters` |

**未確認**：生成したPDFを実プリンタと実閲覧器で出したときの版面一致、実業務データでの頁の割付け。これらは実Consumerの受領であり、この文書の主張に含めない。

## 4. 次の段階

1. ~~索引の印字は未実装~~ **動く。** 書籍版面は、本文の後・奥付の前に索引の頁を組む（#7857）。索引が列挙するのは**本文**の語であり、索引自身を索引しない。索引の頁は本文の後に続くので、本文の頁番号はずれない（`tableOfContentsPageCount`が予約するのは目次自身の頁だけ）。**目次は索引の開始頁を載せる**：章の行に続けて`Index`と開始頁を章と同じ様式で印字する（索引の頁を組んだ後に目次を書くので、開始頁が分かってから目次が書かれる）。索引の項目を持たない本は索引の頁も`Index`行も載せない。
2. **索引の語彙は全語である。** 出現が多すぎる語の抑制、見出し語の取捨、業務語彙との対応は未実装で、今は文書の全語が載る。取り捨ての規則は業務の判断を含むので、宣言されてから入れる。
3. **前付・柱・ノンブルの形式は未実装。** 表紙・目次・奥付のほかに、版（edition）の記録や半表紙などの要素は、利用場面が現れてから契約に加える。
4. **複数文書を一冊へ束ねる判断は未決。** 継続は巻から巻への連番を受け渡すが、複数の文書を一巻に束ねるときの章の付き方（文書ごとに1から振り直すか、通しで振るか）は、束ねる側の判断が現れてから決める。束ね方を契約が勝手に決めない。

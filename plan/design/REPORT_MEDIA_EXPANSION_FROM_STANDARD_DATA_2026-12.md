# 標準データ構造から各媒体へ展開する帳票基盤の設計（2026-12-02）

- **状態**：実装中の設計。`internal/reportmedia`と`tei view -format xlsx|pdf`の初版が動く。フォント埋込み、様式資産の解決と語彙の検査、発行・再交付と配布照会の記録も動く。残る主な未実装は、様式の原形式の保持のうち**JRXML資産そのものへの描画**（XLSX資産への書き込みは§5.3で動く）と配布の実行経路（§5.4）と書体のライセンス運用（§5.1）。
- **対象**：#3815（確定データからの多媒体発行）、#1130（帳票・バッチの標準Capability）、#5846（印刷を出力投影として扱う）、#3827（標準表現型）、#5864（版面要件とフォント）
- **正本との関係**：優先順位は[NOW](../NOW.md)、採用済み判断は[ADR-0043](../../plan/adr/0043-target-native-artifacts-without-tei-host.md)と[ADR-0045](../../plan/adr/0045-generator-artifact-lifecycle-and-evidence.md)。この文書は複数Issueにまたがる機能設計本文であり、作業の進行状況の正本ではない。
- **何を主張しないか**：業務データの読取り、帳票の発行記録、PDF/Excelの版面互換、実プリンタでの出力、人による受容はいずれも主張しない。以下で「動く」と書いた範囲は、参照Workspaceと単体試験で確かめた範囲に限る。

## 1. 解く問題

帳票・Excel・PDF・印刷・書籍は、どれも「同じ業務の確定した内容を、別の媒体で読む」形をしている。ところが媒体ごとに実装を書くと、次の三つが起きる。

1. **値の出どころが媒体ごとに増える。** PDF側が独自にDBを読み、Excel側が独自に集計すれば、同じ帳票の二つの版ができる。どちらが正本かは、出力を見ても分からない。
2. **意味の変更が媒体ごとに分岐する。** 項目を一つ足すたびに、PDF・Excel・画面・印刷の四箇所を直す。直し漏れは「その媒体だけ古い」という形で残る。
3. **空と未取得が混ざる。** 値が無いセルを空文字で書くと、読む人は「値が空である」と読む。実際には「取得していない」だけかもしれない。

TEIの既存の投影（`tei view`の`record`・`header-detail`・`browse`）は、1と2の材料を既に持っている。意味の正本から項目・型・表示名・改ページを解決した`View`であり、HTML面と印刷面はこの投影から描かれている。足りないのは、**投影から媒体中立の文書を作り、各媒体はその文書だけを読む**という一段である。

## 2. 決めたこと

### 2.1 三層に分ける

| 層 | 何を持つか | 実装 |
| --- | --- | --- |
| 解決済み投影 | 意味の正本から解決した項目・型・表示名・改ページ・集計・指紋 | `internal/applicationview`（既存） |
| 媒体中立の文書 | 読む順に並べた見出し・項目・表・注記と、出典（Application・Pattern・種別・意味の指紋） | `internal/reportmedia`の`Document` |
| 媒体 | 同じ文書を、XLSXまたはPDFのバイト列にする | `reportmedia.XLSX`・`reportmedia.PDF` |

**媒体は投影を読み直さない。** 媒体が読むのは文書だけである。したがって、媒体が勝手にDBを読んだり、古い値を新しい値で置き換えたり、空を既定値で埋めたりする経路が構造として無い。これは規約ではなく型で守る（`Renderer`は`Document`だけを受け取る）。

### 2.2 文書は「値を発明しない」

`Document`のセルは`Cell{Text, State}`であり、`State`は`value`か`not-fetched`の二値である。今の投影は行数と列を持つが業務データの値を持たないため、明細のセルはすべて`not-fetched`になる。文書はその事実を注記として自分で持ち、媒体は注記を描くだけである。

**空文字を`value`として書かない。** 空と未取得は別の状態であり、片方を他方へ畳むと、読む人が「0件」「空の値」「取得していない」を取り違える。この区別は[NOW](../NOW.md)の「状態は三つの言葉で書く」と、§8.6の「空の値と未取得を区別する」に沿う。

### 2.3 改ページは宣言を写すだけにする

`header-detail`の`page-break`（行数・見出し繰返し）は投影が既に解決している。文書はこれを`Table.PageBreak`と`Table.RepeatHeader`に写し、媒体は**宣言どおりに**改ページする。

- XLSX：行区切りの改ページを`rowBreaks`へ、見出し繰返しを`Print_Titles`へ書く。どちらも表計算ソフト自身の印刷設定であり、同じ宣言が印刷でも効く。
- PDF：宣言した行数ごとに新しい面を起こし、`repeat-header`がある場合だけ列見出しを描き直す。宣言が無ければ分割しない。ただし用紙の残り高さが尽きた場合も面を起こし、そのときも`repeat-header`の宣言に従って見出しを描く。列名の無い行だけの面を作らない。

**行の高さから改ページを推測しない。** 推測すると、宣言と出力が食い違ったときにどちらが正しいか分からなくなる。[#5846](https://github.com/hat47x/tei-platform/issues/5846)の「印刷はPatternの種類ではなく出力投影」という整理に従い、改ページは投影の宣言を写す。

### 2.4 実Readの値を同じ文書へ載せ、値の出どころを一つにする

投影だけの文書は、見出しと行数しか持たない。`tei view -environment`が実PostgreSQLから読んだ行は、同じ投影の構造に載せられる。`reportmedia.ReadRows`がその受け口であり、`FromHeaderDetailRead`と`FromBrowseRead`が、投影の列と実Readの値を一つの文書へ合わせる。

**構造は意味から、値はReadから。** 列・見出し・改ページは解決済みの投影が決め、セルの値はReadが返したものがそのまま入る。媒体は両方を受け取り、どちらも作り直さない。

Readは三つの状態を区別して返し（`present`／`null`／`not-fetched`）、文書もその三つをそのまま持つ。紙の上では `present` は値、`null` は `(null)`、`not-fetched` は `—` である。

### 2.5 空と未取得を、紙の上でも区別する

`Cell.Display()`は未取得を`—`（em dash）で描く。空文字を値として持つセルは空のまま描く。両者を同じ空欄にすると、文書が自分で置いた注記「`—`は値を取得していないセルを指す」が、値が空である場合について嘘になる。PDFの標準書体（WinAnsiEncoding）はem dashを運べるので、この区別は媒体をまたいで保たれる。

一覧（browse）のように**行集合そのものを投影が持たない**表は、`Table.RowsNotFetched`を立て、注記で「ここが空なのは、問合せが0行を返したからではない」と述べる。行を取得していないことと、取得した結果が0件であることは別であり、この二つを同じ空の表で表さない。

### 2.6 媒体ごとの正直な限界を、黙って隠さない

| 媒体 | 今できること | 今できないこと（拒否する） |
| --- | --- | --- |
| XLSX | UTF-8の文字をそのまま運ぶ。日本語の項目名・注記も入る。値はすべて文字列セル | 数式・書式資産・グラフ・画像・複数シート。数値セルとして書かないのは、十進数の桁を表計算ソフトの保存で失わないため |
| PDF | 標準のHelvetica系書体で、ASCIIの文書を組む。表・改ページ・頁番号・表紙・目次 | **ASCII外の文字は`ErrUnsupportedCharacter`で拒否する。** 日本語の項目名を含む文書はPDFにならない |

**文字化けを出力しない。** 指定書体に無い文字を`?`や`□`で置き換えると、帳票は「読めないが発行された」ように見える。代わりに描画を止め、`VIEW_MEDIUM_UNSUPPORTED_TEXT`で理由を返す。

**日本語PDFは、呼出し元が書体を渡したときだけ開く**（`-report-font <file.ttf>`）。埋込みはTrueType輪郭（`glyf`）の書体に限り、`Identity-H`で文字を自分のglyph indexへ対応付け、幅も同じ書体から測る。測る書体と描く書体が一致するので、折返しと切詰めが実際の版面とずれない。

**TEIは書体を同梱せず、OSからも選ばない。** 書体はライセンスが一つずつ異なる資産であり、どの書体を使うかは発行する側の判断だからである。だから埋込むバイトは、呼出し元が名指ししたファイルのバイトそのものである。ライセンスの確認は呼出し元の責任であり、`-report-font`の広告にもそう書く。

### 2.7 決定的に出力する

同じ文書からは同じバイト列を作る。

- XLSX：zipの各エントリの日時を1980-01-01に固定し、XMLの属性順を固定する。
- PDF：時刻を書かず、文書IDを本文の内容から導く。

これにより、二回の実行を差分で比べられ、生成物の照合値をそのまま版の識別に使える（[ADR-0041](../adr/0041-generated-artifact-provenance-boundaries.md)の来歴と衝突しない範囲で）。

### 2.8 照会・訂正・再交付と、今の版

通常の照会は今の値で作り、記録を残さない。発行の記録を残すのは、発行物を再現するか訂正する必要がある業務だけである（[#5827](https://github.com/hat47x/tei-platform/issues/5827)）。

**業務**（誰が何をしたか）

| 行為 | 中身 | 今の版は変わるか | 記録 |
| --- | --- | --- | --- |
| 照会 | 今の値から作る | 変わらない | 不要 |
| 発行 | 初めて作って確定する | 決まる | 発行 `initial` |
| 訂正 | 内容を変えて作り直す | 訂正版になる | 発行 `revision`。`replaces` が訂正前を指す |
| 再交付 | 発行済みの同じバイトを渡し直す | 変わらない | **未決**（下の表） |
| 配達 | 受取人へ渡し、受領を確かめる | 変わらない | 配達 `attempted`・`confirmed`・`unknown` |

**機能**（どの入口ができるか）

| 入口 | できること | できないこと |
| --- | --- | --- |
| `tei view -format xlsx\|pdf -report-issued-at` | `initial` の発行を書く | 訂正と再交付を書く |
| `tei view -report-inquiry` | 配達ID（`-report-delivery-id`）で、その1件の状態と次の案内を答える | 発行IDを指定して照会する。今の版を選ぶ |
| `IssuanceChain.Latest` | 帳票と媒体ごとに、今の版を答える。呼ぶのは試験だけ | 製品の入口からの照会 |

**データ**（何が何を指すか）

| 記録 | 持つもの | 守ること |
| --- | --- | --- |
| 発行 | `id`・`report`・`media`・`contentDigest`・`issuedAt`・`kind`・`replaces` | `id` は行為ごとに違う。訂正は内容が変わり、再交付は変わらない |
| 配達 | `id`・`issuanceId`・`recipient`・`attemptedAt`・`confirmedAt`・`receivedDigest` | 1つの発行に何度でも付く。受領が確かめられなければ `unknown` |

**今の版の決め方**：帳票と媒体ごとに、`initial` と `revision`（これ以外の種類は候補にしない）のうち発行の時点が最も新しいものとする。再交付は候補にしない。時刻は RFC 3339 の時点として比べ、オフセットが違っても順を変えない。同じ時点なら、後から記録した方とする。どれも RFC 3339 でない古い記録は、これまでどおり文字列で比べる（時点の順とは限らない）。両方が混ざる時は順を決められないので、答えない。発行IDでの照会は、どの場合も変わらない。合成例と期待は次のとおりで、`internal/reportmedia` の試験が持つ（[#9542](https://github.com/hat47x/tei-platform/pull/9542)）。

| 合成例 | 今の版 |
| --- | --- |
| 初版A → 訂正B | B |
| 初版A → 訂正B → Aを再交付 | B（Aは発行IDで引ける） |
| 初版 `10:30+09:00` → 訂正 `02:00Z` | 訂正（30分後） |
| `10:30+09:00`・`02:00Z`・`06:00:00`（時差の指定なし）が混在 | 答えない（記録の並び順に依らない） |

**未決**

| 論点 | 案 | いまの扱い |
| --- | --- | --- |
| 再交付の記録 | A＝発行の種類のまま、`replaces` を分ける。B＝配達の記録で表す（[12/24 の推奨](https://github.com/hat47x/tei-platform/issues/5827#issuecomment-8019104975)） | 型は変えない。製品の入口は再交付を書かない |
| 同じ版に訂正が2つある | 時点の新しい方を選ぶ、または「要確認」で止める | 新しい方を選ぶ。止めるべき業務があれば見直す |
| 配達IDの重なり | 配達IDは受取人と時刻だけから作る。同じ宛先・同じ時刻の別の発行は同じIDになる | 別の発行が同じ配達IDを持つ時、照会は答えず、両方の発行IDを示して終了1で止まる（[12/17 の対照](https://github.com/hat47x/tei-platform/issues/5827#issuecomment-7801278206)）。IDの作り方と、発行IDを指定して照会する入口は変えていない。同じ発行の記録どうしが食い違う場合は、これまでどおり先の1件を答える |

**発行と配達の選び方（仮決め）**：A/B の採否が出るまで、新しい入口は次の条件で記録を選ぶ。型と保存済みの記録は変えない。

| 場面 | 選ぶ記録 |
| --- | --- |
| 発行済みの同じバイトを、もう一度渡す（相手が同じでも別でも） | 配達を足す。発行は足さない |
| 内容が変わる | 発行 `revision` |
| 媒体を変えて作る（XLSX と PDF） | その媒体の発行 |
| 通常の照会（今の値を見るだけ） | どちらも足さない |

次のどれかが必要な業務が見つかれば見直す：渡し直しそのものに、受取人と時刻では足りない版・権限・理由の記録が要る。渡し直しを発行の回数として数える。

実配布と本人の受領は確かめていない。

## 3. 呼び出し方

```bash
tei view -workspace reference/workspace -application order_entry \
  -pattern order_entry.order_lines -format xlsx > order_lines.xlsx

tei view -workspace reference/workspace -application order_entry \
  -pattern order_entry.recent_orders -format pdf > recent_orders.pdf

# 書籍版：表紙と目次（各節が始まる頁番号）を足す
tei view -workspace reference/workspace -application order_entry \
  -pattern order_entry.recent_orders -format pdf -report-book > booklet.pdf
```

- 媒体は標準出力へバイト列として書く。成功した媒体の標準出力にはバイト列だけがあり、JSON封筒も診断文も含まれない。失敗した媒体は、他の失敗と同じくJSON封筒（`ok:false`）を標準出力に書く。診断文は標準エラーへ出る。
- `-application`単独、`-package`、`command`Patternは媒体を受け付けない。投影だけで値を持たないからであり、`INVALID_ARGUMENT`で拒否する。`-environment`の実Readは媒体を受け付ける。Readの値がまさに媒体の文書のセルになるためであり、`print`だけは別の判断として拒否する。
- `-report-book`はPDFの版面を選ぶ。表紙・目次・本文の順に組み、目次には各節が始まる頁番号を載せる。PDF以外の媒体では`INVALID_ARGUMENT`で拒否する（頁の並びを持たない媒体に書籍の版面を黙って無視させない）。
- `tei commands`と`view -h`が広告する`-format`の集合は、コマンドが受け付ける集合と同じ変数から作る。広告と実装が食い違うと、呼出し元は「広告されたのに拒否される」媒体を踏む。

## 4. 何を確かめたか

`internal/reportmedia`の試験は、実装の出力から期待値を書かず、fixtureから手で書いた期待と照合する。

| 確かめたこと | 試験 |
| --- | --- |
| 投影の項目が文書へ`not-fetched`として移り、注記が付く | `TestRecordDocumentCarriesTheViewItemsAsNotFetched` |
| 宣言した改ページと見出し繰返しが文書へ移る | `TestHeaderDetailDocumentCarriesTheDeclaredPageBreak` |
| 列数と合わない行は構造として拒否する | `TestDocumentValidateRefusesARaggedRow` |
| XLSXが投影の文字を運び、二回で同じバイト列になる | `TestXLSXCarriesTheDocumentText` |
| 宣言した改ページが`rowBreaks`へ、見出し繰返しが`Print_Titles`へ入る。`Print_Titles`は列見出し行を指し、題名行を指さない。宣言が無ければ入らない | `TestXLSXCarriesTheDeclaredPageBreakAndPrintTitle` |
| XLSXは日本語の見出しをそのまま運ぶ | `TestXLSXCarriesJapaneseHeadingText` |
| PDFが投影の文字を運び、二回で同じバイト列になる | `TestPDFCarriesTheDocumentText` |
| 5行を2行ごとに分ける宣言が3面になり、2面目以降に見出しが繰り返る | `TestPDFHonoursTheDeclaredPageBreakAndRepeatedHeader` |
| 宣言が無ければ1面のまま | `TestPDFWithoutAPageBreakDoesNotSplit` |
| 書籍版が表表紙と目次を足し、目次が各節の頁番号を持つ | `TestPDFBookAddsACoverAndContentsWithPageNumbers` |
| 書体が運べない日本語は拒否し、置換しない | `TestPDFRefusesJapaneseTextTheFaceCannotEncode` |
| 未取得のセルと空文字の値が、紙の上で同じにならない | `TestNotFetchedAndEmptyValueStayDistinguishable` |
| 行集合を持たない一覧が「未読」であって「0件」ではないと述べる | `TestBrowseDocumentSaysItsRowsWereNotFetched` |
| 実Readの三状態が紙の上で三つに分かれる（`null`は`(null)`、未取得は`—`） | `TestReadDocumentKeepsTheThreeCellStatesApart` |
| 十進数の値がReadの文字のまま載り、`2.500`が`2.5`にならない | `TestReadDocumentKeepsTheThreeCellStatesApart` |
| Readが返した業務キーが行の先頭列に載る | `TestReadDocumentPrintsTheRowKey` |
| 行集合を返さないReadと0行のReadを区別する | `TestReadDocumentSeparatesNoRowsFromNotRead` |
| Readの値がXLSXとPDFの両方に届く | `TestReadDocumentReachesBothMediaWithItsValues` |
| 実PostgreSQLのSeed値が実CLIのXLSXとPDFに届き、十進数`12500.00`が桁を失わない | `TestReadValuesReachTheMediaFromRealPostgres`（DSN未設定ならSKIP。実行するworkflowはSKIPを失敗にする） |
| バイト予算を超えた出力は、部分的なバイトを返さず拒否する | `TestRenderBudgetRefusesWithoutPartialBytes` |
| 同じ文書が二つの媒体で同じ出典を名乗る | `TestBothMediaCarryTheSameSourceIdentification` |
| 組み込み書体のPDFは家族名`Helvetica`を、様式の宣言するXLSXは`Calibri`を、描画の結果として名指す | `TestRenderedNamesTheFaceThatCarriedTheText` |
| 発行の結果が、描画が名指したのと同じ書体名を運ぶ | `TestTheIssuanceOutcomeNamesTheFace` |
| 呼出し元が渡した書体は、PDF自身が書いたPostScript名で名指される | `TestTheIssuedFaceIsTheFaceTheCallerSupplied` |
| JRXML資産の語彙——印字する項目・繰返し・グループ——が読まれる | `TestTemplateSemanticsReadAJRXMLAssetStatesItsVocabulary` |
| 印字するのに宣言のない項目を含むJRXMLは拒否する | `TestTemplateSemanticsRefuseAJRXMLAssetThatPrintsAnUndeclaredField` |
| JSONでもJRXMLでもない資産は推測せず拒否する | `TestTemplateSemanticsRefuseBytesThatAreNeitherJSONNorJRXML` |
| 宣言だけして印字しない項目を文書が運べば、損失として名指す | `TestCheckTemplateNamesALossAJRXMLAssetDeclaresButNeverPrints` |
| 明細帯が繰り返さない列は、明細の表の損失として名指される | `TestCheckTemplateNamesAColumnTheDetailBandDoesNotRepeat` |
| 繰返しを述べない資産の損失診断は、従来どおり`Fields`だけで照合する | `TestCheckTemplateKeepsTheJSONBehaviorWhenNoRepeatsAreStated` |
| `jasperReport`でない根要素のXMLは拒否する | `TestTemplateSemanticsRefuseAJRXMLFileWithAnotherRoot` |
| XLSX様式資産の見出し行の下へ明細が書き込まれ、資産の行と他のエントリが保たれる | `TestXLSXIntoTemplateFillsTheRowsUnderTheMatchedHeader`、`TestXLSXIntoTemplateKeepsEveryOtherEntryByteForByte` |
| 見出し行の下に内容のある行があれば、書き換えを拒否する | `TestXLSXIntoTemplateRefusesContentBelowTheMatchedHeader` |
| 列の並びが合わない様式は列名とともに拒否する | `TestXLSXIntoTemplateRefusesWhenNoRowNamesTheColumns` |
| 共通文字列の見出しも読まれる | `TestXLSXIntoTemplateReadsASharedStringsHeader` |
| 二回の書き込みが同じバイト列になる | `TestXLSXIntoTemplateIsDeterministic` |
| XLSXでないバイトと、ワークシートの対応を持たない資産は推測せず拒否する | `TestXLSXIntoTemplateRefusesBytesThatAreNotAWorkbook`、`TestXLSXIntoTemplateRefusesATemplateWithoutTheWorksheetMapping` |

CLI境界の試験（`cmd/tei/view_report_media_test.go`）は、実バイナリ・実`reference/workspace`で次を確かめる。

| 確かめたこと | 試験 |
| --- | --- |
| `-format xlsx`が標準出力へ1つのworkbookを書き、JSON封筒を混ぜない | `TestViewXLSXWritesOneWorkbookToStdout` |
| `-format pdf`が標準出力へ1つのPDFを書き、JSON封筒を混ぜない | `TestViewPDFWritesOnePDFToStdout` |
| 両媒体が出典Patternを名乗る | `TestViewMediaNameTheSourcePattern` |
| 文書を持たない形は`INVALID_ARGUMENT`で拒否する | `TestViewMediaAreRefusedForFormsWithoutADocument` |
| 広告する媒体と受け付ける媒体が一致する | `TestViewAdvertisedFormatsMatchTheGatedSet` |
| 描画に失敗した媒体が`ok:true`を名乗らない | `TestViewMediumFailureIsNotWrittenAsASuccess` |
| 成功した媒体は標準出力にバイト列だけを書き、診断をstderrへ出す | `TestViewMediumKeepsDiagnosticsOffStdout` |
| `-report-book`が表紙・目次・本文の三面を作り、目次が節を載せる | `TestViewPDFBookAddsACoverAndContents` |
| 頁の並びを持たない媒体には`-report-book`を拒否する | `TestReportBookIsRefusedForXLSX` |
| 発行されたPDFとXLSXの封筒が`face=`で、その帳票を印字した書体を名指す | `TestIssuedPDFNamesTheFaceItWasPrintedIn`・`TestIssuedXLSXNamesTheWorkbookFace` |
| 宣言した様式から両媒体と発行までを、呼出し側が受け取る順に一つの試行で通す（様式の書き込み→PDF→書籍→発行封筒→拒否） | `TestWalkthroughFromDeclaredTemplateToBothMediaAndIssuance` |

**未確認**：生成したXLSXを実際のExcel／LibreOfficeで開いて印刷した結果、生成したPDFをPDF閲覧器と実プリンタで出した結果、実業務データを載せた帳票の値の正しさ。これらは「実Consumerの受領」であり、この文書の主張に含めない。
**日本語PDFの独立した確認**：実CLIで`-report-font C:\Windows\Fonts\yumin.ttf`を渡して`reference/workspace`のheader-detailをPDFにし（13.4MB、`YuMincho-Regular`を埋込み）、別の復号器で次を確かめた。(1) xrefの全14エントリが対応するオブジェクトヘッダを指す。(2) 埋込んだ書体のcmapから逆引き表を作り、ページ本文の`Identity-H`のglyph列を文字へ戻すと、`order_entry.order_lines`・`Header`・`Detail`・`Notes`・項目名・`—`が元の日本語と一致する。(3) 3面（表紙・目次・本文）が意図どおりの順で入る。これは「PDFとして読め、文字が戻る」ことの確認であり、実プリンタでの版面一致ではない。

**確認した範囲（実Consumerの読取り）**：`examples/xtea-lowcode`（`page-break 3 repeat-header`を宣言）から生成したXLSXを独立した表計算ライブラリで開き、日本語の見出しが化けずに読め、改ページが宣言どおりに入り、印刷時の繰返し行が列見出し行（13行目）を指し、題名行（1行目）を指さないことを確かめた。これは「ファイルを解釈できる」ことの確認であり、Excelでの印刷結果や版面の一致ではない。

## 5. 次の段階

1. ~~日本語PDF~~ **動く（単体試験・実CLI）**：呼出し元が`.ttf`を渡すと、その書体を埋込んで日本語を含むPDFを組む。幅計算と描画が同じ書体を通り、書体が運べない文字は`VIEW_MEDIUM_UNSUPPORTED_TEXT`で拒否する。**書体の代替の既定は止める**：組み込み書体が運べない文字も、埋込めない形の書体も、別の書体へ置き換えず`VIEW_MEDIUM_UNSUPPORTED_TEXT`・`VIEW_MEDIUM_UNSUPPORTED_FONT`で止める。読めない文字を`?`や`□`へ置いた帳票は「読めないが発行された」ように見え、発行する側が選んでいない書体で印字された帳票は選んだ帳票ではないからである。**発行結果が使用書体を名指すのも動く（契約と単体試験・実CLI）**：`Rendered.Face`が、その版面を組んだ書体を名指す。組み込み書体は家族名`Helvetica`、呼出し元が渡した書体はPDF自身が書いたPostScript名、XLSXはworkbookの様式が宣言する`Calibri`。`IssuanceOutcome.Face`が発行の結果として同じ名前を運び、`-report-issued-at`の発行封筒は`face=`行として同じ名前を載せる。記録とファイルが食い違わないのは、書体の名前を一か所（PDFが書く辞書と同じ計算）から取り、発行の結果と封筒がそれを写すだけにするためである。**残り**：埋込みを許すライセンス条件の運用（#5864）。
2. ~~実データのセル~~ **動く（単体試験・実PostgreSQLのCIジョブ）**：`-environment`の実Readから得た行を、同じ文書のセルへ載せる。`ReadRows`が受け口であり、`FromHeaderDetailRead`／`FromBrowseRead`が投影の構造とReadの値を一つの文書にする。三状態（`present`／`null`／`not-fetched`）を保ち、十進数はReadの文字のまま載せる。使い捨てPostgreSQLのCIジョブで、Seed値が実CLIのXLSXとPDFに届くことを照合する（`TestReadValuesReachTheMediaFromRealPostgres`）。
3. ~~様式資産の~~ **一部動く（契約と単体試験・実CLI）**：Patternが`print-template <名前>`を宣言したとき、その名前を**作業領域の資産**へ解決し、資産のpathとバイトの照合値を文書へ載せる。名前は版を指さないので、照合値が版を指す。同じ名前の二つの版は別の照合値を持つ。宣言のなさが資産に無ければ**欠落として報告し**、別の版面へ黙って差し替えない。様式は値を持たないので、値を入れるのではなく、**どの資産から組んだか**を報告する。**様式の語彙への写しも一部動く（契約と単体試験）**：`TemplateSemanticsOf`がJSON様式資産から、資産が示す項目の順序と必須の項目を読み、文書の語彙へ写す。資産のバイトが作業領域の記録した照合値と一致しなければ拒否する——語彙とバイトがずれた様式は読む人を誤解させる。必須でありながら決して印字しない項目を要求する資産も拒否する——その様式では埋められない帳票になるからである。JSONでない資産は推測せず拒否する。**語彙の適用も動く（契約と単体試験）**：`CheckTemplate`が文書が様式の規則を満たすかを描画前に検査する。必須でありながら文書が運ばない項目は名前とともに拒否される——読者が「業務に値が無い」のか「報告が取得し忘れた」のかを取り違えないためである。資産が示すが文書が運ばない項目は`unknown`として報告される——版面が名指す事実を読者が見るべきだからである。**検査のCLI入口も動く（契約と単体試験）**：`tei view`が文書を組むとき、様式資産の語彙が読めれば必須の項目を検査し、文書が運ばない必須項目を名指して描画を止める。語彙が読めない資産（欠落した資産、読めないバイト）は描画を止めない——語彙は版面についての追加の述べであって、印字の許可ではないからである。**損失の診断も動く（契約と単体試験）**：文書が運んだのに様式が示さない項目は`Lost`として名指される。読者が見る項目は文書が運んだ数より少なく、どれが落とされたかを読者に比べて気づかせるより名指した方が良い。**損失の注記も動く（契約と単体試験）**：`ApplyLossNote`が損失を文書の注記へ書き、すべての媒体が注記を描く。診断が符号の中にだけあれば、印刷された頁の上では損失が黙って起こったままになる。**JRXML様式資産の語彙への写しも一部動く（契約と単体試験）**：`TemplateSemanticsOf`が、JasperReportsのJRXML資産をJSON資産と同じ語彙へ読む。`Fields`は資産が**印字する**項目——`<textFieldExpression>`の`$F{...}`の、資産の中での初出順——であり、宣言だけしてどこにも印字しない`<field>`は語彙に入らない。読者が見るのは資産が印字する項目であって、宣言した項目ではないからである。`Repeats`は`<detail>`帯が1件ごとに印字する項目（繰返し）、`Groups`は宣言した`<group>`の名前。JRXMLは必須の概念を持たないので`Required`は空のまま。印字するのに宣言のない項目、`jasperReport`でない根要素、読めないXMLは`ErrUnsupportedTemplate`で拒否する——推測で名前を発明しないためである。**繰返しの損失診断も動く（契約と単体試験）**：`CheckTemplate`は、語彙が繰返しを述べる資産（`Repeats`を運ぶJRXML）に対して、文書の表の列を`Repeats`と照合する。明細の値は1件ごとに印字されるべきであり、資産が見出し帯にしか印字しない列は、明細の表では1行ごとの値を落とす——これを`Lost`として名指す。繰返しを述べない資産（JSON）は従来どおり`Fields`だけで照合する。**XLSX原形式への描画も一部動く（契約と単体試験）**：`XLSXIntoTemplate`が、呼出し元が渡したXLSX様式資産に、文書の表の明細を書き込む。様式の側の形は保たれる——ほかのzipエントリは資産のバイトそのまま、資産の行はそのままの行番号で残り、明細と注記は資産の最後の行の後へ続く。見出し行の一致は**完全一致**であり、列の並びがそのまま合う行だけが書き込み位置になる（共通文字列の見出しも読む）。見出し行の下に内容のある行（合計行など）があれば書き換えを拒否する——資産の行を黙って書き換えるより止まった方が良い。一致しない様式は列名とともに拒否し、XLSXでないバイトも推測せず拒否する。`<dimension>`は付けたままでは追加の行を隠す読み手があるので落とす。CLI接続も動く（契約と単体試験・実CLI）：Patternが`print-template <名前>`を宣言し、その名前がXLSXのworkbookに解決できるとき、`-format xlsx`は既定のworkbookを組まず、資産自身の形へ明細と注記を書き込む。資産が読めない・宣言がない・XLSXでないときは、従来どおり既定の描画に落ちる——語彙が読めない資産が描画を止めないのと同じ規則である。**項目値の固定欄への束縛も動く（契約と単体試験・実CLI）**：様式が印字するラベルと**完全一致**するセルが「値の置き場所」を名指し、値はその**右隣の空セル**へ入る（帳票フォームの標準の慣習で、ラベルのセルは書き換えない）。様式が名指さないラベル、複数のセルで名指されるラベル、値の置き場所に既に内容のある項目は、それぞれ名前とともに拒否される——見えない損失を黙らせないためである。表の見出し行と同じ名前は見出し行のものなので、項目はそこを取らない。値がラベルの下に置かれる縦形の様式は、呼出し側が**下の慣習を宣言したとき**（`-report-template-place below`、様式への書き込みのspecの`Place`）にも束縛される——値はラベルの下の空セルへ入り、置き場所に内容があれば名前とともに拒否される。宣言のない既定は右隣のままであり、右隣に内容のある縦形は「名指されていない」として拒否する（黙って慣習を推測しないためである）。様式への書き込みが置けるのは表と項目と注記であり、どれも無い記録は書き込まれない。**残り**：改ページ（`<break>`の位置指定）の語彙への写し、見出し行の下にある行（合計行）の書き直し、原形式の比較試験（#3815、#3820）。
4. ~~発行と再交付~~ **動く（契約と単体試験・実CLI）**：発行の識別は**行為**の識別であり、内容の識別ではない。同じバイト列を二度発行すればそれは二つの行為で二つの識別を持ち、同じ行為を記録し直しても一つの識別を保つ。`Issuance`は`kind`（`initial`／`redelivery`／`revision`）・`report`・`media`・`contentDigest`・`issuedAt`・`replaces`・`id`を持ち、`id`は行為の識別から導く。`redelivery`は同じバイト列で同じ帳票を指さなければならず、`revision`は内容が変わっていなければならない。`IssuanceChain`は帳票ごとに媒体ごとの「現在」を答え、同一行為は一度しか記録しない。実CLIは`-report-issued-at`で発行記録を書き、生成したバイトの先頭に**コメント**として発行識別を載せる（封筒ではない。ファイルはそのまま開ける）。**配布も動く（契約と単体試験）**：`Delivery`が発行済み帳票の手渡しを記録する。`kind`は`attempted`（手渡した、未確認）・`confirmed`（受領を確認、受け取ったバイトを名指す）・`unknown`（観測できなかった）の三つ。確認が発行の照合値と一致しなければ拒否する——別のバイトが交付されたのに「帳票が交付された」と記録するより、止まった方が良い。`DeliveryChain`は帳票ごとに確認済みと不明を分けて答える。**配布結果不明の照会も動く（契約と単体試験）**：`InquireDelivery`が記録から何が分かっているかを答える——同じ発行が他の受取人から確認されていれば「確認済み、問い合わせよ」、誰も確認していなければ「不明、再配布よ」。記録に無い発行や配布の照会は拒否する——発行されなかったバイトの手渡しを作るより止まった方が良い。`InquiryReport`は結果不明の配布を手渡しの時刻順に集める。**照会のCLI入口も動く（契約と単体試験）**：`tei view -report-inquiry`が記録済みの配布鎖と発行鎖から、ある手渡しについて何が分かっているかを印字する。作業領域とPatternを要しない——照会は媒体を組まないからである。記録に無い配布は名前とともに拒否される。
5. ~~書籍~~ **一部動く（契約と単体試験）**：表紙と目次に加え、**章番号と頁番号の付番規則**を契約として持つ（`BookNumberingOf`）。章番号は見出しを持つ節だけを文書の順に1から振り、見出しの無い節は番号を持たない。頁番号は表紙を1面とした通しで、目次に印字する番号と頁の foot に印字する番号が一致する。章番号は**本文の見出しにも印字**され、目次と本文が同じ番号を持つ（`TestRenderedBookNumbersTheBodyAndTheContentsAlike`）。**索引の契約も動く**：`BookIndexOf`が文書のテキストから語ごとの頁を計算し、`LayoutContractOf`が一度の版面計算から章番号・頁番号・索引を一致させて答える。**奥付も動く**：最終頁に、版の意味と様式と書体を繰り返す。**継続も動く**：`BookContinuation`が前巻の最終章から次巻の章番号を続け、頁は巻ごとに1から振り直す。版面契約の全体は[書籍版面の契約](BOOK_LAYOUT_CONTRACT_2026-12.md)にまとめた。**索引の印字も動く**：書籍版面は、本文の後・奥付の前に索引の頁を組む（`writeIndexPage`）。索引が列挙するのは**本文**の語であり、索引自身を索引しない。索引の頁は本文の後に続くので、本文の頁番号はずれない。**目次は索引の開始頁を載せる**（`indexStart`）：章の行に続けて`Index`と開始頁を章と同じ様式で印字する。索引の項目を持たない本は索引の頁も`Index`行も載せない。予約した頁数に渡る目次（`l.tocs`）でも、目次の約束・foot・文件の頁並びが一致する（`TestTheContentsSpillsAcrossThePagesItReserves`）。**残り**：索引の語彙の取捨（今は文書の全語が載り、取り捨ての規則は業務の判断を含むので宣言されてから入れる）、前付・柱、複数文書を束ねる判断。


































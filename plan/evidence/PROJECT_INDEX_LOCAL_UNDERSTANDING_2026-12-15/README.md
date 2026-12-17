# フィーチャ索引が局所理解と索引の手動管理をどこまで減らすかの実測

- 対象: ブランチ `feat/project-index-impact-20261215` の作業時点（`main` は本記録のマージで進む）。コマンドはすべて `go run ./cmd/tei` で実行した。
- 目的: `index.tei.md` のフィーチャ階層・所有・参照・読み順（#8803・#8823・#8829）が、**初見者と生成AIに必要な意味・依存・変更範囲を局所的に理解させるか**、**索引の手動管理や二重記述を減らせるか**を、実CLIの出力だけで評価する。
- 評価者: 委任した読み取り専用の評価担当（コード変更なし）。回答は実行したコマンドと出力に基づく。
- この記録が示すのは**投影の読みやすさの実測**であり、意味の受理・Build・実行・Consumer読取りの証明ではない。

## 1. 問いと実測

| 問い | 実行 | 観測 | 判定 |
| --- | --- | --- | --- |
| `examples/decision-table` の `shipping-band.tei.md` を変えたい。所有単位と最初に読む文書は分かるか | `project-index -workspace examples/decision-table -trace sales.shipping -format text` | 所有ファイル4件、最初に読む3件、宣言する意味4件 | できた |
| `sales.shipping_band` を変えたとき、この Load で観測される読取りはあるか | 同上 | 変更範囲に `sales.shipping_band <- sales.shipping・同じ単位 (使用) semantic/sales/shipping-band.tei.md:6` | できた（当初は空で、決定表の参照が出ない限界があった。下の §2 の 1 で解消） |
| `customer.customer` を変えると、どの単位・ファイルが読むか | `project-index -workspace examples/project-index/nested -trace customer -format text` | `customer.customer <- sales (usage) semantic/sales/capability.tei:5` | できた |
| `sales` は全体の何番目に読むか。先に読む単位は何か | `project-index -workspace examples/project-index/nested -format markdown` | 設計資産→顧客→販売の順、顧客の最初に読む文書も併記 | できた（番号を足して明確化） |
| 索引に手で書く情報と、所有から自動で得られる情報は何か | 上記出力 | 所有ファイル・読み順・宣言する意味は投影が返す。意味の説明・順序の意図・外部参照は人が書く | できた |
| `requires` と観測参照の違いを出力から説明できるか | 上記 trace | `requires` は宣言辺、`incoming` はフィーチャ宛て辺、変更範囲は Source Index の使用 | できた |

## 2. 評価で見つかった不足と、このブランチで直したこと

1. **変更範囲が見えなかった** — フィーチャを所有するだけでは「その意味を誰が読むか」が分からなかった。
   → `-trace` に `declares`（所有ファイルが Source Index で宣言する意味ID）と `readers`（それを読む参照。読み手のフィーチャ・ファイル・位置）を追加した。散文・生成物・実行時 Consumer は含めないことを docs・設計・CLI契約に明記した。
   → 当初は決定表の `decision of` も読まれず、変更範囲が空だった。委任評価の指摘の後、`Result.AllDecisionSubjectUsages` を足し、`decision of`・`after`・`derives ... from` の印を**道案内**として投影時に合成する形にした。記録された Source Index には入れない（印は Markdown コメント中のトークンで、改名・編集の対象として書き換えられないため。`Result.MarkdownRuleSubjectUsages` と同じ扱い）。
2. **変更範囲の空が「未使用」と読めた** — 「Source Index が参照を観測していない。未使用や変更安全の証明ではない」と表示する形にした。
3. **索引へ所有ファイルを書き写す二重記述** — `entry` 行が無いとき、所有する文書をパス順に並べた既定の読み順を `derived: true` として投影するようにした。`examples/decision-table` は実際に `entry` を全部削除し、同じ読み順を保ったまま索引を短くした。`examples/dispatch-reasons` は逆に、規則を先に読む順序を設計判断として `entry` 2行で宣言した。順序が設計判断のときだけ `entry` を書く、という使い分けを二つの既存資産で示している。
4. **読み順番号が読み手に分かりにくい** — markdown の各項目に「読み順 n」を足し、trace の参照役割を日本語（使用・実装・オーサリング・導出）にした。
5. **`-recorded` が導出した読み順を著者の変更として二重計上し得た** — 差分比較は `entry` 行（`declaredEntry`）だけを比べ、所有の変化は `source-added`/`source-removed` が担うようにした。試験 `TestDerivedEntriesDoNotCountAsAuthoredReadingOrderChanges` で固定。

## 2b. 大規模な単位で読めなくなった点と、その修正

`examples/regulation-governance`（実在の設計資産。semantic 6ファイル、Data 12件、
属性 70超）へ索引を適用したところ、`-trace governance -format text` は
**宣言する意味を70行**、**変更範囲を43行**並べ、すべてが「同じ単位」でした。

- 最初に確認したい「この単位の外からの読取りを観測したか」という答えが、大量の
  内部参照に埋もれていた。この例では外からの読取りは未観測だった。内部参照は
  読取り箇所の分類であり、変更の影響が単位内に限られることを示さない。
- 属性IDの列挙は機械には有用だが、人が読む入口としては使えない。

そこで `-format text` を要約する形にした。Data・型は名前で示し属性は件数、
変更範囲は「単位の外から読む箇所」を一件ずつ位置つきで示し、同じ単位の中の
参照はファイルごとの件数へまとめる。JSON は全ID・全位置を保つ。
`TestProjectIndexTraceSummarisesALargeFeatureForAReader` が、要約された text と
完全な JSON の両方を固定する。

## 2d. 規則が読む属性が変更範囲に出ていなかった点と、その修正

`examples/dispatch-reasons` の規則は `dispatch.shipment.held_on` と `hold_reason` を
読み、その Data は同じ単位が所有します。それでも変更範囲には
`hold-reason-rules.tei.md` の読取りが出ていませんでした。理由は、#8892/#8902 が
Markdown の規則のトークンを**記録された Source Index に入れない**設計だからです
（改名計画が書き換えられないトークンを被覆として主張しないため）。決定表の道案内は
合成するようにしたのに、規則の道案内は合成していませんでした。

`Result.AllMarkdownRuleSubjectUsages` を足し、#8902 の `MarkdownRuleSubjectUsages`
（属性トークンと名前付き入力の解決）を全件へ広げて同じ合成経路へ入れました。新しい
読み出しを作らず、既存の解決規則をそのまま使います。修正後は
`hold-reason-rules.tei.md から 2 件` が同じ単位の中の参照として出ます。
`TestAllMarkdownRuleSubjectUsages*` と `TestProjectIndexTraceCountsARulesAttributeTokensAsReaders`
が、集約が単一 subject 版と同じ答えを返すこと、記録された Source Index に入らないことを固定します。

## 2c. 被覆の数字が読み手に合わない点と、その修正

`examples/stock-ledger` は `semantic` のほかに `plugins`・`applications`・`databases`・
`environments` も読みますが、フィーチャ索引が読むのは `semantic` だけです。以前の
       被覆: 5/42 ファイルを所有
は、読者に「37 ファイルに所有者が無い」と読ませます。実際には所有・未所有は
索引された root の中だけで数えており、37 は索引の対象外です。三つの数が合わない
表示は、無い欠落を探させる点で局所理解を損ないます。

そこで text を
       被覆: 索引された root（semantic）の 5 ファイルをすべて所有（管理対象 42 ファイルのうち 37 は索引の対象外）
に変えた。JSON の `managedFiles`・`ownedFiles`・`unowned` は変えない。
`TestProjectIndexCoverageTextSaysWhichManagedFilesTheIndexDoesNotCover` が固定する。

## 2e. README に載せた読み順を、手で保守しない

`-format markdown` は README に差し込める節を返しますが、設計文書には
「README-BDD 実装（#8817）との結合試験は未実施」と残っていました。未実施のまま
README に節を置くと、索引やファイル構成を変えたときに古い読み順が残り、
**投影と README が食い違う**状態を読者が信じます。

そこで、節を載せた README を投影と突き合わせる検査を足しました。
`TestEveryIndexBlockInTheExamplesIsTheCurrentProjection` が `examples/` 配下の
`tei.workspace.yaml` を歩き、隣の README の `project-index:start`／`end` の間を
**現在の投影と丸ごと比べ**、ずれていれば作り直すべき内容を示して落とします。
マーカーの無い README は対象外なので、読み順を載せない選択は自由です。

節は七つの実在例（`project-index/nested`・`decision-table`・`dispatch-reasons`・
`regulation-governance`・`stock-ledger`・`shop-catalog`・`rental-fleet`）に置き、
すべて投影と一致することを実測しました。`TestIndexBlockBindingReportsADrift` は、
移動・行の追加・散文の書き換えという三つのずれを検査が実際に捕まえることを
固定します。`shop-catalog` は節を足したことで README の見出しが十五に達し、
`TestLargeDocumentsHaveASectionIndex` の上限に掛かるため、`## 節の索引` も併せて
置きました（索引を足すと、その文書は読者が節で辿る文書になる）。

これで索引の手動管理は「索引そのもの」と「README の節の作り直し」に減り、
README の一覧を手で直す作業は無くなります。作り直しは同じコマンド一回です。

## 2f. 索引が無いときに、次に置く場所を知る

`reference/workspace` の投影は `未索引 (unindexed)` と `管理対象ファイル: 60 件` しか
返さず、大きな設計資産の読み手には次の一歩がありませんでした。そこで `-format text` が
**索引を置けるディレクトリとファイル数**を候補として並べるようにしました。

```
索引の候補（`.tei`／`.tei.md` を持つディレクトリ。source root: semantic）:
  semantic/customer（1 件）
  semantic/repair-intake（1 件）
  semantic/sales（3 件）
  semantic/security（2 件）
```

最初は全 root のディレクトリを出しましたが、それは誤った案内でした。
`reference/workspace` の `applications/order-entry/patterns` に `index.tei.md` を置く
実験をすると、投影は `unindexed` のままで**読まれません**。索引は `.tei.md` を読む
authoring の root にだけ置けるので、候補もその root に限りました。`.tei` しか無い root
では「候補なし」と明示します（推測で置き場所を作らない）。

`TestUnindexedTextNamesTheDirectoriesThatCouldCarryAnIndex` が、候補が正しく
`semantic` の四つを出し、`applications/order-entry` や `databases/sales-core` を
出さないことを固定します。`TestUnindexedTextSaysWhenNoRootCanCarryAnIndex` が、
`.tei.md` の無い作業領域で「候補なし」を返すことを固定します。

## 2g. 読めない索引が `tei validate` を通っていた点と、その修正

索引を `entry | no-such-file.tei` のように管理対象に無いファイルへ向けた作業領域を作ると、
`tei project-index` は `error FEATURE_INDEX_ENTRY_MISSING` を返すのに **`tei validate` は `ok`
（終了コード0）** でした。著者が実際に走らせる門が `validate` なので、読めない索引が
そのまま通っていました。投影は作られていたのに、**誰もその答えを使っていなかった**わけです。

そこで `WorkspaceValidation` に `IndexFindings` を足し、`validate -json` の `indexFindings` と
text の `INDEX_*` 行として返すようにしました。**error は `ok:false`・終了コード1、
warning は `ok:true` のまま**です。

分けた理由は、索引が任意だからです。重複した `entry` や宣言の無い `requires`、同名衝突は
助言であって「読めない索引」ではありません。実際に `reference/workspace` の写しへ四つの
索引を置いて測ると、`FEATURE_INDEX_REQUIRE_AMBIGUOUS` の warning 2件だけで `ok`・終了コード0
のままでした（error だけが門を閉じる）。索引の無い作業領域では投影を作らず、欄も出ません。

投影は `ValidateWorkspace` が**既に作った Source Index** から組み立てるので、検証と投影が
参照について食い違うことはありません。

`TestValidateReportsABrokenIndexInsteadOfSayingOK`・`TestValidateKeepsOKForAnIndexWarning`・
`TestValidateIsSilentAboutAnUnindexed` が、error/warning/索引なしの三つを固定します。

## 3. 単一ファイルから入れ子への成長

`cmd/tei/project_index_growth_test.go` の `TestProjectIndexGrowsOneFileIntoAFeatureTree` が、**同じ作業領域**で次を順に行い、各段で読み直す。

| 段階 | 加えたもの | 観測 |
| --- | --- | --- |
| S0 | `semantic/order.tei.md` のみ | `unindexed`。エラーでも警告でもない |
| S1 | `semantic/index.tei.md` 一枚 | 1フィーチャ、所有2ファイル、宣言した1文書が読み順 |
| S2 | `semantic/rules/index.tei.md` | 2フィーチャ、親は物理階層で `design`、規則のファイルは規則が所有 |
| S3 | `semantic/rules/checks/index.tei.md` | 3フィーチャ、深さ2、読み順は事前順 `design→rules→checks` |

固定のfixtureを並べるのではなく、同じ木を段階的に育てて各段の投影を確かめる点が、この試験の主張である。100フィーチャ・深さ10の性能実測は設計文書 §10 にある（JSON 81,643 bytes、warm 405〜542 ms）。

## 3b. この投影が届かない範囲（実測で確認した境界）

- **生成成果物**。`-trace` の変更範囲は Source の読取りまでで、生成コード・生成アプリは含まない。現行の生成記録はパス・digest・writer・hook と入力記録のダイジェストだけを持ち、どの演算子・規則からそのファイルが生じたかを記録しない。`internal/codegen/record` の `Manifest`／`ManifestFile` を読んで確認した。生成物をこの投影へ足すには生成記録へ subject ID を足す別の設計判断が要る。
- **`reference/workspace` への適用**（測って見送った）。4つの意味領域（customer・repair-intake・sales・security、semantic 7ファイル）に索引を足すと、投影は期待どおり働く。4フィーチャが立ち、`repair.intake`→`customer` と `sales`→`customer` の**観測された**依存が2件出て、`requires` を宣言すると警告が消え、宣言・観測の両方が立つ（`FEATURE_INDEX_REQUIRE_AMBIGUOUS` は `customer` がフィーチャIDと宣言済みsubject IDを兼ねるため出る。設計 §7.1 の想定どおり）。
  見送った理由は、`internal/workspace` と `internal/operations` の全体を走らせて測った波及である。落ちたのは次の4種:
  1. `TestLoadReferenceWorkspaceFingerprintIsStable` — 計算済み指紋。この試験は「正当な変更なら再計算して変更で説明する」手順を持つので、それ自体は更新できる。
  2. **`internal/operations/testdata/operation_api_reference_update.json`** — `modelRevision` `sha256:cca402e2…` を固定した**独立した期待値**。`TestOperationAPIMatchesTheIndependentExpected` が投影全体をこの期待と比べる。期待値を現在の出力へ合わせて書き換えるのは、独立した期待値の意味を壊す行為であり、この変更では行わない。
  3. `reference/workspace` を「索引の無い作業領域」の見本にしている project-index の試験4件（`TestProjectIndexUnindexedWorkspaceIsAValidEmptyMap`・`TestProjectIndexTextForAnUnindexedWorkspaceSaysItIsValid`・`TestProjectIndexMarkdownUnindexedSaysWhatIsMissing`・`TestProjectIndexTextIsTheFirstTimeReaderPath` の周辺）。役割の入れ替えが要る。
  4. 過去の証拠記録が同じ `modelRevision` を写している（`plan/evidence/…/raw/*.json`）。これは履歴であり書き換えない。
  つまり **参照作業領域に索引を足すことは、独立した期待値の更新を要求する**。これは索引の機能不足ではなく、基準となる作業領域の同一性を変える設計判断であり、所有者の判断が要る。測った内訳をここに残す。
  代替として、索引対象外の root を持つ実在資産と、semantic が複数ファイルの実在例へ適用し、既存の消費側を壊さないことを確かめた: `examples/stock-ledger`（5ファイル、管理対象 42 のうち 37 が索引対象外）、`examples/shop-catalog`（5ファイル、38 のうち 33 が対象外）、`examples/rental-fleet`（4ファイル、全て索引対象）。いずれも `validate` は `ok` で、`tools/reference-stock-movement-slice`・`tools/readme-bdd`・`internal/studiohost`・`internal/codegen/constrainedadapter`・`internal/validation` の既存試験は無変更で通る。

## 4. この記録が示さないこと

- 意味の受理、Build、生成物、実行、Consumer の読取り。
- 変更範囲の網羅性。この Load が読んだ参照と、決定表の `decision of`・`after`・`derives ... from` だけであり、散文、doc 内リンク、生成コード、実行時設定、生成物は含まない。
- 索引の自動更新。移動・改名に追随して `entry`/所有を書き換えることはしない。
- 人間の合意や理解の完全性。評価は一つの読み取り専用エージェントの回答と、そこから直した表示の実測に限る。

## 5. 再現

```sh
go run ./cmd/tei validate -workspace examples/decision-table
go run ./cmd/tei project-index -workspace examples/decision-table -trace sales.shipping -format text
go run ./cmd/tei project-index -workspace examples/project-index/nested -trace customer -format text
go run ./cmd/tei project-index -workspace examples/project-index/nested -format markdown
go test ./cmd/tei -run 'TestProjectIndex|CompareProjectIndexes|DerivedEntries' -count=1
go test ./internal/projectindex -count=1
```

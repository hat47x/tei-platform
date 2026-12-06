# TEIドッグフーディング：生成AIがCLIだけでTEI自身の設計を扱えるかの実測と課題

- **状態**: 2026-11-07 実測と課題の起票を完了。本書と実測記録は `main` に統合済み（PR #3162、merge commit `6fa253312`）。D-1・D-2・D-4〜D-8 は #3180〜#3186 として起票し、**すべて main へ統合済み**（2026-11-07〜08）。D-3・D-9・D-10 は #3345〜#3347 として起票済み。各課題の対応PRは §3.12 にまとめた。
- **D-1〜D-8 の修正**（main で確認済み）: D-1 `trace` の未対応kind→`UNSUPPORTED_SUBJECT_KIND`（#3180、`48163352a`）、D-2 応答の`workspace`欄（#3181、`dae251693`）、D-4 `writeFlags`（#3182、`2c8f083f2`系）、D-5 `-plugin-lock`のenvelope受理（#3183、`76f5da576`）、D-6 入力不正の終了コード統一（#3184、`c55498903`）、D-7 `-h`成功化（#3185、`575518c0f`）、D-8 要件JSONの例（#3186、`50b9eaa27`・`90d1fe518`）。D-3「版の名前と置き場所」は #3345、D-9 は #3346、D-10 は #3347。**いずれも未着手**。
- **担当課題**: [#3149](https://github.com/hat47x/tei-platform/issues/3149)（対応方針の正本）。
- **検証記録**: [TEI自身の設計をCLIで扱う実測](../evidence/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11-07/README.md)（生出力50ファイルを含む）。
- **本文と検証記録の役割**: 本書は結論と判断の正本。`plan/evidence/TEI_DOGFOODING_ROUND*/README.md` は個別ラウンドの生ログ。同じコマンド出力や表が両方にあっても、本書には結論だけを残し、原本は evidence へリンクする。
- **関連**: [#1155](https://github.com/hat47x/tei-platform/issues/1155)（CLI主入口）、[#2605](https://github.com/hat47x/tei-platform/issues/2605)（Product Skill）、[#2354](https://github.com/hat47x/tei-platform/issues/2354)（CLI JSON契約、Closed）、[#2824](https://github.com/hat47x/tei-platform/issues/2824)（discoveryの広告、Open）。

## 節の索引

各節はこの文書の一番上の見出しです。欄外の節は追補として同じ文書に続きます。

- [1. この作業で確かめたこと](#1-この作業で確かめたこと)
- [2. 結論の要約](#2-結論の要約)
- [3. 検出課題（一覧）](#3-検出課題一覧)
- [4. 重複の確認と分割先](#4-重複の確認と分割先)
- [5. 設計支援の観点で残った問い](#5-設計支援の観点で残った問い)
- [6. 次に必要な作業](#6-次に必要な作業)
- [7. 第2ラウンド（2026-11-08）: 修正後の再実測と MCP の位置づけ](#7-第2ラウンド2026-11-08-修正後の再実測と-mcp-の位置づけ)
- [8. MCP経路（2026-11-08）: 参照AdapterでのCLI/MCP一致](#8-mcp経路2026-11-08-参照adapterでのclimcp一致)
- [9. 第3ラウンド（2026-11-08）: 設計文書の扱いと応答の同一性](#9-第3ラウンド2026-11-08-設計文書の扱いと応答の同一性)
- [10. 第4ラウンド（2026-11-09）: 修正後の版での再実測](#10-第4ラウンド2026-11-09-修正後の版での再実測)
- [11. 第5ラウンド（2026-11-09）: CLIとMCP参照Adapterの一致と厳密入力](#11-第5ラウンド2026-11-09-cliとmcp参照adapterの一致と厳密入力)
- [12. 第6ラウンド（2026-11-09）: discoveryの広告と実行の突き合わせ](#12-第6ラウンド2026-11-09-discoveryの広告と実行の突き合わせ)
- [13. 第7ラウンド（2026-11-09）: discoveryの突き合わせ試験を置く](#13-第7ラウンド2026-11-09-discoveryの突き合わせ試験を置く)
- [14. 第8ラウンド（2026-11-09）: 空文字列の引数と既定値](#14-第8ラウンド2026-11-09-空文字列の引数と既定値)
- [15. 第9ラウンド（2026-11-09）: 空文字列の修正を統合後に再実測](#15-第9ラウンド2026-11-09-空文字列の修正を統合後に再実測)
- [16. 第10ラウンド（2026-11-09）: inspect・trace の実プロセス同値と失敗分類](#16-第10ラウンド2026-11-09-inspecttrace-の実プロセス同値と失敗分類)
- [17. 第11・12ラウンド（2026-11-09）: traceの継続トークン](#17-第1112ラウンド2026-11-09-traceの継続トークン)
- [18. 第13ラウンド（2026-11-09）: 設計変更の影響範囲をCLIだけで答えられるか](#18-第13ラウンド2026-11-09-設計変更の影響範囲をcliだけで答えられるか)
- [19. 第14ラウンド（2026-11-09）: knowledge-* 連鎖の端から端まで](#19-第14ラウンド2026-11-09-knowledge--連鎖の端から端まで)
- [20. 第15ラウンド（2026-11-09）: trace -mode full の rows が0件のとき消える](#20-第15ラウンド2026-11-09-trace--mode-full-の-rows-が0件のとき消える)
- [21. 第16ラウンド（2026-11-09）: 継続トークンの失効条件](#21-第16ラウンド2026-11-09-継続トークンの失効条件)
- [22. 第17ラウンド（2026-11-09）: 必須引数の不足が3つの符号に分かれていた](#22-第17ラウンド2026-11-09-必須引数の不足が3つの符号に分かれていた)
- [23. 第18ラウンド（2026-11-09）: 実装を直したあと文書が古い符号を主張していた](#23-第18ラウンド2026-11-09-実装を直したあと文書が古い符号を主張していた)
- [24. 第19ラウンド（2026-11-09）: 同じ壊れた plugin-lock が2コマンドで別の終了コードになっていた](#24-第19ラウンド2026-11-09-同じ壊れた-plugin-lock-が2コマンドで別の終了コードになっていた)
- [25. 第20ラウンド（2026-11-09）: view の -input が -command 無しで黙って捨てられていた](#25-第20ラウンド2026-11-09-view-の--input-が--command-無しで黙って捨てられていた)
- [26. 第21ラウンド（2026-11-09）: view -execute の失敗符号が潰れていた](#26-第21ラウンド2026-11-09-view--execute-の失敗符号が潰れていた)
- [27. 第22ラウンド（2026-11-09）: 手書きの符号許可リストが21中15を潰していた](#27-第22ラウンド2026-11-09-手書きの符号許可リストが21中15を潰していた)
- [28. 第23ラウンド（2026-11-09）: 契約文書の符号一覧が実装より狭くなっていた](#28-第23ラウンド2026-11-09-契約文書の符号一覧が実装より狭くなっていた)
- [29. 第24ラウンド（2026-11-09）: tool の引数一覧が schema と独立に手書きされていた](#29-第24ラウンド2026-11-09-tool-の引数一覧が-schema-と独立に手書きされていた)
- [30. 第25ラウンド（2026-11-09）: TEI の標準意味型は TEI で宣言されていない](#30-第25ラウンド2026-11-09-tei-の標準意味型は-tei-で宣言されていない)
- [31. 第26ラウンド（2026-11-09）: std への宣言が「prelude」と誤判定され、件数からも消えていた](#31-第26ラウンド2026-11-09-std-への宣言がpreludeと誤判定され件数からも消えていた)
- [32. 第27ラウンド（2026-11-09）: std を .tei にできない理由（primitive 構文と指紋）](#32-第27ラウンド2026-11-09-std-を-tei-にできない理由primitive-構文と指紋)
- [33. 第28ラウンド（2026-11-09）: Capability の outcome が参照グラフに現れていなかった](#33-第28ラウンド2026-11-09-capability-の-outcome-が参照グラフに現れていなかった)
- [34. 第30ラウンド（2026-11-09）: 設計の問いに CLI で答えられるかを確かめた（欠陥なし）](#34-第30ラウンド2026-11-09-設計の問いに-cli-で答えられるかを確かめた欠陥なし)
- [35. 第31ラウンド（2026-11-09）: trace の行 issue のうち4つが CLI から到達不能だった](#35-第31ラウンド2026-11-09-trace-の行-issue-のうち4つが-cli-から到達不能だった)
- [36. 第32ラウンド（2026-11-09）: trace の行 issue は 11 種すべて CLI から観測できない](#36-第32ラウンド2026-11-09-trace-の行-issue-は-11-種すべて-cli-から観測できない)
- [37. 第33ラウンド（2026-11-09）: 計画文書に本文を持たない重複見出しが残っていた](#37-第33ラウンド2026-11-09-計画文書に本文を持たない重複見出しが残っていた)
- [38. 第34ラウンド（2026-11-09）: 桁数を綴る helper が1桁しか扱えず、検査が静かに止まっていた](#38-第34ラウンド2026-11-09-桁数を綴る-helper-が1桁しか扱えず検査が静かに止まっていた)
- [39. 第35ラウンド（2026-11-09）: 2つの試験が対象0件のまま常に成功していた](#39-第35ラウンド2026-11-09-2つの試験が対象0件のまま常に成功していた)
- [40. 第36ラウンド（2026-11-09）: 空回りする検査を1箇所に集約して可視化した](#40-第36ラウンド2026-11-09-空回りする検査を1箇所に集約して可視化した)
- [41. 第37ラウンド（2026-11-09）: 設計者ループは動くが、補助コマンドの help が誤っていた](#41-第37ラウンド2026-11-09-設計者ループは動くが補助コマンドの-help-が誤っていた)
- [42. 第38ラウンド（2026-11-09）: `validate -h` が70フラグを表示していた](#42-第38ラウンド2026-11-09-validate--h-が70フラグを表示していた)
- [43. 第39ラウンド（2026-11-09〜10）: 13分前に他者が同じ問題を直していた](#43-第39ラウンド2026-11-0910-13分前に他者が同じ問題を直していた)
- [44. 第41ラウンド（2026-11-10）: realize による実装束縛が参照グラフに現れない](#44-第41ラウンド2026-11-10-realize-による実装束縛が参照グラフに現れない)
- [45. 第42ラウンド（2026-11-10）: realize の実装束縛を参照グラフの辺にした](#45-第42ラウンド2026-11-10-realize-の実装束縛を参照グラフの辺にした)
- [46. 第43ラウンド（2026-11-10）: 他の3種の実装束縛は依然として参照グラフに現れない](#46-第43ラウンド2026-11-10-他の3種の実装束縛は依然として参照グラフに現れない)
- [47. 第44ラウンド（2026-11-10）: 永続化マッピングの列対応が参照グラフに現れない](#47-第44ラウンド2026-11-10-永続化マッピングの列対応が参照グラフに現れない)
- [48. 第45ラウンド（2026-11-10）: World の全欄と参照グラフの対応を検査で固定した](#48-第45ラウンド2026-11-10-world-の全欄と参照グラフの対応を検査で固定した)
- [49. 第46ラウンド（2026-11-10）: 索引の entry 型が World の下位構造を捨てていないかを検査で固定した](#49-第46ラウンド2026-11-10-索引の-entry-型が-world-の下位構造を捨てていないかを検査で固定した)
- [50. 第47ラウンド（2026-11-10）: trace が realizes 辺を2回返す（起票 → 解消）](#50-第47ラウンド2026-11-10-trace-が-realizes-辺を2回返す起票--解消)
- [51. 第49ラウンド（2026-11-10）: データ層のkindがノードにならず、辺が全て落ちる](#51-第49ラウンド2026-11-10-データ層のkindがノードにならず辺が全て落ちる)
- [52. 第50ラウンド（2026-11-10）: データ層のノードを materialize し、未解決を12件から1件にした](#52-第50ラウンド2026-11-10-データ層のノードを-materialize-し未解決を12件から1件にした)
- [53. 第51ラウンド（2026-11-10）: 設計作業をCLIだけで完遂し、`pattern` の種別診断を改善した](#53-第51ラウンド2026-11-10-設計作業をcliだけで完遂しpattern-の種別診断を改善した)
- [54. 第52ラウンド（2026-11-10）: 自分の誤りを訂正し、`invalid canonical id` に文字規則を載せた](#54-第52ラウンド2026-11-10-自分の誤りを訂正しinvalid-canonical-id-に文字規則を載せた)
- [55. 第53ラウンド（2026-11-10）: 閉じた語彙の診断が有効値を挙げるようにした](#55-第53ラウンド2026-11-10-閉じた語彙の診断が有効値を挙げるようにした)
- [56. 第54ラウンド（2026-11-10）: 語彙診断の第2弾と、未検証だった疑問の解消](#56-第54ラウンド2026-11-10-語彙診断の第2弾と未検証だった疑問の解消)
- [57. 第55ラウンド（2026-11-10）: 語彙診断の第3弾、plugin 系統5件](#57-第55ラウンド2026-11-10-語彙診断の第3弾plugin-系統5件)
- [58. 第56ラウンド（2026-11-10）: 語彙診断の第4弾、migration と release plan の6件](#58-第56ラウンド2026-11-10-語彙診断の第4弾migration-と-release-plan-の6件)
- [59. 第57ラウンド（2026-11-10）: 語彙改善後に設計演習を再試行し、release 系の可視性欠陥を検出](#59-第57ラウンド2026-11-10-語彙改善後に設計演習を再試行しrelease-系の可視性欠陥を検出)
- [60. 第58ラウンド（2026-11-10）: #4128 の C 案。`inspect` で migration・database release・solution release を読む](#60-第58ラウンド2026-11-10-4128-の-c-案inspect-で-migrationdatabase-releasesolution-release-を読む)
- [61. 第59ラウンド（2026-11-10）: #4128 の E 案。`model overview` が自分の対象範囲を明示する](#61-第59ラウンド2026-11-10-4128-の-e-案model-overview-が自分の対象範囲を明示する)
- [62. 第60ラウンド（2026-11-10）: 設計演習の第2回。縦の一連を CLI で設計し、application-release の欠落を検出](#62-第60ラウンド2026-11-10-設計演習の第2回縦の一連を-cli-で設計しapplication-release-の欠落を検出)
- [63. 第61ラウンド（2026-11-11）: 構文の配置を教える。パターン種を application 本体に書いたとき](#63-第61ラウンド2026-11-11-構文の配置を教えるパターン種を-application-本体に書いたとき)
- [64. 第62ラウンド（2026-11-11）: 契約クエリを CLI で設計し、診断の言語混在を検出](#64-第62ラウンド2026-11-11-契約クエリを-cli-で設計し診断の言語混在を検出)
- [65. 第63ラウンド（2026-11-11）: 契約ヘッダの版を名指しする](#65-第63ラウンド2026-11-11-契約ヘッダの版を名指しする)
- [66. 第64ラウンド（2026-11-11）: 未束縛の datasource に、書くべき bind を名指しさせる](#66-第64ラウンド2026-11-11-未束縛の-datasource-に書くべき-bind-を名指しさせる)
- [67. 第65ラウンド（2026-11-11）: コマンドパターンを設計し、interaction の形を名指しさせる](#67-第65ラウンド2026-11-11-コマンドパターンを設計しinteraction-の形を名指しさせる)
- [68. 第66ラウンド（2026-11-11）: `cmd/tei` の 10 分上限を、ビルド 1 回化で解消](#68-第66ラウンド2026-11-11-cmdtei-の-10-分上限をビルド-1-回化で解消)
- [69. 第67ラウンド（2026-11-11）: SQLite の sweep が期限切れを返さない断続失敗を、単一文化で解消](#69-第67ラウンド2026-11-11-sqlite-の-sweep-が期限切れを返さない断続失敗を単一文化で解消)
- [70. 第69ラウンド（2026-11-11）: main の壊れた文字列リテラルを直す](#70-第69ラウンド2026-11-11-main-の壊れた文字列リテラルを直す)
- [71. 第68ラウンド（2026-11-11）: 環境を設計し、database・environment を CLI で読めるようにする](#71-第68ラウンド2026-11-11-環境を設計しdatabaseenvironment-を-cli-で読めるようにする)
- [72. 第71ラウンド（2026-11-11）: 永続化マッピングを設計し、persistence-mapping を CLI で読めるようにする](#72-第71ラウンド2026-11-11-永続化マッピングを設計しpersistence-mapping-を-cli-で読めるようにする)
- [73. 第72ラウンド（2026-11-11）: 読まれない TEI ソースを警告する](#73-第72ラウンド2026-11-11-読まれない-tei-ソースを警告する)
- [74. 第73ラウンド（2026-11-11）: 節の無い種でも読めることを `model overview` が言う](#74-第73ラウンド2026-11-11-節の無い種でも読めることを-model-overview-が言う)
- [75. 第74ラウンド（2026-11-11）: 閉じ括弧の後ろに書いた「ブロック内専用の項目」が所属を名指しする](#75-第74ラウンド2026-11-11-閉じ括弧の後ろに書いたブロック内専用の項目が所属を名指しする)
- [76. 第75ラウンド（2026-11-11）: 構文エラーで止まった実行を、テキスト出力も「不完全」と言う](#76-第75ラウンド2026-11-11-構文エラーで止まった実行をテキスト出力も不完全と言う)
- [77. 第76ラウンド（2026-11-11）: main の赤い3テストを緑にする](#77-第76ラウンド2026-11-11-main-の赤い3テストを緑にする)
- [78. 第77ラウンド（2026-11-11）: 実行器はあるのに振り分けが無い `rea-intake` を配線する](#78-第77ラウンド2026-11-11-実行器はあるのに振り分けが無い-rea-intake-を配線する)
- [79. 第78ラウンド（2026-11-12）: 未統合機能の孤児テストが `repository-health` を常時赤にする](#79-第78ラウンド2026-11-12-未統合機能の孤児テストが-repository-health-を常時赤にする)
- [80. 第79ラウンド（2026-11-12）: application の database 要件が bind されていなくても `ok`](#80-第79ラウンド2026-11-12-application-の-database-要件が-bind-されていなくても-ok)
- [81. 第80ラウンド（2026-11-16）: 新しい語彙が試験に現れず plan-check が3件赤](#81-第80ラウンド2026-11-16-新しい語彙が試験に現れず-plan-check-が3件赤)
- [82. 第81ラウンド（2026-11-16）: rea の refactor が fixture を差し替え、production consumer を更新していない](#82-第81ラウンド2026-11-16-rea-の-refactor-が-fixture-を差し替えproduction-consumer-を更新していない)
- [83. 第82ラウンド（2026-11-16）: main の `internal/operations` がコンパイルできない](#83-第82ラウンド2026-11-16-main-の-internaloperations-がコンパイルできない)
- [84. 第83ラウンド（2026-11-16）: 未知の validation kind が有効値を挙げない](#84-第83ラウンド2026-11-16-未知の-validation-kind-が有効値を挙げない)
- [85. 第84ラウンド（2026-11-17）: `.tei.md` の未選択が「何を選べばよいか」を言わない](#85-第84ラウンド2026-11-17-teimd-の未選択が何を選べばよいかを言わない)
- [86. 第85ラウンド（2026-11-17）: CI の gate が main で赤かった（gofmt 25ファイル）](#86-第85ラウンド2026-11-17-ci-の-gate-が-main-で赤かったgofmt-25ファイル)
- [87. 第86ラウンド（2026-11-17）: scoped driver の3テストが、宣言と違う型の引数を渡していた](#87-第86ラウンド2026-11-17-scoped-driver-の3テストが宣言と違う型の引数を渡していた)
- [88. 第87ラウンド（2026-11-17）: rea-intake が候補生成を失い、並行Relationの回帰3件が壊れている](#88-第87ラウンド2026-11-17-rea-intake-が候補生成を失い並行relationの回帰3件が壊れている)
- [89. 第88ラウンド（2026-11-17）: rea-intake の候補生成を戻した（#5248 の案Aを採択）](#89-第88ラウンド2026-11-17-rea-intake-の候補生成を戻した5248-の案aを採択)
- [90. 第89ラウンド（2026-11-17）: manifest の自己矛盾した digest 宣言を直した](#90-第89ラウンド2026-11-17-manifest-の自己矛盾した-digest-宣言を直した)
- [91. 第90ラウンド（2026-11-17）: legacy `.tei` は no-overlap を要求するのに、書く手段が無かった](#91-第90ラウンド2026-11-17-legacy-tei-は-no-overlap-を要求するのに書く手段が無かった)
- [92. 第91ラウンド（2026-11-17）: 「38コマンドが発見面から欠落」は誤報だった](#92-第91ラウンド2026-11-17-38コマンドが発見面から欠落は誤報だった)
- [93. 第92ラウンド（2026-11-17）: 「Function を書きたい」と思ったら、それは著面の語ではなかった](#93-第92ラウンド2026-11-17-function-を書きたいと思ったらそれは著面の語ではなかった)
- [94. 第93ラウンド（2026-11-17）: 「SQL で参照されていない」が、どの書き方なら参照されるかを言わない](#94-第93ラウンド2026-11-17-sql-で参照されていないがどの書き方なら参照されるかを言わない)
- [95. 第94ラウンド（2026-11-17）: `tei view` の引数拒否が、私が実際に渡した引数と食い違っていた](#95-第94ラウンド2026-11-17-tei-view-の引数拒否が私が実際に渡した引数と食い違っていた)
- [96. 第95ラウンド（2026-11-18）: trace と knowledge-context が、同じ capability で違う本数を返す](#96-第95ラウンド2026-11-18-trace-と-knowledge-context-が同じ-capability-で違う本数を返す)
- [97. 第96ラウンド（2026-11-18）: #5426 を解消 — 辺の同一性の限界を、数を返す場所で明文化した](#97-第96ラウンド2026-11-18-5426-を解消--辺の同一性の限界を数を返す場所で明文化した)
- [98. 第97ラウンド（2026-11-18）: business-procedure で自分の capability が解決でき、realization の拒否が有効値を言わない](#98-第97ラウンド2026-11-18-business-procedure-で自分の-capability-が解決できrealization-の拒否が有効値を言わない)
- [99. 第98ラウンド（2026-11-18）: 宣言した Application は本当に実行でき、実行結果は自分の限界を自分で言う](#99-第98ラウンド2026-11-18-宣言した-application-は本当に実行でき実行結果は自分の限界を自分で言う)
- [100. 第99ラウンド（2026-11-18）: 2ファイルの構文エラーは両方reportされ、text と json は5件で一致する](#100-第99ラウンド2026-11-18-2ファイルの構文エラーは両方reportされtext-と-json-は5件で一致する)
- [101. 第100ラウンド（2026-11-18）: `tei requirements` は宣言から導出され、その出所を名指しする](#101-第100ラウンド2026-11-18-tei-requirements-は宣言から導出されその出所を名指しする)
- [102. 第101ラウンド（2026-11-18）: #4178 は既に解消済みで、本文の再現手順は現在の main で成立しない](#102-第101ラウンド2026-11-18-4178-は既に解消済みで本文の再現手順は現在の-main-で成立しない)
- [103. 第102ラウンド（2026-11-18）: semantic/ の根に別の宣言を書くと、配置を言わない](#103-第102ラウンド2026-11-18-semantic-の根に別の宣言を書くと配置を言わない)
- [104. 第103ラウンド（2026-11-18）: model catalog は migration・release を数えるが列挙しない — そして理由を言わない](#104-第103ラウンド2026-11-18-model-catalog-は-migrationrelease-を数えるが列挙しない--そして理由を言わない)
- [105. 第104ラウンド（2026-11-18）: `model search` の受入条件6件を実測し、#5228 を閉じる](#105-第104ラウンド2026-11-18-model-search-の受入条件6件を実測し5228-を閉じる)
- [106. 第105ラウンド（2026-11-18）: `desired-schema` は「マッピングが無い」と「表が無い」を区別しない](#106-第105ラウンド2026-11-18-desired-schema-はマッピングが無いと表が無いを区別しない)
- [107. 第106ラウンド（2026-11-29）: `desired-schema` に `mappingCount` を足し、#5511 の案Aを実装した](#107-第106ラウンド2026-11-29-desired-schema-に-mappingcount-を足し5511-の案aを実装した)
- [108. 第107ラウンド（2026-11-29）: 三要素モデルの列挙値が検査されず、片方は素通りし片方は黙って消える](#108-第107ラウンド2026-11-29-三要素モデルの列挙値が検査されず片方は素通りし片方は黙って消える)
- [109. 第108ラウンド（2026-11-29）: `three-element diff` は属性の中身も関係の種も見ておらず、コメントが「見ている」と嘘をついている](#109-第108ラウンド2026-11-29-three-element-diff-は属性の中身も関係の種も見ておらずコメントが見ていると嘘をついている)
- [110. 第109ラウンド（2026-11-29）: `three-element diff` が属性の中身と関係の種を検出するようになった](#110-第109ラウンド2026-11-29-three-element-diff-が属性の中身と関係の種を検出するようになった)
- [111. 第110ラウンド（2026-11-29）: `three-element-diagram` の既定タイトルが文字化けしたまま出荷され、テストが誰も見ていない](#111-第110ラウンド2026-11-29-three-element-diagram-の既定タイトルが文字化けしたまま出荷されテストが誰も見ていない)
- [112. 第111ラウンド（2026-12-01）: 演算子の行集合例の `presence` セルは、#6221 で既にセル位置へ拒否されていた](#112-第111ラウンド2026-12-01-演算子の行集合例の-presence-セルは6221-で既にセル位置へ拒否されていた)
- [113. 第112ラウンド（2026-12-01）: `knowledge-review-handoff` の stdout を `knowledge-review-disclose` がそのまま読めるようになった](#113-第112ラウンド2026-12-01-knowledge-review-handoff-の-stdout-を-knowledge-review-disclose-がそのまま読めるようになった)
- [114. 第113ラウンド（2026-12-01）: plugin-lock の失敗・別schema・別mode・trailing envelope を lock として受理する問題を直した](#114-第113ラウンド2026-12-01-plugin-lock-の失敗別schema別modetrailing-envelope-を-lock-として受理する問題を直した)
- [115. 第114ラウンド（2026-12-01）: status.md が存在しない rea-evidence の candidate mode を案内していた](#115-第114ラウンド2026-12-01-statusmd-が存在しない-rea-evidence-の-candidate-mode-を案内していた)
- [116. 第115ラウンド（2026-12-01）: T1-A D2 に残った stale candidate mode を直し、#6427 を完全解消した](#116-第115ラウンド2026-12-01-t1-a-d2-に残った-stale-candidate-mode-を直し6427-を完全解消した)
- [117. 第116ラウンド（2026-12-02）: 矛盾する内容で宣言された cross-reference が、警告も診断もなく黙って無視される問題を直した](#117-第116ラウンド2026-12-02-矛盾する内容で宣言された-cross-reference-が警告も診断もなく黙って無視される問題を直した)
- [118. 第117ラウンド（2026-12-02）: rea-intake の -output が、自分が読んだ -evidence を無警告で上書きしていた](#118-第117ラウンド2026-12-02-rea-intake-の--output-が自分が読んだ--evidence-を無警告で上書きしていた)
- [119. 第118ラウンド（2026-12-02）: model locate / model search の制限・診断・網羅性の主張を実CLIで検証した](#119-第118ラウンド2026-12-02-model-locate--model-search-の制限診断網羅性の主張を実cliで検証した)
- [120. 第119ラウンド（2026-12-02）: tei scenario とその5 action すべてで -h / --help が動かなかった](#120-第119ラウンド2026-12-02-tei-scenario-とその5-action-すべてで--h----help-が動かなかった)
- [121. 第120ラウンド（2026-12-02）: business-procedure が出荷 fixture を誤ったコードで拒否していた](#121-第120ラウンド2026-12-02-business-procedure-が出荷-fixture-を誤ったコードで拒否していた)
- [122. 第121ラウンド（2026-12-02）: workspace-files の「読む/読まない」と manifest digest の主張を実CLIで検証した](#122-第121ラウンド2026-12-02-workspace-files-の読む読まないと-manifest-digest-の主張を実cliで検証した)
- [123. 第122ラウンド（2026-12-02）: knowledge-data-design-candidate-review の閉じた集合・必須フラグ・照合値ピンを実CLIで検証した](#123-第122ラウンド2026-12-02-knowledge-data-design-candidate-review-の閉じた集合必須フラグ照合値ピンを実cliで検証した)
- [124. 第123ラウンド（2026-12-02）: rea-compare が候補集合の schema と effect を1文で拒否し、読んだ値も期待値も言わなかった](#124-第123ラウンド2026-12-02-rea-compare-が候補集合の-schema-と-effect-を1文で拒否し読んだ値も期待値も言わなかった)
- [125. 第124ラウンド（2026-12-02）: 未使用の6面（operation-contract・operation-form・consumer-impact・release-graph・solution-release-graph・migration-fingerprint）の必須フラグ・拒否・既知entityを実CLIで検証した](#125-第124ラウンド2026-12-02-未使用の6面operation-contractoperation-formconsumer-impactrelease-graphsolution-release-graphmigration-fingerprintの必須フラグ拒否既知entityを実cliで検証した)
- [126. 第125ラウンド（2026-12-02）: knowledge-review-handoff → knowledge-review-disclose の5つの境界を実CLIで検証した](#126-第125ラウンド2026-12-02-knowledge-review-handoff--knowledge-review-disclose-の5つの境界を実cliで検証した)
- [127. 第126ラウンド（2026-12-02）: 古い引き継ぎは捨てられる（第125ラウンドの私の誤りを正す）](#127-第126ラウンド2026-12-02-古い引き継ぎは捨てられる第125ラウンドの私の誤りを正す)
- [128. 第127ラウンド（2026-12-02）: `recipes` の契約行不足・`stock-ledger` の例一覧不足・`implementationForm` の同名衝突を直した](#128-第127ラウンド2026-12-02-recipes-の契約行不足stock-ledger-の例一覧不足implementationform-の同名衝突を直した)
- [129. 第128ラウンド（2026-12-02）: 入口のヘルプ（`tei -h` / `tei help`）が「unknown command」で返っていた](#129-第128ラウンド2026-12-02-入口のヘルプtei--h--tei-helpがunknown-commandで返っていた)
- [130. 第129ラウンド（2026-12-02）: docs/first-change.md の公開手順を、そのままの形でCLIから試した](#130-第129ラウンド2026-12-02-docsfirst-changemd-の公開手順をそのままの形でcliから試した)
- [131. 第130ラウンド（2026-12-02）: plugin-inventory が宣言済み・未選択・未解決を区別し、影響を狭めることを実CLIで検証した](#131-第130ラウンド2026-12-02-plugin-inventory-が宣言済み未選択未解決を区別し影響を狭めることを実cliで検証した)
- [132. 第131ラウンド（2026-12-02）: knowledge-review-plan は、見つからないsubjectでも計画を返し、その欠落を明示する](#132-第131ラウンド2026-12-02-knowledge-review-plan-は見つからないsubjectでも計画を返しその欠落を明示する)
- [133. 第132ラウンド（2026-12-02）: review-plan の照合値と unresolved が、モデルの validate 失敗を映さない](#133-第132ラウンド2026-12-02-review-plan-の照合値と-unresolved-がモデルの-validate-失敗を映さない)
- [134. 第133ラウンド（2026-12-02）: review-plan がモデルの validate 失敗を unresolved として名指しするようになった](#134-第133ラウンド2026-12-02-review-plan-がモデルの-validate-失敗を-unresolved-として名指しするようになった)
- [136. 第135ラウンド（2026-12-03）: 自分を赤くした2つのチェックは、どちらも main で赤い](#136-第135ラウンド2026-12-03-自分を赤くした2つのチェックはどちらも-main-で赤い)
- [137. 第136ラウンド（2026-12-03）: 「宣言されている」を確かめる試験は「到達できる」を保証しない（変異試験で証明）](#137-第136ラウンド2026-12-03-宣言されているを確かめる試験は到達できるを保証しない変異試験で証明)
- [145. 第145ラウンド（2026-12-04）: 私の PR を長く止めていた main の赤が解消され、7つの PR すべてが緑へ向かった](#145-第145ラウンド2026-12-04-私の-pr-を長く止めていた-main-の赤が解消され7つの-pr-すべてが緑へ向かった)
- [144. 第144ラウンド（2026-12-04）: `three-element validate` が4欄を null で返し、`errorCount: 0` と矛盾する](#144-第144ラウンド2026-12-04-three-element-validate-が4欄を-null-で返しerrorcount-0-と矛盾する)
- [141. 第141ラウンド（2026-12-04）: #6948 の文字化け修復を実測で検証し、直っていない前提の発見を1つ記録した](#141-第141ラウンド2026-12-04-6948-の文字化け修復を実測で検証し直っていない前提の発見を1つ記録した)
- [146. 第146ラウンド（2026-12-04）: 私の8つの PR を赤くしているのは `tei-studio` の未分類の公開メソッドだった](#146-第146ラウンド2026-12-04-私の8つの-pr-を赤くしているのは-tei-studio-の未分類の公開メソッドだった)
- [142. 第142ラウンド（2026-12-04）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった](#142-第142ラウンド2026-12-04-私の3つの-pr-を赤くしているのは6981-が直す6つの定数だけだった)
- [139. 第139ラウンド（2026-12-04）: 同じ欠陥に main も独立に到達し、main の修正の方が強かった](#139-第139ラウンド2026-12-04-同じ欠陥に-main-も独立に到達しmain-の修正の方が強かった)
- [140. 第140ラウンド（2026-12-04）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）](#140-第140ラウンド2026-12-04-封筒で答えるはずという私の前提が誤りだった3つの契約の形)
- [147. 第147ラウンド（2026-12-05）: 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた](#147-第147ラウンド2026-12-05-私が起票した2件70037024がどちらも別の-pr-で解消され私は自分の-pr-を引っ込めた)
- [148. 第148ラウンド（2026-12-05）: 8つの docs PR の conflict を解消し、その途中で「main の版を採ると自分の本文が消える」ことを実測した](#148-第148ラウンド2026-12-05-8つの-docs-pr-の-conflict-を解消しその途中でmain-の版を採ると自分の本文が消えることを実測した)
- [149. 第140ラウンド（記録の要約）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）（2026-12-04、第140ラウンド）](#149-第140ラウンド記録の要約-封筒で答えるはずという私の前提が誤りだった3つの契約の形2026-12-04第140ラウンド)
- [150. 第142ラウンド（記録の要約）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった（2026-12-04、第142ラウンド）](#150-第142ラウンド記録の要約-私の3つの-pr-を赤くしているのは6981-が直す6つの定数だけだった2026-12-04第142ラウンド)
- [151. 第143ラウンド（2026-12-04）: `graph -graph-op degrees` が `-direction` を受けけて応答に書きながら両方向を数える](#151-第143ラウンド2026-12-04-graph--graph-op-degrees-が--direction-を受けけて応答に書きながら両方向を数える)
- [152. 第149ラウンド（2026-12-05）: `view -format bogus` が案内した値を、案内した本人が拒否する](#152-第149ラウンド2026-12-05-view--format-bogus-が案内した値を案内した本人が拒否する)
- [153. 第150ラウンド（2026-12-05）: main が動き続ける前提で自分の記録を載せ直す手順を作り、その手順自体のバグを数で見つけた](#153-第150ラウンド2026-12-05-main-が動き続ける前提で自分の記録を載せ直す手順を作りその手順自体のバグを数で見つけた)
- [154. 第151ラウンド（2026-12-05）: `WORKSPACE_LOAD_FAILED` が Workspace 以外のファイルの open 失敗にも使われている](#154-第151ラウンド2026-12-05-workspace_load_failed-が-workspace-以外のファイルの-open-失敗にも使われている)
- [155. 第152ラウンド（2026-12-05）: `knowledge-*` の6コマンドを初めて総なめし、私の指紋の渡し間違いを実測で正した](#155-第152ラウンド2026-12-05-knowledge--の6コマンドを初めて総なめし私の指紋の渡し間違いを実測で正した)
- [156. 第153ラウンド（2026-12-05）: `trace` と `inspect-rule-dependencies` を初測定し、ページ分割の保存則が成立していることを確かめた](#156-第153ラウンド2026-12-05-trace-と-inspect-rule-dependencies-を初測定しページ分割の保存則が成立していることを確かめた)
- [157. 第154ラウンド（2026-12-05）: docs のみの PR でも最も重い健全性確認が走り、記録を残すたびに待たされる](#157-第154ラウンド2026-12-05-docs-のみの-pr-でも最も重い健全性確認が走り記録を残すたびに待たされる)
- [158. 第155ラウンド（記録の要約）: 計画文書の §146 の重複を除き、main の plan-check を緑へ戻した（2026-12-05、第155ラウンド）](#158-第155ラウンド記録の要約-計画文書の-146-の重複を除きmain-の-plan-check-を緑へ戻した2026-12-05第155ラウンド)
- [159. 第156ラウンド（2026-12-05）: `commands` の広告と `-h` の実体が両方向で一致することを224個のフラグで確かめた](#159-第156ラウンド2026-12-05-commands-の広告と--h-の実体が両方向で一致することを224個のフラグで確かめた)
- [160. 第157ラウンド（2026-12-05）: `validate -json` が失敗時に `"diagnostics": []` を返し、「検査して0件」と「検査が走らなかった」を区別できない](#160-第157ラウンド2026-12-05-validate--json-が失敗時に-diagnostics--を返し検査して0件と検査が走らなかったを区別できない)
- [161. 第158ラウンド（2026-12-05）: 契約は5コマンドの成功応答が `workspace` を持つと書くが、置き場所が揃っていない](#161-第158ラウンド2026-12-05-契約は5コマンドの成功応答が-workspace-を持つと書くが置き場所が揃っていない)
- [162. 第159ラウンド（2026-12-05）: `cmd/tei` の全試験が890秒に達し、パッケージ既定の10分で落ちる](#162-第159ラウンド2026-12-05-cmdtei-の全試験が890秒に達しパッケージ既定の10分で落ちる)
- [163. 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた（2026-12-05、第147ラウンド）](#163-私が起票した2件70037024がどちらも別の-pr-で解消され私は自分の-pr-を引っ込めた2026-12-05第147ラウンド)
- [164. 第160ラウンド（2026-12-05）: 未知フラグの修正と `view -format` の修正が main に入り、統合後に実測で確認した](#164-第160ラウンド2026-12-05-未知フラグの修正と-view--format-の修正が-main-に入り統合後に実測で確認した)
- [165. 第161ラウンド（2026-12-05）: 自分で起票した #7082 を、契約を読み直して取り下げた](#165-第161ラウンド2026-12-05-自分で起票した-7082-を契約を読み直して取り下げた)

## 1. この作業で確かめたこと

「生成AIがTEIを使ってTEI自身の設計を効果的に行えるか」を、次の3段に分けて実測した。

1. **発見**: CLIだけで、対象Workspaceにある設計要素の種類とIDを列挙できるか。
2. **読取りと検証**: 選んだ要素の意味、宣言済みの参照、Source上の位置、検証診断を、同じ版の範囲で機械可読に取得できるか。
3. **戻りと引継ぎ**: 得た結果から元の定義へ戻り、別のコマンド（または別セッション）の結果と同一版かを照合できるか。

「設計を行う」は、意味の受理・変更権限・本番配備を含まない。既存の設計記述を読み、整合を確かめ、根拠から元定義へ戻る範囲に限定した（[#3149](https://github.com/hat47x/tei-platform/issues/3149)）。

実測は、`origin/main` の祖先 `0b9c14a836eac0746339c7133f494452cfe56b33` から作った単一の実行物（SHA-256 `bf6930a047cf94f276fb63b082bf71599986d71f1a5c53804105c04aa0021cfd`）で行った。ビルドと実行はWSL2 Ubuntu 22.04.5、Go `1.27.3 linux/amd64` の環境である。

## 2. 結論の要約

- **発見・読取り・検証の主要な経路は成立した。** `commands` → `model catalog` → `inspect` → `trace` → `validate -json` を同じ実行物で連続実行し、各段の終了コードと`ok`、`diagnostics`、照合値を別々に取得できた。`validate`・`model catalog`・`inspect`・`trace`の`worldFingerprint`は同一Workspaceで一致した。
- **「設計を扱う」ための不足は、主に4点に集まる。** 対象の種類の非対称、Workspace同一性の欠落、版の値の名前と置き場所の不統一、設計文書（Markdown）が意味として読まれないこと。
- **副作用の宣言と実挙動が一致しない箇所がある。** `commands`は`view`を`effect: read-only`と広告するが、`-execute`に`-operation-log`や`-lifecycle-state`を付けると作業ディレクトリへファイルを書く。
- 検出した課題は10件。うち D-1・D-2・D-4〜D-8 は #3180〜#3186 として起票済み。D-3・D-10 は [#2354](https://github.com/hat47x/tei-platform/issues/2354)（Closed）・[#2824](https://github.com/hat47x/tei-platform/issues/2824)・[#2822](https://github.com/hat47x/tei-platform/issues/2822) の範囲、D-9 は [#2619](https://github.com/hat47x/tei-platform/issues/2619)・[#2621](https://github.com/hat47x/tei-platform/issues/2621) の設計範囲として、新規Issueを作らない。重複確認と分割先は§4、次の作業は§6にある。

## 3. 検出課題（一覧）

| ID | 課題 | 区分 | 重複確認 |
| --- | --- | --- | --- |
| D-1 | `trace`が`semantic-candidate-key`を扱えず、未知kindと同じ符号で失敗する | CLI契約 / 種類の非対称 | 該当Issueなし（`#1165`はClosed） |
| D-2 | Workspaceの名前とmanifestの照合値が、どのCLI応答にも出ない | CLI契約 / 同一性 | 該当Issueなし（`#2823`はsources診断で別） |
| D-3 | 「版」を表す値の名前と置き場所がコマンドごとに違う | CLI契約 / 版の統一 | `#2354`（Closed）の残範囲。`#2824`と関連 |
| D-4 | `view`が`effect: read-only`を広告しつつ、`-execute`の記録系flagでファイルを書く | CLI契約 / 作用の宣言 | 該当Issueなし（`#2998`は`committed`の意味で別） |
| D-5 | `plugin-lock`のenvelopeをそのまま`-plugin-lock`へ渡すと失敗する（round-trip不成立） | CLI契約 / 引数の受理 | 該当Issueなし |
| D-6 | 同じ入力不正でも、`plugin-runtime-plan`は1、`plugin-resolve`は2を返す | CLI契約 / 終了コード | 該当Issueなし |
| D-7 | `-h`が3コマンドで`INVALID_ARGUMENT`（終了コード2）になる | CLI契約 / 発見性 | `#2824`と近いが対象が異なる |
| D-8 | `knowledge-qualify`の要件JSONの形がGoの構造体にしかなく、例も文書も無い | 文書 / 入力契約 | 該当Issueなし |
| D-9 | 設計文書（`docs/`・`plan/`）をWorkspaceにしても、CLIは管理ファイルとしてしか扱わない | 設計支援の不足 | `#2619`・`#2621`（Markdown設計）と関連、別課題 |
| D-10 | 出力の形の不統一（`diagnostics[]`の二重構造、`result`の配列、`model catalog`の標準定義混在） | CLI契約 / 形の統一 | `#2822`（`declarationCounts`）・`#2824`と関連 |

---

### D-1 `trace`が扱えない種類を、未知kindと同じ符号で返す

**再現手順**

```bash
tei model catalog -workspace examples/xtea-lowcode           # semantic-candidate-key: sales.order.order_identity が indexed
tei inspect -workspace examples/xtea-lowcode \
  -subject-kind semantic-candidate-key -subject-id sales.order.order_identity    # 終了コード0
tei trace -workspace examples/xtea-lowcode -scope dogfood \
  -subject-kind semantic-candidate-key -subject-id sales.order.order_identity -direction both -mode summary
```

**観測**

- `inspect`は`ok:true`で候補キーの定義を返す（生データ`cli-inspect-candidate-key.json`）。
- `trace`は終了コード1、`error.code=SUBJECT_NOT_FOUND`、`message="subject does not exist in typed graph"`（`cli-trace-candidate-key-not-found.json`）。
- 存在しない種類`not-a-kind`でも、`trace`の応答は**バイト単位で同一**だった（`cli-trace-unknown-kind.json`。`cmp`で一致）。
- 一方`inspect`は未知kindに対して`UNSUPPORTED_SUBJECT_KIND`・終了コード2を返す（`cli-failure-inspect-unsupported-kind.json`）。
- 種類ごとの突合（`cli-kind-matrix.json`）では、19種類のうち`examples/xtea-lowcode`の`semantic-candidate-key`だけが`inspect=ok`・`trace=SUBJECT_NOT_FOUND`になった。

**期待との差**

CLI利用者が「この対象には宣言済みの参照が無い」と「この種類は参照探索の対象外」を区別できない。前者は結果の範囲、後者は機能の非対応であり、次の行動が変わる（前者は Source を読む、後者は別の入口を探すか未対応として報告する）。

**影響**

生成AIが「参照が無い」と結論づけると、実際には未対応なだけの関係を「無関係」と報告する危険がある。`#2605`のSkill手順も`trace`の結果範囲を「宣言済みの直接参照」に限定しているが、種類ごとの非対応は明記していない。

**候補の修正**

1. `trace`でも未知kindを`UNSUPPORTED_SUBJECT_KIND`（終了コード2）として返し、`SUBJECT_NOT_FOUND`（1）と区別する。
2. `derivedbridge`が投影しない種類（`semantic-candidate-key`・`semantic-functional-dependency`）を、応答に`unprojectedKind`などの欄で明示する。第二の正本を作らず、既存の`authorityLimits`と同じ形の注記で足りるかを含めて判断する。

**対応（2026-11-07）**

候補1を [PR #3208](https://github.com/hat47x/tei-platform/pull/3208) で実装した。`trace`は世界を読む前に投影範囲を確かめ、対象外なら`UNSUPPORTED_SUBJECT_KIND`（終了コード2）を返す。投影する種類で識別子が存在しない場合は`SUBJECT_NOT_FOUND`（終了コード1）のままである。続けて、投影範囲の一覧を`derivedbridge.SupportsSubjectKind`へ寄せ、`derivedbridge`の投影結果と一致することを検査する試験を加えた。候補2の`unprojectedKind`欄は、失敗時に符号で示せるため追加していない。追跡は[#3180](https://github.com/hat47x/tei-platform/issues/3180)。

---

### D-2 Workspaceの名前とmanifestの照合値が応答に出ない

**再現手順**

```bash
tei model catalog -workspace reference/workspace      # workspace: tei_reference
tei model catalog -workspace examples/xtea-lowcode    # workspace: xtea_lowcode
tei inspect -workspace reference/workspace -subject-kind semantic-data -subject-id sales.order
tei inspect -workspace examples/xtea-lowcode -subject-kind semantic-data -subject-id sales.order
```

**観測**

- 2つのWorkspaceはどちらも`sales.order`を宣言するが、意味は異なる（`cli-inspect-sales-order.json`と`cli-inspect-sales-order-xtea-lowcode.json`の`worldFingerprint`は`sha256:c92de09f…`と`sha256:8930145c…`）。
- どちらの応答にも`workspace:`の名前（`tei_reference`／`xtea_lowcode`）は現れない。`tei.workspace.yaml`は`workspace-files`の`managedFiles`にも載らない（`cli-workspace-files-reference.json`の54件は`.tei`51・`.sql`2・`.md`1で、manifestは含まない）。
- `internal/workspace`の`Result`は`ManifestIdentity()`（パスとSHA-256。`loader.go`）を持つが、CLI応答には出ない。`workspace-files`の`result`は`managedFiles`と`sourceRootFindings`だけで、`source-index`の`result`は`artifacts`と`references`だけである（`cli-workspace-files-reference.json`・`cli-source-index-first-workspace.json`）。

**期待との差**

同じCanonical IDを複数のWorkspaceで扱うとき、応答だけではどのWorkspaceの結果か示せない。`worldFingerprint`は内容の同一性を示すが、Workspaceの識別子ではない。Skillの手順（`#2605`）は「対象Workspace/Source改訂」を作業結果に含めるよう求めているが、CLIの応答からは取れない。

**影響**

生成AIが複数のWorkspaceを1セッションで扱う場合、結果の混在を防ぐには呼出し側がパスを別に記録する必要がある。パスの表記揺れ（相対／絶対、シンボリックリンク）を吸収した「作業領域の識別子」はCLIから得られない。

**候補の修正**

`model catalog`・`inspect`・`trace`・`validate`の応答に、manifestの`workspace`名と`formatVersion`、manifest自体のSHA-256を載せる。既存の「新しい欄を足すのは互換な変更」の規則（`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`§5）の範囲で足せるか、`v1`を要するかを判断する。

**対応（2026-11-07）**

互換な変更として足した。`workspace-files`も含む5コマンドの成功応答が`workspace`（`name`・`formatVersion`・`manifest.sha256`）を持つ。`internal/workspace`に`WorkspaceIdentity`と`Result.Identity()`を置き、manifestの`workspace:`を`name`として読む（`tei.workspace.tei`の旧形式も同じ）。`workspace:`が無いmanifestは従来どおり読み込み、`name`は空にする（パスから名前を作らない）。重複した`workspace:`行は拒否する。追跡は[#3181](https://github.com/hat47x/tei-platform/issues/3181)。

---

### D-3 「版」を表す値の名前と置き場所がコマンドごとに違う

**観測**

| コマンド | 版を表す欄 | 置き場所 | 値の意味 |
| --- | --- | --- | --- |
| `validate -json` | `worldFingerprint`・`sourceIndexFingerprint`・`declarationCounts` | 応答の最上位 | 正規化モデルと入力元索引 |
| `model catalog` | `worldFingerprint`・`sourceIndexFingerprint`・`modelRevision`・`declarationCounts` | `result`の下 | 同上＋管理対象Sourceの版 |
| `inspect` | `worldFingerprint`・`sourceIndexFingerprint` | `result`の下 | 同上 |
| `trace` | `worldFingerprint`・`sourceIndexFingerprint`・`snapshotFingerprint` | `result`の下（`snapshotFingerprint`はさらに`trace`の下にも同名で存在） | 同上＋継続用トークン |
| `view -format json` | `semanticFingerprint`のみ | `result`の下 | **使用する名前空間だけ**の意味 |
| `workspace-files`・`source-index` | なし | — | ファイル／索引の内容のみ |

**観測の補足**

- `view`の`semanticFingerprint`は`sha256:f6c4cf29…`、同じWorkspaceの`worldFingerprint`は`sha256:c92de09f…`で**異なる**（`cli-view-application.json`と`cli-model-catalog-reference.json`）。
- `trace`は`result.snapshotFingerprint`と`result.trace.snapshotFingerprint`の2つを持ち、片方は継続トークン、片方は関係図の識別子である（`getting-started.md`はこの区別を説明している）。

- 2026-11-09（#3625）: 内側の`result.trace.snapshotFingerprint`を`result.trace.graphFingerprint`へ改名し、旧名は1 cycleのaliasとして同値を残す。継続ページには`nextOffset`の隣へ`result.trace.continuation.fingerprint`（外側と同値）と`field`を足し、どの値を`-expected-fingerprint`へ渡すかを応答の中だけで判別できるようにした。- 意味の版を`semanticFingerprint`、世界全体を`worldFingerprint`と呼び分けているが、名前だけでは「どちらが正規化モデルか」は分からない。

**期待との差**

同じ「版」でも、比べてよい相手が異なる。`view`の値と`model catalog`の値をそのまま比較すると不一致になるが、これは内容の変化ではなく**範囲の違い**である。名前が似ているため、生成AIは同一の版と誤認しやすい。

**影響**

`#2605`のSkillは「結果ごとの`worldFingerprint`と`sourceIndexFingerprint`を比較する」と書いているが、`view`にはそのどちらも無い。`view`を経由した結果は版の照合ができない。

**候補の修正**

1. `view`にも`worldFingerprint`・`sourceIndexFingerprint`を足し、`semanticFingerprint`は範囲を名前で示す（例：`semanticUsesFingerprint`）。
2. 置き場所を最上位へ揃えるか、`result`の下へ揃えるかを決め、`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`§5の「版を上げる変更」に該当するか判断する。

関連: [#2354](https://github.com/hat47x/tei-platform/issues/2354)（Closed。schemaVersionと失敗時形式）、`#2824`（Open。discovery広告と文書）。

---

### D-4 `view`が`effect: read-only`を広告しつつ、`-execute`でファイルを書く

**再現手順**

```bash
tei view -workspace reference/workspace -application order_entry \
  -pattern order_entry.submit_order -command sales.order.submit \
  -input order=sales.order -execute -operation-log /tmp/tei-dogfood-out/op.jsonl
ls -l /tmp/tei-dogfood-out/op.jsonl

tei view -workspace reference/workspace -application order_entry \
  -pattern order_entry.submit_order -command sales.order.submit \
  -input order=sales.order -execute \
  -lifecycle-state /tmp/tei-dogfood-out/state.db -lifecycle-command submit \
  -lifecycle-owner owner1 -lifecycle-generation 1
ls -l /tmp/tei-dogfood-out/state.db
```

**観測**

- `commands`は`view`を`"effect": "read-only"`と広告する（`cli-commands.json`）。
- `-execute`の応答は`committed: true`・`persisted: false`・`persistence: "not-applicable"`・`durability: "none"`、終了コード0（`cli-view-execute.json`）。
- 同じ呼出しに`-operation-log`を付けると`op.jsonl`（215バイト）が作られる。`-lifecycle-state`を付けると`state.db`（12,288バイト）が作られる（`cli-view-execute-operation-log.txt`・`cli-view-execute-lifecycle-state.txt`）。
- CLIの`optional`欄は`-input and -execute with -command`、`-operation-log with -execute`などと記し、`-execute`が特有の作用を持つことを示している。

**期待との差**

`effect: read-only`は「正本を書き換えない」ことを示すが、作業ディレクトリへのファイル書込みは「外部から見える作用」である。`commands`の`effect`欄には「正本を書き換えない」と「どこにも書かない」のどちらかを選ぶ基準が無く、読み手は`read-only`を後者と受け取りやすい。

**影響**

生成AIが`commands`の一覧だけから安全な操作を選ぶと、`-execute`付きの呼出しで意図しないファイルを作る。実際の書込み先はflagで指定するため無制限ではなく、指定しなければ書かない。それでも、宣言と作用の対応は呼出し側が引数を読んで判断する必要がある。

**候補の修正**

1. `commands`の`effect`を、`read-only`／`read-only-with-named-output`（出力先を明示しないと書かない）／`write`のように分け、`view`を2番目にする。既存の`#2824`の`jsonContract`と同じく、entryに小さな欄を足す方向。
2. または、`-execute`を含む呼出しを別entry（例：`view execute`）として広告し、`effect`を分ける。

`AGENTS.md`のA2（隔離ブランチでの変更）の範囲で実装候補を出せるが、`effect`の語彙はCLIの契約なので、決めるのはOwner判断とする。

関連: [#2998](https://github.com/hat47x/tei-platform/issues/2998)（`committed`の意味）、`#2824`（discoveryの広告）。

---

### D-5 `plugin-lock`のenvelopeをそのまま`-plugin-lock`へ渡せない

**再現手順**

```bash
tei plugin-lock -workspace reference/workspace > /tmp/lock-envelope.json
tei plugin-runtime-plan -workspace reference/workspace -environment development \
  -plugin-lock /tmp/lock-envelope.json          # 終了コード1
# 内側の result を保存して渡す
python3 -c 'import json,sys; r=json.load(sys.stdin); json.dump(r["result"],open("/tmp/lock-inner.json","w"))' < /tmp/lock-envelope.json
tei plugin-runtime-plan -workspace reference/workspace -environment development \
  -plugin-lock /tmp/lock-inner.json             # 終了コード0
```

**観測**

- envelopeを渡すと`PLUGIN_RUNTIME_PLAN_FAILED`／`unsupported plugin lock format 0`（`cli-plugin-runtime-plan-envelope-error.json`）。
- 内側の`result`を渡すと成功（`cli-plugin-runtime-plan-inner-lock.json`）。
- `plugin-resolve`でも同じ差（envelopeは`PLUGIN_RESOLVE_FAILED`・終了コード2、内側は成功）。
- `getting-started.md`§5は`python3 -c`で`result`を取り出す手順を書いており、**実装の挙動を説明している**。ただしCLI自身の出力をCLI自身が読めない点は残る。

**期待との差**

同じツールの出力を次の呼出しの入力に使えない。生成AIが「lockを作る→計画を立てる」を連続実行するとき、外部の`python3`に依存する。`getting-started.md`はこの依存を明記しているが、`-plugin-lock`がenvelopeも受理できるか、専用の`-plugin-lock-out`を持つかは未決である。

**影響**

パイプラインの途中に別言語の処理が入る。`jq`や`python3`が無い環境では、`plugin-lock`の出力をそのまま使えない。

**候補の修正**

`-plugin-lock`がenvelopeと内側の両方を受け付ける（`formatVersion`の有無で判別する）。互換な変更として足せるか、`plugin-lock`の出力を内側だけにする（envelopeをやめる）かのどちらかを選ぶ。後者は`#2354`の決定を覆すためOwner判断が要る。

---

### D-6 同じ入力不正で、`plugin-runtime-plan`は1、`plugin-resolve`は2を返す

**観測**

同じ`unsupported plugin lock format 0`に対して、`plugin-runtime-plan`は終了コード1、`plugin-resolve`は終了コード2（`cli-plugin-runtime-plan-envelope-error.json`・`cli-plugin-resolve-envelope-error.json`）。

**期待との差**

`getting-started.md`は「0が成功、1が検証不成立、2が入力・読込みなどの実行失敗」と定める。同じ「入力の不正」が両方に当たり得るが、コマンドごとに解釈が違う。

**影響**

生成AIが終了コードだけで再試行の可否を決めると、同じ原因で違う判断をする。`error.code`を読めば区別できるが、終了コードはパイプラインの分岐に使われやすい。

**候補の修正**

入力の不正（lock形式の非対応）を、両コマンドで同じ終了コードに揃える。どちらへ揃えるかは`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`§7の決定案（D案）と合わせて決める。

---

### D-7 `-h`が3コマンドで`INVALID_ARGUMENT`（終了コード2）になる

**観測**

`inspect -h`・`view -h`・`knowledge-qualify -h`はいずれも`{"ok":false,"error":{"code":"INVALID_ARGUMENT","message":"flag: help requested"}}`、終了コード2（`cli-help-inspect.json`・`cli-help-view.json`・`cli-help-knowledge-qualify.json`）。

**期待との差**

利用者が引数を調べる最も自然な操作が「エラー」として返る。`commands`の`required`／`optional`は文字列の配列で、型・既定値・許容値は載っていない。`inspect`の`-subject-kind`が12種類のどれか、といった情報は`getting-started.md`の本文にしかない。

**影響**

生成AIは`getting-started.md`を読むか、誤った引数を試して符号を得るしかない。前者は文書と実装のずれ（`#2824`）に弱く、後者はムダな呼出しを増やす。

**候補の修正**

1. `-h`を成功（終了コード0、標準出力へusage）にする。
2. `commands`のentryに、引数の型・許容値（`subjectKind`の列挙など）を足す。`#2824`の`schemaVersion`追加と同じ方向。

---

### D-8 `knowledge-qualify`の要件JSONの形が、コードにしかない

**観測**

- `{}`を渡すと`KNOWLEDGE_BUILD_FAILED`／`qualification expectedKind is required`、終了コード2（`cli-knowledge-qualify-empty-requirements.json`）。
- `{"requirements":[…]}`を渡すと`json: unknown field "requirements"`、終了コード2（`cli-knowledge-qualify-unknown-field.json`）。
- 正しい形は`internal/knowledgecontext/qualification.go`の`QualificationRequirements`構造体にある（`expectedKind`必須、`application`は`expectedKind=application-pattern`のときだけ、`dependencies`は`relation`・`kind`・`id`が必要）。
- リポジトリ内に要件JSONの例ファイルは無い。`docs/business-system-design-reading-guide.md`は`-qualification-requirements <requirements.json>`とだけ書く。

**期待との差**

生成AIが`knowledge-qualify`・`knowledge-review-handoff`を使うには、Goのソースを読むか、失敗のメッセージから形を推測するしかない。`unknown field`の拒否は厳密で良いが、正解の形を示す経路が無い。

**影響**

未知の入力形式に対する試行錯誤が増える。`#2605`のSkillは`knowledge-*`を扱っていないため、この経路の手順も未整備である。

**候補の修正**

1. 要件JSONの最小例を`docs/`または`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md`へ置く。
2. `-h`（D-7）か`commands`のentryに、要件ファイルの必須欄を示す。

---

### D-9 設計文書（`docs/`・`plan/`）をWorkspaceにしても、CLIは管理ファイルとしてしか扱わない

**再現手順**

```bash
mkdir -p /tmp/md-ws/docs /tmp/md-ws/plan
printf 'workspace: docs_probe\nformatVersion: 1\nsources:\n  - docs\n  - plan\n' > /tmp/md-ws/tei.workspace.yaml
cp docs/overview.md /tmp/md-ws/docs/
cp plan/design/CLI_FIRST_INTERFACE_DESIGN.md /tmp/md-ws/plan/
tei validate -workspace /tmp/md-ws -json       # ok:true、WORKSPACE_DECLARES_NO_MODEL_ELEMENTS（warning）
tei workspace-files -workspace /tmp/md-ws      # 全件 readByLoader:false、sourceRootFindings warning
tei world -workspace /tmp/md-ws                # 標準定義だけ
```

**観測**

- `validate`は`ok:true`・終了コード0。`diagnostics`に`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`（warning）を1件返し、`sourceRootFindings`に`docs`と`plan`の2件のwarning（「Loaderが解釈しないroot」）を返す（`cli-validate-markdown-workspace.json`）。
- `workspace-files`は`readByLoader:false`と`sourceRootFindings`のwarningを返す（`cli-workspace-files-markdown-workspace.json`）。
- `world`は標準定義（`std`）だけを返す（`cli-world-markdown-workspace.json`）。

**期待との差**

TEI自身の設計は、`docs/`と`plan/`のMarkdownで書かれている。この実測の題材B（`cmd/tei/cli_contract.go`・`docs/getting-started.md`・実装の三者照合）は、まさにこの本文をCLIで扱えないことを示した。CLIから見えるのは「管理対象だが読まれないファイル」である。

**影響**

「TEIがTEI自身の設計を扱えるか」という問いに対して、現状の答えは**Markdownは対象外**である。生成AIは`grep`と`read`で本文を読み、CLIは`.tei`の意味だけを扱う。この分担自体は設計判断として妥当だが、CLIの応答からは「何が読まれていないか」しか分からない。

**候補の修正**

- 即時の修正候補ではなく、設計判断の対象。`#2619`（Everything is Data：Markdown設計の横断統合）と`#2621`（Markdown設計・表形式テスト・Authoring契約）が扱う範囲である。本記録では、**現状の到達点と不足を明示する**に留める。
- 小さな改善として、`validate`が`readByLoader:false`のファイル数（ここでは2件）を警告に含める案がある。現状はroot単位のwarning（`docs`・`plan`）だけでは、管理対象のうち何件が読まれていないかを応答だけから数えられない。ただし`#2823`（sources診断）の範囲と重なる。

---

### D-10 出力の形の不統一

**観測**

| 箇所 | 観測 | 生データ |
| --- | --- | --- |
| `validate`の`diagnostics[]` | 要素が`{"diagnostic":{…}}`の二重構造 | `cli-validate-xtea-lowcode.json` |
| `validate`の`proposals[]` | 要素が平坦（`code`・`severity`・`diagnostic`・`accepted`・`revision`） | 同上 |
| `requirements`の`result` | 配列（`result: []`） | `cli-requirements-reference.json` |
| `model catalog`の`entries` | 標準定義の型12件を含む（`declarationCounts.types=0`のWorkspaceでも`semantic-type`のentryがある） | `cli-model-catalog-xtea-lowcode.json` |
| `view`の`result.schemaVersion`と`result.plan.schemaVersion` | 同じ値`tei.applicationview/v0`が2箇所 | `cli-view-execute.json` |
| `commands`のentry | 9件が`modes`を広告するが、`identity`を持つentryは0件（main相当の再確認） | `cli-main-recheck-commands.json` |

**期待との差**

同じ「診断の一覧」が2つの形で出る。`diagnostics`は機械処理が前提で、`proposals`は受理候補の表示用と役割が違うが、名前からは分からない。`model catalog`の`entries`は「宣言の一覧」と「読める対象の一覧」を兼ねており、`declarationCounts`と件数が一致しない（`#2822`が扱う）。

**影響**

生成AIが`entries`を「このWorkspaceの宣言」と数えると過大になる。`sourceStatus: not-indexed`で判別できるが、`declarationCounts`と突き合わせる必要がある。

**候補の修正**

- `diagnostics`の二重構造は`v0`の既存形であり、変えるなら`v1`が要る（`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`§5）。`#2354`の決定を待つ。
- `model catalog`の`entries`に`origin: declared｜prelude`のような欄を足し、標準定義を機械的に除外できるようにする。`#2822`と重なるため、同Issueへ追記するのが適切。

**対応（2026-11-08）**

- `model catalog`の`entries`は`prelude: true`で標準意味型（`std`）を印付けする形にした（PR #3404、merge `6a51aeedd`）。`declarationCounts.total`と併用し、`entries`の側からも宣言と標準定義を区別できる。
- `requirements`の`result`が配列であることは、`tei commands`のentryに`resultShape: "array"`を足して発見可能にした（PR #3370、merge `a46e421e3`）。省略した他のコマンドは「object保証」ではなく未宣言と契約文書に明記した。
- `validate`の`diagnostics[]`は、要素が`diagnostic`を持つ入れ子の形を`v0`の契約として維持する。`proposals[]`が平坦なのは、位置情報を持つ`diagnostics[]`と役割が違うためで、平坦化は既存の読み手の解釈を変える`v1`の判断に残した（`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`§4・`cmd/tei/cli_validation_test.go`）。
- 追跡は[#3347](https://github.com/hat47x/tei-platform/issues/3347)（Closed）。形の統一をv0のまま進めるかv1を新設するかは、未決の設計判断として残る。

### 3.11 マージ後main相当での再確認（2026-11-07 追記）

`origin/main`（`70089048e`）を取り込んだ作業ツリーから別の実行物（SHA-256 `fe52894ab9a092c896125b834aa101b81cc0c2097c1e97f0037b805626a99c70`、`vcsRevision: 6d215d328…`、`vcsModified: true`）を作り、D-1〜D-5・D-7〜D-9を再確認した。詳細は[実測記録](../evidence/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11-07/README.md)の§2.10にある。

| 課題 | 再確認の結果 |
| --- | --- |
| D-1 | 同じ。候補キーと未知kindの`trace`応答は`SUBJECT_NOT_FOUND`・終了コード1で、バイト単位でも同一 |
| D-2 | 同じ。`model catalog`・`inspect`・`validate`・`workspace-files`・`source-index`に`workspace`／`manifest`の欄が無い |
| D-3 | 同じ。`view -format json`の`result`に`worldFingerprint`・`sourceIndexFingerprint`が無く、`semanticFingerprint`は`sha256:f6c4cf29…`のまま |
| D-4 | 同じ。`view -execute -operation-log`は`op.jsonl`（215バイト）を書く。テキスト出力に`authorization: reference-allow-all`の行が加わった |
| D-5 | 同じ。envelopeは終了コード1、内側の`result`は終了コード0 |
| D-6 | 未確認（再確認では`plugin-resolve`との終了コード差を測っていない） |
| D-7 | 同じ。`inspect -h`は`INVALID_ARGUMENT`・終了コード2 |
| D-8 | 同じ。要件JSONの`{}`は`qualification expectedKind is required` |
| D-9 | 同じ。Markdown Workspaceは`ok:true`・`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`・`sourceRootFindings`2件 |

`commands`は19件のままで、`world`だけが`schemaVersion`を持たない。9件が`modes`を広告するようになっている（`#2824`の追加）。**D-3・D-10の一部（`commands`の広告）は`main`で進んでいる**が、`view`の版の欄と`entries`の標準定義混在は変わっていない。

この再確認は`vcsModified: true`の作業ツリーから作った実行物であり、§1の固定実行物の実測と数値を直接比較しない。CI・実DB・実Providerは引き続きNOT RUN。

### 3.12 課題の対応状況（2026-11-08 追記）

D-1・D-2・D-4〜D-8 の対応が `main` に入り、対応する Issue はすべて Closed になった。D-3・D-9・D-10 は 2026-11-08 に #3345〜#3347 として起票され、**いずれも未着手**である。

| 課題 | Issue | 対応（`main` のPR・merge） | 何が変わったか |
| --- | --- | --- | --- |
| D-1 | #3180 Closed | #3208（`55cb15e93`）、#3215（`0d4d41d82`） | `trace` は投影しない種類を `UNSUPPORTED_SUBJECT_KIND`（終了コード2）で返し、`SUBJECT_NOT_FOUND`（1）と区別する。投影範囲は `derivedbridge.SupportsSubjectKind` に一本化し、投影結果との一致を試験で固定した。 |
| D-2 | #3181 Closed | #3247（`1a66959cd`） | `validate -json`・`model catalog`・`inspect`・`trace`・`workspace-files` の成功応答が `workspace`（`name`・`formatVersion`・`manifest.sha256`）を持つ。`tei.workspace.tei` の旧形式も同じ。 |
| D-4 | #3182 Closed | #3333（`b83c8309c`） | `view` の entry に `writeFlags`（`-operation-log`・`-lifecycle-state`）を載せ、実ファイル書込みと照合する。`effect` の語彙は変えていない。 |
| D-5 | #3183 Closed | #3214（`3774f9945`） | `-plugin-lock` が `plugin-lock` の envelope をそのまま受理する。 |
| D-6 | #3184 Closed | #3233（`163b02be9`） | 使えない plugin lock を両コマンドで終了コード2の `INVALID_PLUGIN_LOCK` に揃えた。 |
| D-7 期待1 | #3185 Closed | #3227（`575518c0f`） | `-h` は成功（終了コード0、標準出力へusage）。 |
| D-7 期待2 / D-10の一部 | #3242 Closed | #3307（`6a956e92d`） | `tei commands` の entry が `argumentValues`・`argumentType`・`argumentDefaults` を持ち、実装の受理値と同じ変数を参照する。 |
| D-8 | #3186 Closed | #3323（`03fb618bb`） | `docs/business-system-design-reading-guide.md` に要件JSONの形と既存例を記載し、その例を実際に読む回帰試験を追加した。 |

この表のPR・mergeは、いずれもCI（Repository Healthを含む）の成功と、変更範囲の `go test` を確認して統合した。**意味の受理・実DB・実Provider・本番配備の証拠ではない**。§1の固定実行物による再実測（同じバイナリ digest での比較）はまだ行っていない。次の再実測では、この表の後の `main` から1つの実行物を作り、D-1〜D-8の解消とD-3・D-9・D-10の残存を同じ手順で確かめる。

---

## 4. 重複の確認と分割先

| 課題 | 既存Issueとの関係 | 分割先（2026-11-07 起票済み） |
| --- | --- | --- |
| D-1 | `#1165`（Closed）はtraceの初期実装。種類の非対応は未起票 | [#3180](https://github.com/hat47x/tei-platform/issues/3180)（CLI: traceの未対応kindをSUBJECT_NOT_FOUNDと区別する） |
| D-2 | `#2823`（Open）はsources診断、`#2605`はSkill側の記録 | [#3181](https://github.com/hat47x/tei-platform/issues/3181)（CLI: 応答にWorkspace同一性を含める） |
| D-3 | `#2354`（Closed）の残範囲。`#2824`（Closed）は広告の一致 | [#3345](https://github.com/hat47x/tei-platform/issues/3345) として起票（2026-11-08） |
| D-4 | `#2998`（Open）は`committed`の意味。作用の宣言は未起票 | [#3182](https://github.com/hat47x/tei-platform/issues/3182)（CLI: effectを作用の範囲で分ける） |
| D-5 | 該当なし（`getting-started.md`は回避策を記載済み） | [#3183](https://github.com/hat47x/tei-platform/issues/3183)（CLI: plugin-lockのround-trip） |
| D-6 | 該当なし | [#3184](https://github.com/hat47x/tei-platform/issues/3184)（CLI: 同じlock不正で終了コードが分かれる） |
| D-7 | `#2824`（Open）と近いが対象が異なる | [#3185](https://github.com/hat47x/tei-platform/issues/3185)（CLI: -hと引数契約） |
| D-8 | 該当なし | [#3186](https://github.com/hat47x/tei-platform/issues/3186)（文書: knowledge-qualifyの要件例） |
| D-9 | `#2619`・`#2621`（Open）の設計範囲 | [#3346](https://github.com/hat47x/tei-platform/issues/3346) として起票（2026-11-08） |
| D-10 | `#2822`（Closed）と重なる | [#3347](https://github.com/hat47x/tei-platform/issues/3347) として起票（2026-11-08） |

**分割は 2026-11-07 に完了した。** 本書を `main` へ統合した後（PR #3162、merge commit `6fa253312`）、重複の最終確認をして D-1・D-2・D-4〜D-8 を #3180〜#3186 として起票した。D-3・D-10 は `#2824`・`#2822` の範囲、D-9 は `#2619`・`#2621` の設計範囲として、新規Issueを作らない。各Issueは、本書 §3 の再現手順と `plan/evidence/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11-07/` の生データのパスを引用している。

`#3149` の定めどおり、本記録は横断の実測と転記を持ち、個別の修正は分割したIssueが持つ。

## 5. 設計支援の観点で残った問い

- **発見の粒度**: `commands`はコマンド名と引数の一部を返すが、対象の種類（`subject-kind`の許容値）は返さない。生成AIが「何を inspect できるか」を知るには`model catalog`の結果と文書を突き合わせる必要がある。これはD-7の一部である。
- **「効果的」の測り方**: 本実測は、成功・失敗・未対応の区別が付くことまでを確かめた。設計判断の質（どの要素を読むべきか、どの順で確かめるか）は測っていない。`#2605`のS1a（同一checkout・単一実行物での実測）と同じ範囲に留まる。
- **意味の受理との距離**: 本実測の全呼出しはread-onlyで、`view -execute`だけがローカルファイルを書いた。設計の変更を正本へ戻す経路（Proposal・Shared Acceptance）は試していない。`#3149`の完了条件にも含めていない。

## 6. 次に必要な作業

1. ~~本書と検証記録をブランチへコミットし、`#3149`へ結果を転記する~~（完了。PR #3162、merge commit `6fa253312`。`#3149` への転記は 2026-11-07 のコメント2件）。
2. ~~課題の分割~~（完了。D-1・D-2・D-4〜D-8 を #3180〜#3186 として起票。D-3・D-9・D-10 は #3345〜#3347 として起票）。
3. 修正の採否はOwner判断。本記録は候補と根拠を提示するに留める。#3180〜#3186 のいずれかを着手する場合は、本書 §3 の再現手順と生データから始める。
4. 再実測は、`0b9c14a8…`ではなく修正後の`main`で行い、同じ実行物の識別（SHA-256）を記録する。改行の異なるcheckoutでの照合（`#2399`）と、大規模Workspaceでの完全性（`#1177`）は別途。

## 7. 第2ラウンド（2026-11-08）: 修正後の再実測と MCP の位置づけ

第1ラウンドの起票から修正が進んだため、現行 `main`（`4fd88c2b1`）の単一実行物（SHA-256 `16c9090d…`）で同じ手順を再実行した。生出力は[第2ラウンドの実測記録](../evidence/TEI_DOGFOODING_ROUND2_2026-11-08/README.md)にある。

| 課題 | 現行main | 次に必要なこと |
| --- | --- | --- |
| D-1 `trace` の未対応kind | 解消（`UNSUPPORTED_SUBJECT_KIND`・終了コード2） | なし |
| D-2 Workspace同一性 | 解消（`workspace` 欄） | なし |
| D-3 版の欄の不統一 | 実測時点（`4fd88c2b1`）は残る（`view` は `semanticFingerprint` のみ）。**実測後に #3366（`9bc015876`）で解消**し、現在の main は応答の最上位に `worldFingerprint`・`sourceIndexFingerprint` を返す（#3345 は Closed） | なし（残るのは `semanticFingerprint` の範囲を名前で示すかの設計判断のみ） |
| D-3 版の欄の不統一 | **残る**（`view` は `semanticFingerprint` のみ、`worldFingerprint` を持たない） | `view` の版の欄をどう揃えるかは未決。`#2824`・`#2822` の範囲で扱う |
| D-4 `view` の作用の広告 | 解消（`writeFlags` に `-operation-log`・`-lifecycle-state`） | `effect` の語彙（`read-only-with-named-output` など）の統一は未着手 |
| D-5 `plugin-lock` のround-trip | 解消 | なし |
| D-6 不正lockの終了コード | 解消（間接確認。個別再実行は未実施） | 必要なら個別に再実行する |
| D-7 `-h` | 解消（終了コード0・usage） | なし |
| D-8 要件JSONの例 | 解消（読み案内の表と実例ファイル） | 実例ファイルがパーサを通る回帰試験は未整備（下記） |
| D-9 設計文書が意味として読まれない | **残る**（`readByLoader` 0件、`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`） | `#2619`・`#2621` の設計判断 |
| D-10 出力の形の不統一 | **残る**（`diagnostics[]` の二重構造） | `v1` を要するか、`#2354` の決定に沿うか |

第2ラウンドで新たに分かったこと:

- **MCP 入口は存在しない。** `commands` 19件にMCP関連の名前は無く、GoソースにもMCPサーバー実装は無い。`docs/architecture.md` は「TEI独自の開発用MCPサーバーは必須にしない」「将来追加しても別の正本を作らない」と位置づけている。依頼の範囲が CLI/MCP に広がったが、**実測できたのは CLI 経路だけ**であり、MCP経路は未実装として `NOT RUN` に置く。
- **discovery が引数の許容値と出力flagを広告するようになった。** `commands` の出力は 6,957 バイトから 9,513 バイトへ増え、`argumentValues`・`argumentType`・`argumentDefaults`・`writeFlags` を持つ。生成AIが「何を渡せるか」を文書なしで知る経路ができた。
- **D-3 は実測後に解消した。** #3366 が `view -format json` の応答の最上位へ `worldFingerprint`・`sourceIndexFingerprint` を足し、`result.semanticFingerprint` と並べて3つの値が別物として読めるようになった（#3345 は Closed、`9bc015876`）。実測時点の観測は変えず、追補を[実測記録](../evidence/TEI_DOGFOODING_ROUND2_2026-11-08/README.md) §9に置いた。
- **残るのは D-9 と D-10 の2件。** D-9 はMarkdownを意味として扱うかの設計判断（#3346）、D-10 は `v0` の互換性判断（#3347）を含み、いずれも単一の欄の追加では閉じない。
- **残る3件はいずれも単一の欄の追加では閉じない。** D-3 は版の語彙と置き場所の設計、D-9 はMarkdownを意味として扱うかの設計判断、D-10 は `v0` の互換性判断を含む。

次に必要な作業:

1. D-3・D-9・D-10 は、それぞれの設計判断のIssueで扱う。本記録は現況の観測を渡すだけに留める。
2. `docs/business-system-design-reading-guide.md` が参照する実例ファイルが `QualificationRequirements` として復号できることを、回帰試験で固定する余地がある（第2ラウンドでは未実施）。
3. MCP入口が実装された時点で、同じ手順をMCP経由でも実行し、CLIとの結果一致を確認する。入口が無い現時点では `NOT RUN`。

## 8. MCP経路（2026-11-08）: 参照AdapterでのCLI/MCP一致

依頼の範囲が `CLI/MCP` に広がったが、#3400 のとおり **TEIにMCP入口は無い**。そこで「入口を作る場合に、CLIと同じ結果を返せるか」だけを、参照実装で確かめた。生出力は[MCP経路の実測記録](../evidence/TEI_DOGFOODING_MCP_ROUND_2026-11-08/README.md)にある。

- **参照実装**: [tools/reference-mcp-readonly-adapter](../../tools/reference-mcp-readonly-adapter/README.md)。`internal/operations` の `CatalogWorkspace`・`InspectSubject`・`TraceWorkspace`・`ValidateWorkspace` を呼ぶだけで、第二の正本解釈・知識の保存先・検証規則・権限モデルを持たない。
- **結果**: 同じ Workspace に対して、`model catalog`・`validate`・`inspect`・`trace` の `worldFingerprint`・`sourceIndexFingerprint`・`snapshotFingerprint`・`sourceStatus`・`declarationCounts`・`schemaVersion` が **CLIと一致**した（不一致0件）。未対応の対象種類は `isError: true` と `UNSUPPORTED_SUBJECT_KIND` で返り、成功の空結果にしなかった。
- **境界**: Workspace は起動時に固定し、tool の入力に path を取らない。書込み・受理・配備・付与・実行の tool は無い。認可・開示範囲は Adapter では判定しない。
- **未確認**: 製品のMCP契約、MCPの版ごとの差、実Host・実Harnessからの接続、認可、外部送出、期限・再接続・同時実行。

### 8.1 次の判断

1. **MCP入口を作るか**（#3400）。作る場合の範囲は、この参照実装が扱った4操作（`model catalog`・`inspect`・`trace`・`validate`）に限る案を推す。`commands` の discovery と同じ範囲で、第二の正本を作らない制約をそのまま維持できる。
2. 作らない場合は、外部AIハーネスからはホスト提供のMCP経由で `tei` CLIを起動する経路に限られる（#2509 の実測と同じ形）。その場合は本節の参照実装を製品へは残さない。
3. どちらを選んでも、`docs/architecture.md` の「別の正本を作らない」制約を維持する。

## 9. 第3ラウンド（2026-11-08）: 設計文書の扱いと応答の同一性

第2ラウンドの後に main が進み、読み取りコマンドの応答を横断して調べた。生出力は[応答同一性の実測記録](../evidence/TEI_DOGFOODING_ROUND3_IDENTITY_2026-11-08/README.md)にある。

| 観点 | 実測前（`3b4f5519d`） | 対応 |
| --- | --- | --- |
| D-9 設計文書が意味として読まれない | `docs`／`plan`を`sources`に置くと`readByLoader:false`、`validate`の`diagnostics`は0件、`source-index`の`references`は`null` | **残る**（#3346は設計判断を#2621へ送ってクローズ済み） |
| Workspace同一性の有無 | `view`・`source-index`・`knowledge-context`・`requirements`に`workspace`欄が無い | **#3455として起票し、修正した** |
| 空の一覧の直列化 | `source-index`の`references`が`null` | **#3456として起票し、修正した** |

#3455 と #3456 の修正:

- 読み取りコマンドの応答すべてに`workspace`（`name`・`formatVersion`・`manifest`）を付けた。`-world`ファイルだけを入力した場合は、manifestを読んでいないため値を推測せず省く。
- `internal/sourceindex.Index`の`MarshalJSON`が、空の`artifacts`・`references`を`[]`にする。
- 公開契約の互換性: 既存欄は変えず、欄の追加と「0件を`null`から`[]`へ」の変更だけ。`null`を「欄が無い」と解釈していた読み手には告知が必要（[CLI JSON出力契約](../design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)）。

D-9は残る。CLIは設計文書を索引に載せるが、意味の定義として読まない。変更するなら、Markdownを意味として扱う設計判断（#2621）が前提になる。

## 10. 第4ラウンド（2026-11-09）: 修正後の版での再実測

#3455・#3456 の修正が `main`（`00ead5a98`、PR #3467）に統合された後、同じCLI操作で再測定した。生出力は[第4ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND4_2026-11-09/README.md)にある。

- 読み取りを行う11コマンドの応答すべてが`workspace`（`name`・`formatVersion`・`manifest`）を返した。同一性の無い応答は0件。
- 設計文書Workspaceの`source-index`は、参照0件を`[]`で返した（`artifacts`は2件）。
- `validate`の診断と`sourceRootFindings`は変わらず、D-9（設計文書が意味として読まれない）は残る。

この記録はCLIのread-only観測である。HTTP・MCP・Desktopの各入口の同値性は #3419〜#3421 の担当で、未実行（NOT RUN）のままである。

## 11. 第5ラウンド（2026-11-09）: CLIとMCP参照Adapterの一致と厳密入力

`main` `4f97c86cf` の CLI と `tools/reference-mcp-readonly-adapter` を同じWorkspaceへ向けて実行し、値・失敗・入力検証を比較した。生出力は[第5ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND5_CLI_MCP_2026-11-09/README.md)にある。

- 4操作（`validate`・`model catalog`・`inspect`・`trace`）の成功応答は、キー集合と型の差が0件だった。`SUBJECT_NOT_FOUND`・`UNSUPPORTED_SUBJECT_KIND` もCLIと同じ文字列符号で、MCPは `isError:true` と `ok:false` を併せて返した。
- 基準の版では、**宣言していない引数はMCPだけが無視して成功した**。CLIは `INVALID_ARGUMENT` で拒否する。これを #3575 として起票した。
- 起票のあと、`main` の `b88759643`（#3420 CAPI-2b）が同じ問題を直し、`rejectUnknownArguments` で不正値を `-32602` にすることを確認した。現行 `main` の実行物では未知欄・`workspace`欄・`null`・型不正がすべて拒否され、既存4操作の成功は変わらない。#3575 は重複として閉じる。
- 必須欠落の符号はCLIが `INVALID_SUBJECT`、MCPが `-32602` で、意味層とプロトコル層の対応は #3420 の未決である。値と代表的な失敗は揃ったが、失敗分類の統一は未達。
- `commands` の19件に操作ID・入口の欄は無く、入口ごとの対応はIssueと文書でしか辿れない。#3419 の対応表で扱う。

## 12. 第6ラウンド（2026-11-09）: discoveryの広告と実行の突き合わせ

ADR-0048 §2.6 の「各入口の広告が独立した正本にならないこと」を確かめるため、`tei commands` の19件と MCP `tools/list` の4件を、実際の受理と突き合わせた。生出力は[第6ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND6_DISCOVERY_2026-11-09/README.md)にある。

- 広告した subject-kind 12種（`inspect`）・10種（`trace`）のすべてで、実在しないIDに対する結果が `SUBJECT_NOT_FOUND`（exit 1）、実在するIDでは成功だった。広告と実行の食い違いは検出されなかった。
- フラグの条件（`-offset and -limit (full only)`・`-json (workspace only)`・`-input and -execute with -command`・`at most one of -pattern, -package, -command` など）も、実行時の受理と一致した。`effect` は19件すべて `read-only`、`writeFlags` は `view` のみ。
- 一方で、**CLI の discovery と MCP の `tools/list` を突き合わせる試験は無い**。MCP の tool 宣言は `inputSchema` と `description` だけで、`effect`・`schemaVersion`・`annotations` を持たない。応答版は `dispatch` の文字列リテラルが持つ。
- 実プロセス比較が固定されているのは `validate` の1操作だけ（`validate_parity_test.go`）。`catalog`・`inspect`・`trace` は `operations` の戻り値との比較にとどまる。

新しい欠陥は検出しなかったため起票はしない。広告の突き合わせと4操作の実プロセス比較は、それぞれ #3419（対応表）と #3420 CAPI-2a が既に持つ範囲である。

## 13. 第7ラウンド（2026-11-09）: discoveryの突き合わせ試験を置く

第6ラウンドで「CLI discovery と MCP `tools/list` を比べる試験が無い」と記録した。ADR-0048 §2.6 の「生成または一致試験でずれを検出する」に沿って、最小の回帰試験を追加した。生出力は[第7ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND7_CROSS_SURFACE_2026-11-09/README.md)にある。

- `discovery_parity_test.go` が、実CLIをビルドして `commands` を実行し、4 tool の対応コマンドの存在・`effect` が `read-only`・`writeFlags` が無い・`schemaVersion`・`jsonContract` の5点を突き合わせる。対応付けは文字列変換ではなく表で宣言する。
- 現行 `main` では PASS した。加えて、故意のずれ6種（adapter 側3・CLI 側3）を入れると6件すべて FAIL し、戻すと PASS に戻ることを確認した。両面のどちらを変えても検出できる。
- 突き合わせるのは discovery の一致だけである。`catalog` の namespace 失敗と `validate` の byte 一致は既存の試験が持ち、`inspect`・`trace` の実プロセス比較は #3420 CAPI-2a が持つ。

## 14. 第8ラウンド（2026-11-09）: 空文字列の引数と既定値

ADR-0048 §2.4 の「既定値の適用は共通契約で定める」を、CLI と MCP で確かめた。生出力は[第8ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND8_EMPTY_ARGUMENT_2026-11-09/README.md)にある。

- `direction` と `mode` の値集合は、CLI の `argumentValues` と MCP の `inputSchema.enum` が同じ値を持つ。省略時の既定も両方 `direction=both`・`mode=summary` で一致した。
- 一方、**空文字列を渡すと CLI だけが「未指定」として扱い、既定とは別の値へ落ちた**。`-mode ""` は結果が `mode=full`（rows=4）になり、省略時の `summary`（rows=0）と異なる。MCP は `-32602` で拒否する。
- `-expected-fingerprint ""` は照合を省略するため、呼出し元が「空なら照合しない」つもりでいると、CLI では別Workspaceの結果を継続として使う経路が開く。
- `trace` の3引数（`-direction`・`-mode`・`-expected-fingerprint`）を、フラグを書いたうえで値が空なら `INVALID_ARGUMENT`（exit 2）で拒否するよう修正した。省略時は従来どおり既定を使う。回帰試験は `cmd/tei/cli_trace_empty_argument_test.go`。
- `model catalog -namespace ""` と `inspect -subject-kind ""` は変更していない。前者は「絞り込み無し」の意味があり、後者は「拒否する」点で MCP と同じで符号だけが違う（#3420）。

起票は [#3605](https://github.com/hat47x/tei-platform/issues/3605)。

## 15. 第9ラウンド（2026-11-09）: 空文字列の修正を統合後に再実測

第8ラウンドの修正が `main`（`0067d6a1e`、PR #3607）に統合された後、CLI と MCP の両方から再測定した。生出力は[第9ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND9_EMPTY_ARGUMENT_REMEASURE_2026-11-09/README.md)にある。

- `-mode ""`・`-direction ""`・`-expected-fingerprint ""` は、CLI が `INVALID_ARGUMENT`（exit 2）、MCP が `-32602` で、両方とも拒否する。
- 3引数を省略すると `ok:true`・`mode=summary`。`-mode full` は `mode=full`。省略時の既定は保たれている。
- 残る差は符号だけ（`INVALID_ARGUMENT` と `-32602`）。失敗分類の統一は #3420 の未決で、本ラウンドでは変更していない。

#3605 は解消として扱える。Issue を閉じ、残る分類統一は #3420 に残す。

## 16. 第10ラウンド（2026-11-09）: inspect・trace の実プロセス同値と失敗分類

#3420 CAPI-2a の範囲を実測した。生出力は[第10ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND10_CAPI2A_PARITY_2026-11-09/README.md)にある。

- 8ケースのうち7ケースで、CLI と MCP の成否と `error.code` が一致した（`SUBJECT_NOT_FOUND`・`UNSUPPORTED_SUBJECT_KIND`・`STALE_SNAPSHOT`・`INVALID_ARGUMENT`・`NAMESPACE_NOT_FOUND`）。
- `inspect -workspace /no/such/dir` は MCP では tool 引数で表現できない（起動時に固定する設計）。起動時の `-workspace` が無い／manifest が壊れている場合、MCP は `WORKSPACE_LOAD_FAILED` を返し、CLI と同じ符号だった。差は「いつ分かるか」だけ。
- **必須引数の欠落だけが層の違い**である。CLI は `INVALID_SUBJECT`（exit 2）、MCP は `-32602`。両方拒否するが文字列の符号が揃わない。ADR-0048 §2.3「失敗」の未決。
- `inspect_trace_parity_test.go` を追加し、成功2件・失敗5件の値と符号、成功時の `result` の byte 一致を実プロセスで固定した。符号をわざと変える2種の変異はどちらも検出した。

## 17. 第11・12ラウンド（2026-11-09）: traceの継続トークン

第10ラウンドで「`trace` のページ継続は未検査」と記録した。T06 を実測し、**同じ名前で値の違う `snapshotFingerprint` が2つあり、継続に使えるのは外側だけ**であることを見つけた。生出力は[第11ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND11_TRACE_CONTINUATION_2026-11-09/README.md)と[第12ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND12_CONTINUATION_MAIN_2026-11-09/README.md)にある。

- ページング自体は動く。`-mode full` は全4行、`-limit 2` は2行と `nextOffset: 2`、`-offset 2 -limit 2` は残り2行。`-offset 99` は0行で成功。MCP の `tei_trace` も `limit` を受け同じ結果。
- 同じ入力なら `result.snapshotFingerprint` は安定し、ページを変えても変わらない。
- 修正前は `result.snapshotFingerprint`（作業領域全体）と `result.trace.snapshotFingerprint`（グラフ・規則・対象・方向のみ）が同名で併存し、`nextOffset` は内側にあった。**`nextOffset` の隣の値をそのまま `-expected-fingerprint` に渡すと `STALE_SNAPSHOT` になった。**
- `main` の `e75d599ba`（PR #3633）が同じ問題を解消した。内側を **`graphFingerprint`** に改名して旧名を別名として残し、`result.trace.continuation`（`fingerprint` と `field`）を `nextOffset` の隣に置く。
- 統合後の実測（`main` `5d5d5de6b`）では、`continuation.fingerprint` で継続すると成功し、`graphFingerprint` を渡すと `STALE_SNAPSHOT`。応答の名前と `field` だけで、どちらを使うか分かる。
- 私が書いた重複実装（平坦な `continuationFingerprint`）は採用しなかった。`main` の形が上位互換である。
- `-scope`・`-direction` を変えた場合の拒否、MCP が `continuation` を返すかは未確認。

## 18. 第13ラウンド（2026-11-09）: 設計変更の影響範囲をCLIだけで答えられるか

ここまでは「CLIの応答が正しいか」を測った。このラウンドは**実際の設計作業の問い**を試した。題材は実際の改名（`snapshotFingerprint` → `graphFingerprint`、PR #3633）。生出力は[第13ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND13_DESIGN_IMPACT_2026-11-09/README.md)にある。

| 問い | 結果 |
| --- | --- |
| モデル要素の定義箇所は分かるか | **分かる**。`inspect semantic-data:sales.order` が `semantic/sales/order.tei` を返す |
| リポジトリ全体をWorkspaceにできるか | **できない**。ルートに `tei.workspace.yaml` が無く `-workspace .` は `WORKSPACE_LOAD_FAILED` |
| 設計文書だけをWorkspaceにできるか | **索引には載る**。`source-index` は `artifacts: 3, references: 0` で成功 |
| 設計文書の中の名前を問えるか | **問えない**。`inspect … -subject-id snapshotFingerprint` は `SUBJECT_NOT_FOUND` |
| 改名の影響範囲を挙げられるか | **挙げられない**。どの文書のどの行がその名前を含むかは `grep` が要る |

読み取れること:

- 意味モデル（`.tei` の宣言）については、定義箇所も参照関係もCLIで答えられる。**モデルに対する設計作業はCLIで完結できる。**
- 設計文書（Markdown）については、CLIはファイルとして管理するところまでで、**中の名前を対象にした問いには答えられない**。D-9 の具体的な帰結である。
- リポジトリ全体を1つのWorkspaceにする経路が無いため、横断の問いは入力を作れない。

新しいIssueは作らない。#2619・#2621 の設計範囲であり、D-9 として第1ラウンドから記録している。この実測を D-9 の具体的な証拠として残す。
- 一方、**宣言していない引数はMCPだけが無視して成功する**。CLIは `INVALID_ARGUMENT` で拒否する。入力契約の共通化は未達で、#3467（起票）として扱う。
- 必須欠落の符号はCLIが `INVALID_SUBJECT`、MCPが `-32602` で、意味層とプロトコル層の対応は #3420 の未決である。
- `commands` の19件に操作ID・入口の欄は無く、入口ごとの対応はIssueと文書でしか辿れない。#3419 の対応表で扱う。

## 19. 第14ラウンド（2026-11-09）: knowledge-* 連鎖の端から端まで

第13ラウンドで「モデルに対する設計作業はCLIで完結できる」と分かった。その設計作業でAIが実際に使う `knowledge-*` の連鎖を、1回通した。生出力は[第14ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND14_KNOWLEDGE_CHAIN_2026-11-09/README.md)にある。

| 手順 | 結果 |
| --- | --- |
| `knowledge-context` | `mode=context`・`dataDesign` あり・`authorityLimits` 4件 |
| `knowledge-review-plan` | `mode=plan`・`reviewSequence`・`stopRules` |
| `knowledge-review-handoff` | `mode=handoff`・`qualification` を含む |
| `knowledge-context -disclose source` | `mode=disclosure` |
| `knowledge-qualify` | `status=applicable`・`evidence` 1件 |
| `knowledge-review-disclose` | `status=complete`・4セクション |

- **戻れる**: 古い指紋は `fingerprint mismatch: expected=… current=…` で拒否（exit 1）。別subjectの handoff は `subject mismatch: handoff=… context=…` で拒否（exit 2）。存在しない handoff も exit 2。
- **摩擦は1点**: 要件ファイルの形がCLIの応答から辿れない。`commands` は `-qualification-requirements` の存在だけを広告し、`-h` は "knowledge qualification requirements JSON" としか出さない。私は最初 `{"subject":…}` と書いて `json: unknown field` で止まった。最小形は `{"expectedKind":"semantic-data"}` で、文書（#3186 で追加済み）を読めば分かる。

新しいIssueは作らない。形の例は #3186（Closed）、`commands` にファイル中身のスキーマを載せるかは #3419 の範囲である。

## 20. 第15ラウンド（2026-11-09）: trace -mode full の rows が0件のとき消える

第14ラウンドの連鎖の手前で、`trace` の応答が関係0件のWorkspaceでも機械的に読めるかを確かめた。生出力は[第15ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND15_TRACE_MODE_ROWS_2026-11-09/README.md)にある。

- 関係0件のWorkspaceで `-mode full` を実行すると、`result.trace` に `rows` が**存在しなかった**。`Rows` の `json:"rows,omitempty"` タグの `omitempty` が、nil だけでなく長さ0のスライスも落とすためである。
- `mode=summary` が `rows` を出さないのは契約どおり（全体を数えるだけで行を確保しない）。問題は **`mode=full` の「0件」と「欄が無い」が同じ表現**になることだった。
- 起票は [#3693](https://github.com/hat47x/tei-platform/issues/3693)。#3456（`source-index` の `references`）と同じ種類の欠陥である。
- `main` の `3799997a0` が解消した。`TraceResult` に `MarshalJSON` を足し、`mode=full` では常に `rows` を書き、フィールドを宣言順に明示して文書順序を変えない。
- 私は「`mode=full` かつ0件のときだけ上書きする」実装を書いて動作を確認したが、`main` の形が上位互換なのでコードは持ち込まず、実測記録だけを残した。
- このラウンドで踏んだ落とし穴: 最初に `mode=full` のすべてを上書きする実装にしたところ、埋め込み構造体が `rows` を最後に回し、既存の full 応答のバイト列が変わって `reference-cli-trace-benchmark` の golden が2件 FAIL した。**JSON表現を触る変更は、既存応答のバイト列を変えないことを golden で確かめる必要がある。**

## 21. 第16ラウンド（2026-11-09）: 継続トークンの失効条件

第11ラウンドで「どの値が継続トークンか」を扱い、「`-scope`・`-direction` を変えた場合の拒否」と「MCP が `continuation` を返すか」を未確認として残した。生出力は[第16ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND16_CONTINUATION_EXPIRY_2026-11-09/README.md)にある。

- **Source の変更は種類を問わず失効させる**。コメント1行の追加でも属性の追加でも `STALE_SNAPSHOT`（exit 1）。Source の生バイトが `sourceIndexFingerprint` に入るためで、`plan/design/CLI_FIRST_INTERFACE_DESIGN.md` §159 の「非意味的な原文変更は拒否する」と一致した。
- **選択子の変更も失効させる**。`-scope` を変えると `STALE_SNAPSHOT`、`-direction` を変えると同じく `STALE_SNAPSHOT`。`-mode full` → `summary` は `summary` が `-offset` を受け付けないため `INVALID_ARGUMENT`（exit 2、引数エラーとして正しい）。
- **`summary` ⇄ `full` は相互に許容される**。`summary` のトークンで `mode=full -offset 0 -limit 2` が成功し、逆向きも成功。`mode`・`offset`・`limit` はトークンの対象外である。
- **MCP も同じ**。`continuation.fingerprint` で継続でき、`graphFingerprint` や別 `scope` は `STALE_SNAPSHOT`。CLI と MCP で可否が一致した。

新しい欠陥は検出しなかった。すべて文書に書かれた挙動と一致している。CAPI-2c のうち「参照実装の継続トークン」はここで一区切りとする（World/Source 改版の別故障モードは #3420 に残る）。

## 22. 第17ラウンド（2026-11-09）: 必須引数の不足が3つの符号に分かれていた

第10ラウンドで「必須引数の欠落だけが層の違い」と記録し、#3420 の未決として残していた。全コマンドを並べたところ、**1つの条件が3つの符号**で返っていた。生出力は[第17ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND17_FAILURE_CLASSIFICATION_2026-11-09/README.md)にある。

| 呼出し | 修正前 | 修正後 |
| --- | --- | --- |
| `inspect`（`-workspace`／`-subject-kind`／`-subject-id` のいずれか欠け） | **`INVALID_SUBJECT`** | `INVALID_ARGUMENT` |
| `trace`・`model catalog`・`source-index`・`requirements` | `INVALID_ARGUMENT` | 変わらず |
| `knowledge-context`・`knowledge-qualify`・`knowledge-review-*` | **`KNOWLEDGE_BUILD_FAILED`** | `INVALID_ARGUMENT` |
| `validate`（`-json` 無し） | **JSON を出さない** | 変わらず（text 出力の契約） |

逆向きの不揃いもあった。同じ `inspect` で、`-subject-id` を**書かない**と `INVALID_SUBJECT`、**空文字列**を渡すと `INVALID_ARGUMENT`（#3605）だった。

修正:

- `cmd/tei/cli_argument_error.go` に `argumentError` 型を追加。「呼出し元が引数を間違えた」ことを表す。
- `inspect` の引数ガードを `INVALID_ARGUMENT` へ。`INVALID_SUBJECT` は「subject の値が使えない」（空白のみ・前後空白）に残す。
- `knowledge-*` の「`-flag` が足りない」を `newArgumentError` に変え、`knowledgeFailure` が `INVALID_ARGUMENT` へ写す。知識の構築失敗は `KNOWLEDGE_BUILD_FAILED` のまま。

変えないと決めたもの（試験で固定）: 空白のみの subject は `INVALID_SUBJECT`、実在しない subject は exit 1 の `SUBJECT_NOT_FOUND`、要件ファイルが不正なら `KNOWLEDGE_BUILD_FAILED`、`validate` の text 出力は非JSONのまま。

試験は `cmd/tei/cli_failure_classification_test.go` の3件。既存の `TestCLIProcessJSONContract`・`TestResultEnvelopeCommandsJSONContract` を新しい符号へ更新した。`go test ./cmd/tei -count=1` は ok（121.1s）。

**CLI と MCP の符号の統一（`INVALID_ARGUMENT` ⇔ `-32602`）は未着手**で #3420 に残る。今回揃えたのは CLI 内部の一貫性である。起票は [#3733](https://github.com/hat47x/tei-platform/issues/3733)。

## 23. 第18ラウンド（2026-11-09）: 実装を直したあと文書が古い符号を主張していた

第17ラウンドで「必須引数の不足」を `INVALID_ARGUMENT` に統一した。その変更が同じ規則を説明する他の文書と一致しているかを確かめた。生出力は[第18ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND18_DOC_DRIFT_2026-11-09/README.md)にある。

- `main` `022c85bd9` の挙動は第17ラウンドの意図どおりだった（11コマンドが `INVALID_ARGUMENT`、`INVALID_SUBJECT`・`SUBJECT_NOT_FOUND`・`KNOWLEDGE_BUILD_FAILED` は据え置き）。
- `tools/reference-mcp-readonly-adapter/README.md` の検証一覧が「必須引数の欠落は CLI では `INVALID_SUBJECT`」と**古い符号を主張していた**。コードと試験は `INVALID_ARGUMENT` に変わっており、第17ラウンドで私は試験だけを更新して散文を見落とした。
- 文書を実装に合わせ、`readme_claim_test.go` で**散文の主張を実行可能な試験として固定**した。README を旧記述へ戻す変異と、主張を消す変異のどちらも検出する。
- 並行して出ていた [PR #3755](https://github.com/hat47x/tei-platform/pull/3755) は同じ #3733 の別実装だった。私の #3749 が先に統合されて `CONFLICTING` になり、すでに別の作業者が閉じていた。

**学び**: 符号や契約を変えるときは、コード・試験・同じ規則を説明する散文を同じ変更で直す。散文は試験で固定しないと、次の変更で同じようにずれる。

## 24. 第19ラウンド（2026-11-09）: 同じ壊れた plugin-lock が2コマンドで別の終了コードになっていた

18ラウンドで一度も触っていなかったコマンドを叩いた。特に `-plugin-lock` はファイルを入力に取るため、ロックを作って別コマンドへ渡す往復があり、分類が揃っていない危険が高い。生出力は[第19ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND19_PLUGIN_LOCK_CLASSIFICATION_2026-11-09/README.md)にある。

**正常系は問題なかった。** `plugin-lock` → `plugin-resolve`／`plugin-runtime-plan` の往復は成功し、`plugin-runtime-plan` は `pluginLockFingerprint` と `runtimePolicyFingerprint` を返す。`world` が包まない素の JSON を返すことも discovery の `jsonContract: raw` と一致していた。

**壊れたロックの分類が食い違った。** 7種の壊し方のうち5種で、`plugin-resolve` は exit 2 `PLUGIN_RESOLVE_FAILED`、`plugin-runtime-plan` は exit 1 `PLUGIN_RUNTIME_PLAN_FAILED` になった。終了コード1は「意味の所見」、2は「入力の誤り」の区別だが、壊れたロックはどちらも入力の誤りである。

原因は、`ResolveEnvironmentWithLock` が「指紋不一致」「version 不在」「プラグイン欠落」「別 environment」を素の `fmt.Errorf` で返し、`plugin-runtime-plan` の `plugin.IsInvalidLock` に該当しなかったこと。

修正: `LockMismatchError` / `IsLockMismatch` を追加した。**`InvalidLockError` とは分けた** — 既存の `invalid_lock_test.go` が #3184 として「バイトが読めない」と「整形済みだが一致しない」を区別しており、その区別は正しい（前者は何が違うか言えない、後者は言える）。分けたうえで、両方とも呼出し元が直せるのはロックファイルだけなので、CLI では同じ `INVALID_PLUGIN_LOCK`（exit 2）に写した。7種すべてが両コマンドで揃った。

試験は `cmd/tei/cli_plugin_lock_test.go`（6ケース）。変異2種（`IsLockMismatch` を見ない／素の `fmt.Errorf` に戻す）を検出する。

**既存試験を1件、意図的に更新した。** `plugin_lock_scope_cli_test.go` は「別 environment を指すロックは resolve で `PLUGIN_RESOLVE_FAILED`・plan で exit 1」を固定していた。これは変更前の挙動そのものであり、統一後の `INVALID_PLUGIN_LOCK`・exit 2 へ直した。**破壊的な挙動変更である点を明記しておく。**

契約文書 `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の両行はもともと `INVALID_PLUGIN_LOCK` を挙げていた。今回の変更で**実装が契約に追いついた**。起票は [#3765](https://github.com/hat47x/tei-platform/issues/3765)。

## 25. 第20ラウンド（2026-11-09）: view の -input が -command 無しで黙って捨てられていた

19ラウンドで `plugin-*` を叩いて欠陥が出たため、まだ測っていない `view` を対象にした。`view` は `writeFlags` に `-operation-log`・`-lifecycle-state` を持ち、実行経路がある唯一の「読み取り」コマンドである。生出力は[第20ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND20_VIEW_INPUT_2026-11-09/README.md)にある。

**正常系**は問題なかった。`view -application order_entry -format json` は `patterns`・`semanticFingerprint`・`worldFingerprint`・`sourceIndexFingerprint`・`workspace` を返し、引数無しは JSON で `INVALID_ARGUMENT`（exit 2）、実在しない application は exit 1 `VIEW_FAILED`。

**見つけた欠陥**: `-input` を `-command` 無しで渡すと、値が捨てられて成功する。存在しないファイル名でも、書式不正（`no-equals-sign`）でも exit 0 `ok:true`。`-input` を付けた応答と付けない応答はバイト単位で同一だった。同じ group の `-period-state`・`-allow-capability`・`-operation-log`・`-lifecycle-*` は `-execute` 無しで正しく拒否されるのに、`-input` だけ条件が抜けていた。

**起票時の診断を誤った。** 最初に「`-input` は `-execute` と組」と書いたが、実際は `-command` と組で、`-command` があれば `-execute` 無しでも plan に反映される（`product_slice_test.go:169` が固定）。私の誤った修正（`!*execute`）が既存試験 `TestProductSliceLoadsValidatesAndViews` を落として発覚した。**既存試験が正しく、私の診断が誤っていた。** issue #3778 に訂正を追記し、条件を `*commandID == ""` に直した。

修正: `cmd/tei/cli_view.go` の引数ガードに `(len(inputPairs) > 0 && *commandID == "")` を追加。

試験は `cmd/tei/cli_view_input_test.go` の2件。**両方向**の変異（条件を削る／過剰に厳しくする）を検出する。過剰に厳しくする方向を入れたのは、今回の誤診がまさにその方向だったため。

**学び**: 依存関係を推測で書くと、既存の正しい用法を壊す。discovery の `"-input and -execute with -command"` は「両方とも `-command` に係る」と読むのが正しく、私は「`-input` と `-execute` が互いに係る」と読み違えた。`-execute` の実行経路そのものは未測定で、次に測るべき対象である。起票は [#3778](https://github.com/hat47x/tei-platform/issues/3778)。

## 26. 第21ラウンド（2026-11-09）: view -execute の失敗符号が潰れていた

20ラウンドまで `view` は引数までしか測っていなかった。`view -execute` は `writeFlags` を持つ唯一の実行経路で、最後の大きな未測定領域である。書込み先を `mktemp -d` の下に限定し、workspace は変えずに測った。生出力は[第21ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND21_VIEW_EXECUTE_2026-11-09/README.md)にある。

**正常系と安全側は問題なかった。** 実行は `committed:true`・`persisted:false`・`durability:none`・`authorizationMode:"reference-allow-all"` を返し、`docs/status.md` の記載と一致。`-operation-log` が書けない場合は exit 1 `OPERATION_LOG_WRITE_FAILED`。失敗した実行は記録を書かず、lifecycle に拒否された実行は既存の記録を上書きしない。lifecycle は同じ command_id の再送を owner/generation が同じでも違っても拒否し、別 command_id は許可する（`internal/command/lifecycle.go` の設計どおり）。

**見つけた欠陥**: 実行失敗の符号が潰れていた。

| 呼出し | 修正前 | 修正後 |
| --- | --- | --- |
| 必須入力なし | `COMMAND_FAILED`（message に `INVALID_COMMAND_INPUT: ` が埋まる） | `INVALID_COMMAND_INPUT` |
| 認可拒否 | `COMMAND_FAILED`（message に `COMMAND_UNAUTHORIZED: `） | `COMMAND_UNAUTHORIZED` |

原因は `cmd/tei/cli_view.go` の `commandFailure` が `ExecutionError.Code` のうち3つだけを手書きで写し、`INVALID_COMMAND_INPUT` と `COMMAND_UNAUTHORIZED` が既定の `COMMAND_FAILED` に落ちていたこと。`ExecutionError.Error()` が `Code + ": " + Message` を返すため符号が message に混ざっていた。

修正: `reportedExecutionCodes` の集合に既知の7符号を入れ、そこに在るものはそのまま `error.code` に出す。未知の符号は従来どおり `COMMAND_FAILED` に残す（契約の受け皿を消さない）。

試験は `cmd/tei/cli_view_execute_code_test.go` の2件。変異（集合を元の3符号に戻す）で両方の失敗が検出されることを確認した。

**未解決の論点**: `-operation-log` は同じパスへ2回書くと後の実行だけが残る（`os.WriteFile` の truncate）。文書に明示が無く、追記か上書きかは設計判断が要るため、今回は変更していない点を記録した。起票は [#3797](https://github.com/hat47x/tei-platform/issues/3797)。

## 27. 第22ラウンド（2026-11-09）: 手書きの符号許可リストが21中15を潰していた

21ラウンドで「符号の対応表が手書きで、抜けが出る」型の欠陥が3回続いた（#3733・#3765・#3797）。個別に直すのではなく、**列挙そのものを無くせるか**を確かめた。生出力は[第22ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND22_CODE_COVERAGE_2026-11-09/README.md)にある。

`internal/command` が `ExecutionError` として返す符号は **21**。`cmd/tei/cli_view.go` の `reportedExecutionCodes` は **7**（うち1つは CLI 合成）。**15個が既定の `COMMAND_FAILED` に潰れていた** — `COMMAND_DATASOURCE_READ_ONLY`（読み取り専用宣言への違反）・`COMMAND_COMMIT_FAILED`（適用有無が不明）・`COMMAND_PERIOD_CLOSED`（業務上の拒否）など、呼出し元の行動が変わるものが含まれる。

さらに**入口ごとに食い違っていた**。`internal/studiohost` は1符号だけを特別扱いし、残り全部を `COMMAND_FAILED` にしていた。CLI は7、Studio は1。

修正: 列挙を廃止し、`internal/command` に `ReportedFailure` を1つ置いて両入口がそれを呼ぶ。`ExecutionError` はすでに `Code` を持っているので、選別しない。ただし `EffectMayBeUnknown`（適用された可能性がある）を**先に**見る — 盲目的な再試行が二重適用になるため、具体的な符号より優先する必要がある（最初この順序を逆にして既存試験が落ちた）。

再発防止: `reported_failure_test.go` が**パッケージのソースを AST で走査**し、`Code:` に現れる全リテラルが規則を通ることを確かめる。試験側に符号一覧を書けば本番の一覧と同じようにずれるため、ソースを真とした。変異2種で確認 — 新しい符号を追加すると規則が汎用なので**通る**（これが狙い）、許可リストを再導入すると**落ちる**。

**意図的な挙動変更を含む。** 3つの既存試験の期待値を書き換えた。うち1つ（`studiohost` の認可拒否）は、符号が使えなかったための回避策（`strings.Contains(message, "COMMAND_UNAUTHORIZED")`）であり、今回それが必要なくなった。

残る作業: 現れうる符号の集合を契約文書へ反映する（#3419）。起票は [#3807](https://github.com/hat47x/tei-platform/issues/3807)。

## 28. 第23ラウンド（2026-11-09）: 契約文書の符号一覧が実装より狭くなっていた

第22ラウンドで `view -execute` が `internal/command` の21符号をそのまま返すようにした。その結果、契約文書 `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の `view` 行が実装より狭くなっていないかを確かめた。生出力は[第23ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND23_CONTRACT_DOC_2026-11-09/README.md)にある。

- 契約表が名指す符号27個は**すべて Go のソースに存在した**。存在しない符号を書いている箇所は0で、文書は「嘘」ではなく**不足**だった。
- `view` 行は11符号（うち `COMMAND_*` は4つ）しか挙げていなかったが、実装は `-execute` の失敗で21符号を返しうる。`COMMAND_UNAUTHORIZED`・`COMMAND_DATASOURCE_READ_ONLY`・`COMMAND_COMMIT_FAILED` などが文書に無かった。
- **discovery は符号を広告しない。** `tei commands` の entry は15欄を持つが失敗符号の欄が無い。呼出し元が「このコマンドはどんな符号を返しうるか」を知る方法は契約文書しかなく、文書が狭いことはそのまま発見可能性の欠落になる。

修正: `view` 行に21符号を列挙し、`COMMAND_EFFECT_UNKNOWN` が優先することを明記した。`COMMAND_FAILED` は「符号を持たない失敗」の受け皿として残る。

再発防止: `cmd/tei/cli_contract_codes_test.go` が `internal/command` のソースを AST で走査して符号を集め、契約表の `view` 行がそれを全部名指すことを確かめる。変異2種で確認 — 文書を前ラウンド前へ戻すと落ち、実装に新しい符号を足して文書を放置しても落ちる。**両方向**を固定した。

第22ラウンドの `ReportedFailure`（入口が報告するか）と対になる形で、対象を「文書が名指すか」へ広げた。次に `internal/command` が符号を増やしたら、文書を直さないと CI が落ちる。

**残り**: `view` 以外の行の機械検査、discovery への符号広告（`commands` の欄を増やす契約変更）。どちらも #3419 に残る。

## 29. 第24ラウンド（2026-11-09）: tool の引数一覧が schema と独立に手書きされていた

第22・23ラウンドで「手書きの一覧から漏れる」型を2つ閉じた。MCP Adapter も同じ構造を持つはずなので、tool を扱う表がいくつ独立しているかを測った。生出力は[第24ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND24_TOOL_TABLE_DRIFT_2026-11-09/README.md)にある。

**表は4つあった**: `toolList()`（広告）、`toolArguments`（受理する引数）、`dispatch` の `switch`（呼出し先）、`cliCommandNameForTool`（CLI 名との対応、試験側）。このうち `toolArguments` は `InputSchema.properties` と**同じ事実を2回書いたもの**だった。

変異で検出力を測ると、**危険な方向だけが無検査**だった。

| 変異 | 試験 |
| --- | --- |
| `toolList()` に tool を追加 | FAIL（3試験） |
| `toolArguments` に schema が宣言しない引数を追加 | **PASS（検出できず）** |
| `toolArguments` から宣言済みの引数を削除 | FAIL（2試験） |

緩む方向は、各 tool の `rejectUnknownArguments` が偶然止めていた。同じ宣言を2箇所に書いているため、`rejectUnknownArguments` を書き忘れた tool を足すと素通りする。`toolArguments` と `InputSchema.properties` を比べる試験は存在しなかった。

修正: `toolArguments` を削除し、`InputSchema` から導出する（`declaredArguments`・`toolByName`）。**試験で一致を確かめるのではなく、事実を1箇所にした。** 前2ラウンドは「漏れたら落とす」だったが、今回は一覧そのものを消したので漏れようがない。

試験は `tool_arguments_test.go` の4件。変異2種（導出が property を落とす／`required` に未宣言の名前を足す）を検出する。

**残り**: `dispatch` の `switch` と `toolList()` の一致。広告に無い tool を dispatch に書くことは可能だが、`checkArguments` が `toolByName` で先に弾くため実害は無い。必要になれば同じ手法で閉じられる。起票は [#3823](https://github.com/hat47x/tei-platform/issues/3823)。

## 30. 第25ラウンド（2026-11-09）: TEI の標準意味型は TEI で宣言されていない

ここまでの24ラウンドは CLI の整合性を測ってきた。このラウンドは目的そのもの、**TEI 自身が TEI で書かれているか**を測った。生出力は[第25ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND25_STDLIB_SELF_DESCRIPTION_2026-11-09/README.md)にある。

- `std.*` の12型は `model catalog` に現れるが、`prelude: true` と `sourceStatus: "not-indexed"` が同時に付く。**モデルの要素だが、どの Source にも由来しない。**
- `inspect -subject-kind semantic-type -subject-id std.text` は解決できるが `artifacts: []`・`references: []`。対照の `sales.order` は `sourceStatus: "indexed"` で `semantic/sales/order.tei` とその指紋が入る。
- `source-index` は参照106件・artifact 54件を返すが、`std.*` への参照は**0件**。
- 定義は `internal/stdlib/semantic.go` の Go リテラル。コメント自身が「later package/registry implementation can replace this prelude」と過渡期を認めている。
- `std` は**使えるが宣言できない**。`namespace std` を書くと `SEMANTIC_TYPE_ALIAS_CYCLE`・`DUPLICATE_SEMANTIC_ELEMENT`・`DUPLICATE_SEMANTIC_NAMESPACE` で拒否される。別名前空間からの `type text_t from std.text` は通る。`std` を特別扱いする箇所は `internal/validation/validation.go:1185` と `internal/operations/declaration_counts.go:38`。

**合格条件が CLI だけで測れることを実演した。** 宣言可能な名前空間で `type text_t from std.text` を書くと、同じ catalog に `mine.text_t`（`indexed`）と `std.text`（`not-indexed`）が並び、`inspect`・`source-index` も `mine.text_t` は根拠付きで返す。`std` を `.tei` にすればこの差がそのまま埋まる。新しい API も検証機構も要らない。

**これは欠陥の起票ではない。** 欠陥ではないが目的の達成を妨げている構造であり、判断は [#2620](https://github.com/hat47x/tei-platform/issues/2620) の Owner に属する。材料（測定値・合格条件・移行時の注意点）を提示するに留め、勝手に `std` を `.tei` 化していない。

**注意**: 移行時は `std` の特別扱い2箇所と `internal/stdlib/semantic.go` の二重定義を同時に扱う必要がある。Go の定義を残したまま `.tei` を併置して一致を確かめる段階を挟むのが安全。

## 31. 第26ラウンド（2026-11-09）: std への宣言が「prelude」と誤判定され、件数からも消えていた

25ラウンドで「`std` を `.tei` にできるか」の移行コストを見積もる過程で、`std` の特別扱いが**名前の前方一致**に依存していることに気づいた。利用者が `std` に型を足した場合を測った。生出力は[第26ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND26_PRELUDE_IDENTITY_2026-11-09/README.md)にある。

`namespace std { type email from std.text }` と書くと、**3つの矛盾**が同時に出た。

| 症状 | 内容 |
| --- | --- |
| 名前空間の重複 | `DUPLICATE_SEMANTIC_NAMESPACE`（error）。catalog も `std` を2件、両方 `ambiguous:true`・`sourceStatus:indexed` で返す |
| prelude の誤判定 | `std.email`（利用者の宣言）に `prelude:true` が付く。契約文書 §59 の「Workspaceが宣言したものではない」に反する |
| 件数の欠落 | `declarationCounts.total` が 0、`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS` 警告。一方 `inspect` は `std.email` を `indexed` で解決する |

原因は4箇所のうち3箇所が名前の前方一致で `std` を特別扱いしていたこと（`preludeSubject`・`declaration_counts.go:38`・`validation.go:1185`）。1箇所（`standardSemanticSubject`）だけが正しく同一性で照合していた。加えて loader が prelude の `std` と利用者の `std` を**別の名前空間として追加**していた。

修正: 「prelude である」ことを名前ではなく同一性で判定する。`isPreludeType(id)`・`hasNonPreludeDeclaration(ns)` を追加し、loader の `byNamespace` を既存の `World.Semantics` から初期化して利用者の宣言を prelude の名前空間へ合流させた。

修正後: `validate` は `ok:true`、`std` は1件で `not-indexed`、`std.email` は `prelude` 無しで `indexed`、`declarationCounts` は `types:1`・`total:2`。prelude のみの Workspace は `total:0` のまま、`reference/workspace` は `total:71` で不変。

試験は `prelude_identity_test.go` の3件。変異2種（前方一致に戻す／名前空間ごと飛ばす）を検出する。

**残り**: `std` 自体を `.tei` にする判断（#2620）は未着手。ただし今回の修正で「prelude と利用者の宣言を同一性で区別する」規則が3箇所に入ったので、`std` を `.tei` にしても同じ規則で扱える。起票は [#3851](https://github.com/hat47x/tei-platform/issues/3851)。

## 32. 第27ラウンド（2026-11-09）: std を .tei にできない理由（primitive 構文と指紋）

25ラウンドの提案「`std` を同梱の `.tei` として宣言する」が、いまの実装で可能かを確かめた。生出力は[第27ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND27_STD_PRIMITIVE_GAP_2026-11-09/README.md)にある。

**結論: そのままでは実装できない。** 独立した2つの理由がある。

1. **`worldFingerprint` が prelude を含む。** loader の prelude 注入行を外して測ると `worldFingerprint` が `sha256:c92de09f…` から `sha256:8d7e160b…` へ変わり、`sourceIndexFingerprint` は同一だった。`worldFingerprint` は正規化 World の JSON 全体のダイジェストなので、prelude を変えると**全 Workspace の指紋と保存済み継続トークンが変わる**。
2. **`.tei` に primitive を書く構文が無い。** `type` 宣言は必ず `from` を要求する（`internal/syntax/parser.go:1902`）。`type text` 単独は `PARSE_ERROR | expected "from"`。したがって `.tei` の型はすべて別名で、根は Go でしか定義できない。`std.text` を `.tei` で書こうとすると `type text from std.text` になり、`SEMANTIC_TYPE_ALIAS_CYCLE` になる。

**代替案を2つ示した。**

| 案 | 内容 | 指紋への影響 |
| --- | --- | --- |
| A | `std.def` を同梱し、prelude の**由来**として `inspect` の `artifacts` に返す | 小（World の構造を変えない） |
| B | primitive 宣言の構文を追加し、prelude を `.tei` へ移す | 大（全指紋が変わる） |

A は「根拠を辿れる」という #2620 の合格条件を満たしつつ指紋を変えない。B は本質的だが primitive 構文の設計・全指紋の移行・契約文書の更新を伴う。**どちらを選ぶかは #2620 の Owner の判断**であり、私は材料を提示するに留めた。

**学び**: 「正しい方向の提案」でも、文法と指紋という2つの実装制約を確かめずに出すと実装できない。25ラウンドの提案は方向として正しかったが、前提を測っていなかった。

## 33. 第28ラウンド（2026-11-09）: Capability の outcome が参照グラフに現れていなかった

「CLI だけで設計の問いに答えられるか」を、実際の設計（認証→認可）で試した。生出力は[第28ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND28_CAPABILITY_OUTCOME_2026-11-09/README.md)にある。

`reference/workspace/semantic/security/` は `security.authenticate` の outcome `authenticated security.authenticated_subject` を、`security.authorize` が input に取る設計である。ところが:

| コマンド | 結果 |
| --- | --- |
| `inspect -subject-id security.authenticate` | `outcomes` に `authenticated` を返す |
| `trace -subject-id security.authenticate` | `input` の2本だけ。outcome は出ない |
| `trace -subject-id security.authenticated_subject -direction incoming` | `authorize` が input する1本だけ。**生産者が見えない** |

読み手には「誰も作らないデータを authorize が要求している」ように見える。私も最初そう読んだ。

原因は `internal/index/index.go` の派生処理が Capability の `input` と `output` の辺は作るのに **`outcome` の辺を作っていなかった**こと。`Capability.Outcomes` は IR にあり `inspect` も返しているのに、派生グラフに入っていなかった。

修正後は `trace` が4本（outcome 2・input 2）を返し、`authenticated_subject` の incoming が2本（`authorize - input`・`authenticate - outcome`）になって**連鎖が両側から見える**。

試験は `internal/index/capability_outcome_test.go` の2件。変異（派生を削る）で落ちることを確認した。

**互換性**: `sourceIndexFingerprint` が変わる（Index の JSON に辺が増える）。`worldFingerprint` は不変。`trace` の `snapshotFingerprint` が変わるため保存済み継続トークンは失効する。これは正しい方向（以前は辺が欠けていた）。

**残り**: outcome の名前（`authenticated` / `denied`）を辺に載せていない。現状は「どの capability がどの型を結果として生むか」だけを持ち、結末名は `inspect` の `canonical.outcomes` で見る。どちらが良いかは #3419 の判断。起票は [#3884](https://github.com/hat47x/tei-platform/issues/3884)。

## 34. 第30ラウンド（2026-11-09）: 設計の問いに CLI で答えられるかを確かめた（欠陥なし）

前ラウンドで `trace` が capability の `outcome` を辺として扱うようになった。その効果を、**実際の設計の問い**で確かめた。生出力は[第30ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND30_DESIGN_QUESTIONS_2026-11-09/README.md)にある。

| 問い | 答え |
| --- | --- |
| 認証→認可の連鎖は繋がっているか | **繋がっている**（`authenticate -outcome-> authenticated_subject` と `authorize -input-> authenticated_subject` が一致） |
| 宙に浮いた参照はあるか | **無い**（宣言70件、未宣言を指す辺0件、全 subject で `unresolved=0`） |
| 各入力に生産者が必要か | **必要ない**（入力はモデル外から来てよい。私の仮説は棄却） |
| 未解決の outcome payload を検出するか | **検出する**（`validate` が `UNKNOWN_SEMANTIC_CAPABILITY_OUTCOME_PAYLOAD`、`trace` が `projectionUnresolved`） |

**新しい欠陥は検出しなかった。** Q3 の仮説は私の誤り、Q4 は既存の仕組みが正しく報告していた。起票しない。

ただし**語の衝突**を1つ記録した。`trace` は2種類の「未解決」を持つ。

- `result.trace.unresolved` — 選択した subject に直接繋がる**行**のうち解決できなかった数
- `result.projectionUnresolved` — グラフ全体を作る過程で**捨てた辺**の一覧

`reference/workspace` は `unresolved=0` かつ `projectionUnresolved` が17件で、内側の数だけ見ると「未解決は無い」と結論してしまう。私は実際にそう読み違えた。欠陥ではない（情報は出ており `docs/getting-started.md:212` に説明もある）が、契約文書の `trace` 行に両者の違いを書く価値はある。**#3419 の範疇**として所感を残す。

**このラウンドは「測って問題が無かった」ことの記録である。** ドッグフーディングは欠陥を出すためだけではなく、道具が設計の問いに答えられることを確かめるために行っている。

## 35. 第31ラウンド（2026-11-09）: trace の行 issue のうち4つが CLI から到達不能だった

第30ラウンドで私は `trace.unresolved` を `projectionUnresolved` と2回読み違えた。それが私の不注意か道具の構造かを切り分けた。生出力は[第31ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND31_TRACE_ISSUE_REACHABILITY_2026-11-09/README.md)にある。

- `reference/workspace` の**全72 subject** で `trace -mode full` を実行し、`result.trace.unresolved` を集計すると **0件が72件**。同じ応答の `result.projectionUnresolved` は**全件で17**。
- `summary` と `full` で `total`・`unresolved`・`projectionUnresolved` は一致（`4 / 0 / 17`）。差は mode ではなく**欄の意味**。
- 行の `issue` は6種あるが、**4種は CLI 経路で起こらない**。`derivedbridge.FromIndex` が**投影した辺そのものから規則を作る**（`rule := modelref.Rule{...}; ruleSet[rule] = true`）ため、規則の欠落・空欄・重複が生じない。`invalid-target` は投影時に `projectionUnresolved` の `unmaterialized-to` へ落ちて行にならず、`ambiguous-source` は `validate` が `DUPLICATE_SEMANTIC_ELEMENT` で先に拒否する。

起票は [#3906](https://github.com/hat47x/tei-platform/issues/3906)。3案（A: 欄の改名、B: 統合、C: 契約に明記）を示し **C を推奨**とした。

実施: 契約文書 `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` に注記を追加。（1）2つの「未解決」の意味、（2）`reference/workspace` が 0 と 17 であること、（3）規則系 issue が起きない理由、（4）**未解決の判断は `projectionUnresolved` で行う**。再発防止として `cmd/tei/contract_unresolved_doc_test.go` がこれら4点を検査し、変異2種（案内文の削除・規則合成説明の削除）で落ちることを確認した。

**残り**: `invalid-source` は到達させる方法を見つけられておらず、到達不能なら5種が死んだ診断になる。応答形の変更（案 A・B）は設計判断として #3906 に残す。

## 36. 第32ラウンド（2026-11-09）: trace の行 issue は 11 種すべて CLI から観測できない

第31ラウンドで `invalid-source` を「到達させる方法が見つかっていない」として残した。これを閉じた。生出力は[第32ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND32_ISSUE_REACHABILITY_2026-11-09/README.md)にある。

`row.Issue` に入りうる値は**11種**あった。`trace.go` の switch が6種、`lookup.resolve` が5種を返し（`dest, issue := lookup.resolve(edge.To)` でそのまま `row.Issue` になる）、加えて `evidenceDiagnostics` が任意のコードを返す。

すべて CLI 経路で到達不能である理由:

| 値 | 理由 |
| --- | --- |
| `invalid-source`・`ambiguous-source` | `counts` は `graph.Nodes` から作られ、投影が `Key` を重複排除するため常に1。`addEdge` は `From` が未 materialize なら `projectionUnresolved` へ落とす |
| `invalid-edge-type`・`invalid-rule`・`conflicting-rule` | 規則を**投影した辺から合成**するため、欠落・空欄・重複が生じない |
| `invalid-target`・`missing-reference`・`wrong-kind`・`ambiguous-reference` | 投影が `To` を `unmaterialized-to` として `projectionUnresolved` へ落とし、行にならない |
| `invalid-reference` | `-scope` が引数検証で拒否される（`" bad "` → `INVALID_ARGUMENT`、`"a\nb"` → `INVALID_SUBJECT`） |
| `version-mismatch` | 投影が `Ref.Version` を設定しない |
| `evidenceDiagnostics` | 投影が `Edge.Evidence` を設定しない |

実測: `reference/workspace` の全 subject を走査して `issue` は**1件も観測されなかった**。

**結論: `Status` は常に `resolved`、`issue` は常に空。未解決の実体は `result.projectionUnresolved` にのみ現れる。** 第31ラウンドで契約文書に書いた「未解決の判断は `projectionUnresolved` で行う」は、11種すべての到達性という独立した経路で裏付けられた。

`modelref` 自体は汎用の型であり、`derivedbridge` を通さない呼出し元では `issue` が意味を持ちうる。今回の主張は**CLI 経由で観測できない**ことに限定している（コードが死んでいるという主張ではない）。起票は #3906 に追記した。

## 37. 第33ラウンド（2026-11-09）: 計画文書に本文を持たない重複見出しが残っていた

計画文書の構成を点検して、見出しの残骸を見つけた。`# ` タイトルには `TestMarkdownTitleAppearsOnce` があるが、`## ` 見出しには同等の検査が無かった。生出力は[第33ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND33_PLAN_HEADING_DUPLICATE_2026-11-09/README.md)にある。

### 見つけた残骸

1. **計画文書 514 行**: 本文を持たない旧題名の見出しが、現題名の直前に残っていた。同じ番号 `11` の節が2つあり、`§11` への参照がどちらを指すか決まらなかった。
2. **第5ラウンドの記録**: `## 6.` が2つあり、`## 7. 位置付け` が2つ目の `## 6.` より前にあった（追記時に番号を振り直していない）。
3. **他の設計文書**（`HTTP_RESPONSE_DECISION_GRAPH_DESIGN.md`）: 連続見出しが8組。**別担当の文書なので直さず所見として #3919 に記録。**

### 追加した試験

`tools/repository-plan-check/plan_headings_test.go` の2件。対象は**ドッグフーディング文書に限定**した（他担当の文書で落とすと無関係な PR を止めるため）。

### 試験自体の欠陥を2つ踏んだ

**書いた試験が2回「静かに通る」状態になった。**

1. `filepath.Walk("..")` が**0ファイルしか辿っていなかった**。既存の試験は `filepath.Join("..", "..", "plan")` を使う。`..` では `tools/` の中しか見ていなかった。
2. 1つ目を直したとき、**2つ目の試験の walk が `..` のまま残った**（置換が1箇所にしか当たっていなかった）。

どちらも「変異を入れて落ちることを確かめる」手順で発見した。M1（本文無し見出しを戻す）と M2（§7 を重複させる）の両方が FAIL することを確認済み。**試験を書いたら、対象の欠陥を再現させて落ちることを確かめないと、静かに通る試験は検査として存在しない。**

## 38. 第34ラウンド（2026-11-09）: 桁数を綴る helper が1桁しか扱えず、検査が静かに止まっていた

第33ラウンドで「影響範囲が読めないので変更しない」と保留した `itoa` を、範囲を確認したうえで直した。生出力は[第34ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND34_ITOA_DIGITS_2026-11-09/README.md)にある。

### 呼出し元は1箇所、渡す値は 4 と 6

`itoa` は `numberedFiles` の正規表現 `^([0-9]{<itoa(digits)>})-.*\.md$` にだけ使われ、呼出しは `plan/issue`（digits=6）と `plan/adr`（digits=4）。**どちらも1桁なので現在は偶然正しく動く。**

### 壊れ方は「静かに止まる」

```text
itoa(9)   = "9"
itoa(10)  = ":"     ← 記号になる
itoa(514) = "Ȳ"

digits = 10 のとき  pattern = ^([0-9]{:})-.+\.md$
```

`regexp.MustCompile` は **panic しない**（`{:}` は有効な数量子）。コンパイルは成功し、**どのファイルにも一致しなくなる**。`assertUnique` は空集合に対して「重複なし」と報告する。**検査が落ちるのではなく、検査が無くなる。**

### 第33ラウンドの記述は誤っていた

「呼出し元は ADR 番号や Issue 番号（1〜3桁）を渡している」と書いたが、実際は**桁数**（4・6）を渡している。この誤りのせいで危険度を「3桁で化ける」と見当違いに評価していた。実際の境界は 10 桁以上。本ラウンドで訂正した。

### 修正と試験

`strconv.Itoa` に置き換え、`itoa_test.go` の2件を追加（複数桁の綴り、桁数ごとの正規表現が一致すること）。旧実装へ戻す変異で両方が落ちることを確認した。

**「静かに通る試験」に2ラウンド連続で遭遇したことになる。** 第33ラウンドは walk が0ファイル、本ラウンドは正規表現が0一致。どちらも `go test` は緑のままだった。

## 39. 第35ラウンド（2026-11-09）: 2つの試験が対象0件のまま常に成功していた

第33・34ラウンドで「検査の入力が空になると成功を返す」型を2回踏んだので、`tools/repository-plan-check` 全体に残っていないかを確かめた。生出力は[第35ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND35_VACUOUS_CHECKS_2026-11-09/README.md)にある。

### `plan/issue` に番号付き文書が1件も無い

```text
$ ls plan/issue
README.md
```

README は「今後の作業は GitHub Issues で管理します。過去のローカルIssue文書は…Privateリポジトリへ退避しました」と書いている。したがって `numberedFiles(t, plan/issue, 6)` は**0件**（`plan/adr` は47件）。この結果、2つの試験が何も検査していなかった。

| 試験 | 0件のときの挙動 |
| --- | --- |
| `TestIssueNumbersAreUnique` | `assertUnique` が空集合を走査して**成功** |
| `TestIssueStatesUseTheSixAllowedValues` | ループが0回で**成功** |

**6値規則（Proposed / Ready / In Progress / Blocked / Done / Superseded）を検査しているはずの試験が、Issue 0件なので何も見ていなかった。** 同じ `assertUnique` を使う ADR 側は実際に動いているため、片方だけ無効という気づきにくい形だった。

空集合は「重複が無い」ので論理的に正しく成功する。**入力が空になったことは成功と区別がつかない。**

### 修正

1. `assertUnique` が `len(byNumber) == 0` で `t.Fatalf`。
2. `TestIssueNumbersAreUnique` を削除（読む対象が無い）。
3. `TestIssueNumbersAreLocalDocumentsAbsent` を追加（0件であることを明示。1件でも現れたら落ちて一意性検査の復活を促す）。
4. `TestIssueStatesUseTheSixAllowedValues` は0件なら `t.Skip`（成功ではなく **SKIP** として可視化）。

### 残る穴

**GitHub Issues の状態が6値に従っているかは、どこでも検査されていない。** ローカル文書が GitHub へ移った時点で、規則を検査する対象が消えた。SKIP はそれを可視化しただけで、解決はしていない。`gh issue list` を呼ぶ検査は CI にネットワーク依存とトークンを要求するため、運用判断として #3931 に残す。

### 3ラウンド連続で同じ型

| ラウンド | 空回りの形 |
| --- | --- |
| 33 | `filepath.Walk("..")` が0ファイル |
| 34 | `itoa(10)` で正規表現が0一致 |
| 35 | `plan/issue` に文書が無く、2試験が0件を走査 |

第22〜24ラウンドの「手書きの一覧が漏れる」型は漏れが可視だが、こちらは**検査の不在に気づけない**。

## 40. 第36ラウンド（2026-11-09）: 空回りする検査を1箇所に集約して可視化した

第35ラウンドで「`numberedFiles` の利用者2件を見たに留まる。他の検査が同じ穴を持つかは未調査」と書いた。これを閉じた。生出力は[第36ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND36_SCOPE_NONEMPTY_2026-11-09/README.md)にある。

### 全数調査の結果、空だったのは `plan/issue` だけ

計測用の試験を一時的に置いて各検査の入力を数えた。

```text
markdown files visited: 951    issue numbered: 0    adr numbered: 47    requirementIDs: 36
plan 15 / plan/adr 48 / plan/issue 1（README のみ） / plan/evidence 290 / plan/workstreams 30 / tools 249
go.mod 826B / cmd/tei-studio/go.mod 498B / THIRD_PARTY_NOTICES.md 18984B
```

`forEachMarkdown` 系（951件）・ADR（47件）・要件（36件）・go.mod 系はすべて実体があった。**第35ラウンドの懸念は「他に無い」で閉じる。**

### ただし私の第35ラウンドの修正に穴があった

統合ガードの初版は `os.ReadDir` の**件数**を見ており、`plan/issue` は `README.md` を1件持つため「空でない」と判定していた。**除外（exempt）の分岐が一度も実行されない**状態だった。`-v` に除外の行が出ないことで気づいた。

修正後は**検査が読む文書の件数**を測る。`plan/issue` が0件であることが理由つきでログに出る。

### 追加した試験

`tools/repository-plan-check/scope_nonempty_test.go` の `TestEveryCheckScopeIsNonEmpty`。番号付きスコープは文書数、その他はディレクトリ数、Markdown 全体と要件は訪問数で測る。0件かつ除外指定がある場合だけ理由を出して通し、除外指定が無ければ落とす。件数（951・36）は常にログに出るので、walk が縮んだことにも気づける。

変異3種（`plan/adr` を退避／`plan/workstreams` を空に／`plan/issue` に文書を1件置く）がすべて落ちることを確認した。

### 4ラウンド続けて同じ型

| ラウンド | 形 | 位置付け |
| --- | --- | --- |
| 33 | walk の起点が誤り、0ファイル | 個別に修正 |
| 34 | 正規表現が0一致 | 個別に修正 |
| 35 | `plan/issue` が0件 | 個別に修正 |
| 36 | — | **同型をまとめて検出する試験を追加** |

個別修正だけでは、次に別の検査が空回りしたとき同じ手順を繰り返す。今回は検出を1箇所に置いた。**ただし「入力が0件でない」ことしか見ておらず、入力が十分かは保証しない。**

## 41. 第37ラウンド（2026-11-09）: 設計者ループは動くが、補助コマンドの help が誤っていた

目的の中心「生成AIがTEIでTEIを設計できるか」を、**実際に設計を1つ追加する**作業で測った。生出力は[第37ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND37_DESIGNER_LOOP_2026-11-09/README.md)にある。

### 設計者ループは完結した

`reference/workspace` の写しに `security.logout`（`authenticate` の outcome `authenticated_subject` を入力に取る）を追加した。

| 段階 | 応答 |
| --- | --- |
| `validate` | `ok:true`（新規診断なし） |
| `inspect` | `inputs`/`outcomes` を返す |
| `trace` | `input -> security.authenticated_subject`（resolved）、`outcome -> std.boolean`（resolved） |

**誤りも正しく検出された。** 存在しない型を outcome に書くと `validate` が `UNKNOWN_SEMANTIC_CAPABILITY_OUTCOME_PAYLOAD` を出し、`trace` は行を作らず `projectionUnresolved` に落とす。同じ capability を2ファイルで宣言すると `DUPLICATE_SEMANTIC_ELEMENT` / `trace` は `SUBJECT_AMBIGUOUS`。「壊れたモデルに対して正しく失敗する」。

影響範囲も `trace -direction both` で引ける（`authenticated_subject` の参照元2件）。

### 見つけた欠陥: `-qualification-requirements` の help が「JSON」としか言わない

`knowledge-qualify` を設計検証に使おうとして**3回続けて失敗した**。

```text
-h:      knowledge qualification requirements JSON
inline:  KNOWLEDGE_BUILD_FAILED: open {"qualifications": [...]}: no such file or directory
```

**ファイルパスを取る**のに、そう書いていない。スキーマ（`expectedKind`・`application`・`requiredDependencies`）も `-h` にも `commands` にも出ていない（このコマンドは `argumentValues`/`argumentType`/`argumentDefaults` がすべて空）。さらに引数の型違いに `INVALID_ARGUMENT` ではなく `KNOWLEDGE_BUILD_FAILED` を返すので「モデルが壊れている」と読める。

### 修正

`-h` の文言を `path to a file holding the knowledge qualification requirements JSON` に変えた。**これだけで3回の失敗は0回になる。** `knowledge-qualify` と `knowledge-review-handoff` は同じ定義（`cmd/tei/main.go:180`）を共有するので両方に効く。変異試験で片方を戻すと**両方のサブテストが落ちる**ことを確認した。

試験は `cmd/tei/qualhelp_test.go`。既存の `buildCLIForLifecycle` を再利用した。

スキーマの広告と符号の分離は判断を伴うため、実装せず [#3943](https://github.com/hat47x/tei-platform/issues/3943) に材料として残した。

### 所感

**設計判断そのものより、道具の入口の説明不足が作業を止める。** 1行の help が無いために CLI だけで完結しなかった。

## 42. 第38ラウンド（2026-11-09）: `validate -h` が70フラグを表示していた

設計検証で診断の内訳を知ろうとして `-h` を読み、`validate` に70個のフラグが並ぶのに受理は3個だと気づいた。生出力は[第38ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND38_VALIDATE_FLAG_NOISE_2026-11-09/README.md)にある。

### 原因は「正本はあるが入口が2つ」

`cmd/tei/main.go:152` で**1つの `flag.FlagSet` を全コマンドが共有**しているため、`flag` パッケージ標準の `-h` は全フラグを並べる。一方 `helpText` は**既に allow-list（`selectedReadOnlyFlagAllowlist`）で絞っていた**。

欠けていたのは到達経路。`ContinueOnError` のコマンドだけが `flag.ErrHelp` を捕まえて `printHelp` に届く。`validate` と `world` は `ExitOnError` だったので、標準の一覧を出して即終了していた。

| コマンド | 修正前 | 修正後 |
| --- | --- | --- |
| `validate` | **70** | **3** |
| `world` | **70** | **2** |
| `inspect` | 3 | 3（不変） |

### 実際に踏んだ誤解

`-h` に出ていた `-explain` と `-diagnostic-candidates` を `validate` の機能だと思って試し、2回 `INVALID_ARGUMENT` を食った。`-explain` は **PostgreSQL の EXPLAIN FORMAT JSON** を取るフラグ、`-diagnostic-candidates` は `plugin-resolve` 専用である。

### 修正

`-h` が要求されたら `ContinueOnError` にする1条件を足し、既存の `printHelp` 経路へ流した。新しい表示経路は作っていない。試験は `cmd/tei/helpfilter_test.go` で、変異（`wantsHelp` を常に false）で両方のサブテストが落ちることを確認した。

### 途中で捨てた実装

最初は `fs.Usage` を上書きして自前で絞ったが、`usage:` が2回出力された。`helpText` が同じことをしており二重になっていた。**既存の仕組みを読まずに書いたのが原因**で、実装を捨てて分岐を直す形に変えた。

### 位置付け

第22〜24ラウンドの「手書きの一覧が漏れる」型の変種。**正本は既にあり、それを使う関数もあった。** 欠けていたのは「`-h` をそこへ流す」1条件だけだった。第37ラウンド（正本が無く help が実態と違う）とは逆で、**正本はあるが到達経路が分かれていた**。

## 43. 第39ラウンド（2026-11-09〜10）: 13分前に他者が同じ問題を直していた

第38ラウンドで実装した `-h` のフィルタは、**提出する13分前に別の作業者が同じ問題を修正していた**（`0b85c031a`、同じ #3943 を参照）。私は気づかず重複実装を提出し、PR #3972 で撤回した。生出力は[第39ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND39_DUPLICATE_HELP_FIX_2026-11-09/README.md)にある。

### 時系列

| 時刻（+09:00） | 出来事 | コミット |
| --- | --- | --- |
| 06:14 | 私が base にした `main`。**この時点では未修正** | `f8286ca73` |
| **06:25** | **別の作業者が修正**（`requestedHelp` + `printHelp`） | **`0b85c031a`** |
| 06:38 | 私が同等の修正を提出、#3956 を起票 | `6b5be43a6` |
| 07:59 | 重複を撤回 | `365789bd8` |

`git merge-base --is-ancestor 0b85c031a f8286ca73` は偽。**base 取得時に未修正だったことは事実で、作業中の約24分に他者が直した。**

### 寄与ゼロを確認した

他者の修正だけを残して私の変更を外すと、挙動は同一だった（`validate -h` 3件、`world -h` 2件）。私の `wantsHelp` は動作に寄与していない。しかも既存の `requestedHelp` は `--` 以降を help と見なさない分、私の実装より正しい。

### 記録の誤りも訂正した

2つの虚偽を書いていた。

1. #3956 のクローズ時に「`plan/evidence/TEI_DOGFOODING_ROUND39_...` と計画 §43 を参照」と書き、**どちらも存在しなかった**。
2. 第38ラウンドの記録が、撤回した `wantsHelp` を修正として記録していた。撤回後は存在しない関数を3箇所で参照していた。

本節と本ラウンドの証拠が1を埋め、第38ラウンドの記録を訂正して2を直した。

### 原因は3つとも「読まずに書く」

| # | 内容 | 気づいた手段 |
| --- | --- | --- |
| 1 | `helpText` の存在を確認せず `fs.Usage` を書いた | `usage:` が2回出た |
| 2 | `TestAcceptedCommandsMatchDispatch` の走査範囲を確認せず文字列 switch を書いた | CI の14分テストが落ちた |
| 3 | 提出前に `git log origin/main -- cmd/tei/` を見なかった | 撤回作業で `git blame` して判明 |

**1と2は同一ラウンド内、3は次のラウンドで、すべて同じ原因。** 多重作業者環境では、着手時と提出前の両方で対象パスの履歴を見る必要がある。

## 44. 第41ラウンド（2026-11-10）: realize による実装束縛が参照グラフに現れない

「この capability は何で実装されているか」を CLI だけで答えられるかを試した。Binding/Realization 層は ADR-0048 の4層のうち3層目で、設計者が最も参照する情報の1つである。生出力は[第41ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND41_REALIZE_NOT_IN_GRAPH_2026-11-10/README.md)にある。

### 観測

`reference/workspace` には `realize` 宣言が4つある（`security.authenticate`・`security.authorize`・`sales.order.submit`・`order_entry.compose_order_summary`）。しかし**どの trace にも実装束縛の関係が出ない**。全 subject（両 scope、`-direction both`）で観測された関係は15種で、束縛に相当するものは0種。`security.authenticate` の incoming は `total: 0`。

私はこれで「この2つは未結合」と誤読し、`grep` して初めて `realize` 宣言を見つけた。

### 原因

| 層 | 状態 |
| --- | --- |
| `ir.World` | `Bindings` を持つ（`world.go:35`） |
| 派生索引 | `d.CustomGoBindings` に写している（`index.go:478`）。`Application`・`Capability`・`Adapter`・`Hook` を保持 |
| **参照グラフ** | **`CustomGoBindings` を1度も参照しない**（`grep -c` で 0） |

`FromIndex` は `SemanticDependencies` と `DeclaredDependencies` だけを辺にする。束縛は `d` にあるのに、どちらにも写されていない。

### 影響の実測

`authenticate.tei` を削除して前後を比べた。`worldFingerprint` と `sourceIndexFingerprint` は変わるが、**`graphFingerprint`・`trace.rows`・`trace.total` は一切変わらない**。意味層の変更が参照グラフに現れないため、`trace` による設計検証では束縛の欠落も誤りも検出できない。`validate` も何も言わない。

### 起票

[#3983](https://github.com/hat47x/tei-platform/issues/3983)。案 A（`DeclaredDependencies` に束縛の辺を追加）を推奨とした。索引が既に束縛を保持しているので写像1箇所の追加で済むが、`graphFingerprint` が変わるため保存済み継続トークンは失効する。

### 補助として確かめた正常な挙動

先に `trace` のページング・指紋・alias を確認したが、**すべて設計どおり**だった。`-limit 2` で 2+2+1=5 と `nextOffset` が正しく終端し、継続トークンは `result.snapshotFingerprint` を指し、無関係な名前空間の追加でも `STALE_SNAPSHOT` になる。`graphFingerprint` と `snapshotFingerprint` が常に同値なのは deprecated alias として明記されている。この領域は丁寧に作られている。

## 45. 第42ラウンド（2026-11-10）: realize の実装束縛を参照グラフの辺にした

第41ラウンドで起票した #3983 を修正した。生出力は[第42ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND42_REALIZE_EDGE_2026-11-10/README.md)にある。

### 実装前に読んだこと

| 確認 | 結果 |
| --- | --- |
| 誰かが着手済みでないか | `gh pr list`・`git log` に該当なし |
| `BindingIndexEntry` / `DeclaredDependency` の形 | 両方とも必要な欄を持つ |
| 既存の関係名 | kebab-case の動詞（`owns-pattern`・`uses-semantic` など） |
| **`Application` は常に入るか** | パーサは返さないが loader が `b.Application = a.ID` を設定する |
| `application` はノードになるか | なる。ただし `ApplicationPatterns` 経由のみ |

最後の2点から**「空なら辺を作らない」ガードが必要**と判断した。空キーを指す辺は投影が `unmaterialized-from` として報告するため。

### 修正

`internal/index/index.go` の束縛走査に、`application -realizes-> semantic-capability` の依存を1つ追加した。関係名は DSL の `realize` に対応させた。

### 結果

| capability | realizes 辺 |
| --- | --- |
| `security.authenticate` | 1（`order_entry`） |
| `security.authorize` | 1（`order_entry`） |
| `sales.order.submit` | 1（`order_entry`） |
| `order_entry.compose_order_summary` | **0** |

4つ目が0なのは正しい。`order_entry.compose_order_summary` は**どこにも宣言されておらず**、投影が `unmaterialized-to` として報告する。**修正前から存在するワークスペース側の不整合**で、束縛がグラフに入っていなかったため見えなかったものが可視化された。私は触っていない（Owner の判断）。

### 試験と回帰

`internal/index/realizes_test.go` の3件（辺の存在・索引記録の保持・空側ガード）。変異2種（辺の削除・ガードの無効化）が両方落ちることを確認した。`./cmd/tei` を含む全対象パッケージが ok（170.8s）。

### 互換性

`graphFingerprint` が変わる（辺が増えるため）。保存済み継続トークンは失効する。`projectionUnresolved` に上記の `unmaterialized-to` が新たに現れるが、これは既存不整合の可視化である。

**「見えないこと」自体が欠陥だった**ことの証拠でもある。

## 46. 第43ラウンド（2026-11-10）: 他の3種の実装束縛は依然として参照グラフに現れない

第42ラウンドで `customGoBindings` を辺にした。同じ層に他の束縛種が3つあるので確かめた。生出力は[第43ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND43_OTHER_BINDINGS_2026-11-10/README.md)にある。

### World には4種、trace には1種

```text
tei world -workspace reference/workspace
  customGoBindings                  : 4
  headerDetailContractQueryBindings : 1
  contractQueryExecutorBindings     : 2
  contractQuerySQLRealizations      : 1
```

全 subject（scope `c`・`s`・`e`、`-direction both`）を走査した関係は16種で、`realizes`（`customGoBindings` 由来）は18件。**他の3種に対応する関係は0件。** `trace -subject-kind` にも該当する kind が無く、subject としても辺としても辿れない。

### 原因（実測）

```text
HeaderDetailContractQueryBindings  index.go:0 projection.go:0
ContractQueryExecutorBindings      index.go:0 projection.go:0
ContractQuerySQLRealizations       index.go:0 projection.go:0
CustomGoBindings                   index.go:4 projection.go:0
```

`ir.World` には4種すべての欄がある（`world.go:35-38`）が、派生索引は `CustomGoBindings` しか読んでいない。

### 影響の実測

`contract-query-executor-binding` の `executor` を `database.query.oracle` から `database.query.postgres` に変えると、`worldFingerprint` は変わるが **`graphFingerprint` と `trace.total` は変わらない**。実行基盤の選択が変わっても参照グラフは何も言わない。

### 扱い

新規 Issue は作らず #3983 に残件として追記した（同じ層・同じ原因で、分割すると重複が増えるため）。辺の両端を何にするかは3種とも設計判断が要るので、案の材料を提示するに留めた。

### 併せて処理した重複PR

`#3983` には私の PR #3989 と、別の作業者の PR #3994 が同時に出ていた（私が5分先に作成、7分先にマージ）。**両方を `main` に入れると辺が二重になる**（`projection.addEdge` は重複排除しない）ため、#3994 に経緯と判断材料をコメントした。

## 47. 第44ラウンド（2026-11-10）: 永続化マッピングの列対応が参照グラフに現れない

「この属性はどの列に格納されるか」を CLI だけで答えられるかを試した。生出力は[第44ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND44_PERSISTENCE_NOT_IN_GRAPH_2026-11-10/README.md)にある。

### 先に確認した正常な挙動

第38ラウンドで私が指摘した `commands` と `-h` の不一致は、他者の修正で**解消済み**だった（全6コマンドで一致）。第28・42ラウンドの辺（`outcome`・`realizes`）も健在。

### 観測

`column sales.order.total -> total_amount` の対応は `reference/workspace` に21件ある。しかし:

```bash
tei trace -scope s -subject-kind semantic-attribute \
  -subject-id sales.order.total -direction incoming -mode full
# total: 0
```

属性20件のうち incoming を持つのは**3件だけ**（いずれも `semantic-validation -attribute->` を持つもの）。残り17件は永続化やクエリから参照されていても incoming を持たない。`trace -subject-kind persistence` は `UNSUPPORTED_SUBJECT_KIND`、`inspect` の受理集合にも無い。

### 原因は前回と一段違う

| 層 | 状態 |
| --- | --- |
| `ir.World` | `Mapping.Columns []ColumnMapping`（`Attribute`＋`Column`）を持つ |
| 派生索引 | `PersistenceIndexEntry` に**列対応の欄が無く、写していない** |
| 依存リスト | 1本も写していない |

前回（#3983）は「索引が読んでいない」だったが、今回は「**索引は読んでいるが中間段を捨てている**」。

### 起票

[#4001](https://github.com/hat47x/tei-platform/issues/4001)。案 A（`persistence` を subject-kind に加え `-column-> semantic-attribute` を作る）を本筋としたが、`ir.World`→索引→投影の3段に列対応を通す変更が要る。層分離を理由に意図的に除外されている可能性もあるが、**その根拠を文書で見つけられなかった**ので、判断は Owner に委ねる。

### 同じ型の4例目

| ラウンド | 見えなかったもの |
| --- | --- |
| 28 | `capability.outcome` |
| 41→42 | `realize` の実装束縛 |
| 43 | 他の3種の束縛 |
| 44 | 永続化の列対応 |

## 48. 第45ラウンド（2026-11-10）: World の全欄と参照グラフの対応を検査で固定した

第28・41〜44ラウンドで「モデルにあるが参照グラフに無い」型を**4回**見つけた。個別に辺を足すだけでは、次に `ir.World` へ欄が増えたとき同じ手順を繰り返す。再発を機械的に検出する試験を追加した。生出力は[第45ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND45_WORLD_FIELD_COVERAGE_2026-11-10/README.md)にある。

### 実測: 17欄のうち3欄が読まれていない

`ir.World` の全欄について、`index.Build` が `w.<欄>` を参照するかを機械的に数えた。

```text
読む   : Plugins Bundles Semantics Applications Databases Persistence
         Migrations MigrationProviders ApplicationReleases DatabaseReleases
         SolutionReleases Environments Queries Bindings        (14)
読まない: HeaderDetailContractQueryBindings
         ContractQueryExecutorBindings
         ContractQuerySQLRealizations                            (3)
```

**読まれない3欄は、第43ラウンドで手作業で特定した3種と完全に一致した。** 数え方の裏付けになった。

### 追加した試験

`internal/index/world_field_coverage_test.go` の2件。`reflect` で全欄を列挙し、`worldFieldCoverage` に無い欄があれば落ちる。逆方向（表にあるが World に無い欄）も落ちる。未読の欄には**理由を必須**にした。

**「読まれていない」を失敗にせず、明示を要求する形**にした。plugin・release・environment のように参照グラフの subject ではない欄が正当に存在するため。

変異2種（未登録の欄を追加／未読の理由を削除）が両方落ちることを確認した。

### この試験が保証しないこと

```text
ir.World --[この試験が見る]--> index.Build --[見ていない]--> 参照グラフ
```

**「読む」と書いた欄の内容が辺になるかは見ていない。** `Persistence` は「読む」だが、`#4001` のとおり列対応は辺になっていない（`Mapping.Columns` を索引が捨てている）。つまり `#4001` の穴はこの試験では捕まらない。**半分だけ塞いだ。**

次の段（entry 型が World の下位構造を落としていないか）は型ごとの判断が要るので、別の設計として扱うのが妥当と考えている。

## 49. 第46ラウンド（2026-11-10）: 索引の entry 型が World の下位構造を捨てていないかを検査で固定した

第45ラウンドで「半分だけ塞いだ」と書いた2段目を塞いだ。生出力は[第46ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND46_ENTRY_FIELD_COVERAGE_2026-11-10/README.md)にある。

### 実測: `PersistenceIndexEntry` は10欄のうち6欄を捨てている

| 型 | 欄 |
| --- | --- |
| `persistence.Mapping`（World 側） | `ID`・`Database`・`SemanticData`・`Table`・`Columns`・`RelationStorage`・`PrimaryKey`・`UniqueConstraints`・`Indexes`・`ForeignKeys`（10） |
| `PersistenceIndexEntry`（索引側） | `Mapping`・`Database`・`SemanticData`・`Table`（4） |

対照として `realization.CustomGoBinding` → `BindingIndexEntry` は2欄とも保持し、`Adapter`・`Hook` を加えている（捨てていない）。

### 追加した試験

`internal/index/entry_field_coverage_test.go`。各 source 型の全欄が entry 型に在るか、`renamed`／`dropped` に記録されているかを検査する。**捨てている欄には理由を必須**にした（第45ラウンドと同じ方針）。`ID` が `Mapping` に改名されている事実も表に記録した。

変異3種（未登録の欄追加／`Columns` の dropped 行削除／`ID` の rename 行削除）がすべて落ちることを確認した。

### これで2段とも塞がったが、#4001 は直っていない

```text
ir.World --[第45ラウンド]--> index.Build --[第46ラウンド]--> entry 型
```

**両方の段が「判断を書かなければ通らない」になった。** しかし `#4001` の欠陥（列対応が辺にならない）は残る。今は理由付きで記録されているだけで、`trace` は依然として列対応を返さない。**検出を完成させ、修正は設計判断として残した。**

`database` は `SupportedSubjectKinds` に無いため、辺を作るには kind の追加も伴う。私は材料を提示するに留める。

## 50. 第47ラウンド（2026-11-10）: trace が realizes 辺を2回返す（起票 → 解消）

計画 §5 の残った問い（「発見の粒度」「『効果的』の測り方」）に答えるため、設計者の問いに何回の CLI 呼出しで答えるかを測った。その過程で、応答に同一の辺が2行含まれることに気づいた。生出力は[第47ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND47_DUPLICATE_REALIZES_EDGE_2026-11-10/README.md)にある。

### 設計の問いは3呼出しで答えられた（ただし1つ目が誤っていた）

「どの application が `security.authenticate` を実装し、何を受け取って何を返すか」は `trace -direction incoming` → `trace -mode full` → `inspect` の3回で答えられた。**ただし1回目の応答が正しくなかった。**

```text
total: 2
  [0] application order_entry -realizes-> semantic-capability security.authenticate
  [1] application order_entry -realizes-> semantic-capability security.authenticate
```

`world` の `customGoBindings` は4件（各 capability 1件）なので宣言の重複ではない。全 subject を走査すると、**重複するのは `realizes` だけ**（6 subject）で、他の15関係は重複しない。

### 原因: 2つの経路が同じ辺を作っていた

| 場所 | 実装 |
| --- | --- |
| `internal/index/index.go:488` | `d.DeclaredDependencies` に追加（#3989、私の修正） |
| `internal/modelref/derivedbridge/projection.go:117` | `d.CustomGoBindings` を直接走査（`8219cc3d4`） |

`addEdge` は `nodes` の存在だけを見て `Graph.Edges` に無条件で追加していたため、同じ辺が2行になった。

### PR の状態とコミットの所在は別だった

第43ラウンドで「両方入れると二重になる」と #3994 にコメントした。それが実現していた。ただし**当時の私の状態の読み方が誤っていた**。

```bash
$ gh pr view 3994 --json state,mergedAt     # CLOSED, merged=null
$ git log --oneline origin/main -S "range d.CustomGoBindings" -- internal/modelref/derivedbridge/projection.go
# 8219cc3d4    ← main に在る
```

**PR が閉じられていればコミットも入っていない**と暗黙に仮定していた。**PR の状態ではなく `git log -S` で確認すべきだった。** 第39ラウンドと同じ根（検証手段の選択ミス）である。

### 解消

[#4024](https://github.com/hat47x/tei-platform/issues/4024) として起票した。私が示した3案のうち、**`addEdge` に重複排除を入れる根本案**が採られ、`102e5fa09`（[#4038](https://github.com/hat47x/tei-platform/pull/4038)）で修正された。`projectionUnresolved` の重複も同時に畳まれた。

| 時刻（UTC） | 出来事 |
| --- | --- |
| 06:07:36 | 私が起票 |
| 07:37:14 | 修正コミット |
| 08:22:25 | Issue クローズ |

**起票から解消まで約2時間15分。** 私は修正を書いていない。修正後の `main`（`735f7278d`）で実測し、`total: 1` / `[0] order_entry - realizes` を確認した。

### この1件で確認できたこと

起票の内容（再現手順・原因の特定・3案の比較・`addEdge` が根本という指摘）が、そのまま修正方針に使われた。**分析を渡せば、修正は他者が進められる**という分業が成立した形である。

## 51. 第49ラウンド（2026-11-10）: データ層のkindがノードにならず、辺が全て落ちる

#4001 の解消を試みたが、**着手前の再実測で自分の主張が過大だったことが分かった**。生出力は[第49ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND49_DATA_LAYER_UNMATERIALIZED_2026-11-10/README.md)にある。

### 訂正: `tei world` は既に答えていた

#4001 で私は「CLI で答えられない」と書いた。**`trace` だけを試して一般化したのが誤りだった。**

```text
tei world -workspace reference/workspace
  FOUND: sales.order.total -> sales_core.public.orders.total_amount
  mappings=2 columns=11
```

`persistenceMappings` は列対応を含めて出力される。**「この属性はどの列か」は既に CLI で答えられる。** `trace` が運ばないのは事実なので、Issue は #4068 の依存として残した。

### 根本原因: database 系がノードにならない

`order_entry` は `database sales { target sales_core }` を宣言し、索引も `targets-database` 辺を宣言しているのに、trace には出ない。

```text
total: 14  unresolved: 0
relations: {owns-pattern:5, realizes:3, uses-validation:3, uses-semantic:3}
targets-database present? NO
```

`projectionUnresolved` に `unmaterialized-to:database:sales_core` などがあった。72 subject を走査した結果:

```text
sum of trace.unresolved across them: 0
distinct projectionUnresolved messages: 12
  unmaterialized-from/to database-contract        216 each
  unmaterialized-from/to database                 144 each
  unmaterialized-to    database-contract-query     72
```

**12種の未解決参照が 72 subject すべてで報告され、それでも `trace.unresolved` は 0。**

### 原因は2つ

| 原因 | 内容 |
| --- | --- |
| (a) | `SupportedSubjectKinds` に database 系が無く、索引は database ノードを作らない。端点が無い辺は必ず落ちる |
| (b) | `TraceDirect` は `graph.Edges` を走査するので、投影で落ちた辺を数えられない |

### 影響: 7ラウンド見落としていた

私は第41〜47ラウンドで `unresolved: 0` を見て正常と判断し続けた。実際には12種の未解決が常にあった。**この表示は「正常」ではなく「何も見ていない」だった。** これが #4001 の根本原因を隠していた。

### 起票

[#4068](https://github.com/hat47x/tei-platform/issues/4068)。4案を示し、**B（ノードは作るが subject-kind には加えない）+ D（`unresolved` に投影の取りこぼしを含める）**を推した。A は `trace` の subject-kind が公開契約で、`tools/reference-mcp-readonly-adapter/subject_kind_enum_test.go` が `len(TraceSubjectKinds) != 10` を固定しているため外部ツールも同時に直す必要がある。C（辺を宣言しない）は採るべきでない — 見えないという判断なら `AuthorityLimits` に書くべきで、黙って宣言して落とす現状は誰にも利益がない。

## 52. 第50ラウンド（2026-11-10）: データ層のノードを materialize し、未解決を12件から1件にした

第49ラウンドで起票した [#4068](https://github.com/hat47x/tei-platform/issues/4068) を解消した。生出力は[第50ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND50_DATA_LAYER_MATERIALIZED_2026-11-10/README.md)にある。

### 実装前に読んだこと

| 確認 | 結果 |
| --- | --- |
| 誰かが着手済みでないか | `gh pr list` に該当なし |
| 案 B（ノードのみ、kind には加えない）は可能か | **不可**。`supports_kind_test.go` が「`SupportsSubjectKind` は `FromIndex` が materialize する集合と一致すべき」と明記 |
| kind を増やすと何が固定されているか | `subject_kind_enum_test.go` の `len != 10`、`trace_workspace.go` の拒否メッセージ |
| 公開値は単一情報源か | はい。`commands`・`-h`・MCP adapter は全て `TraceSubjectKinds` を参照 |

案 B は既存の不変条件に反するため採らず、**案 A** を実装した。

### 修正

`projection.go` に `endpointOnlyKinds`（`database`・`database-contract`・`database-contract-query`）を置き、依存リストが名前を挙げている端点を `addEdge` の前に materialize する。`SupportedSubjectKinds` に3種を追加し、固定値（10→13）と拒否メッセージを同時に更新した。**公開値は単一情報源なので `commands` と `-h` は自動で追随した。**

### 結果

| | 修正前 | 修正後 |
| --- | --- | --- |
| `order_entry` outgoing の `total` | 14 | **19** |
| `targets-database` | なし | **2** |
| `requires-contract` | なし | **3** |
| `projectionUnresolved` | 12件 | **1件** |

`trace -subject-kind database -subject-id sales_core` も動くようになった（修正前は `UNSUPPORTED_SUBJECT_KIND`）。残った1件は第42ラウンドで見つけた「存在しない capability への束縛」で、ワークスペース側の不整合。

### 試験と回帰

`data_layer_test.go` の3件。変異2種（端点 materialize の削除／kind 一覧からの削除）が両方落ちることを確認した。`derivedbridge` を import する全11パッケージが ok（`cmd/tei` 165.9s、`reference-shared-acceptance` 80.3s、MCP adapter 33.9s を含む）。

### 残した欠陥

**`trace.unresolved` が投影の取りこぼしを数えられない点は未修正。** 今回は落ちる辺を12→1に減らしただけで、`TraceDirect` が `graph.Edges` しか走査しない構造は変わっていない。「穴を塞いだ」ではなく「**穴を1つに絞った**」と記録する。`inspect` の受理種は12のままで、`trace` と食い違う状態も残る。

## 53. 第51ラウンド（2026-11-10）: 設計作業をCLIだけで完遂し、`pattern` の種別診断を改善した

- 対象: [#4082](https://github.com/hat47x/tei-platform/issues/4082)（起票・本ラウンドで解消）。

第41〜50ラウンドは「モデルにあるが参照グラフに無い」型の追跡に集中した。本ラウンドは**実際の設計作業**に戻り、CLI の診断だけを頼りに新機能を設計できるかを試した。生出力は[第51ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND51_PATTERN_KIND_DIAGNOSTIC_2026-11-10/README.md)にある。

### 設計演習

`security.authenticate` の逆操作（失効）を、`reference/workspace` の複製に追加した。

| # | 操作 | 応答 |
| --- | --- | --- |
| 1 | capability に `std.date-time` | `PARSE_ERROR invalid canonical id`（`file:5:30`） |
| 2 | `std.nonexistent` | `UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`（参照元を明示） |
| 3 | `std.datetime` | `ok` |
| 4 | `pattern order_entry.revoke { }`（種別なし） | **`PARSE_ERROR unexpected token "{"`** |
| 5 | 種別 `bogus` | `unsupported application pattern kind "bogus"` |
| 6 | 種別 `command` | `ok` |
| 7 | `realize ... with custom go` | `ok` |

設計は完遂でき、グラフに正しく現れた（`security.revoke` の total 6。`realizes`・`capability`・`outcome`×2・`input`×2）。application 側（`owns-pattern`・`realizes`）と pattern 側（`capability`）からも辿れる。

### 摩擦点は語彙の列挙だった

型の診断は `file:line:col` と参照元を出して高品質だった。**`pattern` の種別だけが手がかりを出さなかった。** 位置は正確だが「種別が必要」とも「どんな種別があるか」とも言わず、CLI から種別集合を知る手段も無かった。私は `reference/workspace` を `grep` して `browse`・`record`・`reference`・`command`・`header-detail` を割り出した。

### 修正

`internal/application/model.go` に `PatternKinds` を置き、`Valid()` がそれを読むようにした（診断文と受理集合の単一情報源）。`internal/syntax/application_pattern.go` で、種別なしと不正種別の両方で一覧を出すようにした。

```text
変更前: unexpected token "{"
変更後: pattern order_entry.revoke requires a kind before its body;
        valid kinds are browse, record, reference, command, header-detail
```

受理する構文は変えていない。変異2種（種別チェックの削除／`command` の脱落）が両方落ちることを確認した。`pattern` 種別を参照する**全14パッケージ**が ok（`cmd/tei` 125.7s、`reference-shared-acceptance` 76.8s）。

### 残した問い

- ~~`std` 型の一覧は依然として CLI から引けない~~ → **第52ラウンドで訂正。この記述は誤りだった。**`model catalog` は std 型12件を返し、`inspect -subject-kind semantic -subject-id std` は種類付きで列挙し、`model locate` も引ける。私の探査用ワークスペースがロードに失敗していたため `model catalog` が0件を返し、それを「std が無い」と誤読した。残る欠陥は別で、`invalid canonical id` が文字規則を言わない点（第52ラウンドで修正）。capability・data・interaction の語彙にも同じ問いが残る。

## 54. 第52ラウンド（2026-11-10）: 自分の誤りを訂正し、`invalid canonical id` に文字規則を載せた

第51ラウンドで「`std` 型の一覧は CLI から引けない」と記録した。本ラウンドはその解消に着手する予定だったが、**着手前の再実測でその主張自体が誤りだと分かった**。生出力は[第52ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND52_ID_RULE_AND_CORRECTION_2026-11-10/README.md)にある。

### 訂正: `std` 型は CLI から引ける

| 経路 | 結果 |
| --- | --- |
| `model catalog` | `std.` 始まりの `semantic-type` が **12件** |
| `inspect -subject-kind semantic -subject-id std` | **12件**、各 `kind=primitive` |
| `model locate -subject-kind semantic-type -subject-id std.datetime` | `ok=true` |

**誤った理由**: 第51ラウンドの探査用ワークスペースに解析エラーを残したまま `model catalog` を実行し、0件を得た。それを「std がカタログに無い」と読んだ。実際は**ワークスペースのロード自体が失敗**しており、`inspect` は `WORKSPACE_LOAD_FAILED` と答えていた。空配列だけを見て判断した。

**原文は消さずに残した。** 計画 §53 は打ち消し線＋訂正に置換、証拠 `53-not-done.txt` は原文を保持したまま `CORRECTION` 節を追記、#4082 にも訂正コメントを付けた。

### 残っていた実際の欠陥

`std.date-time` の診断は `invalid canonical id "std.date-time"` で**文字規則を言わない**。著者は「型が無い」のか「文字が不正」なのか区別できない。規則は `core/identity/id.go` の `validCanonicalID` に在るのに、届いていなかった。

```text
変更前: invalid canonical id "std.date-time"
変更後: invalid canonical id "std.date-time"
        (each dot-separated segment must match [a-z][a-z0-9_]*)
```

`ParseLocalName` も同様。既存の `id_equivalence_test.go` がエラー文字列を厳密比較していたため、参照実装側の文面も同時に更新した（固定している主眼は「受理する文字列集合の一致」で、それは不変）。

### 試験

`id_rule_diagnostic_test.go` の3件。特に `TestTheQuotedRuleMatchesTheAcceptedLanguage` は、**診断が引用する規則が実際の受理言語と一致すること**を固定する。変異2種（規則の削除／**誤った規則**への差し替え）が両方落ちることを確認した。後者は「診断が嘘をついても通らない」ことを示す。

`invalid canonical id` を参照する19箇所は `strings.Contains` なので文面追加で壊れない。`core/identity`・`plugin/...`・`syntax`・`workspace`・`operations`・`realization`・`reference-durable-run-golden` がすべて ok。

### 調べたが欠陥ではなかったこと

`attribute Bad-Name type std.text` が `ok` になったので疑ったが、`SymbolToSegment("Bad-Name") == "bad_name"` で、**記号は表示名であり正規化される**仕様だった。起票していない。

### 位置付け

**公開済みの主張を測り直して訂正した回**である。原因は**壊れた探査状態から一般化したこと**で、第43ラウンド（PR の状態だけを見た）・第49ラウンド（`tei world` を試さず一般化した）と同じ型の**3回目**。今回は「解消に着手する前にまず主張を測り直す」を実行したことで、公開後の1ラウンドで捕まえられた。

## 55. 第53ラウンド（2026-11-10）: 閉じた語彙の診断が有効値を挙げるようにした

第52ラウンドで `pattern` の種別を診断で列挙した。同じ型が他の語彙にもあるかを実測し、3件を修正して残り17件を起票した。生出力は[第53ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND53_VOCABULARY_DIAGNOSTICS_2026-11-10/README.md)にある。

### 観測（修正前）

| 語彙 | 診断 | 有効値を挙げるか |
| --- | --- | --- |
| storage type | `has invalid storage type "NUMBERISH"` | **いいえ** |
| nullability | `has invalid nullability "maybe"` | **いいえ** |
| access mode | `has invalid access mode "read-write-nothing"` | **いいえ** |

いずれも `file:line:col` は出るが、有効値が分からないため著者はソースか既存の `.tei` を読む必要があった。

### 修正

各語彙に値のスライス（`persistence.StorageTypes`・`persistence.Nullabilities`・`database.Accesses`）を置き、`Valid()` がそれを読む。診断は `validValues` ヘルパで列挙する。

```text
has invalid storage type "NUMBERISH";
  valid values are int64, varchar, text, datetime-tz, decimal, json
has invalid nullability "maybe"; valid values are required, optional
has invalid access mode "read-write-nothing"; valid values are read, write, read-write
```

試験は3件（診断が値を名指す／語彙リストと `Valid()` の一致×2）。変異2種（診断から一覧を削る／`StorageTypes` から `text` を落とす）が両方落ちることを確認した。`cmd/tei`（233.9s）を含む全対象が ok。

### 残り17件を起票した

[#4094](https://github.com/hat47x/tei-platform/issues/4094)。`internal/validation/validation.go` を実測し、同じ形の診断が17件残ることを記録した（`INVALID_PLUGIN_RUNTIME`・`INVALID_SEMANTIC_RELATION_CARDINALITY`・`INVALID_DATABASE_OWNERSHIP`・`INVALID_ROLLOUT_STRATEGY` など）。

**1ラウンドでまとめて直さなかった理由**: 17件は語彙の定義が `plugin`・`semantic`・`database/release`・`deployment`・`releaseplan` に分散し、それぞれに単一情報源の追加が要る。実測した3件を先に通し、残りを Issue にした。

`INVALID_APPLICATION_RELEASE_DATABASE_ACCESS` は `database.Accesses` を再利用できるため、次に着手するなら最も容易。

## 56. 第54ラウンド（2026-11-10）: 語彙診断の第2弾と、未検証だった疑問の解消

第53ラウンドで残した2つを処理した。生出力は[第54ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND54_VOCABULARY_BATCH2_2026-11-10/README.md)にある。

### 未検証の疑問は「欠陥なし」だった

第52ラウンドで `std` について「引けない」と誤ったため、同じ型の誤りが残っていないかを先に実測した。

| 対象 | 不正な語を書いたときの診断 |
| --- | --- |
| `capability` ブロック | `expected input, output, outcome, effect, or emptyPolicy` |
| `data` ブロック | `expected attribute, relation, candidate-key, or functional-dependency` |
| `interaction` ブロック | `expected item, navigate, or command in interaction` |

**いずれも受理する語を列挙している。** 第51〜53ラウンドで「同じ問いが残る」と書いたのは**過度な一般化**だった。`std` は「型名という値の集合」の話で、ブロック内キーワードとは性質が違う。

### #4094 の第2弾: 4件を修正

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_APPLICATION_RELEASE_DATABASE_ACCESS` | access mode | read, write, read-write（`database.Accesses` を再利用） |
| `INVALID_DATABASE_OWNERSHIP` | ownership | managed-here, external-observed |
| `INVALID_SEMANTIC_TYPE_KIND` | type kind | primitive, alias |
| `INVALID_SEMANTIC_RELATION_CARDINALITY` | cardinality | one, many |

`database.Ownerships`・`semantic.TypeKinds`・`semantic.Cardinalities` を追加し、各 `Valid()` がそれを読む。

**`INVALID_SEMANTIC_TYPE_KIND` は CLI から到達できない。** `type` の種別は構文（`from` の有無）から導出されるため著者が不正値を書けない。診断文は正しいが CLI では観測できない。この差を明記した。

変異2種（ownership 診断から一覧を削る／`Cardinalities` から `many` を落とす）が両方落ちることを確認した。`cmd/tei`（124.9s）を含む全対象が ok。

### 残り

#4094 の17件のうち4件を直したので**13件**が残る。`plugin`・`migration`・`deployment`・`releaseplan` 側の語彙で、それぞれ単一情報源の新設が要る。

## 57. 第55ラウンド（2026-11-10）: 語彙診断の第3弾、plugin 系統5件

#4094 の残り13件のうち、`plugin` にまとまっている5件を処理した。生出力は[第55ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND55_VOCABULARY_PLUGIN_2026-11-10/README.md)にある。

### 修正した5件

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_PLUGIN_RUNTIME` | runtime kind | builtin, process |
| `INVALID_PLUGIN_SANDBOX_POLICY` | sandbox policy | none, preferred, required（**または省略**） |
| `INVALID_PLUGIN_CAPABILITY_KIND` | capability kind | 7種すべて |
| `INVALID_PLUGIN_EXTERNAL_SCOPE` | external scope | editor, build, test, runtime, migration |
| `INVALID_PLUGIN_EXTERNAL_KIND` | external kind | toolchain, runtime, language-package, tool |

`plugin.RuntimeKinds`・`SandboxPolicies`・`CapabilityKinds`・`ExternalScopes`・`ExternalKinds` を単一情報源として追加し、各述語がそれを読む。

### sandbox だけ扱いが違う

`SandboxPolicy.Valid()` は**空文字も受理する**（「宣言していない」の意味）。そこで一覧には空を含めず、診断文を `valid values are none, preferred, required (or omit the policy)` とした。空を選択肢として並べると「空を書け」と読めるため。この区別を試験で固定した。

**5件すべて CLI から到達できた。** 前ラウンドの `INVALID_SEMANTIC_TYPE_KIND` と違い、到達不能なものは無い。

変異3種（external scope の一覧削除／`SandboxPolicies` への空の追加／`CapabilityKinds` から1件削除）がすべて落ちることを確認した。`cmd/tei`（195.7s）を含む全対象が ok。

### 残り8件

#4094 は 17→13→8 件。残りは `migration`（2件）・`releaseplan`/`deployment`（4件）と、語彙ではなく構造を検証する `INVALID_PLUGIN_ARTIFACT` 等。

## 58. 第56ラウンド（2026-11-10）: 語彙診断の第4弾、migration と release plan の6件

#4094 の残り8件のうち、`migration` と `releaseplan`/`release` の6件を処理した。生出力は[第56ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND56_VOCABULARY_MIGRATION_RELEASE_2026-11-10/README.md)にある。

### 修正した6件

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_MIGRATION_RECOVERY` | recovery strategy | forward-fix, explicit-rollback, not-reversible |
| `INVALID_MIGRATION_STEP_KIND` | migration step kind | schema, data, verify |
| `INVALID_DATABASE_RELEASE_DATA_READINESS` | data readiness | ready, preparing, not-ready, unknown |
| `INVALID_SOLUTION_RELEASE_STEP_KIND` | solution step kind | database-release, application-release, application-retire, database-gate |
| `INVALID_SOLUTION_RELEASE_PHASE` | phase | expand, populate, transition, rollout, contract, verify, other |
| `INVALID_ROLLOUT_STRATEGY` | rollout strategy | direct, canary, blue-green, gradual（**または省略**） |

`migration.RecoveryStrategies`・`StepKinds`・`release.DataReadinesses`・`releaseplan.Phases`・`RolloutStrategies`・`StepKinds` を単一情報源として追加。`RolloutStrategy` は空も受理するため、sandbox と同じく一覧に載せず `(or omit the strategy)` とした。

### 到達しない診断が1件あった

`INVALID_MIGRATION_STEP_KIND` は CLI から到達しない。migration の step は `schema`／`data`／`verify` のブロックとして書くため、未知の語は**構文エラーが先に出る**。

```text
migration probe_step3 { ... gibberish sql postgres { ... } }
  -> PARSE_ERROR expected database, parent, recovery, schema, data, or verify
```

著者が不正な step kind を書く経路が無い。診断文は正しいが CLI では観測できない（第54ラウンドの `INVALID_SEMANTIC_TYPE_KIND` と同じ性質）。**6件のうち5件は CLI で確認できた。**

変異3種（phase の一覧削除／`RolloutStrategies` への空の追加／`Phases` から `verify` の脱落）がすべて落ちることを確認した。`cmd/tei`（409.5s）を含む全対象が ok。

### #4094 の状況

起票時の17件は 17→13→8→2 件。残り2件は語彙ではなく構造の検証（`INVALID_PLUGIN_ARTIFACT` 等）で本 Issue の対象外。**語彙系は本ラウンドで完了した。**

## 59. 第57ラウンド（2026-11-10）: 語彙改善後に設計演習を再試行し、release 系の可視性欠陥を検出

第56ラウンドで「次は実際の設計作業を再試行し、改善が効いているかを測る」と書いた。そのとおりに実行した。**今回はソースを読まず、CLI の診断だけを頼りに設計した。** 生出力は[第57ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND57_DESIGN_REEXERCISE_2026-11-10/README.md)にある。

### 設計課題と経過

> `sales_core` に索引を追加する migration、それを含む database release 5.0.0、それを配備する solution release を追加する。

recovery strategy・migration step kind・data readiness・solution step kind/phase/strategy の有効値を知らない状態から始めた。

| Attempt | CLI の応答 |
| --- | --- |
| 1 | `PARSE_ERROR expected schema-fingerprint, includes, provides, or data-readiness` → `includes` だと分かる |
| 2 | `PARSE_ERROR expected "migration"` → `includes migration <id>` の形だと分かる |
| 3 | **5つの語彙エラーが一括で返り、それぞれ有効値を名指し**。加えて `ROLLOUT_POLICY_ON_NON_APPLICATION_STEP`（strategy は application step のみ） |
| 4 | `ok` |

**修正3回で設計が通った。ソースは一度も読んでいない。**

### 改善の効果

| 項目 | 第51ラウンド（改善前） | 本ラウンド（改善後） |
| --- | --- | --- |
| 語彙の入手方法 | `grep` でソースから | **CLI の診断から** |
| 語彙あたりの往復 | 語彙ごとに推測→失敗 | **5語彙を1回で同時に取得** |
| ソース参照 | 必要だった | **不要** |

**語彙診断の改善は、設計作業の往復を実際に減らした。**

### 検出した欠陥: release 系が「モデルを見る」系に出ない

設計は通ったが、追加した3つの成果物を `model` 系で確認できなかった。

| コマンド | migration | database-release | solution-release |
| --- | --- | --- | --- |
| `validate` | 扱う | 扱う | 扱う |
| `world` | **返す** | **返す** | **返す** |
| `model catalog` | 出ない | 出ない | 出ない |
| `model overview` | 出ない | 出ない | 出ない |
| `inspect` / `trace` | `UNSUPPORTED_SUBJECT_KIND` | 同左 | 同左 |

`model overview` は `sectionTotal: 8`（application 2・query 1・semantic 5）を返し、**database・environment・migration・release のセクションが1つも無い。**

**正確には「答えられない」のではない。** `tei world` は3つの問いすべてに答えた（release が含む migration、solution release の step、migration の recovery と step）。**`world` を知っている必要がある**という点が摩擦で、私は JSON を手で解析して確認した。

[#4128](https://github.com/hat47x/tei-platform/issues/4128) として起票した。5案を示し、**C（`inspect` の受理種を広げる）+ E（`overview` の対象範囲を明示する）が最小**と書いた。A（catalog に加える）は catalog の名前空間フィルタ設計に触れるため別判断。

## 60. 第58ラウンド（2026-11-10）: #4128 の C 案。`inspect` で migration・database release・solution release を読む

第57ラウンドで起票した [#4128](https://github.com/hat47x/tei-platform/issues/4128) のうち、**C 案（`inspect` の受理種を広げる）**を実装した。生出力は[第58ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND58_INSPECT_DELIVERY_2026-11-10/README.md)にある。

### 実装

`InspectionSubjectKinds` に3種を追加し、`inspectCanonical` に3つの case を足した。

```go
"migration", "database-release", "solution-release",
```

`commands` と `-h` は単一情報源を読むため、15種に追随している（個別更新は不要）。MCP アダプタの enum ピンは 12→15。

### subject ID の設計判断

当初は `<owner>@<version>`（`sales_core@4.2.0`）にしたが、**`INSPECTION_PROVIDER_INVALID: inconsistent projection` で拒否された**。`ValidateInspectionProjection` は「canonical の最上位 `id` が要求 ID と一致」を要求し、release 構造体の `id` は owner だからである。

**安全不変条件は緩めず、subject を owner にした。** 射影は「その owner の全バージョン」を返す。

```go
type releaseSet struct {
	ID       string               `json:"id"`
	Releases []release.Definition `json:"releases"`
}
```

`id` が要求 ID と一致するので不変条件を満たし、`@` の規約を発明せずに済む。

### 実測

```text
migration        20260826_001  -> ok, id=20260826_001, keys: database,id,recovery,steps
database-release sales_core    -> ok, id=sales_core, versions: 4.0.0,4.1.0,4.2.0
solution-release order_rollout -> ok, id=order_rollout, versions: 2026.8.27
database-release nope_core     -> SUBJECT_NOT_FOUND
```

既存種の回帰なし（`semantic-data:sales.order` は `sourceStatus: indexed` のまま）。

**限界**: 新3種の `sourceStatus` は `not-indexed`。Source Index が migration・release の参照を記録していないため、canonical と fingerprint は返るが source location は返らない。`trace` も同じ根で対象外。

### 試験と変異

4変異のうち **M1（広告したが dispatch 無し）と M3（空集合を成功として返す）は第1版で素通りした**。広告リストと受理述語が同じリストを読むだけ、not-found が1種のみだったため。広告と実宣言の突き合わせ、2種の not-found を足して初めて捕捉。M2（`id` をバージョンにする）と M4（case 名の変更）は当初から捕捉。

`./internal/operations`・`./tools/reference-mcp-readonly-adapter`・`./cmd/tei`（121.5s）が ok。

## 61. 第59ラウンド（2026-11-10）: #4128 の E 案。`model overview` が自分の対象範囲を明示する

第58ラウンドで C 案を実装したのに続き、**E 案（対象範囲の明示）**を実装した。生出力は[第59ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND59_OVERVIEW_SCOPE_2026-11-10/README.md)にある。

### 実装

応答に `sectionScope` を足した。3つとも**計算で出す**ので、説明が実装からずれない。

```go
type ModelSectionScope struct {
	RootsAre        string   `json:"rootsAre"`
	CoveredKinds    []string `json:"coveredKinds"`
	NotCoveredKinds []string `json:"notCoveredKinds"`
}
```

`coveredKinds` は catalog の entries から集め、`notCoveredKinds` は `declaredLayerKinds`（14層）と World の件数から「宣言があるのに catalog が載せていない種」を出す。`-h` にも同じ趣旨を書いた。

### 実測

```text
sectionTotal: 8
rootsAre: catalog-root-entries
coveredKinds: application, application-pattern, query, semantic, semantic-attribute,
              semantic-capability, semantic-data, semantic-relation, semantic-type,
              semantic-validation
notCoveredKinds: plugin, bundle, database, persistence-mapping, migration,
                 migration-provider, application-release, database-release,
                 solution-release, environment, custom-go-binding,
                 header-detail-contract-query-binding, contract-query-executor-binding,
                 contract-query-sql-realization
```

**導出であることの確認**: 配備層を消した写しでは `notCoveredKinds` が14件→3件に縮む。固定文言ではない。

### 恒真な試験を1つ削除した

最初に「2つの一覧が重複しない」試験を書いたが、**変異で壊せない**ことが分かった。`sectionScope` は `covered[layer.kind]` が真なら `continue` するため、被覆済みの種が `notCoveredKinds` に入る経路が構造的に無い。表に `application` を足しても一覧は変わらない。

**反証できない試験は偽の安心を与えるので削除した。** 残した3試験（範囲の明示・根の一致・層の会計）はいずれも変異3種（一覧を空にする／表から migration を落とす／`rootsAre` を偽る）で落ちることを確認した。

`./internal/operations` と `./cmd/tei`（109.6s）が ok。

### #4128 の残り

C（第58ラウンド）・E（本ラウンド）が完了。残りは A（catalog に加える。名前空間フィルタ設計に触れる）・B（overview にセクションを加える）・D（専用コマンド）。

## 62. 第60ラウンド（2026-11-10）: 設計演習の第2回。縦の一連を CLI で設計し、application-release の欠落を検出

目的文は「再びドッグフーディングに戻る」ことを求めている。第58・59ラウンドは道具側だったので、本ラウンドは設計演習に戻り、改善の効果を測った。生出力は[第60ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND60_DESIGN_VERTICAL_2026-11-10/README.md)にある。

### 設計課題と往復

> `returns_intake` を browse パターンで作り、索引 migration、database release、solution release を加え、CLI で読み返す。

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected database, uses, or binds` | `semantic` ではなく `uses` |
| 2 | `expected semantic or validation after uses` | `uses semantic <ns>` |
| 3 | `expected database, uses, or binds` | パターンは application 本体に書かない（**置き場所は教えない**） |
| 4 | `browse pattern ... requires query` | browse には query が要る |
| 6 | `SOLUTION_RELEASE_NOT_EXECUTABLE ... application release not found` | application release が要る |
| 7 | `expected source-revision or database` | `datasource` ではなく `database` |

**アプリ層3往復、配備層2往復。8回中7回は CLI の診断だけで進んだ。**

Attempt 3 だけは CLI で詰まった。診断は「そこに書くな」とは言うが「どこに書くか」は言わない。`world` も `inspect` も既存のものしか返さないため、無い構文の置き場所は引けない。**構文の配置を引くコマンドが無い**という穴である（語彙＝値の集合は診断が教えるが、配置は教えない）。

### 読み返し（第58・59ラウンドの検証）

```text
model overview: sectionTotal 8 -> 10
  application returns_intake: セクションに現れる
  query returns_intake.returns_list: セクションに現れる
```

`inspect` は7成果物のうち6つを返した。**`application-release` だけ `UNSUPPORTED_SUBJECT_KIND`。** 今回まさに自分で作った種で、第58ラウンドの取りこぼしだった。

### 修正

`application-release` を追加（subject は application、射影は全バージョン）。受理種は 15→16。

```text
application-release returns_intake -> ok, versions ['1.0.0']
```

**設計した7成果物すべてが CLI で読み返せるようになった。**

変異1種（dispatch を外す）は2つの試験で落ちた。うち `TestEveryAdvertisedKindWithADeclarationResolves` は第58ラウンドで足した**種に依存しない**検査なので、新しい種を足しても試験を書き換えずに捕捉できた。

### 起票しなかった摩擦

`UNBOUND_DATASOURCE` 警告（query の datasource が環境に束縛されていない）は、何が足りないかは言うが何を書けばよいかは言わない。**今回は `ok`（警告のみ）で先に進み、起票もしなかった。** 一度しか踏んでおらず、正しい書き方を特定できていないため。次に踏んだら起票する。

## 63. 第61ラウンド（2026-11-11）: 構文の配置を教える。パターン種を application 本体に書いたとき

第60ラウンドで記録した「構文の配置を引くコマンドが無い」という穴のうち、**実際に踏んだ1点**を測り直して直した。生出力は[第61ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND61_SYNTAX_PLACEMENT_2026-11-11/README.md)にある。

### 修正前の実測

`tei commands` の21コマンドに構文・文法を返すものは無い。そして**パターン5種すべてが、でたらめな語と同じ診断**になった。

```text
browse / record / reference / command / header-detail  -> expected database, uses, or binds
frobnicate                                             -> expected database, uses, or binds
```

**誤った配置と打ち間違いが区別できない。**

### 修正

`internal/syntax/parser.go` の application 本体の `default:` で、語が `application.PatternKinds` に含まれるかを先に見る。

```text
"browse" starts an application pattern, which is not declared in the application body;
declare it as "pattern <application>.<id> browse { ... }" in its own file
```

`application.PatternKinds` は第52ラウンド（#4082）で単一情報源として作ったものなので、パターン解析器が受理する種と取り残されない。**試験もリストを回す**ので、種が増えれば自動で対象になる。

未知の語（`frobnicate`）は汎用メッセージのまま。既存の2つのピン（`internal/syntax/error_test.go`・`internal/workspace/source_diagnostic_test.go`）は無変更で通る。正しい配置も `ok` のまま。

変異3種（分岐を削る／2種だけ書き写す／汎用に戻す）がすべて落ちることを確認した。特にM2は「単一情報源を使わず書き写した」場合を模しており、**3種目で落ちる**。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei`（101.9s）が ok。

### 残った穴

**構文の配置を一般的に引く手段は無いままである。** 直したのは1ケースだけで、「正しい書き方を知らない人が、正しい書き方を知るために間違える必要がある」という構造は残る。

[#4169](https://github.com/hat47x/tei-platform/issues/4169) として起票し、4案を示した。**A（今回の手法を、既存の単一情報源がある場所から順に広げる）**が現実的で、B・C（構文一覧コマンド）はDSL全体の設計判断なので後でよいと書いた。

## 64. 第62ラウンド（2026-11-11）: 契約クエリを CLI で設計し、診断の言語混在を検出

第61ラウンドの続き。#4169 の A 案（配置の誤りを1件ずつ名指しする）を進めるため、**まだ設計したことのない層**として database contract query を CLI だけで設計し、踏む誤りを集めた。生出力は[第62ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND62_LANGUAGE_MIX_2026-11-11/README.md)にある。

### 設計の経過（4往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected "contract"` | 先頭は `contract` |
| 2 | `unexpected token "{"` | ID の後に版が要る（**何が要るかは言わない**） |
| 3a | `ok` | 版は裸のトークン（`v1`） |
| 3b | `unexpected token "^"` | `^` は requirement 側だけ |
| 3c | `invalid version "version"` | 版の位置の語は版として解釈される（**良い診断**） |
| 4 | `Query signatureではinputまたはresultを指定してください` | `input` か `result` が要る |

**#4169 A 案の次の対象は `unexpected token "{"`。** 版が要ると言えば1往復減る。今回は実装せず材料として記録した。

### 検出: 診断の言語が混在している

Attempt 4 のメッセージだけが日本語だった。同じ `PARSE_ERROR` クラスに英語と日本語が併存している。

非ASCII の文字列リテラル（テスト除く）は **66ファイル / 555件**。`internal/validation` 99件・`internal/syntax` 17件は、そのまま `validate` の診断文になる層である。診断経路の4層（`syntax`・`validation`・`workspace`・`semantic`）で **137件**。

**正確に書いておく限界**: 1回の実行で両言語を同時に観測したわけではない（`validate` は最初の構文エラーで止まる）。555件のどれが CLI に出るかも対応付けていない。「日本語であること」自体が欠陥かは方針の問題である。

[#4174](https://github.com/hat47x/tei-platform/issues/4174) として5案を提示して起票した。**A（利用者に出る診断のみ英語、対象は4層の137件）が最小**と書いた。

**555件の変換は行っていない。** 方針判断であり、オーナーの言語選択に関わるため。

## 65. 第63ラウンド（2026-11-11）: 契約ヘッダの版を名指しする

第62ラウンドで「次の対象は `unexpected token "{"`」と記録したので、その1点を直した。生出力は[第63ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND63_CONTRACT_VERSION_2026-11-11/README.md)にある。

### 修正前

```text
contract sales_core.probe {           -> unexpected token "{"   ← 何が要るか言わない
contract sales_core.probe ^1 {        -> unexpected token "^"
contract sales_core.probe version 1 { -> invalid version "version"
contract sales_core.probe v1 {        -> ok
```

### 修正後

```text
no version / caret version ->
  expected a version after the contract id "sales_core.probe":
  write it as "contract sales_core.probe v4 { ... }"
  (the id and the version are separate tokens)
```

`ParseContract` のヘッダで、版の**前**に次のトークンを見る（`p.peek()` が `TokenIdent` でないとき）。`^` の場合も同じ案内になる。

対照は変わらない（`contract {`・本体の未知語・`read sales.order`）。

### 実装中に作った自分のバグ

**最初の版は `p.expect(TokenIdent)` を呼んだ後で `p.peek()` していた。** `expect` は失敗時にトークンを消費するので、peek が次を見てしまい条件が成立しない。**ビルドは通り、既存の試験も通った。**

CLI で測ると**修正前と同じメッセージが返り**、そこで気づいた。現在の版は `expect` の前に peek する。変異 M2 がこの順序バグを再現し、試験が捕捉する。

**「テストが通った」だけでは見つからず、実物を走らせて初めて分かった**誤りである。

### 試験と変異

4試験（版欠落の案内・不正な版と欠落の区別・対照の不変・範囲が `{` を指す）と変異3種。M1（判定を削る）・M2（順序バグの再現）・M3（不正を欠落と報告）がいずれも落ちる。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei`（302.8s）が ok。

### #4169 の進捗

A 案で直したのは2件（第61ラウンドのパターン配置、本ラウンドの版欠落）。第62ラウンドで弱いと判定した `unexpected token "^"` も本ラウンドで一緒に直った。

## 66. 第64ラウンド（2026-11-11）: 未束縛の datasource に、書くべき bind を名指しさせる

第60ラウンドで踏み、正しい手順を知らなかったため**起票しなかった**摩擦を、手順を確定したうえで解消した。生出力は[第64ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND64_UNBOUND_DATASOURCE_2026-11-11/README.md)にある。

### 手順の確定

警告は再現できた。解消手順は**モデル自身の environment ファイル**から確定した（道具のソースではなく設計対象）。

```tei
database-instance sales_core.dev {
    definition sales_core
    provider postgres
}

bind order_entry.sales -> sales_core.dev
```

`bind <application>.<alias> -> <database-instance>` を environment ブロック**内**に書く。実測で両方向を確認した（足すと `ok`、削ると警告が戻る）。

**途中の自分の誤り**: 閉じ括弧の後ろに追記したら `PARSE_ERROR unexpected trailing token "bind"`。置き場所が問題で、ブロック内に移すと通った（#4169 の配置問題の一例）。

### 修正

警告に、**World から導出した**案内を添える。対象 alias の `TargetDatabase` を引き、environment の `Instances` から定義が一致するものを探す。見つかれば実名を、無ければ `<database-instance>` の形だけを示す。

```text
warning UNBOUND_DATASOURCE  query task67.q datasource sales is not bound in any environment;
  add "bind task67.sales -> sales_core.dev" inside environment development, which already declares that instance
```

**案内のとおりに1行足すと `ok` になる**ことを CLI で実演した。

### fail-closed

**実在しないインスタンスを例示しない。** 別データベースのインスタンスを借りて案内すると、そのとおりに書いた利用者が誤った束縛を作る。3試験（形の提示・実名の優先・**借用しない**）と変異3種で固定した。

変異 M2 は最初ビルドを壊して「失敗しなかった」。書き直して（`_ = target` で一致判定を無効化）初めて意図した変異として落ちた。第61・63ラウンドと同じく、**変異が壊れていることに気づいて直した**。

`./internal/validation` と `./cmd/tei`（310.7s）が ok。

### #4169 の進捗

A 案は3件（第61ラウンドのパターン配置、第63ラウンドの契約の版、本ラウンドの bind）。**いずれも実際に踏んだ誤りから作られている。**

## 67. 第65ラウンド（2026-11-11）: コマンドパターンを設計し、interaction の形を名指しさせる

目的文の「再びドッグフーディングに戻る」を実行した回。まだ触っていない層として command パターンを選んだ。生出力は[第65ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND65_INTERACTION_FORM_2026-11-11/README.md)にある。

### 設計の経過

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `command pattern ... does not accept data` | command は `data` を取らない |
| 2A | `UNKNOWN_APPLICATION_PATTERN_CAPABILITY ... sales.record_return` | 能力を先に宣言する |
| 2B | `unexpected token "command"` | `interaction` を行として書けない（**形は教えない**） |
| 2C | `expected data, relation, query, capability, datasource, contract-query, or interaction` | 本体の語彙は引けた |
| 4 | `expected "namespace"` | 意味ファイルにはヘッダが要る |
| 5〜7 | `ok` | コマンドパターンが解決 |

**`interaction` の形（行かブロックか）だけは CLI で分からなかった。**

### 読み返し

```text
model catalog に returns.accept_return が application-pattern として現れる
inspect -> {"id": "returns.accept_return", "kind": "command", "capability": "sales.record_return"}
```

第58ラウンドで足した `application-pattern` の受理が効いている。

### 修正: `interaction` の形を名指しする

**案内文を2回書き直した。**

| 版 | 出力 | 問題 |
| --- | --- | --- |
| v1 | `for example "interaction { command command }"` | 違反トークンを例に埋め、無意味 |
| v2 | `for example "interaction { command <capability name> }"` | command パターンでは契約が即拒否する例。**往復が1回増える** |
| v3 | record には `"interaction { item <data>.<attribute> }"`、他は「この種は受けられない」 | 種に合った案内 |

v1 と v2 はどちらも **CLI で走らせて初めて気づいた**。案内文は正しさだけでなく、**それに従ったときに通るか**まで確かめる必要がある。

### 変異と回帰

変異3種のうち M1（ブロック形の判定を削る）は**ビルドを壊して「失敗しなかった」**（削除範囲が `default:` に食い込んだ）。第67ラウンドの M2 と同じ類型で、壊れた変異は結果ではないと判断し、M2・M3 を根拠にした。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei` は**単独実行で ok**（`cmd/tei` は 564.8s）。**変異作業と同時実行した `cmd/tei` は 600.1s で FAIL**（`go test` の600秒上限）。機能の失敗ではなく実行環境の競合だが、両方を記録した。**`cmd/tei` の実行時間が上限に近いこと自体が別の課題**である。

### #4169 の進捗

A 案は4件（パターン配置・契約の版・bind・interaction の形）。

## 68. 第66ラウンド（2026-11-11）: `cmd/tei` の 10 分上限を、ビルド 1 回化で解消

第65ラウンドで「`cmd/tei` が単独 564.8s、同時実行で 600.1s の `go test` 上限に達して FAIL」と記録した。機能の失敗ではなく実行時間の問題なので、原因を測って直した。生出力は[第66ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND66_CLI_TEST_TIME_2026-11-11/README.md)にある。

### 測定

`cmd/tei` は 353 テスト・合計 676.2s。上位は自己ビルド系（202.7s・47.5s）と、**`TestMissingRequiredFlagIsAlwaysInvalidArgument` の 61.5s** だった。後者はサブテスト 12 個の和が 74.5s で、**親が 37.3s をサブテスト以外で使っていた**。

原因は `runCLIForClassification` が**ケースごとに `go build` を実行**していたこと。テストの目的は実プロセスの終了コードと JSON を見ることで、バイナリは 1 回作れば足りる。

### 修正

`sync.Once` でテストバイナリごとに 1 回だけビルドし、パスを共有する。

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| 当該テスト | 62.6s | **5.3s** |
| `./cmd/tei` 全体 | 564.8s（同時実行で 600.1s FAIL） | **232.9s ok** |

**正直に書く**: `-short` は 306.3s と通常実行（232.9s）より遅く見えるが、`-short` を先に（キャッシュ cold）、通常実行を後に（warm）実行した順序の効果である。**同条件で測っていないので、この大小関係は主張しない。**

### 変異試験をしない理由

**テストコードのみの変更で、製品の振る舞いに影響しない。変異で確かめられる対象がない。** 代わりに `./cmd/tei` 全体（603テスト）が ok であること、`go vet` に指摘がないことを確認した。

### 直さないこと

自己ビルド系（200s+）は設計意図どおりで `-short` がスキップする。CI の実行方法と 600 秒上限も変えていない。**`cmd/tei` には他に 10 箇所の `go build` 呼び出しがあり、それらが 1 テスト 1 ビルドかは未測定**である。

## 69. 第67ラウンド（2026-11-11）: SQLite の sweep が期限切れを返さない断続失敗を、単一文化で解消

第66ラウンドで起票した [#4252](https://github.com/hat47x/tei-platform/issues/4252) を解消した。**起票時の推定が間違っていたことを、実測で訂正した回**である。生出力は[第67ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND67_SWEEP_EXPIRED_2026-11-11/README.md)にある。

### 推定の訂正

起票時、CI のログに `SQLITE_BUSY` があったため「ロック競合」と判断し、4案（busy_timeout／再試行／直列化／WAL）を書いた。

実際に測ると:

| 試行 | 結果 |
| --- | --- |
| 素の `go test` 40回 | **0/40 失敗**（再現しない） |
| `TestParallelClaim` 単独 50回 | ok |
| **`-count=5`（1プロセスで5回）** | **FAIL** |
| `-count=10` を3並列 | **3/3 FAIL** |

しかも失敗していたのは `TestParallelClaim` ではなく **`TestSweepExpired`** だった:

```text
--- FAIL: TestSweepExpired (0.05s)
    lease_test.go:76: SweepExpired len = 0, want 1
```

**`busy_timeout` と `SetMaxOpenConns(1)` は既に設定済み**で、ロック競合は原因ではなかった。

### 原因

`SweepExpired` が 2 文に分かれていた。

```sql
UPDATE claims SET state='expired', updated_at=datetime('now') WHERE ...
SELECT ... WHERE state='expired' AND updated_at = datetime('now')
```

**`datetime('now')` は秒単位**である。文の間で秒が変わると SELECT は 0 行を返し（作業は成功しているのに「何も期限切れでない」と答える）、同じ秒に 2 回目を走らせると前回の行を**もう一度**返す。**時刻を「目印」に使って行を探し直す設計そのもの**が誤りだった。

### 修正

単一の `UPDATE ... RETURNING` にした。返す値は「この文が期限切れにした集合」そのものになり、探し直しが無くなる。`rows.Err()` も確認する。

### 試験と変異

| 試験 | 内容 |
| --- | --- |
| `TestSweepExpiredReportsOnlyWhatItExpired` | 1回目は1件、**同じ秒での2回目は0件** |
| `TestSweepExpiredLeavesActiveClaimsAlone` | 有効な claim は sweep されず `working` のまま |

**旧実装（2文）に戻すと 10 回反復で FAIL する。** 安定性は `-count=5` を 8 回で **0/8 失敗**（修正前は 3/3 失敗）。

### #4252 の運用

**4案はいずれも当てはまらなかった。** 黙って閉じず、**Issue を訂正するコメントを書いてから**修正で閉じる。

## 70. 第69ラウンド（2026-11-11）: main の壊れた文字列リテラルを直す

第68ラウンドの `go vet ./...` が、**自分の変更とは無関係な main の破損**を捕まえた。

### 発見

```text
tools/reference-mcp-readonly-adapter/source_ab_consumer_parity_test.go:122:13:
  string literal not terminated
```

ブランチ元（`12762bdd3`）を**素の状態**で checkout しても同じく落ち、当時の最新 main（`be814895e`）でも壊れていた。

```go
t.Fatalf("%s: actual CLI and MCP consumer documents differ:
CLI=%v
MCP=%v", version, cliDoc, mcpDoc)
```

**Go の文字列リテラルに本物の改行が入っていた。** `\n` ではなく実改行で、リテラルが 122 行目で終端していない。

### 修正

エスケープシーケンスに置き換えた。`gofmt -l .` が空、`go vet` が指摘なし、**`go test ./tools/reference-mcp-readonly-adapter` が ok（67.7s）**。修正前はこのパッケージは**ビルドすらできなかった**。

### 断言しないこと

- **CI がこの状態を検出していたかは確認できなかった。** 最初の問い合わせで誤った workflow 名（`repository-health.yml`）を使い、正しい名前は `tei-repository-health-ci.yml` だと分かったが、再問い合わせの前に切り替えた。
- **壊れたファイルが main に入った経路（`6ea1523cc`）は特定していない。** レビューと CI のどちらがすり抜けたかは分からない。
- 変異試験は無い（構文修復で振る舞いが変わらないため）。gofmt・vet・パッケージの試験で確認した。

## 71. 第68ラウンド（2026-11-11）: 環境を設計し、database・environment を CLI で読めるようにする

まだ触っていない層として environment を選び、CLI の診断だけで staging 環境を設計した。生出力は[第68ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND68_ENVIRONMENT_LAYER_2026-11-11/README.md)にある。

### 設計（1往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `DATABASE_PROVIDER_PLUGIN_MISSING environment staging instance sales_core.staging provider postgres has no resolved database-provider plugin` ＋ `MIGRATION_PROVIDER_PLUGIN_MISSING` | 環境は使う provider の plugin を自分で解決する |
| 2 | `ok`（`bundle tei.reference.providers ^1` を追加） | バンドル宣言で解決 |

**診断が instance 名・provider 名・migration tool 名まで名指ししたので、1往復で通った。**

### 読み返しで見つけた欠落

設計は通ったが、`database` も `environment` も CLI で読めなかった。`model catalog` には出ず、`inspect` と `trace` は `UNSUPPORTED_SUBJECT_KIND`、`world` だけが返した。**`model overview` は既に `notCoveredKinds` で「載っていない」と宣言していた**（第59ラウンドの E 案）。宣言と実害が一致していた。

### 修正

`database` と `environment` を `inspect` に追加。受理種 16→**18**。

```text
database     sales_core -> ok  sourceStatus=indexed
environment  staging    -> ok  sourceStatus=indexed
database     nope_core  -> SUBJECT_NOT_FOUND
environment  nope       -> SUBJECT_NOT_FOUND
```

**両方 `indexed`** である（第58ラウンドの配備層は `not-indexed`）。Source Index が既に記録していたため。

### `database-instance` を追加しなかった理由

**World 直下の宣言ではない**（`environment.Environment` の中にあり、ID も環境ごとに閉じている）。単体 kind にすると「どの環境のインスタンスか」が曖昧になる。

### 変異

`environment` の dispatch を外す／`database` の dispatch を外す、の2種が落ちる。**第58ラウンドで足した種非依存の検査が、試験を書き換えずに両方を捕まえた。**

## 72. 第71ラウンド（2026-11-11）: 永続化マッピングを設計し、persistence-mapping を CLI で読めるようにする

まだ触っていない層として persistence を選び、CLI の診断だけでマッピングを設計した。生出力は[第71ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND71_PERSISTENCE_LAYER_2026-11-11/README.md)にある。

### 経過（6往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok`（**しかし何も起きていない**） | ファイルが読まれていない |
| 2 | `expected "persist"` | `databases/<db>/persistence/` 配下に置く。キーワードは `persist` |
| 3 | `expected "storage"` | `database` の後に `semantic`、列に `storage` と nullability |
| 4 | `PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY` ＋ `UNKNOWN_PERSISTENCE_ATTRIBUTE` ×2 | database の `uses semantic` と、実在する属性 |
| 5 | `DATABASE_CONTRACT_UNDECLARED_SEMANTIC_DEPENDENCY` ＋ `PERSISTENCE_MAPPING_NON_RELATIONAL_DATABASE` | `kind relational` |
| 6 | `ok` | 完成 |

### Attempt 1 の「静かな失敗」

**Attempt 1 は `ok` を返したが、マッピングは World に入っていなかった。** ローダは `databases/<db>/persistence/*.tei` しか読まず、`validate` は「読まなかったファイル」について何も言わない。**配置の誤りが成功として返る。**

**`validate` が通ることは「意図が反映された」ことを意味しない。** 読み返しを必ず行う理由が、ここで実証された。

（**起票していない。** 再現は確定したが、修正が「警告を出す」のか「もっと広い場所を読む」のかを決めていない。第52ラウンドの誤りを避けるため、記録のみ。）

### 読み返しで見つけた欠落と修正

`persistence-mapping` は `model catalog` に出ず、`inspect` / `trace` が `UNSUPPORTED_SUBJECT_KIND`、`model overview` は `notCoveredKinds` に載せていた。

`inspect` に追加し、受理種 18→**19**。

```text
persistence-mapping master_data.intake -> ok  table public.intakes  cols 1  not-indexed
persistence-mapping sales_core.order   -> ok  table public.orders   cols 6
persistence-mapping nope.thing         -> SUBJECT_NOT_FOUND
```

変異1種（dispatch を外す）が落ちる。**種非依存の検査が試験を書き換えずに捕まえた。**

## 73. 第72ラウンド（2026-11-11）: 読まれない TEI ソースを警告する

第71ラウンドで記録した「`ok` を返したが何も起きていない」現象に、**方針を決めてから**手を入れた。生出力は[第72ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND72_UNREAD_SOURCE_2026-11-11/README.md)にある。

### 方針の決定

前ラウンドで迷ったのは「警告を出す」か「もっと広い場所を読む」か。**「警告を出す」を選んだ。**

ローダの読み取り範囲は設計判断（`databases/<db>/persistence/` に置くという規約）であり、**規約を広げると同じマッピングが2箇所に置ける曖昧さ**を生む。一方「読まれていない」ことは事実なので、警告として出すのは安全側である。将来のローダ用にファイルを置く正当な用途があるため **warning に留め、エラーにはしない**。

### 実装

`CheckWorkspaceUnreadSources` を足し、**`markManagedFilesReadByLoader` の後**で呼ぶ。

**順序が本質**である: `ReadByLoader` はマーキング後にしか分からないので、他の managed-file finding と同時には出せない。

条件は `ReadByLoader == false` かつ `Extension == ".tei"` かつ**名前の検証で既に説明されていない**（二重報告を避ける）。

### 実測

```text
誤った場所の persistence マッピング:
  warning WORKSPACE_SOURCE_ROOT managed file "...stray.tei" is a TEI source that
  no loader reads, so its declarations never reach the model; check its location
  (for example a persistence mapping belongs in databases/<database>/persistence/)

正しい場所へ移動: 0 件

reference/workspace: 0 件
リポジトリ内13ワークスペース: 新規警告 0 件（誤検出なし）
```

### 試験と変異

4試験（報告する・読まれたものは報告しない・二重報告しない・非TEIは対象外）と変異3種。

**M1 は最初「通ってしまった」。** 変異を戻すのに `git checkout -- loader.go` を使ったところ、**私の修正そのものも revert された**。気づいて再適用し、変異を作り直した。**壊れた変異に気づくのは3回目**（第61・67・72ラウンド）。

`./internal/workspace` と `./cmd/tei`（514.7s）が ok。

### 前ラウンドとの関係

**「起票しない」判断が正しかった。** 第71ラウンドで方針未決定のまま起票していれば、Issue に未決の問いが残り、実装時に方針が変われば Issue が嘘になる。1ラウンド寝かせて方針を決め、起票せずに直接直した。

## 74. 第73ラウンド（2026-11-11）: 節の無い種でも読めることを `model overview` が言う

目的文の「再びドッグフーディングに戻る」を実行した回。`customer.customer` の永続化マッピングと solution release を CLI だけで設計し、全成果物を `inspect` で読み返した。生出力は[第73ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND73_SCOPE_READABILITY_2026-11-11/README.md)にある。

### 設計（4往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | マッピングは受理（読み返しで `cols=2`） |
| 2 | `SOLUTION_RELEASE_NOT_EXECUTABLE ... database release not found: master_data@2.1.0` | 先に database release が要る |
| 3 | `DATABASE_RELEASE_NOT_MANAGED_HERE ... ownership external-observed` | **`master_data` は外部所有なのでこの作業場所からは release できない** |
| 4 | `ok`（`kind database-gate` ＋ `contract master_data.customer ^2`） | 他チームが release する契約を gate する形が正しい |

**Attempt 3 と 4 が対**である。診断が「外部所有だからできない」と名指しし、正しい代替（他者が release する契約を gate する）は**構文ではなくモデルの規則**だった。

### 見つけた欠落

全成果物は `inspect` で読めた。しかし `model overview` は依然として `database`・`persistence-mapping`・`environment`・`solution-release` を `notCoveredKinds` に並べていた。**応答だけを見た設計者は、自分が足したマッピングが届いたのか、その種が単に節にならないだけなのかを区別できない。**

第59ラウンドで covered 側について直した曖昧さが、not-covered 側に残っていた。

### 修正

`ModelSectionScope` に `readableWithoutSection` を足した。**CLI が広告するのと同じリスト**（`operations.InspectionSubjectKinds`）を読むので、両者の答えがずれない。

```text
reference/workspace:
  readableWithoutSection: database, persistence-mapping, migration,
    application-release, database-release, solution-release, environment  (14中7)
  CLI から読めない種: plugin, bundle, migration-provider, custom-go-binding,
    header-detail-contract-query-binding, contract-query-executor-binding,
    contract-query-sql-realization                                      (14中7)
```

`-h` にも「節が無いことは宣言が無いことを意味しない」と書いた。

### 試験と変異

2試験（not-covered の全種がどちらかの側に会計される・宣言済みの層が readable に入る）と変異2種（空にする／被覆済みの種を混ぜる）が落ちる。

## 75. 第74ラウンド（2026-11-11）: 閉じ括弧の後ろに書いた「ブロック内専用の項目」が所属を名指しする

第64ラウンドで `bind` を environment ブロックの外に書いて `unexpected trailing token "bind"` になった。生出力は[第74ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND74_BLOCK_PLACEMENT_2026-11-11/README.md)にある。

### 自分の探査が壊れていた（警告が教えた）

最初の3つの探査はすべて同じ警告を返した。

```text
warning WORKSPACE_SOURCE_ROOT managed file "... is a TEI source that no loader reads..."
```

**ファイル名を `staging-stray.tei` にしていたため、ローダが読んでいなかった。** ローダは `environments/<id>/environment.tei` という正確な名前を要求する。**第72ラウンドで自分が入れた警告が、その探査の誤りを教えてくれた。**

正しい名前で置き直すと、狙った診断が出た。ブロック内の綴り間違いは**語彙を列挙する良い診断**で、閉じ括弧の後ろの `bind` は `unexpected trailing token "bind"`（置き場所を言わない）だった。

### 修正

`expectEOF` で、既存の `misplacedDeclaration`（トップレベル宣言）の次に**ブロック内専用の項目**を見る。

```go
if blockOnly := blockOnlyEntryHint(t.Text); blockOnly != "" {
	return p.errAt(t, fmt.Sprintf(
		"%q cannot appear after the closing brace of its block; it belongs inside one, for example %s",
		t.Text, blockOnly))
}
```

対象: `bind`・`resource`・`grant`・`lease-policy`・`deployment-executor`・`observation-provider`・`evidence-provider`・`feature`（environment）、`column`・`primary-key`・`index`（persist）。

```text
"bind" cannot appear after the closing brace of its block; it belongs inside one,
for example environment staging { ... ; bind <application>.<alias> -> <database-instance> }
```

**未知の語（`frobnicate`）は汎用メッセージのまま**、トップレベル宣言（`migration`）は既存の「自前のファイルに書く」メッセージのまま。**優先順位を試験で固定した。**

### 試験と変異

3試験と変異2種（ブロック判定を削る・未知の語にもヒントを返す）が落ちる。**M1 は最初アンカーが合わず適用できなかった**（壊れた変異に気づくのは4回目）。

## 76. 第75ラウンド（2026-11-11）: 構文エラーで止まった実行を、テキスト出力も「不完全」と言う

設計演習で「複数の構文エラーがあるとき、どこまで報告されるか」を測った。生出力は[第75ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND75_INCOMPLETE_TEXT_2026-11-11/README.md)にある。

### 測定

2ファイルを壊して `validate` を実行すると、**a の1件だけ**が出る。各ファイルを単独で実行すると両方とも壊れている。

| 実行 | 結果 |
| --- | --- |
| a だけ | `applications/a/application.tei:3:5 PARSE_ERROR` |
| b だけ | `applications/b/application.tei:2:5 PARSE_ERROR` |
| 両方 | **a の1件のみ** |

ローダは最初の構文エラーで止まる（設計）。

### JSON は正直、テキストは黙っていた

JSON は #4178 で既に `incomplete` を出していた。

```json
"incomplete":{"reason":"load-stopped-at-first-syntax-error",
  "detail":"... files other than the one named in stoppedAt were not examined",
  "stoppedAt":"applications/a/application.tei"}
```

**しかしテキスト出力は1行だけで、不完全であることを言わなかった。** 同じ実行が片方では正直で片方では黙っている。

### 修正

`validateWorkspace` の `Direct` 分岐に1行足した。

```text
note	VALIDATION_INCOMPLETE	the run stopped at the first syntax error in applications/a/application.tei; files other than that one were not examined
```

### 試験と変異

3試験（構文で不完全と出る・正常時は出さない・**意味の診断は不完全と表示しない**）と変異2種。

**M2 が重要**である。意味の診断は全ファイルを解析した結果なので、不完全と表示すると**新しい嘘**になる。この区別を試験で固定した。

既存の出力ピン（`TestFormatSourceDiagnosticIncludesPathLineColumn`・`TestValidateWorkspace...`）は無変更で通る。

## 77. 第76ラウンド（2026-11-11）: main の赤い3テストを緑にする

第75ラウンドで「ローカルの plan-check は3件赤だが main でも同じ」と記録した。**その3件を実際に緑にした。** 生出力は[第76ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND76_MAIN_GREEN_2026-11-11/README.md)にある。

| テスト | 件数 | 対応 |
| --- | --- | --- |
| `TestEveryDiagnosticCodeIsMentionedByATest` | 20コード | 到達可能性を確かめる4試験＋健全性の対照 |
| `TestMarkdownRelativeLinksResolve` | 1リンク | **文書が存在しないことを認める**（リンクを外し名前をコード表記で残す） |
| `TestSchemaVersionLiteralsHaveATest` | 13識別子 | 実際にコマンドを走らせて `schemaVersion` を読む |

### 到達可能性を確かめる

`internal/threeelement/model.go` の20コードは、どのテストも**名前を書いていなかった**。文字列を書くだけでは到達可能性を確かめないので、**各コードを実際に発生させる最小モデル**を組んだ。加えて**健全なモデルがそれらを出さないこと**を固定し、誤検出していないことも示した。

### 死んだリンク

```text
plan/design/REA_THREE_ELEMENT_CANDIDATE_INTAKE_2026-11.md
  -> REA_EXTERNAL_EVIDENCE_T0_T1_ADMISSION_2026-11.md
```

`git log --all --diff-filter=A` が空で、**この文書は一度もコミットされていない**。`plan/design/README.md` が #3394 の計画として索引に載せ、本体は書かれていなかった。リンクを外し、名前をコード表記で残して「未作成」と明記した。**テストを緩めるのではなく、主張を正した。**

### 自分の誤り2つ

`ThreeElementModel` のフィールドを `ID` と書いた（正しくは `ModelID`）。`diff` のフラグを `-model`/`-against` と推測した（正しくは `-before`/`-after`）。**どちらも推測で書いて、実行して直した。**

### main の台帳が5ラウンド分巻き戻っていた

このラウンドで **main の計画台帳から第72〜75ラウンドの節と索引行、証拠ディレクトリが消えている**ことに気づいた（製品コードは main に残っており、台帳だけが72節で止まっていた）。`git merge-base --is-ancestor 40a44effe origin/main` は真なので履歴は書き換わっていない。**統合の過程で台帳だけが古い版に戻った**と見られる。本ラウンドで第73〜76節を生存ブランチから復元した。

### 結果

`./tools/repository-plan-check` の**3テストすべてが緑**。製品コードは変えていない（テストを足し、文書の主張を正し、台帳を復元した）。

## 78. 第77ラウンド（2026-11-11）: 実行器はあるのに振り分けが無い `rea-intake` を配線する

第76ラウンドで「未接続」と記録した `rea-intake` の原因を特定して直した。生出力は[第77ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND77_REA_INTAKE_ROUTE_2026-11-11/README.md)にある。

### 原因

`runThreeElementReaIntake` は `cli_three_element_rea.go` に**実装済み**で、テストは12箇所から呼んでいた。**しかし `runThreeElementCommand` の `switch` に `rea-intake` の case が無かった。**

```text
{"error":{"code":"INVALID_ARGUMENT","message":"unknown three-element subcommand \"rea-intake\""}}
```

FAIL はサブテスト込み14件。

### なぜ見落とされたか

**テストが実行器を直接呼んでいた**からである。`runThreeElementReaIntake` を直接叩けば振り分けを通らないので、case が無くても気づかない。**今回 FAIL したのは、テストが `runThreeElementCommand` 経由で呼ぶよう書かれていたから**である。**テストの入口が正しく、実装が遅れていた。**

### 修正と実測

```go
case "rea-intake":
	return runThreeElementReaIntake(args[1:], out)
```

usage 行にも足した。**14件 → 0件**。

### 変異

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | case を削る | FAIL **14件**（修正前と一致） |
| M2 | `validate` へ振る | FAIL `flag provided but not defined: -evidence` |

**M2 が示すのは、case を足すだけでは足りない**こと。**正しい実行器へ振る**必要がある。

### 直していないもの

同じく FAIL していた2件は **`rea-evidence` という未実装コマンド**を参照している（`runReaEvidence` は存在しない）。`rea-intake` と違い**振り分けを足すだけでは直せない**ので範囲外とした。

`gofmt -l .` は main で6ファイル以上を指摘するが、1ファイルだけ直すのは恣意的なので**記録だけした**（`repository-health` は gofmt を実行していない）。

### 第74ラウンドの修正が、**呼び出し側だけ失われていた**

CI が `TestBlockOnlyEntryAfterClosingBraceNamesTheBlock`（第74ラウンドで私が書いた試験）を FAIL と報告した。現在の main を測ると:

```text
internal/syntax/parser.go の blockOnlyEntryHint : 2箇所
  line 2536: コメント
  line 2538: func blockOnlyEntryHint(text string) string
blockOnlyEntryHint(t.Text) の呼び出し            : 0箇所
```

**関数は残り、呼び出しが消えていた。** `expectEOF` への別の編集が分岐を巻き戻した。**試験と呼び出しが同じコミットにあったため、統合時に何も落ちなかった。**

```text
git merge-base --is-ancestor edd661709 origin/main   -> YES
```

統合は成立しており、**その後の編集でその場で巻き戻された**。残ったのは私が足した試験だけで、CI がそれを報告した。

同じ方法で4ラウンド分を点検した。

| ラウンド | 修正 | 状態 |
| --- | --- | --- |
| 72 | `CheckWorkspaceUnreadSources` | **呼ばれている** |
| 73 | `ReadableWithoutSection` | **設定されている** |
| 74 | `blockOnlyEntryHint` | **呼ばれていない（消失）** |
| 75 | `VALIDATION_INCOMPLETE` | **出ている** |

呼び出しを復元した。**試験は呼び出しを外すと落ちる**（`message does not say the entry belongs inside a block`）ので、復元が本質であることを示せている。

**教訓: 「関数が在る」は「機能が動く」ではない。** 定義だけを数える点検は、今回の消失を見逃す。

## 79. 第78ラウンド（2026-11-12）: 未統合機能の孤児テストが `repository-health` を常時赤にする

第77ラウンドで「`rea-evidence` は実装自体が無い」と記録した。**その実装の所在を確定させ、赤の正体を明文化した。** 生出力は[第78ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND78_REA_EVIDENCE_ORPHAN_2026-11-12/README.md)にある。起票は [#4455](https://github.com/hat47x/tei-platform/issues/4455)。

### 実装は「無い」のではなく「未統合」

```text
$ git log --all --diff-filter=A -- cmd/tei/rea_evidence.go
716fb3612 feat(rea): receive one external analysis Evidence and inspect its delivery

$ git merge-base --is-ancestor 716fb3612 origin/main   -> NO
$ git branch -r --contains 716fb3612
  origin/feat/rea-external-evidence-intake-20261111-r2
$ git rev-list --count 716fb3612..origin/main           -> 157
```

**実装はブランチに在り、157コミット分 main から遅れている。** 依存の `internal/externalanalysis`（1,202行）も main に無い。

### なぜこうなったか

`7b0ab6b63` が `rea-evidence` を前提とする**2試験を追加**したが、実装ファイルを**含んでいなかった**（`--name-only` で0件）。**テストだけが先に main に入り、実装は入らなかった。**

### なぜ私が直さないか

| 案 | 内容 | 採否 |
| --- | --- | --- |
| A | 未統合ブランチを取り込む | **所有者の判断**（157コミット分。機能の意味を私が決めてしまう） |
| B | テストを実装が入るまで外す | **所有者の判断**（契約を一時的に外す） |
| C | スタブで `unknown command` を返す | **採らない**（動かないコマンドを動くように見せる） |

**C はドッグフーディングの目的に反する。**

### 位置付け

**「赤が常態化する」危険を名指しした回**である。第76ラウンドで私はこの2件を「main でも同じ」として切り捨てた。**切り捨てが続くと赤が常態化する。** その正体を確定させ、判断を所有者に返した。

なお **plan-check は第76〜77ラウンドの修正で緑になった**（今回は赤ではなかった）。

## 80. 第79ラウンド（2026-11-12）: application の database 要件が bind されていなくても `ok`

目的文の「再びドッグフーディングに戻る」を実行した。2つ目の application `reporting` を CLI だけで設計し、全成果物を読み返した。生出力は[第79ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND79_UNBOUND_DATABASE_2026-11-12/README.md)にある。

### 設計（3往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | `application X { uses semantic Y }` だけでも通る |
| 2 | `ok` | `database` ブロック ＋ `bind` で完結。bind は `environment` の中 |

契約の検査は実在した（`contract ... ^99` → `DATABASE_CONTRACT_VERSION_UNSATISFIED`、存在しない契約 → `UNKNOWN_DATABASE_CONTRACT`）。

### 見つけた穴

`reporting.sales` の `bind` を**全部消して** `validate` を実行した。

```text
$ tei validate -workspace <ws>
ok
```

**application の database 要件がどの environment でも bind されていないのに `ok`。** 既存の `UNBOUND_DATASOURCE` は **query の datasource** だけを見ており、application の `database` ブロックは見ていなかった。`ACTIVE_RELEASE_DATASOURCE_UNBOUND` は**展開済みリリース**の話で、現在の定義には効かない。

### 修正

`UNBOUND_DATABASE_REQUIREMENT`（warning）を足した。名前は既存の `unboundDatasourceHint` を再利用し、**その作業場所が実際に宣言している instance** を名指しする。

### 誤検出を1回出して、絞った

最初の実装は **18ワークスペース中5つで警告**した。調べると**どれも environment を1つも宣言していない**（`environments=0`, `bind lines=0`）。**bind できない作業場所で「bind しろ」と言うのは雑音**である。

```go
warnsAboutBindings := len(w.Environments) > 0
```

この門を足して **0 / 18** になった。**既存の query 側 `UNBOUND_DATASOURCE` はこの門を持たない**（`examples/xtea-lowcode` では1件出る）。差は意図的で、その旨をコードのコメントに書いた。

### 試験と変異

3試験（未 bind を報告・bind 済みは出さない・**environment が無い作業場所では黙る**）と変異2種。

**M1 は最初「壊れた変異」だった**（テキスト削除で構文エラー）。`if false &&` に置き換えて作り直した（**壊れた変異に気づくのは5回目**: 61・67・72・74・79）。

### 位置付け

**「片方だけ見ていた」を揃えた回**である。query の datasource は検査されていたが、application の `database` ブロックは検査されていなかった。**同じ概念（datasource の bind）に2つの入口があり、片方だけ守られていた。**

## 81. 第80ラウンド（2026-11-16）: 新しい語彙が試験に現れず plan-check が3件赤

長い中断のあと再開したので、まず**過去7ラウンドの修正が main に残っているか**を呼び出し側で点検し、そのうえで現在の赤を解消した。生出力は[第80ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND80_COVERAGE_DEBT_2026-11-16/README.md)にある。

### 過去の修正の生存確認（定義ではなく呼び出し側）

| ラウンド | 修正 | 状態 |
| --- | --- | --- |
| 72 | `CheckWorkspaceUnreadSources` | 呼ばれている |
| 73 | `ReadableWithoutSection` | 設定されている |
| 74 | `blockOnlyEntryHint` | 呼ばれている |
| 75 | `VALIDATION_INCOMPLETE` | 出ている |
| 77 | `rea-intake` の振り分け | 配線されている |
| 79 | `UNBOUND_DATABASE_REQUIREMENT` / environment の門 | 出ている |

**7件すべて生存。** 第77ラウンドで学んだ「呼び出し側を数える」点検が効いている。あわせて **#4455（rea-evidence の孤児テスト）は後続の統合で解消済み**だった（`cmd/tei/rea_evidence.go` と `internal/externalanalysis` が main に在る）。

### 見つけた赤（3テスト・11件）

```text
--- FAIL: TestPlanReadmesMentionEveryEntry                    2件
--- FAIL: TestSchemaVersionLiteralsHaveATest                   1件
--- FAIL: TestExportedStringConstantsHaveATestOrAnEntry         8件
```

未記載の設計文書2件、未 named の `tei.externalanalysis.receipt/v0`、未言及の文字列定数8件（`ValidationNoOverlap`・`DataTableColumn` 5件・`RulePredicate` 2件）。

### 修正（試験と索引のみ。製品コードは触っていない）

各定数を**実際の受理・出力を通して**確かめる試験を書いた。列名は実際のヘッダとして受理させ、多語 predicate は著者向け語彙文に現れることを確かめ、receipt は `Receive` を通して名指しする。

### 途中で4回、自分の仮定が外れた

| 誤った仮定 | 実際 |
| --- | --- |
| どの列名も単独で受理される | `attribute` と `type` は**必須** |
| `type` セルは素の名前 | **修飾付き canonical id** |
| `required` は任意の値 | **`yes`/`no`** |
| `RulePredicateOperator` は `valid()` | **多語形の sentinel**。語彙文に現れる |

**推測で書いて落ちて、コードを読んで直した。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `dataTableColumns` から `description` を落とす | FAIL `header "description" was rejected` |
| M2 | 語彙文から `not overlapping per <relation>` を落とす | FAIL `does not show ...` |
| M3 | `ValidationNoOverlap` を `Valid()` から外す | FAIL `Valid() = false` |
| M4 | receipt の schema を `v9` に | FAIL `schemaVersion = .../v9` |

**4件すべて捕捉。**

### 位置付け

**検査が正しく働いた回**である。新しい語彙が試験に現れないことを、3つの検査が独立に捕まえた。**私が直したのは「試験が無い」ことだけで、製品コードには触れていない。**

なお **Step Code CLI は未導入・未認証**のため委任は行わず、AGENTS.md の代替規定に従って DSH で実施した。

## 82. 第81ラウンド（2026-11-16）: rea の refactor が fixture を差し替え、production consumer を更新していない

再開後も `repository-health` が赤だったので、**最大の塊（REA 系10テスト）**の原因を特定して直した。生出力は[第81ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND81_REA_FIXTURE_CONSUMER_2026-11-16/README.md)にある。起票は [#5176](https://github.com/hat47x/tei-platform/issues/5176)。

### 3か所の同じエラーを、計測で切り分けた

`LocalREAReader.Read` は3か所で同一の公開エラー `external Evidence is unavailable` を返す。**推測せず計測**した。

```text
STEP 1 host.workspace              ok
STEP 2 ReadSource                  ok bytes=829
STEP 3 ExternalCandidatesFromBytes error: Evidenceにsemantic graphの宣言がありません
```

| 対象 | 値 |
| --- | --- |
| 現在の `rea-6.8.0/analysis.json` | **829 bytes**（`normalized_result` が空） |
| `716fb3612` 時点の同ファイル | **78,000 bytes**（`semantic_graph` あり） |
| テストが固定する digest | `sha256:7ea3780d…` = **旧78KB の digest** |

差し替えたのは `606134e63 refactor(rea): restrict intake to evidence receipts`。**`internal/studiohost` は一切触っていない**（`--stat` で0件）。旧 fixture なら通ることも確認した（`606134e63~1` の testdata → `ok`）。

### 修正方針: refactor を巻き戻さない

`decodeSemanticGraph` は main に残り、`LocalREAReader` は production コードで経路も生きている。**receipt 専用化は `internal/externalanalysis` の意図的な変更**であり、欠陥は**読む側を直さなかったこと**。

したがって **`internal/studiohost` に自前の graph-bearing fixture を持たせ**、3テストの参照先をそこへ変えた。**production コードは変更していない。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 参照を receipt 専用 stub に戻す | FAIL `external Evidence is unavailable` |
| M2 | コピーした fixture から `semantic_graph` を削る | FAIL `external Evidence is unavailable` |

**M2 が決定的**である。graph の有無だけが原因で、他の違いではない。

### 直していないもの（別欠陥、#5176）

`testdata/manifest.json` が実ファイルと一致していない（bytes と digest の両方が MISMATCH。**manifest は旧 fixture の digest を宣言したまま bytes だけ新しい**）。**どちらを正とするかは所有者の判断**なので触っていない。

### 位置付け

**「意図的な変更」と「更新漏れ」を分けた回**である。fixture の差し替え自体は正しく、**読む側を直さなかったこと**が欠陥だった。refactor を巻き戻すのではなく、consumer 側に必要な fixture を持たせた。

## 83. 第82ラウンド（2026-11-16）: main の `internal/operations` がコンパイルできない

前ラウンドで起票した [#5191](https://github.com/hat47x/tei-platform/issues/5191) を解消した。生出力は[第82ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND82_OPERATIONS_BUILD_2026-11-16/README.md)にある。

### 実測

```text
$ go vet ./internal/operations
# tei/internal/operations [tei/internal/operations.test]
inspect_markdown_data_table_rule_example_validation_test.go:85:34:
    invalid operation: loaded.RuleExamples[0].Data != dataSubject.ID
    (mismatched types core.CanonicalID and string)
```

導入は `b71f8be10 (#5181)`。**パッケージ内の全テストが実行不能**だった。

### どちらの型に合わせるかを、コードで決めた

推測せず、**同じパッケージの既存の書き方**を探した。

```go
// internal/operations/selected_rule_markdown_evaluator_read_footprint_test.go:239
if rule.ID != core.CanonicalID(subject.ID) ||
```

`RuleExample.Data` は `core.CanonicalID`、`sourceindex.Subject.ID` は `string` なので、**subject 側を canonical に揃える**のが既存の規約に一致する。

### 実測（修正後）

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| `go vet ./internal/operations` | **build failed** | 0 errors |
| パッケージのテスト | **0件しか走らない** | 全件走る（FAIL は1件のみ） |
| `TestMarkedDataTableRuleExample...` | 実行不可 | **PASS** |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 元の壊れた比較に戻す | `mismatched types core.CanonicalID and string`（**起票した症状を再現**） |
| M2 | 期待値を `core.CanonicalID("totally.wrong.id")` に変える | FAIL `the example's independent authoring role was not retained` |

**M2 が重要**である。cast は飾りではなく、**この行が実際に Data の同一性を検査している**ことを示す。

### ビルドが通って初めて見えた別の失敗

```text
--- FAIL: TestOrgCaseExplicitPersistenceEnablesReadCandidateOnly
    Query org_view.case_read input case_id has unsupported runtime binding
    for type organization.case_record_id
```

**型ではなく runtime binding の対応表の話**で、独立した欠陥。本ラウンドの範囲外とした。

### 位置付け

**「ビルドできない」を「走る」に戻した回**である。テストの失敗ではなく**コンパイルの失敗**だったので、パッケージ内の全テストが沈黙していた。**型の不一致は1行だが、影響は「そのパッケージが存在しないのと同じ」**だった。

## 84. 第83ラウンド（2026-11-16）: 未知の validation kind が有効値を挙げない

目的文の「再びドッグフーディングに戻る」を実行した。**CLI のフィードバックだけで** semantic validation を設計した。生出力は[第83ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND83_VALIDATION_KIND_VOCABULARY_2026-11-16/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected attribute, relation, candidate-key, or functional-dependency` | validation は `data` の中ではない |
| 2 | `unsupported semantic validation kind "frobnicate"` | トップレベル宣言。**しかし有効値を言わない** |
| 3 | `invalid canonical id "probe.Thing.id"`（`[a-z][a-z0-9_]*` 付き） | 大文字が駄目 |
| 4 | `SEMANTIC_VALIDATION_POSITIVE_REQUIRES_NUMERIC_ATTRIBUTE` | positive は数値属性を要する |
| 5 | `ok` ＋ 読み返しで `kind: positive` | 完成 |

**Attempt 2 が穴**である。`unsupported` だけでは**5つのうちどれが正しいか分からない**。

### 修正

1. `semantic.ValidationKinds` を足し、`Valid()` がそこを読む（`TypeKinds` と同じ形）。
2. 診断が語彙を列挙する。

```text
unsupported semantic validation kind "frobnicate"; valid values are
positive, relation-unique, operator, not-after, no-overlap
```

**単一の出所**にしたので、kind を足すときに更新する場所は1か所で済む。

### 途中で4回、自分の仮定が外れた

| 誤った仮定 | 実際 |
| --- | --- |
| `validation` は `data` の中 | **トップレベル宣言** |
| パーサの入口は `ParseValidation` | **`ParseSemanticFile`** |
| body は `operator`/`compared` を取る | **`attribute` と `relation` だけ** |
| 全ての kind が同じ body で通る | `relation-unique` は **`relation` を要する** |

**すべて推測で書いて落ちて、コードを読んで直した。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 有効値の列挙を削る（修正前の状態） | FAIL `the diagnostic does not name the accepted kinds` |
| M2 | `ValidationKinds` から `not-after` を落とす | FAIL `"not-after" is declared but missing from ValidationKinds` |

### 回帰確認で、自分の誤りを1つ訂正した

`TestTEIValidationDeclarationSelfDescriptionIsOnlyData` が私のブランチで FAIL したので回帰を疑ったが、**単独では plain main・私のブランチの両方で PASS**。**私の `-run` 正規表現が2テストを同時に走らせたため**の見かけの失敗だった。計測し直して訂正した。`TestDiagnosticCodeCoverageOnlyImproves` は plain main でも FAIL（3回連続で確認）。

### 位置付け

**「CLI が語彙を教える」ようにした回**である。設計者は `frobnicate` と書いて `unsupported` と言われ、**5つの候補を推測するしかなかった**。今は候補が並ぶ。**同時に単一の出所を作った**ので、診断と `Valid()` が別々のリストを持って片方だけ更新される drift を M2 が捕まえる。

## 85. 第84ラウンド（2026-11-17）: `.tei.md` の未選択が「何を選べばよいか」を言わない

目的文の「再びドッグフーディングに戻る」を実行し、**`.tei.md`（Markdown 著面）**を CLI だけで設計した。生出力は[第84ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND84_MD_PARSER_GUIDANCE_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `TEI_MD_PARSER_UNBOUND: ... no selected parser is available` | **何を選べばよいかを言わない** |
| 2 | （`languages: tei.rule-authoring/v0` を追加すると前進） | 選択は manifest の `languages:` |
| 3 | `TEI comment marks are not read by this language; only a ```tei fence ...` | HTML コメントではなくフェンス |
| 4 | `"data" ... cannot be declared in a rule authoring source` | 選んだ言語が規則専用 |
| 5 | `ok` | 規則を `.tei.md`、データを `.tei` に |

**Attempt 1 が穴**である。選択肢は2つ（`tei.authoring/v1`・`tei.rule-authoring/v0`）あるのに、**診断はどちらも挙げない**。

### 修正

`admitTEIMarkdownSources` に「利用可能な実装」を渡し、診断が**選択済み**と**利用可能**を名指しするようにした。既存の `TEI_LANGUAGE_UNAVAILABLE` は既に `(available: %s)` を出しており、**その隣人に揃えた**。

```text
TEI_MD_PARSER_UNBOUND: ... Select one of tei.authoring/v1, tei.rule-authoring/v0
by adding a 'languages:' entry to tei.workspace.yaml (for example "tei.authoring/v1")
```

### 併せて見つけた、より深刻な欠陥

検証中に `internal/workspace` が**テストパッケージごとビルドできない**ことに気づいた。

```text
imports tei/internal/workspace from inspect.go: import cycle not allowed in test
FAIL	tei/internal/workspace [setup failed]
```

`internal/workspace/source_read_repro_test.go` が `package workspace`（内部テスト）のまま `internal/operations` を import していた。**`operations` が `workspace` を import するので循環する。**

**この1ファイルが101のテストファイルを全滅させていた。** しかも中身は `fmt.Printf` だけで**アサーションが無い**再現用メモだった。外部テストパッケージ（`workspace_test`）へ移して循環を解消し、**101ファイルが走るようになった**。

**この欠陥は plain main にも存在**（`dcb076699` で確認）。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 案内文を削る（修正前の状態） | FAIL `does not say how to select a language` ＋ 2言語とも `omits` |
| M2 | テストを `package workspace` に戻す | `import cycle not allowed in test`（**循環が load-bearing である証明**） |

### 位置付け

**「選択肢があるのに、選び方を言わない」を直した回**である。同時に、**1つの雑なテストファイルが101のテストを沈黙させていた**ことを見つけた。どちらも「動いているように見えるが、実は何も検証していない」という同じ形をしている。

## 86. 第85ラウンド（2026-11-17）: CI の gate が main で赤かった（gofmt 25ファイル）

これまで3ラウンド続けて「テストが走らない」種類の欠陥を直したので、**その種類がもう残っていないかを体系的に確認した。** 生出力は[第85ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND85_GOFMT_GATE_2026-11-17/README.md)にある。

### 体系的確認: その種類はもう無い

```text
$ go test -run '^$' ./...
（出力なし）
failing-to-build entries: 0
```

**全パッケージのテストがビルドできる。** 第82〜84ラウンドで直した種類は解消済みである。

### その過程で、CI の gate が main で赤いことを発見

CI が実際に走らせているスクリプトを直接実行した。

```text
$ bash tools/repository-health-check.sh --fast
FAIL  gofmt -l . is empty
FAIL  go vet ./...
```

**`gofmt -l .` が25ファイルで drift（260行、純粋な整形のみ）。** `go vet` は単独で実行すると rc=0 で PASS で、スクリプトの表示は直前の gofmt 失敗に引きずられたもの。**真の失敗は gofmt だけ**だった。

### 修正

25ファイルに `gofmt -w` を適用。

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| `gofmt -l .` | **25ファイル** | **0** |
| gate の5ステップ | **2 FAIL** | **5 PASS** |

drift は私の直近のコミットではなく、他の複数のコミットが持ち込んだもの。

### 測り方を間違えて1回やり直した

最初 `go test ./...`（既定 timeout = **10分**）で測り、3パッケージが 600s で FAIL した。**これは CI を再現していない。**

```bash
go test -count=1 -timeout 60m ./...    # CI が実際に走らせる形
```

`tools/repository-health-check.sh` の95行目が `-timeout 60m` を指定している。**既定10分のまま測ったのは私の計器の誤り**で、単独では `reference-plugin-self-build` が **596s で PASS** する。**存在しない欠陥を3件報告するところだった。**

### 位置付け

**「CI が見ている当のものを、CI と同じ flags で測る」をやった回**である。測り方を疑って読み直したことで、本当の赤（gofmt 25ファイル）に到達した。

## 87. 第86ラウンド（2026-11-17）: scoped driver の3テストが、宣言と違う型の引数を渡していた

`repository-health` に残る赤のうち3件が同じ `reference/web-api-contract` に集中していたので、**1つの原因かを確かめた。** 生出力は[第86ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND86_SCOPED_FIXTURE_TYPE_2026-11-17/README.md)にある。

### 3件は同じメッセージで落ちていた

```text
scoped query execution unavailable
```

`scoped_driver_bridge.go` は**意図的に**プロバイダの文字列を外へ出さない設計で、`default:` でこのエラーに潰している。**設計は正しいが、テストからは原因が見えない。** 一時的に `fmt.Errorf("DIAGNOSIS %w", err)` に差し替えて原因を取り出し（**診断後に即座に戻した**）、**2種類の原因が1つのメッセージに隠れていた**ことを確認した。

### 本当の原因: フィクスチャが宣言と違う型を渡していた

クエリは `input from std.datetime` を宣言し、`query_execution.go` は **`time.Time` 以外を拒否する**。

| テスト | 渡していたもの | 正しい形 |
| --- | --- | --- |
| `TestRealDriver...`・`TestScopedProvider...` | 文字列 `"fixture-query-parameter"` | `time.Time` |
| `TestScopedDriverRejects...` | `nil`（入力ごと欠落） | `time.Time` |

**production コードは正しく、フィクスチャが誤っていた。**

### Top の assert が一度も走っていなかった

`TestScopedDriverRejects...` は **Top 上限の検査**が目的だが、`nil` のままだと**入力検査で先に落ち、Top の assert に到達していなかった。** つまり**このテストは何も検証していなかった。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 文字列引数に戻す | FAIL `scoped query execution unavailable`（**元の症状を再現**） |
| M2 | Top テストの入力を `nil` に戻す | FAIL `Provider exceeded Top but its result escaped`（**元の症状を再現**） |

### 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./reference/web-api-contract` | **ok**（修正前は3件 FAIL） |
| CI gate（`--fast`） | **6ステップすべて PASS** |
| production コード | **変更なし**（`_test.go` 1ファイルのみ） |

### 位置付け

**「1つのメッセージが2つの原因を隠していた」回**である。3件が同じ文言で落ちていたので同因と見えたが、実際は「型違い」と「入力欠落」の2種類だった。潰す設計は正しいので、**隠れた原因は一時的な計装で取り出してから直した。**

## 88. 第87ラウンド（2026-11-17）: rea-intake が候補生成を失い、並行Relationの回帰3件が壊れている

`repository-health` に残る `TestREAIntake*` 系3件を、前ラウンドと同じ手法（表面のメッセージではなく実体を計測する）で調べた。生出力は[第87ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND87_REA_CANDIDATE_REGRESSION_2026-11-17/README.md)にある。起票は [#5248](https://github.com/hat47x/tei-platform/issues/5248)。

### 実測

3件とも**単独実行で FAIL**（テスト順序依存ではない）。計装すると:

```text
DIAGNOSIS candidate kinds: map[data-element:3] (total=3)
```

fixture には**エッジが2本ある**（`graph.edges=1` ＋ テストが1本追加）のに、候補は `data-element` が3件だけ。**`cross-reference` 候補が1つも生成されていない。**

### いつ壊れたか（二分探索）

```text
3429c7891  test(rea): 保存REA原本の二入口と並行Relation回帰を統合
            -> 3件とも PASS（追加時は緑）
606134e63  refactor(rea): restrict intake to evidence receipts
            -> ここで壊れた
```

### 原因: 実データ由来の候補が固定3件のプレースホルダになった

`606134e63` が `reacandidate.GenerateCandidates` の呼び出しを**削除**し、**固定3件の `data-element`** に置き換えている。

### なぜ私が直さないか

`606134e63` は「**intake を receipt に限定する**」という意図的な設計変更に見え、**テストの要求と真正面から衝突**している。production 自身がこう書いている:

> This legacy CLI has synthetic candidate IDs, not source-backed CandidateSet identities.

つまり実装者は placeholder を認識しており、**テストが追随していない**状態。A（生成を戻す）か B（テストを削除）かは**所有者の判断**である。**C（私が A を実装）はリファクタの設計意図を私が決めてしまう**ので採らない。

### 正確な事実整理

`reacandidate` パッケージは**今も存在**し別経路から使われている。失われたのは **`rea-intake` 経由での**候補生成だけ。よって「候補生成が消えた」ではなく、**`rea-intake` から切り離された**のが正確。

### 位置付け

**「緑だったテストが、意図的な設計変更で赤になった」回**である。壊れたのは事実だが、**直すには「どちらの設計が正か」を決める必要がある**。私は判断を起票して返し、事実（いつ・何が・どう変わり・何が失われたか）を確定させた。

## 89. 第88ラウンド（2026-11-17）: rea-intake の候補生成を戻した（#5248 の案Aを採択）

前ラウンドは A（生成を戻す）/ B（テスト削除）を所有者判断として起票した。**本ラウンドは既定の自律方針に従い、可逆な設計判断として A を選んだ。** 生出力は[第88ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND88_REA_CANDIDATES_RESTORED_2026-11-17/README.md)にある。

### A を選んだ根拠（推測ではなく実測）

1. `reacandidate.DecodeAttemptEvidence` と `GenerateCandidates` は**両方 exported で現存**する。
2. CLI 自身の fixture をそのまま通すと `cross-reference:1, data-element:2` が生成される。
3. リファクタ `606134e63` の削除は**配線だけ**（128行）で、生成器は残っている。
4. 安全コミット `d870611b1` の意図（根拠のない `unchanged`・原本 Byte 露出の阻止）と**衝突しない**。

実 REA 原本（78KB）でも `candidates=14 kinds=map[cross-reference:7 data-element:7]` を確認した。**覆す条件**も記録した: 「rea-intake が候補同一性を持たない」と所有者が決めれば B が正しくなる。

### 修正

| 箇所 | 変更 |
| --- | --- |
| 候補 | 固定3件の `data-element` → `DecodeAttemptEvidence` + `GenerateCandidates` |
| パケット | 手書き map → `BuildReviewPacket` |
| adoption | 固定 record 列 → `PreviewAdoption` |
| 束縛 | 添字で placeholder を書き換え → 外部同一性で候補を引く |
| 拒否コード | `EVIDENCE_INVALID` に潰す → 生成器のコードをそのまま返す |

**`-before` は fail-closed のまま**、`authorityLimits` も維持。

### 途中で2件、自分が壊した

| 症状 | 原因 | 対処 |
| --- | --- | --- |
| `candidateSetFingerprint` が合わない | 既存契約は**生入力の digest** | 生入力 digest を維持し、生成側は別キー `generatedCandidateSetFingerprint` へ |
| `bindings` で panic | 型付き構造体でキーが消えた | map 経由で戻した |

**どちらも変更前は緑だった既存契約なので、潰さず併存させた。**

### 結果

`./cmd/tei` の FAIL が **8 → 1**。残る1件は `TestREADualEntry...` で、`internal/externalanalysis/testdata/rea-6.8.0/analysis.json` が UTF-16LE 原本であることを要求するが、`606134e63` が 829バイトの UTF-8 受領書に置換し、`manifest.json` は今も 520バイト / `7ea3780d…` を宣言している（#5176）。**どちらを正とするかは #5176 の判断**なので触っていない。

### 位置付け

**前ラウンドで「判断が要る」と返したものを、根拠を測ってから自分で決めた回**である。同時に、既存契約を2つ壊したので、どちらも併存させて戻した。

## 90. 第89ラウンド（2026-11-17）: manifest の自己矛盾した digest 宣言を直した

前ラウンドで残った `TestREADualEntryCapturedInputAndIdentityBoundaries` と [#5176](https://github.com/hat47x/tei-platform/issues/5176) に取り組んだ。生出力は[第89ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND89_REA_CAPTURE_FIXTURE_2026-11-17/README.md)にある。

### 最初に試した案（失敗）

捕捉原本（78000バイト）を `analysis.json` に**上書きで戻す**と、`operations` が FAIL 0→1、`cmd/tei` が 2→4 に悪化した。

```text
--- FAIL: TestCapturedREAReceiptCannotSupplyAbsentSemanticGraph
    captured normalized_result={} must not produce a semantic graph
```

**stub は意図的なものだった。** グラフを持たない受領書が fail-closed になることを検査する3テストが、まさに現状を必要としている。

### 次に試した案（動いたが取り下げた）

`captured-delivery.json` を追加し参照先を変えた（変異2件で捕捉）。**しかし main が先に同じ #5176 を別の形で解消していた。**

```text
948efe9b6 test(cli): REA二入口の回帰が自前のcaptured deliveryを読むようにする (#5176)
```

main は回帰テストに**専用の捕捉**（`cmd/tei/testdata/rea-6.8.0/`、78000バイト、`7ea3780d…`、README 付き）を持たせていた。**私の追加分は同一バイト・同一 digest の重複**で読み手がいないため、**重複を作らず main の形に合わせて削除した。**

### 本ラウンドの実質的な成果: manifest の自己矛盾

| エントリ | 宣言（修正前） | 実ファイル |
| --- | --- | --- |
| `rea-6.8.0/analysis.json` | 520バイト / `7ea3780d…` | **829バイト / `6c84cfb3…`** |
| `rea-6.8.0/view.jsonl` | 618バイト / `dd936b0c…` | **929バイト / `561e927d…`** |
| `rea-6.7.0/analysis.json` | 516バイト | **829バイト** |
| `rea-6.7.0/view.jsonl` | 152バイト | **125バイト** |

**520バイトと `7ea3780d…`（78000バイトの digest）を同時に宣言している**という、それ自体で矛盾した状態だった。全エントリを実ファイルに合わせ、スクリプトで全件突き合わせて**不一致 0** を確認した。

### 結果

| 対象 | 変更前 | 変更後 |
| --- | --- | --- |
| `./cmd/tei` の FAIL | **2** | **0** |
| `./internal/operations` / `externalanalysis` / `workspace` | 0 | **0** |
| manifest の不一致 | **4件** | **0件** |
| CI gate | 6 PASS | **6 PASS** |

### 位置付け

**「同じ問題を main が別解で先に解いていた」回**である。私は重複する仕組みを作りかけたが、**main の設計の方が良い**（テストが自分の入力を同梱し README で説明する）と判断して取り下げた。**残ったのは manifest の訂正**で、これは main の変更でも直っていなかった自己矛盾である。

## 91. 第90ラウンド（2026-11-17）: legacy `.tei` は no-overlap を要求するのに、書く手段が無かった

目的文の「再びドッグフーディングに戻る」を実行し、**装備貸出（期間が重ならないこと）**を CLI のフィードバックだけで設計した。生出力は[第90ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND90_LEGACY_SURFACE_DEAD_END_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | `std.date` はそのまま使える |
| 2 | `expected data, business-date, calendar, states, ...` | `period` は**期間ではなく状態・締め** |
| 3 | `expected attribute or relation` | validation の本体は2語だけ |
| 4 | `predicate "not overlapping" requires "per <relation>"` | 行の出所は推論されない |
| 5 | `expected "to"` → `invalid canonical id "Loan"` → `unexpected token "}"` | `relation <name> to <target> <cardinality>` |
| 6 | `UNKNOWN_SEMANTIC_VALIDATION_RELATION equip.loans` | relation の id は `equip.loan.loans` |
| 7 | **`ok`** ＋ 読み返しで `kind=no-overlap / compared / groupBy / relation` | 完成 |

**診断は毎回正確だった。** 私の前提（`period` が期間、`starts`/`ends` がある）が間違っていた。

### 見つけた穴: 表現できない kind を、できないと言わない

`.tei` の validation 本体は **`attribute` と `relation` の2語しか受け付けない**のに、`no-overlap`・`not-after` は `Compared` を、`operator` は `Operator` を**必須**とする。しかも legacy パーサはそれらを一度も設定しない（実測: `grep 'v.Compared\|v.GroupBy'` が空）。

```text
error SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_REQUIRED
  no-overlap semantic validation equip.no_ovl requires the attribute that ends the period
```

**「必要だ」と言うが、この面には書く手段が無い。** 5種を受け付けながら表現できるのは2種だけ、という**行き止まり**だった。

### 修正

パース時点で断り、**代わりにどこへ書けばよいかを言う**。語彙一覧（第83ラウンド）はそのまま残るので、**どの kind があるか**と**どれがこの面で書けるか**の両方が分かる。

### 自分のテストが間違っていた

第83ラウンドで私が書いた `TestKnownValidationKindIsAccepted` は「**5種すべてが `.tei` で解析できる**」と主張していた。**それが誤りだった。** 3種は元から表現不能で、パーサが受理して意味層が落としていた。テストを実態に合わせた。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 拒否を削る | FAIL `kind "no-overlap" was accepted although this surface cannot express it` |
| M2 | 拒否を過剰にする（`positive` も拒否） | FAIL `kind "positive" was refused although this surface can express it` |

### 位置付け

**「要求はするが、書く手段が無い」を見つけた回**である。診断は正しかったが、**その指示に従う方法がその面に存在しなかった**。私はまず自分のテストの誤りを認め、そのうえで**不可能を不可能と言う**ようにした。

## 92. 第91ラウンド（2026-11-17）: 「38コマンドが発見面から欠落」は誤報だった

前ラウンドで残した設計判断（`.tei` は `no-overlap` を表現できない）を踏まえ、**その回避経路が本当に成立しているか**を確かめた。生出力は[第91ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND91_DISCOVERY_SCOPE_FALSE_ALARM_2026-11-17/README.md)にある。

### 確かめたこと（成立していた）

| 段階 | 結果 |
| --- | --- |
| `.tei.md` で `compared`・`group by`・`or open` を宣言 | **`ok`** |
| 読み返し | `kind=no-overlap / compared / groupBy / openEnded=true / relation` が**すべて入る** |
| 評価器 | `validationeval` に **35 subtests PASS**（実 overlap、部分読み、open period、group 付き） |
| 製品からの呼出し | `tools/reference-first-web-target`・`cmd/tei/scenario.go` ほか**実在** |

**`no-overlap` は宣言も評価もできる。** 前ラウンドの「`.tei` では無理」は正しく、回避経路も機能している。

### 誤報: 「38コマンドが発見面から欠落」

`tei commands` と `cli_commands.go` の正準一覧を機械的に突き合わせると `canonical: 56 / discovered: 25 / missing: 38` になり、**38件すべてがバイナリに受理される**ことを確認した。**私はこれを「発見可能性の欠陥」として起票しようとした。**

**しかし範囲は明示されていた。**

```go
Scope: "selected-read-only-commands",
```

設計文書も「**一覧が全コマンドやPlugin実装の完全な登録簿ではない**」と明記し、`TEI_MEANING_TO_CAPABILITY_SKILL_WITNESS_2026-11.md` は**まさにこの状況**を扱って「**不掲載を未実装に昇格させない**」と書いている。

**「欠落」ではなく「宣言された範囲」。** 起票は誤報になるため、**しなかった。**

### 発見面は既に守られていた

`catalogue_accepts_test.go`（#3956 の再発防止）、`cli_discovery_process_test.go`（全コマンドの実プロセス起動）、`cli_discovery_write_flags_test.go`。**すべて PASS。**

### 位置付け

**「計測は正しかったが、解釈が間違っていた」回**である。56 と 25 という数字は事実だが、**その差は欠陥ではなく `Scope` が宣言した範囲**だった。**起票しなかったことが成果**であり、次に同じ数字を見た人が同じ誤りをしないよう記録する。

## 93. 第92ラウンド（2026-11-17）: 「Function を書きたい」と思ったら、それは著面の語ではなかった

目的文の「再びドッグフーディングに戻る」を実行し、**Function（データを読み、規則で判断し、コマンド能力を持つもの）**を CLI だけで設計した。生出力は[第92ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND92_FUNCTION_NOT_A_KEYWORD_2026-11-17/README.md)にある。

### 最初の試行は失敗した

```text
$ tei validate   # function LoanDesk { data equip.loan }
error PARSE_ERROR expected type, data, capability, validation, calendar,
      period, effect-rule, or run-plan
```

**`function` は著面のキーワードではない。** 宣言表に 0 件、実例も 0 件。

### Function の正体

`internal/businessprocedure/model.go:63` より、**Function は「投影が指す既存の正体」の総称**であり、`capability`・`validation`・`application-pattern`・`data` のいずれかへ解決される。**著面の宣言種別ではない**ため、`function ... { }` と書く場所は存在しない。

### 代わりに意図した合成を作った

| 意図 | 実際の宣言 | 読み返し |
| --- | --- | --- |
| データ | `data equip.loan`（`.tei`） | `kind=Loan` |
| 重ならない規則 | `rule ... is not overlapping`（`.tei.md`） | `kind=no-overlap / compared / groupBy / openEnded` |
| 登録という業務行為 | `capability equip.loan_register`（`.tei`） | `inputs=[loan:equip.loan] / outcomes=[created, overlapping] / effect={create, equip.loan}` |

`tei validate` → `ok`、**診断0件**（reference/workspace 由来の既存4警告のみ）。**3主体すべて `inspect` で読み返せた。**

### 診断は綴り違いを区別しない — それは設計だった

`function` と `datta`（`data` の綴り誤り）は同一メッセージになるが、`rule_authoring.go:100` が「**一覧外の語は診断であって近い語の同義語ではない**」と明記しており、**近い語を提案しないのは意図的な方針**である。起票しなかった。

### 自分が2回、計器を間違えた

| 誤り | 実際 |
| --- | --- |
| `-json` の `warnings`/`errors` を数えて「0件」と読んだ | 実体は **`diagnostics[].diagnostic.{code,severity,message}`** の入れ子 |
| 入れ子を知らず「text と json が食い違う」と疑った | 正しく読むと **text 4行 / json 4件で一致** |

入れ子は `TestValidateJSONDiagnosticsKeepNestedDiagnostic` が **v0 契約として固定**しており（#3347）、flat と仮定する読み手を検出するためのテストだった。**私がその仮定をした側だった。**

### 位置付け

**「自分の語彙が間違っていた」回**である。Function を「宣言できるもの」と前提したが、**それは投影が指す先の総称**だった。診断は正しく、私の前提が誤っていた。

## 94. 第93ラウンド（2026-11-17）: 「SQL で参照されていない」が、どの書き方なら参照されるかを言わない

目的文の「再びドッグフーディングに戻る」を実行し、**Application（宣言・クエリ・パターン・環境束縛）**を CLI のフィードバックだけで設計した。生出力は[第93ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND93_SQL_PLACEHOLDER_MESSAGE_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | 無警告 | アプリは `applications/<app>/application.tei` |
| 2 | `UNKNOWN_DATASOURCE_ALIAS sales` | datasource は**アプリ内の `database` ブロック**で宣言する |
| 3 | `UNKNOWN_SQL_DIALECT ""` | `sql postgres file "..."` が要る |
| 4 | `QUERY_INPUT_NOT_REFERENCED borrower` | **SQL がパラメータを参照していない、と警告** |
| 5 | `:borrower` に変えると消える | 名前付きプレースホルダが正解 |
| 6 | `expected plugin, bundle, ...` | environment の `kind` は無い |
| 7 | `expected definition or provider` | `database-instance` は `definition`+`provider` |
| 8 | `DATABASE_PROVIDER_PLUGIN_MISSING` | `bundle tei.reference.providers ^1` が要る |
| 9 | **`ok`**、自分の診断0件 | 完成 |

**診断は毎回正確で、示唆的だった**（`bind ... -> <database-instance>` の例文まで出た）。

### 見つけた穴: 「参照されていない」が、参照の書き方を言わない

`$1`（PostgreSQL の正しい positional placeholder）を書くと警告が出る。実装は**名前付き（`:name`・`$name`・`@name`）しか検出しない**。`$1` は**入力の名前を持たない**ので一致しようがない。しかも driver のコメントが「`:name` を positional へ変換する」と書いており、**`:name` が正規の書き方**であることが分かる。

| 書き方 | 警告 |
| --- | --- |
| `$1` | **1件** |
| `:borrower` | 0件 |
| `$borrower` | 0件 |
| `@borrower` | 0件 |

**警告文は「参照されていない」とだけ言い、正しい書き方を教えない。**

### 修正

警告文が**受け付ける3つの書き方を名指しし、positional は一致しないことを明言**するようにした。**検査の対象範囲は変えていない**（変えたのは説明だけ）。

```text
BEFORE  ... is not referenced in its SQL source
AFTER   ... is not referenced by name in its SQL source; write it as :borrower,
        $borrower or @borrower (a positional placeholder such as $1 is not matched)
```

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 旧文言に戻す | FAIL `the message omits the accepted form ":status"` |
| M2 | 警告を一切出さない | FAIL `a positional placeholder was treated as a reference` |

### 回帰確認

`./internal/validation` ok、`./internal/workspace` ok、`./cmd/tei` ok（467秒）、**CI gate 6ステップ PASS**。

### 位置付け

**「要求はするが、従い方が書いていない」の3例目**である（第90ラウンドの `.tei`、第92ラウンドの `Function` に続く）。今回は**警告文の中に**その欠落があった。**検査を緩めず、説明だけを直した。**

## 95. 第94ラウンド（2026-11-17）: `tei view` の引数拒否が、私が実際に渡した引数と食い違っていた

目的文の「再びドッグフーディングに戻る」を実行し、**宣言した Application が `tei view` で実際に読めるか**を利用者の経路で確かめた。生出力は[第94ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND94_VIEW_ARGFOR_FAILURE_REASONS_2026-11-17/README.md)にある。

### 動いたこと（先に確認）

| 経路 | 結果 |
| --- | --- |
| `view -application loan_desk` | アプリ・semanticUses・パターン・fingerprint |
| `view -pattern ... browse` | data・query・**列一覧**（`1. borrower : std.text`） |
| `-format text/json/html/print` | **4形式すべて rc=0**（html は実際に table を描画） |
| 交差参照 | `APPLICATION_PATTERN_QUERY_APPLICATION_MISMATCH` で**別アプリのクエリを拒否** |

**宣言は本当に読める。** `model overview` の `needsAttention` も、私が入れた不正な結果列を**その subject で捕まえた。**

### 見つけた穴: 拒否メッセージが argv と食い違う

```text
$ tei view -workspace W -application loan_desk -pattern p -execute
error INVALID_ARGUMENT
  view requires exact -workspace and -application, at most one of -pattern,
  -package, or -command, without positional arguments
```

**私は `-workspace` と `-application` を渡し、セレクタを1つだけ渡していた。** メッセージは「私がしていない間違い」を説明していた。本当の理由は `-execute` が `-command` を要求すること。

原因はガードの形で、**約20個の条件が1つの文言を共有**していた。

### 修正

`switch` に分け、**それぞれが悪い flag を名指し**するようにした。**拒否する組合せは変えていない**（変えたのは説明だけ）。`-environment` の複合条件は意味を変えずに統合した。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 1つの case を旧汎用文言に戻す | FAIL `message does not say "-execute requires -command"` |

**最初の変異は `switch` を壊してビルド不能になった。** 変異が壊れているのは証拠にならないので、組み立て直してビルドが通る形で再実行した。

### 回帰確認

`./cmd/tei` ok（581秒）、`./internal/applicationview` ok、`./internal/validation` ok、**CI gate 6ステップ PASS**。

### 位置付け

**「要求はするが、従い方が書いていない」の4例目**である。今度は**私が既に従っていた**ので、文言が**私の argv と矛盾**した。**拒否の範囲を変えず、理由だけを分けた。**

## 96. 第95ラウンド（2026-11-18）: trace と knowledge-context が、同じ capability で違う本数を返す

目的文の「再びドッグフーディングに戻る」を実行し、**設計の問い面**（`trace`・`knowledge-context`）で「この能力はなぜ在り、何に支えられているか」を訊いた。生出力は[第95ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND95_TRACE_VS_CONTEXT_2026-11-18/README.md)にある。起票は [#5426](https://github.com/hat47x/tei-platform/issues/5426)。

### 動いたこと（先に確認）

`trace` は出典（`semantic/equip/desk.tei` の行・列・artifact fingerprint）を返し、`-mode full` は辺を `relation: input` / `outcome` として並べる。存在しない主体は `SUBJECT_NOT_FOUND`。`knowledge-context` は `outgoing`・`references`・`authorityLimits` 4件を返す。**どちらも読める。**

### 見つけた差: 同じ主体で本数が違う

```text
capability equip.loan_register {
    input loan equip.loan
    outcome created equip.loan        # 2つの outcome が同じ payload
    outcome overlapping equip.loan
    effect create equip.loan
}
```

| コマンド | 返り値 |
| --- | --- |
| `trace -mode full` | `total=2`（rows 2） |
| `knowledge-context` | `outgoing=3` |

### 切り分け実験

| 宣言 | trace total | context outgoing |
| --- | --- | --- |
| outcome 2つ（同じ payload） | **2** | **3** |
| outcome 1つ（同じ payload） | 2 | 2 |

**outcome を1つ減らしても trace の本数は変わらない。** trace が**同じ payload を指す2つの outcome を1本に潰している**ことが確定した。

### 原因

`internal/modelref/derivedbridge/projection.go:118` が**辺の同一性を (from, relation, to) だけで決めて**いる。`internal/index/index.go:339` は outcome ごとに依存を積むので index は3本、trace は2本。

### 何が失われるか

`inspect` は outcome 名を保っている（`['created', 'overlapping']`）。**trace では、その2つが別々の業務結果であることが読めない。** 呼び手は `total=2` を「outcome は1つ」と受け取る。

### なぜ私が直さないか

| 案 | 内容 | 判断 |
| --- | --- | --- |
| A | 同一性キーに outcome 名を含める | **正当な宣言の表現力を変える** |
| B | 「payload が同じ outcome は1本に潰す」と明文化する | 挙動不変・最小だが**契約の変更** |
| C | 辺に代表件数を持たせる | スキーマ拡張 |

**A も C も採らない。** B が妥当に見えるが明文化は契約変更なので所有者判断として起票した。**テストで固定されていない**（outcome の重複除去を検査するテストは0件）ことも記録した。

### 位置付け

**「2つのコマンドが同じ対象について違う数を言う」を見つけた回**である。どちらも正しく、**辺の同一性の定義が違う**だけだった。**私は数を合わせるのではなく、どちらが何を数えているかを確定させて起票した。**

## 97. 第96ラウンド（2026-11-18）: #5426 を解消 — 辺の同一性の限界を、数を返す場所で明文化した

前ラウンドは A（同一性キーに名前）/ B（明文化）/ C（件数）を所有者判断として起票した。**本ラウンドは既定の自律方針に従い、可逆な B を選んだ。** 生出力は[第96ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND96_EDGE_IDENTITY_STATEMENT_2026-11-18/README.md)にある。

### 何を足したか

固定文を1つ `edge-identity-is-from-relation-to-so-same-payload-outcomes-collapse` とし、**数を返す2箇所**（trace の projection と knowledge-context）に置いた。**既存の文は1つも消していない**（trace 3→4件、context 4→5件）。

### 実測（CLI）

両コマンドの `authorityLimits` に同じ文が出る。**数（2 vs 3）は変わっていない。変わったのは説明だけ**であり、A が変えてしまう「正当な宣言の表現力」には触れていない。

### 途中で3件、自分が壊した

| 症状 | 原因 | 対処 |
| --- | --- | --- |
| `Projection{}` では limits が空 | limits は `FromIndex` が組み立てる | `FromIndex(index.Derived{}, "full")` を呼ぶ |
| `Build(ir.World{}, nil, ...)` がビルド不能 | 第3引数は `sourceindex.Index` | 引数を修正 |
| derivedbridge の順序テスト3件が FAIL | **同じ limits を `projection_order_test.go` の参照実装が複製** | 参照実装も同じ並びに更新 |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | projection の文を削る | FAIL `does not state the edge identity limit` |
| M2 | **既存**の context 文を1つ削る | FAIL `the existing limit ... was dropped` |

**M2 が重要**である。追加だけを検査すると「既存を消して追加した」場合に通ってしまう。

### golden の基準も更新した（CI で検出）

CI の `repository-health` が `TestGoldenOutputUnchangedFromBaseline` で落ちた。**原因を確認したところ私の追加そのものだった**（無関係な赤ではなかった）。`tools/reference-cli-trace-benchmark` が trace 出力の digest を固定しており、`authorityLimits` を1件足したので trace を含む**10キー**が変わった。

**対照実験**: 追加した1文だけを外すと golden は通る。**差分は私の追加に完全に由来する。**

**更新後に確認**: キー数 14→14（増減なし）、変化は trace 系10件のみ、**`sourceIndex` の2キーは不変**。これは意図した影響範囲（応答文だけ）と一致する。

### 残したもの

**固定文のリストは5ファイルに複製がある。** 単一の出所にすべきかは別の設計判断なので、本ラウンドでは触っていない。

### 位置付け

**前ラウンドで「判断が要る」と返したものを、挙動を変えない案で自分で閉じた回**である。**数を返すロジックには一切触れず、その数の意味だけを書いた。**

## 98. 第97ラウンド（2026-11-18）: business-procedure で自分の capability が解決でき、realization の拒否が有効値を言わない

目的文の「再びドッグフーディングに戻る」を実行し、**自分の equip ドメインを business procedure に組み込み、宣言した capability が本当に解決されるか**を確かめた。生出力は[第97ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND97_BUSINESS_PROCEDURE_2026-11-18/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `json: unknown field "identityStatus"` | `DisallowUnknownFields`。推測したフィールドは通らない |
| 2 | `procedure schemaVersion ... is not "business-procedure-model-reference-v0"` | **正しい版を名指ししてくれた** |
| 3 | `BUSINESS_STEP_REALIZATION_UNKNOWN` ほか | realization の語が違う |
| 4 | `ok`、診断0件、**function 解決** | `realization: "application"` |

**Attempt 2 は模範的**だった。**期待値をそのまま述べている**ので次の試行で当てられた。

### 解決の実測

```text
function: {kind: capability, id: equip.loan_register,
           subject: semantic-capability:equip.loan_register,
           artifact: semantic/equip/desk.tei, line: 3, column: 12,
           role: definition, fingerprint: sha256:dd57c0f5...}
unresolvedFunction: None
```

**宣言した capability が、Source の位置と fingerprint まで含めて解決された。** 境界も確かめた: 存在しない capability は `unresolvedFunction` に残り `BUSINESS_REFERENCE_UNRESOLVED`（**推測しない**）、**別アプリ配下の capability は解決される**（resolver は application で絞らない）。

### 見つけた穴: 有効値を言わない拒否

```text
step "L-01" declares unknown realization "application-use"
```

`Realization` は**3語の閉じた集合**（`manual`・`application`・`system`）で `Valid()` がそのリストを回しているのに、**拒否文は一語も挙げない**。私は `application-use` と書いて落ち、**次の正解を推測する必要があった**。

### 修正

同じリストから文言を組み立て、**3語を名指しする**ようにした。**受理する集合は変えていない**（変えたのは説明だけ）。

```text
AFTER   step "L-01" declares unknown realization "application-use";
        valid values are manual, application, system
```

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 旧文言に戻す | FAIL `the refusal omits "manual"` |
| M2 | 文言が3語のうち2語しか挙げない | FAIL `realizationNames lists 2 of 3` |

**M2 は最初、`strings.Join` の外に文を足す形で書いてビルドを壊した。** 変異が壊れているのは証拠にならないので、`realizations[:2]` に変える形へ組み立て直した。

### 位置付け

**「要求はするが、従い方が書いていない」の5例目**である。ただし今回は**同じコマンドが直前の試行で正しい版を名指ししてくれた**（Attempt 2）。**できる時とできない時の差**が、この欠陥類型の実態である。

## 99. 第98ラウンド（2026-11-18）: 宣言した Application は本当に実行でき、実行結果は自分の限界を自分で言う

目的文の「再びドッグフーディングに戻る」を実行し、**宣言した Application が本当に実行できるか**を実利用者が最後に問う形で確かめた。生出力は[第98ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND98_EXECUTE_SURFACE_2026-11-18/README.md)にある。

### 体系的走査を先に行った（新規欠陥ゼロ）

前ラウンドまでの「閉じた語彙なのに有効値を言わない」類型を**網羅的に走査**した。

```text
'valid values are' 非テストコード        -> 21 件（良い形）
'unknown ...' 値リストなし               -> 3 件
```

3件のうち `UNKNOWN_APPLICATION_PACKAGE_REQUIREMENT` は**パーサ側が既に値を名指ししていた**（`"package requires semantic or relation"`）。残る2件は threeelement の graph 参照で**語彙が閉じていない**。**この類型は打ち止め**だった。

### 実行の経路は成立した

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | 診断なし | `pattern X command { capability ... }` |
| 2 | `UNBOUND_*` | 環境束縛が要る |
| 3 | `VIEW_FAILED: capability <pattern id>がありません` | **`-command` は capability id** |
| 4 | `INVALID_COMMAND_INPUT: missing inputs: [loan]` | `-input loan=...` |
| 5 | **成功** | `mode: reference` / `committed: true` / `persisted: false` |

### 出力は自分の限界を自分で述べていた（重要な確認）

```text
mode: reference (no durable effects)
committed: true (reference unit of work)
persisted: false (persistence: not-applicable, durability: none)
difference-check: not observed (this executor does not enumerate its operations)
```

**`committed: true` だけを読むと「永続化された」と誤読しうる**が、同じ出力が `persisted: false`・`durability: none` を**並べて**いる。JSON 側も `appliedUnobserved: true` を持つ。**私はこれを欠陥と呼ばない。**

### 直さなかったもの（記録）

| 観察 | 判断 |
| --- | --- |
| `-command` に pattern id を渡すと `capability <id>がありません` | **その id は実際に capability でない**ので記述は正確。flag help が種別を書いている |
| 一部のエラー文が日本語（JSON API 内） | 非テスト Go に **108 件**あり、リポジトリの文書言語と一致する。**方針の判断なしに一括変換しない** |

**どちらも起票しない。**

### 位置付け

**「実行できるか」を最後に問うた回**であり、答えは**成立する**だった。同時に、**出力が自分の限界を自分で述べている**ことを確認した。**欠陥を作らなかったことと、直さないと決めた理由を記録するのも成果**である。

## 100. 第99ラウンド（2026-11-18）: 2ファイルの構文エラーは両方reportされ、text と json は5件で一致する

目的文の「再びドッグフーディングに戻る」を実行し、**2つの独立ファイルがそれぞれ構文エラーを持つとき、両方が報告されるか**を確かめた。古い記録に「そのファイル以外は調べていない」という文があり、**それが今も真か**を検証したかった。生出力は[第99ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND99_MULTIFILE_AND_TEXT_JSON_PARITY_2026-11-18/README.md)にある。

### 実測: 両方reportされた

```text
semantic/probe/a.tei:8:22  error PARSE_ERROR unexpected token "}"
semantic/probe/b.tei:4:31  error PARSE_ERROR expected attribute, relation, candidate-key, ...
note VALIDATION_INCOMPLETE 2件の構文の指摘を同じ読み込みで集めました。…
```

**古い文（"files other than that one were not examined"）はもう出ない。** 代わりに「2件を集めた」と**件数まで言う**。

### 構文エラーは意味検証を止める — そして正直に書かれている

| 手順 | 結果 |
| --- | --- |
| a.tei に構文エラー、b.tei に意味エラー | **PARSE_ERROR 1件のみ**、`意味検証は実行していません` |
| a.tei の構文エラーを直す | **`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` が現れる** |

**対照実験で、note の文が文字通り真であることを確認した。** JSON 側も `incomplete.reason = syntax-coverage-unverified` で同じ事実を持つ。健康なワークスペースでは `incomplete` は**現れない**。

### 自分が誤った計器を使った（訂正）

「text は2件、json は5件」と読み、**モード間で件数が食い違う**と疑った。実際には `grep -E "error|warning"` はその文字列を含む行だけを抽出するため、表示上どちらの語も含まない診断を取りこぼしていた。`grep -E` は行頭一致ではない。生の出力をタブ区切りで読み直すと **text 5行 / json 5件で一致**。実装は同じ `operations.ValidateWorkspace` を共有しており（`#3420`）、**私の数え方が誤っていた。**

### 既存のテストが既に守っていた

`TestValidateWorkspaceCollectsSyntaxWithoutPartialWorld`（**3ファイル**・`AdditionalDirect` 2件・`incomplete.reason`）、`TestTextOutputSaysTheRunIsIncomplete`（`were not examined` を**出さないこと**を明示検査）ほか。**すべて PASS。私が確かめたかったことは既に固定されていた。**

### 位置付け

**「古い記録の文が今も真か」を測った回**であり、答えは**偽（改善済み）**だった。同時に**私は計器を誤り、「モード間で食い違う」と一瞬疑った**。生データを読み直して訂正した。**既存テストが既に守っていたことも確認した**ので、起票しない。

## 101. 第100ラウンド（2026-11-18）: `tei requirements` は宣言から導出され、その出所を名指しする

目的文の「再びドッグフーディングに戻る」を実行し、未使用だった最後の面 **`tei requirements` と `tei world`** を使った。問いは「**ワークスペースが満たすべき要件が、宣言そのものと区別して読めるか**」。生出力は[第100ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND100_REQUIREMENTS_DERIVATION_2026-11-18/README.md)にある。

### 導出は成立し、出所を名指しする

`requirements` は**宣言の一覧ではなく、宣言から導いた要件**を返す。各要件は `origins[].introducedBy` と `reason` を持つ。

```json
{"environment": "development", "scope": "build", "kind": "toolchain", "name": "go",
 "origins": [{"introducedBy": "custom-go:order_entry.compose_order_summary",
             "reason": "build custom Go realization"}, ...]}
```

**「何が要件か」と「なぜそれが要件か」が同じ entry にある。**

### 自分の宣言が要件を増やすことを実測した

| 段階 | requirements 件数 | 自分の寄与 |
| --- | --- | --- |
| 束縛なし | 6 | **なし** |
| `bind equip_app.equipment` を追加 | **8** | `staging/build/toolchain: go`、`introducedBy=custom-go:equip.loan_register` |

**宣言 → 要件の因果が、件数と出所の両方で確認できた。**

### 途中で2回疑い、2回とも否定された

**疑い1**: custom-go 宣言があるのに要件が出ない → `derive.go:100` が条件を明示していた。**要件は「環境ごと」の概念**で、束縛の無い環境に要件を作らないのは**設計**。

**疑い2**: catalog が `requirements` を契約として広告しているのに、設計文書は「内部デバッグ出力（Owner判断）」と書いている → **その1行は `### 10.3 … （提案）` の下にあり、提案だった**。同じ文書の §194 が「§10.1 は2026-10-31時点の記録であり現在の実装ではない」と明記し、`CLI_JSON_OUTPUT_CONTRACT_2026-10.md` §132 が **A案（推奨）** として採択を記録している。実測でも5コマンドのうち**4つが `enveloped`**（`world` のみ `raw`）。

**文書は「提案」と「現状」を正しく区別しており、私が区別しなかった。**

### 位置付け

**「要件は宣言から導かれ、出所を名指しする」ことを確認した回**である。同時に**疑いを確定させる前に出典の区分（提案か現状か）を読む**必要があった。

## 102. 第101ラウンド（2026-11-18）: #4178 は既に解消済みで、本文の再現手順は現在の main で成立しない

目的文の「起票～解消まで」を全うするため、**自分の生きている起票を棚卸し**した。`#4178`（「validate が最初の構文エラーで停止し、他のファイルを検査しない」）が OPEN のままだったので、**本文の再現手順をそのまま実行**して現状を測った。生出力は[第101ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND101_ISSUE4178_ALREADY_FIXED_2026-11-18/README.md)にある。

### 実測: 本文の3ファイルで3件とも報告される

```text
semantic/a.tei   data Broken { attribute x type }
semantic/b.tei   data Broken2 { attribute y frobnicate }
semantic/c.tei   type Bad from
```

```text
$ tei validate -workspace <ws>
semantic/a.tei:2:32  error PARSE_ERROR unexpected token "}"
semantic/b.tei:2:28  error PARSE_ERROR expected "type"
semantic/c.tei:3:1   error PARSE_ERROR unexpected token ""
note VALIDATION_INCOMPLETE 3件の構文の指摘を同じ読み込みで集めました。…
```

**本文の「報告されるのは1件」は、現在の挙動ではない。**

### 解消した版

| commit | 内容 |
| --- | --- |
| `9ba441278`（PR #4400、main の ancestor） | `feat(validate): collect independent source syntax errors` |
| #4248 / #4385 | 「止まったことを出力に明示する」段階 |

`9ba441278` は `cmd/tei/validate_multiple_syntax_test.go` と `internal/operations/validate_test.go` を追加しており、**複数ファイルの収集はテストで固定されている**（第99ラウンドで PASS を確認済み）。

### 残る未検証範囲（本 issue の主張ではない）

本文が併記していた**「import をまたぐ依存の収集」「Application 宣言失敗時の子 Source 解決」**は再現範囲の外で**未検証**。**本 issue は close したが、この範囲は起票しなかった** — まだ欠陥と確定していない、測るべき対象である。

### 位置付け

**「起票した issue を、本文ではなく実測で判定した」回**である。私は `#4178` を「未解決」として持ち続けていたが、**本文の再現手順をそのまま流せば判定できた**。**起票は状態ではなく、測り直すべき仮説である。**

## 103. 第102ラウンド（2026-11-18）: semantic/ の根に別の宣言を書くと、配置を言わない

前ラウンドで `#4178` が**本文ではなく実測で**判定できることを示した。同じ方法を [#4169](https://github.com/hat47x/tei-platform/issues/4169) に適用した。生出力は[第102ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND102_SEMANTIC_ROOT_PLACEMENT_2026-11-18/README.md)にある。

### 主張2点を測った

| 主張 | 実測 |
| --- | --- |
| 1. 構文・文法・配置を返すコマンドが無い | **今も真**（30コマンドに該当なし、catalog の説明にも配置案内なし） |
| 2. パターン5種が「でたらめな語」と同じ診断 | **既に解消**（5種すべてが配置を名指し、`frobnicate` は汎用のまま） |

### 見つけた残り: 逆向きの配置

**semantic/ の根**に `pattern` を書くと `expected "namespace"` になる。**`pattern` は宣言表に載っているのに配置を言わない。** 原因は `ParseSemanticFile` が `expectText("namespace")` を**先に**呼ぶこと。

### 修正

`expectText` の**前**に配置検査を置いた。`namespace` 自体が宣言表にあるため、**その語だけ除外**する（除外しないと正しいファイルが「宣言できない」と言われる）。

```text
BEFORE  expected "namespace"
AFTER   "pattern" starts an application pattern, which cannot be declared in a
        semantic namespace source; declare it under applications/<application>/patterns, ...
```

**unknown 語は汎用メッセージのまま。受理・拒否の範囲は変えていない。**

### 変異試験（2回やり直した）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 配置検査を削る | FAIL `kept the generic message` |
| M2 | `namespace` の除外を外す | FAIL `a valid semantic file was refused` |

**M2 は最初、既存2テストとも通ってしまった。** 「未知語は汎用のまま」のテストは**通るのが正しい**ので、**除外の必要性を検出できない**。**有効な semantic ファイルを入力する3本目を足してから**、M2 が落ちることを確認した。

### 回帰確認

`./internal/syntax` ok、`./internal/workspace` ok、`./cmd/tei` ok（234秒）、**CI gate 6ステップ PASS**。

### 位置付け

**「起票の主張を1点ずつ測り、解消済みと未解消を分けた」回**である。主張2は既に直っており、その**逆向き**が残っていた。**変異試験が通ってしまう理由を疑い、テストを足してから再実行した**のが要点である。`#4169` の主張1（配置を引くコマンド）は設計判断を伴うため**未解消のまま**残す。

## 104. 第103ラウンド（2026-11-18）: model catalog は migration・release を数えるが列挙しない — そして理由を言わない

前2ラウンドと同じ方法で、最後に残った自分の起票 [#4128](https://github.com/hat47x/tei-platform/issues/4128) を**本文ではなく実測で**判定した。生出力は[第103ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND103_CATALOG_SCOPE_2026-11-18/README.md)にある。

### 本文の再現手順はパスが違っていた

本文は `databases/<db>/migrations/<id>.tei` 等と書いているが、**loader は別の形を読む**:

```go
migrations  -> databases/<db>/migrations/<id>/migration.tei
db releases -> releases/databases/<db>/<ver>.tei
solutions   -> releases/solutions/<solution>/<ver>.tei
```

本文どおりに置くと `WORKSPACE_SOURCE_ROOT`（「どの loader も読まない」）が出る。**正しい形に置くと警告は消え、`world` の件数が増えた。** そのまま試すと「未再現」と誤判定していた。

### 主張の判定: 半分正しい

| 見た目 | 実測 |
| --- | --- |
| `declarationCounts` | **数える**（migrations 1→2、total 79→82） |
| `entries` | **増えない**（72→72） |
| `model overview` | `sectionScope.notCoveredKinds` に3種とも明記 |
| `model catalog` | **そんな欄が無い** |

**「扱いません」は言い過ぎだが、「entry として辿れない」は事実。** そして **catalog はその理由を説明できなかった。**

### 修正

`overview` が既に持つ `sectionScope` を **catalog にも載せた**。同じ関数を共有しているので、2つのコマンドが**別の答えを返せない**。**挙動は変えていない** — 列挙範囲は同じで、**「列挙しない理由」を言うようになった**だけである。

### 変異試験（2回目は通ってしまった）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `out.SectionScope = sectionScope(...)` を削る | FAIL `scope does not name its selection rule` |
| M2 | 共有関数の covered 集合を空にする | **最初は2テストとも PASS** |

**M2 が通った理由**: テストが「covered と not-covered が重ならない」ことだけを見ていた。**covered が空なら自明に真**である。**逆向き（entry がある kind が not-covered に居ないこと）を足してから**、M2 が FAIL することを確認した。

### 読み取れないこと（NOT RUN）

`entries` に3種を**実際に列挙する**案は catalog の契約を広げる設計判断なので**触っていない**。`inspect`/`trace` が3種を解決できるかは**未検証**（`readableWithoutSection` は「できる」と言うが実測していない）。

### 位置付け

**「起票の主張を、再現手順の誤りまで含めて測った」回**である。

## 105. 第104ラウンド（2026-11-18）: `model search` の受入条件6件を実測し、#5228 を閉じる

`#4178`（第101）・`#4169`（第102）・`#4128`（第103）と同じ方法を、**最後に残った起票** [#5228](https://github.com/hat47x/tei-platform/issues/5228) に適用した。生出力は[第104ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND104_ISSUE5228_CRITERIA_2026-11-18/README.md)にある。

### 本文の主張は既に成立しない

```text
$ tei commands -> 30コマンド
  search/locate-like: ['model locate', 'model search']
```

本文の「検索を表すものが1つも無い」は**現在の挙動ではない**（`0402bc2f4` 以降）。

### 受入条件6件を1件ずつ測った

| # | 条件 | 実測 |
| --- | --- | --- |
| 1 | `tei commands` に載り、広告flag＝受理flag | **PASS** |
| 2 | `artifactPath` と `line` を返し、行が実際に語を含む | **PASS**（実例つき） |
| 3 | 一致0件が終了コード0 | **PASS**（`exit=0`） |
| 4 | `-kind` が結果を絞る | **PASS**（全体→11件、`kindCounts` 1種） |
| 5 | `snapshotFingerprint` が他3コマンドと同じ値 | **PASS**（search=overview=locate=inspect） |
| 6 | 既存 catalog 走査の再利用 | **コードの性質。CLI から観測できず NOT RUN** |

### 本文の例は「見つからない」が、その理由は応答が言う

`sales_core.order_legacy` は **`releases/` にしか無い**ので `total: 0`。**欠陥ではない** — `coverage.notSearchableKinds` が7種を、`coverage.notDerived` が4件を列挙している（`#5485` の `661a5da90`）。

**私は最初、トップレベルの `note` を探して「説明が無い」と誤読した。実際は `coverage` の下にあった。** 同じ見落としを第103ラウンドでもしている（`sectionScope`）。

### 気づいた非同値（起票しない）

`snapshotFingerprint` を持つのは search・overview・locate・inspect の4つで、**`model catalog` だけ持たない**。計算は可能だが、catalog は既に `worldFingerprint` と `sourceIndexFingerprint` を**両方**返しており、呼び出し側が同じ値を作れる。**「他のコマンドと同じ欄が無い」こと自体は欠陥ではない**ので起票しない。

### 位置付け

**「起票の本文を信じて未解決扱いを続けるのを、4回連続でやめた」回**である。`#4178`・`#4169`・`#4128`・`#5228` はいずれも**本文が古く、実測すると状態が違った**。

## 106. 第105ラウンド（2026-11-18）: `desired-schema` は「マッピングが無い」と「表が無い」を区別しない

目的文の「再びドッグフーディングに戻る」を実行した。未使用だった面 **`tei desired-schema`** を使い、**自分の equip 設計に足りないものを答えられるか**を問うた。生出力は[第105ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND105_DESIRED_SCHEMA_EMPTY_2026-11-18/README.md)にある。

### 動くことは確認した

参照の `sales_core` では**2テーブル・列・主キーまで含む JSON**が返り、`equip` に正しいマッピングを書けば**自分のテーブルも同じ形で出る**（`-format sql` も同じ定義から作られる、`#2586`）。

### 見つけた欠落

**マッピングを1つも書いていない `equip_core`** では:

```text
$ tei desired-schema -workspace W -database equip_core -provider postgres
{
  "database": "equip_core"
}
exit=0
```

`tables` は `omitempty` なので**現れない**。**「まだ書いていない」と「書いたが表が0件」が同じ出力**になる。`validate` も警告しない（`UNBOUND_DATABASE_REQUIREMENT` は環境束縛の話で別の事実）。

### 非対称が問題

正しく書くまでの2回の失敗は、**どちらも直し方を名指ししてくれた**:

```text
PERSISTENCE_MAPPING_DATABASE_NAMESPACE_MISMATCH ... but is outside its namespace
PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY  ... does not declare uses semantic equip
```

**0件のときだけ、何も言わない。** 「次に何を書くべきか」を問うた呼び出し側への答えが**「空です」だけ**である。

### 起票

[#5511](https://github.com/hat47x/tei-platform/issues/5511) を起票した。**設計判断を伴う**ため、案を3つ並べたところまでで止めた（A: `mappingCount` 追加＝**既定案**、B: `tables` 常時出力、C: `validate` の警告）。**既定案 A を選ぶ理由**は `desired-schema` が `tei.cli.*/v0` の envelope を持たない raw 出力であり、**追加のみが既存の読み手を壊さない**ため。

### NOT RUN

- 実 PostgreSQL への DDL 適用（SQL は生成したが**実行していない**）。
- 空スキーマでの `-format sql` の出力（**何も出なかった**。起票の対象に含めた）。

### 位置付け

**「設計者が次に書くべきものを答えられるか」を問うた回**で、答えは**「半分」**だった。**直前の2エラーは直し方を名指ししていた**のに、**0件のときだけ何も言わない**という非対称を見つけた。

## 107. 第106ラウンド（2026-11-29）: `desired-schema` に `mappingCount` を足し、#5511 の案Aを実装した

前ラウンドが起票した [#5511](https://github.com/hat47x/tei-platform/issues/5511) の**案Aを実装**した。生出力は[第106ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND106_DESIRED_SCHEMA_MAPPING_COUNT_2026-11-29/README.md)にある。

### 委任と差し戻し（この回の要点）

`step-cc` シム経由で **Step 3.7 Flash に実装を委任**し、**Step 5 Preview に独立レビューを委任**した。Step 3.7 は3ファイルの差分を返したが、**そのままでは統合できなかった**。

| # | 委任先の誤り | 判定 |
| --- | --- | --- |
| 1 | `MappingCount = len(snapshot.Tables)` | **表の数を「マッピング数」として出した**。`realizeDesiredTables` は1 mapping につき1 table を append するので**今日は偶然一致するが、意味は「表の数」**。将来 mapping が複数表を生む変更で**静かに嘘になる** |
| 2 | `physical.SchemaSnapshot` に欄を足した | **観測スキーマの生産者と型を共有**（`internal/artifact/ddlcheck.go:115`、`internal/index/observed.go`）。観測スナップショットに mapping は無く、**そこに 0 が出るのは偽の陳述** |

**私は委任先の差分を破棄し、自分で書き直した。** `cmd/tei/main.go` の**このコマンドの出力にだけ**応答型を挟む:

```go
type desiredSchemaResponse struct {
    physical.SchemaSnapshot
    MappingCount int `json:"mappingCount"`
}
```

`countDatabaseMappings` は**`realizeDesiredTables` と同じフィルタ**（`m.Database == databaseID`）で数える。**型を共有しないので観測経路は一切変わらない。**

### 実測

| ケース | 出力 |
| --- | --- |
| `equip_core`（0件） | `{"database":"equip_core","mappingCount":0}` |
| `sales_core`（2件） | `{"database":"sales_core","tables":[...],"mappingCount":2}` |
| `-format sql` | **変化なし** |

### 変異試験（片方は通ってしまう）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `MappingCount` フィールドを削る | **build failed** — *壊れた変異は証拠にならない* |
| M2 | `len(snap.Tables)` に戻す（委任先の誤り） | **PASS** |

**M2 が落ちないことを記録する。** この経路では両者が同値であり、**テストで区別できない**。区別できるのは**観測経路に欄が出ないこと**で、それは**型を共有しない設計**で担保している（テストでは観測できない）。

### NOT RUN

- 実 PostgreSQL への DDL 適用。
- **Step 5 Preview のレビューは2回とも途中で打ち切られ、結果を得られていない。本ラウンドの判定は私自身の測定であり、独立レビューではない。**

### 位置付け

**委任した成果物を、そのまま採らなかった回**である。Step 3.7 の差分は**動いていた**（テストも通った）が、**名前と実体、型の共有という2点で誤っていた**。**「動く」と「正しい」は別**であり、**委任先の出力は私が読んで判定する対象であって、事実ではなかった**。

## 108. 第107ラウンド（2026-11-29）: 三要素モデルの列挙値が検査されず、片方は素通りし片方は黙って消える

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei three-element`** で実行した。既存 [#6113](https://github.com/hat47x/tei-platform/issues/6113)（私が起票し OPEN）の主張を**本文を信じず実CLIで測り直した**。生出力は[第107ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND107_THREE_ELEMENT_VALUE_RANGE_2026-11-29/README.md)にある。

### 前提: 正しいモデルは受理され、未知の「フィールド」は拒否される

`schemaVersion` は `tei.three-element.model/v0`（`internal/threeelement/model.go:12`）。フィールド名を推測すると `DisallowUnknownFields`（`decode.go:37`）で落ちる。**この厳格さは正しい。だが「既知のフィールドの未知の値」は拒否もされない。**

### 実測: 値域を検査しているのは1つだけ

| フィールド（型コメントの列挙） | 実測 |
| --- | --- |
| `DataRelation.Kind` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `DataAttribute.Type` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `ThreeElementModel.Effect` | `"write-allowed"` → **ok / 0 error / 0 warning** |
| `BusinessElement.Role` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `CrossReference.Kind` | `"frobnicate"` → **ok / 0 error** |
| `FunctionOperation.Operations` | `"Z"` → **`UNKNOWN_OPERATION_LETTER`（error）** |

**#6113 の主張は正しい。** 検査は `Operations` の1箇所だけ。

### 新しい発見: 素通りと黙って消えるの非対称

`validate` が ok なだけでは下流が分からない。2つの投影を測った。

**(a) CRUD の `source` は下流へそのまま流れる**:

```json
{"dataId":"sales.order","functionId":"sales.order.submit","create":true,"source":"frobnicate"}
```

消費者は `source` を `declared|derived|inferred` として読む前提なので、**未知の値が分類として流通する**。

**(b) 一方 `CrossReference.Kind` の未知値は黙って消える**。`three-element cross-reference` の出力は `businessFunction:null, businessData:null, dataData:null` で、**その cross-reference はどの束にも入らず、診断も出ない。** `"frobnicate"` は出力に**現れない**。

**同じ「未知の列挙値」が、片方は偽の分類として流れ、片方は痕跡無く消える。どちらも `validate` は ok と言う。**

### 起票の扱い

**新規起票はしない。** #6113 が既にこの語彙・値域・Presence を所有しており、**重複起票は分割を招く**。**#6113 へ上記の実測をコメントとして追加**し、とくに非対称を**受入条件の材料**として渡した。

### NOT RUN

- 修正・正負試験（**実装を変更していない**。#6113 は既存Ownerへの引き渡しが目的）。
- 他サブコマンド（`diff`・`crud-cell`・`crud-snapshot`・`rea-*`）。
- **Step 3.7 Flash への委任は1回投入したが `plan/NOW.md` 等の読み込みで打ち切られ、表を得られていない。本ラウンドの測定は私自身の実行による。**

### 位置付け

`validate` の `ok` は `okScope: structural-diagnostics-only` と自分で限定しており**嘘は言っていない**。問題は**その限定の外側で未知の値が静かに流れるか消えるか**であり、**そこは誰も表明していない**。

## 109. 第108ラウンド（2026-11-29）: `three-element diff` は属性の中身も関係の種も見ておらず、コメントが「見ている」と嘘をついている

前ラウンドの測定を現main（`daebbf996`）で測り直した。生出力は[第108ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND108_DIFF_MISSES_ATTRIBUTE_CONTENT_2026-11-29/README.md)にある。

### 前ラウンドの指摘は、一部が既に解消していた

`0224e55c9`（**PR #6162**、#6113 の TE-MS-01）が `DataRelation.Kind` と `CrossReference.Kind` の語彙検査を足していた。**私の前ラウンドのコメントを起点に別の作業が進んだ。**

| フィールド | 前ラウンド | 現main |
| --- | --- | --- |
| `DataRelation.Kind` | ok / 0 error | **`UNKNOWN_RELATION_KIND`（warning）** |
| `CrossReference.Kind` | ok / 0 error | **`UNKNOWN_CROSS_REF_KIND`（error）** |
| `DataAttribute.Type` / `Role` / `Effect` | ok / 0 error | ok / 0 error（**#6162 が「表示専用」として閉じた**） |

**その「表示専用」という主張を測った**: 未知値は three-element の**どの出力にも現れない**ので、`Type`/`Role` については正しい。**ただし `Effect` は誰も読んでおらず、`effect:"write-allowed"` と書いても report にすら出ない**（別途記録）。

### 本ラウンドの欠陥: `diff` の盲点と、偽のコメント

`internal/threeelement/diff.go:239` の `equalData` は「属性・関係の中身の変更は JSON summary 経由で changed として扱う（conservative）」と書いている。**実測**:

| 編集 | 検出 |
| --- | --- |
| **属性の中身**（`nullable` false→true） | **0件** |
| **属性の名前**（`id`→`order_id`） | **0件** |
| 属性の**個数** | 1件 |
| **関係の種**（`one-to-many`→`many-to-one`） | **0件** |
| 関係の**個数** | 1件 |
| データ要素の**名前** | 1件 |

**`summarize()` は `Changed` を組み立てるときだけ呼ばれる**（`diff.go:281`）。`equalData` が `true` を返せば `Changed` は作られず、**`summarize` は決して呼ばれない**。つまり**コメントの主張は偽**で、**個数だけ見て中身は一切見ていない**。

**モデルを変えたのに `changed: null` が返る**ため、著者は**自分の変更が比較結果に出ないことを知らない**。`authorityLimits` の `identical-fingerprints-are-not-guaranteed-by-empty-diff` は「空の diff は同一の証明ではない」と正しく述べているが、**その注意書きが守るべき「差分は出る」という前提が崩れている**。

### 起票

[#6173](https://github.com/hat47x/tei-platform/issues/6173) を起票した。**修正は次ラウンド以降**（`equalData` を中身まで比較するのは**挙動の変更**であり、空 diff の意味を先に決める必要がある）。

### NOT RUN

- 修正・正負試験。`crud-cell`・`rea-*`。
- **Step 3.7 Flash / Step 5 Preview への委任は、前ラウンドで `--no-tools` を渡したために子がファイルを読めず打ち切られていた。今回その誤りを特定したが、委任は本ラウンドでは実行していない。**

### 位置付け

**「前ラウンドの指摘が既に解消されていたことを確認し、その先へ進んだ」回**である。`#6162` は**私のコメントを起点にしている**が残り3つを閉じた。私は**その主張を測って妥当性を確認し、より大きな穴（diff が見ていない）**を見つけた。**コメントが実装について嘘をついている**という、これまでと同じ類型である。

## 110. 第109ラウンド（2026-11-29）: `three-element diff` が属性の中身と関係の種を検出するようになった

前ラウンドが起票した [#6173](https://github.com/hat47x/tei-platform/issues/6173) を**実装して解消**した。生出力は[第109ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND109_DIFF_CONTENT_FIXED_2026-11-29/README.md)にある。

### 修正1: 中身を比較する

`equalData` の末尾を **`equalJSON(a.Attributes, b.Attributes) && equalJSON(a.Relations, b.Relations)`** にした。`equalJSON` は `json.Marshal` のバイト列を比較する。**フィールドを列挙しないので、`DataAttribute`/`DataRelation` に将来フィールドが増えても比較から漏れない。**

### 修正1だけで足りなかった: 検出するが中身が見えない

最初の実装でテストを走らせると、**変化は検出される（`changed` 1件）のに `Before` と `After` が同じ文字列**だった。

理由: **`summarize()` は 120 バイトで切り詰める**（`diff.go:281`）。データ要素全体を符号化すると、**`relations` は 120 バイトの外**に落ちる。つまり**関係の種を変えたのに前後が同じに見える**。

**私は最初、テストの期待値が違うのだと思った。実際は実装が半分しか直っていなかった。**

### 修正2: 変わった部分だけを名指しする

`dataChangeSummary` を足し、**どの部分が違うかを特定してから**その部分だけを `summarize` する。前後の文字列が「どこが違うか」を名指しするので、**120 バイトの制約に影響されない。**

### 実測（修正後）

| 編集 | 検出 | `Before` / `After` |
| --- | --- | --- |
| 属性の `nullable` | 1件 | `attributes=[...key:true]` / `...nullable:true...` |
| 属性の名前 | 1件 | `...name:"id"...` / `...name:"order_id"...` |
| 関係の種 | 1件 | `relations=[...]` / `relations=[...]` |
| **同一モデル同士** | **0件** | — |

**同一モデル同士が 0 件であることが重要** — 検出を足したことで**偽陽性が出ていない**。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `equalData` を**個数だけの比較に戻す**（元の欠陥） | **FAIL** `0 changed entries, want 1`（3ケースすべて） |
| M2 | 中身の比較は保ち、`summarize` を**要素全体**に戻す | **FAIL** `summary does not name the changed part` + `same text on both sides` |

**M2 が落ちるのは正しい** — 中身の比較だけでは**読者に何が変わったか伝わらない**。

### 回帰確認

`./internal/threeelement`、**diff を間接的に使う** `./internal/documentdraft`・`./internal/reacandidate`・`./tools/reference-subsystem-partition`、`./cmd/tei -run ThreeElement` がすべて ok。**CI gate 6ステップ PASS。**

### NOT RUN

**Step 3.7 Flash / Step 5 Preview への委任は実行していない**（前ラウンドで `--no-tools` を渡した誤りを特定したが、修正が小さく自分の測定で足りると判断した）。`crud-cell`・`rea-*`。

### 位置付け

**「偽のコメントを、実装で真にした」回**である。**最初の修正は半分で、テストがそれを教えた**。私はテストの期待値を疑ったが、**実装の側が不完全だった**。**「検出する」と「読者に伝わる」は別**であり、両方を直して初めて `#6173` が閉じる。

## 111. 第110ラウンド（2026-11-29）: `three-element-diagram` の既定タイトルが文字化けしたまま出荷され、テストが誰も見ていない

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei model document-draft` / `document-reconcile`** で実行した。**`ok:true` を返す出力の中に壊れた値が無いか**を探した。生出力は[第110ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND110_DIAGRAM_TITLE_MOJIBAKE_2026-11-29/README.md)にある。

### まず round-trip が成立することを確認した（ここは良い）

| 操作 | 結果 |
| --- | --- |
| `document-draft`（`element-explanation` / `sales.order`） | `ok:true`、`draftId`・`authorityLimits` 付き |
| その draft を `document-reconcile` | `ok:true`、`status: current` |
| **モデルを1箇所変えて再 reconcile** | `status: **stale**`、`diffs` 3件、**`occurrences` 3件が `generation-conditions-changed` / `content-changed`** |
| `crud-cell`（一致する fingerprint） | `ok` |
| `crud-cell`（モデルが変わった後） | **`STALE_SNAPSHOT`** |

**「読んで、保存して、変わったら再確認を求める」経路は成立している。**

### 見つけた欠陥: `ok:true` の中の文字化け

`-document-kind three-element-diagram` の既定タイトルが `"闕ｳ闃ｽ・ｦ竏ｫ・ｴ・ｰ陋ｻ繝ｻ譴ｵ陜暦ｽｳ: sales"` として出荷される。**`ok:true` で、タイトルだけが壊れている。**

**原因はリテラルそのもの** — `internal/documentdraft/diagram.go` の `buildDiagramTitle` の1行だけが UTF-8 として壊れている。同じパッケージの他の日本語（`"仕様書（…章）"`・`"— 要素説明"`）は正しい。

### 履歴を調べた（推測しないため）

- `git log -S` で **`03dabdf79`（PR #6126）** がこの行を書き換えたことを特定。
- **直前の版も別の壊れたバイト列**で、**正しい日本語の版が履歴に存在しない。**
- `cp932`/`shift_jis`/`euc_jp` のいずれでも往復復元できず、**元の語は不明**。

**したがって私は推測で日本語を書かない。**

### なぜテストが通ったか

`grep -rn 'buildDiagramTitle' --include='*_test.go'` は**0件**、`three-element-diagram` の `title` を検査するテストも**0件**。既存テストは `ok` と `documentKind` を見ており、**タイトルの中身は誰も見ていない。**

### 起票と既定案

[#6188](https://github.com/hat47x/tei-platform/issues/6188) を起票した。**既定案 A** = タイトルを日本語に依存しない形（`"three-element diagram: " + name`）にする。**理由は「復元できない文字列を推測で埋めない」**。案 B（正しい日本語にする）は**元の語が不明なまま新しい語を選ぶ Owner の語彙判断**なので既定にしない。**覆す条件も書いた。**

### 診断品質は良好（併せて確認）

`document-draft` の誤用5件は**いずれも従い方を名指しした**（対応種の列挙、宣言していない subject の指摘、必要な `-application`/`-model` の提示）。**`-h` も全フラグを広告していた。**

### NOT RUN

修正・正負試験（**起票のみ**）。`knowledge-qualify`・`knowledge-review-*`・`rea-*`。**Step 3.7 Flash / Step 5 Preview への委任は実行していない。**

### 位置付け

**「`ok:true` は正しさの証明ではない」回**である。round-trip と再確認要求が**正しく動いている**ことを確認したうえで、**同じ面の `ok:true` の中に壊れた文字列**を見つけた。**テストが「タイトルを見ていない」という穴**が、そのまま出荷に至った理由である。

## 112. 第111ラウンド（2026-12-01）: 演算子の行集合例の `presence` セルは、#6221 で既にセル位置へ拒否されていた

目的文の「CLI利用主体で自律的に計画～検証」を、未使用の面 **演算子の行集合例（`<!-- tei: cases of … -->`）** で実行した。#6198 が「presence 入力の無効な本文セルをセル位置で拒否しない」と主張していたので、**現mainで実測した**。生出力は[第111ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND111_OPERATOR_PRESENCE_CELL_2026-12-01/README.md)にある。

### 修正は既に main に入っていた

`883fea73c`（**PR #6221**）が `attachOperatorRowCases` に型別のセル検査を足していた。**issue は OPEN のままだったが、実装は存在した。** `span` は `table.CellSpans[rowIndex][name]` から取られている。

### 実CLIで受入条件を測った

| ケース | 結果 |
| --- | --- |
| `present` / `absent` / `not-fetched` / `present` | **ok** |
| 先頭セルを `true` に変更 | **PARSE_ERROR** `operator-cases.tei.md:6:3`、`must be present or absent` |
| 先頭セルを `"absent"` に変更 | **PARSE_ERROR** 同じ `6:3`、`must be present or absent` |
| 空欄 | **ok** |
| `over no rows`（mark に記述） | **ok** |
| **宣言と表を別 source に分けた** | **同じ `6:3` を指す** |
| 結果不一致 | **`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`**（`PARSE_ERROR` とは別） |

**受入条件は満たされていた。**

### 途中で2回、私の再現手順が違っていた

1. **`.tei.md` に `tei.rule-authoring/v0` と `tei.authoring/v1` の両方を選んだ** → `TEI_MD_PARSER_AMBIGUOUS`。**1 source を読める言語は1つだけ**という正しい拒否。
2. **`tei.authoring/v1` だけで operator を `.tei` に書いた** → `expected type, data, capability, ...`。**operator は rule-authoring の構文**であり、authoring の `.tei` には書けない。

**正しい形は `tei.authoring/v1` を選び、operator 宣言も表も `.tei.md` の `tei` fence／mark で別 source に書くこと。** これで受入条件どおりに動いた。

### 任意テキストの診断は1段早い（記録するが起票しない）

`banana` は**表を読む段階で** `input "value" of row 1: "banana" is not a value any type here writes` となり、`present/absent` は案内されない。**理由は署名がまだ無く、任意テキストを型なしで拒否しているため**。

**ただし #6198 が明示した受入条件は `true` と引用付き `"absent"` の2件**であり、その2件は `present/absent` を案内する。**任意テキストの診断改善は別の設計判断**なので、本ラウンドでは起票しない。

### 委任の状況

- **Step 3.7 Flash** に独立レビューを依頼（`--approval-mode auto`）。
- **Step 5 Preview** にも独立レビューを依頼したが、**返った内容は別ツール（repository-dependency-report）のレビューで、#6198 の回答ではなかった**。**委任先の出力は事実として使わず、本ラウンドの判定は私自身の実CLI測定による。**

### NOT RUN

修正・正負試験（**修正は不要だった**）。`crud-cell`・`rea-*`。実DB・実Provider・実Host、HTTP・Desktop。

### 位置付け

**「issue が OPEN でも、現mainでは既に直っている」ことを実測で判定した回**である。**本文を信じて未解決扱いを続けるのではなく、受入条件を1件ずつCLIで確かめた。** 再現手順を2回間違えたことも、**言語選択と operator 構文の置き場所を学ぶための実測**として記録した。

## 113. 第112ラウンド（2026-12-01）: `knowledge-review-handoff` の stdout を `knowledge-review-disclose` がそのまま読めるようになった

未使用の面 `knowledge-qualify` / `knowledge-review-*` を使い、**適用条件の確認から開示までのCLI経路**を検証した。[#6392](https://github.com/hat47x/tei-platform/issues/6392) を**同ラウンドで起票して実装解消**した。生出力は[第112ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND112_HANDOFF_ENVELOPE_INPUT_2026-12-01/README.md)にある。

### 再現

```text
$ tei knowledge-review-handoff ... > handoff.json
# ok:true, mode:handoff, result:{...}

$ tei knowledge-review-disclose ... -review-handoff handoff.json
INVALID_ARGUMENT: json: unknown field "schemaVersion"
```

**producer は envelope を出し、consumer は inner `BuilderReviewHandoff` だけを strict decode していた。** 既存テストは inner JSON を直接 marshal するため、実CLIの組合せを捕捉できていなかった。

### 修正

`decodeBuilderReviewHandoffFile` を足し、**bare handoff（後方互換）と成功 envelope の両方**を受理する。envelope は `schemaVersion == tei.cli.knowledge-review-handoff/v0`・`ok == true`・`mode == handoff`・`error` 無し・`result` 有りを検証してから展開する。

**envelope のメタデータは authority にならない。** inner handoff は従来どおり subject・fingerprint・status を検証する。strict decoder は bytes ベースの共通関数に切り出し、**未知欄・trailing JSON の拒否を弱めていない。**

### 実測

| ケース | 結果 |
| --- | --- |
| bare handoff | 従来どおり成功 |
| **handoff の raw stdout をそのまま disclose へ** | **成功** |
| wrong schema / failed envelope / wrong mode | `INVALID_ARGUMENT` |
| missing/null result / error present | `INVALID_ARGUMENT` |
| envelope の未知欄 / inner の未知欄 / trailing JSON | `INVALID_ARGUMENT` |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | envelope 分岐を無効化し常に bare として読む | **FAIL** `unknown field "schemaVersion"` |
| M2 | 成功 envelope の検査を無効化 | **FAIL** failed envelope / error present を受理 |

**M1 は最初 build failed にしたため、`enveloped || !enveloped` の動く変異に作り直している。**

### 委任

- **Step 3.7 Flash** に `knowledge-qualify` の形状・診断・最小fixtureを調査。
- **Step 5 Preview** に envelope 受理案の独立レビューを依頼し、**「producer の envelope を受理する方向が正しい」「metadata は authority ではない」「raw stdout を渡す回帰テストが必要」** を反映。

### 位置付け

**「コマンド単体ではなく、コマンドの出力を次のコマンドへ渡す経路」を測った回**である。既存テストは inner 型を直接 marshal していたため、**producer の実際の stdout を consumer が読めない**という欠陥を見落としていた。**CLIの組合せ試験を raw stdout で行う**ことがこの種の欠陥を防ぐ。

## 114. 第113ラウンド（2026-12-01）: plugin-lock の失敗・別schema・別mode・trailing envelope を lock として受理する問題を直した

未使用の面 `plugin-lock` / `plugin-inventory` / `plugin-runtime-plan` を使い、**lock を生成して次のコマンドへ渡す経路**を検証した。[#6413](https://github.com/hat47x/tei-platform/issues/6413) を**同ラウンドで起票して実装解消**した。生出力は[第113ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND113_PLUGIN_LOCK_ENVELOPE_VALIDATION_2026-12-01/README.md)にある。

### 再現

正しい `plugin-lock -environment development` の stdout を元に、次の3件を作って `plugin-inventory -plugin-lock` へ渡した。

| 入力 | 修正前の結果 |
| --- | --- |
| `ok:false` + `error` を付けた envelope | **ok:true**、`resolver.resolved:true` |
| `schemaVersion` を `tei.cli.other/v0`、`mode` を `wrong` に変更 | **ok:true**、`resolver.resolved:true` |
| 成功 envelope の後ろに `{}` を追加 | **ok:true**、`resolver.resolved:true` |

**原因は `decodePluginLockFile` が top-level に `result` があるだけで inner lock を展開し、`schemaVersion`・`ok`・`mode`・`error`・trailing document を検証していなかったこと。**

### 修正

bare lock の後方互換を保ちながら、envelope を次で検証してから展開する:

- `schemaVersion == tei.cli.plugin-lock/v0`
- `ok == true`
- `mode` は空または `environment`（producer の2形）
- `error` が無い
- `result` が存在し、non-null
- ファイルはちょうど1つのJSON文書

**unknown top-level field は v0 の追加互換のため許可する。** inner lock の形式検証は既存の `plugin` 側に任せる。envelope のメタデータは authority にならない。

### 実測（修正後）

| ケース | 結果 |
| --- | --- |
| 成功 envelope | **ok:true**、`lockFormatVersion:2` |
| bare lock / mode 無し envelope / additive field | 成功 |
| failed envelope | **INVALID_PLUGIN_LOCK** `must be successful` |
| wrong schema | **INVALID_PLUGIN_LOCK** `schemaVersion must be ...` |
| wrong mode / missing result / null result / error present | **INVALID_PLUGIN_LOCK** |
| trailing JSON | **INVALID_PLUGIN_LOCK** `after top-level value` |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 成功 envelope の検査を無効化 | **FAIL** failed / error present を受理 |
| M2 | top-level と envelope の decode を1値読み取りへ変更 | **FAIL** trailing document を受理 |

**M2 の最初の変異は top-level だけを緩め、後段の `json.Unmarshal(raw, &envelope)` が trailing を拒否したため PASS した。** 検査が二重に効いていたことを記録し、両段を緩めた動く変異で FAIL を確認した。

### 委任

- **Step 3.7 Flash** に plugin JSON composition を調査させ、shared decoder と3 consumer の分類、既存の raw stdout 試験の範囲を確認した。
- **Step 5 Preview** にも `-diagnose` / `-plugin` の調査を依頼したが、子プロセスの shell 解析拒否により完了しなかった。**事実には使わず、判定は私の実CLI測定による。**

### 位置付け

**「成功時の組合せ試験はあっても、失敗時の transport metadata を検証していない」問題を見た回**である。#6392 は consumer が producer の成功 envelope を読めない問題だったが、本件は consumer が**失敗 envelope まで成功として読む**問題だった。同じ形の往復でも、**成功と失敗の両方向を測る**必要がある。

## 115. 第114ラウンド（2026-12-01）: status.md が存在しない rea-evidence の candidate mode を案内していた

未使用の面 `rea-evidence` / `external-candidates` を使い、REA Evidence の受領から外部候補投影までのCLI経路を検証した。[#6427](https://github.com/hat47x/tei-platform/issues/6427) を**同ラウンドで起票して docs 修正**した。生出力は[第114ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND114_REA_CANDIDATE_DOCS_2026-12-01/README.md)にある。

### 見つけた文書欠陥

`docs/status.md:16` が `tei rea-evidence -observation-id … -relation-id …`（`mode=candidate`）を外部候補投影のCLI Adapterとして案内していた。

**実CLIではその引数は拒否され、実際の経路は `external-candidates`。**

```text
rea-evidence -analysis-output <graph.json> -observation-id ... -relation-id ...
  -> INVALID_ARGUMENT: rea-evidence does not accept positional arguments

external-candidates -evidence-path <graph.json> -tool-version 6.8.0 \
    -observation-id ... -relation-id ...
  -> ok:true
```

**同じ stale claim が `plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` の §2 と §5 D2 にもあった。** `plan/MASTER_PLAN.md` と `REA_ONE_FUNCTION...md` の該当箇所は**旧CIスクリプトの誤りを記録した歴史文書**なので、そのままにした。

### 修正

- `docs/status.md`: Adapter を `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …` に修正し、`rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たないと明記
- `plan/design/REA_T1A...md`: §2 と §5 D2 を実装帰納として修正。当初案と実装の違いを履歴として残した
- `cmd/tei/cli_contract_rea_scope_test.go`: `docs/status.md` に stale claim が無く、実際の Adapter 名があることを検査する回帰テストを追加

### 変異試験

stale claim を status.md に戻すと `TestStatusNamesTheActualREACandidateAdapter` が FAIL。復元後は PASS。

### 追加発見（後に誤りと判明）: trailing JSON の受入差（#6429）

REA Graph fixture の後ろに ` {}` を追加したところ、`rea-evidence` は `mismatch`、`external-candidates` は `ok:true` に見えたため [#6429](https://github.com/hat47x/tei-platform/issues/6429) を起票した。

**しかし再測定で、これは測定スクリプトの誤りだった。** `external-candidates` 用のファイルを作る処理が、trailing を付けたファイルを clean fixture で上書きしていた。正しく Graph fixture に ` {}` を付けて再実行した結果:

```text
external-candidates -> ok:false, EXTERNAL_CANDIDATE_UNUSABLE,
invalid character '{' after top-level value
```

`rea-evidence` と同じく trailing document を拒否する。**#6429 は修正コメントを付けて close した。** 同じ bytes の受入差は存在しなかった。

### 同時に足した回帰試験

「REA 入力の trailing document は両経路とも拒否する」を pin する試験を `internal/externalanalysis/receive_trailing_document_test.go` に追加した。**clean と trailing の両方を読み、digest と byte 数が違うことを確認してから成否を比較する**ため、#6429 を生んだ「consumer 用ファイルを上書きして clean を読む」測定ミスは同じ形では通らない。

変異: `parseDocument` の入力を先頭1文書だけに縮めると FAIL（`a second JSON document was read as a whole receipt`）。

### 委任

- **Step 3.7 Flash** に REA producer/consumer の形状・strict validation・raw stdout 組合せを調査させた。**#6392/#6413 と同種の envelope 誤消費は無い**という結論と、`rea-evidence` stdout を `external-candidates` へ渡すと拒否されることを確認。
- **Step 5 Preview** に `rea-evidence` の request/response validation と diagnostics を調査させた。**反復可能でない単値フラグ（例: `-analysis-output` の重複）が受理される**ことと、unknown provider version が受入版を列挙しないことを指摘。**trailing JSON に関する同エージェントの「rea-evidence は無視する」という記述は実測と食い違い、後段の json.Unmarshal が拒否したため、その記述は採用しなかった。**

### 位置付け

**「公開文書が実在しないCLI入口を案内する」問題を見た回**である。実CLIで最初の一回が失敗するため、ドッグフーディングの妨げになる。文書を直すだけでなく、**stale claim を戻すと失敗する回帰テスト**を足した。

## 116. 第115ラウンド（2026-12-01）: T1-A D2 に残った stale candidate mode を直し、#6427 を完全解消した

PR #6430 の follow-up。生出力は[第115ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND115_REA_T1A_D2_CORRECTION_2026-12-01/README.md)にある。

### なぜ follow-up が必要だったか

PR #6430 は `docs/status.md` と T1-A §2 を直したが、**§5 D2 の見出しと本文の stale claim は置換されずに残っていた**。統合後に `git grep 'rea-evidence -observation-id\|mode=candidate'` を実行し、T1-A D2 に2件残っていることを確認した。

**「対象ファイルを1箇所直した」では不十分で、同じ主張の全出現を検索する必要があった。**

### 修正

`plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` §5 D2 を、実装帰納として次の内容に修正:

- 当初案は `rea-evidence` のCandidate投影mode
- 実装は `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …`
- `rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たない

歴史文書の当初案自体は消さず、**実装との差を明記**した。

### 回帰試験と変異

`cmd/tei/cli_contract_rea_scope_test.go` に `TestREAT1AD2NamesTheActualCandidateAdapter` を追加した。T1-A D2 を stale claim に戻すと FAIL、復元後は PASS。

### 位置付け

**「直したつもりの文書に、別節の同じ主張が残っていた」ことを検索で見つけた回**である。status.md 用の回帰試験だけでは T1-A D2 を守れないため、**文書ごとのガードを追加した**。

## 117. 第116ラウンド（2026-12-02）: 矛盾する内容で宣言された cross-reference が、警告も診断もなく黙って無視される問題を直した

未使用の面 `three-element cross-reference` / `three-element validate` を使い、#6472 の未完の完了条件「宣言と導出が食い違ったときの見せ方」を実測した。[#6548](https://github.com/hat47x/tei-platform/issues/6548) を**同ラウンドで起票して実装解消**した。生出力は[第116ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND116_DECLARED_CROSSREF_CONFLICT_2026-12-02/README.md)にある。

### 実測（修正前）

`order-system` の `order -> customer` は DataRelation `order-customer`（`directed: true`）として存在します。この辺を**自称も矛盾もする内容で宣言**したモデル:

```json
{"id":"xref-role-conflict","kind":"data-to-data",
 "fromKind":"data","fromId":"order","toKind":"data","toId":"customer",
 "role":"invented-role","directed":false}
```

```text
validate      -> ok:true, warnings=0, errors=0, diagnostics=[]
cross-reference -> dataData は derived の値を出す
                   {sourceId:order,targetId:customer,kind:many-to-one,directed:true}
grep 'invented-role' -> 0 件
```

**宣言は完全に黙って無視されます。**

### 原因

`model.go` の `DECLARED_CROSS_REF_NOT_PROJECTED` は endpoint のみのキーで derived edge を引いていた。**`CrossReference.Directed`・`CrossReference.Role` は一度も比較されない。**

### 修正

`derivedCrossReferenceEdges` を endpoint + 比較可能な属性の map に拡張し、`DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED`（warning）を追加した。message は宣言値と derived 値を並記し、`subjectIds` に宣言IDと両端点を載せる。**投影は変えない**（derived が正本）。

### 実装中に2回、自分の修正が偽陽性を出すことが実測で判明した

| # | 誤った比較 | 結果 |
| --- | --- | --- |
| 1 | `directed` を含めて比較 | `tei-self-model` の7宣言が一斉に警告。`function-to-data` / `business-to-function` の投影に `directed` 欄が無いため |
| 2 | `directed` を kind-aware にした上で比較 | `omitempty` のため「書いていない」と `false` が区別できず、**何も書いていない宣言が「directed=false と宣言」と誤って報告される** |

**`CrossReference.Directed` は `json:"directed,omitempty"` なので、値が無いことと `false` を model は区別できない。** これを比較すると作者が言っていない矛盾を報告する。

最終的な比較は次の2条件を両方満たすときだけ:

- derived 側の投影がその欄を持つ kind（`data-to-data`）である
- **author が role を実際に書いている**（空なら未宣言）

`role` は string で空文字が「未宣言」を一意に表すため、この比較は曖昧さを残しません。

### 変異試験（3件、すべて FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 衝突報告を丸ごと無効化（出荷時の defect） | **FAIL** 宣言が名指されない |
| M2 | role 未宣言のときも報告 | **FAIL** 合意する宣言を警告 |
| M3 | 全 kind を comparable に | **FAIL** `function-to-data` を誤警告 |

### 回帰確認

`./internal/threeelement` ok（closed-set・reachability 両方を更新）。出荷 Fixture 2件は警告0・診断0（変更前と同じ）。

**closed-set の guard を3つ**（`diagnostic_coverage_test.go` の map・declared 配列・`diagnostics_reachability_test.go` の cases）更新した。新しい diagnostic code を 1 つ足すと 39→40 になる。

### 位置付け

**「自分が実装した診断が、作者が書いていない矛盾を報告する」を2回実測で見つけた回**である。#6548 を直す途中で、同じ class の偽陽性を自分で作り、その都度比較を狭くした。**診断は「実測した defect」ではなく「作者が実際に述べたこと」に対してだけ出る**べきで、それを自分に課した。

## 118. 第117ラウンド（2026-12-02）: rea-intake の -output が、自分が読んだ -evidence を無警告で上書きしていた

未使用の面 `three-element rea-intake` / `rea-candidates` / `rea-compare` を使い、REA Evidence の受領から比較までのCLI経路を検証した。生出力は[第117ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND117_REA_INTAKE_OUTPUT_OVERWRITE_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

合成の REA Evidence（解釈 graph と semantic graph の両方を持つ）を作り、3コマンドを順に通した。

| 操作 | 結果 |
| --- | --- |
| `rea-intake` | ok。証拠・候補・qualification・carrier gap を運ぶ |
| `rea-candidates` | ok。candidate 3件。`qualification: partial`（limitation 宣言があるので正しい） |
| `rea-candidates -relation-id r_1` | ok。`relationQuestion` が direction・observedKind・basis を返す |
| `rea-compare`（同一） | ok。`unchanged=3` |
| `rea-compare`（relation を writes→reads に変更） | ok。**`observed-facts-changed=1`・`unchanged=2`** |
| `rea-candidates` の `-output` 上書き | `ok:false` で拒否 |

### 見つけた欠陥

`rea-intake -output` だけが **`os.WriteFile`** を使っていた。`-output` に `-evidence` と同じパスを渡すと:

```text
ok:true            ← 成功と答える
evidence digest: 07b9d66f... -> d3c87ba2...   ← 入力が消えている
```

**`rea-candidates` は同じ操作を拒否する。** 入力の bytes は receipt・digest が指す原本で、再生成できない。消すと来歴が壊れる。

### 修正

`writeReaIntakeReviewPacket` を追加した:

1. `-output` が `-evidence` / `-model` / `-mapping` / `-before` のいずれかと同じパスなら拒否（**パスを clean + abs して比較**するので `./ev.json` と `ev.json` も同一と判別する）
2. すでに存在するファイルには書かない（`O_EXCL`）
3. 新しいパスには従来どおり書く

### 実測（修正後）

| ケース | 結果 |
| --- | --- |
| `-output` = `-evidence` | `OUTPUT_WRITE_FAILED`「is the evidence this command read」・**digest 不変** |
| 同じファイルを別表記 | 拒否・digest 不変 |
| 無関係な既存ファイル | `OUTPUT_WRITE_FAILED`「already exists」・**内容保持** |
| 新しいパス | ok・packet 書込 |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1a | 入力パス検査を削除 | 最初は **PASS**（テストが件数とパス名しか見ていなかった）。**試験を強化**してから **FAIL** |
| M2 | 無条件上書きに戻す | **FAIL** |
| M1（不成立） | 同上を別構文で書いた | build failed。**壊れた変異は証拠にならない**ため作り直した |

**M1a が最初 PASS したことは、自分の試験が「なぜ拒否したか」を見ていなかったことを示す。** 拒否の*理由*まで見るようにしてから FAIL した。

### 位置付け

**「入力を壊す writer」を見つけた回**である。3コマンドのうち2つは入力を守り、1つだけが守っていなかった。**同じ種のフラグ（`-output`）が3コマンドで違う意味**になっていることも、この欠陥を見つけたきっかけである。

## 119. 第118ラウンド（2026-12-02）: model locate / model search の制限・診断・網羅性の主張を実CLIで検証した

未使用の面 `model locate` / `model search` を使い、**help と doc が主張している制限・網羅性の性質**を実CLIで検証した。**欠陥は見つからなかった。** 生出力は[第118ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND118_MODEL_LOCATE_SEARCH_LIMITS_2026-12-02/README.md)にある。

### 主張はすべて成立した

**model locate**

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| `-limit` は各 list の最大件数 | limit=1 → entries=1 | **成立** |
| `-limit` 範囲外は拒否 | `-limit 0` → `INVALID_ARGUMENT` | **成立** |
| 打ち切りは `omitted` で判別できる | limit=1 → total=9 omitted=8 | **成立** |
| `-expected-fingerprint` | 一致でok・不一致で `STALE_SNAPSHOT` | **成立** |

**model search**

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| `total`・`subjectCount` は limit に影響されない | limit=1/2/default すべて total=53, subjects=24 | **成立** |
| `-offset` は最後を超えると clamp | offset=99999 → offset=53 hits=0 | **成立** |
| `truncated` は paging 打ち切りではない | limit=1 で omitted=52 のとき truncated=false | **成立（doc 明記どおり）** |
| 検索できない7 kind は0件で返す | すべて total=0 hits=0 | **成立** |
| 未知 kind は受入集合を列挙して拒否 | `frobnicate` → 全 kind を列挙 | **成立** |

### 測定ミス（自己記録）

**最初 `-limit 1` が「効いていない」と誤って記録した。** `children` / `siblings` は `total`・`omitted`・`entries`・`kindCounts` を持つ**オブジェクト**だが、件数を数えるのに `len(r['children'])`（= JSON キー数 4）を使っていた。

正しく `entries` を数えると limit=1 で entries=1・omitted=8 となり、**limit は正しく効いていた**。

**これは本セッションで3回目の同classの測定ミスである。**（#6429 の clean fixture 上書き、rea-intake のキー数、今回の entries 数。）**共通の教訓: 「件数」を測るときは、その欄がスカラーかオブジェクトかを確認してから数える。**

### 位置付け

**「欠陥が見つからなかった」ラウンドも記録する。** 価値は「見つけたこと」ではなく「主張を実測で確認したこと」にある。ただし測定ミスを1件自己記録したため、**次回から件数を測る前に欄の形を確認する**。

## 120. 第119ラウンド（2026-12-02）: tei scenario とその5 action すべてで -h / --help が動かなかった

未使用の面 `scenario` を使い、**コマンド一覧の `tei commands` に載らない面**の発見性を検証した。[#6564](https://github.com/hat47x/tei-platform/issues/6564) を**同ラウンドで起票して実装解消**した。生出力は[第119ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND119_SCENARIO_HELP_2026-12-02/README.md)にある。

### 実測（修正前）

```text
tei scenario -h          -> stderr: unsupported scenario action "-h"     exit=1
tei scenario verify -h   -> stderr: flag: help requested                 exit=1
tei scenario generate/translate/run/check -h -> すべて同じ                exit=1
```

**比較: `tei model locate -h` → stdout に usage、exit 0。**

### 原因

`main.go` が `scenario` を shared FlagSet の help 処理より前に dispatch する。`runScenarioCommand` は `args[0]` を action として switch し、`-h` は default に落ちる。action 側は `flag.NewFlagSet(..., ContinueOnError)` + `SetOutput(io.Discard)` を使い、`flags.Parse` の `flag.ErrHelp` をそのまま error として返す。**help の出力は discard され、メッセージだけが stderr に出る。**

### 影響

`scenario` は **5 action・13フラグ**を持つ:

| action | 読むフラグ |
| --- | --- |
| verify | `-scenario -workspace` |
| generate | `-scenario -workspace` |
| translate | `-scenario-md -scenario-id -workspace` |
| run | `-scenario -workspace -step` + 5つの sha256 pins |
| check | `-scenario -workspace -plan` |

**どのフラグがどの action で有効かは、コードを読まなければ分からない。**

### 修正

1. `scenario -h` / `--help` / `-help` → 5 action・action ごとのフラグ表・全フラグを stdout に出して exit 0
2. `scenario <action> -h` → その action の usage と `reads:` を stdout に出して exit 0
3. 引数なし・未知 action は従来どおり error（exit 1）のまま。**未知 action のメッセージに action 一覧を足した**

### 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | command レベルの help 拦截を外す | **FAIL** |
| M2 | `flag.ErrHelp` 分岐を無効化 | 最初 build failed → **`false && errors.Is(...)` に作り直して FAIL** |

### 位置付け

**「他のコマンドは help を出すのに、1つだけ出さない」非対称を見つけた回**である。`tei commands` は `selected-read-only-commands` という厳選集合なので `scenario` が載らないことは設計どおりだが、**載らないコマンドほど help が要る**。help が無いと action とフラグの対応は失敗メッセージから逆算するしかなかった。

## 121. 第120ラウンド（2026-12-02）: business-procedure が出荷 fixture を誤ったコードで拒否していた

未使用の面 `business-procedure` を使い、出荷されている procedure fixture を全部読み、主張どおりに拒否するかを検証した。生出力は[第120ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND120_PROCEDURE_SCHEMA_REFUSAL_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| 手作業Stepは actor と instruction を保つ | manualSteps 3件 | **成立** |
| 承認と差戻しは別分岐 | branches 2件 | **成立** |
| 契機は自動実行ではない | trigger.invocation false | **成立** |
| 未解決の参照は推測しない | BUSINESS_REFERENCE_UNRESOLVED、該当 step の function は **null**（類似で埋めない） | **成立** |

### 見つけた欠陥

`reference/business-system-design/` の fixture 4件のうち **2件が `PROCEDURE_LOAD_FAILED` で拒否**された。`json: unknown field "identityStatus"`。

**しかし README (`reference/business-system-design/README.md:172`) と CLI JSON 契約 (`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:41`) はどちらも `PROCEDURE_SCHEMA_UNSUPPORTED` を約束していた。**

### 原因

スキーマ検査は**厳密 decode の後**にあった。未知 schema の文書は「この schema にフィールドが無いメンバー」で先に落ちるため、`PROCEDURE_SCHEMA_UNSUPPORTED` に到達しなかった。

**なぜ既存試験は通ったか**: `cli_business_procedure_test.go:217` の "schema" ケースは**未知フィールドを持たない**ため、厳密 decode が成功しスキーマ検査に到達していた。**出荷 fixture は unknown member を持つので、この形では再現しなかった。**

### 修正

1. `internal/businessprocedure` に `ErrUnsupportedFixtureSchema` を追加
2. `readBusinessProcedureFixture` は**厳密 decode の前に**スキーマだけを容認的に読む。ただし**ファイルがちょうど1つのJSON文書のときだけ**
3. caller は sentinel を `PROCEDURE_SCHEMA_UNSUPPORTED` にマップ

### 途中で自分の修正が1件の回帰を作った

最初の実装では shortcut を**全ファイル**に適用したため、**2つ目のJSON文書を持つファイルが `PROCEDURE_SCHEMA_UNSUPPORTED` に変わった**（従来は `PROCEDURE_LOAD_FAILED`）。

5つの拒否経路を全部実測する検証を書いていたから見つかった。**shortcut を「ちょうど1文書」に限定**して両方の拒否が生きるようにした。

### 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | shortcut を無効化 | 最初 build failed → **`false &&` 条件にして FAIL** |
| M2 | caller の sentinel マップを削除 | **FAIL** |

### 位置付け

**「約束したエラーコードが出ていない」問題を見つけた回**である。実装にはコードも試験もあったが、**順序が違っていた**ため、出荷 fixture では現れなかった。**試験のフィクスチャが実物より薄い**（unknown member を持たない）ことが、この種の見落しを生む。

## 122. 第121ラウンド（2026-12-02）: workspace-files の「読む/読まない」と manifest digest の主張を実CLIで検証した

未使用の面 `workspace-files` を使い、**管理対象ファイルの一覧**と `readByLoader`・manifest digest の正確さを検証した。**欠陥は見つからなかった。** 生出力は[第121ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND121_WORKSPACE_FILES_MANAGEMENT_2026-12-02/README.md)にある。

### readByLoader は実体に基づく

`reference/workspace` の60ファイル: **true 59件・false 1件**。false は `databases/sales-core/README.md` のみ。

**決定的な検査: `readByLoader` は拡張子ではなく実体を見る。**

| ファイル | extension | readByLoader | 正しいか |
| --- | --- | --- | --- |
| `semantic/sales/predicates.tei.md` | `.md` | **true** | 正しい（言語が読む定義 source） |
| `databases/sales-core/README.md` | `.md` | **false** | 正しい（散文で定義 source でない） |

拡張子 `.md` を機械的に「読まない」とする実装なら `predicates.tei.md` も false になっていた。

### 追加した未読ファイルは黙って落ちない

source root に読み込まれないファイルを4件追加したところ、**4件すべてが `readByLoader: false` で一覧に載り**、extension も正しく出た。「管理対象なのにどの言語も読まない」ファイルが一覧から消えることはない。

### readByLoader:true は「正しい」という意味ではない

故意に不正な `semantic/broken.tei` を置いたところ、`workspace-files` は `readByLoader: true` を返し、`validate` は `DUPLICATE_SEMANTIC_ELEMENT`・`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` を artifact path と byte range 付きで報告した。**この2つは矛盾していない。** `readByLoader` は「読まれる」であり「正しい」ではない。

### manifest digest は manifest だけを見る

baseline では報告値と実際の sha が一致し、**source を1件追加しても動かなかった。** digest が見ているのは `tei.workspace.yaml` だけで、source 集合ではない。

### 途中で自分の検証が1件誤りを生んだ

「manifest 自体を編集したら digest が追従するか」を試したところ `WORKSPACE_LOAD_FAILED` になった。**原因は私が language の宣言まで落としたから**（`predicates.tei.md` は `tei.authoring/v1` を要する）。manifest 編集の追従自体は未検証のままとして記録する。

### 位置付け

**「一覧が実体を正しく報じているか」を確認した回**である。この種の別ファイルは `.md` 1種なので、機械的な拡張子判定でも今回の fixture では見分けが付く — それでも実装は内容で判別していた。

## 123. 第122ラウンド（2026-12-02）: knowledge-data-design-candidate-review の閉じた集合・必須フラグ・照合値ピンを実CLIで検証した

`tei commands` の `selected-read-only-commands` に載る面のうち、**私がまだ使っていなかった最後の1つ** `knowledge-data-design-candidate-review` を検証した。**欠陥は見つからなかった。** 生出力は[第122ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND122_DDCANDIDATE_REVIEW_PINS_2026-12-02/README.md)にある。

### 成立した主張

| 主張 | 実測 |
| --- | --- |
| 候補 kind の閉じた集合 | `frobnicate` → `INVALID_ARGUMENT`、`business-identity, functional-dependency` を列挙 |
| 必須フラグの対 | `-data-design-candidate-fingerprint` だけ → 両方を名指し |
| 照合値ピン3つ | 不一致時 expected と current の両方を報告 |
| kind と指紋の不一致 | kind と指紋の両方を名指し |
| 状態の整合 | `promotionStatus: blocked` が `promotionBlockingReasons` 2件・`businessEvidenceStatus: unresolved` と対応 |

`dataDesignEvidenceCoverageStatus: complete` と `businessEvidenceStatus: unresolved` は矛盾しない — 前者は Data Design 文脈の証拠範囲、後者は業務証拠の解決であり、別の問いである。

### 途中で自分の検証が1件誤りを生んだ

`-expected-data-design-fingerprint` に「一致するはずの値」として `knowledge-context` の出力から**先頭50文字だけ**を切り出した値を渡したところ不一致になった。**原因は私が値を途中で切ったこと**であり、ピンの不具合ではない。

### 位置付け

**「`tei commands` に載る面を全て検証し終えた」回**である。`-subject-kind` に未知の値を渡すと受入値は列挙されないが、これは Workspace 由来の kind で閉じた集合ではないため、列挙できないのが正しい。

## 124. 第123ラウンド（2026-12-02）: rea-compare が候補集合の schema と effect を1文で拒否し、読んだ値も期待値も言わなかった

未使用の面 `three-element rea-candidates` / `rea-compare` を使い、**候補集合を作って比較するCLI経路**を検証した。[#6577](https://github.com/hat47x/tei-platform/issues/6577) を**同ラウンドで起票して実装解消**した。生出力は[第123ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND123_REA_COMPARE_REFUSAL_VALUES_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

候補集合を作って `rea-compare` の `-before`/`-after` へ渡す round trip が成立し、**内容の完全性（指紋）・入力の単一性・読めることが全て守られていた**（改竄は `fingerprint does not match its content`、2つ目の文書は `invalid character '{' after top-level value`、存在しないファイルはパスを名指し）。

### 見つけた欠陥

候補集合の `schemaVersion` を v9 にしたものと、`effect` を `read-write` にしたものの**両方**が、同じ1文 `unsupported candidate set schema or effect` で拒否された。**どちらが悪いかも、読んだ値も、期待する値も判らない。**

同じ repository の他の面は両方を言う（`three-element validate` の `GRAPH_SCHEMA_UNSUPPORTED`、`business-procedure` の `PROCEDURE_SCHEMA_UNSUPPORTED`、候補 review の照合値ピン）。**`rea-compare` だけがこの規則から外れていた。**

**なぜ既存試験は通ったか**: `TestThreeElementREACompareRejectsUnqualifiedInputs` は**終了コードとエラーコードしか見ておらず、メッセージの内容は見ていなかった**。

### 修正

1文を2つに分け、それぞれ読んだ値と期待する値を名指しするようにした。schema リテラルは `reaCandidateSetSchemaVersion` として命名した。

### 実測（修正後）

  schemaVersion v9  -> candidate set schemaVersion "tei.rea.candidate-set/v9" is not "tei.rea.candidate-set/v0"
  effect read-write -> candidate set effect "read-write" is not "read-only"
  candidates stdout -> schemaVersion "tei.cli.three-element.rea-candidates/v0" is not "tei.rea.candidate-set/v0"

**最後の1件は副産物である。** envelope を渡した利用者に「あなたが渡したのは CLI の envelope で、期待するのは裸の集合」と**読んだ値で判るようになった。**

### 変異試験と併せて足した試験

1文に戻すと、追加した試験が**両方の不満**を挙げて FAIL。試験は schema と effect が別の文になること・1文に戻っていないこと・CLI stdout を渡したとき読んだ schema を名前で判別できることを検査する。

### 委任

- **Step 3.7 Flash**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Step 5 Preview**（Step Code）: 同じ理由で未実行。
- **Codex CLI**（gpt-6.1-terra、要求ロールを保ったままワーカー差し替え）: `rea-candidates → rea-compare` 経路の調査を実施し、**診断が両値を言わないこと**を指摘した。**ただし Codex は「CLI stdout をそのまま比較入力へ渡せない」を課題として扱っていたのに対し、私の実測ではこれは拒否されて安全だった（#6392/#6413 と違い黙って読まれていない）。差分を検証し、欠陥は「拒否メッセージが値を言わない」であることを确定した。**

### 位置付け

**「同じ repository の他の面が守っている規則に、1面だけ従っていない」非対称を見つけた回**である。指紋・単一性・読めることは全て守られていたが、**「何を期待するか」の伝え方だけが外れていた。** そして、その欠陥は**メッセージを見ない試験**のため見過ごされていた。

## 125. 第124ラウンド（2026-12-02）: 未使用の6面（operation-contract・operation-form・consumer-impact・release-graph・solution-release-graph・migration-fingerprint）の必須フラグ・拒否・既知entityを実CLIで検証した

`tei commands` の `selected-read-only-commands` に**載らない**面のうち、私がまだ使っていなかった6つを検証した。**欠陥は見つからなかった。** 生出力は[第124ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND124_NON_CATALOGUE_SURFACES_2026-12-02/README.md)にある。

### 成立した主張

**必須フラグは名指しされる** — 6面すべてが欠けているフラグを名前で挙げた（`requires -operation`・`-database, -version and -deployment are required`・`-application and -version are required`・`-solution and -version are required`）。Workspace が無い場合も6面すべてが `exactly one of -workspace or -world is required` で2つの選択肢を并べた。

**canonical ID の拒否は受入パターンを名指し** — `invalid canonical id "sales-core" (each dot-separated segment must match [a-z][a-z0-9_]*)`。

**未知の entity は identity を名指し** — `unknown database release sales_core@1.0.0`・`unknown migration 1.0.0 for database sales_core`・`unknown migration 1.0.0 for database no_such_db`・`unknown migration 9.9.9 for database sales_core`。database が存在しない場合も version が存在しない場合も同じ形。

**release-graph は理由付きで断定を避ける** — `deployable: false` を出さず、`reasons` に `database state unavailable: master_data` / `sales_core` を并べる。

### 記録だけ残す観測

`release-graph` は bare JSON（`schemaVersion` を持たない）を出す。`world` も bare write であり、その理由は `isResultEnvelopeCommand` のコメントに #2354 として記録されている。`release-graph` にも同種の記録があるかは確認していない。ただし `release-graph` は `tei commands` に載らず `-h` も明示するため、**envelope 契約の外にあることを自分で宣言している**。この観測は欠陥として起票しない。

### 位置付け

**「catalogue に載らない面も、拒否の質は同じか」を確かめた回**である。載らない6面すべてが、**欠けているフラグ・許すパターン・未知の identity** を名前で挙げていた。**載らないことは発見性の問題であり、拒否の質の問題ではない**ことが確認された。

## 126. 第125ラウンド（2026-12-02）: knowledge-review-handoff → knowledge-review-disclose の5つの境界を実CLIで検証した

未使用の面 `knowledge-review-handoff` / `knowledge-review-disclose` を使い、**引き継ぎを開示へ渡す際の5つの境界**を検証した。**欠陥は見つからなかった。** 生出力は[第125ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND125_HANDOFF_DISCLOSE_EDGES_2026-12-02/README.md)にある。

### 成立した境界

| # | 操作 | 結果 |
| --- | --- | --- |
| 1 | 中身を改竄（`status` を `blocked-unresolved` へ） | `handoff="blocked-unresolved" qualification="applicable" expected="qualified-for-disclosure"` の3値を名指し |
| 2 | 指紋を改竄 | `fingerprint does not match content` |
| 3 | 対象を改竄（`sales.order_line` へ） | `handoff=semantic-data:sales.order_line qualification=semantic-data:sales.order` |
| 3b | その改竄を別subjectへ渡す | 同じ subject mismatch 診断 |
| 4 | モデルが変わった後の古いhandoff | ok:true（**docs の契約通り**: 引き継ぎの照合値は最新性を証明しない） |
| 5 | disclosure result の形 | `handoff`・`qualification` キーを含まない（docs の約束通り） |

### 境界4について補足

docs（`business-system-design-reading-guide.md:366`・`:378`）が「引き継ぎの照合値は開示内容の最新性を証明しない」「照合値が一致し状態が`qualified-for-disclosure`の場合に限り開示を返す」と明示しており、実装はこれに従っていた。**モデルが変われば handoff の中身（指紋）も変わるので、古いhandoffは別の指紋を持つ。** この観測は欠陥として起票しない。

### 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.1-terra / gpt-6.2-sol、要求ロールを保ったままワーカー差し替え）: 2タスク並列で依頼したが、usage limit に到達し未取得（`try again at 12:41 PM`）。**委任結果は事実として使っていない。**

### 位置付け

**「引き継ぎを開示へ渡す」という信頼境界の5つの穴を実測した回**である。5つすべてが塞がり、かつ **改竄・対象違いは「渡された値」と「期待する値」の両方を名指し**していた。docs と実装が矛盾していないことも確認した。

## 127. 第126ラウンド（2026-12-02）: 古い引き継ぎは捨てられる（第125ラウンドの私の誤りを正す）

第125ラウンドの「境界4: モデルが変わった後の古いhandoff → ok:true（docs の契約通り）」は**誤り**だった。生出力は[第126ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND126_STALE_HANDOFF_IS_ENFORCED_2026-12-02/README.md)にある。

### 誤りの原因（測定ミス）

第125ラウンドの検査は `s.replace('    attribute amount type std.number\n', '', 1)` を使ったが、**この文字列は存在しません。** `semantic/sales/order.tei` の該当行は `attribute total type std.money`。つまり **replace は no-op で、モデルは一度も変わらなかった。** 古くない引き継ぎに `ok:true` を返すのは正しい動作であり、私は「古い引き継ぎが通る」と誤読した。

```text
$ grep -F '    attribute amount type std.number' semantic/sales/order.tei
（不一致 — 存在しない）
```

### 正しい実測

正しくモデルを変えて測り直した:

```text
fresh handoff                ok=True status=qualified-for-disclosure
remove one attribute line
disclose with old handoff    ok=False
                             builder review disclosure rejects stale handoff:
                             supplied=sha256:ba17416b...
                             current=sha256:596ae787...
fresh handoff after change   ok=True
```

**「渡された指紋」と「現在の指紋」の両方が名指しされ、古い引き継ぎは拒否される。**

### 訂正した内容

第125ラウンドの README・plan・evidence index の「境界4」を、この実測結果に置き換えた。docs（`:366`）の「引き継ぎの照合値も開示内容の最新性を証明しない」は**開示結果の指紋の使い方**についてであり、*入力*の引き継ぎが古いかどうかの検査とは別である。私はこの2つを混同した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.1-terra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**自分の誤った測定を、後続ラウンドで自力で見つけて正した回**である。同じセッションで4回目の測定ミスであり、**共通の教訓は「変更が実際に起きたことを、変更後の証拠で確認する」**である。今回は `grep -F` で置換対象の存在を確認することで原因を特定した。

**第125ラウンドの「5つの境界すべて成立」という結論自体は、この訂正によってより強くなった。** 境界4も正しく塞がっていた。

## 128. 第127ラウンド（2026-12-02）: `recipes` の契約行不足・`stock-ledger` の例一覧不足・`implementationForm` の同名衝突を直した

第126ラウンドの docs PR（#6632）の CI が `repository-health` で失敗した。**docs のみの PR が Go の失敗で落ちる**ため、原因を追った。生出力は[第127ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND127_INDEX_AND_DUPLICATE_NAME_2026-12-02/README.md)にある。

### CI ログの失敗3件

```text
--- FAIL: TestContractDocumentCoversEveryAdvertisedCommand
    recipes is advertised but has no row in the CLI JSON contract table
--- FAIL: TestExamplesReadmeMentionsEveryExample
    stock-ledger: README.md に載っていない
FAIL  go test -count=1 -timeout 60m ./...
```

**どれも私の変更とは無関係な、main の既存不備だった。**

### 3件の不備と対応

**(1) `recipes` の契約行不足** — `cli_commands.go:64` と `cli_contract.go:101` が登録する enveloped コマンドだが、CLI JSON 契約の表に行が無かった。**#2824 の検査が「advertised な enveloped コマンドは全員表を持つ」ことを要求する。** 行を追加した。

**(2) `stock-ledger` の例一覧不足** — `examples/stock-ledger/` は README を持つ完全な例だが、`examples/README.md` の一覧表に載っていなかった。行を追加し、**「実際のデータベースでの合棒は未実施」を明記**した。

**(3) `implementationForm` の同名衝突（最も重い）** — 同名の `implementationForm` が2つ存在し、**`go vet ./...` と `go test ./...` 全体を壊していた**。個別テストの失敗ではなく、**コンパイルが通らないので全パッケージが赤い**状態。

| ファイル | 署名 | 測っているもの |
| --- | --- | --- |
| `type_form_matrix_test.go:80` | `(NamedImplementation) string` | **registry の decision function** を読む |
| `typed_form_inventory_test.go:37` | `(id string) (typ, form string)` | **実装名の綴り**（`every-` 接頭辞） |

後者のみ `implementationTypeForm` へ改名。**両者は「形」を測るが証拠が違うため、1つに統合せず別名を持つ**方が誠実である、という理由をコメントに残した。

### 実測（修正後）

`TestContractDocumentCoversEveryAdvertisedCommand` ok・`TestExamplesReadmeMentionsEveryExample` ok・`go vet ./...` PASS・`go build ./...` clean・`shippedcoverage` ok・**CI gate 6ステージ全 PASS**。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### NOT RUN

`reference/web-composition/go-host` の `TestE1NodePlanContracts` は引き続き FAIL。ただし**原因は ` /usr/bin/node: bad option: --test`**（この環境の node が `--test` を非対応）であり、**コードの問題ではなく環境の問題**。

### 位置付け

**「docs のみの PR が、main の既存不備で CI を赤くする」状況から、main を直した回**である。目的文の「ドッグフーディングを妨げるものは自身で対応～解消します」に最も直接当たる作業だった。

**特に `implementationForm` の同名衝突は、Go がコンパイル時にしか見せない種類の「黙って無視される宣言」**である。実行してみるまで壊れていると気づけない。**これが `go test ./...` 全体を無効化していた**ため、並行する全セッションの CI が赤くなっていた可能性がある。

## 129. 第128ラウンド（2026-12-02）: 入口のヘルプ（`tei -h` / `tei help`）が「unknown command」で返っていた

未使用の面 **入口自身**（コマンドではなく `tei` 単体）を検証した。[#6612](https://github.com/hat47x/tei-platform/issues/6612)（前段の Spec Issue）の**実装面の一部を解消**した。生出力は[第128ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND128_ENTRY_HELP_2026-12-02/README.md)にある。

### 実測（修正前）

```text
tei -h     -> stderr "unknown command "-h"" + usage    exit 2
tei help   -> stderr "unknown command "help""           exit 2
tei        -> stderr usage（約60コマンドを1行に並べる） exit 2
tei model locate -h -> stdout usage                        exit 0
```

**サブコマンドのヘルプは動くのに、入口のヘルプが「コマンドが存在しない」**という状態だった。#6185 の教訓（「`-h` を INVALID_ARGUMENT で返すと普通の探索が間違いに見える」）は**サブコマンドだけに適用され、入口には及んでいなかった**。

### 修正

`cmd/tei/main.go` の `main()` 先頭で入口ヘルプを攔ち、`cmd/tei/cli_commands.go` に `isEntryHelp` と `entryHelpText` を追加した。

```text
usage: tei <...全コマンド...> [options]

Run a command with `-h` to read its own flags, for example:
  tei validate -h

`tei commands` lists the read-only commands this CLI advertises,
with each one's required flags and output shape.

A command name this CLI does not dispatch is refused.
```

**`tei commands` が32件についてはもう答えているので、ここで同じ一覧を繰り返さず指すだけにした。** 2箇所に一覧を持つと漂む（#2333 の教訓）。

### 実測（修正後）

| 入力 | 結果 |
| --- | --- |
| `tei -h` / `-help` / `--help` / `help` | **exit 0**・stdout に usage と `tei commands` と例・stderr 空 |
| `tei`（引数なし） | 従来どおり stderr・exit 2 |
| `tei no-such-command` | 従来どおり `unknown command`・exit 2 |
| `tei model locate -h` | 従来どおり |
| `tei version` | 従来どおり動く |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 入口 dispatch を消す（出荷時の状態） | **FAIL** |
| M2 | `tei commands` の言及を消す | **FAIL** |

併せて `cmd/tei/cli_entry_help_test.go`（4ケース）を追加した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: 本ラウンドは依頼しなかった。

### 位置付け

**「最初に打つものが壊れている」を見つけた回**である。#6185 でサブコマンドの `-h` を直したが、**入口には及んでいなかった**。教訓は「ヘルプは全階層で動くべき」であり、私は1階層だけ直して満足していた。

**`tei commands` を繰り返さず指すだけにした**のは、一覧を2箇所に持ちたくなかったからである（#2333）。

## 130. 第129ラウンド（2026-12-02）: docs/first-change.md の公開手順を、そのままの形でCLIから試した

未使用の面 **「最初の一変更」の公開手順**を、ドキュメントのコマンドを**そのまま**打って検証した。**欠陥は見つからなかった。** 生出力は[第129ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND129_FIRST_CHANGE_WALKTHROUGH_2026-12-02/README.md)にある。

### 成立した主張

**手順0** `./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql` → exit 0・1428 bytes・stderr 空。

**手順2** `view` を `TEI_VIEW_PG_DSN` なしで打つと `VIEW_EXECUTION_FAILED: TEI_VIEW_PG_DSN must be set outside the Workspace`。**これは欠陥ではない** — ドキュメントの「用意するもの」（`:9`）が PostgreSQL と `psql` を必須と明記し、`:13` で `export TEI_VIEW_PG_DSN=...` を手順0の先頭に置いている。**DB要求が事前に宣言されており、黙って合成の行へ落ちない。**

**手順1** `unit-price.tei.md` を `semantic/sales/` へ複製。

**手順4** `./tei validate -workspace "$TEI_FIRST_WORKSPACE"` → exit 0・error 0件。追加した規則が載った作業領域が valid。

### 前ラウンドの入口ヘルプとの整合

前ラウンドの入口ヘルプは例として `tei validate -h` を挙げている。`validate` はこの手順の**手順4**で使うコマンドであり、**矛盾しない。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra）: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「ドキュメントの手順を、そのままの形でCLIから試した」回**である。手順0・1・4はそのまま動き、**DBを要する手順2はDB要求を事前に宣言していた。** 初回利用者が黙って合成の行へ落ちる口は無かった。

**一方で「`workspace-files` のファイル件数が0」という形の違い**は、出力形を読み解く必要があり、**前ラウンドで学んだ「JSONの形を数える前に確かめる」教訓がここでも効いた**。

## 131. 第130ラウンド（2026-12-02）: plugin-inventory が宣言済み・未選択・未解決を区別し、影響を狭めることを実CLIで検証した

未使用の面 `plugin-inventory` を使い、**プラグインの状態を「宣言済みなのに環境で選ばれていない」まで区別できるか**を検証した。**欠陥は見つからなかった。** 生出力は[第130ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND130_PLUGIN_INVENTORY_STATES_2026-12-02/README.md)にある。

### 成立した主張

**必須フラグは名指し** — `plugin-inventory requires -environment`。

**8行・4段階・scanState complete** — rows=8・levels=4・roles=8・notModelled=8・authorityLimits=5。3つの状態欄 `declared`/`envSelected`/`resolved` が**別々の欄**として立つ。

**3状態の区別** — 環境から1件外すと:

| 欄 | 外す前 | 外した後 |
| --- | --- | --- |
| `declared` | true | true（変わらない） |
| `envSelected` | true | false |
| `resolved` | true | false |
| `reasonCodes` | `[grant-unverified, runtime-unverified]` | `[env-not-selected, ...]` |
| `remediation` | `[supply-plugin-lock]` | `[select-for-environment, supply-plugin-lock]` |
| `impact` | `unknown` | **`no-data-access`** |

**影響の狭まり** — `impact` が `unknown` → `no-data-access` に**下がる**。未知の影響を「不明」のままにせず、**根拠に応じて評価を下げている**。

**totals がその区別を保つ** — 宣言済み8・選択済み7・解決済み7・合計8 が別個の数として返る。`declared` ≠ `selected` ≠ `resolved` という区別が数でも残る。

**声だけは名前のもの** — 各行に `notModelled: [install, enable, init-failure, invocation, effect]`。**「このCLIはインストールも有効化も起動失敗も呼び出しも効果も測定しない」**と自分から宣言。

**証拠のふたが独立** — `evidence` は `declaration`（ref+フィンガープリント）と `resolution`（ref+版）を別要素として持つ。宣言の指紋と解決の版が混ざらない。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「存在する」と「使う」の区別を、行の3つの状態欄・totals の3つの数・reasonCodes の `env-not-selected`・impact の狭まり、の4層で実測した回**である。特に `impact` が `unknown` から `no-data-access` に**下がる**のは、未知を未知のままにしないという方針が実装されている証拠だった。

## 132. 第131ラウンド（2026-12-02）: knowledge-review-plan は、見つからないsubjectでも計画を返し、その欠落を明示する

未使用の面 `knowledge-review-plan` を使い、**計画コマンドが何を拒否し、何を通すか**を検証した。**欠陥は見つからなかった。** 生出力は[第131ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND131_REVIEW_PLAN_FAIL_OPEN_2026-12-02/README.md)にある。

### 引数の拒否は名指し

| 入力 | exit | message |
| --- | --- | --- |
| 引数なし | 2 | `requires -workspace and does not accept -world` |
| `-workspace` のみ | 2 | `requires -subject-kind and -subject-id` |
| `-world` を渡す | 2 | `does not accept -world` |

### 存在しないsubjectにも ok:true を返す — ただし欠落を明示する

| 入力 | ok | reviewSequence | unresolved |
| --- | --- | --- | --- |
| `kind=frobnicate` / `id=sales.order` | **true** | 7段 | `["source-reference-unavailable"]` |
| `kind=semantic-data` / `id=no.such.subject` | **true** | 7段 | `["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]` |
| `kind=semantic-data` / `id=sales.order`（実在） | true | **11段** | **null** |

**これは欠陥ではなく熟慮された設計である。**

1. **計画は計画であり、変更ではない。** 存在しないsubjectでも計画は立てられる（対象が無いことを確かめるのも計画の一部）。
2. **`unresolved` が欠落を名指しする。** `semantic-element-not-found-in-derived-index` は「派生索引にその要素が無い」と明言する。**黙って空の計画を返していない。**
3. **`reviewSequence` が 11段 → 7段に短くなる。** 実在しないので確認できる段が減ったことが**長さで判る**。

### 12の停止規則と11段の確認手順

実在するsubjectの計画は12の `stopRules` を運ぶ。特に `do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` が、**上の「存在しないsubject」の扱いを正当化している**。「無い」を「否定の証拠」にしない、と自分で規則に書いている。

11段の確認手順は各段が「何を見るか」を名指しし、段10は `form-minimum-semantic-delta-proposal-without-inventing-missing-meaning` と、**段名自体に「欠けた意味を発明しない」を含む。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「存在しない対象に ok:true を返すのは欠陥か」を実測した回**である。最初は欠陥と疑った。**実際は、`unresolved` で欠落を名指しし、段数を減らし、`do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` という停止規則で裏付けられた、意図的な設計だった。**

**教訓は「ok:true は成功とは限らない。何を返しているかを読む」**である。`ok` だけを見て判定していたら、私は誤って起票していた。

## 133. 第132ラウンド（2026-12-02）: review-plan の照合値と unresolved が、モデルの validate 失敗を映さない

前ラウンドの NOT RUN だった `-expected-review-plan-fingerprint` の照合を検証した。**照合値ピンは両方向に動く**ことを確認したが、その先に欠陥が出た。**起票**: [#6713](https://github.com/hat47x/tei-platform/issues/6713)。生出力は[第132ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND132_REVIEW_PLAN_VALIDATION_BLIND_2026-12-02/README.md)にある。

### 成立していたこと

| ケース | 結果 |
| --- | --- |
| 一致するピン | exit 0・計画を返す |
| `sha256:00`（不一致） | exit 1・`fingerprint mismatch: expected=sha256:00 current=sha256:36d7178b...` |

**expected と current の両方を名指しする。** 形式としては正しい。

### 見つけた欠陥

`semantic/sales/order.tei` から attribute を1行削ると **`tei validate` は5件の error を出す**が、review-plan は:

```text
before (healthy):  fp=sha256:36d7178b... unresolved=null
after  (5 errors): fp=sha256:36d7178b... unresolved=null
                   recommendedSections=[source, definition, data-design, dependencies]
```

**同じ照合値・`unresolved` は null・同じ区画。** 一方 `data Order` 宣言ごと消すと `unresolved=["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]` で検出される。

**「subject が無い」は検出される。「subject はあるが中身が壊れている」は検出されない。** ここが欠陥の境界である。

### 原因

`internal/knowledgecontext/builder_review.go:33` の `BuildBuilderReviewPlan` は `Context` から `availableDisclosureSections(ctx)`・`ctx.DataDesign` の候補・`ctx.Unresolved`・`ctx.Subject` だけを読む。**`Context` に validation 結果が入っておらず、`knowledge-context` の出力にも validation 欄が無い。** したがって plan は「モデルが validate を通るか」を原理的に知り得ない。

`stopRules` は `refresh-review-plan-before-reusing-cached-routing` を持つが、更新しても validate の失敗は載らないので直らない。

### 影響

1. **照合値ピンが freshness の証明にならない。**
2. **`unresolved: null` を「未解決が無い」と読むと誤る。** 実際には5件の error がある。
3. **`stop-when-required-evidence-or-authority-is-unresolved` は発火しない。**

### 提案（issue に記載）

`knowledge-context` に validation 要約を載せ、`BuildBuilderReviewPlan` がそれを `unresolved` へ畳む。`unresolved` に `model-validation-has-errors` のような語を足せば既存の `stopRules` がそのまま効く。あるいは照合値に World / Source Index の fingerprint を含める。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**前ラウンドの NOT RUN を埋めたら、その先に欠陥が出た回**である。「照合値が両方向に動く」ことは確認できたが、**「照合値が何を証明するか」は別の問いだった。** 形式が正しいことと、内容が意図を満たすことは違う。

**前ラウンドで「ok:true は成功とは限らない」を学んだ直後に、「照合値が一致することは新鮮とは限らない」を学んだ。** 同じ形の誤りである。

## 134. 第133ラウンド（2026-12-02）: review-plan がモデルの validate 失敗を unresolved として名指しするようになった

[#6713](https://github.com/hat47x/tei-platform/issues/6713)（前ラウンドで起票）を**同セッション内で実装解消**した。生出力は[第133ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)にある。

### 修正

**(1) `Context` に validation の要約を載せる** — `Validation *ValidationSummary`（`errorCount` と `codes`）。`Build` が `validation.Validate(w)`（**CLIの `validate` と同じ関数**）を呼び、error があれば記録する。**warning は載せない**（subject を使えなくしないし、件数が無関係な理由で動く）。

**(2) 計画がそれを `unresolved` へ畳む**:

```go
if ctx.Validation != nil && ctx.Validation.ErrorCount > 0 {
    unresolved = append(unresolved, "model-validation-has-errors")
}
```

**既存の停止規則 `stop-when-required-evidence-or-authority-is-unresolved` がそのまま効く**ように、新しい語を既存の `unresolved` の仕組みへ入れた。**新しい停止規則を足していない。**

### 実測（修正後）

| 対象 | 結果 |
| --- | --- |
| 壊れたモデルの計画 | `unresolved=["model-validation-has-errors"]`・`fp=sha256:44c18600...` |
| **古いピン** | **exit=1**・`mismatch: expected=sha256:36d7178b... current=sha256:44c18600...`（**前ラウンドでは exit=0 で通っていた**） |
| `knowledge-context` | `validation={"errorCount": 5, "codes": [...5件...]}` |
| 健全なモデル | `validation` 欄なし・`unresolved: null`・`fp=sha256:36d7178b...`（**既存の証拠と比較できる**） |

### 既存の設計と衝突しないことの確認

既存試験 `TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` は「**知識の内容が変わっても照合値は動かない**」ことを固定しつつ、「**`unresolved` の語が変われば照合値が動く**」ことも固定している。**今回の修正は、まさにその認められた経路（`unresolved` の語）を使っている。** 知識の内容を照合値へ混ぜていない。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | validation を `unresolved` へ畳まない（**出荷時の状態**） | **FAIL** |
| M2 | `ErrorCount == 0` でも畳む | **FAIL** |

併せて `internal/knowledgecontext/builder_review_validation_test.go`（3ケース）を追加した。

### NOT RUN

- `knowledge-review-handoff` / `disclose` がこの新しい `unresolved` をどう扱うか（**未検証**。handoff は `qualified-for-disclosure` を要求するので、壊れたモデルでは handoff が作れなくなる可能性がある。**次ラウンドで確認する**）。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**前ラウンドで起票した欠陥を、同じセッション内で実装解消した回**である。**新しい停止規則を足さず、既存の `unresolved` の仕組みへ語を1つ足すだけで済ませた**のは、既存の設計が既に正しい形をしていたからである。

**「既存試験が何を固定しているかを読んでから直した」**のも要点だった。`TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` が「内容ではなく経路を映す」と明示していたため、**知識の内容を照合値へ混ぜずに済んだ。**

## 136. 第135ラウンド（2026-12-03）: 自分を赤くした2つのチェックは、どちらも main で赤い

PR [#6781](https://github.com/hat47x/tei-platform/pull/6781) が赤い。**自分の変更を疑う前に、main が同じように赤いかを測った。** 生出力は[第135ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND135_RED_CHECKS_ARE_MAIN_2026-12-03/README.md)にある。

### 赤いチェック1: `repository-health` — 私の変更に由来するが改善

```text
diagnostic_code_coverage_test.go:75: SAVE_PG_DELETE_ON_CREATE has no test that mentions it
... 13件
```

**clean main `1c08f220a` で 28件、PR head で 13件。** このチェックは**main でも赤く**、私の PR は 28 → 13 に減らしたが 0 にはできていない。**許可リストのラチェットが上限5を強制し main は既に5件のため、13件を追記して緑にすることは構造的にできない。**

### 赤いチェック2: `postgres-suites` — 私の変更とは無関係、main で赤い

```text
$ gh run list --workflow tei-postgres-unrun-suites-ci.yml --limit 12
    failure      fix/saveunit-diagnostic-codes
    failure      main
    failure      main
```

**main の run が2件とも `failure`。** 私のブランチの `failure` はその並びに含まれるだけである。

この workflow の「SKIPとFAILの検証」ステップは、**実 PostgreSQL を要する試験が DSN を与えたのに SKIP した**場合と **FAIL した**場合に落とす。**main で赤いということは、この門が main の時点で既に鳴っている**ということである。私の追加試験は**DB を一切使わない**ので、この門には触れない。

### 重複作業の発見

並行セッションが同じ問題に着手していた。

| PR | 減らした量 |
| --- | --- |
| [#6800](https://github.com/hat47x/tei-platform/pull/6800) | 28 → 26（2件） |
| **[#6781](https://github.com/hat47x/tei-platform/pull/6781)（本ラウンドの作業）** | **28 → 13（15件）** |

**両方とも許可リストは増やしていない。** 両 PR に相互参照のコメントを残した。

### #6713 の解消を確認して close

前ラウンドの PR [#6740](https://github.com/hat47x/tei-platform/pull/6740) が **merge `6c0b4a99c` で統合済み**。main で `builder_review.go` の fold・`context.go` の Context field・試験ファイル・証拠・計画 §134 のすべてを確認し、[#6713](https://github.com/hat47x/tei-platform/issues/6713) を close した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「自分の PR が赤いとき、まず main が赤いかを見る」を実行した回**である。**2つの赤のうち1つは私の変更に由来するが改善であり、もう1つは main 由来で私の変更とは無関係**だった。

**「赤い＝自分のせい」と決め込むと、main の不備を直す代わりに自分の変更を歪めることになる。** 逆に「赤い＝main のせい」と決め込むと、28 → 13 の改善を緑と偽ることになる。**両方を実測で切り分けた。**


## 137. 第136ラウンド（2026-12-03）: 「宣言されている」を確かめる試験は「到達できる」を保証しない（変異試験で証明）

3つのセッションが同じ `SAVE_PG_*` 未被覆問題（[#6758](https://github.com/hat47x/tei-platform/issues/6758)）に着手していた。[#6804](https://github.com/hat47x/tei-platform/pull/6804) が「試験を足して緑にする」と主張していたため、**その試験が実際に何を保証するかを変異試験で測った。** 生出力は[第136ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)にある。

### #6804 の試験

```go
source, err := os.ReadFile("postgres.go")
declared := string(source)
for _, code := range []string{"SAVE_PG_DECIMAL_WIDTH", ...28件...} {
    if !strings.Contains(declared, `"`+code+`"`) { t.Errorf(...) }
}
```

**`postgres.go` をテキストとして読み、リテラルが在るかを `strings.Contains` で見る。** 到達可能性は見ていない。

### 変異試験の結果

| 変異 | 内容 | #6804 の試験 |
| --- | --- | --- |
| **M1** | リテラルごと消す（`NO_DATA` の return を別コードへ） | **FAIL**（捉える） |
| **M2** | **リテラルは残し、分岐を死にする**（`if false && ...`） | **PASS**（**捉えない**） |

M2 の実測:

```text
literal still present: 1
$ go test ./internal/saveunit -run TestPostgresDiagnosticCodesAreDeclared -count=1
ok  	tei/internal/saveunit	0.007s
```

**放出できないコードを「宣言されている」と認める。**

### 何が問題か

`tools/repository-plan-check` の当該テストのコメント:

> A diagnostic code is a contract: a caller branches on it, and a reader treats it as something that can be returned. **A code that no test mentions cannot be shown to be reachable**, and the run-time value then means less than its name suggests (#4032).

**求められているのは「到達できる」ことであり、#6804 が確かめるのは「テキストに在る」ことである。** #6804 の PR 本文も「各コードが実際に到達可能かは検証していません」と自認している。**その自認は正直である。問題は、緑になったことで #6758 が閉じられ「到達可能性は未検証」という事実が消えることにある。**

### #6781 との比較

| PR | 手法 | M2 で落ちるか |
| --- | --- | --- |
| #6804 | テキスト検索 | **落ちない** |
| #6781 | 15コードは**実際に呼ぶ**、残り13件は実DBが要り**ラチェット上限5で許可リストに入れられない** | 15コードは落ちる |

**#6781 は 28 → 13 で緑にならない。** それは弱さではなく、**緑にならないことを明示する**という主張である。

### 両 PR に実測を残し、選択肢を3つ提示

- [#6804 へのコメント](https://github.com/hat47x/tei-platform/pull/6804#issuecomment-7360419423)
- [#6781 へのコメント](https://github.com/hat47x/tei-platform/pull/6781#issuecomment-7360420202)

**(a) #6804 を採りテストの意味を「宣言されている」へ弱める**、**(b) #6781 を採り main は赤いまま**、**(c) #6804 を採ったうえで #6758 を「到達可能性は未検証」として開いたまま残す**。**(c) を推した。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「緑になる試験」が「何を保証するか」を変異試験で確かめた回**である。**M1（削除）は捉えるが M2（到達不能化）は捉えない**という非対称を実測で示した。

**緑は主張である。** 「緑になった」と「保証したいことが保証された」は別であり、**その差は変異試験でしか見えない。** 私は #6804 の honest な「未確認」節を評価しつつ、**緑によってその但し書きが消えること**を問題として指摘した。

## 145. 第145ラウンド（2026-12-04）: 私の PR を長く止めていた main の赤が解消され、7つの PR すべてが緑へ向かった

私の PR が長く `repository-health` で赤かった。原因は main の `TestExportedStringConstantsHaveATestOrAnEntry`（6つの定数が未被覆）で、**別セッションの #6981 が対応中**だったため私は着手しなかった（第142ラウンド）。**その #6981 が長く OPEN のままだったので、状況を測り直した。** 生出力は[第145ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND145_BLOCKER_CLEARED_2026-12-04/README.md)にある。

### 実測: main の赤は解消されていた

```text
$ go test ./tools/repository-plan-check -run TestExportedStringConstantsHaveATestOrAnEntry
ok  	tei/tools/repository-plan-check	4.527s
```

**6つの定数すべてが試験から言及されている。** 別の修正が main に入った。

**#6981 は廃止状態だった**: `createdAt == updatedAt`（作成時から未更新）、`mergeable=CONFLICTING`、**6チェック失敗**。**私は「任せた」まま何ラウンドも待ったが、相手は動いていなかった。**

### 7つの PR をすべて main へ追随させた

| worktree | ブランチ | behind（前） | 結果 |
| --- | --- | --- | --- |
| `r154fix-wt` | `fix/crud-gaps-never-null` | 5 | conflict なし |
| `r153-wt` | `docs/round143-graph-degrees-direction` | 7 | conflict なし |
| `r152-wt` | `docs/round142-red-is-constants` | 9 | conflict なし |
| `r151-wt` | `docs/round141-plugins-md-verified` | 7 | conflict なし |
| `r150-wt` | `docs/round140-plain-contract` | 7 | conflict なし |
| `r149-wt` | `docs/round139-adoption-converged` | 7 | conflict なし |

**最初は4つだけ同期し、`r151-wt`/`r150-wt`/`r149-wt` を忘れた。** そのため #6993・#6985・#6980 だけが古い head のまま赤く残った。**測り直して気づき、3つを追加で同期した。**

### 実測（同期後）

```text
$ go test ./tools/repository-plan-check     # r154fix-wt にて
ok  	tei/tools/repository-plan-check	42.902s
```

**plan-check が完全に緑になった。** `crud-gaps` の修正試験も ok。

### CI

| PR | 状態 |
| --- | --- |
| #7005（`crud-gaps` 修正） | 4 pass / 4 pending / **0 fail** |
| #7010・#6996・#6985 | 1 pass / 1 pending / **0 fail** |
| #7000・#6993・#6980 | 0 pass / 2 pending / **0 fail** |

**失敗が1つも無い。**

### 教訓

**「別セッションが対応中だから任せる」は、その PR が動いている間だけ正しい。** #6981 は作成時から一度も更新されず、CONFLICTING のまま6チェック失敗で止まっていた。**「任せた相手が止まっていないか」を定期的に測る必要がある**（`createdAt == updatedAt` がその徴候）。

**そして、同期を一度にやったつもりで3つの worktree を飛ばした。** 「7つの PR」を「4つ」と数え間違えたのは、**worktree の一覧を数えずに記憶で列挙した**ためである。**対象の一覧は毎回、機械的に列挙する。**
## 144. 第144ラウンド（2026-12-04）: `three-element validate` が4欄を null で返し、`errorCount: 0` と矛盾する
前ラウンド（[#7003](https://github.com/hat47x/tei-platform/issues/7003)）で `crud-gaps` の `gaps: null` を見つけた。**同じ型の欠陥が他の投影にもあるかを機械的に走査した。** 起票: [#7007](https://github.com/hat47x/tei-platform/issues/7007)。生出力は[第144ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND144_VALIDATE_NULL_ARRAYS_2026-12-04/README.md)にある。
### 走査結果: three-element の11サブコマンド
| サブコマンド | exit | null 配列 |
| --- | --- | --- |
| **`validate`** | 0 | **`diagnostics`・`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` の4つ** |
| `crud`・`crud-snapshot`・`cross-reference` | 0 | なし |
| `crud-gaps` | 0 | `gaps`（**#7003 で修正中**） |
| `crud-cell`・`diff`・`impact`・`merge`・`review-aggregate` | 2 | なし（**必須フラグをすべて名指し**） |
**必須フラグはすべて名指しされた**（`crud-cell` は4つ、`diff` は2つ、`merge` は3つを列挙）。
### `validate` の実測
```text
ok=true  errorCount=0  warningCount=0  infoCount=0
NULL:  diagnostics / unusedData / unreferencedFunctions / missingBusinessMapping
```
**`errorCount: 0` と `diagnostics: null` が同居している。** 前者は「診断を数えた結果0件」、後者は「診断が無い（あるいは計算していない）」。**読者には区別できない。**
`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` も同じで、**3つは「これが空なら良い状態」という意味を持つ欄である。空と不明を取り違えると「問題なし」と誤読する。**
### 同じ repository の中に、明示された原則がある
`cmd/tei/cli_business_procedure_test.go:158`:
```go
t.Fatal("diagnostics is null; a reader cannot tell 'none' from 'absent'")
```
**「null だと読者は `none` と `absent` を区別できない」と、その試験は明言している。この repository は、この性質を既に欠陥として認識している。**
### 他の投影は null を返さない（実測）
```text
workspace-files 0 / source-index 0 / requirements 0 / recipes 0
```
**4つとも null 配列を1つも出さない。`three-element validate` だけが4つ出している。**
### 原因（推定）
`internal/threeelement/validate.go:81-84` の4つのスライスに `omitempty` が無く、`buildReport`（`:203-205`）が `model.UnusedData()` 等の戻り値をそのまま代入している。**それらが「該当なし」のとき nil を返す**ため marshal で `null` になる。**同じパッケージの `crud_gaps.go:17` には「`Gaps` は決して null でない」と明記されており、パッケージ内で扱いが揃っていない。**
### 提案（issue に記載）
**4つの欄を「該当なし」のときに空スライスで返す**（`crud_gaps` と同じ方針へ揃える）。**この性質を試験で固定する。**
**さらに、repository 全体で「投影の配列欄に null を出さない」検査を1つ置くことを提案した。** 今は4つの投影を手で測って差を見つけたが、**同じ差は他の投影にもあり得る。**
## 141. 第141ラウンド（2026-12-04）: #6948 の文字化け修復を実測で検証し、直っていない前提の発見を1つ記録した
私が起票した [#6948](https://github.com/hat47x/tei-platform/issues/6948) は既に close されていた。**「close されている」と「直っている」は別なので、実測で確かめた。** 生出力は[第141ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND141_PLUGINS_MD_REPAIR_VERIFIED_2026-12-04/README.md)にある。
### 実測: 修復は完了している
| 項目 | 壊れた版（`6b029b3f3`） | 修復後（`HEAD`） |
| --- | --- | --- |
| U+FFFD の数 | **7734** | **0** |
| U+FFFD を含む行 | 166 | **0** |
| 半角カナ | — | **0** |
| CJK 文字 | — | **8445** |
| UTF-8 として厳格に decode | — | **成功** |
**読める日本語になっている。** 修復コミットは `d27c8ec94`。
issue は「7682個・164行」と書いたが、私は壊れた版 `6b029b3f3` で **7734個・166行** を測った（issue は `5f6c6fd76` を測った）。**測った版が違うためで、issue の主張の方向は正しい。**
### 記録だけ残す観測: `docs/plugins.md` に BOM がある
**`docs/plugins.md` は UTF-8 BOM（`EF BB BF`）で始まる。`docs/*.md` の中で BOM を持つのはこの1ファイルだけ。**
```python
first line repr: '\ufeff# プラグインと配布一式'
startswith "# ":      False
startswith BOM + "# ": True
```
| 版 | 先頭3バイト | BOM |
| --- | --- | --- |
| `66aa7647d`（文字化け前の健全版） | `efbbbf` | **YES** |
| `6b029b3f3`（壊れた版） | `efbbbf` | YES |
| `d27c8ec94`（修復） | `efbbbf` | YES |
**BOM は文字化けより前から在る。修復コミットが持ち込んだものではない。**
| 影響 | 結果 |
| --- | --- |
| `tools/repository-plan-check` の doc 検査 | **ok** |
| 見出しの認識 | **H1 が `"# "` で始まらない** |
| 他ファイルとの一貫性 | **`docs/` で唯一 BOM を持つ** |
**この観測は起票しない**（第124ラウンドの `release-graph` の bare JSON と同じ扱い）。理由:
1. **pre-existing であり、私のラウンドが作った回帰ではない。**
2. **壊れている検査が今は無い。**
3. **「将来の検査が壊れ得る」だけでは、起票の優先度を正当化できない。**
**記録として残すのは、次に「H1 が `# ` で始まる」検査を書く人が、この1ファイルで詰まらないようにするためである。**
## 146. 第146ラウンド（2026-12-04）: 私の8つの PR を赤くしているのは `tei-studio` の未分類の公開メソッドだった
前ラウンドで「main の `TestExportedStringConstantsHaveATestOrAnEntry` が解消し、7つの PR から失敗が消えた」と記録した。**その後の CI settle で8つすべてが `repository-health` で失敗したため、原因を測り直した。** 起票: [#7024](https://github.com/hat47x/tei-platform/issues/7024)。生出力は[第146ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND146_STUDIO_BRIDGE_UNCLASSIFIED_2026-12-04/README.md)にある。
### 実測: 赤の正体は `tei-studio` の3試験
```text
--- FAIL: TestStudioReadmeBridgeMethodCountMatchesTheService
    README.md says 19 StudioBridge methods and main.go declares 20 ([... SettingsProjection ...])
--- FAIL: TestNormalStudioBridgeUsesHostSelectedLocalInspector
    Studio Bridge exported surface changed
--- FAIL: TestServerBridgeExportedMethodInventoryRequiresReview
    new Wails Server exported method "SettingsProjection" has no exposure classification;
      review before adding it to the shared-host surface
```
**`repository-health` の6ステージは PASS。落ちたのは `nested Go modules are declared and verified` の1ステージだけ。**
### 前ラウンドの記録は誤りだった
前ラウンドは「**失敗が1つも無い**」と書いた（`0 fail`）。**その時点では本当に pending だけで失敗が無かった。しかし settle 後に8つすべてが失敗した。**
**原因の認識が誤っていたわけではない。「pending の間に『失敗が無い』と書いた」のが早すぎた。pending は「まだ判らない」であって「失敗しない」ではない。**
### 私の変更とは無関係であることの確認
| PR | 変更 |
| --- | --- |
| #7005 | `internal/threeelement/crud.go` の1行（`var gaps` → `gaps := []CRUDGap{}`） |
| #7017・#7010・#7000・#6996・#6993・#6985・#6980 | docs のみ |
**`cmd/tei-studio` を1行も触っていない。**
### ローカルで再現できない理由
`cmd/tei-studio` は**入れ子の Go module** であり、かつ **GUI のシステムライブラリを要する**:
```text
No package 'webkitgtk-6.0' found / Package 'gtk4' was not found
Package 'libsoup-3.0' was not found / Package 'gio-unix-2.0' was not found
FAIL	tei/cmd/tei-studio [build failed]
```
**したがって CI の値だけが根拠である。** この制約は記録に残す。
### 起票
[#7024](https://github.com/hat47x/tei-platform/issues/7024) に、3試験の実測・`SettingsProjection` が分類を持たないこと・README の数（19 対 20）・提案（分類へ登録／README 更新／`host_selected_test.go:34` を名指しへ強化）を書いた。
**`server_bridge_surface_test.go:85` の `NOT PUBLIC-QUALIFIED`（`ExecuteCommand` 系・`OpenShoDocument`・`ResumeShoDocument`・`PlanCommand`）は `SettingsProjection` とは別の、既存の指摘である**ことも区別して書いた。
## 142. 第142ラウンド（2026-12-04）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった
私の3つの docs PR（[#6980](https://github.com/hat47x/tei-platform/pull/6980)・[#6985](https://github.com/hat47x/tei-platform/pull/6985)・[#6993](https://github.com/hat47x/tei-platform/pull/6993)）が `repository-health` で赤い。**自分の変更を疑う前に、main が同じように赤いか、そして失敗の中身が何かを測った。** 生出力は[第142ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND142_RED_IS_THE_CONSTANTS_TEST_2026-12-04/README.md)にある。
### main も同じテストで赤い
```text
$ go test ./tools/repository-plan-check     # clean main を detach して実行
--- FAIL: TestExportedStringConstantsHaveATestOrAnEntry (2.34s)
```
### 失敗の中身は6つの定数
CI の `repository-health` ログ（run `47338249929`）:
```text
internal/settingsenv/resolve.go/FailureDuplicate is a declared word that no test mentions
internal/settingsenv/resolve.go/FailureMissingRequired ...
internal/settingsenv/resolve.go/FailureSecretStatedNonSecretly ...
internal/settingsenv/resolve.go/FailureUndeclared ...
internal/syntax/message_table_authoring.go/MessageColumnKind ...
internal/syntax/message_table_authoring.go/MessageColumnText ...
```
**計測値: `declared word that no test mentions` 6件、`has no test that mentions it`（診断コード側）0件。**
### #6981 の差分と完全一致
[#6981](https://github.com/hat47x/tei-platform/pull/6981)（"main で未カバーだった設定の失敗語彙とメッセージ列の語を、生成されることごと固定する"）の差分が名指す6つは、**CI が挙げた6つと1件も違わない。** **別セッションが既に対応中の同じ欠陥である。**
### 判断: 同じ作業をしない
1. **失敗の中身が完全一致している**（6対6）。
2. **#6981 は OPEN で、既にその6つを固定する試験を書いている。**
3. **同じ欠陥に2つの PR を出すと、片方が conflict し、片方が close される**（#6781 と #6800 で実際に起きた）。
**代わりに、3つの docs PR を main に追随させ、`repository-health` 以外が緑であることを確認した。**
### 3つの PR を同期した
| PR | 内容 | 同期 | リンク検査 |
| --- | --- | --- | --- |
| #6980 | 第139ラウンド（収束の記録） | **conflict なし** | ok / ok |
| #6985 | 第140ラウンド（3つの契約の形） | **conflict なし** | ok / ok |
| #6993 | 第141ラウンド（#6948 の修復検証） | **conflict なし** | ok / ok |
**3つとも2コミット後ろだったが conflict なく取り込めた。** docs のみなので索引行が互いに離れており衝突しない。**CI は3つとも 1 pass / 1 pending**（pending が `repository-health`。#6981 が入るまで赤）。

## 139. 第139ラウンド（2026-12-04）: 同じ欠陥に main も独立に到達し、main の修正の方が強かった
前ラウンドで起票した [#6814](https://github.com/hat47x/tei-platform/issues/6814)（`adoption-plan` が「unsupported command」を返す）を解消する PR [#6972](https://github.com/hat47x/tei-platform/pull/6972) を出した。**main を351コミット取り込むと conflict したので、まず「main が既に直していないか」を測った。** 生出力は[第139ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND139_ADOPTION_CONVERGED_2026-12-04/README.md)にある。
### 実測: main は既に直っていた
```text
$ tei adoption-plan -workspace reference/workspace
  {"ok":false,"error":{"code":"INVALID_ARGUMENT",
                       "message":"adoption-plan requires -workspace and -observed"}}
```
**「unsupported command adoption-plan」は返らない。** 修正は **`4a4285c0f`** で、**commit message が私の診断とほぼ同じ内容**だった:
> adoption-plan は isResultEnvelopeCommand に含まれるため、共有ルータ resultCommandJSON が先に受け取り、その switch が adoption-plan を知らないので `unsupported command adoption-plan` を返していた。単体試験は adoptionPlanJSON を直接呼ぶので緑のままだった。
### main の修正の方が強かった点
| | 私の PR #6972 | main `4a4285c0f` |
| --- | --- | --- |
| dispatch を前に移す | ✓ | ✓ |
| 実バイナリ起動の回帰試験 | ✓ 3件 | ✓ 3件 |
| **負の対照（修正を戻すと落ちる）** | 変異試験で確認 | **commit message に明記され実測** |
| **副産物** | — | **fixture の Workspace が不正（`PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY`）で `workspace.Load` が検証しないため単体試験では見えなかった。2つの fixture を修正** |
**私は #6972 を close し、#6814 も close した**（main の修正で解消済みのため）。
### 私の側の学び
1. **同じ欠陥に独立に到達した。** 32コマンドの総なめ（私）と main 側の別経路。**診断が一致したことは、原因の理解が正しかったことの裏付け**である。
2. **私の最初の修正（一覧から外す）は誤りだった。** `-json` が壊れることを既存の `TestEveryAdvertisedSchemaVersionIsTheEmittedOne` が捕まえた。**正しい修正に辿り着くには、その失敗が必要だった。**
3. **「変異が当たらないとき」の切り分け。** 私の最初の変異は構文エラーで壊れていた。`git show HEAD:<file>` で出荷時そのままに戻すのが確実である。
### 併せて確認した現状
| 項目 | 状態 |
| --- | --- |
| #6758（saveunit 28件未被覆） | **CLOSED**・main で uncovered 0 |
| #6804（テキスト検索の試験） | **CLOSED**（main は実際にコード経路を呼ぶ試験を採用。`os.ReadFile` を使う試験は無い） |
| #6810・#6805 | **MERGED** |
| #6814 | **CLOSED** |
**main の saveunit 試験は `os.ReadFile` を使わず、実際に `validatePostgresMapping` 等を呼んでいる**（`postgres_codes_test.go` の SAVE_PG 出現18回・`os.ReadFile` 0回）。**第136ラウンドで指摘した「テキスト検索は到達可能性を保証しない」が、最終的に正しい方向へ落ちたことの確認**である。

### 位置付け
**「自分の修正が不要になった」ことを、自分の側から実測して認めた回**である。conflict を解消する前に「main が既に直していないか」を測ったのが正解だった。**測らずに conflict を解消していたら、同じ修正を二重に積み、main の優れた負の対照と fixture 修正を壊す危険があった。**
**重複は失敗ではない。** 独立に同じ診断へ到達したこと自体が裏付けであり、**どちらが優れているかを比べて劣った方を引っ込める**のが正しい振る舞いである。

## 140. 第140ラウンド（2026-12-04）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）
catalogue が32 → 45 コマンドに増えたので、新しく載った11コマンドを総なめした。**欠陥は見つからなかった。** 生出力は[第140ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND140_PLAIN_CONTRACT_2026-12-04/README.md)にある。
### 総なめの結果
| コマンド | 必要フラグなしでの応答 |
| --- | --- |
| `settings-sheets`・`messages` | 封筒で `requires -workspace and does not accept -world` |
| `graph` | 封筒で `graph requires -workspace` |
| `plugin-package-adoption`・`-conformance`・`-dependency-closure` | 封筒で `requires -package` |
| `plugin-package-switch` | 封筒で `requires -current and -target` |
| `plugin-catalog-search` | 封筒で `requires exactly one of -workspace or -world` |
| **`decide`** | **exit 1・stdout 空・stderr `decide requires -workspace`** |
| **`decisions`** | **exit 1・stdout 空・stderr `decisions requires -workspace`** |
**9件は封筒で名指しし、2件は stderr だけだった。**
### 最初は欠陥と疑った — 契約を読むと契約どおりだった
```text
$ tei decide -workspace reference/workspace
  exit=1  stderr "decide requires -operator: the decision to apply, named by its operator"
$ tei decisions -workspace reference/workspace
  exit=0  stdout "no decision table is stated"
$ tei decisions -workspace reference/workspace -format json
  exit=0  {"decisions": []}
```
`cmd/tei/cli_contract.go`:
```go
{Name: "decide",    Output: "text; json when -format json", JSONContract: "plain"}
{Name: "decisions", Output: "text; json when -format json", JSONContract: "plain"}
```
**契約の種類は3つある:**
| `jsonContract` | 件数 | 意味 |
| --- | --- | --- |
| `enveloped` | **42** | 成功・失敗とも `{schemaVersion, ok, result|error}` の封筒 |
| `plain` | **2**（`decide`・`decisions`） | 既定はテキスト、`-format json` のときだけ JSON。失敗は stderr |
| `raw` | **1**（`world`） | 封筒なしの裸の出力 |
**`decide`/`decisions` は `plain` 契約であり、stderr で exit 1 は契約どおり。欠陥ではなく、私の前提（「全コマンドが封筒で答える」）が誤りだった。**
### 教訓
**私は前ラウンドまで「catalogue のコマンドは封筒で答える」という前提で総なめしていた。** 実際には3種類の契約があり、**`jsonContract` を読まずに「形が違う＝欠陥」と判断すると誤報になる。**
**これは第131ラウンドの「`ok:true` は成功とは限らない」と同じ形の誤りである** — **観測した形が期待と違うとき、まず「期待が正しいか」を確認する**必要がある。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### NOT RUN

- マージ（CI が pending のため本ラウンドでは行わない）。
- #6981 の扱い（放棄された PR の close は Owner 判断）。
- BOM を除去した場合に既存の検査が全て通るかの検証（**除去はしていない**）。
- 修復コミットの再発防止検査が BOM も見るか（**見ていないことを確認済み**）。
- 修正と再検証（本ラウンドは起票のみ）。
- ローカルでの `cmd/tei-studio` 試験（**GUI ライブラリ不足で不可**）。
- `decide` の成功経路（`-operator` に有効な operator を渡す）。**decision table を持つ Workspace が要る**（reference/workspace には無い: `no decision table is stated`）。
- `world` の `raw` 契約の詳細（別ラウンドで扱う）。
- 実DB・実Provider・実Host、HTTP・Desktop。

### 位置付け

**「任せた相手が止まっていないかを測り直した回**である。**#6981 は放棄されており、別の修正が main に入って赤は解消していた。**

**そして「同期した」と思い込んだ対象を数え間違えた。** 記憶で列挙すると抜ける。**worktree は `ls` で、PR は `gh pr list` で、毎回機械的に列挙する。**
**「1つ見つけた欠陥の型を、他の面へ広げて測った回**である。#7003 の `gaps: null` を機械的な走査に変えたら、`validate` に4欄の null と `errorCount: 0` の矛盾が出た。
**そして、その原則を repository 自身が既に書いていた**（`cli_business_procedure_test.go:158` の「null だと none と absent を区別できない」）。**欠陥は「知られていない」のではなく、「1箇所だけ守られていない」** —— 第123ラウンドの `rea-compare` と同じ形である。
**「他の面は規則を守っているのに、1面だけ外れている」は、規則の存在を確かめた上で差分を測ることで見つかる。**
**「close されている」と「直っている」は別なので、実測で確かめた回**である。**修復は完了していた。**
**そして「直っている」の中に、直っていない前提（BOM）が1つ残っていた。ただしそれは文字化けとは無関係で、pre-existing であり、今は壊れる検査が無い。起票しない判断と、記録する判断を分けた。**
**「見つけたものは全部起票する」は規律ではない。** 起票の閾値は「今、誰かが困っているか」または「将来の作業を確実に妨げるか」である。
**「pending を『失敗が無い』と読んだ」のが誤りだった回**である。前ラウンドは `0 fail` を見て「緑へ向かった」と書いたが、**pending は未確定であって成功ではない。**
**第131ラウンドで「`ok:true` は成功とは限らない」を学び、第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「pending は成功とは限らない」** —— **同じ形の誤りを3度繰り返している。** 共通する教訓は **「観測した状態が、期待する状態と同じ名前でも中身が違う」**。
## 147. 第147ラウンド（2026-12-05）: 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた
[#7003](https://github.com/hat47x/tei-platform/issues/7003)（`crud-gaps` の `gaps: null`）と [#7024](https://github.com/hat47x/tei-platform/issues/7024)（`tei-studio` の未分類 `SettingsProjection`）の**現在の状態を main で実測した。** 生出力は[第147ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND147_BOTH_FIXES_LANDED_2026-12-05/README.md)にある。
### #7003 は解消していた（PR #7005 で merge）
```text
$ tei three-element crud-gaps -model testdata/three-element/tei-self-model/model.json
  raw gaps: "gaps":[
  parsed:   []   type: list
```
**`null` ではなく空配列 `[]`。** 型のコメントが約束した「`Gaps` は決して null でない」が実装で守られている。**私が出した PR #7005 がそのまま merge された。**
### #7024 は #7029 で解消（私の #7028 は重複として close）
`SettingsProjection` が4つの台帳すべてに載っている:
| 台帳 | `SettingsProjection` |
| --- | --- |
| `server_bridge_surface_test.go`（露出分類） | 1 |
| `host_selected_test.go`（表面数 tripwire） | 1 |
| `README.md`（メソッド数） | 1 |
| `main.go`（実装） | 3 |
**私は同じ修正を PR #7028 で出したが、#7029 が12分早く統合され、かつ範囲が広かった**（4台帳＋`-tags server`/既定の両方の実測付き）。**#7028 を close した。**
### 私の指摘のうち1つは誤りだった
**「README が 19 と書いている」は誤りだった。** README は既に「`StudioBridge`の**20メソッド**」と書いていた。
**原因は、CI のエラーメッセージを現在の状態として信じたことである。**
```text
README.md says 19 StudioBridge methods and main.go declares 20
```
**それは「その run の時点」の状態であり、その後 #6997 が README を直していた。**
**教訓: CI のエラーメッセージは「現在」ではなく「その run の時点」を語る。現在の状態は、今のファイルを直接読んで測る。**
### 並行作業の重複
| 欠陥 | 私の PR | 他の PR | 結果 |
| --- | --- | --- | --- |
| #7003 | #7005 | — | **#7005 が merge** |
| #7024 | #7028 | #7021・#7027・#7029 | **#7029 が merge（12分早い）**、#7028 は close |
**先に統合された方が勝つ。負けたのは範囲の広さ**だった。**「4つの台帳すべて」を最初から見ていれば、私が勝っていた可能性がある。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。
- docs PR の conflict 解消（#6980・#6985・#6993・#6996・#7000・#7010・#7017・#7026 が main の51コミットと conflict。**本ラウンドでは扱わない**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「自分の PR が不要になったことを、main の実測で確認して引っ込めた回**である。#7028 の close は正しい判断だった。
**そして、私の指摘の1つ（README が 19）は誤りだった。** CI のエラーメッセージを現在の状態として読んだのが原因である。**エラーメッセージは「その run の時点」を語る。**
**並行作業で負けた理由も明確だった。範囲の広さである。** #7029 は4台帳を一度に見ており、私は2台帳だけを見て「これで足りる」と判断した。

## 148. 第148ラウンド（2026-12-05）: 8つの docs PR の conflict を解消し、その途中で「main の版を採ると自分の本文が消える」ことを実測した
第147ラウンドで「8つの docs PR が main の51コミットと conflict。次ラウンドで解消する」と記録した。**その解消を実行した。** 生出力は[第148ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND148_CONFLICT_RESOLUTION_LOST_TEXT_2026-12-05/README.md)にある。
### 実測: main に載っている私の記録はごく一部
| ラウンド | main の evidence ディレクトリ |
| --- | --- |
| 139〜144 | **0** |
| 145 | 1 |
| 146・147 | **0** |
**plan のセクション番号も `132`・`133`・`134`・`136`・`137`・`145` のみ。8つの docs PR が未着のため、私の記録の大半は main に存在しない。**
### conflict の解消（#7026 で実行）
```bash
git merge --no-edit origin/main       # conflict: plan/evidence/README.md と plan/workstreams/...
git checkout --theirs <両ファイル>      # main の版を採る
# → 自分の本文を再追加
```
**`git checkout --theirs` で main の版を採ると、私の本文が丸ごと消えた。**
```text
=== my plan section 146 text still in the file? ===
  occurrences: 0
```
**当然である。`--theirs` はファイル全体を main の版で置き換えるので、私が加えたセクションも索引行も失われる。conflict の「自分の追加分」だけを残す機能ではない。**
### 再追加
**plan のセクション番号を機械的に調べ**（`## N.` を正規表現で拾い最大値を取る）、**145 の次である 146 として再追加した。** 索引行も再追加した。
### 結果
```text
=== my diff vs main ===
  5 files changed, 165 insertions(+)
  behind=0, conflict=0
TestMarkdownRelativeLinksResolve            ok
TestReadmeLinksResolveToSomethingThatExists ok
```
**docs のみ、165行追加、conflict なし。**
### 教訓
**`git checkout --theirs` は「conflict を解決する」ではなく「相手の版で置き換える」である。** 自分が加えた行は失われる。
**失った後に「本文が消えた」ことを測った**（`grep -c` が 0）ので、**再追加できた。** 測らずに commit していたら、**記録の本文が無いのに索引行だけある PR** ができていた。
**そして、計画のセクション番号を機械的に求めた。** 記憶で「146 のはず」と決めると、main が先に 146 を使っていた場合に重複する。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 残り7つの docs PR（#6980・#6985・#6993・#6996・#7000・#7010・#7039）の conflict 解消（**本ラウンドでは #7026 のみ**）。
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「conflict の解消は、本文を失う操作であり得る」ことを実測した回**である。
**`--theirs` は解決ではなく置換である。** そして**失ったことを測ったから復旧できた。** **測らずに commit すれば、索引行だけあって本文が無い PR ができていた** —— それは `TestReadmeLinksResolveToSomethingThatExists` を通り、**読者だけが困る**種類の壊れ方である。

## 149. 第140ラウンド（記録の要約）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）（2026-12-04、第140ラウンド）
catalogue が32 → 45 に増えたので、**新しく載った11コマンドを総なめした。**
生出力は[第140ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND140_PLAIN_CONTRACT_2026-12-04/README.md)にある。
## 150. 第142ラウンド（記録の要約）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった（2026-12-04、第142ラウンド）
私の3つの docs PR（#6980・#6985・#6993）が `repository-health` で赤い。**自分の変更を疑う前に、main が同じように赤いか、そして失敗の中身が何かを測った。**
生出力は[第142ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND142_RED_IS_THE_CONSTANTS_TEST_2026-12-04/README.md)にある。
## 151. 第143ラウンド（2026-12-04）: `graph -graph-op degrees` が `-direction` を受けけて応答に書きながら両方向を数える
未使用の面 `graph`（5つの figure と4つの operation）を初めて総なめした。**保存則が成立していることを確認したうえで、1つの「応答が主張と食い違う」欠陥を見つけた。** 起票: [#6999](https://github.com/hat47x/tei-platform/issues/6999)。生出力は[第143ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND143_GRAPH_DEGREES_DIRECTION_2026-12-04/README.md)にある。
### 成立していたこと
**必須フラグと閉じた集合** — `graph requires -workspace`・`requires -figure or -graph-op`・`-graph-op neighborhood requires -from`・`requires -figure to be one of network, hierarchy, matrix, table, sequence`。
**5つの figure は同じ source 指紋を持ち、figure と losses で区別される**:
| figure | nodes | edges | losses |
| --- | --- | --- | --- |
| network | 81 | 107 | 0 |
| hierarchy | 81 | 65 | 42 |
| matrix | 81 | 22 | 85 |
| table | 81 | 0 | 107 |
| sequence | 81 | 106 | 1 |
**辺の保存則が全 figure で成立する** — `drawn + losses = 107`（5つすべて一致）。**黙って辺を落とす figure は無い。**
各 figure は描けないものを名指しする（`second-parent`・`relation-not-in-matrix`・`edge-not-drawable`・`parallel-edge`）。`authorityLimits` の `losses-name-what-the-figure-cannot-show` を実装が守っている。
**次数の不変条件も成立する** — `sum(in)=107`・`sum(out)=107`・`selfLoops=0` で、`sum(in)+sum(out)+2*selfLoops = 214 = 2*edges`。
### 見つけた欠陥
```text
$ tei graph -workspace reference/workspace -graph-op degrees -direction incoming
  exit=0  reported direction = "incoming"  sum(in)=107  sum(out)=107   ← incoming なのに out も満額
$ ... -direction outgoing
  exit=0  reported direction = "outgoing"  sum(in)=107  sum(out)=107
$ ... -direction both
  exit=0  reported direction = "both"      sum(in)=107  sum(out)=107
```
**3つとも数値が完全に同じで、`direction` の文字列だけが変わる。**
**原因**: `internal/modelref/graphops.go:477` の `Degrees()` は**シグネチャに direction を持たない**（常に両方向）。一方 `cmd/tei/cli_graph.go:248` は**全 operation について無条件に** `Direction: direction` を応答へ入れている。`-direction` を実際に使うのは `neighborhood`・`reachable`・`paths` だけ（`:266`・`:274`・`:281`）。
**影響**: `direction: "incoming"` を読んだ呼び手は「in の数だけが意味を持つ」と受け取るが、実際には out も満額。**同じフラグが operation によって効く／効かないことが応答から判別できない。**
### 提案（issue に記載）
**(a) `degrees` は `-direction` を拒否する**（`INVALID_ARGUMENT` で名指しし、応答からも `direction` を落とす）。**(b) `degrees` に direction を実装する。**
**私は (a) を既定案とした** — 次数は in と out の両方を見るのが自然で、direction で片方に絞る用途が見つかっていない。**受け付けないなら拒否する方が、黙って無視するより正直である。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- マージ（CI が pending のため本ラウンドでは行わない）。
- #6981 の扱い（放棄された PR の close は Owner 判断）。
- 修正と正負試験（本ラウンドは起票のみ）。
- `graph -edit`（PR #6976 が別セッションで提案中。**私の測定対象には入れていない**）。
- `neighborhood`・`reachable`・`paths` の意味論（`-direction` が効くことだけ確認）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「任せた相手が止まっていないかを測り直した回**である。**#6981 は放棄されており、別の修正が main に入って赤は解消していた。**
**そして「同期した」と思い込んだ対象を数え間違えた。** 記憶で列挙すると抜ける。**worktree は `ls` で、PR は `gh pr list` で、毎回機械的に列挙する。**
**「大きな未使用面を初めて総なめし、保存則が成立していることを確認したうえで、1つの『応答が主張と食い違う』欠陥を見つけた回**である。
**5つの figure が辺の保存則を満たすことは、この面の設計が「黙って落とさない」ことを示している。** その同じ面で `degrees` が「方向付きの結果です」と書きながら両方向を返していたのは、**数値の正しさと応答の正直さが別の問いである**ことの実例である。
**前ラウンドの「契約を読む」（第140ラウンド）の続きでもある。** 第140では**私の前提**が誤っていた。今回は**応答の自己記述**が事実と食い違っていた。**どちらも「読んで確かめる」で解ける。**
## 152. 第149ラウンド（2026-12-05）: `view -format bogus` が案内した値を、案内した本人が拒否する
**(a)** 42の enveloped コマンドすべてが広告した `schemaVersion` を実際に出すかを機械的に照合し、**(b)** 閉じた集合の案内が実際に受け付ける値と一致するかを確かめた。生出力は[第149ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND149_FORMAT_GUIDANCE_CONTRADICTS_2026-12-05/README.md)にある。
### (a) schemaVersion の照合 — 42/42 一致
```text
matched=42 mismatched=0
```
**最初の実行では2件（`version`・`validate`）が `NOJSON` になった。** どちらも `Output: "text; json when -json"` と書かれており、**既定はテキストで `-json` のときだけ封筒**である。私の probe が `-json` を付けていなかったのが原因で、**欠陥ではない。**
**教訓: 「広告された schemaVersion」を測るときは、「広告された呼び方」で打たなければならない。**
### (b) 閉じた集合の案内 — 矛盾を発見
`-application order_entry` に対して:
| 入力 | exit | 応答 |
| --- | --- | --- |
| `-format text` / `json` | 0 | 成功 |
| `-format html` / `print` / `xlsx` / `pdf` | 2 | **`view -application supports -format text or json`** |
| `-format bogus` | 2 | **`view -format must be one of text, json, html, print, xlsx, pdf`** |
**`bogus` の案内は6値を並べ、そのうち4つは実際にはこの経路で拒否される。**
### 3箇所が独立に値を書いている
1. `tei commands` の `-format` 記述 — **文脈依存**で正しく書かれている
2. `must be one of text, json, html, print, xlsx, pdf` — **全体集合**（文脈を見ていない）
3. `view -application supports -format text or json` — **その文脈の部分集合**
**1 は正しい。2 が文脈を見ておらず、2段目の検証で必ず落ちる値を案内してしまう。**
**影響: `bogus` を打った呼び手は「html も使える」と受け取り、次に `html` を打って拒否される。2回続けて拒否される。**
### 起票
[#7043](https://github.com/hat47x/tei-platform/issues/7043) に、実測・3箇所の食い違い・提案（`bogus` の案内を文脈の部分集合にする／3箇所が同じ集合を指すことを試験で固定する）を書いた。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- `-environment`・record・header-detail・browse の各文脈での `-format` 集合（**`-application` のみ測定**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「案内が、案内した本人に拒否される」という自己矛盾を見つけた回**である。
**これは第123ラウンドの `rea-compare`（同じ欠陥が1文に統合されていた）や第144ラウンドの `validate`（null が none と absent を混同）と同じ族** —— **読者に「できる」と言いながら、実際にはできない。** ただし今回は**値の列挙そのものが嘘**であり、より直接的である。
**そして (a) では、私の probe が「広告された呼び方」を守っていなかったために2件を誤って `NOJSON` と報告した。測り方の前提（既定はテキスト）を、広告から読むべきだった。**
## 153. 第150ラウンド（2026-12-05）: main が動き続ける前提で自分の記録を載せ直す手順を作り、その手順自体のバグを数で見つけた
統合 PR #7042 が main の先端と再び conflict した。**main が数時間ごとに計画ファイルと索引を更新するため、同じ2ファイルで毎回衝突する。** 手で解消すると本文を失う危険（第148ラウンドで実測）があるので、**機械的に載せ直す手順を作った。** 生出力は[第150ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND150_REAPPEND_AUTOMATION_BUG_2026-12-05/README.md)にある。
### 作った手順
1. 計画ファイルと索引を `origin/main` の版へ戻す
2. 自分の全ブランチからセクションを集め、**ラウンド番号で重複排除**（長い方を残す）
3. **main の最後の番号から連番で振り直す**（main が先に使っていても衝突しない）
4. 索引行は**「リンク先のパスが既にあるか」で判定**して追加
### 途中で踏んだ4つ
| # | こと | どう直したか |
| --- | --- | --- |
| (a) | ROUND146 の索引行が無かった | `TestPlanReadmesMentionEveryEntry` が名指し → 追加 |
| (b) | 索引が ROUND148 を指していたが**ディレクトリが無かった** | その行を外した |
| (c) | ROUND148 を集めるとき、**同じブランチに2つあるのに `break` で1つ落とした** | `break` を外して全部集めた |
| (d) | ROUND148 の**計画セクション**が無かった | ブランチから拾って追加 |
**(c) は自分のバグだった。** 集めるループに `break` を置いており、**「1ブランチ = 1ディレクトリ」と暗黙に仮定していた。** 実際には `docs/round146-studio-bridge-unclassified` は ROUND146 と ROUND148 の2つを持っていた。
**気づいたのは、集めた後のディレクトリ数を数えたからである** —— 「10ラウンド分あるはず」に対して、並んだのは ROUND148 だけ抜けた9個だった。
### 最終状態
```text
round 139 140 141 142 143 144 146 147 148 149  すべて sections=1
evidence dirs: 11
sections=... last=153, duplicates=none
behind main=6
```
### 検査
`TestMarkdownRelativeLinksResolve`・`TestReadmeLinksResolveToSomethingThatExists`・`TestPlanReadmesMentionEveryEntry`・`TestEveryPlanPageIsReachable` すべて **ok**。CI gate 6ステージ **PASS**。
**plan-check の残る FAIL は `TestExportedStringConstantsHaveATestOrAnEntry` のみで、clean main でも同じ3件（`DecisionAnswerNumber`・`DecisionAnswerText`・`DecisionAnswerTruth`）が未登録として再現する。私の変更は docs のみ。**
### 作業ファイルの後片付け
**stash と checkout を重ねた結果、worktree が merge 途中のような状態になった。** `git reset --hard origin/main` で捨て、証拠ディレクトリを `git archive` で集め直した。**手で積んだ状態を信じず、作り直す方が確実だった。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 8つの元 PR（#6980・#6985・#6993・#6996・#7000・#7010・#7026・#7039）の close（**merge 後に判断**）。
- 載せ直し手順の再利用可能なスクリプト化。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「自動化した後も、集めた件数を数で照合する」ことを実測した回**である。
**`break` のバグは、コードを読んでも気づきにくい。** 「1ブランチ=1ディレクトリ」という前提が正しければ正しく動く。**数（10ラウンドのはずが9個）を照合したから見つかった。**
**第148ラウンドの教訓（`--theirs` は置換である）と対になる。** あちらは**手作業の危険**、こちらは**自動化の前提の危険**。**どちらも「出力を数えて、期待と照合する」ことで見つかる。**
## 154. 第151ラウンド（2026-12-05）: `WORKSPACE_LOAD_FAILED` が Workspace 以外のファイルの open 失敗にも使われている
catalogue が **45 → 47 コマンド**に増えたので、新しく載った2件（`plugin-package-materialize`・`plugin-version-compatibility`）を総なめした。**その過程で失敗コードの誤用を見つけた。** 生出力は[第151ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND151_WORKSPACE_LOAD_CODE_MISUSED_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされる**（`plugin-package-materialize requires -build-intent, -build-catalog and -out`・`plugin-version-compatibility requires -package`）。**存在しないパスは正直に報告される**（`open ...: no such file or directory`）。
### `effect: "read-only"` と `writeFlags` は矛盾しない（私の疑いが誤り）
3つのコマンドが `writeFlags` を持ちながら `effect: "read-only"` と広告していた（`view`・`plugin-package-materialize`・`rea-evidence`）。**私は矛盾と疑ったが、契約の定義を読むと矛盾ではなかった。** `cmd/tei/cli_contract.go:76`:
```go
// WriteFlags names the flags that make the process create or modify a file,
// and where. `effect: "read-only"` means the command does not change the
// canonical meaning; it does not mean the process writes nothing (#3182).
```
**`TestDiscoveryWriteFlagsMatchObservedFileEffects` が #3182 として固定している。** **`effect: "read-only"` は「正準な意味を変えない」であり、「ファイルを書かない」ではない。** **第140ラウンド（3つの契約の形）と同じ形の誤りだった。**
### 見つけた欠陥: `WORKSPACE_LOAD_FAILED` の誤用
```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/x.sb1: no such file or directory"}
$ tei plugin-package-materialize -build-intent /nonexistent/a.json ...
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/a.json: no such file or directory"}
```
**`-package` は SB-1 パッケージのバイト列、`-build-intent` は JSON であり、どちらも Workspace ではない。** 既存のコマンドでも同じで、**少なくとも8箇所**が Workspace 以外の入力の open 失敗にこのコードを使っている（`cli_business_procedure.go:112`・`cli_document_draft.go:64`・`cli_inspect.go:136`・`cli_model.go:82/179/260/386`・`cli_relation_query.go:81`）。
**文書は Workspace 固有の意味で書いている**（`docs/getting-started.md:68`・`:156`）。**「Workspace 以外にも使う」とはどこにも書かれていない。**
**影響: 呼び手は「Workspace が壊れている」と誤解する。** 終了コード2は同じなので、**コード名で分岐する呼び手だけが誤る —— 「正しく書かれた呼び手」ほど誤る。**
### 起票
[#7053](https://github.com/hat47x/tei-platform/issues/7053) に、実測・既存8箇所・文書とのずれ・提案（別コード `INPUT_LOAD_FAILED`／既存8箇所の分類し直し／コードと入力の対応を試験で固定）を書いた。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- **`plugin-version-compatibility`・`plugin-package-materialize` の成功経路**（有効な SB-1 パッケージ・BuildIntent がこの環境に無い）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「catalogue が増えた分を総なめしたら、失敗コードの意味のずれが出た回**である。
**そして、その前に私が疑った `effect`/`writeFlags` の矛盾は、契約を読むと矛盾ではなかった。** **第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「意味が重複して見える＝誤用とは限らない」** —— **どちらも、まず定義を読む。**
**ただし失敗コードの方は、定義（文書）と実装がずれていた。** **疑わしいと思ったら定義を読み、定義と実装が違えば起票する。** 疑いだけで起票すると第147ラウンドの `README 19` のような誤報になる。
## 155. 第152ラウンド（2026-12-05）: `knowledge-*` の6コマンドを初めて総なめし、私の指紋の渡し間違いを実測で正した
47コマンドのうち `knowledge-*` の6つ（`knowledge-context`・`knowledge-qualify`・`knowledge-review-plan`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review`）を**一度も測っていなかった。** 総なめした。生出力は[第152ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND152_KNOWLEDGE_CHAIN_SWEEP_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされる**（`knowledge-context requires -workspace`・`knowledge-qualify requires -workspace and does not accept -world`・`knowledge-review-plan requires -subject-kind and -subject-id`）。**閉じた集合は受入値を列挙する**（`unknown knowledge disclosure section "bogus"; supported sections: data-design, definition, dependencies, source`）。
`knowledge-review-plan -subject-kind semantic-data -subject-id sales.order` の結果:
| 欄 | 値 |
| --- | --- |
| `projectionRevision` | `tei.knowledge.builder-review-plan/v1` |
| `reviewSequence` | 11件 |
| `recommendedDisclosureSections` | `source`・`definition`・`data-design`・`dependencies` |
| `stopRules` | 12件 |
**未知の subject-kind は `unresolved` で名指しされる**（`-subject-kind frobnicate` は `ok: true` だが `reviewSequence` 11→7・`stopRules` 12→11・`unresolved: ["source-reference-unavailable"]`）。**第131ラウンドで確立した形であり、欠陥ではない。**
**`purpose` はフラグではなく結果の固定値**（`-purpose` は `flag provided but not defined`）。
`knowledge-context` は選択した4セクションすべてを `status=complete` で開示する。
### 私の測定の誤り（重要）
**指紋のピン留めで、私は間違った指紋を渡した。**
```text
$ tei knowledge-context ... -expected-data-design-fingerprint <disclosure の fingerprint>
  {"code":"KNOWLEDGE_BUILD_FAILED","message":"Data Design Context fingerprint mismatch: ..."}
```
**フラグ名は `-expected-data-design-fingerprint`（Data Design の指紋）であり、私が渡したのは `result.fingerprint`（disclosure 全体の指紋）だった。別のオブジェクトである。** 正しい `result.dataDesign.fingerprint`（`sha256:1683d298...`）を渡すと **`ok: true` で成功した。**
**「失敗した」のはフラグの欠陥ではなく、私が別物の指紋を渡したためである。フラグ名を読めば判ることだった。**
### NOT RUN
- `knowledge-qualify`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review` の**成功経路**（`-qualification-requirements` の JSON や handoff の入力を作っていない）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「未使用の面を総なめし、欠陥が無いことを確認した回**である。**6コマンドとも必須フラグを名指しし、閉じた集合を受入値つきで拒否し、未知の対象は `unresolved` で名指しする。**
**そして、私が一度「失敗した」と読んだものは、私の入力の誤りだった。** **第131ラウンドの「`ok:true` は成功とは限らない」の裏返しである —— `ok:false` も、実装の欠陥とは限らない。まず自分の入力を疑う。**
## 156. 第153ラウンド（2026-12-05）: `trace` と `inspect-rule-dependencies` を初測定し、ページ分割の保存則が成立していることを確かめた
47コマンドのうち `trace` と `inspect-rule-dependencies` を測っていなかった。**`trace` は `-mode summary|full` と `-limit`/`-offset` を持つページング面であり、ページ分割が壊れていると気づきにくい。** 重点的に測った。生出力は[第153ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND153_TRACE_PAGINATION_SWEEP_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされ、`-h` が閉じた集合を `values:` として列挙する**（`-direction` 3値・`-mode` 2値・`-subject-kind` 13値）。
**ページ分割の保存則が成立する（重要な不変条件）:**
```text
limit=0 -> rows=12 total=12
limit=3 -> rows=3  total=12
limit=8 -> rows=8  total=12
```
**`total` は `-limit` に依らず 12 で一定である。**
**4ページの和が全体に一致し、重複が無い:**
```text
offset=0/3/6/9 -> rows=3 ずつ、sha がすべて異なる
rows collected: 12, unique: 12
```
**ページ分割が集合を正確に分割している。**
**境界と拒否が正しい:**
| 入力 | 結果 |
| --- | --- |
| `-offset 12`（`total` と同じ） | **`ok: true`・`rows=0`・`total=12`**（空ページ。全体は保たれる） |
| `-limit -1` | `INVALID_ARGUMENT`: `offset/limit require nonnegative values and full mode` |
| `-mode summary -limit 3` | 同じ拒否文 |
**拒否文は「負値」と「summary でのページング」を1文にまとめている。** これは `internal/modelref/trace.go:361` の設計であり、**`internal/modelref/trace_request_test.go:102`（`"offset and limit last"`）が順序と文面を固定している。試験で固定された意図的な設計であり、欠陥ではない。**
**指紋のピン留めが両方向で正しい:**
```text
-expected-fingerprint <正しい snapshotFingerprint>  -> ok: true
-expected-fingerprint <偽の値>                       -> ok: false, code=STALE_SNAPSHOT
```
**`inspect-rule-dependencies`** は `-subject-kind semantic-validation -subject-id sales.order.lines.line_number_unique` で `ok: true`・`reads={attribute,kind,relation,rule}`・`authorityLimits=4` を返す。**「この規則が何を読むか」を文章ではなく値で返す。**
### NOT RUN
- `trace` の他の13の `subject-kind`（**`semantic-data` のみ測定**）。
- `trace` の `-direction` 3値の比較（**既定 `both` のみ**）。
- `inspect-rule-dependencies` の存在しない subject（**拒否文は未測定**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「ページング面を重点的に測り、保存則が成立していることを確かめた回**である。**`total` が `-limit` に依らず一定で、4ページの和が12行に一致し、重複が無い。** ページングの壊れ方は「1ページ目だけ正しく見える」形で現れるので、**和と重複を数えることが要る。**
**そして今回は欠陥を起票しなかった。** 疑った2つ（拒否文の統合・`summary` と `-limit` の併用）はいずれも**試験で固定された意図的な設計だった。** **第147ラウンド（`README 19` の誤報）と第152ラウンド（指紋の渡し間違い）のあとの回として、疑いを起票に至らせなかったことを記録する。**
## 157. 第154ラウンド（2026-12-05）: docs のみの PR でも最も重い健全性確認が走り、記録を残すたびに待たされる
私の2つの PR（#7042・#7063）が何ラウンドにもわたって `pending` のままだった。**「CI が遅い」を理由に待つだけではドッグフーディングのループが回らない。遅さの原因を測った。** 起票: [#7070](https://github.com/hat47x/tei-platform/issues/7070)。生出力は[第154ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND154_CI_FANOUT_BLOCKS_RECORDS_2026-12-05/README.md)にある。
### 実測: ワークフローの分布
| 項目 | 件数 |
| --- | --- |
| ワークフローファイル | **69** |
| `pull_request` で起動するもの | **63** |
| **`paths:` / `paths-ignore:` を持つもの** | **63** |
| **持たないもの** | **1** |
```text
PR workflows WITHOUT a path filter: 1
```
**63 はすべてパスで絞っている。絞っていないのは `tei-repository-health-ci.yml`（`TEI PR・main 健全性確認`）の1つだけである。**
### その1つが最も重い
`paths:` が無いので、**`plan/evidence/**` の1行を足すだけでも起動する。** そして中身は `fetch-depth: 0` の完全履歴 checkout と **`go test -count=1 -timeout 60m ./...`**、加えて入れ子モジュール（`cmd/tei-studio`）の `go test`（GUI ライブラリの導入を含む）。
### キューが詰まっている実測
```text
リポジトリ全体: 17 pending・35 queued・完了 8 件（直近40件の観測窓）
私の #7063 の 17:16Z 起動分は 20 分以上 queued のまま
私の docs のみの PR（#7042）の repository-health が pending のまま
```
### なぜこれがドッグフーディングを妨げるか
**私の記録 PR はすべて docs のみである。それが `go test ./...` を60分枠で走らせる**ため:
1. **記録を残すたびに、コードと同じ重さの検証を待つ。**
2. **CI の枠を、コードを検証したい他の PR から奪う。**
3. **「記録を書く」という最も安い作業が、最も重い待ち時間を持つ。学習の記録が遅れる。**
### 提案
**(a) `paths-ignore` を足す**（`plan/**`・`docs/**`・`**/*.md`）。**ただし `plan/` には `tools/repository-plan-check` の検査があるので単独では不十分。**
**(b) 軽い検査と重い検査を分ける** — `plan/**` のときは markdown/索引検査だけ、コードを変えたときは `go test ./...` も。**私はこれを既定案とした。**
**(c) `dorny/paths-filter` で同一ワークフロー内のジョブを条件分岐する。**
**(a) 単独は `plan/` の検査を失うので危険である。**
### 実測の限界（正直に）
**「docs のみの PR が健全性確認の枠を1つ使っている」ことは自分の PR の実測から示した。しかし「そのせいで他の PR が遅れた」ことは測っていない** —— キューには他のセッションの PR も並んでおり、**原因の切り分けはできていない。**
**主張は「(i) 唯一パス絞り込みの無い PR ワークフローが最も重い、(ii) docs のみの PR でもそれが走る、(iii) 私の記録 PR がその枠を実際に使っていた」に限定する。**
### NOT RUN
- 修正と再検証（本ラウンドは起票のみ）。
- **`paths-ignore` を足した場合に `plan/` の検査が失われないことの検証。**
- キュー全体の待ち時間に対する定量的な寄与（**測っていない**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「CI が遅い」を理由に待つのをやめ、遅さの所在を測った回**である。**69ワークフロー・63がPR起動・63がパス絞り込み済み・絞っていない1つが最も重い** —— **「例外が1つだけあり、それが最も高価」** という形である。**第144ラウンド（`validate` だけが null を返す）と同じ族** —— **規則は全体にあり、1箇所だけ外れている。**
**そして、原因の寄与を測っていないことを明記した。** **「待たされた」は体験、「そのせいで他が遅れた」は未測定。両者を混ぜると issue が過大な主張になる。**
## 158. 第155ラウンド（記録の要約）: 計画文書の §146 の重複を除き、main の plan-check を緑へ戻した（2026-12-05、第155ラウンド）
第154ラウンドで CI の構成を測った。その過程で `go test ./tools/repository-plan-check` を単独で走らせたところ、**`TestPlanDocumentsHaveNoDuplicateSectionNumbers` が落ちた。** 自分の記録が原因だったので直した。
生出力は[第155ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND155_DUPLICATE_SECTION_FIX_2026-12-05/README.md)にある。
## 159. 第156ラウンド（2026-12-05）: `commands` の広告と `-h` の実体が両方向で一致することを224個のフラグで確かめた
`tei commands` は各コマンドの `requiredFlags` / `optionalFlags` を広告する。**その広告が実体（各コマンドの `-h`）と一致しているかを、両方向で確かめた。** 生出力は[第156ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND156_FLAG_CATALOGUE_PARITY_2026-12-05/README.md)にある。
**片方向だけでは足りない** —— 広告にあって実体に無いなら呼び手は存在しないフラグを打ち、実体にあって広告に無いなら呼び手は存在するフラグを知らない。
### 実測（方向1）: 広告されたフラグが実体に存在するか
```text
checked=224  missing=0
```
**224個すべてが `-h` に存在する。**
### 実測（方向2）: 実体にあるフラグが広告されているか
```text
unannounced: 0
```
**広告されていないフラグは1つも無い。**
### 副産物: 広告の形が揃っている
`requiredFlags` / `optionalFlags` は**フラグ名だけ**（`-` 無しの裸の名前）で、`required` / `optional` は**説明文つき**である。
```text
version        required=[]                                   optional=[json]
model locate   required=[workspace,subject-kind,subject-id]  optional=[limit,expected-fingerprint]
```
**「機械可読な裸の名前」と「人向けの説明」が別の欄に分かれている。** 呼び手は前者で分岐でき、人は後者を読める。
### NOT RUN
- `plain`（`decide`・`decisions`）と `raw`（`world`）の3コマンドのフラグ照合（**`enveloped` のみ測定**）。
- サブコマンドを持つコマンド（`model`・`three-element`）の**サブコマンド単位の照合**（親の `-h` のみ）。
- 実際に各フラグを渡したときの挙動（**存在の照合のみ**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「広告と実体の一致を、両方向で確かめた回**である。**片方向だけなら「呼び手が存在しないフラグを打つ」は見つかるが、「呼び手が存在するフラグを知らない」は見つからない。** 224個・0不一致は、**この面では広告が実体から独立していない**（＝片方だけ直す事故が起きていない）ことを示す。
**私はこれまで `commands` を「読む対象」として扱ってきたが、今回は「実体と照合する対象」として扱った。** **広告は自己申告であり、自己申告は検証されなければ信用できない** —— 第149ラウンド（`view -format` の案内が実体と食い違った）と同じ問いを、より広い面に当てた形である。
## 160. 第157ラウンド（2026-12-05）: `validate -json` が失敗時に `"diagnostics": []` を返し、「検査して0件」と「検査が走らなかった」を区別できない
**(a)** [#7053](https://github.com/hat47x/tei-platform/issues/7053)（`INPUT_LOAD_FAILED` の導入）が merge 後の main で効いているかを実測し、**(b)** `validate -json` の成功時と失敗時の応答を突き合わせた。起票: [#7082](https://github.com/hat47x/tei-platform/issues/7082)。生出力は[第157ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND157_VALIDATE_DIAGNOSTICS_AMBIGUOUS_2026-12-05/README.md)にある。
### (a) #7053 は解消していた（issue を閉じた）
```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  code=INPUT_LOAD_FAILED
$ tei model catalog -workspace /nonexistent/ws
  code=WORKSPACE_LOAD_FAILED
```
**両方向が正しい。** 名前付きの入力ファイルは `INPUT_LOAD_FAILED`、Workspace は `WORKSPACE_LOAD_FAILED`。
### (b) `validate -json` の形
| | 成功（`reference/workspace`） | 失敗（`/nonexistent/ws`） |
| --- | --- | --- |
| exit | 0 | 2 |
| keys | `declarationCounts`・`diagnostics`・`ok`・`proposals`・`schemaVersion`・`sourceIndexFingerprint`・`workspace`・`worldFingerprint` | `diagnostics`・`error`・`ok`・`schemaVersion` |
| `diagnostics` | **4件** | **`[]`（空配列）** |
| `error` | 無し | `WORKSPACE_LOAD_FAILED` |
**同じ欄 `diagnostics` が、成功時は「4件の診断」、失敗時は「空」を意味する。** 失敗時の空は**検査が1件も走っていない**ためである。
### 何が問題か
1. **`diagnostics: []` を「診断が無い（クリーン）」と読む呼び手は、Workspace の読み込み失敗を「問題なし」と誤読する。**
2. **`error` の存在で分岐すれば救われるが、`diagnostics` だけを見る呼び手は救われない。**「両方あるとき、どちらが正か」が文書化されていない。
3. **`ok: false` と `diagnostics: []` が同居する。** `ok: false` は「検査して問題が見つかった」とも「検査できなかった」とも読める。
**第144ラウンドで `three-element validate` の同種の問題（`errorCount: 0` と `diagnostics: null` の同居）を起票した。こちらは `validate`（Workspace 検証）であり、同じ形が別のコマンドにもある。**
### 文書にも試験にも支えられていない
**文書**: `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の `validate -workspace -json` の行は**成功時の欄しか書いていない**。失敗時に `diagnostics` が空配列で現れること、「空は検査未実行を意味し得る」ことが書かれていない。
**試験**: **失敗時の `diagnostics` の形を固定する試験が見つからない。** `cmd/tei/cli_validation_test.go:113` は成功時の `len(report.Diagnostics)` を見ているのみ。
**「失敗時に空配列を出す」ことは、文書にも試験にも支えられていない。**
### 提案
**(a) 検査が走らなかったときは `diagnostics` を省く**（`omitempty`）—— **`three-element validate` で提案したのと同じ方針**。**(b) `diagnosticsComputed: false` のような明示の欄。** **(c) 文書に「失敗時は `diagnostics` を読まない」と書く。** **私は (a) を既定案とした。**
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- **#7007（`three-element validate`）との統合**（同じ族だが修正対象が違う。**両方を直すときに方針を揃える必要がある**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「直したものを実測で確かめて閉じ、その同じ面で次の曖昧さを見つけた回**である。
**#7053 は `WORKSPACE_LOAD_FAILED` の意味のずれだった。今回は `diagnostics` の「空」の意味のずれである。** **どちらも「同じ値が2つの意味を持つ」形** —— **第131ラウンドの「`ok:true` は成功とは限らない」以来、この族を繰り返し見つけている。**
**そして、今回は「文書にも試験にも支えられていない」ことを確かめた。実装がそう動いているだけ、という状態は、直すべき根拠になる。**
## 161. 第158ラウンド（2026-12-05）: 契約は5コマンドの成功応答が `workspace` を持つと書くが、置き場所が揃っていない
`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:83` は **5つのコマンドの成功応答が `workspace` を持つ**と書いている。**その5つが実際に持つか、どこに持つかを測った。** 起票: [#7107](https://github.com/hat47x/tei-platform/issues/7107)。生出力は[第158ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND158_WORKSPACE_FIELD_PLACEMENT_2026-12-05/README.md)にある。
### 実測
| コマンド | `ok` | 最上位 | `result` 内 |
| --- | --- | --- | --- |
| `validate -workspace … -json` | true | **YES** | no |
| `model catalog` | true | no | **YES** |
| `workspace-files` | true | no | **YES** |
| `trace` | true | no | **YES** |
| `inspect` | true | no | **YES** |
**5つとも成功する。しかし `workspace` の位置は 1 対 4 に割れている。**
### 影響
1. **同じ欄を読む呼び手が、コマンドによって違う深さを見なければならない。** 「5つとも `workspace` を持つ」と読んだ呼び手は `d.workspace` を読んで **4つで `undefined`** を得る。
2. **契約の1文が5つをまとめて名指ししているので、場所が違うことが読み手に伝わらない。**
3. **`validate` だけが最上位に置く理由が、契約に書かれていない。**
### 原因（推定）
**`validate` は `result` を包まない形である**（成功時の最上位キーが `declarationCounts`・`diagnostics`・`ok`・`proposals`・`schemaVersion`・`sourceIndexFingerprint`・`workspace`・`worldFingerprint`）。一方 `model catalog` などは `result` を包む。**契約が形の違う2群を1文でまとめた。**
### 提案
**(a) 契約の1文を形ごとに分けて書く。** **(b) 5つすべてが `workspace` を持つことと、その位置を試験で固定する。** **(c) 形を揃える場合は既存の呼び手を壊すので別の判断が要る。**
**私は (a)+(b) を既定案とした。形を変えるのは互換性の判断であり、私が決められない。**
### 併せて: 重複 PR を2本 close した
**#7074（計画文書の §146 重複）と #7097（`three-element` の dispatch 期待値の重複）を close した。** どちらも **#7077 が先行して統合**していました。
```text
main の ## 146. の数: 1     （重複は解消済み）
main の plan-check:   ok (66.378s)
main の gofmt -l .:   空   （clean）
```
**私は #7072 と #7095 を起票し、それぞれ修正 PR を出したが、#7077 が同じ欠陥を先に直していた。** **並行して維持すると計画ファイルで毎回 conflict するので、1本に寄せた。起票自体は有効だった。**
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- 5コマンドの `workspace` の**中身の一致**（位置のみ測定。`name`・`formatVersion`・`manifest.sha256` が同じ値を返すかは未測定）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「契約が名指しした欄が、名指しした通りに揃っているかを測った回**である。**「持つ」という契約の言葉は真だが、「どこに持つか」が書かれていないので、読み手は場所を知る手段を持たない。**
**第144ラウンド（`validate` の4欄 null）・第157ラウンド（`validate -json` の失敗時 `diagnostics: []`）と同じ族** —— **契約が「ある」と言うことと、呼び手が「読める」ことは別である。**
**そして、同じ欠陥に複数のセッションが着手していた。先に統合された方が勝ち、私は自分の PR を引っ込めた**（第147ラウンドと同じ判断）。
## 162. 第159ラウンド（2026-12-05）: `cmd/tei` の全試験が890秒に達し、パッケージ既定の10分で落ちる
PR #7089（`view -format` の案内修正）が `repository-health` で落ちた。**自分の変更を疑う前に、失敗の中身を読んだ。** 起票: [#7111](https://github.com/hat47x/tei-platform/issues/7111)。生出力は[第159ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND159_CMD_TEI_TIMEOUT_2026-12-05/README.md)にある。
### 実測: CI の落ち方は「時間切れ」
```text
19:25:58  ==> go test -count=1 -timeout 60m ./...
19:40:38  FAIL	tei/cmd/tei	862.041s
```
**他の6ステージ（`gofmt`・`go build`・`go vet`・`nested modules`・`validate`・`claim`・`ADR`）はすべて PASS。落ちたのは `go test` の1ステージだけで、その中でも `tei/cmd/tei` の1パッケージ。**
### 手元の clean main でも再現
```text
go test ./cmd/tei -count=1 -timeout 890s
exit=1  elapsed=896s
panic: test timed out after 14m50s
FAIL	tei/cmd/tei	890.018s
```
**`-timeout 890s` を渡しても 890 秒で打ち切られる。**
### 「実行中だったテスト」は犯人ではない
タイムアウトのメッセージは `running tests: TestViewKeepsInputWithCommand (0s)` と言うが:
```text
clean main で単独実行: ok (3.246s)
自分のブランチで単独実行: ok (3.234s)
```
**単独では3秒で通る。`running tests` は打ち切られた瞬間に走っていたもの**であり、遅さの原因ではない。**私は一度「view の変更が原因か」と疑ったが、単独実行で否定された。**
### 原因（実測から特定）
**(a) 97箇所がそれぞれ CLI をビルドする:**
```text
grep -c 'buildCLI' の call sites: 97
func buildCLI の helper 数:       6
```
6つの helper はどれも `binary := filepath.Join(t.TempDir(), "tei")` してから `exec.Command("go", "build", "-o", binary, ".")` を実行する。**`t.TempDir()` はテストごとに別ディレクトリなので、ビルド成果物は共有されない。97回の `go build .` が走る。**
**(b) 1回のビルドは 3〜4 秒**（このマシン、キャッシュ済み）:
```text
one build: 2s / build 1: 4s / build 2: 4s / build 3: 3s
```
**97 × 3〜4 秒 ≈ 300〜400 秒。**
**(c) 重い self-build 試験が4つ**（約200秒）:
```text
68.68s TestSelectedRuleGoThroughRealCLISelfBuild
47.75s TestSelfBuildEstablishesL2BFromARealGoBuild
46.56s TestSelfBuildHandsItsOwnPlanToTheBuilder
38.53s TestSelectedWithinGoThroughRealCLISelfBuild
```
**合計 200秒 + 300〜650秒 ≈ 862秒。観測値と整合する。**
### 影響
1. **`go test ./...` が `cmd/tei` でタイムアウトし、`repository-health` 全体が赤くなる。** 他のパッケージが全部通っていても落ちる。
2. **PR が「失敗」と表示されるが、内容は無関係。**
3. **`-timeout 60m` を設定しているのに 862 秒で落ちる** —— パッケージ既定の10分が効いている。「60分あるはず」と読んだ人が原因を探し始める。
### 提案
**(a) CLI のビルドを1回にし、成果物を共有する**（`TestMain` で1度ビルド）—— **97回 → 1回で、300〜650秒が 3〜4秒になる。私はこれを既定案とした。** **(b)** `os.Executable()` はテストバイナリであり CLI の `main` ではないので不可。**(c)** パッケージ既定のタイムアウトを明示する（要確認）。
### 併せて: main の失敗は解消していた
PR #7089 のログには `TestShippedFixturesHaveStableFingerprints` と `TestDesignCorpus*` の3件も記録されていたが、**main `9da7d24d3` では4件とも通る。** **#7089 を main へ追随させて再実行すると緑になった。**
**「失敗のログに書かれていること」と「今の状態」は別である**（第147ラウンドで `README 19` を誤報したのと同じ形）。
### NOT RUN
- 修正と再検証（本ラウンドは起票のみ）。
- **`-timeout 60m` がなぜ効かないかの確認**（パッケージ既定10分の適用範囲）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「CI の失敗を掘って、内容と無関係な時間切れに到達した回**である。
**タイムアウトのメッセージが名指しするテスト（`TestViewKeepsInputWithCommand`）は犯人ではなかった。単独実行で3秒と測って否定した。「メッセージが名指ししたもの」をそのまま原因とすると、私の変更を無意味に疑い続けた。**
**そして、原因は「97回のビルド」という数の問題だった。1回3秒の処理が97回で300秒になる** —— **第154ラウンドの CI 構成（63ワークフロー）と同じく、単価ではなく回数で遅くなる形である。**
## 163. 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた（2026-12-05、第147ラウンド）
前ラウンドまでに起票した #7003（`crud-gaps` の `gaps: null`）と #7024（`tei-studio` の未分類 `SettingsProjection`）の**現在の状態を main で実測した。**
生出力は[第147ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND147_BOTH_FIXES_LANDED_2026-12-05/README.md)にある。
## 164. 第160ラウンド（2026-12-05）: 未知フラグの修正と `view -format` の修正が main に入り、統合後に実測で確認した
**自分で起票した2件の修正が merge されたので、統合後の main で挙動を実測して確認した。** 解消: [#7099](https://github.com/hat47x/tei-platform/issues/7099)（PR #7104）・[#7043](https://github.com/hat47x/tei-platform/issues/7043)（PR #7089）。生出力は[第160ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND160_TWO_FIXES_MERGED_2026-12-05/README.md)にある。
**「merge された」と「効いている」は別である**（第147ラウンドで `README 19` を誤報した反省）。
### #7099 の確認（PR #7104、main `81ed87aa4`）
```text
$ tei plugin-package-verify -bogus        -> INVALID_ARGUMENT | flag provided but not defined: -bogus
$ tei plugin-package-conformance -bogus   -> 同上
$ tei rea-evidence -bogus                 -> 同上
$ tei plugin-version-compatibility -bogus -> 同上
$ tei plugin-catalog-search -bogus        -> 同上
$ tei plugin-package-adoption -bogus      -> 同上
```
**9つすべてが未知のフラグを名指しする。** 42の enveloped コマンド全体で `names -bogus: 42 / still swallows: 0`。
**修正は「既にあった正しい報告ブロックを `fs.Parse` の直後へ移す」もので、新しい経路を書いていない。** 文言はフラグ package 自身のもので、以前から正しく拒否していた33コマンドと同一になった。
### #7043 の確認（PR #7089、main `f02e73e4d`）
```text
$ tei view -workspace ... -application order_entry -format bogus
  view -format must be one of text, json
$ tei view -workspace ... -application order_entry -pattern ... -environment local -format bogus
  view -format must be one of text, json, html
```
**案内が、その形が実際に受ける値だけを列挙するようになった。** 修正前はどちらも6値を並べ、**そのうち4つは `-application` 単独では拒否されていた。**
### merge の手順（毎回やったこと）
1. **`mergeStateStatus=CLEAN` を確認**
2. **head と base を直前に再取得**
3. **正確な diff を確認**（#7104 は2ファイル118行、#7089 は2ファイル51行）
4. **squash merge**
5. **merge 後の main で `git show origin/main:<path>` により内容の着地を確認**
6. **統合後の main で CLI をビルドして挙動を実測**
7. **issue を実測結果つきで close**
**「merge された」だけでは閉じない。統合後の main で動かして確認してから閉じた。**
### 併せて: #7007 の修正 PR #7120 を出した
**規則は既に `crud_gaps.go:17` に書かれていた**（「`Gaps` は決して null でない」）。**同じパッケージの `validate.go` の4欄だけが従っていなかった。**
**変異試験は両方向で回した:**
| # | 変異 | 結果 |
| --- | --- | --- |
| M1 | `diagnostics` の nil 処理を外す（**出荷時**） | **FAIL**（null になる） |
| M2 | `unusedData` を常に空にする（**中身を消す**） | **FAIL**（孤児要素が失われる） |
**M2 は「空だけを見る試験」が見逃す変異である。空と非空の両方向を固定しなければ、中身を消す修正が通ってしまう。**
### NOT RUN
- #7120 の CI 完走（**pending**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「自分で起票した欠陥を、自分で直して merge し、統合後に実測して閉じた回**である。
**このセッションで merge まで到達したのは2件（#7104・#7089）。どちらも「既にあった正しい実装・正しい規則を、1箇所だけ外れている箇所へ適用する」形だった** —— **ゼロから作るのではなく、既存の正解を揃える方が安全で速い。**
**そして、#7043 の試験は最初偽陽性だった。`strings.Contains` が「余計な値を含む」欠陥を見逃すことを、変異試験が暴いた**（第136ラウンドと同じ形）。**変異試験を回さなければ、通っているが何も守っていない試験が残っていた。**
## 165. 第161ラウンド（2026-12-05）: 自分で起票した #7082 を、契約を読み直して取り下げた
保留中の PR を待つ間に [#7082](https://github.com/hat47x/tei-platform/issues/7082)（`validate -json` が失敗時に `diagnostics: []` を返す）を実装しようとした。**結果として、自分の起票が誤りだったことを確認して取り下げた。** 生出力は[第161ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND161_WITHDREW_FALSE_REPORT_2026-12-05/README.md)にある。
### 実装したこと（後に撤回）
`internal/operations/validation_report.go` の `Diagnostics` に `omitempty` を付け、失敗時は欄を省く。実測では意図通りに動いた（失敗時 `diagnostics present: False`、成功時 `True len=4`）。
### 既存試験が止めた
**既存の試験が3件落ちた:**
```text
--- FAIL: TestValidateWorkspaceJSONValid
--- FAIL: TestValidateWorkspaceJSONLoadFailure
--- FAIL: TestValidateWorkspaceJSONFingerprintsChangeWithContent
    cli_validation_test.go:22: invalid CLI result: {... Diagnostics:[] ...}
```
`cli_validation_test.go:19` の共有ヘルパーが **`report.Diagnostics == nil` を失敗条件**にしており、**「診断は常に非 nil」を固定していた**（`e57ab2be7` で導入）。
### 契約を読み直したら、明示されていた
`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:95`:
> `validate -json`の失敗JSONは`diagnostics`を**常に空配列として持ち**、`error.code`と`error.message`のみで種別を伝える。
さらに `:155` の表にも「**キーは在り値が `null`** | `omitempty` が無く nil | `ValidationReport.diagnostics`（`"diagnostics": null`） | 欄は在るが値が無い（空集合）」とある。
**「失敗時は空配列を必ず持つ」は契約どおりだった。欠陥ではなく、私の前提が誤りだった。**
### 撤回
- 実装を `git checkout --` で戻した（作業ツリーは clean）
- 私が足した試験を削除した
- **#7082 に取り下げの理由をコメントし、close した**
- 既存3試験が通ることを再確認した（`ok tei/cmd/tei 0.079s`）
### 何が誤りだったか
**私は「`diagnostics: []` を『検査して0件』と読む呼び手は誤読する」と考えて起票した。** しかし契約は**「失敗時は空配列を持ち、種別は `error.code` で伝える」**と定めており、**呼び手は `error` を見て分岐する設計**である。
**「両方あるとき、どちらが正か」が未記載だと考えたが、契約は `error.code` が種別を伝えると書いていた。該当箇所を読まずに、欄の存在だけを見て判断した。**
### 同族の #7007 との区別
**#7007（`three-element validate` の4欄 null）は別の契約に属する。** `three-element` の投影であり、**`crud_gaps.go:17` が「`Gaps` は決して null でない」と明記**している。**#7120 の修正はその規則に従うものであり、本件の取り下げとは独立している。**
### NOT RUN
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「自分の起票が誤りだったことを、契約と既存試験で確認して取り下げた回**である。
**第147ラウンド（`README 19` の誤報）と同じ失敗をした** —— **「疑わしい」だけで起票し、定義を読まなかった。** 違いは、**今回は既存試験が実装変更を止めてくれたこと**である。**試験が無ければ、契約に反する変更を merge していた可能性がある。**
**教訓は2つ: 疑わしいと思ったらまず契約の該当行を読む（第147の反省を実行できていなかった）、そして実装を変える前に既存試験を走らせる（今回は走らせたので止まった。順序は正しかったが、契約を先に読めば実装の時間は不要だった）。**

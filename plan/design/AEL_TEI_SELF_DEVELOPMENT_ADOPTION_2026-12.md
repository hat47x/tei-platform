# AELによるTEI自身の開発：採用した検査設計と限界（2026-12）

## 役割

この文書は、TEI CLIへAEL（Architecture & Engineering Language）を実装し、TEI自身の開発に適用したときに採用した設計判断と、検査が確かめない範囲を記録する。ADRではない。長く残す採用判断はADRが扱い、ここは実装に結び付いた検査設計の記録である。

## 正本との関係

- 宣言の正本は [`ael/tei.ael.json`](../../ael/tei.ael.json)。
- 読み取り・検査の実装は [`internal/ael`](../../internal/ael)、CLIの入口は [`cmd/tei/cli_ael.go`](../../cmd/tei/cli_ael.go)。
- 利用者向けの手順は [`docs/ael.md`](../../docs/ael.md)。
- 現在の全体構成は [`docs/architecture.md`](../../docs/architecture.md)、優先順位は [`plan/NOW.md`](../NOW.md)。
- この文書は製品要求でも、Ownerの意味受理でも、CIの合否記録でもない。

## 対象範囲

扱う: 宣言形式`tei.ael/v0`、構成単位と層、依存辺と外部モジュール、実装規約、設計制約、検証条件、`tei ael check`と`tei ael verify`の検査範囲、TEI自身の健康確認・CIへの適用。

扱わない: AELという呼称の外部標準としての妥当性、規則そのものの価値判断、生成アプリの意味受理、他セッションの設計方針。

## 現在の結論と状態

**動く（合成試験と実CLIで確認）**: 宣言の厳格な読み取り、Goパッケージの被覆・重複、層に反する依存、`go.mod`にない外部モジュール、禁止import・記号、規約、検証条件の存在とargv実行、`scope`による読み取り範囲の報告。`internal/ael`の試験と`cmd/tei`のCLI契約試験が通る。

**動く（実リポジトリで確認）**: `origin/main`から切ったブランチで `tei ael check -root . -format text` が `packages=670 components=7 rules=12 findings=0 errors=0 warnings=0`、`status: clean`、終了コード0を返した（`scope`は`roots=. files=6793 build-tagged-skipped=101 nested-modules=3`）。CIの健康確認では`TEI_AEL_VERIFY=1`で`tei ael verify`も実行する。当初の宣言は5構成単位・5roots（599パッケージ）だったが、完全な被覆へ移したことで7構成単位・670パッケージになった（§完全な被覆）。

**採用した設計判断**:
1. 構成単位は、現行文書が示す製品の粒度（`cmd`、`core`、`internal`、`plugins`、`tools`）を基本にしつつ、`internal/ael`を`architecture-checker`として分離した。実測で`internal/ael`はTEIのどのパッケージもimportせず、importするのは`cmd/tei`だけで、製品の意味・永続化・生成から独立している。`internal/`の残りは密に相互依存しているため、追加の下位分割は実測した依存辺と設計文書の裏付けが揃うまで行わない。推測の分割で依存の実態を隠さない。
2. 依存規則は層の順序と明示的な`allowedEdges`で表し、同一構成単位内のimportだけを無条件に許す。層に反する辺はエラーとして報告する。
3. 規約違反と既知の負債は`warning`で報告し、既定では終了コードを変えない。負債を隠すためではなく、件数と場所を見える状態に保つためである。制約は`error`が既定で、`severity`を明示した場合だけ警告になる。
4. 生成ファイル、テストファイル、`package main`は、制約の対象から既定で外す。これらは製品の構成判断ではなく、生成・試験・プログラムの都合である。
5. `check`はソースと宣言だけを読む。`verify`は宣言したargvだけを実行し、実行しなかった条件を合格とは報告しない。`verify`を健康確認に常時入れず、CIでは`TEI_AEL_VERIFY=1`で明示的に有効にする。

## 検査が確かめない範囲（未確認・限界）

- **既定ビルドのみ**: 現在のGOOS/GOARCH、追加タグなしでビルドされるファイルだけを読む。ビルド制約で除外されたファイル（CI実測で46〜86件）のimport・記号は検査しない。別プラットフォーム固有の依存は未確認。
- **非Go資産を読まない**: Markdown、ワークフロー、JSON、SQL、CSSなどは検査しない。文書・CI・データの規約は既存の各検査が担当する。
- **生成物・テスト・package mainの除外**: 既定では制約の対象外。生成物のimportや記号の危険は別の検査で扱う必要がある。
- **verifyの隔離なし**: argvを直接実行するが、シェルを介さないことは隔離でも権限検査でもない。コマンドは呼出し元の環境・権限を引き継ぎ、ファイルを書き換え得る。引数・期待文字列・失敗時の出力末尾は報告に含まれ、秘密値の自動除去はない。信頼できる宣言だけを実行する。
- **Windows実行環境**: 子プロセスが`%TEMP%`へ書き込めない環境があり、`verify`の`go test`条件は実行できない。この環境では静的検査だけを実行し、command条件を合格と記録しない。CI（Linux）での実行結果を正とする。
- **入れ子モジュールは宣言が列挙したものだけを読む**: 自前の`go.mod`を持つディレクトリは別モジュールで、既定では`scope.nestedModules`に列挙するだけで、その配下のパッケージ・import・テストは検査しない。実測（main `7651337f85`）では`ael/fixtures/undeclared`・`cmd/tei-studio`・`tools/reference-plugin-registry`の3つで、うち後者2つは宣言の構成単位パス（`cmd`、`tools`）の内側にあり、33ファイルが読まれていなかった。宣言に`nestedModules`として列挙すると、その樹はそのモジュールの`module`行からimport pathを作り、外部モジュールはそのモジュールの`require`で判定して読む。TEIの宣言は`cmd/tei-studio`と`tools/reference-plugin-registry`を列挙し、実測では673→676パッケージ、`files`6901→6925（ビルド制約除外103→112）、指摘0件のままで、読んだ入れ子モジュールは`scope.readNestedModules`とtextの`nested-modules-read:`に現れる。`ael/fixtures/undeclared`は未列挙のままで、`nested-modules-not-scanned:`に残る。読まない既定は変えていないため、列挙しない宣言の`clean`は依然としてその樹を含まない。
- **規則の妥当性**: AELは宣言した規則に反しないことを検査する。規則が緩すぎる場合も`clean`になる。規則の追加・削除は設計判断であり、この文書とPRに理由を残す。
- **他セッションの変更範囲**: 各セッションのworktreeで`check`を実行した結果は、その時点のソースと宣言の組み合わせに限る。共有mainへの統合後に再実行する必要がある。

## 他セッションのテーマへの適用（実測）

2026-12-15、他セッションが作業中のPRのheadと、そのmerge-baseを別worktreeに取り、`tei ael check`を同じ宣言（AEL自身の検証条件は他ブランチに存在しないため`verifications`を除いた写し）で実行した。目的は、そのテーマの変更がAELの宣言する構成・依存・規約・制約に新しい違反を持ち込むかを測ることである。

| テーマ | PR | base | head | packages | findings (base → head) |
| --- | --- | --- | --- | --- | --- |
| 設計資産のindex（project-index） | #8829 | `c7189f2f29` | `a5603519de` | 593 → 593 | 3件（warningのみ）→ 3件（同一） |
| 組織権限・承認ケース（order-assist） | #8827 | `6a6e8095f8` | `c2c00e0bf2` | 592 → 592 | 3件（warningのみ）→ 3件（同一） |

両テーマとも、AELの現在の規則では新しい違反を検出しなかった。3件の警告は、(1) `core/generation`のパッケージコメントなし、(2) `core/identity`のパッケージコメントなし、(3) `plugins/reference-cognition-choice`のテストファイルなし、であり、いずれもPR #8805が解消する既知の負債である。テーマ固有の新しい警告・エラーは無い。

この結果の限界: 両テーマの変更は主にGoパッケージ内部と非Go資産（README・設計記録）にあり、AELは非Go資産を読まない。したがって「違反なし」は「Goの構成・依存・規約・制約の範囲で新しい違反なし」を意味し、テーマの内容の正しさや文書の整合を意味しない。今回の適用では、規則の追加も削除も必要と判断しなかった。将来、非Go資産の規約を検査する場合は、既存の文書・CI検査を再利用する新しい規則種別の設計が要る。

### 並列開発への継続適用（2026-12-15追記、#8878 統合後の main で実測）

#8805・#8835・#8878 を統合した main（この追記時点のHEAD）で、宣言・検査・CI接続の現在状態を実測した。

| 確認したいこと | 実行したもの | 実測結果 |
| --- | --- | --- |
| 静的検査が main で通る | `tei ael check -root . -format text` | `packages=599 components=6 rules=11 findings=0 errors=0 warnings=0`、`status: clean`、終了コード0。`scope`は`files=6334 build-tagged-skipped=88 nestedModules=2` |
| CIで検証条件が実行される | `.github/workflows/tei-repository-health-ci.yml` のrepository-healthジョブ記録 | `PASS tei ael check -root .`、`PASS tei ael verify -root .`（`TEI_AEL_VERIFY=1`）、`PASS readme-bdd -discover` を確認 |
| Windows実行環境の制約 | 同一環境で `tei ael verify -root .` | `verifications=4 passed=2 failed=2 not-run=0`、終了コード1。失敗は2件のcommand条件（`go test ./internal/ael` と `go test -run TestAEL ./cmd/tei`）で、子プロセスの`%TEMP%`書き込みが拒否されるため。test-presence 2件は合格。健康確認スクリプトは変数がなければverifyを実行せず「未実行」と表示する（#8835の設計どおり） |
| README駆動BDDの継続接続 | `go run ./tools/readme-bdd -discover -json` | 8 README・28例すべてPASS。`ael/README.md` の A1（宣言とソースの一致はclean）・A2（未所有パッケージは終了コード1と violations）を含む |

引き続き他セッションのオープンPRへ同じ方法で適用した。baseとheadを別worktreeに取り、AELの検証条件が片側に存在しないため`verifications`を除いた同一宣言で実行した。

| テーマ | PR | base | head | packages | findings (base → head) |
| --- | --- | --- | --- | --- | --- |
| 派生根拠の可視化（decide） | #8914 | `4f6a603357` | `75ab78e022` | 599 → 597 | 0件 → 0件 |
| 表示文言解決部品の移動（targetgen） | #8915 | `4f6a603357` | `81216aef0e` | 599 → 597 | 0件 → 0件 |
| 方針を宣言しない計画の実行契約（operations） | #9025 | `28bb511cf9` | `87ae4c8e9a` | 599 → 599 | 0件 → 0件 |
| 版違いSQLiteの空書込み停止（appgen） | #9024 | `7f72baa09b` | `9a80c9ee1b` | 599 → 599 | 0件 → 0件 |
| 型付き更新演算 max-length（sharedacceptance） | #9023 | `0e6cd8e457` | `3d06d263d6` | 599 → 599 | 0件 → 0件 |
| 同時実行の競合を出荷CLI応答で固定（cmd/tei） | #9036 | `4b7e2790ec` | `4db2f646af` | 599 → 599 | 0件 → 0件 |
| 結果列と保存列の食い違いをDB接続前に拒否（view） | #9034 | `1c0e3ce63e` | `9850256cbb` | 599 → 599 | 0件 → 0件 |
| 採番表を確認済み使い捨てDBでのみ初期化（numberingpostgres） | #9033 | `1c0e3ce63e` | `7b85da712f` | 599 → 599 | 0件 → 0件 |
| 生成Readerの同名SQL結果列を行判定前に拒否（targetgen） | #9031 | `78772c297e` | `c134baaebe` | 599 → 599 | 0件 → 0件 |
| 標準部品の設計情報を実行モデルから分離（workspace） | #9030 | `78772c297e` | `386cf2fdbd` | 599 → 599 | 0件 → 0件 |

ここまでの**12件すべてで、新しい違反は検出されていません**。#8915の`packages`が2件減るのは、`internal/messageresolve`を`tools/reference-first-web-target/messageresolve`へ移したことによる移動であり、検出対象の削除ではありません。注意すべきは、この2件差がパッケージ総数の報告としてしか現れない点です。

**この結果から言えることと、言えないこと**: 過去の比較12件のうち、10件は指摘なし、2件（#8829・#8827）は既知の負債の警告が各3件でbase/headとも同じでした。選んだサンプルでの観測であり、並列開発全体の依存越境率や予防効果を示すものではありません。

AELが**実際に**警告を捕まえた実例として、記録されているのは§他セッションのテーマへの適用（実測）最初の2件（#8829・#8827）の3件（`core/generation`・`core/identity` のパッケージコメントなし、`plugins/reference-cognition-choice` のテストファイルなし）です。いずれもPR #8805が解消した既知の負債で、テーマ固有の新しい警告ではありませんでした。

`AEL_FORBIDDEN_DEPENDENCY`・`AEL_PACKAGE_NOT_IN_COMPONENT` は能力として実装・fixture・README駆動BDDで固定されていますが、本番ブランチでの検出事例はまだありません。両方を区別して書いています。

**計測範囲の訂正**: 上表の599パッケージの比較は、当時の出力に基づく限定範囲の観測であり、現行mainのルート全体を検査した証拠ではありません。宣言の項目がないことと、古いCLIが新しい宣言の項目を認識できないことは別です。再計測は[同じmainのCLIと宣言を固定する手順](../../docs/ael.md#他のセッションの変更を検査する影響分析)に従います。

### 固定したmainの宣言での再計測（#9095）

main `d5a9185f31` からCLIをビルドし、同じコミットの宣言を `-declaration` で明示した。Windowsの同一環境で #9095 の merge-base `4a940d2bac` と head `ffc5bc83c7` を `check` で比較した。両方とも宣言ダイジェストは `sha256:46fc767ceb504ae0bd94b51a25cdfaf1af35f01c06e00c6faa9d92b0bbdb1d32`、`roots=["."]`、670パッケージ・6,830ファイル、終了コード0・指摘0件。どちらもビルド制約で101ファイルを除き、`ael/fixtures/undeclared`・`cmd/tei-studio`・`tools/reference-plugin-registry` は別モジュールとして除いた。

`git diff` の変更は `internal/threeelement` の5ファイル。AELの結果は、宣言したGoの境界に新たな指摘がないことを示すだけで、レビュー集約が正しい三版に結び付くかは判定しない。その確認先は同PRの集約・解決の回帰試験。この比較では当該試験は実行していない。

### AELが観測できない制約の実例（#8529）

#8529は「内部実装を成果物の部品へ移す」変更である。AELの import 解析では、`internal/settingmaint/message_text.go`・`message_text_save.go`のimportはbase/headで同一（`fmt`・`tei/internal/core`・`tei/internal/messagedecl`）であり、import辺の変化は0件だった。制約として重要なのは、同じ2ファイルのdoc commentが「読み側は `internal/messageresolve`」から「読み側は `tools/reference-first-web-target/messageresolve`」へ書き換わった点である。AELはimport・記号・構成・規約を読み、コメントを読まないので、この責務境界の変化は検出しない。

- 実例: `internal/settingmaint/message_text.go` のdoc commentが`tools/reference-first-web-target/messageresolve`を指す（PR #8529の差分）。
- 反例（AELが観測するもの）: 同じPRの`tools/reference-first-web-target/` 15ファイルと`internal/settingmaint/` 3ファイルの移動そのものは、`packages`総数の変化としてAELに現れる。domain→toolingへのimport辺が新たに生じた場合は`AEL_FORBIDDEN_DEPENDENCY`で捕捉する（今回は発生していない）。

判断: この制約はAELの新しい規則種別（コメント参照の検査）で扱わない。コメントの整合は既存の文書検査（`tools/repository-plan-check`）とREADME駆動BDDが持ち、AELはGoの構造に徹する。AELを巨大な開発管理システムへ膨らませないための方針である。

### 既存機構との相互関係（2026-12-16整理、2026-12-18追記）

AELを他の機構と混同しないため、何がどの対象を扱うかを整理した。いずれも main の実物を読んで確認した。

| 機構 | 扱う対象 | AELとの関係 |
| --- | --- | --- |
| `tools/repository-architecture-check` | 本番importの境界（`internal/`発の`cmd`・`tools`・`examples`・`reference`禁止、モジュール直下`core/`の閉鎖、`internal/`内部の下位グループ`core`・`subject`・`composition`・`permission`・`semantic`・`stdlib`の許可関係） | 粒度の違う重複。AELは構成単位をまたぐ辺を宣言で判定し、同機構は`internal/`内部の下位グループまで判定する。現在の宣言は`internal/`を`domain`1つとして扱い、`internal/ael`だけを`architecture-checker`に除く。下位グループの規則は、宣言の構成単位を細分化すればAELでも表せるが、現在は表していない。逆に`plugins/`境界と`tools`→`cmd`はAELだけが持つ。重複部分を同じ答えに保つため、`ael_policy_agreement_test.go` が宣言の本番import判定を評価し、同機構の分類と同じ合成辺で比較する（`core/`の閉鎖、`internal/`→`cmd`/`tools`/`reference`/`examples`の禁止、許可対照）。`internal/`→`examples`は以前AELが構成単位の許可辺だけで通していたが、本番では同機構が禁止するため、`domain-must-not-import-examples-in-non-test-files` を足して答えを揃えた |
| （上記の帰結）`internal/ael`とのコード共有 | AELの層規則は`tooling`に`internal/ael`（`architecture-checker`、層`tooling`）への依存を許さない。実測でも`tei/internal/ael`をimportするのは`cmd/tei`だけ（`cmd/tei/cli_ael.go`） | したがって両検査はライブラリを共有できず、宣言JSONを協調点に選んだ。統合ではなく「同じ問いに2つの機構が答える」状態を残し、食い違いだけを機械で止める。走査範囲も同一ではない: 同機構はビルド制約を評価せず本番ファイルを読むが、AELは`build.MatchFile`で既定ビルドに絞る。どちらの機構が下位グループを所有するかは未決（Owner判断が要る） |

| 機構 | 扱う対象 | AELとの関係 |
| --- | --- | --- |
| `index.tei.md`（project-index） | Workspaceの意味Sourceの特徴・所有・参照・読み順。mainにあるファイルは `examples/` と `testdata/` 配下のみ | 無関係。AELはWorkspaceの意味Sourceを扱わず、リポジトリのGoパッケージを扱う。AELの宣言ファイルはWorkspaceの設計資産ではないので、indexの対象外 |
| Source Index（`tei source-index`） | Workspaceが管理するSourceの版・位置・指紋 | 無関係。AELのスキャンは`go/build`と`go/parser`によるGoソース読み取りで、Source Indexの記録を使わない |
| CI選択機構（`tools/repository-ci-selection` と `testdata/ci-selection-catalog.json`） | テスト名 → 実行ワークフローの対応（postgres-unrun-suites系） | 独立。AELはカタログへのテスト登録ではなく、`tools/repository-health-check.sh` の手順（`tei ael check`・`tei ael verify`・`readme-bdd -discover`）として組み込んだ |
| `tei-repository-health-ci.yml` | `pull_request`/`push`（branches: [main]）、`paths-ignore: ['plan/**','docs/**']` | AELの検査が走る経路。Goパスの変更を含むPRで実行される。`plan/`・`docs/`のみの変更は対象外（#7070の軽量lane設計） |
| `tei-docs-plan-ci.yml` | `plan/`・`docs/`のみの変更向け（`repository-health-check.sh --docs-only`） | AELは実行しない。`--docs-only`分支にcheck/verify/discoveryを置かない設計（#8835） |
| `plan/NOW.md` | 製品到達点の優先順位 | AELは現れない。AELは到達点そのものではなく、多数並列開発で変更の適合性を継続確認するための基盤 |

### 完全な被覆へ移した決断（2026-12-16）

`roots` を五つの樹の列挙から `["."]`（リポジトリ直下）へ変えた。理由は、被覆規則を「読んでいないものが適合として扱われる」状況から守るためです。以前の宣言は`cmd`・`core`・`internal`・`plugins`・`tools`しか読んでおらず、`reference/`・`research/`・`examples/`・`plan/`・`spikes/`・`templates/`・`tmp_repro/`の483ファイルは見えていませんでした。それらの樹が`tei/internal`を760回importしていることは、測定するまで気付かれませんでした。

完全な被覆は初めて実辺を出しました。`tools/`→`reference/`48件、`reference/`→`tools/`4件、`domain`のテスト→`reference/`1件、所有単位のない`tmp_repro`1件です。

- `tooling`と`reference`をそれぞれ別の層とし、双方向の`mayDependOn`を宣言した。開発側の二つの樹が相互に使うことは実際の姿で、禁止しても意味がない。
- `domain→reference`の1件は、製品の試験が参照実装を証人として読む例として`allowedEdges`に`reason`付きで記録した。辺は層の順序で表せない一対のためだけに使い、増えたら層の分け方を見直す。
- `tmp_repro`は`reference`構成単位のパスへ加えた。所有単位のないディレクトリをそのままにする選択はありません（被覆規則がエラーにするため）。

この決断で「宣言した規則に反しない」の意味する範囲が670パッケージに広がりました。`scope`はその事実を報告として出すので、読み手は何を読んだ上での`clean`かを確認できます。

### reference構成単位の規約はまだ広げていない（実測した負債）

`reference`構成単位（70パッケージ）に`package-documentation`と`test-file-presence`を適用する実験を行い、警告が**35件**（パッケージコメントなし23件・テストファイルなし12件）出ることを実測しました。ただし、この規約の拡大は採用しませんでした。`core`と`plugin`はライブラリの表面積であり、規約の理由（「読み手が開くパッケージは何かを先に述べる」）が直接当てはまります。`reference`は証拠生成・研究・例のプログラムが多く、規約を広げると他セッションが所有する70パッケージへ新しい要求を課すことになります。決断にはOwnerの合意が要です。

負債の件数と場所は、必要になったときに同じ実験で再測定できます（規約のscopeに`reference`を加えるだけで出る）。採用する場合は、宣言・docs/ael.md・この文書・該当パッケージの修正を同じ変更で行ってください。

### 設計資産のモジュール化（referenceの42グループの実測）

`reference`は一つの構成単位として宣言しましたが、これは「モジュール化できない」ではありません。「分割する必要がない」という実測に基づく判断です。

`reference/` の344 Goファイル・**42の第二層グループ**を、グループ間の `tei/reference/...` import で測りました。

| 実測 | 値 |
| --- | --- |
| 第二層グループ数 | 42 |
| グループをまたぐimportの相異なるペア数 | 16 |
| グループをまたぐimportの延べ回数 | 31 |
| 他グループをimportする／されるグループ | 17 / 42 |
| 完全に孤立したグループ | **25 / 42** |
| 双方向のペア | **0** |

42グループのうち25が、他のどのreferenceグループともimportを持たず、残る17グループの相互importは双方向が一つもない16ペア・31回だけです。最大ペアは `multilingual-overlays → multilingual-resources` の7回で、多言語表示の参照実装内部の一方向な結合です。referenceの内部結合は**ごく薄く、すでにモジュール化されている**というのが実測です。

**だから分割しない**: 42個の構成単位を宣言しても、表現できる新しい依存規則は増えません。それらすべての層の関係（domain・core・toolingを使える／何も使えない）は同一で、分割は宣言のコストを42倍にし、検出する違反の種類を増やしません。分割の対価が規則の表現力に見合わない典型です。

分割が意味を持つのは、**グループ間に「禁じられるべき」方向の依存が現れたとき**だけです。たとえば、証拠を生成するだけのグループが、同じreference内の別グループへ向けて実装の内部を読むような結合が生まれ、それを層では表せない場合は、`allowedEdges`ではなく構成単位の分割を検討してください。今のところ双方向のペアは0で、グループ間のimportはすべて「一方向の参照実装の組合せ」であり、分割を要する兆候はありません。その状態が崩れたら、この表の数値を再測定して判断し直してください。

### TEIの標準構造との整合性（なぜWorkspaceのDSLにしないか）

AELの宣言はWorkspaceのDSL（`*.tei.md`のData/Function/Business）では表現していません。対象が違うからです。Workspaceは**生成される業務システム**の意味を記述し、`tei validate`や`tei view`はそのWorkspaceを読みます。AELは**TEI自身のリポジトリ**のGoパッケージとその依存を記述し、`go/build`と`go/parser`でソースを読みます。

二つを同じ構造に押し込むと、業務のDataに関係のない「構成単位」を持ち込むことになります。`tei source-index`がWorkspaceの管理Sourceを扱うように、AELはリポジトリのGoソースを扱う。責務の違いは設計記録の「既存機構との相互関係」の表に整理済みで、AELは独立した巨大管理基盤ではなく、healthスクリプトの一手順として既存機構に接続しています。

Pluginや外部HarnessからAELを呼ぶ経路は、CLI（`tei ael check`）が入口です。宣言形式はJSONのままにして、AEL自身を読み書きする実装をGoに閉じています。業務システムの知識をAELで表現したい要求が出たときは、その知識はWorkspaceの側に属するもので、AELの規則種別を増やすべきではありません。

### Plugin境界の実測

宣言は`plugin`層が`core`・`domain`をimportできるとしています。`plugins/` の21 Goファイル・8パッケージを実測すると、**外部の`tei/`配下をimportするのは1パッケージだけ**でした。

- `plugins/report-renderer/renderer.go` が `tei/internal/composition` を1回（library）。
- 当時の検索では `tei/cmd`・`tei/tools` へのimportは見つかりませんでした。`tei/plugins` へのimportは、外部テストからの参照と、客先助言Pluginの `cmd` サブパッケージから本体への参照がありました。

AELはこれらを同一の `plugin` 構成単位として扱うため、個々のPlugin間の独立性を検査していません。

これは、宣言が「pluginはdomainを呼べる」という寛容な境界ではなく、「pluginはcmdを呼べない／toolsを呼べない」を実測で裏付けている状態です。新しいプラグインを足すたびに、この境界が維持されていることを確認するのがAELの役割です。

### 生成成果物の独立性（AELはここを担当しない）

「生成されたAPIバイナリにStudio Host・presentation・authoringのシンボルが漏れていない」ことを検査するのは、AELではなく**別の機構**です。`tools/reference-first-web-two-unit-e1/inspect_artifact_exclusion.py` は `go tool nm` で実バイナリのシンボル列を読み、禁止リスト・許可リストと照合します。AELが読んでいるのはGoソースのimportで、nmが読んでいるのはリンク済みバイナリのシンボルです。

AELが判定するのは、宣言が対象としたGoソースの依存辺です。たとえば `plugin → cli` は層の規則に反しますが、`internal/studiohost` と `internal/workbench` は `domain` 内にあり、現行の層規則は `plugin → domain` を許します。AELの合格は、生成成果物への同梱を否定する証拠ではありません。逆に、バイナリ検査が合格しても、リンクされなかったソース上の依存辺までは判定しません。#8529で観測したコメントの参照先変更も、どちらの判定対象でもありません。

二つの結果は別々に記録します。バイナリ検査が合格しても、対象成果物・ビルド条件・検査規則の範囲での結果です。対象環境での起動や動作、TEIなしでの保守までを保証するものではありません。

### AIによる変更影響の把握

AIが他セッションのbranchをレビューする際に、「この変更は何に影響するか」を判断できます。AELはその判断を二つの場面で使います。

1. **変更を受け取ったとき**: 同じmainのCLIと宣言を固定してbase/headを比較し、対象版・宣言のダイジェスト・検査範囲・指摘の差を報告します。`clean` だけから変更の正しさや責務の重複がないことを結論しません。
2. **次の検証を選ぶとき**: `git diff` で変更ファイルを確認します。設計資産の参照はSource Index、Pluginの実行時契約は対象の適合試験、生成物の同梱境界は対象成果物の検査へ渡します。実施していなければ、その結果は未確認として報告します。

AELの結果は検証を絞る根拠の一つであり、PRの承認や規則の削除を単独で決める根拠ではありません。

### `docs/architecture.md` の四層は internal/ の依存順序ではない（実測）

`docs/architecture.md` §四つの層は、TEIが実現する**生成物の概念構造**を記述・編集 → 意味の正本 → 対応付け・実現 → 実装・実行の順で説明します。AELの宣言が検査するのは**リポジトリのGoパッケージ**であり、この四層をそのまま import 順序として課せるかを実測しました。

`git ls-files internal/*.go` の3190ファイル・106ディレクトリ・4767の相互import辺を、四層の対応（authoring / semantic / binding / execution）に写して数えた結果:

| 辺 | 件数 |
| --- | --- |
| binding → semantic | 1100 |
| semantic → semantic | 550 |
| execution → semantic | 500 |
| binding → execution | 354 |
| binding → authoring | 295 |
| authoring → semantic | 255 |
| **semantic → binding（概念下位から上位への辺）** | **209** |
| execution → binding | 184 |
| authoring → binding | 96 |
| **semantic → authoring（概念下位から上位への辺）** | **56** |

概念上の下位層（意味の正本）が上位層（対応付け・実現）を **209辺**、さらに記述・編集の層を **56辺** import しています。四層は concept の順序であり、internal/ の import はその順序に従っていません。

**決断**: `internal/` は AEL 上で一つの `domain` 構成単位のままにします。四層を強制すると209+56辺が違反になり、実在する依存を規則で隠すことになります。四層は生成物の概念構造として`docs/architecture.md`に残り、AEL はリポジトリの構造（entry / core / domain / plugin / tooling / reference）を検査する。責務の違いは設計記録の表に整理済みです。

この実測は mapping の提案であって、四層の否定ではありません。将来 `internal/` を分割するなら、この辺のどこを残すかの設計判断が必要です。

## 開発への貢献の自己評価（実測に基づく）

### 誤りを予防できたか

**実際に検出したもの（誤りの未然防止とは区別）**:
- #8805 が消した既知負債（`core/generation`・`core/identity` のパッケージコメント、`plugins/reference-cognition-choice` のテスト）を、AELが**検出し続けた**（§他セッションのテーマへの適用 #8829・#8827 の3件）。つまり「検出できる検査が存在した」こと自体が、負債を放置しない圧力になっていた。
- 完全な被覆へ移す変更を作る過程で、`tmp_repro` が所有単位を持たないことを検出した（§完全な被覆へ移した決断）。被覆規則がエラーにしたため、置き場所を宣言した。

**予防できなかったと記録できるもの（限界）**:
- #8529 の doc comment 参照先変更は検出しなかった（§AELが観測できない制約の実例）。AELが観測できるのはimport・記号・構成・規約であり、コメントは対象外。
- 他セッションのPR計12件（§他セッションのテーマへの適用の2表、#8829・#8827・#8914〜#9030）では新しい違反を1件も検出できなかった。これは、各計測で読んだ範囲の規則に新しい指摘が出なかったという観測に限られます。未検査の境界をまたがなかったという証拠ではありません。

### 人間の確認負担が減ったか

**機械に委ねられた確認**:
- 固定した宣言に対する構成・import・規約の照合と、指摘箇所の列挙。
- `scope` による検査範囲の報告。ただし、読み手が `scope` を確認しなければ `clean` を全体の保証と誤認し得ます。

**減らなかったもの**:
- AELは `clean` を返すだけで、「この変更は正しいか」は言わない。PRの内容・文書の整合・テストの合否は、各PRのCIとREADME駆動BDDと人間のレビューが担当する。この点は変わっていない。
- 宣言そのものを**設計する**負担は、AELの導入で増えた（`components`・`layers`・`allowedEdges`・`conventions`・`constraints`・`verifications` を宣言する）。これは「読み手の確認負担の削減」の対価であり、減ったわけではない。

### 結論

確認できた効果は、宣言済みの規則の照合と、指摘・検査範囲の報告を機械に任せられることです。既知の負債と未所有パッケージを検出した記録はありますが、実際に統合されるはずだった誤りを防いだ件数は不明です。また、人間の確認時間・質問回数を同じ条件で比較していないため、負担の削減量は未計測です。

### 2026-12-19 再評価（適用範囲の拡張後）

適用範囲を広げた変更（任意Goモジュールの読取 #9144、宣言側のモジュール固定 #9181、宣言が列挙した入れ子モジュールの走査 #9223、`verify` の module/scope 報告 #9255、他リポジトリ向け手順書 #9242）と、重複機構の照合（境界規則との合意ガード #9163、同一違反の二重表明 #9196、宣言以前のbaseを不適用とする手順 #9176）を踏まえた再評価である。

**現在の実測（main `1a30f5ef7a`、`go run ./cmd/tei ael check -root . -format text`）**: `module=tei`、678パッケージ、7構成単位、14規則、指摘0件、`roots=. files=7057 build-tagged-skipped=112 nested-modules=1`、`nested-modules-read: cmd/tei-studio, tools/reference-plugin-registry`、`nested-modules-not-scanned: ael/fixtures/undeclared`。ホストCI（Linux）では同じ宣言で packages=678・指摘0件、`verifications=5 passed=5`。

**並行branchへの適用（同一の固定宣言、headのみ走査）**: #9260・#9258・#9257・#9155・#9141 の5 headで指摘0件、いずれも読んだ入れ子2樹・スキップ1樹の分類がmainと一致。走査対象が増えた後も新しい誤検出はこの標本で観測されていない。

**この再評価で確かめられたこと**: 機構は試験で固定され（合意ガード・重複の独立Mat表・モジュール同一性・入れ子fixture・verify scope）、`scope` が「読んだ範囲」を明示する。実際に食い違いを1件見つけて解消した（`internal/`→`examples` でAELが許可・境界規則が禁止、#9163）。誤った `-root` を拒否する保護を失った後、宣言側の固定で戻した（#9181）。

**確かめられていないこと**: 統合されるはずだった誤りをAELが防いだ件数、人間のレビュー時間・質問回数の削減量は、前回と同じく未計測である。`clean` は14規則が走査範囲で満たされた意味に留まり、非Go資産・未列挙の入れ子・生成物の実行やテスト通過は各既存CIが持つ。

**CIとの補完（#9264・#9269）**: 構成単位が所有を主張しながら走査していない樹は警告 `AEL_NESTED_MODULE_NOT_SCANNED` で報告し、健全性確認レーンは `-fail-on warning` で走るようにした。main `6618c95a2c` の実測で `warnings=0` のため通常時は追加コストがない。ゲートは `tools/repository-plan-check/ael_health_step_test.go` が固定し、方針を外すには試験と `docs/ael.md` の同時変更が要る。オープンPR 5件（#9274・#9273・#9155・#9141・#9140）のheadでも警告0件で、このゲートは「主張したが読んでいない樹」を持つ変更だけを止める。

**自己訂正**: #9244 の本文に「単一行の引用符付き`require`は読めない」と書いたが、実測では読めていた（引用符内に空白が無い限り有効）。それを根拠に試作したquote-aware分割器は、負の対照でbase codeも同じfixtureを通ることが分かり、挙動差が無い投機的変更として統合せず破棄した。同種の主張は実測で反証してから記録する。

## 根拠

- `internal/ael`の試験: 宣言の拒否、被覆・重複、層違反、モジュール方針、規約、検証条件、出力パイプの待機、期限。
- `cmd/tei`のCLI契約試験: 発見面の記録、引数拒否のJSON、`tei commands`の整合。
- CI `repository-health`: `gofmt`、`go build ./...`、`go vet ./...`、`go test ./...`、`tei validate`、`tei ael check`、`tei ael verify`（`TEI_AEL_VERIFY=1`）、ADR索引。
- [PR #8805](https://github.com/hat47x/tei-platform/pull/8805)、[#8835](https://github.com/hat47x/tei-platform/pull/8835)、[#8878](https://github.com/hat47x/tei-platform/pull/8878)、[#8992](https://github.com/hat47x/tei-platform/pull/8992)、[#9007](https://github.com/hat47x/tei-platform/pull/9007)。
- AELの宣言を変更するPRでは、`go test ./internal/ael`と`go test -run TestAEL ./cmd/tei`を`tei ael verify`が実行する。CI（Linux）では実行でき、Windows実行環境ではcommand条件が`%TEMP%`で失敗する（§検査が確かめない範囲）。

## 結論を出していない範囲

- `internal/`の下位分割。§`docs/architecture.md` の四層が internal/ の依存順序ではない（実測）に、辺の実測とともに記録済み。分割するなら、その辺のどこを残すかの設計判断が必要。
- 非Go資産のAEL検査。§AELが観測できない制約の実例（#8529）に、doc commentの例と反例を記録済み。
- `reference`構成単位（70パッケージ）への規約拡大。§reference構成単位の規約はまだ広げていない（実測した負債）に、警告35件の再測定方法を記録済み。
- `verify`のサンドボックス化、生成物の規約、別プラットフォーム固有の依存。
- これらを実装するときは、宣言・docs/ael.md・この文書・試験を同じ変更で更新する。

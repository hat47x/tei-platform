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

ここまでの**16件すべてで、新しい違反は検出されていません**。#8915の`packages`が2件減るのは、`internal/messageresolve`を`tools/reference-first-web-target/messageresolve`へ移したことによる移動であり、検出対象の削除ではありません。注意すべきは、この2件差がパッケージ総数の報告としてしか現れない点です。

**この結果から言えることと、言えないこと**: 「並列開発で変更される範囲の大半は、AELの検査が追うべき境界をまたがない」という事実は積み上がっています。一方で、**「AELが役に立っていない」はまだ言えません**。16件すべてが clean であることは、検査が動いている証拠であって、検査が必要なかった証拠ではありません。

AELが**実際に**警告を捕まえた実例として、記録されているのは§他セッションのテーマへの適用（実測）最初の2件（#8829・#8827）の3件（`core/generation`・`core/identity` のパッケージコメントなし、`plugins/reference-cognition-choice` のテストファイルなし）です。いずれもPR #8805が解消した既知の負債で、テーマ固有の新しい警告ではありませんでした。

`AEL_FORBIDDEN_DEPENDENCY`・`AEL_PACKAGE_NOT_IN_COMPONENT` は能力として実装・fixture・README駆動BDDで固定されていますが、本番ブランチでの検出事例はまだありません。両方を区別して書いています。

**方法の注意**: base/headの宣言は**現在のmainの宣言を使います**。古いbranchが持ち込んだ宣言は、後から追加した項目（`reason`等）を持たず、未知の項目として拒否されます。「そのbranchの宣言」ではなく「現在の宣言で測る」ことが、並列開発の比較に要るものです。

### AELが観測できない制約の実例（#8529）

#8529は「内部実装を成果物の部品へ移す」変更である。AELの import 解析では、`internal/settingmaint/message_text.go`・`message_text_save.go`のimportはbase/headで同一（`fmt`・`tei/internal/core`・`tei/internal/messagedecl`）であり、import辺の変化は0件だった。制約として重要なのは、同じ2ファイルのdoc commentが「読み側は `internal/messageresolve`」から「読み側は `tools/reference-first-web-target/messageresolve`」へ書き換わった点である。AELはimport・記号・構成・規約を読み、コメントを読まないので、この責務境界の変化は検出しない。

- 実例: `internal/settingmaint/message_text.go` のdoc commentが`tools/reference-first-web-target/messageresolve`を指す（PR #8529の差分）。
- 反例（AELが観測するもの）: 同じPRの`tools/reference-first-web-target/` 15ファイルと`internal/settingmaint/` 3ファイルの移動そのものは、`packages`総数の変化としてAELに現れる。domain→toolingへのimport辺が新たに生じた場合は`AEL_FORBIDDEN_DEPENDENCY`で捕捉する（今回は発生していない）。

判断: この制約はAELの新しい規則種別（コメント参照の検査）で扱わない。コメントの整合は既存の文書検査（`tools/repository-plan-check`）とREADME駆動BDDが持ち、AELはGoの構造に徹する。AELを巨大な開発管理システムへ膨らませないための方針である。

### 既存機構との相互関係（2026-12-16整理）

AELを他の機構と混同しないため、何がどの対象を扱うかを整理した。いずれも main の実物を読んで確認した。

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

### TEIの標準構造との整合性（なぜWorkspaceのDSLにしないか）

AELの宣言はWorkspaceのDSL（`*.tei.md`のData/Function/Business）では表現していません。対象が違うからです。Workspaceは**生成される業務システム**の意味を記述し、`tei validate`や`tei view`はそのWorkspaceを読みます。AELは**TEI自身のリポジトリ**のGoパッケージとその依存を記述し、`go/build`と`go/parser`でソースを読みます。

二つを同じ構造に押し込むと、業務のDataに関係のない「構成単位」を持ち込むことになります。`tei source-index`がWorkspaceの管理Sourceを扱うように、AELはリポジトリのGoソースを扱う。責務の違いは設計記録の「既存機構との相互関係」の表に整理済みで、AELは独立した巨大管理基盤ではなく、healthスクリプトの一手順として既存機構に接続しています。

Pluginや外部HarnessからAELを呼ぶ経路は、CLI（`tei ael check`）が入口です。宣言形式はJSONのままにして、AEL自身を読み書きする実装をGoに閉じています。業務システムの知識をAELで表現したい要求が出たときは、その知識はWorkspaceの側に属するもので、AELの規則種別を増やすべきではありません。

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

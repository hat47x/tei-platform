# リポジトリ検査と共通部品

リポジトリ全体の構成・依存・索引を検査する道具と、複数ツールが共有する部品。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`internal/`](../internal/) | 複数のツールから使う共通処理 |
| [`repository-architecture-check/`](../repository-architecture-check/) | パッケージ構成と依存境界の検査。追跡されるビルド成果物、リポジトリ直下の追跡パス（宣言した一覧だけを許す）、workflowと`repository-health-check.sh`が名前で指す`plan/fixtures/`のファイルの存在、workflowの`paths:`フィルタが1件以上の追跡ファイルに一致することも検査する |
| [`repository-dependency-report/`](../repository-dependency-report/) | Goの直接依存関係の一覧作成 |
| [`repository-module-scope/`](../repository-module-scope/) | 入れ子Go moduleの検出と検査対象の明示。`go test ./...`が入れ子moduleへ届かないため、宣言の無いmoduleと宣言だけ残った古いmoduleを落とし、宣言されたmoduleを実際に検証する。除外には理由を要求し、既知の失敗は試験名と理由を要求する（#4612） |
| [`repository-plan-check/`](../repository-plan-check/) | ADR・Issueの番号や要求と検証表の対応確認、ADR索引とADRファイルの一致・状態の確認（#2343） |
| [`readme-bdd/`](../readme-bdd/) | READMEの「振る舞い仕様」節にある業務上の制約と実行可能な例を、独立Expectedと照合する読み取り専用検査。例はシェルを介さず実行し、READMEを書き換えない。解析失敗・期待の欠落・節外ブロック・未実行をPASSにしない（[README駆動BDD](../../docs/readme-driven-bdd.md)） |
| [`reference-worktree-inventory/`](../reference-worktree-inventory/) | 登録済みworktreeの一覧を、未コミット変更・base branchへの到達・固有commit数とともに読み取り専用で示す。片付けてよいworktree（cleanかつ全commitがbaseにある）と、残すべき理由を1行ずつ出す。削除・pruneは一切行わない |
| [`reference-workspace-layout/`](../reference-workspace-layout/) | ワークスペース直下（リポジトリの親）の全エントリを、Gitの実体で分類する: 登録worktree・同一リポジトリのclone・別リポジトリ・Git管理外のscratch・ばらけたファイル。名前では区別できない置き場を、開かずに判別できるようにする（`-strict` で規則違反を exit 1） |
| [`repository-workflow-inventory/`](../repository-workflow-inventory/) | `.github/workflows/README.md` をワークフローファイルから生成し、コミット済みの内容と照合する。索引は置いたその日に2回ずれている（1本追加と契機変更）ので、「ファイル名が載っているか」ではなく**生成物と全体を突き合わせる**（`-check` で exit 1） |
| [`reference-syntax-reference/`](../reference-syntax-reference/) | `internal/syntax/parser.go` の `topLevelDeclarations`（宣言の語と置き場所の正本）から `docs/syntax-reference.md` を生成する。文書と表の一致を `go test` で検査し、`-check` は生成物が古ければ exit 1。新しい CLI コマンドは足さない（#4169）。 |
| [`repository-ci-selection/`](../repository-ci-selection/) | ワークフローの `-run` が**何を選んでいるか**を、リポジトリの試験名の目録に対して式を評価して `testdata/ci-selection-catalog.json` へ書き出す。選択が空振りしている `-run` を要約で示す。ワークフローは編集しない（`-run` を単一源から生成する #8515 の下地） |
| [`reference-declared-mechanism-wiring/`](../reference-declared-mechanism-wiring/) | `cmd/` から始まる呼出しの連鎖を関数単位のAST呼出しグラフで辿り、`internal/` のexported関数のうち到達しないものを一覧にする。**「呼出し元0件」は「未接続」ではない**——新しい入口が足されて旧名を同一パッケージ内から非修飾で呼ぶ形の配線は、名前で数える方法では0件のままになる（`RunPlanBound`）。到達する側は信頼でき、到達しない側はインターフェース経由・callback・reflectionを追わないため候補一覧である。既知の10事例を独立Expectedとして固定する |
| [`reference-adr-index-check/`](../reference-adr-index-check/) | `plan/adr/README.md`の索引と`plan/adr/0*.md`の対応を単体で検査する。各ファイルが一度だけ載り、リンク先が実在し、索引の状態がファイルの状態行と一致することを確かめる。索引は文書であり、この検査は記録との対応だけを守る（#2343） |
| [`doc-reference-probe/`](../doc-reference-probe/) | 文書中の明示パス参照と暗黙候補を調べる任意実行の限定試作（#2309） |
| [`repository-node-tests/`](../repository-node-tests/) | どのworkflowからも実行されなかったNode.js試験5ファイルをgo testから実行する（#2346） |
| [`check-public-boundary/`](../check-public-boundary/) | 追跡ファイルに、非公開資料の名前・所在のマーカーが入っていないかを検査する（#2342 / #2436） |
| [`repositoryqualification/`](../repositoryqualification/) | リポジトリ検証条件の共通処理 |
| [`reference-ai-tuning-observation/`](../reference-ai-tuning-observation/) | AI性能チューニング用の設計/観測/統計/Provider/開示/受領の**合成入力のみ**を照合する試験用Consumer。実Provider/業務意味/実性能は未証明（#3271/#3262、設計文書 §9〜10）。 |
| [`reference-browse-read/`](../reference-browse-read/) | 一つのbrowse Patternを、Environment束縛を経て、明示確認した使い捨てPostgreSQLの読取専用トランザクションで実行し、Function Data ContextをJSONで返す参照入口（`tei` CLIではない）。束縛はhost申告、被覆は常に`unestablished`、RLS・マスクされたNULLは判別不能のまま。実PG試験は`TEI_BROWSE_READ_PG_*`が揃ったときだけ実行し、未設定はNOT RUN（[#2586](https://github.com/hat47x/tei-platform/issues/2586)） |
| [`reference-browse-read-dom/`](../reference-browse-read-dom/) | `tei view -environment -format html` が返す一覧ページを、実ブラウザで開いてDOMを観測するCI用Adapter。端末幅・文書幅・表のスクロール・被覆の表示・尋ねなかった規則・行の業務キーと答えをJSONで返す。**製品の実行経路ではなく、サーバも認証も扱わない。** ブラウザや `playwright-core` が無ければエラーで終わり、空の結果を合格に見せない（[#7035](https://github.com/hat47x/tei-platform/issues/7035)） |
| [`reference-studio-digest-dom/`](../reference-studio-digest-dom/) | Studio renderer（`cmd/tei-studio/assets/main.js`）の save_collection digest レーンを実ブラウザで駆動し、結果段落が宣言された業務の答え（`conflict`）を表示することをDOMで観測する（#8364 D5のStudio renderer側。生成画面側は#8759）。`cmd/tei-studio/assets`をHTTP配信し`/wails/runtime.js`をスタブbridgeで置換。**Hostではなく権限を与えない。** `TEI_PLAYWRIGHT_ROOT`・`TEI_TEST_BROWSER`が揃うときだけ実行、未設定はSKIP |
| [`reference-cli-trace-benchmark/`](../reference-cli-trace-benchmark/) | 合成Workspaceによるtraceの処理段別の時間・メモリ計測と出力不変の確認 |
| [`reference-mcp-readonly-adapter/`](../reference-mcp-readonly-adapter/) | 既存の読み取り操作（model catalog・inspect・trace・validate）をMCPのtoolとして公開する参照Adapter。Workspaceは起動時に固定し、CLIと同じ `internal/operations` を呼ぶ（#3400） |
| [`reference-dialogue-ui/`](../reference-dialogue-ui/) | 操作契約から導出した材料だけで自然言語入口が組めることを確かめる参照実装。Data・スロット・促し文を持たず、索引の句へ完全一致で照合して会話状態を進め、操作は実行しない（[設計](../../plan/design/OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md)） |
| [`reference-lsp-readonly-adapter/`](../reference-lsp-readonly-adapter/) | 既存の読み取り操作（validate・Source Index・inspect・catalog）をLSP（stdio、`Content-Length` フレーミング）として公開する最小の参照Adapter。Workspaceは起動時に固定し、診断・definition・references・documentSymbol・hover・補完（宣言済みIDの接頭辞一致のみ）を返す。`positionEncoding: "utf-8"`を宣言する（#3400、[設計](../../plan/design/EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md)） |
| [`reference-change-packet/`](../reference-change-packet/) | 変更範囲・危険度・検証・停止条件をJSONで宣言し、範囲確認と検証実行・証拠記録を行う参照（#2017） |
| [`reference-okf-k1/`](../reference-okf-k1/) | OKF v0.2のK1合成Bundle(`testdata/okf-k1-v02/`)を、固定した上流Reference Readerと実SHO G1b CLIで読むtest-onlyの限定Witness。製品Reader・F0全適合・Owner受理ではない（[#4143](https://github.com/hat47x/tei-platform/issues/4143)） |
| [`reference-tei-md-p1b-check/`](../reference-tei-md-p1b-check/) | `*.tei.md` ドメイン図表サンプルのP1-B read-only受入条件（B-1〜B-5）を機械確認する参照。宣言Source Root外にあること、Markdown保全、図表Subjectと意味Sourceの対応、Raw Draft境界、合成draft宣言を見る。実Source消費・Meaning受理・Build資格・Host Grantは証明しない（[設計§2.2](../../plan/design/TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_IMPLEMENTATION_GUIDE_2026-11.md)） |
| [`reference-generator-selection/`](../reference-generator-selection/) | 受理済み契約に対する生成器候補を固定fixtureで比較し、source/binary digest、実行言語・runtime、Go/Java/WASM/WASIのsource path非依存な反復build一致、case実行のexit/stderr digestと結果をreceiptへ残す参照。Go・Python・JavaScript・Java・WASM・WASI、long-running候補、registryの版・置換・失効も確認する（#2016 / #2077） |
| [`reference-generator-attestation/`](../reference-generator-attestation/) | 選抜receiptから候補のcanonical statementを作り、ssh-keygenの署名で改変を検出する参照。署名者のAuthority・trust rootは検証しない（#2016） |
| [`reference-generator-artifact-store/`](../reference-generator-artifact-store/) | 選抜receiptのGo/Java/WASM/WASI候補source/binaryとPython/JavaScript候補sourceをsource digestでcontent-addressedに保存・取得し、再計算digestで改変を拒否し、receipt/listで言語を返す参照。明示keep setによるlist/prune、成功pruneのhash-chain audit log、ssh-keygenで署名できるaudit checkpointと、署名・store一致を併せて検証するcheckpoint再検証も持つ（#2016） |
| [`reference-generator-context/`](../reference-generator-context/) | 受理済み契約・fixture・Workspace revisionから、生成モデル向けの上限付き文脈を作る参照（#2016 / #2021） |
| [`reference-generator-revocation-review/`](../reference-generator-revocation-review/) | 生成器registryの失効と、registry編集とは別の承認recordの対象一致を検査する参照。承認者のAuthority・trustは検証しない（#2076） |
| [`reference-generator-extension-points/`](../reference-generator-extension-points/) | 生成器が宣言した拡張点に案件側のコードを生成物の外から結び付け、契約変更・再生成での保持・拡張点外の直接編集・業務結果の差を検査する参照（#2090） |
| [`reference-derived-name-check/`](../reference-derived-name-check/) | 要素の名前と、生成器・Providerが作る派生名の衝突、予約語、最大長、使用できない文字を、層ごとの宣言された規則で定義の受理前に検査する参照。規則は参照用の宣言で、実在のProviderや生成器の規則とは未接続（#2094） |
| [`reference-semantic-domain-coverage/`](../reference-semantic-domain-coverage/) | 意味の定義と要素の対応を、受理済み定義だけを根拠に検査する参照。複数一致（一本道の破れ）、未記入の要素、What/Whyの欠落を一覧する（#2095） |
| [`reference-target-profile/`](../reference-target-profile/) | 同じ契約・fixture・候補を複数のTarget Profileで実行し、宣言と実行結果、case別出力の意味一致、oneshot/long-running/batch process model、stdout/stderr/exit-codeの観測、filesystem artifactのreplace/in-place/rolling配備、sqlite artifactの保存・rollback、slot/history指定のrollback、historyの検証・保持件数によるprune、署名済みapprovalによる削除承認、そのhash-chain auditとaudit checkpointを記録する参照（#2019） |
| [`reference-temporal-derivation/`](../reference-temporal-derivation/) | 業務有効時点・記録時点・規則版・評価時点・確定保存値を区別し、過去再計算を historical-replay / what-if / current-computation / confirmed-fact-read としてラベルする参照。過去価格や当時の規則版が無ければ未確認とし、確定保存値を書き換えない（#1727） |
| [`reference-derived-field-projection/`](../reference-derived-field-projection/) | 導出項目の意味状態（宣言・未保存Preview・実行時導出・確定保存）を表示先へ渡し、導出値への直接書込をAction／保存境界でも拒否する参照。古い表示値を確定値として返さない（#1707） |
| [`reference-productivity-benchmark/`](../reference-productivity-benchmark/) | 4タスクの計画とrunのcoverageを検証し、3方法×3回の中央値と範囲を集計する参照（#2018） |
| [`reference-tenant-isolation/`](../reference-tenant-isolation/) | SaaS向けに、テナントrootの閉じ込めと越境拒否を提供する基盤pluginの参照（#2020） |
| [`reference-audit-log/`](../reference-audit-log/) | 追記専用のhash chain、改ざん検出、pinned headによる末尾削除検出を提供する監査ログ基盤pluginの参照（#2020） |
| [`reference-ai-write-window/`](../reference-ai-write-window/) | Pluginが宣言した書込み窓にAIの編集が収まっているかを検査し、窓の外の変更を受理前に拒否する参照。未解決と確認済み違反、Target別の可用性、全体生成の境界を分ける（#2092） |
| [`reference-authentication/`](../reference-authentication/) | credentialを発行せず、principalとtenantの認証境界を検証する基盤pluginの参照（#2020） |
| [`reference-tei-eki-contract/`](../reference-tei-eki-contract/) | TEI Job/Flow設計からEKIのOpenAPI形状へ写すときの意味の欠落を、固定snapshotとの比較で検出する試験専用の参照（実Provider連携ではない） |
| [`reference-external-role-dispatcher/`](../reference-external-role-dispatcher/) | GitHub Issue/PRを介する異種AI協調で、ロール別の作業取得・モデル選択・排他lease・失敗時のエスカレーション・レビュー依頼を一つのCLIで確認する参照（DSH adapterはdry-run既定、ghはdry-runで変更を回避）（#4218） |
| [`reference-pr-duplicate-scan/`](../reference-pr-duplicate-scan/) | 開いている PR のファイル集合の重なりを機械的に見る補助。同じ目的の PR が複数開いたまま両方統合される形（#6358・#6366）を、PR を作る前・統合する前に止める（ネットワークと認証済み `gh` が要るため CI では動かさない） |
| [`reference-cache-full-vs-incremental-verification/`](../reference-cache-full-vs-incremental-verification/) | キャッシュ・増分処理がフル処理と同じ結果を出すかを読み取り専用で比較する参照。食い違う入力・依存・キャッシュ項目・artifactを診断として特定し、キャッシュ再利用による偽陽性を検出する（#4219） |
| [`reference-cache-invalidation/`](../reference-cache-invalidation/) | 依存に基づくキャッシュ無効化の参照実装（#4219。フル処理と増分処理の一致を診断で確かめる） |
| [`reference-build-catalog-authoring/`](../reference-build-catalog-authoring/) | builder catalogを能力宣言から組み立てる参照。artifactのdigestは実ファイルから計算し、宣言にdigestを書くことと`-root`の外を指すことを拒否する。製品のファイル形式を変えずにcatalogを用意する手段（#2831 SB-C0 §4.32） |
| [`reference-application-binary/`](../reference-application-binary/) | TEIワークスペースから実行可能なGoコードを生成し、外部TEI runtime・動的Pluginなしの単一バイナリとして配布する参照。`databases/`のMigrationを抽出して`migrations.go`を生成し起動時に適用する。P0-A段階別縦断（Parse/Model/Generate/Build）を独立期待値で照合する。`-function`モードはbrowse Pattern 1つをSourceのQueryから生成する（[README](../reference-application-binary/README.md)）。旧モードのQuery・Command・Validationは固定内容でSourceに依存しない。実行の実Provider適合・Owner意味受理・Host Grantは未証明（[P0-A判定記録](../../plan/gate/P0A_VERTICAL_LOWERING_EVIDENCE_2026-11.md)） |
| [`reference-offline-storage/`](../reference-offline-storage/) | 個人向けに、root内へ閉じたローカル保存を提供する基盤pluginの参照（#2020） |
| [`reference-export-package/`](../reference-export-package/) | SIer向けに、manifestとdigest付きの配布zipを作る基盤pluginの参照（#2020） |
| [`reference-delivery-profile/`](../reference-delivery-profile/) | 提供形態ごとにpluginを選択し、必須能力が揃っているかを検証する参照（#2020） |
| [`reference-delivery-bundle/`](../reference-delivery-bundle/) | 解決済みprofileとplugin descriptorをzip化し、digest・detached signature・merge/fresh install・activate/rollback・health/start/graceful stop/restart/reconcile/superviseを提供する参照（#2020） |
| [`reference-change-assurance/`](../reference-change-assurance/) | 変更に応じて、過去の検証結果が現在も同じ主張を裏付け得る範囲を、合成データで示す読取り専用の参照（#1445） |
| [`reference-subproject-impact/`](../reference-subproject-impact/) | 確定した二つのコミットの実差分から、プラグイン追加時に既存コアを何か所変更したかを測る参照（#1251） |
| [`reference-studio-host-boundary/`](../reference-studio-host-boundary/) | TEI StudioのWeb接続・失効・要求スコープと、DesktopのDraft・private-resource境界を確認する独立回帰（#1824） |
| [`reference-studio-host-qualification/`](../reference-studio-host-qualification/) | TEI StudioでCLI・Go共通操作・Host結果の意味を比較する検査（#1824） |
| [`reference-studio-static-composition/`](../reference-studio-static-composition/) | TEI Studioの静的合成の最小参照実装（#1824） |
| [`reference-studio-part-generator/`](../reference-studio-part-generator/) | Studioの読取り専用Inspector reader一つを、契約Sourceから既存の決定論transform実行機構で生成する`tei self-build`用child。生成物は実Wails Desktopへ収録され、使用を独立に観測する。Stage1のTEI実プロセスによるStage2再生成の観測手順を含む（#1824・#2831） |
| [`reference-rule-go-generator/`](../reference-rule-go-generator/) | 生成入力（`goemit.Input`）の規則をgoemitでGoへ下ろし、生成したか拒否したかを受領記録に書く生成器。TEIの各Stageが `tei self-build` で構築・起動する（[#2831](https://github.com/hat47x/tei-platform/issues/2831) M3） |
| [`reference-rule-c-generator/`](../reference-rule-c-generator/) | 生成入力（`cemit.Input`）の規則をcemitでC99へ下ろし、生成したファイルをディスクに書き、生成したか拒否したかを受領記録に書く生成器。Goの実行できない対象（マイクロコントローラ・RTOS・ゲートウェイ）向けの第二の実現方式。設計は[制約環境向けコード生成](../../plan/design/CONSTRAINED_TARGET_CODE_GENERATION_2026-12.md) |
| [`reference-rule-shape-stage-reentry/`](../reference-rule-shape-stage-reentry/) | 規則形のTEI定義を一語変え、Stage1→Stage2の各TEIが再生成と生成器の構築・実行を行い、判定が手書きの期待どおりに入れ替わることを確かめる観測（[#2831](https://github.com/hat47x/tei-platform/issues/2831) M3） |
| [`reference-studio-plugin-inventory/`](../reference-studio-plugin-inventory/) | Studioのプラグインについて、導入・有効・権限・版対応・提供元・読取り可否を別の値として整理し、未完了の走査や過去の件数を現在の0件・確認済みにせず、無効プラグインを起動せずに診断する参照（#2045） |
| [`reference-studio-plugin-disable/`](../reference-studio-plugin-disable/) | Studioのプラグインの無効化・削除・再有効化について、必須依存の追加候補、明示確定、設定版・宣言・ソース指紋・権限の再検査、設定更新と拡張起動の分離、設計ソースのバイト保持を判定する参照（#2046） |
| [`reference-studio-plugin-data-lifecycle/`](../reference-studio-plugin-data-lifecycle/) | Studioの生ソース保存と明示的なデータ削除について、プラグイン不在でも保存できること、受理・実行との分離、外部編集との競合、プラグイン削除とデータ削除の区別、共有・不明領域の扱い、保持不能時の全体拒否、変換規則の適用を判定する参照（#2047） |
| [`reference-derivation-disclosure/`](../reference-derivation-disclosure/) | 導出結果の開示境界を、既存`security.authorize`へ判断を委譲して判定する読取り専用の合成参照（#1693） |
| [`reference-er-table-crossview/`](../reference-er-table-crossview/) | 論理ERと物理表を相互参照する二つの読取り専用の表示を、一つの成果物へ出力する参照（#1126） |
| [`reference-project-advice-lit/`](../reference-project-advice-lit/) | 案件専用のGo補助プラグインとWeb標準/Litを組み合わせた、最小の縦断参照（#951 / #997） |

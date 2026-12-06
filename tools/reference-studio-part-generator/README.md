# Studioの部品一つを、TEIのSourceから生成する

[#1824](https://github.com/hat47x/tei-platform/issues/1824)と[#2831](https://github.com/hat47x/tei-platform/issues/2831)の接続点です。TEI Studio Workbenchの**読取り専用Inspector reader**（`readInspection`）一つを、契約Sourceから既存の決定論transform実行機構で生成し、実Wails Desktopに収録して、使われたことを独立に観測します。

Studio全体の生成、新しいGenerator基盤、Plugin解決、Hostの追加ではありません。transformの演算も増やしていません。

## 何が正本で、何が派生か

| 役割 | ファイル | 性質 |
| --- | --- | --- |
| 契約Source | [`inspection-reader.contract.json`](../../reference/tei-studio-workbench/inspection-reader.contract.json) | **正本**。`InspectSubject`応答のどの項目を読み、何を拒否し、何を投影するか |
| Generator Source | [`builder-sources/inspection-reader-v1.transform.json`](../../reference/tei-studio-workbench/builder-sources/inspection-reader-v1.transform.json) | **正本**。`deterministic-transform-v1`のTEI管理下IR |
| 実行機構 | `internal/plugin/transform` | 既存。このtoolは呼ぶだけ |
| 生成部品 | [`inspection-reader.generated.ts`](../../reference/tei-studio-workbench/inspection-reader.generated.ts) | **派生**。手で編集しない |
| 埋込みbundle | `cmd/tei-studio/assets/workbench/main.js` | **派生**。esbuildの出力 |

手書きの`readInspection`は`presentation.ts`から削除しました。`presentation.ts`は生成部品を再exportするだけで、`main.ts`は変更していません（固定pinの対象のまま）。変更は契約Sourceに対して行い、再生成します。

生成前の手書き実装は[`testdata/inspection-reader.seed-oracle.ts`](../../reference/tei-studio-workbench/testdata/inspection-reader.seed-oracle.ts)に**試験専用の比較対象**として残しています。Workbenchからimportされず、bundleにも入りません（埋込みbundleの試験が確認します）。

契約Sourceは`InspectSubject`の二つ目の定義ではありません。`TestContractNamesWhatTheRealOperationReturns`が、契約の名指す項目を実際の`operations.InspectSubject`・`operations.CatalogWorkspace`の応答（`reference/workspace`）と照合します。

## 再生成

```bash
rm reference/tei-studio-workbench/inspection-reader.generated.ts
go run ./tools/reference-studio-part-generator \
  -transform reference/tei-studio-workbench/builder-sources/inspection-reader-v1.transform.json \
  -contract reference/tei-studio-workbench/inspection-reader.contract.json \
  -artifact-out reference/tei-studio-workbench/inspection-reader.generated.ts
```

出力先が既に存在すれば書きません（古い部品が今回の出力として残るのを避けるため）。その後、`reference/tei-studio-workbench`で`npm ci && npm test && npm run typecheck && npm run build`を実行し、`dist/`の4ファイルを`cmd/tei-studio/assets/workbench/`へ写します。この写しは[embed CI](../../.github/workflows/tei-studio-workbench-embed-ci.yml)がbyte比較します。

stdoutは1件のJSONです。`tei self-build`のchild文法（`-artifact-out`・`-state`・`artifactDigest`・`stateDir`）を満たします。

| 欄 | 意味 |
| --- | --- |
| `artifactDigest` | このプロセスが書いたbyteのdigest |
| `transformBytesDigest` / `transformSourceFingerprint` | 読んだGenerator Sourceのbyteと、正規化した同一性 |
| `contractBytesDigest` | 読んだ契約Sourceのbyte |
| `contractCanonicalDigest` | 契約の正規形のdigest。**生成部品が自分の来歴として持つ値**で、transformとは独立に計算する |
| `engine` | 実行機構のpackage・profile・Go版・target |

## 入力の受理

transform IRには文字列をエスケープする演算がありません。そのためこのtoolは、契約Sourceの文字列と項目名を`[A-Za-z0-9_.:-]+`に限って受理します（引用符の外へ出られない値だけ）。これはこの生成器の入力受理であり、汎用のSource言語ではありません。対象ID（`part.id`）と`formatVersion`はGenerator Source側のassertionが照合します。

## 区別して確かめること

| 問い | どこが確かめるか | 何に対して |
| --- | --- | --- |
| 生成器が正しいSourceを消費したか | `TestCommittedPartIsTheCurrentGeneration` | コミット済み部品 ＝ 今の契約とGenerator Sourceからの生成結果（byte） |
| Source Revisionの変更 | `TestSourceRevisionChangesPartAndIdentity`、Nodeの`the part names the contract Source that is on disk now` | 契約を変えると部品も来歴digestも変わる。整形だけなら変わらない |
| 対象IDの不一致・不正な入力 | `TestRejectedSources`（10件） | 別の`part.id`、欠けた項目、引用符を破る値、重複キーなどを部品なしで拒否 |
| 生成前後で振る舞いが同じか | `inspection-reader.generated.test.mjs`（16行） | 手書きのStage0実装と生成部品を同じ入力で比較し、期待値は別に手で書く |
| 実Buildへの収録 | `cmd/tei-studio`の`TestEmbeddedWorkbenchCarriesTheCurrentGeneratedInspectionReader` | `//go:embed`された**実byte**を読む。未収録・古い契約からの部品・二重実装で失敗 |
| 実際に使われたか | `cmd/tei-studio/test/desktop_webview_smoke.py` | 実WebView2で、部品が投影を受理したときだけ残す記録（`data-tei-inspection-reader`）を読み、契約から再計算したdigestと照合。二回目のInspectで回数が増えることも確認 |

**収録と使用は別の観測です。** 前者はGo試験、後者は実WebViewでしか確かめられません。生成部品は投影を**受理したときだけ**`document.documentElement.dataset`へ契約digestと回数を書きます。画面表示は変えていません。

## Stage0・Stage1・Stage2

| 段 | 到達条件 | この変更での状態 |
| --- | --- | --- |
| Stage0 | 既存の手書きGo/JS/WailsでStudioをビルド・起動 | 既存（変更なし。Bridge・Host・`main.ts`・Graph・Command・Editorは手書きのまま） |
| Stage1 | TEIのSourceから生成した部品が実Desktop成果物に入り、使われる | 成立（上表） |
| Stage2 | **Stage1で構築されたTEIの実プロセス**が次段のBuildへ再入場し、同じGenerator Sourceと固定入力から同じ部品を再生成する | [`stage_reentry.py`](stage_reentry.py)で観測 |

```bash
python3 tools/reference-studio-part-generator/stage_reentry.py --self-test
python3 tools/reference-studio-part-generator/stage_reentry.py \
  --repo . --supply "$(go env GOMODCACHE)/cache/download" --work /tmp/studio-part-reentry
```

各段のGo buildと部品生成は、すべて`tei self-build -child ... -artifact ...`で**TEIのバイナリが起動**します。スクリプトはStage0のseedを作り、TEIを起動し、TEIが記録した起動主体・被起動主体・成果物を突き合わせるだけです。判定は次を別々に出し、全部が真のときだけ`reentryObserved`になります。

| 判定 | 意味 |
| --- | --- |
| `stage1TeiArtifactIsStage2Invoker` | Stage2の全工程を起動したのがStage1の生成物そのもの |
| `stage2PartMadeByStage2RebuiltGenerator` | Stage2の部品は、Stage2が再構築した生成器が作った |
| `partsEqual` / `stage2PartIsTheCommittedPart` | 二段の部品が一致し、Workbenchが使っているコミット済み部品とも一致 |
| `generatorsEqual` / `teiArtifactsEqual` | 生成器とTEIの再構築も一致 |
| `everyStepCompletedAndCrossChecked` | childの申告とディスクの実byteが一致 |

**同じbyteが二回できただけでは再入場としません。** `--self-test`が、Stage0のTEIが二回作った場合・Stage2が再構築していない生成器を使った場合・別の部品を再生成した場合・申告とディスクが違う場合を、いずれも不成立と判定することを確かめます。

実測は[証拠記録](../../plan/evidence/TEI_STUDIO_SELF_BUILD_S1_INSPECTION_READER_2026-11-13.md)にあります。

### 生成ReaderからWorkbench Bundleを作る（Stage1・Stage2）

`--bundle-reader`を指定すると、各段のTEIが実際に起動したReader生成器の出力を、既存のNode/esbuild子プロセスに渡します。出力は各段に固有の`workbench.generated.js`です。生成したPart、Node実行ファイル、Bundle生成元のスクリプト、生成Bundleそれぞれのダイジェストを記録し、Reader契約がBundleに含まれていることと、Stage1とStage2の成果物が一致することを照合します。

```bash
# Workbenchの依存関係とGo module供給を準備した独立した作業領域で実行
(cd reference/tei-studio-workbench && npm ci)
go mod download
python3 -B tools/reference-studio-part-generator/stage_reentry.py \
  --repo . --supply "$(go env GOMODCACHE)/cache/download" \
  --work /tmp/tei-studio-reader-bundle-attempt --bundle-reader
```

ここで成立するのは**Stage1とStage2が実際にNode/esbuildを起動し、生成ReaderからBundleを作ったこと**までです。通常の`--bundle-reader`はDesktopを構築しません。実Windows Desktopの新Bundle収録・実使用には、次項の明示的な`--stage-desktop-bundle --desktop-smoke`と変更後Data Workspaceが必要です。

### Data変更後の新Bundleを埋め込むStage2 Windows Desktop

通常の`--desktop-smoke`はコミット済みのWorkbench Bundleを読む経路です。これとは**別の受入**として、`--stage-desktop-bundle`は`tei.authoring/v1`の変更後Dataから生成したReaderをNode/esbuildへ渡し、各Stage専用の隔離Git worktree内の`cmd/tei-studio/assets/workbench/main.js`に新Bundleを配置してから、各段のTEIにWails Desktopを構築させます。元のcheckoutを上書きせず、worktreeの変更対象はBundleファイル一つだけです。

Windowsで、必要なGo moduleの供給とWorkbenchの`npm ci`を準備したうえで、変更後DataのWorkspaceを指定して実行します。例えば`studio.inspection_response`の`snapshotFingerprint`を文字列の必須項目にしたSourceを用意した場合です。

```powershell
python -B tools/reference-studio-part-generator/stage_reentry.py `
  --repo . --supply "$((go env GOMODCACHE).Trim())\cache\download" `
  --work "$env:RUNNER_TEMP\tei-studio-changed-desktop-attempt" `
  --authoring-root "$env:RUNNER_TEMP\tei-studio-changed-data" `
  --authoring-data studio.inspection_response `
  --stage-desktop-bundle --desktop-smoke
```

このモードでは、**変更後Partの旧契約との差異、Source内容の前後一致、両段の実Node/esbuild起動、Stage専用Wails入力のdigest、Stage2 exeへの新Bundle収録、旧Bundleの非収録、別WebView2プロセスでの初回Inspect・Graph操作後のReader使用増加**をそれぞれ照合します。対象HEADも両段で同一に固定し、条件が欠ければ`reentryObserved`を成立させません。Windowsの実CIは[Stage Reader Bundle再入](../../.github/workflows/tei-studio-stage-reader-bundle-ci.yml)が所有します。

**表示の受入は別です。** 通常の`--stage-desktop-bundle --desktop-smoke`では、Reader契約の非表示digestと呼出回数までを確認し、Inspector本文の変化は主張しません。変更前の`tei.authoring/v1` Data Workspaceを`--visible-before-root`で追加指定すると、**同じStage2 Wails実行ファイル・WebView2セッション**で変更前後の二つのWorkspaceを選択し、実Hostの`InspectSubject`が返す`studio.inspection_response`のCanonicalを読みます。実画面の読取り専用Inspector本文で`snapshotFingerprint.required`が`false→true`に変わったことを、独立した期待値で照合します。隠しdigestだけ、同じ本文、旧Reader、異なるWorkspace、Sourceの途中変更では成功にしません。

```powershell
# --authoring-root は変更後（required: yes）、こちらは変更前（required: no）
python -B tools/reference-studio-part-generator/stage_reentry.py `
  --repo . --supply "$((go env GOMODCACHE).Trim())\cache\download" `
  --work "$env:RUNNER_TEMP\tei-studio-visible-attempt" `
  --authoring-root "$env:RUNNER_TEMP\tei-studio-changed-data" `
  --authoring-data studio.inspection_response `
  --visible-before-root "$env:RUNNER_TEMP\tei-studio-before-data" `
  --stage-desktop-bundle --desktop-smoke
```

ここで検証するのは、あらかじめ用意した二つのSourceを**実Studioが読み分け、画面に反映すること**です。同じStudio上で編集して保存したわけではありません。

**外部で用意した変更後Workspaceを使う上記の例は、読取りと生成を検証します。** Sourceは外部に用意した変更後のテスト用Workspaceであり、Studio Editorによる保存・再読込、Ownerの業務意味受理、正式Build Intentによる完全な依存閉包・Builder適格性、納品物の実行認可は別の受入事項です。既存のWails HostやGenerator、DSLは追加していません。

製品Studioの一セル保存から試す場合は、WebView2で保存した試験が出す記録を `--saved-source-receipt` で渡します。試験は選択したSourceの指紋、保存後にStudioが読み戻したInspection Snapshot、保存前後で同じだったWorkspaceマニフェストの指紋を受け渡します。各段の生成器は、生成に使うLoadとSource IndexからSnapshotを導き、そのLoadが読んだマニフェストとともに照合してからReaderを書きます。保存したセルのファイルが同じでも、別の管理対象Sourceやマニフェストの変更を検出するとReaderの生成を拒否します。全ファイルの開始前後の指紋は、試行中の変化を検出する別の検査です。

### Stage2でStudio Desktopそのものを構築し、新しいプロセスとして使う（Windows）

```powershell
python -B tools/reference-studio-part-generator/stage_reentry.py `
  --repo . --supply "$(go env GOMODCACHE)\cache\download" --work <新しいディレクトリ> --desktop-smoke
```

`--studio-desktop`を付けると、各段のTEIが同じGo build childで**nested moduleの`cmd/tei-studio`（Wails Desktop）**も構築します。`--desktop-smoke`はさらに、**Stage2で構築されたDesktop実行ファイル**を既存の`desktop_webview_smoke.py`で新しいプロセスとして起動し、実WebView2で生成Inspector readerが初回InspectからGraph選択後にかけて繰り返し使われたことを確かめます。WindowsではWails DesktopがCGOなしで構築できるため、どちらもWindows専用です。

追加の判定です。

| 判定 | 意味 |
| --- | --- |
| `studioDesktopsEqual` | Stage1とStage2のDesktop実行ファイルが一致 |
| `stage2DesktopEmbedsCommittedBundle` | Stage2のDesktop実行ファイルの**byte列に**、コミット済みbundleがちょうど一回含まれる（`go:embed`は内容をそのまま格納する） |
| `committedBundleCarriesRegeneratedPart` | そのbundleが、Stage2で再生成した部品と同じ契約digestを持つ |
| `stage2DesktopUsedGeneratedReaderInNewProcess` | smokeが起動した実行ファイルのdigestがStage2の成果物と一致し、初回InspectとGraph選択後の両時点でWebView2が観測した契約digestが再生成部品と一致し、初回Inspect後の呼出回数が1以上で、Graph選択後の呼出回数が増えている（計2回以上） |

`--self-test`は、bundleを含まないDesktop・別契約のbundle・別契約のreader・別の実行ファイル（例：CIの通常build）でのsmoke・1回だけの使用・初回とGraph選択後で呼出回数が増えない場合・初回回数の欠落や不正な型・途中でのReader契約の不一致・smoke失敗・Stage0のTEIが作ったDesktopを、いずれも不成立と判定することを確かめます。

実測は[Stage2 Desktopの記録](../../plan/evidence/TEI_STUDIO_SELF_BUILD_STAGE2_DESKTOP_2026-11-17.md)にあります。

## 主張しないこと

- **Studio全体の生成**ではありません。生成したのは純関数一つです。
- **Node/esbuildの正式Build Intent・依存閉包は未接続**です。既定のDesktop実行はコミット済みBundleを埋め込みます。別モードの`--bundle-reader`ではTEIがNode/esbuildを起動して新Bundleを作ります。さらに明示的な`--stage-desktop-bundle`で、新Bundleを隔離したWails Desktopへ渡し、実WebView2で使用を検査しますが、正式Build Intent、実Studio編集・保存・意味受理は主張しません。
- Desktopを含む各Buildは`tei self-build`のprimitive形式（起動と記録）で、計画（Build Intent・catalog）は使っていません。`l2b`の五条件は主張しません。
- Stage2で使うGo build child（`reference-go-build-with-supply`）は両段ともStage0のseedが作ったものです。Seed Trust、受理、Runtime Authorityは主張しません。
- `studio_generated`タグの生成Goサービス（PoC B）とは別の経路です。そちらは`main`に生成物が無く、このtoolは触れていません。
- G1（生成AIによるGenerator生成規約）は扱いません。Generator Sourceは人が書いた既存IRです。

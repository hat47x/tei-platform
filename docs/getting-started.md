# TEIを動かす

この文書では、TEIを取得して動作を確認するまでの手順を説明します。設計の考え方から知りたい場合は、[はじめてTEIを知る方へ](for-readers.md)を参照してください。

## 節の索引

各節はこの文書の一番上の見出しです。

- [前提](#前提)
- [最初の小さな作業領域から始める](#最初の小さな作業領域から始める)
- [コマンドラインを生成AIや自動化から使う](#コマンドラインを生成aiや自動化から使う)
- [1. テスト](#1-テスト)
- [2. 参照用ワークスペースを検証する](#2-参照用ワークスペースを検証する)
- [3. 正規化した全体モデルを見る](#3-正規化した全体モデルを見る)
- [4. 入力元索引で定義元を確認する](#4-入力元索引で定義元を確認する)
- [5. 拡張機能の固定情報と実行計画](#5-拡張機能の固定情報と実行計画)
- [6. 配備の参照経路](#6-配備の参照経路)
- [7. 外部プロセスとして動くプラグインの参照例](#7-外部プロセスとして動くプラグインの参照例)
- [8. PostgreSQLで期待状態と実際の状態を比較する](#8-postgresqlで期待状態と実際の状態を比較する)
- [9. 実行中のプロセスを別の実行環境から引き継ぐ例](#9-実行中のプロセスを別の実行環境から引き継ぐ例)
- [10. 三要素分析モデルを読み取り専用で検査する](#10-三要素分析モデルを読み取り専用で検査する)
- [11. 規則をCへ生成して対象でビルドする](#11-規則をcへ生成して対象でビルドする)
- [12. コードを読む順番](#12-コードを読む順番)
- [注意](#注意)

## 前提

TEIは現在、設計上の境界をGoのコードで検証している段階です。この文書では完成した画面製品の操作ではなく、参照実装を使った動作確認を説明します。

主要な手順を試すには、Goの開発環境が必要です。必要なGoの版は、リポジトリ直下の`go.mod`にある`go`行が示す版以上です。この文書は版の数値を複製しません。`go.mod`の更新のたびに文書が古くなるためです。2026-11-07時点の`go.mod`は`go 1.26.10`を要求します。数値は必ず`go.mod`で確認してください。


`tools/` の参照ツールのうち、外部コマンドを `bash -c` で起動する試験（`tools/reference-cognition-port`・`tools/reference-generator-selection`）は **POSIXシェルを前提**にしています。2026-11-09以降は、Windowsでも同じ試験を実行します（#3461）。Windowsの`bash`はWSLの`bash.exe`が多く、`C:\...`のパスを開けず、`-c`文字列中の`$NAME`をWindowsの環境変数で先に展開します。そのため両ツールは、コマンドを一時ディレクトリをworking directoryにして実行し、入力をそこへ複製し、パス変数をコマンド文字列へ直接埋め込みます。`bash`が見つからない環境だけがskipします。skip は失敗ではなく「この環境では検査していない」という記録です。`go test ./...` の結果を読むときは、skip の理由も確認してください。
```bash
grep '^go ' go.mod
go version
```

2つの出力を見比べ、`go version`の版が`go.mod`の要求以上であることを確認してください。

版が足りない場合、`GOTOOLCHAIN=local`を設定した環境では、`go run ./cmd/tei version`が`go: go.mod requires go >= ...`で失敗します。TEIのCIの多くは`GOTOOLCHAIN: local`で動かし、版は`go-version-file: go.mod`から取ります（`.github/workflows/*.yml`に`go-version:`の直指定を残さないことを`tools/repository-architecture-check`の試験が検査します）。`GOTOOLCHAIN`が`auto`（既定）の環境では、Goがネットワークから必要な版を取得することがあります。ダウンロードを許可しない環境では、`go.mod`の要求以上のGoを事前に用意してください。この失敗はTEIの検証結果ではなく、実行環境の不足です。

### Node.jsを使う試験の前提

リポジトリ全体のGo試験は、`go test ./...`の一部として、どのworkflowからも参照されていなかったNode.js試験8ファイルを実行します（`tools/repository-node-tests/`）。Node.jsが無い環境ではskipし、GitHub Actionsでは必須です。手元でNode.js試験を再現する場合はNode.jsを用意してください。この一覧は新しいNode試験がCIから漏れるたびに増えるため、ファイルを足したら一覧へ入れるかを決めます。

個別の参照ツールは、それぞれの`package.json`の`engines`が要求版を示します。2026-11-07時点では、`reference/tei-studio-independent-consumer`が`>=22.16.0`、`reference/tei-studio-workbench`が`>=24`です。workflowには`22`・`22.16.0`・`24`・`24.21.0`が混在しており、単一の版へ統一していません。使うツールの`package.json`を確認し、版が合わない場合はそのツールの試験を実行しないでください。この混在を解消するかは未決です（[#2953](https://github.com/hat47x/tei-platform/issues/2953)）。

### Windowsでの`go test ./...`

2026-11-10時点のmain（`fb766fc5f`系）で、Windows 11・go1.27.0の`go test ./...`は完走し、**CIの`windows-2025`でも `scope=full` が緑**になりました（run [42694376462](https://github.com/hat47x/tei-platform/actions/runs/42694376462)、`GOTEST_EXIT=0`、`-count=1 -timeout 90m`で90分規模、skip 288件）。2026-11-09の初回実行では18件が失敗しており、その原因は「8.3形式の短縮名（`C:\Users\RUNNER~1\...`）によるパス同一性の誤判定」「`core.autocrlf=true` による生バイトのCRLF化」「POSIXシェル資格フロー」「OS固有のエラー文言」でした（#3783）。ただし、次の2種類の注意があります。

**1. Windowsでは理由付きでskipする検査があります。**skipは通過と同じ意味ではありません。

| 種類 | 対象 | skipの理由 |
| --- | --- | --- |
| POSIXのパーミッションビット | `internal/access`・`internal/effectlog`・`internal/jsonl`・`internal/runlog`・`internal/workspace`など | Windowsは`0600`で作ったファイルを`0666`と報告する。ACLの確認はHostの責務 |
| POSIXのinode置換 | `tools/reference-build-artifact-store` | 読み取り専用の既存ファイルへのrenameが`Access is denied`になり、置換を同じ意味で表せない（[#3460](https://github.com/hat47x/tei-platform/issues/3460)） |
| ~~`bash -c` + `cp`の外部コマンド~~ | ~~`tools/reference-cognition-port`・`tools/reference-generator-selection`~~ | 2026-11-09に解消（[#3461](https://github.com/hat47x/tei-platform/issues/3461)）。両ツールはコマンドを一時ディレクトリで実行し、パス変数をコマンド文字列へ埋め込むため、WindowsのWSL `bash.exe`でも動く。`bash`が見つからない場合だけskipする |
| 空白を含む実行パス | `tools/reference-composition-process-bridge` | 2026-11-09に解消（#3460）。参照のstdio launcherが空白入りの実行パスを拒否するのは契約なので、試験は**ホストの一時ディレクトリに空白がある場合だけ**skipする。Windowsでも既定の`%TEMP%`なら実行される |
| OpenSSHの`-Y verify verify-time` | `tools/reference-authoring-witness-openssh` | 同梱のOpenSSHが`verify-time`非対応で、スクリプトが`exit 77`（「No result is claimed」）を返す |
| シンボリックリンク・JVM等 | `internal/workspace`・`tools/internal/gobuilder`・`tools/reference-target-profile`など | シンボリックリンクは、作成を試して失敗したときだけskipする（理由にOSのエラーを出す）。開発者モード等で作成できる環境では実行される。JVM・node・pythonは未導入の環境でskip |

skipの総数は32件（`t.Skip`の理由にWindowsを含むもの）。Linuxで実行した結果を正とします。

**Windowsで落ちやすい4つの型と、その避け方**（#3783・#3971 で解消した記録から）:

1. **パスの同一性は両辺を解決してから判定する。** `filepath.EvalSymlinks` した子と未解決の root を `filepath.Rel` で比べると、短縮名の環境で「外に出た」と誤判定します。`os.SameFile` を使うのが確実です。
2. **生バイトを比較する試験は LF 固定に頼る。** GitHubのWindowsランナーは `core.autocrlf=true` で、リポジトリは `.gitattributes` の `* text=auto eol=lf` でLFに固定しています。生バイトを保持したいパスは従来どおり `-text` を列挙します。
3. **OS固有のエラー文言ではなく、エラー値で判定する。** `"no such file"` はUnixの文言で、Windowsは "The system cannot find the file specified." です。`errors.Is(err, fs.ErrNotExist)` を使います。

4. **wasm候補は最小の環境で起動する。** Goのwasmランタイムは環境変数全体をインスタンスへコピーします。CIランナーの環境ブロックが大きいと `total length of command line and environment variables exceeds limit` で起動に失敗し、プロセスは終了0のまま出力が空になるため、receiptには「全ケース空」とだけ残ります（#3971）。`reference-generator-selection` は `SystemRoot`・`TEMP`・`TMP`・`HOME`・`PATH` だけを渡しています。

**2. 比較試験はチェックアウトがcleanであることを前提にします。**`tools/reference-plugin-self-build`と`tools/reference-transform-runtime-engine-build`のhistorical比較は、`git status --porcelain=v1 --untracked-files=all`が空であることを確かめてから実行します。`go test ./...`はパッケージを並列に実行するため、別パッケージがcheckout内へ書いた直後にこの前提を読むと落ちることがあります（[#3637](https://github.com/hat47x/tei-platform/issues/3637)）。失敗時は汚れていたpathがメッセージに出るので、原因のパッケージを特定できます。単体で`go test ./tools/reference-plugin-self-build -count=1`を実行した場合は落ちません。

PRごとのWindows確認は`tei-windows-go-test-survey.yml`が`workflow_dispatch`と本workflow自身の変更時に行い、既定（`scope=survey`）では`./internal/plugin/runtime`・`./internal/desktophost`・`./internal/operations`・`./cmd/tei`・`./internal/workspace`・`./internal/modelref`・`./reference/application-composition`・`./tools/reference-developer-context`・`./tools/reference-build-catalog-authoring`・`./tools/reference-gate-b-final-evidence`・`./tools/reference-target-package-evidence`を対象にします。`scope=full`で`go test ./...`全体（90分規模）を手動実行できます。全パッケージは時間がかかるため必須検査にしていません。

## 最初の小さな作業領域から始める

大きな参照用作業領域である`reference/workspace`を調べる前に、独立した小さな作業領域で、業務上の意味を一か所変更し、検証と入力元索引で結果を確認できます。

手順は[最初の意味変更を試す](../examples/first-workspace/README.md)に記載しています。Goの開発環境だけで実行できます。ただし、これはモデルの検証例であり、画面の生成やデータの登録・照会・更新・削除はできません。

ほかの例は[実行できる例](../examples/README.md)に、使う道具と確かめられることの順で並べています。はじめての場合は、そこで上の例の次に進むものを選んでください。


### 外部の呼出し元が書く最小の作業領域

外部の呼出し元が文書だけを読んで作れる最小の形は、次の2ファイルです。`workspace:` の名前は任意で、`formatVersion` と `sources` は必須です（`formatVersion` がないと `WORKSPACE_LOAD_FAILED`、`sources` が空だと `sources must contain at least one source root`）。

```text
my-workspace/
  tei.workspace.yaml
  semantic/model.tei
```

```yaml
# tei.workspace.yaml
workspace: scn001
formatVersion: 1
sources:
  - semantic
```

```tei
namespace scn

data RuleCandidate {
    attribute sourceVersion type std.text
}
```

この2ファイルで `go run ./cmd/tei validate -workspace my-workspace -json` は `ok:true`、`declarationCounts` は `namespaces:1`・`data:1`・`attributes:1`・`total:3` になります（`types` は `std` しか無いため0）。`model catalog` の `entries` には `semantic` / `scn`・`semantic-data` / `scn.rule_candidate`（`symbol:RuleCandidate`）・`semantic-attribute` / `scn.rule_candidate.source_version`（`symbol:sourceVersion`）が出ます。標準定義の `std` は `prelude:true` で印を付けます。

**書き出す手段が要る場合**は、`tei init` がひな形を書き出します。`tei init -template minimal -out my-workspace` のように使い、意味だけの最小形（`minimal`）、データベースまで含む形（`with-database`）、プラグインと環境まで含む形（`with-plugin`）の三つから選べます。どれも書き出したまま `tei validate -workspace <out>` が通ります。ひな形の中身と、名前を置き換える規則は[案件を始めるためのテンプレート](../templates/README.md)にあります。`tei init` はファイルを書くだけで、検証も受理もしません。

**宣言名はCanonical IDへ変換されます。** identifier（namespace・data・attributeなど）は、宣言した `symbol` ではなく、次の規則で作ったCanonical IDを `subject.id` として持ちます（`core/identity`）。

| 宣言 | 変換 | 例 |
| --- | --- | --- |
| namespace | 名前をそのまま小文字のまま使う | `namespace scn` → `scn` |
| data | `namespace.` + symbolをsnake_caseへ | `data RuleCandidate` → `scn.rule_candidate` |
| attribute | 親dataのID + `.` + symbolをsnake_caseへ | `attribute sourceVersion` → `scn.rule_candidate.source_version` |
| relation・candidate-key・functional-dependency | 親dataのID + `.` + symbolをsnake_caseへ | `relation OrderLines` → `scn.order.order_lines` |
| capability・validation・type | `namespace.` + symbolをsnake_caseへ | `type OrderStatus` → `scn.order_status` |

snake_caseへの変換は、大文字の前に`_`を置き、`-`・空白・連続する`_`を1つの`_`にまとめ、前後の`_`を落とす操作です。`sourceVersion` は `source_version`、`SourceVersion` も同じ `source_version` になります。**大文字小文字だけが違う2つの宣言は同じIDへ潰れ、`DUPLICATE_SEMANTIC_ELEMENT` になります**。`model catalog` の `entries[].symbol` は宣言した綴り、`subject.id` は変換後のIDです。呼出し元が宣言と応答を突き合わせるときは、`symbol` ではなくこの変換を経た `subject.id` を使ってください。

## コマンドラインを生成AIや自動化から使う

当面はコマンドラインから`tei`を操作する方法を基本とします。現在使える主な読み取り専用コマンドは、次のコマンドが返すJSON形式の一覧で確認できます。

```bash
go run ./cmd/tei commands
```

結果を記録して後から再現できるようにするには、使った`tei`の識別も一緒に残します。`go build`で作った実行ファイルに対して次を実行すると、埋め込まれたコミット（`vcsRevision`）、未コミット変更の有無（`vcsModified`）、Goのバージョン、OSとCPUの種類が返ります。`-json`の応答は`schemaVersion`・`ok`・`result`を持つJSONの封筒で、これらの識別は`result`の中にあります（応答の版は`tei.cli.version/v1`、識別の記録形式の版は`result.schemaVersion`の`tei.cli.version/v0`）。`-json`を指定しない場合は、識別をテキストで表示します。

```bash
go build -o tei ./cmd/tei
./tei version -json
```

`go run`や`-buildvcs=false`でbuildした場合はコミットが埋め込まれないため、`source`が`unavailable`になります。識別は再現の手掛かりであり、配布の承認や署名ではありません。

checkoutの外でbuildするなど、toolchainがコミットを埋め込めない場合は、buildする側がrevisionを注入できます。

```bash
go build -buildvcs=false \
  -ldflags="-X main.teiDeclaredRevision=$(git rev-parse HEAD)" \
  -o tei ./cmd/tei
./tei version -json
```

この場合、`result.source`は`ldflags`になり、値は`result.vcsRevision`ではなく`result.declaredRevision`へ入ります。`declaredRevision`は**buildした側の自己申告**で、実行物がそのcommitのsourceから作られたことを証明するものではありません。toolchainの`vcsRevision`がある場合は、より強い証拠として`source`は`build-info`のままです（両方を持つ場合も`declaredRevision`は残ります）。注入しないbuildは、従来どおり`source`が`unavailable`になります。

モデルや定義の整合性を調べる場合、生成AIなどの呼出し元は次のようにJSON形式の診断結果を取得できます。

```bash
go run ./cmd/tei validate \
  -workspace reference/workspace \
  -json > /tmp/tei-validation.json
```

結果には`schemaVersion`、`ok`、`diagnostics`が含まれます。構文の誤りも読込みの失敗もなく読めた場合は、`worldFingerprint`と`sourceIndexFingerprint`も返します。値は`model catalog`・`inspect`・`trace`と同じ計算で、同じファイル内容なら一致し、内容が変われば変わります。どの版のWorkspaceを検証した結果かを後から照合する証拠であり、内容が正しいことや受理されたことの証拠ではありません。構文に誤りがある場合と読込みに失敗した場合は、版が存在しないため両項目を省きます。構文に誤りがあれば元ファイルの位置を示し、意味の検証では可能な範囲で対象要素と入力元索引の位置を返します。`-json`を指定しない従来の`validate -workspace`は、テキスト形式で結果を返します。警告だけの場合、テキストは警告行を出力した後に`ok`を出力し、終了コードは`0`です。標準出力全体が`ok`と一致することを成功条件にすると、警告付きの成功を失敗と誤判定します。成否は終了コード、または`-json`の`ok`で判定してください。`ok`が`true`でも`diagnostics`に警告が残ることがあります。

能力の入出力については、宣言した型の実在を検査しますが、ある能力の出力と次の能力の入力が接続できることは検査しません（[参照例](../reference/product-contracts/README.md#境界)）。

意味要素の重複診断では、`-json`が同じ識別子を持つローカルの宣言位置を候補として複数返すことがあります。各候補の`subject`はその宣言の種類と識別子です。候補の順序はファイルと位置による表示順であり、どの宣言を採用・拒否すべきかは示しません。標準定義（prelude）との重複では、ローカルの候補に加えて`unresolvedSourceOrigins`へ`standard`を返し、標準定義側の位置を実在しないpathで埋めません。importがある場合でも、ローカル宣言同士の重複候補は省略しません。importとローカル宣言が同じ名前空間を共有する場合は読込み時に拒否されるため、重複診断には到達しません。位置を取得できない宣言が残る場合は`unknown`を返します。テキスト形式では一つの候補だけを代表位置として表示しません。

版を固定する値は、checkoutの改行（CRLF/LF）の受け取り方にも依存します。`sourceIndexFingerprint`と`modelRevision`（`model catalog`が返す、管理対象Sourceの版。Shared Acceptanceが照合する`baseModelRevision`と同じ値）は、Sourceの生バイトをsha256で識別するため、行末だけが違うcheckoutでも別の版になります。`worldFingerprint`は正規化したモデルの内容を識別しますが、元定義に書かれた本文をそのまま載せる欄（移行のDDLや問い合わせのSQLなど）があると、その本文の改行も反映されます。2026-10-31にmainで実測した結果では、`reference/workspace`（`databases/sales-core/migrations/20260826_001/migration.tei`と`persistence/order.tei`がSQL本文を持つ）ではCRLFのcheckoutで`worldFingerprint`も変わり、その種の欄を持たない`examples/first-workspace`では`worldFingerprint`は変わらず`sourceIndexFingerprint`と`modelRevision`だけが変わりました。別の環境で作った版固定の値を照合するときは、比較する側のcheckoutの改行をそろえてください。リポジトリ内のWorkspaceの木（`reference/workspace`、`examples/`配下、`reference/product-contracts`ほか、`tei.workspace.yaml`のある8木）は`.gitattributes`で`-text`に固定してあり、新しいcheckoutでは改行が書き換わらない。`core.autocrlf`が有効な環境で作った古いcheckoutで該当pathが`modified`に見えるときは、差分を確認し、必要な変更を保存したうえで、意図したファイルだけを復元してください。`git restore`は未保存の変更を破棄します。[#2399](https://github.com/hat47x/tei-platform/issues/2399)（2026-10-31クローズ）では、生バイトでの版識別を維持し、改行正規化後のバイトで計算する契約への変更を見送る仮決定をしました。この変更は、Shared Acceptanceの版を張り替える時点で改めて判断します。

`workspace-files`の各要素は`readByLoader`を持ちます。`true`はそのファイルのバイト列をLoad中にdomain loaderが読んだこと、`false`は管理対象だが解釈されていないことを示します。`workspace-files`の`sourceRootFindings`は、未知・存在しないsource rootを名指しします。`readByLoader:true`だけではParserの意味受理や整合性合格を意味しません。

`standard-components` と `standard-bindings` は、プラグインの標準業務部品と、案件Applicationの属性への結合を宣言するsource rootです。Loaderは宣言を読むだけで、解決・プラグイン選択・意味受理は行いません。`tei standard-bindings -workspace <dir>` が両者を解決し、`resolved`/`partial`/`unresolved`と診断を返します。部品とBindingの構文は[標準業務部品の意味的バインディング](../plan/design/PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md)を参照してください。

`tei target` も同じ解決を一度だけ読み、Workspaceが宣言した標準機能を `standardFunctions` として返します。Goの生成アプリは規則を運び、注入された標準機能は運ばないため、解決済みの機能は `STANDARD_FUNCTION_NOT_CARRIED`、解決しなかった機能は `STANDARD_FUNCTION_UNRESOLVED`（解決の理由を伴う）で、機能が名指す検証は `STANDARD_VALIDATION_CARRIED`／`STANDARD_VALIDATION_NOT_CARRIED` で示します。`-rule` で名指した規則を未解決の標準機能も名指していれば、生成の前に拒否して規則・機能・部品を名指します。標準機能そのものを生成アプリへ下げることは未実装で、ここで確かめられるのは「黙って欠落していないこと」までです。

`validate -json`の応答には`sourceRootFindings`が入ります。`tei.workspace.yaml`の`sources`に存在しないrootがあれば`severity:"error"`（`ok:false`、終了コード1）、Loaderが解釈しない未知のrootなら`severity:"warning"`です。`workspace-files`に載るがLoaderが読まない近似名のファイル（`.tei.bak`・`Application.tei`など）も`file`付きのwarningとして返します。これらはCanonical Subjectを持たないため`diagnostics`ではなく別の欄です。

`tei.workspace.yaml`はYAML全体ではなく、次の部分集合です。表に無い書き方は`WORKSPACE_LOAD_FAILED`（終了コード2）で拒否され、エラー文に行番号が付きます（2026-11-09から）。

| 要素 | 受理する形 | 拒否・注意 |
| --- | --- | --- |
| ファイル先頭 | UTF-8。先頭のBOMは1つだけ無視する | 2つ目のBOM、途中のBOMは拒否する（#3556） |
| `workspace:` | 名前（省略可）。`"…"`または`'…'`で囲んだ値も受理し、引用符を外して応答の`workspace.name`に返す | 閉じ引用符の欠落、引用符内の同じ引用符の未エスケープ、閉じ引用符の後ろの文字は拒否する |
| `formatVersion:` | `1`または`2`の**引用符なし**の整数。`sources`より前に置く | `"1"`のような引用符付き、0以下、非整数、重複、`sources`の後ろは拒否する |
| `sources:` | 次の行に`- `で始まるrootを1行1つ。最小1つ | インライン配列（`sources: [semantic]`）は拒否する。`- "semantic"`は引用符を外してroot名にする |
| `imports:` | `- alias:`で始め、続く`path:`・`namespace:`・`semanticDigest:`を書く | 各値は引用符を外せる。未知の項目は拒否する |
| コメント | 行頭の`#`、または空白の後ろの`#`から行末まで | 値の途中の`#`は値の一部として扱う（`workspace: scn#1`の名前は`scn#1`）（#3557） |
| 未知のキー | — | 拒否する（`description: hi`など） |

引用符の中のエスケープ（`\"`・`\n`など）は解釈しません。引用符を外した文字列をそのまま使うため、引用符内で同じ種類の引用符を使うときは値を引用符なしで書いてください。`#`を含む名前に空白の後ろの`#`を使うと、そこからコメントになります。`workspace: "scn #1"`のように引用符で囲むと、`#`以降も名前の一部として残ります。

Workspaceがモデル要素を1つも宣言していない場合、`validate`は`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`（warning）を返します。`ok:true`のまま終了コード0ですが、`diagnostics`にこのwarningがあるため「宣言が読み込まれて検証を通った」と読み違えないでください。標準意味型（`std`）は宣言として数えません。

`validate -json`の応答には`declarationCounts`が入ります。これはWorkspace自身が宣言した要素の件数で、プロセス内の標準意味型（`std`）を含みません。`ok:true`でも`declarationCounts.total`が`0`なら、そのWorkspaceはモデル要素を何も宣言していません。`model catalog`の応答にも同じ`declarationCounts`があります。標準定義だけの13件の`entries`は、利用者の宣言を意味しません。`model catalog`の各`entries`要素は、標準意味型（`std`）に属するものを`prelude:true`で示します（2026-11-08から）。`prelude`が無い要素が、Workspace自身の宣言です（#3347）。

終了コードは`0`が検証成功（警告を含む）、`1`が検証不成立、`2`が入力・読込みなどの実行失敗です。`-json`で返す結果を利用するときも終了コードを確認してください。`commands`はすべてのコマンドや拡張機能を列挙する完全な登録簿ではありません。詳細とウェブやデスクトップへの接続方針は[コマンドライン優先のインターフェース設計](../plan/design/CLI_FIRST_INTERFACE_DESIGN.md)を参照してください。

作業領域のモデル要素を一覧で確認するには、`model catalog`を使います。返された`entries[].subject.kind`と`entries[].subject.id`をそのまま`inspect`へ渡せます。`ambiguous=true`の項目は重複宣言があるため、詳細取得を拒否します。

`-namespace`には意味名前空間のIDだけを指定します。存在しないID、およびapplicationやqueryのIDを渡した場合は、空の成功ではなく`NAMESPACE_NOT_FOUND`（終了コード1）を返します。`namespaceMatched`と`namespaceMatchKind`は、要求がどの種類のSubjectに一致したかを示します。宣言はあるが要素を持たない名前空間は、`namespaceMatched=true`かつ`entries`が名前空間自身だけになります。

`model catalog`の応答には`validation`（`ok`・`errorCount`・`warningCount`）が入ります（2026-11-09から）。これは`validate -workspace ... -json`と同じ規則の要約で、error重大度の診断もerror重大度のsource-root findingも無いときに`ok:true`になります。**`model catalog`自体は検証NGのWorkspaceでも`ok:true`・終了コード 0 を返します**。一覧は編集中でも読める投影であり、受理判断ではないためです。応答の`ok`とは別の値なので、catalogだけを読む呼出し元が「このモデルは健全か」を判定するときは`validation.ok`を読んでください。診断のコード・位置・提案は複製せず、`validate -json`で読みます（#3674）。

`model catalog`の`modelRevision`は、管理対象Sourceのファイルpathと生バイトの組をsha256で並べた値です。**読み込んだWorldの内容の版ではありません。** 管理対象Sourceが1件も無いWorkspaceでは、空入力のSHA-256（`sha256:e3b0c442…b855`）になります。標準意味型（`std`）の`entries`は`modelRevision`の計算に入らないため、`entries`が0件でなくてもこの値になり得ます。空かどうかを判別するには、`modelRevision`ではなく`declarationCounts.total`を使ってください。`modelRevision`は「管理対象Sourceを1バイトも読まなかった」ことの証拠であり、モデルの同一性・受理・整合性の証拠ではありません。

`validate -json`・`model catalog`・`inspect`・`trace`・`workspace-files`・`project-index`・`view -format json`・`source-index`・`knowledge-context`・`requirements`・`plugin-lock`・`plugin-resolve`・`plugin-runtime-plan`は、結果に`workspace`を返します。`-world`ファイルだけを入力したコマンドは、manifestを読んでいないため`workspace`を返しません。`name`は`tei.workspace.yaml`の`workspace:`に書かれた値、`formatVersion`はmanifestの版、`manifest.sha256`は読んだmanifestのバイトの照合値です。同じCanonical IDが複数のWorkspaceに別の意味で存在し得るため、`worldFingerprint`は内容の同一性を示しますが、どのWorkspaceかは示しません。両者を組み合わせて、結果の混在を防いでください。`workspace:`を書かないmanifestは読み込まれ、`name`は空になります（パスから名前を作りません）。これらは読んだ版の識別子であり、受理・権限・排他ロックではありません。`source-index`の参照一覧は、0件でも`[]`で返り、`null`にはなりません。

```bash
go run ./cmd/tei model catalog -workspace reference/workspace
go run ./cmd/tei model catalog -workspace reference/workspace -namespace sales
```

一覧と詳細は読取り専用です。元ファイルを変更する権限や、変更を受理した証拠は与えません。一覧の取得と詳細の取得は別の処理なので、同じ版かどうかは返された`worldFingerprint`と`sourceIndexFingerprint`を比較します。

一つの要素がモデル全体のどこにあるかを確かめるには、`model locate`を使います（2026-11-10から）。`model catalog`の`entries[].subject`をそのまま渡すと、次を返します。

- `path`：最上位から親までの経路
- `children`・`siblings`：子と兄弟。`-limit`件（既定50、上限500）で切り、`total`・`omitted`・種類ごとの件数`kindCounts`を添える
- `outgoing`・`incoming`：`coverage.derived`に挙がる種類の宣言参照。Relationの参照先、属性の型、Patternが使うData・Relation・Query・Capabilityに加え、規則が名指す属性・関係・比較先・グルーピング属性・名前付き入力の属性、能力の入出力と結末、導出型の基底型、Applicationが使う名前空間と規則、関係key対応の両側を、`role`で区別して返す。参照先を一意に決められないときは`resolved:false`として残す。名前付き入力は`role=validation-input-attribute`と`inputName`で区別し、演算子の宣言と結び付かない場合も未解決として残す。定数は参照に含めない

**同じ宣言を両方向から辿れます。** 規則が属性を制約していれば、属性の`incoming`にその規則が`validation-attribute`で現れ、規則の`outgoing`にも同じ属性が現れます。片方向だけを返すと、属性を見ている人が「この項目を制約する規則は無い」と読み、変更影響の起点を取り違えます（2026-12-02に修正）。

**`tei trace`とは辺の集合が違います。** `locate`は`coverage.derived`の族だけを歩き、`trace`はDerived Indexの依存辺（`maps-column`・`reads`・`writes`・`realizes`など）を返します。重なりはありますが、どちらも他方の上位集合ではありません。同じSubjectで行数が違っても、片方が誤りとは限りません。

`coverage.notDerived`に挙がる関係（業務イベントの流れ、状態遷移、Queryのデータ依存、実装・試験との対応）は、まだ導出していません。`incoming`が空でも「その種類の関係が無い」とは読まないでください。存在しない要素は`SUBJECT_NOT_FOUND`、重複宣言された要素は`SUBJECT_AMBIGUOUS`（どちらも終了コード1）で返し、どちらかの宣言を選んで位置を答えることはしません。`worldFingerprint`・`sourceIndexFingerprint`・`modelRevision`は`model catalog`と同じ読込みから出るため、図表とこの結果が同じ版かを照合できます。MCPの参照adapterでは`tei_model_locate`が同じ結果を返します。設計上の位置づけは[三要素Method §19.8](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)を参照してください。

```bash
go run ./cmd/tei model locate -workspace reference/workspace -subject-kind semantic-data -subject-id sales.order
```

`model locate`の結果には、その要素と配下全体の要注意の件数`attention`も入ります（`model overview`と同じ数え方です）。`result.snapshotFingerprint`は`worldFingerprint`と`sourceIndexFingerprint`を1つにまとめた値で、`inspect`・`model overview`と同じWorkspaceなら同じ値を返します。もう一度読むときに`-expected-fingerprint`へ渡せます。渡した値と一致しない場合は`error.code=STALE_SNAPSHOT`・終了コード2で答えます。

項目の `incoming` にある名前付き入力が `resolved:false` なら、その辺の `from.kind`・`from.id` を `tei inspect` の `-subject-kind`・`-subject-id` に、同じ応答の `result.snapshotFingerprint` を `-expected-fingerprint` に渡します。同じ作業領域を指定すると、`result.sources.references` から規則の宣言に戻れます。これは未解決の入力を調べる起点であり、入力が解決したことや、編集してよいことを示すものではありません。 `STALE_SNAPSHOT` なら、指紋を外さず `model locate` から読み直します。

モデル全体の目次と、どこに問題があるかを先に見るには、`model overview`を使います（2026-11-10から）。最上位の要素（意味名前空間、Application、Query）を区画として並べ、区画ごとに次を返します。

- `descendants`・`kindCounts`：配下の要素数と種類別の件数
- `attention`：配下のどこかにある要注意の件数。validationのerror・warning、未解決の宣言参照（参照先が見つからない、名前付き入力を演算子の署名に結び付けられない等。`role`別）、重複宣言、Source参照を辿れないWorkspace宣言要素を、別々に数えます。`needsAttention`はどれかが0でないときに`true`です

区画の一覧は`-limit`件（既定100、上限1000）で切りますが、`totals`は切った区画も含めた合計です。どの要素にも属さないfinding（対象の無い診断、catalogに無い種類の診断、Source rootのfinding）は`unattributed`に残します。`totals`と`unattributed`のerror・warningを足すと、`model catalog`の`validation`の件数と一致します。`attention`は案内のための件数で、検証の合否ではありません。合否は`validation.ok`か`validate -json`で読みます。カスタム・Extension Slot、業務イベント・状態遷移の欠落、実装との対応、利用者ごとの開示判定はまだ集約していません（`coverage.notDerived`）。MCPの参照adapterでは`tei_model_overview`が同じ結果を返します。

```bash
go run ./cmd/tei model overview -workspace reference/workspace
```

`sectionScope.notCoveredKinds` にある種類は、この一覧に区画がありません。`sectionScope.readableWithoutSection` にも載る種類は、区画がなくても `inspect` で個別に読めます。参照Workspaceのマイグレーションには宣言のIDを、DBリリースにはDBのIDを、ソリューションリリースにはソリューションのIDを渡します。リリースの応答にはそのIDの各版が含まれます。IDに版番号やDB名を連結して指定しません。

```bash
go run ./cmd/tei inspect -workspace reference/workspace -subject-kind migration -subject-id 20260826_001
go run ./cmd/tei inspect -workspace reference/workspace -subject-kind database-release -subject-id sales_core
go run ./cmd/tei inspect -workspace reference/workspace -subject-kind solution-release -subject-id order_rollout
```

この3種は `trace` の依存グラフにはまだ含まれません。`inspect` で読めるのは宣言であり、マイグレーションを実行したことやリリースを配備したことを示すものではありません。

`result.snapshotFingerprint`は`inspect`・`model locate`と同じWorkspaceなら同じ値を返すので、コマンドをまたいで2回読んだときに`-expected-fingerprint`へ渡せます。渡した値と一致しない場合は`error.code=STALE_SNAPSHOT`・終了コード2で答えます。これは2回の読み取りの間に入力元が変わっていないことを示すだけであり、変更の受理や書込みの許可ではありません。

文字列がモデルのどこに出てくるかを調べるには、`model search`を使います（2026-11-17から）。`model catalog`は全要素を列挙するだけで内容では選べず、`-namespace`は意味名前空間での絞り込みです。そのため呼出し元は、名前の一部が分かっていても全`entries`を取得し、種類を推測しながら対象ごとに`inspect`を呼ぶ必要がありました。`model search`は管理対象Sourceの文字列を検索し、一致した各行について次を返します。

- `hits`：一致。`subject`（種類と識別子）・`artifactPath`（Workspace相対のSource）・`line`（1始まりの行）・`text`（その行 as written、行末を除く）。場所と本文が証拠になるので、一致を開いて確かめられます
- `subjects`：一致したSubjectを1件ずつ、最初に一致した位置（`artifactPath`・`line`）と、そのSubjectの一致行数`matchCount`付きで列挙。`hits`は1つのSubjectが複数行に一致すると繰り返しますが、`subjects`は繰り返しません。`-limit`で切った後も全体を覆います
- `total`・`omitted`・`subjectCount`・`distinctSubjectsOmitted`・`kindCounts`：件数には2つの単位があります。`total`と`kindCounts`は**一致行（ヒット）**の数で、`kindCounts`は`total`の種類別の内訳なので合計は`total`に一致します。`subjectCount`は**全一致の中の distinct Subject 数**で、`-limit`で切りません。`distinctSubjectsOmitted`は**この頁が返さない一致（`-offset`で飛ばした分と`-limit`で切った分）の中の distinct Subject 数**で、頁の数からは推定せず一致そのものから数えます。1つのSubjectは宣言が複数行にわたるため複数行に一致し得るので、`total`を行数、`subjectCount`をSubject数として読んでください。切った一覧を全部と読まないでください
- `offset`・`requestedOffset`・`nextOffset`：頁の位置。`-offset`が最終一致を超える場合は切り詰め、要求値を`requestedOffset`に残すので、切り詰めた頁と普通の頁を区別できます
- `truncated`：作業上限に達して探索を打ち切ったか。1回の検索が読むSourceは最大200ファイル・32MiB（`operations.SearchMaxFiles`・`SearchMaxBytes`）で、Workspace相対path順に走査するため、打ち切った場合も安定した接頭辞を答えます。`true`のときは`hits`（および0件）をWorkspace全体の答えとして読まないでください。`-limit`による頁の切れ方とは別で、そちらは`omitted`・`nextOffset`が示します
- `coverage`・`authorityLimits`：検索する範囲と、归属の規則（次項）

`-term`はリテラルな文字列で、大文字小文字を区別しない部分一致です（正規表現ではありません）。`-kind`は`inspect`と同じ閉じた集合（`operations.InspectionSubjectKinds`）の1種類で絞り込みます。集合外の値を渡すと`INVALID_ARGUMENT`（終了コード2）です。`-kind`だけを渡す（`-term`なし）と、その種類のSourceの内容を一覧できます。

**行の归属**：Source Indexは各Subjectを宣言の識別子に結び付けます。識別子を持たない行（Relationの`key`、Capabilityの`input`、閉じ括弧など）は、検索対象の種類の中で最も近い前の宣言に归属します。したがって`-kind`を付けると归属の候補がその種類だけになり、`-kind semantic-data -term customer_id`は、Data要素のブロック内の記述をData要素として返します。Source内の最初の宣言より前の行と、宣言の索引されないSourceは検索対象外です（`coverage.notDerived`）。

0件は成功応答（`ok:true`・終了コード0）です。ただし`coverage.notDerived`に載る範囲は検索していないため、0件は「その文字列がWorkspaceのどこにも無い」ことの証明ではありません。Sourceが読めない、または読み込み中に内容が変わって指紋が合わない場合は、場所の証拠が別のバイト列のものになるため`SOURCE_READ_FAILED`／`SOURCE_ARTIFACT_CHANGED`（終了コード2）で答えます。

```bash
go run ./cmd/tei model search -workspace reference/workspace -term orderId
go run ./cmd/tei model search -workspace reference/workspace -term customer -kind semantic-data
```

`worldFingerprint`・`sourceIndexFingerprint`・`modelRevision`・`snapshotFingerprint`は`model catalog`・`model locate`・`model overview`・`inspect`と同じ読込みから出るため、検索結果を特定の模型版に結び付けられます。一致は案内であり、変更の受理や書込みの許可ではありません。

正規化された業務モデルから特定の要素だけを確認するには、`inspect`を使います。現在対応するのは`semantic`、`semantic-type`、`semantic-data`、`semantic-attribute`、`semantic-relation`、`semantic-candidate-key`、`semantic-functional-dependency`、`semantic-capability`、`semantic-validation`、`application`、`application-pattern`、`query`の12種類です。対象の種類と正本の識別子を、完全一致で指定します。

```bash
go run ./cmd/tei inspect \
  -workspace reference/workspace \
  -subject-kind semantic-data \
  -subject-id sales.order
```

`inspect`は`tei.cli.inspect/v0`形式のJSONを返します。成功時の`result.canonical`は既存の正規化した全体モデルから選択した要素そのもの、`result.sources`は既存入力元索引の参照と成果物の照合値です。`worldFingerprint`は読取り時点の正本となる全体モデルの内容を識別するためのハッシュであり、競合更新を防ぐ版を示す値や変更の受理証跡ではありません。`result.snapshotFingerprint`は`worldFingerprint`と`sourceIndexFingerprint`を1つにまとめた値で、同じ対象をもう一度読むときに`-expected-fingerprint`へ渡せます。渡した値と一致しない場合は`error.code=STALE_SNAPSHOT`・終了コード2で答えます。これは2回の読み取りの間に入力元が変わっていないことを示すだけであり、変更の受理や書込みの許可ではありません。`sourceStatus=not-indexed`は入力元索引に参照がないことを意味し、正本となる定義の不存在とは区別します。

業務モデルの要素が何を参照し、何から参照されているかを調べるには、読み取り専用の`trace`を使います。`inspect`と同じ種類・識別子（例：`semantic-relation: sales.order.customer`）を指定して、意味の情報と参照関係を確認できます。現在扱えるのは、既存の派生索引で表現できる、宣言済みの直接参照だけです。

```bash
go run ./cmd/tei trace \
  -workspace reference/workspace \
  -scope reference-observation \
  -subject-kind semantic-relation \
  -subject-id sales.order.customer \
  -direction both -mode summary

go run ./cmd/tei trace \
  -workspace reference/workspace \
  -scope reference-observation \
  -subject-kind semantic-relation \
  -subject-id sales.order.customer \
  -direction both -mode full
```

`-scope`には、呼出し元が**関係図を作る際の文脈を識別する値**を指定します。作業領域名や業務上の所属名前空間、受理の状態、認可の範囲を自動的に証明するものではありません。`-mode summary`は件数・未解決件数を取得し、`-mode full`では宣言された直接の参照を省略せず返します。大規模な結果を分割する場合のみ`-limit 100`のように指定し、`result.trace.nextOffset`と**`result.snapshotFingerprint`（作業領域全体の継続用トークン）**を次回の`-offset`、`-expected-fingerprint`へ渡してください。`result.trace.graphFingerprint`（2026-11-09より前の名前は`result.trace.snapshotFingerprint`。旧名も同じ値で残る）は関係図、関係規則、選択条件の照合値であり、コマンドラインで結果の取得を続けるためには使いません。継続に使う値は`nextOffset`の隣の`result.trace.continuation.fingerprint`（`field`は`result.snapshotFingerprint`）にも書かれているので、そこから取れます。入力した関係図、対象や方向、正規化した全体モデル、入力元索引（元ファイルの内容や場所を含む）が変化している場合、`STALE_SNAPSHOT`で継続を拒否します。

結果に含まれる`worldFingerprint`と`sourceIndexFingerprint`は、`inspect`が返す同名の項目と比較できます。意味の正本を識別する前者が同じでも、入力元ファイルの移動や注記の変更があれば、後者は変わります。結果の`source`は選択要素の元定義、`relatedSources`は全件出力のそのページに登場した参照先・参照元の情報源の候補を示します。`projectionUnresolved`は、派生索引を作った時点で解決できなかった参照を示します。関係の`resolved`は宣言の解決に成功したことのみを意味し、実行の成功・人間による承認・書込み許可を意味しません。入力元索引と原ファイルの間で生じる同時更新は、一つの処理として固定できていません。

成功時の終了コードは`0`、不存在・重複宣言は`1`、引数不正・未対応の種類・作業領域読込み失敗などは`2`です。`inspect`が読める種類のうち、`semantic-candidate-key`と`semantic-functional-dependency`は派生索引の関係図に投影されないため、`trace`は`UNSUPPORTED_SUBJECT_KIND`（終了コード`2`）を返し、`SUBJECT_NOT_FOUND`（終了コード`1`）とは区別します。後者は種類は投影されるが指定した識別子の宣言が無いことを示します。失敗時も可能な範囲で`ok=false`と`error.code`を持つJSONを出力します。現時点で対応するのは宣言済みの直接参照であり、複数段の依存探索、すべての種類の要素取得、受理済み業務フローとの完全な横断参照には対応しません。

## 1. テスト

```bash
go test ./...
```

すべてのパッケージのテストが成功したか確認します。

## 2. 参照用ワークスペースを検証する

```bash
go run ./cmd/tei validate -workspace reference/workspace
```

参照用データには過去の配布版を意図的に残しています。そのため、過去の契約に関する警告が表示されます。最後に`ok`と表示されれば、検証は成功です。

入力元索引で位置を解決できる診断結果には、`path:line:column`を伴って表示されます。

## 3. 正規化した全体モデルを見る

```bash
go run ./cmd/tei world \
  -workspace reference/workspace > /tmp/tei-world.json
```

この結果には、意味、アプリケーション、データベース、環境、配布版、拡張機能などの正規化したモデルが含まれます。

`reference/world.json`は、同じ参照用作業領域から再生成できる基準データです。自動検査でも、生成結果が一致することを確認しています。

正本となる全体モデルには、入力ファイルの場所を含めません。元ファイルの場所は、次に説明する入力元索引で確認します。

### 3.5 少量の宣言がどこまで機能になっているかを見る

```bash
go run ./cmd/tei recipes \
  -workspace reference/workspace \
  -application order_entry
```

`tei recipes` は、Applicationごと・Dataごとに、**標準の導出がどこまで機能を担えているか**を読み取り専用で返します。

- `operations`: そのDataに既に導出されている操作種別（`list`・`read`・`create`・`update`）
- `state`: `usable`（`list`と`read`が揃う）・`partial`（一部）・`blocked`（導出ゼロ）
- `declarations`: そのDataを名指している宣言済みのPattern
- `unreached`: どのDataにも届かなかった宣言と、その理由（`no-persistence`など）
- `proposals`: 届かなかった宣言を畳んだ「書くべき宣言の一覧」。`clears` に何が解消されるか、`rank` に被覆順（多くの宣言を届かせるものが先）を付けます

`state` は導出の読みであって実行許可ではありません。絞った報告（`-application`）の `rank` はフィルタの範囲内の数であり、そのことを `basis` が述べます。

`reference/workspace` の `order_entry` では、`sales.order` と `sales.order_line` が `usable` になり、`order_entry.submit_order`（Capabilityが効果を宣言していないcommand）が `capability-without-effect` として `unreached` に現れます。

`-application` を付けない**Workspace 全体**の読みでは、この Workspace は未解決3件・提案2件・衝突2件を返します（実測 2026-12-11、規則v7）。rank 1 の提案は `customer.customer` の persistence（where: `master_data`）で、`order_entry` と `repair_intake` の**二つの Application の宣言を同時に**解消します。

その提案が名指す宣言を一枚（`databases/master-data/persistence/customer.tei`）足すと、読みは次のように変わります — 構成 2→4、未解決 3→1、提案 2→1、`customer.customer` が二つの Application で `usable`（各 `list`・`read`）。**衝突2件は報告のままで、宣言は衝突を選ばない**。実測の記録は[手順書が使う Workspace で、一つの宣言が何を買うかの実測](../plan/evidence/RECIPES_JOURNEY_WORKSPACE_DELTA_2026-12-11/README.md)にあります。宣言を足す操作（Recipeの適用）は本投影の担当ではありません。

設計と境界の詳細は [標準Recipeの構成状態](../plan/design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md) を参照してください。
## 4. 入力元索引で定義元を確認する

入力元索引の全体を見るには、次のコマンドを実行します。

```bash
go run ./cmd/tei source-index \
  -workspace reference/workspace
```

特定の意味上の対象だけを確認する場合は、種類と識別子を指定します。

```bash
go run ./cmd/tei source-index \
  -workspace reference/workspace \
  -subject-kind query \
  -subject-id order_entry.recent_orders
```

参照用問い合わせでは、同じ`query:order_entry.recent_orders`に対して次の二つが表示されます。

- `definition`: `applications/order-entry/queries/recent_orders.tei`
- `authoring`: `applications/order-entry/queries/recent_orders.sql`

`.tei`には問い合わせの宣言を、`.sql`には正本となるSQL本文を記述します。成果物には内容の照合値も含まれます。

`recent_orders.tei`自体はSQL本文を埋め込まず、次の形で元形式のソースを参照しています。

```tei
query order_entry.recent_orders {
    datasource sales
    sql postgres file "recent_orders.sql"
}
```

SQLファイルを移動し、参照先だけを更新した場合でも、正本となる問い合わせの識別子と正規化した全体モデルは変わらず、入力元索引の場所だけが変わることを試験しています。

この境界の詳細は [準拠確認 — M0.23 入力元から正本への追跡可能性](conformance/source-traceability-m0.23.md) を参照してください。

## 5. 拡張機能の固定情報と実行計画

```bash
go run ./cmd/tei plugin-lock \
  -workspace reference/workspace -environment production > /tmp/tei-plugin-lock-result.json

go run ./cmd/tei plugin-runtime-plan \
  -workspace reference/workspace \
  -environment production \
  -plugin-lock /tmp/tei-plugin-lock-result.json
```

この結果から、環境が利用するプラグインとその版、提供される機能、必要な権限、資源の対応付け、隔離に関する要求を確認できます。

`plugin-lock`は結果をJSON envelopeで返します。`-plugin-lock`は、その envelope をそのまま受け付けます（内側の`result`だけを渡しても同じ結果になります）。`-environment production`を指定したLockはproductionだけを対象とし、別の環境には使えません。この指定を省略した従来の操作は全環境のLockを作ります。どちらの場合もWorkspace全体の検証は省略されず、Lockの作成・選択は実行権限や成果物バイト列の検証ではありません。

リポジトリに保存した参照用プラグインの実装固定情報についても、作業領域から再生成して一致することを自動検査で確認しています。

Workspaceに全環境のLockを保存するには、`plugin-lock` に `-out <workspace>/.tei/plugin-lock.json` を指定します。更新中は同じWorkspaceへの別の更新が拒否されます。まず先行する更新が終わってから再試行してください。

更新処理が異常終了して `.tei/.plugin-lock-update` が残った場合は、そのWorkspaceに対する更新処理がすべて終了していることを確認します。予約内に作業途中の `.tei/.plugin-lock-update/plugin-lock.json` があれば削除し、空になった `.tei/.plugin-lock-update` を削除してから同じコマンドを再試行してください。直前に保存された `.tei/plugin-lock.json` はそのまま使います。

### コード生成に使う実行物を固定する

`-pin-generator`を付けた`plugin-lock -out`は、指定した生成器の実行物をOSとCPUアーキテクチャの組み合わせごとに登録します。このとき、Workspaceの全環境でRuntimeが使うプラグインを原文から選び直します。選択したプラグインの版や定義、成果物が変わると、以前のビルド計画の指紋は引き継ぎません。登録後は`.tei/plugin-lock.json`の差分を確認し、意図した変更だけが含まれていることを確かめてください。

Linuxでは、ビルド済みの同じ `tei` 実行物でピンの登録と生成を行います。以下は、手元の `./workspace` で Go の生成器を固定する例です。

```bash
tei plugin-lock -workspace ./workspace -out ./workspace/.tei/plugin-lock.json -pin-generator go
tei target -target go -workspace ./workspace -out ./generated-go
```

C99では両方のコマンドで `go` の代わりに `c` を指定します。生成時に一致した実行物のピンは、出力先の `input-record.json` の `externalInputs` に記録されます。実行物の照合が必須の発行では、CIで期待するピンがこの記録に入っていることまで確認します。

共有Workspaceでピンを登録する前に、Runtime計画を読むCLIと、生成前にピンを照合するCLIの両方を更新してください。C99で試作用の `-generator-lock` を利用している場合は、信頼済みの実行物を共有ロックに登録し、共有ロックによる生成と記録を確認してから、定常手順を共有ロックへ切り替えます。

### 依存閉包の記録を必須にする

`-build` は、生成したアプリが実際に読んだ依存の閉包（`build-closure.json`）を記録します。結果の `closureStatus` は、記録できたかを機械可読に返します。

- `recorded`：依存閉包を観測して記録した。生成した reader の外部 module 依存も、実行物の build info が示す linked module と `go.sum` の h1 で検証した module 一覧として記録する
- `not-recorded`：ビルドはできたが閉包は記録できない（ビルド報告が閉包を持たない場合。この場合 `warnings` にも理由が出ます）
- `not-built`：ここではビルドしていない（`-plan` や C 束縛）

依存の不明な成果物を置かない運用では `-require-closure` を付けます。閉包を記録できないビルドは、公開の前に `TARGET_CLOSURE_UNVERIFIED`（終了コード1）で止まり、出力先へは何も書きません。標準ライブラリだけで閉じるアプリは `-require-closure` でも通ります。
### 生成器の検査を一回で走らせる

`-conformance` は、出荷 Go Target Generator の検査を一回で走らせ、検査ごとの状態と理由を結果の `conformance` として返します。`-build` と `-module` が必要で、`-plan`・`-place`・`-verify`・`-verify-examples` とは併用しません。

- `determinism`：同じ入力で二回生成し、生成物と入力記録が一致する
- `reproducibility`：同じ生成を二回ビルドし、実行ファイルのバイト（`binaryDigest`）が一致する。`determinism` が生成物について述べるのに対し、こちらは成果物について述べる
- `formatting`：生成した `.go` が gofmt 済みで、整形を二回かけても同じになる
- `examples`：ビルドした実行物が、Workspace 自身の例の表が述べる期待に一致する（`-verify-examples` と同じ検査）
- `incremental`：全面公開の manifest と、既存の公開世代を同じ生成で更新した manifest のバイトが一致する
- `isolation`：人が編集した公開部材は同意なしに置換されず、編集内容が残る

```bash
tei target -workspace ./workspace -out ./generated-go \
  -module example.com/generated -build -conformance
```

全検査が合格なら終了コード0、それ以外は `TARGET_CONFORMANCE_FAILED`（終了コード1）で、`conformance.checks` が合格しなかった検査と未実行の検査、その理由を並べます。この実行は `-out` の隣に一時ディレクトリを作るだけで、`-out` 自体は書きません。**合格はこの回の検査の結果であり、Owner 受理・全 Workspace の適合・実行許可ではありません。**

### 生成物から出所を辿る（逆方向）

`-trace` は、**すでに公開した生成物**を読み、各部材がどの設計要素から来たか、各規則が Source のどこで宣言されたかを返します。生成・ビルド・公開・検証はせず、記録と部材のバイトだけを読みます。`-out` だけで動き、Workspace は要りません。

```bash
tei target -out ./generated-go -trace
```

- `rules[]`：規則 ID・種別・Source の `artifactPath`・`line`・`column`・その規則を運ぶ `members[]`（順方向）
- `members[]`：部材パス・manifest の digest・その部材の先頭ヘッダが名指す設計要素（逆方向）。`// Code generated by TEI from <規則ID>; DO NOT EDIT.` の形で書かれており、presence と within の規則も含めて同じ形です。
- `unlinked`：ヘッダがどの規則も名指さない部材（`app.go` など）。規則に結び付けません。
- `uncarried`：規則を名指さない部材（記録とバイトの食い違い）。
- `-workspace` を併用すると、記録された Source の span を**いま持っているバイト**と照合します。`sources[].matches` が false のときは終了コード1と理由を返し、「記録が今のファイルを説明していない」ことを黙りません。

**member が manifest の digest と違えば追跡自体を拒否します**（人が編集した生成物を、生成器が書いたバイトとして規則に結び付けないため）。追跡が述べるのは出所と一致だけで、規則の正しさ・Owner 受理・実行許可ではありません。
### 公開する前に、何が書かれ何が変わるかを見る

`-plan` は公開先へ書かず、ビルドもしません。計画した部材、前回公開した世代からの差分、走らなかった段階を返します。

```bash
tei target -workspace ./workspace -out ./generated-go -plan
```

初回は `plan.previous` が false で、全部材が最初の公開になります。二回目以降は `diff` の `added`・`removed`・`changed`・`kept` に全パスが一度ずつ並びます。`plan.stages` は `workspace-read`・`rule-lowering`・`record-and-manifest`・`publication-diff` が `done`、`build` と `execution-verification` が `not-run` です。公開済みの部材を人が編集していれば、`-replace` を付けない公開と同じ理由で止まります（`TARGET_PUBLISH_FAILED`）。**計画は予約ではなく、計画と公開の間に別の書き手がディレクトリを変えられます。**

### Workspaceの例で実行結果を検証する

`-verify-examples` は、`-build` で作った実行物に **Workspace 自身の例の表**（`*.tei.md` の例）が述べる記録を問い、表が期待する答えと比べます。期待は生成物から読み返さず、設計文書に先に書いたものです。

```bash
tei target -workspace ./workspace -out ./generated-go \
  -module example.com/app -build -verify-examples
```

- 1ケース = 例の表の1行。行のセルの値が記録になり、その行について表が期待する答えと照合します。
- 表に列の無い属性は「読んでいない値」、空のセルは「値を持たない記録」、`not-fetched` の語は「読んでいない値」として扱います（規則例を読む既存の意味と同じ）。
- この実行が下げていない規則（例: 関係全体の規則）や、全行について述べる期待は `notChecked` に理由付きで並びます。**notChecked は一致ではありません。**
- 一つでも不一致なら終了コード1・`TARGET_EXAMPLES_FAILED` で止まり、その生成物は公開しません。結果の `examples` にケースごとの期待・実際・一致を残します。
- `-verify-examples` と `-conformance` は、生成後に同じパスから例の表を読み直します。マニフェスト、管理対象の原文の版、選んだ規則の定義が生成時と一致することを確かめられなければ、例は実行せず、表の期待と答えの不一致とは別の理由を返します。これは二度の読取りの照合であり、全ファイルを同時に読んだ証明ではありません。前回の生成物を次回の原文に含めたくない場合は、出力先を管理対象の外に置きます。
### 既存ホストのディレクトリへ配置する

生成物を、既に自分のファイルを持つホスト（既存プロジェクト）のディレクトリへ置くときは `-place` を使います。

```bash
tei target -workspace ./workspace -out ./host/cmd/generated -place
```

この Go の例で配置するのは `package main` の独立した実行プログラムのソースです。既存の Go コードから `import` して呼び出すライブラリではありません。`-place` はファイルの配置方法を指定するもので、生成物の呼び出し方や既存アプリとの接続を変えるものではありません。

`-place` がない場合、公開は出力先ディレクトリを生成物だけのものとして扱い、TEI の manifest を持たないディレクトリは採用しません。`-place` がある場合、出力先はホストのファイルを持ってよいディレクトリとして扱われます。

- 生成物の部材だけを書き、ホストのほかのファイルは読み取りも変更もしません。
- 部材のパスにホストのファイルが既にある場合（TEI の manifest が記録していないパス）は、**何も書く前に** `TARGET_PLACEMENT_REFUSED` で拒否します。生成物でホストの手書きファイルを上書きしません（`-replace` でも上書きしません）。
- 前回の配置が書いた部材は、`-replace` なしでは編集されていれば拒否し、`-replace` で置き換えます。
- 上の例はソースの配置だけです。既存の Go モジュールの中でビルドする場合は、そのプロジェクトが必要な依存関係を管理します。独立したモジュールとしてビルドするなら `-module` と `-build` で生成した `go.mod`・`go.sum`（必要な場合）を使います。配置先にある管理外のモジュールファイルは上書きしません。既存モジュールの下に別の `go.mod` を置くと別モジュールになるため、親側の `go test ./...` だけではその試験を実行できません。生成したモジュールのディレクトリでもビルド・試験します。
- 生成物の部材だけでなく、配置が書く `input-record.json`・`codegen-manifest.json` も、ホストの管理外ファイルと衝突すれば書き込み前に拒否します。
- 配置先・部材パス・親ディレクトリが symbolic link や通常ファイルでない場合も、書き込み前に拒否します。hard link、および計画と書き込みの間の並行変更は、内容の digest だけでは所有境界を保証しません。
- `-plan -place` は、その計画に含まれる部材について、書き込みなしで配置時と同じ衝突判定を行い、配置予定を返します。計画ではビルドを実行しないため、ビルド後の実行物・`build-closure.json`・モジュールファイルまで配置できることは保証しません。
- C target も同じ `-place`／`-plan` を使えます（C 束縛は対象のクロスコンパイラでビルドするため、`-build`・`-verify` は対象外）。
- `-place` は `-atomic`（ディレクトリ全体の置換）と併用できません。ホストを丸ごと入れ替えないためです。
### 生成した実行物に、記録と期待する答えを問う

`-build` で作った実行物は、呼び手が書いた記録と期待する答えで確かめられます。期待する答えを生成物から読み返さず、独立したファイルとして先に書くのが要点です。

```bash
cat > /tmp/verify.json <<'JSON'
{
  "schemaVersion": "tei.cli.target-verification/v0",
  "cases": [
    {"name": "5 is positive",
     "record": {"sales.order_line.quantity": "5"},
     "expect": {"sales.order_line.quantity_positive": "satisfied"}},
    {"name": "no fetched value",
     "record": {},
     "expect": {"sales.order_line.quantity_positive": "undecided"}}
  ]
}
JSON
tei target -workspace ./workspace -out ./generated-go \
  -module example.com/app -build -verify /tmp/verify.json
```

答えは `satisfied`・`not-satisfied`・`undecided` の三つです。記録に書かなかった属性は「読んでいない値」であり、`undecided` になります（空文字やnullとは別です）。一つのケースでも期待と違えば終了コード1・`TARGET_VERIFICATION_FAILED` で止まり、その生成物は出力先へ公開しません。全ケースが一致したときだけ公開し、結果の `verification` にケースごとの期待と実際の答えを残します。**この検証が述べるのは「この試行でビルドした実行物が呼び手の記録に期待どおり答えた」ことだけであり、意味の受理・適合・実行許可ではありません。**

## 6. 配備の参照経路

参照用作業領域と観測試験用データを使い、保存済みの配備実行記録を再生成できます。

```bash
go run ./cmd/tei deployment-start \
  -workspace reference/workspace \
  -solution order_rollout \
  -version 2026.8.27 \
  -deployment reference/observed/production.deployment-state.json \
  -run-id order-rollout-prod-m0.21 \
  -plugin-lock reference/workspace/.tei/plugin-lock.json
```

保存済みの `reference/order_rollout.durable-run.m0.21.start.json` はこの入力から再生成可能な参照試験用データです。詳しくは [reference/README.md](../reference/README.md) を参照してください。

## 7. 外部プロセスとして動くプラグインの参照例

M0.24では、参照用のプラグインをOS上の子プロセスとして起動できます。最初に補助プログラムを構築します。

```bash
go build -o /tmp/tei-reference-process-plugin ./tools/reference-process-plugin
```

次に、既存の`DeploymentExecutor`接続部から、標準入出力で通信するプロセスへ命令を渡します。

```bash
go run ./examples/process-plugin \
  -plugin /tmp/tei-reference-process-plugin
```

出力の`outcome`は`accepted`、拡張機能の呼び出しの`boundary`は`process`になります。参照用の拡張機能には`--tei-reference-marker=argv value preserved`という空白を含む一つの引数要素も渡され、子プロセス側がその境界を確認してから成功応答を返します。`accepted`は実行役の受け付け通知であり、外部状態が整ったことの証明ではありません。

この例では、ローカルのプロセスを一度だけ起動します。プロセスIDを実行状態の識別情報として永続化していないため、実行環境の再起動後や別の環境から再接続できることを実証したものではありません。実プロセス境界は [M0.24実プロセス 準拠確認](conformance/process-runtime-m0.24.md)、実行ファイルと引数の境界は [M0.25 準拠確認](conformance/process-command-argv-m0.25.md) を参照してください。

## 8. PostgreSQLで期待状態と実際の状態を比較する

PostgreSQLを用意して、接続文字列を実行環境の環境変数として渡すと、参照用の連携試験を実行できます。

```bash
TEI_TEST_POSTGRES_DSN='postgres://user:password@127.0.0.1:5432/database?sslmode=disable' \
  go run ./tools/reference-postgres-integration
```

この試験では専用の試験用構造を準備し、データ保存の対応付けから期待状態を生成してから、実際のデータベースの定義情報を読み取ります。基準状態では差分がない状態を要求し、その後実際の状態側だけに列を追加してずれ検出を確認します。試験用の構造定義は連携試験用の仕組みであり、TEIの自動的な構造変更機能ではありません。

詳細は [M0.26 準拠確認](conformance/postgres-actual-schema-m0.26.md) を参照してください。

## 9. 実行中のプロセスを別の実行環境から引き継ぐ例

```bash
go run ./examples/runtime-reattach
```

この例では、実行環境Aが管理していた処理を、実行環境Bが新しい識別値を使って引き継ぎます。Aが使っていた古い識別値による操作は、実行環境側で拒否されます。

重要なのは、実行状態の識別情報が`missing`だった場合に自動再実行しないことです。外部副作用の有無を確定できないため、復旧処理へ送ります。

## 10. 三要素分析モデルを読み取り専用で検査する

`tei three-element` は、**三要素分析モデル（Data / Function / Business の分析結果）を JSON ファイルとして読み、読み取り専用で検査・投影する**サブコマンド群です。ワークスペースの `.tei.md` を読むのではなく、分析結果の JSON（`tei.three-element.model/v0`）を入力にします。**この CLI はモデルを書き換えません。**書き込み・意味受理・Owner への引渡しは別の手順です。

`tei commands` の `three-element` レコードは、各サブコマンドの `name`・`requiredFlags`・`output` を機械可読に返します（`subcommands`）。`tei three-element <subcommand> -h` がそのサブコマンドの文法です。

| サブコマンド | 必須フラグ | 返すもの |
| --- | --- | --- |
| `check-rows` | `-model`（任意で `-rows` / `-rows-file` / `-rows-dsn`） / `-persist` / `-db-limit` | 生成した候補行を、行が判定できる義務（キーの存在・一意性）に照らす |
| `persistence` | `-model`（任意で `-persist`） | モデルが宣言した永続化写像（Data の `table`・属性の `column`）を返し、宣言の無い要素を `unmappedData` として名指す。**宣言が無い要素は読めない**（識別子からテーブル名を作らない）。同じテーブル・同じ列を二つが主張する曖昧さは `problems` に両方を返す。**データベースは読まない**（`notCovered` が述べる） |
| `test-data` | `-model`（任意で `-rows`） | 宣言された型だけから作る候補行（値域・書式・属性間規則は `notCovered`） |
| `dev-check` | `-model`（任意で `-rows` / `-rows-file` / `-gate`） / `-rows-dsn` / `-persist` / `-db-limit` | 開発支援の一周（validate・diagnose・obligations・test-data・check-rows）を1回で走る |
| `diagnose-progress` | `-before` `-after` | 編集で診断がどう変わったか（fixed・remaining・introduced を宣言ごとに名指す） |
| `diagnose` | `-model` | 各診断の対象宣言の種別と、次に見る欄（修正の証明ではない） |
| `validate` | `-model` | **主なもの**: `ok`・`okScope`・`diagnostics`・`unusedData`・`missingBusinessMapping`・`crudConflictStatus`・`notCovered`・`notCoveredReasons`。**全欄は CLI 契約表が正本**（20欄。うち4欄は空のときキーごと消える） |
| `crud` | `-model` | 宣言と派生から導いた CRUD 表 |
| `crud-snapshot` | `-model` | CRUD 表と、その元宣言を同じスナップショットから |
| `crud-gaps` | `-model` | 宣言された function→data 参照のうち、CRUD セルが覆っていないもの（空なら `emptyMeans` が何を言ったかを述べる） |
| `crud-cell` | `-model` `-expected-fingerprint` `-function` `-data` | 一つのセルとその裏の宣言（古い指紋は拒否） |
| `cross-reference` | `-model` | 型付き相互参照（Business/Function/Data の各方向） |
| `diff` | `-before` `-after` | 二つのモデルの差分 |
| `obligation-regression` | `-before` `-after`（任意で `-gate`） | 二つのモデルで検証義務がどう変わったか（追加・削除・状態変化を宣言ごとに名指す） |
| `obligations` | `-model` | そのモデルが課す検証義務の候補（由来の宣言・出所・状態つき）。値域・件数上下限・二宣言の組合せ・実行時状態は `notCovered` |
| `merge` | `-base` `-ours` `-theirs` または `-inputs` DIR（**どちらかが必須**。両方の指定は拒否。任意で `-expected-base-fingerprint`） | 共通の祖先と二つの編集の三方向マージ（提案。競合は解かずに残す。祖先が動いていれば拒否）。**提案は依拠した三版（`revisions`）も報告する**。`-inputs DIR` は `base.json`／`ours.json`／`theirs.json` を置いたdirectoryから三側を解決する（片方だけ欠ければ `INPUT_RESOLUTION_FAILED` で拒否し、勝手に補わない） |
| `merge-currentness` | `-proposal` `-base` `-ours` `-theirs` | 保存したマージ提案が、いまの三文書の上の提案かどうか（`current`／`stale`と動いた側。**判定は読み取り専用で、書き込み資格でも受理でもない**） |
| `impact` | `-model` `-subject-id` `-subject-kind` | 一つの要素を変えたときに、モデル文書が宣言している参照（`references`／`referenced-by` の両方向）。**宣言された参照を1段だけ返し、推移閉包ではない**。**辺はEffectの見積もりではなく、「その編集が何を壊すか」も言わない**。対象外は `notCovered`（`transitive-dependencies`・`runtime-consumers`・`source-references`・`owner-acceptance`） |
| `review-aggregate` | `-merge`（任意で `-review` を複数） | 競合した識別子への複数レビューの集約（一致は提案。競合は解かない） |
| `review-resolve` | `-merge` `-ours` `-theirs`（任意で `-review` を複数） | 合意したレビュー（unanimous）を候補モデルへ適用する。**split・defer・未レビューの識別子は開いたまま残る**（`unresolved` が理由を名指す）。**結果は提案であって書き込みではない** |
| `history` | `-model`（版の順に繰り返し可） | 要素IDごとの変更履歴。以前と同じ内容に戻っても、途中の変更を保持する |
| `claims` | `-scope`（複数可）`-merge`（任意） | 書き込み前の変更意図の重なり（報告であって強制ではない） |
| `rea-intake` | `-evidence` | 外部逆解析 Evidence の受領（任意で `-model`） |
| `rea-candidates` | `-evidence` | 受領した Evidence からの候補 |
| `rea-compare` | `-before` `-after` | 二つの候補集合の比較 |

### 合意したレビューを受理入力へ渡す

`review-resolve` が返すのは**候補モデル（提案）**であり、受理入力ではありません。受理境界（`tools/reference-shared-acceptance`）へ渡すには、次の写しを使います。

```bash
go run ./tools/reference-shared-acceptance map-resolution \
  -workspace DIR \
  -declaration FILE \
  -merge-proposal FILE -aggregation FILE -resolution FILE -base-model FILE
```

- **`-declaration` は呼び手の宣言**です（workspace版・base モデルの指紋・namespace・追加Dataごとのplacement）。写す側は版を推測しません。base の指紋は提案の記録と照合し、一致しなければ拒否します。対応そのものは「base-fingerprint-only を検証した」と artifact Evidence に記録します。
- `Operation`（14種）で表せない差分が1件でもあれば**候補を出さず**、`inexpressible`（category・id・reason）を終了コード1で返します。部分的な候補は作りません。
- 出た候補は `review` → `accept` にそのまま渡せます。**受理は既存の契約のままで、この写しは受理しません。**
- 入出力の全欄は `tools/reference-shared-acceptance/README.md` が正本です。

### 規程・手順のWorkspaceを並行編集するとき（経路B）

三要素分析モデル文書ではなく、**Workspaceそのもの（規程・手順・意味宣言）**を複数の人とAIで並行編集するときは、GitのブランチとPR（ADR-0031 の経路B）を使います。Structured Proposal（`merge` → `review-aggregate` → `review-resolve` → `map-resolution` → `accept`）は、**三要素分析モデル文書の差分**を受理入力へ写すための経路で、Workspaceの宣言（`capability`・`effect-rule`・`rule`・`persist` など）を運ぶ語彙はありません。

手順は通常のGitの流れと同じです。

1. Workspaceのコピーでブランチを切り、宣言を編集します。1つの規程変更は複数の宣言にまたがります（例: 属性を足すと、`persist` の列と契約と `rule` がそろって変わる）。それらは**同じコミットにまとめます**。
2. PRを出し、レビューと必須CIを経て統合します。**基準はGitの木だけで、TEIに版を新設しません。**
3. 統合後の木を `tei validate -workspace` で検査します。統合の際に、行ベースのマージでは競合しない**意味の競合**（例: 片方のブランチが属性の型を変え、もう片方がその型を前提とする `rule` を足す）が混ざることがあります。`validate` はそれを終了コード1と診断で返します（診断は `SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES` のように、違反した `rule` の識別子と両属性を名指します）。診断の指示に従って統合木を直してから統合を完了します。

この手順は、`tools/sharedacceptance/path_b_semantic_conflict_test.go` が実Workspaceの複製で機械的に再現しています（各ブランチ単独では検証が通り、競合なしにマージでき、統合木だけが診断で失敗する、という実測）。背景と判断は [並行編集設計 §4.5a](../plan/workstreams/SEMANTIC_MERGE_AND_PARALLEL_EDITING_DESIGN_2026-12.md) を参照してください。

```bash
go run ./cmd/tei validate -workspace examples/regulation-governance
```

```bash
go run ./cmd/tei three-element validate -model testdata/three-element/order-system/model.json
go run ./cmd/tei three-element crud -model testdata/three-element/order-system/model.json
go run ./cmd/tei three-element crud-gaps -model testdata/three-element/order-system/model.json
go run ./cmd/tei three-element obligations -model testdata/three-element/order-system/model.json
go run ./cmd/tei three-element obligation-regression -before testdata/three-element/order-system/model.json -after testdata/three-element/obligation-fixture/model.json
go run ./cmd/tei three-element impact -model testdata/three-element/order-system/model.json -subject-kind data -subject-id order
```

`crud-gaps` は、既にあるセルを並べる `crud` とは別の問いに答えます。**宣言された function→data 参照のうち、CRUD セルが覆っていないものを返します。** 覆っていないセルは `crud` の行として現れないので、この比較をしないと見つかりません。

`gaps[].missing` の値は2種類で、意味が違います。

- `CRUD`: その Function/Data 対の CRUD 宣言が**まったく無い**。
- `R`: CRUD 宣言はあるが、`read` を宣言していない。**この方向だけが欠けている**ので、直す場所が1つに定まる。

`gaps` が空のときは `emptyMeans` が付きます。**「空だから問題なし」ではありません。** 「宣言された参照にはすべて read を持つ CRUD セルがある」ことだけを言い、モデルの完全性・実装の有無・Function の実呼出し・Owner の受理は判定しません（`notCovered` と `authorityLimits` が値で並びます）。

### 読み方で取り違えやすい10点

1. **`ok` は構造診断だけを言う。** `okScope` は `structural-diagnostics-only` で、`ok:true` は「矛盾する CRUD も不完全な CRUD も無いと承認した」意味ではありません。`crud`・`cross-reference`・`crud-snapshot`・`crud-gaps`・`impact`・`rea-intake`・`rea-candidates`・`rea-compare` の `ok` は `projection-produced-only`（投影を作っただけ）、`crud-cell` は `model-snapshot-cell-inspected-only`、`diff` は `comparison-produced-only` です。**`okScope` は6値の閉集合**で、値は `OKScopes()` から読めます。`merge` は `merge-proposed-only`（マージ案を作っただけ。両側が一致したとは言わず、`result.status` が `conflicted` なら競合した識別子は `merged` から除かれています）。
2. **`notCovered` は「この報告が判定しない範囲」。** `value-presence`・`source-position`・`runtime-use`・`disclosure-scope` の4値です。`notCoveredReasons` が各値の理由を `not-representable`（モデルに欄が無いので誰も書けない）・`not-judged`（欄はあるが判定していない）・`partially-judged`（一部だけ判定）で区別します。**「報告に無い」を「問題が無い」と読まないでください。**
3. **空の `unusedData` は「未使用の証明」ではありません。** それは「文書内に宣言された参照が無い」という意味です。実業務での使用は、このモデル文書からは判定しません。
4. **空の `diff` は「同一の証明」ではありません。** 応答自身が `identical-fingerprints-are-not-guaranteed-by-empty-diff` と表明します。逆に、**モデル自身の `name`・`description`・`effect` の変更は `category: model`** として出ます（要素の変更は `data`・`function`・`business`・`cross-reference`・`crud`）。
   - **`diff` の `ok` は「比較を作った」ことだけを言います**（`okScope: comparison-produced-only`）。**入力の片方が `validate` で `ok=false` なら、`result.inputProblems` にその側（`side`・`modelId`・失敗したコード）が出ます**。比較は止めませんが、`changed` だけを読んで「2つの健全なモデル間の変更」と解釈しないでください。
5. **`three-element validate` は構造エラーがあっても終了コード0です。** `ok:false` を終了コードで判定しないでください。`ok` と `result.diagnostics` の `severity:"error"` を確認します。引数や読込みの失敗は終了コード2です。
   - **`-gate` による拒否は終了コード3です。** `dev-check -gate` は `result.mergeBlocking` が `true` のとき、`obligation-regression -gate` は比較で `removed` を1件以上検出したときに拒否します。どちらも報告は作れたので `ok:true` のまま、`result.gateRefused` が `true` になります。`-gate` を省くと、同じ入力でも終了コード0で `result.gateRefused` は `false` です。
   - **`dev-check -gate` の終了コード0は、行に問題がないという意味ではありません。** 渡した行に重複キーなどがある場合、`result.clean` は `false` になります。キー違反の件数は `result.rowViolations` で確認します。
6. **`cross-reference` は宣言された `crossReferences` から導きません。** 4つの配列は `Function.Operations`・`BusinessElement.Activities.FunctionIDs`・`DataElement.Relations` から導出します。**宣言したのに投影に出ない相互参照は `DECLARED_CROSS_REF_NOT_PROJECTED`（warning）で名指しされます。****辺は投影で出るのに、宣言した `role` が導出値と食い違う場合は `DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED`（warning）で両方の値が並びます**（投影は導出のままです）。 図（`tei model document-draft -document-kind three-element-diagram`）は逆に**宣言をそのまま写す**ので、同じモデルでも2つの投影の辺の集合は異なります。
7. **`crud-cell` は古い指紋を拒否します。** `-expected-fingerprint` は表示していたスナップショットのものでなければならず、`functionId`・`dataId` だけでは過去のスナップショットを資格づけられません。古い値は `STALE_SNAPSHOT` で返ります。
8. **応答の欄は「キーが無い」と「値が `null`」の2通りで欠けます。** `omitempty` が付いた欄は**ゼロ値のときキーごと消えます**（bool なら false、list なら空）。`omitempty` が無い欄は**キーが残り値が `null`** になります。**この2つは別物です** — 前者は「その欄を持たない版かもしれない」、後者は「欄は在るが値が無い」。バージョンを判定するときはキーの有無を、空かどうかは値を見てください。この区別はモデルに書く欄が無いため（[§34.2b](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)、#6676）、**Consumer 側で読み分ける必要があります。**
9. **`obligations` は「検証義務の候補」であって、受理された要求ではありません。** モデルが宣言していること（キー・関係・操作・活動・CRUD）から、テストが確かめるべきことを1件ずつ導きます。各候補は `subjectKind`/`subjectId` で由来の宣言を名指し、`source` で読んだ欄を示し、`status` が `stated`（モデルだけで判定できる）・`needs-data`（行の事実が要る）・`blocked`（宣言先が無い）のいずれかを言います。**一覧に無い義務が不要とは限らず、一覧があることはモデルの完全性の証明ではありません。**値域・件数の上下限・二宣言間の組合せ・実行時の状態は導きません（`notCovered`）。テストケースの生成も実装の選択もしません。
10. **`impact` の一覧は「影響の大きさ」ではなく「宣言された参照」です。** 三要素モデルに載っている辺だけを、両方向に返します。`direction` は `referenced-by`（その要素が対象を参照している）か `references`（対象がその要素を参照している）で、**どちらの宣言から出た辺か**を言います。`impact` は `relation`・`cross-reference`・`crud-definition`・`operation`・`invoke`・`activity` の閉集合です。**空の一覧は「依存が無い」の証明ではありません**（`emptyMeans` がそう書きます）。推移的な依存、Source の位置、実行時の利用者（Consumer）は判定しません（`notCovered`）。対象の種別は `data`・`function`・`business` だけで、それ以外や未宣言の ID は `IMPACT_SUBJECT_KIND_UNSUPPORTED`／`IMPACT_SUBJECT_NOT_FOUND` で拒否されます。

### この CLI が示さないこと

上の8点に加えて、次は**この CLI の出力からは判定できません**。設計上の位置づけは[三要素Method §29.1・§34・§35](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)を参照してください。

- モデル文書の**値の有無**（NULL・欠損・空集合・未取得の区別）と**出典位置**（Source の path・span・版）は、モデルに欄が無いため判定できません。
- 実業務での**未使用**、**開示範囲**（AuthorityLimits の評価）は判定していません。
- `ok:true` は Owner の受理でも、実 DB の状態でもありません。**Owner 受理は行っておらず、実 Studio・実DB での検証でもありません。**

## 11. 規則をCへ生成して対象でビルドする

Goランタイムを載せられない実行先——MCU、RTOS、ROS 2 のC実装（rclc）、Arduinoのスケッチ——へ規則を届けるには、`-target c` でCへ下げます。下がるのは**規則の判定だけ**です。トピックの購読、スケッチの周期、I/Oは対象側の責務であり、Cには含まれません。

設計と現在地は[制約環境向けのC生成の設計](../plan/design/CONSTRAINED_TARGET_CODE_GENERATION_2026-12.md)、ホストとの接続は[アダプタのREADME](../internal/codegen/constrainedadapter/README.md)にあります。ここでは手順だけを示します。

### 生成する

```bash
go run ./cmd/tei target -target c -workspace examples/dispatch-reasons -out ./generated-c
```

出荷例（出荷デスクの required-if 規則）を下げると、出力先に四つのファイルができます。

| ファイル | 中身 |
| --- | --- |
| `tei_rules.c` | 規則の検査関数と標準部品 |
| `tei_rules.h` | 属性番号・値の状態・検査の宣言（生成物は編集しない） |
| `input-record.json` | 生成の入力記録（Workspace・規則・checkout・公開先） |
| `codegen-manifest.json` | 公開したバイト列の一覧（path・sha256・writer） |

応答（`-json`の封筒）の`result`には、`rules`（規則ID・種別・属性・型・ファイル）、`files`（path・sha256・`writer: tei/target-generator-c`）、`inputRecordDigest`、前回からの`diff`、そして`boundary`が載ります。`boundary`が述べるのは、**ここで行われたのはCへの生成とファイルの書き込みだけ**であり、対象ツールチェインでのコンパイル・実行・受理は呼び出し側の手順だという事実です。`ok: true`を「対象で動く」と読まないでください。

ファイル名は常に`tei_rules.*`です（接頭辞を変えるフラグはありません）。アダプタのヘッダが`tei_rules.h`をincludeするので、両者はそのまま組み合わさります。

### 対象でビルドする

アダプタは生成されません。リポジトリの`internal/codegen/constrainedadapter`にある`Header`（`adapter.h`）と`Source`（`adapter.c`）を、生成した二ファイルと同じ場所へ置きます。

Arduino（AVR）のスケッチなら、スケッチのディレクトリへ四つのファイルを置いて、いつものとおりビルドします。

```bash
arduino-cli compile --fqbn arduino:avr:uno ./my_sketch
```

ESP32なら`--fqbn esp32:esp32:esp32`です。どちらも**プログラムイメージまで生成されること**を確かめられます（フラッシュ使用量は`arduino-cli`が表示します）。実機への書き込みと実行は別の手順です。

### スケッチから規則を呼ぶ

生成された検査は属性番号で値を要求します。ホストはそれを自前の reader で埋め、アダプタ（数値）または専用のwrapper（日付・在り方・関係）を介して呼びます。値規則（ここでは required-if）は在り方のreaderを使います。

```c
#include "tei_rules.h"
#include "adapter.h"
#include "ros2_presence_adapter.h"   /* 在り方の規則を運ぶとき */

static tei_status read_presence(void *ctx, uint32_t attribute,
                                tei_presence_reading *out)
{
    /* メッセージやスケッチ変数から、値の有無を答える。 */
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = TEI_PRESENT;
    return TEI_OK;
}

void loop(void)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status = tei_rules_dispatch_shipment_hold_reason_required_check(
        read_presence, 0, &result, &reason, &about);
    /* result は TEI_SATISFIED / TEI_NOT_SATISFIED / TEI_UNDECIDED、
       reason は判定できない理由、about はその理由が関わる属性。 */
}
```

`tei_presence_reading`・`tei_presence_read_fn`・`tei_rules_*_check`は生成したヘッダが宣言します。`adapter.h`は数値の規則を `tei_adapter_evaluate` で呼ぶときに要ります。日付の規則は`ros2_date_adapter.h`（`tei_date_read_fn`）、期間の重なり（no-overlap）は`ros2_overlap_adapter.h`、一意（relation-unique）は`ros2_unique_adapter.h`（どちらも行を一つずつreaderへ渡す）を使います。**ArduinoはスケッチをC++としてコンパイルします**: readerの`void *ctx`を構造体へ戻すときは `(struct *)ctx` と明示的に鋳造してください（Cでは暗黙に通りますがC++では拒否されます——ESP32コアで実際に踏みました）。

### 記憶域の上限を宣言する

関係規則（relation-unique・no-overlap）は、判定のために鍵や行を覚えます。上限はWorkspaceのmanifestが宣言します。

```yaml
limits:
  overlapMaxRows: 8
```

この値が**生成される固定配列の大きさ**になります（既定は32）。上限を超える関係は、保持できないので**判定せずに拒否**します——推測で答えない設計です。対象のRAMを知っているWorkspaceの著者が決める値です。

### 規則を変えたとき

生成し直すと、応答の`diff`が前回からの追加・削除・変更を示します。`input-record.json`と`codegen-manifest.json`は毎回新しい記録に置き換わります。**Cは対象側へコピーして使うもの**であり、生成物そのものを編集してはいけません（ヘッダの先頭に`DO NOT EDIT`と書いてあります）。

### この節で確かめていないこと

- **実機への書き込みと実行**、実時間・消費電力・スタックの実測。
- **実ROS 2のインストール**に対するビルドとDDS上の通信（rclcの宣言は写したスタブです）。
- アダプタの呼び出しは対象側のコードであり、TEIはその正しさを検査しません。
## 12. コードを読む順番

実装を初めて読む場合は、次の順にたどると全体の関係を把握しやすくなります。

1. `reference/workspace/tei.workspace.yaml`
2. `reference/workspace/semantic/`
3. `reference/workspace/applications/`
4. `reference/workspace/databases/`
5. `reference/workspace/environments/`
6. `reference/workspace/releases/`
7. `internal/ir/`, `internal/workspace/`, `internal/sourceindex/`, `internal/validation/`
8. `internal/database/`, `internal/query/`
9. `internal/deployment/`
10. `internal/plugin/runtime/`, `internal/resource/`

ソースと意味の境界を読む場合は、[準拠確認 — M0.23 入力元から正本への追跡可能性](conformance/source-traceability-m0.23.md) がコードとテストの対応表として使えます。

拡張機能と実行環境の安全境界を読む場合は、[準拠確認 — M0.22.1](conformance/plugin-runtime-m0.22.1.md) を参照してください。

## 注意

現段階の参照用接続部は、設計上の契約を検証するためのものです。本番で利用する場合は、Vault、Kubernetes、etcdなど、実際の運用環境に合わせた接続部が必要です。

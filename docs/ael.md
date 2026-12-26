# AEL：構成・依存関係・実装規約・設計制約・検証条件の宣言と検査

## この文書の役割

AEL（Architecture & Engineering Language）は、TEI自身の構成と開発上の約束を一つの宣言ファイルに書き、`tei ael check`で現在のソースと照合するための仕組みです。この文書は、AELの宣言を書く人と、検査結果を読む人のための手順書です。

- 宣言の正本は [`ael/tei.ael.json`](../ael/tei.ael.json) です。
- 読み取りと検査の実装は [`internal/ael`](../internal/ael) にあります。
- CLIの入口は [`cmd/tei/cli_ael.go`](../cmd/tei/cli_ael.go) です。
- AELはこのリポジトリで新しく導入した呼称であり、外部の標準規格ではありません。宣言形式は `tei.ael/v0` として版を持ち、実装が受け付ける版は一つだけです。

この文書は製品要求の代わりではありません。何を満たすべきかは[製品要求](../requirements/TEI_PRODUCT_REQUIREMENTS.md)が正本です。AELが答えるのは「このリポジトリは、宣言した構成と約束に反していないか」だけです。

## 何を記述するか

AELは、目的で挙げた五つの面を一つの文書にまとめ、それぞれを機械的に検査します。

| 面 | 宣言での場所 | 検査が答えること |
| --- | --- | --- |
| アーキテクチャ | `components`、`dependencies.layers` | すべてのGoパッケージがちょうど一つの構成単位に属するか。層の順序に反する依存がないか |
| 対象の同一性 | `module`（任意） | 検査したリポジトリがその宣言の対象か |
| 依存関係 | `dependencies.layers`、`dependencies.allowedEdges`、`dependencies.modules` | 構成単位をまたぐimportが許された向きか。外部モジュールが`go.mod`に宣言されているか。禁止したモジュールを使っていないか |
| 実装規約 | `conventions` | パッケージに説明があるか。ファイル名が規約に合うか |
| 設計制約 | `constraints` | 禁止したimportや記号（`os.Exit`など）を使っていないか |
| 検証条件 | `verifications` | 名指した試験が存在するか |

## 宣言ファイルの形

`ael/tei.ael.json` は次の節を持ちます。JSONの未知の項目、未知の版、宣言にない構成単位への参照は拒否されます。読めない宣言を推測で読むことはしません。

```json
{
  "version": "tei.ael/v0",
  "name": "tei-platform",
  "module": "tei",
  "roots": ["cmd", "core", "internal", "plugins", "tools"],
  "excludes": [],
  "components": [
    {"id": "core", "layer": "core", "paths": ["core"], "description": "..."}
  ],
  "dependencies": {
    "layers": [
      {"id": "entry", "mayDependOn": ["core", "domain", "plugin", "tooling"]},
      {"id": "core", "mayDependOn": []}
    ],
    "allowedEdges": [{"from": "cli", "to": "tooling"}],
    "modules": {"forbid": ["example.com/forbidden"]}
  },
  "conventions": [
    {"id": "package-documentation", "kind": "package-documentation", "scope": {"components": ["core"]}}
  ],
  "constraints": [
    {"id": "core-exits-by-returning", "kind": "forbidden-symbol", "scope": {"components": ["core"]}, "symbol": "os.Exit"}
  ],
  "verifications": [
    {"id": "cli-ael-check-reports-a-violation", "kind": "test-presence", "package": "tei/cmd/tei", "test": "TestAELCheckReportsViolation"}
  ]
}
```

### components

`paths` は検査根からのディレクトリ接頭辞です。ワイルドカードは使いません。同じパッケージが二つの構成単位に含まれると `AEL_COMPONENT_OVERLAP`、どの構成単位にも含まれないと `AEL_PACKAGE_NOT_IN_COMPONENT` になります。すべての構成単位は`layer`を一つ持ち、`dependencies.layers`に実在する層を名指す必要があります。

### dependencies

`layers` の `mayDependOn` が、その層の構成単位がimportしてよい層を決めます。同じ構成単位の内側のimportは常に許されます。層の順序で表せない一対だけを `allowedEdges` に書きます。外部モジュールは、`go.mod`の`require`に載っているモジュールだけが宣言済みとして扱われ、載っていないimportは `AEL_UNDECLARED_MODULE` になります。`modules.forbid` に書いたモジュールは、`go.mod`にあってもimportすると `AEL_FORBIDDEN_MODULE` になります。

### conventions

- `package-documentation`: 対象の各パッケージに、非テストのGoファイルのパッケージコメントがあることを求める。違反は警告 `AEL_PACKAGE_DOC_MISSING`。
- `test-file-presence`: 対象の各パッケージに、`_test.go`のテストファイルがあることを求める。違反は警告 `AEL_TEST_FILE_MISSING`。
- `file-naming`: `pattern`（例 `cli_*.go`）にファイル名が一致することを求める。`includeTests` が偽なら `_test.go` は対象外。違反は警告 `AEL_FILE_NAME_MISMATCH`。

規約の違反は警告として報告し、検査の終了コードは変えません。既知の負債を隠すためではなく、負債の件数と場所を見えるようにするためです。

### constraints

- `forbidden-import`: `import` を禁止する。`importPrefix` が真なら、その接頭辞で始まるimportも禁止する。
- `forbidden-symbol`: `symbol`（例 `os.Exit`）の使用を禁止する。

`severity` を `"warning"` にすると、既知の負債として報告しつつ終了コードは変えません。既定は `"error"` です。`includeGenerated`、`includeTests`、`includeMainPackages` は既定で偽で、生成ファイル、テスト、`package main` は制約の対象外です。生成物やテストの終了は、製品の構成判断ではないためです。

### verifications

`test-presence` は、`package` に `test` という名前のテスト関数があることだけを確かめます。テストが存在することは、そのテストが通ることを意味しません。

`command` は、`command` と `args` をargvとして直接実行し（シェルを介しません）、`expectExitCode`（既定0）と`expectOutputContains`（任意）を確かめます。`timeoutSeconds`は1回のコマンドの期限で、既定は600秒です。子孫プロセスが出力パイプを保持していても待機を続けないよう、終了・期限到達後の待機を最大1秒に制限します。プロセスツリー全体の停止や副作用の取り消しは保証しません。実行するのは `tei ael verify` だけです。`tei ael check` はコマンドを実行しません。`verify` は信頼済みの宣言に限って実行してください。コマンドは呼出し元の環境と権限を引き継ぎ、副作用を持ち得ます。シェルを介さないことは隔離や権限検査を意味しません。報告にはコマンドの引数、期待文字列、失敗時の出力末尾が含まれ、秘密値の自動除去は行いません。これらに秘密値を含めず、出力が安全なコマンドだけを使い、報告の共有前にも内容を確認してください。

```json
{
  "id": "ael-unit-tests",
  "kind": "command",
  "command": "go",
  "args": ["test", "-count=1", "./internal/ael"],
  "timeoutSeconds": 300,
  "reason": "..."
}
```

## 実行する

リポジトリの根で実行します。TEI以外のGoリポジトリやPluginモジュールに適用する手順と、最小の宣言例は[自分のGoリポジトリへ適用する](ael-adoption.md)にまとめています。

```sh
go run ./cmd/tei ael check -root . -format text
go run ./cmd/tei ael verify -root . -format text
```

`check` は宣言とソースを読むだけで、ビルドもテストも実行しません。`verify` は宣言した検証条件を実行します。まず `check` を通し、その後に必要なときだけ `verify` を実行してください。`verify` の報告も `module` と `scope` を持ち、実行した条件がどのリポジトリ・どの読み取り範囲に対して試されたかを示します（text出力では `module=` と `scope:` の行）。

`tei commands` は、この読み取り専用の発見面に `ael` を載せています。`check` は宣言を変えない読み取り、`verify` は宣言したcommand条件を実行する操作です。`ael` の `effect: read-only` は「正本の意味を変えない」という意味であり、`verify` が走らせるコマンドの副作用を保証しません。

| フラグ | 意味 |
| --- | --- |
| `-root` | 検査するリポジトリの根。既定は現在のディレクトリ |
| `-declaration` | 宣言ファイル。既定は `<root>/ael/tei.ael.json` |
| `-format` | `json`（既定）または `text` |
| `-only` | `verify`だけ: 指定したIDの検証条件だけを実行し、他は`not-run`として報告する |
| `-fail-on` | `check`だけ: `error`（既定）または `warning`。指定した重要度以上の指摘があると終了コード1 |

`check` の終了コードは、0が違反なし（警告のみを含む）、1が`-fail-on`以上の指摘あり、2が引数・宣言・読み取りの失敗です。TEI自身の健全性確認（`tools/repository-health-check.sh`）は `-fail-on warning` で `check` を走らせ、警告も失敗として扱います。現在の宣言は警告0件であり、警告は負債の記録と、宣言が所有を主張しながら読んでいない樹（`AEL_NESTED_MODULE_NOT_SCANNED`）の報告を含むため、既定の`error`だけでは見えません。`verify` の終了コードは、0が選択した条件がすべて合格、1が一つ以上不合格、2が引数・宣言・読み取りの失敗です。未知の`-only` IDや検証条件が空の場合は実行前に終了コード2で拒否します。選択した条件だけが合格し、未実行の条件が残るときは報告全体の`status`が`partial`（終了コード0）となり、全条件の合格を意味しません。2のときは検査は何も結論していません。

JSONは `tei.ael.check/v0` で、`status` は `clean`、`warnings`、`violations` のいずれかです。`declaration.digest` は検査が実際に読んだ宣言のバイト列のSHA-256で、後から同じ宣言を読んだかを照合できます。`scope` は検査が実際に読んだ範囲です。

```json
"scope": {
  "roots": ["cmd", "core", "internal", "plugins", "tools"],
  "excluded": [],
  "nestedModules": ["..."],
  "excludedDirectories": 0,
  "packages": 580,
  "files": 6016,
  "filesExcludedByBuildConstraints": 85
}
```

`scope` を読むことで、「読んで適合した」と「読まずに適合と言った」を区別できます。`filesExcludedByBuildConstraints` が0でない場合、そのファイルのimportと記号は検査していません。

## 現在の宣言が検査していること

2026年12月16日に、`origin/main`から切ったこのブランチで `go run ./cmd/tei ael check -root . -format text` を実行し、`packages=670 components=7 rules=11 findings=0 errors=0 warnings=0`、`status: clean`、終了コード0を観測しました。`scope` は `roots=["."]`、`files=6762`、`filesExcludedByBuildConstraints=101`、`nestedModules=3` でした。これは「宣言した十一の規則に反する指摘がない」という意味であり、TEIの品質全体の証明ではありません。

`roots` はリポジトリ直下です。被覆規則は、このルートから現在のビルド条件で読み取ったGoパッケージに、構成単位の所有者がいるかを検査します。以前は`cmd`・`core`・`internal`・`plugins`・`tools`の五つのrootを名指していましたが、`reference/`・`research/`・`examples/`・`plan/`・`spikes/`・`templates/`・`tmp_repro/`（合わせて483ファイル）は読んでおらず、それらの樹が`tei/internal`を760回importしている事実は見えていませんでした。

この変更を作る途中で、完全な被覆が初めて実辺を出しました。`tools/`から`reference/`へ48件、`reference/`から`tools/`へ4件の相互import、`domain`のテストから`reference/`へ1件、所有単位のない`tmp_repro`が1件です。相互importは開発側の二つの樹の実際の姿として`tooling`と`reference`を双方向に許可する層で表現し、`domain→reference`の1件は製品の試験が参照実装を証人として読む例として`allowedEdges`に理由つきで記録し、`tmp_repro`は`reference`構成単位のパスへ加えました。規則を緩めて違反を隠すのではなく、実在の辺を宣言の言葉で表現しています。

その後、一時再現プログラム`tmp_repro`を撤去したため、現在の宣言は`tmp_repro`を含みません（#6105）。

以前の記録として、`plugins/reference-cognition-choice`にテストファイルがない警告が出たときは`choice_test.go`を足して解消し、entry層からtoolingへの依存を禁止する案は`cmd/tei/cli_etl_batch.go`ほかの実在するimportが出たため採用しませんでした。いずれも、警告と違反を隠さず件数と場所で示しています。

現在の七つの構成単位は次のとおりです。`internal/`は一つではなく、宣言自身の検査器（`architecture-checker`）を除いた製品実装（`domain`）と、その検査器に分かれています。`architecture-checker`は実測でTEIのどのパッケージもimportしておらず、importするのは`cmd/tei`だけです。

| 構成単位 | 層 | パス | 役割 |
| --- | --- | --- | --- |
| `cli` | entry | `cmd` | `tei`と`tei-studio`の二つのバイナリ |
| `core` | core | `core` | 他のすべてが使える最小の共通型 |
| `domain` | domain | `internal`（`internal/ael`を除く） | 製品の意味・ソース・永続化・投影・生成 |
| `architecture-checker` | tooling | `internal/ael` | AELの宣言読み取りと検査。開発用であり製品ではない |
| `reference` | reference | `reference`・`research`・`examples`・`plan`・`spikes`・`templates` | 参照実装・研究・例・証拠生成・再現プログラム |
| `plugin` | plugin | `plugins` | 読み込めるプラグイン |
| `tooling` | tooling | `tools` | リポジトリ検査 |

構成単位は`exclude`で、自分のパスの中の部分木を別の構成単位へ明け渡せます。`domain`は`internal`全体を持ちますが、`internal/ael`だけを`architecture-checker`へ渡しています。除外は`paths`の外を指せません。除外がない場合、二つの構成単位が同じパッケージを持つと`AEL_COMPONENT_OVERLAP`になります。

層の順序は、entry → domain/plugin/tooling/reference → core です。製品（domain、plugin、core）は`tei/tools`をimportできません。`core`は`os.Exit`と`log.Fatal`を呼べず、`plugin`も`os.Exit`を呼べません。`domain`の`os.Exit`は既知の負債として警告で報告します。`core`と`plugin`の各パッケージにはパッケージコメントとテストファイルを求めます。検査自身の拒否とCLIの契約は、名指した二つのテストの存在で固定し、加えて`go test ./internal/ael`と`go test -run TestAEL ./cmd/tei`を`verify`の実行条件として宣言しています。

層で表せない一対の構成単位だけを`allowedEdges`に書きます。各辺は`reason`を持ち、なぜ層の順序では表現できないかを読み手に示します。辺が増えたら、本当に層の分け方が足りないのかを先に確かめてください。

`domain → reference` の許可自体は、テストファイルに限定されません。そこで既存の `forbidden-import` を組み合わせ、`domain` の非テストGoファイルから `tei/reference` およびその配下への直接importを拒否します。生成ファイルと `package main` もこの制約の対象です。`internal/workspace` の試験から参照Readerを比較対象として読むことは引き続き可能です。この制約はビルド条件で読まなかったファイルや、成果物に実際にリンクされた依存までは判定しません。

制約の`includeTests`は既定が種別によって異なります。importの制約（`forbidden-import`）は消費者がコンパイルするライブラリについてのもので、テストのimportもテストバイナリへコンパイルされるため既定でtrueです。記号の制約（`forbidden-symbol`）は作成コードの決定についてのもので、テストは何も決定しないため既定でfalseです。明示的な指定はどちらも行えます。製品のライブラリだけに制約をかけたい場合は、`forbidden-import`に`includeTests: false`を指定します。

## TEI自身の開発への適用

AELは、TEIの並列開発で次の四つの場面に使います。README駆動BDDはCLIの実際の振る舞いを独立Expectedで固定し、別ハーネスや適用先登録表を増やしません。全体ヘルスチェックは `tools/readme-bdd -discover` でREADME契約を発見・実行し、docs-onlyチェックとは分離します。検査方法と限界は[README駆動BDD](readme-driven-bdd.md)にあります。

1. **変更を出す前の自己検査。** 開発者は、自分のworktreeで `go run ./cmd/tei ael check -root . -format text` を実行します。構成単位に属さないパッケージを足した、層の順序に反するimportを足した、宣言した検証条件のテストを消した、といった変更は、レビューに出す前にここで見つかります。
2. **全体の健康確認。** [`tools/repository-health-check.sh`](../tools/repository-health-check.sh) は、`tei validate` の後に `tei ael check -root .` を実行します。コード変更を含む健康確認は、AELの宣言とソースが食い違えば失敗します。CIの健康確認はさらに `TEI_AEL_VERIFY=1` を設定して `tei ael verify -root .` を実行し、宣言したcommand条件を実際に走らせます。ローカルの健康確認は、実行環境がcommand条件を走らせられない場合に備えて、変数がなければverifyを実行せず「未実行」と表示します。
3. **README駆動BDD。** [`ael/README.md`](../ael/README.md#振る舞い仕様readme駆動bdd) は、TEI自身の宣言がcleanとなることと、宣言が所有しないパッケージを`violations`・終了コード1で報告することを独立Expectedで固定します。リポジトリ全体の `readme-bdd -discover` が新しいREADMEを登録なしで拾い、AELのCLIを実行します。
4. **宣言そのものの変更。** 構成単位、層、規約、制約、検証条件を変えるときは、`ael/tei.ael.json`、`ael/README.md`、`docs/ael.md` を同じ変更で更新し、`internal/ael`・`cmd/tei`の試験とREADME駆動BDDで意味を固定します。

5. **空虚化しないことの確認。** `TestAELCheckFiresOnThisRepository` は、リポジトリ自身の宣言から実際に利用しているallowed edgeを一つ削り、違反が必ず出ることを確かめます。規則が意味を失って永遠に`clean`を返すようになっても、この試験が赤くなります。`internal/ael`の単体試験はfixtureで、この試験はこのリポジトリそのものを対象にします。

並列に作業する複数のセッションは、同じ `ael/tei.ael.json` を共有します。宣言を変える変更は、宣言と検査結果を同じ差分に含めてください。宣言を変えずにソースだけを変えた場合、その変更が宣言に反していれば、どのセッションの健康確認でも同じ場所で失敗します。これは、並列作業の衝突を早く見つけるための仕組みであり、レビューやOwnerの受理を置き換えるものではありません。

### 他のセッションの変更を検査する（影響分析）

他セッションの変更を比較するときは、取得した `origin/main` のコミットを固定し、その版のCLIと宣言を使います。`-root` は検査対象、`-declaration` は適用する規則です。`-declaration` を省略すると対象branchの宣言を読むため、比較の途中で規則も変わり得ます。

```sh
# main、merge-base、PR headをそれぞれ固定したworktreeに用意する。
(cd "$main_tree" && go build -o "$tei_bin" ./cmd/tei)
"$tei_bin" ael check -root "$base_tree" -declaration "$main_tree/ael/tei.ael.json" -format json
"$tei_bin" ael check -root "$head_tree" -declaration "$main_tree/ael/tei.ael.json" -format json
```

変数には絶対パスを入れます。両報告の `declaration.digest` と `scope.roots` を照合し、対象コミット、`scope.nestedModules`、ビルド制約による除外、指摘の差分を記録します。`test-presence` は対象側のソースを読みます。基準版に試験がなければ、その指摘を基準版の結果に残し、PRが新たに持ち込んだ違反と区別します。解析できない宣言（終了コード2）は未検査として扱います。

比較を始める前に、両側がその宣言の対象を含むかを確かめます。`ael/` の宣言ファイル、宣言が名指す構成単位のパス（例 `internal/ael`）、`verifications` が指すパッケージとテストが対象側にあるかを見ます。無ければ、その版は現行宣言より前の履歴であり、比較は**不適用**です。

不適用の例: PRのmerge-baseとheadのどちらにも `ael/` と `internal/ael` が無い場合、現行宣言の `architecture-checker` 構成単位と3つの `test-presence`（`tei/internal/ael` ×2、`tei/cmd/tei` ×1）は「対象に無い」と報告されます。この指摘は変更影響ではなく、履歴の欠落です。base/headで同一の指摘が並ぶときは、まずこの不適用を疑い、rebase後の再接続で判定します。実際に観測した例では、`ael/` を持たない古いWIP branchで `AEL_COMPONENT_EMPTY` 1件・`AEL_VERIFICATION_PACKAGE_MISSING` 2件・`AEL_VERIFICATION_TEST_MISSING` 1件に加え、既知の負債`AEL_PACKAGE_DOC_MISSING` 2件と`AEL_TEST_FILE_MISSING` 1件の計7件がbase/headで同一でした。

`scope.filesExcludedByBuildConstraints` は件数であり、除外されたファイル名の一覧ではありません。件数が同じでも、同じファイルを読んだとは限りません。`clean` の場合も、変更されたGoファイルのビルド条件（タグ、OS・アーキテクチャ）と、変更先が別モジュールかどうかを確認します。読み取らなかった変更については、該当する条件の既存テストやCIへ引き継ぎ、確認できなければ未検証と記録します。

[PR #9030 の比較例](https://github.com/hat47x/tei-platform/pull/9030#issuecomment-7806651352)では、base/headとも指摘0件でしたが、ビルド制約で除外されたファイルが101件から102件になりました。差分から `api_standard_declarations_test.go` のビルド条件を確認し、`go test -count=1 -tags 'tei_api_only,tei_order_only' -run '^TestAPIOrderWithStandardDeclarations$' -v ./tools/reference-first-web-target` で試験が実行され、通過したことを確かめました。この試験はHTTPハンドラーの応答を確認するもので、リンク済み成果物の同梱境界は[既存の成果物検査](https://github.com/hat47x/tei-platform/actions/runs/49939275999/job/153922765414)で別に確認します。

### 配線検査の既知の観測限界

`verify` の `limitedBuffer.Write` は `os/exec.Cmd.Stdout` / `Stderr` の `io.Writer` として呼ばれます。直接呼出しのASTを辿る既存の配線検査はこのinterface dispatchを追跡しないため、CI run 49309026746 は `internal/ael` の `Write` 1件を未到達と報告しました。同じ実行のAEL checkは591パッケージ・11規則・指摘0件でした。配線検査の基準にこの1件だけを記録し、検査自体や他パッケージの基準は緩めません。未到達件数は実際の未使用を断定するものではありません。修正後のCIは別途確認します。

## 検査がしないこと

- `check` はビルド、テスト実行、ファイル編集をしません。`verify` は宣言した`command`だけを実行し、実行したことのない条件を合格とは言いません。`test-presence` はテストの存在だけを確かめ、そのテストが通ることは確かめません。
- 既定のビルド（現在のGOOS/GOARCH、追加タグなし）に含まれるファイルだけを読みます。ビルド制約で除外されたファイルのimportや記号は検査しません。
- `roots` の省略時はリポジトリ直下のGoパッケージも読みます。正規化後に重複・包含するroot、明示rootの非ディレクトリや途中のシンボリックリンク、除外ディレクトリ・別モジュールの配下への直接指定は拒否します。
- `testdata`、宣言が`excludes`で除いたディレクトリは読みません。読まなかったものを「適合」とは呼びません。
- 自前の`go.mod`を持つ樹は別モジュールで、既定では読みません。読むには宣言の `nestedModules` にそのディレクトリを列挙します。列挙した樹はそのモジュールの`module`行からimport pathを作り、**そのモジュールの`go.mod`の`require`で外部モジュールを判定**します（rootの`require`ではない）。パッケージの所有は通常どおり構成単位のパスで決まるため、`cmd/…`や`tools/…`の内側にある別モジュールも、それらを所有する構成単位に属します。列挙は任意で、列挙しなかった入れ子モジュールは `scope.nestedModules` に残り、text出力では `nested-modules-not-scanned:` 行に列挙されます。**構成単位のパスの内側にある未列挙の入れ子モジュールは、宣言が所有を主張しながら読んでいない樹**なので、警告 `AEL_NESTED_MODULE_NOT_SCANNED` で報告します（どの構成単位のパスにも属さない入れ子モジュールは対象外）。読んだ入れ子モジュールは `scope.readNestedModules` と `nested-modules-read:` 行に現れます。列挙したパスが実在しない、`go.mod`が無い、`excludes`と重なる、入れ子同士が重なる、scan rootの外にある、のいずれも終了コード2で拒否します。
- 対象リポジトリのモジュールパスは、その`go.mod`の`module`行から読みます。`module`行が引用符付きの文字列でも、引用符を外したパスとして扱います。`require`の各パスも同じく引用符を外して照合するため、引用符付きで書かれた依存は「宣言されていない」とも「禁止モジュールに一致しない」とも判定されません。TEIのモジュール名を検査器に埋め込んでいないため、宣言形式`tei.ael/v0`は別モジュールのGoリポジトリにも適用できます。ただし、Goモジュールでないディレクトリ、複数モジュールの同時検査（1回の`check`は1つのrootモジュールと、列挙した入れ子モジュールを対象にする）は扱いません。宣言の既定パスは`<root>/ael/tei.ael.json`なので、別のファイル名を使うリポジトリは`-declaration`で明示します。
- 読み取ったモジュールは `check` の `module` 欄と text 出力の `module=` に現れます。`clean` はそのモジュールの範囲で宣言を満たしたという意味です。宣言が `module` を固定していれば、`go.mod` の `module` 行と一致しないリポジトリは終了コード2で拒否され、誤った `-root` が「そのリポジトリの結果」として報告されることはありません。TEI自身の宣言は `"module": "tei"` を持ちます。顧客リポジトリの宣言は自分が対象とするモジュールを同じ欄で固定できます。`verify` は同じスキャンの後に command を root で実行するため、この拒否は誤ったリポジトリでの実行も止めます。`module` を書かない宣言は固定なしで、対象の `go.mod` をそのまま読みます。
- 外部モジュールについては、`go.mod`に載っているかだけを見ます。取得、ライセンス、脆弱性、実際のビルド可否は見ません。
- Goのソースと宣言だけを読み、Markdown、ワークフロー、JSON、SQLなどの非Go資産は検査しません。文書やCIの規約は、それぞれの既存検査が担当します。
- `verify` はargvを直接実行しますが、シェルを介さないことは隔離でも権限検査でもありません。コマンドは呼出し元の環境・権限を引き継ぎ、ファイルを書き換え得ます。引数・期待文字列・失敗時の出力末尾は報告に含まれ、秘密値の自動除去は行いません。信頼できる宣言だけを実行し、報告を共有する前に内容を確認してください。
- AELはアーキテクチャの規則を検査しますが、規則そのものの妥当性は保証しません。緩すぎる規則でも`clean`になります。規則を足すときは、現在のソースがなぜその規則を満たすのかを説明できる必要があります。

## 規則を足す・変える手順

1. `ael/tei.ael.json` を編集する。
2. `go run ./cmd/tei ael check -root . -format text` を実行し、期待どおりのコードが出る（または出ない）ことを確かめる。
3. 検査自身の振る舞いを変えたら、`internal/ael`のテストに、実装から独立した期待値を足す。`cmd/tei`のCLI契約を変えたら、`cmd/tei/cli_ael_test.go`の期待値を更新する。
4. 現在のソースが規則に反する場合は、規則を消して`clean`にするのではなく、直すか、`severity: "warning"`と`reason`で負債として記録する。負債は件数と場所が見える状態に保つ。

## よく出るコード

| コード | 重要度 | 意味 |
| --- | --- | --- |
| `AEL_PACKAGE_NOT_IN_COMPONENT` | error | パッケージがどの構成単位にも属していない |
| `AEL_COMPONENT_OVERLAP` | error | 一つのパッケージを複数の構成単位が持っている |
| `AEL_FORBIDDEN_DEPENDENCY` | error | 層の順序が許さない構成単位へのimport |
| `AEL_UNDECLARED_MODULE` | error | `go.mod`にない外部モジュールのimport |
| `AEL_FORBIDDEN_MODULE` | error | 禁止した外部モジュールのimport |
| `AEL_FORBIDDEN_IMPORT` | 宣言による | 禁止したimport |
| `AEL_FORBIDDEN_SYMBOL` | 宣言による | 禁止した記号の使用 |
| `AEL_PACKAGE_DOC_MISSING` | warning | パッケージコメントがない |
| `AEL_TEST_FILE_MISSING` | warning | テストファイルがない |
| `AEL_FILE_NAME_MISMATCH` | warning | ファイル名が規約に合わない |
| `AEL_VERIFICATION_TEST_MISSING` | error | 名指したテストがない |
| `AEL_VERIFICATION_PACKAGE_MISSING` | error | 名指したパッケージがない |

### 一つの違反に複数の指摘が出る場合

宣言は、層の順序と `constraints` で同じ禁止を二度述べることがあります（TEIの宣言では `product-does-not-depend-on-development-tools` が層の禁止を言い直しています）。これは、層だけを緩めた編集が開発ツールを製品コードへ開かないための二重の表明です。そのため同じ`file:line`のimportに `AEL_FORBIDDEN_DEPENDENCY` と `AEL_FORBIDDEN_IMPORT` が並ぶことがあり、**指摘2件は違反2件ではなく、1件の違反を2つの規則が述べたもの**です。AELは重複を畳みません。どちらの規則も単独で捕まえられることは `internal/ael/overlapping_rules_test.go` が固定しています。片方を「他方が覆っている」として消すと、層を広げたときの再発防止も失います。
| `AEL_COMPONENT_EMPTY` | warning | 構成単位のパスが何も含んでいない |
| `AEL_NESTED_MODULE_NOT_SCANNED` | warning | 構成単位のパス内にある別モジュールを宣言が読んでいない（`nestedModules`へ追加するか、その樹を構成単位から除外する） |

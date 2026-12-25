# README駆動BDD：READMEの約束を実行で確かめる

READMEの一節に置いた**業務上の制約**と**実行可能な具体例**を、独立Expectedと照合する読み取り専用の検査ツールです。方法・限界・生成AIの循環は[README駆動BDD](../../docs/readme-driven-bdd.md)を正とします。

**このツールはREADMEを書き換えません。** 期待値を実測から更新するフラグを持ちません。PASSは、その版・その環境で観測した範囲の一致だけを言い、意味受理・配備・認可・副作用の不在を意味しません。

現在の適用先は、リポジトリ直下の入口（`tei validate` の成功・失敗）、ID導出（`hashid-probe` の固定値・拒否・権限）、計画計算（`tei-planning-cpm` の手計算一致・循環拒否）、AELの宣言と検査（`tei ael check` のclean結果・未所有パッケージの拒否）、外部CLI入口の契約（`docs/public-surface.md`）などである。`-discover` は新しい適用先を登録なしで拾う。

## 使い方

```bash
# 一つのREADMEを検査する
go run ./tools/readme-bdd -readme README.md

# 複数のREADMEをまとめて検査する
go run ./tools/readme-bdd -readme README.md -readme tools/reference-hash-id/README.md

# リポジトリ内で節を持つREADMEをすべて探して検査する
go run ./tools/readme-bdd -discover

# 機械可読な結果（生成AI・CI向け）
go run ./tools/readme-bdd -discover -json

# 選んだ例だけを、現在のREADMEの期待と照合する
$catalog = go run ./tools/readme-bdd -readme examples/project-index/README.md -list -json | ConvertFrom-Json
$hash = $catalog.documents[0].sectionSha256
go run ./tools/readme-bdd -readme examples/project-index/README.md -case I5-customer-impact-source-location -expect-section-sha256 $hash -json

# コマンドを起動せず、候補となる例を列挙する
go run ./tools/readme-bdd -discover -list

# 変更の両側を確かめる。候補で変更した側を、全例回帰で既存側を実行する
$plan = go run ./tools/readme-bdd -discover -list -changed-path <変更したリポジトリ相対パス> -json | ConvertFrom-Json
# 1) 変更した側: $plan.selection.candidates の各例を、その文書の sectionSha256 を付けて -case で再実行する
# 2) 既存機能側: $plan.selection.notSelected を含む全例を -discover で実行する
go run ./tools/readme-bdd -discover

# 採用・置換で、変更したパスがすべて例に名指しされていることを要求する
go run ./tools/readme-bdd -discover -list -changed-path <変更したリポジトリ相対パス> -require-match
```

`-list` は `tei.readme-bdd.catalog/v0` のJSONを返します。制約表の出典と例のID・行・種類・cwd・argv・expectを列挙するだけで、例のコマンドを起動せず、合否や網羅性は判定しません。例が `go test` の `-run` 等を指定するときは、その例を名指す再検証試験を追加し、全例回帰のCIで到達を確かめます。例自身のPASSだけで、その再検証試験まで動いたとは見なしません。`-changed-path`を使うと、明示リンクを介した候補を選びますが、これは依存探索でも変更影響の完全判定でもありません。未解釈のREADMEがある場合も選定範囲は部分的です。解析に失敗した文書は `errors` に載り、終了コード1になります。

`-list -changed-path <リポジトリ相対パス>` は、指定パスと、文書自身・出典欄全体が一つの単純な相対Markdownリンクである場合のリンク先・例の `argv` が名指すリポジトリ相対パスを照合します。`argv` は `cwd` を基準に解決し、`-` で始まる値・区切りを含む値・リポジトリ外へ出る値は使いません。Windowsの安全な相対パス区切り（バックスラッシュ）は `/` に正規化し、ドライブ指定・UNC・rooted・`..` を含むパスは拒否します。行アンカーは比較しません。複数パスを指定できます。正規化後に同じパスとなる指定は一つにまとめて照合します。`selection.candidates` は再検証候補と根拠、`unmatchedPaths` は解析できた文書の範囲で一致しなかった入力です。`selection.notSelected` は、解析できた文書のうちどの明示一致でも選ばれなかった例です。 `selection.cases` は根拠を問わず再検証すべき例の一覧で、同じ例は一度だけ現れます（`candidates` は根拠ごとの内訳なので同じ例が複数の根拠で現れます）。 文書をまたぐ計画でも、各例はその文書の `sectionSha256` と組にして再実行できます。候補と `notSelected` は重複せず、解析できた全例を二つに分けます。前者は変更した側の再検証に、後者は既存機能側の回帰確認に使えます。根拠 `basis` は `readme`・`provenance-link`・`argv-path`（argvが名指すパスと一致）・`argv-dir`（argvが名指すディレクトリの下）の四つです。`argv` の一致はその例がそのパスを入力に使うという名前レベルの手掛かりであり、変更が観測結果を変える証明ではありません。 同一の計画は特定の適用先に依存せず、在庫台帳のように例が作業領域を入力に名指す別の適用先でも、変更した側の例を選んで同じ節ピンで再実行できます。ただし `notSelected` は「影響を受けない」証明ではなく、既存側も実行して初めて確かめられます。一致しないことは影響がない証拠ではありません。`-require-match` を付けると、解析できた全例の範囲で、指定したすべてのパスが少なくとも一例に一致することを要求します。一致しないパスがあれば、計画JSONを出した後に終了コード1で失敗します。解析に失敗した文書がある場合は、パスの不一致ではなく解析失敗を理由にします。この要求は「変更したパスが例に名指しされている」ことの確認であり、影響範囲や既存機能の無事の証明ではありません。リンク先を読まず、依存を推論せず、例は実行しません。

`-case` は一つの `-readme` 内のIDに完全一致し、`-expect-section-sha256` が必須です。`-list` で得た節全体のハッシュを渡します。文書全体を解析して選択したIDと完全一致の後、ハッシュが同じ場合だけ、その例を実行します。未知のIDや古いハッシュでは起動せずに失敗します。JSONでは `selectedCase` と、他の例がある場合は `excludedCases` が対象範囲を示します。除外した例に合否は付きません。照合対象はBDD節だけで、DSL・外部Expected・実行環境の同一性は保証しません。これは実行前の比較であり、比較後のREADME同時編集をロックしたり、同時変更を拒否したりはしません。

終了コードは、選んだ例がすべてPASSなら0、一つでもFAIL・ERROR・解析失敗なら1、引数の誤りなら2です。`-json` は `tei.readme-bdd.reports/v0` をstdoutへ出し、失敗の内訳（制約ID・例・行・期待・実測・差分）を含みます。

`-root` を省略すると、カレントディレクトリから上へ `go.mod` を探してリポジトリのルートを決めます。`-default-timeout` は `timeoutSeconds` を省略した例へ適用する秒数です（既定120、上限600）。

## READMEに置く形

`## 振る舞い仕様（README駆動BDD）` の節に、三列の制約表と `tei-readme-bdd` フェンスを置きます。

| 欄 | 必須 | 意味 |
| --- | --- | --- |
| `format` | ○ | `tei.readme-bdd/v0` だけを受理する |
| `caseId` | ○ | README内で一意。`[A-Za-z0-9][A-Za-z0-9._-]*` |
| `constraint` | ○ | 制約表の `制約ID` を指す。例の無い制約は拒否する |
| `kind` | ○ | `normal`・`boundary`・`error` |
| `cwd` | | リポジトリのルートからの相対パス。既定 `.`。リポジトリの外へ出られない |
| `argv` | ○ | シェルを介さず実行する。実行ファイルは `go`・`node`・`python`・`python3` に限る |
| `timeoutSeconds` | | 既定120、上限600 |
| `requires` | | 実行前提。`env` に空でない値を必要とする環境変数名（`[A-Z_][A-Z0-9_]*`）、`reason` に用途を書く。値は書かない |
| `expect` | ○ | 独立Expected。終了コードだけの期待は拒否する |

`expect` は次の観測を組み合わせます。

| 欄 | 意味 |
| --- | --- |
| `exitCode` | 終了コードの完全一致 |
| `exitNonZero` | 正常に終了して正の終了コードを返すこと（`exitCode` と排他）。終了コードを得られない異常終了はERROR |
| `stdoutJSONSubset` | stdout全体をJSONとして読み、示した欄がすべて一致すること。列挙していない欄は契約に含めない。数値は十進数として正確に比較する |
| `stdoutJSONArrayContains` | `path` の配列に、`match` の部分一致を満たす要素が一つ以上あること。配列の件数・順序は契約に含めない。`path` はオブジェクトのキーを `.` で並べ、配列索引・ワイルドカードは書かない。`match` 内の配列は件数・順序まで一致させる |
| `stdoutContains` / `stdoutNotContains` | 文字列の存在・不在 |
| `stdoutEndsWith` | 末尾の空白を除いた末尾一致 |
| `stdoutEmpty` | stdoutが空であること |
| `stderrContains` | stderrの文字列存在 |

JSON数値は浮動小数点に丸めず比較します。`1`・`1.000`・`1e0` は同値ですが、数値の `1` と文字列の `"1"` は異なります。正確に変換できない場合は不一致とし、`stdoutJSONSubset` の配列は要素数と順序も照合します。`stdoutJSONArrayContains` は配列全体の件数・順序を契約にしない代わりに、`match` の欄（およびその中の配列）が一件の要素で一致することを要求します。

## fail-closedで拒否する条件

- READMEが読めない、節が無い、節が複数ある、フェンスが閉じていない。
- `tei-readme-bdd` ブロックが節の外にある、例が0件、JSONが壊れている、未知の欄がある。
- `caseId` の重複、制約表に無い制約ID、例が無い制約、制約表が3列未満。
- `cwd` がリポジトリ外（symlinkを解決した後）、`argv[0]` が許可外またはパス区切りを含む。
- `exitCode` と `exitNonZero` の同時指定、出力の期待が無い、空の期待文字列。
- タイムアウト、実行不能、出力が4MiBを超えて切り詰められた場合。

## 結果の見方

`-json` の `reports[].cases[]` は次を持つ。

- `status`: `PASS`・`FAIL`・`ERROR`・`NOT RUN`。`-case` の単独再実行結果は `reports[].selectedCase` と `excludedCases` に対象範囲を明示する。`requires.env` の値が未設定または空白のみならコマンドを起動せず、`notRunReason` に理由と不足した変数名を記録する。`actual` は付かない。
- `executed` は子プロセスを起動できたかを示す。要約は `executed` と `notRun` を別に数える。起動不能は `ERROR` であり、どちらにも数えない。
- テキストの全体判定は、失敗・エラーが優先される。失敗・エラーがなければ、未実行のみは `NOT RUN`、実行と未実行が混ざれば `PARTIAL`。どちらも既定の終了コードは0だが、全例の `PASS` を意味しない。実行必須の受入では `-require-all` を指定する。`NOT RUN` が1件でもあれば終了コード1となり、各例の `NOT RUN` と理由は保持する。
- 環境変数が存在することは、接続・認証・試験データの準備を証明しない。設定後の接続失敗を、この宣言で `NOT RUN` には変えない。`requires.env` を持つ例は、子プロセスの出力に資格情報が含まれ得るため、出力の末尾と個別の比較差分をレポートに載せない。終了コード・バイト数・ハッシュは保持する。
- `line`: ブロックの開始行。`sectionSha256`: 節全体のSHA-256。期待を変えたことが差分として見える。
- `expected` / `actual`: 期待と実測（終了コード・stdout/stderrの保持範囲のSHA-256・末尾・バイト数）。各streamは先頭4 MiBまで保持し、超過はFAILとする。超過時の末尾は保持部分の末尾で、全出力の証拠ではない。
- コマンドの終了・期限到達後、子孫が出力パイプを保持する場合の待機を1秒に制限する。ErrWaitDelayはERRORとする。ただし非ゼロ終了ではGoのExitErrorが優先される場合があり、取得できた出力の照合は全出力の完全性を保証しない。プロセスツリー全体の停止・副作用の取消しも保証しない。
- `failures`: 不一致の内訳。`error`: 実行不能・タイムアウトの理由。

## 試験

```bash
go test ./tools/readme-bdd -count=1
gofmt -l tools/readme-bdd/*.go
go vet ./tools/readme-bdd
```

`*_test.go` は、正常な解析とfail-closed拒否、独立Expectedの一致・不一致、プロセス起動失敗とタイムアウト後の扱い、JSON封筒、README変更時のsection-pin拒否、未知/不正な単独再実行引数を固定する。`catalog_test.go` と `changed_paths_test.go` は、例の列挙、provenance候補の範囲、曖昧/敵対的なpath、プロセスを起動しないことを固定する。`TestDiscoveredRepositoryReadmesPass` は、登録下限を名指す例が全て見つかりPASSすることを要求する。 `Fuzz*` は `-changed-path` の正規化（受理値のリポジトリ内包含・冪等）と、選定がパス名の結合に留まることを、通常の `go test` で種を実行し `-fuzz` で探索する。

**新しい文書に節を足すと、`-discover` と `TestDiscoveredRepositoryReadmesPass` が自動で拾う。** 実行対象の登録一覧は無い。既存11適用先の38例は検証範囲が縮まらないよう回帰下限として名指しする。節を持つ文書が一つも見つからない場合や、節の解析に失敗する場合は、検査対象0件の成功ではなく失敗になる。
全体ヘルスチェックは発見した契約を実行するが、docs-onlyの検査経路ではBDDの実行を保証しない。

## 限界

- `stdoutJSONSubset` は列挙した欄の一致だけを言う。列挙していない欄の意味は契約ではない。
- サブプロセスのファイル書込み・DB更新・ネットワーク呼出しの不在は検査しない。
- タイムアウト後も子プロセスが残る場合の完全な後始末は保証しない。
- READMEの例を削除・緩和する変更は、このツールだけでは防げない。既存例の名指し回帰下限と、全例の件数下限（`TestDiscoveredRepositoryReadmesPass`の`minDiscoveredCases`）、制約・期待の変更レビューで検出する。件数下限を下げる変更は、置換などで例を減らす意図を同じ変更に書く。改名・移動は件数を変えないため、名指し回帰下限と差分レビューで扱う。新規適用先の実行登録は不要。
- リポジトリにコミットされたREADMEは信頼された入力として扱う。ローカルの `-discover` は未追跡の通常Markdownも含むため、信頼済み作業ツリーでのみ実行する。Markdownの非通常ファイル（シンボリックリンクなど）は拒否する。このツールはサンドボックスではない。

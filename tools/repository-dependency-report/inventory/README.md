# tools資産の初期棚卸し

[#6105](https://github.com/hat47x/tei-platform/issues/6105) のS0-Aの最初の範囲です。既存の親コマンドの出力は変更しません。

リポジトリのルートで実行します。

```sh
go run ./tools/repository-dependency-report/inventory -root . > /tmp/tei-tool-inventory.json
go test -count=1 ./tools/repository-dependency-report/inventory
```

現在のHEADを一度確定し、Gitの置換オブジェクト（`refs/replace/`）を無効にして、そのコミットのツリーとファイルを読みます。作業ツリー、index、未追跡ファイルは対象外です。出力は決定的なJSONで、`tools/` の直下項目と追跡entry数、READMEの表リンク、Workflowに現れる `tools/` パスの候補を示します。

- `tools/README.md` の表では、先頭セルがバッククォート付きリンクで、リンク先が `tools/` 配下を指す相対パスである行を対象にします。フラグメントを除いて直下項目を照合するため、`alpha#usage` は `tools/alpha` を指し、`#usage` のようなフラグメントだけのリンクは対象外です。
- Workflowの走査対象は、`.github/workflows/` 直下の追跡済み `.yml` と `.yaml` です。文字列候補の先頭のパス要素では `+` も名前の一部として扱います。コメント、path filter、run等に現れる文字列を同じように候補として記録します。
- 解決結果は直下項目の存在のみを表します。末端pathやワイルドカード、変数展開、実行条件は対象外です。
- Go import・モジュールやbuild tag、実行履歴、外部利用、実装完成度・保守判断は未観測です。候補のない資産を未使用とはみなしません。

次の増分で、既存の依存解析・モジュール範囲検査を利用して、観測された関係の種類と条件を追加します。生成した台帳をリポジトリに定期保存する必要はありません。

### Goモジュールの物理境界（S0-A2の第一増分）

`goModulePaths` は同じ固定コミットの全treeから通常ファイルとして追跡された go.mod のパスを列挙します。symlink・submoduleは含めません。fixtureやvendor内の候補も含み、実効モジュール・宣言の妥当性・import解決・検証対象は判定しません。検証条件の正本は repository-module-scope のままです。既存JSON項目は維持し、新規項目のみ追加します。

`goSources` は同じtreeの通常の追跡 `.go` ファイルを列挙し、最も近い祖先ディレクトリの通常の `go.mod` を `moduleFile` として記録します。該当しない場合は省略します。`test` は `_test.go` の名前による分類だけです。vendor、testdata、build tag付きファイルも含み、実際のpackage選択・module宣言・import解決は未観測です。

### Go import構文の追加観測（任意）

```sh
go run ./tools/repository-dependency-report/inventory -root . -go-imports > /tmp/tei-tool-imports.json
```

`goImports` は明示指定時だけ出力します。固定treeが指す通常のGo blobを `git cat-file --batch` で一括取得し、Go標準パーサの ImportsOnly でimport文字列と物理行を記録します。`//line`による行の読み替えは行いません。各sourceは `parsed-imports` または `parse-error` を持ち、後者を「参照なし」と解釈しません。Git読取り失敗は全体のエラーです。現実装は一括取得したblobをメモリに置くため、大規模repoのピークメモリと時間は未計測です。Goモジュール宣言・実効解決・build tag・go:embed・配布物からの物理除外・実行利用はまだ観測しません。CLI/MCP/Studioの共通投影や既存architecture-checkを置き換えるものではありません。

### モジュール名の候補

`goModuleNameCandidates` は固定コミットの通常の go.mod から単一行の module 宣言を限定的に抽出します。引用符付き表記にも対応し、`literal-candidate`、`not-found`、`unsupported`、`ambiguous` を区別します。go.mod全体の文法検証ではなく、ブロック内の記述なども誤候補になり得ます。実効的なモジュール解決は引き続き未観測です。新規依存ライブラリは追加しません。

`-go-imports` は `goImportCandidates` も出力します。モジュール名候補と所属ディレクトリの相対パスから構成した名前をimport文字列と完全一致で照合し、通常の非test Goファイルがあるディレクトリを列挙します。同名候補はすべて保持し、候補なしは外部依存・未使用の確定ではありません。vendor/testdata、build条件、package名、replace、workspaceは未解決です。構文解析失敗は元のgoImportsで確認します。

### tools資産間の参照候補集約

`toolImportCandidateEdges` は `-go-imports` 指定時のみ出力します。tools内は直下資産、外部はソースディレクトリ単位で、少なくとも片端がtools内の異なるノード間のimport候補を集約します。同じimport箇所から同一資産への複数候補は一度だけ数え、非test・test・複数候補の箇所数を保持します。非testは本番利用の証明ではありません。自己参照、候補なし、解析失敗はこの集約には含まれず、元の観測結果で確認します。削除や移管の自動判定には使いません。

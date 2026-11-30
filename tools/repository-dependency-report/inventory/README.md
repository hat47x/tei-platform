# tools資産の初期棚卸し

[#6105](https://github.com/hat47x/tei-platform/issues/6105) のS0-Aの最初の範囲です。既存の親コマンドの出力は変更しません。

リポジトリのルートで実行します。

```sh
go run ./tools/repository-dependency-report/inventory -root . > /tmp/tei-tool-inventory.json
go test -count=1 ./tools/repository-dependency-report/inventory
```

現在のHEADを一度確定し、そのGit treeと同じ版のファイルだけを読みます。作業ツリー、index、未追跡ファイルを混ぜません。出力は決定的なJSONで、直下項目と追跡entry数、READMEの限定された表リンク、各Workflowの文字列としてのtoolsパス候補を示します。履歴やコードを書き換えません。

- README表の対象は先頭セルがバッククォート付きリンクである行です。本文やリンク末端の存在は検査しません。
- Workflowの文字列はコメント、path filter、run等をまだ区別しません。呼出しの確定ではありません。
- 解決結果は直下項目の存在のみを表します。末端pathやワイルドカード、変数展開、実行条件は対象外です。
- Go import・モジュールやbuild tag、実行履歴、外部利用、実装完成度・保守判断は未観測です。候補のない資産を未使用とはみなしません。

次の増分で、既存の依存解析・モジュール範囲検査を利用して、観測された関係の種類と条件を追加します。生成した台帳をリポジトリに定期保存する必要はありません。

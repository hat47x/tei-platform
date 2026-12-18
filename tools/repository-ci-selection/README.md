# repository-ci-selection

ワークフローが `-run` で**何を選んでいるか**を、一つのカタログへ書き出す道具。

## なぜ要るか

CI の試験選択は**正規表現**であるため、YAML を読んで「このジョブが走らせる試験」を知ることはできない。

```
-run '^Test(R[1-6]|B[1-3])'                      ← 9件を名指す
-run '^(TestOrgAxisAsOf(ActualPostgres|…OptIn)$' ← 名前を断片から合成する
```

この道具は、それらの式を**リポジトリの試験名の目録**に対して評価し、展開した選択を1ファイル（`testdata/ci-selection-catalog.json`）へ書く。レビューは1ファイルを読めばよく、`-run` を単一源から生成する次の段階（[#8515](https://github.com/hat47x/tei-platform/issues/8515)）には、まず現状を写したカタログが要る。

**旗を付けない既定の実行は何も変えない。** カタログを書く（現在のワークフローから写し直す）のは `-catalog-out`、コミット済みワークフローがカタログからの生成物と一致することを調べるのは `-check`、ワークフローの `-run` と `required=` をカタログから書き換えるのは `-generate` である（対象はマーカーで囲んだ領域に限る）。**カタログは生成の入力であり、`-generate` はカタログを書き換えない**（#8515 PR3）。コミット済みワークフロー＝生成物は `TestCommittedWorkflowsMatchTheGeneratedSelections` がCIで検査する。**領域内を手で書き換えると落ちる。**

## 使い方

```
go run ./tools/repository-ci-selection -print
go run ./tools/repository-ci-selection -catalog-out testdata/ci-selection-catalog.json
go run ./tools/repository-ci-selection -check -catalog-out testdata/ci-selection-catalog.json
```

`-print` は要約（選択の数、どの選択も名指さない試験の数）を出す。`-catalog-out` はカタログを書く（移行・更新の明示操作）。`-check -catalog-out` は、コミット済みワークフローがそのカタログからの生成物と一致するかを読み取り専用で調べ、ずれていれば非0で終わる。`-generate -catalog-out` はカタログを読み、マーカー領域の `-run` と `required=` を書き換える（カタログ自体は書かない）。

## 読み方

- `selections[].pattern`: ワークフローの `-run` 引数（そのまま）。
- `selections[].tests`: その式が選ぶ試験名（名前順）。
- `selections[].package`: 生成領域が名指すパッケージ（領域の `go test` が走らせるパッケージ）。マーカーの無い選択には無い。生成は領域ごとにこのパッケージと `tests` を使う。
- `tests` が空の選択は、**改名などで選択が空振りしている**ことを意味する（`go test` は0件を選んでも `ok` を返すため、ジョブは緑のまま試験が走らない）。

リポジトリ全体の試験数は、この記録には**含めない**（`-print` は出す）。どこかに試験が1つ増えるだけでカタログが stale になるのは、選択の契約とは無関係なので避ける。この道具が stale と判定するのは、**`-run` が選ぶ試験の集合が変わったとき**だけである。

## 限界

- `-run` は**単一引用符で書かれたもの**だけを読む。変数経由の `-run` は読まない。
- **コメント行は読まない。** コメントに書かれた `go test` や `-run '…'` は選択にも実行にも数えない（生成マーカーの `# BEGIN/END generated: ci-selection …` は例外として読む）。
- 領域のコマンドは、次の**書き方**を読む（移行のときに生成が2行の形へ畳み込む）:
  - 1行: `go test … -run '…' … | tee "$log"`
  - 2行: 継続する `go test` の行（末尾のバックラッシュで次の行へ続く）と、`<パッケージ> | tee "$log"` の行（`2>&1` 付きも可）
  - 3行: フラグの行、`-run` だけの行、`<パッケージ> | tee "$log"` の行（`2>&1` 付きも可）
  - パッケージは最終行に書いても、`go test` の第1引数に書いてもよい（生成は最終行へ移す）。
- `go test ./pkg/...` のように**パッケージ全体**を走らせるジョブは、`-run` を持たないので、このカタログには「選択」として現れない。到達性の判定は `tools/repository-architecture-check` の DSN 到達性ガードが受け持つ（[#8494](https://github.com/hat47x/tei-platform/issues/8494)）。

## 生成（#8515 の後半）

カタログは「各 `-run` が何を選ぶか」の正本であり、**マーカーで囲んだ領域はカタログから生成**できます。

```yaml
          # BEGIN generated: ci-selection run "<いま書かれている -run 式>"
          go test -count=1 -v -timeout 15m -run '<式>' \
            ./cmd/tei | tee -a "$log"
          # END generated: ci-selection run "<いま書かれている -run 式>"
```

```bash
go run ./tools/repository-ci-selection -generate -catalog-out tools/repository-ci-selection/testdata/ci-selection-catalog.json
```

- 生成するのは**領域内の `go test` の選択式、ログへの追記指定、マーカー**。同じ式を使う別の領域があっても、各領域のフラグ（`-race`、`-count`、`-tags` など）は保持する。
- **タイムアウトは本文が述べたとおりにする。** `-timeout` があれば保持し、無ければ**無いまま**にする（移行が上限を捏造しない。ジョブの `timeout-minutes` に任せている step を壊さない）。
- **stderr の扱いも本文から読む。** `2>&1 | tee "$log"` の step は `2>&1 | tee -a "$log"` になり、移行で stderr の取り込みが消えない。
- **ログの扱いも生成される。** 最後の行は常に `<パッケージ> <任意の 2>&1> | tee -a "$log"` の形で書き出されるため、`| tee "$log"`（上書き）で書いていた step は、移行すると**追記に変わる**。移行の前に、その step が上書きを前提にしていないか確かめる。
- **`required=` もカタログから生成する**（下記）。名前は `requiredByWorkflow` に1箇所だけ書き、ワークフローの `required=(` ブロックは生成物になる。
- 式はカタログの `tests` から**決定的**に組み立てる：名前順・各名前を `^Name$` でアンカー。アンカーの無い式は `TestFoo` が `TestFooBar` にも一致するため、展開された試験名を明示する形へ変える。
- マーカーの名前は**生成後の式**へ書き換えるので、次の実行は新しい名前で領域を見つけ、同じ本文を作る（**1回で不動点**）。
- `-generate` は**カタログを書き換えない**。カタログは入力であり、名前を1か所（カタログの `tests`）で直すと、次の生成で領域の式が変わる。`TestCommittedWorkflowsMatchTheGeneratedSelections` が、コミット済みワークフロー＝カタログからの生成物をCIで検査する。**領域内を手で書き換えると落ちる。**
- カタログの `tests` に**実在しない試験名**を書くと `-generate` は拒む。`package` を書いた選択では、その試験が別パッケージで宣言されていても拒む（`validateCatalog`）。`./pkg/...` のような**サブツリー**を package に書いた領域は、その下で宣言された試験を取る。
- カタログを更新するのは `-catalog-out`（明示操作）である。領域を移行したら一度これを走らせ、`package` を記録させる。
- マーカーが対になっていない、カタログに無い式を名指す、領域のコマンドがパッケージを述べていない、はエラー。**`-run` を持たない（パッケージ全体の）コマンドも領域にはできない。**
- 移行は領域を1つずつ足すだけ。マーカーの無いワークフローは触らない。
## `required=` の生成

`required=( ... )` は「SKIPを成功と区別するために名前で要求する試験」の一覧です。ここも**カタログが正本**です。

```yaml
          # BEGIN generated: ci-selection required
          required=(
            'TestA'
            'TestB'
          )
          # END generated: ci-selection required
```

- 名前はカタログの `requiredByWorkflow.<workflow>` にだけ書く。生成は名前順・1行1名（差分が「どの名前が変わったか」を示す）。
- `TestX/case` のような**サブテスト名**も要求できる（`-run` は親試験を選ぶので、同じワークフローの選択に親の名前があることを `TestEveryRequiredNameIsSelectedByItsWorkflow` が検査する）。
- `required` 領域が空のカタログ（0名）は拒否する——名前で何も要求しないとSKIPが緑に見える。
- ランナーの `required=()` を読む行（`for name in "${required[@]}"` など）は手書きのまま。
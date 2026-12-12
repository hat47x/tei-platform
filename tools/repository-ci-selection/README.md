# repository-ci-selection

ワークフローが `-run` で**何を選んでいるか**を、一つのカタログへ書き出す道具。

## なぜ要るか

CI の試験選択は**正規表現**であるため、YAML を読んで「このジョブが走らせる試験」を知ることはできない。

```
-run '^Test(R[1-6]|B[1-3])'                      ← 9件を名指す
-run '^(TestOrgAxisAsOf(ActualPostgres|…OptIn)$' ← 名前を断片から合成する
```

この道具は、それらの式を**リポジトリの試験名の目録**に対して評価し、展開した選択を1ファイル（`testdata/ci-selection-catalog.json`）へ書く。レビューは1ファイルを読めばよく、`-run` を単一源から生成する次の段階（[#8515](https://github.com/hat47x/tei-platform/issues/8515)）には、まず現状を写したカタログが要る。

**何も変えない**。ワークフローは編集せず、カタログをコミット済みの写しと比べるガードもまだ無い（`-check` はその比較だけを行う）。

## 使い方

```
go run ./tools/repository-ci-selection -print
go run ./tools/repository-ci-selection -catalog-out testdata/ci-selection-catalog.json
go run ./tools/repository-ci-selection -check -catalog-out testdata/ci-selection-catalog.json
```

`-print` は要約（選択の数、どの選択も名指さない試験の数）を出す。`-catalog-out` はカタログを書く。`-check` は書き直したカタログと指定ファイルの一致を調べ、ずれていれば非0で終わる。

## 読み方

- `selections[].pattern`: ワークフローの `-run` 引数（そのまま）。
- `selections[].tests`: その式が選ぶ試験名（名前順）。
- `tests` が空の選択は、**改名などで選択が空振りしている**ことを意味する（`go test` は0件を選んでも `ok` を返すため、ジョブは緑のまま試験が走らない）。

リポジトリ全体の試験数は、この記録には**含めない**（`-print` は出す）。どこかに試験が1つ増えるだけでカタログが stale になるのは、選択の契約とは無関係なので避ける。この道具が stale と判定するのは、**`-run` が選ぶ試験の集合が変わったとき**だけである。

## 限界

- `-run` は**単一引用符・単一行**の形だけを読む。折り返した `-run` や変数経由の `-run` は読まない。
- `go test ./pkg/...` のように**パッケージ全体**を走らせるジョブは、`-run` を持たないので、このカタログには「選択」として現れない。到達性の判定は `tools/repository-architecture-check` の DSN 到達性ガードが受け持つ（[#8494](https://github.com/hat47x/tei-platform/issues/8494)）。

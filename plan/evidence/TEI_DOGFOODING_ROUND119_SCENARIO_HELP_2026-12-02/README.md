# tei scenario とその5 action すべてで -h / --help が動かなかった（2026-12-02、第119ラウンド）

- 解消: [#6564](https://github.com/hat47x/tei-platform/issues/6564) を**同ラウンドで起票して実装解消**
- 前段: [第118ラウンド](../TEI_DOGFOODING_ROUND118_MODEL_LOCATE_SEARCH_LIMITS_2026-12-02/README.md)
- 状態: **`scenario` が他のコマンドと同じ help 規則に揃った。**

## 1. 目的

未使用の面 `scenario` を使い、**コマンド一覧の `tei commands` に載らない面**の発見性を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `debd51bb8`（`origin/main`） |
| 修正前CLI | `sha256:f2e97899a06d528b42678952ef7294c5ba31c6ebf09a906b6515df90242b100a` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（修正前）

```text
tei scenario -h          -> stderr: unsupported scenario action "-h"     exit=1
tei scenario --help      -> stderr: unsupported scenario action "--help"  exit=1
tei scenario verify -h   -> stderr: flag: help requested                 exit=1
tei scenario generate/translate/run/check -h -> すべて同じ                exit=1
tei scenario             -> stderr: scenario requires verify, generate, ...  exit=1
```

**比較: `tei model locate -h` → stdout に usage、exit 0。**

## 4. 原因

`main.go:89-95` が `scenario` を shared FlagSet の help 処理より前に dispatch する。`runScenarioCommand`（`scenario.go:37`）は `args[0]` を action として switch し、`-h` は default に落ちる。

action 側は `flag.NewFlagSet(..., flag.ContinueOnError)` + `flags.SetOutput(io.Discard)` を使い、`flags.Parse` の `flag.ErrHelp` をそのまま error として返す。**help の出力は discard され、メッセージだけが stderr に出る。**

## 5. 影響

`scenario` は **5 action・13フラグ**を持つ:

| action | 読むフラグ |
| --- | --- |
| verify | `-scenario -workspace` |
| generate | `-scenario -workspace` |
| translate | `-scenario-md -scenario-id -workspace` |
| run | `-scenario -workspace -step -scenario-sha256 -world-sha256 -plugin-lock-sha256 -operator-selection-sha256 -fixture-sha256` |
| check | `-scenario -workspace -plan` |

**どのフラグがどの action で有効かは、コードを読まなければ分からない。** 利用者は失敗メッセージから逆算するしかない。

## 6. 修正

1. `scenario -h` / `--help` / `-help` → 5 action・action ごとのフラグ表・全フラグを stdout に出して exit 0
2. `scenario <action> -h` → その action の usage と `reads:` を stdout に出して exit 0
3. 引数なし・未知 action は従来どおり error（exit 1）のまま。**未知 action のメッセージに action 一覧を足した**

`isScenarioHelp` は `-h`・`--help`・`-help` のみをhelpと見る（`-scenario` や `verify` は通す）。

## 7. 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | command レベルの help 拦截を外す | **FAIL** `--help exited 1` |
| M2 | `flag.ErrHelp` 分岐を無効化 | **FAIL** `scenario run -h exited 1, stderr=flag: help requested` |

M2 の最初の変異は `errors` が未使用になり build failed。**`false && errors.Is(...)` に作り直した**（壊れた変異は証拠にならない）。

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| scenario 関連全試験（既存 + 新規） | ok |
| `go build ./...` / `go vet ./cmd/tei` | clean |
| `./cmd/tei`（full） | 実行中 |
| CI gate（`--fast`） | PR作成前に実行 |

## 9. NOT RUN

- `scenario verify/generate/run` の実実行（実 Workspace・実 Scenario ファイルが必要）。
- 実DB・実Provider、HTTP・Desktop。

## 10. 位置付け

**「他のコマンドは help を出すのに、1つだけ出さない」非対称を見つけた回**である。`tei commands` は `selected-read-only-commands` という厳選集合なので `scenario` が載らないことは設計どおりだが、**載らないコマンドほど help が要る**。help が無いと action とフラグの対応は失敗メッセージから逆算するしかなかった。

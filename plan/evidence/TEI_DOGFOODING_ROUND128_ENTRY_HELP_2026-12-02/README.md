# 入口のヘルプ（`tei -h` / `tei help`）が「unknown command」で返っていた（2026-12-02、第128ラウンド）

- 解消: [#6612](https://github.com/hat47x/tei-platform/issues/6612)（前段の Spec Issue）の**実装面の一部を解消**
- 前段: [第127ラウンド](../TEI_DOGFOODING_ROUND127_INDEX_AND_DUPLICATE_NAME_2026-12-02/README.md)
- 状態: **入口の4綴りすべてが usage・`tei commands`・例を stdout・exit 0 で返すようになった。**

## 1. 目的

未使用の面 **入口自身**（コマンドではなく `tei` 単体）を検証した。**最初に打つもの**が壊れているかを見るためである。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `63af1358c`（`origin/main`） |
| 修正前CLI | `sha256:722139c484a237e1e9999d9e8792f442964ef8e682826f1e940124e6705481a0` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（修正前）

```text
tei -h        -> stderr: unknown command "-h"  + usage      exit 2
tei --help    -> stderr: unknown command "--help"          exit 2
tei help      -> stderr: unknown command "help"             exit 2
tei           -> stderr: usage（約60コマンドを1行に並べる） exit 2
```

**一方 `tei model locate -h` は usage を stdout・exit 0 で返す。**

つまり**サブコマンドのヘルプは動くのに、入口のヘルプが「コマンドが存在しない」**という状態だった。#6185 の教訓（「`-h` を INVALID_ARGUMENT で返すと普通の探索が間違いに見える」）は**サブコマンドだけに適用され、入口には及んでいなかった**。

## 4. 影響

利用者が最初に打つ `tei -h` か `tei help` が、**両方ともエラーで返る。** issue #6612 が指摘する通り:

- `usage:` の行は約60のコマンド名を1行に並べるだけで、**どれが読み取り専用か**（`tei commands` は32件について答える）
- **最初に何を試せばよいか**
- **どこが製品到達点か**

を何も言わない。

## 5. 修正

`cmd/tei/main.go` の `main()` 先頭で入口ヘルプを攔ち、`cmd/tei/cli_commands.go` に `isEntryHelp` と `entryHelpText` を追加した。

```text
usage: tei <...全コマンド...> [options]

Run a command with `-h` to read its own flags, for example:
  tei validate -h

`tei commands` lists the read-only commands this CLI advertises,
with each one's required flags and output shape.

A command name this CLI does not dispatch is refused.
```

**`tei commands` が32件についてはもう答えているので、ここで同じ一覧を繰り返さず指すだけにした。** 2箇所に一覧を持つと漂む（#2333 の教訓）。

## 6. 実測（修正後）

| 入力 | 結果 |
| --- | --- |
| `tei -h` / `-help` / `--help` / `help` | **exit 0**・stdout に usage と `tei commands` と例・stderr 空 |
| `tei`（引数なし） | 従来どおり stderr・exit 2 |
| `tei no-such-command` | 従来どおり `unknown command "no-such-command"`・exit 2 |
| `tei model locate -h` | 従来どおり（サブコマンドのヘルプはそのまま） |
| `tei version` | 従来どおり動く |

## 7. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 入口 dispatch を消す（出荷時の状態） | **FAIL** `help exited 2, want 0 (stderr=unknown command "help"` |
| M2 | `tei commands` の言及を消す | **FAIL** `-help does not say tei commands` |

## 8. 併せて足した試験

`cmd/tei/cli_entry_help_test.go`（4ケース）:

1. 4綴りすべて exit 0・stderr 空・`usage: tei <` 始まり・`usage: usage:` の二重なし・`tei commands` と `tei validate -h` を含む
2. `-h` は unknown command を含まず、**本当の未知コマンドは拒否される**
3. `tei model locate -h` は従来どおり
4. `tei version` は従来どおり動く

**M1 は「出荷時の状態そのもの」を変異にしているため、この試験が当初の欠陥を確実に捉える。**

## 9. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- #6612 の**プロジェクトテンプレート**に関する要求（このPRはヘルプ面のみ）。
- `tei commands` が載らない約30コマンドの個別説明（別の判断）。

## 10. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: 本ラウンドは依頼しなかった（前ラウンドまで usage limit が継続）。

## 11. 位置付け

**「最初に打つものが壊れている」を見つけた回**である。#6185 でサブコマンドの `-h` を直したが、**入口には及んでいなかった**。教訓は「ヘルプは全階層で動くべき」であり、私は1階層だけ直して満足していた。

**`tei commands` を繰り返さず指すだけにした**のは、一覧を2箇所に持ちたくなかったからである（#2333）。

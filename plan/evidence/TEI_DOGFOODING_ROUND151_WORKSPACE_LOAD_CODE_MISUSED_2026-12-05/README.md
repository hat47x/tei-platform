# `WORKSPACE_LOAD_FAILED` が Workspace 以外のファイルの open 失敗にも使われている（2026-12-05、第151ラウンド）

- 起票: [#7053](https://github.com/hat47x/tei-platform/issues/7053)
- 前段: [第149ラウンド](../TEI_DOGFOODING_ROUND149_FORMAT_GUIDANCE_CONTRADICTS_2026-12-05/README.md)
- 状態: **catalogue が47コマンドに増えたので新しい2件を総なめし、失敗コードの誤用を見つけた。**

## 1. 目的

catalogue が **45 → 47 コマンド**に増えた。**新しく載った2件（`plugin-package-materialize`・`plugin-version-compatibility`）を総なめした。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `c066d6eae`（`origin/main`） |
| CLI実行物 | `sha256:0583428b606d0a62d554a43d8c49d256394bfe3a20092131e8fcf3b97546f3f4` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 成立していたこと

**必須フラグは名指しされる:**

```text
plugin-package-materialize requires -build-intent, -build-catalog and -out
plugin-version-compatibility requires -package
```

**存在しないパスは正直に報告される**（`open ...: no such file or directory`）。

**`-write`（既定 true）は「dry run で検証だけ」と広告されている。**

## 4. `effect: "read-only"` と `writeFlags` は矛盾しない（私の疑いが誤り）

3つのコマンドが `writeFlags` を持ちながら `effect: "read-only"` と広告していた:

| コマンド | `writeFlags` |
| --- | --- |
| `view` | `-operation-log`・`-lifecycle-state` |
| `plugin-package-materialize` | `-out` |
| `rea-evidence` | `-request-out` |

**私はこれを矛盾と疑ったが、契約の定義を読むと矛盾ではなかった。** `cmd/tei/cli_contract.go:76`:

```go
// WriteFlags names the flags that make the process create or modify a file,
// and where. `effect: "read-only"` means the command does not change the
// canonical meaning; it does not mean the process writes nothing (#3182).
// A caller that needs "no file writes at all" must also check that none of
// these flags was passed.
```

**そして `cmd/tei/cli_discovery_write_flags_test.go:22` の `TestDiscoveryWriteFlagsMatchObservedFileEffects` が #3182 として固定している。**

**`effect: "read-only"` は「正準な意味を変えない」であり、「ファイルを書かない」ではない。** **私の前提が誤りだった。** 第140ラウンド（3つの契約の形）と同じ形の誤りである。

## 5. 見つけた欠陥: `WORKSPACE_LOAD_FAILED` の誤用

```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/x.sb1: no such file or directory"}

$ tei plugin-package-materialize -build-intent /nonexistent/a.json \
    -build-catalog /nonexistent/b.json -out /tmp/x
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/a.json: no such file or directory"}
```

**`-package` は SB-1 パッケージのバイト列、`-build-intent` は JSON であり、どちらも Workspace ではない。** それでも `WORKSPACE_LOAD_FAILED` が返る。

### 既存のコマンドでも同じ（grep の実測）

```text
cmd/tei/cli_business_procedure.go:112  failBusinessProcedure(resultCodeWorkspaceLoadFailed, ...)
cmd/tei/cli_document_draft.go:64        return "WORKSPACE_LOAD_FAILED", 2
cmd/tei/cli_inspect.go:136              failure.Code = "WORKSPACE_LOAD_FAILED"
cmd/tei/cli_model.go:82/179/260/386     code = "WORKSPACE_LOAD_FAILED"
cmd/tei/cli_relation_query.go:81        Code: "WORKSPACE_LOAD_FAILED"
```

**少なくとも8箇所。**

### 文書化されている意味は Workspace 固有

`docs/getting-started.md:68`（`formatVersion` が無いと `WORKSPACE_LOAD_FAILED`）・`:156`（YAML の表に無い書き方は `WORKSPACE_LOAD_FAILED`）。**`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` も各コマンドの失敗コード表に載せている。** **「Workspace 以外にも使う」とはどこにも書かれていない。**

### 影響

1. **呼び手は「Workspace が壊れている」と誤解する。** `-package` が無いだけなのに Workspace を疑う。
2. **「Workspace の読み込み失敗」と「指定ファイルが無い」は別の対処を要する。**
3. **終了コード2は同じなので、コード名で分岐する呼び手だけが誤る。つまり「正しく書かれた呼び手」ほど誤る。**

## 6. 提案（issue に記載）

**(a)** Workspace 以外の入力の open 失敗には別のコード（例 `INPUT_LOAD_FAILED`）。
**(b)** 既存8箇所を「その入力が Workspace か」で分類し直す。
**(c)** 「どのコードがどの入力を指すか」を試験で固定する。

## 7. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- **`plugin-version-compatibility`・`plugin-package-materialize` の成功経路**（有効な SB-1 パッケージ・BuildIntent がこの環境に無い）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 8. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 9. 位置付け

**「catalogue が増えた分を総なめしたら、失敗コードの意味のずれが出た回**である。

**そして、その前に私が疑った `effect`/`writeFlags` の矛盾は、契約を読むと矛盾ではなかった。** **第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「意味が重複して見える＝誤用とは限らない」** —— **どちらも、まず定義を読む。**

**ただし失敗コードの方は、定義（文書）と実装がずれていた。** **「疑わしい」と思ったら定義を読み、定義と実装が違えば起票する。** 疑いだけで起票すると #7043 の `README 19` のような誤報になる（第147ラウンド）。

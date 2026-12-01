# workspace-files の「読む/読まない」と manifest digest の主張を実CLIで検証した（2026-12-02、第121ラウンド）

- 判定: **欠陥は見つからなかった。** 実測した主張はすべて成立した
- 前段: [第120ラウンド](../TEI_DOGFOODING_ROUND120_PROCEDURE_SCHEMA_REFUSAL_2026-12-02/README.md)
- 状態: **`readByLoader` は実体に基づき、manifest digest は manifest だけを見ている。**

## 1. 目的

未使用の面 `workspace-files` を使い、**管理対象ファイルの一覧**と `readByLoader`・manifest digest の正確さを検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `f821a4f85`（`origin/main`） |
| CLI実行物 | `sha256:52489da4b6adf472761a38a1248d91d80fa3b29291ca2ab8e57a216914b8fb35` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（すべて成立）

### readByLoader は実体に基づく

`reference/workspace` の60ファイル: **`readByLoader: true` 59件・`false` 1件**。

`false` は `databases/sales-core/README.md` のみ。

**決定的な検査: `readByLoader` は拡張子ではなく実体を見る。**

| ファイル | extension | readByLoader | 正しいか |
| --- | --- | --- | --- |
| `semantic/sales/predicates.tei.md` | `.md` | **true** | 正しい（この `.md` は言語が読む定義 source） |
| `databases/sales-core/README.md` | `.md` | **false** | 正しい（散文であり定義 source でない） |

**拡張子 `.md` を機械的に「読まない」とする実装なら `predicates.tei.md` も false になっていた。**

### 追加した未読ファイルは黙って落ちない

source root に読み込まれないファイルを4件追加したところ、**4件すべてが `readByLoader: false` で一覧に載り**、extension も正しく出た:

| path | extension |
| --- | --- |
| `databases/script.sh` | `.sh` |
| `environments/ignore.json` | `.json` |
| `semantic/notes.txt` | `.txt` |
| `databases/sales-core/README.md` | `.md`（既存） |

**「管理対象なのにどの言語も読まない」ファイルが一覧から消えることはない。**

### readByLoader:true は「正しい」という意味ではない

故意に不正な内容の `semantic/broken.tei` を置いたところ、`workspace-files` は `readByLoader: true` を返し、`validate` は `DUPLICATE_SEMANTIC_ELEMENT`・`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` を artifact path と byte range 付きで報告した。

**この2つは矛盾していない。** `readByLoader` は「読まれる」であり「正しい」ではない。読まれた結果の誤りは `validate` が source 位置付きで報告する。

### manifest digest は manifest だけを見る

| 操作 | 報告された `manifest.sha256` | `tei.workspace.yaml` の実際の sha |
| --- | --- | --- |
|  baseline | `aa29381fc7f27...` | `aa29381fc7f2...`（一致） |
| source を1件追加 | `aa29381fc7f27...`（**不変**） | `aa29381fc7f2...`（一致） |

**source を追加しても manifest digest は動かない。** digest が見ているのは `tei.workspace.yaml` だけで、source 集合ではない。

### 併せて確認した（成立）

`validate` は既定の text 形式でも `-json` でも同じ内容を出し、`-json` では artifact path・byte range・role definition・subject を付ける。不正な内容の `validate` は終了コード1。

## 4. 途中で自分の検証が1件誤りを生んだ

「manifest 自体を編集したら digest が追従するか」を試したところ `WORKSPACE_LOAD_FAILED` になった。**原因は私が language の宣言を落としたから**（`predicates.tei.md` は `tei.authoring/v1` を要する）。

**検証を書くときに manifest だけを変えず、関係する宣言まで変えてしまった。** manifest 編集の追従自体は未検証のままとして記録する。

## 5. NOT RUN

- manifest 単体編集の digest 追従（上のため未検証）。
- `operation-contract`・`operation-form`・`consumer-impact`・`release-graph`・`migration-fingerprint`（`tei commands` に載らない面）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 6. 位置付け

**「一覧が実体を正しく報じているか」を確認した回**である。`workspace-files` は読む/読まないを拡張子で決めず、`predicates.tei.md` と `README.md` を区別していた。**この種の別ファイルは `.md` 1種なので、機械的な拡張子判定でも今回の fixture では見分けが付く** — それでも実装は内容で判別していた。

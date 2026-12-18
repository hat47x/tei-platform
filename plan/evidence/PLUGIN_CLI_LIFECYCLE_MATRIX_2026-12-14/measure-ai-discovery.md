# AI/CLI利用者が「必要なPlugin」から「使い方」へ到達できるかの実測

- HEAD: `bb694c6cdf`（branch `feat/p0-3-plugin-cli-matrix`。origin/main をマージ済み）
- **性質: 実測。** `./cmd/tei` から作った実バイナリで、記載のコマンドを実行し、stdout の JSON を読んだ。
- **委任の記録**: `oss-ai-discovery` 子エージェントへ委任したが、**報告もファイルも残さずに終了**した。本節は私が引き取って実施した。
- 対象: objective の「AIがCLIを介して必要なPluginと利用知識を発見できる体験」。

## 1. measured chain: 能力 → プラグインの同一性

`reference/workspace`（8プラグイン）で実測。

| 手順 | コマンド | exit | 得られたもの |
| --- | --- | --- | --- |
| 1 | `plugin-inventory -workspace reference/workspace -environment development` | 0 | `rows[8]`、各行に `roles`・`capabilities[]`（kind+id）。例: `tei.database.postgres` → `database-provider database.postgres`・`contract-query-executor database.query.postgres` |
| 2 | `plugin-catalog-search -workspace reference/workspace -capability-kind database-provider -capability-id database.postgres` | 0 | `totalMatched:1`、`matches[0]` の欄は **`id`・`version`・`runtime`・`artifactBound`・`capabilities`・`providesDatabaseProviders` の6つだけ** |
| 3 | `plugin-catalog-search -workspace reference/workspace -plugin tei.auth.standard` | 0 | `totalMatched:0`（**そのIDは宣言されていない**） |

**手順2で返る6欄はすべて「何であるか」であり、「どう使うか」ではない。** `usage`・`example`・`manual`・`invoke`・`argument`・`flag` に当たる欄は **0個**（`matches[0]` の全欄名を列挙して確認）。

## 2. usage knowledge が在る場所（測り直して訂正した）

**初回の測定では「使い方を返す欄が無い」と書いたが、これは `plugin-catalog-search` だけを見ていた誤りである。** `plugin-inventory -plugin <id>`（detail モード）は**利用知識を返す**。訂正して記す。

`reference/workspace` で実測した連鎖:

1. `plugin-inventory -workspace <ws> -environment development` → `rows[].capabilities[]` から能力の持ち主を探す。実測: `actions` に `database-release` を含むのは `tei.migration.atlas`（`deployment-executor/migration.atlas`）。
2. `plugin-inventory -workspace <ws> -environment development -plugin tei.migration.atlas -plugin-lock <lock>` → detail。実測した `capabilities[]`:

| kind / id | actions | permissions |
| --- | --- | --- |
| `deployment-executor / migration.atlas` | `database-release` | `filesystem\|read-write\|migration-workdir`, `network\|connect\|database-endpoint`, `secret\|read\|database-credential` |

3. 同じ detail の `levels[]` が「環境が今何を必要とし、足りているか」を返す。実測: `master_data.dev`→oracle と `sales_core.dev`→postgres は `status: provided`（requires 1 / covered 1）、`editor.sql_analysis` も provided、**`editor.database_workbench` は `status: unsupported`**。

**したがって「どのPluginがその能力を提供し、それが何をし、何の権限を要するか」は CLI から読める。** 権限の内容（`filesystem|read-write|migration-workdir` など）は `environment.tei` の `grant` 宣言へそのまま写せる形である。

**残る隙間は次の2点に Narrow される**（当初書いた「使い方が全く無い」は訂正):
- **選抜入口（`tei commands`）に `standard-bindings` が無い**（§4）
- **detail へ行くにはpluginIDを知っている必要がある**（一覧→detail の2段）。これは既存の `-plugin` 絞り込みで足り、新しい機構は要らない。

### 3.1 `standard-bindings` は項目単位の結びつきを返す（未広告）

main が追加した `standard-bindings`（`cmd/tei/cli_standard_bindings.go`）は、**プラグインの標準業務部品が「自分のApplicationの何に結びつくか」を項目単位で返す**。`examples/standard-components` で実測:

```json
{
  "application": "back_office",
  "component": "tei.std.login", "componentVersion": "1.0.0",
  "plugin": "tei.auth.standard", "pluginVersion": "1.0.0",
  "pluginAssociation": { "state": "absent", "selected": false },
  "kind": "login", "status": "partial",
  "itemGroups": [
    { "name": "principal", "status": "partial", "items": [
        { "name": "subjectId", "required": true, "bound": true,
          "attribute": "auth.subject.subject_id", "type": "std.identifier", "status": "resolved" },
        { "name": "displayName", "required": false, "bound": false, "status": "partial" } ] },
    { "name": "session", "status": "resolved", "items": [3件] }
  ]
}
```

**部品が要求する項目（`name`・`required`・`multiplicity`・`type`）と、自分のApplicationのどのSemantic属性に結びついているか（`bound`・`attribute`）と、何が未結びつけか（`status: partial`）が読める。** そして「必要なPluginが未導入である」ことも同時に読める: `pluginAssociation.state: "absent"`・`selected: false`（2つのApplicationとも `tei.auth.standard` が absent。未結びつけは `back_office` の `principal/displayName` 1件のみで、`portal` は `resolved`）。

### 3.2 発見可能性（discoverability）の実測

| 入口 | `standard-bindings` は見えるか |
| --- | --- |
| `tei commands`（`scope: selected-read-only-commands`、広告64件） | **見えない**（`cli_command_decl.go` に宣言が無い） |
| `tei help`（ルート usage 行） | **見える**（191コマンドの usage に `standard-bindings` が載る） |
| `standard-bindings -h` | **見える**。ただし「dispatched but absent from the read-only discovery catalogue」と自分で述べる |
| `tei help <namespace>` | **存在しない**（exit 2。名前空間 help は未統合） |

**広告されていないことは `standard-bindings` 固有の例外ではない。** 実測すると、read-only 投影の同族がまとめて未広告である: `operation-api`・`data-linkage`・`event-envelope`・`integration-surface`・`external-contract`・`operation-dialogue`・`provider-capabilities` も未広告（`plugin-inventory`・`plugin-resolve` は広告済み）。広告集合は**意図的に選抜された部分集合**（#6961 C3）であり、私が一 Command だけ広告へ足すべきではないと判断した。

**したがって隙間は「コマンドが無い」ことではなく「選抜された入口からの導線が無い」ことである。** 利用知識を返す唯一のコマンドが、AI が最初に読む `tei commands` に載っていない。

## 3. 失敗時の復旧（failure recovery）の実測

`reference/workspace` の複製を使い、宣言を壊して `plugin-lock-status` を走らせた。

| 壊し方 | `comparison.status` | `current.resolved` | drift | 修復候補 |
| --- | --- | --- | --- | --- |
| 前提（無変更） | `current` | `true` | 0件 | 0件 |
| **解決不能**（`^1`→`^2`、2.0.0が無い） | **`unresolved`** | **`false`** | `current-selection-unresolved`／`no plugin tei.editor.intelligence.sql compatible with major 2` | **0件**（解決できない選択に対し Lock を発行しても現在の固定が無いため） |
| **解決可能**（選択から1件を外す） | **`stale`** | `true` | `plugin-not-selected`／`tei.editor.intelligence.sql`／`lockedVersion:1.0.0` | **1件**: `issue-new-plugin-lock`、caveats は「この読み取りは Lock を発行も置換もしない」「`plugin-lock -plugin-lock` は再発行であり変わった pin を設計上拒否する」「Lock は構成を記録し、ホストが何をしたかではない」 |

**復旧は既存機構へ接続している**: 検出（`plugin-lock-status`）→ 差分の語彙（`plugin-not-selected`・`plugin-version-moved`・`plugin-fingerprint-moved` など）→ 修復候補（`issue-new-plugin-lock`）→ 再発行の境界（caveats が明示）。**解決不能のときは候補を出さない**ことも実測した。

## 4. 確認できなかったこと（残る隙間）

1. **`standard-bindings` が選抜入口（`tei commands`）に無い**ため、AI はフル usage 行（191語）を読まなければ到達しない。**ただし未広告は `standard-bindings` 固有の例外ではない**——`operation-api`・`data-linkage`・`event-envelope`・`integration-surface`・`external-contract`・`operation-dialogue`・`provider-capabilities` も未広告で、広告集合は意図的に選抜された部分集合（#6961 C3）。**私が一 Command だけ広告へ足すべきではないと判断した。**
2. **「必要なPluginが未導入」から「導入する」への導線**: `standard-bindings` は `pluginAssociation.state: "absent"` を告げるが、`plugin-plan -action install` はパッケージのバイト列を要するため、absent と判っただけでは次の一手が立てられない（**ただしこれは正しい境界**——バイト列無しに導入はできない）。
3. **detail へは pluginID が必要**（一覧→detail の2段）。既存の `-plugin` 絞り込みで足り、新しい機構は要らない。
4. 実 Provider の呼出し・Effect・Grant は、どの手順でも確認していない。
5. `provider-capabilities`・`operation-api` など未広告の同族コマンドの内容は未確認。
6. **`documentReadPreflight` は selection の事実だけを答える。** `disclosure`・`readEligibility`・`sourceBinding` は実装で**初期値のまま**（`document_preflight.go` の `InspectDocumentReadPreflight` はこれらを一度も代入しない）。Lock を渡すと `selectionStatus: lock-unknown → exact-version-pinned`・`reasonCodes` 消滅・`impact: unknown → resolved` にはなるが、**「読んでよいか」は `not-checked` / `not-assessed` のまま**。これは欠陥ではなく設計（`inspectDocumentUpstreamSelections` のコメント: 「publication eligibility として扱ってはならない」）。

## 5. 再現コマンド

```powershell
go build -o .tmp-tei.exe ./cmd/tei
.\.tmp-tei.exe plugin-inventory -workspace reference\workspace -environment development
.\.tmp-tei.exe plugin-catalog-search -workspace reference\workspace -capability-kind database-provider -capability-id database.postgres
.\.tmp-tei.exe standard-bindings -workspace examples\standard-components
.\.tmp-tei.exe commands                       # standard-bindings は載らない
.\.tmp-tei.exe help                            # usage 行には載る
# 復旧（reference/workspace の複製を使う）
.\.tmp-tei.exe plugin-lock-status -workspace <ws> -environment development -plugin-lock <ws>\.tei\plugin-lock.json
```
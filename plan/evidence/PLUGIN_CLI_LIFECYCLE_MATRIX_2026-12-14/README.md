# プラグインCLI六操作の実測と、共通基盤の未成立箇所（2026-12-14）

- **HEAD**: `1a661e9599d7539d5da72cc9379d066d6b62e46a`（origin/main、PR #8762 の merge）
- **実行物**: この HEAD から `go build ./cmd/tei` で作った実バイナリ（Windows/amd64）
- **入力**: `reference/workspace`（変更していない。読取り専用のコマンドだけを走らせた）
- **性質**: **実測**。合成試験ではなく、実バイナリの stdout をそのまま JSON として保存した。
- **目的**: P0-3（プラグイン基盤・構成管理）の「探索・選択・構成・依存関係解決・実行・交換をCLIから実現」が、いま main でどこまで成立しているかを、六操作それぞれの実応答で固定する。

## 1. 六操作の実測結果

各ファイルは実バイナリの stdout そのものである。`ok` と終了コードを分けて読む。

| 操作 | コマンド | `ok` | 実測の要点 | 記録 |
| --- | --- | --- | --- | --- |
| 探索 | `plugin-catalog-search -term postgres` | `true` | `catalogSize: 8`・`totalMatched: 1`。`tei.database.postgres` の `capabilities` 2件を返す | [01](01-discovery-catalog-search.json) |
| 選択 | `plugin-inventory -environment development` | `true` | `resolver.resolved: true`・`scanState: complete`。行ごとに `declared`/`envSelected`/`resolved` を別欄で返す | [02](02-selection-inventory.json) |
| 構成 | `plugin-lock -environment development` | `true` | `formatVersion: 2`。8プラグインの `id`・`version`・`fingerprint` を固定 | [03](03-config-lock.json) |
| 依存関係解決 | `plugin-dependency-closure -plugin tei.database.postgres`（`-package` なし） | **`false`** | `INVALID_ARGUMENT`: `plugin-dependency-closure requires -package`。**`-package` を足すと `ok:true` になる（§1.1 で訂正・実測）** | [06](06-dependency-closure-refusal.json) |
| 実行 | `plugin-runtime-plan -plugin-lock <lock>` | `true` | `pluginLockFingerprint`・`runtimePolicyFingerprint`・各プラグインの `boundary: in-process`・`trust: host-trusted` | [04](04-runtime-plan.json) |
| 交換 | `plugin-plan -action update -plugin tei.database.postgres` | `true` | `candidates: []`・`reasons[0].code: lock-not-provided`（`update requires -plugin-lock`） | [05](05-exchange-plan-update.json) |

補助として `plugin-version-compatibility` も同じ入力で走らせた。**`ok:false`・`INVALID_ARGUMENT`: `plugin-version-compatibility requires -package`**（[07](07-version-compat-refusal.json)）。

### 1.1 依存関係解決は「パッケージ＋Workspace」の両方を要る（当初の読みを訂正）

**この節は一度書いた読みを、追加実測で訂正したものである。** 最初は `-workspace` だけ渡して拒否されたのを見て「パッケージ由来とWorkspace由来で入口が二つに分かれている」と書いた。**それは誤りだった。**

`plugin-dependency-closure` と `plugin-version-compatibility` は、**`-package`（SB-1バイト列）と `-workspace`/`-world` の両方を要求する**。片方だけでは拒否され、両方渡すと答える。

`examples/first-plugin` の宣言から実パッケージを作り（`tei.memo.store` 1.0.0・452バイト・`sha256:a9e1d5ec…`）、両方を渡して実測した:

| コマンド | 入力 | `ok` | 実測の要点 | 記録 |
| --- | --- | --- | --- | --- |
| `plugin-package-materialize` | `-build-intent` `-build-catalog` `-out` | `true` | `bytesLength: 452`・`planFingerprint`・`definitionFingerprint` を返し、書き戻して照合 | [08](08-materialize.json) |
| `plugin-package-verify` | `-package` のみ | `true` | `verified: true`・`formatVersion: 1` | [09](09-package-verify.json) |
| `plugin-dependency-closure` | `-package` **＋** `-workspace` | **`true`** | `closure.complete: true`・`direct: 0`・`transitive: 0`・`missing: []` | [10](10-closure-with-package.json) |
| `plugin-package-adoption` | `-package` **＋** `-workspace` | `true` | **`adoptable: false`**・`blockers[0].code: ADOPTION_PACKAGE_ALREADY_DECLARED` | [11](11-adoption.json) |
| `plugin-version-compatibility` | `-package` **＋** `-workspace` | **`true`** | `compatible`・`rows`・`incompatible`・`unknown`・`checked` を返す | [12](12-version-compat-with-package.json) |

`-package` を渡さずに `-workspace` だけだと `requires -package`、`-workspace`/`-world` を渡さずに `-package` だけだと **`requires exactly one of -workspace or -world`** で拒否される（両方を実測）。**§1 の表の拒否は、入力が片方だったことの記録であり、コマンドが Workspace を扱えないことの記録ではない。**

`adoptable: false` の理由は `ADOPTION_PACKAGE_ALREADY_DECLARED` である。この例のプラグインは既に同じ Workspace の Catalog に在るためで、**依存が解けないからではない**。導入判断が「既に宣言済み」を依存不足と混ぜないことを、実測で確認した。

再現用のパッケージは [tei-memo-store-package.json](tei-memo-store-package.json)（452バイト）として同梱した。§1 の拒否を再現するには `-package` を外し、この表の成功を再現するには両方を渡す。

宣言済みプラグインの**解決結果**（パッケージを持たない場合）を読むのは `plugin-resolve` と `plugin-inventory` である。`plugin-resolve -diagnostic-candidates` を参照Workspaceで走らせ、`ok:false`・`mode: unvalidated-candidates`・`workspaceValidated: false` と `CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION`（oracle の native-sql realization 未宣言）などの診断が返ることを確認した。

**残る本当の隙間**: パッケージのバイト列を持たない利用者（Workspaceに宣言しただけの利用者）は、`plugin-dependency-closure` の閉包を読めない。**この経路を足すか、`plugin-resolve`/`plugin-inventory` を正として文書化するかは未決**であり、第二の解決器を作らない判断（`internal/plugin` の `ResolveEnvironment` を唯一とする）を変えるものではない。

### 1.2 実行は計画まで

`plugin-runtime-plan` が返すのは `boundary`・`trust`・`descriptorFingerprint`・`artifact` である。**このコマンドは実行の許可も、資源の対応付けも行わない**（[docs/plugins.md](../../../docs/plugins.md) の同じ原則）。実測でも `plugins[]` の各項目は計画の欄だけで、呼出しの結果は無い。

**選択済みProviderを実際に呼ぶCLI入口は、この六操作の中には無い。** 実呼出しの縦断は #1251 の S2（CLI/Studio 二Consumer）の担当であり、この記録はそれを成立させない。

## 2. 共通基盤の未成立箇所（role表の実測）

`plugin-inventory` の `result.roles` を実バイナリから読み出した。**P0-3 が名指す五つの対象のうち、プラグイン契約として表せているのは一つだけである。**

| 管理対象 | `status` | `capabilityKinds` | 実測の `note` |
| --- | --- | --- | --- |
| `language-plugin` | **`role-contract-not-adopted`** | （空） | Language Plugin の契約は未採用（#988/#1018） |
| `operator` | **`role-contract-not-adopted`** | （空） | Operator の契約は未採用（#988） |
| `data-provider` | `represented` | `database-provider`, `contract-query-executor` | （なし） |
| `target-generator` | **`build-input-axis`** | （空） | Build 入力の軸でありプラグイン行とは別（#943/#1121） |
| `ui-studio-extension` | `partial` | `editor-intelligence` | UI Kit は別軸（#997） |
| `external-integration` | `external-requirement` | （空） | `ExternalRequirement{scope,kind,name}` として宣言できる |
| `test-diagnostic` | **`role-contract-not-adopted`** | （空） | プラグイン契約に種別が無い（#4225/#3267/#1180） |
| `deployment-runtime` | `represented` | `deployment-executor`, `observation-provider`, `evidence-provider`, `migration-provider` | 配備・観測・根拠・移行は既存の実行能力 |

この表は [`internal/plugin/management/roles.go`](../../../internal/plugin/management/roles.go) が `plugin.CapabilityKinds` から導出し、`TestRoleTableDoesNotInventContractKinds` と `TestRoleTableKeepsUnrepresentedTargetsOut` が「未採用のまま」であることを固定している。

**したがって、いま main の状態は「五対象の共通基盤が完成した」ではなく、「data-provider と deployment-runtime が能力として表せ、Language・Operator・test-diagnostic は契約未採用、target-generator は別軸」である。** 表が未採用を明示しているのは欠陥ではなく、第二の Capability enum を発明しないための設計である（`TestRoleTableDoesNotInventContractKinds`）。

**P0-3 を完了と呼ぶには、この三つの `role-contract-not-adopted` と target-generator の軸を、#951 の契約判断として採用するか、採用しない理由を確定する必要がある。** CLI のコマンドを足すだけではこの表は変わらない。

## 3. この実測を固定する試験

[`cmd/tei/cli_plugin_lifecycle_matrix_test.go`](../../../cmd/tei/cli_plugin_lifecycle_matrix_test.go) の `TestPluginLifecycleMatrixAtTheCLI` が、この六操作の応答を**実バイナリ**で固定する。成功だけでなく**拒否（片方の入力）と、両入力を渡した成功の両方**、および role表の未採用状態を期待値に含む。パッケージは試験中に `examples/first-plugin` の宣言から実際に materialize する。

- 実行: `go test ./cmd/tei -run TestPluginLifecycleMatrixAtTheCLI -count=1` → `ok`（実測）
- **空振りしないことの確認（2回の負例対照）**:
  - role表の期待を `represented` へ変えると `language-plugin`・`operator`・`test-diagnostic` の3件で FAIL。
  - adoption の期待を `ADOPTION_DEPENDENCY_UNRESOLVED` へ変えると「already-declared を名指せ」と FAIL。
  - どちらも期待を戻して再び `ok`。`go test ./cmd/tei -run TestPlugin` も `ok`。

**Language/Operator の契約を採用する変更は、この試験を落とす。** それは欠陥ではなく、#951 の判断がこの記録の更新を要求する合図である。

## 4. この記録が言っていないこと

- 実Providerの呼出し・実行権限の付与・Grant の成立（#1174/#1251）
- SB-1 パッケージの構築・署名・公開・失効の承認（#943/#2589）
- 実PostgreSQL での読取りや、生成物の配備（#2586）
- Language/Operator の契約採用そのもの（#988/#1018、未採用）
- 他セッション（P0-2 CLI台帳・P0-4 DSL・P0-6 codegen）の成果の統合

`reference/workspace` は変更していない。`plugin-lock -out` は `-environment` と併用できないため実行せず（`INVALID_ARGUMENT` を実測）、既存の `.tei/plugin-lock.json` を読取り専用で `plugin-runtime-plan` に渡した。

## 5. 他セッション（P0-2 CLI台帳）との隙間 — 統合前に壊れる検査

**これは実測であり、推測ではない。** P0-2 の作業branch `feat/cli-command-system-p0-2`（HEAD `4e516405c`）と、この記録の main を比べると、**main が受理する plugin 系コマンドは20件、P0-2 branch は16件**である。

main に在って P0-2 branch に無い4件:

| コマンド | P0-2 の `cliCommandPlacements` に宣言があるか |
| --- | --- |
| `plugin-plan-recheck` | **無い** |
| `plugin-package-sign` | **無い** |
| `plugin-trust-directory` | **無い** |
| `plugin-revocation-list` | **無い** |

`cliCommandPlacements` は `acceptedCommands` を**ちょうど被覆する**ことを試験が要求する。`cmd/tei/cli_command_system_test.go:64-68` は次のとおり:

```go
for _, name := range acceptedCommands {
    if !seen[name] {
        t.Errorf("%q is dispatched but absent from the command system", name)
    }
}
```

**したがって P0-2 を main へ統合すると、`TestCommandSystemCoversTheDispatchSurface` がこの4件で落ちる。** P0-2 branch 単独の CI が緑でも、統合後の HEAD では赤になる。これは「両方の CI が通った」ことを統合の根拠にできない具体例である。

同じ理由で、`command-catalog` は**この main には存在しない**（実測: `unknown command "command-catalog"`・終了コード2）。P0-2 の台帳・補完・終了コード表は未統合であり、main の plugin 系コマンドの型付き出力がその台帳と一致するかどうかは、**いま main では検査できない**。

**統合前の最小作業**: P0-2 側でこの4件の placement（名前空間 `plugin`・動詞）と `cliCommandDecl` 宣言を足し、`cliCommonVerbs` に無い動詞（`recheck`・`sign` など）を共通動詞へ入れるか、コマンド側の綴りを確認する。4件を足さずに統合しない。

## 6. 次の担当へ渡す判断

1. **#951**: `language-plugin`・`operator`・`test-diagnostic` を `CapabilityKind` として採用するか、`ExternalRequirement` や別軸のままにするか。採用しないなら、P0-3 の「共通基盤を完成」の定義をこの三つを除いた範囲へ書き換える。
2. **#1251**: 選択済みProviderの実呼出しをCLIから一縦断（S2）。`plugin-runtime-plan` の計画を実行へ昇格させない境界を保つ。
3. **依存関係解決の入口**: パッケージのバイト列を持たない宣言済みプラグインについて、`plugin-dependency-closure` の閉包を読める経路を足すか、`plugin-resolve`/`plugin-inventory` を正として文書化するか。第二の解決器は作らない。（§1.1 で「入口が二つ」ではなく「両入力を要る」に訂正済み。）
4. **P0-2 担当（#6920/#6961）**: §5 の4コマンドの placement と宣言を統合前に足す。`TestCommandSystemCoversTheDispatchSurface` が統合後 HEAD で通ることを、統合前に確かめる。
5. **交換の導線**: `plugin-plan -action update` は `-plugin-lock` を要求する（`lock-not-provided` を実測）。`plugin-lock` の出力を渡す二段階が正しい順序であることを、手順として名指すか、一段で通せる入口を検討する。
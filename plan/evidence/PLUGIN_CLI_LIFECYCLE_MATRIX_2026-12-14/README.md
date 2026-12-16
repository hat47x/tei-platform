# プラグインCLI六操作の実測と、共通基盤の未成立箇所（2026-12-14）

- **HEAD**: `1a661e9599d7539d5da72cc9379d066d6b62e46a`（origin/main、PR #8762 の merge。実測時点）
- **引渡し**: [Issue #8783](https://github.com/hat47x/tei-platform/issues/8783)・[Draft PR #8784](https://github.com/hat47x/tei-platform/pull/8784)（branch `feat/p0-3-plugin-cli-matrix`）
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
| 交換 | `plugin-plan -action update -plugin tei.database.postgres`（Lock なし） | `true` | `candidates: []`・`reasons[0].code: lock-not-provided`。**Lock を二つ渡すと比較が働く（§1.2 で実測）** | [05](05-exchange-plan-update.json) |

補助として `plugin-version-compatibility` も同じ入力で走らせた。**`ok:false`・`INVALID_ARGUMENT`: `plugin-version-compatibility requires -package`**（[07](07-version-compat-refusal.json)）。

### 1.1 依存関係の二コマンドは要求入力が違う（当初の読みを二度訂正）

**この節は書いた読みを二度、追加実測で訂正したものである。**

1. 最初は `-workspace` だけ渡して拒否されたのを見て「パッケージ由来とWorkspace由来で入口が二つに分かれている」と書いた。**誤り。**
2. 次に「二つのコマンドは `-package` と `-workspace` の両方を要る」と書いた。**これも誤りで、一般化しすぎだった。**

実測した正しい姿は、**コマンドごとに要求が違う**:

| コマンド | `tei commands` が広告する `required` | 実測 |
| --- | --- | --- |
| `plugin-dependency-closure` | `-package` ／ `exactly one of -workspace or -world` | **両方必要**。`-package` のみは `requires exactly one of -workspace or -world` で拒否 |
| `plugin-version-compatibility` | `-package` のみ | **`-package` だけで `ok:true`**（[16](16-version-compat-package-only.json)）。広告どおり |

**広告と実装は食い違っていない。** 食い違っていたのは私の読みだった。

`examples/first-plugin` の宣言から実パッケージを作り（`tei.memo.store` 1.0.0・452バイト・`sha256:a9e1d5ec…`）、実測した:

| コマンド | 入力 | `ok` | 実測の要点 | 記録 |
| --- | --- | --- | --- | --- |
| `plugin-package-materialize` | `-build-intent` `-build-catalog` `-out` | `true` | `bytesLength: 452`・`planFingerprint`・`definitionFingerprint` を返し、書き戻して照合 | [08](08-materialize.json) |
| `plugin-package-verify` | `-package` のみ | `true` | `verified: true`・`formatVersion: 1` | [09](09-package-verify.json) |
| `plugin-dependency-closure` | `-package` **＋** `-workspace` | **`true`** | `closure.complete: true`・`direct: 0`・`transitive: 0`・`missing: []` | [10](10-closure-with-package.json) |
| `plugin-package-adoption` | `-package` **＋** `-workspace` | `true` | **`adoptable: false`**・`blockers[0].code: ADOPTION_PACKAGE_ALREADY_DECLARED` | [11](11-adoption.json) |
| `plugin-version-compatibility` | `-package` **＋** `-workspace` | `true` | `compatible: true`・`rows: 6`・`checked: 2`・`notChecked: 3` | [12](12-version-compat-with-package.json) |
| `plugin-version-compatibility` | **`-package` のみ** | **`true`** | **上と同一の `rows: 6`・`checked: 2`・`notChecked: 3`** | [16](16-version-compat-package-only.json) |

`adoptable: false` の理由は `ADOPTION_PACKAGE_ALREADY_DECLARED` である。この例のプラグインは既に同じ Workspace の Catalog に在るためで、**依存が解けないからではない**。導入判断が「既に宣言済み」を依存不足と混ぜないことを、実測で確認した。

#### `compatible: true` は環境の受理ではない

`plugin-version-compatibility` に `-workspace`・`-environment` を足しても、**`environment-major` は `notChecked` から出ない**（両呼び出しで `notChecked` が同一であることを実測）。

これは欠陥ではなく設計である。[`internal/plugin/version_compatibility_test.go`](../../../internal/plugin/version_compatibility_test.go) の `TestVersionCompatibilityNamesTheEnvironmentAxisAsNotChecked` が「environment-major は選択の事実であり、ここで評価しない。黙って通したら、していない検査をしたと主張することになる」と固定している。

**したがって `compatible: true` を「この環境がこのメジャーを受け入れる」と読んではならない。** 環境の選択は `plugin-resolve`/`plugin-inventory` の答えである。

再現用のパッケージは [tei-memo-store-package.json](tei-memo-store-package.json)（452バイト）として同梱した。

#### 残る本当の隙間

パッケージのバイト列を持たない利用者（Workspaceに宣言しただけの利用者）は、`plugin-dependency-closure` の閉包を読めない。**この経路を足すか、`plugin-resolve`/`plugin-inventory` を正として文書化するかは未決**であり、第二の解決器を作らない判断（`internal/plugin` の `ResolveEnvironment` を唯一とする）を変えるものではない。

宣言済みプラグインの**解決結果**を読むのは `plugin-resolve` と `plugin-inventory` である。`plugin-resolve -diagnostic-candidates` を参照Workspaceで走らせ、`ok:false`・`mode: unvalidated-candidates`・`workspaceValidated: false` と `CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION`（oracle の native-sql realization 未宣言）などの診断が返ることを確認した。

### 1.2 交換は二つの Lock の比較だった（`-plugin-lock` と `-target-lock`）

§1 の表で `update` が `lock-not-provided` を返したのは、**Lock を一つも渡さなかったから**である。Lock を渡してもう一段進むと、要求が次の欠けた入力へ移る。実測:

| 入力 | `candidates` | `unchanged` | `reasons[0]` | 記録 |
| --- | --- | --- | --- | --- |
| Lock なし | 0 | 0 | `lock-not-provided`: `update requires -plugin-lock` | [05](05-exchange-plan-update.json) |
| `-plugin-lock` のみ | 0 | 0 | `lock-not-provided`: **`update requires -target-lock`** | [13](13-update-plugin-lock-only.json) |
| 両方・**同一の Lock** | **0** | **8** | **理由なし** | [14](14-update-both-identical.json) |
| 両方・**target の fingerprint を改変** | **1** | **7** | **`contract-mismatch`**: `target lock fingerprint diverges from the declared tei.database.postgres@1.0.0` | [15](15-update-target-diverged.json) |

**この差分が、比較が実際に働いていることの証拠である。** 常に「変更なし」と答える実装なら、同一 Lock の場合だけ通って改変の場合に落ちる。改変は `tei.database.postgres` の `fingerprint` を `0`×64 にしたもの一つだけで、他は変えていない。すると **その1件だけが `unchanged` から出て `candidates` に並び、残り7件は `unchanged` に残った**。

そして **`contract-mismatch` で拒否される**。宣言と食い違う target Lock を、黙って採用しないためである。`confirmationRequired` は改変時も `false` で、**確認を求めれば進める、ではなく進めない**。

再現用の現行 Lock は [plugin-lock-both-environments.json](plugin-lock-both-environments.json)（`development` と `production` の2環境）として同梱した。target 側は §4 の試験が実行時に作る。

**つまり「交換をCLIから」は、二つの Lock を渡す比較として成立している。**

**適用の入口が無いのは欠落ではなく、意図的な境界である。** [`cmd/tei/cli_contract_values.go`](../../../cmd/tei/cli_contract_values.go) の `plugin-plan` の閉じた action 集合のコメントが明記する: 「**意図的に apply は無い。適用は別の資格を持つ操作だから（#2550）**」。したがって「apply を足す」作業は #2550 の判断であり、この記録はそれを未実装の穴として扱わない。

### 1.3 実行は計画まで

`plugin-runtime-plan` が返すのは `boundary`・`trust`・`descriptorFingerprint`・`artifact` である。**このコマンドは実行の許可も、資源の対応付けも行わない**（[docs/plugins.md](../../../docs/plugins.md) の同じ原則）。実測でも `plugins[]` の各項目は計画の欄だけで、呼出しの結果は無い。

**選択済みProviderを実際に呼ぶCLI入口は、この六操作の中には無い。** 実呼出しの縦断は #1251 の S2（CLI/Studio 二Consumer）の担当であり、この記録はそれを成立させない。

### 1.4 他セッションは20件すべての plugin コマンドを発見できる

「他セッションの実利用」的前提を確認した。`tei commands`（`tei.cli.discovery/v0`・`scope: selected-read-only-commands`）は **62件を広告し、そのうち plugin 系は20件すべて**である。main が dispatch する plugin 系20件と**過不足なく一致**した（差分0件）。

**つまりコマンドの発見に隙間は無い。** 外部のAI・他セッションは `tei commands` を読むだけで、20件の語と `required`/`optional` を得られる。広告された `required` は §1.1 のとおり実装と一致している。

記録: [17](17-discovery-commands.json)。**ただし「発見できる」ことは「実行権限がある」ことではない**（§1.3）。

## 2. 見つけて直した欠陥: 閉じた語彙が探索の入口で検査されていなかった

**これは記録ではなく修正である。** `plugin-catalog-search` の `-capability-kind` と `-runtime` が、**閉じた語彙の外側の語を黙って空の結果として返していた**。

修正前の実測（main `1a661e9599`）:

| 入力 | 修正前 | 修正後 |
| --- | --- | --- |
| `-capability-kind operator` | `ok:true`・`totalMatched: 0` | **`INVALID_ARGUMENT`・exit 2** |
| `-capability-kind language` | `ok:true`・`totalMatched: 0` | **`INVALID_ARGUMENT`・exit 2** |
| `-capability-kind target-generator` | `ok:true`・`totalMatched: 0` | **`INVALID_ARGUMENT`・exit 2** |
| `-capability-kind totally-bogus-kind` | `ok:true`・`totalMatched: 0` | **`INVALID_ARGUMENT`・exit 2** |
| `-runtime wasm` | `ok:true`・`totalMatched: 0` | **`INVALID_ARGUMENT`・exit 2** |
| `-capability-kind database-provider` | `ok:true`・`totalMatched: 2` | **変わらず** |
| `-runtime builtin` | `ok:true`・`totalMatched: 6` | **変わらず** |

**なぜこれが P0-3 の問題か**: `plugin.CapabilityKinds` は閉じた7値で、`operator`・`language`・`target-generator` は**その語彙に無い**。修正前は `-capability-kind operator` が `ok:true`・0件を返すため、利用者は「operator プラグインは宣言されていない」と読めてしまった。**実際は「operator は CapabilityKind ではない」である。** 五対象の問いを、入口が正しく立てられなかった。

修正後の拒否は閉じた集合を名指す:

```text
unknown -capability-kind "operator"; accepted kinds are deployment-executor,
observation-provider, evidence-provider, database-provider,
contract-query-executor, migration-provider, editor-intelligence
```

記録: [18](18-kind-operator-refused.json)・[19](19-kind-valid-still-answers.json)・[20](20-runtime-wasm-refused.json)。

### 2.1 既存の判断を壊さないこと

既存の `TestPluginCatalogSearchCLI` は「**何も一致しない選択子は空の成功であり失敗ではない。Catalog は動いていない**」という原則を固定していた。**この原則は正しく、保った。**

ただしその例示に `no-such-kind`（語彙外の語）を使っていたため、二つの違う事態を一つにまとめていた:

1. **妥当な種別で、誰も宣言していない** → 空の成功（保つべき）
2. **語彙外の語** → 入力の問題（分けるべき）

例示を、その fixture が宣言していない**妥当な**種別 `evidence-provider` へ置き換え、原則をそのまま保った。そのうえで語彙外の語の拒否を別の表明として足した。**既存の原則を覆したのではなく、例示の取り違えを解いた。**

### 2.2 検査を置いた層

検査は **CLI の引数境界**に置いた（`cmd/tei/cli_plugin_catalog_search.go`）。未知の shell・未知の名前空間が exit 2 で閉じた集合を名指すのと同じ置き方である。

**`internal/plugin.SearchCatalog` はフィルタprimitiveのまま変えていない。** したがって Go から直接呼ぶ利用者は、依然として語彙外の語で空の結果を得る。ライブラリの既存試験（`Runtime: "no-such-runtime"` による不可能な連言）はそのまま通る。**この層の違いは意図的であり、隠さない。**

### 2.3 検証

- `TestCatalogSearchRefusesKindsOutsideTheClosedVocabulary`（新規）: 受理される7種・2 runtime を**実装から独立に書き下し**、語彙外5語＋bogusの拒否、受理語の非回帰、**妥当だが一致しない選択子が空の成功のまま**であることを固定。
- **欠陥の再現**: 修正を `git stash` で外すと、この試験は `-capability-kind operator` が `exit=0 want=2` で FAIL することを実測。修正を戻して `ok`。
- `go test ./cmd/tei -run "TestPlugin|TestCatalogSearch"` → `ok`。`go test ./internal/plugin/...` → 全8パッケージ `ok`。`TestAdvertisedPluginCommands`・`TestCommandDecl` 系（`plugin-catalog-search` を_kind無しで呼ぶ唯一の他試験）も `ok`。

**`cmd/tei` 全体は、この環境では元から赤い。** 実測した失敗は**実画面の描画試験のみ**（`TestTheDeclarationsCommandOutputIsDrawnOnTheRealScreen`・`TestTheFaithfulPairsAreDrawnOnTheRealScreen`・`TestTheRealWorkspaceIsDrawnAtThePlacedPoints` ほか）で、原因は Python の `FileNotFoundError [WinError 2]`（ブラウザ実行物の不在）。**plugin 系の失敗は0件。**

**この失敗が私の変更由来でないことを確かめた**: 修正を `git stash` で外した pristine main で同じ試験を走らせ、**同じ `FileNotFoundError` で FAIL** することを実測した。修正を戻して再び plugin 系は `ok`。**main で既に失敗している検査を、自分の変更の失敗として報告しない。**

### 2.4 同じ旗を共有する姉妹コマンドも直した（`plugin-candidate-set`）

`-capability-kind` は `plugin-catalog-search` と `plugin-candidate-set` が**共有する旗**である（`main.go` のコメントが明記）。同じ欠陥が姉妹コマンドにも在り、**こちらの方が有害だった**。

修正前の実測（`-package` に実SB-1バイト列、`-capability-id database.memo`）:

| `-capability-kind` | 修正前 | 修正後 |
| --- | --- | --- |
| `operator` | `ok:true`・**`missing: true`**・`missingRequirements: ["operator database.memo"]` | **`INVALID_ARGUMENT`・exit 2** |
| `totally-bogus-kind` | `ok:true`・**`missingRequirements: ["totally-bogus-kind database.memo"]`** | **`INVALID_ARGUMENT`・exit 2** |
| `language`・`target-generator`・`test-diagnostic` | 同上 | **`INVALID_ARGUMENT`・exit 2** |
| `database-provider` | `ok:true`・`missing: false`・候補1件 | **変わらず** |

**空の探索結果より悪い。** 存在しえない能力について「**依存が不足している**」と報告するため、利用者は provider を探しに行く。正しい対処は種別の綴りを直すことなのに、報告が別の行動を促していた。

記録: [21](21-candidate-set-operator-refused.json)・[22](22-candidate-set-valid.json)。

**同じ語彙を同じように検査する。** 呼び手は同じ旗を持って二つのコマンドを行き来するため、片方だけが拒否すると、もう片方で同じ語が通ってしまう。

#### 検証

- `TestCandidateSetRefusesKindsOutsideTheClosedVocabulary`（新規）: 語彙外5語の拒否と、受理種別が宣言元を見つけて `missingRequirements` が空であることを固定。
- **欠陥の再現**: この修正だけを外すと、`-capability-kind operator` が `exit=0 want=2` で FAIL し、stdout に `missingRequirements: ["operator database.memo"]` が出ることを実測。戻して `ok`。
- `go test ./cmd/tei -run "TestPlugin|TestCatalogSearch|TestCandidateSet"` → `ok`。

### 2.5 三つの軸すべてを同じように検査した

`plugin-catalog-search` は閉じた語彙を**三つ**持つ。最初の実装はどれも検査していなかった。

| 旗 | 閉じた語彙 | 語数 | 修正前 | 修正後 |
| --- | --- | --- | --- | --- |
| `-capability-kind` | `plugin.CapabilityKinds` | 7 | 語彙外→`ok:true`・0件 | `INVALID_ARGUMENT`・exit 2 |
| `-runtime` | `plugin.RuntimeKinds` | 2 | 語彙外→`ok:true`・0件 | `INVALID_ARGUMENT`・exit 2 |
| `-permission-kind` | `permission.Kind*`（filesystem/network/secret） | 3 | 語彙外→`ok:true`・0件 | `INVALID_ARGUMENT`・exit 2 |

`-permission-kind` の実測: `secret`・`network`・`filesystem` は各1件で**変わらず**、`operator`・`bogus-permission` は拒否になった（[23](23-permission-kind-refused.json)・[24](24-permission-kind-valid.json)）。

**呼び手が一つの軸の規則を覚えて、他の軸を推測しなくてよいようにした。** 三つとも同じ符号・同じ終了コード・同じ「閉じた集合を名指す」形で拒否する。

`permission` には単独の `Kind.Valid()` が無い（`Spec.Validate()` が scope も含めて検証する）。種別だけを名指すフィルタのために **`permission.Kind*` の定数から語を導き**、第二の一覧は作らなかった。

### 2.6 閉じた語彙の全数確認（欠陥はこの家族に限られていた）

推測で終わらせず、**plugin 系が広告する閉じた値集合をすべて実測した**。`argumentValueSets` が plugin 系について宣言するのは次の二つで、どちらも**元から検査済み**だった:

| コマンド・旗 | 語彙の出所 | 語彙外を渡した実測 |
| --- | --- | --- |
| `plugin-plan -action` | `operations.PlanActions()` | `bogus-action`・`operator` → **`INVALID_ARGUMENT`・exit 2**（元から正しい） |
| `plugin-lock -pin-generator` | `generatorPinTargets` | `bogus-target`・`rust` → **`requires go or c`・exit 2**（元から正しい） |

**したがって欠陥は `plugin-catalog-search` と `plugin-candidate-set` の家族に限られていた。** 三つの軸（capability-kind・runtime・permission-kind）と姉妹コマンドの共有旗を直し、この家族の検査は揃った。

`-pin-generator` は Windows では、妥当な値（`go`・`c`）に対して語彙検査より先に `requires Linux procfs` で止まる。**語彙外の値は procfs の前に拒否される**ため、この拒否は Windows でも観測できる。

## 3. 共通基盤の未成立箇所（role表の実測）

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

### 3.1 五対象の選択はどこで起きているか（四経路を実測）

`role-contract-not-adopted` は「TEI がこれをできない」という意味ではない。**Language も Operator も Target Generator も動いており、それぞれ別の経路で選ばれる。** 私は各パッケージの import と CLI の接続を確認した。

| 対象 | 選択・生成の機構 | `internal/plugin` を使うか | Lock に固定が在るか |
| --- | --- | --- | --- |
| Data Provider・配備・観測・根拠・移行・editor | `plugin.ResolveEnvironment` ／ `CapabilityKinds`（閉じた7値） | — | **在る**（`plugins[]`） |
| **Target Generator** | `targetgen.Resolve` ／ `Resources.Select` | パッケージは**使わない** | **在る**（`generationInputs[]` の `generator-executable`） |
| **Operator** | `validationeval.ResolveImplementations` ／ `BuiltinImplementations()` | **使わない**（import は `core`・`semantic`・`semantic/numberwithin` の3つ） | **無い** |
| **Language** | `workspace.resolveAuthoringLanguages`（`loader.go` が呼ぶ） | **使わない**（`tei/internal` の import が無い） | **無い** |

**Target Generator は他の二つより先に進んでいる。** `internal/targetgen` の非テストファイルは `internal/plugin` を import しないが、**CLI の target 経路は接続している**: [`cmd/tei/cli_target_shared_lock.go`](../../../cmd/tei/cli_target_shared_lock.go) が `plugin.LookupLockedGeneratorExecutable` を呼び、`lock.GenerationInputs` の `GenerationInputGeneratorExecutable` を照合する。したがって `build-input-axis` は「プラグイン行ではない」ことを言っているのであって、「接続が無い」ことではない。

**Operator と Language は Lock に固定を持たない。** これが「五対象の共通基盤」が共通でないことの核心である。両者の実装は `plugin-inventory` の行にも `plugin-lock` の固定にも現れない。

[`docs/adding-an-operator.md`](../../../docs/adding-an-operator.md) が Operator の一連の手順を示す: 署名を設計文書で宣言 → `BuiltinImplementations()` に登録 → 例を `*.tei.md` に置く → 実DBの試験を書く。実装を選ばない Workspace は `no selected implementation` で止まる。**動く機構であり、欠落ではない。**

#### 報告の側を直した（契約は決めていない）

行が状態語だけを言うと、読み手は「未対応」と読んで探すのをやめてしまう。**私自身が最初そう読んだ。** そこで note に**選択が実際に起きる場所**を名指させた:

```text
operator: Operator の契約は未採用（#988）。実装の選択は
          validationeval.ResolveImplementations が行い、この契約を通らない
language-plugin: Language Plugin の契約は未採用（#988/#1018）。言語の選択は
          workspace.resolveAuthoringLanguages が行い、この契約を通らない
target-generator: Build 入力の軸でありプラグイン行とは別（#943/#1121）。生成は
          targetgen.Resolve が行い、生成器の実行物ピンは Lock の
          generationInputs から照合される
```

**`status` も `capabilityKinds` も変えていない。** 機構を名指すことは契約を採用することではない。記録: [25](25-inventory-roles-name-mechanism.json)。

`TestUnadoptedRolesNameWhereTheChoiceActuallyHappens`（新規）が、note に機構名があることと、status が元のままであることを同時に固定する。Target Generator については**機構名と既存のピン（`generationInputs`）の両方**を要求し、軸が「プラグイン行」にも「接続無し」にも読まれないようにした。**負例対照**: note から機構名を外すと FAIL することを実測し、戻して `ok`。

**四つの経路を一本にするかどうかは #951 の契約判断であり、この変更はしていない。** `TestRoleTableDoesNotInventContractKinds` が第二の Capability enum を禁じている。

## 4. この実測を固定する試験

[`cmd/tei/cli_plugin_lifecycle_matrix_test.go`](../../../cmd/tei/cli_plugin_lifecycle_matrix_test.go) の `TestPluginLifecycleMatrixAtTheCLI` が、この六操作の応答を**実バイナリ**で固定する。成功だけでなく**拒否（片方の入力）と、両入力を渡した成功の両方**、および role表の未採用状態を期待値に含む。パッケージは試験中に `examples/first-plugin` の宣言から実際に materialize する。

- 実行: `go test ./cmd/tei -run TestPluginLifecycleMatrixAtTheCLI -count=1` → `ok`（実測）
- **空振りしないことの確認（3回の負例対照）**:
  - role表の期待を `represented` へ変えると `language-plugin`・`operator`・`test-diagnostic` の3件で FAIL。
  - adoption の期待を `ADOPTION_DEPENDENCY_UNRESOLVED` へ変えると「already-declared を名指せ」と FAIL。
  - 交換の期待を `lock-not-provided` へ変えると「diverged な target は contract-mismatch で拒否せよ」と FAIL。
  - どれも期待を戻して再び `ok`。`go test ./cmd/tei -run TestPlugin` も `ok`。

**交換の差分対照**が特に強い: 同一 Lock → `unchanged: 8`・理由なし、fingerprint を1件だけ改変 → その1件が `candidates` へ移動し `contract-mismatch`。**常に「変更なし」と答える実装はこの対照を通らない。**

**Language/Operator の契約を採用する変更は、この試験を落とす。** それは欠陥ではなく、#951 の判断がこの記録の更新を要求する合図である。

## 5. この記録が言っていないこと

- 実Providerの呼出し・実行権限の付与・Grant の成立（#1174/#1251）
- SB-1 パッケージの構築・署名・公開・失効の承認（#943/#2589）
- 実PostgreSQL での読取りや、生成物の配備（#2586）
- Language/Operator の契約採用そのもの（#988/#1018、未採用）
- 他セッション（P0-2 CLI台帳・P0-4 DSL・P0-6 codegen）の成果の統合

`reference/workspace` は変更していない。`plugin-lock -out` は `-environment` と併用できないため実行せず（`INVALID_ARGUMENT` を実測）、既存の `.tei/plugin-lock.json` を読取り専用で `plugin-runtime-plan` に渡した。

## 6. 他セッション（P0-2 CLI台帳）との隙間 — 統合前に壊れる検査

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

### 6.1 マージを実際に試した（予測ではなく実測）

上の「統合すると試験が落ちる」は**試験コードを読んだ推論**だった。実際に確かめるため、**P0-2 の HEAD `4e516405c` に detached worktree を作り**（相手のbranchは触らない）、`origin/main` をマージした。

**実測1: マージは内容衝突する。** 2ファイル:

| ファイル | 衝突の中身 |
| --- | --- |
| `cmd/tei/cli_result.go` | P0-2 は `isResultEnvelopeCommand` の switch を**宣言由来の関数へ置き換えた**。main は**同じ switch に4件の新コマンドを足した** |
| `cmd/tei/cli_flag_contract.go` | 同じ領域の同種の衝突 |

**つまり衝突は、main の新コマンドと P0-2 のリファクタがちょうど同じ場所で交わるために起きている。**

**実測2: 「自分のリファクタ側を採る」素朴な解決は、コンパイルが通らない。** `git checkout --ours` で両ファイルを P0-2 側にして `go build ./cmd/tei` を実行すると、**main の新しいファイルが参照する結果符号が未定義**になった:

```text
resultCodeInvalidPlanDigest          (cli_plugin_plan_recheck.go が参照)
resultCodeTargetClosureUnverified    (cli_target.go)
resultCodeTargetExamplesFailed       (cli_target.go)
resultCodeTargetVerificationFailed   (cli_target.go)
resultCodeTargetConformanceFailed    (cli_target_conformance.go)
resultCodeTargetPlacementRefused     (cli_target_place.go)
```

これらの符号は**main の `cli_result.go`（衝突したまさにそのファイル）で定義されている**（`resultCodeInvalidPlanDigest` は80行目、`resultCodeTargetConformanceFailed` は93行目）。P0-2 側を採るとその定義ごと落ちる。

**したがって正しい解決は「どちらかを選ぶ」ではなく、main が足した符号とコマンドを P0-2 の宣言構造へ載せ替えることである。** これは §6 の最小作業より広い: placement 4件だけでなく、**結果符号6個以上**も宣言側へ移す必要がある。

**この記録が言っていないこと**: `TestCommandSystemCoversTheDispatchSurface` が実際に FAIL することは**この時点では実行して確認していない**。素朴な解決ではコンパイルが通らず、試験まで進まなかったためである。

### 6.2 正しい解決を実際に作って検証した（§6.1 の読みを訂正）

§6.1 の「素朴な解決ではコンパイルが通らない」は**正しいが、原因の説明が不正確だった**。`git checkout --ours <path>` は**コンフリクトしたハンクだけでなく、そのファイル全体を自分の側で置き換える**。main が `cli_result.go` に足した結果符号は**コンフリクト範囲の外**にあり、ファイル全体の置換で一緒に落ちたのだった。**「両立できない」のではない。**

実際に確かめた。P0-2 の HEAD `4e516405c` に detached worktree を作り、`origin/main` をマージし、**ハンク単位で解決**した（派生関数を残し、main の switch を落とす）。結果:

| 段階 | 実測 |
| --- | --- |
| ハンク単位の解決（`cli_result.go`・`cli_flag_contract.go`） | **`go build ./cmd/tei` が成功**。main の結果符号は生き残る |
| `TestCommandSystemCoversTheDispatchSurface` | **FAIL**。名指された5件は `collection-save`・`plugin-plan-recheck`・`plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list`。各件「no namespace」「undeclared namespace ""」「no verb and no subcommands」 |
| 5件の placement と不足動詞（`save`・`sign`・`recheck`）を足す | **`TestCommandSystemCoversTheDispatchSurface` ほか namespace help・typed output・completion が `ok`** |

**したがって統合は両立可能であり、必要な作業は機械的に列挙できる。**

| コマンド | 提案 placement | 動詞の状態 |
| --- | --- | --- |
| `plugin-revocation-list` | `plugin` / `plugin-revocation` / `list` | **既存**（`list`） |
| `plugin-plan-recheck` | `plugin` / `plugin-plan` / `recheck` | **新規**（`recheck`） |
| `plugin-package-sign` | `plugin` / `plugin-package` / `sign` | **新規**（`sign`） |
| `collection-save` | `database` / `collection` / `save` | **新規**（`save`） |
| `plugin-trust-directory` | `plugin` / `plugin-trust` / `export` | **分類の判断を要する**（末尾 `directory` は共通動詞に無く、動詞として不自然） |

適用した placement の差分は [p0-2-placement-remediation.patch](p0-2-placement-remediation.patch) として同梱した（P0-2 worktree の `cmd/tei/cli_command_system.go` に対するもの）。

**ただしこれは「提案」であり、P0-2 の正本ではない。** 名前空間と動詞の分類は P0-2 担当の設計判断であり、`plugin-trust-directory` は特に判断が要る。**私が代行して P0-2 の branch を書き換えていない**（branch は元の HEAD `4e516405c` のまま）。patch は「この解決で試験が通ることを実測した」証拠であって、適用の承認ではない。

**§6 の予測はここで実測に置き換わった**: 5件（当時は4件と書いたが、main が進んで `collection-save` が加わり5件）が実際に FAIL し、placement と動詞の追加で解消する。

### 6.3 再取得（最新 main で作り直したら、必要な件数が増えていた）

上の patch を書いた後に main が大きく進んだため、**同じ手順を最新 main でやり直した**。P0-2 の HEAD `4e516405c` に新しい detached worktree を作り、現在の `origin/main` をマージした。

**実測1（衝突は2→5ファイルへ増えた）**: `cli_command_decl.go`・`cli_contract.go`・`cli_flag_contract.go`・`cli_result.go`・`shared_flag_names_test.go` の5ファイルで内容衝突。すべて**同じ形**（P0-2 が表を宣言からの導出へ置き換えた箇所に、main が新しいコマンド／flag を足した）。

**実測2（`checkout --ours` はやはり駄目）**: 5ファイルを丸ごと自分の側にすると、`go build ./cmd/tei` が **9個の未定義**で止まる（`resultCodeInvalidPlanDigest`・`resultCodeTarget*` 5個・**`resultModeTrace`** など）。main が同じファイルに足した定義が落ちるため。**§6.1 で書いた「ファイル全体の置換で落ちる」が、ファイル数も未定義数も増えて再現した。**

**実測3（ハンク単位の解決は通る）**: `git checkout --merge` の `<<<<<<< ours` / `>>>>>>> theirs` を**ハンク単位で解決**（P0-2 の派生関数を残し main の switch を落とす）と **`go build ./cmd/tei` が成功**する。main の非衝突部分（定数）は残る。

**実測4（必要な placement は 5→8件へ増えた）**: その状態で `TestCommandSystemCoversTheDispatchSurface` を走らせると、**8コマンド**が名指される:

```text
ael, collection-save, external-call, plugin-package-sign,
plugin-plan-recheck, plugin-revocation-list, plugin-trust-directory, project-index
```

各件「no namespace」「undeclared namespace ""」「no verb and no subcommands」。**`ael`・`external-call`・`project-index` は main が新しく足したコマンドで、私が最初に patch を作った時には存在しなかった。**

**したがって同梱の [p0-2-placement-remediation.patch](p0-2-placement-remediation.patch) は古い。** 適用先の main が変わったため、**5件→8件へ更新が必要**であり、新しい3件（`ael`・`external-call`・`project-index`）の名前空間と動詞は **P0-2 担当の設計判断**である（私は決めていない）。patch は「当時の main で試験が通った」記録として残し、**最新 main 用には作り直していない**（分類の判断を含むため）。

この再取得の worktree は削除した。**P0-2 の branch は元の HEAD `4e516405c` のまま無変更**である。

### 6.4 P0-2 が進んだので測り直したら、残りは3件だけだった

`feat/cli-command-system-p0-2` は**私が解析していた間に進んでいた**（`4e516405c` → **`9da490bb1e`**、`fix(cli): 新commandのshared flag対応表とown-parser一覧を更新する（全試験の検出）`）。したがって §6.3 の「8件」は**彼らの古い HEAD に対する結果**であり、最新では変わっている。

最新の HEAD `9da490bb1e` に現在の `origin/main` をマージして測り直した:

| 段階 | 実測 |
| --- | --- |
| 衝突 | **6ファイル**（`cli_command_decl.go`・`cli_contract.go`・`cli_flag_contract.go`・`cli_result.go`・`shared_flag_names_test.go`・**`examples/README.md`**） |
| ハンク単位の解決（`<<<<<<< HEAD` 側を残し main 側を落とす） | **`go build ./cmd/tei` 成功** |
| `TestCommandSystemCoversTheDispatchSurface` | **FAIL・名指しは3件だけ**: `ael`・`external-call`・`project-index` |
| 3件の placement を足す（**動詞はすべて既存**: `check`・`call`・`index`） | **当該試験・namespace alias・completion・namespace help が `ok`** |

**彼らが `collection-save`・`plugin-plan-recheck`・`plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list` の5件を既に解消していた。** 残るのは main が新しく足した3コマンドだけである。

提案 placement:

| コマンド | 提案 | 動詞の状態 |
| --- | --- | --- |
| `ael` | `governance` / "" / `check` | **既存** |
| `external-call` | `external` / "" / `call` | **既存** |
| `project-index` | `model` / `project` / `index` | **既存** |

差分は [p0-2-remaining-3-placements-2026-12-15.patch](p0-2-remaining-3-placements-2026-12-15.patch)（1,788バイト）。**新しい動詞を足す必要は無い。**

**ただしこれは提案であり、P0-2 の設計判断ではない。** 名前空間（とくに `ael` を `governance` にするか `build` にするか、`project-index` を `model` にするか `workspace` にするか）は彼らが決める。**私は branch を書き換えていない。** 確認用 worktree は削除した。

確認用の worktree は削除し、**P0-2 の branch は元の HEAD `4e516405c` のまま無変更**であることを確認した。

## 8. 付随監査（語彙・role note）

- [閉じた語彙の検査監査](audit-closed-values.md) — `plugin-*` の全語彙旗を全数確認した。本PRの3修正の後、未検査の残りは無い。当初は子エージェントへ委任したが報告前に失敗したため、私が引き取って実施した（子の出力は使っていない）。
- [role表の note と実装の照合](audit-role-notes.md) — 中心的な主張4件（Language=resolveAuthoringLanguages、Operator=ResolveImplementations、TargetGenerator=targetgen.Resolve＋Lockピン、Operator/LanguageにLockピン無し）はすべてコードと一致。`test-diagnostic` の選択機構は**未特定**のままである。
- [plugins.md と実装の食い違い監査](audit-docs-drift.md) — 子エージェントが作成し、**私が主要な指摘を実測で検証した**。8件のうち**2件を確定して文書を修正**（`-revocations` は3→6コマンド、conformance の `notEstablished` は12→14語）、**1件を棄却**（`plugin-lock` が `-plugin-lock` を拒否することは文書どおりで、子の指摘が誤り）、1件はニュアンス差で未確定、4件は未検証。**子の指摘をそのまま正本にしていない。**

## 8.1 新たに実測した操作（導入・合成）

- [導入（install）経路の実測](measure-install.md) — **`plugin-plan -action install` は未宣言の Workspace で `candidates:1`・`confirmationRequired:true` の計画を返す**。宣言済みなら `plan-tampered` で重複を拒否。`-signature` の読込み失敗は計画前に入力エラー（exit 2）。署名を渡さなければ `trust.signature:"not-asked"`。導入可否は選択と別資格（`verified:true` でも `adoptable:false`）。**子エージェントが報告前に失敗したため私が引き取った。**
- [plugins.md 編集に対する文書ポリシー試験の確認](doc-tests-check.md) — 子エージェントが、`docs/plugins.md` を読む／主張を検査する**19試験を実行し全PASS**を報告。**旧文（「3コマンド」「12語」）を固定する試験は存在しない**ことも確認。**私は編集後の文書に旧文が無く新文（6コマンド・14語）があることを実測し、文書ポリシー試験3件を自分で走らせて ok を確認した。**
- [記録された再現コマンドの再実行](repro-check.md) — 子エージェントが、`measure-install` と `measure-composition` に書かれた**再現コマンド15件を独立に再実行**した。**15件すべて「一致」・不一致0・実行できなかった0。** 唯一の差は記録時HEAD `d19cbcde4f` に対し実行時 `d62d7ca8db` で、記載の結果はそのまま成立した。**私はうち2件（candidate-set の `environment:""`・要件1件・候補 `tei.memo.store`、closure の `complete:true`・`direct:0`・`nodes:0`）を自分で実測して一致を確認した。**
- [合成（composition）経路の実測](measure-composition.md) — 子エージェントが作成。`plugin-candidate-set` は**呼び手が名指した能力だけ**を返し（`environment:""` で環境要件を自動列挙しない）、closure は**パッケージ自身の宣言した依存**だけを辿る（memo.store は依存0なので `complete:true` は「環境が満たされた」ではない）。`plugin-resolve` の結果は `environment`・`plugins`・`capabilities` の3キーで **`resolver` も `notEstablished` も持たない**（私は実測で確認）。bundle と environment 宣言が合成を表す。**私は `plugin-resolve` のキーと `candidate-set` の無旗時の既定（`requirements:0`・`environment:""`）を実測で確認した。**

## 8.2 新しい実装: `plugin-dependency-closure` / `plugin-dependency-coupling` / `plugin-candidate-set` の `-plugin`

**同じギャップが3コマンドにあったため、3つとも同じ形で `-plugin` を足した。**

**G2（パッケージのバイト列を持たない宣言済みプラグインについて依存を読めない）を解消した。** 設計判断と実装は私が行った。

- 設計: 閉包の walker `plugin.ResolveDependencyClosure(root Definition, catalog Catalog)` は**元々 Definition と Catalog だけで動く**。CLI入口だけが SB-1 バイト列を要求していた。そこで `-plugin <canonical id>` を足し、Workspace が既に持つ宣言を引いて**同じ walker・同じ workspace catalog**へ渡す。**第二の解決器でも第二の版選択規則でもない**（追加は lookup 1つ）。
- 実装: `cmd/tei/cli_plugin_dependency_closure.go`、`findDeclaredPlugin`、`source`（`package-bytes`/`declared-plugin`）と `declaredPlugin`（id・version・fingerprint）を報告に追加。`package` はポインタにして宣言モードでは出さない。`cli_command_decl.go`・`cli_flag_contract.go`・`main.go` の3面を更新。
- 拒否: 両方指定・どちらも無し・**Workspace が宣言していないID**は `INVALID_ARGUMENT`・exit 2。宣言していないIDに空の閉包を返すと「依存が無い」と読めるため。
- 試験: [`cli_plugin_dependency_closure_declared_test.go`](../../../cmd/tei/cli_plugin_dependency_closure_declared_test.go) が、**依存を1つ宣言する fixture** で `direct >= 1` と provider ノード到達を要求する（walk が実際に起きたことを確かめる）。パッケージモードの非回帰も同時に固定。
- 実測: `reference/workspace` の `tei.migration.atlas` で `source=declared-plugin`・fingerprint `a39b77d70f4b…`・`complete:true`。パッケージモードは従来どおり `source=package-bytes`・`verified:true`。
- **3つ目（`plugin-candidate-set`）**: `plugin.ResolveCandidates(definition, catalog, capabilityRequirement)` も `Definition` と `Catalog` だけで動くため、同じ形で `-plugin` を足した。**結果形は既存の鍵をそのまま保ち、`source` を足しただけ**（`plugin.CandidateSet` を埋め込んだ構造体を返す。Go の `encoding/json` は埋め込みを平坦化する）。**私は両モードのトップ鍵を実測した**: package モード `schemaVersion`・`environment`・`requirements`・`ambiguousRequirements`・`missingRequirements`・`notEstablished`・`source`・`package`／宣言モード 同 `source`・`declaredPlugin`（`package` 無し）。**既存の読み手は壊れない**。

### 8.3 `-world` 経路の実測

- [`-world` 経路での `-plugin` モード実測](oss-world-path-check.md) — `-world`（正規化 M0 IR JSON）でも両モードが動くこと、未宣言ID と「両方指定」が exit 2 で止まることを実測。**同じ宣言を `-workspace` と `-world` から読むと `declaredPlugin.fingerprint`・版・`closure.complete` がすべて一致した**（`4dd64a6e…`）。当初 `oss-world-path-check` 子へ委任したが報告もファイルも残さず終了したため、私が引き取った。

### 8.4 子エージェント（subagent_oss）の報告のうち、私が棄却したもの

**2件の報告を採用しなかった。** 子の主張をそのまま正本にしない。

1. **`oss-surface-impact` は「レポートを作成した」と報告したが、ファイルが存在しない**（`oss-surface-impact.md` は作業ツリーに無い）。報告の実在を確認できなかったため、内容を採用していない。
2. 同子は「`-plugin` を足すと**失敗必至のテストが6つ**（`cli_plugin_dependency_closure_test.go`・`advertised_plugin_commands_run_test.go`・`cli_command_decl_execution_test.go`・`cli_plugin_lifecycle_matrix_test.go` ほか）」と主張したが、**実測では全PASS**だった（`TestPlugin|TestCatalogSearch|TestCandidateSet|TestAdvertised|TestCommandDecl|TestSelectedFlags|TestSharedFlag|TestDependencyClosure` → `ok`）。**棄却する。**

採用した子: `oss-closure-analysis`（[oss-closure-feasibility.md](oss-closure-feasibility.md)）は、walker と catalog の再利用、環境選択が `notEstablished` に明記されている点をコードで示しており、**私の設計判断と一致**したため記録として残す。

### 8.6 レビュー指摘を受けて `-version` を足した（順序で起点を選ばない）

**PR にレビュー指摘が付いていた**（`2026-12-14T15:43Z`）。私が書いていないコメントで、3点の指摘があった。いずれも妥当だったため、実装と実測で確かめて反映した。

中心の指摘は「**単に安定 sort するだけでは版の意味が確定しない**」である。実測すると、`-workspace` は loader が順序を正規化するが、**`-world` は復号した配列の順序をそのまま保つ**。したがって位置で選ぶと**入力経路によって答えが変わる**。

したがって **sort ではなく明示選択**にした。`findDeclaredPlugin(plugins, id, version)`:

| 入力 | 挙動 |
| --- | --- |
| `-version` 空 | **唯一の宣言だけ許容**。複数版は `INVALID_ARGUMENT`・exit 2（`multiple declarations`）。**配列順は問わない** |
| `-version 指定` | その版だけを選ぶ。**未宣言の版は版を名指して拒否**（`is not declared at version "9.9.9"`）。別IDへはフォールバックしない |
| `-package` と併用 | **拒否**（`accepts -version only with -plugin: package bytes already fix the version`）。**黙って無視しない** |

3コマンド（closure・coupling・candidate-set）に同じ形で適用した。**既存の walker と coupling projection は変えていない**（レビューの見込みどおり）。

#### 試験（レビュー提案の fixture をそのまま）

`TestDeclaredVersionSelectsTheRootRegardlessOfCatalogOrder`: 同ID2版が**別の依存先**を要求する fixture（1.0.0→provider.a、2.0.0→provider.b）。`tei world` で作った world JSON の **plugins 配列を反転**して `-world` に渡し、両経路で「版未指定→拒否」「明示版→起点versionと到達先が一致」「未知版→名指して拒否」、加えて `-package`+`-version` の拒否を固定した。

`TestFindDeclaredPluginDoesNotChooseAVersionByOrder` も拡張（順序対照＋明示版の順序非依存＋未知版＋別ID不選択）。

#### 広告の二つの源を測って分けた

負例対照の途中で、**`optionalFlags`（型付き）は受理flagの許可表から、`optional`（散文）は宣言テキストから来る別の源**であることが分かった（散文だけ外しても試験が通ってしまい、実装を読んで判明）。片方だけを検査する表明は空振りするため、`TestEveryAdvertisedPluginCommandRuns` に**両方**を要求する表明を足した:

- `optionalFlags` が `version` を載る（許可表が欠ければ落ちる）
- 散文が `-version` を名指す（宣言テキストが欠ければ落ちる）
- `-version 1.0.0` で3コマンドとも `ok`・`source=declared-plugin`・`declaredPlugin.version=1.0.0`

**負例対照は2通り**（許可表を外す／散文を外す）で、どちらも FAIL することを実測し、戻して `ok`。**最初は片方しか効いていなかった**ことも記録しておく。

### 8.5 他セッションが私の実装の欠陥を直した（調整の記録）

**同じ branch に別セッションが `36705bdee7`（`fix(plugin): refuse ambiguous declared dependency roots`）を push していた。** 私の `findDeclaredPlugin` は、Workspace が**同じ ID を複数宣言している**場合に**最初の1件を黙って返していた**。版順で選んでしまう欠陥である。

修正内容（他セッション）: `findDeclaredPlugin` を `(Definition, bool)` から `(Definition, error)` へ変え、**0件**と**2件以上**を別のメッセージで拒否する。`TestFindDeclaredPluginDoesNotChooseAVersionByOrder` を追加。

私の対応:
- **上書きしていない。** 私の側の main マージと他セッションの修正を**マージ**して統合した（`0181de4f04`）。
- 検証: `go build ./cmd/tei` ok、`TestDependencyClosureWalksADeclaredPlugin` PASS、`TestFindDeclaredPluginDoesNotChooseAVersionByOrder` PASS。
- **この欠陥は私の実装が持ち込んだものである。** 他セッションの修正が正しい。以後 `-plugin` モードの正本はこの修正を含む状態とする。

**私は修正の効果を自分の環境でも実測した**（他セッションの単体試験を読むだけにしていない）。同じIDを2版（1.0.0・2.0.0）で宣言する一時 Workspace を作り、両コマンドを走らせた:

| コマンド | exit | `ok` | `error.code` | メッセージ |
| --- | --- | --- | --- | --- |
| `plugin-dependency-closure -workspace <ws> -plugin tei.dup` | **2** | `false` | `INVALID_ARGUMENT` | `plugin tei.dup has multiple declarations in the supplied catalog: -plugin requires one unambiguous declaration` |
| `plugin-dependency-coupling -workspace <ws> -plugin tei.dup` | **2** | `false` | `INVALID_ARGUMENT` | 同上 |

**版順で最初の1件を黙って選ぶ挙動は無くなっている。** 曖昧さは入力の問題として拒否される。

## 10. CI の結果（実測）

HEAD `f6d01bbab3`（最新 main をマージ後）で **PR #8784 の CI が 29/29 すべて pass** した（`gh pr checks 8784` で 29 PASS・0 PENDING・0 FAIL）。

### 10.1 AEL 検査（AGENTS.md の新しい規則）

`AGENTS.md` に「変更の前後で `go run ./cmd/tei ael check -root . -format text` を実行し、AEL の宣言（`ael/tei.ael.json`）に反する構成・依存・規約・制約を持ち込まない」という規則が加わったため、最新 main をマージした後の tree で実行した。実測:

```text
packages=595 components=5 rules=11 findings=0 errors=0 warnings=0
scope: roots=cmd,core,internal,plugins,tools files=6265 build-tagged-skipped=88 nested-modules=2
status: clean
```

**findings 0・errors 0・warnings 0・`status: clean`。** 私の変更（`plugin-dependency-closure`/`coupling` の `-plugin`、語彙検査、文書修正）は AEL 宣言に反していない。

- 途中、`repository-health` と実画面描画系が長時間 `queued` に留まることがあったが、これは GitHub Actions のランナー混雑であり、実行後は pass した。
- ローカルでも同じ HEAD で `go build ./cmd/tei`・当該試験・`repository-plan-check`・`repository-architecture-check` が ok であることを確認済み。
- **`cmd/tei` 全体の実画面描画試験は、この環境で元から赤い**（pristine main で同じ失敗を実測済み）。

### 10.3 `cmd/tei` 全試験を実行した（了解済みの赤以外は失敗0）

`-version` を足した後、影響範囲を絞った試験だけでなく **`cmd/tei` の全試験**を実行した（約974秒）。結果:

```text
--- FAIL: TestTheDeclarationsCommandOutputIsDrawnOnTheRealScreen
--- FAIL: TestTheFaithfulPairsAreDrawnOnTheRealScreen
--- FAIL: TestTheDeclaredInstantsKeepTheirOrderOnTheRealScreen
--- FAIL: TestThePartialDeclarationsAreMissingAndNotDrawn
--- FAIL: TestTheRealWorkspaceIsDrawnAtThePlacedPoints
--- FAIL: TestTheRealWorkspaceNetworkIsDrawnInEveryNonDeclaredLayout
--- FAIL: TestTheRealWorkspaceMapAndTimelineAreDrawnAtTheDeclaredPoints
FAIL	tei/cmd/tei	974.289s
```

**失敗は7件で、すべて `graph_*_screen_test.go`（実ブラウザ描画）である。** この環境には Python/Playwright が無いため、**試験本体に到達する前に落ちる**（pristine main で同じ失敗を実測済み）。**plugin 系・コマンド体系・フラグ体系の試験に失敗は 0 件。** 共有フラグ `-version` の追加と許可表・宣言・help の変更が、他のコマンドの試験を壊していないことを、この全数実行で確かめた。

## 10.2 見つけた契約の曖昧さ: `requiredFlags` が「exactly one of」を表現できない

`-plugin` を3コマンドに足した後、`tei commands`（`tei.cli.discovery/v0`）の記録を実測した。**新しい旗は広告されている**（`required`・`optional` の散文に `-plugin` が現れる）。しかし**型付きの `requiredFlags` に問題がある**。

| コマンド | `required`（散文） | `requiredFlags`（型付き） |
| --- | --- | --- |
| `plugin-dependency-closure` | `exactly one of -package or -plugin` | `[package, plugin, workspace, world]` |
| `plugin-dependency-coupling` | 同上 | 同上 |
| `plugin-candidate-set` | 同上 | 同上 |

`requiredFlags` は「**exactly one of A or B**」を**両方 required として平坦化**する。読み手は「`-package` と `-plugin` の両方が同時に必須」と読めてしまい、実際には同時指定は `INVALID_ARGUMENT` で拒否される。

**これは私の変更が作った問題ではなく、既存の契約の曖昧さである。** 実測すると「exactly one of」を使う既存コマンドが同じ形になっている:

```text
validate:      required=[exactly one of -workspace or -world]  requiredFlags=[workspace,world]
plugin-lock:   同上                                             requiredFlags=[workspace,world]
plugin-resolve:[exactly one of -workspace or -world | -environment] requiredFlags=[workspace,world,environment]
plugin-runtime-plan: 同上                                       requiredFlags=[workspace,world,environment,plugin-lock]
```

**つまり `workspace` と `world` が同時に必須であるかのように広告されている（実際は排他）。** 私の変更は `package`/`plugin` にも同じ曖昧さを広げた。

**修正は私の側で行っていない。** `requiredFlags` の形は discovery 契約（`tei.cli.discovery/v0`）の一部であり、多数のコマンドの広告が同時に変わる。**所有は #6961／P0-2 の台帳側**であり、単独で書き換えるべきではないと判断した。**この記録はその判断材料として残す。**

## 10.4 AI/CLI利用者が「必要なPlugin」から「使い方」へ到達できるかの実測

[measure-ai-discovery.md](measure-ai-discovery.md) — objective の「AIがCLIを介して必要なPluginと利用知識を発見できる体験」を実測した。当初 `oss-ai-discovery` 子へ委任したが報告もファイルも残さず終了したため、私が引き取った。

**訂正して記している**: 初回は「使い方を返す欄が無い」と書いたが、それは `plugin-catalog-search` だけを見た誤り。`plugin-inventory -plugin <id>`（detail）は `capabilities[].actions`・`permissions`・`external[]`・`levels[]` を返し、「どのPluginがその能力を提供し、何をし、何の権限を要するか」は読める（実測: `tei.migration.atlas` → `deployment-executor`・action `database-release`・権限3件）。

**残る隙間は Narrow された**:
- `standard-bindings`（項目単位の結びつきを返す唯一のコマンド）が選抜入口 `tei commands` に無い。**ただし未広告は同族の投影群（`operation-api`・`data-linkage`・`event-envelope` など）全てに共通で、広告集合は意図的に選抜された部分集合（#6961 C3）。私が一 Command だけ足すべきではないと判断した。**
- `documentReadPreflight` は selection の事実だけを答える。`disclosure`・`readEligibility` は実装で初期値のまま（欠陥ではなく設計。コメントが「publication eligibility として扱ってはならない」と明記）。

**失敗時の復旧も実測した**: `reference/workspace` の複製を壊して `plugin-lock-status` を走らせ、解決不能（`^1`→`^2`）は `unresolved`・候補0件、解決可能（選択から1件外す）は `stale`・`plugin-not-selected`・候補1件（`issue-new-plugin-lock`、caveats は「この読み取りは発行も置換もしない」等）。復旧は既存機構へ接続している。

### 10.5 失敗時の復旧が「読取」でなく「成立する」ことを実測・固定した

`measure-ai-discovery.md` の失敗時復旧を、**検出だけでなく復旧の成立まで**実測した（`reference/workspace` の複製を使う）。

| 手順 | コマンド | 結果 |
| --- | --- | --- |
| 1. 基線 | `plugin-lock-status` | `status=current`・`drifts=0` |
| 2. 壊す（同じ ID の版の定義内容を変更） | `plugin-lock-status` | **`status=stale`**・drift **`plugin-fingerprint-moved`**（`tei.database.postgres`）・候補1件 |
| 3. 復旧（候補が名指す経路） | `plugin-lock -workspace <ws> -out <ws>/.tei/plugin-lock.json` | **exit 0**・8プラグインを pin |
| 4. 確かめる | `plugin-lock-status` | **`status=current`**・`drifts=0`・候補0件 |

**したがって失敗時の復旧は「計画や読取に留まる」のではなく、既存機構（検出→候補→再発行→確認）で実際に成立する。** これを [`cli_plugin_lock_recovery_test.go`](../../../cmd/tei/cli_plugin_lock_recovery_test.go) の `TestPluginLockRecoveryIssuesANewLockAndBecomesCurrent` で固定した。既存の `TestPluginLockStatusReportsAFingerprintMove` は**検出まで**で止まっており、復旧が成立するかは未検証だったため、この全行程の試験を足した。

**途中で測った副次的な所見（いずれも正しい設計の表れ）**:
- **空白だけの変更では drift は生じない。** 指紋はバイト列ではなく意味で、空白の編集で不要な drift を作らない。
- **不正な宣言への復旧は拒否される。** `provider postgres_v2` のように不正な値へ変えると `plugin-lock` は `INVALID_PLUGIN_DATABASE_PROVIDER_SUPPORT` で拒否する（復旧が不正な Workspace を洗い落とせない）。
- **機能に必要な Plugin を外す復旧も拒否される。** `editor.sql_analysis` に必要な editor-intelligence を外すと `ENVIRONMENT_FEATURE_PLUGIN_MISSING` で拒否する。
- 非対称: `plugin-lock-status` は不正な宣言に対しても drift を報告するが、`plugin-lock` は検証で拒否する。**検出は寛容、再発行は厳格**であり、これは意図的である。

### 10.6 別セッション（authz/organization slice）からの照会への回答

[coordination-authz-orgaccess-2026-12-15.md](coordination-authz-orgaccess-2026-12-15.md) — 「deployment mapping principal→Person, policy-role→org-role, case→handling unit を供給できる最小の Plugin semantic-binding/explicit-wiring 契約はどれか、第二の registry/authority を作らずに」という照会への回答。

**結論**: 最小の契約は `standard-component` の `item` 結合（`internal/standardcomponent`）であり、第二の registry は要らない。ただし principal→Person は `item` で表せ、**policy-role→org-role と case→handling unit は別の型**なので `item` では無理に表さず、(c) orgaccess 適用側で候補集合を返す案を推奨した。参照 operation は tools レベルで閉じず Issue/Owner に結び付けるべき、という理由付き。

### 10.7 選択・版判定が一箇所になっていることの確認

[selection-single-rule-audit-2026-12-16.md](selection-single-rule-audit-2026-12-16.md) — 「二重の依存解決器を作らないでください」に対し全grepで確認。

- **selection**: 製品コードは `Catalog.SelectedRequirements` 一箇所（本サイクルで2件を統合）。残る2箇所（inventory の direct-only・plugin_plan の fallback）は意図的で、コメントまたは文書で区別されている。
- **version**: `CompatibleMajor` は `model.go:206` の一箇所。19箇所の呼び出しがすべて通る。`adoption.go` の `majorOf` は薄い wrapper（定義1・呼び出し1）。

### 10.8 Lock 経路の選択判定監査

[oss-lock-path-audit.md](oss-lock-path-audit.md) — 委任した子が失敗したため引き取って実施。

- **Lock 経路は共有規則を使う**: `BuildLock`/`ReissueLock` は `ResolveEnvironment`、
  `BuildLockScoped`/`ReissueLockScoped`/`UpdateRuntimeLockScoped` は
  `DefinitionsSelectedBy` → `SelectedRequirements`。CLI 側は own predicate を持たない。
- **bundle 経由の選択は Lock に載る**（実測）: plugin を直接指定せず bundle だけを
  指名する Workspace で `tei plugin-lock` → `tei.auth.standard@1.0.0` が pin された。
- **独自述語は見つからなかった**。選択は `Catalog.SelectedRequirements`、版は
  `Catalog.CompatibleMajor` で一箇所。

## 引き継ぎ

次の担当は **[HANDOFF-2026-12-16.md](HANDOFF-2026-12-16.md)** から読む。実測済み・未達・Owner 判断待ちを一覧で分けてある。

[#8558（#1251 P-1251-1）の受入測定](issue-8558-acceptance-measurement.md): `cmd/tei` の依存に `internal/plugin/implementation`・`transform` が**まだ載っている**（直接 import ではなく `internal/plugin/runtime` 経由の間接依存）。#8558 は OPEN・PR 未作成なので受入は未達。

[権限の付与状態はどこで埋まるか（実測）](grant-state-measurement-2026-12-16.md): lock を伴うと `plugin-inventory` の detail で `reasonCodes` が空になり `lockPinned`・`runtimeBoundary`・`runtimeTrust` が生える。ただし **`grant-unverified` が消えても `capabilities[].permissions`（宣言）は不変**で、CLI はけっして `granted: true` を吐かない。`plugin-runtime-plan` は権限・grantGaps を**出さない**（前回証拠の記述は誤りと判明）。

[権限が拒否/付与されるケースの実測](permission-denied-2026-12-16.md): grant を1行消した Workspace で測った。`plugin-inventory`（lock 有り）は `permission-missing` を出し、`plugin-runtime-plan` は **exit 1・`CAPABILITY_PERMISSION_NOT_GRANTED`**（権限名を明示）。逆に grant を戻すと exit 0・`reasonCodes` 空・`command`/`sandboxPolicy`/`artifact.digest` が現れる。**宣言・計画可能性・実行が別の問いとして分離されている。**

[前提 Skill と能力低下の既存機構（親による実測）](skill-precondition-verified-2026-12-16.md): **「Skill」は製品の Plugin 契約に存在しない**（`internal/plugin` の grep 0件）。`plugin.Definition` が宣言できる依存は3種（`Requires`・`RequiresCapabilities`・`External`）だけで、Skill を要求する欄は無い。自動導入の機構は**無し**（install の適用入口自体が無い）。最も近い既存機構は `Level` の `no-provider`/`multiple-providers`/`unsupported`（provider の被覆）。Skill を別概念にすべきかは #951 の判断。

[#8454 の発行経路（親による実測）](issue-8454-lock-issuance-verified.md): **`generators[]` の本番書き手はゼロ**。`generationInputs[]` は4種（`authoring`/`target-contract`/`go-target`/`generator-executable`）のうち**3種が書き手ゼロ**で、残る1種も `-pin-generator` が **Linux 専用**（`:46-48` "requires Linux procfs"）で一台の pin 更新に限られる。読む経路（`cli_target_shared_lock.go`）は在る。再生成で消えないこと・`ReissueLockScoped` が検証できない pin を拒否することも実測。子の「作成した」報告はファイルが存在しなかったため親が全経路を読み直した。

[AI/CLI 単独の発見→利用知識→依存→承認の経路の実測](ai-discovery-chain-2026-12-16.md): 実バイナリで `reference/workspace` に対し一巡させた。発見（`totalMatched=2`）→ 利用知識（`capabilities`・`databaseProviders`・`reasonCodes: grant-unverified`・`remediation: supply-plugin-lock`・`evidence`）まで到達。実 Host 実行・適用は未達。

## 12. 次の担当へ渡す判断

1. **#951**: `language-plugin`・`operator`・`test-diagnostic` を `CapabilityKind` として採用するか、`ExternalRequirement` や別軸のままにするか。採用しないなら、P0-3 の「共通基盤を完成」の定義をこの三つを除いた範囲へ書き換える。
2. **#1251**: 選択済みProviderの実呼出しをCLIから一縦断（S2）。`plugin-runtime-plan` の計画を実行へ昇格させない境界を保つ。
3. **依存関係解決の入口**: パッケージのバイト列を持たない宣言済みプラグインについて、`plugin-dependency-closure` の閉包を読める経路を足すか、`plugin-resolve`/`plugin-inventory` を正として文書化するか。第二の解決器は作らない。（§1.1 で「入口が二つ」ではなく「両入力を要る」に訂正済み。）
4. **P0-2 担当（#6920/#6961）**: §6 の4コマンドの placement と宣言を統合前に足す。**§6.1 の実測により、作業はそれより広い**: `cli_result.go` の衝突で main が足した結果符号6個以上も宣言側へ載せ替える必要がある。素朴に「自分のリファクタ側を採る」とコンパイルが通らない。`TestCommandSystemCoversTheDispatchSurface` の FAIL は推論であり未実測。
5. **交換の導線**: 二つの Lock の比較は成立している（§1.2）。**適用の入口が無いのは意図的な境界で、#2550 が所有する**（`cli_contract_values.go` のコメント）。この記録は apply を未実装の穴として扱わない。適用の資格・確認・再読込を決めるのは #2550 である。
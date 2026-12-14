# plugins.md と実装の食い違い監査

- **HEAD**: `9c3a93865f8ae3e9f507256bbaa0d4923b1612af`
- **監査対象**: [`docs/plugins.md`](../../../docs/plugins.md)（全1111行を読んだ）と [`docs/adding-an-operator.md`](../../../docs/adding-an-operator.md)
- **観点**: プラグイン六操作（探索/search・選択/selection・構成/configuration・依存関係解決/dependency resolution・実行/execution・交換/exchange）について、文書が述べるCLIの振る舞い（必須旗・受理値・終了コード・何を確立しないか）
- **照合先**: `cmd/tei/cli_command_decl.go`・`cmd/tei/cli_contract_values.go`・`cmd/tei/cli_result.go`・`cmd/tei/main.go`・`cmd/tei/cli_plugin_*.go`・`internal/plugin/*.go`
- **方法**: コード読取りのみ。実バイナリ・実Workspaceでの実行はしていない（[この監査が確認していないこと](#この監査が確認していないこと)）。
- **結果**: 六操作に関する主張 約70 点を照合し、現HEADの実装と食い違うものは **8 件**（high 1・mid 3・low 4）。
- **行番号**: すべて HEAD の行番号。

## 食い違い

| 箇所(docs/plugins.md:行) | 文書の主張 | 実装の実際 | 根拠(file:line) | 重要度(high/mid/low) |
| --- | --- | --- | --- | --- |
| `docs/plugins.md:247`・`:1103` | **`plugin-lock` では既存 Lock を渡す `-plugin-lock` が引数の検査で拒否される**（実測: `plugin-lock does not accept -plugin-lock`）。だから再発行のライブラリ経路は CLI から呼ばれない。 | **受理する。** `plugin-lock` に `-plugin-lock` を渡すと既存 Lock を読み、`ReissueLockScoped` で再発行する（成功時は置換後の Lock を返す。生成pinを持つ Lock は Sources 無しでは拒否される）。「CLI から呼ばれない」という帰結も成り立たない。 | [`cli_result.go:513-544`](../../../cmd/tei/cli_result.go)、とくに `:529` の `if pluginLockPath != ""` と `:540` の `catalog.ReissueLockScoped(environments, previous, nil)`。受理を前提とした試験 [`cli_plugin_lock_input_test.go:155-241`](../../../cmd/tei/cli_plugin_lock_input_test.go)（`:190` で `resultCommandJSON(..., "plugin-lock", ..., path, ...)` を呼ぶ）。caveat 文言も `-plugin-lock` を再発行として扱う [`lockdrift_remediation.go:92`](../../../internal/plugin/lockdrift_remediation.go)。 | high |
| `docs/plugins.md:285` | **`-revocations` を受け付けるのは `plugin-package-verify`・`plugin-package-adoption`・`plugin-plan -action install` の3コマンドだけ**。 | **6コマンドが受理する。** 上記3つに加え `plugin-package-switch`・`plugin-package-conformance`・`plugin-plan-recheck` も `-signature`／`-trusted-key`／`-trusted-keys`／`-revocations` を受理する（同一の `loadPluginTrustMaterial` を通る）。 | [`cli_command_decl.go:207`](../../../cmd/tei/cli_command_decl.go)（adoption）、`:218`（switch）、`:239`（conformance）、`:556`（recheck）、`:567`（plan）。`loadPluginTrustMaterial` の呼出しは [`cli_plugin_package_switch.go:71`](../../../cmd/tei/cli_plugin_package_switch.go)、[`cli_plugin_package_conformance.go:71`](../../../cmd/tei/cli_plugin_package_conformance.go)、[`cli_plugin_plan_recheck.go:130`](../../../cmd/tei/cli_plugin_plan_recheck.go)、[`cli_plugin_package_verify.go:46`](../../../cmd/tei/cli_plugin_package_verify.go)、[`cli_plugin_package_adoption.go:75`](../../../cmd/tei/cli_plugin_package_adoption.go)、[`cli_plugin_plan.go:96`](../../../cmd/tei/cli_plugin_plan.go)。 | mid |
| `docs/plugins.md:597` | `plugin-package-conformance` の **`notEstablished[]` は12語**。 | **14語。** 合成する4投影の天井の和集合は `build-execution`・`source-to-build-binding`・`publication-or-origin`・`publisher-signature`・`contract-conformance`・`consumer-adoption`・`runtime-authority`・`install-or-enable`・`publisher-key-binding`・`revocation`・`provider-binding-coverage`・`workspace-declaration`・`in-progress-invocation-version`・`applied-data-migration-reversal`。12語では現在の合成を数えられない。 | 和集合の実装 [`conformance.go:236-255`](../../../internal/plugin/conformance.go)。構成要素: [`package_verify.go:124-133`](../../../internal/plugin/package_verify.go)、[`signature.go:132-136`](../../../internal/plugin/signature.go)、[`adoption.go:112-122`](../../../internal/plugin/adoption.go)、[`package_switch.go:115-125`](../../../internal/plugin/package_switch.go)。 | mid |
| `docs/plugins.md:806-814`（主張は `:810`） | 「2つのプラグインが同じ能力を提供する」状態で **`plugin-resolve` は拒否しない**（`ok: true` で解決が進む）。 | **場合による。** 新しい版が一意なら解決するが、**同じ最新版の候補が2つ残るときは拒否する**（`DiagnosticDuplicatePluginVersion`）。文書自身の `:627`・`:644` が「同じ最新版の候補が2つ残るときだけ拒否」と正しく述べており、`:810` の表は一般化しすぎている。 | [`capability_resolve.go:56-62`](../../../internal/plugin/capability_resolve.go)（Step 3 が `DiagnosticDuplicatePluginVersion` を返す）。 | mid |
| `docs/plugins.md:1059` | `plugin-plan-recheck` が比べる語は**閉じた集合**で、列挙は `settings-version`・`declaration-fingerprint`・`source-fingerprint`・`plugin-lock-fingerprint`・`permission`＋install の7語。 | **14語。** 列挙に `source-fingerprint-provenance` と `target-lock-fingerprint` が抜けている（文書自身は `:1066`・`:1069` で両者を比較していると述べている）。 | [`plugin_plan_recheck.go:21-44`](../../../internal/operations/plugin_plan_recheck.go)（語彙定数）と `:49-68`（`snapshotFieldOrder` 14語）。 | low |
| `docs/plugins.md:1062` | install の計画を照合するときは同じ `-package` と**信頼材料**を渡す。**渡さなければ `INVALID_ARGUMENT`**。 | **信頼材料を欠いた場合は `INVALID_ARGUMENT` にならない。** `INVALID_ARGUMENT` になるのは `-package` の欠落だけ。信頼材料を渡さない照合は、その問いを「問われていない」として現在の事実を組み、記録との差を `moved[]` で返す（`-package` 欠落の実測記述は `:1065-1066` にある）。 | [`cli_plugin_plan_recheck.go:79-90`](../../../cmd/tei/cli_plugin_plan_recheck.go)（`-package` 欠落だけが `INVALID_ARGUMENT`。材料の有無は検査しない）、`:122-138`（材料が無くても incoming を作り再計画する）、[`cli_plugin_trust_material.go:56-69`](../../../cmd/tei/cli_plugin_trust_material.go)（材料が空ならエラーにせず `(nil, 0, nil)` を返す）。 | low |
| `docs/plugins.md:748`・`:758-759`・`:766`・`:824-825` | `ResolveEnvironmentScoped` は `cmd/tei/cli_result.go:390`・`:471`、`BuildLockScoped` は `:446`、runtime-plan の `-plugin-lock` 検査は `:452` に在る。 | **すべて移動している。** `ResolveEnvironmentScoped` は `:468`・`:574`、`BuildLockScoped` は `:549`、`command == "plugin-runtime-plan" && pluginLockPath == ""` は `:555`。`:440` の `BuildLock` も現在は存在しない（`plugin-lock` は `BuildLockScoped`／`ReissueLockScoped` を使う）。 | [`cli_result.go:468`](../../../cmd/tei/cli_result.go)、`:549`、`:555`、`:574`（`:748` が指す `BuildLock` は同ファイルに無い）。 | low |
| `docs/adding-an-operator.md:25` | 解決は `ResolveImplementations`（**`:845` 付近**）が行う。 | **`:1871`。** 800行以上離れており「付近」ではない（`BuiltinImplementations` の `:93` 付近は現在 `:95` で整合）。 | [`operator_selection.go:1871`](../../../internal/semantic/validationeval/operator_selection.go)（`func ResolveImplementations`）、`:95`（`func BuiltinImplementations`）。 | low |

### 補足（文書外の所見）

- `plugin-lock` の `-plugin-lock` 受理は、`tei commands` の広告とも食い違っている。[`cli_command_decl.go:521`](../../../cmd/tei/cli_command_decl.go) の `plugin-lock` の `Optional` は `-environment`・`-out`・`-pin-generator` だけで、`-plugin-lock` を広告していない。つまり「文書が拒否と書く／実装は受理する／広告は載せない」の三者が揃っていない。本監査の主対象は文書だが、根拠として記録する。
- 信頼材料の旗ヘルプ（[`main.go:631-635`](../../../cmd/tei/main.go)）は `plugin-package-verify/plugin-plan install/plugin-package-adoption` の3コマンドしか名指していない。文書 `:285` の「3コマンド」はこの古いヘルプ文と整合するが、実装が受理する6コマンドとは一致しない。

## 検証できなかった主張

コード読取りだけでは確立できない、または今回の観点・範囲の外にある主張。食い違いとは区別する。

- **文書が「実測」と称する数値・JSON・終了コード**（例: `:16-21` の `catalogSize: 8`・`totalMatched: 1`、`:238-245` の `status`/`reason` 文言、`:430-432` の `plugins: []`、`:594-597` の `conformant`/`firstFailure`、`:947-958` の候補数、`:1039-1041` の `additional`/`candidates`、`:1065-1069` の `matches`/`moved`）。本監査はコードの構造・語彙を照合しただけで、バイナリを走らせた再現はしていない。とくに「実測当時の HEAD」は README の `1a661e9599` であり、現HEADの挙動を実測で裏づけてはいない。
- **`tei self-build` の主張**（`:121-160` の `-strong` の終了コード2、`l2b`・`qualified` の意味、`darwin` 未観測など）。六操作の外なので照合していない。
- **SQL Dialect Plugin の主張**（`:56-72` の既定 registry が postgres/sqlite のみ、`Dialect` の13メソッド）。六操作の外なので照合していない。
- **OS 依存の実挙動**（`:168`・`:186-189` の Linux procfs pin、Windows での `requires Linux procfs` 拒否、`:186` の `-generator-lock` 併用拒否の Windows での不可観測）。コード上の `runtime.GOOS` 分岐と拒否文言は確認したが、実行はしていない。
- **`plugin-lock-status` の実測条件**（`:251-267` の `comparison.status` と `drifts` の組み合わせ）。比較器のコードは読んだが、文書が述べる3状態を実Workspaceで再現していない。
- **`docs/adding-an-operator.md` の CI ワークフロー4箇所の行番号**（`:11`・`:88`・`:245`・`:268`・`:297`・`:391` 付近）。YAML は今回読んでいない。

## この監査が確認していないこと

- **実バイナリを走らせていない。** 終了コード、stdout の JSON 値、ファイル副作用（`-out` の書き込み、既存ファイル無変更）は、コードから導いた説明であり実測ではない。`reference/workspace` は変更していない。
- **`tei commands` の広告と実装の一致**は、文書の主張に関わる範囲でしか確認していない。広告自体の欠落（上記補足の `-plugin-lock` など）は文書の記述外なので、食い違い表には含めず補足に置いた。
- **`docs/plugins.md` の六操作以外の節**は監査していない。具体的には SB-1パッケージ構築の入力受理契約（`:106-119`）、`plugin-lock` の生成pinの読む側（`:178-208` の一部）、実行時の信頼境界（`:357-373`）、署名・trust 文書の作成手順（`:468-556`）、`self-build`（`:121-160`）、SQL Dialect（`:56-72`）。
- **`internal/plugin` の全ファイル**ではなく、六操作に関係するファイル（`catalog_search.go`・`capability_resolve.go`・`dependency_closure.go`・`lock_codegen.go`・`lockdrift.go`・`adoption.go`・`conformance.go`・`package_switch.go`・`plugin_plan.go`・`plugin_plan_recheck.go`・`version_compatibility.go`・`runtime/model.go` の該当部）だけを読んだ。文書が引用する他のファイルの全数確認はしていない。
- **過去のHEADとの比較**はしていない。この監査は現HEADの実装だけを正とし、「文書の実測当時は正しかった」可能性を判定しない。文書の日付・実測記録の整合は本監査の対象外。
- **テスト・CI は走らせていない。** 引用した試験はコードとして読んだだけであり、PASS を確認していない。

## Lead 検証（統合時に私が実測した結果）

この監査は子エージェント（`audit-docs-drift`）が作成した。**統合前に私が主要な指摘を実測で確かめ、1件を棄却し2件を確定して修正した。**

| 指摘 | Lead の判定 | 根拠 |
| --- | --- | --- |
| **HIGH**: `docs/plugins.md:247` の「`plugin-lock` は `-plugin-lock` を拒否する」は誤りで、実装は受理して再発行する | **棄却（子の誤り）** | 実バイナリで3通り試した: `-workspace` のみ／`-workspace -out` 併用／`-world` 併用。**いずれも `INVALID_ARGUMENT: plugin-lock does not accept -plugin-lock`・exit 2**。文書の主張が正しく、子の指摘が誤り。 |
| **mid**: `-revocations` を「3コマンド」と閉じた枚挙しているが実装は6コマンド | **確定** | 6コマンドすべてで旗を受理することを実測（拒否理由がパッケージ不在等へ進む）。さらに `loadPluginTrustMaterial` の非テスト呼出しが6箇所あり、**実際に一覧を読む**ことを確認。文書を6コマンドへ修正した。 |
| **mid**: conformance の `notEstablished[]` を「12語」としているが実際は14語 | **確定** | `plugin-package-conformance -workspace examples/first-plugin -environment development -package <SB-1>` を実行し、**14語**（14個の語を列挙）を実測。文書を14語＋語の列挙へ修正した。 |
| mid: `plugin-resolve` の重複提供元の扱い | **未確定（ニュアンス差）** | `internal/plugin/capability_resolve.go` の Step 3 は「**同一最新版**の候補が2つ」のときだけ `DiagnosticDuplicatePluginVersion` で拒否する。文書の主張は「2つの提供元が同じ能力を提供する」状態で拒否しないというもので、**版が違えば newest が勝ち拒否しない**ため両立する。**明確な食い違いとは判定しない。** |
| low（`cli_result.go` の引用行番号の移動、`adding-an-operator.md` の行番号） | **未検証** | 行番号は子の読取時点のもので、私の検証はしていない。 |
| low: `:1059`「recheck の閉じた語彙列挙が14語中12語」・`:1062`「信頼材料欠落が `INVALID_ARGUMENT` にならない」・`:825` 関連 | **未検証** | 子の報告のみ。私は実測していない。**未検証であることを明示する。** |

**したがって本監査の8件のうち、私が確定したのは2件（どちらも文書を修正済み）、棄却したのは1件、未確定1件、未検証4件である。** 子の指摘をそのまま正本として採用していない。
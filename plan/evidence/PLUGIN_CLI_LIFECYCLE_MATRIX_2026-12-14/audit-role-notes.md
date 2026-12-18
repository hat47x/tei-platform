# role表の note と実装の照合

- HEAD: `9c3a93865f`（branch `feat/p0-3-plugin-cli-matrix`。origin/main をマージ済み）
- 目的: `internal/plugin/management/roles.go` の note が「選択がどこで起きるか」を正しく名指しているかを、コードで確かめる。
- **委任の記録**: この監査は当初 `audit-role-notes` 子エージェントへ委任したが、**報告を返す前に失敗した**（ファイルを作らずに終了）。本節は私が引き取って実施した。

## 1. 主張ごとの照合

| # | 主張 | 実装での確認 | 根拠 | 判定 |
| --- | --- | --- | --- | --- |
| 1 | `language-plugin` の選択は `workspace.resolveAuthoringLanguages` | 関数が存在し、`loader.go` から呼ばれる。パッケージは `internal/plugin` を import しない（`tei/internal` の import が無い） | `internal/workspace/authoring_language.go:119`（定義）、`internal/workspace/loader.go:305`（呼出し） | **一致** |
| 2 | `operator` の選択は `validationeval.ResolveImplementations` | 関数が存在。import は `core`・`semantic`・`semantic/numberwithin` の3つのみで `internal/plugin` は無い | `internal/semantic/validationeval/operator_selection.go:1871`（定義）、同ファイルの import 一覧 | **一致** |
| 3 | `target-generator` の生成は `targetgen.Resolve`、実行物ピンは Lock の `generationInputs` から照合 | `targetgen.Resolve` が存在。`cmd/tei/cli_target_shared_lock.go:42` が `plugin.LookupLockedGeneratorExecutable` を呼び、`lock.GenerationInputs` の `GenerationInputGeneratorExecutable` を照合する | `internal/targetgen/targetgen.go:197`、`cmd/tei/cli_target_shared_lock.go:42,47-48` | **一致** |
| 4 | Operator と Language は Lock に固定を持たない | Lock が受理する `GenerationInputKind` は **4つだけ**: `authoring`・`target-contract`・`go-target`・`generator-executable`。**operator 用・authoring-language 用の kind は無い**。`internal/plugin` の非テストコードに operator のピンへの言及も無い | `internal/plugin/lock_codegen.go:103-106` | **一致** |

**中心的な主張4件はすべて一致した。**

## 2. 監査で見つかった不正確さ

**無い。** ただし次の2点は「正確だが不完全」であり、不正確とは区別して記す:

1. **`target-generator` の note は「プラグイン行とは別」と「ピンは照合される」を両方言う**が、`internal/targetgen` の非テストファイル自体は `internal/plugin` を import しない。**接続は CLI 層（`cli_target_shared_lock.go`）にある。** note の「Lock の generationInputs から照合される」は正しいが、**どの層で接続しているか**は書いていない。
2. **`test-diagnostic` の note「プラグイン契約に種別が無い（#4225/#3267/#1180）」は、選択機構を名指していない。** 他の未採用2件（language・operator）には機構名を足したが、この1件だけは足していない。**これは意図的な差ではなく、単に未調査のままである。** （本監査でも `test-diagnostic` の選択機構を特定できていない。）

## 3. この監査が確認していないこと

- `workspace.resolveAuthoringLanguages` が「`*.tei.md` の言語選択」の唯一の入口であること（他の選択経路が並存しないか）は確認していない。
- `validationeval.ResolveImplementations` が Operator 選択の唯一の入口であること（他に選択経路が無いか）は確認していない。
- Lock に将来 operator/language の kind が加わる可能性は、この監査の範囲外である（現時点で4種という事実のみを確認した）。
- `test-diagnostic` の選択機構は**未特定**である。

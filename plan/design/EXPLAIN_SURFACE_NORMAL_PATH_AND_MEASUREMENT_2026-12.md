# 説明面の正規路一致・認知負担測定・語彙共通化（2026-12）

PR #8883（`tei dsl -explain` の説明面）を起点に、**製品の正規観測路と一致させ、
認知負担の測定手順を持ち、Notebook と語彙を共有する**ための計画である。

## 節の索引

- [1. 起点と現状](#1-起点と現状実測)
- [2. 何を達成するか](#2-何を達成するか)
- [3. 実行順](#3-実行順)
- [4. 検証コマンド](#4-検証コマンド)
- [5. 非目標・境界](#5-非目標境界)

## 1. 起点と現状（実測）

| 事項 | 実測 |
| --- | --- |
| `tei source-index` | **main にある**（`cmd/tei/source_index.go`）。product の正規観測路 |
| `tei dsl` / `reference/tei-dsl-surface` | **main に未統合**。Draft PR #8883 の `feat/dsl-comprehension-20261215` にある。2026-12-18 の当該測定準備時点の branch HEAD は `d7560532b6` である。
| 説明面の引用 | `ExplainWorkspace` は `LoadWorkspace` が添付した `SourceIndex` を引用する（artifact パス・byte fingerprint・byte range・role） |
| 初見者向け Operator 入力説明 | `ExplainOperatorInputsSeparateContractFromRuleBinding` が、宣言契約と規則割当の型・行範囲・欠損政策・if-presentを、手書き期待で区別する。JSON契約も `TestDslCommandExplainJSONWritesThePacket` で照合 |
| 正規観測路との一致 | `TestExplainCitationAgreesWithTheSourceIndexCommand` が、説明 CLI と `tei source-index` を別プロセスで実行して citation を照合。実 workspace の `semantic-operator` も正規路で読める |
| provenance 照合 | Shell `:explain -verify` と CLI `-explain -verify -packet`（commit `0664453a10`） |
| Notebook の表操作 | `feat/p0-4-dsl-notebook` 側の述語比較は `internal/semantic` の共有述語へ Lowering 済み。reference evaluatorへの依存は無い |
| Lean 4 | 未着手 |

## 2. 何を達成するか

### G-1 正規観測路との end-to-end 一致（条件 1）

`tei dsl -explain -json` の各 citation と `tei source-index -subject-kind/-subject-id`
の応答が、同一 subject について同じ artifact・byte range・role を返すことを
**別プロセス**で確かめる。これが「説明面が第二の意味正本でない」ことの end-to-end 確認である。
同一CLI内のGo fixture試験だけでは、このCLI間契約を証明しない。

差分が出たときは **説明面側ではなく引用側**（= SourceIndex の解釈や参照種別の対応）
を直す。説明面は正規路の利用者であって、正規路の定義者ではない。

### G-2 認知負担の測定手順（条件 2）

#2018 の測定手順書式（結果より先に指標を固定し、未測定を明記する形）に倣う。
指標は結果ではなく**手順**を書く:

- 誤り発見に要した参照回数（パケット内の参照／パケット外の参照を区別）
- パケット外の情報を必要とした回数と、その情報の種類
- 誤りを見逃した件数（注入した誤りのうち発見できなかった数）
- 誤った修正を指示した件数（指示が意味を変えてしまった数）

測定結果は別の追補として記録する。下記の準備試行と、§3/§4に定めた定量測定は別の evidence として扱い、条件未達・未測定を成功に読み替えない。

### G-3 Notebook と DSL Surface の語彙共通化（条件 3）

`internal/notebook` の `filter/derive/summarize` を `reference/tei-dsl-surface` の
行スコープ・述語・集約実装へ lowering する。客観的な理由がある場合は lowering せず、
理由と相同の独立Expectedを設計記録に残す。同じ独立Expectedで両実装が一致する試験を持つ。

> **結論は §G-3 に記録**: 本 branch に `internal/notebook` が無く（Go の確認済み）、
> lowering すべき正本は reference ではなく `internal/semantic` であるため、
> 本 branch へは lowering を持ち込まない。

### 数値型を表示する際の安全境界

説明面で `std.decimal` / `std.money` / `std.integer` / `std.number` を表示する場合は、宣言された識別子とOperator署名をそのまま示すだけとし、値の変換や演算を説明面で行わない。既存の入力契約では十進数は文字列のまま扱い、`std.decimal` / `std.money` への二進浮動小数点の入力を拒否する。説明面はこの境界を迂回しない。科学計算・単位・式の射影は、既存の演算子契約と精度規約が明示された場合だけ対象とする。例として [`TestConvertDBCallInputsRefusesWrongShapes`](../../cmd/tei/cli_db_call_inputs_test.go) の独立期待を参照する。

### G-4 Lean 4 による意味保存・型保存（条件 4）

型 chain 解決の停止性と cycle 検出など、現実的な小さな性質から選ぶ。
証明できた範囲と未実施の范围を明確に区別する。

## 3. 実行順

1. main の合流（`72374b0b5f`、完了）。
2. G-1: CLI 対 CLI の一致試験（内部/notebook の testdata と reference/workspace）。
3. G-2: 測定手順書。
4. G-3: Notebook の語彙 lowering（または客観的理由の記録）。
5. G-4: Lean 4 の着手。
6. commit・push・報告。

## 4. 検証コマンド

```bash
go build ./cmd/tei
go test ./reference/tei-dsl-surface -count=1
go test ./internal/operations -count=1
go test ./cmd/tei -run 'TestDsl|TestExplain' -count=1
go run ./cmd/tei ael check -root . -format text
go test ./tools/repository-plan-check -count=1
```

`go test ./internal/notebook -count=1` は**本 branch では実行できない**（そのディレクトリが
無い。`feat/p0-4-dsl-notebook` 側で実行する。§G-3）。

## 5. 非目標・境界

- Owner判断が必要な採用・製品入口への統合はこの計画の範囲外（#1251/#6105）。
- `tei dsl` の `-json` envelope 化（v1）は別 Issue。
- 他セッションの worktree は読み取り専用。
- 認知負担の**測定結果**は主張しない（手順のみ）。

---

### 事実（2026-12-16 実測）

| 観測 | 結果 |
| --- | --- |
| 本 branch（`feat/dsl-comprehension-20261215`）に `internal/notebook` があるか | **無い**（`go test ./internal/notebook` → directory not found） |
| 本 branch の `reference/tei-dsl-surface` が述語・集約の評価入口を export するか | **しない**（`git grep "func Eval\|Decide\|Evaluate"` の non-test は `(*Workspace).Decide` のみ。rows→decision は `ops.go` の unexported 側） |
| `feat/p0-4-dsl-notebook` は何をしているか | その branch 側の notebook 参照実装（本 branch には存在しない経路）が `sharedComparison` を `internal/semantic` の **exported 述語**（`Float64AtMost`・`TruthIsFalse`・`TextNonEmpty`）へ lowering 済み。コメントに「without the Notebook importing a reference package」と明記 |

### したがって lowering しない（客観的理由）

`reference/tei-dsl-surface` は **read-only reference** であり、正本・評価入口ではない。`internal/notebook` が述語を lowering すべき正本は
`internal/semantic`（型付き数値・真理値・テキストの述語）であり、**notebook branch が既にそこへ lowering している**。
本 branch へ重複して持ってくることは「意味の正本を重複させる」ことに当たるため行わない。

DSL Surface 側（`ops.go` の `Decide`）は同じ正本を使っている:
`semantic.ValidationOperator` のある operator は `op.RefutesOnSomeRows`/`op.ConfirmsOnSomeRows` と
`referenceImplementationExists(implID, rowScoped)` を頼りに決める。**同じ語彙**である。

### 相同の独立 Expected（両実装が一致すること）

notebook branch の `TestReferenceComparisonMatchesNativeOrder`（`dsl_reference_test.go`）:
数値比較 8 ペア × 4 演算子について、lowering 結果が native comparator と一致することを固定する。
本 branch ではこの試験は実行できない（`internal/notebook` が無い）ため、**notebook branch 側の試験を相同 Expected として参照する**。

### 本 branch で行うこと（残件）

- 該当なし。G-3 は上記の理由で lowering を行わない。
- 将来 `internal/notebook` が本 branch に降りてきた場合、`sharedComparison` を本 branch に **複製せず**
  `internal/semantic` の述語を使う形で統合する（notebook branch と同じ形）。

---

### 環境の事実（2026-12-16 実測）

| 観測 | 結果 |
| --- | --- |
| `lean` / `lake` | **インストールされていない**（`Get-Command lean` / `lake` ともに無し） |
| リポジトリに Lean 4 のコード・lakefile | **無い**（`*.lean` を再帰探索して 0 件） |
| リポジトリ自身の位置づけ | `plan/design/QUERY_STRUCTURAL_MODEL_AND_FIXTURE_WORKBENCH_2026-10.md` は外部 Lean 4 成果（provenance-lean v1.2.0）を「**TEI向け実装・テストデータ生成器・全SQL意味の正本ではない**ため、P3以降の比較対象とする」と明記 |

### したがって

Lean 4 による証明は**ツールチェーンが無いため未実施**である。されど目標にある「人間の認知負担が実際に減るかを具体的に確かめる」ことと、
「意味保存・型保存の検証」は別の問いであり、後者はこの環境でも検証できる。

### 代わりに行った検証（型 chain 解決の停止性と cycle 検出）

型の `Underlying` は「別の型へのポインタ」または空である。したがって **n 個の型の宣言全体は
有限に列挙できる**（各頂点が n+1 個の取り得る値を持つので、グラフ数は (n+1)^n）。
この全列挙は、証明支援ツールが無くても「すべての宣言について」検証できる根拠である。

| 試験 | 何を固定するか |
| --- | --- |
| `TestTypeChainResolutionMatchesIndependentExpected` | n=4 の**全 5^4 = 625 グラフ**について、`explainTypes` の chain・cycle が、グラフを独立に歩いた期待値と一致 |
| `TestTheChainResolverTerminatesOnEveryGraph` | chain の長さが訪問し得る型数を超えない（停止性） |
| `TestACycleNamesItsClosingType` | cycle が報告されたとき、chain の終点がループを閉じる型の id である（reviewer が辿れる） |

期待値は**実装とは別に書いた**ポインタウォーク（`independentChain`）であり、実装を読んでいない。

### この検証が主張しないこと（境界）

- **証明ではない**。有限空間の全数検査であり、5 頂点のグラフについては何も言わない。
- Lean 4 による**命題の証明**は未実施。将来 Lean が入った場合の対象は、
  この列挙と同じ命題を一般的な n について述べたものである。

### 認知負担（G-2）との関係

`TestACycleNamesItsClosingType` は「cycle」フラグだけでは reviewer がどの辺で閉じているかを
手で探さなければならない、という認知負担を潰す。これは G-2 の測定手順
（`docs/dsl-explanation-measurement-protocol.md`）の「誤り発見に要した参照回数」を減らす
候補の一つである。**ただし測定は未実施であり、ここでは主張しない。**

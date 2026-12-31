# Command境界の実行前検査と適用不明の記録（2026-11）

- 状態: **参照実装の変更案（A2）**。意味の受理・権限の正本・本番配備は扱わない。
- 関連: [#2996](https://github.com/hat47x/tei-platform/issues/2996)、[#2997](https://github.com/hat47x/tei-platform/issues/2997)、[#2999](https://github.com/hat47x/tei-platform/issues/2999)
- 対象コード: `internal/command/invoke.go`、`internal/command/safety_test.go`、`cmd/tei/cli_view.go`、`internal/studiohost/command.go`

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. なぜ必要か](#1-なぜ必要か)
- [2. 判断したこと](#2-判断したこと)
- [3. 変更後の検査順](#3-変更後の検査順)
- [4. 具体例](#4-具体例)
- [5. 根拠](#5-根拠)
- [6. `committed` と `persisted` の分離（#2998 追記）](#6-committed-と-persisted-の分離2998-追記)
- [7. 効果を宣言しないCommandの `appliedUnobserved`（#3068 追補）](#7-効果を宣言しないcommandの-appliedunobserved3068-追補)
- [8. 宣言効果を報告しないExecutorの記録（#2996 追補）](#8-宣言効果を報告しないexecutorの記録2996-追補)
- [9. 永続化の観測（`persistence`）と `persisted`（#2998 追補）](#9-永続化の観測persistenceと-persisted2998-追補)
- [10. どの認可判断で実行したかを応答に載せる（#2997 追補）](#10-どの認可判断で実行したかを応答に載せる2997-追補)
- [11. この文書が主張しないこと](#11-この文書が主張しないこと)
- [8. 実Provider経路での `committed` の候補（未採用）](#8-実provider経路での-committed-の候補未採用)
- [11. 資源の現在値の観測（追記）](#11-資源の現在値の観測追記)
- [12. Executorの取引参加を契約に含めない（#2996 追補）](#12-executorの取引参加を契約に含めない2996-追補)
- [13. 確定結果と再送の実装仕様（2026-11-11）](#13-確定結果と再送の実装仕様2026-11-11)
- [14. 宣言した更新の保存と、結果の照会（2026-12-26）](#14-宣言した更新の保存と結果の照会2026-12-26)

## 1. なぜ必要か

Command境界は「宣言」と「実行」の間に立つ。これまでは、呼出し側が`Authorizer`や`PeriodState`を設定し忘れると、検査を省いて実行する既定だった。また、Executorが宣言外の効果を返した場合、境界はそれを「拒否」としてLifecycleへ渡していた。

どちらも、外部のHarnessやHostから見ると「検査済み」「適用されていない」と読み違えられる。この文書は、**未設定を成功にしない**、**適用有無が分からない失敗を拒否と混ぜない**という二つの判断を、コードと試験で固定する。

## 2. 判断したこと

| 対象 | 変更前 | 変更後 | 理由 |
| --- | --- | --- | --- |
| `Authorizer == nil` | 認可せず実行 | `COMMAND_AUTHORIZER_UNAVAILABLE`で拒否 | 未設定を「認可不要」と読む経路を残さない |
| 参照実行の認可 | 未指定 | `ReferenceAuthorizer{}`を明示 | 参照実行が**認可判断を省略した**ことを型で示す |
| 認可と期間の順序 | 期間→認可 | 認可→期間 | 認可されない呼出しに期間の開閉を返さない |
| `Periods == nil`で`period`宣言あり | 検査しない | `COMMAND_PERIOD_STATE_UNAVAILABLE`で拒否 | 宣言を検査できないことを「拒否なし」と扱わない |
| 宣言外の効果・結末 | rejectedとして記録 | `EffectUnknown`を立ててunknownとして記録 | Executor実行後に検出するため適用済みの可能性がある |
| 適用操作の不一致 | rejectedとして記録 | 同上 | `UnitOfWork`があってもExecutorの取引参加は契約外 |

`ReferenceAuthorizer`は「許可する」と同時に「本物の主体・権限・規則を評価していない」ことを名前で示す。本番用の認可契約ではない。

## 3. 変更後の検査順

```text
入力検証 (BuildCommandPlan)
  → Executor の存在
  → 認可 (Authorizer は必須)
  → 期間 (period が宣言されたら PeriodState は必須)
  → 取引の開始
  → Executor.Execute
  → 宣言との照合（効果・適用操作・結末）
  → Recorder
  → Commit
```

`Executor.Execute`の中で開く取引と、その中の権限確認は[14節](#14-宣言した更新の保存と結果の照会2026-12-26)で決める。

失敗した場合のLifecycleへの写像は次のとおり。

| 失敗 | Lifecycleの段階 | 再送 |
| --- | --- | --- |
| 入力不正・宣言なし・認可拒否・期間拒否 | observed / rejected | 同じowner/generationでは再送しない |
| `EffectUnknown`付きの失敗（commit失敗・rollback失敗・宣言外の効果） | unknown | 同じowner/generationでは再送しない。別owner・高いgenerationでtakeover。引継ぎは再実行なので、前の試行の結果が分かり、二重にも書かない部品だけに許す（[共通の失敗モデル 2.4](UNIFIED_FAILURE_MODEL_2026-11.md#24-書いていないと言えるのは取引の全体を知る層だけ)） |

## 4. 具体例

`tei view -command -execute`は参照実行であり、永続化しない。それでも`Authorizer`を省略しない。

```go
invoker := command.Invoker{
    Authorizer: command.ReferenceAuthorizer{},
    World:      loaded.World,
    Executor:   command.ReferenceExecutor{World: loaded.World},
    UnitOfWork: &command.MemoryUnitOfWork{},
}
```

これで、将来この初期化をコピーして別のHostを作った場合も、`Authorizer`を消すと`COMMAND_AUTHORIZER_UNAVAILABLE`で止まる。黙って無認可実行にはならない。

## 5. 根拠

- `go test ./internal/command -count=1`: PASS（`safety_test.go`を含む）
- `go test ./internal/command/... ./internal/execution/... ./internal/security/legacyauthorization/... ./internal/security/effectcommit/... ./internal/studiohost/... -count=1`: PASS
- `go test ./cmd/tei -count=1`: PASS
- `go build ./...`、`go vet ./internal/command ./cmd/tei ./internal/studiohost ./internal/security/legacyauthorization ./internal/security/effectcommit/...`: PASS
- 実行環境: Windows 11、go1.27.0。実PostgreSQLを使う試験はDSN未設定のためskip。

## 6. `committed` と `persisted` の分離（#2998 追記）

### 見つかった誤読

`tei view -command -execute` とStudioの参照実行は、どちらも `committed: true` を固定で返していた。参照実行の `UnitOfWork` は `MemoryUnitOfWork` で、Commitの呼出し回数を数えるだけで何も保存しない。しかし応答の欄名と値だけを見ると「保存された」と読める。

### 決めたこと

| 欄 | 意味 | 参照実行の値 |
| --- | --- | --- |
| `committed` | 構成された `UnitOfWork` の `Commit` が成功したこと。取引境界の呼出し結果であり、永続化の証拠ではない | `true` |
| `persisted` | 実行先へデータが保存されたこと | `false` |
| `durability` | 保存境界の種類。`none` は保存しない参照実行 | `"none"` |

`committed` は名称も意味も変えない。既存の読み手（Studio画面、`product_slice_test.go`、外部Harness）が使っているため、欄を削除・改名する案は採らない。`persisted` と `durability` は**欄の追加**であり、`tei.cli.view/v0` の互換な変更の範囲に収まる（[CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) §5）。

CLIのテキスト出力は `committed: true (reference unit of work)` と `persisted: false (durability: none)` を別行で出す。Studioの画面も同じ3欄を別行で表示する。

### この分離が防ぐこと

- 参照実行の成功を、実DBへの保存成功と混同しない。
- 実Providerを接続した後も、`committed`（取引のCommit）と `persisted`（独立した読取りで確認した保存）を別の欄として扱える。将来 `persisted` を「独立読取りで確認済み」の意味に強める場合は、`durability` の値と合わせて別の判断として記録する。

### まだ決めていないこと

- 実Provider接続時に `committed` を「取引のCommit成功」と「独立した読取りで確認できたこと」のどちらへ対応させるか。本追記では参照実行の意味だけを固定し、実Providerの意味は未決のまま。
- `schemaVersion` を `v1` へ上げる必要があるか。欄の追加だけなので `v0` のままと判断したが、外部読み手の互換性確認は別途必要。

## 7. 効果を宣言しないCommandの `appliedUnobserved`（#3068 追補）

### 見つかった誤読

`OperationRecord.AppliedUnobserved` は「Executorが適用操作を列挙しなかった」ことを示す。しかし `Applied` が空になる理由は二つある。

1. Executorが列挙できない（**未観測**）。
2. 能力が効果を宣言していないので、比較する対象が無い（**比較対象なし**）。

どちらも `len(result.Applied) == 0` になるため、単純な実装では2を「未観測」と表示していた。効果を宣言しないCommandでは `difference-check: not observed` が常に出る。

### 決めたこと

`AppliedUnobserved` は **能力が効果を宣言している場合だけ** true にする。

- `plan.Effect != nil && len(result.Applied) == 0` → `appliedUnobserved:true`
- `plan.Effect == nil` → `appliedUnobserved:false`

CLIとStudioは、記録が無い場合の既定値を「効果が宣言されていればtrue、されていなければfalse」にした。効果なしのCommandでは `difference-check: not observed` を出さない。

### この分離が防ぐこと

- 「比較する対象が無い」を「Executorが答えられなかった」と読み違えない。
- 効果なしのCommandに、存在しない差の確認を要求しない。

### まだ決めていないこと

- 効果を宣言したが `Applied` が空のままのExecutorを、構成時に拒否するか（#2996の未決）。
- `AppliedUnobserved` を `Differences` の有無と独立に扱うか、`differenceCheck` のような三状態（`checked`・`not-observed`・`not-applicable`）へ改めるか。

## 8. 宣言効果を報告しないExecutorの記録（#2996 追補）

### 見つかった差

能力が効果を宣言しているのに、Executorが `Effect` を返さない場合がある。`effectcommit` アダプタはCommit receiptだけを返し、効果の種類・対象を返さない。この場合、境界は次のどちらかを知らない。

- Executorが宣言効果を適用したが、報告しなかった。
- Executorが何も適用しなかった。

### 決めたこと（記録のみ）

`OperationRecord.ReportedEffectMissing` を追加し、`plan.Effect != nil && result.Effect == nil` のとき true にした。CLIの `referenceCommandRun` とStudioの `CommandRunValue` にも同じ欄を追加し、CLIテキストとStudio画面に `reported-effect: missing` を表示する。

**拒否はしていない。** 宣言効果の報告漏れを `MISSING_COMMAND_EFFECT`（EffectUnknown）として拒否すると、`effectcommit` アダプタのCommit成功がすべてunknownになり、実Providerの正常経路が壊れる。実Providerの意味（Commit成功と効果報告の一致）は、Providerの契約として別に決める必要がある。

### この記録が防ぐこと

- 「効果が報告されていない」を「宣言効果が適用された」と読み違えない。
- `AppliedUnobserved`（操作の列挙漏れ）と `ReportedEffectMissing`（効果の報告漏れ）を別の欄として扱える。

### `effectcommit` アダプタの報告（追記）

`commandadapter.Executor` に `Effect *semantic.DataEffect` を追加した。呼出し側がCommand計画から宣言効果を渡すと、`StatusCommitted`／`StatusReplayed` の結果にその効果を載せる。`nil` なら従来どおりreceipt-onlyで、`ReportedEffectMissing` が記録される。

- `Replayed` は同じOperationID・RequestHashの記録が既にあることの証明であり、資源の現在値の独立読取りではない。したがって `persisted` の意味を強めるものではない。
- 実PostgreSQLの結合試験は `TEI_EFFECT_POSTGRES_DSN` 未設定のため、この環境ではskip。

### まだ決めていないこと

- 呼出し側が宣言効果を渡さない構成を許すか、必須にするか。
- 宣言効果の報告漏れを、どのExecutorで拒否するか。参照Executorは宣言効果をそのまま返すため対象外。
- `effectcommit` のCommit成功を、独立した読取りで宣言効果と照合するか（#2998の `persisted` の意味）。

## 9. 永続化の観測（`persistence`）と `persisted`（#2998 追補）

### 三つの問いを分ける

`committed` と `persisted` の二欄だけでは、次の三つが混ざる。

1. その実行に永続storeがあるか（参照実行は無い）。
2. durableなCommitが起きたか（`UnitOfWork.Commit` の結果）。
3. Commit後に、宣言効果を独立した読取りで見たか。

`command.Result.Persistence` と `PersistenceState` を追加し、次の三状態にした。

| 値 | 意味 |
| --- | --- |
| `not-applicable` | 宣言効果が無い、または `Invoker.DurableStore=false`（参照実行）。観測対象が無い |
| `not-observed` | durable storeはあるが、独立した読取りを構成していない（`PersistenceObserver` がnil）、または読取りが失敗した |
| `receipt-observed` | 独立読取りが、Commit済みOperationのreceiptを確認した。receiptはOperationIDとRequestHashの記録であり、資源の現在値ではない |
| `resource-observed` | 独立読取りが、資源の現在値とCommitしたpayloadの一致を確認した。これだけが `persisted:true` |

`PersistenceObserver` は `Request` と**宣言効果**だけを受け、Executorの `Result` を受けない。Executorの報告をそのまま観測として返せないようにするためである。読取り失敗はCommandの失敗ではなく `not-observed` にする（Commitは既に起きている）。

CLIとStudioは `persisted`（`resource-observed` のときだけtrue）と `persistence` を返す。参照実行は `persisted:false`・`persistence:"not-applicable"`、実Providerでobserver未構成なら `persistence:"not-observed"` になる。

### `Invoker.DurableStore` の位置付け

`Invoker.DurableStore` はcompositionの主張であり、Invokerは検証しない。`UnitOfWork` が `MemoryUnitOfWork` かどうかを型で判定しないのは、参照用の取引と実取引を型で偽装できるためである。参照実行はfalseにして `not-applicable` を明示する。

### `effectcommit` アダプタの観測（追記）

`commandadapter.Executor` に `Lookup bool` を追加した。trueのとき `Observe` は同じ `Request`・`Grant`・`OperationID`・payloadで `Runner.Lookup` を呼び、`StatusReplayed` なら観測成功とする。

- これは**receiptの観測**であり、資源の現在値の観測ではない。Lookupは同じDB境界で記録を照会するだけで、`objects` の現在値を読まない。
- `Lookup` の結果が `not-recorded`・`denied`・`conflict` なら `not-observed`。エラーも `not-observed`。
- 実PostgreSQLの結合試験 `TestPostgresCommandObservesACommittedReceiptByLookup` を追加した。Commit→Lookupで `observed` になり、receipt行を削除すると同じ設定の `Observe` が失敗する（資源の現在値は変わらない）ことを確かめる。`TEI_EFFECT_POSTGRES_DSN` 未設定の環境ではskipする。

### まだ決めていないこと

- 資源の現在値を読む独立観測を実Providerに足すか（現在の `Lookup` はreceiptのみ）。
- `PersistenceObserver` を実Providerの経路へ配線するか（本追記はアダプタ単体の実装）。
- `not-observed` を警告や停止条件にするか。現状は応答の欄としてのみ返す。
- `Replayed` の経路で観測を行うか。Replayは現在値の読取りではなく記録の再確認なので、別の観測が必要。
- `DurableStore` をcompositionから自動で決める方法。現状は呼出し側の明示的な宣言。

## 10. どの認可判断で実行したかを応答に載せる（#2997 追補）

### 見つかった差

#3042 で `Authorizer` 未設定を拒否し、参照実行は `ReferenceAuthorizer` を明示するようにした。しかし応答からは、その実行が**どの認可判断**で通ったのか読めなかった。`ReferenceAuthorizer`（全許可）と `AllowListAuthorizer`（能力名だけ許可）と本物の規則は、どれも「認可された」と同じ形で現れる。

### 決めたこと

`command.Result.AuthorizationMode` を追加し、Invokerが実行後に設定する。値は次の三つ。

| 値 | 意味 |
| --- | --- |
| `reference-allow-all` | `ReferenceAuthorizer`。主体・規則・資源を評価していない |
| `reference-allow-list` | `AllowListAuthorizer`。名前の一致だけを見た参照判断 |
| `external` | それ以外の `Authorizer`。どの規則・付与を参照したかは境界からは分からない |

CLIの `referenceCommandRun` とStudioの `CommandRunValue` に `authorizationMode` を追加し、テキストと画面にも表示する。欄の追加であり、`tei.cli.view/v0` の互換な変更の範囲に収まる。

### この表示が防ぐこと

- 参照実行の全許可を、本物の権限判断と読み違えない。
- `AllowListAuthorizer` を、主体・資源・規則を含む認可と読み違えない。

### まだ決めていないこと

- `external` の内訳（どの規則・付与を参照したか）を応答に載せるか。載せる場合は認可の正本・開示境界の設計が要る。
- `authorizationMode` を必須欄にするか、省略可能のままにするか。
- StudioでAllowListを指定しない実行が全許可になることを、画面で警告として出すか。

## 11. この文書が主張しないこと

- 本物の認可・主体・権限・メニュー制御が実装されたこと。
- `ReferenceAuthorizer`が本番で使えること。
- 宣言外の効果が実際にDBへ適用されたか、巻き戻されたかを区別できること。
- 実Provider・実DBで同じ結果を観測したこと。
- #2996・#2997・#2998が完了したこと。Issueの完了条件のうち、実DB確認と外部読み手の互換性確認は別途残る。

## 8. 実Provider経路での `committed` の候補（未採用）

参照実行の意味は §6 で固定した。実Providerを接続したときの `committed` をどう扱うかは、まだ決めていない。候補を整理する。

| 案 | `committed` の意味 | `persisted` の意味 | 利点 | 欠点 |
| --- | --- | --- | --- | --- |
| P1: 取引のCommit成功 | ProviderのCommitが成功した | 独立した読取りで確認できた | 現在の欄名と一致 | 「Commitした」と「読めた」を混同しやすい。P1だけでは保存の証拠にならない |
| P2: 独立読取りでの確認 | 独立した読取りで対象状態を確認できた | `committed` と同じ | 観測に基づく | 既存の読み手の意味が変わる。`v1` が必要 |
| P3: 取引境界の結末 | ProviderのCommitが成功した | 独立した読取りで確認できた。未実施は`null` | `null`で「まだ確認していない」を表せる | JSONの`bool`から`*bool`への型変更は互換でない |

この文書はどれも採用しない。実Providerの試験（`TEI_EFFECT_POSTGRES_DSN`）でCommit成功と独立読取りを同じ実行で観測できるようになった時点で、候補ごとの結果を記録してから決める。

`committed` をP2へ変える場合は `tei.cli.view` の版を上げる。P1のまま `persisted` を独立読取りの意味に強めるなら、`persisted` が「確認済み」であることを示す別欄（例: `persistenceObserved`）が要る。

## 11. 資源の現在値の観測（追記）

`DetailPersistenceObserver` を追加し、観測がreceiptと資源のどちらを確かめたかを名指しできるようにした。

- `effectcommit.Runner.ReadResource` は、Providerが `ResourceReader` を実装している場合だけ現在値を読む。未実装なら `ErrResourceObservationUnavailable` を返す（「保存されていない」ではない）。
- `commandadapter.Executor` に `ResourceRead bool` を追加。trueならCommit後に別pool接続で `objects` の現在値を読み、Commitしたpayloadと一致した場合だけ `resource-observed`。
- 実PostgreSQLの結合試験 `TestPostgresCommandObservesTheStoredResource` を追加。Commit後に `objects` を書き換えると、同じ設定の観測が失敗することを確かめる。
- receipt Lookupだけでは `receipt-observed` であり、`persisted:true` にはならない。

## 12. Executorの取引参加を契約に含めない（#2996 追補）

### 見つかった差

`Executor` の契約には「`UnitOfWork` へ参加する」と書かれておらず、`Invoker` は `UnitOfWork` がある場合に `Begin`・`Commit`・`Rollback` を自ら呼ぶ。そのため、Executorが成功した後に宣言外の効果・結末・適用操作を返した場合、`Rollback` が呼ばれても Executor の書込みが同じ取引に参加していた保証は無い。

### 決めたこと

- 宣言外の効果・結末・適用操作を検出した場合、`Invoker` は `EffectUnknown` の付いた `ExecutionError` を返す。`UnitOfWork` の有無で分けない。巻き戻し済みと断定できる根拠が無いため。
- Executorが成功を返さずに失敗した場合、`Invoker`が保存先の拒否として答えるのは、「何も残っていない」と証明できる部品だけにする。どの部品なら証明できるか、いまの実装に残る穴は何かは、[共通の失敗モデル 2.4](UNIFIED_FAILURE_MODEL_2026-11.md#24-書いていないと言えるのは取引の全体を知る層だけ)が正本。
- `LifecycleInvoker` はこのエラーを `unknown` として記録し、`rejected` としては記録しない（#3042）。`unknown` の Command は同じowner/generationの再送を拒否する。
- `Executor` の型コメントに、取引への参加は契約に含まないこと、適用の有無を確定させるには Executor 側の参加か実行後の独立観測が要ることを書いた（`internal/command/invoke.go`）。
- 試験 `internal/command/safety_test.go` が、`UnitOfWork` あり・なし・`LifecycleInvoker` 経由の3通りで `EffectUnknown` と `unknown` 記録を固定している。

### まだ決めていないこと

- 宣言した効果を Executor が返さない場合（`Effect` が nil）の扱い。現在は拒否せず `ReportedEffectMissing` として記録する。拒否すると `effectcommit` アダプタのCommit成功がすべてunknownになり、実Providerの正常経路が壊れるため。
- Executor に取引参加を契約として要求し、参加しない Executor を構成時に拒否するか（Issueの選択肢c）。
- 実Providerで、宣言外の効果が実際に適用されたかを独立観測で確かめる経路。`ResourceRead` は宣言効果の現在値を見るもので、宣言外の書込みの検出ではない。

## 13. 確定結果と再送の実装仕様（2026-11-11）

[#1174/#2564の実装仕様](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md) §2〜3に、既存submit分類をCommandから保持する戻り値、OperationIDと要求の保存、Lookupを先に行う回復経路、ABAの版CAS対照を具体化した。これは次の実装の設計候補であり、この文書に記録した実装済みの安全条件を変更したものではない。実行済み試験と新規受入Caseを分けて扱う。

## 14. 宣言した更新の保存と、結果の照会（2026-12-26）

この節は、宣言した更新を生成画面から保存し、答えを受け取れなかったときに結果を確かめるまでの、業務・機能・データの対応を決める。確定状態の三値と、答えや照会結果の読み方は[業務副作用の設計の4章と5章](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md#5-不明な結果の解消)、同じ操作を別の操作として再送しない規則は[#2564の仕様](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md#3-2564同じ操作を別の操作として再送しない)が正本で、ここではこの経路に当てはめた形だけを示す。

- 状態: **設計候補**。取引内の権限確認（[#9390](https://github.com/hat47x/tei-platform/pull/9390)）と、保存先の拒否の分類（[#9391](https://github.com/hat47x/tei-platform/pull/9391)）の実装は、2026-12-27に`main`に入った。結果の照会は[#9525](https://github.com/hat47x/tei-platform/pull/9525)で、この節の照会・業務の流れ・記録のデータと同じ変更として2026-12-29に`main`に入った（先に出した#9433は統合せず、#9525に引き継いだ）。設計としての採否と正式製品受入は別である。
- 経路・ヘッダ・列・SQL、記録の行の状態、画面の表示は、[第一Web TargetのREADME](../../tools/reference-first-web-target/README.md#保存応答を受け取れなかったとき9415)が正本。

### 業務：答えが届かなかった人が、次に何をするか

次の図は、保存した本人の仕事の流れである。「結果不明」から保存へ戻る矢印がないことが要点になる。

```mermaid
flowchart TD
  A[値を直して保存する] --> B{答えが届いたか}
  B -->|確定| Z[次の仕事へ進む]
  B -->|要求の誤りだけで決まる拒否| K[直して、別の操作として送る]
  B -->|それ以外の拒否・競合・失敗| C[理由を読む]
  B -->|届かない・不明| D[結果不明として止める]
  C --> E[保存の結果を照会する]
  D --> E
  E -->|確定の記録がある| Z
  E -->|確かめられない| F[不明のまま残し、後で照会する]
  E -->|記録がない| J{拒否などの答えがあり、版もあるか}
  J -->|いいえ| F
  J -->|はい| G[試行を閉じ、今の値を読み直す]
  F --> E
  G --> H[別の操作として、あらためて決める]
```

要求の誤りだけで決まる拒否は、必須の値がないなど、要求と宣言だけで決まるものを指す。先に同じ保存が届いていても同じ理由で断られているので、照会は要らない。

| 主体 | できること | できないこと |
| --- | --- | --- |
| 保存した本人 | 自分の試行を照会する。別の端末でも、自分の未確認の保存を一覧から探す | 結果不明のまま、同じ保存を送り直す |
| 同じ対象を編集できる別の人 | 自分の保存と照会 | 他人の試行の有無を知る。試行IDを知っていても、記録なしと同じ答えになる |
| 権限を取り消された本人 | なし | 取消しの前に確定した保存でも、照会で確かめる |
| ログインを無効にされた本人 | 有効に戻された後に、もう一度ログインして照会する | 無効にされる前のログインで、保存や照会を続ける（[ログインの失効](WEB_APPLICATION_COMPOSITION_DESIGN.md#54-ログインした後の失効をいつ確かめるか)） |
| 配備の運用者 | 記録の保持日数を決め、期限の過ぎた照会用の列を空にする。画面を作り直す前に、確認の済んでいない記録を数える | 記録がないことを根拠に、未実施と判断する |

### 業務：定義を変えて、画面を作り直すとき

試行と記録は、保存したときの定義の版（Workspace版）に結び付いている。版は原本の全体から作るので、**保存と関係のない定義を変えただけでも、前の版の保存は照会できなくなる**。記録も業務の行も消えないが、確かめる手段がなくなる。そこで、確かめるのは切り替える前に行う。

```mermaid
flowchart TD
  A[運用者: 新しい保存の受付を止める。照会は残す] --> B[本人: 前の版の画面で、未確認の保存を照会する]
  B --> C{運用者: 確認の済んでいない記録が残るか}
  C -->|残らない| D[運用者: Hostと画面を切り替える]
  C -->|残り、待てる| B
  C -->|残り、待てない| E[運用者: 照会できなくなることを本人に伝える]
  E --> D
  D --> F[本人: 残った保存は、新しい画面で今の値を見て、あらためて決める]
```

| 前の版に残ったもの | 切り替えた後 |
| --- | --- |
| 前の画面から遅れて届いた保存 | Hostが版の違いで断る。書き込まない |
| 確定したが、確認していない保存 | 確定とは答えず、新しい画面の一覧にも出ない。記録の行は残る |
| 答えが届かず、確定もしていない保存 | 記録がないので、運用者の数には出ない。切り替えた後に確定することもない |

- 受付を止めずに数えると、数えた後に確定する保存を見落とす。
- 確認の通知だけが届かなかった保存も、残った数に入る。0件なら、確定したのに確認していない保存はない。
- 残りを数えるSQLは、READMEの[配備](../../tools/reference-first-web-target/README.md#配備)にある。受付だけを止める機能は、生成画面にもHostにもない。中継などで止める手順は、まだ通しで試していない。

### 機能：何をいつ確かめ、どう答えるか

保存では権限を2回確かめる。1回目は取引の前で、断る要求を早く返すためにある。2回目は保存と同じ取引の中で、1回目の後に取り消された権限で書き込まないためにある。

2回目は、組み込むHostが確認の処理を渡したときだけ動く。その処理は、読む権限の行をロックし、自分ではCommitしない。ロックしないと、確認とCommitの間の取消しを見逃す。共通の実装は、ロックしたかどうかを検査しない。処理を渡さない構成では、1回目の後の取消しは次の保存から効く。

**ロックの選び方。** 下記の協調条件と後段の取消しの表し方を満たす場合、どれを選んでも、取消しは先に始まった保存の確定まで待ち、見逃さない。違うのは、取消しが効くまでの時間と、保存どうしが待つかどうかである。迷ったら`FOR UPDATE`にする。

| 選ぶ場面 | 保存の側（確認の処理） | 取消しの側 | 取消しが効くまで（4並行／8並行） | 同じ権限の保存どうし |
| --- | --- | --- | --- | --- |
| 取消しの書き方を決められない（ほかの製品が行を直接書くなど）。または、同じ保存がその行にも書く | `FOR UPDATE` | 行を更新・削除する | 0.7〜0.8秒／1.5〜1.8秒 | 一つずつ進む |
| 取消しの入口をすべて自分で持ち、多くの人が同じ行（役割ごとの行など）で保存する | 権限ごとの鍵を`pg_advisory_xact_lock_shared`で取り、次の文で`FOR SHARE`で読む | 同じ鍵を`pg_advisory_xact_lock`で取り、次の文で行を書く | 0.2秒／0.3秒 | 並んで進む |
| 1人に1行など、同じ行を読む保存が重ならない | `FOR SHARE` | 行を更新・削除する | 重なると2.1〜18.0秒／9.8〜53.3秒 | 並んで進む |

- 時間は、通常のHostのHTTPで、確認の後に200ミリ秒かかる保存を続け、別の接続から取り消した実測である（PostgreSQL 17、各3回）。取り消した後に始めた保存は、どの方式でもすべて403になり、別の権限の保存は待たなかった。長さや頻度が違えば時間も変わるので、応答の約束には使わない。
- `FOR SHARE`だけでは、後から来た保存が、待っている取消しを追い越す。保存が重なり続ける間は、取消しの番が来ない。
- 権限ごとの鍵は、保存と取消しの**両方**が取るときだけ効く。鍵を取らずに行を書く取消しは、`FOR SHARE`だけの場合と同じく待たされる（実測は4並行で3.2〜21.9秒、8並行では2分待っても効かず、測定を止めた）。鍵を複数取るときは、両方で同じ順に取る。
- 鍵の代わりに、取消しの側だけが先に権限の表をロックしてもよい（`LOCK TABLE … IN EXCLUSIVE MODE`、保存は`FOR SHARE`のまま）。同じ速さで効き、保存の側に約束が要らない。その間は、その表を読むほかの権限の保存も待つので、保存が短いときに限る。別の権限の行を読む2秒の保存が1つあるだけで、取消しは約2.0秒、その後に始めた無関係な権限の保存も約1.8秒待った。権限ごとの鍵なら、どちらも数ミリ秒だった（[実測](https://github.com/hat47x/tei-platform/pull/9492#issuecomment-8141151509)）。
- 取消しの待ちに上限を付けるなら、`statement_timeout`を使う。`lock_timeout`は、保存を一つ待つたびに数え直すので、全体の上限にならない（6秒と指定して53.3秒待った）。時間切れの意味は、**だれが止めたか**で違う。DBが断った取消し（SQLSTATE `57014`・`55P03`）は、効いていない。取消しを出す側が待つのをやめた場合（HTTPの時間切れ、プロセスの停止、接続の切断）は**不明**である。DBの側では待ち続けていて、保存が確定した後に効くことがある（PostgreSQL 17で確認。やめた直後に読み直すと、まだ権限が残って見えた）。ドライバーが止める要求をDBへ送ることもあるが、プロセスや回線が落ちれば届かないので、止まった根拠にはならない。`statement_timeout`はDBの側で数えるので、出した側がいなくなっても効く（[実測](https://github.com/hat47x/tei-platform/pull/9492#issuecomment-8141151509)）。どちらも取消し済みと表示せず、権限の行を読み直して運用者へ示す。不明のときは「残っている」とも言い切らない。自動ではやり直さない。
- `FOR SHARE`で読んだ行に、同じ保存が後で書くと、二つの保存が互いを待ち、デッドロックになる。`FOR KEY SHARE`は、値だけを書き換える取消しを止めないので使わない。
- DBの既定が`REPEATABLE READ`なら、どの方式でも、取消しを待った保存の答えは403でなく503（権限を確かめられない）になる。権限の行にも書く二つの保存が重なると、`FOR UPDATE`でも片方が503になる。どちらも何も書かない。

2回目の確認で止まるかどうかは、**取消しをどう表すか**で決まる。行のロックが順番を決めるのは、判定に使った行を書き換える取消しだけだからである。

| 取消しの表し方 | 保存の途中で取り消したとき | 権限の表を作る人が決めること |
| --- | --- | --- |
| 判定に使った行を、更新するか消す | 取消しと保存は、必ずどちらかが先になる。取消しが先なら書き込まない。保存が先なら、取消しはその確定を待つ | この形にする。権限を残す変更は、消して入れ直さず、行を更新する。入れ直すと、同時の保存に「権限がない」と答えることがある |
| 行を足す（「禁止」の行、新しい行を優先する履歴、除外の所属など） | **止まるとは限らない。** 2回目の確認が読み始めた後に足された行は、ロックできず、見落とす。元の行を一緒に更新しても、1つの問い合わせで両方を見る確認は、足された行を見落とす | 取消しは、判定に使う行そのものの値で表す |
| 役割・所属など、別の行を変える | その行も判定で読み、ロックしていれば止まる | 判定に使う行を、すべてロックする。外側のロックの指定は、`EXISTS`などの副問い合わせや`WITH`の中の行をロックしない。結合にするか、中にも付ける |
| 期限が切れる | 確かめた後に切れても書き込む。ロックを取る問い合わせの中で期限を比べると、待つ間に切れた権限も通る | 期限は、ロックを取った後の別の問い合わせで、`clock_timestamp()`と比べる。確定の前に必ず止めたいときは、行の更新で取り消す |

この表は、PostgreSQL 17・18の既定の分離レベルで、保存と取消しを同時に動かして確かめた（[取消しの形](https://github.com/hat47x/tei-platform/actions/runs/51960299376)、[結合・入れ直し・期限](https://github.com/hat47x/tei-platform/actions/runs/51960853757)）。

- 権限の行を読めない、待ちが時間切れになる、などで確かめられないときは、書き込まない。ただし「権限がない」とは答えず、「今は確かめられない」と答える。権限がないと答えると、利用者は要らない権限の申請をする。待ちの上限は共通の実装にはないので、確認の処理かDBの設定で決める。取引を始められなかったときの答えは「実行の失敗」になる。
- 既定の分離レベルを上げたDBでは、同時の取消しも「確かめられない」になることがある。どちらの答えでも書き込まない。
- `FOR UPDATE`では、同じ権限の行を使う保存が1件ずつ順番に進む。多くの人の保存を1つの行で判定すると、そこで待ちが起きる。
- 効くのは、宣言した更新と、宣言した新規作成（[#9399](https://github.com/hat47x/tei-platform/pull/9399)）である。新規作成では、行がまだないので、確認に渡る対象はデータの種類だけになる。役割ごとの権限の行で判定すると、同じ役割の人の新規作成がすべて同じ行を使うので、上の表の「多くの人が同じ行で保存する」に当たる。確認を呼ばない組み立て済みの宣言更新が混じる構成では、Hostは起動しない。**注文の提出（`submitStore`）は対象外で、混じっていても起動し、この確認を呼ばない。** これは取引内の権限確認の対象であり、この節の結果照会経路の適用範囲を新規作成に広げるものではない。

```mermaid
sequenceDiagram
  participant S as 生成画面
  participant H as Host
  participant D as 保存先のDB
  S->>H: 保存（試行ID・入力・読んだ版）
  H->>H: 認証・CSRF・操作権限・業務範囲・対象の権限
  H->>D: BEGIN
  H->>D: 権限の行をロックして、もう一度確かめる（Hostが渡した場合）
  H->>D: キー・版・状態・範囲を比べて更新
  H->>D: 試行の記録を追加
  H->>D: COMMIT
  H--xS: 答えが失われる
  S->>H: 照会（同じ試行ID）
  H->>H: 認証・CSRF・操作権限・業務範囲・対象の権限（今の時点）
  H->>D: 記録を読む（更新はしない）
  H-->>S: 確定、または記録なし
```

| 機能 | 前提 | 処理 | 成功 | 成功以外 |
| --- | --- | --- | --- | --- |
| 保存 | 操作権限、業務範囲、対象の権限、読んだ版 | 上の図の取引1つ。どれか1つでも失敗すれば、行も記録も残らない | 確定 | 権限がない・競合・業務上の拒否は、何も書いていないと証明できる場合だけ拒否と答える。拒否はこの送信の答えで、先に届いた同じ保存の確定は否定しない。Commitの結果が分からなければ不明 |
| 結果の照会 | 本人の試行。今も対象の権限があること | 記録の持ち主・要求・更新対象を照合する。行の今の値や版は根拠にしない | 確定 | 記録なし・権限なし・読取り失敗は、どれも「結果不明」のまま。未実施とは答えない |
| 未確認の一覧 | 本人であること | 本人・操作・保存先で候補を絞り、**1件ごとに照会と同じ検査を通す** | 試行IDだけを返す | 1件でも検査を終えられなければ、一部だけの一覧を返さずに失敗する。空の一覧は未実施を意味しない |
| 確認の通知 | 照会と同じ | 一覧から外す。確定の記録と業務の行は変えない | 一覧から消える | 届かなければ一覧に残る。何度送っても同じ |

実DBへの保存で「何も書いていないと証明できる」のは、標準のPostgreSQL実行部品が自分の取引だけを使い、Commitに達していない場合に限る。Commitに達した後でも、DBが取り消したと番号で答えた場合は、同じように証明できる。行も試行の記録も一緒に消えるためである。この扱いは[#9512](https://github.com/hat47x/tei-platform/pull/9512)で入り、それまでは結果不明と答える。Commitの返事が届かないときは、どちらでも結果不明にし、保存を自動でやり直さない。別の実行部品で包んだ場合や、保存処理を差し替えた場合は、同じコードが返っても拒否とは答えず、実行の失敗とする。

「何も書いていない」と証明できる範囲と、証明できないときの答えは、[共通の失敗モデル 2.4](UNIFIED_FAILURE_MODEL_2026-11.md#24-書いていないと言えるのは取引の全体を知る層だけ)に従う。

照会は、取引内の権限確認（2回目）を呼ばない。取引内だけで確かめる権限があるHostが守ることは、READMEの照会の認可の項に書いた。

### データ：どの記録が、何を証明するか

```mermaid
erDiagram
  PERMISSION ||--o{ BUSINESS_ROW : "更新を許す"
  RECEIPT }o--o| BUSINESS_ROW : "更新した対象を示す"
  PERMISSION {
    text subject "業務の主体"
    text resource "対象"
  }
  BUSINESS_ROW {
    text key "業務キー"
    text version "宣言した版"
  }
  RECEIPT {
    text operation_id PK "試行ID"
    text owner "本人・要求・保存先の要約値"
    jsonb applied "更新した対象"
    bytea resume_request "照会用。消してよい"
    text pending_owner "一覧用。消してよい"
  }
```

- 3つは**同じDB**に置く。別のDBに置くと、取引内の権限確認も、更新と記録の同時確定も成り立たない。
- 記録が証明するのは「この本人のこの試行が、この保存先で確定した」ことだけである。行の今の値、後続の業務の完了、画面が答えを受け取ったことは証明しない。
- 記録には、書いた値も読んだ値も残さない。照会の検査はキーと操作しか使わないためである。要求が同じかどうかは要約値で比べる。そのため、値や版によって変わる権限は、この経路の判定に使わない。照会はそのときの値も版も持たないので、同じ判定を再現できない。必要になったら、先に、記録に何を残すかを決め直す。
- ブラウザに残る試行と目印は、試行を探して照会を送るための手がかりで、確定も未実施も証明しない。中身と置き場は、READMEの[保存応答を受け取れなかったとき](../../tools/reference-first-web-target/README.md#保存応答を受け取れなかったとき9415)が正本。
- 記録の行を消すと、確定した保存も確かめられなくなる。さらに、版を持たない保存では、遅れて届いた同じ保存をもう一度書き込み得る（場合分けは[README](../../tools/reference-first-web-target/README.md#配備)）。期限で空にするのは、照会用と一覧用の2列だけにする。

### 共通の定義で決めることと、配備・運用に任せること

| 共通の定義・実装で決める | 配備・運用で決める |
| --- | --- |
| 検査の順序、取引に入れるもの、答えの意味、自動で再送しないこと | 保存先のDBと期待するクラスタ識別子、記録の保持日数 |
| 取引内の確認を呼ぶ時点と、断られたら何も書かないこと | 権限の表、判定、行のロック |
| 記録の持ち主に何を結び付けるか | 端末を共用するかどうか、利用者が替わるときのブラウザ記録の消去 |
| 版が違えば、保存を断り、確定とも答えないこと | 画面を作り直す時期と、その前に照会を終えること |

### この設計を覆す反例

| 誤った実装 | 起きること | 落とす試験 |
| --- | --- | --- |
| 権限を取引の前だけで確かめる | 取り消された権限で書き込む | `TestTheSaveConfirmsTheAuthorityInItsOwnTransaction`、`TestTheNormalHostStartConfirmsThePermissionInsideTheSave` |
| 試行を結び付けるときに、取引内の権限確認を落とす | 試行IDを付けた保存だけ、取消しが効かない | `TestAnAttemptKeepsThePermissionCheckInsideTheSave` |
| 行を足して取り消す | 取り消した後に確定する保存がある | 共通の試験はない（権限の表は配備ごとに違う）。上の表の確認だけがある |
| 権限を確かめられないときに、「権限がない」と答える | 一時的な障害を、権限の問題と読む | `TestTheNormalHostStartConfirmsThePermissionInsideTheSave`の、確認中の切断・時間切れ |
| 証明できない実行部品の拒否を、そのまま拒否と答える | 書込み済みの保存を、未実施と読む | `TestInvokeNeverTakesARefusalFromAnExecutorItCannotProve` |
| 一覧の候補を、検査せずに返す | 権限を失った対象の試行IDが見える | `TestAResumedLookupIsAuthorizedPerTargetFromTheKeyAlone` |
| 作り直した画面で、前の版の試行を「記録なし」として閉じさせる | 確定した保存を、確かめないまま手放す | `TestGeneratedWriterPair` |
| 利用者が送った書込先の名前（`X-Tei-Writer`）を、生成物がそのまま渡す | 書込先を選んでいない生成物からの保存が、Hostの照合を通る | `TestTheGeneratedLookupRouteRefusesWhatItCannotTieToOneAttempt` |
| 書く前に断るコードを、画面の一覧だけに足す | 同じ答えを、画面は拒否、結果表示の共通の判定は結果不明と読む | `TestEveryPreWriteCodeOfTheScreenHasARowInTheSharedTable` |

### 仮決めと、まだ決めていないこと

- **仮決め**: 照会用に要求の本文を残さず、要約値だけを残す。#2564の最初のPoCは、要求を復元して回復するために本文を保存する。生成画面の経路は復元して実行し直さないので、本文が要らない。自動の回復を加えるなら、この仮決めを見直す。
- **仮決め**: 照会の権限は、開始時の1回だけ確かめる。直後に取り消された場合、その1回は確定を返すことがある。返すのは確定した事実だけで、更新は起きない。
- **仮決め**: 版をまたぐ照会は作らない。記録の要約値は版を含み、照会の権限も今の定義で判定するので、前の版の要求を今の定義で読むと、別の意味になり得る。受付を止められない配備が要るなら、見直す。
- **未実装**: 生成画面は、断られた理由を示さない。答えのコードも出さず、どの拒否でも同じ文を出すので、最初の図の「理由を読む」は、画面だけではできない。理由ごとの次の行動の案は[#9480](https://github.com/hat47x/tei-platform/pull/9480)の共通の失敗モデルにある。照会できる画面では、その案内で照会の案内を置き換えない。先に照会し、理由ごとの行動は、記録がないと分かった後に行うこととして添える。要求の誤りだけで決まる拒否は、照会せずに案内してよい。
- **未実装**: 記録は、保存した本人にしか照会できない。本人が戻らない場合に、運用者が代わりに結果を確かめる機能はない。
- **未実装**: 照会と未確認の一覧は、HTTPと生成画面だけにある。CLIとStudioからは使えない（[RQ-013](../../requirements/TEI_PRODUCT_REQUIREMENTS.md)の経路間の対応として残る）。照会期間を決めて、過ぎた保存を運用者の確認待ちへ移す仕組みもない。照会で分からない保存は、不明のまま残る。
- **対象外**: 明細を照合する操作の画面からの照会、別の版で生成した画面をまたぐ照会、複数のDBにまたがる保存。

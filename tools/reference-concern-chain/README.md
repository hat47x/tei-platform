# reference-concern-chain

横断関心（認証・認可・検査・監査・通知・計測・取引）を既存のCommand境界へ**透過的に**適用する参照ツール。

```bash
go run ./tools/reference-concern-chain              # 成功
go run ./tools/reference-concern-chain -refuse      # 必須Guardが効果の前に拒否
go run ./tools/reference-concern-chain -fail-observer # Commit後の必須Observerが失敗
go run ./tools/reference-concern-chain -read              # 取引を持たない読取境界（認証・監査・計測）
go run ./tools/reference-concern-chain -read -credential wrong   # 既存認証adapterの拒否（理由つき）
go run ./tools/reference-concern-chain -read -subject subject-order-viewer -action execute -resource order_entry.submit_order  # 既存認可adapterの拒否
```

## 何を確かめるか

既存の`command.Invoker`（認可必須・期間検査・取引・記録・永続観測）を**変更しない**まま、`internal/concern/commandwrap`の`Compose`で計画を差し込み（手組みの合成ではなく、認可宣言・二重取引・必須記録のSink欠落を実行前に拒否する検査済み経路）、次を一回の実行で確かめる。

| 段 | 期待 |
| --- | --- |
| 認可 | 合成した`command.ReferenceAuthorizer`が`reference-allow-all`を返し、その結果が`authorizationMode`に残る |
| 取引 | 取引は既存Invokerの認可・期間検査の**後**に開き、Commitは1回だけ |
| 記録 | 全貢献ぶんの記録を返し、未実行は`not-reached`として残る |
| 失敗 | Guard拒否は`COMMAND_EXECUTION_FAILED`の原因に`CONCERN_GUARD_REFUSED`として残る（既存境界の包み方を変えない）。境界には、効果の前の拒否だと分からないので、外側は効果不明・`lookup_first`になる |
| 観測失敗 | Commit後のObserver失敗はCommitを取り消さず、`CONCERN_OBSERVER_FAILED`として`lookup_first`で返る。外側も`lookup_first`になる。確定は分かっているので、効果不明の印は付かない |
| 読取境界（`-read`） | 取引を宣言しない。認証Guardが読取の前に走り、監査・計測Observerが後に走る。既存境界が包まないため、拒否コードは`CONCERN_GUARD_REFUSED`のまま（`COMMAND_EXECUTION_FAILED`の外皮が付かない） |
| 既存認証adapterの再利用（`-read`） | 認証Guardは既存の`internal/security/legacyauth` Adapterへ判断を委譲する。正しい合成Credentialは`authenticated`、誤りは`CONCERN_AUTHENTICATION_DENIED`（adapterの理由`credential_mismatch`付き）、ロック済みaccountは`account_locked`を保持する。fixtureは`reference/legacy-auth`の合成値で本番Credentialではない |
| 既存認可adapterの再利用（`-read`） | 認可Guardは既存の`internal/security/legacyauthorization` Adapter（fixture rule）へ判断を委譲する。`-subject`/`-action`/`-resource`で提示し、viewerのbrowseは`allowed`、viewerのexecuteは`CONCERN_AUTHORIZATION_DENIED`（理由`not_authorized`）。主体の真正性は認証層の責務であり、このツールはsubjectをフラグで提示する参照実装である |

## 何を確かめないか

- 実PostgreSQL・実通知配送（SMTP・webhook）・外部計測（OTel等）は**未接続**。`World`と`ReferenceExecutor`は合成で、記録は「貢献が報告したこと」であって、DBが変わった証明ではない
- 記録の永続化は`captureSink`（プロセス内）。実ファイル・DBへの保存は未接続
- 実`tei`CLI経路への組込みではない。`command.Invoker`の合成を正しく包むことの参照実証である
- 認証・認可の実判定は既存adapterへ委譲するが、adapter自体は参照用（`reference/legacy-auth`の合成Credential、`ReferenceAuthorizer`）であり、本番の認証・認可ではない
- 実DB・実通知・外部計測へは未接続
- 利用者・テナント・現在Grantの評価は行わない

## 出力

JSON。`records`は`contribution`・`kind`・`join`・`role`・`status`・`code`・`durationMs`を含み、`failure`は既存`failure`契約のCode・Kind・Retryable・EffectUnknownを原因連鎖つきで表す。`authorityLimits`は基盤が自ら述べる限界である。

## 実装の対応

- `internal/concern` — 語彙・`Resolve`・`Engine`
- `internal/concern/commandwrap` — 既存`command.Executor`／`command.UnitOfWork`／`command.Invoker`への透過適用
- `tools/reference-concern-chain/main_test.go` — 成功・Guard拒否・Observer失敗・決定性・未知フラグを独立Expectedで固定

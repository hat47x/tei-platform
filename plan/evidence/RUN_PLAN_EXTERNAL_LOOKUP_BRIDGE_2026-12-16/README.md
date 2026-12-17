# 計画の段の照会を、外部呼出しの実照会へ結線した（2026-12-16）

worktree `tei-wt-delg15`、branch `feat/remote-lookup-resolver-1216`、base `e3229df3e8`（#8980 統合後）。

## 選んだ課題と根拠

`plan/status`（実行計画の行）は「外部呼出しの実照会との結線、照会結果の自動適用、EKIの結果経路との統一は未実施」と明記しており、`internal/execution` の `delegation.lookup` は `externalcall` の3語を写すだけで、実際の照会を実行していなかった。本作業はその隙間を既存機構だけで埋めた。

## 実装（新しい語・新しい正本を作らない）

- `internal/execution/stepresolver_external.go`: 既存の `StepResolver` シームに `ExternalLookup`（1回の照会の口）と `ResolveFromExternalLookup` を足した。写像は非対称のまま固定する:
  - `lookup-not-found` → `not-applied`（そのIDで何も送られていない。再実行してよい唯一の答え）
  - `lookup-error` → エラー（ブロック。境界の言葉を detail に載せる）
  - `lookup-observed` → **呼出し元の明示判断**（`ExternalEffectDecision`）があるときだけ `applied`/`not-applied`。判断が無ければ「未決」としてエラーにし、観測を適用済みと読まない。閉じた語の外の判断はエラー。
  - 照会IDが無い／照会が失敗した場合もエラー（「not found」で代用しない）。
- `cmd/tei/cli_run_plan_external_lookup.go`: 入口層で2つの既存resolverを操作ごとに振り分ける（`bind http-api` を宣言した能力→外部照会、それ以外→既存の command lifecycle）。外部照会は `externalcall.BuildLookupPlan`＋`PerformLookup` をそのまま通し、応答本文の業務的意味は読まない。
- `cmd/tei` の `run-plan` に `-lookup-binding`・`-lookup-document`・`-lookup-operation`・`-lookup-key-template`（`{operation}`/`{runKey}`）・`-lookup-observed-means`（`blocked`既定/`applied`/`not-applied`）を追加。カタログ・旗の許可表・宣言を追随。

## 検証（実HTTP・実CLI）

| 試験 | 結果 |
| --- | --- |
| `internal/execution` の8試験（not-found→ready、error→blocked＋境界の語、observed無判断→blocked/undecided、observed＋判断→settled、閉じた語外→blocked、ID無し→エラー、照会失敗→エラー、未知語→エラー） | PASS |
| `TestRunPlanExternalLookupNotFoundReleasesTheDelegatedStep`（実HTTP 404＋実CLI） | PASS: 段が `ready`、照会は `/supply/answers/attempt-1/supply.answer.request` を1回 |
| `TestRunPlanExternalLookupErrorBlocks`（実HTTP 403） | PASS: `blocked`、detail に「could not tell」と 403（終了0でも照会成功と読まない） |
| `TestRunPlanExternalLookupObservedIsTheCallersDecision`（実HTTP 200） | PASS: 既定は `blocked`＋undecided、`-lookup-observed-means=applied` で `settled` |
| `TestRunPlanExternalLookupIsNotAskedAboutALocalStep` | PASS: 遠隔宣言の無い段は外部照会に問い合わせず（受信0回）、`blocked` のまま |
| `go test ./internal/execution ./cmd/tei`（関連範囲）、`ael check` clean、`repository-plan-check` PASS | PASS |

## 出荷exampleでの縦断（実CLI・実HTTP）

`examples/remote-supply` に実行計画 `supply.answers` を足し、`tools/reference-remote-supply/plan_lookup_test.go` が実CLIバイナリと参照供給サーバで3経路を通した（+3試験、すべてPASS）。

| 経路 | 結果 |
| --- | --- |
| 記録なし（not-found） | 段 `ready`、再接続なしで再実行可 |
| 記録あり（observed、既定 `blocked`） | detail に undecided を明示（観測を適用済みと読まない） |
| 記録あり（observed、`-lookup-observed-means applied`） | 段 `settled` |
| 供給者が照会を403で拒否（error） | 段 `blocked`、detail に could not tell と 403（終了0を成功と読まない） |

run plan の宣言で Workspace の指紋（`worldFingerprint`・`modelRevision`）が変わるため、`examples/remote-supply/published/supply-answers.openapi.json` を導出から再生成した（差分は2つの指紋だけで、開示する意味・操作は不変。`TestPublishedDocumentMatchesTheDerivation` が一致を固定）。公開文書は資格情報を運ばない: binding が環境変数名（例の `TEI_SUPPLY_CREDENTIAL`）を名指し、値は環境から読む（401で失敗することを実測して確認）。

## 区別の保持

- **照会拒否と未送信**: `lookup-error`（照会拒否・通信断）はブロック、`lookup-not-found` だけが未適用。終了0・封筒ありを照会成功と読まない（#8930 が `examples/remote-supply` のREADMEで述べる区別と矛盾しない）。
- **受付と確定**: `lookup-observed` は受信側が答えたことであり、確定（applied）ではない。確定の判定は呼出し元が明示する。
- **非開示・識別・鮮度・期限**: 照会は `externalcall` の既存経路（Binding の起点URL・資格情報の環境変数名・lookup経路）を使う。応答本文の業務的意味（U15）は読まない。
- **遠隔とローカル代替**: 失敗時に別Providerへ切り替えない。ローカル段に外部照会を代用しない。

## 未実施・非主張

- 照会結果の自動適用（観測だけでappliedを決める）は行わない（U15の未決）。
- EKIの結果経路との統一、実EKI接続、試行回数・backoff、認可の実解決は未実施。
- 第三者サービス・TLS・実DBは範囲外（相手はローカル httptest）。

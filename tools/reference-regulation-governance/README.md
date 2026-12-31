# reference-regulation-governance

組織規程・業務方針・内部統制・適用範囲・期限付き例外をTEIの意味モデルとして書き、
その記録を読んで「この記録に義務が掛かるか、期限付き例外がそれを覆うか」を答える
read-onlyの参照実装です。規程変更の影響分析、事前検証、承認・失効の状態管理を
同じモデルとパケットに対して実行します。

**判定はモデルの決定表が行います。** この参照実装は、記録から日付・範囲・承認の
事実を読み、その事実を決定表へ渡して、どの行が答えたかを残します。参照実装が
独自の判定規則を持つのではなく、`examples/regulation-governance` の
`governance.regulation_applies`・`governance.exception_coverage`・
`governance.change_reverify` の三つの決定表が意味の正本です。

**この実装は何も書きません。** Source、データベース、承認record、例外recordの
いずれも書きません。`lifecycle` は遷移後の記録を返しますが、`writes` は常に
`false` です。承認の権限・署名・実Hostの認可を提供するものでもありません。

## 実行

リポジトリのルートから実行します。

```bash
go run ./tools/reference-regulation-governance/cmd/tei-regulation-governance \
  -workspace examples/regulation-governance \
  -mode evaluate \
  -input tools/reference-regulation-governance/testdata/packet.json
```

| mode | 答える問い | Workspace |
| --- | --- | --- |
| `evaluate` | この記録に義務が掛かるか。期限付き例外が覆うか | 必要 |
| `impact` | この規程変更は、どの宣言・Consumer・時点の記録へ届くか | 必要 |
| `preflight` | この変更を適用してよいか。何が不明か | 必要 |
| `lifecycle` | この承認・例外の操作は通りるか。記録はどうなるか | 不要（パケットだけで判定） |

結果はJSONの封筒（`schemaVersion`・`ok`・`mode`・`result`）で標準出力へ出します。
読めないパケット、モデルの契約違反、未知のモードは `ok:false` の封筒で終了コード2です。
判定の答え（`deny`・`undecided` を含む）は成功した答えなので終了コード0です。

## モデルとの契約

`LoadModel` は Workspace を読み、次の三つの決定表がそれぞれ一つだけ宣言されて
いることを要求します。無い場合は推測で代用せず `REGULATION_MODEL_CONTRACT_MISSING`
で拒否します。

- `governance.regulation_applies` — 対象種別・組織・規程の期間の三つの事実から
  `applies` / `not-applies` を返す
- `governance.exception_coverage` — 例外の承認・期間・範囲の三つの事実から
  `exception-covers` / `control-required` を返す
- `governance.change_reverify` — 変更の種別から、次に何を確かめ直すかを返す

`preflight` はさらに、モデルが次の規則を宣言していることを要求します
（`governance.exception.valid_to_is_stated` ほか8件）。規則の一覧は
`RequiredRules` にあり、`tei validate` が例とともに読む規則と同じIDです。

参照実装が導出する事実は次の三つ組です。

| 事実 | 参照実装が読むもの | 不明にする条件 |
| --- | --- | --- |
| 期間内か | `asOf` と規程・例外の日付 | 始まりの日付が無い。例外では終了日が無いときも（もう片方の日付で期間外と決まる場合を除く） |
| 例外が承認済みか | 申請者・承認者（別人か）・承認role（統制の要求roleがあれば、それと一致するか。無ければ確かめずに進む）・承認日が開始日と `asOf` 以前か・失効日が無いか `asOf` より後か | 申請者・承認日・承認者がそろっていて開始日が無い（ほかの不成立があっても不明にする）。または、ほかの不成立が無く承認roleが無い |
| 例外の範囲が一致するか | 例外の `scopeRef` と記録の `scopeRef` | どちらかが空 |

**不明は「覆う」でも「義務が残る」でもありません。** 事実のどれかが読めないとき、
参照実装は決定表を当てずに `undecided` を返します。期限のない例外は
`valid_to_is_stated` 規則に反する記録として扱い、その期間を「開いたまま」とも
読みません。

## evaluate

`testdata/packet.json` の12件は、次の期待（パケットとモデルの表から書いた独立した
期待）に一致します。

| 記録 | 状態 | 理由 |
| --- | --- | --- |
| CASE-001 | `control-required` | 例外 `EXC-2026-014` は2026-06-30で終わっている |
| CASE-002 | `covered-by-exception` | `EXC-2026-030` が2026-12-09を覆う |
| CASE-003 | `control-required` | 申請者と承認者が同じ |
| CASE-004 | `control-required` | 例外を名指していない |
| CASE-005 | `control-required` | 全組織に及ぶ条項。例外なし |
| CASE-006 | `not-applicable` | 条項の組織はwarehouseで、記録はlogistics |
| CASE-007 | `not-applicable` | 条項が `sales.order.cancel` を名指していない |
| CASE-008 | `control-required` | 例外の範囲が `warehouse.pick` |
| CASE-009 | `undecided` | 例外が終了日を述べていない |
| CASE-010 | `control-required` | 承認role `sales-clerk` は統制の `sales-manager` でない |
| CASE-011 | `control-required` | 例外は2026-11-01に失効 |
| CASE-012 | `not-applicable` | 規程 `REG-OLD-01` は2025-12-31で終わっている |

集計は covered-by-exception 1件、control-required 7件、not-applicable 3件、
undecided 1件です。決定表の行番号も結果に残ります（CASE-001 は適用範囲の行1・
例外被覆の行3、CASE-002 は行1）。

## impact

`testdata/packet.json` の変更（`CLAUSE-SALES-3.2` の文言変更と有効期間の変更）に対し、
結果は changes 2件、affected bindings 3件（`BIND-01`〜`03`）、unresolved target 1件
（`BIND-03` の `sales.order_entry` は宣言されたモデルに無い）、temporal flips 9件、
actions 4件です。

**影響は `bindings` の宣言だけを辿ります。** 同じ接頭辞・同じ値・名前の似ている
ものから依存を推測しません。参照先が解決できない場合は `unknown` として残し、
「影響なし」に数えません。Consumerが宣言されていない場合も `unknown` です。

変更の種別ごとの次動作は `governance.change_reverify` が答えます。表が答えない種別
（未知の `changeKind`）は、その意味を推測せず unanswered として警告します。

### 既存change-assuranceとの共通変更packet（#8019）

変更の同一性と、規程側・保証側の面を一つのpacketに置きます。両ツールが同じ
[`testdata/regulation-governance/shared-change-packet.json`](../../testdata/regulation-governance/shared-change-packet.json)
を読み、同じ変更に二つのidを振りません。

- 規程側は `changeId`・`changeKind`・`clauseId`・期間だけを読み、保証側の
  `subject`・`aspects` を `changeKind` として解釈しません。逆に保証側は `changeKind`
  を保証の分類として読みません。
- `TestImpactReadsTheSharedChangePacket` が、報告の `changeId` がpacketのidと一致し、
  保証側の語が報告に現れないことを照合します。
- このpacketは**変更の記述であり、影響の結論でも保証の合格でもありません**。
有効期間の変更は、`asOf` で期間内/期間外が変わる記録を `temporalFlips` として
列挙します（このパケットでは `CLAUSE-SALES-3.2` の9件が in-period → out-of-period）。

## preflight

`testdata/packet.json` の候補変更は `deny` です。理由は次の3件です。

- `APPROVAL_REQUIRED` — 変更 `CHG-2026-1209` を承認する record が無い
- `EXCEPTION_UNBOUNDED` — `EXC-2026-033` が終了日を述べていない
- `SOD_VIOLATION` — `EXC-2026-031` の申請者と承認者が同じ

加えて、宣言されたモデルに解決できない binding target と、consumerを述べていない
binding を `unknown` として返します。`deny` があるときは `deny` が優先です。

事前検証は、製品の `operations.ValidateWorkspace` をそのまま呼んでモデル自体も
検査します。三つの決定表が真偽値と文字だけを読むため、`tei validate` は
`DECISION_UNPROVED` を3件の警告として返します（証明できないことを隠さない）。
その警告は `advisory` として報告し、`deny` にはしません。

**`pass` は承認ではありません。** レポートは `isApproval` を常に `false` とし、
どの検査が通ったかだけを述べます。承認の権限・実署名・実Hostの認可は、この参照
実装の外にある既存のOwnerが行います。

## lifecycle

`testdata/lifecycle.json` で、次の遷移を判定します。

| 操作 | 結果 | コード |
| --- | --- | --- |
| 例外付与 | 適用 | `EXCEPTION_GRANTED`（例外と承認を同じ操作で作る） |
| 同じ操作の再送 | 変更なし | `REPLAY_IDENTICAL` |
| 申請者と承認者が同じ付与 | 拒否 | `SOD_VIOLATION` |
| 承認roleが統制と違う付与 | 拒否 | `APPROVER_ROLE_MISMATCH` |
| 終了日の無い付与 | 拒否 | `EXCEPTION_UNBOUNDED` |
| 失効 | 適用 | `EXCEPTION_REVOKED`（例外の承認recordも同じ日に失効） |
| 同じ日の再失効 | 変更なし | `ALREADY_REVOKED` |
| 期間の延長 | 拒否 | `EXTENSION_REQUIRES_NEW_APPROVAL` |
| 失効の導出 | 変更なし | `EXPIRY_DERIVED`（記録を書かない） |

状態は記録から導出します。`active`・`expired`・`revoked`・`unapproved`・`future`・
`undecided` を区別し、最終状態は `EXC-2026-040`（失効）・`EXC-2026-045`（期限切れ）・
`EXC-2026-046`（有効）です。同じ操作IDで異なる内容を送ると `REPLAY_CONFLICT` で
拒否し、失効をA→B→Aと戻す操作は受けません。延長は新しい承認を伴う新しい例外として
付与する必要があります。

## effect（例外の付与と失効を実DBへ書く）

例外の付与と失効は、モデルの `command` Pattern を、製品の `command.Invoker` と
effect-commit 境界（`internal/security/effectcommit` とそのPostgreSQL Provider）で
実行する受入です。fixtureのOwnerルーチンが、例外規則のうち付与・失効で確かめるものと、2つの効果規則を
同じ取引の中で適用します。

```bash
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_regulation_governance_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_regulation_governance_e2e
go test ./tools/reference-regulation-governance \
  -run '^TestRegulationGovernanceEffectAgainstRealPostgres$' -count=1 -v
```

受け入れる答え:

| 入力 | 期待 | 観測する証拠 |
| --- | --- | --- |
| 認可（AllowList Authorizer）拒否 | `unauthorized` | 例外0行・承認0行・版0 |
| 期間の順序が逆 | `business-refused` | 例外0行・版0 |
| 申請者と承認者が同一 | `business-refused` | 例外0行・版0 |
| 例外の期間が範囲外 | `business-refused` | 例外0行・版0 |
| 付与の成功 | `committed` | 例外1行・承認1行・版1 |
| 同じOperationIDの再送 | `committed`（`Lookup` は `replayed`） | 例外1行・承認1行・版1 |
| 失効の成功 | `committed` | 例外と承認に同じ取消日・版2 |
| 失効済みの再失効 | `business-refused` | 取消日は変わらない・版2 |
| 失効後の再付与（別OperationID） | `business-refused` | 2つ目の例外を作らない |

## concern（監査・通知を既存境界の外側に付ける）

PR #8001 で統合された横断関心チェーン（`internal/concern`）を、既存の
`command.Invoker` の**外側**に適用します。計画は after-effect の監査と通知だけで、
authorizationの貢献は宣言しません（command境界が認可判断を持つため、外側に置くと
第二のAuthorityになる）。

- 監査は操作の同一性と件数だけを記録し、例外recordの値（申請者・承認者・日付・
  payload）を写しません。engineは貢献にpayloadを渡しません。
- 通知はoutboxへの意図（`not-attempted`）まで。`sent`・`acknowledged`とは書きません。
- 業務拒否ではobserverは実行されず、通知もqueueしません（記録は`not-reached`）。

```bash
go test ./tools/reference-regulation-governance \
  -run '^TestRegulationGovernanceConcernAuditAfterEffect$' -count=1 -v
```

## 検証したこと

2026-12-09、この作業ツリーで次を実行しました。

```bash
go build ./tools/reference-regulation-governance/...
go vet ./tools/reference-regulation-governance/...
go test ./tools/reference-regulation-governance/...
go run ./cmd/tei validate -workspace examples/regulation-governance
go run ./cmd/tei decide -workspace examples/regulation-governance \
  -operator governance.exception_coverage \
  -values exception_granted=true,exception_in_period=false,exception_scope_matches=true
```

- `go test` は `reggov` と CLI の両パッケージで `ok`。独立した期待（上の表）と、
  `TestLoadModelRefusesAWorkspaceWithoutTheGovernanceTables` の負例を含みます。
- `tei validate` は `ok` と3件の `DECISION_UNPROVED` 警告。三つの表が数値入力を
  持たないため、答える範囲を証明できないという正直な警告です。
- `tei decide` は、例外が期間外のとき `governance.exception_coverage row 3
  answer "control-required"` を返しました。例外が有効なときは row 1
  `"exception-covers"` です。
- 上の evaluate / impact / preflight / lifecycle の数値は、実際にコマンドを
  実行して得た結果です。
- **実PostgreSQLの行に対する受入**（#8017。このブランチで追加）:
  `examples/regulation-governance` に database/persistence/relation-storage/
  contract/query-realization/application/environment を足し、
  `go test ./cmd/tei -run '^TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI$'`
  が、`tei desired-schema` のDDLとSeedを適用した使い捨てPostgreSQLから
  `tei view -environment` で例外の行を読み、行別規則と2つの決定表の答えを
  独立Expectedと照合する。ローカル受入は 2026-12-09、使い捨てPostgreSQL（**17.12**）で
  **PASS**。CI受入は workflow
  `.github/workflows/tei-regulation-governance-postgres-ci.yml` が **`postgres:16`
  サービス**で実行され、**PR #8054 のRunで
  `--- PASS: TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI`
  （2.93s、SKIPなし）を観測した。**
- **実PostgreSQLへの書込み受入**（#8018。このブランチで追加）:
  `TestRegulationGovernanceEffectAgainstRealPostgres` が、使い捨てPostgreSQLの
  fixtureスキーマに effect-commit 境界とOwnerルーチンを置き、例の
  `governance.exception.grant` / `governance.exception.revoke` を製品の
  `command.Invoker` と effect-commit 境界で実行する。認可拒否・4種の業務拒否・
  付与・再送・失効・失効済みの再失効・失効後の再付与の9サブテストが
  **2026-12-09にローカルの使い捨てPostgreSQL（17.12）でPASS**。
  CI受入は同じworkflowが **`postgres:16` サービス**の同じDBで実行し、SKIPを拒否する
  （Run `48285293302` で `regulation governance real-PostgreSQL grant and revoke: PASS`）。
- **監査・通知の接続**（#8018のS4。PR #8001統合後）:
  `TestRegulationGovernanceConcernAuditAfterEffect` が、既存`command.Invoker`の外側に
  after-effect監査と通知の計画を適用する。付与の成功では監査record（操作の同一性と
  件数のみ）とoutbox意図（`not-attempted`）が残り、業務拒否ではobserverが
  `not-reached`で通知0件。監査journalに申請者・承認者・日付の値が入らないことを
  照合する。2026-12-09、ローカルの使い捨てPostgreSQL（17.12）で **PASS**。
  **件数・内容の照合先はconcern journalファイル（`sinkjsonl`）であり、
  監査の独立したDB観測・記録の真正性・最新性を主張するものではない。**

### 検証していないこと

- **参照実装の入力は合成パケットのまま。** 実DBの行を読む受入は Workspace 側の
  `cmd/tei` 試験（#8017）が持つ。実DBへの書込みは `effect_pg_test.go` がfixture
  スキーマで行い、実運用のスキーマ・Ownerルーチン・権限分離には接続していない。
- **実承認権限・実署名・実Hostの認可。** `approverRole` はパケットの文字で、
  組織図や権限ストアから解決していません。`Approval` record の署名も検証しません。
- **実運用の認可・配送・Consumer・記録の真正性。** 実運用の認可判断、通知の実配送・
  ACK・再送、bindingのConsumerの実在・現在の開示、監査記録の真正性・最新性・
  改ざん検出は保証しません。監査はconcern journalへの追記であり、証拠であって意味では
  ありません（`internal/concern` のREADMEも参照）。
- **製品CLIの新しいサブコマンド。** この参照実装は `tools/` の実行ファイルであり、
  `tei` のコマンド面を増やしていません。
- **TEI規則の実行時評価。** preflight が読む記録の形（終了日の有無・日付の順序・
  職務分掌）は、モデルの規則が述べている制約を参照実装が記録に対して読み直した
  ものです。実DBの受入では行別規則の評価を製品の `tei view -environment` が行うが、
  参照実装自身は `governance.rule` を実データへ当てる経路を使っていません。
  規則の意味の正本は `examples/regulation-governance` の `*.tei.md` と、
  製品の `tei validate` にある規則例の照合です。
- **Consumerの実在・到達性。** binding の target は Workspace の宣言IDと照合しますが、
  consumer の実体・現在の開示・到達性は確認しません。
- **Studio・Web・MCP。** 画面もAPIもありません。

## ファイル構成

| ファイル | 役割 |
| --- | --- |
| `model.go` | パケットの形と、読めないパケットの拒否 |
| `model_workspace.go` | Workspaceの読み込み、決定表の契約、製品validatorの利用 |
| `evaluate.go` | 事実の導出と、適用範囲・例外被覆の決定表の実行 |
| `impact.go` | binding・Consumer・時点の影響と、変更種別の決定表の実行 |
| `preflight.go` | モデル検証・変更の形・記録の形・承認の権限と現在性 |
| `lifecycle.go` | 付与・失効・延長・期限の遷移と冪等・再送の拒否 |
| `effect.go` | 例外の付与・失効を製品の `command.Invoker` と effect-commit 境界で実行する参照経路 |
| `effect_fixture.go` | 使い捨てPostgreSQLに置く境界表・Ownerルーチン・範囲のfixture |
| `effect_pg_test.go` | 認可拒否・業務拒否・付与・再送・失効・A→B→Aの実DB受入 |
| `effect_concern_test.go` | 既存command境界の外側への監査・通知（after-effect）の適用と、拒否時の`not-reached` |
| `testdata/packet.json` | evaluate・impact・preflight の合成パケット |
| `testdata/lifecycle.json` | lifecycle の合成パケット |
| `cmd/tei-regulation-governance/` | 実行ファイル（モード選択とJSON封筒） |

モデルは [`examples/regulation-governance`](../../examples/regulation-governance/README.md)
にあります。設計と意味の説明は
[`plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md`](../../plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md)
を参照してください。

## 既存Ownerとの関係

この参照実装は、新しいRule Engine・承認台帳・影響分析基盤・DB Storeを作りません。
適用範囲と例外被覆の判断はTEIの決定表、モデルの検査は製品のvalidator、変更影響の
既存候補は [`reference-change-assurance`](../reference-change-assurance/README.md)、
操作の事前検証は [`reference-purpose-preflight`](../reference-purpose-preflight/README.md)、
承認・代理・職務分掌を含む業務の承認は
[`reference-order-assist-provider-offline`](../reference-order-assist-provider-offline/README.md)
と組織・所属・時点の契約（#2386）が所有します。この参照実装はそれらを置き換えず、
規程側の意味モデルから同じ問いを読める入口を示すだけです。

## 後続のIssue

| Issue | 内容 |
| --- | --- |
| [#8017](https://github.com/hat47x/tei-platform/issues/8017) | 規程・例外・承認の記録を実PostgreSQLから読み、適用範囲と例外被覆を実DB行で判定する。**このブランチで実装し、PR #8054 のCIでPASSを観測** |
| [#8018](https://github.com/hat47x/tei-platform/issues/8018) | 例外・承認の付与/失効を既存Authorizer・現在Grantへ接続し、二重Authorityを作らない |
| [#8019](https://github.com/hat47x/tei-platform/issues/8019) | 規程変更の影響分析を既存change-assuranceと共通の変更packetで接続する |
| [#8020](https://github.com/hat47x/tei-platform/issues/8020) | 製品CLIで規程ガバナンスの問いを問える入口を決める |

#8018〜#8020 は製品側の未接続を引き渡す受入であり、実装済みではありません。

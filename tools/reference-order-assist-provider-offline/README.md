# reference-order-assist-provider-offline

技術検証用サンプル[`order-assist-provider`](../../reference/order-assist-provider/README.md)の拡張工程7「営業端末でのオフライン見積と同期」と工程8「値引きの承認と外部与信」を、模擬の営業端末、受注側のサーバ、別プロセスの模擬の外部与信、PostgreSQLで実行する実装です。設計の正本は[技術検証用サンプルの統合設計 4.5節](../../plan/design/TECH_VALIDATION_SAMPLES_DESIGN_2026-10.md#45-受注入力の補助機能の提供元導入交換と営業端末からの見積値引き承認order-assist-provider)で、複合シナリオC5(同3.3節)を通しの試験として行います。

この実装はサンプル固有の処理で、`internal/`の基盤には入れていません。規則の実現の版の照合、操作単位の同期、承認対象の版の固定、外部の提供元への冪等キーと補償は、基盤に宣言の手段がないため、ここで最小限に作りました(後述の「基盤の不足」)。工程8は受注の確定サービスへ接続せず、確定へ渡す入力(`oapo.handoff`)までを作ります。工程1〜6の資産と`plugins/`の実装は変更せず、読み込んで呼ぶだけです。

## 構成

| 構成要素 | 実体 | 状態の置き場所 |
| --- | --- | --- |
| 営業端末(模擬) | 試験のプロセス内の`Terminal`。端末ごとに一つの保存領域 | [`tools/reference-offline-storage`](../reference-offline-storage/README.md)の保存領域(価格マスタ、見積の写し、項目の版、未送信の操作) |
| 受注側のサーバ | 試験のプロセス内のHTTPサーバ(`Server`) | スキーマ`oapo`(ロール`oapo_server`) |
| 外部与信(模擬) | 試験のバイナリをCLI(`credit-provider`)として起動した別プロセス | スキーマ`oapo_credit`(ロール`oapo_credit`)。受注側のロールからは読めない |
| 与信と補償の作業者 | `Saga`。P-TX-03では試験のバイナリをCLI(`saga`)として起動した別プロセス | `oapo.credit_step`、`oapo.handoff` |

見積の規則は二つの世代を持ちます。どちらの世代も、既存の運搬形式(`process-stdio-v1`の`generic-dispatch-v0`)で一回ごとに子プロセスとして起動します。

| 世代 | 規則の版 | 実現 | 場所 |
| --- | --- | --- | --- |
| 1 | `reference.order.quote-rule/v1`(契約`reference.order.quote-lines/v1`) | Goの実行体、同じGoソースのWASIモジュール、JavaScript | 既存の[`plugins/reference-order-quote`](../../plugins/reference-order-quote/README.md)と`plugins/reference-order-quote-js`をそのまま使う |
| 2 | `reference.order.quote-rule/v2`(契約`reference.order.quote-lines/v2`、このサンプルの未受理の候補) | 同上の三つ | [`quotev2/`](quotev2/)。第1世代の要求に、任意の`discountRateBp`(整数0〜3000)を加える。値引きは`floor(小計 × 率 / 10000)`。この項目がない要求には第1世代と同じ小計を返す |

実行先は、端末(JavaScript)、受注側のサーバ(Goの実行体)、夜間の一括の見直し(WASI)の三つです。受注側の再検証は、サーバと一括の見直しの二つの実現が同じ版で同じ結果を返したときだけ判定します。

## 既存資産の再利用

| 既存資産 | 使い方 | 使わなかった部分と理由 |
| --- | --- | --- |
| [`plugins/reference-order-quote`](../../plugins/reference-order-quote/README.md)、`plugins/reference-order-quote-js` | 第1世代の三つの実現。Goのソースは一時的な独立モジュールへ写して、実行体とWASIモジュールを作る(TEIのパッケージを読み込んでいれば止める) | なし |
| [`reference/wasip1-quote-realization`](../../reference/wasip1-quote-realization/README.md)、[`reference/quote-cross-language`](../../reference/quote-cross-language/README.md) | 同じソースからNativeとWASIを作る方法、別言語の実現を同じ固定ベクトルで比べる方法を、第2世代にも当てはめる | 試験そのものは呼ばない(`tools/reference-capability-transport`の試験関数で、外から呼べない) |
| `tools/reference-capability-transport/quote_wasip1_runner.mjs` | WASIモジュールをNode.jsで動かす実行器として、そのまま使う。照合値を記録する | 実行器の照合値と、実際に起動するNode.jsの結合は、元の資産と同じく未実装 |
| `tools/reference-capability-transport`の運搬の検証 | 使わない | `buildTransportDispatchPlan`などが非公開で、パッケージの外から呼べない。代わりに`internal/plugin/runtime`の`StdioProcessLauncher`で同じ運搬形式を使い、応答の識別(契約、形の照合値、提供元、成果物の照合値)の反響をこのサンプルで照合する |
| `reference/candidates/order-quote/semantic-vectors-v0.json` | 固定の23件(正常8、拒否15)。第1世代と第2世代の両方に流す。期待値はファイルから読み、実現の出力から作り直さない | なし。第2世代の境界値16件は[`testdata/quote-rule-v2.json`](testdata/quote-rule-v2.json)に別に置く |
| [`reference/quote-component-candidate`](../../reference/quote-component-candidate/README.md) | 使わない | WITの候補で、Componentの構築と実行は未実施。三つの実現は既存の運搬形式で足りた |
| [`tools/reference-offline-storage`](../reference-offline-storage/README.md) | 端末の保存領域。端末ごとに別の領域を開き、`single-user`の排他で同じ領域を二つの端末が使えないようにする | 同期と競合解決はこの資産の保証の外で、このサンプルで作った。書込みが`O_TRUNC`で原子的でないこと、端末が異常終了したときの排他ファイルの残留は、そのまま残る |
| 工程5の世代交換の資産([`composition-kernel`](../../reference/composition-kernel/README.md)、[`reference-composition-process-bridge`](../reference-composition-process-bridge/README.md)) | 使わない | 工程5の「世代つきの見積の実現」を受け取る経路が`main`にない(工程の間の受け渡しは未接続)。世代は、このサンプルが構築した成果物のSHA-256と、実現が受け付ける運搬の識別で区別する |

## 組織権限との接続

`orgaccess_binding.go` は、このサンプルの承認ケース・規程・代理を、`internal/security/orgaccess` の
Person/役割/Datasetへ写す参照Adapterである。**第二の承認EngineやGrantは作らない。**

- `ApprovalCaseRecord` は `oapo.approval_case` / `oapo.credit_step` の列名と同じ
  `case_id`・`quote_digest`・`applicant`・`tenant`・`amount_minor`・`policy_version`・`stage` を持つ。
- `DelegationRecord` は `oapo.delegation` の現在行（delegator/delegate/role/期間/上限/Case/Tenant）を写す。
- `OrgAccessBinding` は、principal→Person、policy role→組織role、case→HandlingUnitの
  **配備が決めた対応**を必須にする。対応が無い場合は拒否ではなく実行エラーにする。
- `Case` は現在stageのroleを組織roleへ写し、`DecideApproval`へ渡す。
- `ApproverBasesByPolicyRole` は任意の拡張で、policy roleごとに候補導出を
  **責任**（対象HandlingUnitへの有効な`Responsibility`）と**上司**（HandlingUnit内のPosition就任者）へ
  広げられる。未宣言なら従来どおりrole根拠だけである。この拡張は**候補導出の幅**だけを変え、
  Grant・実行権限・commit保証を与えない。
- `Delegations` はoapoの日付（閉区間の業務日）をorgaccessの閉区間へ写す。principalはPersonではないため、
  対応表なしに同一視しない。

`Server.DecideThroughOrgAccessFromDatabase` は、既存`orgaccess/postgres.Loader`から実組織Datasetを読み、
CaseDatabaseの実ケース/規程/代理・配備mappingと組み合わせて候補導出・承認適格性を**preflight-only**として評価し、
適格な場合だけ既存`Server.Decide`を呼ぶ。値入力版の`Server.DecideThroughOrgAccess`もあり、合成試験に使う。
既存`Server.Decide`は別にCase/quote/stage/runtime role・
delegation/SoDを取引内で検査し、approval_actionとCaseのstage/statusをcommitする。
orgaccessで不適格なら操作へ到達しない。組織Datasetはoapo transactionと原子的な同一Snapshot
ではないため、preflight eligibilityはGrant/commit保証ではない。

`TestDecideThroughOrgAccessGatesTheExistingBusinessOperation` は、使い捨てPostgreSQLで
実org Datasetとcase/policy/delegation表を読み、(1) manager適格→approval_actionが1行増えCaseがS2へ進む、
(2) self-approval→operation未到達、(3) delegate適格→on_behalf_ofを記録、
(4) noncandidate→operation未到達、(5) orgaccessはeligibleでもoapo runtime role不一致→
`ErrNotAuthorized`・承認行は増えないが拒否audit eventは記録、を固定する。さらに、6番目のsubtestは別プロセスの実CLI argvを通し、実DBからCASE-5を読み、approval commit後のCaseを再読込する。7番目は、既存`Server.Decide`が受理後にDB障害で落ちた場合を固定する。commit結果は
`not-attempted`/`approval-committed`/`refusal-recorded`/`unknown`で区別する。

commit状態の意味を混同しない:

| 状態 | 意味 | 誤って読んではいけないこと |
| --- | --- | --- |
| `not-attempted` | preflight（org-access・配備mapping・oapo case読取り）で止まり、既存`Server.Decide`を一度も呼んでいない | 「処理は成功した」「副作用は無い」 |
| `approval-committed` | `Server.Decide`がnilを返した。承認取引はcommit済み | 外部Effect、通知、Receiptの受領 |
| `refusal-recorded` | `Server.Decide`の拒否eventがcommitされ、承認行は書かれていない | 「何も起きなかった」（拒否記録は残る）。また一部の拒否は**承認行を書いたうえで取り消す**（下記） |
| `unknown` | 既存`Server.Decide`を呼んだが、拒否sentinel以外のerrorで終わった。commit可否は不明 | 「失敗したので再送してよい」 |

**`refusal-recorded`の意味**：`Server.Decide`の12の拒否sentinelはすべて、承認行のINSERTより**前**に`refuse`経由で返る（`approval.go`の`refuse(Err...)`呼出しは`recordEvent`と`INSERT INTO oapo.approval_action`より前）。`refuse`は`decision-refused`eventだけをcommitするため、`refusal-recorded`は「この試行は承認行を書いていない」ことを意味する。ただし**承認行が増えないこと**と**以前の承認が有効なままであること**は別で、後者の保証はここではしない。`sendback`は承認行のINSERTと以前の承認の無効化を行う**成功する業務操作**であり、拒否ではない。本Referenceの`DecideThroughOrgAccess`が対象とするのは`approve`だけであり、`not-attempted`/`unknown`のどちらでも**結果照会なしに再送しない**ことを呼出側の条件とする。

実行時の実験は、
別プロセスで `go run ./cmd/tei-order-assist-offline approve` を起動し、org schema・mapping schema・
case・actor・digest・as-ofを引数で渡し、DSNは`TEI_ORGACCESS_PG_DSN`環境変数から読む。`-confirm-case`
が`-case`と完全一致しない要求は拒否する。成功時JSONでもeligibilityはpreflight-only、commitは既存Serverのnil応答後だけ
`approval-committed`になる。DSNやcredentialをargvに直接置かず、明示された対象caseを確認して実行する。

実行するCLIは次のとおり（DSN credentialは環境変数に置き、argvへ渡さない）。実運用では、承認対象case・digest・actor・配備mappingを確認してから使う。

```sh
TEI_ORGACCESS_PG_DSN="$APPROVED_ORDER_ASSIST_DSN" \
  go run ./cmd/tei-order-assist-offline approve \
  -org-schema <organization-schema> -mapping-schema <deployment-mapping-schema> \
  -case CASE-1001 -actor principal-17 \
  -if-match sha256:<quote-digest> \
  -as-of 2026-12-15T00:00:00Z -confirm-case CASE-1001
```

`-confirm-case`は`-case`と完全一致必須。成功JSONはeligibilityを`preflight-only`、commitを`approval-committed`として別々に示す。orgaccess拒否は`not-attempted`、runtime拒否は`refusal-recorded`、結果不明は`unknown`。非0終了時は結果JSONとstderrを確認し、`unknown`を盲目的に再送しない。

### 組織の変化とpreflightの限界（独立Expectedで固定）

判定後の**組織の変化**は、この参照実装では保証しない。`TestDecideThroughOrgAccessGatesTheExistingBusinessOperation`の
8番目のsubtestが、その限界を反例として固定する。

- 直前のDataset snapshotでは`person-01`が候補であり、そのsnapshotを値入力版へ渡すと既存`Server.Decide`が実行されcommitされる（**望ましい挙動ではない**）。
- 同じ要求をDB読取り版（`DecideThroughOrgAccessFromDatabase`）へ渡すと、組織表の変更を再読取りして`ineligible/not_eligible`になり、`approval_action`は増えない。

この対照は二つを同時に示す。(1) `orgaccess`の所属ゲート自体は正しく機能する。(2) 限界は**snapshotの鮮度**だけであり、呼出側が古い値Datasetを渡すと検出しない。したがって`EligibilityScope="preflight-only"`は飾りではなく、この限界を結果にも明示するための値である。組織変更と業務commitの原子的な統合は**未達**（#1174/#2386のOwner判断）で、値入力版を使う呼出側は自ら現在性を担保する必要がある。

試験 `TestOrgAccessBindingMapsTheExistingApprovalModel` は `testdata/approval-policy-v1.json` と
合成Datasetで、role承認・代理承認・本人不可・未対応の実行エラーを固定する。

試験 `TestOrgAccessBindingForwardsOptionalApproverBases` は、未宣言の配備がrole根拠のままであること、
`Responsibility`宣言が責任候補だけを、`Supervisor`宣言が上司候補だけを追加すること、
両宣言が互いを混同しないことを固定する。期待値は`orgaccess`の規則であり、Adapterが独自に
適格性を作らないことを示す。

`orgaccess_binding_db.go` の `CaseDatabase` は、既存の `oapo.approval_case` /
`oapo.credit_step` / `oapo.policy` / `oapo.delegation` を**読み取り専用**で読み、
配備固定のmapping schema（`person_principal` / `policy_role` / `case_handling_unit`）から
`OrgAccessBinding` を組み立てる。`policy_role` は `org_role` に加えて
`include_responsibility` / `include_supervisor`（既定`false`）を持ち、配備が明示した時だけ
上の候補導出拡張が有効になる。**この2列は必須**である。`loadPolicyRoles` は
`information_schema`で列の有無を読み、欠けていれば列名と直し方を含む名前付きエラーで断る
（生のPostgreSQLのメッセージだけにしない）。旧い2列だけの表は、`MappingSQL()` が返す
`ALTER TABLE ... ADD COLUMN IF NOT EXISTS` を1回適用すれば現在の形になり、元の行は残り、
basesは未宣言（role根拠のみ）として読める。`MappingSQL()` は冪等で、2回適用しても安全である。
互換用の第二の読み方は持たない——黙って役だけで動く「旧モード」を特別な状態として作らないため。
`oapo`表は作成せず、Ownerの移行手順に任せる。
試験 `TestCaseDatabaseRefusesAnOldPolicyRoleTableByNameAndMappingSQLRepairsIt` が、
列を落とした表で実PostgreSQLを読み、(a) 名前付きエラーの内容、(b) `MappingSQL()` 適用後の
読取りと元の行の残存、(c) 2回適用の冪等性を検証する。
試験 `TestCaseDatabaseReadsTheExistingTablesAndMappings` は、使い捨てPostgreSQLに
最小の`oapo`表とmapping表を作り、caseの`quote_digest`・`tenant`・`amount_minor`・
`policy_version`・`stage`、policy JSON、delegation行を実際にSELECTする。`binding.Case`→
`DecideApproval`まで通し、role承認と代理承認（`onBehalfOf`付き）を確認する。`policy_role`の
`include_responsibility=true`行が`ApprovalPolicy.IncludeResponsibility`へ実際に届くことも確認する。
これは**既存表の最小参照スキーマ**であり、本番`oapo`の制約・Role・履歴の完全性は保証しない。
本番の`Stage.Exclude`による職務分掌・Effect/Receipt・通知は**NOT RUN**。既存の`Server.Decide`が持つ職務分掌の実行時検査は、以下のcommit側の二段目として維持される。

## 要件ごとの作り

### P-MIX-01 同じ規則を三つの実行先で一致させる

- 配布の状態(`Distribution`)は、実行先ごとに、動かしている実現、世代、成果物の照合値を持ちます。判定(`Judge`)は、目標の世代を報告し、成果物の照合値が登録した実現と一致する実行先だけを起動します。旧版の実行先は起動せず、除外の理由(`rule-version-mismatch`)を判定に残します。世代を偽って報告した実行先は`artifact-digest-mismatch`で除外します。
- 使った実現の結果がバイト単位で一致しなければ、判定しません(`ErrDivergence`)。第2世代の結果は、実現自身が規則の版(`ruleVersion`)を報告し、配布した版と違えば失敗にします。第1世代は版を報告しないため、受け付けた運搬の識別から版を補います。

### P-MIX-02 オフライン端末の同期と競合

- 端末の操作(`Op`)が同期の単位です。操作は、項目の経路(`discountRateBp`、`lines/<SKU>/<項目>`)、端末が最後に見た項目の版、根拠(端末の価格マスタの版、端末の実現の世代と照合値、端末での計算結果)を持ちます。サーバは操作IDで重複を除き、同じ要求の再送には最初の結果を返します。
- サーバは項目ごとの版で楽観的に適用します。端末が見た版より新しい版があり、値が違えば、その項目だけを競合として記録します(`oapo.conflict`)。競合した操作の値は捨てず、サーバの値と並べて保存し、人が選ぶまで見積を`conflict`にします。同じ操作の他の項目は適用します。
- 同期のたびに、サーバは現在の価格表と規則で見積を再検証します。旧単価の明細が残れば`stale-price`にし、承認を開けません。再検証の記録には、旧単価の明細(見積の単価、根拠の版、現在の単価と版)と、端末の計算との比較を残します。単価の付け直し(`Reprice`)は人の操作です。

### P-MIX-03 旧世代の端末と新世代のサーバ

- 項目ごとに導入した世代を持ち、旧世代の端末が知らない項目を区別します。保存を壊さない端末は、知らない項目も生のJSONのまま保存領域に残し、明細を丸ごと書き戻すときにそのまま送ります。
- 知らない項目を落とした書き戻しでも、サーバはその端末の世代が知らない項目を保ちます(`preserved-unknown`)。負の対照(`UnsafeDropUnknownOnPutLine`)では消えます。
- サーバは受け付ける世代の範囲(`oapo.accepted_generation`)と、世代ごとの端末の実現の照合値を持ちます。範囲外は409と、どの世代でも読める固定の形(`code`、端末の世代、受け付ける範囲)で拒否し、端末は未送信の操作を消しません。世代を名乗っても実現の照合値が違えば`unknown-realization`で拒否します。

### P-WF-01 承認対象の版、代理、差戻し

- 案件は開始時の見積の照合値に固定します。承認の操作は、承認者が見た照合値(`IfMatch`)を必ず持ち、現在の照合値と違えば拒否します。再検証で見積の照合値が変われば、同じトランザクションで未完了の案件の承認をすべて無効にし、最初の段へ戻します。
- 照合値(`QuoteDigest`)は、知らない項目を含む文書、判定の結果と規則の版、再検証した価格表の版から作ります。
- 代理は、委任者、代理人、役割、期間(業務日付)で記録します。期間は機械の時計ではなく、サーバの業務日付(`oapo.clock`)で判定します。期間外は拒否し、期間内の承認には「誰の代理として」と使った委任を残します。
- 差戻しの先は規程の段ごとに、差戻しで無効にする承認の範囲は規程全体で宣言します(`target-and-later`または`all`)。拒否した操作も、すべて事象(`decision-refused`)として残します。

### P-WF-02 承認規程の改訂と長期の案件

- 規程は版と照合値で保存し、新しい案件に使う版を一つだけ有効にします。案件は開始時の版と照合値に固定し、改訂後も旧版の段で進みます。判断の記録(`oapo.approval_action`)には、規程の版を必ず残します。
- 移行は対応表([`testdata/policy-migration-v1-v2.json`](testdata/policy-migration-v1-v2.json))で、案件を選んで行います。案件は対応表の段に着地し、対応表が引き継ぐ承認だけを着地より前の段の承認として残します。対応の無い段にいる案件の移行は拒否し、案件は旧版のまま残ります。

### P-TX-02 外部与信の結果不明

- 冪等キーは、案件と、承認した見積の照合値から作ります(`CreditKey`)。呼ぶ前に、キーと`reserve-pending`をDBへ書きます。
- 応答が来なければ`unknown`にし、同じキーで自動で一回だけ送り直します。それでも答えがなければ照会(`GET /reservations/{key}`)で確定します。外部与信は、同じキーの要求には最初の結果を返し、枠を二度消費しません。
- HTTPのクライアントは接続の再利用をしません。標準の転送層が自動で送り直すことがなく、送り直しはすべてこのサンプルの判断です。

### P-TX-03 補償の途中で止まる

- 最後の段(部長)は与信の消費の後でだけ判断でき、却下すると戻し(`release`)が要ります。作業者は、`release-pending`をDBへ書いてから戻しを送り、答えを記録します。
- 作業者のプロセスは、どの時点で止まっても、もう一度動かせば続きから進みます。外部与信は戻しを冪等に扱い、二度目の戻しには最初の結果を返します。
- 収束の判定(`Convergence`)は、受注側の案件、作業者の状態、確定への入力、外部与信の記録を合わせて、`all-complete`(承認、消費、確定への入力あり)、`all-compensated`(却下、戻し済み、取下げの記録)、それ以外の`intermediate`に分けます。

## 失敗注入と負の対照

| 注入の手段 | 種類 | 内容 |
| --- | --- | --- |
| `Distribution`で一つの実行先を第1世代のままにする | 失敗注入 | 配布の途中(P-MIX-01) |
| `JudgeOptions.UnsafeIncludeStale` | 負の対照 | 旧版の実行先も判定に使う |
| 2台の端末をオフラインにしたまま同じ項目を更新し、その間に価格表を改訂する | 失敗注入 | P-MIX-02 |
| `Terminal.NaiveDecode` | 負の対照 | 端末が自分の世代の項目だけを読み、他を落とす |
| `ServerOptions.UnsafeDropUnknownOnPutLine` | 負の対照 | サーバが、書き戻しに無い項目を消す |
| `oapo.accepted_generation`の範囲を狭める | 失敗注入 | 旧世代の端末と、未来の世代を名乗る端末 |
| `oapo_credit.fault`(`drop-after-commit`) | 失敗注入 | 外部与信が消費または戻しを確定した後、応答を返さずに接続を閉じる |
| `CreditClient.UnsafeNoIdempotencyKey` | 負の対照 | 冪等キーなしで送り直す |
| `saga -fault exit-after-reserve-response` | 失敗注入 | 作業者が、消費の応答を受け取った後、記録する前に終了する |
| `saga -fault exit-before-release-send` | 失敗注入 | 作業者が、戻しの意図を記録した後、送る前に終了する |
| `saga -fault exit-after-release-response` | 失敗注入 | 作業者が、戻しの応答を受け取った後、記録する前に終了する |

## 実行

DBもNode.jsも不要な単体試験:

```sh
go test ./tools/reference-order-assist-provider-offline/ -count=1 -run 'TestDocument|TestField|TestQuoteRequest|TestPolicies|TestChain|TestCreditKey'
```

P-MIX-01の試験はGoとNode.jsが要り、実DBの試験はさらに`TEI_OAPO_ADMIN_DSN`が要ります。どちらも、なければskipします。skipは合格の証拠になりません。WSL2などGo、Node.js、Dockerがある環境で、リポジトリのルートから次を実行します。

```sh
python3 tools/verify-order-assist-provider-offline.py --out /tmp/oapo-receipt
```

スクリプトは、`postgres:16-alpine`のコンテナー(`tei-oapo-<乱数>-pg`)を一つ作り、専用のDB`tei_oapo`を作ってから、パッケージの全試験を`go test -json -p 1`で実行します。終了時に、作ったコンテナーだけを削除します。全試験がPASSし、skipが0件で、C5の通しの記録(`chain.json`)がある場合だけ成功です。受領記録(`receipt.json`)には、コミット、作業ツリーが清浄か、Go、Node.js、サーバーの版、試験ごとの結果、試験が記録した観測値(`observed.jsonl`)、通しの記録の要約を残します。出力先はリポジトリの外に限ります。

試験は、接続先のDB名が`tei_oapo`であることを確かめてから、二つのスキーマとロールを作り直します。外部与信と作業者は、試験のバイナリをCLIとして別プロセスで起動します。CLIを直接使う場合は次のとおりです。

```sh
CLI="go run ./tools/reference-order-assist-provider-offline/cmd/tei-order-assist-offline"
$CLI realizations -repo . -out /tmp/oapo-realizations
$CLI credit-provider -dsn "$CREDIT_DSN" -ready-file /tmp/credit.json
$CLI saga -dsn "$SERVER_DSN" -credit-url http://127.0.0.1:PORT -case CASE-1
```

## 試験が確かめること

時間に依存する判定はありません。代理の期間はサーバの業務日付で、事象の順序はDBの論理時計(`oapo.clock.seq`)で判定します。外部与信の注入は接続を閉じるだけで、応答を遅らせません。HTTPのクライアントの上限時間(60秒)は、止まった場合の安全のためだけに置いています。

| 試験 | 要件 | 確かめること |
| --- | --- | --- |
| `TestPMIX01RuleDistributionLeavesOneSiteBehind` | P-MIX-01 | 六つの成果物の照合値がすべて異なる。第1世代の三つが固定の23件で一致する。端末とサーバが第2世代、一括の見直しが第1世代のとき、39件(23件と第2世代の16件)のすべてで、判定は端末とサーバの二つだけを使い、一括の見直しを`rule-version-mismatch`で除外して、独立した期待値と一致する。負の対照では、正常の15件で結果が食い違い、うち値引きを含む7件は第1世代が拒否する。世代を偽った実行先は`artifact-digest-mismatch`で除外される。配布の完了後は三つすべてが第2世代を報告し、39件の判定は配布の途中と同じ |
| `TestPostgresPMIX02OfflineSyncConflictAndReprice` | P-MIX-02 | 端末Aが作って同期した見積を、2台がオフラインで更新する(数量と値引きを両方が、BOOKの数量を端末Bだけが)。その間にBOOKの単価を400から450へ改訂する。Aの同期後は`stale-price`で、旧単価の明細(400、版1、現在450、版2)が記録され、承認を開けない。Bの同期は数量と値引きが項目単位の競合、BOOKは適用で、送った5件の操作がすべてサーバにあり、値は文書か競合の記録のどちらかに残る(消えた更新0件)。同じ要求の再送は最初の結果を返し、見積を変えない。端末の操作は根拠の価格マスタの版1を記録する。競合を人が解決し、単価を付け直すと`valid`になり、正味3,515円で承認を開ける |
| `TestPostgresPMIX03OldGenerationTerminal` | P-MIX-03 | 第1世代の端末は、知らない`discountRateBp`と`packaging`を保存領域に残し、明細を書き戻しても`packaging`が変わらない。端末の第1世代の計算はサーバの小計と一致する。項目を落とす端末の書き戻しでも、サーバが`packaging`を保つ。負の対照では消える。範囲を第2世代だけにすると、第1世代の端末は`generation-out-of-range`(端末1、範囲2〜2)で拒否され、操作は端末に残る。第3世代を名乗る端末と、第1世代の実現で第2世代を名乗る端末も拒否される。範囲を戻すと残った操作が適用される |
| `TestPostgresPWF01ApprovalPinnedToQuoteDigest` | P-WF-01 | 1段目の承認の後に同期で数量が変わると、承認が`quote-changed`で無効になり1段目に戻る。古い照合値での承認は拒否される。代理は期間の前日と翌日に拒否され、期間内の承認に委任者が残る。役割も委任もない者は拒否される。部長の差戻しは規程どおり2段目へ戻し、2段目以降の承認だけを無効にする。与信の前の部長の承認は拒否される。最後は`all-complete`で、有効な承認はすべて現在の照合値のもの |
| `TestPostgresPWF02PolicyRevisionAndMigration` | P-WF-02 | 旧版で進めた四つの案件を残して新版を有効にする。新しい案件は新版に固定される。旧版の案件は旧版のまま完了し、判断の記録と確定への入力は旧版。対応表で、1段目の案件は`T1-manager`、3段目の案件は`T2-finance`に着地し、1段目の承認だけが引き継がれる。対応の無い2段目の案件の移行は拒否され、旧版のまま完了する。移行した案件に旧版の段で判断すると拒否される |
| `TestPostgresPTX02CreditUnknownOutcome` | P-TX-02 | 外部与信が消費の後に2回続けて応答を返さない。作業者は意図の記録、送信(不明)、同じキーでの自動の再送(不明)、照会(消費済み)の順に進む。外部与信の予約は1件、消費は1回、受けた要求は2件、枠の使用額は見積の正味と一致する。もう一度動かしても外部与信を呼ばない。負の対照(キーなし)では2回消費される |
| `TestPostgresPTX03CompensationConverges` | P-TX-03 | 六つの組合せ(消費の応答の後の停止、承認の後の確定への入力の前、戻しの送信の前の停止、戻しの応答の後の停止、戻しの応答の喪失、消費と戻しの両方での停止)で、作業者のプロセスを止めて動かし直す。途中の状態は`intermediate`に分類され、最後は承認なら`all-complete`、却下なら`all-compensated`。外部与信の予約と消費はどの組合せでも1回、戻しは却下のときだけ1回。もう一度動かしても何も変わらない。外部与信の枠の使用額は、戻していない予約の合計と一致する |
| `TestPostgresC5ThroughOfflineToCredit` | C5 | 下の14段を一つのDBで、状態を初期化せずに続けて行う |

C5の段は次のとおりです。各段は、その段が扱った見積の照合値を持つ記録として、前の記録の照合値で連鎖します(`chain.json`)。記録の識別(見積ID、規則の版、端末A・端末B・サーバ・一括の見直しの実現の照合値、WASIの実行器の照合値、規程の照合値)は全段で同じです。最後の再検証の段から後は、すべての段が同じ見積の照合値を持つことを検証し、一段だけ別の照合値にした記録が拒否されることも確かめます。

1. 2台の端末が価格マスタ(版1)を取り込む。
2. 第2世代の端末Aが、オフラインで見積を作る(端末での正味1,473円)。
3. 同期と再検証(`valid`、照合値D1)。
4. 案件をD1で開き、1段目を承認する。
5. 端末Aと第1世代の端末Bがオフラインで見積を更新する。Bは知らない項目を保存領域に残す。
6. BOOKの単価を改訂する(版2)。
7. Aの同期で見積が`stale-price`になり、照合値が変わり(D2)、1段目の承認が無効になる。
8. Bの同期で、PENの数量だけが競合し、BOOKの数量が適用され、`packaging`が残る。
9. 競合の解決と単価の付け直しで`valid`になる(照合値D3、正味3,515円)。ここから後はD3を引き継ぐ。
10. D1での承認は拒否される。
11. D3で1段目を承認し、期間外の代理を拒否し、期間内の代理で2段目を承認する。
12. 外部与信が2回応答を返さず、照会で消費済みに確定する。外部与信の記録はD3を参照する。
13. 部長が却下し、戻しの応答の後で作業者が止まる。
14. 作業者を動かし直し、戻しが1回だけ行われ、`all-compensated`と取下げの確定への入力(D3)で終わる。

## 安定性の記録

実装のコミット(`836cbc06b`)で、検証スクリプトを、作業ブランチの浅い複製から5回続けて実行しました(WSL2、Go 1.26.9、Node.js v20.20.2、PostgreSQL 16.15)。5回とも全14件がPASSし、skipと失敗は0件でした。試験の所要時間は56〜78秒でした。観測値は5回とも同じでした。

- P-MIX-01: 負の対照で結果が食い違った件数15、うち受理と拒否が分かれた件数7。
- P-TX-02: 外部与信の予約1件、受けた消費の要求2件。
- C5: 記録14段、外部与信の予約1件、戻し1回、`all-compensated`。

この5回は同じ機械の上の実行で、別の機械や負荷の高い状態での安定性は確かめていません。時間に依存する判定がないため、壁時計の跳びは判定に影響しない設計ですが、跳びが起きた回を特定して確かめたわけではありません。

## 基盤の不足

このサンプルで、基盤にないためサンプル側で作ったものです。4.5節の「基盤への改善圧力と現状」に対応します。

- P-MIX-01、P-MIX-03: 規則の実現の版と世代を実行先ごとに宣言し、照合する手段がありません。`Distribution`、実行先ごとの除外の理由、受け付ける端末の世代の範囲と実現の照合値の登録は、サンプル固有です。第1世代の実現は規則の版を自分で報告せず、版は運搬の識別から補っています。成果物の照合値は起動の直前に読み直しますが、読取りと起動の間の競合は残ります。
- P-MIX-02: 操作単位の同期、項目の版、項目単位の競合、同期時の再検証を宣言する手段がありません。項目の経路と版、競合の記録、再検証の記録は、サンプル固有です。
- P-MIX-03: 項目を導入した世代と、壊さない変更・壊す変更の分類を、形式から機械的に導く手段がありません。項目の世代は`document.go`に直接書いています。
- P-WF-01、P-WF-02: 承認対象の照合値への固定、代理の期間、差戻しの範囲、規程の版の固定と移行の対応表を宣言する手段がありません。規程と対応表の形式はサンプル固有の未受理の候補です。
- P-TX-02、P-TX-03: 外部の提供元への冪等キー、結果不明、照会、補償を、提供元の契約として宣言する手段がありません。キーの作り方、送り直しの回数、照会、作業者の状態は、サンプル固有です。外部与信へ要求を送ることと、その答えを受注側のDBへ記録することは原子的でなく、その間の停止はキーと照会で収束させています。
- 通しの記録: 段ごとの記録の連鎖(`chain.go`)はサンプル固有で、工程1〜6の記録とは連鎖していません。

## 範囲外

- 工程1〜6との接続。工程5の世代交換が渡す「世代つきの見積の実現」は受け取らず、このサンプルが同じソースから構築した成果物を使います。
- 受注の確定サービスへの接続。工程8は確定への入力(`oapo.handoff`)までです。
- 実際の営業端末、その保存領域の暗号化とバックアップ、端末の認証。端末は試験のプロセスの中の模擬で、ネットワークの切断は「同期を呼ばない」ことで表します。
- 実際の外部与信、その契約、別の機械での運用。外部与信の模擬は同じ機械の別プロセスで、同じPostgreSQLの別スキーマを使います。
- 承認者の認証と権限の発行元。主体と役割はサンプルの表にあります。
- 同期の後に与信を消費済みの案件の見積が変わる場合の、戻しと再消費。部長の段の承認は、消費した与信の照合値と案件の照合値が一致するときだけ受け付けますが、照合値が変わった後の戻しは作業者が自動では行いません。
- 承認規程の対応表の内容の妥当性。対応表は試験用に置いた例で、`S2-sales-head`を対応させないこと、`S3-director`を`T2-finance`に着地させることは、業務の判断ではありません。

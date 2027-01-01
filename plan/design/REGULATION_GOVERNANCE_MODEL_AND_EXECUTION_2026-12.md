# 規程ガバナンスのTEIモデルと実行方式（設計・参照実装）

- 状態：**設計と参照実装が動く（製品未採用）。** `examples/regulation-governance` の
  意味モデルと `tools/reference-regulation-governance` の read-only参照実装が対象で、
  実PostgreSQL・実承認権限・製品CLI・Studioは未接続です。
- 文書の役割：組織規程・業務方針・内部統制・適用範囲・期限付き例外・承認をTEIで
  どうモデル化し、規程変更の影響分析・事前検証・承認と失効の管理をどう実行するかの
  設計本文。IssueやADRの代わりにはなりません。
- 正本との関係：意味の正本は `*.tei.md` の規則と決定表、モデルの検査は製品の
  `tei validate`、既存の変更影響・事前検証・承認のOwnerは既存文書とIssueです。
  この文書はそれらを置き換えず、規程側の意味モデルから同じ問いへ入る方式を述べます。

## 1. 用語と意味モデル

| 用語 | モデル上の記録 | 意味 |
| --- | --- | --- |
| 組織規程 | `governance.regulation` | 版・有効期間を持つ文書。条項の集合ではない |
| 条項 | `governance.clause` | 一つの義務。対象種別（operation/data 等）・対象参照・組織を持つ |
| 業務方針 | `governance.policy` | 条項を業務の言い方で述べる |
| 内部統制 | `governance.control` | 方針に必要な証拠（`evidenceClass`）と承認roleを与える |
| 適用範囲 | `governance.scope` | 対象種別・対象参照・組織・有効期間を持つ宣言 |
| 期限付き例外 | `governance.exception` | 条項・範囲・期間・承認・失効を持つ。終了日は必須 |
| 承認 | `governance.approval` | 承認者・承認role・承認日・失効日 |
| 影響の宣言 | `governance.binding` | 一つの条項が届くTEIのsubjectとConsumer |

**モデルは「どの記録がどの条項に掛かるか」を二箇所に分けます。** 条項は自分が
対象とする種別・参照・組織を述べ、`binding` はその条項が及ぶTEIのsubjectと
Consumerを述べます。条項の適用は前者だけで決まり、影響分析は後者だけを辿ります。
一つの宣言に二つの意味を同居させると、影響の探索が「適用範囲」を読むのか
「変更の到達先」を読むのか分からなくなります。

Dataと属性は [`examples/regulation-governance/semantic/governance/regulations.tei`](../../examples/regulation-governance/semantic/governance/regulations.tei)
にあります。例外の成立を承認の成立と同じ取引に結ぶ `effect-rule` も同じファイルで
宣言しますが、この参照実装はその実行経路を接続していません。

## 2. 期限付き例外の意味

例外の被覆は、三つの事実から決まります。

| 事実 | true になる条件 | 不明になる条件 |
| --- | --- | --- |
| 承認済み | 承認日・承認者・承認roleがあり、失効日が `asOf` より後で、職務分掌が成立 | 承認roleが無い |
| 期間内 | `validFrom <= asOf <= validTo`（終了日を含む） | 開始日または終了日が無い |
| 範囲一致 | 例外の `scopeRef` と記録の `scopeRef` が等しい | どちらかが空 |

決定表 `governance.exception_coverage` は、三つがすべてtrueのときだけ
`exception-covers` を返し、それ以外は `control-required` を返します。**期限切れの
例外は「覆う」ではありません。** 承認が失効した例外、範囲が違う例外、承認されて
いない例外も同じく `control-required` です。

**不明を「義務が残る」とも「覆う」とも読みません。** 三つの事実のどれかが読めない
とき、参照実装は決定表を当てずに `undecided` を返します。期限の無い例外は
`valid_to_is_stated` 規則に反する記録なので、その期間を「開いたまま」とも読みません。
これは「不明なら拒否」でも「不明なら許可」でもなく、**判定を保留して記録の不足を
名指す**という第三の答えです。

職務分掌（申請者と承認者が別人）と、承認roleが統制のroleと一致することは、記録の
形の規則（`governance.exception.requester_differs_from_approver`）と、参照実装が
読む統制roleの両方で扱います。規則の正本はモデル、承認roleの値の正本は例外の記録、要求roleの
値の正本は統制です（`governance.exception.approver_role_is_the_required_role`）。

## 3. 実行方式：Readerが事実を読み、モデルが判断する

実行は三層に分かれます。**この分離が、判定規則を参照実装へ複製しないための要です。**

1. **Reader（参照実装）** — 記録から日付の比較・範囲の一致・承認の現在性を読み、
   true/false/unknown の事実にする。事実の出所（record ID・日付）を残す。
2. **モデル（決定表）** — 事実の組み合わせから、適用するか・例外が覆うか・変更種別に
   何を確かめ直すかを決める。`tei decide` と同じ決定表を、同じ推論で当てる。
3. **Consumer** — 決定表の答え、行番号、条件ごとの一致理由を読む。答えは許可でも
   保存でもない。

参照実装は `workspace.Load` と `workspace.ApplyDecisionTable` を使い、製品の
Loader・決定表推論を再利用します。独自の表の解析・推論は持ちません。事実の導出は
Reader側にあり、どの行が答えたかは決定表の答えとして残ります。

**実DBの行では、事実の準備を Workspace の Contract Query が行います。**
`examples/regulation-governance` の header-detail の Contract Query SQL が、
評価時点・対象・組織の入力から4個の真偽値（`exception_scope_matches`・
`subject_kind_matches`・`org_unit_matches`・`regulation_in_period`）を導き、Data の項目として返します。
承認と期間の事実（`exception_granted`・`exception_in_period`）はSQLでは計算しません。
製品の `tei view -environment` が、行の値（日付・申請者・承認者・承認role・統制の要求role・
評価時点）に、決定表の `derives` が名指す規則を当てて導きます。`tei decide -record` と同じ規則です。

| 事実 | 値を持つもの | 判定を持つもの | 値が無いとき |
| --- | --- | --- | --- |
| 承認の成立 | 例外の行、統制の要求role、入力の評価時点 | モデルの規則10本 | 既知の不成立があれば不成立。無ければ `undecided` |
| 期間の内外 | 例外の行、入力の評価時点 | モデルの規則2本 | 同上 |
| 範囲・種別・組織・規程の期間 | 例外・条項・規程の行と入力 | Contract QueryのSQL | `undecided` |

統制の候補が0件なら要求roleは無く `undecided`、複数なら読み取りを拒否します（#8412、2026-12-16の判断）。
開始日の無い例外は、承認が開始より前かを決められないので、承認の事実は `undecided` です。
以前のSQLはこれを不成立としていました。
**SQLは事実を読むだけで、義務が掛かるか・例外が覆うかを決めません。** 読めない
事実はNULLとして返り、決定表は `undecided` を返します（falseへ丸めない）。
受入は `cmd/tei/regulation_governance_pg_test.go` が持ち、DDLは
`tei desired-schema`、Seedは
[`testdata/regulation-governance/seed.sql`](../../testdata/regulation-governance/seed.sql)
を使い、行別規則と2つの決定表の答えを独立Expectedと照合します。実測は版が違う2系統です:
ローカル受入は 2026-12-09、使い捨てPostgreSQL（**17.12**）で **PASS**。CI受入は workflow
[`.github/workflows/tei-regulation-governance-postgres-ci.yml`](../../.github/workflows/tei-regulation-governance-postgres-ci.yml)
が **`postgres:16` サービス**で実行され、PR #8054 のRunで
`--- PASS: TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI`（2.93s、
SKIPなし）を観測しました。

製品のCLIだけで確かめられる範囲は次のとおりです。

| 問い | 入口 | 2026-12-09の実測 |
| --- | --- | --- |
| モデルが読めるか | `tei validate` | `ok` と3件の `DECISION_UNPROVED` |
| どの決定があるか | `tei decisions` | 三つの決定表と入力・行 |
| 一枚の記録に当たるか | `tei decide` | 期間外の例外は row 3 `"control-required"`、有効なら row 1 `"exception-covers"` |
| 実DBの行に当たるか | `tei view -environment` | 例外14件の行別規則と2決定の行・答えを独立Expectedと照合（ローカルPASS） |

## 4. 規程変更の影響分析

影響は `binding` の宣言だけを辿ります。同じ名前・同じ接頭辞・値が一致するだけの
対象を依存とみなしません。

| 変更の種別 | モデルの決定表が返す次動作 |
| --- | --- |
| 条項の文言 | `reverify-consumers-and-examples` |
| 条項の対象範囲 | `reverify-applicability-decisions` |
| 規程の有効期間 | `reverify-temporal-cases` |
| 例外の期間 | `reverify-exception-coverage` |
| 承認の失効 | `require-current-approval` |

分析結果は、変更件数・影響binding・未解決target・未解決Consumer・時点の反転
（temporal flip）・次動作を分けて返します。**参照先が解決できないものは `unknown`
であり「影響なし」ではありません。** Consumerが宣言されていない場合も `unknown`
です。未知の `changeKind` は決定表が答えないので、その意味を推測せず unanswered
として警告します。

### 共通の変更packet（#8019）

変更の同一性と、二つの読み手の面を一つのpacketに置きます。二つの影響語彙を作らない
ため、両ツールが同じファイル（
[`testdata/regulation-governance/shared-change-packet.json`](../../testdata/regulation-governance/shared-change-packet.json)）
を読みます。

| 面 | キー | 読み手 |
| --- | --- | --- |
| 変更の同一性 | `changeId`・`changes[].changeId`・`regulationId`・`fromVersion`・`toVersion` | 両方 |
| 規程側 | `changes[].changeKind`・`clauseId`・`fromPeriod`・`toPeriod` | `tools/reference-regulation-governance` の影響分析 |
| 保証側 | `changes[].changeId`・`subject`・`aspects` | `tools/reference-change-assurance` のcase/claim |

- 規程側は自分の面だけを読み、保証側の語（`subject`・`aspects`）を
  `changeKind` として解釈しません。逆に保証側は `changeKind` を保証の分類として
  読みません。**同じ変更に二つのidを振らない**ことが接続の条件です。
- このpacketは変更の記述であって、影響の結論でも保証の合格でもありません。
  `tools/reference-regulation-governance` の答えは判断であり、変更の受理・適用の
  許可ではありません。`tools/reference-change-assurance` のclaim/receiptは
  このpacketから生成されません（別の受入が所有）。
- 受入: 規程側 `TestImpactReadsTheSharedChangePacket` が、報告の `changeId` が
  packetのidと一致し、保証側の語が報告に現れないことを照合する。保証側
  `TestSharedChangePacketCarriesTheAssuranceFacet` が、同じファイルの各変更に
  `subject` と `aspects` があることを照合する。

### 両側の答えの比べ方（#8019、2026-12-30のOwner判断）

同じpacketを両側で評価し、**答えが同じであることは求めず、変更の項目ごとに、
手で書いた期待どおりの分類になることを確かめます。** 保証側の `changeIds` は、主張に
影響する項目と、主張が確かめていない側面を変えた項目を示します。依存の全体が
分からない場合と、受領記録の不足だけで `recheck` になった場合は、項目が答えを
決めていないので出ません。

次の表の「影響あり」は、答えが `recheck` で、その項目が `changeIds` にあることです。

| 分類 | 条件 | 例 |
| --- | --- | --- |
| (a) 両側で再確認 | bindingの対象とConsumerが解決し、保証側が影響あり | 条項の文言と `BIND-01` |
| (b) 分からないまま残す | 規程側で対象、Consumer、条項、変更の種別のどれかが解決しない。または保証側が `unresolved` | Consumerの宣言が無い `BIND-02`、対象が未宣言の `BIND-03` |
| (c) 保証側だけが影響あり | 条項と種別は解決したが、届くbindingが無い | 条項の対象範囲を変えたが、bindingの宣言が無い |
| (d) 比べない | 判定に使う入力が違う | 期間の内外の変化。保証側には期間も評価日も渡らない |

- (b)は、Issueの元の定義（規程側だけが分からない）より広く取っています。保証側の
  `unresolved` も分からないまま残す、というOwner判断（2026-12-12）に合わせました。
- bindingが届くのに、保証側の答えがその項目と関係しない場合（`reuse-candidate` など）は、
  どの分類にも入れません。bindingの対象が未解決でも同じです。保証側の依存の宣言が
  足りないのか、規則の差なのかをOwnerが決めます。
- どちらの側にも手がかりが無い場合（届くbindingが無く、保証側も影響ありでない）は、
  影響なしとせず(b)に置きます。
- 分類は比較の結果だけに使います。どちらのツールの出力にも加えません。
- 件数0や `reuse-candidate` は「影響なし」の証明ではありません。期間の終わりを
  延ばすだけの変更は、評価日が両方の期間に入る間は、内外の変化が0件です。読めない
  期間も0件で、警告にだけ出ます（始まりの日が無ければ `TEMPORAL_PERIOD_UNKNOWN`、
  書式の誤りは書式の警告）。どの場合も `reverify-temporal-cases` は残ります。
- 受入：`tools/reference-change-assurance` の
  `TestBothToolsAnswerTheSharedChangeItemByItem` と `TestNoTemporalFlipIsNotNoImpact`。
  保証側の主張（claim）は試験用に手で書いたもので、実際のWorkspaceの差分からは
  作っていません。

有効期間の変更は、`asOf` で期間内/期間外が変わる記録を列挙します。この例では
条項 `CLAUSE-SALES-3.2` の9件が in-period から out-of-period へ変わります。文言が
変わっていなくても、時点の答えが変わる変更を見落とさないためです。

## 5. 事前検証

事前検証は、適用前に次を読み取り専用で確かめます。**どれも「承認」ではありません。**

| 層 | 検査 | 拒否の例 |
| --- | --- | --- |
| モデル | 製品の `operations.ValidateWorkspace` | 構文・参照・規則例の不整合 |
| モデルの契約 | 三つの決定表と8つの規則が宣言されているか | 決定表が無い |
| 変更の形 | 版が進む・日付が読める・期間が順序を持つ | 版が同じ、期間の逆転 |
| 時点 | 適用日が `asOf` より前か（遡及変更） | 遡及する変更はOwner判断へ戻す |
| 記録の形 | 例外の終了日・承認日時・期間の順序・職務分掌・規程期間内か | 終了日の無い例外 |
| 承認 | 変更を承認する現在のrecordがあるか。roleの一致・別人・失効 | 承認recordが無い |
| 宣言の解決 | bindingのtargetとconsumerがモデルに存在するか | 未解決targetは `unknown` |

判定は `deny`・`undecided`・`pass` の三値です。`deny` が一つでもあれば `deny`、
拒否が無く不明があれば `undecided`、どちらも無ければ `pass` です。レポートは
`isApproval` を常に `false` とし、通った検査を名指すだけにします。

`DECISION_UNPROVED` は `advisory` として報告し、`deny` にはしません。三つの表が
数値入力を持たないため範囲を証明できないという意味で、モデルの欠陥ではありません。

## 6. 承認と失効の管理

状態は記録から導出し、記録に `status` を書きません。例外の状態は `active`・
`expired`・`revoked`・`unapproved`・`future`・`undecided` です。

| 操作 | ガード | 拒否コード |
| --- | --- | --- |
| 例外の付与 | 範囲・期間の終了日・承認roleの一致・申請者と承認者の違い | `EXCEPTION_UNBOUNDED`・`SOD_VIOLATION`・`APPROVER_ROLE_MISMATCH` |
| 失効 | 承認日より前の失効を拒む。失効は置換しない | `REVOCATION_BEFORE_APPROVAL`・`ALREADY_REVOKED_ON` |
| 期間の延長 | 新しい承認を伴う新しい例外として付与する | `EXTENSION_REQUIRES_NEW_APPROVAL` |
| 期限切れ | 記録から導出する。記録を書かない | `EXPIRY_DERIVED`（変更なし） |
| 再送 | 同じ操作ID・同じ内容は変更なし、異なる内容は拒否 | `REPLAY_IDENTICAL`・`REPLAY_CONFLICT` |

失効は例外の承認recordも同じ日に失効させます。例外だけを失効させ、承認が現在の
まま残る状態を作らないためです。承認の権限・署名・実Hostの認可はこの層の外に
あり、既存のOwnerが所有します。

**認可の境界は一つにします。** 例外・承認の付与/失効をEffect境界へ接続するとき、
認可は既存の `command.Authorizer`・Permission Precondition・Hostの現在Grantが行い、
横断関心基盤のauthorization Guardを重ねません（#8018）。期限付き例外・世代付きの
管理主体が変わった場合の現在Grant失効の判定も、このモデルでは行いません。参照実装の
`lifecycle` は `writes=false` の試算であり、Authorityではありません。

### 6.1 Effect境界への接続方針（S1実装済み・監査/通知は未接続）

例外・承認の付与/失効をEffectとして実行する場合の境界を、次のように定めます。
**書込み経路（要求・認可・業務ガード・Effect・結果不明）と、after-effectの監査・
通知（S4、PR #8001統合後）は実装済みです。実承認role・現在Grantの解決（S6）は
未接続です。**

| 段階 | 決めること | 担当 |
| --- | --- | --- |
| 要求 | 申請者・対象例外・条項・範囲・期間・operation identityを一つの要求にする | 業務のCommand/Operation |
| 認可 | 既存 `command.Authorizer` とHostの現在Grantで判断する。横断関心のauthorization Guardは重ねない | 既存の認可Owner |
| 業務ガード | 期間の終了日・承認role・職務分掌・失効順序を、モデルの規則と同じ意味で拒否する | このモデルのガード |
| Effect | 例外recordと承認recordを同一取引で作り、失効は両方を同じ日に失効させる | 既存effect-commit |
| 監査 | 決定表の行・答え・読んだ事実の**開示済み投影**だけを監査イベントへ渡す。生record・秘密・大容量本文を渡さない | 既存の監査concern |
| 結果不明 | 同一operation identityの結果照会を先に行い、自動再送しない | 既存の実行境界 |

拒否は三種を混ぜません。(a) **認可拒否**（権限がない・現在Grant失効・主体不明）、
(b) **業務拒否**（期限切れ・失効・職務分掌違反・範囲不一致・承認role不一致）、
(c) **不明**（読めない・結果不明）。拒否理由・再試行方針・効果不明マーカーは
既存 `failure` 契約に載せ、未知エラーを業務拒否へ読み替えません。`exception-covers`
は判断であり実行許可ではないため、認可の代用にしません。

| 残作業（#8018） | 受入 |
| --- | --- |
| Authorizer拒否時にEffect未実行 | Spyまたは合成Authorizerで、例外も承認も書かれないことを観測 |
| 例外と承認の同一取引 | 途中失敗・補償失敗の負例で、片方だけ残らないことを区別 |
| 失効の連動と再送 | 例外と承認が同じ日に失効し、A→B→A・異なる日への再失効を拒否 |
| 監査の投影 | 決定根拠（table・row・answer・facts）だけが入り、秘密・生recordが入らない |
| 二重Authority | concern authorizationと既存Authorizerを同時に置かないことを検査 |

**実装した受入（#8018のS1・S3・S5）**: `examples/regulation-governance` に
`command` Pattern（付与・失効）と2つの効果規則を足し、
`tools/reference-regulation-governance/effect_pg_test.go` が、使い捨てPostgreSQLの
fixtureスキーマで、製品の `command.Invoker` と effect-commit 境界
（`internal/security/effectcommit` のPostgreSQL Provider＋Ownerルーチン）を通して
付与・失効を実行します。9サブテストが、認可拒否（例外0行・承認0行・版0）、
期限の順序・職務分掌・範囲の不一致・失効済みの再失効・失効後の再付与の
業務拒否、付与の成功（例外1行と承認1行）、同じOperationIDの再送（1記録1行）、
失効（例外と承認に同じ取消日）を独立Expectedと照合しました。ローカル受入は
2026-12-09の使い捨てPostgreSQL（**17.12**）で **PASS**。CI受入は
`tei-regulation-governance-postgres-ci.yml` が **`postgres:16` サービス**で実行し
（Run `48285293302`）、SKIPを拒否します。

**正直な限界**: 製品の `Invoker` は、境界のAuthorizerの拒否を `COMMAND_UNAUTHORIZED`、
effect-commitの拒否を `COMMAND_BUSINESS_DENIED` と答えます。参照実行はその原因を読みます。
製品全体の拒否分類は #8018 の残作業です。また effect-commit の `StatusDenied` は
Authority失効とOwnerの業務拒否を区別しない既存契約のため、この受入は認可拒否を
command境界のAuthorizerで観測しています。

## 7. 検証と根拠

実行した検証は、参照実装の
[README](../../tools/reference-regulation-governance/README.md#検証したこと) に
コマンドと結果を残しています。要点は次のとおりです。

- `go test ./tools/reference-regulation-governance/...` が `ok`。12件の評価期待、
  影響の件数と未解決target、事前検証の拒否コード、lifecycle の遷移、パケットの
  拒否、決定表の契約違反の負例を含む。
- `tei validate -workspace examples/regulation-governance` が `ok` と3件の
  `DECISION_UNPROVED`。規則の例（期限の有無、期間の順序、職務分掌、承認日時）は
  製品のValidatorが照合済み。
- `tei decide` で、期間外の例外が `control-required`、有効な例外が
  `exception-covers` を返すことを実測。
- 参照実装の evaluate は covered 1・control 7・not-applicable 3・undecided 1、
  impact は affected bindings 3・unresolved target 1・temporal flips 9、preflight は
  `deny`（`APPROVAL_REQUIRED`・`EXCEPTION_UNBOUNDED`・`SOD_VIOLATION`）、
  lifecycle は applied 2・unchanged 3・denied 4 を実測。
- **実PostgreSQLの行に対する受入**（#8017。このブランチで追加）:
  `TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI` が、使い捨てPostgreSQL
  に `tei desired-schema` のDDLとSeedを適用し、`tei view -environment` で
  `REG-SALES-01` の例外14件を読む。行別の7つの規則の答え（不成立2・`undecided`2を含む）と、
  `governance.regulation_applies`・`governance.exception_coverage` の行・答えを
  独立Expectedと照合した。ローカル受入は 2026-12-09、使い捨てPostgreSQL（**17.12**）で
  **PASS**。CI受入は workflow
  [`.github/workflows/tei-regulation-governance-postgres-ci.yml`](../../.github/workflows/tei-regulation-governance-postgres-ci.yml)
  が **`postgres:16` サービス**で実行され、PR #8054 のRunで
  `--- PASS: TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI`（2.93s、
  SKIPなし）を観測した。あわせて `repository-health` と `regulation-governance` も
  同じRunで **PASS** した。上の「7つ」は当時の実測である。いまの行別の規則は10本で、
  承認roleの2本（記載がある、統制の要求roleと一致する）を含む。
- **実PostgreSQLへの書込み受入**（#8018のS1・S3・S5。このブランチで追加）:
  `TestRegulationGovernanceEffectAgainstRealPostgres` が、fixtureスキーマの
  effect-commit境界とOwnerルーチンを通して例外の付与・失効を実行し、9サブテスト
  （認可拒否・4種の業務拒否・付与の成功・再送・失効の連動・失効済みの再失効・
  失効後の再付与）を独立Expectedと照合しました。ローカル受入は 2026-12-09、使い捨て
  PostgreSQL（**17.12**）で **PASS**。CI受入は同じworkflowが **`postgres:16` サービス**
  でSKIPを拒否して実行する。
- **監査・通知の接続**（#8018のS4。PR #8001統合後）:
  `TestRegulationGovernanceConcernAuditAfterEffect` が、既存 `command.Invoker` の外側に
  after-effectの監査・通知計画を適用した。付与の成功では監査record（操作の同一性と
  件数のみ）とoutbox意図（`not-attempted`）が残り、業務拒否ではobserverが
  `not-reached`で通知0件。監査journalに申請者・承認者・日付の値が入らないことを
  照合しました（**件数・内容の照合先はconcern journalファイルであり、監査の独立した
  DB観測ではない**）。ローカル受入は 2026-12-09の使い捨てPostgreSQL（**17.12**）で
  **PASS**。CI受入は同じworkflowが **`postgres:16` サービス**で実行する
  （Run `48310631771`）。
  計画にauthorizationの貢献は宣言しない（command境界が唯一の認可判断）。

### 検証していないこと

- **実運用スキーマ・実Ownerルーチンでの書込み。** 実DBへの書込みはfixture
  スキーマ（境界表とOwnerルーチンをテストが置く）で行う。実運用のスキーマ・
  権限分離・Ownerルーチンには接続していない。
- **製品CLIの書込み入口。** 書込み経路は**製品の機構**（`command.Invoker`・
  effect-commit境界・`internal/concern`）を**参照実行から**使うものであり、
  `tei` コマンド面からの書込み入口は無い（#8018の残作業。読み取りの入口
  `tei view -environment`・`tei decide` とは区別する）。
- **実承認権限・実署名・実Hostの認可。** `approverRole` は記録の文字で、
  組織図・権限ストア・署名から解決していない。`Approval` record の署名も検証しない。
- **実運用の認可・配送・Consumer・記録の真正性。** 実運用の認可判断、通知の実配送・
  ACK・再送、bindingのConsumerの実在・現在の開示、監査記録の真正性・最新性・
  改ざん検出は保証しない。監査はconcern journalへの追記であり、証拠であって意味では
  ない。
- **参照実装自身の規則実行。** preflightが読む記録の形は、モデルの規則が述べる制約を
  参照実装が記録へ読み直したもの。実DBの受入では行別規則を製品の
  `tei view -environment` が評価するが、参照実装は `governance.rule` を実データへ
  当てる経路を使っていない。
- **製品CLI・Studio・Web・MCP。** 新しいサブコマンド・画面・APIは無い。
- **Consumerの実在・到達性・現在の開示。** bindingの宣言との照合まで。

## 8. 残作業と既存Owner

| 残作業 | 次の最小の一歩 |
| --- | --- |
| 実DBの記録に対する適用範囲・例外被覆 | **このブランチで実装**。Workspaceのdatabase/persistence/relation-storage/contract/query-realization/application/environmentと、`cmd/tei` の実DB試験・CI workflowを足した。PR #8054 のCIで実DB試験・`repository-health`・`regulation-governance` のPASSを観測（#8017） |
| 承認roleの実在 | 組織・所属・時点の契約（#2386）と承認のOwnerへ、roleの解決を返す。参照実装はroleを推測しない |
| Effect境界の認可・失効管理 | **S1・S3・S5・S4を実装**。付与・失効のcommand宣言と2つの効果規則、`command.Invoker`＋effect-commit境界を通る実DB受入（9サブテスト）、after-effectの監査・通知（PR #8001統合後）。残りはS6（実承認role・現在Grant、#2386統合後）と、製品`Invoker`の拒否分類（`COMMAND_EXECUTION_FAILED`へ包む既存契約）とeffect-commitの`StatusDenied`の区別（#8018） |
| 変更影響の既存基盤との接続 | [`reference-change-assurance`](../../tools/reference-change-assurance/README.md) の変更packetと、ここのbinding宣言を同じ変更IDで照合する。合成のpacketでは4節の試験で照合済み。残りは、実際のWorkspaceの差分から保証側の入力を作ること（#8019） |
| 製品CLIの入口 | 適用範囲・例外被覆・変更影響・事前検証を、既存の封筒・失敗コード・help・`authorityLimits` で問える入口を決める（#8020） |
| 参照実装自身の規則実行 | 実DBの受入は製品の `tei view -environment` が行別規則を評価する。参照実装も同じ分離で `internal/semantic/validationeval` の経路へ接続するかをOwnerと決める |
| 真偽値決定表の範囲証明 | 真偽値の全組み合わせを書いた表が `DECISION_UNPROVED` のままになる。真偽値の有限domainを証明するか、証明できないことを文書で限定するかをOwnerが決める（#8025） |
| browse Patternでの決定表 | browse の `tei view` は規則を答えるが決定表を当てない（#8052）。当てるか、文書で限定するかをOwnerが決める |
| 時点の反転の受入 | 独立した時点Fixtureで、A→B→A・境界日・終了日を含む負例を足す。終了日を延ばす変更の境界は4節の試験にある。残りは、独立したFixture、開始日の境界、終了日の短縮、A→B→A（#8019） |

この参照実装は、新しいRule Engine・承認台帳・影響分析基盤・DB Storeを作りません。
適用範囲と例外の判断はTEIの決定表、モデルの検査は製品のValidator、変更影響と
事前検証と承認の既存候補は
[`reference-purpose-preflight`](../../tools/reference-purpose-preflight/README.md) と
[`reference-order-assist-provider-offline`](../../tools/reference-order-assist-provider-offline/README.md)
が所有します。規程の意味モデルから同じ問いを読める入口を足すだけです。

## 9. 関連文書

- モデルと実行の入口：[`examples/regulation-governance/README.md`](../../examples/regulation-governance/README.md)
- 実DB受入のSeedと期待：[`testdata/regulation-governance/README.md`](../../testdata/regulation-governance/README.md)
- 実DB受入のCI：[`.github/workflows/tei-regulation-governance-postgres-ci.yml`](../../.github/workflows/tei-regulation-governance-postgres-ci.yml)
- 参照実装：[`tools/reference-regulation-governance/README.md`](../../tools/reference-regulation-governance/README.md)
- 決定表の書き方：[`docs/decision-table-authoring.md`](../../docs/decision-table-authoring.md)
- 決定表の設計記録：[`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md`](BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md)
- 変更影響：[`reference-change-assurance`](../../tools/reference-change-assurance/README.md)
- 操作の事前検証：[`reference-purpose-preflight`](../../tools/reference-purpose-preflight/README.md)
- 承認・代理・職務分掌：[`reference-order-assist-provider-offline`](../../tools/reference-order-assist-provider-offline/README.md)
- 組織・所属・時点の契約：[#2386](https://github.com/hat47x/tei-platform/issues/2386)
- 後続の受入と接続：[#8017](https://github.com/hat47x/tei-platform/issues/8017)（実DB行の判定）、
  [#8018](https://github.com/hat47x/tei-platform/issues/8018)（Effect境界の認可・失効）、
  [#8019](https://github.com/hat47x/tei-platform/issues/8019)（change-assuranceとの接続）、
  [#8020](https://github.com/hat47x/tei-platform/issues/8020)（製品CLIの入口）

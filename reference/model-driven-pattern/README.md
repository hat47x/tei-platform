# モデル駆動パターンの三経路（`model-driven-pattern`）

- 状態: **参照実装**。製品機能ではなく、#1127 の三経路を同じ操作契約で一件ずつ検収するための作業領域です。製品Runtimeや標準画面生成器ではありません。
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)
- 仕様（保証範囲と限界）: [モデル駆動パターンの保証境界 2026-11](../../plan/design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)
- 背景の設計: [標準CRUDの導出](../../plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)、[操作面の導出](../../plan/design/OPERATION_SURFACE_DESIGN_2026-11.md)
- 旧製品の観測対象は非公開の資料庫にある参照実装です。この文書へ内容も所在も複製せず、対応関係だけを書きます（[文書品質 §11.1](../../docs/documentation-quality.md#111-非公開資料を指すときの書き方)）。

## 何を実証するか

同じ操作契約（型付き入力と出力、業務キー、規則、更新範囲、確定結果）を、三つの異なる後端経路で扱います。

| 例 | 後端 | 何を標準定義から得るか | 何を手書きへ委ねるか |
| --- | --- | --- | --- |
| 1. 標準マスター保守 | 標準定義からの生成 | 一覧・参照・登録・期待状態更新の操作、入力属性、業務キー、規則、SQL（Persistence Mappingから） | なし（adapterは生成SQLを呼ぶだけ） |
| 2. SQL順位計算＋標準更新 | Native SQL | 順位の読み（Contract Query・SQL realization）、その後の標準更新 | 順位を表す窓関数SQL |
| 3. 手書き処理の接続 | 手書きコード | 型付き入力、結末語彙、権限・確定記録・確定順序（effectcommit Runner） | 業務本体（DB所有者が設置するルーチン） |
| 4. ヘッダ＋明細の一括保存 | 手書きコード（複数階層） | 型付き入力（ヘッダ項目＋明細行の配列）、業務キー、規則、ヘッダの期待状態、結末語彙 | 明細の差し替えと同一トランザクションの境界（導出は Data ごとの create/update しか作らない） |

Rmenuとの対応（非公開の旧製品の観測による。名前・所在は書かない）：

- 標準マスター保守: 旧製品では単票・一覧ごとにSQLを生成し、項目検証を宣言から適用する。TEI側は`data`/`persist`/`candidate-key`/`validation`から同じ操作を導出する。
- 順位計算: 旧製品は総件数と明細の二問い合わせ、`ORDER BY`の文字列、`?`の位置依存置換で組み立てる。TEI側はContract QueryのSQL realizationとして明示し、型付き結果対応を宣言する。**同じSQLでも、被覆の判定は別問題**（下の限界）。
- 手書き処理: 旧製品はパラメータ行を挿入した後に外部プロセスを起動し、トランザクション境界が無い。TEI側は効果・確定記録・確定順序を`effectcommit.Runner`の同一トランザクションへ置く。
- 複数階層の保存: 旧製品は入力recordが複数行なら**1行ごとにSQLを1文生成して実行**し、全体のコミット/ロールバックはモデル呼出しの単位で行う。TEI側はヘッダ＋明細を1能力・1トランザクションとして宣言し、明細の差し替えと規則違反時の全ロールバックを観測した（例4）。
- 値の埋め込み: 旧製品は`?`を文字列連結で置換し、空文字と nil をどちらも `NULL` に落とす。TEI側はtyped値の束縛で区別し、この差は仕様のU項目として残す。

## 宣言の構成

```text
reference/model-driven-pattern/workspace/
├─ tei.workspace.yaml
├─ semantic/school/student.tei        # Class・Student・Notification、candidate-key、規則、三つの能力
├─ applications/roster/
│  ├─ application.tei                 # requires contract school_core.student ^1
│  ├─ patterns/ranked-students.tei     # browse
│  ├─ patterns/class-roster.tei        # header-detail（relation school.class.students）
│  ├─ queries/ranked_by_class.tei(.sql)  # Application Query（Native SQL）
│  └─ realizations/                   # register/save/notify の custom go、header-detail binding
├─ databases/school-core/
│  ├─ contracts/student.tei           # read/write/query ranked_by_class（one・zero-or-one・many）
│  ├─ persistence/{student,class,notification}.tei
│  └─ query-realizations/student-ranked-by-class.tei(.sql)  # 窓関数RANKをORDER BYに使い、結果は保存列だけを返す
└─ environments/development/          # database-instance school_core.dev、executor binding
```

`validation`は`positive`（score）一つだけを宣言しています。規則の判定は行の読みと一緒に返り、拒否は実行エラーではなく業務結果です。

## 実行

```sh
go run ./cmd/tei validate -workspace reference/model-driven-pattern/workspace
go run ./cmd/tei operations -workspace reference/model-driven-pattern/workspace -application roster
go run ./cmd/tei operation-contract -workspace reference/model-driven-pattern/workspace \
  -application roster -operation roster.update.school.student
go run ./cmd/tei desired-schema -workspace reference/model-driven-pattern/workspace -database school_core -provider postgres -format sql
```

`operation-form` は**操作一件の画面の材料**を返します（`-format json` または `html`）。項目の表示名・入力種別・必須・業務キー・確定結果・規則を操作契約から導き、Database Contractが書換え属性を宣言していればその属性だけを編集可能にします。宣言が無い `update` では入力を読み取り専用にします（編集可能な項目を発明しない）。**画面は操作契約の消費者であり、実行権限を持ちません。**

`operation-contract` は**操作一件の契約**を返します。型付き入力（属性・型・保存列）、業務キー、規則（種類つき）、更新範囲（導出できなければ`derived: false`と理由）、同時更新の方法、確定結果の語彙、bindingを、操作面と同じWorldから導出します。`authorityLimits`に`contract-is-not-execution-authority`を必ず含み、**この契約は実行権限ではありません**。導出されていない操作IDは空の契約ではなくエラーで拒否します（`operation <id> is not derived for application <app>`）。

導出される操作面（2026-11-29 時点）は12件（`list`・`read`・`create`・`update`×3 Data）、未解決1件（`school.student/retire/missing-input`）です。`school.student.create/update`には`school.student.register`/`school.student.save`のbindingが付きます。

### 実PostgreSQLでの検収（3例）

DSNは専用の使い捨てDB `tei_mdp_e2e` を指します。**SKIPは証拠になりません。**

```sh
TEI_MDP_PG_DSN='postgres://…/tei_mdp_e2e?sslmode=disable' \
TEI_MDP_PG_CONFIRM_ISOLATED=tei_mdp_e2e \
go test ./reference/model-driven-pattern/verification -count=1 -v
```

| 検収 | 試験 | 独立再読取で確かめたこと |
| --- | --- | --- |
| 例1 標準マスター保守 | `TestStandardMasterMaintenance` | 生成SELECTの一覧（手書きSeedと一致）、生成INSERT後の行、生成CAS後の`status`、拒否された更新で行が変わらないこと |
| 例2 順位計算＋標準更新 | `TestRankingNativeSQLThenStandardUpdate` | 窓関数`RANK()`による**並び順**が手書き順序（102,103,101,104）と一致、同じ並びを別接続の手書きSQLで再計算、その後標準更新の保存結果 |
| 例3 手書き処理の接続 | `TestHandwrittenNotifyWithIndependentRead` / `TestHandwrittenNotifyCommitAnswerLossIsNotSuccess` / `TestHandwrittenNotifyPartialFailureRollsBack` | 通知行・外部効果の代替表・確定記録、再送で増えないこと、権限失効時の拒否、応答喪失後の`Lookup`、確定記録の失敗で効果が残らないこと |
| 例1・2（並行変更） | `TestStandardUpdateTwoConcurrentWritersOnlyOneApplies` | 二つの接続が同じ期待状態で同時に更新すると片方だけが適用され、`conflict`側は行を変えないこと |
| 例4（限界1）明細同時変更 | `TestCollectionSaveHeaderOnlyGuardCannotSeeDetailOnlyChange` | ヘッダ値を変えない2つの保存が両方 `saved`、明細は1組だけ残る（限界の観測であって保証ではない） |
| 例4（限界2）規則の物理強制 | `TestRuleIsNotEnforcedWithoutPhysicalConstraint` | 物理一意索引ありで `conflict`、索引なしで同じ入力が `saved`（2行） |
| 例6 明細集合のダイジェスト | `TestDetailSetDigestDetectsAConcurrentDetailOnlyChange` | 古いダイジェストでの保存は`conflict`で明細を変えない。読み直したダイジェストでは保存できる。ダイジェストは同一トランザクション内でDBが計算する |
| 例7 関連の全件性 | `TestRelationOwnedParentKeyGetsCompleteCoverage` | 関係専用の親キー列＋単表等値読み＋`covers`宣言で`coverage: complete`。窓関数・LIMIT・VIEW・RLSは`partial`のまま。**親キーを子の属性列で運ぶ関係（enrollments）も`partial`**——属性経路の更新が行を再親化することを反例で実測（`TestAttributeCarriedParentKeyStaysPartialAndWhy`・`TestReParentingThroughTheAttributePathBreaksACompleteClaim`） |
| 例8 外部作用の受信確認 | `TestExternalAcknowledgementIsSeparateFromTheLocalEffect` | ローカル確定＋受信確認ありは`notified`。受信確認が欠けると`not_sent`で、ローカル行は実在したまま`receiverAck=missing`。`Lookup`はローカルにしか答えない |
| 例9 分離水準の比較 | `TestExpectedStateUpdateUnderOtherIsolationLevels` / `TestUpdateWithoutTheExpectedStateGuardDependsOnIsolation` | 期待状態の比較は、4水準のどれでも先の書込みを黙って上書きしない。高い水準では、並び方によって`conflict`でなく`40001`になる。比較を持たない更新は低い水準で後勝ち、高い水準で`40001` |
| 例10 複数階層の導出 | `TestCollectionOperationIsDerivedFromOneDeclaredCapability` | ヘッダの many 関係＋`effect update`＋明細を受け取る能力で `save_collection` を導出。能力が無ければ導出しない。契約は明細集合を `role: detail-set` で返す |
| 例5 一括保存の操作同一性 | `TestAggregateSaveCarriesIdentityAndSurvivesRetry` | 初回は`saved`でヘッダ・明細2行・確定記録1件を別接続で確認。同じ内容の再送は`replayed`で明細2行・確定記録1件のまま。`Lookup`は書込みなしで答える。古い期待値は`conflict`でヘッダ不変 |
| 例4 ヘッダ＋明細の一括保存 | `TestCollectionSaveIsOneTransaction` | ヘッダの改名・明細3行の差し替え・明細1行への差し替え・重複学生での規則違反（全ロールバック）・古いヘッダ期待値での拒否・明細0行。すべて別接続で再読取 |

製品CLIの同じ経路（`tei view -environment`）でも順位の読みを確認できます。

```sh
TEI_VIEW_PG_DSN='postgres://…/tei_mdp_e2e?sslmode=disable' \
go run ./cmd/tei view -workspace reference/model-driven-pattern/workspace \
  -application roster -pattern roster.class_roster -environment development \
  -input class_id=1 -format json
```

同じ結果は`-format html`でも描画されます。**これは既存の汎用描画であり、宣言から生成した画面ではありません。**

## 未対応条件（この参照実装が示す限界）

以下は「未実装だから失敗した」のではなく、**現行の契約・導出が表現していない**ために、この経路で保証できない条件です。詳細と根拠は[保証境界文書](../../plan/design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)にあります。

| # | 条件 | 観測 | 扱い |
| --- | --- | --- | --- |
| U1 | 更新してよい属性の範囲 | 操作面の`update`は業務キーと期待状態だけを持つ。`operation-contract`はDatabase Contractの`write <attribute>`宣言から`updateScope`を導出し（`derived: true`）、宣言が無ければ`derived: false`と理由を返す（推測で埋めない）。`operation-form`は導出した属性だけを編集可能にする | 対象Dataの書換え属性を宣言するContractを必須にするか、無い場合を許すかを決める |
| U2 | 関連の全件性（被覆） | 窓関数SQLや親キーが属性列と重複するモデルは`coverage: partial`（理由つき）。**関係の親キーをRelation Storageで保存し、単表の等値読みにすると`coverage: complete`**（例7）。VIEW差し替え・RLS有効も物理的に行が隠れ得るため`partial` | 全件性は、宣言・SQL形・物理状態が一致したときだけ成立する。`LIMIT`・`DISTINCT`・`GROUP BY`・JOINは主張しない |
| U3 | 方言差 | `tei provider-capabilities` が能力×プロバイダの対応表を返す（`TestProviderCapabilitiesMatchWhatTheCompositionImplements`）。`desired-schema -provider sqlite`は未対応の理由つき、Contract QueryはPostgreSQL/Oracle、SQLiteは関係クエリとカタログ読取り | 未対応は**答え**であって失敗ではない。`supported`行は特定DBでの観測を意味しない |
| U4 | 同時更新の競合と分離水準 | 期待状態の比較を持つ更新は、4水準のどれでも先の書込みを黙って上書きしない（例9）。断り方は水準で変わる（[保証境界 3.1](../../plan/design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md#31-同時更新の断り方と分離水準)）。比較を持たない更新は水準で変わる（read-committedは後勝ち、repeatable-read/serializableは`40001`、分割はスケジュール依存） | 比較が単一文の`WHERE`にあるため。複数文にまたがる判断には及ばない |
| U5 | 外部作用の応答喪失／受信観測 | 応答喪失は`COMMIT_UNCERTAIN`で業務成功に丸めない。受信確認は別記録で、欠けたときは`not_sent`＋`receiverAck=missing`。**2つの記録を1回の読みで突き合わせ、`observed`／`pending`／`not-recorded`／`orphaned`で返す**（例8・`TestAckReconciliationNamesTheCombinationOfBothRecords`） | 記録は融合しない。`orphaned`（受信側だけが承認）を成功にも無視にも丸めない |
| U6 | 確定結果の対応付け | `submit.Dispositions`が全集合を列挙し、`ExecuteDispositions`／`LookupDispositions`が入口ごとの集合を分ける。`BuildOutcomeMapping`が宣言済み結末と処分の対応を読み取り専用で返し、対応の無い処分は`unmapped`（`TestOutcomeMappingKeepsEveryDispositionVisible`） | 表は**現在の読み**で承認ではない。`uncertain`と`failed`は業務結末にしない。`replayed`の扱いは未決 |
| U7 | 権限の正本性 | 検収のGrantは合成。実運用では`security.authorize`の成功結果だけを使う | 権限失効→拒否は観測済み、失効とcommitの線形化は未実測 |
| U8 | 画面生成と実行接続 | `tei application-screen -format html`が配置から**操作できるHTML文書**を生成し、`-command-base`で配備の経路を名指す。参照ホストが同じeffectcommit Runnerで投稿を受け、`committed`／`replayed`／`resource-conflict`／取引前拒否を返し、ページの確定結果・規則はCLIの`operation-form`と一致する（`TestGeneratedScreenFormReachesTheReceiptRoute`） | **実ブラウザのDOM観測は別の受入**。CSS・コンポーネント・複数操作の接続は持たない |
| U9 | 受信確認の要求 | `receipt required`を持つCapabilityを素のトランザクション経路は書込み前に拒否し、receiptを持つ経路だけが仕える。要らない保存は`save_all_direct`として宣言する（`TestDeclaredReceiptRequirementIsSatisfiedByTheReceiptRoute`） | 拒否は実行エラーで、ヘッダ・明細・receiptは不変 |
| U10 | 規則の物理的な強制 | 宣言だけではDBが重複を拒否しない。`tei validate`が警告し、`tei rule-constraint-plan`が`enforced`／`proposed`／`blocked`を返し、`-format sql`が提案を文として描く（`TestRuleConstraintSqlRendersOnlyProposals`） | **描くが適用しない。** 文は提案であり適用証拠ではない。optional列・複数Mapping・名前なしは文にしない |
| U11 | 明細の同時変更の検出 | ヘッダだけの比較では明細だけの並行変更を見落とす。ダイジェストを提示すれば`conflict`で検出できる。**宣言の無い一括保存は`tei validate`が`DETAIL_GUARD_UNDECLARED`で警告**（必須にはしない）（`TestDetailGuardDeclarationIsNamedWhenMissing`） | ダイジェストは版番号ではない。提示しなければヘッダだけの比較に戻る |
| U12 | 再送の同一性と冪等性 | `effectcommit.Runner`を経由する多階層保存では、同じOperationID・同じ内容の再送は`replayed`となり二重適用されない。同じIDで内容を変えた再送は`conflict`となり、ヘッダ・明細を変更しない（`TestAggregateOperationIDCannotBeReusedForChangedContent`）。元の内容は引き続き`replayed`となる | 異なる内容は新しいOperationIDを要する。明細の版を期待状態に含める正式規約は未決定であり、保存資格や実際のReceiptを推測しない |

## CI と文書制約（2026-11-30 追記）

`repository-health` は初回 failure、修正後 pass（15分16秒）。失敗は `plan/NOW.md` の行数制限（`TestNowStaysUnderOneHundredLines`）で、この参照実装の結び付けを追加したことで100行を超えたためである。対処は一行の参照へ縮めること。

- **制限のある文書を編集するときは、その検査を先に確認する。** 制限は散文ではなく検査である。
- **ローカルの`ok`はCIの結論ではない。** plan-checkはローカルで通った後にCIで失敗した。

検証: `gh pr checks 6257` 6件すべてpass。検収6試験はPASSのまま。

## 非目標と限界

- この参照は製品Runtimeでも標準画面生成器でもありません。`verification/`のGoはHost側の合成であり、`custom go` adapterの一例です。
- 合成のGrant、仮の`ExpectedVersion`、テスト専用DDLは検収専用です。本番の所有権・権限・監査へ置き換えずに流用しません。
- Rmenuの内容は複製していません。参照したのは非公開の資料庫にある観測対象で、対応関係だけを上の表に書きます。
- 未解決（gap）は「宣言が足りない」ことを示し、製品の不成立を証明しません。

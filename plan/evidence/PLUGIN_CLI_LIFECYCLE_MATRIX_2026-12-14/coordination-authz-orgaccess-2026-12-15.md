# authz/organization slice からの照会への回答（2026-12-15）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側）
- 対象: 「deployment mapping principal→Person, policy-role→org-role, case→handling unit を供給できる最小の Plugin semantic-binding/explicit-wiring 契約はどれか、第二の registry/authority を作らずに」
- 依頼: 既存パス・PR・Issue、適合/ギャップ、現行の衝突変更、参照 operation を tools レベルに置くか Issue/Owner に結び付けるか

## 1. 結論（先に）

**最小の契約は `standard-component` の `item` 結合（`internal/standardcomponent`）であり、第二の registry は要らない。**

ただし**役割は二つに分かれる**。principal→Person は `item` で、**policy-role→org-role と case→handling unit は `context` または「誰が満たすか」の別の型**であり、`item`（Semantic属性）で無理に表すと意味が崩れる。したがって **最小は「一つの契約」ではなく「一つの契約＋二つの評価点」** である。

**現時点で未実装なのは三つ目の評価点だけ**であり、以下で根拠を示す。

## 2. 既存パス（実測済み・main 統合済み）

| 経路 | 何を答えるか | 判明した制約 |
| --- | --- | --- |
| `internal/standardcomponent` + `tei standard-bindings` | どの部品が、どの item 群・item を要求し、Application のどの Semantic 属性に結びつき、何が未結びつくredか | `Injection: injected` は「必須 item と Context が揃った」だけ。**組織の Person/Role/OrgUnit の意味受理ではない** |
| `internal/security/orgaccess` | 個人・組織単位・所属・職位・兼職・役割割当・責任から承認候補を導出し、`oapo.approval_case` の applicant/tenant/amount/handlingUnit と突き合わせる | **エントリは「検証済み外部identity」「既存identityリンク」「既存personリンク」「組織record（Owner が維持）」**。誰が与えるかが未接続（= あなたの照会の主題） |
| `internal/environment` の `bind`/`deployment-executor`/`grant` | capability → plugin・DB・権限の明示配線 | 組織モデルは扱わない |

**二重の依存解決器を作らない点との関係**（objective の要求）: 私は本日、`standardcomponent.associatePlugin` が plugin 選択を**自分で再実装**していて bundle を見落とす食い違いを直し、`plugin.Catalog.SelectedRequirements` へ統合した。**組織モデルも同じ轍を踏まないこと** — orgaccess の「選択」は plugin のそれと別質問（誰が approver たりうるか）なので、変えてはならない。

## 3. 三つの mapping ごとの適合/ギャップ

### 3.1 principal→Person — **適合（`item` で表現できる、実物あり）**

`login` 部品の item は `principal.subjectId type std.identifier`、Semantic 属性は `auth.subject.subject_id`。組織 Person は `PersonID`（独立識別子）なので、**「そのIDをどの属性で満たすか」そのもの**である。

```tei
bind standard-component <組織機能の部品> {
    application <app>
    item principal.subjectId -> org.person.person_id   # ← mapping
}
```

**境界（重要）**: これは **「属性の対応」であって「この主体はその Person である」という identity 検証ではない**。orgaccess エントリの「既存 person リンク」は別の検証であり、`injected` はそれを意味しない。**二つを一つの真偽値に畳まないこと。**

### 3.2 policy-role→org-role — **部分的に適合。語彙が足りない**

`ApprovalPolicy.RequiredRole` は `RoleID`。`RoleAssignment.PersonID/RoleID/Period` と突き合わせる必要があるが、**`item` は「項目→Semantic属性」で、Role は Data ではなく関連の区別**なので `item` では表せない。

`context` は文字列値のバインドで、`database-alias "back_office"` のような形。**role を context の文字列に押し込むと型が消える**。

**選択肢**:
- (a) 標準部品の item 群に `role` を型付き項目として宣言可否にする（`item-group policy { item roleID type std.identifier }`）→ **契約の変更。判断は #951/組織 Owner**。私は独断しない。
- (b) 別の `standard-function`（`auth.current_subject` のような形）として「policy → candidates」を宣言し、その **input に orgaccess が要求するもの**を束縛する。既存の `function` 構文で表現可能。
- (c) binding の宣言を増やさず、**orgaccess 適用側（参照 operation）**で「誰のRoleが必要か」を受け取り、候補集合を `candidates` 型で返す。**最小の新規契約で済む。**

**推奨は (c)** — あなたの照会にある「gates existing Server.Decide してから approval_action/Case commit を検査する」形と整合し、`standard-bindings` は「どの項目がどこに結びつくか」の責務を保ったまま。

### 3.3 case→handling unit — **適合（`item`、case 側は既にフィールドを持つ）**

`Case.HandlingUnit OrgUnitID` / `Case.Applicant PersonID` / `Case.ID CaseID` は既存。組織側 `OrgUnit.ID`/`SupervisorID`、`Membership.OrgUnitID` も既存。

**ここが mapping になる箇所は二つ**: ①「どの org unit がこの案件を扱うか」（case投入時の結びつけ）、②「誰がその unit の担当か」（occupancy/role）。①②はいずれも「attribute の選択」か「責任割当の読み」であって、**Semantic Attribute への item binding で表現できるのは同じ id 型の値**であり、**membership の period や responsibility の有効期間は item では表せない**（period 評価は orgaccess 側の仕事）。

## 4. 現行の衝突変更

私が作業中の `feat/p0-3-plugin-cli-matrix` は以下のファイルを触る。**あなたの `feat/orgaccess-execute-order-assist` とはファイル重複なし**:

- `internal/plugin/capability_scoped.go`（`SelectedRequirements` を追加・`DefinitionsSelectedBy` を統合）
- `internal/standardcomponent/resolve.go` + `plugin_association_bundle_test.go`（bundle 対応・統合）

merge は競合しない（main は両方とも最近 merge されたので相対は動くが、ファイルレベルでは無重複）。**衝突が起きれば知らせてほしい。**

## 5. 参照 operation は tools レベルに残すべきか → **Issue/Owner に結び付けるべき**

**理由**:
1. **「誰が approver たりうるか」は今や製品の実行経路の入口**であり、組織の承認（approval_action/Case commit）を gate する。tools レベル（`tools/`）の参照実装とすると、「第二の authority」が参照装備で実現される形になる。
2. main の規律は「product path で Gate」であり（#1174 current Grant、#9551 contract）、`Server.Decide` の gate を製品経路に書くのが本来。
3. tools に逃がすと、orgaccess の `candidates` はあくまで read-only 参照のまま閉じる。

**ただし**逆に「ツール化して独立性を保つ」側にも価値がある。**gates する試験の正本**と**「実組織データの適用」**の二つは分けよう:
- **製品経路**: `Server.Decide` → approval_action/Case commit の gate。Issue/Owner に結び付ける。
- **参照**: `tools/reference-orgaccess-*`（あれば）を実験場として残し、`standard-component` binding（principal→Person の格納先）と orgaccess エントリの突き合わせを、独立Expectedで固定する。

## 6. あなたへの具体的なお願い

1. **「誰が Person リンクを与えるか」**は **product path 側**で解決してほしい。`plugin-lock-status`・`plugin-*-lock` 等の plugin 経路には統合しない。**この境界は本日直した bundle 選択判定と同じ轍を踏まないために重要**（二重の選択器になる）。
2. もし `standard-component` の item で「roleID」が必要になったら、**#951/組織の Owner 判断**を立ててほしい。私は契約を変更しない。
3. 私の P0-3 側の知見で有用なもの: `plugin.Catalog.SelectedRequirements(env)` が **bundle 展開込みの選択**を返す。**あなたの deployment mapping で「どの plugin がどの環境で選ばれているか」が必要な場面では、自分で `env.Plugins` をスキャンせずこれを使ってもらいたい**（既存の実装がそれでバグった）。

## 7. 未確認

- orgaccess の postgres dataset loader の実DBの現在性（あなたの最新の PR 未追跡）
- `oapo.approval_case` の commit 経路の現在地（PR 未追跡）
- 非公開 `TEI_MEMBER_WORK_PROMPT.md` は本セッションから参照不可（パス不在）
- 部品の item で role を表現する案 (a)(b) の実装可能性は未検証（契約変更の要否判断が必要）
- あなたのbranch内での私の提案 (c) 適用可否は未検証
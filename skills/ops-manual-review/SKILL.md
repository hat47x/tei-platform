---
name: ops-manual-review
description: >-
  運用手順書・運用マニュアル（`*.ops.md`）をTEIの知識資産として点検するときに使う。
  `tei operations-manual` の双方向検査・仕様発掘の候補・生成シナリオ・生成AIの根拠を
  読み、手順書と設計のどちらを直すかを人が決めるための材料にする。
  意味の受理・実行権限・欠陥判定は行わない。
---

# 運用手順書の点検（Product Skill）

手順書は、設計文書にもDBにも現れない**運用の事実**を持つ。このSkillは、その事実とTEIが宣言する意味を突き合わせるための読み取り専用の手順をまとめる。手順書を第二の意味正本にはしない。

## いつ使うか

- 運用手順書・運用マニュアルを新規に置く、または実運用の手順書へ置き換える前に、形式と設計との対応を点検するとき。
- 手順書が名指す操作・クエリ・規則が Workspace に宣言されているかを確かめたいとき。
- 手順書だけが述べている条件・TEIがモデル化しないアクションを見つけ、設計へ戻す候補にしたいとき。
- 手順書から試験案を作り、既存のシナリオ試験の語彙で扱えるかを確かめたいとき。
- 生成AIに運用の質問を答えさせる前に、答えの根拠と「答えない範囲」を固定したいとき。

## 手順

1. **手順書を形式に合わせる**：`*.ops.md` を1つのディレクトリに置く。frontmatter の `manual` は必須で、`application` を書くとそのApplicationの導出操作面と比較される。本文の `##` 見出しが procedure、`tei-ops-step` フェンス内の表が step。未知列・解釈できない action・重複step ID・閉じないフェンス・`##` より前の表・manual IDの重複は、行を取り込まずに `diagnostics` に残る。セル内の `|` は `\|`。
2. **比較して読む**：`-root`（手順書ディレクトリ）と `-workspace`（比較するWorkspace）を指定して実行する。出力は封筒で、`reading`（手順書の同一性と step）・`design`（比較したWorkspaceの指紋）・`consistency`（両方向の checks・候補・生成シナリオ・notGenerated）・`context`（生成AIの根拠）を持つ。
3. **方向を混ぜない**：`manual-to-design` は手順書が名指した対象が宣言されているか（`unresolved-operation`・`unresolved-query`・`unresolved-rule`・`expectation-not-declared`・`unresolved-prose-reference`）。`design-to-manual` は手順書が対象と宣言したApplicationの導出操作をどの step も扱わないか（`manual-gap`）。`manual-gap` は**更新の候補点**であり欠陥判定ではない。
4. **候補は提案として扱う**：`specificationCandidates` の `undeclared-condition`（step の note が依拠する条件）、`undesigned-action`（TEIがモデル化しない操作）、`undeclared-control-step`（承認・例外・統制）は、Issueや設計へ戻す候補。要求への昇格は人が決める。
5. **生成試験を既存経路で実行する**：`generatedScenarios[].markdown` は `tei-scenario-md` として描画された試験案で、`parsed:true` は「既存のシナリオ読者が解析できた」ことだけを言う。`scenario translate` → `scenario generate` → `scenario run`（pin付きargv）で実行し、`executionMode:generated-pinned`・`verified:true`・`evidenceNature:canonical-pattern-resolution-only`・`scope:no Auth/Command/Web E2E` を読む。`verified:true` は業務期待の成立ではない。実DB・Auth・Command・Web E2Eは未観測。生成しなかった step は `notGenerated` に理由がある。
6. **生成AIには `context` だけを渡す**：回答には manual・step・citation の subject を引用させ、`declared:false` と `notDerived` に当たる事実は未知と答えさせる。`refusalPolicy` を回答の規範として渡し、実行を指示させない。
7. **結果を報告する**：使った手順書の revision・Workspace の指紋・checks の方向と対象・候補・生成試験の解析結果・未生成理由・未確認範囲を分けて書く。「点検済み」と「意味受理済み」「実行確認済み」を混ぜない。

```bash
tei operations-manual -root <手順書ディレクトリ> -workspace <Workspace>
```

## 変更手順書を点検するとき

初回の変更（規則の追加）と二回目の変更（既存規則の書換え）のように、**手順書が名指す対象をこれから作る**場合は、`unresolved-rule` の読み方が変わる。

- 未解決は**変更の対象**でありうる。手順書の誤記とも設計の漏れとも、まず決めない。対象が宣言されていないから未解決なのであり、手順書がそれを宣言される前の状態を書いている。
- 判断には**状態を作って比べる**。変更前の Workspace、初回の変更を終えた Workspace、二回目の変更を終えた Workspace をそれぞれ用意し、`-workspace` を変えて実行する。未解決の集合が状態ごとに入れ替わること（変更前は両方、初回後は二回目の規則だけ、二回目後は置き換えられた規則だけ）が、変更対象を説明する。
- `reference/workspace` そのものと照合すると両方の規則が未解決になる。**片方の状態だけで「解決した／していない」と読まない。**
- 生成シナリオが0件で、全 step が `notGenerated` の `action-kind-not-pattern-capable` になるのは**欠陥ではない**。変更手順書は操作や Query を名指さないため、生成できる scenario が無い。
- 散文に書かれた規則名は `declared:false` の `proseReferences` であり、未解決の散文参照になる。宣言済みとして答えない。

## 規程ガバナンスとの突き合わせ

`-governance-workspace`（例: `examples/regulation-governance`）を渡すと、規程の意味モデル・決定表・規則を二つ目の読みとして照合する。

- `decision:<operator-id>` は決定表を名指す。`rule:` は両方の読みから解決し、`citation.declaredIn` が宣言元を示す。
- `approval:`・`exception:`・`control:` は TEI が実行可能な subject として公開していない運用で、`undeclared-control-step` の候補になる。
- `governance-decision-gap` は「決定表はあるが手順が無い」候補点。`unresolved-decision` は「手順はあるが宣言が無い（または読んでいない）」。

## 帳票・媒体との突き合わせ

- `report-issue:`・`report-reissue:`・`report-correct:` は、Workspace が宣言する pattern と print-template を名指す。
- `report-without-template`（手順はあるが媒体が無い）と `report-issue-procedure-gap`（媒体はあるが発行手順が無い）を分けて読む。gap の単位は発行だけで、再発行・訂正の欠落は任意の被覆（`consistency.reports`）。
- Application が未指定または未知の場合、帳票stepの検査とcitationは `comparisonCoverage:unestablished` になり、citationは `declared:false`。比較対象外であって媒体不存在の確認ではない。
- 比較対象 Workspace が print-template を宣言しない場合は `notEvaluated` の `report-media-not-declared` を読む。発行の実行結果は扱わない。

## 復旧・失敗時との突き合わせ

- `fail:<operation-id>` は失敗時の記載、`recover:<record-kind>:<operation-id>` は復旧を決めるために読む記録種別（`run-log`・`effect-journal`・`access-journal`・`issue-log`・`operation-log`）。
- `unknown-record-kind`（語彙外）・`recovery-without-failure`（復旧はあるが失敗の記載が無い）・`failure-procedure-gap`（effect を持つ操作にどちらも無い）を分けて読む。gap の単位は effect を持つ操作。
- `consistency.failureProcedures` の被覆と `recordKinds` を読み、`citation` の effects とあわせて確認する。`notDerived` の `timeline-not-read` は「journal を読んでいない」ことの明示で、観測された事実と手順の期待を混ぜない。
- journal の読み取り・復旧・再送・照会はこのSkillの範囲外（`tei operations-timeline` が担当）。

## 実DB経路での観測

- 実DB経路では、一覧（browse）の読取りだけを観測する（使い捨てPostgreSQL、`TEI_VIEW_PG_DSN` ゲート）。行の値・順序はSeedとORDER BYから独立に決め、手順の `expect` と対応づける。**観測しなかったstepは「not observed」として差を残し、満たされた期待と読まない**（作成・更新・Effect・通知・外部作用は未実行）。
- 渡さない場合は、`consistency.notEvaluated` に `governance-workspace-not-read`、`context.notDerived` と封筒要約の `notEvaluated` に `governance-not-read` が入る（同じ「読んでいない」でもフィールドごとに別コード）。「読んでいない」と「宣言が無い」を混ぜない。
- 実承認・署名・Grant・失効の現在性、決定表の実行はこのSkillの範囲外。

## このSkillで決めないこと

- 手順書と設計のどちらが正しいか、どちらを直すか。
- 候補・検査・生成試験の意味受理（Ownerの受理・Shared Acceptance）。
- 手順書の内容の実行、実DB・認証・Command・WebのE2E結果。
- 実行時状態・デプロイ状態・連絡先・当番（この根拠には無い）。
- 散文の文としての解釈（条件・意図の抽出）。インラインコードで書かれたcanonical形のIDだけを参照として拾う。

## 確認できた範囲

2026-12-09 の checkout で、参照Workspaceと試験用手順書（受注運用・SHO手順書の写し）に対して次を実測した。**実運用の手順書、実DBの行、SHO Writerとの保存連携では未確認。**

- 試験手順書: checks 9（両方向4件ずつ＋散文参照1件）・候補5・生成シナリオ1（3 step、解析可）・`notGenerated` 8・`diagnostics` 0。
- SHO手順書の写し: `manual-without-application` 1件・`undesigned-action` 候補8件・生成0件・`notGenerated` 8件。
- 変更手順書の対（初回と二回目）: 手順書**2冊**（`destination-order-change-first-change` 21 step、`destination-order-change-second-change` 16 step）・`unresolved-rule` **3件**（初回が足す`sales.order_line.unit_price_positive`と、二回目が書換える`sales.order_line.unit_price_non_negative`）・`unresolved-prose-reference` **4件**（同じ2規則で、いずれも`declared:false`）・生成シナリオ**0件**・`notGenerated` **37件**（全stepが`action-kind-not-pattern-capable`）・`diagnostics` 0。**生成シナリオが0件なのは欠陥ではない。** 変更手順書は操作やQueryを名指さないため、生成できるscenarioが無い。三状態（変更前・初回後・二回目後）で未解決の規則が入れ替わることは`internal/opsmanual/change_manual_test.go`が、この封筒の値は`cmd/tei/operations_manual_change_pair_test.go`が固定し、この箇条書きに書いた実測値は`cmd/tei/operations_manual_skill_facts_test.go`が封筒から数え直して照合している。
- 生成Markdownはシナリオ翻訳に受理され、静的検証（パターン解決のみ）で3 step すべて検証された。実DB・認証・Command・WebのE2E、手順書の期待が実挙動で成立したことは未実施。
- 関連するGo試験（`internal/opsmanual` の読み取り・境界・方向・散文・SHO）と repository の plan/architecture 検査は通る。

## 関連

- [設計: 運用手順書を知識資産として扱う](../../plan/design/OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md)
- [使い方: `tei operations-manual`](../../docs/operations-manual.md)
- [独立Expectedの試験](../../internal/opsmanual/check_test.go)
- [試験用手順書（受注運用）](../../testdata/operations-manual/order-entry/order-entry.ops.md)
- [試験用手順書（帳票運用）](../../testdata/operations-manual/report-issuance/report-issuance.ops.md)
- [帳票媒体を宣言する試験Workspace](../../testdata/template-fill)
- [試験用手順書（復旧運用）](../../testdata/operations-manual/recovery/recovery.ops.md)
- [試験用手順書（変更手順書の対・初回）](../../testdata/operations-manual/destination-order-change/first-change.ops.md)
- [試験用手順書（変更手順書の対・二回目）](../../testdata/operations-manual/destination-order-change/second-change.ops.md)
- [この初版のIssue](https://github.com/hat47x/tei-platform/issues/7965)
- [規程ガバナンスとの隙間のIssue](https://github.com/hat47x/tei-platform/issues/8125)
- [帳票・媒体との隙間のIssue](https://github.com/hat47x/tei-platform/issues/8153)
- [復旧・結果不明との隙間のIssue](https://github.com/hat47x/tei-platform/issues/8157)
- [生成試験の実行のIssue](https://github.com/hat47x/tei-platform/issues/8187)
- [実DB経路のIssue](https://github.com/hat47x/tei-platform/issues/8227)
- [SHO側の次段階（sho-composer #61）](https://github.com/hat47x/sho-composer/issues/61)





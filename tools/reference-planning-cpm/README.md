# reference-planning-cpm — 計画構造（TA-02）の参照実装

`*.tei.md` から計算を生む前の、計画分野（WBS・依存DAG・CPM・資源）の**最初の構造実証**です。[#4660](https://github.com/hat47x/tei-platform/issues/4660) の [設計文書](../../plan/design/CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md) §11 TA-02a・§16.2 の固定 Fixture を、手計算の独立 Expected とともに読みます。

## 状態

**動く（試験だけ）。** 合成 fixture の単位時間スケジュールを、手計算の期待値と照合します。実データ・実画面・実 PostgreSQL・製品 CLI への公開は**未実装**であり、この README が主張するのは合成試験の範囲だけです。

## 何を確かめたか

| 確かめたこと | 試験 |
| --- | --- |
| base fixture が手計算（完了 8、B の余裕 1、クリティカル A、C、D）と一致する | `TestBaseFixtureMatchesTheHandComputedSchedule` |
| 資源の追加は CPM の答えを書き換えず、直列化の答え（11）を別の問いとして返す | `TestResourceScenarioAddsTheConstraintInsteadOfCorrectingTheCPM` |
| 循環は `rejected` になり、完了はゼロではなく**報告しない**。循環の構成員を構造化した集合として名指す | `TestCycleIsRejectedAndNamed` |
| ループの下流にある非構成員（B→C、C→B、B→A の A）を診断に混ぜない | `TestCycleNamingExcludesDownstreamTasks` |
| 既定では base は `computed`。親を先行タスクとみなす変異では D→A が加わり `rejected` になる——両側を一つの試験が固定する | `TestTreatingParentsAsPrecedenceTurnsTheBaseFixtureIntoACycle` |
| 開始時刻が同点で (earliest start, id) が依存と衝突する場合（Z 0 → A 1、両方資源）、並びは依存を満たす Z、A になり循環しない | `TestResourceOrderStaysFeasibleWhenStartsTie` |
| 資源の作業の間に直接の辺が無くても、他の作業を経由する間接順序（Z→X→A、資源は Z と A）は到達可能性として守られ、循環しない | `TestResourceOrderFollowsIndirectPrecedence` |
| 日数の合計が表現域を超える加算（A=MaxInt → B=1）は折り返した値を日程として返さず拒否する | `TestDurationOverflowIsRefusedNotWrapped` |
| 直列化で初めて合計が表現域を超える場合（A=MaxInt と B=1 が同じ資源）は、CPM の答えを保ち、資源側は完了欄を空にして**理由を診断として運ぶ** | `TestScenarioOverflowKeepsItsReason` |
| 資源1件の境界（完了 5・A の余裕 3）と、明示ゼロの milestone は完了 0 が JSON に**在る**こと（拒否の「欄なし」との違い。資源側の完了欄も別に確認） | `TestResourceBoundariesSingleTaskAndMilestone` |
| 故意に壊した入力の17種の診断が漏れなく名指される（欠落 duration・資源名重複を含む） | `TestMalformedDeclarationsAreNamedCumulatively` |
| 期待値の読み手自体が咬む: 完了0の捏造・循環メンバーの混入・識別子2件を1項目へ畳んだ報告は不一致になる。完了欄の値固定と不在要求の併記は読み込みの段で拒む。構成員を固定した期待はコード内で順不同に対応付ける | `TestCompareBites` |
| 同じ入力から同じバイト列ができる | `TestTheSameInputComputesTheSameBytes` |

変異の確認: 期待値の完了を 8→9 にずらすと落ちる、実装の余裕計算を earliest から latest へ替えると落ちる（両方実測）。

## 実行

```bash
go test ./tools/reference-planning-cpm/ -count=1
```

CLI で一つずつ（CI は `go build` したバイナリで同じ照合を行います）:

```bash
go run ./tools/reference-planning-cpm/cmd/tei-planning-cpm \
  -input plan/fixtures/planning-cpm/base.json \
  -expected plan/fixtures/planning-cpm/base-expected.json
```

- `-contract` で契約の自己記述を JSON で返します。
- **終了コード**: Expected との照合で一致、または Expected 無しで `rejected` を報告した場合は **0**（拒否は失敗ではなく、この参照の答えである）。照合が不一致なら **1**。入力の形が誤り（読めない JSON・schema 不一致・`-input` 欠落）なら **2**。

## 判定語彙

| 判定 | 意味 |
| --- | --- |
| `computed` | すべての宣言が載り、日程が存在する。完了・各作業の earliest/latest・余裕・クリティカル集合を返す |
| `rejected` | 宣言が不正か依存が循環し、日程が**存在しない**。完了欄を持たない（ゼロで埋めない） |

## 構造の分離（この参照の要点）

1. **WBS 親子 ≠ 先行関係。** `wbsParents` は分解（分解の親が子を含む）であり、日程は読まない。読む変異は base fixture を循環させるので、既定の読み方が守られていることを試験が固定します。
2. **依存だけが開始を動かす。** `dependencies` の `from` が終わってから `to` が始まります。循環は SCC（強連結成分）として構成員を名指して拒否し、推測で解かない。ループの下流にある非構成員は混ぜません。
3. **資源は別の問い。** 専有資源の並びは、資源の作業同士の**到達可能性**（他の作業を経由する間接順序を含む）を満たす並び（優先度つきトポロジカル順、優先順は earliest start、同点は task id）から決定則で一つ選ぶ。**最適性は主張しない**（最適化は Solver の担当領域）。報告書の CPM の完了は書き換えない。
4. **循環と不存在はゼロではない。** `rejected` の報告に完了欄は無い。明示した `"duration": 0` の milestone の完了 0 は JSON に**在る**。両者は別の事実である（設計文書 §7「実行失敗と数学的な不可能を分ける」と同じ区別）。直列化だけで日数が表現域を超えた場合も、資源シナリオは完了欄を空にして**診断で理由を運ぶ**——黙った欠落は境界を隠す。
5. **所要時間は宣言が必須。** 欠落を 0 と読まない。「書かなかった」と「ゼロと書いた」は別の宣言である。日数の合計が表現域を超える加算は折り返さず拒否する。

## 診断コード（閉じた集合）

`TIME_UNIT_MISSING`・`TASK_ID_EMPTY`・`DUPLICATE_TASK`・`DURATION_MISSING`・`DURATION_NEGATIVE`・`DURATION_OVERFLOW`・`DEPENDENCY_EMPTY`・`DEPENDENCY_ENDPOINT_UNKNOWN`・`SELF_DEPENDENCY`・`DUPLICATE_DEPENDENCY`・`CYCLE_IN_DEPENDENCIES`（構成員を `cycleMembers` として構造化して名指し、詳細文に `A -> B -> D -> A` の形で並べる）・`WBS_TASK_UNKNOWN`・`WBS_PARENT_UNKNOWN`・`WBS_PARENT_IS_SELF`・`RESOURCE_TASK_UNKNOWN`・`RESOURCE_NAME_EMPTY`・`RESOURCE_NAME_DUPLICATED`・`RESOURCE_TASK_DUPLICATED`・`RESOURCE_TASK_EMPTY`

## 振る舞い仕様（README駆動BDD）

この節は、計画の計算が**手計算の独立Expectedと一致したときだけ `computed` を出し、循環を完了0で埋めない**ことを、実行可能な例で固定する。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme tools/reference-planning-cpm/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| P1 | base fixture の日程が手計算（完了8、クリティカルA・C・D）と一致する | README「何を確かめたか」の手計算と `plan/fixtures/planning-cpm/base-expected.json`（2026-12-14に実測） |
| P2 | 期待との照合結果を `matched`/`total` で報告し、一致を日程の答えと混同しない | `comparison` の既存契約と実測（2026-12-14: `status=ok`、`matched=1`、`total=1`） |
| P3 | 循環は `rejected` として名指し、完了欄を0で埋めない | `cycle-expected.json` と既存の拒否契約（2026-12-14実測: `CYCLE_IN_DEPENDENCIES`、完了欄なし、終了コード0） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "P1-base-schedule",
  "constraint": "P1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./tools/reference-planning-cpm/cmd/tei-planning-cpm", "-input", "plan/fixtures/planning-cpm/base.json", "-expected", "plan/fixtures/planning-cpm/base-expected.json"],
  "timeoutSeconds": 120,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "verdict": "computed",
      "completion": 8,
      "criticalTasks": ["A", "C", "D"],
      "tasks": [
        {"id": "A", "earliestStart": 0, "earliestFinish": 2, "slack": 0, "critical": true},
        {"id": "B", "earliestStart": 2, "earliestFinish": 5, "slack": 1, "critical": false},
        {"id": "C", "earliestStart": 2, "earliestFinish": 6, "slack": 0, "critical": true},
        {"id": "D", "earliestStart": 6, "earliestFinish": 8, "slack": 0, "critical": true}
      ]
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "P2-comparison-reported",
  "constraint": "P2",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./tools/reference-planning-cpm/cmd/tei-planning-cpm", "-input", "plan/fixtures/planning-cpm/base.json", "-expected", "plan/fixtures/planning-cpm/base-expected.json"],
  "timeoutSeconds": 120,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "comparison": {"status": "ok", "matched": 1, "total": 1}
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "P3-cycle-is-not-zero",
  "constraint": "P3",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./tools/reference-planning-cpm/cmd/tei-planning-cpm", "-input", "plan/fixtures/planning-cpm/cycle.json", "-expected", "plan/fixtures/planning-cpm/cycle-expected.json"],
  "timeoutSeconds": 120,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "verdict": "rejected",
      "tasks": [],
      "diagnostics": [
        {"code": "CYCLE_IN_DEPENDENCIES", "cycleMembers": ["A", "B", "D"]}
      ]
    },
    "stdoutNotContains": ["\"completion\""]
  }
}
```

## していないこと

- 暦（稼働日・休日）の反映。日程の値は宣言された単位の整数であり、暦を入れると答えが変わるので、**未実装**として区別します（設計文書 §16.2「暦の休日や時刻帯の意味は、時間単位だけの例を通した後に追加する」）。
- 確率的見積（PERT）、資源最適化、外部 Solver、複数資源の割当。
- `tei` バイナリへの CLI 公開、Studio・画面・実DB・実データへの接続、Core 型・製品構文・プラグイン契約の採用。これらは既存 Owner（#2495・#2501・#2514・#1180）への引渡し対象です。

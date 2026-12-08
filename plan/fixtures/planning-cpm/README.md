# planning-cpm fixture — TA-02 の固定入力と手計算の独立 Expected

計画構造の実証（TA-02、[CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md](../../design/CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md) §11 TA-02a・§16.2）の固定入力と、**実装から独立に手計算した期待値**です。期待値は `tools/reference-planning-cpm` の出力から書かれていません。計算の根拠は設計文書に記載のとおり手計算です。

| ファイル | 入力 | 期待 |
| --- | --- | --- |
| `base.json` / `base-expected.json` | A=2、B=3、C=4、D=2。依存 A→B、A→C、B→D、C→D。WBS 親子は D が A を含む（依存とは別の構造） | 完了 8。A 0–2、B 2–5（余裕 1）、C 2–6、D 6–8。クリティカルは A、C、D |
| `resource.json` / `resource-expected.json` | base に専有資源 `sign-off rig`（B と C が同時に使えない）を足したもの | CPM の答えは変わらない（完了 8）。直列化の答えは完了 11。並びの決定則は、資源の作業同士の依存を満たす並びのうち (earliest start, task id) を優先するもので B、C。この差は CPM の誤差ではなく**制約の追加**として別に読む |
| `cycle.json` / `cycle-expected.json` | 依存 A→B、B→D、D→A が循環する入力 | `rejected`。診断 `CYCLE_IN_DEPENDENCIES` が循環の構成員（A、B、D）を**構造化した集合**として名指す。完了も日程も報告しない（期待側は `completionAbsent: true` で「欄が在ってはならない」まで固定する） |

## 手計算（base）

- 前進: A は 0–2。B は A の後なので 2–5。C は A の後なので 2–6。D は B と C の両方の後なので 6–8。完了時点は **8**。
- 後進: D は完了 8 で終わる（LS 6）。C の後続は D だけなので LF 6、LS 2。B も同じく LF 6、LS 3。A の後続は B と C なので LF は min(3, 2) = **2**、LS 0。
- 余裕: A 0、B **1**、C 0、D 0。クリティカルは余裕 0 の **A、C、D**（開始時刻順）。

## 手計算（resource）

- 専有資源がない CPM の答え（完了 8、クリティカル A、C、D）は**そのまま**残る。資源の追加は別の問いである。
- 直列化: B と C は同時に実行できない。並びの決定則（資源の作業同士の依存を満たし、(earliest start, task id) を優先）では B（ES 2）が先、C（ES 2、ID 順）が後。B 2–5、C 5–9、D 9–11。完了時点は **11**。
- この fixture では B を先にしても C を先にしても完了時点は 11 になる（3+4=7 が A の後に入るため）。**一般にこの決定則が最短を返すとは主張しない。** 最適化は未実装であり、外部 Solver の担当領域である。開始時刻が同点で ID 順が依存と衝突する場合（Z 0 → A 1 を両方資源に載せる）は、依存を満たす Z、A の並びになり循環しない——この境界は `TestResourceOrderStaysFeasibleWhenStartsTie` が固定する。

## 負例と境界

- `wbsParents` は日程に影響しない。`A` の親が `D` であることを「D が終わるまで A を始められない」と読むと、依存 A→B→D→A で循環になり、**base は computed であり続ける**ことでこの読み方を拒否していることを試験が確かめる（`TreatParentsAsPrecedence` 変異。既定では computed、変異では rejected）。
- `cycle.json` は完了 0 ではない。**日程が存在しない**ので完了欄を持たない。欠測をゼロで埋めないのは、[設計文書](../../design/CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md) §7 の「実行失敗と数学的な不可能を分ける」と同じ区別である。明示した `"duration": 0` の milestone が完了 0 を JSON に載せることとは逆の向きである。
- 各作業の `duration` は必須である。欠落を 0 と読まない——「書かなかった」と「ゼロと書いた」は別の宣言である。日数の合計が表現域を超える加算（A=MaxInt → B=1）は折り返さず `DURATION_OVERFLOW` で拒否する。
- 資源の並びは、資源の作業同士の**到達可能性**を満たす。直接の辺が無くても、他の作業を経由する間接順序（Z→X→A、資源は Z と A のみ）は守られ、ID 順の先出しが循環を閉じない（`TestResourceOrderFollowsIndirectPrecedence`）。
- 稼働日・休日（暦）、確率的見積（PERT）、実データ・実画面・実 PostgreSQL、製品 CLI への公開は**この fixture の対象外**（未実装）。時間単位は `day` という宣言であり、値は単位数の整数である。

## 実行

```bash
go test ./tools/reference-planning-cpm/ -count=1
```

CLI で一つずつ確かめるとき:

```bash
go run ./tools/reference-planning-cpm/cmd/tei-planning-cpm \
  -input plan/fixtures/planning-cpm/base.json \
  -expected plan/fixtures/planning-cpm/base-expected.json
```

全件一致なら終了コード 0、不一致なら 1、入力の形が誤りなら 2 です。

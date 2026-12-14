# ライフサイクル五領域の横断照合（`tei lifecycle-status`）

- 状態: 実装済みの現行基線（`tei lifecycle-status`。合成・参照Workspaceで確認。定期実行そのものはHost/運用の責務）
- 対応課題: なし（この読み取りは各領域の照合をまとめて返す。再配備・再公開・Lock発行・設定変更・Source再索引を実行しない）
- 関連: [`OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md`](OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md)、[`ARTIFACT_PUBLICATION_RECONCILIATION_2026-12.md`](ARTIFACT_PUBLICATION_RECONCILIATION_2026-12.md)、[`SOURCE_INDEX_CURRENTNESS_2026-12.md`](SOURCE_INDEX_CURRENTNESS_2026-12.md)、[`PLUGIN_MANAGEMENT_CONTRACT_2026-11.md`](PLUGIN_MANAGEMENT_CONTRACT_2026-11.md)、[`SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md`](SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md)
- 役割: 設計情報・構成資産（設定）・プラグイン固定・生成物（公開artifact）・配備環境の各照合を、与えられた入力の範囲で一度に走らせ、領域ごとの状態と修正候補の件数、未検査の領域を一つの応答で返す。定期ジョブ（cron・CI）から呼べる形にするが、スケジューラ・保存先・通知は作らない。

## 解く問題

五領域それぞれに読み取り専用の照合入口ができたが、定期運用では「どの領域が今ずれているか」を一度で知りたい。領域ごとに五つのコマンドを呼ぶ運用は、入力の組み立てと結果の突き合わせを呼び手に押し戻すことになる。一方で、五つを無条件に走らせると、入力のない領域を「正常」と誤読させる。

## 現在の結論

1. **入力のある領域だけを走らせる。** 各領域は、その領域が要求する入力がすべて供給されたときだけ評価する。供給されなかった領域は `notChecked` に名前と欠けている入力を返し、`current` と呼ばない。
2. **領域名は閉じた集合。** `deployment`・`artifact`・`plugin`・`configuration-settings`・`design-source`。
3. **領域ごとの状態は既存の読み取りの語彙を写す。** 差分・所見の件数、候補件数、未導出件数を集計し、詳細（領域の元のレポート）を `detail` にそのまま入れる。第二の判定を作らない。
4. **ロールアップは単純な規則。** 評価した領域が0なら `not-checked`。評価した領域のどれかが `stale` または `unresolved` なら `stale`。それ以外は `current`。**`current` は供給された入力どうしの一致であり、環境の健全性でもConsumerの受領でもない。**
5. **周期実行のための終了コードは opt-in。** `-fail-on-stale` を付けたときだけ、ロールアップが `current` でなければ終了コード3を返す。応答は成功した読み（`ok: true`）のまま。付けない場合は終了コード0で、呼び手が `status` を読む。
6. **入力の誤りは領域の失敗にしない。** 読めない観測・使えない Lock は、それぞれの領域コマンドと同じ入力エラー（`INVALID_ARGUMENT`・`INVALID_PLUGIN_LOCK`・`WORKSPACE_LOAD_FAILED`）で止まる。

## CLI と JSON

`tei lifecycle-status -workspace <dir> [inputs...]`

| 入力 | 領域 |
| --- | --- |
| `-environment` | `deployment`（宣言の不足）。`-run` を足すと実行の状態、`-current` で観測差、`-plugin-lock` で実行固定の照合 |
| `-application` と `-published` | `artifact` |
| `-environment` と `-plugin-lock` | `plugin` |
| `-values`（任意で `-secret-delivery`） | `configuration-settings` |
| `-recorded` | `design-source` |

`result` は `status`・`domains[]`（`domain`・`status`・`drifts`・`candidates`・`notDerived`・`detail`・`reason`）・`evaluated[]`・`notChecked[]`・`note`・`unchecked[]`。封筒はWorkspace同一性を持つ。

## 検証

| 確かめたこと | 場所 |
| --- | --- |
| 五領域の入力が揃うと各領域が評価され、参照Workspaceでは配備固定の差でロールアップが `stale` になること | `cmd/tei/cli_lifecycle_status_test.go` |
| 入力が新しい順に評価されないこと（`notChecked` に欠けている入力を名指すこと） | 同上 |
| 一領域だけの入力でも、その領域の所見で `stale` になること | 同上 |
| `-fail-on-stale` が終了コード3を返し、応答は `ok: true` のままであること | 同上 |
| 引数・Lock・観測の誤りが領域コマンドと同じコードで拒否されること | 同上 |
| ヘルプ・catalog の署名 | 同上 |

## 結論を出していない範囲

- **この読み取りは定期実行そのものではない。** スケジューラ・保存・通知・アラートはHost/運用の責務であり、この機構は呼ばれたときにだけ走る。
- **各領域の観測が同じ瞬間のものではない。** 順に読むため、途中でファイルやDBが変われば領域間で前提がずれ得る。応答の `unchecked` に明記する。
- 五領域の `current` は、それぞれの入力どうしの一致であり、意味の受理・環境の健全性・Consumerの受領ではない。領域ごとの `note` と `unchecked` が権威である。
- 状態の保存・履歴・傾向は作らない。過去との比較は、呼び手が版・成果物・記録を保管して行う。

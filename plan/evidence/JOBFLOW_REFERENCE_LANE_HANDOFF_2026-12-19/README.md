# reference-job-workflow の到達点と残る判断（2026-12-19）

test-only の参照実装 `tools/reference-job-workflow` について、main に統合済みの能力、実測・試験で固定したこと、未主張・未実装、Owner判断待ちを一箇所にまとめる。製品入口・常駐スケジューラ・EKI実行の正本はこの文書ではなく、各Ownerの文書とIssueが正となる。

## 統合済み（main）

- **有界並列**: `limits.maxParallel` は省略・0・1で直列、2..32で依存レベル内の局所並列。定義digestに含み、resumeで変えると `DEFINITION_CHANGED`。chunk開始前に `running` を記録し、完了後に結果をfsyncする。失敗時はchunkの兄弟を待って後続chunk/依存レベルを開始しない。`Spec.Order` は最長依存経路の深さでレベルを構成し、同一レベル内は定義順。(#9133)
- **再開の出力証拠**: `-resolve <step>=applied` は、宣言出力がある場合、前attemptの観測（名前・パス・digest・byte数）と現在の再観測が一致するときだけ引き継ぐ。欠落・読取不能・変更・別パスは `OUTPUT_CHANGED` で拒否し、解決指定で証拠を作らない。相対 `-spec` は実効base directoryで解決。(#9133)
- **物理パスの同一性**: 並列出力の衝突検査は既存symlink prefixを解決したパスで比較し、Windowsの未作成leafは安全側で衝突扱い。`samePath` はホストの大小文字セマンティクスに従う。(#9133)
- **照会の宛先**: `status` が最後の記録の未確定step（running・unknown・delegated）を `resolve=` / `pendingSteps` で名指す。`operate` の履歴行も同じで、テキストにも `resolve=` を出す。(#9173, #9257)
- **再開プレビュー**: `resume -dry-run` は実行・journal追記・lock取得をせず、`-resume` と同じ `decideResume` で `carried`・`restart`・`pendingResolutions` と拒否コードを返す。`pendingDetails` は未確定stepごとに前attemptのstatus・exit code・宣言出力の観測・EKI受理task idを返す。fanout step では集約から item 件数（全体・実行済み・成功・失敗・unknown・未実行）も返す。これは照会の手掛かりであり適用の証明ではない。(#9177, #9188, #9251)
- **試行を跨ぐ出力**: `{{artifactDir}}` は同じrun keyの全attemptで同じ `runs/<runKey>/artifacts` を指す。carried stepの出力を再開attemptの後続stepが読める。同じattemptのretryは同じ場所へ書き換えるため、効果の証拠はjournal観測とverifyの再観測に依存する。(#9161)
- **汎用item並列（fanout）**: `itemsFile` の各itemオブジェクトで同じprogramをbounded parallel（`itemsParallel`、0はrunの`maxParallel`、最大32）に実行する。itemごとのargv・終了コード・stdout/stderrを `items/<index>/` に残し、集約 `items.json`（index順）だけをstepの観測としてverifyが再観測する。非ゼロ終了itemは `unknown`、`-resolve applied` はper-item結果を畳めないため拒否、`not-applied` で全item再実行。`outputs`/`shell` は拒否、1〜100 item。`itemsFile` は前段stepが実行時に生成してもよい。(#9195, #9220, #9228, #9233)
- **並列EKI委任の観測**: 同一bounded parallel levelの複数 `eki` stepはstepごとに別Task受理として記録し、`delegated`/`partial` のまま実行成功へ昇格させない。`observe` はTaskごとに状態・結果経路を照会し、`externalEffect=unknown`・`acceptancePromotedToExecution=false` を記録する。(#9156, #9169)
- **非業務ワークロードの参照例**: 決定的な数値shardのmap/reduce例を、独立計算の期待値と照合する。shardが出力後に失敗したケースを `applied` で引き継ぎ、reduceが12 shardを読めることを固定する。(#9154, #9161)
- **実測**: 4つの独立500ms stepの壁時計時間を `maxParallel=1` と `4` で測った記録（負荷ありホスト、制御されたベンチマークではない）。(#9171)
- **実測（fanout）**: 8 item × 250ms を `itemsParallel=1` と `4` で、事前ビルドCLIにより5回ずつ測った。直列中央値2.78秒、4並列中央値0.99秒（同ホスト・他の開発作業が並行。制御されたベンチマークではない）。(#9247)

## 実測・試験で固定していないこと（主張しない）

- 製品入口への昇格、製品CLIの正本、常駐スケジューラ、Host間排他。参照 runner は製品ではなく、`tick` は一回分の入口に留まる。
- EKIのWorker配送・Task実行・結果受領・業務結果への昇格。pinned契約は `parameters` を配送せず `effect_mode=none` のみ。
- 分散worker・複数hostでの実行、科学計算/生成AIの実運用性能、実DB/EKIを含む性能。
- Jobの標準業務部品と意味バインディングの製品実装。RunPlan標準部品入力の縦断受入は #9136/#9141 の担当で、このレーンは重複実装しない。
- `fanout` item がitemディレクトリ外へ書くパスは並列衝突検査の対象外。再実行の安全はprogramの冪等性に依存する。

## Owner判断待ち・別担当

- 製品入口とスケジューラ所有: #8826（正本は `tei run-plan`、常駐スケジューラは新設しない、jobflowは当面test-only、という所有者判断が記録されている。EKI委任経路は契約版の更新待ち）。
- run-planのconcurrency既定値とsingletonの意味: #9028（所有者判断待ち。#9106で開始前検査とHost排他責務の区別は文書化）。
- 標準業務部品の意味的バインディングとRunPlan/Command/PostgreSQL保存の縦断受入: #9136 / #9141。
- 無人実行の判定源のない規則: #6962（別セッションのPRが進行中）。

## 追記（2026-12-19 後半の統合）

- `resume -dry-run` の `pendingDetails` に EKI受理task id・宣言出力の観測・fanout item件数を載せ、lookup 行で `items=<成功>/<全体> unknown=<n> not-run=<n>` を出す。(#9188, #9251)
- fanout の verify は集約 `items.json` に加えて各itemの stdout/stderr の digest/byte数を再観測し（`fanout-items:<step>`）、再開時の carried 検証も同じ一致を要求する。集約の item は index 順。この検査は step kind が fanout のときだけ適用する（通常の command が `items` 名の出力を持つ場合の誤適用を修正）。(#9220, #9228, #9233)
- `itemsFile` は前段stepが実行時に生成できる。空配列・101件・`JOBFLOW_ITEM_JSON` の env 上書きは定義時または step failed として拒否され、README の 1..100 と runner 所有 env の境界と一致する。(#9233, #9272)
- `tick` は `catchUp=false` で最新1回だけを選び、未確定の古い occurrence は予定選択から外れ得るが status/journal の履歴には残る。この区別を回帰試験で固定した。(#9265)
- handoff 文書の索引・status.md・README の説明を上記に合わせて更新した。(#9243, #9265, #9270)

## 追記（2026-12-19 時点の状態）

- #9141（RunPlan標準部品入力からPostgreSQL保存までの縦断受入）はこの文書作成時点で open。CIの結果と merge 状態は別途確認する。このレーンは実装しない。
- #9028（run-planのconcurrency既定値とsingletonの意味）は所有者判断待ちのまま。jobflow は `singleton` の原子的排他を主張しない。
- #8826 に参照レーンの次増分（test-only維持／製品入口昇格／EKI契約更新待ち／#9136/#9141接続）の Owner 判断依頼を記録した。
## ローカルでの確認

```text
go test ./tools/reference-job-workflow ./tools/reference-job-workflow/cmd/jobflow -count=1
go test ./tools/repository-plan-check -count=1
go run ./cmd/tei ael check -root . -format text
```

この文書は test-only 参照実装の到達点であり、製品の性能・配備・分散実行・EKI実行の証拠ではない。

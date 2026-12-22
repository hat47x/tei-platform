# reference-productivity-benchmark（#2018）

[生産性ベンチマーク手順](../../plan/design/PRODUCTIVITY_BENCHMARK_PROTOCOL_2026-10.md)のrunを記録・集計するReferenceです。比較の実行、被験者の割当て、結果の主張は行いません。

```text
go run ./tools/reference-productivity-benchmark/cmd/tei-productivity-benchmark \
  record -input run.json -out runs/

go run ./tools/reference-productivity-benchmark/cmd/tei-productivity-benchmark \
  aggregate -dir runs/

go run ./tools/reference-productivity-benchmark/cmd/tei-productivity-benchmark \
  plan -tasks tools/reference-productivity-benchmark/testdata/tasks.json

go run ./tools/reference-productivity-benchmark/cmd/tei-productivity-benchmark \
  coverage -tasks tools/reference-productivity-benchmark/testdata/tasks.json -dir runs/
```

`testdata/tasks.json`は、#2018の4タスク（マスタ追加、検証変更、Target変更、承認・取消）を開始状態・完了条件・禁止変更とともに定義します。`plan`は定義を検証し、`coverage`は4タスク×3方法×3回のrunが揃っているかを確認します。

## run

```json
{
  "schema": "tei.reference.benchmark-run/v0",
  "taskId": "add-master",
  "method": "tei",
  "runIndex": 1,
  "startedAt": "2026-10-19T00:00:00Z",
  "endedAt": "2026-10-19T00:10:00Z",
  "environment": {
    "os": "linux",
    "cpu": "x86_64",
    "memory": "16GB",
    "network": "offline",
    "model": "none",
    "tools": "go1.26"
  },
  "metrics": {
    "ttfwcSeconds": 60,
    "humanInterventions": 1,
    "revalidationRequired": 4,
    "revalidationRun": 2,
    "acceptedProposals": 1,
    "rejectedProposals": 0,
    "changedFiles": 3,
    "generatedArtifacts": 1
  },
  "completion": {
    "met": true,
    "evidence": ["tests pass"]
  },
  "unresolved": []
}
```

- `method`は`conventional`・`lowcode`・`tei`。
- `runIndex`は1〜3。1タスクにつき各方法3回を集計対象とする。
- `ttfwcSeconds`は開始から最初の動作確認までの秒数。完了した試行では正の値が必要で、記録したdurationを超えない。動作確認に至らなかった試行は `completion.met: false` とし、`ttfwcSeconds` を省略する。`endedAt` には中断・打切りの時刻を入れ、理由は `unresolved` に残す。
- 人間の介入、再検証の対象数と実行数、受理・却下された提案、変更file、生成物を記録する。
- 完了条件を満たした場合は、evidenceを1件以上持つ。
- 不明点は`unresolved`へ残し、空の成功へ潰さない。

## 記録

`record` は同じ `taskId`・`method`・`runIndex` のJSONを既存の記録へ置き換えません。別の試行を同じ番号で再提出した場合はエラーにして、先に保存した証拠を残します。記録は集計対象の `.json` 走査から除外される一時ディレクトリで完成させてから公開するため、部分JSONは集計に現れません。POSIXでは一時ディレクトリを `0700`、記録ファイルを従来どおり `0644` にumaskを適用して作ります。Windowsでは一時ディレクトリのACLは親から継承されます。出力先は最終記録と同じファイルシステムに一時領域を置ける必要があり、ハードリンクを作れないファイルシステムでは失敗します。失敗時は出力先に残った `.json` を削除せず、内容を確認してください。壊れた既存記録なら隔離した後で再記録し、有効な記録なら新しい試行番号を使います。`run record published ... durability is unconfirmed` のエラーは、完全なJSONが既に見えているが、ディレクトリエントリの同期が確認できなかった状態です。先にそのファイルを元入力と照合し、同じ番号をすぐ再送しないでください。

## 計画とcoverage

`testdata/tasks.json`は4タスクを定義します。各タスクは開始状態、完了条件、禁止する変更を持ちます。

`coverage`は、run directory内のrunを検証し、タスク×方法×runIndexの不足を`missing`へ記録します。同じタスク・方法・`runIndex`のrunが複数あれば、別試行に数えずエラーにします。1つでも不足があれば`complete=false`となり、コマンドは終了コード1を返します。

計画の検証は、4タスク、一意なtask id、開始状態・完了条件の存在を確認します。計画を満たさないrunや、計画にないtaskのrunは拒否します。

## 集計

`aggregate`は1つのtaskについて、3方法それぞれ3 runを要求します。TTFWC、人間の介入、再検証の実行数・対象数の中央値・最小・最大を出します。

各方法について `runIndex` 1・2・3 がそれぞれ1件必要です。ファイルが3件あっても、同じ `runIndex` が重複していれば集計せず、エラーにします。中央値と範囲は記録の要約であり、統計的有意差や一般化を示しません。

`completion.met` が `false` の試行が一つでもあれば、時間が記録されていても、`aggregate` は該当する試行を示してエラーにします。未完了の試行は記録として残し、完了した試行のTTFWCに混ぜません。記録の有無を確認する `coverage` と、完了時間を扱う `aggregate` は別です。

## 守っている境界

- runの記録と集計だけを行い、比較を自動実行しない。
- 結果を生成・捏造しない。fixtureと実測を区別する。
- 単一のrunや3 run未満を、生産性の証拠として扱わない。
- 環境・モデル・ツール・完了条件の差を記録し、結果の解釈に必要な文脈を落とさない。
- 手法の優劣を、このtoolだけで判定しない。
- `coverage.complete=true`はrunが揃ったことだけを示し、結果の妥当性や生産性の向上を示さない。
- 計画の4タスクはプロトコル上の定義であり、実runの結果ではない。

## 未実装

- 被験者割当て、順序のランダム化、学習効果の統制。
- 実行時間の自動計測、画面操作の記録。
- 統計検定、信頼区間、欠測の補完。
- 4タスク・3方法の実runと、#2018への結果記録。

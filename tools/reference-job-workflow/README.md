# reference-job-workflow: バッチ・ETL・ジョブ・ワークフローの参照実装

決定的な ETL スライス・OS コマンド・`tei` CLI・EKI の Task 受理を、**一つのジョブ定義**の依存グラフとして順に実行する参照実装です。CLI は `design`・`run`（別名 `execute`）・`resume`・`verify`・`status`・`operate`・`tick`（スケジューリング）・`eki-diagnose`・`eki-observe` を持ちます。

**製品パッケージではありません。** ここでの合格は、業務結果の受理・Consumer の実読取・EKI Task の実行完了を意味しません。

## 何を作らないか

- **第二の ETL エンジン・第二の型システム**: ETL は既存の [`reference-etl-batch-slice`](../reference-etl-batch-slice/) を同一プロセスで呼びます。読み取り・Filter・Convert・Aggregate・品質ゲート・公開・manifest の規則はあちらが正本です。
- **第二のワークフロー意味**: ジョブ定義が運ぶのは「既存の入口をどの順に呼ぶか」と「いつ実行するか」だけです。業務手順や承認の意味は持ちません。
- **第二のスケジューラ**: `tick` は「いまどの occurrence が期限か」を決めて実行する一回分の入口です。常駐デーモン・時刻補正・通知は持ちません。配備先の cron・タスクスケジューラ・監視が `tick` を呼びます。
- **第二の権限・Receipt 正本**: EKI の Task/Lease/結果受理、`tei` の Grant/Effect はそれぞれの既存 Owner のままです。

## 使い方

```text
go run ./tools/reference-job-workflow/cmd/jobflow design -spec job.json -base-dir . -json
go run ./tools/reference-job-workflow/cmd/jobflow run    -spec job.json -journal run-journal.jsonl
go run ./tools/reference-job-workflow/cmd/jobflow execute -spec job.json -journal run-journal.jsonl   # run と同じ入口
go run ./tools/reference-job-workflow/cmd/jobflow resume -spec job.json -journal run-journal.jsonl
go run ./tools/reference-job-workflow/cmd/jobflow resume -spec job.json -journal run-journal.jsonl -dry-run   # 判定だけ。実行も追記もしない
go run ./tools/reference-job-workflow/cmd/jobflow verify -spec job.json -journal run-journal.jsonl -run-key <key>
go run ./tools/reference-job-workflow/cmd/jobflow status -journal run-journal.jsonl
go run ./tools/reference-job-workflow/cmd/jobflow operate -spec job.json -journal run-journal.jsonl -state-dir .jobflow-state
go run ./tools/reference-job-workflow/cmd/jobflow tick   -spec job.json -journal run-journal.jsonl -state-dir .jobflow-state -dry-run
go run ./tools/reference-job-workflow/cmd/jobflow eki-diagnose -spec job.json -contract <eki openapi.json>
go run ./tools/reference-job-workflow/cmd/jobflow eki-observe -submission <run>/steps/<id>/eki-submission.json -url <ekicontrol> -json
```

終了コード: `0` = 完了、`3` = 実行したが完了でない／拒否、`2` = 引数エラー、`1` = 実行エラー。`-json` を付けると、各入口は一つの JSON 文書を返します。

## ジョブ定義

`schemaVersion` は `tei.reference.job-workflow/v0` のみです。未知の欄は拒否します（黙って無視された `retries` が実行と食い違わないため）。

```json
{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "orders-etl",
  "revision": "1",
  "runKey": { "source": "fixed", "value": "daily-1" },
  "schedule": { "kind": "interval", "every": "24h", "overlap": "forbid" },
  "steps": [
    {
      "id": "summary",
      "kind": "etl",
      "workspace": "examples/etl-first-slice/workspace",
      "input": "examples/etl-first-slice/input/orders.tsv",
      "rates": "examples/etl-first-slice/input/rates.tsv",
      "expected": "examples/etl-first-slice/expected/order-summary.tsv",
      "rateBaseCurrency": "JPY",
      "rateFiscalYear": 2026,
      "rateMonth": 4,
      "outDir": "{{runDir}}/etl",
      "outputs": [{ "name": "summary", "path": "{{runDir}}/etl/order-summary.tsv" }]
    },
    { "id": "toolchain", "kind": "command", "dependsOn": ["summary"], "program": "go", "args": ["version"] }
  ]
}
```

| 欄 | 意味 |
| --- | --- |
| `runKey` | `fixed`（同じ値）か `business-date`（occurrence の現地日付）。同じキーの実行は一つの run として扱い、再開判定はこのキーで引く |
| `schedule` | `manual`・`interval`（`every` と `timeZone` が必須）・`daily`（`at` と必須の `timeZone`）・`cron`（5欄の式と必須の `timeZone`）。`catchUp` は取りこぼした occurrence を全部実行する（既定は最新だけ）。`overlap` は `forbid`（既定、ロックを取る）か `allow` |
| `dependsOn` | 依存する step ID。循環・未知の ID は設計時に拒否 |
| `limits.maxParallel` | 省略・`0`・`1` は直列。`2..32` は依存レベル内の局所並列上限。値は定義 digest に含まれ、再開時の変更は `DEFINITION_CHANGED` |
| step `kind` | `etl`・`command`・`tei`・`eki` |
| `outputs` | その step が作るはずのファイル。無い・digest が変わった場合は verify が問題として名指す |
| `itemsFile`（fanout） | item 集合の JSON 配列。各 item はオブジェクトで、`args` 配列は step の argv に足され、オブジェクト全体が `JOBFLOW_ITEM_JSON` でプログラムへ渡る |
| `itemsParallel`（fanout） | この step 内で同時に走らせる item 数の上限（`0` は run の `maxParallel`、直列時は 1。最大 32） |

### テンプレート

パス・引数・環境値に使えるのは次の閉じた集合だけです。未知の `{{...}}` は拒否します。

`{{runKey}}` `{{runDir}}` `{{artifactDir}}` `{{baseDir}}` `{{stepID}}` `{{attempt}}` `{{specRevision}}` `{{businessDate}}`

### 相対パス

定義ファイルのディレクトリ（`-base-dir` で変更可）を基準に解決します。`..` で基準ディレクトリの外へ出るパスは拒否します。絶対パスはそのまま使います。

## 実行と journal

- 実行は `runDirRoot/<runKey>/attempt-<n>/` に書きます。ETL の公開ディレクトリは step の `outDir` です。
- 履歴は `-journal` の JSON Lines です。1 attempt は開始時・有界な実行群の前後・最終 verdict の複数レコードとして追記され、各追記は `fsync` します。途中で落ちた場合、開始済みの記録は `running` のまま残り、未開始の後続chunkは `not-reached` です。
- `-journal` は必須です。履歴の無い実行は、後の attempt が何が起きたかを知れません。`status` の各行は、最後の記録に running・unknown・delegated の step があれば `resolve=` でその step ID を名指します（件数だけでは照会の宛先になりません）。これは再開前に照会すべき step の提示であり、解決の代行ではありません。`operate` の履歴行も同じ `pendingSteps` を持ち、テキストの行にも `resolve=` を出します。
- 同じ run key の既存 attempt がある場合、`-resume` なしでは拒否します（完了済みの再実行も拒否）。`-resume` は定義 digest（意味の版）が同じときだけ進みます。`description` は digest に入らないため、説明文の修正だけでは再開を妨げません。
- 同じ journal に対して同時に走れる attempt は一つです（`<journal>.run.lock`、`O_EXCL`、24時間で stale）。tick のスケジュールロックとは別です。
- journal の末尾が書き込み途中で切れた場合、その末尾の不完全な1行だけを読み飛ばします。それ以外の壊れた行は履歴の破損として拒否します。
- `limits.maxDuration` は実行全体の期限として実際に適用されます（step の `timeout` との短い方）。`limits.maxParallel` は省略・`0`・`1`なら直列、`2..32`なら依存レベル内の上限です。この値は定義digestに含まれ、resume時に変えると`DEFINITION_CHANGED`になります。

`maxParallel` は一プロセス・一 attempt 内の実行上限であり、worker pool・分散実行・Host間排他ではありません。`design` と `run` は `execution.mode` と実効上限を返します。並列化では宣言済みファイル出力およびETL公開ディレクトリの同一/入れ子衝突を開始前に拒否します。パス比較は既存の symlink prefix を解決し、Windows の未作成 leaf output 同士は事前に同一性を証明できない場合に安全側で衝突扱いにします。独立stepは固定幅chunk単位で `running` と結果をjournalへfsyncし、失敗後はchunkの兄弟を待って後続chunk/依存レベルを開始しません。停電・kill時に `running` 記録のstepは副作用が不明としてresumeで解決が必要です。


### 再開の規則

| 記録 | `-resume` の答え |
| --- | --- |
| `complete` | 拒否（`RUN_COMPLETED`） |
| 定義 digest が違う | 拒否（`DEFINITION_CHANGED`） |
| step が `unknown`（効果が適用されたか不明） | 拒否。`-resolve <step>=applied\|not-applied` で解消したときだけ進む。`applied` は再実行せず引き継ぐが、宣言出力がある場合は前 attempt の出力観測記録と、期待パスでの現在の digest・byte 数がすべて一致する必要がある。証拠が欠落・読取不能・変更済みなら `OUTPUT_CHANGED` で拒否し、解決指定で証拠を作らない |
| step が `running`（効果の直後に落ちた） | コマンド等は `unknown` と同じく照会が必要。ETL の純粋変換だけは安全に実行し直す |
| step が `succeeded` | 出力を再観測し、digest・byte 数が一致したときだけ引き継ぐ。変わっていれば拒否（`OUTPUT_CHANGED`） |
| step が `failed` | その step から実行し直す |

`-dry-run` は実行・journal 追記・lock 取得をせず、再開判定だけを返します。判定は `-resume` と同じコード（`decideResume`）を使うため、preview が `would-resume` と言い実行が拒否する、という食い違いを作りません。応答は `carried`・`restart`・`pendingResolutions` を名指しし、`pendingResolutions` は照会すべき step の提示であって解決の代行ではありません。`pendingDetails` は各 step について前 attempt が実際に記録した観測（status・exit code・宣言出力のパスと digest・EKI の受理 task id）を返します。fanout step では集約から item の件数（全体・実行済み・成功・失敗・unknown・未実行）も `fanoutItems` として返し、CLI テキストは `items=<成功>/<全体> unknown=<n> not-run=<n>` を出します。これらは照会を始めるための手掛かりであり、効果が適用されたことの証明ではありません。記録が無ければ `no-prior-attempt`（attempt 1 から始まる）を返します。

## step の意味と状態

| kind | 何をする | 成功の意味 |
| --- | --- | --- |
| `etl` | `reference-etl-batch-slice` を同一プロセスで実行し、公開一式を `VerifyPublished` で読み戻す。`expected` があれば独立期待と digest 比較する | スライスの verdict が `complete` で、公開一式が読み戻せた |
| `command` | argv ベクトルで外部プログラムを実行する（`shell` を明示した場合だけシェル経由）。stdout/stderr をファイルに残す | 終了コード 0 で、宣言した出力が観測できた |
| `tei` | `-tei-binary`（既定 `tei`）で `tei` の既存入口を呼ぶ | 終了コード 0 |
| `eki` | EKI の `POST /v1/tasks` に Task を送り、**受理**を記録する | 受理であり、実行ではない（状態 `delegated`） |
| `fanout` | item ファイルの各オブジェクトごとに同じプログラムを実行する。item ごとの argv・終了コード・stdout/stderr・状態を item ディレクトリに残し、step の観測としては `items.json` 集約だけを記録する | 全 item が exit 0 で、その aggregate が再観測できる（item は業務結果ではない） |

`command` の非ゼロ終了とタイムアウトは `unknown`（効果が適用されたか不明）として記録します。ゼロ以外を「適用されていない」と丸めません。タイムアウトはプロセスツリーごと止めます。`shell: true` は `program` を持てず、引数は一つの文字列だけです（Windows は `cmd /C`、それ以外は `sh -c`）。`eki` の `delegated` は依存する後続 step を進めず、run 全体は `partial` になります。

### fanout（item 集合の並列実行）

`fanout` は「同じプログラムを、宣言した item 集合の数だけ実行する」step です。item 集合はデータであり、第二の DSL ではありません。

```json
{"id":"shards","kind":"fanout","program":"python","args":["job.py"],
 "itemsFile":"{{baseDir}}/shards.json","itemsParallel":4,"timeout":"10m",
 "env":{"TASK":"shard"}}
```

- `itemsFile` は JSON 配列で、各要素はオブジェクトです。要素の `args` 配列は step の `args` の末尾へ足されます。要素全体は `JOBFLOW_ITEM_JSON`、添字は `JOBFLOW_ITEM_INDEX` として子プロセスへ渡ります。
- `itemsParallel` はこの step 内の同時実行数です（`0` は run の `limits.maxParallel`、直列時は 1）。item は固定幅 chunk で走り、ある chunk に失敗・unknown が出たら兄弟を待って後続 chunk を開始しません。未実行 item は `items-not-run` として集約に残ります。
- item の非ゼロ終了は `unknown`（効果が適用されたか不明）です。step 全体は、unknown item があれば `unknown`、起動できない item だけなら `failed`、全 item が終了 0 なら `succeeded` になります。集約 `steps/<id>/items.json` が step の唯一の宣言外観測で、verify はその digest と、集約が item ごとに記録した stdout/stderr の digest・byte 数も再観測します。集約の `items` は index 順に並べます。item ごとの stdout/stderr は `steps/<id>/items/<index>/` に残ります。
- `outputs` は宣言できません（一つの宣言パスがどの item の出力か決まらないため）。`shell` も受け付けません。item は 1〜100 個です。`design` は `itemsFile` の内容（item 数・形・範囲）を実行前に検査せず、実行時に読むことと 1..100 の境界を warning として返します。`env` に `JOBFLOW_ITEM_INDEX`／`JOBFLOW_ITEM_JSON` を書くことはできません（runner が item ごとに決めます）。item が item ディレクトリの外へ書くパスは、宣言出力ではないため並列レベルの衝突検査の対象外です。
- 再開では、success の step は集約と item ごとの stdout/stderr の再観測が一致するときだけ引き継ぎ、unknown の step は照会が必要です。`-resolve <step>=applied` は拒否します。item ごとの結果を一つの「適用済み」へ畳めないためで、`not-applied` を指定すると全 item を実行し直します（再実行の安全はプログラム側の冪等性に依存します）。
## 検証（verify）

`verify` は journal の最終 record を主張として読み、次の検査を**別々の答え**として返します。

1. journal の record が在るか
2. 現在の定義 digest が record のものと一致するか（`-spec` 指定時）
3. record が挙げた出力が、いま同じ digest・byte 数か
4. ETL step の公開ディレクトリが `VerifyPublished` で読み戻せるか（manifest・member・世代・record の束縛）
5. run の verdict が `complete` か（失敗した attempt は、出力がたまたま一致しても `ok` にしない）
6. `-run-dir` を指定したとき、record の run ディレクトリと一致するか

`-spec` を省いた場合は定義 digest の照合をしないので、`unchecked` に `definition-not-compared` を残します。`-journal` と `-run-key` は必須です（run ディレクトリだけでは、照合できる主張がありません）。`fanout` step の集約（`items.json`）がある場合、verify は集約の digest に加えて、集約が記録した各 item の stdout/stderr の digest・byte 数も再観測し、`fanout-items:<step>` として別の答えを返します。集約だけが一致しても item の出力が変わっていれば `ok` にしません。

**公開一式の読み戻しは Consumer の実読取ではありません。** また verify は EKI Task の実行や `tei` の業務結果を確認しません。

## スケジューリング（tick）

- `interval`: 前回の occurrence から `every` ごと。状態が無ければ「いま」を 1 回。
- `daily`: `timeZone` の現地時刻 `at`。`catchUp` が false なら最新の 1 回だけ。初回も最新 1 回（履歴の全再生はしない）。
- `cron`: `timeZone` で評価する5欄の式（分 時 日 月 曜日）。`*`・数値・範囲・`*/n`・カンマ列挙・月名/曜日名を受け、秒の欄は拒否します。マッチする分だけが occurrence です。
- `manual` は `tick` が拒否します。
- 重なり: `overlap=forbid` は `state-dir/jobflow.lock` を `O_EXCL` で取ります。取れなければ occurrence を `skipped` として報告し、失敗にはしません。`-stale-after` を超えたロックだけを stale として取り替えます。
- 状態は `state-dir/schedule-state.json` に原子的に書きます（`tmp` → `rename`）。
- **選択は日付カーソルです。** `tick` は前回の occurrence と `catchUp` から due を選びます。状態が無い初回と `catchUp=false` は最新の取りこぼし1回だけを選び、履歴を全再生しません。
- 失敗した occurrence では状態を進めません。ただし**次の `tick` が必ず同じ occurrence を選ぶとは限りません**。選択規則が最新1回へ切り詰める場合、未確定の古い occurrence は選択から外れ得ます。未確定の occurrence の存在は `status`/journal で別に確認し、業務日付を明示した呼び出しや operator の照会で解消します。この選択規則を、未確定回を見失わないことの証明にはしません。
- `tick` の状態・表示・終了コードは、業務完了の証拠ではありません。unknown 効果が残る occurrence は、operator が照会で解消するまで進めてはなりません。
- `tick` はデーモンではありません。`-now` で評価時刻を固定でき、`-dry-run` は実行せず due だけ返します。

## EKI 連携

`eki-diagnose` は EKI の外部 OpenAPI 文書を読み、**文書自身の言葉**から次を判定します。

- `POST /v1/tasks` があるか、Bearer 認証が宣言されているか、`Idempotency-Key` が必須か
- `TaskRequest.parameters` が Worker へ配送されると書かれているか（pinned 版は「配送しない」と書いている）
- `reliability.effect_mode` の enum（pinned 版は `none` のみ）

`eki` step は `EKI_CONTROL_URL` と `EKI_CONTROL_TOKEN`（または `-eki-url`／`-eki-token-env`）で Control Plane に `POST /v1/tasks` し、`202 TaskAccepted` の `task_id`・`status`・`request_fingerprint` を `steps/<id>/eki-submission.json` に残します。`Idempotency-Key` は `job id + revision + step id + run key` の digest から作り、再試行でも同じ Task に収束させます。`eki` step は契約が必須とする五つの resource 上限（`cpuMillis`・`memoryBytes`・`wallSeconds`・`outputBytesMax`・`networkBytesMax`）を全部宣言しなければ設計時に拒否されます（この runner は予算を発明しません）。

`eki.observe` を宣言すると、受理後に Task の公開状態を `timeout`・`interval` で照会し、最後に結果経路を一度だけ読み、`steps/<id>/eki-observation.json` に記録します。状態が terminal に届かない場合も結果経路を一度読みます（`409 RESULT_NOT_READY` は「まだ結果が無い」という事実で、推測より強い）。観測結果は `externalEffect: unknown`・`retryPolicy: lookup_first`・`acceptancePromotedToExecution: false` を持ち、**観測しても step の状態は `delegated` のまま**です。`eki-observe` は保存済みの受付票だけから同じ照会をやり直す単独入口です。

**この版で正しくないこと:**

- `parameters` を持つ step は設計時に拒否します。EKI は受理するが Worker へ配送しないため、入力の無い Task を「同じ仕事」として送らないためです。
- `effect_mode` は `none` のみです。業務効果を持つ仕事は EKI へ載せません。
- EKI の受理は実行でも結果でもありません。`completed` の Task も `AcceptedResult` を意味せず、pinned 版の起動経路は結果受理に接続されていません。したがって `eki` step の状態は `delegated` で、run は `partial` です。
- `parameters` 配送の契約版が公開されたら、`EKIRequestFromStep` と `DiagnoseEKI` の判定を更新してください。

## 実 EKI Control Plane での観測（2026-12-14）

`eki-control`（EKI Fabric `256feb8` のビルド）を `127.0.0.1:18443` で起動し、静的 Bearer token の試験用 profile で実際に `POST /v1/tasks` を送りました。結果は次のとおりです。

- `202 TaskAccepted`、`task_id` は `tsk_bced5479afb04962ed87f1dbcf829ea3`、`status` は `queued`、`request_fingerprint` は `sha256:9aecb470…` を観測。
- jobflow の run は `partial`、`eki` step の状態は `delegated`。受理記録 `steps/delegate/eki-submission.json` は `httpStatus: 202` と `acceptanceIsNotExecution: true` を持つ。
- 初回の送信は `400 INVALID_TASK_REQUEST resources... are required` で拒否され、5つの resource 上限が契約上必須であることを実測しました。runner は全欄の宣言を要求するようになりました。
- **観測していないこと**: Worker への配送、固定コマンドの実行、`ResultClaim` の受理、Task の `completed` への遷移、結果 body の取得。pinned 版の起動経路は結果受理に接続されていません。

### 受理後の状態照会（2026-12-15）

同じ `eki-control`（`127.0.0.1:18443`）に対し、`observe` を宣言した `eki` step を実行しました。

- `202 TaskAccepted` の後、公開状態を10回照会し、`queued` のまま terminal に届かないことを観測（Worker を配備していないため）。
- 状態が terminal でないまま期限に達した後、結果経路を一度読み、**`409 RESULT_NOT_READY`** を記録。
- step は `delegated`、run は `partial`。観測記録は `externalEffect: unknown`・`retryPolicy: lookup_first`・`acceptancePromotedToExecution: false`。後続 step は起動しない。
- `501`（結果経路を持たない配備）と terminal 後の `409 RESULT_NOT_AVAILABLE` は合成試験で固定し、実配備では 409 の経路を実測した。

### 結果照会の語彙は外部呼出しの照会語彙と対応しない（2026-12-16）

`tei external-call` の照会は**三語**（`lookup-observed`・`lookup-not-found`・`lookup-error`）で答え、`lookup-not-found` は「その同一性で何も送っていない」を意味します。EKI の結果経路の答えはこれに対応しません。

- 受理（`202`）で Task ID ができた後は、結果経路が何を答えても「何も送っていない」は起こりません。
- `409 RESULT_NOT_READY`（terminal 前）・`409 RESULT_NOT_AVAILABLE`（terminal だが受理済み結果なし）・`501`（結果経路が無い配備）は、いずれも**結果が確定していない**という事実で、互いに異なる答えですが `lookup-not-found` ではありません。
- `200` の結果は「答えが届いた」であり、業務効果の成立ではありません（`externalEffect: unknown` のまま）。

したがって EKI の結果を外部照会の三語へ写すことはしません。写すと、受理済みの仕事を「未送出」として再実行へ解放する経路ができてしまいます。この非対称は `eki_observe_test.go` の性格づけ試験で固定しています。

## 実 tei CLI での観測（2026-12-14）

`go build ./cmd/tei` で作った実バイナリを `-tei-binary` に指定し、`tei` step として `tei validate -workspace examples/etl-first-slice/workspace -json` を実行しました。

- 1回目は binary の相対パスが step の `dir`（既定は定義ディレクトリ）から解決され、`fork/exec` で起動できませんでした。状態は `failed`・`effectState: not-applied` で、効果は無いと記録されました。
- `-resume` の2回目は `-tei-binary` を絶対パスにして起動し、終了コード 0、stdout 799 bytes を観測しました。stdout の JSON は `ok:true`、`worldFingerprint` `sha256:8e8e6fdf…` を持ちます。
- **観測していないこと**: この `tei` step の合格は validate の読み取り結果であり、Model の意味受理・書込み・生成物の配布ではありません。

### 実 PostgreSQL を要する `tei run-plan` step（2026-12-15）

使い捨てPostgreSQL（`initdb`・trust認証・loopback）に `sales.order` の物理表を3行作り、その表へ永続化マッピングを持つ一時Workspaceで、`tei` step から次を実行しました。

```text
tei run-plan -workspace <fixture> -run-plan monthly_close \
  -business-date 2026-10-15 -time-zone Asia/Tokyo \
  -output-dsn postgres://postgres@127.0.0.1:<port>/<db>?sslmode=disable
```

- 終了コード 0、stdout の JSON は `ok:true`、`outputRows: [{"data":"sales.order","rows":3}]`、`outputReport` は3行を報告。
- jobflow の run は `complete`、step は `succeeded`。DB接続は step の標準出力として観測され、jobflow自身はDBを読み書きしない。
- **観測していないこと**: 実運用DB、書込み、`-execute` 経路、EKIの実行結果。3行はこの試行のfixtureが作った表である。

## 汎用ワークロードの参照例（map/reduce）

業務バッチ以外にも同じ機構が使えることを示す参照例が `examples/map-reduce/job.json` です。12 個の決定的な数値 shard を `limits.maxParallel=4` で並列に処理し、依存する reduce step が shard の件数を確認して合計を書きます。業務データ・DB・外部 Effect は扱いません。

```text
go run ./tools/reference-job-workflow/cmd/jobflow run \
  -spec tools/reference-job-workflow/examples/map-reduce/job.json \
  -journal /tmp/map-reduce.jsonl -run-dir-root /tmp/map-reduce-runs
```

- 合計の期待値は `mapreduce_example_test.go` が独立に計算します（example program の自己申告を使いません）。
- `TestMapReduceResumeCarriesAnAppliedShardAfterAPartialFailure` は、shard が出力を書いた後に失敗したケースを再現します。`-resolve <step>=applied` は前 attempt の宣言出力の観測と現在の再観測が一致するときだけ引き継ぎ、成功の受領記録が無いことを「未適用」とみなしません。
- ここで示すのは DAG・bounded parallel・journal・出力証拠・再開の参照実装上の動作です。分散 worker、複数 host の排他、EKI の実行結果、科学計算や生成AI処理の実運用性能は主張しません。
- **試行を跨ぐ出力**: `{{artifactDir}}` は同じ run key の全 attempt で同じディレクトリ（`runs/<runKey>/artifacts`）を指します。carried step が前 attempt で書いた宣言出力を、再開した attempt の後続 step がこの placeholder 経由で読めます。例の shard と reduce は `{{artifactDir}}` を使うため、失敗した shard を `applied` として引き継いだ後も reduce が12 shard を読めます。
  - 注意: 同じ attempt でも retry は同じ場所へ書き換えます。effect step の証拠保持はこの placeholder ではなく、journal の観測記録と `verify` の再観測に依存します。既存出力と異なる byte を書く step を再実行すると、carry は `OUTPUT_CHANGED` で拒否されます。
## この版で未実施のこと

- EKI Task の実行完了・結果 body の受領・業務結果への昇格（受理の観測まで。`eki-control` を起動しての 202 は上で実測済み）
- メッセージ・OData・REST からの取得、差分・増分、ストリーミング
- 常駐スケジューラ、通知、保持期限、同時実行の公平分配

## 独立 Expected と試験

`examples/etl-first-slice/expected/order-summary.tsv` は実装出力から作っていません。`TestRunETLPublishesAndMatchesTheIndependentExpected` が、実スライスの公開一式と手書き期待の digest 一致を固定します。ほかに、定義の閉じた文法、循環、未知テンプレート、EKI parameters の拒否、完了 run の再開拒否、出力改変の検出、unknown 効果の再開停止と `-resolve`（`applied`／`not-applied` の両方）、running 記録の安全側の扱い、run ロック、`maxDuration`、末尾が切れた journal、失敗 attempt の verify 拒否、日次/interval/cron tick の取りこぼしと失敗時の状態非前進、重なりロック、EKI 受理の `delegated`／`partial`、202 に必須欄が無い場合と 401 の unknown 記録、`observe` の terminal／409／501／状態期限切れ後の結果照会、受理が実行へ昇格しないことを試験しています。

```text
go test ./tools/reference-job-workflow -count=1
```

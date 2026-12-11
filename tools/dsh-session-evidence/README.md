# DSH Session Evidence ツール（TEI #2509 / TAI #168 検証基盤）

外部AIハーネス **DeepSeek Harness（DSH）** からTEI Product CLIを実呼び出しする
H2（Tool-only）／H3（Product Skill付き）比較試験の**証拠を取得・相関・分類**する
小さなツール群です。TAI #168／SK-02 Runbook §19〜§24の実行票に対応し、
**新Runner・独立Verifier・共通Permission Engine・第二Oracleは作りません**。

## 構成

| ファイル | 役割 |
| --- | --- |
| `build-participant-root.mjs` | 参加者Sessionに見せる**唯一の内容**（固定バイナリ・公開Workspace byteコピー・固定Task・H3はProduct Skill）を組み、digestのmanifestを書く。pin不一致は**build拒否** |
| `sync-participant-slot.mjs` | 各Session前に、固定slotパスへステージング内容を**検証済みコピー**（byte digest・件数の全件照合。腕残留は拒否） |
| `run-dsh-session.mjs` | 独立したDSH Sessionを1本起動し、CLI・起動引数・cwd・exit code・stdout/stderr（byte digest）・Session ID・usage・最終回答・永続Session Logを1件のrun記録に束縛する。`--collect-only`で保存済み証拠から再構成できる |
| `collect-session.mjs` | 永続Session Log（`session.v4.jsonl.zstd`）の**全zstd frame**を展開し、Tool call↔resultのcallId相関、TEI argv分類（PowerShell変数・call operator対応）、Skill Tool呼出し、切詰め・混在stderr・exit suffixの判別、model identity（provider解決後model）、Session系譜（`parentSessionId`・`origin`・`delegationDepth`・`agentPreset`・`isSeeded`）を抽出する |
| `build-trial-group.mjs` | run記録からSK-02 Checker投入用のtrial-group JSONを組み立てる（観測値を隠さず・書き換えない） |
| `score-answers.mjs` | 最終回答に対するExpected必須項目の機械事前点検（Reviewer採点の補助） |
| `collect-session.test.mjs` 等 | 上記の**独立回帰テスト**（合成fixtureのみ。実Session・実Provider・実Product応答は使わない） |

## 使い方

```bash
# 0. 回帰テスト（合成のみ）
node --test "tools/dsh-session-evidence/*.test.mjs"
#    CIでは tools/repository-node-tests が同じ3ファイルを実行する（#6110）
#   collect-session.test.mjs は zlib.zstdCompressSync で合成ログを作るため、
#   zstd を提供する Node（24系で確認）が必要。Node 20.20.2 では
#   この関数が無く2件が失敗する（実測、2026-11-29）。試験対象のコードは
#   zstd 非対応の Node でも動くが、この回帰テストは動かない。

# 1. 腕ごとのステージングRootを組む（H2: Skill無し / H3: Skill付き）
node tools/dsh-session-evidence/build-participant-root.mjs \
  --out <stage> --binary <tei.exe> --binary-digest sha256:... \
  --workspace-src reference/workspace --task <task.txt> --task-digest sha256:... \
  [--skill-src skills/yi-tei-modeling --skill-digest sha256:...]

# 2. 各Session前にslotへ検証済みコピー
node tools/dsh-session-evidence/sync-participant-slot.mjs --stage <stage> --slot <slot>

# 3. 独立Sessionを1本実行し、証拠を保存する
node tools/dsh-session-evidence/run-dsh-session.mjs \
  --root <slot> --overlay <overlay.yml> --task <task.txt> \
  --label h2-a --out <evidenceDir> --store <storeDir> [--arm H2]

# 4. trial-group JSONを組み、SK-02 Checkerで分類する
node tools/dsh-session-evidence/build-trial-group.mjs <evidenceDir> <stagesParent> -o trial-group.json
node <tai-repo>/evaluations/tools/check-sk02-pair-eligibility.cjs trial-group.json \
  --task-file <participant task>
```

### `collect-session.mjs` を直接使う

```sh
node tools/dsh-session-evidence/collect-session.mjs <session.v4.jsonl.zstd|dir> \
  [-o out.json] [--task-file <task>] [--fail-on <key>=<max>[,<key>=<max>...]]
```

`--fail-on` は、**測った値が宣言した上限を超えたら非ゼロで終わる**ようにします。観測しただけのパターンを、繰り返しの測定で**自動の検査**にするための道具です。

| 指定 | 何を数えるか |
| --- | --- |
| `errors` / `errorCount` | 結果がエラーだったcallの件数 |
| `unknownTools` | 未知のtool名の件数（合計） |
| `missingArgs:<tool>` | そのtoolが必須引数の欠落で拒否された件数 |
| それ以外の語 | `errorFamilies` の**接頭辞一致**の合計（数字は伏せ済み） |

終了コードは `0`（すべて上限内）、`1`（1つ以上超過。超過した指定をstderrに名指し）、`2`（`<key>=<max>` として読めない指定、または負・非数値の上限）。**上限ちょうどの件数は収まります**（超えたときだけ失敗）。数える元は要約が報告する集計と同じなので、要約と`--fail-on`が別の数を数えることはありません。

**存在しない語を書いても失敗しません**（どのfamilyにも一致せず0件になるため）。指定する語は要約に出るfamily名で綴ってください。

## 回帰テストが守るもの（合成fixture）

- **全frame展開**: 連結zstd frameのうち先頭だけを展開する単一frame復号は
  後続frameを落とす偽陰性になる（TEI #2515 H6-E6の観測）。全frame展開を検証する
- **Session系譜**: 子agentとして起動したSessionは、起動元と**別の作業単位**である。
  親の`toolCalls`と子の`toolCalls`を「1 Sessionの件数」として足すと二重計数になるため、
  ヘッダの`parentSession`・`origin`・`delegationDepth`・`agentPreset`・`isSeeded`を
  `parentSessionId`・`origin`・`delegationDepth`・`agentPreset`・`isSeeded`として記録し、
  親子をidから推測させない。`delegationDepth`が0で親が無いものが最上位Session
- **call/result相関**: 件数が一致してもcallId対応しないものをunpairedとして記録
  （過去の「Tool call 56／result 55」を型として保持）
- **切詰め**: pruner閾値（8,192文字）ちょうどのstdout、または**先頭のJSON文書が
  閉じていない**stdoutを**疑い**として記録。`[stderr]`混在・`EXIT=` suffixは
  切詰めと誤判定しない。さらに、`[` で始まる散文（PowerShellの
  `[still running after …]`、gitの`[branch abc]`、grepの`[13] len=112:`）は
  JSONと見なさない。JSON文書の後ろに散文が続く返答（`gh pr view --json`の要約など）は
  **先頭のJSONが閉じていることで切詰めでないと判定**する。
  実測（2026-12-01、`session-3c915256`の9,434 result）: 旧判定821件 → 新判定22件。
  旧判定の大半は散文を「壊れたJSON」と誤認したもので、証拠がノイズになっていた
- **証拠は「変化・帰属・理由」の3層で採る**: 権限変更のような事象は、**何が変わったか**（`permission/preset`・`sandbox/mode`・`approval/policy`）、**誰が・何を頼んだか**（`permissionCommands` の `sourceKind`・`args`）、**なぜ要ると言ったか**（`approval/asked` の `reason`）を**別々のイベントが持つ**。1層でも欠けると、レビューで説明できない: 変化だけでは帰属が言えず、帰属だけでは妥当性が言えない（実測 2026-12-01 `session-cb952526`: seq 434/435-437/438 が3つの層に分かれ、seq 425 の `reason` が189バイトで理由を持つ）。**事象を記録するときは、その事象を説明するのに要る層を数え、1つのイベントから採ろうとしない**
- **承認の理由**: `approval/asked` の `reason` は**依頼者自身の説明**で、「なぜその権限が要るか」を述べる。実測（2026-12-01、`session-cb952526` の seq 425、**189バイト**）: `escalate sandbox to danger-full-access: Issue #2016の作業を隔離ブランチで進めるため、リポジトリの.git参照とworktree管理領域への書き込みが必要です。`**「承認された」だけを残すと、正当な昇格と説明できない昇格をレビューで区別できない。** `approvalEvidence` は `reason` とそのバイト数を記録し、`reason` が無い要求は `null` として残す（黙って落とすと「きれいな承認」に見える）
- **権限変更の帰属**: セッション途中の `danger-full-access` 昇格は、3つのモードイベント（`permission/preset`・`sandbox/mode`・`approval/policy`）が**何が変わったか**を言うが、**誰が頼んだか**を言わない。実測（2026-12-01、`session-cb952526`）: seq 425 `approval/asked` → 426 `allowed-once`（1回の `worktree add`）、seq 434 `command/run` が `name: permission`・`source.kind: user`・args `danger-full-access`、435/436/437 で3つが同時に反転、438 でモデルへ通知。収集は `permissionCommands`（誰が・何を）・`approvalEvidence`（asked→decided の対と outcome）・`policyNotifications` を記録する。**モードの変化だけを残すと、レビューで「誰が許可したか」を言えない**
- **prunerの再記録**: DSHの pruner が長い結果の中央を差し替えると、**同じ `msgId` の結果が2回記録される**（1回目は原長、2回目は `[... tool result middle pruned ...]` 入り）。実測（2026-12-01、`session-cb952526`）では**43 call id** が2件の結果を持ち、2件目は**先頭4,096文字と末尾1,024文字が同じ切断版**だった。収集は**最初の記録（完全版）を保持**し、同じidを `duplicateResultCallIds` として報告する（`callResultCountMatch` は false になる）。**「最後を保持」に変えると切り詰め版だけが残る**ので、`collect-session.test.mjs` がその向きを固定する。実測では `toolResults - toolCalls` が `duplicateResultCallIds` の件数と**5セッションすべてで一致**した（43=43・44=44・34=34・33=33・25=25）
- **エラーは率ではなく型で見る**: 5セッション **62,754 call** の実測では、エラー結果は **697件（1.1%）** で、率だけ見ると健全に見える。1セッション分（343件）を内容で分類すると **246件（71.7%）が「読まずに編集」**（`cannot modify ...: file has not been read`）、21.0% がその他、3.2% が実行ファイルの誤り（`powershell.exe` の ENOENT）、2.3% が引数の型違い、1.7% が編集対象の文字列不一致だった（2026-12-04）。**率を下げるには型を数える**。`calls` は `resultIsError`・`suspectedTruncation`・`argumentsParseError`・`resultReceived` を持つので、分類はそこから始められる（引数の中身は持たないため、型の判定には結果本文が要る） | **収集側が分類を担うようになった**（2026-12-06）: エラー結果の**最初の1行**を `errorHead` として各 call に残し、数字を N へ置き換えた keyed 集計を `errorFamilies` として出力する。これで型の判定に生セッションログが要らなくなる。ただし数字の置換は**同一の失敗**しか1つにまとめない（`a.go` と `b.go` は別family）。パス違いを1つに纏めたいときは分類側で名前を正規化する | **必須引数の欠落は専用集計 `missingArgs` にある**（2026-12-06 追加）: `Error: invalid arguments: missing required property "command"` のように拒否された呼び出しを**ツールと欠けている引数**で数える。実測（2026-12-07、4セッション・11,774 call）では **211件**がこの型で、**196件が1セッション**に集中していた。この型は「拒否されたまま、形の同じ呼び出しを繰り返す」状態で起きるので、数えて見えるようにする。`edit`/`content`・`ask_user_question` 系も同じ map に入る。なお type 違い（`timeoutMs` must be a number）は別の問いなので、この map には入らない
- **誤ったTool名**: 存在しないToolを呼ぶと `Error: unknown tool "X"` が返り、
  1往復を空費する。結果本文から名前を取り出し、`unknownToolNames` として
  **名前ごとに数える**（集計だけでは、どの綴りが繰り返されているか分からない）。
  実測（2026-12-01、**295セッション・207,761 tool call**）: **1,255件**。
  `pwctl` 843・`pwash` 193・`pash` 69 が上位で、いずれも `pwsh` の綴り違いである。
  `bash`（14）・`powershell`（2）・`Get-Content`（1）は**別の道具の名前**を使った例。
  この数はHarness側の観測であり、作業の成否を意味しない
- **argv分類**: 初回許可群（`version`／`commands`／`model catalog`／`inspect`／
  `trace`／`validate`）外（`source-index`・`dbcheck`等）を`outside-initial-readonly-profile`
  として記録。Workspace targetsの混在も記録する。PowerShellの
  `$exe = ...; & $exe <cmd>` 形式を解決し、`go run ./cmd/tei <cmd>` で起動した
  実行も同じ1件として数える（`viaGoRun`で区別する）。**1回の`pwsh`呼出しに
  複数のCLI実行が入る**（`… -h | Select-Object …; go run ./cmd/tei validate …`
  のような連結や、`2>&1 | Out-File …` のパイプ）ときは、区切りごとに1件ずつ
  数え、記録するargvはその区間だけに切る。最初の1件だけを数えると実行回数が
  少なくなり、2件目のトークンが1件目の引数として記録される。ビルド済み `tei`／`tei.exe`
  だけを数えると、Goツールチェーン経由の実行が`not-tei`になり実利用が消える（#2509）
- **CLI実行の数え方**: `;`は**トークンとして残す**（落とすと`git status; go run ./cmd/tei …`と
  `echo go run ./cmd/tei …`が同じargvになり、2件目と「印刷だけの命令」を見分けられない）。
  `;`が**引用符（`"`と`'`の両方）の中**にあるときは引数の一部であり、区切りにしない。
  `echo`・`Write-Host`等の**印刷だけの命令の後ろ**に現れるTEIは、起動ではないので数えない。
  `counts.teiInvocations`は**CLIコマンド数**（1呼出しに2コマンドなら2）、
  `counts.teiInvokingToolCalls`は**TEIを1件以上含む`pwsh`呼出し数**で、意味を分けて持つ
- **Root構築/slot sync**: pin不一致時のbuild拒否、再構築時の腕残留消去、
  tree digestの決定性、改変の検出性

## 限界（このツールが証明しないこと）

- **測定の因果は主張しない**。サイクル間の率比較（例 1.1% → 0.84%）は**選択した
  セッション集合が変わる**ため before/after の制御がなく、規約・モデル・タスク内容の
  変化が混ざる。規約の効果は「その型が消失した」という観察までしか言えない
  （2026-12-10 のレビュー N-7 で指摘された限界）。



- 記録の**真正性**（ログが改ざんされていないこと）は外部の独立Observationが担う
- モデルへ渡った**全Byte**の受領は、Session Logのresultと回答内のresult固有値の
  引用で裏付るが、Provider側の請求額・実model revisionの同一性はProviderの応答metadataが必要
- 正答・Skill効果・Owner意味受理・OS/Network強制・Network egressは**評価しない**
  （SK-02 Checkerの`eligible-to-score`は比較資格の入口に過ぎない）
- OS隔離の検証は実行環境の強制機構（例: Windows NTFS ACL）に依存する
- **CLI実行数の数え方はシェルの意味を単純化している**。`;`で連ねた実行は区切りごとに数えるが、
  `&&`・`||`の右側は左の成否で実行されない（実行されなかった場合も1件と数える）、
  `|`の両側で別のCLIを起動する形も2件と数える。引用符の中のTEI（引数の文字列）は
  トークン化で区切りにならないため、`echo`等の印刷命令以外の引数に現れる形は未対応

## 測定サイクル（`measure-cycle.mjs`、2026-12-09）

複数の Session ログを1つのサイクル要約へ集約する。2026-12-01〜08 の測定サイクル
（索引 §4 の実測行のもとになったデータ）は使い捨てスクリプトで集計していたので、
**どのエージェントでも同じ測定を回せる形**にした。

```
node measure-cycle.mjs <session-dir>... | --auto [--active-within <min>] [--limit <n>] [--cwd-substring <s>] [-o out.json] [--fail-on "<key>=<max>[,...]"]
```

- 入力は Session ログ（`session.v4.jsonl.zstd`）かその親ディレクトリ。**収集済みの
  出力 JSON を入力にしない**（decode できないので総数が 0 になる。誤用に気づけるよう
  セッション数と call 総数を出力で必ず確認する）
- 1セッションあたりの集計は `collect-session.mjs` と**同じ `collectSession`** を使うので、
  サイクルと単一収集が同じセッションについて食い違うことはない
- 出力: `sessions`（1セッションごとの calls/errors/errorRate/unknownTools/
  duplicateScanExecutions）と `totals`、そして 4つの集計
  （`unknownToolNames`・`errorFamilies`・`missingArgs`・`duplicateScanUses`）
- **`--auto`** は Session パスを手で渡さない代わりに、`$DSH_HOME/sessions/<cwd>/session-<id>/` **最上位 Session のみ**を選ぶ（`session-` 前置のディレクトリ。subagent は bare UUID のディレクトリ名なので自然に除外される。親子の二重計上を避ける意図）。 **Window（`--active-within`）はセッション選択にだけ効く**——集計する call の期間ではない。集計範囲を期間で切るには `--since` を使う（上記「集計範囲」）。
  のレイアウトを走査し、**ログの mtime が Window 内（既定4時間）の最新 N 件（既定4）**を拾う。
  `--cwd-substring` でリポジトリを絞れる。2026-12-09 の実測では、この1コマンドで
  4セッション・10,509 call を集約し、**errorRate 2.88% と missingArgs 216件を
  しきい値超過として自動で検知した**（exit 1）。ただし 2026-12-09 のレビュー（Issue #8145
  の B-1）で、この 216件は**選択された長命セッションの過去の失敗の累計**であって
  「新しいバースト」ではないと判明した。`measureCycle` は**選択セッションの全履歴**を
  集計し、`--auto` の Window は**セッション選択にしか効かない**（下記「集計範囲」参照）。
- **`errorRate=<max>`**（0..1）は call 数に依らないしきい値。`errors=<max>` は call 数に `duplicateScan=<max>` は duplicate-scan の実行回数の上限（観測した習慣が使われたかを検査できる。count <= max は通過）。**`--auto` と明示パスの併用はエラー（exit 2）**:どちらを選んだのか黙って決めない。`--active-within` と `--limit` は数値検査され、不正値は exit 2（従来は NaN で Window が黙って無効化されていた）。
  比例して増えるので、サイクルの規模が変わると手計算が要った。測定サイクルの実測
  （健全 0.69〜1.19%・バースト 2.58〜3.48%）から **0.02** を目安にする。
  しきい値超過は `--fail-on exceeded: ...` を stderr へ出して exit 1

### しきい値の決め方（2026-12-09 の実測から）

しきい値は「健全なサイクルで通る・バーストで止まる」水準に置く。2026-12-01〜09 の
8サイクルの実測では、健全なサイクルのエラー率は **0.69〜1.19%**、バーストのあった
サイクルは **2.58〜3.48%** で、その差は特定の型（必須引数の欠落 210〜233件）が
1セッションに集中することで生じていた。そこで:

| キー | しきい値の根拠 |
| --- | --- |
| `unknownTools=<max>` | 健全サイクルは 0〜5。バースト時は 16〜20 だが、**30 では 16〜20 を検知できない**（レビュー N-3 の指摘）。実測の直近2セッションは 44 だった。**要再検討** |
| `missingArgs:pwsh: command=<max>` | 健全サイクルは 0〜6。バースト時は 210以上。**25** |
| `missingArgs:pwsh: description=<max>` | 同上（バースト時 19〜29）。**25 では 19〜25 を通過する**（レビュー N-3 の指摘）。**要再検討** |
| `errors=<max>` | call 数に比例するので絶対値では置かない。**レートで判断する**（0.02 × calls を目安に、そのサイクルの call 数から計算して渡す） |

実測例（2026-12-09、4セッション・5,409 call・エラー率 0.85%・unknownTools 1・
missingArgs 1件）は `unknownTools=30,missingArgs:pwsh: command=25,missingArgs:pwsh: description=25`
で exit 0 で通る。### 集計範囲（重要・2026-12-09 追記）

**`measureCycle` の totals は、選択されたセッションの「全履歴」の累計である。**
`--auto` の `--active-within` は**どのセッションを選ぶか**のフィルタで、**どの call を
数えるか**のフィルタではない。したがって:

- 長命セッションを選ぶと、**そのセッションの過去の失敗が毎回再計上される**
- サイクル間の率比較（例 0.84% → 2.88%）は、**選択集合が変われば意味を持たない**
- 「新しいバーストが出た」と読むには、**期間で切る**必要がある → `--since <iso>` を使う

```
node measure-cycle.mjs --auto --since 2026-12-09T00:00:00Z --fail-on "errorRate=0.02"
```

`--since` は**その時刻以降に発生した call だけ**を集計する（イベントの `time` で判定）。
これがない測定は「そのセッションがこれまでに何をしたか」であって「この期間に何が
起きたか」ではない。

しきい値は固定値ではなく**バースト検知の目安**であり、小標本ノイズがある。
2026-12-10 のサイクル11（`--since` 期間計測の初運用）では **202 call / errors 6件**
でレート 2.97% がしきい値を超えたが、errors はすべて `old_string was not found`
（edit の置換不一致）で、**必須引数の欠落のバーストは無かった**。**500 call 未満の
サイクルではレートしきい値を参考値として読む**（小標本では1件が数パーセント動く）。
しきい値で何が超えたかは、出力の `errorFamilies` / `missingArgs` / `sessions[]` を
見て型で判断する（`-o` の出力はサイクルの記録として残す）。

しきい値は固定値ではなく**バースト検知の目安**であり、
測定サイクルを重ねて型の分布が変わったら見直す。

## Session棚卸し（`inventory-sessions.mjs`、#4450）

同じリポジトリへ同時に何十ものSessionが向かう運用で、**他のSessionが何を進めているかを
作業選定の前に読む**ための読み取り専用ツールです。書き込み・排他取得・ロックはしません。

```bash
# 直近2時間に動いたSession（既定）
node tools/dsh-session-evidence/inventory-sessions.mjs

# このworkspaceのSessionだけを、機械可読で
node tools/dsh-session-evidence/inventory-sessions.mjs --cwd "$PWD" --json

# age列だけ基準を変える（0は「期間で絞らない」）
node tools/dsh-session-evidence/inventory-sessions.mjs --active-within 0
```

読み取り先はDSHがSession一覧のために持つ投影キャッシュ
（`$DSH_HOME/storages/session_projcache/sessions/*.json`）で、Session Logは展開しません。

| 判断 | 実測（2026-12-02、1台） |
| --- | --- |
| なぜ投影キャッシュか | Session Logを全frame展開すると最大のSessionで67MB・69,778 frame・**98秒**。投影キャッシュは857ファイルを読んで**6.3秒**（うち読取り6.3秒、JSON解析143ms、選別1ms） |
| 形式の前提 | 857ファイルすべて`version: 7`、解析失敗**0**、`workingDirectory`欠落**0** |
| `lastMessageTime` | 857件中**366件で欠落**。欠落は「活動していない」ではなく「DSHが時計を書いていない」ので、その場合だけ投影ファイルのmtimeで補い、`lastMessageAt: null`と`activityState`を別に返す |

**投影キャッシュはDSHの内部構造であり、公開された契約ではありません。** そのため、版は
**読む前に検査します**。`version` が `SUPPORTED_PROJECTION_VERSION`（現在 **7**）でない投影は
`projection-unsupported-version` として読まず、版ごとの件数を `counts.unsupportedVersions` に
分けて数えます。**「7だった」は測定日の事実であり、検査が無ければ明日も7である保証はありません。**
版を無視して読むと、行の名前が変わっただけで全Sessionが「ゴール無し」に見えます。

終了コードは、**読めた量と読めなかった量を区別できるように**分けています。

| 終了コード | 意味 |
| --- | --- |
| `0` | 全件読めた |
| `2` | 引数の誤り |
| `3` | キャッシュを読めない、または**1件も読めなかった**（空のworkspaceではない） |
| `4` | 一部だけ読めた。表は出るが、**欠けた行を「無い」と読ませない** |

**`1` と 0/2/3/4 以外の終了コードは、このツールの終了コードではない。** 表を
`| Select-Object -First N` や `head` で切って読むと、下流が読み終えた時点で
**上流のこのツールは強制終了される**（PowerShellは `Select-Object -First` で
パイプラインを打ち切る。Unixの `head` も SIGPIPE で書き手を終わらせる）。
実測（2026-12-07、978件のprojection・出力49行）:

| 読み方 | 観測 |
| --- | --- |
| `node … \| Select-Object -First 5`（PowerShellのパイプ） | 終了コード **1**、stderr空。表の先頭は出る |
| `node … \| Out-Null`（最後まで読む） | 終了コード **0** |
| node から spawn して stdout を初回チャンク後に destroy（`head`相当） | 終了コード **0**。EPIPEは起きるが **Nodeは死なない** |
| パイプなしで直接実行 | 終了コード **0** |

つまり **exit 1 は、このツールが失敗したのではなく、シェルが上流を止めた**
ことによるもの。Node自身は EPIPE（書き込み先が閉じる）でも死なないので、
`main().catch` の exit 1 はここでは出ない。**先頭だけ見たいときは
`--active-within <分>` か `--json` で絞ってから読む**。切って読んだ `1` を
「ツールが壊れた」としてはいけない。

`--cwd` で作業ディレクトリが**読めない**Sessionは、このworkspaceとも別のworkspaceとも
決められない。読めないまま黙って除外すると、一部分だけの一覧が完全な一覧に見える。
そのため **`cwd-filter-unattributed`** として件数を報告し、終了コードも `4` にする
（`counts.unattributed` で機械的に取れる）。作業ディレクトリが**読めていて**別の
directoryにあるSessionは、除外はするが読取失敗とは呼ばない（`cwd-filter-unattributed`
には数えない）。`cwd-filter-excluded-all` は「読めたSessionが1件も一致しなかった」場合
で、**照合できた件数**（読めなかったSessionを除いた数）をメッセージに書く。
読めなかったSessionがあるときは「照合できたN件の中に一致はなかった／M件は照合できなかった」
と分けて出す（読めなかったSessionまで「一致しなかった」と数えない）。

`--home`の取り違えは3で「空のworkspace」と区別します。`present`・`absent`・`unreadable`の
3語で「対象が無い」と「自分が読めていない」を分けるのも同じ理由です。潰すと
「静かなworkspace」に見えます（[開発知識 §4](../../docs/agent-knowledge.md#4-再利用知識の索引)）。

### ゴール行の「形」

`goal` 行は3つの状態を区別します（`goalStateFor`）。

| `rows.goal.val` | 読む状態 | 意味 |
| --- | --- | --- |
| `current` が `null` | `absent` | DSHが「ゴールなし」と記録した。事実 |
| `current` が `goal.objective` を持つオブジェクト | `present` | ゴールがあり、この読み手が説明できる |
| `current` がそれ以外（`{}`・`{goal: null}`・文字列・`objective` が読めないゴール） | `unreadable` | 読み手が解釈できない形。**「ゴールなし」とは言えない** |

`current` キーの**存在**だけでは十分でない。`current` が `{}` や `{goal: null}` のときに
「ゴールなし」と出して Exit 0 になると、workspace全体にゴールが無いように見える
（2026-12-06実測の合成反例。修正前は4例すべて `absent` になっていた）。同じ理由で
`goal.objective` が読めないゴールは `present` ではなく `unreadable` にする
（`present` のまま `objective: null` では「ゴールがある」と言いながら本文を出せない）。

実測（2026-12-06、projectionキャッシュ938件）: 全件 `version: 7`、`goal.val` は全件で
`current` を持つ、`current` は793件が `null`・145件がゴールオブジェクト、145件すべてが
`objective` を空でない文字列で持っていた。**つまり現在のDSHが書く形を厳密に読んでも
何も失わない**（失うのは、まだ書かれていない形だけ）。

このツールが示すのは**DSHが最後に記録した内容**だけです。Sessionが idle か、終わったか、
健全かは判定しません。作業の重複を防ぐには、この一覧と開いているPR・Issueを突き合わせます
（[重複PRの走査](../reference-pr-duplicate-scan/README.md)）。

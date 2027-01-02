# reference-declared-mechanism-wiring

宣言された機構が、製品の入口から到達するかを測る読み取り専用の参照ツール。

```powershell
go run ./tools/reference-declared-mechanism-wiring          # 一覧（先頭40件）
go run ./tools/reference-declared-mechanism-wiring -n 200   # 長く出す
```

## 何を測るか

`cmd/` に宣言された関数を始点に、関数単位の AST 呼出しグラフを辿る。`internal/` の
exported 関数のうち、**どこからも到達しないもの**を名前で一覧にする。

## なぜ名前で数える方法だけでは足りないか

`パッケージ名.関数名(` の形で本番の呼出し元を数える方法は、**「未接続」を偽って報告する**。
`plan/design/DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08.md` §12 が実例を記録している。

| | 配線前（2026-12-05）| 配線後（2026-12-09）|
| --- | --- | --- |
| `execution.RunPlanBound(` の修飾呼出し | **0** | **0** |
| 実行が本番から到達するか | **しない** | **する** |

新しい入口（`RunPlanThroughCommands`）が足され、その中で**非修飾**に `RunPlanBound` を
呼ぶため、**修飾呼出しを数える方法では配線が見えない**。**数は同じで、事実は逆になる。**

## この道具の誤りの向き

**到達する側は信頼できる。到達しない側は候補一覧である。**

| 主張 | 信頼できるか | 理由 |
| --- | --- | --- |
| **到達する** | **できる** | 辺はすべて実際の呼出し構文から作る。無い辺を作らない |
| **到達しない** | **できない** | インターフェース経由の dispatch・callback として渡した関数値・reflection を追わない |

だから「到達しない」は**読んで確かめる候補**であって、結論ではない。名前で数える方法と
この道具を併用すると、片方の盲点をもう片方が覆う。

- どちらかが「到達する」と言えば **配線されている**
- **両方が「呼ばれない」と言ったときだけ**、未接続の候補として読む

## 何を数えていないか

- `_test.go` は読まない（本番の経路だけを測る）
- `cmd/` の全関数を始点にする。どれを runtime が最初に呼ぶかは問わない
- 別モジュール（`cmd/tei-studio/go.mod`）の中は、`go list ./...` が返す範囲に限る
- メソッドは名前で同一パッケージの宣言に結び付ける（型を追わない）。この結び付けは
- **測定は \GOOS=linux GOARCH=amd64\ に固定する**——プラットフォーム専用ファイル（\*_linux.go\ など）がファイル一覧を変えるため、走らせる機械でグラフが変わらないようにする。repository-health の runner（linux/amd64）と同じグラフになる。
  **辺を増やす方向にしか働かない**ので、「到達する」の信頼性を損なわない

## 試験

`main_test.go` が、手で読んで決めた18事例を独立した Expected として固定する。**監査文書の現在地の一覧（17機構）と道具の試験が同じ集合を名指す。**

- 到達する: `RunPlanBound`・`RunPlanThroughCommands`・`PreflightRun`・`MappedRowReader`・
  `CombinePreconditions`・`PeriodPreconditions`・`EffectPreconditions`・`GrantsFromEnvironment`
- 到達しない: `RunStep`・`Compensate`・`EffectsOutsideTransaction`・`GuardFromGrants`・
  `PermissionPreconditions`・`RulePreconditions`・`RequirementsFromCatalog`・
  `RequirementsFromWorld`・`RunEffect`・`hook.RunSequence`

**前者の配線が外れた日、または後者が配線された日にこの試験は落ち、監査文書と `docs/status.md` を更新する合図になる。**

## Dead 宣言のラチェット

`TestNoPackageGainsANewDeadDeclaration` が、`internal/` のパッケージごとの
「本番・試験の呼出し元がゼロの exported 関数」の件数を `testdata/not_reached_baseline.json`
に固定し、**件数が増えた PR を落ちさせて新規の dead 宣言を名指す**。

```powershell
# 基準の再生成（削減を反映するとき）
go run ./tools/reference-declared-mechanism-wiring -write-baseline tools/reference-declared-mechanism-wiring/testdata/not_reached_baseline.json
```

**件数が減ったら通る**——配線するのは良い変化であり、基準は次の再生成で追いつく。
**基準の件数は水位であって dead の断言ではない**（interface 経由の偽陽性を含む）。
ラチェットが守るのは**向き**である: 水位は決断なしには上がらない。

### 水位を上げた記録

同じパッケージの水位を上げるPRが2本並ぶと、同じ数を書いた時に基準のファイルは競合せずに通り、統合後に足りなくなる。
記録は、同じパッケージの前の記録のすぐ後に書く。そうすれば、この一覧が競合して気づける。後から入る方が数を足し直す。

- #8563: `internal/saveunit` 56→59（`EncodeKey`・`KeyText`・`KeyResource`）、`internal/standardadapter` 5→11（`UnsupportedKeyError` の `failure.Failure` 実装6メソッド）。
  `KeyResource` は参照Host（`tools/reference-first-web-target`）が行ごとの認可に使うが、測定の起点は `cmd/` だけなので数えられる。
  ほかはどれも本番で呼ばれるが、呼出し元が Store・`failure.Failure` の interface 経由で、この呼出しグラフが辿れない偽陽性。呼出しを足すためだけの呼出しは作らず、水位を上げた。
- #1127: `internal/operations` 40→41（`UnstatedReads`）。偽陽性。読んだ値を述べない更新を断るために、3つの書込み入口（`command` のStore、`standardadapter`、Studioの実行入口）が呼ぶ（どれもメソッドの中から呼ぶため、このグラフが辿れない）。
- #8350: `internal/standardadapter` 11→12（`Unwrap`）。偽陽性。`commitFailure` の `Unwrap` は `errors.As` が `error` の interface 経由で辿る。
- #9368: `internal/saveunit` 59→62（`CheckDefaultIsolation`・`ReadCommittedUnitOfWork`・`DetailDigestUnsupported`）。どれも偽陽性。
  1つ目は参照Hostの起動時検査（`tools/reference-first-web-target`、測定の起点の外）が呼び、残る2つは `PostgresDataExecutor.Execute` が呼ぶ（`Executor` の interface 経由で、このグラフが辿れない）。
- #9397: `internal/saveunit` 62→63（`Scan`）。偽陽性。`char(n)` の末尾の空白を除いて1行を読む `storedRow` のメソッドで、保存と読取りが `rowScanner` の interface 経由で呼ぶ。
- #9368: `internal/saveunit` 69→70（`LockGuardedHeaders`）、`internal/standardadapter` 11→12（`Semantics`）。どちらも偽陽性。
  1つ目は `PostgresStore.ApplyChanges` と `Adapter` の1行の書込みが呼び、2つ目は1つ目が `SemanticWorld` として呼ぶ（どれも interface 経由で、このグラフが辿れない）。
- #8350: `internal/saveunit` 63→64（`IsConcurrentAbort`）。`internal/command` の `saveRefusalCode` が呼ぶので、偽陽性。
- #9425: `internal/saveunit` 71→72（`StoredDay`）。偽陽性。保存済みの日付を読む規則で、`PostgresStore` の保存と `standardadapter` の1行の更新が期待値の比較に使う（どちらも interface 経由で、このグラフが辿れない）。
- #9368: `internal/database/blankpadded` 0→3（`Columns`・`Text`・`Values`）。偽陽性。`CollectionAdapter` の保存と要約値の読取りが呼ぶ（adapterのメソッド経由で、このグラフが辿れない）。
- #8350: `internal/security/effectcommit/commandadapter` 3→5（`AnswersRepeat`・`RefusalCode`）。偽陽性。`command.Invoker` の `mayRepeat` と `receiptRefusalCode` が、
  `receiptExecutor` の interface 経由で呼ぶ（このグラフが辿れない）。もとからある3つ（`Execute`・`Observe`・`ObservePersistence`）も同じ理由である。
- #1127: `internal/application` 6→7（`InstantIn`）、`internal/applicationview` 2→3（`MomentZone`）。
  どちらも参照Hostの新規作成の受け口（`reference/web-composition/go-host`、測定の起点の外）が、時差のない日時を宣言した時間帯で読むために呼ぶ。`tei target` の生成物からは、まだ呼ばれない。
- #1127: `internal/referenceread` 0→1（`QueryContext`）。偽陽性。読取りで `postgresquery.Runner` に渡した `PhysicalColumns` のメソッドで、Runner が interface 経由で呼ぶ。

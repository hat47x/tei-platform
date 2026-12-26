# 共通の例外・失敗モデル（2026-11）

- **状態：参照実装（A2）／一部適用済み。** 意味の受理・権限の正本・本番配備は扱わない。
- **対象コード**: `internal/failure/`、`internal/command/invoke.go`、`internal/hook/run.go`、`internal/security/effectcommit/commit.go`、`internal/database/sqlgen/failure.go`、`internal/studiohost/readonly.go`、`internal/studiohost/command.go`、`cmd/tei/cli_view.go`、`cmd/tei/cli_inspect.go`、`tools/reference-generator-selection/generator.go`・`templates/TeiFailure.java.tmpl`・`templates/Main.java.tmpl`・`templates/Main-long-running.java.tmpl`・`templates/LineAmounts.java.tmpl`・`templates/template.go.tmpl`
- **関連**: [#3807](https://github.com/hat47x/tei-platform/issues/3807)（境界ごとに違っていた失敗コード）、[#2996](https://github.com/hat47x/tei-platform/issues/2996)、[#2997](https://github.com/hat47x/tei-platform/issues/2997)、[#1174](https://github.com/hat47x/tei-platform/issues/1174)、[#2853](https://github.com/hat47x/tei-platform/pull/2853)、[#2854](https://github.com/hat47x/tei-platform/pull/2854)
- **設計の正本**: 故障分類と回復の方針は[Script起動の失敗状態・再実行・回復設計](SCRIPT_INVOCATION_FAILURE_AND_RECOVERY_DESIGN_2026-11.md) §3（F01〜F14）、Command境界の扱いは[Command境界の実行前検査](COMMAND_BOUNDARY_SAFETY_2026-11.md)を正本とする。本書は**Goの型として実装した共通契約**だけを扱い、方針を複製しない。

## 1. なぜ必要か

同じ失敗が、入口ごとに違う形で外へ出ていた。

| 入口 | 同じ失敗の告げ方 |
| --- | --- |
| CLI `view -execute` | `ExecutionError`の`Code`（21種類） |
| CLI `inspect` 等 | `cliInspectionFailure`（`Code`のみ） |
| Studio bridge | `studiohost.Failure`（`Code`/`Stage`/`Message`） |
| HTTP/IPC Adapter | `interfaceadapter.Failure`（`Code`/`Message`） |
| Hook境界 | `hook.Error`（`Code`のみ） |

呼出し側は「これは業務の拒否か、こちらの故障か」「もう一度送ってよいか」「副作用が残ったかもしれないか」を、**文字列コードの一覧を各自で持つ**ことで判断していた。一覧は入口ごとにずれ、#3807では21コードのうち15が`COMMAND_FAILED`へ潰れていた。さらに`ExecutionError`は`EffectUnknown`を持っていたが、`hook.Error`は同等の印を持たず、畳む側が落としていた。

業務拒否を技術障害として報告すると、呼出し側は「いつか治る」と判断して再送し、**重複した副作用**を作る。逆に、技術障害を業務拒否として報告すると、効果が残っているのに「要求が通らなかっただけ」と処理して**不正な成功状態**を残す。どちらも型で防ぎたかった。

## 2. 判断したこと

### 2.1 三つの軸を一つの契約にする

`internal/failure.Failure`は`error`を満たし、さらに3つの軸を持つ。

| 軸 | 型 | 値 | 意味 |
| --- | --- | --- | --- |
| 分類 | `Kind` | `business_rejection` | 要求は妥当だが、規則・認可・ポリシーで拒否された。部分効果は期待しない |
| | | `technical_failure` |  infra・接続・実行側の障害。効果が適用されたか分からない |
| | | `partial_success` | 一部だけ成立した。効果が適用された可能性がある |
| 再試行 | `RetryPolicy` | `retryable` | 同じ操作identityのまま送り直せる |
| | | `not_retryable` | 要求を変えずに再送してはならない |
| | | `lookup_first` | **先に同じ操作identityで結果を照会**してから再送を決める |
| 効果不明 | `HasEffectUnknown()` | `bool` | 失敗後に副作用が残った可能性がある |

加えて`FailureCode()`（機械可読な理由）、`FailureMessage()`（利用者向け）、`FailureCause()`（開発者向けの原因）を持つ。発生箇所は`Code`と、応答に残る`Stage`で表現する。

**再試行の3値が要点である。**「リトライ可/不可」の2値では、commitのACKが失われた失敗を安全に扱えない。同じIDで送れば二重適用、別のIDで送れば重複——どちらも事故である。`lookup_first`は「**再送より照会が先**」を型で強制し、[Script設計 §3 のF07/F10](SCRIPT_INVOCATION_FAILURE_AND_RECOVERY_DESIGN_2026-11.md)と[#2854の別Key再適用という反例](https://github.com/hat47x/tei-platform/pull/2854)に対応する。

### 2.2 既存の型を壊さず、後方互換に統合する

新しいラッパー型を増やすと、`errors.As(err, &command.ExecutionError{})`を使う既存の呼出し側がすべて壊れる。そのため**既存の型にメソッドを追加**した。

| 型 | 追加したもの |
| --- | --- |
| `command.ExecutionError` | `FailureCode/Message/Cause`、`Kind()`、`Retryable()`、`HasEffectUnknown()` |
| `hook.Error` | 同上 |
| `effectcommit.CommitUncertainError` | 同上 |
| `interfaceadapter.Failure` | 同上 |
| `database/sqlgen.DatabaseFailure` | 同上。加えて`Unwrap()`で原因を標準ライブラリに曝す |

フィールド（`Code`・`Message`・`Cause`・`EffectUnknown`）は変更していない。`var _ failure.Failure = ...`で各型の適合をコンパイル時に固定する。

### 2.3 分類はコードの閉集合から決める

分類を自由文字列にすると、入口ごとに違う分類が生まれる。`Kind()`は**コードの閉集合に対するswitch**にする。未知のコードは`technical_failure`／`not_retryable`に倒す——「分からない」を安全側（再送しない）へ寄せる。

| Command | 分類 | 再試行 |
| --- | --- | --- |
| `INVALID_COMMAND_INPUT`、`COMMAND_NOT_DECLARED`、`COMMAND_UNAUTHORIZED`、`COMMAND_AUTHORIZER_UNAVAILABLE`、`COMMAND_PERIOD_CLOSED`、`COMMAND_BUSINESS_DENIED`、`COMMAND_RESOURCE_CONFLICT` | business_rejection | not_retryable |
| `COMMAND_TRANSACTION_BEGIN_FAILED`、`COMMAND_ROLLBACK_FAILED`、`COMMAND_COMMIT_FAILED`、`COMMAND_EXECUTION_FAILED`、`COMMAND_RECORD_FAILED`、`COMMAND_PERIOD_*_UNAVAILABLE`、`UNDECLARED_COMMAND_EFFECT`、`UNDECLARED_COMMAND_OUTCOME`、`TIMEOUT` | technical_failure | retryable |
| 上記の技術障害で`EffectUnknown` | technical_failure | **lookup_first** |
| `COMMAND_EXECUTOR_UNAVAILABLE` | technical_failure | retryable |

`EffectUnknown`が立つ技術障害はすべて`lookup_first`へ昇格する。これは`Retryable()`の中で`base == retryable && e.EffectUnknown`として実装し、個別のコードを列挙しなくて済むようにした。

`COMMAND_COMMIT_FAILED`は常に`EffectUnknown`を立てるので、常に`lookup_first`になる。commitの成否が確定できない失敗を、そのまま再送させないためである。

### 2.4 畳む側は分類を落とさない

応答の形（`cliInspectionFailure`・`studiohost.Failure`）に`Kind`・`Retryable`・`EffectUnknown`を追加し、**元のerrorが契約を持つならそれを写す**。写す元がない場合の既定は次のとおり。

| 応答の作り | 分類 | 再試行 | 効果不明 |
| --- | --- | --- | --- |
| 要求自体の拒否（認可なし・版不一致・対象が解決しない） | business_rejection | not_retryable | false |
| Host側の障害（読込失敗・index構成失敗・未分類のerror） | technical_failure | lookup_first | true |

未分類のerrorはtechnical側に倒す。未知の失敗を業務拒否として報告すると、呼出し側が諦めてしまうためである。

`cmd/tei/cli_view.go`の`failWithFailure`と`internal/studiohost/readonly.go`の`commandFailure`がこの写像を行う。`studiohost`は`command.EffectMayBeUnknown`でも効果不明を拾うので、契約を持たないerrorからも落ちない。

## 3. 具体例

commitが失敗したCommandを、CLIとStudioがどう告げるか。

```go
// internal/command/invoke.go
if err := transaction.Commit(ctx); err != nil {
    _ = transaction.Rollback(ctx)
    return Result{}, wrapTimeout(&ExecutionError{
        Code:          "COMMAND_COMMIT_FAILED",
        Message:       err.Error(),
        Cause:         err,
        EffectUnknown: true,
    })
}
```

```json
// tei view -command sales.order.submit -execute -format json
{
  "ok": false,
  "error": {
    "code": "COMMAND_COMMIT_FAILED",
    "message": "commit failed",
    "kind": "technical_failure",
    "retryable": "lookup_first",
    "effectUnknown": true
  }
}
```

呼出し側は`retryable`を見て、同じ操作identityで照会へ回る。`kind`を見て、これは業務の拒否ではないので要求を修正しても無駄と判断する。

## 4. 検証したこと

| 試験 | 確認内容 |
| --- | --- |
| `internal/failure/failure_test.go` | `AsFailure`の解決、分類・再試行・効果不明の各述語 |
| `internal/command/execution_failure_test.go` | `ExecutionError`の契約適合、業務拒否（期間クローズ・業務拒否・資源競合）、技術障害（commit失敗・実行失敗）、包んでも残ること |
| `internal/hook/hook_failure_test.go` | `hook.Error`の適合、スコープ拒否＝業務拒否、実装障害＝技術障害 |
| `internal/security/effectcommit/commit_failure_test.go` | `CommitUncertainError`が`lookup_first`＋効果不明を保つこと、包んでも失われないこと |
| `internal/studiohost/command_failure_classification_test.go` | 入力不正・認可拒否が`business_rejection`/`not_retryable`で出ること、commit失敗が`technical_failure`/`lookup_first`/効果不明で出ること、読込失敗の既定 |
| `cmd/tei-studio/bridge_failure_axes_test.go` | Wailsブリッジが三軸を落とさないこと（Go構造体とJSONの両方） |
| `tools/reference-generator-selection`（Java） | 生成したJavaが4軸を持ち、業務拒否と技術障害が違う値を出すこと。`javac`でコンパイルし実行して確認 |
| `reference/interface-adapter` | トランスポート拒否（`UNAUTHENTICATED`・`FORBIDDEN`・`STALE_REVISION`）＝業務拒否 |
| `cmd/tei/cli_view_failure_test.go` | `commandFailure`の既存の契約（未知のerrorは変換しない） |

```
ok  tei/internal/failure                1.981s
ok  tei/internal/command                3.441s
ok  tei/internal/hook                   1.996s
ok  tei/internal/security/effectcommit  3.505s
ok  tei/internal/studiohost             9.854s
ok  tei/reference/interface-adapter     5.856s
ok  tei/cmd/tei-studio                  6.980s
ok  tei/tools/reference-generator-selection (TestJava* / TestGoAnd*)  139.931s
```

## 5. 適用済みの範囲と、残っている範囲

### 適用済み

Go実行基盤の主要な境界——Command・Hook・EffectCommit・Studio bridge・CLI・参照Adapter。加えてJava生成ターゲット（`Main`・`Main-long-running`）と、Effect補償（`execution.Compensate`）。

#### `partial_success` を返す境界

`execution.Compensate` は、失敗した効果に対する補償を宣言順に全て試行します。1件が適用され別の1件が適用できなかった場合、従来は error も nil も返さない（補償の失敗は record の `Succeeded=false` として残るだけだった）ため、呼出し側は「全部やり直す」か「全部諦める」かの二択になっていました。どちらも事故です（前者は成立した補償の重複、後は成立した補償の喪失）。

`failure.PartialError` を追加し、この状態を独立した分類にしました。`Retryable()` は常に `lookup_first`、`HasEffectUnknown()` は常に true です——何が適用されたかは error からは分からないので、呼出し側はまず record を読む必要があります。

判定は error の数ではなく **record の `Succeeded` を数える**ことで行います。`RunEffect` は invocation が失敗した補償を「error なし・`Succeeded=false` の record」として返すため、error を数えるちょうど「適用できなかった補償」が見えなくなります。

補償が1件しかない場合は分割できないので、従来どおり error はそのまま（失敗は record、journal 失敗は素の cause）です。

### 未適用

| 範囲 | 状態 |
| --- | --- |
| Data Provider / Operator 層（`internal/database/sqlgen`） | **部分適用**。`sqlgen.DatabaseFailure`（`failure.go`）が三軸（`failure.Kind`・`retryable`・`effect`）を運ぶ実装が main にある（実測: 2026年12月10日）。SQLSTATE/result code での分類はその実装が担う。**未適用の残り**: `sqlgen` が main に無かった時代の記載は消した。残る範囲は、SQLSTATE 以外の Provider（SQLite の result code は実装済み）と、Provider 本体の error path からの接線 | **実DBでの確かめ**: 実PostgreSQL の一意違反（SQLSTATE 23505）が `business_rejection` に分類されることを実DBで確かめた（`internal/database/sqlgen/real_failure_classification_test.go` の `TestARealPostgresUniqueViolationClassifiesAsBusinessRejection`、2026年12月10日、#8261）。
| `LineAmounts.java.tmpl`（java-library-template） | **テンプレートは `main` に存在する**（`tools/reference-generator-selection/templates/LineAmounts.java.tmpl`、実測: 2026年12月11日）。`BusinessRejectionException` と `TechnicalException` を投げる（業務/技術の区別はある）。**未適用の残り**: 再試行（`Retryable`）と効果不明（`EffectUnknown`）の軸はテンプレートに無い（実測: 両方 0件）。三軸を足すかは生成対象の契約次第であり Owner 判断 |
| Web Host（Wails）の実ブラウザー確認 | ブリッジが三軸を落とさないことはGo試験で確認済み。実WebView2での表示は未確認 |
| 他の部分成功 | RunPlan の「後の Step が失敗しても前の Step の効果は残る」ケース（[Script設計のF09](SCRIPT_INVOCATION_FAILURE_AND_RECOVERY_DESIGN_2026-11.md)）は未実装。RunPlan には製品の呼出し元がなく、API の形は設計判断 |
| 「判定できない」規則で止まる2経路（RunPlan precondition ／ scenario run） | 未確定。「判定できない」（undecided）規則で停止するとき、**RunPlan** は `StepResult{Status: "blocked", Detail: 文字列}` として記録し error を返さず（実測: 2026年12月9日、`internal/execution/precondition_classification_test.go`）、**scenario** は `TEI_VALIDATION_UNDECIDED` の素の error を返す（実測: 2026年12月10日、`cmd/tei/scenario_undecided_classification_test.go`）——**どちらも三軸に分類されない**（両試験とも main で PASS、[規則の設計文書 §15.5.5](RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md)）。不成立（business rejection に近い）と判定できない（re-run で答えられる）は文言で区別されるが、区別は文字列にしか載っていない。どの分類へ載せるかは Owner の判断 |

### 生成ターゲットへの展開方針

`Kind`・`RetryPolicy`・`HasEffectUnknown`は**文字列の閉集合**としてJSONに出るので、言語を選ばない。Java側は検査例外の階層を作らず、生成コードが`FailureCode`/`Kind`/`Retryable`/`EffectUnknown`をフィールドに持ち、言語固有の例外は1つのAdapterでこの4つへ変換する。Goの`failure.Failure`インターフェースは「変換後の照合票」として使い、各言語が同じ照合票を実装する形にする。

## 6. 混同を防ぐための不退転条件

1. **業務拒否に`lookup_first`を付けない。**業務拒否を返したその一回の実行には効果がない。ただし、操作全体が確定しなかったとは限らない。照会の要否は、分類ではなく送信の経緯から、呼出し側が[業務副作用の設計 4.3](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md#43-答えは一回の送信のもの確定状態は業務操作のもの)に従って判断する。
2. **効果不明のない技術障害だけが`retryable`。**効果不明なら`lookup_first`。
3. **未知のコードは`technical_failure`/`not_retryable`。**安全側に倒す。
4. **畳む側は契約を持つerrorから分類を写す。写す元がないときだけ既定を使う。**
5. **応答に`kind`を出さない口を作らない。**呼出し側がコード一覧を持たなくて済うようにするため。

## 7. 既存動作への影響

- `ExecutionError`・`hook.Error`等の**フィールドと既存メソッドは不変**。`errors.As`による既存の参照はそのまま動く。
- JSON応答には`kind`・`retryable`・`effectUnknown`が**追加**される。いずれも`omitempty`なので、契約を持たないerrorでは従来と同じJSONになる。
- `cli_view.go`の`commandFailure`は戻り値を変えていない（#3807の既存試験がそのまま通る）。
- `studiohost.Failure`は`MarshalJSON`を持つ。未分類のままだと三軸を補うため、**同じJSONを出すがフィールドが増える**。明示値を優先するので、境界がerrorから写した分類は上書きされない。
- `cmd/tei`は`three-element`のallowlist不在理由をコメントで記録した（コードの挙動は変わらない）。
- 生成Javaは`{"state":"error","code":...}`に4軸が増える。Goテンプレートも同じ4軸を出す。
- `execution.Compensate` は「補償の1件が適用され別の1件が適用できなかった」ときに error を返すようになる（従来は nil）。補償が1件だけの場合は従来どおり nil のままで、`TestCompensateRecordsItsOwnFailure` がその契約を保ちます。

## 8. Owner 判断待ちの項目（2026-12-13 棚卸し）

この失敗モデルの境界で、**Owner の判断を待つ項目**を5つ名指す。各項目は「実測した事実」
「判断の選択肢」「各選択肢の影響」を記す。**判断は Owner が行う**（本ドキュメントは
材料の整理であり、決定ではない）。

### 8.1 「判定できない」規則の停止をどの分類へ載せるか

- **実測した事実**（#8231・#8248、両試験 main で PASS）:
  - RunPlan precondition: `StepResult{Status: "blocked", Detail: 文字列}` を記録し error を
    返さない。三軸に分類されない。
  - scenario run: `TEI_VALIDATION_UNDECIDED` の素の error を返す。三軸に分類されない。
  - 不成立（business rejection に近い）と判定できない（re-run で答えられる）は文言で
    区別されるが、区別は文字列にしか載っていない。
- **判断の選択肢**: ①業務拒否（business rejection）に載せる ②技術障害
  （technical failure）に載せる ③効果不明（effect unknown）に載せる ④独立の分類を新設する
  ⑤載せない（現行のまま、呼出し側が Detail を parse する）。
- **各選択肢の影響**: ①は「誰も答えられなかった」を「業務条件が満たされなかった」と書く
  ことになり、再実行の余地が消える。②は単なる技術障害として再試行を促す。③は re-run で
  答えが変わり得ることを表現する。④は三軸の閉集合を広げ、生成ターゲットの enum を
  増やす。⑤は現状の構造を保つが、呼出し側が文字列 parse を要求し続ける。

### 8.2 `LineAmounts.java.tmpl` に三軸を足すか

- **実測した事実**（#8390）: テンプレートは `BusinessRejectionException` と
  `TechnicalException` を持ち（業務/技術の区別はある）、`Retryable` と `EffectUnknown` は
  0件（再試行・効果不明の軸が無い）。
- **判断の選択肢**: ①三軸を足す（生成する Java の例外が 4 軸を持つ） ②足さない（現行の
  2 例外のまま、Java 側は業務/技術の区別だけを持つ）。
- **各選択肢の影響**: ①は生成ターゲットの enum・Go テンプレートの 4 軸出力
  （§「生成ターゲットへの展開方針」）と整合するが、既存の生成コードの出力が変わる。
  ②は Java 側が「失敗したが再試行できるか分からない」を表現できないままになる。

### 8.3 F09（RunPlan の部分成功）を実装するか

- **実測した事実**（2026-12-13 再実測）: RunPlan の部分成功は未実装。execution
  パッケージ外の RunPlan 呼出し（製品の呼出し元）は 0件。`Compensate` の partial_success は
  別物（補償の効果、effects.go の `COMPENSATION_PARTIAL`）であり、F09 の
  「後の Step が失敗しても前の Step の効果は残る」ケースは未実装のまま。
- **判断の選択肢**: ①実装する（RunPlan が Step 単位の部分成功を返す API を決める）
  ②実装しない（RunPlan 全体を「失敗」または「完了」の二値のまま保つ）。
- **各選択肢の影響**: ①は RunPlan の戻り値・journal の record 形が変わり、製品の呼出し元が
  できる。②は「途中で止まったが前の Step はEffect log に残る」を record から読ませ続ける。

### 8.4 期待表の行と実DB試験の期待の対応を設計で決めるか

- **実測した事実**（#8334、§15.5.7 行④）: 実DB試験は期待表の `Cases()` を range せず、
  独立した期待（seed から手で書いた値）で実DBの行を判定する。6表すべてがその形。
- **判断の選択肢**: ①実DB試験が期待表の行を名指す形にする（行IDと実DB試験の対応を設計で
  決める） ②現状の独立した期待を保つ（対応は設計で決めず、各行の正しい値を独立に検証する）。
- **各選択肢の影響**: ①は検査で網羅を固定できるが、実DB試験の seed が期待表の行構造に
  引きずられる。②は実DB試験が独立した証拠を保つが、期待表の行が実DBで確かめられたかを
  検査で言えない。

### 8.5 実WebView2 での失敗三軸の表示確認

- **実測した事実**: `cmd/tei-studio/bridge_failure_axes_test.go` は Go 試験で
  ブリッジが三軸を落とさないことを固定。実 WebView2 での表示確認は未確認
  （未適用リストの Web Host 行）。
- **判断の選択肢**: ①実WebView2 での確認-testing を計画する（手動または自動化）
  ②Go 試験で十分とみなす（実ブラウザでの表示確認を未検証のまま残す）。
- **各選択肢の影響**: ①は Wails の実ブラウザ操作の環境が必要。②は「ブリッジが三軸を
  運んだが、画面が実際に出しているか」が未確認のままになる。

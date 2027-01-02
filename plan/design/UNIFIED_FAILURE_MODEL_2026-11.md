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
| | | `technical_failure` |  infra・接続・実行側の障害。効果が残ったかどうかは、下の「効果不明」で別に示す |
| | | `partial_success` | 一部だけ成立した。効果が適用された可能性がある |
| 再試行 | `RetryPolicy` | `retryable` | 同じ操作identityのまま送り直せる |
| | | `not_retryable` | 要求を変えずに再送してはならない |
| | | `lookup_first` | **先に同じ操作identityで結果を照会**してから再送を決める |
| 効果不明 | `HasEffectUnknown()` | `bool` | 失敗後に副作用が残った可能性がある |

加えて`FailureCode()`（機械可読な理由）、`FailureMessage()`（人が読む説明）、`FailureCause()`（開発者向けの原因）を持つ。発生箇所は`Code`と、応答に残る`Stage`で表現する。

**`FailureMessage()`と`command.ReportedFailure`の文面は、出どころを確かめずに利用者へ返さない。** 技術障害と効果不明では、DBや記録の保存先が返したエラー文がそのまま入る。そこには、行の値や接続先が入ることがある。一方、入力の誤りでは、文面にしかない入力の名前を返さないと、利用者は何を直せばよいか分からない（設計候補）。

| 文の出どころ | 例 | 利用者へ返すか |
| --- | --- | --- |
| 書く前の検査が、要求と定義だけを見て作った文 | `missing inputs: [status]`、`field staus is not part of this operation` | 返す。入れてよいのは、入力の名前と、断った理由だけ。**本人が送った値でも書かない** |
| 入口が決めた固定の文 | 「保存されたかもしれない。送り直す前に確かめる」 | 返す |
| DB・記録の保存先・外部のシステムが返した文 | 重複したキーの値を含む一意制約の文 | 返さない。固定の文に替える |
| サーバーが保存先や認証から得た値 | 保存済みの値、業務範囲、ほかの主体 | 返さない。必要なら名前だけを書く |

- **コードだけを見て決めない。** `COMMAND_BUSINESS_DENIED`には、DBの制約の文が入ることがある。文を返してよいのは、業務の拒否で、保存先の失敗が原因でないときだけにする。
- **送られた値を書かないのは、秘密かどうかを入口が見分けられないためである。** モデルには秘密の型がない。入力欄を間違えたパスワードも、本人の答えから応答の記録や別の利用側へ広がり得る。本人は送った値を知っているので、名前と理由があれば直せる。型、版、桁数・文字数、夏時間で存在しない時刻の検査の文は、[#9505](https://github.com/hat47x/tei-platform/pull/9505)で値を除いた。
- 定義にない名前（綴りの間違い）は、送った本人への答えにだけ書く。名前も利用者が自由に書けるので、ログには残さない。画面は、命令や装飾として解釈せず、文字として表示する。
- **返しただけでは、画面の利用者には届かない。** 生成した更新の画面は、答えのコードから自分の文を選び、Hostの文は表示しない。入力名の誤りでも「入力または権限を確認してください」としか出ない。一方、新規入力の画面（[#9399](https://github.com/hat47x/tei-platform/pull/9399)）は、入力の誤りのときだけHostの文をそのまま表示する。**文に値が入れば、画面にも出る**ので、値を書かない規則は画面の規則でもある。画面で項目を示すには、文から名前を切り出さず、名前の欄を別に返す。欄は新しく決めず、Studioの作成の答えにある`input`（断った理由が指す入力1つの名前、[#9452](https://github.com/hat47x/tei-platform/pull/9452)）と、名前も意味もそろえる。値は、入力の検査がすでに持っている名前（`CommandPlan`の`Missing`と`Invalid`）から取る。更新のHostの答えと生成画面には、まだない。生成した中継は、知っている欄だけを読み直して返すので、中継の答えにも同じ欄が要る。名前は、**呼び出し側が要求に書いた名前**で返す。操作の入力名が画面の項目名と違うとき（項目`due`と入力`p_due`）は、受け口が項目名に直して答える。

**断った理由が違えば、利用者の次の行動も違う**（設計候補）。生成画面は、下のどの行にも「入力または権限を確認してください」と出すので、入力と権限以外の行では誤った案内になる。画面は、すでに持っているコードの一覧から行を選ぶ。一覧にないコードは、いまのとおり結果不明にする。

| 断った理由 | 主なコード | 利用者に伝える次の行動 | いっしょに返してよい名前 |
| --- | --- | --- | --- |
| 入力の誤り | `INVALID_COMMAND_INPUT`、`INVALID_REQUEST`、`KEY_INCOMPLETE`、`NOTHING_TO_SET` | 示した項目を直す | 入力の名前（`input`） |
| 権限がない | `COMMAND_UNAUTHORIZED`、`TARGET_PERMISSION_DENIED`、`TARGET_OUT_OF_SCOPE` | 権限の管理者に確かめる | なし。規則の名前も、対象があるかどうかも伝えない |
| いまは確かめられない | `TARGET_PERMISSION_UNAVAILABLE`、`TRANSITION_GUARD_UNAVAILABLE`、`COMMAND_PERIOD_STATE_FAILED`、`COMMAND_TRANSACTION_BEGIN_FAILED` | 権限がない、条件に合わない、とは言わない。時間をおいて、読み直してからやり直す。続くなら、運用の担当者に知らせる | なし |
| 締めた期間 | `COMMAND_PERIOD_CLOSED`、`COMMAND_PERIOD_CORRECTION_REQUIRED` | 入力を直しても通らない。期間が訂正の操作を宣言していれば、それを使う | 期間と、訂正の操作の名前 |
| 状態の条件を満たさない | `TRANSITION_GUARD_NOT_SATISFIED` | 読み直して、いまの状態を確かめる | 条件の規則の名前 |
| 読んだ後に値が変わった | `TRANSITION_GUARD_EXPECTATION_CONFLICT` | 読み直して、いまの値を確かめる | なし |
| 保存先が受け付けない | `COMMAND_BUSINESS_DENIED` | 業務の規則に合わないか、入力した値の長さ・桁・文字を保存先が持てない。入力を見直し、分からなければ運用の担当者に知らせる | なし。制約の名前から宣言した規則への対応がなく、値が長すぎるときのPostgreSQLの答えには列の名前がない |
| 構成の不足 | `HOST_NOT_CONFIGURED`、`COMMAND_EXECUTOR_UNAVAILABLE`、`COMMAND_AUTHORIZER_UNAVAILABLE`、`COMMAND_PERIOD_STATE_UNAVAILABLE`、`COMMAND_NOT_DECLARED`、`COMMAND_DATASOURCE_READ_ONLY`、`WRITER_MISMATCH`、`ENVIRONMENT_PREREQUISITE_MISMATCH`、`RECEIPT_UNAVAILABLE` | 利用者には直せない。運用の担当者に知らせる | なし |
| 入口が受け付けない | `HOST_REFUSED` | HTTPの状態で分ける。401はログインし直す。503（OIDCの入口だけ）は「いまは確かめられない」と同じ。ほか（403など）は「上のどれでもない」と同じ | なし |
| 上のどれでもない | 一覧にある残りのコード | 理由を決めつけず、運用の担当者に知らせる | なし |

- **結果を照会できる画面では、照会が先である。** 通信の再送で、先に届いた同じ保存が書いたかもしれない。要求の誤りだけで決まる拒否を除き、まず保存の結果を照会し、記録がないと分かってから、この表の行動を示す。照会の手段がない画面では、保存済みかを読み直して確かめることを、この表の行動より先に案内する。読み直して行が見えても、見えなくても、今回の要求の結果は確定しない。行は前からあったのかもしれず、後から現れることもある。「書いた」も「書いていない」も、今回の要求についての返事で、必要な項目がそろっている時だけ言う。始めた保存は、照会して記録がないだけでは、実行中でも終わった後でも「保存していない」にしない。書いた内容を元に戻せなかった時は、拒否ではなく結果不明にする。結果が分からないと伝える時は次に何を確かめるかを添え、書いたが記録を残せなかった時は両方を伝える。
- いまの実装は、入口ごとに違う。**新規入力の画面**は、入力の誤りでは「保存していません」と出す。それ以外で断られたときと不明のときは、保存済みかを確かめるよう案内する。ただし、どこを見ればよいかは示さない（送ったキーの値を添える直しは[#9545](https://github.com/hat47x/tei-platform/pull/9545)）。断られた理由も分けず、締めた期間や権限を確かめられないときも「同じ番号がすでにあるか、権限がない場合があります」と出す。**Studioの作成**は、不明のときと、返事が届かない・返事の形が正しくないときに「効果は不明：再送せず照会してください」と出し、実行のボタンを止めて、送信の入口でも断る（[#9530](https://github.com/hat47x/tei-platform/pull/9530)で統合済）。ただし、どう照会するかは示さない。
- **結果が不明の間は、同じ入力をそのまま送れる状態に戻さない**（設計候補）。文だけで再送を止めても、ボタンが押せれば二重に保存できる。新規入力の画面は、不明のあとボタンを止めたままにしている。ボタンを止めるだけでは足りず、送信の処理の入口でも断る。フォームの`requestSubmit()`は、止めたボタンを通らない。生成した更新の画面は、実行中と、再送できない結果の後の送信を入口で断っている。Studioの作成も、[#9530](https://github.com/hat47x/tei-platform/pull/9530)でこれにそろえた。続けるには、保存済みかを確かめてから、入力の画面を表示し直す。表示し直しは、利用者が確かめたかを調べない。同じ内容をもう一度送れるので、二重保存を永続的に防ぐものではない。
- **返事が届かない、返事の形が正しくないことは、断られたことではない。** Hostはもう保存しているかもしれないので、画面が自分で付けるコード（`HOST_TRANSPORT_FAILURE`など）も、保存では結果不明として扱う。読取りだけの操作と、書いた結果を残さない実行（StudioのCommand欄。メモリ上の保存先を、呼出しの終わりに捨てる）は、そのままやり直してよい。Workbenchの「受理して保存」は、返事が届かないときも、返事の形が正しくないときも、結果不明として照会へ進む。
- **保存の返事を待つ間は、その画面を消す操作を受けない。** 消すと、後から届く「結果不明」が利用者に見えず、同じ保存をもう一度送れてしまう。残した入力の画面は、描いた時の作業領域、Application、操作の指定がそのままの時だけ送る。それらが変わっていたら送らず、表示し直しを求める。Studioの操作画面は、待つ間は画面を消す欄を使えなくしている（[#9530](https://github.com/hat47x/tei-platform/pull/9530)で統合済）。Workbenchの「受理して保存」も、返事を待つ間は次の受理を送らず、後から選んだ対象を消さない。後から取ったReviewは、拒否や結果不明の間と、別の作業領域の保存が確定した時は残し、同じ作業領域の保存が確定した時は、古くなるので読み直して閉じる（[#9573](https://github.com/hat47x/tei-platform/pull/9573)で統合済）。同じ照会を重ねて出した時、遅れて届いた返事は、その後の保存の結果不明を消さない（[#9628](https://github.com/hat47x/tei-platform/pull/9628)で統合済）。
- Workbenchの「受理して保存」の不明は、画面が候補の印を、Hostが候補を、それぞれ動いている間だけ持つ。印が解けるまで、作業領域を切り替えても、Reviewを取り直しても、受理は送れない。印を手放して次へ進む操作は、いまはない。Studioを起動し直すと両方が失われ、決定記録があっても、この画面から前の候補は照会できないので、定義ファイルを確かめる。照会が「記録がない」と答えるのは保存を始めていない候補だけで、その時は定義ファイルを観測し直して、新しいReviewを取る。保存は確定したが記録を残せなかった時は両方を伝え、記録を埋めるために送り直さない。いまの画面は両方を伝える（[#9540](https://github.com/hat47x/tei-platform/pull/9540)で統合済）が、送り直さないことと、記録の欠けを知らせる先は出していない。
- **`HOST_REFUSED`は、理由ではなく、断った場所を表す。** 生成した中継は、HostがJSONでない4xxで断ったときに、このコードを付ける。OIDCの入口（[#9525](https://github.com/hat47x/tei-platform/pull/9525)）も、要求をアプリへ渡す前に断ったときに付ける。401はログイン切れか本人の確認の失敗で、503は本人の確認先が応答しないときで、これを返すのはOIDCの入口だけである。403には、送信元の不一致、CSRFの不一致、操作の権限なしが混じるので、「権限がない」とは言わない。
- `HOST_REFUSED`でも「保存していない」とは言わない。その要求は書く前に断られているが、通信の再送で先に届いた同じ保存が、書いたかもしれないためである。401なら「ログインし直して、保存済みかを確かめる」と案内する。
- **同じ理由でも、送り先で答えが変わる。** Hostが権限を確かめられずに503 `TARGET_PERMISSION_UNAVAILABLE`で断ったとき、Hostへ直接送った画面は、断られたと分かる。生成した中継を通すと、渡すコードでなければ502の結果不明になる。中継が5xxをそのまま渡すのは、書く前に断ったか、書いた後に取り消したと分かっているコードだけである。`main`の更新の中継は`ENVIRONMENT_PREREQUISITE_MISMATCH`・`TARGET_PERMISSION_UNAVAILABLE`・`RECEIPT_UNAVAILABLE`を渡し（[#9525](https://github.com/hat47x/tei-platform/pull/9525)）、作成の中継は`ENVIRONMENT_PREREQUISITE_MISMATCH`だけを渡す。このため、作成では権限を確かめられない503が502の結果不明になる。JSONでない503は、だれが返したかを中継が見分けられないので、どちらの中継でも結果不明のままにする。この場合、画面は「時間をおく」ではなく、結果不明の案内を出す。
- `COMMAND_PERIOD_STATE_UNAVAILABLE`は、名前は「いまは確かめられない」と似ているが、締めの状態を読む先が構成されていないという意味である。時間をおいても直らない。
- 値の長さ・桁・文字の誤りは、宣言から分かるものを、書く前の検査で断るのが先である。その場合は「入力の誤り」になり、項目も示せる。保存先まで届いたものは、制約の違反と同じコードになる（[#9501](https://github.com/hat47x/tei-platform/pull/9501)）ので、行を分けない。

権限は、期間や状態より先に確かめる。権限のない人に、期間が締まっているかどうかなどの業務の事実を伝えないためである。再送についての案内（読み直してから判断する）は、この表とは別に、これまでどおり添える。

| 入口 | 返すもの | いまの実装 |
| --- | --- | --- |
| 業務の利用者がネットワーク越しに使う入口 | コード、再試行方針、上の表で「返す」とした文 | 宣言した更新のHostは、上に書いた値を除いて守る。[`reference/interface-adapter`](../../reference/interface-adapter/README.md)のHTTPとIPCは、文面をそのまま返す。合成の参照実装なので害は出ていないが、本番の入口の手本にはできない |
| 生成したアプリの読取りの画面とJSON | 生成したコードが自分で書いた文（接続が未設定、届かない、読み取れない、明細のキーが重複）と、直すべき環境変数の名前 | `main`では、DBドライバーの文が後ろに付き、接続先のアドレス・DB名・利用者名や、SQLが断られた理由が画面に出る。直しは[#9511](https://github.com/hat47x/tei-platform/pull/9511)。ドライバーの文は、画面にも起動した端末にも出さない。端末には、原因の種類（接続の拒否、時間切れ、一覧にあるSQLSTATE、エラーの型）だけを足す |
| 開発者が手元で使うCLIとStudio | 文面もそのまま返す | そのまま返す。業務データのあるDBへつなぐと、値が画面に出る |

ログに残してよいものは、[第一Web TargetのREADME](../../tools/reference-first-web-target/README.md)に書いてある。ログは集められ、転送もされるので、利用者へ返す文と同じく、値・接続先・DBの文を入れない。文から後ろを切り落として分けることはせず、**自分で書いた文と原因を、エラーの別の欄に持つ**。どちらの欄か分からないエラーは、固定の文にする。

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
| `COMMAND_TRANSACTION_BEGIN_FAILED`、`COMMAND_ROLLBACK_FAILED`、`COMMAND_COMMIT_FAILED`、`COMMAND_EXECUTION_FAILED`、`COMMAND_RECORD_FAILED`、`TIMEOUT` | technical_failure | retryable |
| `COMMAND_PERIOD_STATE_UNAVAILABLE`、`COMMAND_PERIOD_STATE_FAILED`、`COMMAND_PERIOD_SCOPE_UNAVAILABLE`、`COMMAND_PERIOD_SCOPE_UNKNOWN`、`UNDECLARED_COMMAND_EFFECT`、`UNDECLARED_COMMAND_OUTCOME` | technical_failure | not_retryable |
| 上記の技術障害で`EffectUnknown` | technical_failure | **lookup_first** |
| `COMMAND_EXECUTOR_UNAVAILABLE` | technical_failure | retryable |

`EffectUnknown`が立つ技術障害はすべて`lookup_first`へ昇格する。コードを個別に列挙しなくて済むように、昇格は`Retryable()`の中で一度だけ行う。

表の`retryable`は、効果不明の印がないときの値である。**実行を始めた後の失敗が、最後まで`retryable`のままでよいのは、2.4で「書いていない」と証明できる場合だけ**である。時間切れ（`TIMEOUT`）も同じで、証明できなければ効果不明にする。

**この表と`command.ExecutionError`には、まだ差がある**（2026-12-26、コードの確認）。規則は表のほうであり、直すのはコードである。

| コード | 表の規則 | いまの実装 | 起きること |
| --- | --- | --- | --- |
| `COMMAND_EXECUTOR_UNAVAILABLE` | technical_failure | business_rejection | 構成の不足が、業務の拒否に見える |
| `COMMAND_PERIOD_CORRECTION_REQUIRED` | business_rejection（締めた期間の訂正は、決まった操作でだけ行える） | 一覧にないため、既定のtechnical_failure | 業務の拒否が、障害に見える |

次は、表の側もまだ決まっていない。

- 構成の不足の扱いがそろっていない。`COMMAND_EXECUTOR_UNAVAILABLE`は再送可、`COMMAND_AUTHORIZER_UNAVAILABLE`は業務の拒否、`COMMAND_PERIOD_STATE_UNAVAILABLE`は再送不可の技術障害である。
- `COMMAND_PERIOD_STATE_FAILED`は、期間の状態を読むときの一時的な障害でも再送不可になる。
- `COMMAND_LIFECYCLE_REFUSED`、`COMMAND_LIFECYCLE_UNAVAILABLE`、`COMMAND_DATASOURCE_READ_ONLY`は表になく、既定のtechnical_failure／not_retryableになる。

`COMMAND_COMMIT_FAILED`と、実行に成功した後の記録の失敗（`COMMAND_RECORD_FAILED`）は、常に`EffectUnknown`を立てるので、常に`lookup_first`になる。commitの成否が確定できない失敗を、そのまま再送させないためである。

### 2.4 「書いていない」と言えるのは、取引の全体を知る層だけ

- 状態: **設計候補**。`command.Invoker`での実装は[#9390](https://github.com/hat47x/tei-platform/pull/9390)と[#9391](https://github.com/hat47x/tei-platform/pull/9391)である。この二つは`main`に入っている。効果不明の扱いと引継ぎの制限は、[#9485](https://github.com/hat47x/tei-platform/pull/9485)で入れる。分類の課題は[#8350](https://github.com/hat47x/tei-platform/issues/8350)。

保存が失敗したとき、エラーの内容だけでは、書込みが残っていないとは言えない。同じ「版の競合」でも、保存の前に自分の行を書いてから標準の保存を呼ぶ実行部品なら、その行は残っている。それを業務の拒否と報告すると、呼出し側は「何も起きていない」と読んでしまう。

そこで、二つの問いに分けて答える。証明できない失敗は、拒否でも再送可でもなく、**効果不明**である。次の図は守るべき規則で、いまのコードとの差は最後の表に書く。

```mermaid
flowchart TD
  F[保存が失敗した] --> U{COMMITの成否が分からないなど、効果不明の印があるか}
  U -->|ある| X[技術障害・照会が先]
  U -->|ない| P{書込みが残っていないと、だれが実行したかから証明できるか}
  P -->|できない| X
  P -->|できる| R{何が断ったか}
  R -->|実行部品の構成が足りない| G[技術障害・再送不可]
  R -->|前提が古い、並行する取引の取消し| K[業務の拒否：競合]
  R -->|保存先の規則| B[業務の拒否]
  R -->|権限の取消し| A[業務の拒否：権限なし]
  R -->|一時的な障害、一覧にない番号| E[技術障害・再送可]
```

**一つ目の問い：書込みが残っていないと証明できるか。** 答えは、エラーの文面ではなく、だれが実行したかで決める。

| 実行した部品 | 証明できるか | 理由 |
| --- | --- | --- |
| 標準のPostgreSQL実行部品。保存処理を差し替えていない | COMMITに達していなければ、できる。COMMITに達しても、DBが番号（`23`・`P0`で始まるもの、`40001`、`40P01`）で断ったときは、できる | 一つの取引だけを使い、失敗すれば全体を巻き戻す。Hostが渡す取引内の確認処理がCommitも外部への書込みもせず、DBのトリガーが取引の外へ書かないことが前提 |
| 参照用のメモリ保存 | できる | 書く前に検査し、断った削除は元へ戻す。一つの保存先を同時に使わないことが前提 |
| `effectcommit`が`Denied`か`Conflict`と答えた | できる | 一つの取引の中で断り、COMMITせずに巻き戻す（[#1174](https://github.com/hat47x/tei-platform/issues/1174)）。ほかのエラーは含まない。アダプターを埋め込んだ別の部品は、先に書けるので含まない。一つの取引で書けないと宣言した`Provider`（`GuaranteeNotAtomic`）も含まない。何も宣言しない`Provider`は信用するので、分けて書くなら宣言する |
| 何も保存しない参照実行 | できる | 書く処理がない |
| 上を包んだ部品、保存処理を差し替えた部品、そのほか | できない | 先に何かを書いたか、外へ送ったかもしれない。印を付け忘れても、Invokerには見えない |
| 上の「できない」部品で、Invokerの`UnitOfWork`は巻き戻せた | できない | 実行部品の契約は、その取引を使うことを求めていない。巻き戻せたのは、使った分だけである |

**二つ目の問い：何が断ったか。** 証明できる場合だけ、次のように答える。

| 断ったもの | コード | 呼出し側がすること |
| --- | --- | --- |
| 版、期待した値、明細の集合が、読んだときと違う。版か期待値を述べた更新・削除の対象行や、明細を照合する見出しの行がない。DBが、並行する別の取引を理由に取り消した（直列化の失敗`40001`、デッドロック`40P01`） | `COMMAND_RESOURCE_CONFLICT` | 読み直して、決め直す |
| DBが返した制約違反（一意、外部キー、必須、検査など）。DBが、書込みか、その前にキーなどを読む文で断った値（長すぎる`22001`、範囲を超える`22003`・`22008`、列の型に読めない`22P02`・`22007`、DBの文字コードで表せない`22021`・`22P05`）。DBへ送る前に保存処理が見つけた、必須の欠落・NULL・型の違い。一回の保存に同じキーが二度ある。前提を述べていない更新・削除の対象行がない | `COMMAND_BUSINESS_DENIED` | 要求を直す |
| 一つのキーが、保存済みの二行以上に一致する | `COMMAND_BUSINESS_DENIED` | 要求では直らない。保存済みの行を直す |
| `effectcommit`の`Conflict`（版か、同じ操作IDの内容が違う） | `COMMAND_RESOURCE_CONFLICT` | 読み直して、決め直す |
| `effectcommit`の`Denied`（権限か業務の条件を満たさない） | `COMMAND_BUSINESS_DENIED` | 権限か要求を直す |
| 実行部品の構成が足りない | `UNDECLARED_COMMAND_EFFECT` | 要求では直らない。構成を直す |
| 取引の最初に確かめ直した権限が、取り消されていた | `COMMAND_UNAUTHORIZED` | 権限を得る |
| その権限を確かめられなかった。DBの既定が`REPEATABLE READ`で、取消しの確定を待った場合も入る | `COMMAND_TRANSACTION_BEGIN_FAILED` | 後で送り直せる。取り消されていた場合は、送り直すと「権限なし」になる。何も書かれていない |
| 接続の既定の分離レベルが、明細の照合に合わない | `COMMAND_TRANSACTION_BEGIN_FAILED` | 分類は再送可だが、DBの設定を直すまで通らない |
| ロック待ち、切断、分類の一覧にない番号 | `COMMAND_EXECUTION_FAILED` | 送り直せる。段階を記録する入口では、下の制限がある |

- 制約の種類は、SQLSTATEなどの番号を先に見て判定する。文面は言語や版で変わるので、番号の代わりにしない。
- 一つのSQL文だけを見る層（`sqlgen.DatabaseFailure`）は、直列化の失敗を「効果不明」とする。その文より前の書込みを知らないためである。取引の全体を持つ層は、全体を巻き戻したと言えるので「競合」と答える。**答えが違うのは矛盾ではなく、知っている範囲の差である。**下の層が効果不明の印を付けて返したときは、上の層はその印を消さない。標準の保存は、取引の中で起きた直列化の失敗に印を付けずに返す。
- ここで言えるのは「この一回の実行では書いていない」までである。同じ操作が先に届いていた可能性は、分類では分からない。

#### この規則が守れないとき

- **照会の手段がない部品では、不明のまま残し、運用担当者へ渡す。** 自動でも、同じ操作としても、送り直さない。行き止まりを避けるために「再送可」と答えることはしない。二重の書込みは、待つことより取り返しがつかない。
- 人が待つのをやめて新しい操作として決め直すときは、読み直した版を前提にし、前の操作は不明のまま残す。この手順は[#9474](https://github.com/hat47x/tei-platform/pull/9474)で「業務操作と確定後の効果」の5章に提案しており、まだ`main`にない。版を比べられない作成や外部への送信は、読み直しても二重を防げない。
- **不明を引き継ぐ者も、実行せずに照会する。** 手順は[#2564の仕様](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md)の`unknown`の回復が正本である。`LifecycleInvoker`の引継ぎは、照会ではなく再実行なので、もう一度実行すると前の試行の結果が分かり、二重にも書かない部品だけに許す。いまは、書込みと同じ取引に受取記録を残し、書く前にそれを探す部品（`effectcommit`）だけである。ほかの部品では引継ぎを断り、記録を`unknown`のまま残す。何も保存しない参照実行も断る。二重には書かないが、その成功は前の試行が確定したかを示さず、照会していない保存を成功と記録してしまうためである。標準のPostgreSQL保存も断る。版を比べる更新は二重にならないが、確定済みの更新を再実行すると「競合」になり、拒否と記録してしまうためである。許した引継ぎが失敗したときも、理由によらず`unknown`のまま残す。権限の取消しなどは今回の実行の答えで、前の試行の確定を否定しない。
- **`effectcommit`の引継ぎが二重に書かないのは、前と同じOperationIDを渡したときだけである。** 段階の記録はCommand IDしか持たず、OperationIDを新しくして読み直した版を渡すと、受取記録が見つからずにもう一度書く。Invokerはこれを検査しない。OperationIDを変えないことは、呼び出す側の責任である（[#2564の仕様](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md)）。
- 引継ぎを断った答えには、効果不明の印を付けない。印は「この呼出しが書いたかもしれない」という意味で、断った呼出しは何も実行していない。前の試行は不明のままなので、段階の記録を見る。
- 払う費用は、包んだ部品が何もしないうちに断った場合も不明になることである。印がないことを「書く前だった」の証明には使わない。証明できる部品は、契約で示してから上の表に足す。
- **「確定したと分かっている」失敗は、不明とも拒否とも区別し、照会が先と答える。** 取引を確定した後で、必須の監査の記録だけが保存できなかった場合がこれに当たる。監査を付ける層は確定を見届けているので、「効果不明ではない・照会が先」と答える。照会で閉じるのは保存の結果だけで、欠けた記録の扱いは[横断関心チェーンの3.1](CROSS_CUTTING_CONCERN_CHAIN_2026-12.md#31-確定した後に必須の記録を残せなかったとき)に従う。Invokerはそれを包むとき、二つとも保つ。「照会が先」を落とすと再送可になり、確定した行が二重になる。
  - 証明できない部品から受け取ってよいのは、このように部品自身が「照会が先」とはっきり答えた場合だけである。何も述べていない失敗や「再送可」は、今までどおり効果不明にする。どちらに転んでも、送り直しは促さない。
  - 受け取る側は、効果不明の印だけで分けない。印がなくても「照会が先」なら、拒否と記録したり表示したりしない。段階の記録では`unknown`に残し、照会で閉じる。
  - 入口が外へ返すコードは、効果不明と同じ`COMMAND_EFFECT_UNKNOWN`にする。コードだけを受け取る側は、ほかのコードでは再送可か拒否と読んでしまう。確定していることは、文面と境界の答えに残す。
- 業務の拒否にするのは、一覧にあるものだけである。一覧にないものを拒否へ倒すと、本当の障害を「要求が悪い」と伝える。`22`で始まるほかの番号も障害のままにする。ゼロ除算（`22012`）のように、DB内の処理の誤りを含むためである。
- クラス`22`の拒否は、依頼の値が原因であることを証明しない。トリガ、生成列、DEFAULT、制約の中の式も同じコードを返す。原因はDBサーバのログ（`CONTEXT`）で確かめる。
- 何度送っても通らないのに「再送可」と答える失敗が、二つ残っている。
  - モデルでは64ビット整数、DBの列は32ビット以下で、値が列の範囲を超える場合。ドライバーが送る前に断り、番号が付かない。文面では判定しない。直すのは分類ではなく、モデルと列の型のずれである。
  - 明細行に、定義にない項目や、キーの欠けがある場合。

標準の保存では、`40001`と`40P01`を競合と答える。COMMITより前に返ったものも、COMMITへの答えとして返ったものも同じである。どちらもDBが取り消したと言え、利用者がすることも、読み直して決め直すことだからである。**COMMITへの答えが`40003`や番号のない失敗のとき、そして効果不明の印が付いた失敗は、照会が先のままである。**証明できない部品から返った`40001`と`40P01`も、効果不明のままにする。TEIは、競合した保存を内部でやり直さない。前提を変えずにやり直すと、変わった行を利用者が見ないまま上書きし得る。決めた経緯と測った結果は[#8350](https://github.com/hat47x/tei-platform/issues/8350)にある。

いまの実装には、次の穴が残っている。

| 穴 | 起きること |
| --- | --- |
| `LifecycleInvoker`は、効果不明の印がない失敗をすべて`rejected`と記録し、同じCommand IDの再送を断る | 「再送可」と答えた技術障害を、同じCommand IDでは送り直せない。証明できない部品の失敗は`unknown`と記録されるので、これには当たらない |
| `tei run-plan`の手順の実行は、「照会が先」でない失敗を、理由によらず`rejected`と表示する | 書く前の技術障害（取引を始められないなど）も、業務の拒否と同じに読める。書いていない点は正しいが、要求を直せば通ると読み違える |
| 照会の結果を段階の記録へ反映する入口が、CLIとStudioにない | CLIの`-lifecycle-takeover`は、いまの実行部品ではいつも断る。結果を確かめた後も、記録は`unknown`のまま残る |
| Studioから導出した書込みを動かす入口は、Hostが標準の部品を包まずに組み込んだと証明できないとき（`StandardWriteProof`がないとき）、実行部品が返したエラーを、理由によらず「効果不明・照会が先」と答える | 二重の書込みは促さないので安全である。しかし、この構成では、制約違反も版の競合も、利用者には「結果が分からない」としか伝わらない。部品を包んだHostも同じである。証明できる構成では、部品の分類をそのまま渡し、分類のない失敗と結果不明は照会が先のままにする（[#9635](https://github.com/hat47x/tei-platform/pull/9635)、`TestAProvenStandardWriteClassifiesImmediateAndCommitConstraintsAtRealPostgres`）。以前はどの構成でも「効果不明」だった（[確認の記録](https://github.com/hat47x/tei-platform/pull/9512#issuecomment-8135334964)） |
| 番号が`23505`でない失敗も、文面に一意制約の語（`duplicate key`など）があれば、保存は重複と答える。番号を知っている別の種類の失敗も含む。`sqlgen.DatabaseFailure`は、番号が一覧にあれば番号で分け、一覧にない番号と番号のない失敗は文面で分ける | 別のエラーを、重複や業務の拒否と答え得る |
| CLIの`tei collection-save`は、保存の失敗を理由によらず終了コード1の`COLLECTION_SAVE_FAILED`で答え、競合の結末は終了コード0で返す | 結果が分からない保存を、呼び出したスクリプトは「断られた」と読み、競合を「保存した」と読む。直した後の表は[保証の境界の3.1](https://github.com/hat47x/tei-platform/pull/9479)（暫定）にあり、試作の9場面は[実PostgreSQLで確かめられている](https://github.com/hat47x/tei-platform/pull/8917#issuecomment-8146958357) |
| CLIの`tei run-plan -execute`と`tei view -execute`は、終了コードで結果不明を区別しない | `run-plan`は手順が拒否・失敗・結果不明で止まっても終了コード0と`ok: true`、`view -execute`はCommandの実行失敗を1で返す。どちらの実行入口も結果不明かを終了コードで分けない（読取り専用の`view -environment`の分類はここでは扱わない）（[#6961](https://github.com/hat47x/tei-platform/issues/6961)）。終了コードだけを見るスクリプトは、実行できた、または何も変わっていないと読む。コードの読み取りで、実行しては確かめていない。記録と対応方針は[保証の境界の3.1](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md#31-同時更新の断り方と分離水準)にあり、Command実行失敗の対応は未了 |

#### この規則を覆す反例

| 誤った実装 | 起きること | 落とす試験 |
| --- | --- | --- |
| エラーの種類だけを見て拒否と答える | 包んだ部品が先に書いた行を、「書いていない」と報告する | `TestInvokeNeverTakesARefusalFromAnExecutorItCannotProve` |
| 証明できない部品の、印のない失敗を「再送可」と答える | 先に書いた行が、再送で二重になる | `TestInvokeNeverTakesARefusalFromAnExecutorItCannotProve` |
| 引継ぎで、受取記録を持たない部品をもう一度実行する | 確定していた書込みが二重になる | `TestLifecycleInvokerMarksCommitFailureUnknown` |
| 何も書かない実行で引き継ぐ | 照会していない保存を、成功と記録する | `TestLifecycleInvokerMarksCommitFailureUnknown`、`TestLifecycleTakeoverLeavesAnUnknownOutcomeUnknown` |
| 引継ぎが断られたら、前の試行も拒否と記録する | 確定した保存を、未実施と読む | `TestARefusedTakeoverStaysUnknown` |
| 証明できる部品を包んだ部品も、同じに信用する | 包んだ部品が先に書いた行を、「書いていない」と報告する | `TestOnlyTheAdapterItselfProvesARefusal` |
| 確定した後に必須の記録が残せなかった失敗を、「再送可」か拒否と答える | 確定した行が、再送で二重になる。または未実施と読む | `TestTheCapstoneKeepsTheCommittedRowWhenTheRequiredAuditRecordCannotBeStored`、`TestAKnownEffectIsNeitherUnknownNorRejected`、`TestAdaptersAgreeOnWhyAnOperationFailed`、`TestTheHostNeverCallsACommittedSaveRefused`、`TestACommittedButUnrecordedStepIsNotCalledARefusal` |
| COMMITの失敗をすべて「書いていない」と読む、または成否の分からないCOMMITを自動でやり直す | 確定した行が二重になる。または未実施と読む | `TestACommitWhoseOutcomeIsUnknownIsNotSavedAgain`（偽の取引を使う試験で、実DBでの確認ではない。必須試験の一覧にも入っていない） |
| 効果不明より先に、拒否の種類を見る | 成否の分からないCOMMITを、拒否と報告する | `TestAnUnknownEffectIsNeverProvenUnwritten` |

### 2.5 畳む側は分類を落とさない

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

1. **業務拒否に`lookup_first`を付けない。**業務拒否は効果がないので、照会する理由がない。
2. **効果不明のない技術障害だけが`retryable`。**効果不明なら`lookup_first`。
3. **未知のコードは`technical_failure`/`not_retryable`。**安全側に倒す。
4. **畳む側は契約を持つerrorから分類を写す。写す元がないときだけ既定を使う。**
5. **応答に`kind`を出さない口を作らない。**呼出し側がコード一覧を持たなくて済うようにするため。
6. **内部で自動的にやり直す部品も、`retryable`だけを見る。**成否の分からない保存をやり直すと、確定した保存を二度書くか、二度目が重複で断られて、保存したのに拒否と報告する（`TestSaveUnitNeverRepeatsAnUnknownOutcome`）。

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

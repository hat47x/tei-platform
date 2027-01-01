# First Web Target Reference

`ISSUE-000007` / Gate Cへ向けた第一Web Targetの最小Reference実装です。

このtoolはProduction Web Runtimeでも、Target-neutral Presentation IRでもありません。Gate Bで固定した`order_entry`のCanonical / Driver meaningを、Web固有の第二正本を作らずにHTTP / HTMLへProjectionできるかを確認するためのReference-specific adapterです。

## 現在のincrement

現在は **standard / Custom UI shared Command boundary** まで進んでいます。

- `reference/workspace`を通常のWorkspace loaderで読む
- `driver.Resolver`でApplication Patternを解決する
- reference / header-detailのContract QueryをDriverでexact resolutionする
- command PatternのCapability Bindingが解決可能であることを確認する
- Handover Baseline `B / R`とTarget build revision `T`を別identityとしてmanifestへ保持する
- 同じProjectionからHTMLとJSON manifestを生成する
- `/scenario/read`でbrowse → record → customer reference → order-lines header-detailを同じmapped rowから実行する
- reference / header-detailはDriverのEnvironment-aware Contract Query resolutionを通す
- `POST /scenario/submit`でAuthentication → read → Canonical Validation → Authorization → Command → separate Observationを実行する
- Authentication / Authorizationの`denied`をBusiness Outcomeとして保持し、Execution Errorへ変換しない
- Command Business ResultとObservationを別結果として保持する
- `/custom-submit`のCustom UIもJSON APIと同じ`commandScenarioRunner`を利用する
- Custom UI固有差をform / layout / HTML renderingへ閉じる
- credentialをresult / Evidenceへ保持しない
- synthetic runtime fixtureはCanonical dataと分離する
- browseはcurrent Driver APIにEnvironment-aware executor selectionがないため、Environment instanceをWeb側で推測しない

まだ行いません。

- actual browser replay / Functional Evidence取得
- screenshot / Visual Fidelity Evidence取得
- Gate C Functional Evidence
- Gate C Visual Evidence

## 起動と効果直前の認可（#7153 判断2）

この Target は開発用サーバーです。起動は `workspace.Load` と Validation だけで、検証エラーがあれば HTTP を公開する前に診断を出して `WORKSPACE_INVALID` で止まります（読込みの失敗は `WORKSPACE_LOAD_FAILED`）。Host の受理照合（Source Reader）、`.tei/decisions/`、診断用の起動フラグはありません。

状態を変える直前の確認は `command.hostEffect` が受け持ちます。Host はここへ本番の IAM を差し込みます（埋め込みでは `webHostWiring.hostEffect`）。認可の判断（最初の確認、セッション経路の確認、標準の `hostEffect`）は、そのたびに `-legacy-users` と `-legacy-authorization` のファイルを読み直します。そのため、送信の合間にファイルで足した権限も取り消した権限も、再起動なしで次の送信から効きます。起動時の読込みは、ファイルが読めることの確認だけに使います。効果の直前で権限が無いと分かったときは、最初の確認と同じく業務の結果として拒否し（Stage `authorization-denied`）、状態は変えません。ファイルが読めない、または壊れているときは、状態を変える前に `HOST_EFFECT_GRANT_UNAVAILABLE`（Stage `host-effect-grant-denied`）の実行エラーになります。Host が差し込む `hostEffect` は、拒否を `errHostEffectDenied` で返すと同じ扱いになります。効果の直前の `hostEffect` が拒否したときは、結果の `authorization` は最初の確認の判断（allowed）のまま残ります。拒否は Stage で判断してください。ログイン（認証）とセッションの紐付けは起動時に読んだ利用者を使うため、後から足した利用者がログインするには再起動が要ります。対象は今は `order/<id>` で渡しており、Source ID で渡すことは後続の課題です。この開発用サーバーの Evidence は G2 に数えません。実DBへの書込みフラグ（判断2の4点目。環境変数名は #7160 判断3 を待ちます）と、Evidenceの既存欄で開発サーバーの実行と見分ける仕組みはまだありません。出荷CLIの受注確定は合成状態にだけ書きます。この経路を実Chromeで確かめることは、まだしていません。

宣言した更新とメッセージ文言の保守が失敗したとき、Hostのログには拒否コード、一覧にあるSQLSTATE（ないものは `not listed`）、エラーの種類、文面が決まっている通信などのエラーだけを残します。DBのエラー文と、エラーに付く表・列・制約の名前は、業務の値を含むことがあるので、ログにも応答にも出しません。値や制約の名前を調べるときは、DB側のログを使ってください。認可の規則が断ったときは、操作と対象のキーを、改行などをエスケープした1行で残します。

## 新規作成の画面と日時の時間帯

`-declared-update-config` に `bind http-api` を宣言した作成の操作を書くと、その経路の `GET` が入力画面を返し、`POST` が保存します。`POST` の本文は、画面の項目名（属性名の最後の部分）から文字列の値への対応です。真偽も `"true"` か `"false"` の文字列で送ります。

日時の入力欄には時差がありません。どこの時刻として読むかは、`application.tei` に IANA の名前で宣言します。

```tei
application order_entry {
    uses semantic sales
    time-zone Asia/Tokyo
}
```

- 画面は日時の項目名に時間帯を添え、受け口が保存の前に時差を付けます。時差つきで届いた日時は、そのまま使います。
- 宣言がなければ、日時の欄は文字の入力になり、時差のない日時は断ります。
- 夏時間の切替えで存在しない時刻と、2回ある時刻は、推測せずに断ります。
- 宣言が使われるのは、この新規作成だけです。更新、一覧の表示、`-time-zone`（`tei run-plan`）には影響しません。

## 実行

Target build revisionは実際に実行するcheckoutから取得します。

```bash
TARGET_REVISION="$(git rev-parse HEAD)"

go run ./tools/reference-first-web-target \
  -workspace reference/workspace \
  -application order_entry \
  -baseline-id B \
  -baseline-revision e5231839a5dcc62cce1181a2731fcb7c70d16736 \
  -target-revision "$TARGET_REVISION" \
  -listen 127.0.0.1:8080
```

入口:

- `/` — minimal HTML projection
- `/manifest.json` — 同じProjectionのJSON
- `/scenario/read?from=2026-09-18T08%3A30%3A00Z&row=0` — Reference診断用read-only slice
- `POST /scenario/submit` — Authentication / Validation / Authorization / Command / Observation
- `/custom-submit` — 同じCommand Scenario境界を使うCustom HTML UI
- `GET /custom-submit/result/<receipt>` — POSTが算出した結果ページを再表示するGET専用の一時receipt
- `/healthz` — process health

### Custom Submit UIのPOST・再表示・再読

`POST /custom-submit`は結果を直接描画せず、プロセス内だけに置く短命の表示receiptへ結果ページを保存して`303 See Other`で`GET /custom-submit/result/<receipt>`へ遷移します。結果画面の更新・戻る・進むはGETだけを行い、Commandを再実行しません。receiptは推測不能なランダム値で、操作IDや業務キーによる照会入口ではなく、再起動・保持期限切れのあとは結果を表示できません。receiptを失った画面は結果不明を成功として扱わず、Commandを再送できるフォームも表示しません。`303`と`GET /custom-submit/result/<receipt>`配下のすべての応答（結果表示、期限切れ・不明tokenの404、不正なtoken・methodの拒否）は`Cache-Control: no-store`を返し、保持期限を過ぎた結果をブラウザや仲介にキャッシュ表示させません。結果画面の再読linkは既存の`GET /scenario/read`（認可ゲートを持たないReference診断read）だけを指し、書込みを実行しません。詳細な分類は`operation_result_display.go`のままです。

### submit Command例

credentialはReference専用のsynthetic verifierへ渡すruntime inputであり、responseへは残しません。

```bash
curl -sS -X POST http://127.0.0.1:8080/scenario/submit \
  -H 'content-type: application/json' \
  -d '{
    "loginId":"legacy-order-editor",
    "credential":"editor-secret",
    "from":"2026-09-18T08:30:00Z",
    "row":0
  }'
```

`editor-secret`はReference fixture用のsynthetic値であり、production credentialではありません。

### 第二Application `repair_intake` の顧客照会

`-application repair_intake`で起動すると、`order_entry`用のread / command runnerは付かず、顧客照会だけが有効になります。Applicationごとに存在するrunnerだけを付け、runnerが別のApplicationを実行する場合、またはどのApplicationを実行するか宣言しない場合は、起動時に拒否します（manifestと実行内容の食い違いを防ぐため）。

```bash
go run ./tools/reference-first-web-target \
  -workspace reference/workspace -application repair_intake \
  -baseline-id B -baseline-revision e5231839a5dcc62cce1181a2731fcb7c70d16736 \
  -target-revision "$(git rev-parse HEAD)" -listen 127.0.0.1:8080
```

- `/customer-lookup?customerId=11` — Customer IDを入れる画面。照会結果、実行の根拠、結果が主張しないこと、未解決を表示する
- `/scenario/customer-lookup?customerId=11` — 同じrunnerを使うJSON

Customer IDから`repair_intake.intake.customer_id`のmapped rowを作り、`repair_intake.customer_reference`をDriverのEnvironment-aware Contract Query resolutionで実行します。`order_entry`が使う`customer.customer`の意味とContract Query（`master_data.customer`の`find_by_id`）を、コピーせず同じidentityで使います。

JSON結果では、HTTP入力を`requestedCustomerId`として明示します。これは入力値を記録するruntime stateであり、business occurrence identifierの宣言ではありません。同様にRead Scenarioの`selectedRowIndex`はruntime上の選択位置です。mapped row、Contract Queryの結果row、個々のAttribute値も、それだけではbusiness identityのEvidenceになりません。`scenarioId`、`applicationId`、Environment、Instance、executor binding等のidentityも実行文脈を示すもので、business data identityとは別です。

限界:

- developmentのExecutorはsynthetic fixtureで、実Databaseへの接続ではありません。
- productionにはContract Query executor bindingが無く、productionでは実行できません。developmentのExecutorへ代替しません。
- 認証の門はありません（Reference診断用）。
- Customer IDを整数へ変換するのはTarget内のfixture上の選択で、Canonicalな型規則ではありません。
- `requestedCustomerId`、`selectedRowIndex`、mapped row、result rowをbusiness keyへ昇格しません。business identityはCanonical / accepted Evidence側で別に確認します。

## Authority boundary

```text
Authoritative Source / Canonical World
          ↓
Driver Resolver
          ↓
Reference Web Projection
          ↓
HTML / JSON
```

Web側は次をauthorしません。

- Semantic Data / Relation
- Query / Contract
- Datasource access
- Validation
- Authorization
- Capability
- Business Result / Outcome
- Observation meaning

`presentationCandidate`（collection / item / relation-selection / detail-collection / command-invocation）はWeb Targetで観測するためのtarget-local labelです。Canonical Pattern kindではありません。

## Visual review states

Custom UIはVisual Evidenceで比較する主要状態を、raw JSON一枚ではなく構造化HTMLとして分離表示します。

- success: Selected order / Customer reference / Order lines / Validation / Command Business Result / separate Observation
- authorization denied: Business OutcomeとしてAuthorization denialを表示
- validation not-satisfied: Canonical Validation結果を表示し、Command / Observationを出さない
- execution error: partial Scenario stateとExecution Errorを表示し、Business Result / Observationと区別

Gate C acquisition runnerは、これらの状態をHTML artifactとしても保存します。

```text
custom-submit-success.html
custom-submit-authorization-denied.html
custom-submit-validation-not-satisfied.html
custom-submit-execution-error.html
```

これはFunctional Evidenceの再現性を高めるためのartifactであり、Screenshot / Visual Fidelity Evidenceそのものではありません。Visual capture recipeの正本は `plan/gate/GATE_C_FIRST_WEB_TARGET_EVIDENCE_RUNBOOK.md` です。

## Evidence高さ

sourceとtestがRepositoryに存在するだけならSource Evidenceです。

actual `go test` / server execution、Functional replay、Screenshot等を取得していない段階では、Gate C Product Evidenceとは扱いません。

特に、

```text
HTTP response exists
  != Functional Evidence complete

HTML looks plausible
  != Visual Fidelity Evidence complete

Projection source exists
  != Gate C Ready
```

を維持します。


## Gate C Evidence acquisition

actual Target runからSemantic / Functional raw Evidenceを取得する入口は次です。

```bash
TEI_GATE_C_ARTIFACT_DIR=/tmp/tei-gate-c-first-web-T \
bash tools/run-first-web-target-gate-c-evidence.sh
```

runnerはclean Target revision `T`からserverを起動し、read / successful Command / Authentication denied / Authorization denied / Validation not-satisfied / Command Execution Error / Custom UIをsame-run artifactとして保存します。

その後 `tools/reference-first-web-target-evidence-audit` がraw artifactを再読し、`B / R / T`、Runtime Binding、Validation not-satisfied、Command Execution Error、Result / Observation境界、credential非保持を確認します。

Visualは `tools/reference-first-web-target-visual-evidence-audit`、architecture negative casesは `tools/reference-first-web-target-architecture-evidence` で別Evidenceとして扱います。Visual audit toolには`-emit-manifest-scaffold`も用意し、Semantic / Functional summaryから同じ`B / R / T`とrequired capture / criterionを持つ未評価manifestを生成できます。生成時のcriteriaはすべて`unresolved`で、scaffoldだけではVisual passになりません。

最終判定は `tools/reference-first-web-target-gate-c-readiness-audit` に三Evidenceとarchitecture conformanceを渡して行います。

Semantic / Functional runner単独ではVisual Fidelity Evidenceを取得しません。Semantic / Functionalが成功してもsummaryは `visualEvidence.status = pending`、`gateCReady = false` のままです。Visual audit単独もGate C Readyを宣言しません。

手順の正本は `plan/gate/GATE_C_FIRST_WEB_TARGET_EVIDENCE_RUNBOOK.md` です。

## E1へ向けたApplication別のHTTP構成境界（実装準備段階）

[#1167](https://github.com/hat47x/tei-platform/issues/1167)の実装準備として、`read_scenario.go`に同居していたOracle/PostgreSQLの共有Contract Query Fixtureを`reference_contract_query_fixture.go`へ切り出しました。これは`order_entry`と`repair_intake`が利用する同一実装であり、業務意味や契約を複製しません。

さらに、受注用のHTTP read/commandレスポンス型・ハンドラーと`/custom-submit`のルート登録を`order_scenario_http.go`にまとめ、repair側の`/scenario/customer-lookup`・`/customer-lookup`のルート登録とHTTPハンドラーは`repair_scenario_http.go`へ配置しました。業務RunnerはHTTP依存を持たない`customer_lookup_scenario.go`に残しています。共通`server.go`の`Handler()`は二つの登録関数を呼び出します。

共有行Projectionの型・変換は`read_scenario.go`から、独立Goパッケージ[`sharedprojection`](sharedprojection/README.md)へ移しました。`shared_semantic_projection.go`は従来の名前と関数署名を保つための型エイリアス・薄いラッパーだけを残し、受注Runnerと修理受付Runnerが型や変換処理を複製せず利用できるようにしました。新しいパッケージはWorkspace LoaderやLegacy認証・認可を直接参照せず、Goの依存閉包についても専用テストで負例を固定します。さらに、`repair_intake`のExecutor Registryは顧客参照用Oracleだけを登録する構成へ縮小しました。`order_entry`ではOracle顧客参照とPostgreSQL明細参照の両方を引き続き登録します。`runner_transport_boundary_test.go`で業務RunnerソースへのHTTP/JSON Transport import混入を拒否し、`reference_contract_query_fixture_test.go`で二Applicationの登録範囲を検査します。**これらのテストは最新PR HEADでは未実行です。**

**現行の第一Web Targetは、従来どおり両Applicationのルートを登録する一つのGo `package main`です。** 未設定RunnerへのHTTP 503、非対応methodへの405、存在しないパスへの404を維持するための回帰テストを追加しました。この整理のみで不要なGo実装がコンパイル・リンクから除外されたとは言えません。

さらに、`webTargetServer.ScopedHandler()`を**オプトインの参照構成**として追加しました。ProjectionのApplication IDが`order_entry`なら受注用、`repair_intake`なら修理受付用のルートだけを登録し、他方のHTTPパスは404になります。不明なApplication IDや、別ApplicationのRunnerが混入した構成はHandlerを返さず失敗します。一方、従来の`Handler()`はGate C用の複数Application診断ルートを変更せず維持します。`scoped_routes_test.go`ではルート非公開・Runner混入拒否を、`scoped_parity_test.go`では同じ実Workspace fixtureを使ったread/Command/認証・認可拒否/Execution Error/customer lookupのHTTPレスポンスと想定ステータスの同等性を回帰条件にしています。**これらの追加テストは現HEADでのPASS未取得**であり、Goソースの物理的な分離を証明するものではありません。

現行Go CLIでも、診断時に`-scoped-routes`を指定すると選択Applicationのルートだけを公開できます。省略時は従来の複数Application診断ルートを保ちます。

```sh
go run ./tools/reference-first-web-target \
  -workspace reference/workspace \
  -application order_entry \
  -baseline-id B \
  -baseline-revision "$ACCEPTED_BASELINE_R" \
  -target-revision "$(git rev-parse HEAD)" \
  -scoped-routes \
  -listen 127.0.0.1:8080
```

これは**HTTPルートの公開面積を狭めるだけ**です。同じ実行ファイル内の未選択Application実装のGo依存・権限・Secretが消えたわけではないため、E1の物理除外や本番のAuthorization境界として受け入れないでください。

E1で異なるApplication向けバイナリを成立させるには、共通Transportの契約とApplication固有Route/Runnerの依存を**別Goパッケージとcompile-time entry**へ分離し、その上で既存Gate CのBusiness Result・Execution Error・Observation・Authorizationについて差分回帰を行う必要があります。物理除外は`go list`だけでなく実`go build`・`go tool nm`・成果物digestで確認します。実配備機構や第二のProvider Resolverをここで増設しません。

## Application別コンパイル時Go入口（E1実装・要実行検証）

従来のタグなし`package main`はGate C用の複合Reference Targetとして残しています。
試験用の`tei_order_only` / `tei_repair_only`で、それぞれのApplication固有Runner・HTTPルート・画面Template・単独`main`をコンパイル時に選択します。

```sh
# 通常の複合Target: 従来のGate C互換を維持
go test -count=1 ./tools/reference-first-web-target

# 専用Target: Applicationを別の起動引数へ変更することはできない
go test -count=1 -tags=tei_order_only ./tools/reference-first-web-target
go test -count=1 -tags=tei_repair_only ./tools/reference-first-web-target
go build -trimpath -ldflags=-buildid= -tags=tei_order_only \
  -o /tmp/tei-order-entry ./tools/reference-first-web-target
go build -trimpath -ldflags=-buildid= -tags=tei_repair_only \
  -o /tmp/tei-repair-intake ./tools/reference-first-web-target

# 同じclean HEAD / Goプロファイルでsource closure・バイナリ・SHA・nmを一括観測
bash tools/reference-first-web-target/measure_tagged_targets.sh \
  /tmp/tei-first-web-e1-evidence-NEW
```

出力先は未作成の絶対パス、リポジトリ外にしてください。計測スクリプトは前後のcheckout clean、HEAD不変、実`go list`によるGoFile選択、3種類の`go build`、`go tool nm`、byte数、SHA-256、およびE0比較JSONを記録します。失敗時は結果を正規Evidenceとみなしません。Goコードによる`tagged_source_selection_test.go`でも、3種類のGoFile集合と相手Applicationの実装除外を検証します。

`repair_intake`専用バイナリについては、同一Goパッケージの受注専用ソース除外に加え、E0の実import閉包に`tei/internal/security/legacyauth`と`tei/internal/security/legacyauthorization`が**存在しない**ことを検査します。複合版・受注専用版には両方が存在することも確認し、検査の空振りを防ぎます。さらに実バイナリの`go tool nm`で修理受付専用版への両パッケージのシンボル混入を拒否します。これはSource / Linkの限定的な負例であり、認可の正しさ、本番Secretや権限の総合監査、同じB/R/Tの業務同等性を証明するものではありません。

ビルド時に選択するApplicationごとに、トップ画面の案内リンクも切り替えます。共通`server.go`はリンク先を決めず、タグ別の`referenceIndexFooterHTML()`がHTML断片を提供します。従来の複合Targetのfooterは変更せず、`order_entry`専用ビルドではread/submit/custom-submit、`repair_intake`専用ビルドではcustomer-lookupのみを案内します。別Applicationのルートが404でも画面上の誘導として残らないよう、タグ別のHTMLテストと実バイナリのオプトインテストを追加しました。これはUI案内上の整合性であり、認可を代替しません。

`repair_intake`では顧客参照用Oracle実装のみをリンク対象にするため、PostgreSQL明細Queryの実装は別ソース`reference_order_contract_query_fixture.go`へ移しました。両Applicationで共用するOracle実装を複製せず、DriverのBinding identityも変えていません。

**検証状態と限界**：2026-10-12の既存E1変更ではGitHub Actionsでタグ別実ビルド・合成Fixture HTTP同等性・Repository HealthのPASSを取得し、mainへ統合しました（[#1302](https://github.com/hat47x/tei-platform/pull/1302)、[#1340](https://github.com/hat47x/tei-platform/pull/1340)）。ただし、今回の認証・認可パッケージ閉包チェックを加えた新しい候補HEADについては、CIの再実行結果により別途判断します。原Goソースの区別だけでlink後の完全なSecret/Authority除外は示せません。Workspace Loader/Driverを使う合成Referenceであり、Build Artifact Lockを承認する権限、Production認証認可、Browser/API二単位配備、同じ受理済みHandover B/R/Tでの実Business Result/Execution Error/Observationの完全同等性も未実証です。これらのE1受入条件は[#1167](https://github.com/hat47x/tei-platform/issues/1167)に残します。

### 実バイナリのHTTP結果同等性（明示実行する統合テスト）

`tagged_binary_parity_integration_test.go`では、従来の複合Targetとorder/repair専用Goバイナリを**実際にビルドして起動**し、同じFixture B/R/TでHTTP結果を比較します。正常read、注文送信、認証拒否、認可拒否、Execution Error、入力不正、顧客参照、未公開Route 404を対象にします。成功・拒否のStage、Observationの境界、認証情報の非漏洩も検査します。

通常の`go test`では実行しません。信頼できる完全なclean checkoutで次を実行します。

```sh
TEI_E1_BINARY_PARITY=1 go test -count=1 \
  -run '^TestTaggedBinariesPreserveFirstWebBusinessHTTPParity$' \
  ./tools/reference-first-web-target
```

3バイナリの依存閉包・ファイル・SHA-256・シンボル・サイズ計測にも同じHTTP parityを追加し、実行ログを外部Evidenceフォルダへ残す場合：

```sh
TEI_E1_RUN_HTTP_PARITY=1 \
  bash tools/reference-first-web-target/measure_tagged_targets.sh \
  /tmp/tei-first-web-e1-fixture-evidence-NEW
```

`measurement.json`は、実行を省いた場合`syntheticFixtureHttpParityVerified: false`、成功した場合のみ`true`とし、`tagged-http-parity.test.txt`を保持します。合成Fixtureの一致は実DB接続・本番Authorization・Build Artifact Lockの承認を意味しません。`sameHandoverBusinessParityVerified`・`productionAuthorizationVerified`・`artifactAuthority`などの上位条件は自動的にtrueになりません。

**留意**：GitHubにテストと計測手順をコミットしただけでは、Go build・Go test・Repository HealthのPASS資格は得られません。必ず実行したcheckoutのHEAD/clean前後と証跡を保存してください。

## 保護された受注操作とプラグイン合成の接続（参照実装）

[Issue #1145](https://github.com/hat47x/tei-platform/issues/1145)の次段階として、`session_command_route.go`の**保護済み業務操作の内側**に、合成基盤が選択した実装への接続を追加しました。従来の受注操作は変更せず、案件側が明示的に`SelectedAction`を与えた場合に限って使います。

- Web入口では、本人確認、要求元保護、主体の対応付け、既存の`security.authorize`による操作認可を従来どおり先に行います。
- 認可後、合成基盤の`Coordinator.Acquire`で現在の提供者選択とホストの権限を確認し、呼出し中は選択した世代を保持します。
- 提供者識別子、機能契約の識別子・版、成果物の指紋がホスト側の登録情報と一致した場合だけ、既存の`RunVerifiedSessionCommand`へ進みます。提供者が消えたり実行権限が失効したりした場合は、業務操作に進まず503として監査します。
- 登録した提供者と指紋は構成時に固定し、HTTP要求に含まれる任意の利用者ID、提供者ID、ヘッダーから選択を変更しません。業務操作内のValidation、認可の再確認、結果・Observationの扱いは従来どおりです。

`session_composition_test.go`は実Workspace、既存Driver、既存の業務認可規則と受注操作を使用し、正常系、閲覧者の業務認可拒否、未認証、ホスト権限の失効、提供者撤去、設定不足を検証します。

```sh
go test -count=1 -run '^TestSelected(CompositionRunsCanonicalProtectedOrderAction|OrderActionRejectsIncompleteHostConfiguration)$' ./tools/reference-first-web-target
go test -count=1 ./reference/web-composition/go-host
```

**実証範囲の限界**：本人確認と要求元検査は合成Fixtureです。提供者選択に使用する指紋もテスト用の宣言であり、成果物の実バイト列や署名を検査したものではありません。また、この第一段階では複数の論理的提供者を**同じ既存Action Runner**へ接続するだけで、異なる物理実装への差し替えや実プロセスの無停止更新を証明しません。合成選択の成功だけで実行権限・永続的な副作用・本番利用の安全性が成立するわけではありません。

### 選択済み業務操作の保護経路を固定する

合成基盤で選択した業務操作の呼出し口は、提供者を選択できるだけでは安全になりません。Web Hostの保護経路を経由せず、呼出し口をHTTP経路へ直接登録すると、業務認可を経ない呼出しにつながるおそれがあります。

そのため、[選択済み操作の接続部](../../reference/web-composition/go-host/selected_action.go)は、**現在の要求について、Web Hostが検証済みの利用者と、その操作の認可完了を引き継いだ場合だけ**提供者を取得します。ホストは本人確認、要求元検査、業務認可のすべてに成功した後で、要求内だけで有効な印を付けます。別の業務操作に対する認可では通過できません。印は非公開のGoコンテキストキーで保持し、HTTPヘッダーや本文の値で代用できません。元の保護付き要求が終了すると印も失効し、以前の要求の実行文脈を保存して後から呼び直しても提供者を取得できません。

この印は実行権限そのものではありません。合成基盤の提供者選択、現在の権限確認、および既存の業務操作内部の認可再確認は引き続き必要です。試験では保護経路を経ない直接呼出し、別操作の認可の流用、認証失敗、要求元確認失敗、業務認可拒否、提供者撤去を区別し、下流を呼び出さないことを確認します。

```sh
go test -count=1 ./reference/web-composition/go-host
go test -count=1 ./tools/reference-first-web-target
```

合成された認証、要求元確認、業務Fixtureによる検証であり、実際の認証事業者や本番の権限ストアによる保証を示すものではありません。また、実装を別プロセスへ移すときはGoコンテキストの印をそのまま送信せず、ホストが所有する委譲契約を別途設計する必要があります。

## 複数の保存先から標準更新の対象を固定する（#9413・#9414）

同じDataの書込経路が複数あると、標準操作の導出は曖昧として止まる。Goの生成で一つの標準更新を明示する場合は、既存の `-reader` と `-operation` に `-writer <環境>/<Application内のAlias>/<Mapping ID>` を併記する。例は版付きの明細更新を宣言したWorkspaceでの引数。

```text
-reader sales_core/sales_core.order_line/find_by_order/sql/postgres
-operation order_entry.update.sales.order_line
-writer development/sales/sales_core.order_line
```

Hostの既存の `-declared-update-config` に次の3項目を一緒に指定する。数値は合成例。実際には配備時に承認したPostgreSQLのクラスタ識別子とDB名を記録する。起動時のDSNから期待値を作ると取り違えを検出できない。

```json
{
  "writer": "development/sales/sales_core.order_line",
  "writerDatabase": "orders_east",
  "writerSystemId": "7331234567890123456"
}
```

- 書込可能なAlias、Environmentのbind、Instanceの定義とProvider、Mappingが示すDataを照合する。キー・版・変更列・親の条件・CommandとStoreには選んだ経路を渡す。生成時のWorkspace版は原本全体から作り、明示指定を生成入力の指紋に含める。
- 生成物は受信した `X-Tei-Writer` を取り除き、自身の固定値だけをHostへ渡す。Hostは認証・認可を行い、設定との不一致や重複を409 `WRITER_MISMATCH` で拒否する。この照合値は権限を与えない。中継とHostの通信は信頼できる経路に限定し、通常の認証・CSRF・対象認可を維持する。
- 接続はHostの `TEI_WEB_READ_PG_DSN` を使用する。明示した更新用のプールで、物理接続の新設時と再貸出時にDB名、`pg_catalog.pg_control_system()` の識別子、リカバリ中でないこと、書込可否を確認する。照合権限がなければ拒否する。スーパーユーザー権限は要求しない。起動時に確認できなければ `WRITER_TARGET_MISMATCH` で停止する。
- この実装範囲は同じDB定義のReaderと一つの標準update、直接接続したPostgreSQL。明細の注文範囲はスキーマ修飾した表、業務キー、親を表すRelation Storageが必要。生成Readerの実接続、Tenant分離、複製元と同じ識別子を持つ物理コピー、接続の途中で宛先を変えるプロキシは別の照合を要する。結果不明時は再送せず、元の対象での照会に進む（#9415）。

### 保存応答を受け取れなかったとき（#9415）

明示したWriterの生成画面は送信前に128ビットの試行IDを作る。応答喪失後も保存を自動再送しない。現在値が入力と同じでも、保存が確定した証拠にはしない。

- 元のタブでは sessionStorage に試行ID、元の入力、期待値、版、経路、WriterとWorkspace版の照合値を保持し、元の本文で照会できる。
- 同じブラウザプロファイル・同一オリジンの localStorage には試行IDと、操作・Writer・Workspace版および選択キーの照合用ハッシュだけを残す。資格情報や原入力をここには書かない。ハッシュは秘密情報の保護や認可には使えない。信頼できる同一オリジンで運用し、1つのブラウザプロファイルを1人で使う構成に限る。共用端末と、同じプロファイルでの利用者の交代には対応しない。
- タブを閉じた後や対象行が検索結果にない場合は、同じ生成画面の「保存結果を照会」から試行ごとに照会する。元の行や版を現在の検索結果から組み立て直さない。確定したらその試行の識別情報を削除する。別のWriterやWorkspace版では表示せず、元の版と経路に戻して確認する。保存前にブラウザに記録できなければ送信しない。ブラウザの記録を消した場合や別端末からも、同じ本人で再ログインして「未確認の保存を探す」を選ぶ。試行IDを覚えておく必要はない。

#### 本人の未確認一覧

「未確認」は、保存の取引が確定し、画面からの確認通知がまだ記録されていない状態を指す。応答が届かなかったことをサーバーだけで判別することはできない。端末に届いた後に確認通知だけが失われた場合も一覧に残り得る。未確定の取引、実行前の拒否、ロールバック、一覧対応前の保存は含まれない。空の一覧から未実施と推定しない。

- 同一の生成画面で POST <操作経路>/result に X-Tei-Lookup を 1 として付け、試行IDなしで `{"pending":true}` を送る。本人や対象の指定は受け付けない。Hostが現在の認証主体、業務主体、操作、注文範囲、Workspace版、Writer、クラスタ識別子とDB名から候補を絞り、各候補を通常の照会と同じ権限、記録のキーと要約値、確定記録で検査する。結果は新しい順に最大100件の試行IDだけ。確認後に再検索できる。
- 一覧取得だけでは確認扱いにしない。試行を選ぶと現在の権限を改めて確認する。画面は保存または照会で成功を受け取った後に、同じ試行IDと `{"acknowledge":true}` を送る。Hostは主体・対象・権限を再照合し、該当行の pending_owner だけをNULLにする。確認通知を再度受け取っても確定記録と業務行を変更しない。
- 別アカウントには同じ編集権限があっても試行IDを返さない。既知の試行IDも照会権限を与えない。別の配備先やWorkspace版を横断して探す処理は行わない。

#### 配備

配備時は対象DBそれぞれに saveunit.ReceiptTableDDL("public.tei_update_receipts") の表を用意し、次のSQLを実行する。Hostは表や列を自動作成しない。

~~~sql
ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS resume_request bytea;
ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS pending_owner text;
CREATE INDEX IF NOT EXISTS tei_update_receipts_pending_idx
  ON public.tei_update_receipts (pending_owner, recorded_at DESC, operation_id DESC)
  WHERE pending_owner IS NOT NULL;
~~~

Hostはこの表に対するINSERTとSELECTに加えて pending_owner 列へのUPDATE権限を必要とする。新しい生成画面では X-Tei-Resume-Required を 2 として付け、同じ取引で一覧用の識別情報も記録する。`pending_owner` 列のUPDATE権限がないと、確認の通知だけが503になり、記録は変わらず一覧に残る。旧画面の 1 は、一覧に載せずに再開だけを有効にする。再開対応のHostで列がなければ、更新前に503 `RECEIPT_UNAVAILABLE` で拒否する。従来のヘッダなしの要求は原入力を記録しない。新しい画面を配備する前にDBとHostを更新し、中継でヘッダを保持すること。

resume_request 列には、対象行のキーと、検査済みの要求全体の要約値（SHA-256）だけが入る。書き込んだ値、変更前の値、版、資格情報、HTTPヘッダは入らない。照会時の権限と範囲の確認はキーと操作だけを読むので、値を残す必要がない。キーは、同じ記録の `applied` にも元から入っている。要約値は平文ではないが、取り得る値が少ない入力は総当たりで推測できる。pending_owner 列には、主体・操作・保存先から作った要約値だけが入る。匿名化や暗号化としては扱わず、DBとバックアップへのアクセスは業務データとして管理する。

タブを閉じた後の照会が不要になった記録は、この2つの列だけを空にできる。同じ行は一覧にも出せなくなるので、pending_owner も一緒に空にする。記録の行は消さない。日数は配備ごとに決める。

~~~sql
UPDATE public.tei_update_receipts SET resume_request = NULL, pending_owner = NULL
WHERE (resume_request IS NOT NULL OR pending_owner IS NOT NULL)
  AND recorded_at < now() - interval '30 days';
~~~

定義を変えて画面を作り直すと、前の版の保存は照会できなくなる。新しい保存の受付を止めてから、確認の済んでいない記録を数える（手順は[設計](../../plan/design/COMMAND_BOUNDARY_SAFETY_2026-11.md#業務定義を変えて画面を作り直すとき)）。前の切替えで残した記録も数に入るので、`recorded_at` を前の切替え以降に限る。`X-Tei-Resume-Required` が 2 でない保存は、一覧用の列を持たないので数に出ない。

~~~sql
SELECT count(*) FROM public.tei_update_receipts
WHERE pending_owner IS NOT NULL AND recorded_at >= TIMESTAMPTZ '2026-12-01 00:00:00+09';
~~~

空にした後は、「未確認の保存を探す」に出ず、別のタブからの照会は `LOOKUP_NOT_RECORDED` になり、画面は結果不明のままにする。未実施とは答えない。元のタブからの照会は元の本文を送るので、記録の行が残っていれば確定を確かめられる。結果不明のまま元のタブを閉じた保存は、その後にこの列を空にすると、確定していた場合でも、同じブラウザではその行を保存できなくなる。ブラウザの目印を消すか、画面を生成し直すまで続く。日数は、結果不明の保存を確かめ終えるのに十分な長さにする。行ごと消すと、どちらの照会でも確定できず、元のタブでも試行を閉じられない。

**記録の行は、遅れて届いた同じ保存を断る役目も持つ。** 送信の途中に残った写しが後から届いても、試行IDの記録があれば書き込まない。行を消すと、この守りがなくなる。

| 記録の行 | 版を持つ保存 | 版を持たない保存 |
| --- | --- | --- |
| 残っている | 断る | 断る |
| 消した | 版が進んでいるので断る | 行の値が保存前と同じ値に戻っていると、**もう一度書き込む** |

写しがいつまで届き得るかは、この実装では決められない。行を消す運用が要るなら、対象の保存に版を宣言してからにする。

列だけを空にする上の操作は、バックアップと、保管したWALの中の値を消さない。

`resume_request` に元の本文を残していた開発中の版で書いた記録は、試行の持ち主の計算が違うため、この版では元のタブからも別のタブからも照会できず、結果不明のまま残る。記録には値の平文も残る。その版を使ったDBでは、切り替える前に、結果不明の保存を元の版で確かめ、日数を待たずに2つの列を空にする。

この版で書いた記録の状態は、この2つの列だけで決まる。画面に出る状態は、後の表に分けて示す。

~~~mermaid
stateDiagram-v2
  state "記録なし" as none
  state "未確認（両方あり）" as open
  state "確認済み（resume_request だけ）" as closed
  state "消去済み（両方なし）" as cleared
  [*] --> none
  none --> open: 保存の取引が確定（ヘッダ 2）
  none --> closed: 保存の取引が確定（ヘッダ 1）
  none --> cleared: 保存の取引が確定（ヘッダなし）
  open --> closed: 確認の通知
  open --> cleared: 期限後の消去
  closed --> cleared: 期限後の消去
~~~

本人に今の権限があり、画面、Host、記録のWorkspace版が同じときの答えは次のとおり。409は `LOOKUP_NOT_RECORDED` で、未実施という意味ではない。版が違うと、行の状態によらず確定を返さない。前の版の画面からは、一覧・別のタブからの照会・通知が400 `INVALID_ATTEMPT`、元の本文での照会が409 `STALE_WORKSPACE_REVISION` になる。

| 行の状態 | 一覧 | 別のタブからの照会 | 元の本文での照会 | 確認の通知 |
| --- | --- | --- | --- | --- |
| 記録なし | 出ない | 409 | 409 | 409 |
| 未確認 | 出る | 200 | 200 | 200（確認済みになる） |
| 確認済み | 出ない | 200 | 200 | 200（変わらない） |
| 消去済み | 出ない | 409 | 200 | 409 |
| `pending_owner` だけが残った行 | 出ない | 409 | 200 | 409 |
| 元の本文を残していた開発中の版の行 | 出ない | 409 | 409 | 409 |

- 保存は POST <操作経路> に X-Tei-Attempt（小文字16進32桁）を指定する。照会は POST <操作経路>/result に同じIDと元の本文を渡し、X-Tei-Lookup を 1 にする。再開時は本文の代わりに `{"resume":true}` だけを送り、Hostが当該DBの記録からキーと要約値を読み、試行の持ち主と照合する。経路とヘッダを両方検査し、照会では更新を実行しない。
- Hostはその時点のセッション、CSRF、操作権限、業務対象の範囲を確認する。試行ID、認証主体、業務主体、操作、入力と事前条件（明細を照合する操作では、読んだ明細の `detail_digest` も含む）、Workspace版、Writer、クラスタ識別子とDB名を既存の記録のownerに結び付け、記録の更新対象も照合する。試行IDだけでは開示しない。
- 照会の認可は、結果を返す前に、保存とは別に判定する。元の本文での照会は、記録を読む前に判定する。`{"resume":true}` の照会は、行を知るために先に記録のキーを読み、持ち主が一致した場合だけ同じ判定へ進む。一致しなければ、行も権限も調べずに記録なしと答える。使うのは操作権限、業務範囲、`hostEffect`、対象認可で、**保存の取引の中で行う権限確認は照会では呼ばない**。取引の中だけで確かめている権限があるHostは、同じ権限を `hostEffect` でも確かめる。そうしないと、取消しの後も本人の照会に確定を返す。判定は照会の開始時の1回で、直後に取り消された場合は、その1回だけ確定を返すことがある。返すのは本人の試行が確定した事実だけで、行の今の値は表さず、更新も行わない。注文明細は行から業務範囲を判定するので、行が削除された後の照会は403 `TARGET_OUT_OF_SCOPE` になる。権限を確かめられないときは、保存と同じ503 `TARGET_PERMISSION_UNAVAILABLE` を返す。
- 取引の中の権限確認は、選んだWriterの接続で動く。権限の表は、更新する表と同じDBに置く。
- 明細を照合する操作（`detailGuard digest`）の生成フォームは試行IDを送らないので、画面からの照会の対象外。
- 元の取引の記録が一致した場合だけ200 LOOKUP_CONFIRMEDを返す。誤配線、権限失効、記録欠落などでは生成画面は結果不明を保つ。照会できないことから未実施と推定しない。照会成功後に現在行を再読する。自動再送は行わない。
- 競合や拒否の答えを受け取っても、通信の再送で先に届いた同じ保存が確定していることがある。画面は、確定か未実施が確かになるまで試行を残す。試行を閉じられるのは、(1) 保存に競合・拒否・失敗の答えがあり、(2) その後の照会にHostが `LOOKUP_NOT_RECORDED`（記録なし）と答え、(3) 要求が版を持つ、の3つがそろったときだけ。閉じる操作は保存を送らず、このブラウザの目印も消して、画面を読み直す。閉じられるのは元のタブだけで、確定しなかった保存のタブを先に閉じると、目印を消すまで同じ行の保存は止まる。競合や拒否の答えを受け取った保存は、元のタブには残るが、目印は消えるので、別のタブを止めない。画面を生成し直した後の新しいタブは、前の世代の試行を表示せず、止めもしない。版を宣言していないデータでは、確定が不明なまま保存し直せる。同じ保存が二重に届き、1件目が確定して2件目が競合と答えた場合も、版がないデータでは、タブを閉じると未確認の手がかりが残らない。前の保存が遅れて届いても、同じ版を前提にした2つの保存のうち確定するのは多くて1つ。元の値だけでは足りない（値を変えない保存は、どちらも確定する）。版を宣言していないデータでは閉じられない。答えを受け取っていない保存（結果不明）では閉じられない。記録なしは未実施の証明ではない。
  画面に出る状態と、そこからできることは次のとおり。どの状態でも、画面は保存を自動で送り直さない。

  | 起きたこと | 画面の表示 | 元のタブでできること | 別のタブでの「未確認の保存を探す」 |
  | --- | --- | --- | --- |
  | 保存の答えが届かない、または確定したか不明という答え | 結果不明 | 照会だけ。閉じられない | 確定していれば出る |
  | 競合・拒否・失敗の答え | その答えと、照会の案内 | 照会 | 先に届いた同じ保存が確定していれば出る |
  | 上の答えの後の照会が「記録なし」 | 記録はまだないこと、後で反映され得ること | 再照会。版があれば閉じる | まだ出ない |
  | 閉じた後に、先に送った保存が遅れて確定 | 閉じた画面には何も出ない | 「未確認の保存を探す」 | 出る。照会で確定し、確認通知が届くと消える |
  | 照会で確定 | 保存が確定したこと | 次の操作 | 確認通知が届くと消える |
  | 定義を変えて画面を生成し直した（Workspace版が変わった） | 作り直したので照会できないこと。読み直す前の画面では、照会しても「記録なし」 | 照会も閉じることもできない | 新しい画面には、確定していても出ない |
  | 期限で2つの列を空にした | 結果不明のまま | 元の本文での照会 | 出ない。目印からの照会は「記録なし」 |
  | ログインの入口が401で拒否（セッション切れ、IdPでのログアウト・無効化） | 拒否。この応答では書き込んでいないが、先に届いた同じ保存が書き込んだ可能性があること | 再ログインして照会。「記録なし」なら、版があれば閉じる | 先に届いた同じ保存が確定していれば出る |
  | ログインの入口がIdPに確認できず503で拒否 | 401の拒否と同じ | IdPの復旧後に照会。その間は照会も503で、閉じられない。セッションが有効なら再ログインは要らない | 復旧後、先に届いた同じ保存が確定していれば出る |

- **同じブラウザで利用者を替える使い方には対応しない。** 画面は利用者を区別する値を持たない。利用者が替わると、前の利用者の試行と入力が同じタブに、試行の目印が同じブラウザの全タブに残り、同じ行の操作は止まる。Hostは別の利用者の照会に確定を返さないが、答えは記録なしと同じなので、画面は区別できない。画面を生成し直すと、前の画面の試行は照会も手放しもできない（受領記録が生成元の版に結び付くため、確定した保存でも「記録なし」になる）。画面は理由を示し、保存先が同じで版を持つ保存に限り、新しいタブでのやり直しを案内する。生成画面はサインアウトの入口を持たない。利用者が替わり得る配備では、利用者を替える入口（サインアウトと、別の利用者のサインイン）が、生成画面と同じオリジンの応答に標準の `Clear-Site-Data: "storage"` を付け、前の利用者の記録を消す。HTTPSが要る。同じオリジンの全タブの保存領域が消えるので、結果不明の試行も照会できなくなる。同じ利用者の再サインインでは付けない。この入口がない配備は、1つのブラウザプロファイルを1人で使う範囲に限る。

#### 実ブラウザと二つのDBによる回帰試験

LinuxでGo、Docker、OpenSSL、Node.jsを用意し、TEI_PLAYWRIGHT_ROOT を node_modules/playwright-core があるディレクトリ、TEI_BROWSER_BINARY をChrome系実行ファイルの絶対パスに設定する。リポジトリ直下で次を実行する。

~~~bash
bash tools/reference-first-web-target/run-writer-pair.sh
~~~

使い捨てのPostgreSQLで、A選択、B選択、異名表・異名キー列のB選択ごとに別の2DBを作る。単価0・版1から選択先だけ25・版2、35・版3と進み、後者の応答を中継で切る。独立接続で両DBの明細・親の対象列と記録を照合し、最後にpsqlで更新履歴を比較する。記録のコピーと退避は試験だけの負例。別DBへの同一Writer再配備は同一スキーマの正逆2ケースで確認する。

元タブでの再読込み後にタブを閉じ、新タブで別の注文を検索し、元の明細も操作フォームもない状態で再開する。別DBへの誤照会、記録の複製・退避・キーや要約値の改変、セッション失効、権限や注文範囲の変更で確定できず、元の保存先と適切な権限でだけ確定することを検査する。

端末変更の対照では元の保存情報とCookieを削除してChromiumを終了する。その後に新しい署名セッションを発行し、別のChromiumプロセスの空のプロファイルから生成画面を開く。同じ行の編集権限を持つ別利用者による一覧・既知ID照会・確認通知を拒否し、本人でも一覧表示後の権限失効で照会できないことを検査する。本人が確認した後は、元の確定記録を残して一覧だけが空になる。試験用の署名セッションを使い、外部の認証画面の操作は行わない。

#### 外部IdPで再ログインする経路

生成アプリの手前に、Keycloakの公開クライアント用の参照入口を置く。生成アプリとHostは非公開にし、ブラウザには入口だけを公開する。例では3プロセスを同一ホストに置き、入口の前でTLSを終端し、元のHostとOriginを保持する。

```sh
go run ./tools/reference-first-web-target oidc-browser \
  -listen 127.0.0.1:8081 -origin https://orders.example.invalid \
  -app http://127.0.0.1:8082 -declared-update-config "$CONFIG"
```

- Keycloakに `https://orders.example.invalid/callback` を完全一致で登録し、認可コードとPKCE S256を有効にする。入口とHostで同じ設定を使う。session.issuer はrealm URL、clientId は公開クライアント、algorithm は RS256、keyId は固定した署名鍵のkid、publicKey はRSA公開鍵（2048ビット以上）のPKIX DERをパディングなしのbase64urlで表したもの。links は検証したsubと既存の業務主体との対応。利用者名をキーにしない。署名鍵の切替は両側で設定を更新する。
- 未認証の画面要求からIdPへ遷移する。stateとブラウザCookieを一度だけ照合し、コード交換後に署名、発行者、宛先、有効期限、nonce、azpを検査する。ブラウザにはランダムなHttpOnlyセッションCookieを返す。IDトークンを入口のメモリに保持し、期限を延長しない。POSTは同一OriginのJSONだけを受け付け、入口でHost用のCSRF証明を発行する。Hostは要求ごとに署名、主体対応、権限を検査する。確認通知は照会成功後の画面から自動送信する。
- ログイン取引は5分、取引とセッションは各4096件までの単一プロセス用。再起動や期限切れ後は再ログインが必要。期限が切れた後の保存と照会は、生成アプリへ送らずに401の拒否を返す。画面は拒否と表示し、再ログイン後に別のタブで同じ行を保存できる。生成アプリへ送った後に応答を失った場合は502を返し、結果不明のまま残す。複数のタブで同時にログインを始めると401になることがあり、その場合は開き直す。ログインを始める要求は認証前に受けるため、公開する場合は手前で回数を制限する。未確認の記録は元のDBに残る。鍵の自動更新、多重化は対象外。ログにCookie、認証ヘッダ、callbackのクエリを残さない。

```sh
# 上記と同じPlaywrightとChromiumの環境変数を設定する。
bash tools/reference-first-web-target/run-oidc-writer.sh
```

Linux x86-64、ローカルDocker（isolated bridge対応）、Python 3、OpenSSLを使用。使い捨てKeycloakと合成アカウント、PostgreSQLのDB対を起動する。HTTPはテスト用ループバックに限定する。保存したChromiumを終了し、別のネットワーク・PID名前空間と一時プロファイルを持つコンテナで再ログインする。Linuxカーネルを共有し、UnixソケットでアプリとIdPの2ポートを中継する。接続元IPの認証は検査しない。空の端末での一覧要求には試行IDを渡さず、別利用者・別DB・権限失効の拒否試験では既知IDも与える。業務権限の失効は同一の認証設定で許可を外したHostへ切り替えて再現する。

#### ログイン後の失効を検査する（#9415）

入口は認可コード交換で同時に得たアクセストークンもサーバー側だけに保持する。画面取得と各POSTの転送前に、設定したKeycloakの `/protocol/openid-connect/userinfo` に問い合わせ、返ったsubが検証済みIDトークンのsubと一致することを確認する。成功をキャッシュしない。直前の一覧や照会で許可されても、確認通知には別の判定が必要になる。入口を経由しない内部通信を公開しないこと。

- IdPが401・403を返すか、本人が一致しなければそのセッションを破棄する。POSTは401、次の画面取得はログインへ進む。破棄したセッションは再有効化だけでは復活しない。
- 通信障害、5秒のタイムアウト、予期しない応答、不正なJSONでは503で転送を止める。既存の確定記録は操作しない。IdP復旧後の要求で再判定する。
- 転送前にはIdPが変更を反映した後の最初の要求から失効を検知する。POSTの転送後にも応答の開示前に再照合する。すでに転送した処理の取消し、表示済みの内容の遠隔消去、ブラウザへの通知は行わない。

#### 無効化中に通信しなかった端末（#9415）

Keycloakでアカウントを無効化した時点で、本人のオンラインセッションを終了する。再有効化は新しいログインを許可する。以前のセッションを復活させない。入口は従来どおり要求ごとにUserInfoを検査し、失効したセッションでのPOSTは401で拒否する。ブラウザの時刻、Cookieの削除、無効化中のポーリングには依存しない。

1. `docker build -t tei-keycloak ./tools/reference-first-web-target/keycloak` で参照イメージを作る。Keycloak 26.2.5のSPIに合わせてビルドする。実行イメージにコンパイラや試験用の利用者は含めない。
2. 対象realmのイベントリスナーに `tei-end-disabled-sessions` を追加し、既存のリスナーも残す。管理イベントの本文保存は不要。すべてのKeycloakノードに同じプロバイダを配置する。無効化はKeycloak管理画面または管理APIの利用者更新（`PUT users/{id}`）を経由する。
3. 利用者更新の管理イベントで、更新後の本人が無効なら同じrealm内の本人のオンラインセッションを終了する。**同じrealmの他クライアントにも影響する。** 共有realmではこの失効範囲を確認してから有効にする。再有効化する前に管理APIで本人のセッションが0件であることを確認する。

この経路はリスナーの配備とrealmへの登録が前提。未登録のrealm、更新イベントを経由しない外部ディレクトリ側だけの状態変更、オフラインセッション、複数ノード間での同時更新は実証範囲外。Keycloakのバージョン変更時にはSPI互換性と実際の失効動作を再検証する。

`run-oidc-writer.sh` は参照イメージと合成realmを使う。仮想端末で別々にログインした6セッションから、無効化前に本人の同じ未確認IDを取得する。無効化後に3セッションは一覧・照会・確認通知を一つずつ送る。残る3セッションでは再有効化まで通信が0件であることを確認する。再有効化後、無効化前と同じCookieを付けた最初の要求で各操作が拒否されること、両DBが変化しないことを検査する。その後に再認証した本人だけが元の保存先で結果を確定する。

#### ログインと管理操作を別のKeycloakノードで処理する（#9415）

```sh
bash tools/reference-first-web-target/run-oidc-writer.sh --two-nodes
```

通常の実ブラウザ試験の前提に加えてcurlが必要。Docker上にKeycloakを2台、認証専用のPostgreSQLを1台用意する。業務用のDB対と認証用DBは別に作成する。合成realmはノードAだけに取り込み、JDBC_PINGで両ノードが同じクラスタに参加したことを各ノードのログで検査する。入口と管理用の接続はループバック限定で、この構成は隔離試験用。

- ノードAでブラウザのログイン、UserInfo、管理用トークンの発行、利用者状態とセッション数の観測を行う。
- 強制ログアウト・無効化・再有効化の管理要求だけをノードBに送る。HTTPのHostは維持し、発行者は変えない。管理応答の直後にAで状態を検査する。状態を合わせるための待機や再試行は行わない。
- 休眠端末が元のCookieで行う最初の一覧・照会・確認通知を拒否し、再認証後も元の保存先と本人の照合が必要であることを同じ生成画面と独立DB観測で検査する。終了時にも両ノードの最新のクラスタ構成を確認する。

`--two-nodes` で検査する順序は、管理操作の完了後に別ノードで判定する場合に限る。変更と同時進行中の要求、通信分断、ノード障害、オフラインセッションは対象外。

#### POSTの転送中に失効した場合（#9415）

入口はPOSTを転送する前と、生成アプリの応答を読み終えてブラウザに返す直前にUserInfoを照合する。成功は共有しない。2回目の照合が終わるまで、元の応答ヘッダと本文をブラウザに送らない。POSTあたりの追加コストはIdPへの問い合わせ1回と最大1 MiBの応答保持。画面のGETは転送前の照合のみ。

| 判定時点 | ブラウザへの応答 | 業務上の扱い |
| --- | --- | --- |
| 転送前の失効またはIdP障害 | 401または503、HOST_REFUSED | この要求は実行していない |
| 保存の転送後に失効・再確認不能 | 502、HOST_OUTCOME_UNKNOWN | 保存を再送せず、再認証後に元DBの記録を照会する |
| 結果照会の転送後に失効・再確認不能 | 502、LOOKUP_UNAVAILABLE | 確定結果を表示せず、確認通知を送らない |
| 確認通知の転送後に失効・再確認不能 | 502、LOOKUP_UNAVAILABLE | 受領済みの保存結果は確定のまま。通知の到達だけが不明。既に通知が反映された記録は一覧に出ない |

応答の読み取り失敗と上限超過も、元の応答を開示せず同じ扱いにする。IdPの変更と業務DBの取引は別々に確定する。転送後の失効で更新を取り消すことや、最後の照合後に送信を始めた内容の回収はできない。

```sh
bash tools/reference-first-web-target/run-oidc-writer.sh --in-flight
```

2台構成の試験で、Hostが保存・照会・確認通知を処理した時点で中継が各応答を保留し、ノードBで本人を強制ログアウトしてから応答を解放する。別途、この試験で起動したノードAだけをDockerで一時停止し、既存セッションの一覧・照会・確認が転送されず、再開後に同じセッションで一覧を取得できることを確認する。ノード間のネットワーク分断や自動フェイルオーバーは対象外。

#### 2台のうち一方だけが失効を知っている場合（#9415）

参照用の `oidc-browser` で、設定済みの発行者をノードAのループバックHTTPに固定し、同じrealmのノードBの公開ポートを `--userinfo-peer-port` で指定する。両方とも同じホスト上の信頼する専用経路とし、各ポートが別々のノードに直結することを配備側で確認する。ブラウザに接続先を指定させない。省略時は従来の単一経路。

失効を受け付けるのはこの2台だけとする。要求ごとに両方のUserInfoが同じ本人を確認した場合だけ転送する。POSTの応答も両方で再確認する。先に問い合わせたノードが応答できず他方が応答した場合、次回は応答した側を先に使う。片方の成功で処理を続行すると、もう一方が受け付けた失効を見落とすため、照合先の切替後も両方の回答を必須とする。

| 転送前の観測 | HTTP | 入口のセッション |
| --- | --- | --- |
| 両者で本人を確認 | 通常の権限・保存先検査へ | 継続 |
| どちらかが失効または別人と判定 | 401 | 破棄 |
| 失効の判定はなく、片方以上が照合不能 | 503 | 破棄 |

破棄したセッションは通信復旧だけでは使えない。再認証しても元の本人・保存先と現時点の権限で再判定する。転送後の失敗は前節の結果不明として扱う。既に成立した更新を取り消さない。

Linux上でDocker、iproute2のtc、カーネルのprio・netem・u32を用意する。テスト用イメージはローカルで作成し、外部に配布しない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --partition
```

この試験は一時的な補助コンテナにだけNET_ADMINを付与する。合成環境のKeycloakのネットワーク名前空間でノードAのHTTP応答の喪失と、A・B間の双方向の通信喪失を別々に発生させる。通信復旧後は古い情報を持つ可能性があるAだけを同じポートで再起動し、Bへの再参加とHTTPの復旧を確認してからアカウントを再有効化する。再起動なしの自動再結合は前提にしない。各ノードのクラスタ構成、破棄パケット数、Hostへの転送、両DBの記録を照合する。

この構成で優先するのは失効済みの操作の拒否。片系だけでの継続運用、認可コード交換先の切替、3台以上の構成、両方が同時に古い情報しか持たない外部ディレクトリの場合は対象外。

#### 再起動を伴わない再結合（#9415）

同じ2台が再結合すると、分断前と同じ本人に両方のUserInfoが成功を返す可能性がある。参照用の2台構成で世代の継続も検査するには次を同時に設定する。

1. 同梱のKeycloakイメージをビルドし、対象のOIDCクライアントに `tei-writer-cluster-view` マッパーを登録する。`id.token.claim` と `userinfo.token.claim` をともに `true` とする。無効化時のセッション終了リスナーも引き続き使う。
2. 入口の `--userinfo-peer-port` と `--require-cluster-view` を併用する。後者は単一経路では起動を拒否する。既存環境への追加は両ノードとクライアントを先に更新する。
3. ログイン時に署名を検証済みのIDトークンから `tei_writer_view` を取得する。マッパーはKeycloakの組込みキャッシュのJGroupsビューから世代番号と両メンバーのUUIDを一緒に読み、2台の時だけそのハッシュを返す。IPや表示名には依存しない。UserInfoではその都度現在のビューを読み直す。
4. 現在の両者の応答がログイン時の世代・本人と一致する場合だけ既存の権限・保存先検査へ進む。世代の欠落・不一致は旧セッションを破棄する。別の世代への自動更新は行わない。業務上の本人・未確認操作・書込先の識別には世代を含めない。

構成変更は無効化されていない利用者にも再認証を要求する。分断検知の前や、構成変更を伴わず両ノードが同じ古い情報を返す場合まで即時に検出する保証はない。対象は同梱版の組込みキャッシュを使う2台で、リモートキャッシュや他のIdPでは未検証。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --live-merge
```

この回帰試験では隔離Dockerネットワーク内の共通DNS名を使って2台を再発見する。各ノードが単独になってから管理側で無効化し、双方向のパケット喪失を解除する。再起動、キャッシュ消去、強制参加は行わない。両ノードが同一のマージ後のビューを報告し、起動時刻と再起動回数が維持されたことを検査する。無効化中に無通信の端末も元のCookieによる初回の一覧・照会・確認を拒否し、再認証後の本人だけが元の保存先で確認できることを両DBから観測する。

#### 世代が変わる前の失効と両ノードの古いキャッシュ（#9415）

`--require-cluster-view` を使う参照構成では、UserInfoの生成時に同梱のマッパーが `UserSessionPersisterProvider.loadUserSession(realm, id, false)` を呼び、Keycloakの永続化済みオンラインセッションを照合する。ログイン時の世代と本人が一致しても、この照合は毎回必要である。認証DBにはコミット済みの失効が直ちに読める書込先を使う。Keycloak 26.2.5のローカル利用者、JPAの永続セッションと既存の無効化リスナーを前提とする。別の失効台帳やアプリケーション側の認証DB接続は追加しない。

- 同一realm・同一セッション・同一利用者の記録があり、利用者のローカル保存情報が有効の場合だけマッパーは `tei_writer_online` に真を返す。IDトークン発行時の値を使い回さない。
- 入口は2台の値を転送前とPOST応答前に検査する。転送前は偽を401、欠落・型不正・照合不能を503とし、どちらでも当該セッションを破棄する。転送後は従来の結果不明の扱いを維持する。両ノードのマッパーを先に更新してから入口を更新する。
- 認証DBへの読取りが増える。失効のコミット前、遅延した認証DBレプリカ、外部ディレクトリだけの変更、永続化されないセッションは保証対象外。失効と業務DBの更新を単一の取引にはしない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --persistent
```

試験では同じ認証DBを使う管理専用のKeycloakを別に起動する。管理用プロセスは2台のクラスタには参加せず、ブラウザからのUserInfoの照合先にも含めない。キャッシュの無効化が双方に伝わらない状態を作るため、2台のオンラインセッションとクライアントセッションのキャッシュだけを各ノード内に置く。これは障害を再現するための試験構成である。

通信が正常な時の強制ログアウト、2台間の通信遮断直後の無効化を分けて検査する。後者は単独構成への移行を待たない。両ノードの生のUserInfoがHTTP 200で元の本人・世代を返し、永続情報の判定が偽になることを各操作で検査する。入口が返す401、Hostへの転送件数、管理操作前後の認証DBの有効状態・オンライン件数、業務DB両方の行・監査・確定記録を照合する。世代が途中で変わった場合は不合格とする。

### 認証DBのレプリケーション遅延と外部ディレクトリの失効（#9415）

2台のKeycloakと同じ世代の確認に加え、参照入口の `oidc-browser` に
`--require-cluster-view --userinfo-peer-port <port> --require-writer-authority`
を指定する。追加フラグを省く従来構成では、以下の外部失効は検査しない。

- 入口のみに認証DBの `TEI_WRITER_IDENTITY_DSN` と `TEI_WRITER_PEER_DSN`、
  アカウント台帳の `TEI_WRITER_DIRECTORY_DSN`、独立した変更記録の `TEI_WRITER_WITNESS_DSN` を設定する。
  各DSNは単一の固定接続先とし、切替用の共通アドレスを使わない。
  信頼済みの接続候補を明示し、各DBの参照用オブジェクトだけを読める専用ロールを用いる。
  試験用の平文接続は隔離したループバック専用。接続経路と証明書の検証、旧primaryの隔離は配備側が担う。
- 認証DBの `public.writer_online` は有効な利用者のオンラインセッションを返す。
  設定したissuerの末尾のrealm名、検証済みIDトークンの `sub` と `sid` がすべて一致する行を必須とする。
  Keycloak 26.2.5用のビュー定義は [試験用DDL](testdata/writer-authority.sh) を参照。
- 外部台帳は `issuer` と `sub` で本人を特定する。ログイン開始前に
  `directory_clock` の発行者ごとの世代を読み、入口のメモリに保持する。
  `directory_account` の追加・変更は同一トランザクションで時計を進め、変更した行にその世代を記録する。
  本人の行が有効で、変更世代がログイン開始時以下の場合だけ許可する。
  他人の変更で本人を失効させず、本人の再有効化で旧セッションを復活させない。
  無効化を台帳外で完結させる構成や、世代を巻き戻す運用には適用できない。
- 生成アプリへの転送前とPOST応答を公開する前に再検査する。失効時のPOSTは401、
  復旧中のDBや接続障害による判定不能は503で拒否し、入口のセッションを破棄する。
  転送後の判定失敗は502で結果を伏せる。既に行われた更新は取り消せない。
  複数DBの検査と更新は分散トランザクションではない。検査後に確定した失効には次の検査から対応する。
  昇格済みの古いprimary、複数の書込可能ノード、論理レプリカは復旧モードの判定だけでは識別できない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --authority
```

試験では認証DBの物理スタンバイでWAL再生を止め、強制ログアウト後にも残る行を観測する。
再生再開後は追随を待ち、残件ゼロを確認する。次にKeycloakを有効なまま外部台帳だけで無効化し、
その間に操作した端末と再有効化後まで通信しなかった端末の一覧・照会・確認を検査する。
台帳は独立したPostgreSQLサービスを用いる。LDAPや個別製品の同期動作は対象外。

### 失効前の物理スタンバイが自動昇格したとき（#9415）

`--require-writer-authority` では、書込可能な認証DBの識別子と復旧承認世代も必須とする。
以前の台帳には列の追加と初期承認が必要で、欠落時には照会を許可しない。

1. 認証DBの各ノードに、再利用しない固有の `cluster_name` を設定する。
   参照構成は乱数32桁の16進文字列を使用する。物理コピーで設定を複製しない。
   オンラインセッションを読むSQLで同じ接続からノード名と現行WALファイル名の先頭8桁（timeline）を取得する。
2. 独立した台帳の `directory_clock.identity_origin` に、承認したノード名とtimelineを
   `:` で連結して保存する。照合時に相違すれば拒否する。昇格だけで承認を更新してはならない。
3. 復旧担当が旧primaryを隔離し、アカウント・認証情報・権限の正しさを独立に確認した上で、
   旧識別子と世代を条件に、識別子の変更、世代の加算、新世代の `admitted_at` への記録を
   1回のUPDATEで行う。更新件数は1件を要求する。承認前に開始したログインは使用できない。
   入口は台帳を読む権限しか持たない。旧ノードの識別子を再利用しない。
4. 入口は毎回、ログイン開始時の世代が承認世代以上、かつ現在の台帳世代以下であることも確認する。
   昇格を観測せずに休眠した端末でも、承認後に元のセッションを使い続けることはできない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --promotion
```

この試験は既存表を持つBを選択するlegacy構成を単独で使う。通常のレプリカ遅延・追随を検査後、
WAL受信を切断し、管理用Keycloakで強制ログアウトする。隔離用監視プロセスは旧primaryの正常終了を
検知して `pg_promote` を呼ぶ。Keycloakは複数ホスト接続を使い、入口は両接続先を個別に検査する。
失効が届かなかった行を残し、承認前と承認後に別々の旧セッションで拒否を確認する。
試験内の承認は合成データに対する復旧担当の操作を模擬する。実運用のHA製品の選挙や
認証情報の復旧そのものは扱わない。保存結果の確定には、承認後の本人の再認証、現行権限、
元のWriterと保存記録の一致が引き続き必要である。

### 台帳の巻き戻りと認証DBの二重稼働（#9415）

`--require-writer-authority` の参照構成は固定の認証DB 2台と独立した変更記録を必要とする。
旧構成のままでは開始できない。接続先の追加、台帳の移行、初期記録の照合後に有効化する。

- 認証DBは2台を別々に照会する。両方がprimaryなら、承認済みのノードが本人の
  セッションを返しても拒否する。片方が不通でも他方だけでは許可しない。
  例外は、復旧担当が失われた側を隔離した上で、残すノードと新しい承認世代を指定し、
  同時に `retired=true` として単独運転を承認した場合に限る。再参加時は再び世代を進め、
  `retired=false` に戻す。単独運転中も2台がprimaryと分かれば拒否する。
- [試験用DDL](testdata/writer-authority.sh) は `directory_clock` の変更ごとに新しい
  改訂IDを採番し、PostgreSQLの `postgres_fdw` を通じて別のDBへ発行者・世代・改訂IDだけを
  追記する。アカウントや操作結果を複製しない。台帳側は追記専用、入口は参照専用。
  同じ発行者の世代を再使用できない。通常のアカウント変更は既存のトリガーを通す。
- 入口はログイン開始時、転送前、POST応答の公開前に、台帳の世代・改訂IDを独立DBの
  最新記録と照合する。不一致・欠落・読取不能では許可しない。台帳の古いバックアップを
  戻しても、独立DBの最新記録は進んだまま残る。外部への追記とローカルの確定は
  分散原子更新ではない。追記だけが残った場合も停止し、復旧担当が正しい台帳を復元して
  最新記録との一致を確認する。古い状態に合わせて変更記録を消してはならない。
- 変更記録は独立して保護し、管理対象の全変更が世代更新を通るようにする。
  未登録の第3ノードは対象外。2台への読取と業務更新は同時刻のスナップショットではない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --rollback
```

既存表を持つBを選ぶ。最初に外部台帳の無効化を確定してから `pg_dump` の旧版を
`pg_restore` で戻す。次に旧primaryを稼働させたまま実スタンバイを昇格させ、新primaryの
認証DBだけでアカウントを無効化する。二重稼働だけの場合と台帳の巻き戻しを重ねた場合を
別の端末群で試す。最後に最新台帳を復元し、本人の再有効化と分岐側の停止、残すノードの
再承認を行う。復旧まで要求ゼロの端末と新規ログインした端末を区別して照合する。

### 台帳と変更記録の同時巻き戻し、利用者表の部分復元（#9415）

台帳と独立変更記録がそろって古くなると、両者の世代と改訂IDは再び一致する。
また、利用者表だけが戻ると、両者が最新でも無効化前の有効な行が現れる。
このため `--require-writer-authority` では既存の認証DBにも照合値を残す。
接続先は同じ4つ。台帳側は認証DBへの追記専用接続を追加する。

- [参照DDL](testdata/writer-authority.sh) の `writer_seal` は発行者・対象・世代と
  PostgreSQLのJSONB表現から求めたSHA-256を保持する。空の対象は台帳の世代・改訂ID・
  承認情報を含む行全体、その他は当該利用者の有効状態と変更世代を含む行全体に対応する。
  世代行の更新と利用者の追加・変更・削除をトリガーで記録し、削除には専用の値を記録する。
  通常の書込担当に直接の削除・上書き権限は与えない。この値から認可を付与したり、
  業務データや保存結果を復元したりしない。
- ログイン開始前は発行者の行を検査する。本人確定後は、オンラインセッションを調べる
  同じSQLで認証DBから双方の最新照合値を読み、台帳で再計算した値との一致を要求する。
  本人の行が古い場合はその本人の要求を拒否し、発行者の行が古い場合は当該発行者の
  新規ログインも停止する。検査は転送前とPOST応答の公開前に行う。
- 既存環境への導入時は書込を止め、信頼できる最新状態を確認して全行の初期照合値を用意する。
  旧ログインを失効させた上で運用を再開する。照合値が欠落したときに読取経路で補完しない。
  テーブル定義・JSONBの表現形式の変更時にも両側の一致を確認する。
- 認証DBの照合値を台帳・変更記録と同じ復元単位に含めない。全記録が同時に過去の同じ状態に
  戻れば、観測できる情報だけで失効を判別できない。復旧担当は変更を止め、失効済みの最新状態を
  復元・照合してから正規の再有効化を行う。外部追記後の部分失敗やレプリカ昇格で記録が欠けたときも
  同じ確認が必要。改訂履歴の保管期限と容量設計は配備側で定める。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --restore
```

実験では、旧版の `directory_account` だけを復元した後、別の端末群を使って台帳と変更記録の
双方を旧版に復元する。各段階でKeycloakと入口の判定、Host転送、両業務DBを照合する。
最新の無効状態を復元して再有効化後、復旧中に通信しなかった端末の最初の操作と
本人の新規ログインによる確認を区別する。

### 全ての失効記録が同じ過去に戻った場合（#9415）

台帳・独立変更記録・認証DBの照合値が全て同じ旧版なら、復元後の行だけでは変更が
なかった場合と区別できない。参照入口はログインの有効期間を、復元されないプロセスの
メモリと、認証DBへの連続した通知接続の範囲内に限定する。永続台帳は増やさない。

- `--require-writer-authority` では認証DBに[通知トリガー](testdata/writer-authority.sh)
  を設置する。発行者ごとに専用の認証DBを使い、入口は承認済みprimaryへ
  PostgreSQLのセッションを1本維持する。トランザクション単位で接続を切り替えるプールは使わない。
- ログイン開始前に `LISTEN` を確立し、入口内の通番を認可コード交換とブラウザセッションに結び付ける。
  認証DBへの世代照合値の追記は、同じトランザクションで世代とその照合値を通知する。
  オンライン行の削除と利用者の無効化は、それぞれセッションと本人の識別子のハッシュを通知する。
  通知によって権限を付与することはない。識別子のハッシュを扱うためDBの接続権限を限定する。
- 入口はログイン開始、生成アプリへの転送、POST応答の公開に先立ち、通常の条件に加え、
  同じ接続から送った同期通知が自分に届くまで先行通知を処理する。受信した最大世代より
  古い状態、同世代で異なる照合値、ログイン開始後に該当する失効通知がある場合は拒否する。
  未処理通知を読むためのブラウザの定期通信は不要。
- 通知の確認不能、接続断、primary変更では、その接続の通番を失効させる。
  接続の再確立は対話ログイン開始時だけ行う。対象別の失効記録が上限に達した場合も、
  既存ログインを一括で失効させてから領域を再利用する。入口を再起動すると既存のCookieに
  対応するサーバー側セッションも失われる。
- 適用条件は、全ての失効が通知経路を通ること、稼働中のプロセスや接続を過去のスナップショットに
  戻さないこと。入口のメモリを含む同時巻き戻しや、起動前に失われた履歴は検出できない。
  新しい入口の起動時や物理復旧時は、復旧担当が失効状態を独立に確認してから認証を再開する。
  通知の検査と業務更新をまたぐ分散原子性は提供しない。

```sh
export TEI_TC_IMAGE=$(bash tools/reference-first-web-target/testdata/build-writer-tc.sh)
bash tools/reference-first-web-target/run-oidc-writer.sh --epoch
```

試験では外部無効化の前後で台帳・独立変更記録・認証DBの `writer_seal` をそれぞれ
`pg_dump` する。端末の要求がない間に全てを無効化前へ `pg_restore` し、3つの記録と
本人の有効状態が整合していても旧ログインを拒否することを検査する。さらに入口の通知接続を
明示的に閉じ、別の休眠端末で検査する。最新の無効状態の復元、再有効化、本人再認証の後で
元のWriterだけが結果を確認できることを、両業務DBの独立観測と突き合わせる。

#### 認証入口の仮想マシンを丸ごと復元する場合（#9415）

通知接続まで復元すると、入口内に残った記録だけでは失効前と区別できない。
参照パッケージ `vmfence.Gate` を復元対象外のホストに置き、そのホストだけを
公開する。ゲストのHTTP入口、制御面、生成アプリへの直接経路を公開しない。
公開Cookieはゲストのログイン処理またはセッションを指す期限付きの乱数で、
本人や保存先を決める情報は持たない。ゲスト側の認証・認可とWriter照合は毎回必要。

1. ゲートの初期状態は閉鎖。復旧管理側が安全を確認した後だけ、公開Hostを維持する
   専用転送先を `Admit` に渡す。認証入口1個につきゲートは1個。転送先を固定し、
   変更要求の再送を禁止する。参照実装の対応数は最大8192件で、上限時は発行を拒否する。
2. 自動復旧を含め、復元する前に管理側で `Fence` を呼び、終了を待つ。
   処理中の通信を排出し、ログイン途中の対応も全て破棄する。排出が完了しない場合は
   隔離を維持する。閉鎖中は503。DBやゲストだけが復元されても自動で再開しない。
3. 最新の失効記録を独立に確認し、過去の通知接続を破棄してから再開する。
   旧CookieのPOSTや旧認証コールバックは401。画面からログインをやり直す。
   再開前のログインは、失効の有無によらず全て無効になる。

この手順を経由しない復元や、ゲート自身も同時に巻き戻す運用は対象外。
復旧管理の組込みは配備側の責務で、通常のoidc-browser単体では有効にならない。

Linuxの隔離環境で `--epoch` と同じ準備に加え、QEMU x86_64、qemu-img、
cpio、zstdをPATHに置く。VM_KERNELはLinuxカーネル、VM_E1000は同版のe1000.ko.zst、
VM_BUSYBOXは静的BusyBox、VM_FIRMWAREはQEMUデータディレクトリ、VM_BIOSは
SeaBIOSのbios-256k.binを絶対パスでexportする。試験中は一時ディレクトリに
合成環境専用の接続情報とVMイメージが存在するため、共有・保存しない。

```sh
go test -race ./tools/reference-first-web-target/vmfence
bash tools/reference-first-web-target/run-oidc-writer.sh --vm
```

ゲストには実際の認証入口と通知接続のクライアント側を配置する。Keycloak、
PostgreSQL、生成アプリ、ブラウザはゲスト外で動く。QMPでVMを保存し、
外部無効化後に台帳・独立記録・照合値を戻す。ゲスト内の通知接続を一度閉じ、
VM復元後に起動ID、接続が記憶するバックエンドPID、世代、チケットと処理回数が
保存時に戻ったことを検査する。外部PostgreSQLのTCP相手側の復元は前提にしない。
再開時はゲスト内の古いアイドル通信を閉じ、隔離した制御経路でゲストの壁時計を
ホストに合わせる。JWTの時刻判定は緩めない。時刻の一致は失効判定には使わない。

#### ゲートも通知なしで復元される場合（#9415）

`oidc-browser --require-vm-generation` は `--require-writer-authority` と
その前提を必要とする。ゲートも同じ復元範囲に入る場合に、復旧制御の呼出しを
待たず、ブラウザの要求を受けた時点で失効を確認する。ゲートは唯一の公開入口に
置き、生成アプリと内部の認証処理は直接公開しない。

- 参照DDLは `testdata/writer-incarnation.sql`。新規の隔離環境で最初の
  directory_clock登録前に適用する。発行者ごとに認証primaryで1行を保持する。
  外部台帳の世代通知に使うwriter_sealへの書込みと同じDBトランザクションで
  世代・照合値を記録し、識別子を更新する。オンラインセッション削除やローカル
  利用者の無効化でも識別子を更新する。世代の逆行と未承認の書込元変更は拒否。
  この識別子は許可を与えず、失効前のログインを拒否するためだけに使う。
- 入口はログイン途中とログイン済みの対応に識別子を結び付ける。毎回、
  転送前と応答公開前に固定の認証primaryに新規接続し、通知接続を再利用しない。
  行やトリガーの欠落、読取不能、照合表との不一致は503、過去の対応を使うPOSTや
  コールバックは401。転送後に不一致が生じた場合は502で結果を伏せ、再送しない。
  認証・認可・元のWriterと本人の検査は従来どおり必要。
- 1発行者専用の認証DBを前提に、他人の変更でも旧ログインを一括無効化する。
  読取回数と再ログインの負担を許容できる場合の選択肢。監視先を昇格先へ自動変更
  しない。既存環境の初期化・移行時は最新の失効状態の独立確認が必要。
- この1行とトリガー、primaryの同一性は復元範囲外で保護する。
  認証DBの丸ごとの物理巻き戻しまで含めて全観測点が一致すると、失効前と区別できない。
  失効が認証primaryに届く前の時間、発行済み応答、転送済み処理の取消しや
  業務DBとの分散原子性も保証しない。

```sh
# --vm と同じ準備で実行
bash tools/reference-first-web-target/run-oidc-writer.sh --silent-vm
```

この試験ではゲートと認証入口を同じQEMUゲストで動かし、ホストの中継には
セッション対応を持たせない。保存時・復元時にGateのFenceや再Admitは呼ばない。
同じスナップショットを、失効記録3点を論理復元した直後と最新状態の復旧・
再有効化後に読み込む。制御用の観測回数が巻き戻り、起動IDと通知接続の記憶が
戻ることを確認する。休眠端末を含む旧要求の拒否を測ってから、対話ログイン用に
古い通信を閉じて時刻を同期する。制御経路はこの試験にだけ存在する。

再有効化後の2回目の復元時は、ホスト側から同じ権限で世代が読めることを先に確認する。
続いてログイン情報を持たない別クライアントの公開GETで、ゲストから世代が読めるまでの
503を別集計する。未開始のコールバックが連続3回401になることを確認し、旧端末は
初回から401を要求する。旧端末のPOSTを再試行しない。

#### 認証入口・外部ゲートの独立復元と保持行の巻き戻し（#9415）

外部ゲートは専用の `vm-gate` で起動できる。発行者と固定primary・物理待機系・独立変更記録・復元範囲外の失効記録の読取設定を渡す。
公開URLのHostを維持し、認証入口にはゲート専用の認証済みトンネルで接続する。
トンネルのローカル側を例として127.0.0.1:18081に置いた場合の起動例を示す。
ゲートの前段でTLSを終端し、認証入口や生成アプリを直接公開しない。

```sh
# ゲート側。TEI_WRITER_IDENTITY_DSN、TEI_WRITER_PEER_DSN、TEI_WRITER_WITNESS_DSNとTEI_WRITER_PROOF_DSNを設定する。
go run ./tools/reference-first-web-target vm-gate --issuer "$ISSUER" \
  --listen 127.0.0.1:8082 --upstream http://127.0.0.1:18081
# 入口側は従来のoidc-browserに --require-writer-authority とその前提を設定する。
# 外部ゲートを使う場合、入口内での --require-vm-generation の重複指定は不要。
```

新しい参照DDLでは、発行者専用の認証primaryに `writer_cut_number` を置く。
テーブルに所有させず、循環させず、キャッシュ数を1にする。失効イベントの処理を直列化し、
採番した値を識別子とともに保持する。転送と応答公開の直前に同じ問い合わせで
保持行と現在の番号を読み、一致を要求する。不一致のまま次のイベントで保持行を
置換することも禁止する。この番号は拒否にのみ使い、許可や業務キーを表さない。

- 保持行と照合表の論理復元からシーケンスを除外する。読取ロールに採番・変更を
  許可しない。シーケンスのリセット、同時復元、物理クラスタ全体の巻き戻しや
  保護対象外の昇格先を信頼する運用には適用できない。
- 採番後の中断・障害で番号だけが進む場合にも新規認証と既存要求を拒否する。
  復旧は入口を隔離し、最新の失効状態と発行者を別途確認する。最新の整合する
  退避データがあれば復元する。欠番や旧DDLからの移行時は独立確認した最新状態に基づく
  新しい識別子の再発行が必要。古い番号へのリセットや無条件の番号合わせを行わない。
  自動再初期化は提供しない。

```sh
# --silent-vm と同じ準備。独立した2台のQEMUを同時に起動する。
bash tools/reference-first-web-target/run-oidc-writer.sh --dual-vm
```

ゲートと認証入口は別のカーネル、メモリ、仮想ディスク、QMPを持つ。
試験のVM間通信は隔離したループバック転送と試験ごとの専用ヘッダーを使う。
本番用トンネルの試験は含まない。台帳・独立記録・照合表と保持行を過去に戻し、
認証入口だけを復元した後、続いてゲートを復元した後に旧要求を確認する。
最新無効状態の復旧と再有効化後は逆順に戻す。各段階でゲートの受信数と
認証入口の受信数、Host到達、両業務DBを独立に観測する。時刻同期や古い通信の
破棄は旧端末の検査を終えてから行う。

#### 認証DB全体の物理復元（#9415）

認証primaryの保持行・シーケンス・照合表・オンラインセッションが古い時点で揃うと、
ローカル照合だけでは失効を判別できない。世代照合を有効にする全構成で、
独立変更記録用PostgreSQLに発行者ごとの最新識別子を1件だけ保持する。
従来の設定に加え、外部ゲートにも `TEI_WRITER_PEER_DSN` と `TEI_WRITER_WITNESS_DSN`、`TEI_WRITER_PROOF_DSN` が必要になる。
専用読取ロールで別接続から毎回確認し、読取不能や不一致では入口を開かない。
本人・権限・結果の保存先に関する判断には使わない。

- 新設時は最初の世代を発行する前に、変更記録側に
  `testdata/writer-checkpoint.sql`、認証側に `testdata/writer-incarnation.sql` と
  `testdata/writer-publish.sql` を適用する。専用の書込ロール、外部サーバー、
  ユーザーマッピングの設定例は `testdata/writer-authority.sh` にある。
  合成環境以外では改ざん防止と相手先検証のある接続を使う。
- 認証側の識別子が変わると、既存のpostgres_fdwを使って直前の識別子と新しい値を
  送る。外部側は発行者・書込元・直前の識別子・連番を検査し、過去の分岐からの
  上書きを拒む。認証側から外部表を直接UPDATE・DELETEする権限は付与しない。
  認証DBの復元時に外部の値を認証DBから再作成してはならない。
- 外部記録は台帳と変更履歴の復元対象から除外する。新規発行に失敗したときや
  片側だけ進んだときは不整合のまま拒否する。分散コミットは保証しない。
  既存環境の移行時や整合する退避がない場合は、隔離下で失効履歴を独立検証し、
  新しい世代で再開する。独立記録の物理復元時は次節の起動承認も必要。失効が正規の記録経路に
  届かない場合は保証外。可用性は独立変更記録側の稼働にも依存する。

```sh
# --dual-vm と同じ準備で専用の使い捨てコンテナのみを使用
bash tools/reference-first-web-target/run-oidc-writer.sh --physical-vm
```

正常停止した認証primaryのPGDATAを丸ごと退避する。外部無効化後は最新のPGDATAを
別名で温存し、失効前のコピーから同じシステム識別子で再起動する。台帳と変更履歴も
論理復元する。古いオンライン状態、保持行、シーケンスと照合値が一致し、
外部記録だけが進んでいることを確認する。待機系は古いWALを与えないよう復元中だけ
停止状態に保ち、最新のPGDATAを戻した後に再開して追随を検査する。
VMごとの復元順、拒否、再認証と両業務DBの観測は --dual-vm に従う。
認証primaryと待機系を含む全ノードの同時物理復元や災害復旧製品の受入は含まない。

ゲストの実行は既定でTCG。KVMが利用できる隔離Linuxホストでは
`TEI_VM_ACCEL=kvm` も選べる。いずれもQMPで保存・復元し、終了時は専用ソケットから
quitを送る。認証のタイムアウトや期待するHTTP状態は共通である。

#### 独立記録も物理復元する場合の起動承認

`--silent-vm` 以降のゲートは、失効記録DBの承認済み起動を毎回照合する。
専用のPostgreSQLを起動する管理側が、起動のたびに復元対象外で生成した
新しい乱数（16バイトの小文字hex）を `cluster_name` に与える。
設定や以前の起動引数から再利用しない。初期構築時だけ
`writer-checkpoint.sql` で起動識別子と `pg_postmaster_start_time()` を登録する。
既存構成の移行は隔離下で行い、起動承認が存在しない間は拒否する。
通常再起動・切替でも再承認が必要。承認前はログイン開始も含め503となる。
承認済みの起動識別子はゲートのログインとセッションの世代にも含む。

復旧時はトラフィックと書込を隔離し、復元対象外で保全した失効時の記録で
最新のカット番号・識別子・対象とアカウントの状態を照合する。
復元した2つのDBが一致しただけでは承認しない。照合できない場合は停止を保つ。
管理者が検証済みの起動だけを writer_boot に登録してから再認証を要求する。
起動時の自動承認やアプリの読取・追記ロールへの更新権限付与は禁止する。
合成試験ではテスト制御側が無効化時の値を保持してこの手順を代行する。

```sh
bash tools/reference-first-web-target/run-oidc-writer.sh --joint-vm
```

認証primaryの全PGDATAに加え、稼働中の独立記録DBを pg_basebackup で取得し
pg_verifybackup で検査する。両方を無効化前に戻し、起動承認行を含めて
古いデータが一致した状態で入口VMとゲートVMを順に復元する。一覧・照会・確認の
拒否を検査し、最新状態に戻しただけでは開かないことも確認する。
両DBの置換は隔離中に順次行い、同時に古い状態で検査する。
独立記録DBの稼働メモリまで復元する場合、同じ起動中の論理改変、
管理側まで巻き戻る場合、ゲートを経由しない経路は対象外。

#### 独立記録DBと復旧制御の稼働メモリを一緒に復元する場合（#9415）

起動識別子・起動時刻・承認行・承認処理そのものが以前の状態に戻ると、
復元した記録同士の照合は通る。そこで起動承認付きゲートでは既存の物理待機系を
復元範囲から外し、発行者ごとの失効識別子を毎回直接照合する。待機系は拒否の
判断にのみ使い、セッションの存在確認、保存先選択、認可、結果の照会先は変えない。
対象は vm-gate と同じガードを使用する構成。固定した別の接続先
TEI_WRITER_PEER_DSN を必須とし、読取不能、昇格済み、識別子不一致なら閉じる。

この保証には失効確定前にその待機系まで同期適用すること、巻き戻したprimaryから
待機系を再作成しないこと、復元中の更新を隔離することが必要。試験では複製元と
待機系を各1台に限定し、同期先を1台、synchronous_commit を remote_apply に設定。
復旧制御と独立記録DBを収容したVMを復元している間も、待機系はWALの受信を
止めて照合にだけ使用する。検証済みの最新primaryに戻してから複製を再開する。
同期先の選択・接続認証と同期設定の維持は運用条件。この試験は待機系の同時復元（次節）や、
適用前に失われた失効、同期解除、ゲートを迂回する経路は対象外。

```sh
# 既存のVM環境に加え、Linux x86_64、KVM、Docker、glibcのQEMU本体を使用。
# VM_QEMUはラッパーを経由しないローカルの実行ファイルを指す。
export VM_QEMU=/usr/bin/qemu-system-x86_64
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --memory-vm
```

入口・ゲートのほかに独立記録DB用のゲストを起動する。PGDATAを含むRAMと、
承認用の世代と識別子をローカル変数に保持する常駐PostgreSQLバックエンドを
一緒に保存・復元する。試験用の承認ビューはこのバックエンドの判断に従う。
本番の復旧制御製品を使用する試験ではない。試験制御側の期待値は観測の検算用で、
ゲートはその値を参照しない。起動時刻・PID・承認結果の復元、旧2系統だけの
照合成功、待機系の失効保持と転送前の拒否を確認する。復旧後は旧セッションを
拒否し、再認証した本人の元の対象での結果確認と、両DBの更新履歴を検査する。

#### 物理待機系も同じ時点に戻す場合（#9415）

失効識別子がすべて一致していても、復元後の待機系の起動は再承認が必要。
起動承認付きゲートは、独立記録DBの writer_boot.peer_boot と、待機系から
直接取得する起動識別子と開始時刻を比較する。識別子は専用待機系の
cluster_name に起動管理側が毎回渡す新しい16バイトの乱数（小文字hex）。
時刻だけには依存しない。待機系を通常再起動する場合にも新しい値を発行する。
設定ファイルや過去の起動引数を再利用しない。ゲートのログインとセッションの
世代にも承認済みの起動を含む。読取不能・承認なし・不一致の間は閉じる。

新規作成時に一度だけ、待機系がリカバリー中であることと配置を確認してから
起動識別子・コロン・開始時刻のepoch秒（小数6桁）を承認行へ登録する。
既存構成は隔離下で writer-checkpoint.sql と同じ列と制約を追加し、
検証済みの起動を承認してから公開する。古い構成やNULLは拒否される。
復旧時は外部の検証済み退避と照合し、最新の無効化済み状態が復元されていること、
対象の待機系と同期状態を確認する。復元されたDB同士の一致だけで自動承認しない。
隔離を維持して、管理権限で以前の起動と確認済みの失効識別子を条件に一度だけ
新しい起動を承認する。最新性を確認できないときは再開しない。

```sh
# --memory-vm と同じ準備。隔離したテスト用ボリュームでのみ実行。
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --total-vm
```

認証primaryを停止し、物理待機系の全プロセスを一時停止してPGDATA全体も
コピーする。巻き戻した待機系ではWAL受信を止め、照合前に再同期させない。
独立記録DBと模擬復旧制御は同一VMのRAMを復元し、入口とゲートも順に復元する。
全系統が同時に古い状態で、旧承認と現在の起動が不一致になることを検査する。
最新状態の復旧後も再承認まで閉じ、旧セッションは再承認後も拒否する。
同期設定と失効状態の検算には試験制御側で保持した無効化時の値を使う。

起動管理側の乱数源や待機系の実行メモリまで戻り、全観測が完全に同じ場合には
失効前と区別できない。外部で復元を検出して隔離するか、復元範囲外の信頼できる
証拠が得られるまで停止する必要がある。本試験は業務DBの復元や消失を扱わない。

#### 待機系と起動管理も稼働メモリから復元する場合（#9415）

起動承認付きゲートは、上記の全照合に加え、証拠DBの
`live_application_writer_cut` を毎回直接読む。専用の `TEI_WRITER_PROOF_DSN` が必要。
発行者ごとの最新失効識別子を比較し、取得不能・欠落・相違・待機系への誤接続は
転送前に拒否する。応答時も再照合する。進行中の業務コミットの取消は保証しない。
セッション・業務データ・保存結果は外部に持ち出さない。外部証拠が単独で
認可を与えることも、結果の保存先や照会先を決めることもない。

- 既存の writer_checkpoint と advance_checkpoint を別の障害・復元領域に配置し、
  発行者・起点・直前の識別子・次番号を条件に更新する。書込は専用の追記ロール、
  ゲートの読取は専用ビューだけに限定する。環境構築例は writer-authority.sh の
  proof 設定と writer-publish.sql を参照。認証側の同じ失効トリガーから発行する。
- 証拠の初期化は新規構築時に限る。既存環境は隔離して監査済みの最新状態から
  移行する。片側だけ更新された場合は閉じたまま独立に照合する。分散コミットの
  原子性や失効通知が発行される前の障害までの保護は保証しない。
- 証拠側の復元権限と認証系の復元権限を分離し、固定接続先のサーバ認証と
  失効記録の保持を運用で保証する。DSN文字列の相違だけでは独立性を証明できない。
  独立保持領域まで同じ退避に戻す構成では成立しない。復元データから証拠を再生成しない。

```sh
# --memory-vm と同じ依存物で、さらに物理待機系用KVMゲスト1台を使用
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --outside-vm
```

試験では使い捨ての別PostgreSQLを復元対象外に置く。待機系ゲストのPID 1が
起動識別子を発行し、適用済み世代の最大値をメモリに保持する。独立記録DBと
模擬復旧制御のVM、待機系と起動管理のVM、認証入口とゲートのVMをそれぞれ保存。
認証primaryの全PGDATAとディレクトリを含めて巻き戻し、復元後に新たに出力された
起動管理の観測値、同一のゲスト起動・postmaster・旧承認、復元範囲内だけなら
通る照合を確認する。最新の無効化状態に戻した後、外部証拠との一致を確認して
から再有効化する。業務DBは復元しない。隔離環境の平文接続と同一ホスト上の
試験であり、本番の管理分離、通信路保護や災害復旧製品の検証は含まない。

### 外部証拠DBも同時に物理復元する場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --anchor-vm
```

上の4台に加え、外部証拠DBも稼働中に物理バックアップを取得・検査し、
失効前の全PGDATAに戻す。業務DB、外部照合先、証拠DBのPGDATAから独立した
`/retention` はこの復元に含めない。旧世代の照合値が一致しても
次世代の記録が残る間は一覧・照会・確認を転送しない。最新の無効化状態に
復旧し、保持記録と再照合してから再有効化する。旧セッションは引き続き拒否し、
本人の再ログインと元の書込先での照会・確認を検査する。

* 証拠DB専用の `testdata/writer-retention.sql` は初期構築時に一度適用する。
  発行者のSHA-256と連続世代番号でファイルを識別し、発行者、起点、番号、
  直前と今回の識別子を含む行のSHA-256を保存する。前世代の照合、排他的な
  新規作成、ファイルとディレクトリの同期、再読取を行う。ゲートは読取専用の
  ビューを使い、旧スキーマや読取障害時に代替経路を使わない。
* 固定プログラムを呼ぶ COPY は隔離した証拠DBの管理者所有トリガーに限定する。
  アプリにプログラム実行権限やファイル権限を付与しない。途中失敗やDBの
  ロールバックで残った記録も上書き・削除しない。利用を停止したまま、
  管理者が独立に確認した最新の無効化状態と照合して復旧する。
* 次の番号の有無による検査には、欠番のない追記と最新状態の一貫した読取が必要。
  試験用Dockerボリュームは管理者による削除に耐えるWORM媒体ではない。
  実運用には復元・管理権限を分けた保持領域と実行ファイルの保護が必要。
  全証拠が同じ過去に戻り、その事実も観測できない場合は失効前と区別できない。

### 証拠DBと保持用ボリュームをともに復元する場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --fence-vm
```

この試験では、上記の全復元に加えて証拠DBを停止中に `/retention` の全ファイルを
失効前のコピーに差し替え、ディレクトリを比較してから再起動する。復元処理は順次実施し、
全対象が過去に戻った状態で検査する。業務DBと専用の外部PostgreSQLは復元に含めない。

外部照合先には `writer-checkpoint.sql`、`writer-retention.sql`、`writer-fence.sql` をこの順で初回のみ適用する。
既存の前世代・起点・連番検査を再利用し、発行者ごとの最新世代を保持する。
業務内容や未確認操作の保存先を複製しない。証拠DBでは `writer-retention.sql` の後、
最初の発行前に外部照合用の読取・追記接続を分けて `writer-verify.sql` を適用する。
設定例は `testdata/writer-authority.sh` を参照。既存環境での自動再初期化は禁止する。

* 発行時には証拠DBから postgres_fdw を介して外部照合先に同じ失効を伝える。
  古い前世代からの発行はファイル作成前に拒否する。分散更新が中断した場合、
  自動で巻き戻さず独立に照合する。
* ゲートは一覧・照会・確認の転送前と応答時に新しい接続で照合する。
  `retained_writer_cut` が1行を返しても、外部の発行者・起点・世代・直前と今回の
  識別子がすべて一致しなければ `protected_writer_cut` は許可を返さない。
  旧ビューへのフォールバックはない。読取不能時にも拒否する。
* 最新の無効化済みイメージに戻し外部照合が成立してから再有効化する。
  無効化中に通信しなかった旧セッションも拒否し、再認証した本人の元の書込先でのみ
  結果を確認する。確認のために保存処理を再送しない。

同一ホスト上の別クラスタによる隔離試験。信頼するのは復元範囲外で確定した最新記録、
その読取経路と検査コードである。本番では管理・バックアップの分離、接続先の認証、
最新性が保証された読取が必要。外部照合先自体の過去への復元、遅れたレプリカの昇格、
管理者による検査コードの変更、業務DBの復元はこの試験の対象外。

### 外部照合用PostgreSQLも同時に過去へ戻す場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --outboard-vm
```

この試験では、上記の復元に加えて外部照合用PostgreSQLも稼働中に
`pg_basebackup` で取得し、検査済みの全PGDATAへ差し戻す。各復元は順次行い、
すべてが失効前に戻った状態で検査する。業務DBと、次の独立した追記処理および
その保持領域は復元対象外に置く。

* 外部照合先でも既存の連続世代検査と照合値の記録を利用する。
  証拠DBの従来のボリュームとは別に、ネットワークを無効にした追記プロセスに
  専用領域を与える。外部照合先にはその領域を読取専用でマウントする。
  発行時は固定プログラムからUnixドメインソケット経由で発行者のハッシュ、
  世代番号、行の照合値だけを送り、排他作成と同期の成功を待って再読取する。
  既存ファイルの置換・削除を要求する操作は提供しない。
* 外部照合先は `protected_cut` で現世代の照合値と次世代の記録の有無を確認する。
  ゲートからは証拠DBの `live_application_writer_cut` のみを使う。旧スキーマへの接続、
  照合値の欠落や不一致、後続世代の存在、読取障害では許可を返さない。
  追記中断で記録だけが進んだ場合も管理者の独立照合まで利用を止める。
* 巻き戻し後の外部照合先の行が当時の照合値と一致しても、追記プロセス側から
  直接読み取った次世代の照合値が失効時の値と一致することを検査する。
  最新の無効化済み状態を復旧し、照合が成立した後に再有効化する。
  旧セッションでの拒否と再認証後の元の書込先での確認を別々に観測する。

この構成は既存の照合値の保持と書込み権限を復元対象から分離する。
試験は同一ホストのコンテナによるもので、管理者に対する削除防止や本番媒体の
耐障害性は検証していない。欠番のない追記、最新状態を観測できる読取経路、
信頼できる検査コードと保持領域を前提とする。最後の独立記録まで失われて
復元の事実も観測できない場合は、失効前と区別できない。

起動直後の検査では、両ノードのUserInfoが匿名要求に401を返すことも確認する。
VM試験端末Aの最初のログイン成功前だけ、認可コード交換後の初回画面GETが
302または503で拒否されたら、Cookieを破棄して待機し、ログイン画面から
最大3回やり直す。各拒否を記録する。業務操作の再送は行わない。

### 追記プロセスと保持領域も稼働中の状態ごと復元する場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --survivor-vm
```

認証系から独立した業務側のPostgreSQLクラスタに専用の制御DB `guard` を置く。
対象A・Bと同じクラスタだが別のデータベースである。認証系の復元には含めない。
業務操作の保存先選択、権限、結果照会、確認は引き続き元の書込先で判定する。
制御DBは発行者ごとに最新の失効世代を1件だけ保持し、操作IDや業務データを持たない。

* 初回構築では制御DBに `writer-checkpoint.sql`、`writer-retention.sql`、
  `writer-fence.sql`、`writer-guard.sql` の順で適用する。
  証拠DBでは `writer-verify.sql` 適用前に制御DBの追記・読取用接続を別ロールで
  用意する。設定例は `testdata/writer-authority.sh` にある。
  新しい判定を使う全構成でこの接続が必要。旧環境からの移行時に復元した状態を
  元に制御DBを初期化しない。監査済みの最新世代と隔離下で照合する。
* 発行時は既存の前世代・起点・連番検査を制御DBでも実施する。失効記録の
  更新に失敗したら運用を停止して照合する。分散コミットの原子性は保証しない。
  ゲートは転送前・応答時に必ず制御DBと照合する。旧判定が許可を返しても、
  発行者・起点・世代・直前と今回の識別子のいずれかが異なる場合は拒否する。
  制御DBに接続できない場合も旧判定に戻さない。
* 5台目のKVMゲストには専用PostgreSQL、追記プロセスと保持ファイルを収める。
  追記プロセスは起動時に元のディレクトリを作業ディレクトリとして保持する。
  その後に同じパスを読取り専用でバインドマウントし、DBを起動する。
  QMPで失効前と無効化後のRAMを保存し、復元後に新たに出力されたゲスト起動ID、
  追記PID、ファイル数、postmaster開始時刻、保持ファイルと旧・新ビューを照合する。
  認証primaryと証拠DBは全PGDATAを差し替える。各復元を順に実行し、すべてが
  過去に戻った時点で旧セッションの一覧・照会・確認を検査する。
* 無効化済み最新状態に戻して制御DBと一致したことを確認してから再有効化する。
  無効化中に通信しなかった旧セッションも拒否し、本人の再認証後に元の書込先で
  結果を確定する。業務DBの監査履歴で再保存がないことも確認する。

同一ホスト内の合成試験である。制御DBについては独立した復元権限、最新状態の
一貫した読取り、保護された接続先を前提とする。制御DBも同時に巻き戻す構成、
未反映の待機系への昇格、業務DBそのものの復元、管理者への耐性は検証対象外。

### 業務側の制御DBも同時に物理復元する場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --guard-vm
```

上記の5台に加えて、制御DBと業務DBのA・Bを収めたPostgreSQLクラスタも
全PGDATAを物理復元する。保存先Bでコミットした後、失効前に稼働中のクラスタを
`pg_basebackup` と `pg_verifybackup` で退避・検査する。各復元は順次実施し、
すべてが失効前に戻った状態で拒否を試験する。保存そのものが失われる時点への
復元や退避後の別の業務更新を取り戻す処理は検証対象外。

* 制御DBの発行時にも既存の世代別照合値の追記を適用する。制御DB用の追記先は
  上記5台と全PGDATAから独立し、ネットワークを無効にした別プロセスだけが
  書込可能な専用ボリュームである。DBには読取専用でマウントする。
  固定プログラムからUnixドメインソケット経由で追記し、同期完了を待つ。
  業務レコードや保存結果はこの領域に送らない。
* 制御DBのローカル判定 `application_cut` は管理者による観測専用。
  保持ファイルまで照合する `retained_application_cut` も観測専用とし、
  読取ロールには実行中の追記プロセスとも照合する `live_application_cut` を公開する。
  ゲートは証拠DBの
  `live_application_writer_cut` を要求する。旧構成や接続不能時に
  以前のビューへ戻さない。全構成で独立保持領域と新しいビューが必要となる。
* 旧世代も発行当時の照合値には一致する。そこで失効時に採取した次世代の照合値を
  復元後に追記プロセス側から直接読み、同じ値が残ることと拒否を独立に確認する。
  読取不能や不整合がある間は閉じたまま調査し、復元したDBから照合値を再生成しない。
* 失効前への復元時と最新の無効化済み状態への復旧時に、A・Bの監査履歴と
  保存結果の全項目を独立接続で比較する。最新世代との一致を確認してから再有効化し、
  旧セッションと未通信の旧セッションを拒否する。本人の再認証と元の書込先での
  結果照会・確認を検査し、再保存がないことを監査履歴で確認する。

同一ホストの隔離試験。保持領域の欠番のない追記、最新状態の一貫した読取り、
検査コードと接続先の保護を前提とする。Dockerボリュームは管理者による削除を
防ぐ媒体ではない。保持領域も同時に戻り、復元の事実を示す証拠がすべて消えれば、
失効前との区別はできない。分散更新の原子性や本番の管理権限分離は未検証。

### 制御DB用の独立保持領域も失効前に復元する場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --independent-vm
go test tools/reference-first-web-target/testdata/writer-receipt{,_test}.go -count=1
```

上記の復元に加え、制御DBの停止中に専用ボリュームの全保持ファイルを入れ替え、
退避した内容と比較する。復旧用の退避ファイルは照合に使わない。復元対象外に置くのは
既存の制御DB用追記プロセスの実行状態と専用通信路。業務結果の正本は元の書込先に残す。

* 追記と照合を直列に処理する。発行者ごとに直後の世代だけを受け付け、
  ファイルとディレクトリの同期後に最新世代と照合値をメモリに記録して応答する。
  追記後にDB側だけが中断した場合も旧状態を許可しない。自動修復はしない。
* 制御DBから読取専用マウントの別ソケットに固定コマンドで問い合わせる。
  発行者・世代・照合値の一致を毎回要求する。旧ファイルがすべて一致しても、
  最新世代と異なる場合や応答がない場合は公開しない。古いファイルからの起動を拒否し、
  既存環境で履歴を消して再初期化しない。初期化は空の新規試験環境専用。
* 同じ追記プロセスの継続、失効時の値の一致、復元値の不一致、保持ファイルによる
  判定1件と公開0件を独立確認する。新しい無効化済み状態を復旧し照合に成功してから、
  再有効化、休眠中の旧セッション拒否、再ログイン、保存先限定の確認へ進む。

同一ホストでの隔離実証。プロセスの停止中は利用不能となる。実行メモリ自体の巻き戻し、
通信路の差し替え、管理者による再初期化には耐えない。運用ではこの照合先と接続設定を
復元・管理の範囲から分離し、喪失時は独立に信頼できる最新状態を確立するまで閉鎖する。

### 制御DBの追記プロセスと専用通信路を含む復元（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --channel-vm
```

この構成では制御DB用の `tei-retain --watch` を、専用PostgreSQLが動く
5台目のゲストで実行する。既存の追記プロセスとは別のPIDで、専用ディレクトリ
`/guard` に照合値を保持する。実行メモリ、保持ファイル、`/channel/live.sock`
の待受ソケットをQEMUの同じスナップショットで復元する。制御DBからのFDW接続は
復元後に張り直す。処理途中のメッセージやTCP接続を再生する試験ではない。

* 制御DBは発行者のハッシュ、世代、照合値をゲストの追記専用ロールで送る。
  `channel_sink` はトリガーで既存の追記処理を呼び出し、行は保存しない。
  読取ロールは既存のチェックポイントとファイル、プロセスの最新値が一致した場合に
  限り同じ3項目を取得できる。業務データ、認証情報、保存結果をここへ記録しない。
* 復元外には既存の `--watch` を別のネットワークなしのコンテナで起動し、
  独立ボリュームに同じ世代別照合値を追記する。これはゲストの保持ファイルとは
  別の発行記録。制御DBは読取専用マウントから現世代の値と後続世代の有無を
  検査する。公開にはこの検査とゲスト照合、外部の追記プロセスとの照合がすべて必要。
  読取エラーは拒否とし、復元したDBを使って発行記録を作り直さない。
* 失効前、失効後、失効前への復元、無効化済みの状態への復旧の4点で、
  起動ID、追記PID、ソケットのinode、ファイル数、実際の照合応答を採取する。
  復元時にゲスト側が旧世代を認め、かつ外部の失効時の照合値が残り、
  公開ビューが空になることが必須。旧セッションの一覧・照会・確認拒否、
  再認証した本人による元の保存先での確認、両DBの監査と保存結果も検査する。

同一ホスト上の合成試験。外部記録が復元・削除されず、欠番のない連続した追記と
正しいマウント、信頼した実行コードが維持されることを前提とする。外部記録も
巻き戻る場合や、特権管理者への耐性を保証しない。発行途中の失敗で照合値だけが
進んだ場合は閉鎖を維持し、退避時点からの自動修復は行わない。

### 外部の発行記録も同じ時点に戻す場合（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --seal-vm
```

`--channel-vm` と同じゲスト復元に、`--independent-vm` の発行ファイルの
全件復元を組み合わせる。制御DBを停止した状態で全ファイルを入れ替え、
保存後・失効前に採取した内容と比較する。復旧用の退避コピーは判定に使わない。

復元範囲外の証拠は、ネットワークを無効にした外部追記プロセスが、発行時に
ファイルとディレクトリを同期した後で保持した発行者別の最新世代と照合値。
外部の実行メモリと専用ソケットは維持する。ゲスト内の同名プロセスとソケットは
復元対象に含める。業務の保存結果と本人の権限は引き続き元の保存先で確認する。

| 観測時点 | ファイルと制御DB | ゲストと制御DB | 外部プロセスと制御DB | 公開件数 |
|---|---|---|---|---|
| 失効前・無効化直後 | 一致 | 一致 | 一致 | 1 |
| 発行ファイルを含む全復元後 | 一致 | 一致 | 不一致 | 0 |
| 制御DBとファイルだけを先に復旧 | 一致 | 不一致 | 一致 | 0 |
| 無効化済みの最新状態に復旧 | 一致 | 一致 | 一致 | 1 |

公開件数は制御DBの世代を照合するビューの件数。業務操作の取得許可は別途判定する。
外部の照合は各要求で行い、不通や不一致のときは拒否する。発行し直して不一致を
解消しない。ゲストが古い間の再開も禁止する。失効前への復元後には同じ外部
プロセスが失効時の値を認め、古い値を拒否することを直接検査する。

これは同一ホスト上で復元範囲を分けた試験。外部プロセスを停止すると利用できない。
既存ファイルからの再起動を拒否する。外部の実行メモリも巻き戻る場合や通信路の
差し替え、管理者による空環境への再初期化は対象外。失効の証拠が消失した場合は
別途信頼できる状態を確立するまで利用を再開しない。

### 外部追記プロセスと専用通信路を含む復元（#9415）

```sh
TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --issuer-vm
```

`--seal-vm` で稼働を維持していた外部の `--watch` を6台目のQEMUゲストに置く。
発行チェックポイント、全発行ファイル、最新世代を保持する実行メモリと
Unix待受ソケットをこのゲストのスナップショットで同時に戻す。制御DBと
このゲストの間は既存のPostgreSQL FDWの書込・読取ロールを分けて接続し、
発行者、発行元、世代、直前と現在のincarnationを照合する。業務行や保存結果は
発行ゲストに渡さない。

復元外には別の独立ボリュームを用意する。ネットワークなしの `--watch`
だけが世代別ファイルを排他的に作成し、同期完了を待つ。制御DBは読取専用
マウントで照合値と後続世代の有無を確認し、専用ソケットから追記プロセスの
最新世代と照合値も検査する。
信頼の前提は、このボリュームを復元から除外し、欠落なく追記でき、
接続設定・検査コードを保護できること。ゲスト2台の照合とこの読取がすべて
成立したときにだけ制御DBの世代を公開する。

* 2台の追記ゲストで異なる起動IDを確認する。各ゲストで同じ起動ID・PID・
  ソケットinodeのまま、保持数と実際の照合応答が失効前、失効後、失効前、
  失効後と変化することを検査する。各復元を順に行い、全対象が同時に古い状態で
  2台とも旧世代を認めても、外部ボリュームに残る失効時の照合値で公開を拒否する。
* 復旧時に制御DBと5台目が最新でも、6台目が古ければ公開しない。無効化した
  最新状態へ全体を戻してから再有効化し、既存・休眠セッションの拒否と、
  再認証した本人が元の保存先でのみ確認できることを両DBの独立観測で検査する。

同一ホスト上の隔離試験。FDWのTCP接続は再確立し、転送中の通信再生は扱わない。
独立ボリュームを含む巻き戻し、管理者による削除・差し替えや分散更新の原子性は
保証しない。独立した失効証拠を失った場合、復元した履歴を信頼して再開しない。

### #9415 外部追記の独立ボリュームも戻す場合

同じ環境で `TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --volume-vm`
を実行する。`--issuer-vm` の6台に加え、最後の世代別ファイル群も失効前に戻す。
この試験は外部ボリュームへの追記プロセスの実行メモリと専用ソケットを
復元範囲外に置く。追記と照合を直列化し、発行者ごとに保持した最新世代と
照合値を要求ごとに確認する。外部記録は保存結果や認可の正本を持たない。

* 復元した16項目がすべて旧世代でも、同一プロセスが旧世代を拒否し、
  失効時の世代を認めることを直接検査する。ファイル上は1件、公開は0件とし、
  一覧・照会・確認をHost到達前に拒否する。
* ファイルだけを戻した段階、さらに5台目を復旧した段階でも公開しない。
  6台目まで復旧して再有効化した後も既存・休眠セッションは拒否する。
  再認証後も本人と元の保存先の両方を照合し、別利用者・別DB・権限失効と
  本人の確認による変化を独立したDB接続で検査する。

照合不能時は公開しない。既存ファイルからの追記プロセスの再起動は拒否する。
このプロセスと通信路まで同時に戻す場合や空の領域からの再構築は対象外。
同一ホスト上の合成試験であり、FDWのTCP接続は再確立する。

### #9415 独立ボリュームの追記プロセスと専用ソケットも戻す場合

同じ環境で `TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --live-vm`
を実行する。7台分のKVMゲストとスナップショット用の空き容量が必要。

前項の `--watch` を7台目のゲスト内で起動する。ゲスト専用の保持領域
（RAM上の /retention）、実行メモリ、/channel/live.sock、照合用PostgreSQLを
一緒に保存・復元する。Dockerボリュームのブロック復元は行わない。
既存の制御DBからこのゲストへの経路には発行用と読取用の別ロールを使う。
復元外には、世代ごとの照合値を別のボリュームに記録する既存の
ネットワークなしの `--serve` を使う。制御DBには読取専用でマウントする。
外部の追記処理はメモリに最新世代を持たず、発行者ごとの排他的なファイル作成と
同期を行う。制御DBは当該世代の照合値が一致し、次世代のファイルが存在しない
場合に限って、3台の追記ゲストの照合結果を使える。

* 各ゲストで起動ID、PID、ソケットinodeが変わらず、実際の照合とファイル数が
  失効前、失効時、失効前、失効時の順に変化することを検査する。
* 全ゲストが旧世代を認め、外部ファイルだけが拒否する状態で、一覧・照会・確認を
  Host到達前に止める。復旧時に7台目だけ古い場合にも公開しない。
* 再有効化後は既存・休眠セッションを拒否する。本人の再認証、元の保存先、
  現在の権限をすべて確認し、再保存がないことを両DBから独立に検査する。

同一ホスト上の隔離試験。各イメージを順に戻し、同時に古い状態で要求を送る。
FDWのTCP接続は再確立する。外部ファイルの連続性、復元対象からの除外、
マウント先と検査コードの保護が前提。外部ファイル自体の巻き戻しや後続世代の
選択的削除、通信中のデータ再生、分散更新の原子性は扱わない。

### #9415 外部の世代別ファイルも戻す場合と失効証拠の選択的な欠落

同じ7台の環境で `TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --archive-vm`
を実行する。外部の追記専用ファイル群を復元対象に加える。別の記録DBは増やさず、
外側の既存の追記処理を `--watch` で動かす。このプロセスの実行メモリと
専用ソケットは復元範囲外で保護する。空の新規環境だけで起動し、失効前の
ファイルからメモリの照合値を再生成しない。

* 発行者ごとに世代、直近の照合値、世代順に固定長の照合値を連結して更新した
  SHA-256の累積値を保持する。排他的作成とファイル・ディレクトリの同期後に
  メモリを更新する。次の追記前にも既存履歴を検査する。
* 制御DBは3台の追記ゲスト、読取専用の世代別ファイル、外側の追記プロセスの
  検査をすべて要求する。公開に使う `--verify` はメモリ上の世代・照合値が
  一致してから、同一発行者の1件目から最新までの全ファイルを読み直す。
  欠落・内容不一致・通信不能なら公開しない。`--check` はメモリ単独の観測に使う。
* 最新ファイルを残して先頭を退避し、非公開を確認してから元へ戻す。
  次に7台と各DB、外部ファイル群を失効前に戻して一覧・照会・確認を検査する。
  さらにゲート復元後、完全な失効時のファイル群と一致したことを確認してから
  失効時の1件だけを退避し、他のファイルが失効前と同一であることを検査する。
  両段階でHost照会と両DBの変更を拒否し、復旧後も既存・休眠セッションを拒否する。
  別端末で再認証した本人の元の保存先でのみ結果を確認する。

同一ホストの合成試験。ファイル単位の復元と退避で欠落を作り、ブロック復元や
転送中のデータ再生は扱わない。発行者あたりの保持メモリは一定、全履歴の検査は
世代数に比例する。大規模履歴の性能、同時改変中の一貫性、外側の追記プロセスと
ファイル群の同時巻き戻しや管理者による初期化は保証範囲外。最後の信頼できる
照合値を失った場合に復元済みファイルのみから安全な再開を判断することはできない。

### #9415 累積照合値を保持するプロセスも戻す場合

同じ環境で `TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --history-vm`
を実行する。KVMゲスト8台と独立したPostgreSQL 1台分の追加のリソースを見込む。

前項の履歴検査を8台目で実行する。世代と累積照合値を保持する `--watch` の
メモリ、照合用ソケット、保持ファイル、履歴検査用PostgreSQLを同一のVMイメージに
含める。制御DBの読取専用マウントにも従来のファイル群を残し、失効前の内容に戻す。
このマウントの追記口はメモリに世代を持たない `--serve` で、通信路はファイルの
コピーから除く。復元済みプロセスの `--verify` 自身が旧履歴を正しいと判定することを
ゲストへの直接接続で検査する。

復元対象外のPostgreSQLで既存の `writer-checkpoint.sql` を一度だけ適用する。
発行者ごとに直前の識別子と世代の連続性を検査して次の1行に進む。
業務行・セッション・未確認結果はここに保存しない。制御DBからの追記と照合は
別ロールに分け、要求ごとに発行者、発行元、世代、前後の識別子を照合する。
外部の値が読めない場合や、いずれかの証拠と一致しない場合は公開しない。

* 全ゲストと制御DBのファイルが失効前の状態にそろった段階で、外部DBだけが
  一致しないことを検査する。ゲートを戻した後も一覧・照会・確認を遮断する。
* 復旧順に4台の追記ゲストが古い状態、最後の履歴ゲストだけが古い状態、
  全証拠が一致する状態を検査する。各ゲストで起動ID、PID、ソケットinodeと
  ファイル数を観測し、外部DBの世代と識別子は独立した接続でも検査する。
* 再有効化しても既存・休眠セッションは使えない。別端末で再認証した本人の
  権限と元の保存先を再確認し、再保存の有無を両DBから観測する。

同一ホスト上の合成参照試験。イメージは順次復元し、同時に古い状態で要求する。
ゲストの保持領域はRAM上で、FDWのTCP接続は再確立する。独立DBの保護、
復元対象からの除外、接続先の固定を前提とする。外部DB自体の巻き戻し、
分散更新の原子性、復元途中の通信再生、大規模履歴の性能は扱わない。

### #9415 独立PostgreSQLのPGDATAも失効前に戻す場合

同じ8台の環境で `TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --notary-vm`
を実行する。前項の独立PostgreSQLも復元対象に含める。既存の物理復元手順を使い、
失効前に稼働中の完全バックアップを取得して `pg_verifybackup` で検証する。
失効後に停止し、PGDATAをそのバックアップへ切り替えて起動する。復旧時は
退避していた失効後のPGDATAを使用する。両切替でシステム識別子の一致と
起動時刻の変化を確認する。

復元対象外には既存のネットワークなしの `--watch` を専用の保持領域と
ソケットで配置する。業務行・セッション・保存結果は渡さない。発行者ごとに
同期済みの世代と照合値、累積値を保持する。独立DBからは読取専用マウントと
固定の追記・検査コマンドを使う。通常の読取ロールから生のチェックポイントを
読めないようにし、制御DBの既存FDW読取先を `live_application_cut` に限定する。
復元後の起動時に履歴を再発行したり、復元した行をもとに外部証拠を更新したりしない。

* 失効前と失効後で外部証拠を進め、8台と各DB、従来のファイル群が同時に
  失効前の状態にある時点で検査する。独立DBの生の行と制御DBの旧照合値は
  一致する。外部プロセスが旧世代を拒否し失効時の世代を認め、独立DBが
  公開する行は0件になる。ゲートの復元前後で一覧・照会・確認を拒否する。
* 独立DBのみ先に復旧しても制御DBの旧世代は公開しない。全体を失効時点へ
  戻して再有効化後も既存・休眠セッションを拒否する。本人の再認証、現在の権限、
  元の保存先を照合し、確認前後の両DBの状態を独立した接続で検査する。

同一ホスト上の合成参照試験。各イメージは順に復元し、FDWのTCPは再接続する。
最後の追記プロセスとその保持領域・専用通信路を復元から除外し、マウント先と
検査コードを保護することが前提。これらの同時復元、転送中の通信再生、
分散更新の原子性、大規模履歴での性能は検査しない。

### 独立DBと追記プロセスを両方復元する試験（#9415）

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --receipt-vm`
では前項の追記プロセスを9台目のQEMUゲストに移す。専用Unixソケット、
メモリ上の累積照合値、保持ファイル、検査用PostgreSQLを一緒に保存・復元する。
前項の独立DBは引き続き物理バックアップから戻す。

復元対象外の別PostgreSQLに既存の `writer_checkpoint` を置く。初回だけ
空のDBに構築し、既存の前世代検査を経由する追記と読取を別ロールに分ける。
独立DBの `live_application_cut` は自身の行、ゲストが履歴を検査した行、
復元対象外の行について、発行者、発行元、世代番号、前世代と現世代の識別子が
すべて一致するときだけ公開する。復元した行から外部記録を再発行しない。
照会不能時も復元側だけで判定しない。

* 失効前・失効後・巻き戻し後・復旧後にゲストの起動ID、PID、ソケットinode、
  ファイル数と検証済みの行を観測する。巻き戻したゲストが旧履歴を認め、
  独立DBと一致していても、外部記録が新しければ公開行は0件。
  一覧・照会・確認がHostに到達せず、どちらの業務DBも変化しないことを検査する。
* 独立DBだけ先に最新にしても旧ゲストのままでは公開しない。
  復旧後の旧セッション、再認証、本人、権限と保存先の検査は前項と共通。

同一ホスト上の合成試験。VMは順次復元し全対象が同時に古い状態で観測する。
FDWは再接続する。外部DBの履歴保全と接続先の固定を前提とする。
外部DBを含む全記録の同時復元、分散コミットの原子性、別物理拠点の独立性は対象外。

### 最後の独立PostgreSQLも物理復元する試験（#9415）

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --anchor-db-vm`
は前項と同じ9台を使い、外部行を保持するPostgreSQL（anchor）も
`pg_basebackup` と `pg_verifybackup` で検証した失効前のPGDATAに戻す。
この構成では外部証拠を、復元対象に含めない既存のネットワークなしの
追記プロセス（`--watch`）、専用Unixソケット、保持ボリュームに置く。
anchorからは両方のマウントを読取専用にする。失効世代を復元後に作り直さない。

* anchorの読取ロールは生のチェックポイントを読めない。
  FDWで参照する `anchor_frontier` は検証済みの `live_application_cut` に限定する。
  旧行の照合値とファイルが一致していても、後続記録があれば公開しない。
  追記プロセスは最新世代と全履歴の照合値も検査する。
* 追記VMと両PostgreSQLが旧世代で一致した時点で、外部プロセスが
  旧世代を拒否し最新世代を確認すること、公開行が0件であること、
  ゲート復元前後の3操作が業務Hostに届かず両業務DBが不変であることを検査する。
  anchor、手前の独立DB、追記VMの順で復旧し、部分復旧では公開しない。
  全復旧後も旧セッションを拒否し、再認証と本人・権限・保存先の一致を必須とする。

同一ホストで順に復元し、全対象が同時に古い状態を検査する。FDWは再接続する。
外部プロセスのメモリ、通信路と記録を同じ復元に含めないことが前提。
全証拠の同時巻き戻し、別物理拠点での障害分離、分散コミットの原子性は対象外。

### anchorの外部追記処理も復元する試験（#9415）

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --watcher-vm`
は前項の外部追記処理を10台目のQEMUゲストに移す。実行メモリ、累積照合値、
専用Unixソケット、保持ファイル、検査用PostgreSQLを一緒に保存・復元する。
手前の独立DBとanchorのPGDATAも引き続き完全バックアップから復元する。
業務DBと同じクラスタの制御DBも復元対象に含む。

復元範囲外には別のPostgreSQLを置き、発行者ごとの最新行だけを保持する。
既存の `writer_checkpoint` と前世代検査を利用する。anchorに
`writer-receipt-link.sql` をそのまま適用し、ローカル行、追記VMが全履歴を
検査した行、外部行について、発行者・発行元・世代番号・前世代と現世代の識別子が
一致した場合だけ公開する。復元データから外部行を再発行しない。

* 起動ID・PID・ソケットinodeの連続性とファイル数、ゲストの検証済み行を
  失効前・失効後・巻き戻し後・復旧後に観測する。追記VM自身が旧履歴を認め、
  復元側の行が一致しても、直接観測した外部行が新しければ公開行は0件。
  ゲート復元前後で一覧・照会・確認を拒否し、両業務DBの状態を検査する。
* anchorだけを先に最新に戻しても追記VMが古ければ拒否する。
  段階的な復旧と再認証後の本人・権限・保存先の検査は前項と共通。

同一ホスト上で順次復元し、全対象が古い時点で検査する。FDW接続は張り直す。
外部DBの保持と正しい接続先が前提。全証拠の同時巻き戻し、物理拠点の分離、
分散コミットの原子性は検証しない。

### 外部の最新世代を保持するPostgreSQLも物理復元する試験（#9415）

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --ledger-vm`
では前項の10台と各DBに加え、最後の独立PostgreSQL（ledger）も失効前の
PGDATAに戻す。稼働中に `pg_basebackup` を取得し `pg_verifybackup` で検査する。
巻き戻し時と復旧時に同じシステム識別子と起動時刻の変化を検査する。

復元対象外に既存のネットワークなしの追記プロセス、専用Unixソケット、
保持ボリュームを置く。ledgerのマウントは読取専用とし、読取ロールから
生の行を隠す。anchorのFDWは、最新世代、後続の有無と累積照合値の検査を
通過した `live_application_cut` だけを読む。復元時に旧行から再発行しない。

* 全復元対象の旧世代が一致し、外部プロセスが旧世代を拒否して後続世代を
  確認した時点で、ledgerとanchorの公開行が0件であることを検査する。
  ゲート復元前後で一覧・照会・確認を拒否し、両業務DBを独立に観測する。
* ledgerのみを最新にしても手前のDBが古い間は公開しない。段階的な復旧後に
  旧セッション・休眠セッションを拒否し、本人の再認証、現時点の権限と
  元の保存先を照合してから確認できることを検査する。

同一ホストで順次復元し、全対象が同時に古い状態で観測する。FDWは再接続する。
外部の追記処理と通信路・保持記録の保全が前提。全証拠の同時復元、
物理拠点の分離、分散コミットの原子性は検証しない。

### ledgerの外部追記処理まで復元する試験（#9415）

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --keeper-vm`
では前項の追記処理を11台目のQEMUゲストに移す。実行メモリ、累積照合値、
専用Unixソケット、保持ファイル、検査用PostgreSQLを一緒に保存・復元する。
独立DB 3台のPGDATAも引き続き物理復元する。

復元範囲外の別PostgreSQLは発行者ごとの最新行を保持する。既存の前世代検査を
使い、復元時には再発行しない。ledgerにも `writer-receipt-link.sql` を適用し、
自身の行、追記VMが履歴を検査した行、外部行について、発行者、発行元、世代番号、
前世代と現世代の識別子がすべて一致した場合だけ公開する。

* 追記VMの起動ID・PID・ソケットinodeとファイル数、検証済み行を失効前後と
  巻き戻し後、復旧後に観測する。復元した追記VM自身が旧履歴を認めても、
  外部行が新しければledgerの公開行は0件。ゲート復元前後で一覧・照会・確認が
  業務Hostに届かず、両業務DBが変化しないことを確認する。
* ledgerを先に復旧し外部行と一致させても、古い追記VMが残る間は公開しない。
  全復旧後の旧セッションと休眠セッション、本人の再認証、現時点の権限と
  元の保存先の照合は前項と共通。

同一ホストで順次復元し、全対象が同時に古い状態で観測する。FDWは再接続する。
外部DBの保持と正しい接続先が前提。全証拠の同時巻き戻し、別拠点での障害分離、
分散コミットの原子性は検証しない。

### 照合用PostgreSQLも失効前に復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --register-vm`

前項の11台のVMと3台のDBに加え、registerのPGDATAも物理バックアップから
復元する。この試験で復元しないのは、既存の追記ヘルパーのプロセス、
専用ソケットと追記領域。registerの更新時に世代と行の照合値を記録する。
復元時に古い行から記録を初期化しない。ledgerの読取ロールには生の行を
公開せず、既存の履歴検査を通った最新行だけを渡す。

* 復元後、追記VMとregisterの旧行が一致し、外部履歴にも旧行が残っている。
  その後続が失効時の行であることと、旧行が最新として認められないことを
  直接検査する。公開行は0件。ゲート復元前後の一覧・照会・確認を拒否する。
* registerだけ戻しても、ledgerが古いうちは公開しない。続いてledgerだけを
  戻した段階でも追記VMが古ければ拒否する。全復旧後も旧セッションは拒否し、
  再認証した本人の現在の権限と元の保存先を確認する。

外部履歴の保全と正しい接続先が前提。全証拠が同じ過去に戻れば、当時の
有効状態と区別できない。同一ホスト上で順次復元し、FDWは再接続する。
物理拠点の分離や分散更新の原子性は検証しない。

### 照合用DBと外部追記プロセスを一緒に復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --sentinel-vm`

前項の追記プロセスを12台目のゲストで実行する。実行メモリ、履歴の累積照合値、
専用Unixソケット、保持ファイル、履歴検査用DBを同じイメージに含める。
registerを含む4台の独立DBも物理復元する。

復元範囲外のPostgreSQL（frontier）には失効時に発行者ごとの最新行を記録する。
既存の前世代検査と `writer-receipt-link.sql` を使い、復元時の再発行はしない。
registerの行、追記VMが履歴を確認した行、外部行の発行者・発行元・世代番号・
前世代と現世代の識別子が一致した場合だけ読取ロールに公開する。

* 追記VMの起動ID、PID、ソケットinode、記録数と検証済み行を失効前後、
  巻き戻し後、復旧後に観測する。旧履歴の検査が成功しても外部行が後続なら
  公開は0行。ゲート復元前後で一覧・照会・確認を拒否し両業務DBは不変。
* registerだけを復旧しても追記VMが古い間は拒否する。両方の復旧後も
  下流の古い行は公開しない。全復旧後の旧・休眠セッションの拒否と
  再認証した本人の現在の権限、元の保存先の検査は前項と共通。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部行の保全と正しい接続先が前提。全証拠の巻き戻し、拠点の物理的分離、
分散更新の原子性は検証しない。

12台構成の試験ゲストのみ、外部履歴まで辿る単一の照合SQLの期限を
3秒から12秒に延ばす。上位の要求期限は維持し、失敗時の再試行は行わない。
通常の起動と他の照合SQLの期限は変更しない。
同構成では認証入口とゲートのゲスト試験の制限時間をホスト試験と同じ35分にする。

### 最新行を保持する独立DBも物理復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --frontier-vm`

前項の12台のゲストと4台の独立DBに加え、frontierのPGDATAも失効前に戻す。
この試験で復元しないのは別の追記プロセス、その専用ソケットと保持領域。
既存の追記ヘルパーに発行者ごとの世代と行の照合値を記録する。復元時に
旧行から履歴を再構成しない。registerの読取ロールに生行を公開せず、
外部履歴の最新世代と一致した行だけを既存のビューで渡す。

* 失効前の行が追記VMとfrontierで一致し、外部履歴にも残ることを検査する。
  同じ履歴に失効時の後続行があるため、旧行は最新として認められず公開0行。
  ゲート復元の前後で一覧・照会・確認を拒否し、両業務DBに変化がないこと。
* frontierだけ最新に戻してもregisterが古ければ公開しない。続いてregisterを
  戻しても追記VMが古ければ拒否する。全復旧後も旧セッションと休眠セッションを
  拒否し、再認証した本人の現在の権限と保存先を照合する。

同一ホスト上で順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部履歴の保全と正しい接続先が前提。すべての証拠が失効前に戻れば当時の
有効状態と区別できない。物理拠点の分離や分散更新の原子性は検証しない。

この構成では復元時にPostgreSQLを1回だけ起動し、ローカル接続から
起動時のcluster_name、データディレクトリ、リカバリ完了を検査する。
接続不能時のみ待ち、値が違えば直ちに停止する。さらに試験側で復元前と
同じシステム識別子と異なる起動時刻を確認する。

### 外部追記プロセスと保持領域も復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --attestor-vm`

前項の追記処理を13台目のゲストで実行する。履歴を検査するプロセスの
メモリ、専用Unixソケット、保持ファイル、検査用DBを同じイメージに含める。
frontierを含む5台の独立DBも物理復元する。前項の起動確認と試験期限を引き継ぐ。

復元対象外のPostgreSQL（watermark）には失効時に発行者別の最新行を記録する。
既存の前世代検査と `writer-receipt-link.sql` を再利用する。frontierの行、
追記VMが履歴を確認した行、外部行で発行者・発行元・世代番号・前世代と
現世代の識別子が一致する場合だけ公開する。旧履歴から再発行しない。

* 新しいゲストの起動ID、追記処理のPID、ソケットinode、記録数と検証済み行を
  失効前後と復元後、復旧後に観測する。追記VM自身が旧履歴を認めても外部行が
  後続なら公開0行。ゲート復元前後で一覧・照会・確認を拒否し、両業務DBは不変。
* frontierだけ復旧し外部行と一致しても追記VMが古い間は公開しない。
  全復旧後の旧・休眠セッション拒否、再認証した本人の現在の権限と元の保存先の
  照合は前項と共通。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部行の保全と正しい接続先が前提。すべての証拠の同時復元、別物理拠点の
障害分離、分散更新の原子性は検証しない。

### 発行者別の最新行を持つ独立DBも物理復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --watermark-vm`

前項の13台のゲストと5台の独立DBに加え、watermarkのPGDATAも失効前に戻す。
この試験で復元しないのは外部の追記プロセス、専用ソケット、保持領域。
既存の追記ヘルパーに発行者ごとの世代と行の照合値を記録し、復元時に
旧行から再発行しない。frontierの読取ロールから生行へのアクセスを外し、
外部履歴の最新世代と一致した行だけを既存のビューで渡す。

* 追記VMとwatermarkが旧行で一致し、外部履歴にも旧行が残ることを検査する。
  同じ履歴に失効時の後続行があるため、旧行は最新として認めず公開0行。
  ゲート復元の前後で一覧・照会・確認を拒否し、両業務DBは不変。
* watermarkだけ戻してもfrontierが古い間は公開しない。続いてfrontierを
  戻しても追記VMが古ければ拒否する。全復旧後も旧・休眠セッションを拒否し、
  再認証した本人の現在の権限と元の保存先を照合する。

同一ホスト上で順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部履歴の保全と正しい接続先が前提。すべての証拠が失効前に戻れば当時の
有効状態と区別できない。物理拠点の分離や分散更新の原子性は検証しない。
この構成のスナップショット保存・復元の応答待ちは240秒。時間切れ時は再送せず試験を停止する。

### 発行者別の最新行を検査する追記処理も復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --recorder-vm`

前項の追記処理を14台目のゲストで実行する。履歴検査用のメモリ、専用Unix
ソケット、保持ファイル、検査用DBを一緒に戻す。watermarkを含む6台の独立DBも
物理復元する。前項の起動確認と試験期限を引き継ぐ。

復元対象外のPostgreSQL（tip）には失効時に発行者ごとの最新行を記録する。
既存の前世代検査と `writer-receipt-link.sql` を再利用し、watermarkの行、
追記VMが履歴を検査した行、外部行の発行者・発行元・世代番号・前世代と
現世代の識別子が一致する場合だけ公開する。旧履歴から再発行しない。

* 追記VMの起動ID、プロセスのPID、ソケットinode、記録数と検証済み行を
  失効前後と復元後、復旧後に観測する。旧履歴が内部検査を通っても外部行が
  後続世代なら公開0行。ゲート復元の前後で一覧・照会・確認を拒否し両業務DBは不変。
* watermarkと外部行が一致しても追記VMが古い間は公開しない。全復旧後も
  旧・休眠セッションを拒否し、再認証した本人の現在の権限と元の保存先を照合する。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部行の保全と正しい接続先が前提。全証拠の同時復元、別物理拠点での障害分離、
分散更新の原子性は検証しない。
この構成では物理復元前のPostgreSQL停止を最大180秒待つ。停止未確認の場合はデータ領域を切り替えない。

### 復元対象に発行者別の最新行を持つtipも含める試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --tip-vm`

前項の14台のゲストと6台の独立DBに加え、tipのPGDATAを失効前の物理バックアップから
復元する。この試験で復元しないのは外部の追記プロセス、専用ソケット、保持領域。
既存の追記ヘルパーに発行者ごとの世代と行の照合値を記録する。旧行から再発行しない。
watermarkの読取ロールには生行を公開せず、外部履歴の最新世代と一致した行だけを
既存のビューで渡す。

* 追記VMとtipの旧行が一致し、外部履歴にも同じ旧行が残ることを確認する。
  失効時の後続行があるため、旧行は最新として認めず公開0行。ゲート復元の前後で
  一覧・照会・確認を拒否し、両業務DBに変化がないことを検査する。
* tipだけ最新に戻してもwatermarkが古い間は公開しない。続いてwatermarkを
  戻しても追記VMが古ければ拒否する。全復旧後も旧・休眠セッションを拒否し、
  再認証した本人の現在の権限と元の保存先を照合する。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部履歴の保全と正しい接続先が前提。すべての証拠が失効前に戻れば、当時の
有効状態と区別できない。別物理拠点での障害分離や分散更新の原子性は検証しない。

### tipの追記プロセスと保持領域も復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --scribe-vm`

上記のtipの追記処理を専用のQEMUゲスト（scribe）に移し、プロセスのメモリ、
待受Unixソケットと保持ファイルを同じイメージで戻す。復元対象外のPostgreSQL
（summit）には既存の発行者別チェックポイントを置く。tipの読取ロールには
生行を公開しない。既存の受領記録ビューで発行者、出所、世代、現識別子、
前識別子が両方の照合先と一致する場合だけ公開する。外部行を旧行から再構築しない。

* 失効前後のイメージを採取し、復元時に起動識別子、PID、ソケットinode、
  保持件数と実際の応答を検査する。tipとscribeが旧行で一致しても、summitが
  後続行を保持すれば公開は0行。ゲート復元の前後で一覧・照会・確認を拒否し、
  Hostへの照会と両業務DBの変更がないことを確認する。
* tipを最新に戻してもscribeが古ければ公開しない。全復旧後も旧セッションと
  休眠セッションは拒否する。再認証後は本人、現在の権限、元の保存先を照合する。

同一ホストで順次復元し、全対象が同時に古い状態を検査する。FDWは再接続する。
summitの保全と正しい接続先が前提。全証拠が同時に戻る場合、物理拠点間の
障害分離、分散更新の原子性は対象外。

### 外部の最新行を保持するsummitも物理復元する試験

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --summit-vm`

上記のscribe構成に加え、summitのPGDATAを失効前の物理バックアップに戻す。
既存の追記ヘルパーと発行者別の履歴検査を再利用し、summitの追記プロセス、
専用待受ソケットと保持領域を復元対象から外す。tipの読取ロールには生行を
公開せず、履歴の最新世代と一致した行だけをビュー経由で渡す。

* 失効前と同じDB識別子と新しいpostmasterを確認する。scribeとsummitが旧行で
  一致し、外部履歴にも旧行と後続行が残る場合に、旧行の最新判定を拒否し、
  公開0行を確認する。ゲート復元前後の一覧・照会・確認でHostに照会せず、
  両業務DBが変わらないことを検査する。
* summitだけ最新に戻してもtipが古い間は拒否する。tipを戻してもscribeが
  古ければ拒否する。全復旧後も旧・休眠セッションを拒否し、再認証した本人の
  現在の権限と元の保存先を確認する。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
外部履歴の保全と正しい接続先が前提。全証拠の同時巻き戻し、別拠点の障害分離、
分散更新の原子性は対象外。

### summitの追記処理を含む復元と通常HTTP入口の検収

`TEI_VM_ACCEL=kvm bash tools/reference-first-web-target/run-oidc-writer.sh --custodian-vm`

summitの追記プロセス、待受Unixソケット、保持ファイルを同じQEMUゲスト
（custodian）で復元する。保証境界は、復元対象外のPostgreSQL（journal）に
一度だけ初期化した発行者別の最新行。既存の前世代検査付き更新と受領記録ビューを
使い、発行者、出所、世代、現識別子、前識別子が一致した行だけを公開する。
読取ロールにsummitの生行は公開しない。試験側の期待値で外部行を再発行しない。

* 失効前後で起動識別子、PID、ソケットinode、保持件数、照会応答を観測する。
  失効前に戻った全記録が一致しても、journalが後続行なら公開0行。ゲート復元の
  前後で一覧・照会・確認を拒否する。
* 部分復旧の代表点はsummitが最新でcustodianが古い状態。通常HTTPの3操作で
  元のCookie、要求本文、503、ゲート到達、Host照会0件、両業務DB不変を検査する。
  その他の中間段はSQLビューで検査する。
* 無効化済みの状態を復旧・承認後、外部行の読取不可（行セキュリティで不可視）と
  読取接続不能（隔離したFDWのポート変更）を個別に発生させる。各障害で同じ
  3操作を検査し、解除のたびに再び照合が成立することを確認する。外部行は消さない。
* 再有効化後も旧・休眠セッションは拒否する。再認証後の本人、現在の権限、
  元の保存先を照合する。保存POSTは再送しない。

同一ホストで順次復元し、全対象が同時に古い状態を観測する。FDWは再接続する。
journalの保全と接続先の正しさが運用上の前提。全証拠が戻れば失効前と
区別できない。拠点分離や分散更新の原子性は検証しない。

このモードの総制限は55分、ブラウザは50分。各要求の成否条件は変えない。
旧セッションの拒否を観測してから、破棄する旧認証DBの物理レプリケーション接続を
閉じてWAL送信が終了したことを確認し、通常の高速停止を待つ。復旧用の最新イメージ、
外部証拠、失効前の観測にはこの変更を加えない。

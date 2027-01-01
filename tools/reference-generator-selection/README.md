# reference-generator-selection（#2016）

受理済みWorkspaceの属性・型に結び付けた一つの参照契約について、複数の生成器候補を同じ期待値fixtureで比較し、実際の出力と出所をreceiptへ記録する参照です。ADR-0034の「生成器を版付き成果物として扱い、由来ではなく適合で選ぶ」の最小PoCです。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-select \
  -workspace reference/workspace \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -fixtures tools/reference-generator-selection/testdata/line-amount/fixtures.json \
  -candidates tools/reference-generator-selection/testdata/candidates
```

registryを使うと、登録済みで有効な版だけを選抜できます。

`manifest.Source`は候補directory内の相対pathに限定します。絶対path、`..`、候補外へ解決するsymlinkは、実行前に拒否します。宣言したsourceは一度だけ読み、manifestのdigestと照合します。照合したbytesだけをbuildとinterpreterへ渡し、候補directoryの宣言sourceは読み直しません（#2595）。Go・WASM・WASIは、照合したbytesを書き出した選抜専用の一時directoryからbuildします。Python/JavaScriptのscript候補は、照合したbytesを書き出した実行用snapshotから起動します。各caseの実行前後でsnapshotのdigest・fileの同一性・size・更新時刻を確認し、変化した場合は`source changed during execution`で候補を拒否します。bytesを書き換えて元に戻す操作（D1→D2→D1）は、更新時刻の変化で検出します。caseごとの`execution.sourceDigest`に、そのcaseの直前に読んだsnapshotのdigestを残します。

これは検出であり、隔離ではありません。同じOS権限を持つprocessが更新時刻まで戻した場合は検出できません。interpreterが実際に読んだbytesのOS上の観測、scriptが`import`/`require`する依存、環境変数、複数fileのGo候補で宣言source以外のfile、Javaのbuild入力は対象外です。snapshotには宣言sourceの1 fileだけを置くため、候補directoryの別fileを相対importするscriptは実行に失敗します。生成AIが見た入力全体の完全性や、OS・networkの隔離を証明しません。

caseごとの `execution.measurement` に、実行呼出し直前から終了待ち・入出力の完了までの経過時間 `elapsedNanos`、OSのprocess stateから取得した `userCpuNanos` と `systemCpuNanos` を記録します。単位はいずれもnanosecondです。build・処理系検出・終了後のJSON検証はこの経過時間に含めません。`goos`、`goarch`、`harnessGoVersion` は参照実行器の環境を示します。候補のsource/binary digestと処理系・buildの証拠は既存の項目に残します。

観測値を含むreceiptのbytesは試行ごとに変わります。receipt digestとその署名は個々の試行に対応し、source/binaryの再現性は既存のdigestで別に確認します。

非0終了・不正な出力・起動後のtimeoutでも、process stateを取得できた場合は観測値を残します。起動失敗などでstateがなければmeasurementを省略し、0として埋めません。CPU時間0はOSの時間分解能内での有効な観測値です。複数threadのCPU時間が加算されるため、経過時間を上回る場合があります。CPU時間はGoの `os.ProcessState` が返すprocessと子processの会計値で、wrapperを指定した場合はその影響も受けます。子孫process全体の監視、メモリ量・CPU上限の強制、実Targetの測定や性能順位を示すものではありません。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-registry \
  validate -registry tools/reference-generator-selection/testdata/registry.json \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json

go run ./tools/reference-generator-selection/cmd/tei-generator-select \
  -workspace reference/workspace \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -fixtures tools/reference-generator-selection/testdata/line-amount/fixtures.json \
  -candidates tools/reference-generator-selection/testdata/candidates \
  -registry tools/reference-generator-selection/testdata/registry.json
```

`projection`を持つ契約では、`-strategy text-template`で文字列投影の候補を生成できます。`identity`は入力をそのまま、`normalize`は前後の空白を除きます。`projection`がないmoney契約は従来のstrategyだけを受け付けます。

`projection`の`kind=record`では、`-strategy text-record-template`で複数属性を一つのrecordとして投影する候補を生成できます。`present`はcanonical JSONオブジェクト、`missing`は欠落フィールド名のJSON配列、`unresolved`は状態だけを返し、空文字は`present`として区別します。`testdata/sui-text`と`testdata/sui-record`の適合fixtureは、生成した候補を実際にビルドして実行し、caseごとの出力、source digest、generator provenanceを確認します。
候補sourceは、契約から固定strategyで生成できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -out /tmp/line-amount-candidates -all
```

版を明示して一つのstrategyだけを生成できます。`-version`は候補manifestとgenerator provenanceへ記録され、source自体は変えません。既存の生成物を置換する場合は、新しい版の候補を別directoryへ生成し、固定fixtureで再選抜します。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy template -version 2 -out /tmp/line-amount-template-v2
```

同じ契約からPythonの参照候補も生成できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy python-template -out /tmp/line-amount-python
```

JavaScriptの参照候補も生成できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy javascript-template -out /tmp/line-amount-javascript
```

Javaの参照候補も生成できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy java-template -out /tmp/line-amount-java
```

.NET/C#の参照候補も生成できます。候補は既存の契約とfixtureをそのまま使い、`-deterministic`付きのRoslyn `csc`で2つの異なるdirectoryから同じassembly bytesを得ます。実行には.NET SDKと参照assembly（`Microsoft.NETCore.App.Ref`）が要り、無い環境では`runtime unavailable`として不合格にし、成功へ丸めません。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy csharp-template -out /tmp/line-amount-csharp
```

常駐（long-running）のC#候補も生成できます。同じ計算・拒否を、標準入力のnewline-delimited JSONをEOFまで読む形で実装し、単発形と同じく`csc -deterministic`で選抜の`binaryDigest`を再現します。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy csharp-long-running-template -out /tmp/line-amount-csharp-long-running
```

WebAssemblyの参照候補も生成できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy wasm-template -out /tmp/line-amount-wasm

go run ./tools/reference-generator-selection/cmd/tei-generator-build \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -strategy wasi-template -out /tmp/line-amount-wasi
```

外部モデルが出したsourceは、promptとcontextとともに記録できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-record \
  -id model-candidate -provider example-provider -model example-model-v1 \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -source /tmp/model-main.go -prompt /tmp/prompt.txt -context /tmp/context.json \
  -out /tmp/recorded-candidate
```

`-language python`を指定すると、`.py`のsourceを`main.py`として記録できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-record \
  -id model-python -provider example-provider -model example-model-v1 \
  -language python \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -source /tmp/model-main.py -prompt /tmp/prompt.txt -context /tmp/context.json \
  -out /tmp/recorded-python
```

`tei-generator-record`はモデルを呼び出しません。生成済みsourceをbyte単位で複製し、prompt・contextを同じdirectoryへ保存して、selectionがdigestを独立に確認できるようにします。`language`とsource拡張子が一致しない場合は拒否します。

外部の生成コマンドを呼び出し、その出力をそのまま記録することもできます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-model \
  -id model-candidate -provider example-provider -model example-model-v1 \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -prompt /tmp/prompt.txt -context /tmp/context.json \
  -out /tmp/recorded-candidate \
  -command 'your-model-cli ... "$TEI_PROMPT" "$TEI_CONTEXT" > "$TEI_SOURCE"'
```

`tei-generator-model`は、`TEI_CONTRACT`、`TEI_LANGUAGE`、`TEI_PROMPT`、`TEI_CONTEXT`、`TEI_SOURCE`、`TEI_TMPDIR`、`TEI_PROVIDER`、`TEI_MODEL`を環境変数で渡し、コマンドが`TEI_SOURCE`へ書いたsourceを記録します。`-language python`では`TEI_SOURCE`が`.py`になり、記録先も`main.py`です。`TEI_CONTRACT`は候補の契約digestを求める入力であり、コマンドが別契約向けのsourceを出しても、選抜は現在の契約との不一致として拒否します。特定ベンダーのAPI・認証・課金・モデル版管理は埋め込みません。コマンドは信頼済みのものだけを指定し、秘密情報を出力しないでください。コマンドは`bash -c`で起動し、loginシェル（`~/.profile`等）は読まないため、receiptは利用者のlogin環境に依存しません。コマンドの解決は親プロセスの環境（`PATH`を含む）に依存します。

外部の**生成器**が候補sourceを生成する場合は、生成器を深さ1で実行して記録できます。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-meta \
  -id meta-template -provider recorded-fixture -model meta-fixture-v0 \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -generator tools/reference-generator-selection/testdata/meta/generator.go \
  -prompt /tmp/prompt.txt -context /tmp/context.json \
  -out /tmp/meta-candidate
```

`tei-generator-meta`は、生成器をビルドし、`-contract`を渡して1回だけ実行し、その出力を候補sourceとして記録します。契約の解析と指紋に使ったバイトを作業用ディレクトリの`contract.json`へ複製し、生成器にはそのファイルを渡します。選抜時の再実行も、選抜が読み込んだ契約のバイトを同様に渡します。この手順が固定するのは引数で渡す契約であり、外部生成器が参照する他の入力や実行権限は別に確認が必要です。生成器のsourceとdigestは`lineage`へ残します。selectionは生成器を再ビルド・再実行し、候補sourceと一致することを確認します。深さ2以上のメタ生成は拒否します。

`passed=true`は、少なくとも1つの候補が固定fixtureをすべて満たしたことだけを示します。意味の受理、生成器の採用、権限の付与、実Providerや本番環境の証明ではありません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [対象契約](#対象契約)
- [候補](#候補)
- [生成AI候補のprovenance](#生成ai候補のprovenance)
- [生成器sourceの生成](#生成器sourceの生成)
- [別言語候補の実行](#別言語候補の実行)
- [long-running候補](#long-running候補)
- [Go候補のbuild evidence](#go候補のbuild-evidence)
- [メタ生成（深さ1）](#メタ生成深さ1)
- [生成器registryとライフサイクル](#生成器registryとライフサイクル)
- [receipt](#receipt)
- [守っている境界](#守っている境界)
- [未実装](#未実装)
- [丸め契約と固定生成器の対応範囲](#丸め契約と固定生成器の対応範囲)
- [読込み済みWorldからの描画](#読込み済みworldからの描画)
- [文字列投影（reference-local）](#文字列投影reference-local)
- [Validation契約とTransform Sourceによる生成（reference-local）](#validation契約とtransform-sourceによる生成reference-local)

## 対象契約

`testdata/line-amount/contract.json`は、`reference/workspace`で受理済みの次の属性・型を使います。

- `sales.order_line.quantity`（`std.decimal`）
- `sales.order_line.unit_price`（`std.money`）
- 出力 `std.money`
- DECIMAL(8,2)、half-up

数量 × 単価という複合規則そのものは、まだCanonicalな受理済み規則ではありません。契約の`status`は`reference-local`で、受理済みの入力・型に結び付けた参照用の契約として扱います。Workspaceの属性・型が変われば、選抜はfail closedします。

## 候補

`testdata/candidates/`に3つの候補を置いています。

| 候補 | 由来 | 実装 | 期待 |
| --- | --- | --- | --- |
| `template` | template（生成済みsource） | 正確な有理数で計算し、最後にhalf-up | 全fixture合格 |
| `alternative` | handwritten | 10進を整数へ変換し、最後に一度だけ丸める | 全fixture合格 |
| `dangerous` | generated-ai | float64、欠落の0化、通貨・単位無視、精度検査なし | 負例で不合格 |

`testdata/candidates/`の4候補はGoです（`long-running-template`を含む）。Python候補は`-strategy python-template`、JavaScript候補は`-strategy javascript-template`、Java候補は`-strategy java-template`、WASM候補は`-strategy wasm-template`で生成し、同じ`-candidates`directoryへ置いて選抜できます。候補は`candidate.json`で`id`、`language`、`origin`、source path、source digestを宣言します。選抜はsource digestを実byteで再計算し、一致しなければビルド前に拒否します。ビルドに成功したことや、候補の自己申告は合格の根拠にしません。

## 生成AI候補のprovenance

`origin: generated-ai`の候補は、`generation`を必須とします。

- `provider`、`model`
- `contractDigest`（候補を作ったときの契約）
- `promptDigest`、`contextDigest`
- `outputDigest`
- `promptPath`、`contextPath`（任意。記録したprompt・contextの相対path）

選抜は、`contractDigest`が現在の契約と一致すること、`outputDigest`が候補sourceのdigestと一致することを確認します。`generation`のない`generated-ai`候補は拒否します。契約が変わった候補を、別契約の証拠として再利用できません。`promptPath`・`contextPath`がある場合は、そのfileを読み、digestが記録と一致することを確認します。pathは候補directory内の相対pathに限り、シンボリックリンクを拒否します。

`tei-generator-record`は、外部モデルが出したsourceとprompt・contextを一つの候補directoryへ記録します。モデル呼出し自体は行いません。`language`は`go`・`python`・`javascript`・`java`・`wasm`で、source拡張子と記録先（`main.go`/`main.py`/`main.js`/`Main.java`/`main.go`）を一致させます。`wasm`のsourceはGo source `.go`で、記録先は`main.go`です。

`testdata/candidates/dangerous`の`generation`は`recorded-fixture`で、実モデルを呼び出した記録ではありません。生成AIのprovenance境界を試験するための固定fixtureです。実モデル実行では、同じ項目へ実際のprovider・model・prompt・contextのdigestを入れる必要があります。

## 生成器sourceの生成

`tei-generator-build`は、契約JSONと固定strategy（`template`、`alternative`、`dangerous`、`python-template`、`javascript-template`、`java-template`、`wasm-template`、`wasi-template`、`long-running-template`、`python-long-running-template`、`javascript-long-running-template`、`java-long-running-template`、`wasm-long-running-template`、`wasi-long-running-template`、`csharp-template`、`csharp-long-running-template`）から、候補sourceを決定的に生成します。

- Goのsourceは`go/format`で整形してから書き出します。Python・JavaScript・Javaのsourceは整形せず、生成したbyte列をそのまま使います。
- `candidate.json`には`language`、`source`（`main.go`/`main.py`/`main.js`）、`generator`を記録します。
  - 生成器のid・version・strategy・language
  - 契約のdigest
  - テンプレートのdigest
- 選抜は、`generator.contractDigest`が現在の契約のdigestと一致するかを確認します。さらに、契約・strategy・versionからsourceを再生成し、候補のsourceとbyte一致することを確認します。別の契約・別のstrategy・別の言語から生成した候補を、現在の契約の証拠として使えません。
- 生成先は未存在のdirectoryに限ります。
- 同じ契約・strategyからは、同じsourceと`sourceDigest`が得られます。

`template`と`dangerous`の生成器は同じ契約パラメータ（通貨、scale、整数桁）を使いますが、実装方式と安全性は異なります。生成器の由来はreceiptへ残しますが、生成AIのモデル・prompt・文脈はまだ記録しません。

## 別言語候補の実行

`python-template`はPython、`javascript-template`はJavaScript、`java-template`はJava、`wasm-template`はGo sourceからWebAssemblyの参照候補、`wasi-template`はGo sourceからWASI preview1の参照候補を生成します。候補manifestの`language`は`python`/`javascript`/`java`/`wasm`/`wasi`、sourceは`main.py`/`main.js`/`Main.java`/`main.go`です。

- Go候補は`go build`で実行ファイルを作り、`binaryDigest`を記録します。
- Python候補は`python3`または`python`、JavaScript候補は`node`でsourceを実行します。どちらも`binaryDigest`は空です。
- Java候補はsourceを2つの別directoryへcopyし、それぞれ`javac -d <classes> Main.java`でcompileして`Main.class`のdigestを比較します。一致した場合だけ合格し、`java -cp <classes> Main`で実行します。`binaryDigest`は`Main.class`のdigest、`reproducibility`は`path-independent-twice`です。
- WASM候補はsourceを2つの別directoryへcopyし、それぞれ`GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false`で`.wasm`を作ってdigestを比較します。一致した場合だけ合格し、`node <GOROOT>/lib/wasm/wasm_exec_node.js <candidate.wasm>`で実行します。`binaryDigest`はwasm binaryのdigest、`reproducibility`は`path-independent-twice`です。
- WASI候補はsourceを2つの別directoryへcopyし、それぞれ`GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false`で`.wasm`を作ってdigestを比較します。一致した場合だけ合格し、`node --no-warnings <embedded wasi_node.js> <candidate.wasm>`で実行します。`binaryDigest`はwasm binaryのdigest、`reproducibility`は`path-independent-twice`です。runnerはstdoutのflush前に終了して出力を切り捨てないよう、`process.exit`ではなく`exitCode`を使います。
- receiptの`runtime`へ、言語、起動方法、処理系のversion、利用可否を記録します。Javaは`javac`と`java`、WASMは`node`と`wasm_exec_node.js`、WASIは`node`の`node:wasi`が必要です。
- 処理系が見つからない場合は`runtime unavailable`として拒否し、PASSや空の結果へ潰しません。
- source拡張子が`language`と一致しない候補、未知の`language`を拒否します。
- 同じfixtureでGo候補とPython候補、Go候補とJavaScript候補、Go候補とJava候補、Go候補とWASM候補、Go候補とWASI候補の出力を比較する試験を持つ。これは同じ参照契約の範囲であり、すべての言語・Runtimeの同等性を証明しません。
- Java、WASM、WASIは、同じ環境でのsource path非依存build一致までを確認します。別machine・別toolchain・clean cache・実JVM/実WASM runtimeでの再現性は未検証です。JVM/WASM runtimeの版・依存解決・実Targetでの起動は別の境界です。
- WASIはNodeの`node:wasi`（preview1）を使う参照実行であり、Nodeのexperimental機能に依存します。wasmtime/browser/embedded runtime、実Targetでの起動は未対応です。

これらの参照は、別言語・別実行形式の候補を同じ選抜経路へ載せられることの確認であり、Python/JavaScript/Java/WASM製品実装の採用や、実Targetでの処理系固定を意味しません。

`SelectForTargetWithExecution`は、信頼済みの実行wrapperをexecutable/argvのprefixとして指定する参照APIです。選抜の全case実行へ適用し、wrapperの失敗を候補の失敗として扱います。ビルドと処理系の検出は対象外です。別runnerで候補コードを動かすlineage検証は、wrapper指定中は未対応として拒否します。prefixの存在は、隔離能力や実行権限の証明にはなりません。Target ProfileはLinux namespaceの利用可否を確認してから、このAPIへ接続します。

## long-running候補

`long-running-template`は、標準入力のnewline-delimited JSONを繰り返し読み、1 requestごとに1 JSONを標準出力へ返すGo候補を生成します。単発実行では1 requestを処理して終了し、Target Profileのlong-running probeでは同じprocessへ複数requestを送ります。

- 選抜のfixture実行は、これまでどおりcaseごとにprocessを起動します。
- `tei-target-profile`のlong-running profileは、この候補を1 processで起動し、全requestのresponseをfixtureと比較します。
- processが途中で終了した場合、response数が足りない場合、fixtureと異なる場合は失敗します。
- `python-long-running-template`、`javascript-long-running-template`、`java-long-running-template`、`wasm-long-running-template`、`wasi-long-running-template`、`csharp-long-running-template`は、同じ計算・拒否を各言語・実行形式のnewline-delimited JSON処理として生成します。既存の単発テンプレートは変更せず、別のtemplate digestで識別します。
- Target ProfileのprobeはGo・Python・JavaScript・Java・WASM・WASI候補を対象とします。WASMのlong-running/batchはLinux CIで検証し、WindowsのNode wasm_execは未対応です。WASIはNodeの`node:wasi`で実行します。処理系がなければ不合格とし、Go以外にはGoのメモリ上限が効かないことをreceiptへ記録します。

## Go候補のbuild evidence

Go候補のreceiptには`buildEvidence`を記録します。

- `toolchain`: `go version`の結果
- `goos`、`goarch`、`cgoEnabled`、`goflags`: build時の環境
- `sourceDigest`: buildしたsource
- `binaryDigest`: 得られた実行ファイル
- `reproducedDigest`: sourceを別directoryへcopyし、`-trimpath -buildvcs=false`でもう一度buildした実行ファイル
- `goSourceFiles`: Go・WASM・WASIの候補をビルドするために複製したGoファイルのパスと指紋の一覧。パス順で記録する。
- `buildInputDigest`: build command・宣言source・toolchain等を結合した指紋。Goファイルが複数ある場合は、従来の指紋と`goSourceFiles`のパス・指紋を`go-source-set/v1`として結合する。一ファイルの既存指紋は維持する。
- `reproducibility: path-independent-twice`

同じ候補を`go build -trimpath -buildvcs=false`で2回buildします。2回目はGo sourceを別の一時directoryへcopyしてbuildし、`binaryDigest`と`reproducedDigest`が一致する場合だけ合格します。一致しなければ`reproducibility: mismatch`として候補を拒否します。

これは同じ環境・同じtoolchainで、source pathに依存せず同じbinaryが得られることの確認です。別machine・別toolchain・clean cache・外部依存での再現性や、artifact store・署名を証明しません。`buildInputDigest`は、どのsourceとbuild環境から候補を得たかをreceipt内で結び付けるための参照値です。`binaryDigest`はGoの版・OS・build設定に依存します。

## メタ生成（深さ1）

生成器そのものを外部で生成し、その生成器が候補sourceを出す経路を、深さ1に限って扱います。

- 生成器は`-contract FILE`を受け取り、Go sourceを標準出力へ書きます。
- TEIは生成器をビルドし、1回だけ実行します。
- 候補manifestの`lineage`へ、深さ、生成器sourceの相対path・digest・originを記録します。
- 選抜は生成器を再ビルド・再実行し、候補sourceとのbyte一致を確認します。
- `depth`が1以外の場合は拒否します。生成器が別の生成器を生成する再帰は、このPoCの対象外です。
- `testdata/meta/generator.go`は固定fixtureで、実モデルが生成した生成器ではありません。

## 生成器registryとライフサイクル

`testdata/registry.json`（v0）は契約ごとに生成器のid・version・状態・source digestを記録します。`testdata/registry-lifecycle.json`（v1）は、置換と失効の理由まで記録します。

- `status: active`のentryだけを、そのidの現在の版として解決します。
- `status: superseded`は後継の版に置き換えられた版です。`supersedes`で後継元を示し、ちょうど1つの後継を持たなければなりません。
- `status: revoked`は使用してはならない版です。v1では`reason`を必須にします。
- 同じid・versionの重複、契約digestの不一致、source digestの不一致、置換先の欠落・二重の後継・循環を拒否します。
- `tei-generator-select -registry`を使うと、registryにない候補、失効した候補、置換済みの候補、versionやsource digestが一致しない候補を拒否します。

v1のregistryは意味の受理・権限・本番配備の許可ではありません。版の系列と現在のactive版をプロジェクト内で宣言するだけです。

### Go由来のビルド入力を指定する（v2の試作）

`tei.reference.generator-registry/v2` は、`language` が `go`・`wasm`・`wasi` のactive版に `goSourceFiles` を要求します。各行は `path`（候補内のGoファイル名）と `digest`（原文のSHA-256）を持ち、パス順に一度だけ列挙します。既存の `sourceDigest` は引き続き候補が宣言した主ファイルを指します。

登録時は、有効な Go・WASM・WASI の `goSourceFiles` に、宣言元の `sourceDigest` と一致する指紋が含まれることを確認します。候補を読むときは、候補マニフェストの宣言元のパスが、実際に選んだファイル集合に含まれることも確認します。 登録時は一覧の形を検査するだけで、実際の候補との適合までは保証しません。既存の選択規則では `main.go` がある候補はその1ファイルだけを選ぶため、`main.go` と補助Goファイルの両方を登録しても reconcile・選抜では不一致として拒否します。

v1 から v2 に移すときは、active 版に `language` を明示し、Go 由来の候補には照合したファイル一覧を登録します。置換済み・失効済みの版に言語もファイル一覧も記録されていない場合は、既存の版、状態、後継関係、理由をそのまま引き継げます。

`tei-generator-select -registry` は、ビルド用ディレクトリへ複製したファイルを登録内容と照合してからビルドします。`tei-generator-reconcile` は候補ディレクトリを読んで照合し、不一致を `stale-source` と報告します。候補の実行や適合試験は選抜で扱います。既存の v0・v1 は従来と同じ形式で読み取れます。

### 候補への影響確認

`tei-generator-reconcile`は、registryと候補directoryを比較し、候補が現在のactive版かを報告します。

```text
go run ./tools/reference-generator-selection/cmd/tei-generator-reconcile \
  -registry tools/reference-generator-selection/testdata/registry-lifecycle.json \
  -contract tools/reference-generator-selection/testdata/line-amount/contract.json \
  -candidates tools/reference-generator-selection/testdata/candidates
```

- `current`: active版とversion・source digestが一致する。
- `stale-version` / `stale-source` / `stale-contract`: 再生成または再選抜が必要。
- `superseded` / `revoked`: その版を使ってはならない。
- `unregistered`: registryにない候補。
- 登録済みのidに現在の候補がなければ、`generators`で不足を示す。

reconcileは候補をビルド・実行・選抜しません。再生成した候補も、固定fixtureでの選抜をやり直す必要があります。自動再生成・自動選抜・失効の承認は行いません。

## receipt

`tei-generator-select`は次を返します。

- 契約のid・version・status
- WorkspaceのSource Indexから求めた`workspaceRevision`
- fixtureのdigestと、契約・fixtureを合わせた`suiteVersion`
- 候補ごとの`language`、`sourceDigest`、`binaryDigest`、`runtime`、`buildEvidence`、`generator`・`generation`（あれば）、各caseの`got`/`want`、`passed`、`rejectReason`
- 各caseの`execution`（`exitCode`、stdout/stderrのdigest、`timedOut`）
- 合格した候補の`qualified`と、不合格の`rejected`
- `grantsRuntimeAuthority: false`、`provesRealProvider: false`

同じWorkspace・契約・fixture・候補sourceからは、同じ`sourceDigest`と結果が得られます。`buildEvidence`は同じ環境でsource pathを変えた反復build一致を記録しますが、別環境での再現性は未検証です。`execution`はstdout/stderrの内容そのものではなくdigestとexit stateだけを残し、時刻や実行者のidentityは含めません。

## 守っている境界

- 受理済みWorkspaceの属性・型を、契約の入力として実際に解決する。存在しない属性や型の不一致を拒否する。
- 期待値fixtureは候補より先に固定し、候補に合わせて書き換えない。
- 候補のsource digestを実byteで確認する。digest不一致の候補をビルドしない。
- `manifest.Source`を候補directory内の相対pathに限定し、絶対path・`..`・候補外へ解決するsymlinkを実行前に拒否する。
- Python/JavaScriptのscript候補は、各caseの実行前後でsource bytesのdigestを再確認し、変化した候補を拒否する。caseごとの`execution.sourceDigest`に実行直前のdigestを残す。
- 候補の出力を独立に比較する。候補が「合格」と自己申告しても採用しない。
- 危険な候補を、欠落・通貨・丸め・精度の負例で落とす。
- 生成AI候補のgeneration provenanceを、現在の契約digestへ束縛する。
- 候補の言語とsource拡張子を一致させ、処理系が無い場合は成功扱いにしない。
- 生成器の選択を、意味の受理・権限・本番配備へ接続しない。

## 未実装

- 特定ベンダーのAPI呼出し・認証・課金・モデル版管理。外部コマンドへ委ねており、TEI内には実装していません。
- `promptPath`・`contextPath`を省略した候補では、digestの形式だけを確認し、内容との対応は検証しません。
- 深さ2以上のメタ生成、失効に伴う自動再生成・自動選抜・失効の承認。
- Python/JavaScript/Java/WASM sourceを出力するメタ生成器のlineage検証。
- WindowsでのWASM long-running候補。
- Java以外のJVM言語、WASMの実Target等と、実Targetでの処理系固定・依存解決。C#は実Targetでの処理系固定が未実装。
- 実Provider・実Targetでの比較。
- 候補のartifact store、別machine・別toolchain・clean cacheでのbuild再現性（#943 / #1370 / #1104）。

## 丸め契約と固定生成器の対応範囲

契約の検証は`half-up`と`half-even`を区別して許容しますが、現在の固定strategyが生成できるのは`half-up`だけです。`half-even`を指定した生成は、source・manifest・出力directoryの公開前に明示的に拒否します。`Generate` / `GenerateVersion` / `GenerateAll`、来歴確認での再描画、`RenderForWorld`と設計bundleへの接続に共通の検査です。対応していない丸めを別の方式へ置き換えません。

これは固定生成器の制約であり、業務で`half-up`を採用する判断や、契約全体から`half-even`を禁止する変更ではありません。将来対応する場合は、正負のtie（1.005 / -1.005等）を既存D8の独立期待値と比較し、各生成言語・単発/常駐で確認します。通常の`half-up`のtemplate bytes・出力・digestは変更しません。

## 読込み済みWorldからの描画

`RenderForWorld`は、呼出元が一度読み込んだWorldと契約JSONのbyte列を受け取り、入力属性・型と出力型を照合してから、既存の固定strategyのsourceとcandidate manifestを返します。filesystemの出力、build・選抜・実行は行いません。契約の複合規則の受理やHostの実行許可を与えるAPIではありません。

[設計成果物bundle](../reference-design-output/README.md)では、文書とコード候補を同じWorldとsource revisionへ結び付けるために使います。manifestの対応は来歴であり、モデル全体の意味的な網羅や実行適合の証拠とは区別します。

## 文字列投影（reference-local）

契約に`projection`がある場合、`rounding`は不要です。`identity`は入力をそのまま、`normalize`は前後の空白を除いて投影します。比較結果は`state`と`text`を使い、`missing`・`empty`（`state=present`で空）・`unresolved`を区別します。既存のmoney契約は`projection`を持たず、従来どおり`rounding`が必要です。

## Validation契約とTransform Sourceによる生成（reference-local）

契約に`validation`（`id`・`kind`・`input`）がある場合、`rounding`と`projection`は置けず、入力は1つだけです。`validation.id`は読み込んだ受理済みWorldに存在し、kindと対象Attributeが契約の入力と一致する必要があります。AIが提案しただけの、またはWorldにないValidationは契約検証で拒否します。現在の生成対象は`positive`だけです。`output`は状態文字列を運ぶだけで、Validationの結果型を新しく決めるものではありません。

結果は既存の`Result{state, code}`を使い、`satisfied`・`not-satisfied`・`unevaluable`を区別します。`unevaluable`の`code`は`missing`・`null`・`type-mismatch`で、`validationeval.Evaluate`が`NotSatisfied`ではなくerrorを返す場面に対応します。既存のtext契約の`missing`・`unresolved`とは状態名が異なります。入力は`input`のkey（`quantity`）に10進文字列で渡し、JSON numberは意味が未確定のためfixtureに含めません。

`testdata/validation-positive/`で、次の4つを分けて確かめます。

- **Generator Source**: `generator/*.transform.json`。`deterministic-transform-v1`のTransform Sourceです。正しい`go-positive`と、`>= 0`・null/missingのsatisfied化・float64・type-mismatchのnot-satisfied化という4つの誤りを持つmutantがあります。
- **executing generator**: `transform.Evaluate`。受理済みValidation（`id`・`kind`・`attribute`と契約の入力key）を入力に、Goソース文字列を出力します。Sourceはkindが`positive`以外なら評価に失敗します。
- **Target artifact**: 評価結果のGoソース。`GenerateFromTransformSource`が`main.go`と`candidate.json`として書き、既存の`Select`が通常の候補と同じ手順で選抜します。
- **independent Expected**: `fixtures.json`。手で書いた期待値で、生成器・評価器・候補からは作りません。

Generator Sourceのdigestは、v0の候補では`Generation`の`promptDigest`に記録し、Sourceを`generator.transform.json`として同梱します。`Select`はTransformの評価器とプロファイル、契約、同梱Sourceと評価入力の指紋を照合し、同じWorkspaceから再評価したGoが候補のバイトと一致した後に、独立fixtureを実行します。候補を再評価だけで確認するときは`VerifyTransformCandidate`を使います。

**ロック付き生成の実証。** `TransformGeneratorOptions.LockedGenerator` に生成器のID・版とロックファイルのパスを渡す。`formatVersion: 4` のPlugin Lockが `generators` に生成器の `id`、`version`、`sourceDigest` を持つ。`sourceDigest` は `sha256:` と小文字64桁の16進数で表す。照合した同じSourceバイトを評価器へ渡し、ID・版・指紋が一致しなければ評価前に拒否する。 同じLockの `generationInputs` には、実際に原文を読んだ様式の `authoring` と、評価に使った契約の `target-contract` を置く。どちらも `kind`、`id`、`version`、`digest` を持つ。前者の指紋は `AuthoringLanguageBinding`（言語ID、契約版、実装IDの順のGo JSON表現）、後者は契約ファイルの実バイトを対象とする。いずれも照合に失敗すれば評価を始めない。

候補ディレクトリの `input-record.json` に生成器と解決済みの入力指定、評価Profile、同じWorkspace読取りで得た規則の原文位置と指紋を記録する。[Referenceの入力記録 v2 のJSON Schema](schema/transform-input-v2.schema.json)で形を確認できる。指紋が実際のファイルと一致するかは、生成時の照合とManifestで確認する。`codegen-manifest.json` は入力記録のバイトと生成した `main.go` を既存のManifest形式で結ぶ。生成器の固定にはPlugin Lockを使い、入力と出力のJSONはReferenceの付随記録として書く。ロック指定のない既存呼出しは従来どおり動く。確認には `go test -run ^TestLockedTransform ./tools/reference-generator-selection` を使う。

**既存ロックと生成先の扱い。** **CLI の `plugin-lock` は既存ロックを指定する `-plugin-lock` を受け付けません**（**引数検査で `INVALID_ARGUMENT: plugin-lock does not accept -plugin-lock`。ADR-0050 が「再発行するライブラリ関数があっても、この入口からは呼ばれません」と述べています**）。**CLI で既存のロックを更新する唯一の入口は、既定位置 `<workspace>/.tei/plugin-lock.json` を `-out` で名指す経路です**: `formatVersion 4` のロックは `generators`・`generationInputs` と未知の最上位の任意欄を保ったまま再発行され、`formatVersion 2`・`3` に生成指定が在る場合は `plugin lock format N cannot contain generation pins` で拒否され、既存ファイルは無変更で残ります（**実測**）。**ライブラリの `ReissueLock`・`ReissueLockScoped` は、`Sources` を渡さない場合に生成指定を持つロックを拒否します**（`plugin lock has N generator and M generation input pins that cannot be verified without their Sources`。**`GenerationPinSource` を実装する型は本番コードに無く、この経路はテスト専用です**）。Runtime の固定内容や環境範囲が変わる場合はエラーを返します。

生成結果は出力先と同じ親ディレクトリに一式を準備し、書込みが完了した時点で未使用のパスへ移す。選抜は予約接頭辞を持つ一時領域を候補一覧から除外する。書込みに失敗したときは出力先を作らず、既存の出力先があるときはそのまま残して終了する。稼働中の生成先を更新する場合は、利用側の参照まで含めた切替手順が必要になる。

**Go Targetのビルド。** `ObserveGoTarget` の結果をGoのJSON形式で符号化し、そのバイトの指紋を `generationInputs` の `go-target`（IDは `go`、版は観測したGo版）に固定する。`BuildLockedTransformTarget` は生成時と同じロック、入力記録、Manifest、`main.go` を照合してから、同じGo実行ファイルと対象OS・アーキテクチャで候補をビルドする。生成済みのGoやロックを変えれば止まる。戻り値はバイナリとその指紋、入力記録・Goソースの指紋、Go Targetの指定を持つ。この照合はGoドライバーとバイナリのビルド情報を対象とする。Goの内部ツールや標準ライブラリまで含む閉包と、配備後の実行は別に確認する。

証明していないこと:

- 実Target・実Hostでの実行。`Select`の合格はfixtureの範囲への適合であり、実行の権限を与えません（conformance ≠ execution authority）。
- `positive`以外のkind。`relation-unique`は契約の段階で拒否します。
- JSON numberの入力、`1/2`や指数表記を含む10進構文の定義。これらは意味が未確定で、fixtureにありません。
- Generator Sourceを書いたのがAIであることの確認や、そのSourceの受理。

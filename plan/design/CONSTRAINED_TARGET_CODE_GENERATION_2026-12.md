# 制約環境向けコード生成（C99）の適用方式

- **状態**: 実装・試験済み（2026-12-02、2026-12-06更新）。`internal/codegen/cemit` と `internal/codegen/withinexpectations`・`dateexpectations`・`presenceexpectations` が対象。実機・実RTOS・実MCUでの動作は**未実施**。
- **対象**: 組込み機器、IoTエッジ、RTOSタスク、ROS 2ノードの判定部、Arduino等の現場側で、受理済みの規則を実行する。
- **関連**: [実行先の現状調査](HOST_TARGET_SURVEY_2026-11.md)、[ADR-0043](../adr/0043-target-native-artifacts-without-tei-host.md)、[配備スペクトル #2019](https://github.com/hat47x/tei-platform/issues/2019)、[実行先バイナリ構成](RUNTIME_TARGET_BINARY_COMPOSITION_DESIGN.md)
- **正本**: 規則の意味は `*.tei.md` と `semantic.Validation` が正本である。この文書は意味を複製せず、C99での実現方式と検証の境界だけを定める。

## 1. なぜC99なのか

TEIの生成物はGo単一バイナリを基本とする。しかし組込み機器の多くはGoランタイムを載せられない。CはMCUのSDK、RTOSのAPI、ROS 2のC実装（rclc）、Arduinoのスケッチから直接呼べる共通の層であり、ここを第二の生成先にすると、意味を変えずに現場側へ判定を届けられる。

目的は「Cで書き直す」ことではない。**同じ受理済み規則から、実行形態だけを変えた二つの成果物を出す**ことである。規則の追加・変更は`*.tei.md`で一度だけ行い、GoとCの判定が同じ期待値に一致することを試験で固定する。

## 2. 何を同じに保つか

`goemit`（Go）と `cemit`（C）は、どちらも同じ `goemit.Rule` を入力にする。意味の層で固定するのは次の点である。

| 保つもの | Goでの表し方 | Cでの表し方 |
| --- | --- | --- |
| 三値の答え | `Result`（satisfied / not-satisfied / undecided） | `tei_result` の三値 |
| 判定できない理由 | `Undecided.Reason` | `tei_reason`（value-null / value-not-fetched / read-attempt-unknown） |
| 範囲の逆転 | エラー（`low > high`） | `TEI_REVERSED_BOUNDS` |
| Read Attemptの混在 | エラー | `TEI_MIXED_READ_ATTEMPTS` |
| NULLのゼロ読み替え | Operator宣言の`absent as zero` | 生成時に`%t`で埋め込む（宣言がある規則だけ） |
| 読取りの失敗 | reader の error | `TEI_READER_ERROR` / `TEI_INVALID_READING` |

**変えるもの**は表現だけである。十進数は `math/big.Rat` ではなく、生成時にスケールを固定した96ビット固定小数点になる。読み取りはインターフェースではなくコールバックになる。メモリは静的に確保し、ヒープも標準入出力も判定経路に置かない。

### 2.1 対応する規則種別

| 種別 | 意味 | Cでの表現 |
| --- | --- | --- |
| 正値規則 | 十進の属性が0より大きい | `tei_decimal` の符号と非零 |
| `self.number.within`（組込みOperator） | 値が下限と上限の閉区間にある。上限は`absent as zero`を宣言できる | 固定小数点の比較と3つの入力の束縛 |
| `not-after` | ある日付が別の日付より後でない。`if present`を宣言できる | `tei_date`（年月日）の辞書式比較 |
| `required-if` | ある属性の値の有無が別の属性によって要求される | `tei_presence_reading`（有無だけ）。値の変換をしない |

`not-after` は`std.date`の属性を2つ読む。日付は固定小数点ではなく年月日の整数比較であり、専用の型と解析器を持つ。**存在しない日（`2026-02-30`）は近い日へ動かさず拒否する。** 動かすと、著者が書いていない日の規則を判定してしまう。

**日付規則の未決定は「どの属性のせいか」を返す。** 十進の規則は理由だけで足りたが、日付は両側が欠けうるため、`value-null`だけでは開始日と終了日のどちらが止めたかをホストが区別できない。そこで日付の check は `about`（属性番号）も返す。

**`required-if` は値の型を問わない。** 規則が問うのは「値があるか」だけで、`required-if` の reader は十進でも日付でもない専用の型を持つ。値の変換は規則と無関係な理由で失敗しうるため、この規則には変換が要らない。

**`if present` は規則の宣言であり、真偽のフラグではない。** 同じ比較でも宣言が違えば別の規則として生成する。1つの規則に実行時のフラグを渡す形は採らない。

## 3. 固定小数点の決め方

- スケール `S` は生成時に一つ決める（既定19桁）。係数は符号付きではなく、96ビットの大きさと別の符号フラグで持つ。
- 文字列から数への変換は**厳密のみ**。`S` 桁を超える小数部は、余りがすべて0なら受理し、それ以外は `TEI_DECIMAL_INEXACT` で拒否する。96ビットに収まらない係数は `TEI_DECIMAL_OVERFLOW` で拒否する。丸めも飽和もしない。
- 比較は符号、上位32ビット、中位32ビット、下位32ビットの順で行う。除算・乗算・浮動小数点は判定に現れない。
- 規則の低定数がスケールで表せない場合は、生成時に `cemit/LOW_NOT_DECIMAL` と `cemit/SCALE_INVALID` を返し、成果物を一つも書かない。

**代償**: 表現できる範囲と精度が宣言したスケールに依存する。`2.5000000000000000001` のような値はスケール19で扱えるが、スケールを小さくすると `TEI_DECIMAL_INEXACT` になる。利用者はスケールを選ぶ責任を持つ。この代償を「丸めて通す」で隠さない。

### 3.1 freestanding でリンクできること

小型の組込みでは、C標準ライブラリもコンパイラ付属の実行時ライブラリも、呼べるとは限らない。そのため生成Cは、判定経路で次の三つを呼ばないことを機能的要件にする。

1. **`memset`**: struct全体への定数代入や複合リテラルの代入は、コンパイラが `memset` 呼出しへ置き換える。`tei_decimal_zero` と読み取り値の初期化は、フィールドを一つずつ書く。
2. **64ビット乗算の補助関数（`__aeabi_lmul` など）**: Cortex-M0には64ビット乗算命令がない。十進数の10倍は、32ビットのシフト・加算・桁上げだけで書く。
3. **浮動小数点**: 除算・乗算・比較とも整数演算だけで閉じる。

これらはCのコードを見ても分からない（コンパイラが決める）ため、クロスコンパイル後のオブジェクトの未定義シンボルとして検査する。

## 4. 生成するC API

生成物は `<prefix>_rules.h` と `<prefix>_rules.c` の二ファイルである。ヘッダは型、属性番号のマクロ、規則ごとの宣言を持つ。

```c
typedef struct { uint32_t hi, mid, lo; bool negative; } tei_decimal;
typedef enum { TEI_PRESENT, TEI_NULL, TEI_NOT_FETCHED } tei_value_state;
typedef struct {
    tei_value_state state;
    tei_decimal value;
    uint32_t attempt;
    bool attempt_known;
} tei_reading;
typedef enum { TEI_SATISFIED, TEI_NOT_SATISFIED, TEI_UNDECIDED } tei_result;
typedef enum {
    TEI_REASON_NONE, TEI_REASON_VALUE_NULL, TEI_REASON_VALUE_NOT_FETCHED,
    TEI_REASON_READ_ATTEMPT_UNKNOWN
} tei_reason;
typedef enum {
    TEI_OK, TEI_REVERSED_BOUNDS, TEI_MIXED_READ_ATTEMPTS, TEI_READER_ERROR,
    TEI_INVALID_READING, TEI_DECIMAL_INVALID, TEI_DECIMAL_INEXACT,
    TEI_DECIMAL_OVERFLOW, TEI_RANGE_INVALID
} tei_status;

typedef tei_status (*tei_read_fn)(void *context, uint32_t attribute, tei_reading *out);

/* 規則ごとに一つずつ、規則IDから機械的に導いた名前で生成する。 */
tei_result <prefix>_rules_<rule>_decision(tei_decimal value);  /* 正値規則のみ */
tei_status <prefix>_rules_<rule>_check(
    tei_read_fn read, void *context, tei_result *result, tei_reason *reason);
```

**読み取りの順序は意味の一部である。** withinの検査は値を先に読み、値が無ければ上限を読まずに未決定を返す。上限だけを読んだり、順序を入れ替えたりすると、取得範囲の意味が変わる。生成Cはこの順序をそのまま持ち、試験はコールバックが呼ばれた属性番号の列でそれを確かめる。

**Read Attemptは文字列ではなく不透明な `uint32_t`** で表す。同じ読取りから来た値は同じ番号を持ち、混ぜてはいけない値は異なる番号を持つ。番号の割り当ては呼び出し側（Host）の責任であり、規則の意味は「等しいか等しくないか」だけに依存する。

## 5. 何を機械的に確かめるか

Cの生成では、コメントの文面を根拠にしない。次の三つを構造から確かめる。

1. **Trace**: `record.TraceLine` がCシンボルと規則ID、ファイル、行範囲、役割（decision / check）を結ぶ。`Output.Trace` を `TraceLine.Validate()` に通し、生成テキストの実際の行と一致することを試験で固定する。
2. **Manifest**: `record.NewManifest` が `.h` と `.c` のSHA-256を記録する。試験はmanifestのダイジェストと生成内容のダイジェストが一致することを確かめる。
3. **ReadAttributes**: 生成したCの検査関数の本体を字句解析し、出現する属性マクロを順序付きで返す。positiveは `[value]`、withinは `[value, high]`（短絡時は `[value]` のみ）。コメントや文字列リテラル中の属性名は数えない。

## 6. 試験の構成

- **同一の期待値表**: 手書きの11ケース（`internal/codegen/withinexpectations`）をGo経路とC経路の両方が読む。C専用の期待値を追加しない。C側は結果・理由・状態コード・読取り列をGo側と同じ表から照合する。
- **コンパイラの探索**: Windowsでは `wsl.exe` 経由でUbuntu 22.04のgcc 11.4を使う。Linux/macOSではPATHの `gcc` か `cc` を使う。どれも無い場合は**コンパイル試験だけをskip**し、生成・診断・記録の試験は実行する。skipを合格として扱わない。
- **コンパイル条件**: `-std=c99 -ffreestanding -Wall -Wextra -Werror -pedantic`。警告は失敗にする。
- **receipt**: コンパイラのコマンド列と版、フラグ、生成ファイルのSHA-256、スケール、各ケースの結果を試験ログへ残す。ダイジェストはmanifestと生成内容の両方と照合する。
- **静的予算**: `-Os -fstack-usage` で、型の大きさ（`sizeof`）と規則ごとのスタック使用量を測る。上限は手書きの定数として置き、超えたら失敗にする。
- **Cortex-M0+ のクロスコンパイル**: `arm-none-eabi-gcc`（xPack 15.2.1）で `-mcpu=cortex-m0plus -mthumb -ffunction-sections` を付けてコンパイルし、未定義シンボルに `memset`・`malloc`・`printf`・`__aeabi_lmul`・除算補助関数が無いこと、`.text` と `.rodata` の合計が上限内であることを検査する。ツールチェーンは環境に無ければskipし、ダウンロードも自動化しない。
- **負例**: 逆転範囲、Read Attemptの混在、値のNULLと未取得、Attempt不明、不正な状態、readerの失敗、スケール超過、96ビット超過、文法違反（`007`・`+1`・指数・空白）、規則IDの衝突、接頭辞の不正、未対応の規則種別、非十進属性。

2026-12-02の実行結果（Windows、WSL Ubuntu 22.04、gcc 11.4、スケール19）: 11ケースすべてがGo経路と一致し、正値規則10ケース、負例15ケース、語彙の境界ケースも一致した。C検証は31.6秒で完了した。

2026-12-03の測定（xPack arm-none-eabi-gcc 15.2.1、`-Os -mcpu=cortex-m0plus -mthumb`、スケール19、正値規則1つとwithin規則2つ）:

| 項目 | 値 |
| --- | --- |
| `sizeof(tei_decimal)` | 16 バイト |
| `sizeof(tei_reading)` | 28 バイト |
| `.text` 合計 | 1108 バイト |
| `.rodata` 合計 | 16 バイト |
| 未定義シンボル | なし（`memset`・`malloc`・`printf`・`__aeabi_lmul` を含まない） |
| スタック（ホストgcc、`-fstack-usage`） | within rule 168 バイト、正値 rule 56 バイト、十進変換 128 バイト |

これらは**クロスコンパイルしたオブジェクトの静的な値**であり、実機での実行時間・消費電力・スタックの実測ではない。

### 6.1 対象命令列をエミュレータで実行する

ホストgccでの実行と、Cortex-M0+オブジェクトの静的計測の間には隙間がある。**対象向けにコンパイルされた命令列が、実際に同じ答えを出すか**を確かめていなかった。これを埋める試験を足した。

- 生成C・アダプタ・試験用ドライバを `arm-none-eabi-gcc`（`-mcpu=cortex-m0plus -mthumb -Os`）でコンパイルし、`arm-none-eabi-ld` でリンカスクリプトに従ってリンクし、**Unicorn** 上のエミュレートしたCortex-Mで実行する。
- ドライバは入力表だけを持ち、結果を固定RAM領域へ書いてマジックワードを立てる。**期待値はGoの試験側に手書きする。** ドライバが自分で期待を計算すると、自分と一致して通る試験になる。
- 照合するのは結果・理由・状態・**読ばれた属性番号の列**である。読取り順は規則の意味の一部であり、対象命令列でも同じ順序で読まれることを確かめる。
- 24ケース: 手書き11ケース、正値7ケース、固定小数点の表現境界3ケース、範囲と桁上げの境界3ケース。
- **日付経路とrequired-if経路も同じ形で行った。** 日付13ケース、required-if 9ケースを、それぞれ別のドライバでエミュレートした。結果・理由・対象属性が一致する。
- `python` と `unicorn` はGoのビルド依存ではない。無い環境ではスクリプトが77を返し、試験はskipする。**導入は試験から行わない。**

2026-12-03の実行結果: 全24ケースが期待と一致した（対象gcc 15.2.1、Cortex-M0+）。

**これでも実機の動作ではない。** 起動コード・ベクタテーブル・メモリマップトI/O・RTOSを持たない最小イメージを実行しただけであり、時間・消費電力・割込みは測っていない。ボードが実時間で動作することの根拠にはならない。

## 7. 実装の構成

| 場所 | 役割 |
| --- | --- |
| `internal/codegen/goemit/within.go` の `Rule.ResolveWithin` | C側が同じ解決結果を受け取るための小さな公開口。二重解決を作らない |
| `internal/codegen/withinexpectations/table.go` | 手書きの11ケース。Go経路とC経路の共通入力 |
| `internal/codegen/dateexpectations/table.go` | not-afterの手書き13ケース。評価器とC経路の共通入力 |
| `internal/codegen/presenceexpectations/table.go` | required-ifの手書き9ケース。評価器とC経路の共通入力 |
| `internal/codegen/cemit/emit.go` | 入力検証、規則の選択、属性番号の割り当て、診断 |
| `internal/codegen/cemit/source.go` | Cのヘッダ・本体の組み立てとTraceの行範囲 |
| `internal/codegen/cemit/internal/stdpart/*.c/.h` | 生成物へそのまま複写する標準部品（十進、読取り、within、日付、not-after） |
| `internal/codegen/cemit/testdata/harness.c` | 十進規則の試験用Cドライバ。stdioを使ってよいが、生成物には含めない |
| `internal/codegen/cemit/testdata/date_harness.c` | 日付規則の試験用Cドライバ。同じく生成物には含めない |
| `internal/codegen/cemit/budget_test.go` | `sizeof` と `-fstack-usage` による静的予算の測定 |
| `internal/codegen/cemit/arm_test.go` | Cortex-M0+ へのクロスコンパイルと未定義シンボル・コード量の検査 |
| `internal/codegen/constrainedadapter/internal/stdpart/adapter.c/.h` | ホストのメッセージを生成規則の読取りへつなぐCアダプタ。Goパッケージ直下に`.c`を置くとcgo扱いになり`go vet`と脆弱性検査が通らないため、Goのツールが無視するディレクトリに置き`go:embed`で取り込む |
| `internal/codegen/constrainedadapter/internal/ros2/ros2_rule_adapter.c/.h` | ROS 2のノードから生成規則を呼ぶ契約とコールバック。判断そのものなのでROS 2に依存しない |
| `internal/codegen/constrainedadapter/internal/ros2/ros2_rule_node.c` | rclcを触る部分。購読を作り、コールバックと規則の状態をexecutorへ渡す |
| `internal/codegen/constrainedadapter/internal/ros2/stub/` | rclcの宣言のスタブ。試験用であり、上流のヘッダから写了もの |
| `internal/codegen/constrainedadapter/cortex_m_test.go` | 対象向け命令列をエミュレータで実行し、手書きの期待と照合する |
| `internal/codegen/constrainedadapter/testdata/cortex_m_driver.c` | エミュレータ用ドライバ。入力表だけを持ち、期待値を持たない |
| `internal/codegen/constrainedadapter/testdata/run_on_cortex_m.py` | Unicorn でリンク済みイメージを実行する試験補助 |

## 8. この方式が主張しないこと

- 実機・実RTOS・実MCU・実Arduinoで動いたこと。試験はWSLのgccでネイティブに実行し、Cortex-M0+向けにはコンパイルと静的計測を行っただけである。生成物を実機へ書き込んで動かしてはいない。
- リアルタイム性、消費電力、実機でのメモリ使用量の測定。固定メモリで書け、静的なコード量とスタック量が上限内であることを示したに留まる。
- ROS 2ノードやArduinoスケッチとの結合。APIの形が呼び出せることを示したが、`rclc` や `Arduino.h` との統合試験は行っていない。
- Go経路との完全な同値。比較したのは手書きの11ケース（within）、正値規則10ケース、日付13ケースであり、任意の規則・値に対する同値は証明していない。
- すべての規則種別のC生成。C生成があるのは、正値規則、組込み`tei.number.within`、`not-after`、`required-if`、`relation-unique`、`no-overlap`、`non-negative`の七種別である。
- 数値（`std.integer`・`std.decimal`・`std.money`）と`std.date`以外の型の値の判定（`relation-unique`の鍵と`required-if`の有無の判定は型を問わない）、外部Provider呼び出し。
- Go経路との完全な同値。比較したのは手書きの11ケースと正値規則10ケースであり、任意の規則・値に対する同値は証明していない。

## 9. ホストとの結合（アダプタ）

生成したCの規則は`tei_read_fn`で属性番号を要求する。一方、ROS 2のコールバック、PLCの周期処理、Arduinoの`loop()`は、値を自前のメッセージやスケッチ変数で持っている。この間を埋める参照実装を`internal/codegen/constrainedadapter`に置いた。

- ホストは`tei_adapter_field`を数個並べたレコードを渡す。属性番号・十進文字列・状態（present / null / not-fetched）・read attemptを書く。
- アダプタが値を変換し、規則の読み取りに答える。結果は三値・理由・状態・**読ばれた属性番号の順序**で返る。
- **変換は判定の前に全フィールド行う。** 遅延変換にすると、値で短絡する規則が上限値を読まないため、表現できない上限値の誤りが見えなくなる。この性質は負例の試験で固定した。
- Read Attemptは`uint32_t`の不透明値とし、番号の割り当てはホストの責任にした。規則は等値関係だけを使う。
- ホストが渡さなかった属性は`TEI_NOT_FETCHED`として扱う。「読んでいない」と「空だった」は規則にとって別の答えであり、アダプタが推測で埋めない。

試験は、生成Cとアダプタを同じプログラムにコンパイルし、**Go経路・C経路と同じ手書き11ケース**をアダプタ経由で実行して、結果・理由・状態・読取り列を照合する。アダプタ専用の期待値は作らない。

**ROS 2・Arduinoとの結合が未実施であることは変わらない。** アダプタはホストが書くべき部分を一般的な形にしただけで、`rclc`や`Arduino.h`との統合試験は行っていない。

### 9.1 C++ホスト（Arduinoスケッチ）から使う

ArduinoのスケッチはC++である。生成ヘッダとアダプタのヘッダはCの宣言なので、そのままではC++のコンパイラがマングルされた別名を探し、リンクできない。**この不具合は、スケッチ形の試験を書いたときに実際にリンクエラーとして現れた。**

両ヘッダに `#ifdef __cplusplus extern "C" { ... }` のガードを入れて直した。試験は次を確かめる。

- 生成CとアダプタをC99で、スケッチと `main` をC++17で別々にコンパイルし、リンクして実行する（実際のスケッチのビルドと同じ分け方）。
- スケッチは固定長バッファに値を受け取り、`tei_decimal_from_text` で変換し、`tei_adapter_evaluate_decision` で判定する。ヒープ確保もコアの文字列型も使わない。
- Arduinoコアはシムで置き換えている。**実Arduinoコアでのビルドは未実施**であり、`<Arduino.h>` を使うスケッチが通ることの根拠にはならない。

**実Arduinoコアでのビルドは別途確かめた。** `arduino-cli compile --fqbn arduino:avr:uno`で、Arduino AVRコア 1.8.8 とそのツールチェーン（avr-gcc 7.3.0）で、スケッチと生成規則を一緒にビルドし、プログラム画像（`.hex`）が生成されることを確認した。生成規則はスケッチと同じソースディレクトリに置かれ、同じビルドに入る。

ここで**シムの試験では出ない不具合**が一つ見つかった。スケッチはC++で、宣言に `extern "C"` が無く定義には有ったため、コンパイラは二つの関数だと判断してリンクに失敗した。宣言と定義の両方に `extern "C"` を置いて直した。C++のコンパイラと `g++` は同じ規則で動かないためで、実コアでビルドする価値はここにある。

**未実施**: 実機への書き込みと動作。他コア（ESP32など）でのビルド。実時間・消費電力・スタックの実測。

### 9.2 ROS 2ホスト（rclc）から使う

ROS 2のノードは、購読したメッセージから規則を呼ぶ。参照実装を`internal/codegen/constrainedadapter/internal/ros2`に置いた。

**責務を三つに分ける。** ノードはメッセージ型・QoS・トピック名・違反の意味を持ち、TEIは規則と三値と理由を持ち、アダプタはメッセージと規則をつなぐ。判断そのものはROS 2を知らずに済むので、**rclcを触るのはノード部分だけ**にした。この分離のおかげで、ROS 2が入っていない環境でも規則がどう答えるかを試験できる。

**rclcのAPIは記憶ではなく上流のヘッダから書いた。** [ros2/rclc](https://github.com/ros2/rclc) の branch rolling の `rclc/subscription.h`、`rclc/executor.h`、`rclc/executor_handle.h` を使う面は三つで、`rclc_subscription_callback_with_context_t` は `void (*)(const void *, void *)` である。

**一つのメッセージは一つの読み取りである。** ノードは受け取ったメッセージごとにattempt番号を増やし、そのメッセージのすべての属性に同じ番号を渡す。属性ごとにattemptを与えると、比べる規則はすべてのメッセージで「混在」と判断して何も答えない。

この性質はROS 2経路に固有である。共有表には「attempt不明」と「attemptが混在」という二件があるが、購読はどちらも起こせない（一つのメッセージが一つの読み取りなので、attemptは常に知られ、常に同じ）。ROS 2経路の試験はこの二件を**理由ごと外しており**、外した理由はコードに残している。

**浮動小数点は渡さない。** ROS 2のメッセージは多くの場合 `float64` を運ぶが、二進浮動小数点から十進への変換は丸めの判断を含む。アダプタはテキストをそのまま渡す形にしてあり、`float64` を使う場合は変換と丸めの判断はノード側の責任になる。生成規則は表現できない値を `TEI_DECIMAL_INEXACT` で拒否するので、規則の背後で丸めは起きない。

**未実施**: 実ROS 2のインストールへのコンパイルと、DDS上での通信。`internal/ros2/stub/` にrclcの宣言を写した物を使ってコンパイルしているが、これは上流のヘッダの形の話であって、実ビルドや通信の証拠ではない。

**日付規則の配信と、複数規則のノード実装も済んだ。** not-after の生成検査は `tei_date_read_fn`（日付のreader）を取り、汎用 `tei_check_fn` には合わないため、**date wrapper**（`ros2_date_adapter`）がメッセージの日付テキストを日付読み取りに適応させる（#7961）。wrapperは「一つのノードが一つの日付規則を運ぶ」大きさで、**複数の日付規則を運ぶノードは規則ごとにwrapperを一つ作る**——この形を実証する試験も済んだ（#7989）：出荷の移動日規則とその `if present` の兄弟を同じメッセージフィールドの上に並べ、**counted-on が無い記録で二規則が異なる答えを返す**（strict は未決定、lenient は満たす）ことを確かめた。実装中に評価器が正本であることを改めて示した：`if present` が満たすのは compared が `TEI_NULL` のときだけであり、**未読は「値がない」と知られない**ので未読の記録では両規則とも未決定になる（最初に書いた期待値の誤りをノードの答えが捕まえた）。

出荷Workspaceの規則をROS 2ノード経由で判定する試験も済んだ: shop-catalog の non-negative（#7915）と stock-ledger の on-hand（#7932）。いずれもrclcスタブでのコンパイル・実行であり、実配信の証拠ではない。

**混在束縛（readerの形が違う二規則）の両購読も済んだ**（#8180）: stock-ledger の on_hand_non_negative（十進のreader・汎用 `tei_check_fn`）と moved_on_not_after_counted_on（日付のreader・date wrapper）を、**両方とも `tei_ros2_subscribe` で購読したノード**で判定した。readerの形が違う規則は、購読のコールバックがそれぞれの翻訳を担う——十進側はスタブ経由で `tei_adapter_evaluate` が走り、日付側はdate wrapperを経由して検査を直接呼ぶ。これには **rclcスタブの拡張**（最後の購読だけでなく購読の配列を覚える）が要った。実装中にdate wrapperが厳密なYYYY-MM-DD以外を拒否することも確認した: 日数字のような短いテキストは `TEI_DATE_INVALID` になり、規則は答えない。

**required-if の配信も済んだ**（#8327）: required-if の検査は `tei_presence_read_fn`（**三つ目のreader形**）を取るため、**presence wrapper**（`ros2_presence_adapter`）がメッセージの二つのフィールドを在り方の読み取りに適応させる。在り方の読み取りは値を運ばないため、**変換が失敗することはない**——すべての答えは `TEI_OK` に状態を伴うだけ（date wrapperの変換失敗 `TEI_INVALID_READING` との本質的な違い）。共有のpresence表9ケースをノード経由で照合し、未決定の理由が**about で引き金か required かを正しく名指す**ことも確かめた。束縛は合成であり、required-if を運ぶ出荷Workspaceはまだ無い。

**関係規則（relation-unique・no-overlap）の配信も済んだ**（#8650）。関係規則の検査は `tei_unique_relation_read_fn` / `tei_overlap_read_fn`（行を一つずつ渡し、最後に coverage を返すreader）を取る。値規則の配信は「一つのメッセージが一つの完全な読み取り」に立っていたが、**関係は複数のメッセージに跨る**ため、**relation wrapper** が別の部品として入る。**規則の種類ごとに分けた二つのwrapper**（`ros2_overlap_adapter` と `ros2_unique_adapter`）である——単一の種類だけを運ぶ束縛は相手の種類のreader型を宣言しないため、一つにまとめたヘッダは単一種類の束縛に対してコンパイルできない（出荷例 rental-fleet を ESP32 へ通したときに実際に踏んだ）。三つの決定をwrapperの冒頭に書いた:

1. **ノードが関係の完結を決める。** 購読は「この先に行があるか」を知らないので、ノードが `tei_ros2_relation_mark(complete)` で伝え、wrapper は**伝えられた coverage だけを報告する**。不完全な関係は標準部品が `relation-partially-read` の未決定へ落とす。
2. **ノードが日番号を供給する。** no-overlap 標準部品は暦のテキストではなく day index（エポックからの日数、共有期待表と同じ約束）で動く。メッセージ自身の時刻表現からその index への変換は、メッセージの中身を知っているノードの仕事であり、wrapper は解析しない——**暦の規則の二つ目の正本を持たない**。
3. **wrapper は鍵の状態を持たない。** relation-unique の鍵は行のテキストそのもので、見た鍵を覚えるのは検査の仕事。

rclcスタブで13ケースを照合した: 日を共有しない2期間→satisfied・**1日を共有→not-satisfied**・開始日が無い→`value-null`・未読→`value-not-fetched`・**完結未伝達→`relation-partially-read`**、異なる鍵→satisfied・**同一鍵→not-satisfied**・未読の鍵が他行と並ぶ→`relation-key-not-fetched`・NULL の鍵2つ→`relation-key-null`・完結未伝達→`relation-partially-read`、**宣言上限を超える33行目→`TEI_RANGE_INVALID` で拒否**。**グループ値の運搬も足した**（#8681）: 行は常に group 値を運び、規則が `for each` を宣言していなければ標準部品が無視する——この設計で一つのノードが grouped・ungrouped 両方の no-overlap を運べる。17ケースで照合し、**別々の人が日を共有→satisfied・同じ人が日を共有→not-satisfied・群値を読んでいない→`relation-key-not-fetched`（about は群の属性）**を確かめた。

**required-if を運ぶ出荷例も足した**（#8659）: `examples/dispatch-reasons`（出荷デスク）は `Data` 一つと required-if 規則一本だけの最小の作業領域で、`validate` が ok（例の表の期待と評価器の答えが一致）。**引き金を真偽値の旗ではなく在り方（日付の有無）で書く**という著者の判断を README に記した（旗を引き金にすると `false` も「値がある」ので、保留していない出荷にも理由を要求してしまう）。この出荷例は `PrepareC`→C生成→Cortex-M0+の命令列まで、例の表の4行どおりに答える。**同じ出荷例の束縛は、Arduino AVRコアとESP32コア（Xtensa）でもプログラムイメージまでビルドでき、ROS 2ノード（rclcスタブ、presence wrapper経由）でも例の表の4行どおりに答える**（#8669）——出荷例が四つの経路すべてを通った最初の例である。**関係規則を運ぶ出荷例も足した**（#8688）: `examples/rental-fleet`（同じ車の予約が日を共有しない）は no-overlap を `for each <車>` で束ね、manifestの`overlapMaxRows: 8`が**関係の行を覚える固定配列の長さ**になった（既定32ではなく8）。**`for each` を落とすと別々の車の予約まで重なりとして扱われる**ことを実装中に観測し、規則の「業務の単位」を書く箇所としてREADMEに残した。この出荷例はC生成とCortex-M0+で四つの場面（別々の車が日を共有→satisfied・同じ車が一日共有→not-satisfied・同じ車が接する→satisfied・開始日が未読→`value-not-fetched`）どおりに答える。

## 10. 次に確かめること

1. **実機での特性**: Cortex-M0+向けのクロスコンパイル・静的計測・エミュレータ実行は、**六つの経路すべて**（十進・日付・required-if・relation-unique・no-overlap・non-negative）で済んだ。残るのは実機でのスタック実測、判定1回の実行時間・消費電力、割込みとの相互作用である。エミュレータの実行は「対象命令列が正しい答えを出す」ことまでを示し、「実時間で間に合う」ことの根拠にはならない。
2. **規則種別は出荷するすべてが揃った**: positive・within・not-after・required-if・relation-unique（#7423）・no-overlap（#7488）・non-negative（#7731）の七種別がCに落ち、共有期待値表（計79ケース）でGo経路とC経路が同じ答えを返す。六つの経路がCortex-M0+のエミュレータでも同じ共有表を満たす（non-negative は #7810）。
   - `relation-unique` の設計問いへの答え：**重複検出の記憶域**は生成時に宣言した上限（`TEI_UNIQUE_MAX_KEYS`、#7519で生成時宣言に対応）の固定配列で見た鍵を覚え、上限超過は `TEI_RANGE_INVALID` で拒否する。**関係の読み取り契約**はコールバックが鍵を行ごとに渡し、最後に coverage（全行を読んだか）を返す。一度の読み取りで足りる。実装中に「関係を二度読んで比較する」設計（メモリ不要のO(n²)）を最初書いたが、共有表の照合で「関係の読み取りは二度走らない」という意味の不一致が明らかになり、鍵を覚える設計へ直した。**共有表が設計の誤りを実際に捕まえた。**
   - `no-overlap` の設計問いへの答え：**三値論理**はKleene三値をCの列挙で持ち、一つの確定した反例で決まり、両側が確定して初めて確定する。**記憶域**は生成時に宣言した上限（`TEI_OVERLAP_MAX_ROWS`）の固定配列で行を覚える。判定は全行ペアの比較を要するため、すべての行を一度に保持する必要がある。**GroupBy**は同じグループの行だけを比べ、グループ値の状態が不明のときはペアの判定が不明のまま残る。エミュレータ試験では、共有表が四つの規則の形を混ぜるため、ドライバは生成検査ではなく標準部品を直接呼んでケースごとのフラグを渡した（#7591）。
   - 関係規則のエミュレータ実行で二度捕まった教訓：**freestandingリンクは `memcmp` を持たない**。鍵比較・グループ比較ともループで書く形に置き換え、判定経路からライブラリ依存を除去した（#6775 の memset の教訓と同じ形）。
3. **実ROS 2のインストールへのビルド**: ROS 2のノード形（rclcの購読とコールバック）は参照実装と試験まである。rclcの宣言は上流のヘッダから写了もので、**実ROS 2へのビルドとDDS上での通信**はまだである。
4. **実機への書き込みと他コアでのビルド**: Arduino AVRコアでのビルドは済んだ。**両出荷例の束縛もAVRで通る**（#7874・#8210）: stock-ledger の三規則（non-negative×2・not-after、十進と日付のreaderの混在）と shop-catalog の三規則（quantity_positive・price_non_negative・stock_non_negative、**整数と十進の根の混在**）を載せたスケッチが arduino-cli compile でプログラムイメージまで生成される（shop-catalog は736バイト/32256バイトのフラッシュ、9バイト/2048バイトのRAM）。 shop-catalog の三規則はエミュレータで六レコードを実行済み（#7832の二規則に positive を足したのが #8271）——**positive の数量0は満たされない**（non-negativeの0は満たす）という二種別の差が、エミュレータの命令列でも出荷例の文書どおりに現れる。stock-ledger の三規則はエミュレータで五レコードを実行済み（#7852）——**両出荷例が、CLIからの生成・公開・コンパイル・AVRビルド・エミュレータ実行までの全経路を通る。**
   **ESP32コアでも両出荷例の束縛が通る**（#8358）: 同じ束縛を載せたスケッチが `--fqbn esp32:esp32:esp32`（esp32:esp32 3.3.12）でコンパイルされ、プログラムイメージ（`<sketch>.ino.bin`、bootloader・パーティション画像と併せて）まで生成される。実測は **stock-ledger 255060バイト/1310720バイト（19%）のフラッシュ、22100バイト/327680バイト（6%）のRAM**、shop-catalog 255228バイト（19%）。ESP32ツールチェイン（Xtensa）はAVRと別のgccであり、**freestandingのC99束縛が二つのアーキテクチャでリンクする**ことの証拠になった。 ここから先は出荷例で確かめられない：実機への書き込みと動作、そして実時間・消費電力・スタックの実測である。
5. **生成の入口は足した**: `tools/reference-rule-c-generator` が生成入力のJSONからC99を出し、受領に trace・bindings・attributes を書く（#7279）。WorkspaceのLoadから入力を組み立てる `PrepareC` も足した（#7330）。**両者をつなぐ試験も済んだ**（#7364）：PrepareCが組み立てた入力を、生成器を別プロセスとして起動して読ませ、ディスク上のファイルがプロセス内のemitと一致することを確かめた。関係規則の記憶域上限も生成時に宣言できる（#7519）。**Workspaceのmanifestからの上限指定も済んだ**（#7660）：manifestの `limits:` 節（`uniqueMaxKeys:`・`overlapMaxRows:`）をLoadが読み、`PrepareC` が `cemit.Input` の上限として渡す。制約対象のRAMに合わせた上限は、生成器の呼び出し側ではなくWorkspaceの著者が知っていることが多い。no-overlap 規則は legacy の `.tei` 面では宣言できないため、rule authoring（`not overlapping per ...`）からのみ受ける。生成器にはWorkspaceを直接渡す `-workspace` フラグもある。**`tei target -target c` も済んだ**（#7710）：`targetgen.GenerateC`（#7689）をCLIに配線し、Go経路と同じ公開手続き（入力記録・codegen-manifest・前回からの差分）でC束縛を公開する。`-target c` は `-build` を実装せず、対象のツールチェインでのコンパイルは呼び出し側の手続きであることを boundary が告げる。Workspaceから動くCまでの入口は、これですべて揃った。

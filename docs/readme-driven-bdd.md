# README駆動BDD：約束・具体例・独立Expected・実装・試験を一つの節に結び付ける

状態：提案し、`tools/readme-bdd` と十一の文書（READMEと入口文書）で実装した垂直切片。意味受理・実行許可を得たことを示す文書ではない。

## 1. 目的

READMEに書いた**振る舞いの約束**を、読める例のまま実行可能にする。設計文書の説明、業務上の制約、具体例、独立Expected、実装、試験を別々に管理すると、次のずれが起きる。

- 文書の例が古くなっても、誰も落ちない。
- 実装を動かした出力を期待へ写し、実装の誤りが期待にも伝播する。
- 「試験が緑」と「READMEが約束した振る舞いが一致した」が別の場所にあり、対応を追えない。
- 生成AIが直すべき場所を、失敗した試験の名前からREADMEの制約へ戻せない。

README駆動BDDは、**一つのREADMEの節**に制約の表と実行可能な例を置き、検証ツールがその例を実行して独立Expectedと照合する。失敗したときは、どの制約・どの例・期待と実測のどこが違うかを機械可読で返す。生成AIはその結果を読み、実装かREADMEの記述を直して再実行する。**期待値を実測から自動更新しない。**

## 2. 一体化する六つ

| 要素 | 置き場所 | 役割 |
| --- | --- | --- |
| 設計文書 | `docs/`・`plan/design/` | なぜその振る舞いが必要か、対象外は何か |
| 業務上の制約 | READMEの`制約ID`表 | 利用者に約束する条件。例が一つも無い制約は検証ツールが拒否する |
| 具体例 | READMEの`tei-readme-bdd`ブロック | 実行するargv・cwd・期待する観測 |
| 独立Expected | 同じブロックの`expect` | 実装を動かす前にREADMEへ書いた値。実測からコピーしない |
| 実装 | リポジトリのコード | 例が指すコマンドの実体 |
| 試験 | `go test`・CIのhealth確認 | 全例のPASSと、期待を実測へ書き換えた場合のFAILを固定する |

例は**人が読めるMarkdown**に置く。JSONブロックは機械可読な部分だけを持ち、制約の理由は表と散文に書く。設計文書はこの節へリンクし、節は設計文書の対象外・権限境界を再定義しない。

## 3. READMEに置く形

`## 振る舞い仕様（README駆動BDD）` という見出しを一つ置く。その中に、三列の制約表と、`tei-readme-bdd` フェンスを並べる。

節はREADMEに限らない。振る舞いを説明するMarkdown（入口文書など）にも同じ形で置ける。`-discover` はリポジトリ内の探索対象Markdownからこの見出しを探す。

````markdown
## 振る舞い仕様（README駆動BDD）

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| C1 | 成功したときだけ `ok` を出す | 実装から独立した終了コードと出力の契約 |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "C1-normal",
  "constraint": "C1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/example"],
  "timeoutSeconds": 120,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "ok"
  }
}
```
````

`kind` は `normal`・`boundary`・`error` のいずれかである。`cwd` はリポジトリのルートからの相対パスで、リポジトリの外へ出られない。ツールがリポジトリのルートを決めるため、READMEの置き場所に依存せず例を書ける。`argv` はシェルを介さずに実行し、実行ファイルは `go`・`node`・`python`・`python3` に限る。これはサンドボックスではない。**リポジトリにコミットされたREADMEは、workflowファイルと同じく信頼された入力として扱う。**

### 期待できる観測

| 欄 | 意味 |
| --- | --- |
| `exitCode` | 終了コードの完全一致。`exitNonZero: true` とは排他 |
| `exitNonZero` | 正常に終了して正の終了コードを返すこと。終了コードを得られない異常終了はERRORとする |
| `stdoutJSONSubset` | stdout全体をJSONとして読み、示した欄がすべて一致すること。**列挙していない欄は契約に含めない**。数値は十進数として正確に比較する |
| `stdoutJSONArrayContains` | `path` の配列に、`match` の部分一致を満たす要素が**一つ以上**あること。配列の件数・順序を契約に含めない。業務例の一覧（操作・接続・Data連携）から特定の一件を名指す |
| `stdoutContains` / `stdoutNotContains` | 文字列の存在・不在。否定形は `stdoutNotContains` で書く |
| `stdoutEndsWith` | 末尾の空白を除いた文字列の末尾一致 |
| `stdoutEmpty` | stdoutが空であること。「成功を意味する語を出していない」を直接固定する |
| `stderrContains` | stderrの文字列存在 |

`stdoutJSONSubset` のJSON数値は、期待と実測を浮動小数点へ丸めず、正確な十進数の値として比較する。`1`、`1.000`、`1e0` は同値だが、数値の `1` と文字列の `"1"` は異なる。正確に変換できない場合は不一致とする。配列の要素数と順序も照合する。

`stdoutJSONArrayContains` は、配列全体を固定できない業務例のための選択である。`path` はオブジェクトのキーを `.` で並べた配列への道であり、配列索引・ワイルドカードは書かない。`match` は要素の部分一致で、列挙しない欄は契約に含めない。ただし `match` の中の配列は、要素数と順序まで一致させる（効果規則の一覧など、件数が意味を持つ場合に件数の欠落を隠さないため）。一件も一致しない場合は、最も近い要素の差分を返す。

少なくとも一つの出力期待（`stdoutJSONSubset`・`stdoutJSONArrayContains`・`stdoutContains`・`stdoutNotContains`・`stdoutEndsWith`・`stdoutEmpty`・`stderrContains`）を必須にし、終了コードだけの例を拒否する。`exitCode` か `exitNonZero` のどちらかも必須にする。

## 4. 検証ツールの約束

`tools/readme-bdd` は次を満たす。

1. **読み取り専用。** READMEを書き換えない。期待を実測から更新するフラグを持たない。
2. **fail-closed。** READMEが読めない、節が無い、例が0件、JSONが壊れている、`caseId`が重複、制約IDが表に無い、制約に例が無い、`cwd`がリポジトリ外、実行ファイルが許可外、期待が空、のいずれでも終了コード1で止まる。
3. **自動探索と回帰下限。** `-discover` はリポジトリ内で節を持つREADMEを探し、全件を検査する。節を持つREADMEが0件なら失敗し、節の解析に失敗したREADMEも失敗にする。`tei-readme-bdd` のフェンスは節の外にあっても拒否し、節の中の全ブロックを数える。新しいREADMEの節は登録一覧なしでCIに拾われる。
4. **独立Expectedの可視化。** 結果はREADMEの節のSHA-256と各ブロックの開始行を含む。期待を変えたことは差分として見える。
5. **実測の記録。** 終了コード、stdout/stderrの保持範囲（各stream先頭4 MiB）のSHA-256・バイト数・末尾、期待と実測の差分を返す。上限を超えた出力はFAILとし、保持範囲を全出力の証拠としない。実装の出力を期待へ書き戻さない。
6. **権限を主張しない。** PASSは、その版・その環境で観測した範囲の一致だけを言う。意味受理、配備、認可、実DBの副作用、読取範囲の完全性を意味しない。
7. **変更した側と既存機能側を分けて列挙する。** `-list -changed-path` は、明示された出典リンクと一致した例を `selection.candidates`、一致しなかった例を `selection.notSelected` に分ける。両者は重複せず、解析できた全例を覆う。候補は変更した側の再検証に、`notSelected` は既存機能側の回帰確認に使う。**どちらも実行して初めて確かめられ、列挙だけでは影響の有無を主張しない。** 採用・置換で「変更したパスがすべて例に名指しされている」ことを要求する場合は `-require-match` を使う。一致しないパスがあれば計画を出した後に終了コード1で失敗する。これは例による被覆の確認であり、影響範囲や既存機能の無事の証明ではない。

8. **実環境がない場合は未実行を報告する。** 任意の `requires` の書き方と集計は[検証ツールの契約](../tools/readme-bdd/README.md#結果の見方)を参照する。宣言の読取りと、接続・認証・業務結果の実測を分ける。既存の使い捨て環境の受入を呼ぶ場合は、終了コードだけでなく対象試験の合格を検査し、独立Expectedを複製しない。CI全体の試験選択は [#8494](https://github.com/hat47x/tei-platform/issues/8494)・[#8515](https://github.com/hat47x/tei-platform/issues/8515) の範囲とする。

## 5. 生成AIが自律開発に使う循環

```text
READMEの制約と例を読む
        ↓
tools/readme-bdd -readme <README> -json   # 一つを指定
tools/readme-bdd -discover -json          # 節を持つ全READMEを自動で
        ↓
FAILの制約ID・例・期待・実測差分を受け取る
        ↓
修正先を選ぶ（実装 / READMEの約束 / 例の前提）
        ↓
同じコマンドを再実行
        ↓
PASS（ただし意味受理・権限は別）
```

変更を入れるときは、**変更した側と既存機能側の両方**を同じループで実行する。

```text
tools/readme-bdd -discover -list -changed-path <変更したパス> -json
        ↓
selection.candidates  → 各例を sectionSha256 付きの -case で再実行（変更した側）
selection.notSelected → その例も含めて -discover で全例を実行（既存機能側）
```

候補は明示された出典リンクとの一致だけを根拠に選ぶ。候補のPASSはその例が書いた観測の一致だけを言い、`notSelected` の実行は既存の約束が今も成立することだけを言う。どちらも意味受理・実DBの副作用・利用者受入ではない。既存システムの一部を置き換える場合も、置換対象の例と残す機能の例を同じ節に置き、両方を実行する。

修正先の判断は[定義を中心にした改善の循環](definition-centered-feedback-loop.md) §6に従う。**期待と実測が違うとき、実測に合わせて期待を書き換えない。** 期待が業務上の約束として正しいなら実装を直す。期待が古いなら、なぜ古いかを設計文書と制約表へ戻して直す。AIの説明だけを根拠に制約を削らない。

## 6. TEI自身への適用

- [`README.md`](../README.md#振る舞い仕様readme駆動bdd)：製品の入口である `tei validate` が、成功時だけ `ok` を出し、読めないWorkspaceを成功と読まないこと。
- [`tools/reference-hash-id/README.md`](../tools/reference-hash-id/README.md#振る舞い仕様readme駆動bdd)：同じ入力から同じIDを返し、呼出し側の固定値が違えば拒否し、結果が保存・権限でないこと。
- [`tools/reference-planning-cpm/README.md`](../tools/reference-planning-cpm/README.md#振る舞い仕様readme駆動bdd)：計画の日程が手計算の独立Expectedと一致したときだけ `computed` を出し、循環を `rejected` として名指し、完了欄を0で埋めないこと。
- [`examples/stock-ledger/README.md`](../examples/stock-ledger/README.md#振る舞い仕様readme駆動bdd)：在庫台帳の宣言が検証を通り、入出庫の操作が四つのeffect ruleを介し、現在高の更新が同一取引・指定能力経由・拒否時に全体取消であり、Data連携がProviderを`postgres`/`development`に限定してhost・到達性を`not-derived`のまま保つこと。
- [`examples/first-workspace/README.md`](../examples/first-workspace/README.md#振る舞い仕様readme駆動bdd)：最小限の作業領域がGoの開発ツールだけで検証を通り、意味の所在の問い合わせが定義位置・範囲・指紋を返し、`world` が正規化された意味を物理パスを混ぜずに返すこと。
- [`examples/regulation-governance/README.md`](../examples/regulation-governance/README.md#振る舞い仕様readme駆動bdd)：決定表が名指した行の答えをCLIが返し、存在しない決定表を既定の答えで埋めずに拒否し、表が証明できない範囲を `DECISION_UNPROVED` として隠さずに報告すること。
- [`ael/README.md`](../ael/README.md#振る舞い仕様readme駆動bdd)：TEI自身のAEL宣言が現在のソースと一致したときだけ `clean` を返し、宣言が所有しないパッケージを `violations`・終了コード1で報告して成功と読ませないこと。
- [`docs/public-surface.md`](public-surface.md#振る舞い仕様readme駆動bdd)：外部から使う入口が、`schemaVersion` と `ok` を持つJSON封筒を返し、`tei commands` が読み取り専用操作の一覧と必須引数・`writeFlags` を示し、`tei help` が成功し、未知のコマンドが結果を出さないこと。
- [`examples/project-index/README.md`](../examples/project-index/README.md#振る舞い仕様readme駆動bdd)：索引の無い段階は `unindexed` で失敗ではなく、索引を足すと `indexed` になり、親子三枚では読み順と宣言・観測の一致した参照を返し、存在しないフィーチャを空の地図で表さないこと。
- [`tools/repository-workflow-inventory/README.md`](../tools/repository-workflow-inventory/README.md#振る舞い仕様readme駆動bdd)：コミット済みの索引がワークフローからの生成物と一致したときだけ `ok` を出し、索引自身が「生成物であり手で編集しない」ことと作り直すコマンドを述べること。
- [`examples/first-plugin/README.md`](../examples/first-plugin/README.md#振る舞い仕様readme駆動bdd)：環境の解決が宣言したプラグインと提供能力を返し、棚卸が未確認の理由を残し、導入・有効化・実呼出し・実効果を扱わないことを欄として明示すること。

これらの例はデータベース・ネットワーク・ブラウザを必要としない。実PostgreSQLの受入は、別の手順と独立Expectedが担う。この仕組みを実DBの受入へ広げる場合は、DSNやSKIPの扱いを[実PostgreSQLスイートのローカル実行](postgres-local-suites.md)に従わせ、未実行をPASSと表示しない。全体ヘルスチェックの`readme-bdd -discover`は、この節を持つ文書を登録なしで見つけて実行する。docs-onlyの検査経路ではBDDの実行を保証しない。

## 7. 限界と未達

- `stdoutJSONSubset` は列挙した欄の一致だけを言う。列挙していない欄の意味は契約ではない。完全一致が必要な場合は、例ごとに全欄を列挙する。
- `stdoutJSONArrayContains` は「一件以上ある」ことを言い、全件の網羅や順序を言わない。全件を契約にする場合は `stdoutJSONSubset` で配列全体を列挙する。`path` はオブジェクトのキーだけを辿り、配列を含む道は書けない。
- サブプロセスの副作用、ファイル書込み、DB更新、ネットワーク呼出しの不在は検査しない。コマンドが何をするかは、そのコマンド自身の受入が担う。
- タイムアウトはERRORとする。コマンドの終了・期限到達後に子孫が出力パイプを保持する場合、待機を1秒に制限し、ErrWaitDelayはERRORとする。ただし非ゼロ終了でExitErrorが優先される場合は全出力の取得を保証しない。プロセスツリー全体の停止や副作用の取消しも保証しない。
- WindowsとLinuxで同じargvが同じ意味になることは、例ごとに確かめる。シェルを介さないため、引用符の解釈差は持ち込まないが、パス区切りと実行ファイル名の差は残る。
- READMEの節を弱める変更（例の削除、期待の緩和）は、このツールだけでは防げない。既存例の名指し回帰下限と、全例の件数下限、制約・期待の変更レビューで検出する。**機能置換などで例を減らす変更は、件数下限を同じ変更で下げる。** 下げない限り、`TestDiscoveredRepositoryReadmesPass` は発見した例数が下限を割ったことを失敗として報告する。改名・移動は件数を変えないため、名指し回帰下限と差分レビューで扱う。新しい適用先を実行するための登録は不要である。
- `-discover` は `.git`・`node_modules`・`.scratch`・`.tmp`・`.local` を探索しない。探索対象はリポジトリ内の通常ファイルのMarkdownに限り、Markdownのシンボリックリンクなどは拒否する。ディレクトリのリンクは辿らない。ローカル探索は未追跡ファイルも含むため、信頼済みの作業ツリーでのみ実行する。CIは信頼するcheckoutを対象とする。ファイル種別の検査はコマンドの隔離や同時変更の防止ではない。既存11適用先の38例は回帰下限として名指しし、新しい適用先の実行登録には使わない。
- **節のブロックは標準入力を渡せない。** `argv` だけで完結する観測に限る。対話の入力を要する入口（`tools/reference-mcp-readonly-adapter` など）は、この節の形では駆動できない。
- **節はリポジトリ内へ書く観測を置けない。** 出力先を必要とする例（`-out` を取るコマンド）は、書き先が作業ツリーの外にある場合にだけ置ける。リポジトリ内へ書くと、健康確認の実行後検査（作業ツリーが清潔であること）と衝突する。書き先を伴う例は、既存の受入試験が担う。

## 8. 利用プロジェクトと外部ハーネスへの適応

**TEI自身はこの節を日常的に使うが、TEIを使うプロジェクトに同じ開発プロセスを強制しない。** 節は**普通のMarkdownとJSON**であり、TEIのコマンドでも宣言でもない。したがって、次のどれでも読める。

| 使い方 | 何をするか | 導入するもの |
| --- | --- | --- |
| TEIの検査を使う | `go run ./tools/readme-bdd -readme <文書>` で実行し、失敗の制約ID・例・実測差分を受け取る | このリポジトリのツール（TEIのチェッカだけ） |
| 外部ハーネスで読む | 節のブロックを自前のCI・pytest・Playwright・エージェントのSkillが読み、`argv` を実行して `expect` と比較する。ブロックの形はJSONなので、意味を再定義しなくてよい | 何も導入しない（既存のハーネス） |
| 既存の受入試験と併用する | 業務の受入は既存の試験・DSNゲート試験が担い、節は「文書が約束したこと」だけを短期間で確かめる | 既存の受入と同じ実行環境 |
| CLI・Plugin・Studioのどこからでも読む | `-list -json` の `catalog/v0` を読み、`selection.candidates`（変更した側）と `selection.notSelected`（既存機能側）のIDと `sectionSha256` を使って、各入口が自分の実行器で同じ例を再実行する。登録一覧は要らない | 同じJSONを読むだけ。実行器は各入口が持つ |
| 何も置かない | 節を置かない。TEIは文書に節があることを要求しない | なし |

**強制しないもの。** 節の有無、制約表の列、`caseId` の命名、CIへの結線、ツールの導入。ワークスペースの宣言（`*.tei`・`tei.workspace.yaml`）と節は無関係であり、`tei validate` は節を読まず、節から意味を受理しない。節は**意味の正本ではなく、正本が述べた振る舞いの確認**である。

**外部ハーネスが読むときの最小契約**は次の四つだけである。

1. 見出し `## 振る舞い仕様（README駆動BDD）` の直後に制約表（3列）とブロックを置く。
2. ブロックは `format: "tei.readme-bdd/v0"` のJSON 1件で、`caseId`・`constraint`・`argv`・`expect` を持つ。
3. `argv` はシェルを介さず実行する。`cwd` はリポジトリのルートからの相対パス。
4. `expect` は観測だけを持つ（終了コード、stdoutのJSON部分一致・配列の一件一致・文字列、stderrの文字列）。**期待を実測から更新しない。**

この四つを満たす限り、TEIのチェッカは必須ではない。ただし `requires` を宣言した例は、その前提を扱えるハーネスでのみ実行する。未対応のハーネスは前提を無視して起動せず、未実行を報告する。同じブロックを両方で読み、期待を転記しない。

### 転記を避ける

**期待の正本が既にあるなら、節へ写さない。** 独立Expectedが `testdata/**` のSeed、`*-expected.json`、手計算の表など既存の資産にあるときは、`argv` でそのファイルを指し、比較はそのファイルの側で行う。節には「どの制約が、どの既存資産と、どの観測で結び付くか」だけを書く。

例: 計画CPMの節は、期待の一覧を節の中へ複製していない。`-expected plan/fixtures/planning-cpm/base-expected.json` を `argv` に置き、節は「終了コード0・`verdict: computed`・`completion: 8`・`criticalTasks`」という**答えの形**だけを固定する。期待の全体はfixtureが持つ。同じ値を二か所に書くと、片方だけが更新されて食い違う。

逆に、期待が文書の散文にしかない場合（例: 「例外が期間外なら義務は残る」という一文）は、節の `expect` がその一文の**実行可能な写し**になる。この写しは転記ではなく、散文の意味を機械が読める形に一度だけ置いたものである。どちらに置いたかを、制約表の「独立Expectedの由来」欄へ書く。

## 9. 変更の計画と実行

**変更を入れるときは、一つの計画から「変更した側」と「既存機能側」の両方を実行する。** 計画はコマンドの出力（JSON）であり、登録一覧ではない。

```text
go run ./tools/readme-bdd -discover -list -changed-path <変更したリポジトリ相対パス> -json
        ↓
selection.candidates   根拠ごとの候補（basis: readme / provenance-link / argv-path / argv-dir）
selection.cases        再検証する例の一覧（同じ例は一度だけ）
selection.notSelected  選ばれなかった例（既存機能側）
selection.unmatchedPaths  解析できた文書の範囲で一致しなかった入力
```

| 側 | 何を実行するか | 何を言えるか |
| --- | --- | --- |
| 変更した側 | `selection.cases` の各例を、その文書の `sectionSha256` を付けて `-case` で単独再実行する | その例が書いた観測と、いまの実測が一致したこと |
| 既存機能側 | `-discover` で全例を実行する（`selection.notSelected` を含む） | 既存の約束が今も成立したこと |

**一つの変更を計画から実行する例（2026年12月18日の実測）。** 出荷例の `examples/project-index/nested/semantic/sales/capability.tei` を変えた場合である。

```text
変更したパス ──▶ -discover -list -changed-path
                   ├─ selection.candidates   4件（I5 は provenance-link と argv-dir の二根拠、I3・I4 は argv-dir）
                   ├─ selection.cases        3件（I3・I4・I5。同じ例は一度だけ）
                   └─ selection.notSelected  49件（例: I1・I2）
                          │
        ┌─────────────────┴──────────────────┐
        ▼                                    ▼
 -case × 3（各文書の sectionSha256）   -discover（全52例）
 PASS（変更した側）                   PASS（既存機能側）
```

- 変更した側: `go run ./tools/readme-bdd -readme examples/project-index/README.md -case <caseId> -expect-section-sha256 <その文書のsectionSha256> -json` を `selection.cases` の件数だけ繰り返す。各回で `selectedCase` が一致し、除外件数が 4（その文書の例5件のうち1件を選んだため）であることを確かめる。
- 既存機能側: `go run ./tools/readme-bdd -discover` を実行し、`selection.notSelected` の例も含めて全例がPASSすることを確かめる。
- 被覆を要求する場合: 同じ `-changed-path` に `-require-match` を付ける。未名指しのパスがあれば計画を出した後に終了コード1になる。

件数はこの時点の実測であり、例を足せば増える。固定値として扱わない。
**`-require-match` は採用・置換で使う。** 指定したすべての変更パスが、解析できた文書のいずれかの例に名指しされていることを要求する。一致しないパスがあれば、計画JSONを出した後に終了コード1で失敗し、未一致のパスを名指しする。解析に失敗した文書がある場合は、パスの不一致ではなく解析失敗を理由にする。

**置換で例を減らすときは、件数下限を同じ変更で下げる。** `TestDiscoveredRepositoryReadmesPass` は発見した例数が `minDiscoveredCases` を割ったことを失敗として報告する。改名・移動は件数も名指し回帰下限も変えないため、差分レビューと名指し回帰下限（`required`）が担う。

**この計画が言わないこと。**

- 候補は「明示された出典リンクまたは例の `argv` がそのパスを名指す」だけを根拠にする。影響の完全な特定でも、依存グラフの探索でもない。
- `notSelected` は「影響を受けない」証明ではない。既存側も実行して初めて確かめられる。
- `-case` の節ピンはREADMEの節の一致だけを示す。DSL・独立Expected・実行環境の同一性は保証しない。
- まだ実行できない例（環境が無いもの）の区別は、この計画の外にある。未実行をPASSと読まない扱いは、別の変更で扱う。

**外部から使うとき。** CLI・Plugin・Studio・CIは同じ計画JSONを読む。`selection.cases` を反復し、文書の `sectionSha256` を付けて自分の実行器で再実行すればよい。実行器・登録・プロセスの強制は無い。

## 10. 関連

- [開発エージェント作業ガイド](agent-development-guide.md) §3（独立Expected、fail-closed）
- [TEI文書品質ガイド](documentation-quality.md) §5（具体例を設計検証に使う）
- [開発知識の蓄積と自律開発](agent-knowledge.md)（緑だが根拠が無い検査、黙って飛ばす検査）
- [`tools/readme-bdd/README.md`](../tools/readme-bdd/README.md)

# CLIを主入口とするTEIインターフェース設計（初期案）

> 2026-11-08 方針の具体化: [ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)を採用。CLI-firstは共通APIを先に実装して各入口から使う順序を指し、CLI自体に意味処理を所有させる方針ではない。HTTPサーバーは必須にせず、CLI/MCP/HTTP/Web/Desktopの共通意味とAdapter責務・移行手順は同ADRを参照する。過去の候補・検証記録はその時点のものとして残す。

- **状態**: 評価・実装着手中（2026-10-10）。初期のCLI参照実装はPR内の候補であり、mainへ統合済みとは扱わない。
- **担当課題**: [#1155](https://github.com/hat47x/tei-platform/issues/1155)。
- **関連文書**: [全体構成](../../docs/architecture.md)、[案件ごとのPlugin構成](PROJECT_PLUGIN_COMPOSITION_DESIGN.md)、[Web構成](WEB_APPLICATION_COMPOSITION_DESIGN.md)、[開発手順](../../CONTRIBUTING.md)。

## 1. なぜCLIから始めるか

TEIは、最初から画面を揃えるよりも、業務モデルを読み取り、整合性を調べ、変更案を作り、受理可能か確かめる流れを先に成立させたい。その入口として、端末や生成AIが同じ操作を再現できるCLIを優先する。Goだけで作れる小さな呼び出し口を先に揃える方が、Webやデスクトップの画面設計に引きずられず、中核機能の不足を発見しやすい。

ただし「CLIを先に作る」は「すべてをコマンドの中に実装する」ではない。コマンド固有の文字列解析、表示形式、終了コードは周辺の関心事とし、意味の読取り、変更案の検証、業務の実行権限をCLIの内部へ閉じ込めない。

## 2. 将来のWebとデスクトップまで共有する境界

```text
LLM / human / automation        Browser                 Desktop/WebView
        |                         |                         |
   tei CLI adapter           HTTP/API adapter         local IPC adapter
        |                         |                         |
        +-------------------------+-------------------------+
                                  |
                     Application-facing operations
                      (Go service / typed contracts)
                                  |
            +---------------------+---------------------+
            |                     |                     |
     Workspace/Source       Proposal/Acceptance     Driver/Capability
       Canonical Model       existing authority      Runtime/Plugin
            |                     |                     |
            +---------------------+---------------------+
                                  |
                    Evidence / observation / state
```

この図は**目標とする依存方向**であり、共通Application Serviceがすべて完成しているという説明ではない。現行`cmd/tei/main.go`には直接各パッケージを呼んでいる箇所が多い。C0では最初の対象として`internal/operations.ValidateWorkspace`を設け、ソース読込み、既存Validation、Source Indexへの投影をCLIの表示処理から切り離した。CLIのテキスト表示とJSON表示は、同じ型付き結果を受け取る。ただし、これは共通Application Service全体が完成したという意味ではない。次に必要な操作から同様の境界を検証する。

共通にするのは、業務上の対象ID、版・fingerprint、Validation結果、Proposal／Acceptanceの成否、権限評価を求める対象、業務Action結果などの**意味**である。CLIのargv、HTTPのstatus・Cookie、WebViewのIPCメッセージ、画面の選択状態は共通契約へ持ち込まない。

特に、WebのHTTP要求をCLIコマンドの単なるラッパーとして実行しない。Web Hostは認証、CSRF対策、セッション、経路認可、入力制限などを独立して強制する必要がある。デスクトップでローカルに実行する場合も、端末操作権限が外部DBやPluginへの許可を自動的に与えるわけではない。

## 3. LLMに使いやすいCLIの小さな約束

### 3.1 コマンドを発見できる

`tei commands` は、初期対象とした**読み取り専用**コマンドをJSONで返す。名前、必要な引数、主要な任意引数、出力形式、作用を機械的に確認できるようにする。

```sh
go run ./cmd/tei commands
```

`schemaVersion=tei.cli.discovery/v0`、`scope=selected-read-only-commands` は、一覧が全コマンドやPlugin実装の完全な登録簿ではないことを示す。既存CLIの中には高度な配備関連操作もあるため、最初から「表示されたものは全部安全」とは扱わない。将来は既存の機能契約と拡張のメタデータから候補を得る方式を検討するが、Plugin Resolverの第二実装を作らない。

### 3.2 診断は機械可読、従来の表示も保持する

```sh
go run ./cmd/tei validate -workspace reference/workspace -json
```

`schemaVersion=tei.cli.validate/v0`、`ok`、`diagnostics`、必要な場合の`error`を持つ。Workspaceを読込み・索引化できた場合は、`inspect`と同じ計算の`worldFingerprint`・`sourceIndexFingerprint`も持つ（構文エラーと読込み失敗では省く。schemaVersionは`v0`のまま項目を追加した。[#2317](https://github.com/hat47x/tei-platform/issues/2317)）。Validationの`subject`が成立している場合はそのまま使い、Source Indexから位置を戻す。構文解析時点のエラーは意味上のSubjectがまだないため、出所の位置だけを付ける。

`validate -workspace`の従来のテキスト出力は互換性のため維持する。初版の`-json`はこの経路だけに対応する。既存`world`等のJSON結果を共通の`result`形式へ一斉に包み直さない。

終了コードは当面、`0`がValidation成功（Warningを含む）、`1`がValidation findingによる失敗、`2`が入力・読込み・出力等の実行上の失敗を意味する。JSONモードでは、読込み失敗に加え、不足・衝突した引数も可能な範囲でstdoutの一つのJSON文書として返し、人間向けエラー行や進行表示を混ぜない。Goのフラグパーサー自体が拒否した入力など、まだJSON化していない経路もある。パイプラインでは終了コードと`ok`の**両方**を確認する。

### 3.3 入力と副作用の条件

- **取得**: `inspect`、`source-index`、`validate`、`diff`など。原則として意味の正本を書き換えない。外部接続の有無や公開できる結果は別途宣言する。
- **提案**: `proposal`、`plan`、`preview`など。未受理の候補を返すだけで、Source更新・権限付与・配備を行わない。
- **受理・変更**: 対象、期待するrevision／fingerprint、変更範囲、判断主体、承認経路を明示する。成功を単なるプロセス終了と同一視しない。
- **実行・運用**: Resource、Environment、作用範囲、権限、監査情報を事前に確認する。外部作用が不明な失敗を無条件に再実行しない。

これは**操作を分類する設計方針**であって、上記の名前のコマンドすべてが実装済みという意味ではない。特にAIに与えるTool定義は、コマンド名の羅列でなく、実際に利用できる操作と当該利用者・実行環境の権限に基づいて組み立てる。

## 4. 初期の縦切りと次の優先順位

| 段階 | 作業 | 既存基盤への接続 | 確認すること |
| --- | --- | --- | --- |
| C0（着手） | `commands`、`validate -json` | `cmd/tei`、Workspace、Source Index、Validation | 読取り、diagnosticの構造、互換出力、失敗の分類 |
| C1 | `inspect`／`trace`／`diff` を整理 | Canonical、Source Index、三視点の既存Projection | LLMが対象を絞り、根拠へ戻れる |
| C2 | 変更候補と`preview` | 既存Shared Acceptance／設計Workspace | 仮説、候補、受理済みの区別 |
| C3 | 制約付き変更と安全な業務Action | Application Driver、Permission、Runtime Authority | stale revision拒否、権限拒否、外部作用の再実行防止 |
| C4（生成） | `target` でWorkspaceの規則をGoのアプリへ下げ、選んだ Contract Query の SQL reader と規則の答えを出す画面を埋め込み、`-build` で依存閉包を記録する | Target Generator、goemit、inputrecord、buildclosure、publish（[#7260](https://github.com/hat47x/tei-platform/pull/7260)、[#7241](https://github.com/hat47x/tei-platform/pull/7241)） | 入力記録が読んだものを名指す、差分が前回世代を説明する、人手編集を置換の同意なしに上書きしない、生成物がTEIをimportしない。`-verify` は呼び手の記録と期待する答えを、その試行でビルドした実行ファイルに問い、一致しなければ公開しない（ケースファイルは**1ケース1レコード**なので、関係全体から答える規則（relation-unique／no-overlap／行集合比較）を期待に書いた場合はビルド前に `INVALID_ARGUMENT` で名指しして拒否し、問わなかった実行を一致として見せない）。`-plan` は書き込みもビルドもせず、計画部材・前回世代との差分・走らなかった段階を返す。`-place` は既存ホストのファイルを残したまま生成物の部材だけを置き、管理外のパスと衝突すれば書き込み前に拒否する。`closureStatus` が依存閉包の記録可否を返し、`-require-closure` は記録できないビルドを公開前に拒否する。`-verify-examples` は Workspace の例の表を期待として実行物に問い、問えない期待を `notChecked` に残す。`-conformance` は出荷 Go 生成器の決定性・**再現性**・整形・Workspaceの例・増分公開・隔離を一回で検査し、検査ごとの状態と理由を `conformance` として返す（不合格は `TARGET_CONFORMANCE_FAILED`、検査は一時ディレクトリだけを書く） |
| C5（移行） | `plan-migration` の計画を `migration-apply` で実PostgreSQLへ適用する | `migration.Plan`／`ApplyPostgresWithFreshObservation`、postgres.Provider（[#7351](https://github.com/hat47x/tei-platform/pull/7351)） | -confirm と計画の database が一致する、適用直前の再観測が計画の文と一致しなければ一文も実行しない、DROPを含む計画は明示同意が要る、非空のDBへの版追加では親版の履歴と `based-on` を照合し、追加列を nullable として適用できる |
| C6（実行） | 生成アプリを `-serve` で開発サーバとして起動し、埋め込んだ宣言SQLで実DBの行を読み、`/read` と画面で1行ずつ答える | targetgenの呼出側、`net/http`（[#7351](https://github.com/hat47x/tei-platform/pull/7351)） | コマンドラインと同じ `evaluate` が答える、値なしはundecidedに留まる、画面の列・行・答えが生成時の規則と一致する、公開interfaceへ出す想定でないことを結果が言う |
| W0（設計） | Web APIと画面のAdapter契約 | Web構成キット、Authentication、Driver | CLI固有のargv／exitを持ち込まない |
| D0（設計） | デスクトップIPC／ローカルWorkspace入口 | Wails/WebView候補、Go service | Host権限と業務権限を混同しない |

C1以降の名称・階層は候補であり、現行コマンドを大量に改名することは初回の目的ではない。とくにモデル編集は、[統合モデラー課題 #1124](https://github.com/hat47x/tei-platform/issues/1124)と同じSource／Acceptanceを使い、新たな編集正本を作らない。

### 4.1 業務アプリを一巡する六段と `tei` のコマンド（[#7154](https://github.com/hat47x/tei-platform/issues/7154) L1）

上の表は内部基盤の縦切りであり、利用者が業務アプリを一巡するときの段とは一対一ではない。一巡の段、使う `tei` のコマンド、いま残っている欠けを次に並べる。「今の欠け」は未実装・未固定・未接続のどれかを指し、コマンドの存在を合格の証拠にしない。

| 段 | 使う `tei` のコマンド | 今の欠け |
| --- | --- | --- |
| モデル（設計） | 作業領域の `*.tei`・`*.tei.md`・`.sql` を書く。CLIは読み返しに `validate`・`inspect` を使う | 設計を書くCLIコマンドは無い。Source編集はエディタと共有Acceptanceの責務であり、新しい編集正本を作らない（[#1124](https://github.com/hat47x/tei-platform/issues/1124)） |
| 検査 | `validate -json`、`inspect`、`view -environment`、`source-index` | 関係全体の一意性・全件性は、宣言と実行Queryの対応を同じ読取で確認できた場合だけ完全とする。接続先のない環境では実DBを読めない |
| DB移行 | `db-introspect` → `plan-migration -version -write-version` → `migration-apply -workspace -version` | 差分の計算が `desired-schema` と `plan-migration` で二重（§13）。生成したアプリ自身の `migrate` サブコマンドは出荷CLIの生成物に接続していない（[ADR-0049](../adr/0049-native-versioned-migration-and-deployment-scope.md)、L5）。初版に続く版を**非空のDB**へ適用する経路は受入で固定した（追加列は nullable、NULLは `undecided` として読む） |
| 生成 | `target -reader -rule -build`（`-target c` は実験） | 下げられる規則の種類が限られる（`positive`・宣言Operatorの `non-negative`・`within`・1レコード形の `at-most` と `at-least`・`tei.presence.is-present`／`is-absent`・`required-if`）。`relation-unique`・`no-overlap`・行集合比較（`tei.number.every-at-most`／`every-at-least`／存在量化子 `some-above`／`some-below`。制限は同じ行の列か定数。加えて1列だけを読む `every-non-negative`／`every-non-zero`／`some-zero`／`some-negative`。`every-non-negative` だけが `absent as zero` を読む。日付は `tei.day.every-not-before`／`every-not-after`／`some-before`／`some-after` が正規化した日で比較し、期限は同じ行の日付列か規則に書いた暦日、`every-*` は欠けた日を `open` として読む。presence は `tei.presence.every-present`／`every-absent`／`some-present`／`some-absent` が1列だけを読み、null は「値を持たない」と決め、未読は undecided のまま扱う。文字は `tei.text.every-non-empty`／`some-empty`（1列の空文字）と `tei.text.every-same-as`／`some-different-from`（同じ行の文字列か規則に書いた引用文字列との比較、`every-same-as` だけが `absent as empty` を読む）を扱う。真偽は `tei.truth.every-is-true`／`every-is-false`／`some-is-true`／`some-is-false` が1列だけを読み、`every-is-true` だけが `absent as false` を読む。範囲は `tei.number.every-within`／`some-outside` が同じ行の値と下限・上限（列か定数）を読み、下限が上限を超える行は仕様の誤りとして拒否する。任意型は `tei.any.every-same-as`／`every-different-from`／`some-same-as`／`some-different-from` が、値が読まれた型ごとの正規形で比較し、型が違えば同じ文字でも別の値として扱う。`any` 入力の値は属性の宣言型で型付けし、宣言型の無い例のセルだけが引用で型を述べる）は `-rule` で名指したときに下げる。readerを明示して `-rule` を省略した既定選択では、readerを先に解決して、そのreaderが覆うrelationの規則を選択に含め、覆えない規則だけ理由付きで `skippedRules` に残す。readerを明示しない既定選択では、relationを覆うreaderが決まらないため `skippedRules` に残す。`-rule` を省略した既定選択では、下げなかった規則と理由を `skippedRules` として返す（名指しした規則はエラーのまま）。`tei artifacts` の生成種類への統合（L2）は未実施。Queryの変更が生成readerを変えることと、宣言した `at-most`／`at-least` Operator の比較が値と答えの両方で画面に出ることは、受入で固定した |
| 実行 | 生成バイナリの `-serve`（実行時に `tei` は介在しない） | 待受成功後の実アドレス通知は[#8620](https://github.com/hat47x/tei-platform/pull/8620)で統合済み。`/evaluate` はHTTP本文の1レコードを受ける |
| 確認 | 生成画面と `view` の答えを、Seedから手で決めた期待と照合する | 生成画面の coverage は、共有判定（`internal/driver`。宣言SQLとrelation storageの照合）と、同じread-only・反復可能読み取りトランザクションでの物理検査（plain table・継承なし・RLSなし・宣言列一致）の両方が通ったときだけ `complete` とする。`complete` のときだけ関係全体の答えに使える。**`relation-unique`・`no-overlap`・行集合比較は名指したときだけ生成し、生成アプリの `/relations` と画面の「relation as a whole」表で answer・理由・about を出す**（readerを明示した既定選択では選択に含まれ、`skippedRules` から消える。readerを明示しない既定選択では理由付きで残る）。行集合比較のうち未対応の演算子は残る。追加した単項4形は生成アプリの実DB結果と手書き期待を照合した段階で、`tei view` との相互照合は未実施。実Chromeの表示、Ownerの業務意味受理、本番配備は範囲外。自動の受入は [`cmd/tei/stock_ledger_cli_cycle_real_db_test.go`](../../cmd/tei/stock_ledger_cli_cycle_real_db_test.go) が実PostgreSQLで毎回走らせる（実Chromeではない） |

生成とDB移行を分ける順序は固定しない。空のDBから始める試行では移行が先、既存DBの変更では生成が先になる。どちらの順でも、検査と確認は手書きの期待に照らす。

## 5. 前倒しで決められること／保留すること

**先に固定する方向**は次のとおり。

1. Canonical meaning・正本への反映権限・Plugin解決をインターフェースごとに複製しない。
2. CLI/HTTP/IPCは同じGoのApplication-facing操作を呼ぶが、それぞれの入出力・本人確認・セキュリティ境界は独立させる。
3. 外部LLMには構造化された短い結果を優先し、詳しいEvidenceは必要時に取得する。ログ・秘密値は結果から分離する。
4. 書込み・実行は読取りとは異なる作用として契約化し、expected revision、権限、確認記録を省略しない。
5. JSON契約にはversionを付け、破壊的変更時に段階移行できるようにする。

**まだ固定しないもの**は、GUIフレームワーク、Webの標準画面構成、RPC方式、CLIサブコマンド階層の最終形、全PluginのTool schema自動生成方式、Remote CLI接続方式、AIの自動承認条件である。代表的な業務変更をCLIから最後まで実証し、その結果からWeb/デスクトップの最小契約を選ぶ。

## 6. 受入条件と未検証範囲

C0の受入は、正常系・構文エラー・意味エラー・入力読込み障害・不正な組合せの引数について、`-json`が一つの構造化結果を返し、従来のテキスト表示を壊さず、`commands`の契約がテストできることとする。加えて、独立したGoの読取り操作から同じValidation結果を取得できること、実バイナリのstdout・stderr・exit codeをプロセステストで確認できることを条件にする。

実装PRをmainへ取り込むには、対象exact headとcurrent mainについて、[リポジトリの統合規則](../../AGENTS.md)が要求するactual full Repository Healthの証拠が必要となる。コードの存在、合成テスト、レビュー、GitHub上のPR作成をその代用としない。

この文書もC0も、production-ready Editor、HTTP API、OS認証連携、デスクトップ版の実現、AIの安全な自律実行を証明するものではない。


## 7. C1: Canonical Subject inspection (draft)

Issue #1165 の第一段階では、`tei inspect` からモデル要素一件の意味情報とSource Index上の出所を取得する。初期対応は`semantic-data`、`application`、`query`の三種類で、kindとCanonical IDの完全一致を要求する。

`internal/operations.InspectSubject`が既存のNormalized Worldから要素を抽出し、同じWorkspaceロードで構築したSource Indexに結び付ける。CLIは引数・JSON・終了コードのみを処理し、新しい意味モデルを所有しない。不在は`SUBJECT_NOT_FOUND`、重複は`SUBJECT_AMBIGUOUS`として一件目を採用しない。

`worldFingerprint`は正規化Worldの内容ハッシュであり、書込み用revisionやAcceptanceを意味しない。`sourceStatus=not-indexed`は対応する出所参照の欠落を示すが、Canonicalの不存在とは異なる。結果は適切な情報開示制御の下で利用する。

この実装候補はグラフの参照先・参照元探索、差分比較、更新、認可、原子的Snapshotを含まない。テストの記述だけでは適合の証拠とせず、actual clean checkoutの全Repository Healthを確認してから統合する。


## 8. C1: 型付き参照traceをCLIへ接続する統合候補

Issue #1165に対し、既存 `index.Build` → `modelref/derivedbridge.FromIndex` → `modelref.TraceDirect` → `modelref/sourcebridge.NewResolver` を、一つの型付きGo操作 `operations.TraceWorkspace` でつなぐ。CLIの `tei trace` は引数・JSON schema・終了コードを変換する薄いAdapterとし、別のEdge正本は持たない。

- `-workspace`、`-scope`、`-subject-kind`、`-subject-id`を必須とする。`scope`はProjectionの文脈ラベルであり、業務namespace・ユーザーの認可scope・受理済みrevisionとの一致を証明しない。
- `direction=outgoing|incoming|both`、`mode=summary|full`。CLIはsummaryを既定とする。Fullは明示的な件数上限がなければ全件出力し、`limit`が正の場合のみ `nextOffset`を返す。
- Source Indexの既存Artifact fingerprintとRangeを検証してからSource Navigationに利用する。GraphとSource Indexが不一致ならエラー扱いとし、Sourceから業務関係を推測しない。元定義のLocationが見つかってもAcceptedや書込み許可を推定しない。
- JSONの `schemaVersion=tei.cli.trace/v0`、`ok`、`result.trace`、`result.source`、`result.relatedSources`（Fullの出力ページのみ）、`result.projectionUnresolved`を返す。意味的な直接参照だけでなく、Derived Indexの投影時点で脱落した関係の情報を保持する。
- 未存在・重複・stale snapshotを終了コード1、不正引数・読込失敗・Source Index検証失敗等を終了コード2とする。機械可読JSONの`error.code`で詳細を識別する。
- `snapshotFingerprint`は候補GraphとPolicyのバイト列に関するハッシュ。ページ間で変化を検出できるが、**Source Index自体を同一時点へ固定せず**、Sourceファイルの読取競合や同時書換えに対する完全な一貫性を保証しない。完全なSnapshot境界は#1017と別途調整する。
- `sourcebridge`に渡す読取関数で相対path正規化、symlinkによるWorkspace外参照拒否、regular file確認を実施する。ただしsymlinkのswapを原子的に防ぐ仕組みではなく、これをproductionのsecure source readerとは呼ばない。
- 初期の関係は既存Derived Indexがすでに提供する宣言済みData/Pattern/Relation等に限られる。Business Procedure/DFD、物理CRUD、共有Acceptance、暗黙のtransitive path探索は未実装。

### PRの統合順

本作業は、独立したDraft系列（[#1159](https://github.com/hat47x/tei-platform/pull/1159) → [#1169](https://github.com/hat47x/tei-platform/pull/1169) と [#1139](https://github.com/hat47x/tei-platform/pull/1139) → [#1171](https://github.com/hat47x/tei-platform/pull/1171)）を参照する**統合用Draft候補**である。統合ブランチで履歴を接続していても各元PRがmainへ統合可能と認定されたわけではない。元PRのheadを変更せず、上流の検証・マージ順序を尊重して最終的な差分を再評価する。

具体的には、executable CLIによる`commands`、`inspect`、`trace`、`validate`の戻り値/出力整合性と、typed Go操作/CLIの同等性を確認する。CIは停止中につき、Goのunit/プロセステストを追加した事実とclean checkoutにおける実行済みPASSを混同しない。`AGENTS.md`に定めるとおり、`tools/repository-health-check.sh`は任意の広範囲診断であり統合の一律条件にはしない。変更範囲の検証結果を記録し、Draftは解除して統合する。


### 8.1 統合候補の静的レビューで修正した境界

- **同じ論理対象をinspectとtraceで扱えるようにする**: 初期 `inspect` は `semantic-data`、`application`、`query` に加えて、`semantic-relation` と `application-pattern` の既存World定義を取得する。関係Graphの再生成はしない。CLIプロセス試験は `sales.order.customer` の両コマンドが同じSubjectと定義元を指すことを確認する。
- **重複Canonical宣言を誤って一意と判定しない**: `derivedbridge` が同じIDの使用をまとめても、`operations.TraceWorkspace` は対応するCanonical種別について `inspectCanonical` と同じexact resolverを通し、欠落・重複を拒否する。候補Graphの重複排除をCanonicalな重複検証の代用にしない。
- **ページ継続は検索対象と方向にも結び付く**: `trace.snapshotFingerprint` はGraphとRuleに加え、`scope/kind/id` と `direction` を含める。`summary → full` や `offset/limit` の変更では有効のままとし、対象や方向が異なる要求を以前のページの継続として受理しない。
- **静的なテスト不備の修正**: `cmd/tei/cli_trace_test.go` 内の未定義な`testRepositoryRoot`参照を、既存CLI試験と同じ相対的なReference Workspaceの指定に変更した。CLI/Go結果の意味一致と、方向を変更したときの `STALE_SNAPSHOT` も回帰テストに含めた。

これらはコードとテスト**候補の変更**であり、テストPASSの報告ではない。Goの書式・コンパイル、actual `go test ./...`、`go vet ./...`、`tools/repository-health-check.sh` については未検証である。

`trace.snapshotFingerprint` は検索条件とGraph/Policyの継続検査用であり、Source Index、Workspace全ファイル、外部Providerの状態を含む単一トランザクションのrevisionではない。Sourceファイル移動・内容変更と併発する場合はSource側のfingerprintも別に確認する必要がある。


### 8.2 Canonical/Sourceの複合スナップショット（2026-10-10）

`tei trace` がSource Indexを含めずGraphだけで継続判定すると、同じCanonical Worldで元ファイルが移動した場合や、コメントだけが変わった場合に、古いページの位置・根拠と新しいページの元定義が混在する。この欠落を以下のように修正した。

1. `workspaceProjectionFingerprints` は正規化 `ir.World` と、既存 `workspace.BuildSourceIndex` で生成・Normalizeした `sourceindex.Index` のJSONを、それぞれ独立してfingerprint化する。前者はSourceファイル移動では不変、後者はArtifact path/digest/Source Referenceの変化で変わる。
2. `operations.TraceWorkspace` は既存 `modelref.TraceDirect` のgraph+rule+query fingerprintと、上記二種類のfingerprintを結合して `tei.operations.trace.snapshot/v1` の継続用トークンを算出する。出力 `result.snapshotFingerprint` がこのトークンであり、`result.trace.graphFingerprint`（2026-11-09より前の名前は`result.trace.snapshotFingerprint`。旧名は1 cycleのaliasとして同値を残す）はGraph限定の内部読取識別子として残す。継続ページには `result.trace.nextOffset` の隣へ `result.trace.continuation.fingerprint`（外側のトークンと同値）と `field` を置き、どの値を継続に渡すかを応答の中だけで判別できるようにする（#3625）。
3. CLIの `-expected-fingerprint` は**Workspaceレベルの`result.snapshotFingerprint`**のみを受け付ける。違う場合は `STALE_SNAPSHOT`、終了コード1。`summary→full`やoffset/limitだけの変更は同じWorkspace状態であれば許容し、同じWorldに対するSource移動や非意味的な原文変更は拒否する。
4. `operations.InspectSubject` も `worldFingerprint` と `sourceIndexFingerprint` を共通ヘルパーから取得する。CLIから両操作を別々に呼んだ場合に、観測したCanonicalとSourceのスナップショットが一致したか検証できるようにする。

回帰試験には、合成WorkspaceのSemantic Dataについて `order.tei→renamed.tei` の移動、およびファイル末尾空行の追加を組み込む。どちらも意味情報とmodelref graphが変わらないことを確認しながら、Source Index fingerprintと継続用トークンの変更、および古いトークンの拒否を検証する（テストコード追加、**actual PASS未確認**）。

なお、`BuildSourceIndex` と `sourcebridge.NewResolver` における原ファイル検証は同時読取の競合を完全には閉じない。複合トークンは複数CLI呼出し間の**観測結果の変化検出**であり、単一読取トランザクションの保証、OSのatomic open、Shared Acceptanceの書込み排他ではない。Source全体を本文に展開して後解析する方式にも、同じスナップショット固定・情報開示制御が別途必要となる。


### 8.3 CLI引数契約と候補Graphの決定性（2026-10-10）

- `inspect`/`trace` は、未知フラグ・型変換不能値・他コマンド用の既知フラグをJSON `INVALID_ARGUMENT` と終了コード2で返す。CLI入力が正当だと確認する前に、正本をロードしない。失敗時に標準エラーだけが唯一の診断経路にならないよう、選択コマンドに限りFlagSetの`ContinueOnError`でparse結果を受け取る。
- `modelref.TraceDirect` のスナップショットv2は、GraphのNode/Edge/Evidenceを順序に依存しない形で直列化し、Rule fingerprintと選択Subject/Directionを結合する。重複したNode/Edgeは勝手に除去しない。同じgraphを異なる走査順で生成しても`STALE_SNAPSHOT`にならない一方、重複宣言・意味変更ならtokenが変わる。
- 不正なSource Evidenceが複数ある場合の`Issue`も同じ根拠順序で選択し、全件出力のrow情報とスナップショットの間の整合を保つ。`summary`は未解決件数を全辺に対して数えるがrow自体は構築しない。
- Source Indexの同開始位置・同roleの参照は終了offset等で正規化順序を決定し、元の入力順によるfingerprint変化を避ける。
- 上記の静的修正だけでは品質Gateは通過しない。検証実施手順と未証明の境界は `docs/conformance/cli-c1-trace-integration-gate.md` を参照する。

結果の階層は `result.snapshotFingerprint`（CLI継続用のWorkspace合成token）と `result.trace.snapshotFingerprint`（Goモデルの候補Graph限定token）を意図的に区別する。これは生成AIとUI Adapterが継続の対象を誤解しないための契約であり、新たなAuthorityや二重管理を意味しない。

## 9. 型付き読取り操作の依存方向とCLI同値性（#1158、2026-10-13）

[#1158](https://github.com/hat47x/tei-platform/issues/1158)の設計段階の完了条件のうち、次の二つを自動試験で固定した。

- **依存方向**: `internal/operations/dependency_test.go`が`go list -deps`で`internal/operations`の推移的依存を取得し、`tei/cmd/`、`tei/tools/`、`tei/reference/`、`flag`、`net`配下（`net/http`を含む）、`syscall/js`、`html/template`、Wails、`golang.org/x/net`が含まれないこと、およびTEI外の外部モジュールを含まないことを検査する。検査関数は、禁止先を全体の経路要素で照合するため`tei/internal/network`のような別名を誤って拒否しない。この試験は、CLI・HTTP・デスクトップのアダプタが操作を呼び出す側であり、操作がアダプタへ依存しないことを守る。なお`os/exec`は、Validationが依存する配備実行部品を経由して現状でも到達できる。この試験は`os/exec`を禁止しておらず、推移的閉包が子プロセスを起動しないとは主張しない。
- **CLI同値性**: `cmd/tei/cli_inprocess_parity_test.go`が、実`reference/workspace`と一時Workspaceに対して、CLIの`inspect`・`validate`のJSON結果とプロセス内の`operations.InspectSubject`・`operations.ValidateWorkspace`の結果が一致することを確認する。不在・未対応種別・空白付きIDの失敗コードも、操作の型付き誤りと一致することを検査する。`trace`は既存の`cli_trace_test.go`が同じ比較を行う。

この二つは、同一プロセス内の合成ではなく実際のGo操作を用いる。ただし次は証明しない。

- 認可を伴う操作、無認証HTTP・偽の主体・古いrevisionの拒否（#1158の完了条件2）。認可付き操作とHTTP/IPCのアダプタは未実装であり、本節では扱わない。
- 実際のWebやデスクトップでの認証・実行。合成アダプタや同一プロセスの呼出しの結果を、その代用にしない。
- HTTP方式、デスクトップのIPC方式、Wailsの採否（完了条件5）。

## 10. JSON出力の契約一覧とv0内の互換規則（#2354、2026-10-29）

`tei commands`が広告する読取りコマンド（件数は固定せず`tei commands`と試験を正本とする）について、版固定の候補を整理する。下の「採否」は提案であり、採用にはOwnerの判断が要る。

**§10.1の表は2026-10-31時点の記録であり、現在の実装ではない。** その後の#2354第一陣〜第三陣で`workspace-files`・`source-index`・`knowledge-*`・`requirements`・`plugin-*`は`tei.cli.*/v0`のエンベロープを持つようになり、`tei commands`の各entryは`schemaVersion`と`jsonContract`を広告する（#2824）。現在の一覧と失敗時の形式は[CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md)§4を正本とし、ここへ複製しない。以下は版固定の判断材料として残す。

### 10.1 現状の一覧

| コマンド | 出力のschemaVersion | 失敗時の機械可読形式 | 出力の実体 |
| --- | --- | --- | --- |
| `model catalog` | あり（`tei.cli.model/v0`） | JSONの`error.code`、終了コード2 | CLI用の応答型 |
| `inspect` | あり（`tei.cli.inspect/v0`） | JSONの`error.code`、終了コード1または2 | CLI用の応答型 |
| `trace` | あり（`tei.cli.trace/v0`） | JSONの`error.code`、終了コード1または2 | CLI用の応答型 |
| `validate -workspace -json` | あり（`tei.cli.validate/v0`） | JSONの`error.code`、終了コード1または2 | CLI用の応答型 |
| `commands` | あり（`tei.cli.discovery/v0`） | 引数があれば標準エラーの自由文、終了コード2 | CLI用の応答型 |
| `version -json` | あり（`tei.cli.version/v0`、#2318で追加。2026-10-31時点の記録であり、現在は`v1`の結果封筒。§10.4.1） | 未知の引数は標準エラーの自由文、終了コード2。標準出力は空（2026-11-07に実装を修正、#2993） | CLI用の応答型 |
| `validate`（テキスト） | なし（tab区切り行または`ok`） | 標準エラーの自由文、終了コード1または2 | 該当なし |
| `workspace-files` | なし | 標準エラーの自由文、終了コード2 | `workspace.ManagedFile`の配列を直接出力 |
| `source-index` | なし | 標準エラーの自由文、終了コード2 | 主体指定なしは`sourceindex.Index`（`artifacts`・`references`）、主体指定ありは`operations.SubjectSources`を直接出力 |
| `knowledge-context` | なし | 標準エラーの自由文、不一致は終了コード1、そのほかは2 | `knowledgecontext.Context`または選択開示の構造体を直接出力 |
| `world` | なし | 標準エラーの自由文、終了コード2 | `ir.World`を直接出力 |
| `requirements` | なし | 同上 | `dependency.Derive`の結果を直接出力 |
| `plugin-lock` | なし | 同上 | `plugin.Lock`を直接出力 |
| `plugin-resolve` | なし | 同上 | `plugin.ResolvedSet`を直接出力 |
| `plugin-runtime-plan` | なし | 同上（計画の構築失敗は終了コード1） | `pluginruntime`の計画を直接出力 |

読取りコマンドの出力型のうち、`source-index`の型は上のとおり確定した（Issue起票時は未確認だった）。表の「なし」は2026-10-31時点の状態であり、現在は上に書いたとおりエンベロープへ移行済みである。

### 10.2 v0の中での互換な変更と、versionを上げる変更（提案）

`tei.cli.*/v0`の読み手には、未知の欄を無視することを求める。この前提で次のように分ける。

- v0のまま行える変更: 出力へ欄を追加する。`error.code`に新しい値を追加する。既存の欄の意味・型・単位を変えない。配列の既存要素の並び順を変えない。
- versionを上げる変更: 既存の欄の削除・改名・型変更・意味の変更。`ok`と終了コードの対応の変更。既存の`error.code`の意味の変更。必須の入力flagの追加。

読み手は`error.code`を、列挙された既知の値以外が来ても失敗として扱う。`schemaVersion`が自分の知るもの以外なら、結果を解釈せず失敗として扱う。

### 10.3 版固定が必要なコマンドと追加案（提案）

外部の利用者（TAIの`reference-tei-model`など）が機械的に読む可能性が高いのは、`workspace-files`、`source-index`、`knowledge-context`である。`world`・`requirements`・`plugin-lock`・`plugin-resolve`・`plugin-runtime-plan`は内部構造体の直接出力であり、外部契約か内部デバッグ用かの宣言が先に必要になる（Owner判断）。

内部構造体の直接出力に版を足す方法は次の2案がある。

1. 現在の出力を`result`へ入れる包みを足す: `{"schemaVersion": "...", "ok": true, "result": <現在の出力>}`。既存の応答型（`inspect`など）と形がそろう。一方、出力の最上位の形が変わるため、現在の出力を読んでいる呼出しは壊れる。v0の互換規則では扱えず、新しいversionまたは新しいflagが要る。
2. 現在の最上位に`schemaVersion`欄だけを足す: 配列を直接出力している`workspace-files`には使えない。オブジェクトを出力するコマンドは、v0の互換変更として足せる。ただし内部構造体の欄の増減が、そのまま外部の出力の変更になる状態は残る。

投影型を挟む案は、内部構造体の変更を外部の出力から切り離せる。代わりに、型・変換・試験の保守が増える。選択はOwner判断とし、本節では決めない。

### 10.4 失敗時の形式（提案、未決）

選択肢は、(a)`validate -json`と同じ`error.code`付きJSONを対象コマンドへ広げる、(b)現状（標準エラーの自由文と終了コード）を契約として明記する、の2つである。(b)を選ぶ場合、呼出し側は標準出力が空であることと成功した空の結果を、終了コードで区別する。終了コードの意味は§3.2の記載（0成功、1 findingまたは不一致、2入力・読込み・出力の失敗）を使う。(a)の対象範囲と、`v0`の維持か`v1`への移行かが未決である。

### 10.4.1 実行ファイルの識別（#2318）

`tei version`（テキスト）と`tei version -json`は、Goツールチェーンが実行ファイルへ埋め込んだbuild情報を返す。2026-12-08から`-json`の応答は`schemaVersion`（`tei.cli.version/v1`）・`ok`・`result`を持つ封筒で、項目（`goVersion`、`goos`、`goarch`、`vcsRevision`、`vcsModified`、`effect`、build結果を変える設定の`buildSettings`、`declaredRevision`、情報源の`source`）は`result`にある（#6961）。`result.schemaVersion`は識別の記録形式の版（`tei.cli.version/v0`）であり、応答の版v1とは別である（`adoption-plan`の外側と内側の関係と同じ）。テキスト形式は従来どおり識別の記録を表示する。`git`や作業ツリーは読まない。そのため、別のcheckoutに置かれた実行ファイルでも、そのファイル自身の識別を返す。

build情報にコミットが無い場合（`-buildvcs=false`、checkout外でのbuild、`go run`など）は`source=unavailable`とし、`vcsRevision`を推測で埋めない。`vcsModified=true`は未コミットの変更を含むbuildであり、`vcsRevision`だけでは再現できない。外部の利用者が結果を版固定するときは、応答の`schemaVersion`（v1）の照合に加え、`result`の識別を結果と一緒に記録する。識別は再現の手掛かりであり、配布の承認・署名・特定コミットとの一致の証明ではない。

### 10.5 この節が確認していないこと

- 各コマンドを実際に実行した出力の確認。型の読取りだけである。
- 本節の互換規則を、既存の読み手（TAIを含む）が満たしているかの確認。
- Issue #2318（tei自身のbuild識別）の出力形式。本文が別の内容になっており、人間の確認待ちである。

## 11. 共通操作の発見契約の具体化（2026-11-11）

[#3419の実装仕様](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md) §4に、代表4操作のID、Requestの必須欄・既定値・最小例、失敗符号、`commands`のv1明示選択とv0維持、MCPとの対応付けを定める実装案を置く。CLIの現行出力を変更した記録ではなく、実装・実プロセス試験は今後行う。


## 12. Studio/CLIの子Backend・Remote接続・Updater統合（2026-11-14、設計候補）

[統合設計](STUDIO_CLI_BACKEND_PROCESS_DISTRIBUTION_UPDATE_2026-11.md)で、DesktopのWails親→ローカル子BackendのIPCを将来候補として、CLIでも同じWails非依存Backendの自己子起動を第一候補として比較する。CLIのversion/help/更新・復旧入口に子Server・ネットワーク・Pluginの正常起動を強制しない。Remote CLIは接続先を明示し、Server側のPlugin選択・実行資格を使用する。CLI本体のWails依存、暗黙のRemote→Local fallback、第二Resolverは採らない。

**採用境界**：現在のDesktop P0は同一Process方式Aを基準とする。本項は実装前の比較計画であり、ADR-0048のローカルCLIプロセス内既定を変更しない。短命子Backend／直接呼出し／再利用Sessionを同一Fixtureで比較し、実測とOwner判断を経て必要な場合にADRを更新する。初回の検証は既存#1158/#3419〜#3421とStudio #1824に引き渡し、Stage1→Stage2セルフビルドを遅らせない。

## 13. 移行の表し方を一つにする（2026-12-06、#7154）

移行を表す経路が三つあった。正本は[ADR-0049](../adr/0049-native-versioned-migration-and-deployment-scope.md)の決定1に従い、Sourceに宣言した版だけとする。この節は当初、計画のJSONを正本としていたが、同ADRに合わせて2026-12-26に改めた。

| 経路 | 何を出すか | 位置づけ |
| --- | --- | --- |
| `desired-schema -format sql` | 空の観測との差分から CREATE 文 | **初回作成の投影**。適用はしない。0→1 の一方向だけを扱うので「移行」ではない |
| `plan-migration` | 実DBの観測との差分から、Sourceの版（`-write-version`）か migration Definition（JSON） | **版の下書き**。書いた版は人が読んで直す。`-actual` の観測に基づく |
| Source に宣言した版 | `migration-apply -version`、`migration-fingerprint`、`database-reconcile`、生成アプリの `migrate` が読む | **正本**。適用の入力になる |

`migration-apply` は、`-workspace` と `-version` で名指しした版を適用する。計画のJSONを適用する `-plan` も残っているが、ADR-0049は計画のJSONを適用の入力にしないと決めている。`desired-schema` の SQL を直接流す経路は初回作成に限り、適用の経路ではない。手順書の `psql` へ流す記述は初回作成の説明として読む。

**適用の前の検査。** 版を適用する入口ごとに何を確かめるかは、[データモデルと物理DBの往復](DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md)の§5.2を正本とする。`-plan` の経路だけは、`migration.ApplyPostgresWithFreshObservation` が適用直前に観測し直し、描き直した文が計画の文と一致することを求める。**適用の入口を増やすときは、§5.2の表に列を足し、ADR-0049が求める検査を通すこと**を条件にする。

**未解決。** 三つの経路が同じ差分区間を別々に計算している事実は残る。一本化には、初回作成を `plan-migration` の特殊形として表すか、`desired-schema` を「観測が空であることを要求する plan」へ寄せるかの判断が要る。この節は**どれが正本か**を決めただけで、計算の重複は解いていない。


## 14. CLIだけで一巡した実測（2026-12-07、実PostgreSQL 17）

手元の使い捨てPostgreSQL 17（`tei_cli_loop`）で、**CLI のコマンドだけで**
生成・移行・読取りを順に通した。期待は参照Workspaceの宣言と規則本文から
手で決め、実行結果から読み返していない。

| 段 | 実行 | 実測 |
| --- | --- | --- |
| 計画 | `plan-migration -plan-out plan.json`（実際の観測は空） | 19 文の Definition を書いた |
| 移行 | `migration-apply -plan plan.json -confirm sales_core -apply -dsn ...` | `applied=true`、19 文を実行、`observationFingerprint` を報告 |
| 検証 | `information_schema` を直接読む | `orders`・`order_lines` の2表、14列。型は宣言どおり（`bigint`・`numeric`・`character varying`・`date`・`timestamp with time zone`） |
| 読取り | `view -application order_entry -pattern order_entry.order_lines -environment development -input order_id=1001` | 2 行を読み、`coverage: complete` |

規則の答え（明細2行、`quantity` は 2 と 0）:

| 行 | quantity | 期待（positive は 0 より大きい） | 実測 |
| --- | --- | --- | --- |
| 1 | 2 | `satisfied` | 一致 |
| 2 | 0 | `not-satisfied` | 一致 |

`perRelation` の `sales.order.lines.line_number_unique` も `satisfied`。

**この実測が示すこと。** 生成（`target`）を除く計画・移行・読取りの3段が、
`psql` も `tools/` の別実行ファイルも使わずに `tei` だけで回った。生成の段は
実ビルドと実HTTP（`-serve`）で別途通しており、`reference/workspace` の
小数規則と整数規則がそれぞれの型で下がることを確認している。

**この実測が示さないこと（2026-12-07時点）。** 実PostgreSQLの行を**生成アプリが直接読む**
経路は当時まだ無かった。`view` が読むのは既存の Application Driver 経路であり、
生成アプリは HTTP の本文で1レコードずつ受け取っていた。実Chromeでの表示も含まない。

**C4・C6の実装後の現在地。** 生成アプリは、選んだ Contract Query の SQL readerを
埋め込み、`-serve` の `/read` と画面の両方で同じ `openReader`・`readRows`・`evaluate`
を通して実DBの行に答える。C6の表の「確認すること」はこの動作を対象にする。
第二の業務アプリ（`examples/stock-ledger`）で、設計、`validate`、`db-introspect`＋
`plan-migration`＋`migration-apply`、`view`、`target -build`、生成バイナリの `-serve`
をCLIだけで順に通し、その後規則を一つ足して再生成する受入が
`TestStockLedgerSixStageCycleThroughTheProductCLI`（[`cmd/tei/stock_ledger_cli_cycle_real_db_test.go`](../../cmd/tei/stock_ledger_cli_cycle_real_db_test.go)）
にあり、実PostgreSQLで毎回走る。実Chromeでの表示、本番配備、Ownerの業務意味受理は
この受入にも含まない。

2026-12-05 の #7153 判断2 で、第一Web Target の起動時の受理照合（`SOURCE_ACCEPTANCE_READER_REQUIRED`）と `-host-acceptance-store`・`-diagnostic-unaccepted-source` は撤去した。実Chromeの経路はこの境界で止まらない。実DBへの書込みフラグ（判断2の4点目。環境変数名は #7160 判断3 待ち）と、Evidenceの既存欄で開発サーバーの実行と見分ける仕組みは未実装で、出荷CLIの受注確定は合成状態にだけ書く。この経路を実Chromeで確かめることは、まだしていない。

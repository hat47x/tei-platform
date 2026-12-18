# 実行できる例

このディレクトリは、TEIを実際に動かして確かめられる例をまとめた入口です。どれもGoの開発環境だけで動きます。データベースを使う例は、使うことを明記しています。

例は**製品の完成度を示すものではありません**。TEIは現在、設計上の境界をGoのコードと試験で確かめている段階です。ここにある例は、その段階で何が動き、何がまだ動かないかを、自分の手で確かめるために置いています。

## どこから始めるか

はじめての人は、上の二つから順に進めてください。後の例ほど、前提とする知識と道具が増えます。**使うものの欄が「Goだけ」の例は、Goの開発環境だけで最後まで実行できます。** それ以外の道具が要る例は、その後ろに置いています。

| 順 | 例 | 使うもの | 確かめられること |
| --- | --- | --- | --- |
| 1 | [最初の意味変更](first-workspace/README.md) | Goだけ | 最小の作業領域を作り、属性を一つ足し、`validate` と `source-index` で結果を見る。誤った参照を検出して直す |
| 2 | [最初の機能の効果](first-capability-effect/README.md) | Goだけ | 機能が「どの業務データをどう変えるつもりか」を宣言し、その意図が参照ツールに読まれる。実行はされない |
| 3 | [X-TEAローコード知見の受容](xtea-lowcode/README.md) | Goだけ | 一覧・単票・見出し明細・command・Package の投影を `view` で読む。期間の閉塞や削除の連鎖も宣言で表す |
| 4 | [最初のプラグインを手で足す](first-plugin/README.md) | Goだけ | プラグインの宣言を一つ足し、環境から選び、固定情報と実行計画へ届かせる。外したとき・二つ置いたときの拒否も見る |
| 5 | [外部プロセスとして動くプラグイン](process-plugin/README.md) | GoとOSのプロセス | プラグインを子プロセスとして起動し、標準入出力で一往復する。空白を含む引数の境界が保たれる |
| 6 | [実行中の処理の引き継ぎ](runtime-reattach/README.md) | Goだけ | 処理を別の実行環境へ引き継ぎ、古い実行環境からの操作が拒否される |
| 7 | [汎用データソース・ワークベンチ用の独立合成Fixture](data-source-workbench/README.md) | Goだけ（試験のみ） | 独立した期待値と合成入力。**実際のデータベースでの合否は未実施** |
| 8 | [在庫台帳（stock-ledger）の業務モデル](stock-ledger/README.md) | Go と PostgreSQL | 受注とは別の業務を既存の宣言機構だけで実DBから読む。手持ち・引当の現在高、入出庫の記録、棚卸の実測数量を既存のRuleとOperationで表す |
| 9 | [公開ショップのカタログ（shop-catalog）](shop-catalog/README.md) | Go と PostgreSQL | 公開カタログ（商品コード・名称・価格・在庫・分類）を実PostgreSQLから読み、掲載中の商品だけを分類で絞って一覧し、価格と在庫の規則を行ごとに答える。**一覧の画面がQueryが選んだ列を出す**ことを照合する。 |
| 10 | [既存Javaプロジェクトの隣にTEIを置いて試す（段階移行）](legacy-java-adoption/README.md) | Go と JDK（`javac`/`java`） | 既存のJavaコードを変更せずに、隣へTEIの宣言を置き、意味の宣言とJavaの側の振る舞いが一対一で対応することを確かめる |
| 11 | [ETLの最初の一巡（入力TSV→宣言→期待TSV）](etl-first-slice/README.md) | Goだけ | 入力TSVと期待TSVを固定し、宣言だけから同じ結果が得られることを**試験で**確かめる。未宣言通貨の拒否、入力切断時の非公開、二入口の出力digest一致も見る。**実DB・外部APIは使わない** |
| 12 | [最初の外部接続を宣言する例](first-integration/README.md) | Goだけ | `effect-rule` が「何を・いつ・どの能力を介して」起こすかを宣言し、`integration-surface` がそれを読む。同じトリガに2つの規則が並ぶこと、**宛先・認証・再試行・冪等キー・配信確認は `not-derived`** であることを確かめる。**外部へは何も送らない** |
| 13 | [決定表を書いて当てる](decision-table/README.md) | Goだけ | 業務の判断を決定表として書き、`decisions` で一覧し、`validate` で重複・抜けを確かめ、`decide` で一枚の記録に当てる。範囲を書き間違えたときに`DECISION_OVERLAP`が名指しされることも見る |
| 14 | [規程ガバナンス（regulation-governance）の意味モデル](regulation-governance/README.md) | Go（モデルと決定表）と PostgreSQL（実DB受入） | 組織規程・条項・業務方針・内部統制・適用範囲・期限付き例外・承認をData・Rule・決定表で書く。`validate` が規則の例を照合し、`decide` が「期限切れの例外は義務を覆わない」ことを表の行で示す。`tei view -environment` は実PostgreSQLの例外14件を読み、行別規則と2つの決定表の行・答えを独立Expectedと照合する。**実承認権限・実署名は範囲外** |
| 15 | [宣言の対応関係を試す](declaration-correspondence/README.md) | Goだけ | 意味の宣言と保存の宣言が**同じ事実を別々に述べて食い違える**二つの形——必須の意味と NULL を註す列、関係の \on-delete\ と外部キーの方針——を \alidate\ の警告で確かめる。運搬された宣言は警告しないことも同じ Workspace で見る |
| 17 | [同じ車の予約は重ならない（レンタル車両）](rental-fleet/README.md) | Goだけ | **関係規則**を運ぶ最初の出荷例。`Booking` と `Vehicle` の二つの `Data` に**二つの関係規則**——期間の重なり（no-overlap、`for each` で比べる単位を車に決める）と予約番号の一意（relation-unique）——を置き、同じ関係を別の問いで判定する。manifest の `limits:`（`overlapMaxRows`・`uniqueMaxKeys`）が関係を覚える固定配列の大きさになる。生成した束縛は Cortex-M0+・AVR・ESP32・ROS 2 で場面どおりに答える |
| 16 | [保留した出荷には理由を書く（出荷デスク）](dispatch-reasons/README.md) | Goだけ | `Data` 一つと **required-if** 規則一本だけの最小の作業領域。引き金を真偽値の旗ではなく**在り方（値の有無）**で書き、`validate` が規則の例の表を評価器に当てて照合する。同じ規則が Cortex-M0+ の命令列でも例の表どおりに答える |
| 15 | [非機能要件からのインフラ構成](infrastructure-composition/README.md) | Goだけ | 固定した非機能要件シートから、対象（AWS・GCP・オンプレミス）別の構成案と構成図、CloudFormation・Terraform・CDKの骨格を作り、既存資産を読み戻す。判定は宣言表に基づき**測定ではない**。生成は配備ではなく、取り込みは権威の移転ではない |
| 18 | [対話的なデータ処理（notebook）](notebook/README.md) | Goだけ | Markdown の `tei` セルを順に実行し、表の変換・集約・統計・SVG 図・SQLite/PostgreSQL の読み取りを積む。`-repl` の対話、`.ipynb` の読み書き、1 表 1 シートの XLSX、読み取り専用 CLI の表化、単体で動く分析アプリ、再現可能な `-promote` 成果物を見る。**実 Excel/LibreOffice の印刷・実 PDF 閲覧器は受領範囲外** |
| 18 | [標準業務部品の適用と個別化](standard-components/README.md) | Goだけ | 一つのプラグイン標準部品（ログイン）を、二つのApplicationが別々のBindingで使う。共通の意味Data、案件ごとのDatabase alias・時計・optional項目の差を`tei standard-bindings`で読み、`resolved`と`partial`を区別する。**実Plugin・実DB・認証・Effectは未確認** |
| 19 | [設計資産をフィーチャ単位へ広げる三つの段階](project-index/README.md) | Goだけ | 単一の`*.tei.md`（未索引）、索引一枚、親子三枚のWorkspaceを並べ、`tei project-index`の`mode`・読み順・宣言/観測参照・`-trace sales`の経路を比べる。**意味の受理・Build・実行は未確認** |
| 21 | [需要・在庫・入荷・供給回答を組み合わせる（supply-coverage）](supply-coverage/README.md) | Goと出荷CLI・実HTTP | 供給者A/Bが同一公開契約に各自の非公開在庫で答え、消費側の不足算術は未取得を確定不能にする。識別3組（品目・単位・要求版）の食い違いと期限切れ引用符は消費側の明示対応が拒否し、発注は別Operationでeffectcommitの確定証跡（同一ID再送はreplayed）を運ぶ。供給者Aの故障はBへ無条件切替しない。**不足算術は出荷Operatorに無く消費側参照実装。実DB判定は未実施** |
| 20 | [公開契約として遠隔に問い合わせる（remote-supply）](remote-supply/README.md) | Goと出荷CLI・実HTTP | 業務Operation（capability＋command pattern＋`bind http-api`＋environmentのsecret）から `operation-api` が経路・型・security方式名を導出し、その公開文書を `external-contract` が取込み、`external-call` が実HTTPで送出・照会・再実行をjournalで判定する。`tools/reference-remote-supply` は**公開文書だけ**を見る供給側の実装。`composition` の同一契約をlocal実装と遠隔実装で満たす対比も試験で固定。**2xxは外部効果の証拠ではない。単位・期間・相手先の業務意味は文書が述べない** |
| 21 | [標準業務部品を意味で合成する](standard-component-composition/README.md) | Goだけ | 項目群のData scope、同一部品・部品間のalias（1属性を共有）、`requires`による部品間接続、機能が名指すCapability/Pattern/Validationの合成を`tei standard-bindings`で読み、診断0件・`resolved`と`partial`・補完候補を確かめる。**実Plugin・実DB・認証・Effect・呼出しは未確認** |
| 22 | [要求を満たせない実行環境では計画が段の手前で止まる（guarded-detail-plan）](guarded-detail-plan/README.md) | Goだけ | 能力が `detailGuard digest`・`receipt required` を**束縛への要求**として宣言し、`tei run-plan` が満たせない実行環境では開始しないと述べ、停止位置と満たせない宣言を名指す。**要求を満たす側の実行・実DB・認可は範囲外** |
| 23 | [通常の cron から計画を起動する（cron-run-plan）](cron-run-plan/README.md) | Goだけ | 起動は Host・cron、実行の同定と記録はTEIという分担を示す。同じ会計月を指定すると、完了済みの run key は別の日付でも拒否される。別の会計月なら別の run key になる。**preflight のみ。実行・排他・期限・休日・catch-upは範囲外** |

## 投影コマンドを実演する例

`tei` の読取り専用投影は、それぞれを実演する例を持っています。**どの例でどのコマンドを走らせられるか**を次にまとめます。`tei <command> -h` が受け付ける引数を返します。

| コマンド | 実演する例 |
| --- | --- |
| `tei operation-api`・`tei application-api` | `../reference/workspace`（アプリケーション `order_entry`）、`remote-supply/`（`bind http-api` の結合から経路とsecurity方式名を導出） |
| `tei integration-surface` | `first-integration/`（同じトリガに2つの規則）、`stock-ledger/`（`in-transaction` 段の効果規則） |
| `tei event-envelope` | `xtea-lowcode/`（実 `hook` を宣言している唯一の例） |
| `tei data-linkage` | `stock-ledger/`（`postgres` の別名）、`../reference/workspace` |
| `tei external-contract`・`tei external-utilization` | 文書を読むので、`../tools/reference-tei-eki-contract/` の保持fixture、`remote-supply/published/` の公開文書を `-document` に渡す |
| `tei external-call` | `remote-supply/` の公開文書を `tools/reference-remote-supply` の実HTTPサーバへ送る（`go test ./tools/reference-remote-supply` が実argv・実終了コードで縦断する。**送信は試験内のローカルサーバに対してのみ**） |

**どれも読み取り専用です。** 投影は宣言を写すだけで、外部システムへの送信・接続・呼出しは行いません。**「読める」と「使える」は別**であることは、各コマンドの `authorityLimits` が表明します。

`internal/operations` の `TestEveryProjectionRunsAgainstItsDemonstratingInput` が、この対応表の7投影すべてを実際に走らせて検査します。対応が変われば検査が落ちます。

## 例ごとの状態の読み方

TEIの文書では、状態を次の三つの言葉で書きます。

- **動く**：実際のデータベースか実際の画面で確かめた
- **試験だけ**：合成の入力や代役で確かめた
- **未実装**

上の表の「確かめられること」は、各例の README に書いた範囲です。例の README には、**その例で確かめられないこと**も並べて書いています。確かめていないことを動くと読み違えないでください。

## 例を増やすとき

- 例のディレクトリには必ず `README.md` を置き、この一覧の表にも一行足してください。一覧と実体がずれないことを `tools/repository-plan-check` の試験が検査します。
- README には、実行するコマンド、期待する出力の要点、**確かめられないこと**を書いてください。状態の語は上の三つから選びます。
- 正本の例を書き換える手順を書くときは、一時ディレクトリへ複製してから編集する形にしてください。正本を直接書き換える手順は、次の確認を壊します。

## 関連する文書

- [TEIを動かす](../docs/getting-started.md)：取得から動作確認までの全体的な手順
- [はじめての一変更](../docs/first-change.md)：実際のPostgreSQLから明細を読み、規則を一つ足す手順
- [到達点の入力と期待](../testdata/destination-order-change/README.md)：上の手順で使う入力と、実装から独立した期待

# 規程ガバナンスの製品CLI入口の設計判断（#8020）

## 位置づけ

規程ガバナンスの四つの問い——適用範囲、期限付き例外の被覆、規程変更の影響、事前検証——を、
製品CLIの共通契約で問える入口を決める。#8020の「状態: Owner判断待ち（設計判断）」に対する
判断をここに固定する。実PostgreSQLの記録読み取りは#8017、付与・失効のEffect実行は#8018が
所有し、この文書は入口の形だけを決める。新しいResolver・Engine・永続化は作らない。

## 決定

**第一候補は `tei decide` の拡張（`-record` と `-as-of`）とする。** 新しいサブコマンドは
作らない。

理由:

- `tei decide` は既存の決定表推論（`internal/decisiontable`）と封筒
  `tei.cli.decision/v1`、失敗コード（`DECISION_*`）、help grammar、`-format text|json`、
  読み取り専用の契約試験をすでに持つ。入口を足しても意味の正本が増えない。
- 四つの問いはいずれも「記録から事実を導き、宣言済みの決定表へ渡す」形であり、
  `-values`（事実を呼出し側が与える）と `-record`（記録から推論境界が導く）は
  同じ推論器の入力差でしかない。サブコマンドを分けると同じ推論器を二つの文法で
  公開することになる。
- `tei view -environment` は、ある規程の例外行に対して同じ表を当てる経路を既に持つ
  （#8017）。`decide -record` はその経路を「一つの記録・時点」に絞った入口であり、
  画面・ヘッダ明細の有無に依存しない。

### 採用しなかった案

| 案 | 採用しない理由 |
| --- | --- |
| 新しいサブコマンド `tei regulation`（4つの問いを子コマンド化） | 発見面・help・封筒・契約試験を二重に持ち、同じ推論器を二つの文法で公開する。`tei decide` の拡張で足りる |
| `tei view -environment` の拡張だけにする | 実DBの行・Environment・Patternが前提になり、「記録一つと時点」の問いをDB無しで答えられない。決定表の入口としても発見しにくい |
| Operation APIの投影を先に作る | 投影の契約（route:architect）が未固定。CLIの契約を先に固定し、APIは同じ意味を後から投影する |

## 事実の導出

- `-record <json>` は、決定表が読む入力名とは別に、**記録の属性**（`validFrom` 等）を
  キーに持つ一つの記録。`-as-of <YYYY-MM-DD>` は「いま」を明示する入力で、既定値は
  置かない（省略時は日付比較を `undecided` にする）。時計を暗黙に読まない。
- **事実の導出は推測しない。** どの入力がどの記録属性・演算子から導かれるかは、
  決定表の隣に宣言する（作業名: `fact` 宣言）。既存
  `internal/decisiontable` の演算子（`tei.presence.is-present`、`not after`、
  `within`、`tei.any.different-from`）を再利用し、新しい演算子・Engineは作らない。
- 宣言の無い入力は `-record` では埋めず、`undecided` のまま返す（`-values` で
  呼出し側が与えることはできる）。**宣言の無い事実を既定値で埋めない。**
- 記録や時点から読めない事実は `undecided` として返し、`false` にも `true` にも
  丸めない。**`undecided` を「義務なし」と表示しない。**
- 範囲一致（`exception_scope_matches`）のように別の記録・Environmentを要する事実は、
  この単位では `-values` で呼出し側が与える。DBからの導出は#8017の
  header-detail経路が所有し、`decide -record` はそれを再実装しない。
- `fact` 宣言の形式（演算子・属性・期間の読み方）は実装PRでレビューを受ける。
  この文書は入口と正本の置き場所を決め、宣言形式の詳細はそのPRに譲る。

## 封筒と非主張

- 封筒は既存 `tei decide` と同じ `tei.cli.*/v1`。新しい失敗コードは作らず、
  `DECISION_*` を再利用する。記録が読めない場合は既存の入力失敗として返し、
  決定表の答えにしない。
- 結果に `authorityLimits` を既存形で出し、次を明示する: 答えは判断であり実行許可では
  ない（`isApproval=false`）、実承認権限・署名・Host認可は別Owner、Effectの実行は
  #8018、記録の読み取りは#8017。
- README（`docs/decision-table-authoring.md` と例のREADME）にも同じ非主張を書く。

## 最小スライス（受入）

`examples/regulation-governance` の合成recordで、例外被覆の一問をCLIから答える。

| 入力 | 期待 |
| --- | --- |
| 承認済み・時点が期間内・範囲一致true | `exception-covers` |
| 承認日なし | `undecided`（`control-required` に丸めない） |
| 取消日が時点以前 | `control-required` |
| `-as-of` 省略で日付事実が必要 | `undecided` |

期待はモデルの表（`exception-coverage.tei.md`）から独立に書き、`go test ./cmd/tei` の
契約試験に載せる。`tei commands` の発見面・help・JSON封筒・text表示・読み取り専用は
既存 `decide` の試験を拡張して確かめる。実DB・Effect・Studio・Web・MCPはこの単位の外。

## 後続

- #8019: 変更影響は `decide` の変更種別表と、`reference-change-assurance` の
  共通変更packetで同じ変更IDを使う。入口は本設計と同じ `-record` を使う。
- #8018: Effectの実行と拒否分類。
- #8025 / #8052: 決定表のdomain証明とbrowseの決定適用は各Owner判断。

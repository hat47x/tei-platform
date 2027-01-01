# 規程ガバナンスの製品CLI入口の設計判断（#8020）

## 位置づけ

規程ガバナンスの四つの問い——適用範囲、期限付き例外の被覆、規程変更の影響、事前検証——を、
製品CLIの共通契約で問える入口を決める。#8020の「状態: Owner判断待ち（設計判断）」に対する
判断をここに固定する。2026-12-11時点の実装（#8206・#8389）に合わせて入口の契約を更新する。実PostgreSQLの記録読み取りは#8017、付与・失効のEffect実行は#8018が
所有し、この文書は入口の形だけを決める。新しいResolver・Engine・永続化は作らない。

## 決定

**`tei decide` の拡張（`-record`）を採用する。** 評価時点はモデルに宣言した非永続属性として
記録から渡す（Owner判断D、#8221、PR #8389）。新しいサブコマンドや `-as-of` フラグは作らない。

理由:

- `tei decide` は既存の決定表推論（`internal/decisiontable`）と封筒
  `tei.cli.decision/v1`、失敗コード（`DECISION_*`）、help grammar、`-format text|json`、
  読み取り専用の契約試験をすでに持つ。入口を足しても意味の正本が増えない。
- 適用範囲・例外被覆は「記録から事実を導き、宣言済みの決定表へ渡す」形であり、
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

- `-record <file>` は、決定表が読む入力名とは別に、**記録のcanonical属性ID**（例:
  `governance.exception.valid_from`）をキーに持つJSONオブジェクトを読む。評価時点は
  `governance.exception.evaluated_on`（`std.date`、非永続）を記録に一度だけ与える。
  未指定・空値の場合、時点を必要とする日付規則は `undecided`。時計・既定日を暗黙に読まない。
  `view -environment -input as_of=...` はContract Queryの別の供給境界である。
- **事実の導出は推測しない。** どの入力がどの記録属性・演算子から導かれるかは、
  決定表のmarkに `derives <input> from <rule> [<rule>...]` と宣言する（#8141、#8206）。
  既存の規則評価を使い、複数規則は三値ANDで結ぶ。第二の評価Engineは作らない。
  同じ決定入力を導出と `-values` の両方から与えることは拒否する。
- 宣言の無い入力は `-record` では埋めず、`undecided` のまま返す（`-values` で
  呼出し側が与えることはできる）。**宣言の無い事実を既定値で埋めない。**
- 記録にキーが無い（未取得）場合と、取得済みだが値が無い（空文字、null）場合を区別する。
  承認日のpresence規則では前者は `undecided`、後者は `false` となる。
  通常の日付比較に必要な値が未取得・nullの場合は `undecided`。
  ただし取消日の順序規則と厳密比較は `if present` により、取得済みnullなら成立し、未取得なら未決。
  **`undecided` を「義務なし」と表示しない。**
- 範囲一致（`exception_scope_matches`）のように別の記録・Environmentを要する事実は、
  この単位では `-values` で呼出し側が与える。DBからの導出は#8017の
  header-detail経路が所有し、`decide -record` はそれを再実装しない。
- 宣言形式と期間導出は #8206・#8389、承認日の境界は #8548 で実装済み。取消日の順序規則は #8612 で接続済み。評価時点との厳密な取消日比較も同じ記録導出に接続する。
  承認roleと要求roleの一致も規則にし、実DBの行と記録が同じ規則を使う（#8412）。SQLは承認と期間の真偽を計算しない。

## 封筒と非主張

- 封筒は既存 `tei decide` と同じ `tei.cli.*/v1`。新しい失敗コードは作らず、
  `DECISION_*` を再利用する。記録が読めない場合は既存の入力失敗として返し、
  決定表の答えにしない。
- 結果に `authorityLimits` を既存形で出し、次を明示する: 答えは判断であり実行許可では
  ない（`isApproval=false`）、実承認権限・署名・Host認可は別Owner、Effectの実行は
  #8018、記録の読み取りは#8017。
- 呼出し側から渡された記録の真正性・最新性・完全性、実運用の認可を保証しない。
  README（`docs/decision-table-authoring.md` と例のREADME）にも同じ非主張を書く。

## 最小スライス（受入）

`examples/regulation-governance` の合成recordで、例外被覆の一問をCLIから答える。

| 入力 | 期待 |
| --- | --- |
| 承認済み・取消日が取得済みで空・時点が期間内・範囲一致true | `exception-covers` |
| 承認日が取得済みで空（他の入力は確定） | `control-required` |
| 承認日が未取得（キー欠落） | `undecided` |
| 取消日が承認日より前 | `control-required` |
| 取消日が未取得（他の入力は確定） | `undecided` |
| 取消日が評価時点以前（他の入力は確定） | `control-required` |
| 取消日が評価時点より後（他の承認条件・期間・範囲が成立） | `exception-covers` |
| 評価時点属性が未指定で日付事実が必要 | `undecided` |

期待はモデルの表（`exception-coverage.tei.md`）から独立に書き、`go test ./cmd/tei` の
契約試験に載せる。`tei commands` の発見面・help・JSON封筒・text表示・読み取り専用は
既存 `decide` の試験を拡張して確かめる。実DB・Effect・Studio・Web・MCPはこの単位の外。

## 後続

- #8019: 変更影響は `decide` の変更種別表と、`reference-change-assurance` の
  共通変更packetで同じ変更IDを使う。変更影響の製品CLI入口は未実装であり、既存Operation等の契約との整合を別途確認する。
- #8018: Effectの実行と拒否分類。
- #8025: 真偽値の組み合わせの証明は `tei validate` に実装した（`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md` 第112節）。
- #8052: browseの決定適用はOwner判断。

# 変更影響を現行CLIで説明できるか（合成Workspaceの3対照）

基盤開発者が一つの設計項目を変えるとき、**何が変わり／変わらず／再生成・再検証すべきか**を、新機構なしの既存CLIで判断できるかを確かめた。3対照は main `144046f13` で観測し、改名の修正は main `5e3658c60`（#9291 の分岐点）の上で作った。再現は次の1コマンド。合成Workspaceと期待値は [`cmd/tei/cli_change_impact_test.go`](../../cmd/tei/cli_change_impact_test.go) にある。

```powershell
go test ./cmd/tei -run 'TestChangeImpact|TestRenameApply' -count=1
go test ./internal/sourceedit ./tools/reference-lsp-readonly-adapter -count=1
```

#9285（旧: 3対照と、改名適用の旧欠陥を**期待値にした**特性試験）の証拠は、この PR に引き継いだ。3対照の試験と本文は #9285 の現 head と同じで、違いは旧欠陥の特性試験を、修飾子を保つことを要求する回帰試験（`TestChangeImpactApplyKeepsTheQualifierInUsage`）へ置き換えたことだけ。旧欠陥を期待する試験は引き継がない。

- 合成Workspace: [`examples/shop-catalog`](../../examples/shop-catalog)の写しに、表示名、別レコード `Quote`（`name`・`price` という同じ語を持ち `Product` を指す）、`shop.product.price` を引用する説明文を足したもの。試験が実行時に組み立てる。
- 使った既存機構: `rename-plan`、`validate`、`inspect`、`trace -scope semantic`、`desired-schema`、`target -plan`。計画段階で Source と公開済み生成物が変わらないことは、ツリーのハッシュ比較で確認した。適用は一時コピーでだけ試した。
- Issue本文の機能は実装と見なしていない。`project-index -trace -generation`（#9016）は **main に無い**（`-generation` フラグ自体が未実装、PRはOPEN）。#950 は Source を忠実に読む adapter の話で、本試験の対象ではない。#1143 は設計候補で CLI は無い。

## 対照1: 表示名だけ（`display "商品名"` → `"品名"`）

| 項目 | 内容 |
| --- | --- |
| 期待 | 表示は変わる。業務キー、型付き参照、物理スキーマ、生成物は不変 |
| 実測 | `inspect` の `display` だけが変わる。候補キー、`trace` の辺、`desired-schema` は同一。`target -plan` は 7ファイル全て kept（added/removed/changed が 0）。Source は無変更 |
| 未観測 | 画面・帳票へ実際に出る表示（`view` は DB が要る）。生成物の実行 |
| 修正候補 | 入力記録の digest は動く（Source全体の版を含むため）。digest だけで「再生成要」と読むと過大判定。判定は `target -plan` の diff を正とする、と出力に添える |

## 対照2: 参照される定義名（`shop.product.price` → `listPrice`）

| 項目 | 内容 |
| --- | --- |
| 期待 | 追随できる明示参照と追随できない箇所を見分ける。`Quote.price`・説明文は誤更新しない。原本と編集候補を分ける |
| 実測 | `rename-plan` は宣言1件だけを計画し `complete=false`、15件を `uncovered` に並べる。`-apply` は `incomplete_plan` で拒否し原本は無変更。宣言だけ直した写しは `validate` が `has no item "price"` で検出する。追随する明示参照（永続化・問い合わせ・規則・規則内の例の表見出し）だけ直した写しは `validate` が通り、物理スキーマは不変、`target -plan` は 1 added / 1 removed / 1 changed。`Quote.price` は不変 |
| 未観測 | SQL列名・説明文を人が直すべきかの判断。生成物のビルドと実行。実DBでの問い合わせ |
| 修正候補 | 下記の「最初に判断不能になる箇所」。適用の欠陥は修正済み（「欠陥（修正済み）」と「旧CLIの再現記録」） |

**最初に判断不能になる箇所**: `uncovered` は綴り（`text` が qualified か宣言綴りか）しか持たず、「何の出現か」を持たない。同じ配列に、追随すべき qualified ID（永続化・規則）、追随できない物理列名・SQL、説明文、別項目 `Quote.price`（unqualified の宣言）が混ざり、人が1件ずつ読み分けるほかない。`trace` は規則→属性の辺を持つ（試験で固定）が、問い合わせの結果列→属性の辺は持たない（試験で固定）。規則内の例の表見出しの辺は、辺の一覧に現れないことからの推定で、個別には未固定。
**最小の一手**: `UncoveredOccurrence` に、その範囲が他の主題の索引済みの宣言・参照と一致するかを足す（`Quote.price` の宣言は索引にあるはずだが、`rename-plan` 経由では未観測の推定）。SQL・説明文との区別は索引だけでは付かず、その部分は人の判断として残る。新しい索引や編集器は要らない。

**欠陥（修正済み）**: 完全な plan の `-apply` は、qualified ID の使用箇所に新しい名前だけを書いた（`attribute sales.order.quantity` → `attribute orderedQty`）。camelCase の新名では Source が `PARSE_ERROR` になった。修正後は、計画が占める場所ごとに `replacement` を持ち、使用箇所は修飾子を保って最後の segment だけを新名の identity 形（`orderedQty` → `ordered_qty`）にする。適用前に一時コピーへ適用し、読込・検証・参照先の対応（旧主体が消え、新主体が定義と使用の同数を持ち、他の主体は不変）を確かめてから書く。LSP の経路も同じ `replacement` を使う（下の「独立確認」）。回帰試験は `cmd/tei/cli_rename_apply_regression_test.go`。未対応（今回の範囲外）: `uncovered` の分類、同じ綴りの別定義があるときの進め方（現行は不完全として拒否）、候補キー、画面・帳票・生成物の実行。

## 対照3: 業務キーの構成（`ProductKey {product_id}` → `{code}` と `{code, category}`）

| 項目 | 内容 |
| --- | --- |
| 期待 | 単なる改名とせず、操作の対象特定・生成物・物理スキーマのどこに響くかを示す。根拠が足りなければ自動確定しない |
| 実測 | `{code}`: `validate` は無警告、`desired-schema`・`target -plan`・`trace` の辺はすべて不変（`code` に unique が偶然あるため）。`trace` は `semantic-candidate-key` を `UNSUPPORTED_SUBJECT_KIND` で拒む。`{code, category}`: `validate` が `CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE`（保存側が一意性を担保しない）を警告。スキーマは自動では変わらない |
| 未観測 | 操作の対象特定（誰がこのキーで行を指すか）。`Quote.product` がどのキーで `Product` を指すか。`target` は規則しか生成しないので、生成物への影響そのもの |
| 修正候補 | 物理スキーマへの影響は既存の警告で拾えるが、**操作・参照への影響は何も言わない**。最初に判断不能になるのは「このキーを使う操作と関係」を引く段。最小の一手は `trace` が候補キーを主題として受け、`field` の使用と、関係の指す先を辺として出すこと。キー変更を計画する別機構は作らず、辺が無いことを「未確認」と出す |

## 結論

- 表示名変更は、`target -plan` が返す規則7ファイルが全て kept（変わらない）ことまで言い切れる。画面・帳票・生成物の実行は未観測。
- 定義名変更は、計画と適用拒否、宣言漏れの検出までは働く。IDが変わる改名の合格条件は、置換されたことではなく、適用後の再索引で使用箇所が修飾子を保ち意図した定義に解決されること（完全な計画の適用は満たす。欠陥は修正済み）。**追随の可否を人に渡すための分類**が最初に欠ける。
- キー変更は、物理スキーマへの警告だけが働き、操作・参照への影響は判断できない。
- 生成入力までの追跡（#9016）は main に無いため試験していない。生成物の動作・候補の適用結果・実DBは確認していない。

## 証拠の区分（#9291 の再確認）
- 表示名だけの変更で不変だった証拠は、`target -plan` が返す**生成物7ファイルが全て kept**（added/removed/changed が 0）であること、`desired-schema`・候補キー・typed edges が同一であることに限る。`TestChangeImpactDisplayNameOnly` を #9291 の最終 tip でも実行し、通った。
- 別に記録する（今回は観測していない）: 候補キー**構成**の変更の影響、画面・帳票への波及、生成物の実行（PostgreSQL が無く、実行時の読取は未観測）。
- 改名適用の証拠は別: 明示参照が意図した定義を指すことは、`cli_rename_apply_regression_test.go` が索引の範囲のバイトを直接読んで確かめる（宣言1・使用は修飾名どおり）。

## 旧CLIの再現記録（固定SHA）
修正前の挙動は、main `5e3658c60`（#9291 の分岐点、修正を含まない）の CLI で観測した。

```powershell
# 5e3658c60 からビルドした CLI。<dir> は下の合成Workspace
tei rename-plan -workspace <dir> -subject-kind semantic-attribute -subject-id sales.order.quantity -new-name orderedQty -apply   # exit 0（適用された）
tei validate -workspace <dir>
```

合成Workspace: `semantic/sales/order.tei` に `data Order { attribute orderId type std.identifier  attribute quantity type std.integer }`、`semantic/sales/validation.tei` に `validation sales.order.quantity_positive positive { attribute sales.order.quantity }`。

| CLI | 適用後の使用箇所 | `validate` |
| --- | --- | --- |
| main `5e3658c60`（修正前） | `attribute orderedQty` | `PARSE_ERROR invalid canonical id "orderedQty"`（validation.tei:4:15） |
| #9291 の修正版 | `attribute sales.order.ordered_qty` | ok |

camelCase の新名で観測した結果を、全ての綴りへ一般化していない。回帰試験は新名6種（`orderedQty` `OrderedQty` `ordered_qty` `qty2` `orderQTY` `amount`）で、使用箇所の綴りを索引の範囲のバイトから直接確かめる。

## 独立確認: CLI の適用と LSP の編集候補（`rename_cli_agreement_test.go`）
同じ合成入力（無関係な定義 `Invoice.quantityBilled` と、それを説明するコメントを含む）に当てた。

LSP の `textDocument/rename` が返すのは計画であり、WorkspaceEdit ではない。`planToWorkspaceEdit` に製品コードの呼出し元は無く、VS Code で実際に適用するのはクライアントの `applyPlan.ts` である。`applyPlan.ts` には全出現へ `to` を書く同じ欠陥があり、各出現の `replacement` を書くよう直した（`replacement` が無い計画は拒否。`extension.test.mjs`）。実エディタ（VS Code 1.91.0、Windows）でも、別ファイルに使用箇所を持つ改名の適用と、下の拒否を確かめた（`e1-editor.test.ts`）。

| 場合 | CLI（`-apply`） | LSP の編集候補（`planToWorkspaceEdit`） |
| --- | --- | --- |
| ID が変わる通常改名（`quantity` → 上の6綴り） | 適用。宣言は新綴り、使用は修飾子つきの新 ID、無関係な定義・コメント・規則名は不変、`validate` ok | 編集候補を当てた木が、CLI の木とバイト単位で一致。両方の木の再索引で、宣言1・使用1が新 ID に解決 |
| ID は同じで綴りだけ変更（`orderedQty` → `OrderedQty`）、使用箇所あり | **拒否**（`no_replacement`: 使用箇所に新しい綴りが無い）。Source と既存生成物は不変（ハッシュ） | **拒否**（`applicable: false`、同じ `no_replacement`） |
| 同上、使用箇所なし | 適用。ID は不変、`validate` ok | この試験では未観測 |
| 計画は完全だが、適用結果が検証に落ちる（data `Order` → `Purchase`。外の規則が属性を旧 identity で参照） | `verification_failed` で拒否。Source と既存生成物は不変（ハッシュ） | **拒否**（`applicable: false`、同じ `verification_failed`） |

- **保留（別課題）**: #3788 の 2026-12-01 コメント「改名の意図と生成名変更を分離する」は、表示名・表層シンボル・canonical ID・対象の物理名の変更を別の変更候補として示し、同じ ID になるシンボル変更は別の診断とする。[`DSL_NEUTRAL_UNICODE_AUTHORING_AND_SAFE_AI_2026-11.md`](../../plan/design/DSL_NEUTRAL_UNICODE_AUTHORING_AND_SAFE_AI_2026-11.md) §9.2 は、Source のシンボル改名を意味を保つ**候補**と呼ぶ。どちらも、適用を許すか拒むかは決めていない。使用箇所ありの拒否は Source を変えないので、この PR では変えない。許すと決めるときの推奨は、共有の `ApplyRename` で置換後が現在の文字列と同じ出現を書かずに飛ばし、一時コピーの検証はそのまま通すこと。拒否メッセージ（`has no new spelling`）は、この場合の理由として分かりにくい。
- **書いてよいかは、両方の経路が同じ検証で決める**（`sourceedit.VerifyRename`）。独立レビュー（#9317）の指摘を受けて、CLI だけにあった適用前検証を LSP からも呼ぶようにした。LSP は計画を `applicable` と理由つきで返し、VS Code のクライアントは `applicable` が `true` の計画だけを書く。
- **「何も書かずに拒否」の保証範囲**: 不完全な計画、ID の衝突、不正な新名、同じ ID の宣言の重複（`quantity` と `Quantity`）、改名前から検証に落ちる Workspace、外側の参照が残る data 改名は、どちらの経路でも書かれない。エディタ経由では、開いている本文が保存済みと違う場合、BOM 付きの場合、計画の後で Workspace が変わった場合も書かない。
- **保証しないこと**: 確認の直後から書込みまでの間に入った同時編集。CLI もエディタも、確認と書込みは不可分ではない。

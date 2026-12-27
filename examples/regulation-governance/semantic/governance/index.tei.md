# 規程ガバナンス

組織規程・業務方針・内部統制・適用範囲・期限付き例外・承認を、TEIの既存の
意味モデルで書いた作業領域です。規程が記録として満たす形は規則が述べ、
適用範囲と例外の被覆は決定表が述べます。

<!-- tei: feature governance -->
| item | value |
| --- | --- |
| title | 規程ガバナンス |
| summary | 規程・条項・方針・統制・適用範囲・期限付き例外・承認の意味と、例外が義務を覆うかを決める決定表。 |
| entry | regulations.tei |
| entry | governance-rules.tei.md |
| entry | operators.tei.md |
| entry | applicability.tei.md |
| entry | exception-coverage.tei.md |
| entry | change-reverify.tei.md |

## 読み順

`entry` を書いているのは、順序自体が設計判断だからです。所有ファイルから
パス順に導出すると `applicability` から始まり、何を縛る規則なのかが先に来ません。

1. `regulations.tei` — 型と記録の形。規程・条項・方針・統制・適用範囲・例外・承認。
2. `governance-rules.tei.md` — 記録が満たすべき形。期間の終わり、承認の日時、承認者の別人性。
3. `operators.tei.md` — 決定表が読む入力の型。
4. `applicability.tei.md`／`exception-coverage.tei.md` — 適用範囲と例外被覆の決定表。
5. `change-reverify.tei.md` — 変更の種別ごとに、次に何を確かめ直すか。

規則は「記録の形」を、決定表は「判断」を述べます。二つは別の種類の宣言であり、
`tei project-index` はどちらも同じ単位の所有ファイルとして示します。

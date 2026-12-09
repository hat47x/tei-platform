# 宣言の対応関係を試す例（declaration_correspondence）

意味の宣言と保存の宣言が**同じ事実を別々に述べ、食い違える**二つの形を、一つの Workspace で確かめる例である。`tei validate` が二つの警告を出す。

## 何が警告になるか

```powershell
tei validate -workspace examples/declaration-correspondence
```

| 警告 | どの宣言の組が食い違うか |
| --- | --- |
| `REQUIRED_NOT_CARRIED_BY_STORAGE` | `Ticket.customerId` は意味で `required`（必須）なのに、保存の列は `optional`（NULL を註す）。**DB は意味が必須と言う値の欠けを受け入れる** |
| `ON_DELETE_NOT_CARRIED_BY_STORAGE`（Invoice） | `Invoice` の関係は `on-delete cascade` を宣言し、外部キー `invoices_customer_fk` は `restrict` を宣言する——**物理層が運ぶのは別の方針** |

## 何が警告にならないか

- `Ticket` の外部キー `tickets_customer_fk` は `on-delete cascade` を宣言し、関係の宣言と同じ方針を運ぶ。**運搬された宣言は警告しない**——対応関係の検査は「運搬された」ことを名指しして黙る。
- 顧客（親）の列は `required` で、意味は何も要求していない。**保存が意味より厳しいのは警告しない**——レガシー表の制約など、意図的な厳しさでありうるためである。

## 実行の前提

この Workspace は宣言の対応関係を確かめるためのものであり、PostgreSQL への適用は求めない。`tei validate` の警告はエラーではなく、意味の宣言が物理で強制されないことを名指す。

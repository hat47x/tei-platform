# 未使用の6面（operation-contract・operation-form・consumer-impact・release-graph・solution-release-graph・migration-fingerprint）の必須フラグ・拒否・既知実体を実CLIで検証した（2026-12-02、第124ラウンド）

- 判定: **欠陥は見つからなかった。** 実測した主張はすべて成立した
- 前段: [第123ラウンド](../TEI_DOGFOODING_ROUND123_REA_COMPARE_REFUSAL_VALUES_2026-12-02/README.md)
- 状態: **`tei commands` に載らない6面でも、必須フラグ・canonical ID・未知 entity の拒否は名前を挙げていた。**

## 1. 目的

`tei commands` の `selected-read-only-commands` に**載らない**面のうち、私がまだ使っていなかった6つを検証した。これらは `-h` が「not in the read-only discovery catalogue」と答える面である。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `6a623b926`（`origin/main`） |
| CLI実行物 | `sha256:5d7e173a155a33123c6c7d0b2e61bb96ab832983458e68fd45094d60e784c840` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（すべて成立）

### 必須フラグは名指しされる

引数なしで呼ぶと、**6面すべてが欠けているフラグを名前で挙げた**:

| コマンド | 拒否 |
| --- | --- |
| `operation-contract` | `operation-contract requires -operation` |
| `operation-form` | `operation-form requires -operation` |
| `consumer-impact` | `-database, -version and -deployment are required` |
| `release-graph` | `-application and -version are required` |
| `solution-release-graph` | `-solution and -version are required` |
| `migration-fingerprint` | `-database and -version are required` |

**Workspace が無い場合も6面すべてが `exactly one of -workspace or -world is required` で、2つの選択肢を并べた。**

### canonical ID の拒否は受入パターンを名指し

`sales-core`（ハイフン入り）を渡すと:

```text
invalid -database: invalid canonical id "sales-core" (each dot-separated segment must match [a-z][a-z0-9_]*)
```

**何を許すか（`[a-z][a-z0-9_]*`）まで言う。**

### 未知の entity は identity を名指し

| 入力 | 拒否 |
| --- | --- |
| `consumer-impact -database sales_core -version 1.0.0` | `unknown database release sales_core@1.0.0` |
| `migration-fingerprint -database sales_core -version 1.0.0` | `unknown migration 1.0.0 for database sales_core` |
| `migration-fingerprint -database no_such_db` | `unknown migration 1.0.0 for database no_such_db` |
| `migration-fingerprint -version 9.9.9` | `unknown migration 9.9.9 for database sales_core` |

**database が存在しない場合も version が存在しない場合も、同じ形で identity を并べる。** どちらの側が無いかは message から判る。

### release-graph は理由付きで断定を避ける

```json
{
  "application": "order_entry",
  "version": "3.7.0",
  "nodes": [...],
  "edges": null,
  "deployable": false,
  "reasons": ["database state unavailable: master_data", "database state unavailable: sales_core"]
}
```

**`deployable: false` を断定せず、`reasons` が「なぜ判定できないか」を2件並べる。**

## 4. 記録だけ残す観測

`release-graph` は **bare JSON**（`schemaVersion` を持たない）を出す。`world` も bare write であり、その理由は `isResultEnvelopeCommand` のコメント（`cmd/tei/cli_result.go:90-96`）に GitHub の #2354 として記録されている。**`release-graph` にも同種の記録があるかは確認していない。**

ただし `release-graph` は `tei commands` に載らず、`-h` も「not in the read-only discovery catalogue」と明示するため、**envelope 契約の外にあることを自分で宣言している。** この観測は欠陥として起票しない。

## 5. NOT RUN

- `operation-contract`・`operation-form` の成功経路（`-operation` に有効な operation ID を渡すところまで進めていない）。
- `consumer-impact`・`migration-fingerprint` の成功経路（存在する database release / migration を使っていない）。
- `solution-release-graph` の成功経路。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 6. 位置付け

**「catalogue に載らない面も、拒否の質は同じか」を確かめた回**である。載らない6面すべてが、**欠けているフラグ・許すパターン・未知の identity** を名前で挙げていた。**載らないことは発見性の問題であり、拒否の質の問題ではない**ことが確認された。

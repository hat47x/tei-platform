# 一覧（browse Pattern）を実DBから読む経路の不足

- 状態: 実装前設計（不足の記録。経路は未実装）

## 役割

この文書は、**`browse` Patternを実PostgreSQLから読む経路が製品CLIに無い**という不足を、Issue本文だけでは一つにまとまらない形で記録する。**新しい設計案を採用する文書ではない**——読者が「今どこまで動き、どこが動かないか」を一箇所で確かめられるようにするための記録である。

## 正本との関係

- **作業の進行状況と完了条件は GitHub Issue を正本とする**（本節が扱うのは#2586・#1119の周辺）。
- **採用した設計判断は ADR を正本とする**（`browse` の所有境界は [ADR-0017](../adr/0017-application-pattern-ownership.md)、authoring source は [ADR-0018](../adr/0018-application-pattern-authoring-source.md)）。
- **現行実装の構成は [`docs/architecture.md`](../../docs/architecture.md) を正本とする。** 本文書はその説明を複製せず、**不足している経路だけ**を扱う。
- **実装状況は [`docs/status.md`](../../docs/status.md) を正本とする。** 本文書の状態欄は文書自身の性格だけを述べる。

## 対象範囲

扱う: `browse` Pattern の**実DB読み取り**が、製品CLI・参照Consumer・Host のどこで成立し、どこで成立しないか。

扱わない: `browse` の意味論（ADR-0017/0018 の範囲）、画面の見た目、他 Pattern 種別の実DB読み取り。

## 現在の結論と状態（2026年12月2日に実測）

**`tei view -environment` は `browse` Pattern を実DBから読まない。** 実測:

```text
$ go run ./cmd/tei view -workspace reference/workspace \
    -application order_entry -pattern order_entry.recent_orders \
    -environment development -format json
{"schemaVersion":"tei.cli.view/v0","ok":false,…,
 "error":{"code":"VIEW_EXECUTION_FAILED",
          "message":"Pattern order_entry.recent_ordersはheader-detailではありません: browse"}}
```

**拒否する箇所は一箇所ではない。** 同じ `browse` を二つの入口がそれぞれ `header-detail` を前提にして拒む。

| 入口 | 拒否する位置 | 拒否の文言 |
| --- | --- | --- |
| Environment 経由の読み（`readEnvironmentRows`） | `internal/driver/header_detail_contract_query.go` の `ResolveHeaderDetailContractQuery` | `Pattern …はheader-detailではありません: browse` |
| 画面投影（`applicationview`） | `internal/applicationview/header_detail.go` の `BuildHeaderDetail` | `application pattern …はheader-detailではありません: browse` |

**画面投影の拒否は試験で固定した（2026年12月2日、`TestAHeaderDetailViewRefusesABrowsePattern`）。** 変異確認済み——`BuildHeaderDetail` の種類の検査を外すと、`header-detail pattern …のrelation が見つかりません` という**別の理由**で落ちる（種類ではなく中身の不足を答えるようになる）。**この検査を外すと、browse Pattern の上に header-detail の投影を組み立て始める変更が、このリポジトリの全試験を通ってしまう。**

**Environment 経由の読みの拒否（`ResolveHeaderDetailContractQuery`）の理由の文も試験で固定した（2026年12月2日、`TestTheEnvironmentReadRefusesABrowsePatternForItsKind`）。** `ResolveHeaderDetailContractQuery` は先に `ResolvePattern` を呼び、そのエラーをそのまま返す。**Query を持たない `browse` Pattern は `browse Pattern …のQueryを解決できません` で止まるので、種類の検査に届くのは自分の Query が解決する `browse` Pattern だけである。** その Pattern に対して返る文は `Pattern …はheader-detailではありません: browse` で、**Pattern 名・`header-detail`・実際の種類 `browse` の三つを含む。** 変異で確認した——種類の検査を外すと解決が返り、文言から `header-detail` を消すと試験が落ちる。

### 動く経路（製品CLIの外）

- **参照Consumer** `tools/reference-browse-read` は `browse` Pattern を一つのPostgreSQLから読む（`schemaVersion: tei.reference-browse-read.v0`、`-confirm-isolated` で使い捨てDBを要求）。**これは `tei` CLI ではない**ことをその scope 文が明記している。
- **Driver 層**には `ExecuteBrowseQuery`（`internal/driver/query_execution.go`）があり、`browse` Pattern の Query・Datasource・Executor を受け取って実行する。**層としては存在する**。
- **画面投影** `applicationview.BuildBrowse` は存在する（`--environment` を付けない `tei view` では `browse` を投影できる）。

### 動かない経路

- **製品CLIの実DB読み**（`tei view -environment`）。上の実測のとおり。
- **Environment の binding に `browse` 用のものは無い。** 参照Workspaceの environment が持つのは `contract-query-executors/` の3件（`customer-find-by-id`・`order-line-find-by-order`・`order-line-find-by-order-from-day`）だけで、**いずれも header-detail 用**である。

## この不足が防ぐ失敗

**`browse` を実DBで読めないことは、実装の欠落としてではなく「できないもの」として扱われてきた。** 在庫台帳の例（`examples/stock-ledger`）は README にこう書いている。

> **一覧（browse Pattern）の実DB読み取り**: `tei view -environment` は header-detail Pattern だけを読み、browse Pattern は `Pattern ... は header-detail ではありません: browse` で拒否する。一覧を実DBから読む製品CLI経路は無く、参照ツール（`tools/reference-browse-read`）と第一Web Target だけが持つ。

**この記述は正しいが、正本ではない。** 例の README は「その例で確かめられないこと」を書く場所であり、**製品の不足を追跡する場所ではない**。Issue と本節がその役割を持つ。

## 根拠

- 実測（2026年12月2日、main `fa0884a3007` の実CLI）: 上の `VIEW_EXECUTION_FAILED`。
- `internal/driver/query_execution.go` の `ExecuteBrowseQuery`（browse の Query 実行は Driver 層にある）。
- `internal/driver/header_detail_contract_query.go:38` と `internal/applicationview/header_detail.go:164`（二つの拒否位置）。
- `internal/applicationview/browse_and_header_detail_boundary_test.go`（画面投影の拒否を固定する試験。変異で確認済み）。
- `tools/reference-browse-read/main.go`（参照Consumer の scope 文）。
- `examples/stock-ledger/README.md`（不足を書いている例の README）。

## 結論を出していない範囲

- **`browse` を製品CLIで読むべきかどうかを決めていない。** 「読めない」という事実の記録であって、**経路を足す判断ではない**。足すなら Environment の binding 形式（`HeaderDetailContractQueryBinding` に相当する browse 用の型）を決める必要があり、それは ADR と Issue の範囲である。
- **第一Web Target は `browse` を投影しない。** `tools/reference-first-web-target/projection.go` の `projectPattern` は `PatternReference`・`PatternHeaderDetail`・`PatternCommand` の case だけを持ち、**`PatternBrowse` の case が無い。** そして `browse` を名指す文字列は `tools/reference-first-web-target` の Go ファイルに無い（`git grep` で空）。**私は両方を読んで確かめた。**
- **`tools/reference-browse-read` は CI の2つの workflow が走らせる**（`.github/workflows/tei-ra1-browse-preexecutor-tests.yml` が `go test ./tools/reference-browse-read ./cmd/tei` と `go vet ./tools/reference-browse-read`、`.github/workflows/tei-ra2-browse-disposable-postgres.yml` が `-run '^TestBrowseReadAgainstDisposablePostgreSQL$'` を使い捨て PostgreSQL に対して実行する）。**私は2つの workflow の該当行を読んで確かめた。**
- **Environment 経由の読みの拒否文言も固定した**（`TestTheEnvironmentReadRefusesABrowsePatternForItsKind`、変異確認済み）。画面投影の側も固定済み（`TestAHeaderDetailViewRefusesABrowsePattern`、変異確認済み）。

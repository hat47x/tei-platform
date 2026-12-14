# 操作面の導出と、操作ごとの自律区分（設計候補）

- 状態: **提案中（未採用）**
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（標準CRUD・検索・保守画面）、[#1129](https://github.com/hat47x/tei-platform/issues/1129)（副作用規則）、[#1130](https://github.com/hat47x/tei-platform/issues/1130)（一括処理）、[#2144](https://github.com/hat47x/tei-platform/issues/2144)（業務日付と期間）、[#1803](https://github.com/hat47x/tei-platform/issues/1803)（設計成果物の導出）
- 関連文書: [業務副作用の段階・確定後効果・再試行の設計](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md)、[Application Pattern v1 設計](APPLICATION_PATTERN_V1_DESIGN.md)、[三視点の意味参照と変更影響](../design/CROSS_VIEW_TYPED_REFERENCE_CONTRACT_2026-10.md)、[全体構成](../../docs/architecture.md)
- この文書の役割: 個別設計（#1127・#1129・#1130・#2144・#1803）が共通に使う**読み方と導出の規約**を一か所に置く。個別の実行規則はそれぞれの正本へ置き、ここへ複製しない。

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 解決したい問題](#1-解決したい問題)
- [2. この文書が定めること・定めないこと](#2-この文書が定めること定めないこと)
- [3. 操作とは何か](#3-操作とは何か)
- [4. 操作面](#4-操作面)
- [5. 導出規則の契約](#5-導出規則の契約)
- [6. 未解決（gap）の分類](#6-未解決gapの分類)
- [7. 宣言と導出の優先順位](#7-宣言と導出の優先順位)
- [8. 自律区分](#8-自律区分)
- [9. 出力契約](#9-出力契約)
- [10. 実行時の照合](#10-実行時の照合)
- [11. 効果仮説と観測（#1973の基準）](#11-効果仮説と観測1973の基準)
- [12. 既存の設計との関係](#12-既存の設計との関係)
- [13. 非目標](#13-非目標)
- [14. 作業分解](#14-作業分解)
- [15. 未決（Owner判断が要る点）](#15-未決owner判断が要る点)
- [追記（2026-11-03）: 期間の状態](#追記2026-11-03-期間の状態)
- [追記（2026-11-07）: W3 の対応表を、観測できた三つの手掛かりから書く](#追記2026-11-07-w3-の対応表を観測できた三つの手掛かりから書く)
- [追記（2026-12-09）: W3（宣言と導出の優先順位）の実装](#追記2026-12-09-w3宣言と導出の優先順位の実装)

## 1. 解決したい問題

TEIの作業領域には、業務操作を作る材料がすでに揃っています。`data` と `relation` が対象を、`capability` が入出力と効果を、`validation` が前提を、`persist` が保存先を、`pattern` がアプリケーション上の意図を持ちます。にもかかわらず、次の三つができません。

1. **「このアプリケーションで何ができるか」を一か所で読めない。** 操作は五つの宣言に分散し、一覧・入力項目・実行可能な条件・押せる操作は、どれも明示されていません。
2. **「何が足りないか」が沈黙する。** `record` パターンは対象データを示すだけで、項目・検証・更新可能性については何も言いません。情報が足りなくても診断は成功し、実行して初めて失敗します。
3. **「人がいなくても実行してよいか」を毎回人が判断している。** 夜間の締め、ファイル取込、一括確定は同じ仕組みで実行されますが、何が無人で走ってよいのかは、コードを読むまで分かりません。

三つは別々の問題に見えて、原因は同じです。**操作が、意味の層で一級の単位になっていない。** 操作は `capability`（意味）と `pattern`（アプリケーション上の意図）と `validation`（前提）に分かれて存在し、それらを束ねた「操作」という読み取りがありません。

## 2. この文書が定めること・定めないこと

定めること。

- 操作を、既存の五つの宣言から**読み取る**規約（導出規則、来歴、未解決の扱い、決定性）。
- 宣言と導出が食い違ったときの優先順位と、その食い違いを隠さない方法。
- 操作ごとの**自律区分**（無人で実行してよいか）を、宣言された事実から導く規則。
- 導出結果を人と機械が読むための出力契約（`tei operation surface`）。

定めないこと。

- 新しい中核要素、新しい固定の列挙値、新しい正本。操作面は**導出されたビュー**であり、正本は既存の `data`／`capability`／`validation`／`persist` のままである（[ADR-0033](../adr/0033-core-and-plugin-subprojects.md)の方針と、#951が求める「中核に固定の列挙値を増やさない」制約に従う）。
- 実行時の意味。実行は既存の Capability 呼出し・Effect Fence・Business Result・Observation の経路を通る。操作面は実行経路を置き換えない。
- 画面の配置や見た目。提示は実行先の責務である。

## 3. 操作とは何か

**操作**（business operation）は、業務上意味のある一回の作用である。少なくとも次を持つ。

| 要素 | 内容 | 現在の持ち主 |
| --- | --- | --- |
| 対象 | どの `data`／`relation`／業務手順に対する操作か | `data`、`relation` |
| 種別 | 一覧・参照・登録・更新・廃止・実行・集計・取込・出力など | `pattern` の種別、`capability` の意図 |
| 入力 | 型付きの入力項目と、必須・任意 | `capability` の入出力、`data` の属性 |
| 前提 | 検証、状態、期間、権限 | `validation`、期間の宣言、`authorization` |
| 効果 | 何を create／update／delete するか | `capability` の `effect`、`persist` |
| 結果 | 業務結果（名前付きの結果を含む）と実行エラー | ADR-0020 |
| 観測 | 実行後に別の読取りで確かめる方法 | ADR-0023 |
| 来歴 | 宣言か導出か、どの規則と入力から得たか | この文書 |
| 自律区分 | 無人で実行してよいか | この文書 |

種別の一覧は**導出規則の語彙**であり、中核の固定列挙値ではない。プラグインは自前の種別を追加でき、標準の種別は規則の版で管理する。この区別を崩すと、#951が解消した「中核に列挙値が増え続ける」問題が戻る。

## 4. 操作面

**操作面**（operation surface）は、あるアプリケーションについて、意味から決まる操作の集合を、宣言・導出・未解決の区別を保ったまま並べたものである。

```text
受理済みの意味（data / relation / candidate-key / capability / validation / persist）
        │
        ├─ 宣言された操作      pattern（browse / record / reference / command / header-detail）
        │                      capability（入出力・効果・結果）
        │
        └─ 導出された操作      標準の操作（一覧・参照・登録・更新・廃止）
                               規則の版と入力の照合値つき
        │
        ▼
   操作面（読み取り専用のビュー）
        ├─ operations[]     各操作の要素・来歴・自律区分
        ├─ gaps[]           導出できなかった理由（空にしない）
        └─ conflicts[]      宣言と導出の衝突
```

操作面は**実行権限を持たない**。ここに載ったことは「実行できる」ことを意味せず、「この意味からはこの操作が読み取れる」ことだけを意味する。実行の可否は、既存の認可・Effect Fence・配備の判定が決める。

## 5. 導出規則の契約

導出は、次の契約を満たす決定的な関数とする。

```text
ruleId      規則の識別子（例: tei.operation-surface/standard-crud）
ruleVersion 規則の版（意味が変わったら上げる。互換のない変更は別IDにする）
fingerprint 規則集合と入力の照合値（同じ値なら同じ結果を要求できる）
```

各操作と各 gap は、少なくとも `origin` と `basis` を持つ。

- `origin`: `declared`（宣言のみ）／`derived`（導出のみ）／`overridden`（宣言が導出を置き換えた）。
- `basis`: どの入力（data の版、persist の版、規則の版）から導いたかを示す照合値。
- **標準の操作契約（`operation-contract`）の適用範囲**: `origin` が `derived` または `overridden` の操作だけから導出する。`origin=declared` だけの操作は設計意図であり、操作面では宣言と gap を保つが、標準契約は返さず理由（origin と「設計意図」）を返す（#8563）。個別の Query／Capability 契約は別の契約面である。
- `gap`: 導出できなかった理由の区分（6章）。

規則は次の性質を満たす。

1. **決定性。** 同じ受理済みの意味と同じ規則の版からは、同じ操作面（順序を含む）が得られる。ディレクトリの列挙順やマップの反復順を意味にしない。既存の [`internal/dependency.Derive`](../../internal/dependency/derive.go) が要件を導出するときと同じ規律である。
2. **非昇格。** 導出結果は正本ではない。受理・保存・実行の根拠にしない。正本を変えるには、既存の Shared Acceptance の経路（候補 → 確認 → 受理 → 再読込み → 適合確認）を通す。
3. **非隠蔽。** 導出できなかったこと、宣言と衝突したことを、空の結果で表さない。`gaps` と `conflicts` を必ず返す。
4. **入力の版への束縛。** 操作面は入力の照合値を持つ。実行時に照合値が変わっていれば、古い操作面で実行しない（7章）。

## 6. 未解決（gap）の分類

「導出できなかった」を一つの失敗にまとめると、次に何をすればよいか分からない。少なくとも次を区別する。

| 区分 | 意味 | 例 |
| --- | --- | --- |
| `missing-input` | 導出に必要な宣言がない | `persist` がないので更新操作を導けない |
| `missing-semantics` | 宣言はあるが、意味が決まっていない | 主キーも候補キーもないので一件参照を導けない |
| `conflict` | 宣言どうし、または宣言と導出が両立しない | 読み取り専用のデータソースに更新操作が宣言されている |
| `out-of-scope` | この規則の版では導出しないと決めている | 検索条件・並び替えは #1640（D2）の担当 |

`missing-input` と `out-of-scope` を混ぜると、未実装と対象外の区別が失われる。#1973の横断基準（合成データの成功を実環境の証拠にしない）と同じ理由で、この区別は表示だけでなく判定にも使う。

## 7. 宣言と導出の優先順位

- 宣言された操作は、同じ対象・同じ種別の導出された操作を置き換える。置き換えた事実は `origin=overridden` として残し、`overriddenBy` に宣言の識別子を持つ。
- 宣言が導出より**効果を増やす**場合は、効果の明示宣言を要求する。暗黙に効果を足さない。
- 宣言が導出を消すことはできない。消したい場合は、規則の対象外として明示する（`suppress` の宣言）。抑制も来歴に残す。
- 衝突（`conflict`）は自動解決しない。診断として返し、受理を止める。

## 8. 自律区分

自律区分は、**無人で実行してよいか**を示す。人が開発をどこまで自律的に進めてよいかを示す[ADR-0035](../adr/0035-autonomy-levels-and-verification-packets.md)のA0〜A4とは別の軸であり、混同しない。

| 区分 | 条件（すべて満たすこと） |
| --- | --- |
| `unattended` | 読み取り専用である。または、実行主体が環境に宣言され（サービス主体）、権限が呼出しごとの人の判断に依存せず、冪等の識別子が宣言され、人の判断を要する段階を含まない |
| `attended` | 実行主体が呼出しごとに決まる（利用者の資格情報で実行する） |
| `human-gated` | 人の判断・承認・例外判断の段階を含む、または含むかどうかが未解決である |

規則上重要なのは、**自律区分はフラグではなく、宣言された事実からの導出だ**という点である。`unattended` と書けるのは、環境にサービス主体が宣言され、冪等の識別子があり、人の判断段階がない場合だけである。判断段階が未解決なら `human-gated` に倒す（安全側）。「無人で動かしたい」という希望を宣言として受け付けない。

この規則は、#1130の一括処理、#2144の締め、#2145の取込み、#2020の提供形態のどれにも同じ形で適用できる。逆に、適用できない操作が見つかった場合は、その操作の意味が足りていない（何が人の判断かが書かれていない）ことを示す。

## 9. 出力契約

既存の読取りコマンド（`tei model catalog`）と同じ二段の型にします。CLIの外側が `ok`／`result`／`error` を持ち、`result` が操作面そのものです。

```console
$ go run ./cmd/tei operation surface -workspace reference/workspace -application order_entry
{
  "schemaVersion": "tei.cli.operation-surface/v0",
  "ok": true,
  "result": {
    "schemaVersion": "tei.operations.operation-surface/v0",
    "effect": "read-only",
    "application": "order_entry",
    "worldFingerprint": "sha256:...",
    "modelRevision": "sha256:...",
    "rule": {"id": "tei.operation-surface/standard-crud", "version": "v1", "fingerprint": "sha256:..."},
    "operations": [
      {"id": "order_entry.list.sales.order", "kind": "list", "target": "sales.order",
       "origin": "derived", "autonomy": "unattended", "effects": [], "basis": "sha256:..."}
    ],
    "gaps": [{"target": "sales.order", "kind": "update", "reason": "missing-semantics",
              "detail": "version attribute or expected-state comparison is not declared"}],
    "conflicts": [],
    "summary": {"operations": 1, "derived": 1, "declared": 0, "unattended": 1, "gaps": 1},
    "authorityLimits": [
      "operation-surface-is-a-derived-read-only-projection",
      "operation-surface-is-not-execution-authority",
      "derived-operations-do-not-create-canonical-elements",
      "autonomy-class-does-not-grant-runtime-authority"
    ]
  }
}
```

型の骨格（[`internal/operations/model_catalog.go`](../../internal/operations/model_catalog.go) の `ModelCatalog` と同じ作りにします）。

```go
// OperationSurface is a read-only, target-neutral derivation over the accepted
// meaning. It is a completeness and navigation aid, not an execution authority.
type OperationSurface struct {
	SchemaVersion    string            `json:"schemaVersion"` // tei.operations.operation-surface/v0
	Effect           string            `json:"effect"`        // read-only
	Application      string            `json:"application,omitempty"`
	WorldFingerprint string            `json:"worldFingerprint"`
	ModelRevision    string            `json:"modelRevision"`
	Rule             SurfaceRule       `json:"rule"`
	Operations       []Operation       `json:"operations"`
	Gaps             []SurfaceGap      `json:"gaps"`
	Conflicts        []SurfaceConflict `json:"conflicts"`
	Summary          SurfaceSummary    `json:"summary"`
	AuthorityLimits  []string          `json:"authorityLimits"`
}

type SurfaceRule struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
}

type Operation struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`   // list, read, create, update, retire, ...
	Target        string   `json:"target"` // canonical ID
	Origin        string   `json:"origin"` // declared, derived, overridden
	OverriddenBy  string   `json:"overriddenBy,omitempty"`
	Inputs        []string `json:"inputs,omitempty"`
	Preconditions []string `json:"preconditions,omitempty"`
	Effects       []string `json:"effects,omitempty"` // create:<data>, update:<data>, ...
	Autonomy      string   `json:"autonomy"`          // unattended, attended, human-gated
	Basis         string   `json:"basis"`
}

type SurfaceGap struct {
	Target string `json:"target"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"` // missing-input, missing-semantics, conflict, out-of-scope
	Detail string `json:"detail"`
}
```

契約上の条件。

- 失敗時は `{"schemaVersion": "...", "ok": false, "error": {"code": "...", "message": "..."}}` を返し、成功時と形を変えない（[#2354](https://github.com/hat47x/tei-platform/issues/2354)）。
- `authorityLimits` を必ず載せる。操作面が実行権限や正本でないことを、受け取る側が読めるようにする。
- 出力は秘密情報・業務データの値・内部パスを含めない。識別子と理由だけを返す。
- `gaps` は件数ではなく内容を返す。空配列は「未解決がない」ことを意味し、「調べていない」ことを意味しない。
- `tei commands` の一覧へ `operation surface`（read-only）を追加する。

## 10. 実行時の照合

操作面を実行の根拠にしない代わりに、実行時に次の照合を行う。

1. 実行しようとする操作が、現在の受理済みの意味から導かれる操作面に存在するか。
2. 操作面の `basis` が、現在の意味の照合値と一致するか。
3. 一致しない場合は実行せず、`OPERATION_SURFACE_STALE` として停止する（暗黙に最新の意味で実行しない）。

この照合は、既存の `STALE_SNAPSHOT`（CLI C1）と同じ考え方である。実行のたびに操作面を再導出するのではなく、照合値の一致だけを確かめる。

## 11. 効果仮説と観測（#1973の基準）

新しい抽象を足すので、何が可能になり、どう観測し、効果がなければどう撤回するかを先に決める。

**可能になること。**

- 初めて作業領域を読む人が、`tei operation surface` の一件で「このアプリで何ができるか」「何が足りないか」「どれが無人で走るか」を読める。
- 画面・バッチ・成果物の導出が、同じ規則と同じ照合値から出るため、食い違いを機械で検出できる。
- 自律実行の可否を、コードではなく宣言から判定できる。

**観測。**

| 指標 | 測り方 | 現状の基準 |
| --- | --- | --- |
| 初回読解までの時間 | 作業領域を知らない人が、操作の一覧と未解決に到達するまでの時間 | 未測定（#1168のFirst Value UXと同じ計測方法を使う） |
| gap の検出数 | 既存の参照作業領域で、`missing-input`／`missing-semantics` が何件出るか | 未測定 |
| 実行時 drift の検出 | 意味を変えた後に古い操作面で実行しようとしたとき、停止できるか | 未測定 |
| 自律区分の判定一致 | 人がコードを読んで判断した区分と、導出した区分の一致率 | 未測定 |

**撤回条件。**

- 既存の参照作業領域で `missing-input` が支配的で、操作面が「宣言が足りない」以外の情報を出さない場合は、規則を細かくするのではなく撤回し、操作の一覧は各 Issue の本文へ戻す。
- 実行時 drift の照合が、正当な実行を頻繁に止める場合は、照合を実行の入口ではなく診断に限定する。
- 自律区分の判定が、人の判断と一致しない例が続く場合は、区分を廃止し、`unattended` の宣言だけを残す。

## 12. 既存の設計との関係

| 既存 | この文書との関係 |
| --- | --- |
| [Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md) | パターンの五種類を、操作の宣言として読む。パターンの契約（Kind ごとに受理する field）は変更しない |
| [業務副作用の段階・確定後効果・再試行](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md) | 操作の効果の実行時規則はこの文書が正本。操作面は「どの操作がどの効果を持つか」を読むだけで、段階を再定義しない |
| [三視点の意味参照と変更影響](CROSS_VIEW_TYPED_REFERENCE_CONTRACT_2026-10.md) | 変更影響の投影はこちら。操作面は影響の計算をしない |
| [Critical Lowering契約](CRITICAL_LOWERING_CONTRACT_DESIGN.md) | 宣言から実行先への接続はこちら。操作面は Lowering の入力候補になるが、置き換えない |
| [全体構成](../../docs/architecture.md) の四層 | 操作面は意味の層に置く。実行先の能力や表示を持ち込まない |
| #951（機能契約の拡張） | 種別を中核の固定列挙値にしない。規則の版で管理する |

## 13. 非目標

- 新しい中核スキーマ、新しい正本、新しい保存形式の追加。
- 画面のレイアウト・項目配置・遷移の決定。
- 実行時スケジューラの実装（#1130の担当）。
- 認可の判定そのもの（既存の `authorization` の担当）。
- 既存の五つのパターンの意味の変更。

## 14. 作業分解

| # | 作業 | 変更する場所 | 完了条件 | 規模 |
| --- | --- | --- | --- | --- |
| W1 | 規則の骨格と決定性 | `internal/operations/surface.go`、`surface_test.go`（新規）。照合値は既存の `workspaceProjectionFingerprints` と `sourceindex.ModelRevision` を使う | 同じ作業領域から二回導出して同じ結果（順序を含む）。`worldFingerprint`・`modelRevision`・規則の照合値が出力に載る | M |
| W2 | 未解決と衝突の分類 | 同上 | `missing-input`／`missing-semantics`／`conflict`／`out-of-scope` を区別して返す正負試験 | S |
| W3 | 宣言と導出の優先順位 | 同上 | `origin`／`overriddenBy` が正しく付き、抑制が来歴に残る試験 | S |
| W4 | 自律区分の判定 | 同上 | 8章の四条件のうち一つでも欠ける `unattended` を拒否する試験 | S |
| W5 | CLI と出力契約 | `cmd/tei/cli_surface.go`（新規）、`main.go` の入口と usage、`cli_contract.go` の一覧 | `tei operation surface` が動き、`tei commands` に read-only として現れ、失敗時も同じエンベロープになる | M |
| W6 | 実行時の照合 | `internal/operations/`、実行の入口 | `OPERATION_SURFACE_STALE` を返す試験。15章の未決が決まるまでは診断に限定する | S |

W1 → W2 →（W3・W4 は並行）→ W5 → W6 の順に進めます。W1・W2 は #1127 の W1・W2 と同じ作業になるため、別々に実装しません。

**実装状況（2026-11-01）。** W1・W2 の参照実装を [`internal/operations/surface.go`](../../internal/operations/surface.go) に追加しました。`list`・`read` の導出、キーの優先順位、未解決（`missing-semantics`・`conflict`）の分類、決定性の試験を含みます。標準操作の `create` と、`update`・`retire` の未解決は、[#1127の設計](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)のW3・W4に従って同じ実装で扱います。`go test ./internal/operations -run Surface` が通ります。W5（CLI）の読み取り部分を追加しました。`tei operations -workspace <root> -application <id>` が操作面（操作・gap・集計・規則）を JSON で出します。`-out <file>` を付けると、その JSON をファイルへ書きます。書き込みは行わず、実行の可否判定には使いません（15章の未決のまま）。W3（上書き）・W4（書込みの自律区分）・W6（実行時の照合）は未着手です。

## 15. 未決（Owner判断が要る点）

1. 操作面を CLI の読取りコマンドとして公開してよいか（公開面を増やす判断）。代替は、Studio の内部ビューと診断だけに留める案。
2. 操作の種別の語彙を、規則の版として管理することで足りるか、それともプラグインの契約（#951）へ移すか。
3. `unattended` の条件に、環境のサービス主体の宣言を必須とするか（本稿の案）それとも別の権限表現を待つか。
4. 実行時 drift の照合を、既定で有効にするか、明示の指定がある場合だけにするか。

これらは意味と公開面の判断であり、この文書だけでは決めない。決めるまでは、操作面を**診断専用**として扱い、実行の可否判定には使わない。
## 追記（2026-11-03）: 期間の状態

操作面の各操作は、データに期間が宣言されている場合に `period`（期間の識別子）と `periodRejects`（閉じた期間が拒否する操作）を持ちます。自律区分とは別の軸です。

- 自律区分は「誰が判断するか」（`unattended`・`attended`・`human-gated`）。
- 期間の状態は「いつ実行できるか」。

閉じた期間を `human-gated` に読み替えません。両方を持つことで、判断の主体と実行の可否を混同せずに読めます。

## 追記（2026-11-07）: W3 の対応表を、観測できた三つの手掛かりから書く

W3（宣言と導出の優先順位）は**未着手**のままです。ここでは、7章の規則（同じ対象・同じ種別の宣言が導出を置き換える）を実装するために**何を突き合わせる必要があるか**を、実行して観測した結果から具体化します。**採用前の案であり、W3を実装済みとは扱いません。**

### 観測の出所

- [操作面が宣言されたPatternを読んでいるか](../evidence/OPERATION_SURFACE_DECLARED_PATTERN_GAP_2026-11-07/README.md)：現行の`tei operations`は`pattern`を読んでいない（World指紋が変わっても操作面8件と`summary.declared=0`が不変）。
- [宣言されたPatternと導出された操作は、どこで結べるか](../evidence/PATTERN_KIND_OPERATION_MAPPING_2026-11-07/README.md)：同じWorldから両方の一覧を取り、突き合わせ可能な欄が**Data ID・能力ID・Relation targetの三つ**であることを確認。

### 三つの手掛かりと、それぞれの限界

| 手掛かり | 宣言側 | 導出側 | 限界 |
| --- | --- | --- | --- |
| Data ID | `browse`・`record`の`data` | 操作の`target` | `browse`と`record`が同じDataを指すため、IDだけでは`list`と`read`を選べない |
| 能力ID | `command`の`capability` | 書込み操作の`binding` | 効果を宣言しない能力では`binding`が空。読み取り専用の`command`は一致先を持たない |
| Relation target | `reference`・`header-detail`の`relation` | 導出側に`relation`を`target`に持つ操作は無い | Relationのtarget Dataへ読み替える規則が、現行の規則語彙に無い |

### 対応表の案（規則の版に含める語彙）

`Kind`どうしの対応は、**名前の類似ではなく、Patternの契約（[Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md)のKindごとの受理field）から導きます。** 名前のprefixや部分一致で推測しません。

| Pattern Kind | 対応する操作の種別 | 突き合わせる欄 | 宣言だけが持つ情報 |
| --- | --- | --- | --- |
| `browse` | `list` | `data` = `target` | `query`（取得経路） |
| `record` | `read` | `data` = `target`、かつ`read`が導出されていること（候補キーの存在） | なし |
| `command` | `create` / `update`（`capability`の効果が対象Dataに一致する場合のみ） | `capability` = `binding` | なし |
| `reference` | `read`（`relation`のtarget Dataについて） | `relation`のtarget Data = `target` | `datasource`（参照経路） |
| `header-detail` | `list`／`read`（`relation`のtarget Dataについて） | `relation`のtarget Data = `target` | なし |

この表から、実装時に必要な規則は次の4つです。

1. **`relation` から `target Data` への読み替え。** `reference`と`header-detail`は`Relation`を指すため、`Relation.Target`（`customer.customer`・`sales.order_line`）を`target`として使う。読み替えた事実は来歴（`basis`または診断）に残し、黙って行わない。
2. **`command` の一致条件。** `capability`の効果が、対象Dataへの`create`/`update`を宣言している場合だけ、その`binding`と一致させる。**効果の宣言が無い`command`（読み取り専用）は、対応する導出操作を持たない**ため、`origin=declared`のまま操作面へ載せ、`gaps`へ`out-of-scope`（この規則の版では導出しない）として理由を残す。空の結果で隠さない（5章・3項）。
3. **同じDataを指す複数のKindの扱い。** `browse`と`record`が同じDataを指す場合、`list`は`browse`に、`read`は`record`に結ぶ（種別の対応で決まる）。両方が同じ種別を指す場合は**衝突**として`conflict`を返し、どちらかを選ばない。
4. **上書きの範囲。** 置き換えるのは「同じ対象・同じ種別」だけ（7章）。`reference`が`list`を消したり、`command`が`read`を消したりしない。抑制（`suppress`）は宣言された場合だけ来歴に残す。

### この案が増やす効果の制限

- `command`の`capability`が効果を宣言していない場合、**操作面の側で効果を補わない。** 宣言が無いことを理由に`unattended`へ倒さない（8章の安全側の規則をそのまま適用）。
- `datasource`・`query`は取得経路の選択であり、操作の同一性の判定に使わない。これらを使った「同じ操作」の判定は行わない。
- 解決できない`relation`、効果の宣言が曖昧な`capability`は、`conflict`または`missing-semantics`として返し、既定値で埋めない。

### 撤回条件

- 対応表の導入で`gaps`が増えるだけで、操作の一覧が読みやすくならない場合は、`origin=declared`の表示だけを残し、上書きの判定を撤回する。
- `relation`の読み替えが、Relationを持たない操作（標準CRUD）の意味を変える場合は、読み替えを`reference`・`header-detail`に限定したまま、標準操作の`target`を変更しない。
- 同じDataを指す複数Kindの衝突が参照Workspaceで頻発する場合は、種別の対応を規則から外し、宣言側の`Kind`をそのまま並べるだけにする。

### 未決（この追記でも決めないこと）

- 対応表を**規則の版**（`tei.operation-surface/standard-crud`の次版）に置くか、**プラグインの契約**（#951）へ移すか（15章の2番）。
- `route`・`datasource`のような取得経路の情報を、将来`Operation`の欄として持たせるか。現行の出力契約（9章）を変える判断になるため、この追記では触れない。
- W3の実装順。W4（書込みの自律区分）との並行可否は、実装時の試験範囲で決める。

## 追記（2026-12-09）: W3（宣言と導出の優先順位）の実装

### 導出入力と、決まる標準機能の対応（現行v3の範囲）

この規則がどの入力を読み、どの標準機能（操作の要素）を決め、どれを決めないかを一枚にしておく。**ここで「意味Role」と呼ぶのは既存宣言が持つ意図・役割の語彙（capabilityのeffect kind・outcome・detailGuard・receipt、interactionのhook phase/scope、applicationのsemanticUses）に限る。** #2620の意味Role体系全体は未採用であり、この導出はそれを先取りしない。

| 入力 | 既存の宣言 | 導出が決めること | 導出が決めないこと |
| --- | --- | --- | --- |
| 意味型 | `type ... from std.*`、`storage` | 画面の入力種別、APIスキーマの型（十進数・金額は文字列）、`date`/`boolean` の綴り | 単位・丸め・通貨・保存幅が値を保つか（`type-storage`の測定と`validate`の警告が別に答える） |
| データ構造 | `data`/`attribute`/`candidate-key`/`relation`、persistence mapping | `list`/`read`/`create`/`update`の対象とキー、`save_collection`の明細集合、Relation targetの読み替え（`reference`/`header-detail`） | Relationの全件性（被覆`partial`）、検索・集計・並びの規則（D2/#1640）、物理表の選好 |
| 意味Role（既存語彙） | capabilityの`effect`/`outcome`/`detailGuard`/`receipt`、`validation`、`period`、`interaction.hooks`/`commands`、applicationの`semanticUses` | 書込みの`binding`、`effects`、前提（validation・period open）、結末語彙、自律区分（宣言のeffectとhookの有無から） | 認可・Grant・Effectの確定、hookの実効果（読まないので`human-gated`＋gap）、意味受理 |
| 操作契約 | applicationの`pattern`（browse/record/reference/command/header-detail）、`database` aliasと`requires`、Query | 同一種別・対象の宣言による置換（`origin=overridden`・`overriddenBy`）、宣言だけの操作（`origin=declared`）、衝突（`conflicts`）、合成ビューの`replacements`/`conflicts` | `datasource`/`query`を操作の同一性に使わない、`suppress`（未実装）、宣言commandの型付き契約、Applicationをまたぐ合成 |

**この表が言わないこと**: 入力の宣言が変われば下流のConsumerすべてが追従する、という保証ではない。Consumerごとに読む欄は異なり、本追記の各節がどこまで写したかを名指す。表の「意味Role」列は語彙の対応であって、Roleの受理・権限・実行資格ではない。

**一つの合成シナリオでの照合**: `internal/operations/standard_function_derivation_test.go` の `TestTheSameDerivationFeedsEveryConsumer` が、一つの合成World（意味型つき属性・Data/候補キー/persistence・create/updateのCapability・5つのPattern）から、操作面・契約・フォーム・Application API・対話索引・合成ビューが**同じ導出結果**を読むことを一つの試験で固定する。置換（record→read、command→update）・衝突（2つのbrowse→list）・宣言command（効果なし→`human-gated`）・決定性を同じシナリオで扱い、Consumerごとに別の導出規則を作らないことを主張する。

### 記述量と個別拡張性の局所観測（2026-12-09、参照Workspace）

同じ規則の版（v3）で、宣言集合の違う二つのWorkspaceを読んだ実測である。**「宣言が少ないほど良い」という裁定ではなく、同じ導出規則から何が決まり、何を宣言で足す必要があるかの観測**である。

| Workspace / Application | 宣言済みPattern | 操作面 | 内訳 |
| --- | --- | --- | --- |
| `reference/standard-crud` / `ledger` | 0 | 5操作（すべてderived） | list/read/create/update と1 Dataのlist。gap 4（欠けた宣言を理由つきで名指す） |
| `reference/workspace` / `order_entry` | 6ファイル | 10操作 | derived 6・overridden 2（`recent_orders`→list、`order_record`→read）・declared 2（`customer_reference`のread、効果なし`submit_order`のcommand）・conflicts 2（同じRelationを指す2つのheader-detail）・gaps 2 |

- **記述量**: `ledger` はPattern宣言0で5つの標準操作を導出する（Data・persistence・capabilityの宣言だけから）。`order_entry` の6宣言のうち2つ（`recent_orders`/`order_record`）は置換であり、置換しなければderivedのままだった操作を担う。残る4つは、導出されない操作を明示する（`customer_reference`のread・効果なし`submit_order`のcommand）か、同じRelationを指す2つのheader-detailとして衝突を可視化するために使われる。つまり**標準の形は導出が担い、宣言は個別の意味付け（置換・明示的な読み・衝突の可視化）に使われる**。
- **個別拡張性**: 6つの宣言は導出規則の版を変えない（両Workspaceともv3）。プロジェクト固有の違いは宣言に閉じ、規則は共有される。ただし**衝突は解決されず、gapは導出されない**ので、「宣言を足せば必ず機能が増える」とは言えない（`recipes`の`unreached`と`next`が次の一手を名指す）。
- 再現: `tei operations -workspace reference/standard-crud/workspace -application ledger` と `tei operations -workspace reference/workspace -application order_entry`（実CLI、2026-12-09の出力）。

**限界**: この観測は参照Workspace二つに対する局所観測であり、実案件での記述量比較・保守コスト・Ownerの意味受理は測っていない。

W3を `internal/operations/surface_declared.go` に実装した。規則の版は `tei.operation-surface/standard-crud` の **v3**（v1の `list`・`read`・`autonomy` の規則は変えない。v2が宣言の優先規則を加え、v3が `conflicts` にApplication欄を足した）。

- Pattern Kindとの対応: `browse`→`list`、`record`→`read`、`command`→`create`/`update`（capabilityの効果が対象Dataに一致し、その導出操作の `binding` がそのcapabilityである場合だけ）、`reference`→`read`、`header-detail`→`list`と`read`（いずれもRelationのtarget Data）。名前の類似・prefix・ロード順は使わない。
- 置換: 同じ種別・同じ対象の宣言は導出操作を置き換える。操作の行は残り、`origin` が `overridden`、`overriddenBy` が宣言の識別子になる。置換は同じ種別・対象だけ（`reference` が `list` を消さない等）。
- 宣言だけの操作: 導出の対応が無い宣言は `origin=declared` で並び、`gaps` が不足（`missing-input`）を名指す。既定で埋めない。宣言だけの操作の `basis` は `declared:<pattern>` で、Relationからの読み替えは `via relation <relation>` を付けて残す。置き換えられた操作の `basis` は導出の値を保つ（読み替えは `overriddenBy` の宣言から辿れる）。
- 効果の無い `command`: 対応する導出操作が無いので `out-of-scope` のgapとして報告し、書込み操作を作らない。効果を補わない。**宣言自体は、業務手順（capability）を対象とする `kind=command`・`origin=declared` の操作として載る。** `command` はこの規則の版が足した種別語彙であり、中核の固定列挙値ではない（3章）。
- 衝突: 二つの宣言が同じ操作を名指したら `conflicts` に出し、どちらも適用しない。`binding` の異なる `command` も同じ扱い。**各conflictはApplicationを持つ**（アプリケーションを絞らずに導出したとき、同じtarget・種別・detailでも別のApplicationの衝突を区別できる。規則v3）。
- 自律区分: 宣言が `interaction.hooks` / `commands` を持つとき、この規則は効果を読めないので**種別を問わず** `human-gated` へ倒し、`out-of-scope` のgapで名指す。hookの無い宣言が置き換えた操作は導出と同じ区分（readは `unattended`、writeは `attended`）を保つ。
- `summary` に `overridden` と `conflicts` を足した。`authorityLimits` に「宣言の対応は読み取りであって実行権限ではない」「interaction hooksの効果は読まない」を足した。
- Studioの導出書込み入口（`studiohost.ExecuteDerivedOperation`）は `origin=derived` の操作だけを実行する。宣言・置換された操作は、その binding を持っていても、宣言した経路（Interaction Command・Acceptance・所有Writer）を通さずに実行しない。
- Consumerへの注入: `tei operation-contract`・`operation-form`・`operation-api` は `origin` と `overriddenBy` をそのまま運び、置換の事実と宣言の識別子を読めるようにする。宣言だけの command は標準操作の契約を持たないため、契約導出は「宣言commandであること・capability・basis」を名指して拒否し、`application-api` はその理由を `contract-unavailable` のDetailに載せる（黙って欠落させない）。**Application画面**（`BuildApplicationScreen`）も、契約を導出できない操作を `unplaced` に理由つきで並べる（黙って消さない）。
- 合成（standard-recipe composition）: `tei recipes` の `DataComposition` は、そのDataの導出操作の隣に `replacements`（宣言が置換した操作種別と宣言ID）と `conflicts`（同じ操作を争う二宣言の報告）を操作面から写し、`summary.replacements` / `summary.conflicts` で数える。**置換は導出操作を消さず、衝突はこの投影で解決しない。** 規則を v7 へ上げた。
- 対話索引（`tei operation-dialogue-index`）: `entries` は操作面の `origin` / `overriddenBy` を写し、契約を導出できない操作（宣言command、アプリのaliasから到達できないmappingを持つ宣言read）を `unsupported` と理由つきで並べる。**「drivableだがslotが空」という黙った見落としを作らない。** 宣言readの契約は、到達可能なpersistence mappingを要求する（無ければ拒否）。1操作の会話チャネル（`tei operation-dialogue`）も `origin` / `overriddenBy` を契約から写す。
- Studio画面計画（`cmd/tei-studio/assets/operation-form.mjs`）: 操作面の計画は `origin`（derived/declared/overridden）と `overriddenBy` を保持し、`conflicts` を `conflicts` として画面計画へ写す。`human-gated` と宣言だけの種別 `command` を閉じた語彙へ追加し、置換なのに宣言元が無い操作・Application外の衝突・`summary` の宣言/置換/衝突件数の不一致を**問題として報告**する（画面は語彙外の値を推測しない）。
- 設計成果物（`tei artifacts`）の操作面は `conflicts` も unresolved として運ぶ（artifact規則を v2 へ上げた。conflictの不在は「衝突が無い」であり「調べていない」ではない）。`tei application-api` も操作面の `conflicts` を `x-tei-conflicts` としてそのまま載せ、Application帰属つきで読める。

独立Expected: `internal/operations/surface_declared_test.go`（規則ごと・決定性・衝突・gap）と、参照Workspaceの実宣言 `TestSurfaceWorkspaceReferenceCarriesTheDeclaredPatternLinks`（`recent_orders`/`order_record` が `list`/`read` を置換し、`submit_order` が効果なしで `out-of-scope`、同じRelationを指す二つのheader-detailが `list`/`read` のconflict、`customer_reference` が宣言だけの `read` として現れることを固定）。

この追記が決めないこと: 15章の2（対応表を規則の版に置くかPlugin契約へ移すか）は未決のまま。v2/v3はその案を規則側へ置いた暫定であり、Plugin契約へ移す場合は次の版（v4）として移す。`datasource`/`query` を操作の同一性に使わない（同一性は kind・target・binding だけ）。`suppress` は未実装。

> **後続 main による状態更新(2026-12-07)**: 本文が名指す次の Go ソースパスは、本文を書いた後に削除または改名され、現在の main には存在しない。本文の主張は書いた時点の事実として残す。読者がこれらのファイルを開こうとしても見つからない。
>

> - `cmd/tei/cli_surface.go`

<!-- STALE-CITATION-NOTE-2026-12-07 -->
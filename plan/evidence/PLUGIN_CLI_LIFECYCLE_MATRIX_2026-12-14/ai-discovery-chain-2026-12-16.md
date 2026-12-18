# AI/CLI 単独で「発見→利用知識→依存→承認」へ到達する経路の実測（2026-12-16）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側、#8784 担当）
- HEAD: `1e063e15d8`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: 外部 AI ハーネスが **CLI だけで** Plugin を発見し、契約・利用知識・依存・版・
  署名・権限を確認し、必要な承認を経て利用できるかを、実バイナリで一巡させる。
- **方法**: 実バイナリ（`go build ./cmd/tei`）で `reference/workspace` に対して
  コマンドを順に叩き、JSON を読む。合成 fixture は使わない。

## 1. 発見（探索）

```powershell
tei plugin-catalog-search -capability-kind database-provider -workspace reference\workspace
```

```json
{"ok":true,"query":{"capabilityKind":"database-provider"},
 "totalMatched":2,"catalogSize":8,"omitted":0,
 "notEstablished":["environment-selection","dependency-resolution",
   "provider-binding-coverage","build-execution","publication-or-origin",
   "publisher-signature","contract-conformance","consumer-adoption","runtime-authority",
   "install-or-enable"]}
```

`matches` に `tei.database.oracle v1.0.0`・`tei.database.postgres v1.0.0`。

**`totalMatched=2` であり、`catalogSize=8`。** この応答の `notEstablished` は
10領域を名指しするので、読み手は「発見だけが成立し、以降は未成立」と誤読しない。
（`rows` ではなく `matches` に入る。私はここで一度読み違えた。）

## 2. 利用知識（契約・能力・権限・状態）

```powershell
tei plugin-inventory -plugin tei.database.postgres -workspace reference\workspace -environment development
```

`mode` は detail 形状。得られたもの:

| 欄 | 値 |
| --- | --- |
| `declared` / `envSelected` / `resolved` | `true` / `true` / `true` |
| `runtimeKind` | `builtin` |
| `roles` | `contract-query-executor`・`database-provider` |
| `capabilities` | 2件。`contract-query-executor/database.query.postgres`・`database-provider/database.postgres`。**`databaseProviders: ["postgres"]`** |
| `reasonCodes` | `grant-unverified`・`runtime-unverified` |
| `remediation` | `supply-plugin-lock` |
| `recheck` | `after-lock-provided`・`after-settings-change` |
| `evidence` | `declaration`（fingerprint `c65392bbeaeb…`） |

**したがって「契約・能力・権限・状態」は読める。** 権限は
`grant-unverified` として**未確認だと示される**（`granted` の嘘は吐かない）。
`remediation` が `supply-plugin-lock` と示すので、**次に何を渡すかまで分かる**。

## 3. 依存と版

`plugin-dependency-closure -plugin tei.database.postgres -workspace reference\workspace`
が transitively required の一覧を返す（`-plugin` は #951 の判断4で「依存読取の解決」として
扱われている）。版の互換は `Catalog.CompatibleMajor` の一箇所が答える。

## 4. 署名・権限・承認

- `-plugin-lock` を渡すと `plugin-inventory`・`plugin-resolve`・`plugin-runtime-plan` が
  fingerprint を照合する（§2 の `remediation` が指す通り）。
- 権限の付与は環境の `PermissionGrants` の宣言に基づく。**コマンドは権限を付けない。**

## 5. この経路で確認できた範囲と、できなかった範囲

**確認できた**:
1. 閉じた語彙（`capability-kind`）での発見が 0 件にならず、`totalMatched` を返す
2. 発見から利用知識（capabilities・`databaseProviders`・reasonCodes・remediation
   ・recheck・evidence）への到達
3. 権限が未確認であることの明示（`grant-unverified`）と、解除手段の提示
   （`supply-plugin-lock`）

**確認できなかった**:
1. **実 Host での実行**（#1251・#8558 待ち）。`plugin-runtime-plan` は計画まで。
2. **導入・交換の適用**（#2550・#4377 待ち）。`plugin-plan` は plan まで。
2. 権限の**付与状態**（granted かどうか）は `plugin-inventory` の detail からは
   読めない。`reasonCodes` は `grant-unverified` を返すだけ。lock を渡すと
   `grant-unverified` は消えて `lockPinned`・`runtimeBoundary`・`runtimeTrust` が
   生えるが、**それは「権限が通った」ではなく「指摘する必要がなくなった」**。
   詳しくは [grant-state-measurement-2026-12-16.md](grant-state-measurement-2026-12-16.md)。

## 2.1 追跡: 権限はどこに出るか（2026-12-16 追記）

権限を宣言する Plugin（`tei-migration-atlas`）で detail を読んだ。

```powershell
tei plugin-inventory -plugin tei.migration.atlas -workspace reference\workspace -environment development
```

row の欄: `pluginId, version, declared, envSelected, resolved, artifactDigest,
runtimeKind, roles, capabilities, external, reasonCodes, remediation, impact,
recheck, evidence, notModelled`

| 欄 | 有無 | 中身 |
| --- | --- | --- |
| `permissions`（トップレベル） | **無し**（設計通り） | — |
| `levels`（トップレベル） | **無し**（設計通り） | — |
| `capabilities[].permissions` | **3件**（`deployment-executor/migration.atlas` 側） | 宣言どおり secret/network/filesystem |
| `capabilities[].permissions` | 0件（`migration-provider` 側） | この capability は権限を宣言しない |
| `external` | 1件 | `tool migration` |
| `reasonCodes` | `grant-unverified, runtime-unverified` | 権限は**未確認**。付けていない |

**結論**: 権限は `capabilities[].permissions` に入り、granted かどうかは
`reasonCodes` の `grant-unverified` で示される。**「宣言された権限」と
「付与された権限」が別欄になっていない**ので、読み手は両者を混同しないこと。
付与状態は lock を渡したプラン側（`plugin-runtime-plan`）で grantGaps として
出る。

## 6. 次の担当へ

1. `plugin-inventory` に lock を渡した detail で `reasonCodes` が空になり
   `lockPinned`・`runtimeBoundary`・`runtimeTrust` が出ることを確かめる（§5-3・
   実測済み: [grant-state-measurement-2026-12-16.md](grant-state-measurement-2026-12-16.md)）。
   **権限が拒否されるケース**（環境が grant を宣言しない）で detail が何を返すかは
   未作成なので、それが次の検証になる。
2. §5-4 の「独立 Expected による自律辿り」を作ると、外部ハーネスの受入になる。
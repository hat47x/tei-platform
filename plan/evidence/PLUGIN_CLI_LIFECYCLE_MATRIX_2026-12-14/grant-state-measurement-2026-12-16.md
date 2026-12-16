# 権限の付与状態はどこで埋まるか — `plugin-runtime-plan` と `plugin-inventory` の実測（2026-12-16）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側、#8784 担当）
- HEAD: `ab0774e005`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: 前回の証拠が「権限の付与状態は `plugin-runtime-plan`（lock を伴う）の
  grantGaps として出る」としていた点を**実測で確かめる**。
- **結論**: その記述は**半分誤り**だった。付与状態は `plugin-inventory` の
  `reasonCodes` が lock の有無で切り替わる形で埋まり、`plugin-runtime-plan` は
  **権限を出さない**。grantGaps は別物だった。

## 1. 手順

1. `reference/workspace` を複製した scratch Workspace を用意
2. `tei plugin-lock -workspace <ws>` で lock を生成し `<ws>/.tei/plugin-lock.json` に書いた
   （**BOM 付きで書くと `invalid character '﻿'` で蹴られる**。
   `UTF8Encoding($false)` で書き直した）
3. 権限を宣言する `tei.migration.atlas` に対し lock の有無で detail を読んだ

## 2. lock が無い detail（前回と同じ）

```json
"reasonCodes":["grant-unverified","runtime-unverified"],
"remediation":["supply-plugin-lock"],
"recheck":["after-lock-provided","after-settings-change"]
```

`lockPinned`・`runtimeBoundary`・`runtimeTrust` は**欄が存在しない**。

## 3. lock を伴う detail（今回の実測）

```json
"lockPinned":true,
"runtimeBoundary":"process",
"runtimeTrust":"external-process",
"reasonCodes":[],
"remediation":[],
"recheck":[]
```

- `reasonCodes` は**空**。`grant-unverified`・`runtime-unverified` の両方が消える
- `remediation`・`recheck` も空（指摘がなくなったので対処が不要になる）
- 代わりに `lockPinned`・`runtimeBoundary`・`runtimeTrust` の3欄が**生える**

## 4. 権限そのものはどうなったか

`capabilities[].permissions` は**宣言のまま3件**（lock の有無で増減しない）。
row 全体を grep しても **`granted` / `denied` という語は出てこない**。

したがって:

| 問い | detail の答え |
| --- | --- |
| 何の権限を**宣言**しているか | `capabilities[].permissions`（3件） |
| その権限が**付与**されているか | **detail は答えない**（granted/denied の語が無い） |
| 付与を**検証済み**か | `reasonCodes` が空＝未指摘（`grant-unverified` が消えた） |
| lock でピン留めされているか | `lockPinned: true` |

**`grant-unverified` が消えることは「権限が通った」という意味ではない。**
「権限の検証未了を指摘する必要がなくなった（lock が来て計画側の管轄になった）」
という意味である。読み手はここを誤読しやすい。

## 5. `plugin-runtime-plan` は権限を出さない

```json
{"plugin":{"id":"tei.database.observer.reference","version":"1.0.0"},
 "descriptorFingerprint":"2c55da0131…",
 "boundary":"in-process","trust":"host-trusted","artifact":{}}
```

`plugins[].boundary`・`trust`・`artifact` の3欄のみ。**権限・grantGaps は無い。**
`plan` 全体の欄は `environment, pluginLockFingerprint, runtimePolicyFingerprint,
plugins, capabilities`。

**したがって前回の証拠の「付与状態は `plugin-runtime-plan` の grantGaps として
出る」は誤り。** `grantGaps` は `internal/plugin/management` の
`grantGaps(plan)` が plans から作る**内部**関数で、CLI のどの応答にも出ていなかった。

## 6. この実測が示す設計

「宣言された権限」と「付与された権限」は**常に別物**として扱われる:
- 宣言 → `capabilities[].permissions`（変わらない）
- 付与の可否 → 環境の `PermissionGrants` の宣言 / 実行時の検証
- CLI は「検証未了」を `grant-unverified` で示し、lock が来るとその指摘を引っ込める
- **CLI はけっして `granted: true` を吐かない**（`granted` の語が row に無い）

これは六段階の区別（宣言と成立）を守る実装になっている。

## 7. 残る未達

- grantGaps を CLI 応答へ出すべきかは **#951 の Owner 判断**
  （現在は `plugin-inventory` の reasonCodes と
   `plugin-runtime-plan` の boundary/trust で足りているか）
- 権限が**拒否される**ケース（環境が宣言しない・bind が無い）を CLI で読んだ例は
  未作成
- 実 Host での権限検証は #1251・#8558 待ち
# 権限が拒否されるケースの実測（2026-12-16）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側、#8784 担当）
- HEAD: `a803b8e343`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: 前回の証拠が未検証に残した「**権限が拒否されるケース**（環境が grant を
  宣言しない）で detail が何を返すか」を実測する。
- **結論**: 二つの問いは別の経路が答える。`plugin-inventory` は **`permission-missing`**
  という reason code を出し、`plugin-runtime-plan` は **実行を拒否**する
  （exit 1・`CAPABILITY_PERMISSION_NOT_GRANTED`・権限名を明示）。

## 1. 準備

`reference/workspace` の複製から `environments/development/environment.tei` の
grant 3行のうち **`secret read database-credential` の1行を削除**した。
（`tei-migration.atlas` はこの権限を plugin 側で宣言している。）

```text
before: grant deployment-executor migration.atlas permission secret read database-credential
        grant deployment-executor migration.atlas permission network connect database-endpoint
        grant deployment-executor migration.atlas permission filesystem read-write migration-workdir
after:  grant deployment-executor migration.atlas permission network connect database-endpoint
        grant deployment-executor migration.atlas permission filesystem read-write migration-workdir
```

## 2. `plugin-inventory`（lock 無し）

```json
"reasonCodes":["grant-unverified","runtime-unverified"],
"remediation":["supply-plugin-lock"],
"recheck":["after-lock-provided","after-settings-change"]
```

**lock が無い間は「未確認」のまま。拒否の事実は現れない。**
（`capabilities[].permissions` には宣言どおり `database-credential` が残る。
これは**宣言**であって付与ではない。）

## 3. `plugin-inventory`（lock 有り）— 拒否が code として現れる

```json
"lockPinned":true,
"reasonCodes":["permission-missing"]
```

**`permission-missing` が現れる。** lock を伴うことで「権限が足りない」ことが
検証可能になり、reason code として名指される。

## 4. `plugin-runtime-plan`（lock 有り）— 実行を拒否する

```text
ok = false
error.code = CAPABILITY_PERMISSION_NOT_GRANTED
環境 = development, capability = deployment-executor migration.atlas,
要求された権限 = secret|read|database-credential
exit code = 1
```

**権限が足りなければ実行計画を作らない。** そして**どの権限が足りないかを
`kind|action|scope` の形で名指す**。これが六段階でいう「実行」の入口の拒否である。

## 5. 権限が**付与されている**ケース（後追いで実測）

grant 3行を元に戻して同じ lock で叩いた。

```text
plugin-runtime-plan → ok=true  exit=0  plugins=8
plugin-inventory (lock 有り) → reasonCodes=[]  remediation=[]  lockPinned=true
                                 runtimeBoundary=process  runtimeTrust=external-process
```

`tei.migration.atlas` の plan エントリは、拒否ケースでは現れなかった
次まで含む:

```json
{"plugin":{"id":"tei.migration.atlas","version":"1.0.0"},
 "descriptorFingerprint":"a39b77d70f4b…",
 "boundary":"process","trust":"external-process",
 "command":"atlas","sandboxPolicy":"required",
 "artifact":{"digest":"sha256:553a99853276…"}}
```

**`command`・`sandboxPolicy`・`artifact.digest` は権限が通ってはじめて現れる。**
権限がなければ plan そのものが作られないので、これらは「実行可能であること」の
証拠でもある。

## 6. したがって権限の四状態はこう読み分ける

| 状態 | `plugin-inventory` detail の `reasonCodes` | `plugin-runtime-plan` |
| --- | --- | --- |
| lock 無し | `grant-unverified, runtime-unverified` | 作れない（`-plugin-lock` 必須） |
| lock 有り・権限**不足** | **`permission-missing`** | **exit 1・`CAPABILITY_PERMISSION_NOT_GRANTED`（権限名を明示）** |
| lock 有り・権限**十分** | **`[]`**（空） | **exit 0・`command`/`sandboxPolicy`/`artifact.digest` が現れる** |
| 何も指名しない環境 | （対象行が無い） | `UNKNOWN_ENVIRONMENT` |

**同じ `reasonCodes` という一つの欄が、lock の有無と権限の過不足で三通りに変わる。**
読み手は `reasonCodes` が空だからといって「何も検証していない」と誤読してはならない
（逆に、`permission-missing` があれば実行は通らない）。

## 7. `plugin-lock` も Workspace 検証で止まる

```text
plugin-lock → ok=false  code=WORKSPACE_VALIDATION_FAILED
```

したがって **検証を通らない Workspace は lock すら作れない**。
（権限が足りない Workspace で lock を作ろうとしても検証で落ちる。
§2 の lock 有り detail は、足りていた状態で作った lock を持ち回って読んだ。）

## 8. この実測が示す設計（三つの問いが三つの経路）

| 問い | どの経路が答えるか | 答え |
| --- | --- | --- |
| 何の権限を**宣言**しているか | `plugin-inventory` の detail | `capabilities[].permissions`（変わらない） |
| 権限が**足りているか**（計画可能か） | `plugin-inventory` の detail（lock 有り） | `reasonCodes` の `permission-missing` |
| **実行してよいか** | `plugin-runtime-plan` | 足りなければ exit 1 + `CAPABILITY_PERMISSION_NOT_GRANTED` |

**「宣言」「計画可能性」「実行」が別の問いとして分離されている。**
detail が `permission-missing` を出しても、それは「実行してよい」という意味では
けっしてない（その逆で、実行経路は exit 1 で落ちる）。

## 9. `sandboxPolicy:"required"` の検証はどこまで実測できるか（追跡）

前節が未検証に残した点。`model.go:979` の実行箇所を読んだ:

```go
if pr.SandboxPolicy == plugin.SandboxRequired && !pi.Sandboxed {
    return fmt.Errorf("deployment attempt for %s requires sandbox but provenance reports unsandboxed execution", capabilityID)
}
```

`pi.Sandboxed` は **deployment attempt の provenance** が持つ値である
（`adapters.go:56` が plan から invocation へ写す）。したがってこの検査は
**plan を読むだけでは通らない**。deployment attempt を作る経路が必要で、
それは #1251 / #8558 の範囲である。

**Windows で実行できる範囲を実測した**:

| 試験 | 結果 |
| --- | --- |
| `TestHostSandboxRejectsMissingCleanupAndRollsBackEarlierAdapters` | PASS |
| `TestHostSandboxCleansPartiallyAppliedAdapterOnError` | PASS |
| `TestHostSandboxLauncherAppliesNetworkMountAndSecretInjection` | PASS |
| `TestHostSandboxLauncherRejectsMissingDefaultDenyEnforcer` | PASS |
| `TestZeroPermissionSandboxedCapabilityDoesNotStartLeaseSupervisor` | PASS |
| `TestLiveSecretRefreshIsExplicitAndAppliedBySandbox` | PASS |
| `TestSandboxLauncherCanExplicitlyRenewSameAuthorityLease` | PASS |

**一方 `TestRegistryPinnedSandboxRequiresSameVerifiedImage` は `//go:build linux`
のため Windows では走らない**（`go test -run` は "no tests to run"）。
これは**欠落ではなく platform 境界**である。同じ理由で
`process_host_start_admission_registry_linux_test.go` も Linux 専用。

したがって:

- **sandbox の適用・掃除・default-deny 拒否**は Windows 上の試験で実測済み
- **pinned sandbox registry（同一検証済み image の要求）**は Linux 専用試験で
  検証される。**このセッションの Windows 実行では未検証**
- **`SandboxRequired` と provenance の突き合わせ**は deployment attempt が必要で
  #1251 待ち

**os を見ずに「検証済み」と言わない。** ここは Linux CI で検証される箇所である。

## 10. 残る未達

- 実 Host での権限検証は #1251・#8558 待ち（上の `command`・`sandboxPolicy` は
  **計画**であって実行結果ではない）
- `permission-missing` を独立 Expected で固定する試験は未作成（上の実測は人手）
- `sandboxPolicy:"required"` の検証が sandbox 内で通ることの実測は未作成
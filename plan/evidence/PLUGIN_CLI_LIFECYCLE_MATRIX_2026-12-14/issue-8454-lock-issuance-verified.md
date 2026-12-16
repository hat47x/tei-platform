# Lock の generators[] と generationInputs の発行経路（#8454）— 親による実測

- 記録者: lead（P0-3 プラグイン基盤・構成管理側）
- HEAD: `19a9482b31`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: #8454「Lock の `generators[]` と3種の `generationInputs` を書く本番経路が無い」
  を、**子の報告を待たず親が自社で実測して確定させる**。
- **子の報告の扱い**: `oss-8454-lock-gen` は「ファイルを作成した」と報告したが、
  **ファイルは存在しなかった**（`Test-Path` = False、`git status` も空）。
  さらに内容も四点で不正確だった（§6）。**子の主張は正本にせず、親が全経路を読み直した。**

## 1. Lock の欄（`internal/plugin/lock.go`）

| 欄 | 型 | JSON タグ | 定義 |
| --- | --- | --- | --- |
| `FormatVersion` | `int` | `formatVersion` | `lock.go:45` |
| `Environments` | `[]EnvironmentLock` | `environments` | 同上 |
| `Generators` | `[]LockedGenerator` | `generators,omitempty` | 同上 |
| `GenerationInputs` | `[]LockedGenerationInput` | `generationInputs,omitempty` | 同上 |

型は `internal/plugin/lock_codegen.go`（`LockedGenerator`:13-16、
`LockedGenerationInput`:111-115）。

## 2. 本番の書き手（実測）

### 2.1 `generators[]` — **書き手ゼロ**

`\.Generators\s*=` / `Generators:` を全 grep した結果12件。
**非テストの `Lock.Generators` への代入は0件**。該当は
`internal/plugin/{lock_reissue,capability_reissue_scoped,build}_test.go` と
`cmd/tei/cli_target_c_generator_lock_test.go` のみ。
（`tools/reference-generator-selection`・`reference-infrastructure-composition`
の `Generators` は**別型**で Lock とは無関係。）

### 2.2 `generationInputs[]` — **書き手は1つ、そして Linux 専用**

`cmd/tei/cli_plugin_lock_write.go:127-145` が唯一の本番書き手:

```go
if pin != nil {
    updated.FormatVersion = plugin.CodegenLockFormatVersion
    // An explicit update selects one executable version for this target and
    // platform. Other platforms and other generation inputs keep their pins.
    pins := make([]plugin.LockedGenerationInput, 0, len(updated.GenerationInputs)+1)
    ...
    updated.GenerationInputs = pins
}
```

`pin` を作るのは同じファイルの **40-58行**で、**三つの条件すべてを満たす必要がある**:

| 条件 | 根拠 | 満たさない場合 |
| --- | --- | --- |
| `-pin-generator` に `go` か `c` | `:44`「`-pin-generator requires go or c`」 | exit 2 |
| **`runtime.GOOS == "linux"`** | **`:46-48`「`-pin-generator requires Linux procfs`」** | **exit 2** |
| `readRunningGeneratorImage()` が成功 | `:49-52` | `PLUGIN_LOCK_FAILED`・exit 2 |

書かれるのは **`plugin.GenerationInputGeneratorExecutable` 一点**
（`:54`）。ID は `platformGeneratorPinID(generator.ID)`（`:55`）。

**したがって Windows では `generationInputs` の本番書き手は存在しない。**
（`readRunningGeneratorImage` は Linux の procfs を読む。)

### 2.3 4種のうち3種は書き手ゼロ

`internal/plugin/lock_codegen.go:103-106`:

```go
GenerationInputAuthoring           GenerationInputKind = "authoring"
GenerationInputTargetContract      GenerationInputKind = "target-contract"
GenerationInputGoTarget            GenerationInputKind = "go-target"
GenerationInputGeneratorExecutable GenerationInputKind = "generator-executable"
```

| Kind | 本番書き手 |
| --- | --- |
| `authoring` | **無し** |
| `target-contract` | **無し**（試験のみ: `lock_reissue_test.go:53`・`capability_reissue_scoped_test.go:152`） |
| `go-target` | **無し** |
| `generator-executable` | **1つ**（§2.2・Linux のみ） |

**これが #8454 の主張の正確な中身。** 「3種が無い」ではなく
「**4種のうち3種が無く、残る1種も Linux 専用で一台の pin 更新に限られる**」。

## 3. 読む経路と、再生成時の保持

### 3.1 読む

`cmd/tei/cli_target_shared_lock.go:47-52` が `lock.GenerationInputs` を走査し、
各 pin の `Kind`・`ID`・`Version`・`Digest` を読んで `record.ExternalInput` を組む。
**読む経路は在る。書く経路が無い。**

### 3.2 再生成でも消えない（保持の実測）

| 関数 | 挙動 | pin の扱い |
| --- | --- | --- |
| `BuildLockScoped`（`capability_scoped.go:95-121`） | 環境解決だけ | **作らない**（`Generators`/`GenerationInputs` は空のまま） |
| `ReissueLockScoped`（`:142-151`） | 再構築後 `keepReissuedLock(rebuilt, previous, sources)` | **検証して保持**。§3.3 |
| `UpdateRuntimeLockScoped`（`:155-183`） | Runtime 解決だけ差し替え | **保持**。`:181` が `previous.Environments = rebuilt.Environments` しかしない |

`UpdateRuntimeLockScoped` は `previous` を土産に `Environments` だけを差し替えるので、
`Generators`・`GenerationInputs` は**そのまま持ち越される**（`omitempty` でなければ
JSON にも残る）。**再生成で pin が消えることは無い。**

### 3.3 版不一致・依存不足の検証は在る（`ReissueLockScoped`）

`:139-141` のコメントが契約:

> Generation pins are kept only when sources can verify their digests; a caller
> that cannot read the actual Generator Sources and generation inputs passes nil
> and a lock that carries pins is refused instead of re-emitted.

**検証できない pin を持つ lock は再発行を拒否する。** 「検証していないものを
再発行したように見せない」実装である。

## 4. 発行経路を足すなら、どこを reuse するか（提案ではなく在るものの名指し）

| 必要 | 既存の在処 |
| --- | --- |
| pin の型・検証 | `internal/plugin/lock_codegen.go`（`LockedGenerationInput`・`LockedGenerator`） |
| lock 全体の書き出し | `cmd/tei/cli_plugin_lock_write.go:146-157`（`json.MarshalIndent` + 予約 + `root.WriteFile`） |
| pin の差し替え論理 | `cli_plugin_lock_write.go:131-143`（**同 Kind・同 ID だけ差し替える**。他は温存） |
| 実行物の digest 採取 | `cli_plugin_lock_write.go:49-52` → `readRunningGeneratorImage()`（Linux procfs） |
| 再発行時の検証 | `Catalog.ReissueLockScoped` + `GenerationPinSource` |

**新しい lock 形式・新しい registry は要らない**（ADR-0050・#951 の判断6と同じ）。
不足しているのは**「どの入力をどの digest で記録するか」の生産者**だけで、
形式・検証・読みは既存のまま使える。

## 5. この経路で未確認

- `authoring`・`target-contract`・`go-target` の**入力元**（どこから digest を採るか）の
  実在を追っていない。これは #8454 の主題そのものなので別途の作業。
- `-pin-generator` を Linux で叩いた実測（本セッションは Windows のため不可）。
- `keepReissuedLock` の内部（`sources` が nil のときの拒否文）を一行ごとに追っていない。
- 交換（#2550）時に pin がどう扱われるか。

## 6. 子の報告の不正確な四点（記録として残す）

| 子の主張 | 実測 |
| --- | --- |
| 「ファイルを作成した」 | **存在しない**（親が作成） |
| 「本番コードで `generators` を書き換える箇所はなく、唯一の書き込みは CLI の `GenerationInputs`」 | 後半は概ね正。**ただし `-pin-generator` が Linux 専用であることに触れていない** |
| 「4種の kind」に言及なし | `lock_codegen.go:103-106` に**4種**在り、3種は書き手ゼロ |
| 「`writeWorkspacePluginLock` は…ピンの追加ロジックが組み込まれています」 | 実装は `pin != nil` の分岐のみ。**pin を作る入口が Linux 専用であることが要点** |
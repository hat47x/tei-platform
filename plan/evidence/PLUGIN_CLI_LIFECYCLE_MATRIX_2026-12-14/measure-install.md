# 導入（install）経路の実測

- HEAD: `d19cbcde4f`（branch `feat/p0-3-plugin-cli-matrix`。origin/main マージ済み）
- **性質: 実測。** `./cmd/tei` から作った実バイナリで、下の表のコマンドを実行し、stdout の JSON をそのまま保存した。
- **委任の記録**: 当初 `measure-install` 子エージェントへ委任したが、**報告を書く前に失敗した**（レポートファイルを作らずに終了）。本節は私が引き取って実施した。子のバイナリ（`.tmp-install-tei.exe`）は使ったが、子の報告文は存在しない。
- 保存した証拠: [26](26-install-plan-undeclared.json)・[27](27-install-already-declared.json)・[28](28-adoption-undeclared-env.json)

## 1. 実測結果

入力パッケージは [tei-memo-store-package.json](tei-memo-store-package.json)（`tei.memo.store` 1.0.0・452バイト・`sha256:a9e1d5ec…`）。

| コマンド | 入力の状態 | exit | `ok` | 実測の要点 |
| --- | --- | --- | --- | --- |
| `plugin-plan -action install -package <pkg>` | `reference/workspace`（**未宣言**） | 0 | `true` | **`candidates: ["tei.memo.store"]`・`additional: ["tei.memo.store"]`・`confirmationRequired: true`・`restartRequired: ["tei.memo.store"]`**。`snapshot.incoming` は `definitionFingerprint`・`artifactDigest` と **`trust.signature: "not-asked"`**・`revocationAsked: false` |
| `plugin-plan -action install -package <pkg>` | `examples/first-plugin`（**既に宣言済み**） | 0 | `true` | `candidates: []`・`additional: []`・`confirmationRequired: false`。**`reasons[0].code: "plan-tampered"`**: `plugin tei.memo.store is already declared at 1.0.0; install would repeat the declaration` |
| `plugin-plan -action install -package <pkg> -signature <無いパス>` | `examples/first-plugin` | **2** | `false` | `INPUT_LOAD_FAILED`: `open <path>: The system cannot find the file specified.` **署名側車の読込み失敗は、計画を作る前に入力の問題として止まる** |
| `plugin-plan -action disable -plugin tei.memo.store` | `examples/first-plugin` | 0 | `true` | 計画は返る（`-action disable` は trust 材料を受け取らない） |
| `plugin-package-adoption -package <pkg>` | `reference/workspace`（未宣言） | 0 | `true` | `verification.verified: true` だが **`adoption.adoptable: false`**・`blockers[0].code: "ADOPTION_ENVIRONMENT_DOES_NOT_SELECT"` |
| `plugin-package-adoption -package <pkg>` | `examples/first-plugin`（宣言済み） | 0 | `true` | `verified: true`・`adoptable: false`・`ADOPTION_PACKAGE_ALREADY_DECLARED`（前ラウンドで実測） |

## 2. 確認したこと

1. **導入の計画は CLI から作れる。** 未宣言の Workspace に対し、`plugin-plan -action install` は**候補・追加・確認要否・再起動要否**を返す（`confirmationRequired: true`）。
2. **既に宣言済みなら重複を拒否する。** `plan-tampered` で「同じ宣言を繰り返す」と名指す。空の成功ではなく理由を持つ。
3. **`-signature` の読込み失敗は計画の前に入力エラーで止まる**（`INPUT_LOAD_FAILED`・exit 2）。**署名を渡さなければ `trust.signature: "not-asked"` と明示される** — 「確認した」と「確認していない」を混ぜない。
4. **導入可否は選択と別の資格である。** 未宣言の環境では `verified: true` でも `adoptable: false`（`ADOPTION_ENVIRONMENT_DOES_NOT_SELECT`）。宣言済みなら `ADOPTION_PACKAGE_ALREADY_DECLARED`。**バイト列の検証と導入可否を一つの真偽値へまとめていない。**

## 3. 確認していないこと

- **何かが導入された・有効化されたこと。** `plugin-plan` は名前どおり計画であり、`apply` は意図的に無い（#2550）。`confirmationRequired: true` を「導入が承認された」と読まない。
- **パッケージを構築したこと。** 入力は既に materialize 済みの SB-1 バイト列で、この実測は構築を実行していない（#943）。
- **署名が検証されたこと。** 署名を渡していないので `trust.signature: "not-asked"`。渡した場合の失効・trust の判定は本実測の範囲外。
- **実行権限・Grant が得られたこと**（#1174）。
- **`plugin-plan -action install` が実際に Catalog へ反映される経路**（適用そのものが無いため）。

## 4. 再現コマンド

```powershell
go build -o .tmp-tei.exe ./cmd/tei
.\.tmp-tei.exe plugin-plan -workspace reference\workspace -environment development `
  -action install -package plan\evidence\PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14\tei-memo-store-package.json
.\.tmp-tei.exe plugin-package-adoption -workspace reference\workspace -environment development `
  -package plan\evidence\PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14\tei-memo-store-package.json
```

`examples/first-plugin` に同じコマンドを向けると `plan-tampered` になる（宣言済みのため）。

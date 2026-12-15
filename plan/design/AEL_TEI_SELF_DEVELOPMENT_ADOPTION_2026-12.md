# AELによるTEI自身の開発：採用した検査設計と限界（2026-12）

## 役割

この文書は、TEI CLIへAEL（Architecture & Engineering Language）を実装し、TEI自身の開発に適用したときに採用した設計判断と、検査が確かめない範囲を記録する。ADRではない。長く残す採用判断はADRが扱い、ここは実装に結び付いた検査設計の記録である。

## 正本との関係

- 宣言の正本は [`ael/tei.ael.json`](../../ael/tei.ael.json)。
- 読み取り・検査の実装は [`internal/ael`](../../internal/ael)、CLIの入口は [`cmd/tei/cli_ael.go`](../../cmd/tei/cli_ael.go)。
- 利用者向けの手順は [`docs/ael.md`](../../docs/ael.md)。
- 現在の全体構成は [`docs/architecture.md`](../../docs/architecture.md)、優先順位は [`plan/NOW.md`](../NOW.md)。
- この文書は製品要求でも、Ownerの意味受理でも、CIの合否記録でもない。

## 対象範囲

扱う: 宣言形式`tei.ael/v0`、構成単位と層、依存辺と外部モジュール、実装規約、設計制約、検証条件、`tei ael check`と`tei ael verify`の検査範囲、TEI自身の健康確認・CIへの適用。

扱わない: AELという呼称の外部標準としての妥当性、規則そのものの価値判断、生成アプリの意味受理、他セッションの設計方針。

## 現在の結論と状態

**動く（合成試験と実CLIで確認）**: 宣言の厳格な読み取り、Goパッケージの被覆・重複、層に反する依存、`go.mod`にない外部モジュール、禁止import・記号、規約、検証条件の存在とargv実行、`scope`による読み取り範囲の報告。`internal/ael`の試験と`cmd/tei`のCLI契約試験が通る。

**動く（実リポジトリで確認）**: `origin/main`を統合したブランチで `tei ael check -root . -format text` が `packages=592 components=5 rules=11 findings=0 errors=0 warnings=0`、`status: clean`、終了コード0を返した（CIのrepository-health内の記録）。CIの健康確認では`TEI_AEL_VERIFY=1`で`tei ael verify`も実行する。

**採用した設計判断**:
1. 構成単位は、現行文書が示す製品の粒度（`cmd`、`core`、`internal`、`plugins`、`tools`）を基本にしつつ、`internal/ael`を`architecture-checker`として分離した。実測で`internal/ael`はTEIのどのパッケージもimportせず、importするのは`cmd/tei`だけで、製品の意味・永続化・生成から独立している。`internal/`の残りは密に相互依存しているため、追加の下位分割は実測した依存辺と設計文書の裏付けが揃うまで行わない。推測の分割で依存の実態を隠さない。
2. 依存規則は層の順序と明示的な`allowedEdges`で表し、同一構成単位内のimportだけを無条件に許す。層に反する辺はエラーとして報告する。
3. 規約違反と既知の負債は`warning`で報告し、既定では終了コードを変えない。負債を隠すためではなく、件数と場所を見える状態に保つためである。制約は`error`が既定で、`severity`を明示した場合だけ警告になる。
4. 生成ファイル、テストファイル、`package main`は、制約の対象から既定で外す。これらは製品の構成判断ではなく、生成・試験・プログラムの都合である。
5. `check`はソースと宣言だけを読む。`verify`は宣言したargvだけを実行し、実行しなかった条件を合格とは報告しない。`verify`を健康確認に常時入れず、CIでは`TEI_AEL_VERIFY=1`で明示的に有効にする。

## 検査が確かめない範囲（未確認・限界）

- **既定ビルドのみ**: 現在のGOOS/GOARCH、追加タグなしでビルドされるファイルだけを読む。ビルド制約で除外されたファイル（CI実測で46〜86件）のimport・記号は検査しない。別プラットフォーム固有の依存は未確認。
- **非Go資産を読まない**: Markdown、ワークフロー、JSON、SQL、CSSなどは検査しない。文書・CI・データの規約は既存の各検査が担当する。
- **生成物・テスト・package mainの除外**: 既定では制約の対象外。生成物のimportや記号の危険は別の検査で扱う必要がある。
- **verifyの隔離なし**: argvを直接実行するが、シェルを介さないことは隔離でも権限検査でもない。コマンドは呼出し元の環境・権限を引き継ぎ、ファイルを書き換え得る。引数・期待文字列・失敗時の出力末尾は報告に含まれ、秘密値の自動除去はない。信頼できる宣言だけを実行する。
- **Windows実行環境**: 子プロセスが`%TEMP%`へ書き込めない環境があり、`verify`の`go test`条件は実行できない。この環境では静的検査だけを実行し、command条件を合格と記録しない。CI（Linux）での実行結果を正とする。
- **規則の妥当性**: AELは宣言した規則に反しないことを検査する。規則が緩すぎる場合も`clean`になる。規則の追加・削除は設計判断であり、この文書とPRに理由を残す。
- **他セッションの変更範囲**: 各セッションのworktreeで`check`を実行した結果は、その時点のソースと宣言の組み合わせに限る。共有mainへの統合後に再実行する必要がある。

## 他セッションのテーマへの適用（実測）

2026-12-15、他セッションが作業中のPRのheadと、そのmerge-baseを別worktreeに取り、`tei ael check`を同じ宣言（AEL自身の検証条件は他ブランチに存在しないため`verifications`を除いた写し）で実行した。目的は、そのテーマの変更がAELの宣言する構成・依存・規約・制約に新しい違反を持ち込むかを測ることである。

| テーマ | PR | base | head | packages | findings (base → head) |
| --- | --- | --- | --- | --- | --- |
| 設計資産のindex（project-index） | #8829 | `c7189f2f29` | `a5603519de` | 593 → 593 | 3件（warningのみ）→ 3件（同一） |
| 組織権限・承認ケース（order-assist） | #8827 | `6a6e8095f8` | `c2c00e0bf2` | 592 → 592 | 3件（warningのみ）→ 3件（同一） |

両テーマとも、AELの現在の規則では新しい違反を検出しなかった。3件の警告は、(1) `core/generation`のパッケージコメントなし、(2) `core/identity`のパッケージコメントなし、(3) `plugins/reference-cognition-choice`のテストファイルなし、であり、いずれもPR #8805が解消する既知の負債である。テーマ固有の新しい警告・エラーは無い。

この結果の限界: 両テーマの変更は主にGoパッケージ内部と非Go資産（README・設計記録）にあり、AELは非Go資産を読まない。したがって「違反なし」は「Goの構成・依存・規約・制約の範囲で新しい違反なし」を意味し、テーマの内容の正しさや文書の整合を意味しない。今回の適用では、規則の追加も削除も必要と判断しなかった。将来、非Go資産の規約を検査する場合は、既存の文書・CI検査を再利用する新しい規則種別の設計が要る。

## 根拠

- `internal/ael`の試験: 宣言の拒否、被覆・重複、層違反、モジュール方針、規約、検証条件、出力パイプの待機、期限。
- `cmd/tei`のCLI契約試験: 発見面の記録、引数拒否のJSON、`tei commands`の整合。
- CI `repository-health`: `gofmt`、`go build ./...`、`go vet ./...`、`go test ./...`、`tei validate`、`tei ael check`、`tei ael verify`（`TEI_AEL_VERIFY=1`）、ADR索引。
- [PR #8805](https://github.com/hat47x/tei-platform/pull/8805)。

## 結論を出していない範囲

`internal/`の下位構成、層の追加、非Go資産のAEL検査、`verify`のサンドボックス化、生成物の規約は未実装である。これらを実装するときは、宣言・docs/ael.md・この文書・試験を同じ変更で更新する。

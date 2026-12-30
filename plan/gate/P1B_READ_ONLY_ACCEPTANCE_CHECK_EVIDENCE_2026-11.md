# P1-B read-only 受入の機械検証記録

- **対象**: `*.tei.md` ドメイン図表サンプルの P1-B read-only 受入（B-1〜B-5）
- **設計正本**: [TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_IMPLEMENTATION_GUIDE_2026-11.md](../design/TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_IMPLEMENTATION_GUIDE_2026-11.md) §2.2
- **検証実装**: [`tools/reference-tei-md-p1b-check/`](../../tools/reference-tei-md-p1b-check/README.md)
- **実行日**: 2026-11-11
- **判定**: **P1-B read-only 受入は機械検証で成立**。ただし後述のとおり、これは実 Source 消費・Meaning 受理・Build 資格・Host Grant ではない。

## 1. 背景：受入条件が散文のままだった

実装導線 §2.2 は B-1〜B-5 を表で定めたが、サンプルを変更しても条件が保たれているかを誰も機械確認できなかった。条件を散文にしておくと、後続の担当者が「たぶん満たしている」と判断するしかない。そこで条件ごとに判定関数と負例テストを用意した。

## 2. 実行結果（正例）

```
$ go run ./tools/reference-tei-md-p1b-check
PASS B-1: sample is outside all 7 declared source roots
PASS B-2: frontmatter present, LF endings, 6 code fences balanced, 7221 bytes
PASS B-3: 3 subjects all declared: [customer.customer sales.order sales.order_line]
PASS B-4: raw-draft boundary stated and 4 section-level Lowering maps present
PASS B-5: frontmatter declares a synthetic draft

P1-B read-only acceptance: 5 conditions passed
```

```
$ go test -count=1 ./tools/reference-tei-md-p1b-check
ok  tei/tools/reference-tei-md-p1b-check
```

`go vet` も PASS。

## 3. 負例（チェックが失敗しうることの確認）

`TestP1BNegativeControls` は各条件について、意図的に壊した入力を与えて **FAIL になること**を確かめる。

| 条件 | 負例 | 期待 |
| --- | --- | --- |
| B-1 | サンプルを宣言 Source Root（`semantic/`）配下へ移す | FAIL |
| B-2 | 開始フェンスを1つ削除して fence 数を奇数にする | FAIL |
| B-2 | 改行を CRLF へ変える | FAIL |
| B-3 | 未定義 Subject `sales.unmodelled_thing` を混入 | FAIL |
| B-4 | Raw Draft の境界文言と `実Source消費` を削除 | FAIL |
| B-5 | `status: draft` を `status: reviewed` へ変更 | FAIL |

失敗しえないチェックの PASS は意味を持たないため、負例を常設した。

## 4. 実装上の判断（記録）

- **YAML 依存を追加しない**: ワークスペース manifest は `sources:` ブロックを行単位で読む。検査のためにモジュール依存を増やさない。
- **Mermaid を解析しない**: 図の Subject 集合は文書本文の `Subject集合` 行から読む。Mermaid 構文の解釈は実 Reader（#3030）の責務であり、本検査が代行すると第二 Reader になる。
- **Subject 名の照合は補助**: `namespace X` と `data Y` から `x.y_snake` を組み立てて名前を突き合わせる。これは**名前合わせ**であって意味の同一性判定ではない。

## 5. 成立しなかったもの（明示）

| 項目 | 状態 | 理由 |
| --- | --- | --- |
| 実 Source 消費（Loader/Reader が読んだ） | **NOT RUN** | `*.tei.md` の Reader は #3030 M2/M3 の既存 Owner。本検査はファイルの性質だけを見る |
| Meaning 受理（Owner Shared Acceptance） | **NOT ACCEPTED** | #267 の担当 |
| Build 資格（生成・ビルドへの入力になった） | **NOT RUN** | P2-C 以降の範囲 |
| Host Grant / 実 Effect | **NOT RUN** | #1174/#2516 の担当 |
| P2-C（Reader 接続・旧新比較） | **NOT RUN** | #3030 待ち |
| P3-D（複数 Consumer 一致） | **NOT RUN** | #1124/#2497/#2516 の担当 |

## 6. 段階分離（DG-04 の維持）

P1-B の PASS は **P0-A の PASS を継承しない**。P0-A は旧 `.tei` の Parse→Model→Generate→Build を独立 Expected で照合した別の Claim であり、新 `*.tei.md` の Reader 接続は含まない。P1-B の PASS も P2-C 以降へ継承しない。

## 7. CI との関係（重要）

本 PR の `repository-health` には、**main で既に失敗している項目**が含まれる。切り分けの結果:

| 失敗項目 | main での状態 | 本 PR の差分 |
| --- | --- | --- |
| `TestWorkflowsFollowGoModVersion`（`tei-studio-wails-desktop-webview-smoke.yml` の literal `go-version`） | **FAIL**（`origin/main` に literal `go-version: '1.26.11'` が存在） | 本 PR は当該 workflow を変更しない |
| `TestMarkdownTitleAppearsOnce`（`plan/design/README.md` の `# 機能設計文書` 重複） | **FAIL**（`origin/main` に同タイトルが2回） | 本 PR は当該行を追加しない |

本 PR が**自分で導入した**失敗は次の2種類で、いずれも修正済みである。

- `TestMarkdownRelativeLinksResolve`: 設計文書と実装 PR に分かれた P0-A 記録への相対リンクが宙に浮いていた → 相対リンクを PR 参照へ置換
- `TestToolsReadmeMentionsEveryEntry`: 新しい `tools/reference-tei-md-p1b-check/` を `tools/README.md` に登録していなかった → 登録

したがって `repository-health` の残る FAIL は main 由来であり、本 PR の変更範囲に閉じない。

## 8. 追加切り分け：BOM による CI 失敗と main 由来の失敗

### 8.1 自分の変更が原因だったもの（修正済み）

TestMarkdownTitleAppearsOnce が本ブランチで FAIL していた。原因は**BOM**である。

- origin/main の plan/design/README.md は **UTF-8 BOM 付き**（先頭3バイト EF BB BF）
- 同ファイルは末尾近く（336行目）に # 機能設計文書 を**2回**持つ
- 検査は「title 行が同じfile内で繰り返されていないか」を見る。BOM がある間は1行目は \ufeff# 機能設計文書 となり336行目と**不一致**なので main では PASS
- 私がファイルを書き換えた際に BOM が失われ、1行目が336行目と一致したため **本ブランチだけで FAIL** した

対応: BOM を維持して書き戻した。git diff origin/main...HEAD -- plan/design/README.md は**表の2行追加のみ**で、1行目に差分は出なくなった。

この種の失敗は「main で通っているから本ブランチも通る」という誤判断を生む。ファイルを書き換えたら、BOM・改行・末尾改行が保たれているか git diff で確認すべきである。

### 8.2 main 由来の残る失敗（本PRの変更範囲外）

| 失敗 | main での状態 | 根拠 |
| --- | --- | --- |
| TestWorkflowsFollowGoModVersion（`tei-studio-wails-desktop-webview-smoke.yml` の literal go-version: '1.26.11'） | **FAIL** | origin/main の当該 workflow に literal が存在 |
| python3 tools/ci-workflows-test.py（E1 の `test_setup_go_follows_go_mod`、`test_runner_smoke_contract` 等5件） | **FAIL** | origin/main の pristine checkout で同一の AssertionError を再現 |

E1 の失敗は `repository-health` の PR候補HEADそのもののE1を検証 ステップであり、**main の workflow 契約自体が壊れている**ことによる。本PRは .github/workflows/ を一切変更していない。

### 8.3 結論

本PRが**自分で導入した** CI 失敗は 8.1 の BOM 1件のみで、修正済みである。残る FAIL は 8.2 のとおり main 由来であり、origin/main 上で再現済みである。したがって本PRの変更範囲は CI を新たに劣化させていない。
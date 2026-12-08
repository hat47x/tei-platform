# 後半ラウンド（12月の実測と修正の追随）

2026-12-01以降（第112ラウンド〜）。このファイルは [TEIドッグフーディング：生成AIがCLIだけでTEI自身の設計を扱えるかの実測と課題](TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11.md) の一部です。状態・担当課題・検証記録はその入口を正とします。ラウンド番号は移しても変えていません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [113. 第112ラウンド（2026-12-01）: `knowledge-review-handoff` の stdout を `knowledge-review-disclose` がそのまま読めるようになった](#113-第112ラウンド2026-12-01-knowledge-review-handoff-の-stdout-を-knowledge-review-disclose-がそのまま読めるようになった)
- [114. 第113ラウンド（2026-12-01）: plugin-lock の失敗・別schema・別mode・trailing envelope を lock として受理する問題を直した](#114-第113ラウンド2026-12-01-plugin-lock-の失敗別schema別modetrailing-envelope-を-lock-として受理する問題を直した)
- [115. 第114ラウンド（2026-12-01）: status.md が存在しない rea-evidence の candidate mode を案内していた](#115-第114ラウンド2026-12-01-statusmd-が存在しない-rea-evidence-の-candidate-mode-を案内していた)
- [116. 第115ラウンド（2026-12-01）: T1-A D2 に残った stale candidate mode を直し、#6427 を完全解消した](#116-第115ラウンド2026-12-01-t1-a-d2-に残った-stale-candidate-mode-を直し6427-を完全解消した)
- [117. 第116ラウンド（2026-12-02）: 矛盾する内容で宣言された cross-reference が、警告も診断もなく黙って無視される問題を直した](#117-第116ラウンド2026-12-02-矛盾する内容で宣言された-cross-reference-が警告も診断もなく黙って無視される問題を直した)
- [118. 第117ラウンド（2026-12-02）: rea-intake の -output が、自分が読んだ -evidence を無警告で上書きしていた](#118-第117ラウンド2026-12-02-rea-intake-の--output-が自分が読んだ--evidence-を無警告で上書きしていた)
- [119. 第118ラウンド（2026-12-02）: model locate / model search の制限・診断・網羅性の主張を実CLIで検証した](#119-第118ラウンド2026-12-02-model-locate--model-search-の制限診断網羅性の主張を実cliで検証した)
- [120. 第119ラウンド（2026-12-02）: tei scenario とその5 action すべてで -h / --help が動かなかった](#120-第119ラウンド2026-12-02-tei-scenario-とその5-action-すべてで--h----help-が動かなかった)
- [121. 第120ラウンド（2026-12-02）: business-procedure が出荷 fixture を誤ったコードで拒否していた](#121-第120ラウンド2026-12-02-business-procedure-が出荷-fixture-を誤ったコードで拒否していた)
- [122. 第121ラウンド（2026-12-02）: workspace-files の「読む/読まない」と manifest digest の主張を実CLIで検証した](#122-第121ラウンド2026-12-02-workspace-files-の読む読まないと-manifest-digest-の主張を実cliで検証した)
- [123. 第122ラウンド（2026-12-02）: knowledge-data-design-candidate-review の閉じた集合・必須フラグ・照合値ピンを実CLIで検証した](#123-第122ラウンド2026-12-02-knowledge-data-design-candidate-review-の閉じた集合必須フラグ照合値ピンを実cliで検証した)
- [124. 第123ラウンド（2026-12-02）: rea-compare が候補集合の schema と effect を1文で拒否し、読んだ値も期待値も言わなかった](#124-第123ラウンド2026-12-02-rea-compare-が候補集合の-schema-と-effect-を1文で拒否し読んだ値も期待値も言わなかった)
- [125. 第124ラウンド（2026-12-02）: 未使用の6面（operation-contract・operation-form・consumer-impact・release-graph・solution-release-graph・migration-fingerprint）の必須フラグ・拒否・既知entityを実CLIで検証した](#125-第124ラウンド2026-12-02-未使用の6面operation-contractoperation-formconsumer-impactrelease-graphsolution-release-graphmigration-fingerprintの必須フラグ拒否既知entityを実cliで検証した)
- [126. 第125ラウンド（2026-12-02）: knowledge-review-handoff → knowledge-review-disclose の5つの境界を実CLIで検証した](#126-第125ラウンド2026-12-02-knowledge-review-handoff--knowledge-review-disclose-の5つの境界を実cliで検証した)
- [127. 第126ラウンド（2026-12-02）: 古い引き継ぎは捨てられる（第125ラウンドの私の誤りを正す）](#127-第126ラウンド2026-12-02-古い引き継ぎは捨てられる第125ラウンドの私の誤りを正す)
- [128. 第127ラウンド（2026-12-02）: `recipes` の契約行不足・`stock-ledger` の例一覧不足・`implementationForm` の同名衝突を直した](#128-第127ラウンド2026-12-02-recipes-の契約行不足stock-ledger-の例一覧不足implementationform-の同名衝突を直した)
- [129. 第128ラウンド（2026-12-02）: 入口のヘルプ（`tei -h` / `tei help`）が「unknown command」で返っていた](#129-第128ラウンド2026-12-02-入口のヘルプtei--h--tei-helpがunknown-commandで返っていた)
- [130. 第129ラウンド（2026-12-02）: docs/first-change.md の公開手順を、そのままの形でCLIから試した](#130-第129ラウンド2026-12-02-docsfirst-changemd-の公開手順をそのままの形でcliから試した)
- [131. 第130ラウンド（2026-12-02）: plugin-inventory が宣言済み・未選択・未解決を区別し、影響を狭めることを実CLIで検証した](#131-第130ラウンド2026-12-02-plugin-inventory-が宣言済み未選択未解決を区別し影響を狭めることを実cliで検証した)
- [132. 第131ラウンド（2026-12-02）: knowledge-review-plan は、見つからないsubjectでも計画を返し、その欠落を明示する](#132-第131ラウンド2026-12-02-knowledge-review-plan-は見つからないsubjectでも計画を返しその欠落を明示する)
- [133. 第132ラウンド（2026-12-02）: review-plan の照合値と unresolved が、モデルの validate 失敗を映さない](#133-第132ラウンド2026-12-02-review-plan-の照合値と-unresolved-がモデルの-validate-失敗を映さない)
- [134. 第133ラウンド（2026-12-02）: review-plan がモデルの validate 失敗を unresolved として名指しするようになった](#134-第133ラウンド2026-12-02-review-plan-がモデルの-validate-失敗を-unresolved-として名指しするようになった)
- [136. 第135ラウンド（2026-12-03）: 自分を赤くした2つのチェックは、どちらも main で赤い](#136-第135ラウンド2026-12-03-自分を赤くした2つのチェックはどちらも-main-で赤い)
- [137. 第136ラウンド（2026-12-03）: 「宣言されている」を確かめる試験は「到達できる」を保証しない（変異試験で証明）](#137-第136ラウンド2026-12-03-宣言されているを確かめる試験は到達できるを保証しない変異試験で証明)
- [145. 第145ラウンド（2026-12-04）: 私の PR を長く止めていた main の赤が解消され、7つの PR すべてが緑へ向かった](#145-第145ラウンド2026-12-04-私の-pr-を長く止めていた-main-の赤が解消され7つの-pr-すべてが緑へ向かった)
- [144. 第144ラウンド（2026-12-04）: `three-element validate` が4欄を null で返し、`errorCount: 0` と矛盾する](#144-第144ラウンド2026-12-04-three-element-validate-が4欄を-null-で返しerrorcount-0-と矛盾する)
- [141. 第141ラウンド（2026-12-04）: #6948 の文字化け修復を実測で検証し、直っていない前提の発見を1つ記録した](#141-第141ラウンド2026-12-04-6948-の文字化け修復を実測で検証し直っていない前提の発見を1つ記録した)
- [146. 第146ラウンド（2026-12-04）: 私の8つの PR を赤くしているのは `tei-studio` の未分類の公開メソッドだった](#146-第146ラウンド2026-12-04-私の8つの-pr-を赤くしているのは-tei-studio-の未分類の公開メソッドだった)
- [142. 第142ラウンド（2026-12-04）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった](#142-第142ラウンド2026-12-04-私の3つの-pr-を赤くしているのは6981-が直す6つの定数だけだった)
- [139. 第139ラウンド（2026-12-04）: 同じ欠陥に main も独立に到達し、main の修正の方が強かった](#139-第139ラウンド2026-12-04-同じ欠陥に-main-も独立に到達しmain-の修正の方が強かった)
- [140. 第140ラウンド（2026-12-04）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）](#140-第140ラウンド2026-12-04-封筒で答えるはずという私の前提が誤りだった3つの契約の形)
- [147. 第147ラウンド（2026-12-05）: 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた](#147-第147ラウンド2026-12-05-私が起票した2件70037024がどちらも別の-pr-で解消され私は自分の-pr-を引っ込めた)
- [148. 第148ラウンド（2026-12-05）: 8つの docs PR の conflict を解消し、その途中で「main の版を採ると自分の本文が消える」ことを実測した](#148-第148ラウンド2026-12-05-8つの-docs-pr-の-conflict-を解消しその途中でmain-の版を採ると自分の本文が消えることを実測した)
- [149. 第140ラウンド（記録の要約）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）（2026-12-04、第140ラウンド）](#149-第140ラウンド記録の要約-封筒で答えるはずという私の前提が誤りだった3つの契約の形2026-12-04第140ラウンド)
- [150. 第142ラウンド（記録の要約）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった（2026-12-04、第142ラウンド）](#150-第142ラウンド記録の要約-私の3つの-pr-を赤くしているのは6981-が直す6つの定数だけだった2026-12-04第142ラウンド)
- [151. 第143ラウンド（2026-12-04）: `graph -graph-op degrees` が `-direction` を受けけて応答に書きながら両方向を数える](#151-第143ラウンド2026-12-04-graph--graph-op-degrees-が--direction-を受けけて応答に書きながら両方向を数える)
- [152. 第149ラウンド（2026-12-05）: `view -format bogus` が案内した値を、案内した本人が拒否する](#152-第149ラウンド2026-12-05-view--format-bogus-が案内した値を案内した本人が拒否する)
- [153. 第150ラウンド（2026-12-05）: main が動き続ける前提で自分の記録を載せ直す手順を作り、その手順自体のバグを数で見つけた](#153-第150ラウンド2026-12-05-main-が動き続ける前提で自分の記録を載せ直す手順を作りその手順自体のバグを数で見つけた)
- [154. 第151ラウンド（2026-12-05）: `WORKSPACE_LOAD_FAILED` が Workspace 以外のファイルの open 失敗にも使われている](#154-第151ラウンド2026-12-05-workspace_load_failed-が-workspace-以外のファイルの-open-失敗にも使われている)
- [155. 第152ラウンド（2026-12-05）: `knowledge-*` の6コマンドを初めて総なめし、私の指紋の渡し間違いを実測で正した](#155-第152ラウンド2026-12-05-knowledge--の6コマンドを初めて総なめし私の指紋の渡し間違いを実測で正した)
- [156. 第153ラウンド（2026-12-05）: `trace` と `inspect-rule-dependencies` を初測定し、ページ分割の保存則が成立していることを確かめた](#156-第153ラウンド2026-12-05-trace-と-inspect-rule-dependencies-を初測定しページ分割の保存則が成立していることを確かめた)
- [157. 第154ラウンド（2026-12-05）: docs のみの PR でも最も重い健全性確認が走り、記録を残すたびに待たされる](#157-第154ラウンド2026-12-05-docs-のみの-pr-でも最も重い健全性確認が走り記録を残すたびに待たされる)
- [158. 第155ラウンド（記録の要約）: 計画文書の §146 の重複を除き、main の plan-check を緑へ戻した（2026-12-05、第155ラウンド）](#158-第155ラウンド記録の要約-計画文書の-146-の重複を除きmain-の-plan-check-を緑へ戻した2026-12-05第155ラウンド)
- [159. 第156ラウンド（2026-12-05）: `commands` の広告と `-h` の実体が両方向で一致することを224個のフラグで確かめた](#159-第156ラウンド2026-12-05-commands-の広告と--h-の実体が両方向で一致することを224個のフラグで確かめた)
- [160. 第157ラウンド（2026-12-05）: `validate -json` が失敗時に `"diagnostics": []` を返し、「検査して0件」と「検査が走らなかった」を区別できない](#160-第157ラウンド2026-12-05-validate--json-が失敗時に-diagnostics--を返し検査して0件と検査が走らなかったを区別できない)
- [161. 第158ラウンド（2026-12-05）: 契約は5コマンドの成功応答が `workspace` を持つと書くが、置き場所が揃っていない](#161-第158ラウンド2026-12-05-契約は5コマンドの成功応答が-workspace-を持つと書くが置き場所が揃っていない)
- [162. 第159ラウンド（2026-12-05）: `cmd/tei` の全試験が890秒に達し、パッケージ既定の10分で落ちる](#162-第159ラウンド2026-12-05-cmdtei-の全試験が890秒に達しパッケージ既定の10分で落ちる)
- [163. 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた（2026-12-05、第147ラウンド）](#163-私が起票した2件70037024がどちらも別の-pr-で解消され私は自分の-pr-を引っ込めた2026-12-05第147ラウンド)
- [164. 第160ラウンド（2026-12-05）: 未知フラグの修正と `view -format` の修正が main に入り、統合後に実測で確認した](#164-第160ラウンド2026-12-05-未知フラグの修正と-view--format-の修正が-main-に入り統合後に実測で確認した)
- [165. 第161ラウンド（2026-12-05）: 自分で起票した #7082 を、契約を読み直して取り下げた](#165-第161ラウンド2026-12-05-自分で起票した-7082-を契約を読み直して取り下げた)

## 113. 第112ラウンド（2026-12-01）: `knowledge-review-handoff` の stdout を `knowledge-review-disclose` がそのまま読めるようになった

未使用の面 `knowledge-qualify` / `knowledge-review-*` を使い、**適用条件の確認から開示までのCLI経路**を検証した。[#6392](https://github.com/hat47x/tei-platform/issues/6392) を**同ラウンドで起票して実装解消**した。生出力は[第112ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND112_HANDOFF_ENVELOPE_INPUT_2026-12-01/README.md)にある。

### 再現

```text
$ tei knowledge-review-handoff ... > handoff.json
# ok:true, mode:handoff, result:{...}

$ tei knowledge-review-disclose ... -review-handoff handoff.json
INVALID_ARGUMENT: json: unknown field "schemaVersion"
```

**producer は envelope を出し、consumer は inner `BuilderReviewHandoff` だけを strict decode していた。** 既存テストは inner JSON を直接 marshal するため、実CLIの組合せを捕捉できていなかった。

### 修正

`decodeBuilderReviewHandoffFile` を足し、**bare handoff（後方互換）と成功 envelope の両方**を受理する。envelope は `schemaVersion == tei.cli.knowledge-review-handoff/v0`・`ok == true`・`mode == handoff`・`error` 無し・`result` 有りを検証してから展開する。

**envelope のメタデータは authority にならない。** inner handoff は従来どおり subject・fingerprint・status を検証する。strict decoder は bytes ベースの共通関数に切り出し、**未知欄・trailing JSON の拒否を弱めていない。**

### 実測

| ケース | 結果 |
| --- | --- |
| bare handoff | 従来どおり成功 |
| **handoff の raw stdout をそのまま disclose へ** | **成功** |
| wrong schema / failed envelope / wrong mode | `INVALID_ARGUMENT` |
| missing/null result / error present | `INVALID_ARGUMENT` |
| envelope の未知欄 / inner の未知欄 / trailing JSON | `INVALID_ARGUMENT` |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | envelope 分岐を無効化し常に bare として読む | **FAIL** `unknown field "schemaVersion"` |
| M2 | 成功 envelope の検査を無効化 | **FAIL** failed envelope / error present を受理 |

**M1 は最初 build failed にしたため、`enveloped || !enveloped` の動く変異に作り直している。**

### 委任

- **Step 3.7 Flash** に `knowledge-qualify` の形状・診断・最小fixtureを調査。
- **Step 5 Preview** に envelope 受理案の独立レビューを依頼し、**「producer の envelope を受理する方向が正しい」「metadata は authority ではない」「raw stdout を渡す回帰テストが必要」** を反映。

### 位置付け

**「コマンド単体ではなく、コマンドの出力を次のコマンドへ渡す経路」を測った回**である。既存テストは inner 型を直接 marshal していたため、**producer の実際の stdout を consumer が読めない**という欠陥を見落としていた。**CLIの組合せ試験を raw stdout で行う**ことがこの種の欠陥を防ぐ。

## 114. 第113ラウンド（2026-12-01）: plugin-lock の失敗・別schema・別mode・trailing envelope を lock として受理する問題を直した

未使用の面 `plugin-lock` / `plugin-inventory` / `plugin-runtime-plan` を使い、**lock を生成して次のコマンドへ渡す経路**を検証した。[#6413](https://github.com/hat47x/tei-platform/issues/6413) を**同ラウンドで起票して実装解消**した。生出力は[第113ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND113_PLUGIN_LOCK_ENVELOPE_VALIDATION_2026-12-01/README.md)にある。

### 再現

正しい `plugin-lock -environment development` の stdout を元に、次の3件を作って `plugin-inventory -plugin-lock` へ渡した。

| 入力 | 修正前の結果 |
| --- | --- |
| `ok:false` + `error` を付けた envelope | **ok:true**、`resolver.resolved:true` |
| `schemaVersion` を `tei.cli.other/v0`、`mode` を `wrong` に変更 | **ok:true**、`resolver.resolved:true` |
| 成功 envelope の後ろに `{}` を追加 | **ok:true**、`resolver.resolved:true` |

**原因は `decodePluginLockFile` が top-level に `result` があるだけで inner lock を展開し、`schemaVersion`・`ok`・`mode`・`error`・trailing document を検証していなかったこと。**

### 修正

bare lock の後方互換を保ちながら、envelope を次で検証してから展開する:

- `schemaVersion == tei.cli.plugin-lock/v0`
- `ok == true`
- `mode` は空または `environment`（producer の2形）
- `error` が無い
- `result` が存在し、non-null
- ファイルはちょうど1つのJSON文書

**unknown top-level field は v0 の追加互換のため許可する。** inner lock の形式検証は既存の `plugin` 側に任せる。envelope のメタデータは authority にならない。

### 実測（修正後）

| ケース | 結果 |
| --- | --- |
| 成功 envelope | **ok:true**、`lockFormatVersion:2` |
| bare lock / mode 無し envelope / additive field | 成功 |
| failed envelope | **INVALID_PLUGIN_LOCK** `must be successful` |
| wrong schema | **INVALID_PLUGIN_LOCK** `schemaVersion must be ...` |
| wrong mode / missing result / null result / error present | **INVALID_PLUGIN_LOCK** |
| trailing JSON | **INVALID_PLUGIN_LOCK** `after top-level value` |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 成功 envelope の検査を無効化 | **FAIL** failed / error present を受理 |
| M2 | top-level と envelope の decode を1値読み取りへ変更 | **FAIL** trailing document を受理 |

**M2 の最初の変異は top-level だけを緩め、後段の `json.Unmarshal(raw, &envelope)` が trailing を拒否したため PASS した。** 検査が二重に効いていたことを記録し、両段を緩めた動く変異で FAIL を確認した。

### 委任

- **Step 3.7 Flash** に plugin JSON composition を調査させ、shared decoder と3 consumer の分類、既存の raw stdout 試験の範囲を確認した。
- **Step 5 Preview** にも `-diagnose` / `-plugin` の調査を依頼したが、子プロセスの shell 解析拒否により完了しなかった。**事実には使わず、判定は私の実CLI測定による。**

### 位置付け

**「成功時の組合せ試験はあっても、失敗時の transport metadata を検証していない」問題を見た回**である。#6392 は consumer が producer の成功 envelope を読めない問題だったが、本件は consumer が**失敗 envelope まで成功として読む**問題だった。同じ形の往復でも、**成功と失敗の両方向を測る**必要がある。

## 115. 第114ラウンド（2026-12-01）: status.md が存在しない rea-evidence の candidate mode を案内していた

未使用の面 `rea-evidence` / `external-candidates` を使い、REA Evidence の受領から外部候補投影までのCLI経路を検証した。[#6427](https://github.com/hat47x/tei-platform/issues/6427) を**同ラウンドで起票して docs 修正**した。生出力は[第114ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND114_REA_CANDIDATE_DOCS_2026-12-01/README.md)にある。

### 見つけた文書欠陥

`docs/status.md:16` が `tei rea-evidence -observation-id … -relation-id …`（`mode=candidate`）を外部候補投影のCLI Adapterとして案内していた。

**実CLIではその引数は拒否され、実際の経路は `external-candidates`。**

```text
rea-evidence -analysis-output <graph.json> -observation-id ... -relation-id ...
  -> INVALID_ARGUMENT: rea-evidence does not accept positional arguments

external-candidates -evidence-path <graph.json> -tool-version 6.8.0 \
    -observation-id ... -relation-id ...
  -> ok:true
```

**同じ stale claim が `plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` の §2 と §5 D2 にもあった。** `plan/MASTER_PLAN.md` と `REA_ONE_FUNCTION...md` の該当箇所は**旧CIスクリプトの誤りを記録した歴史文書**なので、そのままにした。

### 修正

- `docs/status.md`: Adapter を `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …` に修正し、`rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たないと明記
- `plan/design/REA_T1A...md`: §2 と §5 D2 を実装帰納として修正。当初案と実装の違いを履歴として残した
- `cmd/tei/cli_contract_rea_scope_test.go`: `docs/status.md` に stale claim が無く、実際の Adapter 名があることを検査する回帰テストを追加

### 変異試験

stale claim を status.md に戻すと `TestStatusNamesTheActualREACandidateAdapter` が FAIL。復元後は PASS。

### 追加発見（後に誤りと判明）: trailing JSON の受入差（#6429）

REA Graph fixture の後ろに ` {}` を追加したところ、`rea-evidence` は `mismatch`、`external-candidates` は `ok:true` に見えたため [#6429](https://github.com/hat47x/tei-platform/issues/6429) を起票した。

**しかし再測定で、これは測定スクリプトの誤りだった。** `external-candidates` 用のファイルを作る処理が、trailing を付けたファイルを clean fixture で上書きしていた。正しく Graph fixture に ` {}` を付けて再実行した結果:

```text
external-candidates -> ok:false, EXTERNAL_CANDIDATE_UNUSABLE,
invalid character '{' after top-level value
```

`rea-evidence` と同じく trailing document を拒否する。**#6429 は修正コメントを付けて close した。** 同じ bytes の受入差は存在しなかった。

### 同時に足した回帰試験

「REA 入力の trailing document は両経路とも拒否する」を pin する試験を `internal/externalanalysis/receive_trailing_document_test.go` に追加した。**clean と trailing の両方を読み、digest と byte 数が違うことを確認してから成否を比較する**ため、#6429 を生んだ「consumer 用ファイルを上書きして clean を読む」測定ミスは同じ形では通らない。

変異: `parseDocument` の入力を先頭1文書だけに縮めると FAIL（`a second JSON document was read as a whole receipt`）。

### 委任

- **Step 3.7 Flash** に REA producer/consumer の形状・strict validation・raw stdout 組合せを調査させた。**#6392/#6413 と同種の envelope 誤消費は無い**という結論と、`rea-evidence` stdout を `external-candidates` へ渡すと拒否されることを確認。
- **Step 5 Preview** に `rea-evidence` の request/response validation と diagnostics を調査させた。**反復可能でない単値フラグ（例: `-analysis-output` の重複）が受理される**ことと、unknown provider version が受入版を列挙しないことを指摘。**trailing JSON に関する同エージェントの「rea-evidence は無視する」という記述は実測と食い違い、後段の json.Unmarshal が拒否したため、その記述は採用しなかった。**

### 位置付け

**「公開文書が実在しないCLI入口を案内する」問題を見た回**である。実CLIで最初の一回が失敗するため、ドッグフーディングの妨げになる。文書を直すだけでなく、**stale claim を戻すと失敗する回帰テスト**を足した。

## 116. 第115ラウンド（2026-12-01）: T1-A D2 に残った stale candidate mode を直し、#6427 を完全解消した

PR #6430 の follow-up。生出力は[第115ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND115_REA_T1A_D2_CORRECTION_2026-12-01/README.md)にある。

### なぜ follow-up が必要だったか

PR #6430 は `docs/status.md` と T1-A §2 を直したが、**§5 D2 の見出しと本文の stale claim は置換されずに残っていた**。統合後に `git grep 'rea-evidence -observation-id\|mode=candidate'` を実行し、T1-A D2 に2件残っていることを確認した。

**「対象ファイルを1箇所直した」では不十分で、同じ主張の全出現を検索する必要があった。**

### 修正

`plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` §5 D2 を、実装帰納として次の内容に修正:

- 当初案は `rea-evidence` のCandidate投影mode
- 実装は `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …`
- `rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たない

歴史文書の当初案自体は消さず、**実装との差を明記**した。

### 回帰試験と変異

`cmd/tei/cli_contract_rea_scope_test.go` に `TestREAT1AD2NamesTheActualCandidateAdapter` を追加した。T1-A D2 を stale claim に戻すと FAIL、復元後は PASS。

### 位置付け

**「直したつもりの文書に、別節の同じ主張が残っていた」ことを検索で見つけた回**である。status.md 用の回帰試験だけでは T1-A D2 を守れないため、**文書ごとのガードを追加した**。

## 117. 第116ラウンド（2026-12-02）: 矛盾する内容で宣言された cross-reference が、警告も診断もなく黙って無視される問題を直した

未使用の面 `three-element cross-reference` / `three-element validate` を使い、#6472 の未完の完了条件「宣言と導出が食い違ったときの見せ方」を実測した。[#6548](https://github.com/hat47x/tei-platform/issues/6548) を**同ラウンドで起票して実装解消**した。生出力は[第116ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND116_DECLARED_CROSSREF_CONFLICT_2026-12-02/README.md)にある。

### 実測（修正前）

`order-system` の `order -> customer` は DataRelation `order-customer`（`directed: true`）として存在します。この辺を**自称も矛盾もする内容で宣言**したモデル:

```json
{"id":"xref-role-conflict","kind":"data-to-data",
 "fromKind":"data","fromId":"order","toKind":"data","toId":"customer",
 "role":"invented-role","directed":false}
```

```text
validate      -> ok:true, warnings=0, errors=0, diagnostics=[]
cross-reference -> dataData は derived の値を出す
                   {sourceId:order,targetId:customer,kind:many-to-one,directed:true}
grep 'invented-role' -> 0 件
```

**宣言は完全に黙って無視されます。**

### 原因

`model.go` の `DECLARED_CROSS_REF_NOT_PROJECTED` は endpoint のみのキーで derived edge を引いていた。**`CrossReference.Directed`・`CrossReference.Role` は一度も比較されない。**

### 修正

`derivedCrossReferenceEdges` を endpoint + 比較可能な属性の map に拡張し、`DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED`（warning）を追加した。message は宣言値と derived 値を並記し、`subjectIds` に宣言IDと両端点を載せる。**投影は変えない**（derived が正本）。

### 実装中に2回、自分の修正が偽陽性を出すことが実測で判明した

| # | 誤った比較 | 結果 |
| --- | --- | --- |
| 1 | `directed` を含めて比較 | `tei-self-model` の7宣言が一斉に警告。`function-to-data` / `business-to-function` の投影に `directed` 欄が無いため |
| 2 | `directed` を kind-aware にした上で比較 | `omitempty` のため「書いていない」と `false` が区別できず、**何も書いていない宣言が「directed=false と宣言」と誤って報告される** |

**`CrossReference.Directed` は `json:"directed,omitempty"` なので、値が無いことと `false` を model は区別できない。** これを比較すると作者が言っていない矛盾を報告する。

最終的な比較は次の2条件を両方満たすときだけ:

- derived 側の投影がその欄を持つ kind（`data-to-data`）である
- **author が role を実際に書いている**（空なら未宣言）

`role` は string で空文字が「未宣言」を一意に表すため、この比較は曖昧さを残しません。

### 変異試験（3件、すべて FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 衝突報告を丸ごと無効化（出荷時の defect） | **FAIL** 宣言が名指されない |
| M2 | role 未宣言のときも報告 | **FAIL** 合意する宣言を警告 |
| M3 | 全 kind を comparable に | **FAIL** `function-to-data` を誤警告 |

### 回帰確認

`./internal/threeelement` ok（closed-set・reachability 両方を更新）。出荷 Fixture 2件は警告0・診断0（変更前と同じ）。

**closed-set の guard を3つ**（`diagnostic_coverage_test.go` の map・declared 配列・`diagnostics_reachability_test.go` の cases）更新した。新しい diagnostic code を 1 つ足すと 39→40 になる。

### 位置付け

**「自分が実装した診断が、作者が書いていない矛盾を報告する」を2回実測で見つけた回**である。#6548 を直す途中で、同じ class の偽陽性を自分で作り、その都度比較を狭くした。**診断は「実測した defect」ではなく「作者が実際に述べたこと」に対してだけ出る**べきで、それを自分に課した。

## 118. 第117ラウンド（2026-12-02）: rea-intake の -output が、自分が読んだ -evidence を無警告で上書きしていた

未使用の面 `three-element rea-intake` / `rea-candidates` / `rea-compare` を使い、REA Evidence の受領から比較までのCLI経路を検証した。生出力は[第117ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND117_REA_INTAKE_OUTPUT_OVERWRITE_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

合成の REA Evidence（解釈 graph と semantic graph の両方を持つ）を作り、3コマンドを順に通した。

| 操作 | 結果 |
| --- | --- |
| `rea-intake` | ok。証拠・候補・qualification・carrier gap を運ぶ |
| `rea-candidates` | ok。candidate 3件。`qualification: partial`（limitation 宣言があるので正しい） |
| `rea-candidates -relation-id r_1` | ok。`relationQuestion` が direction・observedKind・basis を返す |
| `rea-compare`（同一） | ok。`unchanged=3` |
| `rea-compare`（relation を writes→reads に変更） | ok。**`observed-facts-changed=1`・`unchanged=2`** |
| `rea-candidates` の `-output` 上書き | `ok:false` で拒否 |

### 見つけた欠陥

`rea-intake -output` だけが **`os.WriteFile`** を使っていた。`-output` に `-evidence` と同じパスを渡すと:

```text
ok:true            ← 成功と答える
evidence digest: 07b9d66f... -> d3c87ba2...   ← 入力が消えている
```

**`rea-candidates` は同じ操作を拒否する。** 入力の bytes は receipt・digest が指す原本で、再生成できない。消すと来歴が壊れる。

### 修正

`writeReaIntakeReviewPacket` を追加した:

1. `-output` が `-evidence` / `-model` / `-mapping` / `-before` のいずれかと同じパスなら拒否（**パスを clean + abs して比較**するので `./ev.json` と `ev.json` も同一と判別する）
2. すでに存在するファイルには書かない（`O_EXCL`）
3. 新しいパスには従来どおり書く

### 実測（修正後）

| ケース | 結果 |
| --- | --- |
| `-output` = `-evidence` | `OUTPUT_WRITE_FAILED`「is the evidence this command read」・**digest 不変** |
| 同じファイルを別表記 | 拒否・digest 不変 |
| 無関係な既存ファイル | `OUTPUT_WRITE_FAILED`「already exists」・**内容保持** |
| 新しいパス | ok・packet 書込 |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1a | 入力パス検査を削除 | 最初は **PASS**（テストが件数とパス名しか見ていなかった）。**試験を強化**してから **FAIL** |
| M2 | 無条件上書きに戻す | **FAIL** |
| M1（不成立） | 同上を別構文で書いた | build failed。**壊れた変異は証拠にならない**ため作り直した |

**M1a が最初 PASS したことは、自分の試験が「なぜ拒否したか」を見ていなかったことを示す。** 拒否の*理由*まで見るようにしてから FAIL した。

### 位置付け

**「入力を壊す writer」を見つけた回**である。3コマンドのうち2つは入力を守り、1つだけが守っていなかった。**同じ種のフラグ（`-output`）が3コマンドで違う意味**になっていることも、この欠陥を見つけたきっかけである。

## 119. 第118ラウンド（2026-12-02）: model locate / model search の制限・診断・網羅性の主張を実CLIで検証した

未使用の面 `model locate` / `model search` を使い、**help と doc が主張している制限・網羅性の性質**を実CLIで検証した。**欠陥は見つからなかった。** 生出力は[第118ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND118_MODEL_LOCATE_SEARCH_LIMITS_2026-12-02/README.md)にある。

### 主張はすべて成立した

**model locate**

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| `-limit` は各 list の最大件数 | limit=1 → entries=1 | **成立** |
| `-limit` 範囲外は拒否 | `-limit 0` → `INVALID_ARGUMENT` | **成立** |
| 打ち切りは `omitted` で判別できる | limit=1 → total=9 omitted=8 | **成立** |
| `-expected-fingerprint` | 一致でok・不一致で `STALE_SNAPSHOT` | **成立** |

**model search**

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| `total`・`subjectCount` は limit に影響されない | limit=1/2/default すべて total=53, subjects=24 | **成立** |
| `-offset` は最後を超えると clamp | offset=99999 → offset=53 hits=0 | **成立** |
| `truncated` は paging 打ち切りではない | limit=1 で omitted=52 のとき truncated=false | **成立（doc 明記どおり）** |
| 検索できない7 kind は0件で返す | すべて total=0 hits=0 | **成立** |
| 未知 kind は受入集合を列挙して拒否 | `frobnicate` → 全 kind を列挙 | **成立** |

### 測定ミス（自己記録）

**最初 `-limit 1` が「効いていない」と誤って記録した。** `children` / `siblings` は `total`・`omitted`・`entries`・`kindCounts` を持つ**オブジェクト**だが、件数を数えるのに `len(r['children'])`（= JSON キー数 4）を使っていた。

正しく `entries` を数えると limit=1 で entries=1・omitted=8 となり、**limit は正しく効いていた**。

**これは本セッションで3回目の同classの測定ミスである。**（#6429 の clean fixture 上書き、rea-intake のキー数、今回の entries 数。）**共通の教訓: 「件数」を測るときは、その欄がスカラーかオブジェクトかを確認してから数える。**

### 位置付け

**「欠陥が見つからなかった」ラウンドも記録する。** 価値は「見つけたこと」ではなく「主張を実測で確認したこと」にある。ただし測定ミスを1件自己記録したため、**次回から件数を測る前に欄の形を確認する**。

## 120. 第119ラウンド（2026-12-02）: tei scenario とその5 action すべてで -h / --help が動かなかった

未使用の面 `scenario` を使い、**コマンド一覧の `tei commands` に載らない面**の発見性を検証した。[#6564](https://github.com/hat47x/tei-platform/issues/6564) を**同ラウンドで起票して実装解消**した。生出力は[第119ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND119_SCENARIO_HELP_2026-12-02/README.md)にある。

### 実測（修正前）

```text
tei scenario -h          -> stderr: unsupported scenario action "-h"     exit=1
tei scenario verify -h   -> stderr: flag: help requested                 exit=1
tei scenario generate/translate/run/check -h -> すべて同じ                exit=1
```

**比較: `tei model locate -h` → stdout に usage、exit 0。**

### 原因

`main.go` が `scenario` を shared FlagSet の help 処理より前に dispatch する。`runScenarioCommand` は `args[0]` を action として switch し、`-h` は default に落ちる。action 側は `flag.NewFlagSet(..., ContinueOnError)` + `SetOutput(io.Discard)` を使い、`flags.Parse` の `flag.ErrHelp` をそのまま error として返す。**help の出力は discard され、メッセージだけが stderr に出る。**

### 影響

`scenario` は **5 action・13フラグ**を持つ:

| action | 読むフラグ |
| --- | --- |
| verify | `-scenario -workspace` |
| generate | `-scenario -workspace` |
| translate | `-scenario-md -scenario-id -workspace` |
| run | `-scenario -workspace -step` + 5つの sha256 pins |
| check | `-scenario -workspace -plan` |

**どのフラグがどの action で有効かは、コードを読まなければ分からない。**

### 修正

1. `scenario -h` / `--help` / `-help` → 5 action・action ごとのフラグ表・全フラグを stdout に出して exit 0
2. `scenario <action> -h` → その action の usage と `reads:` を stdout に出して exit 0
3. 引数なし・未知 action は従来どおり error（exit 1）のまま。**未知 action のメッセージに action 一覧を足した**

### 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | command レベルの help 拦截を外す | **FAIL** |
| M2 | `flag.ErrHelp` 分岐を無効化 | 最初 build failed → **`false && errors.Is(...)` に作り直して FAIL** |

### 位置付け

**「他のコマンドは help を出すのに、1つだけ出さない」非対称を見つけた回**である。`tei commands` は `selected-read-only-commands` という厳選集合なので `scenario` が載らないことは設計どおりだが、**載らないコマンドほど help が要る**。help が無いと action とフラグの対応は失敗メッセージから逆算するしかなかった。

## 121. 第120ラウンド（2026-12-02）: business-procedure が出荷 fixture を誤ったコードで拒否していた

未使用の面 `business-procedure` を使い、出荷されている procedure fixture を全部読み、主張どおりに拒否するかを検証した。生出力は[第120ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND120_PROCEDURE_SCHEMA_REFUSAL_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

| 主張 | 実測 | 判定 |
| --- | --- | --- |
| 手作業Stepは actor と instruction を保つ | manualSteps 3件 | **成立** |
| 承認と差戻しは別分岐 | branches 2件 | **成立** |
| 契機は自動実行ではない | trigger.invocation false | **成立** |
| 未解決の参照は推測しない | BUSINESS_REFERENCE_UNRESOLVED、該当 step の function は **null**（類似で埋めない） | **成立** |

### 見つけた欠陥

`reference/business-system-design/` の fixture 4件のうち **2件が `PROCEDURE_LOAD_FAILED` で拒否**された。`json: unknown field "identityStatus"`。

**しかし README (`reference/business-system-design/README.md:172`) と CLI JSON 契約 (`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:41`) はどちらも `PROCEDURE_SCHEMA_UNSUPPORTED` を約束していた。**

### 原因

スキーマ検査は**厳密 decode の後**にあった。未知 schema の文書は「この schema にフィールドが無いメンバー」で先に落ちるため、`PROCEDURE_SCHEMA_UNSUPPORTED` に到達しなかった。

**なぜ既存試験は通ったか**: `cli_business_procedure_test.go:217` の "schema" ケースは**未知フィールドを持たない**ため、厳密 decode が成功しスキーマ検査に到達していた。**出荷 fixture は unknown member を持つので、この形では再現しなかった。**

### 修正

1. `internal/businessprocedure` に `ErrUnsupportedFixtureSchema` を追加
2. `readBusinessProcedureFixture` は**厳密 decode の前に**スキーマだけを容認的に読む。ただし**ファイルがちょうど1つのJSON文書のときだけ**
3. caller は sentinel を `PROCEDURE_SCHEMA_UNSUPPORTED` にマップ

### 途中で自分の修正が1件の回帰を作った

最初の実装では shortcut を**全ファイル**に適用したため、**2つ目のJSON文書を持つファイルが `PROCEDURE_SCHEMA_UNSUPPORTED` に変わった**（従来は `PROCEDURE_LOAD_FAILED`）。

5つの拒否経路を全部実測する検証を書いていたから見つかった。**shortcut を「ちょうど1文書」に限定**して両方の拒否が生きるようにした。

### 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | shortcut を無効化 | 最初 build failed → **`false &&` 条件にして FAIL** |
| M2 | caller の sentinel マップを削除 | **FAIL** |

### 位置付け

**「約束したエラーコードが出ていない」問題を見つけた回**である。実装にはコードも試験もあったが、**順序が違っていた**ため、出荷 fixture では現れなかった。**試験のフィクスチャが実物より薄い**（unknown member を持たない）ことが、この種の見落しを生む。

## 122. 第121ラウンド（2026-12-02）: workspace-files の「読む/読まない」と manifest digest の主張を実CLIで検証した

未使用の面 `workspace-files` を使い、**管理対象ファイルの一覧**と `readByLoader`・manifest digest の正確さを検証した。**欠陥は見つからなかった。** 生出力は[第121ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND121_WORKSPACE_FILES_MANAGEMENT_2026-12-02/README.md)にある。

### readByLoader は実体に基づく

`reference/workspace` の60ファイル: **true 59件・false 1件**。false は `databases/sales-core/README.md` のみ。

**決定的な検査: `readByLoader` は拡張子ではなく実体を見る。**

| ファイル | extension | readByLoader | 正しいか |
| --- | --- | --- | --- |
| `semantic/sales/predicates.tei.md` | `.md` | **true** | 正しい（言語が読む定義 source） |
| `databases/sales-core/README.md` | `.md` | **false** | 正しい（散文で定義 source でない） |

拡張子 `.md` を機械的に「読まない」とする実装なら `predicates.tei.md` も false になっていた。

### 追加した未読ファイルは黙って落ちない

source root に読み込まれないファイルを4件追加したところ、**4件すべてが `readByLoader: false` で一覧に載り**、extension も正しく出た。「管理対象なのにどの言語も読まない」ファイルが一覧から消えることはない。

### readByLoader:true は「正しい」という意味ではない

故意に不正な `semantic/broken.tei` を置いたところ、`workspace-files` は `readByLoader: true` を返し、`validate` は `DUPLICATE_SEMANTIC_ELEMENT`・`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` を artifact path と byte range 付きで報告した。**この2つは矛盾していない。** `readByLoader` は「読まれる」であり「正しい」ではない。

### manifest digest は manifest だけを見る

baseline では報告値と実際の sha が一致し、**source を1件追加しても動かなかった。** digest が見ているのは `tei.workspace.yaml` だけで、source 集合ではない。

### 途中で自分の検証が1件誤りを生んだ

「manifest 自体を編集したら digest が追従するか」を試したところ `WORKSPACE_LOAD_FAILED` になった。**原因は私が language の宣言まで落としたから**（`predicates.tei.md` は `tei.authoring/v1` を要する）。manifest 編集の追従自体は未検証のままとして記録する。

### 位置付け

**「一覧が実体を正しく報じているか」を確認した回**である。この種の別ファイルは `.md` 1種なので、機械的な拡張子判定でも今回の fixture では見分けが付く — それでも実装は内容で判別していた。

## 123. 第122ラウンド（2026-12-02）: knowledge-data-design-candidate-review の閉じた集合・必須フラグ・照合値ピンを実CLIで検証した

`tei commands` の `selected-read-only-commands` に載る面のうち、**私がまだ使っていなかった最後の1つ** `knowledge-data-design-candidate-review` を検証した。**欠陥は見つからなかった。** 生出力は[第122ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND122_DDCANDIDATE_REVIEW_PINS_2026-12-02/README.md)にある。

### 成立した主張

| 主張 | 実測 |
| --- | --- |
| 候補 kind の閉じた集合 | `frobnicate` → `INVALID_ARGUMENT`、`business-identity, functional-dependency` を列挙 |
| 必須フラグの対 | `-data-design-candidate-fingerprint` だけ → 両方を名指し |
| 照合値ピン3つ | 不一致時 expected と current の両方を報告 |
| kind と指紋の不一致 | kind と指紋の両方を名指し |
| 状態の整合 | `promotionStatus: blocked` が `promotionBlockingReasons` 2件・`businessEvidenceStatus: unresolved` と対応 |

`dataDesignEvidenceCoverageStatus: complete` と `businessEvidenceStatus: unresolved` は矛盾しない — 前者は Data Design 文脈の証拠範囲、後者は業務証拠の解決であり、別の問いである。

### 途中で自分の検証が1件誤りを生んだ

`-expected-data-design-fingerprint` に「一致するはずの値」として `knowledge-context` の出力から**先頭50文字だけ**を切り出した値を渡したところ不一致になった。**原因は私が値を途中で切ったこと**であり、ピンの不具合ではない。

### 位置付け

**「`tei commands` に載る面を全て検証し終えた」回**である。`-subject-kind` に未知の値を渡すと受入値は列挙されないが、これは Workspace 由来の kind で閉じた集合ではないため、列挙できないのが正しい。

## 124. 第123ラウンド（2026-12-02）: rea-compare が候補集合の schema と effect を1文で拒否し、読んだ値も期待値も言わなかった

未使用の面 `three-element rea-candidates` / `rea-compare` を使い、**候補集合を作って比較するCLI経路**を検証した。[#6577](https://github.com/hat47x/tei-platform/issues/6577) を**同ラウンドで起票して実装解消**した。生出力は[第123ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND123_REA_COMPARE_REFUSAL_VALUES_2026-12-02/README.md)にある。

### 先に確認した「成立していた」経路

候補集合を作って `rea-compare` の `-before`/`-after` へ渡す round trip が成立し、**内容の完全性（指紋）・入力の単一性・読めることが全て守られていた**（改竄は `fingerprint does not match its content`、2つ目の文書は `invalid character '{' after top-level value`、存在しないファイルはパスを名指し）。

### 見つけた欠陥

候補集合の `schemaVersion` を v9 にしたものと、`effect` を `read-write` にしたものの**両方**が、同じ1文 `unsupported candidate set schema or effect` で拒否された。**どちらが悪いかも、読んだ値も、期待する値も判らない。**

同じ repository の他の面は両方を言う（`three-element validate` の `GRAPH_SCHEMA_UNSUPPORTED`、`business-procedure` の `PROCEDURE_SCHEMA_UNSUPPORTED`、候補 review の照合値ピン）。**`rea-compare` だけがこの規則から外れていた。**

**なぜ既存試験は通ったか**: `TestThreeElementREACompareRejectsUnqualifiedInputs` は**終了コードとエラーコードしか見ておらず、メッセージの内容は見ていなかった**。

### 修正

1文を2つに分け、それぞれ読んだ値と期待する値を名指しするようにした。schema リテラルは `reaCandidateSetSchemaVersion` として命名した。

### 実測（修正後）

  schemaVersion v9  -> candidate set schemaVersion "tei.rea.candidate-set/v9" is not "tei.rea.candidate-set/v0"
  effect read-write -> candidate set effect "read-write" is not "read-only"
  candidates stdout -> schemaVersion "tei.cli.three-element.rea-candidates/v0" is not "tei.rea.candidate-set/v0"

**最後の1件は副産物である。** envelope を渡した利用者に「あなたが渡したのは CLI の envelope で、期待するのは裸の集合」と**読んだ値で判るようになった。**

### 変異試験と併せて足した試験

1文に戻すと、追加した試験が**両方の不満**を挙げて FAIL。試験は schema と effect が別の文になること・1文に戻っていないこと・CLI stdout を渡したとき読んだ schema を名前で判別できることを検査する。

### 委任

- **Step 3.7 Flash**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Step 5 Preview**（Step Code）: 同じ理由で未実行。
- **Codex CLI**（gpt-6.1-terra、要求ロールを保ったままワーカー差し替え）: `rea-candidates → rea-compare` 経路の調査を実施し、**診断が両値を言わないこと**を指摘した。**ただし Codex は「CLI stdout をそのまま比較入力へ渡せない」を課題として扱っていたのに対し、私の実測ではこれは拒否されて安全だった（#6392/#6413 と違い黙って読まれていない）。差分を検証し、欠陥は「拒否メッセージが値を言わない」であることを確定した。**

### 位置付け

**「同じ repository の他の面が守っている規則に、1面だけ従っていない」非対称を見つけた回**である。指紋・単一性・読めることは全て守られていたが、**「何を期待するか」の伝え方だけが外れていた。** そして、その欠陥は**メッセージを見ない試験**のため見過ごされていた。

## 125. 第124ラウンド（2026-12-02）: 未使用の6面（operation-contract・operation-form・consumer-impact・release-graph・solution-release-graph・migration-fingerprint）の必須フラグ・拒否・既知entityを実CLIで検証した

`tei commands` の `selected-read-only-commands` に**載らない**面のうち、私がまだ使っていなかった6つを検証した。**欠陥は見つからなかった。** 生出力は[第124ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND124_NON_CATALOGUE_SURFACES_2026-12-02/README.md)にある。

### 成立した主張

**必須フラグは名指しされる** — 6面すべてが欠けているフラグを名前で挙げた（`requires -operation`・`-database, -version and -deployment are required`・`-application and -version are required`・`-solution and -version are required`）。Workspace が無い場合も6面すべてが `exactly one of -workspace or -world is required` で2つの選択肢を并べた。

**canonical ID の拒否は受入パターンを名指し** — `invalid canonical id "sales-core" (each dot-separated segment must match [a-z][a-z0-9_]*)`。

**未知の entity は identity を名指し** — `unknown database release sales_core@1.0.0`・`unknown migration 1.0.0 for database sales_core`・`unknown migration 1.0.0 for database no_such_db`・`unknown migration 9.9.9 for database sales_core`。database が存在しない場合も version が存在しない場合も同じ形。

**release-graph は理由付きで断定を避ける** — `deployable: false` を出さず、`reasons` に `database state unavailable: master_data` / `sales_core` を并べる。

### 記録だけ残す観測

`release-graph` は bare JSON（`schemaVersion` を持たない）を出す。`world` も bare write であり、その理由は `isResultEnvelopeCommand` のコメントに #2354 として記録されている。`release-graph` にも同種の記録があるかは確認していない。ただし `release-graph` は `tei commands` に載らず `-h` も明示するため、**envelope 契約の外にあることを自分で宣言している**。この観測は欠陥として起票しない。

### 位置付け

**「catalogue に載らない面も、拒否の質は同じか」を確かめた回**である。載らない6面すべてが、**欠けているフラグ・許すパターン・未知の identity** を名前で挙げていた。**載らないことは発見性の問題であり、拒否の質の問題ではない**ことが確認された。

## 126. 第125ラウンド（2026-12-02）: knowledge-review-handoff → knowledge-review-disclose の5つの境界を実CLIで検証した

未使用の面 `knowledge-review-handoff` / `knowledge-review-disclose` を使い、**引き継ぎを開示へ渡す際の5つの境界**を検証した。**欠陥は見つからなかった。** 生出力は[第125ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND125_HANDOFF_DISCLOSE_EDGES_2026-12-02/README.md)にある。

### 成立した境界

| # | 操作 | 結果 |
| --- | --- | --- |
| 1 | 中身を改竄（`status` を `blocked-unresolved` へ） | `handoff="blocked-unresolved" qualification="applicable" expected="qualified-for-disclosure"` の3値を名指し |
| 2 | 指紋を改竄 | `fingerprint does not match content` |
| 3 | 対象を改竄（`sales.order_line` へ） | `handoff=semantic-data:sales.order_line qualification=semantic-data:sales.order` |
| 3b | その改竄を別subjectへ渡す | 同じ subject mismatch 診断 |
| 4 | モデルが変わった後の古いhandoff | ok:true（**docs の契約通り**: 引き継ぎの照合値は最新性を証明しない） |
| 5 | disclosure result の形 | `handoff`・`qualification` キーを含まない（docs の約束通り） |

### 境界4について補足

docs（`business-system-design-reading-guide.md:366`・`:378`）が「引き継ぎの照合値は開示内容の最新性を証明しない」「照合値が一致し状態が`qualified-for-disclosure`の場合に限り開示を返す」と明示しており、実装はこれに従っていた。**モデルが変われば handoff の中身（指紋）も変わるので、古いhandoffは別の指紋を持つ。** この観測は欠陥として起票しない。

### 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.1-terra / gpt-6.2-sol、要求ロールを保ったままワーカー差し替え）: 2タスク並列で依頼したが、usage limit に到達し未取得（`try again at 12:41 PM`）。**委任結果は事実として使っていない。**

### 位置付け

**「引き継ぎを開示へ渡す」という信頼境界の5つの穴を実測した回**である。5つすべてが塞がり、かつ **改竄・対象違いは「渡された値」と「期待する値」の両方を名指し**していた。docs と実装が矛盾していないことも確認した。

## 127. 第126ラウンド（2026-12-02）: 古い引き継ぎは捨てられる（第125ラウンドの私の誤りを正す）

第125ラウンドの「境界4: モデルが変わった後の古いhandoff → ok:true（docs の契約通り）」は**誤り**だった。生出力は[第126ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND126_STALE_HANDOFF_IS_ENFORCED_2026-12-02/README.md)にある。

### 誤りの原因（測定ミス）

第125ラウンドの検査は `s.replace('    attribute amount type std.number\n', '', 1)` を使ったが、**この文字列は存在しません。** `semantic/sales/order.tei` の該当行は `attribute total type std.money`。つまり **replace は no-op で、モデルは一度も変わらなかった。** 古くない引き継ぎに `ok:true` を返すのは正しい動作であり、私は「古い引き継ぎが通る」と誤読した。

```text
$ grep -F '    attribute amount type std.number' semantic/sales/order.tei
（不一致 — 存在しない）
```

### 正しい実測

正しくモデルを変えて測り直した:

```text
fresh handoff                ok=True status=qualified-for-disclosure
remove one attribute line
disclose with old handoff    ok=False
                             builder review disclosure rejects stale handoff:
                             supplied=sha256:ba17416b...
                             current=sha256:596ae787...
fresh handoff after change   ok=True
```

**「渡された指紋」と「現在の指紋」の両方が名指しされ、古い引き継ぎは拒否される。**

### 訂正した内容

第125ラウンドの README・plan・evidence index の「境界4」を、この実測結果に置き換えた。docs（`:366`）の「引き継ぎの照合値も開示内容の最新性を証明しない」は**開示結果の指紋の使い方**についてであり、*入力*の引き継ぎが古いかどうかの検査とは別である。私はこの2つを混同した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.1-terra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**自分の誤った測定を、後続ラウンドで自力で見つけて正した回**である。同じセッションで4回目の測定ミスであり、**共通の教訓は「変更が実際に起きたことを、変更後の証拠で確認する」**である。今回は `grep -F` で置換対象の存在を確認することで原因を特定した。

**第125ラウンドの「5つの境界すべて成立」という結論自体は、この訂正によってより強くなった。** 境界4も正しく塞がっていた。

## 128. 第127ラウンド（2026-12-02）: `recipes` の契約行不足・`stock-ledger` の例一覧不足・`implementationForm` の同名衝突を直した

第126ラウンドの docs PR（#6632）の CI が `repository-health` で失敗した。**docs のみの PR が Go の失敗で落ちる**ため、原因を追った。生出力は[第127ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND127_INDEX_AND_DUPLICATE_NAME_2026-12-02/README.md)にある。

### CI ログの失敗3件

```text
--- FAIL: TestContractDocumentCoversEveryAdvertisedCommand
    recipes is advertised but has no row in the CLI JSON contract table
--- FAIL: TestExamplesReadmeMentionsEveryExample
    stock-ledger: README.md に載っていない
FAIL  go test -count=1 -timeout 60m ./...
```

**どれも私の変更とは無関係な、main の既存不備だった。**

### 3件の不備と対応

**(1) `recipes` の契約行不足** — `cli_commands.go:64` と `cli_contract.go:101` が登録する enveloped コマンドだが、CLI JSON 契約の表に行が無かった。**#2824 の検査が「advertised な enveloped コマンドは全員表を持つ」ことを要求する。** 行を追加した。

**(2) `stock-ledger` の例一覧不足** — `examples/stock-ledger/` は README を持つ完全な例だが、`examples/README.md` の一覧表に載っていなかった。行を追加し、**「実際のデータベースでの合棒は未実施」を明記**した。

**(3) `implementationForm` の同名衝突（最も重い）** — 同名の `implementationForm` が2つ存在し、**`go vet ./...` と `go test ./...` 全体を壊していた**。個別テストの失敗ではなく、**コンパイルが通らないので全パッケージが赤い**状態。

| ファイル | 署名 | 測っているもの |
| --- | --- | --- |
| `type_form_matrix_test.go:80` | `(NamedImplementation) string` | **registry の decision function** を読む |
| `typed_form_inventory_test.go:37` | `(id string) (typ, form string)` | **実装名の綴り**（`every-` 接頭辞） |

後者のみ `implementationTypeForm` へ改名。**両者は「形」を測るが証拠が違うため、1つに統合せず別名を持つ**方が誠実である、という理由をコメントに残した。

### 実測（修正後）

`TestContractDocumentCoversEveryAdvertisedCommand` ok・`TestExamplesReadmeMentionsEveryExample` ok・`go vet ./...` PASS・`go build ./...` clean・`shippedcoverage` ok・**CI gate 6ステージ全 PASS**。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### NOT RUN

`reference/web-composition/go-host` の `TestE1NodePlanContracts` は引き続き FAIL。ただし**原因は ` /usr/bin/node: bad option: --test`**（この環境の node が `--test` を非対応）であり、**コードの問題ではなく環境の問題**。

### 位置付け

**「docs のみの PR が、main の既存不備で CI を赤くする」状況から、main を直した回**である。目的文の「ドッグフーディングを妨げるものは自身で対応～解消します」に最も直接当たる作業だった。

**特に `implementationForm` の同名衝突は、Go がコンパイル時にしか見せない種類の「黙って無視される宣言」**である。実行してみるまで壊れていると気づけない。**これが `go test ./...` 全体を無効化していた**ため、並行する全セッションの CI が赤くなっていた可能性がある。

## 129. 第128ラウンド（2026-12-02）: 入口のヘルプ（`tei -h` / `tei help`）が「unknown command」で返っていた

未使用の面 **入口自身**（コマンドではなく `tei` 単体）を検証した。[#6612](https://github.com/hat47x/tei-platform/issues/6612)（前段の Spec Issue）の**実装面の一部を解消**した。生出力は[第128ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND128_ENTRY_HELP_2026-12-02/README.md)にある。

### 実測（修正前）

```text
tei -h     -> stderr "unknown command "-h"" + usage    exit 2
tei help   -> stderr "unknown command "help""           exit 2
tei        -> stderr usage（約60コマンドを1行に並べる） exit 2
tei model locate -h -> stdout usage                        exit 0
```

**サブコマンドのヘルプは動くのに、入口のヘルプが「コマンドが存在しない」**という状態だった。#6185 の教訓（「`-h` を INVALID_ARGUMENT で返すと普通の探索が間違いに見える」）は**サブコマンドだけに適用され、入口には及んでいなかった**。

### 修正

`cmd/tei/main.go` の `main()` 先頭で入口ヘルプを攔ち、`cmd/tei/cli_commands.go` に `isEntryHelp` と `entryHelpText` を追加した。

```text
usage: tei <...全コマンド...> [options]

Run a command with `-h` to read its own flags, for example:
  tei validate -h

`tei commands` lists the read-only commands this CLI advertises,
with each one's required flags and output shape.

A command name this CLI does not dispatch is refused.
```

**`tei commands` が32件についてはもう答えているので、ここで同じ一覧を繰り返さず指すだけにした。** 2箇所に一覧を持つと漂む（#2333 の教訓）。

### 実測（修正後）

| 入力 | 結果 |
| --- | --- |
| `tei -h` / `-help` / `--help` / `help` | **exit 0**・stdout に usage と `tei commands` と例・stderr 空 |
| `tei`（引数なし） | 従来どおり stderr・exit 2 |
| `tei no-such-command` | 従来どおり `unknown command`・exit 2 |
| `tei model locate -h` | 従来どおり |
| `tei version` | 従来どおり動く |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 入口 dispatch を消す（出荷時の状態） | **FAIL** |
| M2 | `tei commands` の言及を消す | **FAIL** |

併せて `cmd/tei/cli_entry_help_test.go`（4ケース）を追加した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: 本ラウンドは依頼しなかった。

### 位置付け

**「最初に打つものが壊れている」を見つけた回**である。#6185 でサブコマンドの `-h` を直したが、**入口には及んでいなかった**。教訓は「ヘルプは全階層で動くべき」であり、私は1階層だけ直して満足していた。

**`tei commands` を繰り返さず指すだけにした**のは、一覧を2箇所に持ちたくなかったからである（#2333）。

## 130. 第129ラウンド（2026-12-02）: docs/first-change.md の公開手順を、そのままの形でCLIから試した

未使用の面 **「最初の一変更」の公開手順**を、ドキュメントのコマンドを**そのまま**打って検証した。**欠陥は見つからなかった。** 生出力は[第129ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND129_FIRST_CHANGE_WALKTHROUGH_2026-12-02/README.md)にある。

### 成立した主張

**手順0** `./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql` → exit 0・1428 bytes・stderr 空。

**手順2** `view` を `TEI_VIEW_PG_DSN` なしで打つと `VIEW_EXECUTION_FAILED: TEI_VIEW_PG_DSN must be set outside the Workspace`。**これは欠陥ではない** — ドキュメントの「用意するもの」（`:9`）が PostgreSQL と `psql` を必須と明記し、`:13` で `export TEI_VIEW_PG_DSN=...` を手順0の先頭に置いている。**DB要求が事前に宣言されており、黙って合成の行へ落ちない。**

**手順1** `unit-price.tei.md` を `semantic/sales/` へ複製。

**手順4** `./tei validate -workspace "$TEI_FIRST_WORKSPACE"` → exit 0・error 0件。追加した規則が載った作業領域が valid。

### 前ラウンドの入口ヘルプとの整合

前ラウンドの入口ヘルプは例として `tei validate -h` を挙げている。`validate` はこの手順の**手順4**で使うコマンドであり、**矛盾しない。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra）: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「ドキュメントの手順を、そのままの形でCLIから試した」回**である。手順0・1・4はそのまま動き、**DBを要する手順2はDB要求を事前に宣言していた。** 初回利用者が黙って合成の行へ落ちる口は無かった。

**一方で「`workspace-files` のファイル件数が0」という形の違い**は、出力形を読み解く必要があり、**前ラウンドで学んだ「JSONの形を数える前に確かめる」教訓がここでも効いた**。

## 131. 第130ラウンド（2026-12-02）: plugin-inventory が宣言済み・未選択・未解決を区別し、影響を狭めることを実CLIで検証した

未使用の面 `plugin-inventory` を使い、**プラグインの状態を「宣言済みなのに環境で選ばれていない」まで区別できるか**を検証した。**欠陥は見つからなかった。** 生出力は[第130ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND130_PLUGIN_INVENTORY_STATES_2026-12-02/README.md)にある。

### 成立した主張

**必須フラグは名指し** — `plugin-inventory requires -environment`。

**8行・4段階・scanState complete** — rows=8・levels=4・roles=8・notModelled=8・authorityLimits=5。3つの状態欄 `declared`/`envSelected`/`resolved` が**別々の欄**として立つ。

**3状態の区別** — 環境から1件外すと:

| 欄 | 外す前 | 外した後 |
| --- | --- | --- |
| `declared` | true | true（変わらない） |
| `envSelected` | true | false |
| `resolved` | true | false |
| `reasonCodes` | `[grant-unverified, runtime-unverified]` | `[env-not-selected, ...]` |
| `remediation` | `[supply-plugin-lock]` | `[select-for-environment, supply-plugin-lock]` |
| `impact` | `unknown` | **`no-data-access`** |

**影響の狭まり** — `impact` が `unknown` → `no-data-access` に**下がる**。未知の影響を「不明」のままにせず、**根拠に応じて評価を下げている**。

**totals がその区別を保つ** — 宣言済み8・選択済み7・解決済み7・合計8 が別個の数として返る。`declared` ≠ `selected` ≠ `resolved` という区別が数でも残る。

**声だけは名前のもの** — 各行に `notModelled: [install, enable, init-failure, invocation, effect]`。**「このCLIはインストールも有効化も起動失敗も呼び出しも効果も測定しない」**と自分から宣言。

**証拠のふたが独立** — `evidence` は `declaration`（ref+フィンガープリント）と `resolution`（ref+版）を別要素として持つ。宣言の指紋と解決の版が混ざらない。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「存在する」と「使う」の区別を、行の3つの状態欄・totals の3つの数・reasonCodes の `env-not-selected`・impact の狭まり、の4層で実測した回**である。特に `impact` が `unknown` から `no-data-access` に**下がる**のは、未知を未知のままにしないという方針が実装されている証拠だった。

## 132. 第131ラウンド（2026-12-02）: knowledge-review-plan は、見つからないsubjectでも計画を返し、その欠落を明示する

未使用の面 `knowledge-review-plan` を使い、**計画コマンドが何を拒否し、何を通すか**を検証した。**欠陥は見つからなかった。** 生出力は[第131ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND131_REVIEW_PLAN_FAIL_OPEN_2026-12-02/README.md)にある。

### 引数の拒否は名指し

| 入力 | exit | message |
| --- | --- | --- |
| 引数なし | 2 | `requires -workspace and does not accept -world` |
| `-workspace` のみ | 2 | `requires -subject-kind and -subject-id` |
| `-world` を渡す | 2 | `does not accept -world` |

### 存在しないsubjectにも ok:true を返す — ただし欠落を明示する

| 入力 | ok | reviewSequence | unresolved |
| --- | --- | --- | --- |
| `kind=frobnicate` / `id=sales.order` | **true** | 7段 | `["source-reference-unavailable"]` |
| `kind=semantic-data` / `id=no.such.subject` | **true** | 7段 | `["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]` |
| `kind=semantic-data` / `id=sales.order`（実在） | true | **11段** | **null** |

**これは欠陥ではなく熟慮された設計である。**

1. **計画は計画であり、変更ではない。** 存在しないsubjectでも計画は立てられる（対象が無いことを確かめるのも計画の一部）。
2. **`unresolved` が欠落を名指しする。** `semantic-element-not-found-in-derived-index` は「派生索引にその要素が無い」と明言する。**黙って空の計画を返していない。**
3. **`reviewSequence` が 11段 → 7段に短くなる。** 実在しないので確認できる段が減ったことが**長さで判る**。

### 12の停止規則と11段の確認手順

実在するsubjectの計画は12の `stopRules` を運ぶ。特に `do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` が、**上の「存在しないsubject」の扱いを正当化している**。「無い」を「否定の証拠」にしない、と自分で規則に書いている。

11段の確認手順は各段が「何を見るか」を名指しし、段10は `form-minimum-semantic-delta-proposal-without-inventing-missing-meaning` と、**段名自体に「欠けた意味を発明しない」を含む。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「存在しない対象に ok:true を返すのは欠陥か」を実測した回**である。最初は欠陥と疑った。**実際は、`unresolved` で欠落を名指しし、段数を減らし、`do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` という停止規則で裏付けられた、意図的な設計だった。**

**教訓は「ok:true は成功とは限らない。何を返しているかを読む」**である。`ok` だけを見て判定していたら、私は誤って起票していた。

## 133. 第132ラウンド（2026-12-02）: review-plan の照合値と unresolved が、モデルの validate 失敗を映さない

前ラウンドの NOT RUN だった `-expected-review-plan-fingerprint` の照合を検証した。**照合値ピンは両方向に動く**ことを確認したが、その先に欠陥が出た。**起票**: [#6713](https://github.com/hat47x/tei-platform/issues/6713)。生出力は[第132ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND132_REVIEW_PLAN_VALIDATION_BLIND_2026-12-02/README.md)にある。

### 成立していたこと

| ケース | 結果 |
| --- | --- |
| 一致するピン | exit 0・計画を返す |
| `sha256:00`（不一致） | exit 1・`fingerprint mismatch: expected=sha256:00 current=sha256:36d7178b...` |

**expected と current の両方を名指しする。** 形式としては正しい。

### 見つけた欠陥

`semantic/sales/order.tei` から attribute を1行削ると **`tei validate` は5件の error を出す**が、review-plan は:

```text
before (healthy):  fp=sha256:36d7178b... unresolved=null
after  (5 errors): fp=sha256:36d7178b... unresolved=null
                   recommendedSections=[source, definition, data-design, dependencies]
```

**同じ照合値・`unresolved` は null・同じ区画。** 一方 `data Order` 宣言ごと消すと `unresolved=["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]` で検出される。

**「subject が無い」は検出される。「subject はあるが中身が壊れている」は検出されない。** ここが欠陥の境界である。

### 原因

`internal/knowledgecontext/builder_review.go:33` の `BuildBuilderReviewPlan` は `Context` から `availableDisclosureSections(ctx)`・`ctx.DataDesign` の候補・`ctx.Unresolved`・`ctx.Subject` だけを読む。**`Context` に validation 結果が入っておらず、`knowledge-context` の出力にも validation 欄が無い。** したがって plan は「モデルが validate を通るか」を原理的に知り得ない。

`stopRules` は `refresh-review-plan-before-reusing-cached-routing` を持つが、更新しても validate の失敗は載らないので直らない。

### 影響

1. **照合値ピンが freshness の証明にならない。**
2. **`unresolved: null` を「未解決が無い」と読むと誤る。** 実際には5件の error がある。
3. **`stop-when-required-evidence-or-authority-is-unresolved` は発火しない。**

### 提案（issue に記載）

`knowledge-context` に validation 要約を載せ、`BuildBuilderReviewPlan` がそれを `unresolved` へ畳む。`unresolved` に `model-validation-has-errors` のような語を足せば既存の `stopRules` がそのまま効く。あるいは照合値に World / Source Index の fingerprint を含める。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**前ラウンドの NOT RUN を埋めたら、その先に欠陥が出た回**である。「照合値が両方向に動く」ことは確認できたが、**「照合値が何を証明するか」は別の問いだった。** 形式が正しいことと、内容が意図を満たすことは違う。

**前ラウンドで「ok:true は成功とは限らない」を学んだ直後に、「照合値が一致することは新鮮とは限らない」を学んだ。** 同じ形の誤りである。

## 134. 第133ラウンド（2026-12-02）: review-plan がモデルの validate 失敗を unresolved として名指しするようになった

[#6713](https://github.com/hat47x/tei-platform/issues/6713)（前ラウンドで起票）を**同セッション内で実装解消**した。生出力は[第133ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)にある。

### 修正

**(1) `Context` に validation の要約を載せる** — `Validation *ValidationSummary`（`errorCount` と `codes`）。`Build` が `validation.Validate(w)`（**CLIの `validate` と同じ関数**）を呼び、error があれば記録する。**warning は載せない**（subject を使えなくしないし、件数が無関係な理由で動く）。

**(2) 計画がそれを `unresolved` へ畳む**:

```go
if ctx.Validation != nil && ctx.Validation.ErrorCount > 0 {
    unresolved = append(unresolved, "model-validation-has-errors")
}
```

**既存の停止規則 `stop-when-required-evidence-or-authority-is-unresolved` がそのまま効く**ように、新しい語を既存の `unresolved` の仕組みへ入れた。**新しい停止規則を足していない。**

### 実測（修正後）

| 対象 | 結果 |
| --- | --- |
| 壊れたモデルの計画 | `unresolved=["model-validation-has-errors"]`・`fp=sha256:44c18600...` |
| **古いピン** | **exit=1**・`mismatch: expected=sha256:36d7178b... current=sha256:44c18600...`（**前ラウンドでは exit=0 で通っていた**） |
| `knowledge-context` | `validation={"errorCount": 5, "codes": [...5件...]}` |
| 健全なモデル | `validation` 欄なし・`unresolved: null`・`fp=sha256:36d7178b...`（**既存の証拠と比較できる**） |

### 既存の設計と衝突しないことの確認

既存試験 `TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` は「**知識の内容が変わっても照合値は動かない**」ことを固定しつつ、「**`unresolved` の語が変われば照合値が動く**」ことも固定している。**今回の修正は、まさにその認められた経路（`unresolved` の語）を使っている。** 知識の内容を照合値へ混ぜていない。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | validation を `unresolved` へ畳まない（**出荷時の状態**） | **FAIL** |
| M2 | `ErrorCount == 0` でも畳む | **FAIL** |

併せて `internal/knowledgecontext/builder_review_validation_test.go`（3ケース）を追加した。

### NOT RUN

- `knowledge-review-handoff` / `disclose` がこの新しい `unresolved` をどう扱うか（**未検証**。handoff は `qualified-for-disclosure` を要求するので、壊れたモデルでは handoff が作れなくなる可能性がある。**次ラウンドで確認する**）。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**前ラウンドで起票した欠陥を、同じセッション内で実装解消した回**である。**新しい停止規則を足さず、既存の `unresolved` の仕組みへ語を1つ足すだけで済ませた**のは、既存の設計が既に正しい形をしていたからである。

**「既存試験が何を固定しているかを読んでから直した」**のも要点だった。`TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` が「内容ではなく経路を映す」と明示していたため、**知識の内容を照合値へ混ぜずに済んだ。**

## 136. 第135ラウンド（2026-12-03）: 自分を赤くした2つのチェックは、どちらも main で赤い

PR [#6781](https://github.com/hat47x/tei-platform/pull/6781) が赤い。**自分の変更を疑う前に、main が同じように赤いかを測った。** 生出力は[第135ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND135_RED_CHECKS_ARE_MAIN_2026-12-03/README.md)にある。

### 赤いチェック1: `repository-health` — 私の変更に由来するが改善

```text
diagnostic_code_coverage_test.go:75: SAVE_PG_DELETE_ON_CREATE has no test that mentions it
... 13件
```

**clean main `1c08f220a` で 28件、PR head で 13件。** このチェックは**main でも赤く**、私の PR は 28 → 13 に減らしたが 0 にはできていない。**許可リストのラチェットが上限5を強制し main は既に5件のため、13件を追記して緑にすることは構造的にできない。**

### 赤いチェック2: `postgres-suites` — 私の変更とは無関係、main で赤い

```text
$ gh run list --workflow tei-postgres-unrun-suites-ci.yml --limit 12
    failure      fix/saveunit-diagnostic-codes
    failure      main
    failure      main
```

**main の run が2件とも `failure`。** 私のブランチの `failure` はその並びに含まれるだけである。

この workflow の「SKIPとFAILの検証」ステップは、**実 PostgreSQL を要する試験が DSN を与えたのに SKIP した**場合と **FAIL した**場合に落とす。**main で赤いということは、この門が main の時点で既に鳴っている**ということである。私の追加試験は**DB を一切使わない**ので、この門には触れない。

### 重複作業の発見

並行セッションが同じ問題に着手していた。

| PR | 減らした量 |
| --- | --- |
| [#6800](https://github.com/hat47x/tei-platform/pull/6800) | 28 → 26（2件） |
| **[#6781](https://github.com/hat47x/tei-platform/pull/6781)（本ラウンドの作業）** | **28 → 13（15件）** |

**両方とも許可リストは増やしていない。** 両 PR に相互参照のコメントを残した。

### #6713 の解消を確認して close

前ラウンドの PR [#6740](https://github.com/hat47x/tei-platform/pull/6740) が **merge `6c0b4a99c` で統合済み**。main で `builder_review.go` の fold・`context.go` の Context field・試験ファイル・証拠・計画 §134 のすべてを確認し、[#6713](https://github.com/hat47x/tei-platform/issues/6713) を close した。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「自分の PR が赤いとき、まず main が赤いかを見る」を実行した回**である。**2つの赤のうち1つは私の変更に由来するが改善であり、もう1つは main 由来で私の変更とは無関係**だった。

**「赤い＝自分のせい」と決め込むと、main の不備を直す代わりに自分の変更を歪めることになる。** 逆に「赤い＝main のせい」と決め込むと、28 → 13 の改善を緑と偽ることになる。**両方を実測で切り分けた。**


## 137. 第136ラウンド（2026-12-03）: 「宣言されている」を確かめる試験は「到達できる」を保証しない（変異試験で証明）

3つのセッションが同じ `SAVE_PG_*` 未被覆問題（[#6758](https://github.com/hat47x/tei-platform/issues/6758)）に着手していた。[#6804](https://github.com/hat47x/tei-platform/pull/6804) が「試験を足して緑にする」と主張していたため、**その試験が実際に何を保証するかを変異試験で測った。** 生出力は[第136ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)にある。

### #6804 の試験

```go
source, err := os.ReadFile("postgres.go")
declared := string(source)
for _, code := range []string{"SAVE_PG_DECIMAL_WIDTH", ...28件...} {
    if !strings.Contains(declared, `"`+code+`"`) { t.Errorf(...) }
}
```

**`postgres.go` をテキストとして読み、リテラルが在るかを `strings.Contains` で見る。** 到達可能性は見ていない。

### 変異試験の結果

| 変異 | 内容 | #6804 の試験 |
| --- | --- | --- |
| **M1** | リテラルごと消す（`NO_DATA` の return を別コードへ） | **FAIL**（捉える） |
| **M2** | **リテラルは残し、分岐を死にする**（`if false && ...`） | **PASS**（**捉えない**） |

M2 の実測:

```text
literal still present: 1
$ go test ./internal/saveunit -run TestPostgresDiagnosticCodesAreDeclared -count=1
ok  	tei/internal/saveunit	0.007s
```

**放出できないコードを「宣言されている」と認める。**

### 何が問題か

`tools/repository-plan-check` の当該テストのコメント:

> A diagnostic code is a contract: a caller branches on it, and a reader treats it as something that can be returned. **A code that no test mentions cannot be shown to be reachable**, and the run-time value then means less than its name suggests (#4032).

**求められているのは「到達できる」ことであり、#6804 が確かめるのは「テキストに在る」ことである。** #6804 の PR 本文も「各コードが実際に到達可能かは検証していません」と自認している。**その自認は正直である。問題は、緑になったことで #6758 が閉じられ「到達可能性は未検証」という事実が消えることにある。**

### #6781 との比較

| PR | 手法 | M2 で落ちるか |
| --- | --- | --- |
| #6804 | テキスト検索 | **落ちない** |
| #6781 | 15コードは**実際に呼ぶ**、残り13件は実DBが要り**ラチェット上限5で許可リストに入れられない** | 15コードは落ちる |

**#6781 は 28 → 13 で緑にならない。** それは弱さではなく、**緑にならないことを明示する**という主張である。

### 両 PR に実測を残し、選択肢を3つ提示

- [#6804 へのコメント](https://github.com/hat47x/tei-platform/pull/6804#issuecomment-7360419423)
- [#6781 へのコメント](https://github.com/hat47x/tei-platform/pull/6781#issuecomment-7360420202)

**(a) #6804 を採りテストの意味を「宣言されている」へ弱める**、**(b) #6781 を採り main は赤いまま**、**(c) #6804 を採ったうえで #6758 を「到達可能性は未検証」として開いたまま残す**。**(c) を推した。**

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### 位置付け

**「緑になる試験」が「何を保証するか」を変異試験で確かめた回**である。**M1（削除）は捉えるが M2（到達不能化）は捉えない**という非対称を実測で示した。

**緑は主張である。** 「緑になった」と「保証したいことが保証された」は別であり、**その差は変異試験でしか見えない。** 私は #6804 の honest な「未確認」節を評価しつつ、**緑によってその但し書きが消えること**を問題として指摘した。

## 145. 第145ラウンド（2026-12-04）: 私の PR を長く止めていた main の赤が解消され、7つの PR すべてが緑へ向かった

私の PR が長く `repository-health` で赤かった。原因は main の `TestExportedStringConstantsHaveATestOrAnEntry`（6つの定数が未被覆）で、**別セッションの #6981 が対応中**だったため私は着手しなかった（第142ラウンド）。**その #6981 が長く OPEN のままだったので、状況を測り直した。** 生出力は[第145ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND145_BLOCKER_CLEARED_2026-12-04/README.md)にある。

### 実測: main の赤は解消されていた

```text
$ go test ./tools/repository-plan-check -run TestExportedStringConstantsHaveATestOrAnEntry
ok  	tei/tools/repository-plan-check	4.527s
```

**6つの定数すべてが試験から言及されている。** 別の修正が main に入った。

**#6981 は廃止状態だった**: `createdAt == updatedAt`（作成時から未更新）、`mergeable=CONFLICTING`、**6チェック失敗**。**私は「任せた」まま何ラウンドも待ったが、相手は動いていなかった。**

### 7つの PR をすべて main へ追随させた

| worktree | ブランチ | behind（前） | 結果 |
| --- | --- | --- | --- |
| `r154fix-wt` | `fix/crud-gaps-never-null` | 5 | conflict なし |
| `r153-wt` | `docs/round143-graph-degrees-direction` | 7 | conflict なし |
| `r152-wt` | `docs/round142-red-is-constants` | 9 | conflict なし |
| `r151-wt` | `docs/round141-plugins-md-verified` | 7 | conflict なし |
| `r150-wt` | `docs/round140-plain-contract` | 7 | conflict なし |
| `r149-wt` | `docs/round139-adoption-converged` | 7 | conflict なし |

**最初は4つだけ同期し、`r151-wt`/`r150-wt`/`r149-wt` を忘れた。** そのため #6993・#6985・#6980 だけが古い head のまま赤く残った。**測り直して気づき、3つを追加で同期した。**

### 実測（同期後）

```text
$ go test ./tools/repository-plan-check     # r154fix-wt にて
ok  	tei/tools/repository-plan-check	42.902s
```

**plan-check が完全に緑になった。** `crud-gaps` の修正試験も ok。

### CI

| PR | 状態 |
| --- | --- |
| #7005（`crud-gaps` 修正） | 4 pass / 4 pending / **0 fail** |
| #7010・#6996・#6985 | 1 pass / 1 pending / **0 fail** |
| #7000・#6993・#6980 | 0 pass / 2 pending / **0 fail** |

**失敗が1つも無い。**

### 教訓

**「別セッションが対応中だから任せる」は、その PR が動いている間だけ正しい。** #6981 は作成時から一度も更新されず、CONFLICTING のまま6チェック失敗で止まっていた。**「任せた相手が止まっていないか」を定期的に測る必要がある**（`createdAt == updatedAt` がその徴候）。

**そして、同期を一度にやったつもりで3つの worktree を飛ばした。** 「7つの PR」を「4つ」と数え間違えたのは、**worktree の一覧を数えずに記憶で列挙した**ためである。**対象の一覧は毎回、機械的に列挙する。**
## 144. 第144ラウンド（2026-12-04）: `three-element validate` が4欄を null で返し、`errorCount: 0` と矛盾する
前ラウンド（[#7003](https://github.com/hat47x/tei-platform/issues/7003)）で `crud-gaps` の `gaps: null` を見つけた。**同じ型の欠陥が他の投影にもあるかを機械的に走査した。** 起票: [#7007](https://github.com/hat47x/tei-platform/issues/7007)。生出力は[第144ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND144_VALIDATE_NULL_ARRAYS_2026-12-04/README.md)にある。
### 走査結果: three-element の11サブコマンド
| サブコマンド | exit | null 配列 |
| --- | --- | --- |
| **`validate`** | 0 | **`diagnostics`・`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` の4つ** |
| `crud`・`crud-snapshot`・`cross-reference` | 0 | なし |
| `crud-gaps` | 0 | `gaps`（**#7003 で修正中**） |
| `crud-cell`・`diff`・`impact`・`merge`・`review-aggregate` | 2 | なし（**必須フラグをすべて名指し**） |
**必須フラグはすべて名指しされた**（`crud-cell` は4つ、`diff` は2つ、`merge` は3つを列挙）。
### `validate` の実測
```text
ok=true  errorCount=0  warningCount=0  infoCount=0
NULL:  diagnostics / unusedData / unreferencedFunctions / missingBusinessMapping
```
**`errorCount: 0` と `diagnostics: null` が同居している。** 前者は「診断を数えた結果0件」、後者は「診断が無い（あるいは計算していない）」。**読者には区別できない。**
`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` も同じで、**3つは「これが空なら良い状態」という意味を持つ欄である。空と不明を取り違えると「問題なし」と誤読する。**
### 同じ repository の中に、明示された原則がある
`cmd/tei/cli_business_procedure_test.go:158`:
```go
t.Fatal("diagnostics is null; a reader cannot tell 'none' from 'absent'")
```
**「null だと読者は `none` と `absent` を区別できない」と、その試験は明言している。この repository は、この性質を既に欠陥として認識している。**
### 他の投影は null を返さない（実測）
```text
workspace-files 0 / source-index 0 / requirements 0 / recipes 0
```
**4つとも null 配列を1つも出さない。`three-element validate` だけが4つ出している。**
### 原因（推定）
`internal/threeelement/validate.go:81-84` の4つのスライスに `omitempty` が無く、`buildReport`（`:203-205`）が `model.UnusedData()` 等の戻り値をそのまま代入している。**それらが「該当なし」のとき nil を返す**ため marshal で `null` になる。**同じパッケージの `crud_gaps.go:17` には「`Gaps` は決して null でない」と明記されており、パッケージ内で扱いが揃っていない。**
### 提案（issue に記載）
**4つの欄を「該当なし」のときに空スライスで返す**（`crud_gaps` と同じ方針へ揃える）。**この性質を試験で固定する。**
**さらに、repository 全体で「投影の配列欄に null を出さない」検査を1つ置くことを提案した。** 今は4つの投影を手で測って差を見つけたが、**同じ差は他の投影にもあり得る。**
## 141. 第141ラウンド（2026-12-04）: #6948 の文字化け修復を実測で検証し、直っていない前提の発見を1つ記録した
私が起票した [#6948](https://github.com/hat47x/tei-platform/issues/6948) は既に close されていた。**「close されている」と「直っている」は別なので、実測で確かめた。** 生出力は[第141ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND141_PLUGINS_MD_REPAIR_VERIFIED_2026-12-04/README.md)にある。
### 実測: 修復は完了している
| 項目 | 壊れた版（`6b029b3f3`） | 修復後（`HEAD`） |
| --- | --- | --- |
| U+FFFD の数 | **7734** | **0** |
| U+FFFD を含む行 | 166 | **0** |
| 半角カナ | — | **0** |
| CJK 文字 | — | **8445** |
| UTF-8 として厳格に decode | — | **成功** |
**読める日本語になっている。** 修復コミットは `d27c8ec94`。
issue は「7682個・164行」と書いたが、私は壊れた版 `6b029b3f3` で **7734個・166行** を測った（issue は `5f6c6fd76` を測った）。**測った版が違うためで、issue の主張の方向は正しい。**
### 記録だけ残す観測: `docs/plugins.md` に BOM がある
**`docs/plugins.md` は UTF-8 BOM（`EF BB BF`）で始まる。`docs/*.md` の中で BOM を持つのはこの1ファイルだけ。**
```python
first line repr: '\ufeff# プラグインと配布一式'
startswith "# ":      False
startswith BOM + "# ": True
```
| 版 | 先頭3バイト | BOM |
| --- | --- | --- |
| `66aa7647d`（文字化け前の健全版） | `efbbbf` | **YES** |
| `6b029b3f3`（壊れた版） | `efbbbf` | YES |
| `d27c8ec94`（修復） | `efbbbf` | YES |
**BOM は文字化けより前から在る。修復コミットが持ち込んだものではない。**
| 影響 | 結果 |
| --- | --- |
| `tools/repository-plan-check` の doc 検査 | **ok** |
| 見出しの認識 | **H1 が `"# "` で始まらない** |
| 他ファイルとの一貫性 | **`docs/` で唯一 BOM を持つ** |
**この観測は起票しない**（第124ラウンドの `release-graph` の bare JSON と同じ扱い）。理由:
1. **pre-existing であり、私のラウンドが作った回帰ではない。**
2. **壊れている検査が今は無い。**
3. **「将来の検査が壊れ得る」だけでは、起票の優先度を正当化できない。**
**記録として残すのは、次に「H1 が `# ` で始まる」検査を書く人が、この1ファイルで詰まらないようにするためである。**
## 146. 第146ラウンド（2026-12-04）: 私の8つの PR を赤くしているのは `tei-studio` の未分類の公開メソッドだった
前ラウンドで「main の `TestExportedStringConstantsHaveATestOrAnEntry` が解消し、7つの PR から失敗が消えた」と記録した。**その後の CI settle で8つすべてが `repository-health` で失敗したため、原因を測り直した。** 起票: [#7024](https://github.com/hat47x/tei-platform/issues/7024)。生出力は[第146ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND146_STUDIO_BRIDGE_UNCLASSIFIED_2026-12-04/README.md)にある。
### 実測: 赤の正体は `tei-studio` の3試験
```text
--- FAIL: TestStudioReadmeBridgeMethodCountMatchesTheService
    README.md says 19 StudioBridge methods and main.go declares 20 ([... SettingsProjection ...])
--- FAIL: TestNormalStudioBridgeUsesHostSelectedLocalInspector
    Studio Bridge exported surface changed
--- FAIL: TestServerBridgeExportedMethodInventoryRequiresReview
    new Wails Server exported method "SettingsProjection" has no exposure classification;
      review before adding it to the shared-host surface
```
**`repository-health` の6ステージは PASS。落ちたのは `nested Go modules are declared and verified` の1ステージだけ。**
### 前ラウンドの記録は誤りだった
前ラウンドは「**失敗が1つも無い**」と書いた（`0 fail`）。**その時点では本当に pending だけで失敗が無かった。しかし settle 後に8つすべてが失敗した。**
**原因の認識が誤っていたわけではない。「pending の間に『失敗が無い』と書いた」のが早すぎた。pending は「まだ判らない」であって「失敗しない」ではない。**
### 私の変更とは無関係であることの確認
| PR | 変更 |
| --- | --- |
| #7005 | `internal/threeelement/crud.go` の1行（`var gaps` → `gaps := []CRUDGap{}`） |
| #7017・#7010・#7000・#6996・#6993・#6985・#6980 | docs のみ |
**`cmd/tei-studio` を1行も触っていない。**
### ローカルで再現できない理由
`cmd/tei-studio` は**入れ子の Go module** であり、かつ **GUI のシステムライブラリを要する**:
```text
No package 'webkitgtk-6.0' found / Package 'gtk4' was not found
Package 'libsoup-3.0' was not found / Package 'gio-unix-2.0' was not found
FAIL	tei/cmd/tei-studio [build failed]
```
**したがって CI の値だけが根拠である。** この制約は記録に残す。
### 起票
[#7024](https://github.com/hat47x/tei-platform/issues/7024) に、3試験の実測・`SettingsProjection` が分類を持たないこと・README の数（19 対 20）・提案（分類へ登録／README 更新／`host_selected_test.go:34` を名指しへ強化）を書いた。
**`server_bridge_surface_test.go:85` の `NOT PUBLIC-QUALIFIED`（`ExecuteCommand` 系・`OpenShoDocument`・`ResumeShoDocument`・`PlanCommand`）は `SettingsProjection` とは別の、既存の指摘である**ことも区別して書いた。
## 142. 第142ラウンド（2026-12-04）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった
私の3つの docs PR（[#6980](https://github.com/hat47x/tei-platform/pull/6980)・[#6985](https://github.com/hat47x/tei-platform/pull/6985)・[#6993](https://github.com/hat47x/tei-platform/pull/6993)）が `repository-health` で赤い。**自分の変更を疑う前に、main が同じように赤いか、そして失敗の中身が何かを測った。** 生出力は[第142ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND142_RED_IS_THE_CONSTANTS_TEST_2026-12-04/README.md)にある。
### main も同じテストで赤い
```text
$ go test ./tools/repository-plan-check     # clean main を detach して実行
--- FAIL: TestExportedStringConstantsHaveATestOrAnEntry (2.34s)
```
### 失敗の中身は6つの定数
CI の `repository-health` ログ（run `47338249929`）:
```text
internal/settingsenv/resolve.go/FailureDuplicate is a declared word that no test mentions
internal/settingsenv/resolve.go/FailureMissingRequired ...
internal/settingsenv/resolve.go/FailureSecretStatedNonSecretly ...
internal/settingsenv/resolve.go/FailureUndeclared ...
internal/syntax/message_table_authoring.go/MessageColumnKind ...
internal/syntax/message_table_authoring.go/MessageColumnText ...
```
**計測値: `declared word that no test mentions` 6件、`has no test that mentions it`（診断コード側）0件。**
### #6981 の差分と完全一致
[#6981](https://github.com/hat47x/tei-platform/pull/6981)（"main で未カバーだった設定の失敗語彙とメッセージ列の語を、生成されることごと固定する"）の差分が名指す6つは、**CI が挙げた6つと1件も違わない。** **別セッションが既に対応中の同じ欠陥である。**
### 判断: 同じ作業をしない
1. **失敗の中身が完全一致している**（6対6）。
2. **#6981 は OPEN で、既にその6つを固定する試験を書いている。**
3. **同じ欠陥に2つの PR を出すと、片方が conflict し、片方が close される**（#6781 と #6800 で実際に起きた）。
**代わりに、3つの docs PR を main に追随させ、`repository-health` 以外が緑であることを確認した。**
### 3つの PR を同期した
| PR | 内容 | 同期 | リンク検査 |
| --- | --- | --- | --- |
| #6980 | 第139ラウンド（収束の記録） | **conflict なし** | ok / ok |
| #6985 | 第140ラウンド（3つの契約の形） | **conflict なし** | ok / ok |
| #6993 | 第141ラウンド（#6948 の修復検証） | **conflict なし** | ok / ok |
**3つとも2コミット後ろだったが conflict なく取り込めた。** docs のみなので索引行が互いに離れており衝突しない。**CI は3つとも 1 pass / 1 pending**（pending が `repository-health`。#6981 が入るまで赤）。

## 139. 第139ラウンド（2026-12-04）: 同じ欠陥に main も独立に到達し、main の修正の方が強かった
前ラウンドで起票した [#6814](https://github.com/hat47x/tei-platform/issues/6814)（`adoption-plan` が「unsupported command」を返す）を解消する PR [#6972](https://github.com/hat47x/tei-platform/pull/6972) を出した。**main を351コミット取り込むと conflict したので、まず「main が既に直していないか」を測った。** 生出力は[第139ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND139_ADOPTION_CONVERGED_2026-12-04/README.md)にある。
### 実測: main は既に直っていた
```text
$ tei adoption-plan -workspace reference/workspace
  {"ok":false,"error":{"code":"INVALID_ARGUMENT",
                       "message":"adoption-plan requires -workspace and -observed"}}
```
**「unsupported command adoption-plan」は返らない。** 修正は **`4a4285c0f`** で、**commit message が私の診断とほぼ同じ内容**だった:
> adoption-plan は isResultEnvelopeCommand に含まれるため、共有ルータ resultCommandJSON が先に受け取り、その switch が adoption-plan を知らないので `unsupported command adoption-plan` を返していた。単体試験は adoptionPlanJSON を直接呼ぶので緑のままだった。
### main の修正の方が強かった点
| | 私の PR #6972 | main `4a4285c0f` |
| --- | --- | --- |
| dispatch を前に移す | ✓ | ✓ |
| 実バイナリ起動の回帰試験 | ✓ 3件 | ✓ 3件 |
| **負の対照（修正を戻すと落ちる）** | 変異試験で確認 | **commit message に明記され実測** |
| **副産物** | — | **fixture の Workspace が不正（`PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY`）で `workspace.Load` が検証しないため単体試験では見えなかった。2つの fixture を修正** |
**私は #6972 を close し、#6814 も close した**（main の修正で解消済みのため）。
### 私の側の学び
1. **同じ欠陥に独立に到達した。** 32コマンドの総なめ（私）と main 側の別経路。**診断が一致したことは、原因の理解が正しかったことの裏付け**である。
2. **私の最初の修正（一覧から外す）は誤りだった。** `-json` が壊れることを既存の `TestEveryAdvertisedSchemaVersionIsTheEmittedOne` が捕まえた。**正しい修正に辿り着くには、その失敗が必要だった。**
3. **「変異が当たらないとき」の切り分け。** 私の最初の変異は構文エラーで壊れていた。`git show HEAD:<file>` で出荷時そのままに戻すのが確実である。
### 併せて確認した現状
| 項目 | 状態 |
| --- | --- |
| #6758（saveunit 28件未被覆） | **CLOSED**・main で uncovered 0 |
| #6804（テキスト検索の試験） | **CLOSED**（main は実際にコード経路を呼ぶ試験を採用。`os.ReadFile` を使う試験は無い） |
| #6810・#6805 | **MERGED** |
| #6814 | **CLOSED** |
**main の saveunit 試験は `os.ReadFile` を使わず、実際に `validatePostgresMapping` 等を呼んでいる**（`postgres_codes_test.go` の SAVE_PG 出現18回・`os.ReadFile` 0回）。**第136ラウンドで指摘した「テキスト検索は到達可能性を保証しない」が、最終的に正しい方向へ落ちたことの確認**である。

### 位置付け
**「自分の修正が不要になった」ことを、自分の側から実測して認めた回**である。conflict を解消する前に「main が既に直していないか」を測ったのが正解だった。**測らずに conflict を解消していたら、同じ修正を二重に積み、main の優れた負の対照と fixture 修正を壊す危険があった。**
**重複は失敗ではない。** 独立に同じ診断へ到達したこと自体が裏付けであり、**どちらが優れているかを比べて劣った方を引っ込める**のが正しい振る舞いである。

## 140. 第140ラウンド（2026-12-04）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）
catalogue が32 → 45 コマンドに増えたので、新しく載った11コマンドを総なめした。**欠陥は見つからなかった。** 生出力は[第140ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND140_PLAIN_CONTRACT_2026-12-04/README.md)にある。
### 総なめの結果
| コマンド | 必要フラグなしでの応答 |
| --- | --- |
| `settings-sheets`・`messages` | 封筒で `requires -workspace and does not accept -world` |
| `graph` | 封筒で `graph requires -workspace` |
| `plugin-package-adoption`・`-conformance`・`-dependency-closure` | 封筒で `requires -package` |
| `plugin-package-switch` | 封筒で `requires -current and -target` |
| `plugin-catalog-search` | 封筒で `requires exactly one of -workspace or -world` |
| **`decide`** | **exit 1・stdout 空・stderr `decide requires -workspace`** |
| **`decisions`** | **exit 1・stdout 空・stderr `decisions requires -workspace`** |
**9件は封筒で名指しし、2件は stderr だけだった。**
### 最初は欠陥と疑った — 契約を読むと契約どおりだった
```text
$ tei decide -workspace reference/workspace
  exit=1  stderr "decide requires -operator: the decision to apply, named by its operator"
$ tei decisions -workspace reference/workspace
  exit=0  stdout "no decision table is stated"
$ tei decisions -workspace reference/workspace -format json
  exit=0  {"decisions": []}
```
`cmd/tei/cli_contract.go`:
```go
{Name: "decide",    Output: "text; json when -format json", JSONContract: "plain"}
{Name: "decisions", Output: "text; json when -format json", JSONContract: "plain"}
```
**契約の種類は3つある:**
| `jsonContract` | 件数 | 意味 |
| --- | --- | --- |
| `enveloped` | **42** | 成功・失敗とも `{schemaVersion, ok, result|error}` の封筒 |
| `plain` | **2**（`decide`・`decisions`） | 既定はテキスト、`-format json` のときだけ JSON。失敗は stderr |
| `raw` | **1**（`world`） | 封筒なしの裸の出力 |
**`decide`/`decisions` は `plain` 契約であり、stderr で exit 1 は契約どおり。欠陥ではなく、私の前提（「全コマンドが封筒で答える」）が誤りだった。**
### 教訓
**私は前ラウンドまで「catalogue のコマンドは封筒で答える」という前提で総なめしていた。** 実際には3種類の契約があり、**`jsonContract` を読まずに「形が違う＝欠陥」と判断すると誤報になる。**
**これは第131ラウンドの「`ok:true` は成功とは限らない」と同じ形の誤りである** — **観測した形が期待と違うとき、まず「期待が正しいか」を確認する**必要がある。

### 委任

Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。

### NOT RUN

- マージ（CI が pending のため本ラウンドでは行わない）。
- #6981 の扱い（放棄された PR の close は Owner 判断）。
- BOM を除去した場合に既存の検査が全て通るかの検証（**除去はしていない**）。
- 修復コミットの再発防止検査が BOM も見るか（**見ていないことを確認済み**）。
- 修正と再検証（本ラウンドは起票のみ）。
- ローカルでの `cmd/tei-studio` 試験（**GUI ライブラリ不足で不可**）。
- `decide` の成功経路（`-operator` に有効な operator を渡す）。**decision table を持つ Workspace が要る**（reference/workspace には無い: `no decision table is stated`）。
- `world` の `raw` 契約の詳細（別ラウンドで扱う）。
- 実DB・実Provider・実Host、HTTP・Desktop。

### 位置付け

**「任せた相手が止まっていないかを測り直した回**である。**#6981 は放棄されており、別の修正が main に入って赤は解消していた。**

**そして「同期した」と思い込んだ対象を数え間違えた。** 記憶で列挙すると抜ける。**worktree は `ls` で、PR は `gh pr list` で、毎回機械的に列挙する。**
**「1つ見つけた欠陥の型を、他の面へ広げて測った回**である。#7003 の `gaps: null` を機械的な走査に変えたら、`validate` に4欄の null と `errorCount: 0` の矛盾が出た。
**そして、その原則を repository 自身が既に書いていた**（`cli_business_procedure_test.go:158` の「null だと none と absent を区別できない」）。**欠陥は「知られていない」のではなく、「1箇所だけ守られていない」** —— 第123ラウンドの `rea-compare` と同じ形である。
**「他の面は規則を守っているのに、1面だけ外れている」は、規則の存在を確かめた上で差分を測ることで見つかる。**
**「close されている」と「直っている」は別なので、実測で確かめた回**である。**修復は完了していた。**
**そして「直っている」の中に、直っていない前提（BOM）が1つ残っていた。ただしそれは文字化けとは無関係で、pre-existing であり、今は壊れる検査が無い。起票しない判断と、記録する判断を分けた。**
**「見つけたものは全部起票する」は規律ではない。** 起票の閾値は「今、誰かが困っているか」または「将来の作業を確実に妨げるか」である。
**「pending を『失敗が無い』と読んだ」のが誤りだった回**である。前ラウンドは `0 fail` を見て「緑へ向かった」と書いたが、**pending は未確定であって成功ではない。**
**第131ラウンドで「`ok:true` は成功とは限らない」を学び、第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「pending は成功とは限らない」** —— **同じ形の誤りを3度繰り返している。** 共通する教訓は **「観測した状態が、期待する状態と同じ名前でも中身が違う」**。
## 147. 第147ラウンド（2026-12-05）: 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた
[#7003](https://github.com/hat47x/tei-platform/issues/7003)（`crud-gaps` の `gaps: null`）と [#7024](https://github.com/hat47x/tei-platform/issues/7024)（`tei-studio` の未分類 `SettingsProjection`）の**現在の状態を main で実測した。** 生出力は[第147ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND147_BOTH_FIXES_LANDED_2026-12-05/README.md)にある。
### #7003 は解消していた（PR #7005 で merge）
```text
$ tei three-element crud-gaps -model testdata/three-element/tei-self-model/model.json
  raw gaps: "gaps":[
  parsed:   []   type: list
```
**`null` ではなく空配列 `[]`。** 型のコメントが約束した「`Gaps` は決して null でない」が実装で守られている。**私が出した PR #7005 がそのまま merge された。**
### #7024 は #7029 で解消（私の #7028 は重複として close）
`SettingsProjection` が4つの台帳すべてに載っている:
| 台帳 | `SettingsProjection` |
| --- | --- |
| `server_bridge_surface_test.go`（露出分類） | 1 |
| `host_selected_test.go`（表面数 tripwire） | 1 |
| `README.md`（メソッド数） | 1 |
| `main.go`（実装） | 3 |
**私は同じ修正を PR #7028 で出したが、#7029 が12分早く統合され、かつ範囲が広かった**（4台帳＋`-tags server`/既定の両方の実測付き）。**#7028 を close した。**
### 私の指摘のうち1つは誤りだった
**「README が 19 と書いている」は誤りだった。** README は既に「`StudioBridge`の**20メソッド**」と書いていた。
**原因は、CI のエラーメッセージを現在の状態として信じたことである。**
```text
README.md says 19 StudioBridge methods and main.go declares 20
```
**それは「その run の時点」の状態であり、その後 #6997 が README を直していた。**
**教訓: CI のエラーメッセージは「現在」ではなく「その run の時点」を語る。現在の状態は、今のファイルを直接読んで測る。**
### 並行作業の重複
| 欠陥 | 私の PR | 他の PR | 結果 |
| --- | --- | --- | --- |
| #7003 | #7005 | — | **#7005 が merge** |
| #7024 | #7028 | #7021・#7027・#7029 | **#7029 が merge（12分早い）**、#7028 は close |
**先に統合された方が勝つ。負けたのは範囲の広さ**だった。**「4つの台帳すべて」を最初から見ていれば、私が勝っていた可能性がある。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。
- docs PR の conflict 解消（#6980・#6985・#6993・#6996・#7000・#7010・#7017・#7026 が main の51コミットと conflict。**本ラウンドでは扱わない**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「自分の PR が不要になったことを、main の実測で確認して引っ込めた回**である。#7028 の close は正しい判断だった。
**そして、私の指摘の1つ（README が 19）は誤りだった。** CI のエラーメッセージを現在の状態として読んだのが原因である。**エラーメッセージは「その run の時点」を語る。**
**並行作業で負けた理由も明確だった。範囲の広さである。** #7029 は4台帳を一度に見ており、私は2台帳だけを見て「これで足りる」と判断した。

## 148. 第148ラウンド（2026-12-05）: 8つの docs PR の conflict を解消し、その途中で「main の版を採ると自分の本文が消える」ことを実測した
第147ラウンドで「8つの docs PR が main の51コミットと conflict。次ラウンドで解消する」と記録した。**その解消を実行した。** 生出力は[第148ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND148_CONFLICT_RESOLUTION_LOST_TEXT_2026-12-05/README.md)にある。
### 実測: main に載っている私の記録はごく一部
| ラウンド | main の evidence ディレクトリ |
| --- | --- |
| 139〜144 | **0** |
| 145 | 1 |
| 146・147 | **0** |
**plan のセクション番号も `132`・`133`・`134`・`136`・`137`・`145` のみ。8つの docs PR が未着のため、私の記録の大半は main に存在しない。**
### conflict の解消（#7026 で実行）
```bash
git merge --no-edit origin/main       # conflict: plan/evidence/README.md と plan/workstreams/...
git checkout --theirs <両ファイル>      # main の版を採る
# → 自分の本文を再追加
```
**`git checkout --theirs` で main の版を採ると、私の本文が丸ごと消えた。**
```text
=== my plan section 146 text still in the file? ===
  occurrences: 0
```
**当然である。`--theirs` はファイル全体を main の版で置き換えるので、私が加えたセクションも索引行も失われる。conflict の「自分の追加分」だけを残す機能ではない。**
### 再追加
**plan のセクション番号を機械的に調べ**（`## N.` を正規表現で拾い最大値を取る）、**145 の次である 146 として再追加した。** 索引行も再追加した。
### 結果
```text
=== my diff vs main ===
  5 files changed, 165 insertions(+)
  behind=0, conflict=0
TestMarkdownRelativeLinksResolve            ok
TestReadmeLinksResolveToSomethingThatExists ok
```
**docs のみ、165行追加、conflict なし。**
### 教訓
**`git checkout --theirs` は「conflict を解決する」ではなく「相手の版で置き換える」である。** 自分が加えた行は失われる。
**失った後に「本文が消えた」ことを測った**（`grep -c` が 0）ので、**再追加できた。** 測らずに commit していたら、**記録の本文が無いのに索引行だけある PR** ができていた。
**そして、計画のセクション番号を機械的に求めた。** 記憶で「146 のはず」と決めると、main が先に 146 を使っていた場合に重複する。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 残り7つの docs PR（#6980・#6985・#6993・#6996・#7000・#7010・#7039）の conflict 解消（**本ラウンドでは #7026 のみ**）。
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「conflict の解消は、本文を失う操作であり得る」ことを実測した回**である。
**`--theirs` は解決ではなく置換である。** そして**失ったことを測ったから復旧できた。** **測らずに commit すれば、索引行だけあって本文が無い PR ができていた** —— それは `TestReadmeLinksResolveToSomethingThatExists` を通り、**読者だけが困る**種類の壊れ方である。

## 149. 第140ラウンド（記録の要約）: 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）（2026-12-04、第140ラウンド）
catalogue が32 → 45 に増えたので、**新しく載った11コマンドを総なめした。**
生出力は[第140ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND140_PLAIN_CONTRACT_2026-12-04/README.md)にある。
## 150. 第142ラウンド（記録の要約）: 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった（2026-12-04、第142ラウンド）
私の3つの docs PR（#6980・#6985・#6993）が `repository-health` で赤い。**自分の変更を疑う前に、main が同じように赤いか、そして失敗の中身が何かを測った。**
生出力は[第142ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND142_RED_IS_THE_CONSTANTS_TEST_2026-12-04/README.md)にある。
## 151. 第143ラウンド（2026-12-04）: `graph -graph-op degrees` が `-direction` を受けけて応答に書きながら両方向を数える
未使用の面 `graph`（5つの figure と4つの operation）を初めて総なめした。**保存則が成立していることを確認したうえで、1つの「応答が主張と食い違う」欠陥を見つけた。** 起票: [#6999](https://github.com/hat47x/tei-platform/issues/6999)。生出力は[第143ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND143_GRAPH_DEGREES_DIRECTION_2026-12-04/README.md)にある。
### 成立していたこと
**必須フラグと閉じた集合** — `graph requires -workspace`・`requires -figure or -graph-op`・`-graph-op neighborhood requires -from`・`requires -figure to be one of network, hierarchy, matrix, table, sequence`。
**5つの figure は同じ source 指紋を持ち、figure と losses で区別される**:
| figure | nodes | edges | losses |
| --- | --- | --- | --- |
| network | 81 | 107 | 0 |
| hierarchy | 81 | 65 | 42 |
| matrix | 81 | 22 | 85 |
| table | 81 | 0 | 107 |
| sequence | 81 | 106 | 1 |
**辺の保存則が全 figure で成立する** — `drawn + losses = 107`（5つすべて一致）。**黙って辺を落とす figure は無い。**
各 figure は描けないものを名指しする（`second-parent`・`relation-not-in-matrix`・`edge-not-drawable`・`parallel-edge`）。`authorityLimits` の `losses-name-what-the-figure-cannot-show` を実装が守っている。
**次数の不変条件も成立する** — `sum(in)=107`・`sum(out)=107`・`selfLoops=0` で、`sum(in)+sum(out)+2*selfLoops = 214 = 2*edges`。
### 見つけた欠陥
```text
$ tei graph -workspace reference/workspace -graph-op degrees -direction incoming
  exit=0  reported direction = "incoming"  sum(in)=107  sum(out)=107   ← incoming なのに out も満額
$ ... -direction outgoing
  exit=0  reported direction = "outgoing"  sum(in)=107  sum(out)=107
$ ... -direction both
  exit=0  reported direction = "both"      sum(in)=107  sum(out)=107
```
**3つとも数値が完全に同じで、`direction` の文字列だけが変わる。**
**原因**: `internal/modelref/graphops.go:477` の `Degrees()` は**シグネチャに direction を持たない**（常に両方向）。一方 `cmd/tei/cli_graph.go:248` は**全 operation について無条件に** `Direction: direction` を応答へ入れている。`-direction` を実際に使うのは `neighborhood`・`reachable`・`paths` だけ（`:266`・`:274`・`:281`）。
**影響**: `direction: "incoming"` を読んだ呼び手は「in の数だけが意味を持つ」と受け取るが、実際には out も満額。**同じフラグが operation によって効く／効かないことが応答から判別できない。**
### 提案（issue に記載）
**(a) `degrees` は `-direction` を拒否する**（`INVALID_ARGUMENT` で名指しし、応答からも `direction` を落とす）。**(b) `degrees` に direction を実装する。**
**私は (a) を既定案とした** — 次数は in と out の両方を見るのが自然で、direction で片方に絞る用途が見つかっていない。**受け付けないなら拒否する方が、黙って無視するより正直である。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- マージ（CI が pending のため本ラウンドでは行わない）。
- #6981 の扱い（放棄された PR の close は Owner 判断）。
- 修正と正負試験（本ラウンドは起票のみ）。
- `graph -edit`（PR #6976 が別セッションで提案中。**私の測定対象には入れていない**）。
- `neighborhood`・`reachable`・`paths` の意味論（`-direction` が効くことだけ確認）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「任せた相手が止まっていないかを測り直した回**である。**#6981 は放棄されており、別の修正が main に入って赤は解消していた。**
**そして「同期した」と思い込んだ対象を数え間違えた。** 記憶で列挙すると抜ける。**worktree は `ls` で、PR は `gh pr list` で、毎回機械的に列挙する。**
**「大きな未使用面を初めて総なめし、保存則が成立していることを確認したうえで、1つの『応答が主張と食い違う』欠陥を見つけた回**である。
**5つの figure が辺の保存則を満たすことは、この面の設計が「黙って落とさない」ことを示している。** その同じ面で `degrees` が「方向付きの結果です」と書きながら両方向を返していたのは、**数値の正しさと応答の正直さが別の問いである**ことの実例である。
**前ラウンドの「契約を読む」（第140ラウンド）の続きでもある。** 第140では**私の前提**が誤っていた。今回は**応答の自己記述**が事実と食い違っていた。**どちらも「読んで確かめる」で解ける。**
## 152. 第149ラウンド（2026-12-05）: `view -format bogus` が案内した値を、案内した本人が拒否する
**(a)** 42の enveloped コマンドすべてが広告した `schemaVersion` を実際に出すかを機械的に照合し、**(b)** 閉じた集合の案内が実際に受け付ける値と一致するかを確かめた。生出力は[第149ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND149_FORMAT_GUIDANCE_CONTRADICTS_2026-12-05/README.md)にある。
### (a) schemaVersion の照合 — 42/42 一致
```text
matched=42 mismatched=0
```
**最初の実行では2件（`version`・`validate`）が `NOJSON` になった。** どちらも `Output: "text; json when -json"` と書かれており、**既定はテキストで `-json` のときだけ封筒**である。私の probe が `-json` を付けていなかったのが原因で、**欠陥ではない。**
**教訓: 「広告された schemaVersion」を測るときは、「広告された呼び方」で打たなければならない。**
### (b) 閉じた集合の案内 — 矛盾を発見
`-application order_entry` に対して:
| 入力 | exit | 応答 |
| --- | --- | --- |
| `-format text` / `json` | 0 | 成功 |
| `-format html` / `print` / `xlsx` / `pdf` | 2 | **`view -application supports -format text or json`** |
| `-format bogus` | 2 | **`view -format must be one of text, json, html, print, xlsx, pdf`** |
**`bogus` の案内は6値を並べ、そのうち4つは実際にはこの経路で拒否される。**
### 3箇所が独立に値を書いている
1. `tei commands` の `-format` 記述 — **文脈依存**で正しく書かれている
2. `must be one of text, json, html, print, xlsx, pdf` — **全体集合**（文脈を見ていない）
3. `view -application supports -format text or json` — **その文脈の部分集合**
**1 は正しい。2 が文脈を見ておらず、2段目の検証で必ず落ちる値を案内してしまう。**
**影響: `bogus` を打った呼び手は「html も使える」と受け取り、次に `html` を打って拒否される。2回続けて拒否される。**
### 起票
[#7043](https://github.com/hat47x/tei-platform/issues/7043) に、実測・3箇所の食い違い・提案（`bogus` の案内を文脈の部分集合にする／3箇所が同じ集合を指すことを試験で固定する）を書いた。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- `-environment`・record・header-detail・browse の各文脈での `-format` 集合（**`-application` のみ測定**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「案内が、案内した本人に拒否される」という自己矛盾を見つけた回**である。
**これは第123ラウンドの `rea-compare`（同じ欠陥が1文に統合されていた）や第144ラウンドの `validate`（null が none と absent を混同）と同じ族** —— **読者に「できる」と言いながら、実際にはできない。** ただし今回は**値の列挙そのものが嘘**であり、より直接的である。
**そして (a) では、私の probe が「広告された呼び方」を守っていなかったために2件を誤って `NOJSON` と報告した。測り方の前提（既定はテキスト）を、広告から読むべきだった。**
## 153. 第150ラウンド（2026-12-05）: main が動き続ける前提で自分の記録を載せ直す手順を作り、その手順自体のバグを数で見つけた
統合 PR #7042 が main の先端と再び conflict した。**main が数時間ごとに計画ファイルと索引を更新するため、同じ2ファイルで毎回衝突する。** 手で解消すると本文を失う危険（第148ラウンドで実測）があるので、**機械的に載せ直す手順を作った。** 生出力は[第150ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND150_REAPPEND_AUTOMATION_BUG_2026-12-05/README.md)にある。
### 作った手順
1. 計画ファイルと索引を `origin/main` の版へ戻す
2. 自分の全ブランチからセクションを集め、**ラウンド番号で重複排除**（長い方を残す）
3. **main の最後の番号から連番で振り直す**（main が先に使っていても衝突しない）
4. 索引行は**「リンク先のパスが既にあるか」で判定**して追加
### 途中で踏んだ4つ
| # | こと | どう直したか |
| --- | --- | --- |
| (a) | ROUND146 の索引行が無かった | `TestPlanReadmesMentionEveryEntry` が名指し → 追加 |
| (b) | 索引が ROUND148 を指していたが**ディレクトリが無かった** | その行を外した |
| (c) | ROUND148 を集めるとき、**同じブランチに2つあるのに `break` で1つ落とした** | `break` を外して全部集めた |
| (d) | ROUND148 の**計画セクション**が無かった | ブランチから拾って追加 |
**(c) は自分のバグだった。** 集めるループに `break` を置いており、**「1ブランチ = 1ディレクトリ」と暗黙に仮定していた。** 実際には `docs/round146-studio-bridge-unclassified` は ROUND146 と ROUND148 の2つを持っていた。
**気づいたのは、集めた後のディレクトリ数を数えたからである** —— 「10ラウンド分あるはず」に対して、並んだのは ROUND148 だけ抜けた9個だった。
### 最終状態
```text
round 139 140 141 142 143 144 146 147 148 149  すべて sections=1
evidence dirs: 11
sections=... last=153, duplicates=none
behind main=6
```
### 検査
`TestMarkdownRelativeLinksResolve`・`TestReadmeLinksResolveToSomethingThatExists`・`TestPlanReadmesMentionEveryEntry`・`TestEveryPlanPageIsReachable` すべて **ok**。CI gate 6ステージ **PASS**。
**plan-check の残る FAIL は `TestExportedStringConstantsHaveATestOrAnEntry` のみで、clean main でも同じ3件（`DecisionAnswerNumber`・`DecisionAnswerText`・`DecisionAnswerTruth`）が未登録として再現する。私の変更は docs のみ。**
### 作業ファイルの後片付け
**stash と checkout を重ねた結果、worktree が merge 途中のような状態になった。** `git reset --hard origin/main` で捨て、証拠ディレクトリを `git archive` で集め直した。**手で積んだ状態を信じず、作り直す方が確実だった。**
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 8つの元 PR（#6980・#6985・#6993・#6996・#7000・#7010・#7026・#7039）の close（**merge 後に判断**）。
- 載せ直し手順の再利用可能なスクリプト化。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「自動化した後も、集めた件数を数で照合する」ことを実測した回**である。
**`break` のバグは、コードを読んでも気づきにくい。** 「1ブランチ=1ディレクトリ」という前提が正しければ正しく動く。**数（10ラウンドのはずが9個）を照合したから見つかった。**
**第148ラウンドの教訓（`--theirs` は置換である）と対になる。** あちらは**手作業の危険**、こちらは**自動化の前提の危険**。**どちらも「出力を数えて、期待と照合する」ことで見つかる。**
## 154. 第151ラウンド（2026-12-05）: `WORKSPACE_LOAD_FAILED` が Workspace 以外のファイルの open 失敗にも使われている
catalogue が **45 → 47 コマンド**に増えたので、新しく載った2件（`plugin-package-materialize`・`plugin-version-compatibility`）を総なめした。**その過程で失敗コードの誤用を見つけた。** 生出力は[第151ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND151_WORKSPACE_LOAD_CODE_MISUSED_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされる**（`plugin-package-materialize requires -build-intent, -build-catalog and -out`・`plugin-version-compatibility requires -package`）。**存在しないパスは正直に報告される**（`open ...: no such file or directory`）。
### `effect: "read-only"` と `writeFlags` は矛盾しない（私の疑いが誤り）
3つのコマンドが `writeFlags` を持ちながら `effect: "read-only"` と広告していた（`view`・`plugin-package-materialize`・`rea-evidence`）。**私は矛盾と疑ったが、契約の定義を読むと矛盾ではなかった。** `cmd/tei/cli_contract.go:76`:
```go
// WriteFlags names the flags that make the process create or modify a file,
// and where. `effect: "read-only"` means the command does not change the
// canonical meaning; it does not mean the process writes nothing (#3182).
```
**`TestDiscoveryWriteFlagsMatchObservedFileEffects` が #3182 として固定している。** **`effect: "read-only"` は「正準な意味を変えない」であり、「ファイルを書かない」ではない。** **第140ラウンド（3つの契約の形）と同じ形の誤りだった。**
### 見つけた欠陥: `WORKSPACE_LOAD_FAILED` の誤用
```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/x.sb1: no such file or directory"}
$ tei plugin-package-materialize -build-intent /nonexistent/a.json ...
  exit=2  {"code":"WORKSPACE_LOAD_FAILED","message":"open /nonexistent/a.json: no such file or directory"}
```
**`-package` は SB-1 パッケージのバイト列、`-build-intent` は JSON であり、どちらも Workspace ではない。** 既存のコマンドでも同じで、**少なくとも8箇所**が Workspace 以外の入力の open 失敗にこのコードを使っている（`cli_business_procedure.go:112`・`cli_document_draft.go:64`・`cli_inspect.go:136`・`cli_model.go:82/179/260/386`・`cli_relation_query.go:81`）。
**文書は Workspace 固有の意味で書いている**（`docs/getting-started.md:68`・`:156`）。**「Workspace 以外にも使う」とはどこにも書かれていない。**
**影響: 呼び手は「Workspace が壊れている」と誤解する。** 終了コード2は同じなので、**コード名で分岐する呼び手だけが誤る —— 「正しく書かれた呼び手」ほど誤る。**
### 起票
[#7053](https://github.com/hat47x/tei-platform/issues/7053) に、実測・既存8箇所・文書とのずれ・提案（別コード `INPUT_LOAD_FAILED`／既存8箇所の分類し直し／コードと入力の対応を試験で固定）を書いた。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- **`plugin-version-compatibility`・`plugin-package-materialize` の成功経路**（有効な SB-1 パッケージ・BuildIntent がこの環境に無い）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 位置付け
**「catalogue が増えた分を総なめしたら、失敗コードの意味のずれが出た回**である。
**そして、その前に私が疑った `effect`/`writeFlags` の矛盾は、契約を読むと矛盾ではなかった。** **第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「意味が重複して見える＝誤用とは限らない」** —— **どちらも、まず定義を読む。**
**ただし失敗コードの方は、定義（文書）と実装がずれていた。** **疑わしいと思ったら定義を読み、定義と実装が違えば起票する。** 疑いだけで起票すると第147ラウンドの `README 19` のような誤報になる。
## 155. 第152ラウンド（2026-12-05）: `knowledge-*` の6コマンドを初めて総なめし、私の指紋の渡し間違いを実測で正した
47コマンドのうち `knowledge-*` の6つ（`knowledge-context`・`knowledge-qualify`・`knowledge-review-plan`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review`）を**一度も測っていなかった。** 総なめした。生出力は[第152ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND152_KNOWLEDGE_CHAIN_SWEEP_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされる**（`knowledge-context requires -workspace`・`knowledge-qualify requires -workspace and does not accept -world`・`knowledge-review-plan requires -subject-kind and -subject-id`）。**閉じた集合は受入値を列挙する**（`unknown knowledge disclosure section "bogus"; supported sections: data-design, definition, dependencies, source`）。
`knowledge-review-plan -subject-kind semantic-data -subject-id sales.order` の結果:
| 欄 | 値 |
| --- | --- |
| `projectionRevision` | `tei.knowledge.builder-review-plan/v1` |
| `reviewSequence` | 11件 |
| `recommendedDisclosureSections` | `source`・`definition`・`data-design`・`dependencies` |
| `stopRules` | 12件 |
**未知の subject-kind は `unresolved` で名指しされる**（`-subject-kind frobnicate` は `ok: true` だが `reviewSequence` 11→7・`stopRules` 12→11・`unresolved: ["source-reference-unavailable"]`）。**第131ラウンドで確立した形であり、欠陥ではない。**
**`purpose` はフラグではなく結果の固定値**（`-purpose` は `flag provided but not defined`）。
`knowledge-context` は選択した4セクションすべてを `status=complete` で開示する。
### 私の測定の誤り（重要）
**指紋のピン留めで、私は間違った指紋を渡した。**
```text
$ tei knowledge-context ... -expected-data-design-fingerprint <disclosure の fingerprint>
  {"code":"KNOWLEDGE_BUILD_FAILED","message":"Data Design Context fingerprint mismatch: ..."}
```
**フラグ名は `-expected-data-design-fingerprint`（Data Design の指紋）であり、私が渡したのは `result.fingerprint`（disclosure 全体の指紋）だった。別のオブジェクトである。** 正しい `result.dataDesign.fingerprint`（`sha256:1683d298...`）を渡すと **`ok: true` で成功した。**
**「失敗した」のはフラグの欠陥ではなく、私が別物の指紋を渡したためである。フラグ名を読めば判ることだった。**
### NOT RUN
- `knowledge-qualify`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review` の**成功経路**（`-qualification-requirements` の JSON や handoff の入力を作っていない）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「未使用の面を総なめし、欠陥が無いことを確認した回**である。**6コマンドとも必須フラグを名指しし、閉じた集合を受入値つきで拒否し、未知の対象は `unresolved` で名指しする。**
**そして、私が一度「失敗した」と読んだものは、私の入力の誤りだった。** **第131ラウンドの「`ok:true` は成功とは限らない」の裏返しである —— `ok:false` も、実装の欠陥とは限らない。まず自分の入力を疑う。**
## 156. 第153ラウンド（2026-12-05）: `trace` と `inspect-rule-dependencies` を初測定し、ページ分割の保存則が成立していることを確かめた
47コマンドのうち `trace` と `inspect-rule-dependencies` を測っていなかった。**`trace` は `-mode summary|full` と `-limit`/`-offset` を持つページング面であり、ページ分割が壊れていると気づきにくい。** 重点的に測った。生出力は[第153ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND153_TRACE_PAGINATION_SWEEP_2026-12-05/README.md)にある。
### 成立していたこと
**必須フラグは名指しされ、`-h` が閉じた集合を `values:` として列挙する**（`-direction` 3値・`-mode` 2値・`-subject-kind` 13値）。
**ページ分割の保存則が成立する（重要な不変条件）:**
```text
limit=0 -> rows=12 total=12
limit=3 -> rows=3  total=12
limit=8 -> rows=8  total=12
```
**`total` は `-limit` に依らず 12 で一定である。**
**4ページの和が全体に一致し、重複が無い:**
```text
offset=0/3/6/9 -> rows=3 ずつ、sha がすべて異なる
rows collected: 12, unique: 12
```
**ページ分割が集合を正確に分割している。**
**境界と拒否が正しい:**
| 入力 | 結果 |
| --- | --- |
| `-offset 12`（`total` と同じ） | **`ok: true`・`rows=0`・`total=12`**（空ページ。全体は保たれる） |
| `-limit -1` | `INVALID_ARGUMENT`: `offset/limit require nonnegative values and full mode` |
| `-mode summary -limit 3` | 同じ拒否文 |
**拒否文は「負値」と「summary でのページング」を1文にまとめている。** これは `internal/modelref/trace.go:361` の設計であり、**`internal/modelref/trace_request_test.go:102`（`"offset and limit last"`）が順序と文面を固定している。試験で固定された意図的な設計であり、欠陥ではない。**
**指紋のピン留めが両方向で正しい:**
```text
-expected-fingerprint <正しい snapshotFingerprint>  -> ok: true
-expected-fingerprint <偽の値>                       -> ok: false, code=STALE_SNAPSHOT
```
**`inspect-rule-dependencies`** は `-subject-kind semantic-validation -subject-id sales.order.lines.line_number_unique` で `ok: true`・`reads={attribute,kind,relation,rule}`・`authorityLimits=4` を返す。**「この規則が何を読むか」を文章ではなく値で返す。**
### NOT RUN
- `trace` の他の13の `subject-kind`（**`semantic-data` のみ測定**）。
- `trace` の `-direction` 3値の比較（**既定 `both` のみ**）。
- `inspect-rule-dependencies` の存在しない subject（**拒否文は未測定**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「ページング面を重点的に測り、保存則が成立していることを確かめた回**である。**`total` が `-limit` に依らず一定で、4ページの和が12行に一致し、重複が無い。** ページングの壊れ方は「1ページ目だけ正しく見える」形で現れるので、**和と重複を数えることが要る。**
**そして今回は欠陥を起票しなかった。** 疑った2つ（拒否文の統合・`summary` と `-limit` の併用）はいずれも**試験で固定された意図的な設計だった。** **第147ラウンド（`README 19` の誤報）と第152ラウンド（指紋の渡し間違い）のあとの回として、疑いを起票に至らせなかったことを記録する。**
## 157. 第154ラウンド（2026-12-05）: docs のみの PR でも最も重い健全性確認が走り、記録を残すたびに待たされる
私の2つの PR（#7042・#7063）が何ラウンドにもわたって `pending` のままだった。**「CI が遅い」を理由に待つだけではドッグフーディングのループが回らない。遅さの原因を測った。** 起票: [#7070](https://github.com/hat47x/tei-platform/issues/7070)。生出力は[第154ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND154_CI_FANOUT_BLOCKS_RECORDS_2026-12-05/README.md)にある。
### 実測: ワークフローの分布
| 項目 | 件数 |
| --- | --- |
| ワークフローファイル | **69** |
| `pull_request` で起動するもの | **63** |
| **`paths:` / `paths-ignore:` を持つもの** | **63** |
| **持たないもの** | **1** |
```text
PR workflows WITHOUT a path filter: 1
```
**63 はすべてパスで絞っている。絞っていないのは `tei-repository-health-ci.yml`（`TEI PR・main 健全性確認`）の1つだけである。**
### その1つが最も重い
`paths:` が無いので、**`plan/evidence/**` の1行を足すだけでも起動する。** そして中身は `fetch-depth: 0` の完全履歴 checkout と **`go test -count=1 -timeout 60m ./...`**、加えて入れ子モジュール（`cmd/tei-studio`）の `go test`（GUI ライブラリの導入を含む）。
### キューが詰まっている実測
```text
リポジトリ全体: 17 pending・35 queued・完了 8 件（直近40件の観測窓）
私の #7063 の 17:16Z 起動分は 20 分以上 queued のまま
私の docs のみの PR（#7042）の repository-health が pending のまま
```
### なぜこれがドッグフーディングを妨げるか
**私の記録 PR はすべて docs のみである。それが `go test ./...` を60分枠で走らせる**ため:
1. **記録を残すたびに、コードと同じ重さの検証を待つ。**
2. **CI の枠を、コードを検証したい他の PR から奪う。**
3. **「記録を書く」という最も安い作業が、最も重い待ち時間を持つ。学習の記録が遅れる。**
### 提案
**(a) `paths-ignore` を足す**（`plan/**`・`docs/**`・`**/*.md`）。**ただし `plan/` には `tools/repository-plan-check` の検査があるので単独では不十分。**
**(b) 軽い検査と重い検査を分ける** — `plan/**` のときは markdown/索引検査だけ、コードを変えたときは `go test ./...` も。**私はこれを既定案とした。**
**(c) `dorny/paths-filter` で同一ワークフロー内のジョブを条件分岐する。**
**(a) 単独は `plan/` の検査を失うので危険である。**
### 実測の限界（正直に）
**「docs のみの PR が健全性確認の枠を1つ使っている」ことは自分の PR の実測から示した。しかし「そのせいで他の PR が遅れた」ことは測っていない** —— キューには他のセッションの PR も並んでおり、**原因の切り分けはできていない。**
**主張は「(i) 唯一パス絞り込みの無い PR ワークフローが最も重い、(ii) docs のみの PR でもそれが走る、(iii) 私の記録 PR がその枠を実際に使っていた」に限定する。**
### NOT RUN
- 修正と再検証（本ラウンドは起票のみ）。
- **`paths-ignore` を足した場合に `plan/` の検査が失われないことの検証。**
- キュー全体の待ち時間に対する定量的な寄与（**測っていない**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「CI が遅い」を理由に待つのをやめ、遅さの所在を測った回**である。**69ワークフロー・63がPR起動・63がパス絞り込み済み・絞っていない1つが最も重い** —— **「例外が1つだけあり、それが最も高価」** という形である。**第144ラウンド（`validate` だけが null を返す）と同じ族** —— **規則は全体にあり、1箇所だけ外れている。**
**そして、原因の寄与を測っていないことを明記した。** **「待たされた」は体験、「そのせいで他が遅れた」は未測定。両者を混ぜると issue が過大な主張になる。**
## 158. 第155ラウンド（記録の要約）: 計画文書の §146 の重複を除き、main の plan-check を緑へ戻した（2026-12-05、第155ラウンド）
第154ラウンドで CI の構成を測った。その過程で `go test ./tools/repository-plan-check` を単独で走らせたところ、**`TestPlanDocumentsHaveNoDuplicateSectionNumbers` が落ちた。** 自分の記録が原因だったので直した。
生出力は[第155ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND155_DUPLICATE_SECTION_FIX_2026-12-05/README.md)にある。
## 159. 第156ラウンド（2026-12-05）: `commands` の広告と `-h` の実体が両方向で一致することを224個のフラグで確かめた
`tei commands` は各コマンドの `requiredFlags` / `optionalFlags` を広告する。**その広告が実体（各コマンドの `-h`）と一致しているかを、両方向で確かめた。** 生出力は[第156ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND156_FLAG_CATALOGUE_PARITY_2026-12-05/README.md)にある。
**片方向だけでは足りない** —— 広告にあって実体に無いなら呼び手は存在しないフラグを打ち、実体にあって広告に無いなら呼び手は存在するフラグを知らない。
### 実測（方向1）: 広告されたフラグが実体に存在するか
```text
checked=224  missing=0
```
**224個すべてが `-h` に存在する。**
### 実測（方向2）: 実体にあるフラグが広告されているか
```text
unannounced: 0
```
**広告されていないフラグは1つも無い。**
### 副産物: 広告の形が揃っている
`requiredFlags` / `optionalFlags` は**フラグ名だけ**（`-` 無しの裸の名前）で、`required` / `optional` は**説明文つき**である。
```text
version        required=[]                                   optional=[json]
model locate   required=[workspace,subject-kind,subject-id]  optional=[limit,expected-fingerprint]
```
**「機械可読な裸の名前」と「人向けの説明」が別の欄に分かれている。** 呼び手は前者で分岐でき、人は後者を読める。
### NOT RUN
- `plain`（`decide`・`decisions`）と `raw`（`world`）の3コマンドのフラグ照合（**`enveloped` のみ測定**）。
- サブコマンドを持つコマンド（`model`・`three-element`）の**サブコマンド単位の照合**（親の `-h` のみ）。
- 実際に各フラグを渡したときの挙動（**存在の照合のみ**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「広告と実体の一致を、両方向で確かめた回**である。**片方向だけなら「呼び手が存在しないフラグを打つ」は見つかるが、「呼び手が存在するフラグを知らない」は見つからない。** 224個・0不一致は、**この面では広告が実体から独立していない**（＝片方だけ直す事故が起きていない）ことを示す。
**私はこれまで `commands` を「読む対象」として扱ってきたが、今回は「実体と照合する対象」として扱った。** **広告は自己申告であり、自己申告は検証されなければ信用できない** —— 第149ラウンド（`view -format` の案内が実体と食い違った）と同じ問いを、より広い面に当てた形である。
## 160. 第157ラウンド（2026-12-05）: `validate -json` が失敗時に `"diagnostics": []` を返し、「検査して0件」と「検査が走らなかった」を区別できない
**(a)** [#7053](https://github.com/hat47x/tei-platform/issues/7053)（`INPUT_LOAD_FAILED` の導入）が merge 後の main で効いているかを実測し、**(b)** `validate -json` の成功時と失敗時の応答を突き合わせた。起票: [#7082](https://github.com/hat47x/tei-platform/issues/7082)。生出力は[第157ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND157_VALIDATE_DIAGNOSTICS_AMBIGUOUS_2026-12-05/README.md)にある。
### (a) #7053 は解消していた（issue を閉じた）
```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  code=INPUT_LOAD_FAILED
$ tei model catalog -workspace /nonexistent/ws
  code=WORKSPACE_LOAD_FAILED
```
**両方向が正しい。** 名前付きの入力ファイルは `INPUT_LOAD_FAILED`、Workspace は `WORKSPACE_LOAD_FAILED`。
### (b) `validate -json` の形
| | 成功（`reference/workspace`） | 失敗（`/nonexistent/ws`） |
| --- | --- | --- |
| exit | 0 | 2 |
| keys | `declarationCounts`・`diagnostics`・`ok`・`proposals`・`schemaVersion`・`sourceIndexFingerprint`・`workspace`・`worldFingerprint` | `diagnostics`・`error`・`ok`・`schemaVersion` |
| `diagnostics` | **4件** | **`[]`（空配列）** |
| `error` | 無し | `WORKSPACE_LOAD_FAILED` |
**同じ欄 `diagnostics` が、成功時は「4件の診断」、失敗時は「空」を意味する。** 失敗時の空は**検査が1件も走っていない**ためである。
### 何が問題か
1. **`diagnostics: []` を「診断が無い（クリーン）」と読む呼び手は、Workspace の読み込み失敗を「問題なし」と誤読する。**
2. **`error` の存在で分岐すれば救われるが、`diagnostics` だけを見る呼び手は救われない。**「両方あるとき、どちらが正か」が文書化されていない。
3. **`ok: false` と `diagnostics: []` が同居する。** `ok: false` は「検査して問題が見つかった」とも「検査できなかった」とも読める。
**第144ラウンドで `three-element validate` の同種の問題（`errorCount: 0` と `diagnostics: null` の同居）を起票した。こちらは `validate`（Workspace 検証）であり、同じ形が別のコマンドにもある。**
### 文書にも試験にも支えられていない
**文書**: `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の `validate -workspace -json` の行は**成功時の欄しか書いていない**。失敗時に `diagnostics` が空配列で現れること、「空は検査未実行を意味し得る」ことが書かれていない。
**試験**: **失敗時の `diagnostics` の形を固定する試験が見つからない。** `cmd/tei/cli_validation_test.go:113` は成功時の `len(report.Diagnostics)` を見ているのみ。
**「失敗時に空配列を出す」ことは、文書にも試験にも支えられていない。**
### 提案
**(a) 検査が走らなかったときは `diagnostics` を省く**（`omitempty`）—— **`three-element validate` で提案したのと同じ方針**。**(b) `diagnosticsComputed: false` のような明示の欄。** **(c) 文書に「失敗時は `diagnostics` を読まない」と書く。** **私は (a) を既定案とした。**
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- **#7007（`three-element validate`）との統合**（同じ族だが修正対象が違う。**両方を直すときに方針を揃える必要がある**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「直したものを実測で確かめて閉じ、その同じ面で次の曖昧さを見つけた回**である。
**#7053 は `WORKSPACE_LOAD_FAILED` の意味のずれだった。今回は `diagnostics` の「空」の意味のずれである。** **どちらも「同じ値が2つの意味を持つ」形** —— **第131ラウンドの「`ok:true` は成功とは限らない」以来、この族を繰り返し見つけている。**
**そして、今回は「文書にも試験にも支えられていない」ことを確かめた。実装がそう動いているだけ、という状態は、直すべき根拠になる。**
## 161. 第158ラウンド（2026-12-05）: 契約は5コマンドの成功応答が `workspace` を持つと書くが、置き場所が揃っていない
`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:83` は **5つのコマンドの成功応答が `workspace` を持つ**と書いている。**その5つが実際に持つか、どこに持つかを測った。** 起票: [#7107](https://github.com/hat47x/tei-platform/issues/7107)。生出力は[第158ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND158_WORKSPACE_FIELD_PLACEMENT_2026-12-05/README.md)にある。
### 実測
| コマンド | `ok` | 最上位 | `result` 内 |
| --- | --- | --- | --- |
| `validate -workspace … -json` | true | **YES** | no |
| `model catalog` | true | no | **YES** |
| `workspace-files` | true | no | **YES** |
| `trace` | true | no | **YES** |
| `inspect` | true | no | **YES** |
**5つとも成功する。しかし `workspace` の位置は 1 対 4 に割れている。**
### 影響
1. **同じ欄を読む呼び手が、コマンドによって違う深さを見なければならない。** 「5つとも `workspace` を持つ」と読んだ呼び手は `d.workspace` を読んで **4つで `undefined`** を得る。
2. **契約の1文が5つをまとめて名指ししているので、場所が違うことが読み手に伝わらない。**
3. **`validate` だけが最上位に置く理由が、契約に書かれていない。**
### 原因（推定）
**`validate` は `result` を包まない形である**（成功時の最上位キーが `declarationCounts`・`diagnostics`・`ok`・`proposals`・`schemaVersion`・`sourceIndexFingerprint`・`workspace`・`worldFingerprint`）。一方 `model catalog` などは `result` を包む。**契約が形の違う2群を1文でまとめた。**
### 提案
**(a) 契約の1文を形ごとに分けて書く。** **(b) 5つすべてが `workspace` を持つことと、その位置を試験で固定する。** **(c) 形を揃える場合は既存の呼び手を壊すので別の判断が要る。**
**私は (a)+(b) を既定案とした。形を変えるのは互換性の判断であり、私が決められない。**
### 併せて: 重複 PR を2本 close した
**#7074（計画文書の §146 重複）と #7097（`three-element` の dispatch 期待値の重複）を close した。** どちらも **#7077 が先行して統合**していました。
```text
main の ## 146. の数: 1     （重複は解消済み）
main の plan-check:   ok (66.378s)
main の gofmt -l .:   空   （clean）
```
**私は #7072 と #7095 を起票し、それぞれ修正 PR を出したが、#7077 が同じ欠陥を先に直していた。** **並行して維持すると計画ファイルで毎回 conflict するので、1本に寄せた。起票自体は有効だった。**
### NOT RUN
- 修正と正負試験（本ラウンドは起票のみ）。
- 5コマンドの `workspace` の**中身の一致**（位置のみ測定。`name`・`formatVersion`・`manifest.sha256` が同じ値を返すかは未測定）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「契約が名指しした欄が、名指しした通りに揃っているかを測った回**である。**「持つ」という契約の言葉は真だが、「どこに持つか」が書かれていないので、読み手は場所を知る手段を持たない。**
**第144ラウンド（`validate` の4欄 null）・第157ラウンド（`validate -json` の失敗時 `diagnostics: []`）と同じ族** —— **契約が「ある」と言うことと、呼び手が「読める」ことは別である。**
**そして、同じ欠陥に複数のセッションが着手していた。先に統合された方が勝ち、私は自分の PR を引っ込めた**（第147ラウンドと同じ判断）。
## 162. 第159ラウンド（2026-12-05）: `cmd/tei` の全試験が890秒に達し、パッケージ既定の10分で落ちる
PR #7089（`view -format` の案内修正）が `repository-health` で落ちた。**自分の変更を疑う前に、失敗の中身を読んだ。** 起票: [#7111](https://github.com/hat47x/tei-platform/issues/7111)。生出力は[第159ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND159_CMD_TEI_TIMEOUT_2026-12-05/README.md)にある。
### 実測: CI の落ち方は「時間切れ」
```text
19:25:58  ==> go test -count=1 -timeout 60m ./...
19:40:38  FAIL	tei/cmd/tei	862.041s
```
**他の6ステージ（`gofmt`・`go build`・`go vet`・`nested modules`・`validate`・`claim`・`ADR`）はすべて PASS。落ちたのは `go test` の1ステージだけで、その中でも `tei/cmd/tei` の1パッケージ。**
### 手元の clean main でも再現
```text
go test ./cmd/tei -count=1 -timeout 890s
exit=1  elapsed=896s
panic: test timed out after 14m50s
FAIL	tei/cmd/tei	890.018s
```
**`-timeout 890s` を渡しても 890 秒で打ち切られる。**
### 「実行中だったテスト」は犯人ではない
タイムアウトのメッセージは `running tests: TestViewKeepsInputWithCommand (0s)` と言うが:
```text
clean main で単独実行: ok (3.246s)
自分のブランチで単独実行: ok (3.234s)
```
**単独では3秒で通る。`running tests` は打ち切られた瞬間に走っていたもの**であり、遅さの原因ではない。**私は一度「view の変更が原因か」と疑ったが、単独実行で否定された。**
### 原因（実測から特定）
**(a) 97箇所がそれぞれ CLI をビルドする:**
```text
grep -c 'buildCLI' の call sites: 97
func buildCLI の helper 数:       6
```
6つの helper はどれも `binary := filepath.Join(t.TempDir(), "tei")` してから `exec.Command("go", "build", "-o", binary, ".")` を実行する。**`t.TempDir()` はテストごとに別ディレクトリなので、ビルド成果物は共有されない。97回の `go build .` が走る。**
**(b) 1回のビルドは 3〜4 秒**（このマシン、キャッシュ済み）:
```text
one build: 2s / build 1: 4s / build 2: 4s / build 3: 3s
```
**97 × 3〜4 秒 ≈ 300〜400 秒。**
**(c) 重い self-build 試験が4つ**（約200秒）:
```text
68.68s TestSelectedRuleGoThroughRealCLISelfBuild
47.75s TestSelfBuildEstablishesL2BFromARealGoBuild
46.56s TestSelfBuildHandsItsOwnPlanToTheBuilder
38.53s TestSelectedWithinGoThroughRealCLISelfBuild
```
**合計 200秒 + 300〜650秒 ≈ 862秒。観測値と整合する。**
### 影響
1. **`go test ./...` が `cmd/tei` でタイムアウトし、`repository-health` 全体が赤くなる。** 他のパッケージが全部通っていても落ちる。
2. **PR が「失敗」と表示されるが、内容は無関係。**
3. **`-timeout 60m` を設定しているのに 862 秒で落ちる** —— パッケージ既定の10分が効いている。「60分あるはず」と読んだ人が原因を探し始める。
### 提案
**(a) CLI のビルドを1回にし、成果物を共有する**（`TestMain` で1度ビルド）—— **97回 → 1回で、300〜650秒が 3〜4秒になる。私はこれを既定案とした。** **(b)** `os.Executable()` はテストバイナリであり CLI の `main` ではないので不可。**(c)** パッケージ既定のタイムアウトを明示する（要確認）。
### 併せて: main の失敗は解消していた
PR #7089 のログには `TestShippedFixturesHaveStableFingerprints` と `TestDesignCorpus*` の3件も記録されていたが、**main `9da7d24d3` では4件とも通る。** **#7089 を main へ追随させて再実行すると緑になった。**
**「失敗のログに書かれていること」と「今の状態」は別である**（第147ラウンドで `README 19` を誤報したのと同じ形）。
### NOT RUN
- 修正と再検証（本ラウンドは起票のみ）。
- **`-timeout 60m` がなぜ効かないかの確認**（パッケージ既定10分の適用範囲）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「CI の失敗を掘って、内容と無関係な時間切れに到達した回**である。
**タイムアウトのメッセージが名指しするテスト（`TestViewKeepsInputWithCommand`）は犯人ではなかった。単独実行で3秒と測って否定した。「メッセージが名指ししたもの」をそのまま原因とすると、私の変更を無意味に疑い続けた。**
**そして、原因は「97回のビルド」という数の問題だった。1回3秒の処理が97回で300秒になる** —— **第154ラウンドの CI 構成（63ワークフロー）と同じく、単価ではなく回数で遅くなる形である。**
## 163. 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた（2026-12-05、第147ラウンド）
前ラウンドまでに起票した #7003（`crud-gaps` の `gaps: null`）と #7024（`tei-studio` の未分類 `SettingsProjection`）の**現在の状態を main で実測した。**
生出力は[第147ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND147_BOTH_FIXES_LANDED_2026-12-05/README.md)にある。
## 164. 第160ラウンド（2026-12-05）: 未知フラグの修正と `view -format` の修正が main に入り、統合後に実測で確認した
**自分で起票した2件の修正が merge されたので、統合後の main で挙動を実測して確認した。** 解消: [#7099](https://github.com/hat47x/tei-platform/issues/7099)（PR #7104）・[#7043](https://github.com/hat47x/tei-platform/issues/7043)（PR #7089）。生出力は[第160ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND160_TWO_FIXES_MERGED_2026-12-05/README.md)にある。
**「merge された」と「効いている」は別である**（第147ラウンドで `README 19` を誤報した反省）。
### #7099 の確認（PR #7104、main `81ed87aa4`）
```text
$ tei plugin-package-verify -bogus        -> INVALID_ARGUMENT | flag provided but not defined: -bogus
$ tei plugin-package-conformance -bogus   -> 同上
$ tei rea-evidence -bogus                 -> 同上
$ tei plugin-version-compatibility -bogus -> 同上
$ tei plugin-catalog-search -bogus        -> 同上
$ tei plugin-package-adoption -bogus      -> 同上
```
**9つすべてが未知のフラグを名指しする。** 42の enveloped コマンド全体で `names -bogus: 42 / still swallows: 0`。
**修正は「既にあった正しい報告ブロックを `fs.Parse` の直後へ移す」もので、新しい経路を書いていない。** 文言はフラグ package 自身のもので、以前から正しく拒否していた33コマンドと同一になった。
### #7043 の確認（PR #7089、main `f02e73e4d`）
```text
$ tei view -workspace ... -application order_entry -format bogus
  view -format must be one of text, json
$ tei view -workspace ... -application order_entry -pattern ... -environment local -format bogus
  view -format must be one of text, json, html
```
**案内が、その形が実際に受ける値だけを列挙するようになった。** 修正前はどちらも6値を並べ、**そのうち4つは `-application` 単独では拒否されていた。**
### merge の手順（毎回やったこと）
1. **`mergeStateStatus=CLEAN` を確認**
2. **head と base を直前に再取得**
3. **正確な diff を確認**（#7104 は2ファイル118行、#7089 は2ファイル51行）
4. **squash merge**
5. **merge 後の main で `git show origin/main:<path>` により内容の着地を確認**
6. **統合後の main で CLI をビルドして挙動を実測**
7. **issue を実測結果つきで close**
**「merge された」だけでは閉じない。統合後の main で動かして確認してから閉じた。**
### 併せて: #7007 の修正 PR #7120 を出した
**規則は既に `crud_gaps.go:17` に書かれていた**（「`Gaps` は決して null でない」）。**同じパッケージの `validate.go` の4欄だけが従っていなかった。**
**変異試験は両方向で回した:**
| # | 変異 | 結果 |
| --- | --- | --- |
| M1 | `diagnostics` の nil 処理を外す（**出荷時**） | **FAIL**（null になる） |
| M2 | `unusedData` を常に空にする（**中身を消す**） | **FAIL**（孤児要素が失われる） |
**M2 は「空だけを見る試験」が見逃す変異である。空と非空の両方向を固定しなければ、中身を消す修正が通ってしまう。**
### NOT RUN
- #7120 の CI 完走（**pending**）。
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「自分で起票した欠陥を、自分で直して merge し、統合後に実測して閉じた回**である。
**このセッションで merge まで到達したのは2件（#7104・#7089）。どちらも「既にあった正しい実装・正しい規則を、1箇所だけ外れている箇所へ適用する」形だった** —— **ゼロから作るのではなく、既存の正解を揃える方が安全で速い。**
**そして、#7043 の試験は最初偽陽性だった。`strings.Contains` が「余計な値を含む」欠陥を見逃すことを、変異試験が暴いた**（第136ラウンドと同じ形）。**変異試験を回さなければ、通っているが何も守っていない試験が残っていた。**
## 165. 第161ラウンド（2026-12-05）: 自分で起票した #7082 を、契約を読み直して取り下げた
保留中の PR を待つ間に [#7082](https://github.com/hat47x/tei-platform/issues/7082)（`validate -json` が失敗時に `diagnostics: []` を返す）を実装しようとした。**結果として、自分の起票が誤りだったことを確認して取り下げた。** 生出力は[第161ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND161_WITHDREW_FALSE_REPORT_2026-12-05/README.md)にある。
### 実装したこと（後に撤回）
`internal/operations/validation_report.go` の `Diagnostics` に `omitempty` を付け、失敗時は欄を省く。実測では意図通りに動いた（失敗時 `diagnostics present: False`、成功時 `True len=4`）。
### 既存試験が止めた
**既存の試験が3件落ちた:**
```text
--- FAIL: TestValidateWorkspaceJSONValid
--- FAIL: TestValidateWorkspaceJSONLoadFailure
--- FAIL: TestValidateWorkspaceJSONFingerprintsChangeWithContent
    cli_validation_test.go:22: invalid CLI result: {... Diagnostics:[] ...}
```
`cli_validation_test.go:19` の共有ヘルパーが **`report.Diagnostics == nil` を失敗条件**にしており、**「診断は常に非 nil」を固定していた**（`e57ab2be7` で導入）。
### 契約を読み直したら、明示されていた
`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:95`:
> `validate -json`の失敗JSONは`diagnostics`を**常に空配列として持ち**、`error.code`と`error.message`のみで種別を伝える。
さらに `:155` の表にも「**キーは在り値が `null`** | `omitempty` が無く nil | `ValidationReport.diagnostics`（`"diagnostics": null`） | 欄は在るが値が無い（空集合）」とある。
**「失敗時は空配列を必ず持つ」は契約どおりだった。欠陥ではなく、私の前提が誤りだった。**
### 撤回
- 実装を `git checkout --` で戻した（作業ツリーは clean）
- 私が足した試験を削除した
- **#7082 に取り下げの理由をコメントし、close した**
- 既存3試験が通ることを再確認した（`ok tei/cmd/tei 0.079s`）
### 何が誤りだったか
**私は「`diagnostics: []` を『検査して0件』と読む呼び手は誤読する」と考えて起票した。** しかし契約は**「失敗時は空配列を持ち、種別は `error.code` で伝える」**と定めており、**呼び手は `error` を見て分岐する設計**である。
**「両方あるとき、どちらが正か」が未記載だと考えたが、契約は `error.code` が種別を伝えると書いていた。該当箇所を読まずに、欄の存在だけを見て判断した。**
### 同族の #7007 との区別
**#7007（`three-element validate` の4欄 null）は別の契約に属する。** `three-element` の投影であり、**`crud_gaps.go:17` が「`Gaps` は決して null でない」と明記**している。**#7120 の修正はその規則に従うものであり、本件の取り下げとは独立している。**
### NOT RUN
- 実DB・実Provider・実Host、HTTP・Desktop。
### 委任
Step Code（Step 3.7 Flash / Step 5 Preview）: API キーファイル消失で未実行。Codex CLI: usage limit で未取得。委任結果は事実として使っていない。
### 位置付け
**「自分の起票が誤りだったことを、契約と既存試験で確認して取り下げた回**である。
**第147ラウンド（`README 19` の誤報）と同じ失敗をした** —— **「疑わしい」だけで起票し、定義を読まなかった。** 違いは、**今回は既存試験が実装変更を止めてくれたこと**である。**試験が無ければ、契約に反する変更を merge していた可能性がある。**
**教訓は2つ: 疑わしいと思ったらまず契約の該当行を読む（第147の反省を実行できていなかった）、そして実装を変える前に既存試験を走らせる（今回は走らせたので止まった。順序は正しかったが、契約を先に読めば実装の時間は不要だった）。**

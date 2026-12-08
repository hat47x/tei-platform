# 変えた規則形の定義を、次世代のTEIが使うことを確かめる（#2831 M3）

[#2831](https://github.com/hat47x/tei-platform/issues/2831) M3の参照実装です。

goemitが正値判定の規則に求める形は、TEI定義 [`reference/tei-rule-shape/definition`](../../reference/tei-rule-shape/definition) から生成したGo（`internal/codegen/goemit/internal/ruleshape`）で判定しています（M2）。この実験では、その定義を変えると、各StageのTEIが組み立てたRule→Go生成器の判定が変わることを、実プロセスで確かめます。Stage2はStage1が作った`tei`で動かします。生成物を手で直す手順はありません。

## 流れ

```text
stage0  外部のGoで cmd/tei を構築                         -> tei0（駆動された処理ではない）
stageN  teiN が駆動：cmd/tei のGo build                   -> teiN+1
        teiN が駆動：ruleshapegen のGo build              -> genN
        teiN が駆動：Rule→Go生成器のGo build（HEAD）     -> rulegoN-before
        teiN が駆動：rulegoN-before で二つの探査入力を生成 -> 変更前の受領記録
        同じHEADの作業用worktreeに、定義の一語の変更を書く
        teiN が駆動：genN で変更後の定義から再生成         -> 再生成したruleshape
        teiN が駆動：そのworktreeでRule→Go生成器をGo build -> rulegoN-after
        teiN が駆動：rulegoN-after で二つの探査入力を生成  -> 変更後の受領記録
stage1 は tei0、stage2 は stage1 が作った tei1 を teiN とする
```

ビルドと生成はすべて、既存の入口 `tei self-build -child … -artifact …` で起動します。この入口は起動したTEIと起動された処理を別々に記録し、子が報告したdigestと実際のファイルを照合します。このスクリプトは、Stage0の種の用意、作業用worktreeへの定義変更の書き込み、TEIの起動、記録と手書きの期待値の比較だけを行います。

## 変更と、手書きの期待値

変更は一語です。Relationの規則を「指定しない（`tei.rule_shape.not_stated`）」から「指定する（`tei.rule_shape.stated`）」に変えます。

| 探査入力（[`probes/`](probes)） | 変更前 | 変更後 |
| --- | --- | --- |
| `without-relation.json`（Relationなし） | 生成する | `tei.positive_validation.relation_id_is_not_stated` で拒否 |
| `with-relation.json`（Relationあり） | 同じ規則で拒否 | 生成する |

変更後の作業用worktreeで変わってよいのは、定義のファイルと、再生成された `relation_id_is_not_stated_presence.go` の二つだけです。後者は `tei.presence.is-present` を選び、`return present` を返す形になっていることを確かめます。

## 判定（`judgement`）

各Stageについて次を独立に判定します。すべて真のときだけ `nextGenerationUsesChangedDefinition` が真になります。

| 欄 | 意味 |
| --- | --- |
| `everyStepDrivenByThisStageTEI` | すべての手順をそのStageのTEIが起動し、子の終了コードが0で、成果物のdigestが照合で一致した |
| `shapeRegeneratedByThisStageGenerator` | 再生成を行ったのが、そのStageが組み立てたruleshapegenである |
| `probesRunByThisStageGenerators` | 探査入力を処理したのが、そのStageが組み立てた変更前・変更後の生成器である |
| `onlyTheDefinitionAndOneGeneratedFileChanged` | 作業用worktreeで変わったのが定義と生成物一つだけである |
| `regeneratedDecisionIsTheChangedRule` | 再生成した判定関数が、変更後の規則の判定になっている |
| `beforeMatchesExpected`／`afterMatchesExpected` | 探査入力の結果が上の表と一致する |

Stageをまたいで、次も判定します。

- `stage1TeiArtifactIsStage2Invoker`：Stage2を起動したTEIが、Stage1の成果物そのものである。
- `stagesRegeneratedTheSameShape`：二つのStageの再生成結果が一致する。
- `repositorySourcesUntouched`：元のリポジトリのHEAD、追跡ファイル、定義、生成物が変わっていない。

`--skip-regeneration` は対照実験です。定義は変えますが再生成しません。この場合は変更後も変更前と同じ判定になり、全体の判定は偽になります。Sourceを書き換えただけでは生成器の判定が変わらないこと、つまり生成器は実行時に定義を読まず、生成したGoで判定していることを示します。

## 実行

```bash
python -B tools/reference-rule-shape-stage-reentry/stage_reentry.py --self-test
python -B tools/reference-rule-shape-stage-reentry/stage_reentry.py \
  --repo . --supply "$(go env GOMODCACHE)/cache/download" --work <新しい作業ディレクトリ>
```

終了コードが0になるのは、全体の判定が真のときだけです。CIは [`tei-rule-shape-stage-reentry.yml`](../../.github/workflows/tei-rule-shape-stage-reentry.yml) で、ubuntu-24.04とwindows-2022の両方で本番の観測と対照実験を行います。

## 実測（ローカル、Windows 11 / go1.27.0 windows/amd64）

- 本番：すべての欄が真、`nextGenerationUsesChangedDefinition` も真でした。
  - Stage1が作った`tei`（`sha256:0d92d007…`）が、Stage2の起動元と一致しました。
  - 二つのStageの再生成物は同じでした（`relation_id_is_not_stated_presence.go` は `sha256:20dc07da…`）。
  - 変更後、Relationなしの入力は `tei.positive_validation.relation_id_is_not_stated` で拒否され、Relationありの入力は生成されました。
- 対照（`--skip-regeneration`）：変わったのは定義のファイルだけでした。変更後もRelationなしの入力は生成され、全体の判定は偽でした。

## 主張しないこと

- 定義の変更は、このスクリプトが作業用worktreeに書いた仮の編集です。Studioでの保存やOwnerの意味受理ではありません。
- 1台・1つのGo toolchain・1つの供給での観測です。Goのbuild子はどちらのStageでもStage0の種が作ったものです。
- Seed Trust、Runtime Authority、Build Intentの解釈は扱いません。
- 対象は `cmd/tei` ではなく、goemitを使うRule→Go生成器（[`reference-rule-go-generator`](../reference-rule-go-generator/main.go)）です。`cmd/tei` はgoemitをリンクしていません。

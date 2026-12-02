# 3例目：実在するGodotゲームの実データ（VS Bear Simulator）

`godot/gamedomain` は、実在するGodot 4.7.2のゲーム（VS Bear Simulator）がもつ
**テストfixtureを手で写したデータ**を、TEIの宣言と照合するread-onlyの試作です。
本probeで初めて、**probe用に作っていないデータ**を読みます。

**「実データ」の意味を限定します。** これは上流リポジトリが持つテストfixtureであり、
**実ゲームプレイの記録ではありません**。上流のrunnerが使う入出力を写したものです。

上流は `D:\GIT\hat47x\vs-bear-simulator`、commit `2f6f3b4`。写したファイルの
SHA-256は [`gamedomain/testdata/godot/README.md`](gamedomain/testdata/godot/README.md)
にあります。

## 何を確かめたか

| 確かめたこと | 結果 |
| --- | --- |
| 実データの `stop_reason` が、上流のrunnerが比較している4値のいずれかか | 2件とも `outcome`。**このrunnerが比較する4値**の範囲内。**列挙外を拒否せず報告する**ことも別途確認 |
| 実シナリオの schema・seed・スタート高・ホスト種別 | smoke は seed 7 / scripted、timeline は seed 5 / timeline。schema はどちらも `bot-scenario-1` |
| 実データの位置が3要素か、tick数が正か | 2件とも triple（3要素の位置）で 30 tick。違反例は報告される |
| 手で写したファイルが記録どおりのバイトか | 4ファイルすべて SHA-256 一致 |

## 何を確かめていないか

- **上流リポジトリの現在の内容との一致は確かめていません。** 写した時点のバイトを記録しただけで、上流が進めばずれます。再照合は兄弟チェックアウトがある環境での別手順で、CIには接続していません。
- Godotを起動していません。runnerを実行していません。ゲームの振る舞いを観測していません。
- `stop_reason` の4値は、上流のrunnerが**比較している値**を写したものです。スケジューラが将来増やしても、この写しは追随しません。

## 上流の事実の出所

| 事実 | 上流の場所 |
| --- | --- |
| `stop_reason` の4値 | `tests/bot_step_scheduler_runner.gd:180,197`（outcome）、`:235,272`（requested）、`:238,290`（error）、`:260`（event） |
| ホスト種別の拒否 | `tests/bot_cli_host_runner.gd:88`（「unsupported host kind」） |
| シナリオと観測の実データ | `tests/fixtures/bot_scenario_*.json`、`bot_conformance_observations.jsonl` |

## 前の2例との違い

| | 1例目（Unity/Unreal） | 2例目（遷移・イベント） | **3例目（本項）** |
| --- | --- | --- | --- |
| データ | 合成エクスポート | 合成fixture | **実在プロジェクトの実データ** |
| エンジン | Unity/Unreal形 | エンジン非依存 | **Godot 4.7.2** |
| 確かめた規則 | 区間・上限・presence | 行集合presence・any相違 | 非負値・列挙一致 |

3例目で分かったのは、**probe用に作っていないデータでも同じ三つ組（宣言・規則・照合）が使える**こと、
そして**上流のrunnerが比較している値を写せる**ことです。

**写しは「閉じた集合」ではありません。** `stop_reason`の4値は、step schedulerのrunnerが
実際に比較している値であって、ゲームが持ちうる全ての値ではありません。同じリポジトリには
effort summary用に`budget`・`approach_interrupted`・`too_tired_to_climb`などの値もあります
（`tests/effort_runner.gd:346`付近）。それらがstep observationへ届くかは本probeでは確かめていません。
だから「列挙外を拒否する」のではなく「報告する」形にしました。

## 実行

```bash
go test ./research/tei-game-domain-probe-2026-12/godot/...
go run ./cmd/tei validate -workspace research/tei-game-domain-probe-2026-12/godot/workspace -json
```
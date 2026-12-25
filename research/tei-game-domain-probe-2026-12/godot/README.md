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

## GAME-05で見つかった誤り（重要）

**最初のホスト種別の宣言は誤っていました。** 3値（`scripted`・`timeline`・`external`）を
fixtureファイルから写しましたが、実際のvalidatorが受理するのは**6値**です。

| | 宣言していた値 | validatorが実際に受理する値 |
| --- | --- | --- |
| ホスト種別 | `scripted`・`timeline`・`external` | `scripted`・`payload`・`timeline`・`replay`・`external`・`live_stdio` |
| 出所 | fixtureファイルに現れた値（標本） | `tools/dev/experiments/bot_cli_host.gd:563` の拒否リスト |

**標本から写した列挙は、コードが強制する列挙ではありません。** fixtureが使っていたのは
2値だけだったので、そこから3値を作り、それが全てだと誤って扱いました。上流のvalidatorは
6値を受け付けます。この誤りは、文字列の存在だけを見る弱いテストでは見つかりませんでした。

修正として、`HostKindListIn` がvalidatorの**拒否リストそのもの**を読み、
probeの宣言と要素単位で比較するようにしました。パーサは上流チェックアウト無しでも
検証できるよう、単体テスト3件を持ちます。

## 実エンジンから実データを取り込んだ（GAME-07）

**このprobeは初めて、実際に動かしたエンジンが生成したデータを読みます。** Godot 4.7.2 を headless で起動し、`tests/tei_step_observation_runner.gd` から観測を書き出しました。

```
godot --headless --path <vs-bear-simulator> \
  --script res://tests/tei_step_observation_runner.gd \
  -- --scenario=res://tests/fixtures/bot_scenario_conformance.json --out=<file>
```

**4つのシナリオすべてを実エンジンで走らせ、8件の観測を得ました（GAME-08）。** smoke（20+15tick）、timeline・conformance・external（各30+30tick）。**宣言した2つの規則が、実エンジンが生成した全8件に対して `satisfied` を返すことを試験で固定しています。**

**イベント停止も実エンジンで取得しました（GAME-09）。** ゲーム固有のevent-stopケース（`tests/bot_cli_host_runner.gd:161`）を走らせ、`stop_reason=event` で19tickで止まる観測を得ました。従来は `outcome` しか観測していませんでした。**宣言した規則は `outcome` しか名指していないので、この観測には `not-satisfied` を返します** — それは規則が問うた問いへの正しい答えであり、実行が誤りという意味ではありません（`event` はschedulerが受理する4値の1つ）。**残る2値（`requested`・`error`）も実エンジンで取得しました（GAME-10）。** シナリオ経路では到達できないため、runnerが`BotStepScheduler`を直接駆動します（`--scheduler-case=requested`はenqueue後に`cancel()`、`--scheduler-case=error`は何もenqueueせず`advance()`）。**これでschedulerが受理する4値すべてを実データでカバーしました。**

**再現性も測りました。** 同じシナリオを2回走らせると同一バイトになりました（2026-12-04実測、smoke と event-stop の2ケース）。timeline と external は同じスケジュールを同じtick数だけ駆動するので同一ハッシュになりますが、**それは2つの実行が一致したという観測であって、再現性の証明ではありません**（同じ入力なら同じ出力になることと、別の日に走らせても同じになることは別の主張です）。**観測ツール（`tests/tei_step_observation_runner.gd`）は、Ownerの承認を得て上流リポジトリの branch `tools/tei-step-observation-runner`（commit `a09afa4`）へコミット・pushしました（2026-12-08）。** ゲームの `main` へ統合されるまでは、そのbranchのcheckoutから実行を再現できます。`main` に統合された後は、fresh checkout から再現できます（[RERUN.md](gamedomain/testdata/godot/RERUN.md)）。

**これは転記fixtureとは別種のデータです。** 転記した4ファイルはゲームが元から持っていたもので、上流と照合でき、古びます。この実行結果は**1回の観測**で、そのときは正しかったというだけです。すべての実行がそうだとは示しません。

**エンジン側に足したもの：** `tests/tei_step_observation_runner.gd`（読み取り専用の観測ツール、製品挙動を変えない）。probeにはコピーを置いていません。二箇所に置くとずれるからです。手順は上記コマンドに書いてあります。

## 宣言の根拠は「本番コードの定数」に置く

GAME-05の誤り（ホスト種別3値→実際6値）を受けて、**全ての列挙の根拠を上流の本番コードの定数へ移しました。** テストのアサーションは部分集合を主張できるので、根拠としては弱いからです。

| 宣言 | 根拠（上流の本番コード） |
| --- | --- |
| `HostKind`（6値） | `bot_cli_host.gd:563` の受理リスト |
| `StopReason`（4値） | `bot_step_scheduler.gd:15` の `STOP_REASONS` 定数 |
| `ScenarioSchema`（1値） | `bot_cli_host.gd:27` の `SCENARIO_SCHEMA` 定数 |

**3つとも、上流テストが定数そのものを読み、宣言と要素単位で比較します。** パーサは上流チェックアウト無しで検証できるよう単体テストを持ちます（ホスト種別3件、stop_reason 3件）。

**さらに、Workspace宣言そのものと上流定数を比べるテストを持ちます**（`declaration_test.go`）。Goの一覧が上流と一致していても、読み手が見る`*.tei`の宣言がずれていれば意味がありません。宣言が上流と食い違えばFAILし、変異試験で確認済みです（宣言に`manual`を足すと7値 vs 6値で検出）。

**宣言した規則を、実データに対して実際に判定します（GAME-06）。**`rule_decision_test.go`が製品の`Load`でWorkspaceを読み、実データの各記録を宣言されたDataの記録にして、`Decide`で規則に問います。この接続は独立レビュー（GAME-04）で「規則が宣言だけで評価されていない」と指摘されて足しました。変異試験で確認済み（規則の`outcome`を`requested`へ変えるとFAIL）。

## 上流との再照合（GAME-05）

**2種類の照合を分けています。**

| テスト | 何を比べるか | どこで走るか |
| --- | --- | --- |
| `transcription_test.go` | 写したコピーが、記録した SHA-256 どおりか | **いつでも**（上流不要） |
| `upstream_test.go` | 写したコピーが、**上流の今のバイト**と一致するか | 上流チェックアウトがある環境だけ |

```bash
# 上流が既定の兄弟パスにある場合（..\..\..\..\..\vs-bear-simulator）
go test ./research/tei-game-domain-probe-2026-12/godot/... -run Upstream

# 別の場所にある場合
$env:VS_BEAR_REPO = "D:\path\to\vs-bear-simulator"
go test ./research/tei-game-domain-probe-2026-12/godot/... -run Upstream
```

- **skip は「一致した」ではありません。** 上流が見つからなければテストは skip し、
  「未検証」を意味します。CI には接続していません。
- 上流が変われば `TestCopiesStillMatchTheUpstreamRepository` が**失敗**し、
  新しいハッシュと「再写像せよ」というメッセージを出します。変異試験で確認済み
  （上流コピーの seed を 7→8 に変えると FAIL）。
- 宣言が依拠する事実（`stop_reason` の4値、ホスト種別）も、
  `upstream_test.go` が**上流のソースから直接**読み直します。

## 何を確かめていないか

- **上流の内容は、チェックアウトがある環境でしか照合していません。** CI では走りません。上流が見つからない環境では未検証です。
- **Godotの起動と観測は、実施済みです**（GAME-07〜10）。観測ツールは上流の branch `tools/tei-step-observation-runner` へコミット済み（2026-12-08）ですが、**ゲームの `main` への統合が済むまで、fresh checkout からの再現にはそのbranchのcheckoutが要ります**（[RERUN.md](gamedomain/testdata/godot/RERUN.md)）。実ゲームプレイの観測（人が遊ぶ状況）は未実施です。
- `stop_reason` の4値は、上流の**本番コードの定数**から写したものです。スケジューラが将来増やしても、この写しは追随しません（`upstream_test.go` がずれを検出します）。

## 上流の事実の出所

| 事実 | 上流の場所 |
| --- | --- |
| `stop_reason` の4値 | `tests/bot_step_scheduler_runner.gd:180,197`（outcome）、`:235,272`（requested）、`:238,290`（error）、`:260`（event） |
| ホスト種別 | `tools/dev/experiments/bot_cli_host.gd:563`（受理リスト6値） |
| シナリオと観測の実データ | `tests/fixtures/bot_scenario_*.json`、`bot_conformance_observations.jsonl` |

## 前の2例との違い

| | 1例目（Unity/Unreal） | 2例目（遷移・イベント） | **3例目（本項）** |
| --- | --- | --- | --- |
| データ | 合成エクスポート | 合成fixture | **上流リポジトリのテストfixture（手写し）** |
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

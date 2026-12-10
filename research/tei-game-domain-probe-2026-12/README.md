# ゲーム開発・シミュレーションへのTEI適用probe（状態・イベント・規則・シーン）

Unity・Unreal Engine形のエクスポートと、**実在するGodotゲームの実データ**を、TEIのWorkspaceでどこまで読めるかを確かめるread-onlyの試作です。
研究上の整理は[ゲーム世界の状態・イベント・規則・シーンのTEIモデル化](../../plan/research/TEI_GAME_DOMAIN_PROBE_2026-12.md)にあります。

6つの場合を扱います。**1・2・4・5は合成データまたは合成fixture、3と6は実データ**です。

| # | 場合 | データ | 場所 |
| --- | --- | --- | --- |
| 1 | Unity形・Unreal形のエクスポート | 合成 | `gamedomain/` |
| 2 | 遷移・イベント列・シーン | 合成fixture | `gamedomain/` |
| 3 | **VS Bear Simulator（Godot 4.7.2）** | **実在プロジェクトの実データ** | `godot/` |
| 4 | **3エンジン（Unity・Unreal・Godot）の同値** | 同じゲームを各エンジンの綴りで書いたもの | `gamedomain/` |
| 5 | **執筆ワークフロー（異ジャンル）** | ワークフローの区別を写した合成fixture | `writing/` |
| 6 | **パフォーマンス計測記録（第3ジャンル）** | **perf_baseline.gd の実計測1回の観測** | `perf/` |

## このprobeがすること

- 1つのTEI Workspaceを製品の`Load`で読み、宣言された規則と例の表を`tei validate`で照合する。
- **同じゲーム（農場の一ラン）をUnity・Unreal・Godotの3エンジン形で書き、3つすべてが同一の規則解答を出すことを確かめる。** 位置の単位はUnityとGodotがメートル、Unrealがセンチメートル。イベント・シーン・ダメージ規則の答えも3エンジンで一致することを確かめた（以前はスタミナ区間の規則1本のみ）。
- スナップショット（状態）・イベント列・シーン範囲を読み、TEIが決められない問いを`Finding`として報告する。
- 規則の境界値を変える変異試験で、答えが**宣言から来ている**ことを示す。
- 実在のGodotゲームから手で写した実データ（シナリオ2件・観測ストリーム）を、上流のコードが示す列挙と照合する。写したバイトはSHA-256で固定する。

## このprobeがしないこと

- Unity／Unreal（およびGodot）を起動しない。エンジンのプロジェクトへ書き込まない。GDScript／C#／Blueprint／C++を生成しない。
- エンジンの物理・描画・ゲームループを置き換えない。`docs/GAME_SPEC.md`の値を変えない。
- 製品の意味DSL、`internal/`のコード、`reference/workspace`を変更しない。
- エンジンが規則に同意すると主張しない。**一致は鏡であって権威ではない。**
- `ActorTransition`（遷移の記録）について、TEIで書けるのは**前後のモードが等しくないこと**だけです。これは「モードが変わった遷移だけを記録する」という**運用を前提**にした検査で、前提が成り立たなければ誤検出になります。**遷移が合法か**（そのモードからそのモードへ移ってよいか）と、**整数tickの前後関係**はDSLで書けないため、製品の規則では確かめていません（tick順序は試験コードが比べます）。

## 構成

| パス | 内容 |
| --- | --- |
| `world/workspace/` | 状態・イベント・シーンの宣言と、6つのOperator規則＋例の表 |
| `world/workspace/semantic/game/state.tei` | `ActorState`・`WorldSnapshot`・`ActorTransition` と記録のcapability |
| `world/workspace/semantic/game/event.tei` | `WorldEvent`（7種の記録済み列挙）・`Scene`・`Run`（シーン列とイベント列）・emitのcapability |
| `world/workspace/semantic/game/game-rules.tei.md` | 6つの規則と演算子。区間・ダメージ・presence・行集合presence・text一致・遷移の前後モードの相違 |
| `world/workspace/semantic/game/game-rule-examples.tei.md` | 規則が返すと著者が決めた答え（実装から写さない） |
| `gamedomain/export.go` | エクスポートの読み取り、エンジン別プロファイル、`Finding` |
| `gamedomain/workspace.go` | 製品`Load`と既存Evaluatorへの読み取り境界（単一値・行集合・`any`） |
| `gamedomain/testdata/` | Unity形・Unreal形・Godot形のエクスポート（同じゲームの同じ記録）、遷移4件、run 3件 |
| `godot/` | 3例目（実データ）のWorkspaceと読み取り。詳細は[godot/README.md](godot/README.md) |
| `writing/` | 5例目（執筆ジャンル）のWorkspaceと読み取り。詳細は[writing/README.md](writing/README.md) |
| `perf/` | 6例目（性能計測ジャンル）のWorkspaceと読み取り。詳細は[perf/README.md](perf/README.md) |

## エンジンとの境界（何がどちら向きに渡るか）

TEIは**読む側**です。エンジンから出るのはエクスポートだけで、返るのは報告だけです。

| 向き | 何が渡るか | 誰が決めるか |
| --- | --- | --- |
| エンジン → probe | スナップショット（tick・アクター・位置・体力・スタミナ・モード）、イベント列、シーン範囲、エンジン名と版 | エンジン。probeは書き換えない |
| probe → TEI | `game.actor_state` などのDataの記録（値と、値が無いこと） | probe。意味の宣言はWorkspace |
| TEI → probe | 規則の判定（`satisfied`／`not-satisfied`／理由付き`undecided`） | 製品のEvaluator |
| probe → 人 | `Finding`（列挙外のイベント種別、シーン外のtick、区間外の値、読めない単位） | probe。修正はしない |

エンジン別の違いは`EngineProfile`に閉じています。Unityの位置はメートル、Unrealの既定単位はセンチメートルなので、**同じ400という数が同じ距離を意味しません**。probeはエクスポートが名乗るエンジンと一致しないプロファイルを拒否します。

## 実行

```bash
go test ./research/tei-game-domain-probe-2026-12/...
go run ./cmd/tei validate -workspace research/tei-game-domain-probe-2026-12/world/workspace -json
```

規則の例の表は`tei validate`が実装と照合します。期待だけを書き換えると`RULE_EXAMPLE_MISMATCH`で止まります。

## 確かめたこと・確かめていないこと

確かめたことは、**4つのWorkspace**の`Load`と`validate`（1・2例目は宣言49件・6規則、3例目は宣言39件・2規則、5例目は宣言35件・1規則、6例目は宣言25件・3規則）、**93件のGo試験**（うち上流照合3件はチェックアウトがある環境でのみ走る）、規則の例の照合（行集合の例3件を含む）、変異試験（区間の上限を100から50へ変えると、同じ記録の答えが`satisfied`から`not-satisfied`へ変わる）、写した実データ4件と実計測1件のSHA-256固定、`go test ./tools/repository-plan-check`です。

確かめていないことは、**実ゲームプレイの観測**（実エンジンの起動とheadless実行からのデータ取り込みは3例目で実施済み）、**性能の改善**（6例目は計測記録を読むだけ）、エンジン側の規則との一致、C#／Blueprint／GDScript生成です。

**データの出自は3種類あります。** 1・2・4・5例目は**probe用に作った合成データまたは合成fixture**、3例目は**上流リポジトリが持つテストfixtureを手で写した実データ**、6例目は**計測ランナーが書き出した実計測の1回の観測**です。3例目は「実在プロジェクトの実データ」であって、**実ゲームプレイの記録ではありません**。6例目は「実計測」であって、**再現可能な基準ではありません**（計測は実行ごとに変わる）。上流の現在の内容との再照合もしていません。

## TEIが決められない問い（`Finding`が報告する）

| 問い | 何が起きるか | 帰属 |
| --- | --- | --- |
| スタミナの区間 | 区間は規則側に書き、probeが`Finding`で外れた値を名指す | [#2510](https://github.com/hat47x/tei-platform/issues/2510)（検証語彙） |
| 遷移の妥当性 | 「モードが変わったのに前後が同じ」は規則で検出できる。**そのモードからそのモードへ移ってよいかは決められない** | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 整数tickの前後関係 | `not-after`は暦日を要求する（`SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES`）。tickを`std.date`へ型替えすれば通るが、日付でないものを日付型にしないと決めた | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 列挙外のイベント種別 | 型宣言が`kind`の列挙を示すが、**それは宣言の検査であって実行時データの検査ではない**。エクスポートの値が列挙外かは`Finding`が報告する。**列挙の否定（「この種別は出てはいけない」）は書けず**、書けるのは値の一致・不一致まで | [#2533](https://github.com/hat47x/tei-platform/issues/2533) |
| 種別ごとの条件付き必須 | 「`damage_taken`のときだけ`amount`必須」は書けない。`required-if`は属性の有無を条件にできても、列挙値の一致を条件にできない | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| シーンの重なり・連続性 | 範囲は書けるが、重ならないこと・隙間がないことは決められない。`no-overlap`は暦日を要求し整数tickを拒否する（実測） | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 関係の欠如 | `relation`に「無い」を表すcardinalityが無い | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| 配列（イベント束・経路） | 属性に配列型が無い | [#2495](https://github.com/hat47x/tei-platform/issues/2495) |
| 時刻窓（100ms／250ms等） | `validation`は範囲・時間窓を表せない | [#2501](https://github.com/hat47x/tei-platform/issues/2501) |

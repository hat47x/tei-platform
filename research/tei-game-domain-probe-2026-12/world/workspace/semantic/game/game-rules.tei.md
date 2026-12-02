# ゲーム世界の規則

この文書のうち、`tei`と書いたコードブロックだけが定義として読まれます。
規則は、エンジンがすでに実装している検査を、エクスポートされた状態から同じように判定するために置きます。
**この定義はエンジンの権威ではありません。** 判定が食い違ったときは報告し、エンジン側を直す根拠にはしません。

## スタミナは設計書が定める区間の中にある

スタミナは0以上、100以下です。区間の両端は規則の側に一度だけ書き、演算子はそれを受け取ります。

```tei
namespace game

operator game.rule.stamina_within_range:
  takes value: number
  takes low: number
  takes high: number

rule game.actor_state.stamina_in_range:
  game.actor_state.stamina is game.rule.stamina_within_range low: 0 high: 100
```

## 一tickのダメージは、そのtickの前の体力を超えない

ダメージ量を「上限」として読み、体力をその上限にします。上限が無い場合は 0 として読みます。

```tei
namespace game

operator game.rule.damage_within_health:
  takes value: number
  takes limit: number

rule game.world_event.damage_within_health:
  game.world_event.amount is game.rule.damage_within_health limit: 100
```

## スタミナは、記録された状態に必ず値がある

値の有無は値そのものとは別の問いなので、専用の演算子を使います。

```tei
namespace game

operator game.rule.stamina_present:
  takes value: presence

rule game.actor_state.stamina_present:
  game.actor_state.stamina is game.rule.stamina_present
```

## 遷移の前後のモードは違う

`ActorTransition` は「どのtickからどのtickへ、どのモードからどのモードへ」を写します。
この規則が確かめるのは**記録された前後の値が等しくないこと**だけです。

```tei
namespace game

operator game.rule.mode_actually_changed:
  takes value: any
  takes other: any

rule game.actor_transition.mode_actually_changed:
  game.actor_transition.from_mode is game.rule.mode_actually_changed other: game.actor_transition.to_mode
```

**この規則が「モードが変わったという主張を検出する」と読むには、前提が要ります。**
`ActorTransition` の行は**モードが変わった遷移だけを記録する**、という前提です。
その前提が成り立つなら、前後が同じ行は記録の誤りです。前提が成り立たないなら
（マイルストーンごとに状態を記録し、変わっていない場合も行を作る運用法なら）、
同じモードの行も正当で、この規則の答えは誤検出になります。**前提はエンジン側の運用法が決めることで、TEIは知りません。**

さらに、**遷移が合法かどうか**（そのモードからそのモードへ移ってよいか）は書けません。

## 遷移のtickは前後している

tickの前後関係は、tickを**暦日として宣言した場合だけ**書けます。`std.integer`のままでは
`not-after`が`SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES`で拒否されます。
このため本probeでは、tick順序の規則を**宣言していません**。整数tickのままだと、順序の判定は
`transition_test.go`の試験コードが行い、製品の規則では判定しません。

```text
namespace game

rule game.actor_transition.ticks_ordered:
  game.actor_transition.from_tick is not after game.actor_transition.to_tick
```

上のブロックは`text`なので定義として読まれません。整数tickでは製品が拒否するため、
引用として残しています。

## 書き方の例（定義として読まれない）

次のブロックは引用です。`text`と書いたブロックは定義として読まれません。

```text
namespace game

rule game.actor_state.health_positive:
  game.actor_state.health is positive
```

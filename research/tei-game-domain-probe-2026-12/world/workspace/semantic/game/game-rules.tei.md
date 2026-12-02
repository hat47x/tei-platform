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

## 書き方の例（定義として読まれない）

次のブロックは引用です。`text`と書いたブロックは定義として読まれません。

```text
namespace game

rule game.actor_state.health_positive:
  game.actor_state.health is positive
```

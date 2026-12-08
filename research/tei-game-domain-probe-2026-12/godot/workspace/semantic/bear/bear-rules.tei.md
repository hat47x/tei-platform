# クマの実行記録の規則

VS Bear Simulator（Godot 4.7.2、上流 commit `2f6f3b4`）の実データに対する規則です。
**この定義はゲームの権威ではありません。** 上流のrunnerが持つ検査を写したもので、
食い違ったら報告し、ゲーム側を直す根拠にはしません。

## stepは0以上

```tei
namespace bear

operator bear.rule.steps_positive:
  takes value: number

rule bear.step_observation.step_non_negative:
  bear.step_observation.step is bear.rule.steps_positive
```

## stop_reasonは、スケジューラが書く4値のいずれか

上流のrunnerが実際に比較している値だけを列挙しました。**列挙外の値を禁止はできません**
（列挙の否定を表す演算子が無い）。列挙外はprobeが報告します。

```tei
namespace bear

operator bear.rule.stop_reason_recorded:
  takes value: text
  takes other: text

rule bear.step_observation.stop_reason_is_outcome:
  bear.step_observation.stop_reason is bear.rule.stop_reason_recorded other: "outcome"
```

この規則は「`stop_reason`は`outcome`と一致する」という意味で、**禁止ではありません**。
`event`・`requested`・`error`も上流で正当な値です。本probeでは列挙の写しと
実データの照合に使い、判定の可否はprobeの報告で分けます。

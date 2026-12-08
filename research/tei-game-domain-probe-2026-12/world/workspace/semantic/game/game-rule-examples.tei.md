# ゲーム世界の規則の例

この文書の表は定義ではありません。**規則が返すと著者が決めた答え**を書きます。
答えは実装を動かして写したものではなく、`docs/GAME_SPEC.md` と設計の意図から手で決めています。
表の列のうち、項目名の列は値、修飾された規則IDの列はその行について規則が返す答えです。

<!-- tei: example of game.actor_state -->
| stamina | game.actor_state.stamina_in_range | game.actor_state.stamina_present |
| --- | --- | --- |
| 50 | satisfied | satisfied |
| 0 | satisfied | satisfied |
| 100 | satisfied | satisfied |
| 101 | not-satisfied | satisfied |
|  | undecided | not-satisfied |

<!-- tei: example of game.world_event -->
| amount | game.world_event.damage_within_health |
| --- | --- |
| 10 | satisfied |
| 100 | satisfied |
| 101 | not-satisfied |

<!-- tei: cases of game.rule.event_has_amount expecting satisfied -->
| value |
| --- |
| present |
| present |

<!-- tei: cases of game.rule.event_has_amount expecting not-satisfied -->
| value |
| --- |
| present |
| absent |

<!-- tei: cases of game.rule.event_has_amount expecting satisfied over no rows -->
| value |
| --- |

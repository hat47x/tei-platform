# 範囲・存在・列値・行集合の検証を、既存のOperatorと例の表で表す設計案（#2510・#3475の判断材料）

Status: **設計案（2026-12-09）。採用判断ではありません。** 製品コード・意味DSL・既存の`positive`・`relation-unique`の意味は変更しません。[#2510](https://github.com/hat47x/tei-platform/issues/2510)（多分野Pressure Corpus）と[#3475](https://github.com/hat47x/tei-platform/issues/3475)（O0設計研究レーン）の判断材料、[#4193](https://github.com/hat47x/tei-platform/issues/4193)の状態機械設計への入力として記録します。

## 1. 何を提案するか

旧probe（[CSW・VSクマの限定実証](../research/TEI_CROSS_DOMAIN_PROBE_CSW_VS_BEAR_2026-11.md)）は「範囲・有限性・列挙値の検査を`validation`で表せるようにするか」を判断事項として残し、**「これがない限りTEIは境界の権威になれません」と記録していました（VOC-01、未着手）**。

その後の[ゲーム領域probe](../../research/tei-game-domain-probe-2026-12/README.md)（[PR #7822](https://github.com/hat47x/tei-platform/pull/7822)でmain統合済み）が、**新しい`validation`語彙を追加しなくても、既存のOperator・rule・例の表の組合せで、範囲・存在・列値・行集合の検査が表せる**ことを5例・87試験で実測しました。本稿はその実測を検証パターンの設計案として整理し、#2510の多分野Pressure Corpusと#3475のO0設計研究への判断材料とします。

**提案の中心は語彙の追加ではなく、既存語彙の組合せパターンの台帳化です。**

## 2. 実測した検証パターン

| 検査の種類 | パターン | 使う既存部品 | 実測した例 |
| --- | --- | --- | --- |
| 数値の区間 | `operator`（number×3入力）＋ruleで境界を代入 | `tei.number.within` | スタミナ0〜100（satisfied 3 / not-satisfied 1） |
| 数値の上限 | `operator`（number×2入力） | `tei.number.at-most` | 1tickのダメージ≤体力 |
| 値の存在 | `operator`（presence入力） | `tei.presence.is-present` | 記録された状態にスタミナがある |
| 行集合の全件存在 | `operator`（presence of each row）＋`refutes on some rows`＋`per` | `tei.presence.every-present` | イベント列の全行に量がある |
| 値の相違 | `operator`（any×2入力） | `tei.any.different-from` | 遷移の前後のモードが違う |
| 値の一致 | `operator`（text×2入力） | `tei.text.same-as` | 停止理由の一致検査（禁止ではない） |
| 要約の存在（SEI inquiry、第4ジャンル） | `operator`（presence入力） | `tei.presence.is-present` | inquiry記録9件すべてのsummaryにsatisfied。**書ける規則がこの1本だけ**という比重の実測（GAME-19）。引用の存在・整合・種別ごとの条件は全てDSL外で、probeの`Finding`が担う |
| 列挙の照合 | 宣言の`std.code`列挙と実データの要素単位比較 | 宣言＋上流定数を読む照合試験 | stage_idの20トークン、stop_reasonの4値 |

**いずれも製品に同梱のImplementationを選んで判定し、例の表の期待値は実装から写さず手で決めています。** 例の期待値を変えると`RULE_EXAMPLE_MISMATCH`で拒否されることを変異試験で確認しています。

## 3. 表せないこと（限界の8点）

| 表せないこと | 実測した拒否または代替 | 判断先 |
| --- | --- | --- |
| 遷移の合法性（この状態からこの状態へ移ってよいか） | 遷移関数の表現がDSLに無い | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 整数tickの順序（from ≤ to） | `not-after`は暦日を要求し`SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES`で拒否。tickを`std.date`へ型替えすれば通るが採用しない | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| シーン期間の重なりの禁止 | `no-overlap`は暦日を要求し整数tickを拒否（実測） | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 時間窓（100ms／250ms等） | `validation`は範囲・時間窓を表せない | [#2501](https://github.com/hat47x/tei-platform/issues/2501) |
| 固定長配列の一属性化 | 属性に配列型が無い。要素を別属性に分ければ書ける | [#2495](https://github.com/hat47x/tei-platform/issues/2495) |
| 列挙の否定（この値は出てはいけない） | 一致・不一致の比較は書けるが、一般的な列挙外排除は書けない | [#2533](https://github.com/hat47x/tei-platform/issues/2533) |
| 種別ごとの条件付き必須 | `required-if`は属性の有無を条件にできても、列挙値の一致を条件にできない | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| 集合外→別値の変換 | schedulerのフォールバック（`cancel()`が`STOP_REASONS`外を`error`へ置き換える）は規則では書けない | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |

## 4. 列挙を扱うときの2つの規約

### 4.1 列挙の根拠は、標本ではなく本番コードの定数に置く

fixtureに現れた3値からホスト種別の列挙を作ったところ、上流のvalidatorが受理するのは**6値**でした（実測）。**標本から写した列挙は、コードが強制する列挙ではない。** 列挙の根拠は上流の本番コードの定数（`const STOP_REASONS`・validatorの受理リスト・`const IDS`）に置き、検査は定数そのものを読んで要素単位で比較します（`research/tei-game-domain-probe-2026-12/godot/gamedomain/` の `upstream_test.go`・`declaration_test.go`）。**存在確認だけの検査は、欠けている要素を見られません。**

### 4.2 集合外の値は拒否せず報告する

写しは古びるため、集合外の値を誤りとする根拠がありません。probeは列挙外の値を`Finding`として**報告**します（`STOP_REASON_UNRECORDED`・`ATTRIBUTION_UNRECORDED`）。実データが集合外を持たないことと、列挙が完全であることは別の確認です。この扱いは[開いた集合の規約案](../../research/tei-cross-domain-probe-2026-11/OPEN_SET_POLICY.md)へ追記しました。

## 5. 導出値と観測の記録規約

| 規約 | 理由 |
| --- | --- |
| 導出した値（フラグから導出した状態名等）を記録するときは、**導出元も併記**する。テストで導出を再検算して一致させる | 名前だけでは「レビューできない主張」になる |
| 実行の記録と転記の記録は、**性格を文書自身に明示させる** | 「実データ」の一語に、上流が元から持つ写しと実行して得た観測の両方が混ざる |
| 2つの実行が同じバイトでも、**再現性の証明にはならない**。再現性は別時刻の再実測と観測ツールのコミットが揃ったときに主張する | 一致は1回の一致の観測 |

## 6. #2510のPressure Corpusへの適用

[#2510](https://github.com/hat47x/tei-platform/issues/2510)が求める「分野横断Corpusと独立検証基準」は、本設計案のパターンで次の形に書けます。

| #2510の記録列 | 本設計案の対応 |
| --- | --- |
| `independent oracle` | 例の表の期待値（手で決め、`RULE_EXAMPLE_MISMATCH`で実装と照合） |
| `evidence kind (source-only/NOT RUN/executed)` | §2の表の「実測した例」列と、試験の PASS/未実施 の区別 |
| `forbidden inference` | §3の「表せないこと」8点（TEIで決められないため禁止推論を固定する） |
| `typed facets & context` | 宣言の`std.code`列挙（§4.1の根拠規約に従う） |

**Corpusの各分野は、§2のパターン表に沿って「どの検査が既存Operatorで書け、どの検査が語彙拡張を要するか」を記録するだけで、#2510が求める比較の第1列が揃います。**

## 7. #3475のO0レーンとの関係

[#3475](https://github.com/hat47x/tei-platform/issues/3475)の**O0設計研究は「今から可」**で、read-onlyのFit/Gapと独立Expectedの策定を求めています。本設計案はその一部です。

- ゲーム領域の「状態・イベント・規則・シーン」は#3475 §2の概念部品表の**Observation/State・State Transition・Decision Rule**に対応し、本probeがTEI既存構造でどこまで書けるかを実测しました。
- **書けない8点のうち、State Transition関連3点（合法性・整数順序・変換）は#3475 §2の「State Transition: trigger、precondition、invariant」がTEI既存語彙で満たせないことの実測根拠**になります。
- O1（Ontology DSL原型）へ進むOwner判断の材料として、本probeの「既存Operatorの組合せで書けた範囲」は**DSLを増やさずに済む部分の証拠**です。

## 8. 実施済み・未実施

実施したことは、**6例・99試験**のprobe実装と実測（3エンジン同値・**執筆・性能計測・SEI inquiryの異ジャンル3実証**・独立レビューを含む。GAME-19のSEI分は[PR #8343](https://github.com/hat47x/tei-platform/pull/8343)で統合）、本設計案の整理です。根拠の全文は[ゲーム領域probe README](../../research/tei-game-domain-probe-2026-12/README.md)と[研究ノート](../research/TEI_GAME_DOMAIN_PROBE_2026-12.md)を参照してください。

未実施は次のとおりです。**ADR起案（採用判断）**、`validation`語彙の製品実装（本設計案は語彙追加を提案しない）、#2510のCorpusへの正式登録、Issueへの投稿、実Unity／実Unrealの実機検証、3種目以上のジャンル実証です。

## 9. 参照

- [ゲーム領域probe README](../../research/tei-game-domain-probe-2026-12/README.md)
- [ゲーム領域probe 研究ノート](../research/TEI_GAME_DOMAIN_PROBE_2026-12.md)
- [開いた集合の規約案](../../research/tei-cross-domain-probe-2026-11/OPEN_SET_POLICY.md)（OPEN-01）
- [昇格基準案](../../research/tei-cross-domain-probe-2026-11/PLACEMENT_POLICY.md)（PLACE-01）
- [#2510](https://github.com/hat47x/tei-platform/issues/2510)・[#3475](https://github.com/hat47x/tei-platform/issues/3475)・[#4193](https://github.com/hat47x/tei-platform/issues/4193)・[#2533](https://github.com/hat47x/tei-platform/issues/2533)

# ゲームデザイン研究とTEIの対応整理（2026-12-06）

Status: **研究ノート（2026-12-06）。採用判断ではありません。** 製品の意味DSL、`internal/`、`reference/workspace`を変更していません。既存研究の結論を変更しません。

## 1. 何を整理するか

[ゲーム領域probe](TEI_GAME_DOMAIN_PROBE_2026-12.md) と [異ジャンル実証](../../research/tei-game-domain-probe-2026-12/writing/README.md) で確立した三つ組（宣言・規則・独立期待値）を、**ゲームデザイン研究が扱う概念**と対応させ、TEIで書ける部分と書けない部分を明示します。対応のつけ方を決めるものではありません。

## 2. 対応表

| ゲームデザイン研究の概念 | TEIで書ける部分 | 書けない部分 | 出典（本probeの実測） |
| --- | --- | --- | --- |
| 段階設計（ステージ・レベル構造） | ステージの識別子と列挙（`bear.stage_id` の20トークン） | ステージ間の遷移条件、段階の依存順序 | GAME-12 |
| クエスト構造（状態と進行） | クエスト状態の列挙、遷移の記録（`ActorTransition`） | 遷移の合法性、クエスト間の因果 | GAME-02・GAME-11 |
| 進行管理（マイルストーン・ゲート） | フェーズの列挙（`RunPhaseName` の5値）、到達記録 | フェーズ遷移の条件、ゲートの成立判定 | GAME-11 |
| バランス設計（数値区間） | 区間規則（`tei.number.within`）、例の表 | 複数数値にまたがる不変条件、時間窓 | GAME-01・GAME-02 |
| イベント設計（トリガー） | イベント種別の列挙、発生記録 | 因果、種別の禁止、種別ごとの条件付き必須 | GAME-02 |
| 叙述（ストーリー分岐） | 分岐ラベルの列挙、選択の記録 | 分岐条件の評価、物語の意味分類 | 異ジャンル実証（GAME-14） |

## 3. 三つ組がジャンルをまたいで成立すること（観測された2例について）

[執筆ワークフロー実証](../../research/tei-game-domain-probe-2026-12/writing/README.md) で、ゲームの記録（tick と actor）とは異なる種類の記録（入力・実行・断片・決定）でも、三つ組が**観測された限りでは**同じ構造で成立しました。共通しているのは次の構造です。

**この主張の範囲を限定します。** これは**2ジャンル（ゲーム・執筆ワークフロー）での観測**であって、「記録の種類によらず一般に成立する」の実証ではありません。執筆側のfixtureは**合成**であり（`model_ref: synthetic-proposal-model`、`author_ref: author:synthetic` と文書自身が明示）、実在の執筆セッションの記録ではありません。また、確かめた規則は数値区間1本の狭いものです。

1. **識別子**（何が何かを一意に指す）
2. **列挙**（集合の値を、実データではなくコードの定数から写す）
3. **関係**（何が何を参照するか）
4. **規則**（演算子＋rule＋例の表）
5. **独立期待値**（実装を動かして写さず、運用の意図から手で決める）

**ジャンルをまたいで共通なのはこの5構造であり、項目名ではない。** これが「エンジン非依存の規範」の核になります。

## 4. TEIで書けない部分の整理

| 書けないこと | どの研究概念で問題になるか | 判断先 |
| --- | --- | --- |
| 遷移の合法性 | クエスト進行の検証、段階の依存。**参照実装（[tools/reference-state-machine](../../tools/reference-state-machine/statemachine.go)、#8311）がDSL外の形態で解決** — 宣言された遷移表で合法判定し、拒否を位置付きで報告する | [#4193](https://github.com/hat47x/tei-platform/issues/4193)・[#4352](https://github.com/hat47x/tei-platform/issues/4352) |
| 整数tickの順序 | あらゆるゲーム時系列 | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |
| 時間窓 | バランス設計の時間制約 | [#2501](https://github.com/hat47x/tei-platform/issues/2501) |
| 配列（固定長） | 位置・経路の一属性化 | [#2495](https://github.com/hat47x/tei-platform/issues/2495) |
| 列挙の否定 | イベント種別の禁止 | [#2533](https://github.com/hat47x/tei-platform/issues/2533) |
| 種別ごとの条件付き必須 | イベント設計の量必須 | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| 関係の欠如 | 任意の参照 | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| 集合外→別値の変換 | scheduler のフォールバック | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |

## 5. 未解決の判断

1. **ゲーム領域を正式な`research/`の対象として維持するか**（TEI）。**5例（合成2・実1・3エンジン同値・異ジャンル）が出ましたが、標準化の根拠にはまだ不足します。** 実エンジンはGodot1種です。6例目が出るまで抽出しない判断を推奨します。
2. **`operator`＋`rule`＋例の表を、ゲーム領域の推奨様式にするか**（TEI中核）。範囲・存在・行集合・一致の4種で2ジャンル有効でしたが、規約にするには更なる Pressure Corpus が必要です。[#2510](https://github.com/hat47x/tei-platform/issues/2510)の判断材料として残します。
3. **状態遷移を意味モデルへ入れるか**（TEI中核）。[設計案](GAME_TRANSITION_MODELING_2026-12.md)は3層分割を提案しています。[#4193](https://github.com/hat47x/tei-platform/issues/4193)の範囲です。
4. **エクスポート形式を標準化するか**（TEI）。probeの形式は**probeのもの**です。標準化には2エンジン以上の**実データ**が要ります。

## 6. 実施済み・未実施

実施したことは、2ジャンルでの三つ組実証、5例の確立、対応表の作成、書けない部分の8点整理です。

未実施は、既存ゲームデザイン研究の網羅的調査、4種目以上のジャンル実証、実Unity／実Unrealでの検証、製品実装、ADR起案、Issue投稿です。**4種目（ゲーム・執筆・パフォーマンス計測・SEI inquiry）は実施済み**（GAME-18、2026-12-08。GAME-19のSEI inquiry記録は2026-12-10に実施し、branchに保全。PRは#8310統合後に届ける）。

## 7. 参照

- [ゲーム領域probe](TEI_GAME_DOMAIN_PROBE_2026-12.md)
- [遷移の設計案](GAME_TRANSITION_MODELING_2026-12.md)
- [#4193](https://github.com/hat47x/tei-platform/issues/4193)・[#2510](https://github.com/hat47x/tei-platform/issues/2510)・[#2495](https://github.com/hat47x/tei-platform/issues/2495)・[#2501](https://github.com/hat47x/tei-platform/issues/2501)・[#2533](https://github.com/hat47x/tei-platform/issues/2533)
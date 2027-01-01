# TEIのビジネスルール分析・決定表統合（設計候補）

- 状態：**一般Decision Analysisは未採用の横断設計**。限定的な製品実装として、内蔵Markdown Rule Reader→型付きValidation→Go判断処理生成→通常`tei self-build`による実Binary生成・実行まで進展した。ただし正式な生成元束縛、一般Unique決定表、公開Function→実Provider、Studio Stage1→Stage2は別資格。現在の実装・優先順位は§47〜49を参照。
- 役割：BRMSの有用な機能を、TEI既存のData Script／Validation／Derivation／Operator／Function／Graph／コード生成へ重ねる横断案。新しい製品要件、Gate、Runtime、権限、Canonical schemaを採用する文書ではない。
- 対応先：#988（DSL・Operator）、#1637（導出）、#1129（効果規則）、#1180（テスト）、#2495/#2497（構造と表現の意味保持）、#2831（self-build）、#4495（製品Function Entry）。変更と受入は各Ownerの既存経路に返す。
- 上位の現在主線：TEI CLIを起点に、*.tei.md の業務定義から実コードを生成して動作を確認し、Pluginにも適用する。Studio Stage1→Stage2、通常teiからの実Provider呼出し・独立Consumerの検収を妨げない。
- 参照先：[導出契約](DATA_DERIVATION_REFERENCE_CONTRACT.md)、[効果規則](EFFECT_RULE_AUTHORING_DESIGN_2026-11.md)、[Operator合成](DSL_OPERATOR_PLUGIN_COMPOSITION_DESIGN.md)、[意味保存とMarkdown](SEMANTIC_STRUCTURE_MAPPING_AND_DECLARATIVE_SYNTAX_VIEW_2026-11.md)、[Script起動](SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)、[業務設計の品質](BUSINESS_PROCEDURE_DESIGN_QUALITY_MODEL_2026-09.md)。

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 結論：独立BRMSではなく、業務モデルに近接した分析機能](#1-結論独立brmsではなく業務モデルに近接した分析機能)
- [2. 意味上の分類と責任の境界](#2-意味上の分類と責任の境界)
- [3. 書式はIFを基礎とし、決定表を糖衣表現として追加する](#3-書式はifを基礎とし決定表を糖衣表現として追加する)
- [4. 必要な一致方針は段階的に導入する](#4-必要な一致方針は段階的に導入する)
- [5. Decision Analysisが提供すべき検証](#5-decision-analysisが提供すべき検証)
- [6. 説明・来歴・版](#6-説明来歴版)
- [7. 実行形態](#7-実行形態)
- [8. Headless縦断の検証案（既存Ownerへ追加する小さなFixture）](#8-headless縦断の検証案既存ownerへ追加する小さなfixture)
- [9. 既存計画への組込み順](#9-既存計画への組込み順)
- [10. 外部BRMSから参照する点](#10-外部brmsから参照する点)
- [11. 採用前に残す論点](#11-採用前に残す論点)
- [12. 他領域との整合：Ruleを新しい中心概念にしない](#12-他領域との整合ruleを新しい中心概念にしない)
- [13. 判断の最小意味契約：問いと入力の資格を固定する](#13-判断の最小意味契約問いと入力の資格を固定する)
- [14. 評価結果と判断不能を混同しない](#14-評価結果と判断不能を混同しない)
- [15. 適用範囲と例外の意味](#15-適用範囲と例外の意味)
- [16. REA・組織・時点を伴う業務例](#16-rea組織時点を伴う業務例)
- [17. Studio・AIとの共同編集](#17-studioaiとの共同編集)
- [18. 判断根拠と変更差分を最小限に保持する](#18-判断根拠と変更差分を最小限に保持する)
- [19. 段階的検証に追加する反例](#19-段階的検証に追加する反例)
- [20. 実装順序と撤回条件](#20-実装順序と撤回条件)
- [21. 正本と検証状態](#21-正本と検証状態)
- [22. 実装の再出発点：mainに存在するGraph／Rule→Go参照実証を活用する](#22-実装の再出発点mainに存在するgraphrulego参照実証を活用する)
- [23. D1を二つの資格に分解する：限定Referenceと製品への接続](#23-d1を二つの資格に分解する限定referenceと製品への接続)
- [24. 最初のDecision Analysisは有限で説明可能な領域に限定する](#24-最初のdecision-analysisは有限で説明可能な領域に限定する)
- [25. 競合の二種類と、解消の進め方](#25-競合の二種類と解消の進め方)
- [26. 変更影響・理由・Target同値の厳密な境界](#26-変更影響理由target同値の厳密な境界)
- [27. 次の実装と計画への具体的引渡し](#27-次の実装と計画への具体的引渡し)
- [28. 現時点で更新する判断と未受理事項](#28-現時点で更新する判断と未受理事項)
- [29. 直近の実装提案との役割分担：S0を重複させない（2026-11-15）](#29-直近の実装提案との役割分担s0を重複させない2026-11-15)
- [30. 最初のUnique決定表に必要な、検証できる判断条件](#30-最初のunique決定表に必要な検証できる判断条件)
- [31. この設計から次の作業へ渡すもの](#31-この設計から次の作業へ渡すもの)
- [32. 部分観測のもとで、何が証明できるか（組織・REA・Queryからの統合）](#32-部分観測のもとで何が証明できるか組織reaqueryからの統合)
- [33. BRMSの業務説明と早期シミュレーション：同じSourceから導出する](#33-brmsの業務説明と早期シミュレーション同じsourceから導出する)
- [34. 判断の出典から実行まで：「同じ規則で動いた」を何で確かめるか（2026-11-15）](#34-判断の出典から実行まで同じ規則で動いたを何で確かめるか2026-11-15)
- [35. 変更を六つの経路に分けて検証する](#35-変更を六つの経路に分けて検証する)
- [36. 判断の説明は、検査可能な理由と判断の限界を両方示す](#36-判断の説明は検査可能な理由と判断の限界を両方示す)
- [37. 次の製品PRに渡す最小の検収票](#37-次の製品prに渡す最小の検収票)
- [38. 判断できることの上下限を示す：Unique決定表の最小検査](#38-判断できることの上下限を示すunique決定表の最小検査)
- [39. 三種類の変更を分け、どこまで再利用できるかを検証する](#39-三種類の変更を分けどこまで再利用できるかを検証する)
- [40. 次の二つの小さな実装単位と、計画上の停止線](#40-次の二つの小さな実装単位と計画上の停止線)
- [41. 同じ業務判断を一件だけ追跡する：Source入場と判断の受理を分ける](#41-同じ業務判断を一件だけ追跡するsource入場と判断の受理を分ける)
- [42. Ruleの一致、業務適格性、実行許可は別の主張である](#42-ruleの一致業務適格性実行許可は別の主張である)
- [43. 次の独立Expectedへ渡す、有限な検証組合せ](#43-次の独立expectedへ渡す有限な検証組合せ)
- [44. 決定を確定するには、規則の範囲と入力の範囲を別々に確かめる](#44-決定を確定するには規則の範囲と入力の範囲を別々に確かめる)
- [45. 判断の説明は、実行した処理と開示できる情報に合わせる](#45-判断の説明は実行した処理と開示できる情報に合わせる)
- [46. 次の実装に渡す、二つの範囲の負例と合格条件](#46-次の実装に渡す二つの範囲の負例と合格条件)
- [47. 実装の到達点を更新する：内蔵Ruleから実Binaryまで（2026-11-15）](#47-実装の到達点を更新する内蔵ruleから実binaryまで2026-11-15)
- [48. 有限Unique決定表を、例示ではなく反例付きの領域検証へ進める](#48-有限unique決定表を例示ではなく反例付きの領域検証へ進める)
- [49. 次の最小の実装と、見落としてはならない負例](#49-次の最小の実装と見落としてはならない負例)
- [50. 決定表を一枚読み、重複と漏れを `tei validate` で報告する（2026-12-02、試験だけ）](#50-決定表を一枚読み重複と漏れを-tei-validate-で報告する2026-12-02試験だけ)
- [51. 記録に表を当てる：推論・決定グラフ・`tei decide`（2026-12-02、試験だけ）](#51-記録に表を当てる推論決定グラフtei-decide2026-12-02試験だけ)
- [52. 実DBの行に表を当てる（2026-12-03、試験だけ）](#52-実dbの行に表を当てる2026-12-03試験だけ)
- [53. 表からGoを生成し、生成物を実行して照合する（2026-12-03、試験だけ）](#53-表からgoを生成し生成物を実行して照合する2026-12-03試験だけ)
- [54. 決定の一覧を、業務専門家が読める形で出す（2026-12-03、試験だけ）](#54-決定の一覧を業務専門家が読める形で出す2026-12-03試験だけ)
- [55. 決定が答える範囲を業務の言葉で宣言する（2026-12-04、試験だけ）](#55-決定が答える範囲を業務の言葉で宣言する2026-12-04試験だけ)
- [56. 決定表を業務専門家が共有できる一枚のページにする（2026-12-04、試験だけ）](#56-決定表を業務専門家が共有できる一枚のページにする2026-12-04試験だけ)
- [57. 答えの型を宣言し、すべての答えを一つの契約で確かめる（2026-12-04、試験だけ）](#57-答えの型を宣言しすべての答えを一つの契約で確かめる2026-12-04試験だけ)
- [58. 一枚の表を、記録の集まりへ一度に当てる（2026-12-04、試験だけ）](#58-一枚の表を記録の集まりへ一度に当てる2026-12-04試験だけ)
- [59. 同じ条件を二度書いた行を、重複として名指す（2026-12-05、試験だけ）](#59-同じ条件を二度書いた行を重複として名指す2026-12-05試験だけ)
- [60. 決定グラフを、業務専門家が開ける図にする（2026-12-05、試験だけ）](#60-決定グラフを業務専門家が開ける図にする2026-12-05試験だけ)
- [61. 決定どうしの順序を宣言し、循環を名指す（2026-12-05、試験だけ）](#61-決定どうしの順序を宣言し循環を名指す2026-12-05試験だけ)
- [62. 順序の宣言を、一覧と図へ出す（2026-12-06、試験だけ）](#62-順序の宣言を一覧と図へ出す2026-12-06試験だけ)
- [63. 循環の検査が経路を数えないようにする（2026-12-06、試験だけ）](#63-循環の検査が経路を数えないようにする2026-12-06試験だけ)
- [64. 循環を `tei validate` へ届ける（2026-12-06、試験だけ）](#64-循環を-tei-validate-へ届ける2026-12-06試験だけ)
- [65. 決定の答えを、実DBを読む `tei view` の行に載せる（2026-12-06、試験だけ）](#65-決定の答えを実dbを読む-tei-view-の行に載せる2026-12-06試験だけ)
- [66. 共有するページに循環を載せる（2026-12-06、試験だけ）](#66-共有するページに循環を載せる2026-12-06試験だけ)
- [67. `after` の順序を評価へ使う経路の設計（2026-12-06、設計）](#67-after-の順序を評価へ使う経路の設計2026-12-06設計)
- [68. Studio に決定表を読み取り専用で表示する（2026-12-06、試験だけ）](#68-studio-に決定表を読み取り専用で表示する2026-12-06試験だけ)
- [69. `after` の先の答えを、この決定の入力として渡す（2026-12-06、試験だけ）](#69-after-の先の答えをこの決定の入力として渡す2026-12-06試験だけ)
- [70. 記録の集まりにも、順序の先の答えを渡す（2026-12-07、試験だけ）](#70-記録の集まりにも順序の先の答えを渡す2026-12-07試験だけ)
- [71. 表の順序を優先順位として使う `first` を足す（2026-12-07、試験だけ）](#71-表の順序を優先順位として使う-first-を足す2026-12-07試験だけ)
- [72. `first` を、生成したGoでも同じように下げる（2026-12-07、試験だけ）](#72-first-を生成したgoでも同じように下げる2026-12-07試験だけ)
- [73. 共有ページと指摘の言葉を、述べた方針に合わせる（2026-12-07、試験だけ）](#73-共有ページと指摘の言葉を述べた方針に合わせる2026-12-07試験だけ)
- [74. 複数の数値入力の被覆を、列ごとに証明する（2026-12-06、試験だけ）](#74-複数の数値入力の被覆を列ごとに証明する2026-12-06試験だけ)
- [75. `first` を、実DBの行を読む共有の評価器でも決める（2026-12-07、試験だけ）](#75-first-を実dbの行を読む共有の評価器でも決める2026-12-07試験だけ)
- [76. 二つの評価器が同じ答えを出すことを、試験で保つ（2026-12-07、試験だけ）](#76-二つの評価器が同じ答えを出すことを試験で保つ2026-12-07試験だけ)
- [77. `first` の表を、実DBから読んだ行へ当てる（2026-12-07、試験だけ）](#77-first-の表を実dbから読んだ行へ当てる2026-12-07試験だけ)
- [78. 表が、順序の先の答えをどの入力へ入れるかを書く（2026-12-07、試験だけ）](#78-表が順序の先の答えをどの入力へ入れるかを書く2026-12-07試験だけ)
- [79. 業務専門家が読むページと一覧に、順序と束縛を載せる（2026-12-07、試験だけ）](#79-業務専門家が読むページと一覧に順序と束縛を載せる2026-12-07試験だけ)
- [80. 順序を述べる表を、生成器が黙って下げない（2026-12-07、試験だけ）](#80-順序を述べる表を生成器が黙って下げない2026-12-07試験だけ)
- [81. 生成Goに出せない理由を、読者が読む場所に書く（2026-12-08、試験だけ）](#81-生成goに出せない理由を読者が読む場所に書く2026-12-08試験だけ)
- [82. 生成の可否の判定と、生成器そのものの一致を保つ（2026-12-08、試験だけ）](#82-生成の可否の判定と生成器そのものの一致を保つ2026-12-08試験だけ)
- [83. 業務専門家が読む「決定表の書き方」を一冊にする（2026-12-08、実測つき）](#83-業務専門家が読む決定表の書き方を一冊にする2026-12-08実測つき)
- [84. 実DBの読みで、当てなかった決定とその理由を告げる（2026-12-08、試験だけ）](#84-実dbの読みで当てなかった決定とその理由を告げる2026-12-08試験だけ)
- [85. 順序の先の答えを、実DBから読んだ行へ渡す（2026-12-08、試験だけ）](#85-順序の先の答えを実dbから読んだ行へ渡す2026-12-08試験だけ)
- [86. 同じ読みの HTML も、当てなかった決定を告げる（2026-12-08、試験だけ）](#86-同じ読みの-html-も当てなかった決定を告げる2026-12-08試験だけ)
- [87. 業務向けガイドに、当てなかった決定の読み方を足す（2026-12-08、試験だけ）](#87-業務向けガイドに当てなかった決定の読み方を足す2026-12-08試験だけ)
- [88. 束縛先の入力は、呼出し側の値を捨ててから前段の答えだけを読む（2026-12-08、試験だけ）](#88-束縛先の入力は呼出し側の値を捨ててから前段の答えだけを読む2026-12-08試験だけ)

- [89. `tei view` が、順序を述べる決定を前段と一緒に当てる（2026-12-08、実DBで実測）](#89-tei-view-が順序を述べる決定を前段と一緒に当てる2026-12-08実dbで実測)

- [90. 前段が答えない行が未決になることを、実DBで確かめる（2026-12-08、実DBで実測）](#90-前段が答えない行が未決になることを実dbで確かめる2026-12-08実dbで実測)
- [91. ガイドの二つの主張を、実物の `tei` で確かめる（2026-12-08、実測）](#91-ガイドの二つの主張を実物の-tei-で確かめる2026-12-08実測)
- [92. 前段が SQL NULL を読むとき、二つの決定が別の理由を述べることを実DBで確かめる（2026-12-09、実DBで実測）](#92-前段が-sql-null-を読むとき二つの決定が別の理由を述べることを実dbで確かめる2026-12-09実dbで実測)
- [93. 環の実DB実測が、ネスト呼出しの漏れという本物のバグを捕まえる（2026-12-09、実DBで実測・修正）](#93-環の実db実測がネスト呼出しの漏れという本物のバグを捕まえる2026-12-09実dbで実測修正)
- [94. 三段の鎖の実DB実測が、順序の遷移閉包の欠けを捕まえる（2026-12-09、実DBで実測・修正）](#94-三段の鎖の実db実測が順序の遷移閉包の欠けを捕まえる2026-12-09実dbで実測修正)
- [95. 四段の鎖と NULL の行が、鎖の残りの主張を実DBで確かめる（2026-12-09、実DBで実測）](#95-四段の鎖と-null-の行が鎖の残りの主張を実dbで確かめる2026-12-09実dbで実測)
- [96. 鎖の途中に環が埋め込まれた形が、閉包と循環検出の協調を実DBで確かめる（2026-12-09、実DBで実測）](#96-鎖の途中に環が埋め込まれた形が閉包と循環検出の協調を実dbで確かめる2026-12-09実dbで実測)
- [97. 二つの評価器を一つの意味へ束ねる — workspace は委譲する（2026-12-10、実装・全試験）](#97-二つの評価器を一つの意味へ束ねる--workspace-は委譲する2026-12-10実装全試験)
- [98. 記録と答えの型を共有型の alias にし、変換の層を消す（2026-12-10、実装・全試験）](#98-記録と答えの型を共有型の-alias-にし変換の層を消す2026-12-10実装全試験)
- [99. 決定表が、事実の導出を宣言し、記録から導いて答える（2026-12-10、実装・試験）](#99-決定表が事実の導出を宣言し記録から導いて答える2026-12-10実装試験)
- [100. 五段の鎖が、実DBの行で答えを渡す（2026-12-11、実DBで実測）](#100-五段の鎖が実dbの行で答えを渡す2026-12-11実dbで実測)
- [101. 判定と生成器の一致を、入力種別×方針×順序の全30通りで照合する（2026-12-12、試験）](#101-判定と生成器の一致を入力種別方針順序の全30通りで照合する2026-12-12試験)
- [102. 導出の未決理由と実評価範囲を、評価器から消費側へ失わずに渡す（2026-12-13、検収中の実装・試験）](#102-導出の未決理由と実評価範囲を評価器から消費側へ失わずに渡す2026-12-13検収中の実装試験)
- [103. 条件付き暦日入力（`if present`）を、既存の規則評価と実DBの規程例へ接続する（2026-12-13、実装・試験・実DB）](#103-条件付き暦日入力if-presentを既存の規則評価と実dbの規程例へ接続する2026-12-13実装試験実db)
- [104. 一枚の記録の答えを、業務の関係者へ渡せるページにする（2026-12-13、実装・試験・実測）](#104-一枚の記録の答えを業務の関係者へ渡せるページにする2026-12-13実装試験実測)
- [105. 決定表の読み取り専用投影を局所の目撃口から取得できるようにし、拒否を「空」と区別する（2026-12-13、実装・試験）](#105-決定表の読み取り専用投影を局所の目撃口から取得できるようにし拒否を空と区別する2026-12-13実装試験)
- [106. 業務ガイドの節番号を一意にし、番号の重複を検査で固定する（2026-12-13、実装・試験）](#106-業務ガイドの節番号を一意にし番号の重複を検査で固定する2026-12-13実装試験)
- [107. 鎖の答えと業務ページの答えが、実DBの同じ行で一致する（2026-12-13、実DBで実測）](#107-鎖の答えと業務ページの答えが実dbの同じ行で一致する2026-12-13実dbで実測)
- [108. 導出した入力を、業務ページに宣言された規則と値で載せる（2026-12-13、実装・試験・実測）](#108-導出した入力を業務ページに宣言された規則と値で載せる2026-12-13実装試験実測)
- [109. 記録の集まりを、一枚のページで検収できるようにする（2026-12-13、実装・試験・実測）](#109-記録の集まりを一枚のページで検収できるようにする2026-12-13実装試験実測)
- [110. 表のページにも導出を書き、宣言と評価の境界を試験で固定する（2026-12-14、実装・試験・実測）](#110-表のページにも導出を書き宣言と評価の境界を試験で固定する2026-12-14実装試験実測)
- [111. 実DBの行からも、宣言した規則で入力を導く（2026-12-27、実装・実DBで実測）](#111-実dbの行からも宣言した規則で入力を導く2026-12-27実装実dbで実測)
- [112. 真偽値の全組み合わせを、行と比べて証明する（2026-12-30、実装・試験）](#112-真偽値の全組み合わせを行と比べて証明する2026-12-30実装試験)

## 1. 結論：独立BRMSではなく、業務モデルに近接した分析機能

TEIでは標準データ型・標準表現型と型付き意味モデルからコードを生成する。このため、BRMSの条件評価や分岐実行だけを再実装する利点は小さい。追加価値の中心は、決定表の競合・網羅性・到達不能、ルール依存関係、判断理由、変更影響、ルール単位の回帰検証である。

Ruleをすべて横断する新しい実体型・汎用テーブルにせず、既存Data／Function／Business／Validation／Derivation／状態遷移／効果規則に付いた**判断や制約の参照可能な面**として扱う。Rule IDはSource上の同一性とテスト・診断のために利用し、所有者や認可、確定の正本を奪わない。

## 2. 意味上の分類と責任の境界

| 種類 | 既存の主な接続先 | 評価結果 | 意図せず起こしてはいけないこと |
| --- | --- | --- | --- |
| Constraint | Data / Validation | 適合・不適合・評価不能 | 不適合を自動修復・保存する |
| Derivation | Data / Function・Operator | 型付き値・NULL等 | 計算結果を暗黙に保存する |
| Decision | Function / Business / Data Script IF | 意思決定の値・複数値・未決 | 条件一致を実行許可に昇格する |
| Transition guard | Lifecycle / State | 遷移条件の評価 | 条件評価だけで遷移を確定する |
| Effect condition | Capability / Effect Rule（提案） | 効果を起こす条件の評価 | Provider実行・副作用を暗黙に行う |
| Authorization-related policy | 既存Host・AuthZ境界 | Policy上の判断候補 | 現時点のHost Grantを代替する |

Decisionが選択した「注文可」は、受理済みの業務判断であっても、実Provider操作の権限付与・DB commit・外部効果の成功ではない。候補・Accepted Meaning・Generated Artifact・実際の観測を分ける。

## 3. 書式はIFを基礎とし、決定表を糖衣表現として追加する

原則はData ScriptのIFと既存の型付きOperatorである。分岐数が少なければIFで十分。多条件・多数行・業務担当者による点検が必要な場合は、Markdownの表（大きいものはCSV/TSV）を選ぶ。通常Markdownの可読性を維持し、Mermaidは定義元か導出図かを図ごとに区別する。

次の表は**業務規則の例示であり、TEIに実装済みの構文ではない**。

対象：会員割引の判定。入力は会員区分（standard/premium）と購入額（JPY、0以上の十進数）。出力は割引率（%）。一致方針は unique。一致しなかった場合の扱いは別に明示する。

| Rule ID | 会員区分 | 購入額（JPY） | 割引率 |
| --- | --- | --- | --- |
| D01 | standard | 0以上・10000未満 | 0 |
| D02 | standard | 10000以上 | 5 |
| D03 | premium | 0以上 | 10 |

これは表示例であり、「0以上・10000未満」を受け入れるParser、列見出しのInput/OutputへのBinding、型・単位の宣言方法、行IDの安定化は既存Language Plugin／Operatorとの実証で決める。翻訳された見出しから型やRelationを推測確定しない。IFの意味が正本の場合は表を導出Viewにする。表がSourceの場合は表の行を正本にし、IFの生成物を並行して編集させない。

表の意味には適用範囲、入力と出力、行ID、一致方針、明示したdefaultまたはno-matchの扱いを関連づける。ただし独自DSLの構文や新規永続属性を先に固定しない。

## 4. 必要な一致方針は段階的に導入する

最初の縦断は**unique**のみを選ぶ。複数行一致は競合として診断し、一致なしは「許可」「false」「NULL」へ暗黙変換しない。必要に応じて後続で any（重複一致しても出力が同じ）、collect（複数結果を型付き集合にする）を追加する。

first（表の記載順）やpriority（明示した出力順位）は要件上の順序が必要な場合に限り、意味を表に明示して採用する。通常のIFの短絡・順序やEffectの段階を、決定表の一致方針で勝手に変更しない。Drools型のsalience／Agendaを標準にしない。

未取得・明示NULL・型不適合・空集合・失効した取得結果・No Match・複数Matchを区別する。入力が未取得でも、その入力を必要としない条件の結果は決められる場合があるため、無条件の全体停止ではなく、短絡と必要Read-setに従って評価可能性を判定する。

## 5. Decision Analysisが提供すべき検証

| 分析 | 最小の観測と停止条件 |
| --- | --- |
| Overlap | uniqueの複数行一致を具体例付きで報告。明示的な優先順位のない規則を行順で裁定しない |
| Gap | Enum・有限範囲など証明可能な入力領域の未網羅部分を示す。無限領域での未証明を「網羅済み」としない |
| Shadow / redundancy | 到達不能行、同一出力を重複する行、より広い条件に覆われる行を区別 |
| Dependency / cycle | 参照したField・Relation・Operator・他Decisionの有向グラフを作り、循環・未解決・粒度/時点/単位の不整合を示す |
| Effect boundary | pureな判断から保存・通知・他Ownerへの更新が漏れ出していないかを既存Effect検査と照合 |
| Change impact | Source・意味Revision・Operator版・Target生成器版の変更を区別し、影響するDecision／Function／テスト／生成成果物を示す |
| Explain | 判定入力（秘匿・開示に配慮）、利用したRule ID、結果、必要な根拠と未取得入力、Source位置、版を再構成できる |

最初は静的解析可能なEnum／数値区間の交差・包含と、固定Fixtureを使った実行時照合を優先する。一般式・正規表現・任意SQLの完全な充足可能性判定やSMTの全面導入は後回し。解析できなければ Unsupported / Unproven と明示する。

## 6. 説明・来歴・版

説明は診断やテストへ必要な最小情報を生成・保存できればよく、全実行の全入力値を強制記録しない。Source file、元byte span、安定した行ID、受理済み意味参照、Operator契約版、生成器版、World／Model／ArtifactのRevisionを区別する。実行時のRule traceには、公開可能な入力、実際の選択行、結果、利用したRead-setの状態を選択的に残す。

重要なのは「なぜこの結果か」と「なぜ別の行ではないか」を人間／AIの双方が辿れることである。AIが説明文や例外候補を生成しても、それはAccepted Meaningや実行Authorityにはならない。過去版と現行版の差分は、同じ入力集合で再評価した観測と、入力Data／依存Operator／Host Grantの変化を分ける。

有効期間とRule Packの独立配布は後続候補。期間規則を導入する際は業務適用日・記録時刻・取得時刻・評価時刻を混同せず、最新表への差替えだけで過去案件を再判断しない。まずはビルド済みArtifactと受理された意味Revisionの組で再現可能性を確保する。

## 7. 実行形態

既定はSource → Typed Meaning/Operator → 既存Generator → Go（必要な場合SQL/他Target）の直接コード生成。実行時に全Ruleをインタプリタへ送る独立BRMSは作らない。単一バイナリの利点を保ち、データ取得や外部作用は既存Provider／Host／Effect契約を通す。

変更頻度が高い大量のルール、事業部別配布、運用中に差替えたい判断が具体的に確認できた場合に限り、受理済みの型付き表をVersion固定で実行する軽量Evaluator／Providerを比較対象にする。これは意味・Grant・Target互換性の検査を飛ばせる「ホット更新」ではない。RETE/Phreak・Agenda、DMN/FEELフル実行、OPA/Regoの内蔵は標準機構としては採らず、必要性が実証された時だけPlugin方式で評価する。

## 8. Headless縦断の検証案（既存Ownerへ追加する小さなFixture）

| 対照 | 入力・変更 | 独立Expected |
| --- | --- | --- |
| T1 | standard、9999／10000 JPY | 0%／5%（境界一致） |
| T2 | premium、0 JPY | 10%。不要な他条件が未取得でも必要入力が揃えば決定 |
| T3 | 区分未取得／明示NULL／未知区分／負の購入額 | 未取得・NULL・No Match・Constraint不適合を区別し、暗黙許可しない |
| T4 | D04: standardかつ5000 JPY以上を追加 | uniqueのD02等とのOverlapを検出しSourceの両行へ戻れる |
| T5 | D02の閾値だけ変更 | Read→Meaning→生成Goの実差分→CLI結果→影響テストが一致。参照実装にGoへの委譲しかない状態を合格としない |
| T6 | 同一MeaningをIFと表から作る | 短絡、NULL、精度、結果、説明の同値性を差分検証 |
| T7 | Operator／Generator版・Data取得の鮮度を変更 | 意味評価・Artifact再利用・Evidence資格・現在権限を別々に判定 |
| T8 | Pureな判定結果でEffectを呼ぶ | 判断がtrueでも未認可の書込を起こさない。Receipt不明を成功としない |

T1〜T8は**今後の検証候補**でありPASSの記録ではない。生成Go結果と独立Expectedに加え、可能なら最小のReference Evaluatorまたは異Targetとの一致を比較する。通常tei CLIで先に試し、採用済み意味の判断・製品Providerの実Call・実Consumer受領とは別資格で判定する。

## 9. 既存計画への組込み順

1. **D0／整理**：Validation、Data Script IF、Derivation、Effect Rule、Operatorの現行意味と未実装の境界を棚卸し。重複するRule IRやParserを新設しない。
2. **D1／最小縦断**：一枚のMarkdown表または既存IF定義を既存型付き式へlowerし、Goの実分岐を生成する。CLI入力差分・Overlapping診断・Source rowジャンプ・独立Expectedを一件で確認。初期の一致方針はunique。
3. **D2／解析と説明**：有限領域のGap・Shadow、依存Graph、局所再検証、理由・版・Read-setの最小出力。既存Source Index・Revision・Evidenceへ接続。
4. **D3／Studio**：表、IF、Graph、説明Viewを同じ意味モデルから投影し、一意に特定したSource slotだけ局所Patchする。写真／会議テキスト／CSVからの抽出はAI候補としてReviewし、受理前に生成対象へ昇格させない。
5. **D4／選択的な高度化**：明示的な業務要求がある場合だけ、DMN入出力、別配布Rule Pack、時点別Decision、動的Evaluator、RETE／OPA相当のPluginを比較する。

D1はセルフビルドに有益な**第二の意味あるコード生成例**として使える。単一IFのGoへの委譲ではなく、表の変更が生成された分岐・診断・テスト結果を変えることが合格条件。新しい横断Gateは設けず、#1180/#2514/#2831/#4495等の既存Ownerと独立Expectedに接続する。

## 10. 外部BRMSから参照する点

- [OMG DMN 1.6（2026年9月正式版）](https://www.omg.org/spec/DMN/1.6/)：Decision Requirements Graph、決定表のhit policy、DecisionとProcessの分離を参考にする。2026年11月時点で1.7はbeta。TEIのDSLをDMN XML／FEELへ全面置換しない。
- [Apache KIE / DMN decision table](https://kie.apache.org/docs/10.0.x/kogito/)：unique/any/priority/first/collect等の意味の比較に利用する。TEIの初期実装ではuniqueのみとする。
- [Drools rule engine](https://docs.drools.org/latest/drools-docs/drools/rule-engine/index.html)：Working Memory／Agenda／salienceが必要になるのは、規則の結果が新しいFactを生み再評価が連鎖する場合。TEIの標準的なFunction/Decisionに必須とはしない。
- [Open Policy Agentの組込み方式](https://www.openpolicyagent.org/docs/integration)：Policy管理と判断呼出しの分離、Go・Wasm・RESTの実現方式の比較に使う。OPAの判断をHost GrantやTEI Meaning Acceptanceと混同しない。

## 11. 採用前に残す論点

表のInput/Outputと既存OperatorへのBind、列名の多言語表示、No MatchとErrorの契約、導出DecisionのID・出所保持、IF→表の可逆性、Target別生成の同値範囲、顧客固有の有効期間、実Provider Readの鮮度、AI候補の意味受理は未確定。設計候補の記載やReference試験だけで製品対応・Owner受理とはしない。


## 12. 他領域との整合：Ruleを新しい中心概念にしない

他の設計領域との照合から、ここでいう「業務ルール」は一種類の実行オブジェクトではなく、業務上の意味に対する問いの切り口と捉える。「割引率の選択」「売上金額の導出」「締め済み伝票の更新禁止」「組織上の承認条件」「在庫引当ての起動条件」は、見かけ上はすべてルールでも、意味を所有する場所と正本は異なる。

| 連携する領域 | 再利用する意味と責任 | 今回追加する価値 |
| --- | --- | --- |
| Everything is Data／標準構造 | Scalar・Table・Graph・Temporal等、RoleとOperator、Identity・Multiplicity・Presence | IFと表とグラフの意味の保存・照合 |
| DSL自己記述／Markdown | 少数条件はIF、多条件はMarkdown表、大表はCSV／TSV | 表の列の型付きBinding、行IDから原文への逆追跡 |
| Function Data Context／DB | 明示したRead FootprintとClaim Closure、実Providerの取得範囲 | 判定に必要なReadの十分性と部分取得の診断 |
| REA／三要素・Business | Resource／Event／Agent、責任・行為・物理的結果 | 判断とBusiness Action、事実の観測を混同しない |
| 組織モデリング | 組織関係・役割・委譲・時点、保護情報 | ルールの適用範囲と委任期間を検証 |
| Lifecycle／Effect | Guard、Capability、Effect・Receipt・補償 | 条件成立と業務効果の確定を分離 |
| Studio／SHO／Harness | 固定Subject・Source span・受理済み意味・局所Patch | 説明文・図・表・生成コードの根拠対応 |
| Build／Self-build | World／Model／Artifact Revision、Operator・Generator・Plugin版 | 意味変更と表示変更の再検証範囲を区別 |

各領域の意味上の正本は既存文書に維持し、本稿はRule Registryや別の汎用保存表を設けない。

関連文書：[明示Function Data Mapping](EXPLICIT_FUNCTION_DATA_MAPPING_AND_STANDARD_ROLES_2026-11.md)、[REA候補取込](REA_THREE_ELEMENT_CANDIDATE_INTAKE_2026-11.md)、[プログラム実行モデル](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)、[組織データ保護](ORGANIZATION_DATA_PROTECTION_BOUNDARY_2026-11.md)、[期間状態](PERIOD_STATE_SEMANTICS_DESIGN_2026-11.md)、[横断Consumer受入](CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md)。

## 13. 判断の最小意味契約：問いと入力の資格を固定する

決定表を解析するには行と列だけでは足りない。以下は既存定義から参照で組み立てる検収票の観点であり、新Canonical Schemaの定義ではない。

| 観点 | 検収する内容 | 不合格例 |
| --- | --- | --- |
| Decision Subject | 誰の何の判断か、Function／Business上の正確なIdentity | 同名の別判断を同一化 |
| Input | FieldのSemantic Ref、型・単位、Relation Path、粒度 | 注文金額と明細金額を同一視 |
| Scope | 組織・顧客・Tenant・対象集合・期間と前提 | 部門限定ルールを全社に適用 |
| Time | 業務適用日、参照時点、記録時刻、適用Rule版 | 現行ルールで確定済み過去案件を暗黙再評価 |
| Condition | 型付きOperator、NULL・欠損・短絡の意味 | SQL UNKNOWNを無言でfalseに変換 |
| Selection | Unique等、No Match、競合・例外の意味 | 行順による暗黙の優先 |
| Output | 型付き判断値と結果の意味。Effectは含めない | 承認可を保存済みと記録 |
| Provenance | Rule ID、元Source位置、Operator／Generator版 | 表の並べ替えで業務意味IDを変える |
| Data Completeness | 必要なField・Relation・時点と実取得範囲 | 一部取得を全件として不存在判定 |

意味の正本がIFならMarkdown表は導出View、Markdown表が正式Sourceなら生成IFは導出物とする。IFと表の二重編集を許さない。Mermaidの配置・表示順も優先順位ではない。まず既存の型付きExpressionとFunction/Data参照だけでどこまで意味を保てるか実証し、失情報が示されるまで新IRやGrammarを追加しない。

## 14. 評価結果と判断不能を混同しない

Decisionの評価では、値が確定した場合と決められなかった理由を分離する。以下は説明とテストの区分であり、全システム共通の永続Enumではない。

| 状況 | 判明したこと | 禁止する推測 |
| --- | --- | --- |
| Matched | 必要な入力が充足し、結果が確定 | Grant・Commitの成立 |
| No Match | 必要な範囲が揃い、該当規則なしと判明 | false・NULL・拒否への暗黙変換 |
| Conflict | Uniqueで複数行一致 | 行番号や取得順による裁定 |
| Insufficient Input | 欠損・未取得・非開示・partial等で未確定 | 該当なしと断定 |
| Invalid Input | 型・単位・精度・制約の違反 | 空文字・ゼロへの補正 |
| Unresolved Meaning | Source・Operator・時点・適用範囲が未確定 | 推測で正式Codegen |
| Evaluation Error | 計算／Providerのエラー | 正常な業務拒否と同一視 |

入力の明示NULL、missing、未取得、not found、空集合、partial、permission deniedも別々に保持する。

短絡評価では、ある入力が未取得でも別条件から結果が確定する場合には不要なReadを強要しない。ただしUniqueで一行が一致しただけでは、他行の一致可能性が残っている場合に確定とはしない。重複や否定・不存在を含むルールでは、Read Footprintを宣言した事実とClaim Closureが成立した証拠を区別する。RLS／LIMIT／SQL方言／精度／Collation／時点の差がある場合、Query pushdownとGo評価が同値だと仮定しない。

## 15. 適用範囲と例外の意味

BRMSに固有の実務価値として、例外規則と一般規則の重なりを検査する。

- 全社規則と特定事業所の規則が双方一致する場合、適用範囲が狭いというだけで例外を自動優先しない。優先関係が業務意味として明示・受理されている場合に限る。
- 上位組織への所属と、下位組織のルールを変更する権限は別物。組織図から承認権限や委任を推測しない。
- 適用対象が異なる場合は重複する条件式でも競合ではない。同一対象に重なる場合でも、Hit Policyによる一致処理と業務上の例外を区別する。
- 規則の改訂が例外を失効させる場合は変更影響として表示し、別OwnerのSourceを書き換えない。

D1の実装対象はUniqueだけに限定する。複雑な例外優先は候補解析までとし、先に数値salienceやルール順で裁定する一般Engineを作らない。

## 16. REA・組織・時点を伴う業務例

### 16.1 組織上の承認額

担当者の所属、委任期間、決裁上限、通貨、申請時点から承認可否を判断できる。ただし「承認可」は業務上の判断値であり、当該担当者の現在のHost Grant、承認操作の実行、外部Effect Receiptを代替しない。組織の異動前後、委任期間外、異なるTenantの反例を用意する。

### 16.2 税率・会計期間

旧年度の注文に適用した税率と今日の再見積りに使う税率は、参照したRule版、有効日、記録時刻、対象会計期間が違うことがある。確定済み伝票の値を現行ルールで自動書換えしない。税額の端数、負数、単位・通貨の演算は標準Operatorの契約が持ち、Target固有の丸めを決定表へ隠さない。

### 16.3 REA・三要素の判断

販売契約が成立すること、販売というEventが実際に起きたこと、在庫Resourceが更新されたこと、業務として完了を受理したことは異なる。現場のホワイトボード写真・会議・CSV・既存帳票から見つかった関係とルールは、原資料に紐付いたCandidateとしてレビューし、正式なData／Function／Business／三要素Relationへ暗黙昇格しない。

## 17. Studio・AIとの共同編集

各種資料から判断の条件・対象・結果・例外・時点を抽出し、出典位置と改訂版を保存する。AIが不足を補った部分は提案と明示する。既存IF・Validation・Derivation・Lifecycle・Effectへ対応づけたうえで、現行Shared Acceptance経路に従って正本へ変更を反映する。

Studioは独立のBRMS管理画面を先に作らない。通常の設計要素を選択し、その周辺に「規則」「適用例」「競合・漏れ」「判断理由」「影響する機能・テスト」を表示するContext Viewとして始める。CLI・AI Harnessには固定Subject、Source occurrence、Rule ID、依存範囲、現在Revisionを伝える。

編集する場合は一意のSource Slotを確認し、Markdown表の行移動・見出し翻訳・Graphのレイアウト変更を意味変更へ自動昇格させない。文章による説明は受理済みDSL・表の内容からほぼ直訳できる程度に、入力・条件・結果が業務水準で記述されていることを目標とする。SHOに設計書を出力する場合も候補と受理済みSourceの区別を維持する。

## 18. 判断根拠と変更差分を最小限に保持する

設計時にはSource span、Rule／Function ID、依存するOperatorの契約版、条件の集合関係を保持する。試験時には独立Expected、実際に必要だったRead-set、選択・非選択の理由、生成Artifactを照合する。実行時の診断は必要に応じて選択的に記録し、保護対象Fieldの値を無条件にログへ残さない。

次の変更を区別する。

| 変更の種類 | 原則として再評価する範囲 |
| --- | --- |
| 表の書式・配置だけ | Source位置・Viewの整合。意味は維持され得る |
| 条件・値域・適用対象 | 意味・判断結果・下流Function・Test |
| Data取得元・実取得範囲 | Claim Closure・取得品質・判断可能性 |
| Rule有効期間・Operator意味版 | 時点別評価・受理済み契約・生成物 |
| Generator／Toolchain版 | 意味同じでもArtifact再Buildと検収が必要な場合 |
| Host Grant／Consumer | 現在権限と開示資格。過去の意味受理は権限を与えない |

A→B→AとSourceが戻っても、World Fingerprint／Model Revision／Artifact Revision、現在Grant、過去Evidenceの資格を同一化しない。Graphの同名Node、多重有向Edge、論理Relation ID、描画IDを区別する。Edge反転は意味変更、配置変更は原則として表示変更である。

## 19. 段階的検証に追加する反例

以下のX01〜X10は、既存T1〜T8を補う未実行のExpected候補である。独立Expectedと試験実行結果の正本は#1180／#2514等へ戻す。

| ID | 対象 | 独立Expected／負例 |
| --- | --- | --- |
| X01 | IFとMarkdown表の投影 | Scope・NULL・Hit Policy・出力の意味が一致。二重正本を作らない |
| X02 | 閾値を9999から10000へ変更 | 実Go生成分岐と結果が対応して変わる。既存Go関数への単純委譲では不合格 |
| X03 | 重複行／Gapを追加 | Conflictは両Source行、Gapは具体的な入力反例を示す。証明不能は未証明 |
| X04 | 部分取得・RLS・NULL・No Match | 真の該当なしと情報不足を区別。空集合から全母集団の不存在を証明しない |
| X05 | 所属・委任・時点の変更 | 業務判断と現在Host Grantの区別。Decision=trueだけでは更新なし |
| X06 | 旧版ルールによる過去案件の再現 | Rule版・適用日・入力Data・Artifactを固定して比較。過去記録を上書きしない |
| X07 | 行順・Graphの辺・レイアウト変更 | Uniqueは行順で意味不変。Relationの向き・ID・多重性は保存する |
| X08 | Source／Operator／Generatorの差替え | 意味評価・Build再利用・Evidence・現在Grantを別に判定 |
| X09 | 写真／ExcelからAIが例外を追加 | Candidateは原資料に紐付け、受理前に正式生成物へ混入させない |
| X10 | CLI／Plugin／Provider／Consumer | 実生成コード・実Provider・独立Consumerを別段階で検収。Mock成功の転用禁止 |

## 20. 実装順序と撤回条件

- **D0**：現行Data Script IF／Validation／Derivation／Effect Rule／Operator／Queryの意味と未実装を棚卸し。別のRule ParserやRule Engineを作らない。
- **D1**：小さなMarkdown表またはIFから既存の型付き意味へ接続し、実Goの条件分岐を生成して通常のCLIで実行する。T1〜T4とX01〜X04、競合行のSource位置を検証する。単なるGo Delegateは不合格。
- **D2**：既存Source Index・Graph・Revisionで依存・理由・差分・入力充足を示す。X05〜X08を用い、証明可能と未証明を分ける。
- **D3**：Studio・SHO・Harnessから同じ意味へ到達し、読取専用投影から一意Slotの局所Patchへ進む。X09〜X10を追加する。
- **D4**：具体的な要求と実測が得られた場合のみ、事業部別Rule Pack、有効期間付き動的評価、DMN連携、SQL pushdown、RETE／Phreak・外部Policy Providerを比較する。

決定表を導入しても既存IFより不透明になる、型付きOperatorに意味が降りない、Sourceと生成Artifactが追えない、IFと表の二重正本を避けられない場合は、その抽象を一度撤回して既存の表現に戻す。必要な意味のLossが具体化した範囲だけ再設計する。

全体P0であるTEI CLIからの意味あるGo生成、PluginのTEI-native生成範囲の拡大、Studio Stage1→Stage2セルフビルド、通常製品CLI→実Provider→独立Consumerを維持する。新しいHard Gate／Host／Rule Server／中央結果保存表は先行採用しない。

## 21. 正本と検証状態

本稿の§12〜20は、他領域の既存設計を接続した**未採用の横断設計・未実行の検証計画**である。Rule／Decisionに関する正式なSemantic Role、DSL Grammar、共通API、公開Result Enum、生成Go実動作、SQL・Java同値、Studio編集、Owner意味受理を主張しない。各種の意味・権限・業務効果の判断は、そのSourceとOwnerの既存ADR・Issueを正本とする。


## 22. 実装の再出発点：mainに存在するGraph／Rule→Go参照実証を活用する

2026-11-15時点の現行mainを読み直すと、BRMS周辺の議論で先行実証とみなすべき対象が明確になった。今後は**存在しない新しいParser／Rule Engineを最初から作る計画**ではなく、既存の実コードを限定的な比較基準に固定して、正式なTEI意味・製品経路へ持ち上げる計画とする。

| 確認対象 | mainに存在すること | 現在まだ主張できないこと |
| --- | --- | --- |
| 参照Reader | reference/tei-md-graph-reader/graph.goが限定的なNode／Edge表を読み、重複・曖昧参照・原文位置を検査する（PR #4722統合） | 正式なMarkdown Language Plugin、一般Graph文法 |
| 参照Rule | rule.goが「算定規則の定義」の一行を読み、起点・終点条件を厳格に選択する（PR #4729統合） | 一般の決定表、複数Rule、Unique／Anyの本格的Hit Policy |
| 条件分岐のGo生成 | GenerateGoが実際のe.from／e.to判定を生成し、Go子Processで結果を検証する | 型付きAccepted Meaningからの正式Target Generatorによる実生成 |
| 同じ生成Binaryの動作 | rule_test.goがビルド済みBinaryのSHA-256不変を確かめつつNode IDを変えて複数回呼ぶ | 製品tei CLIのFunction Entry／選択Provider／独立Consumer |
| Source位置の照合 | sourceindex_bridge_test.goでRangeFromOffsetsと元byteのFingerprintを照合する | Source IndexへのSemantic Role／Rule意味Referenceの正式登録 |
| 未接続を明示する境界（当時の記録） | 旧`tei_md_source_guard.go`による全面拒否から、現行は`rule_authoring_markdown_loader.go`で明示選択した内蔵Rule／Data表Readerを許容。未選択や未対応のSourceは拒否する | Graph／Windowと外部Language Pluginの正式入場、および一般Decision Tableの意味受理は別 |

実証対象の固定例はtestdata/tei-md-graph/baseline.tei.md等の6入力。表示名が同じNode二つ（n-1／n-2）、同じ端点を持つ二つのEdge（e-1／e-2）、辺の反転、Ruleの起点→終点切替、表示図だけの変更を区別する。期待値はindependent-expected.candidate.jsonで**提案用**と明示され、#1180／#2514で正式な独立Expectedを受理した証拠にはならない。

Source Index橋渡し試験の合格は「元byte位置の共有」を示すだけである。NewArtifactは*.tei.mdを現時点では一般のmdとして分類し、接尾辞からRoleを確定しない。Workspace選択・Language Plugin／Role・受理済みMeaning・製品Generator・実Provider・独立Consumerへの接続が次の本当の欠落部分である。

既存の[Graph Reader参照実装（main統合済み）](https://github.com/hat47x/tei-platform/blob/main/reference/tei-md-graph-reader/README.md)、[固定6入力](../../testdata/tei-md-graph/README.md)、[正式Reader接続検討PR #4704](https://github.com/hat47x/tei-platform/pull/4704)、[製品完成計画](../workstreams/PRODUCT_COMPLETION_PLAN.md)を参照する。PR #4704は当時の設計検討であり、現行の内蔵`tei.rule-authoring/v0`実装・製品回帰（#4890／#4900）とは時点と対象を分ける。

## 23. D1を二つの資格に分解する：限定Referenceと製品への接続

前節までの「D1で決定表→Go」という記述は、現在の参照成果と未達の製品要求を一つの達成表示にまとめないため、次のように分けて運用する。これは新しい全体Gateではなく、既存#2621／#988／#1180／#2514／#4495の受入票を並べる**検査順序**である。

| 縦断点 | 最小の実装差分 | 合格証拠 | 非Claim・棄却条件 |
| --- | --- | --- | --- |
| R0：限定Reference | 一行RuleとGraph候補から実Go制御を生成 | 既存テスト：Rule／Edge変更でGoのif／結果が変化。表示だけならGo不変 | 汎用決定表や正式Meaning／製品Go生成の成立ではない |
| R1：Workspace選択 | Workspaceが明示選択した*.tei.mdとLanguage／Role／Provider選択を束縛 | 対象Source byte・Role・選択理由・固定版を同じ試行で提示。未知Roleは拒否 | 拡張子のみで受理、TEI_MD_PARSER_UNBOUNDの無差別解除 |
| R2：Meaning参照 | 限定Reader候補を既存Role・Typed Expression・Graph Relationへ位置付きで対応させる | n-1／n-2、e-1／e-2の別IdentityとRule条件・対象Scopeを保存 | 表の自然文、Graph表示ID、行順から新しいMeaningを推測 |
| R3：生成物を実消費 | 製品Generatorが選択済みMeaning・Operator契約・Toolchainを実消費しGoを生成する | 元Ruleの変更→実Builder入力→生成条件→ビルドされたArtifactを同一Attemptで照合 | 別のReference Generatorの成功を製品Buildへ転用 |
| R4：実製品入口 | 公開Function Entry・通常tei CLIと独立Consumerが同じ実選択Providerへ到達 | 実ロードArtifact／実Call／型付き結果を独立Expectedと比較 | CLI見かけの成功、Mock、ReferenceExecutorの結果で代替 |
| R5：セルフビルド | Plugin自身のRule／Graph・Operator部分をTEIによって再生成する | Stage1→Stage2の実ビルドと生成意味部分の増加・手書きGo委譲部分の減少を観測 | 偽再入、静的Goデリゲートだけの増加 |

最初の次PRはR1〜R2の**一Subjectだけを確実につなぐ**ことを優先する。R3以降は既存Generator・Product CLI・Plugin受入Ownerと統合し、独立Runtime／Rule Registry／新しい公開CLIコマンドを先に作らない。R5をStudio全体のセルフビルドの代替証拠にしない。

参考：R0の条件切替は技術的なIF生成が可能なことを示すが、まだ一般的なUnique決定表の競合・網羅性を検証してはいない。この区別を設計文書と計画で一貫させる。

## 24. 最初のDecision Analysisは有限で説明可能な領域に限定する

R1〜R3と並行して準備する次のBRMS固有の意味実装は、**有限な区分と区間条件を持つ小さなUnique決定表**とする。最初から推論エンジン・全FEEL式・SMT・RETEを実装しない。

例えば会員区分がstandard／premiumの二値、購入額が0以上のJPY十進数である場合、決定表の三行は、(1)standardで金額が10000未満、(2)standardで10000以上、(3)premiumですべての非負金額、とする。出力は順に0%／5%／10%。ここにstandardかつ5000以上の重複行を加えれば、UniqueのOverlapとなる。

この例が検証する対象は、条件の抽象構文、型・単位、範囲、Scope、一致方針、No Match、Rule ID・元byte位置、生成Goの振る舞いに限る。上記の日本語表現を汎用パーサーが読めることはまだ要求しない。既存型付きExpressionへ手で明示Bindした限定Fixtureから始め、Source側の一般化は必要なLossが確認されてから行う。

| 解析 | 提示する証拠 | 限定すべき主張 |
| --- | --- | --- |
| Overlap | 条件の交差に属する具体的な入力例と双方のRule ID | サンプリング一致は網羅的な競合検出ではない |
| Gap | 明示した入力Domain内で未選択となる具体的な入力例 | 無限・未知Domainでは未証明 |
| Shadow／Redundant | 到達不能の条件・包含関係と、同一結果の冗長条件を分ける | 一致結果が同じだけで行削除を許さない |
| Explain | 当該入力でなぜ選択されたか、他行の排除が証明できるか | 成立した一行だけでUnique確定とはいえない |
| Invariant | 行順・Markdown配置のみの変更では意味／生成結果が不変 | Firstを採る判断では行順は意味に含まれる |

「完全な網羅証明」「未検査」「検査した範囲では反例なし」を区別する。未取得入力が別の行を成立させ得るなら、先に一致した一行があってもUnique判定は未確定とする。否定条件・0件条件については、Read Footprintが要求を示すだけでClaim Closureの証拠にはならない。

## 25. 競合の二種類と、解消の進め方

ルールの「競合」を単なる機械的なエラーとだけ捉えず、次を区別する。

1. **意味の定義として許せない競合**：Unique決定表の重複、型矛盾、循環、同じ業務Subjectへの不整合なBinding。これはSource上の反例として報告し、暗黙の行順・優先順位で実行しない。
2. **業務上の論点としての競合**：組織間の例外、価格政策・安全・納期の優先、異なる関係者の判断基準の相違。Business／SUIで論点や解決候補として整理できるが、その議論をRule実行の自動裁定と同一視しない。

後者では、生成AI・SUIのKJ法・SEIのOntology／文化的文脈による探索も許容する。**一律に人間の判断待ちにしない**。現在受理済みの業務規則と十分なEvidenceから一意に導出できる解決なら、既存の決定的な評価・検証経路で自動処理できる。一方、新しい価値判断・新規の優先順位・権限変更が必要なら、Ownerの既存受理経路を通す。AIの提案だけで実行資格を獲得しない。

この区別により、BRMSのRule ConflictとSUIのDecision Tensionが相互補完できる。ただし新しいDecision Repository／承認サーバーを生やさず、元Source・Issue・Review・Candidateの既存の管理方法を再利用する。

## 26. 変更影響・理由・Target同値の厳密な境界

R0の限定Refで成立した「Mermaid配置だけの変更では生成Go byteが不変」と、製品全体で必要な「Source・Rule・Operator・Builder・Plugin・Consumerが同じ資格で結ばれる」は別の検証である。

変更分類を次のように扱う。

- Source byteのみの変更：元PositionやEvidence再検査の必要性がある。意味・Artifactまで常に失効させるわけではない。
- Rule条件・Relation方向／多重性・時点・Scopeの変更：受理済みMeaningと下流Function／Test／説明を再照合する。
- Generator／Toolchain／Plugin版の変更：Meaningが変わらなくてもBuildの同等性を別に検査する。
- SQL／NoSQL Dataの変更・取得範囲縮小：生成コードが不変でも判断に必要な入力が揃ったとは限らない。
- Host Grant／Audienceの変更：過去の判断結果が同じでも、現在の操作・開示資格は再確認する。

同じモデルをGoとSQLへ展開する場合、両Targetで真偽の扱い・NULL・Decimal／単位・Collation・集合の重複・順序・期間・Read Closureが等しいことを個別の反例で確認する。実装の最適化によるSQL pushdownが追加のRead／Effect権限を作らないことも確認する。Referenceの一致はこの同値性の証明に含めない。

## 27. 次の実装と計画への具体的引渡し

| 実装差分 | 最初の対象／証拠 | 担当する既存Owner |
| --- | --- | --- |
| 1. 正式Source接続の最小一件 | 既存Graph／Rule六入力からbaseline一件を選び、明示選択→Source Index→Role→Meaning参照まで | #2621／#988／#3030／#2495 |
| 2. Target生成での実消費 | Rule条件とEdge向きの変更が実Go分岐・生成物・独立Expectedへ伝わる | #1121／#1180／#2514／#2600 |
| 3. 一枚のUnique決定表 | 2区分×金額区間のOverlap／Gap／No Match／入力不足を反例付き検査 | #988／#1637／#1180／#2514 |
| 4. Product Function／実Provider | 公開pure Function Entry→実Go Provider→通常製品tei CLI→独立Consumer | #4495／#4502／#2586 |
| 5. Ruleと組織・REAの結合 | 実Relation Key・partialと0/1/複数候補を区別し、Rule意味受理と現行Grantは別 | #2506／#3394／#4490 |
| 6. TEI-native PluginとStudio | 手書きDelegateの縮小、Stage1→Stage2、Rule行・生成分岐・説明への同一Subject追跡 | #2831／#4583／#1124 |

実組織の正のRelation候補・partialの10例については[PR #4737](https://github.com/hat47x/tei-platform/pull/4737)にテスト候補がある。ただし検証対象は合成Rowsetであり、承認業務Ruleの受理や実DBの取得完全性を証明しない。BRMS側でこのFixtureを無断に「承認ルールが動いた」証拠へ昇格させない。

まず**1件の実Sourceを正式に解釈し、既存の型付き意味と実Generatorへ橋渡しする**ことが次の価値の高い差分である。決定表の行数やRuleの機能一覧を増やすより、現行製品へ到達した範囲を広げる。対応するSource・実Builder入力・生成Goの分岐・独立Expectedが確認できない場合には、その段階は未達と記録する。

## 28. 現時点で更新する判断と未受理事項

前回の「D1のGo生成は未実装」という一括した言い方は不正確となった。**限定ReferenceのGraph＋一行Rule→実Go生成→別Process実行はmainに存在する**。一方、一般決定表のUnique検査、正式Markdown Language Plugin、受理済みRule Meaning、製品Generator／Go Provider、CLI／Consumer、Studio Self-buildへの接続は未実装または未受理である。

本稿§22〜27の作業内容は、既存の開発計画・Ownerへ加える接続案であって、製品機能の採用・意味受理・新しい全体Gateの導入ではない。Referenceでできたこと、正式Sourceへつないだこと、生成Artifactを使用したこと、製品Consumerが受領したことを、同じ「対応済み」にまとめない。


## 29. 直近の実装提案との役割分担：S0を重複させない（2026-11-15）

[main統合済みの後継PR #4751](https://github.com/hat47x/tei-platform/pull/4751)（旧PR #4745）は、Managed Rootを宣言した一時Workspaceに固定Graph／RuleのMarkdownを置き、既存のManifest解析・Pinned Root・Read・Source Indexと照合する**テスト専用のS0予備検証**である。実Loaderの `TEI_MD_PARSER_UNBOUND` はそのまま拒否し、Sourceの追記後には古いIndexのFingerprintが不一致になることを検査する。実際の製品Frontend選択やLanguage／業務Meaning Roleの受理を行ったものではない。

[PR #4730](https://github.com/hat47x/tei-platform/pull/4730) は製品完成計画でS0→S1→S2を担当する。[PR #4704](https://github.com/hat47x/tei-platform/pull/4704) は正式Markdown Readerの境界を担当する。[PR #4725](https://github.com/hat47x/tei-platform/pull/4725) は限定Readerが長いFence／チルダFence／インデントコード／裸Pipeを誤解釈する負例を扱う。いずれも独立したPRの審査・CI・Owner検収が必要であり、この文書に同内容のReaderやテストを複製しない。

BRMS側の次の作業は、S0の合格後に**固定したRule IDと元条件セルのSource spanを既存の型付きOperator／Function意味へ結び付ける一件**とする。Source Indexの `Role`（原文の位置・参照上の役割）と業務的なMeaning Role（判断の意味）は別に扱う。接尾辞 `*.tei.md`、元byteが一致すること、Referenceに条件が存在することだけを根拠に、後者が採用されたとは判断しない。

[PR #4748](https://github.com/hat47x/tei-platform/pull/4748) はGeneratorの契約上、**生成したGo／TypeScript等が実際に後続のBuild Sourceとして読み取られたか**と、生成物が手書きGoに処理を委譲しただけでないかを区別する。BRMSのRule変更→生成されたif式→実Build Artifact→実Consumerの対応も、既存のGenerator／Build Evidenceを利用して測る。既存BuildGraphEdgeの名前だけで「生成Sourceが実利用された」とは推測せず、第二Build Runnerや別のRule Generatorを追加しない。

| BRMS側で確認する最小例 | 必要な根拠 | 正常に見えても不合格となる例 |
| --- | --- | --- |
| 固定のRule条件「起点→終点」を変更 | 同一元Source・意味参照・実生成Goの比較 | Reference Generatorだけ変わり、製品Builderの入力は旧版 |
| 呼出しNodeを変更 | 同じBinary Digest、異なる引数とResult | 入力変更のたびにGoを再生成して結果を固定 |
| Markdownの図・文章だけを変更 | 意味ID・Dependency Closureの比較と元byteの改訂記録 | byte一致を意味の再受理と混同、説明変更を無視して古いProvenanceを流用 |
| Rule表をFence・引用・未選択Rootに置く | 明示Scope、Parser選択、原文位置、拒否理由 | サンプル中の表を有効な業務ルールへ昇格 |
| 条件に必要なRelationの一部が未取得 | Read Footprintと実ProviderのClaim Closure | 取得できた結果が0件というだけでNo Matchと確定 |

実装の順は「Manifest上の候補を読めた」→「選択Frontendで正式に意味を構成した」→「実Generatorがその意味を使った」→「製品Consumerが実Artifactを使用した」であり、どれも前段の成功だけでは認定しない。次の実装PRにこの五つの例を一括必須とするのではなく、各Ownerが該当段階の独立Expectedへ戻す。

## 30. 最初のUnique決定表に必要な、検証できる判断条件

Hit PolicyをUniqueとしたときは、**値が一つ返ったこと**と、**一致する規則が厳密に一つだと確かめたこと**を区別する。Ruleの定義が正しいか（静的検査）、現在の入力で判定できるか（動的検査）、その判定を操作の許可に使ってよいか（Host資格）も別である。

| 入力・Ruleの状態 | 判断上の結論 | 留保・反例 |
| --- | --- | --- |
| すべての入力が揃い、一行だけ成立、他の行はすべて不成立 | Matched。選択したRule IDと理由を示せる | 作用がCommitされたことは意味しない |
| 二行が成立し、両行の出力値も同じ | Unique違反のConflict | 同じ値なので任意の一行でよいとはしない |
| 一行が成立するが、他行の条件を決めるFieldが未取得 | Insufficient Input | 他行も成立する可能性がある。Uniqueを確定しない |
| 必要な入力が揃い、どの行も不成立 | No Match | Decision契約が拒否・未設定などへどう写すかは別に宣言 |
| すべての入力を取得し、既知の範囲で不足なく検査した | その明示Domain内での網羅・競合を検証 | Domain外や未知のTenant／時点へ証明を拡大しない |
| 取得可能範囲にRLS・LIMIT・部分取得がある | Claim Closureが足りなければ判断未確定 | 0行を全母集団における不存在へ昇格しない |
| Ruleが適用される時点／Operator版が未確定 | Unresolved Meaning | 現行版・行順・既定TZを推測で補完しない |

有限な区分・十進数の閉／開区間から開始し、OverlapとGapには具体的な反例の入力を出す。静的に証明できなければ「未証明」と表示し、検査した入力集合で重複が見つからなかったことを「全域で競合なし」と書かない。最初の実装では、この範囲に限定する方が万能推論よりも実際の検収が容易である。

DMNは参考規格とし、現行正式版は[OMG DMN 1.6](https://www.omg.org/spec/DMN/1.6)、1.7は[Beta](https://www.omg.org/spec/DMN/1.7/Beta1)である。ただし、今回のUnique・Gap・Overlapの限定検証はDMNへの完全準拠、FEELの包括的な型変換、DMN XMLの入出力を採用する根拠にはしない。

## 31. この設計から次の作業へ渡すもの

1. **S0のOwner**：main統合済みPR #4751のManifest／Pinned Source試験とPR #4704の正式Reader接続を比較し、「Readできた」と「解釈できた」の差を明示する。重複Parserを作らない。
2. **意味と生成のOwner**：固定Rule条件のSource span・選択済みMeaning・Operator・実Build Sourceと生成Goのifを結ぶ一件を検収する。Generator契約はPR #4748の主張と突き合わせる。
3. **Rule AnalysisのOwner**：既存#988／#1637／#1180／#2514に、一枚のUnique決定表に対する「同じ値の二重一致」「一行成立＋別行判定不能」「真のNo Match」「適用範囲限定」の反例を渡す。
4. **製品CLI／セルフビルドのOwner**：通常tei CLI→実選択Provider→独立Consumerと、Plugin自身のTEI生成範囲の増大を別に検収する。S0テストやReferenceのGo子Process成功を製品完成の証拠にしない。

**採用境界**：本節の#4751はmain統合済みであり、その他のPRは確認時点の進行中候補であり、正式意味・Rule API・公開CLI・新しいRule Result Enumを採用済みにするものではない。判断を説明する出力は既存Operation／Source／Evidenceから生成する投影として扱い、第二の正本にしない。全体P0、Go単一バイナリ、外部Hostへの成果物配置、Studio Stage1→Stage2という基本方針は変更しない。


## 32. 部分観測のもとで、何が証明できるか（組織・REA・Queryからの統合）

決定表の「Matched」「Conflict」「No Match」と、Relationを検索して得た「候補が存在する」「候補が一人だけ」「候補がいない」は、同じ判定ではない。ただし、どちらにも**部分的な正の証拠と、全域についての結論は非対称**という共通性がある。

- ある対象について必要な条件をすべて満たす二つの異なるRule行が現に証明できれば、Unique違反は確定できる。他の行の取得が不完全でも、すでに証明できた二行の競合は消えない。出力値が同じでもUnique違反である。
- 一行の成立が証明できても、それだけでは「一致は唯一」といえない。他の行について未取得の条件が残れば、二行目が成立する可能性を排除できない。
- 一致行が観測されなくても、Ruleの明示Domainと必要なInput／Relationが充足しなければNo Matchを証明できない。空集合や0行の取得結果を、全対象に関する不存在証明に流用しない。
- 組織のRoleAssignmentとResponsibilityを結ぶ例では、異なる二人への正のRelation経路が揃えば「構造上の候補は少なくとも二人いる」と証明できる。一人に二本のOccurrence経路があるだけなら、人物を二人と数えない。さらに「承認可能な人が二人いる」という業務結論には、必要な不適格条件・適用時点・委譲・現行Grantの別の検証が必要である。
- Rowsetが読み終わっていること（FullyRead）と、対象母集団に対する取得完全性が証明されたこと（Claim Closure）は別。実ProviderのCoverageUnestablishedを、Rule評価側でCompleteへ補正しない。

したがって静的・動的解析では、少なくとも**成立が証明された条件、成立しないと証明された条件、なお成立し得る条件**を区別して説明する。これらは検査時の観点であり、共通の永続Enumや別のRule Result Schemaを新設しない。

| 観測 | 論理上の結論 | 保留すべきこと |
| --- | --- | --- |
| 完全に確かめた異なる二行がともに一致 | UniqueのConflictは確定 | 他行を含めた一致件数の全数 |
| 一行は確実に一致、別行は入力不足 | 少なくとも一行は一致 | 一致は唯一かどうか |
| すべての行について不成立を確認、必要Domainも確定 | No Matchを確認可能 | そのDomain外・他時点への一般化 |
| 部分取得から二人分の正のRelation経路 | 構造候補の少なくとも二人を確認 | 業務適格性と全候補人数 |
| 同一人物への複数経路 | 経路は複数、人物Identityは一人 | 同一性の異なる人物が追加で存在しないこと |
| 非出力Field／NOT EXISTS条件が未取得 | 業務判断に必要な情報が未充足 | 適格候補の確定、権限、業務効果 |

この非対称性は決定表・組織モデル・SQL／NoSQL検索に共通するため、BRMS専用の新しい存在判定Engineを実装せず、既存のFunction Data Contextと独立Expectedに試験を返す。参照：[高度組織C1の検討PR #4622](https://github.com/hat47x/tei-platform/pull/4622)、[組織Relation候補試験PR #4737](https://github.com/hat47x/tei-platform/pull/4737)、#4490（実二時点Query）、#2506（Function Context）、#1180／#2514（独立Expected）。

検証候補は、X13「partialでも二行の完全な正の一致でConflict確定」、X14「FullyReadでもCoverageUnestablishedならNo Matchを確定できない」、X15「同一Personへの二Occurrenceを二人としない」、X16「非出力Fieldの否定条件が未取得なら適格判断を保留」とする。既存Test／Expected Ownerへ渡し、この文書に別の試験正本を置かない。

## 33. BRMSの業務説明と早期シミュレーション：同じSourceから導出する

業務担当者が読む規則は、単なる条件式の羅列よりも「何を対象に、どの時点の、どの事実を使い、何を決めるか」が分かることを優先する。そのため、IF・Markdown表・GraphのSourceには、**判断対象、入力の意味・取得範囲、適用条件、出力、該当なし・情報不足・例外の扱い、必要な後続操作**を、ほぼ直訳できる水準で記述する。Goの型・struct・実装上の分岐命名はDSL表層へ露出しない。

既存のData／Function／BusinessとそのSourceの参照から、次を派生させる。

1. **業務説明**：入力条件と適用範囲を原文位置へ戻せる自然な文章。未定義の運用手順・優先順位をAIが追加した場合はCandidateとして区別する。
2. **決定表の診断**：Overlap／Gap／No Match／未取得の判断不能。静的に検証できるDomainと実行時に必要な取得資格を区別する。
3. **契約に基づくテストパターン**：境界値・NULL・partial・重複・有効日・Rule版を独立Expectedとして既存の検証経路へ提出する。テスト表の内容を業務意味の第二正本にしない。
4. **早期シミュレーション**：外部部品がまだ未実装なら、TEI内で公開する契約とTODOを示し、契約に適合するMockで値と遷移を試す。Mockの成功は実Provider呼出し、実DB commit、外部Effect Receipt、製品Consumer受領とは区別する。
5. **成果物への生成**：Accepted Meaningと選択されたOperator／Generator／ToolchainからGo等へ展開し、実Builderがその生成Sourceを読み取ったことを検証する。生成したデータを手書きGo関数へ渡すだけでは、Ruleの実装をTEIが生成したとはいわない。

これは新しいSimulation Engineや形式証明処理系の採用ではない。Lean風の契約、テストパターン表、実Goの検証は、検証する責務と既存の実装範囲に応じて使い分ける。SHOで説明文や設計書を作る際には、Accepted Meaningから導いた記述と未受理の補足案を分ける。SUIで議論したRule例外や価値判断の候補も、既存Review経路へ戻した後でのみ正式Sourceに反映する。

**次の最小の実装差分**は次の順とする。S0のManifest／Pinned Source予備検証はmain統合済み#4751として再実装しない。先に既存#2621／#988の正式Frontend選択・Reader・Meaning Bindingへ一Ruleを接続する。続いて実Generatorがその型付きRuleを消費した証拠を#4544／#4748で照合する。Unique決定表のX13〜X16はこの接続と独立に有限Fixtureで準備できるが、正式製品経路への統合と同一の達成表示にしない。

[宣言的構文の製品接続PR #4756](https://github.com/hat47x/tei-platform/pull/4756)のSource／Meaning／Generation／Execution／Provenance・Reuseという資格分離とも整合させる。表・Graph・IF・SQLを一つの文法へ統合する必要はない。業務意味を保った表層ごとの解釈とTargetごとのコード生成を優先し、共通Rule Runtimeや第二Source Indexは設けない。

**採用と検証の現在性**：本節は設計・引渡しの案であり、一般Unique決定表の実装、製品Readerの受理、Go／SQL／JavaのTarget間同値、実Provider、Desktopセルフビルド、Ownerの意味受理を新たに証明するものではない。再利用するEvidenceはそのProducer・Artifact・Source Revision・試験Scope・現在の資格とともに確認する。
## 34. 判断の出典から実行まで：「同じ規則で動いた」を何で確かめるか（2026-11-15）

mainへ統合された[Graph／Rule候補構造指紋 #4758](https://github.com/hat47x/tei-platform/pull/4758)は、限定Readerが解釈したNode ID集合、Edge IDと有向端点、Rule IDと条件の種類から、ドメインを区別したSHA-256を作る。生成したReference Binaryでも `-candidate-shape` から照会できる。これは、Ruleの実装をTEIが生成する際の追跡可能性を高める一歩である。ただし、**「Binaryがある指紋を自己申告した」と「そのBinaryの判定ロジックが当該Ruleに一致する」は別の主張**である。

[main統合済みの負例PR #4761](https://github.com/hat47x/tei-platform/pull/4761)は、Goに埋め込まれた指紋を変えずに `e.from == nodeID` を `e.to == nodeID` へ差し替え、自己申告が一致しても別Binary・別実行結果になることを検査する提案である。この負例はmainに統合済み。ただし、限定Referenceに改変を実行時に防止する機能が備わったという意味ではない。既存のBuild／Artifact／実Consumerから**独立して確認した証拠**と結び付ける必要がある。

| 何を特定するか | 既存の証拠と責任 | その証拠だけでは不足すること |
| --- | --- | --- |
| Sourceの原文 | Managed Workspaceの実Source byte、Source Index、Occurrence、Fingerprint | 表示上似ている文書・Candidate・受理済みMeaningと同じとは限らない |
| 参照Readerの候補 | 限定Graph／RuleのCandidateShapeFingerprintと元byte span | 業務意味・会員種別・時間条件まで含めた一般の意味指紋ではない |
| 受理された意味 | Owner／Language・Role・型付きOperator・SourceとModel Revisionの既存受理記録 | 同じ意味をTargetが消費した保証ではない |
| 生成時の実入力 | 選択されたGenerator／Toolchain／Plugin、依存閉包、実Build Source member、Build Attempt | 生成したファイルが後段のコンパイラに読まれた証拠なしでは利用済みといえない |
| 実行成果物 | 第三者が実Artifact byteを測ったDigest、Target、当該AttemptとProducer | Binary自身の `-candidate-shape` 自己申告だけでは制御ロジックを証明できない |
| 実行の観測 | 同一Artifactへの実入力、実Process／実Provider、独立Expectedとの差、Consumer受領 | 対象の業務認可、更新Commit、外部Effect Receiptは別資格 |
| 現在の許可 | Host側のCurrent Grant／Audience／Effect Contract | 過去のRule一致・成功Receipt・ハッシュから現在の権限は導出できない |

上の各行は**説明・検収の観点**であり、新しい永続Receipt形式、Evidenceサーバー、中央Rule Repositoryを定義しない。既存のWorld Fingerprint、Model Revision、Artifact Revision、Source Index、Builder／Provider Receiptを意味に応じて参照する。参照SourceのA→B→Aや同名再作成、Generator版変更を、単なるハッシュ一致で再受理しない。

特に参照実装の候補指紋は、表示名、Markdownの配置、Mermaidの見せ方、Source位置を含まない。**それらを評価しない限定Referenceで等しい**という事実を、他のMeaning Roleや業務説明まで含む製品全体の意味同値へ拡大しない。将来の意味同値は当該Meaning／Operator／Targetの契約と依存集合に沿って個別に判定する。

## 35. 変更を六つの経路に分けて検証する

実装の更新が必要か、実行だけを繰り返すべきか、証拠を再確認すべきかは別々の問いである。BRMSではRuleの変更と、実行時の対象／取得データの変更を明確に分離する。

| 一因子変更 | Source原文 | 限定候補構造／生成Go | 次に必要な確認 |
| --- | --- | --- | --- |
| Mermaidのレイアウト・表示名だけを変更 | 原文Fingerprintは変わる | 限定Referenceの対象構造・生成Goは不変のはず | 旧Source Indexを再利用しない。Meaning／説明の影響範囲は別判断 |
| 原文に説明だけを追記 | 原文Fingerprintは変わる | 限定Referenceの処理Sourceは不変のはず | 証拠位置・参照文書を再検証。自動で業務意味を改訂しない |
| Edgeの向き、Rule条件を変更 | 変わる | 変わる | 依存するMeaning／生成分岐／独立Expected／Artifactを再照合 |
| 同じ生成BinaryへのNode ID指定を変更 | 変わらない | 変わらない | 実入力と結果を比較。入力変更を再生成理由にしない |
| SQL構造は同じでDB行の値が変わる | Rule Sourceは不変 | 生成SQLは不変でもよい | Providerが実際に取得した行・Snapshot／Read Closureと結果を再検査 |
| Generator／Toolchain／選択Plugin版を変更 | 業務Sourceは不変でもよい | 生成Go・Binaryが変わり得る | 生成器の版、実Build Source消費とTargetの同値を再検証 |
| 生成Goの条件だけを事後改変 | Rule Source／候補指紋は不変でもよい | 実GoとBinary、結果は変わり得る | 自己申告指紋は不十分。外部測定Artifactと実実行を比較 |
| SourceをA→B→Aに戻す／Current Grantを変更 | 最終byte／候補構造が再一致し得る | 生成Goが再一致し得る | Source Occurrence／Decision履歴・現在の権限は再確認 |

前四件は既存Graph／Rule Fixtureと同じBinaryへのRuntime Input、次の二件は実DB入力・Toolchainの独立性に対応する。Graph／Rule側の[main統合済みの差分試験PR #4759](https://github.com/hat47x/tei-platform/pull/4759)は「原文SHAが変わり、候補指紋と生成Goが同じでもSource Indexは失効する」を確認する提案であり、mainに統合済みである。

別の領域では[main統合済みのSQLite Window実表入力試験PR #4760](https://github.com/hat47x/tei-platform/pull/4760)が、同一の生成SQLでもDB入力を変更すれば実結果が変わることを限定試験で実証した。ただしこれはWindow Queryの限定試験であって、BRMSの正式SQL Target、SourceからのDecision生成、Provider選択、Go／SQL同値を示さない。**再生成不要と判断できること**と**再実行の入力・結果を検証できること**を混ぜず、既存#2600／#4544／#2514へ渡す。

## 36. 判断の説明は、検査可能な理由と判断の限界を両方示す

SHO・Studio・CLI・AIへ同じ判断を説明するときは、業務担当者にとって分かる文章を優先する。表示の粒度は異なっても、次の内容を元Sourceと実行の証拠にたどれるようにする。

- **何を決めたか**：業務上の対象、結果、適用するRule／時点／Scope。Decisionと後続の更新操作を分ける。
- **何が根拠か**：どの入力・Relation／Rule行の条件が成立し、その証拠がどの取得範囲から来たか。少なくとも一件の成立の根拠を示すのか、Uniqueまで証明できたのかを区別する。
- **何がまだ不明か**：未取得・partial・NULL・否定条件に必要なRead、Ruleの未受理、別時点の状態。競合を証明できた場合と、競合がないと証明できた場合を対称に扱わない。
- **どの実装が評価したか**：正式製品なら受理Meaning→Generator実入力→実Artifact→Actual Consumerの対応。限定Referenceならその資格を明示する。
- **次に何をしてよいか**：ルールが「注文可能」と判断しても、保存や外部送信は別のHost Grant・Effect Contract・Receiptに従う。説明文から権限を新たに作らない。

例えば会員割引で購入額が基準額以上かつstandard区分なら「該当Ruleから割引率5%」と説明できる。しかし他の行の入力が未取得なら、唯一一致したとは書かない。逆に二行が確実に成立したときは、残りの行が未取得でも「Unique違反が確認された」と説明できる。評価不能を通常の「対象外」へ変換しない。

理由の表示は**許可されている内容に限る**。権限がない利用者に対して、非公開Ruleの本文だけでなく、存在を示すID・候補人数・Source digest・内部の版を出すことも避ける。監査やOwner受理に必要な詳細は、適切なAudienceの既存Review／Evidence経路で確認する。AIが書いた説明は原Sourceを上書きせず、生成された説明と追加した推測を区別する。これは[Plugin公開文書・Disclosureの設計PR #4762](https://github.com/hat47x/tei-platform/pull/4762)の境界とも整合する。

## 37. 次の製品PRに渡す最小の検収票

ここから製品機能を増やす際には、**一件のRuleを正式に選び、その生成処理が実行されたこと**と、**一般のUnique決定表を静的に解析すること**を別の作業として進める。

| 作業 | 最小の検査 | Owner／再利用する既存資産 |
| --- | --- | --- |
| Source選択・正式Meaning接続 | 実Workspace内の選択済みSourceを、正しいReader／Role／型付きOperatorに対応付ける。未選択・Fence内・同名別IDは誤採用しない | #2621／#988／#1018／#4359、main #4751、Reader修正PR #4725 |
| 生成ロジックの実消費 | Rule条件変更が実Generatorから出る分岐に効き、実Builderが選択Source memberを読んだことを照合 | #4544／#2595／#2600、Generator設計PR #4748 |
| 生成Artifactと結果 | 候補指紋の自己申告だけを信じず、実Artifact Digestと同一Binaryでの異なる入力・実出力を独立に照合 | main #4758／#4761、#1180／#2514 |
| 有限Unique決定表 | 完全に証明した二行の競合、二行目の入力不足、真のNo Match、重複行が同じ値を返す場合を分ける | #988／#1637／#1180／#2514、前節X13〜X16 |
| 業務説明・Mockでの流れ | 対象／時点／条件／理由／情報不足を自然文にでき、未実装の外部契約はMockで試せる。実Effectと混同しない | Data／Function／Business、SHO、既存Script／Effect設計 |
| 実Providerとセルフビルド | 通常製品CLI→選択Provider→独立Consumer、TEI由来の判断ロジック増加・Delegate削減・Stage1→Stage2を別々に検収 | #4495／#1251／#2586、#2831／#4583、自己記述PR #4763 |

最初に取り込む変更は製品S0-A／Meaning Bindingの担当に寄せ、Graph Fingerprint・Source Index・Reference Generator・独立ExpectedをBRMSで再実装しない。Ruleに適用する生成の責任範囲と、既存Goへ単に委譲する範囲を分ける。実Source／候補形状／受理意味／生成Source／Binary／Runtime入力／実DB入力／結果が同じ試行の中で結び付かなければ、原因を特定して次の差分を作る。

本節は**実装済みの現状説明と未採用の製品受入提案を区別する更新**である。#4758の候補指紋実装を一般意味Fingerprint、製品Artifact保証、権限、BRMSの実装完成へ昇格させない。新Result Enum／新Grammar Engine／Rule Server／Host／第二Source Index／全体Gateは導入しない。


## 38. 判断できることの上下限を示す：Unique決定表の最小検査

部分的な証拠が存在するとき、Ruleの評価を単にtrue／false／unknownの三択として出力するだけでは、確定できる結論を捨てるおそれがある。最初の有限なUnique決定表では、既存の型付き条件式と入力の取得資格から、各行を**確実に一致する／一致する可能性が残る／確実に不一致**に分けて考える。

説明上は、確実に一致する行の集合を `confirmed`、一致し得る行の集合（確実な一致を含む）を `possible` とする。これは検証時の集合であり、新しい公開Result型・Rule Engine・永続テーブルの提案ではない。Domain・Rule行・版・時点・必要入力が明示的に固定されていることが、この分類の前提である。

| 既存の観測に対する検査 | その範囲で確定できる結論 | 依然として未確定のこと |
| --- | --- | --- |
| `confirmed`に相異なる行IDが二つ以上 | Unique違反が確定。出力値が同じでもConflict | 未観測の別行を含めた一致の全数 |
| `confirmed`が一行、`possible`も同じ一行 | UniqueなMatchedが確定 | 未固定のRule版・Scopeへ拡張した一致 |
| `possible`が空集合、全必要入力の不一致が証明済み | No Matchが確定 | 明示Domain外の存在 |
| `confirmed`が一行、`possible`に別行が含まれる | 少なくとも一行は成立 | 一意性は未証明。実行上の選択を保留 |
| `confirmed`が空集合、`possible`に行が残る | まだ成立行は証明されていない | No MatchもMatchedも確定しない |

ここでの「possible」は、欠損した入力を任意に補ったとき条件が成立し得るという論理上の可能性であって、実際にその値が存在すると推定したわけではない。SQL三値論理のNULL・未取得・RLS・partial・permission-denied、時点の不一致、型に適合しない入力は同じ理由としてまとめない。特に**評価エラーや未受理の意味を、単なる入力不足として計算し続けない**。上記の推論は必要な条件の意味が受理され、検証に利用できる場合にのみ適用する。

組織Relationについても同じ非対称性が使える。異なる二人の完全な正の経路が得られれば「構造候補が二人以上」は確定するが、まだ他の人物がいる可能性を排除できない。さらに、否定条件・適用時点・現行Grantが未確認なら「承認できる二人がいる」とは結論しない。既存#4490／#2506／#988／#1180／#2514の評価・期待結果で検査し、BRMS専用のRelation Joinを増設しない。

## 39. 三種類の変更を分け、どこまで再利用できるかを検証する

BRMSでは、差分を受け取るたびに次の三つを別々に判定する。

1. **Source／意味の受理を再確認する必要**：Source byteや位置、Occurrence、Reader／Role、Rule、適用Scope・時点が変わったか。原文の説明追記やA→B→Aのように、候補の構造指紋が同じでもSource Indexや現在の意味受理が有効とは限らない。
2. **生成物を再利用できるか**：受理済みMeaning・Operator・Generator・Toolchain・選択Plugin・実Build Source・依存閉包の対応が確認できるか。Graph／Rule Referenceの候補指紋だけで製品ArtifactのReuseを許可しない。
3. **過去の判断結果を再利用できるか**：実行時入力、Provider Snapshot、Query／Read Closure、Rule有効時点、現在Grant、独立Expectedと実Consumerが変わったか。生成コードが不変でもDB入力や現在の権限が変われば再判断が必要である。

今回のmain実証では、#4759が「原文だけ変わるが限定Graph／Rule構造と生成Goは同じ」を観測し、古いSource Indexの失効を確認した。#4761は自己申告の候補指紋が同じでも実Goの分岐とBinary Digest・結果が異なる反例を固定した。#4760は同じ生成SQLを保持して実DB行の値を変え、結果が変わることを限定SQLiteで実証した。**これら三つの実証は異なる層に属し、統合して製品Reader／Rule Target／Provider／Studioの合格と呼ばない**。

既存World Fingerprint／Model Revision／Artifact RevisionとSource Index・実Builder・実Providerの証拠を使い、次の説明ができることを目標にする。「Rule内容は変わっていないが、取得データが変わったため再判断した」「表示だけ変わったためGo生成候補は不変だが、原文の再確認は必要」「同じ指紋が報告されたが、実Artifactが異なるため再検証を要求した」。この説明に新しい状態保存表や共通Attestationサービスは必要ない。

## 40. 次の二つの小さな実装単位と、計画上の停止線

**第一の実装単位**は、製品S0-Aの正式Markdown Source選択・Reader・元byte spanから、受理された型付きRule意味へ一件だけ接続すること。既存#2621／#988／#1018／#4359に従い、Selected Sourceと実Reader入力、Source Index、Role、Operatorを同じAttemptで照合する。今回の限定Graph／Rule一行を使い、同名Nodeと多重Edgeを保持する。サンプル文やコードFence、未選択Rootを業務意味に昇格させない。

**第二の実装単位**は、その一行のRule条件変更が、製品Generatorの実入力、生成されたGo分岐、実Builderが読んだSource member、実Artifact、同じBinaryへの実行時Node入力と出力へ伝わったことを独立に照合すること。#4544／#2595／#2600／#2514とGenerator設計PR #4748に接続し、手書きGoへ単に委譲した場合は「TEIが判断ロジックを生成した」と数えない。Sourceの同値・Candidate Shape・実Binary SHA・Consumer実Callはそれぞれ証拠を残す。新しいRule Compiler／Runtime／Builder Registryは作らない。

並行して進められる**限定検証**は、有限なUnique決定表に対する静的な重複・漏れ・到達不能と、前節の`confirmed`／`possible`の反例である。主眼は完全な推論エンジンではなく、Ownerが受理したDomainの範囲内で「競合の証拠」と「一致が唯一という証明」を混同しないことである。Markdown表とIFを双方Sourceとして編集せず、どちらかを正本、もう片方を派生表示として扱う。

設計で決めた条件をCLIやStudioで説明する場合には、元Rule行、明示Scope・時点、入力の取得範囲、判断できたことと未確定なことを自然な日本語で示す。業務説明・テスト表・Mockでのシミュレーションは同じSourceから派生させ、実Providerの成功、外部Effect Receipt、現在のHost Grantを偽装しない。説明や図表の更新は必要な再検査を起こし得るが、説明自体を第二Meaning正本へ昇格させない。

この作業は**すでにある#4765設計の継続**であり、新しい全体P0・独立BRMS Engine・承認Server・共通Result Enum・Hard Gateの導入ではない。StudioのStage1→Stage2セルフビルドと通常`tei` CLI→実Provider→独立Consumerを優先する。今後のCI・Owner受理・実際のTargetコード生成・Windows実行は、この文書更新とは別の証拠で検収する。


## 41. 同じ業務判断を一件だけ追跡する：Source入場と判断の受理を分ける

[標準データ様式の設計（§39）](SEMANTIC_STRUCTURE_MAPPING_AND_DECLARATIVE_SYNTAX_VIEW_2026-11.md)は、Graph／RuleとWindowで共通化する対象を、Manifest／Pinned Root／Reader選択／Source Index／Roleの**製品S0-A入場条件**へ限定した。Graph／Ruleの意味をWindowの型付きQueryへ揃える必要はない。この分離をBRMSでも維持し、最初は固定の`baseline.tei.md`の一つのRuleを正式経路へ載せる。

最初の製品接続は、次の四つを**一つずつ、同じSource／Selection／Attemptを参照して**検収する。既存のテスト専用S0-Pで成功した原文取得を、正式S0-Aの合格にはしない。

| 段階 | 具体的に照合するもの | 合格と扱わない例 |
| --- | --- | --- |
| 1. 選択された原文 | Workspace ManifestのManaged Root、明示Frontend／Role、Pinned Source byte、元のRule ID／条件セルspan、Source Index | 拡張子からの自動認定、Root外の草稿・コードFence内の表、先行試験が別途読んだ原文 |
| 2. 型付きの意味 | 同じRule IDの条件を、既存Operatorの型・意味・Scope／時点、Ownerの受理版に結び付ける | Reference Candidateの成功やSource Indexの `md` FormatをMeaning Roleへ昇格 |
| 3. 生成した判断処理 | その受理意味が実Generatorの入力となり、Rule条件の変更で生成Goの実分岐が変化し、実Builderが生成Source memberを読む | 手書きGoへの委譲、Binaryの候補指紋の自己申告、未利用の生成ファイル |
| 4. 製品での判断 | 実Artifact byteとProvider／Invocation、同じBinaryへの実行時入力、独立Expected、通常`tei` CLI／Consumer受領 | 参照Go子Process、Mock、固定JSONの一致だけで製品受領と見なす |

**最初に許す差分は第1段階だけ**とする。ここに同時に新しいDecision Engineや一般Markdown Parserを実装せず、Reader／Workspace Owner #2621／#988／#1018の既存契約へ返す。第2〜4段階は先行実装の証拠を受け取ってから同じRuleで進める。Graph／Ruleの固定6入力やWindowの負例5入力に関するS0-PのGo試験は既存資産として再利用し、同じGo試験の複製をBRMSへ作らない。

## 42. Ruleの一致、業務適格性、実行許可は別の主張である

組織C1／REAや[実行モデルの設計](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)を踏まえ、判断の評価結果を後続Operationの許可へ直接つなげない。例えば「注文の承認担当候補」を選ぶ場合、**対象Personが組織関係に現れること**、**指定時点で承認条件を満たすこと**、**現在のHost Grantで実際に操作できること**は異なる。

ここでは、既存モデルで検証する順序だけを定める。

1. **Ruleと対象の確定**：業務Subject、同一Decision／Scope、Rule版、有効時点（validAt）と情報確認時点（knownAt）を固定。組織のPerson、REA Agent、外部候補Identityは同名・同IDだけで結合せず、受理済みのQualified Mappingを必要とする。
2. **入力の充足**：肯定条件の成立に必要な行・Relation Pathと、否定条件・全件性・有効期間を確かめるためのRequired Readを区別。異なる二つの完全な一致行が同じDecision／Scopeで成立すればUniqueの競合は確定できるが、行集合・適用Scope・時点が不明なら競合と断定しない。
3. **判断の確定**：前節の`confirmed`／`possible`は、受理済みRuleの有限なDomainの中でのみ解釈する。Source、Provider、Snapshotの取得資格が不足していれば、唯一性や不在の判断を保留する。明示NULL、部分取得、権限拒否、未対応型、評価失敗を「不一致」へまとめない。
4. **操作の許可**：判断で選ばれたRoleや担当候補と、Hostの現在のGrant／Capability・Audienceを別に確認する。Responsibilityや業務上の承認可能性だけからHost Grantを発行しない。
5. **外部効果の確認**：Commit／通知／再送はOperation・Effect・Receiptで実際の試行と結果を確認する。Mockが値を返したこと、事前条件が満たされたことを実DB commitや外部Effectの完了に昇格させない。

これらは新しい承認プロセスエンジンや中央Policy Registryの段階ではない。業務の説明・設計図・CLI診断・Studio／SHOの表示は、既存Source・Typed Meaning・Function Context・Operation／Evidenceを使った**読取り用の投影**とする。権限を持たない利用者に対して非公開Ruleの名称、存在件数、出典指紋まで開示しない。判断の理由は「確認できたこと」と「確認できない理由」を自然な日本語で示し、AIが補った推測を元規則として表示しない。

## 43. 次の独立Expectedへ渡す、有限な検証組合せ

最初のUnique決定表の例（standard／premium、非負JPYの購入額、0％／5％／10％）を、正式なMarkdown表構文の採用前でも**手で型付けした有限Fixture**として検査できるようにする。ここでは入力集合と検査義務だけを固定し、第二のExpected Storeや新しいRule Result Enumを作らない。

| 検証候補 | 固定する入力／変化 | 証明すること・失敗させること |
| --- | --- | --- |
| U-01 | standard、9,999 JPY、Rule三行、完全な入力 | D01のみ一致し0％。D02／D03の不成立も確認 |
| U-02 | standard、10,000 JPY、同じRule版 | 境界でD02のみ一致し5％。9,999と10,000の区間にGap／Overlapがない |
| U-03 | premium、0 JPY、同じRule版 | D03のみ一致し10％。金額0を未取得とみなさない |
| U-04 | standard、5,000 JPYに重複する追加行を設ける | 出力値が同じでも、異なる二行の確定一致ならUniqueのConflict |
| U-05 | D01の条件は成立、追加行の必須Fieldが未取得 | 一行成立が確認できても一意性は未証明。未取得をfalseに置換しない |
| U-06 | 明示したDomain内で全行不成立と確定できる入力 | No Match。値のNULL／不適格／未取得と別の結果として扱う |
| U-07 | 観測できたRule／Relationがpartialで、否定条件のReadが未取得 | 該当行0件や一人の候補を全域の不在・唯一に昇格させない |
| U-08 | 同一Personへの二Occurrenceと、別Personへの二経路を対比 | 経路数と人物数を区別し、業務適格者数・Grantは別検査 |
| U-09 | Sourceの説明追記、Mermaidのみ変更、Ruleの条件変更 | 原文の失効、候補構造／生成Goの差、意味受理を再検証する範囲を分離 |
| U-10 | 候補指紋を維持したまま生成Goの条件を改変 | 自己申告指紋では実Binaryの判断ロジックを保証できない。実Artifact／出力で差を観測 |

U-01〜10は**本設計から既存#1180／#2514へ提出する検収候補**であり、テストが新しく実装・実行・Owner受理されたことを意味しない。特にU-06は、Domainを非負JPY・二区分に固定した場合、三行が全域を覆う基準決定表では構成できない。**試験用に一部の区間を意図的に削除した別のRule版**を使い、基準表のまま「No Match」になる入力を捏造しない。U-05の追加行も既存三行だけでは成立せず、未取得Fieldに依存する試験専用行を明示する。

実装・検証のOwnerは、有限解析 #988／#1637、Source選択 #2621／#1018、Generator／Builder #4544／#2595、Function Context／組織Query #2506／#4490、実CLI／Provider #4495／#2586、独立Expected #1180／#2514とする。全体の最優先はStudio Stage1→Stage2 #2831／#4583および製品CLIからの実Provider・独立Consumerであり、Rule全般の仕様統一や一般的なDMN Runtimeを前提にはしない。


## 44. 決定を確定するには、規則の範囲と入力の範囲を別々に確かめる

第38節の`confirmed`（確実に一致する行）と`possible`（一致する可能性が残る行）は、**評価対象となるRule集合が確定している場合**の判断方法である。実WorkspaceのReaderがまだ一部の表しか選択していない、Ruleの版が不明、対象Tenant・有効時点・Roleによって規則の適用範囲が変わる、といった場合には、その集合自体を未確定として扱う。

ここで検証する対象を二つに分ける。

- **規則側の範囲**：どのSource／Occurrenceを選択し、どのRule ID／版／Scope／有効時点を対象にしたか。未選択の文書、未解析の表、重複ID、競合するRole、未受理のMeaningが残っていないか。単にSource Indexが作成されたことは、Rule集合が確定した証拠ではない。
- **入力側の範囲**：各Ruleの条件に必要なField、Relation、時点、非出力の依存、否定条件のReadが揃い、取得した母集団・Snapshotが主張に十分か。Cursor終端や`FullyRead=true`だけでは母集団の全件性を示さない。NULL、未取得、アクセス拒否、評価失敗は分ける。

| 規則集合と入力の状態 | 言えること | 言えないこと |
| --- | --- | --- |
| 選択済み・受理済みの同一Decision／Scopeで、異なる二行が確実に一致 | **その範囲内のUnique違反を証明できる**。別のRuleが未確認でもこの二行の同時成立は消えない | すべての適用Ruleを発見した、全違反を列挙した |
| 対象Rule集合が確定し、`confirmed`も`possible`も同じ一行 | **そのRule集合・時点・Scope内で一意に一致** | 将来版・別Tenant・未選択Sourceまで一意 |
| 対象Rule集合が確定し、すべての行で成立し得ないことを確認 | **その範囲内でNo Match** | 未取得のRule集合を含む広い範囲での不存在 |
| 入力の取得範囲は完全だが、適用Rule集合が不明 | 観測したRuleについての局所的な一致／不一致 | 決定表全体のUnique／No Match／Gapがないこと |
| Rule集合は確定しているが、否定条件の必要Readが不足 | 確実な正の一致や、必要な反例がある場合の局所競合 | 一致の唯一性、該当なし、適格者の不存在 |
| Ruleの意味・版・Source Roleが未受理／不整合 | 出典付きの候補や構造上の疑義 | 受理済み業務Decisionの確定結果 |

一部の行についてだけ判定できるときは、「その行の成立」と「決定の確定」を分けて説明する。特に`possible`が空であることだけでは不十分で、**そもそも調べるべきRule行が欠けていないこと**を確認する。行の意味が未受理、型検査に失敗、評価中にエラーが起きた場合は、これらを単なる`possible`として数え直さない。

この二つの範囲の検証は、既存Workspace／Source Index／Language・Role選択、型付きMeaning／Operator、Function Context／Queryの取得範囲・Claim Closureを組み合わせる。BRMS専用のRule Registry・Rowset Engine・新しい永続状態を設ける理由にはしない。

## 45. 判断の説明は、実行した処理と開示できる情報に合わせる

[データ様式の横断設計](SEMANTIC_STRUCTURE_MAPPING_AND_DECLARATIVE_SYNTAX_VIEW_2026-11.md)と、[プラグイン構成の設計](PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)、[実行モデルの図解](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)から、BRMSの説明に必要な検証を三段階に分ける。

1. **判断の根拠**：選択した業務Subject、Rule行と条件の出典、Rule集合の範囲、必要な入力と取得範囲、確認済みの一致・未確定の理由を示す。説明文は同じ受理済みSourceから派生させ、AIの補足を根拠に書き戻さない。
2. **実際の処理との対応**：どの意味がGeneratorへ渡され、どのSource memberをBuilderが読み、どのArtifactが実行され、どの結果をConsumerが受け取ったか。限定Graph／Ruleの候補構造指紋やBinaryの自己申告だけで、この対応を証明したことにはしない。
3. **現在の開示・操作の資格**：Pluginの実選択版・Lockが一致していても、Ruleの公開文書が存在することや、その内容を現在のAudienceへ開示できることは証明できない。Studioが`authorityLimits`を表示しても、編集・承認・実行権限が新たに与えられるわけではない。Host Grant／Disclosure／Effect Receiptは別に検査する。

例えば「割引率を5％と判定した」という説明には、基準となる会員区分と購入額、Ruleの適用時点、他行が成立しない根拠まで含められる。ただし、権限のないConsumerには非公開Ruleの名称・存在件数・元Source digestを表示しない。理由を伏せるときも、**非公開という制約**と、**評価に必要なデータが不足していること**を同じ内部状態へ変換しない。利用者へ開示する文言や詳細度はAudienceの契約に従う。

main統合済み[Pluginの事前選択・Lock検査 #4800](https://github.com/hat47x/tei-platform/pull/4800)は、文書の正式なSource-backed読取り・Disclosure受理と別資格である。直接上位Pluginの厳密版を追加表示する[PR #4826](https://github.com/hat47x/tei-platform/pull/4826)も、確認時点では未マージであり、BRMSの公開・実行権限を代替する機能ではない。これらは説明やStudioの表示を作る際の既存境界として使い、専用のBRMS権限管理を加えない。

## 46. 次の実装に渡す、二つの範囲の負例と合格条件

第43節U-01〜10のOwnerは変えず、次の負例を**同じ独立Expectedに対する不足条件**として渡す。別の期待結果ファイルやBRMS専用Test Runnerは作らない。

| 追加の照合 | 意図的に欠かすもの | 期待する判定と根拠 |
| --- | --- | --- |
| C-01：見えているD01だけで一致 | 同じScopeのD02／D03を含むRule集合の確定 | D01の局所一致は説明可能。しかしUnique確定とはしない |
| C-02：確認済み二行が一致 | 他のRuleの読取り | 二行が同じ受理済みDecision／Scopeなら局所Conflictを報告。全件の規則数までは主張しない |
| C-03：全入力が揃う | Readerが選択する一つのRule Source | 入力完全でもNo Match／Gapなしを確定できない |
| C-04：全Ruleが見えている | 否定条件に必要な非出力Read | 該当なし／唯一の適格者を確定できない。正の候補存在は別に報告できる |
| C-05：重複するPerson経路 | 異なるPersonの正の証拠 | 経路数を人数に使わない。現在Grantを推測しない |
| C-06：実Pluginの版・Lockだけ一致 | Rule本文のSource Binding／現在Disclosure | バージョン一致をRule開示・実行可能へ昇格しない |
| C-07：参照Binaryが候補指紋を表示 | 実生成Sourceの消費・Artifact外部測定 | 自己申告のみでは実行処理の一致を証明できない |
| C-08：Mockで一連の判断が成功 | 実Provider／Consumer／Effect Receipt | 模擬成功と製品実行・外部作用を分けて報告する |

**最初の実装対象は引き続き一つのGraph／Rule Sourceの正式S0-A入場**である。C-01〜08のために汎用Decision Engine、全DMN／FEEL、組織専用Join、第二のRegistry、Studioの別Runtimeを先行実装しない。Product Reader #2621／#988、型付きOperator #1637、実生成 #4544／#2595、取得範囲 #2506／#4490、検証 #1180／#2514、Provider／Consumer #4495／#2586へ分割して引き渡す。

採用上の停止線も同じである。実装済みなのはGraph／Ruleの限定Reference、WorkspaceによるS0-P取得追跡、実SQLite Window入力の限定検証、Plugin Lockの事前検査など**個別に確認できた範囲だけ**である。正式`*.tei.md` Reader・受理Meaningからの製品Generator／実Builder消費・通常製品CLIの実Provider受領・Studio Stage1→Stage2・独立ExpectedのOwner受理は、この文書更新で成立したとはいわない。


## 47. 実装の到達点を更新する：内蔵Ruleから実Binaryまで（2026-11-15）

第29〜46節の「正式Readerをこれから作る」という順序は、**当時の開発段階を示す履歴**として読む。現在のmainには、限定した業務規則を通常製品経路で読む・評価する・生成する・ビルドするための実装がある。一般の決定表、外部Plugin、業務上の権限まで実装したという意味ではない。

| 実際の到達点 | mainで確認するコード・回帰 | そこから推論しないこと |
| --- | --- | --- |
| **内蔵Source入場** | `tei.rule-authoring/v0`をManifestで明示選択。実`Workspace.Load`から`semantic.Validation`と同一Loadの元byte／Source Index。未選択・契約版不一致・同一ID二重宣言を拒否（#4890／#4900）。`tei.authoring/v1`は印付きData項目表にも対応（#5043） | Markdownの任意表・Graph・Window・外部Language Pluginすべてが解釈可能、Ownerが業務意味を受理済み |
| **評価と選択** | 選択Ruleを既存`validationeval.Evaluate`へ接続し、数値・RelationのRead要求を合成Sourceで観測（#4901）。Workspaceの`implementations:`から組込みOperator実装を選びScenarioで実呼出し（#5007） | 実DB／Providerの取得完全性、選択Plugin Lock、組込みOperatorの意味上の正当性、Host Grant |
| **判断を生成する** | `validationgen.GeneratePositive`は、選択された一つの`semantic.Validation`と解決済み`std.decimal`から`value.Sign() > 0`を含むGoを生成。0・負値・NULL・未取得を分けて別Process検証（#4911） | 任意のIF／Unique決定表・複数Rule・Java／SQLへの同値生成 |
| **通常CLIでの実Build** | 選択Rule由来Goを実`tei self-build`→Build Intent→参照Builder→実Binaryへ通す（#5009）。選択元Markdown原文のbyte同一コピーをGo packageへ追加し、完成Binaryから原文Digestを照合する限定検証（#5051） | 元ファイルLocator／Reader・Generator実装版の正式な同一Attempt束縛、全Source／Toolchain認証、公開Function Entry→実Provider |
| **読取り用Consumer** | 製品`tei inspect`の別Process結果と共通Operationの読取り結果を同一Workspaceで比較（#5037／#5058）。Generated Windows Desktop PoC Bの実WebView2受領は別途観測済み（#5042／#5052）。後続#5059では生成WorkbenchのN2（Node/esbuild）を実`tei self-build`で起動する限定経路を追加した | 独立な業務期待結果、編集・実行Grant、同じRuleが実Plugin Providerとして呼ばれたこと、Stage1自身のStage2完全再構築 |

ここでのR0／R1／R2前段は一括の成功扱いにしない。特に、元Markdownのbyte列をBinaryに**同梱したこと**と、Reader／Generatorが**その原文から正しい判断処理を生成したこと**は別の証拠である。同梱はテスト用の公開可能な固定Fixtureに限り、非公開の業務Sourceを配布Binaryへ自動収録する製品方針にはしない。

同じ理由で、選択実装AからBへ変更しても両者が同じ値を返す場合、旧Scenarioの実行を許してよいとは限らない。[Operator選択の失効修正PR #5054](https://github.com/hat47x/tei-platform/pull/5054)は確認時点で審査中であり、`operatorSelectionSha256`の製品実装済みを前提にしない。対象がWorld・Rule・Plugin Lock・Operator選択・生成Source・現在Grantのどれなのかを、既存の証拠で分ける。

## 48. 有限Unique決定表を、例示ではなく反例付きの領域検証へ進める

従来のU-01〜10は重要な境界試験だが、9,999円と10,000円の二点を試すだけでは、広い金額範囲に重複・漏れが存在しないという**全域の証明**にはならない。最初の限定的な解析対象は、会員区分の有限集合と、`std.decimal`の大小比較からなる**受理済みの単純な区間述語**に絞る。

判断対象を固定した上で、各条件行を会員区分ごとの区間集合として比較する。例えば基準の三行は、`standard`について`[0,10000)`と`[10000,+∞)`、`premium`について`[0,+∞)`である。対象Domainは二つの会員区分と非負の金額とする。区分外の文字列、負値、NULL、未取得を「条件に合致しないためNo Match」とは即断せず、型・Domain・取得資格の問題として別に扱う。

| 調べる性質 | 限定領域での検証方法 | 出力する根拠 |
| --- | --- | --- |
| **重複（Overlap）** | 同じ区分・Scope・Rule版・時点で、異なる二行の条件区間の共通部分が空でないことを示す | Rule ID二件、共通区間、必要なら境界を満たす具体的な入力。出力が同値でもUnique違反 |
| **適用漏れ（Gap）** | 明示Domainから全行の区間和を差し引き、残る区間または一点があることを示す | 対象区分、未被覆範囲、境界の開閉と根拠Rule集合 |
| **到達不能候補** | 明示した評価方式で、行の条件がDomainと交差しないことを示す。行順に依存するFirstの影響はUniqueと区別 | Rule ID、Domainとの交差が空である理由 |
| **未証明** | 一般Function、Native SQL、時間条件、外部の未確定Relation、非線形条件、未受理の型など、区間演算だけでは扱えない部分を区別 | どの条件／入力／Rule版／Readの資格が足りないか。推測でfalseにしない |

区間の端点は**開／閉を保持**し、全候補を有限な区切り点と隣接区間として論理的に扱う。区間内の整数や小数を無作為にサンプルして「全域で漏れなし」としない。計算に使う精度・単位・比較Operatorの意味が受理されていなければ証明を保留する。有限な区間演算だけで済む場合は既存の型付きOperatorとテストへ投影し、新しい汎用SolverやRule Runtimeを必須にはしない。

ただし第44節の**Rule集合の確定**と**必要入力の充足**という二つの条件は、区間計算の成功によって自動的に成立しない。静的にRuleの区間を網羅したことと、実Providerから取得した対象の事実が完全であることを分ける。区間分析で得た反例は、独立ExpectedとCLI／Studioのread-only診断へ渡す候補であり、決定表を新たな意味正本にしない。

## 49. 次の最小の実装と、見落としてはならない負例

製品Readerから初めて作り直すのではなく、**すでに動いている内蔵Rule `sales.order_line.quantity_positive`の一試行を、生成元から実Builderの消費まで結び直すこと**を先に行う。既存の`TestSelectedRuleGoThroughRealCLISelfBuild`、`validationgen.GeneratePositive`、Source Index、Build Intent、Artifact Receiptと独立Expectedをそのまま利用する。

1. **元Sourceと生成の対応**：選択したWorkspaceのLocator／元byte／Source Index、Reader実装と版、受理済み型付きRule、Generator実装と版を確認し、実生成Goとの関係を同じAttempt内で追跡する。これは説明用の原文コピーを成果物へ埋め込む操作とは別である。
2. **選択Goと実Build入力の対応**：Generatorが出したGo byteと、既存BuildPlan／Builderが実際に読み取る`generated.go`を比べる。**コンパイルでき、判定値も偶然同じだが別byteのGoへ差し替える**負例を拒否する。差し替え後のBuilder成功やBinaryの自己申告を、そのまま正しいGenerator使用の証拠にしない。これは審査中の[#5056](https://github.com/hat47x/tei-platform/pull/5056)の担当とし、BRMS側で重複するGo試験は作らない。
3. **実装選択の現在性**：同じRule／入力であっても`implementations:`のA→B変更を別の資格変更として扱い、旧生成Scenario Commandの無効化を[#5054](https://github.com/hat47x/tei-platform/pull/5054)と既存Scenario Ownerへ引き渡す。WorldやPlugin Lockが不変でも、古い選択実装の実行を自動許可しない。
4. **公開・実Consumerの資格**：公開pure Function→実選択Provider→通常製品CLI→独立ConsumerのR3を#4495／#1251／#2586で、正式DesktopのStage1→Stage2実Windows再構築を#2831／#4583で別途検収する。StudioのPoC B成功と同じRuleの実Plugin Callを混同しない。

有限Unique区間の最初の検収候補は、①二行の同じ出力でも競合、②境界10,000円の開閉の違い、③区間を削った版でのGap、④未選択Rule／欠損ReadではNo Matchを確定しない、⑤静的証明と入力時点を分ける、という五つに絞る。期待結果の実装／受理は既存#1180／#2514、有限Rule解析は#988／#1637へ戻す。**R3やStudio Stage2の着手条件として、一般Decision Table Editorや全DMN対応を要求しない。**

採否を決める問いは「BRMSという別機構が必要か」ではなく、**同じ型付き条件・出典・操作資格から、より少ない手書き実装で判断・コード・説明・テストを派生させられたか**である。効果が得られなければ区間解析はread-onlyの限定検査にとどめ、独立Rule Runtimeや専用Source形式を追加しない。

## 50. 決定表を一枚読み、重複と漏れを `tei validate` で報告する（2026-12-02、試験だけ）

第48節が「反例付きの領域検証へ進める」とした最初の実装を、製品の読み取り経路に置いた。**状態は「試験だけ」**である。実PostgreSQLの行に対する判定も、生成Goへの投影も、Studioの編集画面も未接続で、確かめたのは合成Workspaceの読み取りとCLIの診断までである。

### 50.1 書式（業務専門家が読む形）

決定表は、既存の印付き表（`<!-- tei: data ... -->`、`<!-- tei: example of ... -->`）と同じ場所・同じ書き方で書く。

```markdown
<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
```

- 印は `decision of <operator> <hit policy>`。演算子の入力名が列の見出しで、最後の列は `expect` ではなく `answer` に固定した。
- 条件セルの書き方は三つに閉じた。`0 ..< 10000` はその数を含まない上限、`10000 ..` は上限のない範囲、`10000` はその数だけ。境界を含むときは `0 .. 10000`。
- 文字は既存の §8.3 に従って二重引用符で書く（`"standard"`）。真偽は `true`／`false`。
- 空のセルは「条件なし」ではなく拒否する。条件なしは、どんな記録にも当たる行を作者が書いていないのに当たる、という意味になるため。

### 50.2 読み取りと解決

`syntax.ParseDecisionTable` が表を読み、`internal/workspace/decision_table.go` が読み込んだWorldに対して解決する。解決で拒否するのは次の三つで、いずれも作者が書いたセルを指す。

| 拒否 | 意味 |
| --- | --- |
| 演算子が宣言されていない | 表が名指す決定の意味が無い |
| 演算子が取らない入力名の列 | 誰も宣言していない条件を表が述べている |
| 演算子の入力を表が書いていない | 宣言済みの入力の条件を誰も書いていない |

型が合わないセル（数値入力に文字、文字入力に数値など）も同じくセルで拒否する。決定表はWorldの一部ではない。Dataや規則と同じく、読み込み直しても意味の指紋を変えない扱いにした（例の表と同じ位置づけ）。

### 50.3 解析が証明するもの

`workspace.AnalyzeDecisionTable` は、表と宣言だけから次を証明する。

| 種類 | 証明する内容 | 反例の出し方 |
| --- | --- | --- |
| overlap | 同じ記録に二行が当たる（`unique` のとき） | 両行が受け取る記録を値で示す |
| gap | どの行も受け取らない記録が、行が書いた範囲の内側か上側にある | その記録を値で示す |
| unproved | この解析では決められないと明示する | 数値入力が複数、文字入力のみ、表が書かない値の組み合わせ（真偽値の組み合わせは第112節で改訂） |

**証明しないことも同じ強さで書く。** 下側（行が書いた最小の境界より小さい記録。たとえば負の金額）は報告しない。入力の型のDomainの問題であって、表の穴ではないためである。第48節が「区分外の文字列、負値、NULL、未取得を No Match と即断しない」とした区別を、そのまま解析の範囲にした。実DBを読まないので、重複が起きる記録が現に存在するかは別の問いである。答えが業務の答えかどうか、Ownerが受理したかも別である。

`unique` の行順は優先順位ではない。二行が当たれば答えが同じでも重複として報告する（第30節の「同じ値なので任意の一行でよいとはしない」）。

### 50.4 `tei validate` への接続

`operations.CheckDecisionTables` を `tei validate` の検査列へ足した。コードは `DECISION_OVERLAP`／`DECISION_GAP`／`DECISION_UNPROVED`／`DECISION_DUPLICATE` の四つで、**いずれも警告**である。表は読めており、誤っているのは表に書かれた業務の記述だから、Workspaceを拒否せず、作者が同じセルを開いて直せる状態を保つ。診断のSubjectは演算子、Sourceは作者が書いたセルのバイト範囲である。

**決定どうしの循環**（第61節）は `DECISION_CYCLE`（警告）で報告する。表ごとの検査とは別物なので、コードも別に，読む側が「分析が決められなかった」と「表どうしが矛盾している」を分けられるようにする（第64節）。

### 50.5 固定した独立Expected

`internal/syntax/rule_decision_authoring_test.go`、`internal/operations/decision_table_check_test.go`、`cmd/tei/validate_decision_table_test.go` が、表の読み取り・解決・解析・CLI表示を別々に固定する。期待値はすべて試験ファイル内に表の意味から手で書き、解析の出力を読み返していない。`TestValidateReportsADecisionOverlapAtTheCells` は、CLIのJSONに出る診断が `warning` で、Subjectが演算子で、Sourceが実在するセルであることを確かめる。

### 50.6 未接続（次の作業）

1. **決定グラフ**：行・入力・他の決定の依存を有向グラフとして出し、循環と未解決を診断する。第5節の Dependency／cycle がこれである。
2. **実DBの行への適用**：決定表の答えを、実際のPostgreSQLの行に対して評価し、独立Expectedと照合する。既存の `validationeval.Decide` と同じ読み取り経路へ接続する。
3. **生成Goへの投影**：表から分岐を生成し、表を変えると生成物が変わることを確かめる（第49節の R3）。
4. **Studioの表示と編集**：決定表を読み取り専用で表示し、一意のセルだけを局所Patchする。
5. **hit policy の追加**：必要が実証された場合だけ `first`／`any`／`collect` を足す。行順を暗黙の優先にしない。

## 51. 記録に表を当てる：推論・決定グラフ・`tei decide`（2026-12-02、試験だけ）

第50節の表を、一枚の記録へ当てられるようにした。**状態は「試験だけ」**で、実PostgreSQLの行・生成Go・Studioは未接続。

### 51.1 推論（`workspace.ApplyDecisionTable`）

| 結果 | いつ | 返すもの |
| --- | --- | --- |
| `matched` | 一行だけ当たる | 行番号（表の1行目を1）と、その行の答え |
| `no-match` | 表が読む値をすべて持ち、どの行も当たらない | 行も答えも返さない |
| `conflict` | 二行以上当たる（`unique`） | 当たった行をすべて返し、**行順で裁定しない** |
| `undecided` | 読んでいない値、または値がない | 読んでいない値を値がないより先に名指す |

- 範囲の開閉を保つ。`0 ..< 10000` に 10000 は当たらず、`0 .. 10000` には当たる。
- 呼出し側が書かなかった入力は「読んでいない」として扱う。既定値で埋めない。埋めると、記録が答えていない問いへ答えを返すことになる。
- `no-match` は渡された記録についての結論で、業務の全記録についての主張ではない。

### 51.2 決定グラフ（`workspace.BuildDecisionGraph`）

決定と入力の節点、決定が入力を読む辺を作る。`DecisionGraphFindings` は、二つの決定が同じ入力名を別の型で読む場合を報告する（一つの名前が二つの値を運ぶため）。節点は作者が書いた列のバイト範囲を持つ。

**決定から決定への辺は作らない。** 表も演算子の署名も他の決定を名指さないので、循環を「無い」と主張すると構文上の制約を証明と取り違える。循環の検査は、決定が他の決定を名指す構文を足す判断と一緒に行う。

> **2026-12-06 追記**：この構文は §61 で足された。印に `after <演算子>` を書けるようになり、決定から決定への辺と循環の検査がある。今の仕様は §61 を参照する。

### 51.3 `tei decide`

業務専門家が表に記録を渡して答えを見る入口。

```text
$ tei decide -workspace . -operator sales.rate -values "member_class=standard,purchase_amount=5000"
sales.rate	row 1	answer 0
```

- `-format json` で同じ結果を機械可読に返す。応答は封筒（`schemaVersion`は`tei.cli.decide/v1`、`ok`、`result`）で、判定の報告は`result`の中にある（2026-12-09、#6961の順序6）。失敗は同じ封筒の`error`（`code`・`message`）で返し、`-format json`を要求した呼出しだけが標準出力へ1件書いて標準エラーを空にする。要求しなければ従来どおり標準エラーへ自由文を書く。判定の答え（`matched`・`no-match`・`conflict`・`undecided`）は成功応答であり、失敗ではない。text形式のバイトは変えない。
- 値の書き方は表のセルと同じ（数値は十進、文字は引用符の有無どちらでも同じ値、真偽は `true`／`false`）。`null` は値がないことを表す。
- 表にない入力名は拒否し、読む入力名を列挙する。表がない決定も拒否し、Workspaceが持つ決定を列挙する。
- 読み取り専用で、Sourceを変更しない（試験で byte 一致を固定）。

### 51.4 固定した独立Expected

`internal/workspace/decision_inference_test.go`、`internal/workspace/decision_graph_test.go`、`cmd/tei/cli_decide_test.go`。期待値は表の意味から手で書き、出力を読み返していない。境界（9999／10000）、開閉、空値、未読、競合、型の不一致、入力名の誤り、Source不変を別々に固定する。

### 51.5 未接続

1. **実DBの行からの記録**：`tei decide` は呼出し側が書いた記録だけを扱う。実PostgreSQLの行を `DecisionRecord` へ写すReaderは未実装。
2. **生成Goへの投影**：表から分岐を生成する経路は未実装。
3. **決定から決定への依存**：構文が無いので、グラフの循環検査も無い。 → **2026-12-06 追記**：§61 で構文と循環の検査が加わった。依存を**評価へ使う**経路（順序を守る評価、順序の先の答えの受け渡し）はまだ無い。
4. **Studioの表示と編集**：未実装。
5. **hit policy**：`unique` のみ。
### 51.6 答えに理由を添える（2026-12-03）

`ApplyDecisionTable` は、当たった行だけでなく**すべての行について、なぜ当たるか・なぜ外れるか**を返すようにした。業務専門家が答えを検算するには、選ばれた行だけを見せても足りない。どの条件が成立してどれが成立しなかったかが要る。

- 行ごとに、各入力の「表が述べた条件」と「記録が持つ値」を並べ、成立したかを返す。最初に外れた条件だけで打ち切らず、全条件を返す。他の入力も同時に変わっている場合、最初の一つだけでは見えないためである。
- 条件は表のセルの書き方で述べる（`[0, 10000)`、`"standard"`）。値も表と同じ書き方で返す。
- `tei decide` の JSON にも `reasons` として出る。`TestDecidePrintsWhyEachRowDoesNotApply` と `TestDecisionInferenceSaysWhyEachRowDoesNotApply` が、行1だけが当たり、行2は金額で外れ、行3は区分で外れることを固定する。

この説明は**表が述べた条件と記録の値の比較**であり、実DBの取得範囲・未取得・RLSの影響は含まない。判断が「決められない」場合は、理由ではなく未読・値なしの入力を返す。
## 52. 実DBの行に表を当てる（2026-12-03、試験だけ）

第50・51節の表を、**実際のデータベースから読んだ行**へ当てられるようにした。既存のContract Query読み取り（`validationread.Detail`）の行を、決定表の記録へ写す。**状態は「試験だけ」**で、確かめたのはSQLiteの実DBを使う既存試験基盤の上である。実PostgreSQLのCI経路への接続と、出荷CLIからの起動は未接続。

### 52.1 接続（`validationread.Detail.ApplyDecision`）

```go
read, err := detail.ApplyDecision(table, map[string]core.CanonicalID{
    "allocation": allocationItem,
})
```

- 決定表の入力名ごとに、行が持つ項目のIDを呼出し側が明示する。`Detail` は意味IDだけを持ち、作者が書いた記号を持たないため、対応は推測せず引数で受ける。
- 入力ごとに行の値を読み、`workspace.ApplyDecisionTable` へ渡す。行ごとに `DecisionRowInference` を返し、読取の `Coverage` をそのまま持ち回る。
- **未取得とSQL NULLを分ける**。Queryが返さなかった列は `not-fetched`（読めば解ける）として、NULLは `null`（読んでも値がない）として、それぞれ別の入力状態で決定へ渡す。
- 行が持たない項目を名指した決定、入力を一つも対応づけない決定は、**一行も読む前に拒否**する。値が無いところから答えを作らないため。

### 52.2 固定した独立Expected

`internal/driver/validationread/decision_real_db_test.go`。期待値はSeedの行（割当 `1`／`0.5`／`0`／NULL、ページ2行、列を落としたQuery）から手で書き、実行結果を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 実DBの4行に表を当てる | `1` はちょうど1の行、`0.5` と `0` は `[0,1)` の行、NULLの行は `undecided` で `allocation` を名指す |
| 列を落としたQuery | 全行 `undecided`、`allocation` が未読として名指される |
| 行が持たない項目を名指す | 拒否（一行も読まない） |
| 入力の対応がない | 拒否 |
| ページ（`CoveragePartial`） | 読取の `partial` をそのまま持ち回り、2行だけを返す |

### 52.3 主張しないこと

- `Coverage` は呼出し側が述べた読取の主張であり、その行が関係の全行である証明ではない。部分読取の上の決定は、その行についてだけ答える。「その読取のどの行も当たらなかった」を「業務に当てはまる記録が無い」へ昇格しない（第32節の非対称性）。
- 決定の答えは業務の答えでも、操作の許可でもない。Ownerの受理は別である。
- 実装は `unique` のみ。`first`／`any`／`collect` は必要が実証されてから。

### 52.4 次

1. 実PostgreSQLのCI経路（`TEI_VIEW_PG_DSN` を使う既存スイート）から決定表を起動する。
2. 出荷CLIの `tei view` に、行ごとの決定の答えを載せる。
3. 生成Goへの投影、Studioの表示と編集。
## 53. 表からGoを生成し、生成物を実行して照合する（2026-12-03、試験だけ）

第49節の R3 が挙げた「表を変えると生成物が変わる」を、限定した一枚の表で実装した。**状態は「試験だけ」**で、製品の `tei self-build` 経路・Build Intent・Artifact Receipt には接続していない。

### 53.1 生成物（`internal/codegen/decisiongen`）

一つの表から一つのGoファイルを出す。生成物は純粋関数で、記録の値だけから答えを返す。

- `Decide<Operator>`（例 `DecideSalesDiscountRate`）が `DecisionAnswer{Outcome, Row, Answer}` を返す。
- 未読（`DecisionInputUnread`）と値なし（`DecisionInputNull`）を最初に判定し、`undecided` を返す。既定値で埋めない。
- 行の条件は**表のセルの順に**if 文として並ぶ。範囲は `decisionNumberAtLeast`／`decisionNumberAtMost` に委譲し、十進の比較は一箇所（`support.go`）に置く。生成される分岐は `>= lower && < upper` の形で読める。
- 二行が当たれば `conflict` を返し、行順で裁定しない。
- ファイルの先頭に「どの表から生成したか」（演算子ID・Sourceパス）を書く。手で編集しないことを明示する。

`Generate` は `unique` 以外の hit policy、行のない表、数値・文字・真偽以外の入力を持つ表を**生成せずに拒否**する。生成できない表を、表が言っていない行選択をする関数へ落とさないため。

### 53.2 固定した独立Expected

`internal/codegen/decisiongen/decisiongen_test.go` は、生成したGoを**実際に `go run` でビルドして実行**し、出力を表の意味から手で書いた期待と照合する。

| 記録 | 期待 |
| --- | --- |
| `"standard"` / `9999` | 行1、答え `0` |
| `"standard"` / `10000` | 行2、答え `5`（境界は行2） |
| `"premium"` / `0` | 行3、答え `10` |
| `"gold"` / `5000` | `no-match` |
| `"standard"` / NULL | `undecided` |
| `"standard"` / 未読 | `undecided` |

さらに、表の上限を 10000 から 9000 へ変えると、生成Goの該当箇所が `"10000"` から `"9000"` へ変わり、古い値が残らないことを固定する。**生成物を読み返して期待にするのではなく、表の変更が生成物へ伝わること自体を検査している。**

### 53.3 主張しないこと

- 生成物は製品の `tei self-build` 経路を通っていない。Build Intent・Builder の消費・Artifact の外部測定・独立Consumer の受領は別資格である（第49節の R3）。
- 生成した関数の答えは業務の答えでも操作の許可でもない。
- 生成物は `unique` の表だけを扱う。
- 生成した Go を製品の Source として受理したわけではない。表が正本で、Go は投影である。

## 54. 決定の一覧を、業務専門家が読める形で出す（2026-12-03、試験だけ）

第50〜53節の決定を、業務専門家が自分で一望できる入口として `tei decisions` を足した。**状態は「試験だけ」**で、Studioの画面と実PostgreSQLのCI経路は未接続。

### 54.1 何を出すか

```text
$ tei decisions -workspace .
sales.rate	unique	semantic/sales/decisions.tei.md
	reads member_class: text
	reads purchase_amount: number
	row 1	member_class "standard" / purchase_amount 0 ..< 10000	answer 0
	row 2	member_class "standard" / purchase_amount 10000 ..	answer 5
	row 3	member_class "premium" / purchase_amount 0 ..	answer 10
```

- **決定・入力・行・答え**を、表が述べたとおりに出す。行番号は業務の読者が数える1始まり。
- 解析が見つけた finding（`overlap`／`gap`／`unproved`）と、その**反例の記録**も並べる。表を開かなくても、なぜ指摘されたかが読める。
- `-operator` で一つに絞れる。`-format json` で同じ内容を機械可読に返す。応答は封筒（`schemaVersion`は`tei.cli.decisions/v1`、`ok`、`result`）で、一覧は`result`の中にある（2026-12-09、#6961の順序6）。失敗は同じ封筒の`error`（`code`・`message`）で、`-format json`を要求した呼出しだけが標準出力へ1件返す。markdown・mermaidのページと図は従来のバイトのままである。
- 読み取り専用。表の一覧を出すだけで、決定を受理したことにはならない。

### 54.2 固定した独立Expected

`cmd/tei/cli_decisions_test.go` が、一覧の内容・finding と反例・テキスト形式・未知の決定の拒否・一件への絞り込みを固定する。期待値は表から手で書いた。

### 54.3 この一覧が主張しないこと

- 一覧に出たことは、決定が業務として正しいことも、Ownerが受理したことも意味しない。
- finding が無いことは「表が正しい」ではなく「この解析が反例を証明できなかった」である（第50節）。
- 実DBの行への適用結果は出さない。`tei decide` が一枚の記録へ当て、`validationread.Detail.ApplyDecision` が実DBの行へ当てる。一覧は表そのものを見せる。

### 54.4 残り

1. **Studioの表示と編集**：同じ内容を画面に出し、一意のセルだけを局所Patchする。
2. **実PostgreSQLのCI経路**：`TEI_VIEW_PG_DSN` のスイートから決定表を起動し、行ごとの答えを独立Expectedと照合する。
3. **`tei view` への行ごとの答え**：既存の行別表示へ決定の答えを並べる。
4. **hit policy の追加**：必要が実証された場合だけ。
## 55. 決定が答える範囲を業務の言葉で宣言する（2026-12-04、試験だけ）

第50節で「行が書いた最小の境界より下は報告しない」と決めた理由は、そこが入力の型のDomainの問題であって表の穴ではない、という区別だった。だが**業務がその範囲を述べている場合**は、述べた範囲と行の間の穴を証明できる。その宣言を足した。**状態は「試験だけ」**。

### 55.1 書き方

```markdown
<!-- tei: decision of sales.rate unique within purchase_amount 0 .. -->
| purchase_amount | answer |
| --- | --- |
| 2 .. | 0 |
```

- 印の後ろに `within <入力> <範囲>` を書く。範囲は表のセルと同じ書き方（`0 ..`、`0 ..< 10000`）。
- 二つ目の入力は `within` を重ねて書く。
- 一つの入力に一つの範囲だけ。同じ入力を二度boundすると拒否する。
- 数値以外の入力（文字・真偽）への範囲は拒否する。順序が無い型に順序を書かないため。
- 表が読まない入力へのboundは拒否する。表が答えない記録について何も言わないため。

### 55.2 証明すること

宣言された範囲のうち、行が書いた範囲より**下**にある記録で、どの行も受け取らないものを `gap` として報告する。

| 表 | 期待 |
| --- | --- |
| domain `0 ..`、行 `2 ..` | `gap`。反例は `1` |
| domain `0 ..`、行 `1 ..` | `gap`。反例は `0.5`（2026-12-30 修正。以前は、行が答える `1` を示していた） |
| domain `0 .. 50`、行 `1000 ..` | `gap`。反例は `25`（宣言した範囲の中から選ぶ） |
| domain `2 ..`、行 `2 ..` | 何も報告しない（行と同じ起点） |
| domain なし、行 `2 ..` | 何も報告しない（範囲が宣言されていない） |
| domain が文字入力 | 拒否（順序が無い） |
| domain が表にない入力 | 拒否（表が答えない） |
| 同じ入力を二度 | 拒否（一つの入力に一つの範囲） |

反例は、宣言した範囲のうち最も低い行より下の部分から、その中点を選ぶ。

**宣言が無いことは「無制限」ではなく「何も述べていない」**。解析は黙り、`unproved` としても報告しない（表が述べていないことを「証明できない」と報告すると、宣言を足せば消える指摘が常に出てしまう）。この区別は第50節の「証明しないことも同じ強さで書く」をそのまま保つ。

### 55.3 固定した独立Expected

`internal/workspace/decision_domain_test.go` と `internal/syntax/rule_decision_authoring_test.go`。期待値は表と宣言から手で書き、解析の出力を読み返していない。

### 55.4 未接続

- 文字・真偽入力のDomainを宣言する書き方（値の集合）は未定。順序が無いので範囲では書けない。
- 複数の数値入力がある場合のDomainの合成は未実装（現在は数値入力が一つの表だけ gap を解析する）。 → **2026-12-06 追記**：列ごとの証明を実装した（第71節）。Domainの**合成**（一つの範囲に畳むこと）は依然としてしない。列ごとに、その列のDomainをその列の行に当てる。
- Studioの表示と局所Patch、実PostgreSQLのCI経路は未接続。

## 56. 決定表を業務専門家が共有できる一枚のページにする（2026-12-04、試験だけ）

第54節の一覧は端末で読む形だった。同じ内容を**そのまま配れるMarkdownのページ**として出す `tei decisions -format markdown` を足した。**状態は「試験だけ」**。

### 56.1 何を出すか

```markdown
# sales.rate

- 定義: `semantic/sales/decisions.tei.md`
- 一致方針: `unique`（一つの記録に当たる行はちょうど一つ）

## 読む値

| 入力 | 型 |
| --- | --- |
| member_class | text |
| purchase_amount | number |

## 判定表

| 行 | member_class | purchase_amount | 答え |
| --- | --- | --- | --- |
| 1 | member_class "standard" | purchase_amount 0 ..< 10000 | 0 |
| 2 | member_class "standard" | purchase_amount 10000 .. | 5 |
| 3 | member_class "premium" | purchase_amount 0 .. | 10 |

## 検査結果
...
```

- 表そのもの（入力・行・答え）と、解析の結果を一枚にまとめる。条件セルは表の書き方のまま（`purchase_amount 0 ..< 10000`）。
- 指摘には**反例の記録**（`member_class = "standard", purchase_amount = 4500`）と関係する行を添える。
- 指摘が無いときは「証明できた重複も漏れもありません」と書き、**続けて「これは表が正しいという意味ではありません」**と書く。解析が見ていない範囲（実DBの行、他の規則との一致、Ownerの受理）を同じ段落で名指す。
- 解析が決められないときは「この解析では決められない」の節を出す。黙って何も書かない、をしない。
- ページは投影であって正本ではない。ページを編集しても決定は変わらない（Sourceだけが決定を書く場所）。試験でSourceのbyte不変を固定した。

### 56.2 固定した独立Expected

`internal/workspace/decision_report_test.go` と `cmd/tei/cli_decisions_test.go`。期待値は表と解析から手で書き、レンダラの出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 表のページ | 演算子・Source・一致方針・入力・全行・全答えを含む |
| 重複のある表 | 見出し・メッセージ・反例・関係する行を含む |
| 指摘の無い表 | 「証明できた重複も漏れもありません」と「表が正しいという意味ではありません」を併記 |
| 決められない表 | 「この解析では決められない」を出す |
| ページの生成 | Sourceのbyteが変わらない |
| 複数の決定 | 各決定に一枚ずつ、Loadの順 |

### 56.3 主張しないこと

- ページは業務の答えを受理したものではない。Ownerの受理、実DBの行への適用、生成Goへの投影は別資格。
- ページの見た目（レイアウト・強調）は意味ではない。強調を変えても決定は変わらない。
- 実DBの取得範囲・RLS・未取得は、この解析の対象外（第52節）。


## 57. 答えの型を宣言し、すべての答えを一つの契約で確かめる（2026-12-04、試験だけ）

第50節の表は答えを「書かれたとおりの文字列」として持っていた。同じ表の中で `0` と `"0"` が混ざり得て、読み手はどちらが数値かを見分けられなかった。印に答えの型を書けるようにし、すべての答えをその一つの契約で確かめる。**状態は「試験だけ」**。

### 57.1 書き方

```markdown
<!-- tei: decision of sales.rate unique answers number -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
```

- `answers number`／`answers text`／`answers truth` の三つ。`within` と `answers` はどちらが先でもよい。
- 数値は十進、文字は二重引用符、真偽は `true`／`false`。表のセルと同じ書き方（第8.3節）。
- 型を書かない表は、従来どおりセルを書かれたとおりに持つ。**型の宣言は任意**である。書かなければ何も確かめない。

### 57.2 何を拒否するか

| 宣言 | 拒否する答え | 理由 |
| --- | --- | --- |
| `number` | `"0"` | 文字として書かれた答えを数値として読まない |
| `text` | `0` | 引用符のない答えを文字として読まない |
| `truth` | `1` | 数値を真偽として読まない |
| 未知の型（`date` など） | 印の位置 | 読まない語を黙って受け入れない |

拒否は答えのセルを指す。作者が書いた場所へ返すためである。

### 57.3 この宣言がすること・しないこと

- **すること**：表の中の答えが一つの型であることを保証し、推論（第51節）とレポート（第56節）が答えを型として扱えるようにする。
- **しないこと**：答えの意味を決めない。業務的な妥当性（この割引率が正しいか）、他の規則との整合、Ownerの受理は別である。
- 答えの型と入力の型は別の宣言である。入力は演算子の署名が決め、答えは表の印が決める。

### 57.4 固定した独立Expected

`internal/workspace/decision_answer_kind_test.go`。期待値は表と宣言から手で書き、解決器の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 宣言の読み取り | 解決済みの表に型が残る |
| 型に合わない答え | 三つの型それぞれで拒否、セルを指す |
| 宣言なし | セルを書かれたとおりに保つ |
| `within` と `answers` の順 | どちらでも同じ結果 |
| 未知の型 | 印で拒否 |
## 58. 一枚の表を、記録の集まりへ一度に当てる（2026-12-04、試験だけ）

`tei decide` は一件の記録しか扱えなかった。業務専門家が実際にやることは、**手元の記録の集まり**（CSVや表計算の写し、抽出した行）に同じ判断を当てて、どこが答えられないかを見ることである。その一括形を足した。**状態は「試験だけ」**。

### 58.1 書き方

```text
$ tei decide -workspace . -operator sales.rate -records records.json
```

`records.json` は記録の配列で、各要素は入力名から値への対応である。

```json
[
  {"member_class": "standard", "purchase_amount": "9999"},
  {"member_class": "standard", "purchase_amount": "5000"},
  {"member_class": "standard", "purchase_amount": null}
]
```

- 値の書き方は `-values` と同じ。数値は十進、文字は引用符の有無どちらでも同じ値、真偽は `true`／`false`、`null` は値がないこと。
- JSONの数値（`5000`）と文字列（`"5000"`）は同じ値として読む。手書きのファイルではどちらも現れる。
- `-values` と `-records` は同時に書けない（記録を二度述べることになる）。

### 58.2 何を返すか

- 記録ごとに `matched`／`no-match`／`conflict`／`undecided` と、当たった行・答え・欠けている入力・未読の入力を返す。`index` はファイル内の位置（0始まり）で、ファイルの行と対応づけられる。
- 先頭に**集計**（`matched 3, no-match 1, undecided 1`）を出す。表が多くの記録を答えられないとき、それが一目で見える。
- **一件が決められないことは、実行を止めない。** 集まりを渡した人は、その行だけでなく、渡したすべての行の結果を見たい。一件ずつ止めると、最初の問題より後ろが見えない。
- 型の合わない値は、記録の位置と入力名を添えて拒否する。

### 58.3 主張しないこと

- 記録は呼出し側が渡したものである。実DBから読んだか、業務の全記録かは、この一括形では分からない。
- 答えは業務の答えでも操作の許可でもない。
- 記録ごとの判定は独立で、他の記録の答えに影響されない。ただし、同じ記録に対して表の外の値（時点・組織・他の規則）が変わることは、この形では扱わない。

### 58.4 固定した独立Expected

`internal/workspace/decision_inference_test.go`（一括の型と集計）、`cmd/tei/cli_decide_batch_test.go`（CLIの一括経路）。期待値は表から手で書き、実行結果を読み返していない。

| 記録 | 期待 |
| --- | --- |
| `9999` / `10000` / `premium 0` | 行1／行2／行3、答え 0／5／10 |
| `gold 5000` | `no-match` |
| `purchase_amount: null` | `undecided`、欠けは `purchase_amount` |
| JSON数値 `5000` と文字列 `"5000"` | 同じ行・同じ答え |
| 空の配列 | 0件、集計0 |
| 型の合わない値 | 記録の位置と入力名を添えて拒否 |
| `-values` と `-records` の同時指定 | 拒否 |

## 59. 同じ条件を二度書いた行を、重複として名指す（2026-12-05、試験だけ）

第50節の解析は、二行の条件が交わることを `overlap` として報告していた。だが「同じ条件を二度書いた」場合は、交わる二つの**異なる**条件とは別の欠陥である。多くは貼り付けの残りで、二行目が単独で選ばれることは決してない。`duplicate` として区別した。**状態は「試験だけ」**。

### 59.1 何が違うか

| 種類 | 何が起きているか | 作者がすること |
| --- | --- | --- |
| `overlap` | 二つの異なる条件が同じ記録に当たる（業務上の衝突の候補） | どちらの条件を狭めるか、優先順位を明示するかを決める |
| `duplicate` | 同じ条件が二度書かれている（貼り付けの残り） | 二行目を消す |

同じ欠陥を二度名指さないため、`duplicate` と判定した組は `overlap` の報告から除く。三行が同一なら三組の `duplicate` を報告する（どの行が重なっているかをすべて見せる）。

### 59.2 何を報告するか

- 行番号（1始まり）と、両方の条件セルの位置。
- 答えが違うときは両方の答えを名指す（`"0"` と `"5"`）。同じ条件で違う答えは、作者がどちらを残すかを決める必要があるため。
- コードは `DECISION_DUPLICATE`（警告）。`tei validate` が報告する。

### 59.3 固定した独立Expected

`internal/workspace/decision_duplicate_test.go`。期待値は表から手で書き、解析の出力を読み返していない。

| 表 | 期待 |
| --- | --- |
| 同じ行を二度 | `duplicate` 1件（行1と2、セル2つ）、`overlap` 0件 |
| 同じ条件で答えが違う | メッセージが両方の答えを名指す |
| 一行だけ違う二行 | `duplicate` 0件、`overlap` 1件 |
| 三行が同一 | `duplicate` 3組 |

## 60. 決定グラフを、業務専門家が開ける図にする（2026-12-05、試験だけ）

第51節の決定グラフは構造として存在したが、読むには Go の型をたどる必要があった。表と同じ Markdown に置ける Mermaid の図として出力する `tei decisions -format mermaid` を足した。**状態は「試験だけ」**。

### 60.1 何を出すか

````markdown
## 決定グラフ

決定と、それが読む入力の関係を図で示します。
角の丸い箱が決定、上下の丸い箱が入力です。実線矢印は「この決定がその入力を読む」を表します。
点線矢印は「この決定はあの決定の後に当てる」という順序の宣言を表します。

```mermaid
flowchart LR
  d0(["sales.band"])
  d1(["sales.rate"])
  i0(["member_class"])
  i1(["purchase_amount"])
  i2(["member_class"])
  i3(["purchase_amount"])
  d0 --> i0
  d0 --> i1
  d1 --> i2
  d1 --> i3
```

この図は表が述べた構造の写しです。行・答え・検査結果は含みません。
図の配置は意味ではなく、箱や矢印を足すことが意味の変更です。
````

- 決定と入力の箱、決定が入力を読む矢印だけを描く。行・答え・finding は含めない（それらは §56 のページが持つ）。
- **同じ構造なら同じ図になる。** 決定と入力をソートした順で書き、Mermaid の識別子もその位置から作る。文書を読んだ順やノードの追加順に依存しないので、差分に現れた変更は本当の構造変更である。
- Mermaid の識別子に canonical ID は使えない（点を含む）。業務の名前はラベルに出るので、読者は業務名で読める。
- **順序の辺も描く**（§62）。点線矢印で描き、入力を読む実線と区別する。

### 60.2 固定した独立Expected

`internal/workspace/decision_diagram_test.go`、`cmd/tei/cli_decisions_test.go`。期待値は表から手で書き、レンダラの出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 二つの決定と四つの入力 | 箱2つ・入力4つ、矢印4本、名前がすべて出る |
| 同じ構造・別の値と別の文書順 | バイト同一の図 |
| 図に出さないもの | セルの値・行・答え |
| 決定のない Workspace | ノード0、flowchart だけ |
| ページの説明 | 「構造の写し」「行・答え・検査結果は含みません」 |
| 未知の形式 | 拒否、書ける形式を名指す |

### 60.3 主張しないこと

- 図の配置・向き・色は意味ではない。箱や矢印を足すことが意味の変更である。
- 図は決定の答えも、規則との整合も、実DBの行も示さない。構造だけである。
- 図を編集しても決定は変わらない。Source だけが決定を書く場所である。
## 61. 決定どうしの順序を宣言し、循環を名指す（2026-12-05、試験だけ）

第51節の決定グラフは「決定と入力」の節点だけで、決定から決定への辺を持たなかった。理由は「表も演算子の署名も他の決定を名指さない」ことで、循環を「無い」と主張すると構文上の制約を証明と取り違えるためだった。**印に順序を書けるようにし、辺と循環を実質化した。** 状態は「試験だけ」。

### 61.1 書き方

```markdown
<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |
```

- 印の後ろに `after <演算子>` を書く。「この決定は、その決定の後に当てる」という順序の宣言である。
- `within`・`answers`・`after` は任意の順で書ける。`within` は入力ごとに一回、`answers` は表ごとに一回、`after` は決定ごとに一回。
- 同じ決定を二度 `after` に書くことは拒否する。

### 61.2 何を拒否するか

| 宣言 | 拒否 | 理由 |
| --- | --- | --- |
| 存在しない決定を `after` に書く | その語の位置 | どこも指さない依存を検査で見落とさない |
| 自分自身を `after` に書く | その語の位置 | 自分の答えを待つ決定は終わらない |
| 同じ決定を二度 `after` に書く | その語の位置 | 一つの順序は一度だけ述べる |
| 循環する連鎖（A→B→A、A→B→C→A） | 解析の finding | 表からだけでは決められない |

循環は**読み込みを止めない**。決定表は読めており、止めるべきは「この連鎖からは答えが出ない」という解析の結論だから、finding として報告する（第50節の他の解析と同じ位置づけ）。存在しない決定・自己依存・重複した依存は、表が指す対象が無いという読み取りの誤りなので拒否する。

> **2026-12-06 改訂**：循環の finding の **種類**を `unproved` から `cycle` に変えた。**循環は分析が証明した欠陥**であり、「分析が決められなかった」ではない。決められないのは**答え**であり、それは結果である。表どうしが矛盾していることと、この検査が決められないことは別のことなので、種類を分ける。**読み込みを止めないという判断は変えない**（`cycle` も警告である）。`tei validate` のコードも `DECISION_CYCLE` として区別する（第64節）。

**前方参照**（後ろで宣言された決定を `after` に書く）は受理する。宣言集合を Load 全体から作るため、文書順は依存の有無に影響しない。

### 61.3 グラフが持つもの

`DecisionGraph` は次を持つ。

| 欄 | 内容 |
| --- | --- |
| `Nodes` | 決定と入力の節点 |
| `Edges` | 決定が入力を読む辺 |
| `DecisionEdges` | `after` で宣言された決定間の辺 |
| `Cycles` | 循環した連鎖（開始位置に依存しない一意な表現） |

同じ環を三通りの開始位置から三回報告しないよう、環は正規化した鍵で一度だけ数える。

### 61.4 固定した独立Expected

`internal/workspace/decision_dependency_test.go`。期待値は表から手で書き、解析の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `after sales.rate` | 辺が一本、`final_rate` → `rate` |
| A→B→A | 循環1件、決定2件、finding が両方を名指す |
| A→B→C→A | 循環1件、決定3件（三回報告しない） |
| 存在しない決定 | 拒否、その名前を含む |
| 自己依存 | 拒否、「after itself」 |
| 同じ依存を二度 | 拒否、「more than once」 |
| 前方参照（後ろで宣言） | 受理（宣言集合は Load 全体から作る） |

### 61.5 主張しないこと

- 順序の宣言は、その順序で実際に実行したことの証明ではない。`after` は「先に決めるべき」という表の主張である。
- 循環が無いことは「決定どうしが独立」の証明ではない。`after` を書かなければ辺は無い。
- `after` の先の決定の答えを、この決定の入力として読む経路はまだ無い（第51節の入力は演算子の署名が決める）。順序の宣言と答えの受け渡しは別である。

## 62. 順序の宣言を、一覧と図へ出す（2026-12-06、試験だけ）

第61節の `after` を main で実際に動かして確かめたところ、**宣言は読み取られ、循環も finding として報告された**。だが、その宣言は**一覧と図に出るまで届いていなかった**。その穴を埋めた。**状態は「試験だけ」**。

### 62.1 実走で確かめたこと（#7206 の取り込み）

第61節の `after` は #7206 で main に入った。分岐をaraus、**実Workspace**（三つの決定：一つの無関係なものと、互いを待つ二つのもの）へ `tei decisions` を実行して確かめた。

| 確かめたこと | 結果 |
| --- | --- |
| `go build ./...` と `go vet ./internal/workspace ./cmd/tei` | PASS |
| `go test -run 'TestDecision' ./internal/syntax ./internal/workspace ./internal/operations ./cmd/tei` | PASS |
| 実Workspaceを `tei decisions -format text` で読む | 循環の finding は出る |
| 実Workspaceを `tei decisions -format mermaid` で読む | **`after` の辺が出ない**（穴1） |
| 実Workspaceを `tei decisions -format json` で読む | **循環の finding が無関係な決定に付く**（穴2） |

### 62.2 穴2：finding が無関係な決定に付いていた

`buildDecisionsReport` は、グラフ全体の finding を**一覧の先頭**の決定に付けていた。説明は「最初の決定に付ける」と書いていたが、コードは `report.Decisions[0]` だった。実Workspaceでは、`rate` と `final_rate` の循環が `audit` に付いて、`audit` に問題があるように読めた。**finding が関係のない決定に付ければ、その決定に嘘をつくことになる。**

**finding は、それが名指す決定に付く。**

- `DecisionFinding` に `Decisions`（その finding が関係する決定）を足す。グラフの finding は、名指す決定を名指す。
- CLIは、そのうち**一覧が持つ**最初の決定に付ける。名指す決定が一覧に無ければ、**どの決定にも付けない**。`-operator` で一つを聞いたときは、その決定が関係する finding だけが出る。
- JSONには finding の `decisions` 配列を出す。メッセージを読まなくても、finding が関係する決定が分かる。

### 62.3 穴1：図に順序の辺が出ていなかった

第60節の図は「決定と、それが読む入力の関係」を描く。`after` は表が述べた構造なので、図にも属する。**点線矢印**（`-.->`）で描く。実線（`-->`）が「入力を読む」を表すのに対し、点線は「この決定はあの決定の後に当てる」という順序の宣言を表す。ページの説明も二つの矢印を名指す。

### 62.4 固定した独立Expected

`internal/workspace/decision_order_diagram_test.go` と `cmd/tei/cli_decisions_attribution_test.go`。期待値は表から手で書き、出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `after` のある図 | 点線矢印が一本、`final_rate` の箱から `rate` の箱へ、入力の辺はそのまま残る |
| `after` のない図 | 点線矢印0本 |
| 図の説明 | 点線矢印が順序の宣言であることを名指す |
| 循環のある一覧 | 循環の finding は循環の中の決定に付き、無関係な決定には付かない |
| `-operator` で循環の一方を聞いた | その finding が出る |
| `-operator` で無関係な決定を聞いた | その finding が出ない |
| テキスト形式 | JSONと同じように、finding が関係する決定の下に出る |
| JSON | finding の `decisions` が循環の二つの決定を名指す |

### 62.5 主張しないこと

- finding を付け直しても、循環が業務上の問題だと判定したわけではない。`unproved` のままであり、Ownerの受理でも実DBの適用でもない。
- 図に点線矢印が増えたことは、順序の宣言が実行されたことを意味しない（第61.5節と同じ）。
- 決定の順序を実際に守って評価する経路は無い。`after` の先の決定の答えを、この決定の入力として読む経路も未実装である（第61.5節）。
- §62.1 の実走は**三つの決定** workspaces での観察である。数千決定规模的 graphs での実測はしていない。

## 63. 循環の検査が経路を数えないようにする（2026-12-06、試験だけ）

第61節の循環の検査は、**すべての単純路を列挙して**その中に循環があるかを見ていた。循環が**無い**グラフでも経路の数が指数的に増えるので、決定が増えるほど時間が急に増える。**状態は「試験だけ」**。

### 63.1 実走で確かめたこと

`tei decisions` を実Workspaceへ実行し、決定を一行ずつ、**それぞれの決定が直前の二つを待つ**という形（経路の数がフィボナッチ数になる形）で並べた。

| 決定の数 | 応答時間（検査を直す前） |
| --- | --- |
| 20 | 68 ms |
| 25 | 207 ms |
| 28 | 855 ms |
| 30 | 1,934 ms |
| 32 | 4,432 ms |

**決定が二つ増えるごとに約2.6倍**、つまり決定の数に対して指数的である。40決定なら数時間、50決定なら日数となる。**業務で層別に並べた決定表はちょうどこの形になる**ので、罕見ではない。

### 63.2 直した年月日

**循環が無いグラフには、経路を歩かずに答える。**

- 互いに到達できる決定のグループ（強連結成分）を、辺の数に比例する時間で求める。Kosarajuの二回走査で、決定を固定順に訪れて答えを同じにする。
- 循環の上にある決定は、**二つ以上のグループ**に属する決定と、自分自身に到達する決定である。
- **循環に到達できる決定**を、辺を逆にたどって求める。これは、循環へ到達できる決定の集合である。
- 検査はこの集合だけ歩く。集合の外へ続く枝は、循環を閉じられないので捨てても、**報告される循環は一つも減らない**。

**報告は変わらない。** 同じ辺からは同じ循環が同じ順で同じ名前で報告される。捨てられるのは循環を閉じられない枝だけだからである。

### 63.3 実走で確かめたこと（直した後）

| 決定の数 | 応答時間（検査を直した後） |
| --- | --- |
| 20 | 60 ms |
| 25 | 54 ms |
| 28 | 57 ms |
| 30 | 80 ms |
| 32 | 81 ms |
| 40 | 64 ms |

**一定で、決定の数に依らない。** 32決定で 4,432 ms が 81 ms になった。

循環が**ある**場合の答えも変えない。30決定の列の最初が最後を待つ（**一つの循環**）Workspaceで、**循環が一つ**報告され、30決定すべてが名指された。

### 63.4 固定した独立Expected

`internal/workspace/decision_cycle_scale_test.go`。期待値は辺から手で書き、**30秒で答えが出なければ失敗**する（回答を待つのであって、経路を数えて待つのではない）。

| 確かめたこと | 期待 |
| --- | --- |
| 40決定の鎖（循環が無い） | 循環ゼロ、30秒で答える |
| 40決定の鎖の末尾に二決定の循環 | 循環1件、二つの決定、30秒で答える |

既存の `internal/workspace/decision_dependency_test.go`（二決定の循環、三決定の循環）も、報告が変わらないことを固定する。

### 63.5 主張しないこと

- **循環の数自体が指数的になりうる。** すべての単純循環を報告する以上、報告する循環の数が大きければ、そのぶん報告も大きい。本節が直したのは「循環が無くても経路を歩く」無駄であって、報告が巨大になる問題は別である。**循環の数が非常に多いWorkspaceでは、報告が読めない大きさになる可能性がある**ことを実測していない。
- 応答時間の数字は**手元のWindows機**での実測であり、他の環境での数値ではない。**要求された応答時間を満たすことを保証するものではない。** 判定は「決定の数に依らず一定であること」であり、数値の目標ではない。
- 循環の検査は表が述べた順序の主張に対してだけ行う。順序どおりに評価したことの証明ではない（第61.5節）。

## 64. 循環を `tei validate` へ届ける（2026-12-06、試験だけ）

第61節の循環は `tei decisions` の一覧には出ていたが、**`tei validate` には出ていなかった**。実走で確かめた。**状態は「試験だけ」**。

### 64.1 実走で確かめたこと

互いに待つ二つの決定のある Workspace へ `tei validate` を実行した。

| ビルド | 出力 |
| --- | --- |
| main（`e1a98ef2a4`） | `ok` |
| この変更 | `warning` `DECISION_CYCLE`、そして `ok` |

実出力：

```text
semantic/sales/decisions.tei.md:8:23	warning	DECISION_CYCLE	the decisions wait for each other: sales.final_rate -> sales.rate; a decision in a cycle cannot be decided from the tables alone
ok
```

**`tei validate` は受入れの門**である（NOW.mdの到達点）。循環を含むWorkspaceが `ok` になるなら、**門が黙っている**。規則の重複（第59節）や重なり（第50節）は門が報告するのに、循環だけが黙っていた。

### 64.2 何を足したか

- `DecisionFindingKind` に `cycle` を足した（第61節の改訂を参照）。**循環は分析が証明した欠陥**であり、「分析が決められなかった」（`unproved`）とは別物だから。
- `DECISION_CYCLE`（**警告**）を `tei validate` の診断コードに足した。読む側が「表どうしが矛盾している」と「分析が決められなかった」を、コードで分けられるようにする。
- **Sourceは作者が書いた順序そのもの**を指す。循環は一つの表の中とは限らないので、Sourceはファイルと範囲の組（`DecisionFindingSource`）として持ち、表ごとのSource（`Ranges`、ファイルは表のもの）とは別に扱う。読者は自分の書いた `after` の語に送られる。
- Subjectは**循環が名指す最初の決定**。循環は決定の集合についての主張なので、診断はSubjectを一つしか持てないから、その一つに載せる（第62節の一覧と同じ規則）。

### 64.3 固定した独立Expected

`internal/operations/decision_cycle_check_test.go` と `cmd/tei/validate_decision_cycle_test.go`。期待値は表から手で書き、出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 互いに待つ二つの決定 | `DECISION_CYCLE` の警告、Subject は `sales.rate`、Source は二つ |
| Sourceの位置 | 作者が書いた `sales.rate_for_amount` と `sales.rate` の語そのもの |
| 循環しないWorkspace | `DECISION_CYCLE` を出さない |
| Workspaceの読み込み | 読み込めて、終了コード0（**門は閉じない**） |

### 64.4 まだ同じ製品の中で食い違うところ（未解決）

**`tei decide` は循環の中の決定に答えてしまう。** 実走で確認した。

```text
$ tei decide -workspace . -operator sales.rate -values "purchase_amount=500"
sales.rate	row 1	answer 0
```

同じWorkspaceで `tei decisions` は「a decision in a cycle cannot be decided from the tables alone」と報告し、`tei validate` は `DECISION_CYCLE` を出すのに、**`tei decide` は答を返す**。

**これは同じ製品の二つの入口の食い違いである。** 現在の仕様では `after` は**順序の宣言**であって評価の順序には使われていない（順序の先の答えをこの決定の入力として読む経路が無い、第61.5節）。だから `tei decide` が表の行から答えを出すこと自体は、**現在の意味論では定義された振る舞い**である。問題なのは、**ほかの検査では「答えられない」と言いながら、実行の入口では答えてしまう**ことである。

**どれが正しいかは Owner の判断である。** 候補は次の三つ。

1. **`tei decide` は循環の中で答えられないと報告する。** 「表だけからは決められない」を、どの入口でも同じ言葉で言う。**答えを返さない**ので、読者は「決まっている」と誤読しない。
2. **`tei decide` は答えを返すが、同時に循環を報告する。** 現在の意味論（`after` は評価に効かない）を保ちつつ、実行の入口でも同じ欠陥を知らせる。
3. **答えを返さない。** 一番目の案と同じ。

**このセッションでは選ばない。** どれを採るかはOwnerの判断であり、**実DBや実画面に触れない判断**なので、実走で確かめても答えが出ない。**未解決のまま記録する。**

#### 64.4.1 Owner判断のための実測（2026-12-06 追補）

循環の中の**両方**の決定へ `tei decide` を実行した。答えは**表の行からだけ**導かれ、`after` の順序は評価に一切効いていない。JSONの `reasons` がそれを示す。

```text
$ tei decide -operator sales.rate        -values "purchase_amount=500"   → row 1, answer 0
$ tei decide -operator sales.final_rate  -values "purchase_amount=500"   → row 1, answer 10
```

```json
{
  "outcome": "matched", "row": 1, "answer": "0",
  "reasons": [{"row": 1, "applies": true,
    "conditions": [{"input": "purchase_amount", "stated": "[0, +inf)", "held": "500", "matched": true}]}]
}
```

確かめた入力状態と結果：

| 入力状態 | `tei decide` の返し | 読めること |
| --- | --- | --- |
| 値がある（`500`） | `matched`、答え、理由つき | 表の行が当たったとだけ述べる。循環への言及は**無い** |
| 値がNULL（`null`） | `undecided (no value: purchase_amount)` | 値がないことは正直に返す。ここでも循環への言及は**無い** |
| 別の決定（`final_rate`） | `matched`、答え10 | 循環の中の**どの**決定でも同じ。答えは出る |

**Owner判断に効く事実は三つ。**

1. **答えの根拠は完全に表の内側にある。** `reasons` は行の条件と記録の値だけを述べ、`after` の先の決定の答えは使っていない。つまり案2（答えと循環の併記）は、現在の意味論と**矛盾しない**。
2. **`undecided` の経路はすでに「答えられない理由」を返す形を持つ。** 値がないときは `(no value: purchase_amount)` と返す。循環を「答えられない理由」として同じ形に載せるなら、案1は既存の出力契約に**自然に**収まる。
3. **入口ごとの言葉の差は読者に届く。** 同じWorkspaceで、`tei decisions` は「cannot be decided」、`tei validate` は `DECISION_CYCLE`、共有ページは「循環」と書き、`tei decide` だけが黙って答える。四つの入口のうち三つが警告し、一つが答える。

**案1と案2の差は「答えを消すか」であり、実測で決められない。** 業務専門家が「決まっている」と誤読するかどうかは、実利用の観察が必要である。**判断はOwnerに残す。**

### 64.5 主張しないこと

- `DECISION_CYCLE` は**循環がある**ことを報告する。**循環が無い**ことは「決定どうしが独立」の証明ではない（`after` を書かなければ辺は無い、第61.5節）。
- 警告である。**Workspaceを拒否しない**ので、循環を含むWorkspaceは読み込める（第61.2節の判断を保つ）。
- 循環の中の決定を**評価した**ことではない。順序どおりの評価の経路はまだ無い（第61.5節）。

## 65. 決定の答えを、実DBを読む `tei view` の行に載せる（2026-12-06、試験だけ）

第52節で `validationread.Detail.ApplyDecision` を作ったが、出荷CLIの `tei view -environment` はその答えを出していなかった。読んだ行と同じ画面に決定の答えを並べ、業務専門家が「この行はどの行で答えられ、どの行で答えられないか」を一度に見られるようにした。**状態は「試験だけ」**（実PostgreSQLのCI経路では未検証）。

### 65.1 何を足したか

`tei view -environment -format json` の結果に二つを足した。

| 欄 | 内容 |
| --- | --- |
| `decisionTables` | この読み取りが適用した決定表。演算子・Source・一致方針・入力（名前と、行が持つ項目ID） |
| `decisionPerRow` | 行の業務主キーごとの、決定ごとの答え |

答えは `matched`／`no-match`／`conflict`／`undecided` の四つで、`matched` は行番号と答え、`conflict` は当たった行、`undecided` は欠けた入力（`missing`）と未読の入力（`unread`）を名指す。

**行の位置ではなく業務主キーで指す。** 行番号は読み取りの並びで変わり得るが、主キーは業務の同一性である。

### 65.2 適用する表と、しない表

- 表のすべての入力が、**その行が持つ項目**に解決できたときだけ適用する。
- 解決できない表は**スキップ**し、読み取りを失敗させない。別のDataについての決定表は、この行についての決定ではない。
- 適用した表は `decisionTables` に載るので、何を適用し何を適用しなかったかが読める。

### 65.3 読取の資格を混ぜない

`decisionPerRow` の答えは、**その読み取りが返した行について**の答えである。`Coverage` が `partial` の読み取りでは、答えもその行だけについてであり、「業務に当てはまる記録が無い」へ昇格しない（第32節の非対称性）。

### 65.4 固定した独立Expected

`cmd/tei/cli_view_decision_test.go`。期待値は表から手で書き、読み取りの出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| テスト用Workspace | 決定表を1枚持ち、演算子と入力が解決される |
| 答えの鍵 | 業務主キー（行の位置ではない） |
| 四つの読み | matched は行と答え、conflict は二行以上、undecided は欠け／未読、no-match は何も名指さない |
| 適用した表 | 演算子・Source・一致方針・解決済みの入力項目を名指す |
| 既存の読み取り | `readEnvironmentRows` の既存呼出しと試験が変わらず通る |

### 65.5 実PostgreSQLの試験を用意し、実行は未実施と記す

`cmd/tei/decision_real_postgres_test.go` が、使い捨て PostgreSQL の明細行に決定表を当てて、独立 Expected と照合する。

- 期待値は Seed と表から手で書く。`order 1001` の明細は数量 `2`, `0`、`order 1002` は `1`, `1` で、表は `0 ..< 10` に `small`、`10 ..` に `large` を答える。すべて 10 未満なので、すべての行が `small` になる。
- DSN が無いときはスキップする。**スキップは合格ではない。** この環境では PostgreSQL のバイナリが PATH に無く、DSN を設定して実行していない。CI の使い捨て DB で走らせた結果を、この節へ追記する。
- 報告する欄は `decisionTables`（適用した表と解決済みの入力項目）と `decisionPerRow`（業務主キーごとの答え）であり、行の位置では指さない。

### 65.6 主張しないこと

- 実PostgreSQLのCI経路でこの欄が出ることは、まだ確かめていない。試験は合成Workspaceと型の射影を固定する。
- `decisionPerRow` に答えがあることは、決定が業務として正しいことも、Ownerが受理したことも意味しない。
- 表を一つも適用しなかった読み取りは、決定が一致した読み取りではない。`decisionTables` が空であることは「決定表が無い」であって「決定が正しい」ではない。
## 66. 共有するページに循環を載せる（2026-12-06、試験だけ）

第56節のページは**業務専門家が共有する一枚**である。循環の中の決定について、このページが**「この解析が証明できた重複も漏れもありません」**と書いていた。実走で確かめた。**状態は「試験だけ」**。

### 66.1 実走で確かめたこと

互いに待つ二つの決定のある Workspace へ `tei decisions -format markdown` を実行した。

| ビルド | ページが書くこと |
| --- | --- |
| main（`55fa40b74e`） | 「この解析が証明できた重複も漏れもありません」**を両方の決定に** |
| この変更 | 「表どうしが互いを待っている（循環）」**を両方の決定に** |

**main のページは、同じ製品が別の入口で言う「表だけからは決められない」のと矛盾して、「何も見つからなかった」と書いていた。共有するページなので、**この矛盾は読者に届く**。一覧（テキスト・JSON）と `tei validate` は循環を報告していたのに、**共有するページだけ黙っていた**。

### 66.2 何を足したか

- `RenderDecisionReport` に、**決定の集合についての finding**を渡せるようにした。表ごとの finding だけでは、循環のような表をまたがる finding を載せる場所が無い。
- ページは、**その決定を名指す finding をすべて**載せる。循環は両方の決定に載る。一方のページだけが無言だと、共有された側が**一方の決定についてだけ**「何も見つからなかった」と読むことになるため。
- 循環の見出しは「表どうしが互いを待っている（循環）」。他の finding の見出しと同じ語彙（読者の言葉）である。

**「この解析が証明できた重複も漏れもありません」は、finding が一つも無いときだけ**書かれる。表ごとの finding に加えて循環などの finding が入るので、この文は**表だけを見ていた時のもの**ではない。

### 66.3 固定した独立Expected

`internal/workspace/decision_report_cycle_test.go`。期待値は表から手で書き、出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 循環の中の決定のページ | 「この解析が証明できた重複も漏れもありません」を**書かない** |
| 同じページ | 「表どうしが互いを待っている（循環）」と、循環の両方の決定の名前を出す |
| 循環の外側の決定のページ | 「この解析が証明できた重複も漏れもありません」を**書く**（変わらない） |

### 66.4 主張しないこと

- ページは**正本ではない**。Source だけが決定を書く。ページが増えても決定は変わらない。
- 循環を載せることは、**循環を直した**ことではない。直のは作者の側である。
- ページに出たことは、決定が業務として正しいことも、Ownerが受理したことも意味しない（§54.3と同じ）。

## 67. `after` の順序を評価へ使う経路の設計（2026-12-06、設計）

第61.5節が「順序の宣言と答えの受け渡しは別」と言い残した**答えの受け渡し**の設計である。実装はしない。**状態は「設計」**で、Ownerの判断を待つ点を明示する。

### 67.1 出発点の実測

`ApplyDecisionTable`（第51節）は、記録の値だけから答えを出す（第64.4.1節の実測）。`after` を評価に効かせるには、**順序の先の決定の答えを、この決定の入力として読む**経路が要る。入力は演算子の署名が決める（第51節）ので、**署名に無い名前を勝手に読まない**ことが境界である。

### 67.2 二つの接続候補（Owner判断を待つ）

| 候補 | 書き方（案） | 意味 | 主張しないこと |
| --- | --- | --- | --- |
| **A. 署名に決定の答えを足す** | 演算子の入力に `rate_answer: number` を宣言し、呼出し側が前段の答えを渡す | 既存の入力束縛の延長。決定は自分の署名だけを見る | `after` が自動で答えを読むわけではない。**呼出し側の責任** |
| **B. 印に読み取りを宣言する** | `after sales.rate takes rate_answer` のように、順序と読み取りを一つの印に書く | 表が**どの決定の答えをどの入力へ読むか**を宣言する | 署名と表の二つの宣言が食い違ったときの優先順位を決める判断が要る |

**候補Aの性質**：構文を足さない。`tei decide` に `-inputs` のような渡し口を足し、前段の答えを記録の値として渡す。循環の中では、答えが無いので `not-fetched` として `undecided` になる——**既存の `DecisionValueNotFetched` の意味がそのまま使える**。

**候補Bの性質**：表が自分の依存を宣言する。循環の検査（第61節）が**読み取りの循環**も検出できるようになる（今の `after` は順序の主張だけ）。ただし、署名（演算子）と表（決定）の二つの宣言の関係を新たに決めることになる。

### 67.3 どちらの候補でも変わらないこと

- **循環の中の決定は答えられない。** 候補Aでは前段の答えが渡らず `undecided`、候補Bでは読み取りの循環が拒否か警告になる。**今の「循環の中では答えが出ない」という解析の結論が、評価でも成立する。**
- **表は正本である。** 前段の答えを使っても、使ったことが答えの根拠（`reasons`）に現れる。根拠に現れない値を使ったら、その決定は表だけでは説明できない。
- **Ownerの業務受理は別**である（第61.5節と同じ）。

### 67.4 最初の一歩（実装するなら）

候補Aから始めるのが最小である。構文を足さず、**既存の入力束縛の延長**として前段の答えを渡せるようにし、`tei decide` の記録に前段の答えを載せられるようにする。その上で：

1. 実Workspaceで、前段の答えを渡した決定と渡さない決定の答えを、独立Expectedと照合する。
2. 循環の中では前段の答えが渡らないことを、`undecided` と理由で確かめる。
3. その実測を第64.4.1節に追加し、Owner判断を更新する。

**候補Bは、候補Aの実測が出てから**判断する。二つを同時に足すと、どちらの効果か分からなくなる。

### 67.5 主張しないこと

- この節は**実装していない**。候補の列挙と、どちらでも変わらない性質の整理である。
- 候補の採否は**Ownerの判断**である。第64.4節と同じく、このセッションでは選ばない。
- 候補Aの「答えが渡らず `undecided`」は、既存の `DecisionValueNotFetched` の意味から**予想**したものであって、実測していない。実装の最初の検証項目である（第66.4節）。
## 68. Studio に決定表を読み取り専用で表示する（2026-12-06、試験だけ）

第54・56・60節の決定を、Studio の読取り専用ホストから読めるようにした。**状態は「試験だけ」**で、画面（標準 Web Components）への描画は未接続。決定表を表示することは、その決定を受理したことでも編集したことでもない。

### 68.1 何を出すか

`studiohost.ReadOnly.InspectDecisions(id)` が次の文書を返す。

| 欄 | 内容 |
| --- | --- |
| `decisions` | 決定表ごとの演算子・Source・一致方針・答えの型・入力・行・`after` |
| `decisions[].findings` | 解析が見つけた finding（種別・言葉・反例・行番号） |
| `decisions[].page` | 第56節と同じ Markdown ページ |
| `graph` | 第60節と同じ Mermaid 図 |

- 行は表の順で、番号は業務の読者が数える1始まり。答えは表の書き方のまま（`"small"` のように引用符を保つ）。
- finding は反例の記録を文字で添える。Studio が「指摘なし」と表示するのは、解析が証明できなかったときだけであり、表が正しいときではない。
- ページと図は CLI と同じ関数で作る。Studio と CLI が同じモデルの違う形を示さない。

### 68.2 読む経路を一つにする

投影は `workspace.Load` の結果から作る。検証器が見たのと同じ Load の決定表を表示するので、表示と検証が別の読み取りを見ることはない。読めなかった表は投影に届かない（表示する表ではない）。

### 68.3 固定した独立Expected

`internal/studiohost/decisions_test.go`。期待値は表から手で書き、投影の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 表 | 演算子・一致方針・入力・行番号・答え（引用符を保つ） |
| ページ | CLIと同じページ（`# sales.quantity_band` を含む） |
| finding | 重複の指摘・行番号・反例 |
| 図 | Mermaid・flowchart・決定名・入力名 |
| 許可されていない Workspace | 決定0件（作り上げた文書を返さない） |

### 68.4 未接続

- 画面（標準 Web Components）への描画は未接続。この文書を読む transport を足す作業は別である。
- セルの局所Patch（一意のセルを編集する操作）は未接続。表示は読み取り専用である。
- 誰がどの Workspace を見てよいかの許可は、既存の Host の allowlist のままである。投影はそれを広げない。
## 69. `after` の先の答えを、この決定の入力として渡す（2026-12-06、試験だけ）

第67節が「候補A（署名の延長として前段の答えを渡す）から始めるのが最小」と設計し、実装していなかった**答えの受け渡し**を実装した。**状態は「試験だけ」**。

### 69.1 書き方

順序は表が `after` で述べる（第61.1節）。**どの答えがどの入力へ入るかは、呼出し側が述べる。**表は束縛を書かない（第67.2節の候補Aがそう決めた）。

```
tei decide -workspace <ws> -operator sales.final_rate \
  -values purchase_amount=5000 -feed sales.rate=band
```

- 1件の判定では `-feed <先の演算子>=<この決定の入力>` をカンマ区切りで書ける。複数件を読む `-records` と併用すると引数エラーになる。
- `-feed` を書かなければ、その入力は「誰も読まなかった」ままになる（`undecided`）。**順序を書くだけでは値は来ない**、という第67.3節の主張をそのまま実装した。

### 69.2 何をするか

`workspace.ApplyOrderedDecision` が順序を評価へ使う。

1. 表の `after` の各決定を、**同じ記録**で先に決める。
2. 先の決定が `matched` なら、その答えを束縛された入力へ書く。答えは表の書き方のまま（数は数、文字は引用符を外した文字、真偽は `true`/`false`）。
3. 先の決定が答えなかったら、その入力は `not-fetched` のまま。
4. 最後にこの決定を、束縛で埋まった記録で決める。

答えの報告には**先の決定の答えも載る**（`predecessors`）。使った答えが答えの根拠に現れる、という第67.3節の性質を、報告の形で満たす。

### 69.3 拒否するもの

| 宣言 | 拒否 | 理由 |
| --- | --- | --- |
| この決定が `after` に書いていない決定を `-feed` に書く | その名前 | 順序を述べずに答えだけ読むのは、表に無い依存 |
| この決定が読まない入力を `-feed` の宛先にする | その入力 | 読まない入力に値を入れても答えは変わらない |
| 同じ入力を二つの `-feed` の宛先にする | その入力 | 一つの入力に二つの値は入らない |
| `operator=input` でない `-feed` | 引数エラー | 束縛の書き方が壊れている |

### 69.4 循環は答えを供給しない

第67.3節は「循環の中では答えが出ない」が評価でも成立すると予想した。**実装して確かめた。**循環の中の決定は `undecided` になり、`band` を未読として名指す。先の決定が答えなかったので、この決定も同じ入力を未読として `undecided` になる。

### 69.5 固定した独立Expected

`internal/workspace/decision_order_test.go` と `cmd/tei/cli_decide_feed_test.go`。期待値は2枚の表から手で書き、どちらの出力も読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 5000（下の帯） | 先が行1で `1`、後が行1で `10` |
| 12000（上の帯） | 先が行2で `2`、後が行4で `40` |
| `-feed` なし | 後が `undecided`、未読は `band` |
| 読まない入力への `-feed` | 拒否、その入力を名指す |
| 順序に無い決定への `-feed` | 拒否、その決定を名指す |
| 相互に読み合う循環 | 両方 `undecided`、未読は `band`、先は答えを出さない |
| 先を持たない決定 | 以前と同じ答え |
| `-feed` の JSON | `predecessors` に先の演算子・答え・入力・`offered` |
| `-feed` の壊れた書き方 | 引数エラー |

### 69.6 主張しないこと

- 表が束縛を書く日は来ていない。**順序は表、束縛は呼出し側**のままである（第67.2節の候補Bは未着手）。
- 候補B（`after sales.rate takes band`）を足していないので、表からだけでは「どの入力を読むか」は分からない。
- 実PostgreSQL の行に対してこの経路を通すことは、~~まだ確かめていない~~ **2026-12-09 実走で確かめた**（第89節の実PostgreSQL試験 `TestOrderedDecisionIsAppliedToSerializedRows` と同じ Seed・二つの表で、`tei decide` の単一記録にも実DBから読んだ行の値を与えて実走した。PR #8158、`TestOrderedDecideOnValuesReadFromRealPostgres`、PASS 9.13s）。`tei view` の前段の答えを渡す口も、第89節で実DBの行に届けられた。
- 先の答えを入力として読むことが、業務として正しい決定かを受理したことにはならない。
## 70. 記録の集まりにも、順序の先の答えを渡す（2026-12-07、試験だけ）

第69節は一枚の記録に順序の先の答えを渡した。第58節の一枚の表を記録の集まりへ一度に当てる経路には、その渡し口が無かった。**同じ `-feed` を、記録の集まりでも読むようにした。** 状態は「試験だけ」。

### 70.1 記録はそれぞれ独立に決まる

集まりの中の各記録は、**それぞれ別に**順序をたどる。先の決定の答えは、その記録についての答えであり、隣の記録へ渡ることはない。集まりは「同じ問いを何度も問う」ことであって、記録をまたぐ連鎖ではない。

循環の判定も記録ごとに作り直す。一つの地図を記録間で使い回すと、ある記録の訪問が次の記録の循環を隠す。

### 70.2 書き方は一枚の記録と同じ

```
tei decide -workspace <ws> -operator sales.final_rate \
  -records records.json -feed sales.rate=band
```

`-feed` は**一枚の記録と集まりの両方**で同じ意味を持つ。束縛の解析は両方の経路が分かれる前に一度だけ行う。

### 70.3 報告に先の答えが載る

集まりの JSON の各記録に `predecessors` が付く。どの記録も、自分の先の答えだけを持つ。

| 欄 | 内容 |
| --- | --- |
| `records[].predecessors[].operator` | 先の決定 |
| `records[].predecessors[].row` / `answer` | その記録について先が出した行と答え |
| `records[].predecessors[].input` | その答えが入ったこの決定の入力 |
| `records[].predecessors[].offered` | 先が答えたか（循環では偽） |

### 70.4 固定した独立Expected

`cmd/tei/cli_decide_batch_feed_test.go`。期待値は2枚の表から手で書き、出力を読み返していない。

3件の記録 5000 / 12000 / 9999 を通す。

| 記録 | 先 | 後 |
| --- | --- | --- |
| `purchase_amount=5000` | 行1 → `1` | 行1 → `10` |
| `purchase_amount=12000` | 行2 → `2` | 行4 → `40` |
| `purchase_amount=9999` | 行1 → `1` | 行1 → `10` |

| 確かめたこと | 期待 |
| --- | --- |
| 3件すべて | `matched` 3件 |
| 各記録の先の答え | その記録自身の値から出た行と答え（隣の記録ではない） |
| `-feed` なしの集まり | `undecided`、未読は `band` |
| 集まりでの `-feed` | 引数エラーにならない（`-workspace` の欠落だけを名指す） |

### 70.5 主張しないこと

- 記録をまたいで答えを受け渡すことはない。集まりは同じ問いの繰り返しである。
- 実PostgreSQL の行の集まりにこの経路を通すことは、~~まだ確かめていない~~ **2026-12-09 実走で確かめた**（PR #8158、`TestOrderedDecideOnValuesReadFromRealPostgres` の batch 部分。実DBから読んだ三行の quantity の値を `-records` の記録の集まりとして与え、単一記録と同じ答えになることを確かめた）。
- 表が束縛を書く候補B（第67.2節）は未着手のままである。
- 集まりの答えが `matched` であることは、その記録が業務として正しいことでも、決定を受理したことでもない。
## 71. 表の順序を優先順位として使う `first` を足す（2026-12-07、試験だけ）

第50節から続く決定表は、行が複数当たれば**競合**として報告する `unique` だけを持っていた。業務の現場では「上から順に見て、最初に当たった行を採る」という書き方のほうが自然なことが多い。**`first` を足した。** 状態は「試験だけ」。

### 71.1 書き方

```markdown
<!-- tei: decision of sales.rate first -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 5000 .. | 2 |
```

hit policy の位置は変わらない。`unique` か `first` のどちらかを書く。それ以外は今までどおり拒否し、**読む二つを名指す**（`write unique or first`）。

### 71.2 意味

| policy | 複数の行が当たったとき | 表の順序の意味 |
| --- | --- | --- |
| `unique` | 競合（答えは決まらない） | 優先順位ではない。二行目が当たるのは指摘 |
| `first` | **最初に当たった行が答え** | **優先順位**。上から順に見て最初の行を採る |

`first` でも**当たった行はすべて報告する**（`rows`）。答えが順序に依存したことを、読者が見られるようにするためである。

### 71.3 `first` は、重なりを正しいとは言わない

`first` を足しても、**解析は重なりを指摘し続ける**。二つの行が同時に当たるということは、答えが順序で決まるということである。順序を見ない読者には、その答えを検証できない。

- `first` は**順序に意味を持たせる**。
- `first` は**うっかりした重なりを正しくする**のではない。

この区別は、第50節から続く「解析は証明できることだけを報告する」という立場の延長である。`first` の表で重なりが指摘されても、それは答えが間違いという意味ではない。「この二行は競う」と読者に告げる意味である。

### 71.4 固定した独立Expected

`internal/workspace/decision_first_policy_test.go`。期待値は表から手で書き、解析の出力を読み返していない。

表は `0 ..< 10000 → 1` と `5000 .. → 2`。5000 から 10000 の手前までが重なりである。

| 記録 | 当たる行 | 答え | 根拠 |
| --- | --- | --- | --- |
| `5000` | 1 と 2 | **行1 → `1`** | 両方当たり、`first` が先の行を採る |
| `1000` | 1 のみ | 行1 → `1` | 重なりの外では `first` と `unique` は同じ |
| `20000` | 2 のみ | 行2 → `2` | 同上 |

| 確かめたこと | 期待 |
| --- | --- |
| 重なりの中の記録 | `matched`、行1、答え `1`、`rows` は `[1 2]` |
| 重なりの外の記録 | 当たった一行だけ |
| 同じ表を `unique` にした場合 | `conflict`（policy の違いだけ） |
| `first` の表の解析 | 重なりの指摘が残り、両方の行を名指す |
| 印の読み取り | `first` を読む。知らない policy は拒否し、`unique or first` を名指す |

### 71.5 既存の前提を二つ書き換えた

`first` を「読まない policy」として拒否前提で固定していた試験が二つあった。**このPRがその前提を変えた**ので、どちらも「本当に読まない policy」で書き換えた。

| 試験 | 前 | 後 |
| --- | --- | --- |
| `TestDecisionInferenceRefusesAHitPolicyItDoesNotDecide` | `first` で拒否 | `collect` で拒否（推論が決めない policy） |
| `TestDecisionTableRefusesMarksItCannotRead` の unknown policy | `first` | `collect` |

握り潰しではなく、**意味の変化を試験へ反映した**。

### 71.6 主張しないこと

- ~~Go生成（第53節）は `first` をまだ下げていない。~~ **第72節で接続した。** この節を書いた時点では解析・推論・CLIだけが `first` を使え、生成したGoでは使えなかった。
- `first` が重なりを許すことは、その表が業務として正しいことでも、Ownerが受理したことでもない。
- `first` 以外（`any`・`collect`・`priority` など）は読まないし決めない。
- ~~実PostgreSQL の行に対して `first` を通すことは試験で確かめていない~~ **2026-12-07 実走で確かめた**（第75節）。`ApplyDecision` は `first` も決める通りで、実DBの行で行1が答えることを確かめた。`tei view` の経路（第65節）は別に確かめる。

## 72. `first` を、生成したGoでも同じように下げる（2026-12-07、試験だけ）

第71節は `first` を解析・推論・CLIへ通したが、**Go生成（第53節）は `unique` だけを下げていた。**表が `first` と書いているのに、その表から作ったGoが競合を返す、という非対称が残っていた。**接続した。** 状態は「試験だけ」。

### 72.1 生成される関数の変化

`unique` の生成物は、二行目が当たると `DecisionConflict` を返す。

```go
if <条件> {
    if matched != 0 {
        return DecisionAnswer{Outcome: DecisionConflict}, nil
    }
    matched = 1
    answer = "1"
}
```

`first` の生成物は、**先に当たった行があれば後の行は何もしない**。

```go
if <条件> {
    if matched == 0 {
        matched = 1
        answer = "1"
    }
}
```

生成物は表の順序をそのまま上から並べるので、**最初に当たった行が残る**。これは推論（第71節）と同じ意味である。

### 72.2 生成器が下げる policy

| policy | 生成 |
| --- | --- |
| `unique` | 下げる。二行目が当たれば競合 |
| `first` | 下げる。先に当たった行を残す |
| それ以外 | 拒否し、下げる二つを名指す（`lowers unique and first only`） |

### 72.3 固定した独立Expected

`internal/codegen/decisiongen/decisiongen_test.go`。期待値は表の範囲から手で書き、生成物の出力を読み返していない。

表は `standard` の `0 ..< 10000 → 1` と `5000 .. → 2`。

| 記録 | 当たる行 | 期待 |
| --- | --- | --- |
| `standard/9999` | 1 と 2 | **行1 → `1`**（競合にしない） |
| `standard/10000` | 2 のみ | 行2 → `2` |
| `standard/null` | — | `undecided` |
| `standard/unread` | — | `undecided` |

**生成したGoを実際にビルドして実行し、その出力を照合している**（第53節と同じ方法）。生成物のテキストを読み返すのではなく、動かした結果を見る。

| 確かめたこと | 期待 |
| --- | --- |
| `first` の表 | 生成される |
| 9999 | `outcome=0 row=1 answer=1`（`outcome=2` の競合ではない） |
| 10000 | `outcome=0 row=2 answer=2` |
| 知らない policy | 拒否（`collect`） |

### 72.4 既存の前提を一つ書き換えた

`TestGeneratedDecisionRefusesAHitPolicyItDoesNotLower` は `first` で拒否を期待していた。**このPRがその前提を変えた**ので、本当に下げない `collect` で書き換えた。

### 72.5 主張しないこと

- 生成したGoが `first` を下げることは、その表が業務として正しいことでも、Ownerが受理したことでもない。
- `first` の表で重なりがあることは、生成物では競合として現れない。**解析は重なりを指摘し続ける**（第71.3節）ので、生成物と解析の一致は「答えが同じ」であって「表に問題が無い」ではない。
- `first` 以外（`any`・`collect` など）は下げないし、読まない。
- ~~実PostgreSQL の行に対して `first` を通すことは、まだ確かめていない。~~ **2026-12-07 実走で確かめた**（第75節）。生成物ではなく、`ApplyDecision` の読み取り経路である。

## 73. 共有ページと指摘の言葉を、述べた方針に合わせる（2026-12-07、試験だけ）

第56節の共有ページと、重なりの指摘は、**一致方針が `unique` だけだった頃の言葉**をそのまま持っていた。`first` を足した（第71節）ことで、その言葉が**表の述べていることと食い違う**ようになった。**直した。** 状態は「試験だけ」。

### 73.1 何が食い違っていたか

| 場所 | 前の言葉 | `first` の表での意味 |
| --- | --- | --- |
| 共有ページの一致方針 | 「一つの記録に当たる行はちょうど一つ」 | **偽**。`first` は複数行が当たり得る |
| 重なりの指摘 | 「hit policy unique needs exactly one row to apply」 | **偽**。`first` は唯一を求めない |

どちらも「`unique` のときだけ正しい文」を、すべての方針に当てていた。**業務専門家が読む文が、表の述べていることと違う**という、もっとも避けるべき種類の食い違いである。

### 73.2 直した言葉

共有ページの一致方針は、方針ごとに意味を書く。

| policy | ページの言葉 |
| --- | --- |
| `unique` | 一つの記録に当たる行はちょうど一つ。二つ当たれば競合として報告する |
| `first` | 表の順序が優先順位。上から順に見て最初に当たった行が答え |
| 知らない方針 | この読み取りが意味を知らない一致方針（言葉を作らない） |

重なりの指摘も、方針ごとに理由を書く。

| policy | 指摘の理由 |
| --- | --- |
| `unique` | 表の「ちょうど一つ」という主張と矛盾するから |
| `first` | **答えが表の順序に依存するから**。順序を見ない読者には検証できない |

**`first` の重なりは「間違い」ではなく「順序への依存」として報告される。**第71.3節の区別が、読者が読む文にも現れたことになる。

### 73.3 固定した独立Expected

`internal/workspace/decision_report_policy_test.go`。期待値は方針の意味から手で書き、描画の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `unique` のページ | 「一つの記録に当たる行はちょうど一つ」を含む |
| `first` のページ | **その文を含まない**。代わりに「表の順序が優先順位」「最初に当たった行が答え」 |
| `first` のページの重なり | 「（重複）」と「the answer depends on the table's order」を含む |
| `first` のページの重なり | `unique` の言葉を含まない |

「含まない」を確かめる試験を置いたのは、**前の文が残っていないこと**を固定するためである。言葉を足す試験だけでは、古い文が残ったままでも通ってしまう。

### 73.4 主張しないこと

- ページと指摘の**構造・行・反例・型**は変えていない。言葉だけを方針に合わせた。
- 知らない方針のための言葉を作っていない。「意味を知らない」と書くのは、知らない意味を作文するより正しい。
- `first` の重なりを「順序への依存」と書くことは、その表が業務として正しいことでも、Ownerが受理したことでもない。

## 74. 複数の数値入力の被覆を、列ごとに証明する（2026-12-06、試験だけ）

第55.4節が「複数の数値入力がある場合のDomainの合成は未実装」と言い残した穴である。これまで数値入力が二つ以上ある表は、**被覆を証明せずに** `unproved` で止めていた（「decided for one number input today」）。列ごとの証明を実装した。**状態は「試験だけ」**。

### 74.1 何を証明するか

**各数値列を、それ以外の入力すべてでグルーピングして**証明する。数値入力が二つある表では、一方の列を証明するとき、他方の列の**書かれた範囲**もグループの鍵に入る。

**2026-12-30 修正**：ここには「二つの行が他の数値の違う範囲を書けば、同じ記録に当たることはない」と書いていたが、誤りだった。違う範囲でも重なることがある。例えば行1が `quantity 0 ..< 10, unit_price 0 ..< 100`、行2が `quantity 10 .., unit_price 0 ..` のとき、行1のグループの穴 `quantity = 11, unit_price = [0, 100)` は行2が答える。今は、グループの穴からすべての行の範囲を差し引き、残った部分だけを `gap` で示す。何も残らなければ報告しない。差し引く回数が列ごとの上限（10000回）を超えたら `unproved` を出す。

| 表 | 旧（main） | 新 |
| --- | --- | --- |
| `quantity` と `unit_price` の二つの数値入力、3行 | `unproved` 1件（「decided for one number input today」） | `gap` 2件：quantity列の11（unit_price `[100, +inf)` のグループ）、unit_price列の101（quantity `[10, +inf)` のグループ） |

反例の記録は、証明している列は**値**（`quantity = 11`）、他の数値列は**そのグループの書かれた範囲**（`unit_price = [100, +inf)`。他の行が一部に答えるときは、残った部分）で示す。範囲のどの値を選んでも、当たる行は無い。値は `tei decide` が読む小数で書く（`3/2` ではなく `1.5`）。読者はどの行と比べて穴かが分かる。

`within` で宣言されたDomainは、**宣言された列それぞれ**に適用する（第55節の1入力1範囲のままで、合成はしない）。

### 74.2 何を主張しないか

- **直積の穴は証明しない。** 二つの数値の組み合わせ（quantity が 5 で unit_price が 150 のような記録）を行集合として証明するには、行が書く範囲の直積が必要である。表は範囲を書くだけで、どの組み合わせが答えかは行が述べない。**列ごとの穴だけ**を報告し、組み合わせの穴は `unproved` としない（黙る）。
- 列ごとの証明で**穴が無い**ことは、直積の被覆を証明しない。列ごとに満ちていても、組み合わせの穴はありうる。
- グルーピングに他の数値列の範囲を入れたことは、直積の証明ではない。**行が書いた範囲ごとの分割**である。他の行の範囲を差し引くのは、示した穴が本当に穴であることを保つためで、報告する穴の種類は増えない。

### 74.3 固定した独立Expected

`internal/workspace/decision_multi_number_test.go`。期待値は表から手で書き、解析の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 二つの数値入力を持つ表 | 旧の「decided for one number input today」が出ない |
| quantity列の穴 | グループ unit_price `0 ..< 100` の中で、10を超える11が`gap` |
| unit_price列の穴 | グループ quantity `0 ..< 10` の中で、100を超える101が`gap` |
| 他の数値の範囲によるグルーピング | 穴のメッセージが行の停止位置を名指す |
| 一方の列だけに宣言したDomain | その列の行より下の記録（1）が`gap` |
| 示した記録を表に当てる（`decision_gap_witness_test.go`、CLIは `cmd/tei/decision_gap_record_test.go`） | 必ず `no-match` |
| 他のグループの行が穴の全部・一部に答える | 全部なら報告しない。一部なら残りを示す |

### 74.4 実走

実Workspace（二つの数値入力・3行）を `tei validate` で読んだ。

| ビルド | 出力 |
| --- | --- |
| 旧（この変更の前） | `unproved` 1件のみ |
| 新 | `gap` 2件（quantity 11／unit_price 101、反例つき）＋`unproved`（文字入力の未書き値） |

### 74.5 主張しないこと

- 実PostgreSQLの行・実Chrome・生成Goでの確認はしていない。解析とCLIの合成試験と実Workspaceの実走である。
- 応答性能は測っていない。列の数に対する計算量は、列ごとの証明で**列の数倍**になる（各行を列の数だけ調べる）。数十列の表での実測はしていない。

## 75. `first` を、実DBの行を読む共有の評価器でも決める（2026-12-07、試験だけ）

第71節は `first` を Workspace の評価器へ足した。ところが**実DBの行に決定表を当てる経路**（第52・65節）は、`internal/decisiontable` の共有の評価器を使う。そこは `unique` だけを決めており、**`first` の表を実DBの行へ当てると「この推論は決めない」と拒否していた。** 接続した。状態は「試験だけ」。

### 75.1 なぜ食い違っていたか

評価器が二つあった。

| 経路 | 使う評価器 | `first` |
| --- | --- | --- |
| `tei decide`・生成Go（第51・53節） | `internal/workspace` | 第71節で決めるようになった |
| 実DBの行（`tei view`、第52・65節） | `internal/decisiontable` | **決めていなかった** |

二つは同じ意味を別に実装しており、片方に足した policy がもう片方に伝わっていなかった。**同じ意味の正本を二つ持つときの典型的な食い違いである。**

### 75.2 共有の評価器が決める policy

| policy | 意味 |
| --- | --- |
| `unique` | 一つの記録に当たる行はちょうど一つ。二つ当たれば競合 |
| `first` | 表の順序が優先順位。最初に当たった行が答え。当たった行はすべて報告 |
| それ以外 | 拒否 |

一枚の記録（`ApplyDecisionTable`）と記録の集まり（`ApplyDecisionTableToRecords`）の**両方**で決める。集まりは同じ問いの繰り返しなので、一枚と同じ意味になる。

### 75.3 固定した独立Expected

`internal/decisiontable/inference_first_test.go`。期待値は表から手で書き、評価器の出力を読み返していない。

表は `0 .. 10 → light` と `5 .. 20 → heavy`（両方の端を含む）。8 は両方に当たる。

| 記録 | policy | 期待 |
| --- | --- | --- |
| 8 | `first` | **行1 → `light`**、`rows` は `[1 2]` |
| 8 | `unique` | `conflict`（policy の違いだけ） |
| 2 | `first` | 行1 のみ、`light` |
| 8 と 2 の集まり | `first` | 2件 `matched`、0件 `conflict`、記録0は行1 `light` |
| 8 | `collect` | 拒否 |

### 75.4 既存の前提を一つ書き換えた

`TestApplyDecisionTableRefusesAnUndecidedHitPolicy` は `first` で拒否を期待していた。**このPRがその前提を変えた**ので、本当に決めない `collect` で書き換えた。

### 75.5 三つ目の評価器は無いことを確かめた

`first` を決める場所が **`internal/workspace` と `internal/decisiontable` の二つ**であることを、`HitPolicy` を読む箇所をたどって確かめた。生成Go（第72節）は表をGoへ下げるだけで、評価器を別に持たない。Studio の射影（第68節）は `workspace` の関数を呼ぶ。**この二つで足りる。**

### 75.6 主張しないこと

- ~~実PostgreSQL の試験で `first` の表を流したことは、まだ確かめていない。~~ **2026-12-07 実走で確かめた**（第76節）。実SQLiteのファイルから製品のSQL Executor・実現・マッピングを通して読んだ行に、`first` の表を当てた。
- 二つの評価器が同じ意味を実装し続けることは、このPRでは保証していない。片方に足してもう片方に足さない、という同じ食い違いは再び起こりうる。
- `first` が重なりを許すことは、その表が業務として正しいことでも、Ownerが受理したことでもない。

## 76. 二つの評価器が同じ答えを出すことを、試験で保つ（2026-12-07、試験だけ）

第75節は、`first` を片方の評価器にだけ足したことで実DBの経路が拒否していた食い違いを直した。その節の「主張しないこと」に**「二つの評価器が同じ意味を実装し続けることは保証していない」**と書いた。**その保証を作った。** 状態は「試験だけ」。

### 76.1 何を保つか

決定表は二か所で評価される。

| 評価器 | 何を評価するか |
| --- | --- |
| `internal/decisiontable` | 実DBから読んだ行（`tei view`） |
| `internal/workspace` | 業務専門家が書いた記録（`tei decide`）と、生成Goが下げる表 |

**同じ問いを両方に投げ、両方が同じ答えを出し、かつこのファイルに手で書いた読みと一致することを確かめる試験を置いた。** 二つが互いに一致するだけでは足りない（両方が同じ誤りを共有していても比較は通る）。読者の読みを正本にする。

### 76.2 何を通すか

| 場合 | 表 | 期待 |
| --- | --- | --- |
| `unique` 一致 | `0..10 → light`、`5..20 → heavy` | 行1 → `light` |
| `unique` 重なりの外 | 同上 | 行2 → `heavy` |
| `unique` 当たらず | 同上 | `no-match` |
| `unique` 重なり | 同上（8） | `conflict`、行 `[1 2]` |
| 値なし | 同上 | `undecided` |
| 未読 | 同上 | `undecided` |
| **`first` 重なり** | 同上（8） | **行1 → `light`、行 `[1 2]`** |
| **`first` 重なりの外** | 同上 | 行1 のみ |
| 文字と数 | `standard` × 金額、`premium` × 金額 | 行1 → `0`、行2 → `10` |
| 文字で当たらず | `gold` | `no-match` |

さらに、**構文が読むすべての方針を両方の評価器が受け入れること**を確かめる試験を置いた。`unique` と `first` を並べて回すので、**方針を構文と片方の評価器にだけ足したら、ここで落ちる。**

### 76.3 試験が食い違いを捕まえることを、食い違わせて確かめた

適合試験は「通ること」だけでは、食い違いを捕まえられるか分からない。**共有の評価器の `first` の分岐を意図的に無効にして、試験を走らせた。**

- `first/overlap` の小試験が落ちた。
- 意図した食い違い（`first` を片方だけが決める）を、狙った小試験が捕まえた。
- 戻すと通った。

この「試験の試験」は記録として残す。**落ちることを確かめていない試験は、通ることだけを確かめた試験である。**

### 76.4 重複そのものは無くしていない

二つの評価器は今も別々の実装である。型も意味もほぼ同一で、`internal/workspace` の評価器は346行、共有の評価器も同じ形を持つ。**統合して一つにすれば、この種の食い違いは構造的に起こらなくなる。**

そうしていない理由は、統合が広い呼出し側（`tei decide`・生成Go・Studio・実DBの読み）すべてに影響する変更であり、この増分の範囲を超えるからである。**この節は重複を保つ試験であって、重複を無くした報告ではない。**

### 76.5 主張しないこと

- 二つの評価器を一つに統合していない。**同じ意味の正本は今も二つある。**
- この試験が通ることは、両方の評価器が業務として正しいことでも、Ownerが受理したことでもない。両方がこのファイルの読みと一致することを言うだけである。
- 実PostgreSQL の行に対して `first` を流す試験は、~~まだ無い~~ **2026-12-10 実走で確かめた**（PR #8354、`TestFirstPolicyAnswersItsEarliestRowOnRealPostgres`、PASS 34.26s。重なりのある二つの行 `0 ..` と `0 ..< 5` を持つ `first` の表を実DBの行で当て、最も早い行が答え両方の当たり行が `rows` に報告されることを確かめた）。
- 適合試験は表と記録を**合成した**ものである。実DBから来た行の値・NULL・未読の扱いをそのまま通したわけではない。
## 77. `first` の表を、実DBから読んだ行へ当てる（2026-12-07、試験だけ）

第71節で `first` を推論へ通し、第72節で生成Goへ下げ、第75節で共有の評価器に揃えた。**どれもDBを用意していなかった。** 実DBから読んだ行へ `first` の表を当てた。**状態は「試験だけ」**。

### 77.1 実走の経路

既存の実DB決定試験と同じ経路である。実SQLiteのファイルを作り、製品のSQL ExecutorがContract Queryを実行し、製品のマッピングが列を行へ写し、`validationread.Detail.ApplyDecision` が決定表を各行へ当てる。**途中の段取りは試験用の代役ではない**（第52節の経路のままである）。

### 77.2 一軸差分：同じ行、同じ重なり、方針だけが違う

seedのD2は、allocation が `1` と `1` の二行を持つ。二行とも当たる表（行1は `[1,1]` ちょうど、行2は `[0,1]` を書く）を、**`unique` と `first` の二つの一致方針で**同じ行へ当てた。

| 方針 | 実走の結果 | 期待（表とseedから手で書いた） |
| --- | --- | --- |
| `unique` | `conflict`、当たった二行を名指す | 表は「ちょうど一つ」を主張するので、二行当たることは主張と矛盾 |
| `first` | `matched`、**行1**、答え `exact` | 表の順序が優先順位なので、先の行が答える |

`first` は後の行も `Rows` に残す。**答えが順序に依存したことを読者が見えるようにするため**である（第71.3節の区別）。

### 77.3 固定した独立Expected

`internal/driver/validationread/decision_real_db_test.go` の `TestDecisionFirstPolicyTakesTheTablesOrderOnRowsFromARealDatabase`。期待値は表とseedから手で書き、実行結果を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| D2の二行へ `unique` の重なり表 | 全行 `conflict`、二行を名指す |
| D2の二行へ `first` の同じ表 | 全行 `matched`、行1、答え `exact` |
| `first` の報告 | 後に当たる行も `Rows` に残る |
| 既存の `unique` の実DB試験 | 変わらず通る |

### 77.4 主張しないこと

- **実PostgreSQL は使っていない。** 既存の実DB決定試験と同じ実SQLiteの経路である。PostgreSQLのCIスイートから `first` の表を流すことは、~~まだ確かめていない~~ **2026-12-10 実走で確かめた**。browse-read-postgres CI が `TestFirstPolicyAnswersItsEarliestRowOnRealPostgres` を名指しで走らせ、PR #8354 のCIで緑になった。

> **2026-12-09 実走追記**：順序つき決定の**実PostgreSQLでの実走**を手元で確認した。契約のDB名（`tei_browse_read_e2e`）の使い捨てPostgreSQLへ `TEI_VIEW_PG_DSN` と `TEI_VIEW_PG_CONFIRM_ISOLATED` を設定し、`TestOrderedDecisionIsAppliedToSerializedRows`（第89節、#7774 が main に入れた実PostgreSQLの試験）が **PASS（7.78s）**。前段の band が後段の答えへ渡ることを、手元の実PostgreSQL 17.12 で確かめた。CI の postgres-suites でも同じ試験が名指しで走る。**この試験の表は `unique` であったが、`first` の表の実PostgreSQL走行も 2026-12-10 に実走で確かめた**（PR #8354、`TestFirstPolicyAnswersItsEarliestRowOnRealPostgres`、PASS 34.26s。重なりのある行で最も早い行が答え、`rows` に全当たり行が報告される）。
- `tei view` の行別表示（第65節）に `first` の答えが出ることは、この実走では確かめていない。
- `first` の表の重なりが解析で指摘され続けることは変わらない（第71.3節）。実DBで答えが出ることは、表に問題が無いことを意味しない。
- `first` が重なりを許すことは、その表が業務として正しいことでも、Ownerが受理したことでもない。

## 78. 表が、順序の先の答えをどの入力へ入れるかを書く（2026-12-07、試験だけ）

第67.2節は二つの候補を並べ、**候補A**（呼出し側が束縛を述べる）を先に実装した（第69・70節）。同節は「候補Bは、候補Aの実測が出てから判断する」としていた。**実測が出たので、候補Bを実装した。**状態は「試験だけ」。

### 78.1 書き方

```markdown
<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
```

**順序と、その答えが入る入力が、一つの印に並ぶ。**「この決定は sales.rate の後に当て、その答えを band に入れる」と、表だけで読める。

`takes` を書かなければ、順序だけの宣言である（第61.1節のまま）。

### 78.2 二つの候補が並ぶとき

表も呼出し側も束縛を述べられる。同じ組を指すときは**表の記述が正本**で、呼出し側の重複は落とす。呼出し側が表と食い違うときは**拒否**する。

| 状況 | 扱い | 理由 |
| --- | --- | --- |
| 表だけが述べる | 表の束縛を使う | 業務専門家が読むのは表である |
| 呼出し側だけが述べる | 呼出し側の束縛を使う（第69節のまま） | 表が述べていなければ、呼出し側の判断 |
| 両方が同じ組を述べる | 表の束縛を使う（重複は落とす） | 呼出し側は同意している |
| 両方が違う組を述べる | **拒否**、両方を名指す | どちらかを黙って無視すると、書いた読者が騙される |

**優先順位で解決しない**のが要点である。二つの文が両立しないときは、どちらが勝つかを決めるのではなく、「両立しない」と告げる。

### 78.3 拒否するもの

| 宣言 | 拒否 | 理由 |
| --- | --- | --- |
| `takes` の先が、この決定が読まない入力 | その語の位置 | 答えがどこにも届かない |
| `takes` に入力名が続かない | その語の位置 | 何も述べていない |
| 入力名が使えない綴り | その語の位置 | 演算子の入力名と同じ規則 |
| 同じ入力を二つの `after` が取る | 後の語の位置 | 一つの入力に二つの値は入らない |

### 78.4 固定した独立Expected

`internal/workspace/decision_after_binding_test.go`。期待値は2枚の表から手で書き、評価の出力を読み返していない。

表は `rate` が `0 ..< 10000 → 1`、`10000 .. → 2`。`final_rate` は `after sales.rate takes band` で、band 1 なら 10、band 2 なら 20、金額が上なら 30・40。

| 確かめたこと | 期待 |
| --- | --- |
| 印の読み取り | `after` の先が `sales.rate`、`takes` が `band` |
| **呼出し側が何も述べない 5000** | 表の束縛で band=1、答え **行1 → `10`** |
| 12000 | band=2、答え 行4 → `40` |
| 呼出し側が同じ組を述べる | 受け入れ、答えは同じ |
| 呼出し側が違う決定を指す | 拒否、入力を名指す |
| `takes` が読まない入力 | 拒否、`reads no input named` |
| `takes` に入力名なし | 拒否 |
| `takes` を書かない表 | 順序だけ。band は未読で `undecided` |

### 78.5 候補Aを消していない

呼出し側の `-feed`（第69・70節）はそのまま残る。表が述べていない束縛を呼出し側が述べる道は必要である（表を直せない立場の読者、複数の記録をまとめて当てる手順など）。

### 78.6 主張しないこと

- 順序と束縛が一つの印に載ることで、**表からだけでは決まらないことが残る**。先の決定の答えが `matched` でなければ、この決定は依然 `undecided` である（第69.4節の循環と同じ）。
- 表の束縛が呼出し側より「業務として正しい」ことを証明したわけではない。**正本を一つに決めた**だけである。
- 実PostgreSQL の行にこの経路を通すことは、~~まだ確かめていない~~ **2026-12-09 実走で確かめた**（第89節の実PostgreSQL試験 `TestOrderedDecisionIsAppliedToSerializedRows` が `after sales.quantity_band takes band` の束縛つきの表を実DBの行で実走、PASS 7.78s）。
- `takes` は生成Go（第72節）には下げていない。生成した関数は順序も束縛も持たない。


## 79. 業務専門家が読むページと一覧に、順序と束縛を載せる（2026-12-07、試験だけ）

第56節の共有ページ、第54節の一覧 `tei decisions` は、決定表の**行と入力と指摘**を出していたが、**第61節の順序と第78節の束縛を出していなかった。** Mermaid 図（第60節）だけが順序を描いていた。**ページと一覧にも載せた。** 状態は「試験だけ」。

### 79.1 なぜ載せるか

決定の答えは、**先に決めた別の決定の答えを入力に読む**ことがある（第78節）。その関係が読む側の成果物に無いと、読者は答えの出どころを追えない。

| 成果物 | 前 | 後 |
| --- | --- | --- |
| 共有ページ（第56節） | 順序を出さない | **`- 順序:` の行を出す** |
| 一覧 `tei decisions`（第54節） | 順序を出さない | **`after` の行を出す** |
| Mermaid 図（第60節） | 順序を描く | 変更なし |

### 79.2 ページの言葉

| 印 | ページの行 |
| --- | --- |
| `after sales.rate takes band` | `- 順序: sales.rate の後に当て、その答えを band に入れる` |
| `after sales.rate` | `- 順序: sales.rate の後に当てる（答えは渡さない）` |
| 順序を述べない表 | 行を出さない |

**「答えは渡さない」と書く**のが要点である。順序だけの印は、先の決定を先に決めるがその答えを入力へ入れない（第69.1節）。読者が「答えが来る」と誤解しないよう、来ないことを明記する。

### 79.3 一覧の形

テキスト形式は行を足し、JSON 形式は `after` の配列を足す。

```
sales.final_rate	unique	semantic/sales/decisions.tei.md
	reads purchase_amount: number
	reads band: number
	after sales.rate	takes band
```

| 欄 | 内容 |
| --- | --- |
| `after[].operator` | 先に決める決定 |
| `after[].takes` | その答えが入る入力（印が述べないときは空） |

### 79.4 固定した独立Expected

`internal/workspace/decision_report_order_test.go`。期待値は印から手で書き、描画の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `takes` のある表のページ | `- 順序:`、`sales.rate の後に当て`、`band に入れる` |
| `takes` のない表のページ | `sales.rate の後に当てる`、`答えは渡さない` |
| 順序を述べない表のページ | `- 順序:` を含まない（無い順序を書かない） |

### 79.5 主張しないこと

- ページと一覧は**表の記述を写す**だけである。順序が実際に守られたことを確かめたわけではない。
- 一覧の JSON に `after` を足したことは、`tei decisions` の仕様を広げたことである。既存の欄は変えていない（足すだけ）。
- Studio の射影（第68節）は `RenderDecisionReport` を呼ぶのでページの変更は届くが、**一覧の `after` は Studio には届かない**（別の経路である）。
- 実PostgreSQL の行にこの経路を通すことは、~~まだ確かめていない~~ **2026-12-11 実走で確かめた**（`TestOrderAndBindingStatedOnTheListAndDecidedOnRealRows`、PASS 58.11s。同じWorkspaceで `tei decisions` のページが順序と束縛（`- 順序:`、`の後に当て、その答えを`、`に入れる`）を載せること、同じ表が実PostgreSQLの行で順序どおりに当たること（§89のExpectedどおり、10/10/undecided）を一つの試験で確かめた。PR #8354系と同じ Seed・DDL）。

## 80. 順序を述べる表を、生成器が黙って下げない（2026-12-07、試験だけ）

第72節は `first` を生成Goへ下げた。そのとき**生成器が `after` を一切見ていない**ことに気づいた。順序を述べる表も、そのまま関数へ下げていた。**黙って順序を落としていた。** 拒否するようにした。状態は「試験だけ」。

### 80.1 何が起きていたか

生成される関数は**一つの記録だけを見る**。Workspace を持たないので、次のどちらもできない。

| できないこと | 意味 |
| --- | --- |
| `after` の先の決定を決める | 先の答えが無い |
| その答えを入力へ入れる（`takes`） | 束縛が満たされない |

それでも生成器は表を下げていた。**生成物は順序も束縛も持たない関数になる。**呼出し側が `band` を設定しなければ、その決定は「答えが無い」ではなく**「呼出し側が値をくれなかった」**として `undecided` になる。

**読者が `takes band` と書いていても、生成物ではその答えは来ない。**表が述べたことが、生成物から黙って消えていた。

### 80.2 なぜ「下げる」ではなく「拒否」か

生成物に順序を下げる道は無い。先の決定を決めるには Workspace が要り、生成関数は記録だけを受け取る形をしている（第53節）。**形を変えて Workspace を渡すのは生成器の範囲を超える。**

黙って落とすより、**「この表は下げられない」と告げる**ほうが正しい。第53節の「下げられないものは拒否する」という立場と同じである。

### 80.3 拒否の言葉

```
decision sales.final_rate is applied after sales.rate, and a generated function has no earlier decision to decide or answer to feed; this generator does not lower a table that states an order
```

三つを名指す。**下げられない決定**、**先の決定**、そして**なぜ下げられないか**。

### 80.4 固定した独立Expected

`internal/codegen/decisiongen/decisiongen_order_test.go`。期待値は印から手で書き、生成物を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `after ... takes band` の表 | **拒否**、決定名と先の決定を名指す |
| `after ...` だけ（`takes` なし）の表 | **拒否**（順序だけでも先の決定を決められない） |
| 順序を述べない表 | **下げる**（拒否は順序についてであって、すべての表ではない） |

**修正の前にこの試験が落ちることを確かめた。** 生成器は順序のある表を実際に下げていた（`TestGeneratedDecisionRefusesATableWithAnOrderOnly` が「the generator lowered a table with an order and no feed」で落ちた）。

### 80.5 主張しないこと

- 生成Goで順序つきの決定を使えるようにしたわけではない。**使えないことを明示した**だけである。
- 順序つきの決定は、`tei decide` と `tei view`（第69・70・78節）では使える。**生成物だけが使えない**、という非対称が残る。
- 第79節のページと一覧は順序を表示するが、生成Goの非対称は表示していない。
- **この経路は実DBの行を読まない。** 判定は `DecisionCodegenVerdictFor(table)` が表宣言だけを見て述べ、生成器は `decisiongen.Generate(table, packageName)` が表とパッケージ名だけを受け取る（`internal/workspace/decision_codegen_verdict.go`、`internal/codegen/decisiongen/decisiongen.go`）。**実PostgreSQL の行を通すことは、この経路には無い**（対象外であって、未検証の穴ではない）。実DBの行を読む側の経路は第89節の試験が担う。

## 81. 生成Goに出せない理由を、読者が読む場所に書く（2026-12-08、試験だけ）

第80節で、順序を述べる表を生成器が**拒否する**ようにした。ところが**その理由は生成器のエラー文にしか現れなかった。** 業務専門家がページや一覧を見て「この表からGoが出せるのか」を知る手段が無かった。**ページと一覧に載せた。** 状態は「試験だけ」。

### 81.1 何を載せるか

`DecisionCodegenVerdictFor` が表ごとに可否と理由を返す。ページは**下げられない表にだけ**行を出し、一覧は全表に可否を載せる。

| 成果物 | 下げられる表 | 下げられない表 |
| --- | --- | --- |
| 共有ページ | 何も書かない | `- 生成Go: 下げられない（理由）` |
| 一覧（テキスト） | 何も書かない | `generated Go: not lowered (理由)` |
| 一覧（JSON） | `codegen.lowerable: true` | `codegen.lowerable: false` と `reason` |

**ページは限界を書くもので、約束を書くものではない。** 下げられないときだけ書く。下げられる表のページに「下げられる」と書くと、それは製品の約束になり、生成器の将来の変更で嘘になる。

### 81.2 理由の言葉

```
この表は `sales.rate` の後に当てるので、Go の関数へは下げられない。生成した関数は一つの記録だけを見て Workspace を持たないため、先の決定を決めることも、その答えを入力へ入れることもできない
```

三つを述べる。**どの決定を待つか**、**下げられないこと**、**なぜか**（生成関数が Workspace を持たない）。

### 81.3 判定を生成器に問い合わせない理由

ページは表から作られ、生成器は表に加えて**パッケージ名**を要る（第53節）。ページが生成器を呼ぶと、ページが生成器の引数の形に縛られる。そこで**判定を `workspace` に置き、生成器と同じ条件を並べた**（順序・行なし・読めない入力種別）。

### 81.4 固定した独立Expected

`internal/workspace/decision_codegen_verdict_test.go`。期待値は限界から手で書き、描画の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 順序のある表の判定 | 下げられない。理由に `sales.rate`、`Go の関数へは下げられない`、`Workspace を持たない` |
| 順序のない表の判定 | 下げられる。理由は空 |
| 順序のある表のページ | `- 生成Go: 下げられない`、決定名、`Workspace を持たない` |
| 順序のない表のページ | `- 生成Go:` を**含まない** |

### 81.5 主張しないこと

- 判定は生成器の条件を**並べたもの**であり、生成器そのものを呼んで得た結果ではない。二つが食い違う可能性は残る（第76節の二つの評価器と同じ種類の危うさ）。
- 下げられる表のページに「下げられる」と書いていない。**それは約束になり、嘘になりうる**からである。
- 一覧の `codegen` は Studio には届かない（Studio は共有ページだけを読む）。
- 生成Goと他経路の非対称（`tei decide` では使えるが生成物では使えない）は、**表ごとの可否として書いた**が、なぜ両方あるのかは書いていない。


## 82. 生成の可否の判定と、生成器そのものの一致を保つ（2026-12-08、試験だけ）

第81節は「判定は生成器の条件を並べたもので、生成器を呼んだ結果ではない。**二つが食い違いうる**」と記録した。**その一致を試験で保つようにした。** そして試験が**実際の食い違いを二つ見つけた。**状態は「試験だけ」。

### 82.1 適合試験が置かれた場所

判定は `workspace`、生成器は `decisiongen` にある。両方を取り込める `decisiongen_test` に置いた（`internal/codegen/decisiongen/verdict_conformance_test.go`）。第76節の二つの評価器を同じ答えに保つ試験と同じ形である。

### 82.2 何を通すか

読者が書きうる五つの形を、**判定と生成器の両方に投げて一致を要求する**。

| 表 | 判定 | 生成器 |
| --- | --- | --- |
| ふつうの表 | 下げられる | 下げる |
| 順序のある表 | 下げられない | 拒否 |
| 行のない表 | 下げられない | 拒否 |
| **知らない一致方針** | （当初）下げられる | 拒否 |
| **日にちの入力** | （当初）下げられる | 拒否 |

### 82.3 試験が見つけた食い違い

**判定は `after` と「行なし」の二条件しか見ていなかった。** 生成器は四条件で拒否する（一致方針・行なし・順序・入力種別、第53・80節）。

```
verdict says lowerable=true but the generator lowered=false
  (generator error decision sales.rate has hit policy "collect"; ...)
verdict says lowerable=true but the generator lowered=false
  (generator error decision sales.rate reads input ordered_on as date, ...)
```

**読者には「下げられる」と見え、生成器は拒否する。** その読者は現れない関数を待つことになる。第81節が予想した食い違いが、**実在した。**

### 82.4 判定を生成器の条件に揃えた

判定に一致方針と入力種別の検査を足し、**順序を除いて生成器と同じ順序で同じ条件を見る**ようにした。理由の言葉も、方針と入力種別それぞれについて読者の言葉で書いた。

| 条件 | 判定の理由 |
| --- | --- |
| 順序 | 先の決定を決めることも、その答えを入力へ入れることもできない |
| 一致方針 | 下げられるのは `unique` と `first` だけ |
| 行なし | 行を述べていない |
| 入力種別 | 下げられるのは数・文字・真偽だけ |

### 82.5 固定した独立Expected

`internal/codegen/decisiongen/verdict_conformance_test.go`。期待値は**表の形から手で書き**、どちらかの出力を読み返していない。五つの場合のそれぞれで、次を確かめる。

| 確かめたこと | 期待 |
| --- | --- |
| 可否 | 判定と生成器が同じ |
| 下げられるとき | 理由が空 |
| 下げられないとき | 理由がある |

**修正の前にこの試験が落ちることを確かめた**（上の二つの食い違い）。

### 82.6 主張しないこと

- 二つの実装を**一つに統合していない**。判定と生成器は今も別のコードで、同じ条件を並べている。**試験が保つのは「今一致していること」であって「これからも一致すること」ではない。**
- ~~五つの形しか通していない。入力種別・方針のすべての組み合わせではない。~~ **2026-12-12 に、入力種別×一致方針×順序の全組み合わせ（5種 × 3方針 × 順序あり/なし = 30通り）で照合した**（`TestCodegenVerdictAndGeneratorAgreeOnTheWholeMatrix`、30/30 PASS）。不一致は無く、判定と生成器は全組み合わせで同じ答えを述べる。**ただし決まった組み合わせを並べただけである**：意味模型に新しい入力種別や方針が増えたら、この表は自動では広がらない（`TestTheMatrixNamesEveryKindAndPolicy` が漏れを報告する）。
- **この経路は実DBの行を読まない。** 判定と生成器は表宣言だけを入力に取り（第80.5節）、行も Workspace の読取り結果も渡らない。実PostgreSQL の行を通すことは、この経路には無い（対象外）。二つの実装の一致は、表宣言を入力にする適合試験（`verdict_conformance_test.go`）が保つ。


## 83. 業務専門家が読む「決定表の書き方」を一冊にする（2026-12-08、実測つき）

第50〜82節は、決定表の記法・解析・推論・順序・束縛・生成を一つずつ設計してきた。**それは開発者向けの設計記録である。** 業務専門家が「どう書けばいいか」を読む資料は無かった。`docs/decision-table-authoring.md` を書いた。状態は「**書いた・例は実測した**」。

### 83.1 何を書いたか

記法・一致方針・条件の書き方・答えの書き方・順序と束縛・`within`・確かめ方・結果の読み方・指摘の読み方・保証することとしないこと・つまずきどころ。設計記録の 33 節を読ませる代わりに、**書く人に必要な 12 節**へ縮めた。

### 83.2 例と出力は、実物の `tei` で走らせて確かめた

**この節の要点はここである。** 業務向けの文書に動かない例を載せるのは、何も無いより悪い。ガイドの例はすべて実 Binary で走らせ、出力をそのまま載せた。

その結果、**書いた当初の誤りを四つ見つけて直した**。

| 誤り | 実測で分かったこと | 直した内容 |
| --- | --- | --- |
| 順序の例に穴がある | `band = 3/2` が 1 と 2 の間で未覆盖 | `0 ..< 2` と `2 ..` で数直線を覆う |
| 「文字が数として読まれる」 | 実際は**解析が拒否**する | 実際のエラー文を載せた |
| `within` の効き方 | 下側の穴に効く。上側の「行が止まる」は別 | 実測の表を載せた |
| 警告の意味 | 数値だけの表は無警告、文字を読む表は必ず `UNPROVED` | 四種の指摘を説明した |

### 83.3 実測で確かめた主張

ガイドが読者に約束している事柄は、次のとおり実物で確かめた。

| ガイドの主張 | 実測 |
| --- | --- |
| `0 ..< 10000` は 10000 を含まない | `matched` 行 1 / `10000` は行 2 |
| 数値だけの覆う表は警告なし | `validate` が `ok` |
| 四つの結果 | `matched` / `no row applies` / `more than one row applies: rows 1, 2` / `undecided` |
| `no value` と `not read` は別 | `undecided (no value: purchase_amount)` / `undecided (not read: band)` |
| 順序だけで `takes` が無いと答えが来ない | `undecided (not read: band)` |
| `takes` があると答えが来る | `before: sales.rate answered 1 (row 1), fed band` |
| `within` は下側の穴を証明する | 「0 から答えると言っているが行は 10 から始まる」 |
| 使えない入力名は拒否される | `invalid local name "memberClass" (must match [a-z][a-z0-9_]*)` |
| 引用符の無い文字は拒否される | `a text in quotes` を含むエラー |
| ページに生成の可否が出る | `- 生成Go: 下げられない（…）` |

### 83.4 到達性

`docs/README.md` の「知りたいことから探す」に一行足した。`docs/` の入口から辿れない文書は`TestEveryDocsPageIsReachable` が拒否するため、追加だけでは通らない。

### 83.5 主張しないこと

- **ガイドは製品の仕様ではない。** 仕様の正本は設計記録と実装である。ガイドは読み方の入口である。
- 例は**合成した Workspace** で走らせた。実PostgreSQL の行に対して同じ出力になることは確かめていない。
- 四種の指摘のうち `DECISION_UNPROVED` の意味（証明できなかった）は、第50節の解析の立場を書き写したもので、すべての場合を実測したわけではない。
- 生成Goに出せない理由は載せたが、**なぜ両方の経路があるのか**（`tei decide` では使える）は書いていない。
- 英語の出力（`no row applies` 等）をそのまま載せている。日本語化は別の作業である。


## 84. 実DBの読みで、当てなかった決定とその理由を告げる（2026-12-08、試験だけ）

第65.2節は、入力をその行の項目に解決できない決定表を**スキップする**と決めた。スキップ自体は正しい（別のDataについての決定は、この行についての決定ではない）。ところが**スキップが報告されていなかった。** 読者には「その決定が一致した」と読める。**理由を告げるようにした。** 状態は「試験だけ」。

### 84.1 とくに順序つきの決定が、黙って消えていた

`tei view` は決定表ごとに独立に当てる。`after ... takes band` の表が読む `band` は**先の決定の答え**であって、その行が持つ項目ではない（第78節）。だから解決できない。**何も告げずにスキップしていた。**

これは読者にとって最悪の形の沈黙である。答えが出ないだけでなく、「答えが出なかった理由」も出ない。読者は表が壊れているのか、データが足りないのか、順序のせいなのかを知る手段を持たない。

### 84.2 二つの理由を書き分ける

行から見ると同じでも、読者が次にすることが違う。

| 状況 | 報告 | 読者の次の行動 |
| --- | --- | --- |
| 入力が**先の決定の答え**（`takes`） | `the input band is fed by the earlier decision sales.rate, and this read decides each table on its own; reading the rows cannot supply it` | 先の決定を別に決める |
| 入力が**単にその行に無い** | `the rows of order_line do not carry the input band, so this decision was not applied to them` | その入力を読む Data を読む（読めば解決しうる） |

**「読めば解決しうる」と「読んでも解決しない」を区別する**のが要点である。前者は第32節の「読むことで決まることがある」に通じ、後者は「この読みでは決まらない」という別の結論である。

### 84.3 報告の形

| 形式 | 出るもの |
| --- | --- |
| JSON | `decisionNotApplied[]`（`operator`・`file`・`input`・`reason`） |
| テキスト | `decision <演算子> not-applied (<理由>)` |
| HTML | 「当てなかった決定」の節（第85節で接続、§86.5で実PostgreSQLの行で実走） |

テキストでは演算子の順に並べる（一覧の他の節と同じ規律）。

### 84.4 固定した独立Expected

`cmd/tei/cli_view_decision_not_applied_test.go`。理由の組み立てを純粋関数`decisionNotAppliedReason` に切り出したので、DBなしで固定できる。期待値は意味から手で書き、出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| `takes band` の表で `band` が解決できない | 理由に入力名・先の決定・`reading the rows cannot supply it` |
| 同上 | 「行が持たない」という**他方の理由を含まない** |
| 順序の無い表で `band` が解決できない | 理由に対象 Data・入力名・`do not carry the input` |
| 同上 | 「先の決定が供給する」という**他方の理由を含まない** |
| 二つの `after` があり片方が `takes band` | **供給する方**（`sales.rate`）を名指し、もう一方は名指さない |

### 84.5 主張しないこと

- 順序つきの決定を**実DBの行で決められるようにしたわけではない。** 決められないことを告げるようにしただけである。
- この報告は**決定が当たらなかった**ことを言う。当たったかどうかは分かっていない。
- ~~HTML 形式には載せていない。~~ **第85節で接続した。** この節を書いた時点では JSON とテキストだけだった。
- 実PostgreSQL の行で新しい欄が出ることは、~~まだ確かめていない~~ **2026-12-10 実走で確かめた**（PR #8354、`TestNotAppliedDecisionIsReportedOnRealPostgresRows`、PASS 18.12s。行が持たない入力 `region` を読む表を実DB読みに足し、`decisionNotApplied[]` に operator・input と `do not carry the input` の理由が出ること、`fed by the earlier decision` の理由と混ざらないこと、他の決定（順序つき・`first`）が同じ行で当たり続けることを確かめた）。

## 85. 順序の先の答えを、実DBから読んだ行へ渡す（2026-12-08、試験だけ）

第69節で順序の先の答えを一枚の記録へ渡し、第70節で記録の集まりへ渡し、第78節で束縛を表に書けるようにした。**どれも記録は呼出し側が書いたもの**で、実DBから読んだ行へは届いていなかった（第69.6節・§70.5・§78.6の「実PostgreSQL の行にこの経路を通すことはまだ確かめていない」）。届けた。**状態は「試験だけ」**。

### 85.1 何を足したか

- **順序付き評価の本体を、共有の `decisiontable` パッケージへ出した**（`ApplyOrderedDecision`／`ApplyOrderedDecisionToRecords`）。評価は表の集合と記録を読むだけで Workspace を読まないので、`ApplyDecisionTable` を共有へ出したとき（第76節の経緯）と同じ理由である。`internal/workspace` の名前は残り、表を共有型へ写して呼ぶ薄い入れ子になった。
- 共有の表型に `After`（順序と、答えが入る入力 `Takes`）を足した。`AsDecisionTable` が意味として運ぶ。Source 位置は持たない（第65節の変換と同じ原則）。
- **`validationread.Detail.ApplyOrderedDecision` を足した。** 実DBの行を記録へ写すのは既存の `ApplyDecision` と同じであり、前段の決定の入力が行のどの項目かを、**前段の入力名ごとに**呼出し側が明示する（`predecessorItems`）。Detail は意味IDだけを持ち、作者が書いた記号を持たないため、対応は推測せず引数で受ける（第52節と同じ規則）。
- 前段の入力で明示が無いものは **not-fetched** として読む。答えを出す代わりに、後段は `undecided` で未読を名指す。

### 85.2 実走

既存の実DB決定試験と同じ経路（実SQLiteのファイル→製品のSQL Executor→実現→マッピング→`Detail`）で、二つの表を D1 の四行（allocation `1`、`0.5`、`0`、NULL）へ当てた。

前段 `rate` は allocation で band を答える（`1 → 1`、`[0,1) → 2`）。後段 `final_rate` は `after rate takes band` と書き、band で答える（`1 → 10`、`2 → 20`）。

| 行 | 前段の答え | 後段の答え |
| --- | --- | --- |
| allocation 1 | band 1（表の行1） | **10**（表の行1） |
| allocation 0.5 | band 2（表の行2） | **20**（表の行2） |
| allocation 0 | band 2（表の行2） | **20**（表の行2） |
| allocation NULL | `undecided` | `undecided`、答えを出さない |

各行の報告は、前段の演算子・この行についての行番号と答え・答えが入った入力（`band`）・`Offered` を名指す。**読者はこの行について前段がどの行から答えたかを検算できる。**

### 85.3 固定した独立Expected

`internal/driver/validationread/decision_ordered_real_db_test.go`。期待値は表とseedから手で書き、実行結果を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| D1の三行（値がある） | `matched`、後段の答えは前段の band から出る（10／20／20） |
| 前段の報告 | 演算子・行番号・答え・`band`・`Offered` を名指す |
| allocation NULL の行 | `undecided`、前段は答えず `Offered` は偽 |
| 前段の入力が読めない行の集まり | 全行 `undecided`（allocation が not-fetched） |
| 呼出し側の束縛が表の `takes` と競合 | 拒否 |

### 85.4 主張しないこと

- **実PostgreSQL は使っていない。** 既存の実DB決定試験と同じ実SQLiteの経路である。PostgreSQLのCIスイートから流すことは、~~まだ確かめていない~~ **2026-12-09〜10 実走で確かめた**。browse-read-postgres CI が `TestOrderedDecisionIsAppliedToSerializedRows` を名指しで走らせ、緑になった（PR #8158・#8232・#8234・#8236 のCI）。手元の実走（次の追記）に続き、CI スイートでも同じ試験が走る。

> **2026-12-09 実走追記**：この経路の**実PostgreSQLでの実走**を手元で確認した（第77.4節の追記と同じ試験、`TestOrderedDecisionIsAppliedToSerializedRows`、PASS 7.78s）。第89節の `tei view` の行別表示に順序の先の答えが載ることも、この試験が実PostgreSQLで確かめている。
- `takes` は生成Go（第72節）には下げていない。
- 前段の答えが業務として正しいことでも、決定を受理したことでもない。前段の答えがこの行について何であったかを、検算できる形で返すだけである。




## 86. 同じ読みの HTML も、当てなかった決定を告げる（2026-12-08、試験だけ）

第84節は当てなかった決定を JSON とテキストで告げたが、**HTML 形式には載せていなかった。**一つの読みを三つの形で出す以上、**どの形でも同じことを告げる**必要がある。HTML を読む人だけが「その決定は一致した」と誤解してはいけない。**接続した。** 状態は「試験だけ」。

### 86.1 何を出したか

```html
<h2>当てなかった決定</h2>
<p>この読みは決定表ごとに独立に当てるため、次の決定には当てていない。
当てなかったことは、その決定が一致したことではない。</p>
<ul><li><code>sales.final_rate</code>: <理由></li></ul>
```

**「一致したことではない」を明記した**のが要点である。JSON とテキストは理由を出すが、ページを読む人には「答えが無い」が「通過した」に見えやすい。節を出すこと自体が「何かが起きていない」ことを示すが、それを言葉にした。

### 86.2 三つの形が同じ集合を出す

| 形式 | 出るもの | 並び |
| --- | --- | --- |
| JSON | `decisionNotApplied[]` | 表の順 |
| テキスト | `decision <演算子> not-applied (<理由>)` | 演算子の順 |
| HTML | `<h2>当てなかった決定</h2>` と箇条書き | 演算子の順 |

テキストと HTML は**同じ順序**にした。一つの読みを二つの形で見比べる読者が、並びの違いで別の集合に見えないようにするためである。

### 86.3 固定した独立Expected

`cmd/tei/cli_view_decision_not_applied_html_test.go`。期待値は意味から手で書き、描画の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 当てなかった決定がある読み | 見出し・演算子・理由（`reading the rows cannot supply it`）が出る |
| すべて当てた読み | 見出しを**出さない**（無いことを書かない） |
| 当てなかった決定がある読み | 「その決定が一致したことではない」を**明記する** |

### 86.4 試験が落ちることを確かめた

見出しの語を別の語に置き換えて（節を実質的に外して）走らせ、`TestHTMLStatesTheDecisionsTheReadDidNotApply` が**落ちる**ことを確かめた。戻すと通った。

第76・82節と同じ規律である。**落ちることを確かめていない試験は、通ることだけを確かめた試験である。**

### 86.5 主張しないこと

- 当てなかった決定を**当てられるようにしたわけではない。** 三つの形で告げるようにしただけである。
- Studio の射影はこのページを使っていない（Studio は共有ページ `RenderDecisionReport` を読む）。**この節は CLI の `tei view -format html` だけである。**
- 実PostgreSQL の行で新しい節が出ることは、~~まだ確かめていない~~ **2026-12-09 実走で確かめた**。契約のDB名の使い捨てPostgreSQLで順序つき決定の読み（第89節と同じ Seed・二つの表）を `-format html` で要求し、ページが描画され、「当てなかった決定」の節が出ない（両方の決定が当たった）こと、NULL の行が `undecided` になっても「当てなかった決定」ではないことを確かめた（`TestOrderedDecisionPageRendersRealPostgresReadWithoutClaimingUnapplied`、PASS 27.15s）。

## 87. 業務向けガイドに、当てなかった決定の読み方を足す（2026-12-08、試験だけ）

第83節で業務専門家向けのガイド `docs/decision-table-authoring.md` を書いた。第84・85・86節で `tei view` が「当てなかった決定」を三つの形で告げるようになったが、**ガイドにはその読み方が載っていなかった。** 足した。状態は「試験だけ」。

### 87.1 何を足したか

`## 8. 確かめ方` の下に `### 8.6 その読みが当てなかった決定を見る` を置いた。節を増やさず小節にしたのは、**既存の節番号を動かさないため**である（第83節ほかの参照が節番号を指している）。

| 内容 | 書いたこと |
| --- | --- |
| 出力の形（テキスト） | `decision <演算子> not-applied (<理由>)` |
| 二つの理由と、次にすること | 「先の決定の答え」は行を読んでも来ない／「行に無い」は別の Data を読めば来る |
| 三つの形 | `-format json` は `decisionNotApplied`、`-format html` は節、テキストは行 |
| 誤解の防止 | **「当てなかった」は「一致した」ではない** |

### 87.2 なぜガイドに必要か

第84節の要点は「**黙って消えない**」ことだった。製品が告げるようになっても、**その告げ方を読者が知らなければ意味がない。**ガイドは読者の入口であり、製品が新しいことを告げ始めたら、そこに書き足す必要がある。

### 87.3 主張しないこと

- ガイドの例は**この節について実走で確かめていない**。出力の形は第84節の実装と試験に基づく。
- 当てなかった決定を**当てられるようにしたわけではない**（第86.5節と同じ）。
- ガイドは製品の仕様ではない。仕様の正本は設計記録と実装である（第83.5節と同じ）。

## 88. 束縛先の入力は、呼出し側の値を捨ててから前段の答えだけを読む（2026-12-08、試験だけ）

第85節は順序付き評価を実DBの行へ届けた。そのとき**束縛先の入力に、呼出し側が行の項目を渡す必要がある**（記録は前段を決める前に組まれるからである）。**その値が答えに漏れると、表が述べたことと違う答えが出る。**漏れないことを試験で固定した。状態は「試験だけ」。

### 88.1 何が危ういか

`after rate takes band` と書いた表は、**band の値は前段の答えから来る**と述べている。呼出し側は記録を組むために band に行の項目を渡すが、それは**置き場所**であって値ではない。

前段が答えれば band は上書きされるので問題は起きない。**前段が答えなかったとき**が危うい。

| 前段 | 呼出し側の値が残ると | 正しい扱い |
| --- | --- | --- |
| 答えた | 上書きされるので影響なし | 前段の答えを読む |
| **答えなかった** | **残った値で後段が答えてしまう** | 未読として `undecided` |

後者は**静かに間違った答え**である。表は「前段から来る」と述べているのに、実際は行の別の値で答える。読者は検証できない。

### 88.2 実装は既に正しかった

共有の評価器（`internal/decisiontable/order.go`）は、束縛先の入力を**前段の答えを検討する前に `NotFetched` へ戻す**。だから呼出し側の値は捨てられ、前段が答えなければ未読のままになる。

```go
targetRecord[input] = DecisionInputValue{State: DecisionValueNotFetched}
if entry.Inference.Outcome == DecisionMatched {
    ... targetRecord[input] = value
}
```

**正しいが、試験が無かった。** 共有の評価器には直接の試験が無く、第85節の実DB試験は「前段と後段が同じ項目を読む」形だったので、置き場所の値が前段の入力と同じ値になり、**漏れても同じ答えになった。**

### 88.3 固定した独立Expected

`internal/decisiontable/order_placeholder_test.go`。期待値は表から手で書き、評価の出力を読み返していない。

前段 `rate` は金額で band を答える（`0..10000 → 1`、`10000..99999 → 2`）。後段 `final_rate` は `after rate takes band` で、band 1 なら 10、band 2 なら 20。

| 記録 | 呼出し側が渡した band | 前段 | 期待 |
| --- | --- | --- | --- |
| 金額 5000、band 2 | **2**（行2を選ぶ値） | 1 を答える | **行1 → `10`**（呼出し側の 2 ではなく前段の 1） |
| 金額 NULL、band 1 | **1**（行1を選ぶ値） | 答えない | **`undecided`、未読は `band`** |

### 88.4 試験が漏れを捕まえることを確かめた

共有の評価器のリセット行を外して走らせ、`TestOrderedDecisionDiscardsTheCallersValueWhenThePredecessorCannotAnswer` が**`unread = [], want [band]` で落ちる**ことを確かめた。戻すと通った。

**漏れそのものを狙った小試験が落ちた**ので、この試験は「通ることだけを確かめた試験」ではない。

### 88.5 主張しないこと

- 実装を変えていない。**既に正しかった振る舞いを試験で固定した**だけである。
- `tei view` から順序付き評価へは、まだ接続していない（第86.5節と同じ）。この試験は、接続するときに置き場所の値を渡してよい根拠になる。
- 実PostgreSQL の行でこの性質を確かめたわけではない。共有の評価器に型を直接与えて確かめた。

## 89. `tei view` が、順序を述べる決定を前段と一緒に当てる（2026-12-08、実DBで実測）

第78節で表が束縛を書けるようになり、第85節で実DBの行に順序の先の答えを渡すAPIができた。**しかし `tei view` は決定表ごとに独立に当てたままだった。** 順序を述べる表は「行がこの入力を持たない」として当てられないと報告されていた（第84・86節）。**前段と一緒に当てるようにした。** 状態は「**実DBで実測**」— CI の使い捨て PostgreSQL で通った。

### 89.1 どう接続したか

| 項目 | 扱い |
| --- | --- |
| 分岐 | `after` を述べる表は別の経路へ。独立経路は無変更 |
| 束縛先の入力 | 行が持つ項目を**置き場所**として渡す |
| 前段の入力 | 前段の表の入力名で行の項目に解決。解決できないものは未読 |
| 束縛 | 表が述べた `takes` から組む |

### 89.2 実DB試験が捕まえたバグ（この節の要点）

最初の実装は「置き場所の値は評価器が捨てるから何でもよい」として、**行が持つ最初の項目**を使った。CI は次で落ちた。

```
decision sales.final_rate could not be applied after its predecessors:
row 0: input band: "A-100" is not a decimal number
```

**捨てられるのは変換の後である。** `Detail` は束縛先の入力の値を**入力の宣言型で変換してから**評価器へ渡す（`decisionValue`）。置き場所が文字の項目（`item_code`）だと、数値入力の変換で落ちる。

第88節が固定した「捨てられる」は**共有評価器の中の話**であり、その手前の変換を素通りさせる根拠にはならなかった。**節をまたぐ推論が一箇所ずれていた**例である。

直したこと：置き場所を**入力と同じ型の項目**に限る。宣言型が数値（`std.decimal`・`std.money`・`std.integer`・`std.number`）なら数値項目、文字なら文字項目、真偽なら真偽項目。対応する項目が無い種別は空のままにし、その表は「当てられなかった決定」として理由つきで報告する。読み取り全体を失敗させるより、当てられないと告げるほうが正しい。

### 89.3 固定した独立Expected（実DBで走る）

`cmd/tei/decision_ordered_view_pg_test.go`。期待値はSeedと二枚の表から手で書いた。

- order 1001 の明細：数量 2（line 1）・0（line 2）・5（line 3）
- 前段 `quantity_band`：10 未満 → band 1
- 後段 `final_rate`：`after quantity_band takes band`、band 1 → **10**

| 確かめたこと | 期待 |
| --- | --- |
| 後段が適用された | `decisionTables` に `sales.final_rate` がある |
| 3行すべて | `matched`、答え **`10`** |
| 後段が「当てられなかった決定」に現れない | `decisionNotApplied` に無い |

DSNが無ければスキップする。**スキップは合格ではない。** ワークフローへ登録した（DSNゲート検査 `TestDSNGatedTestsAreNamedByAWorkflow` の要求）。

### 89.4 読者向け文書も直した

`tei view` が順序つきの決定を当てるようになったので、**「未接続」と書いていた文書を直した**。

- `docs/status.md`：`tei view` から順序付き評価を未接続の一覧から外し、実DB試験で確かめていることを書いた
- `docs/decision-table-authoring.md` **8.6**：順序つきの決定は前段と一緒に当てること、「当てられなかった」の二つの理由と次にすること

### 89.5 主張しないこと

- 前段が答えない行が `undecided` になることは、**第90節で実DBで確かめた**（前段が数量5を覆わない表に変え、行3が未読の `band` を名指すことを実測）。
- 順序が環になる場合も、この試験の範囲外である。
- ~~HTML形式と~~ Studioへの反映は別経路で、この節では触れていない。**HTML形式には、2026-12-27に行ごとの判定・答え・理由を載せた**（#9496）。テキスト形式には載せていない。
- 置き場所の型対応は**組み込み型の名前**で判定している。独自の型名を使うWorkspaceでは対応が見つからず「当てられなかった」として報告される（誤った答えは出さないが、当てられない）。

## 90. 前段が答えない行が未決になることを、実DBで確かめる（2026-12-08、実DBで実測）

第89.5節は「前段が答えない行が `undecided` になることは、この試験では確かめていない（Seedの全行が band 1 になるため）」と書いた。**その穴を塞いだ。** 状態は「実DBで実測」。

### 90.1 どう確かめたか

前段の表を「**4 未満だけに band 1 を答える**」形に変えた。`order 1001` の明細は数量 2・0・5 である。

| 明細 | 数量 | 前段 | 後段 |
| --- | --- | --- | --- |
| line 1 | 2 | band 1 | **10** |
| line 2 | 0 | band 1 | **10** |
| line 3 | **5** | **答えない**（覆っていない） | **`undecided`、未読は `band`** |

行3の数量5は前段の行が覆っていないので、前段は当たらなかった。後段は `band` を**未読**として扱い、未読の入力として `band` を名指す。

### 90.2 何を実測したことになるか

第88節が固定した「束縛先の入力は呼出し側の値を捨ててから前段の答えだけを読む」と、第89節が設計した「前段が答えないことを『答えが無い』ではなく『読まれていない』として扱う」が、**実DBから読んだ行でも成り立つ**ことである。

前段が答えなかったのに呼出し側の値（置き場所）で後段が答えてしまえば、この試験の行3は `matched` になる。**`undecided` かつ未読が `band` であることが、置き場所が答えに漏れていないことの実DBでの証拠である。**

### 90.3 固定した独立Expected

`cmd/tei/decision_ordered_view_pg_test.go`（既存の試験を厳しくした）。期待値はSeedと二枚の表から手で書いた。

| 確かめたこと | 期待 |
| --- | --- |
| line 1・2 | `matched`、答え **`10`** |
| line 3 | `undecided`、未読に **`band`** |
| 後段 | 「当てられなかった決定」に現れない |

### 90.4 主張しないこと

- 順序が**環**になる場合の実DB挙動は、**第93節で実DBで確かめた**（環の外側の決定は undecided、未読は band。実測の過程でネスト呼出しの漏れという本物のバグが見つかり、修正された）。
- 前段が **SQL NULL** を読む場合の挙動は、**第92節で実DBで確かめた**（使い捨てDBで制約を外し、行を NULL に更新して実測）。
- 実装を変えていない。第89節で統合した挙動を、より厳しい条件で確かめただけである。

## 91. ガイドの二つの主張を、実物の `tei` で確かめる（2026-12-08、実測）

業務向けガイドに書いた二つの主張を、実物の `tei` で確かめた。**どちらも正しかった。**状態は「実測」。コードは変えていない。

### 91.1 `takes` があれば `-feed` は要らない（ガイド §8.3）

ガイドは「表に `takes` があれば `-feed` を渡さなくてよい」と書いている。前段 `rate` と後段 `final_rate`（`after rate takes band`）を用意して走らせた。

```
$ tei decide -operator final_rate -values purchase_amount=5000
before: sales.rate answered 1 (row 1), fed band
sales.final_rate	row 1	answer 10
```

**`-feed` を渡さずに前段が決まり、後段が 10 を答えた。** 同じ値を `-feed rate=band` でもう一度渡しても結果は同じで、**呼出し側が表の束縛を繰り返しても答えは変わらない**（第78節の「表の `takes` が正本で、呼出し側の重複は落とす」どおり）。

### 91.2 環になっている決定は答えを出せない（ガイド §6・§10）

ガイドは「環になっている決定はどれも答えを出せない」と書き、`DECISION_CYCLE` を指摘の一覧に載せている。`a` が `b` の後に、`b` が `a` の後に当て、**互いの答えを`takes band` で読み合う**二枚で走らせた。

```
$ tei validate
semantic/sales/decisions.tei.md:1:44	warning	DECISION_CYCLE	the decisions wait for each other: sales.a -> sales.b; ...
ok

$ tei decide -operator sales.a -values purchase_amount=5000
before: sales.b did not answer (undecided)
sales.a	undecided (not read: band)
```

**警告と `undecided` が一致している。** 環の外側の決定は前段の答えを受けられないので、束縛先の入力は未読になる。`validate` が `ok` を返すのは、警告が**指摘であって失敗ではない**からであり、これは第84節の「指摘」と「失敗」の区別と同じである。

### 91.3 計測の副作用について（開発知識）

同じ出力を Python の `subprocess` で取り込むと、日本語の部分が `\ufffd` に化けた。**製品の不具合ではなく、Windows のパイプ経由の取得側の問題である。** PowerShell から直接実行すると正しい日本語が出る。日本語を含む CLI 出力を機械的に検査するときは、`subprocess` の取得結果だけを根拠にしない。

### 91.4 主張しないこと

- どちらも**実装を変えていない。** ガイドの記述が実装と合っていることを確かめただけである。
- 環の**実DB**挙動（`tei view` 経由）は、~~まだ確かめていない~~ **2026-12-09 実走で確かめた**（第93節の試験 `TestOrderedDecisionInACycleIsUndecidedOnRealRows`、PASS 32.42s。環の中の決定は `undecided` で、未読は `band` を名指す）。
- 実測は合成した作業領域で行った。実PostgreSQL ではない。

## 92. 前段が SQL NULL を読むとき、二つの決定が別の理由を述べることを実DBで確かめる（2026-12-09、実DBで実測）

第90.4節に「前段が SQL NULL を読む場合の挙動は、この試験では確かめていない」と残っていた。**塞いだ。** 状態は「実DBで実測」。実装は変えていない。

### 92.1 どう確かめたか

数量5の明細を **SQL で NULL に更新**してから読み直し、二つの決定がそれぞれ別の理由を述べることを確かめた。

| 決定 | 結末 | 述べる理由 |
| --- | --- | --- |
| 前段 `quantity_band` | `undecided` | **`missing` に `quantity`**（値を読んだが無い） |
| 後段 `final_rate` | `undecided` | **`unread` に `band`**（束縛先が読まれなかった） |

**覆わない値と SQL NULL は読者にとって別の情報である。** どちらも「当てない」点は同じでも、次にすることが違う。**言葉で書き分けられていること**を実DBの行で確かめた。

前段の答えも観測した。前段は独立の経路でも当たるので `decisionPerRow` に出ており、**後段だけを見るのでは「値が無い」と「読まれていない」を区別できない**。

### 92.2 CI が仮定の誤りを捕まえた（この節の要点）

最初の実装は生成DDLの列へ直接 NULL を書こうとした。CI は次で落ちた。

```
ERROR: null value in column "quantity" of relation "order_lines"
violates not-null constraint (SQLSTATE 23502)
```

生成DDLは `quantity` を not null で作る。**Workspace が required と宣言しているから**である。仮定の誤りは「生成した表に NULL が書ける」というもので、実物は黙って書かせなかった。

直したこと：`alter table ... drop not null` で制約を外してから NULL に更新する。制約を外すのは**使い捨てDBの中だけ**である。Workspace が required と宣言した列でも、**Workspace が生成しなかった表には値が無い状態がありうる。**決定表が答えねばならないのはその場合であり、NULL の場合を作る場所は使い捨てDBであって生成DDLではない。

### 92.3 主張しないこと

- 実装を変えていない。既に統合された挙動を NULL という別の条件で確かめただけである。
- 順序が**環**になる場合の実DB挙動は、**第93節で確かめた**（この節を書いた時点では未検証だった）。
- 後段が `unread` を述べるのは設計どおり（束縛先は前段の答えから来るもので、行の値ではない）だが、この試験が固定するのは**観測された言葉**である。

## 93. 環の実DB実測が、ネスト呼出しの漏れという本物のバグを捕まえる（2026-12-09、実DBで実測・修正）

第90.4節に残る最後の一つ「順序が環になる場合の実DB挙動」を確かめようとしたら、**実DB試験が本物のバグを捕まえた。** 直してから、環の実測を完成させた。状態は「実DBで実測・修正」。

### 93.1 見つかったこと

互いの答えを `takes band` で読み合う二つの決定を `tei view` で当てると、環の外側の決定が `undecided` ではなく **`matched`** になった。第91.2節の合成Workspace（`decide` 経路）では `undecided` だったのに、である。

**原因は共有評価器のネスト呼出しだった。** 前段を決める呼出しは束縛に `nil` を渡し、「呼出し側が書いた記録をそのまま読む」としていた。`tei view` の経路は束縛先の入力に**行の項目を置き場所として渡す**ので、記録には `band` の置き場所の値が入っている。**前段が自分の `After` を持つとき、その束縛先はリセットされない**ので、置き場所の値で前段が答えてしまった。環の外側の決定はその「答え」を受け取り、`matched` になった。

**第88節が排除した漏れと同じものが、一段深い層で起きていた。** 第88節の試験は最上位の決定の束縛先だけを守っていた。第92節は実DBで「漏れていないことの証拠」を観測したが、それは**前段が `After` を持たない**形だった。環は「前段が自分の `After` を持つ」最初の実測だった。

### 93.2 直したこと

ネスト呼出しに**前段自身の表が述べる束縛**（`After` の `takes` から組むもの）を渡す。前段は自分の記述どおりに決まり、自分の束縛先を `NotFetched` に戻してから自分の前段の答えを検討する。

- **環**：自分の前段が自分自身なので `undecided` になり、置き場所は捨てられる
- **三段の鎖**（`final → mid → rate`）：rate の答えが mid の入力へ、mid の答えが final の入力へ、**各自の表の束縛を通って**渡る。これまでは鎖の途中で答えが渡らない別の欠陥もあった

### 93.3 固定した独立Expected

`internal/decisiontable/order_cycle_chain_test.go`。

| 試験 | 固定すること |
| --- | --- |
| 環 | `undecided`、未読は `band`、前段は答えを提示しない |
| 三段の鎖 | rate 1 → mid 10 → final **100** |

呼出し側の `band=999` が漏れたら mid は 20、final は **200** になるので、**この二つは漏れを区別できる。**

### 93.4 試験が漏れを捕まえることを確かめた

修正を一時的に戻して走らせ、**両試験が予測どおりに落ちる**ことを確かめた。

```
a: outcome = "matched", want "undecided"
final: answer = "200", want "100"
```

戻すと全試験が通る（`decisiontable`・`workspace`・`codegen/decisiongen`、適合試験と判定/生成の整合も無影響）。

### 93.5 環の実測（修正後）

修正後の実DB試験（`cmd/tei/decision_cycle_view_pg_test.go`、ワークフロー登録済み）が CI で **PASS** した。

| 確かめたこと | 期待 |
| --- | --- |
| 両方の決定 | 「当てられた決定」として現れる |
| どの行も | `undecided`、未読に `band` を名指す |
| 「当てられなかった決定」 | 現れない |

**環のコストは答えであって適用ではない。** 第91.2節で合成Workspaceで実測した「警告と `undecided` の一致」が、実DBから読んだ行でも同意する。

### 93.6 主張しないこと

- 三段の鎖の**実DB**試験は、~~まだない~~ **2026-12-09 に #7936 が足して、実PostgreSQLで実走した**（`TestOrderedChainFeedsThroughItsOwnOrderOnRealRows`。当時の評価器の実装漏れは #7936 系の `collectViewPredecessors` で直り、環を含めて緑になった）。
- `tei decide` 経路の合成実測（第91.2節）は、この修正で**変わらない**ことを全試験が示している。
- codegen は順序つきの表を下げないため、生成Goへの影響は無い。
- 第90.4節の三項目（uncovered・NULL・環）は**すべて実測済み**になったが、それ以外の条件（複数の前段、`takes` 無しの `after` など）の実DB実測は別の機会である。

## 94. 三段の鎖の実DB実測が、順序の遷移閉包の欠けを捕まえる（2026-12-09、実DBで実測・修正）

第93.6節に「三段の鎖の実DB試験はまだない」と残っていた。試験を書いたら、**実DB試験が実装の穴をもう一つ捕まえた。** 直してから、鎖の実測を完成させた。状態は「実DBで実測・修正」。

### 94.1 見つかったこと

`final → mid → rate` を遠い端（final）から当てると、CI で次の失敗が出た。

```
decision sales.final could not be applied after its predecessors:
row 0: the decisions state no table of sales.rate
```

`applyViewOrderedTable` は `table.After` から前段を**一層だけ**集めていた。mid は自分の `After`（`rate`）を持ち、**ネスト呼出しは自分の前段を「この読みが渡した表」の中で解決する**。`rate` がその表に無いので、鎖の中央で失敗した。

**なぜ今まで気づかなかったか**が、この種の欠陥の性格を示している。

| 経路 | なぜ通ったか |
| --- | --- |
| 第89節の二表の鎖 | 一層で閉じるため**偶然**通った |
| 第93節の環 | 自分自身に戻るため通った（table は自動で tables の先頭に入る） |
| **三段の鎖** | **初めてこの層を通った** |

### 94.2 直したこと

`collectViewPredecessors` が `After` を**再帰的**にたどり、遷移閉包を集める。各決定を一度だけ集める（自分自身は最初から seen なので環でも止まる）。Workspace が述べない前段は**誤りのまま**である。述べもしない決定なしに答えるのは、無から答えることになる。

### 94.3 実測（修正後、CI で PASS）

`cmd/tei/decision_chain_view_pg_test.go`。期待値は Seed と三枚の表から手で書いた。

| 明細 | rate | mid | final |
| --- | --- | --- | --- |
| line 1・2（数量2・0） | matched 1 | **matched 10** | **matched 100** |
| line 3（数量5） | **no-match** | undecided、未読 `band` | undecided、未読 `band` |

**置き場所（band=数量の値）が漏れたら mid は 20、final は 200** になるので、この試験は漏れと閉包の両方を区別できる。行3の `no-match`（読んだが覆わない）と`undecided`（読まれていない）の区別も、鎖の中で観測した。

### 94.4 実DB試験が捕まえたバグの系譜

この縦断で、実DB試験が捕まえた欠陥は**三つ**になった。どれも合成環境では見えない層にあった。

| 節 | 捕まえたもの | なぜ合成で見えなかったか |
| --- | --- | --- |
| 第89節 | 束縛先の置き場所の型が違うと変換で落ちる | Detail の型変換は実DBの行でしか走らない |
| 第93節 | ネスト呼出しが呼出し側の値を読む | 前段が自分の After を持つ形は環でしか現れなかった |
| **この節** | 前段が一層しか集まっていない | 鎖が三段になるまでは閉包の欠けが表に現れなかった |

**実DBで通すことそのものが検証である。** 経路の層が一つ増えるたび、それまで通っていた試験は「同じ層しか通っていなかった」という可能性を常に抱える。

### 94.5 主張しないこと

- 閉包は**任意の深さ**で動くはずだが、実測は三段までである → **第95節で四段を実測した**。
- 前段が SQL NULL を読む場合と鎖の組み合わせは、別の機会である → **第95節で実測した**（四段の鎖で NULL の行）。
- この修正は `tei view` の経路だけである。`tei decide` は Workspace の全表を渡すため、元々この問題を持たない。

## 95. 四段の鎖と NULL の行が、鎖の残りの主張を実DBで確かめる（2026-12-09、実DBで実測）

第94.5節に「実測は三段まで」「前段が SQL NULL を読む場合と鎖の組み合わせは別の機会」と残っていた。**一度に塞いだ。** 状態は「実DBで実測」。

### 95.1 どう確かめたか

`top → upper → mid → rate` の**四段**の鎖を遠い端から当て、行3の数量を使い捨てDBで SQL NULL に更新する。

| 明細 | rate | mid | upper | top |
| --- | --- | --- | --- | --- |
| line 1・2（数量2・0） | matched 1 | **matched 10** | **matched 100** | **matched 1000** |
| line 3（NULL） | undecided、missing `quantity` | undecided、未読 `band` | undecided、未読 `band` | undecided、未読 `band` |

**二つを一度に観測した:**

- **閉包は四段でも動く**: 四つのリンクを各自の表の束縛を通って渡る。
- **NULL で鎖全体が未決になる**: rate が値を読んで「無い」と言い、その下の束縛先はすべて読まれないまま。**鎖の途中で置き場所の値が答えに変わる箇所が無い**ことを、四段の深さで観測する。

置き場所がどこかで漏れたら mid は 20、upper は 200 になるので、**この試験は漏れを区別できる**。

### 95.2 固定した独立Expected

`cmd/tei/decision_four_chain_view_pg_test.go`。期待値はSeedと四枚の表から手で書いた。ワークフローに登録済み（DSNゲート検査の要求）。CI の使い捨て PostgreSQL で **PASS** した。

### 95.3 主張しないこと

- 五段以上はこの試験の範囲外である（閉包は再帰なので動くはずだが、実測は四段まで）。
- 環と鎖の組み合わせ（一部が環の一部が鎖）は、**第96節で実DBで確かめた**。
- 実装を変えていない。第93.2節・第94.2節の修正が作った経路を、より深い鎖と NULL の組み合わせで確かめただけである。

## 96. 鎖の途中に環が埋め込まれた形が、閉包と循環検出の協調を実DBで確かめる（2026-12-09、実DBで実測）

第95.3節に「環と鎖の組み合わせは別の機会」と残っていた。**塞いだ。** 状態は「実DBで実測」。

### 96.1 どう確かめたか

`top → mid → ring_a → ring_b → ring_a`（**鎖の途中に環**）という形を、実DBの明細行に当てた。この形は、**閉包収集（第94.2節）と循環検出が初めて協調する場所**である。

- `collectViewPredecessors` は環の構成員を**一度だけ**集める（`seen` が環の再入を止める）
- 評価器は鎖を下って環に入り、環の中のどの決定も**すでに決定中の決定**を待つので、環は何も答えず、**その上の鎖も未決のまま**

### 96.2 実測

| 決定 | 期待 |
| --- | --- |
| `rate`（環と無関係） | **matched 1** — 環がかかるのは環の中とその上だけであり、読み全体ではない |
| `ring_a`・`ring_b`・`mid`・`top` | **undecided、未読は `band`** — 置き場所が環のどの層でも答えに変わらない（第93.1節） |

五つの決定すべて「当てられた決定」として現れ、「当てられなかった決定」は現れない。`validate` は `DECISION_CYCLE` の警告と `ok`（第91.2節・第93.5節と同じ一致）。

### 96.3 CI が期待値の誤りを捕まえた

最初の試験は rate に全行 `matched 1` を期待した。CI は次で落ちた。

```
line 3 rate: outcome="no-match" answer="", want matched "1"
```

行3の数量5は rate の行（4 未満）が覆わないので、rate の結果は `no-match` である（値を読んだが当たる行が無い）。**第90節の「覆わない値」と同じ区別を、期待値を書くときにも守るべきだった。** 直して CI で **PASS** した。

### 96.4 固定した独立Expected

`cmd/tei/decision_ring_chain_view_pg_test.go`。期待値はSeedと五枚の表から手で書いた。ワークフローに登録済み（DSNゲート検査の要求）。

### 96.5 主張しないこと

- 二つの環、環の中に鎖がある形（環が他の環を参照する形）は、この試験の範囲外である。
- 実装を変えていない。第93.2節・第94.2節の修正が作った経路を、組み合わせの形で確かめただけである。

## 97. 二つの評価器を一つの意味へ束ねる — workspace は委譲する（2026-12-10、実装・全試験）

第77節は「意味の重複を減らす」ことを誓い、第76節の適合試験が二つの評価器を同じ答えに保ってきた。棚卸し（DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08 §4）は、workspace 側の複製が当時 dead であることと、一括形の受理する hit policy が違うことを名指し、「**どちらかを接続した人が、もう一方の期待と違う結果を得る**」と予告していた。その後、規程ガバナンスの参照が `workspace.ApplyDecisionTable` を生産で呼び、**複製は生き返った。****委譲に変えて、意味の正本を `internal/decisiontable` に一つだけ置いた。** 状態は「実装・全試験」。

### 97.1 何を変えたか

| 関数 | 前 | 後 |
| --- | --- | --- |
| `workspace.ApplyDecisionTable` | 180行の複製 | `AsDecisionTable` + `sharedRecord` → 共有評価器 → `workspaceInference` で戻す |
| `workspace.ApplyDecisionTableToRecords` | `unique` のみ受理 | 共有一括形へ委譲。**両方の hit policy を答える** |

**178行の複製が消えた。** 呼び出し側の API の形は変わらない（規程ガバナンスは `Outcome`・`Row`・`Answer`・`Rows`・`Missing`・`Unread`・`Reasons` をそのまま読む）。順序つきの評価は既に第85節で委譲済み。これで**決定の意味は `internal/decisiontable` に一つだけ**である。

### 97.2 棚卸しが予告した欠陥の解消

一括形の受理は共有の振る舞いに揃えた。複製は `unique` のみを受理し `first` を拒んでいたが、単数形は初めから `first` を答えていた。棚卸しは、この差を「接続した瞬間に欠陥になる」と名指していた。接続は規程ガバナンスで起きたので、欠陥はこの修正で解消される。

**独立Expected:** `internal/workspace/decision_batch_wrapper_test.go` が一括形が `first` を答えることを固定（最も早く当たる行が答え、両方の当たり行が `Rows` に報告される）。**守り:** 複製の `unique`-only 検査を一時的に戻して走らせ、`TestBatchWrapperAnswersAFirstTable` が「the batch refused a first table」で落ちることを確かめた。戻すと通る。

### 97.3 適合試験は変わらず守り続ける

第76節の適合試験（`decision_evaluator_conformance_test.go`）は、**wrapper と共有実装に同じ問いを投げる形のまま**残った。意味が一つになっても、wrapper が正しく運べているかを問う試験として意味を持つ。

### 97.4 主張しないこと

- **型の統合はしていない。** `workspace.DecisionInference` などの結果型は CLI と規程ガバナンスが読む API の形として残り、バック変換（`workspaceInference`）が形を運ぶ。型を共有型の alias にする次の一手は、別の判断である。
- 一括形の `first` 受理は**振る舞いの拡大**である。呼び出しは今のところ `unique` の表だけなので、表に出る変化は無い。
- 解析（重複・重なり・穴）と図と報告は、workspace 側に残る（それらは Workspace の Source 位置とDomains を読むためである）。

## 98. 記録と答えの型を共有型の alias にし、変換の層を消す（2026-12-10、実装・全試験）

第97.4節は「型の統合は次の判断」として残していた。実施した。状態は「実装・全試験」。

### 98.1 何を変えたか

記録と答えの型は、第97節の調査で**共有型とフィールドが同一**であることを確かめてあった。その13の型（記録3・答え3・一括3・順序の答え4）を**共有型の alias** にした。**意味が一つなら型も一つでよい。**

### 98.2 変換の層が消えた

| 消えたもの | 役割 |
| --- | --- |
| `sharedRecord`・`sharedRecords` | 記録を共有型へ写す |
| `workspaceInference` | 答えのフィールドを一つずつ運ぶ |
| `workspaceOrdered` | 順序の答えのフィールドを運ぶ |

`ApplyDecisionTable` は**表の変換だけ**（Source位置を持つ workspace 型から、意味だけの共有型へ — 第65節以来の原則）を残して共有を呼び、順序つきの二つは `orderedTables` の変換だけを残して直接返す。

**282行が消えた。** 決定の意味とその型は `internal/decisiontable` に一つだけである。

### 98.3 Counts メソッドの移住

alias 型にはメソッドを定義できないため、`DecisionOrderedBatch.Counts` は**共有側へ移住した**。CLI の呼び出し（`batch.Counts()`）は変わらない。

### 98.4 適合試験は表の変換を問い続ける

記録の変換呼び出し（`sharedRecord`）は型が alias になったので外したが、**表の変換（`AsDecisionTable`）は残っている実作業**であり、適合試験は wrapper と共有実装に同じ問いを投げる形でそれを問い続ける。

### 98.5 主張しないこと

- **表の型の統合はしない。** workspace の `DecisionTable`・`DecisionInput`・`DecisionCellValue` は Source 位置と Domains を運ぶ解析側の型であり、意味だけを運ぶ共有型とは意図的に別である（第65節以来の原則）。
- 実DB試験・適合試験・CLI の全試験は PASS したが、振る舞いは変わっていない（alias は名前の別名であり、値の解釈は変わらない）。

## 99. 決定表が、事実の導出を宣言し、記録から導いて答える（2026-12-10、実装・試験）

決定表の入力のうち**真偽値**は、記録の値をそのまま読むのではなく、**Workspace が宣言した規則から導く**ことができるようにした。新しい演算子も推論器も作らず、既存の rule 三値評価（`validationeval.Decide`）を再利用する。状態は「**実装・試験**」。

### 99.1 宣言の形

表の印に `derives <input> from <rule>[, <rule>...]` と書く。解決時に「入力が表の入力であること・入力が `truth` であること・規則が Workspace に宣言済みであること」を検査する。**書かれていない導出は解析から読み返さない**（第83節の原則と同じ）。

### 99.2 記録からの導出

`internal/workspace/derive.go` の `DeriveInputs(loaded, table, record)` が、導出を **AND** で評価する。

| 状況 | 導出した値 |
| --- | --- |
| 全規則が `satisfied` | `true` |
| 一つでも `not-satisfied` | `false` |
| 記録の値が空文字（null） | `false`（導出は false） |
| 記録にそのキーが無い（not-fetched） | **`undecided` のまま**（false へ丸めない） |
| 判定不能 | `undecided`＋理由（評価した規則を報告） |

**「読めなかった」と「偽だった」を区別する**のが要点である。区別しないと、未取得の入力を偽と読み、決定が当たったように見える。

### 99.3 製品CLIの入口

`tei decide -record <file>` を足した。canonical 属性 ID を鍵にした JSON の一つの記録を受け、表の宣言済み導出だけを評価する。**同じ入力を `-record` と `-values` の両方で与えると拒否**する（入力の出所は一つ）。`-records`（記録の集まり）との併用も拒否する。追加のコード名も評価器も作らず、既存の `INVALID_ARGUMENT`・終了2 の経路を使う。

### 99.4 独立Expected

`internal/workspace/derive_test.go`・`derive_example_test.go`（5試験）と、CLI の契約試験。期待値は表と例から手で書いた。出荷例（`examples/regulation-governance`）の実データでも、承認済み＝`exception-covers`、空文字＝`control-required`、未読＝`undecided`、同一人物＝`control-required` を確かめた。

### 99.5 主張しないこと

- **導出の宣言と実際の評価範囲は、まだ説明し尽くしていない。** どの規則が評価されたかは報告するが、「宣言した導出のうち実際に効いたもの」を読者向けに整理する表示は別である（#8141 の残件）。
- 正常な `undecided` の原因（未取得／NULL）を CLI で区別して投影することは、この節の範囲外である。**Workspace 側は §102 で検収中（PR #8618）、CLI への投影は残件。**
- 導出した値が業務として正しいことの受理ではない。規則の AND が false を述べたことを、決定の入力として使うだけである。

## 100. 五段の鎖が、実DBの行で答えを渡す（2026-12-11、実DBで実測）

§95.3 は「閉包は**任意の深さ**で動くはずだが、実測は四段までである」と残していた。**五段で実測した。** 状態は「**実DBで実測**」。

### 100.1 形

`apex → top → upper → mid → rate` の五段。遠い端（`apex`）から当て、`rate` は数量だけを読む。閉包（`collectViewPredecessors`）は再帰なので、深さは原理的に上限が無い。この試験は**その再帰の深さを、実DBの行で一段だけ先へ延ばして可視にする**（§95 の四段の先）。

### 100.2 未決の二つの形も同時に置く

同じ行に、それまでの鎖が測った未決の二形を置く。行3の数量 5 は `rate` の行が覆わない（no-match）。その行の数量を NULL にすると missing になる。どちらでも、下の fed 入力は未読のままで、その上の鎖は全体が `undecided` になる。

### 100.3 独立Expected

`cmd/tei/decision_five_chain_view_pg_test.go` の `TestOrderedChainFiveDeepFeedsThroughOnRealRows`。期待値は表と Seed から手で書いた。手元の実PostgreSQL 17.12（契約のDB名 `tei_browse_read_e2e`）で **PASS 107.40s**。既存の三段・四段・環入り鎖の回帰も PASS（14.22s）。

### 100.4 主張しないこと

- 六段以上は実測していない。**五段までである。**
- 「任意の深さで動く」ことを証明したわけではない。再帰の閉包が一段深く動くことを、実DBの行で確かめただけである。
- 実PostgreSQL は使い捨てDBの実走であり、CI では browse-read-postgres が名指しで走らせる（PR #8408 のCIで緑）。

## 101. 判定と生成器の一致を、入力種別×方針×順序の全30通りで照合する（2026-12-12、試験）

§82.6 は「五つの形しか通していない。入力種別・方針のすべての組み合わせではない」と残していた。**30通りで照合した。** 状態は「**試験**」。実装は変えていない。

### 101.1 三つの次元

| 次元 | 値 |
| --- | --- |
| 入力種別 | `number`・`text`・`truth`・`date`・`any`（意味模型が名指す5種） |
| 一致方針 | `unique`・`first`（構文が読む2種）・`collect`（構文が読まない1種） |
| 順序 | なし・あり（`after ... takes value`） |

5 × 3 × 2 = **30通り**。各組み合わせで、判定（`workspace.DecisionCodegenVerdictFor`）と生成器（`decisiongen.Generate`）の受理/拒否が一致することを確かめる。

### 101.2 結果

**30/30 PASS。不一致は無かった。** 判定と生成器は、入力種別・方針・順序のすべての組み合わせで同じ答えを述べる。

**試験の試験**：判定側をわざと広げて `date` を受け付けるようにすると、matrix は `date/unique` と `date/first` で落ちる。戻すと通る。この照合が実際に食い違いを捕まえることを実測した。

### 101.3 表の範囲の限界

`TestTheMatrixNamesEveryKindAndPolicy` が、意味模型の入力種別・構文の方針のうち表に載っていないものを報告する。意味模型に新しい種別や方針が増えたら、この表は自動では広がらない。**この表は「決まった組み合わせを並べたもの」であって「すべての証明」ではない**ことを、試験自身が守る。

### 101.4 独立Expected

`internal/codegen/decisiongen/verdict_conformance_matrix_test.go`（`TestCodegenVerdictAndGeneratorAgreeOnTheWholeMatrix`・`TestTheMatrixNamesEveryKindAndPolicy`）。期待はコードの受理条件から手で書き、出力を読み返していない。

### 101.5 主張しないこと

- 30通りを並べただけで、**起こりうるすべての表**を証明したわけではない。
- 生成器の受理条件（`unique`/`first`・行あり・順序なし・`number`/`text`/`truth`）は変えていない。
- 二つの実装を一つに統合していない（§82.6 の既存の主張のまま）。判定は生成器を呼ばずに条件を並べている。

## 102. 導出の未決理由と実評価範囲を、評価器から消費側へ失わずに渡す（2026-12-13、検収中の実装・試験）

§99.2 は「読めなかった」と「偽だった」を区別することを要点にしたが、**正常な未決の理由（未取得と NULL）を消費側へ伝えることと、実際に評価した規則だけを保持すること**を §99.5 の残件に残していた。その Workspace 側を PR #8618 が実装する。状態は「**Workspace 実装・試験（検収中）。CLI への投影は残件**」。

### 102.1 足した欄

`internal/workspace/derive.go` の `DerivedInput` に欄を足した。新しい理由 enum も評価器も作らず、既存の `validationeval.Undecided` を規則 ID と組にして運ぶ。

| 欄 | 意味 |
| --- | --- |
| `Rules` | 宣言された規則参照（従来の格納内容を維持） |
| `EvaluatedRules` | **実際に評価した**規則（評価順） |
| `UndecidedReasons` | 未決になったときに観測した原因（`DerivedUndecidedReason{Rule, Cause}`） |

`Rules` の意味を変えず、実際に評価した規則を別欄に足しているので、既存の消費側の意味を壊さない。

### 102.2 三つの規律

| 規律 | 検査 |
| --- | --- |
| 短絡（false が確定）で未評価の規則を評価済みにしない | `short_circuit_leaves_invalid_end_unvisited` |
| 既知 false で確定した fact に未決理由を付けない | `unread_followed_by_false`（`UndecidedReasons` を nil に戻す） |
| 未取得と NULL の原因を区別して保持する | `evaluation_day_not_fetched`・`evaluation_day_read_as_null` |

§8578（実際に生じた評価エラーを判定不能に丸めない）の error 即時返却は維持する。

### 102.3 独立Expected

PR #8618 が追加する試験（`derive_reason_test.go`、未マージ）の `TestDerivationPreservesObservedUndecidedCauses`（6ケース）。手元の worktree（`35bd3077f7`）で **6/6 PASS**、`internal/workspace` の全試験 **PASS（121.85s）**。

**試験の試験**：コードを壊して実効性を実測した。短絡後に未評価の規則も `EvaluatedRules` へ記録すると `unread_followed_by_false`・`short_circuit_leaves_invalid_end_unvisited` が落ちる。false 確定後も `UndecidedReasons` を残すと `unread_followed_by_false` が落ちる。どちらも戻すと通る。

### 102.4 主張しないこと

- **CLI（text/JSON）への投影は残件である。** この節は Workspace 層で原因を失わずに保持するまでで、消費側の表示は別の作業である。
- PR #8618 は検収中であり、この節を書いた時点で**マージされていない**。CI の全 suite も未実施である。
- `#8412`・`#7157` の契約は変わらない。
- 追加6ケースの PASS は `internal/workspace` の実走であり、製品の `-record` 経路から理由が投影されることは、まだ確認していない。

## 103. 条件付き暦日入力（`if present`）を、既存の規則評価と実DBの規程例へ接続する（2026-12-13、実装・試験・実DB）

§99 で導出を扱ったが、**規則が読む入力そのものに「値があるときだけ読む」条件を付ける**形は扱っていなかった。`if present` を構文・意味モデル・World 検証・読取投影・既存の暦日評価へ接続し、規程例の取消日境界を実DBの両経路で確かめた。状態は「**実装・試験・実DB（PR #8617 で統合）**」。

### 103.1 正規形

`operator` kind のまま、名前付き割当てで条件を書く。

```
cutoff: sales.order_line.deadline_at if present
```

今回の対応は**一件の二暦日入力**に限る。条件と値の写像の二重指定（`or` との併用）・定数・行集合・他型は拒否する。新しい評価器も新しい Operator も作らず、既存の暦日評価（`tei.day.before` の選択済み実装）へ運ぶ。

### 103.2 三つの値の扱い

| 条件付き入力の状態 | 比較の扱い |
| --- | --- |
| 条件付き NULL（値が無い） | 比較実装を呼ばず、規則は成立する |
| 未取得（not-fetched） | 未決（比較しない） |
| 読取エラー | **隠さない**（未決へ丸めない） |

§99.2 と同じ区別である。「値が無い」と「読めなかった」を混ぜると、条件付きの意味が変わる。

### 103.3 既存の意味を変えない

- 通常の比較（条件なき比較）
- `absent as` と `or` による欠損の写像
- 旧 `not-after` の意味

これらは変えない。規則の冗長性署名は**条件の有無を区別**し、既存の指定なし署名は維持する。`RuleDirectReads` に条件を投影するが、**実読取・権限の根拠にはしない**（宣言の投影と、実際に読むことの根拠を混同しない）。

### 103.4 生成標的の非対応境界

Go 生成と C 生成は、条件付き入力を持つ規則を**未対応として拒否する**（`UNSUPPORTED_KIND` 診断、生成ファイル0）。黙って条件を落として生成しない。

### 103.5 独立Expectedと実走

| 確かめたこと | 結果 |
| --- | --- |
| 選択済み `tei.day.before` に対する暦日3値×（NULL・未取得）の **25組** | `TestConditionalStrictDayComparison` **25サブテスト PASS**（手元 worktree `ad2ebf3793`） |
| 既存の暦日比較の読取り状態保持（before/equal/after/最後の暦日/null 主/null 境界/未読 主/未読 境界） | `TestSelectedStrictDayComparisonPreservesReadingStates` **8ケース PASS** |
| 構文から読取投影への条件の保持 | `TestNamedConditionalInputSurvivesConversion` **PASS** |
| World 検証の拒否（定数・写像との両立） | `TestConditionalDateInputWorldValidation` **2ケース PASS** |
| 演算子入力割当ての診断（未対応の数値署名・未割当て・主体が供給する入力への割当て） | `TestSemanticOperatorInputAssignmentCodesAreProduced` **4ケース PASS** |
| **実PostgreSQLの規程例**（使い捨てDB `tei_regulation_governance_e2e`、ローカル17.12） | `TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI` **PASS 12.11s**（`EXC-ACTIVE` 3日・`EXC-REVOKED` 3日・`EXC-REVOKE-EARLY` 1日） |
| 既存の回帰 | `internal/semantic/...`・`internal/syntax/...`・`internal/validation/...`・`internal/workspace` **全 PASS** |

取消日の**前日・当日・翌日**が、規程例の承認事実の導出として両経路で通ることを確かめた（当日から不成立、明示NULLは条件付き規則成立、未取得は未決）。

### 103.6 この節で見つけた隙間

**Go/C 生成の「条件付き入力は未対応」という拒否は、独立試験で固定した**（2026-12-13）。`TestGoGenerationRefusesAConditionalInput` と `TestCGenerationRefusesAConditionalInput` が、条件付き入力を含む規則を Emit へ渡すと `UNSUPPORTED_KIND`（C は `cemit/UNSUPPORTED_KIND`）の診断が出て生成物が0になることを固定する。**試験の試験**：拒否の分岐を一時的に外すと、goemit は `NAME_INVALID`、cemit は `UNSUPPORTED_TYPE` に変わり両試験が落ちる。戻すと通る。§103 を書いた時点では固定が無かった（当時の実測で `UNSUPPORTED_KIND` と生成ファイル0を確認しつつ、分岐を外しても試験は落ちなかった）。

### 103.7 主張しないこと

- `is before` の糖衣、他型・行集合への拡張、Go/C 生成の対応は未完了である。
- role 解決の一般形は確かめていない（要求 role が一致する fixture での検証である）。
- 実PostgreSQLは手元のローカル環境（使い捨てDB）の実走で、CI の `regulation-governance` suite の結果はこの節を書いた時点で未確認である。
- 生成標的の非対応境界は**実装され、独立試験で固定された**（§103.6 の追記）。

## 104. 一枚の記録の答えを、業務の関係者へ渡せるページにする（2026-12-13、実装・試験・実測）

§13.5 の表は「なぜその行か」を `-format json` の `reasons` に、「関係者へ渡せる形」を `tei decisions -format markdown` に置いていた。**この二つは別のものを指していた。** 前者は一枚の記録の答えの根拠、後者は決定表そのもののページであり、**一枚の記録の答えを、根拠つきで、業務の関係者へ渡せる形が無かった**。`tei decide` の `-format` は `text` と `json` だけだった。本節はそこへ `markdown` を足す。

### 104.1 足した形

`tei decide` に `-format markdown` を足した。同じ一つの推論（`ApplyOrderedDecision` の戻り）から、text・json・markdown の三つを作る。**答えの意味は三つのうちの一つに書かない**：`makeDecisionReport` が一度だけ `decisionReport` を組み、json と markdown はその同じ記録を描く。先行判定の記録も同様に `makeDecisionPredecessor` が一度だけ組む。

| 変更 | 内容 |
| --- | --- |
| `cmd/tei/cli_decide.go` | `-format` の許容集合へ `markdown` を足し、`makeDecisionReport`・`makeDecisionPredecessor` を切り出した。`-records` と `markdown` の同時指定は §104 の時点では `INVALID_ARGUMENT`・終了コード2で拒否した（一枚のページは一枚の記録の答えである）。**この拒否は §109 が記録の集まりのページを実装して解除した** |
| `cmd/tei/cli_decide_markdown.go`（新規） | ページを描く。判定・根拠・先行判定・非主張の四つの節 |
| `internal/workspace/decision_report.go` | 表のページと答えのページが**同じ見出しと語彙**を使うよう `DecisionReportHeader` を切り出した。`MarkdownReportText`・`MarkdownReportCode` を公開した |

**語彙を二度書きしない。** 見出しの `# <operator>`・`定義`・`一致方針`（`unique`／`first` を読み手の言葉で説明する既存の文言）は、表のページと答えのページで同じ関数から出る。`markdown` 形の `first` の試験は、この文言が答えのページにも出ることを確かめる（`TestDecideMarkdownOutcomes/first`）。

### 104.2 測った出力

§13.1 の作業領域（`tei validate` が `ok`）で、実物の `tei` を走らせた出力である。

```
$ tei decide -workspace <workspace> -operator sales.band -values purchase_amount=5000 -format markdown
# sales.band

- 定義: `semantic/band.tei.md`
- 一致方針: `unique`（一つの記録に当たる行はちょうど一つ。二つ当たれば競合として報告する）

## この記録の判定

- 結果: 一致（`matched`）
- 答えた行: 1
- 答え: `"small"`

## 読む値

| 行 | この行が当たるか | 入力 | 表の条件 | 記録の値 | 条件が成り立つか |
| --- | --- | --- | --- | --- | --- |
| 1 | はい | purchase\_amount | \[0, 10000) | 5000 | はい |
| 2 | いいえ | purchase\_amount | \[10000, +inf) | 5000 | いいえ |

## この判定の範囲

- the answer is a judgement, not permission to execute (isApproval=false)
- approval authority, signature and host authorization belong to their owners
- a record the inference could not read stays undecided; undecided is not no-obligation
```

同じ記録の text は `sales.band	row 1	answer "small"`、json の `result` は `"outcome":"matched"`・`"row":1`・`"answer":"\"small\""` である。**三つの形は同じ行と同じ答えを述べる**（この一致は試験でも固定した）。

判定できなかったときは、原因ごとに別の行になる（`-values purchase_amount=null` の実測）。

```
## この記録の判定

- 結果: この記録では判定できません（`undecided`）。
- 記録に値がない入力（no value）: purchase\_amount
```

`## この判定の範囲` は json の `authorityLimits` と同じ一覧をそのまま出す。**日本語のページに英語のまま出るのは、同じ一つの非主張を二か所に書き分けないためである。** 文言を訳して別の一覧を持つと、二つの正本ができる。

### 104.3 独立Expected

`cmd/tei/cli_decide_markdown_test.go`（新規）が、text・json・markdown を同じ `runDecideCommandLine` で走らせ、期待は表と例から先に手で決めた。

| 場合 | 独立Expected |
| --- | --- |
| 境界 | `member_class=standard,purchase_amount=10000` → 行2・答え`5` |
| 境界の内側 | `…,purchase_amount=9999` → 行1・答え`0` |
| 当たらない | `member_class=gold,purchase_amount=5000` → `no-match`、当たった行も答えも無い |
| 競合 | `unique` の表に `"standard" | 0 .. | 99` を足す → `conflict`、当たった行 `1, 4`、答えを選ばない |
| 順序が優先（`first`） | 同じ表の `unique` を `first` に変える → 行1・答え`0`、`一致方針` に順序の文言が出る |
| 未取得 | `member_class=standard` のみ → `undecided`、`not read: purchase_amount` |
| 明示NULL | `…,purchase_amount=null` → `undecided`、`no value: purchase_amount` |
| 両方 | `purchase_amount=null` のみ → `undecided`、`not read: member_class` と `no value: purchase_amount` が別の行で出る |
| 規程例の記録 | `examples/regulation-governance` の `EXC-EXPIRED` 相当を `-record` で与える（評価日`2026-07-01`、承認`2026-03-15`、要求者と承認者が異なる、取消日は取得済みで空、`exception_scope_matches=true`） → **行3・答え`"control-required"`**。表の三行目（期間外）が義務を残す行であり、`(true, false, true)` がその行に当たることは表から読める |
| 先行判定 | `sales.final_rate` に `-feed sales.rate=band` → 見出しは一つ、先行の行1が`1`と答え`band`へ渡し、対象の行1が`10`と答える |

**試験の試験**：未決の二つのラベル（`not read` と `no value`）を入れ替えると `TestDecideMarkdownOutcomes/unread`・`/missing`・`/both` が落ち、戻すと通る（実測）。競合の先頭行を勝ち行として描くと `TestDecideMarkdownOutcomes/conflict` が落ちる（実測）。

### 104.4 主張しないこと

- **ページは、返した答えと、その根拠として返した条件を示す。** 実行の許可・署名・Hostの認可・Ownerの意味受理は示さない（`## この判定の範囲` が同じ一覧を述べるだけである）。
- **表全体が評価されたことを示さない。** 描くのは返ってきた `reasons` だけであり、短絡して評価しなかった行は根拠の節に出ない。
- **DBの全行を覆ったことを示さない。** 一枚の記録のページである。
- 未取得と明示NULLの区別は**表の入力についての区別**である。導出（`derives`）の未決理由と実際に評価した規則の一覧は、draft PR #8618 が扱っており、本節を書いた時点で**mainに入っていない**。その理由をこのページへ投影することは本節の範囲外である。
- `-records`（記録の集まり）の markdown 形は §104 の時点では実装していなかった（引数として拒否するだけ）。**§109 が実装した**：集まりのページは件数の要約と記録ごとの一行を持つ。

## 105. 決定表の読み取り専用投影を局所の目撃口から取得できるようにし、拒否を「空」と区別する（2026-12-13、実装・試験）

`internal/studiohost/decisions.go` の投影は、実装され単体試験も持っていたが、**どの製品入口からも届いていなかった**（`cmd/tei-studio/host_generated.go` にも `StudioBridge` にも無い）。§104 の残件は「Studioの画面への描画とセルの局所Patchが未接続」だったが、その手前に**読める入口そのものが無かった**。本節は、既存の局所・loopback限定・bearerトークンの読取専用HTTP目撃口から取得できるようにする。

### 105.1 静かな失敗を先に直した

変更前は、許可外のWorkspaceでも読み込み失敗でも `DecisionProjectionDocument{}` を返していた。**空の文書は「このWorkspaceは決定表を述べていない」と読める。** 見えないだけの状態を「無い」と答えるのは、業務の関係者に誤った結論を与える。そこで戻り値を `DecisionProjectionResponse{OK, Value, Failure}` にし、既存の `Failure` 型をそのまま使う。

| 状態 | 返り値 |
| --- | --- |
| 許可済み・読み込み成功 | `OK:true`、`Value` に文書（表が0枚でも空配列とグラフを返す） |
| 許可外のWorkspace（未登録・未知ID） | `OK:false`、`WORKSPACE_NOT_ALLOWED` |
| 登録Rootの同一性が変わった | `OK:false`、`WORKSPACE_ROOT_CHANGED` |
| 読み込み失敗 | `OK:false`、`WORKSPACE_LOAD_FAILED`（stage `load`） |

許可の判定もメッセージも、既存の `h.workspace(id)` と `technicalFailureAt` を再利用する。**HTTP側で同じ検査を二度しない。**

### 105.2 目撃口の契約

新しい経路も新しい聴衆も作らない。既存の `/tei/read-only/v0/inspect` に、問い合わせの形で二つの投影を載せる。

| 問い合わせ | 投影 |
| --- | --- |
| `?workspace=<id>&projection=decisions` | 決定表の文書（`ok`/`value`） |
| `?workspace=<id>&kind=<kind>&subject=<id>` | 既存のSubject Inspect（変更なし） |

- `workspace` はちょうど一度・空でないことを要求する。**`workspace` 単独の要求は400**（既存のSubject要求と取り違えて黙ってdecisionsを選ばない）。
- キーの数が形と一致しない場合（余分・重複・混在・未知の`projection`）も400。`url.ParseQuery` で解析し、解析の誤りも400にする。
- 順序は既存のまま: 経路で404 → メソッドで405（`Allow: GET`）→ `Origin` があれば403 → 資格情報で401。
- 許可外は403で、**`value` を出さない**。メッセージは `inspection rejected` に伏せる（局所絶対パスやProvider文言を新しい聴衆へ漏らさない既存の扱いを共有する）。
- `Cache-Control: no-store`・`X-Content-Type-Options: nosniff`・`Vary: Authorization` は、成功・失敗のどちらでも付く。

### 105.3 独立Expected

`cmd/tei-studio/inspection_http_test.go` の `TestInspectionHTTPDecisions` と、`internal/studiohost/decisions_test.go` の失敗系。期待は `examples/decision-table` の**書かれた表から**先に決めた（実装から採らない）。

| 場合 | 独立Expected |
| --- | --- |
| 表がある | 演算子 `sales.shipping_band`、定義 `semantic/sales/shipping-band.tei.md`、一致方針 `unique`、入力 `purchase_amount: number`、行1 `0 ..< 10000`→`500`、行2 `10000 ..< 50000`→`300`、行3 `50000 ..`→`0`、ページの見出し `# sales.shipping_band`、グラフの辺 `d0 --> i0` |
| 表が無い | 200、`"decisions":[]`、グラフは空の図（`flowchart LR`）。**空でも成功である** |
| 許可外 | 未知IDも未登録も同じ403 `WORKSPACE_NOT_ALLOWED`、`value` キー無し、`inspection rejected` |
| Root差し替え | `WORKSPACE_ROOT_CHANGED` |
| 読み込み失敗 | `WORKSPACE_LOAD_FAILED` |
| 形の誤り | `workspace` 単独・空・重複・余分・混在・未知のselector・不正なエスケープはすべて400 |
| 資格・由来・メソッド | token無し・誤りは401、`Origin` 非空は403、`POST` は405（`Allow: GET`）、未知経路は404 |
| 転送の等価 | HTTP文書と `host.InspectDecisions` の直接呼出しが深い比較で一致する |

### 105.4 試験の試験

拒否を「空の成功」に書き換えると、`TestStudioDecisionProjectionRefusesAnUnknownWorkspace`・`TestStudioDecisionProjectionFailures/root_replaced`・`TestInspectionHTTPDecisions/unlisted` が落ち、**許可済みの空（`empty`）は通り続ける**（実測）。戻すと全部通る。

### 105.5 主張しないこと

- 目撃口は**局所のPoC境界**であり、本番の識別・認可ではない（`cmd/tei-studio/inspection_http.go` の注記のとおり）。
- 外部公開・CORS・ブラウザセッションは無い。`Origin` が非空なら拒否する。
- 返る文書は**宣言された表とその指摘**である。**ある記録の答えではない**（答えは §104 の `decide` 経路）。
- **Wails画面への描画、セルの局所Patch、生成Web画面は未接続のまま**である。本節はJSONを読める入口を一つ開いただけである。
- 表が正しいこと、実DBの行を覆ったこと、Ownerが意味を受理したことは示さない。

## 106. 業務ガイドの節番号を一意にし、番号の重複を検査で固定する（2026-12-13、実装・試験）

業務専門家は番号で節を引く（「§13.7 に書いてある」）。**同じ番号が二つの節に付いていると、その引用はどちらを指すのか決まらない。** ガイドは `### 13.7` を二つ持っていた（「事実の導出を宣言する」と「順序つきの決定を試す」）。さらに §13.6 は「記録の日付・承認・範囲から事実を導く宣言は**まだ無く**」と述べており、直後の §13.7（と §99）が同じ宣言を実装済みとして説明していた。**同じ文書が、一つの機能について二つの反対のことを言っていた。**

### 106.1 実測した欠陥

| 欠陥 | 実測 |
| --- | --- |
| 番号の重複 | `docs/decision-table-authoring.md` の 495 行目と 518 行目が、どちらも `### 13.7` |
| 記述の矛盾 | §13.6 の「宣言はまだ無く」に対し、§13.7 が `derives` を実装済みとして説明し、同節が `tei decide -record` の実装（#8141・PR #8206）を名指す |
| 検査の不在 | 番号付き小見出しの重複を検出する検査が無く、既存の plan-check はこの欠陥を通していた |

### 106.2 直したこと

- 二つ目の `### 13.7` を **13.8** にし、後続を 13.9・13.10・13.11 へ振り直した。`§13.8`〜`§13.10` を指す外部参照は無いことを `git grep` で確認した（`§13.6`・`§13.7` を指す参照は番号が変わらないため、そのまま）。
- §13.6 の古い主張を、実装済みの事実と残件へ置き換えた。導出の宣言は §13.7 の `derives` として実装され、`tei decide -record` が記録から答える。**残件は「宣言が実際に評価した規則の範囲まで返すこと」**であり、#8141 が扱う。**このガイドの答えは、宣言された導出がどの規則まで評価したかを述べない**と明記した。
- 節番号を消すのではなく**一意にする**方向で直した。番号は読者が引く住所であり、番号を落とすと既存の引用が壊れる。

### 106.3 再発を防ぐ検査

`tools/repository-plan-check/duplicate_subsection_number_test.go` を足した。`### N.M`／`#### N.M.K` の形の番号付き小見出しを文書ごとに集め、同じ番号が二度現れる文書を名指しする。コードフェンス内の見出しは数えない（欠陥を引用している記録は見出しではない）。

**対象は `docs/` だけにした。** リポジトリ全体で測ると **42 件**が plan/ 配下の設計記録・研究記録・証跡に既存で並んでいた。それらは複数セッションが同時に編集する履歴の記録であり、この検査が判定できない内容で落ちることは、新しい欠陥を捕まえることではない。`docs/` は業務の読者が番号を住所として引く面なので、そこだけを対象にする。**対象を狭めた理由を測った数を伴って書き残した。**

### 106.4 独立Expectedの試験（対照）

| 対照 | 何を固定するか |
| --- | --- |
| 重複を報告する | `### 1.1` を二度書いた合成文書で、検査が 1 件を名指す。**見ていないだけで通らない**こと |
| 引用は数えない | コードフェンス内に重複を引用した文書は 0 件（欠陥の引用を欠陥と読まない） |
| 別番号・別深さは重複でない | `1.1`・`1.2`・`1.2.1` は 0 件 |
| 空走査の拒否 | 対象文書が 0 件なら「測るものが無い」で落ちる（空の walk が静かに通らない） |

**修正前の実測**：この検査は `docs/decision-table-authoring.md` の `13.7`（495 行目・518 行目）を名指して落ちた。**修正後**：`docs/` 全体で 0 件、plan-check の全 suite が通る。

### 106.5 主張しないこと

- この検査は**番号の重複だけ**を見る。節の内容が正しいこと、番号の順序が内容の順序と合うことは示さない。
- `plan/` の 42 件の重複は**直していない**。履歴の記録であり、この増分の範囲外である。
- §13.6 の記述は、**#8141 の残件が残っている**ことを述べている。#8141 が完了したわけではない。

## 107. 鎖の答えと業務ページの答えが、実DBの同じ行で一致する（2026-12-13、実DBで実測）

§100 は五段の鎖の答えを実DBの行で測った。§104 は答えを業務ページにする経路を、手で書いた記録で測った。**二つは一緒には測っていなかった。** `cmd/tei/decision_chain_page_pg_test.go` が、実DBの行の値を `decide -format markdown` へ渡し、そのページの判定を、同じ行について `tei view` が計算した判定と突き合わせる。

### 107.1 測る形

1. 使い捨てPostgreSQLに参照Workspaceの表を作り、Seedを入れ、五段の鎖（`rate`→`mid`→`upper`→`top`→`apex`）を宣言したWorkspaceで `view -format json` を走らせる。
2. 同じDBから `order_lines.quantity` を読む（値は行が持っているものが唯一の源で、試験が手で書いた値ではない）。
3. その値を `decide -operator sales.apex -values quantity=<読んだ値> -format markdown` に渡し、**ページの本文**を読む。
4. ページの判定語（`matched`／`undecided`）が、`view` が同じ行・同じ演算子について報告した判定と同じであることを要求する。

### 107.2 独立Expected

Seed（`testdata/destination-order-change/seed.sql`）と鎖の表から先に決めた。表の `after ... takes` が前段の答えを次の入力へ渡すので、値の経路は表から読める。

| 行 | DBの数量 | 期待（表とSeedから） |
| --- | --- | --- |
| 1 | 2 | `rate` は `0..<4` に当たり `1` → `mid` `10` → `upper` `100` → `top` `1000` → **`apex` 行1・答え`10000`**（`matched`） |
| 3 | 5 | `rate` の行は `0..<4` だけなので **`no-match`** → `band` が読めないまま → `mid` 以上は `undecided`。ページは「判定できません」と「読み取っていない入力（not read）: band」を述べ、**答えた行と答えを出さない** |
| 3（NULL後） | なし | `rate` は**値がない**（`no value`）で未決 → `apex` は `undecided`。ページは「記録に値がない入力（no value）: quantity」と「not read: band」を**別の行**で述べる |

**ページの本文に対して検査する**（構造体へ戻して読み直すのではなく、読者が読む文字を検査する）。ページはこの試験の対象そのものである。

### 107.3 試験の試験

- ページの判定語を `view` の判定と比べるので、どちらか一方が変われば落ちる。
- `- 答えた行:`・`- 答え:` を**未決のページに出さない**ことを要求する（未決なのに勝ち行を出す退化を捕まえる）。
- NULL の前後で `view` を取り直す。**DBの値が変わったのに `view` の判定を取り直さない**試験は、古い判定と新しいページを比べて通り得るので、取り直す。
- ただし**この試験は手元で走らせていない**（下記）。

### 107.4 実走の場所と、測った結果

- **手元にはDSNが無い。** ローカルのPostgreSQLは`scram-sha-256`で認証を要求し、この作業環境には資格情報が無い。したがって実DBの実走は**CI（`.github/workflows/tei-browse-read-postgres-ci.yml`の使い捨てPostgreSQL）**で行う。試験はDSNが無ければ自分をSKIPし、SKIPは合格ではない。
- **CIで実走した（2026-12-13、run 49080301371）。** `--- PASS: TestTheChainPageStatesWhatTheRealRowsDecide (0.08s)`、サブテスト `line_1`・`line_3` とも PASS。手で書いた Expected（行1 `matched` 行1 答え`10000`、行3 `undecided` で「not read: band」、NULL 後に「no value: quantity」）が、実DBの行と `view` の判定と一致した。**手元の実走は無い**（DSNの資格情報が無いため）。
- ページが鎖の**全段**を列挙することは示さない。ページの `## 先に行った判定` は直接の前段（`sales.top`）を述べ、その前段が答えなかったことを述べる。**鎖の途中の各段の理由まで並べることは、この増分の範囲外**である。
- ページの判定と `view` の判定の一致は、**この2行と NULL の1行**で測る。鎖の全行・全演算子の一致は示さない。

### 107.5 主張しないこと

- この一致は、表の意味が正しいことや、実DBの全行を覆ったことを示さない。
- `view` と `decide` が同じ評価器を共有していること（§97）の証明ではなく、**同じ行について二つの経路が同じ判定を述べたこと**の測定である。
- ローカル実走は行っていない。測ったのはCIの使い捨てPostgreSQL一回であり、**再実行で常に同じ**であることは別の主張である。

## 108. 導出した入力を、業務ページに宣言された規則と値で載せる（2026-12-13、実装・試験・実測）

§104 のページは、答え・根拠（行ごとの条件）・先行判定・非主張を出す。しかし `-record` で導出した入力については、**その値が導出から来たことすら述べていなかった**。§13.10 の記録で実測すると、ページは `exception_granted` を「記録の値 `true`」として行の条件に並べるだけで、**`-values` で渡したのか規則から導いたのかを読者は区別できない**。§13.6 は「このページの答えは、宣言された導出がどの規則まで評価したかを述べません」と述べていたが、そもそも*宣言された規則*も述べていなかった。本節はそこを埋める。

### 108.1 足した形

| 変更 | 内容 |
| --- | --- |
| `cmd/tei/cli_decide.go` | `decisionReport` に `Derived []decisionDerivedReport`（`input`・`rules`・`value`・`undecided`）を足した。`makeDecisionReport` が `workspace.DerivedInput` から一度だけ組み、JSON とページはその同じ記録を描く |
| `cmd/tei/cli_decide_markdown.go` | `## 導出した入力` の節を、`読む値` の**前**に置いた。宣言された規則を mark の書いた順で並べ、導出の値または未決の理由を述べる |
| `internal/workspace/derive.go` | `DerivedInput.Rules` のコメントを実体に合わせた。**宣言された参照**であり、短絡で読まれなかった規則も含み得る。評価済みの一覧は #8141 の残件である |

**語彙を二度書きしない。** 規則名・入力名は既存の `MarkdownReportCode`、理由文は `MarkdownReportText` を通す。節の位置は「その値がどこから来たか」を「行の条件」より先に読ませるためで、`読む値` の後ろに置くと読者は値の出所を後から知ることになる。

### 108.2 測った出力

`examples/regulation-governance` の §13.10 の記録（承認 2026-03-15、期間 2026-04-01..06-30、評価 2026-05-01、取消日は取得済みで空）で、実物の `tei` を走らせた出力。

```
## 導出した入力

この表の mark が導出を宣言した入力です。規則は mark に書いた順で、値はその導出が決めた値です。

- `exception_granted` の宣言された規則: `governance.exception.approved_on_is_stated`、…（7規則）…
- `exception_granted` の導出の値: `true`
- `exception_in_period` の宣言された規則: `governance.exception.valid_from_not_after_evaluated_on`、`governance.exception.evaluated_on_not_after_valid_to`
- `exception_in_period` の導出の値: `true`
```

取消日を書かない記録では、値の代わりに理由が出る（実測）。

```
- `exception_granted` の導出: 判定できない（rule governance.exception.evaluated\_before\_revocation is undecided）
```

`-record` を付けない `-values` の答えにはこの節は出ない（導出をしていないため）。

### 108.3 独立Expected

`cmd/tei/cli_decide_derived_test.go`（新規）。期待は例の mark と記録から先に決めた。

| 試験 | 独立Expected |
| --- | --- |
| 宣言の表示 | `exception_granted` の規則が mark の**書いた順で7つ**、`exception_in_period` が**2つ**。値は `true` と `false`（評価日 2026-07-01 が `valid_to` を超える記録）。ページは「評価した規則」とは呼ばない |
| 二形式の一致 | JSON の `result.derived` が **2件・mark の宣言順**で、規則列と値がページと同じ |
| 未決の表示 | 取消日を欠いた記録で `exception_granted` が「判定できない（rule … evaluated_before_revocation is undecided）」、`exception_in_period` は `false`。**未決なのに値を出さない** |
| 節を出さない | `-values` のみの答えに `## 導出した入力` が無い |

### 108.4 試験の試験

三つ壊して、名指しの試験が落ちることを実測した。

| 壊したところ | 落ちた試験 |
| --- | --- |
| 規則を逆順に描く | `TestThePageStatesTheDeclaredDerivation`（書いた順を固定している） |
| 未決の理由を落とす | `TestThePageStatesAnUndecidedDerivation`（理由の文を固定している） |
| 節ごと消す | `TestThePageStatesTheDeclaredDerivation` |

戻すと4試験とも通る。`go test ./internal/workspace` と `go test ./cmd/tei -run 'TestDecide|TestDecisionsMarkdown'` も通る。

### 108.5 主張しないこと

- ページが並べるのは**宣言された規則**である。短絡した規則は宣言されていても読まれないことがあり、**評価した規則の全量ではない**（#8141 の残件）。
- 未決の理由は「どの規則で判定が止まったか」を述べる。**評価済みの集合を述べるものではない**。
- `-records`（記録の集まり）の経路は導出しないため、この節の対象外である。
- draft PR #8618 が main に入れば、評価済み規則の一覧を同じ節へ足せる。**この節を書いた時点で #8618 は draft のままで、評価済みの一覧は載せていない。**
- 導出の値が正しいことは、規則の意味が正しいことや Owner の受理を示さない（§13.6 の非主張と同じ）。

## 109. 記録の集まりを、一枚のページで検収できるようにする（2026-12-13、実装・試験・実測）

`tei decide -records` は text と json を出していたが、**markdown は §104 が明示的に拒否していた**（`-records` と `-format markdown` の同時指定は `INVALID_ARGUMENT`・終了コード2）。json は件数と記録ごとの判定を持ち、text はタブ区切りの行を持つが、**「この集まりのどこが一致し、どこが判定できず、なぜか」を業務の関係者が一枚で読める形は無かった**。本節はその拒否を外し、集まりのページを足す。

### 109.1 足した形

| 変更 | 内容 |
| --- | --- |
| `cmd/tei/cli_decide.go` | `-records` と `markdown` の同時拒否を外し、`runDecideRecordsCommand` の markdown 分岐を足した |
| `cmd/tei/cli_decide_records_markdown.go`（新規） | 集まりのページを描く。見出しは**表のページ・単一記録のページと同じ** `DecisionReportHeader` を使う |
| ページの内容 | `## この記録の集まり` に**件数の要約**（一致・当たらない・競合・判定できない）と、**記録ごとの一行**（記録番号・判定・行・答え・補足）。`## この判定の範囲` は単一記録のページと同じ非主張の一覧 |

**語彙を二度書きしない。** 判定の語（`matched`／`no-match`／`conflict`／`undecided`）、未決の二つの原因（`not read`／`no value`）、競合の行番号は、単一記録のページと同じ関数・同じ語を使う。件数は `DecisionOrderedBatch.Counts` が返す値をそのまま出し、json と markdown で数え直さない。

### 109.2 測った出力

`examples/decision-table`（`sales.shipping_band`）に3件を当てた実測。

```
## この記録の集まり

3 件を当てました。一致 3 件、当たらない 0 件、競合 0 件、判定できない 0 件。

| 記録 | 判定 | 行 | 答え | 補足 |
| --- | --- | --- | --- | --- |
| #0 | 一致（`matched`） | 1 | `500` | |
| #1 | 一致（`matched`） | 2 | `300` | |
| #2 | 一致（`matched`） | 3 | `0` | |
```

未決・当たらない・競合の行（試験の表で実測）。

```
| #2 | 当たらない（`no-match`） | | | この記録に当たる行はありません |
| #3 | 判定できない（`undecided`） | | | 読み取っていない入力（not read）: purchase\_amount |
| #4 | 判定できない（`undecided`） | | | 記録に値がない入力（no value）: purchase\_amount |
| #5 | 競合（`conflict`） | | | 当たった行: 1, 2 |
```

### 109.3 独立Expected

`cmd/tei/cli_decide_records_markdown_test.go`（新規）。期待は既存の試験用の表（`decideTable`）と、試験が書く記録から先に決めた。

| 試験 | 独立Expected |
| --- | --- |
| 混在の集まり | 5件（一致2・当たらない1・未決2）。行は `#0` 一致行1答え`0`、`#1` 一致行2答え`5`、`#2` 当たらない、`#3` not read、`#4` no value。**記録ごとに一行**であること |
| 競合 | 行が重なる表で1件 → 「競合 1 件」と「当たった行: 1, 2」 |
| 三形式の一致 | 同じ3件（一致1・当たらない1・未決1）で、json の件数とページの件数が同じ。記録ごとの判定語・行・答えもページと json で同じ |

**試験の試験**：記録番号の `#` を落とすと混在の試験が落ち、未決の理由を空にすると混在の試験が落ち、競合の行番号を落とすと競合の試験が落ちる（実測）。戻すと3試験とも通る。

### 109.4 主張しないこと

- 集まりのページは**記録ごとの先行判定（`after` の前段の内訳）を出さない**。それは json 形にある。ページが述べるのは「どの記録が答えられたか、答えられなかったか」である。
- `-records` の経路は**導出（`derives`）をしない**。§108 の「導出した入力」の節はこのページには出ない。
- 件数は `Counts` の写しであり、**ページが数え直した数ではない**（数え直すと二つの正本ができる）。
- 記録の値の真正性・最新性・網羅性は、このページも示さない（§13.6 の非主張と同じ）。
- ローカル実走は手元で行った（`examples/decision-table` と試験用の表）。**実DBの行からの集まりは測っていない**（`-records` は記録を呼出し側から受け取る経路である）。

## 110. 表のページにも導出を書き、宣言と評価の境界を試験で固定する（2026-12-14、実装・試験・実測）

§108 は単一記録のページに「導出した入力」を載せた。しかし**決定表そのもののページ（`tei decisions -format markdown`、ガイド §13.4）は 読む値・判定表・検査結果 の三節だけで、どの入力が `derives` で導出されるのかを述べていなかった**。`internal/workspace/decision_report.go` に導出を描く節は無く、`grep` で確認できる。表のページの読者は、入力が呼出し側から来るのか規則から来るのかを区別できなかった。本節はそこを埋め、あわせて「宣言された規則」と「評価した規則」の境界を試験で固定する。

### 110.1 足した形

`internal/workspace/decision_report.go` の `RenderDecisionReport` に `## 導出する入力` の節を、`読む値` の後・`判定表` の前に足した。導出される入力ごとに、mark が宣言した規則を書いた順で並べる。

**値は出さない。** 表のページは記録を持たないので、導出の値は決められない。ページはその旨を述べ、値は `tei decide` の答えのページ（§108）にあると示す。導出の無い表では節自体を出さない（空の節は「宣言がある」と誤読させる）。

語彙は §108 と同じ「宣言された規則」を使う。二つのページで「宣言」の書き方が食い違わないよう、規則名は `MarkdownReportCode` を通す。

### 110.2 測った出力

`examples/regulation-governance` の `governance.exception_coverage` で実物の `tei` を走らせた出力。

```
## 導出する入力

この表の mark が規則から導出すると宣言した入力です。規則は mark に書いた順です。値は記録ごとに決まるので、このページには出ません（`tei decide` の答えのページに出ます）。

- `exception_granted` の宣言された規則: `governance.exception.approved_on_is_stated`、…（7規則）…
- `exception_in_period` の宣言された規則: `governance.exception.valid_from_not_after_evaluated_on`、`governance.exception.evaluated_on_not_after_valid_to`
```

`examples/decision-table`（導出の無い表）のページは `## 読む値`・`## 判定表`・`## 検査結果` の三節のままで、この節は出ない（実測）。

### 110.3 独立Expected

| 試験 | 独立Expected |
| --- | --- |
| 表のページの導出節 | 節は `読む値` の後・`判定表` の前。`exception_granted` の7規則と `exception_in_period` の2規則が**書いた順**。**値の行と「判定できない」の行は無い**（記録を持たない） |
| 導出の無い表 | `examples/decision-table` のページに節が無い |
| Rules は宣言された完全な一覧（`internal/workspace`） | `approved_on` を空にした記録で最初の規則が不成立になる（値は `false`）が、`Rules` は**7規則すべてをmark の順で**返す。`Undecided` は空（決まった false は未決ではない） |

### 110.4 試験の試験

| 壊したところ | 落ちた試験 |
| --- | --- |
| 表のページで規則を逆順に描く | `TestTheTablePageStatesTheDeclaredDerivation` |
| 表のページから節を消す | `TestTheTablePageStatesTheDeclaredDerivation` |
| `Rules` を「評価した規則だけ」に変える（`DeriveInputs` が評価の都度ためる） | `TestTheDerivedRulesAreTheDeclaredOnesEvenWhenTheConjunctionStops` |

戻すと全試験が通る。3つ目の壊し方が要点で、**`Rules` の意味が評価済みへ滑ると、両ページは「宣言された規則」と述べたまま部分一覧を出す**。この試験がその滑りを止める。

### 110.5 主張しないこと

- 表のページが並べるのは**宣言された規則**であり、**評価した規則の全量ではない**。短絡した規則は宣言されていても読まれない（#8141 の残件）。
- 表のページは**値を持たない**。記録を当てたときの値は `tei decide` の答えのページにある（§108）。
- この境界の固定は、評価済みの一覧を返すことではない。draft PR #8618 が main に入るまで、評価済みの一覧はどこにも出していない。
- 決定表の意味が正しいこと、実DBの行を覆ったことは示さない。

## 111. 実DBの行からも、宣言した規則で入力を導く（2026-12-27、実装・実DBで実測）

`tei decide -record` は `derives` を使い、`tei view -environment` は使わなかった。そのため実DBの行に当てるには、同じ判断をContract QueryのSQLにもう一度書く必要があった（#9496 で実測、#8141）。`view` も、読んだ行から同じ導出をするようにした。

**2026-12-27にOwnerが採用した。** #8141 の2026-12-10の判断は、`derives` の用途を「DBなしで記録を評価する」に限っていた。この採用で、実DBから読んだ行にも使うように広げた。`derives` がSQLの条件をすべて表すという意味ではない。2026-12-16の判断は、一つの入力に出所を重ねず、暗黙の優先・fallbackを設けないとした（対象は `derives` と前段の答え）。

### 111.1 決めたこと

- 導出は §99.2 の `DeriveInputs` と同じ処理で、読み元だけを記録ファイルから行へ替える（`DeriveInputsFrom`）。新しい評価器は作らない。
- 出所は、Queryが返す列で決まる。値や行の数では変わらない。結果の対応づけ（`MapColumns`）は、宣言した列が一つでも無い読取りを断るので、行によって列の有無が違うことはない。行が0件のときは、`derives` のある入力の出所を書かない。
- 規則が読む項目をSQLがすべて返していれば、規則から導く。入力と同じ名前の項目もSQLが返していれば、二つの値を比べ、食い違う行は未決にする。
- SQLの値は、規則の代わりにしない。規則が読む項目をSQLが返していなければ、入力は未決にする（2026-12-29、111.2の順2）。
- 規則が別のDataや関係の全行を読むときは導けない。同じ名前の項目がある入力は未決にし、別のDataか全行かと規則の名前を理由に書く。同じ名前の項目が無い入力は、これまでどおり決定を当てない（行のDataと無関係な表を当て始めないため）。
- 前段の答えを受ける入力は、前段の答えを使い、導かなかった理由を示す。
- JSONは、入力の出所を `decisionTables[].inputs[].derivedFrom` に、導かなかった理由を `derivationNotUsed` に、行ごとの値と決まらなかった理由を `decisionPerRow` の `derived` に示す。HTMLも同じことを示す。

### 111.2 比べた案

| 案 | 内容 | 採否 |
| --- | --- | --- |
| 規則を常に優先する | 両方が読めれば規則の値だけを使う | 採らない。`examples/regulation-governance` のSQLは、規則に無い「承認者の役割」も見る。SQLに `evaluated_on` を1列足すだけで、この条件が黙って外れる（下の実測） |
| 規則で導けなければ必ず未決にする | SQLの値を一切使わない | 2026-12-29に採った（下の順2）。先にサンプルを直した（下の順1） |
| 食い違いは未決、導かないときは理由を示す | 上の「決めたこと」 | 順2までの段階として採った。食い違いを未決にする扱いは残る |

規程サンプルの例外14件を、使い捨てのPostgreSQL 16で読んで比べた（2026-12-27）。数は、今の答えから変わった件数である。

| 案 | 今のSQL | SQLに `evaluated_on` を足す |
| --- | --- | --- |
| 規則を常に優先する | 0件 | 1件：`EXC-ROLE`（承認者の役割が違う）が `control-required` から **`exception-covers`** になる |
| 規則で導けなければ必ず未決にする | 13件が未決になる（残る1件は元から未決） | 1件：`EXC-ROLE` が未決になる |
| 食い違いは未決、導かないときは理由を示す | 0件 | 1件：`EXC-ROLE` が未決になる |

二つ目の案は、SQLが `evaluated_on` を返せば `EXC-ROLE` のほかは今の答えを保つ。`EXC-ROLE` も決めるには、役割の条件をモデルに書く。

三つ目の案は、SQLの値で代えたことを示すが、代えること自体は残る。次の順で二つ目の案へ進む。

1. サンプルを直す（#8412、2026-12-28に実DBで確認）。SQLは `evaluated_on` と統制の要求roleを返し、承認と期間の真偽を計算しない。役割の条件は、決定表の別の入力ではなく、`exception_granted` を導く規則にした。#8412 の2026-12-16の判断がこの形を決めており、決定表の列も増えない。`EXC-ROLE` を含む14件の答えは変わらない。
2. SQLの値で代えることをやめた（2026-12-29）。規則で導けない入力は未決にする。

### 111.3 主張しないこと

- 前段の決定の表に書いた `derives` は、後段を決めるときには使わない。`tei decide` と同じ制限である。
- 同じ入力に `derives` と `after … takes` を重ねた表の拒否（#8141）は、2026-12-16に決まっているが、まだ実装していない。それまで `view` は前段の答えを使い、導かなかった理由を示す。
- `tei decide -records` は導出をしない（§109）。
- 二つの値の比較は、読んだ行についてだけ行う。SQLと規則が同じ意味であることの証明ではない。

## 112. 真偽値の全組み合わせを、行と比べて証明する（2026-12-30、実装・試験）

真偽値だけを読む表は、全組み合わせを書いていても `DECISION_UNPROVED` を返していた。真偽値は二つの値しか取らないので、答えるべき記録の全体は宣言から分かる。#8025 の判断（2026-12-12）に従い、`AnalyzeDecisionTable` を拡張した。新しい解析器も診断コードも作っていない。

### 112.1 決めたこと

答えるべき範囲は、行が書いた組み合わせではなく、真偽値の入力 n 個の 2^n 通りである。行は、それを覆うかを調べられる側になる。

| 表の入力 | 報告すること |
| --- | --- |
| 真偽値だけ | 行の無い組み合わせを一つずつ `gap` で示す。すべてあれば何も出ない |
| 真偽値と文字 | 行に書いた文字の組ごとに、真偽値の組み合わせを同じように調べる。書かれていない文字については `unproved` を別に出す |
| 真偽値が7個以上 | 組み合わせを数え上げず、個数と上限を書いた `unproved` を出す。文字も読む表では、文字の `unproved` も別に出す |
| 文字だけ | これまでどおり `unproved` |
| 数値を含む | これまでどおり。真偽値の組み合わせは調べない |
| `any` を含む（数値なし） | これまでどおり `unproved`。同じ値を別の書き方で書けるので、書いた文字で行を分けられない |

- `unique` の重なりと二重の行は、これまでどおり `overlap`・`duplicate` で出る。二重の行は、欠けた組み合わせの代わりにならない。
- `first` でも範囲は同じである。行の順序は、欠けた組み合わせを埋めない。
- 上限は6個（64通り）にした。64通りは文字の組ごとの数で、文字も読む表の指摘の合計は、文字の組の数だけ増える。欠けた組み合わせごとに指摘が一つ出るので、これより多いと一度に読み切れない。真偽値が7個以上の実例が出たら見直す。
- 欠けた組み合わせの記録を推論に渡すと `no-match` になる。値が空、または読んでいないこと（`undecided`）は別の答えで、この範囲に含めない。

### 112.2 確かめたこと

- `internal/workspace/decision_truth_test.go`：手で書いた期待と比べる。全組み合わせ、行と列の並べ替え、一つと複数の欠け、`first`、二重の行、文字との混在、数値・`any` を含む表、6個と7個の境界。
- `examples/regulation-governance`：`DECISION_UNPROVED` は3件から、文字を読む `governance.change_reverify` の1件になった。

### 112.3 主張しないこと

- 組み合わせがそろっていることは、答えが業務として正しいことの証明ではない。
- 業務で起こらない組み合わせも `gap` になる。起こらないことを表に書く方法は、まだ無い。
- 数値と真偽値の両方を読む表の、真偽値の組み合わせ。受入条件が、数値を読む表の診断を変えないと定めている。
- 閉じた値の集合（意味型の `Values`）。決定表の入力との対応が確かめられてから足す。

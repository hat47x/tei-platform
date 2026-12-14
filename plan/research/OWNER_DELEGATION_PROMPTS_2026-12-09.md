# Issue コメントとプロンプト

2026-12-09 作成。ゲーム領域probe（PR #7822 統合済み）の実測を、Owner判断をClaudeに移譲するためのIssueコメントと、Claudeへのプロンプトに反映する。

**このファイルの使い方（権限の境界）：**

- **対象リポジトリ**: `hat47x/tei-platform`（branch `main`、probe文書は統合済み）と `hat47x/vs-bear-simulator`（PR #604）。
- **レビュアーモデルの権限は読み取り専用です。** コード変更・`git push`・PRのマージ実行・Issueコメントの投稿は、すべてOwner（またはOwnerの明示承認を受けた実行者）が行います。レビュアーモデルの出力は**判断と文面の下書き**です。
- 出力された判断はOwnerがレビューし、採否はADR・Issueコメント・PRのマージで確定します。

## 1. Issue コメント（4件）

### 1.1 [#2510](https://github.com/hat47x/tei-platform/issues/2510) — 検証パターンの台帳

```markdown
## ゲーム領域probeからの検証パターンの台帳（設計案、採用判断ではありません）

[ゲーム領域probe](https://github.com/hat47x/tei-platform/pull/7822)（統合済み）が、範囲・存在・列値・行集合の検査を**既存Operatorの組合せで表せる**ことを5例・87試験で実測しました。詳細は `plan/design/VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md` を参照してください。

**この台帳が #2510 のPressure Corpusに提供するもの：**

| #2510 の記録列 | 本設計案の対応 |
| --- | --- |
| `independent oracle` | 例の表の期待値（手で決め、`RULE_EXAMPLE_MISMATCH`で実装と照合） |
| `evidence kind` | 実測した例と試験の PASS/未実施 の区別 |
| `forbidden inference` | 表せない8点（TEIで決められないため禁止推論を固定する） |
| `typed facets & context` | 宣言の`std.code`列挙（根拠は上流の本番コード定数） |

**Corpusの各分野は、パターン表に沿って「どの検査が既存Operatorで書け、どの検査が語彙拡張を要するか」を記録するだけで、比較の第1列が揃います。**

**判断を要する事項：** このパターン台帳を、#2510 のPressure Corpusの標準記録様式として採用するかどうか。
```

### 1.2 [#3475](https://github.com/hat47x/tei-platform/issues/3475) — O0設計研究の実測

```markdown
## ゲーム領域probeからのO0設計研究の実測

[ゲーム領域probe](https://github.com/hat47x/tei-platform/pull/7822)（統合済み）が、O0設計研究レーンのFit/Gapを実測しました。詳細は `plan/design/VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md` を参照してください。

**§2の概念部品表との対応で書けた部分：**

| #3475 §2の概念部品 | TEI既存構造で書けた例 | 実測の根拠 |
| --- | --- | --- |
| Observation/State | `Measurement`・`ActorState`（宣言+規則で判定） | 本probeが実測 |
| Decision Rule | `operator`＋`rule`＋例の表（7パターン） | 本probeが実測 |
| Relation / Link | `relation`＋`key`（参照整合） | 先行probeまでに確認済み（本probeの新規実測ではない） |
| Action Type | `capability`＋`effect`（宣言のみ） | 先行probeまでに確認済み（同上） |

**書けなかった部分（State Transition関連3点）：**

1. 遷移の合法性（precondition/invariant）を規則で書けない
2. 整数tickの順序を`not-after`で書けない（暦日を要求）
3. 集合外→別値の変換を規則で書けない

**O0への寄与：** 既存Operatorの組合せで書けた範囲は、**O1（Ontology DSL原型）でDSLを増やさずに済む部分の証拠**です。書けない8点のうち**State Transition関連の3点**がO1のDSL拡張が必要な箇所の実測根拠で、残り5点は時間窓（#2501）・固定長配列（#2495）・列挙の否定・種別ごとの条件付き必須（#2530・#2510）など別の判断先へ振り分けています（設計案 §3）。

**判断を要する事項：** このFit/Gapを、O1のOntology DSL原型設計の入力として採用するかどうか。
```

### 1.3 [#4193](https://github.com/hat47x/tei-platform/issues/4193) — 状態機械の3層分割設計案

```markdown
## ゲーム領域probeからの状態機械の3層分割設計案

[ゲーム領域probe](https://github.com/hat47x/tei-platform/pull/7822)（統合済み）が、状態遷移の表現を3層に分ける設計案を作成しました。詳細は `plan/research/GAME_TRANSITION_MODELING_2026-12.md` を参照してください。

**3層：**

1. **記録の自己整合性**（今のDSLでも部分的に書ける）: 遷移の前後のモードが等しくないこと（`any`入力の`different-from`）
2. **順序**（暦日の一般化か型の流用かの判断が要る）: 整数tickの順序は`not-after`で書けない（`SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES`で拒否される。実測）
3. **遷移関数**（新しい表現が要る）: どの遷移が合法かの表現、シーンの重なりの禁止

**追加の具体的不足**（既存4点に、設計案 §3 の追加3点と §4 の変換1点を足した計8点）:

5. 遷移の合法性と自己整合性を分ける必要がある
6. 暦日でない順序を書く手段がない
7. 運用前提を宣言と分ける必要がある
8. 「集合外→別値の変換」を規則で書けない

**判断を要する事項：** `state`・`transition`を意味DSLへ入れるか。入れるなら3層を一括でなく段階的に入れることを推奨。
```

### 1.4 [#2533](https://github.com/hat47x/tei-platform/issues/2533) — 開いた集合の追加実測

```markdown
## ゲーム領域probeからの開いた集合の追加実測

[ゲーム領域probe](https://github.com/hat47x/tei-platform/pull/7822)（統合済み）が、[OPEN_SET_POLICY.md](https://github.com/hat47x/tei-platform/blob/main/research/tei-cross-domain-probe-2026-11/OPEN_SET_POLICY.md) §9 へ選択肢Bの追加実例2件と、規約が想定していなかった1つの失敗を追記しました。

**追加実例2件：**

| 対象 | 集合 | 上流の根拠 | 未記録の扱い |
| --- | --- | --- | --- |
| `bear.stop_reason`（4値） | `bot_step_scheduler.gd:15` の `STOP_REASONS` 定数 | `upstream_test.go` が定数を読んで要素単位で比較 | `STOP_REASON_UNRECORDED` |
| `bear.host_kind`（6値） | `bot_cli_host.gd` の validator 受理リスト | 同上 | `HOST_KIND_UNSUPPORTED` |

**規約が想定していなかった失敗：**

fixtureに現れた3値から列挙を作ったら、上流のvalidatorが受理するのは**6値**でした。**標本から写した列挙は、コードが強制する列挙ではない。** この失敗は、fixtureを読むだけの転記照合では検出できず、**定数そのものを読む照合試験**で初めて見つかりました。

**判断を要する事項：** 「列挙の根拠を上流の定数に置く検査（定数読取→要素単位比較）」を、意味DSLの標準構成として書く手段を設けるかどうか。
```

## 2. Claudeへのプロンプト

### 2.1 プロンプト: 検証パターン台帳の採否（#2510）

```text
あなたはTEIプラットフォームのOwner判断を代行するレビュアーです。

以下のファイルを読んで、ゲーム領域probeが実測した検証パターンの台帳を、
#2510 のPressure Corpusの標準記録様式として採用するかどうかを判断してください。

読むファイル:
- plan/design/VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md（設計案本体）
- research/tei-game-domain-probe-2026-12/README.md（probe本体）
- plan/research/TEI_GAME_DOMAIN_PROBE_2026-12.md（研究ノート）

判断の基準:
1. 7パターンが、**ゲーム領域で実測された記録様式として**、他分野のCorpusに
   そのまま使える形に書かれているか。**他分野での実証は未実施**なので、
   一般性の実測を求めず、様式としての記入可能性を判断する
2. 表せない8点の限界が、Corpusの記録に欠かせない情報か（forbidden inference
   の列が、実測された拒否を引用しているか）
3. 語彙の追加を提案していないこと（既存語彙の組合せであること）を、
   設計案の Status 節が明示しているか

出力形式:
- 採用 / 不採用 / 条件付き採用 のいずれか
- 採用する場合: #2510 へのコメントの**文面の下書き**（投稿はOwnerが行う）
- 不採用の場合: 不採用の理由と、代わりに使うべき記録様式
```

### 2.2 プロンプト: 状態機械の3層分割の採否（#4193）

```text
あなたはTEIプラットフォームのOwner判断を代行するレビュアーです。

以下のファイルを読んで、状態機械の表現を3層に分ける設計案を採用するかどうかを
判断してください。

読むファイル:
- plan/research/GAME_TRANSITION_MODELING_2026-12.md（設計案本体）
- plan/design/VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md（パターン台帳）
- plan/research/TEI_CROSS_DOMAIN_PROBE_CSW_VS_BEAR_2026-11.md §5.6（既存4点）
- plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md
  （Operator署名の正本。基準2の照合先）

判断の基準:
1. 3層（自己整合性・順序・遷移関数）の分け方が、#4193の受入条件1の
   「二つの異質なDomain」要件に対して、Domain数を偽って増やしていないか。
   設計案 §5 の表が「Domainは増えていない」と自己限定している点を確認する
2. 「集合外→別値の変換」を規則とは別の機能として扱う提案が、
   RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md の
   Operator署名の正本と矛盾しないか（§3 の署名の形と照合）
3. 運用前提を宣言できる場所を先に設計する提案が、設計案 §3.3 の
   「前提を書けないまま規則だけ入れると検出不能な不一致が生まれる」
   という記述と整合するか。実装可能性の判断はこのプロンプトでは求めず、
   採用後の設計に回す

出力形式:
- 採用 / 不採用 / 条件付き採用 のいずれか
- 採用する場合: #4193 へのコメントの**文面の下書き**（投稿はOwnerが行う）と、
  次に着手すべき具体的な実装範囲
- 不採用の場合: 不採用の理由と、代替の設計方針
```

### 2.3 プロンプト: 観測ツールとPR統合の判断

```text
あなたはTEIプラットフォームのOwner判断を代行するレビュアーです。

以下のPRの統合を判断してください。

PR:
- hat47x/tei-platform#8059（旧probeの作業票消化：VOC-01・OPEN-01・PLACE-01）
- hat47x/vs-bear-simulator#604（観測ツール：tests/tei_step_observation_runner.gd）

読むファイル:
- research/tei-game-domain-probe-2026-12/godot/README.md（観測の記録）
- research/tei-game-domain-probe-2026-12/godot/gamedomain/testdata/godot/RERUN.md
  （観測ツールの再現条件）

取得方法（読み取り専用の照会）:
- PR差分は `gh pr diff 8059 --repo hat47x/tei-platform` と
  `gh pr diff 604 --repo hat47x/vs-bear-simulator` で取得する
- CI状態は `gh pr checks <番号> --repo <リポジトリ>` で取得する

判断の基準:
1. PR #8059: 設計案が採用判断を行っていないこと（判断材料のみであること）。
   既存のpositive・relation-uniqueの意味を変えていないこと。
2. PR #604: 観測ツールが製品の挙動・物理・time scale・tick rateを変えていないこと。
   指定されたパスにだけ書き出すこと。diff が1ファイル
   （tests/tei_step_observation_runner.gd）だけであること。
3. 両方ともCI pass済みであること（checks の出力で確認）。

出力形式（**判断と理由のみ。マージ実行はOwnerが行う**）:
- 各PRについて: マージ可 / マージ待ち / マージしない のいずれかと理由
- マージ可の場合: 統合後に確認すべき事項
- マージしない場合: 統合に必要な前提条件
```

### 2.4 プロンプト: 標準化の判断（第3ジャンル実証後）

```text
あなたはTEIプラットフォームのOwner判断を代行するレビュアーです。

3ジャンル（ゲーム・執筆ワークフロー・パフォーマンス計測）で三つ組
（TEI宣言・規則・独立期待値）が成立することを実証した後、
この三つ組を正式な規約として標準化するかどうかを判断してください。

読むファイル:
- plan/research/GAME_DESIGN_RESEARCH_CORRESPONDENCE_2026-12.md（対応整理ノート）
- plan/design/VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md（パターン台帳）
- research/tei-game-domain-probe-2026-12/writing/README.md（執筆ジャンル実証）
- research/tei-game-domain-probe-2026-12/perf/workspace/semantic/perf/perf-rules.tei.md
  （性能計測ジャンルの規則。perf にはREADMEが無い。fixtureの性格は
  perfprobe/perf_test.go の冒頭コメントが述べる）

判断の基準:
1. 3ジャンルで共通する5構造（識別子・列挙・関係・規則・独立期待値）が、
   構造として独立していること（項目名の一致に依存していないこと）
2. ジャンルごとの差分（列挙の根拠・規則の種類・fixtureの性格）が、
   構造の一部ではなく「運用の選択」として書けること
3. 標準化により、新しいprobeが既存のパターンを再利用できること
   （ゼロから書く必要がなくなること）が、既存の例から示せること
4. 標準化しない場合のコスト（各probeが独自に三つ組を構築する）と、
   標準化する場合のコスト（規約の維持・逸脱の検査）を比較できること

出力形式:
- 標準化する / しない / 条件付きで標準化する のいずれか
- 標準化する場合: 規約の置き場所（docs/ か skills/ か）と、
  規約に含める最低限の項目
- しない場合: 再検討の条件（何が揃ったら再検討するか）
```

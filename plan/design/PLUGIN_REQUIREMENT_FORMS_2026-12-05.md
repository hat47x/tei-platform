# 外部作者の依存宣言: 当時の形と、足りない三つ（2026-12-05）

> 本文は初回執筆時点の観測です。Plan v1はこの設計を再実装するものではありません。optional dependencyとLockに関する判断は、この日付の原文および後続の採用決定を参照してください。

- 対象: `internal/plugin` の `Requirement` と、`*.tei.md` の `requires plugin <id> ^<major>`
- 位置づけ: **設計の増分**。実装は含まない。何が表現でき、何が表現できないかを、実装から読める事実として残す
- 関連: [#2044](https://github.com/hat47x/tei-platform/issues/2044)、[#5877](https://github.com/hat47x/tei-platform/issues/5877)、[#5931](https://github.com/hat47x/tei-platform/issues/5931)

## 1. 現在表現できること

依存は `requires plugin <id> ^<major>` の一形式だけである（`internal/syntax/parser.go`、`plugin.Requirement`）。この形は次を表現する。

- **どのプラグインIDに依存するか**（`Plugin core.CanonicalID`）
- **そのメジャーいくつと互換であればよいか**（`CompatibleMajor int`）

検証は二つある（`internal/plugin/requirements.go`）。

- `ValidateUniqueRequirements`: 同じIDの重複を拒否する。**重複は曖昧な宣言であり、Resolverに選択させない**
- `ValidateRequirementValues`: 正規IDであること、メジャーが正であることを拒否する

解決は`Catalog.resolvePlugin`が「ID一致かつメジャー互換」の候補を集め、**最も新しい版を選ぶ**。同版が二つあれば`PLUGIN_RESOLVE_DUPLICATE_PLUGIN_VERSION`で停止する。

## 2. 表現できないこと（三つ）

### 2.1 能力による依存

外部作者が「DB提供元の機能を持つプラグインならどれでもよい」と書きたいとき、現在は**特定のベンダーのプラグインIDを名指しするしかない**。

```text
requires plugin tei.database.postgres ^1   # これしか書けない
```

書けない形:

```text
requires capability database-provider postgres   # 案。未実装
```

結果として、外部作者のプラグインは**特定ベンダーの実装に固定される**。別の提供元に替えるには、作者の宣言を書き換えるか、そのIDを提供する別パッケージを用意する必要がある。これは[#5931](https://github.com/hat47x/tei-platform/issues/5931)が扱う「P番号から配布物へ到達する」問題と、[#6055](https://github.com/hat47x/tei-platform/issues/6055)が扱う「同じ版で内容の異なる候補」問題の両方に接している。

**未決の点**: 能力依存を許すと、`ResolveEnvironment`は「複数候補から選ぶ」問題を抱える。現在の`resolvePlugin`はIDで一意に絞れることを前提にしている。能力で絞ると候補が複数になり、**どれを選ぶかの規則**（最も新しい版か、環境が明示した提供元か）が要る。この規則はまだ無い。

### 2.2 任意依存

「あれば使う、無くても動く」依存を書けない。すべての`requires`は必須であり、満たされなければ解決全体が止まる。


**未決の点**: 任意依存を許すと、`ResolveEnvironment`の結果が「環境ごとに異なる閉包」になる。`Lock`は解決済み集合を固定するが、**任意依存が満たされた場合と満たされなかった場合で同じLockを使ってよいか**が決まっていない。

### 2.3 依存の向き・スコープの宣言

`ExternalRequirement`は外部の資源（secret・network・filesystem等）を宣言できるが、**プラグイン間の依存にスコープ（ビルド時のみ・実行時のみ）を付ける形が無い**。現在の`Requirement`はすべて実行時依存として解決される。

## 3. なぜ今の形で足りているか

現在の参照Workspaceと参照プラグインは、**すべて同じ作者が書いた固定のID**を使っている。能力依存も任意依存も要らない。だから表現できないことが、今日の不具合にはなっていない。

外部作者が参入すると、この前提が崩れる。**作者は他人のIDを知らないし、そのIDが将来も同じベンダーによって提供される保証も無い。**

## 4. 次に決めること

優先順は、影響の大きさと既存機構との衝突の小ささで決める。

1. **能力依存**（2.1）。外部作者の固定を外す効果が最も大きい。ただし候補選択の規則を先に決める必要がある。`Catalog.ResolveEnvironment`の第二の選択器を作らずに済む形を探す
2. **任意依存**（2.2）。Lockの意味を変えるため、`Lock`の形式版を上げる判断が要る
3. **依存スコープ**（2.3）。現時点で必要とする利用場面が無いため、最後

**この三つの依存設計の論点は当時未決だった。** 後年追加されたoptional capability requirement syntax/projectionと、PluginPlan v1のnotModelled vocabularyは別論点であり、この歴史的提案を現在の実装状況や出力契約として読まない。

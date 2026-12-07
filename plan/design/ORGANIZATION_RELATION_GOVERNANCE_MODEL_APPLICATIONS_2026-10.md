# 適用と検証の設計（§19〜54、2026-10-30〜11-03）

組織ドメインの直交概念、P0検証、Data Facet・可視化・承継への適用。

このファイルは [組織関係・時点・統制の標準意味モデル](ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md) の一部です。位置づけ・状態・関連する正本と担当は、その入口を正とします。

## 19. 組織ドメインの最小直交概念と、基本Data/Relationへの表現（2026-10-30提案）

### 19.1 MECEの対象は「組織を構成するための概念空間」というメタレベルである（Owner指摘により修正）

旧案の「組織についての七つの問いを分ける」だけでは不十分だった。**MECEの直接の対象は個別の人物・法人・組織・業態の分類でも、その用途を尋ねる質問のリストでもない。組織を表現する概念を生成・合成・検証するためのメタレベルの概念空間**である。

- **TEIの基礎メタモデル**：Data、Relation、属性、検証・規則、Action/Procedure、参照、差分など、組織以外にも使う汎用構造。
- **組織のメタ概念空間（本節の主対象）**：存在の同一性、関係依存性、役割・地位、権能と義務、変化と継続性、制度/時間/適用範囲といった意味の異なる次元。組織ドメインの意味型がどこから生まれるのかを規定する。
- **業種・制度別Profile**：企業人事・連結企業集団・公共機関・学校・共同事業・プロジェクトなど、組織メタ概念を組み合わせて固有意味と制約を具体化。
- **案件のAccepted meaning**：特定の法人/組織/人物/職位/規則/関係の事例。業務Ownerが責任を持って受理する対象。

この区分は、Core、標準Plugin、案件テンプレート、具体的なデータモデルが直ちに四つの異なる保存形式を持つことを意味しない。同一の汎用構造で表し、概念をどの抽象階層で定義しているかを型付き参照で保持する。

### 19.2 メタ概念空間の検討観点（直交性・MECE成立は未検証）

以下は初期段階の検討観点である。§22で示した通り、すべてが数学的に独立した直交軸だと主張するものではない。意味の構成形式と、重ねて適用できる判別特性を分けて検証する。

**第一の要求**：異なる意味の判断を一つの曖昧な`organization`/`role`/`authority`へ混ぜない。**第二の要求**：同じ意味を別の軸で重複定義しない。**第三の要求**：あるドメインで必要な意味を表せないとき、どのメタ次元が不足したか反証可能に示す。

| メタ次元 | 定義し分けるもの | 意味上の対照例 | 実装時の扱い |
| --- | --- | --- | --- |
| **存在と同一性** | 個体/集合/地位/制度的対象の同一性をどの条件で保持するか | Person、Legal Entity、OrgUnit、Position、組織共同体 | Dataのidentity・分類、主体ごとの同一性原理。名称・DB PKで代用しない |
| **関係と依存性** | 関係の参加者、役割、独立性、存在依存、構成・参加・配置・支配などの意味 | 部門の上下/構成、人物の所属、雇用関係、職位への配置 | 型付きRelationと必要時の関係実体化。関係の多重度・循環・存続条件を独立指定 |
| **地位・役割・機能** | 対象そのもの、占める社会的地位、状況で担う役割を区別 | Person≠Position、在任≠責任、申請者と承認候補 | Contextを持つ型/Relation/Procedure。空席職位や兼務を表現 |
| **規範性** | 事実（is）、義務（ought）、権能（may decide）、禁止、実行時の許可（system may execute）を混同しない | 「部長である」≠「決裁権限がある」≠「Hostが現在実行を許す」 | Business Rule/ConstraintとHost Authorityを異なるOwnerで管理 |
| **変化と継続性** | 出来事、変更指示、状態遷移、同一性の継続・再識別を区別 | 任命、辞令、組織改編、統合/分割、改称 | Event/Change Set、前後のRelation、SourceとIdentity migrationを分ける |
| **文脈と適用範囲** | 業務有効時点、記録時点、制度・管轄、関係軸、モデル版、テナント/実行環境を別の座標として使う | 人事軸と会計軸、2027年の所属と2026年に知られていた所属 | Fact/Ruleへの限定子。TenantはHostの保護境界として独立 |

**注意**：これらは「六種類のオブジェクトの互いに排他的な集合」ではない。メタ概念空間の**意味軸**であり、一つの具体的事象は複数の軸に座標を持つ。例えば部長への就任は「地位」「人物と職位の関係」「就任イベント」「発効時点」「規則」を同時に使用する。この意味軸をMECEと呼べるかは、各軸の定義域と他の軸からの暗黙推論の禁止、さらに必要なドメイン事例の網羅性を確認してから判断する。

**別の横断次元**として、意味の出所・Source identity・受理/未受理・鮮度・説明可能性を管理する。これらは**知識・根拠の管理**であって、組織の存在論そのものへ新しい組織種別として混入させない。保護のための開示制御と現在Authorityも同様に組織意味の第二正本にしない。

#### 19.2.1 メタモデルの「分類」と「合成」を取り違えない

ある具体的な概念が複数の分類に入ることは正常である。例えば、企業は法人という法的地位を持つ組織であり、契約上の当事者であり、グループの構成員でもある。したがって`LegalEntity`と`Organization`を排他的な型にすると不自然になる。

逆に、**関係とその結果、役割と担い手、規範と事実、業務権能と実行時認可**は、同じ概念へ畳むと意味が失われる。これらが概念空間で異なる軸にあることを明示する。

必要時の`Assignment`実体化も「新たな基本メタカテゴリの追加」ではない。関係の具体的な発生を識別可能なDataとして表し、その参加者・有効期間・根拠をRelationと属性で結ぶ表現選択に過ぎない。

#### 19.2.2 目標とするMECEを形式的に検査する方法

- **対象の限定**：何を分類しているかをまず明記。モデルの記述要素、組織ドメインの意味概念、案件の実体/関係、証拠・権限、UI Projectionを混在させない。
- **軸ごとの値域**：各意味軸に対し、選択肢、値が未確定の場合、適用対象外の場合、複数値が認められる場合を型・制約で明示。未確定を適当な値で埋めない。
- **非重複性の反例検査**：一つの宣言から、異なるOwnerが競合する業務意味を推論できないか。例えば`headOf`から`approved=true`を直接生成しない。
- **網羅性の反例検査**：小規模/グループ/公的組織/マトリクス/異動のReferenceに、欠けた意味がないか。未表現なものを単に`その他`へ吸収するのでなく、メタ軸・語彙・案件規則・Host機能のどこが不足か診断。
- **最小性の検査**：あるメタ次元がなくても、全Referenceで同じ区別と制約が表現できるなら独立次元として必須化しない。逆に別次元から推論すると情報が失われるなら分離維持。
- **合成の閉包**：各次元を組み合わせたときに矛盾や暗黙の権限昇格を生まない。構成可能であることは無制限な組合せの業務上の妥当性を意味しない。

比較対象として[OntoUML/UFO](https://ontouml.readthedocs.io/en/latest/intro/ufo.html)の、対象の同一性・役割・関係の実体化、出来事、社会的な規範性を区別する基礎的な概念分析は有用。ただし、その分類体系・meta-classや推論機構をTEIへ採用する提案ではない。まずTEI既存基本構造との対応と必要十分性を検証する。

### 19.3 特に混同しやすい概念を分ける

- **法人（Legal Entity）**：法的責任や契約を負う主体。**組織単位**：業務編成上の単位。**企業集団・共同体**：法人間関係や協業をまとめる単位。ある対象が複数分類に該当してもよい。**テナント**は配備・保護上の区分であり、このいずれとも一対一とは限らない。
- **人物（Person）**：人の同一性。**雇用関係（Employment）**：契約・在籍の関係。**所属（Membership）**：ある組織との関係。**配置（Assignment）**：ある期間、どの職位や職務を担うか。自動的な相互推論は業務契約が必要。
- **職位（Position/Post）**：担当者が欠けても残り得る席。**在任者（Occupant）**：その席へ配置された人。**業務役割（Business Role）**：作業や責任の性質。**認可Role/Grant**：実行上の許可根拠。職位・役割・権限は異なる。
- **業務上の権能**：どの契約・規程・規則に基づき何を決める責任・権能があるか。**実行権限**：現在のHost/Providerが、本人/代理、対象、アクション、条件に照らして何を実行させるか。前者が真でも後者を自動で真にしない。
- **命令・変更イベント**：発令の根拠と一括変更の経緯。**現在の構造**：宣言により有効となった関係の集合。イベント記録を遡ることと、その時点の業務状態を取得することは同じ処理ではない。

### 19.4 必要なときだけ関係を実体化する

最小構成では`Person—memberOf→OrgUnit`という直接のRelationでよい。兼務、在任期間、発令、出向元・先、主務/副務、証拠、取消など複数の属性が関係自体に必要になったとき、関係を`Assignment`等のDataとして実体化し、Person・OrgUnit・Positionへの型付きRelationを張る。

概念の切替えは**「基本モデルを捨てて別モデルにする」**ことではない。基本Relationは、詳細関係から安全に導出できる場合のProjectionとして残せる。反対に、基本Relation一件から、存在しなかった任期・発令・兼務比率を推測して補完しない。

例（仕様として確定したDSL構文ではなく、人が理解するための概念表現）：

```text
法人：A社
組織：A社 / 営業部
職位：A社 / 営業部 / 部長（空席でも存続）

人物：P1
雇用：P1 -- A社
所属：P1 -- 営業部（主務、2027-04-01から）
在任：P1 -- 営業部長（2027-04-01から）
業務規則：申請者の所属部門の上位責任者を承認候補とする
実行権限：上記の関係とは別にHostで照合
```

これらの図・表・日本語DSL・SQL構造説明は同一のAccepted meaningを参照する。業務上の規則の見出しをModelerで編集するときも、Projection metadataへ第二正本を作らない。

### 19.5 組織ドメインの標準機能はPlugin/Profileとして構成する

TEI Coreは型付きData/Relation、識別・参照、Rule/Validation、Capability/Source/Acceptanceの公開契約を提供する。組織ドメイン固有の意味語彙、型付きRelation制約、表示・生成・シミュレーションの組合せは、標準Organization Pluginと仕様Template/Profileに置く**候補**。

- Organization Semantic Profile：法人、部門、職位、所属、雇用、配置、統制・配賦関係の意味分類と、各関係型の制約。
- Organization DSL Plugin：人が読める名称・簡潔な文法・ルール記述を既存Semanticへ解析する（#988）。DSLはTEI Coreの特別な言語ではない。
- Organization Projections：部門/複数軸の組織図、人物別配置一覧、職位の空席図、変更前後差分、責任・権能の根拠経路を同じ正本から投影（#1124/#1803）。
- Organization Reference Cases：意味の小Dataset/Scenarioを使い、循環、兼務、複数親、多重集計、取得欠落、遡及変更、代理拒否を各々独立に評価（#1131/#2387）。
- Organization Business Specification Templates：小規模/グループ企業/プロジェクト/公共組織などを組み立てる開始点（#998）。Template採用はProject意味の正式受理ではない。

上記は責務上の分類であり、五つの独立配布物・固定テーブル・Go module・実行時Plugin dependencyを義務づける案ではない。ADR-0033の管理上のサブプロジェクトと生成物/配備単位の区別を保つ。Go等のTEI開発ツールチェーンとは別に、.NET/Java/WASM等の生成物で組織意味を実現する際、TEI独自HostやGo Runtimeを必須にしない。

### 19.6 「権限」を一種類の関係で表すことは避ける

組織に関する「権限」は複数の問いへ分解される。

| 問い | 最小の意味 |
| --- | --- |
| **責任を負うか** | 業務・契約・規程上のAccountability / Obligation |
| **判断の権能があるか** | 承認・決裁・指図など業務上のDecision Right |
| **行為を代行できるか** | 意思と根拠のある委任・代理の適用条件 |
| **システムが実行を許すか** | Authentication、Tenant/Resource Scope、現在Grant、Effect Fence |

例えば「部長である」は職位・在任という業務事実だが、「予算決裁権がある」はその職位等に結び付く業務Rule/規程であり、「今日の基幹システムへ入れる」は現在の認可である。どれも一つの属性`isManager=true`の派生として同一視しない。

[W3C ODRL](https://www.w3.org/TR/odrl-model/)は許諾・禁止・義務・条件を区別する比較対象、[W3C PROV-O](https://www.w3.org/TR/prov-o/)は実施した行為と責任・代理・来歴を区別する比較対象。どちらも全契約をそのままTEIに採用するものではない。

## 20. 必要十分性の検証：業務分野に横断する五つのReference（追加候補・NOT RUN）

| Reference | 標準モデルから導ける必要があるもの | 過剰一般化を防ぐ負例 |
| --- | --- | --- |
| **小規模店舗** | 組織一つ、人物二人、所属、店長という業務上の責任 | 履歴、企業集団、空席職位、代理Grantを全員へ必須化しない |
| **企業グループ** | A法人/B法人、親子/連結/業務委託の区別、グループ内兼務 | 法人支配・所属・テナント実行権限を同一の親子関係で説明しない |
| **官公庁・学校** | 法定権能、職位、複数組織の構成員、行政/学務の複数階層 | 権能を画面上のrole/部門名だけで確定しない |
| **マトリクス型プロジェクト** | 本務部門、プロジェクト責任、費用配賦、意思決定経路 | 軸別の多重度と配賦規則の違いを無視して単一parentへ押し込まない |
| **組織大改編** | 多数の異動、空席、統合/分割、将来発効、進行中案件の扱い | 部分取込を公開組織版として見せず、同名組織を旧IDへ自動結合しない |

**ORG-23（NOT RUN）**：同じ最小概念・Relation/Rule/Projectionから上記五分野を表現できるか、固定表/新Core kindなしで比較。不足する意味が出れば`既存基本構造では不足`、`組織Profileの語彙/制約が不足`、`業務Ownerの意味が未決`、`Provider/Host側に機能不足`を分類し、最初から別の全域オントロジーを作らない。

**ORG-24（NOT RUN）**：単純所属から期間付き兼務・職位の空席モデルへ進化し、旧表示・旧論理ID・業務受理・Source差分を維持。以前は存在しなかった情報を無根拠に埋めない。読者が図から元のData/Relationへ辿れることも確認。

**正式採用前の判断軸**：各概念について「取り除いた場合に、どのReferenceと反例を表現できなくなるか」を一件ずつ示す。取り除いても困らない概念は、独立した標準種類として必須にしない。逆にSQLや表示上の工夫だけで意味の違いが失われる概念はProfileの一級概念とする。特定業種だけに必要なら、共通概念ではなく業界別の追加Profileに残す。

## 21. MECEメタ概念空間の反証可能性：独立性と必要十分性の試験案

**ORG-25（NOT RUN）**：組織意味の概念空間が、単なる用語リストや画面項目の直和ではなく、異なる意味次元の合成であることを固定fixtureで検査する。新しいTEI Core kindは作らず、既存Data/Relation/Rule/Scenarioで可能な説明と不足を比較する。

| 反例 | メタ概念空間で必要な区別 | 識別できなければどこが破綻するか |
| --- | --- | --- |
| A：営業部長の職位はあるが在任者は不在 | 同一性を持つ職位、人物との在任関係、文脈 | 単純な「人物.role=部長」だけでは空席を表現できない |
| B：A社は法人、B社の支配会社、共同事業の参加者である | 対象の分類、支配・参加など別の関係 | 法人と親会社と参加者を互いに排他的な型へ押し込むと同一対象の重複が起きる |
| C：P1が部長でも100万円超の承認権能を持たない | 地位/在任という事実、業務上の規範、Host実行認可 | 役職名から承認許可を自動生成してしまう |
| D：有効日は4月1日、登録は4月5日、権限失効は4月10日 | valid/recorded/Host decisionの文脈差 | 遡及変更と、過去の判断・現在の実行可能性が混同される |
| E：組織名変更と組織分割はいずれも表示名が変わる | 同一性の存続規則、変更イベントと結果 | rename・splitを一律に同じID更新として扱う |
| F：HRシステムの一行が業務上未確認の個人を指す | 外部ソース、識別候補、業務上の受理 | Sourceに記録があるだけで同一人物と判定してしまう |
| G：同じ共通部門が二本の組織経路に現れる | 関係型の多重度、業務集計の規則 | 構造上の多重経路と、決算上の二重計上の可否を混同する |

### 21.1 採否判断の記録形式

各反例について、少なくとも以下の列を埋める（未実行なら空欄・未判定を保持）：`必要な意味の区別`、`TEI既存構造での表現`、`Organization Profileの型/規則`、`正しいSource/受理`、`禁止したい推論`、`表示・Scenarioでの観測`、`なお不足する意味`。

- **独立性**：同じ意味を複数の根拠・Ruleに保持したために、変更後に一方だけ古くなるなら、メタ概念の分担を見直す。
- **最小性**：削除した概念が他の構成要素から損失なく表現できるなら、Profileの派生概念へ下げる。逆に空席・代理・関係の期間などが失われる場合は明示的な意味概念として保持する。
- **十分性**：説明しきれない反例を、未確定・不支持・権限上の非開示へ分類し、無理に万能な型へ吸収しない。
- **可読性**：Modeler/設計書では、選択した「法人」「配置」「職位」の各要素がどのメタ次元・基本Data/Relation/Ruleに対応し、どの業務制約で結び付くかを段階的に追えること。
- **後方互換**：直接所属を使う小規模モデルが詳細な雇用・在任モデルに進化するとき、追加していない属性や受理されていない権能を推測せず、既存の業務意味を保つ。

この試験は「完全にMECEである」と証明する方法ではない。概念の重複と欠落を発見するための**反証可能な圧力試験**であり、網羅性の範囲は代表Referenceと合意した業務ドメインに限定する。

## 22. メタ概念空間の二層分解：分類と判別軸を混同しない（2026-10-30追補、採用前）

### 22.1 以前の「六つの独立軸」に対する自己修正

§19.2の「存在/同一性」「関係/依存」「地位/役割」「規範性」「変化/継続性」「文脈/適用範囲」は重要な**設計上の関心**だが、厳密に独立で互いに重ならない軸だと証明したわけではない。例えば役割は関係への依存を持ち、規範には適用時点があり、イベントは対象と関係を変更する。従って**六分割そのものをMECEの証明としない**。

「MECE」の対象は引き続き**組織の意味を構成するメタ概念空間**だが、次の二層を分けて実証する。

1. **モデル記述上の主たる形式（構成文法）**：対象の定義、関係の定義、規則/制約の定義、出来事・遷移の定義を、**同じ宣言が複数の正本カテゴリに所属しないように**記述する候補。これは文書/モデル宣言の役割の分類であって、「現実の対象・事実・イベントが互いに排他的な存在分類をなす」という意味ではない。例えば発令イベントは独立した識別子を持つ対象としてもData化できる。
2. **各概念を評価する横断的なメタ特性**：同一性、存続条件、存在依存、部分全体、役割の一時性、関係の多重度、規範の種類、時点・版・制度の適用範囲など。これらは**複数同時に該当し得る**ので、MECEな一列の種別表にしない。

合成された業務ドメインの語彙（法人、部門、職位、雇用、所属、在任、決裁、出向、異動等）は、上述の形式と特性の**組合せ**として表す。この定義を案件のProject Accepted意味へ無承認で適用しない。

### 22.2 基本形式からの合成例（DSL構文を確定しない概念式）

| 業務概念 | 構成の概念式 | 識別・依存・規範の確認 |
| --- | --- | --- |
| 人物 | 対象の定義 + 人物の同一性条件 | 雇用先が変わっても人物の同一性を失わない |
| 職位 | 対象の定義 + 特定組織/制度への依存 | 在任者が0人でも職位は存続し得る |
| 所属 | 型付き関係（Agent, Organization） + 期間/出典等 | 人物・法人・雇用関係と別のID/成立条件を持つ場合がある |
| 配置 | 関係（Agent, Position, Organization, Validity 等）を必要時に実体化 | 兼務・空席・複数在任を、関係型ごとのConstraintで定義 |
| 決裁権能 | 規範的Rule + 対象/行為/条件/根拠/適用範囲 | 「役職あり」から規範が存在すると暗黙推論しない |
| 人事異動 | Change/Transition + Before/After関係集合 + 発効/記録時点 | 発令が存在することと、業務関係が公開・適用されたことは別 |
| テナント実行許可 | 現在のHost Authority + Principal/Target/Resource/Action + Effect Fence | 上記の業務事実や規範から自動でGrantを発行しない |

**補足**：「組織」「法人」「共同事業体」を基本形式の排他的な子種別として固定しない。複数の制度的役割や類型へ同一対象が属することを許し、その意味が成立する条件を区別する。

### 22.3 合成規則（新しい公開ABIの採用前の確認項目）

- **対象／関係**：関係は参加する対象の意味型、役割、数、期間と適用範囲を明示。多項関係は必要時にDataとして実体化可能。既存Relationの意味を推測で上書きしない。
- **対象／役割**：本質的な対象の分類と、関係の成立によって一時的に担う役割を区別。例えば「人物」が「従業員」「部長」「申請者」でなくなっても人物として存続し得る。
- **関係／規範**：所属・上位関係・在任が成立しても、決裁権能・業務義務・利益相反の例外は**別途明示されたRuleにのみ**従う。規則のSourceと発効、判断時点を保持する。
- **出来事／状態**：命令・承認された変更集合と、実際に適用・公開された関係状態は別。状態遷移前後の整合と再実行安全性を検証。
- **文脈の交差**：時点、組織軸、管轄/制度、法人、Tenant、規則版等は同じ種類のscopeではない。交差する条件の意味と優先順位を案件/Plugin Ruleで明示し、不明なら未判定とする。
- **出所／受理／実行**：Sourceからの推測、受理済み業務意味、現在Authority、外部で確定したEffectは異なる。証拠の形式的整合を意味受理や認可へ昇格させない。

OntoCleanのrigidity/identity/unity/dependenceは**concept classに対するメタ特性**を評価する知見として使う。UFO/OntoUMLのendurant/event/role/relation等の区別は合成規則への圧力試験に使う。全Ontologyの分類木や推論器、哲学的な永続性をTEI Coreに導入しない。

- https://www.istc.cnr.it/en/content/overview-ontoclean-revised-version
- https://doi.org/10.1145/503124.503150
- https://ontouml.readthedocs.io/en/latest/intro/ufo.html
- https://www.w3.org/TR/vocab-org/

## 23. 「概念空間の正規化」と受入に必要な証拠（新設、未実行）

正規化の目的はテーブルの物理正規化ではなく、**意味の責任・宣言・導出の重複を検出すること**。モデル構成には「構成した意味を二重に書き込まず、原理的に導出できる部分はProjectionへ置く」という規律を設ける。

| 意味の重複・混同 | 誤った構成 | 正規化案 | 受入の判定 |
| --- | --- | --- | --- |
| 人物と雇用 | Personの識別を人事社員番号に固定 | Personの同一性とSource別Employment/External IDを区別 | 複数雇用/異なる人事IDで誤結合せず未解決を残せる |
| 職位と在任 | PositionにoccupantIdだけを埋込 | PositionとOccupancy Relation/Assignmentに分離 | 空席・兼務・在任交替時の同一性が保持される |
| 所属と権能 | `manager=true`→`canApprove=true` | 在任/業務上の選定Rule/業務権能を分離 | 規則だけ変えても本人・職位・所属が更新されない |
| 組織親子と会計帰属 | 全関係をparent列に格納 | 関係型/軸/配賦Ruleを分離 | 多経路と重複集計の意味が可視化される |
| 辞令と現在所属 | 発令登録時に即時全Consumerへ現行反映したと仮定 | Change Setの受理、業務有効、公開revisionを分離 | 公開前/後と外部未反映を混同しない |
| メタ定義と案件定義 | 標準PluginのRuleを案件Owner受理なく適用 | 標準Semantic Profile、Template候補、案件Acceptedを区別 | Plugin更新が案件意味を暗黙改訂しない |

### 23.1 合成における「必要十分」の評価手順

1. **既存Data/Relation等への低位表現**を、概念ごとに一例示す。対応不能なものだけを差分として報告。
2. **概念追加の必要性**：その新しい区別がない場合に失敗する実務Referenceと、誤推論または表現不能の負例を要求。
3. **重複排除**：同じ事実/規範を複数のPlugin/DSL/図/Sourceが正本として保持していないかを比較。表示上の同一要素の重複は許す。
4. **変更閉包と影響**：一つの関係/Ruleの改訂によって、どの導出表示/Simulationを無効化するか。既存Impactが網羅性を保証しなければ保守的に未判定とする。
5. **説明の可読性**：ModelerとSHOの双方で、具体的概念→構成メタ形式→基礎Data/Relation→根拠Rule→Scenario/Sourceへ段階的にナビゲート可能か。
6. **外部相互利用**：Organization Semantic Profileを他Plugin/外部製品が利用するとき、Capability契約と分類の意味を公開できるか。Obsidian等の特定製品APIを組織メタモデルへ固定しない。
7. **不要依存の除去**：Organization Profileを含まない生成物に、組織DSLのParser/Runtime、履歴・組織図の実装を必須化しない。実現先.NET/Java/WASMでは外部Hostに委譲し、TEI専用HostやGo Runtimeを必須にしない。

MECEは任意の世界全体に対する完全性を数学的に証明したとは主張せず、**合意した概念宇宙Uとモデル記述形式Fの範囲での全域性・非重複性**、および**メタ特性の矛盾回避と合成の十分性**を別の検査に分割する。

### 23.2 最小検証票（今回の作業の次の段階）

| Case | 比較 | 期待・反例（すべてNOT RUN） |
| --- | --- | --- |
| **ORG-26** | 同一Personが雇用終了・再雇用/他社兼務 | Person同一性を維持しEmployment/Assignmentのみ更新。employee番号の一致/不一致をPerson同一性へ直接写像しない |
| **ORG-27** | 空席Position→複数Occupancy→交替 | 独立職位の意味が必要な場合のみData化。単純な所属の既存モデルを壊さない |
| **ORG-28** | 職位/所属は不変で業務権能Ruleだけ変化 | 業務の責任/候補判断を再評価、HostのGrantは別。変更されたRuleの受理が不明なら現在権能を確定しない |
| **ORG-29** | 同じ組織意味を組織図・日本語DSL・SQL構造説明・SHOへ投影 | 各Viewが同一のAccepted Sourceへ戻る。表示/IRが第二の意味正本にならない |
| **ORG-30** | Organization Profile/DSL Pluginを外した生成Target | 組織機能を含まない成果物に不要なRuntime依存を生まない。未対応Targetは能力不足として明示的に拒否 |
| **ORG-31** | Organization Pluginの標準Rule更新と案件独自の規則 | 意味受理・Template適用・実装更新を分離し、案件の未受理な自動書換えをしない |

優先：**P0 ORG-26/27/28**で概念の区別と合成規則をread-only小fixtureで検証 → **P1 ORG-29**で多表現の単一正本を確認 → **P2 ORG-30/31**でPlugin依存・受理境界を検証。既存の[#988](https://github.com/hat47x/tei-platform/issues/988)（DSL Plugin）、[#1019](https://github.com/hat47x/tei-platform/issues/1019)（拡張依存）、[#998](https://github.com/hat47x/tei-platform/issues/998)（業務Template）、[#1131](https://github.com/hat47x/tei-platform/issues/1131)（Dataset/Scenario）、[#2387](https://github.com/hat47x/tei-platform/issues/2387)（Query構造説明）、[#1124](https://github.com/hat47x/tei-platform/issues/1124)（Modeler）の担当に所有権を渡す。#2386は組織メタ概念の合成・禁止推論と反例のみ所有する。

## 24. 追加Owner未決（今回確定しない）

- **概念宇宙U**：企業一般・公共組織・共同事業など、MECEの必要十分性を検証する適用範囲。
- **同一性**：法人・部門・職位の分割/統合/改称、雇用と再雇用で継続する対象の条件。
- **規範の境界**：業務上の規範・職務分掌・権能の自動導出を許す組合せと、その根拠の受理主体。
- **Pluginと案件**：標準プロファイルの更新を案件へ再適用する条件、編集時の人的確認、分野固有Profileの分割。
- **長期の意味閉包**：既存Semantic Data/Relation/Ruleが想定する意味の範囲で足りるか。足りない場合の拡張はReference失敗の証拠に基づき別途判断。

**状態**：本節は計画・比較・期待票の更新だけ。概念空間のMECE成立、新Core kind、DSL/Plugin実装、Lean証明、Provider同値、実Host資格、業務Owner受理のいずれも完了していない。

## 25. 組織メタモデルの保存則と片方向投影（2026-10-30：他チャット横断）

### 25.1 メタレベルの概念を組み合わせても守るべき保存則

前節の構成文法（対象、関係、規則、出来事）と判別特性は概念を構成する候補である。ただし、**形式の組合せができることと、業務意味を保てることを別に検査**する。概念空間の必要十分性は単に分類の網羅だけでは検査できない。

| 保存則 | 内容 | 禁止する誤推論 |
| --- | --- | --- |
| **同一性保存** | Person、Org、Position、Assignment、Eventなどは、それぞれ受理された同一性条件で識別 | 同名、社員番号一致、同じ物理PKから自動的に同一業務対象とする |
| **依存関係の向き** | ある在任・雇用・所属は参加者や制度に依存し得るが、人物/職位の存在が必ずしもその在任関係に依存するわけではない | 退職でPersonを消す、空席でPositionを消す |
| **事実と規範の分離** | Fact/Relationが成立しても、義務・決裁権能・禁止・許可には別の規範的根拠が要る | `holds(position)`→`approve=true` |
| **変更と状態の分離** | ChangeEventの登録・承認と、指定時点の関係・公開組織版・外部Provider状態は別 | 発令を登録しただけで全テナントに反映済みとする |
| **投影の情報損失の明示** | 詳細Relationから単純Relationへ投影できても、逆算で消えた期間・根拠・主務/副務を補えない | `memberOf`から実体化Assignmentを根拠付きで創作 |
| **集合・多重度の保存** | 関係経路の列挙、DB Queryのbag semantics、配賦規則を区別 | `DISTINCT`によって業務的な二重計上を正したと宣言 |
| **意味受理とAuthority分離** | Source／Candidate／Accepted Rule／Host Grant／実Effectを別状態とする | AI案/検証PASS/Source byte一致を決裁権能・実行許可へ昇格 |

### 25.2 単純Relationと詳細Relationの可逆性を先に判定

例えば`Assignment A1=(Person=P1,Position=M1,Org=D1,valid=[2027-04-01,2027-07-01),主務,Source=S1)`がある場合、**所属とみなす規則が正式に定義され、対象時点とスコープが一致し、取得集合が完全**なら、`memberOf(P1,D1)`を導出して表示できる。

`projection(detail)=simple`は成立し得るが、一般には`inverse(simple)=detail`は成立しない。逆方向には、職位M1、任期、主務/副務、辞令Source、独立なAssignment IDという情報が不足する。UIが直接所属を編集した場合に黙って任期付きAssignmentを生成しない。対応不能は「詳細未決の業務関係」または明示的な導出・入力候補として残し、Owner受理を必要とする。

この片方向性はW3C Organization Ontologyの直接`memberOf`・`Membership`・`Post`の使い分け、およびOntoUML/UFOのmaterial relationとRelatorを区別する議論と整合する。ただし、それらの外部OntologyをTEIの意味正本として採用するわけではない。

- https://www.w3.org/TR/vocab-org/
- https://ontouml.readthedocs.io/en/latest/classes/sortals/relator/index.html
- https://ontouml.readthedocs.io/en/init-ontouml/relationships/material/index.html

### 25.3 概念をなくす試験と、不要な導出を禁止する試験

**ORG-32（NOT RUN）**：同じ`memberOf(P1,D1)`を、(a)期間のみの所属と、(b)特定職位への任命/主務/発令に由来する所属へ投影する。投影結果が同じでも元の詳細が異なることを示し、逆方向の無根拠な再構成を拒否する。**比較票は両者のSource/identity/validity/Owner状態を別行にする**。

**ORG-33（NOT RUN）**：関係`employedBy(P1,A)`が消滅し、同一人物P1の別会社への関係が開始した場合、Personの同一性が保たれ、雇用・配置だけが変化することを検証。外部社員番号の再利用や失効をPersonの同一性規則にしない。

## 26. 一つの最小業務事例を三視点で閉じる（手計算Oracle、TEI未実行）

抽象概念の一覧を増やす代わりに、**購買申請の承認候補を選ぶ一件**に限り、同じ意味対象のData/Function/Businessをつなぐ。全て合成データであり、以下の期待値は独立して人が導出した**仮のOracle**。TEIや実Hostでの評価結果ではない。

### 26.1 Data／関係の最小fixture

| 対象 | 内容 |
| --- | --- |
| Person P1 | 申請者。2027-06-30、2027-07-01ともD1へ所属すると仮定 |
| Organization D1 | 営業部 |
| Position M1 | D1の部門長という職位。P2からP3へ交替してもM1は存続するという業務仮説 |
| Occupancy A1 | P2がM1に在任。業務有効期間`[2027-04-01, 2027-07-01)` |
| Occupancy A2 | P3がM1に在任。業務有効期間`[2027-07-01, ...)` |
| Request Q1 | P1による購買申請。責任部署D1。テストの対象行 |
| Business Rule B1 | 申請の責任部署D1の部門長職位M1へ対象時点で在任する人を候補とする。ただし本人は承認不可 |
| Read set | 指定時点で対象の職位/在任/申請者関係について完全な集合を読めたかは、別の入力根拠。ここでは正常Oracleのみに完全性を仮定 |
| Host Authority | `P2`や`P3`の実行可能Grantは未仮定。候補になったことと許可は別 |

### 26.2 Businessの規則とFunctionの境界

1. **候補導出**（純粋な意味評価）：`Candidate(Q1,date,OrgRevision,RuleRevision)`を評価。時点、業務Rule、関係の完全性を入力へ固定する。候補0件、複数件、未取得、本人との一致、関係の競合を別の診断にする。
2. **機能側のバインド**（Smart Dataの論点との接続）：`purchase.approve`等のAction/Functionが、対象Dataに従属するRuleをどの拡張点で受けるかを検証する。**機能側の受け口**は必要だが、TEI Coreに`onBeforeCommit`のような名前や実行順序を先に追加しない。Function契約上の拡張点、参加Dataの対象選択、Rule ID/版、必要Read set、評価結果/業務拒否を**候補**として明示する。
3. **副作用確定**（実Host境界）：現在Principal/Resource/ActionのGrant、権限版、CommitまでのFence、実効果のReceiptを既存#1174等へ委譲。Smart Data Ruleが評価できても実行許可やCommit成功を意味しない。
4. **説明・シミュレーション**：Dataset/Snapshot/Scenario(#1131)で候補の期待値と変化を示し、複雑なQueryの構造は#2387のread-only Projectionで説明。実ProviderのCoverageとモデル上のOracleを混同しない。

**重要な不足**：`Data.Script`という文字列が既存`internal/semantic/model.go`にあっても、Smart Dataの機能側バインド受け口が実装済みだとは言えない。旧XFTableEvaluatorなどの密結合を再現しない。Dataに従属するロジックと機能契約の接合点は、DSL/PluginとCapability所有元で別途受入する。

### 26.3 意味の期待値と実行権限の不一致

| 変更前後の条件 | 手計算した承認候補（期待） | 現在の実行許可 | 言ってはいけないこと |
| --- | --- | --- | --- |
| 2027-06-30、R1、B1、完全集合 | P2 | 未確認 | P2なら必ずCommit可能 |
| 2027-07-01、R2、B1、完全集合 | P3 | 未確認 | P2の過去の在任が無効だった |
| 2027-06-30、R1、B1、P2のHost Grant失効 | P2 | 対象操作の許可を別途再検査。失効が対象なら拒否 | 業務規則B1や在任A1も失効した |
| 2027-06-30、R1、B1、A1の返却欠落 | **判定不能**（完全集合保証なし） | 検査対象外 | 部門長は不在、候補0人 |
| 2027-06-30、R1、B2（「部門長と経理責任者の二者承認」） | P2は部門長側の候補だが、経理責任者の根拠なしでは**最終候補集合は未判定** | 未確認 | B1の候補をB2の承認完了として再利用 |

Org Revision R1/R2がそれぞれ上記の在任関係に対応する公開版であることは、このfixture上の**仮定**であり、実装上の公開・一貫性・Snapshot Receiptの観測ではない。

**ORG-34（NOT RUN）**：R1→R2でP2→P3の候補切替え、Rule不変。Oracleの表示で正しい時点と公開版を必須入力にする。実Host認可は独立。

**ORG-35（NOT RUN）**：同じR1/B1でA1をProviderから返さないケース。取得集合の不完全性により候補なしと断定しない。#2387のCTE内中間行の説明があっても、Providerの集合完全性がなければ判断を確定しない。

**ORG-36（NOT RUN）**：A1/R1不変・Rule B2に差し替え。B2が要求する別の経理責任者に関するData/Relationが欠落しているときに、旧B1結果を最新の完全な決裁として表示しない。

## 27. 現行mainの静的確認と、未実装の境界（2026-10-30）

基準：`main 2503a25fee9ffa47592d47818c2bb35c0a2c50ab`。今回read-onlyで以下のソースを確認。**テストは実行していない**。

| 既存実装の観測 | このReferenceで利用できる範囲 | 今回の設計がまだ要求するもの |
| --- | --- | --- |
| `internal/semantic/model.go`の`Data`、`Relation`、`CandidateKey`、`FunctionalDependency`、`Validation` | 組織の対象、属性、単純Relation、業務識別候補とFDを構造的に保持する起点 | 期間付き配置・多項関係・主体/職位同一性・決裁規則などの汎用評価を実装済みとは言えない |
| `Relation`は`Target`、`Cardinality`（one/many）、`Keys`を持つ | 関係の参照先・一部の多重度/キー対応 | 制度依存、複数軸、時点、役割、多項Relationの意味契約は別途必要。安易にCore enumを拡張しない |
| `ValidationKind`は現行`positive`と`relation-unique`、`validationeval.Evaluate`はその評価器 | 不成立と技術的評価失敗を分ける基本境界がある | 決裁権能やSmart Dataの組織固有Rule実行器は現行`Evaluate`だけではカバーできない |
| `internal/application/model.go`の`Pattern`はData/Relation/Query/Capability参照を持つ | Functionと業務Dataの参照を明示できる基本形 | Data従属Ruleを機能のタイミングで結び付ける一般的Hookはこの型から確認できない |
| `internal/composition/registry.go`の`Contract`/`Provider`/`Assessment` | 契約・Provider候補とScopeを分ける基盤 | 候補の解決を実行認可/副作用許可と同一視しない。Registryの適格性はGrantでない |
| `docs/status.md`（2026-10-29） | 製品の現在地はReference実験・検証であることを明記 | 完成製品・汎用Modeler/Runtimeの存在を主張しない |

現行`Data.Script`文字列を「Smart Dataが実行時にFunctionへ自動注入される仕様」や「組織DSLが確定済み」と読み替えない。現行`Application.Pattern`の`Kind`を拡張し、新たな組織専用PatternをTEI Coreへ先行追加しない。

## 28. 依存チームへの最小引渡し（新実装の提案ではなく検証票）

| 既存担当 | 具体的な引渡し内容 | 成果・停止条件 |
| --- | --- | --- |
| #2386 組織メタ意味 | ORG-32〜36の意味区別・保存則、独立Oracle | 旧概念と詳細Relationの片方向性・権能推論禁止を説明できる。Owner意味受理とは別 |
| #1126 Data/Relation | Position/Occupancy/Assignmentを既存Data/Relationで表現できる範囲と不足 | Core変更なしで構造モデル化できるか。期間/多項/Identityが表せないなら不足を明示 |
| #988 DSL Plugin | 組織語彙・時点・Rule記述をDSL標準Pluginから意味モデルへ構築 | 新Parser/Core変更不要の最小圧力試験。未受理DSLを正本にしない |
| #1131 Dataset/Scenario | Q1/P1/P2/P3/R1/R2/B1/B2 fixtureの入力・独立期待値 | モデル上のexpectationと実評価を別欄にする。Provider/E2E未実行を明示 |
| #2387 Query Explain | 所属・職位・在任の段階別集合、欠落、NULL、複数候補の説明 | 読取構造の説明は実行可能SQLや集合完全性の証明ではない。現行D2拒否を緩めない |
| #1124/#1803 Modeler/SHO | Person、Position、Assignment、Rule、Function/Procedureを同一SubjectへNavigate | 組織図・テーブル・日本語説明のどれも第二正本にしない |
| #1174/#1043 Authority | 候補と実行認可・Commitを別に観測 | 失効の負例はHost側の試験で実証。現在の組織構造だけでGrantを出さない |
| Smart Data/Function接続の検討 | Data従属ロジックの対象と、Function側の明示的なバインド受け口 | X-TEAの旧密結合を再実装せず、純粋評価・業務拒否・技術失敗・実Effectの責任境界を先に確認 |

**優先順の更新**：P0：ORG-32 + ORG-34 + ORG-35（表現の片方向性・時点・集合完全性）→P1：ORG-36（Rule-only差分）→P2：Data従属Rule/Function拡張点とHost Authorityの接続。Caseを増やしてもテスト実装済みとは扱わない。Owner判断待ちの状態を維持する。

## 29. P0検証を絞る：組織モデルの合成・最終状態・説明（2026-10-31）

### 29.1 これ以上のケース追加より、二つの検証を実行へ移す

ORG-01〜36、ORG-Q1〜Q3は網羅候補の**設計台帳**であって、36件の実証達成を意味しない。最初の価値確認は以下の二本に絞る。各既存Issueで実施済みの部分を再実装しない。

**P0-M（Meta/Model、組織側の責務）**：既存ORG-32/34/35の小データをもとに、同じ`Person P1 / Position M1 / Occupancy A1 / Request Q1 / Rule B1`を、(a)直接Relation、(b)実体化Assignment、(c)職位/規範/時点、で**同じ基本Data/Relation**から構成する。構造として表現できない要素・意味的に未評価の要素・未受理の業務前提を別々に記録。最初はread-onlyな説明＋独立手計算Oracleで十分とし、組織用の新Core kindやUIを先行しない。

**P0-V（Validation stability、Function/Host側へ引き渡す）**：業務評価時の状態と**同じトランザクションの最終状態**が異なるとき、`P(S_checked)`から`P(S_committed)`を推論してはならない。#1129のFS-1と#1174のV（Final Post-Image）のOwnerに、**組織側の一つの具体例**を提供する。#2386内に第二Runnerや全Rule再評価機構を作らない。

#### P0-Vの合成反例（新しい独立Issue/Case IDではなく既存ORG-34の補助fixture）

2027-06-30の固定ルール`B1`：「申請Qの責任部門の部門長職位を保持する人物が承認候補。ただし申請者本人は不可」。独立した手計算の前提：
- D1営業部、部門長職位M1の在任者はP2。
- D2管理部、部門長職位M2の在任者はP3。
- Q1の申請者はP1、初期の責任部門はD1。
- 対象の部門・職位・在任・申請者の固定Datasetを**テスト内では完全と仮定**。実Providerの保証ではない。

| 手順 | Q1責任部門 | 承認実行主体 | 意味上の期待値 | 注意 |
| --- | --- | --- | --- | --- |
| S0・初期 | D1 | P2 | 候補として適合 | Host Grantは別 |
| S1・事前評価 | D1 | P2 | `B1(S_checked)=true` | この評価がPASSでもEffectの許可でない |
| S2・同一Tx内で後続Update | **D2**へ変更 | P2 | 現在のD2責任者はP3なので**P2による承認は不適合** | 評価後の自己書込みで入力が変化 |
| S3・検査なしに承認を書き込みCommitした場合 | D2 | P2 | `B1(S_committed)=false` | CAS/Authority/Receiptが正しくてもOwner Rule違反となり得る |
| S3'・最終状態を守る実現 | D2 | P2 | 最終状態検査または同等の不変条件保証により拒否/差戻し | 技術失敗/業務拒否/効果不明は分ける |

この反例で、最終状態の業務条件を担保する方法（最後の関連Mutation後の再評価、書込み条件、DB制約、変更しない契約等）は**Owner RuleとAdapter/Provider能力に依存**する。すべてのRuleの無条件再計算を標準義務にしない。Org Revisionや外部人事DBと同Txでない場合は、同じDB Transactionを使ったことだけで組織Snapshotの安定性を宣言しない（#1708）。

### 29.2 「候補の選択範囲」と「実行対象」の別の穴

#1174の2026-10-31更新で指摘された、Capabilityの抽象的Grantと個別業務対象への許可の不一致を、組織承認にも適用する。例えば`approve`というCapabilityへのGrantがあっても、具体的な`Q1`申請・所属D1・決裁金額に対する許可は自動では成立しない。Ruleの評価対象集合`L`、取得された集合`R`、実際にEffectされる対象`E`、Host Grant scopeを同一視しない。

- 意味上の`L`は案件のRule/選定条件で定義し、通常は閉じたDatasetで期待値を比較。明らかな部分取得があるときだけその限界を反映する。
- `R`の構造的に正しいパース/Query Lineageは`R=L`を保証しない。#2387のQueryのScope/Source occurrence誤結合リスクが解決されるまでは「Full」表示も根拠不足の可能性がある（静的仮説、実測未確認）。
- `E`は実際に更新される受注/申請等の**対象識別**とAuthority Scopeに対応させ、従来Capability Grantがその範囲を保証しているかを#1174のAdapter側で検査。組織の所属から認可Grantを自動生成しない。
- V（Owner業務Invariant）、K（Receipt/Commit）、O（独立業務状態）を別々の証拠として残す。Kが確定してもV/業務完了は未確認となり得る。

### 29.3 業務規則の改版を跨ぐ再送：過去のEffect≠現在の意味適合

#1174のSR-1/SR-2の既存差分を組織側で再実装せず参照する。
- R1期の所属/決裁Ruleで確定したOperationのReceiptをR2期にLookupしても、それは**当時のEffectに帰属する記録**であり、R2の規則に再適合したという意味ではない。
- R1のReceiptが無く、R2期に同じOperationIDを再Submitすれば、現在実装によっては異なるRuleで初回Effectとなる可能性がある。「元試行の回復」と表示しない。未確定外部Effectと`NotRecorded`は別。
- 新しいReceipt schemaやOutcome enumを#2386で追加せず、Accepted Rule/Org revision、実行したartifact、Operation/Receipt、独立Observationの**因果辺を持つこと**を受入条件の候補とする。

## 30. P0記録票と責務引渡し（2026-10-31）

### 30.1 最小記録票：必須の列とEvidence区分

| 観測列 | 入力／出典 | 期待／実際の区分 |
| --- | --- | --- |
| Canonical Subject | Person/Position/Assignment/Q1のIDとScope | 期待の対象対応、実解決の有無 |
| Semantic Accepted | 組織メタProfile、案件Rule B1、Ownerの意味判断と版 | 未受理なら未受理と表示 |
| Data selection | 取得集合R、業務対象Lの定義と閉じたFixtureの仮定、Snapshot | 期待・実取得・未取得を分離 |
| Evaluation | Function/Operationで選んだRule、Binding位置、検査したState | 手計算OracleとTEI Evaluator実測を別欄 |
| Mutation | S_checked→最後の関連Mutation→S_committed/post-image | Tx構造だけで最終Invariantを証明しない |
| Authorization | 実操作者、Q1個別対象、Tenant/Action/Resource、現在Grant | 組織候補表示と現在の許可は別 |
| Effect & recovery | 実Commit、Receipt、Lookup、独立観測、再実行時の意味版 | Committed/Replayed/Unknownと業務完了を分ける |
| Representation | 組織図、DSL、SQL Lineage、SHO文書の参照先 | 同一Subjectへの対応は実測で確認する |

現段階では、この表をそのまま新しい公開schema・証明Receipt・UI必須項目と決めない。既存Issueのログ・Fixture/Scenario/Source witnessの**参照を並べる受入票**である。

### 30.2 先行条件・停止条件・分担

- **P0-M（#2386→#1126/#1131）**：既存`semantic.Data/Relation/Validation`と固定Datasetだけで直接所属/関係実体化/職位交替を表し、必要時だけ独立なConstraint評価器の不足を記録。**完了条件**はどの情報が保存され、どれが逆投影で失われるかを具体物で説明できること。
- **P0-V（#1129/#1174）**：#1129既存FS-1最終状態反例を優先し、組織Q1/D1→D2例は意味の差分としてOwnerへ渡す。**停止条件**は実装のどの時点で最終`P(S_committed)`が保証されるか説明できないこと。組織側でDriver/Runnerを改造しない。
- **M0 Query（#2387）**：synthetic Result→IR と native SQL→worker→Result→IRの実測を区別し、別Scopeの同名alias/自己JOINを誤った物理出現箇所に束縛しないことを先に検査。Providerの部分取得も別。
- **P1 表現（#1124/#1803）**：同一Semantic Subjectから組織図/配置一覧/SHO設計書へNavigateするread-only Reference。数式のKaTeX組版・UIの外部制御(#2391)は任意の表現補助で、受理根拠や新しい認可経路にしない。
- **P2 再利用（#2390/#988）**：組織Semantic Profileのうち外部製品が独立に使えるContract/Fixtureを切り出せるか。C0契約利用とC1実Provider実行を区別し、WIT/MCP/Go/専用Hostを標準必須としない。
- **変更統合Gate**：本計画の基点mainは2026-10-30時点`2503a25...`であり、2026-10-31の参照mainは`4325ca79a52bf0d576db6fb4027bdc516b1023fd`。旧基点に基づく静的実装分析を新版の実装済み事実へ流用しない。Draft PR #2389のbase更新・マージは、通常の衝突/差分確認とレビュー後に判断する。GitHub Actions常時実行・全リポジトリ健康診断を再開条件にしない。

### 30.3 当面の判定

**観測**：既存mainの`internal/semantic/model.go`はData/Relationと`positive`/`relation-unique`のValidationを持つ。現mainの`internal/security/effectcommit/commit.go`は同Tx内のAuthority/Receipt/CAS/Commitを持つが、任意の業務上の`P(S_committed)`を一般保証するものではない。#2387にはQuery出現箇所を誤束縛し得る静的所見があり、実際のGo/worker回帰結果は未取得。

**未実行の予測**：組織Q1例に対する最終状態違反の反例、read-only組織意味投影、版跨ぎの実Operation照合。

**提案**：さらに多くのORGケースを増やす前に、P0-M/P0-V二つの最小Referenceで「意味の区別を保存できるか」「最終状態で意味が破綻しないか」を観測する。

**Owner未決**：組織の同一性・時点・Rule改訂の進行中案件への適用、個別申請における責任部門変更の許容、承認者選択の時点、対象集合の範囲/空集合の意味、最終状態で維持する不変条件、代理権能/個別対象Authority。

## 31. 横断論点をP0-M・P0-Vの停止条件へ統合（2026-10-31追補）

本節は§29〜30で選んだ**二つのP0 Referenceを実行しやすくするための受入条件**であり、さらに別のORG Case IDや新しいTEI Core schemaを追加しない。2026-10-31の再照合mainは`1e8d3031aee7881bf6907f7774c9dba7a438e11e`、本書は旧mainからのDraft branch上にある。以下の静的観測は、確認したソースに限る。

### 31.1 「Domain」「型」「値域」を組織のメタ概念と混ぜない

他チャットでの命名決定に合わせ、**Domainは企業・組織・技術・自然現象等を含む意味の対象領域**として用いる。属性が取り得る単独の値集合を一般に`Domain`とだけ呼ぶのは避け、**Value Domain / 値域 / 値制約**とする。

| 異なる層 | 例 | 区別の根拠 |
| --- | --- | --- |
| Domain / 対象領域 | 組織・企業というドメイン | 意味・規則を調べる対象。Businessに限定しない |
| Meta concept / 概念形成の規則 | 同一性を持つ対象、地位、関係、規範、変化、文脈 | 個別の部門名・職位名に依存しない構成原理 |
| Semantic Type / 意味型 | 部門識別子、職位識別子、雇用先識別子 | 値表現が同じ文字列でも意味的に統合できるとは限らない |
| Value Domain / 値域・値制約 | 「主務/兼務」の許容値、適用日付範囲、社員番号の書式 | 許容値を検査する。識別・業務権能・適用制度をこれだけで確定しない |
| Instance / 事例 | A社、部署D1、職位M1、人物P1 | 受理されたモデル上の特定対象・関係 |
| Physical Representation | 社員番号列、DB型、UIのID/表示名 | 意味型・業務同一性の代替ではない |

**P0-M停止条件**：`DepartmentID`と`PositionID`がともに文字列として表現できても、それらを同じ意味型と認定する根拠にはならない。組織概念を「単一属性のValue Domainの一覧」に還元した、または意味型名から法的/組織的意味を推測した場合は、意味の合成が成立したとしない。意味型の統合・再編は既存#1806へ委ね、組織Profileの側で第二のType体系を作らない。

### 31.2 P0-M：同じ対象に対する異なる記述形式の合成を検査

比較対象を**同一Subject**に固定する。例えば、`Person P1`、`Org D1`、`Position M1`、`Occupancy A1`、`Rule B1`、`Request Q1`。以下は実装の新フィールド名ではなく、検査の意味条件。

1. **構成**：直接`memberOf(P1,D1)`と、根拠を持つ多項`Assignment`をData/Relationで記述。後者の意味を前者へ投影するとき、必要な時点、対象、関係型、集合完全性を明示する。
2. **情報損失**：詳細Assignment→単純Relationでは、根拠Source、職位、任期、主務/兼務比率、在任IDが失われ得ることを一覧化。逆向きで情報を補完しない。
3. **変化**：`M1`の在任者がP2→P3へ交替しても、職位の業務同一性が存続するという**案件仮説**を比較。別の制度では職位自体を廃止する可能性を残す。
4. **規範**：`B1`（部門長一人を候補）と`B2`（二者承認）を、Position/Occupancyとは独立に変更できるか。Rule変更をGrant更新や業務完了と同一視しない。
5. **表現**：組織図・表・DSL・SQL構造Explain・SHO文書は同一Source/Subjectへの投影。native SQLのQuery-IRや表現上のaliasからPerson/OrganizationのSemantic identityを創作しない。

**合格扱いの最小条件**：「保存された意味」「投影で失われた意味」「既存TEIで未表現の意味」「業務Ownerによる未受理」を別々に示せること。美しい組織図の生成、型の一致、byte一致だけでは不足。現行`internal/semantic/model.go`にはData/Relation、Type alias、業務キー/FDと限定Validationがあるが、これを組織Profileの完全な動的Rule evaluatorとは見なさない。

### 31.3 P0-V：業務時点の切替と、状態変更の競合は別

§29のQ1責任部門D1→D2という**同一Tx内の後続更新**による反例に加え、データが変わらなくても時点が変わる反例を同じP0-Vの補助条件とする。

`2027-06-30 23:59:59`では職位M1の在任者P2、`2027-07-01 00:00:01`ではP3であるとする。Q1の事前候補はP2だったとしても、「承認実行時の組織関係を使う」という**Owner受理済みのRuleがある場合に限り**、発効境界後のP2による確定を再検査する必要がある。逆に、「申請受付時点の候補を案件完了まで固定する」というRuleも選択肢として有効であり、TEIが勝手に前者を既定としない。

**四つの異なる時点/版を混ぜない**：業務上の適用時点、データが記録・訂正された時点、参照した組織/Ruleの公開Revision、実行時Grant/権限版。必ずしも一つの全域Revisionとして整列していない。跨Providerの完全に原子的な切替も前提としない。

| 補助条件 | 検査対象 | 停止条件 |
| --- | --- | --- |
| **後続Mutation** | `P(S_checked)` vs `P(S_committed)`、同一Q1の責任部門D1→D2 | 最終Post-ImageでB1の不変条件が保証できないのにCommit成功を業務上正しいとする |
| **業務有効日の切替** | 同一Q1でP2→P3、Ruleで定める評価時点と有効な組織版 | 申請日/検査時刻/Commit時刻のどれを採用するか未決のまま承認者を確定する |
| **Ruleのみ改版** | 組織R1不変、B1→B2、進行中案件への適用 | 古いB1の候補・ReceiptをB2適合として再利用する |
| **Grantのみ失効** | 組織/Rule不変、Host Grant A1→A2 | 業務上の候補を実行許可として扱う |
| **Provider部分取得** | 業務対象Lと返却R、対象scope/鮮度/完全性 | `checkAll(R)`の成功を`checkAll(L)`や「候補が存在しない」の証明にする |

組織関連Sourceが外部HR/IdPなら、DB内の`Q1`更新に同一Txを使っただけではSource read-setの鮮度/完全性を保証しない。逆に通常の0件/NULLをすべて「不存在の数学的証明問題」に置き換えない。**閉じたDatasetやProviderが保証する範囲内**での0件/NULLの業務意味はOwnerが規定し、通常の負例テストで確認する（#1131/#2387）。

### 31.4 Script/低水準経路ごとの保証範囲を明記する

他チャットで明確化したTEI Scriptの公開範囲を、この組織承認の最終状態チェックに反映する。

| 書込み経路 | 許容する設計方針 | Q1の組織/決裁不変条件について言えること |
| --- | --- | --- |
| **標準Function/Smart Data binding** | #1129で、Pure Rule・before-write・same-Tx・post-commitを区別する。既存Hostに必要な保証を委譲 | 最終Post-Imageでの業務不変条件を保持する設計/試験が必要。Bind/Evaluate成功だけでは未保証 |
| **開発者・管理者の信頼済み低水準Script** | 開発環境で開発物に広い制御権を認め、生SQLや低水準Tx利用を一律禁止しない | 低水準操作が標準FunctionのGuardを通ったとは推測しない。製品側が保証する検証範囲と、Script作者が責任を負う範囲を明示する |
| **利用者向けMacro/制限付きScript** | 明示されたCapability/Service ContractとScopeだけを公開する候補 | 委任された機能を使っても個別Q1の判断・Grantを独自発行しない。Guard迂回経路や低水準更新権を既定で公開しない |

**停止条件**：標準FunctionでP0-VがPASSしても、別の書込み経路でQ1責任部門を変更できる場合に、「全ての更新経路で組織Rule不変」と宣言しない。全経路で不変条件を保つ必要があるか、どの経路は作成者・運用者の責任とするかはOwner判断。開発環境の開発者権限と、配備後の本番Host Authorityを同じものとはしない。

### 31.5 証拠/状態の型を増やさず、受入票に区別を残す

実行状態は、(a)構造表現可能、(b)ルール評価可能、(c)最後のMutation後でも業務不変条件を保てる、(d)現在Authorityで実行可能、(e)確定した副作用を観測した、(f)Ownerが意味を受理した、に分ける。これらは**評価観点**であって、新しい`status` enumやReceipt schemaの提案ではない。

独立した`P(S_committed)`の検証根拠が不足すれば、既存の`effectcommit`でAuthority/Receipt/CAS/Commitが扱われていても、その成功を最終業務Invariantの証明としない。Receiptは当時確定した効果の記録であり、現在のB2/組織R2に再適合したことの証拠ではない。副作用と業務上の完了判定の差は既存#1174/#1129/#1119の記録へ委ねる。

## 32. 最小引渡し票：まず二本のP0で観測するもの（追加Caseなし）

| レーン | 固定入力と最小操作 | 必要な観測/比較 | 受入前の停止条件 | 既存Owner |
| --- | --- | --- | --- | --- |
| **P0-M1** | P1/D1/M1/A1・直接所属と実体化配置を、同一Subject IDに束縛した構成案で対照 | どの基本Data/Relation/Ruleで表現できたか、詳細→単純の情報損失、逆方向の未定義項目 | 失われた発令・任期・関係IDを推測補完、Semantic Typeを値域と混同 | #2386→#1126/#1131 |
| **P0-M2** | R1/B1とR2/B1、R1/B2の二差分を独立に表示 | 人物/職位/在任/規範のうち、何が変化したか。Source→投影のtrace | 組織/Ruleの改訂を既存案件へ無受理で適用、業務候補を認可に自動昇格 | #2386→#1126/#1124/#1803 |
| **P0-V1** | Q1責任D1→D2をB1検査後・同一Txの後続Mutationで変更（§29） | 事前判断と最終Post-Image、Business Denial/Execution Error/Commit Uncertain、独立DB状態 | 最終`P`が不成立でも合法な承認確定として扱う。確認不能なら未保証 | #1129/#1174 |
| **P0-V2** | 有効日切替とGrant失効、通常Function/信頼済みScript/Macroの三経路を**同じ契約観点**で比較 | Ownerの評価時点、各経路で成立するGuard/Host義務、未実行経路の明示 | 時点未決や迂回可能な経路があるのに全経路・全時点で保証済みと断言 | #1129/#1174/#1043 |

**出力の最小列**：入力Source/Revision/時点、Canonical Subject、対象集合Lと取得集合R（完全性の根拠付き）、採用した意味Rule/Source、Oracle期待値、実Evaluator観測、最後の関連Mutation、Authority/Effect evidence、許容・拒否・不明/未実行、Owner未決事項。人事・個人情報は合成IDのみで記載。

**先行順**：P0-M1で「何が表現でき、何が失われるか」を独立に記録 → P0-V1は既存#1129/#1174の最終状態試験に**組織固有の差分を渡す** → P0-M2はread-only投影 → P0-V2は時点/経路の保証範囲を受入で分類。いずれも既存のDataset/ScenarioとGuard/Testを再利用し、#2386内に第二のSQL Worker、Validator、Auth Engine、実行Hostを設けない。

**今回の実施状況**：設計文書の追記とGitHubの現行main静的照合のみ。テストコード、実Provider、実DB、Script/Macro各経路、実行時刻切替、Owner意味受理は**NOT RUN / 未受理**。見通しを正式な保証や「すべての組織に対するMECE成立」へ昇格させない。

### 32.1 P0-Mの観測同値・関係の導出可能性を明示する（2026-10-31、採用前）

**一つの技術的区別**：「詳細な関係をDataとして実体化できること」と「その関係が単純な所属を**意味的に含意すること**」は別。後者にはOwnerが受理した**導出規則**が要る。

最小の合成事例：
- `D1` は部門、`M1` はD1に置かれる職位、`P2` は人物、`A1` は`P2 occupies M1`という2027-06-30時点の配置。これだけでは、`memberOf(P2,D1)`の**業務上の意味**を確定しない。例えば外部委託者に在任・代行を認める組織では、職位占有から在籍所属を推論できるとは限らない。
- Owner受理済みの橋渡しRule `occupies(P,M) ∧ positionIn(M,D) ∧ eligibility(P,M,D,C) ⇒ memberOf(P,D,C)` が存在し、`C=(有効日,制度/組織軸,Rule版,Source/取得scope)`の必要条件を満たしたときだけ、当該Scopeでの単純Relationを**派生表示**できる。Ruleに存在しない条件を推測で追加しない。
- 複数の詳細配置`A1={P2,M1,D1,期間T1,根拠S1}`と`A2={P2,M2,D1,期間T2,根拠S2}`は同じ単純`memberOf(P2,D1)`へ投影され得る。したがって投影は一般に**多対一**であり、単純Relationから職位/期間/根拠/配置IDを逆構成できない。

ここでの受入は、案件が従来利用していた**承認済み観測集合Q**（例：指定時点の直接所属表示）に対する旧モデルと新モデルの観測値が一致する、という**限定された観測同値**とする。数学的に書けば`∀q∈Q, ∀c∈C_test: q(M_old,c)=q(M_new,c)`が対象である。`C_test`を代表fixtureに限定した評価なら**実世界の全時点/全業務での完全同値ではない**。新しい職位・在任・権能Queryまで旧単純モデルと等価とは主張しない。

**最小P0-Mの正負観測**：①受理済み橋渡しRuleと完全な合成Datasetで同じ所属を表示、②橋渡しRule不在なら派生所属を断定しない、③二つの詳細配置が同じ所属表示へ畳まれても逆構成を拒否、④期間終了・制度軸切替では対象文脈を再指定、⑤`DepartmentID`と`PositionID`の同じ基底文字列から同一対象を導出しない。評価不能・Source範囲不明は**検査票の未判定**として記録し、既存`Validation`へ未採用の新Outcome enumを追加しない。

### 32.2 P0-Vの最小依存閉包とOwner-write Coverage（既存#1129の保証責任を再利用）

#1129の[Data-attached Rule / Owner-write Coverage CV-2](https://github.com/hat47x/tei-platform/issues/1129#issuecomment-6535115011)を踏まえ、組織側が定義するのは**業務規範B1の評価に必要な意味依存集合**だけに絞る。これを既存Function/Providerに渡す契約上の入力候補とし、第二のRuntime/Enforcerは作らない。

`B1`（Q1の責任部門の有効な部門長在任者を候補とし、申請者本人を除く）の依存候補：
`Deps(B1)={Q1.responsibleOrg, Q1.applicant, PositionIn(M,D), Occupancy(P,M,valid), 受理された候補選定Rule版, Ruleが採る評価時点/組織軸, 取得集合の必要範囲}`。

- **評価時点が固定でない場合**、データが一切更新されなくても、業務有効日の境界を跨ぐだけで評価結果が変わり得る。時計・有効期間は「書込みの有無」と独立した影響要因。
- **間接的なEffect**：`Function approve(Q1)`の事前判定後、別の`Function transferResponsibility(Q1,D2)`や下位Capabilityが`Q1.responsibleOrg`を更新した場合、同Txであっても`B1(S_checked)`を`B1(S_final)`へ昇格させない。
- **無関係な更新**：たとえば`Q1.memo`だけ変更し、Ruleが参照する全依存・時点が変わらず、対象集合の同版完全性を確認できるなら、当該更新だけを理由にB1の無条件再評価を義務にしない。
- **依存不明**：Scriptや未解析SQLの間接更新範囲が解決できないとき、`Deps∩Writes=∅`を立証したことにはしない。未判定と記録し、保守的な実施方式は#1129 Owner/Providerが決める。

**判定の原理**：Owner Ruleが最終Post-Imageで真であることを要求する場合、必要な書込みの依存閉包と時間境界について、(a)最終関連Mutation後の再検査、(b)対象を守るProvider/DB制約・条件付き書込み、(c)関連Mutationが最終検査後に起こらないと保証できるOwner Actionなど、**実装が実証した方式**によって成立させる。これは概念上の代替方式であり、全アプリ・全Providerに既定の再検査/DB機構を課すものではない。

**Function-use Binding と Owner-write Enforcementを別行で記録**する：
- Function-use：利用者向け画面、Function内のプレビューや候補表示にB1を適用できたか。
- Owner-write：Owner管理下の**正当な書込み入口**（別Function/API/子Capability/間接更新を含む）から、保存対象とRule適用Scopeに対する最終の必須規範が保証されるか。

既存Providerが対象入口を保証できる範囲を実証することと、外部の未管理の生DB書込みが絶対に存在しないことの証明は別。Trusted Scriptの広い能力は許容し、どの更新経路が**covered / uncovered / unknown**かを受入票に残す（新公開status enumではない）。

**同じQ1を使う最小対照（いずれもNOT RUN）**：

| 比較 | Rule依存への変化 | P0で観測すべき判定 |
| --- | --- | --- |
| F1：候補評価後、Q1のメモのみ修正 | 既知の依存に交差なし | 不要な全Rule再評価なしに整合性を説明できるか |
| F2：候補評価後、別Functionが責任部署D1→D2を変更 | `Q1.responsibleOrg`が変わる | `P(S_final)`の再保証なしに承認を確定したなら不適合 |
| F3：関係・Rule版は不変だが、業務有効時点を跨ぐ | 時間依存が変わり得る | Ownerの評価時点規則が未決なら最終候補を確定しない |
| F4：非管理のTrusted Scriptが同じ対象を直接更新 | Providerが管理しない経路 | 標準FunctionのPASSを全書込み経路の保証と表示しない |

この行列は#1129 FS-1/Owner-write Coverage、#1174 Effect Fence/TS-CUT1、#1131 Scenarioを**参照する組織用の意味差分**に限定する。Commit/Receipt/rollbackの結果分類、新Validator/Function Hook API/Source Registry、Leanによる不存在証明を本Issueで設計・実装しない。

### 32.3 現行mainの静的照合と最短の証拠収集

2026-10-31の参照main `65e64bd77fd7627258e15721ab20770162f7fe4c`で`internal/semantic/model.go`のData/Relation/CandidateKey/限定Validation、`internal/security/effectcommit/commit.go`のAuthority確認・WriteResource/SaveReceipt/CommitのTransaction契約を確認した。ここから「組織Profileの橋渡しRule evaluator」「全Owner経路の最終Post-Image強制」「業務有効日のCommit直前再評価」が**実装済み**とは推論しない。PR #2404は意味型Split候補のDraft設計で、組織固有の型再編機構が現在完成していることを意味しない（#1806）。

**次の実行で収集すべき最小証拠**：同一モデル/固定合成Dataset/Rule IDと版/指定時点/Source scope、旧/新の選択したQuery結果と失われる属性、F1/F2の順序と最後の関連Mutation、独立Oracle、実Evaluator結果、Owner-writeの保証対象入口、実Provider/Hostの有無。モデル上の期待・実行・Owner受理をそれぞれ別列にする。

**作業状態**：今回の追補は設計案と現行main静的比較まで。P0-M/P0-VのfixtureやFunction連結を実際に動かしたこと、完全なMECE証明、Ownerの業務意味受理、現行mainとの統合を主張しない。

## 33. メタ概念空間を一般Data Facetと接続する（2026-11-01：スコープ拡張）

**発展の方向**：既存P0-M（組織の意味と関係投影）・P0-V（最終状態の必須規範）は、実証を始めるための**小さな検証単位**とする。一方、製品要件、標準Organization Profile、Issue、比較対象、適用分野の探索には人為的な上限を設けず、#2493/#2495のAI大量並列開発・メタ概念空間の方針と同期する。探索を縮小するためにP0を使わない。

### 33.1 TEIの一般メタ空間との関係

[TEI #2495](https://github.com/hat47x/tei-platform/issues/2495)では、プログラミング言語の単一型階層を基準にするのではなく、**何を指すか／どう構成されるか／数学的性質／量・単位・時空間／利用・観測／Targetへの実現**というメタレベルの質問を分離し、複数のfacetと多重上位概念を許す案が検討されている。組織メタモデルはこの一般構造の**Domain専門化**として位置づける。

| 一般メタ空間での関心 | 組織に固有の構成要素・facet | 絶対に同一視しないもの |
| --- | --- | --- |
| **対象の同一性** | Person, Legal Entity, Organizational Unit, Position, Collaboration, Agent | 社員番号＝Person ID、法人＝Tenant、ログインPrincipal＝自然人 |
| **構成・Relation** | membership, occupancy, employment, reporting, control, delegation, collaboration; n-ary assignment | SQL JOIN＝受理済み業務Relation、二経路＝二組織 |
| **位相・グラフ性質** | 人事階層の木、マトリクスDAG、提携ネットワーク、行為の承認依存グラフ | Tree型を独立な組織Core kindと固定、全グラフに同一循環制約 |
| **規範と意思決定** | accountability, obligation, prohibition, business decision right, conflict-of-interest | role/occupancy＝Host Grant、候補選定＝実行の許可 |
| **時間/制度の文脈** | valid time, recorded time, org axis, jurisdiction, policy revision, change event | 現在のシステム時計＝業務上の有効時点、同値の全域revision |
| **数量・集合** | FTE、兼務比率、予算配賦、multi-parent到達経路、集計grain | 割合の合計が1とは限らない、Relation bagの経路数＝組織数 |
| **認識・証拠** | Source identity、未確認Mapping、Ownerの規程受理、表示可能範囲 | 外部人事Sourceの取得＝事実の受理、証拠byte一致＝権限取得 |
| **物理実現** | RDB、JSON、Directory/SCIM、.NET/Java/WASM、組織図、SHO | 物理SchemaやWIT/MCPが組織意味の正本 |

多重上位概念は、`is-a`（必要な同一性・制約の包含）、`has-facet`（独立の観点）、`acts-as`（文脈上の役割）、`composed-of`、`represented-as`、`implemented-by`を区別した**意味付きエッジ**として検討する。例えば「法人Aが企業グループの一員であり、契約主体であり、共同事業の参加者でもある」ことは、同じ対象に複数facet/Relationが成立するという意味であって、自動的にGo/Javaのmultiple inheritanceや型変換を要求する意味ではない。

**MECEの検証対象**は各観点が担う意味の責務、構成に必要な情報、推論の許容条件。実際の対象が複数の意味facetを持つことは正常である。規範/組織構造/認可/証拠は複数段階で関係するが、一つの曖昧な`authority`へ畳まず独立の正本と責任を識別する。

### 33.2 ユーザー・AI・組織主体の「行為」を分解する

Organization Profileが対象にする`Agent`はPersonに限らない。法人、外部委託組織、明示的に承認されたサービス主体、AI Agentも業務上の行為の参加者になり得る。**Actorの分類と、実行のPrincipal/権限主体の同一性は別**に扱う。

| 問い | 参照概念 | 組織Profile側で必要な区別 |
| --- | --- | --- |
| 誰が実際に操作したか | Invoker / Runtime Principal | 認証・Hostによる証明を要する |
| 誰のために行ったか | Represented party / On-behalf-of | 被代理者・組織、関係の有効性 |
| 誰が判断の責任を持つか | Accountability holder / Decision Owner | 制度・規則に由来する業務意味 |
| 誰が作成・配置・呼出しを認めたか | Author / Publisher / Invoker policy | Source/承認版/対象/期間/委任元を分離 |
| 何をどこまで任されたか | Delegation / Service Contract scope | Action, Resource, Context, Expiry, Revocation、必要な職務分掌 |
| どの操作が実際に許可・確定されたか | Host Grant / Effect / Receipt / Observation | 現在Grant、個別対象、最後のMutation、実確定は別 |

「AIエージェントが部門の代理として購買候補を作る」「人がその候補を承認する」「外部Hostが購買を確定する」は三つの異なる出来事と責任。役割facetや組織規程は提案・判断候補を作れるが、Host Grant・Token・秘密・更新権を自己発行できない。実行Targetが異なるときは外部Hostの実保証を明示する。

### 33.3 メタ区別は標準構造の設計原理でありPlugin作者の記述義務ではない（2026-11-01 Owner明確化）

**メタレベルの分類・facet・構成文法は、主としてTEIの標準データ構造を設計・発展させるための内部的な整理**である。通常の案件設計者や標準/独自Plugin作者が`is-a`、`has-facet`、同一性保存則、Rigidity等のオントロジー概念を理解・宣言してからDataを利用する設計にはしない。Profileごとに専用の上位オントロジーや全facetアノテーション、特別なメタDSLを記述することも基本要件ではない。

**通常の開発者の作業**は、すでに利用しているTEIの標準Data/Field/TypeRef/Relation/Key/制約/Operation/Ruleの組み合わせを使って、必要な意味と関係を宣言すること。例えば「部署」「職位」「在任」「所属」「有効期間」を既存の標準構造へ定義する。背後のメタ整理は、これらの構造がなぜ同じ抽象で扱え、どう接続できるかを説明し、標準構造を拡張するときの重複や概念の衝突を避けるために使う。

**後から効いてくる効果**は、標準UI/Operation/Query/Studio/SHOなどの一般Consumerが、共通構造に既に定義されている情報を利用できる点にある。特定組織PluginがUIフレームワークの内部事情を知らなくても、標準構造に合致したモデルから一般画面・編集操作・可視化候補を構成できるようにする。次は**推奨候補であり、現時点で実装済みの動作を意味しない**。

| 標準Data側で得られる構造的事実 | 標準Consumerによる利用候補 | 推測で付加しない業務意味 |
| --- | --- | --- |
| Entity/Field/Key/Value Constraint | 一覧、単票、入力・選択・Validation表示 | フィールド名から権限や必須業務手順を創作 |
| Relationの1:N・N:M／参照先ID | 親子一覧、明細Block、関係選択、Graph表示 | JOINしただけで雇用/直属上司などの業務関係を受理 |
| 親子Relationとその軸／循環制約 | Tree/Graph、展開ナビゲーション、複数経路の可視化 | あらゆるParent関係を人事階層・権限継承と断定 |
| 期間・時点の明示的な型付き関係 | as-of検索、期間選択、Timeline/Gantt候補 | 任意の日付列を発令日・業務有効日へ自動認定 |
| Declared Operation/Ruleと必要なContext | 標準CRUD/Command UI、確認・結果表示 | UIから表示できることを実行認可やCommit成功と見なす |

**自動構成の範囲**：形状が十分に宣言されている場合は、一般UIの実装側がレイアウト・編集部品・ナビゲーション・入力検査の既定を導出する。形状から判別できない業務意味（例：どのRelationが正式な指揮命令系統か、どの時点が業務判断基準か）は明示的な元の業務Rule/意味定義で解決する。形状が不足すれば候補または未対応として表示し、勝手な決め打ちをしない。組織Pluginが明示的な専用UIを提供することも可能だが、基本機能の利用にそれを必須化しない。

**内部設計と開発体験の二段階を分離**：
- *標準構造の設計者*：メタレベルの区別を使ってData/Relation/Value/Context等の責務の重複・欠落・接続可能性を整える。
- *通常のPlugin/案件開発者*：整えられた標準構造へ必要なData/Relation/Ruleを定義する。メタオントロジーの学習・毎回の宣言を前提にしない。
- *標準Consumerの作者*：標準構造の契約を用いてUI等を組み立てる。業務意味の正本はモデル側に保持し、UI状態を第二正本にしない。

**最小評価候補（NOT RUN、既存#1127/#1124/#2495と共通）**：①専門的なメタfacet宣言ゼロの通常Data/Relationから一覧・単票・1:N明細を導出可能か、②Org上の関係を1:N→N:Mに変更してもPlugin側の専用UI実装を強制せず適切な表現候補になるか、③期間/親子の曖昧な構造に特定の指揮命令/発効規則を推測しないか、④通常の組織Dataの参照へ余分なアクセス制御を挿入しないか、⑤編集されたUI操作が実行時の元Subject/Relation/Ruleへ正しく対応するか。

**設計上の帰結**：今後一般メタ空間の研究が深まっても、通常のPlugin作者向けのAPIを新しいメタ語彙で肥大化させる必要はない。必要な区別はまず**標準構造の設計とConsumerの共通解釈に蓄積**し、現行構造で表現できない明白な反例が現れたときだけ、互換性と導出効果を比較して拡張を検討する。

### 33.4 トポロジーを超える意味的な可視化（2026-11-01 Owner追補・設計候補）

標準UIが将来利用するのは**グラフの隣接・多重度・木/DAG/循環だけではない**。同じグラフ構造の辺/節点でも、対象・関係の意味（役割、同一性、依存、期間、規範、由来）によって理解すべき内容と表示/操作のあり方が異なる。メタレベルの区別を標準Data構造に整える意義は、後から**意味を保った視覚文法とインタラクション**を選べることにある。

#### 意味の違いが可視化へ与える具体的な効果

| 標準構造/受理済み意味から識別できること | 同じトポロジーであっても必要な表示差 | 編集・照会に伴う注意 |
| --- | --- | --- |
| **恒常的な対象（Person）と一時的なRole/Occupancy** | Personの同一ノードと職位の別ノード、空席の職位、在任線の開始/終了を別々に表現 | 在任者の交替をPerson消滅・職位再生成とみなさない |
| **単純な所属と根拠を持つAssignment** | 単純線の上に、必要時だけ在任・辞令・期間・Sourceへ展開できる説明リンクを置く | 派生所属線への直接編集を黙って詳細Assignmentの正本変更にしない |
| **部品-全体、参加、所属、依存、指揮命令** | 同じA→Bの矢印でも関係の種類を線種・端点・ラベル・配置規則等で識別（具体表記はUI側で設計） | どの関係が権限/集計へ影響するかを線の向きだけから推測しない |
| **規範（義務・禁止・候補選定）と実際の行為/確定効果** | 規則・未確定の候補経路・実行済みEffectを視覚的に別の意味状態として追う | 「部長なので承認候補」と「承認した」を同一チェックマークにしない |
| **発効時点・記録時点・公開Revision** | 指定したas-of組織図、関係の期間、変更前後差分、訂正・遡及を可視化する | `as-of`の日付がどの時間軸か明確にし、両時点を混同しない |
| **直接Fact、Rule由来の派生、未確認Candidate** | 同じ場所に重なる要素でも、直接根拠／導出された関係／未受理提案を明確に識別し、根拠へ辿れる | Source/Ownerの受理状態を省略表示によって変更しない |
| **1人が複数関係経路に現れる、Queryがbagを返す** | Graph上の人物は同一IDを保持、関係経路は複数表示可能。集計grainに応じて1人または2経路と明示 | 人数カウントとpathカウントを混同しない |

#### 標準UIが利用する情報の深さは段階的でよい

- **L0: 構造のみ**：Field、Key、Relation、cardinality等から表・一覧・単票・親子Block・汎用Graphを生成する。通常のPlugin開発者はここから始められる。
- **L1: 型付き関係の意味**：Role、Association、composition、validityのような情報が**すでに標準構造に明示されている場合**に、適切なビューや操作の候補を選ぶ。型名や列名だけで意味種別を推測しない。
- **L2: ドメイン規則の明示的な意味**：Owner受理済みRule/Relation/Procedureに基づき、空席・兼務・承認候補・禁止・変更差分などの説明可能なViewを構成する。専門Pluginが持つRuleから取得できる範囲を利用し、Plugin作者へ一般メタ概念の手入力を強制しない。
- **L3: 出所・時間・判断・結果**：視点の用途に応じ、元の意味ID、直接/派生/候補、valid/recorded時点、Source、Rule版、Owner受理、独立のEffect観測を重ねる。ここでも出所・意味受理・実行許可は異なる。

L0〜L3は**表示/説明の増分的な能力レベルの分析用ラベル**であり、新しいCore enum、保存Schema、各Pluginの義務や実装済み機能ではない。すべてのViewで全情報を同時表示するのではなく、利用者の目的別に選択・展開・比較できる設計とする。

#### 可視化の設計原則と既存責務

参考知見：[Moody et al., *Visual syntax does matter* (2010)](https://link.springer.com/article/10.1007/s00766-010-0100-1)は、視覚的記法の**意味的な透明性、記号の識別性、複雑さの管理、図間統合、認知的適合**などを重視する。[Cheng (2011)](https://pubmed.ncbi.nlm.nih.gov/25164400/)は概念領域の基本構造を表現方式そのものへ符号化する意義を論じる。[OntoUMLの関係説明](https://ontouml.readthedocs.io/en/init-ontouml/relationships/intro.html)は形式的なrelationと、雇用等の独立した関係的根拠を伴うrelationを区別する。これらは**可視化研究の参照**であり、特定の図記号や外部Ontologyの自動採用ではない。

**表現の制約**：配色だけで意味を伝えず、ラベル/線種/位置/ツールチップ/キーボード操作や表形式でも識別可能にする。情報が多い場合には概要→関係→根拠→詳細の段階表示を可能にし、利用者と作業目的によってViewを切り替える。任意に多くの記号を作ればよいわけではない。

**Source of Truth**：Canvas、組織図、ER図、Gantt、SHO文書は同じ標準Data/Relation/RuleとAccepted Subjectを参照するProjection。視覚的操作から正本を編集するときは、変更できる元の関係・Rule・Sourceを特定し、派生・提案とAcceptedを区別する（#1124）。標準UIは意味の候補表示を補助できるが、存在しない業務規則を描画の都合で追加しない。

**実証候補（すべてNOT RUN）**：A）同じGraphトポロジーで、所属/雇用/在任の意味が異なるfixtureを用意し、表示・説明・編集先の混同を検出する。B）在任者交替でもPersonとPositionのIdentityが保たれる。C）派生所属と直接所属を可視化で区別し、派生線の編集は根拠の選択/差分確認へ導く。D）同一人物が二経路に現れる表示と1人集計を共に説明できる。E）L0の単純Dataモデルから通常の一覧/Blockが生成され、Plugin側へ追加メタ注釈を要求しない。F）図と表とSHOで同じ元Subjectへナビゲートできる。

責務：**#2495**は標準データ構造を設計するためのメタ概念整理、**#1127/#997**は一般的なUI/Operation候補と構成、**#1124**はStudio/Viewの編集・再投影、**#1803**は文書、**#2386**は組織ドメインでの具体的な意味差分・反例。図記号/ウィジェット/描画エンジンの別実装を本Issueに追加しない。

## 34. 組織標準Profile群：要求の広域探索と概念の再利用

現段階では**標準Organization Plugin/Profileの一つの大きな仕様を固定しない**。代わりに、**共通メタ概念空間＋交換可能な分野Profile＋Scope別Rule＋Conformance fixture**で、企業・公共機関・共同事業・非定型組織を扱えるかを広く検討する。各分野に専用Core型や独自Hostを設ける必要はない。

| Profile探索群（すべて候補） | 特有の構造的圧力 | 最小の比較・負例 |
| --- | --- | --- |
| **小規模事業・事業所** | 少人数、役割兼任、直接所属からの段階的発展 | 空席/複雑Ruleを使わないモデルへ不要な固定表を強制しない |
| **大規模企業・持株会社** | 多法人、子会社、連結、共同支配、管理責任 | 親会社であることから子会社の全Tenantアクセスを導かない |
| **人事・異動管理** | 雇用/在籍/配置/職位/辞令/改組/遡及訂正 | 旧在籍Sourceの部分取得を退職・削除扱いしない |
| **マトリクス・プロジェクト** | 複数報告経路、兼務/FTE、費用配賦、職務分掌 | 重複する経路から二重計上やGrant継承を暗黙決定しない |
| **行政・自治体・公共機関** | 法令/管轄、指定代理、会議体、議決・公示の発効 | 職務上の権能とシステム許可を一致させない |
| **学校・研究・学術共同体** | 所属、学部/研究室、任期、委員会、共同研究 | 研究室所属と雇用契約を同一関係へ畳まない |
| **医療・専門職協働** | 有資格者、部署横断、職務責任、例外対応 | 資格・所属の一致だけで患者記録アクセスを許可しない |
| **共同企業体・サプライチェーン** | 契約、協力会社、元請下請、依存/委託関係 | 契約上の代理を全取引・全情報へ一般化しない |
| **分散組織・地域活動・非営利** | 会員、選任、合議、ボランティア、場所と活動 | 労働者・従業員だけをAgentの前提にしない |
| **金融・監査・統制** | 職務分掌、利益相反、二者承認、代理決裁 | 役職から承認完了を推論しない。規程版の異なる再送を分ける |
| **危機対応・BCP/安全保障** | 仮編成、委任の期限、交替、未確定情報での作業 | 緊急連絡網と本番権限昇格を一括導出しない |
| **AIエージェント・サービス組織** | 非人間Actor、契約Provider、代理・委任、作業成果の検証 | Tool登録成功／AI提案を本人の受理・確定Effectとしない |
| **組織の施設・地理・勤務形態** | 多拠点、リモート、勤務時間帯・兼務場所 | Site=Org Unit、Location=権限Scopeを自動的に同一視しない |
| **継続する組織目的と成果** | 目標/制約、部門別負担、制度改訂、例外学習 | 目標の表明を現在の業務Ruleへ無承認で導入しない |

**機能拡張候補**：組織の差分可視化、基幹Sourceマッピング、職位・在任のas-of照会、複数軸集計/配賦、動的承認候補、代理/委任のリスク診断、規程の自然言語化、複数組織の連携仕様、AIとの協働位置付け、緊急時の変化対応シミュレーション。各機能はOwnerが受理した対象意味と、既存Capability・Targetの実能力を照合して提供する。

**探索と実証の両立**：上記は初期のPressure群であり、数・分野・Issueの固定上限ではない。多数の独立調査/PoCを並行してよい。一方、個別の実証結果を参照する際は`repo/issue/base/source/fixture/oracle/evidence/acceptance`を区別し、統合前の比較不能なPASSを寄せ集めて共通Profileの準拠を宣言しない。

## 35. 外部の組織・権限・意思決定製品から抽出する設計上の圧力（2026-11-01）

以下は**公開資料で確認できる参考事実**と**TEIへの設計上の解釈（未採用）**を別列にしたもの。製品固有のデータ構造やオンプレ/クラウド運用をコピーする仕様ではない。

| 参考資料・観測できる機能 | TEIに持ち帰るPressure | 取り入れない暗黙の前提 |
| --- | --- | --- |
| **W3C Organization Ontology**：Organization/Unit/Post/Membership/ChangeEvent/Collaborationを含み、`holds`/ `postIn`から`memberOf`へ導出する**明示されたentailment例**がある [W3C ORG](https://www.w3.org/TR/vocab-org/) | 概念の別定義と橋渡しRuleを並べ、Ruleが適用されるProfileの範囲を明記 | W3Cの例示entailmentをすべてのTEI業務/制度へ無受理で適用しない。RDF必須化もしない |
| **Workday**：Supervisory、Matrix、Cost Center、Geographic、Custom等の複数Org型 [公式ガイド](https://doc.workday.com/admin-guide/en-us/manage-workday/organizations/ivq1568755825744.html) | 人事・予算・地域・共同プロジェクト等を**軸ごとに異なるグラフ/ルール**として検査 | 共通の固定parent構造、Workdayと同じ内部テーブル/権限継承を前提にしない |
| **Microsoft Entra Entitlement Management**：期限付きAccess Package、申請と承認、外部組織参加者、Group/Application等の権限管理 [公式資料](https://learn.microsoft.com/en-us/entra/id-governance/entitlement-management-overview) | 業務上の地位/権能と、実際に配布される期限付きのAccess Assignmentを分離 | 所属/役職だけで現在Grantや実Resource accessを生成しない |
| **Open Policy Agent**：Policy Decisionと適用を分離し、外部data replica/cacheの鮮度制約を明示 [公式資料](https://www.openpolicyagent.org/docs/external-data) | 外部HR/組織SourceのReplication LagをRule/Authorityの評価時点と照合 | OPAの決定がHostのEffect commitの原子性やOwner意味受理を保証するとはみなさない |
| **OMG BPMN/CMMN/DMN**：事前定義のProcess・適応的Case・Decision Modelが補完的 [OMG DMN](https://www.omg.org/dmn/) | Organizationの動的承認を、選定Decision・承認Process・未定型Caseで段階表現 | 三規格のEngineや共通Workflow HostをTEI Coreへ必須にしない |
| **W3C SHACL**：RDFデータに対するShape/Constraint検証を提供 [W3C SHACL](https://www.w3.org/TR/shacl/) | Profileの型付きRelation・cardinality・閉じたDataset検査を独立Conformanceにする参考 | SHACL検証PASSから業務上の真実・Source完全性・現在Authorityを導かない |

**外部仕様の採否**は、既存Semantic/Rule/Procedure/Pluginで説明できるか、Referenceが何を追加要求するか、同一模型から複数Targetへ意味を保てるかの比較後に決める。Modelerの可読性だけで既存の実現契約を改造しない。

## 36. Function Data Context・組織DSL・TAI/SEIとの接続条件

### 36.1 Function Data Contextには「組織のどの意味を表示・操作するか」を渡す

TEI #1127が検討する`Semantic Data/Relations → Function Data Context + Operation Intent → Pattern Matching → Capability Resolution → Presentation Plugin`の導出では、組織領域に次の入力が必要になり得る。

- **対象Context**：Person/Org/Position/AssignmentとそのID。複数1:NやN:M、同一Personが複数の配置に登場する場合も`Selected subject`を曖昧にしない。
- **Relation Context**：参照するRelation型、軸、人事/経理/事業、経路と集計grain、階層の循環規則。Query JOIN/SQL aliasは受理済み業務Relationの代わりにならない。
- **Temporal Context**：valid/recorded時点、公開されたOrg Rule revision、在任期間の判定基準。フィルタの`today`と業務基準日を混同しない。
- **Operation Intent**：一覧/単票/配置差分/候補選定/異動のプレビュー/受理/配備/実実行などを区別。表示中の行選択、Functionへ渡す値、実Effect対象IDを照合。
- **Conformance & exposure**：Functionが必要とするデータ集合の完全性・鮮度を明記。同一TEI世界内の組織Dataには通常の一覧・検索・集計を使う。特例データに限って閲覧制限されたProjectionの取得範囲と、業務上必要な全件の違いを表示する。
- **Target**：同一Accepted Subjectから標準Org Chart、配属表、階層図、監査票、SHO文書、AI CUI、外部HostのContractへ投影する。UI編集の逆写像は案件/Owner受理を要する。

**既存P0-Mへの追加停止条件**：一つの人物が複数職位/複数部門で現れるとき、UIの選択行と`Function Operation`対象が異なるIDにすり替わらない。同じ本人を2行に表示することと、二人の異なるPersonとして扱うことを区別する。

### 36.2 SEI/TAI/外部ハーネスは異なる責務を保つ

- **SEI**：組織が目指す価値・判断の仮説、未決、暗黙の期待、違和感・反証の管理。SEI [#677](https://github.com/hat47x/sei-cognition/issues/677)の組織意志・用途/適用範囲・改版後の再確認を参照する。
- **TEI**：Ownerが受理した組織の同一性・関係・規範・Business Procedure・Rule/Source binding、意味Simulation/生成物の契約。未受理SEI案を自動的に案件のCurrent Ruleにしない。
- **TAI**：Caseの目的・協働・再計画・成果を横断観測。TAI [#165](https://github.com/hat47x/tai-pleroma/issues/165)が対象とする企業・未知課題の自律活動を、TEIの組織意味と関係付ける。
- **EKI/外部Harness**：目的限定のTaskと既存Capabilityを呼ぶConsumer/Worker。結果生成/Tool listing/OperationID一致を「業務判断の採用」「現在権限」「実効果の完了」へ昇格しない。
- **SHO/SUI**：設計書・組織図・仮説と根拠の探索表示。表示の意味Subjectと出典へ遡れること、開示不能・未確認を保持することを確認する。

### 36.3 組織Dataは原則共有利用、個別保護対象だけ例外管理（2026-11-01 Owner訂正）

**基本方針**：同じTEI世界で利用する組織表・関係・配置・職位・組織図・件数は、ほかの通常Dataと同じように参照・編集・検索・Query・Function Data Contextで利用する。組織管理モジュールの存在をアクセス保護の根拠としない。専用ACL、部門別RBAC、RLS、保護用Gateway、匿名化Projection、別DB、OS隔離を組織標準Pluginの必須機能にしない。

**例外の対象**：マイナンバー、クレジットカード情報など、個別の法律・契約・運用要件に基づき保護が必要な項目やデータ集合。保護条件を組織全体ではなく**具体的な属性・レコード・保管・利用用途**に結び付ける。必要な分離・アクセス管理・暗号化・監査等は、当該情報を保持/利用する実際のData/Provider/Hostや既存Delivery機構の責務とし、Organization Domainだけで特殊扱いしない。マイナンバー等の取扱いは案件・法令に沿って別途設計/確認する。

**接続範囲の違い**：通常のTEI内共有アクセスと、独立した外部サービス・別テナント・別のOS/Host・外部AIへデータを転送することは異なる。接続先で実際に保護/分離条件があるときに限り、#2020やTAI [#232](https://github.com/hat47x/tai-pleroma/issues/232)のProfileを適用する。これは組織モジュール標準の閲覧制御ではなく、**境界を跨ぐ接続に固有の要求**である。外部ハーネスで通常データを利用する道も閉ざさない。

**検証の修正**：通常のOrg一覧が権限フィルタなしで正しく動くことを正例とし、個別保護指定したフィールドだけが当該保護仕様に従うことを例外の正負例とする。組織Relation全体が隠れる、承認候補の業務上の取得集合が無用なACLで欠落する、といった機能退行を不適合とする。実Hostの副作用認可（#1174）は従来どおり独立して評価する。

### 36.4 並列開発と検証へ橋渡しする

- **探索Lane**：外部SaaS/OSS/規格を調査し、新たな概念・Profile・業務要件・負例を幅広く収集する（#2493、TAI #233）。候補数の制限は設けない。
- **メタ構造Lane**：#2495の多重facet/typed edge・#2386の制度的意味・#1126のData/Relation表現を対照し、同じ意味を二重に実装しない。
- **Product Lane**：#1127のFunction Data Context、#988のDSL、#1131のScenario、#1124/#1803のModeler/SHOへ、同一受理SubjectのProjectionを渡す。
- **Host/Trust Lane（境界がある用途のみ）**：#2390外部Consumer、#1174実Effectの認可、#2020実際に別運用Tenant/Deliveryを設ける場合、TAI #232の特別な機密隔離要求。組織Dataの標準参照へ追加制御を課さない。
- **Qualification Lane**：各Issueの既存Fixture/Accepted meaning/実Target証拠を、Source revisionと手計算Oracle付きで照合する。新しい全体Gateやすべての標準Pluginに義務付けるCommon Hostを作らない。

**具体的な追加Pressure（新Org Case ID固定前の候補）**：AIが代理で申請作成し承認は人間に残す／グループ企業で兼務する同一Personが二Tenantへアクセスできない／市役所の委員会所属と決裁権能が別／大学研究者が複数機関に研究者として所属するが雇用は一箇所／マトリクスOrgで到達経路2本でも人数1／人事異動の有効日cut／保護指定された特殊情報が外部ハーネスへ不必要に渡らない／AIが提案した制度改正が未受理なら権能不変、など。これらを**認識候補、意味Contract、Host実行、実効果、Owner判断**のいずれで確かめるかを各Laneで明記する。

## 37. 2026-11-01の適用範囲・最新main・採否境界

- 今回読み取り専用で確認したmainは`43517af5450aacb2fdd6c48585dc143f52d57da4`。対象はGitHub上の既存Issue/PRとOrganization Draft文書の比較。旧mainを基準にした静的結論を現行mainでのテストPASSとして扱わない。
- 既存P0-M/P0-Vに関する基本設計・NOT RUN境界は維持する。今回§33〜36は**要件拡張と横断受入候補の調査成果**であり、新しいCore enum、Organizationの実装、RDF/SHACL/OPA/DMN採用、MCP共通ABI、専用Host、構成改変の正式決定ではない。
- **並列化する探索の広さと、実証するSliceの小ささを分離する**。AI開発速度を前提に要求群・独立PoC・Issue・組織Profileを積極的に追加してよいが、試験未実施／静的確認／合成Oracle／現行Provider実測／Owner意味受理は区分する。
- 機密や個人情報は公開リポジトリへ実データを保存しない。公開のReferenceは合成組織と匿名IDに限定する。

## 38. 新しい横断Pressure Corpusの独立所有先（2026-11-01）

広いOrganization Profile群と多分野Conformanceの要求集合は、新設[TEI #2510](https://github.com/hat47x/tei-platform/issues/2510)「Organization Semantic Profile群：多分野Pressure Corpusと独立Conformanceを拡張・検証する」に、**実装ではなく探索/検証ポートフォリオのOwner**を分けた。

- **#2386 / 本書**：組織メタ意味、属する関係の導出条件、P0-M/P0-Vの最小意味試験、単一案件のOwner受理との境界。
- **#2510**：W3C/Workday/Entra/OPA/OMG等の参考事実と組織専門Profile群の比較、専門領域ごとの負例・Oracle、外部Consumer適合。P0比較候補`OPC-A`（二法人/多軸/兼務）、`OPC-B`（AI Agent委任/人間承認/実Host）、`OPC-C`（有効日改訂/危機対応/秘匿）を**NOT RUN**で所有する。
- **#2495/#2493**：他の分野へ一般化できる多重facet/型トポロジー、並列開発の探索・統合管理をそれぞれ所有。組織領域の概念を一般Coreへ直接押し込まない。
- **TAI #165/#232/#233、SEI #677**：組織AIの用途・必要な場合の特別保護・意志/仮説の価値比較は各製品Ownerが管理する。組織Data自体を一律機密とする要件は置かない。

**進捗条件**：課題の数や組織Profileの種類は大きく広げてよいが、正式なSemantic Profileの受理・Function/Provider実装・業務Effect、ならびに**個別保護が必要な場合のみ**実Host分離等の保証は、具体的なScopeの実測とOwner判断が揃った場合に限る。今回の#2510作成は上記実証の達成ではない。

## 39. 意味に基づく標準可視化の結合試験：同一Person・多経路・在任・集計（2026-11-02横断追補）

**今回の新しい設計判断**：構造のTopologyと意味的な可視化は**対立概念ではなく、異なる情報源**である。標準Data/Relation/Key/Operationが明示する「同一性・関係の粒度・意味型・期間・根拠」と、利用目的・業務Ruleから決まる「何を数え、何を選択し、何を変更したいか」を、標準Consumerが用途に応じて合成する。Plugin作者が抽象Ontological Facetを毎回設定する方式にしない（§33.3〜33.4）。

### 39.1 観測は「同じ図を描けるか」より「何を主張する図か」

可視化・文書・集計は、同じ正本モデルからの**利用目的に相対的なProjection**である。同じ対象を示していても、組織図、人事在任表、FTE配賦チャート、承認候補図が主張する内容は異なる。

| 何を主張するか | 必要な元の意味 | 図の解釈に必須の区別 |
| --- | --- | --- |
| 所属する人物の一覧 | Personの同一性、対象の組織軸、時点、採用した所属Rule | 直接所属／配置から導出された所属、兼務と同一人物 |
| 職位の在任状況 | PositionとOccupancyの独立ID・有効期間 | 空席・交替、PersonとPositionの存続性 |
| 組織の人員数 | 何を1件と数えるか（Person／Membership／Assignment）、集合範囲 | Graphのノード数、経路数、Relation件数の混同 |
| 部門別FTE | 期間・比率・配賦先・配賦Rule・集計軸 | 重複所属の人数と加算可能なFTEは別Measure |
| 責任者/承認候補 | Role/Position/業務規範、候補選定の文脈、評価時点 | 候補・未確定・実行後Effect・現在Host Grantは別 |
| 組織改編前後 | Person/Position/Assignmentの同一性と時点別Revision | 表示から消えた節点や線＝削除済み業務対象、と推定しない |

一般Graphのnode/edge layoutだけではこれらの差を十分に定義できない。一方、Rule等が存在しない場合はL0の汎用Relation表示にとどまることも正当な結果である。

### 39.2 一つの合成Datasetと手計算Oracle（**NOT RUN**）

**業務意味はこのfixture内の明示的な仮定**。実企業や既存TEIの受理済みRuleを意味しない。日付はいずれも合成。

- Person：`P1, P2, P3`（Person subject IDは3件）。
- Org Unit：`D1, D2`（異なる部門）。同一TEI世界の通常Data。部門間の参照/集計に特別なアクセス保護は不要。
- 独立したMembership関係出現：`A1=(P1,D1)`, `A2=(P2,D1)`, `A3=(P2,D2)`, `A4=(P3,D2)`、いずれも当該fixtureで直接受理済みの関係と仮定。
- Position：`M1`はD1所属の職位、`Occupancy O1=(P2,M1,[2027-04-01,2027-07-01))`, `O2=(P3,M1,[2027-07-01,...))`。PersonとPositionは在任の切替で同一性を失わない。Occupancyだけから一般のMembershipを自動推論しない（§32.1）。
- **配賦ルールを仮定した場合のみ**、P1@D1=1.0、P2@D1=0.6、P2@D2=0.4、P3@D2=1.0 FTE。これらは雇用率・法的労働時間を自動意味付けする値ではなく、この合成事例の宣言済みMeasure。
- Queryの追加圧力：A1/A2のD1所属2関係に対して、D1の別集合Projectsが2行なら単純JOINのD1局所結果は**4行**になり得る。Membershipが4件から6件に増えたわけではない。

| 照会／View | 手計算期待値 | 典型的な誤成功 |
| --- | --- | --- |
| 全部門を通じた人物のユニーク数 | **3 Persons** | A1〜A4の**4**関係出現を4人と数える |
| 部門別の所属人物数 | D1=2、D2=2 | 部門別2+2=4を全部門のユニーク人数と称する |
| Membership/Assignment出現件数 | **4 occurrences** | 重複Personを無条件にDISTINCTして関係を3件へ減らす |
| 部門別FTE（上記配賦Ruleを採用した場合） | D1=1.6、D2=1.4、合計=3.0 | 各部門の重複排除人数をFTEと表示する、比率の適用条件を省く |
| 職位M1の在任者 `2027-06-30` | **P2** | 現在の所属・Person IDから在任を推測する |
| 職位M1の在任者 `2027-07-01` | **P3** | O1/O2の境界を無視し、候補をP2に固定する |
| D1のMembership 2件×Projects 2件のJOIN表示 | **4 Query row occurrences**、Membership SubjectはA1/A2のまま | Query行数を人員数やMembership件数として表示する |
| A3の表示線を選択 | **Person P2 と Relation occurrence A3 を区別して特定** | P2のD1側A2まで同一「線」と見なす |

上の人数・FTE・JOIN行数はそれぞれ異なる**表示対象の粒度（grain）**と計算契約に属する。グラフのノード数も部門別チャートの足し算も、単独では「組織の人数」を定義しない。合成OracleはTEIによる実計算・SQL Providerの結果ではない。

### 39.3 表示・選択・編集の「意味保存」を分離して検査

標準Consumerへ引き渡す際に照合したい情報を**表示/診断用の検証列**として整理する（これらをそのまま新Core structや必須Plugin Manifestへ採用する案ではない）。

| 検証列 | 意味 | 別の情報と取り違えると生じる事故 |
| --- | --- | --- |
| Canonical Subject／Relation ID | P2・A3・M1・O1等、どの業務対象か | 描画上のPoint/Row/Edge IDを正本IDとして使う |
| View occurrence／Relation path | なぜ同一Subjectが複数行や経路に現れるか | 同一Personを二人扱い／関連Edgeの一方だけ消すべきところで全削除 |
| Context Scope／Temporal／Model版 | どの組織軸・有効日・記録時点・Rule/Source版のViewか | 過去の在任や古いClient selectionで現在の操作を実行する |
| Claim／Grain／Measure | Person数・関係数・FTEのどの主張か | 行増幅、比率の誤再集計、Chartから集計値を明細へ書戻す |
| Direct/Derived/Proposedと出所 | Relationが直接受理・Rule導出・未受理候補のいずれか | 派生線・AI案を元の正本のFieldとして編集する |
| Editable Source／Operation Intent | 表示操作をどの元対象/Relation/業務Actionへ対応させるか | 「所属線を解除」→Person削除、drag→無確認Commit |
| Result slice／Completeness／Selection epoch | 部分取得・旧選択・最新Contextとの一致 | 空表示を不在確定、旧Query応答を新選択に混入 |

**具体的な編集対照**：
- Person P2ノードの選択＝P2という対象の選択。Membership A3線の選択＝P2とD2の特定の関係出現の選択。両者を別のOperation Intent候補へ解釈できる必要がある。
- A3線をD2から別組織へ移す操作は、**既存の業務ActionとそのOwner規則があるなら**関係の変更候補として提案する。単なる画面dragから、Person削除・別のA2解除・直接DB書込みを推測しない。
- `memberOf(P,D)`がO1等から導出されている表示線の場合、どの元関係を変更すべきか一意でないことがある。候補・read-only・根拠へdrill-downを明示し、可逆性がない変更を自動書戻ししない。
- 全部門ユニーク人数=3というChartの棒を4に編集しても、変更すべきPerson/Relationは一意でないため、単一業務更新へ自動変換しない。
- 「組織構造のModeler上の定義編集」は#1124/#1143のSource Acceptance、「運用Dataの関係を変えるFunction操作」は#2500のIntent→#1129/#1174のEffectへ。両者は別の変更である。

### 39.4 P0の成功条件を三段階のEvidenceで記録する

1. **P0-M（意味/静的・read-only）**：同一fixtureを使うTable/Tree/Graph/Chart/CUIの意味対象・Relation occurrence・grain・時点・直接/派生を同一Sourceへ遡れるか。二経路のPersonと所属4件、FTE3.0、時点で変わるO1/O2を、単純な図形同型にもかかわらず区別する。標準構造を定義したPlugin作者へオントロジーfacetの追加設定を要求しない。
2. **P0-U（Consumer利用・追加圧力）**：#2507が必要Shape・Operation・Rendererへの適合候補を説明し、#2506がContext/Result slice/epochを提示できるか。#2500のread-only Intent解釈でP2 nodeとA3 edgeを区別し、集計棒の非可逆更新を拒否できるか。**既存P0とは別の全体Gateを新設しない**。
3. **P0-V（実Effectは既存担当）**：実行が必要なRelation変更や承認操作では、最後の関連Mutation、Ruleの依存集合、現在Host Grant、Commit/Receipt/独立readを別に検証。**表示が正しいことやIntent Candidateが存在することだけで業務上の結果を成功扱いしない**。

既存の独立試験証拠との関係（2026-11-02時点）：
- [Draft #2517](https://github.com/hat47x/tei-platform/pull/2517)には合成ViewChange→Intentの隔離Go 1.23.2局所試験12件PASSと記録されている。**実Context/TEI CLI/Host統合ではない**。
- [Draft #2594](https://github.com/hat47x/tei-platform/pull/2594)には合成SQLiteによるMeasure反例6件PASSと記録されている。**TEI Query/Provider/Chart上の再集計成立ではない**。
- [Draft #2577](https://github.com/hat47x/tei-platform/pull/2577)はPR merge refのGo 1.26.10全体回帰PASSを報告するが、実SQL Worker/ProviderとContextをつなぐ意味・操作の一致は未検証。
- 組織fixture（本節）のTable/Graph/Chart、実GUI、実Query、実Action、認可/Effect、実利用者の理解試験は**NOT RUN**。別PRの局所PASSを本節のPASSへ流用しない。

### 39.5 関連Issueへの責務委譲と採用前の最低条件

| 既存Owner | この組織fixtureが供給する反例・比較 | 必要な結果 |
| --- | --- | --- |
| #2495／#2497 | 意味が異なるRelation／構造→表示の片方向写像、何が失われるか | 一般メタ構造とProjection保存則の違いを保持 |
| #1126／#2386 | Person/Membership/Position/Occupancyの同一性、業務上の導出規則 | 一つのAccepted意味モデル。中身はProfileで必要時具体化 |
| #2506／#2586 | P2二所属、A3 edge occurrence、2×2 JOIN、Context版/Scope | Query row ≠ Entity/Relationと旧選択混入を診断 |
| #2507／#1127／#997 | Tree/Graph/Table/Chartの適合条件と標準利用、意味的な視覚表現 | 用途によって表示を選択。標準Dataだけの基本UIを維持 |
| #2593／#2594 | Person distinct、Membership件数、FTEのMeasure/軸/演算 | 同じ数値でも集計の合法性を分ける |
| #2500／Draft #2517 | Person node vs relation edge、派生線・集計棒の非可逆編集 | 識別可能なIntentのみ候補。Runtime操作は別資格 |
| #1124／#1803 | 組織図・表・SHOの同一Subjectへの追跡、出所/版/意味編集 | 表示を第二正本にしない。Source編集と業務データ操作を分離 |
| #1129／#1174 | 規範の最終Post-Image・実Effectと実行時権限 | 描画成功から認可/確定効果を自動推論しない |

**最小の否定的受入条件**：①同一Personを複数人と誤計上、②集計やJOIN行を業務Entityとして編集、③派生Relationを無条件に逆構成、④職位をPersonへ同化、⑤時点を省いて異動前後を混同、⑥表示用のGraph/Treeの刈り込みを業務削除へ昇格、⑦通常の組織Dataへ独自ACLを付けて標準参照を阻害、⑧局所テストPASSを実Host/Owner受理へ昇格。少なくともこれらが負例として説明できなければ、組織意味を活かした標準UIの適合を主張しない。

## 40. 次に行う最小縦断試験と統合順（計画のみ）

新たな組織用のQuery Worker/Renderer/Action Executorの実装を開始条件としない。先行するのは、**一つの合成Source＋二つのView（Table/Graph）＋二種類の主張（Person distinct/Membership count）＋一つのEdge edit候補＋一つの時点cut**というheadless比較である。

1. **E0 構成票**：Person P1/P2/P3、D1/D2、A1〜A4、M1/O1/O2の意味IDと版、直接/導出、独立Oracleを固定。簡単な標準Data/Relation定義だけを出発点とし、Plugin作者へOntoClean等の宣言を求めない。
2. **E1 Read-only**：同じSourceからTableとGraphの各View Claimを構成し、P2の二表示が同一Personだと説明。双方のMembershipは別Occurrence。人数3・関係4・在任者切替を一致させる。取込/Queryが部分取得なら実際の取得範囲を表示。
3. **E2 選択/編集意図**：P2ノードとA3線を別に選択し、表示変更を#2500のTyped Intent候補へ解釈。派生線/集計棒は逆対応の根拠不足を表示する。古いSelection epoch/Action版ならstaleと診断。
4. **E3 統合資格**：#2586の同版CUI/JSON受渡しにより、#2387 Query→#2506 Context→#2507 Pattern→#2500 Intentが実際に接続したことを観測。既存の個別Go/SQLite PASSからこのE3が成立したと仮定しない。
5. **E4 GUI/Host**：上記が成立した後、既存#1124/#997/#1174のOwnerによる実View・実Provider・更新前後独立観測と、人間が「同一Person/複数Relation/在任切替」を読み分けられるかの利用者試験を別に行う。人の理解度は図が表示された事実で代用しない。

**差分の所有**：#2386/本書は組織の反例・独立Oracleと利用目的を供給、#2497はProjection保存条件、#2506/#2507/#2593は一般ConsumerのData/Pattern/Measure、#2500はIntent、#2586は縦断受渡し、#1124はGUI。新規Core enum、永続的メタfacet入力UI、全域Ontology、TEI独自Hostや第二Semantic SSOTは採用しない。

**成果区分**：本節は2026-11-02現行main `9c9ef4d160640908e06ad13afb6c2b45c664c748`、関連Issue/DraftのGitHub記録、および手計算した合成例を比較して作った計画である。組織参照fixtureの実装、Go/SQLite/GUI/Hostの実行、Owner受理、PR統合は**未実施**。別作業レーンで実測済みの局所試験とは区別する。

## 41. 合成Oracleの実証を設計受入票へ還流（2026-11-02：限定実行証拠）

### 41.1 初めて「手計算期待」から独立した小Reference実行へ進めた範囲

[Draft PR #2596](https://github.com/hat47x/tei-platform/pull/2596)では、`reference/org-semantic-views/verify.mjs`と`README.md`を**2026-11-02 main `9c9ef4d160640908e06ad13afb6c2b45c664c748`起点の別Draft branch**に新規作成した。#2389は引き続き計画文書だけを更新するDraftのままにし、#2596とは**コード上の親子依存や自動mergeを前提にしない**。

- **実行観測**：合成Datasetを持つ純粋なJavaScriptの検証関数は、このチャットの実行環境で**27/27 checks PASS**。GitHubから取り直したファイルの同関数もV8 isolateで**27/27 PASS**と再確認した。
- **まだ実行していないもの**：Node CLIの実行、当該PRのGitHub CI、正式なTEI Go/CLI/Query、SQL Worker、Function Data Context、Pattern、Studio/SHO、実Provider/DB/Host、Effect、Owner意味受理。Node CLIで実行可能な構成としたが、この時点でNode CLIのexit codeは未収集。
- **証拠の種類**：合成データに対する**read-onlyな局所演算とOperation Intent候補の識別**のみ。Sourceを実装したり、TEIの現在のSemantic IRから自動生成したり、ビジネス更新したりした証拠ではない。

### 41.2 新たに明確化した「同じ線の見た目では判断できない」二つの反例

**反例A：職位に在任しても部門所属とは限らない。** Syntheticの`P3`は2027-07-01に`D1`内の職位`M1`を占めるが、直接`Membership(P3,D1)`は**false**（P3の直接所属はD2のみ）。これは矛盾ではない。特定業務Profileが`Occupancy + PositionIn ⇒ Membership`を受理した場合だけ、**Rule由来であることを明示した別の派生関係**として表示できる。標準UIが`PositionIn`やGraph経路から直接所属を勝手に生成することを防ぐ。

**反例B：同一人物の線2本は、人物2人でも1本の関係でもない。** `P2`の直接Membershipは`A2(P2,D1)`と`A3(P2,D2)`の**二つの独立した関係出現**。Personノードの選択（対象P2）とA3線の解除候補（対象A3）は異なる。表示上のTreeへ一方の線を隠しても、元のA3を業務上削除したとは言えない。

ここから、可視化の意味保存は「表示する図形の数」ではなく、**対象同一性・Relation occurrence・Rule由来・主張の粒度・時間・選択したContext**に相対的に判断する必要があると分かる。

### 41.3 現在の受入マップ（実証と計画の厳格な分離）

| 試験・責務 | 今回得た限定証拠 | 次に必要な実証 | 主担当 |
| --- | --- | --- | --- |
| **ORG-E0：合成Oracle** | V8 read-only **27/27 PASS**：人物3、関係4、明示配賦FTE3.0、D1 JOIN4行、O1→O2時点切替、P3の直接D1所属false、A3 edge/Person nodeの操作候補分離 | Node CLIのversion/exit/commitで追試、CI受入条件として固定できるか検討 | #2386／Draft #2596 |
| **ORG-E1：標準TEIモデルによる同じ意味表現** | **NOT RUN**。Referenceの配列は正式なSemantic Data/Relation実体ではない | 宣言とインスタンスを区別し、既存Semantic IRとDataset/ScenarioでP1/P2/P3/A1〜A4を表す。Schema変更が必要なら欠落を記録 | #1126／#1131 |
| **ORG-E2：標準Query/Context/Claim連結** | **NOT RUN**。JSのJOINはSQL Parser/Provider実行の証拠ではない | 同一Source/Rule/時点/Query版でQuery結果行、Person/Relation grain、Result Sliceの完全性を照合 | #2387／#2506／#2586 |
| **ORG-E3：Function Pattern/表示・編集Intent** | **未統合**。JSのcandidate/unsupported/unresolved/staleはReference局所のテスト値 | 標準Table/Graph/Chart/CUIの適合性、Context selection/epoch、Typed Operation Intentの既存Referenceとの受渡し | #2507／#2500／#2497／#1127 |
| **ORG-E4：実変更/確認・利用者理解** | **NOT RUN**。表示意図は業務Actionの認可・確定ではない | 既存Owner-write/Host Authority/Commit/Receipt/独立Observationと、意味の読み分けを実測 | #1124／#1129／#1174 |

**主張の範囲はClaimとSource範囲に相対的**：局所Referenceの`3 Persons`は合成Datasetを完全に記述したことを前提とする。実Providerで一部Pageしか取得できない場合は、`COUNT DISTINCT=3`を「業務世界全体の人数」としては確定できない。存在を示す具体的な行や、限定されたScopeに対する値は別。#2506（Result Slice）、#2593（Measure/Grain）、#2582（変化に伴うClaim再評価）へ接続する。

**Open Issueへの効果**：#2386のP0-Mは抽象反例だけでなく、動かせる小Oracleを得た。P0-Vは未実施のまま。機能UI/SQL/Executionの未接続部分を埋める前に、この局所PASSを製品全体の達成/意味受理/実行許可へ昇格させない。通常の組織Dataには専用の閲覧制御を追加せず、特別保護対象だけ別に検討するという§2.4/§36.3のOwner方針も維持する。

## 42. 意味付き組織Viewの反応的更新と編集セッションの分離（2026-11-02：他チャット同期）

### 42.1 「図を再表示する」よりも「どの主張がいつ有効か」を識別する

同じPerson/Relationから構成するGraph/Table/Chartの更新は、一括の「Viewがstale」判定には還元できない。**Viewが表示しているClaimと、更新された入力の関連性**を先に確かめる。

- **表示情報の更新**：D2の名称変更ではD2のラベルは更新対象だが、Person数、Membership数、明示配賦FTEを無条件に失効させない。人数の値が偶然同じだったというだけで既知の依存性が無いとは言えない。Rule・選択・Source版・取得範囲・Value/Row成立条件に関する根拠が必要。
- **業務上のFactの変更**：Membership A2の有効期間変更はそのRelation、D1所属一覧、D1配賦FTEに影響するが、Person P2の同一性やD2側A3が変わると推測しない。D1の職位M1の在任は別の関係で、影響の規則が存在しない限り独立。
- **Ruleだけの変更**：直接Factを改訂せずに橋渡しRuleのrevだけ変わる場合、Rule由来の所属線の説明・表示資格が変わり得る。直接受理済みA1〜A4を自動更新・破棄しない。
- **時間と履歴**：有効時点（valid time）と「いつそう認識されたか」（recorded/known time）を区別。遡及訂正を現在のViewへ反映しても、「訂正前に何と認識されていたか」を表示する過去の問い合わせは独立に扱う。
- **Context Instance**：画面選択epoch、Definition/Instance ID、親AnchorとSource/Rule版は独立。古い応答の上書き、旧SelectionのAction昇格、別配置のDirty Patch混入を許さない。
- **取得の不完全さ**：画面に存在しないRelationshipや人物を「本当に存在しない」と推論しない。取得済み1件の存在は示せても、集合全体の人数・不存在・最終承認候補の証明には必要Scopeの完全性を照合する。
- **非単調な導出**：`NOT EXISTS`・LEFT JOIN未一致・Top-N・集計では新規行の追加で既存表示が消えたり変化する。差分更新は単純なappendではなく、必要に応じてretract/replaceや全再取得を使う。

これらは共通のReactive Engineの新設を意味しない。[#2582](https://github.com/hat47x/tei-platform/issues/2582)はClaim相対の再評価・通知、[#2506](https://github.com/hat47x/tei-platform/issues/2506)はContext/Result Sliceの所有。組織ドメインは、固有の正負反例と、その独立Oracleを供給する。

### 42.2 有効時点と記録時点が異なる合成訂正（ORG-C1）

[独立Reference Draft #2596](https://github.com/hat47x/tei-platform/pull/2596)へ追加した`reference/org-semantic-views/verify-change.mjs`は、**同一Membership A2の二つの記録版**を使用する。

- **当初の記録**：`A2=P2→D1` は2027-01-01から有効、終了未設定。この版は2027-04-01から2027-07-02まで「当時知っていた記録」として利用可能。
- **7月2日に記録された遡及訂正**：A2の業務有効終了を2027-06-01（半開区間の右端）とする。この訂正版は2027-07-02以降の認識である。A2の同一性とP2のPerson同一性は維持する。
- **他のMembership**：A1、A3、A4は変えない。M1のOccupancy O1/O2は別関係。FTEはA1=1.0、A2=0.6、A3=0.4、A4=1.0の**明示的合成ルール**による。

| View/Claim | `validAt=2027-06-15, knownAt=2027-07-01` | `validAt=2027-06-15, knownAt=2027-07-03` | 意味 |
| --- | --- | --- | --- |
| Membershipの出現件数 | **4** | **3** | 同じ業務日でも、訂正を知っているかで変わる |
| D1 Membership数 | **2** | **1** | A2の業務有効終了を反映 |
| D1配賦FTE | **1.6** | **1.0** | 当該期間に有効なMembershipだけを合成集計 |
| D2 Membership数/FTE | **2 / 1.4** | **2 / 1.4** | A3/A4は訂正なし |
| 全体のユニークPerson | **3** | **3** | P2はD2側A3にも存在。意味上の「影響なし」の資格はFixture・依存集合に相対的 |
| M1の在任者 | **P2** | **P2** | Occupancyは別関係。自動的に所属を導出しない |

**別の表示目的**：`validAt=2027-05-31, knownAt=2027-07-03`ならA2はなお有効で、Membershipは**4**のまま。2027-07-01にはO1→O2の職位在任者交替が発生するが、これ自体からD1への直接所属を追加しない。日時を単一の`current`で表すと二つの差分を説明できない。

### 42.3 差分の種類と、保持すべきView資格

| Change / 条件 | 保持できるもの（条件付き） | 再評価/表示再投影すべきもの | 無根拠な誤処理 |
| --- | --- | --- | --- |
| 部門D2の名称変更 | 正しい依存が分かる人数・FTE・Person ID | 名称ラベル、名称に依存する検索/Sort | 全人数/FTEの一律破棄、名称変更をPerson異動と解釈 |
| 同じRelationの出現順変更 | 集合意味に依存する計数・主張 | row-order依存のView | row indexを業務Relation IDとして保存 |
| A2の遡及訂正 | Person同一性、A3/A4の既知独立Relation | D1当該期間の所属線・FTE、部門関係計数 | valid timeとknown timeの混同、直接/派生Lineの混同 |
| 配賦Rule/値だけ変更 | Relation出現件数・Person数（同一対象前提） | FTEと依存する表示/検証 | FTE変化を業務Entity新規作成とする |
| Ruleだけ改版 | 受理済み直接Membership（保存版はそのまま） | Rule由来の表示・候補・説明・利用資格 | Rule改版をDB上の直接関係の自動変更とする |
| 右集合に一致行追加 | 元々直接取得したSource Fact | LEFT JOIN未一致/NOT EXISTS等の結果 | 旧未一致表示をappendだけで維持する |
| 部分ページ取得 | 観測された個別存在（有効Scope内） | 全件/不存在/全体平均の結論 | 表示0件＝業務世界全体が空とする |
| 旧Selection epochの遅延結果 | 対象Aに属する既存のDirty Patch（適切な保持規則がある場合） | 現在Bの表示/Operation候補 | AのPatchや遅延readをBへ混ぜる |
| 提出した保存RequestのACK/Receipt不明 | 既存の確定前Valueや観測履歴 | 実Commit/effectの独立照合 | UI再表示や同値readを当該Requestの業務完了証拠とする |

**重要な注意**：この表は任意変更を受けて汎用的に保持可否を自動判定する実装仕様ではない。変更に関連するRule・Source・Queryの依存が未知なら、値が変わらなかった事実だけから**無影響**を宣言しない。初回の安全な実装方法は、依存するClaimを明示して必要箇所をread-only再取得・再計算する方式でよい。

### 42.4 Editing Session・一体保存と、標準UIの意味的可視化を混同しない

2026-11-02の別チャットでは、[#2597](https://github.com/hat47x/tei-platform/issues/2597)と[Draft #2601](https://github.com/hat47x/tei-platform/pull/2601)で`Function Definition → Function Instance → Data Context → Editing Session → Save Intent → Action/Effect`が検討されている。組織Viewの例では次の区別が必要。

1. **Functionの二つの配置**：I1でP2のA3関係を編集していても、同一Function Definitionを持つI2のEditing SessionへA3の未保存Patchを渡さない。
2. **P2ノード／A3関係線の区別**：元Subject IDとRelation occurrence IDがそれぞれ異なる。A3のunlinkはP2のEntity deleteではない。
3. **再取得とDirty Patch**：A3の新しいSource結果が到着しても、P2/D2への未保存変更を無音で上書きしない。Revision・Anchor・Instance IDを照合し、競合・未解決・再確認の候補を提示する。
4. **複数変更のSave Intent**：D1所属変更とD2所属変更を同じ組織図から依頼しても、一体のDB Transactionとして保存されるとは限らない。実際のBusiness Action・Provider/Host Tx契約と、個別の結果・部分成功・不明を分ける。
5. **意味上の「組織改編を受理した」と実保存**：Ownerが組織改編案を受理したこと、画面で変更意図を生成したこと、Providerで更新が確定したこと、異動の業務有効日が到来したことは別イベント。UIは各状態を別に投影する。
6. **製品横断の正本**：Document/SHO/AI CUIへの構成Contextは元のAccepted Data/Relation/Ruleと出典・時点へ参照する。[#2516](https://github.com/hat47x/tei-platform/issues/2516)で利用目的別のConstruction Contextを構成する場合も第二の意味正本を作らない。

**組織Dataのアクセス**：同一TEI世界内の部門・配置・関係・集計は通常Dataとして自由に利用する。ここでいう編集時の「元データへの対応」「現在のEffect権限」「特殊保護対象の例外」「独立外部Harnessへの情報送出」は四つの別問題。組織管理モジュールだからという理由で専用ACL/RLSを付けない（§2.4/§36.3）。

### 42.5 実証証拠・次に接続する層

[Draft #2596](https://github.com/hat47x/tei-platform/pull/2596) の差分Oracle `verify-change.mjs` は、取得した同ソースに対して**V8互換Runnerで11/11 PASS**、さらに隔離Node **v22.16.0** の **`node --test` で11/11 PASS（exit 0）**が別途確認された。source 5,582 bytes/FNV32 `0x6cb1c9d8` はGitHub取得内容と一致し、隔離ファイルのSHA-256は`8156207199ada4ac1f01e911548aecfdc3bb13094bf525d20cd7b9f22489a27d`。既存 `verify.mjs` は **27/27 V8 PASS**（Node CLI未確認）。いずれも**独立したsynthetic局所検証**であり、正式TEI Query/Context/GUIの適合ではない。

関連[Draft #2601](https://github.com/hat47x/tei-platform/pull/2601)は孤立したPython合成18件とSQLite 3件のPASSを報告しているが、そのテストを組織メタモデルの製品E2E成功へ合算しない。

次の具体作業は、(a) 残る`verify.mjs`のNode CLIと全ReferenceのGitHub CI/exact headを確認、(b) #1126/#1131に元モデルとDatasetを固定、(c) #2387のQuery/行成立と#2506のResult Slice/Claim・#2582の差分通知を同版CUIで照合、(d) #2507のPatternと#2500のIntent、#2597のEditing Session/Save Intentへ接続すること。**すべてを同時に新規実装するのではなく、既存部品を順番に同版でつなげ、見えていない依存/不支持を明示する**。#2586が縦断実証のOwner、#1174は実EffectのOwner。Referenceの局所判定をHost AuthorityやOwner意味受理に昇格させない。

成果は**設計案と独立したsynthetic局所実行**であり、Core型やGraphエンジンの採用、TEI製品のReactive実装、正式Plugin契約・実DB/GUI/Windows、業務Owner受理、PR統合は未実施。

## 43. 組織ViewからRequestへの根拠束縛：視覚的同一性と実操作の同一性を分ける（2026-11-02）

### 43.1 本節を追加した理由

他チャットの[TEI #2598](https://github.com/hat47x/tei-platform/issues/2598)では、View変更を型付きIntent候補として説明できても、**実Actionへ渡す際にそのCandidateがどのRead/選択/Action版/Request対象を根拠にしているか**は、別に確認を要すると整理された。同じグラフが描けること、同じIntent表記が残っていること、同じOperationIDやRequestHashを持つことは、**正しい業務関係の変更が実際に行われた証拠ではない**。

この区別を組織の最小反例に落とす。TEIの共通Contractへ新しい本体型や必須の全Facet注釈を追加する提案ではなく、既存Referenceの証拠同士を**同一版・同じ試行に属するか照合するための受入票**とする。

### 43.2 直接Relation A3を解除するときの根拠例

- **元の意味**：Person `P2`、組織`D2`、直接Membership occurrence `A3`。P2は別のD1向けMembership `A2`も持つ。A3解除とP2のEntity削除・A2解除は異なる。
- **Contextの読取根拠**（合成）：Function Instance `I1`、選択Anchor `D2`、selection epoch `7`、meaning revision `org-r7`、Query `membership-q1`、read snapshot `snap-3`、表示Occurrence `edge-display-3`。
- **View変更候補**：対象を`Person P2`ではなく`Membership A3`の`unlink`と解釈する。これが可能でも、**まだHost/Provider実行可能とは確定しない**。
- **Requestとの対応**：既存Business Actionと実対象・Relation role・Expected Revision・Scope・必要な現在性の照合が先に必要。候補A3に対して実PayloadがA2を更新するなら対象不一致。別WindowのI2のDirty PatchをI1へ移すのも対象文脈不一致。
- **実Effectと業務完了**：実Requestに対するHost/Providerの現行Grant、確定境界、実更新先、Receipt、独立Observation、業務完了条件は#1174/#1129/#1125の領域。候補の同定やPayload一致はそこでの受理を代行しない。

この経路の**標準UI上の意味**は、メタレベルの分類を利用者やPlugin開発者に要求することではなく、画面の「線を解除する」という操作が特定のRelation occurrenceへ向かうことを理解できる点にある。

### 43.3 視覚的な変更に対応する異なる失敗例

| 合成Case | 期待する解釈・対応 | 防ぐべき誤成功 |
| --- | --- | --- |
| OB-01 選択元と対象がA3に一致 | `Membership A3`の**read-only候補**まで | 候補を許可済み実Operationと表示 |
| OB-02 epoch 7→8、同じCandidate文字列 | 現在の選択・読取証拠へ再照合 | 以前の表示行/線の選択をそのまま使う |
| OB-03 meaning r7→r8 | 現行Meaning/業務Rule適用条件の再照合 | 旧Ruleで選択した候補を新Rule下の確定とする |
| OB-04 Anchor D2→D1、Instance I1→I2 | Targetと編集セッションの文脈を区別 | 同じFunction定義なのでDirty Patchを共有 |
| OB-05 Source snapshot snap-3→4 | 必要なRead/Expected Revisionの再確認 | 同じ関係線に見えるから現在性を認める |
| OB-06 A3候補にRequest A2 / delete(P2) | 対象Relation/操作種別の不一致を診断 | 人物が同じなので誤Targetを許す |
| OB-07 D2名称の表示だけ変更 | 同一Subject/Relationの根拠が残れば元のIdentityを保つ | 画面ラベル変更で全Entity IDも変更 |
| OB-08 全件前提の操作に部分ページ | 対象集合の完全性未確認を示す | 未取得の関係がないと断定 |
| OB-09 A2/A3の2操作を一つのSaveから作成 | 実Action/ProviderのTx範囲が分かるまで原子性不明 | 保存ボタン一つ＝DB一体Commit |
| OB-10 A2効果確定、A3効果不明 | 各Effectと全体業務完了の状態を分離 | 片方成功やOperationID一致で組織改編完了とする |

**局所証拠**：これらを小さな合成Referenceで比較した[Draft #2596](https://github.com/hat47x/tei-platform/pull/2596)の追加ファイル`reference/org-semantic-views/verify-handoff.mjs`は、隔離Node **v22.16.0** の`node --test`で**16/16 PASS・exit 0**。試験ファイルは**5,954 bytes、SHA-256 `afbc6a7c4cf88c32d327739daaae45e065d3aadc5f3f5f171e3f8b57c698c7a9`、Git blob `3cce96596672a3581214d1e0ffab3dc9d5f29f4b`**で、GitHub readbackのBlob SHAも一致した。**型付きIntentの現行Go APIを呼んだ試験ではなく、実Request/Provider/Tx/Receipt/E2EもNOT RUN**。#2598の正式候補→Request資格は未実証。

### 43.4 表示の意味を受入可能な製品能力へ接続する工程

1. **A — 表示根拠**：#1126/#2386がPerson P2・A2・A3を通常Data/Relationとして表し、#2497がTree/Graph/TableのProjectionで失われる経路や意味を説明する。
2. **B — 操作候補**：#2506/#2507/#2500の既存Context/Pattern/Intentへ、Instance/Anchor/epoch/Rule版/Relation occurrenceを同じSourceから参照して渡す。未受理/派生線は編集先を勝手に逆構成しない。
3. **C — Request実対象**：#2598が既存Driver/Capability Actionへ届いた実Payloadの対象・演算・現在性を**候補の根拠に結合して**検証する。RequestHashやCI byte一致に業務の同一性を委ねない。
4. **D — 保存単位**：#2597がEditing Sessionの未保存Patchの所属Instanceと親Anchorを持ち、実Txの裏付けがある場合だけ一体保存、分散処理では部分成功・不明を提示する。
5. **E — 最終観測**：#1174/#1129がEffectと不変条件、#1125が業務完了を、独立の根拠とOwner意味判断で確認する。実Provider/DBの読み返しを省略しない。

これらは**単一の新Common Host/認可Layerを追加する順序ではない**。既存専門部品を保ったまま、同一Source/Query/Action/Request/Outcomeの紐付けがどこまで実在するかを分かるようにする順序である。

**残る実証不足**：Orgの正式Semantic宣言・Dataset/Scenario再利用、正式`tei` Query/Function Context、既存Go Intent Referenceから実Driverへの受渡し、実Provider/DB/Host、GUIの操作とSHO反映。負例に対応する機能が実装済みとは言わず、#2586縦断と#2598 Request束縛の結果を待ち、必要な時だけ本書の受入票を更新する。通常の組織Dataに特殊ACLを標準追加せず、特別な保護対象は別条件で扱う。
## 44. 単一Sourceから複数Viewへの意味保存：専用オントロジー不要の標準可視化Pressure（2026-11-02）

### 44.1 今回の差分：計数/操作の反例から、複数Viewの同時導出へ

他チャットの#2495/#2497（メタ構造・Projection保存条件）、#2506/#2507（Function Data Context・Pattern）、#2593（Measure）、#2598/#2597（Intent→Request・Editing Session）、#2610（**人が読める業務設計**とHeadless/Effect/SHOの接続）を、**同じモデルから複数の表示を構成する**という一つの実証課題として結ぶ。

**[Draft #2596](https://github.com/hat47x/tei-platform/pull/2596) の `verify-projection.mjs`**は、単一の合成Organization Source `org-synthetic-r7` を入力として、Table・Graph・部門所属Tree/forest・ChartとPositionの時点照会をread-onlyに構成する。以下の事実を利用する。

| Sourceに明示したもの | Table | Graph | Tree/forest | Chart・Timeline |
| --- | --- | --- | --- | --- |
| Person `P1/P2/P3`、Membership `A1〜A4` | 4行、P2は2行、行ID≠Person ID | Personノード3件、Membership Edge4本、P2から2本 | P2は2つの異なるRelation出現を持つ葉として表示可能 | 世界全体のユニークPersonは3、所属出現4を別々に集計 |
| 所属のSource ID、関係種別、直接根拠 | 行へRelation IDを付与 | Edgeに原Relation IDとRoleを付与 | 表示Occurrenceと元Edge IDを別に保持 | Departmentの集計根拠Edge IDを残す |
| 明示的配賦 `1.0/0.6/0.4/1.0` | 基礎Relationを参照 | Relation自体をFTEと同義にしない | Person葉の数を合計FTEへ換算しない | D1 1.6、D2 1.4、合計3.0の別Measure |
| Position `M1`、Occupancy `O1/O2`（有効期間） | 在任を直接所属と混同しない | Position/OccupancyはPerson/MemberOfとは別Relation | 職位の空席/在任切替を所属木から自動推論しない | 2027-07-01の在任者P2→P3。D1直接所属の追加は無し |

**このReferenceで明示的に解決した問題**：Treeには単一親表示の需要があるが、P2のA2/A3という二つの所属から、**先に現れた行を『本務/主たる親』として暗黙選択する根拠はない**。したがって、単一親表示を要求しながら表示上の優先Relationが指定されなければ、両方の所属出現を保持して`unresolved`とする。表示目的の明示的Preferenceが`P2→A2`を選んだときだけA3を**非表示の関係として明示記録**し、Viewを**lossy/read-only**にする。このPreferenceは組織上の本務や指揮命令系統が業務的に受理されたという意味ではない。

**デザイン原則**：Graph/Treeの形が違っても、実体とRelationの元ID・時点・集計の粒度・直接/派生の根拠を一致させる。UserがTree上の表示出現を削除・移動しても、隠れたA3がSourceから消滅したと解釈しない。意味の選択根拠が足りなければ**図を単純化しないこと**も適切な標準UIの応答である。

### 44.2 標準Operationの現実の適用限界（GitHubの実候補コードとの照合）

2026-11-02の[PR #2587](https://github.com/hat47x/tei-platform/pull/2587)は、候補Head `dc2842d241082d6dee89343cfbd9294153d0d403` に`internal/operations/surface.go`（blob `e1024a56e060c2dda4e64343d4eaae647782f84b`）を含む。**これはmainへ統合済みという意味ではない**。同ファイルの`OperationSurface`は、一般的なData単位の`list/read/create/update`などを、SourceのData/Key・Persistence Mapping・既存Capability Effect Bindingに基づき**read-onlyに導出**する仕組みである。そこには`unlink(Membership A3)`のRelation occurrenceの一般導出・実行、Graph/Tree/Chart自動構成は確認できない。

- **この段階で標準化されている可能性のあるもの**：DataのSource/Keyと既存Capabilityの対応、read-onlyな操作候補/不足診断、明示Effect/Bindingに基づくcreate/update実行接続（詳細な成功資格は#2485がOwner）。
- **本Referenceで局所的に示したこと**：`select-relation(A3)`をTable/Graphという異なるViewから、同じ元Relation occurrenceへ対応させられること。Sourceの単なる同一表示行やPerson名だけを根拠にしないこと。
- **これから製品で実証すべきこと**：標準Data/Relation宣言と受理済みActionから、表示候補と`unlink`等の適用可能な操作を#2507/#2500が認識し、既存Capability/Driverへの対象Bindingを#2598で確認できるか。実Effect/Receiptは#1174へ委ねる。
- **拡張の判断方法**：現行標準構造・Pattern/Pluginで表現可能か先に確かめ、反例で不足が確定したときだけ必要な共通意味契約を整理する。全Pluginへ特別なMeta DSL/Facetの登録義務、新Common Host、別のQuery/Action Engineを設ける方向には進まない。

ここから、**標準UIが表示可能であること ≠ 業務上のRelation Actionを標準操作として持つこと ≠ 現在のHostで実行可能なこと**を明示する。開発者向けの通常のData/Relation/Rule宣言は簡潔なままでよい。TEI DSLの文字列表現・Table/Graph記法・モデル作成方法が異なっても、元のData構造と受理済み意味の正本を共有する。

### 44.3 証拠区分、実運用の反証点と並列開発順序

| 層 | 2026-11-02までに確認したこと | 次の不足とOwner |
| --- | --- | --- |
| E0a 組織の意味Oracle | `verify.mjs`：27件V8局所PASS | Type/Relation/Ruleの正式TEI表現、#2386/#1126 |
| E0b 時点・Claim差分 | `verify-change.mjs`：11件Node v22.16.0局所PASS | 実Query/Providerのvalid/recorded時点と変化依存、#2582/#2506 |
| E0c 意図→Requestの受渡し比較 | `verify-handoff.mjs`：16件Node v22.16.0局所PASS | #2598の実Go Intent→Driver Request/実更新対象 |
| E0d 単一Source→異なるView | `verify-projection.mjs`：**16件V8互換Runner局所PASS**（GitHub head内で新追加）。Treeの暗黙主親選択を修正し、欠落Preferenceはunresolved、明示Preferenceでも非表示Edgeを記録してread-only。 | **実Node CLIはNOT RUN**。正式Data/Relationからの一般Pattern導出、#2497/#2507/#1127 |
| E1 Headless結合 | Query/Context/Pattern/Intentの同版受渡しは**NOT RUN** | #2586が同一Source/Scope/Meaning/Versionで直接照合 |
| E2 GUI・SHO・CUI | 作成済みなのはUIデータ風の局所Projectionであり、**実Renderer/ユーザー操作/文書保存後の参照再解決ではない** | #1124/#997/#2516、SHO/MMIの出典再解決 |
| E3 実Action/Host | 実Command/権限/Commit/独立Read/Owner受理の組織ケースは**NOT RUN** | #2598/#2597/#1174/#1119 |

**追加の受入負例**：`collapseDuplicatePerson`でP2の先頭所属を本務扱いして他方を暗黙削除する、未確定の主親Preferenceを業務上の指揮命令として使う、Sourceへ戻せない単一親Treeを直接編集可能にする、Graphノード・Table行・Chart棒を一律のUpdate対象にする、集計値と元Relationshipの粒度を同一視する、局所Test PASSをFunction/Query/Host全体のPASSと称する――いずれも失敗として扱う。

**再現・再利用の制約**：今回の`verify-projection.mjs`は**同じファイル内の合成Sourceを4種類に投影**するRefであり、`verify.mjs`/`verify-change.mjs`/`verify-handoff.mjs`を含むすべての独立試験が**一つのTEI Canonical Source/Fixture**を参照しているわけではない。複数ファイルの自作fixture重複を残したまま「TEI全体で一体モデル→複数Viewを達成」と判断しない。次段は既存#1131 Dataset/Scenarioへ一つの元Data/Relationを固定し、実QueryとProjectionの消費者間で差分が分かる受渡し票をつくる。

**作業優先度**：これは[全体#1119](https://github.com/hat47x/tei-platform/issues/1119)の実PG/Owner-write/SHO正本・文書の受入を妨げない**P1並列検証**。資料の追記はDraft #2389、実行可能な小ReferenceはDraft #2596に分ける。正式Core schema/新図記号体系の採用、GUI実装、PR統合やOwner意味受理の自動化は行わない。

## 45. Everything is Dataを組織可視化で具体化する：共有Source・明示Context・複数Projection（2026-11-02）

### 45.1 一体モデルと利用目的を分ける

11月2日の横断方針[#2619](https://github.com/hat47x/tei-platform/issues/2619)（Everything is Data）、#2620（標準構造＋Role）、#2621（Markdown/Studio）、#2622（Data Operations）によると、Data/Relation/Function/Rule/Script/Scenarioを**標準データ構造と意味Role**で扱い、Markdown表・Graphviz・関数/チェーン・Goa/MukuroL風の簡潔なDSL等を**Authoring上の構文糖衣**とする。

組織モデルでは次の五つを別の意味役割として保持する。

1. **Data/Relationの存在**：P2はA2(P2,D1)とA3(P2,D2)を持つ。Graphで双方を辿れる。
2. **Functionが宣言するRead footprint**：D1のMembershipからID/Person/Deptを取得する等、Relation path・親Anchor・Field/Grain/要求Scopeを明示する。**Data ModelにRelationがあるだけで、そのFunctionがA3まで自動取得するわけではない**。
3. **Providerの観測Result Slice**：`all-for-selected-department`は全件取得を**要求する宣言**。実Providerがpartial/unknownなら、全件の人数や不存在を確定しない。取得したP1の存在証人と未取得P2の不存在は別。
4. **表示目的のProjection**：同じContext/Scope/Source版からTable行とGraph EdgeへA1/A2等の元Relation ID・粒度・選択epoch・取得完全性を保持して投影する。部門別人数2と全体Persons数3、Membership件数4、FTE3.0は別Claim。
5. **編集Intent・実Request・Effect**：`select-relation(A3)`が得られたことは`unlink(A3)`の実行許可ではない。候補→実Request対象→Host/Providerの実EffectとReceipt、Ownerの意味受理をそれぞれ既存担当で評価する。

**Everything is Dataは、全Relationの暗黙Traversal・全件Fetch・業務意味の自動受理を意味しない。** 構文糖衣は増やせる一方、対象/時点/Scope/Rule/Operator版・現在のObservationが明示された範囲で標準UIを構成する。一般のPlugin作者にメタオントロジーの宣言作業を課さず、共通構造と専門Profileを組み合わせる方針を保持する。

### 45.2 合成Referenceの一体SourceとScenario分離

[独立Draft #2596](https://github.com/hat47x/tei-platform/pull/2596)の4つの検証ファイルは、以前はP1/P2/P3・A1〜A4などを別々に手書きしていた。現在は**一つの合成Datasetを参照する5つの検証ファイル**へ整理した。ただし、これは正式なTEI Canonical Model/DSL Schemaではなく、実現に向けた**試験用の共通入力**である。

| 固定入力 | 内容・目的 |
| --- | --- |
| `reference/org-semantic-views/source-fixture.json` | Persons/Organizations、A1〜A4の**5つの記録版**（A2は遡及訂正あり）、Position M1、Occupancy O1/O2、合成FTE配賦、Project。**業務Sourceの試験用データ** |
| `reference/org-semantic-views/scenario-fixture.json` | `sourceRevisionRef`、業務有効日2027-06-15・既知日2027-07-01、選択epoch/Anchor/Source版/Provider Snapshot、Tree表示Preference。**利用時点・観測・表示条件**でありSourceの意味正本へ混ぜない |
| `source-fixture.mjs` | 二つのJSONを読み、Source版一致を確認し、valid/known timeでMembershipを抽出するread-only helper |
| `verify*.mjs` | 同じFixtureを消費し、独立期待値でIdentity/集計/時点/Request候補/Projection/明示Mappingを確認する。テストの名称/形は正式TEI APIではない |

Source Revision不一致でhelperを停止させる。UI選択epoch、Provider Snapshot、Read結果の完全性やTreeの表示Preferenceを**業務Factへ昇格させない**。#1131 Dataset/Scenario、#2505版間対応、#2514 Oracleの適用資格と、Studio/SHOが元Sourceに再解決する契約へ接続できる。

**現行GitHubコードのreadbackを元にした限定V8試験結果**：

| 対象 | 現行共有Fixture版の局所検証 |
| --- | --- |
| `verify.mjs`：人物/関係/FTE/JOIN/在任・選択 | **27/27 PASS** |
| `verify-change.mjs`：valid/known時点、訂正、Claim変更 | **11/11 PASS** |
| `verify-handoff.mjs`：Instance/epoch、Relation Intent候補/Request対象 | **16/16 PASS** |
| `verify-projection.mjs`：同一Source→Table/Graph/Tree/Chart | **16/16 PASS** |
| `verify-context.mjs`：Function別明示Mapping、Scope、Result Slice、二Consumer | **20/20 PASS** |

**合計90/90はV8の局所合成Reference成功**。正式TEI Query/Context/Studio/Hostの製品E2Eは0件（NOT RUN）。旧`verify-change`のNode11件/旧`verify-handoff`のNode16件PASSは**旧ソースSHAにのみ適用**され、現行改版のNode CLI/CI実行は未実施。旧PR報告の実行証拠を現在版の証拠へ無条件に繰り上げない。

### 45.3 明示Function Data Mappingの負例（ORG-FC）

新しい`verify-context.mjs`は[#2624](https://github.com/hat47x/tei-platform/issues/2624)と[#2506](https://github.com/hat47x/tei-platform/issues/2506)の検討を組織モデルへ応用する**read-only Reference**である。

| Case | 期待/拒否する誤成功 |
| --- | --- |
| ORG-FC-01 | FunctionがD1 Membershipを指定するとA1/A2だけを取得。存在するが**未Mapping**のD2 A3/A4を暗黙に読むことはない |
| ORG-FC-02 | D1のcompleteな2件からはD1のCOUNT=2を説明できるが、全組織のCOUNT=4/Persons=3の確定には別Scope証拠が必要 |
| ORG-FC-03 | D1の1件目だけならP1の存在は観測済み。P2の不在／D1の最終人数はunresolved |
| ORG-FC-04 | `all-for-selected-department`を要求しても、観測がpartial/unknownならcompleteへ昇格しない |
| ORG-FC-05 | Relation/Grain/Field/Scope/Model revisionが未宣言・不整合ならunsupported。Graph経路や同名Fieldから自動補完しない |
| ORG-FC-06 | 同じSliceをTable/Graphへ投影し、A1/A2 Relation ID、Parent Anchor、epoch、Source版、Snapshot、completenessを共有 |
| ORG-FC-07 | 職位M1の在任者P3から、直接Membership(P3,D1)やFunctionの暗黙取得を導出しない |
| ORG-FC-08 | 部門ラベルD2変更ではD1の元Relation IDが変わらない。ラベル再表示と業務状態は区別 |
| ORG-FC-09 | 合成の全件が既知だから、1/2の観測結果にcompleteを偽装した場合の矛盾を検出できる。実Provider全件性の汎用判定器とは主張しない |
| ORG-FC-10 | Context読取/表示はHost実行Grant、外部Disclosure、Commit/Receiptを発生させない |

**実行済み範囲**：これらの局所検証は**20/20 V8 PASS**。正式TEIのFunction Data Context/Provider/CLI/GUI、Owner意味受理は未接続である。

### 45.4 既存Ownerへ引き渡す製品実証

- **R0 TEI元モデルに対応付け**：#1126/#1131と未統合[PR #2587](https://github.com/hat47x/tei-platform/pull/2587)の実装候補を照合し、既存Semantic Data/RelationのDSL/IRでどこまで記述できるかを確認する。不足ならunsupported/欠落と記録し、合成JSONを正式Core Schemaと認定しない。
- **R1 Headless Context**：#2506/#2624/#2586が、同版Source/Scope/MappingからD1限定取得、Result Slice、実Queryのrow grainと元Relation occurrenceの対応をCUI/JSONで観測。
- **R2 標準Projection**：#2497/#2507/#1127が、同一ContextをTable/Graph/Tree/Chartや標準Inspectへ展開し、元ID・隠れた関係・時点・集計粒度・complete/unknownを保存する。単一親Treeの行順依存の選択は拒否。
- **R3 書戻しとEffect**：#2500/#2598/#2597がA3の候補/Request/Editing Sessionを区別。実Action/Host Authority/Tx/Receiptは#1174、ModelerのSource編集受理は#1124。
- **R4 SHO・人間可読設計**：#2610/#2516とSHOの元Source参照再解決に同版を渡し、文書での意味説明、元Sourceへの参照、著者の編集、Owner受理を区別する。
- **R5 独立Oracleの判別能力**：#2514で行順変更、無関係ラベル変更、改版/遡及訂正、partial/unknown、A2/A3のTarget取り違えと隠れたTree edgeを独立負例として再評価する。

#1119の実PG/Owner-write/SHO品質Gateの優先順位は維持。通常組織Dataへの専用ACL、TEI独自Host、第二Semantic/Query/Action Engine、必須Ontology入力UIは増やさない。**本節の資格は合成Referenceと設計・実証計画であり、TEI製品への導入・正式Contract採用・PR merge・Owner意味受理は未。**

## 46. 組織DataのDeclared／Acquired／Disclosedと多Provider Read Cohort（2026-11-02：他チャットの最新差分）

### 46.1 組織図が正しく描かれても、取得の正しさは別のClaimである

[Everything is Data #2619](https://github.com/hat47x/tei-platform/issues/2619)の直近更新、[#2622](https://github.com/hat47x/tei-platform/issues/2622)（Data Operations）、[#2611](https://github.com/hat47x/tei-platform/issues/2611)（同Semantic Dataの複数DB Alias/Mapping）、[Draft #2627](https://github.com/hat47x/tei-platform/pull/2627)（Route/Read Cohort）、[Draft #2628](https://github.com/hat47x/tei-platform/pull/2628)（物理Read Witness）との照合から、組織モデルの意味的可視化では**次の五つの証拠の受渡し**が必要と分かる。

| 証拠の段階 | 組織モデルでの例 | 識別するもの |
| --- | --- | --- |
| **F1 Declared** | FunctionはD1のMembership ID/Person/Deptだけを取得する、gr​​ain=Relation occurrence | 業務意味に基づく論理Read footprint。組織モデルにA3/A4やPositionが存在することはRead要求ではない |
| **F2 Realized request** | どのDB Alias/Provider/Mapping/Read時点へ取得を束縛したか | 実在する候補の選択。Aliasの辞書順や同一Semantic Data名はTarget同一性でない |
| **F3 Actual acquisition** | Providerが物理的に読んだField/Relation、行・範囲・実Query/Endpoint/Principal/RLS/Snapshot | 見えない内部Readも含む実取得証人。Outputが限定されているだけでは狭いReadの証明にならない |
| **F4 Result Slice/Claim** | D1の取得済みA1/A2、complete/partial/unknown、Person/Relation grain、同一Cohort資格 | 何を実際に観測したか、何を数えられるか。要求`all`≠実complete |
| **F5 Disclosed output** | 標準Table/Graph、SHO、AI CUIに渡したValue/説明/Action候補 | 表示/開示内容の範囲。物理Readの範囲、外部への送出許可、実Action許可とは別 |

**派生する設計判断**：UIで`P2→D1`のA2が正しく見えていることだけでは、`D1`以外の関係A3や在任O1/O2をProvider内部で取得していないことは分からない。特定のData Contextの論理Readを守りながら、物理Provider側でJOIN用キーや補助Fieldを読むこと自体が正当な場合もあり得る。必要なのは**過剰取得の証拠と必要性の説明**であり、外形的に`requestedFields==physicalReadFields`だけを強制するものではない。実際に読んだ証拠がunknownなら、狭いReadが成立したと宣言しない。

### 46.2 同じMembershipを二つのProviderから読む反例（ORG-PR）

同じ`source-fixture.json`／`scenario-fixture.json`を用い、[Draft #2596](https://github.com/hat47x/tei-platform/pull/2596)に`verify-acquisition.mjs`を追加。実DB/APIは使わず、**合成の物理取得ログ**を作って独立に比較する。Provider経路は組織の意味Sourceへ埋めず、**観測Scenario内の`syntheticProviderRoutes`**へ配置した。

- `replica`：`db-replica`／`membership-read-v1`、`validAt=2027-06-15, knownAt=2027-07-01`。D1にはA1/A2がある。
- `primary`：`db-primary`／`membership-write-v2`、`validAt=2027-06-15, knownAt=2027-07-03`。2027-07-02に記録された遡及訂正によりD1にはA1だけが残る。
- 両Providerの合成Snapshot識別文字列は意図的に同じ`s7`。**別Providerの同じ文字列は、共有Snapshot/Cohortの独立証人ではない。** Source revisionも同一であり、そこから同一の現在の集合を主張できない。
- 合成で独立した共有Cohort根拠を与え、両Sliceが必要Scopeでcompleteなときだけ、異なるBagを`fixture contradiction`として報告できる。実Provider同一時点の有効な証明・訂正適用のOwner意味受理とは別。片方がpartial、Cohort証拠がunknownなら`not_established`。
- 同じSemantic Data・Person・Relation IDでも、読み取りReplicaのRead SliceをPrimary書込みのTarget/Grantとして自動採用しない。Aliasの改名は安定した経路Identityの意味を変えるべきでない。

これは[#2611](https://github.com/hat47x/tei-platform/issues/2611)が未統合[PR #2587](https://github.com/hat47x/tei-platform/pull/2587)で静的確認した`operationID=<application>.<kind>.<semantic data>`による異Mapping候補の無音重複排除の懸念を、**組織DataのRead Cohort側**から検証する別反例である。標準Operationの実修正・受理は#2611/#2485がOwnerであり、本書で操作面のContractを再定義しない。

### 46.3 同じ表示、違う取得という反例（ORG-PA）

合成Providerに、指定`id/person/dept`に加えて`provenance`を取得する経路、または未Mappingの`Occupancy`を同時に参照する経路を置いた場合、**Table/Graphに見える行は同一**でも、物理Read footprintの証拠は異なる。

| 合成観測 | UIへ渡したD1所属 | 取得Witnessから言えること |
| --- | --- | --- |
| 明示したMembership/3 Fieldだけの取得 | A1/A2 | 合成ログ上で宣言範囲と一致 |
| 追加の`provenance` Field取得 | A1/A2（同じ） | 追加Fieldを取得した合成ログ。理由/利用契約を確認すべき |
| 未Mappingの`Occupancy`の内部読取り | A1/A2（同じ） | 標準UI Outputの一致だけでは内部でO1/O2を読んだことを隠せる |
| 取得ログが不完全またはunknown | A1/A2（同じ） | **狭いReadの証明は`unverified`**。結果の同一性で代用しない |

**保護・開示の位置づけ**：通常の組織Dataは同一TEI世界で一般Dataとして利用できる、というOwner方針は維持する。上の合成追加Fieldは特別な個人情報の例ではない。物理ReadとConsumer開示は責務として区別するが、組織管理モジュール全体を特別ACL/RLS/OS隔離対象に自動分類しない。実際に保護すべきField、外部送出、Providerの現行Grantがある場合は[#2516](https://github.com/hat47x/tei-platform/issues/2516)/#1178/#1174の既存契約へ接続する。

### 46.4 局所Reference結果と実製品への次の引継ぎ

- 新設`verify-acquisition.mjs`は**22/22 V8互換の局所検証PASS**。Source/Scenario JSONをGitHubから再読込した同版で、Providerルートの時点差・Cohortの不確定/合成矛盾、Declared vs simulated acquisition vs disclosed、取得Trace unknown、安定Route IDとAlias改名、read-only境界を確認。
- §45の既存5ファイル**90/90 V8局所PASS**と合わせ、**112個の合成期待確認**。ただしこれらのFixtureは**実Providerへの物理アクセスではなく、外形の検証が意味的に十分かどうかを識別する自作の証人**である。独立Oracleであることを仮定しても、正式TEI Query/Providerや実際の情報流全体を検証したことにはならない。
- 現行branchに`.github/workflows/tei-org-semantic-reference-node.yml`を追加し、**PR exact head・Node v22.16.0・source Blob・全Reference・clean pre/post**の実行を要求する独立のCIを設定した。**Workflowが成功した証拠は実際のrun結果が確認できた場合にだけ記載する**。新しい製品受入Gateではなく、合成Referenceの再現性確認である。
- **次の実製品検証：** #2506/#2624がDeclared Read、#2611/#2627がAlias/Mapping経路・Cohort、#2622/#2628が実Query/API/SQLのRead Witness、#2516が外部Consumerへ実際に渡した情報、#2586が同一Function/Source版の縦断、#2598/#1174が実Request/Effectを所有する。これらを**同一試行**のEvidenceとして結べるかが製品受入条件となる。

**未実証：** 既存TEI Go/Query/Function Context・実DB/API/Replica・実ProviderアクセスTrace・Client/LLMへの開示・Studio/SHO/UI/外部Host・Owner意味受理。現実のDataset/Scenario・Provider Readerから合成ログを直接計測しているわけではない。Source/Scenario/Roleの正式Schema・新共通Provider Resolver/Host/認可Engineは採用しない。既存#1119のP0優先順位と通常組織Dataの利用方針を維持する。

## 47. 表示・Rule依存・実取得・Consumer開示を別々の資格として結合する（2026-11-02）

### 47.1 最新の横断議論で補強された意味境界

[#2624](https://github.com/hat47x/tei-platform/issues/2624)のDisplay Mapping／Rule Dependency Footprint、[#2619](https://github.com/hat47x/tei-platform/issues/2619)のEverything is Data、[#2622](https://github.com/hat47x/tei-platform/issues/2622)のData Operations、[#2582](https://github.com/hat47x/tei-platform/issues/2582)のClaim相対更新、[#2516](https://github.com/hat47x/tei-platform/issues/2516)のConsumer別情報公開を、組織の標準UIに接続する。

**同じ組織図を表示するために必要なDataと、組織の業務Ruleを判定するために必要なDataは異なり得る。** 対象にRelationが存在すること、Functionが表示のために取得すること、Rule/Actionが必要入力として評価すること、実Providerが読んだこと、Consumerへ渡せることを別の依存・証拠列にする。

例：D1の組織表にA1(P1,D1)とA2(P2,D1)の2行を表示する。合成Ruleが「所属に明示したFTE配賦合計がD1の仮の収容上限以下か」を判定する場合、表示には`Membership.id/person/dept`だけで十分だが、Ruleは`Membership`・`Allocation`・`DepartmentCapacity`の三つの入力経路を要する。

- 既存合成配賦：A1=100、A2=60、合計160 basis points（=1.60 FTE）。
- 仮のDepartmentCapacity：D1=180。合成Ruleは`160<=180`で`satisfied`。
- **D1容量だけ150に変更**：画面の人物・所属IDと表示行は**同一**だがRule結果は`not_satisfied`。表示された値が同じという理由でRule結果まで保持・再利用できない。
- 実RuleのOperator/Rule revision、Data Source版、Relation occurrenceと集計Grain、読み出し時点/Scope/Provider cohort、必要Readの完全集合性が成立して初めてRule候補を評価できる。入力が不足するなら`unresolved`。
- Ruleが`satisfied`でも、それは**Operation Intent候補の根拠の一部**であり、既存Business Actionが受理されたこと・現在のHost Grant・Commit・業務完了を意味しない。
- 値としては通常の組織Dataであり、**容量値そのものに一般的な秘密分類を付ける設計判断はしていない**。一方、Consumerごとに実際に渡すValue/Rule Outcome/診断が異なる場合、特別に開示条件を設けた用途ではRule結果自体の開示も明示判定する。

### 47.2 意味・時点・依存・開示の独立受入票（ORG-RF）

| Case | 合成条件 | 検証すべき区別 |
| --- | --- | --- |
| ORG-RF-01 表示とRule | 同じA1/A2行、容量180→150 | Display結果は同じ、Rule結果は`satisfied→not_satisfied` |
| ORG-RF-02 表示上の関係とRule Input | D1所属だけ表示 | 表示に使わない`Allocation/Capacity`もRuleの必要依存。未宣言の全Data自動読込とはしない |
| ORG-RF-03 入力未取得 | Allocation A2不足、Capacity不存在、物理Read witness unknown | 0/NULLを補完して成功・拒否を決めず`unresolved` |
| ORG-RF-04 部分集合 | D1は取得A1のみ、complete不明 | 現在の配賦合計の最終判定は未確定。合成Fixtureでは偽completeも判別 |
| ORG-RF-05 Rule/Meaning改版 | `cap-rule-r1`とは異なるRule版・Source版 | 行表示が変化しなくてもRule利用資格を再確認 |
| ORG-RF-06 実Provider Cohort | replicaとprimaryのSnapshot名はともに`s7`、known-atは別 | 同じ名前から同一時点のRule/Display入力だと宣言しない |
| ORG-RF-07 期間訂正 | primaryの2027-07-03認識ではA2がD1から外れ、A1=100 | 同じSourceファイルでも時点・Read routeによってRule基礎データが異なる |
| ORG-RF-08 JOIN重複 | D1の2 Membership×2 Projectで4 SQL行 | Ruleの基礎FTEは160。JOIN後の4行から320へ重複集計しない |
| ORG-RF-09 Role/Operator | `test-only-rule`と未認識Operator | Data中の文字列Roleに実行許可・業務意味受理を付けない |
| ORG-RF-10 Consumer Disclosure | 表示専用/外部Consumerの合成Policyを別に指定 | 容量180と150でRule結果が逆でも、非開示Consumerはどちらも`unavailable`を受け取り、結果の真偽を露出しない |
| ORG-RF-11 局所Reviewer | 合成ScenarioでRule結果の開示を明示したConsumer | そのConsumerに限りOutcomeやCapacityを表示する。合成Flagは実認可エンジンでない |
| ORG-RF-12 Action/Effect | Ruleの局所判定が`satisfied` | `candidate-only`。実Request対象・Grant・Receipt・Business Completionは未成立 |

**正当な専門化と標準構造の両立**：Ruleを標準Dataの役割付き表現として記述しても、Ruleを許可された業務解釈として受理する仕事は既存Ownerに残す。選択/式/関数のSyntax Sugar、GUIのTable/Graph/Tree、将来の別Targetが異なっても、評価対象・依存Source・演算・時点・開示条件は共通の元参照へ結び付く。Graphの構造自体から容量Ruleや業務的「主たる所属」を自動推論しない。

### 47.3 独立合成Referenceの実行範囲

[Draft PR #2596](https://github.com/hat47x/tei-platform/pull/2596)に`verify-rule-footprint.mjs`を追加し、共通`source-fixture.json`に**仮の容量データと合成Rule定義**、`scenario-fixture.json`に**表示/レビュー/外部Consumerの合成開示条件**を追加した。実Provider・実Hostは呼ばない。

- **新規29/29 PASS**：最新GitHub Blob `69f8c6d40b7cea7335bdb417ac1535f177bc63ff`のテスト本体をV8互換Runnerで確認。表示行とRule結果の反例、必要なRule経路・Scope・版・Cohort、既知の全件期待と物理Read不足、合成Disclosureの負例を含む。
- **現行合成Reference全体141/141 PASS**：同一の共通Source/Scenarioを読む7ファイルについてGitHub readback後に再評価（27+11+16+16+20+22+29）。
- **実Node CI（限定の実測）**：合成Reference候補 commit `a01a2addc680bc33c5ceee782e8b48e3a77a736f` について、[GitHub Actions #41456286651](https://github.com/hat47x/tei-platform/actions/runs/41456286651) の `synthetic-node` job #125313679792が**SUCCESS**。Node **v22.16.0**、exact HEAD/clean pre-postのStep合格、`verify.mjs` **27件PASS**、`node --test` **114件PASS・fail 0**（合計141件の独立合成チェック）をjob logで確認。Code Blob `verify-rule-footprint.mjs`=`69f8c6d40b7cea7335bdb417ac1535f177bc63ff`も同jobで照合。**この結果は当該コミット版だけの資格**であり、その後のREADMEやReference修正を含む新しいHEADは、再実行の対象SHAを確認するまで未資格。製品Query/Rule/Provider/Host・Owner意味受理は別のNOT RUN。
- **正式TEI製品試験はNOT RUN**：`internal/semantic`・正式Rule/Validation、`internal/operations`、Query/Context、実DB/API/Replica、Consumer egress、Studio/SHO、現在のHost/Grant、Ownerによる業務意味受理はこの合成テストで実行していない。

### 47.4 他担当へ渡す次の最小縦断

1. **#2620/#2624／#1126**：Rule/Function/ContextのRoleを受理済み標準Dataと結び付け、Display ReadとRule DependencyのSource/Field/Path/Grain/版の差をCUIでinspectできるか確認。
2. **#2387/#2622/#2628／#2611/#2627**：Rule依存をProviderへ束縛した**実取得Footprint**、Read Cohortと完全性の根拠を実測し、表示とRuleの同一試行の入力資格を比較する。追加で必要な補助Readの正当性は専門Ownerへ説明・受理。
3. **#2582/#2507/#2586**：容量値だけを変えて人物Table/GraphのSubject/Relation IDは保持しつつ、Rule Outcome・利用可能なAction候補だけを適切に再評価できるか反証。逆にPageだけが部分なら全件Ruleを確定しない。
4. **#2516/#1178／#1124/SHO**：Role/Rule根拠を適切なConsumerへ提示し、明示的に保護する用途ではRule結果・診断・ログ/通信を含めた**実Disclosure Evidence**を別観測。一般組織Dataのモジュール全体を特殊ACL対象にしない。
5. **#2598/#1174/#1119**：Rule結果を実Operationの許可証へ昇格させず、既存Actionの受理、実Request、Grant、Effect/独立Observation、Owner意味受理へ対応付ける。#1119 P0の実PostgreSQL・Owner-writeが優先。

この成果は**標準構造・専門Ruleの合成に必要な意味境界と受入票**であり、新しい固定型体系、第二Rule Engine、汎用権限管理、専用Hostの製品採用・統合を意味しない。

## 48. 非出力Query依存と組織Claimの再評価閉包（2026-11-02：Go Query IR横断）

### 48.1 新たな設計問題：表示値のLineageはQuery結果の全依存ではない

[実Go Query IRの特性試験Draft #2634](https://github.com/hat47x/tei-platform/pull/2634)／[#2635](https://github.com/hat47x/tei-platform/issues/2635)では、現行候補の`query.DeriveFromAnalysis`が合成`analyzer.Result`を受け取ったとき、**OutputField.Inputsは表示値の入力**として保たれる一方、WHEREの非表示列参照・比較定数はRelational Filter Expression等の別箇所に残る、とcharacterizationした。これは*情報がIRから完全消失したとする主張への反例*であり、**それらがTyped Control/Existence/Ordering Dependencyとして横断Consumerに受け渡されることを立証したものではない**。実SQLGlot Worker・Provider/DB・正しい行集合・外部公開の検証も別である。

この区別を組織の同一Sourceへ適用し、**Queryで結果行が存在する条件・並び順・集合の不在・業務Ruleの入力依存を、表示フィールドの値Lineageと混同しない**。特に次の比較を既存[#2629](https://github.com/hat47x/tei-platform/pull/2629) §16のDependency Closure、[#2582](https://github.com/hat47x/tei-platform/issues/2582)のClaim相対な失効、[#2600](https://github.com/hat47x/tei-platform/issues/2600)の増分再生成へ渡す。

| 条件と利用先 | 表示値（元Relation） | 非出力依存 | 変化の際に何を再資格化するか |
| --- | --- | --- | --- |
| D1の通常Membership表 | A1/A2、`id/person/dept` | Membershipの集合/時点/Scope | Relation・Scopeを変更したときの行集合と現Provider時点 |
| D1の`Allocation >= 50`で絞り込む表 | A1/A2が表示 | **Allocation.basisPoints**（WHERE非出力） | A2配賦60→40ならA2が**消える**。表示Fieldの型/列名が同じでも旧行集合を再利用しない |
| D1を配賦降順で並べる表 | A1/A2の同じ集合 | **Allocation.basisPoints**（ORDER BY非出力） | A2が120になればA2→A1に**順序が変わる**。集合が同一でも並べ替え・ページは旧資格でない |
| `EXISTS(Project at D1)` | Project Fieldを出さずA1/A2 | **Project集合の存在条件** | J1/J2が両方消えたら既存A1/A2を**retract** |
| `NOT EXISTS(Project at D1)` | Project Fieldを出さず対象なし | **Project集合全体の不存在条件** | J1/J2が両方消えたらA1/A2を**追加**。Project部分取得では不存在確定不可 |
| D1容量Rule | 同じA1/A2表示 | Membership/Allocation/DepartmentCapacity・Rule/Operator版 | Capacity180→150は**表示不変・Rule結果逆転**。Ruleだけ再評価候補、ただし実Provider/Read時点/Grantは再資格化 |
| 外部Consumerへの表/説明 | 公開可能なDisplay値 | 隠れたFilter・Rule/Diagnosticが外部へ推測させる情報 | 非表示Fieldの実Provider取得と、Result/Cardinality/Order/Timing/Diagnosticの**開示資格**を分ける |

**Query Read Footprintを二種類だけに簡略化しない**：値の出力元（Value Lineage）、結果を左右する演算の条件（Predicate/Join/Existence/Sort/Group/WindowのDependencies）、実Providerで読まれたもの（Acquisition Witness）、Consumerに渡したもの（Disclosure Evidence）は、同じ意味Sourceを基底に持っても**別の証拠**である。実IRの`Filter.Expression`が保持されても、FieldRefやSource Columnが存在するというだけでOperator Law、未取得関連集合の完全性、受理済みRule評価や権限を推測しない。

### 48.2 独立合成Reference ORG-QD-01〜12

[Draft #2596](https://github.com/hat47x/tei-platform/pull/2596)の`verify-query-dependencies.mjs`を共通`source-fixture.json`／`scenario-fixture.json`の**第8のread-only独立検証**として追加した。**新しいSQL parser/Query Executorの製品実装ではない**。現行既知のA1=100/A2=60 FTE配賦、D1のProject J1/J2、Replica/Primaryのvalid/known時点を再利用する。以下の期待値はテストで明示し、評価関数の出力そのままをExpectedにしない。ただし同一合成Fixtureからの比較であり、Owner受理済みの独立Oracleや秘匿Holdoutには該当しない。

| ID | 差分・前提 | 必ず判別する誤り |
| --- | --- | --- |
| QD-01 | WHERE配賦 >= 50：A1/A2、>=70：A1のみ | OutputField/Query IDの一致から行集合の同一性を断言 |
| QD-02 | A2配賦60→40、Membership ID・Person/Deptは不変 | 非出力WHERE依存に変更が無いと見なして旧結果を再利用 |
| QD-03 | ORDER BY配賦降順、A2を120へ変更 | Relation IDの**集合が同じ**だけで結果順序やページを再利用 |
| QD-04 | 隠れたAllocationが欠損 | WHERE/ORDERの真偽を0や既定ID順で補ってしまう |
| QD-05 | D1 Project J1/J2から0件へ変更 | `EXISTS`の2件→0件、`NOT EXISTS`の0件→2件を別々に検出 |
| QD-06 | Projectがpartial/unknown | `NOT EXISTS`の不存在を確定して誤って行を増やす |
| QD-07 | Membership取得がpartial/unknown | 結果リストの全件/完全ORDERと読み替えない |
| QD-08 | Replica/PrimaryでSnapshot文字列`s7`、known-atが異なる | 同名Snapshotや同じSemantic Source版から同一行集合を主張 |
| QD-09 | 同じ行集合を別observationで取得 | Data現在値/CacheキーをSource意味Revisionや表示列一覧だけで確定 |
| QD-10 | Change: Allocationだけ／Capacityだけ／Projectだけ | Plain Display/Filtered/Sorted/Capacity Rule/Existsの**用途別失効**候補を区別 |
| QD-11 | 未観測Change/Scope不明/Read Cohort資格不明 | 無影響と判定せず`unresolved`。形式上のDependencyが少ないだけでは実Cache再利用可としない |
| QD-12 | Query候補が一致・Ruleがsatisfied | 物理取得済み・外部開示可・実Action/Host Grant・独立DB Effectのいずれにも昇格しない |

**検証**：同ファイルのGitHub Blob `8e08f5f5f301303b9f9435e5a43eb218021b8559`を再取得して**25/25 V8互換Runner局所PASS**。さらに[GitHub Actions #41462231920](https://github.com/hat47x/tei-platform/actions/runs/41462231920)、`synthetic-node` job #125333927789は、**固定commit `7eaf1afca3a18a42eb7deb090b6a8be9150c8bca`に対してSUCCESS**。Node **v22.16.0**、exact HEAD/clean pre/post、`verify.mjs` **27件PASS**と `node --test` **139件PASS（fail 0）**を実Jobログから確認。**合計166件の合成チェックは当該コミットについて実Node CIでも成功**した。旧141件の実Node成功は[Actions #41456286651](https://github.com/hat47x/tei-platform/actions/runs/41456286651)、対象`a01a2addc680bc33c5ceee782e8b48e3a77a736f`に限る。Referenceの後続README更新を含む**現在のHEADへ固定CI資格を自動継承しない**。正式TEI Query/Provider/Consumer/Owner意味受理は未実施、合成Expectationの判別力/根拠独立性評価は#2514がOwner。

### 48.3 再生成と再評価を混同しない最小契約

「意味Source／Authoring／Rule/Operator定義を変更した」事象と「同じ意味Revisionの下で実Data集合・Provider時点・Consumerの現在資格が変化した」事象は違う。

- **生成時**：Source/DSL/IR/Template/Target・生成器版、OperationSurface/Rule依存Manifestの影響を[#2600](https://github.com/hat47x/tei-platform/issues/2600)/[#2630](https://github.com/hat47x/tei-platform/issues/2630)/[#2633](https://github.com/hat47x/tei-platform/pull/2633)の成果物・再生成受入へ伝える。OutputField一覧だけを使ってQuery変更を「意味不変」としない。
- **実行/観測時**：実DataのA2配賦やJ1/J2 Project変更、Provider known-at／Route／Read Cohort変更があれば、Query行集合・ORDER・EXISTS/NOT EXISTS・Rule結果・Consumer表示を、**そのClaimに必要な依存閉包**に沿って失効/再取得候補にする。未知依存があれば`unresolved`として局所無影響を保証しない。
- **実Action時**：Queryが同じ結果を返しても、View occurrence→業務Relation target→受理済みAction→現在Host Authority/Effect fence→Commit/Receipt→独立観測は別途適用する（#2598/#1174）。Resultが表示できることを編集許可や完了へ転化しない。
- **開示時**：公開列に秘密のFieldがなくても、WHERE閾値の変更で行が出たり消えたりすることが、非表示入力の推測を可能にする場合がある。これは`verified noninterference`ではなく、#2516/#1178にConsumer別Output・件数・順序・診断・Timing/ログを渡して検査するべきPressureである。通常の組織Data全体を機密扱いすることとは異なる。

**現行main差分**：2026-11-02の再取得時、mainは`d8f5114f17793354bbab0c766190699ad2b5d60b`へ進行。組織設計Draft #2389のbaseは`2503a25fee9ffa47592d47818c2bb35c0a2c50ab`、合成Reference Draft #2596のbaseは`9c9ef4d160640908e06ad13afb6c2b45c664c748`であり、現mainとの収束・trusted checkout・実Go/Provider接続を確認するまでDraftを解除/mergeしない。mainが進行したこと自体はこの合成観測の成否を変更しないが、製品採用資格の確認範囲は別である。

**実装順の変更は最小限**：#2634の現行Go特性試験の結果を参照し、#2586が受理済みFunction/Query/Context/Patternにこの隠れた依存を実際に渡せるかを一試行で確認。#2582は差分再取得、#2600は生成キャッシュ、#2516は公開の資格、#2514は期待Oracle独立性を担当する。新しい共通Dependency Graph Registry、Query Executor、Cache/Host/権限Engineは本節から導入しない。正式TEI Query/Provider、Studio/SHO、外部Consumer、Owner意味受理は引き続き**NOT RUN**。
## 49. 組織分割・承継と比較可能性：同じ名称・同じ人数を同じ意味にしない（2026-11-02、設計候補）

### 49.1 識別子の継続と組織の承継は別の関係

§39〜48の一体Source・時点・Measure/Claim/Read依存を、部門の**分割・統合・改称・廃止**へ拡張する。この追補は既存P0-M（意味保存）とP0-V（最終状態）および#2510の分野別Corpusへの入力であり、新Core kind、汎用組織承継エンジン、専用UI/Hostを追加する採用決定ではない。

- **同一性**：Person ID、OrgUnit ID、Position ID、Membership occurrence IDは別々。表示名の継続、外部HRコードの再利用、二組織の名称一致からOrgUnitの同一性を推測しない。改称で同一性が続く場合と分割で新しい対象が生まれる場合はOwnerの意味規則・Source根拠で判断する。
- **承継**：`successorOf`等は案件の通常Relation/Profileとして表現する候補であり、`sameAs`ではない。承継の対象は人事配置、職位、指揮命令、費用帰属、報告単位、責任等ごとに異なる可能性がある。単なる承継線からMember、決裁権、Grantを全継承しない。
- **比較可能性**：歴史的組織D1、改編後D1a/D1b、報告用Group Gを混ぜて一本の「部門人数」系列にしない。比較には、Scope/軸、時間、Measure/grain、Rule版、明示的な集約・対応付け規則、実取得の完全性、Source/Provider cohortが必要。対応規則のない「同じ部署だったはず」は`unresolved`にする。
- **時間の独立**：valid-at（業務有効日）、known/recorded-at（その時点で把握されていた訂正）、published revision（外部へ確定提示した版）は別。遡及訂正後の再計算値を、当時の公開帳票や確定済み業務効果の値に上書きしない。

### 49.2 既存§39のP1/P2/P3・A1〜A4を用いた手計算Oracle（未実行）

下表は既存組織データに**明示的な合成配賦Rule**がある場合だけの期待値。FTEは当該fixtureの配賦値であって雇用・在籍・労働時間の普遍的意味ではない。D1は2027-07-01以降に新しいD1a/D1bへ分割されると仮定し、`D1 = D1a`という識別子同一視はしない。D2は継続する。

| 固定した観測文脈 | 関係出現と配賦（当該時点） | 部門FTE | 全Person distinct / 関係出現 |
| --- | --- | --- | --- |
| **旧体制** valid 2027-06-30 | A1=P1→D1:1.0、A2=P2→D1:0.6、A3=P2→D2:0.4、A4=P3→D2:1.0 | D1=1.6、D2=1.4 | **3人 / 4件** |
| **初回公開版 R1** valid 2027-07-01、known 2027-07-01 | 新規A1'=P1→D1a:1.0、A2'=P2→D1b:0.6、A3/A4はD2で継続 | D1a=1.0、D1b=0.6、D2=1.4 | **3人 / 4件** |
| **遡及訂正版 R2** valid 2027-07-01、known 2027-07-03 | A2'は当初から無効と訂正、A3のP2→D2配賦0.4→1.0に訂正。A1'/A4は不変 | D1a=1.0、D1b=0、D2=2.0 | **3人 / 3件** |

- R1とR2は**同じvalid日でも違う記録/公開根拠**を持つ。R1公開物の再現はR1を参照し、現在認識での再計算はR2を参照する。公開物の再現に必要なdigest/版が保全されていなければ`unverified`。上記の変化は合成規範の例であり、実システムでの遡及削除処理の可否・保管方式は別契約。
- Ownerが「旧D1と後継D1a+D1bを**FTEというMeasureについてのみ**比較可能」と受理したなら、旧D1=1.6／R1後継計=1.6／R2後継計=1.0を比較できる。ただし後継計が1.6でも組織同一性、人数の推移、承認権継承が確定したことにはならない。
- 同じ明示Groupでの**unique Person**は旧D1=2、R1後継=2、R2後継=1。部門別人数の単純加算が許されるかは兼務・多重経路に依存し、FTEの加法性から人数の加法性を推論しない（#2593）。
- 「D1bの現在人数0」は閉じた合成Sourceに限るOracle。実Providerのreadがpartialなら、0件応答・NOT EXISTSを全体の不存在へ昇格させない（#2387/#2628）。
- 承認Ruleが「D1の責任者」を選ぶ場合、改編後のD1a/D1b責任者やM1の在任先を後継Relationだけで自動決定しない。候補解決と現在の実行権限・職務分掌・最終Effectを別照合する（#2386 S6/#1174）。

### 49.3 既存Issueへ引き渡す反例（ORG-OC；新しいGateではない）

| 反例 | 識別すべき誤成功 | 独立した成功条件（設計候補） | Owner |
| --- | --- | --- | --- |
| OC-01 組織名/HRコード再利用 | D1→D1aを同一OrgUnit IDに書換 | ID継続とsuccessor RelationのSource/Accepted意味を分離 | #2386/#2495 |
| OC-02 部門分割の原子公開 | 同一revisionでD1とD1a/D1bが部分混在 | 変更集合の検証・公開版の一致を確認。不確実な外部Provider全体の原子性は主張しない | #2386 S3/#1807 |
| OC-03 同一valid日のR1/R2 | 最新値で「当時公開」の数値を置換 | report revisionとknown-atを固定して旧値を再現し、restated値は別Claim | #2582/#1803 |
| OC-04 比較系列の暗黙接続 | 階層の名称・位置から長期時系列を自動結合 | Compare用BridgeのScope/Measure/Rule受理がなければ`unresolved` | #2593/#2497 |
| OC-05 多重経路と人数/FTE | 4関係=4人、FTE一致=責任同一と断定 | unique Person、occurrence、FTE、責任候補を独立Claim | #2593/#2507 |
| OC-06 R2での局所失効 | R1のD1b値・比較結果・並び順を現行と表示 | Source訂正→Queryの非表示依存→Claim→UI/SHOの資格を用途別に再評価 | #2582/#2586 |
| OC-07 部分Provider | D1bの0行を不存在確定とする | Scope/actual read witness/cohort/completeを証拠化し未確認を保留 | #2622/#2628 |
| OC-08 承継からのAction | 後継部門の担当へ旧D1決裁権を移す | Owner Ruleと実Host Grant/Target/commitを再検証。承継はGrantではない | #2598/#1174 |

**段階別証拠**：手計算表はE0期待のみ（本追補の新規fixture・試験は**NOT RUN**）。Draft #2596の**固定HEAD `f2a8be6b9fed1e59b59eec86b06c1c7862ab62b6`に対するNode合成166件SUCCESS**は既存反例の限定証拠であり、ORG-OC-01〜08の実行証拠ではない。最初に独立FixtureでR1/R2の再現性と明示Bridgeなしの拒否を検証し、次に#2586で実TEI Data/Relation→Query→Context/Measure→複数Consumerの同一試行を確かめる。最後に#2386 S3/P0-Vと#1174の実Provider/Effectへ引き渡す。通常組織Dataに専用ACLを加えず、保護指定された個別項目のみ既存の保護契約に従う。Ownerの業務意味受理、現在mainでの統合適合、実DB/Studio/SHO/Hostの受入はいずれも**未確認**。
## 50. 組織承継の固定版から現在の操作へ：Role依存・取得経路・再束縛を独立に資格化（2026-11-03、他Workstream横断の採用前設計）

### 50.1 重要な更新：Reference #2596はmain統合済み、次の合成段階は別Draft #2655

2026-11-02 18:33Zに[PR #2596](https://github.com/hat47x/tei-platform/pull/2596)は**merged**へ変化した（merge commit `3d7819de52e135972c377cbbf337801af7016165`）。前節までの「#2596はDraft」はその時点の履歴記述であり、現在状態ではない。#2596の固定HEAD `f2a8be6...`に対するNode 166件成功は、その候補の**合成Reference資格**の範囲に限られる。main統合は正式なTEI Canonical/Query/Provider/Studio/Hostの縦断成功や業務Ownerの意味受理を意味しない。

§49の組織分割・承継を実行可能な局所反例に進める[別Draft #2655](https://github.com/hat47x/tei-platform/pull/2655)を、mainの既存Referenceを改変せずに作成した。単独 `verify-succession.mjs`の**16件のV8局所Dry-run成功**は、Node CIの成功とは区別する。Node exact-head・TEI製品接続は別照合する。

### 50.2 横断の中心問題：同じ組織図/表示結果でも、今使える根拠は同じとは限らない

一つのAccepted Sourceからの設計、通常組織Dataの運用Read、Owner Rule、外部Providerの実取得、表示/SHO文書、更新対象、実Effectを**別の資格**として比較する。Everything is Dataの一般Role/標準Data構造（#2619/#2620）、表層→意味候補（#988/#2625/#2639）、明示Data Mapping（#2506/#2624）、Provider Binding（#2611/#2622/#2628）、Context/Pattern（#2507）、Claim再評価（#2582）、対象Intent（#2598）、Effect（#1174）、消費物の固定（#1803/SHO）の**既存担当**を接続するだけであり、本Issueに第二正本を作らない。

| 別々に固定・確認するもの | 組織改編の反例 | 失ってはならない区別 |
| --- | --- | --- |
| Authoring Source / Accepted Meaning / Role依存Pin | D1→D1a/D1bとBridge規則の版、同じDisplay名・異なるRole定義 | 表層記述/Plugin候補≠受理済み意味。Role依存の旧版利用を現行資格に昇格しない |
| 外部IDのissuer/scope/時点とTEI Subject/Relation occurrence | 人事コード`C42`を旧D1・新D1bで再利用、旧A2と新A2new | コード・氏名・組織名・レコード位置から同一性を自動確定しない |
| Function宣言とProvider実Route/Read Witness/Cohort | ReplicaではR1、PrimaryではR2。両方のsnapshotラベルが`s7` | Query/Mapping一致≠実読み取り母集団一致。報告値の等しさ≠物理取得の正しさ |
| Query全依存/必要集合/Claim/grain | D1b 0行、非表示AllocationでFilter/Sort/EXISTS、Person対FTE | 出力値Lineageだけで再評価しない。部分0件≠組織不在、複数経路≠複数Person |
| Projection/資料の版と公開状態 | R1公開報告は当時のR1値、R2は遡及改訂版 | 過去の公開物の再現と現時点評価/再発行は別のArtifact/Claim |
| Selection/Intent/Request/実Effect | 旧A2の画面選択→新A2newの更新候補、同じPerson P2 | Relationの承継で書込対象は自動移動しない。Owner Rule・最新Host Grant・実Target照合を別実施 |

**反例世界A/B**：同一の改編後valid日2027-07-01、同一Person P1/P2/P3、同一旧D1後継定義でも、known-at R1ではD1b所属A2newがありFTE0.6、R2では遡及訂正でA2newがなくD1b FTE0である。R1由来の選択A2new、承認候補、比較図、SHO文書をR2の現在資格に無条件で再使用しない。同時に無関係なD2 Person P3の恒常ID・通常Data読取りを過剰失効/遮断しない。

### 50.3 比較Bridge・Update Mapping・Authorityを混ぜない

- **Compare Bridge**：例えば`old D1 → new D1a+D1b`を、案件Ownerが受理したときだけ**FTE × 範囲 × 時点 × 集計grain × 版**を限定して比較する。FTEの旧160/新160一致から`sameOrg`、Person数同一、Ruleの意味適合、決裁権継承を主張しない。別Measureで比較するなら別根拠。
- **Read/Context Mapping**：通常のTEI組織Dataを標準Data/Relationとして、Functionが明示選択した範囲を読み込む。宣言の全件取得≠実Providerの全件証明。外部Sourceの権威は項目ごと・期間ごとに異なる場合があり、`C42`再利用を誤結合させない。通常Dataへ組織専用ACLは足さない。
- **Write/Operation Mapping**：旧A2の削除Intentと新A2newの変更Intentは別。Source/Meaning/Context epoch/Anchor/Relation occurrence/Provider/期待版を既存Evidenceから再解決できない場合、暗黙の逆投影や`unlink`を実行しない。手書きResolverやOperationID Registryを重複実装しない。
- **現在のAuthority/Effect**：人事の業務責任と現在の実Principal/Grantを別に照合する。旧責任者のApprovalを再配置しただけでEffect済みとしない。複数Provider・非同期ACK/部分成功の場合、単一画面Saveで全体原子性を偽装しない。

### 50.4 使用目的に相対的な再評価（局所維持と必須失効の比較）

**変更源を区別**：1) Source/Role定義の変更、2) 業務valid/recorded訂正、3) QueryのWHERE/ORDER/EXISTSや非表示入力、4) Context Mapping/Provider route・cohort、5) Bridge/Measure/Owner Rule、6) Selection epoch、7) 現在のGrant/Effect。これらを単一の「変更があったら全UI無効」へ潰さない。

| 変更 | 局所維持の候補 | 再資格化・拒否が必要な候補 |
| --- | --- | --- |
| R1→R2のA2new消滅 | 同一Person P3のIDと、影響がないと確認された無関係なD2表示 | D1bの所属/人数/FTE、後継D1比較、A2new選択、依存するApproval/SHO現在版 |
| D1a表示名のみ変更 | Member ID/Relation/値が不変で依存を確認できたMeasure | 名前を出力するTable/Diagram/Published Artifact、テキスト検索の条件 |
| Bridge規則・Role依存Pinの変更 | 独立した元Membershipの参照 | 比較Claimの現行意味適合とそのArtifact。既往R1 publicationの固定版は別保存 |
| Provider routeがReplica→Primary | Meaningの受理済みRelation定義 | 実Read/完全性/時点/結果とClaim、Operationの利用時資格 |
| Grant失効のみ | 通常の組織Data意味と過去の監査記録 | 今後の更新/承認可否。過去Effectの取り消しと混同しない |

**局所維持の立証責任**：必要Dependencyの関係経路・否定依存（空集合）・Ruleの非表示入力・未解析領域・集計grain・source/role/adapter版を把握できた範囲のみ。unknown/opaque/部分取得では`unverified`として、値同一や同じ図形から同値を宣言しない。詳細は#2582/#2635/#2586へ。

### 50.5 検証の実装経路・Owner受入票

1. **既存合成Referenceの継続**：#2655（Draft）でORG-OCのうち組織ID、R1/R2の時間、Person/Relation/FTE、明示Bridge、Unknown Read、外部コード再利用、旧選択の不適合を16件で識別する。Oracleは**自作の閉じたFixtureでの限定期待値**。Source/Provider実取得の真実性は証明しない。将来の独立Oracle/Mutationで誤成功が落ちるか比較する（#2510/#2514）。
2. **標準Role/Meaningへの再束縛**：#2620/#2638のRole Pin候補、#2625/#2639の表層意味候補と、標準Data/Relationの実Semantic IDを結ぶ。Plugin更新による候補発見と明示選択済み意味の変更を混同しない。採用前にCore enum/Plugin手入力Ontologyは増やさない。
3. **実TEI縦断**：#2586へ同一固定Source/Scenarioの`validAt+knownAt+scope+Mapping+Route+Rule/Bridge+Consumer`を渡し、Query→Function Context→Claim/Measure→Table/SHOと、旧A2newに対するIntent候補を再束縛できるかHeadlessで確認。可視出力とQueryの非出力依存を照合し、現在実Readが観測されない経路は`unverified`。
4. **実Effectの別検証**：#2598/#1174へ現行対象と最終post-imageの照合を移す。P0-Vでは組織承継の候補選定と最終状態保証を分離し、影響するOwner Ruleが対象Tx中で破られた場合の拒否を観測。R1の既往確定EffectをR2の意味適合・現在Grantへ昇格しない。
5. **複数Consumerの固定成果物**：#1803/SHOへR1公開版の再現資料、R2再計算資料、用途限定Bridgeの出典/受理版、対象Sliceの完全性状態を渡す。Diagram/Graphvizは共有Data Contextからの用途別Projectionであり別Model正本としない（#2497/#1124/#2619）。

**記録票の最小列**：Trial ID、固定Model/Source/Role Pin/Rule/Bridge版、validAt/knownAt/publication revision、Person/Org/Relation ID、Query非出力依存、Function宣言、Provider実Route/Read Witness/Cohort、Measure/grain、Consumer/Artifact版、Intent選択・Driver Request・Effect Receipt・独立Read、試験Tool/Runner/head SHA、Oracle作成者、Owner採否、`unverified`理由。それぞれ必要な範囲だけ既存Evidenceへの参照で保持し、新たな巨大Context structを標準化しない。

**判定境界**：#2596のmain統合はE0局所合成Referenceの履歴事実。#2655新規16件は今回V8局所成功のみで、Node exact-head/CIは未確認。以上を実TEI Data/Relation、実Query/Provider/Host/SHO、改編業務Owner受理、配備資格のPASSに合算しない。組織Data通常利用を妨げる特別ACL、TEI独自Host、第二Rule/Workflow/Authorization/Source正本を採用しない。

## 51. 組織改編中の業務責任Coverageと進行中Caseの移管：承継・担当・実行許可を分離する（2026-11-03：他Workstream横断、採用前）

### 51.1 §49〜50の残課題：組織承継≠進行中Caseの責任移管

旧D1を2027-07-01にD1a/D1bへ分割する§49〜50の例では、FTE比較Bridgeや後継Relationがあっても、改編前から進行中の購買申請Q1を誰が引き継ぐかは未定である。旧D1の組織図をD1a/D1bへ張り替えただけでCase担当・決裁候補・実行Authorityまで移すと、責任の空白や二重決裁を見逃す。逆に全Domainへ単一責任組織を強制すると、共同責任・合議制・学際プロジェクトを破壊する。

**Responsibility Coverage（責任充足）を新しい固定Core型ではなく、既存Data/Relation/受理済みRuleを用途・時点・取得Scopeで評価したClaimとして扱う**。意味と資格を分ける：

| 区別 | 契約上の意味 | そこから自動推論しないもの |
| --- | --- | --- |
| Org succession | D1→D1a/D1b。軸・valid/known・Sourceがある関係 | 同一OrgUnit、全Case移管、Person/Position、Grant |
| Case accountability | Q1→D1等、個別Case・期間・目的に対する責任Relation occurrence | 部門の後継線だけから移管完了 |
| Responsibility rule | Ownerが選ぶ「単一責任」「共同責任」「合議体」「責任不要」等の基準・多重度 | 全組織/全業務に共通の単一責任者 |
| Candidate resolver | 指揮・案件担当・代理など目的別の候補導出 | 認証済みPrincipal、現在Grant、最終承認 |
| Effect / observation | 現在Target・post-image・Receipt・独立Read | Preview・同一画面Save・ACKのみからの完了認定 |

組織Dataは他の標準Dataと同様に参照し、モジュール全体への特殊ACLは追加しない。保護指定された特定項目と実外部HostのAuthorityは、既存の個別契約で扱う。中央責任Registry、第二Workflow Engine、独自Hostは作らない。

### 51.2 Coverageの成立・不成立・不明を区別する

説明用記法 Coverage(Q1, purpose, validAt, knownAt, ruleRevision, scope, readEvidence) は正式API名やDSL構文の採用ではない。最初にOwner受理済みの期待多重度・対象Relation軸・発効日・旧案件取扱いを選び、必要なRelation集合とCase母集団の観測資格を別に確認する。

- **established-for-scope**：同じ用途・Rule版・時点と確認した観測Scope内で、Ownerが選んだ多重度を満たす。実Operation許可・全Case移管済みは意味しない。
- **ambiguous/violated**：単一責任を要求するRuleの下で、同時有効な異なる責任先2件を実観測すれば、partial Pageでも違反の正の証人になり得る。共同責任Ruleであれば同じ2件は違反でない。
- **unassigned-for-scope**：責任必須のRuleで、必要なRelation集合が閉じていると確認できて初めて対象Scope内の責任先なしを断言できる。0件Page・古いReplica・候補なし表示だけでは成立しない。
- **unresolved/unverified**：移管Rule未受理、Scope・非出力条件・Provider Cohort未確認、Rule版不一致、読取証拠なし。未割当て・業務拒否・技術失敗を一つのfalseへ潰さない。

**2件存在**という多重度違反には正の証人が使える一方、**0件**や**全件移管済み**には対象集合の完全性が必要となる。#2387のEXISTS/NOT EXISTS、#2628実取得、#2582のClaim相対再評価と同じ非対称性であり、別の汎用証明器を作らない。閉じた小Fixtureでは手書きOracleと明示0件解釈で検証し、万能な全件証明を義務化しない。

### 51.3 既存§49のR1/R2へ進行中Q1を重ねる手計算Oracle（**NOT RUN**）

§49のP1/P2/P3、A1〜A4、旧D1→D1a/D1bと、R1（valid=2027-07-01, known=07-01）・R2（valid=同日, known=07-03）を使う。Q1は2027-06-30に旧D1責任で申請中と仮定する。FTE比較BridgeはCase移管の根拠でない。

| 反例 | 入力・変更 | 独立Expectation（設計候補） |
| --- | --- | --- |
| ORG-RC-01 | 7/1にD1a/D1bへ分割、successionのみ | Q1移管先はunresolved。見た目のTree親やFTE比率で選ばない |
| ORG-RC-02 | Owner受理済み単一責任Rule、Q1→D1aの有効Relation、同版の閉じた観測 | D1a責任のScope内Claimのみ成立候補。D1a担当者の現在Grantは別 |
| ORG-RC-03 | Q1→D1aとQ1→D1bが同時有効、Ruleは単一責任 | 多重度違反。表示Treeで片側を隠しても消えない |
| ORG-RC-04 | RC-03の2関係、Ruleは受理済み共同責任 | 多重度違反とは判定しない。共同承認の成立は別Rule |
| ORG-RC-05 | Q1責任関係が部分Pageで0件、またはReplica/Primaryのknown-atに差 | unassignedや完了を断言せず、scope/cohort/否定依存が未知ならunresolved |
| ORG-RC-06 | 申請は改編前、承認実行は改編後 | 申請時固定／承認時再解決／明示移管待ちのいずれを採るかOwner選択。暗黙切替禁止 |
| ORG-RC-07 | R1時点のQ1移管説明を公開後、R2で遡及訂正 | R1成果物を固定再現。R2は別Claim/改訂文書。既往Effectの自動巻戻しなし |
| ORG-RC-08 | Q1→D1a候補確認後、同一Txの後続Mutationで責任Rule前提が破れる | Owner-write条件が最終post-imageで偽なら、保証可能なAdapterではCommit拒否 |
| ORG-RC-09 | 兼務・代理を根拠に自己承認、旧Grant失効、候補は表示可 | 業務上のSoD、実Principal・現在Grant/epoch、委任Scope、実Targetは個別再確認 |
| ORG-RC-10 | Caseの母集団が部分取得、画面上の数件が移管済み | Case一覧の完全性と個別CaseのCoverageを区別し全件完了Claimを保留 |

通常の部門図・FTE・Person IDが同じでも、Case ID、責任Relation occurrence、Owner Rule版、現在Grant、実書込Targetは同じとは限らない。R1公開説明・R2現行照会・その後のEffectを別々の資格として記録する。

### 51.4 計画への引渡しと順序（新Gateなし）

1. **P0-M／意味（#2386/#1126/#2510）**：既存Data/Relation/RuleでQ1の旧責任Relationと新責任Relation、successionとの違いを表現。RC-01〜07は既存ORG-OCの共有Sourceに追加するScenario/Expectedとし、新Org専用Schemaや第二Rule Engineを追加しない。
2. **Query・取得（#2387/#2506/#2622/#2628/#2586）**：責任関係の正負の依存、非出力WHERE/NOT EXISTS、valid/known/Route/read cohort、Function Data Mappingを同一試行で結ぶ。さらに「対象Caseの全件」と「各Caseの責任Relation全件」の二つのScopeを別に観測。暗黙のProvider Fetchや架空CLI/APIを作らない。
3. **再評価・標準UI・SHO（#2582/#2507/#2497/#1124/#1803）**：RC-01〜07の変更に対し依存する候補/未割当て/図表/SHO現在Claimだけを再評価し、無関係なPerson/Caseを根拠なく全失効しない。公開R1成果物をR2で上書きせず、標準Table/Tree/Graph/差分に未決関係と根拠を投影する。
4. **P0-V／実行（#1129/#2598/#1174/#2499）**：Case移管候補→Owner受理→実Request Target→現在Grant/SoDと最終post-image→Receipt→独立Readを分離する。低水準Script・他ProviderのEnforcement Coverageは実証までunknown。複数Providerの一括Saveに架空の原子性を与えない。
5. **検証と横断優先順位（#1131/#2514/#1119）**：既存§49〜50の合成Sourceと別ScenarioにRCの独立手書きExpectedを固定し、局所Reference→正式TEI Loader/Query/Context→実Provider/Effect→複数Consumerの順に比較する。#1119の実DB/PostgreSQLとOwner-writeの優先度は維持。既存#2596のmain統合・#2655の局所succession試験は新RC項目のPASSではない。

**共通証拠票**：Case/責任Relation occurrence、Source/Role/Rule版、valid/known/publication、Org successorとCase migrationの別根拠、Ownerの単一/共同責任選択、Case母集団・責任関係の実取得Scope/cohort/complete、候補と実Principal/Grant、Consumer/Artifact、実Request/Effect/独立Read、固定run/headと独立Oracle、Owner採否・未実施理由。巨大な共通Context structを作らず既存証拠を参照する。

**未決事項**：進行中Caseの申請時固定／承認時再解決／明示移管、単一/共同責任の範囲、遡及訂正の業務効果、未割当て処理は各業務Owner判断。本節は**採用前計画**であり、ORG-RC-01〜10は**実装・実行・実TEI/DB/Host/Owner受理ともNOT RUN**。組織Data専用ACL、TEI独自Host、第二Workflow/Authorization/Canonicalを増設しない。
## 52. 組織Viewの表示済み資格・負依存・編集保留：二つの時間と三つのConsumer境界（2026-11-03、横断の採用前Pressure）

### 52.1 §51の責任充足から「表示済みの現在資格」へ

§51のCase責任Coverageと§46〜48のProvider/Query根拠を、**結果取得時に適格であっても表示時や操作時には適格でない**状況へ延長する。これはTEI Studioの専用組織画面を新設する話ではなく、既存標準Workbench/View/Editing Session、Function Data Context、SHOを同じClaim根拠で動かせるかを測るConsumer側の反証である。

- **応答の後着拒否**：Request R1（Anchor D1、Context Instance I1、selection epoch 7）に対して読んだ所属A1/A2が、次のRequest R2（Anchor D2、epoch 8）後に到着した場合、R1を現行Selectionへ描画しない。表示列/Person IDが似ていてもreadTokenの意味・文脈・選択の一致が必要。UI response-orderだけの防止は、Source/Role/Providerの変更を補完しない。
- **既表示の失効**：画面に既にR1結果を描いた後、Source Acceptance、Role依存Pin、known-at / Provider route、選択epoch、Rule/Queryの依存入力が変わる場合は、影響するClaimの**現在資格を撤回/未検証表示**する。後着拒否だけでは旧表示の有効性は変わらない。明確な影響を受けないD2/P3のID等は、依存閉包が確認できれば保持候補にする。
- **変更途中の入力**：表示結果とユーザーの未保存Patchは別のState。後着Responseや別Anchor/Context Instanceへの選択がDirty Patchを無断消去したり、旧A2の解除を新A2new／同一Person P2のA3へ無断再束縛したりしない。新しいTransaction ManagerやEditing Registryを本Issueでは設けない。
- **通常組織Dataのアクセス**：この鮮度・意味資格は組織全体の機密性を示すものではない。通常の所属/職位は標準Dataと同じように利用できる。特別保護項目のRead/Disclosureと、実Hostの変更Authorityは各々既存の境界で判断する。

### 52.2 旧結果が残る三つの「同じ見た目」反例

| 反例 | 見た目の誤った推論 | 必須の別証拠・判定 |
| --- | --- | --- |
| **F-1：Same snapshot s7** | replica/primaryのsnapshot名が`s7`、組織Data Source版が同じだからR1表示を現行へ流用できる | route/provider/alias/mapping/valid-at/known-at/Read cohortを区別。既存合成§46ではR1 D1=A1/A2、R2 D1=A1 |
| **F-2：Same visible rows** | WHERE/ORDER/EXISTSに使った非表示Data/ProjectやRole Ruleが改訂されても表示項目が同じならClaim再利用 | Value LineageとControl/Existence/Rule Footprintを別に扱う。依存抽出unknownなら`unverified`。空配列も対象/Predicate/取得Scope/存在否定への依存を持つ |
| **F-3：Same Person, different edge** | P2を選んでいたから旧A2の編集を新所属A2newや別のA3へ適用できる | Relation occurrence、Context/Anchor/epoch、Source・Role/Query版、対象の現在性、Dirty Patch帰属とAction/Requestを明示照合。候補をEffect資格に昇格しない |

**偽同値の追加負例**：Case Q1について対象時点で責任Relationが0件の二世界があっても、「過去に一度も担当がなかった」という業務規則を採るなら区間内0→1→0の中間事実が必要。**現在0件**のClaimは、Ruleが現在時点のみを対象とし実際の対象Collectionが完結している場合に限り成立する。中間履歴の完備性を全業務Ruleに義務化するのではなく、Ownerが採用する規範に対応して必要性を判断する。正の多重責任Witnessは部分Pageでも違反を示せる一方、0件・全件移管済みは必要Collection/Cohortが閉じている場合に限る（§51）。

### 52.3 「応答を描く」と「公開を保つ」と「実行する」を別判定する

1. **取得・利用時の資格**：同じSource/Accepted meaning/Role/Query IDだけでなく、Context instance/epoch、Anchor、選択Relation occurrence、valid/known、実Provider routeとread witness、必要Dependency/Result sliceを既存証拠への参照で再解決する。metadata不足なら表示を無条件に禁止するのではなく、一般L0のread-only Viewと、`unresolved/unverified`の説明対象を分ける（#2631）。
2. **表示済みClaimの資格**：現在のChange source と対象ClaimのDependencyを照合し、影響する表示の再評価・旧根拠の撤回を行う。表示済みデータ自体を自動削除したり、R1の公開SHO文書をR2値で上書きしない。Source/Role/Provider変更時に依存欠落を`no effect`と判定しない。
3. **編集・確定の資格**：可視のAction候補、保存待ちPatch、Capability束縛後のRequest target/epoch/Grant/SoD、Effect/Receipt/独立Readを分離する。旧関係A2から新A2newへの自動移管はBusiness ActionのOwner受理がある場合でも再解決が必要。複数Provider Save Groupは保証された原子境界を超えて`all committed`と断言しない。

**複数Claimの共同評価**：表示用Membership、FTE、Q1責任候補が別route/known-atで計算された場合、同じ`s7`や同一Person IDを根拠に同一Cohortを主張しない。共同Claimの時点・Source/Rule/Measure Scope・actual read sessionが未一致なら、合算した断定ではなく`distinct/unverified`とする。単一Providerか否かだけを根拠にせず、実トランザクション/実Providerが返すWitnessを#2628で確認する。

### 52.4 具体的な独立Referenceと受入経路

[独立Draft #2655](https://github.com/hat47x/tei-platform/pull/2655)へ`reference/org-semantic-views/verify-consumer-freshness.mjs`を追加。これはmain統合済み#2596の同一合成Source `org-synthetic-r7`とScenarioを**importして**おり、§49〜51の独立succession Caseを差し替えない。VF-01〜24で、replica/primaryのD1=A1/A2対A1、snapshot名一致、旧epoch Response拒否、物理Read unknown/partial、Role Pin差、既表示の撤回、Dirty Patch保持、P2/A2/A3、空・二重責任の非対称性、非出力Dependency、0→1→0、共同Cohort、非原子Save Groupを対照する。

- **局所実測**：GitHub readbackしたテストSource Blob `160cc7ef8f141923516bfc446533b6bc92b9d3bc`と既存共有fixtureの内容をV8互換Runnerへ取り込み、Node importをshimに置換して**24/24局所検証PASS**。この結果は**Node CLI/Actions exact-headのPASSではない**。
- **今後のNode/CI**：新テストを既存Reference exact-head Workflowに追加。完了したrunのfixed head、Node版、テスト件数、clean stateを別確認するまでcurrent-head CI PASSと呼ばない。§51の追加RC試験についても固定HEADが異なれば証拠を別に管理。
- **実製品への引渡し**：#2631/#1124へ実Workbenchの表示後失効と後着応答、#2597/#2601へSession/Dirty Patch/Save Group、#2506/#2582/#2635へSource/Role/Query非出力依存、#2628/#2611へ実Provider/cohort、#2516へConsumer別開示、#2586へ同一固定Scenario E2E、#2598/#1174へ実Request/Effect。TEI実製品の一気通貫、実Host/DB/Studio/SHO、業務Owner受理は**NOT RUN**。

**採否・拡張の停止線**：標準Dataを普通に使えるL0ケースを退行させず、Type/Relation/Roleの明示情報の深さに応じて説明の精度を上げる。開発者へ追加Ontology記入を義務化しない。新Core kind/公開Context巨大struct/専用組織ACL/第二Query・UI・Event Store/独自Hostを先行実装しない。ここでのV8 fixtureの`witnessed`は合成条件であり、実Providerの物理取得を証明しない。


### 52.5 2026-11-03のmain統合済み部品と未接続箇所

関連する別PRの**GitHub実状態**を確認したところ、組織合成Reference #2596のほか、標準Function別Mapping/Rule Footprintの[PR #2624](https://github.com/hat47x/tei-platform/pull/2624)、Provider route/cohort合成の[PR #2627](https://github.com/hat47x/tei-platform/pull/2627)、CLIからConsumer・Source資格までの[PR #2626](https://github.com/hat47x/tei-platform/pull/2626)、Everything is Data横断受入の[PR #2629](https://github.com/hat47x/tei-platform/pull/2629)は**merged**。これは「個別Component/Referenceがmainにある」という状態に限る。反対に、実Workbench/open-world表示資格[PR #2631](https://github.com/hat47x/tei-platform/pull/2631)、複数Editing Context[PR #2601](https://github.com/hat47x/tei-platform/pull/2601)、追加組織RC/VF [PR #2655](https://github.com/hat47x/tei-platform/pull/2655)は**Draft/未統合**（2026-11-03再照合時）。#2586で同じMeaning/Query/Context/実Provider/Consumer/Actionを通した一つの試行による適合をまだ確認していない。

**統合順**：まず#2586の一固定組織Scenarioを用い、mainにあるReference/実CLIの受渡し可能なID・実API・欠落Edgeを静的照合する。次に実Query/Providerから得たread witnessがない箇所を`unverified`として保持し、Table/Graph/SHO・編集Sessionの旧選択/既表示資格を照合する。最後に同じScenarioで実Request/Host Grant/Effectと独立readを照合する。**merge済み部品の存在、複数PRの各局所PASS、表示値一致だけを足し算して製品E2E成功へ昇格しない**。#1119の既存Priority/Gateを変えず、未成熟な追加Engineや完全な組織専用Schemaの導入は避ける。

## 53. 観測の完全性は行集合と属性値で異なる：組織Query・Rule・SHOの不確実性を保持する（2026-11-03：Everything is Data/動的依存閉包との横断、採用前）

### 53.1 課題：全行を取得しても必要属性を観測したとは限らない

§46〜52ではProviderの実Read/Claim完全性、0件・非表示依存・既表示失効を区別した。しかし**行集合のcomplete**から`Allocation`、`Case responsibility status`、`Role版`等の**個々の必要値が取得済み**とは導けない。逆に特定属性の値が取得済みでも、対象Relation集合がpartialなら全称判定・不存在を導けない。組織だけの特殊な例外ではなく、Everything is Dataの通常Datasetに普遍的な問題である。

| 必要な観測 | 例 | 欠けたとき |
| --- | --- | --- |
| 対象集合・Relation occurrenceの範囲 | D1所属 A1/A2 の列挙、D1bの0件、Case Q1の責任集合 | 集合全体の人数・NOT EXISTS・全件移管済みを確定しない |
| 属性の観測状態・Rule依存 | A1/A2の配賦比率、`DepartmentCapacity`、非表示WHERE/ORDERキー | 数値集計・Validation・ソート/フィルタの完全結果を確定しない |
| 属性値の意味とNULL | `Allocation` が観測済みnull／未要求／取得不明／値0 | nullを0、未要求をNULL、非開示を不存在に読み替えない |
| スコープと時点 | valid-at / known-at、Source/Role/Query/Mapping版 | 別時点の属性値で同時点のMembership Claimを成立させない |
| 取得証拠 | どのProvider/Route/Read SessionからどのField/Relationを読んだか | Declared Mappingや画面表示だけでphysical read・cohort一致を主張しない |
| 利用・出力 | Tableにidだけ、Ruleにcapacity、SHOの再計算表 | 表示の正しさとRule入力充足・公開版適合・実書込許可を別資格化 |

**観測状態の分析用対照**：`observed-value`、`observed-null`、`not-requested`、`unobserved`、`unknown/unsupported`を区別して診断する。これは**正式なCore enumや新Public schemaを定義するものではない**。既存Provider/Context/Source証拠への参照で説明できればよく、案件固有のNULL意味・保護対象の有無・実施対象はOwnerの契約で定める。「未観測」を業務上のfalseとして処理しない。

### 53.2 同じD1の二人が表示される反例（ORG-FO；独立した受入期待）

閉じた合成DatasetにPerson P1/P2、D1 Membership A1/A2、Allocation A1=100/A2=60、試験用Capacity(D1)=180を置く。表示は`id/person/dept`のみで同じでも、Query/Ruleに要求されるInputの有無とRead Cohortが違う。比較Ruleは`sum(allocation) <= capacity`という**架空の試験規則**であり、実人事ルールや実TEIのAuthorityを意味しない。

| ケース | 観測・変更 | 必要な限定判定 |
| --- | --- | --- |
| FO-01 | 行A1/A2の集合はcomplete、Allocationは両方未要求 | 単純Member一覧の2件表示は可能。FTE=1.6やCapacity判定は`unverified` |
| FO-02 | 行集合complete、A1の値100だけ観測、A2の値はunobserved | 見えているA1だけを全件合計とせずFTE Claim保留 |
| FO-03 | A2は値nullを**観測**（0ではない） | null/0/未観測を区別。Owner NULL規則不明なら集計`unresolved` |
| FO-04 | A2値0を**観測** | 行は存在し続け、FTEは100。0値からA2所属不存在を推論しない |
| FO-05 | A1=100,A2=60、Capacity=180を同じ適格Cohortで取得 | 試験Ruleは成立候補。ただし業務意味・Action/Grantとは別 |
| FO-06 | 表示同一でCapacityだけ180→150に訂正 | 表示Member Claimは保持候補、Rule Outcomeは再資格化 |
| FO-07 | WHERE Allocation>=70でA2値未観測 | 表示IDが同じでもFilter全件結果は`unverified` |
| FO-08 | ORDER Allocation DESC、値またはTie規則未観測 | 既表示の並び/ページ現在資格を主張しない |
| FO-09 | 行集合partial 1/2、観測済みA1値100 | A1存在の正のWitnessは維持可能。D1全体FTE・人数・NOT EXISTSは保留 |
| FO-10 | Q1責任者候補が2件**実観測**、単一責任Rule | 正の多重度違反はpartialでも説明候補。一方、0件で未割当て確定には必要集合の閉包が要る |
| FO-11 | 同じsnapshot名だがroute/known-at/Field取得が異なる | Join済みFTEとCapacityを同じRead Cohortと見なさず`unverified` |
| FO-12 | Source/Role Pin/Mappingが変化、表示IDは同じ | 依存Footprintを再評価し、未Pin/未解析は「無影響」としない |
| FO-13 | R1公開SHOとR2現在再計算で同じPerson一覧、FTE入力版は異なる | 公開R1の再現とR2現在Claimを別成果物・別資格とする |
| FO-14 | 別Context/Selection epochで同じA2が再表示 | 表示対象IDの一致だけで古い応答・Dirty Patch・Operation targetを現在資格にしない |
| FO-15 | 画面に表示しない追加FieldをProviderが実取得 | Outputから取得Field集合を逆推定しない。実Read witnessがないなら`unverified` |
| FO-16 | 通常の組織Dataと個別に保護指定されたFieldが共存 | 組織全体を特殊ACL対象にせず、具体的保護指定/Consumer開示と通常内部Readを別判定 |

`full rows`と`all required fields observed`は直交する。Fieldの一部がunknownでも**影響しない用途に限って**L0一覧等を表示できる。一方、Actionが必要とする隠れたField/Rule入力がunknownなら、一覧表示が成功していても実行許可にはならない。

### 53.3 Select/Validate・動的依存閉包・Ownerとの接続

- `select rows where allocation>0`は選別処理、`validate all existing D1 membership allocations>0`は**選別前の母集団**に対する全称規則。選別済み行だけから原集合の業務Validationを証明しない（#988/#2586）。Provider Pushdownや演算順序が変わると、取得Field、Error、NULL意味、診断/Timingが変わり得る。値一致だけで実行計画同値としない。
- Queryの出力列だけでなく、WHERE/ORDER/EXISTS/NOT EXISTS、Relation path、動的Binding、Role Pin、必要Field、Provider complete/cohort、Owner Rule版、Consumer Artifactを依存として調べる（#2635/#2582/#2600）。**値の同一性**と**利用資格の同一性**を分ける。部分依存・Opaqueは`unverified`であり、依存なしではない。
- Role/DSL/Plugin追加時は新たな候補の発見と既に受理済みの意味の同一性を区別する（#2620/#2638/#2639）。Plugin作者にメタオントロジーの追加注釈を一律義務付けない。
- Dataの通常Readは既存Data/Relationに従い行える。実Providerの必要取得・外部ConsumerへのDisclosure・現行HostのAction Authorityは**別の資格**。組織管理であることを理由に一律暗号化・匿名化・ACL/OS隔離しない。

### 53.4 実装・引継ぎと停止線

**第1段階（Synthetic E0）**：main統合済み#2596の既存合成Sourceと別Referenceを用いて、Field観測値/未観測/null/0、行集合のcomplete/partial、同表示・異Rule依存、別cohort、役割改版を反証可能な独立Oracleで検証する。**この節のFO-01〜16は計画時点ではNOT RUN**。Referenceを実装した場合は実行者・Source Blob・固定commitと試験版を別記する。

**第2段階（TEI Headless E1〜E2）**：#2506 Function Contextへ実際に渡る`Result Slice`、#2622/#2628のphysical Read Witness、#2387/#2635の非表示依存、#2624のRule Footprintを同じSource/Query/Provider/Scope/known-atで結合する。行範囲とField範囲を双方観測できないなら不適合/未検証として出す。#2586の同一Run E2Eが未成立なら既存個別PASSを合算しない。

**第3段階（Consumer/Effect E3〜E4）**：標準UI/Studio、SHO出力、TAI/外部Consumerが、その用途に必要なField観測資格と現在のRole/Source/Artifact版を保つか試す。編集では#2598のIntent→実Request Target、#1174の最終Effect/独立read、#1129のOwner-write Coverageを別検証する。実外部送出は#2516のDisclosure責務、実Host/OS隔離は特別保護条件がある時のみ。

**Owner**：組織意味#2386、Profile Corpus#2510、一般メタfacet#2495、Read#2622/#2628、Rule#2624、Query#2387/#2635、Context#2506、Claim#2582、Consumer E2E#2586、Operation#2598、Effect#1174。新Core FieldEvidence enum、新共通Host、新Query/Rule実行器、新納品Registry・組織専用ACLは採用しない。

**計測用受入票**：Case ID／Source/Meaning/Role Pin／Query/Rule/Operator／valid/known／Provider Route・Read Attempt／(a)行集合Scope+complete、(b)必要Fieldごとの実観測状態、(c)表示/Rule/Action各Dependency、(d)Consumer公開範囲、(e)実Target・Effect／独立Oracle／実行Runtime+SHA／Owner採否。記録は既存の型付きEvidenceへの参照で足りればよく、正式Schema拡張を先行決定しない。

### 53.5 新規合成Reference実装と検証結果（固定版限定）

- [Draft #2655](https://github.com/hat47x/tei-platform/pull/2655)に`reference/org-semantic-views/verify-field-observation.mjs`を追加（コミット`e0c3d1945690dd1e2f98fee68c6da62184872b11`）。FO-01〜16を**純粋合成fixture**で検査する。確認済みはV8互換シムによる**16/16局所PASS**（test/assert importを局所置換して実行）。これはNodeの`node --test`、Provider実Readや標準TEI Contextの結果ではない。
- exact-head Node合成Workflowに新ファイルを追加（コミット`53fb6a16030e9f6d63a43f280629fa548f1c1e82`）。この版に対する[Actions #41505887674](https://github.com/hat47x/tei-platform/actions/runs/41505887674)は参照時点で**queued**。完了ログとrunのhead SHAを確認する前はCI PASSと記録しない。
- 既存の組織PR #2596（main統合済み）、#2655内のORG-OC/RC/VF合成試験と、今回のFOの結果は、たとえ別々に成功しても正式TEI Query/Context/Provider/Studio/SHO/Hostの一気通貫証拠に合算しない。Owner意味受理・本番資格も未取得。

## 54. 合成OracleからTEI実Authoringへ：組織の第一Native縦断と不足意味の隔離（2026-11-03、既存#2586の実装前段）

### 54.1 今回、実経路へ移した部分と移していない部分

§39〜53と#2655は、多数の組織反例を独立合成モデルで実証/計画化したが、正式なTEI Parser→Semantic World→Operation Surfaceを通したという証拠ではなかった。他チャットで成熟したEverything is Data、Source→正式意味→操作導出→成果物→独立Readerという優先順（#2619/#1119、Draft #2667）を採用し、**新しい組織専用Coreを作らず、既存TEIの最短のNative入出力を先に通す**方針へ移す。

独立[Draft #2681](https://github.com/hat47x/tei-platform/pull/2681)に以下を追加した（現状は**実行結果待ち**）。
- `reference/org-headless-workspace/`：実際の`.tei` authoringソース。Person/OrgUnit/Membership/Position/Occupancyを別Dataとして宣言し、Membership→Person/OrgUnit、Occupancy→Person/Positionを通常の型付きRelationで宣言。Membershipの独立IDをPersistenceのPrimary Keyに結合し、Orgの照会Applicationをread-onlyにした。
- `internal/operations/org_headless_characterization_test.go`：独立JSON toyではなく既存`workspace.Load`/`SurfaceWorkspace`を消費し、Membershipの`list/read`とreadの入力が`membership_id`（Person IDや表示位置ではない）であること、OccupancyとMembershipのRelationが別であること、無根拠な書込Capability/権限が導出されないことを検査するGo試験。
- `.github/workflows/tei-org-headless-native-ci.yml`：候補commitの固定SHAをcheckoutし、`go test`、実CLI`tei validate`、`tei operations`、`tei artifacts`の順に実行し、`operations`のJSONを別Python Readerで点検する計画済みCI。Actions [#41510637322](https://github.com/hat47x/tei-platform/actions/runs/41510637322)は照会時**queued**。完了したrun/実際のログを確認するまでCLI・Go PASSを主張しない。

**重要な限定**：`.tei`に`validFrom`/`knownFrom`という通常Attributeを持つだけでは、bitemporal/as-of/遡及改訂の意味は実装されない。同じく`Position`と`Occupancy`のRelationから`Membership`を自動導出しない。`list/read`がread-only Applicationに導出されても実Provider Read、Role/Owner Rule、Case移管、権限・commitの証明にならない。今回のReferenceは実TEIモデルの第一段階であり、SQL/DB/実User操作/SHOまで到達していない。

### 54.2 E0〜E4の具体的昇格経路を固定し、合成試験の積算を停止

| 段階 | 今回観測対象 | 必須の不足証拠 / Owner |
| --- | --- | --- |
| E0：独立合成Reference | #2596はmain統合済み、#2655のOC/RC/VF/FOはV8局所合成・CI別確認 | 独立Oracleの期待値と操作的意味、公開実データではないこと / #2386/#2510 |
| **E1：TEI Authoring/Source** | #2681の実TEI Workspace→Loader→World/Relation→Operation Surface/Artifact | 候補固定SHA・実Go/CLI実行・2nd Readerの結果。業務有効時点や委任Ruleは未実装 / #1126/#2620/#1127 |
| E2：TEI Function/Query実利用 | 同じWorkspaceのSemantic IDを用い、実Query Analyzer（SQLGlot Worker）→DerivedIR、明示Function Context/Context Sliceを実結合 | WHERE/ORDER/EXISTS等の非出力依存、実Context Binding、行とFieldの取得状態、実Provider route・cohort / #2387/#2635/#2506/#2628/#2586 |
| E3：Consumerの実読み取り | Table/Graph/SHO/外部Consumerが同じ版のSubject/Relation occurrence/Claim/grain/時点を読み直す | 表示済み撤回、過去報告のR1再現とR2再計算、独立Readerの実利用、旧A2を新A2newに誤束縛しない / #1124/#1803/#2497/#2631 |
| E4：実Action/Effect | 受理済み業務Actionと現在Grant/SoDの下で実Request→post-image/Receipt→別Reader | Commit後の最終状態、複数Provider部分成功/再試行、Owner受理 / #2598/#1129/#1174 |

**試行の接続条件**：一つの固定`Source/Meaning/Role revision`＋`Query/Context/Provider/valid-at/known-at`＋`Consumer Artifact/Target`を参照可能にして、同じ試行をE1〜E4へ段階的に進める。合成DatasetのR1/R2の結果を`.tei` Schemaへ入力しただけで実DBデータにしたと称しない。次段のE2では、必要であれば**既存のScenario/Data fixture契約**を利用して明示的なレコードを流す。新たなOrg専用Provider、第二Parser、Universal Event Storeは作らない。

### 54.3 最小実行結果の採否票

- **Native正例**：TEIの実Loaderが五種類のData・所属/在任の別Relationを読み、`org_view`のread-only OperationSurfaceがMembership occurrence keyを保持する。CLI/Artifactの出力を実際に別Readerが確認できる。
- **Native負例**：Person P2の同じIDを理由にMembership A2/A3を単一occurrenceへ潰さない。`Occupancy ⇒ Membership`、`successor ⇒ Grant`、`read-only list ⇒ update permission`、`validFrom attribute ⇒ fully implemented bitemporal`、`unobserved field ⇒ null/zero`等の昇格をしない。
- **未成熟を明示**：現行Native ReferenceはData型・Relation/Operation導出までであり、R1/R2の実レコード・SQL Worker・Provider cohort・Rule capacity・SHO資料・実Host Effectの成功は何も示さない。`operations`のderived`create/update`が別モデルで現れたとしても実Capability Bindingのない実行許可ではない。
- **統合判定**：mainの正本コードとDraft #2681の差分・CI結果をレビュー後、#2586の同一固定試行へ引き渡す。#2655のNode synthetic CIと#2681のGo native CIは**別試行**であり、別々の成功を合成してE2E達成としない。#1119既存S0/J5・P0-a/P0-b等のGateや実DB優先度を変更しない。

**状態**：設計・native入力/試験/WorkflowをDraftに保存した段階。E1の実CLI/Go結果、E2〜E4の実Provider/Studio/SHO/Host、Owner意味受理は**未確認**。通常の組織Dataへの専用ACL、新Core固定種別、TEI独自Host、第二のRule/Workflow Engineは追加しない。

### 54.4 2026-11-03再実測：第一Native E1の資格を訂正

§54.1〜54.3は記載当時のqueued状態を履歴として残す。その後のGitHub Actionsを再照合した結果、[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)のfixed HEAD `8efe0d351a244b57fefd00b498a5b47136619ac5` に対する[run #41580077197](https://github.com/hat47x/tei-platform/actions/runs/41580077197)は**completed/success**。job `native-org-workspace`のexact-head source/clean検証、`go test ./internal/operations -run '^TestOrgHeadless' -count=1`、`go run ./cmd/tei validate`／`operations`／`artifacts`、独立JSON Reader、clean stateの各stepがsuccess。これは「**実TEI Authoringからread-only OperationSurface/ArtifactへのE1局所適合**」に限られる。PRは**open/未統合**（UI上のDraft flagはfalse）で、業務OwnerがAcceptanceした意味ではない。

また[PR #2655](https://github.com/hat47x/tei-platform/pull/2655)は2026-11-03 03:52Zに**main merged**、固定HEAD `53fb6a16030e9f6d63a43f280629fa548f35661`の[Node run #41531908837](https://github.com/hat47x/tei-platform/actions/runs/41531908837)も**success**。先行§52〜53のqueued/局所V8記録はその時点の履歴であり、現在のNode局所合成ReferenceはNative Node CIの結果も確認できる。ただしE0とE1の成功を足し算してE2/E3/E4を実証したとはしない。実SQL/Provider・Temporal Rule・SHO/UI・Commit/Receipt・Owner受理は未接続のままである。

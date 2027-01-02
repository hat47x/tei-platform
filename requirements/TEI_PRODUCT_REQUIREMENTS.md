# TEI製品要求

## 節の索引

各節はこの文書の一番上の見出しです。

- [この文書の位置づけ](#この文書の位置づけ)
- [RQ-001 業務上の意味を実装技術から独立して保持できること](#rq-001-業務上の意味を実装技術から独立して保持できること)
- [RQ-002 Authoring sourceとCanonical meaningを追跡できること](#rq-002-authoring-sourceとcanonical-meaningを追跡できること)
- [RQ-003 一つの関心事に暗黙の複数正本を作らないこと](#rq-003-一つの関心事に暗黙の複数正本を作らないこと)
- [RQ-004 Native assetをnativeなまま利用できること](#rq-004-native-assetをnativeなまま利用できること)
- [RQ-005 ApplicationとDatabaseをN:Mで扱えること](#rq-005-applicationとdatabaseをnmで扱えること)
- [RQ-006 Desired / Actual / Diff / Unresolvedを分離できること](#rq-006-desired--actual--diff--unresolvedを分離できること)
- [RQ-007 Provider固有知識をCoreへ無制限に持ち込まないこと](#rq-007-provider固有知識をcoreへ無制限に持ち込まないこと)
- [RQ-008 Capability単位で標準実装と固有実装を置き換えられること](#rq-008-capability単位で標準実装と固有実装を置き換えられること)
- [RQ-009 既存システムの認証・認可仕様を保持した移行が可能であること](#rq-009-既存システムの認証認可仕様を保持した移行が可能であること)
- [RQ-010 人間向けの高密度な設計・運用認知環境を提供できること](#rq-010-人間向けの高密度な設計運用認知環境を提供できること)
- [RQ-011 同じCanonical meaningを複数のProjectionで扱えること](#rq-011-同じcanonical-meaningを複数のprojectionで扱えること)
- [RQ-012 Driverを設計検証用の実行・シミュレーション環境として利用できること](#rq-012-driverを設計検証用の実行シミュレーション環境として利用できること)
- [RQ-013 Target-neutralなPresentation / Interaction境界を持つこと](#rq-013-target-neutralなpresentation--interaction境界を持つこと)
- [RQ-014 標準的なApplication Patternを再利用できること](#rq-014-標準的なapplication-patternを再利用できること)
- [RQ-015 生成AIが既存知識から継続的にApplicationを構築・変更できること](#rq-015-生成aiが既存知識から継続的にapplicationを構築変更できること)
- [RQ-016 AIによる確認提案は控えめで、履歴を持つこと](#rq-016-aiによる確認提案は控えめで履歴を持つこと)
- [RQ-017 人の二重管理を最小化すること](#rq-017-人の二重管理を最小化すること)
- [RQ-018 CommandとObservationを分離すること](#rq-018-commandとobservationを分離すること)
- [RQ-019 実行時の権限とResourceを明示的に制約できること](#rq-019-実行時の権限とresourceを明示的に制約できること)
- [RQ-020 再実行・takeover・unknownを安全に扱えること](#rq-020-再実行takeoverunknownを安全に扱えること)
- [RQ-021 ReferenceとConformanceで再現可能性を示すこと](#rq-021-referenceとconformanceで再現可能性を示すこと)
- [RQ-022 完成製品と設計検証段階を明確に区別すること](#rq-022-完成製品と設計検証段階を明確に区別すること)
- [RQ-023 一人でも維持可能な開発構造を保つこと](#rq-023-一人でも維持可能な開発構造を保つこと)
- [RQ-024 性能要求をTargetごとに検証可能にすること](#rq-024-性能要求をtargetごとに検証可能にすること)
- [RQ-025 業務上の行為・手順をApplication Functionから独立して設計できること](#rq-025-業務上の行為手順をapplication-functionから独立して設計できること)
- [RQ-026 Data / Function-Interaction / Business Procedureの異なる視点から相互検証できること](#rq-026-data--function-interaction--business-procedureの異なる視点から相互検証できること)
- [RQ-027 AIが長期間にわたりApplicationへ再入場できる開発contextを提供できること](#rq-027-aiが長期間にわたりapplicationへ再入場できる開発contextを提供できること)
- [RQ-028 人間が実装詳細を全面的に読まずに変更を理解・承認できること](#rq-028-人間が実装詳細を全面的に読まずに変更を理解承認できること)
- [RQ-029 Domain・Infrastructure知識を適用条件付きで再利用・移植できること](#rq-029-domaininfrastructure知識を適用条件付きで再利用移植できること)
- [RQ-030 AIエージェントがTEI成果物を業務遂行のOperational Knowledgeとして利用できること](#rq-030-aiエージェントがtei成果物を業務遂行のoperational-knowledgeとして利用できること)
- [RQ-031 特定のモデル体系をCoreで特権化しないこと](#rq-031-特定のモデル体系をcoreで特権化しないこと)
- [RQ-032 Plugin / DSLで意味論を宣言・合成できること](#rq-032-plugin--dslで意味論を宣言合成できること)
- [RQ-033 AIとToolが意味拡張を実装のレールとして利用できること](#rq-033-aiとtoolが意味拡張を実装のレールとして利用できること)
- [RQ-034 標準的な開発環境からTEIを改修・実行・検証できること](#rq-034-標準的な開発環境からteiを改修実行検証できること)
- [RQ-035 一般開発者が異種データソースのデータと構造を管理できること](#rq-035-一般開発者が異種データソースのデータと構造を管理できること)
- [RQ-036 ドメインの全容を図表とナビゲーションで理解・拡張できること](#rq-036-ドメインの全容を図表とナビゲーションで理解拡張できること)
- [RQ-037 Plugin／Contractの検証済み組合せを構成BOMとして再利用できること](#rq-037-plugincontractの検証済み組合せを構成bomとして再利用できること)
- [要求を実装へ落とすときの原則](#要求を実装へ落とすときの原則)

## この文書の位置づけ

この文書は、TEI（鼎／テイ）が大切にする価値、目指す姿、設計原則を、製品として満たす要求にまとめます。

現在の要求は、主に業務システムを参照例として記述しています。ただし、TEIの適用先は業務システムに限りません。分野固有の知識と実装技術を分けて管理することが有効な領域も含みます。人と生成AIが協調して設計作業を進める足場を提供することも、製品の目標です。

この文書では、現在の実装状況と製品に必要な機能を区別します。実装状況は`docs/status.md`、個別の設計判断は設計判断記録、作業単位は課題で管理します。

要求番号は、将来文書が分割されても参照しやすいように固定IDとして扱います。

## RQ-001 業務上の意味を実装技術から独立して保持できること

TEIは、業務概念、型、関係、制約、lifecycle等を、特定の画面、Database、言語、配備先と同一視せずに表現できなければなりません。

意味上の識別子は、ファイルの場所や物理的なオブジェクト名から独立し、実装や配置を変えても同じ意味を持つ対象を識別できる必要があります。

業務上の識別条件を受理済みの意味として扱う場合は、`identifier`という属性があるだけで成立したとみなしてはいけません。識別を構成する項目、一意性が成立するscope、時間・履歴条件、Relation / Constraintとの関係、根拠となるSourceへ追跡できる必要があります。外部Systemや制度が一意性を保証する場合は、その責任をContract / Sourceとして明示できる必要があります。

時間・履歴を扱うDataでは、business occurrence identityとhistory / version identityを区別できる必要があります。適用開始日、履歴番号、version番号、最新フラグ、日時型Attribute等を、その存在や名称だけを根拠にbusiness occurrence identifierへ昇格してはいけません。validity period、identifier reuse、state transition、current-state selectionを業務意味として扱う場合は、そのscopeとSource / Contractへ追跡できる必要があります。

文字列や外部コードを正規化・変換した結果の一致を、それだけでbusiness identityの一致へ読み替えてはいけません。原Sourceの表記を保持する必要がある場合は、exact representationとnormalized / operational representationを区別し、同値性を判断するPolicy / MappingのscopeとSourceへ追跡できる必要があります。

## RQ-002 Authoring sourceとCanonical meaningを追跡できること

`.tei`、SQL、将来の他形式を含むauthoring sourceから、どのCanonical subjectへ寄与したかを追跡できなければなりません。

入力元の位置、照合値、範囲、役割は意味の正本へ無条件に混ぜず、入力元側の追跡情報として扱います。

ファイルの移動や名前の変更だけでは、意味の正本が変わらないことを検証できる必要があります。

既存資産から観測・導出した構造と、人が受理した意味・理由を区別して追跡できる必要があります。同じ名称や似た実装を根拠に意味を自動確定せず、対象の範囲と役割ごとに、意味の対応が確定した要素、未記入の要素、複数の候補が競合する要素を一覧できなければなりません。複数のSourceが一つの意味を支えることと、一つの対象の意味を一意に決められないことは区別します。

## RQ-003 一つの関心事に暗黙の複数正本を作らないこと

同じ意味を、複数の正本から推測によって統合してはいけません。

SQLで記述する場合もグラフで記述する場合も、どこを正本とするか明示できなければなりません。派生した成果物から正本を暗黙に書き換えてはいけません。

## RQ-004 Native assetをnativeなまま利用できること

SQL、Go、外部の設定、既存の実装などを、TEIを利用するためだけに全面的に独自の定義言語へ移し替えることを要求してはいけません。

TEIは、これらの資産を意味、機能、実現方法、入力元索引と結び付け、どの役割で使われているか追跡できる必要があります。

## RQ-005 ApplicationとDatabaseをN:Mで扱えること

一つのアプリケーションは複数のデータベースを利用でき、一つのデータベースは複数のアプリケーションへ契約を提供できなければなりません。

各Database利用について、少なくとも次を独立して扱える必要があります。

- logical datasource
- Database Contract
- Environment Binding
- read / read-write等の利用形態
- release / migration lifecycle
- transaction boundary
- failure boundary

一つの業務処理（確定処理等）が複数Databaseを参照し、複数Databaseを更新する場合も基本要件として扱います。このとき、どのDatabase更新が一つのtransaction boundaryに入り、どこから先が別のfailure boundaryになるかをContractとして明示できなければなりません。Database同士にまたがる原子性を、Providerの能力から暗黙に仮定してはいけません。一部のDatabaseだけ更新が成功した状態は、成功にも失敗にも丸めず、未確定（Unresolved）として観測・再実行・補償の判断へ渡せる必要があります。特定のDatabase製品の数を増やすことは、この要件の主眼ではありません。

アプリケーションの配布版とデータベースの版は、それぞれ独立した変更・運用の周期を持ちます。

複数DatabaseやServiceへDataを分散しても、同じ業務対象のidentity、Relation、Constraint、ownershipをlogicalな意味として追跡できなければなりません。APIやmessageで接続できることだけを、Data meaningが統合された状態とは扱いません。

反対に、logicalに一つのData Modelとして扱うことを、単一Databaseへの物理統合要件にはしません。法令、組織責任、可用性、性能、既存資産等による配置差をEnvironment Binding / Provider / Realizationとして表現できる必要があります。

複数Database・Document Store・外部Serviceから組み立てた読み取り用Projectionが存在しても、その表示項目を自動的に更新可能とはみなしてはいけません。編集可能な項目については、正本の所有元、更新先・更新操作の意味、必要な版条件と保証を明示し、一意の逆変換が存在しない導出値・集約値・曖昧なRelationを勝手に書き戻さない必要があります。単一Databaseの標準CRUDは簡易な設定で成立し、複数Sourceの更新や移行にだけ必要な追加契約を要求できることとします。

## RQ-006 Desired / Actual / Diff / Unresolvedを分離できること

Database等の外部状態について、望ましい状態、観測された状態、確定した差分、比較未確定を区別できなければなりません。

legacy Database、source code、UI、業務手順等をImporterやAIが高精度に再構成できた場合も、そのAs-Is構造をDesiredへ自動採用してはいけません。Target候補はProposalとして分離し、採用判断と互換性・移行上の制約を別々に追跡できる必要があります。

比較に十分な情報がない場合は、「差分なし」や「破壊的変更」と自動的に判断せず、未解決として扱う必要があります。

## RQ-007 Provider固有知識をCoreへ無制限に持ち込まないこと

Database、Runtime、Target等の製品固有知識は、Provider / Adapter / Capability等の境界へ置きます。

提供元に依存しない意味と、提供実装ごとの実現方法・正規化を分離できる必要があります。また、接続せずに確定できる方針と、実際の接続が必要な処理も区別できなければなりません。

生成器・Providerが作る表名、型名、API名等の派生名は、実現先ごとの正規化・予約語・長さの制約に照らして、出力を適用する前に衝突を検査できる必要があります。診断は衝突する意味上の識別子、派生名、規則とその版へ戻れるものとし、名前を切り詰めたり付け替えたりして衝突を隠してはいけません。一つの実現先での不適合を理由に、意味上は異なる識別子を統合したり、他の実現先でも一律に拒否したりしません。

## RQ-008 Capability単位で標準実装と固有実装を置き換えられること

認証、認可、外部連携、帳票、業務処理などで、TEIの標準実装だけを強制してはいけません。

Capabilityごとにbuiltin、generated implementation、plugin、既存実装等をBindingでき、必要なCapabilityだけを置き換えられる構造を持つ必要があります。

**TEI Core以外の機能は、標準のCLIやTEI Studioを含め、原則としてContract/Providerを持つPluginとして構成できなければなりません。** CLI/Studioの開発用Pluginを作成・発見・選択・構築・テスト・利用する経路は、生成アプリケーション向けRuntime Pluginと同じ契約・構成解決・成果物追跡・検証の仕組みを用いる必要があります。表示や引数処理はSurface固有Adapterとして分離し、同じ業務/設計操作をCLI・Studio・生成アプリから利用するときに別の意味正本やResolverを作ってはいけません。既定のGo単一バイナリ構成では、未選択のPlugin実装を実成果物へ混入させず、外部Host向けには必要な能力だけを対象環境へ適応させる必要があります。Coreが特定の言語・認証・DB・UI実装へ逆依存しないこと、Plugin追加時にCore固定列挙や手書きCLI/Studio分岐の変更を原則不要にすることを、実Consumerを用いた回帰試験で示します。 Tooling・Build/Test・Application Runtimeは同じ契約解決・構築・追跡原理を利用しながら、意味解釈用Semantic Set、Authoring/Build/Runtimeの解決Scope、実行Grant、開示範囲を互いに暗黙継承してはいけません。発見したPlugin、選択したProvider、実Build/Linkに含まれた実装、実呼出した能力、現在許可される操作を別々に診断し、開発環境での成功を生成アプリケーションの本番適格性とみなしてはいけません。段階的な方式と現行Fit/Gapは[CLI/StudioからRuntimeまでのPlugin-first設計](../plan/design/PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md)を参照します。
**TEI Core以外の機能は、標準のCLIやTEI Studioを含め、原則としてContract/Providerを持つPluginとして構成できなければなりません。** CLI/Studioの開発用Pluginを作成・発見・選択・構築・テスト・利用する経路は、生成アプリケーション向けRuntime Pluginと同じ契約・構成解決・成果物追跡・検証の仕組みを用いる必要があります。表示や引数処理はSurface固有Adapterとして分離し、同じ業務/設計操作をCLI・Studio・生成アプリから利用するときに別の意味正本やResolverを作ってはいけません。既定のGo単一バイナリ構成では、未選択のPlugin実装を実成果物へ混入させず、外部Host向けには必要な能力だけを対象環境へ適応させる必要があります。Coreが特定の言語・認証・DB・UI実装へ逆依存しないこと、Plugin追加時にCore固定列挙や手書きCLI/Studio分岐の変更を原則不要にすることを、実Consumerを用いた回帰試験で示します。段階的な方式と現行Fit/Gapは[CLI/StudioからRuntimeまでのPlugin-first設計](../plan/design/PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md)を参照します。

プラグインの利用に際して、Principal、Database、業務Semantic Model等の特定分野の概念を全構成へ必須導入してはいけません。汎用の値変換・バッチは必要な型と接続だけで構成でき、業務上の意味的同一性を主張するBindingではじめて正本となる意味参照の範囲・版・受理状態を確認できる必要があります。実行時の外部権限検査とは分離します。

一つのComponent Typeから、設定・DataSource・対象Semantic Entity・利用範囲の異なる複数の論理Instanceを構成できなければなりません。固定パラメータ、正本へ追跡できる型付き項目・Relation参照、許された変換式、呼出しごとの値を区別し、名前や文字列表記の一致だけでBindingを確定してはいけません。実行時に変わる値を準備時の固定設定へ暗黙に混入させず、未解決・複数候補・版不一致は検査できる必要があります。

Provider、型契約、意味参照、Instance設定、Bindingなどを変更するときは、影響を受けるConsumerと必要な再検証範囲を追跡できなければなりません。再検証不要と判断するには、その用途・Scopeで依存関係を十分に追跡できている根拠を必要とし、動的参照や依存情報の欠落を「影響なし」と扱ってはいけません。構成時の検査結果を現在の実行権限や永続データの整合保証へ流用しないものとします。

TEI管理の予約名前空間は`tei.*`とし、標準契約を`tei.std.*`、実験候補を`tei.experimental.*`、寄稿・委任管理の拡張を`tei.contrib.*`に配置できなければなりません。外部・案件Pluginには別の管理名前空間を認め、名前の類似やプレフィックスだけでContract適合、公開Authority、実行権限を認めてはいけません。既存`std.*`等の識別子は自動改名せず、参照先・版・Lock・利用Consumerを照合した移行を必要とします。

外部プラグイン公開では、名前の予約・発行主体の確認、ソースリポジトリの関連付け、リリース成果物の形式・内容Digest検証、Capabilityへの適合性、Consumerの採用・実行権限を別々の状態として追跡できる必要があります。配布物の発見・検証を、Acceptedな業務意味や現在の実行許可へ自動的に昇格させてはいけません。Registryが成果物を集中保管することや、名前が逆ドメイン形式であること、実行時のオンラインRegistry接続を必須としません。参照済みリリースの同一性・来歴・検査対象と未検証範囲はオフラインでも再確認できるようにします。

内容から導出する可変長・可変文字集合のIDを採用する場合も、生成Scheme・用途・Scopeと、内容バイトを検証する完全性Digest、持続的な意味ID、公開世代、転送試行・受領証拠を区別できなければなりません。短縮表示や外部システム用IDを単独の正本参照、Artifact検証、契約適合、実行許可の証拠へ昇格させず、既存の署名対象・Lock・Digestを暗黙に変更してはいけません。

生成物へ案件固有の実装を結び付ける場合は、その実装の所有者、対応する拡張点と契約の版、入出力、実行段階を追跡できる必要があります。再生成は案件側の実装を上書きせず、拡張点の廃止や互換性のない変更を、利用前の不適合として検出できなければなりません。生成物への直接編集も、上書きの前に検出し、保全または明示的な判断へ渡します。特定言語の継承やファイル配置の規則は要求しません。

## RQ-009 既存システムの認証・認可仕様を保持した移行が可能であること

ユーザーID、パスワード、無効状態、有効期限、失敗回数、独自のロック、組織情報などを含む既存の認証仕様を、移行時にTEI標準へ変更することを必須にしてはいけません。

認証・認可はCapability契約とMappingを通して既存構造へ接続でき、後から必要な単位で置き換えられる必要があります。

Principal、Account、Tenant、Sessionなどの業務上・認証上の概念はTEI Coreの必須入力にせず、利用する機能が`tei.std.*`または案件側の契約として必要な場合にだけ導入できなければなりません。これらを要求しない最小バッチはIdentity Pluginなしで構成可能とします。これは実行環境のOS権限・隔離・外部能力の強制を省略する意味ではありません。

## RQ-010 人間向けの高密度な設計・運用認知環境を提供できること

Editor / Review Surfaceは、簡略化されたフォーム入力だけではなく、複雑な業務システムを高い情報密度で理解できるProjectionを提供できなければなりません。

Data、Relation、Rule、View、Procedure等を分断された多数の画面へ追い出すのではなく、必要に応じて3階層以上の関係も局所性を保って確認できる設計を可能にします。

生成AIがアプリケーションを構築・変更した場合、人間が生成されたコードのすべてを読まなくても、少なくとも次の事項を確認できる必要があります。

- semantic diff
- impact
- unresolved / exception
- decision / approval
- provenance / Evidence
- native custom implementationへ残る箇所

Editor / Review Surface自身をCanonical source of truthとはしません。

## RQ-011 同じCanonical meaningを複数のProjectionで扱えること

少なくとも、次のProjectionを同じ上位設計から扱える構造を持つ必要があります。

- DSL / source view
- table / matrix
- graph
- flow
- UI
- natural language
- database workbench
- diagnostic / evidence view

表示形式を切り替えただけで意味が変わってはいけません。

標準表現型は、表、図、文章、音、立体等を組み合わせ、参照と操作を持つ複合的な表現を構成できる必要があります。帳票や図面のデザイナー、科学データの比較・編集環境はこの表現型を用い、表現インスタンスをFunctionに配置します。標準データ構造、表現の構成、Functionの文脈、両者の写像を区別し、表示と操作から同じ対象・版・出典へ戻れる必要があります。

同じ構成内で固定寸法と相対位置、異なる座標枠、時間・多次元の軸を扱う場合は、参照枠・単位・変換・同期・投影で失う情報を明示できる必要があります。選択、配置、注釈、値や時間の編集は、入力手段に応じて既存の型付き操作へ接続し、書込み先、基準版、逆方向の対応、権限を確認します。表示上の一点や集計から更新対象が一意と分からない場合は、候補または未解決として扱います。具体的な語彙、表記、描画系の選択は[製品設計](../plan/design/PRODUCT_COMPLETION_DESIGN.md)と [#3827](https://github.com/hat47x/tei-platform/issues/3827)・[#4133](https://github.com/hat47x/tei-platform/issues/4133)で評価します。

**モデル定義・型付きインスタンス・表現インスタンスの区別**：TEI自身の標準データ構造（Record/Collection/Graph等）と標準表現型も設計対象として説明でき、抽象的な型・関係・変換を具体的な正負の値の例から確認できる必要があります。異なる表示形式を往復しても、意味上のID、関係の向き・多重性、NULL／欠損／空集合／未取得、時点・単位・Source版が失われた箇所を検出できなければなりません。説明用の例、独立に受理した期待結果、実観測は区別します。三要素分析法でのレビューは、この汎用機構を利用する重要な方法論とし、唯一のCoreモデルとして強制しません。詳細な検収計画は[三要素Method §33](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md#33-tei自身の要件全体をモデルとしてレビューする三要素method標準構造インスタンスx-tea移植2026-11-17設計統合)に置きます。

## RQ-012 Driverを設計検証用の実行・シミュレーション環境として利用できること

Driverは、本番Runtimeだけでなく、設計途中のApplicationを動かし、Data、Rule、UI、Function、Database Contract等の整合性を確認する環境として利用できる必要があります。

コードを生成する前に設計内容を検証できることを重視します。

**Driver Scenarioをシナリオテストの正本として再利用できること**: 業務定義から一度生成・受理したDriver Scenarioは、独立して保存・版管理・再読込でき、以降はそれを元にCLIの実行コマンド列・テスト、Web等のTarget固有E2Eを何度でも再生成できる必要があります。Scenarioの入力・事前条件・業務Step・期待Outcome・失敗・Observation・網羅対象の正本をCLIスクリプトやWebテストへ分散させてはいけません。業務意味のSSOTはAccepted Canonicalに残し、Scenarioが所有するのは**テストの意図と検証条件**です。ScenarioとCanonical revisionとの整合は必ず検査します。生成AIが最小の実行環境で業務定義を検証する主要手段として、生成したCLIコマンドを利用できなければなりません。

設計を調べる際は、入力、適用した規則と分岐、導出値、実際の提供実装、結果を、同じ対象・版・試行からたどれる必要があります。選んだ実行先が対応する場合は、停止・継続・段階実行・値の観察を設計要素へ結び付けます。対応しない操作は明示し、生成コードの位置や相関IDだけから設計の意味・実行結果を確定しません。

模擬実行では入力、時計、乱数、外部応答、初期状態を必要な範囲で固定し、再現できる部分と外部の非決定的な部分を区別します。過去の記録の閲覧、隔離した状態での再計算、外部作用を伴う再実行は別の操作として扱い、通常の再生や値の観察で業務データ・外部サービスを変更しません。模擬実行の成功を実Targetの効果や完了の証拠へ転用しないことを求めます。

## RQ-013 Target-neutralなPresentation / Interaction境界を持つこと

Web、Desktop、Mobile、API、MCP、VUI等を、Coreへ個別実装を埋め込まず追加できる必要があります。

新しいTargetは独立したAdapter / Packageとして追加でき、Core変更なしで接続可能であることを基本とします。

Targetごとの差はCapability negotiationやRuntime Binding等で明示し、Conformanceによって共通意味が保たれていることを確認します。

TEI独自の共通Hostや共通Runtimeを生成物の必須依存としません。.NET / Java等の既存アプリケーションに組み込む部品と、必要な機能を包含する単独ネイティブ実行ファイルの双方を構成できる必要があります。認証認可、Capability、副作用制御、監査などは、各関心の契約と、対象環境で実際に責務を負う主体へ結び付けます。

**業務機能の経路間完全性**: 同じAccepted Applicationと実行条件を扱うCLI、Web、Desktop、Mobile、API、MCP等の経路は、原則として全業務操作・Validation・認可・Outcome・副作用・Observationに同等に到達可能でなければなりません。CLIを業務機能の省略版とはせず、一経路のDriver/CLI Scenario群から業務定義全体を検証可能にします。経路間の差は入力・表示・通信・Host連携という実現方法に限定し、未実装の業務機能や「非対応表示」を同等性として扱いません。必要な実装能力が不足する場合は、同じ業務契約を満たす明示的・認可済み代替手段を使うか、実行・配備前に不適合／未解決として検出します。

同じDriver ScenarioとAccepted revisionを基準に、CLIで検証した業務の操作・期待結果・観測をWeb等のTarget-specific E2Eへ導出できる必要があります。生成元の業務assertionは共通化し、Webの認証・session・CSRF・画面操作・Accessibility等のTarget固有テストは別途実行します。CLIの業務PASSだけでWeb E2EもPASSと宣言したり、未対応Scenarioを黙ってskipしたりしてはいけません。詳細境界と最初の実証は`plan/design/CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md`、#1180に置きます。

Targetが「何を表示・操作できるか」というTarget Capabilityと、「どのtransport・信頼境界・session・Resource条件で実行されるか」というExecution / Trust Profileを、実装都合だけで一つのTarget差へ畳んではいけません。必要な分離は第一Targetと第二TargetのReferenceから検証します。

Target / Hostがinspectionやdevelopment controlのために公開するMCP等のcontrol interfaceと、Application自身が業務上のPresentation / InteractionをMCP Targetとして公開する場合も区別できる必要があります。

業務アプリケーションを利用者のAIへ公開する経路でも、同じ利用者・同じ受理済みの版・同じ実行条件で、認可、Validation、業務結果、実行エラー、Observationの意味を保つ必要があります。参照専用の公開では、更新を起こせる操作を公開せず、権限外の行・項目・集計も返してはいけません。利用者の権限と代理するAIの識別を追跡できる必要があります。更新を公開する場合の承認、再実行、結果不明の扱いは、既存の業務契約と、対象環境で実行権限・副作用を管理する主体の契約に従います。

参照専用の経路を先に検証することは可能ですが、対象から外した更新操作を明示し、全業務操作の同等性を達成したとは扱いません。開発者向けMCPを必須にする要求でもありません。

業務操作に必要な保証と、Provider / Target / Hostが実際に提供できる能力を、実行・配備前に照合できる必要があります。能力が不足することと未確認であることを区別し、満たせない操作と理由を人・AI・診断から確認できなければなりません。保証を弱めた代替は同じ業務契約への適合とせず、別の変更案として通常の受理へ戻します。競合検出用の列の有無だけで、他の排他方式を含む実現能力を推測してはいけません。

## RQ-014 標準的なApplication Patternを再利用できること

browse、record、reference、header-detail、command等、業務システムで頻出するApplication Patternを再利用可能な知識として保持できることを目指します。

標準PatternからCRUD、View、Validation等を導出できる一方、適用できない業務へ無理に当てはめない必要があります。

印刷はPatternの種類ではなく、画面を持つ各Pattern（現行の例：browse、record、header-detail）の出力投影として扱います。印刷のためのPatternを増やしません。

Application Pattern、View、Target、ORM等の実装都合から、Dataのbusiness identifierやkey構造を逆算してはいけません。特定のRealizationがsurrogate keyや単独keyを必要とする場合も、acceptedなcandidate key、uniqueness、Relation meaningを失わせず、Realization差として追跡できる必要があります。

標準構成の充足は案件に必要な仕事を組み合わせて判断します。基本の参照・更新に加え、必要に応じて添付資産の転送・関連付け・取得、構造条件と全文条件による検索、業務通知、利用者とセッションの管理、同期APIやイベントの入出力を選択できる必要があります。各能力は標準データ構造、Functionの文脈と操作、プラグインの契約へ接続し、すべての案件に同じサービスや実行基盤を必須にしません。

これらの能力は正常時の一操作に加え、途中失敗、改版、失効、再接続、容量や流量の上限を含む利用の一巡で検証します。検索の件数・候補・抜粋、添付の配布参照、通知の宛先等にも対象と開示の条件を保ち、画面や外部サービスの受付だけから案件の完了を判定しないことを求めます。

## RQ-015 生成AIが既存知識から継続的にApplicationを構築・変更できること

生成AI向けの開発支援では、次の順序を基本とします。

1. Existing Domain Component
2. Existing Plugin / DSL Semantic Extension
3. Existing Semantic Pattern / Facet
4. Existing Policy / Variation
5. Composition
6. Declarative expression / rule
7. Capability call
8. Custom implementation

毎回リポジトリとコードを一から読み直してアプリケーションの意味を復元したり、毎回コードを一から生成し直したりする方法を標準にはしません。

生成AIは、Canonical meaning、Source、Decision、Pattern、Policy、Capability、Binding、Evidenceから、今回の変更に必要なcontextを機械的に取得できる必要があります。

Data / Relationを設計・変更する場合、そのcontextから、業務上の識別条件、既知または候補の関数従属性、candidate key、Relationの意味、cardinality、時間・履歴条件、Source / Evidence、unresolvedへ到達できる必要があります。これらが現在のCanonical schemaでfirst-classに表現されていない場合も、AIが名称や一般的なschema patternから補完した値をaccepted factとして扱ってはいけません。

生成AIは、`identifier`、`external_id`、`code`等の属性名や外部から移行した識別子値だけを根拠に、business identifierやcandidate keyが成立したと判断してはいけません。acceptedな識別条件がある場合は、一意性のscope、時間・履歴条件、Relation / Constraint、Source / Contractを含むcontextへ到達できる必要があります。

生成AIは、適用開始日、履歴番号、version番号、最新フラグ、datetime / timestamp属性、Persistence上のhistory / audit columnだけを根拠に、business occurrence identityやtemporal semanticsが確定したと判断してはいけません。current contextから、同じoccurrenceのhistory / versionか別occurrenceか、有効期間、identifier reuse、状態遷移、保持すべき履歴、根拠となるSource / Contractへ到達できる必要があります。

生成AIがUUIDやsurrogate key、単独`id`等を実装候補として使うことは妨げません。ただし、それらを追加することで業務上の識別や従属性の分析を省略したり、既にacceptedな複合識別やRelation topologyを失わせたりしてはいけません。

生成AIは関数従属性、candidate key、Constraint、Data分割等をProposalとして提示できます。一方、それらをaccepted meaningへ昇格するにはSource / Evidenceと通常のAcceptance境界が必要です。acceptedなData / Relation / Constraintから機械的に導出できるProvider schema、cross-reference、migration plan等は、可能な範囲でversionedかつdeterministicなCompiler / Planner / Projectionにより生成し、LLMの再解釈を実行authorityにしてはいけません。

Core内蔵の概念とPlugin / DSLによる意味拡張は、生成AIから見て同じ探索可能な意味資産として扱える必要があります。

既存アプリケーションの変更では、変更対象、影響範囲、維持すべき不変条件、再生成できる成果物、慎重に扱う既存資産を区別できる構造を目指します。

AIが作った内容を直接Canonical authorityとせず、まずProposal / Structured Intent等の候補として扱い、採用時にはEditor / CLI等と共有できる決定論的なValidation / Acceptance境界を通す必要があります。

構造化された候補から決定論的に生成・変換できる部分は、同じ意味を毎回自由生成する方法より優先します。

製品内でAIによる編集を提供する場合は、変更可能な意味上の対象と操作、基準となる版、検証条件を宣言し、許可範囲を越えた変更を受理前に検出できる必要があります。ファイルの場所やプロンプトでの注意だけを境界にしません。範囲内の編集でも、意味の受理、権限、本番配備の判断を省略してはいけません。構造全体を試作する場合も隔離した開発環境で候補を作り、正本や本番環境への直接反映を認めません。

この編集範囲は、RQ-034で認める一般的な開発環境からのSource編集を独自の中間形式へ囲い込むものではありません。通常のGit経路には独自のProposalを必須にせず、統合後のSourceから意味を再構築・検証し、製品内の提案経路と同じ意味の判定へ合流できる必要があります。

過去の成功Proposal、修正trajectory、利用例等を再利用する場合も、Canonical meaningの第二の正本にはせず、元のCanonical ID / Source / Evidenceへ戻れるderived knowledgeとして扱う必要があります。

生成AIが主要な開発作業を進める際、**必要な機能、契約、定義元、実装方法、適用可能なPlugin、検証手段を自ら探索でき、通常コーディングと同等以下の探索・判断負担で実装を完了できること**を強い製品要件とします。簡単な機能は少ない宣言から成立し、複雑な機能は必要な意味だけ段階的に指定できる構造を求めます。CLI・通常のファイル編集を第一級の入口として保ち、標準Pluginと固有Pluginの探索・接続規則を共通化します。

この要件は、同じ開発課題・同じ品質条件の通常コーディングとの比較で、機能発見、必要な編集・接続、反復修正、検証完了、未解決の扱い、後続変更の負担を測って評価します。トークン消費量や実装速度だけで品質上の達成を判断せず、ヘッドレスの一気通貫検証と実業務の意味受理の境界を維持します。

## RQ-016 AIによる確認提案は控えめで、履歴を持つこと

AI / Editorは、履歴管理、監査、状態遷移、1:N関係、関数従属性、認証・認可等の典型論点について、必要な場合に確認を提案できることを目指します。

識別子や関数従属性を確認するときは、単独`id`、field名、画面上のまとまり、一般的なschema patternだけを根拠にしません。currentなData / Relation / Constraint / Source / Evidenceから確定できる内容、設計候補、未解決点を区別し、根拠とともに提示できる必要があります。

ただし、次を満たす必要があります。

- 一度回答した質問を理由なく繰り返さない
- 過去の選択と理由を後から追跡できる
- 選択を後から変更できる
- 不要な提案を無視できる
- 提案カテゴリを抑制・無効化できる
- AIの提案と採用済み決定を区別する
- 提案が参照したCanonical ID / Source / Evidenceを追跡できる
- purpose、target activity / artifact、AI mechanism / type、autonomy levelを比較・監査できる
- autonomy levelとwrite / invoke / Resource authorityを別の軸として扱う
- staleなbase revisionに対する提案を黙って最新版へ適用しない

model名、prompt、tool trajectory等はEvidenceとして保持できても、それ自体を業務上の意味やauthorityの根拠にはしません。

## RQ-017 人の二重管理を最小化すること

Semantic ModelとExecution Mapping、Canonical meaningとderived artifact等について、人が同じ内容を複数箇所へ手入力し続ける設計を避けます。

機械的に生成・推論できるMappingは生成可能にし、必要な差分や明示的な選択だけを人が管理できることを目指します。

変更履歴は、独自の履歴機構を無条件にDSLへ埋め込むのではなく、Git等の既存version管理も活用します。

設計書・一覧・試験等の派生物は、どの受理済みの版と生成器・規則の版から作ったかを追跡できる必要があります。古いビルドから出した設計書を最新の正本の説明として表示してはいけません。定義を編集せずに開き直して保存した場合は、意味・識別子・案件側の拡張を保つことを確認します。形式変換が必要なら変換として明示し、差分と失われる情報を確認できる必要があります。表示配置の変化と意味の変化は別に判定します。

この無編集保存の確認は、生成したコードやDDLから正本全体を復元できるという要求ではありません。実現先から取り込む情報は観測または変更候補として扱い、派生物から正本を自動で更新してはいけません。入力の版が同じでも生成器が失効した場合は、過去の成果物を現在の適合根拠とせず、履歴としての記録と区別します。

帳票など、特定時点の値を確定して発行する成果物では、対象範囲、値、集計・丸め、規則と版、出典、取得できた範囲と開示条件を追跡できる必要があります。同じ確定値を複数媒体へ渡せるようにし、元データ変更後の旧発行物の取得、同じ値からの新しい出力、訂正による新規発行を区別します。版面・Renderer・フォント等と、保存・配布・印刷の結果をそれぞれ記録し、生成済みのファイルから配布や実印刷の完了を推定してはいけません。詳細は [#3815](https://github.com/hat47x/tei-platform/issues/3815)と[製品設計](../plan/design/PRODUCT_COMPLETION_DESIGN.md)で扱います。

## RQ-018 CommandとObservationを分離すること

外部処理が命令を受け付けたという応答だけで、処理が完了したとみなしてはいけません。

必要な場合は、観測結果と検証根拠から実際の状態を確かめ、期待する状態と一致するか判定できる必要があります。

## RQ-019 実行時の権限とResourceを明示的に制約できること

Pluginや外部Runtimeへ与える権限はCapabilityとPermissionに基づき最小化します。

secret、network endpoint、filesystem path等のHost materialをCanonical definitionやDurable artifactへ不要に保存せず、Resource Broker等の境界から解決できる必要があります。

AI、Editor、generated code、automationも同じ権限・Resource境界を迂回してはいけません。AI actorであることや自律度が高いことから、write、Capability invocation、secret / network / filesystem access等のauthorityを暗黙に付与してはいけません。

自律実行の範囲は、Hostが受理した宣言で明示します。宣言にない操作、判断が必要な操作、権限が不足する操作は人へ返し、自律度の高さから権限を補いません。

## RQ-020 再実行・takeover・unknownを安全に扱えること

外部Runtimeの状態が不明なときに、同じ副作用を自動replayしてはいけません。

ownership、fencing、durable handle、observation等を用いて、誰が現在の実行を調停する権限を持つかと、外部Runtimeがどのgenerationを受理したかを区別できる必要があります。

再実行・takeoverの許可範囲も宣言し、許可されていない操作の自動再実行を拒否する試験を持つ必要があります。unknown outcomeを成功や取消として扱いません。

## RQ-021 ReferenceとConformanceで再現可能性を示すこと

重要な設計境界は、文書だけでなく、小さいReference Workspace、fixture、実行例、Conformance testから再現できることを基本とします。

異なるProviderやTargetを追加するときも、「動いた」という事実だけでなく、共通の意味境界を満たしているかを確認できる必要があります。

Driver Scenarioを唯一のテストケース定義とする範囲では、再生成したCLIコマンド／各Target E2EがScenarioの操作・分岐・期待値・必要な観測を漏らさず保持しているかを、機械的なcoverage matrixと生成物の一致検査で示します。同じScenario revision／Generator version／Target Bindingから生成した成果物は再現可能であり、手修正された生成物や旧revisionの生成物はstaleとして検出できる必要があります。CLIでScenarioが実行可能と確認できることと、各Targetでの実E2E／認証／視覚・操作品質が確認できることは別のEvidenceです。

構成・Build・実行の処理経路について完全性を主張する場合は、対象となるPhase、Target、実装・外部資源の信頼境界、宣言で捕捉できる依存や副作用の範囲を明示しなければなりません。Authoring上の宣言、解決・Loweringされた実行計画、実際に観測された処理・効果を区別し、未宣言の工程・依存・副作用が実行可能な場合は、その不在をGraphの表示だけから保証してはいけません。必要な工程・外部能力を制御できる境界では未宣言の操作を拒否し、それが検証できないProviderでは完全性を未確認として扱える必要があります。最小Batchに全用途共通のExecution Engineや業務Principalを強制してはいけません。

AIが作成したProposalやgenerated artifactを採用した場合も、AIを介さずauthoritative sourceを再読込し、同じCanonical meaningとConformance結果を再現できる必要があります。

interactive Targetでは、少なくともSemantic Conformance、利用者ScenarioのInteraction / Functional Evidence、Target固有のVisual Fidelity Evidenceを区別します。GUI agent、VLM、image similarity等のvisual evaluatorを利用しても、その結果だけでSemantic / Functional Conformanceを合格にしてはいけません。

## RQ-022 完成製品と設計検証段階を明確に区別すること

研究実装、architecture probe、production-ready機能を同じ表現で扱ってはいけません。

README、status、release note等から、何が検証済みで、何が未保証かを利用者が判断できる必要があります。

prerelease / experimentalなframework、AI evaluator、agent方式等を検証に利用する場合も、その技術が動いたこととTEIのProduct Requirementが成立したことを区別します。外部研究のsuccess rate、token削減率、visual score等を、TEI自身のReferenceで検証せず固定KPIやConformance基準へ転記してはいけません。

## RQ-023 一人でも維持可能な開発構造を保つこと

初期段階では、保守担当者が一人でも全体を追えることを重視します。

リポジトリを細かく分割しすぎず、関連する変更を同じリポジトリ内で完結させやすい構造を基本とします。

一方、中核と提供実装・接続部品の依存関係はコード上で明確にし、将来の分離を妨げない構造を保ちます。

## RQ-024 性能要求をTargetごとに検証可能にすること

応答時間の短さが重要な業務端末と、多数の利用者を想定した一般消費者向けWebサービスなど、負荷の性質が異なる実行先に同じ性能条件を一律に当てはめません。

Target / Driver / Providerごとに必要な性能条件を定義し、測定・Conformanceできる構造を持つ必要があります。

Plugin / Semantic Extensionを増やしたこと自体を理由に、Targetの起動時間、初期転送量、常駐memory、storage footprint、network request数、resolver時間を無制限に増やしてはいけません。特に標準機能をExtensionとして提供する場合は、logicalな拡張単位と物理的なartifact / process / Wasm moduleの単位を分け、Targetごとに未使用実装の除外、既存runtimeの利用、artifact重複排除、static linking、lazy loading等を選べる必要があります。

性能最適化のために複数Extensionを一つのartifactへ統合しても、元のidentity、version、Lock、provenance、Authorityへ逆追跡できなければなりません。反対に、一つのExtensionを一つのprocessや一つのWasm moduleとして配布することを標準前提にしてはいけません。

Web Targetでは、process起動、任意filesystem access等のブラウザで成立しない実行方式をSemantic Extensionの成立条件へ含めてはいけません。Target固有のRuntime要件を満たせない場合は、意味を暗黙に変更してfallbackせず、build / Conformance段階で非対応またはUnresolvedとして扱える必要があります。

現時点では、根拠のない一律の数値目標を定めません。Referenceでは、少なくともcold / warm start、初期転送量、install / cache footprint、steady memory、Extension追加時の増分cost、resolver / evaluator overheadをTargetごとに観測できるようにします。

Pluginの最適化候補（静的結合・不要実装除外・部分評価・処理融合・DataSourceへの処理委譲・並列化・キャッシュ・実行方式の差替え等）は、選択済みContractの型、NULL/欠損、順序、精度、時点、失敗/Unknown、副作用、Scope、現在の実行権限およびTarget制約を保持する必要があります。これらの保証を確認できない場合、性能上の推定利益だけで変換・Provider選択・自動fallbackを認めず、未適格または不明として扱います。とりわけ業務書込みの再順序化・再試行・並列化、権限Scopeを跨ぐキャッシュは明示的な契約と実証なしに適用してはいけません。

最適化は、Contract/Provider選択と物理Build・配置・実行の決定を区別して扱い、元のSemantic/Logical Instance identityと、実際に消費したBuild入力、生成・ロードされたArtifact member、Invocation/Effectへの追跡を保持できなければなりません。配布Bundle内の未選択Providerの追加・更新が、選択済みTargetの実Build/ロードに影響しないことを目標にしますが、実Compiler・初期化登録・Embed等による暗黙依存は実測で確認する必要があります。全Targetに動的Loader、Scheduler、Plugin専用Hostを強制してはいけません。

正当性のConformance、実Artifact/Target適格性、性能改善を**独立したGate**で検証できる必要があります。性能BudgetはTargetと代表Workloadに合わせて事前設定し、baselineと候補のexact Source/Contract/Provider/Toolchain、負荷、試行回数、cache状態、実行環境を区別して測定します。p50/p95等の応答分布、起動・Memory・転送/Network・CPU/費用と、正しく省略した再計算、誤再利用、無用な失効を必要に応じて比較し、測定・改善が確認されない抽象化や最適化は撤回・縮小できなければなりません。具体的な実現/受入の候補は[Plugin実現・最適化要件](../plan/design/PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md)に整理します。

複数のPlugin呼出しをまとめる最適化では、Transport上の一括送信、DataのChunk/Streaming、複数業務操作のBatchを区別する必要があります。通信回数の削減を、操作の原子性、全件完了、正しい順序、取消済み効果の撤回と同一視せず、元のRequest/Result相関、各Scope/Grant、部分失敗・Unknown、Backpressure/Buffer上限、実ProviderのCommit境界を維持できなければなりません。これらを満たせないTargetではBatch化を強制せず、単発呼出しを維持できることとします。実測ではThroughputに加え、待機・tail latency・Peak Memory・取消・部分失敗時の費用を区別します。

対話、描画、音声、XR、解析、バッチ出力は、各用途に必要な計算時間、メモリ、通信、同時処理、バッファ等の上限と最低条件を示せる必要があります。簡略化や代替方式を選ぶ場合は、使った解像度、取得範囲、遅れ、精度と変換を確認でき、対象の識別、元の値、現在の権限や鮮度を保持します。必要な精度や取得範囲を満たせない計測・出力・外部適用は、理由を示して停止できなければなりません。色が表す値と尺度、色空間と出力条件、元データの精度と数値・画面上の誤差を区別して検証します。VRやデジタルツインに対応するTargetでは、追跡断や基準枠変更、古い観測値についても、操作の確定に必要な条件として扱います。詳細は [#3827](https://github.com/hat47x/tei-platform/issues/3827)と[製品完成へ向けた計画](../plan/workstreams/PRODUCT_COMPLETION_PLAN.md)へ接続します。

## RQ-025 業務上の行為・手順をApplication Functionから独立して設計できること

TEIは、業務をApplication内部の実行手順だけへ還元せず、何のための仕事か、何を契機に行われるか、誰／どの主体が担当するか、どこが手作業・外部作業か、どのApplication Functionをどう利用するかを設計・説明できなければなりません。

Business ActionはApplication FunctionやCapabilityと同一視しません。人間、AIエージェント、外部組織、SaaS、物理作業、既存システム等による行為は、TEI Applicationによる実現を持たなくても正当な業務設計情報として保持できる必要があります。

AIエージェントがBusiness Actionのactorである場合、必要なData / Constraint / Capability / Authorization / Resource / expected Evidenceを機械可読な形で取得し、許可された範囲でApplication UIを介さず業務を遂行できる余地を持つ必要があります。

ただし、actorとしてAIが指定されていることをAuthorization Roleや実行権限へ暗黙変換してはいけません。

Business Procedure上のactorをAuthorization Roleへ暗黙変換してはいけません。

この要求は、`Procedure`を必ずtop-level Canonical objectにすることや、Workflow Engine、branch、timer、retry、scheduler、orchestration semanticsをCoreへ導入することを要求しません。最小表現はReference Evidenceから決めます。

## RQ-026 Data / Function-Interaction / Business Procedureの異なる視点から相互検証できること

TEIは、Data、Function / Interaction、Business Procedureを同じ業務システムの異なる視点として扱い、一つの視点で見つかった欠落や矛盾を他の視点とauthoritative sourceへ戻して修正できなければなりません。

少なくとも次を検証・診断できる構造を目指します。

- Business Procedureが参照するView / Application Pattern / Action / Capabilityの存在とtraceability
- View / Actionが利用・変更するData / Relation / Validationとの整合
- read-only / ownership / subsystem等の境界を越える操作
- Data ownershipとFunction / InteractionのCRUDを重ねたときのSubsystemの凝集・結合上の違和感
- Data / Relation変更によるView / Procedureへの影響
- ApplicationのBusiness Resultと、外部世界で観測される業務完了の混同

Matrix、CRUD表、flow、graph等をこの相互検証に利用できますが、それらを独立した第二の正本として人が二重管理することを要求しません。

三つの視点を同型のCanonical top-level objectへすることも要求しません。hard semantic error、architecture / policy violation、review diagnostic、design question、informational impact等のseverityは、現実的なReferenceでdefect classを再現してから確定します。

**TEIの自己記述と移植検収**：TEI自身の要件についても、全体索引からData／Function／Business・横断制約の対象を探し、モデル定義・関係・具体例・Source・実装・テストへ段階的に移動できる必要があります。X-TEA Modeler/Driverからの移植は、原典の図法・データ・機能・業務・自由記述例の忠実な読取りと、TEI固有の抽象・型付き例・実Driverの検証を別々に評価します。図面の存在や合成データの成功を、要件網羅・業務意味の受理・実DB更新・Studioセルフビルドの証拠として扱ってはいけません。図面上の編集は、Source対象と版・被参照・影響を示し、明示した保存と再読込を通じて検証できる必要があります。実装段階は[三要素Method §33](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)に従い、RQ-031のCore中立性を維持します。

## RQ-027 AIが長期間にわたりApplicationへ再入場できる開発contextを提供できること

生成AIが数日後、数か月後、別model、別agentとして開発へ再入場しても、会話履歴だけに依存せず現在のApplicationを理解できなければなりません。

少なくとも次へ機械的に到達できる必要があります。

- Canonical meaning
- authoritative source
- accepted Decision / Variation
- Capability / Binding
- native asset
- generated / derived artifact
- unresolved concern
- validation / conformance
- Evidence / provenance
- dependency / impact

過去のchat transcriptや特定agentのmemoryをApplication知識の唯一の容器にしてはいけません。

## RQ-028 人間が実装詳細を全面的に読まずに変更を理解・承認できること

生成AIによる継続開発では、人間のreviewをsource code全量の精読だけへ依存させてはいけません。

少なくとも、意味差分、影響、例外、未解決点、権限変更、native custom code、Evidenceを高密度なProjectionで確認し、必要な場合だけsource / runtime detailへ掘り下げられる必要があります。

人間向けProjectionは要約だけでなく、Canonical ID / Source / Evidenceへ逆追跡できなければなりません。

更新の確認では、少なくとも「残る案件修正」「衝突または未解決の箇所」「実行できなくなる操作」「必要な再試験」「切戻せる範囲」を、対象の識別子と根拠付きで示せる必要があります。意味の変更、生成器・部品の更新、定義形式の変換、実データの移行を一つの成功表示へまとめてはいけません。生成部分も、生成器の適合と組合せの検証の対象とし、生成されたという理由だけで試験不要とはみなしません。

## RQ-029 Domain・Infrastructure知識を適用条件付きで再利用・移植できること

TEIは、Domain model、Pattern、Procedure、Policy、Validation、Capability contract、Database / Infrastructure mapping等を、元Applicationのsource codeへ閉じ込めず再利用可能な知識として扱える必要があります。

再利用時には、少なくとも次を追跡できる必要があります。

- origin
- dependency
- assumption / precondition
- Variation
- Provider / Target constraint
- Evidence / Decision
- destination-specific override

同じ知識を別Applicationへ適用したとき、copy元とcopy先が黙って分岐するだけの再利用を標準にはしません。

再利用元や標準プラグインの更新では、固定した旧版、新版、案件側の選択・分岐を比較し、保持できる修正と、衝突・欠落・未解決を区別できる必要があります。対象の削除や同名要素の追加を、読込み順の上書きや無通知の破棄で処理してはいけません。更新案が不適合または未解決なら、採用済みの版と案件修正を変更せず、比較の基準を追跡できる状態に保ちます。業務データの切戻しは、この定義の保全とは別に判断します。

## RQ-030 AIエージェントがTEI成果物を業務遂行のOperational Knowledgeとして利用できること

AIエージェントは、TEI成果物からBusiness Procedure、Business Action、Data、Constraint、Policy、Capability、Authorization requirement、Runtime Binding、Evidence requirement等を取得し、許可された範囲で業務を直接遂行できる構造を持つ必要があります。

この要求は、すべてのBusiness Procedureをworkflow engineへ変換することを意味しません。

AIエージェントは、少なくとも次を区別できなければなりません。

- 自分が実行可能なAction
- 人間判断が必要なAction
- 外部組織・物理作業等へhandoffすべきAction
- 実行前に必要なConstraint / Authorization
- 利用可能なCapability / Resource
- Command acknowledgement
- actual Observation / Evidence
- completion / failure / unresolved

TEI成果物を読めること、Business Procedureを理解できること、AIのautonomy levelが高いことは、それだけでwrite / invoke / secret / network / external side effect authorityを与えません。

AIは、自分が実行可能な操作と人間判断が必要な操作を区別し、後者を自動実行しません。実行可能な範囲の宣言は、権限の付与そのものではありません。

Agentが行った業務もRQ-018〜RQ-020のCommand / Observation / Resource / retry / unknown境界を迂回してはいけません。

## RQ-031 特定のモデル体系をCoreで特権化しないこと

TEIは、Data Model、Function / Interaction、Business Procedure、UI、workflow等のいずれか一つを、すべてのApplicationが従う唯一の上位モデルとして固定してはいけません。

データモデルを含む各体系は、同じシステムの意味を特定の観点から構造化する表現として扱います。新しい観点が必要になった場合も、既存のモデルへ無理に押し込まず、意味上の関係を保ったまま追加できる必要があります。

新しい業務・設計概念を追加するたびにCore変更を要求してはいけません。Coreへ共通機構を追加するのは、複数の意味体系に共通する欠落がReferenceで確認された場合を基本とします。

標準機能として提供する意味体系にも、原則として第三者Extensionと同じidentity、dependency、conflict、discovery、Conformanceの契約を適用します。実装をbuiltinにすることは許容しますが、標準機能だけが利用できる別の意味追加経路を前提にしません。

標準namespaceのauthorityも同じ原則に従って明示します。TEI管理の`tei.*`、その下の`tei.std.*`・`tei.experimental.*`・`tei.contrib.*`等の予約namespaceは、最初に宣言したExtensionやload順によって所有権を得る仕組みにしてはいけません。標準機能が複数packageへ分かれる場合も、namespace ownerからの明示的な委譲や同等の契約で追跡できる必要があります。正式なID構文、委任単位、既存`std.*`参照の移行方式は別途採用判断を要します。

## RQ-032 Plugin / DSLで意味論を宣言・合成できること

Plugin / DSLによる拡張は、実装関数を追加するだけでなく、概念が何を意味し、他の概念とどう関係し、何を満たす必要があるかを機械可読に宣言できる必要があります。

Traitを合成可能な小さな契約要素として利用する場合、Traitごとに明確な責務・必要形状・前提条件・適用Scope・Failure/Effect・適合条件を表現しなければなりません。Traitを宣言した対象に対して、標準実装を選択して義務を充足する方式、手動実装・適合試験を必須とする方式、実行能力を保証しない助言だけの方式を区別し、実装不足・競合・同名異意味をValidationで明示します。複数のTraitを持つことだけで合成した振る舞いの適合を推定せず、必要に応じ明示的なBridge契約と独立Conformanceを要求します。Traitの宣言をProviderの実装・正式な意味受理・現在の実行権限と同一視してはいけません。Roleによる意味解釈とTraitの実現要求も別責務として扱います。

少なくとも、拡張のidentity、namespace、semantic version、適用範囲、依存条件、既存概念との関係、Constraint / Validation、ProjectionやCapabilityへの接続を追跡できなければなりません。意味論と、その意味を読み書き・検証・実現する規則は、同じ拡張のidentityへ辿れる必要があります。

Semantic Extensionの依存は、特定packageのidentityを必要とするものと、Semantic Interface等の契約を満たせばよいものを区別して表現できる必要があります。Semantic Interface自体も、identity、contract version、Source、contract fingerprint等へ辿れる意味契約として扱います。providerが同じInterface名を自己申告しただけで適合済みとしてはいけません。

意味解釈に影響するSemantic依存を、Environment固有のRuntime PluginやToolingの依存と同じ解決scopeへ暗黙に混ぜてはいけません。Validation結果がShared AcceptanceやConformanceへ影響するEvaluatorも、EnvironmentごとのRuntime provider選択だけでAccepted semantic validityを変えない構造にする必要があります。

依存先と互換範囲を明示し、root requirementから推移依存を決定論的に解決できなければなりません。同じ入力から得られるresolved graphは、load順やcatalogの列挙順に依存してはいけません。さらに、宣言したconstraint languageの範囲で有効解が存在する場合、greedyなversion選択や探索順だけを理由に解決不能としてはいけません。

複数の有効解が存在し、Acceptedなresolution policyでも一意に決められない場合は、solver内部の探索順で一つを暗黙選択せず、候補またはUnresolvedとして扱える必要があります。Semantic Interfaceを満たすproviderが複数ある場合も同様です。

Accepted Semantic Setは、root requirements、exact version、declaration fingerprint、Semantic Interface contract fingerprint、解決済みdependency / interface wiring、resolution policy、fingerprint canonicalization規則を再現できるlock、または同等の表現へ固定できる必要があります。Catalogへ新versionが追加されたことだけを理由にAccepted Semantic Setを再解決してはいけません。root requirementsや解決規則が変わった場合はstaleとして検出し、意味変更候補として扱います。

同じnamespaceやsemantic identityの意味を、互換性のない定義へ黙って差し替えてはいけません。複数の拡張が同じ意味へ異なる定義を与える場合も、読み込み順や偶然の実装順序で上書きせず、競合、優先関係、互換性を明示的に判定します。一つのCanonical Worldで互換性のない世代の意味体系を同時に有効化する場合は、namespaceやtranslationの境界を明示します。一意に決められない場合はUnresolvedとして扱います。

semantic versionとは別のcompatibility family / epoch / levelを必須軸として先に固定しません。version range等では表現できない互換性の差が複数Referenceで確認された場合に追加を検討します。

Extension packageの依存関係に生じるcycleと、業務上のRelation graphに存在するcycleは区別します。package dependency cycleは原則としてAccepted graphへ入れず、共通Interfaceの抽出やBridge Extension等によって解消できる構造を目指します。

あるExtensionが存在するだけで、別Extensionの既存の意味が暗黙に変わる方式を標準にはしません。組合せによって新しい意味が必要な場合は、Bridge Extensionや明示的なroot requirement等としてSemantic Setに現れる必要があります。

optionalなdiagnosticやProjectionであっても、その存在がShared AcceptanceのAccept / RejectやCanonical validityへ影響する場合は、単なるTooling依存として扱わずSemantic Setへ明示する必要があります。

Semantic Extensionの追加やversion変更、Profileによるroot requirement集合の変更によってAccepted Semantic Setが変わる場合は、sourceが変わっていなくても意味変更候補として扱います。新しいcompatible versionが見つかったことだけを理由に、Accepted Semantic Setを自動更新してはいけません。

Semantic Extensionのlogical identityと、実行・配布に使うartifact境界は同一である必要はありません。同じAccepted Semantic SetからTargetごとに異なるpackaging planを導出し、複数Extensionを一つのbuiltin / linked artifactへまとめたり、必要な実装だけをWasm等で遅延読込したりできる必要があります。この変換でSemantic Set fingerprintを物理配置へ依存させてはいけません。

実行codeを持たないdeclaration-only ExtensionまでRuntime artifactを要求してはいけません。実行codeが必要な場合も、Targetに応じてbuiltin / linked、portable sandboxed module、process等の実現方式を選べる余地を保ちます。Targetごとのpackaging差は、Semantic contractとConformanceを満たす限り、意味の差として扱いません。

意味を宣言できることは実行Authorityを意味しません。Plugin / DSL拡張もRQ-019の権限・Resource境界を迂回してはいけません。

## RQ-033 AIとToolが意味拡張を実装のレールとして利用できること

生成AI、Editor、Driver等は、Core内蔵の概念とPlugin / DSL拡張を同じ探索対象として扱い、利用可能な概念、適用条件、依存、Constraint、Validation、Projection、Capabilityへの接続を機械的に取得できる必要があります。

依存が推移的に大きくなっても、AI / Toolはresolved setだけでなく、各Extensionがどのroot requirementから導入されたか、どのRequirementをどのprovider / Semantic Interfaceが満たしたか、どの要素がそのExtensionへ逆依存しているか、解決できない場合は何が競合しているかを機械的に辿れる必要があります。

生成AIによる実装では、再利用可能な意味拡張の探索とComposition、決定論的に導出できる変換・Validationを、自由生成やApplication固有のcustom implementationより先に利用できる構造を目指します。Catalog全体を毎回読み込ませるのではなく、対象subjectとSemantic dependency graphから必要なclosureを切り出し、必要に応じて理由や影響を追加で探索できる構造を優先します。

複数の実装候補が同じ制約を満たして一意に決められない場合や、判断に必要な情報が不足している場合は、AIが暗黙に一つを選ばず、ProposalまたはUnresolvedとして扱える必要があります。依存競合も単なる「解決失敗」にまとめず、原因となるrequirementとその由来を説明できることを目指します。

resolution budget超過、Catalog不足、Interface authority不足等も、実際のdependency conflictと区別して説明できる必要があります。AIやToolが「解けなかった」ことを「解が存在しない」ことへ読み替えてはいけません。

この要求は、AIが誤らないことを前提にはしません。実装上の自由度を必要な箇所へ限定し、機械的に検証できる境界を増やすことで、同じ設計論点の再判断とApplication固有コードを減らすことを求めます。

案件の短い依頼から複数の拡張を作る場合は、既存設計と利用できる契約、不足する入出力、編集可能範囲、対象環境、独立した期待値を補って変更案を作れる必要があります。追加質問、仮定、未解決を残し、個別の拡張と実際の組合せ、更新後の互換性を検証します。短い指示で済むことや生成量を達成の根拠にせず、案件の必須条件と、レビュー・統合・更新・復旧に要した作業を追跡します。検証条件は [#3796](https://github.com/hat47x/tei-platform/issues/3796)・[#2018](https://github.com/hat47x/tei-platform/issues/2018)で具体化します。

## RQ-034 標準的な開発環境からTEIを改修・実行・検証できること

TEIは、人間や生成AIが、TEI専用のAgent Runtimeや常駐Adapterを必須とせず、一般的な開発環境から継続的に改修できなければなりません。

ChatGPT等のチャット実行環境、Codex、Claude Code、一般的なIDE、CLI中心のローカル環境、CI等は、いずれも開発環境の候補です。特定のAI製品、Chat UI、Agent frameworkを標準の開発経路へ固定しません。

各開発環境では、通常のRepository checkoutやGit worktree等を利用してSourceを編集し、TEI CLI、Hostが提供するShell / Filesystem / Git MCP、Repository内のTool、言語固有のToolchain等を使って、必要なBuild、Driver実行、Validation、Conformance、Test、生成物の確認まで、その環境内で行えることを基本とします。生成AIが隔離された開発Workspace内でSourceを直接編集する場合も、編集前にTEI固有のProposal objectへ変換することを必須にしません。

改修からBuild / Testまで同一環境で完結するには、開発HostがRepositoryをmaterializeでき、Filesystemを読み書きでき、processとGitを実行でき、必要なToolchainを利用できることが前提です。これらはTEI ApplicationのRuntime CapabilityやCanonical stateとして再定義する対象ではありません。Hostが一部の能力しか持たない場合も、その環境で可能な変更をGit等へ受け渡し、別の標準開発環境で継続できることを妨げません。

TEIは、この開発過程を管理するために、Agent Session、Agent Workspace、Checkpoint、Plan、Test実行回数、一般的な `verified / unverified` 状態等を、TEI固有の永続的なProduct stateとして要求してはいけません。Git、CI、開発Tool等が所有する状態を、TEI側へ重複して持ち込みません。

変更の受け渡しには、Git commit、branch、Pull Request等の既存Version管理を第一級の経路として利用できる必要があります。Gitを直接利用できない環境では、patch、bundle、file set、任意のWeb ServiceやCIを経由した受け渡し等を利用できる余地を持ちます。Gitで十分に表現できる変更に対して、TEI独自のChange Set形式を必須にしてはいけません。

TEI CLIは、Canonical meaning、Source、Dependency、Validation、Conformance等へ到達するための標準的な開発Interfaceとして利用できなければなりません。チャット実行環境等がMCPを利用する場合、汎用のShell / Filesystem / Git MCP等からTEI CLIを呼び出す構成を正規経路として許容し、TEI自身のdeveloper MCP serverを必須にはしません。TEI固有のMCP projectionを追加する場合も、CLIと別のCanonical解釈・Validation・Authority modelを実装してはいけません。同じ意味操作をCLI、MCP、Studio等から利用する場合、入口の違いだけでCanonical meaningが変化してはいけず、MCP経由であること自体を追加のSemantic authorityやRuntime authorityの根拠にもしてはいけません。

人間、ChatGPT、Codex、Claude Code等のどの手段でSourceが編集されたかは、Canonical meaningそのものの一部にはしません。変更後のauthoritative sourceから、特定のAgent、Chat transcript、Editor内部状態等なしにCanonical meaningを再構築できる必要があります。

外部の開発環境が持つShell、Filesystem、Git等の操作権限を、TEI Repositoryを編集するという理由だけでTEI ApplicationのRuntime Capabilityとして再定義することも要求しません。一方、実Database、外部Service、Secret、Production相当Resource、その他の外部副作用へ到達する場合は、RQ-018〜RQ-020のCommand / Observation、Authority、Resource、unknownの境界を維持します。

Agent Adapter、TEI固有のdeveloper MCP、統合Service等を追加することは妨げません。ただし、それらは特定環境との連携や利便性を高める任意機能とし、標準的なGit / CLIやHost-provided MCPによる開発、Canonical sourceへの到達に必要な前提にはしません。

**TEI自身の開発への適用（開発能力の継続的な向上）**：TEIは、その意味定義・型付き参照・生成・検証・可視化の能力を、TEI自身の実際の設計、実装、統合、保守にも活用できなければなりません。一つの作業で整備したData／Function／Businessの定義や独立した期待値から、次の作業に必要な対象・影響・検証候補・未決事項を根拠付きで取り出し、人間や異なる生成AIが再調査・転記を繰り返さずに引き継げることを求めます。通常のGit／CLI／IDEからの改修を妨げず、開発過程の状態や権限の第二の正本を持ちません。

設計・生成された契約・実入口・実行証拠を相互に照合し、不整合や不足を一箇所の意味定義または既存の実現契約へ戻せることを求めます。自己記述や生成を実際のTEI本体・開発工程のConsumerへ段階的に適用し、独立した検証によって同じ意味を保つことを確かめます。TEIの生成結果や過去のCIだけを根拠に自らの正しさを証明してはいけません。適用範囲・未観測・異なる版や環境を区別します。

自己適用は開発の速さと品質の両方を高めるためのものであり、利用回数や生成量だけでは達成したとみなしません。実際の複数の連続した開発作業で、従来の方法と同一の終了条件のもと、初回準備と反復利用の手数・時間・再作業・検証の欠落を比較します。既存の工程や開発ツールで十分な場合には追加機構を強制しません。実証の順序と評価は [#9516](https://github.com/hat47x/tei-platform/issues/9516) に集約し、[#1445](https://github.com/hat47x/tei-platform/issues/1445) の工程支援・[#2831](https://github.com/hat47x/tei-platform/issues/2831) の自己構築・[#2018](https://github.com/hat47x/tei-platform/issues/2018) の負担比較と接続します。

## RQ-035 一般開発者が異種データソースのデータと構造を管理できること

TEIは、RDB、Document／Key-Value／GraphなどのNoSQL、ファイル／ログ、クラウドAPI／サービスを、Providerと標準データ構造・表現型・Functionの組合せにより、一般開発者向けの共通操作・調査・モデル化の対象にできなければなりません。SQL／NoSQLクライアントやログ閲覧画面は、この共通能力の用途別投影であり、独立した意味正本を持ちません。

標準の職掌には、接続と能力発見、範囲と由来を明示した閲覧・検索・抽出・分析、Providerが許可するデータの作成／更新／削除、既存データ構造のリバースエンジニアリング、**テーブル・カラム・制約・インデックス・コレクション等の構造定義の作成／変更／削除**、構造差分とMigrationの計画・適用・再観測を含めます。データ構造の定義とその変更管理は開発ツールの責務であり、DDLを一律にDBA作業として除外してはいけません。一方、DBサーバーやクラスタの管理、バックアップ／復旧、レプリケーション、容量・表領域、DBユーザー／ロール等の基盤運用管理はTEI標準の範囲外とします。専門プラグインでの実現を禁止する意味ではありません。

情報源の種類が異なっても、観測された物理構造、サンプリングによる構造候補、受理された論理的意味、望ましい構造、実際の構造、比較未確定を区別できなければなりません。RDBの物理FKやログ中の相関ID、NoSQL文書の頻出フィールドから、業務上の同一性・Relation・更新権限を自動的に受理してはいけません。NULL・欠損・未取得・非開示・サンプル外・途中失敗・空集合を混同せず、Query結果の完全性、時間窓、重複・順序、出典と鮮度を目的相対で説明できる必要があります。

操作が利用可能かどうかは、Provider種別名や静的な「対応」表示だけでなく、対象Instance・環境・操作・Scope・現時点のGrantに基づいて判定します。取得をProviderへ要求した範囲、Providerが実際に取得した範囲、Consumerへ開示した範囲は独立に観測し、Read-only表示、Plan生成、受理済み意味、現在の実行権限、実効果、Receipt、独立再観測をそれぞれ別の資格として扱います。破壊的DDLは標準機能でも、外部の実対象への実行条件を満たさずに適用してはいけません。

ネイティブSQL・NoSQL固有クエリ・API固有の操作と意味を保持し、共通操作で表現できない部分を黙った全件取得・編集用全置換・Query変換へ置き換えてはいけません。未知・部分取得・権限拒否・未対応・コスト上限は診断として扱い、必要に応じて明示的な代替操作を提案します。CLIで使える最小の読み取り契約と、MCP・Studio・生成AIスキルからの同じContractの利用を許し、Workbench専用の権限・キャッシュ・Query Engine・意味正本を作りません。

この要求はRQ-001〜008、RQ-010〜011、RQ-018〜021、RQ-034の境界を継承します。実装・受入計画は[#3270](https://github.com/hat47x/tei-platform/issues/3270)と[横断設計](../plan/design/DATA_SOURCE_WORKBENCH_STANDARD_SCOPE_2026-11.md)に置き、要求の成立と現行参照実装の到達範囲を混同しません。

## RQ-036 ドメインの全容を図表とナビゲーションで理解・拡張できること

TEIは、ドメインやシステムを構成するData、Function、Business Procedure、Event／Event Group、State／Transition、Rule、Pattern、Operation、Provider、外部連携、適用されたPluginや拡張点について、**一貫した全体像をTEI自身から図表として導出**しなければなりません。個別Patternやデータ定義が単独で説明されるだけでは不十分です。利用者が事前のドメイン知識を持たなくても、全体像から「何を扱うか、何がきっかけで、誰／何が動き、状態がどう変わり、どの機能を使い、どこを変更できるか」を段階的に理解し、対応する定義へ移動できなければなりません。

標準の図表体系には、全体マップ、Data／関係／組織等の構造、Business／Event Flow、Lifecycle／State Transition、FunctionとそのPatternの構成、Event×State×ActionおよびData×Functionなどの横断表、実行・出典・公開資格の参照を含め、同じ意味対象の識別子と版を保って相互に移動できる必要があります。特定の図法・GUIフレームワーク・RendererをCoreに固定することは求めません。Graphを描画できないConsumerでも、同等の階層表・テキスト図・型付き参照を提供できる必要があります。

図表上で、**標準として変更してはならない契約、標準で設定できる箇所、明示的なExtension／Hook、案件固有の置換可能な箇所、観測・未受理に留まる箇所**を識別できなければなりません。カスタムがある場合は、標準Flow、カスタムの差分、合成後の実効Flowとその適用Target／Provider／Plugin版を辿れなければなりません。カスタムによって標準のIdentity、Meaning、Source/Revision、型、Guard、認可、Effect／Receipt等の不変条件を黙って迂回してはいけません。 ここで固定するのは実行手順を一つの順番に限定することではなく、**構成を変更しても破ってはならない保証**です。Lifecycleやイベント・対話フローは標準の型付きデータ／グラフから構成でき、許容された拡張点とPluginにより構造を変更しても、合成後のグラフを再検証して実行先へ生成できる必要があります。実行中の処理を、新版のグラフに暗黙に移し替えてはいけません。変更を提案・受理・生成・適用できる範囲と、実際に実行可能であるという資格を混同してはいけません。

「全容」の保証は、対象となるWorld、必要なSource集合、Scope／公開資格、Model／Generator／Pluginの版に相対的なものとします。必要要素が未取得・未解決・非開示・未対応・競合・失効しているときは、その範囲と原因をガイドと図表に明示し、表示できた部分だけを全体として扱ってはいけません。出典に根拠のない関連・説明や将来状態をAI／UIが自動補完して確定してはいけません。導出された図表は意味の第二正本とせず、SourceとAccepted Meaningへ戻れる必要があります。

**図表を全体のガイドとして保つこと**：大きなBusiness／Event Flow、状態遷移図、構成図のように機能や処理の全体像を描く図表は、一度眺めて終わる挿絵ではありません。利用者が個別要素を確認・編集している間も、全体の道案内として働かなければなりません。利用者は全体像の中の**現在地**を常に把握でき、全体像から個別要素の定義・図表・表へジャンプし、元の全体像の同じ位置へ戻れる必要があります。個別の画面・表・定義を開いたときも、その要素が全体のどの区画・段階にあり、何から来て何へ渡り、どの上位要素に属するかを示します。大きすぎて一枚では読めない図表は、同じ意味対象から**階層化した概観と詳細**として導出します。詳細へ進んでも上位の位置づけを失わず、概観にも詳細側の未解決・カスタム・不足が集約されて見える必要があります。対象ドメインの知識を持たない利用者が、大きな概念の中で個別要素を把握し、迷わずに作業できることを目的とします。

この案内は、人間向けGUIだけの機能にしてはいけません。**生成AIにとっても読みやすい表現**で同じ全体像・現在地・近傍・ジャンプ先を得られる必要があります。描画済みの図や大きな生データをAIが直接読み解くのが煩雑な場合は、CLI・MCP等を通じて、概観の階層、選んだ要素の位置づけ、前後と上下の要素、型付き参照、未解決の範囲を、必要な深さと量に絞った構造化テキストとして提供します。この表現も同じAccepted Meaning／Sourceから導出し、人間向けの図表と識別子・版・公開資格を一致させます。AI向けの要約や説明を別の正本にしてはいけません。

**図表は実装である以前に設計書であること**：これらの図表と案内は、実装が出来上がった後に状態を描く説明図ではありません。まず**設計書**として、何を作るか、各要素の責務・入出力・前後関係・不変条件・変更可能箇所を、実装の有無にかかわらず読めなければなりません。そのうえで設計書は**直接的に実装のガイド**になる必要があります。人間や生成AIの実装者は、図表の要素から、その要素を実現する生成器・Plugin・Hook・手書き実装・試験の所在と、未実装・未検証の範囲へ辿れなければなりません。実装に着手するときは、全体像の中で今どの要素を実装しているかを把握したまま作業でき、実装の結果は同じ要素へ戻って確認できる必要があります。提案中の設計と受理済みの設計、実装済み・生成済み・検証済みの資格は区別して示し、図表があることを実装済みの証拠としてはいけません。逆に、実装から設計書を逆算して正本にしてもいけません。

本要求はRQ-002／003／008／010／011／014／025／026／027／028／030／031／032の境界を継承します。具体的な図表の組、ナビゲーション、標準／拡張箇所の凡例、必要集合・完全性の検収、横断的なHook/Generator実効Flow、全体像を案内として保つ現在地の表示と生成AI向けの表現は[三要素MethodとDiagramの横断設計§19](../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)で扱います。**要求の追加は、その機能が現行TEIに実装済みであることを意味しません**。

## RQ-037 Plugin／Contractの検証済み組合せを構成BOMとして再利用できること

TEIは、Plugin、Contract、Provider、Consumer、Target等の互換な組合せを、適用範囲と検証根拠を伴う**Verified Composition BOM**として記録・検索・再評価できなければなりません。Packageを列挙する在庫表・SBOM、宣言されたCapability、Plugin Lock、実Build Artifact、試験計画、実行されたConformance、現在のHost Grantは異なる情報です。選択・ロード・実呼出し・独立Expectedに対する合格を区別し、宣言が揃っただけで「検証済み」と表示してはいけません。

複数バージョンのProviderとConsumerを組み合わせる試験では、組合せごとのexact Contract／Provider実装／Consumer実装／Target／Sourceと外部依存の実消費範囲／Build Artifact／Toolchain／Scope／試験Scenario／独立Expected／実行Attemptを辿れる必要があります。2×2の全4行を合格と呼ぶには各行の実Build・Link／Load・Invokeと適格な検証根拠が必要です。Full Cartesian／Pairwise／制約付きの選択はテスト計画の効率化手段であり、未選択・未実行・不可能・未知の組合せをPASSへ変換してはいけません。特定Scopeでの履歴Conformanceと現在の実行権限・開示資格・業務上のMeaning受理も別に検証します。

BOMや試験証拠の再利用は、同じVersion文字列やJSONの意味上の同値だけでは認めません。Consumer自身のSource／Source Index、別Workspaceから読み込んだProviderの原文・Manifest・Revision、Capability等の選択規則とその内容の指紋、実際にBuildへ取り込んだ入力とArtifact、独立Expectedの版・範囲を用途相対で照合する必要があります。A→B→A、取得不可・部分受領、過去の別Attempt、Tenant／Host Grant変更は、その原因と再評価範囲を保持します。必要な依存が未知なら資格も未知とし、一方で未消費・非干渉と確認できた資産の変更だけで無関係な全組合せを失効させてはいけません。

利用者・生成AIは、組合せ候補、試験した版、限定された適格範囲、未試験・失敗・失効理由、変更時に必要な再試験を、CLI／Studio等の共通Application APIを通して確認できることを目指します。BOMが参照する証拠は、#951のContract／Provider解決、#1016のComposition、#943／#2600の実Build、#1180／#2514のDriver Scenarioと独立Expected、#3262の必要Design Context、#1251の実Provider呼出しを再利用し、第二のResolver・Runner・Artifact Store・独立Host・権限発行機構を作りません。

**本要求は標準製品能力の要件であり、実装・受入完了の宣言ではありません。** 現時点のPairwise／Witness整合の限定Referenceは、真正なProvider×Consumerの実2×2 Conformance、実二Consumer、Trusted Receipt、現在Grantを証明しません。設計・受入のOwnerは[#3267](https://github.com/hat47x/tei-platform/issues/3267)、既存の限定Reference Draftは[#3297](https://github.com/hat47x/tei-platform/pull/3297)とします。RQ-035は異種Data Source Workbench、**RQ-036は全容Model Map**であり、番号・意味を兼用しません。

## 要求を実装へ落とすときの原則

個別IssueやADRを起票するときは、どのProduct Requirementの不確実性を減らす作業なのかを明記します。

特定Providerの深い実装作業が続く場合でも、プロダクト全体として重要な要求が長期間手つかずになっていないかをMilestoneで確認します。

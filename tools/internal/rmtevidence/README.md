# Source transcription candidate Evidence

この内部Referenceは、利用者が指定したsource fileから観測した一つのnodeを、Shared Acceptanceへ渡すtyped Evidence contractを扱います。公開Repositoryには第三者のsource fileや、その内容を含む観測記録を同梱しません。

このEvidenceはsemantic changeそのものではありません。ローカルsource artifact上の観測を固定し、semantic deltaはShared AcceptanceのCandidate側で別に明示します。

保持するのは次です。

- source format / format version
- exact local source artifact digest
- source nodeを指すname-independent token
- mapping contract fingerprint
- known standard constructであるか
- mapped / unmapped
- candidate classification / Extension
- authority limit
- Evidence fingerprint

保持しないものは次です。

- source value / text
- legacy ID値
- exact structural locator
- arbitrary unknown element / attribute名
- Reference Model本文
- Acceptance Decision
- Runtime Authority

unknown / namespaced constructは名前をEvidenceへ出さず、`sourceConstructKnown=false`かつ`mappingStatus=unmapped`のまま保持します。

Evidence fingerprintは内容の同一性を示すだけで、観測者の署名やConformance、human approvalを証明しません。現在のexternal sourceとmapping contractへ再照合する場合は、Source Adapter側でEvidenceに保存された`SourceToken`をexact source内で再解決し、そのnodeからEvidenceを再構成してfingerprint一致を確認します。再入場時に元のnode ordinalを会話や一時状態から渡し直す必要はありません。

Shared Acceptanceへ接続するときは、このschemaをtyped artifactとして検証します。任意JSONをartifact Evidenceとして受け入れるための一般化には使いません。


## 公開語彙の境界

typed Evidenceは、producerが`sourceConstructKnown=true`と書いただけではconstructをknownとして扱いません。Xead / Xeafごとに公開可能な標準constructを検証し、異なるformatのconstructや任意の名称を拒否します。

`classification`もRMTで定義した語彙だけを受け付けます。`mappingStatus=unmapped`の場合は`classification=unresolved`だけを許可し、Extensionを付けません。これにより、Source Adapterを経由せずに手作業でEvidenceを組み立てても、unknown constructをmapped candidateとして表現できないようにします。

この語彙検査はobserver Conformanceの代わりではありません。標準construct名として妥当であることと、qualified Source Adapterが実際のsourceを観測したことは別の主張です。

Source Adapter、`xead-source-transcription-contract.synthetic.json`、typed Evidenceは責務が異なるため、語彙の定義自体は別に持ちます。ただし、三者の更新ずれはReference testで検出します。Xead / Xeafのconstruct集合と、転写契約で使うclassificationが一致しなければtestを失敗させます。


## 公開token

`Extension`と`authorityLimits`はPlugin-firstの拡張点に関わるため、固定enumにはしません。一方、public typed Evidenceへ任意の説明文を保存できる状態にもしていません。

schema v0では、これらを長さ上限のあるASCII tokenに限定します。空白を含む文章、Unicode本文、過度に長い値は拒否します。current transcription contractで使うExtensionとauthority limitも同じ条件を満たすことをReference testで確認します。

`authorityLimits`は、Evidenceを作った側の申告です。Shared Acceptanceは添付のときに、Evidenceの形とfingerprintを検査しますが、元のsourceとは照合しません。そのため、tokenを足したり消したりしてfingerprintを作り直したEvidenceも添付できます。見つけるには、同じsourceとmapping contractを使い、Source Adapterの[`-verify-candidate-evidence`](../../reference-xead-source-adapter/README.md)で照合します。

| 段階 | 確かめること | 確かめないこと |
| --- | --- | --- |
| 添付 | Evidenceの形と、内容とfingerprintの一致 | 元のsourceとの一致、申告の正しさ |
| 照合（`-verify-candidate-evidence`） | 今のsource・mapping contract・Adapterから作り直したEvidenceとの一致 | 断った理由が改ざんか、Adapterやcontractの更新か |
| レビュー | 記録の内容を人に見せる | 申告の正しさ。申告がないことも、条件がないことの証拠にならない |
| 受理 | 渡されたレビューのfingerprintが、今の候補のレビューと一致すること | 元のsourceとの照合をしたか、人がレビューを読んだか |

受理のときに照合を強制しません。Shared Acceptanceはsourceを持たない候補も扱い、照合に使うcontractは呼び出す側が渡すためです。また、照合はAdapterの更新前に正しく作られたEvidenceも断ります。照合が必要な受理では、受理する人がレビューの前に照合します。人のレビューを通らない受理を作るときは、この判断を見直します。

この制約は、悪意あるproducerがtokenへ情報を符号化することまで防ぐ仕組みではありません。また、tokenが構文上妥当でも、そのExtensionが実際にqualified Providerへ結び付くことは証明しません。Provider Conformanceとobserver authorityは#951側の別境界です。

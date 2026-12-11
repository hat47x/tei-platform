# Build Execution / Subject Binding Reference

GitHub #1080 / #1097 / #1102 のread-only Referenceです。

## 節の索引

各節はこの文書の一番上の見出しです。

- [固定版の検証入口](#固定版の検証入口)
- [分けるidentity](#分けるidentity)
- [current BuildPlanとの互換](#current-buildplanとの互換)
- [既存LockedBuildから複数member ArtifactSetへ](#既存lockedbuildから複数member-artifactsetへ)
- [BuildExecutionResultは実行回数を識別しない](#buildexecutionresultは実行回数を識別しない)
- [Artifact Set](#artifact-set)
- [Authority](#authority)
- [非目標](#非目標)
- [Reproducibility Evidence](#reproducibility-evidence)
- [非Plugin artifact](#非plugin-artifact)
- [read-only Evidence runner](#read-only-evidence-runner)
- [Build-only DAG](#build-only-dag)
- [Subject bindingはBuildExecutionResultへ束縛する](#subject-bindingはbuildexecutionresultへ束縛する)
- [Attestation / Trust](#attestation--trust)
- [Build graphはambient inputを許さない](#build-graphはambient-inputを許さない)
- [Producer outputもBuildExecutionResultへ束縛する](#producer-outputもbuildexecutionresultへ束縛する)
- [self-hosted Builderのsubject binding](#self-hosted-builderのsubject-binding)
- [実TEI CLIの限定束縛](#実tei-cliの限定束縛)

## 固定版の検証入口

リポジトリのGo版、Bash、Python 3があるLinux環境で、ルートから実行する。追跡・未追跡・無視ファイルがないクリーンなチェックアウトと、完全な対象SHAを使用する。

```bash
bash tools/reference-build-execution-binding/verify-evidence.sh EXACT_HEAD
```

個別試験を実行し、既存の参照用証拠JSONの共有主体、実行結果、複数出力の差分、初期構築の外部種、段階間の構築器束縛、失効に伴う信頼判断、権限を付与しない制約を確認する。成功時は生成した既存JSONを標準出力へ返し、対象SHA・Go版・実行前後のクリーン状態は標準エラーへ出す。結果や申し送りの文書を作成しない。

これは合成参照例の検査であり、JSONの真正性、暗号学的な署名、独立した構築回数、実行権限の検証器ではない。全体健全性は同じコミットで`bash tools/repository-health-check.sh`を別に実行する。対象版、結果、残条件は[課題 #1107](https://github.com/hat47x/tei-platform/issues/1107)へ記載する。

現行の`internal/plugin.BuildPlan`は、一つのPlugin buildを正確に表す契約として維持します。このReferenceはproduction型を変更せず、そこから「build execution」と「logical Plugin subject」を分けて表した場合に何が残るかを検証します。

## 分けるidentity

```text
BuildExecutionPlan
  exact Sources
  exact Builder
  Recipe
  Output Contract
  build-only Dependencies
  Target / Profile / Parameters

ArtifactSet
  physical output members
  role / format / digest
  locator is not content identity

BuildExecutionResult
  ExecutionPlan fingerprint
  ArtifactSet fingerprint

PluginSubjectBinding
  Plugin identity
  Plugin definition fingerprint
  ExecutionPlan fingerprint
  ArtifactSet fingerprint
  consumed output roles

RuntimeEngineSubjectBinding
  Runtime Engine identity
  ExecutionPlan fingerprint
  ArtifactSet fingerprint
  consumed output role
```

Sourceの`Locator`もcontent identityとは分けます。exact digestが同じであれば、Repository pathやstore locatorが変わっただけではBuildExecutionPlan fingerprintを変えません。Locatorは再取得・観測のために保持しますが、artifact-affecting input identityではありません。

ただし、path自体がbuild意味へ影響する場合まで無視してよいわけではありません。Goのpackage/module path、relative embed、生成器のlogical entrypoint等、位置がartifactへ影響し得る情報は、builder adapterがSource closure digest、Recipe、Parameter等の**build input identity**へ含める必要があります。Locatorだけにbuild意味を隠したままidentityから落とすことは許容しません。

SHA-256の16進表記は、現行Build / Runtime contractが大文字・小文字のどちらも受理するため、identity計算時に小文字へ正規化します。同じdigestを文字表記の大小だけで別artifactや別executionとして扱いません。`sha256:` prefix自体は現行contractどおり固定です。

重要なのは、同じartifact bytesと同じbuild executionを同一視しないことです。

```text
same bytes + different build inputs
  -> same ArtifactSet content identity
  -> different BuildExecutionResult identity
```

逆に、一つのbuild execution / physical artifactへ複数logical Pluginを結ぶ場合は、executionとArtifactSetを共有し、subject bindingだけを分けます。

## current BuildPlanとの互換

`projectPluginBuild`は、current `BuildPlan + LockedBuild`を次へ射影します。

```text
current Plugin BuildPlan
  -> BuildExecutionPlan
  -> one-member ArtifactSet
  -> BuildExecutionResult
  -> PluginSubjectBinding
```

current BuildPlanの`OutputKind`は消しません。Referenceではdomain-neutral側の`OutputContract`へ保持し、output semanticsが違うbuildを同じexecution identityへ潰さないようにします。

これはcurrent BuildPlanを新しい型へ移行したことを意味しません。production modelの変更可否は、Referenceのpressureが十分に揃ってから判断します。

### projectionの停止条件

Plugin IDやPlugin definition fingerprintをdomain-neutral execution identityから外すことは、「definitionはbuild inputではない」という一般則を意味しません。

このReferenceのprojectionが妥当なのは、artifact bytesへ影響するdefinition内容がすでに次のいずれかへexactに閉じている場合です。

- Build Source closure
- Recipe / Entrypoint
- build Parameter
- exact Builder / build-only Dependency

たとえばPlugin descriptorの内容をbuilderがartifact生成へ使うなら、そのdescriptor bytesまたは同等のsemantic fingerprintがBuild Source identityへ現れなければなりません。

```text
PluginDefinitionFingerprint changed
but artifact-affecting input identity unchanged
```

という状態を自動的に安全とはみなしません。

current `BuildPlan`からこのReferenceへ射影する処理は候補モデルのpressureであり、production化する際には「artifact-affecting definition closureが完全である」というEvidenceまたはcontractが必要です。

## 既存LockedBuildから複数member ArtifactSetへ

current `plugin.LockedBuild`は一つの`ArtifactDigest`だけを持ちます。このReferenceはproduction型を変えず、**その既存Lockが固定したartifactが、複数memberのArtifactSetのどのroleか**をexactに結びます。

```text
LockedBuild (single artifact digest)
  + BuildExecutionResult (exact plan / set fingerprint)
  + ArtifactSet (N members)
  -> LockedBuildArtifactSetBinding
```

`bindLockedBuildToArtifactSet`は次を要求します。

- `BuildExecutionResult`が渡されたArtifactSetのfingerprintを指す
- 指定roleのmemberが集合内にちょうど一つある
- そのmemberのdigestが`LockedBuild.ArtifactDigest`と一致する
- digestを集合や実bytesから再計算してLockへ書き戻さない

これは`LockedBuild`を複数artifactへ拡張したことでも、CoreへTarget固有のRole enumを追加したことでもありません。bindingはAcceptance / Trust / Runtime Authorityを付与しません。

実コンパイラで二つの実行ファイルを一度の`go build`で生成し、片方のdigestを持つ`LockedBuild`を対応するroleへ結ぶ試験を持つ。誤ったrole、digest不一致、resultと集合の不一致は拒否します。

## BuildExecutionResultは実行回数を識別しない

`BuildExecutionResult` は、exact `BuildExecutionPlan` と `ArtifactSet` の**内容上の対応**を識別する。個別のBuild Attempt（実際に実行した一回の観測）を識別するものではない。

```text
Plan A + ArtifactSet X -> Result R
Plan A + ArtifactSet X -> Result R  （別の実行でも同一）
Plan B + ArtifactSet X -> Result S  （Planが違うので別）
```

したがって、`Result R` を二回提示しても「独立して二回buildし、結果が一致した」Evidenceにはならない。実際の二回実行・失敗・再試行と、各Attemptで観測したResultの対応は#1110 / #1083のAttempt / Reproducibility Evidenceの責務とする。

このReferenceはResult content identityとtyped subject bindingだけを検証し、actual Attempt count、Host execution、bit reproducibilityの成立を非主張とする。詳細なproduction移行停止線と負例SBP-05/06は#943 / Draft #1186を参照。

## Artifact Set

#1102の最小pressureとして、複数physical outputを一つのcontent setとして扱います。

最初のprofileではroleを一意にします。filesystem pathやURLは`Locator`であり、content identityには含めません。

そのため、同じrole / format / digestを別の場所へ配置してもArtifactSet fingerprintは変わりません。一方、member bytes、role、formatが変わればidentityは変わります。

Target固有のrole enumをCoreへ追加する提案ではありません。

## Authority

このReferenceのfingerprintやbindingは、次のAuthorityを与えません。

- Plugin Acceptance
- Runtime selection
- Capability Provider Authority
- deployment permission
- artifact signature trust

Build executionをlogical subjectから分けて追跡できることだけを確認します。

## 非目標

- current `BuildPlan` / `LockedBuild`の置換
- production Build scheduler
- packaging optimizer
- Artifact Store
- Attestation / signing
- multi-output deployment layout
- filesystem pathをartifact member identityにすること


## Reproducibility Evidence

Artifact Setの二回build比較では、aggregate fingerprintの一致/不一致だけを残しません。

Referenceは次を別々に保持します。

- second buildから欠けたrole
- second buildに増えたrole
- 同じroleでformat / digestが変わったmember

Locatorだけの変更はcontent driftに数えません。

これにより`reproducible=false`でも差分Evidenceを失わず、どのphysical outputが変わったかを追跡できます。

## 非Plugin artifact

#1080のpressureとして、既存`internal/plugin/runtime.RuntimeEngineIdentity`をfake Pluginへ変換せず、`RuntimeEngineSubjectBinding`で同じBuildExecutionPlan / ArtifactSetへ結べることも確認します。

Runtime Engine bindingはselected output roleのdigestと`ImplementationDigest`、Build TargetとEngine Targetをcross-checkします。

このReferenceにより、共通化の単位は「Plugin Build」ではなくbuild execution / physical outputであり、PluginやRuntime Engineは後段のtyped subject bindingとして分けられる候補が得られます。

## read-only Evidence runner

Referenceはfilesystemやnetworkへ書き込まず、固定fixtureから決定論的なJSON Evidenceを出力します。

```bash
go run ./tools/reference-build-execution-binding
```

Evidenceには次を含めます。

- one execution / one Artifact Setを共有する二つのPlugin binding
- multi-output Artifact Set
- missing / extra / changed memberを保持した非再現比較
- fake Pluginを使わないRuntime Engine binding
- authorityを付与しないことを示すlimit

runnerの出力が成立してもproduction Build model採用やAcceptance成立とは扱いません。

## Build-only DAG

#1103のpressureも同じReferenceへ接続します。Runtime Plugin dependencyとは別に、resolved Build execution間のproducer / consumer因果だけを`BuildGraph`で表します。

```text
BuildGraphNode
  node-local ID
  exact BuildExecutionPlan fingerprint

BuildGraphEdge
  producer node
  output role
  consumer node
  exact consumer input binding
    - builder
    - or BuildDependency(kind / id / version)

BuildGraphSeed
  exact external artifact
  external boundary
  consumer node
  exact consumer input binding
    - builder
    - or BuildDependency(kind / id / version)
```

Graph identityはnode宣言順やschedulerの実行順に依存しません。一方、node execution fingerprint、edgeのoutput selector、stage0 seed artifact、trust boundaryを変えればidentityが変わります。

通常のdependency cycleはfail-closedで拒否し、診断にはcycle pathを残します。

```text
a -> b -> c -> a
```

self-hostingはcycle例外にしません。

```text
stage0 exact trusted seed
  -> stage1 node
stage1 builder-artifact
  -> stage2 node
```

stage0はBuild nodeへ偽装せず、`BuildGraphSeed`として明示します。Reference runnerもこのstage0 / stage1 / stage2境界をEvidenceへ出力します。

既存`Definition.Requires`のRuntime Plugin dependencyからBuild edgeを暗黙生成しません。既存Plugin resolverのversion resolution / Runtime semanticsとも統合していません。

### stage0 boundaryとTrust

`BuildGraphSeed.TrustBoundary`は「ここから先が外部seedに依存する」という境界を記録するためのfieldです。Referenceの値は`external-stage0-seed`とし、stage0 seedが信頼済みであること自体は主張しません。

seed issuer、attestation、現在のTrust受理・失効は#1104の責務です。Build graphの存在やstage convergenceだけでstage0 trustを証明しません。

Build graphのedgeは順序だけを表すものではありません。`verifyBuildGraphBindings`はproducerのArtifact Setから指定Roleを選び、そのdigestがconsumerのexact `Builder.ArtifactDigest`またはexact `BuildDependency(kind/id/version).ArtifactDigest`と一致することを確認します。

これにより「graph上は依存しているが、実際のconsumerが別artifactを使った」という偽のprovenanceを拒否します。stage0 seedも同じinput bindingを通し、stage1が実際にそのexact seed builderを使うことをcross-checkします。

### node failure / blocked / partial output

Build graphのsemantic identityと、ある実行のnode状態を分けます。

```text
BuildGraph
  semantic DAG identity

BuildGraphExecution
  graph fingerprint
  node observation: succeeded / failed / blocked
```

- 実行観測はgraphの全nodeにちょうど1件必要です。未知node・重複・欠落は拒否します。
- producerがfailedまたはblockedなら、consumerは`blocked`でなければなりません。producer失敗後の`success`は拒否します。
- 全producerがsucceededなのに`blocked`と報告することも拒否します。
- `failed`は理由を必須とし、`succeeded`/`blocked`へ失敗理由を付けません。
- `pinBuildGraphExecution`は全nodeがsucceededのときだけpin可能なnode idを返します。1件でもfailed/blockedなら、部分出力をcanonicalとしてpinせずエラーにします。
- execution statusは`BuildGraph`のfingerprintを変えません。scheduler順・並列実行・成否はsemantic graph identityの外です。

## Subject bindingはBuildExecutionResultへ束縛する

`ExecutionPlanFingerprint`と`ArtifactSetFingerprint`を別々に保持するだけでは、別々のbuild runから得たplanとartifact setを後から組み合わせる余地があります。

そのためPlugin / Runtime Engineのsubject bindingは、両fingerprintから構成される`BuildExecutionResultFingerprint`も必須で持ちます。

```text
BuildExecutionPlan
  +
ArtifactSet
  ↓
BuildExecutionResult
  ↓
typed Subject Binding
```

binding verificationでは、指定されたplan / setからResult fingerprintを再計算し、bindingのResult fingerprintと一致することを要求します。

これによりsubjectは「このplan」と「このartifact set」を独立に参照するのではなく、その組合せとして観測されたbuild resultへ束縛されます。

ただし、このReferenceはbuild executionの実行時刻やHost observationまで署名済みEvidenceにしたものではありません。Attestation / Trustは#1104の別責務です。

## Attestation / Trust

#1104の最初のReference pressureも同じread-only toolへ接続します。

```text
BuildExecutionResult
  -> BuildAttestation
       exact result fingerprint
       Artifact Set / member subject
       Issuer
       Signature Profile
  -> BuildAttestationVerification
  -> current Trust Policy
  -> AttestationTrustDecision
```

Referenceの署名profileは`tei.reference.fake-signature/v1`です。これはbinding semanticsを検証するための決定論的fake署名であり、暗号的安全性を一切証明しません。

重要な分離:

- reproducible build != trusted build
- signed attestation != trusted issuer
- immutable attestation != immutable trust
- policy revocationでTrust decisionは変わる
- policy revocationでAttestation fingerprint自体は変わらない

Trust評価はraw Attestationだけでは行いません。先にBuildExecutionResult / Artifact Set / fake signatureを検証して`BuildAttestationVerification`を得て、そのverification Evidenceと一致するAttestationだけをcurrent policyへ渡します。

Artifact Set全体へのattestationと、特定member role/digestへのattestationも区別します。

## Build graphはambient inputを許さない

Build graphを単なる順序図ではなくprovenanceとして扱うため、各Build nodeのexact inputはgraph内で一意に説明できることを要求します。

対象:

- exact `Builder`
- すべての`BuildDependency`

それぞれが、次のどちらか一つへ戻れなければなりません。

```text
producer node output
or
explicit external seed
```

graphに現れないambient builder / SDK / generator artifactは受理しません。

逆に、同じconsumer inputを複数edgeやseed+edgeで二重供給することも拒否します。

## Producer outputもBuildExecutionResultへ束縛する

producer nodeの`BuildExecutionPlan`と`ArtifactSet`を別々に正しいものとして持つだけでは、別runのoutput setを後から組み合わせる余地があります。

そのためgraph内のproducer outputは:

```text
BuildGraphNodeOutput
  ArtifactSet
  BuildExecutionResultFingerprint
```

として保持し、producer nodeのexact planとそのArtifactSetからResult fingerprintを再計算して一致を要求します。

これにより:

```text
producer exact plan
  +
producer exact ArtifactSet
  ->
exact BuildExecutionResult
```

の組合せまでgraph provenanceに含めます。

## self-hosted Builderのsubject binding

self-hostingでは、stage1が出したbytesとstage2のBuilder artifact digestが一致するだけでは十分ではありません。同じbytesを別のlogical Builder identityとして扱う余地が残るためです。

Referenceでは`BuilderSubjectBinding`を追加し:

```text
stage1 BuildExecutionResult
  -> exact BuilderIdentity
  -> stage2 BuildExecutionPlan.Builder
```

を検証します。

一致条件:

- Builder ID
- Version
- ContractVersion
- ArtifactDigest

ArtifactDigestは現行contractどおりhex caseを正規化して比較します。

このbindingもAcceptance / Trust / Runtime Authorityを付与しません。stage0 seedのTrustは引き続き別責務です。

## 実TEI CLIの限定束縛

`real_tei_cli_build_test.go`は、`cmd/tei`の実binaryを、新しいPlan型・DSL・Plugin IDを作らずに既存の`BuildExecutionPlan` / `ArtifactSet` / `BuildExecutionResult` / `compareArtifactSets`へ束縛します。`internal/plugin`のBuildPlanは変更しません。

手順:

1. リポジトリルートで`go list -deps -json ./cmd/tei`を取り、モジュール内のファイル(Go/native source、`go:embed`対象)を1件ずつsha256で`plugin.BuildSource`に並べます。`go.mod`と`go.sum`も含めます。テストファイルと`docs/`は入りません。
2. モジュール外の依存は`go.sum`に`path version`と`path version/go.mod`の両方があることを確認し、件数だけを記録します(個別のbyteは束縛しません)。ローカルreplaceがリポジトリ外を指す場合は未確定にします。
3. 環境は`GOFLAGS=`、`GOWORK=off`、`GOTOOLCHAIN=local`、`CGO_ENABLED=0`、flagsは`-trimpath -buildvcs=false -ldflags=-buildid=`。Toolchainは`go`実行ファイルのdigestと`go version`をPlanのParametersとBuilderに入れます。
4. 別ディレクトリへ2回buildし、`compareArtifactSets`で再現性を判定します。

結果は`bound-reproducible-observed`、`blocked`(go build失敗)、`unconfirmed`(閉包を列挙できない等)、`not-reproducible`のいずれかです。`blocked`と`unconfirmed`は成功として扱わず、digestやResult fingerprintも出しません。出力JSONはsource閉包の件数、toolchain digest、artifact digestを持ち、「Stage収束とseed信頼は未主張」を明記します。`go`が無い環境ではSkipし、Skipは成功の根拠にしません。

負例(`real_tei_cli_build_negative_test.go`):

- 閉包外のSourceの追加、閉包内Sourceの欠落、digest改変は、Plan指紋が変わり、観測した閉包との照合で拒否される。
- `docs/`だけの変更では、Source集合・Plan指紋・Artifact digestは変わらない。
- 同じ手順を入れ子module`cmd/tei-studio`へ適用し、`go.sum`を欠いた一時コピーでは`go build`の失敗を観測してBlockedにする。rootの成功をnested moduleの根拠にしない。
- `go list`が失敗する、またはgo実行ファイルが使えない場合は`unconfirmed`にする。

環境とbuild引数:

- buildへ渡す環境は許可リスト方式です(PATH、一時・キャッシュ・GOPATH系、GOPROXY系のみ通す)。`GOEXPERIMENT`、`GOAMD64`等のGOARCH別設定、`GOENV`、`GODEBUG`、`GOFIPS140`、`GOCACHEPROG`、`GOFLAGS`は呼び出し側の値を通さず、空または固定値(`GOENV=off`)にします。
- `go env -json`の該当キーの観測値を、buildと同じ環境で取得してPlanのParameters(`goenv.*`)へ入れます。値が変わればPlan指紋が変わります。
- build引数は`realBuildFlags`の1箇所で定義し、Planの`flags`もそこから作ります。
- `TEI_REQUIRE_REAL_BUILD=1`のとき、goが無い・入れ子moduleの閉包を列挙できないといったSkipは失敗になります。設定しない場合はSkipで、Skipは成功の根拠にしません。

限界(追加): `verifyPlanSourcesMatchClosure`は同じ閉包からPlanを作るため循環的で、独立した証拠ではありません(独立性は、閉包のみの複製がbuildできて同じartifactになること、負例側の改変で見ます)。閉包digestは作業ツリーのbyteで、CRLF設定(autocrlf)に依存します。GOROOTの標準ライブラリ全体と、上記`go env`入力のうち未束縛のもの(`go env -json`が報告しないキー、`CC`等のcgo無効時に無関係なもの、OSレベルの入力)は束縛していません。

限界: toolchain同一性は`go`実行ファイルのdigestと`go version`までで、GOROOTの標準ライブラリ全体は束縛しません。Go build cacheを使うため、toolchain信頼からの独立性はありません。モジュール外の依存はgo.sumによる固定で、byteを個別に閉包へ入れていません。Stage1/Stage2の比較、seed信頼、Host署名、Owner受理は対象外で、#1119 G4は引き続きUNQUALIFIEDです。

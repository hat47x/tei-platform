# Local Build Artifact Store Reference

GitHub #1105 の最小Referenceです。

Build / Runtime Lockが固定したSHA-256 digestからexact artifact bytesを再取得するための、local content-addressed directoryだけを扱います。

production Artifact Registry、cache、Acceptance Authorityではありません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [Identity](#identity)
- [Layout](#layout)
- [Put](#put)
- [Get](#get)
- [Bounded Reference profile](#bounded-reference-profile)
- [Authority](#authority)
- [Artifact Set](#artifact-set)
- [非目標](#非目標)
- [Filesystem boundary](#filesystem-boundary)
- [Build Lock bridge](#build-lock-bridge)
- [Evidence runner](#evidence-runner)
- [選択済み取得サービスと実CASの横断試験（Issue #1570）](#選択済み取得サービスと実casの横断試験issue-1570)
- [時間差の競合の試験（Issue #1149）](#時間差の競合の試験issue-1149)
- [Build出力集合の公開と再確認（#1105・PoC補完）](#build出力集合の公開と再確認1105poc補完)
- [Registry E1-A：別ProcessのPublication P→Consumer C（局所Reference）](#registry-e1-a別processのpublication-pconsumer-c局所reference)
- [Registry E1-B：HTTP Loopback配布面→別Process Consumer C（transport-only）](#registry-e1-bhttp-loopback配布面別process-consumer-ctransport-only)

## Identity

```text
Artifact identity = exact SHA-256 digest
Locator           = store-relative content-addressed locator
```

同じbytesを異なるstoreへ置いてもdigestは同じです。store rootやabsolute Host pathをartifact identityへ含めません。

Receiptの`Locator`は`sha256/<64-lowercase-hex>`のstore-relative形式です。別Host / 別store rootへEvidenceを持ち運んでもabsolute pathを持ち込みません。

## Layout

Reference layout:

```text
<store-root>/
  sha256/
    <64 lowercase hex>
```

入力digestは現行TEIのSHA-256 validationと合わせてhex大文字小文字を受理し、store pathはlowercaseへ正規化します。

mutable tag、friendly name、latest pointerは持ちません。

## Put

`PutBytes`は:

1. input bytesからSHA-256を計算
2. 同digest pathが既にあればstored bytesを再検証
3. 無ければsame-directory tempへ書く
4. temp bytesをdigest再検証
5. hard linkでno-clobber publish
6. concurrent writerが先に同digest pathを作った場合は、そのstored bytesを再検証
7. digest一致ならidempotent success

とします。

既存content-addressed pathが壊れている場合、正しいbytesで暗黙修復しません。corruptionをEvidenceとして表面化させ、fail-closedです。

## Get

`GetBytes(expectedDigest)`はstore filenameを信用しません。

- symlink / non-regular objectをreject
- configured Reference maxBytesを超えるobjectをreject
- open前後でsame fileを確認
- bytesを読みながらSHA-256を再計算
- expected digest不一致をreject
- read後にpathが別fileへ差し替わっていないことを確認

unknown digestはnot-foundとして区別します。

## Bounded Reference profile

このReferenceは`maxBytes`をopen時に明示し、`GetBytes`の無制限allocationを避けます。

この値はartifact content identityではなく、local consumerのresource policyです。別のmaxBytesで同じstoreを開いてもdigest identityは変わりません。

productionで大きなartifactを扱う場合はstreaming materialization等の別APIを検討できます。最初のReferenceから無制限readへはしません。

## Authority

store receiptは次を明示します。

```text
store availability != artifact trust
store availability != build provenance
store availability != Acceptance Authority
store availability != Runtime Authority
locator != content identity
```

bytesをdigestどおり再取得できても、そのartifactのBuild Attestationや現在のTrustは#1104等で別に検証します。

## Artifact Set

#1102のArtifact Setを保存する場合も、このstore primitiveはmember bytesをdigestで扱うだけです。

Set manifestやRole解決は上位契約です。Artifact Set manifestだけ存在してmemberが欠ける状態を「set available」と判定する責務は、この最小Storeへ入れません。

## 非目標

- remote object storage
- OCI / package registry
- replication
- GC
- cache replacement
- rebuild-on-miss
- crash recovery / orphan temp GC
- signature / Attestation verification
- Runtime deployment selection


## Filesystem boundary

Store open時に`sha256/`directoryのfilesystem identityを保持します。

put / get時に:

- algorithm directoryがsymlinkへ変わっていない
- directory自体が別inodeへ差し替わっていない

ことを再確認します。

content-addressed filenameだけ正しくても、Store directoryを後から別場所へ差し替えてartifactを書かせる状態を受理しません。

normal concurrent putではsame-directory tempをno-clobber hard linkでpublishし、各operation終了時にtemp linkをcleanupします。crash途中のorphan temp回収は非目標のままです。

このReferenceは悪意あるfilesystem管理者に対する完全なsandboxを主張しません。Store rootはTEI build processが管理できるfilesystem領域であることを前提とし、その範囲でpath差替え・symlink・content driftをfail-closedにします。

## Build Lock bridge

current `internal/plugin.LockedBuild.ArtifactDigest`から、Store固有locatorをLockへ追加せずexact bytesを再取得できることをtestします。

```text
LockedBuild.ArtifactDigest
  -> Local Artifact Store GetBytes(expected digest)
  -> reverified exact bytes
```

Lockが保持するのはcontent identityです。Store rootやrelative LocatorはStore側のretrieval contextであり、Build Lock / Runtime Lockのlogical identityへ混ぜません。

Store missやcorruptionが起きても、Lockを別digestへ暗黙更新しません。

## Evidence runner

```bash
go run ./tools/reference-build-artifact-store
```

固定fixtureで次を実行します。

1. 一時Storeを作成
2. artifact bytesをPut
3. current BuildPlanからLockedBuildを作成
4. `LockedBuild.ArtifactDigest`だけでGet
5. Storeを再open
6. 同じLock digestから再取得
7. exact bytes一致を確認
8. JSON Evidenceをstdoutへ出力
9. 一時Storeを削除

EvidenceにはStore rootのabsolute pathを含めません。

Receipt Locatorはstore-relative `sha256/<hex>`だけです。

runner成功はStore availability / Build provenance / Acceptance / Runtime Authorityを意味しません。

## 選択済み取得サービスと実CASの横断試験（Issue #1570）

`semantic_distribution_test.go`は、既存の独立した試験を拡張し、
Composition Kernelの`Registry.InspectWiringSet`による**明示的な取得サービスの構造的候補**、
`BuildArtifactLock`の厳密な選択、実ローカルCASからのバイト再取得、
Semanticの内容照合、実Workspaceで記述した外部型参照の検証を一つにつなぐ。

`monitoring`のモデルが参照する`os.process_id`は、
利用側Sourceにインポート元パスを偽装せずに、
**明示選択した`os`データ配布物**から検査する。
配布物がCASに存在しない場合の勝手な代替選択、
バイト取得中に選択された取得サービスを取り消した場合の旧提案の再利用を拒否する。

```sh
go test -count=1 ./tools/reference-build-artifact-store
```

あくまで参照用の選択とローカルStoreとの結合試験であり、
実Builderの信頼証明、発行者署名、Trusted Publisher登録、
Host権限、案件による業務意味の受理は**未検証**。
サービスの契約・Provider IDと配布物Packageの正当な対応関係も
この試験のみでは実証しない。新たなResolverやArtifact Lockは設けない。

## 時間差の競合の試験（Issue #1149）

`readVerified`は、`Lstat`の後・`Open`の前（`after-lstat`）と、読出しの後・最後の`Lstat`の前（`before-final-lstat`）、`PutBytes`の`os.Link`の前（`before-link`）で、試験用の差込み点`testHook`を呼びます。`testHook`は本番では`nil`で、挙動は変わりません。

次の三点を試験で固定します。

- `Lstat`と`Open`の間にobjectが同じbytesの別のinodeへ入れ替わったら、`errArtifactCorrupt`で拒否する。
- 読出しの後に経路が別のinodeへ入れ替わったら、`errArtifactCorrupt`で拒否する。
- 公開の直前に同じ経路のobjectが現れても、`os.Link`は上書きせず、既存objectを保つ。破損したobjectが現れた場合も、修復せず拒否する。

入れ替えるbytesは元と同じにしてあり、digestの照合だけでは検出できないため、open時の同一性検査と読出し後の再確認を個別に確かめられます。

固定できていない範囲は次のとおりです。差込み点は上の三か所だけで、読出しの途中でbytesを書き換える競合や、`algorithm`ディレクトリの入替え時点の網羅は、既存の試験が個別に確かめる範囲にとどまります。悪意のあるfilesystem管理者への耐性は主張しません。


## Build出力集合の公開と再確認（#1105・PoC補完）

`publishExactMembers(expected, built)` は既存CASの `PutBytes` と `getMembers` を再利用する、Host/build側からStore側への **明示的な公開操作** です。新しいArtifact Resolver、Artifact Set ID、Trust権限は作りません。

1. 期待するRoleと正確なSHA-256 digest、および実際にBuildが返したRole→bytesの集合を別入力として受け取る。
2. Role欠落・余剰・重複・不正digestを拒否し、**全Role**について実bytesのdigestが期待に一致するまでCASへ一件も書かない。バイト列は公開前にPrivate Snapshotへコピーする。
3. 検査済みのRole順で、既存`PutBytes`のno-clobber・冪等CAS公開を行う。
4. 公開後、全Roleを既存`getMembers`で再取得してdigestを再検証し、全件availableだったときだけ`artifactSetPublication`を返す。返すのはRoleごとのputとgetのReceiptであり、Acceptanceや署名を含まない。

**失敗時の区別**：事前検査が失敗した場合は公開ゼロ。途中のディスク故障・既存破損などの公開失敗後には、最初の一部RoleがすでにCASへ残っていることがある。CASをロールバック可能なトランザクションとして偽装せず、**集合の公開成功結果は返さない**。後続Consumerは`getMembers`を再実行して全memberの現在の可用性を確認する。既存の不正なdigest pathは自動修復しない。

`go test ./tools/reference-build-artifact-store` は、二件の完全公開・順序非依存・冪等再公開、Role欠落・余剰・後段digest不一致の公開ゼロ、破損二件目での部分公開失敗、ゼロ長artifactの正確な取得を検証する。

**未成立**：実Builderからの`ArtifactSet`生成と権限あるPublishの経路、複数CASオブジェクトの原子的Commit、別Host間での可用性、本番署名・Build AttestationのTrust、Deployment/Runtime Acceptance、失効、GC。従来の`buildReferenceEvidence`は固定digestの合成Referenceであるため、この公開経路へ接続しただけでは実Build end-to-endの成立としません。


## Registry E1-A：別ProcessのPublication P→Consumer C（局所Reference）

追跡：[Registry #2589](https://github.com/hat47x/tei-platform/issues/2589)、[公開一式 #2604](https://github.com/hat47x/tei-platform/issues/2604)。これは**既存CASの`publishExactMembers`と`getMembers`をそのまま使うテスト**であり、第二のStore・Publisher・Resolver・Trust Authorityを追加しない。

`registry_e1_pc_test.go`は、[P0-A Registryの固定Fixture](../reference-plugin-registry/fixture.json)を使って次を確かめる。

1. 固定Release Descriptorの完全Digestと必須Role `core` / `ui` のDigestを**独立に固定**し、Publisher Pが全MemberをCASに公開して再取得する。既存のPub/Get Receiptと実Byteを使用。
2. 新しいOSプロセスのConsumer Cが同じStoreを別Handleで開き、Publisherのメモリ上のBytes・Receiptを**受け取らず**、同じ固定ReleaseからRole/Digestを別に読み取り、CASから実Byteを再取得する。
3. Publisherの成功後に必須Memberを削除／改竄した場合、Cの別Attemptを`missing`／`corrupt`として失敗にする。
4. RoleとDigestの対応をConsumer側で入れ替えても、両方のByteを取得できた事実だけで受理しない。

```sh
go test -count=1 -v ./tools/reference-build-artifact-store \
  -run '^(TestRegistryE1ConsumerSubprocess|TestRegistryE1PublisherAndConsumerDifferentProcesses)$'
```

専用CI：[`plugin-registry-e1-local-handoff.yml`](../../.github/workflows/plugin-registry-e1-local-handoff.yml)。P0-AのGo/Nodeテストと、この別Process Readbackの試験を同じGit候補版で実行する。PRの`pull_request`イベントでは**merge candidate**を測り、PR Headの直接試験と同一視しない。試験で使用するテスト鍵／Policyは本番用ではない。

**保証上限**：CはPublisherとは**別OS Process／別Read Attempt**だが、Store ReaderのGo実装は共通である。別言語Reader、別ホスト・別Storage、実GitHub Release、GitHub Repository所有者とIssuerの現在Trust、Version CAS、公開Namespace登録、Origin/Disclosure、同時更新のABA耐性、実Plugin Load／業務Effectは**未実証**。固定Releaseの署名・Attestationの妥当性は別のP0-A試験が評価し、このCAS試験単独では検証しない。過去のPublisher Receiptは現在のC取得・現在Authorityを保証しない。


## Registry E1-B：HTTP Loopback配布面→別Process Consumer C（transport-only）

既存のE1-AテストでPublicator PがLocal CASの全必須Roleを公開・実readbackした後、`registry_e1_http_test.go`では同じCASを**試験限定のループバックHTTP Handler**で提供し、別のOSプロセスCが独立したHTTP GETで固定Releaseの各Byteを取得する。**新Store/Registry APIを作らず**、既存`GetBytes`を配布側で再利用する。

- Cはテスト用`fixture.json`を再読込し、固定Release Digest・Role/Member Digestを基準に取得。PのCAS Receiptやメモリ上のByteは渡さない。
- 取得URLは`http://127.0.0.1:<port>`のみを許可。HTTP Redirectを自動追跡せず、Proxyは無効化、Timeoutと最大1 MiBのレスポンス境界を設ける。ETagやHTTP 200の自己申告だけで受理せず、**実レスポンスBodyを再ハッシュし、Roleごとの期待Byteに一致すること**を要求する。
- 局所の受理ケース7件：完全取得、公開後member欠落（404）、CAS破損によるHTTP取得不能（503）、Digest Locator R1へ別Memberを返す世代混入（Digest不一致）、外部Redirect拒否、Body上限超過拒否、Role/Digest入替拒否。
- PのPublication Receipt、Cの別Attempt、HTTPの転送事実は、それぞれ別のEvidenceである。CのHTTP取得成功は**継続的な世代固定、Origin所有権、Trust/Grant、実Runtime LoadやPublisherの秘密開示許可**を証明しない。

```sh
go test -count=1 -v ./tools/reference-build-artifact-store \
  -run '^(TestRegistryE1HTTPConsumerChild|TestRegistryE1HTTPTransportToSeparateProcess)$'
```

専用CIの[`plugin-registry-e1-local-handoff.yml`](../../.github/workflows/plugin-registry-e1-local-handoff.yml)が既存E0-S/WおよびE1-Aと同じGit候補で実行する。**同じMachineのloopbackであり、GitHub Releases・実NAS/S3・遠隔TLS・別Host／別言語Readerは試験していない。** 配布先の現在のPublisher Authority、HTTP TLS証明書、Redirect後のIdentity/Disclosure、実E2/E3は後続Gateとし、試験用Hostを製品用Serverへ昇格させない。

# 外部IdPの主体と業務主体を結ぶ Identity Link の実装境界

- **状態**：設計と限定実装（2026-12-06更新）。合成Go試験のみ。実IdP・実Directory・実DB・実Host E2Eは**NOT RUN**。
- **Owner**：#3412（認証方式Provider適合契約）、#1043（Web要求経路と複数認証方式）、#68（既存認証Compatibility）、#2386（組織・所属の標準意味契約）、#1656（行・列Scope）、#1174（Authority/Effect）、#2516（用途別開示）、#2845（監査記録の保存・保持・署名）。
- **方針**：外部IdPの主体の結び付け（旧 `identitylink`）と認可subject→Personの結び付け（旧 `personlink`）は、一つの「決定された結び付け」の部品 `internal/security/decidedbinding` へ統合した（#8532、[#7160](https://github.com/hat47x/tei-platform/issues/7160) の判断 1）。共通にするのは一意性・期限・取消しの追記・決定（`Actor`/`Basis`）の不変条件だけで、主体の種類（`SubjectKind`）と組織の範囲（Provider・Issuer）は一つの鍵へ潰さず、使い方ごとの型と表に分ける。`personresolution`・`orgperson` は人物の解決という別の責務であり、この部品に含めない（[#7760](https://github.com/hat47x/tei-platform/issues/7760)）。
- **実装**：`internal/security/decidedbinding`（`binding.go` 共通の規則、`link.go` 解決、`link_provision.go` 作成・取り消し、`link_ledger.go` 履歴、`person.go` 認可subject→Person、`postgres/` 二つの表の宣言と保存）、`internal/security/personresolution/identity.go`（Identity Link → 組織Person、§3.11）、`reference/web-composition/go-host/identity_link_adapter.go`、`reference/web-composition/go-host/person_subject_links.go`（B2Bの人物ゲート、§3.11）。
- **成果物の許可（E1の検査）**：`tools/reference-first-web-two-unit-e1/inspect_artifact_exclusion.py` の `PACKAGE_RENAMES` は `decidedbinding` ← `identitylink` を宣言する。`decidedbinding` は人物の結び付け（`person.go` の `ResolvePerson`・`ProvisionPerson`・`RevokePerson`・`SubjectFromIdentityLink`）も含むので、成果物に許される範囲は純粋な改名ではなく実質として広がる。この宣言は、人物結び付けのコードが許可される結び付けパッケージの一部であることを意図したものだと表明する（オーナーが #8532 で決めた）。宣言は表明であり証明ではない。
- **関連**：[ADR-0019](../adr/0019-authentication-capability-boundary.md)、[ADR-0044](../adr/0044-authentication-not-a-core-concern.md)、[LEGACY_AUTH_V1_DESIGN](LEGACY_AUTH_V1_DESIGN.md)、[WEB_APPLICATION_COMPOSITION_DESIGN](WEB_APPLICATION_COMPOSITION_DESIGN.md)、[ORGANIZATION_STAGED_MODELING_PLAN_2026-11](ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md) §10.13。

## 1. 何を決め、何を決めないか

外部IdPが確認した主体を、アプリケーションが既に持っている識別子へ**結び付ける**部分だけを一つの境界にした。認証そのものは実装しない（ADR-0044）。認可の判定もしない。所属・役割・Membershipを導出しない。TEIの第二のUser・Person・Tenant・Principal台帳を作らない。

決めたこと：

1. 外部の主体は `(ProviderID, Issuer, Subject)` の三つ組でだけ扱う。表示名・メール・従業員番号・部署コード・アプリ側principal IDで代用しない。
2. 結び付きは `Scope` を持つ。`business-subject` は既存の業務認可subjectへ届き、`principal-only` はアプリのprincipalで閉じる。**scopeと内容が一致しない結び付きは拒否する**。`principal-only` がsubjectを持てば、呼出側がそのsubjectを業務認可へ渡せてしまう。
3. 保存先は検索の境界であって正本ではない。三つ組の完全一致で検索し、発行者・subjectを正規化しない。返された結び付きが要求と別の三つ組なら実行エラーにする。
4. 有効な結び付きが同一三つ組に複数あれば、どれかを選ばず `ErrAmbiguousLink` として拒否する。
5. 結び付きの不在・失効・期限切れは、**区別しない一つの業務拒否**（`unknown_identity`）にする。存在の有無を未認証の要求元へ漏らさない。
6. 保存先・勘定の障害は**実行エラー**として残す。業務拒否へ丸めない。IdPの障害が「この人は勘定を持たない」に化けないようにする。
7. 時計は呼出側が渡す。渡されなければ実行エラーにする。期限判定を暗黙の現在時刻へ落とさない。期限は半開区間（`NotAfter` ちょうどは失効）。

決めないこと：`std.auth.*` の標準名、標準User schema、OIDC/SAMLの網羅的model、IdP製品の選択、Session/Cookie/CSRF、Tenantの決め方、行・列Scope、開示、Effect Fence。これらは既存Ownerのままである。

## 2. なぜ B2B と B2C を一つの型で扱うか

B2Cの利用者は組織のMembershipを持たない（[製品計画](../../plan/workstreams/PRODUCT_COMPLETION_PLAN.md) の B2C節、[#3509](https://github.com/hat47x/tei-platform/issues/3509)）。一方B2Bの従業員は、外部IdPの主体と、既存DBの業務subjectが別に存在する。

両者を別の型・別のSave先にすると、二つ目のIdentity台帳を作ることになる。代わりに**一つの `Link` 型に `Scope` を持たせ、B2Cではsubjectを空にすることを型の不変条件にした**。これで：

- B2B経路は `business-subject` の結び付きだけを業務認可へ渡す。
- B2C経路は `principal-only` の結び付きを業務認可へ渡さない。`ComposeBusinessSubjectLinks` を使わない。
- B2Cに勘定レコードを要求しない。勘定の有効性チェックはB2B構成（`ComposeBusinessSubjectLinks`）の中だけにある。

組織モデル（Person / OrgUnit / Membership / Position / Occupancy）は`reference/org-headless-workspace`のまま独立で、この結び付きから自動導出しない。GroupやManagerやDirectoryの所属をGrantへ変換しないという既存の境界を維持する。

## 3. 実装した型と、その保証

### 3.1 解決（読取り側）— `link.go`

`internal/security/decidedbinding`（Core非依存。`internal/core`も`semantic`もimportしない）：

| 型・関数 | 保証 | 保証しないこと |
| --- | --- | --- |
| `ExternalIdentity{ProviderID, Issuer, Subject}` | 三つ組の完全性（空・制御文字だけ拒否、正規化なし） | その値が本当にIdPの検証結果であること |
| `Link{...}` | scopeと内容の一致。`principal-only`はsubject空、`business-subject`はsubject必須 | 結び付きの来歴・承認・有効性の正しさ |
| `Store.FindByExternalIdentity` | 完全一致検索の境界 | 保存先の可用性・鮮度・改ざん不能性 |
| `Resolve` | 不在/失効/期限切れ→`denied`、重複→`ErrAmbiguousLink`、保存先障害→error | 結び付き作成時の一意性の強制 |
| `Resolution.Linked()` | 現在有効な結び付きが一意に決まったこと | 認可・開示・Tenantの適格 |

`reference/web-composition/go-host/identity_link_adapter.go`：

| 関数 | 保証 | 保証しないこと |
| --- | --- | --- |
| `NewResolvedSubjectLinks` | `business-subject` の結び付きだけを既存`SubjectLinkLookup`へ渡す | principalの照合（既存`NewCanonicalActionAuthorizer`が行う） |
| `ComposeBusinessSubjectLinks` | B2Bで結び付き＋勘定の現在有効性を合成する | 実DB・実IdPの鮮度、失効の即時性 |
| （不使用） | B2C | 消費者向けのRead経路そのもの。#1656/#2516のOwner |

`NewCanonicalActionAuthorizer` は既に `link.PrincipalID` と検証済みprincipalを比較している。**第二のprincipal照合を足していない**。既存Boundを再利用した。

### 3.1.1 B2Cの読み取り経路 — `consumer_route.go`

B2Cは組織のMembershipを前提にしない。B2Bの経路（`NewCanonicalActionAuthorizer`）は結び付けを業務subjectへ解決して `security.authorize` を呼ぶが、消費者には業務subjectが無い。消費者へ業務subjectを作り出すと、その人が持たない業務権限を与えることになる。そこでB2Cを**別の境界**として表す。

`ConsumerRoute.Read` が保証すること：

| 保証 | 理由 |
| --- | --- |
| `principal-only` の結び付けだけを扱う | `business-subject` の結び付けは実行エラーで拒否する。消費者経路から業務subjectへ届くことが、まさに防ぎたい混同である |
| 検証済みprincipalと結び付けのprincipalが一致する | 消費者は自分のデータだけを読む |
| 不在・失効・期限切れは区別しない一つの拒否 | 存在を漏らさない。errorにしない |
| Ownerのscopeコールバックを必須にする | 既定scopeを発明しない |

`ConsumerRoute.Read` が**しないこと**：消費者が何を読めるかは決めない。行・列Scopeは #1656、開示は #2516 のOwnerである。この境界は、実際に検証されたprincipalをOwnerへ渡すだけである。認証もしない。Membershipを作らない。

**独立Expected**（`consumer_route_test.go`）：

| ID | 入力 | 期待 |
| --- | --- | --- |
| CR-01 | `principal-only` の消費者 | linked。Ownerへ業務subjectを含まないprincipalが渡る |
| CR-02 | `business-subject` の結び付け | 実行エラー。Ownerを呼ばない |
| CR-03 | 別principalの結び付け | 実行エラー。Ownerを呼ばない |
| CR-04 | 不在・失効・`NotAfter`ちょうど・超過 | 四つとも`Linked=false`、errorでない。principalもscopeも漏れない |
| CR-05 | 保存先障害 / Ownerのscope障害 | 実行エラー。拒否にしない |
| CR-06 | ctx・store・clock・Owner scope・検証済みprincipalの欠落 | 保存先を読む前に拒否 |
| CR-07 | 同じ保存先で、B2B経路は従業員に業務subjectを返し、B2C経路は消費者を扱い従業員を拒否する | 二つの経路が同じ保存先から正反対の正しい結論を出す |

### 3.2 作成と取り消し（ユーザー管理側）— `provision.go`

結び付けを作る操作は、**誰かの決定としてのみ**存在する。`Provision` は次を要求する。

| 要求されるもの | 欠くと何が起きるか |
| --- | --- |
| `Actor`（決定した主体） | 由来の分からない結び付けは、後から取り消してよいかを判断できない |
| `Basis`（根拠。人事異動記録のID、本人確認の記録、管理者の承認など） | なぜその結び付けをしてよいかの証拠が残らない |
| `External` と `PrincipalID` と `Scope` | scopeと内容が一致しない結び付けを型の不変条件で拒否する |

さらに `Actor == PrincipalID` を拒否する。外部識別子を提示できる者が、その識別子を任意のアプリケーション主体へ自分で結び付けられないようにする。実際の本人確認・承認は呼出側の現在のAuthorityが行うが、少なくとも「自分自身の決定」を無条件に通す構成にはしない。

期限が既に過ぎた結び付けは作らない（作った瞬間から無効な記録だけが残るため）。重複は `ProvisionRefused / duplicate_current_link` として返し、黙って上書きしない。`Revoke` も同じく `Actor` と `Basis` を要求し、対象が無いことは `RevokeNotFound` として返す（冪等）。

### 3.3 履歴 — `ledger.go`

`Ledger` は作成と取り消しを追記専用で保持する参照実装である（メモリ上のみ。永続化は未実装）。

| 保証 | 試験 |
| --- | --- |
| 同じ外部識別子に現在有効な結び付けは高々一つ。確認と追記は同一排他区間 | `TestLedgerSerialisesConcurrentProvisioning`（32並列で成功はちょうど1件） |
| 取り消しは次の解決から効く | `TestLedgerRejectsASecondCurrentLinkAndRevocationTakesEffect` |
| 取り消しは外部識別子とprincipalの組を要求する。識別子だけでは別principalの結び付けを取り消せない | `TestLedgerRevocationRequiresTheMatchingPrincipal` |
| 期限切れの結び付けは新しい結び付けを妨げない。期限なしの現在有効な結び付けは妨げる | `TestLedgerServesExpiredLinksToTheResolver` |
| 履歴は取り消し後も残り、後の結び付けを追加できる | 同上（履歴2件、1件目に `RevokedBy`/`RevokedBasis` が残る） |

**実装中に見つけた二つの欠陥**（この試験で捕捉し、修正した）：履歴側の `Revoked` を返す `Link` へ写していなかったため取り消しが解決に効かなかった点、および試験側で時計を固定していたため期限切れの経路を実際には通っていなかった点。どちらも「取り消しが効く」という主張を、実装と試験が独立に支えていなかった例である。

### 3.4 永続化 — `postgres/provider.go`

`postgres.Provider` は1表 `identity_link` に結び付けを保存する。`SchemaSQL()` は配備の移行手順へ埋め込むSQLを返すだけで、**この関数は何も適用しない**（自動Migration適用はしない）。

| 保証 | 実装 | 実DBでの状態 |
| --- | --- | --- |
| 同じ外部識別子に現在有効な結び付けは高々一つ | 取り消されていない行だけを対象にする部分一意索引 ＋ `ON CONFLICT ... DO NOTHING` | **NOT RUN**（CIで実行） |
| scopeと内容の一致、および決定者・根拠の存在 | 表の `CHECK` 制約。Go側を通らない直接Writerも拒否する | **NOT RUN**（CIで実行） |
| 取り消しは外部識別子とprincipalの組を要求する | `UPDATE ... WHERE principal_id = $6 AND revoked = false`。0行なら同一外部識別子の行を引いてprincipal不一致を実行エラーにする | **PASS**（実PostgreSQL 16、CI `postgres-conformance`） |
| 取り消し後も行を残す | `revoked = true` の更新のみ。行を消さない | **PASS**（同上） |

**実PostgreSQLでの確認範囲。** CI `tei-decided-binding-postgres-ci.yml` の `postgres-conformance` が、PostgreSQL 16のサービスコンテナに対して `-race -count=3` で走り、次を確認した（2026-12-02、run 46793989960）。

| 実DB試験 | 何を確かめたか |
| --- | --- |
| `TestProviderRefusesASecondCurrentLinkAcrossTheDatabase` | 二件目の現在有効な結び付けが部分一意索引で拒否され、解決も最初の結び付けを返す |
| `TestProviderSerialisesConcurrentProvisioning` | 16並列の同時作成で、行がちょうど1件になる（索引が排他を担う） |
| `TestProviderRevocationTakesEffectAndRequiresTheMatchingPrincipal` | 取り消しが次の解決から効き、別principalを狙った取り消しは実行エラー、行は残る |
| `TestProviderSchemaRejectsInconsistentRows` | Goの型検査を通らない直接INSERT 6種をCHECK制約が拒否する |
| `TestProviderExpiredLinksDoNotBlockAndStayIndistinguishable` | 期限切れが解決では区別できない拒否になり、未取り消しの行が枠を占有する |
| `TestProviderFailsClosedWhenNotConfigured` | 未構成のProviderが書き込みも読み取りもしない |

**残る未確認**：この実DB試験は使い捨てスキーマに対する1プロセス・1Hostの実行である。複数Host間の排他、配備の移行手順への組み込み、長期運用での部分一意索引の保守（VACUUM・同時更新の競合）、実IdPとの接続は**NOT RUN**。

**期限切れの扱いを二つの保存先で一つの規則にした。** 当初は「期限切れの結び付けは新しい結び付けを妨げない」と実装したが、PostgreSQLの部分一意索引は呼出側の時計を評価できない。保存先ごとに規則が分かれると、メモリ実装とDB実装で同じ入力の結果が変わる。そこで**取り消されていない限り枠を占有する**へ統一し、枠を空けるには明示的な取り消し（記録が残る）を要求する。この変更でメモリ側の試験を一つ書き換えた（`TestLedgerServesExpiredLinksToTheResolver`）。

`recorded_at` はDBの `now()`、解決の期限判定は呼出側の時計を使う。「いつ記録したか」（配備の時計が正）と「今この瞬間に有効か」（解決の時計）は別の問いであり、同じ値として扱わない。

### 3.5 外部IdPのclaim照合 — `oidcclaim/verify.go`

`Issuer` が「検証済み」の意味を持つのは、その値が期待と照合された後だけである。`oidcclaim.Verify` は、**署名検証済みのclaim**を配備の期待値と照合する。

| 照合 | 規則 | 何を防ぐか |
| --- | --- | --- |
| `iss` | 期待発行者と完全一致。末尾`/`・既定ポート・大小文字を正規化しない | 別テナント・別発行者のトークンを同じものとして受理する |
| `sub` | 非空 | 空のsubjectで空のidentityへ結び付く |
| `aud` | `client_id` を含む | 別client向けのトークンでログインする |
| `azp` | `aud`複数のとき必須・`client_id`一致 | 複数audの取り違え |
| `exp` | 必須。`now >= exp + skew` を期限切れ（半開区間） | expの無いトークンを無期限として受理する |
| `iat` / `nbf` | `iat`必須・未来を拒否。`nbf`任意 | 未来のトークンを新規として受理する |

**拒否と実行エラーを分ける。** claimの不一致は `Rejection`（業務上の拒否）であり、`Code` はログ・監査にだけ残して利用者へ返さない。期待発行者・`client_id`・時計の欠落や負の `ClockSkew` は配備の不備であり、実行エラーとして返す。**「トークンが不正」と「この配備が照合できない」を混ぜない。**

**このパッケージは署名を検証しない。** `alg` の許可、鍵の選択、JWKSの取得・更新・失効は未実装であり、呼出側が署名検証済みのclaimだけを渡す契約である。この前提は型では強制できないため、READMEと関数コメントに明記した。

**独立Expected**（`verify_test.go`）：expect した発行者一致、正規化しない5変種、audの4負例と単一audの2受理、expのskew境界4種、iat/nbfの6種、subject欠落、配備不備4種、audのJSON形状4種、`identitylink` への受け渡し1件。

**実装中に捕捉した誤り**：期限ちょうどを期限切れと期待する試験を書いたが、30秒のskewの内側なので実装が正しく受理した。**試験側の期待が誤り**であり、実装は変えずに試験を直し、skewの境界ちょうどを別途固定した。

### 3.6 JWS署名検証 — `oidcjws/verify.go`

`oidcclaim` はclaimの意味を照合するが、署名は検証しない。`oidcjws` は「そのclaimが主張された発行者の鍵で署名されているか」だけを確かめる。二つを一つの関数にまとめないのは、署名の失敗とclaimの不一致で、利用者・運用者へ伝える意味も調べる場所も違うためである。呼出順は `Parse` → `Verify`（署名）→ `oidcclaim.Verify`（claim）。

| 規則 | 内容 | 何を防ぐか |
| --- | --- | --- |
| 受理するalg | `RS256/384/512`・`ES256/384/512`・`EdDSA` の7つだけ | `none`・`HS256`・`PS256` を拒否。alg confusion |
| algの選択 | 対応表はパッケージが持ち、呼出側から変えられない | 呼出側の設定で弱いalgを有効化する |
| `kid` | 完全一致。空`kid`の鍵を`kid`付きトークンへ適用しない | 鍵の取り違え |
| `kid`一致・`alg`不一致 | 署名を試さず `ReasonKeyAlgMismatch` で拒否 | 署名方式の取り違え |
| `crit` | 一つでもあれば拒否（どの拡張も理解しない） | 理解できない拡張を無視して意味を変える |
| ECDSAの曲線 | algと曲線の対応を検証（ES256はP-256のみ） | ハッシュ長と曲線の不整合 |
| 鍵の型 | algと型が合わなければ `ReasonKeyTypeMismatch` | 型違いを「署名不一致」に丸める |

**拒否と実行エラーを分ける。** 鍵集合が空なのは配備の不備（実行エラー）であり、トークンの拒否ではない。

**変異試験で見つけた試験の穴。** RSAの署名検証を無効化する変異（`err != nil && false`）を入れても**全試験が通った**。RSAの「署名が合わない」経路を試験していなかったためである。`TestVerifyRejectsABadRSASignature` と `TestVerifyRejectsABadECDSASignature` を足した後、同じ変異が試験で捕捉されることを確認した。**署名検証の試験は、正しい署名が通ることと壊れた署名が落ちることを対で持たなければ意味がない** — 片方だけでは、検証を丸ごと外しても緑になる。これは本スライスで最も重要な発見である。

### 3.7 一つの入口への固定 — `oidclogin/verify.go`

`oidcjws`（署名）と `oidcclaim`（claim）は別々の問いに答えるが、**呼出側が順序を誤ると意味が壊れる**。claimだけを照合して署名を飛ばすと、攻撃者が任意の `iss` / `sub` を名乗れる。`oidclogin.Verify` はその順序を一箇所に閉じ込める。

```
1. oidcjws.Parse      — 形式を読む（署名はまだ見ない）
2. oidcjws.Verify     — 署名を検証する
3. oidcclaim.Verify   — claimを期待値と照合する
```

2を飛ばして3だけを行う経路は、このパッケージには無い。

| 保証 | 内容 |
| --- | --- |
| 順序 | 呼出側は順序を選べない。署名を通っていないclaimは照合に到達しない |
| ペイロード | 署名が覆ったbyte列をclaim照合に渡す。署名後のpayload差し替えを拒否する |
| エラー分類 | `IsRejection` で認証失敗と配備の不備を分ける。`RejectionCode` はログ・監査だけに使い、利用者へ返さない |

**変異試験。** 署名検証の呼出しを無効化する変異（`err != nil && false`）を入れると、**三つの試験が独立に落ちる**：信頼されない鍵での署名、`alg=none`、payload差し替え。順序の保持を一つの試験ではなく複数の角度から支えている。

**残る結合の未確認**：この入口はまだ実HTTP経路へ接続していない。Session・Cookie・CSRFを伴う実際の要求で、この関数が呼ばれることは**NOT RUN**（#1043）。

### 3.8 実HTTP要求への接続 — `web-composition/go-host/token_session.go`

`TokenSessionVerifier` は、`oidclogin.Verify` を Host の `VerifySession` 境界へ接続する。**署名→claim の順序が、ライブラリの内部事情ではなく、実際のHTTP要求の性質になる場所**である。

要求が何を送っても、Hostが受け取る `Principal` は「設定された鍵で署名が検証でき、かつclaimが配備の期待に合った」場合にしか存在しない。この関数には、署名を通らずにclaimを読む経路が無い（`oidclogin` の契約であり、この適配はそこへ回り道を足さない）。

| 保証 | 内容 |
| --- | --- |
| ヘッダー | 一つの固定ヘッダーだけを読む。Host設定であり、ブラウザから変えられない |
| 重複ヘッダー | 二つの値があれば拒否する。先着を黙って採ると、呼出側の混乱や探りを見逃す |
| 欠落・空・空白 | すべて未認証。既定の主体へ落とさない |
| Principal | claim から作らない。呼出側の対応付けが返した値だけを使い、空なら拒否する |
| Session | 持たない。毎要求で検証し直すので、失効させる状態が無い |
| エラー | トークンを含めない（部分文字列も含めない） |

**Hostとの関係**：`TokenSessionVerifier` は Host の `Providers` 照合を置き換えない。検証済みでも、そのルートが許可しないProviderなら Host が401で拒否する（`TestTokenSessionVerifierDoesNotBypassTheHostIssuerCheck`）。

**独立Expected**（`token_session_test.go`）：正常1、誤署名1、claim不一致3、ヘッダー形状5、対応付け不能2、構成不備4、**実Hostでの縦断1**（正常トークンは202でAction到達・監査`completed`、誤署名は401でAction未実行・監査`rejected`）、Provider不一致1、Sessionキャッシュ無し1、トークン非漏洩1。

**未確認**：Cookie・CSRFは依然として合成（`VerifyCSRF` はテスト用関数）。実ブラウザ、実IdPのトークン、実Sessionストアは**NOT RUN**。#1043 のOwner。

### 3.9 B2Cの一連の経路 — `web-composition/go-host/consumer_handler.go`

`ConsumerHandler` はB2Cの読み取りを**一つのHTTPハンドラ**にする。

```
IDトークン → 検証済みPrincipal → Identity Link → Ownerのscope → 読み取り
```

順序を呼出側が入れ替えられないことが要点である。トークンはLinkを読む前に検証され、Linkはこれがprincipal-onlyの消費者かを決め、Ownerが行・列を決める。各段は部分的な主体を後段へ渡さず、要求ごと拒否する。

| 保証 | 内容 |
| --- | --- |
| 順序 | 未検証のトークンではLinkもOwnerも呼ばれない（`TestConsumerHandlerStopsAtAnUnverifiedToken` がストア読取り回数とOwner呼出回数を数える） |
| B2Bの拒否 | `business-subject` の結び付けは実行エラーで拒否し、Ownerを呼ばない。消費者経路が業務権限を配らない |
| 応答の不可視性 | 未認証も「Linkが無い」も**同じ403**。区別するとトークンが有効だと確認できてしまう。区別は監査にだけ残す |
| 構成 | `Validate()` が起動時に欠落を見つける。`OwnerScope` と `Body` を欠くハンドラは既定で動かない |
| Session | 持たない。毎要求で検証するので失効させる状態が無い（`TestConsumerHandlerReVerifiesEveryRequest`） |

**独立Expected**（`consumer_handler_test.go`）：鎖の正常1、未検証トークンでLink/Owner/Bodyが動かない1、business-subject拒否1、二種の拒否が同一statusで監査だけ異なる1、構成不備7、Owner拒否1、失効1。

**未確認**：これは `httptest` と合成のトークン・合成のOwnerによる試験である。実ブラウザ、実IdPのトークン、実DBの行・列Scope、Cookie/CSRFは**NOT RUN**（#1043 / #1656 / #2516）。

### 3.10 認可subjectと組織Personの橋 — `decidedbinding/person.go`

`decidedbinding` の Link（旧 `identitylink`）は外部IdPの主体とアプリのprincipalを結ぶ。しかし組織モデルの **Person は業務上の人物**であり、その二つは別の識別子である。**氏名・メール・従業員番号・部署コードの一致から Person を同定してはならない**（同名の別人、退職→再入社での番号再利用、複数アカウント）。

PersonLink（旧 `personlink`）は**「同じ人物だ」と誰かが決定した記録**だけを扱う。

| 識別子 | 誰が決めるか | この層での扱い |
| --- | --- | --- |
| 外部IdPの主体（`iss`+`sub`） | IdP | 扱わない（`decidedbinding` の Link） |
| アプリのprincipal | Hostの対応付け | 扱わない |
| 認可subject | 既存の認可Store | **この層の鍵** |
| 組織のPerson | 組織モデルのOwner | **この層が返す値** |

**この層が決めないこと**：所属（Membership）・役職・権限の導出、認可、認証、Personの存在確認。Person へ結び付いたことは、その人物の所属や権限を決めない。この層は Person 識別子を渡すだけで、組織モデルを読むのは別のOwnerである。

**`SubjectFromIdentityLink` は写しであって同定ではない。** `business-subject` の結び付けが返した `SubjectID` を認可subjectとして写せるだけで、`principal-only` は拒否する。**Identity Link があることは、Person が決まったことを意味しない**（`TestIdentityLinkAloneDoesNotResolveAPerson` がその分離を固定する）。

不変条件は Link と**同じ部品の二つの使い方**として共有する（`decidedbinding/binding.go` の一か所に書き、Link と PersonLink がそれを呼ぶ）：一意性（二つは `ErrAmbiguousPerson`）、不在・失効・期限切れを区別しない一つの拒否、保存先障害は実行エラー、作成・取り消しは `Actor` と `Basis` を要求、`Actor == Subject.ID` を拒否、`NotAfter` ちょうどは失効。

**独立Expected**（`link_test.go`、13件）：Person識別子だけを返す1、不在/失効/期限3種の同一拒否1、複数現行の拒否と片方失効での一意化1、別Subjectを返す保存先1、不完全入力7、保存先障害1、決定の記録1、未決定要求の拒否8、重複拒否1、取り消しの冪等1、取り消しの未決定拒否5、写しの条件1、Identity LinkだけではPersonが決まらない1。

**未確認**：永続化（PostgreSQL 1表）、組織モデルの実Dataとの照合、HRシステムからの同期、実DB・実Host経路は**NOT RUN**。#2386 のOwner。

### 3.11 B2B経路へ「組織Personの実在」を入れる — `personresolution/identity.go`・`person_subject_links.go`

**このスライスが埋めた穴。** `internal/security/personresolution` は「退職者・誤登録・削除済みの人物へ結び付いたまま所属や権限の判断へ進む」を防ぐために作られた。しかし**それ自体はHostの経路に入っていなかった**。`reference/web-composition/go-host` のB2B経路は、Identity Link → 業務subject → `security.authorize` までで止まり、人物が組織モデルに実在するかを確認していなかった。層はあったが、**穴を塞いでいなかった**。

経路は三段で、順序は呼出側が選べない。

```
外部IdPの主体 → Identity Link → 業務認可subject → 組織Personの実在 → 認可
```

| 実装 | 場所 | 保証 |
| --- | --- | --- |
| `personresolution.IdentityResolver.ResolveLink` | `internal/security/personresolution/identity.go` | Identity Link を人物まで解決する。`business-subject` だけを受け付け、`principal-only` は拒否（`no_business_subject`）として返す |
| `webcomposition.NewPersonResolvedSubjectLinks` | `reference/web-composition/go-host/person_subject_links.go` | B2Bの `SubjectLinkLookup`。人物が組織モデルに実在しなければ「見つからない」を返す |
| `webcomposition.ComposeBusinessSubjectLinksWithPerson` | 同上 | 上記を既存勘定の有効性判定と一続きにする |

**人物の実在は通行の条件であり、許可ではない。** この関数が返すのは既存の `SubjectLink`（principal と業務subject）だけで、所属・役職・権限は含まれない。権限そのものは既存の `security.authorize`（#1174）が決める。**Membership をこの結び付きから導出しない**という §1 の決めないことを、型と戻り値で保っている。

**B2Cを巻き込まない。** `principal-only` の結び付けは業務subjectを持たないので、人物の保存先もディレクトリも**読まれない**（保存先への到達は呼び出し回数で観測する）。消費者は組織のMembershipを持たず、組織Personを求める対象が居ない。B2Cの読み取り経路（`ConsumerRoute`・`ConsumerHandler`、§3.1.1・§3.9）はこの変更を受けていない。

**拒否と実行エラーを分ける。** 人物の結び付けが無い・失効・期限切れ、および人物が組織モデルに実在しないことは、すべて「見つからない」という一つの拒否になる。保存先やディレクトリの障害は実行エラーとして残る。「この人は組織に居ない」という結論を、障害のために出してはいない。

**独立Expected**（`internal/security/personresolution/identity_test.go`）：

| ID | 入力 | 期待 |
| --- | --- | --- |
| IR-01 | `business-subject` の結び付き + 人物の結び付け + 組織に実在 | `resolved`。人物識別子が返る。人物の保存先1回・ディレクトリ1回 |
| IR-02 | `principal-only` の結び付き | `denied` / `no_business_subject`。**人物の保存先もディレクトリも読まない**（0回・0回） |
| IR-03 | 人物の結び付けが無い | `denied` / `unknown_subject`。ディレクトリは読まない |
| IR-04 | 人物の結び付けはあるが組織に無い | `denied` / `person_not_in_organization` |
| IR-05 | 人物の保存先の障害 | 実行エラー。拒否にしない。元の障害を包む |
| IR-05b | ディレクトリの障害 | 実行エラー。拒否にしない。元の障害を包む |
| IR-06 | 業務subjectと名乗りながらsubjectを持たない結び付き | 実行エラー（記録の不整合）。拒否にしない |
| IR-07 | 保存先・ディレクトリ・時計の欠落 | 実行エラー。要求を処理する前に現れる |
| IR-08 | context が無い | 実行エラー。保存先を読む前に現れる |

**独立Expected**（`reference/web-composition/go-host/person_subject_links_test.go`）：

| ID | 入力 | 期待 |
| --- | --- | --- |
| PS-01 | 従業員・人物が組織に実在 | `found`。`SubjectLink{principal, 業務subject}` がそのまま返る |
| PS-02 | 人物の結び付けが無い | `found=false`。errorでない。人物の保存先は読んだ（1回） |
| PS-03 | 人物が組織モデルに実在しない（退職・誤登録） | `found=false`。errorでない |
| PS-04 | B2Cの消費者（`principal-only`） | `found=false`。**人物の保存先もディレクトリも読まない**（0回・0回） |
| PS-05 | 結び付きが無い | `found=false`。errorでない |
| PS-06 | ディレクトリの障害 | 実行エラー。link を作らない。元の障害を包む |
| PS-07 | 保存先・人物の保存先・ディレクトリ・時計の欠落 | 構成時に拒否。要求を処理しない |
| PS-08 | 人物が居ないが勘定は有効 | `found=false`。人物のゲートが勘定の有効性より前に効く |
| PS-09 | 人物が実在し勘定も有効 | `found=true`。既存の業務subjectへ届く |
| PS-10 | 消費者・この合成でも | `found=false`。人物の保存先へ到達しない |

**変異試験。** 実装を変異させて、試験が実際に落下することを確認した（設計の §3.6 と同じ手順）。

| 変異 | 結果 |
| --- | --- |
| Hostが人物のゲートを捨てる | **CAUGHT**（PS-02・PS-03・PS-04・PS-08・PS-10 が落下） |
| `principal-only` を実行エラーにする | **CAUGHT**（IR-02 が落下） |
| 組織ディレクトリを一切読まない | **CAUGHT**（IR-01・IR-04・IR-05b と既存の personresolution 試験が落下） |
| 「人物が居ない」を実行エラーにする | **CAUGHT**（PS-02・PS-03・PS-04・PS-08・PS-10 が落下） |
| 人物の保存先を読まない | **CAUGHT**（IR-01・IR-03・IR-04・IR-05 と既存の personresolution 試験が落下） |

**未確認（NOT RUN / NOT ACCEPTED）。** このスライスの試験は**すべて合成**である。

- **実Directory（実PostgreSQL・実組織Data）からの人物集合の供給は NOT ACCEPTED。** `orgperson.Directory` の実装は `orgperson.World` で、`PersonValues`（人物識別子の集合）を**呼び出し側が外から渡す**。その供給口を作るコードは**リポジトリに存在しない**。つまり人物の実在確認は、実データと結ばせて初めて意味を持つ。
- **`reference/org-headless-workspace` は Membership だけ永続化する**（`databases/org-store/persistence/membership.tei`）。Person の行は保存されないので、このワークスペースだけを実Dataの供給元にしても人物の集合は得られない。**Person の永続化は #2386 のOwner**であり、このスライスはそれを決めない。
- **実IdP・実Host（`net/http`）・実Session・実Cookie/CSRF を伴うE2Eは NOT RUN**（#1043）。IDトークンの検証は `oidclogin`（§3.7）までで、この人物ゲートはHostの合成試験で確かめただけである。
- **複数Host・複数プロセス間の挙動は NOT RUN。** 人物の保存先には `decidedbinding/postgres` の `person_link` 表があるが、この経路での実DB試験は走らせていない。
- **Ownerの意味受理は NOT ACCEPTED。** 「人物が組織モデルに居ないなら、認可へ進まない」のはこの設計が主張する意味である。業務として受け入れるかは #2386 と #1174 のOwnerが判断する。本スライスはその判断を代行しない。

### 3.12 以降の追加スライス（2026-12-05〜08、別PR）

本設計の境界の上に、次のスライスを足した。**すべてmainに統合済みである。**

| スライス | 場所 | PR | 状態 | 要旨 |
| --- | --- | --- | --- | --- |
| 実token方式のCSRF境界 | `reference/web-composition/go-host/csrf.go` | [#7247](https://github.com/hat47x/tei-platform/pull/7247) | **main統合済み** | 署名付きダブルサブミット。tokenのHMACだけをHttpOnly cookieに格納し、tokenは検証済みprincipalに結び付ける。§6 item 4 の達成（機構部分） |
| Same-Origin検査 | `reference/web-composition/go-host/sameorigin.go` | [#7420](https://github.com/hat47x/tei-platform/pull/7420) | **main統合済み** | CSRF tokenと別の防御層。Originによるsame-origin検査。Refererは検査しない |
| 委任の作成時不変条件・失効 | `tools/reference-order-assist-provider-offline/approval.go` | [#7373](https://github.com/hat47x/tei-platform/pull/7373) | **main統合済み** | 増幅禁止・自己委任禁止・連鎖禁止・取り消し来歴（DG-01〜06、実PostgreSQL） |
| 自己承認（利益相反）の拒否 | 同上 | [#7373](https://github.com/hat47x/tei-platform/pull/7373) | **main統合済み** | `approval_case.applicant` を記録し、申請者自身の判断を拒否（DG-07、実PostgreSQL） |
| 委任期間の閉区間固定 | 同上 | [#7373](https://github.com/hat47x/tei-platform/pull/7373) | **main統合済み** | 四つの境界日付（前日・初日・末日・翌日）で閉区間であることを実DBで固定（DG-08） |
| 委任の金額上限 | 同上 | [#7465](https://github.com/hat47x/tei-platform/pull/7465)（closed。内容は[#7537](https://github.com/hat47x/tei-platform/pull/7537)として統合） | **main統合済み** | `amount_cap_minor`。上限ちょうどは受理（閉区間）。承認だけに効く（DG-09、実PostgreSQL） |
| 委任の対象Case限定 | 同上 | [#7504](https://github.com/hat47x/tei-platform/pull/7504)・[#7537](https://github.com/hat47x/tei-platform/pull/7537) | **main統合済み** | `case_scope`。限定された委任は対象Caseでしか判断できない。対象外で役割持ちは判断できる（DG-10、実PostgreSQL） |
| 組織Personの供給口 | `internal/security/orgperson/postgres/directory.go` | [#7478](https://github.com/hat47x/tei-platform/pull/7478) | **main統合済み** | §3.11 の NOT ACCEPTED（供給口が無い）を埋める。配備が固定した表・列から人物識別子を読む。**所属・役職・権限は導出しない**（#2386のOwner境界） |
| B2Cの行Scope機構と所有者読み | `reference/web-composition/go-host/consumer_own_row.go`・`internal/security/consumerownrow/postgres/owner_table.go` | [#7554](https://github.com/hat47x/tei-platform/pull/7554) | **main統合済み** | 検証済みprincipalと、resource行が記録する所有者を比べる機構。機構であってpolicyではない。列は決めない |
| B2Cの四段ハンドラ | `reference/web-composition/go-host/consumer_own_row_handler.go` | [#7613](https://github.com/hat47x/tei-platform/pull/7613) | **main統合済み** | token検証 → Identity Link → 行Scope判定 → 開示。順序は呼出側が選べない。他人の行・所有者未記録の行は結び付き無しと同じ403 |
| B2Cの配備参照 | `tools/reference-consumer-own-row-deployment` | [#7649](https://github.com/hat47x/tei-platform/pull/7649) | **main統合済み** | 四段を実PostgreSQLの保存先で組み立て、実token（Ed25519のIDトークン）で一往復する起動試験（DEP-01、実PostgreSQL） |
| 実DB試験のCI workflow | `.github/workflows/tei-auth-security-postgres-ci.yml` | [#7697](https://github.com/hat47x/tei-platform/pull/7697)・[#7737](https://github.com/hat47x/tei-platform/pull/7737)・[#7750](https://github.com/hat47x/tei-platform/pull/7750)・[#7871](https://github.com/hat47x/tei-platform/pull/7871)・[#7925](https://github.com/hat47x/tei-platform/pull/7925) | **main統合済み** | 供給口6試験・委譲19試験（SoD・Tenant軸込み）・配備一往復1試験を、DSN空の拒否・名前でPASS行要求・SKIP/FAIL検出つきで走らせる。SKIPは証拠ではない。PR時＋週次（月曜04:00 UTC）で繰り返す |
| B2Cの列Scope機構 | `reference/web-composition/go-host/consumer_column_scope.go` | [#7789](https://github.com/hat47x/tei-platform/pull/7789) | **main統合済み** | Ownerが報告した列の答えをそのまま写す機構。機構であってpolicyではない。絞り込み・並べ替え・重複除去をしない。行機構と合成し、読める行に対してだけ実行する（CX-01〜08） |
| 列の判断の読み経路 | `internal/security/consumerownrow/postgres/column_table.go` | [#7806](https://github.com/hat47x/tei-platform/pull/7806) | **main統合済み** | 配備が固定した表から、principalとresourceの組を鍵に列の判断を一枚のSELECTで読む。読めた順序のまま、重複を除かずに返す（CT-01〜08、実PostgreSQL） |
| 配備参照への列Scope接続 | `tools/reference-consumer-own-row-deployment` | [#7837](https://github.com/hat47x/tei-platform/pull/7837)・[#7862](https://github.com/hat47x/tei-platform/pull/7862) | **main統合済み** | configの `columnRow`（任意）から列の表を組み立て、Bodyが読める行に対してOwnerの列を開示する。DEP-02（列の表ありの一往復、実PostgreSQL） |
| 委任のTenant軸の限定 | `tools/reference-order-assist-provider-offline/schema.go`・`approval.go` | [#7905](https://github.com/hat47x/tei-platform/pull/7905) | **main統合済み** | principal・case・delegationにTenant欄。`tenant_scope` で絞られた委任は、そのTenantの案件でしか判断できない。誰が頼んでも出ない（DG-12〜12c、実PostgreSQL）。fixtureはidを記録するだけで、Tenantの意味は付与しない（TEI Core単一台帳） |
| B2CのProvider読み機構 | `reference/web-composition/go-host/consumer_provider_read.go` | [#7951](https://github.com/hat47x/tei-platform/pull/7951) | **main統合済み** | 行機構が名指した一つの行だけを、配備が固定した読み経路で読む。**合成順序は固定** — 読みは行決定の後にだけ走り、「読んでから絞る」順序はこの型を通じて選べない（PR-01〜07） |
| 資源本体の読み経路 | `internal/security/consumerownrow/postgres/read_table.go` | [#7951](https://github.com/hat47x/tei-platform/pull/7951) | **main統合済み** | 配備が固定した表から、resource識別子を鍵に本体列を一枚のSELECTで読む。読めたまま返す（整形される型ではPostgreSQLの正規化もProviderの答えである）（RT-01〜04、実PostgreSQL） |
| 配備参照へのProvider読み接続 | `tools/reference-consumer-own-row-deployment` | [#7951](https://github.com/hat47x/tei-platform/pull/7951) | **main統合済み** | configの `providerRead`（任意）から本体表を組み立て、Bodyが読める行に対してProviderの答えを開示する。DEP-03（本体表ありの一往復、実PostgreSQL） |

**実PostgreSQL検証の共通事項。** 委任スライス（DG-01〜12）、供給口（OP-01〜05）、所有者の読み経路（CO-01〜07）、消費者の四段（COW-01〜07）、列の読み経路（CT-01〜08）、本体の読み経路（RT-01〜04）、配備一往復（DEP-01〜03）は、Docker `postgres:16-alpine` の使い捨てDBで走らせた。**SKIPは証拠ではない**ため、`TEI_OAPO_ADMIN_DSN`・`TEI_ORGPERSON_PG_DSN`・`TEI_CONSUMER_OWN_ROW_PG_DSN`・`TEI_CONSUMER_COLUMN_PG_DSN`・`TEI_CONSUMER_READ_PG_DSN` を設定した上での実行である。

**残る共通の限界。**

- **CI workflowの三つのjobは、PR実行（[#7789](https://github.com/hat47x/tei-platform/pull/7789) の10/10）で最初の全緑を確認済み。** 週次（月曜04:00 UTC）の実行は [#7871](https://github.com/hat47x/tei-platform/pull/7871) で追加し、初回の緑は次の月曜に確認する。
- **委任のTenant軸の機構は実装済み。Tenantの意味（どのUserがどのTenantに属するか）は #2020/#2386 のOwner。** このfixtureはidを記録するだけで、TEI Coreの単一台帳を複製しない。委任のTenant絞りの運用（Grant UI・監査表示）は未実装。
- **SAML Assertion検証は未実装**（#3412）。実IdP接続を要するP2段階であり、合成のみの中途半端な実装はしない。
- **Personの永続化は未実装**（#2386のOwner）。供給口が読む対象として現実に成立するのは、Personの行を保存する配備か、人事Dataの表である。
- **列Scopeの機構と読み経路は実装済み。列の判断の正本（どの列を開示可能にするかのschema設計）は #1656 のOwner。** 行Scope機構の `Columns` は引き続きnil（CRS-07で固定）であり、列の判断は合成された `ConsumerColumnScope` が答える。
- **開示（#2516）は未実装。** B2CのBody が何を見せるかはOwnerのままである。配備参照はOwnerの列の判断とProviderの答えをJSONへ写すだけで、整形しない。Provider読み機構は「決定が先、読みが後」の順序を固定するが、読んだ答えをどう見せるかはOwnerのままである。
- **Ownerの意味受理は NOT ACCEPTED。** 委任の金額上限・対象Case限定・職務分掌の排他・Tenant軸・供給口・行・列Scope機構・四段ハンドラの採否は、各Ownerが判断する。

### 3.13 開示の設計案（#2516、Owner判断のための材料・未実装）

B2Cの読み経路の機構（行Scope → Provider読み → 列Scope）が揃った。残る開示（#2516のOwner）の判断を、機構が既に固定した制約と合わせて整理する。**この節は設計案であり、実装はOwnerが採否するまで行わない。**

機構が既に固定した制約:

1. **順序の固定。** 読みは行決定の後にだけ走る（PR-07）。開示の整形が読んだ答えに手を入れても、読み鍵を消費者の入力から作る経路は戻せない。
2. **答えはそのまま運ばれる。** `ReadNamedRow` と `PayloadOf` は整形しない。開示が整形するなら、それはBody（Ownerの段）が行う。
3. **列の判断はOwnerの答えの写しである。** 開示が列を足すことは、Ownerの判断の書き換えである。

開示の設計としてOwnerが決めること（案）:

| 決定 | 案 | 根拠 |
| --- | --- | --- |
| 見せる形 | Providerの答えをそのまま見せるか、列の判断で絞った上で見せるか。後者なら、本体と列の判断の対応（本体の中のどの欄が列名に対応するか）を配備が宣言する必要がある | 列の判断は「読める列」の名前を運ぶ。本体がJSONなら対応は名前の一致で書けるが、本体が行構造なら対応表が要る |
| 答えなしの形 | Providerに行が無い場合、Bodyは`payload`欄を省く（現行）か、明示的な`"found":false`を見せるか | 答えなしはprincipalについての証拠でない（PR-03b）。見せる形もその区別を壊してはならない |
| 監査との接続 | 開示した内容を監査へ残すか。残すなら何を残すか（列名だけか、本体のdigestか） | 監査はtokenを持たない（既存の契約）。開示の記録は「何が見せられたか」を後からたどれる形でなければならない |
| 差し戻しと再読み | 列の判断が変わった後、同じ行を再読みしたとき、開示は新しい判断に従うか | 列の判断は読みのたびに読まれる（CTの契約）。開示が答えをキャッシュすると、判断の変更が反映されない |

これらは実装可能な最小機構と、その上でOwnerが決める判断の分類である。機構の追加（例: 本体と列名の対応表を読む経路）は、Ownerが案を採った後に最小スライスとして足す。

## 4. 独立Expected（このPRで実行したもの）

`go test ./internal/security/decidedbinding/ ./reference/web-composition/go-host/` で通る、実装から独立した期待：

| ID | 入力 | 期待 |
| --- | --- | --- |
| IL-01 | B2Bの`business-subject`結び付き | principal と既存業務subjectがそのまま返る |
| IL-02 | B2Cの`principal-only`結び付き | 業務subjectを得ない（`found=false`） |
| IL-03 | 結び付きなし・失効・`NotAfter`ちょうど・`NotAfter`超過 | 四つとも同一の`denied/unknown_identity`。errorでない |
| IL-04 | `NotAfter`直前 / ちょうど | 直前はlinked、ちょうどはdenied |
| IL-05 | 有効な結び付き2件 / 1件失効 | 2件は`ErrAmbiguousLink`、1件は一意に解決 |
| IL-06 | 保存先が別issuerの結び付きを返す | 実行エラー。別主体へ解決しない |
| IL-07 | `principal-only`がsubjectを持つ / `business-subject`がsubject空 / scopeなし / principalなし | 四つとも解決しない |
| IL-08 | provider/issuer/subject空・空白だけ・改行入り、storeなし、clockなし、ctx nil | 保存先を読む前に拒否 |
| IL-09 | 保存先障害、勘定障害 | 実行エラー。`denied`にしない。勘定Storeは読まない |
| IL-10 | issuer末尾`/`、subject大小文字違い、issuer大文字化 | 元の三つ組に解決しない（正規化しない） |
| IL-11 | B2Bで無効化・期限前・期限ちょうど・ロック中・勘定なし | すべて`found=false`、errorでない |
| IL-12 | 依存（store/clock/accounts）の欠落 | 構成時に拒否 |
| IL-13 | actor空・空白・改行、basis空、本人が自分の結び付けを作る、不完全な外部識別子、scopeと内容の不一致、期限切れの作成 | 保存先を書く前に拒否 |
| IL-14 | 同じ外部識別子への二件目の作成（同一内容の再送・別principal） | `refused/duplicate_current_link`。errorでない。現在の結び付けは変わらない |
| IL-15 | 32並列の同時作成 | 成功はちょうど1件、他は重複拒否 |
| IL-16 | 取り消し後の解決 | `denied/unknown_identity`。errorでない |
| IL-17 | 別principalを指定した取り消し | 実行エラー。現在の結び付けは変わらない |
| IL-18 | 取り消されていない期限切れの結び付けがある状態での新規作成 | `refused/duplicate_current_link`（枠を占有する）。取り消せば作成できる |
| IL-19 | 取り消しの再送、対象なし | `not-found`。errorでない |
| IL-20 | 保存先の障害（作成・取り消し・解決） | 実行エラー。`refused`/`not-found`/`denied`にしない |
| IL-21 | 実PostgreSQLで、二件目の現在有効な作成・16並列の作成・取り消し・直接INSERT 6種・期限切れ・未構成 | `postgres-conformance` が全てPASS（run 46793989960） |

## 5. 未確認・未実装（NOT RUN / NOT ACCEPTED）

- **JWKSの取得・更新・失効伝播**、Discovery、Authorization Code + PKCE、state/nonce、redirect URI。署名検証は`oidcjws`（§3.6）で実装したが、**鍵集合は配備が与える**。JWKSから自動取得しない。**実IdPは未接続**。
- **鍵が現在Trustされているかの判断**。`oidcjws` は署名が正しいことだけを言い、鍵の採用可否は呼出側のPolicyが決める。鍵の失効・更新の猶予は [#5840](https://github.com/hat47x/tei-platform/issues/5840) のOwner。
- SAML Assertionの署名・Audience・Recipient・InResponseTo・Replay検証。**未実装**。
- 実Directory（AD/LDAP/Graph/SCIM/HR）からの結び付け同期、同期遅延の上限、削除の伝播。**未実装**（[#5875](https://github.com/hat47x/tei-platform/issues/5875)）。
- 結び付けの**永続化**。`postgres.Provider`（1表＋部分一意索引＋CHECK制約）を追加し、**実PostgreSQL 16のCIで6件PASSした**（§3.4）。ただし単一プロセス・使い捨てスキーマ・1Hostの実行であり、複数Host間の排他、配備の移行手順への組み込み、長期運用での索引保守は**NOT RUN**。
- 複数プロセス・複数Host間の排他。`Ledger` の `sync.Mutex` は一プロセス内の排他に限る。PostgreSQL実装では部分一意索引が同じ役割を担うが、**複数Host同時実行では未確認**。
- 監査記録の保存期間・改ざん不能性・署名。**未実装**（[#2845](https://github.com/hat47x/tei-platform/issues/2845)のOwner）。
- 結び付けをしてよいかのAuthorityの判断（誰がIdPの主体を他人の業務subjectへ結び付けてよいか）。この層は`Actor`と`Basis`を要求するだけで、その値の真正性を検証しない。**呼出側の現在の権限が決める**。
- 実Host（`net/http`）から実Session・実CSRF・実Cookieを伴うE2E。**NOT RUN**。
- B2Cの消費者Read経路（[#1656](https://github.com/hat47x/tei-platform/issues/1656)行・列Scope、[#2516](https://github.com/hat47x/tei-platform/issues/2516)開示）。`ConsumerRoute`（§3.1.1）は**消費者のprincipal-only経路を分離し、業務subjectを渡さないこと**を合成試験で固定した。ただし**消費者が何を読めるかは決めていない**。行・列Scopeと開示はOwnerのままであり、実DB・実HTTP・実ブラウザでの消費者Readは**NOT RUN**。
- 資格情報の期限・鍵更新・再認証（[#5840](https://github.com/hat47x/tei-platform/issues/5840)）。**未実装**。
- 委任・再委任の深さと連鎖失効（[#5875](https://github.com/hat47x/tei-platform/issues/5875)）。**未実装**。
- Tenantの決定。この境界はTenantを知らない。TenantはHostが検証済み資格情報から決め、要求本文から決めないという既存方針（[SUI ADR-0063](SUI_MIGRATION_EXTENSION_AND_SPLIT_DESIGN_2026-10.md) D8）のままである。
- **組織Personの実在確認の供給口**（§3.11）。`personresolution` と Host の人物ゲートは実装済みで、合成試験と変異試験で確かめた（**試験だけ**）。しかし `orgperson.Directory` に渡す人物集合を**実Dataから得る経路は未実装**であり、呼び出し側が外から渡す `orgperson.World.PersonValues` しか無い。実Directoryの障害と業務拒否の区別も、合成の-directory でしか確かめていない。**実DB・実Directory は NOT RUN**。
- **Person の永続化**。`reference/org-headless-workspace` は Membership だけを永続化する。人物の集合を実Dataとして持つには Person の永続化か、別の人物供給源が必要である。**未実装**（#2386 のOwner）。
- **この人物ゲートの実Host経路**。`NewPersonResolvedSubjectLinks` を `NewCanonicalActionAuthorizer` へ実際に接続した配備は**未構成**である。§3.11の試験は Host の合成関数だけを確かめる。実Session・実Cookie/CSRF・実IdP のトークンを伴うE2Eは**NOT RUN**（#1043）。

## 6. 次の最小差分

1. **B2B**: `Ledger` をPostgreSQL 1表へ写す。三つ組の一意制約（`revoked = false` の部分一意索引）、`revoked`/`not_after`、作成・取り消しの単一トランザクション。解決のTestは既にあるので、保存先のConformanceだけを足す。
2. **B2C**: `ConsumerRoute.Read` は `ConsumerHandler` で実HTTP経路へ接続した（§3.9）。次は Owner の scope を実DBの行・列Scope（[#1656](https://github.com/hat47x/tei-platform/issues/1656)）へ繋ぎ、合成のOwnerを実ProviderのReadへ置き換える。**まだ未接続**。
3. **外部IdP**: 実IdP（またはローカルOSS IdP）で #3412 AP-03 の負例を確認する。JWKSの取得と鍵更新は `oidcjws` の鍵集合を差し替える形で接続する。ここで初めて `Issuer` が「実際に検証された」意味を持つ。
4. **Cookie/CSRF**: `VerifyCSRF` を実トークン方式へ置き換える。現在は合成関数。#1043。
5. **組織連携**: `personlink`（§3.10）で認可subject→Personの橋を置いた。次は (a) 永続化は `decidedbinding/postgres` の `person_link` 表で足した、(b) 解決した `person_id` を `reference/org-headless-workspace` の実Dataと照合して実在を確かめる、(c) 人事の所属をこの結び付きから導出しないことを実Source 1件で固定する。所属は Person の先にある既存認可の判断であり、どちらのlink層も所属を持たない。**まだ未接続**。
   - **(b) は §3.11 で半分進んだ。** B2BのHost経路に「組織Personの実在」を入れる合成（`NewPersonResolvedSubjectLinks`）と、`Identity Link → 人物` の解決（`personresolution.IdentityResolver`）を追加し、合成試験と変異試験で確かめた（**試験だけ**）。**残りは供給口である。** `orgperson.Directory` に渡す人物集合を実Dataから得る経路が無い。`reference/org-headless-workspace` は Membership だけを永続化するので、そのままでは人物の集合が得られる所が無い。Person の永続化（#2386 のOwner）か、既存Directory（AD/LDAP/Graph/SCIM/HR）からの人物供給（§5、#5875）のどちらを採るかはOwnerの判断であり、この設計では決めない。**どちらの選択でも、このスライスの差分（人物のゲートをHostへ入れること）は変わらない。**
   - **(c) は型と戻り値で部分的に固定した。** `personresolution.Result` は人物識別子だけを運び、所属・役職・権限の項目を持たない。`NewPersonResolvedSubjectLinks` も `SubjectLink`（principal と業務subject）だけを返す。**実Source 1件による固定は NOT RUN**。

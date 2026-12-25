# install-or-enable の旧設計案（historical proposal、2026-12-09）

> **現行契約ではありません。** #7155 PR2では`plugin-plan`から`install`とIncoming/trustを除き、パッケージ適格性の問いを`plugin-package-adoption`へ集約します。`enable`はplan語彙に残りますが、既選択対象は理由なしのno-opです。Plan/CLI schemaはそれぞれv1へ上げ、previewの適用・Source編集・Lock発行はこの文書の範囲外です。

Issue: [#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)

## 1. 天井の正体

各読み取り専用入口は `notEstablished[]` に **`install-or-enable`** を列挙する。何が確立されていないのかを実装から読むと、二つの欠落に分解できる。

- **`plugin-package-adoption`** は「このパッケージはこの環境で使えるか」を答えるが、**導入した後に何が変わるか（Lock・選択・他のプラグイン）は答えない**
- **`plugin-plan`** は管理の計画（disable・remove・delete-data・convert-data・update）を返すが、**閉じた動作集合に install と enable が無い**。さらに plan入力（`PluginPlanInput`）は Workspace の `Plugins` だけを受け付け、**Workspace外のSB-1パッケージバイト列を受け付けない**

つまり、**外部から入ってくるパッケージを環境に入れる計画**と、**無効化されたプラグインを戻す計画**が、いずれも読み取り専用の語彙として存在しない。

## 2. install と update の違い（同じ計画語彙に足す二つの動作）

- **update** は既に環境が選んでいるプラグインの版を移す。現状の閉包と対象の閉包の**差分**（`PlanUpdateDiff`）を返す。前提: プラグインはカタログにいる
- **install** は環境がまだ選んでいないパッケージを環境に**加える**。前提: パッケージはWorkspace外から来る（SB-1バイト列）

同じ語彙に入れる理由: 両方とも「環境の選択とLockをどう変えるか」の計画であり、呼び手が判断する材料は同じ種類である（解決済み集合・追加・競合・理由・再起動要否）。**入口を別にすると、同じ問いに二つの語彙が生まれる。**

- **enable** は disable の逆。disable が選択から外すことなら、enable は外れているプラグインを選択に**戻す**こと。カタログにいることが前提なので、入力は update と同じ形でよい

## 3. 入力の形（パッケージバイト列を受け付ける）

install の計画には、導入対象のパッケージが必要である。`PluginPlanInput` に:

- `Incoming *plugin.PackageVerification` — 検証済みのSB-1パッケージ。**検証を通らなかったパッケージのinstall計画は作らない**（adoptionと同じ規則）

これで plan が初めて Workspace外のバイト列を受け取るが、**読み取り専用であることには影響しない**。バイト列を読むのは他の入口（verify・adoption・candidate-set）が既にやっていることで、計画は何も書かない。

## 4. install 計画が返すこと

`Plan` の既存の欄を再利用する。**新しい欄は作らない**。

- `Action: "install"`、`Requested.Plugin` にパッケージのID
- `Additional` — 解決に新しく加わるプラグイン（対象自身＋能力要求の答え）
- `Unresolved`・`Cycles`・`Conflicts` — 既存のResolverの語彙そのまま
- `Snapshot.DeclarationFingerprint` — パッケージの定義指紋（updateの差分と同じ粒度）
- `ConfirmationRequired` — 常に true。**適用は別の資格ある操作**（#2550/#2553）であり、計画は自分を適用しない

## 5. enable 計画が返すこと

- `Action: "enable"`、対象はカタログにいるが選択されていないプラグイン
- `Additional` — 選択に戻ることで解決に加わるもの（対象＋その依存）
- **disable 計画が `OptionalFeaturesLost` を返すのと同じ規則で、enable は `OptionalFeaturesGained` を返す**。失うものと得るものは別の欄である——同じ欄に混ぜると、呼び手は「どちら向きの変化か」を読めなくなる

## 6. 確立すること・残すこと

この設計で確立する:

- install・enable が **plan語彙の閉じた動作集合に入る**こと（`tei commands` が同じ集合を広告する）
- install が Workspace外の検証済みパッケージを入力として受け取ること
- 計画は読み取り専用であり、**適用しない**こと（既存の確認Requiredの規則を保つ）

この設計でも残す（`notEstablished[]` に残り続けるもの）:

- **適用の実行**そのもの——計画を環境に適用する操作は #2550/#2553 の資格ある入口であり、この設計は触れない
- **実行時の起動・稼働**——enable は「選択に戻す」までであり、プロセスを始動しない
- **Publisher署名の要求**——install計画が署名を要求するかは別の判断（publisher-signature の鍵束縛と組にして決める）

## 7. 試験で観測すること

- install計画が、検証済みパッケージの追加で解決に何が加わるかを `Additional` に返すこと（実materializeのバイト列＋実Resolver）
- 検証を通らないパッケージのinstall計画が作られないこと
- enable計画が、選択に戻ることで得る能力を `OptionalFeaturesGained` に返すこと（任意依存の実測と同じ手で）
- `tei commands` が広告する動作集合に install・enable が現れること
- いずれの計画も `ConfirmationRequired: true` を返し、**計画が自分を適用しないこと**（既存の規則を保持する観測）

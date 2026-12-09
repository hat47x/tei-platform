# 非機能要件からのインフラ構成（参照例）

固定した非機能要件シートから構成案と構成図・生成物を作り、既存資産を読み戻す参照例です。実装は[`tools/reference-infrastructure-composition/`](../../tools/reference-infrastructure-composition/README.md)にあります。**この例は製品の配備手順ではなく、何が決まり何が決まらないかを手元で確かめるためのものです。**

## 前提

- Goだけで動きます。クラウドの資格情報・Terraform・CDKは要りません。
- 構成案・生成物・取り込み結果は、**配備の成立・実行権限・受理済みの意味ではありません。**

## 手順

```bash
# 1. 非機能要件シートを構成案にする
go run ./tools/reference-infrastructure-composition plan \
  -sheet examples/infrastructure-composition/sheets/order-entry.sheet.json \
  -out /tmp/infra-plan.json

# 2. 同じ構成案を、Mermaid・DOT・ASCII・SVGで描く
go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/infra-plan.json -format mermaid -out /tmp/infra-plan.mmd
go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/infra-plan.json -format dot -out /tmp/infra-plan.dot
go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/infra-plan.json -format ascii -out /tmp/infra-plan.txt
go run ./tools/reference-infrastructure-composition diagram \
  -plan /tmp/infra-plan.json -format svg -out /tmp/infra-plan.svg

# 3. 同じ構成案から、対象と生成器を明示して生成する
go run ./tools/reference-infrastructure-composition generate \
  -plan /tmp/infra-plan.json -target aws -generator cloudformation -out /tmp/infra-aws-cfn
go run ./tools/reference-infrastructure-composition generate \
  -plan /tmp/infra-plan.json -target gcp -generator terraform -out /tmp/infra-gcp-tf

# 書き出した生成物を record と importer で読み戻す
go run ./tools/reference-infrastructure-composition verify -out /tmp/infra-gcp-tf

# 4. 既存資産を読み戻す（元ファイルは書き換えない）
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.json\
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.yaml
go run ./tools/reference-infrastructure-composition import \
  -format terraform \
  -file examples/infrastructure-composition/existing/terraform/legacy.tf
go run ./tools/reference-infrastructure-composition import \
  -format terraform-state \
  -file examples/infrastructure-composition/existing/terraform/state.json
go run ./tools/reference-infrastructure-composition import \
  -format onprem-inventory \
  -file examples/infrastructure-composition/existing/onprem/inventory.yaml
go run ./tools/reference-infrastructure-composition import \
  -format kubernetes-manifests \
  -file examples/infrastructure-composition/existing/kubernetes/manifests.yaml
go run ./tools/reference-infrastructure-composition import \
  -format docker-compose \
  -file examples/infrastructure-composition/existing/compose/docker-compose.yaml
go run ./tools/reference-infrastructure-composition import \
  -format terraform-plan \
  -file examples/infrastructure-composition/existing/terraform/plan.json

# 5. 計画と、読み戻した既存資産を区分だけで突き合わせる
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.json\
go run ./tools/reference-infrastructure-composition import \
  -format cloudformation \
  -file examples/infrastructure-composition/existing/cloudformation/legacy.template.yaml \
  -out /tmp/legacy-observation.json
go run ./tools/reference-infrastructure-composition import \
  -format terraform-state \
  -file examples/infrastructure-composition/existing/terraform/state.json \
  -out /tmp/state-observation.json
go run ./tools/reference-infrastructure-composition reconcile \
  -plan /tmp/infra-plan.json \
  -observation /tmp/legacy-observation.json \
  -observation /tmp/state-observation.json \
  -target aws

# 6. TEI環境の選択から、宣言されたruntimeで群を起動する
go run ./tools/reference-infrastructure-composition invoke \
  -workspace examples/infrastructure-composition -environment development \
  -plugin tei.infra.composition.generators \
  -request examples/infrastructure-composition/requests/describe.json \
  -workdir .
```

## 例が示すこと

- `sheets/order-entry.sheet.json`の三つの必須対象について、`aws`と`gcp`は宣言表の仕組みで`availability`を満たし、`onprem`は可用性の仕組みも秘密の置き場所も宣言しないため`unresolved`に留まる。
- 同じ構成案から作ったCloudFormationとTerraformは、同じ`planFingerprint`を`record.json`に持つ。
- 生成したCloudFormationを`import`で読み戻すと、写した四つの資源だけが写り、`Metadata`の`notEstablished`が未確立を列挙する。
- `existing/`の既存資産は、未知の型（`AWS::SQS::Queue`など）・未知の構文（`provider`・`module`）・未知の役割（`appliance`）を落とさず、`unresolved`に名前を残す。CloudFormationテンプレートはJSONとYAMLのどちらでも同じ写像になる。
- Terraformの状態（`terraform show -json`）はmoduleとresourceのaddress・mode・typeだけを写し、`data` modeと未対応`format_version`を`unresolved`に残す。属性値・sensitive値・依存・outputsは読まない。
- Kubernetesマニフェスト（複数文書YAML）は`kind`と`metadata.name`だけを写す。Deployment・StatefulSetはcompute、Service・Ingressはnetwork、PVCはobject、Secretはsecretへ写し、ConfigMapなど未知のkindは`IMPORT_KIND_NOT_MAPPED`に残す。`kind: List`は`items`を深さ上限4まで展開し、空のList・深すぎる入れ子・重複IDは名指しで`unresolved`に残す。Docker Composeは`services`・`networks`・`secrets`の宣言キーだけを写し、`volumes`は区分を推測せず`unresolved`に残す。合成fixtureはkubeconform v0.8.0でschema検証済み（既知kindは全てvalid、未知の`Widget`はschema未提供のためskip）。
- Terraformの計画（`terraform show -json`のplan）は`planned_values`の管理resourceを資産として写し、`resource_changes`のactionは意図として`IMPORT_PLAN_ACTION_NOT_COMPARED`／`no-op`は`IMPORT_PLAN_NO_CHANGE`に残す。差分・outputsは読まない。
- `reconcile`は、計画の四つの配置を、既存CloudFormationとTerraform状態の**区分だけ**で`candidate`または`absent`に分類する。候補IDは二つの保存元の和集合で、同じ区分の資産がその配置を担っているかは比較しない。
- `invoke`は`development`環境の解決結果と、プラグインが宣言した`runtime process`から実際にプロセスを起動し、`describe`の応答を返す。**宣言が実行の入口になっている**が、sandboxの適用・Grant・製品の実行権限は扱わない。

## 例が示さないこと

- 実AWS・実GCP・実オンプレへの適用、`cloudformation validate-template`・`terraform validate`・`cdk synth`の成功。
- 生成物が配備可能なこと。生成物は配置の骨格であり、資源間参照・IAM・ネットワーク・秘密情報の配線は`notEstablished`である。
- 既存資産の現在性・完全性。取り込みは保存されたバイト列の写像であり、権威の移転ではない。
- 可用性・スループットの実測。判定はコード内の宣言表に基づく。

## ワークスペースとしての宣言

このディレクトリはTEIの作業領域でもあります。`plugins/`の三つは、この群を外部プロセスとして宣言し、`bundles/tei-infra-composition/1.0.0/bundle.tei`がそれらをまとめます。

```bash
tei validate -workspace examples/infrastructure-composition
tei plugin-resolve -workspace examples/infrastructure-composition -environment development
tei plugin-resolve -workspace examples/infrastructure-composition -environment minimal
```

- `development`はbundleを選び、三つのプラグインが解決されます。
- `minimal`は何も選びません。**プラグイン群が無くても作業領域は読め、検証も解決も成功します。**
- スライスのCLIに`-workspace examples/infrastructure-composition -environment development`を渡すと、この解決結果を使って群の選択を確認できます。`minimal`を渡すと`SELECTION_GROUP_NOT_SELECTED`で拒否されます。
- どちらの結果も、TEIの実行時がこの群を呼ぶことを意味しません。現在の`CapabilityKind`は閉じた七値であり、生成・取り込みを指す種別がありません。呼出しはこの例ではスライスのCLIが担います。

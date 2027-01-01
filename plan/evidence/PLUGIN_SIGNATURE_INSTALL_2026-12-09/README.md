# Publisher署名と当時の install・enable proposalを、実バイト列で観測した（2026-12-09）

> Historical CLI evidence: captured before #7155 Plan v1 removed plugin-plan `install`/Incoming. The `raw/` JSON remains untouched and records that former version; it is not an expected response for current CLI.

- 対象: [docs/plugins.md](../../../docs/plugins.md) の「能力による依存」「導入と有効化を計画する」と、設計 [PLUGIN_SIGNATURE_VERIFY_2026-12-08.md](../../design/PLUGIN_SIGNATURE_VERIFY_2026-12-08.md)・[PLUGIN_INSTALL_ENABLE_PLAN_2026-12-09.md](../../design/PLUGIN_INSTALL_ENABLE_PLAN_2026-12-09.md) が定める経路
- 位置づけ: **実CLIの観測**。合成試験ではなく、実材料化したSB-1バイト列を実CLIに渡した結果である
- 観測した版: `f626ed822`（origin/main）を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（この実行では Windows PowerShell で同じ手順を踏んだ。手順は等しい）

## 何を確かめたか

この記録は、当時の実装でPublisher署名とPluginPlan install/enable proposalがどう返ったかを、材料化SB-1 packageとCLIで観測したものです。**Package bytesは製品CLIに手書きJSONとして渡していません**。これは現在のPlan v1の動作保証ではありません。

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `plugin-package-verify`（署名なし） | `verified:true`。**`signature` 欄は現れない**。`notEstablished[]` に `publisher-signature` と `install-or-enable` が残る（正直な観測） | [`raw/01-verify-no-signature.json`](raw/01-verify-no-signature.json) |
| `plugin-package-verify -signature` | `verified:true`＋**`signature.status:"verified"`**＋`publisher:"publisher.evidence"`。**信頼の天井は下がらない**（`keyBinding` 欄は現れず、`publisher-key-binding` は署名証拠の天井に残る） | [`raw/02-verify-with-signature.json`](raw/02-verify-with-signature.json) |
| `plugin-package-verify`（1バイト改竄） | **`signature.status:"refused"`**＋`SIGNATURE_PACKAGE_DIGEST_MISMATCH`。**exit 0**——拒否は完了した観測でありプロセス失敗ではない | [`raw/03-verify-tampered-refused.json`](raw/03-verify-tampered-refused.json) |
| `plugin-plan -action enable` | `additional[]` に戻るプラグイン、**`optionalFeaturesGained[]` に得る能力**（`observation-provider observation.evidence.enable`）、`confirmationRequired:true` | [`raw/04-plan-enable.json`](raw/04-plan-enable.json) |
| `plugin-plan -action install -package` | コマンドが読んだバイト列を検証し、`additional[]` に加わるプラグイン、**`optionalFeaturesGained[]` に `observation-provider observation.evidence.signed`** | [`raw/05-plan-install.json`](raw/05-plan-install.json) |
| `plugin-plan -action install`（同一ID再宣言） | **`plan-tampered` 理由で拒否**——計画は重複宣言のどちらかを選ばない | [`raw/06-plan-install-repeat-refused.json`](raw/06-plan-install-repeat-refused.json) |

## 観測で見つかったことがら

**パッケージ観測の天井は、署名を検査した後も `publisher-signature` を列挙し続ける。** `02` のとおり、署名が検査され `signature.status:"verified"` と報告されても、`PackageVerification.notEstablished[]` には `publisher-signature` が残る。これは:

- **正直な側面**: 天井は「バイト水準の検査そのものが確立していないこと」を名指すものであり、署名検査は別の層が別の証拠（`signature` 欄）として返している。読み手が両方を見れば、署名が検査されたかは `signature.status` で読める
- **曖昧な側面**: `notEstablished[]` だけを読む呼び手は、「署名は確立されていない」と誤読する。設計文書 §6 は「`-signature` なしは `publisher-signature` を notEstablished に残す」と書いたが、**ありのときの扱いを決めていなかった**

この増分は観測のみでこの扱いを変えない。**「署名を検査した後に天井をどう表現するか」は、`signature.status` と天井の語彙をどう結び付けるかの判断であり、別の増分で決めるべきものである。** 誤読の可能性を実測とともに記録しておく。

## 確立したこと・残すこと

- この時点で観測した: 署名の作成・検査・拒否と、当時実装されていたinstall/enable proposalの応答（Additional・Gained・confirmation・重複宣言の拒否）。**dated evidenceであり、Plan v1 action/DTO契約ではない**。
- 実PostgreSQL・実Providerでの外部package受入れ・実行時起動などは、この記録では確かめていない。

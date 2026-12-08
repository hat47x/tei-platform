# reference-rule-c-generator

受理済みの規則をC99へ落とし、その記録を書く参照ツールです。`reference-rule-go-generator` のRule→C対応版であり、Goバイナリを実行できない対象——マイクロコントローラ、RTOSタスク、センサーのそばのゲートウェイ——のための第二の実現方式です。

## 使い方

```bash
reference-rule-c-generator -input INPUT.json -out OUTPUT_DIR -artifact-out RECEIPT.json
reference-rule-c-generator -workspace WORKSPACE_DIR -out OUTPUT_DIR -artifact-out RECEIPT.json
```

- `-input` と `-workspace` のいずれか一方を指定する。`INPUT.json` は `cemit.Input` のJSON。`-workspace` はWorkspaceを読み、規則全体の生成入力を組み立てる。Cの接頭辞と十進スケールは既定値を使う。規則を一件でも組み立てられない場合は、その理由を標準エラーに返して発行へ進まない。
- Workspaceの `no-overlap` は、多値の関係と、その関係先に属する二つの暦日属性を使う。暦日の別名型も解決する。グループ化や終了日なしの期間は宣言に従う。
- 生成した `.h` と `.c` は `OUTPUT_DIR` へ書かれる。
- `-artifact-out` が生成ファイルと同じ実ファイルを指す場合は、書き込み前にエラーを返す。
- `RECEIPT.json` は実行の記録。標準出力には受領のダイジェストを1行出す。
- 終了コード 0 は、cemitが生成しても拒否しても「判断が観測され書かれた」ことを示す。1 は判断が書けなかったこと。

## 受領（Receipt）の内容

| 項目 | 意味 |
| --- | --- |
| `outcome` | `generated` または `refused` |
| `inputDigest` | `-input` では渡されたJSONの実バイト、`-workspace` では同じ読取りから組み立てた入力をJSON化したバイトのSHA-256。Workspace全体の指紋は別途扱う |
| `files` | 生成した各ファイルのパスとSHA-256 |
| `trace` | 生成した各シンボルと、それが来た規則ID・行範囲・役割 |
| `bindings` | 各規則の属性番号の束縛（読取りコールバックが受ける番号） |
| `attributes` | 番号付きの属性一覧 |
| `scale` | 十進のスケール（0は既定） |
| `diagnostics` | 拒否されたときの理由（コード・規則ID・修正者） |

### Workspace原文の記録（試作）

`-workspace -workspace-origin` を指定すると、通常の生成結果に `workspaceOrigin` を加え、`tei.reference.rule-c-generation/v1` の記録を出す。Workspaceのマニフェスト、管理Sourceの版、処理した規則の定義位置・原文ファイルの指紋は、生成に使った一回のLoadから採る。記録の指紋は標準出力の `artifactDigest` が示す。 `sourceArtifacts` は管理Sourceの版を構成する相対パスとファイル指紋の一覧で、規則と別ファイルの型宣言も照合できる。

既定の記録はv0のままである。`-input` からWorkspaceの来歴を推定しない。importした提供元のバイトを同じLoadから取得できない場合は、出所を記録するモードを拒否する。この記録が示すのはWorkspace原文の観測で、使用した生成器の版や、再生成に必要な依存全体の保管は [#5774](https://github.com/hat47x/tei-platform/issues/5774) の検収に残る。

## エンドツーエンドの形

生成入力から動くプログラムまで、利用者が歩む経路は次の通りです。

```
INPUT.json ──(reference-rule-c-generator)──> sensor_rules.h/.c + RECEIPT.json
     sensor_rules.h/.c ──(gcc等)──> 動くプログラム
```

`main_test.go` は受領とディスク上のファイルが一致することを確かめ、`e2e_test.go` は生成Cを実際のコンパイラに渡して実行まで通す（コンパイラが無い環境ではskipする）。

## 拒否の例

cemitが生成できない規則は、理由と修正者とともに `diagnostics` に入ります。何も書かずに成功することはなく、拒否時にはファイルを一つも書きません。

## 適用方式としての位置づけ

このツールは**生成の入口**の一つである。Go経路の `reference-rule-go-generator` と同じ形をしているので、同じ駆動方式（Stage がビルドして駆動する）でC経路も扱える。生成物は `plan/design/CONSTRAINED_TARGET_CODE_GENERATION_2026-12.md` の方式に従い、判定経路にヒープ・stdio・浮動小数点を置かない。

## 未実施

- 製品CLIの試作では `tei target -target c -source-inventory` を指定すると、既存の入力記録とともに `source-inventory.json` を発行する。CLIが返す `manifestDigest`（`sha256:<hex>`）は、発行時の `codegen-manifest.json` の実バイトを指す。この指紋を発行先と別に控え、マニフェストのメンバー一覧で、この世代のファイルとその指紋を確かめる。入力記録と一覧の `sourceRevision` は同じLoadに基づく。通常発行でこのオプションを外すと、旧一覧は出力先に残り、`diff.removed` に現れる。現在の一覧を読む条件は、新しいマニフェストにそのファイルが載っていることである。原文バイトの保管、世代ごとの保持期間、製品側の採用は [#5774](https://github.com/hat47x/tei-platform/issues/5774) で検討する。

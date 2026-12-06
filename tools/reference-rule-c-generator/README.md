# reference-rule-c-generator

受理済みの規則をC99へ落とし、その記録を書く参照ツールです。`reference-rule-go-generator` のRule→C対応版であり、Goバイナリを実行できない対象——マイクロコントローラ、RTOSタスク、センサーのそばのゲートウェイ——のための第二の実現方式です。

## 使い方

```bash
reference-rule-c-generator -input INPUT.json -out OUTPUT_DIR -artifact-out RECEIPT.json
```

- `INPUT.json` は `cemit.Input` のJSON。
- 生成した `.h` と `.c` は `OUTPUT_DIR` へ書かれる。
- `RECEIPT.json` は実行の記録。標準出力には受領のダイジェストを1行出す。
- 終了コード 0 は、cemitが生成しても拒否しても「判断が観測され書かれた」ことを示す。1 は判断が書けなかったこと。

## 受領（Receipt）の内容

| 項目 | 意味 |
| --- | --- |
| `outcome` | `generated` または `refused` |
| `inputDigest` | 入力JSONのSHA-256 |
| `files` | 生成した各ファイルのパスとSHA-256 |
| `trace` | 生成した各シンボルと、それが来た規則ID・行範囲・役割 |
| `bindings` | 各規則の属性番号の束縛（読取りコールバックが受ける番号） |
| `attributes` | 番号付きの属性一覧 |
| `scale` | 十進のスケール（0は既定） |
| `diagnostics` | 拒否されたときの理由（コード・規則ID・修正者） |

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

- `tei` CLI からの入口（`-target c` のような形）は、Go経路のBuild IntentとManifestへどう結ぶかを決めてから。
- WorkspaceのLoadから直接入力を組み立てる経路（`internal/codegen/workspaceinput` のC対応）。

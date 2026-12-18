# 保留した出荷には理由を書く（出荷デスクの例）

出荷デスクが扱う一件の出荷を、`Data` 一つと **required-if（条件付きの必須）** 規則
一本だけで表した最小の作業領域です。データベースも外部接続も要りません。

この例が示すのは、**「値があるときだけ別の値も要る」という規則を、真偽値の旗ではなく
在り方（値の有無）で書く**ことです。`heldOn`（保留した日）に値がある出荷だけが
「保留した出荷」であり、そのとき `holdReason`（顧客に伝える理由）が要ります。

## 何を確かめられるか

```bash
go run ./cmd/tei validate -workspace examples/dispatch-reasons
```

`ok` が返ります。`validate` は規則の例の表（`semantic/dispatch/hold-reason-rules.tei.md`）
を評価器に当てて照合するので、`ok` は**例の表の期待と評価器の答えが一致した**ことを
意味します。

## 規則

```tei
rule dispatch.shipment.hold_reason_required:
  dispatch.shipment.hold_reason is required if dispatch.shipment.held_on
```

引き金（`held_on`）に値があれば、必須の属性（`hold_reason`）にも値が要ります。
引き金に値が無ければ、規則はその記録について何も述べません——理由の文があっても
なくても満たされます。

**真偽値を引き金にしない理由。** `delayed type std.boolean` のような旗を引き金に
すると、`false` も「値がある」ので、保留していない出荷にも理由を要求してしまいます。
`is required if` が述べるのは値の**有無**であって、値の中身ではありません。

## 拘束環境向けのC生成

この例の規則は、`tei target -target c` と同じ経路（`workspaceinput.PrepareC` →
`cemit.Emit`）で C へ下ります。下がった束縛は presence reader を取る検査を持ち、
Cortex-M0+ の命令列でも例の表と同じ答えを返します
（`internal/codegen/constrainedadapter/examples_dispatch_reasons_test.go`）。

## 確かめていないこと

- **実機への書き込みと実行。** ボードは接続しておらず、スケッチは書き込んでいません。
- **実データベース。** この例はデータを宣言するだけで、読み取りの実装を持ちません。
- **理由の文が妥当かどうか。** 規則は値の有無だけを述べます。

## この例のフィーチャ索引

`semantic/dispatch/index.tei.md` は、規則と Data を一つのフィーチャ `dispatch.shipment`
としてまとめ、規則を先に読む順序を `entry` で宣言しています。

```bash
go run ./cmd/tei validate -workspace examples/dispatch-reasons
go run ./cmd/tei project-index -workspace examples/dispatch-reasons -trace dispatch.shipment -format text
```

索引は意味の正本ではありません。規則と Data の定義はそれぞれの Source にあり、
`validate` の答えは索引を足しても変わりません。

<!-- project-index:start -->
## 設計資産の読み順

- [出荷保留の理由](semantic/dispatch/index.tei.md) — 保留した出荷に理由を要求する規則と、その規則が読む出荷の Data。（読み順 1）
  - 最初に読む: [semantic/dispatch/hold-reason-rules.tei.md](semantic/dispatch/hold-reason-rules.tei.md)
  - 最初に読む: [semantic/dispatch/shipment.tei](semantic/dispatch/shipment.tei)
<!-- project-index:end -->

# 同じ車の予約は重ならない

一台の車を、同じ日に二人へ貸すことはできない。予約の期間は開始日から終了日まで
で、両端の日を含む。だから**一日でも共有する同じ車の二つの予約**は受け付けない。
別の車の予約は、日が重なっても構わない。

この規則は関係（`rentals.vehicle.bookings`）の全行を読む。行を一つずつ渡すreader
が関係の行をすべて読み切ったと報告したときだけ判定し、読み足りない関係は
「判定できない」に留める——全件を読んだ証拠なしに「重ならない」とは言わない。

## 規則

```tei
namespace rentals

rule rentals.booking.periods_do_not_overlap_per_vehicle:
	rentals.booking.starts_on until rentals.booking.ends_on
		is not overlapping per rentals.vehicle.bookings
		for each rentals.booking.vehicle
```

## この例が確かめる四つの場面

規則の答えは、評価器の共有表（`internal/codegen/overlapexpectations`）と、
下の場面を手で決めた期待で確かめます。

| 場面 | 期待 |
| --- | --- |
| 別々の車の予約が日を共有する | 満たす（同じ車ではないので比べない） |
| 同じ車の予約が一日を共有する | 満たさない |
| 同じ車の予約が接している（前の終了日の翌日に次が始まる） | 満たす |
| 同じ車の一つ目の開始日を読んでいない | 判定できない（読めば重なるかもしれない） |

## 拘束環境向けのC生成

この例の規則は `tei target -target c` と同じ経路（`workspaceinput.PrepareC` →
`cemit.Emit`）で C へ下ります。manifest の `limits: overlapMaxRows: 8` が
**関係の行を覚える固定配列の大きさ**になります——8行を超える関係は、保持できない
ので判定せずに拒否します。生成した束縛は Cortex-M0+ の命令列でも上の四つの場面を
そのまま答えます（`internal/codegen/constrainedadapter/examples_rental_fleet_test.go`）。

## 確かめていないこと

- **実機への書き込みと実行。** ボードは接続しておらず、スケッチは書き込んでいません。
- **実データベース。** この例は関係と規則を宣言するだけで、読み取りの実装を持ちません。
- **複数車両にまたがる全体の予約計画。** 規則は同じ車の重なりだけを述べます。

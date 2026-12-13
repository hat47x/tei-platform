# 同じ車の予約は重ならない（レンタル車両の例）

一台の車の予約が重ならないことを、`Booking` と `Vehicle` の二つの `Data` と
**no-overlap（期間の重なり）規則一本**で表した最小の作業領域です。データベースも
外部接続も要りません。

この例は**関係規則**を運ぶ最初の出荷例です。規則は一件の記録ではなく、関係
（`rentals.vehicle.bookings`）の**全行**を読み、同じ車の予約どうしを比べます。

## 何を確かめられるか

```bash
go run ./cmd/tei validate -workspace examples/rental-fleet
```

`ok` が返ります。意味の規則の形（期間の両端・関係・比べる単位）が World として
解決され、関係の行を読む reader を要求する検査として受け入れられた、という意味です。

## 規則

```tei
rule rentals.booking.periods_do_not_overlap_per_vehicle:
	rentals.booking.starts_on until rentals.booking.ends_on
		is not overlapping per rentals.vehicle.bookings
		for each rentals.booking.vehicle
```

- `until` は期間の両端（開始日と終了日、両方の日を含む）。
- `per <relation>` はどの関係の行を読むか。
- **`for each` が比べる単位**です。同じ `vehicle` の行だけを互いに比べ、別の車の予約は
  日が重なっても比べません。この句を落とすと、別々の車の予約まで重なりとして扱われます
  ——`for each` は「業務の単位」を規則に書く箇所です。

## 四つの場面

| 場面 | 期待 |
| --- | --- |
| 別々の車の予約が日を共有する | 満たす（同じ車ではないので比べない） |
| 同じ車の予約が一日を共有する | 満たさない |
| 同じ車の予約が接している（前の終了日の翌日に次が始まる） | 満たす |
| 同じ車の一つ目の開始日を読んでいない | 判定できない（読めば重なるかもしれない） |

**読み足りない関係は「満たす」と言いません。** 関係の行をすべて読み切ったと reader が
報告したときだけ判定します。

## 拘束環境向けのC生成

この例の規則は `tei target -target c` と同じ経路（`workspaceinput.PrepareC` →
`cemit.Emit`）で C へ下がります。manifest の

```yaml
limits:
  overlapMaxRows: 8
```

が**関係の行を覚える固定配列の大きさ**になります（既定は32）。8行を超える関係は、
保持できないので判定せずに拒否します——この上限は、対象のRAMを知っている
Workspaceの著者が決める値です。生成した束縛は Cortex-M0+ の命令列でも上の四つの
場面をそのまま答えます（`internal/codegen/constrainedadapter/examples_rental_fleet_test.go`）。

## 確かめていないこと

- **実機への書き込みと実行。** ボードは接続しておらず、スケッチは書き込んでいません。
- **実データベース。** この例は関係と規則を宣言するだけで、読み取りの実装を持ちません。
- **複数の車両にまたがる計画の最適性。** 規則は同じ車の重なりだけを述べます。

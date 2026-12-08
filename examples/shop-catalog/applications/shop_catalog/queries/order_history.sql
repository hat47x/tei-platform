-- 注文履歴の一覧。
--
-- 各注文と、明細から SQL 側で集計した件数と合計額を、注文時刻の新しい順に返す。
-- `since` は省略できる入力（optional）である。渡さなければ NULL が束縛され、
-- `:since IS NULL` が「時刻で絞らない」になる（採用済みの optional 入力の意味）。
-- 明細の集計は SQL 側で評価する（採用済みの方針）。行の重複を起こす結合は無い。
SELECT
    o.order_id,
    o.ordered_at,
    (SELECT COUNT(*) FROM public.order_lines l
      WHERE l.order_id = o.order_id) AS line_count,
    COALESCE((SELECT SUM(l.quantity * l.unit_price) FROM public.order_lines l
      WHERE l.order_id = o.order_id), 0) AS order_total
FROM public.orders o
WHERE CAST(:since AS timestamptz) IS NULL OR o.ordered_at >= CAST(:since AS timestamptz)
ORDER BY o.ordered_at DESC, o.order_id

-- 注文の1件ビュー。
--
-- 注文そのものと、明細から SQL 側で集計した件数と合計額を、1行で返す。
-- 明細の集計は SQL 側で評価する（採用済みの方針）。行集合はこのSQLが
-- 完全に決める（明細表だけを参照し、行の重複を起こす結合は無い）。
--
-- 明細が無い注文（503）は、集計が0件と合計0になる。COALESCE は「明細が
-- 無い」を 0 と読むための物であり、値が無い行を 0 に読み替えない。
SELECT
    o.order_id,
    o.ordered_at,
    (SELECT COUNT(*) FROM public.order_lines l
      WHERE l.order_id = o.order_id) AS line_count,
    COALESCE((SELECT SUM(l.quantity * l.unit_price) FROM public.order_lines l
      WHERE l.order_id = o.order_id), 0) AS order_total
FROM public.orders o
WHERE o.order_id = :order_id

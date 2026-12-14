-- 注文明細の照会。注文番号で明細を読む。
SELECT
    order_line_id,
    product_code,
    quantity,
    unit_price
FROM public.order_lines
WHERE order_id = :order_id
ORDER BY order_line_id

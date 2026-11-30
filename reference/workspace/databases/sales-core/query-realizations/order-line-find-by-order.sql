SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM public.order_lines
WHERE order_id = :order_id
ORDER BY line_number, order_line_id;

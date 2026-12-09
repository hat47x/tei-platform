SELECT
    stock_count_id,
    sku,
    counted_quantity,
    counted_on
FROM public.stock_counts
WHERE warehouse_id = :warehouse_id
ORDER BY counted_on, stock_count_id

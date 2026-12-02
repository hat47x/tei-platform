SELECT
    movement_id,
    sku,
    quantity,
    direction,
    moved_on,
    counted_on
FROM public.stock_movements
WHERE warehouse_id = :warehouse_id
ORDER BY moved_on, movement_id

SELECT
    stock_item_id,
    sku,
    on_hand,
    reserved
FROM public.stock_items
WHERE warehouse_id = :warehouse_id
ORDER BY sku

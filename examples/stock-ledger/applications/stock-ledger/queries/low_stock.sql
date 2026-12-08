SELECT
    stock_item_id,
    sku,
    on_hand,
    reserved
FROM public.stock_items
WHERE on_hand < :below
ORDER BY on_hand, stock_item_id

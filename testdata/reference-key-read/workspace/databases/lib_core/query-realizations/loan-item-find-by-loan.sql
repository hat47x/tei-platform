SELECT item_id, item_label, quantity
FROM public.loan_items
WHERE loan_id = :loan_id
ORDER BY item_id

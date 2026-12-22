SELECT member_id, card_code, phone_code, display_name, memo
FROM public.members
WHERE card_code = :card_code

SELECT member_id, card_code, phone_code, display_name, memo
FROM public.members
WHERE phone_code = :phone_code

SELECT branch_code, copy_no, title
FROM public.copies
WHERE branch_code = :branch_code
ORDER BY copy_no

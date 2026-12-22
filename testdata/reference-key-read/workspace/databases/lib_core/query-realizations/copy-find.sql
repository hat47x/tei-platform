SELECT branch_code, copy_no, title
FROM public.copies
WHERE branch_code = :branch_code AND copy_no = :copy_no

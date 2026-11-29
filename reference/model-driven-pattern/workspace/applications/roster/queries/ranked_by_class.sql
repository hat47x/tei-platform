SELECT
    s.student_id,
    s.class_id,
    s.full_name,
    s.score,
    s.status,
    RANK() OVER (PARTITION BY s.class_id ORDER BY s.score DESC, s.student_id) AS rank
FROM public.school_students AS s
WHERE s.class_id = :class_id
ORDER BY rank

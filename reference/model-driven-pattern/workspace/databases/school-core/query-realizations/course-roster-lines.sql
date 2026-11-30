SELECT
    roster_line_id,
    student_id,
    grade,
    status
FROM public.school_roster_lines
WHERE course_id = :course_id
ORDER BY student_id

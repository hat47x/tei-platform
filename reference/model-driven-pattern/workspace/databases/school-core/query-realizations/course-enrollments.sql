SELECT
    e.enrollment_id,
    e.course_id,
    e.student_id,
    e.grade,
    e.status
FROM public.school_enrollments AS e
WHERE e.course_id = :course_id
ORDER BY e.student_id

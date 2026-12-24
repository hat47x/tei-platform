-- Synthetic rows for the digest read tests (TEI_DIGEST_READ_PG_DSN), in the shape
-- reference/model-driven-pattern/workspace declares for school_core.
-- Apply only to a fresh, disposable PostgreSQL database.
CREATE TABLE public.school_courses (
    course_id BIGINT PRIMARY KEY,
    course_name VARCHAR NOT NULL
);
CREATE TABLE public.school_enrollments (
    enrollment_id BIGINT PRIMARY KEY,
    course_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL UNIQUE,
    grade NUMERIC NOT NULL,
    status VARCHAR NOT NULL
);
INSERT INTO public.school_courses VALUES (1, 'Algebra');
INSERT INTO public.school_enrollments VALUES
    (601, 1, 101, 80.0, 'graded'),
    (602, 1, 102, 70.0, 'graded');

-- Application-side control DB, excluded from identity restores.
BEGIN;
DROP TABLE public.writer_boot;
REVOKE SELECT ON public.writer_checkpoint FROM writer_reader;
CREATE VIEW public.application_cut AS
 SELECT * FROM public.writer_checkpoint
 WHERE NOT pg_is_in_recovery() AND EXISTS (
   SELECT FROM pg_catalog.pg_trigger
   WHERE tgrelid='public.writer_checkpoint'::regclass AND tgname='checkpoint_predecessor'
     AND tgfoid='public.advance_checkpoint()'::regprocedure AND tgenabled IN ('O','A'));
GRANT SELECT ON public.application_cut TO writer_reader;
COMMIT;

-- Local observation is diagnostic only. Publish only the retained cut.
BEGIN;
ALTER VIEW public.protected_cut RENAME TO retained_application_cut;
CREATE VIEW public.application_cut AS
 SELECT * FROM public.writer_checkpoint
 WHERE NOT pg_is_in_recovery() AND EXISTS (
   SELECT FROM pg_catalog.pg_trigger
   WHERE tgrelid='public.writer_checkpoint'::regclass AND tgname='checkpoint_predecessor'
     AND tgfoid='public.advance_checkpoint()'::regprocedure AND tgenabled IN ('O','A'));
REVOKE ALL ON public.application_cut FROM PUBLIC;
COMMIT;

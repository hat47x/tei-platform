-- One dedicated Keycloak database, one issuer. Seed at provisioning only.
-- The operator supplies the SAME issuer, origin and random initial ID to both
-- installations. Never reconstruct an absent checkpoint on a running system.
BEGIN;
CREATE TABLE public.writer_incarnation (
  issuer text PRIMARY KEY CHECK (issuer <> ''),
  origin uuid NOT NULL,
  cut_number bigint NOT NULL CHECK (cut_number >= 0),
  previous uuid NOT NULL,
  incarnation uuid NOT NULL,
  admitted_boot timestamptz NOT NULL
);
CREATE UNIQUE INDEX writer_single_issuer ON public.writer_incarnation ((true));
CREATE TABLE public.writer_pending (
  issuer text NOT NULL, origin uuid NOT NULL,
  cut_number bigint PRIMARY KEY, previous uuid NOT NULL, incarnation uuid UNIQUE NOT NULL
);
INSERT INTO public.writer_incarnation VALUES
  (:'issuer', :'origin', 0, :'anchor', :'anchor', pg_postmaster_start_time());

-- This row lock orders concurrent commits. There is no sequence and no remote
-- call here. An abort rolls back the head, pending row and revocation together.
CREATE FUNCTION public.record_writer_revocation() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
  WITH changed AS (
    UPDATE public.writer_incarnation
       SET previous=incarnation, incarnation=gen_random_uuid(), cut_number=cut_number+1
    RETURNING issuer, origin, cut_number, previous, incarnation
  )
  INSERT INTO public.writer_pending SELECT * FROM changed;
  IF NOT FOUND THEN RAISE EXCEPTION 'missing local revocation head'; END IF;
  RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.record_writer_revocation() FROM PUBLIC;
CREATE TRIGGER writer_disable AFTER UPDATE OF enabled ON public.user_entity
 FOR EACH ROW WHEN (OLD.enabled AND NOT NEW.enabled)
 EXECUTE FUNCTION public.record_writer_revocation();
CREATE TRIGGER writer_end_session AFTER DELETE ON public.offline_user_session
 FOR EACH ROW WHEN (OLD.offline_flag='0')
 EXECUTE FUNCTION public.record_writer_revocation();
GRANT SELECT ON public.writer_incarnation, public.writer_pending TO writer_reader, writer_dispatch;
GRANT DELETE ON public.writer_pending TO writer_dispatch;
COMMIT;

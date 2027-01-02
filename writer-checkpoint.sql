-- A single high-water mark per issuer on the independent witness instance.
-- Exclude it from restores of the application-visible revision history.
BEGIN;
-- Provision once on a new witness. Never execute on restart or restore.
CREATE TABLE public.writer_boot (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 boot text NOT NULL CHECK (boot ~ '^[0-9a-f]{32}$'), started timestamptz NOT NULL,
 -- NULL keeps admission closed until initial provisioning.
 peer_boot text CHECK (peer_boot ~ '^[0-9a-f]{32}:[0-9]+[.][0-9]{6}$')
);
INSERT INTO public.writer_boot (boot,started)
 SELECT current_setting('cluster_name'),pg_postmaster_start_time()
 WHERE current_setting('cluster_name')<>''; -- no local boot on the external proof service
GRANT SELECT ON public.writer_boot TO writer_reader;
CREATE TABLE public.writer_checkpoint (
 issuer text PRIMARY KEY, previous uuid, incarnation uuid NOT NULL,
 cut_number bigint NOT NULL CHECK (cut_number>0), origin text NOT NULL
);
CREATE FUNCTION public.advance_checkpoint() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.previous IS NULL THEN
   IF NEW.cut_number<>1 THEN RAISE EXCEPTION 'missing checkpoint'; END IF;
   RETURN NEW; -- an existing issuer rejects a second bootstrap via the PK
 END IF;
 UPDATE public.writer_checkpoint SET previous=NEW.previous,
   incarnation=NEW.incarnation,cut_number=NEW.cut_number
 WHERE issuer=NEW.issuer AND origin=NEW.origin AND incarnation=NEW.previous
   AND cut_number+1=NEW.cut_number AND NEW.incarnation<>NEW.previous;
 IF NOT FOUND THEN RAISE EXCEPTION 'checkpoint predecessor mismatch'; END IF;
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.advance_checkpoint() FROM PUBLIC;
CREATE TRIGGER checkpoint_predecessor BEFORE INSERT ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.advance_checkpoint();
GRANT INSERT ON public.writer_checkpoint TO cut_append;
GRANT SELECT ON public.writer_checkpoint TO writer_reader;
COMMIT;

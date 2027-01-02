-- Separate database outside the recovery set. No create-on-retry.
BEGIN;
CREATE TABLE public.writer_checkpoint (
  issuer text PRIMARY KEY CHECK (issuer <> ''),
  origin uuid NOT NULL,
  cut_number bigint NOT NULL CHECK (cut_number >= 0),
  previous uuid NOT NULL,
  incarnation uuid NOT NULL
);
INSERT INTO public.writer_checkpoint VALUES (:'issuer', :'origin', 0, :'anchor', :'anchor');

-- The first zero row is provisioned above, before installing this trigger.
-- No lock on the authority is needed while waiting for this compare-and-set.
CREATE FUNCTION public.advance_checkpoint() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
  UPDATE public.writer_checkpoint
     SET previous=NEW.previous, incarnation=NEW.incarnation, cut_number=NEW.cut_number
   WHERE issuer=NEW.issuer AND origin=NEW.origin AND incarnation=NEW.previous
     AND NEW.incarnation<>NEW.previous AND NEW.cut_number=cut_number+1;
  IF NOT FOUND THEN RAISE EXCEPTION 'checkpoint predecessor mismatch'; END IF;
  RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.advance_checkpoint() FROM PUBLIC;
CREATE TRIGGER writer_advance BEFORE INSERT ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.advance_checkpoint();
GRANT SELECT ON public.writer_checkpoint TO writer_reader, writer_dispatch;
GRANT INSERT ON public.writer_checkpoint TO writer_dispatch;
COMMIT;

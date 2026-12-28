-- One issuer per primary. Install before the first directory clock entry.
-- Keep the sequence outside table restores. No ownership by a column.
-- A sequence gap (abort or crash) also closes admission until reconciled.
BEGIN;
CREATE SEQUENCE public.writer_cut_number AS bigint NO CYCLE CACHE 1 OWNED BY NONE;
GRANT SELECT ON public.writer_cut_number TO writer_reader;
CREATE TABLE public.writer_incarnation (
 issuer text PRIMARY KEY, origin text NOT NULL, generation bigint NOT NULL,
 seal bytea NOT NULL, incarnation uuid NOT NULL, cut_number bigint NOT NULL
);
GRANT SELECT ON public.writer_incarnation TO writer_reader;

CREATE FUNCTION public.rotate_writer_incarnation() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE cut bigint;
BEGIN
 -- One issuer. A stale row must not be legitimized by the next change.
 LOCK TABLE public.writer_incarnation IN SHARE ROW EXCLUSIVE MODE;
 IF EXISTS (SELECT FROM public.writer_incarnation a, public.writer_cut_number n
            WHERE NOT n.is_called OR a.cut_number<>n.last_value)
    OR (NOT EXISTS (SELECT FROM public.writer_incarnation)
        AND (SELECT is_called FROM public.writer_cut_number))
 THEN RAISE EXCEPTION 'writer cut requires reconciliation'; END IF;
 cut := nextval('public.writer_cut_number');
 IF TG_RELID='public.writer_seal'::regclass THEN
   INSERT INTO public.writer_incarnation AS a VALUES
    (NEW.issuer, current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8),
     NEW.generation, NEW.seal, gen_random_uuid(), cut)
   ON CONFLICT (issuer) DO UPDATE SET generation=excluded.generation,
     seal=excluded.seal, incarnation=excluded.incarnation, cut_number=excluded.cut_number
   WHERE a.generation<excluded.generation AND a.origin=excluded.origin;
   IF NOT FOUND THEN RAISE EXCEPTION 'writer generation regression'; END IF;
 ELSE
   UPDATE public.writer_incarnation SET incarnation=gen_random_uuid(), cut_number=cut;
 END IF;
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.rotate_writer_incarnation() FROM PUBLIC;
CREATE TRIGGER incarnation_clock AFTER INSERT ON public.writer_seal FOR EACH ROW
 WHEN (NEW.subject='') EXECUTE FUNCTION public.rotate_writer_incarnation();
CREATE TRIGGER incarnation_end AFTER DELETE ON public.offline_user_session FOR EACH ROW
 WHEN (OLD.offline_flag='0') EXECUTE FUNCTION public.rotate_writer_incarnation();
CREATE TRIGGER incarnation_disable AFTER UPDATE OF enabled ON public.user_entity FOR EACH ROW
 WHEN (OLD.enabled AND NOT NEW.enabled) EXECUTE FUNCTION public.rotate_writer_incarnation();
COMMIT;

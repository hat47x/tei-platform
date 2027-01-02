BEGIN;
CREATE FOREIGN TABLE public.cut_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER checkpoint_server OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.external_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER outside_server OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FUNCTION public.publish_cut() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.external_sink VALUES (NEW.issuer,OLD.incarnation,NEW.incarnation,
                                         NEW.cut_number,NEW.origin);
 INSERT INTO public.cut_sink VALUES (NEW.issuer,OLD.incarnation,NEW.incarnation,
                                    NEW.cut_number,NEW.origin);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.publish_cut() FROM PUBLIC;
CREATE TRIGGER publish_cut AFTER INSERT OR UPDATE ON public.writer_incarnation
 FOR EACH ROW EXECUTE FUNCTION public.publish_cut();
COMMIT;

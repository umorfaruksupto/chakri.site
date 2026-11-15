-- The search index (Meilisearch) is gone: job search, facets and sitemaps are answered
-- from Postgres alone (internal/search/pgsearch), so nothing drains search_outbox or
-- search_delete_outbox any more. Ingest and the other writers still queue into them from
-- inside their SQL statements; rather than let two dead queues grow without bound, every
-- insert is discarded and the rows already waiting are removed.
--
-- A later change can strip the INSERT ... search_outbox clauses out of those statements
-- and drop both tables; until then this keeps them empty at no cost to the writers.

CREATE FUNCTION public.discard_search_outbox_row() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RETURN NULL;
END;
$$;

CREATE TRIGGER search_outbox_discard
    BEFORE INSERT ON public.search_outbox
    FOR EACH ROW EXECUTE FUNCTION public.discard_search_outbox_row();

CREATE TRIGGER search_delete_outbox_discard
    BEFORE INSERT ON public.search_delete_outbox
    FOR EACH ROW EXECUTE FUNCTION public.discard_search_outbox_row();

DELETE FROM public.search_outbox;
DELETE FROM public.search_delete_outbox;

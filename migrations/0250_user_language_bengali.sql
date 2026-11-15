-- The account interface is offered in English and Bengali. 'bn' joins the codes the CHECK on
-- users.language admits; the old codes stay admitted so existing rows keep validating (the API
-- itself now accepts only en and bn on write). Same NOT VALID + VALIDATE split as 0102.
ALTER TABLE public.users
    DROP CONSTRAINT users_language_check;

ALTER TABLE public.users
    ADD CONSTRAINT users_language_check
    CHECK (language = ANY (ARRAY['en'::text, 'ru'::text, 'es'::text, 'pt'::text, 'de'::text, 'fr'::text, 'bn'::text])) NOT VALID;

ALTER TABLE public.users
    VALIDATE CONSTRAINT users_language_check;

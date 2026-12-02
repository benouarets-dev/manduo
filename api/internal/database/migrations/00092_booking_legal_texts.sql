-- +goose Up
ALTER TABLE portal_legal_texts
  ADD COLUMN link_url text NOT NULL DEFAULT '',
  ADD COLUMN show_on_booking boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT portal_legal_texts_source_check CHECK (
    link_url = '' OR (kind IN ('terms', 'privacy') AND content = '' AND char_length(link_url) <= 2048)
  );

-- +goose StatementBegin
CREATE FUNCTION public_booking_legal_texts(p_slug text)
RETURNS TABLE (kind text, content text, link_url text, show_on_booking boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT doc.kind, doc.content, doc.link_url, doc.show_on_booking
  FROM public_booking_tenant(p_slug) AS tenant
  JOIN portal_legal_texts AS doc ON doc.tenant_id = tenant.tenant_id
  WHERE doc.show_on_booking AND (doc.content <> '' OR doc.link_url <> '')
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_legal_texts(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_legal_texts(text) TO manduo_app;

-- +goose Down
DROP FUNCTION public_booking_legal_texts(text);
ALTER TABLE portal_legal_texts
  DROP CONSTRAINT portal_legal_texts_source_check,
  DROP COLUMN show_on_booking,
  DROP COLUMN link_url;

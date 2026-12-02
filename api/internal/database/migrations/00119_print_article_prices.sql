-- +goose Up
-- Preise der im Druckservice verknüpften Artikel. Das Portal braucht sie für die Preisberechnung,
-- darf aber keine anderen Artikel des Mandanten sehen.
-- +goose StatementBegin
CREATE FUNCTION print_article_prices()
RETURNS TABLE (id uuid, name text, price_cents bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT a.id, a.name, a.price_cents::bigint
  FROM articles a
  WHERE a.tenant_id = app_tenant_id() AND a.archived_at IS NULL
    AND (a.id IN (
          SELECT unnest(ARRAY[s.ink_bw_article_id, s.ink_color_article_id, s.paper_article_id,
                              s.invoice_article_s_id, s.invoice_article_k_id,
                              s.invoice_article_g_id, s.invoice_article_m_id])
          FROM print_settings s WHERE s.tenant_id = app_tenant_id())
      OR a.id IN (SELECT e.article_id FROM print_envelopes e WHERE e.tenant_id = app_tenant_id()))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION print_article_prices() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION print_article_prices() TO manduo_app;

-- +goose Down
DROP FUNCTION print_article_prices();

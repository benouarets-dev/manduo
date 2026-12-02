-- Beispieldaten für die lokale Entwicklung, mehrfach ausführbar.
INSERT INTO tenants (id, slug, name) VALUES
  ('00000000-0000-7000-8000-000000000001', 'benouarets', 'Benouarets DigITal'),
  ('00000000-0000-7000-8000-000000000002', 'hma-bau', 'HMA Bau')
ON CONFLICT DO NOTHING;
INSERT INTO users (id, email, display_name) VALUES
  ('00000000-0000-7000-8000-000000000011', 'admin@benouarets.example', 'Admin Benouarets'),
  ('00000000-0000-7000-8000-000000000012', 'muster@hma.example', 'Herr Muster')
ON CONFLICT DO NOTHING;
INSERT INTO identities (issuer, subject, user_id) VALUES
  ('dev', 'benouarets-admin', '00000000-0000-7000-8000-000000000011'),
  ('dev', 'hma-admin', '00000000-0000-7000-8000-000000000012')
ON CONFLICT DO NOTHING;
INSERT INTO memberships (tenant_id, user_id, role) VALUES
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000011', 'owner'),
  ('00000000-0000-7000-8000-000000000002', '00000000-0000-7000-8000-000000000012', 'owner')
ON CONFLICT DO NOTHING;

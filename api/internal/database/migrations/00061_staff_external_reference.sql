-- +goose Up
-- Externes Mitarbeiterzeichen (z. B. BB-1000 = Initialen Vorname/Nachname + Mitarbeiternummer) je Mandant.

-- +goose StatementBegin
CREATE FUNCTION staff_initials(p_name text) RETURNS text
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  v_clean text;
  v_parts text[];
  v_first text;
  v_last text;
BEGIN
  v_clean := btrim(regexp_replace(coalesce(p_name, ''), '[^[:alpha:] -]+', ' ', 'g'));
  IF v_clean = '' THEN
    RETURN 'MA';
  END IF;
  v_parts := regexp_split_to_array(v_clean, '[\s-]+');
  IF array_length(v_parts, 1) >= 2 THEN
    v_first := upper(left(v_parts[1], 1));
    v_last := upper(left(v_parts[array_length(v_parts, 1)], 1));
    RETURN v_first || v_last;
  END IF;
  RETURN upper(left(v_parts[1], 2));
END $$;
-- +goose StatementEnd

ALTER TABLE memberships ADD COLUMN employee_number integer;
ALTER TABLE memberships ADD COLUMN external_ref text NOT NULL DEFAULT '';

WITH ranked AS (
  SELECT m.tenant_id, m.user_id,
         1000 + row_number() OVER (PARTITION BY m.tenant_id ORDER BY u.display_name ASC, m.user_id ASC) - 1 AS emp_no,
         staff_initials(u.display_name) AS initials
  FROM memberships m
  JOIN users u ON u.id = m.user_id
)
UPDATE memberships m
SET employee_number = r.emp_no,
    external_ref = r.initials || '-' || r.emp_no::text
FROM ranked r
WHERE m.tenant_id = r.tenant_id AND m.user_id = r.user_id;

ALTER TABLE memberships ALTER COLUMN employee_number SET NOT NULL;
ALTER TABLE memberships ADD CONSTRAINT memberships_employee_number_positive CHECK (employee_number >= 1);

CREATE UNIQUE INDEX memberships_tenant_employee_number ON memberships (tenant_id, employee_number);
CREATE UNIQUE INDEX memberships_tenant_external_ref ON memberships (tenant_id, upper(external_ref)) WHERE external_ref <> '';

-- +goose StatementBegin
CREATE FUNCTION memberships_assign_external_ref() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_name text;
  v_next int;
BEGIN
  IF NEW.employee_number IS NULL OR NEW.employee_number < 1 THEN
    SELECT COALESCE(MAX(employee_number) + 1, 1000)
    INTO v_next
    FROM memberships
    WHERE tenant_id = NEW.tenant_id;
    NEW.employee_number := v_next;
  END IF;

  IF btrim(COALESCE(NEW.external_ref, '')) = '' THEN
    SELECT display_name INTO v_name FROM users WHERE id = NEW.user_id;
    NEW.external_ref := staff_initials(v_name) || '-' || NEW.employee_number::text;
  ELSE
    NEW.external_ref := upper(btrim(NEW.external_ref));
  END IF;

  RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION memberships_assign_external_ref() FROM PUBLIC;

CREATE TRIGGER memberships_assign_external_ref
  BEFORE INSERT OR UPDATE OF employee_number, external_ref ON memberships
  FOR EACH ROW
  EXECUTE FUNCTION memberships_assign_external_ref();

CREATE POLICY tenant_manage_refs ON memberships FOR UPDATE
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT UPDATE (employee_number, external_ref) ON memberships TO manduo_app;

-- +goose Down
REVOKE UPDATE (employee_number, external_ref) ON memberships FROM manduo_app;
DROP POLICY tenant_manage_refs ON memberships;
DROP TRIGGER memberships_assign_external_ref ON memberships;
DROP FUNCTION memberships_assign_external_ref();
DROP INDEX memberships_tenant_external_ref;
DROP INDEX memberships_tenant_employee_number;
ALTER TABLE memberships DROP CONSTRAINT memberships_employee_number_positive;
ALTER TABLE memberships DROP COLUMN external_ref;
ALTER TABLE memberships DROP COLUMN employee_number;
DROP FUNCTION staff_initials(text);

-- +goose Up
-- Freigeben ist eine Eigenschaft neben der Rolle. Admins dürfen es immer.
ALTER TABLE contacts ADD COLUMN approver boolean NOT NULL DEFAULT false;
UPDATE contacts SET approver = true WHERE role IN ('admin', 'approver');
UPDATE contacts SET role = 'employee' WHERE role = 'approver';
ALTER TABLE contacts DROP CONSTRAINT contacts_role_check;
ALTER TABLE contacts ADD CONSTRAINT contacts_role_check CHECK (role IN ('admin', 'employee', 'accounting', 'readonly'));

-- +goose Down
ALTER TABLE contacts DROP CONSTRAINT contacts_role_check;
ALTER TABLE contacts ADD CONSTRAINT contacts_role_check CHECK (role IN ('admin', 'employee', 'approver', 'accounting', 'readonly'));
UPDATE contacts SET role = 'approver' WHERE approver AND role = 'employee';
ALTER TABLE contacts DROP COLUMN approver;

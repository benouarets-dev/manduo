-- +goose Up
ALTER TABLE payment_card_legal DROP CONSTRAINT payment_card_legal_terms_check;
ALTER TABLE payment_card_legal ADD CONSTRAINT payment_card_legal_terms_length
  CHECK (char_length(terms) <= 20000);

-- +goose Down
ALTER TABLE payment_card_legal DROP CONSTRAINT payment_card_legal_terms_length;
ALTER TABLE payment_card_legal ADD CONSTRAINT payment_card_legal_terms_check
  CHECK (char_length(terms) BETWEEN 1 AND 20000);

-- One KKTIX order can hold several tickets (same buyer name/e-mail). Keep the order number so check-in can
-- bind a card to each ticket in turn, and the roster can label them #01, #02 ….
ALTER TABLE kktix_tickets ADD COLUMN order_no TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_kktix_tickets_order ON kktix_tickets(order_no) WHERE order_no <> '';
-- Nicknames are chosen by attendees on first sign-in and must be unique (case-insensitive).
CREATE UNIQUE INDEX uniq_users_nickname ON users (lower(nickname)) WHERE nickname <> '';

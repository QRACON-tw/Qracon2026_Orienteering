-- Decision 10 (2026-12-01): attendees come from the KKTIX export and sign in only with a pre-generated NFC
-- card (…/b/<serial>). Reception scans the KKTIX ticket QR, shows ticket/name/email, then binds a card.
-- Only these KKTIX fields are kept; ID numbers and phone numbers in the export are never stored.
CREATE TABLE kktix_tickets (
    user_id TEXT PRIMARY KEY REFERENCES users(id),
    kktix_id TEXT NOT NULL UNIQUE,
    qr_serial TEXT NOT NULL UNIQUE,
    ticket_type TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    imported_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

-- Card serials are generated before the event and written to the cards once. A card is bound to at most one
-- attendee; re-binding a person to a new card revokes the old one.
CREATE TABLE nfc_cards (
    serial TEXT PRIMARY KEY CHECK (serial ~ '^[0-9A-HJKMNP-TV-Z]{10}$'),
    user_id TEXT REFERENCES users(id),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    bound_at TIMESTAMPTZ,
    bound_by TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX uniq_nfc_cards_active_user ON nfc_cards(user_id) WHERE user_id IS NOT NULL AND status = 'active';

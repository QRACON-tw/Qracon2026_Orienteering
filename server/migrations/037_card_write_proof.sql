-- NTAG write proof: written_at = the writer reported a successful write, verified_at = the physical card was
-- read back. kind separates printed QR cards from NTAG tags.
ALTER TABLE nfc_cards ADD COLUMN kind TEXT NOT NULL DEFAULT 'ntag' CHECK (kind IN ('ntag','qr'));
ALTER TABLE nfc_cards ADD COLUMN written_at TIMESTAMPTZ;
ALTER TABLE nfc_cards ADD COLUMN verified_at TIMESTAMPTZ;

-- Prevent any write path from marking an NFC badge as handed out before it
-- has been written.
ALTER TABLE badges
    ADD CONSTRAINT badges_handed_requires_nfc_written
    CHECK (handed_at IS NULL OR nfc_written);

-- 「餐卷」 is a separate KKTIX add-on ticket, not a person: on import it is attached to the attendee in the same
-- order (or, failing that, with the same e-mail). Lunch = ticket type with 「含餐」 (not 「不含餐」) or a voucher.
ALTER TABLE kktix_tickets ADD COLUMN lunch_voucher BOOLEAN NOT NULL DEFAULT false;
UPDATE config SET value = to_jsonb('2026-12-13T17:00:00+08:00'::text) WHERE key = 'scoring.cutoff_at';

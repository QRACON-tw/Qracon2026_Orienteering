-- Nickname from the KKTIX export (聯絡人 暱稱) or set by admins. Wherever an attendee is shown to the public
-- (game profile, lottery screen, results), a non-empty nickname is shown instead of the real name.
ALTER TABLE users ADD COLUMN nickname TEXT NOT NULL DEFAULT '';

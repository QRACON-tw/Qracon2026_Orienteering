-- Crew (工作人員玩家): attendee accounts with one or more teams. They play like attendees (QXP, level, card
-- sign-in), also get staff (worker) functions, and are left out of the lottery.
ALTER TABLE users ADD COLUMN teams TEXT[] NOT NULL DEFAULT '{}';
-- Super admin: the only account that may write NFC cards; may also sign in with its card.
ALTER TABLE users ADD COLUMN is_super BOOLEAN NOT NULL DEFAULT false;

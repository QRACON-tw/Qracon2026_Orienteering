-- Lunch voucher override set from the admin (已領取／未領取／無餐券). NULL = follow the ticket type:
-- a ticket type containing 「不含餐」 has no voucher, everything else has one.
ALTER TABLE users ADD COLUMN lunch_eligible BOOLEAN;

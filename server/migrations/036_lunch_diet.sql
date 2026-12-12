-- Lunch box preference collected at reception: meat or vegetarian.
ALTER TABLE users ADD COLUMN diet TEXT CHECK (diet IN ('meat','veg'));

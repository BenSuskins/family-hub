-- +goose Up
-- Amounts are in pence. An empty user_id means everyone in bill_people shares the bill.
-- due is the day of the month for a monthly bill and the month for a yearly one. 0 means not set.
CREATE TABLE bills (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    amount_pence INTEGER NOT NULL CHECK (amount_pence > 0),
    period TEXT NOT NULL CHECK (period IN ('monthly', 'yearly')),
    due INTEGER NOT NULL DEFAULT 0,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL
);

-- The people who pay the household's bills. share is a percentage, used only by the custom split.
CREATE TABLE bill_people (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    pay_pence INTEGER NOT NULL CHECK (pay_pence >= 0),
    period TEXT NOT NULL CHECK (period IN ('monthly', 'yearly')),
    share INTEGER NOT NULL DEFAULT 0 CHECK (share BETWEEN 0 AND 100)
);

-- +goose Down
DELETE FROM settings WHERE key = 'bill_split';
DROP TABLE bill_people;
DROP TABLE bills;

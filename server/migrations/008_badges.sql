-- Stable opaque NFC badge tokens are issued with attendee accounts. Final
-- settlement fields remain null until an authoritative snapshot is created.

CREATE TABLE badges (
    user_id TEXT PRIMARY KEY REFERENCES users(id),
    token TEXT NOT NULL UNIQUE CHECK (token ~ '^[0-9A-HJKMNP-TV-Z]{10}$'),
    level_final TEXT CHECK (level_final IN ('Q', 'S', 'SS', 'SSS')),
    qxp_final BIGINT CHECK (qxp_final >= 0),
    nfc_written BOOLEAN NOT NULL DEFAULT FALSE,
    handed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CHECK ((level_final IS NULL) = (qxp_final IS NULL))
);

-- Accounts imported before this migration also need stable NFC tokens. UUID v4
-- supplies cryptographic entropy; skip its fixed version bits when encoding
-- the 50-bit Crockford token. Retry only the rare unique-token collision.
DO $$
DECLARE
    missing_badges BIGINT;
BEGIN
    LOOP
        WITH attendee_entropy AS (
            SELECT u.id, uuid_send(gen_random_uuid()) AS random_bits
            FROM users AS u
            LEFT JOIN badges AS b ON b.user_id = u.id
            WHERE u.role = 'attendee' AND b.user_id IS NULL
        ), token_symbols AS (
            SELECT attendee.id,
                   token_positions.token_position,
                   SUM(
                       get_bit(
                           attendee.random_bits,
                           CASE
                               WHEN token_positions.token_position * 5 + token_bits.bit_position < 48
                                   THEN token_positions.token_position * 5 + token_bits.bit_position
                               ELSE token_positions.token_position * 5 + token_bits.bit_position + 4
                           END
                       ) * (1 << (4 - token_bits.bit_position))
                   )::INTEGER AS symbol_value
            FROM attendee_entropy AS attendee
            CROSS JOIN generate_series(0, 9) AS token_positions(token_position)
            CROSS JOIN generate_series(0, 4) AS token_bits(bit_position)
            GROUP BY attendee.id, token_positions.token_position
        ), generated_tokens AS (
            SELECT id,
                   string_agg(
                       substr('0123456789ABCDEFGHJKMNPQRSTVWXYZ', symbol_value + 1, 1),
                       '' ORDER BY token_position
                   ) AS token
            FROM token_symbols
            GROUP BY id
        )
        INSERT INTO badges (user_id, token)
        SELECT id, token FROM generated_tokens
        ON CONFLICT (token) DO NOTHING;

        SELECT COUNT(*) INTO missing_badges
        FROM users AS u
        LEFT JOIN badges AS b ON b.user_id = u.id
        WHERE u.role = 'attendee' AND b.user_id IS NULL;

        EXIT WHEN missing_badges = 0;
    END LOOP;
END
$$;

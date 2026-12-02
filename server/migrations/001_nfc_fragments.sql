-- NFC fragment collection only. This is separate from the D-13 NFC charm
-- token table and does not change QXP, level, lottery-ticket, or settlement data.

CREATE TABLE nfc_fragment_definitions (
    id SMALLINT PRIMARY KEY CHECK (id BETWEEN 1 AND 13)
);

INSERT INTO nfc_fragment_definitions (id)
SELECT generate_series(1, 13)::SMALLINT
ON CONFLICT (id) DO NOTHING;

CREATE TABLE user_nfc_fragment_acquisitions (
    user_id TEXT NOT NULL REFERENCES users(id),
    fragment_id SMALLINT NOT NULL REFERENCES nfc_fragment_definitions(id),
    acquisition_method TEXT NOT NULL CHECK (acquisition_method = 'nfc'),
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (user_id, fragment_id)
);

CREATE TABLE user_nfc_collection_rewards (
    user_id TEXT NOT NULL REFERENCES users(id),
    reward_id TEXT NOT NULL CHECK (reward_id IN ('nfc-collector', 'nfc-full-set')),
    acquisition_method TEXT NOT NULL,
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (user_id, reward_id),
    CHECK (
        (reward_id = 'nfc-collector' AND acquisition_method = 'nfc_fragments_11_of_13')
        OR
        (reward_id = 'nfc-full-set' AND acquisition_method = 'nfc_fragments_13_of_13')
    )
);

-- FESL moved to Rei Nation (docs/services/ealink.md): its entitlement tables
-- go, and Rei Nation's EA accounts and personas get their GameSpy user and
-- profiles. The account profile is the account's hidden namespace 1 profile.
DROP TABLE fesl_object_inventory;
DROP TABLE fesl_game_features;

CREATE TABLE ea_users (
    account_id bigint PRIMARY KEY,
    userid bigint NOT NULL UNIQUE REFERENCES users (id),
    profileid bigint NOT NULL UNIQUE REFERENCES profiles (id),
    created timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ea_personas (
    persona_id bigint PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES ea_users (account_id),
    profileid bigint NOT NULL UNIQUE REFERENCES profiles (id),
    created timestamptz NOT NULL DEFAULT now()
);

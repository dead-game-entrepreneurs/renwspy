-- Nintendo Wi-Fi Connection console accounts (docs/services/nas.md): the NWC
-- user ID a console keeps, its GameSpy user, and a profile per game code.
CREATE TABLE nas_users (
    id bigint PRIMARY KEY,
    userid bigint NOT NULL REFERENCES users (id),
    password_hash text NOT NULL,
    created timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE nas_profiles (
    nas_userid bigint NOT NULL REFERENCES nas_users (id),
    gsbrcd text NOT NULL,
    profileid bigint NOT NULL REFERENCES profiles (id),
    created timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (nas_userid, gsbrcd)
);

-- Player clubs (GameSpy "clans"), per game; a profile is in at most one club per game.
CREATE TABLE clubs (
    gameid integer NOT NULL,
    id bigint NOT NULL,
    name text NOT NULL,
    tag integer NOT NULL DEFAULT 0,
    motto text NOT NULL DEFAULT '',
    url text NOT NULL DEFAULT '',
    created timestamptz NOT NULL DEFAULT now(),
    info_updated timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (gameid, id)
);
CREATE UNIQUE INDEX clubs_name ON clubs (gameid, lower(name));

CREATE TABLE club_members (
    gameid integer NOT NULL,
    profileid bigint NOT NULL REFERENCES profiles (id),
    clubid bigint NOT NULL,
    status integer NOT NULL,
    sponsor bigint NOT NULL DEFAULT 0,
    joined timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (gameid, profileid),
    FOREIGN KEY (gameid, clubid) REFERENCES clubs (gameid, id) ON DELETE CASCADE
);
CREATE INDEX club_members_club ON club_members (gameid, clubid);

-- The last club request handled per profile, so a repeated one is answered, not redone.
CREATE TABLE club_tasks (
    gameid integer NOT NULL,
    profileid bigint NOT NULL,
    modified timestamptz NOT NULL,
    request text NOT NULL,
    result integer NOT NULL,
    PRIMARY KEY (gameid, profileid)
);

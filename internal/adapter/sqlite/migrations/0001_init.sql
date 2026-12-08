-- Stations (static description, refreshed daily).
CREATE TABLE stations (
    id         TEXT PRIMARY KEY,
    name       TEXT    NOT NULL,
    address    TEXT    NOT NULL DEFAULT '',
    lat        REAL    NOT NULL,
    lon        REAL    NOT NULL,
    capacity   INTEGER NOT NULL,
    bonus      INTEGER NOT NULL DEFAULT 0,
    overflow   INTEGER NOT NULL DEFAULT 0,
    first_seen INTEGER NOT NULL, -- unix seconds
    last_seen  INTEGER NOT NULL
);

-- State changes only: one row when any value of a station changes.
CREATE TABLE observations (
    station_id TEXT    NOT NULL,
    ts         INTEGER NOT NULL, -- unix seconds (collection time)
    mech       INTEGER NOT NULL,
    elec       INTEGER NOT NULL,
    docks      INTEGER NOT NULL,
    disabled   INTEGER NOT NULL,
    flags      INTEGER NOT NULL,
    PRIMARY KEY (station_id, ts)
) WITHOUT ROWID;

CREATE INDEX observations_ts ON observations (ts);

-- One row per polling attempt.
CREATE TABLE collector_runs (
    ts          INTEGER PRIMARY KEY, -- unix seconds
    ok          INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    stations    INTEGER NOT NULL,
    changes     INTEGER NOT NULL,
    error       TEXT    NOT NULL DEFAULT ''
);

-- Per-minute series of one station for one local day (see docs/DATA.md §2.3).
CREATE TABLE station_day (
    station_id   TEXT    NOT NULL,
    day          TEXT    NOT NULL, -- YYYY-MM-DD, Europe/Paris
    source       TEXT    NOT NULL, -- 'live' | 'archive'
    resolution_s INTEGER NOT NULL, -- typical seconds between source samples
    series       BLOB    NOT NULL, -- zstd(columnar mech|elec|docks|disabled|flags × 1440)
    PRIMARY KEY (station_id, day, source)
) WITHOUT ROWID;

CREATE INDEX station_day_day ON station_day (day, source);

CREATE TABLE IF NOT EXISTS relgate_snapshots (
    name text PRIMARY KEY,
    policy text NOT NULL,
    tuples text NOT NULL
);

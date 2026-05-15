CREATE TABLE users_rebuild (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    current_team_id INTEGER REFERENCES teams(id),
    password_hash TEXT,
    created_at TIMESTAMP NOT NULL
);

INSERT INTO users_rebuild (id, name, email, current_team_id, password_hash, created_at)
SELECT id, name, email, current_team_id, password_hash, created_at FROM users;

DROP TABLE users;
ALTER TABLE users_rebuild RENAME TO users;

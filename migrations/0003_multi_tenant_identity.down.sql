DROP TABLE password_resets;
DROP TABLE team_invites;
DROP TABLE team_members;

CREATE TABLE users_rebuild (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL
);

INSERT INTO users_rebuild (id, name, email, created_at)
SELECT id, name, email, created_at FROM users;

DROP TABLE users;
ALTER TABLE users_rebuild RENAME TO users;

DROP TABLE teams;

CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  revision INTEGER NOT NULL,
  state TEXT NOT NULL,
  expires INTEGER NOT NULL,
  payload TEXT NOT NULL,
  png TEXT
);
CREATE INDEX sessions_expiry ON sessions(expires);

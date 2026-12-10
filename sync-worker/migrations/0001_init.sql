CREATE TABLE licenses (
  hash TEXT PRIMARY KEY,
  expires_at INTEGER NOT NULL,
  note TEXT,
  stripe_subscription TEXT,
  created_at INTEGER NOT NULL
);
CREATE INDEX licenses_subscription ON licenses (stripe_subscription);

CREATE TABLE snapshots (
  hash TEXT PRIMARY KEY,
  revision INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  envelope TEXT NOT NULL
);

CREATE TABLE pending_keys (
  session_id TEXT PRIMARY KEY,
  license_key TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE TABLE stripe_events (
  id TEXT PRIMARY KEY,
  received_at INTEGER NOT NULL
);

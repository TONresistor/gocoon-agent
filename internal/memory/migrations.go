package memory

const migration0001 = `
CREATE TABLE IF NOT EXISTS messages (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL,
  role       TEXT NOT NULL,
  content    TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_messages_user_created
  ON messages(user_id, created_at DESC);
`

const migration0002 = `
CREATE TABLE IF NOT EXISTS user_prefs (
  user_id INTEGER NOT NULL,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL,
  PRIMARY KEY (user_id, key)
);
`

const migration0003 = `
CREATE TABLE IF NOT EXISTS notes (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  tags       TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notes_updated ON notes(updated_at DESC);
`

const migration0004 = `
CREATE TABLE IF NOT EXISTS pending_actions (
  chat_id     INTEGER NOT NULL,
  message_id  INTEGER NOT NULL,
  button_data TEXT NOT NULL,
  tool_name   TEXT NOT NULL,
  tool_args   TEXT NOT NULL,
  created_at  INTEGER NOT NULL,
  PRIMARY KEY (chat_id, message_id, button_data)
);
CREATE INDEX IF NOT EXISTS idx_pending_actions_created ON pending_actions(created_at);
`

const migration0005 = `
CREATE TABLE IF NOT EXISTS pending_inline_actions (
  inline_message_id TEXT NOT NULL,
  button_data       TEXT NOT NULL,
  tool_name         TEXT NOT NULL,
  tool_args         TEXT NOT NULL,
  created_at        INTEGER NOT NULL,
  PRIMARY KEY (inline_message_id, button_data)
);
CREATE INDEX IF NOT EXISTS idx_pending_inline_actions_created ON pending_inline_actions(created_at);
`

const migration0006 = `
CREATE INDEX IF NOT EXISTS idx_messages_session_created
  ON messages(session_key, created_at, id);
`

const migration0007 = `
DROP INDEX IF EXISTS idx_messages_user_created;
`

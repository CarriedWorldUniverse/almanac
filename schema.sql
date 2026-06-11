-- almanac schema — the configuration & internal-secrets pillar.
--
-- Org isolation is structural: every table is keyed by (org, ...) and every
-- query filters WHERE org = ?. There is no cross-org path; `_global` is an
-- org-local global layer, not a shared one.
--
-- The schema is applied idempotently on every boot (see schema.go), so all
-- CREATEs use IF NOT EXISTS and migrations are ALTER TABLE ADD COLUMN.

-- config_items — current value of each plain Parameter. PRIMARY KEY(org, path)
-- gives one live row per path; history lives in config_history.
CREATE TABLE IF NOT EXISTS config_items (
    org        TEXT    NOT NULL,
    path       TEXT    NOT NULL,
    value      TEXT    NOT NULL,
    is_secret  INTEGER NOT NULL DEFAULT 0, -- always 0 here; secrets live in secret_items
    version    INTEGER NOT NULL DEFAULT 1,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL,
    writer     TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (org, path)
);

CREATE INDEX IF NOT EXISTS idx_config_items_org ON config_items (org);

-- config_history — append-only; one row per write (version increments).
CREATE TABLE IF NOT EXISTS config_history (
    org     TEXT    NOT NULL,
    path    TEXT    NOT NULL,
    version INTEGER NOT NULL,
    value   TEXT    NOT NULL,
    writer  TEXT    NOT NULL DEFAULT '',
    at      TEXT    NOT NULL,
    PRIMARY KEY (org, path, version)
);

-- secret_items — sealed SecureParameters. The plaintext is NEVER stored;
-- sealed_value_b64 is the base64 casket envelope, keyref_b64 the base64 of the
-- opaque 16-byte casket KeyRef. PRIMARY KEY(org, path) — one live row per path.
CREATE TABLE IF NOT EXISTS secret_items (
    org              TEXT    NOT NULL,
    path             TEXT    NOT NULL,
    sealed_value_b64 TEXT    NOT NULL,
    keyref_b64       TEXT    NOT NULL,
    version          INTEGER NOT NULL DEFAULT 1,
    created_at       TEXT    NOT NULL,
    updated_at       TEXT    NOT NULL,
    writer           TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (org, path)
);

CREATE INDEX IF NOT EXISTS idx_secret_items_org ON secret_items (org);

-- org_seeds — per-org base seed used to derive per-secret keys (§4). For M1
-- this is a configured seed (admin/bootstrap-provisioned or deploy-provided);
-- the herald-backed DeriveOrgKey path is the documented TODO (see crypto.go).
CREATE TABLE IF NOT EXISTS org_seeds (
    org     TEXT NOT NULL PRIMARY KEY,
    seed_b64 TEXT NOT NULL,
    created_at TEXT NOT NULL
);

-- audit_log — local audit of writes and secret-reads. The ledger-emit path
-- (audit events to the ledger pillar) is a documented follow-up (M2+).
CREATE TABLE IF NOT EXISTS audit_log (
    id     INTEGER PRIMARY KEY AUTOINCREMENT,
    org    TEXT NOT NULL,
    actor  TEXT NOT NULL,
    event  TEXT NOT NULL, -- e.g. config.set, config.delete, secret.set, secret.read
    path   TEXT NOT NULL,
    status TEXT NOT NULL, -- ok | denied | error
    reason TEXT NOT NULL DEFAULT '',
    at     TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_log_org ON audit_log (org, at);

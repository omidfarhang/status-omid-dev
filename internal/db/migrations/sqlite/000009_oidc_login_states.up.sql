-- Short-lived OIDC login state/nonce shared across HA replicas.

CREATE TABLE oidc_login_states (
    state TEXT PRIMARY KEY,
    nonce TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX oidc_login_states_expires_at_idx ON oidc_login_states(expires_at);

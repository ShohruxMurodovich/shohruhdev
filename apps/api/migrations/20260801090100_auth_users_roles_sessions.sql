-- Users, roles, and refresh-token sessions.
--
-- +goose Up

-- ---------------------------------------------------------------------------
-- roles
--
-- A lookup table, not an enum: an admin can define new roles at runtime, and a
-- migration per role would be absurd. permissions is a text[] rather than a join
-- table because the set is small, always read whole, and never queried by
-- individual permission.
-- ---------------------------------------------------------------------------
CREATE TABLE roles (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        citext NOT NULL,
    description text   NOT NULL DEFAULT '',
    permissions text[] NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT roles_name_unique UNIQUE (name),
    CONSTRAINT roles_name_not_blank CHECK (length(trim(name::text)) > 0)
);
SELECT attach_updated_at('roles');

-- ---------------------------------------------------------------------------
-- users
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         citext NOT NULL,
    name          text   NOT NULL DEFAULT '',
    avatar_url    text   NOT NULL DEFAULT '',

    -- Empty for OAuth-only accounts. bcrypt output is always 60 chars, so the
    -- CHECK catches a plaintext password written here by mistake — a bug worth
    -- failing loudly rather than storing.
    password_hash text NOT NULL DEFAULT '',

    github_id text,
    google_id text,

    is_active     boolean NOT NULL DEFAULT true,
    last_login_at timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    CONSTRAINT users_password_hash_shape CHECK (
        password_hash = '' OR length(password_hash) = 60
    ),
    -- An account with no password and no OAuth identity can never authenticate.
    -- Such a row is always a bug, so the database refuses it.
    CONSTRAINT users_has_credential CHECK (
        password_hash <> '' OR github_id IS NOT NULL OR google_id IS NOT NULL
    )
);
SELECT attach_updated_at('users');

-- PARTIAL unique indexes, scoped to live rows.
--
-- This is the single most important pattern in the schema. A plain UNIQUE on
-- email plus soft delete means deleting alice@example.com permanently blocks that
-- address from ever being reused, because the soft-deleted row still occupies the
-- index. Scoping to `WHERE deleted_at IS NULL` fixes that — and it is why unique
-- indexes are declared here in SQL and never with a GORM `uniqueIndex` tag.
CREATE UNIQUE INDEX users_email_live_unique
    ON users (email) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX users_github_id_live_unique
    ON users (github_id) WHERE deleted_at IS NULL AND github_id IS NOT NULL;
CREATE UNIQUE INDEX users_google_id_live_unique
    ON users (google_id) WHERE deleted_at IS NULL AND google_id IS NOT NULL;

CREATE INDEX users_active_idx ON users (is_active) WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------------------
-- user_roles
-- ---------------------------------------------------------------------------
CREATE TABLE user_roles (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id    uuid NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
    granted_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, role_id)
);

-- ON DELETE RESTRICT on role_id is deliberate: deleting a role that users still
-- hold would silently strip their permissions. The admin must reassign first.

CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);

-- ---------------------------------------------------------------------------
-- sessions
--
-- One row per issued refresh token — effectively one logged-in device.
--
-- Hard-deleted, never soft-deleted. A revoked session must actually stop working,
-- and a row that still exists is a row some future query will forget to filter.
-- ---------------------------------------------------------------------------
CREATE TABLE sessions (
    id      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,

    -- SHA-256 hex of the refresh token. The raw token is never stored, so a
    -- database leak does not hand an attacker a set of live sessions.
    token_hash char(64) NOT NULL,

    -- Groups every token in one rotation lineage. Reuse detection revokes by
    -- family: if a consumed token reappears it has leaked, and revoking only
    -- that token would leave the attacker's already-rotated copy working.
    family_id uuid NOT NULL,

    user_agent text NOT NULL DEFAULT '',
    ip         inet,

    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,

    -- Set when a refresh consumes this token. A second presentation of a used
    -- token is the reuse signal.
    used_at timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash)
);
SELECT attach_updated_at('sessions');

CREATE INDEX sessions_user_id_idx   ON sessions (user_id);
CREATE INDEX sessions_family_id_idx ON sessions (family_id);

-- Supports the periodic expiry sweep. Partial, because the sweep only ever looks
-- at rows that are not already revoked — indexing the rest wastes space on a
-- table that churns constantly.
CREATE INDEX sessions_expires_at_idx
    ON sessions (expires_at) WHERE revoked_at IS NULL;

-- Fast lookup of a user's live sessions for the "active devices" screen.
CREATE INDEX sessions_active_idx
    ON sessions (user_id, expires_at)
    WHERE revoked_at IS NULL AND used_at IS NULL;

-- ---------------------------------------------------------------------------
-- Seed the three built-in roles.
--
-- Seeded in the migration rather than a seed script because the application
-- references these names in code (domain.RoleAdmin and friends). A deployment
-- without them is broken, not merely empty.
-- ---------------------------------------------------------------------------
INSERT INTO roles (name, description, permissions) VALUES
    ('admin',  'Full access to every resource and setting.', ARRAY['*']),
    ('editor', 'Create and edit content; cannot manage users or settings.',
        ARRAY[
            'projects:read', 'projects:write',
            'blog:read', 'blog:write',
            'media:read', 'media:write',
            'comments:read', 'comments:moderate',
            'profile:read', 'profile:write',
            'messages:read'
        ]),
    ('viewer', 'Read-only access to the admin panel.',
        ARRAY[
            'projects:read', 'blog:read', 'media:read',
            'comments:read', 'profile:read', 'messages:read',
            'analytics:read'
        ]);

-- +goose Down
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS roles;

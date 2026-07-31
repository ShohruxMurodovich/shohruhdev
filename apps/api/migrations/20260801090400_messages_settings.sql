-- Contact-form messages and editable settings.
--
-- +goose Up

-- ---------------------------------------------------------------------------
-- messages
-- ---------------------------------------------------------------------------
CREATE TABLE messages (
    id      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name    text   NOT NULL,
    email   citext NOT NULL,
    subject text   NOT NULL DEFAULT '',
    body    text   NOT NULL,

    company text NOT NULL DEFAULT '',
    budget  text NOT NULL DEFAULT '',

    status message_status NOT NULL DEFAULT 'new',

    -- Heuristic score, 0–100. Stored rather than acted on destructively: a
    -- personal contact form gets a handful of messages a day, so reviewing a
    -- false positive is trivial while silently discarding a real enquiry is not.
    spam_score  integer NOT NULL DEFAULT 0,
    spam_reason text NOT NULL DEFAULT '',

    ip_hash    char(64) NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',
    referrer   text NOT NULL DEFAULT '',

    -- A message can persist successfully while SMTP fails. Conflating the two
    -- loses enquiries silently, so delivery is tracked separately from storage.
    email_sent  boolean NOT NULL DEFAULT false,
    email_error text NOT NULL DEFAULT '',

    notes text NOT NULL DEFAULT '',

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    CONSTRAINT messages_name_not_blank CHECK (length(trim(name)) > 0),
    CONSTRAINT messages_body_not_blank CHECK (length(trim(body)) > 0),
    CONSTRAINT messages_spam_score_range CHECK (spam_score BETWEEN 0 AND 100),
    -- A crude email shape check. Deliberately permissive: the only real
    -- validation is delivery, and over-strict patterns reject valid addresses
    -- far more often than they catch typos.
    CONSTRAINT messages_email_shape CHECK (email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$')
);
SELECT attach_updated_at('messages');

-- The inbox: newest first, spam excluded.
CREATE INDEX messages_inbox_idx
    ON messages (created_at DESC)
    WHERE deleted_at IS NULL AND status <> 'spam';

CREATE INDEX messages_status_idx ON messages (status, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX messages_unread_idx
    ON messages (created_at DESC) WHERE deleted_at IS NULL AND status = 'new';

-- Per-sender rate limiting, complementing the per-IP middleware.
CREATE INDEX messages_ip_hash_recent_idx
    ON messages (ip_hash, created_at DESC) WHERE ip_hash <> '';

-- Full-text search over the inbox, so an old enquiry is findable by content.
CREATE INDEX messages_search_idx ON messages
    USING GIN (to_tsvector('english', name || ' ' || subject || ' ' || body));

-- ---------------------------------------------------------------------------
-- settings
--
-- Content an editor may change at will. Anything that changes *behaviour* —
-- secrets, connection strings, feature switches that could break the site — lives
-- in environment config instead, because a bad value here must be survivable.
-- ---------------------------------------------------------------------------
CREATE TABLE settings (
    id    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key   text NOT NULL,
    value text NOT NULL DEFAULT '',
    kind  text NOT NULL DEFAULT 'string',

    "group"     text NOT NULL DEFAULT 'general',
    label       text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    sort_order  integer NOT NULL DEFAULT 0,

    -- Defaults false: a newly added setting is private until someone
    -- deliberately publishes it. That is the safe direction for a mistake — the
    -- alternative leaks a value nobody meant to expose.
    is_public boolean NOT NULL DEFAULT false,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT settings_key_unique UNIQUE (key),
    CONSTRAINT settings_key_not_blank CHECK (length(trim(key)) > 0),
    CONSTRAINT settings_kind_valid CHECK (
        kind IN ('string', 'text', 'number', 'boolean', 'json', 'image', 'url', 'color')
    )
);
SELECT attach_updated_at('settings');

CREATE INDEX settings_group_idx ON settings ("group", sort_order);
CREATE INDEX settings_public_idx ON settings (key) WHERE is_public;

-- +goose Down
DROP TABLE IF EXISTS settings;
DROP TABLE IF EXISTS messages;

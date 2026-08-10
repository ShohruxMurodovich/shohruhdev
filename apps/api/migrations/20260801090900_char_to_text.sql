-- +goose Up

-- ---------------------------------------------------------------------------
-- character(n) → text
--
-- ── WHY THIS MIGRATION EXISTS ──
--
-- `char(n)` is BLANK-PADDED. Storing '' in a char(64) column writes 64 spaces,
-- and octet_length() on the result is 64, not 0.
--
-- Inside SQL that is invisible: the bpchar comparison operators ignore trailing
-- spaces, so `checksum = ''` is TRUE and every WHERE clause and partial index
-- behaves exactly as written. The asymmetry is at the driver boundary — Go
-- receives the padded value, so `checksum != ""` is TRUE for a column the
-- database considers empty.
--
-- That broke media verification silently and completely. The media use case uses
-- an empty checksum as its "upload not yet verified" marker; every freshly
-- created row came back from the database with 64 spaces in it, so
-- CompleteUpload took its already-verified early return, skipped the content
-- sniff entirely, and reported an unverified upload as done — with no dimensions,
-- no placeholder, and no type check ever performed. The endpoint answered 200.
--
-- It was found by an end-to-end upload that returned width 0, height 0.
--
-- Postgres's own documentation is unambiguous here: character(n) has no
-- performance advantage over text and is "the slowest of the three" once padding
-- is accounted for. There is no reason to keep it.
--
-- The CHECK constraints preserve what char(n) was being used to express — a
-- SHA-256 is exactly 64 hex characters, a country code exactly two — while
-- allowing the empty string, which is the "not set" state each of these columns
-- genuinely has. That is a stronger guarantee than char(n) ever gave: char(64)
-- would happily store "hello", padded.
-- ---------------------------------------------------------------------------

-- Existing padded values must be trimmed, or every row keeps its spaces as real
-- characters once the type no longer ignores them. USING is what makes this one
-- statement rather than an ALTER followed by an UPDATE.
ALTER TABLE media
    ALTER COLUMN checksum TYPE text USING rtrim(checksum);

ALTER TABLE media
    ADD CONSTRAINT media_checksum_shape
    CHECK (checksum = '' OR checksum ~ '^[0-9a-f]{64}$');

ALTER TABLE sessions
    ALTER COLUMN token_hash TYPE text USING rtrim(token_hash);

ALTER TABLE sessions
    ADD CONSTRAINT sessions_token_hash_shape
    CHECK (token_hash ~ '^[0-9a-f]{64}$');

ALTER TABLE comments
    ALTER COLUMN ip_hash TYPE text USING rtrim(ip_hash);

ALTER TABLE comments
    ADD CONSTRAINT comments_ip_hash_shape
    CHECK (ip_hash = '' OR ip_hash ~ '^[0-9a-f]{64}$');

ALTER TABLE messages
    ALTER COLUMN ip_hash TYPE text USING rtrim(ip_hash);

ALTER TABLE messages
    ADD CONSTRAINT messages_ip_hash_shape
    CHECK (ip_hash = '' OR ip_hash ~ '^[0-9a-f]{64}$');

-- The analytics table is PARTITIONED. Altering the parent's column type cascades
-- to every existing partition, and future partitions inherit from the parent, so
-- one statement per column covers all of them.
--
-- session_hash matters most: its index is partial on `session_hash <> ''`, and
-- the bounce-rate query filters on the same predicate. Both were correct in SQL,
-- and both would have become wrong the moment somebody moved that filter into Go.
ALTER TABLE analytics_events
    ALTER COLUMN visitor_hash TYPE text USING rtrim(visitor_hash);
ALTER TABLE analytics_events
    ALTER COLUMN session_hash TYPE text USING rtrim(session_hash);
ALTER TABLE analytics_events
    ALTER COLUMN country TYPE text USING rtrim(country);

ALTER TABLE analytics_events
    ADD CONSTRAINT analytics_visitor_hash_shape
    CHECK (visitor_hash ~ '^[0-9a-f]{64}$');
ALTER TABLE analytics_events
    ADD CONSTRAINT analytics_session_hash_shape
    CHECK (session_hash = '' OR session_hash ~ '^[0-9a-f]{64}$');
ALTER TABLE analytics_events
    ADD CONSTRAINT analytics_country_shape
    CHECK (country = '' OR country ~ '^[A-Z0-9]{2}$');

-- ---------------------------------------------------------------------------
-- Repair the rows this bug already produced.
--
-- Any media row created before the fix was marked verified without ever being
-- read back. Resetting the checksum of every row that has no measured dimensions
-- puts them back into the pending state, so the next CompleteUpload actually
-- performs the content check.
--
-- Scoped to images with no dimensions rather than to every row: a document has
-- no dimensions legitimately, and a verified image always has both.
-- ---------------------------------------------------------------------------
UPDATE media
SET checksum = ''
WHERE kind = 'image' AND width = 0 AND height = 0;

-- +goose Down

ALTER TABLE media DROP CONSTRAINT IF EXISTS media_checksum_shape;
ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_token_hash_shape;
ALTER TABLE comments DROP CONSTRAINT IF EXISTS comments_ip_hash_shape;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_ip_hash_shape;
ALTER TABLE analytics_events DROP CONSTRAINT IF EXISTS analytics_visitor_hash_shape;
ALTER TABLE analytics_events DROP CONSTRAINT IF EXISTS analytics_session_hash_shape;
ALTER TABLE analytics_events DROP CONSTRAINT IF EXISTS analytics_country_shape;

ALTER TABLE media ALTER COLUMN checksum TYPE char(64);
ALTER TABLE sessions ALTER COLUMN token_hash TYPE char(64);
ALTER TABLE comments ALTER COLUMN ip_hash TYPE char(64);
ALTER TABLE messages ALTER COLUMN ip_hash TYPE char(64);
ALTER TABLE analytics_events ALTER COLUMN visitor_hash TYPE char(64);
ALTER TABLE analytics_events ALTER COLUMN session_hash TYPE char(64);
ALTER TABLE analytics_events ALTER COLUMN country TYPE char(2);

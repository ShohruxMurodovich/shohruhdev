-- Cookieless, PII-free analytics, range-partitioned by month.
--
-- +goose Up

-- ---------------------------------------------------------------------------
-- analytics_events
--
-- Two design decisions worth understanding before changing anything here.
--
-- 1. No PII, by construction. There is no visitor ID, no IP column, no
--    fingerprint — only visitor_hash, which is sha256(daily_salt + date + ip +
--    user_agent). The salt rotates daily, so within a day the hash distinguishes
--    visitors well enough to count them, and across days it cannot correlate
--    anyone. There is nothing here to leak and nothing to subpoena, which is a
--    far stronger position than a privacy policy promising not to look.
--
-- 2. Partitioned by month. Retention is enforced by DROP PARTITION, which is a
--    metadata operation, versus a DELETE across tens of millions of rows that
--    would take locks, generate enormous WAL, and leave the table bloated until
--    a VACUUM FULL nobody wants to run on a live system.
--
-- Note the composite primary key. A partitioned table's primary key MUST include
-- every partition-key column, so it is (id, occurred_at) rather than (id) alone.
-- Postgres rejects the table outright otherwise.
-- ---------------------------------------------------------------------------
CREATE TABLE analytics_events (
    id   uuid NOT NULL DEFAULT gen_random_uuid(),
    kind text NOT NULL,

    -- Normalised route with dynamic segments collapsed (`/blog/:slug`). Keeping
    -- only the raw path would make every article its own cardinality bucket for
    -- no analytical gain.
    path     text NOT NULL,
    raw_path text NOT NULL DEFAULT '',

    visitor_hash char(64) NOT NULL,
    session_hash char(64) NOT NULL DEFAULT '',

    -- Host only, never the full referring URL: a full referrer can carry query
    -- parameters containing personal data from the other site.
    referrer_host text NOT NULL DEFAULT '',
    utm_source    text NOT NULL DEFAULT '',
    utm_medium    text NOT NULL DEFAULT '',
    utm_campaign  text NOT NULL DEFAULT '',

    -- Coarse on purpose: enough to distinguish mobile from desktop, not enough
    -- to fingerprint. No screen resolution, no font list, no plugin enumeration.
    device_type text NOT NULL DEFAULT '',
    os          text NOT NULL DEFAULT '',
    browser     text NOT NULL DEFAULT '',
    country     char(2) NOT NULL DEFAULT '',

    metadata    jsonb NOT NULL DEFAULT '{}',
    duration_ms integer NOT NULL DEFAULT 0,

    occurred_at timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (id, occurred_at),

    CONSTRAINT analytics_path_not_blank CHECK (length(path) > 0),
    CONSTRAINT analytics_duration_non_negative CHECK (duration_ms >= 0),
    CONSTRAINT analytics_metadata_is_object CHECK (jsonb_typeof(metadata) = 'object')
) PARTITION BY RANGE (occurred_at);

-- Indexes on the parent propagate to every partition, existing and future.
CREATE INDEX analytics_occurred_idx ON analytics_events (occurred_at DESC);
CREATE INDEX analytics_path_idx ON analytics_events (path, occurred_at DESC);
CREATE INDEX analytics_kind_idx ON analytics_events (kind, occurred_at DESC);
CREATE INDEX analytics_visitor_idx ON analytics_events (visitor_hash, occurred_at DESC);
CREATE INDEX analytics_session_idx ON analytics_events (session_hash)
    WHERE session_hash <> '';
CREATE INDEX analytics_referrer_idx ON analytics_events (referrer_host, occurred_at DESC)
    WHERE referrer_host <> '';

-- ---------------------------------------------------------------------------
-- Partition management
--
-- A DEFAULT partition is the safety net that matters most here. Without one, an
-- INSERT whose occurred_at falls outside every existing partition fails outright
-- — so a missed monthly maintenance run would turn into dropped analytics writes
-- at midnight on the 1st. With it, stray rows land somewhere valid and can be
-- migrated later.
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_analytics_partition(target date) RETURNS void AS $$
DECLARE
    start_date date := date_trunc('month', target)::date;
    end_date   date := (date_trunc('month', target) + interval '1 month')::date;
    part_name  text := format('analytics_events_%s', to_char(start_date, 'YYYY_MM'));
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class WHERE relname = part_name
    ) THEN
        RETURN;
    END IF;

    EXECUTE format(
        'CREATE TABLE %I PARTITION OF analytics_events FOR VALUES FROM (%L) TO (%L)',
        part_name, start_date, end_date
    );
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION drop_analytics_partitions_before(cutoff date) RETURNS integer AS $$
DECLARE
    part   record;
    bound  date;
    n      integer := 0;
BEGIN
    FOR part IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_inherits i ON i.inhrelid = c.oid
        JOIN pg_class p ON p.oid = i.inhparent
        WHERE p.relname = 'analytics_events'
          AND c.relname ~ '^analytics_events_[0-9]{4}_[0-9]{2}$'
    LOOP
        bound := to_date(right(part.relname, 7), 'YYYY_MM');
        IF bound < date_trunc('month', cutoff)::date THEN
            EXECUTE format('DROP TABLE IF EXISTS %I', part.relname);
            n := n + 1;
        END IF;
    END LOOP;
    RETURN n;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- The DEFAULT partition catches anything outside a defined range.
CREATE TABLE analytics_events_default PARTITION OF analytics_events DEFAULT;

-- Create partitions for the current month plus the next three, so the first
-- month-boundary crossing cannot fail even if scheduled maintenance is late.
-- +goose StatementBegin
DO $$
DECLARE
    i integer;
BEGIN
    FOR i IN 0..3 LOOP
        PERFORM ensure_analytics_partition((current_date + (i || ' months')::interval)::date);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS drop_analytics_partitions_before(date);
DROP FUNCTION IF EXISTS ensure_analytics_partition(date);
-- Dropping the parent cascades to every partition.
DROP TABLE IF EXISTS analytics_events;

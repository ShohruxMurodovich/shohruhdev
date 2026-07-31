-- Extensions, enum types, and the shared updated_at trigger.
--
-- +goose Up

-- pgcrypto: gen_random_uuid() as a safety-net column default. Primary keys are
-- generated app-side as UUIDv7 (time-ordered, so inserts stay at the right edge
-- of the B-tree); this default only covers rows created outside the application.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- citext: case-insensitive text. Used for slugs and emails so `Proctoring-UZ`
-- and `proctoring-uz` cannot both exist, without every query needing lower().
CREATE EXTENSION IF NOT EXISTS citext;

-- pg_trgm: trigram indexes for fuzzy search. Full-text search handles whole
-- words; trigrams handle the typo in "prctoring" that FTS misses entirely.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ---------------------------------------------------------------------------
-- Enums
--
-- Native ENUM only for sets the application code branches on. Anything an admin
-- edits at runtime (roles, categories, tags) is a lookup TABLE instead.
--
-- The dividing line: changing an enum is a migration plus a deploy, which is
-- correct when new code must handle the new state anyway. Changing a lookup row
-- is a POST.
-- ---------------------------------------------------------------------------

CREATE TYPE project_status AS ENUM ('draft', 'published', 'archived');
CREATE TYPE post_status    AS ENUM ('draft', 'scheduled', 'published', 'archived');
CREATE TYPE comment_status AS ENUM ('pending', 'approved', 'spam', 'rejected');
CREATE TYPE message_status AS ENUM ('new', 'read', 'replied', 'spam', 'archived');
CREATE TYPE media_kind     AS ENUM ('image', 'video', 'document', 'other');
CREATE TYPE category_kind  AS ENUM ('project', 'blog');
CREATE TYPE content_format AS ENUM ('markdown', 'mdx');
CREATE TYPE content_source AS ENUM ('database', 'file');
CREATE TYPE timeline_kind  AS ENUM ('work', 'education', 'achievement', 'project', 'certificate');

-- ---------------------------------------------------------------------------
-- updated_at trigger
--
-- GORM maintains updated_at on its own writes, so why a trigger as well?
-- Because raw-SQL migrations, psql sessions and any future service writing to
-- this database all bypass GORM's hooks. A column that is only *sometimes*
-- accurate is worse than one that is always accurate, since nobody knows which
-- rows to trust.
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Helper to attach the trigger, so each table needs one line instead of five.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION attach_updated_at(target_table regclass) RETURNS void AS $$
BEGIN
    EXECUTE format(
        'CREATE TRIGGER trg_set_updated_at BEFORE UPDATE ON %s
         FOR EACH ROW EXECUTE FUNCTION set_updated_at()',
        target_table
    );
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- ---------------------------------------------------------------------------
-- Slug validation
--
-- Slugs appear in URLs, so the constraint lives in the database rather than only
-- in application validation. Anything that writes a row — a migration, a seed
-- script, a future service — gets the same guarantee.
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION is_valid_slug(candidate citext) RETURNS boolean AS $$
BEGIN
    -- Lowercase alphanumerics separated by single hyphens. No leading, trailing
    -- or doubled hyphens, which would produce ugly or ambiguous URLs.
    RETURN candidate ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(candidate) BETWEEN 1 AND 200;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS is_valid_slug(citext);
DROP FUNCTION IF EXISTS attach_updated_at(regclass);
DROP FUNCTION IF EXISTS set_updated_at();

DROP TYPE IF EXISTS timeline_kind;
DROP TYPE IF EXISTS content_source;
DROP TYPE IF EXISTS content_format;
DROP TYPE IF EXISTS category_kind;
DROP TYPE IF EXISTS media_kind;
DROP TYPE IF EXISTS message_status;
DROP TYPE IF EXISTS comment_status;
DROP TYPE IF EXISTS post_status;
DROP TYPE IF EXISTS project_status;

-- Extensions are deliberately left installed. They are database-wide and may be
-- used by something else; dropping them on a rollback is destructive beyond the
-- scope of this migration.

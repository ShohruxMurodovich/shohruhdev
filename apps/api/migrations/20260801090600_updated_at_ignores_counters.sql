-- Stop counter-only writes from advertising a content change.
--
-- The original set_updated_at() sets updated_at = now() on every UPDATE, which is
-- the usual behaviour and is wrong as soon as a table carries a counter.
-- `view_count` is incremented on every page view, so `updated_at` — the column
-- that feeds <lastmod> in sitemap.xml, the ETag, and cache invalidation — would
-- advance every time anybody looked at a page. Search engines would be told the
-- content changed constantly, and lastmod would carry no information at all.
--
-- The fix compares the two row versions with the counter columns removed. A pure
-- counter bump carries the old timestamp forward; a real edit sets now(). Written
-- generically with to_jsonb so it stays correct for all 15 tables that share this
-- trigger, including the ones that have no counters — deleting a key that is not
-- present is a no-op.
--
-- Cost: two to_jsonb conversions per UPDATE. Negligible here, where updates are
-- rare and views are the only frequent write. If view counting ever becomes hot
-- enough to matter, it moves to a Redis counter with a periodic flush, and then
-- this comparison stops being on the hot path entirely.
--
-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
DECLARE
    old_content jsonb;
    new_content jsonb;
BEGIN
    -- updated_at itself is excluded, or the comparison would never match.
    old_content := to_jsonb(OLD) - 'view_count' - 'comment_count' - 'updated_at';
    new_content := to_jsonb(NEW) - 'view_count' - 'comment_count' - 'updated_at';

    IF old_content = new_content THEN
        -- Counter-only write: preserve the content timestamp.
        NEW.updated_at = OLD.updated_at;
    ELSE
        NEW.updated_at = now();
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

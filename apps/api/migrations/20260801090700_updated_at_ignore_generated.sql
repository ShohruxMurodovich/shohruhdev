-- Fix set_updated_at(): exclude generated columns from the comparison.
--
-- The previous migration compared OLD and NEW with the counter columns removed, so
-- that a page view would not advance updated_at and corrupt <lastmod> in sitemap.xml.
-- It did not work, for a reason that is not obvious and is worth recording.
--
-- STORED generated columns are computed AFTER before-row triggers run. Inside a
-- BEFORE UPDATE trigger, OLD.search_vector holds the stored value while
-- NEW.search_vector is still NULL — so `to_jsonb(OLD) <> to_jsonb(NEW)` was true on
-- every update of any table carrying a generated column, and the guard never fired.
--
-- Verified rather than assumed: an instrumented copy of the trigger reported
--   DIFFERS: search_vector | old="'000':25B '10':24B … | new=null
-- on a view_count-only UPDATE.
--
-- Excluding search_vector is safe and loses nothing. It is derived deterministically
-- from title, summary, company, problem, solution and challenges — all of which stay
-- in the comparison — so if the content changed, the diff already catches it. The
-- generated column can only ever agree with the columns it is generated from.
--
-- If a future migration adds another generated column, add it to the exclusion list
-- here, or this guard will silently stop working again.
--
-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
DECLARE
    old_content jsonb;
    new_content jsonb;
BEGIN
    -- Excluded, and why:
    --   view_count, comment_count  counters; a bump is not a content change
    --   updated_at                 the column being decided; including it never matches
    --   search_vector              GENERATED, and NULL in NEW inside a BEFORE trigger
    old_content := to_jsonb(OLD)
        - 'view_count' - 'comment_count' - 'updated_at' - 'search_vector';
    new_content := to_jsonb(NEW)
        - 'view_count' - 'comment_count' - 'updated_at' - 'search_vector';

    IF old_content = new_content THEN
        -- Counter-only write: carry the content timestamp forward.
        NEW.updated_at = OLD.updated_at;
    ELSE
        NEW.updated_at = now();
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down

-- Reverts to the previous, non-working comparison rather than all the way to the
-- unconditional version, so a rollback lands on the state this migration replaced.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
DECLARE
    old_content jsonb;
    new_content jsonb;
BEGIN
    old_content := to_jsonb(OLD) - 'view_count' - 'comment_count' - 'updated_at';
    new_content := to_jsonb(NEW) - 'view_count' - 'comment_count' - 'updated_at';

    IF old_content = new_content THEN
        NEW.updated_at = OLD.updated_at;
    ELSE
        NEW.updated_at = now();
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- categories.item_count was declared in 20260801090200 and never maintained.
--
-- It is exposed on the wire as `count` on every category, so the projects filter
-- bar has been rendering "FinTech 0" since it shipped — a number that is not
-- merely stale but has never once been right. Found while adding the blog filter
-- bar, which reads the same field.
--
-- A trigger rather than application code, for the reason already recorded on
-- refresh_tag_post_count in 20260801090200: content is written from the admin
-- panel, the MDX sync and the seed command, and a counter maintained in two of
-- those three places is worse than no counter at all, because it looks reliable.
--
-- The count is of PUBLIC items only — published and not soft-deleted — because
-- this number appears next to a filter a visitor can click. A category advertising
-- three items that resolves to one is a worse experience than one that says
-- nothing.

-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refresh_category_item_count() RETURNS trigger AS $$
DECLARE
    -- The content table to count. Passed as a trigger argument so projects and
    -- blog_posts share one function; both have category_id, status and
    -- deleted_at, and both use 'published' as the public state.
    --
    -- TG_ARGV comes from the CREATE TRIGGER statements below — our own SQL, never
    -- user input — but format's %I is used anyway, because a dynamic identifier
    -- built by string concatenation is a habit worth not having.
    source_table text := TG_ARGV[0];
    affected     uuid[];
    target       uuid;
BEGIN
    -- Both the old and the new category are recomputed. Moving a project from
    -- FinTech to EdTech has to decrement one and increment the other, and a
    -- trigger that only looked at NEW would leave FinTech permanently overstated.
    affected := ARRAY(
        SELECT DISTINCT id FROM unnest(ARRAY[
            CASE WHEN TG_OP <> 'INSERT' THEN OLD.category_id END,
            CASE WHEN TG_OP <> 'DELETE' THEN NEW.category_id END
        ]) AS id
        WHERE id IS NOT NULL
    );

    FOREACH target IN ARRAY affected LOOP
        -- Recounted from scratch rather than incremented. An increment is one
        -- missed edge case away from drifting permanently, and it can never
        -- recover; a recount is self-healing and costs an indexed aggregate over
        -- a handful of rows.
        EXECUTE format(
            'UPDATE categories SET item_count = (
                 SELECT count(*) FROM %I
                 WHERE category_id = $1
                   AND deleted_at IS NULL
                   AND status = ''published''
             ) WHERE id = $1',
            source_table
        ) USING target;
    END LOOP;

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- UPDATE OF names every column that can change the answer. Without status and
-- deleted_at in that list, publishing a draft or restoring a deleted row would
-- leave the count behind — the same class of bug the comment-count trigger avoids
-- by watching its own status column.
CREATE TRIGGER trg_projects_category_count
    AFTER INSERT OR DELETE OR UPDATE OF category_id, status, deleted_at ON projects
    FOR EACH ROW EXECUTE FUNCTION refresh_category_item_count('projects');

CREATE TRIGGER trg_blog_posts_category_count
    AFTER INSERT OR DELETE OR UPDATE OF category_id, status, deleted_at ON blog_posts
    FOR EACH ROW EXECUTE FUNCTION refresh_category_item_count('blog_posts');

-- Backfill, so existing rows are correct without waiting for someone to edit
-- them. A trigger only fixes the future.
UPDATE categories c SET item_count = (
    SELECT count(*) FROM projects p
    WHERE p.category_id = c.id AND p.deleted_at IS NULL AND p.status = 'published'
) WHERE c.kind = 'project';

UPDATE categories c SET item_count = (
    SELECT count(*) FROM blog_posts b
    WHERE b.category_id = c.id AND b.deleted_at IS NULL AND b.status = 'published'
) WHERE c.kind = 'blog';

-- +goose Down
DROP TRIGGER IF EXISTS trg_blog_posts_category_count ON blog_posts;
DROP TRIGGER IF EXISTS trg_projects_category_count ON projects;
DROP FUNCTION IF EXISTS refresh_category_item_count();

-- item_count is left as it is. Zeroing it would be a data change dressed up as a
-- rollback, and the column's default is 0 anyway for anything created afterwards.

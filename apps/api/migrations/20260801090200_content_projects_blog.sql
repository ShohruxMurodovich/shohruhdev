-- Media, taxonomy, projects, blog posts, comments — plus the full-text search
-- infrastructure.
--
-- +goose Up

-- ---------------------------------------------------------------------------
-- media
--
-- Declared before projects and posts because both reference it for cover images.
-- ---------------------------------------------------------------------------
CREATE TABLE media (
    id     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key    text NOT NULL,
    bucket text NOT NULL,

    -- The client's filename, kept for display only. Object keys are built from
    -- server-controlled parts (see domain.BuildObjectKey) precisely because this
    -- value is attacker-controlled and may contain '../' or a double extension.
    original_name text NOT NULL DEFAULT '',
    mime_type     text NOT NULL,
    kind          media_kind NOT NULL,
    size_bytes    bigint NOT NULL,

    width  integer NOT NULL DEFAULT 0,
    height integer NOT NULL DEFAULT 0,

    alt     text NOT NULL DEFAULT '',
    caption text NOT NULL DEFAULT '',

    -- Tiny base64 LQIP for next/image placeholder="blur". Computed once on
    -- upload; deriving it per request would be absurd.
    blur_data_url text NOT NULL DEFAULT '',

    -- SHA-256 of the content, for upload deduplication.
    checksum char(64) NOT NULL DEFAULT '',

    uploaded_by_id uuid REFERENCES users (id) ON DELETE SET NULL,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    CONSTRAINT media_size_positive CHECK (size_bytes > 0),
    CONSTRAINT media_dimensions_non_negative CHECK (width >= 0 AND height >= 0),
    -- An image with dimensions must have both, or layout cannot reserve space
    -- and the page shifts as it loads.
    CONSTRAINT media_image_dimensions CHECK (
        kind <> 'image' OR (width > 0 AND height > 0) OR (width = 0 AND height = 0)
    )
);
SELECT attach_updated_at('media');

CREATE UNIQUE INDEX media_key_live_unique ON media (key) WHERE deleted_at IS NULL;
CREATE INDEX media_kind_idx ON media (kind) WHERE deleted_at IS NULL;
CREATE INDEX media_created_at_idx ON media (created_at DESC) WHERE deleted_at IS NULL;
-- Deduplication lookup. Partial because an empty checksum carries no information.
CREATE INDEX media_checksum_idx ON media (checksum)
    WHERE deleted_at IS NULL AND checksum <> '';

-- ---------------------------------------------------------------------------
-- categories
--
-- Scoped by kind so the project and blog taxonomies share one table without
-- their names colliding — "Backend" can exist in both.
-- ---------------------------------------------------------------------------
CREATE TABLE categories (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        citext NOT NULL,
    name        text   NOT NULL,
    description text   NOT NULL DEFAULT '',
    kind        category_kind NOT NULL,
    icon        text   NOT NULL DEFAULT '',
    sort_order  integer NOT NULL DEFAULT 0,
    item_count  integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    -- Uniqueness is per kind, not global.
    CONSTRAINT categories_kind_slug_unique UNIQUE (kind, slug),
    CONSTRAINT categories_slug_valid CHECK (is_valid_slug(slug)),
    CONSTRAINT categories_name_not_blank CHECK (length(trim(name)) > 0)
);
SELECT attach_updated_at('categories');

CREATE INDEX categories_kind_order_idx ON categories (kind, sort_order);

-- ---------------------------------------------------------------------------
-- blog_tags
-- ---------------------------------------------------------------------------
CREATE TABLE blog_tags (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       citext NOT NULL,
    name       text   NOT NULL,
    color      text   NOT NULL DEFAULT '',
    post_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT blog_tags_slug_unique UNIQUE (slug),
    CONSTRAINT blog_tags_slug_valid CHECK (is_valid_slug(slug)),
    CONSTRAINT blog_tags_name_not_blank CHECK (length(trim(name)) > 0)
);
SELECT attach_updated_at('blog_tags');

CREATE INDEX blog_tags_post_count_idx ON blog_tags (post_count DESC);

-- ---------------------------------------------------------------------------
-- projects
-- ---------------------------------------------------------------------------
CREATE TABLE projects (
    id      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug    citext NOT NULL,
    title   text   NOT NULL,
    summary text   NOT NULL DEFAULT '',

    -- Case-study body, Markdown.
    problem      text NOT NULL DEFAULT '',
    solution     text NOT NULL DEFAULT '',
    challenges   text NOT NULL DEFAULT '',
    architecture text NOT NULL DEFAULT '',

    role    text NOT NULL DEFAULT '',
    company text NOT NULL DEFAULT '',

    tech_stack text[] NOT NULL DEFAULT '{}',

    -- Outcome numbers, as [{label, value, icon}]. jsonb rather than a child
    -- table: always read whole, never queried by individual metric, and the
    -- shape is presentational.
    metrics jsonb NOT NULL DEFAULT '[]',

    category_id uuid REFERENCES categories (id) ON DELETE SET NULL,

    repo_url       text NOT NULL DEFAULT '',
    live_url       text NOT NULL DEFAULT '',
    case_study_url text NOT NULL DEFAULT '',

    cover_image_id uuid REFERENCES media (id) ON DELETE SET NULL,

    status     project_status NOT NULL DEFAULT 'draft',
    featured   boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0,

    started_at timestamptz,
    ended_at   timestamptz,

    view_count bigint NOT NULL DEFAULT 0,

    meta_title       text NOT NULL DEFAULT '',
    meta_description text NOT NULL DEFAULT '',

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    -- Generated tsvector for full-text search.
    --
    -- The two-argument to_tsvector('english', …) form is mandatory here. The
    -- one-argument version reads default_text_search_config at runtime, which
    -- makes it merely STABLE, and Postgres rejects a non-IMMUTABLE expression in
    -- a generated column. Naming the config explicitly makes it IMMUTABLE.
    --
    -- Weights: A title, B summary, C the case-study body. A query matching the
    -- title should outrank one matching a paragraph three sections down.
    search_vector tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('english', coalesce(summary, '')), 'B') ||
        setweight(to_tsvector('english', coalesce(company, '')), 'B') ||
        setweight(to_tsvector('english', coalesce(problem, '')), 'C') ||
        setweight(to_tsvector('english', coalesce(solution, '')), 'C') ||
        setweight(to_tsvector('english', coalesce(challenges, '')), 'D')
    ) STORED,

    CONSTRAINT projects_slug_valid CHECK (is_valid_slug(slug)),
    CONSTRAINT projects_title_not_blank CHECK (length(trim(title)) > 0),
    CONSTRAINT projects_dates_ordered CHECK (
        started_at IS NULL OR ended_at IS NULL OR ended_at >= started_at
    ),
    CONSTRAINT projects_metrics_is_array CHECK (jsonb_typeof(metrics) = 'array'),
    CONSTRAINT projects_view_count_non_negative CHECK (view_count >= 0)
);
SELECT attach_updated_at('projects');

CREATE UNIQUE INDEX projects_slug_live_unique ON projects (slug) WHERE deleted_at IS NULL;

CREATE INDEX projects_search_idx ON projects USING GIN (search_vector);
-- Trigram index on title for fuzzy matching, which catches the typos FTS cannot.
CREATE INDEX projects_title_trgm_idx ON projects USING GIN (title gin_trgm_ops);
-- GIN on the array so `WHERE tech_stack @> ARRAY['Go']` is indexed.
CREATE INDEX projects_tech_stack_idx ON projects USING GIN (tech_stack);

-- The public listing query: published, newest first. Partial and composite so it
-- is an index-only scan for the most-hit endpoint on the site.
CREATE INDEX projects_public_idx
    ON projects (status, sort_order, started_at DESC)
    WHERE deleted_at IS NULL AND status = 'published';

CREATE INDEX projects_featured_idx
    ON projects (sort_order)
    WHERE deleted_at IS NULL AND status = 'published' AND featured;

CREATE INDEX projects_category_idx ON projects (category_id) WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------------------
-- project_images
-- ---------------------------------------------------------------------------
CREATE TABLE project_images (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    media_id   uuid NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    caption    text NOT NULL DEFAULT '',
    -- Required for accessibility. A blank alt on a content image is a WCAG
    -- failure, so the database refuses it rather than trusting every future
    -- caller to remember.
    alt        text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT project_images_alt_not_blank CHECK (length(trim(alt)) > 0),
    CONSTRAINT project_images_unique_media UNIQUE (project_id, media_id)
);
SELECT attach_updated_at('project_images');

CREATE INDEX project_images_project_order_idx ON project_images (project_id, sort_order);

-- ---------------------------------------------------------------------------
-- blog_posts
-- ---------------------------------------------------------------------------
CREATE TABLE blog_posts (
    id      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug    citext NOT NULL,
    title   text   NOT NULL,
    excerpt text   NOT NULL DEFAULT '',
    body    text   NOT NULL DEFAULT '',

    format content_format NOT NULL DEFAULT 'markdown',
    source content_source NOT NULL DEFAULT 'database',
    file_path text NOT NULL DEFAULT '',

    author_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    category_id uuid REFERENCES categories (id) ON DELETE SET NULL,

    cover_image_id uuid REFERENCES media (id) ON DELETE SET NULL,

    status       post_status NOT NULL DEFAULT 'draft',
    published_at timestamptz,

    reading_minutes integer NOT NULL DEFAULT 0,
    view_count      bigint  NOT NULL DEFAULT 0,
    comment_count   integer NOT NULL DEFAULT 0,
    featured        boolean NOT NULL DEFAULT false,

    meta_title       text NOT NULL DEFAULT '',
    meta_description text NOT NULL DEFAULT '',

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    search_vector tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('english', coalesce(excerpt, '')), 'B') ||
        setweight(to_tsvector('english', coalesce(body, '')), 'C')
    ) STORED,

    CONSTRAINT blog_posts_slug_valid CHECK (is_valid_slug(slug)),
    CONSTRAINT blog_posts_title_not_blank CHECK (length(trim(title)) > 0),

    -- MDX is remote code execution when its source is a database row: anything
    -- that can write a row could execute JavaScript in every visitor's browser.
    -- This constraint makes that combination impossible at the storage layer,
    -- so it cannot be reintroduced by a bug in application validation.
    CONSTRAINT blog_posts_mdx_requires_file_source CHECK (
        format <> 'mdx' OR source = 'file'
    ),
    -- A file-sourced post must record where it came from.
    CONSTRAINT blog_posts_file_source_has_path CHECK (
        source <> 'file' OR length(trim(file_path)) > 0
    ),
    -- Published and scheduled posts need a timestamp; the scheduler and the
    -- public filter both depend on it.
    CONSTRAINT blog_posts_published_needs_timestamp CHECK (
        status NOT IN ('published', 'scheduled') OR published_at IS NOT NULL
    ),
    CONSTRAINT blog_posts_counts_non_negative CHECK (
        view_count >= 0 AND comment_count >= 0 AND reading_minutes >= 0
    )
);
SELECT attach_updated_at('blog_posts');

CREATE UNIQUE INDEX blog_posts_slug_live_unique ON blog_posts (slug) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX blog_posts_file_path_unique
    ON blog_posts (file_path) WHERE deleted_at IS NULL AND source = 'file';

CREATE INDEX blog_posts_search_idx ON blog_posts USING GIN (search_vector);
CREATE INDEX blog_posts_title_trgm_idx ON blog_posts USING GIN (title gin_trgm_ops);

CREATE INDEX blog_posts_public_idx
    ON blog_posts (published_at DESC)
    WHERE deleted_at IS NULL AND status = 'published';

CREATE INDEX blog_posts_featured_idx
    ON blog_posts (published_at DESC)
    WHERE deleted_at IS NULL AND status = 'published' AND featured;

-- Drives the scheduled-publish job.
CREATE INDEX blog_posts_scheduled_idx
    ON blog_posts (published_at)
    WHERE deleted_at IS NULL AND status = 'scheduled';

CREATE INDEX blog_posts_category_idx ON blog_posts (category_id) WHERE deleted_at IS NULL;
CREATE INDEX blog_posts_author_idx ON blog_posts (author_id) WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------------------
-- blog_post_tags
-- ---------------------------------------------------------------------------
CREATE TABLE blog_post_tags (
    post_id uuid NOT NULL REFERENCES blog_posts (id) ON DELETE CASCADE,
    tag_id  uuid NOT NULL REFERENCES blog_tags (id) ON DELETE CASCADE,

    PRIMARY KEY (post_id, tag_id)
);

-- Reverse lookup for "posts with tag X". The primary key covers post→tags; this
-- covers tag→posts, which the tag archive page needs.
CREATE INDEX blog_post_tags_tag_id_idx ON blog_post_tags (tag_id);

-- ---------------------------------------------------------------------------
-- comments
-- ---------------------------------------------------------------------------
CREATE TABLE comments (
    id      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id uuid NOT NULL REFERENCES blog_posts (id) ON DELETE CASCADE,

    -- One level of nesting only. Deeper threading is unreadable on mobile and
    -- invites moderation problems; the application enforces the depth and this
    -- column just carries the parent.
    parent_id uuid REFERENCES comments (id) ON DELETE CASCADE,

    author_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    guest_name  text NOT NULL DEFAULT '',
    guest_email citext NOT NULL DEFAULT '',
    guest_site  text NOT NULL DEFAULT '',

    body   text NOT NULL,
    -- Pending by default. A comment is never public until a human approves it,
    -- so the safe state has to be the default.
    status comment_status NOT NULL DEFAULT 'pending',

    -- Hashed, not stored raw: moderation needs to recognise a repeat offender,
    -- not to know anyone's address.
    ip_hash    char(64) NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,

    CONSTRAINT comments_body_not_blank CHECK (length(trim(body)) > 0),
    -- Either a logged-in author or a guest name — an anonymous comment with no
    -- attribution at all is not renderable.
    CONSTRAINT comments_has_author CHECK (
        author_id IS NOT NULL OR length(trim(guest_name)) > 0
    ),
    -- A reply cannot be its own parent.
    CONSTRAINT comments_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id)
);
SELECT attach_updated_at('comments');

CREATE INDEX comments_post_public_idx
    ON comments (post_id, created_at)
    WHERE deleted_at IS NULL AND status = 'approved';

-- The moderation queue.
CREATE INDEX comments_moderation_idx
    ON comments (status, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX comments_parent_idx ON comments (parent_id) WHERE parent_id IS NOT NULL;

-- Per-author rate limiting, on top of the per-IP middleware — one IP can host
-- many commenters, and one commenter can rotate IPs.
CREATE INDEX comments_ip_hash_recent_idx
    ON comments (ip_hash, created_at DESC) WHERE ip_hash <> '';

-- ---------------------------------------------------------------------------
-- Denormalised counter maintenance
--
-- In triggers rather than application code because posts are written from three
-- places — the admin panel, the MDX file sync, and seeds — and a counter
-- maintained in only two of them is worse than no counter at all.
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refresh_tag_post_count() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE blog_tags SET post_count = post_count + 1 WHERE id = NEW.tag_id;
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE blog_tags SET post_count = greatest(post_count - 1, 0) WHERE id = OLD.tag_id;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_blog_post_tags_count
    AFTER INSERT OR DELETE ON blog_post_tags
    FOR EACH ROW EXECUTE FUNCTION refresh_tag_post_count();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refresh_post_comment_count() RETURNS trigger AS $$
DECLARE
    target uuid;
BEGIN
    target := coalesce(NEW.post_id, OLD.post_id);
    UPDATE blog_posts SET comment_count = (
        SELECT count(*) FROM comments
        WHERE post_id = target AND status = 'approved' AND deleted_at IS NULL
    ) WHERE id = target;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Fires on status and deleted_at changes too, not just insert/delete: approving
-- or soft-deleting a comment changes the public count just as much as creating one.
CREATE TRIGGER trg_comments_count
    AFTER INSERT OR DELETE OR UPDATE OF status, deleted_at ON comments
    FOR EACH ROW EXECUTE FUNCTION refresh_post_comment_count();

-- +goose Down
DROP TRIGGER IF EXISTS trg_comments_count ON comments;
DROP FUNCTION IF EXISTS refresh_post_comment_count();
DROP TRIGGER IF EXISTS trg_blog_post_tags_count ON blog_post_tags;
DROP FUNCTION IF EXISTS refresh_tag_post_count();

DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS blog_post_tags;
DROP TABLE IF EXISTS blog_posts;
DROP TABLE IF EXISTS project_images;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS blog_tags;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS media;

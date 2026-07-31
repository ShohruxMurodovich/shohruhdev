-- Everything that describes the person: skills, employment, timeline, education,
-- certificates, testimonials, social links, spoken languages.
--
-- +goose Up

-- ---------------------------------------------------------------------------
-- skill_groups
-- ---------------------------------------------------------------------------
CREATE TABLE skill_groups (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       citext NOT NULL,
    name       text   NOT NULL,
    icon       text   NOT NULL DEFAULT '',
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT skill_groups_slug_unique UNIQUE (slug),
    CONSTRAINT skill_groups_slug_valid CHECK (is_valid_slug(slug)),
    CONSTRAINT skill_groups_name_not_blank CHECK (length(trim(name)) > 0)
);
SELECT attach_updated_at('skill_groups');

-- ---------------------------------------------------------------------------
-- skills
-- ---------------------------------------------------------------------------
CREATE TABLE skills (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id uuid NOT NULL REFERENCES skill_groups (id) ON DELETE CASCADE,
    name     text NOT NULL,
    icon     text NOT NULL DEFAULT '',

    -- 1–5 for the visual meter; 0 means "do not render a level", which is the
    -- honest option for a skill you would rather not self-rate.
    level integer NOT NULL DEFAULT 0,

    years_experience real NOT NULL DEFAULT 0,
    featured   boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT skills_name_not_blank CHECK (length(trim(name)) > 0),
    CONSTRAINT skills_level_range CHECK (level BETWEEN 0 AND 5),
    CONSTRAINT skills_years_non_negative CHECK (years_experience >= 0),
    -- One skill cannot appear twice in the same group.
    CONSTRAINT skills_group_name_unique UNIQUE (group_id, name)
);
SELECT attach_updated_at('skills');

CREATE INDEX skills_group_order_idx ON skills (group_id, sort_order);
CREATE INDEX skills_featured_idx ON skills (sort_order) WHERE featured;

-- ---------------------------------------------------------------------------
-- experiences
-- ---------------------------------------------------------------------------
CREATE TABLE experiences (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company  text NOT NULL,
    title    text NOT NULL,
    location text NOT NULL DEFAULT '',

    -- Free text, not an enum. "Part-time, concurrent with REALSOFT" carries real
    -- information that a fixed vocabulary would throw away.
    employment_type text NOT NULL DEFAULT '',

    summary text NOT NULL DEFAULT '',
    -- Achievement bullets in display order. text[] rather than a child table:
    -- always read whole, never queried individually, order is the only structure.
    highlights text[] NOT NULL DEFAULT '{}',
    tech_stack text[] NOT NULL DEFAULT '{}',

    company_url     text NOT NULL DEFAULT '',
    company_logo_id uuid REFERENCES media (id) ON DELETE SET NULL,

    started_at timestamptz NOT NULL,
    -- NULL means current.
    ended_at   timestamptz,
    sort_order integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT experiences_company_not_blank CHECK (length(trim(company)) > 0),
    CONSTRAINT experiences_title_not_blank CHECK (length(trim(title)) > 0),
    CONSTRAINT experiences_dates_ordered CHECK (ended_at IS NULL OR ended_at >= started_at)
);
SELECT attach_updated_at('experiences');

-- NULLS FIRST so the current role sorts to the top: a NULL ended_at means
-- "present", which is chronologically the latest thing, not the earliest.
CREATE INDEX experiences_timeline_idx ON experiences (ended_at DESC NULLS FIRST, started_at DESC);

-- ---------------------------------------------------------------------------
-- timeline
--
-- Separate from experiences because the timeline interleaves jobs, education and
-- milestones into one chronological narrative.
-- ---------------------------------------------------------------------------
CREATE TABLE timeline (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        timeline_kind NOT NULL,
    title       text NOT NULL,
    subtitle    text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    icon        text NOT NULL DEFAULT '',
    url         text NOT NULL DEFAULT '',

    occurred_at  timestamptz NOT NULL,
    ended_at     timestamptz,
    is_milestone boolean NOT NULL DEFAULT false,
    sort_order   integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT timeline_title_not_blank CHECK (length(trim(title)) > 0),
    CONSTRAINT timeline_dates_ordered CHECK (ended_at IS NULL OR ended_at >= occurred_at)
);
SELECT attach_updated_at('timeline');

CREATE INDEX timeline_occurred_idx ON timeline (occurred_at DESC);
CREATE INDEX timeline_kind_idx ON timeline (kind, occurred_at DESC);

-- ---------------------------------------------------------------------------
-- education
-- ---------------------------------------------------------------------------
CREATE TABLE education (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    institution text NOT NULL,
    degree      text NOT NULL DEFAULT '',
    field       text NOT NULL DEFAULT '',
    location    text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    grade       text NOT NULL DEFAULT '',

    started_at timestamptz NOT NULL,
    ended_at   timestamptz,
    -- NULL ended_at with is_expected true renders "Expected <year>", which is
    -- how an in-progress degree is stated honestly.
    is_expected boolean NOT NULL DEFAULT false,

    logo_id    uuid REFERENCES media (id) ON DELETE SET NULL,
    sort_order integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT education_institution_not_blank CHECK (length(trim(institution)) > 0),
    CONSTRAINT education_dates_ordered CHECK (ended_at IS NULL OR ended_at >= started_at)
);
SELECT attach_updated_at('education');

CREATE INDEX education_timeline_idx ON education (ended_at DESC NULLS FIRST, started_at DESC);

-- ---------------------------------------------------------------------------
-- certificates
--
-- Seeds EMPTY, deliberately. The résumé lists no certificates, and inventing
-- credentials is not an option. The table and its admin CRUD exist so real ones
-- can be added later; the UI hides the section while the table is empty.
-- ---------------------------------------------------------------------------
CREATE TABLE certificates (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text NOT NULL,
    issuer        text NOT NULL,
    description   text NOT NULL DEFAULT '',
    credential_id text NOT NULL DEFAULT '',
    -- The verification link. A credential nobody can verify is decoration, so
    -- the UI surfaces this prominently when it is present.
    credential_url text NOT NULL DEFAULT '',

    issued_at  timestamptz NOT NULL,
    expires_at timestamptz,

    image_id   uuid REFERENCES media (id) ON DELETE SET NULL,
    sort_order integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT certificates_name_not_blank CHECK (length(trim(name)) > 0),
    CONSTRAINT certificates_issuer_not_blank CHECK (length(trim(issuer)) > 0),
    CONSTRAINT certificates_dates_ordered CHECK (expires_at IS NULL OR expires_at >= issued_at)
);
SELECT attach_updated_at('certificates');

CREATE INDEX certificates_issued_idx ON certificates (issued_at DESC);

-- ---------------------------------------------------------------------------
-- testimonials
--
-- Also seeds empty, for a stronger reason than certificates: a fabricated
-- testimonial attributes words to a real, named person who never said them.
--
-- is_published defaults false so a quote is never public by accident — it has to
-- be deliberately published.
-- ---------------------------------------------------------------------------
CREATE TABLE testimonials (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    author_name    text NOT NULL,
    author_title   text NOT NULL DEFAULT '',
    author_company text NOT NULL DEFAULT '',
    author_url     text NOT NULL DEFAULT '',
    avatar_id      uuid REFERENCES media (id) ON DELETE SET NULL,

    quote  text NOT NULL,
    rating integer NOT NULL DEFAULT 0,

    -- Tying a quote to specific work makes it far more credible than a
    -- free-floating compliment.
    related_project_id uuid REFERENCES projects (id) ON DELETE SET NULL,

    is_published boolean NOT NULL DEFAULT false,
    featured     boolean NOT NULL DEFAULT false,
    sort_order   integer NOT NULL DEFAULT 0,
    received_at  timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT testimonials_author_not_blank CHECK (length(trim(author_name)) > 0),
    CONSTRAINT testimonials_quote_not_blank CHECK (length(trim(quote)) > 0),
    CONSTRAINT testimonials_rating_range CHECK (rating BETWEEN 0 AND 5)
);
SELECT attach_updated_at('testimonials');

CREATE INDEX testimonials_public_idx
    ON testimonials (sort_order, received_at DESC) WHERE is_published;

-- ---------------------------------------------------------------------------
-- social_links
-- ---------------------------------------------------------------------------
CREATE TABLE social_links (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform   text NOT NULL,
    label      text NOT NULL DEFAULT '',
    url        text NOT NULL,
    handle     text NOT NULL DEFAULT '',
    icon       text NOT NULL DEFAULT '',
    -- Primary links appear in the hero button row; the rest only in the footer.
    is_primary boolean NOT NULL DEFAULT false,
    is_visible boolean NOT NULL DEFAULT true,
    sort_order integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT social_links_platform_unique UNIQUE (platform),
    CONSTRAINT social_links_url_not_blank CHECK (length(trim(url)) > 0)
);
SELECT attach_updated_at('social_links');

CREATE INDEX social_links_visible_idx ON social_links (sort_order) WHERE is_visible;

-- ---------------------------------------------------------------------------
-- languages
-- ---------------------------------------------------------------------------
CREATE TABLE languages (
    id   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    code text NOT NULL DEFAULT '',
    -- Free text: CEFR levels and words like "Native" coexist on real résumés,
    -- so an enum would force a lossy translation.
    proficiency text NOT NULL DEFAULT '',
    sort_order  integer NOT NULL DEFAULT 0,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT languages_name_unique UNIQUE (name),
    CONSTRAINT languages_name_not_blank CHECK (length(trim(name)) > 0)
);
SELECT attach_updated_at('languages');

-- +goose Down
DROP TABLE IF EXISTS languages;
DROP TABLE IF EXISTS social_links;
DROP TABLE IF EXISTS testimonials;
DROP TABLE IF EXISTS certificates;
DROP TABLE IF EXISTS education;
DROP TABLE IF EXISTS timeline;
DROP TABLE IF EXISTS experiences;
DROP TABLE IF EXISTS skills;
DROP TABLE IF EXISTS skill_groups;

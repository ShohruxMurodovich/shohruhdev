// Package blogsync indexes git-tracked MDX articles into the database.
//
// The split it implements is the security boundary described in
// domain.ContentFormat and dto.PostDetail:
//
//   - The FILE is the render source. The web app compiles MDX only from bytes it
//     read off its own filesystem, which is content that went through code review.
//   - The DATABASE is the index. It holds the metadata a listing, a tag archive, a
//     sitemap and a full-text search need, plus the raw body so search_vector has
//     something to tokenise.
//
// The body stored here is never rendered. dto.PostDetail omits it for file-sourced
// posts precisely so no API response can carry an MDX string to a client, which
// means editing that column changes what is SEARCHABLE and nothing else. Anyone
// tempted to "just fix a typo in the database" must edit the file instead.
package blogsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ErrNoFrontmatter is returned when a file does not open with a `---` block.
var ErrNoFrontmatter = errors.New("file has no frontmatter block")

// Syncer indexes a directory of .mdx files.
type Syncer struct {
	posts    *postgres.BlogRepo
	taxonomy *postgres.TaxonomyRepo
	log      *slog.Logger
}

// NewSyncer constructs the syncer.
func NewSyncer(posts *postgres.BlogRepo, taxonomy *postgres.TaxonomyRepo, log *slog.Logger) *Syncer {
	return &Syncer{posts: posts, taxonomy: taxonomy, log: log}
}

// Result reports what a run did.
type Result struct {
	Indexed  int
	Archived int
}

// Frontmatter is the YAML block at the top of an article.
//
// `omitempty` is absent everywhere on purpose: these are inputs, not output, and a
// missing required field must fail validation rather than default silently to the
// zero value. A post that quietly published with an empty title would be worse than
// one that refused to sync.
type Frontmatter struct {
	Title       string   `yaml:"title"`
	Excerpt     string   `yaml:"excerpt"`
	PublishedAt string   `yaml:"publishedAt"`
	Category    string   `yaml:"category"`
	Tags        []string `yaml:"tags"`
	Featured    bool     `yaml:"featured"`
	Draft       bool     `yaml:"draft"`

	MetaTitle       string `yaml:"metaTitle"`
	MetaDescription string `yaml:"metaDescription"`
}

// Sync indexes every .mdx file in dir and archives rows whose file has gone.
//
// dir is walked non-recursively. Subdirectories would imply a URL hierarchy the
// route does not have — /blog/[slug] is flat — and a nested file would silently
// produce a slug that collides with a top-level one.
func (s *Syncer) Sync(ctx context.Context, dir string) (*Result, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read content directory %s: %w", dir, err)
	}

	res := &Result{}
	seen := make(map[string]struct{}, len(entries))

	// Sorted, so a run's log output and any failure ordering are reproducible.
	// os.ReadDir already sorts by filename, but relying on that silently would
	// make this depend on a documented detail of a call two lines up.
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mdx") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		if err := s.indexFile(ctx, dir, name); err != nil {
			// Hard failure, not a skip. A post that silently failed to index is a
			// post that vanishes from the site while its file sits in the repo
			// looking published — the exact failure nobody notices until someone
			// asks where the article went.
			return nil, fmt.Errorf("index %s: %w", name, err)
		}
		seen[name] = struct{}{}
		res.Indexed++
	}

	archived, err := s.archiveOrphans(ctx, seen)
	if err != nil {
		return nil, err
	}
	res.Archived = archived

	return res, nil
}

// indexFile parses one article and upserts it.
func (s *Syncer) indexFile(ctx context.Context, dir, name string) error {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}

	front, body, err := Split(string(raw))
	if err != nil {
		return err
	}

	slug := strings.TrimSuffix(name, ".mdx")
	if !domain.IsValidSlug(slug) {
		// The filename IS the URL, so an invalid one has to be fixed in the
		// repository rather than corrected here. Silently slugifying it would mean
		// the file and the published URL disagree, and the next person looking for
		// the source of /blog/my-post would not find my_post.mdx.
		return fmt.Errorf("filename %q is not a valid slug (lowercase, digits and single hyphens)", name)
	}

	if err := front.validate(); err != nil {
		return err
	}

	publishedAt, err := time.Parse(time.DateOnly, front.PublishedAt)
	if err != nil {
		return fmt.Errorf("publishedAt %q is not a YYYY-MM-DD date: %w", front.PublishedAt, err)
	}
	publishedAt = publishedAt.UTC()

	status := domain.PostPublished
	switch {
	case front.Draft:
		status = domain.PostDraft
	case publishedAt.After(time.Now().UTC()):
		// A future date schedules rather than publishes, so a post can be merged
		// ahead of its date without appearing early.
		status = domain.PostScheduled
	}

	post := domain.BlogPost{
		Slug:    slug,
		Title:   front.Title,
		Excerpt: front.Excerpt,
		// The raw MDX, stored for search_vector only — see the package comment.
		Body:            body,
		Format:          domain.FormatMDX,
		Source:          domain.SourceFile,
		FilePath:        name,
		Status:          status,
		PublishedAt:     &publishedAt,
		ReadingMinutes:  domain.ReadingMinutes(body),
		Featured:        front.Featured,
		MetaTitle:       front.MetaTitle,
		MetaDescription: front.MetaDescription,
	}

	if front.Category != "" {
		category, err := s.taxonomy.CategoryBySlug(ctx, domain.CategoryBlog, front.Category)
		if err != nil {
			// Named explicitly rather than left uncategorised: a typo in a category
			// slug would otherwise produce a post that quietly drops out of its
			// category listing.
			return fmt.Errorf("category %q does not exist: %w", front.Category, err)
		}
		post.CategoryID = &category.ID
	}

	if err := s.posts.UpsertBySlug(ctx, &post); err != nil {
		return err
	}

	// Tags after the upsert, because the join table needs the post's real ID —
	// which, on a second run, is the pre-existing row's rather than the one
	// generated a moment ago. UpsertBySlug reads it back for exactly this.
	tagIDs, err := s.taxonomy.EnsureTags(ctx, front.Tags)
	if err != nil {
		return err
	}
	if err := s.posts.ReplaceTags(ctx, post.ID, tagIDs); err != nil {
		return err
	}

	s.log.Debug("indexed article",
		slog.String("slug", slug),
		slog.String("status", string(status)),
		slog.Int("reading_minutes", post.ReadingMinutes),
		slog.Int("tags", len(tagIDs)))

	return nil
}

// archiveOrphans archives file-sourced posts whose file is no longer present.
//
// Archived, not deleted. The row carries a view count and any comments the article
// collected, and a file removed by an accidental `git rm` should be recoverable by
// restoring the file — not by re-entering data that was thrown away.
func (s *Syncer) archiveOrphans(ctx context.Context, seen map[string]struct{}) (int, error) {
	existing, err := s.posts.FileSourced(ctx)
	if err != nil {
		return 0, err
	}

	archived := 0
	for _, post := range existing {
		if _, ok := seen[post.FilePath]; ok {
			continue
		}
		if post.Status == domain.PostArchived {
			continue
		}
		if err := s.posts.SetStatus(ctx, post.ID, domain.PostArchived); err != nil {
			return archived, fmt.Errorf("archive orphaned post %q: %w", post.Slug, err)
		}
		s.log.Warn("archived a post whose file is gone",
			slog.String("slug", post.Slug),
			slog.String("file_path", post.FilePath),
			slog.String("hint", "restore the .mdx file and re-run to bring it back"))
		archived++
	}
	return archived, nil
}

// validate checks the required frontmatter fields.
func (f Frontmatter) validate() error {
	var missing []string
	if strings.TrimSpace(f.Title) == "" {
		missing = append(missing, "title")
	}
	if strings.TrimSpace(f.Excerpt) == "" {
		// Required rather than derived from the first paragraph. The excerpt is
		// what a search result and a social card show, and a machine-cut first
		// sentence reads like one.
		missing = append(missing, "excerpt")
	}
	if strings.TrimSpace(f.PublishedAt) == "" {
		missing = append(missing, "publishedAt")
	}
	if len(missing) > 0 {
		return fmt.Errorf("frontmatter is missing: %s", strings.Join(missing, ", "))
	}
	return nil
}

// Split separates a YAML frontmatter block from the body.
//
// Exported so a test can exercise it without a database. Hand-written rather than
// pulled from a library: the whole job is finding the second `---` line, and the
// interesting failure — a file whose body happens to contain a `---` horizontal
// rule — is handled by scanning line by line from the top and stopping at the first
// closing delimiter, never by searching the whole document.
func Split(raw string) (Frontmatter, string, error) {
	var front Frontmatter

	// A UTF-8 BOM before the opening delimiter would make the prefix check fail
	// with a message about missing frontmatter that is visible in no editor.
	// Written as the escape rather than the literal character, because Go itself
	// rejects a BOM in the middle of a source file.
	raw = strings.TrimPrefix(raw, "\ufeff")
	// CRLF, in case a file is ever edited on Windows. Left unhandled, every value
	// would carry a trailing \r and the date parse would fail on an invisible
	// character.
	raw = strings.ReplaceAll(raw, "\r\n", "\n")

	if !strings.HasPrefix(raw, "---\n") {
		return front, "", ErrNoFrontmatter
	}

	rest := raw[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return front, "", fmt.Errorf("%w: the opening --- is never closed", ErrNoFrontmatter)
	}

	yamlBlock := rest[:end]
	body := rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	if err := yaml.Unmarshal([]byte(yamlBlock), &front); err != nil {
		return front, "", fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	return front, strings.TrimSpace(body), nil
}

// DefaultDir is where the articles live, relative to the api module.
//
// Under apps/web rather than at the repository root because the WEB app is the one
// that must read these files at build and render time: `path.join(process.cwd(),
// "content/blog")` resolves correctly in development, in `next build`, and inside
// the Docker image without any path configuration. This command runs from the host
// or CI, like `make migrate`, so a relative hop is the cheaper side of the trade.
const DefaultDir = "../web/content/blog"

// Exists reports whether a content directory is present, so a caller can skip the
// sync with a clear message instead of failing a seed run that is otherwise fine.
func Exists(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

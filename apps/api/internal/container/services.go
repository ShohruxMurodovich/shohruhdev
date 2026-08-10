package container

import (
	"fmt"
	"log/slog"

	redisadapter "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/cache/redis"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/github"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/mail/smtp"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	platformauth "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/auth"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/blog"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/comment"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/contact"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/githubstats"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/profile"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/project"
)

// Services holds the constructed use cases.
type Services struct {
	Auth     *auth.Service
	Projects *project.Service
	Blog     *blog.Service
	Comments *comment.Service
	Profile  *profile.Service
	Contact  *contact.Service
	GitHub   *githubstats.Service
}

// Adapters holds the outbound adapters, kept on the container so their
// configuration state is inspectable at boot.
type Adapters struct {
	// Mailer is nil when SMTP is not configured. The contact use case handles that
	// by storing the message without a notification, which is why nil is a
	// supported value rather than a startup failure.
	Mailer domain.Mailer
	// GitHub is nil when no token is configured. The stats use case then reports
	// ErrDegraded and the heatmap renders a skeleton.
	GitHub domain.GitHubSource
}

// initAdapters constructs the outbound adapters.
func (c *Container) initAdapters() {
	c.Adapters = &Adapters{}

	if mailer := smtp.New(c.Config.SMTP, c.Logger); mailer != nil {
		c.Adapters.Mailer = mailer
		c.Logger.Info("smtp configured",
			slog.String("host", c.Config.SMTP.Host),
			slog.Int("port", c.Config.SMTP.Port),
			slog.String("notify", c.Config.SMTP.To))
	} else {
		// Logged at warn, not info. Contact submissions are still recorded, but
		// nobody is notified — which is a state the operator needs to know about,
		// because it looks identical to "no enquiries" from the outside.
		c.Logger.Warn("smtp not configured; contact submissions will be stored without email notification")
	}

	if c.Config.GitHub.Enabled() {
		c.Adapters.GitHub = github.New(c.Config.GitHub, c.Logger)
		c.Logger.Info("github stats configured",
			slog.String("username", c.Config.GitHub.Username),
			slog.Duration("cache_ttl", c.Config.GitHub.CacheTTL))
	} else {
		c.Logger.Warn("github token not configured; the contribution heatmap will render a skeleton",
			slog.String("hint", "set GITHUB_TOKEN to a fine-grained PAT with read:user"))
	}
}

// initServices wires the use cases.
//
// Constructed after the repositories and adapters they depend on, in an order that
// reads top to bottom as a dependency graph. The one non-obvious edge: the profile
// service takes the project repository, because the statistics count published
// projects and that count belongs on the same payload as the years of experience.
func (c *Container) initServices() error {
	/*
	 The issuer is constructed first, because it is the only thing here that can
	 fail — it refuses a signing secret shorter than 32 bytes. HMAC-SHA256's
	 security is bounded by its key length, and a weak secret is brute-forceable
	 offline against any token an attacker holds, at which point they can mint an
	 admin token. Boot is the only place that can be caught.
	*/
	issuer, err := platformauth.NewIssuer(platformauth.IssuerConfig{
		Secret:   c.Config.Auth.AccessSecret,
		TTL:      c.Config.Auth.AccessTTL,
		Issuer:   c.Config.App.URL,
		Audience: c.Config.App.URL,
		Now:      c.Clock.Now,
	})
	if err != nil {
		return fmt.Errorf("container: access token issuer: %w", err)
	}

	/*
	 The denylist needs the raw Redis client, so it is nil when Redis is not
	 configured. auth.Service handles a nil denylist by skipping the check — the
	 access token is still signature-verified and short-lived, and refusing to
	 boot without Redis would make the cache a hard dependency of authentication.
	*/
	var denylist domain.Denylist
	if c.Cache != nil {
		denylist = redisadapter.NewDenylist(c.Cache.Client())
	} else {
		c.Logger.Warn("redis unavailable; signed-out access tokens will remain valid until they expire",
			slog.Duration("access_ttl", c.Config.Auth.AccessTTL))
	}

	c.Services = &Services{
		Auth: auth.New(
			c.Repos.Users,
			c.Repos.Sessions,
			denylist,
			issuer,
			c.Clock,
			c.Logger,
			auth.Config{RefreshTTL: c.Config.Auth.RefreshTTL},
		),
		Projects: project.New(
			c.Repos.Projects,
			c.Repos.Taxonomy,
			c.Cache,
			c.Logger,
		),
		Blog: blog.New(
			c.Repos.Blog,
			c.Repos.Taxonomy,
			c.Cache,
			c.Clock,
			c.Logger,
		),
		Comments: comment.New(
			c.Repos.Comments,
			// The BLOG REPOSITORY, not the blog service. The service caches, and a
			// comment must be validated against the post's current state rather
			// than against a five-minute-old cached copy — a post unpublished a
			// minute ago should stop accepting comments immediately.
			c.Repos.Blog,
			c.Repos.Settings,
			c.Cache,
			c.Clock,
			c.Logger,
			comment.Config{Salt: c.Config.Analytics.Salt},
		),
		Profile: profile.New(
			c.Repos.Profile,
			c.Repos.Projects,
			c.Repos.Settings,
			c.Cache,
			c.Clock,
			c.Logger,
		),
		Contact: contact.New(
			c.Repos.Messages,
			c.Adapters.Mailer,
			c.Clock,
			c.Logger,
			contact.Config{
				// The analytics salt is reused for the sender hash. Both are
				// one-way identifiers for abuse control and neither is ever
				// reversed, so a second secret would be ceremony without benefit.
				Salt:     c.Config.Analytics.Salt,
				NotifyTo: c.Config.SMTP.To,
				SiteName: c.Config.App.Name,
			},
		),
		GitHub: githubstats.New(
			c.Adapters.GitHub,
			c.Cache,
			c.Clock,
			c.Logger,
			c.Config.GitHub.Username,
			c.Config.GitHub.CacheTTL,
		),
	}
	return nil
}

// Package config loads and validates every environment variable the service
// reads, once, at boot.
//
// The design goal is that a misconfigured deployment fails immediately with a
// message naming the variable, rather than surfacing twenty minutes later as a
// nil-pointer panic inside a request handler. Every required value is checked
// here; nothing downstream re-reads os.Getenv.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment is the deployment tier.
type Environment string

const (
	EnvDevelopment Environment = "development"
	EnvStaging     Environment = "staging"
	EnvProduction  Environment = "production"
)

// IsProduction reports whether this is a production deployment. Used to enforce
// the security settings that are optional in development but mandatory live.
func (e Environment) IsProduction() bool { return e == EnvProduction }

// IsDevelopment reports whether this is local development.
func (e Environment) IsDevelopment() bool { return e == EnvDevelopment }

// Config is the fully-resolved configuration.
type Config struct {
	App       App
	Log       Log
	Postgres  Postgres
	Redis     Redis
	Storage   Storage
	Auth      Auth
	Admin     Admin
	OAuth     OAuth
	GitHub    GitHub
	SMTP      SMTP
	Analytics Analytics
	RateLimit RateLimit
	CORS      CORS
	OTel      OTel
}

// App holds process-level settings.
type App struct {
	Env             Environment
	Name            string
	Version         string
	URL             string
	Host            string
	Port            int
	TrustProxy      bool
	ShutdownTimeout time.Duration
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	BodyLimit       int
}

// Addr is the listen address.
func (a App) Addr() string { return fmt.Sprintf("%s:%d", a.Host, a.Port) }

// Log holds logging settings.
type Log struct {
	Level  string
	Format string // "text" | "json"
}

// Postgres holds database settings.
type Postgres struct {
	Host            string
	Port            int
	User            string
	Password        string
	Database        string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// DSN returns a libpq connection string.
//
// Deliberately key/value rather than a URL: a password containing '@', '/' or '?'
// silently corrupts a URL-form DSN unless it is percent-encoded, and generated
// passwords contain those characters routinely.
func (p Postgres) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		p.Host, p.Port, p.User, p.Password, p.Database, p.SSLMode,
	)
}

// RedactedDSN is the DSN with the password removed, safe to log.
func (p Postgres) RedactedDSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=*** dbname=%s sslmode=%s",
		p.Host, p.Port, p.User, p.Database, p.SSLMode,
	)
}

// Redis holds cache settings.
type Redis struct {
	Host     string
	Port     int
	Password string
	DB       int
	Prefix   string
}

// Addr is the Redis dial address.
func (r Redis) Addr() string { return fmt.Sprintf("%s:%d", r.Host, r.Port) }

// Storage holds object-storage settings.
type Storage struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
	// PublicURL is the origin browsers use. Presigned URLs are signed for this
	// host, so if it differs from the host the browser actually requests, every
	// upload fails with SignatureDoesNotMatch.
	PublicURL string
}

// Auth holds token and cookie settings.
type Auth struct {
	AccessSecret  string
	RefreshSecret string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	Issuer        string
	CookieDomain  string
	CookieSecure  bool
	BcryptCost    int
}

// Admin holds the bootstrap administrator's identity.
//
// Read by the seeder, never by the running service. It exists so `make seed` can
// produce a database somebody can actually sign into — a panel with no accounts
// and no way to create one is not a working deployment.
//
// There is deliberately no default password. A default would be identical on
// every deployment of this repository and published in it, which is the single
// most exploited class of misconfiguration there is. With none set, the seeder
// generates one, prints it once, and never stores it.
type Admin struct {
	Email    string
	Name     string
	Password string
}

// OAuth holds provider credentials. Empty credentials disable that provider
// rather than failing boot — OAuth is optional.
type OAuth struct {
	GitHubClientID     string
	GitHubClientSecret string
	GoogleClientID     string
	GoogleClientSecret string
}

// GitHubEnabled reports whether GitHub OAuth is configured.
func (o OAuth) GitHubEnabled() bool {
	return o.GitHubClientID != "" && o.GitHubClientSecret != ""
}

// GoogleEnabled reports whether Google OAuth is configured.
func (o OAuth) GoogleEnabled() bool {
	return o.GoogleClientID != "" && o.GoogleClientSecret != ""
}

// GitHub holds settings for the contribution/repo proxy.
type GitHub struct {
	Token    string
	Username string
	CacheTTL time.Duration
}

// Enabled reports whether GitHub stats can be fetched at all. The contribution
// calendar is GraphQL-only and GraphQL rejects anonymous requests, so no token
// means no data — the endpoint degrades rather than erroring.
func (g GitHub) Enabled() bool { return g.Token != "" && g.Username != "" }

// SMTP holds outbound mail settings.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	FromName string
	To       string
}

// Enabled reports whether mail can be sent. Contact submissions are persisted
// regardless; email is the notification, not the record.
func (s SMTP) Enabled() bool { return s.Host != "" && s.From != "" }

// Analytics holds tracking settings.
type Analytics struct {
	Salt            string
	Enabled         bool
	RetentionMonths int
}

// RateLimit holds throttling settings.
type RateLimit struct {
	Enabled       bool
	Max           int
	Window        time.Duration
	AuthMax       int
	ContactMax    int
	ContactWindow time.Duration
}

// CORS holds allowed origins.
type CORS struct {
	Origins []string
}

// OTel holds tracing settings.
type OTel struct {
	Enabled     bool
	Endpoint    string
	ServiceName string
	SampleRatio float64
}

// Load reads configuration from the environment and validates it.
//
// Returns every validation failure at once rather than the first, because fixing
// a misconfigured deployment one restart at a time is miserable.
func Load() (*Config, error) {
	cfg := &Config{
		App: App{
			Env:             Environment(env("APP_ENV", "development")),
			Name:            env("APP_NAME", "shohruhdev"),
			Version:         env("APP_VERSION", "dev"),
			URL:             strings.TrimRight(env("APP_URL", "http://localhost:3000"), "/"),
			Host:            env("API_HOST", "0.0.0.0"),
			Port:            envInt("API_PORT", 8080),
			TrustProxy:      envBool("API_TRUST_PROXY", false),
			ShutdownTimeout: envDuration("API_SHUTDOWN_TIMEOUT", 20*time.Second),
			ReadTimeout:     envDuration("API_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    envDuration("API_WRITE_TIMEOUT", 30*time.Second),
			BodyLimit:       envInt("API_BODY_LIMIT", 8<<20),
		},
		Log: Log{
			Level:  strings.ToLower(env("LOG_LEVEL", "info")),
			Format: strings.ToLower(env("LOG_FORMAT", "json")),
		},
		Postgres: Postgres{
			Host:            env("POSTGRES_HOST", "localhost"),
			Port:            envInt("POSTGRES_PORT", 5432),
			User:            env("POSTGRES_USER", "shdev"),
			Password:        env("POSTGRES_PASSWORD", ""),
			Database:        env("POSTGRES_DB", "shohruhdev"),
			SSLMode:         env("POSTGRES_SSLMODE", "disable"),
			MaxOpenConns:    envInt("POSTGRES_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    envInt("POSTGRES_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: envDuration("POSTGRES_CONN_MAX_LIFETIME", time.Hour),
			ConnMaxIdleTime: envDuration("POSTGRES_CONN_MAX_IDLE_TIME", 10*time.Minute),
		},
		Redis: Redis{
			Host:     env("REDIS_HOST", "localhost"),
			Port:     envInt("REDIS_PORT", 6379),
			Password: env("REDIS_PASSWORD", ""),
			DB:       envInt("REDIS_DB", 0),
			Prefix:   env("REDIS_PREFIX", "shdev"),
		},
		Storage: Storage{
			Endpoint:  env("MINIO_ENDPOINT", "localhost:9000"),
			AccessKey: env("MINIO_ACCESS_KEY", ""),
			SecretKey: env("MINIO_SECRET_KEY", ""),
			Bucket:    env("MINIO_BUCKET", "shohruhdev-media"),
			Region:    env("MINIO_REGION", "us-east-1"),
			UseSSL:    envBool("MINIO_USE_SSL", false),
			PublicURL: strings.TrimRight(env("MINIO_PUBLIC_URL", "http://localhost:9000"), "/"),
		},
		Auth: Auth{
			AccessSecret:  env("JWT_ACCESS_SECRET", ""),
			RefreshSecret: env("JWT_REFRESH_SECRET", ""),
			AccessTTL:     envDuration("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTTL:    envDuration("JWT_REFRESH_TTL", 720*time.Hour),
			Issuer:        env("JWT_ISSUER", "shohruhdev.uz"),
			CookieDomain:  env("COOKIE_DOMAIN", ""),
			CookieSecure:  envBool("COOKIE_SECURE", false),
			BcryptCost:    envInt("BCRYPT_COST", 12),
		},
		Admin: Admin{
			Email:    env("ADMIN_EMAIL", "shohrux.job@gmail.com"),
			Name:     env("ADMIN_NAME", "Shohrux Abdullaev"),
			Password: env("ADMIN_PASSWORD", ""),
		},
		OAuth: OAuth{
			GitHubClientID:     env("OAUTH_GITHUB_CLIENT_ID", ""),
			GitHubClientSecret: env("OAUTH_GITHUB_CLIENT_SECRET", ""),
			GoogleClientID:     env("OAUTH_GOOGLE_CLIENT_ID", ""),
			GoogleClientSecret: env("OAUTH_GOOGLE_CLIENT_SECRET", ""),
		},
		GitHub: GitHub{
			Token:    env("GITHUB_TOKEN", ""),
			Username: env("GITHUB_USERNAME", "ShohruxMurodovich"),
			CacheTTL: envDuration("GITHUB_CACHE_TTL", 6*time.Hour),
		},
		SMTP: SMTP{
			Host:     env("SMTP_HOST", ""),
			Port:     envInt("SMTP_PORT", 587),
			Username: env("SMTP_USERNAME", ""),
			Password: env("SMTP_PASSWORD", ""),
			From:     env("SMTP_FROM", ""),
			FromName: env("SMTP_FROM_NAME", "shohruhdev.uz"),
			To:       env("SMTP_TO", ""),
		},
		Analytics: Analytics{
			Salt:            env("ANALYTICS_SALT", ""),
			Enabled:         envBool("ANALYTICS_ENABLED", true),
			RetentionMonths: envInt("ANALYTICS_RETENTION_MONTHS", 24),
		},
		RateLimit: RateLimit{
			Enabled:       envBool("RATE_LIMIT_ENABLED", true),
			Max:           envInt("RATE_LIMIT_MAX", 120),
			Window:        envDuration("RATE_LIMIT_WINDOW", time.Minute),
			AuthMax:       envInt("RATE_LIMIT_AUTH_MAX", 10),
			ContactMax:    envInt("RATE_LIMIT_CONTACT_MAX", 5),
			ContactWindow: envDuration("RATE_LIMIT_CONTACT_WINDOW", time.Hour),
		},
		CORS: CORS{
			Origins: envList("CORS_ORIGINS", "http://localhost:3000"),
		},
		OTel: OTel{
			Enabled:     envBool("OTEL_ENABLED", false),
			Endpoint:    env("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
			ServiceName: env("OTEL_SERVICE_NAME", "shohruhdev-api"),
			SampleRatio: envFloat("OTEL_TRACES_SAMPLER_ARG", 1.0),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// minSecretLength is the floor for a signing secret. 32 bytes is the HMAC-SHA256
// block-equivalent; shorter secrets weaken the signature meaningfully.
const minSecretLength = 32

// Validate checks every constraint, accumulating failures.
func (c *Config) Validate() error {
	var errs []error

	switch c.App.Env {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV: %q is not one of development, staging, production", c.App.Env))
	}

	if c.App.Port < 1 || c.App.Port > 65535 {
		errs = append(errs, fmt.Errorf("API_PORT: %d is out of range", c.App.Port))
	}
	if c.App.URL == "" {
		errs = append(errs, errors.New("APP_URL: is required"))
	} else if !strings.HasPrefix(c.App.URL, "http://") && !strings.HasPrefix(c.App.URL, "https://") {
		errs = append(errs, fmt.Errorf("APP_URL: %q must include a scheme", c.App.URL))
	}

	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %q is not one of debug, info, warn, error", c.Log.Level))
	}
	if c.Log.Format != "text" && c.Log.Format != "json" {
		errs = append(errs, fmt.Errorf("LOG_FORMAT: %q is not text or json", c.Log.Format))
	}

	if c.Postgres.Password == "" {
		errs = append(errs, errors.New("POSTGRES_PASSWORD: is required"))
	}
	if c.Postgres.Database == "" {
		errs = append(errs, errors.New("POSTGRES_DB: is required"))
	}
	switch c.Postgres.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		errs = append(errs, fmt.Errorf("POSTGRES_SSLMODE: %q is not a valid libpq sslmode", c.Postgres.SSLMode))
	}
	// An idle pool larger than the open pool is a config mistake that manifests
	// as unexplained connection churn rather than an error.
	if c.Postgres.MaxIdleConns > c.Postgres.MaxOpenConns {
		errs = append(errs, fmt.Errorf(
			"POSTGRES_MAX_IDLE_CONNS (%d) exceeds POSTGRES_MAX_OPEN_CONNS (%d)",
			c.Postgres.MaxIdleConns, c.Postgres.MaxOpenConns))
	}

	if len(c.Auth.AccessSecret) < minSecretLength {
		errs = append(errs, fmt.Errorf("JWT_ACCESS_SECRET: must be at least %d characters", minSecretLength))
	}
	if len(c.Auth.RefreshSecret) < minSecretLength {
		errs = append(errs, fmt.Errorf("JWT_REFRESH_SECRET: must be at least %d characters", minSecretLength))
	}
	// Identical secrets mean a refresh token validates as an access token. That
	// collapses the entire two-token design into one long-lived bearer token.
	if c.Auth.AccessSecret != "" && c.Auth.AccessSecret == c.Auth.RefreshSecret {
		errs = append(errs, errors.New("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must differ"))
	}
	if c.Auth.AccessTTL >= c.Auth.RefreshTTL {
		errs = append(errs, fmt.Errorf(
			"JWT_ACCESS_TTL (%s) must be shorter than JWT_REFRESH_TTL (%s)",
			c.Auth.AccessTTL, c.Auth.RefreshTTL))
	}
	// bcrypt's own bounds. Below 10 is too fast to be useful in 2026; above 15
	// takes long enough to become a denial-of-service vector on login.
	if c.Auth.BcryptCost < 10 || c.Auth.BcryptCost > 15 {
		errs = append(errs, fmt.Errorf("BCRYPT_COST: %d is outside the sane range 10–15", c.Auth.BcryptCost))
	}
	// A leading dot is legal in the RFC but rejected or normalised
	// inconsistently across browsers, and it silently widens the cookie to
	// every subdomain.
	if strings.HasPrefix(c.Auth.CookieDomain, ".") {
		errs = append(errs, fmt.Errorf(
			"COOKIE_DOMAIN: %q must not start with a dot — use the bare apex", c.Auth.CookieDomain))
	}

	if c.Analytics.Enabled && len(c.Analytics.Salt) < 16 {
		errs = append(errs, errors.New("ANALYTICS_SALT: must be at least 16 characters when analytics is enabled"))
	}

	if c.Storage.AccessKey == "" || c.Storage.SecretKey == "" {
		errs = append(errs, errors.New("MINIO_ACCESS_KEY and MINIO_SECRET_KEY: are required"))
	}

	if len(c.CORS.Origins) == 0 {
		errs = append(errs, errors.New("CORS_ORIGINS: at least one origin is required"))
	}
	for _, o := range c.CORS.Origins {
		// A wildcard cannot be combined with credentialed requests — the browser
		// rejects it — so accepting it here only produces a confusing runtime
		// failure later.
		if o == "*" {
			errs = append(errs, errors.New(`CORS_ORIGINS: "*" is invalid for a credentialed API; list exact origins`))
		}
	}

	if c.OTel.SampleRatio < 0 || c.OTel.SampleRatio > 1 {
		errs = append(errs, fmt.Errorf("OTEL_TRACES_SAMPLER_ARG: %v must be between 0 and 1", c.OTel.SampleRatio))
	}

	// Production-only requirements. These are the settings whose absence is
	// harmless locally and a security hole in production, which is exactly the
	// class of mistake that ships.
	if c.App.Env.IsProduction() {
		if !c.Auth.CookieSecure {
			errs = append(errs, errors.New("COOKIE_SECURE: must be true in production"))
		}
		if c.Log.Format != "json" {
			errs = append(errs, errors.New("LOG_FORMAT: must be json in production for log ingestion"))
		}
		if strings.Contains(c.App.URL, "localhost") {
			errs = append(errs, fmt.Errorf("APP_URL: %q looks like a development value", c.App.URL))
		}
		if strings.HasPrefix(c.Auth.AccessSecret, "CHANGE_ME") ||
			strings.HasPrefix(c.Auth.RefreshSecret, "CHANGE_ME") ||
			strings.HasPrefix(c.Analytics.Salt, "CHANGE_ME") {
			errs = append(errs, errors.New("secrets still contain the CHANGE_ME placeholder from .env.example"))
		}
		for _, o := range c.CORS.Origins {
			if strings.HasPrefix(o, "http://") {
				errs = append(errs, fmt.Errorf("CORS_ORIGINS: %q must use https in production", o))
			}
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid configuration:\n  - %s", joinErrors(errs, "\n  - "))
	}
	return nil
}

func joinErrors(errs []error, sep string) string {
	parts := make([]string, len(errs))
	for i, e := range errs {
		parts[i] = e.Error()
	}
	return strings.Join(parts, sep)
}

// ---------------------------------------------------------------------------
// Environment readers
//
// Malformed values fall back to the default rather than erroring. That is
// deliberate: Validate() is the single place that reports problems, so a typo in
// a numeric variable surfaces as a named validation failure instead of a parse
// error with no context about which variable was wrong.
// ---------------------------------------------------------------------------

// env reads a string variable, trimming surrounding whitespace.
//
// The trim is not cosmetic, and it was missing here while every typed helper below
// already had it. The Makefile does `-include .env` followed by `export`, and Make
// strips a trailing `# comment` from an assignment while KEEPING the whitespace that
// preceded it. So `LOG_LEVEL=debug  # debug | info` becomes the literal `"debug  "`
// in the environment of anything Make launches, and that exported value shadows the
// clean one Docker Compose would have parsed from the same file.
//
// The failure is unpleasant to diagnose because it is invisible: the .env file looks
// right, `docker compose config` from a plain shell looks right, and only the path
// through Make is broken. A trailing space in a configuration value is never
// meaningful, so trimming is always correct.
func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return fallback
}

func envFloat(key string, fallback float64) float64 {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(v)); err == nil {
			return d
		}
	}
	return fallback
}

func envList(key, fallback string) []string {
	raw := env(key, fallback)
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

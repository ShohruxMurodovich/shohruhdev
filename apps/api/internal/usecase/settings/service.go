// Package settings holds the admin use case for editable site settings.
package settings

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// Service is the settings use case.
type Service struct {
	repo  domain.SettingsRepository
	cache domain.Cache
	log   *slog.Logger
}

// New constructs the service.
func New(repo domain.SettingsRepository, cache domain.Cache, log *slog.Logger) *Service {
	return &Service{repo: repo, cache: cache, log: log}
}

// All returns every setting, for the admin's settings tabs.
func (s *Service) All(ctx context.Context) ([]domain.Setting, error) {
	return s.repo.All(ctx)
}

// Update is one key/value change.
type Update struct {
	Key   string
	Value string
}

/*
UpdateMany applies a batch of changes.

A batch rather than one call per key, because the settings screen is a form: an
operator changes four fields and presses save once. Applying them one request at a
time would leave the site in a half-configured state if the third failed, and give
the UI four independent errors to reconcile with one form.

Every value is validated against its OWN declared kind before anything is written.
A boolean setting holding "yes" or a number holding "12 posts" is not a display
problem — the reader parses these and a parse failure at render time takes out the
page that uses it.
*/
func (s *Service) UpdateMany(ctx context.Context, updates []Update) ([]domain.Setting, error) {
	if len(updates) == 0 {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "settings", Message: "must not be empty",
		})
	}

	existing, err := s.repo.All(ctx)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]domain.Setting, len(existing))
	for _, setting := range existing {
		byKey[setting.Key] = setting
	}

	var fields []domain.FieldError
	toWrite := make([]domain.Setting, 0, len(updates))

	for _, update := range updates {
		key := strings.TrimSpace(update.Key)
		current, ok := byKey[key]
		if !ok {
			/*
			 An unknown key is REFUSED rather than inserted.

			 Settings are declared by the seed, with a kind, a group, a label and a
			 public flag. A key invented over the API would arrive with none of
			 that: no type to validate against, no tab to appear in, and — most
			 importantly — is_public defaulting to whatever the insert happened to
			 set, which is how a private value ends up on the public endpoint.
			*/
			fields = append(fields, domain.FieldError{
				Field:   "settings." + key,
				Message: "is not a known setting",
			})
			continue
		}

		value := strings.TrimSpace(update.Value)
		if err := validateValue(current.Kind, value); err != nil {
			fields = append(fields, domain.FieldError{
				Field:   "settings." + key,
				Message: err.Error(),
			})
			continue
		}

		current.Value = value
		toWrite = append(toWrite, current)
	}

	if len(fields) > 0 {
		// Nothing is written when anything failed. A partial save on a form the
		// operator sees as one unit is worse than no save: they fix the one error,
		// press save again, and the fields that already applied are re-applied
		// silently — which is fine here, but is not fine for anyone trying to
		// reason about what the site's configuration actually is.
		return nil, domain.NewValidationError(fields...)
	}

	if err := s.repo.UpsertMany(ctx, toWrite); err != nil {
		return nil, err
	}

	cached.Invalidate(ctx, s.cache, s.log,
		// Settings reach nearly every page — the site name is in the header, the
		// comment toggle gates a section, the social links are in the footer — so
		// this bumps the content families too.
		cached.ResourceSettings, cached.ResourceProfile,
		cached.ResourceProjects, cached.ResourceBlog)

	keys := make([]string, 0, len(toWrite))
	for _, setting := range toWrite {
		keys = append(keys, setting.Key)
	}
	s.log.Info("settings updated", slog.Any("keys", keys))

	return s.repo.All(ctx)
}

// validateValue checks a value against its declared kind.
func validateValue(kind domain.SettingKind, value string) error {
	switch kind {
	case domain.SettingBoolean:
		// The exact spellings Go's parser accepts, stated rather than delegated,
		// so the error message can name them. strconv.ParseBool also accepts "T"
		// and "0", which nothing in the UI would ever produce.
		if value != "true" && value != "false" {
			return fmt.Errorf("must be true or false, not %q", value)
		}
	case domain.SettingNumber:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("must be a number, not %q", value)
		}
	case domain.SettingJSON:
		if !looksLikeJSON(value) {
			return fmt.Errorf("must be a JSON object or array")
		}
	case domain.SettingURL:
		// The scheme check, again, and for the same reason it appears on every
		// other URL field: a `javascript:` value here is rendered into an href on
		// the public site.
		if value != "" {
			lower := strings.ToLower(value)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				return fmt.Errorf("must be an absolute http:// or https:// URL")
			}
			if strings.ContainsAny(value, " \t\r\n") {
				return fmt.Errorf("must not contain whitespace")
			}
		}
	case domain.SettingColor:
		// Rendered into inline CSS, so the shape is pinned rather than escaped —
		// anything that is not a hex triple can carry a second declaration.
		if value != "" && !isHexColor(value) {
			return fmt.Errorf("must be a hex colour like #4EA4DD, not %q", value)
		}
	case domain.SettingImage:
		// A media key or a URL. Both are strings whose validity depends on
		// storage state this package cannot see, so the shape check is the same
		// one as for a plain string.
	case domain.SettingString, domain.SettingText:
		// Any string is acceptable. The rendering side escapes it; constraining
		// content here would mean guessing at what each of a dozen settings is
		// for, and guessing wrong blocks a legitimate value.
	default:
		return fmt.Errorf("has an unknown kind %q", kind)
	}
	return nil
}

// isHexColor pins the shape of a colour value. See taxonomy.isHexColor — the
// duplication is deliberate: sharing it would mean one of these packages
// importing the other for six lines, and a use case importing a sibling use case
// is the import the dependency rule exists to prevent.
func isHexColor(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		isDigit := c >= '0' && c <= '9'
		isHex := (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isDigit && !isHex {
			return false
		}
	}
	return true
}

// looksLikeJSON is a shape check, not a parse.
//
// The value is stored as text and parsed by whoever reads it. This catches the
// mistake worth catching — a bare string or a truncated paste in a field declared
// as JSON — without this package taking a dependency on the structure of a
// setting it knows nothing about.
func looksLikeJSON(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return false
	}
	first, last := value[0], value[len(value)-1]
	return (first == '{' && last == '}') || (first == '[' && last == ']')
}

package postgres

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// SettingsRepo implements domain.SettingsRepository.
type SettingsRepo struct {
	db *gorm.DB
}

// NewSettingsRepo constructs the repository.
func NewSettingsRepo(db *gorm.DB) *SettingsRepo { return &SettingsRepo{db: db} }

var _ domain.SettingsRepository = (*SettingsRepo)(nil)

// All returns every setting, grouped for the admin form.
func (r *SettingsRepo) All(ctx context.Context) ([]domain.Setting, error) {
	var rows []model.Setting
	if err := r.db.WithContext(ctx).
		Order(`"group" ASC, sort_order ASC, key ASC`).
		Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Setting, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// Public returns only the settings marked safe to expose.
//
// A separate method rather than a filter argument, so a public handler cannot
// accidentally pass `false` and serve every setting. The dangerous option is not
// reachable from this call site at all.
func (r *SettingsRepo) Public(ctx context.Context) (domain.SettingsMap, error) {
	return r.mapWhere(ctx, r.db.WithContext(ctx).Where("is_public"))
}

// Map returns every setting as a key/value map, for server-side rendering.
func (r *SettingsRepo) Map(ctx context.Context) (domain.SettingsMap, error) {
	return r.mapWhere(ctx, r.db.WithContext(ctx))
}

func (r *SettingsRepo) mapWhere(_ context.Context, q *gorm.DB) (domain.SettingsMap, error) {
	var rows []model.Setting
	if err := q.Select("key", "value").Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make(domain.SettingsMap, len(rows))
	for _, row := range rows {
		out[row.Key] = row.Value
	}
	return out, nil
}

// ByKey loads one setting.
func (r *SettingsRepo) ByKey(ctx context.Context, key string) (*domain.Setting, error) {
	var row model.Setting
	if err := r.db.WithContext(ctx).First(&row, "key = ?", key).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// Upsert inserts or updates one setting by key.
func (r *SettingsRepo) Upsert(ctx context.Context, s *domain.Setting) error {
	return r.upsert(r.db.WithContext(ctx), s)
}

// UpsertMany applies a batch atomically.
//
// One transaction, because a settings form saves every field at once. A partial
// save would leave the site in a state the operator never chose — a new hero
// headline with the old subheadline, for instance.
func (r *SettingsRepo) UpsertMany(ctx context.Context, settings []domain.Setting) error {
	if len(settings) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range settings {
			if err := r.upsert(tx, &settings[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

// upsert is the shared conflict-on-key write.
//
// The DoUpdates list deliberately excludes `is_public`. Whether a setting is
// exposed publicly is a schema-level decision made when the setting is introduced,
// not something a value update should be able to flip — otherwise a settings save
// could quietly publish a private key.
func (r *SettingsRepo) upsert(db *gorm.DB, s *domain.Setting) error {
	if s.ID == uuid.Nil {
		s.ID = domain.NewID()
	}
	if s.Kind == "" {
		s.Kind = domain.SettingString
	}
	if s.Group == "" {
		s.Group = "general"
	}
	row := model.SettingFromDomain(*s)

	err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"value", "kind", "group", "label", "description", "sort_order",
		}),
	}).Create(&row).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

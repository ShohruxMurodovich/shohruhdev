package container

import (
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres"
)

// Repos holds the constructed repositories.
//
// Concrete types rather than the domain interfaces. The interfaces exist so use
// cases can depend on them; the container is where concrete types are chosen, so
// hiding them here would only obscure what is actually wired — and some
// repositories expose extra methods (seed upserts, filtered counts) that the ports
// deliberately do not declare.
type Repos struct {
	Projects  *postgres.ProjectRepo
	Blog      *postgres.BlogRepo
	Comments  *postgres.CommentRepo
	Profile   *postgres.ProfileRepo
	Taxonomy  *postgres.TaxonomyRepo
	Settings  *postgres.SettingsRepo
	Messages  *postgres.MessageRepo
	Users     *postgres.UserRepo
	Sessions  *postgres.SessionRepo
	Media     *postgres.MediaRepo
	Analytics *postgres.AnalyticsRepo
}

// initRepos constructs every repository.
//
// No error return and no failure path: a repository is a struct holding a *gorm.DB
// that has already been opened and pinged. Nothing here can fail, and pretending it
// can would add an error check at every call site that could never fire.
func (c *Container) initRepos() {
	c.Repos = &Repos{
		Projects:  postgres.NewProjectRepo(c.GORM),
		Blog:      postgres.NewBlogRepo(c.GORM),
		Comments:  postgres.NewCommentRepo(c.GORM),
		Profile:   postgres.NewProfileRepo(c.GORM),
		Taxonomy:  postgres.NewTaxonomyRepo(c.GORM),
		Settings:  postgres.NewSettingsRepo(c.GORM),
		Messages:  postgres.NewMessageRepo(c.GORM),
		Users:     postgres.NewUserRepo(c.GORM),
		Sessions:  postgres.NewSessionRepo(c.GORM),
		Media:     postgres.NewMediaRepo(c.GORM),
		Analytics: postgres.NewAnalyticsRepo(c.GORM),
	}
}

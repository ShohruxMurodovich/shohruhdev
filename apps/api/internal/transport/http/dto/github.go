package dto

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/githubstats"
)

// ContributionDay is one heatmap cell.
type ContributionDay struct {
	Date  Date `json:"date"`
	Count int  `json:"count"`
	// Level is GitHub's own 0–4 quartile bucket, reused so the rendered heatmap
	// matches the one on his profile. Recomputing buckets from raw counts would
	// produce a visually different graph for the same data.
	Level int `json:"level"`
}

// ContributionWeek is one column.
type ContributionWeek struct {
	Days []ContributionDay `json:"days"`
}

// ContributionCalendar is the heatmap.
type ContributionCalendar struct {
	TotalContributions int                `json:"total_contributions"`
	Weeks              []ContributionWeek `json:"weeks"`
	From               Date               `json:"from"`
	To                 Date               `json:"to"`
}

// Repository is a GitHub repository.
type Repository struct {
	Name          string   `json:"name"`
	FullName      string   `json:"full_name"`
	Description   string   `json:"description"`
	URL           string   `json:"url"`
	HomepageURL   string   `json:"homepage_url,omitempty"`
	Language      string   `json:"language,omitempty"`
	LanguageColor string   `json:"language_color,omitempty"`
	Stars         int      `json:"stars"`
	Forks         int      `json:"forks"`
	OpenIssues    int      `json:"open_issues"`
	Topics        []string `json:"topics"`
	Archived      bool     `json:"archived"`
	PushedAt      Date     `json:"pushed_at"`
}

// LanguageStat is one slice of the language chart.
type LanguageStat struct {
	Name    string  `json:"name"`
	Color   string  `json:"color"`
	Bytes   int64   `json:"bytes"`
	Percent float64 `json:"percent"`
}

// Commit is a recent commit.
type Commit struct {
	SHA        string `json:"sha"`
	ShortSHA   string `json:"short_sha"`
	Message    string `json:"message"`
	URL        string `json:"url"`
	Repository string `json:"repository"`
	Additions  int    `json:"additions"`
	Deletions  int    `json:"deletions"`
	// CommittedAt is a full timestamp here, not a date: the UI renders "3 hours
	// ago" for recent commits, which needs the time of day.
	CommittedAt string `json:"committed_at"`
}

// GitHubActivity is the /opensource payload.
type GitHubActivity struct {
	Username     string                `json:"username"`
	Calendar     *ContributionCalendar `json:"calendar"`
	Repositories []Repository          `json:"repositories"`
	Pinned       []Repository          `json:"pinned"`
	Languages    []LanguageStat        `json:"languages"`
	Commits      []Commit              `json:"commits"`

	// FetchedAt lets the UI say "updated 3 hours ago", which is the honest way to
	// present cached third-party data rather than implying it is live.
	FetchedAt string `json:"fetched_at"`
}

// GitHubActivityFrom maps the use-case payload.
func GitHubActivityFrom(a *githubstats.Activity) GitHubActivity {
	out := GitHubActivity{
		Username:     a.Username,
		Repositories: repositoriesFrom(a.Repositories),
		Pinned:       repositoriesFrom(a.Pinned),
		Languages:    make([]LanguageStat, 0, len(a.Languages)),
		Commits:      make([]Commit, 0, len(a.Commits)),
		FetchedAt:    a.FetchedAt.UTC().Format(time.RFC3339),
	}

	if a.Calendar != nil {
		cal := &ContributionCalendar{
			TotalContributions: a.Calendar.TotalContributions,
			Weeks:              make([]ContributionWeek, 0, len(a.Calendar.Weeks)),
			From:               DateFrom(a.Calendar.From),
			To:                 DateFrom(a.Calendar.To),
		}
		for _, w := range a.Calendar.Weeks {
			week := ContributionWeek{Days: make([]ContributionDay, 0, len(w.Days))}
			for _, d := range w.Days {
				week.Days = append(week.Days, ContributionDay{
					Date:  DateFrom(d.Date),
					Count: d.Count,
					Level: d.Level,
				})
			}
			cal.Weeks = append(cal.Weeks, week)
		}
		out.Calendar = cal
	}

	for _, l := range a.Languages {
		out.Languages = append(out.Languages, LanguageStat{
			Name:    l.Name,
			Color:   l.Color,
			Bytes:   l.Bytes,
			Percent: l.Percent,
		})
	}

	for _, c := range a.Commits {
		out.Commits = append(out.Commits, Commit{
			SHA: c.SHA,
			// Seven characters is git's own abbreviation length, so the value
			// matches what a developer would see locally.
			ShortSHA:    shortSHA(c.SHA),
			Message:     c.Message,
			URL:         c.URL,
			Repository:  c.Repository,
			Additions:   c.Additions,
			Deletions:   c.Deletions,
			CommittedAt: c.CommittedAt.UTC().Format(time.RFC3339),
		})
	}

	return out
}

func repositoriesFrom(repos []domain.Repository) []Repository {
	out := make([]Repository, 0, len(repos))
	for _, r := range repos {
		out = append(out, Repository{
			Name:          r.Name,
			FullName:      r.FullName,
			Description:   r.Description,
			URL:           r.URL,
			HomepageURL:   r.HomepageURL,
			Language:      r.Language,
			LanguageColor: r.LanguageColor,
			Stars:         r.Stars,
			Forks:         r.Forks,
			OpenIssues:    r.OpenIssues,
			Topics:        nonNilStrings(r.Topics),
			Archived:      r.IsArchived,
			PushedAt:      DateFrom(r.PushedAt),
		})
	}
	return out
}

func shortSHA(sha string) string {
	if len(sha) <= 7 {
		return sha
	}
	return sha[:7]
}

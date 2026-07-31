package github

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// GraphQL documents and their response shapes.
//
// Kept together and separate from the client so a query and the struct that decodes
// it are visible in one screen. The commonest GraphQL bug is a field renamed in one
// place and not the other, which produces a zero value rather than an error.
//
// Every query names only the fields actually used. GraphQL bills by query cost, so
// an over-broad selection set spends the rate-limit budget on data nobody renders.

const calendarQuery = `
query ContributionCalendar($login: String!, $from: DateTime!, $to: DateTime!) {
  user(login: $login) {
    contributionsCollection(from: $from, to: $to) {
      contributionCalendar {
        totalContributions
        weeks {
          contributionDays {
            date
            contributionCount
            contributionLevel
          }
        }
      }
    }
  }
}`

type calendarResponse struct {
	User struct {
		ContributionsCollection struct {
			ContributionCalendar struct {
				TotalContributions int `json:"totalContributions"`
				Weeks              []struct {
					ContributionDays []struct {
						Date              string `json:"date"`
						ContributionCount int    `json:"contributionCount"`
						ContributionLevel string `json:"contributionLevel"`
					} `json:"contributionDays"`
				} `json:"weeks"`
			} `json:"contributionCalendar"`
		} `json:"contributionsCollection"`
	} `json:"user"`
}

// repositoryNode is the shared repository selection, reused by three queries so
// their mapping cannot drift apart.
type repositoryNode struct {
	Name          string `json:"name"`
	NameWithOwner string `json:"nameWithOwner"`
	Description   string `json:"description"`
	URL           string `json:"url"`
	HomepageURL   string `json:"homepageUrl"`
	IsFork        bool   `json:"isFork"`
	IsArchived    bool   `json:"isArchived"`
	PushedAt      string `json:"pushedAt"`
	CreatedAt     string `json:"createdAt"`

	StargazerCount int `json:"stargazerCount"`
	ForkCount      int `json:"forkCount"`

	Watchers struct {
		TotalCount int `json:"totalCount"`
	} `json:"watchers"`
	Issues struct {
		TotalCount int `json:"totalCount"`
	} `json:"issues"`

	PrimaryLanguage *struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	} `json:"primaryLanguage"`

	RepositoryTopics struct {
		Nodes []struct {
			Topic struct {
				Name string `json:"name"`
			} `json:"topic"`
		} `json:"nodes"`
	} `json:"repositoryTopics"`
}

func (n repositoryNode) toDomain() domain.Repository {
	out := domain.Repository{
		Name:        n.Name,
		FullName:    n.NameWithOwner,
		Description: n.Description,
		URL:         n.URL,
		HomepageURL: n.HomepageURL,
		Stars:       n.StargazerCount,
		Forks:       n.ForkCount,
		Watchers:    n.Watchers.TotalCount,
		OpenIssues:  n.Issues.TotalCount,
		IsFork:      n.IsFork,
		IsArchived:  n.IsArchived,
		PushedAt:    parseTime(n.PushedAt),
		CreatedAt:   parseTime(n.CreatedAt),
		Topics:      make([]string, 0, len(n.RepositoryTopics.Nodes)),
	}
	// primaryLanguage is null for a repository with no detected language — an
	// empty one, or one containing only data files.
	if n.PrimaryLanguage != nil {
		out.Language = n.PrimaryLanguage.Name
		out.LanguageColor = n.PrimaryLanguage.Color
	}
	for _, t := range n.RepositoryTopics.Nodes {
		out.Topics = append(out.Topics, t.Topic.Name)
	}
	return out
}

const repositoryFields = `
    name
    nameWithOwner
    description
    url
    homepageUrl
    isFork
    isArchived
    pushedAt
    createdAt
    stargazerCount
    forkCount
    watchers { totalCount }
    issues(states: OPEN) { totalCount }
    primaryLanguage { name color }
    repositoryTopics(first: 8) { nodes { topic { name } } }`

// repositoriesQuery lists owned, public, non-fork repositories.
//
// ownerAffiliations: OWNER excludes repositories he merely contributes to, which
// would otherwise appear on an /opensource page as if they were his projects.
const repositoriesQuery = `
query Repositories($login: String!, $limit: Int!) {
  user(login: $login) {
    repositories(
      first: $limit
      privacy: PUBLIC
      isFork: false
      ownerAffiliations: [OWNER]
      orderBy: { field: PUSHED_AT, direction: DESC }
    ) {
      nodes {` + repositoryFields + `
      }
    }
  }
}`

type repositoriesResponse struct {
	User struct {
		Repositories struct {
			Nodes []repositoryNode `json:"nodes"`
		} `json:"repositories"`
	} `json:"user"`
}

// pinnedQuery returns the profile's pinned items.
//
// `... on Repository` is required because PinnedItems is a union that also contains
// gists; without the inline fragment the query is invalid.
const pinnedQuery = `
query Pinned($login: String!) {
  user(login: $login) {
    pinnedItems(first: 6, types: [REPOSITORY]) {
      nodes {
        ... on Repository {` + repositoryFields + `
        }
      }
    }
  }
}`

type pinnedResponse struct {
	User struct {
		PinnedItems struct {
			Nodes []repositoryNode `json:"nodes"`
		} `json:"pinnedItems"`
	} `json:"user"`
}

// languagesQuery collects language byte counts per repository.
//
// Aggregated client-side because GraphQL has no cross-repository sum. 100 is the
// page ceiling; a profile with more than 100 public repositories would need cursor
// pagination, which is not worth the cost for a language chart.
const languagesQuery = `
query Languages($login: String!) {
  user(login: $login) {
    repositories(
      first: 100
      privacy: PUBLIC
      isFork: false
      ownerAffiliations: [OWNER]
    ) {
      nodes {
        languages(first: 10, orderBy: { field: SIZE, direction: DESC }) {
          edges {
            size
            node { name color }
          }
        }
      }
    }
  }
}`

type languagesResponse struct {
	User struct {
		Repositories struct {
			Nodes []struct {
				Languages struct {
					Edges []struct {
						Size int64 `json:"size"`
						Node struct {
							Name  string `json:"name"`
							Color string `json:"color"`
						} `json:"node"`
					} `json:"edges"`
				} `json:"languages"`
			} `json:"nodes"`
		} `json:"repositories"`
	} `json:"user"`
}

// commitsQuery walks the default branch history of the most recently pushed
// repositories.
const commitsQuery = `
query RecentCommits($login: String!, $repos: Int!, $commits: Int!) {
  user(login: $login) {
    repositories(
      first: $repos
      privacy: PUBLIC
      isFork: false
      ownerAffiliations: [OWNER]
      orderBy: { field: PUSHED_AT, direction: DESC }
    ) {
      nodes {
        nameWithOwner
        defaultBranchRef {
          target {
            ... on Commit {
              history(first: $commits) {
                nodes {
                  oid
                  message
                  url
                  additions
                  deletions
                  committedDate
                }
              }
            }
          }
        }
      }
    }
  }
}`

type commitsResponse struct {
	User struct {
		Repositories struct {
			Nodes []struct {
				NameWithOwner    string `json:"nameWithOwner"`
				DefaultBranchRef *struct {
					Target struct {
						History struct {
							Nodes []struct {
								OID           string `json:"oid"`
								Message       string `json:"message"`
								URL           string `json:"url"`
								Additions     int    `json:"additions"`
								Deletions     int    `json:"deletions"`
								CommittedDate string `json:"committedDate"`
							} `json:"nodes"`
						} `json:"history"`
					} `json:"target"`
				} `json:"defaultBranchRef"`
			} `json:"nodes"`
		} `json:"repositories"`
	} `json:"user"`
}

// parseTime decodes a GitHub timestamp, yielding the zero time on failure.
//
// A malformed timestamp on one repository should leave that card without a date,
// not fail the whole listing.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

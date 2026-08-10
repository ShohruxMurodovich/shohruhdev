package contact

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

/*
The inbox.

In the contact package rather than a separate one, because the submission path
and the triage path are two ends of the same object and the spam scoring is
shared knowledge between them: a message marked spam here should inform what the
heuristic does next, and that only works if they can see each other.

Nothing here is cached. An inbox that lags is an inbox somebody replies to twice.
*/

// InboxQuery is a list request.
type InboxQuery struct {
	Page    int
	PerPage int
	Sort    string
	Status  domain.MessageStatus
	Search  string
	// IncludeSpam surfaces the quarantine. Off by default, because the whole
	// point of the spam bucket is not to be in the way — but reachable, because
	// a real enquiry scored as spam is a lost client and the only way to find one
	// is to look.
	IncludeSpam    bool
	IncludeDeleted bool
}

// Inbox returns a page of submissions.
func (s *Service) Inbox(ctx context.Context, q InboxQuery) (domain.Page[domain.Message], error) {
	var zero domain.Page[domain.Message]

	if q.Status != "" && !q.Status.Valid() {
		return zero, domain.NewValidationError(domain.FieldError{
			Field:   "status",
			Message: "must be one of new, read, replied, archived, spam",
		})
	}

	page := domain.NewPageRequest(q.Page, q.PerPage)
	if q.Sort != "" {
		fields, unknown := domain.ParseSort(q.Sort, domain.MessageSortColumns)
		if len(unknown) > 0 {
			return zero, domain.NewValidationError(domain.FieldError{
				Field:   "sort",
				Message: "unknown sort field(s): " + strings.Join(unknown, ", "),
			})
		}
		page.Sort = fields
	}

	return s.repo.List(ctx, domain.MessageFilter{
		Status:         q.Status,
		Search:         q.Search,
		IncludeSpam:    q.IncludeSpam,
		IncludeDeleted: q.IncludeDeleted,
	}, page)
}

// Message loads one submission.
func (s *Service) Message(ctx context.Context, id uuid.UUID) (*domain.Message, error) {
	return s.repo.ByID(ctx, id)
}

// TriageInput is a status or notes change.
//
// Deliberately narrow: status and notes, and nothing else. The name, address,
// subject and body are a record of what somebody actually sent, and no part of the
// admin should be able to rewrite them. A record that can be edited is not a
// record.
type TriageInput struct {
	Status domain.MessageStatus
	Notes  string
}

// Triage updates a message's handling state.
func (s *Service) Triage(ctx context.Context, id uuid.UUID, in TriageInput) (*domain.Message, error) {
	message, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if in.Status != "" {
		if !in.Status.Valid() {
			return nil, domain.NewValidationError(domain.FieldError{
				Field:   "status",
				Message: "must be one of new, read, replied, archived, spam",
			})
		}
		message.Status = in.Status
	}
	message.Notes = strings.TrimSpace(in.Notes)

	if err := s.repo.Update(ctx, message); err != nil {
		return nil, err
	}

	s.log.Info("message triaged",
		slog.String("id", id.String()),
		slog.String("status", string(message.Status)))
	return message, nil
}

// MarkRead is the shortcut the detail view calls on open.
//
// Only ever new → read. A message the operator has already replied to or archived
// must not be dragged backwards by the act of looking at it again, which is
// exactly what an unconditional write would do.
func (s *Service) MarkRead(ctx context.Context, id uuid.UUID) error {
	message, err := s.repo.ByID(ctx, id)
	if err != nil {
		return err
	}
	if message.Status != domain.MessageNew {
		return nil
	}
	message.Status = domain.MessageRead
	return s.repo.Update(ctx, message)
}

// Delete moves a message to the bin.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.log.Info("message deleted", slog.String("id", id.String()))
	return nil
}

// UnreadCount is the sidebar badge.
func (s *Service) UnreadCount(ctx context.Context) (int64, error) {
	return s.repo.CountUnread(ctx)
}

// Package media handles the asset library: upload grants, verification and the
// orphan sweep.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/imaging"
)

/*
The upload flow, and why it has three steps.

    1. POST /admin/media/upload   → the API validates and returns a presigned PUT
    2. PUT  <presigned URL>       → the BROWSER uploads straight to storage
    3. POST /admin/media/{id}/complete → the API reads the bytes back and verifies

Step 2 bypasses the API entirely, which is the point: a 10 MiB image would
otherwise occupy an API worker for the whole of somebody's upstream, and eight
concurrent uploads would occupy eight.

The cost of that is that nothing has looked at the content. The storage server
enforced the Content-Type HEADER signed into the grant, but a header is a claim
about bytes, not a property of them — so step 3 exists, and until it succeeds the
row is not usable. An upload that never completes is swept.
*/

// Service is the media use case.
type Service struct {
	repo    Repository
	storage domain.Storage
	clock   domain.Clock
	log     *slog.Logger
}

/*
Repository is the persistence surface this use case needs.

Wider than domain.MediaRepository by three methods the port deliberately does not
declare, because each has exactly one legitimate caller:

  - Purge, for the sweep and for discarding a rejected upload
  - MarkVerified, for the one moment size and checksum may be written
  - TotalBytes, for the dashboard

Declared as an interface here rather than taking the concrete *postgres.MediaRepo,
so the service stays constructible from a fake.
*/
type Repository interface {
	domain.MediaRepository
	Purge(ctx context.Context, id uuid.UUID) error
	MarkVerified(ctx context.Context, id uuid.UUID, v domain.MediaVerification) error
	TotalBytes(ctx context.Context) (int64, error)
}

// New constructs the service.
//
// storage may be nil. Object storage is optional in the same way SMTP is: every
// page still renders, uploads report ErrStorageUnavailable, and the operator gets
// a warning at boot rather than a process that refuses to start.
func New(repo Repository, storage domain.Storage, clock domain.Clock, log *slog.Logger) *Service {
	return &Service{
		repo:    repo,
		storage: storage,
		clock:   clock,
		log:     log,
	}
}

// Errors returned by this use case.
var (
	// ErrStorageUnavailable means object storage is not configured.
	ErrStorageUnavailable = errors.New("media: object storage is not configured")
	// ErrNotReady means the upload has not been verified yet.
	ErrNotReady = errors.New("media: upload has not been completed")
)

// UploadRequest is a request for an upload grant.
type UploadRequest struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	Alt         string
	Caption     string
	UploadedBy  uuid.UUID
}

// Grant is a presigned upload plus the row it will fill.
type Grant struct {
	Media  domain.Media
	Upload domain.PresignedUpload
}

/*
RequestUpload validates a proposed upload and returns a grant.

The MIME type is checked against the allowlist HERE, before any grant exists,
because the grant signs the type in — issuing one for a type we would later
refuse just moves the rejection to a point where an object already exists.

The object key is built from server-controlled parts only. The client's filename
contributes nothing to it: it is kept for display, and a name like
`../../etc/passwd` or `invoice.pdf.html` is a display string rather than a path.
*/
func (s *Service) RequestUpload(ctx context.Context, in UploadRequest) (*Grant, error) {
	if s.storage == nil {
		return nil, ErrStorageUnavailable
	}

	contentType := strings.ToLower(strings.TrimSpace(in.ContentType))
	kind, ok := domain.KindForMIME(contentType)
	if !ok {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "content_type",
			Message: "must be one of " + allowedTypesList(),
		})
	}
	if in.SizeBytes <= 0 || in.SizeBytes > domain.MaxUploadBytes {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "size_bytes",
			Message: fmt.Sprintf("must be between 1 and %d bytes", domain.MaxUploadBytes),
		})
	}
	// Alt text is required for images and meaningless for documents. Enforced at
	// the use case rather than the schema, because "required unless it is a PDF"
	// is a rule about the product, not about the data.
	if kind == domain.MediaImage && strings.TrimSpace(in.Alt) == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "alt",
			Message: "is required for images, so the site stays usable without them",
		})
	}

	now := s.clock.Now()
	key, ok := domain.BuildObjectKey(kind, contentType, now.Year(), int(now.Month()))
	if !ok {
		// Unreachable: KindForMIME already accepted the type, and the two
		// allowlists are the same map. Checked anyway, because an empty key would
		// presign a grant for the bucket root.
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "content_type", Message: "is not an uploadable type",
		})
	}

	row := domain.Media{
		ID:           domain.NewID(),
		Key:          key,
		Bucket:       s.storage.Bucket(),
		OriginalName: sanitiseFilename(in.Filename),
		MimeType:     contentType,
		Kind:         kind,
		SizeBytes:    in.SizeBytes,
		Alt:          strings.TrimSpace(in.Alt),
		Caption:      strings.TrimSpace(in.Caption),
		// Checksum stays EMPTY until the upload is verified. That is the ready
		// flag: the schema's dedup index is already partial on `checksum <> ''`,
		// so an unverified row is naturally excluded from it, and no status
		// column or migration is needed to express "not usable yet".
		Checksum: "",
	}
	if in.UploadedBy != uuid.Nil {
		id := in.UploadedBy
		row.UploadedByID = &id
	}

	if err := s.repo.Create(ctx, &row); err != nil {
		return nil, err
	}

	grant, err := s.storage.PresignPut(ctx, key, contentType, in.SizeBytes, 0)
	if err != nil {
		// The row exists and its object never will. Purge it now rather than
		// leaving the sweep to find it in an hour — the failure is known here.
		if purgeErr := s.repo.Purge(ctx, row.ID); purgeErr != nil {
			s.log.Error("could not purge a media row after a failed presign",
				slog.String("media_id", row.ID.String()),
				slog.String("error", purgeErr.Error()))
		}
		return nil, err
	}
	grant.MediaID = row.ID

	s.log.Info("issued an upload grant",
		slog.String("media_id", row.ID.String()),
		slog.String("kind", string(kind)),
		slog.String("mime", contentType),
		slog.Int64("size", in.SizeBytes))

	return &Grant{Media: row, Upload: *grant}, nil
}

/*
CompleteUpload verifies what actually landed in the bucket.

── THIS IS THE SECURITY BOUNDARY ──

Everything before this point trusted the client's description of the file. Here
the bytes are read back and asked what they are, and a mismatch is destructive:
the object is deleted and the row purged, because an object that lied about its
type has no legitimate use and leaving it in the bucket leaves a URL that serves
it.

The measured values replace the declared ones. Width, height, size and checksum
all come from the content — the client's numbers were only ever used to bound the
grant.
*/
func (s *Service) CompleteUpload(ctx context.Context, id uuid.UUID) (*domain.Media, error) {
	if s.storage == nil {
		return nil, ErrStorageUnavailable
	}

	row, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if row.Checksum != "" {
		// Already verified. Completing twice is normal — a client retrying after
		// a timeout — and must not re-read a ten-megabyte object.
		return row, nil
	}

	object, err := s.storage.Get(ctx, row.Key)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("%w: nothing was uploaded to %s", ErrNotReady, row.Key)
		}
		return nil, err
	}
	defer func() { _ = object.Close() }()

	probe, err := imaging.Inspect(object, row.MimeType, domain.MaxUploadBytes)
	if err != nil {
		detected := "unknown"
		if probe != nil {
			detected = probe.DetectedMIME
		}
		s.log.Warn("rejected an upload whose content did not match its declared type",
			slog.String("media_id", row.ID.String()),
			slog.String("declared", row.MimeType),
			slog.String("detected", detected),
			slog.String("key", row.Key))

		s.destroy(ctx, *row)

		return nil, domain.NewValidationError(domain.FieldError{
			Field: "file",
			Message: fmt.Sprintf(
				"content is %s, not the declared %s; the upload was discarded",
				detected, row.MimeType),
		})
	}

	row.SizeBytes = probe.SizeBytes
	row.Checksum = probe.Checksum
	row.Width, row.Height = probe.Width, probe.Height

	/*
	 The placeholder is generated from the bytes we already hold, and its failure
	 is NOT fatal.

	 AVIF is the case: identifiable from its header, decodable by nothing in the
	 module graph. An AVIF upload is perfectly valid and simply renders without a
	 blur placeholder, which is a cosmetic loss during load — not a reason to
	 refuse the file.
	*/
	if row.Kind == domain.MediaImage {
		if blur, err := s.blurFor(ctx, row.Key); err != nil {
			s.log.Info("no blur placeholder for this asset",
				slog.String("media_id", row.ID.String()),
				slog.String("mime", row.MimeType),
				slog.String("reason", err.Error()))
		} else {
			row.BlurDataURL = blur
		}
	}

	// Deduplication is reported, not enforced. Two posts legitimately sharing a
	// cover image is fine, and silently returning the earlier row would leave the
	// caller holding an ID it did not upload — with someone else's alt text.
	if existing, err := s.repo.ByChecksum(ctx, row.Checksum); err == nil && existing.ID != row.ID {
		s.log.Info("this content is already in the library",
			slog.String("media_id", row.ID.String()),
			slog.String("duplicate_of", existing.ID.String()))
	}

	if err := s.updateVerified(ctx, row); err != nil {
		return nil, err
	}

	s.log.Info("upload verified",
		slog.String("media_id", row.ID.String()),
		slog.String("mime", row.MimeType),
		slog.Int("width", row.Width),
		slog.Int("height", row.Height),
		slog.Int64("bytes", row.SizeBytes))

	return row, nil
}

// blurFor re-reads the object to build a placeholder.
//
// A second read rather than buffering the first: Inspect streams through up to
// ten megabytes, and holding all of it in memory for every concurrent upload — to
// produce a value of a few hundred bytes — trades a large amount of the wrong
// resource for a small amount of the right one.
func (s *Service) blurFor(ctx context.Context, key string) (string, error) {
	object, err := s.storage.Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer func() { _ = object.Close() }()

	content, err := readAtMost(object, domain.MaxUploadBytes)
	if err != nil {
		return "", err
	}
	return imaging.BlurDataURL(content)
}

// destroy removes both halves of a rejected upload.
//
// Object first, then row. The other order would leave an object with no row —
// invisible to the sweep, and paid for forever.
func (s *Service) destroy(ctx context.Context, row domain.Media) {
	if err := s.storage.Delete(ctx, row.Key); err != nil {
		s.log.Error("could not delete a rejected object",
			slog.String("key", row.Key),
			slog.String("error", err.Error()))
		// Fall through and purge the row anyway. The sweep cannot help here —
		// it finds orphaned ROWS — so leaving the row would only hide the
		// problem behind a record of an object we already know is bad.
	}
	if err := s.repo.Purge(ctx, row.ID); err != nil {
		s.log.Error("could not purge a rejected media row",
			slog.String("media_id", row.ID.String()),
			slog.String("error", err.Error()))
	}
}

// updateVerified writes the measured values.
//
// Update's column list covers alt, caption, dimensions, blur and name — NOT size
// or checksum, which the repository refuses to change because they describe an
// object that exists in storage. Verification is the one moment they may
// legitimately be written, so it goes through its own narrow method rather than
// widening the general updater for everybody.
func (s *Service) updateVerified(ctx context.Context, row *domain.Media) error {
	return s.repo.MarkVerified(ctx, row.ID, domain.MediaVerification{
		Checksum:    row.Checksum,
		SizeBytes:   row.SizeBytes,
		Width:       row.Width,
		Height:      row.Height,
		BlurDataURL: row.BlurDataURL,
	})
}

// readAtMost drains a reader with a hard ceiling.
//
// io.ReadAll on a network stream is unbounded: a storage server that keeps
// sending — through a bug, or because something replaced the object with
// something enormous between the two reads — would grow this buffer until the
// process is killed.
func readAtMost(r io.Reader, limit int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return nil, fmt.Errorf("media: read object: %w", err)
	}
	return content, nil
}

// List returns a page of the library.
func (s *Service) List(ctx context.Context, f domain.MediaFilter, p domain.PageRequest) (domain.Page[domain.Media], error) {
	return s.repo.List(ctx, f, p)
}

// ByID loads one asset.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (*domain.Media, error) {
	return s.repo.ByID(ctx, id)
}

// UpdateMetadata edits the human-facing fields.
func (s *Service) UpdateMetadata(ctx context.Context, id uuid.UUID, alt, caption string) (*domain.Media, error) {
	row, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if row.Kind == domain.MediaImage && strings.TrimSpace(alt) == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "alt",
			Message: "is required for images",
		})
	}
	row.Alt = strings.TrimSpace(alt)
	row.Caption = strings.TrimSpace(caption)
	if err := s.repo.Update(ctx, row); err != nil {
		return nil, err
	}
	return row, nil
}

// Delete hides an asset. The object stays until the sweep confirms nothing
// references it — see MediaRepo.SoftDelete.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.SoftDelete(ctx, id)
}

// SweepResult reports what a sweep did.
type SweepResult struct {
	Examined int
	Deleted  int
	Failed   int
}

/*
SweepOrphans deletes assets nothing references.

Abandoned uploads are normal: a tab closed mid-PUT, a file picked and then
replaced, a rejected verification whose delete failed. Without a sweep they
accumulate in the bucket forever, and storage is billed for bytes that no URL on
the site points at.

`olderThan` is the safety margin, and it is not optional. An asset uploaded a
minute ago is unreferenced because the editor has not pressed save yet — sweeping
with no grace period deletes images out from under an open form.
*/
func (s *Service) SweepOrphans(ctx context.Context, olderThan time.Duration, limit int) (*SweepResult, error) {
	if s.storage == nil {
		return nil, ErrStorageUnavailable
	}
	if olderThan < time.Hour {
		// A floor rather than an error. The caller is a cron entry, and the
		// failure mode of a too-short window is deleting live assets.
		olderThan = time.Hour
	}

	cutoff := s.clock.Now().Add(-olderThan)
	rows, err := s.repo.Orphaned(ctx, cutoff, limit)
	if err != nil {
		return nil, err
	}

	res := &SweepResult{Examined: len(rows)}
	for _, row := range rows {
		if err := s.storage.Delete(ctx, row.Key); err != nil {
			s.log.Error("could not delete an orphaned object",
				slog.String("key", row.Key), slog.String("error", err.Error()))
			res.Failed++
			// The row is LEFT IN PLACE. Purging it now would lose the only record
			// of which object to retry, and the next sweep would never see it.
			continue
		}
		if err := s.repo.Purge(ctx, row.ID); err != nil {
			s.log.Error("could not purge an orphaned media row",
				slog.String("media_id", row.ID.String()), slog.String("error", err.Error()))
			res.Failed++
			continue
		}
		res.Deleted++
	}

	if res.Deleted > 0 || res.Failed > 0 {
		s.log.Info("media sweep complete",
			slog.Int("examined", res.Examined),
			slog.Int("deleted", res.Deleted),
			slog.Int("failed", res.Failed))
	}
	return res, nil
}

// TotalBytes reports the library's footprint, for the dashboard.
func (s *Service) TotalBytes(ctx context.Context) (int64, error) {
	return s.repo.TotalBytes(ctx)
}

// PublicURL returns the browser-facing URL for an asset.
func (s *Service) PublicURL(key string) string {
	if s.storage == nil {
		return ""
	}
	return s.storage.PublicURL(key)
}

// Available reports whether uploads are possible.
func (s *Service) Available() bool { return s.storage != nil }

// sanitiseFilename keeps a display name and nothing else.
//
// The value is never a path — object keys are built from server-controlled parts
// — but it IS rendered in the admin, so control characters and an unbounded
// length are worth removing at the boundary rather than at every render.
func sanitiseFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F {
			return -1
		}
		return r
	}, name)
	// Drop any directory portion a browser may have sent. Firefox sends a bare
	// name, but a directory upload or a crafted multipart body can carry one.
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	const maxDisplayLen = 200
	if len(name) > maxDisplayLen {
		name = name[:maxDisplayLen]
	}
	return name
}

func allowedTypesList() string {
	out := make([]string, 0, len(domain.AllowedImageTypes)+len(domain.AllowedDocumentTypes))
	for mime := range domain.AllowedImageTypes {
		out = append(out, mime)
	}
	for mime := range domain.AllowedDocumentTypes {
		out = append(out, mime)
	}
	sortStrings(out)
	return strings.Join(out, ", ")
}

// sortStrings is an insertion sort over a handful of entries, so the error
// message is stable across runs. Go's map iteration order is randomised, and an
// error string that changes between identical requests is one nobody can test
// against.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

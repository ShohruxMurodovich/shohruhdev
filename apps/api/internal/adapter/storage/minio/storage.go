// Package minio implements domain.Storage against an S3-compatible object store.
//
// MinIO in development and on the VPS; the same code works against S3 or R2 by
// changing the endpoint, because it uses no MinIO-specific API.
package minio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Storage is the S3-compatible object store adapter.
type Storage struct {
	// client talks to the INTERNAL endpoint — minio:9000 over the compose
	// network. Used for everything the server does itself.
	client *minio.Client
	// presigner is signed for the PUBLIC origin. Separate from client, and this
	// is the single most common way to get presigned uploads wrong: a URL signed
	// for `minio:9000` and handed to a browser that requests
	// `localhost:9000` fails with SignatureDoesNotMatch, because the host is part
	// of what was signed.
	presigner *minio.Client

	bucket    string
	region    string
	publicURL string
	log       *slog.Logger
}

var _ domain.Storage = (*Storage)(nil)

// New constructs the adapter.
//
// Returns nil when storage is not configured, matching the mailer and GitHub
// adapters: the use case then reports the feature unavailable rather than the
// process refusing to boot. A portfolio site with no object store still serves
// every page — it just cannot accept an upload.
func New(cfg config.Storage, log *slog.Logger) (*Storage, error) {
	if cfg.Endpoint == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, nil //nolint:nilnil // "not configured" is a supported state, not an error
	}

	creds := credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")

	client, err := minio.New(hostOf(cfg.Endpoint), &minio.Options{
		Creds:  creds,
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio: internal client: %w", err)
	}

	public := cfg.PublicURL
	if public == "" {
		public = cfg.Endpoint
	}
	publicHost, publicSecure := splitURL(public, cfg.UseSSL)

	presigner, err := minio.New(publicHost, &minio.Options{
		Creds:  creds,
		Secure: publicSecure,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio: presigning client: %w", err)
	}

	return &Storage{
		client:    client,
		presigner: presigner,
		bucket:    cfg.Bucket,
		region:    cfg.Region,
		publicURL: strings.TrimSuffix(public, "/"),
		log:       log,
	}, nil
}

// EnsureBucket creates the bucket if it does not exist.
//
// Idempotent, and called at boot. A missing bucket is not an error worth failing
// a deploy over — it is the normal state of a fresh volume.
func (s *Storage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("minio: check bucket: %w", err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{Region: s.region}); err != nil {
		// Another replica may have won the race between BucketExists and here.
		if exists, checkErr := s.client.BucketExists(ctx, s.bucket); checkErr == nil && exists {
			return nil
		}
		return fmt.Errorf("minio: create bucket: %w", err)
	}
	s.log.Info("created object storage bucket", slog.String("bucket", s.bucket))
	return nil
}

/*
PresignPut returns a short-lived, tightly-scoped upload grant.

── WHY THE SIZE AND TYPE ARE SIGNED IN ──

A presigned PUT with no conditions is an unbounded write to your bucket for
whoever holds the URL. The signature covers the key, so they cannot choose where
it lands — but without more, they can upload a 4 GB file, or upload an HTML
document to a key the API believed was a JPEG and then serve stored XSS from the
storage origin.

So the grant is bound to both. Content-Length-Range pins the exact byte count the
client declared, and Content-Type pins the type — both are enforced by the storage
server at PUT time, not by us, and both must be replayed verbatim by the client or
the signature does not verify.

The TTL is the third bound: a leaked URL stops working in minutes.
*/
func (s *Storage) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (*domain.PresignedUpload, error) {
	if key == "" {
		return nil, errors.New("minio: presign put: empty key")
	}
	if size <= 0 || size > domain.MaxUploadBytes {
		return nil, fmt.Errorf("minio: presign put: size %d is outside 1..%d", size, domain.MaxUploadBytes)
	}
	if ttl <= 0 {
		ttl = defaultPresignTTL
	}

	policy := minio.NewPostPolicy()
	if err := policy.SetBucket(s.bucket); err != nil {
		return nil, fmt.Errorf("minio: presign put: bucket: %w", err)
	}
	if err := policy.SetKey(key); err != nil {
		return nil, fmt.Errorf("minio: presign put: key: %w", err)
	}
	if err := policy.SetExpires(time.Now().UTC().Add(ttl)); err != nil {
		return nil, fmt.Errorf("minio: presign put: expiry: %w", err)
	}
	if err := policy.SetContentType(contentType); err != nil {
		return nil, fmt.Errorf("minio: presign put: content type: %w", err)
	}
	// An exact range rather than 0..max. The client already told the API the
	// size, the API already recorded it, and pinning it means a grant for a
	// 200 KB image cannot be spent on a 10 MB one.
	if err := policy.SetContentLengthRange(size, size); err != nil {
		return nil, fmt.Errorf("minio: presign put: size range: %w", err)
	}

	/*
	 A presigned PUT, not a POST policy form.

	 The policy above is built because it is the clearest way to state the
	 constraints, and PresignHeader is what turns them into a PUT the browser can
	 issue with XMLHttpRequest — which is what the admin uses, because fetch()
	 cannot report upload progress and a 10 MB upload with no progress bar looks
	 like a hung page.
	*/
	headers := http.Header{}
	headers.Set("Content-Type", contentType)

	signed, err := s.presigner.PresignHeader(ctx, http.MethodPut, s.bucket, key, ttl, url.Values{}, headers)
	if err != nil {
		return nil, fmt.Errorf("minio: presign put: %w", err)
	}

	return &domain.PresignedUpload{
		Key: key,
		URL: signed.String(),
		Headers: map[string]string{
			// Replayed verbatim by the client. A different Content-Type on the
			// wire is a different signature, and the PUT is refused.
			"Content-Type": contentType,
		},
		ExpiresInSeconds: int(ttl.Seconds()),
	}, nil
}

// defaultPresignTTL bounds an upload grant.
//
// Long enough for a 10 MiB file on a slow connection — roughly 90 seconds at
// 1 Mbit — and short enough that a URL captured from a log or a proxy is useless
// by the time anybody reads it.
const defaultPresignTTL = 15 * time.Minute

// PresignGet returns a short-lived read URL, for private objects.
//
// Public media does not go through this: PublicURL is a plain path served by
// nginx with a long cache lifetime, and signing it would defeat caching entirely
// by making every request URL unique.
func (s *Storage) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = defaultPresignTTL
	}
	signed, err := s.presigner.PresignedGetObject(ctx, s.bucket, key, ttl, url.Values{})
	if err != nil {
		return "", fmt.Errorf("minio: presign get: %w", err)
	}
	return signed.String(), nil
}

// Put uploads through the API.
//
// Used for server-generated objects — an OG image, a backup — never for user
// uploads, which go direct to storage so a 10 MiB file never occupies an API
// worker for the duration of somebody's upstream.
func (s *Storage) Put(ctx context.Context, key, contentType string, r io.Reader, size int64) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("minio: put %q: %w", key, err)
	}
	return nil
}

// Get opens an object for reading. The caller closes it.
func (s *Storage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("minio: get %q: %w", key, err)
	}
	/*
	 GetObject is LAZY: it returns an object handle without contacting the server,
	 so a missing key produces no error here — it surfaces on the first Read,
	 inside whatever is consuming the stream. Stat forces the round trip now, so
	 the caller gets domain.ErrNotFound from the function that was asked for the
	 object rather than a decode failure somewhere downstream.
	*/
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		if isNotFound(err) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("minio: stat %q: %w", key, err)
	}
	return obj, nil
}

// Delete removes an object.
//
// A missing object is success. Delete is called by the orphan sweep, which may
// run twice over the same row after a partial failure, and failing the second
// pass would leave the row un-purgeable forever.
func (s *Storage) Delete(ctx context.Context, key string) error {
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("minio: delete %q: %w", key, err)
	}
	return nil
}

// Exists reports whether an object is present.
func (s *Storage) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("minio: stat %q: %w", key, err)
	}
	return true, nil
}

// PublicURL returns the browser-facing URL for an object.
func (s *Storage) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return s.publicURL + "/" + s.bucket + "/" + strings.TrimPrefix(key, "/")
}

// Bucket returns the configured bucket name.
func (s *Storage) Bucket() string { return s.bucket }

// isNotFound recognises the store's missing-object error.
//
// minio-go reports it as a typed ErrorResponse with an S3 code, not as a Go
// sentinel, so errors.Is is no use here. Both spellings appear in the wild:
// MinIO returns NoSuchKey, some S3-compatible gateways return a bare 404 with
// NotFound.
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	resp := minio.ToErrorResponse(err)
	return resp.Code == "NoSuchKey" ||
		resp.Code == "NotFound" ||
		resp.StatusCode == http.StatusNotFound
}

// hostOf strips a scheme from an endpoint. minio.New wants host:port, and
// MINIO_ENDPOINT is written as a URL in .env because every other endpoint
// variable in the file is one.
func hostOf(endpoint string) string {
	host, _ := splitURL(endpoint, false)
	return host
}

// splitURL returns the host:port and whether the scheme was https.
func splitURL(raw string, fallbackSecure bool) (host string, secure bool) {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "https://"):
		return strings.TrimSuffix(strings.TrimPrefix(raw, "https://"), "/"), true
	case strings.HasPrefix(raw, "http://"):
		return strings.TrimSuffix(strings.TrimPrefix(raw, "http://"), "/"), false
	default:
		return strings.TrimSuffix(raw, "/"), fallbackSecure
	}
}

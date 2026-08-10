package domain

import (
	"path"
	"strings"

	"github.com/google/uuid"
)

// Media is one uploaded asset in object storage.
type Media struct {
	ID uuid.UUID

	// Key is the object key in the bucket. Never derived from the client's
	// filename directly — see BuildObjectKey.
	Key    string
	Bucket string

	// OriginalName is the client's filename, kept for display only. It is not
	// used to build paths, because it is attacker-controlled.
	OriginalName string
	MimeType     string
	Kind         MediaKind
	SizeBytes    int64

	// Width/Height are 0 for non-images.
	Width  int
	Height int

	// Alt is required for images. Enforced at the transport boundary rather
	// than here, so the error can name the field.
	Alt     string
	Caption string

	// BlurDataURL is a tiny base64 LQIP for next/image placeholder="blur".
	// Generated on upload — doing it per request would be absurd.
	BlurDataURL string

	// Checksum is a SHA-256 of the content, used to deduplicate uploads.
	Checksum string

	UploadedByID *uuid.UUID
	UploadedBy   *User

	Timestamps
	SoftDelete
}

// AllowedImageTypes is the upload allowlist for images.
//
// An allowlist, not a blocklist: the set of dangerous types is open-ended and
// grows, while the set of types this site needs is small and known. SVG is
// deliberately absent — it can carry script, and serving user-uploaded SVG from
// the same origin is stored XSS.
var AllowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/avif": ".avif",
	"image/gif":  ".gif",
}

// AllowedDocumentTypes is the upload allowlist for documents.
var AllowedDocumentTypes = map[string]string{
	"application/pdf": ".pdf",
}

// MaxUploadBytes caps a single upload at 10 MiB. Screenshots and a résumé PDF fit
// comfortably; anything larger is a mistake or an attack.
const MaxUploadBytes int64 = 10 << 20

// KindForMIME maps a MIME type to its broad category, and reports whether the
// type is allowed at all.
func KindForMIME(mime string) (MediaKind, bool) {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if _, ok := AllowedImageTypes[mime]; ok {
		return MediaImage, true
	}
	if _, ok := AllowedDocumentTypes[mime]; ok {
		return MediaDocument, true
	}
	return MediaOther, false
}

// ExtensionForMIME returns the canonical extension for an allowed MIME type.
//
// The extension comes from the verified MIME type, never from the client's
// filename. Trusting `report.pdf.html` or a filename containing `../` is how
// upload endpoints become file-write primitives.
func ExtensionForMIME(mime string) (string, bool) {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if ext, ok := AllowedImageTypes[mime]; ok {
		return ext, true
	}
	if ext, ok := AllowedDocumentTypes[mime]; ok {
		return ext, true
	}
	return "", false
}

// BuildObjectKey produces a storage key from server-controlled parts only:
// a date prefix for browsability, a fresh UUID for the name, and an extension
// derived from the verified MIME type.
//
// The client's filename contributes nothing. That closes path traversal, extension
// confusion, and collisions in one move, and it means two uploads of "photo.png"
// cannot overwrite each other.
func BuildObjectKey(kind MediaKind, mime string, year, month int) (string, bool) {
	ext, ok := ExtensionForMIME(mime)
	if !ok {
		return "", false
	}
	return path.Join(
		string(kind),
		formatYearMonth(year, month),
		NewID().String()+ext,
	), true
}

func formatYearMonth(year, month int) string {
	m := "0" + itoa(month)
	if month >= 10 {
		m = itoa(month)
	}
	return itoa(year) + "/" + m
}

// itoa avoids pulling strconv into the domain package for one call. Keeping the
// import list at "stdlib basics + uuid" makes the depguard rule trivial to state.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// IsImage reports whether this asset is an image.
func (m Media) IsImage() bool { return m.Kind == MediaImage }

// AspectRatio returns width/height, or 0 when unknown. Used to reserve layout
// space and avoid CLS.
func (m Media) AspectRatio() float64 {
	if m.Width <= 0 || m.Height <= 0 {
		return 0
	}
	return float64(m.Width) / float64(m.Height)
}

// MediaFilter narrows a media list query.
type MediaFilter struct {
	Kind           MediaKind
	Search         string
	UploadedByID   *uuid.UUID
	IncludeDeleted bool
}

// PresignedUpload is a short-lived direct-to-storage upload grant.
//
// The browser PUTs straight to object storage rather than through the API, so a
// 10 MiB image never occupies an API worker. The API's job is to authorise and to
// record the row, not to proxy bytes.
type PresignedUpload struct {
	// MediaID is pre-allocated so the client can reference the asset before the
	// upload finishes.
	MediaID uuid.UUID
	Key     string
	// URL is the presigned PUT target. Signed for the public MinIO origin —
	// if that differs from the host the browser actually uses, the signature
	// will not verify.
	URL string
	// Headers must be replayed verbatim on the PUT or the signature fails.
	Headers          map[string]string
	ExpiresInSeconds int
}

// MediaVerification is what an upload's content turned out to be.
//
// A distinct type rather than a partial Media, so the repository's write can be
// narrow. Size and checksum describe an object that exists in storage; nothing
// but verification has any business setting them, and passing a whole Media would
// make it possible to change the key in the same call.
type MediaVerification struct {
	Checksum    string
	SizeBytes   int64
	Width       int
	Height      int
	BlurDataURL string
}

// IsVerified reports whether the upload has been read back and checked.
//
// The empty checksum is the marker. It carries no information as a value — the
// schema's dedup index is already partial on `checksum <> ”` for that reason —
// so it doubles as the "not usable yet" flag without a status column.
func (m Media) IsVerified() bool { return m.Checksum != "" }

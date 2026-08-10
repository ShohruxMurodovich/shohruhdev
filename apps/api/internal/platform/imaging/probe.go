// Package imaging inspects uploaded bytes: what they actually are, how big the
// picture is, and a tiny placeholder to render while the real one loads.
//
// Every function here treats its input as hostile. These bytes arrived from a
// browser, went straight into object storage without passing through the API, and
// are about to be described in a database row that the public site will trust.
package imaging

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"strings"

	// Registered for their side effect: image.DecodeConfig dispatches on the
	// decoders in its registry, and an unimported format is simply "unknown".
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// Probe is what inspection learned about a stored object.
type Probe struct {
	// SizeBytes as actually read, not as declared.
	SizeBytes int64
	// Checksum is the SHA-256 of the content, hex-encoded. Used to deduplicate
	// uploads and to detect a swapped object.
	Checksum string
	// DetectedMIME is what the BYTES say the file is, which may differ from what
	// the client claimed.
	DetectedMIME string
	// Width and Height are 0 when no registered decoder could read the header.
	Width  int
	Height int
	// Format is the decoder's own name for the format ("png", "webp"), empty when
	// nothing decoded it.
	Format string
}

// Errors returned by Inspect.
var (
	// ErrTypeMismatch means the content is not what it was declared to be. This
	// is the finding that matters: an HTML document uploaded to a key the API
	// recorded as image/png would be served from the storage origin as HTML.
	ErrTypeMismatch = errors.New("imaging: content does not match its declared type")
	// ErrTooLarge means the object exceeds what may be read.
	ErrTooLarge = errors.New("imaging: object is larger than the upload limit")
)

/*
Inspect reads an object and reports what it really is.

── WHY THIS EXISTS AT ALL ──

The upload never passes through the API. The browser PUTs straight to object
storage with a presigned URL, and the storage server enforces the Content-Type
HEADER that was signed into the grant — but a header is a claim about the bytes,
not a property of them. Nothing so far has looked at the content.

So a client can request a grant for image/png, send that header, and put an HTML
document in the body. The row says image/png, the site renders it in an <img>,
and a visitor who opens the object URL directly gets a page executing script from
the storage origin.

Reading the bytes back and sniffing them is the only thing that closes that, and
it happens here, before the row is marked usable.
*/
func Inspect(r io.Reader, declaredMIME string, maxBytes int64) (*Probe, error) {
	if maxBytes <= 0 {
		return nil, errors.New("imaging: maxBytes must be positive")
	}

	/*
	 maxBytes+1, deliberately.

	 Reading exactly maxBytes cannot distinguish "the file is exactly at the
	 limit" from "the file is larger and was truncated here". One extra byte
	 makes the difference observable, and an object over the limit is refused
	 rather than silently recorded at the wrong size.
	*/
	content, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("imaging: read object: %w", err)
	}
	if int64(len(content)) > maxBytes {
		return nil, ErrTooLarge
	}
	if len(content) == 0 {
		return nil, errors.New("imaging: object is empty")
	}

	sum := sha256.Sum256(content)
	probe := &Probe{
		SizeBytes:    int64(len(content)),
		Checksum:     hex.EncodeToString(sum[:]),
		DetectedMIME: detectMIME(content),
	}

	if !typesMatch(declaredMIME, probe.DetectedMIME) {
		return probe, fmt.Errorf("%w: declared %s, detected %s",
			ErrTypeMismatch, declaredMIME, probe.DetectedMIME)
	}

	// DecodeConfig reads only the header, not the pixels — so this costs
	// kilobytes of work on a ten-megabyte image.
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(content)); err == nil {
		probe.Width, probe.Height, probe.Format = cfg.Width, cfg.Height, format
	}

	return probe, nil
}

/*
detectMIME identifies content from its bytes.

http.DetectContentType implements the WHATWG sniffing algorithm and covers PNG,
JPEG, GIF, WebP and PDF. It does NOT know AVIF, which it reports as
application/octet-stream — so that one is checked directly against the ISOBMFF
box structure below.
*/
func detectMIME(content []byte) string {
	if isAVIF(content) {
		return "image/avif"
	}
	// The algorithm only ever looks at the first 512 bytes; passing more is
	// harmless but pointless.
	head := content
	if len(head) > 512 {
		head = head[:512]
	}
	// The result carries parameters for text types — "text/plain; charset=utf-8"
	// — and only the essence is ever compared.
	return strings.TrimSpace(strings.SplitN(http.DetectContentType(head), ";", 2)[0])
}

/*
isAVIF recognises an AVIF file from its ISOBMFF header.

Layout: a 4-byte big-endian box length, the literal "ftyp", then a 4-byte major
brand, then a minor version, then a list of compatible brands. A file is AVIF if
"avif" or "avis" appears as the major brand or among the compatible ones — a
still image usually declares `avif`, an image sequence `avis`, and some encoders
put the marker only in the compatible list.

Written by hand because Go has no AVIF decoder in the standard library or in
x/image, and pulling a cgo-linked one in to answer a yes/no question about twenty
bytes would be a poor trade.
*/
func isAVIF(content []byte) bool {
	const minHeader = 16
	if len(content) < minHeader {
		return false
	}
	if !bytes.Equal(content[4:8], []byte("ftyp")) {
		return false
	}

	boxLen := int(content[0])<<24 | int(content[1])<<16 | int(content[2])<<8 | int(content[3])
	// A sane ftyp box. The upper bound stops a crafted length from making the
	// slice below run past the buffer.
	if boxLen < minHeader || boxLen > len(content) {
		boxLen = len(content)
	}

	// Brands start at offset 8 (major) and, after the 4-byte minor version at
	// 12, continue as 4-byte entries from 16.
	if isAVIFBrand(content[8:12]) {
		return true
	}
	for i := 16; i+4 <= boxLen; i += 4 {
		if isAVIFBrand(content[i : i+4]) {
			return true
		}
	}
	return false
}

func isAVIFBrand(brand []byte) bool {
	return bytes.Equal(brand, []byte("avif")) || bytes.Equal(brand, []byte("avis"))
}

/*
typesMatch reports whether detected content is acceptable for a declared type.

Exact equality, with one documented exception. Sniffing GIF, PNG, JPEG, WebP,
AVIF and PDF is unambiguous — each has a distinctive magic number — so anything
other than a match is a real mismatch and is refused.

The exception is the empty detection. http.DetectContentType never returns empty,
so this only guards against a future caller passing one in.
*/
func typesMatch(declared, detected string) bool {
	declared = normaliseMIME(declared)
	detected = normaliseMIME(detected)
	if declared == "" || detected == "" {
		return false
	}
	return declared == detected
}

func normaliseMIME(mime string) string {
	return strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]))
}

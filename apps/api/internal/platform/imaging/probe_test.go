package imaging

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// samplePNG builds a real PNG of the given size, so the tests exercise the
// decoders rather than a hand-written header that only looks like one.
func samplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func sampleJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 200, G: uint8(x % 256), B: uint8(y % 256), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func sampleGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// the security property
// ---------------------------------------------------------------------------

/*
TestInspectRejectsContentThatIsNotWhatItClaims is the whole reason this package
exists.

The upload path never sees the bytes: the browser PUTs straight to object storage
under a presigned grant, and the storage server checks the Content-Type HEADER
that was signed in. A header is a claim, not a property. Without reading the
content back, an attacker requests a grant for image/png, sends that header, and
puts an HTML document in the body — after which the object URL serves script from
the storage origin.
*/
func TestInspectRejectsContentThatIsNotWhatItClaims(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		content  []byte
		declared string
	}{
		"html as png": {
			[]byte(`<!doctype html><html><body><script>alert(document.domain)</script></body></html>`),
			"image/png",
		},
		"svg as png": {
			[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			"image/png",
		},
		"pdf as jpeg": {
			[]byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"),
			"image/jpeg",
		},
		"png as pdf": {
			samplePNG(t, 4, 4),
			"application/pdf",
		},
		"jpeg as png": {
			sampleJPEG(t, 8, 8),
			"image/png",
		},
		"gif as webp": {
			sampleGIF(t, 4, 4),
			"image/webp",
		},
		"php as gif": {
			[]byte("<?php system($_GET['c']); ?>"),
			"image/gif",
		},
		// The polyglot: a valid GIF header followed by script, which is the
		// classic way past a check that only reads the magic number and stops.
		// It IS a real GIF, so it is correctly accepted AS a gif — and refused
		// when it claims to be a PNG, which is what the declared type controls.
		"gif polyglot declared as png": {
			append(sampleGIF(t, 4, 4), []byte("<script>alert(1)</script>")...),
			"image/png",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			probe, err := Inspect(bytes.NewReader(tc.content), tc.declared, 1<<20)
			if !errors.Is(err, ErrTypeMismatch) {
				t.Fatalf("accepted %s content declared as %s (err=%v)",
					probe.GetDetected(), tc.declared, err)
			}
			// The probe still comes back on a mismatch, so the caller can log
			// what was actually uploaded rather than just that something was.
			if probe == nil || probe.DetectedMIME == "" {
				t.Fatal("no detection reported alongside the rejection")
			}
		})
	}
}

// GetDetected is a nil-safe accessor used only by the test's failure message.
func (p *Probe) GetDetected() string {
	if p == nil {
		return "<nil>"
	}
	return p.DetectedMIME
}

func TestInspectAcceptsMatchingContent(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		content    []byte
		declared   string
		wantW      int
		wantH      int
		wantFormat string
	}{
		"png":  {samplePNG(t, 64, 32), "image/png", 64, 32, "png"},
		"jpeg": {sampleJPEG(t, 48, 96), "image/jpeg", 48, 96, "jpeg"},
		"gif":  {sampleGIF(t, 16, 16), "image/gif", 16, 16, "gif"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			probe, err := Inspect(bytes.NewReader(tc.content), tc.declared, 1<<20)
			if err != nil {
				t.Fatalf("Inspect: %v", err)
			}
			if probe.Width != tc.wantW || probe.Height != tc.wantH {
				t.Errorf("dimensions = %dx%d, want %dx%d",
					probe.Width, probe.Height, tc.wantW, tc.wantH)
			}
			if probe.Format != tc.wantFormat {
				t.Errorf("format = %q, want %q", probe.Format, tc.wantFormat)
			}
			if probe.SizeBytes != int64(len(tc.content)) {
				t.Errorf("size = %d, want %d", probe.SizeBytes, len(tc.content))
			}

			// The checksum must be the SHA-256 of exactly what was read, because
			// deduplication and swap-detection both compare against it.
			sum := sha256.Sum256(tc.content)
			if probe.Checksum != hex.EncodeToString(sum[:]) {
				t.Error("checksum does not match the content")
			}
		})
	}
}

// TestInspectDetectsAVIF covers the format Go cannot decode. It must still be
// IDENTIFIED, or an AVIF upload would be rejected as a type mismatch against its
// own correct declaration.
func TestInspectDetectsAVIF(t *testing.T) {
	t.Parallel()

	// A minimal but structurally real ftyp box: length, "ftyp", major brand
	// "avif", minor version, then compatible brands.
	avif := append(
		[]byte{0, 0, 0, 0x1C}, []byte("ftypavif")...)
	avif = append(avif, []byte{0, 0, 0, 0}...)
	avif = append(avif, []byte("avifmif1miaf")...)
	avif = append(avif, make([]byte, 64)...) // body, contents irrelevant

	probe, err := Inspect(bytes.NewReader(avif), "image/avif", 1<<20)
	if err != nil {
		t.Fatalf("a real AVIF header was rejected: %v", err)
	}
	if probe.DetectedMIME != "image/avif" {
		t.Fatalf("detected %q, want image/avif", probe.DetectedMIME)
	}
	// No decoder exists, so dimensions are unknown rather than wrong. The
	// schema's CHECK allows (0,0) for exactly this.
	if probe.Width != 0 || probe.Height != 0 {
		t.Errorf("dimensions = %dx%d; nothing can decode AVIF, so they must be 0",
			probe.Width, probe.Height)
	}
}

// TestAVIFDetectionDoesNotOverreach guards the hand-written header parse. It runs
// on every upload, ahead of the standard sniffer, so a false positive there would
// mislabel other formats.
func TestAVIFDetectionDoesNotOverreach(t *testing.T) {
	t.Parallel()

	cases := map[string][]byte{
		"empty":              {},
		"too short":          []byte("ftyp"),
		"ftyp but mp4":       append([]byte{0, 0, 0, 0x18}, []byte("ftypmp42mp42isom")...),
		"ftyp but heic":      append([]byte{0, 0, 0, 0x18}, []byte("ftypheicheicmif1")...),
		"no ftyp":            samplePNG(t, 2, 2),
		"avif later in file": append(make([]byte, 64), []byte("avif")...),
		// A length field claiming far more than the buffer holds. Without the
		// clamp in isAVIF this would read past the end of the slice.
		"lying box length": append([]byte{0xFF, 0xFF, 0xFF, 0xFF}, []byte("ftypmp42")...),
	}

	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if isAVIF(content) {
				t.Fatal("identified as AVIF")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// bounds
// ---------------------------------------------------------------------------

func TestInspectEnforcesTheSizeLimit(t *testing.T) {
	t.Parallel()

	content := samplePNG(t, 64, 64)
	limit := int64(len(content))

	// Exactly at the limit is fine.
	if _, err := Inspect(bytes.NewReader(content), "image/png", limit); err != nil {
		t.Fatalf("an object exactly at the limit was rejected: %v", err)
	}

	// One byte under the size means the object is over the limit. This is what
	// the maxBytes+1 read is for: without it the content would be silently
	// truncated and recorded at the wrong size, with a checksum of a prefix.
	if _, err := Inspect(bytes.NewReader(content), "image/png", limit-1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
}

func TestInspectRejectsEmptyContent(t *testing.T) {
	t.Parallel()

	if _, err := Inspect(bytes.NewReader(nil), "image/png", 1<<20); err == nil {
		t.Fatal("an empty object was accepted")
	}
}

func TestNormaliseMIMEIgnoresParametersAndCase(t *testing.T) {
	t.Parallel()

	// Browsers send "image/png" but proxies and some clients append parameters.
	// Comparing the raw strings would reject a legitimate upload.
	if !typesMatch("IMAGE/PNG", "image/png") {
		t.Error("case difference reported as a mismatch")
	}
	if !typesMatch("image/png; charset=binary", "image/png") {
		t.Error("a parameter reported as a mismatch")
	}
	if !typesMatch("  image/png  ", "image/png") {
		t.Error("surrounding whitespace reported as a mismatch")
	}
	if typesMatch("", "image/png") || typesMatch("image/png", "") {
		t.Error("an empty type matched something")
	}
}

// ---------------------------------------------------------------------------
// blur placeholders
// ---------------------------------------------------------------------------

func TestBlurDataURL(t *testing.T) {
	t.Parallel()

	for name, content := range map[string][]byte{
		"png":  samplePNG(t, 800, 600),
		"jpeg": sampleJPEG(t, 1200, 400),
		"gif":  sampleGIF(t, 300, 300),
	} {
		t.Run(name, func(t *testing.T) {
			uri, err := BlurDataURL(content)
			if err != nil {
				t.Fatalf("BlurDataURL: %v", err)
			}

			const prefix = "data:image/jpeg;base64,"
			if !strings.HasPrefix(uri, prefix) {
				t.Fatalf("uri does not start with %q", prefix)
			}
			if len(uri) > MaxBlurDataURLBytes {
				t.Fatalf("uri is %d bytes, over the %d limit", len(uri), MaxBlurDataURLBytes)
			}

			// It must be a real, decodable JPEG — the browser is going to paint
			// it, and a malformed data URI renders as nothing at all.
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, prefix))
			if err != nil {
				t.Fatalf("payload is not valid base64: %v", err)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("payload is not a decodable image: %v", err)
			}
			if format != "jpeg" {
				t.Errorf("format = %q, want jpeg", format)
			}
			if cfg.Width > blurSize || cfg.Height > blurSize {
				t.Errorf("placeholder is %dx%d, over the %dpx budget",
					cfg.Width, cfg.Height, blurSize)
			}
			if cfg.Width < 1 || cfg.Height < 1 {
				t.Errorf("placeholder is %dx%d and has no area", cfg.Width, cfg.Height)
			}
		})
	}
}

// TestBlurDataURLPreservesAspectRatio matters because the placeholder is painted
// into the final layout box. A square placeholder under a 3:1 banner is a visible
// pop on load.
func TestBlurDataURLPreservesAspectRatio(t *testing.T) {
	t.Parallel()

	uri, err := BlurDataURL(samplePNG(t, 900, 300))
	if err != nil {
		t.Fatalf("BlurDataURL: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode config: %v", err)
	}

	want := 3.0
	got := float64(cfg.Width) / float64(cfg.Height)
	// Loose: the output is integer pixels at a longest edge of 20, so rounding
	// dominates. This catches a squashed placeholder, not a rounding error.
	if got < want*0.8 || got > want*1.2 {
		t.Fatalf("aspect ratio %.2f (%dx%d), want about %.2f",
			got, cfg.Width, cfg.Height, want)
	}
}

// TestScaleToFitNeverCollapsesADimension covers the panorama: 4000x20 scaled to
// a longest edge of 20 rounds its height to zero, and an image with a zero-length
// side cannot be encoded at all.
func TestScaleToFitNeverCollapsesADimension(t *testing.T) {
	t.Parallel()

	cases := [][2]int{
		{4000, 20}, {20, 4000}, {10000, 1}, {1, 10000}, {1, 1}, {5, 5}, {21, 20},
	}
	for _, c := range cases {
		w, h := scaleToFit(c[0], c[1], blurSize)
		if w < 1 || h < 1 {
			t.Errorf("scaleToFit(%d, %d) = %dx%d — a side collapsed to zero",
				c[0], c[1], w, h)
		}
		if w > blurSize || h > blurSize {
			t.Errorf("scaleToFit(%d, %d) = %dx%d — over the %dpx budget",
				c[0], c[1], w, h, blurSize)
		}
	}

	// And a real encode of the worst case, since the assertion above only checks
	// the arithmetic.
	if _, err := BlurDataURL(samplePNG(t, 4000, 20)); err != nil {
		t.Fatalf("a 4000x20 panorama could not be reduced: %v", err)
	}
}

// TestBlurDataURLCompositesTransparency covers the alpha loss. JPEG has no alpha
// channel, so a transparent PNG encoded without compositing turns its
// transparent regions BLACK — which is the most visible possible placeholder for
// a logo on a light page.
func TestBlurDataURLCompositesTransparency(t *testing.T) {
	t.Parallel()

	// Fully transparent, so every pixel exercises the composite.
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}

	uri, err := BlurDataURL(buf.Bytes())
	if err != nil {
		t.Fatalf("BlurDataURL: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}

	r, g, b, _ := decoded.At(decoded.Bounds().Dx()/2, decoded.Bounds().Dy()/2).RGBA()
	// White is 0xFFFF per channel at 16-bit; JPEG at quality 40 will not land
	// exactly there, so this asserts "light", not "white".
	const nearlyWhite = 0xC000
	if r < nearlyWhite || g < nearlyWhite || b < nearlyWhite {
		t.Fatalf("a fully transparent image produced a dark placeholder "+
			"(r=%d g=%d b=%d); the alpha composite is missing", r>>8, g>>8, b>>8)
	}
}

func TestBlurDataURLReportsUndecodableFormats(t *testing.T) {
	t.Parallel()

	// AVIF is identified by Inspect but cannot be decoded by anything in the
	// module graph, so it gets no placeholder rather than a wrong one.
	if _, err := BlurDataURL([]byte("not an image at all")); !errors.Is(err, ErrNoDecoder) {
		t.Fatalf("got %v, want ErrNoDecoder", err)
	}
}

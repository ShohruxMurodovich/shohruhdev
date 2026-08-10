package imaging

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"

	xdraw "golang.org/x/image/draw"
)

/*
Blur placeholders (LQIP).

next/image's placeholder="blur" wants a data: URI it can paint while the real
image downloads. Painting something — anything with roughly the right colours —
is what makes a page feel loaded rather than skeletal, and because the placeholder
occupies the final layout box it also costs nothing in CLS.

It is generated ONCE, here, on upload. Deriving it per request would mean decoding
the full image on every page render, which is absurd for a value that never
changes.
*/

// blurSize is the longest edge of the generated placeholder, in pixels.
//
// Twenty is deliberately tiny. The value is inlined into the HTML of every page
// that renders the image, so its cost is paid on every document — and the browser
// scales it up to the full box, where anything more detailed would just look like
// a bad photo instead of a suggestion of one.
const blurSize = 20

// blurQuality is the JPEG quality for the placeholder.
//
// Low, because the output is 20 pixels wide and about to be scaled up several
// hundred times. Quality above ~40 spends bytes on detail that is destroyed by
// the upscale.
const blurQuality = 40

// MaxBlurDataURLBytes caps the generated URI.
//
// The column is text and the value is inlined into HTML, so a runaway placeholder
// would bloat every page that uses the image. At 20px and quality 40 the real
// output is a few hundred bytes; this is a guard, not a target.
const MaxBlurDataURLBytes = 4096

// ErrNoDecoder means no registered decoder could read the image. AVIF is the
// case that hits this today: it can be identified from its header but not
// decoded, so it gets no placeholder.
var ErrNoDecoder = errors.New("imaging: no decoder for this format")

/*
BlurDataURL renders a tiny base64 JPEG placeholder.

Always JPEG, whatever went in. The output is twenty pixels of smeared colour, so
PNG's lossless guarantee buys nothing and costs three to four times the bytes;
and JPEG is universally decodable, which a WebP placeholder would not be in every
context that renders this HTML.

Transparency is the one thing lost in that conversion, and it is handled rather
than ignored: a transparent PNG is composited onto white first, because JPEG has
no alpha channel and an uncomposited encode turns transparent regions black.
*/
func BlurDataURL(content []byte) (string, error) {
	src, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoDecoder, err)
	}

	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return "", errors.New("imaging: image has no area")
	}

	w, h := scaleToFit(bounds.Dx(), bounds.Dy(), blurSize)

	// RGBA filled white, then the source drawn over it. This is the alpha
	// composite: without the fill, every transparent pixel encodes as black and
	// a logo on a transparent background gets a black placeholder.
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)

	/*
	 CatmullRom, not NearestNeighbor or ApproxBiLinear.

	 Downscaling by a factor of fifty throws away almost every pixel, and a
	 nearest-neighbour sample picks ONE of them per output pixel — so the
	 placeholder's colours come from an arbitrary fiftieth of the image and can
	 be wildly wrong. A windowed filter averages the whole region, which is what
	 makes the placeholder actually resemble the photograph.
	*/
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: blurQuality}); err != nil {
		return "", fmt.Errorf("imaging: encode placeholder: %w", err)
	}

	uri := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	if len(uri) > MaxBlurDataURLBytes {
		return "", fmt.Errorf("imaging: placeholder is %d bytes, over the %d limit",
			len(uri), MaxBlurDataURLBytes)
	}
	return uri, nil
}

// scaleToFit returns the largest w×h inside a square of `longest` that preserves
// the aspect ratio. Both dimensions are floored at 1: a 4000×20 panorama scaled
// to fit 20 would otherwise round its height to zero, and an image with a
// zero-length side has no area to encode.
func scaleToFit(srcW, srcH, longest int) (w, h int) {
	if srcW <= longest && srcH <= longest {
		return srcW, srcH
	}
	if srcW >= srcH {
		w = longest
		h = srcH * longest / srcW
	} else {
		h = longest
		w = srcW * longest / srcH
	}
	return max(w, 1), max(h, 1)
}

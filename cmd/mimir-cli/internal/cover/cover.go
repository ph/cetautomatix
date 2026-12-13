package cover

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // register GIF for DecodeConfig and Decode
	_ "image/jpeg" // register JPEG
	_ "image/png"  // register PNG
	"io"
	"net/http"
	"net/url"
	"time"
)

// Errors a fetch can end with. The session shows "no cover" for all of them (FR-005).
var (
	ErrNoCover  = errors.New("no cover")          // empty link, not https, or not answered with 200
	ErrTooLarge = errors.New("cover too large")   // over MaxBytes, or over MaxPixels on a side
	ErrFormat   = errors.New("not a cover image") // not JPEG, PNG or GIF, or undecodable
	ErrTimeout  = errors.New("cover timed out")   // not done within Timeout
)

// Limits on a cover download (FR-003, FR-004).
const (
	MaxBytes     = 2 << 20
	MaxPixels    = 4096
	MaxRedirects = 3

	// The small copy kept and drawn: the cover area is about 180×240 pixels.
	smallW, smallH = 256, 384
)

// Timeout bounds a whole fetch, redirects and body included. Tests shorten it.
var Timeout = 5 * time.Second

// Fetcher downloads covers.
type Fetcher struct {
	Client *http.Client
}

// NewFetcher returns a Fetcher whose client keeps no cookies and follows at most MaxRedirects
// redirects, each to an https URL.
func NewFetcher() *Fetcher {
	return &Fetcher{Client: &http.Client{CheckRedirect: checkRedirect}}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > MaxRedirects {
		return fmt.Errorf("more than %d redirects: %w", MaxRedirects, ErrNoCover)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("redirect to %s: %w", req.URL.Scheme, ErrNoCover)
	}
	return nil
}

// Fetch downloads, checks and decodes the cover at link and returns a copy no larger than
// 256×384 pixels.
func (f *Fetcher) Fetch(ctx context.Context, link string) (image.Image, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, ErrNoCover
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	data, err := f.download(ctx, u.String())
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	if format != "jpeg" && format != "png" && format != "gif" {
		return nil, ErrFormat
	}
	if cfg.Width > MaxPixels || cfg.Height > MaxPixels {
		return nil, ErrTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(data)) // a GIF gives its first frame
	if err != nil {
		return nil, ErrFormat
	}
	return Shrink(img, smallW, smallH), nil
}

func (f *Fetcher) download(ctx context.Context, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, ErrNoCover
	}
	req.Header.Set("User-Agent", "mimir-cli")
	resp, err := f.Client.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoCover) {
			return nil, ErrNoCover
		}
		return nil, fmt.Errorf("fetch cover: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrNoCover
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("fetch cover: %w", err)
	}
	if len(data) > MaxBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Shrink returns img if it fits in maxW×maxH, otherwise a copy scaled down to fit, keeping its
// proportions. Each target pixel is the area-weighted average of the source pixels it covers.
func Shrink(img image.Image, maxW, maxH int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW && h <= maxH {
		return img
	}
	src := image.NewRGBA(image.Rect(0, 0, w, h)) // premultiplied, so averaging is exact
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)

	scale := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	tw, th := max(int(float64(w)*scale+0.5), 1), max(int(float64(h)*scale+0.5), 1)
	sx, sy := float64(w)/float64(tw), float64(h)/float64(th)

	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for ty := range th {
		y0, y1 := float64(ty)*sy, float64(ty+1)*sy
		for tx := range tw {
			x0, x1 := float64(tx)*sx, float64(tx+1)*sx
			var sum [4]float64
			var total float64
			for y := int(y0); float64(y) < y1 && y < h; y++ {
				wy := min(y1, float64(y+1)) - max(y0, float64(y))
				row := src.Pix[y*src.Stride:]
				for x := int(x0); float64(x) < x1 && x < w; x++ {
					wt := wy * (min(x1, float64(x+1)) - max(x0, float64(x)))
					for c := range 4 {
						sum[c] += float64(row[4*x+c]) * wt
					}
					total += wt
				}
			}
			o := dst.PixOffset(tx, ty)
			for c := range 4 {
				dst.Pix[o+c] = uint8(sum[c]/total + 0.5)
			}
		}
	}
	return dst
}

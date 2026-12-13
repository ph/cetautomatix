package cover

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// twoFrameGIF is a 4×4 GIF whose first frame is red and second blue.
func twoFrameGIF(t *testing.T) []byte {
	t.Helper()
	frame := func(c color.Color) *image.Paletted {
		p := image.NewPaletted(image.Rect(0, 0, 4, 4), palette.Plan9)
		for y := range 4 {
			for x := range 4 {
				p.Set(x, y, c)
			}
		}
		return p
	}
	var b bytes.Buffer
	err := gif.EncodeAll(&b, &gif.GIF{
		Image: []*image.Paletted{frame(color.RGBA{255, 0, 0, 255}), frame(color.RGBA{0, 0, 255, 255})},
		Delay: []int{10, 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// hugePNGHeader is a PNG signature and IHDR claiming 5000×5000 pixels, with no pixel data.
func hugePNGHeader() []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 5000)
	binary.BigEndian.PutUint32(ihdr[4:], 5000)
	ihdr[8], ihdr[9] = 8, 6 // 8-bit RGBA
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(binary.BigEndian.AppendUint32(nil, 13))
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

// server is a TLS test server that records the requests it gets.
type server struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []*http.Request
}

func newServer(t *testing.T, h http.HandlerFunc) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.reqs = append(s.reqs, r)
		s.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.reqs...)
}

func (s *server) fetcher() *Fetcher {
	f := NewFetcher()
	c := s.Client()
	c.CheckRedirect = f.Client.CheckRedirect
	f.Client = c
	return f
}

func serve(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }
}

func TestFetcher_Fetch(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	tests := []struct {
		name       string
		body       []byte
		wantBounds image.Rectangle
		wantColor  *color.RGBA // checked at (0,0), with tolerance for JPEG
	}{
		{name: "png", body: encodePNG(t, solid(40, 60, red)), wantBounds: image.Rect(0, 0, 40, 60), wantColor: &red},
		{name: "jpeg", body: encodeJPEG(t, solid(40, 60, red)), wantBounds: image.Rect(0, 0, 40, 60), wantColor: &red},
		{name: "gif first frame", body: twoFrameGIF(t), wantBounds: image.Rect(0, 0, 4, 4), wantColor: &red},
		{name: "large image shrunk", body: encodePNG(t, solid(1000, 1500, red)), wantBounds: image.Rect(0, 0, 256, 384)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, serve(tt.body))
			img, err := s.fetcher().Fetch(context.Background(), s.URL+"/c.img")
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if img.Bounds() != tt.wantBounds {
				t.Errorf("bounds = %v, want %v", img.Bounds(), tt.wantBounds)
			}
			if tt.wantColor != nil {
				r, g, b, _ := img.At(0, 0).RGBA()
				if d := diff(r>>8, uint32(tt.wantColor.R)) + diff(g>>8, uint32(tt.wantColor.G)) + diff(b>>8, uint32(tt.wantColor.B)); d > 30 {
					t.Errorf("colour = %d,%d,%d, want about %v", r>>8, g>>8, b>>8, *tt.wantColor)
				}
			}
		})
	}
}

func diff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestFetcher_Fetch_requestHeaders(t *testing.T) {
	s := newServer(t, serve(encodePNG(t, solid(2, 2, color.Black))))
	if _, err := s.fetcher().Fetch(context.Background(), s.URL); err != nil {
		t.Fatal(err)
	}
	r := s.requests()[0]
	if ua := r.Header.Get("User-Agent"); ua != "mimir-cli" {
		t.Errorf("User-Agent = %q, want mimir-cli", ua)
	}
	for _, h := range []string{"Cookie", "Authorization"} {
		if v := r.Header.Get(h); v != "" {
			t.Errorf("%s header sent: %q", h, v)
		}
	}
}

func TestFetcher_Fetch_failures(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		link    func(s *server) string
		want    error
	}{
		{name: "empty link", link: func(*server) string { return "" }, want: ErrNoCover},
		{name: "http link", link: func(s *server) string { return strings.Replace(s.URL, "https://", "http://", 1) }, want: ErrNoCover},
		{name: "not found", handler: func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }, want: ErrNoCover},
		{name: "body too large", handler: serve(bytes.Repeat([]byte{0}, MaxBytes+1)), want: ErrTooLarge},
		{name: "too many pixels", handler: serve(hugePNGHeader()), want: ErrTooLarge},
		{name: "text body", handler: serve([]byte("hello, not an image")), want: ErrFormat},
		{name: "truncated png", handler: serve(encodePNG(t, solid(40, 40, color.White))[:60]), want: ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.handler
			if h == nil {
				h = serve(encodePNG(t, solid(2, 2, color.Black)))
			}
			s := newServer(t, h)
			link := s.URL
			if tt.link != nil {
				link = tt.link(s)
			}
			_, err := s.fetcher().Fetch(context.Background(), link)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if tt.link != nil && len(s.requests()) != 0 {
				t.Errorf("server got %d requests for a refused link", len(s.requests()))
			}
		})
	}
}

func TestFetcher_Fetch_redirects(t *testing.T) {
	img := encodePNG(t, solid(2, 2, color.Black))
	// /r/N redirects to /r/N-1; /r/0 serves the image.
	chain := func(s **server) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var n int
			if _, err := fmt.Sscanf(r.URL.Path, "/r/%d", &n); err != nil || n == 0 {
				_, _ = w.Write(img)
				return
			}
			http.Redirect(w, r, fmt.Sprintf("%s/r/%d", (*s).URL, n-1), http.StatusFound)
		}
	}
	for _, tt := range []struct {
		hops int
		ok   bool
	}{{0, true}, {3, true}, {4, false}} {
		t.Run(fmt.Sprintf("%d redirects", tt.hops), func(t *testing.T) {
			var s *server
			s = newServer(t, chain(&s))
			_, err := s.fetcher().Fetch(context.Background(), fmt.Sprintf("%s/r/%d", s.URL, tt.hops))
			if tt.ok && err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if !tt.ok && !errors.Is(err, ErrNoCover) {
				t.Fatalf("err = %v, want ErrNoCover", err)
			}
		})
	}

	t.Run("redirect to http", func(t *testing.T) {
		plainHits := 0
		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			plainHits++
			_, _ = w.Write(img)
		}))
		defer plain.Close()
		s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, plain.URL, http.StatusFound)
		})
		if _, err := s.fetcher().Fetch(context.Background(), s.URL); !errors.Is(err, ErrNoCover) {
			t.Fatalf("err = %v, want ErrNoCover", err)
		}
		if plainHits != 0 {
			t.Errorf("http target was requested %d times", plainHits)
		}
	})
}

func TestFetcher_Fetch_timeout(t *testing.T) {
	old := Timeout
	Timeout = 100 * time.Millisecond
	t.Cleanup(func() { Timeout = old })
	release := make(chan struct{})
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	start := time.Now()
	_, err := s.fetcher().Fetch(context.Background(), s.URL)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestFetcher_Fetch_cancelled(t *testing.T) {
	s := newServer(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	_, err := s.fetcher().Fetch(ctx, s.URL)
	if err == nil || errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want a cancellation error", err)
	}
}

func TestShrink(t *testing.T) {
	t.Run("fits, unchanged", func(t *testing.T) {
		img := solid(10, 10, color.White)
		if got := Shrink(img, 20, 20); got != image.Image(img) {
			t.Error("image that fits was copied")
		}
	})
	t.Run("2×2 average", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 2, 2))
		img.Set(0, 0, color.RGBA{200, 0, 0, 255})
		img.Set(1, 0, color.RGBA{0, 200, 0, 255})
		img.Set(0, 1, color.RGBA{0, 0, 200, 255})
		img.Set(1, 1, color.RGBA{200, 200, 200, 255})
		got := Shrink(img, 1, 1)
		if got.Bounds() != image.Rect(0, 0, 1, 1) {
			t.Fatalf("bounds = %v", got.Bounds())
		}
		r, g, b, a := got.At(0, 0).RGBA()
		if r>>8 != 100 || g>>8 != 100 || b>>8 != 100 || a>>8 != 255 {
			t.Errorf("pixel = %d,%d,%d,%d, want 100,100,100,255", r>>8, g>>8, b>>8, a>>8)
		}
	})
	t.Run("keeps proportions", func(t *testing.T) {
		got := Shrink(solid(300, 1000, color.White), 256, 384)
		if b := got.Bounds(); b.Dy() != 384 || b.Dx() < 114 || b.Dx() > 116 {
			t.Errorf("bounds = %v, want about 115×384", b)
		}
	})
}

func TestCache(t *testing.T) {
	img := func(n int) image.Image { return solid(1, 1+n%3, color.White) }
	c := NewCache(100)
	if _, ok := c.Get("a"); ok {
		t.Fatal("empty cache hit")
	}
	c.Put("a", img(0))
	if _, ok := c.Get("a"); !ok {
		t.Fatal("miss after Put")
	}
	for i := range 100 {
		c.Put(fmt.Sprint(i), img(i))
		if i == 50 {
			c.Get("a") // refresh: "a" is now newer than 0..50
		}
	}
	if c.Len() != 100 {
		t.Errorf("Len = %d, want 100", c.Len())
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("recently used entry evicted")
	}
	if _, ok := c.Get("0"); ok {
		t.Error("least recently used entry kept")
	}
	if _, ok := c.Get("99"); !ok {
		t.Error("newest entry evicted")
	}
}

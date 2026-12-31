// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type captchaEntry struct {
	Answer  string
	PNG     []byte
	Expires time.Time
}

// 5x7 crisp bitmap glyphs for 0-9, +, =, ?
var captchaGlyphs = map[rune][7]string{
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00110", "01000", "10000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
	'+': {"00000", "00100", "00100", "11111", "00100", "00100", "00000"},
	'=': {"00000", "00000", "11111", "00000", "11111", "00000", "00000"},
	'?': {"01110", "10001", "00010", "00100", "00100", "00000", "00100"},
	' ': {"00000", "00000", "00000", "00000", "00000", "00000", "00000"},
}

func randInt(min, max int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func renderMathCaptchaPNG(expr string) []byte {
	const w, h = 196, 56
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Deep slate gradient background matching Playarr theme.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(13 + (x * 10 / w)),
				G: uint8(21 + (y * 14 / h)),
				B: uint8(38 + (x * 26 / w)),
				A: 255,
			})
		}
	}
	// Subtle interference lines.
	for i := 0; i < 4; i++ {
		y0 := float64(randInt(8, h-8))
		amp := float64(randInt(4, 10))
		phase := float64(randInt(0, 628)) / 100.0
		lc := color.RGBA{R: uint8(randInt(30, 90)), G: uint8(randInt(110, 175)), B: uint8(randInt(180, 240)), A: 140}
		for x := 0; x < w; x++ {
			yy := int(y0 + math.Sin(float64(x)*0.07+phase)*amp)
			if yy >= 0 && yy < h {
				img.SetRGBA(x, yy, lc)
				if yy+1 < h {
					img.SetRGBA(x, yy+1, lc)
				}
			}
		}
	}
	// Scattered soft noise dots.
	for i := 0; i < 110; i++ {
		x, y := randInt(0, w-1), randInt(0, h-1)
		img.SetRGBA(x, y, color.RGBA{R: uint8(randInt(90, 160)), G: uint8(randInt(140, 210)), B: uint8(randInt(200, 255)), A: 120})
	}
	// Render glyphs scaled 4x with slight per-character jitter and sine distortion.
	const scale = 4
	glyphW := 5 * scale
	step := glyphW + 7
	totalW := len(expr)*step - 7
	startX := (w - totalW) / 2
	if startX < 6 {
		startX = 6
	}
	palette := []color.RGBA{
		{R: 124, G: 211, B: 252, A: 255},
		{R: 241, G: 245, B: 249, A: 255},
		{R: 122, G: 229, B: 224, A: 255},
		{R: 147, G: 197, B: 253, A: 255},
	}
	wavePhase := float64(randInt(0, 628)) / 100.0
	for idx, ch := range expr {
		glyph, ok := captchaGlyphs[ch]
		if !ok {
			continue
		}
		gx := startX + idx*step
		gy := (h-7*scale)/2 + randInt(-3, 3)
		fg := palette[idx%len(palette)]
		for row := 0; row < 7; row++ {
			for col := 0; col < 5; col++ {
				if glyph[row][col] != '1' {
					continue
				}
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						px := gx + col*scale + sx
						py := gy + row*scale + sy + int(math.Sin(float64(px)*0.09+wavePhase)*2.0)
						if px >= 0 && px < w && py >= 0 && py < h {
							img.SetRGBA(px, py, fg)
						}
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func (a *App) newCaptcha(w http.ResponseWriter, r *http.Request) {
	aNum := randInt(1, 9)
	bNum := randInt(1, 9)
	expr := strconv.Itoa(aNum) + "+" + strconv.Itoa(bNum) + "=?"
	pngBytes := renderMathCaptchaPNG(expr)
	idBuf := make([]byte, 12)
	_, _ = rand.Read(idBuf)
	id := hex.EncodeToString(idBuf)

	now := time.Now()
	a.mu.Lock()
	if a.captchas == nil {
		a.captchas = map[string]captchaEntry{}
	}
	for k, v := range a.captchas {
		if now.After(v.Expires) {
			delete(a.captchas, k)
		}
	}
	if len(a.captchas) > 500 {
		a.captchas = map[string]captchaEntry{}
	}
	a.captchas[id] = captchaEntry{
		Answer:  strconv.Itoa(aNum + bNum),
		PNG:     pngBytes,
		Expires: now.Add(5 * time.Minute),
	}
	a.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	jsonOut(w, 200, map[string]string{
		"id":        id,
		"image_url": "/api/v1/auth/captcha/" + id + ".png",
	})
}

func (a *App) serveCaptchaPNG(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/auth/captcha/")
	id := strings.TrimSuffix(name, ".png")
	a.mu.Lock()
	entry, ok := a.captchas[id]
	a.mu.Unlock()
	if !ok || time.Now().After(entry.Expires) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(entry.PNG)
}

// verifyCaptcha validates and consumes (single-use) a CAPTCHA answer.
func (a *App) verifyCaptcha(id, answer string) bool {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	entry, ok := a.captchas[id]
	if !ok {
		return false
	}
	delete(a.captchas, id) // single-use
	if time.Now().After(entry.Expires) {
		return false
	}
	return entry.Answer == answer
}

// authWallpapers returns up to 24 cached local cover URLs for the animated login backdrop.
// Exposes only image URLs — no titles, paths, or private metadata.
func (a *App) authWallpapers(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	cats := a.withLocalCovers(c, a.Engine().Catalogs(c))
	seen := map[string]bool{}
	out := []string{}
	for _, cat := range cats {
		for _, rec := range cat.Data {
			if rec.Type != "game" || rec.CoverURL == nil || *rec.CoverURL == "" {
				continue
			}
			u := *rec.CoverURL
			if strings.Contains(u, "fallback") || seen[u] {
				continue
			}
			seen[u] = true
			out = append(out, u)
			if len(out) >= 24 {
				jsonOut(w, 200, out)
				return
			}
		}
	}
	jsonOut(w, 200, out)
}

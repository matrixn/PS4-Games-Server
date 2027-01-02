// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"ps4server/internal/config"
	"ps4server/internal/metadata"
	"strings"
	"testing"
	"time"
)

func TestCloudFeralAutoindexRedirectAndStorageMode(t *testing.T) {
	// Simulated Feral Hosting Nginx autoindex server.
	feral := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/games/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body>
<a href="../">../</a>
<a href="God_of_War_CUSA07408_v01.00.pkg">God_of_War_CUSA07408_v01.00.pkg</a> 01-Jan-2027 12:00 40G
<a href="GameName-DLPH00000_[Rus].pkg">GameName-DLPH00000_[Rus].pkg</a> 01-Jan-2027 12:00 10G
<a href="GameName-DLPH00000_[Eng].pkg">GameName-DLPH00000_[Eng].pkg</a> 01-Jan-2027 12:00 10G
<a href="GameName-DLPH00000_[MULTI+RUS].pkg">GameName-DLPH00000_[MULTI+RUS].pkg</a> 01-Jan-2027 12:00 10G
<a href="Elden_Ring_CUSA18723_v01.00.pkg.part">Elden_Ring_CUSA18723_v01.00.pkg.part</a> 01-Jan-2027 12:01 12G
<a href="updates/">updates/</a> 01-Jan-2027 12:00 -
</body></html>`))
		case "/user/games/updates/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body>
<a href="../">../</a>
<a href="God_of_War_CUSA07408_UPDATE_v01.35.pkg">God_of_War_CUSA07408_UPDATE_v01.35.pkg</a> 01-Jan-2027 12:05 200M
</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer feral.Close()

	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	c.Scan.IgnoreRusOnly = true

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))

	// 1. Test connection before saving
	tw := request(t, h, "POST", "/api/v1/cloud/test", map[string]any{
		"base_url": feral.URL + "/user/games/",
	}, cookie, csrf)
	if tw.Code != 200 || !strings.Contains(tw.Body.String(), `"file_count":4`) || !strings.Contains(tw.Body.String(), `"downloading_count":1`) {
		t.Fatalf("cloud/test failed: %d %s", tw.Code, tw.Body.String())
	}

	// 2. Enable cloud storage in "cloud" mode with token secret
	uw := request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"enabled": true, "provider": "feral",
		"base_url": feral.URL + "/user/games/", "category": "games",
		"token": "secret123", "storage_mode": "cloud", "proxy_downloads": false,
	}, cookie, csrf)
	if uw.Code != 200 || strings.Contains(uw.Body.String(), "secret123") {
		t.Fatalf("PUT cloud failed or leaked token: %d %s", uw.Code, uw.Body.String())
	}

	// 3. Scan cloud catalog
	sw := request(t, h, "POST", "/api/v1/cloud/scan", map[string]any{}, cookie, csrf)
	if sw.Code != 200 || !strings.Contains(sw.Body.String(), `"file_count":4`) || !strings.Contains(sw.Body.String(), `"downloading_count":1`) {
		t.Fatalf("cloud/scan failed: %d %s", sw.Code, sw.Body.String())
	}

	// 4. /feeds/games returns the 2 cloud PKGs (with /cloud/pkg/ URLs)
	fw := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if fw.Code != 200 {
		t.Fatalf("feeds/games failed: %d", fw.Code)
	}
	var feed struct {
		DATA map[string]map[string]any `json:"DATA"`
	}
	if err := json.Unmarshal(fw.Body.Bytes(), &feed); err != nil {
		t.Fatal(err)
	}
	if len(feed.DATA) != 4 {
		t.Fatalf("expected 4 cloud games in /feeds/games (excluding [Rus] and .pkg.part), got %d: %v", len(feed.DATA), feed.DATA)
	}
	if strings.Contains(strings.ToLower(fw.Body.String()), "[rus]") {
		t.Fatalf("expected [Rus] package excluded from /feeds/games, got %s", fw.Body.String())
	}
	if !strings.Contains(fw.Body.String(), `"has_rus_variant":true`) {
		t.Fatalf("expected [Eng] sibling marked with has_rus_variant=true, got %s", fw.Body.String())
	}

	// 5. /cloud/pkg/... issues HTTP 302 direct redirect to Feral with ?token=secret123 (0 MB NAS traffic)
	rw := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/cloud/pkg/God_of_War_CUSA07408_v01.00.pkg", nil)
	h.ServeHTTP(rw, req)
	if rw.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect, got %d", rw.Code)
	}
	wantLoc := feral.URL + "/user/games/God_of_War_CUSA07408_v01.00.pkg?token=secret123"
	if got := rw.Header().Get("Location"); got != wantLoc {
		t.Fatalf("unexpected Location header: got %q want %q", got, wantLoc)
	}

	// 6. Switch storage_mode to "internal" -> cloud games disappear from /feeds/games
	if w := request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"enabled": true, "provider": "feral",
		"base_url": feral.URL + "/user/games/", "category": "games",
		"storage_mode": "internal",
	}, cookie, csrf); w.Code != 200 {
		t.Fatalf("PUT internal mode failed: %d", w.Code)
	}
	fw2 := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if fw2.Code == 200 && strings.Contains(fw2.Body.String(), "God_of_War") {
		t.Fatalf("expected cloud games hidden when storage_mode=internal, got %s", fw2.Body.String())
	}
}

func TestCloudMultiSourceAndTasksRespectStorageMode(t *testing.T) {
	src1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body>
<a href="Alpha_CUSA11111_v01.00.pkg">Alpha_CUSA11111_v01.00.pkg</a> 01-Jan-2027 12:00 10G
</body></html>`))
	}))
	defer src1.Close()

	src2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body>
<a href="Beta_CUSA22222_v01.00.pkg">Beta_CUSA22222_v01.00.pkg</a> 01-Jan-2027 12:00 20G
</body></html>`))
	}))
	defer src2.Close()

	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))

	// Save 2 active Feral/HTTP sources + 1 disabled TorBox source (api_key redacted)
	putResp := request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"storage_mode": "cloud",
		"sources": []map[string]any{
			{"id": "feral-a", "name": "Feral A", "provider": "feral", "enabled": true, "base_url": src1.URL + "/", "category": "games", "token": "tokA"},
			{"id": "feral-b", "name": "Feral B", "provider": "feral", "enabled": true, "base_url": src2.URL + "/", "category": "games", "token": "tokB"},
			{"id": "torbox-1", "name": "TorBox", "provider": "torbox", "enabled": false, "api_key": "tb_secret_key"},
		},
	}, cookie, csrf)
	if putResp.Code != 200 {
		t.Fatalf("PUT multi-source failed: %d %s", putResp.Code, putResp.Body.String())
	}
	if strings.Contains(putResp.Body.String(), "tokA") || strings.Contains(putResp.Body.String(), "tokB") || strings.Contains(putResp.Body.String(), "tb_secret_key") {
		t.Fatalf("secrets leaked in PUT /api/v1/cloud response: %s", putResp.Body.String())
	}

	// Re-saving without secrets must preserve saved tokens & api_key
	putResp2 := request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"storage_mode": "cloud",
		"sources": []map[string]any{
			{"id": "feral-a", "name": "Feral A", "provider": "feral", "enabled": true, "base_url": src1.URL + "/", "category": "games"},
			{"id": "feral-b", "name": "Feral B", "provider": "feral", "enabled": true, "base_url": src2.URL + "/", "category": "games"},
			{"id": "torbox-1", "name": "TorBox", "provider": "torbox", "enabled": false},
		},
	}, cookie, csrf)
	if putResp2.Code != 200 || !strings.Contains(putResp2.Body.String(), `"token_set":true`) || !strings.Contains(putResp2.Body.String(), `"api_key_set":true`) {
		t.Fatalf("secret preservation failed: %d %s", putResp2.Code, putResp2.Body.String())
	}

	// Test per-source connection reusing saved token via source_id
	tw := request(t, h, "POST", "/api/v1/cloud/test", map[string]any{
		"source_id": "feral-b",
	}, cookie, csrf)
	if tw.Code != 200 || !strings.Contains(tw.Body.String(), `"file_count":1`) {
		t.Fatalf("cloud/test by source_id failed: %d %s", tw.Code, tw.Body.String())
	}

	// Scan both active HTTP sources (TorBox placeholder skipped cleanly)
	sw := request(t, h, "POST", "/api/v1/cloud/scan", map[string]any{}, cookie, csrf)
	if sw.Code != 200 || !strings.Contains(sw.Body.String(), `"file_count":2`) {
		t.Fatalf("multi-source cloud/scan failed: %d %s", sw.Code, sw.Body.String())
	}

	// Multi-source /cloud/pkg/<source_id>/... redirects to the exact matching source with its preserved token
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, httptest.NewRequest("GET", "/cloud/pkg/feral-b/Beta_CUSA22222_v01.00.pkg", nil))
	if rw.Code != http.StatusFound || rw.Header().Get("Location") != src2.URL+"/Beta_CUSA22222_v01.00.pkg?token=tokB" {
		t.Fatalf("feral-b redirect mismatch: %d %q", rw.Code, rw.Header().Get("Location"))
	}

	// Verify artwork task & collectLibraryVideoIDs honor storage_mode
	a.mu.Lock()
	cache := a.loadCloudCacheLocked()
	cache.Files[0].IGDB = map[string]any{
		"videos": []any{map[string]any{"video_id": "dQw4w9WgXcQ"}},
	}
	_ = a.saveCloudCacheLocked(cache)
	a.mu.Unlock()

	if ids := a.collectLibraryVideoIDs(a.Config()); len(ids) != 1 || ids[0] != "dQw4w9WgXcQ" {
		t.Fatalf("expected cloud video ID in cloud mode, got %v", ids)
	}
	if checked, updated := a.cacheArtworkTask(t.Context(), a.Config(), true); checked != 0 || updated != 0 {
		t.Fatalf("expected 0 remote HTTP covers, got %d/%d", checked, updated)
	}
	snap := a.taskSnapshot("cache-force")
	if !strings.Contains(snap.Current, "cloud") || !strings.Contains(snap.Current, "2 catalog item") {
		t.Fatalf("expected descriptive storage-mode artwork task status, got %q", snap.Current)
	}
	// Switching to internal removes cloud video IDs from collectLibraryVideoIDs
	cfgInt := a.Config()
	cfgInt.Cloud.StorageMode = "internal"
	if ids := a.collectLibraryVideoIDs(cfgInt); len(ids) != 0 {
		t.Fatalf("expected 0 video IDs in internal mode, got %v", ids)
	}

	// Per-game Install Notes: save, verify live in /feeds/games without rescan, preserve overrides, then clear
	nw := request(t, h, "PUT", "/api/v1/games/notes", map[string]any{
		"title_id":      "CUSA11111",
		"install_notes": "1. Install Base Game\r\n2. Install Update + Backport 9.00",
	}, cookie, csrf)
	if nw.Code != 200 || !strings.Contains(nw.Body.String(), `"install_notes":"1. Install Base Game\n2. Install Update + Backport 9.00"`) {
		t.Fatalf("PUT games/notes failed: %d %s", nw.Code, nw.Body.String())
	}
	fwNotes := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if fwNotes.Code != 200 || !strings.Contains(fwNotes.Body.String(), `"install_notes":"1. Install Base Game\n2. Install Update + Backport 9.00"`) {
		t.Fatalf("expected install_notes live in /feeds/games: %d %s", fwNotes.Code, fwNotes.Body.String())
	}
	// Clear notes
	cw := request(t, h, "PUT", "/api/v1/games/notes", map[string]any{
		"title_id":      "CUSA11111",
		"install_notes": "",
	}, cookie, csrf)
	if cw.Code != 200 {
		t.Fatalf("clear games/notes failed: %d %s", cw.Code, cw.Body.String())
	}
	fwCleared := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if strings.Contains(fwCleared.Body.String(), "install_notes") {
		t.Fatalf("expected install_notes removed after clearing: %s", fwCleared.Body.String())
	}
}

func TestCloudTorboxMylistRequestdlAndRedirect(t *testing.T) {
	tb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/api/torrents/mylist":
			if r.Header.Get("Authorization") != "Bearer tb_live_key" {
				http.Error(w, "unauthorized", 401)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"data":[
				{"id":42,"name":"Bloodborne","cached":true,"download_finished":true,"download_state":"cached","files":[
					{"id":0,"name":"Bloodborne/Bloodborne_CUSA00900_v01.00.pkg","short_name":"Bloodborne_CUSA00900_v01.00.pkg","size":30000000000},
					{"id":1,"name":"Bloodborne/readme.txt","short_name":"readme.txt","size":1024}
				]},
				{"id":43,"name":"EldenRing","cached":false,"download_finished":false,"download_state":"downloading","files":[
					{"id":0,"name":"EldenRing_CUSA18723_v01.00.pkg","short_name":"EldenRing_CUSA18723_v01.00.pkg","size":40000000000}
				]}
			]}`))
		case "/v1/api/torrents/requestdl":
			if r.URL.Query().Get("token") != "tb_live_key" || r.URL.Query().Get("torrent_id") != "42" || r.URL.Query().Get("file_id") != "0" {
				http.Error(w, "bad requestdl query", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"data":"https://cdn.torbox.example/files/bloodborne.pkg?sig=temp"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer tb.Close()

	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))

	// 1. Test TorBox connection directly
	tw := request(t, h, "POST", "/api/v1/cloud/test", map[string]any{
		"provider": "torbox", "api_key": "tb_live_key", "base_url": tb.URL,
	}, cookie, csrf)
	if tw.Code != 200 || !strings.Contains(tw.Body.String(), `"file_count":1`) || !strings.Contains(tw.Body.String(), `"downloading_count":1`) {
		t.Fatalf("torbox cloud/test failed: %d %s", tw.Code, tw.Body.String())
	}

	// 2. Save TorBox source in cloud mode (API key redacted)
	uw := request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"storage_mode": "cloud",
		"sources": []map[string]any{
			{"id": "torbox-main", "name": "TorBox", "provider": "torbox", "enabled": true, "api_key": "tb_live_key", "base_url": tb.URL, "category": "games"},
		},
	}, cookie, csrf)
	if uw.Code != 200 || strings.Contains(uw.Body.String(), "tb_live_key") {
		t.Fatalf("PUT torbox failed or leaked API key: %d %s", uw.Code, uw.Body.String())
	}

	// 3. Scan TorBox & confirm only ready .pkg appears in /feeds/games (no API key!)
	sw := request(t, h, "POST", "/api/v1/cloud/scan", map[string]any{}, cookie, csrf)
	if sw.Code != 200 || !strings.Contains(sw.Body.String(), `"file_count":1`) || !strings.Contains(sw.Body.String(), `"downloading_count":1`) {
		t.Fatalf("torbox scan failed: %d %s", sw.Code, sw.Body.String())
	}
	fw := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if fw.Code != 200 || !strings.Contains(fw.Body.String(), "Bloodborne_CUSA00900_v01.00.pkg") || strings.Contains(fw.Body.String(), "EldenRing") || strings.Contains(fw.Body.String(), "tb_live_key") {
		t.Fatalf("unexpected torbox /feeds/games output: %d %s", fw.Code, fw.Body.String())
	}

	// 4. Download URL resolves fresh TorBox CDN link via requestdl and issues 302 with zero API key leak
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, httptest.NewRequest("GET", "/cloud/pkg/torbox-main/tb-42-0/Bloodborne_CUSA00900_v01.00.pkg", nil))
	if rw.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect from TorBox route, got %d %s", rw.Code, rw.Body.String())
	}
	if got := rw.Header().Get("Location"); got != "https://cdn.torbox.example/files/bloodborne.pkg?sig=temp" {
		t.Fatalf("unexpected TorBox redirect Location: %q", got)
	}
}

func TestCloudScanEnrichesIGDBGenresScreenshotsAndVideos(t *testing.T) {
	// Tiny valid JPEG for fake IGDB image CDN.
	var jpgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 40, G: 120, B: 220, A: 255})
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	jpgBytes := jpgBuf.Bytes()

	// Fake IGDB/Twitch API server.
	var lastSearch string
	igdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
		case r.URL.Path == "/games":
			bodyBytes, _ := io.ReadAll(r.Body)
			body := string(bodyBytes)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(body, "search ") {
				lastSearch = body
				if !strings.Contains(strings.ToLower(body), "god of war") {
					_, _ = w.Write([]byte(`[]`))
					return
				}
				_, _ = w.Write([]byte(`[{"id":19560,"name":"God of War"}]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":19560,"name":"God of War","summary":"Kratos and Atreus journey.","genres":[{"name":"Action"},{"name":"Adventure"}],"cover":{"image_id":"cov1"},"screenshots":[{"image_id":"ss1"}],"videos":[{"name":"Trailer","video_id":"K0u_kAWLJOA"}]}]`))
		case strings.HasPrefix(r.URL.Path, "/img/"):
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpgBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer igdb.Close()

	// Simulated Feral autoindex with a raw scene filename (no HTTP Range header parsing).
	feral := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/games/" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><a href="God_of_War_CUSA07408_v01.00.pkg">God_of_War_CUSA07408_v01.00.pkg</a> 01-Jan-2027 12:00 40G</body></html>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer feral.Close()

	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	c.IGDB.Enabled = true
	c.IGDB.ClientID = "cid"
	c.IGDB.ClientSecret = "sec"
	c.IGDB.IntervalMS = 0

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.Engine().Enricher = &metadata.Service{
		HTTP:      igdb.Client(),
		TokenURL:  igdb.URL + "/token",
		GamesURL:  igdb.URL + "/games",
		ImageBase: igdb.URL + "/img/",
		Now:       time.Now,
	}
	h := a.Handler(false)
	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))

	request(t, h, "PUT", "/api/v1/cloud", map[string]any{
		"storage_mode": "cloud",
		"sources": []map[string]any{
			{"id": "feral-1", "name": "Feral", "provider": "feral", "enabled": true, "base_url": feral.URL + "/games/", "category": "games"},
		},
	}, cookie, csrf)

	sw := request(t, h, "POST", "/api/v1/cloud/scan", map[string]any{"force": true}, cookie, csrf)
	if sw.Code != 200 {
		t.Fatalf("cloud/scan failed: %d %s", sw.Code, sw.Body.String())
	}
	fw := request(t, h, "GET", "/feeds/games", nil, nil, "")
	if fw.Code != 200 {
		t.Fatalf("feeds/games failed: %d", fw.Code)
	}
	body := fw.Body.String()
	if !strings.Contains(body, `"Action"`) || !strings.Contains(body, `"Adventure"`) {
		t.Fatalf("missing IGDB genres in cloud feed (lastSearch=%q): %s", lastSearch, body)
	}
	if !strings.Contains(body, `"ss1"`) || !strings.Contains(body, `"K0u_kAWLJOA"`) {
		t.Fatalf("missing IGDB screenshots/videos in cloud feed: %s", body)
	}
	if !strings.Contains(body, `/covers/igdb/screenshots/CUSA07408/cov1.jpg`) {
		t.Fatalf("missing fallback IGDB cover_url in cloud feed: %s", body)
	}
}

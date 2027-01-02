// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"ps4server/internal/config"
	"strings"
	"testing"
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

// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"encoding/json"
	"net/http/httptest"
	"ps4server/internal/config"
	"strings"
	"testing"
)

func TestAnalyticsAliasDownloadsInvitesAndAlerts(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	c.Users.Enabled = true
	c.Users.AllowRegistration = true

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

	// Seed a PS4 client with coordinates and a completed download.
	dlReq := httptest.NewRequest("GET", "/pkg/games/bloodborne.pkg", nil)
	dlReq.Header.Set("X-Forwarded-For", "82.77.10.20")
	dlReq.Header.Set("User-Agent", "Playarr/1.0")
	a.recordClientDevice(dlReq, "PS4-AL01", "Bedroom PS4", "11.00", "r50.64", "", "", "", "", "", "sync")
	a.clientsMu.Lock()
	a.loadClientsLocked()
	if rec, ok := a.clients["82.77.10.20"]; ok {
		rec.Country = "RO"
		rec.City = "Bucharest"
		rec.ISP = "Digi"
		rec.Lat = 44.43
		rec.Lon = 26.10
		a.saveClientsLocked()
	}
	a.clientsMu.Unlock()

	ad, finish := a.startActiveDownload(dlReq, "=Bloodborne", "CUSA00900", "game", "01.09", 256*1024)
	ad.BytesSent.Add(256 * 1024)
	finish()

	// Verify /analytics.js and Leaflet assets are served (not 404).
	for _, assetPath := range []string{"/analytics.js", "/leaflet.js", "/leaflet.css"} {
		if aw := request(t, h, "GET", assetPath, nil, nil, ""); aw.Code != 200 {
			t.Fatalf("expected 200 serving %s, got %d", assetPath, aw.Code)
		}
	}

	// 1. Alias API
	if w := request(t, h, "PUT", "/api/v1/clients/alias", map[string]string{
		"ip": "82.77.10.20", "alias": "PS4 Dormitor",
	}, cookie, csrf); w.Code != 200 {
		t.Fatalf("PUT clients/alias failed: %d %s", w.Code, w.Body.String())
	}

	// 2. Global Download History + CSV Export (formula injection neutralized)
	hw := request(t, h, "GET", "/api/v1/downloads/history?country=RO&range=7d", nil, cookie, csrf)
	if hw.Code != 200 {
		t.Fatalf("downloads/history failed: %d %s", hw.Code, hw.Body.String())
	}
	var hResp struct {
		Summary struct {
			TotalDownloads int `json:"total_downloads"`
		} `json:"summary"`
		Downloads []GlobalDownloadEntry `json:"downloads"`
	}
	if err := json.Unmarshal(hw.Body.Bytes(), &hResp); err != nil {
		t.Fatal(err)
	}
	if hResp.Summary.TotalDownloads != 1 || hResp.Downloads[0].City != "Bucharest" {
		t.Fatalf("unexpected download history: %+v", hResp)
	}

	csvW := request(t, h, "GET", "/api/v1/downloads/export.csv?range=7d", nil, cookie, csrf)
	if csvW.Code != 200 || !strings.Contains(csvW.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("export.csv failed: %d %s", csvW.Code, csvW.Header().Get("Content-Type"))
	}
	if !strings.Contains(csvW.Body.String(), "'=Bloodborne") {
		t.Fatalf("expected CSV formula neutralization, got:\n%s", csvW.Body.String())
	}

	// 3. Analytics + Map Pins + Version Adoption
	aw := request(t, h, "GET", "/api/v1/analytics?range=7d", nil, cookie, csrf)
	if aw.Code != 200 {
		t.Fatalf("analytics failed: %d %s", aw.Code, aw.Body.String())
	}
	var aResp struct {
		Pins []struct {
			IP    string `json:"ip"`
			Alias string `json:"alias"`
			City  string `json:"city"`
		} `json:"pins"`
		TopGames []struct {
			TitleID string `json:"title_id"`
		} `json:"top_games"`
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(aw.Body.Bytes(), &aResp); err != nil {
		t.Fatal(err)
	}
	if len(aResp.Pins) != 1 || aResp.Pins[0].Alias != "PS4 Dormitor" || aResp.Pins[0].City != "Bucharest" {
		t.Fatalf("unexpected analytics pins: %+v", aResp.Pins)
	}
	if len(aResp.TopGames) != 1 || aResp.TopGames[0].TitleID != "CUSA00900" {
		t.Fatalf("unexpected top games: %+v", aResp.TopGames)
	}
	if len(aResp.Versions) == 0 || aResp.Versions[0].Version != "r50.64" {
		t.Fatalf("unexpected versions: %+v", aResp.Versions)
	}

	// 4. Invite Share Codes (empty list must be [] not null, then single-use)
	if emptyInv := request(t, h, "GET", "/api/v1/invites", nil, cookie, csrf); emptyInv.Code != 200 || strings.TrimSpace(emptyInv.Body.String()) != "[]" {
		t.Fatalf("expected [] for empty invites, got %d %q", emptyInv.Code, emptyInv.Body.String())
	}
	iw := request(t, h, "POST", "/api/v1/invites", map[string]any{
		"note": "Friend test", "ttl_hours": 24, "max_uses": 1,
	}, cookie, csrf)
	if iw.Code != 201 {
		t.Fatalf("POST invites failed: %d %s", iw.Code, iw.Body.String())
	}
	var inv InviteCode
	_ = json.Unmarshal(iw.Body.Bytes(), &inv)
	if !strings.HasPrefix(inv.Code, "PLYR-") {
		t.Fatalf("unexpected invite code: %s", inv.Code)
	}
	// First use succeeds
	cid1, cans1 := testCaptcha(t, a)
	rw1 := request(t, h, "POST", "/api/v1/auth/register", map[string]string{
		"email": "invited@example.com", "name": "Invited", "password": "strong-password-123",
		"invite_code": inv.Code, "captcha_id": cid1, "captcha_answer": cans1,
	}, nil, "")
	if rw1.Code != 201 {
		t.Fatalf("register with valid invite failed: %d %s", rw1.Code, rw1.Body.String())
	}
	// Second use fails because max_uses == 1
	cid2, cans2 := testCaptcha(t, a)
	rw2 := request(t, h, "POST", "/api/v1/auth/register", map[string]string{
		"email": "second@example.com", "name": "Second", "password": "strong-password-123",
		"invite_code": inv.Code, "captcha_id": cid2, "captcha_answer": cans2,
	}, nil, "")
	if rw2.Code != 400 {
		t.Fatalf("expected 400 reusing exhausted invite, got %d %s", rw2.Code, rw2.Body.String())
	}
	if dw := request(t, h, "DELETE", "/api/v1/invites?code="+inv.Code, nil, cookie, csrf); dw.Code != 200 {
		t.Fatalf("DELETE invite failed: %d", dw.Code)
	}

	// 5. New admin email alert settings round-trip
	ew := request(t, h, "PUT", "/api/v1/email", map[string]any{
		"enabled": true, "mode": "gmail_oauth", "sender_name": "Playarr",
		"notify_new_country": true, "notify_anon_download": true, "daily_traffic_alert_gb": 50,
	}, cookie, csrf)
	if ew.Code != 200 || !strings.Contains(ew.Body.String(), `"daily_traffic_alert_gb":50`) {
		t.Fatalf("PUT email alerts failed: %d %s", ew.Code, ew.Body.String())
	}
}

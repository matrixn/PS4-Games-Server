// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"testing"
	"time"
)

func TestClientsTrackingAndAdminAPI(t *testing.T) {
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

	// Registered user (unpaired browser session from 10.0.0.55)
	uc, _ := registerTestUser(t, a, h, "viewer@example.com", "Viewer", "player-password-123")
	sessReq := httptest.NewRequest("GET", "/feeds/games", nil)
	sessReq.AddCookie(uc)
	sessReq.Header.Set("X-Forwarded-For", "10.0.0.55")
	sessReq.Header.Set("User-Agent", "Mozilla/5.0")
	h.ServeHTTP(httptest.NewRecorder(), sessReq)

	// 1. Anonymous visitor downloading public branded PKG via reverse proxy (with CF-IPCountry)
	pkgReq := httptest.NewRequest("GET", "/downloads/playarr-client-branded.pkg", nil)
	pkgReq.RemoteAddr = "172.17.0.1:41234"
	pkgReq.Header.Set("X-Forwarded-For", "91.200.30.40, 172.17.0.1")
	pkgReq.Header.Set("CF-IPCountry", "RO")
	pkgReq.Header.Set("User-Agent", "curl/8.5")
	h.ServeHTTP(httptest.NewRecorder(), pkgReq)

	// Simulate a completed 128 KB game download on the LAN PS4 IP.
	dlReq := httptest.NewRequest("GET", "/pkg/games/god-of-war.pkg", nil)
	dlReq.Header.Set("X-Forwarded-For", "192.168.0.215")
	ad, finish := a.startActiveDownload(dlReq, "God of War", "CUSA07408", "game", "01.00", 128*1024)
	ad.BytesSent.Add(128 * 1024)
	finish()

	// 2. PS4 app feed request (anonymous LAN IP)
	feedReq := httptest.NewRequest("GET", "/feeds/games", nil)
	feedReq.RemoteAddr = "172.17.0.1:41235"
	feedReq.Header.Set("X-Forwarded-For", "192.168.0.215, 172.17.0.1")
	feedReq.Header.Set("User-Agent", "PS4-Games-Installer/1.0")
	h.ServeHTTP(httptest.NewRecorder(), feedReq)

	// 3. Paired console sync owned by admin from WAN IP
	codeResp := request(t, h, "POST", "/api/v1/device/code", map[string]string{
		"device_id":   "PS4-TEST0001",
		"device_name": "Living Room PS4",
	}, nil, "")
	if codeResp.Code != 200 {
		t.Fatalf("device/code failed: %d %s", codeResp.Code, codeResp.Body.String())
	}
	var pc struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(codeResp.Body.Bytes(), &pc)
	cid0, cans0 := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid0, "captcha_answer": cans0,
	}, nil, ""))
	if w := request(t, h, "POST", "/api/v1/device/activate", map[string]string{"code": pc.Code}, cookie, csrf); w.Code != 200 {
		t.Fatalf("device/activate failed: %d %s", w.Code, w.Body.String())
	}
	pollResp := request(t, h, "GET", "/api/v1/device/poll?device_id=PS4-TEST0001&code="+pc.Code, nil, nil, "")
	var pollData struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(pollResp.Body.Bytes(), &pollData)
	if pollData.Token == "" {
		t.Fatalf("expected bearer token from device/poll, got %s", pollResp.Body.String())
	}

	syncPayload, _ := json.Marshal(map[string]any{
		"console_id":  "PS4-TEST0001",
		"name":        "Living Room PS4",
		"firmware":    "11.00",
		"app_version": "r50.65",
		"installed":   []map[string]any{},
	})
	syncReq := httptest.NewRequest("POST", "/api/v1/console/sync", bytes.NewReader(syncPayload))
	syncReq.Header.Set("Content-Type", "application/json")
	syncReq.Header.Set("Authorization", "Bearer "+pollData.Token)
	syncReq.Header.Set("X-Real-IP", "82.77.10.20")
	syncReq.RemoteAddr = "127.0.0.1:50000"
	sw := httptest.NewRecorder()
	h.ServeHTTP(sw, syncReq)
	if sw.Code != 200 {
		t.Fatalf("console/sync failed: %d %s", sw.Code, sw.Body.String())
	}

	// Seed one stale offline IP (last seen 15 minutes ago) to verify online/offline status dots.
	a.clientsMu.Lock()
	a.loadClientsLocked()
	oldTime := time.Now().UTC().Add(-15 * time.Minute).Format(time.RFC3339)
	a.clients["203.0.113.99"] = &ClientRecord{
		IP:        "203.0.113.99",
		FirstSeen: oldTime,
		LastSeen:  oldTime,
	}
	a.clientsDirty = true
	a.saveClientsLocked()
	a.clientsMu.Unlock()

	// Non-admin gets 403 on admin clients API.
	if w := request(t, h, "GET", "/api/v1/clients", nil, uc, ""); w.Code != 403 {
		t.Fatalf("expected 403 for non-admin on /api/v1/clients, got %d", w.Code)
	}

	// Non-admin & public callers get aggregate online counts (web + PS4 app) from /api/v1/presence without leaking IPs.
	pw := request(t, h, "GET", "/api/v1/presence", nil, uc, "")
	if pw.Code != 200 {
		t.Fatalf("expected 200 on /api/v1/presence for non-admin, got %d %s", pw.Code, pw.Body.String())
	}
	if bytes.Contains(pw.Body.Bytes(), []byte("192.168.0.215")) || bytes.Contains(pw.Body.Bytes(), []byte("viewer@example.com")) {
		t.Fatalf("presence leaked private data: %s", pw.Body.String())
	}
	var pres struct {
		OnlineWeb   int `json:"online_web"`
		OnlinePS4   int `json:"online_ps4"`
		OnlineTotal int `json:"online_total"`
	}
	if err := json.Unmarshal(pw.Body.Bytes(), &pres); err != nil {
		t.Fatalf("decode presence: %v", err)
	}
	if pres.OnlineWeb < 1 || pres.OnlinePS4 < 2 || pres.OnlineTotal != pres.OnlineWeb+pres.OnlinePS4 {
		t.Fatalf("expected web>=1 and ps4>=2 (paired + anonymous PS4 app), got %+v", pres)
	}

	aw := request(t, h, "GET", "/api/v1/clients", nil, cookie, csrf)
	if aw.Code != 200 {
		t.Fatalf("expected 200 for admin on /api/v1/clients, got %d %s", aw.Code, aw.Body.String())
	}
	var resp struct {
		Summary struct {
			TotalIPs       int `json:"total_ips"`
			KnownUsers     int `json:"known_users"`
			AnonymousIPs   int `json:"anonymous_ips"`
			PS4Clients     int `json:"ps4_clients"`
			PairedConsoles int `json:"paired_consoles"`
			PKGDownloaders int `json:"pkg_downloaders"`
			OnlineWeb      int `json:"online_web"`
			OnlinePS4      int `json:"online_ps4"`
			OnlineIPs      int `json:"online_ips"`
			OnlineTotal    int `json:"online_total"`
		} `json:"summary"`
		Groups []struct {
			Key            string         `json:"key"`
			Anonymous      bool           `json:"anonymous"`
			UserEmail      string         `json:"user_email"`
			ActivatedCount int            `json:"activated_count"`
			OnlineCount    int            `json:"online_count"`
			IPs            []ClientRecord `json:"ips"`
		} `json:"groups"`
		Clients []ClientRecord `json:"clients"`
	}
	if err := json.Unmarshal(aw.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode /api/v1/clients: %v", err)
	}
	if resp.Summary.KnownUsers < 2 || resp.Summary.AnonymousIPs < 2 || resp.Summary.PKGDownloaders < 1 || resp.Summary.PairedConsoles != 1 || resp.Summary.OnlinePS4 < 2 {
		t.Fatalf("unexpected summary: %+v", resp.Summary)
	}
	var foundActivated, foundNotActivated, foundAnonPKG, foundAnonGroup, foundStaleOffline bool
	for _, rec := range resp.Clients {
		if rec.IP == "203.0.113.99" && !rec.Online {
			foundStaleOffline = true
		}
		if rec.IP == "82.77.10.20" && rec.Online && rec.ActivationStatus == "activated" && rec.Paired && rec.Firmware == "11.00" && rec.AppVersion == "r50.65" {
			foundActivated = true
		}
		if rec.IP == "10.0.0.55" && rec.Online && rec.UserEmail == "viewer@example.com" && rec.ActivationStatus == "not_activated" {
			foundNotActivated = true
		}
		if rec.IP == "91.200.30.40" && rec.Online && rec.ActivationStatus == "anonymous" && hasAction(rec.Actions, "client_pkg") && rec.Country == "RO" {
			foundAnonPKG = true
		}
		if rec.IP == "192.168.0.215" && (rec.TotalDownloaded < 128*1024 || len(rec.Downloads) == 0 || rec.Downloads[0].Title != "God of War") {
			t.Fatalf("expected recorded game download on 192.168.0.215, got %+v", rec)
		}
	}
	for _, g := range resp.Groups {
		if g.Anonymous && g.Key == "_anonymous" && len(g.IPs) >= 2 && g.OnlineCount >= 2 {
			foundAnonGroup = true
		}
	}
	if !foundActivated || !foundNotActivated || !foundAnonPKG || !foundAnonGroup || !foundStaleOffline {
		t.Fatalf("missing expected flags (activated=%v notActivated=%v anonPKG=%v anonGroup=%v staleOffline=%v): clients=%+v",
			foundActivated, foundNotActivated, foundAnonPKG, foundAnonGroup, foundStaleOffline, resp.Clients)
	}
	if _, err := os.Stat(filepath.Join(a.initial.DataDir, "clients.json")); err != nil {
		t.Fatalf("expected clients.json persisted on disk: %v", err)
	}
	if w := request(t, h, "DELETE", "/api/v1/clients?ip=192.168.0.215", nil, cookie, csrf); w.Code != 200 {
		t.Fatalf("DELETE /api/v1/clients failed: %d %s", w.Code, w.Body.String())
	}
}

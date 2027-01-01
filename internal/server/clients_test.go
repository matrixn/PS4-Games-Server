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

	// 1. Anonymous visitor downloading public branded PKG via reverse proxy
	pkgReq := httptest.NewRequest("GET", "/downloads/playarr-client-branded.pkg", nil)
	pkgReq.RemoteAddr = "172.17.0.1:41234"
	pkgReq.Header.Set("X-Forwarded-For", "91.200.30.40, 172.17.0.1")
	pkgReq.Header.Set("User-Agent", "curl/8.5")
	h.ServeHTTP(httptest.NewRecorder(), pkgReq)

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

	// Non-admin gets 403.
	if w := request(t, h, "GET", "/api/v1/clients", nil, uc, ""); w.Code != 403 {
		t.Fatalf("expected 403 for non-admin on /api/v1/clients, got %d", w.Code)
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
		} `json:"summary"`
		Groups []struct {
			Key            string         `json:"key"`
			Anonymous      bool           `json:"anonymous"`
			UserEmail      string         `json:"user_email"`
			ActivatedCount int            `json:"activated_count"`
			IPs            []ClientRecord `json:"ips"`
		} `json:"groups"`
		Clients []ClientRecord `json:"clients"`
	}
	if err := json.Unmarshal(aw.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode /api/v1/clients: %v", err)
	}
	if resp.Summary.KnownUsers < 2 || resp.Summary.AnonymousIPs < 2 || resp.Summary.PKGDownloaders < 1 || resp.Summary.PairedConsoles != 1 {
		t.Fatalf("unexpected summary: %+v", resp.Summary)
	}
	var foundActivated, foundNotActivated, foundAnonPKG, foundAnonGroup bool
	for _, rec := range resp.Clients {
		if rec.IP == "82.77.10.20" && rec.ActivationStatus == "activated" && rec.Paired && rec.Firmware == "11.00" && rec.AppVersion == "r50.65" {
			foundActivated = true
		}
		if rec.IP == "10.0.0.55" && rec.UserEmail == "viewer@example.com" && rec.ActivationStatus == "not_activated" {
			foundNotActivated = true
		}
		if rec.IP == "91.200.30.40" && rec.ActivationStatus == "anonymous" && hasAction(rec.Actions, "client_pkg") {
			foundAnonPKG = true
		}
	}
	for _, g := range resp.Groups {
		if g.Anonymous && g.Key == "_anonymous" && len(g.IPs) >= 2 {
			foundAnonGroup = true
		}
	}
	if !foundActivated || !foundNotActivated || !foundAnonPKG || !foundAnonGroup {
		t.Fatalf("missing expected flags (activated=%v notActivated=%v anonPKG=%v anonGroup=%v): clients=%+v",
			foundActivated, foundNotActivated, foundAnonPKG, foundAnonGroup, resp.Clients)
	}
	if _, err := os.Stat(filepath.Join(a.initial.DataDir, "clients.json")); err != nil {
		t.Fatalf("expected clients.json persisted on disk: %v", err)
	}
	if w := request(t, h, "DELETE", "/api/v1/clients?ip=192.168.0.215", nil, cookie, csrf); w.Code != 200 {
		t.Fatalf("DELETE /api/v1/clients failed: %d %s", w.Code, w.Body.String())
	}
}

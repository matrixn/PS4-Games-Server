// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"ps4server/internal/config"
	"testing"
)

func TestDevicePairingConsolesAndSaveBackups(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:8080"
	c.Configured = true
	c.Admin.Username = "admin"
	hash, err := config.Hash("admin-test-password-123")
	if err != nil {
		t.Fatal(err)
	}
	c.Admin.Hash = hash
	c.Users.Enabled = true
	c.Users.AllowRegistration = true

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	// 1. Register two users: Alice and Bob.
	aliceCookie, aliceCSRF := registerTestUser(t, h, "alice@example.com", "Alice", "alice-password-123")
	bobCookie, bobCSRF := registerTestUser(t, h, "bob@example.com", "Bob", "bob-password-123")
	_ = bobCSRF

	// 2. PS4 console requests a pairing code.
	codeRes := request(t, h, "POST", "/api/v1/device/code", map[string]string{
		"device_id": "PS4-TEST0001", "device_name": "Living Room PS4",
	}, nil, "")
	if codeRes.Code != 200 {
		t.Fatalf("device/code failed: %d %s", codeRes.Code, codeRes.Body.String())
	}
	var codeData struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(codeRes.Body.Bytes(), &codeData)
	if !rePairingCode.MatchString(codeData.Code) {
		t.Fatalf("invalid code format: %q", codeData.Code)
	}

	// 3. Before activation, poll returns pending.
	pollPending := request(t, h, "GET", "/api/v1/device/poll?device_id=PS4-TEST0001&code="+codeData.Code, nil, nil, "")
	if !bytes.Contains(pollPending.Body.Bytes(), []byte(`"pending"`)) {
		t.Fatalf("expected pending, got %s", pollPending.Body.String())
	}

	// 4. Alice activates the code via /api/v1/device/activate.
	actRes := request(t, h, "POST", "/api/v1/device/activate", map[string]string{"code": codeData.Code}, aliceCookie, aliceCSRF)
	if actRes.Code != 200 {
		t.Fatalf("device/activate failed: %d %s", actRes.Code, actRes.Body.String())
	}

	// 5. Console polls again and gets its device token once.
	pollPaired := request(t, h, "GET", "/api/v1/device/poll?device_id=PS4-TEST0001&code="+codeData.Code, nil, nil, "")
	var pairedData struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(pollPaired.Body.Bytes(), &pairedData)
	if pairedData.Status != "paired" || pairedData.Token == "" {
		t.Fatalf("expected paired token, got %s", pollPaired.Body.String())
	}

	// 6. Console syncs installed games with device Bearer token.
	syncBody, _ := json.Marshal(map[string]any{
		"console_id": "PS4-TEST0001", "firmware": "11.00", "app_version": "50.47",
		"installed": []map[string]any{
			{"title_id": "CUSA10000", "name": "DOOM", "version": "01.12", "save_hash": "hash_v1", "save_size": 1024, "save_updated_at": "2026-12-31T10:00:00Z"},
		},
	})
	syncReq := httptest.NewRequest("POST", "/api/v1/console/sync", bytes.NewReader(syncBody))
	syncReq.Header.Set("Content-Type", "application/json")
	syncReq.Header.Set("Authorization", "Bearer "+pairedData.Token)
	syncW := httptest.NewRecorder()
	h.ServeHTTP(syncW, syncReq)
	if syncW.Code != 200 {
		t.Fatalf("console/sync failed: %d %s", syncW.Code, syncW.Body.String())
	}

	// 7. Alice sees her console with needs_backup; Bob sees NO consoles.
	aliceConsoles := request(t, h, "GET", "/api/v1/consoles", nil, aliceCookie, aliceCSRF)
	if !bytes.Contains(aliceConsoles.Body.Bytes(), []byte(`"needs_backup"`)) {
		t.Fatalf("expected needs_backup for Alice, got %s", aliceConsoles.Body.String())
	}
	bobConsoles := request(t, h, "GET", "/api/v1/consoles", nil, bobCookie, bobCSRF)
	if bytes.Contains(bobConsoles.Body.Bytes(), []byte("PS4-TEST0001")) {
		t.Fatalf("Bob must not see Alice's console: %s", bobConsoles.Body.String())
	}

	// 8. Upload save backup via device token.
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	_ = mw.WriteField("title_id", "CUSA10000")
	_ = mw.WriteField("game_name", "DOOM")
	_ = mw.WriteField("save_hash", "hash_v1")
	_ = mw.WriteField("source_modified_at", "2026-12-31T10:00:00Z")
	fw, _ := mw.CreateFormFile("file", "doom-save.bin")
	_, _ = fw.Write([]byte("SAVE-DATA-PAYLOAD-123"))
	_ = mw.Close()
	upReq := httptest.NewRequest("POST", "/api/v1/saves/upload", &mp)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+pairedData.Token)
	upW := httptest.NewRecorder()
	h.ServeHTTP(upW, upReq)
	if upW.Code != 201 {
		t.Fatalf("saves/upload failed: %d %s", upW.Code, upW.Body.String())
	}
	var saved SaveBackupRecord
	_ = json.Unmarshal(upW.Body.Bytes(), &saved)

	// 9. Console now shows synced status for Alice.
	aliceConsoles2 := request(t, h, "GET", "/api/v1/consoles", nil, aliceCookie, aliceCSRF)
	if !bytes.Contains(aliceConsoles2.Body.Bytes(), []byte(`"synced"`)) {
		t.Fatalf("expected synced after backup upload, got %s", aliceConsoles2.Body.String())
	}

	// 10. Bob cannot download Alice's save backup (403); Alice can (200).
	bobDL := request(t, h, "GET", "/api/v1/saves/download?id="+saved.ID, nil, bobCookie, bobCSRF)
	if bobDL.Code != 403 {
		t.Fatalf("expected 403 for Bob downloading Alice's save, got %d", bobDL.Code)
	}
	aliceDL := request(t, h, "GET", "/api/v1/saves/download?id="+saved.ID, nil, aliceCookie, aliceCSRF)
	if aliceDL.Code != 200 || aliceDL.Body.String() != "SAVE-DATA-PAYLOAD-123" {
		t.Fatalf("unexpected Alice download: %d %q", aliceDL.Code, aliceDL.Body.String())
	}

	// 11. Admin login sees primary setup admin in /api/v1/users, can create/promote users, and cannot delete primary admin.
	adminCookie, adminCSRF := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
	}, nil, ""))
	usersList := request(t, h, "GET", "/api/v1/users", nil, adminCookie, adminCSRF)
	if usersList.Code != 200 || !bytes.Contains(usersList.Body.Bytes(), []byte(`"admin-setup"`)) || !bytes.Contains(usersList.Body.Bytes(), []byte(`"primary":true`)) {
		t.Fatalf("expected primary setup admin in /api/v1/users, got %d %s", usersList.Code, usersList.Body.String())
	}
	if delAdmin := request(t, h, "DELETE", "/api/v1/users?id=admin", nil, adminCookie, adminCSRF); delAdmin.Code != 403 {
		t.Fatalf("expected 403 deleting primary admin, got %d", delAdmin.Code)
	}
	createdW := request(t, h, "POST", "/api/v1/users", map[string]string{
		"name": "Carol", "email": "carol@example.com", "password": "carol-password-123", "role": "user",
	}, adminCookie, adminCSRF)
	if createdW.Code != 201 {
		t.Fatalf("admin create user failed: %d %s", createdW.Code, createdW.Body.String())
	}
	var carol struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createdW.Body.Bytes(), &carol)
	promW := request(t, h, "PUT", "/api/v1/users", map[string]string{"id": carol.ID, "role": "admin"}, adminCookie, adminCSRF)
	if promW.Code != 200 || !bytes.Contains(promW.Body.Bytes(), []byte(`"role":"admin"`)) {
		t.Fatalf("promote user failed: %d %s", promW.Code, promW.Body.String())
	}

	// 12. Regular user (Bob) cannot open /admin (redirected to /consoles), and /api/v1/auth/session exposes expires_at.
	bobAdminPage := request(t, h, "GET", "/admin", nil, bobCookie, "")
	if bobAdminPage.Code != 303 || bobAdminPage.Header().Get("Location") != "/consoles" {
		t.Fatalf("expected 303 -> /consoles for regular user on /admin, got %d %q", bobAdminPage.Code, bobAdminPage.Header().Get("Location"))
	}
	sessRes := request(t, h, "GET", "/api/v1/auth/session", nil, bobCookie, "")
	if sessRes.Code != 200 || !bytes.Contains(sessRes.Body.Bytes(), []byte(`"expires_at"`)) {
		t.Fatalf("expected expires_at in auth/session, got %d %s", sessRes.Code, sessRes.Body.String())
	}
}

func registerTestUser(t *testing.T, h http.Handler, email, name, password string) (*http.Cookie, string) {
	t.Helper()
	w := request(t, h, "POST", "/api/v1/auth/register", map[string]string{
		"email": email, "name": name, "password": password,
	}, nil, "")
	if w.Code != 201 {
		t.Fatalf("register %s failed: %d %s", email, w.Code, w.Body.String())
	}
	var res struct {
		CSRF string `json:"csrf"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	return w.Result().Cookies()[0], res.CSRF
}

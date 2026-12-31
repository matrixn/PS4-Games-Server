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
	aliceCookie, aliceCSRF := registerTestUser(t, a, h, "alice@example.com", "Alice", "alice-password-123")
	bobCookie, bobCSRF := registerTestUser(t, a, h, "bob@example.com", "Bob", "bob-password-123")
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
	adminCapID, adminCapAns := testCaptcha(t, a)
	adminCookie, adminCSRF := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": adminCapID, "captcha_answer": adminCapAns,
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

func testCaptcha(t *testing.T, a *App) (string, string) {
	t.Helper()
	h := a.Handler(false)
	w := request(t, h, "GET", "/api/v1/auth/captcha", nil, nil, "")
	if w.Code != 200 {
		t.Fatalf("captcha issue failed: %d %s", w.Code, w.Body.String())
	}
	var res struct {
		ID       string `json:"id"`
		ImageURL string `json:"image_url"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.ID == "" {
		t.Fatalf("invalid captcha response: %s", w.Body.String())
	}
	imgW := request(t, h, "GET", res.ImageURL, nil, nil, "")
	if imgW.Code != 200 || imgW.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(imgW.Body.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("expected valid PNG captcha image, got %d %q", imgW.Code, imgW.Header().Get("Content-Type"))
	}
	a.mu.Lock()
	ans := a.captchas[res.ID].Answer
	a.mu.Unlock()
	if ans == "" {
		t.Fatal("missing captcha answer in store")
	}
	return res.ID, ans
}

func registerTestUser(t *testing.T, a *App, h http.Handler, email, name, password string) (*http.Cookie, string) {
	t.Helper()
	cid, cans := testCaptcha(t, a)
	w := request(t, h, "POST", "/api/v1/auth/register", map[string]string{
		"email": email, "name": name, "password": password,
		"captcha_id": cid, "captcha_answer": cans,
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

func TestCaptchaRejectedWhenWrongOrReplayed(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:8080"
	c.Configured = true
	c.Admin.Username = "admin"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)
	cid, cans := testCaptcha(t, a)
	// Wrong answer consumes single-use challenge.
	if w := request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": "999",
	}, nil, ""); w.Code != 400 {
		t.Fatalf("expected 400 on wrong captcha, got %d", w.Code)
	}
	// Replay of the same challenge with the real answer must still fail.
	if w := request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""); w.Code != 400 {
		t.Fatalf("expected 400 on replayed captcha, got %d", w.Code)
	}
}

func TestEmailActivationGracePeriodAndRecovery(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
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

	// 1. Register user -> unverified with 7-day grace deadline.
	uc, _ := registerTestUser(t, a, h, "grace@example.com", "Grace User", "grace-password-123")
	sessW := request(t, h, "GET", "/api/v1/auth/session", nil, uc, "")
	if !bytes.Contains(sessW.Body.Bytes(), []byte(`"email_verified":false`)) {
		t.Fatalf("expected email_verified:false during grace period, got %s", sessW.Body.String())
	}

	// 2. Recovery reports 404 clearly for non-existent email (with valid captcha).
	c1, a1 := testCaptcha(t, a)
	miss := request(t, h, "POST", "/api/v1/auth/recovery/request", map[string]string{
		"email": "nobody@example.com", "captcha_id": c1, "captcha_answer": a1,
	}, nil, "")
	if miss.Code != 404 || !bytes.Contains(miss.Body.Bytes(), []byte("No account found")) {
		t.Fatalf("expected clear 404 for unknown email, got %d %s", miss.Code, miss.Body.String())
	}

	// 3. Expire grace period -> manual login is blocked (403).
	a.mu.Lock()
	st := a.loadUsersStore()
	st.Users[0].GraceDeadline = "2020-01-01T00:00:00Z"
	_ = a.saveUsersStore(st)
	a.mu.Unlock()
	c2, a2 := testCaptcha(t, a)
	blocked := request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "grace@example.com", "password": "grace-password-123",
		"captcha_id": c2, "captcha_answer": a2,
	}, nil, "")
	if blocked.Code != 403 {
		t.Fatalf("expected 403 after 7-day grace expiry, got %d %s", blocked.Code, blocked.Body.String())
	}

	// 4. Recovery request succeeds for existing email, issues new code, and confirm reactivates account!
	c3, a3 := testCaptcha(t, a)
	reqOK := request(t, h, "POST", "/api/v1/auth/recovery/request", map[string]string{
		"email": "grace@example.com", "captcha_id": c3, "captcha_answer": a3,
	}, nil, "")
	if reqOK.Code != 200 || !bytes.Contains(reqOK.Body.Bytes(), []byte(`"exists":true`)) {
		t.Fatalf("expected exists:true recovery response, got %d %s", reqOK.Code, reqOK.Body.String())
	}
	a.mu.Lock()
	newCode := a.loadUsersStore().Users[0].VerifyCode
	a.mu.Unlock()
	conf := request(t, h, "POST", "/api/v1/auth/recovery/confirm", map[string]string{
		"email": "grace@example.com", "code": newCode,
	}, nil, "")
	if conf.Code != 200 {
		t.Fatalf("recovery confirm failed: %d %s", conf.Code, conf.Body.String())
	}
	c4, a4 := testCaptcha(t, a)
	afterLogin := request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "grace@example.com", "password": "grace-password-123",
		"captcha_id": c4, "captcha_answer": a4,
	}, nil, "")
	if afterLogin.Code != 200 || !bytes.Contains(afterLogin.Body.Bytes(), []byte(`"email_verified":true`)) {
		t.Fatalf("expected verified login after recovery, got %d %s", afterLogin.Code, afterLogin.Body.String())
	}
	// Verify session cookie uses SameSite=Lax so Google OAuth2 redirects stay logged in.
	if setCookie := afterLogin.Header().Get("Set-Cookie"); !bytes.Contains([]byte(setCookie), []byte("SameSite=Lax")) {
		t.Fatalf("expected SameSite=Lax on ps4_session cookie, got %q", setCookie)
	}
}

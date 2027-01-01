// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"strings"
	"testing"
	"time"
)

func TestClientReleaseHelpersAndGuideEndpoints(t *testing.T) {
	// Filename & URL guards
	if safePKGName("../evil.pkg") != "evil.pkg" || safePKGName("bad.exe") != "" || safePKGName("") != "" {
		t.Fatal("safePKGName validation mismatch")
	}
	if !allowedGitHubURL("https://github.com/matrixn/PS4-Games-Installer/releases/download/r50.48/app.pkg") ||
		!allowedGitHubURL("https://objects.githubusercontent.com/pkg/app.pkg") ||
		allowedGitHubURL("http://github.com/a/b.pkg") ||
		allowedGitHubURL("https://evil.example/a.pkg") {
		t.Fatal("allowedGitHubURL validation mismatch")
	}
	// Language mapping
	for cc, want := range map[string]string{"RO": "ro", "MD": "ro", "ES": "es", "MX": "es", "FR": "fr", "BE": "fr", "DE": "de", "AT": "de", "IT": "it", "US": "en", "JP": "en"} {
		if got := countryToGuideLang(cc); got != want {
			t.Fatalf("countryToGuideLang(%q)=%q, want %q", cc, got, want)
		}
	}
	if acceptHeaderGuideLang("ro-RO,ro;q=0.9,en;q=0.8") != "ro" || acceptHeaderGuideLang("es-ES,es;q=0.9") != "es" || acceptHeaderGuideLang("ja-JP") != "en" {
		t.Fatal("acceptHeaderGuideLang mismatch")
	}

	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "https://playarr.example.com"
	c.Configured = true
	c.Admin.Username = "admin"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	c.Users.Enabled = true
	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	// Public guide page, script, and all 5 step images must load without auth.
	for _, p := range []string{"/guide", "/guide.js", "/guide/step1-server.jpg", "/guide/step2-admin.jpg", "/guide/step3-usb.jpg", "/guide/step4-goldhen.jpg", "/guide/step5-connect.jpg"} {
		w := request(t, h, "GET", p, nil, nil, "")
		if w.Code != 200 {
			t.Fatalf("GET %s failed: %d", p, w.Code)
		}
		if strings.HasSuffix(p, ".jpg") && !strings.HasPrefix(w.Header().Get("Content-Type"), "image/jpeg") {
			t.Fatalf("unexpected content-type for %s: %q", p, w.Header().Get("Content-Type"))
		}
	}

	// Language detection via CF-IPCountry & Accept-Language
	reqCF := httptest.NewRequest("GET", "/api/v1/guide/lang", nil)
	reqCF.Header.Set("CF-IPCountry", "RO")
	wCF := httptest.NewRecorder()
	h.ServeHTTP(wCF, reqCF)
	if wCF.Code != 200 || !bytes.Contains(wCF.Body.Bytes(), []byte(`"lang":"ro"`)) {
		t.Fatalf("CF-IPCountry lang detection failed: %d %s", wCF.Code, wCF.Body.String())
	}
	reqAL := httptest.NewRequest("GET", "/api/v1/guide/lang", nil)
	reqAL.Header.Set("Accept-Language", "it-IT,it;q=0.9")
	wAL := httptest.NewRecorder()
	h.ServeHTTP(wAL, reqAL)
	if wAL.Code != 200 || !bytes.Contains(wAL.Body.Bytes(), []byte(`"lang":"it"`)) {
		t.Fatalf("Accept-Language lang detection failed: %d %s", wAL.Code, wAL.Body.String())
	}

	// Seed a mirrored clean + branded PKG file & state to verify release status + direct downloads
	dir := a.clientReleaseDir(c)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	samplePKG := []byte("FAKEPKG-CONTENT-FOR-TEST")
	sampleBranded := []byte("FAKEBRANDED-CONTENT-FOR-TEST")
	sampleSelf := []byte("FAKESELF-CONTENT-FOR-TEST")
	sampleSha := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if err := os.WriteFile(filepath.Join(dir, "PS4Game_installer-r50.48.pkg"), samplePKG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PS4Game_installer-r50.48_branded.pkg"), sampleBranded, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Playarr.self"), sampleSelf, 0o644); err != nil {
		t.Fatal(err)
	}
	if parseShaToken(sampleSha+"  Playarr.self\n") != sampleSha || parseShaToken("short") != "" {
		t.Fatal("parseShaToken mismatch")
	}
	if !isBrandedPKG("PS4Game_installer-r50.48_branded.pkg") || isBrandedPKG("PS4Game_installer-r50.48.pkg") {
		t.Fatal("isBrandedPKG mismatch")
	}
	if err := a.saveClientReleaseState(c, clientReleaseState{
		Repo: clientGitHubRepo, Tag: "r50.48", AssetName: "PS4Game_installer-r50.48.pkg",
		AssetSize: int64(len(samplePKG)), LocalFile: "PS4Game_installer-r50.48.pkg",
		LocalSize: int64(len(samplePKG)), BrandedAssetName: "PS4Game_installer-r50.48_branded.pkg",
		BrandedAssetSize: int64(len(sampleBranded)), BrandedLocalFile: "PS4Game_installer-r50.48_branded.pkg",
		BrandedLocalSize: int64(len(sampleBranded)), SelfAssetName: "Playarr.self",
		SelfLocalFile: "Playarr.self", SelfLocalSize: int64(len(sampleSelf)), SelfSHA256: sampleSha,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	rw := request(t, h, "GET", "/api/v1/client/release", nil, nil, "")
	if rw.Code != 200 {
		t.Fatalf("GET /api/v1/client/release failed: %d", rw.Code)
	}
	var rel map[string]any
	_ = json.Unmarshal(rw.Body.Bytes(), &rel)
	if rel["tag"] != "r50.48" || rel["local_ready"] != true || rel["local_download_url"] != "/downloads/playarr-client.pkg" ||
		rel["bgft_download_url"] != "https://playarr.example.com/downloads/playarr-client.pkg" ||
		rel["branded_local_ready"] != true || rel["branded_download_url"] != "/downloads/playarr-client-branded.pkg" ||
		rel["self_local_ready"] != true || rel["self_download_url"] != "/downloads/Playarr.self" || rel["self_sha256"] != sampleSha ||
		rel["server_url"] != "https://playarr.example.com" {
		t.Fatalf("unexpected release JSON: %+v", rel)
	}

	dw := request(t, h, "GET", "/downloads/playarr-client.pkg", nil, nil, "")
	if dw.Code != 200 || !bytes.Equal(dw.Body.Bytes(), samplePKG) {
		t.Fatalf("download mismatch: %d %q", dw.Code, dw.Body.String())
	}
	if !strings.Contains(dw.Header().Get("Content-Disposition"), "PS4Game_installer-r50.48.pkg") {
		t.Fatalf("missing attachment filename header: %q", dw.Header().Get("Content-Disposition"))
	}
	bw := request(t, h, "GET", "/downloads/playarr-client-branded.pkg", nil, nil, "")
	if bw.Code != 200 || !bytes.Equal(bw.Body.Bytes(), sampleBranded) {
		t.Fatalf("branded download mismatch: %d %q", bw.Code, bw.Body.String())
	}
	sw := request(t, h, "GET", "/downloads/Playarr.self", nil, nil, "")
	if sw.Code != 200 || !bytes.Equal(sw.Body.Bytes(), sampleSelf) {
		t.Fatalf("self download mismatch: %d %q", sw.Code, sw.Body.String())
	}
	cw := request(t, h, "GET", "/downloads/Playarr.self.sha256", nil, nil, "")
	if cw.Code != 200 || !strings.HasPrefix(cw.Body.String(), sampleSha) {
		t.Fatalf("self sha256 mismatch: %d %q", cw.Code, cw.Body.String())
	}
	// Verify HTTP download-only handler also serves client PKG and Playarr.self routes.
	dh := a.Handler(true)
	if dhw := request(t, dh, "GET", "/downloads/playarr-client.pkg", nil, nil, ""); dhw.Code != 200 {
		t.Fatalf("downloadOnly handler failed for client PKG: %d", dhw.Code)
	}
	if dhs := request(t, dh, "GET", "/downloads/Playarr.self", nil, nil, ""); dhs.Code != 200 {
		t.Fatalf("downloadOnly handler failed for Playarr.self: %d", dhs.Code)
	}

	// Verify sync tasks appear in /api/v1/tasks for admin
	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))
	tw := request(t, h, "GET", "/api/v1/tasks", nil, cookie, csrf)
	if tw.Code != 200 || !bytes.Contains(tw.Body.Bytes(), []byte("sync-client-pkg")) {
		t.Fatalf("expected sync-client-pkg task in /api/v1/tasks, got %d %s", tw.Code, tw.Body.String())
	}
}

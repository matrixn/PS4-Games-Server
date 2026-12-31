// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"encoding/json"
	"ps4server/internal/config"
	"strings"
	"testing"
)

func TestEmailConfigRedactionAndMIME(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash
	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	_ = a.saveEmailConfig(EmailConfig{
		Enabled: true, Mode: "gmail_oauth", SenderName: "Playarr Server", SenderEmail: "bot@gmail.com",
		AdminRecipients: "admin@example.com", GmailRefreshToken: "secret-refresh-token",
		SMTPPassword: "secret-smtp-password", NotifySaveBackup: true,
	})
	h := a.Handler(false)
	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))
	w := request(t, h, "GET", "/api/v1/email", nil, cookie, csrf)
	if w.Code != 200 {
		t.Fatalf("GET /api/v1/email failed: %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "secret-refresh-token") || strings.Contains(w.Body.String(), "secret-smtp-password") {
		t.Fatalf("email secrets leaked in response: %s", w.Body.String())
	}
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["gmail_connected"] != true || got["smtp_password_set"] != true || got["sender_name"] != "Playarr Server" {
		t.Fatalf("unexpected email flags: %+v", got)
	}
	// Verify all HTML templates render cleanly via /api/v1/email/preview.
	for _, tpl := range []string{"new_user", "console_paired", "daily_digest", "weekly_digest", "error_alert"} {
		pw := request(t, h, "GET", "/api/v1/email/preview?template="+tpl, nil, cookie, csrf)
		if pw.Code != 200 || !bytes.Contains(pw.Body.Bytes(), []byte("Playarr")) {
			t.Fatalf("preview %s failed: %d %s", tpl, pw.Code, pw.Body.String())
		}
	}
	// Verify custom From display name encoding + multipart HTML.
	fromHdr := formatFromHeader("Playarr Server", "bot@gmail.com")
	if !strings.HasPrefix(fromHdr, "=?UTF-8?B?") || !strings.HasSuffix(fromHdr, " <bot@gmail.com>") {
		t.Fatalf("unexpected From header: %q", fromHdr)
	}
	raw := buildMIMEMessage(fromHdr, "to@example.com", "Playarr Alertă", "Salut!", "<b>Salut!</b>")
	if !bytes.Contains(raw, []byte("multipart/alternative")) || !bytes.Contains(raw, []byte("text/html")) {
		t.Fatalf("expected multipart HTML MIME message, got: %s", string(raw))
	}
	// Verify client error report endpoint accepts reports cleanly when users disabled.
	cw := request(t, h, "POST", "/api/v1/client/error", map[string]string{
		"device_id": "PS4-ABCD1234", "title": "Download error", "message": "HTTP 502",
	}, nil, "")
	if cw.Code != 200 {
		t.Fatalf("client/error failed: %d %s", cw.Code, cw.Body.String())
	}
	disc := request(t, h, "POST", "/api/v1/email/google/disconnect", map[string]any{}, cookie, csrf)
	if disc.Code != 200 {
		t.Fatalf("disconnect failed: %d", disc.Code)
	}
	if ec := a.loadEmailConfig(); ec.GmailRefreshToken != "" {
		t.Fatal("expected refresh token cleared after disconnect")
	}
}

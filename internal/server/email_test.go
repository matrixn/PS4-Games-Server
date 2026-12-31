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
		Enabled: true, Mode: "gmail_oauth", SenderEmail: "bot@gmail.com",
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
	if got["gmail_connected"] != true || got["smtp_password_set"] != true {
		t.Fatalf("expected connected flags true, got %+v", got)
	}
	disc := request(t, h, "POST", "/api/v1/email/google/disconnect", map[string]any{}, cookie, csrf)
	if disc.Code != 200 {
		t.Fatalf("disconnect failed: %d", disc.Code)
	}
	if ec := a.loadEmailConfig(); ec.GmailRefreshToken != "" {
		t.Fatal("expected refresh token cleared after disconnect")
	}
	raw := buildMIMEMessage("from@gmail.com", "to@example.com", "Playarr Alertă", "Salut!")
	if !bytes.Contains(raw, []byte("Subject: =?UTF-8?B?")) || !bytes.Contains(raw, []byte("Salut!")) {
		t.Fatalf("unexpected MIME output: %s", string(raw))
	}
}

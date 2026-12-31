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

func TestEmailRecipientSeparationAndAdminEmail(t *testing.T) {
	c := config.Defaults()
	c.Admin.Email = "Owner@Example.com"
	ec := EmailConfig{AdminRecipients: "owner@example.com, extra@example.com, invalid"}
	got := effectiveAdminRecipientsFrom(c, ec)
	if got != "Owner@Example.com, extra@example.com" {
		t.Fatalf("unexpected effectiveAdminRecipientsFrom: %q", got)
	}
	if !emailInList("EXTRA@example.com", got) || emailInList("user@example.com", got) {
		t.Fatalf("emailInList failed for %q", got)
	}
	// Fallback to admin_recipients when admin.email is empty
	c.Admin.Email = ""
	if got2 := effectiveAdminRecipientsFrom(c, EmailConfig{AdminRecipients: "alerts@example.com"}); got2 != "alerts@example.com" {
		t.Fatalf("unexpected fallback recipients: %q", got2)
	}
	// Reject invalid admin.email
	bad := config.Defaults()
	bad.Admin.Email = "not-an-email"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error for invalid admin.email")
	}
	bad.Admin.Email = "a@b.com,c@d.com"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error for comma-separated admin.email")
	}
	// Verify activation template is user-facing only (no admin stats)
	aSubj, aTxt, aHTML := renderActivationEmail("Alex", "alex@example.com", "WXYZ-1234", "https://playarr.example/verify?token=tok", "https://playarr.example/recovery", 7)
	if aSubj != "Welcome to Playarr — Activate your account" {
		t.Fatalf("unexpected activation subject: %q", aSubj)
	}
	for _, want := range []string{"WXYZ-1234", "https://playarr.example/verify?token=tok", "https://playarr.example/recovery"} {
		if !strings.Contains(aHTML, want) || !strings.Contains(aTxt, want) {
			t.Fatalf("activation email missing %q", want)
		}
	}
	for _, forbid := range []string{"New User Registered", "Total Users", "TOTAL USERS"} {
		if strings.Contains(aHTML, forbid) || strings.Contains(aTxt, forbid) {
			t.Fatalf("activation email leaked admin text %q", forbid)
		}
	}
	// Verify admin new-user template is strictly admin-oriented
	nSubj, _, nHTML := renderNewUserEmail("Alex", "alex@example.com", "Google", 2)
	if !strings.Contains(nSubj, "New User Registered") || !strings.Contains(nHTML, "Total Users") {
		t.Fatalf("unexpected new user admin email: subj=%q", nSubj)
	}
	// Verify user console-linked template excludes Server Total
	cuSubj, cuTxt, cuHTML := renderConsolePairedUserEmail("Bedroom PS4", "PS4-12345678", "Alex", 1)
	if !strings.Contains(cuSubj, "Console Linked") || !strings.Contains(cuHTML, "Bedroom PS4") || !strings.Contains(cuTxt, "PS4-12345678") {
		t.Fatalf("unexpected console user email: %q", cuSubj)
	}
	if strings.Contains(cuHTML, "Server Total") || strings.Contains(cuTxt, "Total consoles") {
		t.Fatal("user console-linked email leaked server-wide console count")
	}
	// Verify primary admin shows admin.email in GET /api/v1/users
	srvCfg := config.Defaults()
	srvCfg.DataDir = t.TempDir()
	srvCfg.PublicURL = "http://nas:3000"
	srvCfg.Configured = true
	srvCfg.Admin.Username = "rootadmin"
	srvCfg.Admin.Email = "root@playarr.local"
	hash, _ := config.Hash("admin-test-password-123")
	srvCfg.Admin.Hash = hash
	a, err := New(t.Context(), t.TempDir()+"/config.json", srvCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)
	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "rootadmin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))
	uw := request(t, h, "GET", "/api/v1/users", nil, cookie, csrf)
	if uw.Code != 200 {
		t.Fatalf("GET /api/v1/users failed: %d", uw.Code)
	}
	var users []map[string]any
	if err := json.Unmarshal(uw.Body.Bytes(), &users); err != nil || len(users) == 0 {
		t.Fatalf("bad users response: %s", uw.Body.String())
	}
	if users[0]["id"] != "admin" || users[0]["email"] != "root@playarr.local" {
		t.Fatalf("expected primary admin email root@playarr.local, got %+v", users[0])
	}
}

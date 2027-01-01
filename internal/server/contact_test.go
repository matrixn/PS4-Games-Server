// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"ps4server/internal/config"
	"testing"
)

func TestContactPageAndValidation(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.PublicURL = "http://nas:3000"
	c.Configured = true
	c.Admin.Username = "admin"
	c.Admin.Email = "admin@example.com"
	hash, _ := config.Hash("admin-test-password-123")
	c.Admin.Hash = hash

	a, err := New(t.Context(), t.TempDir()+"/config.json", c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler(false)

	// /contact and /i18n.js serve publicly.
	if w := request(t, h, "GET", "/contact", nil, nil, ""); w.Code != 200 {
		t.Fatalf("expected 200 for /contact, got %d", w.Code)
	}
	if w := request(t, h, "GET", "/i18n.js", nil, nil, ""); w.Code != 200 {
		t.Fatalf("expected 200 for /i18n.js, got %d", w.Code)
	}

	// Invalid captcha rejected.
	if w := request(t, h, "POST", "/api/v1/contact", map[string]string{
		"message": "Hello Playarr team, great project!", "captcha_id": "bad", "captcha_answer": "999",
	}, nil, ""); w.Code != 400 {
		t.Fatalf("expected 400 for invalid captcha, got %d", w.Code)
	}

	// Short message rejected even with valid captcha.
	cid, cans := testCaptcha(t, a)
	if w := request(t, h, "POST", "/api/v1/contact", map[string]string{
		"message": "hi", "captcha_id": cid, "captcha_answer": cans,
	}, nil, ""); w.Code != 400 {
		t.Fatalf("expected 400 for short message, got %d", w.Code)
	}

	// When email is not configured, returns friendly 503 pointing to GitHub.
	cid2, cans2 := testCaptcha(t, a)
	if w := request(t, h, "POST", "/api/v1/contact", map[string]string{
		"name": "Alex", "email": "alex@example.com", "category": "suggestion",
		"message": "Would love a dark mode toggle for mobile too!", "captcha_id": cid2, "captcha_answer": cans2,
	}, nil, ""); w.Code != 503 {
		t.Fatalf("expected 503 when email disabled, got %d %s", w.Code, w.Body.String())
	}
}

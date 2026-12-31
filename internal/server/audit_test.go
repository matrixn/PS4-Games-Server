// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"ps4server/internal/scanner"
	"testing"
)

func TestLibraryAuditDetectionAndRBAC(t *testing.T) {
	dir := t.TempDir()
	validPKG := filepath.Join(dir, "valid.pkg")
	updNewPKG := filepath.Join(dir, "upd-new.pkg")
	badPKG := filepath.Join(dir, "bad.pkg")
	_ = os.WriteFile(validPKG, append([]byte{0x7f, 'C', 'N', 'T'}, make([]byte, 96)...), 0o644)
	_ = os.WriteFile(updNewPKG, append([]byte{0x7f, 'C', 'N', 'T'}, make([]byte, 71)...), 0o644)
	_ = os.WriteFile(badPKG, []byte("NOT-A-VALID-PKG-HEADER"), 0o644)

	entries := []scanner.Cached{
		{Mapping: "games", Root: dir, Relative: "valid.pkg", Size: 100, Category: "games", Package: ps4.Package{TitleID: "CUSA11111", Title: "Game A", Category: "gd", Version: "01.00"}},
		// Duplicate base game
		{Mapping: "games", Root: dir, Relative: "valid.pkg", Size: 100, Category: "games", Package: ps4.Package{TitleID: "CUSA11111", Title: "Game A copy", Category: "gd", Version: "01.00"}},
		// Superseded updates for CUSA11111
		{Mapping: "games", Root: dir, Relative: "upd-old.pkg", Size: 50, Category: "updates", Package: ps4.Package{TitleID: "CUSA11111", Title: "Game A", Category: "gp", Version: "01.02"}},
		{Mapping: "games", Root: dir, Relative: "upd-new.pkg", Size: 75, Category: "updates", Package: ps4.Package{TitleID: "CUSA11111", Title: "Game A", Category: "gp", Version: "01.10"}},
		// Orphan DLC without base game
		{Mapping: "games", Root: dir, Relative: "bad.pkg", Size: 22, Category: "DLC", Package: ps4.Package{TitleID: "CUSA99999", ContentID: "EP0001-CUSA99999_00-DLC001", Title: "Orphan DLC", Category: "ac", Version: "01.00"}},
	}

	res := buildLibraryAuditFromEntries(t.TempDir(), entries, true)
	sum := res["summary"].(map[string]any)
	if sum["duplicate_groups"] != 1 {
		t.Fatalf("expected 1 duplicate group, got %v", sum["duplicate_groups"])
	}
	if sum["superseded_updates"] != 1 {
		t.Fatalf("expected 1 superseded update group, got %v", sum["superseded_updates"])
	}
	if sum["orphan_count"] != 1 {
		t.Fatalf("expected 1 orphan, got %v", sum["orphan_count"])
	}
	// upd-old.pkg missing + bad.pkg invalid header = 2 issues
	if sum["corrupt_count"] != 2 {
		t.Fatalf("expected 2 integrity issues (1 missing, 1 invalid_header), got %v: %+v", sum["corrupt_count"], res["integrity_issues"])
	}
	if sum["reclaimable_bytes"] != int64(150) {
		t.Fatalf("expected 150 reclaimable bytes (100 dup + 50 old update), got %v", sum["reclaimable_bytes"])
	}

	// Verify /api/v1/audit is admin-only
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

	uc, _ := registerTestUser(t, a, h, "player@example.com", "Player", "player-password-123")
	fw := request(t, h, "GET", "/api/v1/audit", nil, uc, "")
	if fw.Code != 403 {
		t.Fatalf("expected 403 for non-admin on /api/v1/audit, got %d", fw.Code)
	}

	cid, cans := testCaptcha(t, a)
	cookie, csrf := authInfo(t, request(t, h, "POST", "/api/v1/auth/login", map[string]string{
		"username": "admin", "password": "admin-test-password-123",
		"captcha_id": cid, "captcha_answer": cans,
	}, nil, ""))
	aw := request(t, h, "GET", "/api/v1/audit?verify=1", nil, cookie, csrf)
	if aw.Code != 200 {
		t.Fatalf("expected 200 for admin on /api/v1/audit, got %d %s", aw.Code, aw.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(aw.Body.Bytes(), &got); err != nil {
		t.Fatalf("bad audit json: %v", err)
	}
	if _, ok := got["disk_usage"]; !ok {
		t.Fatal("missing disk_usage in audit response")
	}
}

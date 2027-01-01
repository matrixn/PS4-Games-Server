// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"sort"
	"strings"
	"time"
)

const inviteAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// InviteCode represents a shareable registration invite code.
type InviteCode struct {
	Code      string   `json:"code"`
	Note      string   `json:"note,omitempty"`
	CreatedAt string   `json:"created_at"`
	CreatedBy string   `json:"created_by,omitempty"`
	ExpiresAt string   `json:"expires_at,omitempty"`
	MaxUses   int      `json:"max_uses"`
	UsedCount int      `json:"used_count"`
	UsedBy    []string `json:"used_by,omitempty"`
}

func (a *App) invitesFilePath() string {
	return filepath.Join(a.initial.DataDir, "invites.json")
}

func (a *App) loadInvitesLocked() {
	if a.invitesLoaded {
		return
	}
	a.invitesLoaded = true
	a.invites = []InviteCode{}
	b, err := os.ReadFile(a.invitesFilePath())
	if err != nil {
		return
	}
	var list []InviteCode
	if json.Unmarshal(b, &list) == nil {
		a.invites = list
	}
}

func (a *App) saveInvitesLocked() error {
	return storage.JSON(a.invitesFilePath(), a.invites)
}

func generateInviteCode() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	var b strings.Builder
	b.WriteString("PLYR-")
	for i := 0; i < 8; i++ {
		if i == 4 {
			b.WriteByte('-')
		}
		b.WriteByte(inviteAlphabet[int(buf[i])%len(inviteAlphabet)])
	}
	return b.String()
}

// validateAndConsumeInvite checks and consumes an optional share code during registration.
func (a *App) validateAndConsumeInvite(rawCode, email string) (bool, string) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" {
		return true, ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadInvitesLocked()
	now := time.Now().UTC()
	for i := range a.invites {
		if !strings.EqualFold(a.invites[i].Code, code) {
			continue
		}
		inv := &a.invites[i]
		if inv.ExpiresAt != "" {
			if exp, err := time.Parse(time.RFC3339, inv.ExpiresAt); err == nil && now.After(exp) {
				return false, "invite code has expired"
			}
		}
		if inv.MaxUses > 0 && inv.UsedCount >= inv.MaxUses {
			return false, "invite code has already reached its usage limit"
		}
		inv.UsedCount++
		if email != "" {
			inv.UsedBy = append(inv.UsedBy, email)
		}
		_ = a.saveInvitesLocked()
		return true, ""
	}
	return false, "invalid invite code"
}

func (a *App) invitesAPI(w http.ResponseWriter, r *http.Request, s session) {
	switch r.Method {
	case "GET":
		a.mu.Lock()
		a.loadInvitesLocked()
		out := make([]InviteCode, len(a.invites))
		copy(out, a.invites)
		a.mu.Unlock()
		sort.Slice(out, func(i, j int) bool {
			return out[i].CreatedAt > out[j].CreatedAt
		})
		jsonOut(w, 200, out)
		return
	case "POST":
		var b struct {
			Note     string `json:"note"`
			TTLHours int    `json:"ttl_hours"`
			MaxUses  int    `json:"max_uses"`
		}
		_ = decode(w, r, &b)
		ttl := b.TTLHours
		if ttl <= 0 {
			ttl = 24
		}
		if ttl > 24*30 {
			ttl = 24 * 30
		}
		maxUses := b.MaxUses
		if maxUses <= 0 {
			maxUses = 1
		}
		if maxUses > 100 {
			maxUses = 100
		}
		now := time.Now().UTC()
		createdBy := s.Email
		if createdBy == "" {
			createdBy = s.Name
		}
		if createdBy == "" {
			createdBy = "admin"
		}
		inv := InviteCode{
			Code:      generateInviteCode(),
			Note:      strings.TrimSpace(b.Note),
			CreatedAt: now.Format(time.RFC3339),
			CreatedBy: createdBy,
			ExpiresAt: now.Add(time.Duration(ttl) * time.Hour).Format(time.RFC3339),
			MaxUses:   maxUses,
		}
		a.mu.Lock()
		a.loadInvitesLocked()
		a.invites = append([]InviteCode{inv}, a.invites...)
		err := a.saveInvitesLocked()
		a.mu.Unlock()
		if err != nil {
			fail(w, 500, "failed to save invite code")
			return
		}
		jsonOut(w, 201, inv)
		return
	case "DELETE":
		code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
		if code == "" {
			fail(w, 400, "code required")
			return
		}
		a.mu.Lock()
		a.loadInvitesLocked()
		kept := a.invites[:0]
		for _, inv := range a.invites {
			if !strings.EqualFold(inv.Code, code) {
				kept = append(kept, inv)
			}
		}
		a.invites = kept
		_ = a.saveInvitesLocked()
		a.mu.Unlock()
		jsonOut(w, 200, map[string]bool{"ok": true})
		return
	default:
		fail(w, 405, "GET, POST, or DELETE required")
		return
	}
}

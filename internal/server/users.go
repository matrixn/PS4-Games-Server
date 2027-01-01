// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	maxSaveUploadBytes = 256 << 20 // 256 MB cap per save backup archive
	pairingCodeTTL     = 15 * time.Minute
	pairingAlphabet    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	rePairingCode = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)
	reSafeTitleID = regexp.MustCompile(`^[A-Z0-9]{4}[0-9]{5}$`)
)

type UserRecord struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	Picture       string `json:"picture,omitempty"`
	Role          string `json:"role"`     // "admin" | "user"
	Provider      string `json:"provider"` // "google" | "local"
	GoogleSub     string `json:"google_sub,omitempty"`
	PasswordHash  string `json:"password_hash,omitempty"`
	CreatedAt     string `json:"created_at"`
	EmailVerified bool   `json:"email_verified"`
	VerifyToken   string `json:"verify_token,omitempty"`
	VerifyCode    string `json:"verify_code,omitempty"`
	VerifyExpires string `json:"verify_expires,omitempty"`
	GraceDeadline string `json:"grace_deadline,omitempty"`
}

type InstalledGameRecord struct {
	TitleID       string `json:"title_id"`
	Name          string `json:"name"`
	Version       string `json:"version,omitempty"`
	Size          int64  `json:"size,omitempty"`
	SaveHash      string `json:"save_hash,omitempty"`
	SaveSize      int64  `json:"save_size,omitempty"`
	SaveFiles     int    `json:"save_files,omitempty"`
	SaveUpdatedAt string `json:"save_updated_at,omitempty"`
}

type DeviceRecord struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	UserID     string                `json:"user_id"`
	TokenHash  string                `json:"token_hash,omitempty"`
	Firmware   string                `json:"firmware,omitempty"`
	AppVersion string                `json:"app_version,omitempty"`
	LastSeen   string                `json:"last_seen"`
	Installed  []InstalledGameRecord `json:"installed"`
}

type PairingCodeRecord struct {
	Code       string `json:"code"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	ExpiresAt  string `json:"expires_at"`
	ClaimedBy  string `json:"claimed_by,omitempty"`
	UserEmail  string `json:"user_email,omitempty"`
	UserName   string `json:"user_name,omitempty"`
	Token      string `json:"token,omitempty"`
}

type SaveBackupRecord struct {
	ID               string `json:"id"`
	UserID           string `json:"user_id"`
	DeviceID         string `json:"device_id,omitempty"`
	TitleID          string `json:"title_id"`
	GameName         string `json:"game_name,omitempty"`
	SaveHash         string `json:"save_hash"`
	Size             int64  `json:"size"`
	FileName         string `json:"file_name"`
	SourceModifiedAt string `json:"source_modified_at,omitempty"`
	UploadedAt       string `json:"uploaded_at"`
	StorageRel       string `json:"storage_rel,omitempty"`
}

type usersStore struct {
	Users        []UserRecord        `json:"users"`
	Devices      []DeviceRecord      `json:"devices"`
	PairingCodes []PairingCodeRecord `json:"pairing_codes"`
	Saves        []SaveBackupRecord  `json:"saves"`
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func shortID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func generatePairingCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, 9)
	for i := 0; i < 4; i++ {
		out[i] = pairingAlphabet[int(b[i])%len(pairingAlphabet)]
		out[i+5] = pairingAlphabet[int(b[i+4])%len(pairingAlphabet)]
	}
	out[4] = '-'
	return string(out)
}

// Caller must hold a.mu.
func (a *App) usersStorePath() string {
	return filepath.Join(a.cfg.DataDir, "users.json")
}

func (a *App) loadUsersStore() usersStore {
	var st usersStore
	if b, err := os.ReadFile(a.usersStorePath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Users == nil {
		st.Users = []UserRecord{}
	}
	if st.Devices == nil {
		st.Devices = []DeviceRecord{}
	}
	if st.PairingCodes == nil {
		st.PairingCodes = []PairingCodeRecord{}
	}
	if st.Saves == nil {
		st.Saves = []SaveBackupRecord{}
	}
	return st
}

func (a *App) saveUsersStore(st usersStore) error {
	// Prune expired pairing codes on write.
	now := time.Now().UTC()
	kept := st.PairingCodes[:0]
	for _, pc := range st.PairingCodes {
		if ts, err := time.Parse(time.RFC3339, pc.ExpiresAt); err == nil && ts.After(now) {
			kept = append(kept, pc)
		}
	}
	st.PairingCodes = kept
	return storage.JSON(a.usersStorePath(), st)
}

func (a *App) googleRedirectURL(c config.Config) string {
	if strings.TrimSpace(c.Users.GoogleRedirectURL) != "" {
		return strings.TrimSpace(c.Users.GoogleRedirectURL)
	}
	return strings.TrimRight(c.PublicURL, "/") + "/api/v1/auth/google/callback"
}

func (a *App) authProviders(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	jsonOut(w, 200, map[string]any{
		"users_enabled":       c.Users.Enabled,
		"allow_registration":  c.Users.Enabled && c.Users.AllowRegistration,
		"google_enabled":      c.Users.Enabled && c.Users.GoogleClientID != "" && c.Users.GoogleClientSecret != "",
		"google_redirect_url": a.googleRedirectURL(c),
	})
}

func (a *App) newUserSessionLocked(w http.ResponseWriter, r *http.Request, u UserRecord) session {
	s := a.newSessionLocked(w, r, false)
	s.UserID = u.ID
	s.Email = u.Email
	s.Name = u.Name
	s.Role = u.Role
	s.Provider = u.Provider
	// Update stored session with user metadata.
	for id, cur := range a.sessions {
		if cur.CSRF == s.CSRF {
			a.sessions[id] = s
			break
		}
	}
	a.recordClientUser(r, u.ID, u.Email, u.Name, u.Role, u.Provider, true)
	return s
}

func (a *App) googleOAuthStart(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	if !c.Users.Enabled || c.Users.GoogleClientID == "" || c.Users.GoogleClientSecret == "" {
		fail(w, 404, "Google sign-in is not enabled")
		return
	}
	state := config.Token()
	http.SetCookie(w, &http.Cookie{
		Name: "ps4_oauth_state", Value: state, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 600,
		Secure: isHTTPSRequest(r),
	})
	if ret := r.URL.Query().Get("next"); ret == "/activate" || ret == "/consoles" || ret == "/saves" || ret == "/library" {
		http.SetCookie(w, &http.Cookie{
			Name: "ps4_oauth_next", Value: ret, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteLaxMode, MaxAge: 600,
			Secure: isHTTPSRequest(r),
		})
	}
	q := url.Values{}
	q.Set("client_id", c.Users.GoogleClientID)
	q.Set("redirect_uri", a.googleRedirectURL(c))
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("prompt", "select_account")
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (a *App) googleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	if !c.Users.Enabled || c.Users.GoogleClientID == "" || c.Users.GoogleClientSecret == "" {
		fail(w, 404, "Google sign-in is not enabled")
		return
	}
	stateCookie, err := r.Cookie("ps4_oauth_state")
	if err != nil || stateCookie.Value == "" || subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(r.URL.Query().Get("state"))) != 1 {
		http.Redirect(w, r, "/login?error=oauth_state", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "ps4_oauth_state", Value: "", Path: "/", MaxAge: -1})
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		http.Redirect(w, r, "/login?error=oauth_cancelled", http.StatusSeeOther)
		return
	}
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", c.Users.GoogleClientID)
	form.Set("client_secret", c.Users.GoogleClientSecret)
	form.Set("redirect_uri", a.googleRedirectURL(c))
	form.Set("grant_type", "authorization_code")

	client := &http.Client{Timeout: 15 * time.Second}
	tokResp, err := client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		http.Redirect(w, r, "/login?error=oauth_token", http.StatusSeeOther)
		return
	}
	defer tokResp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(tokResp.Body, 1<<20)).Decode(&tok); err != nil || tok.AccessToken == "" {
		http.Redirect(w, r, "/login?error=oauth_token", http.StatusSeeOther)
		return
	}
	req, _ := http.NewRequest("GET", "https://openidconnect.googleapis.com/v1/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	infoResp, err := client.Do(req)
	if err != nil {
		http.Redirect(w, r, "/login?error=oauth_profile", http.StatusSeeOther)
		return
	}
	defer infoResp.Body.Close()
	var info struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(io.LimitReader(infoResp.Body, 1<<20)).Decode(&info); err != nil || info.Email == "" {
		http.Redirect(w, r, "/login?error=oauth_profile", http.StatusSeeOther)
		return
	}

	email := strings.ToLower(strings.TrimSpace(info.Email))
	a.mu.Lock()
	st := a.loadUsersStore()
	var found *UserRecord
	for i := range st.Users {
		if (info.Sub != "" && st.Users[i].GoogleSub == info.Sub) || strings.EqualFold(st.Users[i].Email, email) {
			st.Users[i].Name = strings.TrimSpace(info.Name)
			st.Users[i].Picture = info.Picture
			st.Users[i].GoogleSub = info.Sub
			found = &st.Users[i]
			break
		}
	}
	var actCode, actToken string
	isNewGoogle := false
	if found == nil {
		isNewGoogle = true
		newUser := UserRecord{
			ID:        shortID("usr"),
			Email:     email,
			Name:      strings.TrimSpace(info.Name),
			Picture:   info.Picture,
			Role:      "user",
			Provider:  "google",
			GoogleSub: info.Sub,
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		actCode, actToken = assignVerificationLocked(&newUser, true)
		st.Users = append(st.Users, newUser)
		found = &st.Users[len(st.Users)-1]
	} else if isUserGraceExpired(*found, time.Now().UTC()) {
		a.mu.Unlock()
		http.Redirect(w, r, "/login?error=account_inactive", http.StatusSeeOther)
		return
	}
	user := *found
	totalUsers := len(st.Users) + 1
	_ = a.saveUsersStore(st)
	a.newUserSessionLocked(w, r, user)
	a.mu.Unlock()
	if isNewGoogle {
		a.Engine().Log("New Google user registered: " + user.Email)
		a.notifyNewUserEmail(user.Name, user.Email, "Google", totalUsers)
		a.sendActivationEmailAsync(user.Name, user.Email, actCode, actToken, 7)
	} else {
		a.Engine().Log("Existing Google user signed in: " + user.Email)
	}

	nextURL := "/consoles"
	if nc, err := r.Cookie("ps4_oauth_next"); err == nil && (nc.Value == "/activate" || nc.Value == "/consoles" || nc.Value == "/saves" || nc.Value == "/library") {
		nextURL = nc.Value
	}
	http.SetCookie(w, &http.Cookie{Name: "ps4_oauth_next", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, nextURL, http.StatusSeeOther)
}

func (a *App) registerUser(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	if !c.Users.Enabled || !c.Users.AllowRegistration {
		fail(w, 403, "user registration is disabled")
		return
	}
	var b struct {
		Email         string `json:"email"`
		Name          string `json:"name"`
		Password      string `json:"password"`
		InviteCode    string `json:"invite_code"`
		CaptchaID     string `json:"captcha_id"`
		CaptchaAnswer string `json:"captcha_answer"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !a.verifyCaptcha(b.CaptchaID, b.CaptchaAnswer) {
		fail(w, 400, "invalid captcha answer; please try again")
		return
	}
	email := strings.ToLower(strings.TrimSpace(b.Email))
	if !strings.Contains(email, "@") || len(email) > 180 {
		fail(w, 400, "valid email required")
		return
	}
	hash, err := config.Hash(b.Password)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if ok, msg := a.validateAndConsumeInvite(b.InviteCode, email); !ok {
		fail(w, 400, msg)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.loadUsersStore()
	for _, u := range st.Users {
		if strings.EqualFold(u.Email, email) {
			fail(w, 409, "email already registered")
			return
		}
	}
	name := strings.TrimSpace(b.Name)
	if name == "" {
		name = strings.SplitN(email, "@", 2)[0]
	}
	u := UserRecord{
		ID:           shortID("usr"),
		Email:        email,
		Name:         name,
		Role:         "user",
		Provider:     "local",
		PasswordHash: hash,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	actCode, actToken := assignVerificationLocked(&u, true)
	st.Users = append(st.Users, u)
	if err := a.saveUsersStore(st); err != nil {
		fail(w, 500, "failed to save user")
		return
	}
	s := a.newUserSessionLocked(w, r, u)
	a.notifyNewUserEmail(u.Name, u.Email, "Local", len(st.Users)+1)
	a.sendActivationEmailAsync(u.Name, u.Email, actCode, actToken, 7)
	jsonOut(w, 201, map[string]any{"csrf": s.CSRF, "user": map[string]any{"id": u.ID, "email": u.Email, "name": u.Name, "role": u.Role, "email_verified": false, "grace_deadline": u.GraceDeadline}})
}

func (a *App) usersAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		c := a.Config()
		a.mu.Lock()
		st := a.loadUsersStore()
		a.mu.Unlock()
		counts := map[string]int{}
		for _, d := range st.Devices {
			counts[d.UserID]++
		}
		out := make([]map[string]any, 0, len(st.Users)+1)
		// Primary setup administrator created via the initial container setup URL.
		if c.Configured && c.Admin.Username != "" {
			adminEmail := strings.TrimSpace(c.Admin.Email)
			if adminEmail == "" {
				adminEmail = c.Admin.Username
			}
			out = append(out, map[string]any{
				"id": "admin", "email": adminEmail, "name": c.Admin.Username,
				"role": "admin", "provider": "admin-setup", "primary": true,
				"created_at": "", "consoles": counts["admin"],
			})
		}
		for _, u := range st.Users {
			out = append(out, map[string]any{
				"id": u.ID, "email": u.Email, "name": u.Name, "picture": u.Picture,
				"role": u.Role, "provider": u.Provider, "primary": false,
				"email_verified": isUserVerified(u),
				"grace_expired":  isUserGraceExpired(u, time.Now().UTC()),
				"days_left":      userDaysLeft(u, time.Now().UTC()),
				"created_at":     u.CreatedAt, "consoles": counts[u.ID],
			})
		}
		jsonOut(w, 200, out)
		return
	}
	if r.Method == "POST" {
		var b struct {
			Email    string `json:"email"`
			Name     string `json:"name"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if !decode(w, r, &b) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(b.Email))
		if email == "" || len(email) > 180 {
			fail(w, 400, "valid email or username required")
			return
		}
		role := strings.ToLower(strings.TrimSpace(b.Role))
		if role != "admin" {
			role = "user"
		}
		hash, err := config.Hash(b.Password)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		st := a.loadUsersStore()
		for _, u := range st.Users {
			if strings.EqualFold(u.Email, email) {
				fail(w, 409, "email already exists")
				return
			}
		}
		name := strings.TrimSpace(b.Name)
		if name == "" {
			name = strings.SplitN(email, "@", 2)[0]
		}
		u := UserRecord{
			ID: shortID("usr"), Email: email, Name: name,
			Role: role, Provider: "local", PasswordHash: hash,
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		st.Users = append(st.Users, u)
		if err := a.saveUsersStore(st); err != nil {
			fail(w, 500, "failed to create user")
			return
		}
		jsonOut(w, 201, map[string]any{
			"id": u.ID, "email": u.Email, "name": u.Name, "role": u.Role,
			"provider": u.Provider, "primary": false, "created_at": u.CreatedAt, "consoles": 0,
		})
		return
	}
	if r.Method == "PUT" {
		var b struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			Role          string `json:"role"`
			Password      string `json:"password"`
			EmailVerified *bool  `json:"email_verified"`
		}
		if !decode(w, r, &b) {
			return
		}
		id := strings.TrimSpace(b.ID)
		if id == "" {
			fail(w, 400, "id required")
			return
		}
		if id == "admin" {
			fail(w, 403, "primary setup admin is managed under Settings -> General -> Security")
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		st := a.loadUsersStore()
		idx := -1
		for i := range st.Users {
			if st.Users[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			fail(w, 404, "user not found")
			return
		}
		if nm := strings.TrimSpace(b.Name); nm != "" {
			st.Users[idx].Name = nm
		}
		if b.Role == "admin" || b.Role == "user" {
			st.Users[idx].Role = b.Role
		}
		if b.EmailVerified != nil && *b.EmailVerified {
			st.Users[idx].EmailVerified = true
			st.Users[idx].VerifyCode = ""
			st.Users[idx].VerifyToken = ""
			st.Users[idx].VerifyExpires = ""
			st.Users[idx].GraceDeadline = ""
		}
		if b.Password != "" {
			hash, err := config.Hash(b.Password)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			st.Users[idx].PasswordHash = hash
			if st.Users[idx].Provider == "" {
				st.Users[idx].Provider = "local"
			}
		}
		if err := a.saveUsersStore(st); err != nil {
			fail(w, 500, "failed to update user")
			return
		}
		u := st.Users[idx]
		jsonOut(w, 200, map[string]any{"id": u.ID, "email": u.Email, "name": u.Name, "role": u.Role, "provider": u.Provider})
		return
	}
	if r.Method == "DELETE" {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			fail(w, 400, "id required")
			return
		}
		if id == "admin" {
			fail(w, 403, "cannot delete primary setup admin account")
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		st := a.loadUsersStore()
		kept := st.Users[:0]
		found := false
		for _, u := range st.Users {
			if u.ID == id {
				found = true
				continue
			}
			kept = append(kept, u)
		}
		if !found {
			fail(w, 404, "user not found")
			return
		}
		st.Users = kept
		if err := a.saveUsersStore(st); err != nil {
			fail(w, 500, "failed to delete user")
			return
		}
		jsonOut(w, 200, map[string]string{"deleted": id})
		return
	}
	fail(w, 405, "GET, POST, PUT or DELETE required")
}

// deviceCode lets a PS4 console request a short-lived human-readable pairing code.
func (a *App) deviceCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		DeviceID   string `json:"device_id"`
		DeviceName string `json:"device_name"`
	}
	if !decode(w, r, &b) {
		return
	}
	devID := strings.TrimSpace(b.DeviceID)
	if !config.SafeName.MatchString(devID) {
		fail(w, 400, "valid device_id required")
		return
	}
	devName := strings.TrimSpace(b.DeviceName)
	if devName == "" {
		devName = "PS4 Console"
	}
	if len(devName) > 80 {
		devName = devName[:80]
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.loadUsersStore()
	// Remove previous unclaimed pairing codes for the same console.
	kept := st.PairingCodes[:0]
	for _, pc := range st.PairingCodes {
		if pc.DeviceID != devID {
			kept = append(kept, pc)
		}
	}
	code := generatePairingCode()
	exp := time.Now().UTC().Add(pairingCodeTTL)
	pc := PairingCodeRecord{
		Code:       code,
		DeviceID:   devID,
		DeviceName: devName,
		ExpiresAt:  exp.Format(time.RFC3339),
	}
	st.PairingCodes = append(kept, pc)
	if err := a.saveUsersStore(st); err != nil {
		fail(w, 500, "failed to store pairing code")
		return
	}
	pub := strings.TrimRight(a.cfg.PublicURL, "/")
	a.recordClientDevice(r, devID, devName, "", "", "", "", "", "", "", "pair_req")
	jsonOut(w, 200, map[string]any{
		"code":             code,
		"device_id":        devID,
		"verification_url": pub + "/activate",
		"expires_at":       pc.ExpiresAt,
		"interval_seconds": 5,
	})
}

// devicePoll is called by the PS4 console until the user activates the code at /activate.
func (a *App) devicePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	devID := strings.TrimSpace(r.URL.Query().Get("device_id"))
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if devID == "" || !rePairingCode.MatchString(code) {
		fail(w, 400, "device_id and code required")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.loadUsersStore()
	for i := range st.PairingCodes {
		pc := &st.PairingCodes[i]
		if pc.DeviceID != devID || pc.Code != code {
			continue
		}
		if ts, err := time.Parse(time.RFC3339, pc.ExpiresAt); err != nil || time.Now().UTC().After(ts) {
			jsonOut(w, 200, map[string]any{"status": "expired"})
			return
		}
		if pc.ClaimedBy != "" && pc.Token != "" {
			tok := pc.Token
			email := pc.UserEmail
			name := pc.UserName
			// Deliver token once, then remove pairing code record.
			st.PairingCodes = append(st.PairingCodes[:i], st.PairingCodes[i+1:]...)
			_ = a.saveUsersStore(st)
			jsonOut(w, 200, map[string]any{
				"status":     "paired",
				"token":      tok,
				"user_email": email,
				"user_name":  name,
			})
			return
		}
		jsonOut(w, 200, map[string]any{"status": "pending", "expires_at": pc.ExpiresAt})
		return
	}
	jsonOut(w, 200, map[string]any{"status": "expired"})
}

// deviceActivate claims a pairing code for the currently logged-in web user.
func (a *App) deviceActivate(w http.ResponseWriter, r *http.Request, s session) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if !decode(w, r, &b) {
		return
	}
	code := strings.ToUpper(strings.TrimSpace(b.Code))
	if !rePairingCode.MatchString(code) {
		fail(w, 400, "enter a valid code like ABCD-1234")
		return
	}
	ownerID := s.UserID
	if ownerID == "" {
		ownerID = "admin"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.loadUsersStore()
	idx := -1
	for i := range st.PairingCodes {
		if st.PairingCodes[i].Code == code {
			idx = i
			break
		}
	}
	if idx < 0 {
		fail(w, 404, "pairing code not found or expired")
		return
	}
	pc := &st.PairingCodes[idx]
	if ts, err := time.Parse(time.RFC3339, pc.ExpiresAt); err != nil || time.Now().UTC().After(ts) {
		fail(w, 410, "pairing code expired; request a new code on the PS4")
		return
	}
	if pc.ClaimedBy != "" {
		fail(w, 409, "pairing code was already used")
		return
	}
	rawTok := "ps4_dev_" + config.Token()
	devName := strings.TrimSpace(b.DeviceName)
	if devName == "" {
		devName = pc.DeviceName
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	foundDev := false
	for i := range st.Devices {
		if st.Devices[i].ID == pc.DeviceID {
			st.Devices[i].Name = devName
			st.Devices[i].UserID = ownerID
			st.Devices[i].TokenHash = hashToken(rawTok)
			st.Devices[i].LastSeen = nowStr
			foundDev = true
			break
		}
	}
	if !foundDev {
		st.Devices = append(st.Devices, DeviceRecord{
			ID:        pc.DeviceID,
			Name:      devName,
			UserID:    ownerID,
			TokenHash: hashToken(rawTok),
			LastSeen:  nowStr,
			Installed: []InstalledGameRecord{},
		})
	}
	pc.ClaimedBy = ownerID
	pc.UserEmail = s.Email
	pc.UserName = s.Name
	pc.Token = rawTok
	if err := a.saveUsersStore(st); err != nil {
		fail(w, 500, "failed to link console")
		return
	}
	userConsoleCount := 0
	for _, d := range st.Devices {
		if d.UserID == ownerID {
			userConsoleCount++
		}
	}
	a.recordClientDevice(r, pc.DeviceID, devName, "", "", ownerID, s.Email, s.Name, s.Role, s.Provider, "activate")
	jsonOut(w, 200, map[string]any{
		"status":      "activated",
		"device_id":   pc.DeviceID,
		"device_name": devName,
	})
	a.notifyConsolePairedEmail(devName, pc.DeviceID, s.Name, s.Email, userConsoleCount, len(st.Devices))
}

func (a *App) authDeviceBearer(r *http.Request) (DeviceRecord, bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(hdr, "Bearer ") {
		return DeviceRecord{}, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	if raw == "" {
		return DeviceRecord{}, false
	}
	th := hashToken(raw)
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.loadUsersStore()
	for _, d := range st.Devices {
		if d.TokenHash != "" && subtle.ConstantTimeCompare([]byte(d.TokenHash), []byte(th)) == 1 {
			return d, true
		}
	}
	return DeviceRecord{}, false
}

func saveStatusForGame(g InstalledGameRecord, backups []SaveBackupRecord) (status, lastBackupAt string, count int) {
	var latest *SaveBackupRecord
	for i := range backups {
		b := &backups[i]
		if !strings.EqualFold(b.TitleID, g.TitleID) {
			continue
		}
		count++
		if latest == nil || b.UploadedAt > latest.UploadedAt {
			latest = b
		}
	}
	if latest == nil {
		if g.SaveHash != "" || g.SaveSize > 0 {
			return "needs_backup", "", 0
		}
		return "no_backup", "", 0
	}
	lastBackupAt = latest.UploadedAt
	if g.SaveHash != "" && latest.SaveHash == g.SaveHash {
		return "synced", lastBackupAt, count
	}
	if g.SaveUpdatedAt != "" && g.SaveUpdatedAt > latest.SourceModifiedAt && latest.SourceModifiedAt != "" {
		return "needs_backup", lastBackupAt, count
	}
	if g.SaveUpdatedAt != "" && latest.SourceModifiedAt != "" && latest.SourceModifiedAt > g.SaveUpdatedAt {
		return "remote_newer", lastBackupAt, count
	}
	if g.SaveHash != "" && g.SaveHash != latest.SaveHash {
		return "needs_backup", lastBackupAt, count
	}
	return "synced", lastBackupAt, count
}

func (a *App) consolesAPI(w http.ResponseWriter, r *http.Request, s session) {
	ownerID := s.UserID
	if ownerID == "" {
		ownerID = "admin"
	}
	isAdmin := s.Role == "admin" || s.UserID == ""
	if r.Method == "DELETE" {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			fail(w, 400, "id required")
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		st := a.loadUsersStore()
		kept := st.Devices[:0]
		found := false
		for _, d := range st.Devices {
			if d.ID == id {
				if !isAdmin && d.UserID != ownerID {
					fail(w, 403, "not your console")
					return
				}
				found = true
				continue
			}
			kept = append(kept, d)
		}
		if !found {
			fail(w, 404, "console not found")
			return
		}
		st.Devices = kept
		_ = a.saveUsersStore(st)
		jsonOut(w, 200, map[string]string{"deleted": id})
		return
	}
	if r.Method != "GET" {
		fail(w, 405, "GET or DELETE required")
		return
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	a.mu.Unlock()
	userEmails := map[string]string{"admin": "admin"}
	for _, u := range st.Users {
		userEmails[u.ID] = u.Email
	}
	out := []map[string]any{}
	for _, d := range st.Devices {
		if !isAdmin && d.UserID != ownerID {
			continue
		}
		var userSaves []SaveBackupRecord
		for _, sv := range st.Saves {
			if sv.UserID == d.UserID {
				userSaves = append(userSaves, sv)
			}
		}
		games := make([]map[string]any, 0, len(d.Installed))
		needsSync := 0
		for _, g := range d.Installed {
			status, lastAt, cnt := saveStatusForGame(g, userSaves)
			if status == "needs_backup" {
				needsSync++
			}
			games = append(games, map[string]any{
				"title_id": g.TitleID, "name": g.Name, "version": g.Version, "size": g.Size,
				"save_hash": g.SaveHash, "save_size": g.SaveSize, "save_files": g.SaveFiles,
				"save_updated_at": g.SaveUpdatedAt,
				"backup_status":   status, "last_backup_at": lastAt, "backup_count": cnt,
			})
		}
		out = append(out, map[string]any{
			"id": d.ID, "name": d.Name, "user_id": d.UserID, "user_email": userEmails[d.UserID],
			"firmware": d.Firmware, "app_version": d.AppVersion, "last_seen": d.LastSeen,
			"installed_count": len(d.Installed), "needs_backup_count": needsSync,
			"installed": games,
		})
	}
	jsonOut(w, 200, out)
}

func (a *App) savesDir() string {
	return filepath.Join(a.Config().DataDir, "saves")
}

func (a *App) savesListOrDelete(w http.ResponseWriter, r *http.Request) {
	dev, hasDev := a.authDeviceBearer(r)
	s, hasSess := a.auth(r)
	if !hasDev && !hasSess {
		fail(w, 401, "authentication required")
		return
	}
	if hasSess && r.Method != "GET" && r.Method != "HEAD" && !csrf(r, s) {
		fail(w, 403, "CSRF token required")
		return
	}
	ownerID := ""
	isAdmin := false
	if hasDev {
		ownerID = dev.UserID
	} else {
		ownerID = s.UserID
		if ownerID == "" {
			ownerID = "admin"
		}
		isAdmin = s.Role == "admin" || s.UserID == ""
	}
	if r.Method == "GET" {
		titleFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("title_id")))
		a.mu.Lock()
		st := a.loadUsersStore()
		a.mu.Unlock()
		out := []SaveBackupRecord{}
		for _, sv := range st.Saves {
			if !isAdmin && sv.UserID != ownerID {
				continue
			}
			if titleFilter != "" && !strings.EqualFold(sv.TitleID, titleFilter) {
				continue
			}
			out = append(out, sv)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt > out[j].UploadedAt })
		jsonOut(w, 200, out)
		return
	}
	if r.Method == "DELETE" {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			fail(w, 400, "id required")
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		st := a.loadUsersStore()
		kept := st.Saves[:0]
		var removed *SaveBackupRecord
		for _, sv := range st.Saves {
			if sv.ID == id {
				if !isAdmin && sv.UserID != ownerID {
					fail(w, 403, "not your save backup")
					return
				}
				cp := sv
				removed = &cp
				continue
			}
			kept = append(kept, sv)
		}
		if removed == nil {
			fail(w, 404, "save backup not found")
			return
		}
		st.Saves = kept
		if err := a.saveUsersStore(st); err != nil {
			fail(w, 500, "failed to update saves index")
			return
		}
		if removed.StorageRel != "" {
			if p, err := storage.Resolve(filepath.Join(a.cfg.DataDir, "saves"), removed.StorageRel); err == nil {
				_ = os.Remove(p)
			}
		}
		jsonOut(w, 200, map[string]string{"deleted": id})
		return
	}
	fail(w, 405, "GET or DELETE required")
}

func (a *App) savesUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	dev, hasDev := a.authDeviceBearer(r)
	s, hasSess := a.auth(r)
	if !hasDev && !hasSess {
		fail(w, 401, "authentication required")
		return
	}
	if hasSess && !hasDev && !csrf(r, s) {
		fail(w, 403, "CSRF token required")
		return
	}
	ownerID := ""
	deviceID := ""
	if hasDev {
		ownerID = dev.UserID
		deviceID = dev.ID
	} else {
		ownerID = s.UserID
		if ownerID == "" {
			ownerID = "admin"
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSaveUploadBytes)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		fail(w, 400, "invalid multipart upload or file exceeds 256 MB")
		return
	}
	titleID := strings.ToUpper(strings.TrimSpace(r.FormValue("title_id")))
	if !reSafeTitleID.MatchString(titleID) && !config.SafeName.MatchString(titleID) {
		fail(w, 400, "valid title_id required")
		return
	}
	if reqDev := strings.TrimSpace(r.FormValue("device_id")); reqDev != "" && deviceID == "" {
		deviceID = reqDev
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, "file field required")
		return
	}
	defer file.Close()
	id := shortID("sav")
	relDir := filepath.Join(ownerID, titleID)
	absDir := filepath.Join(a.savesDir(), relDir)
	if err := os.MkdirAll(absDir, 0700); err != nil {
		fail(w, 500, "cannot create save storage directory")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext == "" || len(ext) > 8 {
		ext = ".bin"
	}
	relPath := filepath.ToSlash(filepath.Join(relDir, id+ext))
	absPath := filepath.Join(a.savesDir(), relPath)
	tmp, err := os.CreateTemp(absDir, ".save-upload-*")
	if err != nil {
		fail(w, 500, "cannot create temp file")
		return
	}
	tmpName := tmp.Name()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), file)
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(tmpName)
		fail(w, 500, "save upload failed")
		return
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		_ = os.Remove(tmpName)
		fail(w, 500, "failed to store save backup")
		return
	}
	saveHash := strings.TrimSpace(r.FormValue("save_hash"))
	if saveHash == "" {
		saveHash = hex.EncodeToString(h.Sum(nil))
	}
	rec := SaveBackupRecord{
		ID:               id,
		UserID:           ownerID,
		DeviceID:         deviceID,
		TitleID:          titleID,
		GameName:         strings.TrimSpace(r.FormValue("game_name")),
		SaveHash:         saveHash,
		Size:             n,
		FileName:         filepath.Base(header.Filename),
		SourceModifiedAt: strings.TrimSpace(r.FormValue("source_modified_at")),
		UploadedAt:       time.Now().UTC().Format(time.RFC3339),
		StorageRel:       relPath,
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	st.Saves = append(st.Saves, rec)
	err = a.saveUsersStore(st)
	a.mu.Unlock()
	if err != nil {
		_ = os.Remove(absPath)
		fail(w, 500, "failed to index save backup")
		return
	}
	jsonOut(w, 201, rec)
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled || !ec.NotifySaveBackup {
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			a.Engine().Log("Email skipped (save_backup -> admin): no administrator email configured")
			return
		}
		subj := fmt.Sprintf("Playarr: Save Backup Uploaded — %s", rec.TitleID)
		txt := fmt.Sprintf("Save backup uploaded for %s (%s)\nFile: %s\nSize: %d bytes\nDevice: %s", rec.GameName, rec.TitleID, rec.FileName, rec.Size, rec.DeviceID)
		htmlBody := emailShell("Save Backup Uploaded", rec.GameName+" ("+rec.TitleID+")",
			fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;"><tr><td style="padding:14px 16px;font-size:13px;line-height:1.8;color:#cbd5e1;"><div><strong style="color:#f8fafc;">Game:</strong> %s (%s)</div><div><strong style="color:#f8fafc;">File:</strong> <code>%s</code></div><div><strong style="color:#f8fafc;">Size:</strong> %d bytes</div><div><strong style="color:#f8fafc;">Console:</strong> %s</div></td></tr></table>`,
				html.EscapeString(rec.GameName), html.EscapeString(rec.TitleID), html.EscapeString(rec.FileName), rec.Size, html.EscapeString(rec.DeviceID)))
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (save_backup -> admin " + adminTo + "): " + err.Error())
		} else {
			a.Engine().Log("Email sent (save_backup -> admin " + adminTo + "): " + rec.TitleID)
		}
	}()
}

func (a *App) savesDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		fail(w, 405, "GET required")
		return
	}
	dev, hasDev := a.authDeviceBearer(r)
	s, hasSess := a.auth(r)
	if !hasDev && !hasSess {
		fail(w, 401, "authentication required")
		return
	}
	ownerID := ""
	isAdmin := false
	if hasDev {
		ownerID = dev.UserID
	} else {
		ownerID = s.UserID
		if ownerID == "" {
			ownerID = "admin"
		}
		isAdmin = s.Role == "admin" || s.UserID == ""
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	a.mu.Lock()
	st := a.loadUsersStore()
	a.mu.Unlock()
	var found *SaveBackupRecord
	for i := range st.Saves {
		if st.Saves[i].ID == id {
			found = &st.Saves[i]
			break
		}
	}
	if found == nil {
		fail(w, 404, "save backup not found")
		return
	}
	if !isAdmin && found.UserID != ownerID {
		fail(w, 403, "not your save backup")
		return
	}
	p, err := storage.Resolve(a.savesDir(), found.StorageRel)
	if err != nil {
		fail(w, 404, "save file missing")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(found.FileName, `"`, "")))
	w.Header().Set("X-Save-Hash", found.SaveHash)
	serveFile(w, r, filepath.Dir(p), filepath.Base(p))
}

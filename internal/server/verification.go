// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const verificationGracePeriod = 7 * 24 * time.Hour

func isUserVerified(u UserRecord) bool {
	if u.EmailVerified {
		return true
	}
	// Existing accounts created before verification was introduced stay active.
	if u.GraceDeadline == "" {
		return true
	}
	return false
}

func isUserGraceExpired(u UserRecord, now time.Time) bool {
	if isUserVerified(u) {
		return false
	}
	ts, err := time.Parse(time.RFC3339, u.GraceDeadline)
	if err != nil {
		return false
	}
	return now.After(ts)
}

func userDaysLeft(u UserRecord, now time.Time) int {
	if isUserVerified(u) {
		return 0
	}
	ts, err := time.Parse(time.RFC3339, u.GraceDeadline)
	if err != nil {
		return 7
	}
	rem := ts.Sub(now)
	if rem <= 0 {
		return 0
	}
	days := int(rem.Hours()/24) + 1
	if days > 7 {
		days = 7
	}
	return days
}

func assignVerificationLocked(u *UserRecord, setGrace bool) (code, token string) {
	now := time.Now().UTC()
	code = generatePairingCode()
	token = generatePairingCode() + "-" + generatePairingCode()
	token = strings.ReplaceAll(token, "-", "") + shortID("")
	u.EmailVerified = false
	u.VerifyCode = code
	u.VerifyToken = token
	u.VerifyExpires = now.Add(24 * time.Hour).Format(time.RFC3339)
	if setGrace || u.GraceDeadline == "" {
		u.GraceDeadline = now.Add(verificationGracePeriod).Format(time.RFC3339)
	}
	return code, token
}

func (a *App) sendActivationEmailAsync(name, email, code, token string, daysLeft int) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled {
			a.Engine().Log("Email skipped (activation -> " + email + "): email notifications disabled")
			return
		}
		if !strings.Contains(email, "@") {
			return
		}
		pub := strings.TrimRight(a.Config().PublicURL, "/")
		confirmURL := pub + "/confirm-code?email=" + url.QueryEscape(email)
		subj, txt, htmlBody := renderActivationEmail(name, email, code, confirmURL, confirmURL, daysLeft)
		if err := a.sendEmailHTML(email, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (activation -> " + email + "): " + err.Error())
		} else {
			a.Engine().Log("Email sent (activation -> " + email + ")")
		}
	}()
}

// GET /api/v1/auth/verify?token=...
func (a *App) verifyEmailToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "POST" {
		fail(w, 405, "GET or POST required")
		return
	}
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		fail(w, 400, "activation token required")
		return
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	idx := -1
	for i := range st.Users {
		if st.Users[i].VerifyToken != "" && st.Users[i].VerifyToken == token {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		fail(w, 404, "activation link is invalid or already used")
		return
	}
	st.Users[idx].EmailVerified = true
	st.Users[idx].VerifyToken = ""
	st.Users[idx].VerifyCode = ""
	st.Users[idx].VerifyExpires = ""
	st.Users[idx].GraceDeadline = ""
	email := st.Users[idx].Email
	err := a.saveUsersStore(st)
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "failed to activate account")
		return
	}
	jsonOut(w, 200, map[string]any{"status": "verified", "email": email})
}

// POST /api/v1/auth/recovery/request — public, CAPTCHA-protected, tells caller clearly if email exists.
func (a *App) recoveryRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		Email         string `json:"email"`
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
	if email == "" || !strings.Contains(email, "@") {
		fail(w, 400, "enter a valid email address")
		return
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	idx := -1
	for i := range st.Users {
		if strings.EqualFold(st.Users[i].Email, email) {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		fail(w, 404, "No account found with this email address.")
		return
	}
	if isUserVerified(st.Users[idx]) {
		a.mu.Unlock()
		jsonOut(w, 200, map[string]any{"status": "already_verified", "exists": true, "message": "This email address is already verified. You can sign in directly."})
		return
	}
	code, tok := assignVerificationLocked(&st.Users[idx], false)
	name := st.Users[idx].Name
	days := userDaysLeft(st.Users[idx], time.Now().UTC())
	err := a.saveUsersStore(st)
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "failed to generate activation code")
		return
	}
	a.sendActivationEmailAsync(name, email, code, tok, days)
	jsonOut(w, 200, map[string]any{
		"status":  "sent",
		"exists":  true,
		"message": fmt.Sprintf("Activation code sent to %s. Check your email and open the link to confirm your code.", email),
	})
}

// POST /api/v1/auth/recovery/confirm — public, activates an account with email + XXXX-XXXX code.
func (a *App) recoveryConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &b) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(b.Email))
	code := strings.ToUpper(strings.TrimSpace(b.Code))
	if email == "" || !rePairingCode.MatchString(code) {
		fail(w, 400, "enter your email and the 8-character activation code (e.g. ABCD-1234)")
		return
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	idx := -1
	for i := range st.Users {
		if strings.EqualFold(st.Users[i].Email, email) {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		fail(w, 404, "No account found with this email address.")
		return
	}
	u := &st.Users[idx]
	if isUserVerified(*u) {
		a.mu.Unlock()
		jsonOut(w, 200, map[string]any{"status": "verified", "message": "Account is already activated."})
		return
	}
	if u.VerifyCode == "" || u.VerifyCode != code {
		a.mu.Unlock()
		fail(w, 400, "invalid activation code")
		return
	}
	u.EmailVerified = true
	u.VerifyCode = ""
	u.VerifyToken = ""
	u.VerifyExpires = ""
	u.GraceDeadline = ""
	err := a.saveUsersStore(st)
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "failed to activate account")
		return
	}
	jsonOut(w, 200, map[string]any{"status": "verified", "message": "Account activated! You can now sign in."})
}

// POST /api/v1/auth/resend-verification — logged-in unverified user can resend their activation email.
func (a *App) resendVerification(w http.ResponseWriter, r *http.Request, s session) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	if s.UserID == "" || s.UserID == "admin" {
		jsonOut(w, 200, map[string]any{"status": "verified"})
		return
	}
	a.mu.Lock()
	st := a.loadUsersStore()
	idx := -1
	for i := range st.Users {
		if st.Users[i].ID == s.UserID {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		fail(w, 404, "account not found")
		return
	}
	if isUserVerified(st.Users[idx]) {
		a.mu.Unlock()
		jsonOut(w, 200, map[string]any{"status": "verified"})
		return
	}
	code, tok := assignVerificationLocked(&st.Users[idx], false)
	email := st.Users[idx].Email
	name := st.Users[idx].Name
	days := userDaysLeft(st.Users[idx], time.Now().UTC())
	err := a.saveUsersStore(st)
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "failed to send activation email")
		return
	}
	a.sendActivationEmailAsync(name, email, code, tok, days)
	jsonOut(w, 200, map[string]any{"status": "sent", "email": email})
}

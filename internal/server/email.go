// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
	"strings"
	"time"
)

type EmailConfig struct {
	Enabled             bool   `json:"enabled"`
	Mode                string `json:"mode"` // "gmail_oauth" | "smtp"
	SenderEmail         string `json:"sender_email,omitempty"`
	AdminRecipients     string `json:"admin_recipients,omitempty"`
	GmailRefreshToken   string `json:"gmail_refresh_token,omitempty"`
	SMTPHost            string `json:"smtp_host,omitempty"`
	SMTPPort            int    `json:"smtp_port,omitempty"`
	SMTPUser            string `json:"smtp_user,omitempty"`
	SMTPPassword        string `json:"smtp_password,omitempty"`
	NotifyConsolePaired bool   `json:"notify_console_paired"`
	NotifySaveBackup    bool   `json:"notify_save_backup"`
	NotifyNewUser       bool   `json:"notify_new_user"`
}

func (a *App) emailConfigPath() string {
	return filepath.Join(a.Config().DataDir, "email.json")
}

func (a *App) loadEmailConfig() EmailConfig {
	ec := EmailConfig{Mode: "gmail_oauth", SMTPHost: "smtp.gmail.com", SMTPPort: 587, NotifyConsolePaired: true, NotifySaveBackup: true, NotifyNewUser: true}
	if b, err := os.ReadFile(a.emailConfigPath()); err == nil {
		_ = json.Unmarshal(b, &ec)
	}
	if ec.Mode != "smtp" {
		ec.Mode = "gmail_oauth"
	}
	if ec.SMTPPort <= 0 {
		ec.SMTPPort = 587
	}
	return ec
}

func (a *App) saveEmailConfig(ec EmailConfig) error {
	return storage.JSON(a.emailConfigPath(), ec)
}

func (a *App) emailRedirectURL(c config.Config) string {
	return strings.TrimRight(c.PublicURL, "/") + "/api/v1/email/google/callback"
}

func redactedEmailConfig(ec EmailConfig, redirectURL string, googleReady bool) map[string]any {
	return map[string]any{
		"enabled":               ec.Enabled,
		"mode":                  ec.Mode,
		"sender_email":          ec.SenderEmail,
		"admin_recipients":      ec.AdminRecipients,
		"gmail_connected":       ec.GmailRefreshToken != "",
		"google_oauth_ready":    googleReady,
		"google_redirect_url":   redirectURL,
		"smtp_host":             ec.SMTPHost,
		"smtp_port":             ec.SMTPPort,
		"smtp_user":             ec.SMTPUser,
		"smtp_password_set":     ec.SMTPPassword != "",
		"notify_console_paired": ec.NotifyConsolePaired,
		"notify_save_backup":    ec.NotifySaveBackup,
		"notify_new_user":       ec.NotifyNewUser,
	}
}

func (a *App) emailAPI(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	googleReady := c.Users.GoogleClientID != "" && c.Users.GoogleClientSecret != ""
	if r.Method == "GET" {
		ec := a.loadEmailConfig()
		jsonOut(w, 200, redactedEmailConfig(ec, a.emailRedirectURL(c), googleReady))
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var b struct {
		Enabled             bool   `json:"enabled"`
		Mode                string `json:"mode"`
		SenderEmail         string `json:"sender_email"`
		AdminRecipients     string `json:"admin_recipients"`
		SMTPHost            string `json:"smtp_host"`
		SMTPPort            int    `json:"smtp_port"`
		SMTPUser            string `json:"smtp_user"`
		SMTPPassword        string `json:"smtp_password"`
		NotifyConsolePaired bool   `json:"notify_console_paired"`
		NotifySaveBackup    bool   `json:"notify_save_backup"`
		NotifyNewUser       bool   `json:"notify_new_user"`
	}
	if !decode(w, r, &b) {
		return
	}
	ec := a.loadEmailConfig()
	ec.Enabled = b.Enabled
	if b.Mode == "smtp" {
		ec.Mode = "smtp"
	} else {
		ec.Mode = "gmail_oauth"
	}
	if strings.TrimSpace(b.SenderEmail) != "" || ec.Mode == "smtp" {
		ec.SenderEmail = strings.TrimSpace(b.SenderEmail)
	}
	ec.AdminRecipients = strings.TrimSpace(b.AdminRecipients)
	ec.SMTPHost = strings.TrimSpace(b.SMTPHost)
	if b.SMTPPort > 0 && b.SMTPPort <= 65535 {
		ec.SMTPPort = b.SMTPPort
	}
	ec.SMTPUser = strings.TrimSpace(b.SMTPUser)
	if b.SMTPPassword != "" {
		ec.SMTPPassword = b.SMTPPassword
	}
	ec.NotifyConsolePaired = b.NotifyConsolePaired
	ec.NotifySaveBackup = b.NotifySaveBackup
	ec.NotifyNewUser = b.NotifyNewUser
	if err := a.saveEmailConfig(ec); err != nil {
		fail(w, 500, "failed to save email settings")
		return
	}
	jsonOut(w, 200, redactedEmailConfig(ec, a.emailRedirectURL(c), googleReady))
}

func (a *App) emailGoogleStart(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	if c.Users.GoogleClientID == "" || c.Users.GoogleClientSecret == "" {
		fail(w, 400, "Configure Google Client ID and Client Secret first under Settings -> General")
		return
	}
	state := config.Token()
	http.SetCookie(w, &http.Cookie{
		Name: "ps4_email_oauth_state", Value: state, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 600,
		Secure: r.TLS != nil || strings.HasPrefix(c.PublicURL, "https://"),
	})
	q := url.Values{}
	q.Set("client_id", c.Users.GoogleClientID)
	q.Set("redirect_uri", a.emailRedirectURL(c))
	q.Set("response_type", "code")
	q.Set("scope", "openid email https://www.googleapis.com/auth/gmail.send")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent select_account")
	q.Set("state", state)
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (a *App) emailGoogleCallback(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	sc, err := r.Cookie("ps4_email_oauth_state")
	if err != nil || sc.Value == "" || subtle.ConstantTimeCompare([]byte(sc.Value), []byte(r.URL.Query().Get("state"))) != 1 {
		http.Redirect(w, r, "/admin?tab=general&email_err=state", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "ps4_email_oauth_state", Value: "", Path: "/", MaxAge: -1})
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		http.Redirect(w, r, "/admin?tab=general&email_err=cancelled", http.StatusSeeOther)
		return
	}
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", c.Users.GoogleClientID)
	form.Set("client_secret", c.Users.GoogleClientSecret)
	form.Set("redirect_uri", a.emailRedirectURL(c))
	form.Set("grant_type", "authorization_code")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		http.Redirect(w, r, "/admin?tab=general&email_err=token", http.StatusSeeOther)
		return
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok); err != nil || tok.AccessToken == "" {
		http.Redirect(w, r, "/admin?tab=general&email_err=token", http.StatusSeeOther)
		return
	}
	req, _ := http.NewRequest("GET", "https://openidconnect.googleapis.com/v1/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	ir, err := client.Do(req)
	if err != nil {
		http.Redirect(w, r, "/admin?tab=general&email_err=profile", http.StatusSeeOther)
		return
	}
	defer ir.Body.Close()
	var info struct {
		Email string `json:"email"`
	}
	_ = json.NewDecoder(io.LimitReader(ir.Body, 1<<20)).Decode(&info)

	ec := a.loadEmailConfig()
	ec.Mode = "gmail_oauth"
	ec.Enabled = true
	if info.Email != "" {
		ec.SenderEmail = strings.TrimSpace(info.Email)
		if ec.AdminRecipients == "" {
			ec.AdminRecipients = ec.SenderEmail
		}
	}
	if tok.RefreshToken != "" {
		ec.GmailRefreshToken = tok.RefreshToken
	}
	if err := a.saveEmailConfig(ec); err != nil {
		http.Redirect(w, r, "/admin?tab=general&email_err=save", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin?tab=general&email=connected", http.StatusSeeOther)
}

func (a *App) emailGoogleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	ec := a.loadEmailConfig()
	ec.GmailRefreshToken = ""
	if ec.Mode == "gmail_oauth" {
		ec.SenderEmail = ""
	}
	if err := a.saveEmailConfig(ec); err != nil {
		fail(w, 500, "failed to disconnect Gmail account")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "disconnected"})
}

func buildMIMEMessage(from, to, subject, body string) []byte {
	subjEnc := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	var msg bytes.Buffer
	msg.WriteString("From: " + from + "\r\n")
	msg.WriteString("To: " + to + "\r\n")
	msg.WriteString("Subject: " + subjEnc + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	msg.WriteString(body)
	return msg.Bytes()
}

func (a *App) sendEmail(toList, subject, body string) error {
	c := a.Config()
	ec := a.loadEmailConfig()
	if !ec.Enabled {
		return errors.New("email notifications are disabled")
	}
	var recipients []string
	for _, raw := range strings.Split(toList, ",") {
		addr := strings.TrimSpace(raw)
		if strings.Contains(addr, "@") {
			recipients = append(recipients, addr)
		}
	}
	if len(recipients) == 0 {
		return errors.New("no valid email recipients configured")
	}
	from := ec.SenderEmail
	if from == "" {
		from = ec.SMTPUser
	}
	if ec.Mode == "smtp" {
		if ec.SMTPHost == "" || ec.SMTPUser == "" || ec.SMTPPassword == "" {
			return errors.New("SMTP host, user, and app password are required")
		}
		auth := smtp.PlainAuth("", ec.SMTPUser, ec.SMTPPassword, ec.SMTPHost)
		raw := buildMIMEMessage(from, strings.Join(recipients, ", "), subject, body)
		return smtp.SendMail(fmt.Sprintf("%s:%d", ec.SMTPHost, ec.SMTPPort), auth, from, recipients, raw)
	}
	// Gmail REST API via OAuth2 refresh_token
	if ec.GmailRefreshToken == "" || c.Users.GoogleClientID == "" || c.Users.GoogleClientSecret == "" {
		return errors.New("Gmail account is not connected via OAuth2")
	}
	form := url.Values{}
	form.Set("client_id", c.Users.GoogleClientID)
	form.Set("client_secret", c.Users.GoogleClientSecret)
	form.Set("refresh_token", ec.GmailRefreshToken)
	form.Set("grant_type", "refresh_token")

	client := &http.Client{Timeout: 15 * time.Second}
	tr, err := client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		return fmt.Errorf("gmail token refresh failed: %w", err)
	}
	defer tr.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(tr.Body, 1<<20)).Decode(&tok); err != nil || tok.AccessToken == "" {
		return fmt.Errorf("gmail token refresh rejected (%s); reconnect Gmail account", tok.Error)
	}
	mimeBytes := buildMIMEMessage(from, strings.Join(recipients, ", "), subject, body)
	payload, _ := json.Marshal(map[string]string{
		"raw": base64.RawURLEncoding.EncodeToString(mimeBytes),
	})
	req, _ := http.NewRequest("POST", "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	sr, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("gmail send failed: %w", err)
	}
	defer sr.Body.Close()
	if sr.StatusCode < 200 || sr.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(sr.Body, 4096))
		return fmt.Errorf("gmail API error %d: %s", sr.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (a *App) emailTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		To string `json:"to"`
	}
	_ = decode(w, r, &b)
	ec := a.loadEmailConfig()
	to := strings.TrimSpace(b.To)
	if to == "" {
		to = ec.AdminRecipients
	}
	if to == "" {
		to = ec.SenderEmail
	}
	if err := a.sendEmail(to, "Playarr Test Notification", fmt.Sprintf("Hello from Playarr v%s!\n\nEmail notifications are working correctly via %s.", Version, ec.Mode)); err != nil {
		fail(w, 502, err.Error())
		return
	}
	jsonOut(w, 200, map[string]string{"status": "sent", "to": to})
}

func (a *App) notifyEmailEvent(event, subject, body string) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled || ec.AdminRecipients == "" {
			return
		}
		switch event {
		case "console_paired":
			if !ec.NotifyConsolePaired {
				return
			}
		case "save_backup":
			if !ec.NotifySaveBackup {
				return
			}
		case "new_user":
			if !ec.NotifyNewUser {
				return
			}
		}
		if err := a.sendEmail(ec.AdminRecipients, subject, body); err != nil {
			a.Engine().Log("Email notification failed (" + event + "): " + err.Error())
		}
	}()
}

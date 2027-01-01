// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
	"sort"
	"strings"
	"sync"
	"time"
)

type EmailConfig struct {
	Enabled              bool     `json:"enabled"`
	Mode                 string   `json:"mode"` // "gmail_oauth" | "smtp"
	SenderName           string   `json:"sender_name,omitempty"`
	SenderEmail          string   `json:"sender_email,omitempty"`
	AdminRecipients      string   `json:"admin_recipients,omitempty"`
	GmailRefreshToken    string   `json:"gmail_refresh_token,omitempty"`
	SMTPHost             string   `json:"smtp_host,omitempty"`
	SMTPPort             int      `json:"smtp_port,omitempty"`
	SMTPUser             string   `json:"smtp_user,omitempty"`
	SMTPPassword         string   `json:"smtp_password,omitempty"`
	NotifyConsolePaired  bool     `json:"notify_console_paired"`
	NotifySaveBackup     bool     `json:"notify_save_backup"`
	NotifyNewUser        bool     `json:"notify_new_user"`
	NotifyErrors         bool     `json:"notify_errors"`
	NotifyDailyDigest    bool     `json:"notify_daily_digest"`
	NotifyWeeklyDigest   bool     `json:"notify_weekly_digest"`
	NotifyNewCountry     bool     `json:"notify_new_country"`
	NotifyAnonDownload   bool     `json:"notify_anon_download"`
	DailyTrafficAlertGB  int      `json:"daily_traffic_alert_gb"`
	AlertedCountries     []string `json:"alerted_countries,omitempty"`
	LastTrafficAlertDate string   `json:"last_traffic_alert_date,omitempty"`
	DigestHourUTC        int      `json:"digest_hour_utc"`
	LastDailySent        string   `json:"last_daily_sent,omitempty"`
	LastWeeklySent       string   `json:"last_weekly_sent,omitempty"`
}

var (
	errAlertMu   sync.Mutex
	errAlertLast = map[string]time.Time{}
	gmailSendMu  sync.Mutex
)

func parseEmailList(raw string) []string {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(part)
		if !strings.Contains(addr, "@") {
			continue
		}
		key := strings.ToLower(addr)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, addr)
	}
	return out
}

func effectiveAdminRecipientsFrom(c config.Config, ec EmailConfig) string {
	combined := strings.TrimSpace(c.Admin.Email)
	if extra := strings.TrimSpace(ec.AdminRecipients); extra != "" {
		if combined != "" {
			combined += "," + extra
		} else {
			combined = extra
		}
	}
	return strings.Join(parseEmailList(combined), ", ")
}

func (a *App) effectiveAdminRecipients(ec EmailConfig) string {
	return effectiveAdminRecipientsFrom(a.Config(), ec)
}

func emailInList(addr, list string) bool {
	target := strings.ToLower(strings.TrimSpace(addr))
	if target == "" {
		return false
	}
	for _, item := range parseEmailList(list) {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

func (a *App) emailConfigPath() string {
	return filepath.Join(a.Config().DataDir, "email.json")
}

func (a *App) loadEmailConfig() EmailConfig {
	ec := EmailConfig{
		Mode: "gmail_oauth", SenderName: "Playarr Server",
		SMTPHost: "smtp.gmail.com", SMTPPort: 587,
		NotifyConsolePaired: true, NotifySaveBackup: true, NotifyNewUser: true,
		NotifyErrors: true, NotifyDailyDigest: false, NotifyWeeklyDigest: false,
		DigestHourUTC: 20,
	}
	if b, err := os.ReadFile(a.emailConfigPath()); err == nil {
		_ = json.Unmarshal(b, &ec)
	}
	if ec.Mode != "smtp" {
		ec.Mode = "gmail_oauth"
	}
	if ec.SMTPPort <= 0 {
		ec.SMTPPort = 587
	}
	if ec.DigestHourUTC < 0 || ec.DigestHourUTC > 23 {
		ec.DigestHourUTC = 20
	}
	return ec
}

func (a *App) saveEmailConfig(ec EmailConfig) error {
	return storage.JSON(a.emailConfigPath(), ec)
}

func (a *App) emailRedirectURL(c config.Config) string {
	return strings.TrimRight(c.PublicURL, "/") + "/api/v1/email/google/callback"
}

func formatFromHeader(name, email string) string {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" {
		return email
	}
	enc := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(name)) + "?="
	return fmt.Sprintf("%s <%s>", enc, email)
}

func redactedEmailConfig(ec EmailConfig, redirectURL string, googleReady bool) map[string]any {
	return map[string]any{
		"enabled":                ec.Enabled,
		"mode":                   ec.Mode,
		"sender_name":            ec.SenderName,
		"sender_email":           ec.SenderEmail,
		"admin_recipients":       ec.AdminRecipients,
		"gmail_connected":        ec.GmailRefreshToken != "",
		"google_oauth_ready":     googleReady,
		"google_redirect_url":    redirectURL,
		"smtp_host":              ec.SMTPHost,
		"smtp_port":              ec.SMTPPort,
		"smtp_user":              ec.SMTPUser,
		"smtp_password_set":      ec.SMTPPassword != "",
		"notify_console_paired":  ec.NotifyConsolePaired,
		"notify_save_backup":     ec.NotifySaveBackup,
		"notify_new_user":        ec.NotifyNewUser,
		"notify_errors":          ec.NotifyErrors,
		"notify_daily_digest":    ec.NotifyDailyDigest,
		"notify_weekly_digest":   ec.NotifyWeeklyDigest,
		"notify_new_country":     ec.NotifyNewCountry,
		"notify_anon_download":   ec.NotifyAnonDownload,
		"daily_traffic_alert_gb": ec.DailyTrafficAlertGB,
		"digest_hour_utc":        ec.DigestHourUTC,
		"last_daily_sent":        ec.LastDailySent,
		"last_weekly_sent":       ec.LastWeeklySent,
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
		SenderName          string `json:"sender_name"`
		SenderEmail         string `json:"sender_email"`
		AdminRecipients     string `json:"admin_recipients"`
		SMTPHost            string `json:"smtp_host"`
		SMTPPort            int    `json:"smtp_port"`
		SMTPUser            string `json:"smtp_user"`
		SMTPPassword        string `json:"smtp_password"`
		NotifyConsolePaired bool   `json:"notify_console_paired"`
		NotifySaveBackup    bool   `json:"notify_save_backup"`
		NotifyNewUser       bool   `json:"notify_new_user"`
		NotifyErrors        bool   `json:"notify_errors"`
		NotifyDailyDigest   bool   `json:"notify_daily_digest"`
		NotifyWeeklyDigest  bool   `json:"notify_weekly_digest"`
		NotifyNewCountry    bool   `json:"notify_new_country"`
		NotifyAnonDownload  bool   `json:"notify_anon_download"`
		DailyTrafficAlertGB int    `json:"daily_traffic_alert_gb"`
		DigestHourUTC       int    `json:"digest_hour_utc"`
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
	ec.SenderName = strings.TrimSpace(b.SenderName)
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
	ec.NotifyErrors = b.NotifyErrors
	ec.NotifyDailyDigest = b.NotifyDailyDigest
	ec.NotifyWeeklyDigest = b.NotifyWeeklyDigest
	ec.NotifyNewCountry = b.NotifyNewCountry
	ec.NotifyAnonDownload = b.NotifyAnonDownload
	if b.DailyTrafficAlertGB >= 0 && b.DailyTrafficAlertGB <= 100000 {
		ec.DailyTrafficAlertGB = b.DailyTrafficAlertGB
	}
	if b.DigestHourUTC >= 0 && b.DigestHourUTC <= 23 {
		ec.DigestHourUTC = b.DigestHourUTC
	}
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
		Secure: isHTTPSRequest(r),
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
		if ec.AdminRecipients == "" && strings.TrimSpace(c.Admin.Email) == "" {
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

func buildMIMEMessage(fromHeader, to, subject, textBody, htmlBody string) []byte {
	subjEnc := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	var msg bytes.Buffer
	msg.WriteString("From: " + fromHeader + "\r\n")
	msg.WriteString("To: " + to + "\r\n")
	msg.WriteString("Subject: " + subjEnc + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")
	if strings.TrimSpace(htmlBody) == "" {
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		msg.WriteString(textBody)
		return msg.Bytes()
	}
	boundary := "playarr_mime_b_9f4e2a"
	msg.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
	msg.WriteString("--" + boundary + "\r\n")
	msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	msg.WriteString(base64.StdEncoding.EncodeToString([]byte(textBody)) + "\r\n\r\n")
	msg.WriteString("--" + boundary + "\r\n")
	msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	msg.WriteString(base64.StdEncoding.EncodeToString([]byte(htmlBody)) + "\r\n\r\n")
	msg.WriteString("--" + boundary + "--\r\n")
	return msg.Bytes()
}

func (a *App) sendEmailHTML(toList, subject, textBody, htmlBody string) error {
	c := a.Config()
	ec := a.loadEmailConfig()
	if !ec.Enabled {
		return errors.New("email notifications are disabled")
	}
	recipients := parseEmailList(toList)
	if len(recipients) == 0 {
		return errors.New("no valid email recipients configured")
	}
	fromAddr := ec.SenderEmail
	if fromAddr == "" {
		fromAddr = ec.SMTPUser
	}
	fromHeader := formatFromHeader(ec.SenderName, fromAddr)
	if ec.Mode == "smtp" {
		if ec.SMTPHost == "" || ec.SMTPUser == "" || ec.SMTPPassword == "" {
			return errors.New("SMTP host, user, and app password are required")
		}
		auth := smtp.PlainAuth("", ec.SMTPUser, ec.SMTPPassword, ec.SMTPHost)
		raw := buildMIMEMessage(fromHeader, strings.Join(recipients, ", "), subject, textBody, htmlBody)
		return smtp.SendMail(fmt.Sprintf("%s:%d", ec.SMTPHost, ec.SMTPPort), auth, fromAddr, recipients, raw)
	}
	if ec.GmailRefreshToken == "" || c.Users.GoogleClientID == "" || c.Users.GoogleClientSecret == "" {
		return errors.New("Gmail account is not connected via OAuth2")
	}
	form := url.Values{}
	form.Set("client_id", c.Users.GoogleClientID)
	form.Set("client_secret", c.Users.GoogleClientSecret)
	form.Set("refresh_token", ec.GmailRefreshToken)
	form.Set("grant_type", "refresh_token")

	gmailSendMu.Lock()
	defer gmailSendMu.Unlock()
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
	mimeBytes := buildMIMEMessage(fromHeader, strings.Join(recipients, ", "), subject, textBody, htmlBody)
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

func (a *App) buildTemplate(name string, live bool) (subject, textBody, htmlBody string) {
	switch name {
	case "activation":
		return renderActivationEmail("Demo Player", "demo@example.com", "ABCD-1234", "http://192.168.0.10:3000/confirm-code?email=demo%40example.com", "http://192.168.0.10:3000/confirm-code", 7)
	case "new_user":
		return renderNewUserEmail("Demo Player", "demo@example.com", "Google", 4)
	case "console_paired":
		return renderConsolePairedEmail("Living Room PS4", "PS4-A1B2C3D4", "Demo Player", "demo@example.com", 2, 3)
	case "daily_digest":
		if live {
			return renderDigestEmail(false, a.collectEmailStats(1))
		}
		return renderDigestEmail(false, sampleEmailStats(false))
	case "weekly_digest":
		if live {
			return renderDigestEmail(true, a.collectEmailStats(7))
		}
		return renderDigestEmail(true, sampleEmailStats(true))
	case "error_alert":
		return renderErrorAlertEmail("CLIENT ↔ SERVER", "Sample video stream error (HTTP 502)", "yt-dlp timed out while resolving sample trailer.", "goroutine 1 [running]:\nps4server/internal/server.videoPlay()")
	default:
		if live {
			return renderDigestEmail(false, a.collectEmailStats(1))
		}
		return renderDigestEmail(false, sampleEmailStats(false))
	}
}

func (a *App) emailPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	tpl := strings.TrimSpace(r.URL.Query().Get("template"))
	live := r.URL.Query().Get("live") == "1"
	subj, _, htmlBody := a.buildTemplate(tpl, live)
	jsonOut(w, 200, map[string]string{"template": tpl, "subject": subj, "html": htmlBody})
}

func (a *App) emailTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		To       string `json:"to"`
		Template string `json:"template"`
	}
	_ = decode(w, r, &b)
	ec := a.loadEmailConfig()
	to := strings.TrimSpace(b.To)
	if to == "" {
		to = a.effectiveAdminRecipients(ec)
	}
	if to == "" {
		to = ec.SenderEmail
	}
	subj, txt, htmlBody := a.buildTemplate(strings.TrimSpace(b.Template), false)
	if b.Template == "" || b.Template == "test" {
		subj = "Playarr Test Notification"
		txt = fmt.Sprintf("Hello from Playarr v%s!\n\nEmail notifications are working correctly via %s.", Version, ec.Mode)
		htmlBody = emailShell("Test Notification", "Your Playarr email channel is configured and working",
			fmt.Sprintf(`<p style="font-size:14px;color:#e2e8f0;line-height:1.6;">Hello from <strong>%s</strong>!<br><br>Emails are actively sending via <strong>%s</strong> from <code>%s</code>.</p>`,
				html.EscapeString(ec.SenderName), html.EscapeString(ec.Mode), html.EscapeString(ec.SenderEmail)))
	}
	if err := a.sendEmailHTML(to, subj, txt, htmlBody); err != nil {
		fail(w, 502, err.Error())
		return
	}
	jsonOut(w, 200, map[string]string{"status": "sent", "to": to, "template": b.Template})
}

func (a *App) collectEmailStats(days int) emailStats {
	c := a.Config()
	now := time.Now().UTC()
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	st := emailStats{
		PeriodLabel: fmt.Sprintf("%s → %s UTC", cutoff.Format("2006-01-02"), now.Format("2006-01-02")),
	}
	// Catalog counts & recently added packages
	for _, cat := range a.Engine().Catalogs(c) {
		for _, rec := range cat.Data {
			switch rec.Type {
			case "game":
				st.TotalGames++
			case "update":
				st.TotalUpdates++
			case "dlc":
				st.TotalDLC++
			}
			if rec.Release != "" {
				if ts, err := time.Parse("01-02-2006", rec.Release); err == nil && ts.After(cutoff) {
					st.AddedCount++
					if len(st.AddedNames) < 12 {
						st.AddedNames = append(st.AddedNames, rec.Name)
					}
				}
			}
		}
	}
	// Download history
	dlCounts := map[string]int{}
	buckets := make([]dayBucket, days)
	for i := 0; i < days; i++ {
		d := now.AddDate(0, 0, -(days - 1 - i))
		buckets[i] = dayBucket{Label: d.Format("Mon")}
	}
	var hist []map[string]string
	if b, err := os.ReadFile(filepath.Join(c.DataDir, "history.json")); err == nil {
		_ = json.Unmarshal(b, &hist)
	}
	for _, item := range hist {
		ts, err := time.Parse(time.RFC3339, item["time"])
		if err != nil || ts.Before(cutoff) {
			continue
		}
		st.DownloadsCount++
		p := filepath.Base(item["path"])
		dlCounts[p]++
		ageDays := int(now.Sub(ts).Hours() / 24)
		idx := days - 1 - ageDays
		if idx >= 0 && idx < len(buckets) {
			buckets[idx].Downloads++
		}
	}
	type kv struct {
		k string
		v int
	}
	var top []kv
	for k, v := range dlCounts {
		top = append(top, kv{k, v})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].v > top[j].v })
	for i := 0; i < len(top) && i < 8; i++ {
		st.TopDownloads = append(st.TopDownloads, fmt.Sprintf("%s — %dx", top[i].k, top[i].v))
	}
	// Users, Consoles, Saves
	a.mu.Lock()
	ust := a.loadUsersStore()
	for _, e := range a.videoLogs {
		if ts, err := time.Parse(time.RFC3339, e.Time); err == nil && ts.After(cutoff) {
			st.VideoRequests++
			if e.Status >= 400 || e.Error != "" {
				st.ErrorCount++
				if len(st.RecentErrors) < 8 {
					st.RecentErrors = append(st.RecentErrors, fmt.Sprintf("[VIDEO %d] %s: %s", e.Status, e.VideoID, e.Error))
				}
				ageDays := int(now.Sub(ts).Hours() / 24)
				idx := days - 1 - ageDays
				if idx >= 0 && idx < len(buckets) {
					buckets[idx].Errors++
				}
			}
		}
	}
	for _, e := range a.apiLogs {
		if ts, err := time.Parse(time.RFC3339, e.Time); err == nil && ts.After(cutoff) && e.Status >= 500 {
			st.ErrorCount++
			if len(st.RecentErrors) < 8 {
				st.RecentErrors = append(st.RecentErrors, fmt.Sprintf("[API %d] %s %s", e.Status, e.Method, e.Path))
			}
		}
	}
	a.mu.Unlock()
	st.TotalUsers = len(ust.Users) + 1
	st.TotalConsoles = len(ust.Devices)
	for _, u := range ust.Users {
		if ts, err := time.Parse(time.RFC3339, u.CreatedAt); err == nil && ts.After(cutoff) {
			st.NewUsers++
		}
	}
	for _, sv := range ust.Saves {
		if ts, err := time.Parse(time.RFC3339, sv.UploadedAt); err == nil && ts.After(cutoff) {
			st.SaveBackups++
		}
	}
	st.DailySeries = buckets
	return st
}

func (a *App) emailSchedulerTick(now time.Time) {
	utc := now.UTC()
	ec := a.loadEmailConfig()
	adminTo := a.effectiveAdminRecipients(ec)
	if !ec.Enabled || adminTo == "" || utc.Hour() < ec.DigestHourUTC {
		return
	}
	dayKey := utc.Format("2006-01-02")
	if ec.NotifyDailyDigest && ec.LastDailySent != dayKey {
		ec.LastDailySent = dayKey
		_ = a.saveEmailConfig(ec)
		go func() {
			subj, txt, htmlBody := renderDigestEmail(false, a.collectEmailStats(1))
			if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
				a.Engine().Log("Daily digest email failed: " + err.Error())
			}
		}()
	}
	if ec.NotifyWeeklyDigest && utc.Weekday() == time.Saturday && ec.LastWeeklySent != dayKey {
		ec.LastWeeklySent = dayKey
		_ = a.saveEmailConfig(ec)
		go func() {
			subj, txt, htmlBody := renderDigestEmail(true, a.collectEmailStats(7))
			if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
				a.Engine().Log("Weekly digest email failed: " + err.Error())
			}
		}()
	}
}

func (a *App) notifyErrorAlert(source, title, detail, stack string) {
	go func() {
		ec := a.loadEmailConfig()
		adminTo := a.effectiveAdminRecipients(ec)
		if !ec.Enabled || !ec.NotifyErrors || adminTo == "" {
			return
		}
		key := source + "|" + title
		errAlertMu.Lock()
		if last, ok := errAlertLast[key]; ok && time.Since(last) < 5*time.Minute {
			errAlertMu.Unlock()
			return
		}
		errAlertLast[key] = time.Now()
		errAlertMu.Unlock()
		subj, txt, htmlBody := renderErrorAlertEmail(source, title, detail, stack)
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Error alert email failed: " + err.Error())
		}
	}()
}

func (a *App) notifyNewUserEmail(name, email, provider string, totalUsers int) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled {
			a.Engine().Log("Email skipped (new_user): email notifications disabled")
			return
		}
		if !ec.NotifyNewUser {
			a.Engine().Log("Email skipped (new_user): notify_new_user is off")
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			a.Engine().Log("Email skipped (new_user -> admin): no administrator email configured (Settings -> General -> Security)")
			return
		}
		subj, txt, htmlBody := renderNewUserEmail(name, email, provider, totalUsers)
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (new_user -> admin " + adminTo + "): " + err.Error())
		} else {
			a.Engine().Log("Email sent (new_user -> admin " + adminTo + "): " + email)
		}
	}()
}

func (a *App) notifyConsolePairedEmail(deviceName, deviceID, userName, userEmail string, userCount, totalCount int) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled {
			a.Engine().Log("Email skipped (console_paired): email notifications disabled")
			return
		}
		if !ec.NotifyConsolePaired {
			a.Engine().Log("Email skipped (console_paired): notify_console_paired is off")
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			a.Engine().Log("Email skipped (console_paired -> admin): no administrator email configured (Settings -> General -> Security)")
		} else {
			subj, txt, htmlBody := renderConsolePairedEmail(deviceName, deviceID, userName, userEmail, userCount, totalCount)
			if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
				a.Engine().Log("Email FAILED (console_paired -> admin " + adminTo + "): " + err.Error())
			} else {
				a.Engine().Log("Email sent (console_paired -> admin " + adminTo + "): " + deviceID)
			}
		}
		if strings.Contains(userEmail, "@") && !emailInList(userEmail, adminTo) {
			uSubj, uTxt, uHTML := renderConsolePairedUserEmail(deviceName, deviceID, userName, userCount)
			if err := a.sendEmailHTML(userEmail, uSubj, uTxt, uHTML); err != nil {
				a.Engine().Log("Email FAILED (console_paired -> user " + userEmail + "): " + err.Error())
			} else {
				a.Engine().Log("Email sent (console_paired -> user " + userEmail + "): " + deviceID)
			}
		}
	}()
}

func (a *App) clientErrorReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	dev, hasDev := a.authDeviceBearer(r)
	if a.Config().Users.Enabled && !hasDev {
		fail(w, 401, "device token required")
		return
	}
	var b struct {
		DeviceID string `json:"device_id"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		Stack    string `json:"stack"`
	}
	if !decode(w, r, &b) {
		return
	}
	src := "CLIENT"
	if hasDev {
		src = "CLIENT " + dev.Name
	} else if b.DeviceID != "" {
		src = "CLIENT " + b.DeviceID
	}
	title := strings.TrimSpace(b.Title)
	if title == "" {
		title = "PS4 Client Error"
	}
	if hasDev {
		a.recordClientDevice(r, dev.ID, dev.Name, dev.Firmware, dev.AppVersion, dev.UserID, "", "", "", "", "error")
	} else if b.DeviceID != "" {
		a.recordClientDevice(r, b.DeviceID, "", "", "", "", "", "", "", "", "error")
	}
	a.notifyErrorAlert(src, title, b.Message, b.Stack)
	a.Engine().Log(fmt.Sprintf("[%s] %s: %s", src, title, b.Message))
	jsonOut(w, 200, map[string]string{"status": "recorded"})
}

func (a *App) notifyNewCountryEmail(cc, countryName, city, isp, ip string) {
	if cc == "" {
		return
	}
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled || !ec.NotifyNewCountry {
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			return
		}
		for _, prev := range ec.AlertedCountries {
			if strings.EqualFold(prev, cc) {
				return
			}
		}
		ec.AlertedCountries = append(ec.AlertedCountries, strings.ToUpper(cc))
		_ = a.saveEmailConfig(ec)
		label := strings.ToUpper(cc)
		if countryName != "" {
			label = countryName + " (" + strings.ToUpper(cc) + ")"
		}
		loc := label
		if city != "" {
			loc += " · " + city
		}
		if isp != "" {
			loc += " · " + isp
		}
		subj := fmt.Sprintf("Playarr Alert — New Country Connected: %s", label)
		txt := fmt.Sprintf("A client from a new country connected to your Playarr server.\nCountry/Location: %s\nIP: %s\n", loc, ip)
		htmlBody := fmt.Sprintf(`<div style="font-family:system-ui,sans-serif;background:#0b1120;color:#e2e8f0;padding:24px;border-radius:12px"><h2 style="margin:0 0 12px;color:#38bdf8">New Country Connected</h2><p><strong>Location:</strong> %s</p><p><strong>IP:</strong> <code>%s</code></p></div>`, html.EscapeString(loc), html.EscapeString(ip))
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (new_country -> admin): " + err.Error())
		}
	}()
}

func (a *App) notifyAnonDownloadEmail(ip, cc, city, isp, title, titleID, version string, bytesSent, avgBps int64) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled || !ec.NotifyAnonDownload {
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			return
		}
		key := "anon_dl|" + ip + "|" + titleID + "|" + title
		errAlertMu.Lock()
		if last, ok := errAlertLast[key]; ok && time.Since(last) < 10*time.Minute {
			errAlertMu.Unlock()
			return
		}
		errAlertLast[key] = time.Now()
		errAlertMu.Unlock()

		loc := ip
		if cc != "" {
			loc += " (" + cc
			if city != "" {
				loc += ", " + city
			}
			loc += ")"
		}
		if isp != "" {
			loc += " · " + isp
		}
		pkgLabel := title
		if pkgLabel == "" {
			pkgLabel = titleID
		}
		if version != "" {
			pkgLabel += " v" + version
		}
		spd := fmt.Sprintf("%.1f MB/s", float64(avgBps)/(1024*1024))
		subj := fmt.Sprintf("Playarr Alert — Anonymous Download: %s", pkgLabel)
		txt := fmt.Sprintf("An unlinked/anonymous client downloaded a package.\nGame: %s (%s)\nSize: %s (avg %s)\nClient: %s\n", pkgLabel, titleID, fmtHumanBytes(bytesSent), spd, loc)
		htmlBody := fmt.Sprintf(`<div style="font-family:system-ui,sans-serif;background:#0b1120;color:#e2e8f0;padding:24px;border-radius:12px"><h2 style="margin:0 0 12px;color:#fbbf24">Anonymous Package Download</h2><p><strong>Package:</strong> %s %s</p><p><strong>Transferred:</strong> %s (%s)</p><p><strong>Client:</strong> %s</p></div>`,
			html.EscapeString(pkgLabel), html.EscapeString(titleID), html.EscapeString(fmtHumanBytes(bytesSent)), html.EscapeString(spd), html.EscapeString(loc))
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (anon_download -> admin): " + err.Error())
		}
	}()
}

func (a *App) checkTrafficThresholdAlert(todayBytes int64) {
	go func() {
		ec := a.loadEmailConfig()
		if !ec.Enabled || ec.DailyTrafficAlertGB <= 0 {
			return
		}
		threshold := int64(ec.DailyTrafficAlertGB) * 1024 * 1024 * 1024
		if todayBytes < threshold {
			return
		}
		dayKey := time.Now().UTC().Format("2006-01-02")
		if ec.LastTrafficAlertDate == dayKey {
			return
		}
		adminTo := a.effectiveAdminRecipients(ec)
		if adminTo == "" {
			return
		}
		ec.LastTrafficAlertDate = dayKey
		_ = a.saveEmailConfig(ec)
		subj := fmt.Sprintf("Playarr Alert — Daily Traffic Exceeded %d GB", ec.DailyTrafficAlertGB)
		txt := fmt.Sprintf("Today's download traffic (%s UTC) reached %s, exceeding your configured threshold of %d GB.\n", dayKey, fmtHumanBytes(todayBytes), ec.DailyTrafficAlertGB)
		htmlBody := fmt.Sprintf(`<div style="font-family:system-ui,sans-serif;background:#0b1120;color:#e2e8f0;padding:24px;border-radius:12px"><h2 style="margin:0 0 12px;color:#f87171">Daily Traffic Threshold Exceeded</h2><p><strong>Date (UTC):</strong> %s</p><p><strong>Traffic today:</strong> %s (limit: %d GB)</p></div>`,
			html.EscapeString(dayKey), html.EscapeString(fmtHumanBytes(todayBytes)), ec.DailyTrafficAlertGB)
		if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
			a.Engine().Log("Email FAILED (traffic_threshold -> admin): " + err.Error())
		}
	}()
}

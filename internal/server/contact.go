// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	contactRateWindow = 10 * time.Minute
	contactRateMax    = 3
)

var (
	contactRateMu sync.Mutex
	contactRates  = map[string][]time.Time{}
)

func allowContactIP(ip string, now time.Time) bool {
	if ip == "" {
		ip = "unknown"
	}
	contactRateMu.Lock()
	defer contactRateMu.Unlock()
	cutoff := now.Add(-contactRateWindow)
	var kept []time.Time
	for _, ts := range contactRates[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= contactRateMax {
		contactRates[ip] = kept
		return false
	}
	contactRates[ip] = append(kept, now)
	return true
}

func (a *App) contactAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		Name          string `json:"name"`
		Email         string `json:"email"`
		Category      string `json:"category"`
		Message       string `json:"message"`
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
	msg := strings.TrimSpace(b.Message)
	if len(msg) < 10 {
		fail(w, 400, "message must be at least 10 characters")
		return
	}
	if len(msg) > 3000 {
		fail(w, 400, "message is too long (max 3000 characters)")
		return
	}
	name := strings.TrimSpace(b.Name)
	if len(name) > 80 {
		name = name[:80]
	}
	email := strings.TrimSpace(b.Email)
	if email != "" && (!strings.Contains(email, "@") || len(email) > 160) {
		fail(w, 400, "please enter a valid email address or leave it blank")
		return
	}
	cat := strings.ToLower(strings.TrimSpace(b.Category))
	catLabel := map[string]string{
		"suggestion":   "Suggestion",
		"bug":          "Bug Report",
		"get_involved": "Get Involved",
		"other":        "General Message",
	}[cat]
	if catLabel == "" {
		catLabel = "General Message"
	}
	ip := requestClientIP(r)
	if !allowContactIP(ip, time.Now().UTC()) {
		fail(w, 429, "too many messages sent recently; please wait a few minutes and try again")
		return
	}

	sender := "Anonymous visitor"
	if name != "" && email != "" {
		sender = name + " <" + email + ">"
	} else if name != "" {
		sender = name
	} else if email != "" {
		sender = email
	}

	ec := a.loadEmailConfig()
	adminTo := a.effectiveAdminRecipients(ec)
	a.Engine().Log(fmt.Sprintf("Contact [%s] from %s (IP %s): %s", catLabel, sender, ip, strings.ReplaceAll(msg, "\n", " ")))
	if !ec.Enabled || adminTo == "" {
		fail(w, 503, "email delivery is not configured on this server yet — please use GitHub Issues instead")
		return
	}

	subj := fmt.Sprintf("Playarr Contact [%s] — %s", catLabel, sender)
	txt := fmt.Sprintf("New message from Playarr Contact Form\nCategory: %s\nFrom: %s\nIP: %s\nTime (UTC): %s\n\n%s\n",
		catLabel, sender, ip, time.Now().UTC().Format("2006-01-02 15:04:05"), msg)
	htmlBody := fmt.Sprintf(
		`<div style="font-family:system-ui,sans-serif;background:#0b1120;color:#e2e8f0;padding:24px;border-radius:12px;max-width:640px">
		  <h2 style="margin:0 0 12px;color:#38bdf8">New Playarr Contact Message</h2>
		  <p style="margin:4px 0"><strong>Category:</strong> %s</p>
		  <p style="margin:4px 0"><strong>From:</strong> %s</p>
		  <p style="margin:4px 0"><strong>IP:</strong> <code>%s</code></p>
		  <hr style="border:0;border-top:1px solid #1e293b;margin:16px 0">
		  <pre style="white-space:pre-wrap;font-family:inherit;margin:0;color:#f1f5f9;line-height:1.55">%s</pre>
		</div>`,
		html.EscapeString(catLabel), html.EscapeString(sender), html.EscapeString(ip), html.EscapeString(msg),
	)
	if err := a.sendEmailHTML(adminTo, subj, txt, htmlBody); err != nil {
		a.Engine().Log("Email FAILED (contact -> admin): " + err.Error())
		fail(w, 502, "failed to send message right now — please try again later or open a GitHub issue")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}

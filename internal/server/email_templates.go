// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"fmt"
	"html"
	"strings"
	"time"
)

type dayBucket struct {
	Label     string
	Downloads int
	Errors    int
}

type emailStats struct {
	PeriodLabel    string
	TotalGames     int
	TotalUpdates   int
	TotalDLC       int
	AddedCount     int
	AddedNames     []string
	DownloadsCount int
	TopDownloads   []string
	VideoRequests  int
	SaveBackups    int
	NewUsers       int
	TotalUsers     int
	TotalConsoles  int
	ErrorCount     int
	RecentErrors   []string
	DailySeries    []dayBucket
}

func emailShell(title, subtitle, bodyHTML string) string {
	escTitle := html.EscapeString(title)
	escSub := html.EscapeString(subtitle)
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title></head>
<body style="margin:0;padding:0;background:#0a101d;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Arial,sans-serif;color:#e2e8f0;">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0a101d;padding:24px 12px;">
  <tr><td align="center">
    <table role="presentation" width="620" cellpadding="0" cellspacing="0" border="0" style="max-width:620px;width:100%%;background:#111a2b;border:1px solid #24334d;border-radius:14px;overflow:hidden;">
      <tr>
        <td style="background:linear-gradient(90deg,#0a1422 0%%,#163d63 100%%);border-bottom:2px solid #d4a857;padding:20px 26px;">
          <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
            <tr>
              <td style="font-size:22px;font-weight:800;color:#ffffff;letter-spacing:-0.02em;">Playarr</td>
              <td align="right" style="font-size:12px;color:rgba(255,255,255,0.86);font-weight:600;">v%s</td>
            </tr>
            <tr><td colspan="2" style="padding-top:8px;font-size:18px;font-weight:700;color:#ffffff;">%s</td></tr>
            <tr><td colspan="2" style="padding-top:3px;font-size:13px;color:rgba(255,255,255,0.86);">%s</td></tr>
          </table>
        </td>
      </tr>
      <tr><td style="padding:22px 26px;">%s</td></tr>
      <tr>
        <td style="padding:14px 26px;background:#0c1322;border-top:1px solid #1e293b;font-size:11px;color:#64748b;text-align:center;">
          Sent automatically by Playarr Game Library Server &middot; %s UTC
        </td>
      </tr>
    </table>
  </td></tr>
</table>
</body>
</html>`, escTitle, html.EscapeString(Version), escTitle, escSub, bodyHTML, time.Now().UTC().Format("2006-01-02 15:04"))
}

func kpiRowHTML(items [][3]string) string {
	var b strings.Builder
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 18px;"><tr>`)
	widthPct := 100 / len(items)
	for i, it := range items {
		pad := ""
		if i < len(items)-1 {
			pad = "padding-right:8px;"
		}
		b.WriteString(fmt.Sprintf(`<td width="%d%%" valign="top" style="%s">
  <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;">
    <tr><td style="padding:12px 14px;">
      <div style="font-size:22px;font-weight:800;color:%s;line-height:1.1;">%s</div>
      <div style="font-size:11px;color:#94a3b8;margin-top:4px;text-transform:uppercase;letter-spacing:0.04em;">%s</div>
    </td></tr>
  </table>
</td>`, widthPct, pad, it[2], html.EscapeString(it[0]), html.EscapeString(it[1])))
	}
	b.WriteString(`</tr></table>`)
	return b.String()
}

func horizontalBarHTML(label string, value, maxVal int, colorHex string) string {
	pct := 0
	if maxVal > 0 && value > 0 {
		pct = value * 100 / maxVal
		if pct < 4 {
			pct = 4
		}
	}
	return fmt.Sprintf(`<tr>
  <td width="130" style="padding:5px 10px 5px 0;font-size:12px;color:#cbd5e1;white-space:nowrap;">%s</td>
  <td style="padding:5px 0;">
    <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#1c2940;border-radius:99px;height:12px;">
      <tr>
        <td width="%d%%" style="background:%s;border-radius:99px;height:12px;font-size:1px;line-height:1px;">&nbsp;</td>
        <td style="font-size:1px;line-height:1px;">&nbsp;</td>
      </tr>
    </table>
  </td>
  <td width="44" align="right" style="padding:5px 0 5px 10px;font-size:12px;font-weight:700;color:#f8fafc;">%d</td>
</tr>`, html.EscapeString(label), pct, colorHex, value)
}

func verticalChartHTML(series []dayBucket) string {
	if len(series) == 0 {
		return ""
	}
	maxVal := 1
	for _, s := range series {
		if s.Downloads > maxVal {
			maxVal = s.Downloads
		}
		if s.Errors > maxVal {
			maxVal = s.Errors
		}
	}
	const maxPx = 76
	var cols strings.Builder
	cols.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;padding:12px 10px;margin:0 0 18px;"><tr>`)
	for _, s := range series {
		dlH := 4
		if s.Downloads > 0 {
			dlH = s.Downloads * maxPx / maxVal
			if dlH < 8 {
				dlH = 8
			}
		}
		errH := 0
		if s.Errors > 0 {
			errH = s.Errors * maxPx / maxVal
			if errH < 6 {
				errH = 6
			}
		}
		errCell := ""
		if errH > 0 {
			errCell = fmt.Sprintf(`<td width="10" valign="bottom" style="padding-left:2px;"><div style="width:10px;height:%dpx;background:#f87171;border-radius:3px 3px 0 0;font-size:1px;">&nbsp;</div></td>`, errH)
		}
		cols.WriteString(fmt.Sprintf(`<td align="center" valign="bottom" style="padding:0 4px;">
  <table role="presentation" cellpadding="0" cellspacing="0" border="0" align="center">
    <tr><td colspan="2" align="center" style="font-size:10px;color:#94a3b8;padding-bottom:4px;">%d</td></tr>
    <tr>
      <td width="14" valign="bottom"><div style="width:14px;height:%dpx;background:linear-gradient(180deg,#38bdf8,#d4a857);border-radius:4px 4px 0 0;font-size:1px;">&nbsp;</div></td>
      %s
    </tr>
    <tr><td colspan="2" align="center" style="font-size:10px;color:#cbd5e1;padding-top:6px;font-weight:600;">%s</td></tr>
  </table>
</td>`, s.Downloads, dlH, errCell, html.EscapeString(s.Label)))
	}
	cols.WriteString(`</tr></table>`)
	return cols.String()
}

func renderActivationEmail(name, email, code, confirmURL, manualURL string, daysLeft int) (subject, textBody, htmlBody string) {
	subject = "Welcome to Playarr — Activate your account"
	graceTxt := "Confirm within 7 days so your account stays active."
	if daysLeft > 0 && daysLeft < 7 {
		graceTxt = fmt.Sprintf("You have %d day(s) left in your grace period to confirm this account.", daysLeft)
	} else if daysLeft <= 0 {
		graceTxt = "Your grace period expired. Confirm your code now to reactivate your account."
	}
	textBody = fmt.Sprintf("Hello %s,\n\nActivate your Playarr account (%s):\nActivation Code: %s\nConfirm your code here: %s\n\n%s",
		name, email, code, confirmURL, graceTxt)
	inner := fmt.Sprintf(`<p style="font-size:14px;color:#e2e8f0;line-height:1.6;margin:0 0 14px;">Hello <strong>%s</strong>,</p>
<p style="font-size:13px;color:#cbd5e1;line-height:1.6;margin:0 0 18px;">%s</p>
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;margin:0 0 18px;">
  <tr><td align="center" style="padding:18px;">
    <div style="font-size:11px;color:#94a3b8;text-transform:uppercase;letter-spacing:0.08em;margin-bottom:6px;">Activation Code</div>
    <div style="font-size:28px;font-weight:800;letter-spacing:0.18em;color:#7ae5e0;font-family:ui-monospace,Menlo,monospace;">%s</div>
    <div style="padding-top:16px;">
      <a href="%s" style="display:inline-block;padding:11px 24px;background:linear-gradient(90deg,#d4a857,#e5be70);color:#070c14;font-weight:700;font-size:14px;text-decoration:none;border-radius:8px;">Confirm Code &amp; Activate</a>
    </div>
  </td></tr>
</table>
<p style="font-size:12px;color:#94a3b8;line-height:1.5;margin:0;">Enter the code above on the confirmation page: <a href="%s" style="color:#38bdf8;">%s</a>.</p>`,
		html.EscapeString(name), html.EscapeString(graceTxt), html.EscapeString(code),
		html.EscapeString(confirmURL), html.EscapeString(manualURL), html.EscapeString(manualURL))
	htmlBody = emailShell("Activate Your Account", "Confirm your email code for Playarr", inner)
	return subject, textBody, htmlBody
}

func renderNewUserEmail(name, email, provider string, totalUsers int) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("Playarr: New User Registered — %s", name)
	textBody = fmt.Sprintf("New user registered on Playarr.\n\nName: %s\nEmail: %s\nProvider: %s\nTotal users: %d", name, email, provider, totalUsers)
	inner := kpiRowHTML([][3]string{
		{fmt.Sprintf("%d", totalUsers), "Total Users", "#38bdf8"},
		{strings.ToUpper(provider), "Provider", "#4ade80"},
	}) + fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;">
  <tr><td style="padding:14px 16px;font-size:13px;line-height:1.8;color:#cbd5e1;">
    <div><strong style="color:#f8fafc;">Name:</strong> %s</div>
    <div><strong style="color:#f8fafc;">Email:</strong> %s</div>
    <div><strong style="color:#f8fafc;">Method:</strong> %s</div>
    <div><strong style="color:#f8fafc;">Time:</strong> %s UTC</div>
  </td></tr>
</table>`, html.EscapeString(name), html.EscapeString(email), html.EscapeString(provider), time.Now().UTC().Format("2006-01-02 15:04:05"))
	htmlBody = emailShell("New User Registered", "A new account joined your Playarr server", inner)
	return subject, textBody, htmlBody
}

func renderConsolePairedEmail(deviceName, deviceID, userName, userEmail string, userConsoleCount, totalConsoles int) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("Playarr: Console Activated — %s", deviceName)
	textBody = fmt.Sprintf("Console paired on Playarr.\n\nConsole: %s (%s)\nAccount: %s (%s)\nConsoles on this account: %d\nTotal consoles: %d",
		deviceName, deviceID, userName, userEmail, userConsoleCount, totalConsoles)
	inner := kpiRowHTML([][3]string{
		{fmt.Sprintf("%d", userConsoleCount), "Account Consoles", "#7ae5e0"},
		{fmt.Sprintf("%d", totalConsoles), "Server Total", "#38bdf8"},
	}) + fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;">
  <tr><td style="padding:14px 16px;font-size:13px;line-height:1.8;color:#cbd5e1;">
    <div><strong style="color:#f8fafc;">Console:</strong> %s</div>
    <div><strong style="color:#f8fafc;">Console ID:</strong> <code>%s</code></div>
    <div><strong style="color:#f8fafc;">Linked to:</strong> %s (%s)</div>
    <div><strong style="color:#f8fafc;">Summary:</strong> This account now has <strong>%d</strong> registered console(s).</div>
  </td></tr>
</table>`, html.EscapeString(deviceName), html.EscapeString(deviceID), html.EscapeString(userName), html.EscapeString(userEmail), userConsoleCount)
	htmlBody = emailShell("Console Activated", "A PS4 console was linked via /activate", inner)
	return subject, textBody, htmlBody
}

func renderConsolePairedUserEmail(deviceName, deviceID, userName string, userConsoleCount int) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("Playarr: Console Linked — %s", deviceName)
	textBody = fmt.Sprintf("Hello %s,\n\nYour PS4 console %s (%s) is now linked to your Playarr account.\nLinked consoles on your account: %d",
		userName, deviceName, deviceID, userConsoleCount)
	inner := kpiRowHTML([][3]string{
		{fmt.Sprintf("%d", userConsoleCount), "Your Consoles", "#7ae5e0"},
	}) + fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;">
  <tr><td style="padding:14px 16px;font-size:13px;line-height:1.8;color:#cbd5e1;">
    <div>Hello <strong style="color:#f8fafc;">%s</strong>,</div>
    <div>Your console <strong style="color:#f8fafc;">%s</strong> (<code>%s</code>) has been linked to your account.</div>
    <div>You now have <strong>%d</strong> console(s) linked to your Playarr profile.</div>
  </td></tr>
</table>`, html.EscapeString(userName), html.EscapeString(deviceName), html.EscapeString(deviceID), userConsoleCount)
	htmlBody = emailShell("Console Linked", "Your PS4 console is ready in Playarr", inner)
	return subject, textBody, htmlBody
}

func renderDigestEmail(weekly bool, st emailStats) (subject, textBody, htmlBody string) {
	kind := "Daily"
	if weekly {
		kind = "Weekly (Saturday)"
	}
	subject = fmt.Sprintf("Playarr %s Report — %d Downloads, %d New", kind, st.DownloadsCount, st.AddedCount)
	textBody = fmt.Sprintf("Playarr %s Report (%s)\nGames: %d | Updates: %d | DLC: %d\nAdded: %d | Downloads: %d | Videos: %d | Save Backups: %d | Errors: %d\nUsers: %d | Consoles: %d",
		kind, st.PeriodLabel, st.TotalGames, st.TotalUpdates, st.TotalDLC,
		st.AddedCount, st.DownloadsCount, st.VideoRequests, st.SaveBackups, st.ErrorCount,
		st.TotalUsers, st.TotalConsoles)

	var body strings.Builder
	body.WriteString(kpiRowHTML([][3]string{
		{fmt.Sprintf("%d", st.AddedCount), "New Packages", "#4ade80"},
		{fmt.Sprintf("%d", st.DownloadsCount), "Downloads", "#38bdf8"},
		{fmt.Sprintf("%d", st.SaveBackups), "Save Backups", "#a78bfa"},
		{fmt.Sprintf("%d", st.ErrorCount), "Errors", func() string {
			if st.ErrorCount > 0 {
				return "#f87171"
			}
			return "#4ade80"
		}()},
	}))

	// Library composition horizontal bars
	libMax := st.TotalGames
	if st.TotalUpdates > libMax {
		libMax = st.TotalUpdates
	}
	if st.TotalDLC > libMax {
		libMax = st.TotalDLC
	}
	if libMax < 1 {
		libMax = 1
	}
	body.WriteString(`<div style="font-size:12px;font-weight:700;color:#94a3b8;text-transform:uppercase;letter-spacing:0.06em;margin:4px 0 8px;">Library &amp; Activity</div>`)
	body.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;padding:12px 14px;margin:0 0 18px;">`)
	body.WriteString(horizontalBarHTML("Base Games", st.TotalGames, libMax, "#d4a857"))
	body.WriteString(horizontalBarHTML("Updates", st.TotalUpdates, libMax, "#38bdf8"))
	body.WriteString(horizontalBarHTML("DLC Add-ons", st.TotalDLC, libMax, "#a78bfa"))
	body.WriteString(horizontalBarHTML("Video Requests", st.VideoRequests, maxInt(st.VideoRequests, libMax), "#2dd4bf"))
	body.WriteString(horizontalBarHTML("Consoles Linked", st.TotalConsoles, maxInt(st.TotalConsoles, 5), "#fbbf24"))
	body.WriteString(`</table>`)

	// Weekly 7-day column chart (or multi-point activity chart)
	if len(st.DailySeries) > 0 {
		body.WriteString(`<div style="font-size:12px;font-weight:700;color:#94a3b8;text-transform:uppercase;letter-spacing:0.06em;margin:4px 0 8px;">Downloads Trend (Blue) &amp; Errors (Red)</div>`)
		body.WriteString(verticalChartHTML(st.DailySeries))
	}

	// Lists: Added, Top Downloads, Errors
	listSection := func(heading, accent string, items []string, empty string) {
		body.WriteString(fmt.Sprintf(`<div style="font-size:12px;font-weight:700;color:%s;text-transform:uppercase;letter-spacing:0.06em;margin:8px 0 6px;">%s</div>`, accent, html.EscapeString(heading)))
		body.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#0c1424;border:1px solid #1e2e4a;border-radius:10px;margin:0 0 14px;"><tr><td style="padding:10px 14px;font-size:12.5px;color:#cbd5e1;line-height:1.6;">`)
		if len(items) == 0 {
			body.WriteString(`<span style="color:#64748b;">` + html.EscapeString(empty) + `</span>`)
		} else {
			for _, it := range items {
				body.WriteString(`<div>&bull; ` + html.EscapeString(it) + `</div>`)
			}
		}
		body.WriteString(`</td></tr></table>`)
	}
	listSection("Added in Period", "#4ade80", st.AddedNames, "No new packages detected in this period.")
	listSection("Top Downloads", "#38bdf8", st.TopDownloads, "No package downloads recorded in this period.")
	if st.ErrorCount > 0 {
		listSection("Recent Errors", "#f87171", st.RecentErrors, "")
	}
	htmlBody = emailShell("Playarr "+kind+" Report", st.PeriodLabel, body.String())
	return subject, textBody, htmlBody
}

func renderErrorAlertEmail(source, title, detail, stack string) (subject, textBody, htmlBody string) {
	subject = fmt.Sprintf("Playarr [%s Error] %s", source, title)
	textBody = fmt.Sprintf("Playarr Error Alert\nSource: %s\nTitle: %s\nDetail: %s\n\n%s", source, title, detail, stack)
	stackHTML := ""
	if strings.TrimSpace(stack) != "" {
		if len(stack) > 2000 {
			stack = stack[:2000] + "\n..."
		}
		stackHTML = fmt.Sprintf(`<pre style="margin:12px 0 0;padding:12px;background:#070b14;border:1px solid #334155;border-radius:8px;color:#fca5a5;font:11px/1.45 ui-monospace,Menlo,monospace;white-space:pre-wrap;word-break:break-word;">%s</pre>`, html.EscapeString(stack))
	}
	inner := fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:#1c1218;border:1px solid #7f1d1d;border-radius:10px;">
  <tr><td style="padding:16px;">
    <span style="display:inline-block;padding:3px 10px;border-radius:99px;background:#dc2626;color:#fff;font-size:11px;font-weight:700;letter-spacing:0.05em;">%s</span>
    <div style="font-size:16px;font-weight:700;color:#fecaca;margin:10px 0 6px;">%s</div>
    <div style="font-size:13px;color:#e2e8f0;line-height:1.55;word-break:break-word;">%s</div>
    %s
  </td></tr>
</table>`, html.EscapeString(source), html.EscapeString(title), html.EscapeString(detail), stackHTML)
	htmlBody = emailShell("System Error Alert", "An error was reported by "+source, inner)
	return subject, textBody, htmlBody
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func sampleEmailStats(weekly bool) emailStats {
	series := []dayBucket{
		{Label: "Sun", Downloads: 3, Errors: 0},
		{Label: "Mon", Downloads: 6, Errors: 1},
		{Label: "Tue", Downloads: 2, Errors: 0},
		{Label: "Wed", Downloads: 8, Errors: 0},
		{Label: "Thu", Downloads: 5, Errors: 2},
		{Label: "Fri", Downloads: 9, Errors: 0},
		{Label: "Sat", Downloads: 7, Errors: 0},
	}
	if !weekly {
		series = series[len(series)-1:]
	}
	label := time.Now().UTC().Format("2006-01-02") + " (Preview)"
	if weekly {
		label = "Saturday Weekly Digest (Preview)"
	}
	return emailStats{
		PeriodLabel:    label,
		TotalGames:     34,
		TotalUpdates:   32,
		TotalDLC:       29,
		AddedCount:     3,
		AddedNames:     []string{"God of War Ragnarök (v05.01 Update)", "Assassin's Creed Mirage (Base)", "Kena: Bridge of Spirits (RUS Voice)"},
		DownloadsCount: 14,
		TopDownloads:   []string{"Red Dead Redemption 2 — 3x", "God of War Ragnarök — 2x", "Horizon Forbidden West — 2x"},
		VideoRequests:  27,
		SaveBackups:    5,
		NewUsers:       2,
		TotalUsers:     4,
		TotalConsoles:  2,
		ErrorCount:     1,
		RecentErrors:   []string{"[VIDEO] yt-dlp timeout on sample trailer"},
		DailySeries:    series,
	}
}

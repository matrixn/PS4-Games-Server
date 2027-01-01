// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxClientRecords   = 2000
	maxDownloadsPerIP  = 20
	minTrackedDownload = 64 * 1024 // Skip 4-byte Range probes and tiny errors.
	clientFlushPeriod  = 15 * time.Second
	clientOnlineWindow = 5 * time.Minute
)

// ClientDownloadRecord captures a single game/update/DLC/PKG transfer for an IP.
type ClientDownloadRecord struct {
	Title       string `json:"title"`
	TitleID     string `json:"title_id,omitempty"`
	Type        string `json:"type,omitempty"` // "game" | "update" | "dlc" | "client_pkg"
	Version     string `json:"version,omitempty"`
	Bytes       int64  `json:"bytes"`
	TotalSize   int64  `json:"total_size,omitempty"`
	DurationMs  int64  `json:"duration_ms"`
	AvgSpeedBps int64  `json:"avg_speed_bps"`
	Completed   bool   `json:"completed"`
	At          string `json:"at"`
}

// ActiveDownload tracks an in-flight /pkg/ transfer for real-time speed display.
type ActiveDownload struct {
	id         uint64
	IP         string
	Country    string
	UserName   string
	UserEmail  string
	DeviceName string
	Title      string
	TitleID    string
	Type       string
	Version    string
	TotalSize  int64
	StartedAt  time.Time
	BytesSent  atomic.Int64
}

type countingResponseWriter struct {
	http.ResponseWriter
	bytes  *atomic.Int64
	status int
}

func (w *countingResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 && w.bytes != nil {
		w.bytes.Add(int64(n))
	}
	return n, err
}

func (w *countingResponseWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (w *countingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// ClientRecord stores persistent connection history for a single client IP.
type ClientRecord struct {
	IP               string                 `json:"ip"`
	Alias            string                 `json:"alias,omitempty"`
	Country          string                 `json:"country,omitempty"`
	City             string                 `json:"city,omitempty"`
	ISP              string                 `json:"isp,omitempty"`
	Lat              float64                `json:"lat,omitempty"`
	Lon              float64                `json:"lon,omitempty"`
	FirstSeen        string                 `json:"first_seen"`
	LastSeen         string                 `json:"last_seen"`
	RequestCount     int64                  `json:"request_count"`
	LastPath         string                 `json:"last_path,omitempty"`
	UserAgent        string                 `json:"user_agent,omitempty"`
	IsPS4App         bool                   `json:"is_ps4_app"`
	LAN              bool                   `json:"lan"`
	DeviceID         string                 `json:"device_id,omitempty"`
	DeviceName       string                 `json:"device_name,omitempty"`
	Firmware         string                 `json:"firmware,omitempty"`
	AppVersion       string                 `json:"app_version,omitempty"`
	UserID           string                 `json:"user_id,omitempty"`
	UserEmail        string                 `json:"user_email,omitempty"`
	UserName         string                 `json:"user_name,omitempty"`
	UserRole         string                 `json:"user_role,omitempty"`
	UserProvider     string                 `json:"user_provider,omitempty"`
	LastLoginAt      string                 `json:"last_login_at,omitempty"`
	Actions          []string               `json:"actions,omitempty"`
	TotalDownloaded  int64                  `json:"total_downloaded_bytes,omitempty"`
	LastSpeedBps     int64                  `json:"last_speed_bps,omitempty"`
	PeakSpeedBps     int64                  `json:"peak_speed_bps,omitempty"`
	Downloads        []ClientDownloadRecord `json:"downloads,omitempty"`
	Paired           bool                   `json:"paired"`
	Online           bool                   `json:"online"`
	ActivationStatus string                 `json:"activation_status,omitempty"` // "activated" | "other_user" | "not_activated" | "anonymous"
}

func requestClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		for _, part := range strings.Split(xff, ",") {
			raw := strings.TrimSpace(part)
			if ip := net.ParseIP(raw); ip != nil {
				return ip.String()
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := net.ParseIP(xri); ip != nil {
			return ip.String()
		}
	}
	return clientRemoteIP(r.RemoteAddr)
}

func isPrivateOrLANIP(raw string) bool {
	ip := net.ParseIP(raw)
	if ip == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

func isPS4ClientUA(ua string) bool {
	l := strings.ToLower(ua)
	return strings.Contains(l, "ps4-games-installer") || strings.Contains(l, "playarr") || strings.Contains(l, "playstation 4")
}

func classifyClientRequest(p, ua string) (track bool, ps4Hint bool, action string) {
	switch {
	case strings.HasPrefix(p, "/api/v1/console/sync"):
		return true, true, "sync"
	case strings.HasPrefix(p, "/api/v1/client/error"):
		return true, true, "error"
	case strings.HasPrefix(p, "/api/v1/client/release"):
		return true, true, "update_check"
	case strings.HasPrefix(p, "/api/v1/device/code"), strings.HasPrefix(p, "/api/v1/device/poll"):
		return true, true, "pair_req"
	case strings.HasPrefix(p, "/downloads/playarr-client"):
		return true, false, "client_pkg"
	case strings.HasPrefix(p, "/downloads/Playarr.self"):
		return true, true, "self_update"
	case strings.HasPrefix(p, "/feeds/"):
		return true, isPS4ClientUA(ua), "feed"
	case strings.HasPrefix(p, "/pkg/"):
		return true, isPS4ClientUA(ua), "pkg"
	case strings.HasPrefix(p, "/video/"):
		return true, isPS4ClientUA(ua), "video"
	case p == "/guide":
		return true, false, "guide"
	case p == "/api/v1/device/activate":
		return true, false, "activate"
	}
	if isPS4ClientUA(ua) {
		return true, true, "app"
	}
	return false, false, ""
}

func appendActionUnique(list []string, action string) []string {
	if action == "" {
		return list
	}
	for _, existing := range list {
		if existing == action {
			return list
		}
	}
	if len(list) >= 12 {
		return list
	}
	return append(list, action)
}

func (a *App) clientsFilePath() string {
	return filepath.Join(a.initial.DataDir, "clients.json")
}

func (a *App) loadClientsLocked() {
	if a.clientsLoaded {
		return
	}
	a.clientsLoaded = true
	a.clients = map[string]*ClientRecord{}
	b, err := os.ReadFile(a.clientsFilePath())
	if err != nil {
		return
	}
	var list []ClientRecord
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for i := range list {
		rec := list[i]
		if rec.IP == "" {
			continue
		}
		copyRec := rec
		a.clients[rec.IP] = &copyRec
	}
}

func (a *App) saveClientsLocked() {
	list := make([]ClientRecord, 0, len(a.clients))
	for _, rec := range a.clients {
		list = append(list, *rec)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].LastSeen > list[j].LastSeen
	})
	if len(list) > maxClientRecords {
		list = list[:maxClientRecords]
		trimmed := make(map[string]*ClientRecord, len(list))
		for i := range list {
			c := list[i]
			trimmed[c.IP] = &c
		}
		a.clients = trimmed
	}
	if err := storage.JSON(a.clientsFilePath(), list); err == nil {
		a.clientsDirty = false
		a.clientsLastSave = time.Now()
	}
}

func (a *App) flushClients() {
	a.clientsWG.Wait()
	a.clientsMu.Lock()
	defer a.clientsMu.Unlock()
	if a.clientsLoaded && a.clientsDirty {
		a.saveClientsLocked()
	}
}

func (a *App) maybeResolveClientCountry(ip, cfHeader string) {
	if ip == "" || isPrivateOrLANIP(ip) {
		return
	}
	if cf := strings.ToUpper(strings.TrimSpace(cfHeader)); len(cf) == 2 && cf != "XX" && cf != "T1" {
		var isNew bool
		a.clientsMu.Lock()
		a.loadClientsLocked()
		if rec, ok := a.clients[ip]; ok && rec.Country != cf {
			isNew = !a.hasCountryLocked(cf, ip)
			rec.Country = cf
			a.clientsDirty = true
		}
		a.clientsMu.Unlock()
		if isNew {
			a.notifyNewCountryEmail(cf, "", "", "", ip)
		}
	}
	if a.ctx == nil || a.ctx.Err() != nil {
		return
	}
	a.clientsMu.Lock()
	if a.geoInflight == nil {
		a.geoInflight = map[string]bool{}
	}
	if a.geoInflight[ip] {
		a.clientsMu.Unlock()
		return
	}
	if rec, ok := a.clients[ip]; ok && rec.Country != "" && rec.City != "" && (rec.Lat != 0 || rec.Lon != 0) {
		a.clientsMu.Unlock()
		return
	}
	a.geoInflight[ip] = true
	a.clientsMu.Unlock()

	a.clientsWG.Add(1)
	go func() {
		defer a.clientsWG.Done()
		defer func() {
			a.clientsMu.Lock()
			delete(a.geoInflight, ip)
			a.clientsMu.Unlock()
		}()
		info, ok := a.resolveIPGeoPersistent(a.ctx, ip, false)
		if !ok || a.ctx.Err() != nil {
			return
		}
		var isNew bool
		a.clientsMu.Lock()
		a.loadClientsLocked()
		if rec, exists := a.clients[ip]; exists {
			if rec.Country == "" {
				isNew = !a.hasCountryLocked(info.Country, ip)
				rec.Country = info.Country
			}
			if rec.City == "" && info.City != "" {
				rec.City = info.City
			}
			if rec.ISP == "" && info.ISP != "" {
				rec.ISP = info.ISP
			}
			if rec.Lat == 0 && rec.Lon == 0 && (info.Lat != 0 || info.Lon != 0) {
				rec.Lat = info.Lat
				rec.Lon = info.Lon
			}
			a.clientsDirty = true
			a.saveClientsLocked()
		}
		a.clientsMu.Unlock()
		if isNew {
			a.notifyNewCountryEmail(info.Country, info.CountryName, info.City, info.ISP, ip)
		}
	}()
}

func (a *App) startActiveDownload(r *http.Request, title, titleID, pkgType, version string, totalSize int64) (*ActiveDownload, func()) {
	ip := requestClientIP(r)
	if ip == "" || r.Method != "GET" {
		return nil, func() {}
	}
	uid, uemail, uname, _, _, hasUser := a.peekSessionUser(r)
	if title == "" {
		title = filepath.Base(r.URL.Path)
	}
	ad := &ActiveDownload{
		IP:        ip,
		Title:     title,
		TitleID:   titleID,
		Type:      pkgType,
		Version:   version,
		TotalSize: totalSize,
		StartedAt: time.Now(),
	}
	if hasUser {
		ad.UserName = uname
		ad.UserEmail = uemail
		if ad.UserName == "" {
			ad.UserName = uid
		}
	}
	a.clientsMu.Lock()
	a.loadClientsLocked()
	a.nextDownloadID++
	ad.id = a.nextDownloadID
	if a.activeDownloads == nil {
		a.activeDownloads = map[uint64]*ActiveDownload{}
	}
	if rec, ok := a.clients[ip]; ok {
		ad.Country = rec.Country
		ad.DeviceName = rec.DeviceName
		if ad.UserEmail == "" {
			ad.UserEmail = rec.UserEmail
		}
		if ad.UserName == "" {
			ad.UserName = rec.UserName
		}
	}
	a.activeDownloads[ad.id] = ad
	a.clientsMu.Unlock()

	finish := func() {
		bytesSent := ad.BytesSent.Load()
		dur := time.Since(ad.StartedAt)
		durMs := dur.Milliseconds()
		if durMs < 1 {
			durMs = 1
		}
		a.clientsMu.Lock()
		delete(a.activeDownloads, ad.id)
		if bytesSent >= minTrackedDownload {
			a.loadClientsLocked()
			nowStr := time.Now().UTC().Format(time.RFC3339)
			rec, ok := a.clients[ip]
			if !ok {
				rec = &ClientRecord{
					IP:        ip,
					FirstSeen: nowStr,
					LAN:       isPrivateOrLANIP(ip),
				}
				a.clients[ip] = rec
			}
			avgBps := int64(float64(bytesSent) / dur.Seconds())
			if avgBps < 0 || dur.Seconds() < 0.001 {
				avgBps = bytesSent * 1000 / durMs
			}
			completed := totalSize > 0 && bytesSent >= (totalSize*98)/100
			dl := ClientDownloadRecord{
				Title:       title,
				TitleID:     titleID,
				Type:        pkgType,
				Version:     version,
				Bytes:       bytesSent,
				TotalSize:   totalSize,
				DurationMs:  durMs,
				AvgSpeedBps: avgBps,
				Completed:   completed,
				At:          nowStr,
			}
			rec.TotalDownloaded += bytesSent
			rec.LastSpeedBps = avgBps
			if avgBps > rec.PeakSpeedBps {
				rec.PeakSpeedBps = avgBps
			}
			rec.LastSeen = nowStr
			rec.Actions = appendActionUnique(rec.Actions, "pkg")
			a.loadDownloadHistoryLocked()
			rec.Downloads = append([]ClientDownloadRecord{dl}, rec.Downloads...)
			if len(rec.Downloads) > maxDownloadsPerIP {
				rec.Downloads = rec.Downloads[:maxDownloadsPerIP]
			}
			a.clientsDirty = true
			a.saveClientsLocked()
			todayBytes := a.appendGlobalDownloadLocked(GlobalDownloadEntry{
				At:          nowStr,
				IP:          ip,
				Alias:       rec.Alias,
				Country:     rec.Country,
				City:        rec.City,
				ISP:         rec.ISP,
				UserID:      rec.UserID,
				UserName:    rec.UserName,
				UserEmail:   rec.UserEmail,
				DeviceID:    rec.DeviceID,
				DeviceName:  rec.DeviceName,
				IsPS4App:    rec.IsPS4App,
				Title:       title,
				TitleID:     titleID,
				Type:        pkgType,
				Version:     version,
				Bytes:       bytesSent,
				TotalSize:   totalSize,
				DurationMs:  durMs,
				AvgSpeedBps: avgBps,
				Completed:   completed,
			})
			isAnon := rec.UserID == ""
			cc := rec.Country
			city := rec.City
			isp := rec.ISP
			a.clientsMu.Unlock()
			if isAnon {
				a.notifyAnonDownloadEmail(ip, cc, city, isp, title, titleID, version, bytesSent, avgBps)
			}
			a.checkTrafficThresholdAlert(todayBytes)
			return
		}
		a.clientsMu.Unlock()
	}
	return ad, finish
}

func (a *App) peekSessionUser(r *http.Request) (userID, email, name, role, provider string, ok bool) {
	c, err := r.Cookie("ps4_session")
	if err != nil || c.Value == "" {
		return
	}
	a.mu.Lock()
	s, exists := a.sessions[c.Value]
	a.mu.Unlock()
	if !exists || s.Setup || time.Now().After(s.Expires) {
		return
	}
	if s.UserID == "" && s.Email == "" && s.Role != "admin" {
		return
	}
	userID = s.UserID
	if userID == "" {
		userID = "admin"
	}
	return userID, s.Email, s.Name, s.Role, s.Provider, true
}

func (a *App) recordClientHit(r *http.Request) {
	p := r.URL.Path
	ua := strings.TrimSpace(r.UserAgent())
	track, ps4Hint, action := classifyClientRequest(p, ua)
	if !track {
		return
	}
	ip := requestClientIP(r)
	if ip == "" {
		return
	}
	if len(ua) > 160 {
		ua = ua[:160]
	}
	lastPath := p
	if len(lastPath) > 120 {
		lastPath = lastPath[:120]
	}
	// Safely peek cookie session BEFORE acquiring clientsMu (lock order: a.mu -> clientsMu).
	uid, uemail, uname, urole, uprov, hasUser := a.peekSessionUser(r)

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	a.clientsMu.Lock()
	a.loadClientsLocked()
	rec, exists := a.clients[ip]
	isNew := !exists
	if !exists {
		rec = &ClientRecord{
			IP:        ip,
			FirstSeen: nowStr,
			LAN:       isPrivateOrLANIP(ip),
		}
		a.clients[ip] = rec
	}
	rec.LastSeen = nowStr
	rec.RequestCount++
	rec.LastPath = lastPath
	if ua != "" {
		rec.UserAgent = ua
	}
	if ps4Hint {
		rec.IsPS4App = true
	}
	if hasUser {
		rec.UserID = uid
		if uemail != "" {
			rec.UserEmail = uemail
		}
		if uname != "" {
			rec.UserName = uname
		}
		if urole != "" {
			rec.UserRole = urole
		}
		if uprov != "" {
			rec.UserProvider = uprov
		}
	}
	beforeLen := len(rec.Actions)
	rec.Actions = appendActionUnique(rec.Actions, action)
	actionAdded := len(rec.Actions) != beforeLen
	needCountry := rec.Country == "" && !rec.LAN

	a.clientsDirty = true
	if isNew || actionAdded || now.Sub(a.clientsLastSave) >= clientFlushPeriod {
		a.saveClientsLocked()
	}
	a.clientsMu.Unlock()

	if needCountry {
		a.maybeResolveClientCountry(ip, r.Header.Get("CF-IPCountry"))
	}
}

// recordClientUser links a web/OAuth login directly to the requester's IP.
func (a *App) recordClientUser(r *http.Request, userID, email, name, role, provider string, isLogin bool) {
	ip := requestClientIP(r)
	if ip == "" {
		return
	}
	if userID == "" {
		userID = "admin"
	}
	ua := strings.TrimSpace(r.UserAgent())
	if len(ua) > 160 {
		ua = ua[:160]
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)

	a.clientsMu.Lock()
	a.loadClientsLocked()
	rec, exists := a.clients[ip]
	if !exists {
		rec = &ClientRecord{
			IP:        ip,
			FirstSeen: nowStr,
			LAN:       isPrivateOrLANIP(ip),
		}
		a.clients[ip] = rec
	}
	rec.LastSeen = nowStr
	if ua != "" {
		rec.UserAgent = ua
	}
	rec.UserID = userID
	if email != "" {
		rec.UserEmail = email
	}
	if name != "" {
		rec.UserName = name
	}
	if role != "" {
		rec.UserRole = role
	}
	if provider != "" {
		rec.UserProvider = provider
	}
	if isLogin {
		rec.LastLoginAt = nowStr
		rec.RequestCount++
		rec.LastPath = r.URL.Path
		rec.Actions = appendActionUnique(rec.Actions, "login")
	}
	needCountry := rec.Country == "" && !rec.LAN
	a.clientsDirty = true
	a.saveClientsLocked()
	a.clientsMu.Unlock()

	if needCountry {
		a.maybeResolveClientCountry(ip, r.Header.Get("CF-IPCountry"))
	}
}

func (a *App) recordClientDevice(r *http.Request, deviceID, deviceName, firmware, appVersion, userID, userEmail, userName, userRole, userProvider, action string) {
	ip := requestClientIP(r)
	if ip == "" {
		return
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	a.clientsMu.Lock()
	a.loadClientsLocked()
	rec, exists := a.clients[ip]
	if !exists {
		rec = &ClientRecord{
			IP:        ip,
			FirstSeen: nowStr,
			LAN:       isPrivateOrLANIP(ip),
		}
		a.clients[ip] = rec
	}
	rec.LastSeen = nowStr
	rec.IsPS4App = true
	if deviceID != "" {
		rec.DeviceID = deviceID
	}
	if deviceName != "" {
		rec.DeviceName = deviceName
	}
	if firmware != "" {
		rec.Firmware = firmware
	}
	if appVersion != "" {
		rec.AppVersion = appVersion
	}
	if userID != "" {
		rec.UserID = userID
	}
	if userEmail != "" {
		rec.UserEmail = userEmail
	}
	if userName != "" {
		rec.UserName = userName
	}
	if userRole != "" {
		rec.UserRole = userRole
	}
	if userProvider != "" {
		rec.UserProvider = userProvider
	}
	rec.Actions = appendActionUnique(rec.Actions, action)
	needCountry := rec.Country == "" && !rec.LAN
	a.clientsDirty = true
	a.saveClientsLocked()
	a.clientsMu.Unlock()

	if needCountry {
		a.maybeResolveClientCountry(ip, r.Header.Get("CF-IPCountry"))
	}
}

func hasAction(actions []string, target string) bool {
	for _, a := range actions {
		if a == target {
			return true
		}
	}
	return false
}

func isRecentISO(iso string, now time.Time, window time.Duration) bool {
	if iso == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return false
	}
	diff := now.Sub(t)
	return diff >= -time.Minute && diff <= window
}

func (a *App) touchOnlineUser(userID string) {
	if userID == "" {
		userID = "admin"
	}
	now := time.Now().UTC()
	a.mu.Lock()
	if a.onlineUsers == nil {
		a.onlineUsers = map[string]time.Time{}
	}
	a.onlineUsers[userID] = now
	cutoff := now.Add(-clientOnlineWindow)
	for k, ts := range a.onlineUsers {
		if ts.Before(cutoff) {
			delete(a.onlineUsers, k)
		}
	}
	a.mu.Unlock()
}

func (a *App) touchClientWebPresence(r *http.Request, uid, uemail, uname, urole, uprov string) {
	ip := requestClientIP(r)
	if ip == "" {
		return
	}
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	a.clientsMu.Lock()
	a.loadClientsLocked()
	rec, exists := a.clients[ip]
	if !exists {
		rec = &ClientRecord{
			IP:        ip,
			FirstSeen: nowStr,
			LAN:       isPrivateOrLANIP(ip),
		}
		a.clients[ip] = rec
	}
	rec.LastSeen = nowStr
	rec.UserID = uid
	if uemail != "" {
		rec.UserEmail = uemail
	}
	if uname != "" {
		rec.UserName = uname
	}
	if urole != "" {
		rec.UserRole = urole
	}
	if uprov != "" {
		rec.UserProvider = uprov
	}
	needCountry := rec.Country == "" && !rec.LAN
	a.clientsDirty = true
	if now.Sub(a.clientsLastSave) >= clientFlushPeriod {
		a.saveClientsLocked()
	}
	a.clientsMu.Unlock()
	if needCountry {
		a.maybeResolveClientCountry(ip, r.Header.Get("CF-IPCountry"))
	}
}

func (a *App) computeOnlineCounts() (onlineWeb, onlinePS4, onlineIPs, onlineTotal int) {
	now := time.Now().UTC()
	cutoff := now.Add(-clientOnlineWindow)

	a.mu.Lock()
	st := a.loadUsersStore()
	webSet := map[string]bool{}
	for k, ts := range a.onlineUsers {
		if !ts.Before(cutoff) {
			webSet[k] = true
		} else {
			delete(a.onlineUsers, k)
		}
	}
	a.mu.Unlock()

	ps4Set := map[string]bool{}
	for _, d := range st.Devices {
		if isRecentISO(d.LastSeen, now, clientOnlineWindow) {
			ps4Set["dev:"+d.ID] = true
		}
	}

	a.clientsMu.Lock()
	a.loadClientsLocked()
	activeIPs := map[string]bool{}
	for _, ad := range a.activeDownloads {
		if ad.IP != "" {
			activeIPs[ad.IP] = true
		}
	}
	for _, rec := range a.clients {
		online := activeIPs[rec.IP] || isRecentISO(rec.LastSeen, now, clientOnlineWindow)
		if !online {
			continue
		}
		onlineIPs++
		if rec.IsPS4App {
			if rec.DeviceID != "" {
				ps4Set["dev:"+rec.DeviceID] = true
			} else {
				ps4Set["ip:"+rec.IP] = true
			}
		} else if rec.UserID != "" {
			webSet[rec.UserID] = true
		}
	}
	a.clientsMu.Unlock()

	onlineWeb = len(webSet)
	onlinePS4 = len(ps4Set)
	onlineTotal = onlineWeb + onlinePS4
	return onlineWeb, onlinePS4, onlineIPs, onlineTotal
}

// presenceAPI returns public aggregate online counts (web users + PS4 console app clients)
// without exposing any IPs, emails, or account identifiers.
func (a *App) presenceAPI(w http.ResponseWriter, r *http.Request) {
	if uid, uemail, uname, urole, uprov, ok := a.peekSessionUser(r); ok {
		a.touchOnlineUser(uid)
		a.touchClientWebPresence(r, uid, uemail, uname, urole, uprov)
	}
	onlineWeb, onlinePS4, onlineIPs, onlineTotal := a.computeOnlineCounts()
	jsonOut(w, 200, map[string]any{
		"online_window_sec": int(clientOnlineWindow.Seconds()),
		"online_web":        onlineWeb,
		"online_ps4":        onlinePS4,
		"online_ips":        onlineIPs,
		"online_total":      onlineTotal,
	})
}

func (a *App) clientsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "DELETE" {
		targetIP := strings.TrimSpace(r.URL.Query().Get("ip"))
		clearAll := r.URL.Query().Get("all") == "1"
		a.clientsMu.Lock()
		a.loadClientsLocked()
		if clearAll {
			a.clients = map[string]*ClientRecord{}
			a.clientsDirty = true
			a.saveClientsLocked()
		} else if targetIP != "" {
			if _, ok := a.clients[targetIP]; ok {
				delete(a.clients, targetIP)
				a.clientsDirty = true
				a.saveClientsLocked()
			}
		} else {
			a.clientsMu.Unlock()
			fail(w, 400, "ip or all=1 required")
			return
		}
		a.clientsMu.Unlock()
		jsonOut(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method != "GET" {
		fail(w, 405, "GET or DELETE required")
		return
	}

	// Snapshot users + paired devices for enrichment and grouping.
	a.mu.Lock()
	st := a.loadUsersStore()
	adminEmail := a.cfg.Admin.Email
	adminUser := a.cfg.Admin.Username
	a.mu.Unlock()

	userByID := map[string]UserRecord{}
	for _, u := range st.Users {
		userByID[u.ID] = u
	}
	devByID := map[string]DeviceRecord{}
	devsByUser := map[string][]map[string]any{}
	pairedOut := make([]map[string]any, 0, len(st.Devices))
	for _, d := range st.Devices {
		devByID[d.ID] = d
		u := userByID[d.UserID]
		item := map[string]any{
			"id":              d.ID,
			"name":            d.Name,
			"user_id":         d.UserID,
			"firmware":        d.Firmware,
			"app_version":     d.AppVersion,
			"user_email":      u.Email,
			"last_seen":       d.LastSeen,
			"installed_count": len(d.Installed),
		}
		pairedOut = append(pairedOut, item)
		devsByUser[d.UserID] = append(devsByUser[d.UserID], item)
	}

	type userGroup struct {
		Key              string           `json:"key"`
		Anonymous        bool             `json:"anonymous"`
		UserID           string           `json:"user_id,omitempty"`
		UserEmail        string           `json:"user_email,omitempty"`
		UserName         string           `json:"user_name,omitempty"`
		UserRole         string           `json:"user_role,omitempty"`
		UserProvider     string           `json:"user_provider,omitempty"`
		IPCount          int              `json:"ip_count"`
		OnlineCount      int              `json:"online_count"`
		TotalRequests    int64            `json:"total_requests"`
		TotalDownloaded  int64            `json:"total_downloaded_bytes"`
		ActivatedCount   int              `json:"activated_count"`
		LastSeen         string           `json:"last_seen"`
		ActivatedDevices []map[string]any `json:"activated_devices,omitempty"`
		IPs              []ClientRecord   `json:"ips"`
	}

	a.clientsMu.Lock()
	a.loadClientsLocked()

	// Snapshot active live downloads with instantaneous MB/s speed.
	activeOut := make([]map[string]any, 0, len(a.activeDownloads))
	activeIPs := map[string]bool{}
	now := time.Now().UTC()
	for _, ad := range a.activeDownloads {
		if ad.IP != "" {
			activeIPs[ad.IP] = true
		}
		sent := ad.BytesSent.Load()
		elapsed := now.Sub(ad.StartedAt).Seconds()
		if elapsed < 0.1 {
			elapsed = 0.1
		}
		speed := int64(float64(sent) / elapsed)
		pct := 0
		if ad.TotalSize > 0 {
			pct = int((sent * 100) / ad.TotalSize)
			if pct > 100 {
				pct = 100
			}
		}
		country := ad.Country
		if country == "" {
			if rec, ok := a.clients[ad.IP]; ok {
				country = rec.Country
			}
		}
		activeOut = append(activeOut, map[string]any{
			"ip":          ad.IP,
			"country":     country,
			"user_name":   ad.UserName,
			"user_email":  ad.UserEmail,
			"device_name": ad.DeviceName,
			"title":       ad.Title,
			"title_id":    ad.TitleID,
			"type":        ad.Type,
			"version":     ad.Version,
			"bytes_sent":  sent,
			"total_size":  ad.TotalSize,
			"speed_bps":   speed,
			"progress":    pct,
			"elapsed_sec": int(elapsed),
		})
	}

	clients := make([]ClientRecord, 0, len(a.clients))
	groupMap := map[string]*userGroup{}
	var anonGroup *userGroup
	var totalReqs int64
	var totalDownloaded int64
	ps4Count := 0
	anonCount := 0
	pkgDownloaders := 0

	for _, ptr := range a.clients {
		rec := *ptr
		if len(ptr.Downloads) > 0 {
			rec.Downloads = append([]ClientDownloadRecord(nil), ptr.Downloads...)
		}
		rec.Paired = false
		rec.Online = activeIPs[rec.IP] || isRecentISO(rec.LastSeen, now, clientOnlineWindow)
		if rec.DeviceID != "" {
			if d, ok := devByID[rec.DeviceID]; ok {
				rec.Paired = true
				if rec.DeviceName == "" {
					rec.DeviceName = d.Name
				}
				if d.Firmware != "" {
					rec.Firmware = d.Firmware
				}
				if d.AppVersion != "" {
					rec.AppVersion = d.AppVersion
				}
				if rec.UserID == "" && d.UserID != "" {
					rec.UserID = d.UserID
				}
				if d.UserID != "" && rec.UserID == d.UserID {
					rec.ActivationStatus = "activated"
				} else if d.UserID != "" {
					rec.ActivationStatus = "other_user"
				}
			}
		}

		if rec.UserID != "" {
			if u, ok := userByID[rec.UserID]; ok {
				if rec.UserEmail == "" {
					rec.UserEmail = u.Email
				}
				if rec.UserName == "" {
					rec.UserName = u.Name
				}
				if rec.UserRole == "" {
					rec.UserRole = u.Role
				}
				if rec.UserProvider == "" {
					rec.UserProvider = u.Provider
				}
			} else if rec.UserID == "admin" {
				if rec.UserName == "" {
					if adminUser != "" {
						rec.UserName = adminUser
					} else {
						rec.UserName = "Administrator"
					}
				}
				if rec.UserEmail == "" {
					rec.UserEmail = adminEmail
				}
				if rec.UserRole == "" {
					rec.UserRole = "admin"
				}
				if rec.UserProvider == "" {
					rec.UserProvider = "local"
				}
			}
			if rec.ActivationStatus == "" {
				rec.ActivationStatus = "not_activated"
			}
		} else {
			rec.ActivationStatus = "anonymous"
			anonCount++
		}

		totalReqs += rec.RequestCount
		totalDownloaded += rec.TotalDownloaded
		if rec.IsPS4App {
			ps4Count++
		}
		if hasAction(rec.Actions, "client_pkg") || hasAction(rec.Actions, "pkg") || len(rec.Downloads) > 0 {
			pkgDownloaders++
		}
		clients = append(clients, rec)

		if rec.UserID == "" {
			if anonGroup == nil {
				anonGroup = &userGroup{
					Key:       "_anonymous",
					Anonymous: true,
					UserName:  "Anonymous / No Account",
				}
			}
			anonGroup.IPCount++
			if rec.Online {
				anonGroup.OnlineCount++
			}
			anonGroup.TotalRequests += rec.RequestCount
			anonGroup.TotalDownloaded += rec.TotalDownloaded
			if rec.LastSeen > anonGroup.LastSeen {
				anonGroup.LastSeen = rec.LastSeen
			}
			anonGroup.IPs = append(anonGroup.IPs, rec)
		} else {
			g, ok := groupMap[rec.UserID]
			if !ok {
				devs := devsByUser[rec.UserID]
				g = &userGroup{
					Key:              rec.UserID,
					UserID:           rec.UserID,
					UserEmail:        rec.UserEmail,
					UserName:         rec.UserName,
					UserRole:         rec.UserRole,
					UserProvider:     rec.UserProvider,
					ActivatedCount:   len(devs),
					ActivatedDevices: devs,
				}
				groupMap[rec.UserID] = g
			}
			g.IPCount++
			if rec.Online {
				g.OnlineCount++
			}
			g.TotalRequests += rec.RequestCount
			g.TotalDownloaded += rec.TotalDownloaded
			if rec.LastSeen > g.LastSeen {
				g.LastSeen = rec.LastSeen
			}
			g.IPs = append(g.IPs, rec)
		}
	}
	a.clientsMu.Unlock()

	sort.Slice(clients, func(i, j int) bool {
		return clients[i].LastSeen > clients[j].LastSeen
	})
	sort.Slice(pairedOut, func(i, j int) bool {
		li, _ := pairedOut[i]["last_seen"].(string)
		lj, _ := pairedOut[j]["last_seen"].(string)
		return li > lj
	})

	groups := make([]*userGroup, 0, len(groupMap)+1)
	for _, g := range groupMap {
		sort.Slice(g.IPs, func(i, j int) bool {
			return g.IPs[i].LastSeen > g.IPs[j].LastSeen
		})
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].LastSeen > groups[j].LastSeen
	})
	if anonGroup != nil {
		sort.Slice(anonGroup.IPs, func(i, j int) bool {
			return anonGroup.IPs[i].LastSeen > anonGroup.IPs[j].LastSeen
		})
		groups = append(groups, anonGroup)
	}

	onlineWeb, onlinePS4, onlineIPs, onlineTotal := a.computeOnlineCounts()

	jsonOut(w, 200, map[string]any{
		"summary": map[string]any{
			"total_ips":              len(clients),
			"known_users":            len(groupMap),
			"anonymous_ips":          anonCount,
			"ps4_clients":            ps4Count,
			"paired_consoles":        len(pairedOut),
			"pkg_downloaders":        pkgDownloaders,
			"active_downloads":       len(activeOut),
			"online_web":             onlineWeb,
			"online_ps4":             onlinePS4,
			"online_ips":             onlineIPs,
			"online_total":           onlineTotal,
			"online_window_sec":      int(clientOnlineWindow.Seconds()),
			"total_downloaded_bytes": totalDownloaded,
			"total_requests":         totalReqs,
		},
		"active_downloads": activeOut,
		"groups":           groups,
		"clients":          clients,
		"paired_devices":   pairedOut,
	})
}

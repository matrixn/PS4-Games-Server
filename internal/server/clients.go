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
	"time"
)

const (
	maxClientRecords  = 2000
	clientFlushPeriod = 15 * time.Second
)

// ClientRecord stores persistent connection history for a single client IP.
type ClientRecord struct {
	IP               string   `json:"ip"`
	FirstSeen        string   `json:"first_seen"`
	LastSeen         string   `json:"last_seen"`
	RequestCount     int64    `json:"request_count"`
	LastPath         string   `json:"last_path,omitempty"`
	UserAgent        string   `json:"user_agent,omitempty"`
	IsPS4App         bool     `json:"is_ps4_app"`
	LAN              bool     `json:"lan"`
	DeviceID         string   `json:"device_id,omitempty"`
	DeviceName       string   `json:"device_name,omitempty"`
	Firmware         string   `json:"firmware,omitempty"`
	AppVersion       string   `json:"app_version,omitempty"`
	UserID           string   `json:"user_id,omitempty"`
	UserEmail        string   `json:"user_email,omitempty"`
	UserName         string   `json:"user_name,omitempty"`
	UserRole         string   `json:"user_role,omitempty"`
	UserProvider     string   `json:"user_provider,omitempty"`
	LastLoginAt      string   `json:"last_login_at,omitempty"`
	Actions          []string `json:"actions,omitempty"`
	Paired           bool     `json:"paired"`
	ActivationStatus string   `json:"activation_status,omitempty"` // "activated" | "other_user" | "not_activated" | "anonymous"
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
	a.clientsMu.Lock()
	defer a.clientsMu.Unlock()
	if a.clientsLoaded && a.clientsDirty {
		a.saveClientsLocked()
	}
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
	defer a.clientsMu.Unlock()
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

	a.clientsDirty = true
	if isNew || actionAdded || now.Sub(a.clientsLastSave) >= clientFlushPeriod {
		a.saveClientsLocked()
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
	defer a.clientsMu.Unlock()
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
	a.clientsDirty = true
	a.saveClientsLocked()
}

func (a *App) recordClientDevice(r *http.Request, deviceID, deviceName, firmware, appVersion, userID, userEmail, userName, userRole, userProvider, action string) {
	ip := requestClientIP(r)
	if ip == "" {
		return
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	a.clientsMu.Lock()
	defer a.clientsMu.Unlock()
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
	a.clientsDirty = true
	a.saveClientsLocked()
}

func hasAction(actions []string, target string) bool {
	for _, a := range actions {
		if a == target {
			return true
		}
	}
	return false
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
		TotalRequests    int64            `json:"total_requests"`
		ActivatedCount   int              `json:"activated_count"`
		LastSeen         string           `json:"last_seen"`
		ActivatedDevices []map[string]any `json:"activated_devices,omitempty"`
		IPs              []ClientRecord   `json:"ips"`
	}

	a.clientsMu.Lock()
	a.loadClientsLocked()
	clients := make([]ClientRecord, 0, len(a.clients))
	groupMap := map[string]*userGroup{}
	var anonGroup *userGroup
	var totalReqs int64
	ps4Count := 0
	anonCount := 0
	pkgDownloaders := 0

	for _, ptr := range a.clients {
		rec := *ptr
		rec.Paired = false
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
				// If IP has no user yet, inherit the device owner.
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
		if rec.IsPS4App {
			ps4Count++
		}
		if hasAction(rec.Actions, "client_pkg") || hasAction(rec.Actions, "pkg") {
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
			anonGroup.TotalRequests += rec.RequestCount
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
			g.TotalRequests += rec.RequestCount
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

	jsonOut(w, 200, map[string]any{
		"summary": map[string]any{
			"total_ips":       len(clients),
			"known_users":     len(groupMap),
			"anonymous_ips":   anonCount,
			"ps4_clients":     ps4Count,
			"paired_consoles": len(pairedOut),
			"pkg_downloaders": pkgDownloaders,
			"total_requests":  totalReqs,
		},
		"groups":         groups,
		"clients":        clients,
		"paired_devices": pairedOut,
	})
}

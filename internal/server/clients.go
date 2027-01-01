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
	IP           string `json:"ip"`
	FirstSeen    string `json:"first_seen"`
	LastSeen     string `json:"last_seen"`
	RequestCount int64  `json:"request_count"`
	LastPath     string `json:"last_path,omitempty"`
	UserAgent    string `json:"user_agent,omitempty"`
	IsPS4App     bool   `json:"is_ps4_app"`
	LAN          bool   `json:"lan"`
	DeviceID     string `json:"device_id,omitempty"`
	DeviceName   string `json:"device_name,omitempty"`
	Firmware     string `json:"firmware,omitempty"`
	AppVersion   string `json:"app_version,omitempty"`
	UserEmail    string `json:"user_email,omitempty"`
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

func isTrackedClientPath(p, ua string) (track bool, ps4Hint bool) {
	if isPS4ClientUA(ua) {
		return true, true
	}
	switch {
	case strings.HasPrefix(p, "/api/v1/console/sync"),
		strings.HasPrefix(p, "/api/v1/client/error"),
		strings.HasPrefix(p, "/api/v1/client/release"),
		strings.HasPrefix(p, "/api/v1/device/code"),
		strings.HasPrefix(p, "/api/v1/device/poll"):
		return true, true
	case strings.HasPrefix(p, "/feeds/"),
		strings.HasPrefix(p, "/pkg/"),
		strings.HasPrefix(p, "/video/"),
		strings.HasPrefix(p, "/downloads/playarr-client"),
		strings.HasPrefix(p, "/downloads/Playarr.self"):
		return true, false
	default:
		return false, false
	}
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

func (a *App) recordClientHit(r *http.Request) {
	p := r.URL.Path
	ua := strings.TrimSpace(r.UserAgent())
	track, ps4Hint := isTrackedClientPath(p, ua)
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
	a.clientsDirty = true
	if isNew || now.Sub(a.clientsLastSave) >= clientFlushPeriod {
		a.saveClientsLocked()
	}
}

func (a *App) recordClientDevice(r *http.Request, deviceID, deviceName, firmware, appVersion, userEmail string) {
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
	if userEmail != "" {
		rec.UserEmail = userEmail
	}
	a.clientsDirty = true
	a.saveClientsLocked()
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

	// Snapshot paired devices + user emails for enrichment.
	a.mu.Lock()
	st := a.loadUsersStore()
	a.mu.Unlock()
	userEmails := map[string]string{}
	for _, u := range st.Users {
		userEmails[u.ID] = u.Email
	}
	devByID := map[string]DeviceRecord{}
	pairedOut := make([]map[string]any, 0, len(st.Devices))
	for _, d := range st.Devices {
		devByID[d.ID] = d
		pairedOut = append(pairedOut, map[string]any{
			"id":              d.ID,
			"name":            d.Name,
			"firmware":        d.Firmware,
			"app_version":     d.AppVersion,
			"user_email":      userEmails[d.UserID],
			"last_seen":       d.LastSeen,
			"installed_count": len(d.Installed),
		})
	}

	a.clientsMu.Lock()
	a.loadClientsLocked()
	clients := make([]ClientRecord, 0, len(a.clients))
	var totalReqs int64
	ps4Count := 0
	for _, ptr := range a.clients {
		rec := *ptr
		if rec.DeviceID != "" {
			if d, ok := devByID[rec.DeviceID]; ok {
				if rec.DeviceName == "" {
					rec.DeviceName = d.Name
				}
				if d.Firmware != "" {
					rec.Firmware = d.Firmware
				}
				if d.AppVersion != "" {
					rec.AppVersion = d.AppVersion
				}
				if email := userEmails[d.UserID]; email != "" {
					rec.UserEmail = email
				}
			}
		}
		totalReqs += rec.RequestCount
		if rec.IsPS4App {
			ps4Count++
		}
		clients = append(clients, rec)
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

	jsonOut(w, 200, map[string]any{
		"summary": map[string]any{
			"total_ips":       len(clients),
			"ps4_clients":     ps4Count,
			"paired_consoles": len(pairedOut),
			"total_requests":  totalReqs,
		},
		"clients":        clients,
		"paired_devices": pairedOut,
	})
}

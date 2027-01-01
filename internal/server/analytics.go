// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxGlobalDownloads = 5000

// GlobalDownloadEntry records a single PKG/game/update/DLC transfer across all clients.
type GlobalDownloadEntry struct {
	ID          string `json:"id"`
	At          string `json:"at"`
	IP          string `json:"ip"`
	Alias       string `json:"alias,omitempty"`
	Country     string `json:"country,omitempty"`
	City        string `json:"city,omitempty"`
	ISP         string `json:"isp,omitempty"`
	UserID      string `json:"user_id,omitempty"`
	UserName    string `json:"user_name,omitempty"`
	UserEmail   string `json:"user_email,omitempty"`
	DeviceID    string `json:"device_id,omitempty"`
	DeviceName  string `json:"device_name,omitempty"`
	IsPS4App    bool   `json:"is_ps4_app"`
	Title       string `json:"title"`
	TitleID     string `json:"title_id,omitempty"`
	Type        string `json:"type,omitempty"`
	Version     string `json:"version,omitempty"`
	Bytes       int64  `json:"bytes"`
	TotalSize   int64  `json:"total_size,omitempty"`
	DurationMs  int64  `json:"duration_ms"`
	AvgSpeedBps int64  `json:"avg_speed_bps"`
	Completed   bool   `json:"completed"`
}

func (a *App) downloadHistoryPath() string {
	return filepath.Join(a.initial.DataDir, "download_history.json")
}

func (a *App) loadDownloadHistoryLocked() {
	if a.dlHistoryLoaded {
		return
	}
	a.dlHistoryLoaded = true
	a.dlHistory = []GlobalDownloadEntry{}
	b, err := os.ReadFile(a.downloadHistoryPath())
	if err == nil {
		var list []GlobalDownloadEntry
		if json.Unmarshal(b, &list) == nil {
			a.dlHistory = list
			return
		}
	}
	// Backfill once from existing per-IP download histories if file doesn't exist yet.
	a.loadClientsLocked()
	for _, rec := range a.clients {
		for _, dl := range rec.Downloads {
			a.dlHistory = append(a.dlHistory, GlobalDownloadEntry{
				ID:          shortID("dl"),
				At:          dl.At,
				IP:          rec.IP,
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
				Title:       dl.Title,
				TitleID:     dl.TitleID,
				Type:        dl.Type,
				Version:     dl.Version,
				Bytes:       dl.Bytes,
				TotalSize:   dl.TotalSize,
				DurationMs:  dl.DurationMs,
				AvgSpeedBps: dl.AvgSpeedBps,
				Completed:   dl.Completed,
			})
		}
	}
	sort.Slice(a.dlHistory, func(i, j int) bool {
		return a.dlHistory[i].At > a.dlHistory[j].At
	})
	if len(a.dlHistory) > maxGlobalDownloads {
		a.dlHistory = a.dlHistory[:maxGlobalDownloads]
	}
}

func (a *App) appendGlobalDownloadLocked(entry GlobalDownloadEntry) int64 {
	a.loadDownloadHistoryLocked()
	if entry.ID == "" {
		entry.ID = shortID("dl")
	}
	a.dlHistory = append([]GlobalDownloadEntry{entry}, a.dlHistory...)
	if len(a.dlHistory) > maxGlobalDownloads {
		a.dlHistory = a.dlHistory[:maxGlobalDownloads]
	}
	_ = storage.JSON(a.downloadHistoryPath(), a.dlHistory)

	// Compute total downloaded bytes today (UTC) for admin traffic threshold alerts.
	dayPrefix := time.Now().UTC().Format("2006-01-02")
	var todayBytes int64
	for _, e := range a.dlHistory {
		if strings.HasPrefix(e.At, dayPrefix) {
			todayBytes += e.Bytes
		}
	}
	return todayBytes
}

func rangeCutoff(rangeStr string, now time.Time) (cutoff time.Time, hours int, mode string) {
	switch strings.ToLower(strings.TrimSpace(rangeStr)) {
	case "24h", "1d":
		return now.Add(-24 * time.Hour), 24, "24h"
	case "30d":
		return now.Add(-30 * 24 * time.Hour), 30 * 24, "30d"
	case "all":
		return time.Time{}, 0, "all"
	default:
		return now.Add(-7 * 24 * time.Hour), 7 * 24, "7d"
	}
}

func (a *App) filterDownloadHistory(q, country, pkgType, userFilter, rangeStr string) []GlobalDownloadEntry {
	now := time.Now().UTC()
	cutoff, _, _ := rangeCutoff(rangeStr, now)
	needle := strings.ToLower(strings.TrimSpace(q))
	cc := strings.ToUpper(strings.TrimSpace(country))
	tf := strings.ToLower(strings.TrimSpace(pkgType))
	uf := strings.ToLower(strings.TrimSpace(userFilter))

	a.clientsMu.Lock()
	a.loadDownloadHistoryLocked()
	out := make([]GlobalDownloadEntry, 0, len(a.dlHistory))
	for _, e := range a.dlHistory {
		if !cutoff.IsZero() {
			if ts, err := time.Parse(time.RFC3339, e.At); err == nil && ts.Before(cutoff) {
				continue
			}
		}
		if cc != "" && !strings.EqualFold(e.Country, cc) {
			continue
		}
		if tf != "" && tf != "all" && !strings.EqualFold(e.Type, tf) {
			continue
		}
		if uf != "" {
			if uf == "anonymous" {
				if e.UserID != "" {
					continue
				}
			} else if !strings.Contains(strings.ToLower(e.UserName+" "+e.UserEmail+" "+e.UserID), uf) {
				continue
			}
		}
		if needle != "" {
			hay := strings.ToLower(strings.Join([]string{e.Title, e.TitleID, e.IP, e.Alias, e.Country, e.City, e.ISP, e.UserName, e.UserEmail, e.DeviceName, e.Version}, " "))
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		out = append(out, e)
	}
	a.clientsMu.Unlock()
	return out
}

func (a *App) downloadsHistoryAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	qv := r.URL.Query()
	list := a.filterDownloadHistory(qv.Get("q"), qv.Get("country"), qv.Get("type"), qv.Get("user"), qv.Get("range"))
	var totalBytes, peakBps int64
	completed := 0
	for _, e := range list {
		totalBytes += e.Bytes
		if e.AvgSpeedBps > peakBps {
			peakBps = e.AvgSpeedBps
		}
		if e.Completed {
			completed++
		}
	}
	countriesSet := map[string]bool{}
	for _, e := range list {
		if e.Country != "" {
			countriesSet[e.Country] = true
		}
	}
	limit := 500
	shown := list
	if len(shown) > limit {
		shown = shown[:limit]
	}
	jsonOut(w, 200, map[string]any{
		"summary": map[string]any{
			"total_downloads": len(list),
			"completed":       completed,
			"total_bytes":     totalBytes,
			"peak_speed_bps":  peakBps,
			"countries":       len(countriesSet),
			"truncated":       len(list) > limit,
		},
		"downloads": shown,
	})
}

func csvSafe(s string) string {
	if s != "" {
		switch s[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + s
		}
	}
	return s
}

func (a *App) downloadsExportCSVAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	qv := r.URL.Query()
	list := a.filterDownloadHistory(qv.Get("q"), qv.Get("country"), qv.Get("type"), qv.Get("user"), qv.Get("range"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="playarr-downloads.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"timestamp_utc", "ip", "alias", "country", "city", "isp", "user_name", "user_email", "device_name", "ps4_app", "title", "title_id", "type", "version", "bytes", "total_size", "duration_ms", "avg_speed_bps", "completed"})
	for _, e := range list {
		_ = cw.Write([]string{
			csvSafe(e.At),
			csvSafe(e.IP),
			csvSafe(e.Alias),
			csvSafe(e.Country),
			csvSafe(e.City),
			csvSafe(e.ISP),
			csvSafe(e.UserName),
			csvSafe(e.UserEmail),
			csvSafe(e.DeviceName),
			strconv.FormatBool(e.IsPS4App),
			csvSafe(e.Title),
			csvSafe(e.TitleID),
			csvSafe(e.Type),
			csvSafe(e.Version),
			strconv.FormatInt(e.Bytes, 10),
			strconv.FormatInt(e.TotalSize, 10),
			strconv.FormatInt(e.DurationMs, 10),
			strconv.FormatInt(e.AvgSpeedBps, 10),
			strconv.FormatBool(e.Completed),
		})
	}
	cw.Flush()
}

func (a *App) analyticsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	now := time.Now().UTC()
	cutoff, _, mode := rangeCutoff(r.URL.Query().Get("range"), now)
	if mode == "all" {
		mode = "30d"
		cutoff = now.Add(-30 * 24 * time.Hour)
	}

	// Build time buckets.
	type bucket struct {
		Key       string          `json:"-"`
		Label     string          `json:"label"`
		Bytes     int64           `json:"bytes"`
		Downloads int             `json:"downloads"`
		UniqueIPs int             `json:"unique_ips"`
		ipSet     map[string]bool `json:"-"`
	}
	var buckets []*bucket
	bucketMap := map[string]*bucket{}
	if mode == "24h" {
		base := now.Truncate(time.Hour).Add(-23 * time.Hour)
		for i := 0; i < 24; i++ {
			ts := base.Add(time.Duration(i) * time.Hour)
			k := ts.Format("2006-01-02T15")
			b := &bucket{Key: k, Label: ts.Format("15:00"), ipSet: map[string]bool{}}
			buckets = append(buckets, b)
			bucketMap[k] = b
		}
	} else {
		days := 7
		if mode == "30d" {
			days = 30
		}
		base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
		for i := 0; i < days; i++ {
			ts := base.AddDate(0, 0, i)
			k := ts.Format("2006-01-02")
			lbl := ts.Format("02 Jan")
			b := &bucket{Key: k, Label: lbl, ipSet: map[string]bool{}}
			buckets = append(buckets, b)
			bucketMap[k] = b
		}
	}

	// Snapshot latest client release version if cached.
	rel := a.loadClientReleaseState(a.Config())
	latestVer := strings.TrimSpace(rel.Tag)

	a.mu.Lock()
	st := a.loadUsersStore()
	a.mu.Unlock()

	a.clientsMu.Lock()
	a.loadClientsLocked()
	a.loadDownloadHistoryLocked()

	type gameAgg struct {
		Title     string `json:"title"`
		TitleID   string `json:"title_id,omitempty"`
		Downloads int    `json:"downloads"`
		Bytes     int64  `json:"bytes"`
	}
	type countryAgg struct {
		Country   string          `json:"country"`
		IPs       int             `json:"ips"`
		Downloads int             `json:"downloads"`
		Bytes     int64           `json:"bytes"`
		Lat       float64         `json:"lat"`
		Lon       float64         `json:"lon"`
		Cities    []string        `json:"cities,omitempty"`
		citySet   map[string]bool `json:"-"`
		ipSet     map[string]bool `json:"-"`
	}
	type mapPin struct {
		IP        string  `json:"ip"`
		Alias     string  `json:"alias,omitempty"`
		Country   string  `json:"country"`
		City      string  `json:"city,omitempty"`
		ISP       string  `json:"isp,omitempty"`
		Lat       float64 `json:"lat"`
		Lon       float64 `json:"lon"`
		Online    bool    `json:"online"`
		IsPS4App  bool    `json:"is_ps4_app"`
		Downloads int     `json:"downloads"`
		Bytes     int64   `json:"bytes"`
		LastSeen  string  `json:"last_seen"`
	}

	gameMap := map[string]*gameAgg{}
	countryMap := map[string]*countryAgg{}
	uniqueIPs := map[string]bool{}
	var totalBytes, peakBps int64
	totalDownloads := 0

	for _, e := range a.dlHistory {
		ts, err := time.Parse(time.RFC3339, e.At)
		if err != nil || ts.Before(cutoff) {
			continue
		}
		totalBytes += e.Bytes
		totalDownloads++
		if e.AvgSpeedBps > peakBps {
			peakBps = e.AvgSpeedBps
		}
		if e.IP != "" {
			uniqueIPs[e.IP] = true
		}
		var bkey string
		if mode == "24h" {
			bkey = ts.UTC().Format("2006-01-02T15")
		} else {
			bkey = ts.UTC().Format("2006-01-02")
		}
		if bk, ok := bucketMap[bkey]; ok {
			bk.Bytes += e.Bytes
			bk.Downloads++
			if e.IP != "" {
				bk.ipSet[e.IP] = true
			}
		}
		gkey := strings.ToLower(strings.TrimSpace(e.TitleID))
		if gkey == "" {
			gkey = strings.ToLower(strings.TrimSpace(e.Title))
		}
		if gkey != "" {
			ga, ok := gameMap[gkey]
			if !ok {
				ga = &gameAgg{Title: e.Title, TitleID: e.TitleID}
				gameMap[gkey] = ga
			}
			ga.Downloads++
			ga.Bytes += e.Bytes
		}
		if e.Country != "" {
			ca, ok := countryMap[e.Country]
			if !ok {
				ca = &countryAgg{Country: e.Country, citySet: map[string]bool{}, ipSet: map[string]bool{}}
				countryMap[e.Country] = ca
			}
			ca.Downloads++
			ca.Bytes += e.Bytes
			if e.IP != "" {
				ca.ipSet[e.IP] = true
			}
			if e.City != "" {
				ca.citySet[e.City] = true
			}
		}
	}

	activeIPs := map[string]bool{}
	for _, ad := range a.activeDownloads {
		if ad.IP != "" {
			activeIPs[ad.IP] = true
		}
	}

	pins := []mapPin{}
	// Track client IPs & versions for map pins + version adoption.
	verIPCount := map[string]map[string]bool{}
	verConsoleCount := map[string]map[string]bool{}
	for _, d := range st.Devices {
		v := strings.TrimSpace(d.AppVersion)
		if v == "" {
			v = "unknown"
		}
		if verConsoleCount[v] == nil {
			verConsoleCount[v] = map[string]bool{}
		}
		verConsoleCount[v][d.ID] = true
		if latestVer == "" || (v != "unknown" && v > latestVer) {
			latestVer = v
		}
	}

	for _, rec := range a.clients {
		online := activeIPs[rec.IP] || isRecentISO(rec.LastSeen, now, clientOnlineWindow)
		if rec.Country != "" {
			ca, ok := countryMap[rec.Country]
			if !ok {
				ca = &countryAgg{Country: rec.Country, citySet: map[string]bool{}, ipSet: map[string]bool{}}
				countryMap[rec.Country] = ca
			}
			ca.ipSet[rec.IP] = true
			if rec.City != "" {
				ca.citySet[rec.City] = true
			}
			if (ca.Lat == 0 && ca.Lon == 0) && (rec.Lat != 0 || rec.Lon != 0) {
				ca.Lat = rec.Lat
				ca.Lon = rec.Lon
			}
			if rec.Lat != 0 || rec.Lon != 0 {
				pins = append(pins, mapPin{
					IP:        rec.IP,
					Alias:     rec.Alias,
					Country:   rec.Country,
					City:      rec.City,
					ISP:       rec.ISP,
					Lat:       rec.Lat,
					Lon:       rec.Lon,
					Online:    online,
					IsPS4App:  rec.IsPS4App,
					Downloads: len(rec.Downloads),
					Bytes:     rec.TotalDownloaded,
					LastSeen:  rec.LastSeen,
				})
			}
		}
		if rec.IsPS4App {
			v := strings.TrimSpace(rec.AppVersion)
			if v == "" {
				v = "unknown"
			}
			if verIPCount[v] == nil {
				verIPCount[v] = map[string]bool{}
			}
			verIPCount[v][rec.IP] = true
			if rec.DeviceID != "" {
				if verConsoleCount[v] == nil {
					verConsoleCount[v] = map[string]bool{}
				}
				verConsoleCount[v][rec.DeviceID] = true
			}
			if latestVer == "" && v != "unknown" {
				latestVer = v
			}
		}
	}
	a.clientsMu.Unlock()

	for _, b := range buckets {
		b.UniqueIPs = len(b.ipSet)
	}

	topGames := make([]*gameAgg, 0, len(gameMap))
	for _, g := range gameMap {
		topGames = append(topGames, g)
	}
	sort.Slice(topGames, func(i, j int) bool {
		if topGames[i].Downloads != topGames[j].Downloads {
			return topGames[i].Downloads > topGames[j].Downloads
		}
		return topGames[i].Bytes > topGames[j].Bytes
	})
	if len(topGames) > 10 {
		topGames = topGames[:10]
	}

	countries := make([]*countryAgg, 0, len(countryMap))
	for _, ca := range countryMap {
		ca.IPs = len(ca.ipSet)
		for city := range ca.citySet {
			ca.Cities = append(ca.Cities, city)
		}
		sort.Strings(ca.Cities)
		if len(ca.Cities) > 5 {
			ca.Cities = ca.Cities[:5]
		}
		countries = append(countries, ca)
	}
	sort.Slice(countries, func(i, j int) bool {
		if countries[i].Bytes != countries[j].Bytes {
			return countries[i].Bytes > countries[j].Bytes
		}
		return countries[i].IPs > countries[j].IPs
	})

	type verRow struct {
		Version  string `json:"version"`
		Consoles int    `json:"consoles"`
		IPs      int    `json:"ips"`
		Pct      int    `json:"pct"`
		Latest   bool   `json:"latest"`
		Outdated bool   `json:"outdated"`
	}
	verKeys := map[string]bool{}
	for k := range verIPCount {
		verKeys[k] = true
	}
	for k := range verConsoleCount {
		verKeys[k] = true
	}
	totalTracked := 0
	versions := []verRow{}
	for v := range verKeys {
		cc := len(verConsoleCount[v])
		ic := len(verIPCount[v])
		weight := cc
		if ic > weight {
			weight = ic
		}
		totalTracked += weight
		isLatest := latestVer != "" && v == latestVer
		versions = append(versions, verRow{
			Version:  v,
			Consoles: cc,
			IPs:      ic,
			Latest:   isLatest,
			Outdated: latestVer != "" && v != latestVer,
		})
	}
	outdatedCount := 0
	for i := range versions {
		weight := versions[i].Consoles
		if versions[i].IPs > weight {
			weight = versions[i].IPs
		}
		if totalTracked > 0 {
			versions[i].Pct = (weight * 100) / totalTracked
		}
		if versions[i].Outdated {
			outdatedCount += weight
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		if versions[i].Latest != versions[j].Latest {
			return versions[i].Latest
		}
		return versions[i].Version > versions[j].Version
	})

	jsonOut(w, 200, map[string]any{
		"range": mode,
		"summary": map[string]any{
			"total_bytes":     totalBytes,
			"total_downloads": totalDownloads,
			"peak_speed_bps":  peakBps,
			"unique_ips":      len(uniqueIPs),
			"countries":       len(countries),
			"latest_version":  latestVer,
			"outdated_count":  outdatedCount,
		},
		"buckets":   buckets,
		"top_games": topGames,
		"countries": countries,
		"pins":      pins,
		"versions":  versions,
	})
}

func (a *App) hasCountryLocked(cc, excludeIP string) bool {
	if cc == "" {
		return true
	}
	for ip, rec := range a.clients {
		if ip == excludeIP {
			continue
		}
		if strings.EqualFold(rec.Country, cc) {
			return true
		}
	}
	return false
}

func (a *App) clientAliasAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "PUT" {
		fail(w, 405, "PUT required")
		return
	}
	var b struct {
		IP    string `json:"ip"`
		Alias string `json:"alias"`
	}
	if !decode(w, r, &b) {
		return
	}
	ip := strings.TrimSpace(b.IP)
	if ip == "" {
		fail(w, 400, "ip required")
		return
	}
	alias := strings.TrimSpace(b.Alias)
	if len(alias) > 64 {
		alias = alias[:64]
	}
	a.clientsMu.Lock()
	a.loadClientsLocked()
	rec, ok := a.clients[ip]
	if !ok {
		a.clientsMu.Unlock()
		fail(w, 404, "client IP not found")
		return
	}
	rec.Alias = alias
	a.clientsDirty = true
	a.saveClientsLocked()
	a.clientsMu.Unlock()
	jsonOut(w, 200, map[string]any{"ok": true, "ip": ip, "alias": alias})
}

func fmtHumanBytes(n int64) string {
	const (
		KB = 1024.0
		MB = KB * 1024
		GB = MB * 1024
	)
	f := float64(n)
	switch {
	case f >= GB:
		return fmt.Sprintf("%.2f GB", f/GB)
	case f >= MB:
		return fmt.Sprintf("%.1f MB", f/MB)
	case f >= KB:
		return fmt.Sprintf("%.0f KB", f/KB)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

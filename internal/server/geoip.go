// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"strings"
	"time"
)

const (
	geoHitTTL      = 7 * 24 * time.Hour
	geoMissTTL     = 6 * time.Hour
	geoMaxEntries  = 4096
	geoHTTPTimeout = 2500 * time.Millisecond
)

// GeoInfo holds resolved IP geolocation metadata cached persistently on disk.
type GeoInfo struct {
	Country     string    `json:"country,omitempty"`
	CountryName string    `json:"country_name,omitempty"`
	City        string    `json:"city,omitempty"`
	ISP         string    `json:"isp,omitempty"`
	Lat         float64   `json:"lat,omitempty"`
	Lon         float64   `json:"lon,omitempty"`
	Source      string    `json:"source,omitempty"`
	Miss        bool      `json:"miss,omitempty"`
	Expires     time.Time `json:"expires"`
}

func (a *App) geoCacheFilePath() string {
	return filepath.Join(a.initial.DataDir, "geo_cache.json")
}

func (a *App) loadGeoCacheLocked() {
	if a.geoLoaded {
		return
	}
	a.geoLoaded = true
	a.geoPersist = map[string]GeoInfo{}
	b, err := os.ReadFile(a.geoCacheFilePath())
	if err != nil {
		return
	}
	var m map[string]GeoInfo
	if json.Unmarshal(b, &m) == nil && m != nil {
		a.geoPersist = m
	}
}

func (a *App) saveGeoCacheLocked() {
	if len(a.geoPersist) > geoMaxEntries {
		now := time.Now().UTC()
		pruned := make(map[string]GeoInfo, len(a.geoPersist))
		for k, v := range a.geoPersist {
			if now.Before(v.Expires) {
				pruned[k] = v
			}
		}
		a.geoPersist = pruned
	}
	_ = storage.JSON(a.geoCacheFilePath(), a.geoPersist)
}

func fetchGeoIPAPI(ctx context.Context, client *http.Client, ip string) (GeoInfo, bool) {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://ip-api.com/json/"+url.PathEscape(ip)+"?fields=status,countryCode,country,city,isp,lat,lon", nil)
	if err != nil {
		return GeoInfo{}, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return GeoInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return GeoInfo{}, false
	}
	var out struct {
		Status      string  `json:"status"`
		CountryCode string  `json:"countryCode"`
		Country     string  `json:"country"`
		City        string  `json:"city"`
		ISP         string  `json:"isp"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out) != nil || out.Status != "success" {
		return GeoInfo{}, false
	}
	cc := strings.ToUpper(strings.TrimSpace(out.CountryCode))
	if len(cc) != 2 {
		return GeoInfo{}, false
	}
	return GeoInfo{
		Country:     cc,
		CountryName: strings.TrimSpace(out.Country),
		City:        strings.TrimSpace(out.City),
		ISP:         strings.TrimSpace(out.ISP),
		Lat:         out.Lat,
		Lon:         out.Lon,
		Source:      "ip-api.com",
	}, true
}

func fetchGeoIPWhoIs(ctx context.Context, client *http.Client, ip string) (GeoInfo, bool) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://ipwho.is/"+url.PathEscape(ip), nil)
	if err != nil {
		return GeoInfo{}, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return GeoInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return GeoInfo{}, false
	}
	var out struct {
		Success     bool    `json:"success"`
		CountryCode string  `json:"country_code"`
		Country     string  `json:"country"`
		City        string  `json:"city"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Connection  struct {
			ISP string `json:"isp"`
			Org string `json:"org"`
		} `json:"connection"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out) != nil || !out.Success {
		return GeoInfo{}, false
	}
	cc := strings.ToUpper(strings.TrimSpace(out.CountryCode))
	if len(cc) != 2 {
		return GeoInfo{}, false
	}
	isp := strings.TrimSpace(out.Connection.ISP)
	if isp == "" {
		isp = strings.TrimSpace(out.Connection.Org)
	}
	return GeoInfo{
		Country:     cc,
		CountryName: strings.TrimSpace(out.Country),
		City:        strings.TrimSpace(out.City),
		ISP:         isp,
		Lat:         out.Latitude,
		Lon:         out.Longitude,
		Source:      "ipwho.is",
	}, true
}

func fetchGeoIPApiCo(ctx context.Context, client *http.Client, ip string) (GeoInfo, bool) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://ipapi.co/"+url.PathEscape(ip)+"/json/", nil)
	if err != nil {
		return GeoInfo{}, false
	}
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return GeoInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return GeoInfo{}, false
	}
	var out struct {
		Error       bool    `json:"error"`
		CountryCode string  `json:"country_code"`
		CountryName string  `json:"country_name"`
		City        string  `json:"city"`
		Org         string  `json:"org"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out) != nil || out.Error {
		return GeoInfo{}, false
	}
	cc := strings.ToUpper(strings.TrimSpace(out.CountryCode))
	if len(cc) != 2 {
		return GeoInfo{}, false
	}
	return GeoInfo{
		Country:     cc,
		CountryName: strings.TrimSpace(out.CountryName),
		City:        strings.TrimSpace(out.City),
		ISP:         strings.TrimSpace(out.Org),
		Lat:         out.Latitude,
		Lon:         out.Longitude,
		Source:      "ipapi.co",
	}, true
}

// lookupIPGeoChain resolves IP geolocation across multiple fallback providers.
func lookupIPGeoChain(ctx context.Context, ip string) (GeoInfo, bool) {
	client := &http.Client{Timeout: geoHTTPTimeout}
	for _, fn := range []func(context.Context, *http.Client, string) (GeoInfo, bool){
		fetchGeoIPAPI,
		fetchGeoIPWhoIs,
		fetchGeoIPApiCo,
	} {
		lctx, cancel := context.WithTimeout(ctx, geoHTTPTimeout)
		info, ok := fn(lctx, client, ip)
		cancel()
		if ok {
			return info, true
		}
		if ctx.Err() != nil {
			return GeoInfo{}, false
		}
	}
	return GeoInfo{}, false
}

// lookupIPCountry keeps the lightweight package-level helper for /api/v1/guide/lang.
func lookupIPCountry(ctx context.Context, ip string) string {
	if ip == "" {
		return ""
	}
	now := time.Now()
	geoMu.Lock()
	if ent, ok := geoCache[ip]; ok && now.Before(ent.Expires) {
		geoMu.Unlock()
		return ent.Country
	}
	geoMu.Unlock()

	info, ok := lookupIPGeoChain(ctx, ip)
	if !ok {
		return ""
	}
	geoMu.Lock()
	if len(geoCache) > 2048 {
		geoCache = map[string]geoCacheEntry{}
	}
	geoCache[ip] = geoCacheEntry{Country: info.Country, Expires: now.Add(geoCacheTTL)}
	geoMu.Unlock()
	return info.Country
}

func (a *App) resolveIPGeoPersistent(ctx context.Context, ip string, force bool) (GeoInfo, bool) {
	if ip == "" || isPrivateOrLANIP(ip) {
		return GeoInfo{}, false
	}
	now := time.Now().UTC()
	if !force {
		a.clientsMu.Lock()
		a.loadGeoCacheLocked()
		ent, ok := a.geoPersist[ip]
		a.clientsMu.Unlock()
		if ok && now.Before(ent.Expires) {
			if ent.Miss {
				return GeoInfo{}, false
			}
			return ent, true
		}
	}
	info, ok := lookupIPGeoChain(ctx, ip)
	if !ok {
		a.clientsMu.Lock()
		a.loadGeoCacheLocked()
		a.geoPersist[ip] = GeoInfo{Miss: true, Expires: now.Add(geoMissTTL)}
		a.saveGeoCacheLocked()
		a.clientsMu.Unlock()
		return GeoInfo{}, false
	}
	info.Expires = now.Add(geoHitTTL)
	info.Miss = false
	a.clientsMu.Lock()
	a.loadGeoCacheLocked()
	a.geoPersist[ip] = info
	a.saveGeoCacheLocked()
	a.clientsMu.Unlock()
	return info, true
}

func (a *App) geoRefreshAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	a.clientsMu.Lock()
	a.loadClientsLocked()
	var targets []string
	for ip, rec := range a.clients {
		if rec.LAN || isPrivateOrLANIP(ip) {
			continue
		}
		if rec.Country == "" || rec.City == "" || (rec.Lat == 0 && rec.Lon == 0) {
			targets = append(targets, ip)
		}
	}
	a.clientsMu.Unlock()

	if len(targets) > 0 && a.ctx != nil && a.ctx.Err() == nil {
		a.clientsWG.Add(1)
		go func(list []string) {
			defer a.clientsWG.Done()
			for _, ip := range list {
				if a.ctx.Err() != nil {
					return
				}
				info, ok := a.resolveIPGeoPersistent(a.ctx, ip, true)
				if !ok {
					continue
				}
				var isNewCountry bool
				a.clientsMu.Lock()
				a.loadClientsLocked()
				if rec, exists := a.clients[ip]; exists {
					isNewCountry = !a.hasCountryLocked(info.Country, ip)
					if rec.Country == "" {
						rec.Country = info.Country
					}
					if info.City != "" {
						rec.City = info.City
					}
					if info.ISP != "" {
						rec.ISP = info.ISP
					}
					if info.Lat != 0 || info.Lon != 0 {
						rec.Lat = info.Lat
						rec.Lon = info.Lon
					}
					a.clientsDirty = true
					a.saveClientsLocked()
				}
				a.clientsMu.Unlock()
				if isNewCountry {
					a.notifyNewCountryEmail(info.Country, info.CountryName, info.City, info.ISP, ip)
				}
			}
		}(targets)
	}
	jsonOut(w, 200, map[string]any{"queued": len(targets)})
}

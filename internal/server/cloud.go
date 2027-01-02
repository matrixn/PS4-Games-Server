// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"ps4server/internal/scanner"
	"ps4server/internal/storage"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	cloudMaxDepth     = 4
	cloudMaxDirs      = 120
	cloudMaxFiles     = 2000
	cloudScanTimeout  = 45 * time.Second
	cloudHTTPTimeout  = 12 * time.Second
	cloudMaxIndexBody = 4 * 1024 * 1024
)

var (
	reAnchorHref = regexp.MustCompile(`(?i)<a\s+[^>]*href=["']([^"'#]+)["'][^>]*>`)
	reNginxSize  = regexp.MustCompile(`(?i)<a\s+[^>]*href=["']([^"'#]+)["'][^>]*>[^<]*</a>\s+\S+\s+\S+\s+(\d+(?:\.\d+)?[KMGTP]?|-)\b`)
	reCloudTID   = regexp.MustCompile(`(?i)([A-Z]{4}\d{5})`)
)

// CloudFileEntry holds one discovered remote PKG file (e.g. from Feral Hosting Nginx).
type CloudFileEntry struct {
	RelPath       string         `json:"rel_path"`
	Name          string         `json:"name"`
	TitleID       string         `json:"title_id,omitempty"`
	ContentID     string         `json:"content_id,omitempty"`
	Region        string         `json:"region,omitempty"`
	Type          string         `json:"type"` // "game" | "update" | "dlc"
	Version       string         `json:"version,omitempty"`
	Firmware      string         `json:"min_fw,omitempty"`
	SizeBytes     int64          `json:"size_bytes"`
	Category      string         `json:"category"`
	Downloading   bool           `json:"downloading,omitempty"`
	HasRusVariant bool           `json:"has_rus_variant,omitempty"`
	Inspected     bool           `json:"inspected,omitempty"`
	CoverFile     string         `json:"cover_file,omitempty"`
	PkgMeta       *ps4.PkgMeta   `json:"pkg_meta,omitempty"`
	IGDB          map[string]any `json:"igdb,omitempty"`
}

func classifyCloudFilename(raw string, ignoreRus bool) (matched bool, downloading bool, cleanPkgName string) {
	if ignoreRus && ps4.ShouldIgnoreFilename(raw) {
		return false, false, raw
	}
	low := strings.ToLower(raw)
	switch {
	case strings.HasSuffix(low, ".pkg"):
		return true, false, raw
	case strings.HasSuffix(low, ".pkg.part"):
		return true, true, raw[:len(raw)-len(".part")]
	case strings.HasSuffix(low, ".pkg.!qb"):
		return true, true, raw[:len(raw)-len(".!qb")]
	default:
		return false, false, raw
	}
}

// CloudCatalogCache persists indexed remote PKG entries on disk.
type CloudCatalogCache struct {
	ScannedAt  string           `json:"scanned_at,omitempty"`
	Provider   string           `json:"provider,omitempty"`
	BaseURL    string           `json:"base_url,omitempty"`
	TotalBytes int64            `json:"total_bytes"`
	LastError  string           `json:"last_error,omitempty"`
	Files      []CloudFileEntry `json:"files"`
}

func (a *App) cloudCachePath() string {
	return filepath.Join(a.initial.DataDir, "cloud_catalog.json")
}

func (a *App) loadCloudCacheLocked() CloudCatalogCache {
	if a.cloudLoaded {
		return a.cloudCache
	}
	a.cloudLoaded = true
	a.cloudCache = CloudCatalogCache{Files: []CloudFileEntry{}}
	b, err := os.ReadFile(a.cloudCachePath())
	if err != nil {
		return a.cloudCache
	}
	var cache CloudCatalogCache
	if json.Unmarshal(b, &cache) == nil {
		if cache.Files == nil {
			cache.Files = []CloudFileEntry{}
		}
		a.cloudCache = cache
	}
	return a.cloudCache
}

func (a *App) saveCloudCacheLocked(cache CloudCatalogCache) error {
	a.cloudLoaded = true
	a.cloudCache = cache
	return storage.JSON(a.cloudCachePath(), cache)
}

func cloudStorageMode(c config.Config) string {
	switch strings.ToLower(strings.TrimSpace(c.Cloud.StorageMode)) {
	case "internal", "cloud", "both":
		return strings.ToLower(strings.TrimSpace(c.Cloud.StorageMode))
	default:
		return "both"
	}
}

func cloudCategory(c config.Config) string {
	cat := strings.TrimSpace(c.Cloud.Category)
	if !config.SafeName.MatchString(cat) {
		return "games"
	}
	return cat
}

func parseHumanSize(raw string) int64 {
	s := strings.TrimSpace(strings.ToUpper(raw))
	if s == "" || s == "-" {
		return 0
	}
	mult := int64(1)
	if len(s) > 1 {
		switch s[len(s)-1] {
		case 'K':
			mult = 1024
			s = s[:len(s)-1]
		case 'M':
			mult = 1024 * 1024
			s = s[:len(s)-1]
		case 'G':
			mult = 1024 * 1024 * 1024
			s = s[:len(s)-1]
		case 'T':
			mult = 1024 * 1024 * 1024 * 1024
			s = s[:len(s)-1]
		}
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f <= 0 {
		return 0
	}
	return int64(f * float64(mult))
}

func parseAutoindexSizes(htmlBody string) map[string]int64 {
	out := map[string]int64{}
	for _, m := range reNginxSize.FindAllStringSubmatch(htmlBody, -1) {
		if len(m) >= 3 {
			if sz := parseHumanSize(m[2]); sz > 0 {
				out[m[1]] = sz
			}
		}
	}
	return out
}

func parseCloudPackageMeta(relPath, cat string, sizeBytes int64) CloudFileEntry {
	_, downloading, cleanRel := classifyCloudFilename(relPath, false)
	base := path.Base(cleanRel)
	clean := strings.TrimSuffix(base, filepath.Ext(base))
	pkgType := "game"
	low := strings.ToLower(cleanRel)
	switch {
	case strings.Contains(low, "dlc") || strings.Contains(low, "addon") || strings.Contains(low, "add-on"):
		pkgType = "dlc"
	case strings.Contains(low, "update") || strings.Contains(low, "patch") || strings.Contains(low, "-a0"):
		pkgType = "update"
	}
	fm := ps4.ParseFilename("cloud", cleanRel, pkgType)
	tid := ""
	if m := reCloudTID.FindStringSubmatch(cleanRel); len(m) >= 2 {
		tid = strings.ToUpper(m[1])
	}
	name := strings.ReplaceAll(strings.ReplaceAll(clean, "_", " "), ".", " ")
	name = strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(name, " "))
	if name == "" {
		name = base
	}
	ver := fm.ParsedVersion
	if ver == "" {
		ver = fm.AppVersion
	}
	if ver == "" {
		ver = "01.00"
	}
	return CloudFileEntry{
		RelPath:     strings.TrimLeft(relPath, "/"),
		Name:        name,
		TitleID:     tid,
		Type:        pkgType,
		Version:     ver,
		Firmware:    fm.FirmwareTarget,
		SizeBytes:   sizeBytes,
		Category:    cat,
		Downloading: downloading,
	}
}

func cloudJoinURL(baseRaw, rel string, token string) string {
	base := strings.TrimRight(strings.TrimSpace(baseRaw), "/")
	parts := strings.Split(strings.TrimLeft(rel, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	full := base + "/" + strings.Join(parts, "/")
	if tok := strings.TrimSpace(token); tok != "" {
		sep := "?"
		if strings.Contains(full, "?") {
			sep = "&"
		}
		full += sep + "token=" + url.QueryEscape(tok)
	}
	return full
}

func cloudHTTPGet(ctx context.Context, client *http.Client, targetURL, user, pass string) (string, string, int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, cloudMaxIndexBody))
	return string(body), resp.Header.Get("Content-Type"), resp.StatusCode, err
}

func scanCloudSource(ctx context.Context, cc config.CloudConfig, ignoreRus bool) ([]CloudFileEntry, int64, error) {
	baseURL := strings.TrimSpace(cc.BaseURL)
	if baseURL == "" {
		return nil, 0, fmt.Errorf("cloud base_url is empty")
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	startURL := strings.TrimSpace(cc.IndexURL)
	if startURL == "" {
		startURL = baseURL
	}
	cat := cloudCategory(config.Config{Cloud: cc})
	client := &http.Client{Timeout: cloudHTTPTimeout}

	firstURL := startURL
	if tok := strings.TrimSpace(cc.Token); tok != "" && !strings.Contains(firstURL, "token=") {
		sep := "?"
		if strings.Contains(firstURL, "?") {
			sep = "&"
		}
		firstURL += sep + "token=" + url.QueryEscape(tok)
	}
	body, ct, status, err := cloudHTTPGet(ctx, client, firstURL, cc.Username, cc.Password)
	if err != nil {
		return nil, 0, err
	}
	if status < 200 || status >= 300 {
		return nil, 0, fmt.Errorf("remote server returned HTTP %d", status)
	}

	// Mode 1: JSON index (supports array of {path,size} or strings)
	if strings.Contains(strings.ToLower(ct), "json") || strings.HasPrefix(strings.TrimSpace(body), "[") || strings.HasPrefix(strings.TrimSpace(body), "{") {
		var files []CloudFileEntry
		var total int64
		var objList []struct {
			Path string `json:"path"`
			Name string `json:"name"`
			Size int64  `json:"size"`
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(body), &objList) == nil {
			for _, it := range objList {
				rel := strings.TrimLeft(strings.TrimSpace(it.Path), "/")
				if rel == "" {
					rel = strings.TrimLeft(strings.TrimSpace(it.Name), "/")
				}
				if matched, _, _ := classifyCloudFilename(rel, ignoreRus); !matched || strings.Contains(rel, "..") {
					continue
				}
				ent := parseCloudPackageMeta(rel, cat, it.Size)
				total += ent.SizeBytes
				files = append(files, ent)
				if len(files) >= cloudMaxFiles {
					break
				}
			}
			return files, total, nil
		}
	}

	// Mode 2: Recursive Nginx / Apache HTML autoindex scan
	type dirJob struct {
		rel   string
		depth int
	}
	queue := []dirJob{{rel: "", depth: 0}}
	visitedDirs := map[string]bool{"": true}
	seenFiles := map[string]bool{}
	ignoredRusKeys := map[string]bool{}
	var files []CloudFileEntry
	var total int64
	dirCount := 0

	for len(queue) > 0 && dirCount < cloudMaxDirs && len(files) < cloudMaxFiles {
		cur := queue[0]
		queue = queue[1:]
		dirCount++
		var page string
		if cur.depth == 0 {
			page = body
		} else {
			dirURL := cloudJoinURL(baseURL, cur.rel, cc.Token)
			if !strings.HasSuffix(dirURL, "/") {
				dirURL += "/"
			}
			var code int
			page, _, code, err = cloudHTTPGet(ctx, client, dirURL, cc.Username, cc.Password)
			if err != nil || code < 200 || code >= 300 {
				continue
			}
		}
		sizes := parseAutoindexSizes(page)
		for _, m := range reAnchorHref.FindAllStringSubmatch(page, -1) {
			if len(m) < 2 {
				continue
			}
			href := strings.TrimSpace(m[1])
			if href == "" || href == "../" || href == "./" || strings.HasPrefix(href, "?") || strings.HasPrefix(href, "/") || strings.Contains(href, "://") {
				continue
			}
			unesc, uerr := url.PathUnescape(href)
			if uerr != nil || strings.Contains(unesc, "..") {
				continue
			}
			if strings.HasSuffix(unesc, "/") {
				if cur.depth >= cloudMaxDepth {
					continue
				}
				subRel := strings.TrimLeft(cur.rel+unesc, "/")
				if !visitedDirs[subRel] {
					visitedDirs[subRel] = true
					queue = append(queue, dirJob{rel: subRel, depth: cur.depth + 1})
				}
				continue
			}
			if matched, _, _ := classifyCloudFilename(unesc, ignoreRus); !matched {
				if ignoreRus && ps4.ShouldIgnoreFilename(unesc) {
					ignoredRusKeys[ps4.VariantMatchKey(unesc)] = true
				}
				continue
			}
			relFile := strings.TrimLeft(cur.rel+unesc, "/")
			if seenFiles[relFile] {
				continue
			}
			seenFiles[relFile] = true
			ent := parseCloudPackageMeta(relFile, cat, sizes[href])
			total += ent.SizeBytes
			files = append(files, ent)
			if len(files) >= cloudMaxFiles {
				break
			}
		}
	}
	for i := range files {
		if ignoredRusKeys[ps4.VariantMatchKey(files[i].RelPath)] {
			files[i].HasRusVariant = true
		}
	}
	return files, total, nil
}

func (a *App) buildCloudCatalogs(c config.Config) map[string]scanner.Catalog {
	out := map[string]scanner.Catalog{}
	if !c.Cloud.Enabled {
		return out
	}
	a.mu.Lock()
	cache := a.loadCloudCacheLocked()
	a.mu.Unlock()
	if len(cache.Files) == 0 {
		return out
	}
	origin := c.Downloads()
	for _, f := range cache.Files {
		// Never advertise incomplete .pkg.part / .pkg.!qb files as installable on PS4 feeds.
		if f.Downloading {
			continue
		}
		catName := f.Category
		if !config.SafeName.MatchString(catName) {
			catName = "games"
		}
		cat, ok := out[catName]
		if !ok {
			cat = scanner.Catalog{Data: map[string]scanner.Record{}}
		}
		parts := strings.Split(f.RelPath, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		pkgURL := origin + "/cloud/pkg/" + strings.Join(parts, "/")
		var tidPtr *string
		if f.TitleID != "" {
			tid := f.TitleID
			tidPtr = &tid
		}
		var fwPtr *string
		if f.Firmware != "" {
			fw := f.Firmware
			fwPtr = &fw
		}
		fm := ps4.ParseFilename("cloud", f.RelPath, f.Type)
		var cidPtr *string
		if f.ContentID != "" {
			cid := f.ContentID
			cidPtr = &cid
		}
		var coverPtr *string
		if f.CoverFile != "" {
			cu := origin + "/covers/" + f.CoverFile
			coverPtr = &cu
		}
		region := f.Region
		if region == "" {
			region = "Cloud"
		}
		igdbObj := map[string]any{}
		for k, v := range f.IGDB {
			igdbObj[k] = v
		}
		igdbObj["source"] = "cloud"
		igdbObj["provider"] = c.Cloud.Provider
		if f.HasRusVariant {
			igdbObj["has_rus_variant"] = true
			fm.Tags = append(fm.Tags, "RUS variant")
		}
		// Fall back to IGDB cover URL when no embedded icon0.png was extracted.
		if coverPtr == nil {
			if rawCover, ok := igdbObj["cover_url"].(string); ok && strings.TrimSpace(rawCover) != "" {
				cu := strings.TrimSpace(rawCover)
				coverPtr = &cu
			}
		}
		rec := scanner.Record{
			Region:    region,
			TitleID:   tidPtr,
			ContentID: cidPtr,
			Type:      f.Type,
			Name:      f.Name,
			Version:   f.Version,
			Size:      strconv.FormatInt(f.SizeBytes, 10),
			Firmware:  fwPtr,
			CoverURL:  coverPtr,
			FileInfo:  &fm,
			PkgMeta:   f.PkgMeta,
			IGDB:      igdbObj,
		}
		cat.Data[pkgURL] = rec
		out[catName] = cat
	}
	return out
}

// effectiveCatalogs returns catalogs according to configured storage_mode ("internal" | "cloud" | "both").
func (a *App) effectiveCatalogs(c config.Config) map[string]scanner.Catalog {
	mode := cloudStorageMode(c)
	out := map[string]scanner.Catalog{}
	if mode == "internal" || mode == "both" {
		for k, v := range a.Engine().Catalogs(c) {
			copied := scanner.Catalog{Data: make(map[string]scanner.Record, len(v.Data))}
			for urlKey, rec := range v.Data {
				copied.Data[urlKey] = rec
			}
			out[k] = copied
		}
	}
	if mode == "cloud" || mode == "both" {
		for k, v := range a.buildCloudCatalogs(c) {
			dst, ok := out[k]
			if !ok {
				dst = scanner.Catalog{Data: map[string]scanner.Record{}}
			}
			for urlKey, rec := range v.Data {
				dst.Data[urlKey] = rec
			}
			out[k] = dst
		}
	}
	return out
}

// serveCloudPKG handles /cloud/pkg/<relpath> with HTTP 302 direct redirect (default) or NAS proxy.
func (a *App) serveCloudPKG(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	if !c.Cloud.Enabled || strings.TrimSpace(c.Cloud.BaseURL) == "" {
		fail(w, 404, "cloud storage is not enabled")
		return
	}
	rawRel := strings.TrimPrefix(r.URL.Path, "/cloud/pkg/")
	unesc, err := url.PathUnescape(rawRel)
	if err != nil || unesc == "" || strings.Contains(unesc, "..") || !strings.HasSuffix(strings.ToLower(unesc), ".pkg") {
		fail(w, 400, "invalid cloud package path")
		return
	}
	target := cloudJoinURL(c.Cloud.BaseURL, unesc, c.Cloud.Token)
	if !c.Cloud.ProxyDownloads {
		a.Engine().Log("Cloud 302 redirect -> " + unesc)
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	// Optional proxy mode (streams via NAS with Range header pass-through).
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		fail(w, 502, "bad cloud target URL")
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	if c.Cloud.Username != "" {
		req.SetBasicAuth(c.Cloud.Username, c.Cloud.Password)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail(w, 502, "failed to reach cloud storage: "+err.Error())
		return
	}
	defer resp.Body.Close()
	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != "HEAD" {
		_, _ = io.Copy(w, resp.Body)
	}
}

func redactedCloudResp(c config.Config, cache CloudCatalogCache) map[string]any {
	readyCount := 0
	downloadingCount := 0
	for _, f := range cache.Files {
		if f.Downloading {
			downloadingCount++
		} else {
			readyCount++
		}
	}
	filesOut := cache.Files
	if filesOut == nil {
		filesOut = []CloudFileEntry{}
	}
	return map[string]any{
		"enabled":           c.Cloud.Enabled,
		"provider":          c.Cloud.Provider,
		"base_url":          c.Cloud.BaseURL,
		"index_url":         c.Cloud.IndexURL,
		"category":          cloudCategory(c),
		"username":          c.Cloud.Username,
		"password_set":      c.Cloud.Password != "",
		"token_set":         c.Cloud.Token != "",
		"storage_mode":      cloudStorageMode(c),
		"proxy_downloads":   c.Cloud.ProxyDownloads,
		"scanned_at":        cache.ScannedAt,
		"file_count":        readyCount,
		"downloading_count": downloadingCount,
		"total_count":       len(filesOut),
		"total_bytes":       cache.TotalBytes,
		"last_error":        cache.LastError,
		"files":             filesOut,
	}
}

func (a *App) cloudAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		c := a.Config()
		a.mu.Lock()
		cache := a.loadCloudCacheLocked()
		a.mu.Unlock()
		jsonOut(w, 200, redactedCloudResp(c, cache))
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var b struct {
		Enabled        bool   `json:"enabled"`
		Provider       string `json:"provider"`
		BaseURL        string `json:"base_url"`
		IndexURL       string `json:"index_url"`
		Category       string `json:"category"`
		Username       string `json:"username"`
		Password       string `json:"password"`
		Token          string `json:"token"`
		StorageMode    string `json:"storage_mode"`
		ProxyDownloads bool   `json:"proxy_downloads"`
	}
	if !decode(w, r, &b) {
		return
	}
	a.mu.Lock()
	next := a.cfg
	next.Cloud.Enabled = b.Enabled
	next.Cloud.Provider = strings.TrimSpace(b.Provider)
	if next.Cloud.Provider == "" {
		next.Cloud.Provider = "feral"
	}
	next.Cloud.BaseURL = strings.TrimSpace(b.BaseURL)
	next.Cloud.IndexURL = strings.TrimSpace(b.IndexURL)
	cat := strings.TrimSpace(b.Category)
	if cat == "" || !config.SafeName.MatchString(cat) {
		cat = "games"
	}
	next.Cloud.Category = cat
	next.Cloud.Username = strings.TrimSpace(b.Username)
	if b.Password != "" {
		next.Cloud.Password = b.Password
	}
	if b.Token != "" {
		next.Cloud.Token = b.Token
	}
	sm := strings.ToLower(strings.TrimSpace(b.StorageMode))
	if sm != "internal" && sm != "cloud" && sm != "both" {
		sm = "both"
	}
	next.Cloud.StorageMode = sm
	next.Cloud.ProxyDownloads = b.ProxyDownloads
	if err := next.Validate(); err != nil {
		a.mu.Unlock()
		fail(w, 400, err.Error())
		return
	}
	if err := storage.JSON(a.path, next); err != nil {
		a.mu.Unlock()
		fail(w, 500, "failed to save config")
		return
	}
	a.cfg = next
	cache := a.loadCloudCacheLocked()
	a.mu.Unlock()
	jsonOut(w, 200, redactedCloudResp(next, cache))
}

func (a *App) cloudTestAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		BaseURL  string `json:"base_url"`
		IndexURL string `json:"index_url"`
		Username string `json:"username"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	_ = decode(w, r, &b)
	c := a.Config()
	cc := c.Cloud
	if strings.TrimSpace(b.BaseURL) != "" {
		cc.BaseURL = strings.TrimSpace(b.BaseURL)
	}
	if strings.TrimSpace(b.IndexURL) != "" {
		cc.IndexURL = strings.TrimSpace(b.IndexURL)
	}
	if b.Username != "" {
		cc.Username = strings.TrimSpace(b.Username)
	}
	if b.Password != "" {
		cc.Password = b.Password
	}
	if b.Token != "" {
		cc.Token = b.Token
	}
	ctx, cancel := context.WithTimeout(r.Context(), cloudScanTimeout)
	defer cancel()
	files, total, err := scanCloudSource(ctx, cc, c.Scan.IgnoreRusOnly)
	if err != nil {
		fail(w, 502, "Connection failed: "+err.Error())
		return
	}
	readyCount := 0
	downloadingCount := 0
	for _, f := range files {
		if f.Downloading {
			downloadingCount++
		} else {
			readyCount++
		}
	}
	jsonOut(w, 200, map[string]any{
		"ok":                true,
		"file_count":        readyCount,
		"downloading_count": downloadingCount,
		"total_count":       len(files),
		"total_bytes":       total,
	})
}

func (a *App) cloudScanAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	c := a.Config()
	if !c.Cloud.Enabled || strings.TrimSpace(c.Cloud.BaseURL) == "" {
		fail(w, 400, "enable cloud storage and set base_url first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	files, total, err := scanCloudSource(ctx, c.Cloud, c.Scan.IgnoreRusOnly)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	a.mu.Lock()
	cache := a.loadCloudCacheLocked()
	prevFiles := append([]CloudFileEntry(nil), cache.Files...)
	a.mu.Unlock()
	if err != nil {
		a.mu.Lock()
		cache.LastError = err.Error()
		_ = a.saveCloudCacheLocked(cache)
		a.mu.Unlock()
		fail(w, 502, "Cloud scan failed: "+err.Error())
		return
	}
	// Enrich ready cloud PKGs via HTTP Range (param.sfo + icon0.png) and IGDB (covers, screenshots, trailers, descriptions).
	files = a.enrichCloudFiles(ctx, c, files, prevFiles)
	total = 0
	for _, f := range files {
		total += f.SizeBytes
	}
	a.mu.Lock()
	cache = CloudCatalogCache{
		ScannedAt:  nowStr,
		Provider:   c.Cloud.Provider,
		BaseURL:    c.Cloud.BaseURL,
		TotalBytes: total,
		Files:      files,
	}
	_ = a.saveCloudCacheLocked(cache)
	a.mu.Unlock()
	jsonOut(w, 200, redactedCloudResp(c, cache))
}

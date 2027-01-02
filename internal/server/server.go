// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/metadata"
	"ps4server/internal/ps4"
	"ps4server/internal/scanner"
	"ps4server/internal/storage"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Version and ReleaseDate are set from main at startup so the UI matches the build tag.
var Version = "dev"
var ReleaseDate = "dev"

//go:embed ui/*
var assets embed.FS

type session struct {
	CSRF     string
	Expires  time.Time
	Setup    bool
	UserID   string
	Email    string
	Name     string
	Role     string
	Provider string
}
type attempt struct {
	Count int
	Since time.Time
}
type videoLogEntry struct {
	Time       string `json:"time"`
	VideoID    string `json:"video_id"`
	IP         string `json:"ip"`
	Status     int    `json:"status"`
	Cached     bool   `json:"cached"`
	DurationMs int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
	Stack      string `json:"stack,omitempty"`
}
type apiLogEntry struct {
	Time       string `json:"time"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	IP         string `json:"ip"`
	Status     int    `json:"status"`
	DurationMs int64  `json:"duration_ms"`
}
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

type cachedStream struct {
	URL     string
	Expires time.Time
}
type taskStatus struct {
	ID      string   `json:"id"`
	Running bool     `json:"running"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Phase   string   `json:"phase"`
	Current string   `json:"current"`
	LastRun string   `json:"last_run,omitempty"`
	Error   string   `json:"error,omitempty"`
	Logs    []string `json:"logs"`
}

type App struct {
	mu              sync.Mutex
	cfg             config.Config
	initial         config.Config
	path            string
	engine          *scanner.Engine
	token           string
	sessions        map[string]session
	onlineUsers     map[string]time.Time
	attempts        map[string]attempt
	captchas        map[string]captchaEntry
	streamCache     map[string]cachedStream
	videoBusy       map[string]bool
	videoMu         sync.Mutex
	videoTask       bool
	hlsMu           sync.Mutex
	hlsActive       map[string]bool
	hlsErr          map[string]string
	taskMu          sync.Mutex
	taskStates      map[string]*taskStatus
	apiLogs         []apiLogEntry
	videoLogs       []videoLogEntry
	clientsMu       sync.Mutex
	clientsWG       sync.WaitGroup
	clientsLoaded   bool
	clientsDirty    bool
	clientsLastSave time.Time
	clients         map[string]*ClientRecord
	geoInflight     map[string]bool
	geoLoaded       bool
	geoPersist      map[string]GeoInfo
	dlHistoryLoaded bool
	dlHistory       []GlobalDownloadEntry
	invitesLoaded   bool
	invites         []InviteCode
	cloudLoaded     bool
	cloudCache      CloudCatalogCache
	activeDownloads map[uint64]*ActiveDownload
	nextDownloadID  uint64
	ctx             context.Context
	stop            context.CancelFunc
	dataLock        *storage.Lock
}

func New(ctx context.Context, path string, c config.Config) (*App, error) {
	dataLock, err := storage.Acquire(filepath.Join(c.DataDir, ".writer.lock"))
	if err != nil {
		return nil, err
	}
	e, err := scanner.New(c)
	if err != nil {
		dataLock.Close()
		return nil, err
	}
	ctx, stop := context.WithCancel(ctx)
	e.Enricher = metadata.New()
	e.RestoreMetadata(ctx, c)
	a := &App{cfg: c, initial: c, path: path, engine: e, ctx: ctx, stop: stop, dataLock: dataLock, sessions: map[string]session{}, onlineUsers: map[string]time.Time{}, attempts: map[string]attempt{}, streamCache: map[string]cachedStream{}, videoBusy: map[string]bool{}, hlsActive: map[string]bool{}, hlsErr: map[string]string{}, taskStates: map[string]*taskStatus{}}
	if !c.Configured {
		a.token = config.Token()
	}
	return a, nil
}

// Close cancels jobs before releasing the data writer lock. Stop HTTP requests first.
func (a *App) Close() error {
	a.stop()
	a.flushClients()
	engine := a.Engine()
	engine.Cancel()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for engine.Status().Running {
		select {
		case <-deadline.C:
			return fmt.Errorf("scan did not stop; data lock retained")
		case <-time.After(time.Millisecond):
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dataLock.Close()
}
func (a *App) SetupToken() string      { a.mu.Lock(); defer a.mu.Unlock(); return a.token }
func (a *App) Engine() *scanner.Engine { a.mu.Lock(); defer a.mu.Unlock(); return a.engine }
func (a *App) Config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.cfg
	c.DataDir = a.initial.DataDir
	c.Listen = a.initial.Listen
	c.DownloadListen = a.initial.DownloadListen
	return c
}
func (a *App) Schedule() {
	go func() { tick := time.NewTicker(time.Second); defer tick.Stop(); a.schedule(tick.C, time.Now()) }()
}
func (a *App) schedule(ticks <-chan time.Time, started time.Time) {
	last := started
	lastImageCache := started
	lastVideoCache := started.Add(-57 * time.Minute)  // Run initial 1080p pre-cache ~3 min after startup
	lastClientSync := started.Add(-358 * time.Minute) // Check GitHub latest client PKG ~2 min after startup
	lastLogPrune := started
	if c := a.Config(); c.Configured && c.Scan.Startup {
		mode := cloudStorageMode(c)
		if mode == "internal" || mode == "both" {
			a.Engine().Start(a.ctx, c, false)
		}
		if (mode == "cloud" || mode == "both") && a.hasEnabledCloudSource(c) {
			go a.runCloudScanTask(a.ctx, c, false)
		}
	}
	for {
		select {
		case <-a.ctx.Done():
			a.Engine().Cancel()
			return
		case now, ok := <-ticks:
			if !ok {
				return
			}
			c := a.Config()
			if c.Configured && c.Scan.IntervalMinutes > 0 && now.Sub(last) >= time.Duration(c.Scan.IntervalMinutes)*time.Minute {
				mode := cloudStorageMode(c)
				started := false
				if mode == "internal" || mode == "both" {
					if a.Engine().Start(a.ctx, c, false) == nil {
						started = true
					}
				}
				if (mode == "cloud" || mode == "both") && a.hasEnabledCloudSource(c) {
					go a.runCloudScanTask(a.ctx, c, false)
					started = true
				}
				if started {
					last = now
				}
			}
			if c.Configured && now.Sub(lastImageCache) >= time.Hour {
				lastImageCache = now
				go a.cacheArtworkTask(a.ctx, c, false)
			}
			if c.Configured && now.Sub(lastVideoCache) >= time.Hour {
				lastVideoCache = now
				go a.cacheVideosTask(a.ctx, c, false)
			}
			if now.Sub(lastClientSync) >= 6*time.Hour {
				lastClientSync = now
				go a.syncClientReleaseTask(a.ctx, c, false)
			}
			if now.Sub(lastLogPrune) >= 6*time.Hour {
				lastLogPrune = now
				a.pruneOldLogs(7 * 24 * time.Hour)
			}
			a.emailSchedulerTick(now)
		}
	}
}

func (a *App) pruneOldLogs(maxAge time.Duration) {
	cutoff := time.Now().UTC().Add(-maxAge)
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.apiLogs) > 0 {
		kept := a.apiLogs[:0]
		for _, e := range a.apiLogs {
			if ts, err := time.Parse(time.RFC3339, e.Time); err != nil || ts.After(cutoff) {
				kept = append(kept, e)
			}
		}
		a.apiLogs = kept
	}
	if len(a.videoLogs) > 0 {
		kept := a.videoLogs[:0]
		for _, e := range a.videoLogs {
			if ts, err := time.Parse(time.RFC3339, e.Time); err != nil || ts.After(cutoff) {
				kept = append(kept, e)
			}
		}
		a.videoLogs = kept
	}
}

func (a *App) withLocalCovers(c config.Config, cats map[string]scanner.Catalog) map[string]scanner.Catalog {
	coversDir := c.CoversDir()
	pub := strings.TrimRight(c.PublicURL, "/")
	for catKey, cat := range cats {
		for urlKey, rec := range cat.Data {
			if rec.TitleID == nil || *rec.TitleID == "" || rec.CoverURL == nil || *rec.CoverURL == "" {
				continue
			}
			if strings.Contains(*rec.CoverURL, "/covers/") {
				continue
			}
			base := filepath.Base(*rec.TitleID)
			for _, ext := range []string{".png", ".jpg", ".jpeg"} {
				fileName := base + ext
				if ps4.ValidImageFile(filepath.Join(coversDir, fileName)) {
					local := "/covers/" + fileName
					if pub != "" {
						local = pub + local
					}
					rec.CoverURL = &local
					cat.Data[urlKey] = rec
					break
				}
			}
		}
		cats[catKey] = cat
	}
	return cats
}

func clientRemoteIP(remoteAddr string) string {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil || ip == "" {
		return strings.TrimSpace(remoteAddr)
	}
	return ip
}
func (a *App) taskStart(id, phase string, total int, msg string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	if a.taskStates == nil {
		a.taskStates = map[string]*taskStatus{}
	}
	ts := &taskStatus{ID: id, Running: true, Done: 0, Total: total, Phase: phase, Current: msg, LastRun: time.Now().UTC().Format(time.RFC3339)}
	if msg != "" {
		ts.Logs = []string{time.Now().UTC().Format("15:04:05") + " " + msg}
	}
	a.taskStates[id] = ts
}

func (a *App) taskUpdate(id string, done, total int, current, logLine string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	if a.taskStates == nil {
		a.taskStates = map[string]*taskStatus{}
	}
	ts := a.taskStates[id]
	if ts == nil {
		ts = &taskStatus{ID: id}
		a.taskStates[id] = ts
	}
	ts.Done = done
	if total >= 0 {
		ts.Total = total
	}
	if current != "" {
		ts.Current = current
	}
	if logLine != "" {
		ts.Logs = append(ts.Logs, time.Now().UTC().Format("15:04:05")+" "+logLine)
		if len(ts.Logs) > 20 {
			ts.Logs = ts.Logs[len(ts.Logs)-20:]
		}
	}
}

func (a *App) taskFinish(id, phase, summary, errMsg string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	if a.taskStates == nil {
		a.taskStates = map[string]*taskStatus{}
	}
	ts := a.taskStates[id]
	if ts == nil {
		ts = &taskStatus{ID: id}
		a.taskStates[id] = ts
	}
	ts.Running = false
	ts.Phase = phase
	ts.LastRun = time.Now().UTC().Format(time.RFC3339)
	ts.Error = errMsg
	if errMsg != "" {
		ts.Current = errMsg
		ts.Logs = append(ts.Logs, time.Now().UTC().Format("15:04:05")+" ERROR: "+errMsg)
	} else if summary != "" {
		ts.Current = summary
		ts.Logs = append(ts.Logs, time.Now().UTC().Format("15:04:05")+" "+summary)
	}
	if len(ts.Logs) > 20 {
		ts.Logs = ts.Logs[len(ts.Logs)-20:]
	}
}

func (a *App) taskSnapshot(id string) taskStatus {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	if a.taskStates == nil || a.taskStates[id] == nil {
		return taskStatus{ID: id, Phase: "idle", Logs: []string{}}
	}
	src := a.taskStates[id]
	cp := *src
	cp.Logs = append([]string{}, src.Logs...)
	return cp
}

func (a *App) cacheArtworkTask(ctx context.Context, c config.Config, force bool) (int, int) {
	taskID := "cache-missing"
	if force {
		taskID = "cache-force"
	}
	coversDir := c.CoversDir()
	_ = os.MkdirAll(coversDir, 0700)
	type artItem struct {
		key, rawURL, dst string
	}
	var items []artItem
	totalGames, localOnly := 0, 0
	for _, cat := range a.effectiveCatalogs(c) {
		for _, rec := range cat.Data {
			totalGames++
			rawCover := ""
			if rec.CoverURL != nil && *rec.CoverURL != "" {
				rawCover = *rec.CoverURL
			}
			// Prefer remote IGDB artwork when rec.CoverURL is empty or already local during force replace.
			if rec.IGDB != nil {
				if igCov, ok := rec.IGDB["cover_url"].(string); ok && strings.HasPrefix(igCov, "http") {
					if rawCover == "" || (force && strings.Contains(rawCover, "/covers/")) {
						rawCover = igCov
					}
				}
			}
			if rawCover == "" || rec.TitleID == nil || *rec.TitleID == "" {
				continue
			}
			u, err := url.Parse(rawCover)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.HasPrefix(u.Path, "/covers/") {
				if strings.Contains(rawCover, "/covers/") {
					localOnly++
				}
				continue
			}
			ext := strings.ToLower(filepath.Ext(u.Path))
			if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
				ext = ".jpg"
			}
			items = append(items, artItem{key: *rec.TitleID, rawURL: rawCover, dst: filepath.Join(coversDir, filepath.Base(*rec.TitleID)+ext)})
		}
	}
	modeLabel := "missing artwork"
	if force {
		modeLabel = "all artwork (replace)"
	}
	if len(items) == 0 {
		msg := fmt.Sprintf("Done: 0 remote covers to cache in '%s' storage mode (%d catalog item(s), %d already using local/embedded covers).", cloudStorageMode(c), totalGames, localOnly)
		a.taskStart(taskID, "running", 0, msg)
		a.taskFinish(taskID, "complete", msg, "")
		return 0, 0
	}
	a.taskStart(taskID, "running", len(items), fmt.Sprintf("Checking %d items (%s, storage=%s)...", len(items), modeLabel, cloudStorageMode(c)))
	checked, updated, skipped, failed := 0, 0, 0, 0
	for _, it := range items {
		select {
		case <-ctx.Done():
			a.taskFinish(taskID, "cancelled", fmt.Sprintf("Cancelled at %d/%d (%d updated).", checked, len(items), updated), "")
			return checked, updated
		default:
		}
		checked++
		if !force && ps4.ValidImageFile(it.dst) {
			skipped++
			a.taskUpdate(taskID, checked, len(items), fmt.Sprintf("Skipped %s (cached)", it.key), "")
			continue
		}
		a.taskUpdate(taskID, checked-1, len(items), fmt.Sprintf("Downloading cover %s...", it.key), "")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, it.rawURL, nil)
		if err != nil {
			failed++
			continue
		}
		artClient := &http.Client{Timeout: 15 * time.Second}
		resp, err := artClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			if resp != nil {
				resp.Body.Close()
			}
			failed++
			a.taskUpdate(taskID, checked, len(items), it.key+" failed", fmt.Sprintf("Failed %s", it.key))
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if err != nil || len(data) == 0 {
			failed++
			continue
		}
		tmp := it.dst + ".tmp"
		if os.WriteFile(tmp, data, 0600) == nil && ps4.ValidImageFile(tmp) && os.Rename(tmp, it.dst) == nil {
			updated++
			a.taskUpdate(taskID, checked, len(items), fmt.Sprintf("Cached %s", it.key), fmt.Sprintf("Cached %s (%d KB)", it.key, len(data)/1024))
		} else {
			_ = os.Remove(tmp)
			failed++
		}
	}
	a.taskFinish(taskID, "complete", fmt.Sprintf("Done: %d updated, %d skipped, %d failed (of %d).", updated, skipped, failed, checked), "")
	return checked, updated
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, s string) {
	jsonOut(w, status, map[string]string{"error": s})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		fail(w, 415, "application/json required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		fail(w, 400, "invalid request JSON")
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		fail(w, 400, "unexpected trailing JSON")
		return false
	}
	return true
}
func (a *App) Handler(downloadOnly bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		w = sw
		defer func() {
			a.recordClientHit(r)
			p := r.URL.Path
			if p == "/api/v1/logs" || p == "/api/v1/api-logs" || p == "/api/v1/library/status" || p == "/api/v1/status" || p == "/api/v1/presence" || p == "/health" {
				return
			}
			if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/video/") || strings.HasPrefix(p, "/pkg/") || strings.HasPrefix(p, "/feeds/") {
				ip, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil {
					ip = r.RemoteAddr
				}
				entry := apiLogEntry{
					Time:       time.Now().UTC().Format(time.RFC3339),
					Method:     r.Method,
					Path:       r.URL.RequestURI(),
					IP:         ip,
					Status:     sw.status,
					DurationMs: time.Since(started).Milliseconds(),
				}
				a.mu.Lock()
				a.apiLogs = append(a.apiLogs, entry)
				if len(a.apiLogs) > 500 {
					a.apiLogs = a.apiLogs[len(a.apiLogs)-500:]
				}
				a.mu.Unlock()
				if sw.status >= 500 && !strings.HasPrefix(p, "/api/v1/email/") {
					a.notifyErrorAlert("SERVER", fmt.Sprintf("HTTP %d on %s %s", sw.status, r.Method, p), fmt.Sprintf("Client IP: %s · Duration: %dms", ip, entry.DurationMs), "")
				}
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https: http: data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-src https://www.youtube-nocookie.com; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Cache-Control", "no-store")
			if origin := r.Header.Get("Origin"); origin != "" {
				u, e := url.Parse(origin)
				if e != nil || u.Host != r.Host {
					fail(w, 403, "cross-origin request rejected")
					return
				}
			}
		}
		p := r.URL.Path
		if p == "/health" {
			jsonOut(w, 200, map[string]string{"status": "ok", "version": Version, "release_date": ReleaseDate})
			return
		}
		if p == "/video/stream" {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.videoStream(w, r)
			return
		}
		if strings.HasPrefix(p, "/video/play/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.videoPlay(w, r)
			return
		}
		if strings.HasPrefix(p, "/hls/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.hlsServe(w, r)
			return
		}
		if strings.HasPrefix(p, "/watch/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.watchPage(w, r)
			return
		}
		if strings.HasPrefix(p, "/cloud/pkg/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.serveCloudPKG(w, r)
			return
		}
		if strings.HasPrefix(p, "/pkg/") || strings.HasPrefix(p, "/covers/") || p == "/background" {
			if r.Method != "GET" && r.Method != "HEAD" {
				fail(w, 405, "GET or HEAD required")
				return
			}
			a.download(w, r)
			return
		}
		if p == "/downloads/playarr-client.pkg" || p == "/downloads/playarr-client-branded.pkg" || p == "/downloads/Playarr.self" || p == "/downloads/Playarr.self.sha256" {
			a.clientReleaseDownload(w, r)
			return
		}
		if downloadOnly {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(p, "/api/v1/") {
			w.Header().Set("Cache-Control", "no-store")
			a.api(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			fail(w, 405, "GET or HEAD required")
			return
		}
		if p == "/" || p == "/library" || p == "/setup" || p == "/login" || p == "/recovery" || p == "/confirm-code" || p == "/verify" || p == "/guide" || p == "/contact" || p == "/admin" || p == "/activate" || p == "/consoles" || p == "/saves" {
			c := a.Config()
			needAuth := p == "/admin" || p == "/activate" || p == "/consoles" || p == "/saves" || (c.Users.Enabled && (p == "/" || p == "/library"))
			if needAuth {
				s, ok := a.auth(r)
				if !ok || s.Setup {
					http.Redirect(w, r, "/login?next="+url.QueryEscape(p), 303)
					return
				}
				if p == "/admin" && s.Role != "admin" && s.UserID != "" {
					http.Redirect(w, r, "/consoles", 303)
					return
				}
			}
			if p == "/setup" && c.Configured {
				http.NotFound(w, r)
				return
			}
			a.asset(w, r, "index.html")
			return
		}
		if p == "/app.js" || p == "/guide.js" || p == "/analytics.js" || p == "/i18n.js" || p == "/leaflet.js" || p == "/leaflet.css" || p == "/style.css" || p == "/fallback.svg" || p == "/playarr-icon.png" || p == "/lang/en.json" || p == "/lang/ro.json" {
			a.asset(w, r, p[1:])
			return
		}
		if strings.HasPrefix(p, "/guide/") {
			name := strings.TrimPrefix(p, "/guide/")
			if reSafeGuideAsset.MatchString(name) {
				a.asset(w, r, "guide/"+name)
				return
			}
		}
		category := strings.TrimSuffix(strings.TrimPrefix(p, "/"), ".json")
		if strings.HasPrefix(category, "feeds/") {
			category = strings.TrimPrefix(category, "feeds/")
		}
		if config.SafeName.MatchString(category) {
			c := a.Config()
			cats := a.effectiveCatalogs(c)
			if _, ok := cats[category]; ok {
				jsonOut(w, 200, a.withLocalCovers(c, map[string]scanner.Catalog{category: cats[category]})[category])
				return
			}
		}
		http.NotFound(w, r)
	})
}
func (a *App) asset(w http.ResponseWriter, r *http.Request, name string) {
	b, e := assets.ReadFile("ui/" + name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	switch filepath.Ext(name) {
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		b = bytes.ReplaceAll(b, []byte("__PLAYARR_VERSION__"), []byte(Version))
		b = bytes.ReplaceAll(b, []byte("__PLAYARR_RELEASE_DATE__"), []byte(ReleaseDate))
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
}
func (a *App) auth(r *http.Request) (session, bool) {
	cookie, e := r.Cookie("ps4_session")
	if e != nil {
		return session{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[cookie.Value]
	if !ok || time.Now().After(s.Expires) {
		delete(a.sessions, cookie.Value)
		return session{}, false
	}
	return s, true
}
func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}
func (a *App) newSessionLocked(w http.ResponseWriter, r *http.Request, setup bool) session {
	for k, v := range a.sessions {
		if time.Now().After(v.Expires) {
			delete(a.sessions, k)
		}
	}
	if len(a.sessions) > 1000 {
		a.sessions = map[string]session{}
	}
	if old, e := r.Cookie("ps4_session"); e == nil {
		delete(a.sessions, old.Value)
	}
	timeoutMin := a.cfg.Users.SessionTimeoutMinutes
	if timeoutMin < 5 {
		timeoutMin = 720 // Default 12 hours
	}
	dur := time.Duration(timeoutMin) * time.Minute
	id := config.Token()
	s := session{CSRF: config.Token(), Expires: time.Now().Add(dur), Setup: setup, UserID: "admin", Role: "admin", Name: a.cfg.Admin.Username, Provider: "admin"}
	a.sessions[id] = s
	// SameSite=Lax is required so browsers send the session cookie on top-level GET
	// redirects returning from Google OAuth2 while still blocking cross-site POSTs.
	http.SetCookie(w, &http.Cookie{Name: "ps4_session", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPSRequest(r), MaxAge: int(dur.Seconds())})
	return s
}
func csrf(r *http.Request, s session) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(s.CSRF)) == 1
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	route := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if route == "feeds" && r.Method == "GET" {
		urls := map[string]string{}
		c := a.Config()
		for category := range a.effectiveCatalogs(c) {
			urls[category] = strings.TrimRight(c.PublicURL, "/") + "/feeds/" + category
		}
		jsonOut(w, 200, urls)
		return
	}
	if route == "library/status" && r.Method == "GET" {
		j := a.Engine().Status()
		// Public library progress deliberately omits server paths and private errors.
		jsonOut(w, 200, map[string]any{"running": j.Running, "phase": j.Phase,
			"visited": j.Visited, "total": j.Total, "metadata_done": j.MetadataDone,
			"metadata_total": j.MetadataTotal, "packages": len(a.Engine().Snapshot()),
			"warnings": len(j.Errors), "cancelled": j.Cancelled, "finished": j.Finished})
		return
	}
	if route == "library" && r.Method == "GET" {
		c := a.Config()
		jsonOut(w, 200, a.withLocalCovers(c, a.effectiveCatalogs(c)))
		return
	}
	if route == "setup/open" && r.Method == "POST" {
		var b struct {
			Token string `json:"token"`
		}
		if !decode(w, r, &b) {
			return
		}
		a.mu.Lock()
		valid := a.token != "" && !a.cfg.Configured && subtle.ConstantTimeCompare([]byte(b.Token), []byte(a.token)) == 1
		c := a.cfg.Redacted()
		secretSet := a.cfg.IGDB.ClientSecret != ""
		if !valid {
			a.mu.Unlock()
			fail(w, 403, "invalid or expired setup token")
			return
		}
		s := a.newSessionLocked(w, r, true)
		a.mu.Unlock()
		jsonOut(w, 200, map[string]any{"csrf": s.CSRF, "config": c, "igdb_secret_set": secretSet})
		return
	}
	if route == "taxonomy" && r.Method == "GET" {
		a.taxonomy(w, r)
		return
	}
	if route == "console/sync" {
		a.consoleSync(w, r)
		return
	}
	if route == "client/error" {
		a.clientErrorReport(w, r)
		return
	}
	if route == "auth/captcha" && r.Method == "GET" {
		a.newCaptcha(w, r)
		return
	}
	if strings.HasPrefix(route, "auth/captcha/") && strings.HasSuffix(route, ".png") && r.Method == "GET" {
		a.serveCaptchaPNG(w, r)
		return
	}
	if route == "auth/wallpapers" && r.Method == "GET" {
		a.authWallpapers(w, r)
		return
	}
	if route == "client/release" && r.Method == "GET" {
		a.clientReleaseAPI(w, r)
		return
	}
	if route == "guide/lang" && r.Method == "GET" {
		a.guideLangAPI(w, r)
		return
	}
	if route == "contact" && r.Method == "POST" {
		a.contactAPI(w, r)
		return
	}
	if route == "auth/providers" && r.Method == "GET" {
		a.authProviders(w, r)
		return
	}
	if route == "auth/google/start" && r.Method == "GET" {
		a.googleOAuthStart(w, r)
		return
	}
	if route == "auth/google/callback" && r.Method == "GET" {
		a.googleOAuthCallback(w, r)
		return
	}
	if route == "email/google/callback" && r.Method == "GET" {
		a.emailGoogleCallback(w, r)
		return
	}
	if route == "auth/register" && r.Method == "POST" {
		a.registerUser(w, r)
		return
	}
	if route == "auth/verify" {
		a.verifyEmailToken(w, r)
		return
	}
	if route == "auth/recovery/request" && r.Method == "POST" {
		a.recoveryRequest(w, r)
		return
	}
	if route == "auth/recovery/confirm" && r.Method == "POST" {
		a.recoveryConfirm(w, r)
		return
	}
	if route == "device/code" && r.Method == "POST" {
		a.deviceCode(w, r)
		return
	}
	if route == "device/poll" && r.Method == "GET" {
		a.devicePoll(w, r)
		return
	}
	if route == "saves/upload" && r.Method == "POST" {
		a.savesUpload(w, r)
		return
	}
	if route == "saves/download" && (r.Method == "GET" || r.Method == "HEAD") {
		a.savesDownload(w, r)
		return
	}
	if route == "saves" {
		a.savesListOrDelete(w, r)
		return
	}
	if route == "presence" && r.Method == "GET" {
		a.presenceAPI(w, r)
		return
	}
	if route == "auth/login" && r.Method == "POST" {
		a.login(w, r)
		return
	}
	s, ok := a.auth(r)
	if !ok {
		fail(w, 401, "login required")
		return
	}
	if !s.Setup {
		a.touchOnlineUser(s.UserID)
	}
	if r.Method != "GET" && r.Method != "HEAD" && !csrf(r, s) {
		fail(w, 403, "CSRF token required")
		return
	}
	if route == "auth/session" && r.Method == "GET" {
		c := a.Config()
		verified := true
		daysLeft := 0
		graceDeadline := ""
		if s.UserID != "" && s.UserID != "admin" {
			a.mu.Lock()
			st := a.loadUsersStore()
			a.mu.Unlock()
			for _, u := range st.Users {
				if u.ID == s.UserID {
					verified = isUserVerified(u)
					daysLeft = userDaysLeft(u, time.Now().UTC())
					graceDeadline = u.GraceDeadline
					break
				}
			}
		}
		userInfo := map[string]any{
			"id": s.UserID, "email": s.Email, "name": s.Name, "role": s.Role, "provider": s.Provider,
			"email_verified": verified, "days_left": daysLeft, "grace_deadline": graceDeadline,
		}
		resp := map[string]any{
			"csrf": s.CSRF, "setup": s.Setup,
			"expires_at": s.Expires.UTC().Format(time.RFC3339),
			"user":       userInfo,
		}
		if s.Role == "admin" || s.UserID == "" {
			resp["config"] = c.Redacted()
			resp["igdb_secret_set"] = c.IGDB.ClientSecret != ""
			resp["google_secret_set"] = c.Users.GoogleClientSecret != ""
		}
		jsonOut(w, 200, resp)
		return
	}
	if route == "auth/resend-verification" && r.Method == "POST" {
		a.resendVerification(w, r, s)
		return
	}
	if route == "auth/logout" && r.Method == "POST" {
		a.mu.Lock()
		if c, e := r.Cookie("ps4_session"); e == nil {
			delete(a.sessions, c.Value)
		}
		a.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "ps4_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		jsonOut(w, 200, map[string]bool{"ok": true})
		return
	}
	if route == "device/activate" {
		a.deviceActivate(w, r, s)
		return
	}
	if route == "consoles" {
		a.consolesAPI(w, r, s)
		return
	}
	if route == "users" {
		if s.Role != "admin" && s.UserID != "" {
			fail(w, 403, "admin access required")
			return
		}
		a.usersAdmin(w, r)
		return
	}
	if route == "setup" && r.Method == "PUT" && s.Setup {
		a.settings(w, r, true)
		return
	}
	if route == "directories" && r.Method == "GET" {
		a.directories(w, r)
		return
	}
	if s.Setup {
		fail(w, 403, "complete setup first")
		return
	}
	if s.Role != "admin" && s.UserID != "" {
		fail(w, 403, "admin access required")
		return
	}
	if route == "email" {
		a.emailAPI(w, r)
		return
	}
	if route == "email/google/start" && r.Method == "GET" {
		a.emailGoogleStart(w, r)
		return
	}
	if route == "email/google/disconnect" && r.Method == "POST" {
		a.emailGoogleDisconnect(w, r)
		return
	}
	if route == "email/test" && r.Method == "POST" {
		a.emailTest(w, r)
		return
	}
	if route == "email/preview" && r.Method == "GET" {
		a.emailPreview(w, r)
		return
	}
	switch route {
	case "favorites":
		if r.Method == "PUT" {
			var b struct {
				PackageURL string `json:"package_url"`
				Favorite   *bool  `json:"is_favorite"`
			}
			if !decode(w, r, &b) {
				return
			}
			if b.PackageURL == "" || b.Favorite == nil {
				fail(w, 400, "package_url and is_favorite are required")
				return
			}
			if err := a.Engine().SetFavorite(a.Config(), b.PackageURL, *b.Favorite); err != nil {
				if err == scanner.ErrPackageNotFound {
					fail(w, 404, err.Error())
				} else {
					fail(w, 500, "Could not save favorite. Check server storage permissions and free space.")
				}
				return
			}
			jsonOut(w, 200, map[string]bool{"is_favorite": *b.Favorite})
			return
		}
	case "exclusions":
		if r.Method == "PUT" {
			var b struct {
				PackageURL string `json:"package_url"`
				Excluded   *bool  `json:"is_excluded"`
			}
			if !decode(w, r, &b) {
				return
			}
			if b.PackageURL == "" || b.Excluded == nil {
				fail(w, 400, "package_url and is_excluded are required")
				return
			}
			if err := a.Engine().SetExcluded(a.Config(), b.PackageURL, *b.Excluded); err != nil {
				if err == scanner.ErrPackageNotFound {
					fail(w, 404, err.Error())
				} else {
					fail(w, 500, "Could not save exclusion. Check server storage permissions and free space.")
				}
				return
			}
			jsonOut(w, 200, map[string]bool{"is_excluded": *b.Excluded})
			return
		}
	case "settings":
		if r.Method == "GET" {
			a.mu.Lock()
			c := a.cfg.Redacted()
			a.mu.Unlock()
			jsonOut(w, 200, c)
			return
		}
		if r.Method == "PUT" {
			a.settings(w, r, false)
			return
		}
	case "status":
		if r.Method == "GET" {
			a.mu.Lock()
			restart := a.cfg.Listen != a.initial.Listen || a.cfg.DownloadListen != a.initial.DownloadListen || a.cfg.DataDir != a.initial.DataDir
			a.mu.Unlock()
			jsonOut(w, 200, map[string]any{"scan": a.Engine().Status(), "packages": len(a.Engine().Snapshot()), "restart_required": restart})
			return
		}
	case "audit":
		a.auditAPI(w, r)
		return
	case "clients":
		a.clientsAPI(w, r)
		return
	case "clients/alias":
		a.clientAliasAPI(w, r)
		return
	case "clients/geo-refresh":
		a.geoRefreshAPI(w, r)
		return
	case "downloads/history":
		a.downloadsHistoryAPI(w, r)
		return
	case "downloads/export.csv":
		a.downloadsExportCSVAPI(w, r)
		return
	case "analytics":
		a.analyticsAPI(w, r)
		return
	case "invites":
		a.invitesAPI(w, r, s)
		return
	case "cloud":
		a.cloudAPI(w, r)
		return
	case "cloud/test":
		a.cloudTestAPI(w, r)
		return
	case "cloud/scan":
		a.cloudScanAPI(w, r)
		return
	case "logs":
		if r.Method == "GET" {
			jsonOut(w, 200, a.Engine().Logs())
			return
		}
	case "scan":
		if r.Method == "POST" {
			var b struct {
				Force bool `json:"force"`
			}
			if !decode(w, r, &b) {
				return
			}
			c := a.Config()
			mode := cloudStorageMode(c)
			startedAny := false
			if mode == "internal" || mode == "both" {
				if e := a.Engine().Start(a.ctx, c, b.Force); e != nil && mode == "internal" {
					fail(w, 409, e.Error())
					return
				} else if e == nil {
					startedAny = true
				}
			}
			if (mode == "cloud" || mode == "both") && a.hasEnabledCloudSource(c) {
				go a.runCloudScanTask(a.ctx, c, b.Force)
				startedAny = true
			}
			if !startedAny && mode == "cloud" {
				fail(w, 400, "no active cloud storage sources configured")
				return
			}
			jsonOut(w, 202, map[string]any{"started": true, "storage_mode": mode})
			return
		}
	case "scan/cancel":
		if r.Method == "POST" {
			a.Engine().Cancel()
			jsonOut(w, 200, map[string]bool{"cancelled": true})
			return
		}
	case "tasks":
		if r.Method == "GET" {
			c := a.Config()
			interval := "Manual"
			if c.Scan.IntervalMinutes > 0 {
				interval = fmt.Sprintf("Every %d min", c.Scan.IntervalMinutes)
			}
			scanSt := a.Engine().Status()
			scanDone, scanTotal := scanSt.Visited, scanSt.Total
			if scanSt.Phase == "metadata" && scanSt.MetadataTotal > 0 {
				scanDone, scanTotal = scanSt.MetadataDone, scanSt.MetadataTotal
			}
			scanLogs := []string{}
			if scanSt.Current != "" {
				scanLogs = append(scanLogs, scanSt.Current)
			}
			for i := len(scanSt.Errors) - 1; i >= 0 && len(scanLogs) < 8; i-- {
				scanLogs = append(scanLogs, "WARN: "+scanSt.Errors[i])
			}
			scanStatus := taskStatus{
				ID:      "scan",
				Running: scanSt.Running,
				Done:    scanDone,
				Total:   scanTotal,
				Phase:   scanSt.Phase,
				Current: scanSt.Current,
				Logs:    scanLogs,
			}
			if scanStatus.Phase == "" {
				scanStatus.Phase = "idle"
			}
			rescanStatus := scanStatus
			rescanStatus.ID = "rescan"
			jsonOut(w, 200, []map[string]any{
				{"id": "scan", "name": "Scan Library", "interval": interval, "endpoint": "scan", "force": false, "status": scanStatus},
				{"id": "rescan", "name": "Full Library Rescan", "interval": "Manual", "endpoint": "scan", "force": true, "status": rescanStatus},
				{"id": "cloud-scan", "name": "Scan Cloud Storage Sources", "interval": interval, "endpoint": "tasks/cloud-scan", "force": false, "status": a.taskSnapshot("cloud-scan")},
				{"id": "cloud-scan-force", "name": "Force Rescan All Cloud Sources (Re-inspect & IGDB)", "interval": "Manual", "endpoint": "tasks/cloud-scan", "force": true, "status": a.taskSnapshot("cloud-scan")},
				{"id": "cache-missing", "name": "Cache Missing Artwork", "interval": "Every 1 hour / On new game", "endpoint": "tasks/cache-images", "force": false, "status": a.taskSnapshot("cache-missing")},
				{"id": "cache-force", "name": "Refresh All Artwork (Replace)", "interval": "Manual", "endpoint": "tasks/cache-images", "force": true, "status": a.taskSnapshot("cache-force")},
				{"id": "migrate-videos", "name": "Migrate MP4s & Build HLS (One-Time)", "interval": "One-time", "endpoint": "tasks/migrate-videos", "force": false, "status": a.taskSnapshot("migrate-videos")},
				{"id": "cache-videos", "name": "Verify & Build Missing HLS (1080p)", "interval": "Every 1 hour / After startup", "endpoint": "tasks/cache-videos", "force": false, "status": a.taskSnapshot("cache-videos")},
				{"id": "cache-videos-force", "name": "Force Rebuild All HLS (1080p)", "interval": "Manual", "endpoint": "tasks/cache-videos", "force": true, "status": a.taskSnapshot("cache-videos-force")},
				{"id": "sync-client-pkg", "name": "Sync Latest Playarr Client PKG (GitHub)", "interval": "Every 6 hours / After startup", "endpoint": "tasks/sync-client-pkg", "force": false, "status": a.taskSnapshot("sync-client-pkg")},
				{"id": "sync-client-pkg-force", "name": "Force Re-download Client PKG (GitHub)", "interval": "Manual", "endpoint": "tasks/sync-client-pkg", "force": true, "status": a.taskSnapshot("sync-client-pkg-force")},
			})
			return
		}
	case "tasks/cloud-scan":
		a.cloudScanTaskAPI(w, r)
		return
	case "tasks/sync-client-pkg":
		if r.Method == "POST" {
			var b struct {
				Force bool `json:"force"`
			}
			_ = decode(w, r, &b)
			go a.syncClientReleaseTask(a.ctx, a.Config(), b.Force)
			jsonOut(w, 200, map[string]any{"started": true, "force": b.Force})
			return
		}
	case "tasks/cache-images":
		if r.Method == "POST" {
			var b struct {
				Force bool `json:"force"`
			}
			if !decode(w, r, &b) {
				return
			}
			go a.cacheArtworkTask(a.ctx, a.Config(), b.Force)
			jsonOut(w, 200, map[string]any{"started": true, "force": b.Force})
			return
		}
	case "tasks/migrate-videos":
		if r.Method == "POST" {
			go a.migrateAndBuildHLSTask(a.ctx, a.Config())
			jsonOut(w, 200, map[string]any{"started": true})
			return
		}
	case "tasks/cache-videos":
		if r.Method == "POST" {
			var b struct {
				Force bool `json:"force"`
			}
			if !decode(w, r, &b) {
				return
			}
			go a.cacheVideosTask(a.ctx, a.Config(), b.Force)
			jsonOut(w, 200, map[string]any{"started": true, "force": b.Force})
			return
		}
	case "video-cache":
		if r.Method == "GET" {
			c := a.Config()
			idx, ready, missing, totalBytes := a.reconcileVideoCacheDB(c)
			jsonOut(w, 200, map[string]any{
				"dir":         videoCacheDir(c),
				"index_file":  videoCacheIndexPath(c),
				"total":       ready + missing,
				"ready":       ready,
				"missing":     missing,
				"total_bytes": totalBytes,
				"max_bytes":   videoCacheMaxBytes(),
				"videos":      idx,
			})
			return
		}
		if r.Method == "DELETE" {
			id := strings.TrimSpace(r.URL.Query().Get("id"))
			if !validYouTubeID.MatchString(id) {
				fail(w, 400, "invalid video ID")
				return
			}
			c := a.Config()
			_ = os.RemoveAll(videoFolder(c, id))
			_ = os.Remove(videoLegacyMP4Path(c, id))
			_ = os.RemoveAll(filepath.Join(videoCacheDir(c), "hls", id))
			a.reconcileVideoCacheDB(c)
			jsonOut(w, 200, map[string]any{"deleted": id})
			return
		}
	case "video-cache/rebuild":
		if r.Method == "POST" {
			var b struct {
				ID string `json:"id"`
			}
			if !decode(w, r, &b) {
				return
			}
			id := strings.TrimSpace(b.ID)
			if !validYouTubeID.MatchString(id) {
				fail(w, 400, "invalid video ID")
				return
			}
			c := a.Config()
			go func() {
				_, _, _, err := a.ensureVideoHLS(a.ctx, c, id, true)
				if err != nil {
					a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "rebuild", Status: 502, Error: err.Error()})
				}
			}()
			jsonOut(w, 200, map[string]any{"started": true, "id": id})
			return
		}
	case "metadata/overrides":
		a.overrides(w, r)
		return
	case "games/notes":
		a.gameNotes(w, r)
		return
	case "pkg/inspect":
		a.pkgInspect(w, r)
		return
	case "metadata/choice":
		a.metadataChoice(w, r)
		return
	case "taxonomy":
		a.taxonomy(w, r)
		return
	case "webhooks":
		a.webhooks(w, r)
		return
	case "webhooks/test":
		if r.Method == "POST" {
			var wh webhookConfig
			if b, err := os.ReadFile(filepath.Join(a.Config().DataDir, "webhooks.json")); err == nil {
				_ = json.Unmarshal(b, &wh)
			}
			if wh.URL == "" {
				fail(w, 400, "configure a webhook URL first")
				return
			}
			if err := sendWebhookSync(wh.URL, "test", "Playarr Webhook Test", "Playarr webhook integration is working."); err != nil {
				fail(w, 502, "webhook delivery failed: "+err.Error())
				return
			}
			jsonOut(w, 200, map[string]string{"status": "test webhook sent"})
			return
		}
	case "history":
		if r.Method == "GET" {
			jsonOut(w, 200, a.loadHistory())
			return
		}
	case "backups":
		a.backups(w, r)
		return
	case "api-logs":
		if r.Method == "GET" {
			anon := r.URL.Query().Get("anon") == "1"
			a.mu.Lock()
			out := make([]apiLogEntry, len(a.apiLogs))
			copy(out, a.apiLogs)
			a.mu.Unlock()
			if anon {
				for i := range out {
					parts := strings.Split(out[i].IP, ".")
					if len(parts) == 4 {
						out[i].IP = parts[0] + "." + parts[1] + ".x.x"
					} else if out[i].IP != "" {
						out[i].IP = "anon"
					}
					if idx := strings.Index(out[i].Path, "?"); idx >= 0 {
						out[i].Path = out[i].Path[:idx] + "?<redacted>"
					}
				}
			}
			jsonOut(w, 200, out)
			return
		}
	case "video-logs":
		if r.Method == "GET" {
			a.mu.Lock()
			out := make([]videoLogEntry, len(a.videoLogs))
			copy(out, a.videoLogs)
			a.mu.Unlock()
			jsonOut(w, 200, out)
			return
		}
	}
	fail(w, 404, "unknown endpoint or method")
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Username      string `json:"username"`
		Password      string `json:"password"`
		CaptchaID     string `json:"captcha_id"`
		CaptchaAnswer string `json:"captcha_answer"`
	}
	if !decode(w, r, &b) {
		return
	}
	ip := clientRemoteIP(r.RemoteAddr)
	a.mu.Lock()
	for k, v := range a.attempts {
		if time.Since(v.Since) > 15*time.Minute {
			delete(a.attempts, k)
		}
	}
	x := a.attempts[ip]
	if x.Since.IsZero() {
		x.Since = time.Now()
	}
	if x.Count >= 5 || len(a.attempts) >= 10000 {
		a.mu.Unlock()
		w.Header().Set("Retry-After", "900")
		fail(w, 429, "too many login attempts; try again in 15 minutes")
		return
	}
	x.Count++
	a.attempts[ip] = x
	c := a.cfg
	a.mu.Unlock()
	if !a.verifyCaptcha(b.CaptchaID, b.CaptchaAnswer) {
		fail(w, 400, "invalid captcha answer; please try again")
		return
	}
	if !c.Configured || b.Username != c.Admin.Username || !config.Verify(c.Admin.Hash, b.Password) {
		if c.Users.Enabled {
			a.mu.Lock()
			st := a.loadUsersStore()
			a.mu.Unlock()
			email := strings.ToLower(strings.TrimSpace(b.Username))
			for _, u := range st.Users {
				if u.Provider == "local" && strings.EqualFold(u.Email, email) && config.Verify(u.PasswordHash, b.Password) {
					if isUserGraceExpired(u, time.Now().UTC()) {
						fail(w, 403, "Account inactive: email was not confirmed within 7 days. Reactivate your account at /recovery.")
						return
					}
					a.mu.Lock()
					delete(a.attempts, ip)
					s := a.newUserSessionLocked(w, r, u)
					a.mu.Unlock()
					jsonOut(w, 200, map[string]any{"csrf": s.CSRF, "role": u.Role, "email_verified": isUserVerified(u)})
					return
				}
			}
		}
		fail(w, 401, "invalid credentials")
		return
	}
	a.mu.Lock()
	if a.cfg.Admin.Username != c.Admin.Username || a.cfg.Admin.Hash != c.Admin.Hash || !a.cfg.Configured {
		a.mu.Unlock()
		fail(w, 401, "credentials changed; sign in again")
		return
	}
	delete(a.attempts, ip)
	s := a.newSessionLocked(w, r, false)
	a.mu.Unlock()
	jsonOut(w, 200, map[string]string{"csrf": s.CSRF})
}
func Writable(dir string) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".write-test-*")
	if e != nil {
		return e
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
func (a *App) settings(w http.ResponseWriter, r *http.Request, setup bool) {
	var c config.Config
	if !decode(w, r, &c) {
		return
	}
	if c.Mappings == nil {
		c.Mappings = []config.Mapping{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if setup && (a.cfg.Configured || a.token == "") {
		fail(w, 409, "setup already completed")
		return
	}
	old := a.cfg
	c.Admin.Email = strings.TrimSpace(c.Admin.Email)
	if c.Admin.Password != "" {
		h, e := config.Hash(c.Admin.Password)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		c.Admin.Hash = h
		c.Admin.Password = ""
	} else {
		c.Admin.Hash = old.Admin.Hash
	}
	if c.IGDB.ClientSecret == "" {
		c.IGDB.ClientSecret = old.IGDB.ClientSecret
	}
	if c.Users.GoogleClientSecret == "" {
		c.Users.GoogleClientSecret = old.Users.GoogleClientSecret
	}
	c.Configured = true
	if e := c.Validate(); e != nil {
		fail(w, 400, e.Error())
		return
	}
	for _, m := range c.Mappings {
		if m.Enabled {
			if e := CheckPath(m.Path); e != nil { // Existing unavailable mappings can be retained while editing unrelated settings.
				found := false
				for _, prev := range old.Mappings {
					if prev.ID == m.ID && prev.Path == m.Path {
						found = true
					}
				}
				if !found {
					fail(w, 400, "Cannot read folder "+m.Path+" ("+m.ID+"). Choose an existing readable server folder; Docker paths must be mounted in Compose.")
					return
				}
			}
		}
	}
	if e := Writable(c.DataDir); e != nil {
		fail(w, 400, "Cannot write to data folder "+c.DataDir+". Choose writable storage and check the container UID/GID permissions.")
		return
	}
	var engine *scanner.Engine
	var replacementLock *storage.Lock
	if setup && !a.dataLock.Matches(filepath.Join(c.DataDir, ".writer.lock")) {
		var err error
		replacementLock, err = storage.Acquire(filepath.Join(c.DataDir, ".writer.lock"))
		if err != nil {
			fail(w, 409, "data directory is in use by another process")
			return
		}
		defer func() {
			if replacementLock != nil {
				replacementLock.Close()
			}
		}()
	}
	if setup {
		var e error
		engine, e = scanner.New(c)
		if e != nil {
			fail(w, 400, "cannot open data directory")
			return
		}
		engine.Enricher = metadata.New()
		engine.RestoreMetadata(a.ctx, c)
	}
	if e := config.Save(a.path, c); e != nil {
		fail(w, 500, "could not persist settings")
		return
	}
	a.cfg = c
	if setup {
		// Setup can swap data engines, but the HTTP listeners are already bound.
		a.initial.DataDir = c.DataDir
		if replacementLock != nil {
			a.dataLock.Close()
			a.dataLock = replacementLock
			replacementLock = nil
		}
		a.engine = engine
		a.token = ""
	}
	changedCredentials := setup || c.Admin.Username != old.Admin.Username || c.Admin.Hash != old.Admin.Hash
	if changedCredentials {
		a.sessions = map[string]session{}
	}
	restart := c.Listen != a.initial.Listen || c.DownloadListen != a.initial.DownloadListen || c.DataDir != a.initial.DataDir
	jsonOut(w, 200, map[string]any{"ok": true, "restart_required": restart, "login_required": changedCredentials})
}
func (a *App) directories(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		p, _ = os.Getwd()
	}
	if !filepath.IsAbs(p) {
		fail(w, 400, "absolute server path required")
		return
	}
	entries, e := os.ReadDir(p)
	if e != nil {
		fail(w, 400, "Cannot open "+p+". Check that the folder exists and the server can read it. In Docker, select a mounted container folder such as /packages.")
		return
	}
	dirs := []string{}
	for _, d := range entries {
		if d.IsDir() {
			dirs = append(dirs, filepath.Join(p, d.Name()))
		}
	}
	sort.Strings(dirs)
	roots := []string{string(filepath.Separator)}
	if runtime.GOOS == "windows" {
		roots = []string{}
		for drive := 'A'; drive <= 'Z'; drive++ {
			root := string(drive) + ":\\"
			if info, err := os.Stat(root); err == nil && info.IsDir() {
				roots = append(roots, root)
			}
		}
	}
	jsonOut(w, 200, map[string]any{"path": p, "parent": filepath.Dir(p), "directories": dirs, "roots": roots, "path_help": "Paths belong to the server. In Docker use container paths; add host folders through Compose bind mounts."})
}

type taxonomyData struct {
	Overrides map[string]string   `json:"overrides"`
	Manual    []map[string]string `json:"manual"`
}

func (a *App) taxonomy(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(a.Config().DataDir, "taxonomy.json")
	if r.Method == "GET" {
		data := taxonomyData{Overrides: map[string]string{}, Manual: []map[string]string{}}
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &data)
		}
		if data.Overrides == nil {
			data.Overrides = map[string]string{}
		}
		if data.Manual == nil {
			data.Manual = []map[string]string{}
		}
		jsonOut(w, 200, data)
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var data taxonomyData
	if !decode(w, r, &data) {
		return
	}
	if data.Overrides == nil {
		data.Overrides = map[string]string{}
	}
	if data.Manual == nil {
		data.Manual = []map[string]string{}
	}
	if err := storage.JSON(path, data); err != nil {
		fail(w, 500, "taxonomy write failed")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "saved"})
}

type webhookConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

func sendWebhookSync(target, event, title, message string) error {
	payload, _ := json.Marshal(map[string]any{
		"event":     event,
		"title":     title,
		"message":   message,
		"source":    "Playarr",
		"version":   Version,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (a *App) webhooks(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(a.Config().DataDir, "webhooks.json")
	if r.Method == "GET" {
		var wh webhookConfig
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &wh)
		}
		jsonOut(w, 200, wh)
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var wh webhookConfig
	if !decode(w, r, &wh) {
		return
	}
	if wh.URL != "" {
		u, err := url.Parse(wh.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			fail(w, 400, "webhook URL must be http:// or https://")
			return
		}
	}
	if err := storage.JSON(path, wh); err != nil {
		fail(w, 500, "webhook save failed")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "saved"})
}

type historyEntry struct {
	Time string `json:"time"`
	Path string `json:"path"`
	IP   string `json:"ip"`
}

func (a *App) loadHistory() []historyEntry {
	path := filepath.Join(a.Config().DataDir, "history.json")
	var items []historyEntry
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &items)
	}
	if items == nil {
		items = []historyEntry{}
	}
	return items
}

func (a *App) recordHistory(pkgPath, remoteAddr string) {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	dataDir := a.Config().DataDir
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(dataDir, "history.json")
	var items []historyEntry
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &items)
	}
	items = append([]historyEntry{{Time: time.Now().UTC().Format(time.RFC3339), Path: pkgPath, IP: ip}}, items...)
	if len(items) > 200 {
		items = items[:200]
	}
	_ = storage.JSON(path, items)
}

func (a *App) consoleSync(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(a.Config().DataDir, "console-sync.json")
	if r.Method == "GET" {
		data := map[string]any{"installed": []map[string]string{}, "updated_at": ""}
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &data)
		}
		jsonOut(w, 200, data)
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "GET or POST required")
		return
	}
	dev, hasDev := a.authDeviceBearer(r)
	if a.Config().Users.Enabled && !hasDev {
		fail(w, 401, "device token required; pair console via /activate")
		return
	}
	var payload struct {
		ConsoleID  string                `json:"console_id"`
		Name       string                `json:"name"`
		Firmware   string                `json:"firmware"`
		AppVersion string                `json:"app_version"`
		Installed  []InstalledGameRecord `json:"installed"`
	}
	if !decode(w, r, &payload) {
		return
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	consoleID := payload.ConsoleID
	userID := ""
	userEmail := ""
	userName := ""
	userRole := ""
	userProvider := ""
	if hasDev {
		consoleID = dev.ID
		userID = dev.UserID
		a.mu.Lock()
		st := a.loadUsersStore()
		for _, u := range st.Users {
			if u.ID == dev.UserID {
				userEmail = u.Email
				userName = u.Name
				userRole = u.Role
				userProvider = u.Provider
				break
			}
		}
		for i := range st.Devices {
			if st.Devices[i].ID == dev.ID {
				if payload.Name != "" {
					st.Devices[i].Name = payload.Name
				}
				if payload.Firmware != "" {
					st.Devices[i].Firmware = payload.Firmware
				}
				if payload.AppVersion != "" {
					st.Devices[i].AppVersion = payload.AppVersion
				}
				st.Devices[i].Installed = payload.Installed
				st.Devices[i].LastSeen = nowStr
				break
			}
		}
		_ = a.saveUsersStore(st)
		a.mu.Unlock()
	} else if consoleID != "" && config.SafeName.MatchString(consoleID) {
		// Legacy / single-user mode: also record under admin so /consoles shows it immediately.
		a.mu.Lock()
		st := a.loadUsersStore()
		found := false
		for i := range st.Devices {
			if st.Devices[i].ID == consoleID {
				st.Devices[i].Installed = payload.Installed
				st.Devices[i].LastSeen = nowStr
				if payload.Firmware != "" {
					st.Devices[i].Firmware = payload.Firmware
				}
				if payload.AppVersion != "" {
					st.Devices[i].AppVersion = payload.AppVersion
				}
				found = true
				break
			}
		}
		if !found {
			name := payload.Name
			if name == "" {
				name = consoleID
			}
			st.Devices = append(st.Devices, DeviceRecord{
				ID: consoleID, Name: name, UserID: "admin",
				Firmware: payload.Firmware, AppVersion: payload.AppVersion,
				LastSeen: nowStr, Installed: payload.Installed,
			})
		}
		_ = a.saveUsersStore(st)
		a.mu.Unlock()
	}
	a.recordClientDevice(r, consoleID, payload.Name, payload.Firmware, payload.AppVersion, userID, userEmail, userName, userRole, userProvider, "sync")
	record := map[string]any{
		"console_id": consoleID,
		"installed":  payload.Installed,
		"updated_at": nowStr,
	}
	if err := storage.JSON(path, record); err != nil {
		fail(w, 500, "sync save failed")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "synced", "console_id": consoleID})
}

func (a *App) backups(w http.ResponseWriter, r *http.Request) {
	dataDir := a.Config().DataDir
	backupDir := filepath.Join(dataDir, "backups")
	if r.Method == "GET" {
		entries, _ := os.ReadDir(backupDir)
		out := []map[string]any{}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if info, err := e.Info(); err == nil {
				out = append(out, map[string]any{"name": e.Name(), "size": info.Size(), "time": info.ModTime().UTC().Format(time.RFC3339)})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) > out[j]["name"].(string) })
		jsonOut(w, 200, out)
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "GET or POST required")
		return
	}
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		fail(w, 500, "cannot create backups folder")
		return
	}
	bundle := map[string]any{"created_at": time.Now().UTC().Format(time.RFC3339), "version": Version}
	for _, name := range []string{"taxonomy.json", "favorites.json", "exclusions.json", "metadata-overrides.json", "webhooks.json", "email.json", "console-sync.json"} {
		if b, err := os.ReadFile(filepath.Join(dataDir, name)); err == nil {
			var parsed any
			if json.Unmarshal(b, &parsed) == nil {
				bundle[name] = parsed
			}
		}
	}
	filename := fmt.Sprintf("playarr-backup-%s.json", time.Now().UTC().Format("20060102-150405"))
	if err := storage.JSON(filepath.Join(backupDir, filename), bundle); err != nil {
		fail(w, 500, "backup write failed")
		return
	}
	jsonOut(w, 201, map[string]string{"name": filename, "status": "created"})
}

func (a *App) overrides(w http.ResponseWriter, r *http.Request) {
	dir := a.Config().DataDir
	if r.Method == "GET" {
		m, e := metadata.LoadOverrides(dir)
		if e != nil {
			fail(w, 500, "invalid overrides file")
			return
		}
		jsonOut(w, 200, m)
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var m map[string]map[string]any
	if !decode(w, r, &m) {
		return
	}
	for id := range m {
		if !config.SafeName.MatchString(id) {
			fail(w, 400, "invalid title ID")
			return
		}
	}
	if e := storage.JSON(filepath.Join(dir, "metadata-overrides.json"), m); e != nil {
		fail(w, 500, "override write failed")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "saved; run a scan to apply"})
}

func (a *App) gameNotes(w http.ResponseWriter, r *http.Request) {
	dir := a.Config().DataDir
	if r.Method == "GET" {
		m, _ := metadata.LoadOverrides(dir)
		id := strings.TrimSpace(r.URL.Query().Get("title_id"))
		if id != "" {
			if !config.SafeName.MatchString(id) {
				fail(w, 400, "invalid title ID")
				return
			}
			note := ""
			if m != nil && m[id] != nil {
				if raw, ok := m[id]["install_notes"].(string); ok {
					note = raw
				}
			}
			jsonOut(w, 200, map[string]string{"title_id": id, "install_notes": note})
			return
		}
		out := map[string]string{}
		for k, obj := range m {
			if raw, ok := obj["install_notes"].(string); ok && strings.TrimSpace(raw) != "" {
				out[k] = raw
			}
		}
		jsonOut(w, 200, out)
		return
	}
	if r.Method != "PUT" {
		fail(w, 405, "GET or PUT required")
		return
	}
	var b struct {
		TitleID      string `json:"title_id"`
		InstallNotes string `json:"install_notes"`
	}
	if !decode(w, r, &b) {
		return
	}
	id := strings.TrimSpace(b.TitleID)
	if !config.SafeName.MatchString(id) {
		fail(w, 400, "invalid title ID")
		return
	}
	notes := strings.ReplaceAll(b.InstallNotes, "\r\n", "\n")
	notes = strings.TrimSpace(notes)
	if len(notes) > 16384 {
		fail(w, 400, "install notes exceed 16 KB limit")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	m, err := metadata.LoadOverrides(dir)
	if err != nil || m == nil {
		m = map[string]metadata.Object{}
	}
	cur := m[id]
	if cur == nil {
		cur = metadata.Object{}
	}
	if notes == "" {
		delete(cur, "install_notes")
		if len(cur) == 0 {
			delete(m, id)
		} else {
			m[id] = cur
		}
	} else {
		cur["install_notes"] = notes
		m[id] = cur
	}
	if err := storage.JSON(filepath.Join(dir, "metadata-overrides.json"), m); err != nil {
		fail(w, 500, "failed to save install notes")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "saved", "title_id": id, "install_notes": notes})
}

func (a *App) pkgInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		PackageURL string `json:"package_url"`
	}
	if !decode(w, r, &b) {
		return
	}
	rawURL := strings.TrimSpace(b.PackageURL)
	if rawURL == "" {
		fail(w, 400, "package_url required")
		return
	}
	c := a.Config()
	var matched *scanner.Cached
	for _, v := range a.Engine().Snapshot() {
		cand := v
		if scanner.PackageURL(c, cand) == rawURL {
			matched = &cand
			break
		}
	}
	if matched == nil {
		// Fallback match by /pkg/<mapping>/<relative> suffix so public URL changes don't break inspect.
		if idx := strings.Index(rawURL, "/pkg/"); idx >= 0 {
			relPart := rawURL[idx+5:]
			for _, v := range a.Engine().Snapshot() {
				cand := v
				if v.Mapping+"/"+scanner.Escape(v.Relative) == relPart {
					matched = &cand
					break
				}
			}
		}
	}
	if matched == nil {
		fail(w, 404, "package not found in current snapshot")
		return
	}
	fullPath, err := storage.Resolve(matched.Root, matched.Relative)
	if err != nil {
		fail(w, 400, "invalid package path")
		return
	}
	pkg, err := ps4.Inspect(fullPath)
	if err != nil {
		fail(w, 500, "cannot inspect package: "+err.Error())
		return
	}
	pkgType := ps4.Classify(pkg.Category, matched.Category)
	fi := ps4.ParseFilename(matched.Mapping, matched.Relative, pkgType)
	// Also inspect sibling metadata overrides (including field_sources).
	overrides, _ := metadata.LoadOverrides(c.DataDir)
	ov := overrides[pkg.TitleID]
	// Merge with published catalog record for side-by-side comparison.
	var currentRec *scanner.Record
	for _, cat := range a.Engine().Catalogs(c) {
		for u, rec := range cat.Data {
			if u == rawURL || (rec.TitleID != nil && *rec.TitleID == pkg.TitleID && rec.Type == pkgType && rec.Version == pkg.Version) {
				cp := rec
				currentRec = &cp
				break
			}
		}
		if currentRec != nil {
			break
		}
	}
	jsonOut(w, 200, map[string]any{
		"package_url": rawURL,
		"title_id":    pkg.TitleID,
		"file_path":   "/" + matched.Mapping + "/" + strings.ReplaceAll(matched.Relative, "\\", "/"),
		"region":      ps4.Region(pkg.ContentID),
		"pkg":         pkg,
		"file_info":   fi,
		"current":     currentRec,
		"override":    ov,
	})
}

func (a *App) metadataChoice(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		fail(w, 405, "POST required")
		return
	}
	var b struct {
		TitleID      string            `json:"title_id"`
		Values       map[string]any    `json:"values"`
		FieldSources map[string]string `json:"field_sources"`
	}
	if !decode(w, r, &b) {
		return
	}
	id := strings.TrimSpace(b.TitleID)
	if !config.SafeName.MatchString(id) {
		fail(w, 400, "invalid title ID")
		return
	}
	allowed := map[string]bool{
		"name": true, "title": true, "release_date": true, "languages": true,
		"version": true, "min_fw": true, "region": true, "parental_level": true,
		"sdk_version": true, "build_date": true, "changelog": true, "install_notes": true,
	}
	dir := a.Config().DataDir
	m, err := metadata.LoadOverrides(dir)
	if err != nil || m == nil {
		m = map[string]metadata.Object{}
	}
	cur := m[id]
	if cur == nil {
		cur = metadata.Object{}
	}
	for k, v := range b.Values {
		if allowed[k] {
			cur[k] = v
		}
	}
	if len(b.FieldSources) > 0 {
		fsMap, _ := cur["field_sources"].(map[string]any)
		if fsMap == nil {
			fsMap = map[string]any{}
		}
		for k, src := range b.FieldSources {
			if allowed[k] && (src == "pkg" || src == "metadata") {
				fsMap[k] = src
			}
		}
		cur["field_sources"] = fsMap
	}
	m[id] = cur
	if err := storage.JSON(filepath.Join(dir, "metadata-overrides.json"), m); err != nil {
		fail(w, 500, "override write failed")
		return
	}
	jsonOut(w, 200, map[string]any{"status": "saved", "title_id": id, "override": cur})
}
func serveFile(w http.ResponseWriter, r *http.Request, root, rel string) {
	root, e := filepath.EvalSymlinks(root)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	canonical, e := storage.Resolve(root, rel)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	base, e := os.OpenRoot(root)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer base.Close()
	// Open the resolved relative path so contained absolute symlinks work too.
	// OpenRoot still prevents any subsequent symlink swap from leaving the root.
	resolvedRelative, e := filepath.Rel(root, canonical)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	f, e := base.Open(resolvedRelative)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, s.Name(), s.ModTime(), f)
}

var validYouTubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func (a *App) addVideoLog(entry videoLogEntry) {
	a.mu.Lock()
	a.videoLogs = append(a.videoLogs, entry)
	if len(a.videoLogs) > 200 {
		a.videoLogs = a.videoLogs[len(a.videoLogs)-200:]
	}
	a.mu.Unlock()
}

func (a *App) resolveYouTubeStream(ctx context.Context, id string) (string, bool, error) {
	a.mu.Lock()
	if cached, ok := a.streamCache[id]; ok && time.Now().Before(cached.Expires) {
		a.mu.Unlock()
		return cached.URL, true, nil
	}
	a.mu.Unlock()
	bin, err := exec.LookPath("yt-dlp")
	if err != nil {
		return "", false, fmt.Errorf("yt-dlp is not available on this server")
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, bin, "--js-runtimes", "node", "--no-warnings", "-f", "best[ext=mp4][vcodec^=avc1]/best[ext=mp4]", "-g", "--no-playlist", "https://www.youtube.com/watch?v="+id)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return "", false, fmt.Errorf("failed to resolve video stream: %s", msg)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return "", false, fmt.Errorf("no stream URL returned")
	}
	streamURL := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(streamURL, "https://") && !strings.HasPrefix(streamURL, "http://") {
		return "", false, fmt.Errorf("unexpected stream URL")
	}
	a.mu.Lock()
	if a.streamCache == nil {
		a.streamCache = map[string]cachedStream{}
	}
	if len(a.streamCache) > 256 {
		for k, v := range a.streamCache {
			if time.Now().After(v.Expires) {
				delete(a.streamCache, k)
			}
		}
	}
	a.streamCache[id] = cachedStream{URL: streamURL, Expires: time.Now().Add(45 * time.Minute)}
	a.mu.Unlock()
	return streamURL, false, nil
}

type videoCacheRecord struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	TitleID    string `json:"title_id,omitempty"`
	Game       string `json:"game,omitempty"`
	Name       string `json:"name,omitempty"`
	File       string `json:"file,omitempty"`
	Format     string `json:"format,omitempty"`
	Quality    string `json:"quality,omitempty"`
	Size       int64  `json:"size"`
	Status     string `json:"status"`
	CachedAt   string `json:"cached_at,omitempty"`
	VerifiedAt string `json:"verified_at,omitempty"`
}

func videoCacheDir(c config.Config) string {
	if raw := strings.TrimSpace(os.Getenv("PS4_VIDEO_CACHE_DIR")); raw != "" {
		return raw
	}
	return filepath.Join(c.DataDir, "videos")
}

func videoCacheIndexPath(c config.Config) string {
	return filepath.Join(videoCacheDir(c), "index.json")
}

func readVideoCacheIndex(c config.Config) map[string]videoCacheRecord {
	out := map[string]videoCacheRecord{}
	b, err := os.ReadFile(videoCacheIndexPath(c))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func writeVideoCacheIndex(c config.Config, idx map[string]videoCacheRecord) {
	_ = os.MkdirAll(videoCacheDir(c), 0700)
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return
	}
	tmp := videoCacheIndexPath(c) + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, videoCacheIndexPath(c))
	}
}

func (a *App) collectLibraryVideoMeta(c config.Config) map[string]videoCacheRecord {
	meta := map[string]videoCacheRecord{}
	for _, cat := range a.Engine().Catalogs(c) {
		for _, rec := range cat.Data {
			if rec.Type != "game" || rec.IGDB == nil {
				continue
			}
			raw, ok := rec.IGDB["videos"].([]any)
			if !ok {
				continue
			}
			tid := ""
			if rec.TitleID != nil {
				tid = *rec.TitleID
			}
			for _, v := range raw {
				m, ok := v.(map[string]any)
				if !ok {
					continue
				}
				id, _ := m["video_id"].(string)
				id = strings.TrimSpace(id)
				if !validYouTubeID.MatchString(id) {
					continue
				}
				if _, exists := meta[id]; exists {
					continue
				}
				name, _ := m["name"].(string)
				meta[id] = videoCacheRecord{
					ID:      id,
					URL:     "https://www.youtube.com/watch?v=" + id,
					TitleID: tid,
					Game:    rec.Name,
					Name:    strings.TrimSpace(name),
				}
			}
		}
	}
	return meta
}

func hlsDirTotalBytes(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			total += fi.Size()
		}
	}
	return total
}

func (a *App) reconcileVideoCacheDB(c config.Config) (map[string]videoCacheRecord, int, int, int64) {
	a.videoMu.Lock()
	defer a.videoMu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	existing := readVideoCacheIndex(c)
	meta := a.collectLibraryVideoMeta(c)
	updated := map[string]videoCacheRecord{}
	ready, missing := 0, 0
	var totalBytes int64
	for id, m := range meta {
		rec := m
		if prev, ok := existing[id]; ok {
			rec.CachedAt = prev.CachedAt
		}
		rec.VerifiedAt = now
		mp4Path, hasMP4 := videoCacheReady(c, id)
		var mp4Size int64
		if hasMP4 {
			if fi, err := os.Stat(mp4Path); err == nil {
				mp4Size = fi.Size()
			}
		}
		if _, _, hlsDone := hlsPlaylistReady(c, id); hlsDone {
			hlsSz := hlsDirTotalBytes(hlsVideoDir(c, id))
			if hlsSz == 0 {
				hlsSz = hlsDirTotalBytes(filepath.Join(videoCacheDir(c), "hls", id))
			}
			rec.File = id + "/hls/index.m3u8"
			rec.Format = "hls"
			rec.Quality = "1080p"
			rec.Size = hlsSz + mp4Size
			rec.Status = "ready"
			if rec.CachedAt == "" {
				rec.CachedAt = now
			}
			totalBytes += rec.Size
			ready++
			updated[id] = rec
			continue
		}
		if hasMP4 {
			rec.File = id + "/mp4/" + id + ".mp4"
			rec.Format = "mp4"
			rec.Quality = "1080p"
			rec.Size = mp4Size
			rec.Status = "mp4_only"
			totalBytes += mp4Size
			missing++
			updated[id] = rec
			continue
		}
		rec.Status = "missing"
		rec.Size = 0
		rec.File = ""
		missing++
		updated[id] = rec
	}
	writeVideoCacheIndex(c, updated)
	return updated, ready, missing, totalBytes
}

func (a *App) recordVideoCacheEntry(c config.Config, id string, size int64, quality string) {
	a.videoMu.Lock()
	defer a.videoMu.Unlock()
	idx := readVideoCacheIndex(c)
	now := time.Now().UTC().Format(time.RFC3339)
	rec := idx[id]
	rec.ID = id
	if rec.URL == "" {
		rec.URL = "https://www.youtube.com/watch?v=" + id
	}
	if _, _, hlsDone := hlsPlaylistReady(c, id); hlsDone {
		rec.File = id + "/hls/index.m3u8"
		rec.Format = "hls"
		rec.Status = "ready"
	} else {
		rec.File = id + "/mp4/" + id + ".mp4"
		rec.Format = "mp4"
		rec.Status = "mp4_only"
	}
	rec.Quality = quality
	rec.Size = size
	rec.CachedAt = now
	rec.VerifiedAt = now
	idx[id] = rec
	writeVideoCacheIndex(c, idx)
}

func videoFolder(c config.Config, id string) string {
	return filepath.Join(videoCacheDir(c), id)
}

func videoMP4Dir(c config.Config, id string) string {
	return filepath.Join(videoFolder(c, id), "mp4")
}

func videoCachePath(c config.Config, id string) string {
	return filepath.Join(videoMP4Dir(c, id), id+".mp4")
}

func videoLegacyMP4Path(c config.Config, id string) string {
	return filepath.Join(videoCacheDir(c), id+".mp4")
}

func videoCacheReady(c config.Config, id string) (string, bool) {
	for _, p := range []string{videoCachePath(c, id), videoLegacyMP4Path(c, id)} {
		if fi, err := os.Stat(p); err == nil && fi.Size() >= 64*1024 {
			return p, true
		}
	}
	return "", false
}

func videoCacheMaxBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("PS4_VIDEO_CACHE_MAX_GB")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n * 1024 * 1024 * 1024
		}
	}
	return 4 * 1024 * 1024 * 1024 // 4 GiB default
}

func videoCacheTotalBytes(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total
}

func (a *App) ensureCachedVideo1080p(ctx context.Context, c config.Config, id string, force bool) (string, bool, error) {
	if !validYouTubeID.MatchString(id) {
		return "", false, fmt.Errorf("invalid YouTube video ID")
	}
	if !force {
		if p, ok := videoCacheReady(c, id); ok {
			return p, true, nil
		}
	}
	ytdlpBin, err := exec.LookPath("yt-dlp")
	if err != nil {
		return "", false, fmt.Errorf("yt-dlp is not available on this server")
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", false, fmt.Errorf("ffmpeg is not available on this server")
	}
	mp4Dir := videoMP4Dir(c, id)
	if err := os.MkdirAll(mp4Dir, 0700); err != nil {
		return "", false, err
	}
	dir := mp4Dir
	// Prevent duplicate concurrent downloads of the same video ID.
	a.videoMu.Lock()
	if a.videoBusy == nil {
		a.videoBusy = map[string]bool{}
	}
	for a.videoBusy[id] {
		a.videoMu.Unlock()
		select {
		case <-ctx.Done():
			return "", false, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if p, ok := videoCacheReady(c, id); ok {
			return p, true, nil
		}
		a.videoMu.Lock()
	}
	a.videoBusy[id] = true
	a.videoMu.Unlock()
	defer func() {
		a.videoMu.Lock()
		delete(a.videoBusy, id)
		a.videoMu.Unlock()
	}()
	if !force {
		if p, ok := videoCacheReady(c, id); ok {
			return p, true, nil
		}
	}
	dst := videoCachePath(c, id)
	tmp := filepath.Join(dir, id+".tmp.mp4")
	_ = os.Remove(tmp)
	if old, err := filepath.Glob(filepath.Join(dir, id+".*part*")); err == nil {
		for _, p := range old {
			_ = os.Remove(p)
		}
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	// Download & losslessly remux (no re-encode) true 1080p H.264 + AAC into a faststart MP4.
	// Temp output MUST end in .mp4 (not .part) so --merge-output-format mp4 writes directly to tmp.
	const fmtSpec = "bestvideo[height=1080][vcodec^=avc1][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height>=1080][vcodec^=avc1][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height<=1080][vcodec^=avc1][ext=mp4]+bestaudio[ext=m4a]/bestvideo[vcodec^=avc1]+bestaudio/best[ext=mp4]"
	cmd := exec.CommandContext(cmdCtx, ytdlpBin,
		"--js-runtimes", "node",
		"--no-warnings",
		"--ffmpeg-location", filepath.Dir(ffmpegBin),
		"-f", fmtSpec,
		"--merge-output-format", "mp4",
		"--postprocessor-args", "Merger+ffmpeg_o:-movflags +faststart",
		"--no-playlist",
		"-o", tmp,
		"https://www.youtube.com/watch?v="+id,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(string(out))
		if len(msg) > 260 {
			msg = msg[:260]
		}
		return "", false, fmt.Errorf("1080p cache failed: %s", msg)
	}
	// Handle rare case where yt-dlp appends .mp4 again
	actualTmp := tmp
	if _, err := os.Stat(actualTmp); err != nil {
		if _, err2 := os.Stat(tmp + ".mp4"); err2 == nil {
			actualTmp = tmp + ".mp4"
		}
	}
	fi, err := os.Stat(actualTmp)
	if err != nil || fi.Size() < 64*1024 {
		_ = os.Remove(actualTmp)
		return "", false, fmt.Errorf("1080p cache produced empty file")
	}
	if err := os.Rename(actualTmp, dst); err != nil {
		_ = os.Remove(actualTmp)
		return "", false, err
	}
	a.recordVideoCacheEntry(c, id, fi.Size(), "1080p")
	return dst, false, nil
}

func (a *App) collectLibraryVideoIDs(c config.Config) []string {
	var firstPass, rest []string
	seen := map[string]bool{}
	for _, cat := range a.effectiveCatalogs(c) {
		for _, rec := range cat.Data {
			if rec.Type != "game" || rec.IGDB == nil {
				continue
			}
			raw, ok := rec.IGDB["videos"].([]any)
			if !ok {
				continue
			}
			addedFirst := false
			for _, v := range raw {
				m, ok := v.(map[string]any)
				if !ok {
					continue
				}
				id, _ := m["video_id"].(string)
				id = strings.TrimSpace(id)
				if !validYouTubeID.MatchString(id) || seen[id] {
					continue
				}
				seen[id] = true
				if !addedFirst {
					firstPass = append(firstPass, id)
					addedFirst = true
				} else {
					rest = append(rest, id)
				}
			}
		}
	}
	return append(firstPass, rest...)
}

func (a *App) buildHLSFromLocalMP4(ctx context.Context, c config.Config, id string, mp4Path string, force bool) (string, error) {
	if !force {
		if p, _, done := hlsPlaylistReady(c, id); done {
			return p, nil
		}
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("ffmpeg is not available on this server")
	}
	hlsDir := hlsVideoDir(c, id)
	_ = os.RemoveAll(hlsDir)
	if err := os.MkdirAll(hlsDir, 0700); err != nil {
		return "", err
	}
	playlist := filepath.Join(hlsDir, "index.m3u8")
	segPattern := filepath.Join(hlsDir, "seg%03d.ts")
	cmdCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, ffmpegBin,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", mp4Path,
		"-c", "copy",
		"-bsf:v", "h264_mp4toannexb",
		"-f", "hls",
		"-hls_time", "3",
		"-hls_list_size", "0",
		"-hls_flags", "independent_segments",
		"-hls_segment_filename", segPattern,
		playlist,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(hlsDir)
		msg := strings.TrimSpace(string(out))
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return "", fmt.Errorf("HLS remux failed: %s", msg)
	}
	if _, _, done := hlsPlaylistReady(c, id); !done {
		return "", fmt.Errorf("HLS playlist incomplete after remux")
	}
	var totalSz int64
	if fi, err := os.Stat(mp4Path); err == nil {
		totalSz += fi.Size()
	}
	totalSz += hlsDirTotalBytes(hlsDir)
	a.recordVideoCacheEntry(c, id, totalSz, "1080p")
	return playlist, nil
}

func (a *App) ensureVideoHLS(ctx context.Context, c config.Config, id string, force bool) (string, bool, string, error) {
	if !force {
		if p, _, done := hlsPlaylistReady(c, id); done {
			return p, true, "skipped", nil
		}
	}
	mp4Path, hasMP4 := videoCacheReady(c, id)
	action := "from_local_mp4"
	if force || !hasMP4 {
		var err error
		mp4Path, _, err = a.ensureCachedVideo1080p(ctx, c, id, force)
		if err != nil {
			return "", false, "", err
		}
		action = "downloaded_and_converted"
	}
	playlist, err := a.buildHLSFromLocalMP4(ctx, c, id, mp4Path, force)
	if err != nil {
		return "", false, "", err
	}
	return playlist, false, action, nil
}

func (a *App) migrateAndBuildHLSTask(ctx context.Context, c config.Config) {
	const taskID = "migrate-videos"
	a.videoMu.Lock()
	if a.videoTask {
		a.videoMu.Unlock()
		return
	}
	a.videoTask = true
	a.videoMu.Unlock()
	defer func() {
		a.videoMu.Lock()
		a.videoTask = false
		a.videoMu.Unlock()
	}()
	baseDir := videoCacheDir(c)
	_ = os.MkdirAll(baseDir, 0700)
	entries, _ := os.ReadDir(baseDir)
	var idsToConvert []string
	seen := map[string]bool{}
	movedMP4, movedHLS := 0, 0
	a.taskStart(taskID, "running", 1, "Scanning legacy flat files in "+baseDir+"...")
	// Step 1: Move flat <id>.mp4 -> <id>/mp4/<id>.mp4
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mp4") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".mp4")
		if !validYouTubeID.MatchString(id) {
			continue
		}
		src := filepath.Join(baseDir, e.Name())
		dstDir := videoMP4Dir(c, id)
		dst := videoCachePath(c, id)
		if os.MkdirAll(dstDir, 0700) == nil {
			if _, err := os.Stat(dst); err != nil {
				if os.Rename(src, dst) == nil {
					movedMP4++
				}
			}
		}
		if !seen[id] {
			seen[id] = true
			idsToConvert = append(idsToConvert, id)
		}
	}
	// Step 2: Move legacy hls/<id>/* -> <id>/hls/*
	legacyHLSRoot := filepath.Join(baseDir, "hls")
	if hlsEntries, err := os.ReadDir(legacyHLSRoot); err == nil {
		for _, e := range hlsEntries {
			if !e.IsDir() || !validYouTubeID.MatchString(e.Name()) {
				continue
			}
			id := e.Name()
			src := filepath.Join(legacyHLSRoot, id)
			dst := hlsVideoDir(c, id)
			if os.MkdirAll(videoFolder(c, id), 0700) == nil {
				if _, err := os.Stat(dst); err != nil {
					if os.Rename(src, dst) == nil {
						movedHLS++
					}
				}
			}
		}
		_ = os.Remove(legacyHLSRoot)
	}
	// Also include any <id>/mp4/<id>.mp4 already in the new structure
	if entries2, err := os.ReadDir(baseDir); err == nil {
		for _, e := range entries2 {
			if !e.IsDir() || !validYouTubeID.MatchString(e.Name()) {
				continue
			}
			id := e.Name()
			if !seen[id] {
				if _, ok := videoCacheReady(c, id); ok {
					seen[id] = true
					idsToConvert = append(idsToConvert, id)
				}
			}
		}
	}
	a.taskUpdate(taskID, 0, len(idsToConvert), fmt.Sprintf("Moved %d MP4s, %d HLS dirs. Building HLS for %d local MP4s...", movedMP4, movedHLS, len(idsToConvert)), fmt.Sprintf("Moved %d MP4s & %d HLS dirs into <id>/{mp4,hls}", movedMP4, movedHLS))
	converted, skipped, failed := 0, 0, 0
	for i, id := range idsToConvert {
		select {
		case <-ctx.Done():
			a.taskFinish(taskID, "cancelled", fmt.Sprintf("Cancelled at %d/%d (%d converted, %d skipped).", i, len(idsToConvert), converted, skipped), "")
			return
		default:
		}
		if _, _, done := hlsPlaylistReady(c, id); done {
			skipped++
			a.taskUpdate(taskID, i+1, len(idsToConvert), fmt.Sprintf("HLS already ready: %s", id), "")
			continue
		}
		mp4Path, ok := videoCacheReady(c, id)
		if !ok {
			skipped++
			continue
		}
		started := time.Now()
		a.taskUpdate(taskID, i, len(idsToConvert), fmt.Sprintf("Converting local MP4 -> HLS: %s (%d/%d)...", id, i+1, len(idsToConvert)), "")
		if _, err := a.buildHLSFromLocalMP4(ctx, c, id, mp4Path, false); err != nil {
			failed++
			a.taskUpdate(taskID, i+1, len(idsToConvert), fmt.Sprintf("Failed %s", id), fmt.Sprintf("FAIL %s: %s", id, err.Error()))
		} else {
			converted++
			a.taskUpdate(taskID, i+1, len(idsToConvert), fmt.Sprintf("HLS ready: %s", id), fmt.Sprintf("OK HLS %s (%dms)", id, time.Since(started).Milliseconds()))
		}
	}
	a.reconcileVideoCacheDB(c)
	a.taskFinish(taskID, "complete", fmt.Sprintf("Done: %d MP4s moved, %d HLS moved, %d converted, %d skipped, %d failed.", movedMP4, movedHLS, converted, skipped, failed), "")
}

func (a *App) cacheVideosTask(ctx context.Context, c config.Config, force bool) (int, int) {
	taskID := "cache-videos"
	if force {
		taskID = "cache-videos-force"
	}
	a.videoMu.Lock()
	if a.videoTask {
		a.videoMu.Unlock()
		return 0, 0
	}
	a.videoTask = true
	a.videoMu.Unlock()
	defer func() {
		a.videoMu.Lock()
		a.videoTask = false
		a.videoMu.Unlock()
	}()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		a.taskFinish(taskID, "failed", "", "ffmpeg is not installed on this server")
		return 0, 0
	}
	dir := videoCacheDir(c)
	_ = os.MkdirAll(dir, 0700)
	maxBytes := videoCacheMaxBytes()
	ids := a.collectLibraryVideoIDs(c)
	idx, readyBefore, missingBefore, usedBefore := a.reconcileVideoCacheDB(c)
	modeDesc := "Verify & build missing HLS"
	if force {
		modeDesc = "FORCE OVERWRITE ALL HLS"
	}
	a.taskStart(taskID, "running", len(ids), fmt.Sprintf("[%s] DB synced: %d HLS ready, %d missing (of %d) · Disk: %d MB / %d MB", modeDesc, readyBefore, missingBefore, len(ids), usedBefore/(1024*1024), maxBytes/(1024*1024)))
	checked, updated, skipped, failed := 0, 0, 0, 0
	for _, id := range ids {
		select {
		case <-ctx.Done():
			a.taskFinish(taskID, "cancelled", fmt.Sprintf("Cancelled at %d/%d (%d built, %d skipped).", checked, len(ids), updated, skipped), "")
			return checked, updated
		default:
		}
		checked++
		if !force {
			if rec, ok := idx[id]; ok && rec.Status == "ready" {
				if _, _, okHLS := hlsPlaylistReady(c, id); okHLS {
					skipped++
					a.taskUpdate(taskID, checked, len(ids), fmt.Sprintf("HLS OK on disk: %s", id), "")
					continue
				}
			}
		}
		used := videoCacheTotalBytes(dir)
		if !force && used >= maxBytes {
			a.taskFinish(taskID, "complete", fmt.Sprintf("Stopped at cache cap (%d MB / %d MB). %d built, %d skipped.", used/(1024*1024), maxBytes/(1024*1024), updated, skipped), "")
			return checked, updated
		}
		a.taskUpdate(taskID, checked-1, len(ids), fmt.Sprintf("Building HLS %s (%d/%d)...", id, checked, len(ids)), fmt.Sprintf("Building HLS %s...", id))
		started := time.Now()
		_, _, action, err := a.ensureVideoHLS(ctx, c, id, force)
		if err != nil {
			failed++
			a.taskUpdate(taskID, checked, len(ids), fmt.Sprintf("Failed %s", id), fmt.Sprintf("FAIL %s: %s", id, err.Error()))
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "task", Status: 502, DurationMs: time.Since(started).Milliseconds(), Error: err.Error()})
			continue
		}
		updated++
		szMB := float64(hlsDirTotalBytes(hlsVideoDir(c, id))) / (1024 * 1024)
		a.taskUpdate(taskID, checked, len(ids), fmt.Sprintf("HLS ready %s (%.1f MB)", id, szMB), fmt.Sprintf("OK %s [%s] (%.1f MB, %dms)", id, action, szMB, time.Since(started).Milliseconds()))
		a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "task", Status: 200, Cached: action == "from_local_mp4", DurationMs: time.Since(started).Milliseconds()})
	}
	usedMB := videoCacheTotalBytes(dir) / (1024 * 1024)
	a.taskFinish(taskID, "complete", fmt.Sprintf("Done: %d HLS built, %d skipped, %d failed · Disk: %d MB / %d MB.", updated, skipped, failed, usedMB, maxBytes/(1024*1024)), "")
	return checked, updated
}

var validHLSSegment = regexp.MustCompile(`^seg[0-9]{1,6}\.ts$`)

func hlsVideoDir(c config.Config, id string) string {
	return filepath.Join(videoFolder(c, id), "hls")
}

func hlsPlaylistReady(c config.Config, id string) (string, bool, bool) {
	for _, dir := range []string{hlsVideoDir(c, id), filepath.Join(videoCacheDir(c), "hls", id)} {
		p := filepath.Join(dir, "index.m3u8")
		if data, err := os.ReadFile(p); err == nil {
			s := string(data)
			hasSeg := strings.Contains(s, ".ts")
			done := strings.Contains(s, "#EXT-X-ENDLIST")
			return p, hasSeg, done
		}
	}
	return filepath.Join(hlsVideoDir(c, id), "index.m3u8"), false, false
}

func (a *App) startHLSSession(c config.Config, id string) {
	a.hlsMu.Lock()
	if a.hlsActive == nil {
		a.hlsActive = map[string]bool{}
	}
	if a.hlsErr == nil {
		a.hlsErr = map[string]string{}
	}
	if a.hlsActive[id] {
		a.hlsMu.Unlock()
		return
	}
	a.hlsActive[id] = true
	delete(a.hlsErr, id)
	a.hlsMu.Unlock()

	go func() {
		started := time.Now()
		setErr := func(msg string) {
			a.hlsMu.Lock()
			a.hlsErr[id] = msg
			delete(a.hlsActive, id)
			a.hlsMu.Unlock()
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "hls", Status: 502, DurationMs: time.Since(started).Milliseconds(), Error: msg})
		}
		// Prefer local source <id>/mp4/<id>.mp4 when already present on disk!
		if mp4Path, ok := videoCacheReady(c, id); ok {
			if _, err := a.buildHLSFromLocalMP4(a.ctx, c, id, mp4Path, false); err != nil {
				setErr(err.Error())
				return
			}
			a.hlsMu.Lock()
			delete(a.hlsActive, id)
			a.hlsMu.Unlock()
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "hls", Status: 200, Cached: true, DurationMs: time.Since(started).Milliseconds()})
			return
		}
		ytdlpBin, err := exec.LookPath("yt-dlp")
		if err != nil {
			setErr("yt-dlp is not available on this server")
			return
		}
		ffmpegBin, err := exec.LookPath("ffmpeg")
		if err != nil {
			setErr("ffmpeg is not available on this server")
			return
		}
		dir := hlsVideoDir(c, id)
		_ = os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			setErr("cannot create HLS dir: " + err.Error())
			return
		}
		cmdCtx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		const fmtSpec = "bestvideo[height=1080][vcodec^=avc1]+bestaudio[ext=m4a]/bestvideo[height<=1080][vcodec^=avc1]+bestaudio[ext=m4a]/bestvideo[vcodec^=avc1]+bestaudio/best[ext=mp4]"
		cmd := exec.CommandContext(cmdCtx, ytdlpBin, "--js-runtimes", "node", "--no-warnings", "-f", fmtSpec, "-g", "--no-playlist", "https://www.youtube.com/watch?v="+id)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 240 {
				msg = msg[:240]
			}
			setErr("HLS yt-dlp failed: " + msg)
			return
		}
		var urls []string
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			u := strings.TrimSpace(line)
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				urls = append(urls, u)
			}
		}
		if len(urls) == 0 {
			setErr("HLS yt-dlp returned no stream URLs")
			return
		}
		playlist := filepath.Join(dir, "index.m3u8")
		segPattern := filepath.Join(dir, "seg%03d.ts")
		args := []string{"-hide_banner", "-loglevel", "error", "-y"}
		if len(urls) >= 2 {
			args = append(args, "-i", urls[0], "-i", urls[1], "-map", "0:v:0", "-map", "1:a:0")
		} else {
			args = append(args, "-i", urls[0])
		}
		args = append(args,
			"-c", "copy",
			"-bsf:v", "h264_mp4toannexb",
			"-f", "hls",
			"-hls_time", "3",
			"-hls_list_size", "0",
			"-hls_flags", "independent_segments",
			"-hls_segment_filename", segPattern,
			playlist,
		)
		ffCtx, ffCancel := context.WithTimeout(a.ctx, 10*time.Minute)
		defer ffCancel()
		ffCmd := exec.CommandContext(ffCtx, ffmpegBin, args...)
		ffOut, err := ffCmd.CombinedOutput()
		a.hlsMu.Lock()
		delete(a.hlsActive, id)
		if err != nil {
			msg := strings.TrimSpace(string(ffOut))
			if len(msg) > 240 {
				msg = msg[:240]
			}
			a.hlsErr[id] = "HLS ffmpeg failed: " + msg
			a.hlsMu.Unlock()
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "hls", Status: 502, DurationMs: time.Since(started).Milliseconds(), Error: msg})
			return
		}
		a.hlsMu.Unlock()
		a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: "hls", Status: 200, Cached: false, DurationMs: time.Since(started).Milliseconds()})
	}()
}

func (a *App) hlsServe(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/hls/")
	parts := strings.Split(rel, "/")
	if len(parts) != 2 || !validYouTubeID.MatchString(parts[0]) {
		fail(w, 400, "invalid HLS path")
		return
	}
	id, file := parts[0], parts[1]
	c := a.Config()
	if file == "index.m3u8" {
		p, hasSeg, done := hlsPlaylistReady(c, id)
		if !done && !hasSeg {
			a.startHLSSession(c, id)
			deadline := time.Now().Add(40 * time.Second)
			for time.Now().Before(deadline) {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(350 * time.Millisecond):
				}
				p, hasSeg, done = hlsPlaylistReady(c, id)
				if hasSeg || done {
					break
				}
				a.hlsMu.Lock()
				errMsg := a.hlsErr[id]
				active := a.hlsActive[id]
				a.hlsMu.Unlock()
				if errMsg != "" && !active {
					fail(w, 502, errMsg)
					return
				}
			}
			if !hasSeg && !done {
				fail(w, 504, "HLS stream timed out waiting for first segment")
				return
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			fail(w, 404, "HLS playlist missing")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		if done {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if r.Method == "HEAD" {
			w.WriteHeader(200)
			return
		}
		_, _ = w.Write(data)
		return
	}
	if !validHLSSegment.MatchString(file) {
		fail(w, 400, "invalid HLS segment")
		return
	}
	segPath := filepath.Join(hlsVideoDir(c, id), file)
	if _, err := os.Stat(segPath); err != nil {
		segPath = filepath.Join(videoCacheDir(c), "hls", id, file)
	}
	f, err := os.Open(segPath)
	if err != nil {
		fail(w, 404, "HLS segment not ready")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		fail(w, 404, "HLS segment unavailable")
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, file, fi.ModTime(), f)
}

func (a *App) watchPage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/watch/"))
	id = strings.TrimSuffix(id, "/")
	if !validYouTubeID.MatchString(id) {
		fail(w, 400, "invalid YouTube video ID")
		return
	}
	c := a.Config()
	_, mp4Cached := videoCacheReady(c, id)
	_, hlsHasSeg, hlsDone := hlsPlaylistReady(c, id)
	// Find sibling videos for the same game so Prev / Next links work directly inside /watch/.
	var prevID, nextID, gameTitle string
	for _, cat := range a.Engine().Catalogs(c) {
		for _, rec := range cat.Data {
			if rec.Type != "game" || rec.IGDB == nil {
				continue
			}
			raw, ok := rec.IGDB["videos"].([]any)
			if !ok {
				continue
			}
			var ids []string
			idx := -1
			for _, v := range raw {
				m, ok := v.(map[string]any)
				if !ok {
					continue
				}
				vid, _ := m["video_id"].(string)
				vid = strings.TrimSpace(vid)
				if !validYouTubeID.MatchString(vid) {
					continue
				}
				if vid == id {
					idx = len(ids)
				}
				ids = append(ids, vid)
			}
			if idx >= 0 {
				gameTitle = rec.Name
				if len(ids) > 1 {
					prevID = ids[(idx-1+len(ids))%len(ids)]
					nextID = ids[(idx+1)%len(ids)]
				}
				break
			}
		}
		if gameTitle != "" {
			break
		}
	}
	navPrevHTML, navNextHTML := "", ""
	if prevID != "" {
		navPrevHTML = fmt.Sprintf(`<a class="btn" href="/watch/%s">⏮ Prev Trailer</a>`, prevID)
	}
	if nextID != "" {
		navNextHTML = fmt.Sprintf(`<a class="btn" href="/watch/%s">Next Trailer ⏭</a>`, nextID)
	}
	initialSrc := ""
	initialMsg := "Starting 1080p HLS stream…"
	if hlsDone {
		initialSrc = fmt.Sprintf(` src="/hls/%s/index.m3u8" autoplay`, id)
		initialMsg = "Starting instant 1080p HLS playback…"
	} else if hlsHasSeg {
		initialSrc = fmt.Sprintf(` src="/hls/%s/index.m3u8" autoplay`, id)
	} else if mp4Cached {
		initialSrc = fmt.Sprintf(` src="/hls/%s/index.m3u8" autoplay`, id)
		initialMsg = "Converting local MP4 to 1080p HLS…"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; media-src 'self' https: http:; img-src 'self' https: data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
	if r.Method == "HEAD" {
		w.WriteHeader(200)
		return
	}
	brandLabel := "Playarr Player"
	if gameTitle != "" {
		brandLabel = strings.ReplaceAll(strings.ReplaceAll(gameTitle, "<", "&lt;"), ">", "&gt;")
	}
	html := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Playarr Video</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body { width: 100%%; height: 100%%; background: #05080f; color: #e8edf5; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; overflow: hidden; }
  .wrap { display: flex; flex-direction: column; width: 100%%; height: 100%%; }
  .bar { display: flex; align-items: center; justify-content: space-between; padding: 10px 20px; background: linear-gradient(90deg, #0a1422 0%%, #163d63 100%%); border-bottom: 1px solid #d4a857; flex-shrink: 0; }
  .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 17px; letter-spacing: -0.01em; }
  .qbadge { background: rgba(255,255,255,0.2); border: 1px solid rgba(255,255,255,0.35); border-radius: 999px; padding: 2px 10px; font-size: 11px; font-weight: 700; letter-spacing: 0.04em; }
  .hint { font-size: 13px; color: rgba(255,255,255,0.88); }
  .stage { position: relative; flex: 1; display: flex; align-items: center; justify-content: center; background: #000; min-height: 0; }
  video { width: 100%%; height: 100%%; object-fit: contain; background: #000; outline: none; }
  .status { position: absolute; left: 50%%; top: 50%%; transform: translate(-50%%, -50%%); padding: 14px 24px; border-radius: 10px; background: rgba(10,17,28,0.95); border: 1px solid #38bdf8; font-size: 16px; display: none; text-align: center; max-width: 85%%; }
  .status.show { display: block; }
  .controls { display: flex; align-items: center; justify-content: center; gap: 10px; padding: 10px 16px; background: #0d1320; border-top: 1px solid #243044; flex-shrink: 0; flex-wrap: wrap; }
  .btn { background: #1a2438; color: #fff; border: 1px solid #30425f; border-radius: 8px; padding: 8px 16px; font-size: 14px; font-weight: 600; cursor: pointer; text-decoration: none; }
  .btn:hover, .btn:focus { background: #163d63; border-color: #d4a857; outline: none; }
</style>
</head>
<body>
<div class="wrap">
  <header class="bar">
    <div class="brand">%s <span class="qbadge">1080p HLS</span></div>
    <div class="hint">Close browser (O) to return to Playarr</div>
  </header>
  <main class="stage">
    <video id="v"%s controls playsinline preload="auto"></video>
    <div id="st" class="status show">%s</div>
  </main>
  <div class="controls">
    %s
    <button class="btn" id="b-back" type="button">⏪ -10s</button>
    <button class="btn" id="b-play" type="button">⏯ Play / Pause</button>
    <button class="btn" id="b-fwd" type="button">⏩ +10s</button>
    <button class="btn" id="b-mute" type="button">🔊 Mute</button>
    <button class="btn" id="b-fs" type="button">⛶ Fullscreen</button>
    %s
  </div>
</div>
<script>
(function() {
  var id = '%s';
  var hasInitial = %t;
  var v = document.getElementById('v'), st = document.getElementById('st');
  var triedFallback = false;
  function show(msg) { st.textContent = msg; st.className = 'status show'; }
  function hide() { st.className = 'status'; }
  function tryPlay() {
    try {
      var p = v.play();
      if (p && typeof p.catch === 'function') p.catch(function(){});
    } catch(e) {}
  }
  function fallbackMP4() {
    if (triedFallback) return;
    triedFallback = true;
    show('Switching to MP4 fallback…');
    v.src = '/video/play/' + id + '.mp4';
    v.load();
    tryPlay();
  }
  v.addEventListener('playing', hide);
  v.addEventListener('canplay', function() { hide(); tryPlay(); });
  v.addEventListener('waiting', function() { show('Buffering…'); });
  v.addEventListener('error', function() {
    if (!triedFallback && v.src && v.src.indexOf('/hls/') !== -1) {
      fallbackMP4();
      return;
    }
    var code = v.error ? v.error.code : 0;
    show('Video error (code ' + code + '). Press Play or check Video Logs.');
  });
  if (hasInitial) {
    tryPlay();
  } else {
    var nativeHLS = v.canPlayType('application/vnd.apple.mpegurl') !== '' || v.canPlayType('application/x-mpegURL') !== '';
    if (nativeHLS) {
      show('Starting 1080p HLS live stream…');
      v.src = '/hls/' + id + '/index.m3u8';
      v.load();
      tryPlay();
    } else {
      fallbackMP4();
    }
  }
  document.getElementById('b-back').onclick = function() { try { v.currentTime = Math.max(0, v.currentTime - 10); } catch(e){} };
  document.getElementById('b-fwd').onclick = function() { try { v.currentTime = v.currentTime + 10; } catch(e){} };
  document.getElementById('b-play').onclick = function() { if (v.paused) tryPlay(); else v.pause(); };
  document.getElementById('b-mute').onclick = function() { v.muted = !v.muted; this.textContent = v.muted ? '🔇 Unmute' : '🔊 Mute'; };
  document.getElementById('b-fs').onclick = function() {
    var fn = v.requestFullscreen || v.webkitRequestFullscreen || v.webkitEnterFullscreen;
    if (fn) try { fn.call(v); } catch(e){}
  };
  document.addEventListener('keydown', function(e) {
    if (e.key === ' ' || e.keyCode === 32) { e.preventDefault(); if (v.paused) tryPlay(); else v.pause(); }
    else if (e.key === 'ArrowLeft' || e.keyCode === 37) { try { v.currentTime = Math.max(0, v.currentTime - 10); } catch(ex){} }
    else if (e.key === 'ArrowRight' || e.keyCode === 39) { try { v.currentTime = v.currentTime + 10; } catch(ex){} }
    else if (e.key === 'm' || e.key === 'M') { v.muted = !v.muted; }
  });
})();
</script>
</body>
</html>`, brandLabel, initialSrc, initialMsg, navPrevHTML, navNextHTML, id, mp4Cached || hlsDone || hlsHasSeg)
	_, _ = w.Write([]byte(html))
}

func (a *App) videoPlay(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/video/play/"), ".mp4")
	logErr := func(status int, msg string) {
		a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: status, DurationMs: time.Since(started).Milliseconds(), Error: msg, Stack: string(debug.Stack())})
		fail(w, status, msg)
	}
	if !validYouTubeID.MatchString(id) {
		logErr(400, "invalid YouTube video ID")
		return
	}
	// Fast path: serve pre-cached 1080p faststart MP4 directly from disk (0ms latency, instant Range seeking).
	if p, ok := videoCacheReady(a.Config(), id); ok {
		f, err := os.Open(p)
		if err == nil {
			defer f.Close()
			if fi, err := f.Stat(); err == nil {
				w.Header().Set("Content-Type", "video/mp4")
				w.Header().Set("Accept-Ranges", "bytes")
				a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: 200, Cached: true, DurationMs: time.Since(started).Milliseconds()})
				http.ServeContent(w, r, id+".mp4", fi.ModTime(), f)
				return
			}
		}
	}
	// If ffmpeg is installed, cache the true 1080p MP4 once and serve it straight from disk.
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		if p, cached, err := a.ensureCachedVideo1080p(r.Context(), a.Config(), id, false); err == nil {
			if f, err := os.Open(p); err == nil {
				defer f.Close()
				if fi, err := f.Stat(); err == nil {
					w.Header().Set("Content-Type", "video/mp4")
					w.Header().Set("Accept-Ranges", "bytes")
					a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: 200, Cached: cached, DurationMs: time.Since(started).Milliseconds()})
					http.ServeContent(w, r, id+".mp4", fi.ModTime(), f)
					return
				}
			}
		}
	}
	streamURL, cached, err := a.resolveYouTubeStream(r.Context(), id)
	if err != nil {
		logErr(502, err.Error())
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, streamURL, nil)
	if err != nil {
		logErr(502, "invalid upstream request")
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		logErr(502, "upstream stream failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Accept-Ranges", "bytes")
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	w.WriteHeader(resp.StatusCode)
	a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: resp.StatusCode, Cached: cached, DurationMs: time.Since(started).Milliseconds()})
	if r.Method != "HEAD" {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (a *App) videoStream(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	logErr := func(status int, msg string) {
		a.addVideoLog(videoLogEntry{
			Time:       time.Now().UTC().Format(time.RFC3339),
			VideoID:    id,
			IP:         ip,
			Status:     status,
			DurationMs: time.Since(started).Milliseconds(),
			Error:      msg,
			Stack:      string(debug.Stack()),
		})
		fail(w, status, msg)
	}
	if !validYouTubeID.MatchString(id) {
		logErr(400, "invalid YouTube video ID")
		return
	}
	// Prefer pre-caching true 1080p MP4 locally when ffmpeg is available.
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		if _, cached, err := a.ensureCachedVideo1080p(r.Context(), a.Config(), id, false); err == nil {
			localURL := "/video/play/" + id + ".mp4"
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: 200, Cached: cached, DurationMs: time.Since(started).Milliseconds()})
			if r.URL.Query().Get("redirect") == "1" {
				http.Redirect(w, r, localURL, http.StatusFound)
				return
			}
			jsonOut(w, 200, map[string]any{"id": id, "url": localURL, "format": "mp4", "quality": "1080p", "cached": cached, "cached_on_disk": true})
			return
		} else {
			a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: 500, DurationMs: time.Since(started).Milliseconds(), Error: err.Error()})
		}
	}
	streamURL, cached, err := a.resolveYouTubeStream(r.Context(), id)
	if err != nil {
		logErr(502, err.Error())
		return
	}
	a.addVideoLog(videoLogEntry{Time: time.Now().UTC().Format(time.RFC3339), VideoID: id, IP: ip, Status: 200, Cached: cached, DurationMs: time.Since(started).Milliseconds()})
	if r.URL.Query().Get("redirect") == "1" {
		http.Redirect(w, r, streamURL, http.StatusFound)
		return
	}
	jsonOut(w, 200, map[string]any{"id": id, "url": streamURL, "format": "mp4", "cached": cached})
}

func (a *App) download(w http.ResponseWriter, r *http.Request) {
	c := a.Config()
	p := r.URL.Path
	if p == "/background" {
		if c.Background == "" || !ps4.ValidImageFile(c.Background) {
			http.NotFound(w, r)
			return
		}
		serveFile(w, r, filepath.Dir(c.Background), filepath.Base(c.Background))
		return
	}
	if strings.HasPrefix(p, "/pkg/") {
		rel := strings.TrimPrefix(p, "/pkg/")
		parts := strings.SplitN(rel, "/", 2)
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		for _, v := range a.Engine().Snapshot() {
			if v.Mapping != parts[0] || v.Relative != parts[1] {
				continue
			}
			// The published snapshot authorizes this root. Pending mapping edits
			// must not break downloads belonging to the current/completing job.
			if r.Method == "GET" && r.Header.Get("Range") == "" {
				go a.recordHistory("/pkg/"+rel, r.RemoteAddr)
			}
			ad, finish := a.startActiveDownload(r, v.Package.Title, v.Package.TitleID, v.Category, v.Package.Version, v.Size)
			defer finish()
			outW := w
			if ad != nil {
				outW = &countingResponseWriter{ResponseWriter: w, bytes: &ad.BytesSent, status: 200}
			}
			serveFile(outW, r, v.Root, v.Relative)
			return
		}
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(p, "/covers/")
	if rel == "fallback.svg" || rel == "fallback.png" {
		a.asset(w, r, rel)
		return
	}
	if ext := strings.ToLower(filepath.Ext(rel)); ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		http.NotFound(w, r)
		return
	}
	resolved, e := storage.Resolve(c.CoversDir(), rel)
	if e != nil || !ps4.ValidImageFile(resolved) {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, c.CoversDir(), rel)
}

// CheckPath is used by CLI and setup to verify server-native directory access.
func CheckPath(path string) error {
	s, e := os.Stat(path)
	if e != nil {
		return e
	}
	if !s.IsDir() {
		return fs.ErrInvalid
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = f.ReadDir(1)
	if e == io.EOF {
		return nil
	}
	return e
}

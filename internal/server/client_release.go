// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	clientGitHubRepo   = "matrixn/PS4-Games-Installer"
	clientGitHubLatest = "https://api.github.com/repos/" + clientGitHubRepo + "/releases/latest"
	clientGitHubPage   = "https://github.com/" + clientGitHubRepo + "/releases/latest"
	maxClientPKGBytes  = 128 << 20 // 128 MB cap
	geoCacheTTL        = time.Hour
)

var (
	reSafeGuideAsset = regexp.MustCompile(`^[a-z0-9_-]+\.(png|jpg|jpeg|webp)$`)
	clientSyncMu     sync.Mutex
	geoMu            sync.Mutex
	geoCache         = map[string]geoCacheEntry{}
)

type geoCacheEntry struct {
	Country string
	Expires time.Time
}

type clientReleaseState struct {
	Repo              string `json:"repo"`
	Tag               string `json:"tag,omitempty"`
	ReleaseName       string `json:"release_name,omitempty"`
	PublishedAt       string `json:"published_at,omitempty"`
	ReleaseURL        string `json:"release_url,omitempty"`
	Notes             string `json:"notes,omitempty"`
	AssetName         string `json:"asset_name,omitempty"`
	AssetSize         int64  `json:"asset_size,omitempty"`
	GitHubDownloadURL string `json:"github_download_url,omitempty"`
	LocalFile         string `json:"local_file,omitempty"`
	LocalSize         int64  `json:"local_size,omitempty"`
	BrandedAssetName  string `json:"branded_asset_name,omitempty"`
	BrandedAssetSize  int64  `json:"branded_asset_size,omitempty"`
	BrandedGitHubURL  string `json:"branded_github_url,omitempty"`
	BrandedLocalFile  string `json:"branded_local_file,omitempty"`
	BrandedLocalSize  int64  `json:"branded_local_size,omitempty"`
	SelfAssetName     string `json:"self_asset_name,omitempty"`
	SelfAssetSize     int64  `json:"self_asset_size,omitempty"`
	SelfGitHubURL     string `json:"self_github_url,omitempty"`
	SelfShaGitHubURL  string `json:"self_sha_github_url,omitempty"`
	SelfLocalFile     string `json:"self_local_file,omitempty"`
	SelfLocalSize     int64  `json:"self_local_size,omitempty"`
	SelfSHA256        string `json:"self_sha256,omitempty"`
	CheckedAt         string `json:"checked_at,omitempty"`
	DownloadedAt      string `json:"downloaded_at,omitempty"`
	LastError         string `json:"last_error,omitempty"`
}

func (a *App) clientReleaseDir(c config.Config) string {
	return filepath.Join(c.DataDir, "client-release")
}

func (a *App) clientReleaseStatePath(c config.Config) string {
	return filepath.Join(a.clientReleaseDir(c), "state.json")
}

func (a *App) loadClientReleaseState(c config.Config) clientReleaseState {
	st := clientReleaseState{
		Repo:       clientGitHubRepo,
		ReleaseURL: clientGitHubPage,
	}
	if b, err := os.ReadFile(a.clientReleaseStatePath(c)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Repo == "" {
		st.Repo = clientGitHubRepo
	}
	if st.ReleaseURL == "" {
		st.ReleaseURL = clientGitHubPage
	}
	return st
}

func (a *App) saveClientReleaseState(c config.Config, st clientReleaseState) error {
	if err := os.MkdirAll(a.clientReleaseDir(c), 0o755); err != nil {
		return err
	}
	return storage.JSON(a.clientReleaseStatePath(c), st)
}

func safePKGName(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, `/\`) {
		return ""
	}
	if !strings.HasSuffix(strings.ToLower(base), ".pkg") {
		return ""
	}
	return base
}

func allowedGitHubURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "github.com" || h == "objects.githubusercontent.com" || h == "release-assets.githubusercontent.com"
}

func (a *App) localPKGFilePath(c config.Config, rawFile string) (string, int64, bool) {
	name := safePKGName(rawFile)
	if name == "" {
		return "", 0, false
	}
	p := filepath.Join(a.clientReleaseDir(c), name)
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return "", 0, false
	}
	return p, fi.Size(), true
}

func (a *App) localPKGPath(c config.Config, st clientReleaseState) (string, int64, bool) {
	return a.localPKGFilePath(c, st.LocalFile)
}

func isBrandedPKG(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), "_branded.pkg")
}

func (a *App) localSelfPath(c config.Config, rawFile string) (string, int64, bool) {
	base := filepath.Base(strings.TrimSpace(rawFile))
	if base != "Playarr.self" {
		return "", 0, false
	}
	p := filepath.Join(a.clientReleaseDir(c), base)
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return "", 0, false
	}
	return p, fi.Size(), true
}

func (a *App) downloadGitHubSmallText(ctx context.Context, rawURL string) (string, error) {
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 || !allowedGitHubURL(req.URL.String()) {
				return errors.New("blocked redirect")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Playarr-Server/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return strings.TrimSpace(string(b)), err
}

func parseShaToken(raw string) string {
	var out strings.Builder
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') {
			out.WriteByte(ch)
		} else if ch >= 'A' && ch <= 'F' {
			out.WriteByte(ch - 'A' + 'a')
		} else if out.Len() > 0 {
			break
		}
		if out.Len() == 64 {
			break
		}
	}
	if out.Len() != 64 {
		return ""
	}
	return out.String()
}

func (a *App) downloadGitHubPKG(ctx context.Context, dir, assetName, assetURL string) (int64, error) {
	httpClient := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			if !allowedGitHubURL(req.URL.String()) {
				return fmt.Errorf("blocked redirect host: %s", req.URL.Hostname())
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, "GET", assetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Playarr-Server/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("GitHub download HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp(dir, ".client-pkg-*")
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxClientPKGBytes+1))
	closeErr := tmp.Close()
	if err != nil || closeErr != nil || n <= 0 || n > maxClientPKGBytes {
		_ = os.Remove(tmpPath)
		if err != nil {
			return 0, err
		}
		return 0, errors.New("download failed or exceeded 128 MB limit")
	}
	destPath := filepath.Join(dir, assetName)
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return 0, err
	}
	return n, nil
}

type ghReleasePayload struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func fetchLatestGitHubRelease(ctx context.Context, endpoint string) (ghReleasePayload, error) {
	var rel ghReleasePayload
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Playarr-Server/"+Version)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return rel, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return rel, fmt.Errorf("GitHub API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return rel, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return rel, errors.New("GitHub release missing tag_name")
	}
	return rel, nil
}

func (a *App) syncClientReleaseTask(ctx context.Context, c config.Config, force bool) {
	taskID := "sync-client-pkg"
	if force {
		taskID = "sync-client-pkg-force"
	}
	if !clientSyncMu.TryLock() {
		return
	}
	defer clientSyncMu.Unlock()

	a.taskStart(taskID, "running", 2, "Checking latest GitHub release for "+clientGitHubRepo+"...")
	st := a.loadClientReleaseState(c)
	st.CheckedAt = time.Now().UTC().Format(time.RFC3339)

	rel, err := fetchLatestGitHubRelease(ctx, clientGitHubLatest)
	if err != nil {
		st.LastError = err.Error()
		_ = a.saveClientReleaseState(c, st)
		a.taskFinish(taskID, "failed", "", err.Error())
		a.Engine().Log("Client PKG sync failed: " + err.Error())
		return
	}

	var assetName, assetURL string
	var assetSize int64
	var bName, bURL string
	var bSize int64
	var selfURL, selfShaURL string
	var selfSize int64
	for _, as := range rel.Assets {
		if !allowedGitHubURL(as.BrowserDownloadURL) {
			continue
		}
		base := filepath.Base(strings.TrimSpace(as.Name))
		if base == "Playarr.self" {
			selfURL, selfSize = as.BrowserDownloadURL, as.Size
			continue
		}
		if base == "Playarr.self.sha256" {
			selfShaURL = as.BrowserDownloadURL
			continue
		}
		safe := safePKGName(as.Name)
		if safe == "" {
			continue
		}
		if isBrandedPKG(safe) {
			if bName == "" {
				bName, bURL, bSize = safe, as.BrowserDownloadURL, as.Size
			}
		} else if assetName == "" {
			assetName, assetURL, assetSize = safe, as.BrowserDownloadURL, as.Size
		}
	}
	if assetName == "" && bName == "" {
		msg := fmt.Sprintf("Release %s has no .pkg asset attached", rel.TagName)
		st.Tag = rel.TagName
		st.ReleaseName = rel.Name
		st.PublishedAt = rel.PublishedAt
		st.ReleaseURL = rel.HTMLURL
		st.LastError = msg
		_ = a.saveClientReleaseState(c, st)
		a.taskFinish(taskID, "failed", "", msg)
		return
	}

	notes := strings.TrimSpace(rel.Body)
	if len(notes) > 3500 {
		notes = notes[:3500] + "\n..."
	}
	st.Tag = rel.TagName
	st.ReleaseName = strings.TrimSpace(rel.Name)
	st.PublishedAt = rel.PublishedAt
	if rel.HTMLURL != "" {
		st.ReleaseURL = rel.HTMLURL
	}
	st.Notes = notes
	if assetName != "" {
		st.AssetName, st.AssetSize, st.GitHubDownloadURL = assetName, assetSize, assetURL
	}
	if bName != "" {
		st.BrandedAssetName, st.BrandedAssetSize, st.BrandedGitHubURL = bName, bSize, bURL
	}
	if selfURL != "" {
		st.SelfAssetName, st.SelfAssetSize, st.SelfGitHubURL = "Playarr.self", selfSize, selfURL
	}
	if selfShaURL != "" {
		st.SelfShaGitHubURL = selfShaURL
	}

	dir := a.clientReleaseDir(c)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		st.LastError = err.Error()
		_ = a.saveClientReleaseState(c, st)
		a.taskFinish(taskID, "failed", "", err.Error())
		return
	}

	downloaded := 0
	if assetName != "" {
		_, curSize, curReady := a.localPKGFilePath(c, st.LocalFile)
		if force || !curReady || st.LocalFile != assetName || (assetSize > 0 && curSize != assetSize) {
			a.taskUpdate(taskID, 0, 2, fmt.Sprintf("Downloading %s (%s)...", assetName, rel.TagName), "Downloading clean PKG "+assetName)
			n, err := a.downloadGitHubPKG(ctx, dir, assetName, assetURL)
			if err != nil {
				st.LastError = err.Error()
				_ = a.saveClientReleaseState(c, st)
				a.taskFinish(taskID, "failed", "", err.Error())
				return
			}
			st.LocalFile, st.LocalSize = assetName, n
			downloaded++
		}
	}
	if bName != "" {
		_, curBSize, curBReady := a.localPKGFilePath(c, st.BrandedLocalFile)
		if force || !curBReady || st.BrandedLocalFile != bName || (bSize > 0 && curBSize != bSize) {
			a.taskUpdate(taskID, 1, 2, fmt.Sprintf("Downloading %s (%s)...", bName, rel.TagName), "Downloading branded PKG "+bName)
			n, err := a.downloadGitHubPKG(ctx, dir, bName, bURL)
			if err != nil {
				st.LastError = err.Error()
				_ = a.saveClientReleaseState(c, st)
				a.taskFinish(taskID, "failed", "", err.Error())
				return
			}
			st.BrandedLocalFile, st.BrandedLocalSize = bName, n
			downloaded++
		}
	}
	if selfURL != "" && selfShaURL != "" {
		if shaText, err := a.downloadGitHubSmallText(ctx, selfShaURL); err == nil {
			if remoteSha := parseShaToken(shaText); remoteSha != "" {
				_, curSSize, curSReady := a.localSelfPath(c, st.SelfLocalFile)
				if force || !curSReady || st.SelfSHA256 != remoteSha || (selfSize > 0 && curSSize != selfSize) {
					a.taskUpdate(taskID, 1, 2, "Downloading Playarr.self...", "Downloading Playarr.self for loader auto-update")
					if n, err := a.downloadGitHubPKG(ctx, dir, "Playarr.self", selfURL); err == nil {
						st.SelfLocalFile, st.SelfLocalSize, st.SelfSHA256 = "Playarr.self", n, remoteSha
						_ = os.WriteFile(filepath.Join(dir, "Playarr.self.sha256"), []byte(remoteSha+"  Playarr.self\n"), 0o644)
						downloaded++
					}
				}
			}
		}
	}
	// Remove older mirrored PKG files so disk stays clean.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			nm := ent.Name()
			if nm != st.LocalFile && nm != st.BrandedLocalFile && strings.HasSuffix(strings.ToLower(nm), ".pkg") {
				_ = os.Remove(filepath.Join(dir, nm))
			}
		}
	}
	if downloaded > 0 {
		st.DownloadedAt = time.Now().UTC().Format(time.RFC3339)
	}
	st.LastError = ""
	if err := a.saveClientReleaseState(c, st); err != nil {
		a.taskFinish(taskID, "failed", "", err.Error())
		return
	}
	summary := fmt.Sprintf("Up to date: %s (clean: %v, branded: %v)", rel.TagName, st.LocalFile != "", st.BrandedLocalFile != "")
	if downloaded > 0 {
		summary = fmt.Sprintf("Mirrored %s (%d file(s), clean: %s, branded: %s)", rel.TagName, downloaded, st.LocalFile, st.BrandedLocalFile)
	}
	a.taskUpdate(taskID, 2, 2, summary, summary)
	a.taskFinish(taskID, "complete", summary, "")
	a.Engine().Log("Client PKG sync: " + summary)
}

func (a *App) clientReleaseAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	c := a.Config()
	st := a.loadClientReleaseState(c)
	_, size, ready := a.localPKGPath(c, st)
	_, bSize, bReady := a.localPKGFilePath(c, st.BrandedLocalFile)
	_, sSize, sReady := a.localSelfPath(c, st.SelfLocalFile)
	if sReady && st.SelfSHA256 == "" {
		sReady = false
	}
	if st.CheckedAt == "" {
		go a.syncClientReleaseTask(a.ctx, c, false)
	} else if ts, err := time.Parse(time.RFC3339, st.CheckedAt); err == nil && time.Since(ts) > 6*time.Hour {
		go a.syncClientReleaseTask(a.ctx, c, false)
	}
	dlBase := c.Downloads()
	localURL, bgftURL := "", ""
	if ready {
		localURL = "/downloads/playarr-client.pkg"
		if dlBase != "" {
			bgftURL = dlBase + localURL
		}
	}
	bLocalURL, bBgftURL := "", ""
	if bReady {
		bLocalURL = "/downloads/playarr-client-branded.pkg"
		if dlBase != "" {
			bBgftURL = dlBase + bLocalURL
		}
	}
	sLocalURL, sBgftURL := "", ""
	if sReady {
		sLocalURL = "/downloads/Playarr.self"
		if dlBase != "" {
			sBgftURL = dlBase + sLocalURL
		}
	}
	jsonOut(w, 200, map[string]any{
		"repo":                      st.Repo,
		"tag":                       st.Tag,
		"release_name":              st.ReleaseName,
		"published_at":              st.PublishedAt,
		"release_url":               st.ReleaseURL,
		"notes":                     st.Notes,
		"asset_name":                st.AssetName,
		"asset_size":                st.AssetSize,
		"github_download_url":       st.GitHubDownloadURL,
		"local_ready":               ready,
		"local_file":                st.LocalFile,
		"local_size":                size,
		"local_download_url":        localURL,
		"bgft_download_url":         bgftURL,
		"branded_asset_name":        st.BrandedAssetName,
		"branded_asset_size":        st.BrandedAssetSize,
		"branded_github_url":        st.BrandedGitHubURL,
		"branded_local_ready":       bReady,
		"branded_local_file":        st.BrandedLocalFile,
		"branded_local_size":        bSize,
		"branded_download_url":      bLocalURL,
		"bgft_branded_download_url": bBgftURL,
		"self_local_ready":          sReady,
		"self_local_size":           sSize,
		"self_sha256":               st.SelfSHA256,
		"self_download_url":         sLocalURL,
		"bgft_self_download_url":    sBgftURL,
		"checked_at":                st.CheckedAt,
		"downloaded_at":             st.DownloadedAt,
		"last_error":                st.LastError,
		"download_url":              dlBase,
		"server_url":                strings.TrimRight(c.PublicURL, "/"),
		"server_version":            Version,
	})
}

func (a *App) clientReleaseDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		fail(w, 405, "GET or HEAD required")
		return
	}
	c := a.Config()
	st := a.loadClientReleaseState(c)
	if r.URL.Path == "/downloads/Playarr.self" {
		p, _, ready := a.localSelfPath(c, st.SelfLocalFile)
		if !ready {
			fail(w, 404, "Playarr.self is not cached on this server yet.")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="Playarr.self"`)
		serveFile(w, r, filepath.Dir(p), "Playarr.self")
		return
	}
	if r.URL.Path == "/downloads/Playarr.self.sha256" {
		if st.SelfSHA256 == "" {
			fail(w, 404, "Playarr.self checksum not cached yet.")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(st.SelfSHA256 + "  Playarr.self\n"))
		return
	}
	branded := r.URL.Path == "/downloads/playarr-client-branded.pkg"
	target := st.LocalFile
	if branded {
		target = st.BrandedLocalFile
	}
	p, sz, ready := a.localPKGFilePath(c, target)
	if !ready {
		fail(w, 404, "Client PKG is not cached on this server yet. Ask an administrator to run 'Sync Latest Playarr Client PKG (GitHub)' under Tasks, or download from GitHub.")
		return
	}
	name := filepath.Base(p)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(name, `"`, "")))
	ad, finish := a.startActiveDownload(r, name, "PGIN00001", "client_pkg", st.Tag, sz)
	defer finish()
	outW := w
	if ad != nil {
		outW = &countingResponseWriter{ResponseWriter: w, bytes: &ad.BytesSent, status: 200}
	}
	serveFile(outW, r, filepath.Dir(p), name)
}

func countryToGuideLang(cc string) string {
	switch strings.ToUpper(strings.TrimSpace(cc)) {
	case "RO", "MD":
		return "ro"
	case "ES", "MX", "AR", "CO", "CL", "PE", "UY", "EC", "VE", "GT", "CR", "PA", "DO", "BO", "PY", "SV", "HN", "NI", "CU", "PR":
		return "es"
	case "FR", "BE", "LU", "MC", "SN", "CI", "CM", "MA", "TN", "DZ", "HT":
		return "fr"
	case "DE", "AT", "LI":
		return "de"
	case "IT", "SM", "VA":
		return "it"
	default:
		return "en"
	}
}

func acceptHeaderGuideLang(hdr string) string {
	for _, part := range strings.Split(hdr, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if len(tag) >= 2 {
			switch tag[:2] {
			case "ro", "es", "fr", "de", "it", "en":
				return tag[:2]
			}
		}
	}
	return "en"
}

func publicClientIP(r *http.Request) string {
	var candidates []string
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		for _, part := range strings.Split(xff, ",") {
			candidates = append(candidates, strings.TrimSpace(part))
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		candidates = append(candidates, xri)
	}
	candidates = append(candidates, clientRemoteIP(r.RemoteAddr))
	for _, raw := range candidates {
		ip := net.ParseIP(raw)
		if ip == nil {
			continue
		}
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			continue
		}
		return ip.String()
	}
	return ""
}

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

	lctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(lctx, "GET", "http://ip-api.com/json/"+url.PathEscape(ip)+"?fields=status,countryCode", nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 1500 * time.Millisecond}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var out struct {
		Status      string `json:"status"`
		CountryCode string `json:"countryCode"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil || out.Status != "success" {
		return ""
	}
	cc := strings.ToUpper(strings.TrimSpace(out.CountryCode))
	geoMu.Lock()
	if len(geoCache) > 2048 {
		geoCache = map[string]geoCacheEntry{}
	}
	geoCache[ip] = geoCacheEntry{Country: cc, Expires: now.Add(geoCacheTTL)}
	geoMu.Unlock()
	return cc
}

func (a *App) guideLangAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	lang := "en"
	country := ""
	source := "default"
	if cf := strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry"))); len(cf) == 2 && cf != "XX" && cf != "T1" {
		country = cf
		lang = countryToGuideLang(cf)
		source = "cf"
	} else if ip := publicClientIP(r); ip != "" {
		if cc := lookupIPCountry(r.Context(), ip); cc != "" {
			country = cc
			lang = countryToGuideLang(cc)
			source = "ip"
		}
	}
	if source == "default" {
		if al := r.Header.Get("Accept-Language"); al != "" {
			lang = acceptHeaderGuideLang(al)
			source = "header"
		}
	}
	jsonOut(w, 200, map[string]any{
		"lang":      lang,
		"country":   country,
		"source":    source,
		"supported": []string{"en", "ro", "es", "fr", "de", "it"},
	})
}

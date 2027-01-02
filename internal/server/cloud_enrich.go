// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"ps4server/internal/scanner"
	"regexp"
	"strings"
	"time"
)

var (
	reCloudNoiseBracket = regexp.MustCompile(`(\[[^\]]*\]|\([^)]*\))`)
	reCloudNoiseSuffix  = regexp.MustCompile(`(?i)\b(CUSA\d{5}|[A-Z]{4}\d{5}|v\d+(?:[.\s]+\d+)*|fpkg|ps4|duplex|cyb1k|opoisso893|base|update|patch|dlc|multi\d*|eng|rus|eur|usa|jpn)\b`)
	reCloudMultiSpace   = regexp.MustCompile(`\s+`)
)

func cloudLookupTitle(f CloudFileEntry) string {
	if f.Inspected && strings.TrimSpace(f.Name) != "" {
		return strings.TrimSpace(f.Name)
	}
	s := reCloudNoiseBracket.ReplaceAllString(f.Name, " ")
	s = reCloudNoiseSuffix.ReplaceAllString(s, " ")
	s = strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(s)
	s = strings.TrimSpace(reCloudMultiSpace.ReplaceAllString(s, " "))
	if s == "" {
		return f.Name
	}
	return s
}

const cloudIconMaxBytes = 4 * 1024 * 1024

// httpRangeReaderAt lets ps4.Parse inspect remote PKG headers and icon0.png over HTTP 206 Range
// requests without downloading the whole game file or requiring SSH/SFTP access.
type httpRangeReaderAt struct {
	ctx    context.Context
	client *http.Client
	url    string
	user   string
	pass   string
	size   int64
}

func (rr *httpRangeReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || (rr.size > 0 && off >= rr.size) {
		return 0, io.EOF
	}
	end := off + int64(len(p)) - 1
	if rr.size > 0 && end >= rr.size {
		end = rr.size - 1
	}
	req, err := http.NewRequestWithContext(rr.ctx, "GET", rr.url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, end))
	if rr.user != "" {
		req.SetBasicAuth(rr.user, rr.pass)
	}
	resp, err := rr.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d on range read", resp.StatusCode)
	}
	// If server ignored Range and returned 200 for offset > 0, abort instead of reading a 50 GB game.
	if resp.StatusCode == http.StatusOK && off > 0 {
		return 0, fmt.Errorf("remote server does not support HTTP Range requests")
	}
	want := int(end - off + 1)
	n, err := io.ReadFull(io.LimitReader(resp.Body, int64(want)), p[:want])
	if err == io.ErrUnexpectedEOF {
		return n, io.EOF
	}
	return n, err
}

func cloudCoverKey(relPath string) string {
	sum := sha1.Sum([]byte(relPath))
	return "cloud-" + hex.EncodeToString(sum[:8])
}

func (a *App) headRemoteSize(ctx context.Context, client *http.Client, targetURL, user, pass string) (int64, bool) {
	req, err := http.NewRequestWithContext(ctx, "HEAD", targetURL, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || resp.ContentLength <= 0 {
		return 0, false
	}
	acceptsRange := strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes") || resp.Header.Get("Accept-Ranges") == ""
	return resp.ContentLength, acceptsRange
}

func (a *App) inspectCloudPKG(ctx context.Context, c config.Config, src config.CloudSource, f *CloudFileEntry) bool {
	if f.Downloading {
		return false
	}
	targetURL := ""
	user, pass := c.Cloud.Username, c.Cloud.Password
	if src.Provider == "torbox" || f.Provider == "torbox" {
		if f.TorrentID <= 0 {
			return false
		}
		cdnURL, err := resolveTorboxDownloadURL(ctx, src, f.TorrentID, f.FileID, "")
		if err != nil {
			a.Engine().Log(fmt.Sprintf("TorBox PKG inspect skipped (%s): %v", f.RelPath, err))
			return false
		}
		targetURL = cdnURL
		user, pass = "", ""
	} else {
		targetURL = cloudJoinURL(c.Cloud.BaseURL, f.RelPath, c.Cloud.Token)
	}
	client := &http.Client{Timeout: 15 * time.Second}

	size, ok := a.headRemoteSize(ctx, client, targetURL, user, pass)
	if !ok || size <= 0 {
		return false
	}
	f.SizeBytes = size

	rr := &httpRangeReaderAt{
		ctx:    ctx,
		client: client,
		url:    targetURL,
		user:   user,
		pass:   pass,
		size:   size,
	}
	pkg, err := ps4.Parse(rr, size)
	if err != nil {
		a.Engine().Log(fmt.Sprintf("Cloud PKG range parse skipped (%s): %v", f.RelPath, err))
		return false
	}
	if pkg.Title != "" {
		f.Name = pkg.Title
	}
	if pkg.TitleID != "" {
		f.TitleID = pkg.TitleID
	}
	if pkg.ContentID != "" {
		f.ContentID = pkg.ContentID
	}
	if pkg.Version != "" {
		f.Version = pkg.Version
	}
	if pkg.Firmware != nil && *pkg.Firmware != "" {
		f.Firmware = *pkg.Firmware
	}
	if classified := ps4.Classify(pkg.Category, f.RelPath); classified != "" {
		f.Type = classified
	}
	if reg := ps4.Region(pkg.ContentID); reg != "" {
		f.Region = reg
	}
	if !pkg.Meta.Empty() {
		metaCopy := pkg.Meta
		f.PkgMeta = &metaCopy
	}

	// Extract official icon0.png over a single HTTP Range call and cache it locally in covers/.
	if !pkg.Icon.Encrypted && pkg.Icon.Size > 0 && pkg.Icon.Size <= cloudIconMaxBytes && pkg.Icon.Offset >= 0 && pkg.Icon.Offset+pkg.Icon.Size <= size {
		buf := make([]byte, pkg.Icon.Size)
		if n, rerr := rr.ReadAt(buf, pkg.Icon.Offset); (rerr == nil || rerr == io.EOF) && n > 0 && ps4.ValidImage(buf[:n]) {
			coversDir := c.CoversDir()
			if os.MkdirAll(coversDir, 0o755) == nil {
				fileName := cloudCoverKey(f.RelPath) + ".png"
				dest := filepath.Join(coversDir, fileName)
				if os.WriteFile(dest, buf[:n], 0o644) == nil {
					f.CoverFile = fileName
				}
			}
		}
	}
	f.Inspected = true
	return true
}

func (a *App) enrichCloudFiles(ctx context.Context, c config.Config, files []CloudFileEntry, prev []CloudFileEntry) []CloudFileEntry {
	return a.enrichCloudFilesForSource(ctx, c, config.CloudSource{
		Provider: c.Cloud.Provider,
		BaseURL:  c.Cloud.BaseURL,
		Username: c.Cloud.Username,
		Password: c.Cloud.Password,
		Token:    c.Cloud.Token,
	}, files, prev)
}

func sfoCategoryForCloudType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "game", "gd", "gda", "gdo":
		return "gd"
	case "update", "gp", "gdp":
		return "gp"
	case "dlc", "ac":
		return "ac"
	default:
		return ""
	}
}

func (a *App) enrichCloudFilesForSource(ctx context.Context, c config.Config, src config.CloudSource, files []CloudFileEntry, prev []CloudFileEntry) []CloudFileEntry {
	prevByPath := map[string]CloudFileEntry{}
	for _, pf := range prev {
		prevByPath[pf.RelPath] = pf
	}

	for i := range files {
		if ctx.Err() != nil {
			break
		}
		if files[i].Downloading {
			continue
		}
		// Reuse previously extracted header/cover/IGDB metadata when the file was already inspected.
		if old, ok := prevByPath[files[i].RelPath]; ok && old.Inspected {
			old.SizeBytes = files[i].SizeBytes
			if old.SizeBytes == 0 {
				old.SizeBytes = prevByPath[files[i].RelPath].SizeBytes
			}
			old.Category = files[i].Category
			files[i] = old
			continue
		}
		a.inspectCloudPKG(ctx, c, src, &files[i])
	}

	// Run existing IGDB metadata enricher on all ready cloud packages (artwork, trailers, summaries, genres).
	enricher := a.Engine().Enricher
	if enricher == nil {
		return files
	}
	var cached []scanner.Cached
	idxByKey := map[string]int{}
	missingTID := 0
	for i := range files {
		if files[i].Downloading {
			continue
		}
		if strings.TrimSpace(files[i].TitleID) == "" {
			missingTID++
		}
		var fwPtr *string
		if files[i].Firmware != "" {
			fw := files[i].Firmware
			fwPtr = &fw
		}
		var pm ps4.PkgMeta
		if files[i].PkgMeta != nil {
			pm = *files[i].PkgMeta
		}
		// ps4.Classify expects PS4 SFO category codes ("gd", "gp", "ac"), NOT "game"/"update"/"dlc".
		// Previously passing files[i].Type ("game") made ps4.Classify return "unknown", leaving
		// titles[id] == "" inside metadata.Enrich and silently skipping ALL cloud IGDB lookups.
		sfoCat := sfoCategoryForCloudType(files[i].Type)
		key := "cloud/" + files[i].RelPath
		idxByKey[key] = i
		cached = append(cached, scanner.Cached{
			Mapping:  "cloud",
			Root:     "",
			Relative: files[i].RelPath,
			Category: files[i].Category,
			Size:     files[i].SizeBytes,
			Package: ps4.Package{
				TitleID:   files[i].TitleID,
				ContentID: files[i].ContentID,
				Title:     cloudLookupTitle(files[i]),
				Version:   files[i].Version,
				Category:  sfoCat,
				Firmware:  fwPtr,
				Meta:      pm,
			},
		})
	}
	if len(cached) == 0 {
		return files
	}
	if !c.IGDB.Enabled {
		a.Engine().Log(fmt.Sprintf("Cloud IGDB enrich: reading cached metadata only (IGDB disabled; %d item(s))", len(cached)))
	}
	metaMap, warnings, err := enricher.Enrich(ctx, c, cached)
	if err != nil {
		a.Engine().Log("Cloud IGDB enrich warning: " + err.Error())
		return files
	}
	for _, w := range warnings {
		a.Engine().Log("Cloud IGDB warning: " + w)
	}
	matched := 0
	for k, m := range metaMap {
		if len(m) == 0 {
			continue
		}
		if idx, ok := idxByKey[k]; ok {
			files[idx].IGDB = m
		}
		for i := range files {
			if files[i].Downloading {
				continue
			}
			if (files[i].TitleID != "" && strings.EqualFold(k, files[i].TitleID)) || k == files[i].RelPath {
				files[i].IGDB = m
			}
		}
	}
	for i := range files {
		if !files[i].Downloading && len(files[i].IGDB) > 0 {
			matched++
		}
	}
	a.Engine().Log(fmt.Sprintf("Cloud IGDB enrich: %d/%d cloud item(s) matched (%d without TitleID, %d warning(s))", matched, len(cached), missingTID, len(warnings)))
	return files
}

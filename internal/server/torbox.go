// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"strconv"
	"strings"
	"time"
)

const torboxDefaultBaseURL = "https://api.torbox.app"

func torboxAPIBase(src config.CloudSource) string {
	b := strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
	if b != "" {
		return b
	}
	return torboxDefaultBaseURL
}

func isTorboxReadyState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "cached", "completed", "seeding", "uploading", "paused", "stalledup":
		return true
	default:
		return false
	}
}

func parseTorboxRelPath(rel string) (torrentID int, fileID int, ok bool) {
	trimmed := strings.TrimLeft(rel, "/")
	slash := strings.IndexByte(trimmed, '/')
	if slash <= 0 {
		return 0, 0, false
	}
	prefix := trimmed[:slash]
	if !strings.HasPrefix(prefix, "tb-") {
		return 0, 0, false
	}
	parts := strings.Split(strings.TrimPrefix(prefix, "tb-"), "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	tid, err1 := strconv.Atoi(parts[0])
	fid, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || tid <= 0 || fid < 0 {
		return 0, 0, false
	}
	return tid, fid, true
}

func isPublicClientIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return false
	}
	return true
}

type torboxFile struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Size      int64  `json:"size"`
}

type torboxTorrent struct {
	ID               int          `json:"id"`
	Name             string       `json:"name"`
	Cached           bool         `json:"cached"`
	DownloadFinished bool         `json:"download_finished"`
	DownloadState    string       `json:"download_state"`
	Files            []torboxFile `json:"files"`
}

type torboxListResp struct {
	Success bool            `json:"success"`
	Detail  string          `json:"detail"`
	Error   string          `json:"error"`
	Data    []torboxTorrent `json:"data"`
}

func scanTorboxSource(ctx context.Context, src config.CloudSource, ignoreRus bool) ([]CloudFileEntry, int64, error) {
	apiKey := strings.TrimSpace(src.APIKey)
	if apiKey == "" {
		return nil, 0, fmt.Errorf("TorBox API key is required")
	}
	endpoint := torboxAPIBase(src) + "/v1/api/torrents/mylist?limit=1000"
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, cloudMaxIndexBody))
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("TorBox API returned HTTP %d", resp.StatusCode)
	}
	var parsed torboxListResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, fmt.Errorf("invalid TorBox response JSON: %w", err)
	}
	if !parsed.Success {
		msg := defaultStr(parsed.Detail, parsed.Error)
		if msg == "" {
			msg = "TorBox API reported failure"
		}
		return nil, 0, fmt.Errorf("%s", msg)
	}

	cat := defaultStr(src.Category, "games")
	if !config.SafeName.MatchString(cat) {
		cat = "games"
	}
	ignoredRusKeys := map[string]bool{}
	var files []CloudFileEntry
	var total int64

	for _, tr := range parsed.Data {
		ready := tr.Cached || tr.DownloadFinished || isTorboxReadyState(tr.DownloadState)
		for _, f := range tr.Files {
			baseName := strings.TrimSpace(f.ShortName)
			if baseName == "" {
				baseName = path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
			}
			if baseName == "" || baseName == "." || baseName == "/" {
				continue
			}
			matched, _, _ := classifyCloudFilename(baseName, ignoreRus)
			if !matched {
				if ignoreRus && ps4.ShouldIgnoreFilename(baseName) {
					ignoredRusKeys[ps4.VariantMatchKey(baseName)] = true
				}
				continue
			}
			relPath := fmt.Sprintf("tb-%d-%d/%s", tr.ID, f.ID, baseName)
			ent := parseCloudPackageMeta(relPath, cat, f.Size)
			ent.Provider = "torbox"
			ent.SourceID = src.ID
			ent.SourceName = src.Name
			ent.TorrentID = tr.ID
			ent.FileID = f.ID
			if !ready {
				ent.Downloading = true
			}
			total += ent.SizeBytes
			files = append(files, ent)
			if len(files) >= cloudMaxFiles {
				break
			}
		}
		if len(files) >= cloudMaxFiles {
			break
		}
	}
	for i := range files {
		if ignoredRusKeys[ps4.VariantMatchKey(files[i].RelPath)] {
			files[i].HasRusVariant = true
		}
	}
	return files, total, nil
}

func resolveTorboxDownloadURL(ctx context.Context, src config.CloudSource, torrentID, fileID int, clientIP string) (string, error) {
	apiKey := strings.TrimSpace(src.APIKey)
	if apiKey == "" {
		return "", fmt.Errorf("TorBox API key is missing")
	}
	q := url.Values{}
	q.Set("token", apiKey)
	q.Set("torrent_id", strconv.Itoa(torrentID))
	q.Set("file_id", strconv.Itoa(fileID))
	q.Set("redirect", "false")
	if isPublicClientIP(clientIP) {
		q.Set("user_ip", strings.TrimSpace(clientIP))
	}
	endpoint := torboxAPIBase(src) + "/v1/api/torrents/requestdl?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Playarr-Server/1.0")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("TorBox requestdl returned HTTP %d", resp.StatusCode)
	}
	var res struct {
		Success bool   `json:"success"`
		Detail  string `json:"detail"`
		Error   string `json:"error"`
		Data    string `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("invalid TorBox requestdl JSON: %w", err)
	}
	if !res.Success || !strings.HasPrefix(strings.TrimSpace(res.Data), "http") {
		msg := defaultStr(res.Detail, res.Error)
		if msg == "" {
			msg = "TorBox did not return a download URL"
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(res.Data), nil
}

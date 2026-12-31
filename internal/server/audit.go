// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"ps4server/internal/ps4"
	"ps4server/internal/scanner"
	"sort"
	"strconv"
	"strings"
	"time"
)

type auditFile struct {
	TitleID   string `json:"title_id"`
	ContentID string `json:"content_id,omitempty"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Version   string `json:"version,omitempty"`
	Size      int64  `json:"size"`
	Path      string `json:"path"`
	Mapping   string `json:"mapping"`
}

type auditDuplicateGroup struct {
	Key              string      `json:"key"`
	TitleID          string      `json:"title_id"`
	Name             string      `json:"name"`
	Type             string      `json:"type"`
	Version          string      `json:"version,omitempty"`
	Count            int         `json:"count"`
	ReclaimableBytes int64       `json:"reclaimable_bytes"`
	Files            []auditFile `json:"files"`
}

type auditSuperseded struct {
	TitleID       string      `json:"title_id"`
	Name          string      `json:"name"`
	LatestVersion string      `json:"latest_version"`
	OlderUpdates  []auditFile `json:"older_updates"`
	ReclaimBytes  int64       `json:"reclaimable_bytes"`
}

type auditIntegrityIssue struct {
	TitleID string `json:"title_id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Issue   string `json:"issue"` // "missing" | "size_mismatch" | "invalid_header" | "unreadable"
}

func comparePkgVersion(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(a)), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(b)), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(strings.TrimLeft(pa[i], "0"))
			if pa[i] != "" && va == 0 && strings.Trim(pa[i], "0") != "" {
				// Non-numeric segment fallback.
				return strings.Compare(a, b)
			}
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(strings.TrimLeft(pb[i], "0"))
			if pb[i] != "" && vb == 0 && strings.Trim(pb[i], "0") != "" {
				return strings.Compare(a, b)
			}
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

func dirSizeBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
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

func checkPKGHeader(fullPath string, expectedSize int64) string {
	fi, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "missing"
		}
		return "unreadable"
	}
	if fi.Size() <= 0 {
		return "invalid_header"
	}
	if expectedSize > 0 && fi.Size() != expectedSize {
		return "size_mismatch"
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	var magic [4]byte
	n, err := f.Read(magic[:])
	if err != nil || n < 4 || !bytes.Equal(magic[:], []byte{0x7f, 'C', 'N', 'T'}) {
		return "invalid_header"
	}
	return ""
}

func (a *App) buildLibraryAudit(verifyHeaders bool) map[string]any {
	c := a.Config()
	entries := a.Engine().Snapshot()
	return buildLibraryAuditFromEntries(c.DataDir, entries, verifyHeaders)
}

func buildLibraryAuditFromEntries(dataDir string, entries []scanner.Cached, verifyHeaders bool) map[string]any {
	baseTitles := map[string]bool{}
	dupMap := map[string][]auditFile{}
	updatesByTitle := map[string][]auditFile{}
	var baseGames, updates, dlcs int
	var libBytes int64
	issues := []auditIntegrityIssue{}
	orphans := []auditFile{}

	allFiles := make([]auditFile, 0, len(entries))
	for _, e := range entries {
		typ := ps4.Classify(e.Package.Category, e.Category)
		switch typ {
		case "game":
			baseGames++
			if e.Package.TitleID != "" {
				baseTitles[strings.ToUpper(e.Package.TitleID)] = true
			}
		case "update":
			updates++
		case "dlc":
			dlcs++
		}
		libBytes += e.Size
		fullPath := e.Relative
		if e.Root != "" {
			fullPath = filepath.Join(e.Root, e.Relative)
		}
		af := auditFile{
			TitleID:   strings.ToUpper(strings.TrimSpace(e.Package.TitleID)),
			ContentID: strings.TrimSpace(e.Package.ContentID),
			Name:      strings.TrimSpace(e.Package.Title),
			Type:      typ,
			Version:   strings.TrimSpace(e.Package.Version),
			Size:      e.Size,
			Path:      fullPath,
			Mapping:   e.Mapping,
		}
		if af.Name == "" {
			af.Name = filepath.Base(e.Relative)
		}
		allFiles = append(allFiles, af)

		// Group duplicates: for DLC use content_id, for game/update use title_id + version.
		if af.TitleID != "" {
			dkey := typ + "|" + af.TitleID + "|" + af.Version
			if typ == "dlc" && af.ContentID != "" {
				dkey = "dlc|" + af.ContentID
			}
			dupMap[dkey] = append(dupMap[dkey], af)
		}
		if typ == "update" && af.TitleID != "" {
			updatesByTitle[af.TitleID] = append(updatesByTitle[af.TitleID], af)
		}
		if verifyHeaders {
			if iss := checkPKGHeader(fullPath, e.Size); iss != "" {
				issues = append(issues, auditIntegrityIssue{
					TitleID: af.TitleID, Name: af.Name, Path: fullPath, Size: e.Size, Issue: iss,
				})
			}
		}
	}

	// Build duplicate groups
	var reclaimDup int64
	duplicates := []auditDuplicateGroup{}
	for k, files := range dupMap {
		if len(files) < 2 {
			continue
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Size > files[j].Size })
		var extra int64
		for i := 1; i < len(files); i++ {
			extra += files[i].Size
		}
		reclaimDup += extra
		duplicates = append(duplicates, auditDuplicateGroup{
			Key:              k,
			TitleID:          files[0].TitleID,
			Name:             files[0].Name,
			Type:             files[0].Type,
			Version:          files[0].Version,
			Count:            len(files),
			ReclaimableBytes: extra,
			Files:            files,
		})
	}
	sort.Slice(duplicates, func(i, j int) bool { return duplicates[i].ReclaimableBytes > duplicates[j].ReclaimableBytes })

	// Build superseded updates (keep highest version per title_id)
	var reclaimUpd int64
	superseded := []auditSuperseded{}
	for tid, list := range updatesByTitle {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool { return comparePkgVersion(list[i].Version, list[j].Version) > 0 })
		latest := list[0].Version
		var older []auditFile
		var extra int64
		for i := 1; i < len(list); i++ {
			if list[i].Version == latest {
				continue // Same version already tracked under duplicates.
			}
			older = append(older, list[i])
			extra += list[i].Size
		}
		if len(older) > 0 {
			reclaimUpd += extra
			superseded = append(superseded, auditSuperseded{
				TitleID:       tid,
				Name:          list[0].Name,
				LatestVersion: latest,
				OlderUpdates:  older,
				ReclaimBytes:  extra,
			})
		}
	}
	sort.Slice(superseded, func(i, j int) bool { return superseded[i].ReclaimBytes > superseded[j].ReclaimBytes })

	// Orphans: updates or DLCs with no matching base game in the library.
	for _, af := range allFiles {
		if (af.Type == "update" || af.Type == "dlc") && af.TitleID != "" && !baseTitles[af.TitleID] {
			orphans = append(orphans, af)
		}
	}
	sort.Slice(orphans, func(i, j int) bool {
		if orphans[i].TitleID != orphans[j].TitleID {
			return orphans[i].TitleID < orphans[j].TitleID
		}
		return orphans[i].Type < orphans[j].Type
	})

	mediaDir := "/media-streams"
	if fi, err := os.Stat(mediaDir); err != nil || !fi.IsDir() {
		mediaDir = filepath.Join(dataDir, "media-streams")
	}

	return map[string]any{
		"summary": map[string]any{
			"total_packages":     len(entries),
			"base_games":         baseGames,
			"updates":            updates,
			"dlcs":               dlcs,
			"duplicate_groups":   len(duplicates),
			"superseded_updates": len(superseded),
			"orphan_count":       len(orphans),
			"corrupt_count":      len(issues),
			"reclaimable_bytes":  reclaimDup + reclaimUpd,
			"verified_headers":   verifyHeaders,
			"generated_at":       time.Now().UTC().Format(time.RFC3339),
		},
		"disk_usage": map[string]int64{
			"library_bytes":       libBytes,
			"saves_bytes":         dirSizeBytes(filepath.Join(dataDir, "saves")),
			"client_pkg_bytes":    dirSizeBytes(filepath.Join(dataDir, "client-release")),
			"media_streams_bytes": dirSizeBytes(mediaDir),
		},
		"duplicates":         duplicates,
		"superseded_updates": superseded,
		"orphans":            orphans,
		"integrity_issues":   issues,
	}
}

func (a *App) auditAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		fail(w, 405, "GET required")
		return
	}
	verify := r.URL.Query().Get("verify") == "1" || r.URL.Query().Get("verify") == "true"
	jsonOut(w, 200, a.buildLibraryAudit(verify))
}

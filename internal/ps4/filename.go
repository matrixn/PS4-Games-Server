// SPDX-License-Identifier: GPL-2.0-only
package ps4

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// FileMeta holds structured metadata parsed from a PKG's relative path and filename.
type FileMeta struct {
	FileName       string   `json:"file_name"`
	RelativePath   string   `json:"relative_path"`
	Mapping        string   `json:"mapping,omitempty"`
	Kind           string   `json:"kind,omitempty"`
	Label          string   `json:"label,omitempty"`
	ParsedVersion  string   `json:"parsed_version,omitempty"`
	AppVersion     string   `json:"app_version,omitempty"`
	BaseVersion    string   `json:"base_version,omitempty"`
	FirmwareTarget string   `json:"firmware_target,omitempty"`
	Backport       bool     `json:"backport,omitempty"`
	Fix            bool     `json:"fix,omitempty"`
	FXD            bool     `json:"fxd,omitempty"`
	Repack         bool     `json:"repack,omitempty"`
	PreOrder       bool     `json:"preorder,omitempty"`
	Languages      []string `json:"languages,omitempty"`
	ContentScope   string   `json:"content_scope,omitempty"`
	ReleaseGroup   string   `json:"release_group,omitempty"`
	Tags           []string `json:"tags,omitempty"`
}

var (
	reAppBaseVer    = regexp.MustCompile(`(?i)-A(\d{4})-V(\d{4})`)
	reBackportFW    = regexp.MustCompile(`(?i)backport[^0-9]*(\d+)[._-](\d{2})`)
	reFWRange       = regexp.MustCompile(`(?:^|[\s._-])(\d{1,2}\.\d{2})\s*-\s*(\d{1,2}\.\d{2})(?:$|[\s._-])`)
	reTrailingFW    = regexp.MustCompile(`(?i)-A\d{4}-V\d{4}[\s._-]+(\d{1,2}\.\d{2})(?:$|[\s._-])`)
	reParenTIDVer   = regexp.MustCompile(`(?i)\([A-Z]{4}\d{5}\)\s*-\s*(\d+\.\d{2})\s+(.+)$`)
	reParenTIDLabel = regexp.MustCompile(`(?i)\([A-Z]{4}\d{5}\)\s+(.+)$`)
	reVerDot        = regexp.MustCompile(`(?i)(?:^|[\s._-])v(\d+)\.(\d{2})(?:$|[\s._-])`)
	reVerCompact    = regexp.MustCompile(`(?i)(?:^|[\s._-])v(\d)(\d{2})(?:$|[\s._-])`)
	reByGroup       = regexp.MustCompile(`(?i)\bby\s+([A-Za-z0-9_.-]+)`)
	reBracketLang   = regexp.MustCompile(`\[([A-Za-z]{2,3})(?:[_\s-]\d+)?\]`)
	reTokenTID      = regexp.MustCompile(`(?i)(?:^|[\s._-])([A-Z]{4}\d{5})(?:$|[\s._-])`)
	reKnownGroup    = regexp.MustCompile(`(?i)(?:^|[\s._-])(CyB1K|DUPLEX|Opoisso893|Fugazi|UNLiMiTED|MorpheusGames)(?:$|[\s._-])`)
	reLangToken     = regexp.MustCompile(`(?i)(?:^|[\s._-])(rus|eng|fre|fr|ger|de|spa|es|ita|it|por|pt|pol|pl|jpn|ukr|rom)(?:$|[\s._-])`)
	reRusOnlyTag    = regexp.MustCompile(`(?i)\[rus\]`)
	reBracketAnyTag = regexp.MustCompile(`\[[^\]]*\]`)
	reMultiSpace    = regexp.MustCompile(`\s+`)
)

func fmt4Ver(s string) string {
	if len(s) != 4 {
		return s
	}
	return s[:2] + "." + s[2:]
}

func normLang(tok string) string {
	switch strings.ToLower(tok) {
	case "rus":
		return "RUS"
	case "eng":
		return "ENG"
	case "fr", "fre":
		return "FR"
	case "de", "ger":
		return "DE"
	case "es", "spa":
		return "ES"
	case "it", "ita":
		return "IT"
	case "pt", "por":
		return "PT"
	case "pl", "pol":
		return "PL"
	case "jpn":
		return "JPN"
	case "ukr":
		return "UKR"
	case "rom":
		return "RO"
	default:
		return strings.ToUpper(tok)
	}
}

func isValidFW(s string) bool {
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && f >= 3.0 && f <= 15.0
}

func cleanDescriptor(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	s = strings.TrimSpace(reMultiSpace.ReplaceAllString(s, " "))
	return s
}

func appendUnique(list []string, val string) []string {
	val = strings.TrimSpace(val)
	if val == "" {
		return list
	}
	for _, existing := range list {
		if strings.EqualFold(existing, val) {
			return list
		}
	}
	return append(list, val)
}

// ParseFilename extracts structured metadata from a package's relative path and filename.
// mapping is optional (e.g. "games"). pkgType is "game", "update", "dlc", or "unknown".
// ShouldIgnoreFilename returns true for Russian-only bracketed releases (e.g. [RUS], [Rus])
// while preserving multi-language releases like [MULTI+RUS], [Eng], or [MULTI].
func ShouldIgnoreFilename(name string) bool {
	return reRusOnlyTag.MatchString(name)
}

// VariantMatchKey strips bracketed language tags and extensions so Game_[Eng].pkg and Game_[Rus].pkg
// map to the same normalized key for cross-referencing ignored Russian variants.
func VariantMatchKey(p string) string {
	base := strings.ToLower(path.Base(strings.ReplaceAll(p, "\\", "/")))
	base = strings.TrimSuffix(base, ".part")
	base = strings.TrimSuffix(base, ".!qb")
	base = strings.TrimSuffix(base, ".pkg")
	base = reBracketAnyTag.ReplaceAllString(base, "")
	base = strings.Trim(base, " _-.")
	return reMultiSpace.ReplaceAllString(base, " ")
}

func ParseFilename(mapping, relative, pkgType string) FileMeta {
	rel := strings.ReplaceAll(relative, "\\", "/")
	rel = strings.TrimPrefix(rel, "/")
	base := path.Base(rel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	dir := path.Dir(rel)
	if dir == "." {
		dir = ""
	}
	combinedLow := strings.ToLower(rel)
	stemLow := strings.ToLower(stem)

	m := FileMeta{
		FileName:     base,
		RelativePath: rel,
		Mapping:      mapping,
	}

	// Standard Sony content ID suffix: -A0101-V0100
	if sub := reAppBaseVer.FindStringSubmatch(stem); len(sub) == 3 {
		m.AppVersion = fmt4Ver(sub[1])
		m.BaseVersion = fmt4Ver(sub[2])
		if m.ParsedVersion == "" && pkgType == "update" {
			m.ParsedVersion = m.AppVersion
		}
	}

	// Parenthesized Title ID patterns common in repacks & localized patches:
	// "Name (CUSA01815) - 1.01 Rus_Txt_Voice"
	// "Name (CUSA25000) Celebration Hats for Rot"
	var tail string
	if sub := reParenTIDVer.FindStringSubmatch(stem); len(sub) == 3 {
		if m.ParsedVersion == "" {
			m.ParsedVersion = sub[1]
		}
		tail = strings.TrimSpace(sub[2])
	} else if sub := reParenTIDLabel.FindStringSubmatch(stem); len(sub) == 2 {
		tail = strings.TrimSpace(sub[1])
	}

	// Version extraction fallbacks (e.g. v5.01, v132)
	if m.ParsedVersion == "" {
		if sub := reVerDot.FindStringSubmatch(stem); len(sub) == 3 {
			m.ParsedVersion = sub[1] + "." + sub[2]
		} else if sub := reVerCompact.FindStringSubmatch(stem); len(sub) == 3 {
			m.ParsedVersion = sub[1] + "." + sub[2]
		}
	}

	// Backport & firmware target
	if strings.Contains(combinedLow, "backport") {
		m.Backport = true
	}
	if sub := reBackportFW.FindStringSubmatch(combinedLow); len(sub) == 3 {
		cand := sub[1] + "." + sub[2]
		if isValidFW(cand) {
			m.FirmwareTarget = cand
			m.Backport = true
		}
	}
	if m.FirmwareTarget == "" {
		if sub := reFWRange.FindStringSubmatch(stem); len(sub) == 3 && isValidFW(sub[1]) && isValidFW(sub[2]) {
			m.FirmwareTarget = sub[1] + "-" + sub[2]
		} else if sub := reTrailingFW.FindStringSubmatch(stem); len(sub) == 2 && isValidFW(sub[1]) {
			m.FirmwareTarget = sub[1]
			// A lower trailing FW target like "5.05" on a release update indicates a backport.
			if f, err := strconv.ParseFloat(sub[1], 64); err == nil && f <= 9.0 {
				m.Backport = true
			}
		}
	}

	// Flags
	if strings.Contains(stemLow, "fix game info") {
		m.Fix = true
		m.Kind = "Fix Game Info"
	} else if strings.Contains(combinedLow, "update.fix") || strings.Contains(stemLow, " fix ") || strings.HasSuffix(stemLow, " fix") || strings.HasSuffix(stemLow, "-fix") || strings.HasSuffix(stemLow, "_fix") {
		m.Fix = true
	}
	if strings.Contains(stemLow, "_fxd") || strings.Contains(stemLow, ".fxd") || strings.Contains(stemLow, "-fxd") || strings.HasSuffix(stemLow, " fxd") {
		m.FXD = true
	}
	if strings.Contains(stemLow, "repack") {
		m.Repack = true
	}
	if strings.Contains(stemLow, "preorder") || strings.Contains(stemLow, "pre-order") {
		m.PreOrder = true
	}

	// Languages & scope (Text / Voice)
	for _, sub := range reBracketLang.FindAllStringSubmatch(stem, -1) {
		m.Languages = appendUnique(m.Languages, normLang(sub[1]))
	}
	for _, sub := range reLangToken.FindAllStringSubmatch(stem, -1) {
		m.Languages = appendUnique(m.Languages, normLang(sub[1]))
	}
	hasTxt := strings.Contains(stemLow, "txt") || strings.Contains(stemLow, "sub")
	hasVoice := strings.Contains(stemLow, "voice") || strings.Contains(stemLow, "audio") || strings.Contains(stemLow, "dub")
	if hasTxt && hasVoice {
		m.ContentScope = "Text + Voice"
	} else if hasVoice {
		m.ContentScope = "Voice"
	} else if hasTxt {
		m.ContentScope = "Text"
	}

	// Release group from filename or parent folder ("by MorpheusGames", "CyB1K", "DUPLEX")
	if sub := reKnownGroup.FindStringSubmatch(stem); len(sub) == 2 {
		m.ReleaseGroup = sub[1]
	} else if sub := reByGroup.FindStringSubmatch(dir); len(sub) == 2 {
		m.ReleaseGroup = sub[1]
	}

	// Kind & human-friendly label
	if m.Kind == "" {
		switch {
		case pkgType == "dlc" && m.PreOrder:
			m.Kind = "Pre-Order DLC"
		case pkgType == "dlc":
			m.Kind = "DLC"
		case m.Backport:
			m.Kind = "Backport"
		case len(m.Languages) > 0 && (hasTxt || hasVoice || strings.Contains(strings.ToLower(tail), "rus")):
			m.Kind = "Language Pack"
		case strings.Contains(stemLow, "patch"):
			m.Kind = "Patch"
		case m.Fix:
			m.Kind = "Fix"
		case m.Repack:
			m.Kind = "Repack"
		case pkgType == "update":
			m.Kind = "Update"
		}
	}

	// Clean descriptive label (especially useful for DLC and Russian/Fix updates)
	if tail != "" {
		m.Label = cleanDescriptor(tail)
	} else if pkgType == "dlc" {
		if loc := reTokenTID.FindStringIndex(stem); loc != nil && loc[1] < len(stem) {
			after := stem[loc[1]:]
			// Strip leading index/DLC markers like "_02_DLC_"
			cleaned := cleanDescriptor(after)
			for _, prefix := range []string{"00 ", "01 ", "02 ", "03 ", "04 ", "05 "} {
				cleaned = strings.TrimPrefix(cleaned, prefix)
			}
			for _, suffix := range []string{" FXD", " DLC", " PS4"} {
				cleaned = strings.TrimSuffix(cleaned, suffix)
			}
			cleaned = strings.TrimPrefix(cleaned, "DLC ")
			if cleaned != "" && !strings.HasPrefix(strings.ToUpper(cleaned), "00 ") && len(cleaned) > 2 {
				m.Label = strings.TrimSpace(cleaned)
			}
		}
	}

	// Build concise badge tags for UI display
	if m.Kind != "" && m.Kind != "DLC" && m.Kind != "Update" {
		m.Tags = appendUnique(m.Tags, m.Kind)
	}
	if m.Backport {
		m.Tags = appendUnique(m.Tags, "Backport")
	}
	if m.FirmwareTarget != "" {
		m.Tags = appendUnique(m.Tags, "FW "+m.FirmwareTarget)
	}
	if m.Fix && m.Kind != "Fix Game Info" && m.Kind != "Fix" {
		m.Tags = appendUnique(m.Tags, "Fix")
	}
	for _, lang := range m.Languages {
		m.Tags = appendUnique(m.Tags, lang)
	}
	if m.ContentScope != "" {
		m.Tags = appendUnique(m.Tags, m.ContentScope)
	}
	if m.FXD {
		m.Tags = appendUnique(m.Tags, "FXD")
	}
	if m.PreOrder && m.Kind != "Pre-Order DLC" {
		m.Tags = appendUnique(m.Tags, "Pre-Order")
	}
	if m.Repack && m.Kind != "Repack" {
		m.Tags = appendUnique(m.Tags, "Repack")
	}
	if m.AppVersion != "" && m.BaseVersion != "" && pkgType != "game" {
		m.Tags = appendUnique(m.Tags, "A"+strings.ReplaceAll(m.AppVersion, ".", "")+"→V"+strings.ReplaceAll(m.BaseVersion, ".", ""))
	}
	if m.ReleaseGroup != "" {
		m.Tags = appendUnique(m.Tags, m.ReleaseGroup)
	}
	return m
}

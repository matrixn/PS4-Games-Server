// SPDX-License-Identifier: GPL-2.0-only
// Package ps4 reads bounded plaintext CNT/SFO metadata without decryption.
package ps4

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"ps4server/internal/storage"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ChangelogEntry represents a parsed update note from changeinfo/changeinfo*.xml.
type ChangelogEntry struct {
	Version string `json:"version"`
	Lang    string `json:"lang,omitempty"`
	Text    string `json:"text"`
}

// PkgMeta exposes extended plaintext CNT/SFO metadata extracted from a PKG.
type PkgMeta struct {
	Languages       []string          `json:"languages,omitempty"`
	LocalizedTitles map[string]string `json:"localized_titles,omitempty"`
	BuildDate       string            `json:"build_date,omitempty"`
	SDKVersion      string            `json:"sdk_version,omitempty"`
	ParentalLevel   uint32            `json:"parental_level,omitempty"`
	AppType         uint32            `json:"app_type,omitempty"`
	Attribute       uint32            `json:"attribute,omitempty"`
	PubToolInfo     string            `json:"pubtool_info,omitempty"`
	EntryNames      []string          `json:"entry_names,omitempty"`
	HasPic0         bool              `json:"has_pic0,omitempty"`
	HasPic1         bool              `json:"has_pic1,omitempty"`
	Changelog       []ChangelogEntry  `json:"changelog,omitempty"`
}

func (m PkgMeta) Empty() bool {
	return len(m.Languages) == 0 && len(m.LocalizedTitles) == 0 && m.BuildDate == "" &&
		m.SDKVersion == "" && m.ParentalLevel == 0 && m.AppType == 0 && m.Attribute == 0 &&
		m.PubToolInfo == "" && len(m.EntryNames) == 0 && !m.HasPic0 && !m.HasPic1 && len(m.Changelog) == 0
}

type Entry struct {
	Offset    int64 `json:"offset"`
	Size      int64 `json:"size"`
	Encrypted bool  `json:"encrypted"`
}
type Package struct {
	TitleID          string   `json:"title_id"`
	ContentID        string   `json:"content_id"`
	Title            string   `json:"title"`
	Version          string   `json:"version"`
	Category         string   `json:"category"`
	Firmware         *string  `json:"firmware"`
	Icon             Entry    `json:"icon"`
	Warnings         []string `json:"warnings,omitempty"`
	EncryptedEntries int      `json:"encrypted_entries,omitempty"`
	Meta             PkgMeta  `json:"meta,omitempty"`
}

func cstr(b []byte) string         { return strings.TrimSpace(string(bytes.SplitN(b, []byte{0}, 2)[0])) }
func bounds(o, n, size int64) bool { return o >= 0 && n >= 0 && o <= size && n <= size-o }
func read(r io.ReaderAt, o, n, size, limit int64) ([]byte, error) {
	if !bounds(o, n, size) || n > limit {
		return nil, errors.New("entry outside package or exceeds limit")
	}
	b := make([]byte, int(n))
	_, e := r.ReadAt(b, o)
	return b, e
}
func ParseSFO(b []byte) (map[string]any, error) {
	if len(b) < 20 || !bytes.Equal(b[:4], []byte{0, 0x50, 0x53, 0x46}) {
		return nil, errors.New("invalid SFO magic")
	}
	le := binary.LittleEndian
	k, d, n := int64(le.Uint32(b[8:])), int64(le.Uint32(b[12:])), int64(le.Uint32(b[16:]))
	size := int64(len(b))
	if n > 4096 || 20+n*16 > size || k < 20+n*16 || d < k || d > size {
		return nil, errors.New("invalid SFO table")
	}
	v := map[string]any{}
	for i := int64(0); i < n; i++ {
		p := 20 + i*16
		ko := k + int64(le.Uint16(b[p:]))
		format := le.Uint16(b[p+2:])
		sz := int64(le.Uint32(b[p+4:]))
		off := d + int64(le.Uint32(b[p+12:]))
		if ko >= d || !bounds(off, sz, size) {
			return nil, errors.New("SFO value outside table")
		}
		key := cstr(b[ko:d])
		switch format {
		case 0x0204, 0x0402:
			v[key] = cstr(b[off : off+sz])
		case 0x0404:
			if sz < 4 {
				return nil, errors.New("short SFO integer")
			}
			v[key] = le.Uint32(b[off:])
		}
	}
	return v, nil
}
func Firmware(v any) *string {
	n, ok := v.(uint32)
	if !ok || n == 0 {
		return nil
	}
	s := fmt.Sprintf("%08X", n)
	if strings.IndexAny(s[:4], "ABCDEF") >= 0 {
		return nil
	}
	major, _ := strconv.Atoi(s[:2])
	s = fmt.Sprintf("%d.%s", major, s[2:4])
	return &s
}

var (
	titleID           = regexp.MustCompile(`(?i)-(CUSA[0-9]{5})`)
	reTitleLang       = regexp.MustCompile(`^TITLE_(\d{2})$`)
	reChangeInfoBlock = regexp.MustCompile(`(?is)<changes[^>]*app_ver\s*=\s*"([^"]+)"[^>]*>(.*?)</changes>`)
	reChangeInfoLang  = regexp.MustCompile(`(?i)changeinfo_(\d{2})\.xml$`)
	reXMLTag          = regexp.MustCompile(`<[^>]+>`)
)

// ps4LangCodes maps Sony TITLE_XX / changeinfo_XX.xml indices to readable codes.
var ps4LangCodes = map[string]string{
	"00": "JPN", "01": "EN-US", "02": "FRA", "03": "SPA", "04": "DEU",
	"05": "ITA", "06": "NLD", "07": "POR", "08": "RUS", "09": "KOR",
	"10": "CHI-TC", "11": "CHI-SC", "12": "FIN", "13": "SWE", "14": "DAN",
	"15": "NOR", "16": "POL", "17": "POR-BR", "18": "EN-UK", "19": "TUR",
	"20": "SPA-LATAM", "21": "ARA", "22": "FRA-CA", "23": "CSY", "24": "HUN",
	"25": "GRE", "26": "ROM", "27": "THA", "28": "VIE", "29": "IND", "30": "UKR",
}

func parsePubToolInfo(raw string) (buildDate, sdkVer string) {
	for _, part := range strings.Split(raw, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, v := strings.ToLower(strings.TrimSpace(kv[0])), strings.TrimSpace(kv[1])
		switch k {
		case "c_date":
			if len(v) == 8 {
				buildDate = v[:4] + "-" + v[4:6] + "-" + v[6:8]
			}
		case "sdk_ver":
			if len(v) >= 4 {
				major, err := strconv.Atoi(v[:2])
				if err == nil {
					sdkVer = fmt.Sprintf("%d.%s", major, v[2:4])
				}
			}
		}
	}
	return buildDate, sdkVer
}

func parseChangeInfoXML(data []byte, lang string) []ChangelogEntry {
	matches := reChangeInfoBlock.FindAllSubmatch(data, 64)
	out := make([]ChangelogEntry, 0, len(matches))
	for _, m := range matches {
		ver := strings.TrimSpace(string(m[1]))
		body := string(m[2])
		body = strings.ReplaceAll(body, "<![CDATA[", "")
		body = strings.ReplaceAll(body, "]]>", "")
		txt := reXMLTag.ReplaceAllString(body, "")
		txt = strings.TrimSpace(html.UnescapeString(txt))
		if ver == "" && txt == "" {
			continue
		}
		out = append(out, ChangelogEntry{Version: ver, Lang: lang, Text: txt})
	}
	return out
}

func Inspect(path string) (Package, error) {
	f, e := os.Open(path)
	if e != nil {
		return Package{}, e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return Package{}, e
	}
	return Parse(f, s.Size())
}
func Parse(r io.ReaderAt, size int64) (Package, error) {
	p := Package{Version: "0.00"}
	h, e := read(r, 0, 0xa0, size, 0xa0)
	if e != nil {
		return p, e
	}
	be := binary.BigEndian
	if be.Uint32(h) != 0x7f434e54 {
		return p, errors.New("not a PS4 CNT package")
	}
	n := int64(be.Uint32(h[0x10:]))
	dup := int64(be.Uint16(h[0x16:]))
	off := int64(be.Uint32(h[0x18:]))
	if n < 1 || n > 10000 || dup != 0 && dup != n || off < 0xa0 {
		return p, errors.New("invalid CNT table")
	}
	table, e := read(r, off, n*32, size, 320000)
	if e != nil {
		return p, e
	}
	entries := map[uint32]Entry{}
	nameOffsets := map[uint32]uint32{}
	additionalEncrypted := 0
	for i := int64(0); i < n; i++ {
		b := table[i*32:]
		id := be.Uint32(b)
		nameOff := be.Uint32(b[4:])
		v := Entry{int64(be.Uint32(b[16:])), int64(be.Uint32(b[20:])), be.Uint32(b[8:])&0x80000000 != 0}
		if _, ok := entries[id]; ok {
			return p, errors.New("duplicate CNT entry")
		}
		if !bounds(v.Offset, v.Size, size) {
			return p, errors.New("entry outside package")
		}
		entries[id] = v
		nameOffsets[id] = nameOff
		if v.Encrypted {
			p.EncryptedEntries++
			if id != 0x1000 && id != 0x1200 {
				additionalEncrypted++
			}
		}
	}
	if additionalEncrypted > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d additional encrypted CNT entries", additionalEncrypted))
	}
	p.ContentID = cstr(h[0x40:0x64])
	p.Icon = entries[0x1200]
	sfo := map[string]any{}
	if v, ok := entries[0x1000]; ok {
		if v.Encrypted {
			p.Warnings = append(p.Warnings, "param.sfo encrypted")
		} else {
			b, err := read(r, v.Offset, v.Size, size, 64<<20)
			if err == nil {
				sfo, err = ParseSFO(b)
			}
			if err != nil {
				p.Warnings = append(p.Warnings, "invalid param.sfo")
				sfo = map[string]any{}
			}
		}
	}
	str := func(k string) string { v, _ := sfo[k].(string); return v }
	if v := str("CONTENT_ID"); v != "" {
		p.ContentID = v
	}
	p.TitleID = str("TITLE_ID")
	if p.TitleID == "" {
		m := titleID.FindStringSubmatch(p.ContentID)
		if len(m) > 1 {
			p.TitleID = strings.ToUpper(m[1])
		}
	}
	p.Title = str("TITLE")
	p.Category = str("CATEGORY")
	for _, key := range []string{"VERSION", "APP_VER"} {
		v := str(key)
		a, _ := strconv.ParseFloat(v, 64)
		b, _ := strconv.ParseFloat(p.Version, 64)
		if a >= b && v != "" {
			p.Version = v
		}
	}
	p.Firmware = Firmware(sfo["SYSTEM_VER"])
	if p.Firmware == nil {
		p.Firmware = Firmware(sfo["SYSTEM_ROOT_VER"])
	}
	// Extended plaintext SFO metadata: localized titles, languages, build date, SDK, parental rating, flags.
	var langKeys []string
	for k, val := range sfo {
		if m := reTitleLang.FindStringSubmatch(k); len(m) == 2 {
			if title, ok := val.(string); ok && strings.TrimSpace(title) != "" {
				langKeys = append(langKeys, m[1])
				if p.Meta.LocalizedTitles == nil {
					p.Meta.LocalizedTitles = map[string]string{}
				}
				code := ps4LangCodes[m[1]]
				if code == "" {
					code = "LANG-" + m[1]
				}
				p.Meta.LocalizedTitles[code] = strings.TrimSpace(title)
			}
		}
	}
	sort.Strings(langKeys)
	for _, lk := range langKeys {
		code := ps4LangCodes[lk]
		if code == "" {
			code = "LANG-" + lk
		}
		p.Meta.Languages = append(p.Meta.Languages, code)
	}
	if pt := str("PUBTOOLINFO"); pt != "" {
		p.Meta.PubToolInfo = pt
		p.Meta.BuildDate, p.Meta.SDKVersion = parsePubToolInfo(pt)
	}
	if v, ok := sfo["PARENTAL_LEVEL"].(uint32); ok {
		p.Meta.ParentalLevel = v
	}
	if v, ok := sfo["APP_TYPE"].(uint32); ok {
		p.Meta.AppType = v
	}
	if v, ok := sfo["ATTRIBUTE"].(uint32); ok {
		p.Meta.Attribute = v
	}
	// Plaintext entry_names table (0x0200): discover pic0/pic1 and changeinfo*.xml safely.
	if namesEnt, ok := entries[0x0200]; ok && !namesEnt.Encrypted && namesEnt.Size > 0 && namesEnt.Size <= 1<<20 {
		if namesBuf, err := read(r, namesEnt.Offset, namesEnt.Size, size, 1<<20); err == nil {
			var xmlParsed int
			for id, ent := range entries {
				no := int(nameOffsets[id])
				if no <= 0 || no >= len(namesBuf) {
					continue
				}
				name := cstr(namesBuf[no:])
				if name == "" {
					continue
				}
				low := strings.ToLower(name)
				p.Meta.EntryNames = append(p.Meta.EntryNames, name)
				if low == "pic0.png" && !ent.Encrypted && ent.Size > 0 {
					p.Meta.HasPic0 = true
				}
				if low == "pic1.png" && !ent.Encrypted && ent.Size > 0 {
					p.Meta.HasPic1 = true
				}
				if strings.HasSuffix(low, ".xml") && strings.Contains(low, "changeinfo") && !ent.Encrypted && ent.Size > 0 && ent.Size <= 256<<10 && xmlParsed < 6 {
					xmlParsed++
					lang := "default"
					if lm := reChangeInfoLang.FindStringSubmatch(low); len(lm) == 2 {
						if code := ps4LangCodes[lm[1]]; code != "" {
							lang = code
						}
					}
					if xb, xerr := read(r, ent.Offset, ent.Size, size, 256<<10); xerr == nil {
						p.Meta.Changelog = append(p.Meta.Changelog, parseChangeInfoXML(xb, lang)...)
					}
				}
			}
			sort.Strings(p.Meta.EntryNames)
		}
	}
	if p.Icon.Encrypted {
		p.Warnings = append(p.Warnings, "icon0.png encrypted")
	}
	return p, nil
}
func Classify(category, folder string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "gd", "gda", "gdo":
		return "game"
	case "gp", "gdp":
		return "update"
	case "ac":
		return "dlc"
	case "":
		switch strings.ToLower(folder) {
		case "game", "games":
			return "game"
		case "updates", "update", "patch", "patches":
			return "update"
		case "dlc", "addons", "add-on", "add-ons", "addon":
			return "dlc"
		}
	}
	return "unknown"
}
func Region(cid string) string {
	for prefix, region := range map[string]string{"UP": "USA", "EP": "EUR", "JP": "JAP"} {
		if strings.HasPrefix(cid, prefix) {
			return region
		}
	}
	return "UNK"
}
func ValidImage(b []byte) bool {
	if len(b) > 32<<20 {
		return false
	}
	c, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || c.Width <= 0 || c.Height <= 0 || c.Width > 16384 || c.Height > 16384 || int64(c.Width)*int64(c.Height) > 16<<20 {
		return false
	}
	_, _, e = image.Decode(bytes.NewReader(b))
	return e == nil
}
func ValidImageFile(path string) bool {
	s, e := os.Stat(path)
	if e != nil || s.Size() > 32<<20 {
		return false
	}
	b, e := os.ReadFile(path)
	return e == nil && ValidImage(b)
}
func ExtractIcon(pkg string, entry Entry, dest string) (string, error) {
	if ValidImageFile(dest) {
		return "existing", nil
	}
	if entry.Encrypted {
		return "encrypted", nil
	}
	if entry.Size == 0 {
		return "missing", nil
	}
	f, e := os.Open(pkg)
	if e != nil {
		return "failed", e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return "failed", e
	}
	b, e := read(f, entry.Offset, entry.Size, s.Size(), 32<<20)
	if e != nil {
		return "invalid", e
	}
	if !ValidImage(b) {
		return "invalid", nil
	}
	return "extracted", storage.Write(dest, b, 0600)
}

// SPDX-License-Identifier: GPL-2.0-only
package config

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"ps4server/internal/storage"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Mapping struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Enabled  bool   `json:"enabled"`
}
type Admin struct {
	Username string `json:"username"`
	Email    string `json:"email,omitempty"`
	Password string `json:"password,omitempty"`
	Hash     string `json:"password_hash,omitempty"`
}
type Scan struct {
	Startup         bool `json:"startup"`
	IntervalMinutes int  `json:"interval_minutes"`
	IgnoreRusOnly   bool `json:"ignore_rus_only,omitempty"`
}
type IGDB struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Enabled      bool   `json:"enabled"`
	PositiveDays int    `json:"positive_days"`
	NegativeDays int    `json:"negative_days"`
	IntervalMS   int    `json:"interval_ms"`
}
type UsersConfig struct {
	Enabled               bool   `json:"enabled"`
	AllowRegistration     bool   `json:"allow_registration"`
	SessionTimeoutMinutes int    `json:"session_timeout_minutes,omitempty"`
	GoogleClientID        string `json:"google_client_id,omitempty"`
	GoogleClientSecret    string `json:"google_client_secret,omitempty"`
	GoogleRedirectURL     string `json:"google_redirect_url,omitempty"`
}
type CloudSource struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Provider       string `json:"provider"` // "feral" | "torbox" | "http_index"
	Enabled        bool   `json:"enabled"`
	BaseURL        string `json:"base_url,omitempty"`
	IndexURL       string `json:"index_url,omitempty"`
	Category       string `json:"category,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	Token          string `json:"token,omitempty"`
	APIKey         string `json:"api_key,omitempty"`
	ProxyDownloads bool   `json:"proxy_downloads,omitempty"`
}
type CloudConfig struct {
	Enabled        bool          `json:"enabled"`
	Provider       string        `json:"provider,omitempty"`        // legacy single source ("feral" | "http_index")
	BaseURL        string        `json:"base_url,omitempty"`        // legacy single source URL
	IndexURL       string        `json:"index_url,omitempty"`       // legacy optional JSON index URL
	Category       string        `json:"category,omitempty"`        // legacy feed category name (default: "games")
	Username       string        `json:"username,omitempty"`        // legacy optional Basic Auth username
	Password       string        `json:"password,omitempty"`        // legacy optional Basic Auth password (redacted)
	Token          string        `json:"token,omitempty"`           // legacy optional ?token=... secret (redacted)
	StorageMode    string        `json:"storage_mode,omitempty"`    // "both" (default) | "internal" | "cloud"
	ProxyDownloads bool          `json:"proxy_downloads,omitempty"` // legacy false = HTTP 302 direct from cloud
	Sources        []CloudSource `json:"sources,omitempty"`
}
type Config struct {
	Version        int         `json:"version"`
	Configured     bool        `json:"configured"`
	Listen         string      `json:"listen"`
	DownloadListen string      `json:"download_listen"`
	PublicURL      string      `json:"public_url"`
	DownloadURL    string      `json:"download_url"`
	DataDir        string      `json:"data_dir"`
	Background     string      `json:"background"`
	Mappings       []Mapping   `json:"mappings"`
	Scan           Scan        `json:"scan"`
	Admin          Admin       `json:"admin"`
	IGDB           IGDB        `json:"igdb"`
	Users          UsersConfig `json:"users"`
	Cloud          CloudConfig `json:"cloud"`
}

func Defaults() Config {
	return Config{Version: 1, Listen: ":8080", DataDir: "data", Mappings: []Mapping{}, Scan: Scan{Startup: true}, IGDB: IGDB{PositiveDays: 30, NegativeDays: 7, IntervalMS: 300}}
}

var SafeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

// Nonempty network settings override JSON. Other settings seed missing keys only.
var Env = map[string]string{
	"PS4_LISTEN": "listen", "PS4_DOWNLOAD_LISTEN": "download_listen", "PS4_PUBLIC_URL": "public_url", "PS4_DOWNLOAD_URL": "download_url", "PS4_DATA_DIR": "data_dir", "PS4_BACKGROUND": "background", "PS4_MAPPINGS": "mappings", "PS4_SCAN_STARTUP": "scan.startup", "PS4_SCAN_INTERVAL_MINUTES": "scan.interval_minutes", "PS4_ADMIN_USERNAME": "admin.username", "PS4_ADMIN_EMAIL": "admin.email", "PS4_ADMIN_PASSWORD": "admin.password", "PS4_IGDB_ENABLED": "igdb.enabled", "PS4_IGDB_CLIENT_ID": "igdb.client_id", "PS4_IGDB_CLIENT_SECRET": "igdb.client_secret", "PS4_IGDB_POSITIVE_DAYS": "igdb.positive_days", "PS4_IGDB_NEGATIVE_DAYS": "igdb.negative_days", "PS4_IGDB_INTERVAL_MS": "igdb.interval_ms", "PS4_USERS_ENABLED": "users.enabled", "PS4_USERS_ALLOW_REGISTRATION": "users.allow_registration", "PS4_USERS_SESSION_TIMEOUT_MINUTES": "users.session_timeout_minutes", "PS4_GOOGLE_CLIENT_ID": "users.google_client_id", "PS4_GOOGLE_CLIENT_SECRET": "users.google_client_secret", "PS4_GOOGLE_REDIRECT_URL": "users.google_redirect_url",
}

func Load(path string, seed bool) (Config, error) {
	raw := map[string]any{}
	b, e := os.ReadFile(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return Config{}, e
	}
	if e == nil {
		if e = json.Unmarshal(b, &raw); e != nil {
			return Config{}, e
		}
		if raw == nil {
			return Config{}, errors.New("configuration must be a JSON object")
		}
		if e = rejectNull(raw, "configuration"); e != nil {
			return Config{}, e
		}
	}
	if seed {
		for name, key := range Env {
			value, ok := os.LookupEnv(name)
			if !ok {
				continue
			}
			switch key {
			case "listen", "download_listen", "public_url", "download_url":
				// Validate the listeners together after merging. Either may use
				// the default port when the other has been moved.
				if value != "" {
					raw[key] = value
				}
				continue
			}
			parts := strings.Split(key, ".")
			m := raw
			for _, p := range parts[:len(parts)-1] {
				v, exists := m[p]
				if !exists {
					v = map[string]any{}
					m[p] = v
				}
				var good bool
				m, good = v.(map[string]any)
				if !good {
					return Config{}, fmt.Errorf("invalid object %s", p)
				}
			}
			last := parts[len(parts)-1]
			var v any = value
			switch key {
			case "scan.startup", "igdb.enabled", "users.enabled", "users.allow_registration":
				x, err := strconv.ParseBool(value)
				if err != nil {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
				v = x
			case "scan.interval_minutes", "igdb.positive_days", "igdb.negative_days", "igdb.interval_ms", "users.session_timeout_minutes":
				x, err := strconv.Atoi(value)
				if err != nil || x < 0 {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
				v = x
			case "mappings":
				if err := json.Unmarshal([]byte(value), &v); err != nil {
					return Config{}, fmt.Errorf("invalid %s", name)
				}
			}
			// Validate supplied environment values even when an existing JSON key wins.
			probe := Defaults()
			partial := map[string]any{}
			dest := partial
			for _, part := range parts[:len(parts)-1] {
				next := map[string]any{}
				dest[part] = next
				dest = next
			}
			dest[last] = v
			if err := rejectNull(partial, "environment "+name); err != nil {
				return Config{}, err
			}
			encoded, _ := json.Marshal(partial)
			if err := json.Unmarshal(encoded, &probe); err != nil {
				return Config{}, fmt.Errorf("invalid %s", name)
			}
			if err := probe.Validate(); err != nil {
				return Config{}, fmt.Errorf("invalid %s: %w", name, err)
			}
			if key == "admin.password" && value != "" && (len(value) < 12 || len(value) > 1024) {
				return Config{}, fmt.Errorf("invalid %s: password must contain 12–1024 bytes", name)
			}
			if _, exists := m[last]; !exists {
				if key == "admin.password" && m["password_hash"] != nil {
					continue
				}
				m[last] = v
			}
		}
	}
	c := Defaults()
	b, _ = json.Marshal(raw)
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&c); e != nil {
		return c, e
	}
	if c.Admin.Password != "" {
		c.Admin.Hash, e = Hash(c.Admin.Password)
		if e != nil {
			return c, e
		}
		c.Admin.Password = ""
	}
	if c.Admin.Hash != "" && c.Admin.Username != "" && c.PublicURL != "" {
		c.Configured = true
	}
	if e = c.Validate(); e != nil {
		return c, e
	}
	if seed {
		e = Save(path, c)
	}
	return c, e
}
func Save(path string, c Config) error {
	if c.Mappings == nil {
		c.Mappings = []Mapping{}
	}
	if c.Admin.Password != "" {
		var e error
		c.Admin.Hash, e = Hash(c.Admin.Password)
		if e != nil {
			return e
		}
		c.Admin.Password = ""
	}
	if e := c.Validate(); e != nil {
		return e
	}
	return storage.JSON(path, c)
}

func rejectNull(value any, path string) error {
	if value == nil {
		return fmt.Errorf("%s cannot be null", path)
	}
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if err := rejectNull(child, path+"."+key); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := rejectNull(child, path+"[]"); err != nil {
				return err
			}
		}
	}
	return nil
}
func (c Config) Validate() error {
	if c.Version != 1 {
		return errors.New("unsupported configuration version")
	}
	for _, s := range []string{c.Listen, c.DownloadListen} {
		if s != "" {
			_, p, e := net.SplitHostPort(s)
			n, err := strconv.Atoi(p)
			if e != nil || err != nil || n < 1 || n > 65535 {
				return errors.New("listener must have host:port with port 1–65535")
			}
		}
	}
	if c.Listen == "" {
		return errors.New("listen is required")
	}
	if c.DownloadListen != "" && c.DownloadListen == c.Listen {
		return errors.New("download listener must differ from the main listener")
	}
	for _, s := range []string{c.PublicURL, c.DownloadURL} {
		if s == "" {
			continue
		}
		u, e := url.Parse(s)
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(s, "#") || u.RawPath != "" || u.Path != "" && u.Path != "/" {
			return errors.New("public URLs must be HTTP(S) origins")
		}
		h := u.Hostname()
		ip := net.ParseIP(strings.SplitN(h, "%", 2)[0])
		if h == "" || h == "*" || ip != nil && ip.IsUnspecified() {
			return errors.New("public URL must be PS4-reachable, not a wildcard")
		}
		if strings.HasPrefix(u.Host, "[") && ip == nil {
			return errors.New("invalid IPv6 public URL host")
		}
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 || n > 65535 {
				return errors.New("public URL port must be 1–65535")
			}
		}
	}
	if c.DataDir == "" || c.Scan.IntervalMinutes < 0 || c.IGDB.IntervalMS < 0 || c.IGDB.PositiveDays < 0 || c.IGDB.NegativeDays < 0 || c.Users.SessionTimeoutMinutes < 0 || c.Users.SessionTimeoutMinutes > 43200 {
		return errors.New("invalid data directory or negative interval")
	}
	const maxDuration = time.Duration(1<<63 - 1)
	if int64(c.Scan.IntervalMinutes) > int64(maxDuration/time.Minute) || int64(c.IGDB.IntervalMS) > int64(maxDuration/time.Millisecond) || int64(c.IGDB.PositiveDays) > int64(maxDuration/(24*time.Hour)) || int64(c.IGDB.NegativeDays) > int64(maxDuration/(24*time.Hour)) {
		return errors.New("scan or metadata interval exceeds the supported duration")
	}
	seen := map[string]bool{}
	for _, m := range c.Mappings {
		if !SafeName.MatchString(m.ID) || !SafeName.MatchString(m.Category) || seen[m.ID] || !filepath.IsAbs(m.Path) {
			return errors.New("mappings require unique safe IDs, safe categories and absolute paths")
		}
		seen[m.ID] = true
	}
	if em := strings.TrimSpace(c.Admin.Email); em != "" {
		if !strings.Contains(em, "@") || strings.ContainsAny(em, " \t\r\n,;") || len(em) > 180 {
			return errors.New("administrator email must be a valid single email address")
		}
	}
	if c.Cloud.StorageMode != "" && c.Cloud.StorageMode != "both" && c.Cloud.StorageMode != "internal" && c.Cloud.StorageMode != "cloud" {
		return errors.New("cloud storage_mode must be both, internal, or cloud")
	}
	if c.Cloud.Enabled && strings.TrimSpace(c.Cloud.BaseURL) != "" {
		cu, e := url.Parse(strings.TrimSpace(c.Cloud.BaseURL))
		if e != nil || cu.Host == "" || (cu.Scheme != "http" && cu.Scheme != "https") {
			return errors.New("cloud base_url must be a valid HTTP or HTTPS URL")
		}
	}
	for _, src := range c.Cloud.Sources {
		if src.Enabled && strings.TrimSpace(src.BaseURL) != "" && src.Provider != "torbox" {
			cu, e := url.Parse(strings.TrimSpace(src.BaseURL))
			if e != nil || cu.Host == "" || (cu.Scheme != "http" && cu.Scheme != "https") {
				return fmt.Errorf("cloud source %q base_url must be a valid HTTP or HTTPS URL", src.ID)
			}
		}
	}
	if c.Configured && (c.Admin.Username == "" || !ValidHash(c.Admin.Hash) || c.PublicURL == "") {
		return errors.New("configured server requires credentials and public URL")
	}
	return nil
}
func Token() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func Hash(p string) (string, error) {
	if len(p) < 12 || len(p) > 1024 {
		return "", errors.New("password must contain 12–1024 bytes")
	}
	salt := Token()
	k, e := pbkdf2.Key(sha256.New, p, []byte(salt), 210000, 32)
	return "pbkdf2-sha256$210000$" + salt + "$" + base64.RawStdEncoding.EncodeToString(k), e
}
func ValidHash(h string) bool {
	p := strings.Split(h, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" || p[1] != "210000" || len(p[2]) != 43 {
		return false
	}
	b, e := base64.RawStdEncoding.DecodeString(p[3])
	return e == nil && len(b) == 32
}
func Verify(h, p string) bool {
	if !ValidHash(h) || len(p) > 1024 {
		return false
	}
	v := strings.Split(h, "$")
	k, e := pbkdf2.Key(sha256.New, p, []byte(v[2]), 210000, 32)
	return e == nil && subtle.ConstantTimeCompare([]byte(base64.RawStdEncoding.EncodeToString(k)), []byte(v[3])) == 1
}
func (c Config) Redacted() Config {
	c.Admin.Hash = ""
	c.Admin.Password = ""
	c.IGDB.ClientSecret = ""
	c.Users.GoogleClientSecret = ""
	c.Cloud.Password = ""
	c.Cloud.Token = ""
	if len(c.Cloud.Sources) > 0 {
		copied := make([]CloudSource, len(c.Cloud.Sources))
		copy(copied, c.Cloud.Sources)
		for i := range copied {
			copied[i].Password = ""
			copied[i].Token = ""
			copied[i].APIKey = ""
		}
		c.Cloud.Sources = copied
	}
	return c
}
func (c Config) Downloads() string {
	if c.DownloadURL != "" {
		return strings.TrimRight(c.DownloadURL, "/")
	}
	return strings.TrimRight(c.PublicURL, "/")
}
func (c Config) CoversDir() string { return filepath.Join(c.DataDir, "covers") }

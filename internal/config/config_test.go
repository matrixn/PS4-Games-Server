// SPDX-License-Identifier: GPL-2.0-only
package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSeedPresenceAndPassword(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"scan":{"startup":false,"interval_minutes":0}}`), 0600)
	t.Setenv("PS4_SCAN_STARTUP", "true")
	t.Setenv("PS4_SCAN_INTERVAL_MINUTES", "60")
	t.Setenv("PS4_ADMIN_USERNAME", "admin")
	t.Setenv("PS4_ADMIN_PASSWORD", "long secret password")
	t.Setenv("PS4_PUBLIC_URL", "http://nas:8080")
	c, e := Load(p, true)
	if e != nil {
		t.Fatal(e)
	}
	if c.Scan.Startup || c.Scan.IntervalMinutes != 0 || !c.Configured || !Verify(c.Admin.Hash, "long secret password") {
		t.Fatal(c)
	}
	c.PublicURL = "http://edited:8080"
	Save(p, c)
	t.Setenv("PS4_PUBLIC_URL", "")
	c, e = Load(p, true)
	if e != nil || c.PublicURL != "http://edited:8080" {
		t.Fatal(e, c)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "long secret") {
		t.Fatal("plaintext persisted")
	}
	s, _ := os.Stat(p)
	if runtime.GOOS != "windows" && s.Mode().Perm() != 0600 {
		t.Fatal(s.Mode())
	}
}
func TestNetworkOverridesOnRestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	old := Defaults()
	old.PublicURL = "http://old:8080"
	old.Scan.Startup = false
	if err := Save(p, old); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PS4_LISTEN", ":8099")
	t.Setenv("PS4_PUBLIC_URL", "http://nas:3000")
	t.Setenv("PS4_DOWNLOAD_LISTEN", ":8080")
	t.Setenv("PS4_DOWNLOAD_URL", "http://nas:3001")
	t.Setenv("PS4_SCAN_STARTUP", "true")
	for _, seed := range []bool{true, false} {
		c, err := Load(p, seed)
		if err != nil || c.Listen != ":8099" || c.PublicURL != "http://nas:3000" ||
			c.DownloadListen != ":8080" || c.DownloadURL != "http://nas:3001" || c.Scan.Startup {
			t.Fatalf("seed=%v: unexpected network or scan settings: %v", seed, err)
		}
	}
	t.Setenv("PS4_LISTEN", ":8080")
	if _, err := Load(p, true); err == nil {
		t.Fatal("duplicate listeners accepted")
	}
	t.Setenv("PS4_LISTEN", "")
	if c, err := Load(p, true); err != nil || c.Listen != ":8099" {
		t.Fatal("invalid or empty override changed saved port", err)
	}
}

func TestValidation(t *testing.T) {
	c := Defaults()
	c.PublicURL = "http://0.0.0.0:8080"
	if c.Validate() == nil {
		t.Fatal("wildcard accepted")
	}
	p := filepath.Join(t.TempDir(), "c.json")
	t.Setenv("PS4_SCAN_STARTUP", "banana")
	if _, e := Load(p, true); e == nil {
		t.Fatal("bad env accepted")
	}
}

func TestInvalidSeedStillRejectedWhenPresent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := Save(p, Defaults()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PS4_PUBLIC_URL", "http://0.0.0.0:8080")
	if _, err := Load(p, true); err == nil {
		t.Fatal("explicit invalid environment value ignored")
	}
}

func TestMalformedConfigDoesNotSeedOrPersist(t *testing.T) {
	for _, input := range []string{`null`, `[]`, `{"admin":null}`, `{"scan":{"startup":null}}`, `{"mappings":[null]}`, `{"unknown_setting":true}`} {
		t.Run(input, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "c.json")
			os.WriteFile(p, []byte(input), 0600)
			t.Setenv("PS4_ADMIN_USERNAME", "admin")
			if _, err := Load(p, true); err == nil {
				t.Fatal("invalid config accepted")
			}
			b, _ := os.ReadFile(p)
			if string(b) != input {
				t.Fatal("invalid input overwritten")
			}
		})
	}
}
func TestOriginsAndDurationBounds(t *testing.T) {
	for _, origin := range []string{"http://:8080", "http://[0:0:0:0:0:0:0:0]:8080", "http://[::ffff:0.0.0.0]", "http://nas:65536", "http://nas:0", "http://nas?", "http://nas#", "http://nas/%2F", "http://[not-ip]"} {
		c := Defaults()
		c.PublicURL = origin
		if c.Validate() == nil {
			t.Fatal("invalid origin accepted", origin)
		}
	}
	c := Defaults()
	c.Scan.IntervalMinutes = int(^uint(0) >> 1)
	if c.Validate() == nil {
		t.Fatal("overflow duration accepted")
	}
}
func TestUsersEnvVars(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("PS4_USERS_ENABLED", "true")
	t.Setenv("PS4_USERS_ALLOW_REGISTRATION", "true")
	t.Setenv("PS4_USERS_SESSION_TIMEOUT_MINUTES", "60")
	t.Setenv("PS4_GOOGLE_CLIENT_ID", "client-id.apps.googleusercontent.com")
	t.Setenv("PS4_GOOGLE_CLIENT_SECRET", "secret-val")
	t.Setenv("PS4_GOOGLE_REDIRECT_URL", "http://nas:3000/api/v1/auth/google/callback")
	c, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Users.Enabled || !c.Users.AllowRegistration || c.Users.SessionTimeoutMinutes != 60 ||
		c.Users.GoogleClientID != "client-id.apps.googleusercontent.com" ||
		c.Users.GoogleClientSecret != "secret-val" ||
		c.Users.GoogleRedirectURL != "http://nas:3000/api/v1/auth/google/callback" {
		t.Fatalf("unexpected users config: %+v", c.Users)
	}
}

package config_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retouching/dxd/v2/internal/config"
	"github.com/retouching/dxd/v2/test/linktest"
)

func key(b byte) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(rune(b)), 32)))
}

func valid() string {
	return fmt.Sprintf(`
[site]
url = "https://example.com/"
[api]
url = "https://example.com/api"
[files]
url = "https://files.example.com:443"
[private]
url = "https://example.com/p/"
[server]
listen = "127.0.0.1:8080"
trusted_proxies = ["127.0.0.1", "10.0.0.0/8"]
log_level = "info"
[database]
url = "sqlite:///var/lib/dxd/dxd.db"
[cache]
url = "memory://"
[security]
master_key = "%s"
token_key = "%s"
[upload]
part_size = 16
parallel_parts = 4
resume = "24h"
[thumbnails]
ffmpeg = "/usr/bin/ffmpeg"
[[storages]]
name = "main"
type = "local"
path = "/var/lib/dxd/files"
url_path = "/"
[[storages]]
name = "external"
type = "local"
path = "/mnt/external"
url_path = "/b"
`, key('a'), key('b'))
}

func TestParse(t *testing.T) {
	t.Parallel()
	cfg, err := config.Parse([]byte(valid()), []string{
		"HOME=/root", "DXD_SITE_URL=http://localhost:8080", "DXD_UPLOAD_PART_SIZE=8", "DXD_SERVER_TRUSTED_PROXIES=::1, 192.0.2.0/24, ::ffff:10.0.0.1",
	})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got := cfg.Site.String(); got != "http://localhost:8080" {
		t.Errorf("site = %q; want the value of the environment", got)
	}
	if cfg.Upload.PartSize != 8<<20 {
		t.Errorf("part size = %d; want %d", cfg.Upload.PartSize, 8<<20)
	}
	if got, want := fmt.Sprint(cfg.Server.TrustedProxies), "[::1/128 192.0.2.0/24 10.0.0.1/32]"; got != want {
		t.Errorf("trusted proxies = %s; want %s", got, want)
	}
	if got := cfg.FileURL("external", "k2m9x4qd7a", "png"); got != "https://files.example.com/b/k2m9x4qd7a.png" {
		t.Errorf("FileURL() = %q", got)
	}
	if got := cfg.FileURL("main", "k2m9x4qd7a", ""); got != "https://files.example.com/k2m9x4qd7a" {
		t.Errorf("FileURL() = %q", got)
	}
	if got := cfg.PrivateURL("k2m9x4qd7a"); got != "https://example.com/p/k2m9x4qd7a" {
		t.Errorf("PrivateURL() = %q", got)
	}
}

func TestParseRefusesInvalidSettings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		old, new string
		environ  []string
		want     string
	}{
		{"missing", `log_level = "info"`, ``, nil, "server.log_level: missing setting"},
		{"unknown", `log_level = "info"`, "log_level = \"info\"\ncolor = 1", nil, "server.color: unknown setting"},
		{"wrong type", `part_size = 16`, `part_size = "big"`, nil, "upload.part_size"},
		{"part size", `part_size = 16`, `part_size = 101`, nil, "upload.part_size: must be from 8 to 100"},
		{"resume", `resume = "24h"`, `resume = "soon"`, nil, "upload.resume"},
		{"http", `https://example.com/api`, `http://example.com/api`, nil, "api.url: must use https"},
		{"same address", `https://example.com/api`, `https://example.com`, nil, "api.url: must be different from site.url"},
		{"site on files", `"https://example.com/"`, `"https://files.example.com"`, nil, "site.url: must be different from files.url"},
		{"site on storage", `"https://example.com/"`, `"https://files.example.com/b"`, nil, "site.url: must be different from the address of the storage"},
		{"api on files", `https://example.com/api`, `https://files.example.com`, nil, "api.url: must be different from files.url"},
		{"api on storage", `https://example.com/api`, `https://files.example.com/b`, nil, "api.url: must be different from the address of the storage"},
		{"private on site", `https://example.com/p`, `https://example.com`, nil, "private.url: must be different from site.url"},
		{"private on api", `https://example.com/p`, `https://example.com/api`, nil, "private.url: must be different from api.url"},
		{"private on files", `https://example.com/p`, `https://files.example.com`, nil, "private.url: must be different from files.url"},
		{"private on storage", `https://example.com/p`, `https://files.example.com/b`, nil, "private.url: must be different from the address of the storage"},
		{"private missing", "[private]\nurl = \"https://example.com/p/\"", ``, nil, "private.url: missing setting"},
		{"same keys", key('b'), key('a'), nil, "security.token_key: must be different"},
		{"short key", key('a'), "YWJj", nil, "security.master_key: must be a base64 key of 32 bytes"},
		{"nested storage", `/mnt/external`, `/var/lib/dxd/files/more`, nil, "storages[1]: path cannot be inside"},
		{"same url path", `url_path = "/b"`, `url_path = "/"`, nil, "storages[1]: url_path is already used"},
		{"storage type", "name = \"external\"\ntype = \"local\"", "name = \"external\"\ntype = \"ftp\"", nil, "storages[1]: type must be local"},
		{"database", `sqlite:///var/lib/dxd/dxd.db`, `mysql://db`, nil, "database.url: must start with sqlite://"},
		{"storage in environment", ``, ``, []string{"DXD_STORAGES_MAIN_PATH=/x"}, "DXD_STORAGES_MAIN_PATH: storages can only be set"},
		{"unknown variable", ``, ``, []string{"DXD_COLOR=1"}, "DXD_COLOR: unknown setting"},
		{"IPv4 range inside IPv6", `"10.0.0.0/8"`, `"::ffff:10.0.0.0/104"`, nil, "server.trusted_proxies: must be a list of IP addresses or ranges"},
		{"not a number", ``, ``, []string{"DXD_UPLOAD_PART_SIZE=big"}, "upload.part_size: must be a whole number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(valid(), tt.old, tt.new, 1)
			_, err := config.Parse([]byte(text), tt.environ)
			if !errors.Is(err, config.ErrInvalid) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Parse() error = %v; want %q", err, tt.want)
			}
		})
	}
}

func TestCaptcha(t *testing.T) {
	t.Parallel()
	const section = "[captcha]\nprovider = \"hcaptcha\"\nsite_key = \"public\"\nsecret_key = \"hidden\"\nuploads = 10\n"
	for _, tt := range []struct {
		name    string
		section string
		environ []string
		want    config.Captcha // empty without a captcha
		err     string
	}{
		{name: "none"},
		{name: "hcaptcha", section: section, want: config.Captcha{Provider: "hcaptcha", SiteKey: "public", SecretKey: "hidden", Uploads: 10}},
		{
			name: "turnstile in the environment", environ: []string{"DXD_CAPTCHA_PROVIDER=turnstile", "DXD_CAPTCHA_SITE_KEY=a", "DXD_CAPTCHA_SECRET_KEY=b", "DXD_CAPTCHA_UPLOADS=1000"},
			want: config.Captcha{Provider: "turnstile", SiteKey: "a", SecretKey: "b", Uploads: 1000},
		},
		{
			name: "secret in the environment", section: section, environ: []string{"DXD_CAPTCHA_SECRET_KEY=b"},
			want: config.Captcha{Provider: "hcaptcha", SiteKey: "public", SecretKey: "b", Uploads: 10},
		},
		{name: "empty section", section: "[captcha]\n", err: "captcha.provider: missing setting\ncaptcha.site_key: missing setting\ncaptcha.secret_key: missing setting\ncaptcha.uploads: missing setting"},
		{name: "only a secret", environ: []string{"DXD_CAPTCHA_SECRET_KEY=b"}, err: "captcha.provider: missing setting"},
		{name: "other provider", section: strings.Replace(section, "hcaptcha", "recaptcha", 1), err: "captcha.provider: must be turnstile or hcaptcha"},
		{name: "empty key", section: strings.Replace(section, "hidden", " ", 1), err: "captcha.secret_key: must not be empty"},
		{name: "no upload", section: strings.Replace(section, "10", "0", 1), err: "captcha.uploads: must be from 1 to 1000"},
		{name: "too many uploads", section: strings.Replace(section, "10", "1001", 1), err: "captcha.uploads: must be from 1 to 1000"},
		{name: "unknown setting", section: section + "size = 1\n", err: "captcha.size: unknown setting"},
		{name: "unknown variable", section: section, environ: []string{"DXD_CAPTCHA_SIZE=1"}, err: "DXD_CAPTCHA_SIZE: unknown setting"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Parse([]byte(valid()+tt.section), tt.environ)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) || strings.Contains(err.Error(), "hidden") {
					t.Errorf("Parse() error = %v; want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v; want nil", err)
			}
			got := config.Captcha{}
			if cfg.Captcha != nil {
				got = *cfg.Captcha
			}
			if got != tt.want {
				t.Errorf("captcha = %s, %s, %q; want %s, %s, %q", got.Provider, got.SiteKey, got.SecretKey.Reveal(), tt.want.Provider, tt.want.SiteKey, tt.want.SecretKey.Reveal())
			}
			if text := fmt.Sprintf("%+v %#v", got, got); strings.Contains(text, "hidden") {
				t.Errorf("captcha = %s; want no secret", text)
			}
		})
	}
}

func TestClamAV(t *testing.T) {
	t.Parallel()
	const section = "[clamav]\nurl = \"unix:///run/clamav/clamd.sock\"\nmin_size = 0\nmax_size = 100\n"
	const wrongURL = "clamav.url: must be an address such as unix:///run/clamav/clamd.sock or tcp://127.0.0.1:3310"
	withURL := func(url string) string { return strings.Replace(section, "unix:///run/clamav/clamd.sock", url, 1) }
	for _, tt := range []struct {
		name    string
		section string
		environ []string
		want    config.ClamAV // empty without an antivirus
		err     string
	}{
		{name: "none"},
		{name: "unix", section: section, want: config.ClamAV{Network: "unix", Address: "/run/clamav/clamd.sock", MaxSize: 100 << 20}},
		{name: "tcp", section: withURL("tcp://clamav:3310"), want: config.ClamAV{Network: "tcp", Address: "clamav:3310", MaxSize: 100 << 20}},
		{name: "ipv6", section: withURL("tcp://[::1]:3310"), want: config.ClamAV{Network: "tcp", Address: "[::1]:3310", MaxSize: 100 << 20}},
		{
			name: "environment", environ: []string{"DXD_CLAMAV_URL=tcp://127.0.0.1:3310", "DXD_CLAMAV_MIN_SIZE=1", "DXD_CLAMAV_MAX_SIZE=2047"},
			want: config.ClamAV{Network: "tcp", Address: "127.0.0.1:3310", MinSize: 1 << 20, MaxSize: 2047 << 20},
		},
		{name: "one size", section: section, environ: []string{"DXD_CLAMAV_MIN_SIZE=100"}, want: config.ClamAV{Network: "unix", Address: "/run/clamav/clamd.sock", MinSize: 100 << 20, MaxSize: 100 << 20}},
		{name: "empty section", section: "[clamav]\n", err: "clamav.url: missing setting\nclamav.min_size: missing setting\nclamav.max_size: missing setting"},
		{name: "no scheme", section: withURL("127.0.0.1:3310"), err: wrongURL},
		{name: "no port", section: withURL("tcp://127.0.0.1"), err: wrongURL},
		{name: "path after the port", section: withURL("tcp://127.0.0.1:3310/clamd"), err: wrongURL},
		{name: "relative socket", section: withURL("unix://clamd.sock"), err: wrongURL},
		{name: "other scheme", section: withURL("http://127.0.0.1:3310"), err: wrongURL},
		{name: "minimum over maximum", section: strings.Replace(section, "min_size = 0", "min_size = 101", 1), err: "clamav.min_size: must be from 0 to clamav.max_size"},
		{name: "negative minimum", section: strings.Replace(section, "min_size = 0", "min_size = -1", 1), err: "clamav.min_size: must be from 0 to clamav.max_size"},
		{name: "no maximum", section: strings.Replace(section, "max_size = 100", "max_size = 0", 1), err: "clamav.max_size: must be from 1 to 2047"},
		{name: "maximum over ClamAV", section: strings.Replace(section, "max_size = 100", "max_size = 2048", 1), err: "clamav.max_size: must be from 1 to 2047"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Parse([]byte(valid()+tt.section), tt.environ)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Errorf("Parse() error = %v; want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v; want nil", err)
			}
			got := config.ClamAV{}
			if cfg.ClamAV != nil {
				got = *cfg.ClamAV
			}
			if got != tt.want {
				t.Errorf("clamav = %+v; want %+v", got, tt.want)
			}
		})
	}
}

func TestStoragesBehindLinks(t *testing.T) {
	t.Parallel()
	disk, links := t.TempDir(), t.TempDir()
	link := filepath.Join(links, "disk")
	linktest.Symlink(t, disk, link)
	for _, tt := range []struct {
		first, second string
		valid         bool
	}{
		{disk, link, false},
		{disk, filepath.Join(link, "not", "created"), false},
		{filepath.Join(link, "a"), disk, false},
		{filepath.Join(disk, "a"), filepath.Join(link, "a"), false},
		{filepath.Join(disk, "a"), filepath.Join(link, "b"), true},
		{links, disk, true},
	} {
		// In the double quotes of TOML, the backslashes of a Windows path would start escapes.
		text := strings.NewReplacer("/var/lib/dxd/files", filepath.ToSlash(tt.first), "/mnt/external", filepath.ToSlash(tt.second)).Replace(valid())
		_, err := config.Parse([]byte(text), nil)
		if refused := err != nil && strings.Contains(err.Error(), "path cannot be inside"); refused == tt.valid || (tt.valid && err != nil) {
			t.Errorf("Parse() with the storages %s and %s error = %v; want valid: %v", tt.first, tt.second, err, tt.valid)
		}
	}
}

func TestSecretsStayHidden(t *testing.T) {
	t.Parallel()
	secret := key('a')
	broken := strings.Replace(valid(), fmt.Sprintf("master_key = %q", secret), fmt.Sprintf("master_key = [%q]", secret), 1)
	if _, err := config.Parse([]byte(broken), nil); err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("Parse() error = %v; want an error without the key", err)
	}
	cfg, err := config.Parse([]byte(valid()), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		text := fmt.Sprintf(format, *cfg)
		if strings.Contains(text, "dxd.db") || strings.Contains(text, "aaaa") || strings.Contains(text, "97, 97") {
			t.Errorf("Sprintf(%q) = %s; want no secret", format, text)
		}
	}
}

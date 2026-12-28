// Package config reads and checks the settings of dxd.
package config

import (
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"time"
)

// ErrInvalid marks every error caused by the content of the config.
var ErrInvalid = errors.New("invalid config")

const redacted = "[redacted]"

// Key is a 32-byte secret key.
type Key []byte

// LogValue hides the key in logs.
func (Key) LogValue() slog.Value { return slog.StringValue(redacted) }

// String hides the key in formatted text.
func (Key) String() string { return redacted }

// GoString hides the key in formatted text.
func (Key) GoString() string { return redacted }

// Secret is a text that must stay hidden, such as a connection URL with a password.
type Secret string

// LogValue hides the secret in logs.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// String hides the secret in formatted text.
func (Secret) String() string { return redacted }

// GoString hides the secret in formatted text.
func (Secret) GoString() string { return redacted }

// Reveal returns the secret.
func (s Secret) Reveal() string { return string(s) }

// Address is a public address of dxd, without a trailing slash.
type Address struct {
	Scheme string
	Host   string
	Path   string
}

// String returns the full address.
func (a Address) String() string { return a.Scheme + "://" + a.Host + a.Path }

// Origin returns the scheme and host.
func (a Address) Origin() string { return a.Scheme + "://" + a.Host }

// Hostname returns the host without its port.
func (a Address) Hostname() string {
	return (&url.URL{Host: a.Host}).Hostname()
}

// Join adds a path that starts with a slash.
func (a Address) Join(path string) string { return a.String() + path }

// inside returns the address of a folder of this address.
func (a Address) inside(folder string) Address {
	a.Path = strings.TrimSuffix(path.Join("/", a.Path, folder), "/")
	return a
}

// Server holds the settings of the HTTP server.
type Server struct {
	Listen         string
	TrustedProxies []netip.Prefix
	LogLevel       slog.Level
}

// Upload holds the settings of uploads.
type Upload struct {
	PartSize      int64
	ParallelParts int
	Resume        time.Duration
}

// Thumbnails holds the settings of thumbnails.
type Thumbnails struct {
	FFmpeg string // path or name of the program, empty to do without it
}

// Providers of a captcha.
const (
	Turnstile = "turnstile"
	HCaptcha  = "hcaptcha"
)

// Captcha holds the settings of the captcha.
type Captcha struct {
	Provider  string
	SiteKey   string // public
	SecretKey Secret
	Uploads   int64 // anonymous uploads that one captcha allows
}

// ClamAV holds the settings of the antivirus.
type ClamAV struct {
	Network string // unix or tcp
	Address string // path of the socket, or host and port
	MinSize int64  // the smallest file to scan
	MaxSize int64  // the largest file to scan
}

// Storage describes one storage.
type Storage struct {
	Name    string
	Type    string
	Path    string
	URLPath string
}

// Config holds every setting.
type Config struct {
	Site       Address
	API        Address
	Files      Address
	Private    Address // pages of the private files
	Server     Server
	Database   Secret
	Cache      Secret
	MasterKey  Key
	TokenKey   Key
	Upload     Upload
	Thumbnails Thumbnails
	Captcha    *Captcha // nil without a captcha
	ClamAV     *ClamAV  // nil without an antivirus
	Storages   []Storage
}

// PrivateURL returns the address of the page of a private file.
func (c *Config) PrivateURL(id string) string { return c.Private.Join("/" + id) }

// FileURL returns the address of the content of a file.
func (c *Config) FileURL(storage, id, extension string) string {
	for _, s := range c.Storages {
		if s.Name == storage {
			return c.Files.Join(s.URLPath + "/" + FileName(id, extension))
		}
	}
	return ""
}

// FileName returns the last part of a file address.
func FileName(id, extension string) string {
	if extension == "" {
		return id
	}
	return strings.Join([]string{id, extension}, ".")
}

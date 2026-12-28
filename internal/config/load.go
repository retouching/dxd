package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

const (
	envPrefix     = "DXD_"
	storagePrefix = "DXD_STORAGES_"
	captchaPrefix = "DXD_CAPTCHA_"
	clamavPrefix  = "DXD_CLAMAV_"

	mebibyte = 1 << 20
	keySize  = 32

	minPartSize      = 8
	maxPartSize      = 100
	maxParallelParts = 16
	minResume        = time.Hour
	maxResume        = 30 * 24 * time.Hour
	maxUploads       = 1000
	maxScanSize      = 2047 // ClamAV does not scan files of 2 GiB
)

var (
	storageName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	urlPath     = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)*$`)
)

// captchaSection is optional, but none of its settings is.
type captchaSection struct {
	Provider  *string `toml:"provider"`
	SiteKey   *string `toml:"site_key"`
	SecretKey *string `toml:"secret_key"`
	Uploads   *int64  `toml:"uploads"`
}

// clamavSection is optional, but none of its settings is.
type clamavSection struct {
	URL     *string `toml:"url"`
	MinSize *int64  `toml:"min_size"`
	MaxSize *int64  `toml:"max_size"`
}

// document mirrors dxd.toml. A nil value is a missing setting.
type document struct {
	Site struct {
		URL *string `toml:"url"`
	} `toml:"site"`
	API struct {
		URL *string `toml:"url"`
	} `toml:"api"`
	Files struct {
		URL *string `toml:"url"`
	} `toml:"files"`
	Private struct {
		URL *string `toml:"url"`
	} `toml:"private"`
	Server struct {
		Listen         *string   `toml:"listen"`
		TrustedProxies *[]string `toml:"trusted_proxies"`
		LogLevel       *string   `toml:"log_level"`
	} `toml:"server"`
	Database struct {
		URL *string `toml:"url"`
	} `toml:"database"`
	Cache struct {
		URL *string `toml:"url"`
	} `toml:"cache"`
	Security struct {
		MasterKey *string `toml:"master_key"`
		TokenKey  *string `toml:"token_key"`
	} `toml:"security"`
	Upload struct {
		PartSize      *int64  `toml:"part_size"`
		ParallelParts *int64  `toml:"parallel_parts"`
		Resume        *string `toml:"resume"`
	} `toml:"upload"`
	Thumbnails struct {
		FFmpeg *string `toml:"ffmpeg"`
	} `toml:"thumbnails"`
	Captcha  *captchaSection `toml:"captcha"`
	ClamAV   *clamavSection  `toml:"clamav"`
	Storages []struct {
		Name    *string `toml:"name"`
		Type    *string `toml:"type"`
		Path    *string `toml:"path"`
		URLPath *string `toml:"url_path"`
	} `toml:"storages"`
}

// Load reads the file at path, then the environment variables.
func Load(file string, environ []string) (*Config, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the person who runs dxd chooses the path
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return Parse(data, environ)
}

// Parse reads the content of a config file, then the environment variables.
func Parse(data []byte, environ []string) (*Config, error) {
	var doc document
	if err := decode(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := errors.Join(applyEnvironment(&doc, environ), checkMissing(&doc)); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	cfg, err := convert(&doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return cfg, nil
}

// decode never returns the text of the document: it can hold secrets.
func decode(data []byte, doc *document) error {
	err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(doc)
	if strict, ok := errors.AsType[*toml.StrictMissingError](err); ok {
		var errs []error
		for i := range strict.Errors {
			errs = append(errs, fmt.Errorf("%s: unknown setting", strings.Join(strict.Errors[i].Key(), ".")))
		}
		return errors.Join(errs...)
	}
	if invalid, ok := errors.AsType[*toml.DecodeError](err); ok {
		row, _ := invalid.Position()
		if key := strings.Join(invalid.Key(), "."); key != "" {
			return fmt.Errorf("%s: invalid value on line %d", key, row)
		}
		return fmt.Errorf("line %d: invalid TOML", row)
	}
	return err
}

// settings calls visit for each setting that is not in a list, nor in an optional section that is missing.
func (doc *document) settings(visit func(name string, value reflect.Value)) {
	root := reflect.ValueOf(doc).Elem()
	for i := range root.NumField() {
		section := root.Field(i)
		if section.Kind() == reflect.Pointer {
			section = section.Elem()
		}
		if section.Kind() != reflect.Struct {
			continue
		}
		for j := range section.NumField() {
			name := root.Type().Field(i).Tag.Get("toml") + "." + section.Type().Field(j).Tag.Get("toml")
			visit(name, section.Field(j))
		}
	}
}

func applyEnvironment(doc *document, environ []string) error {
	sets := func(prefix string) bool {
		return slices.ContainsFunc(environ, func(entry string) bool { return strings.HasPrefix(entry, prefix) })
	}
	if doc.Captcha == nil && sets(captchaPrefix) {
		doc.Captcha = &captchaSection{}
	}
	if doc.ClamAV == nil && sets(clamavPrefix) {
		doc.ClamAV = &clamavSection{}
	}
	fields := map[string]reflect.Value{}
	names := map[string]string{}
	doc.settings(func(name string, value reflect.Value) {
		variable := envPrefix + strings.ToUpper(strings.ReplaceAll(name, ".", "_"))
		fields[variable], names[variable] = value, name
	})
	var errs []error
	for _, entry := range environ {
		variable, text, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(variable, envPrefix) {
			continue
		}
		field, known := fields[variable]
		switch {
		case strings.HasPrefix(variable, storagePrefix):
			errs = append(errs, fmt.Errorf("%s: storages can only be set in the config file", variable))
		case !known:
			errs = append(errs, fmt.Errorf("%s: unknown setting", variable))
		default:
			if err := setText(field, text); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", names[variable], err))
			}
		}
	}
	return errors.Join(errs...)
}

func setText(field reflect.Value, text string) error {
	switch field.Interface().(type) {
	case *string:
		field.Set(reflect.ValueOf(&text))
	case *int64:
		number, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return errors.New("must be a whole number")
		}
		field.Set(reflect.ValueOf(&number))
	case *[]string:
		list := []string{}
		for item := range strings.SplitSeq(text, ",") {
			if item = strings.TrimSpace(item); item != "" {
				list = append(list, item)
			}
		}
		field.Set(reflect.ValueOf(&list))
	}
	return nil
}

func checkMissing(doc *document) error {
	var errs []error
	missing := func(name string, value reflect.Value) {
		if value.IsNil() {
			errs = append(errs, fmt.Errorf("%s: missing setting", name))
		}
	}
	doc.settings(missing)
	if len(doc.Storages) == 0 {
		errs = append(errs, errors.New("storages: missing setting"))
	}
	for i := range doc.Storages {
		storage := reflect.ValueOf(doc.Storages[i])
		for j := range storage.NumField() {
			missing(fmt.Sprintf("storages[%d].%s", i, storage.Type().Field(j).Tag.Get("toml")), storage.Field(j))
		}
	}
	return errors.Join(errs...)
}

func convert(doc *document) (*Config, error) {
	var errs []error
	check := func(name string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	cfg := &Config{Database: Secret(*doc.Database.URL), Cache: Secret(*doc.Cache.URL)}
	var err error
	cfg.Site, err = parseAddress(*doc.Site.URL)
	check("site.url", err)
	cfg.API, err = parseAddress(*doc.API.URL)
	check("api.url", err)
	cfg.Files, err = parseAddress(*doc.Files.URL)
	check("files.url", err)
	cfg.Private, err = parseAddress(*doc.Private.URL)
	check("private.url", err)

	cfg.Server.Listen = *doc.Server.Listen
	if _, _, err = net.SplitHostPort(cfg.Server.Listen); err != nil {
		check("server.listen", errors.New("must be an address and a port, such as 127.0.0.1:8080"))
	}
	cfg.Server.TrustedProxies, err = parsePrefixes(*doc.Server.TrustedProxies)
	check("server.trusted_proxies", err)
	cfg.Server.LogLevel, err = parseLevel(*doc.Server.LogLevel)
	check("server.log_level", err)

	check("database.url", checkScheme(*doc.Database.URL, "sqlite", "postgres", "postgresql"))
	check("cache.url", checkScheme(*doc.Cache.URL, "memory", "redis", "rediss"))
	cfg.MasterKey, err = ParseKey(*doc.Security.MasterKey)
	check("security.master_key", err)
	cfg.TokenKey, err = ParseKey(*doc.Security.TokenKey)
	check("security.token_key", err)
	if len(cfg.MasterKey) > 0 && bytes.Equal(cfg.MasterKey, cfg.TokenKey) {
		check("security.token_key", errors.New("must be different from security.master_key"))
	}

	if size := *doc.Upload.PartSize; size < minPartSize || size > maxPartSize {
		check("upload.part_size", fmt.Errorf("must be from %d to %d", minPartSize, maxPartSize))
	} else {
		cfg.Upload.PartSize = size * mebibyte
	}
	if parts := *doc.Upload.ParallelParts; parts < 1 || parts > maxParallelParts {
		check("upload.parallel_parts", fmt.Errorf("must be from 1 to %d", maxParallelParts))
	} else {
		cfg.Upload.ParallelParts = int(parts)
	}
	cfg.Upload.Resume, err = time.ParseDuration(*doc.Upload.Resume)
	if err != nil || cfg.Upload.Resume < minResume || cfg.Upload.Resume > maxResume {
		check("upload.resume", errors.New("must be a duration from 1h to 720h"))
	}

	cfg.Thumbnails.FFmpeg = *doc.Thumbnails.FFmpeg

	if raw := doc.Captcha; raw != nil {
		cfg.Captcha = &Captcha{Provider: *raw.Provider, SiteKey: *raw.SiteKey, SecretKey: Secret(*raw.SecretKey), Uploads: *raw.Uploads}
		if cfg.Captcha.Provider != Turnstile && cfg.Captcha.Provider != HCaptcha {
			check("captcha.provider", fmt.Errorf("must be %s or %s", Turnstile, HCaptcha))
		}
		for name, value := range map[string]string{"captcha.site_key": *raw.SiteKey, "captcha.secret_key": *raw.SecretKey} {
			if strings.TrimSpace(value) == "" {
				check(name, errors.New("must not be empty"))
			}
		}
		if cfg.Captcha.Uploads < 1 || cfg.Captcha.Uploads > maxUploads {
			check("captcha.uploads", fmt.Errorf("must be from 1 to %d", maxUploads))
		}
	}

	if raw := doc.ClamAV; raw != nil {
		cfg.ClamAV = &ClamAV{MinSize: *raw.MinSize * mebibyte, MaxSize: *raw.MaxSize * mebibyte}
		cfg.ClamAV.Network, cfg.ClamAV.Address, err = parseSocket(*raw.URL)
		check("clamav.url", err)
		if *raw.MaxSize < 1 || *raw.MaxSize > maxScanSize {
			check("clamav.max_size", fmt.Errorf("must be from 1 to %d", maxScanSize))
		}
		if *raw.MinSize < 0 || *raw.MinSize > *raw.MaxSize {
			check("clamav.min_size", errors.New("must be from 0 to clamav.max_size"))
		}
	}

	for i := range doc.Storages {
		raw := doc.Storages[i]
		storage := Storage{Name: *raw.Name, Type: *raw.Type, Path: *raw.Path, URLPath: strings.TrimSuffix(*raw.URLPath, "/")}
		check(fmt.Sprintf("storages[%d]", i), checkStorage(&storage, cfg.Storages))
		cfg.Storages = append(cfg.Storages, storage)
	}
	if len(errs) == 0 {
		errs = append(errs, checkOverlap(cfg))
	}
	return cfg, errors.Join(errs...)
}

// ParseKey reads a base64 key of 32 bytes.
func ParseKey(text string) (Key, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(key) != keySize {
		return nil, fmt.Errorf("must be a base64 key of %d bytes", keySize)
	}
	return key, nil
}

func parseAddress(text string) (Address, error) {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Address{}, errors.New("must be an address that starts with https://")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return Address{}, errors.New("must only have a domain and a path")
	}
	trimmed := strings.TrimSuffix(u.Path, "/")
	if !urlPath.MatchString(trimmed) {
		return Address{}, errors.New("the path can only have letters, digits, dashes, underscores and slashes")
	}
	if u.Scheme == "http" && !isLocal(u.Hostname()) {
		return Address{}, errors.New("must use https, except on localhost")
	}
	return Address{Scheme: u.Scheme, Host: NormalizeHost(u.Scheme, u.Host), Path: trimmed}, nil
}

// parseSocket returns the network and the address of a socket.
func parseSocket(text string) (network, address string, err error) {
	u, err := url.Parse(text)
	if err == nil && u.User == nil && u.RawQuery == "" && u.Fragment == "" {
		switch {
		case u.Scheme == "unix" && u.Host == "" && len(u.Path) > 1:
			return u.Scheme, u.Path, nil
		case u.Scheme == "tcp" && u.Hostname() != "" && u.Port() != "" && u.Path == "":
			return u.Scheme, u.Host, nil
		}
	}
	return "", "", errors.New("must be an address such as unix:///run/clamav/clamd.sock or tcp://127.0.0.1:3310")
}

func isLocal(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// NormalizeHost lowers a host and removes the default port of the scheme.
func NormalizeHost(scheme, host string) string {
	host = strings.ToLower(host)
	switch scheme {
	case "http":
		return strings.TrimSuffix(host, ":80")
	case "https":
		return strings.TrimSuffix(host, ":443")
	default:
		return host
	}
}

func parsePrefixes(list []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(list))
	for _, text := range list {
		if ip, err := netip.ParseAddr(text); err == nil {
			ip = ip.Unmap() // the address of a request is compared in this form
			prefixes = append(prefixes, netip.PrefixFrom(ip, ip.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(text)
		if err != nil || prefix.Addr().Is4In6() { // a range in this form would never match
			return nil, errors.New("must be a list of IP addresses or ranges")
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func parseLevel(text string) (slog.Level, error) {
	switch text {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("must be debug, info, warn or error")
	}
}

func checkScheme(text string, schemes ...string) error {
	for _, scheme := range schemes {
		if strings.HasPrefix(text, scheme+"://") {
			return nil
		}
	}
	return fmt.Errorf("must start with %s://", strings.Join(schemes, ":// or "))
}

func checkStorage(storage *Storage, others []Storage) error {
	if !storageName.MatchString(storage.Name) {
		return errors.New("name must have 1 to 32 lowercase letters, digits, dashes or underscores")
	}
	if storage.Type != "local" {
		return errors.New("type must be local")
	}
	if !urlPath.MatchString(storage.URLPath) {
		return errors.New("url_path must start with a slash and only have letters, digits, dashes and underscores")
	}
	absolute, err := filepath.Abs(storage.Path)
	if err != nil || storage.Path == "" {
		return errors.New("path must be a folder")
	}
	storage.Path = absolute
	folder := resolve(absolute)
	for _, other := range others {
		switch {
		case other.Name == storage.Name:
			return errors.New("name is already used by another storage")
		case other.URLPath == storage.URLPath:
			return errors.New("url_path is already used by another storage")
		case isInside(folder, resolve(other.Path)) || isInside(resolve(other.Path), folder):
			return errors.New("path cannot be inside the path of another storage")
		}
	}
	return nil
}

// resolve follows the symbolic links of a folder. The last parts of its path may not exist yet.
func resolve(folder string) string {
	if target, err := filepath.EvalSymlinks(folder); err == nil {
		return target
	}
	parent := filepath.Dir(folder)
	if parent == folder {
		return folder
	}
	return filepath.Join(resolve(parent), filepath.Base(folder))
}

func isInside(child, parent string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// checkOverlap refuses an address that two parts of dxd would use. A storage can have the address of the files.
func checkOverlap(cfg *Config) error {
	type user struct {
		name    string
		address Address
	}
	users := []user{{"files.url", cfg.Files}}
	for _, storage := range cfg.Storages {
		users = append(users, user{fmt.Sprintf("the address of the storage %q", storage.Name), cfg.Files.inside(storage.URLPath)})
	}
	for _, next := range []user{{"site.url", cfg.Site}, {"api.url", cfg.API}, {"private.url", cfg.Private}} {
		for _, other := range users {
			if next.address == other.address {
				return fmt.Errorf("%s: must be different from %s", next.name, other.name)
			}
		}
		users = append(users, next)
	}
	return nil
}

// Package server builds dxd from its config and runs it.
package server

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/album"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/captcha"
	"github.com/retouching/dxd.moe/internal/clamav"
	"github.com/retouching/dxd.moe/internal/cleanup"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/httpapi"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/site"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/thumbnail"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/internal/upload"
	"github.com/retouching/dxd.moe/web"
)

const (
	headerTimeout   = 10 * time.Second
	idleTimeout     = 2 * time.Minute
	shutdownTimeout = 30 * time.Second

	lockInterval = 10 * time.Second
	lockTimeout  = 5 * time.Second
)

// Errors that stop dxd from starting.
var (
	ErrWrongMasterKey = errors.New("the master key of the config is not the one used by the files")
	ErrKeyChange      = errors.New(`a change of the master key is not finished, run "dxd keys rotate" again`)
	ErrStorageEmpty   = errors.New("the storage has files but its folder is empty, check that its disk is mounted")
)

// Options are the choices that do not come from the config.
type Options struct {
	Version string
	Log     *slog.Logger
	Now     func() time.Time
	// Hashing are the costs of Argon2id.
	Hashing password.Params
	// CaptchaAddress replaces the address of the captcha provider, for tests.
	CaptchaAddress string
	// Website replaces the built site, for tests: it is not there before "pnpm build".
	Website fs.FS
	// ScanWait replaces how long the end of an upload waits for the antivirus, for tests.
	ScanWait time.Duration
}

// Accounts gives access to the accounts, for commands and for the server.
type Accounts struct {
	Auth     *auth.Service
	Accounts *account.Service

	config     *config.Config
	options    Options
	db         *database.DB
	cache      *cache.Cache
	storages   *storage.Set
	key        *fileformat.MasterKey
	signer     *token.Signer
	hasher     *password.Hasher
	site       *site.Service
	files      *files.Service
	uploads    *upload.Service
	thumbnails *thumbnail.Service
	captcha    *captcha.Checker // nil without a captcha
	scanner    *clamav.Scanner  // nil without an antivirus
	closers    []func() error
}

// OpenAccounts connects to the database and checks the master key.
func OpenAccounts(ctx context.Context, settings *config.Config, options Options) (*Accounts, error) {
	// Commands do not share counters with the server.
	return open(ctx, settings, options, "memory://")
}

func open(ctx context.Context, settings *config.Config, options Options, cacheURL string) (_ *Accounts, err error) {
	a := &Accounts{config: settings, options: options, hasher: password.NewHasher(options.Hashing)}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.Close())
		}
	}()
	if a.key, err = fileformat.NewMasterKey(settings.MasterKey); err != nil {
		return nil, err
	}
	secrets, err := auth.NewSecrets(settings.MasterKey)
	if err != nil {
		return nil, err
	}
	if a.signer, err = token.NewSigner(settings.TokenKey, settings.API.String(), options.Now); err != nil {
		return nil, err
	}
	if a.db, err = database.Open(ctx, settings.Database.Reveal(), settings.MasterKey, options.Log); err != nil {
		return nil, wrongKey(err)
	}
	a.closers = append(a.closers, a.db.Close)
	if err := a.db.CheckVersion(ctx); err != nil {
		return nil, err
	}
	if err := a.checkMasterKey(ctx); err != nil {
		return nil, err
	}
	if a.cache, err = cache.Open(ctx, cacheURL, options.Log, options.Now); err != nil {
		return nil, err
	}
	a.closers = append(a.closers, a.cache.Close)
	if a.storages, err = storage.Open(settings.Storages); err != nil {
		return nil, err
	}
	a.closers = append(a.closers, a.storages.Close)

	a.site = site.New(site.Options{Database: a.db, Cache: a.cache, Storages: a.storages, Version: options.Version, Log: options.Log, Now: options.Now})
	a.files = files.New(files.Options{
		Database: a.db, Settings: a.site, Storages: a.storages, Cache: a.cache, Hasher: a.hasher, Key: a.key, Log: options.Log,
		Now: options.Now,
	})
	a.thumbnails = thumbnail.New(thumbnail.Options{Store: a.db, Storages: a.storages, Key: a.key, FFmpeg: settings.Thumbnails.FFmpeg, Log: options.Log, Now: options.Now})
	if settings.Captcha != nil {
		a.captcha = captcha.New(captcha.Options{
			Settings: *settings.Captcha, Session: auth.AnonymousLifetime, Address: options.CaptchaAddress, Cache: a.cache, Signer: a.signer,
		})
	}
	if settings.ClamAV != nil {
		a.scanner = clamav.New(*settings.ClamAV)
	}
	a.uploads = upload.New(upload.Options{
		Database: a.db, Files: a.files, Thumbnails: a.thumbnails, Captchas: a.captcha, Scanner: a.scanner, Cache: a.cache, Storages: a.storages, Signer: a.signer, Hasher: a.hasher, Key: a.key, Settings: a.site,
		Config: settings.Upload, Site: settings.Site, Log: options.Log, Now: options.Now, ScanWait: options.ScanWait,
	})
	a.closers = append(a.closers, a.uploads.Close)
	a.Accounts = account.New(account.Options{
		Database: a.db, Cache: a.cache, Hasher: a.hasher, Settings: a.site, Uploads: a.uploads, Files: a.files, Site: settings.Site, Now: options.Now,
	})
	a.Auth, err = auth.New(ctx, auth.Options{
		Database: a.db, Cache: a.cache, Signer: a.signer, Hasher: a.hasher, Secrets: secrets, Site: settings.Site, API: settings.API,
		Log: options.Log, Now: options.Now,
	})
	return a, err
}

// Close releases everything, the last opened first.
func (a *Accounts) Close() error {
	var errs []error
	for i := len(a.closers) - 1; i >= 0; i-- {
		errs = append(errs, a.closers[i]())
	}
	a.closers = nil
	return errors.Join(errs...)
}

// EncryptDatabase encrypts the SQLite file of a version of dxd that did not do it. It tells whether there was something to encrypt.
func EncryptDatabase(ctx context.Context, settings *config.Config) (done bool, err error) {
	key, err := fileformat.NewMasterKey(settings.MasterKey)
	if err != nil {
		return false, err
	}
	done, err = database.Encrypt(ctx, settings.Database.Reveal(), settings.MasterKey, keyID(key))
	return done, wrongKey(err)
}

// wrongKey adds ErrWrongMasterKey to the error of an SQLite file that the master key does not open.
func wrongKey(err error) error {
	if errors.Is(err, database.ErrKey) {
		return fmt.Errorf("%w: %w", ErrWrongMasterKey, err)
	}
	return err
}

func keyID(key *fileformat.MasterKey) string {
	id := key.ID()
	return hex.EncodeToString(id[:])
}

// checkMasterKey compares the master key with the one of the site. A new site takes the key of its first start.
func (a *Accounts) checkMasterKey(ctx context.Context) error {
	settings, err := a.db.Settings(ctx)
	if err != nil {
		return err
	}
	switch {
	case settings.NextMasterKeyID != "":
		return ErrKeyChange
	case settings.MasterKeyID == "":
		return a.db.SetMasterKeyID(ctx, keyID(a.key))
	case settings.MasterKeyID != keyID(a.key):
		return ErrWrongMasterKey
	}
	return nil
}

type worker interface {
	// Run works until the context ends.
	Run(ctx context.Context)
}

// Server is a running dxd.
type Server struct {
	accounts   *Accounts
	handler    http.Handler
	background []worker
	lock       interface {
		Check(ctx context.Context) error
	}
}

// Open prepares the server. It refuses to start next to another one, unless both use the same Postgres, Redis and storages.
func Open(ctx context.Context, settings *config.Config, options Options) (_ *Server, err error) {
	a, err := open(ctx, settings, options, settings.Cache.Reveal())
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.Close())
		}
	}()
	if err := a.thumbnails.Check(ctx); err != nil {
		return nil, fmt.Errorf("thumbnails.ffmpeg: %w", err)
	}
	if a.scanner != nil {
		// clamd can take a minute to read its signatures. Everything else works in the meantime.
		if err := a.scanner.Check(ctx); err != nil {
			options.Log.ErrorContext(ctx, "the antivirus does not answer, the files to scan are refused until it does", slog.Any("error", err))
		}
	}
	group, err := a.lockGroup(ctx)
	if err != nil {
		return nil, err
	}
	lock, err := a.db.LockServer(ctx, group)
	if errors.Is(err, database.ErrLocked) {
		return nil, fmt.Errorf("%w: several servers need Postgres, Redis and, with a local storage, the same machine and folder", err)
	}
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, func() error { lock.Release(); return nil })
	if err := a.syncStorages(ctx); err != nil {
		return nil, err
	}
	downloads := download.New(download.Options{
		Storages: a.storages, Key: a.key, Signer: a.signer, Cache: a.cache, Hasher: a.hasher, Now: options.Now,
	})
	albums := album.New(album.Options{Database: a.db, Cache: a.cache, Signer: a.signer, Hasher: a.hasher, Now: options.Now})
	background := cleanup.New(a.db, a.files, a.uploads, a.Accounts, options.Log, options.Now)
	website := options.Website
	if website == nil {
		if website, err = web.Files(); err != nil {
			return nil, err
		}
	}
	handler, err := httpapi.New(ctx, httpapi.Options{
		Config: settings, Website: website, Signer: a.signer, Cache: a.cache, Site: a.site, Auth: a.Auth, Accounts: a.Accounts, Files: a.files, Albums: albums,
		Uploads: a.uploads, Downloads: downloads, Captcha: a.captcha, Wake: background.Wake, Log: options.Log, Now: options.Now,
	})
	if err != nil {
		return nil, err
	}
	return &Server{accounts: a, handler: handler, background: []worker{background, a.thumbnails}, lock: lock}, nil
}

// lockGroup names the servers that can run together. It is empty for a server that must be alone.
func (a *Accounts) lockGroup(ctx context.Context) (string, error) {
	if !a.cache.Shared() {
		return "", nil
	}
	place, err := a.storages.Place(ctx)
	return "storages:\n" + place, err
}

func (a *Accounts) syncStorages(ctx context.Context) error {
	configured := make([]database.Storage, len(a.config.Storages))
	for i, place := range a.config.Storages {
		configured[i] = database.Storage{Name: place.Name, URLPath: place.URLPath, Enabled: true}
	}
	if err := a.db.SyncStorages(ctx, configured); err != nil {
		return err
	}
	known, err := a.db.Storages(ctx)
	if err != nil {
		return err
	}
	for i := range known {
		place, err := a.storages.Get(known[i].Name)
		if err != nil {
			if known[i].Used > 0 {
				a.options.Log.WarnContext(ctx, "storage with files missing from the config", slog.String("storage", known[i].Name))
			}
			continue
		}
		empty, err := place.Empty(ctx)
		if err != nil {
			return fmt.Errorf("storage %q: %w", place.Name, err)
		}
		if empty && known[i].Used > 0 {
			return fmt.Errorf("storage %q: %w", place.Name, ErrStorageEmpty)
		}
	}
	return nil
}

// Close releases everything.
func (s *Server) Close() error { return s.accounts.Close() }

func (s *Server) httpServer() *http.Server {
	return &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: headerTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(s.accounts.options.Log.Handler(), slog.LevelWarn),
	}
}

// keepLock checks the lock of the database until the context ends. It returns an error once another process has the lock.
func (s *Server) keepLock(ctx context.Context) error {
	log := s.accounts.options.Log
	ticker := time.NewTicker(lockInterval)
	defer ticker.Stop()
	for lost := false; ; {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		limited, cancel := context.WithTimeout(ctx, lockTimeout)
		err := s.lock.Check(limited)
		cancel()
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, database.ErrLocked):
			return err
		case err != nil && !lost:
			log.ErrorContext(ctx, "database lock lost, trying to take it again", slog.Any("error", err))
		case err == nil && lost:
			log.InfoContext(ctx, "database lock taken again")
		}
		lost = err != nil
	}
}

// Run answers requests on this listener until the context ends, then lets the running ones finish.
// It also stops if another process took the lock of the database.
func (s *Server) Run(ctx context.Context, listener net.Listener) error {
	log := s.accounts.options.Log
	server := s.httpServer()
	background, stop := context.WithCancel(ctx)
	var group sync.WaitGroup
	defer group.Wait()
	defer stop()
	for _, worker := range s.background {
		group.Go(func() { worker.Run(background) })
	}

	failed := make(chan error, 1)
	group.Go(func() { failed <- server.Serve(listener) })
	locked := make(chan error, 1)
	group.Go(func() { locked <- s.keepLock(background) })
	settings := s.accounts.config
	log.InfoContext(ctx, "dxd started", slog.String("site", settings.Site.String()), slog.String("api", settings.API.String()),
		slog.String("files", settings.Files.String()), slog.String("private", settings.Private.String()), slog.String("listen", listener.Addr().String()), slog.String("version", s.accounts.options.Version))
	var reason error
	select {
	case err := <-failed:
		return err
	case reason = <-locked:
		stop()
	case <-ctx.Done():
	}
	log.InfoContext(ctx, "dxd is stopping")
	limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(limited); err != nil {
		// A transfer took too long. Unfinished uploads can resume after the restart.
		log.WarnContext(ctx, "transfers interrupted", slog.Any("error", err))
		return errors.Join(reason, server.Close())
	}
	return reason
}

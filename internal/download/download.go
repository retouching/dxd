// Package download opens stored files and checks the tokens of private ones. It never uses the database.
package download

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/token"
)

// Errors of downloads.
var (
	ErrNotFound      = errors.New("file not found")
	ErrTokenRequired = errors.New("no valid download token")
	ErrWrongPassword = errors.New("wrong file password")
)

// Lifetimes of a download token.
const (
	IdleLifetime = 5 * time.Minute
	MaxLifetime  = 6 * time.Hour
)

// touchInterval is how often a running transfer counts as a use of its token.
const touchInterval = time.Minute

// Service opens files.
type Service struct {
	storages *storage.Set
	key      *fileformat.MasterKey
	signer   *token.Signer
	cache    *cache.Cache
	hasher   *password.Hasher
	now      func() time.Time
}

// Options are the parts that a Service needs.
type Options struct {
	Storages *storage.Set
	Key      *fileformat.MasterKey
	Signer   *token.Signer
	Cache    *cache.Cache
	Hasher   *password.Hasher
	Now      func() time.Time
}

// New returns a service.
func New(options Options) *Service {
	return &Service{
		storages: options.Storages, key: options.Key, signer: options.Signer, cache: options.Cache, hasher: options.Hasher, now: options.Now,
	}
}

// File is a file that exists and has not expired.
type File struct {
	ID string
	fileformat.Metadata

	Private   bool
	ExpiresAt int64  // 0 for a permanent file
	Storage   string // name

	place *storage.Storage
	meta  *fileformat.Meta
}

// Find returns the file of an address, from its path inside the file address such as /b/k2m9x4qd7a.png.
func (s *Service) Find(ctx context.Context, path string) (*File, error) {
	place, name := s.locate(path)
	id, extension, dotted := strings.Cut(name, ".")
	if place == nil || !fileformat.ValidID(id) || (dotted && extension == "") {
		return nil, ErrNotFound
	}
	file, err := s.read(ctx, place, id)
	if err != nil {
		return nil, err
	}
	if file.Extension != extension {
		return nil, ErrNotFound
	}
	return file, nil
}

// FindByID returns the file with this ID, in any storage.
func (s *Service) FindByID(ctx context.Context, id string) (*File, error) {
	if !fileformat.ValidID(id) {
		return nil, ErrNotFound
	}
	var failures []error
	for _, place := range s.storages.All() {
		file, err := s.read(ctx, place, id)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, ErrNotFound) {
			failures = append(failures, err) // another storage can have the file
		}
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return nil, ErrNotFound
}

func (s *Service) read(ctx context.Context, place *storage.Storage, id string) (*File, error) {
	object, err := place.ReadMeta(ctx, id)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	meta, err := s.key.DecodeMeta(id, object)
	if err != nil {
		return nil, err
	}
	if meta.Expired(s.now().Unix()) {
		return nil, ErrNotFound
	}
	return &File{
		ID: id, Metadata: meta.Metadata, Private: meta.Visibility == fileformat.Private, ExpiresAt: meta.ExpiresAt, Storage: place.Name,
		place: place, meta: meta,
	}, nil
}

// locate returns the storage with the longest matching URL path, and the rest of the path.
func (s *Service) locate(path string) (found *storage.Storage, name string) {
	for _, place := range s.storages.All() {
		prefix := strings.TrimSuffix(place.URLPath, "/") + "/"
		rest, matches := strings.CutPrefix(path, prefix)
		if matches && !strings.Contains(rest, "/") && (found == nil || len(place.URLPath) > len(found.URLPath)) {
			found, name = place, rest
		}
	}
	return found, name
}

// Token is a download token.
type Token struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// NewToken checks the password of a private file and returns a token for this file and this address.
func (s *Service) NewToken(ctx context.Context, file *File, address netip.Addr, text string) (*Token, error) {
	if !file.Private {
		return nil, ErrNotFound
	}
	var key fileformat.FileKey
	err := password.Try(ctx, s.cache, s.signer.ClientKey(address), func() error {
		passwordKey, err := s.hasher.Key(ctx, text, file.meta.PasswordSalt[:])
		if err != nil {
			return err
		}
		key, err = file.meta.PrivateKey(passwordKey)
		return err
	})
	if errors.Is(err, fileformat.ErrPassword) {
		return nil, ErrWrongPassword
	}
	if err != nil {
		return nil, err
	}
	signed, err := s.signer.Sign(token.Download, token.Claims{
		RegisteredClaims: jwt.RegisteredClaims{Subject: file.ID}, Address: s.addressKey(address), FileKey: s.signer.SealFileKey(file.ID, key[:]),
		Lock: s.lockOf(file),
	}, MaxLifetime)
	if err != nil {
		return nil, err
	}
	return &Token{Token: signed, ExpiresAt: s.now().Add(IdleLifetime).Unix()}, nil
}

func (s *Service) addressKey(address netip.Addr) string {
	return s.signer.Fingerprint("download", address.Unmap().WithZone("").String())
}

// lockOf identifies the password of a file. A new password has a new salt, even when its text is the same.
func (s *Service) lockOf(file *File) string {
	return s.signer.Fingerprint("file-lock", string(file.meta.PasswordSalt[:]))
}

// Open returns the plain content of a file. A private file needs a token.
func (s *Service) Open(ctx context.Context, file *File, address netip.Addr, text string) (*Content, error) {
	key, touch, err := s.fileKey(ctx, file, address, text)
	if err != nil {
		return nil, err
	}
	object, err := file.place.Read(ctx, file.ID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	reader, err := fileformat.NewReader(object, key, file.Size)
	if err != nil {
		return nil, errors.Join(err, object.Close())
	}
	return &Content{Reader: reader, object: object, touch: touch, now: s.now, touched: s.now()}, nil
}

// Thumbnail returns the small image of a file, or ErrNotFound when it has none. A private file needs a token, as for its content.
func (s *Service) Thumbnail(ctx context.Context, file *File, address netip.Addr, text string) ([]byte, error) {
	key, _, err := s.fileKey(ctx, file, address, text)
	if err != nil {
		return nil, err
	}
	object, err := file.place.ReadThumbnail(ctx, file.ID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return fileformat.DecodeThumbnail(file.ID, key, object)
}

// HasThumbnail tells whether a file has a thumbnail.
func (*Service) HasThumbnail(ctx context.Context, file *File) (bool, error) {
	_, err := file.place.ReadThumbnail(ctx, file.ID)
	if errors.Is(err, storage.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// fileKey returns the key of a file, with a function that keeps its token alive. A public file has no token.
func (s *Service) fileKey(ctx context.Context, file *File, address netip.Addr, text string) (key fileformat.FileKey, touch func(), err error) {
	if file.Private {
		return s.useToken(ctx, file, address, text)
	}
	key, err = file.meta.PublicKey()
	return key, func() {}, err
}

// useToken checks a token and returns the key it holds, with a function that keeps it alive.
func (s *Service) useToken(ctx context.Context, file *File, address netip.Addr, text string) (key fileformat.FileKey, touch func(), err error) {
	claims, err := s.signer.Parse(token.Download, text)
	if err != nil || claims.Subject != file.ID || claims.Address != s.addressKey(address) || claims.Lock != s.lockOf(file) {
		return key, nil, ErrTokenRequired
	}
	lastUse := "download:" + s.signer.Fingerprint("download-use", claims.ID)
	if _, recent := s.cache.Get(ctx, lastUse); !recent && s.now().Sub(claims.IssuedAt.Time) >= IdleLifetime {
		return key, nil, ErrTokenRequired
	}
	raw, err := s.signer.OpenFileKey(file.ID, claims.FileKey)
	if err != nil || len(raw) != len(key) {
		return key, nil, ErrTokenRequired
	}
	copy(key[:], raw)
	touch = func() { s.cache.Set(context.WithoutCancel(ctx), lastUse, []byte{1}, IdleLifetime) }
	touch()
	return key, touch, nil
}

// Content is the plain content of an open file.
type Content struct {
	*fileformat.Reader

	object  io.Closer
	touch   func()
	now     func() time.Time
	touched time.Time
}

// Read decrypts the next bytes. A running transfer counts as a use of its token.
func (c *Content) Read(p []byte) (int, error) {
	if now := c.now(); now.Sub(c.touched) >= touchInterval {
		c.touched = now
		c.touch()
	}
	return c.Reader.Read(p)
}

// Close releases the file.
func (c *Content) Close() error { return c.object.Close() }

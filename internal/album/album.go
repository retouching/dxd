// Package album groups the multimedia files of an account in albums, public or protected by a password.
package album

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/internal/upload"
)

// Errors of albums.
var (
	ErrNotFound         = errors.New("album not found")
	ErrFileNotFound     = errors.New("file not found")
	ErrNotMedia         = database.ErrNotMedia
	ErrFull             = database.ErrAlbumFull
	ErrTooMany          = database.ErrTooManyAlbums
	ErrPasswordRequired = errors.New("no valid album token")
	ErrWrongPassword    = errors.New("wrong album password")
)

const (
	// MaxAlbums is the most albums of one account.
	MaxAlbums = 1000
	// MaxFiles is the most files of one album.
	MaxFiles = 1000
	// MaxName is the longest name of an album, in characters.
	MaxName = 100

	// TokenLifetime is how long the token of a private album works.
	TokenLifetime = 6 * time.Hour
)

// ValidName tells whether an album can have this name: 1 to 100 characters, with something to read, and without control
// characters or characters that change the direction of the text.
func ValidName(name string) bool {
	return utf8.ValidString(name) && utf8.RuneCountInString(name) <= MaxName && strings.TrimSpace(name) != "" &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || upload.ChangesDirection(r) })
}

// Service manages albums.
type Service struct {
	db     *database.DB
	cache  *cache.Cache
	signer *token.Signer
	hasher *password.Hasher
	now    func() time.Time
}

// Options are the parts that a Service needs.
type Options struct {
	Database *database.DB
	Cache    *cache.Cache
	Signer   *token.Signer
	Hasher   *password.Hasher
	Now      func() time.Time
}

// New returns a service.
func New(options Options) *Service {
	return &Service{db: options.Database, cache: options.Cache, signer: options.Signer, hasher: options.Hasher, now: options.Now}
}

// Create adds an album to an account. A nil password makes it public. The client identifies the person in the request limits.
func (s *Service) Create(ctx context.Context, client, accountID, name string, text *string) (*database.Album, error) {
	hash, err := s.hash(ctx, client, text)
	if err != nil {
		return nil, err
	}
	album := &database.Album{AccountID: accountID, Name: name, PasswordHash: hash, CreatedAt: s.now().Unix()}
	for {
		album.ID = fileformat.NewID() // an album is as hard to guess as a file
		if err := s.db.CreateAlbum(ctx, album, MaxAlbums); !errors.Is(err, database.ErrDuplicate) {
			return album, missing(err)
		}
	}
}

func (s *Service) hash(ctx context.Context, client string, text *string) (*string, error) {
	if text == nil {
		return nil, nil // a public album has no hash
	}
	if err := password.Count(ctx, s.cache, client); err != nil {
		return nil, err
	}
	hash, err := s.hasher.HashAlbum(ctx, *text)
	return &hash, err
}

func missing(err error) error {
	switch {
	case errors.Is(err, database.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, database.ErrFileMissing):
		return ErrFileNotFound
	}
	return err
}

// List returns a page of the albums of an account, or of everyone with an empty ID, and their number.
func (s *Service) List(ctx context.Context, accountID string, page database.Page) ([]database.Album, int64, error) {
	return s.db.Albums(ctx, accountID, page, s.now().Unix())
}

// Owners returns the usernames of the accounts that have these albums, by account ID.
func (s *Service) Owners(ctx context.Context, albums []database.Album) (map[string]string, error) {
	ids := []string{}
	for i := range albums {
		if !slices.Contains(ids, albums[i].AccountID) {
			ids = append(ids, albums[i].AccountID)
		}
	}
	return s.db.Usernames(ctx, ids)
}

// Contents is an album with a page of its files.
type Contents struct {
	Album *database.Album
	Files []database.File
	Total int64
}

func (s *Service) contents(ctx context.Context, album *database.Album, page database.Page) (*Contents, error) {
	files, total, err := s.db.AlbumFiles(ctx, album.ID, page, s.now().Unix())
	if err != nil {
		return nil, err
	}
	return &Contents{Album: album, Files: files, Total: total}, nil
}

func (s *Service) find(ctx context.Context, id string) (*database.Album, error) {
	if !fileformat.ValidID(id) {
		return nil, ErrNotFound
	}
	album, err := s.db.Album(ctx, id, s.now().Unix())
	return album, missing(err)
}

func (s *Service) owned(ctx context.Context, accountID, id string) (*database.Album, error) {
	album, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if album.AccountID != accountID {
		return nil, ErrNotFound
	}
	return album, nil
}

// OpenOwn returns an album of this account, which needs no password.
func (s *Service) OpenOwn(ctx context.Context, accountID, id string, page database.Page) (*Contents, error) {
	album, err := s.owned(ctx, accountID, id)
	if err != nil {
		return nil, err
	}
	return s.contents(ctx, album, page)
}

// Open returns the album of anyone. A private one needs a token.
func (s *Service) Open(ctx context.Context, id, text string, page database.Page) (*Contents, error) {
	album, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if album.PasswordHash != nil {
		claims, err := s.signer.Parse(token.Album, text)
		if err != nil || claims.Subject != album.ID || claims.Lock != s.lockOf(album) {
			return nil, ErrPasswordRequired
		}
	}
	return s.contents(ctx, album, page)
}

// lockOf identifies the password of a private album. A new password has a new salt, so a new hash.
func (s *Service) lockOf(album *database.Album) string {
	return s.signer.Fingerprint("album-lock", *album.PasswordHash)
}

// Token opens a private album.
type Token struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// NewToken checks the password of a private album and returns a token for this album.
func (s *Service) NewToken(ctx context.Context, client, id, text string) (*Token, error) {
	album, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if album.PasswordHash == nil {
		return nil, ErrNotFound
	}
	err = password.Try(ctx, s.cache, client, func() error {
		match, err := s.hasher.VerifyAlbum(ctx, *album.PasswordHash, text)
		if err == nil && !match {
			return ErrWrongPassword
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	signed, err := s.signer.Sign(token.Album, token.Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: album.ID}, Lock: s.lockOf(album)}, TokenLifetime)
	if err != nil {
		return nil, err
	}
	return &Token{Token: signed, ExpiresAt: s.now().Add(TokenLifetime).Unix()}, nil
}

// Change holds the new values of an album. A nil name keeps the current one.
type Change struct {
	Name        *string
	SetPassword bool    // false keeps the current password
	Password    *string // nil makes the album public
}

// Update changes the name or the password of an album of this account.
func (s *Service) Update(ctx context.Context, client, accountID, id string, change Change) (*database.Album, error) {
	if _, err := s.owned(ctx, accountID, id); err != nil {
		return nil, err
	}
	hash, err := s.hash(ctx, client, change.Password)
	if err != nil {
		return nil, err
	}
	err = s.db.UpdateAlbum(ctx, accountID, id, database.AlbumChange{Name: change.Name, SetPassword: change.SetPassword, PasswordHash: hash})
	if err != nil {
		return nil, missing(err)
	}
	return s.owned(ctx, accountID, id)
}

// Delete deletes an album of this account. Its files stay.
func (s *Service) Delete(ctx context.Context, accountID, id string) error {
	if !fileformat.ValidID(id) {
		return ErrNotFound
	}
	return missing(s.db.DeleteAlbum(ctx, accountID, id))
}

// DeleteAny deletes an album of anyone. Its files stay.
func (s *Service) DeleteAny(ctx context.Context, id string) error {
	return s.Delete(ctx, "", id)
}

// AddFiles adds files of this account at the end of one of its albums, all or none. Those already there keep their place.
func (s *Service) AddFiles(ctx context.Context, accountID, id string, files []string) (*database.Album, error) {
	if !fileformat.ValidID(id) {
		return nil, ErrNotFound
	}
	different := make([]string, 0, len(files))
	for _, file := range files {
		if !fileformat.ValidID(file) {
			return nil, ErrFileNotFound
		}
		if !slices.Contains(different, file) {
			different = append(different, file)
		}
	}
	if err := s.db.AddAlbumFiles(ctx, accountID, id, different, MaxFiles); err != nil {
		return nil, missing(err)
	}
	return s.owned(ctx, accountID, id)
}

// RemoveFile takes a file out of an album of this account. The file itself stays.
func (s *Service) RemoveFile(ctx context.Context, accountID, id, file string) error {
	if !fileformat.ValidID(id) || !fileformat.ValidID(file) {
		return ErrFileNotFound
	}
	err := s.db.RemoveAlbumFile(ctx, accountID, id, file)
	if errors.Is(err, database.ErrNotFound) {
		return ErrFileNotFound
	}
	return err
}

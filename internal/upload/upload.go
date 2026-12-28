// Package upload receives files in parts or in one request, and checks limits and file types.
package upload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/keylock"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/token"
)

// Errors of uploads.
var (
	ErrAnonymousDisabled  = errors.New("anonymous uploads are turned off")
	ErrPermanentDisabled  = errors.New("permanent files are not allowed")
	ErrTypeBlocked        = errors.New("file type blocked")
	ErrInfected           = errors.New("threat found in the file")
	ErrScanning           = errors.New("the antivirus still reads the file")
	ErrStorageFull        = database.ErrStorageFull
	ErrStorageUnavailable = errors.New("no storage answers")
	ErrRefused            = errors.New("upload token refused")
	ErrPartNumber         = errors.New("unknown part number")
	ErrPartSize           = errors.New("wrong part size")
)

type (
	// BlockedError is returned when an account or an IP address cannot upload.
	BlockedError = database.BlockedError
	// QuotaError is returned when an account has no storage left.
	QuotaError = database.QuotaError
)

// SizeError is returned when a file is over the size limit.
type SizeError struct {
	Limit int64
}

// Error describes the limit.
func (e *SizeError) Error() string { return fmt.Sprintf("file over %d bytes", e.Limit) }

// DurationError is returned when a file cannot stay online for this time.
type DurationError struct {
	Min, Max int64 // seconds
}

// Error describes the limits.
func (e *DurationError) Error() string {
	return fmt.Sprintf("duration not between %d and %d seconds", e.Min, e.Max)
}

// IncompleteError is returned when an upload ends without all its parts.
type IncompleteError struct {
	Missing []int64
}

// Error counts the missing parts.
func (e *IncompleteError) Error() string { return fmt.Sprintf("%d parts are missing", len(e.Missing)) }

// MinDuration is the shortest time a temporary file stays online, in seconds.
const MinDuration int64 = 24 * 60 * 60

// MaxSize is the size that no file can exceed, even without a limit. Sizes added to it still fit in 64 bits.
const MaxSize int64 = 1 << 60

const day = 24 * 60 * 60

type settings interface {
	// Settings returns the settings of the site.
	Settings(ctx context.Context) (*database.Settings, error)
}

type files interface {
	// UpdateMeta writes the name and the dates of the database into the meta object of a file.
	UpdateMeta(ctx context.Context, id string) (*database.File, error)
}

type thumbnails interface {
	// Makes tells whether files of this type can have a thumbnail.
	Makes(kind string) bool
	// Wake announces a new thumbnail to make.
	Wake()
}

type captchas interface {
	// CountUpload counts an anonymous upload of a client. It fails when this client must solve a captcha first.
	CountUpload(ctx context.Context, client string) error
}

// Service receives files.
type Service struct {
	db         *database.DB
	files      files
	thumbnails thumbnails
	captchas   captchas
	scanner    scanner
	cache      *cache.Cache
	storages   *storage.Set
	signer     *token.Signer
	hasher     *password.Hasher
	key        *fileformat.MasterKey
	settings   settings
	config     config.Upload
	site       config.Address
	log        *slog.Logger
	now        func() time.Time
	locks      keylock.Locks
	scans      scans
	scanWait   time.Duration
}

// Options are the parts that a Service needs.
type Options struct {
	Database   *database.DB
	Files      files
	Thumbnails thumbnails
	Captchas   captchas
	Scanner    scanner
	Cache      *cache.Cache
	Storages   *storage.Set
	Signer     *token.Signer
	Hasher     *password.Hasher
	Key        *fileformat.MasterKey
	Settings   settings
	Config     config.Upload
	Site       config.Address
	Log        *slog.Logger
	Now        func() time.Time
	ScanWait   time.Duration // replaces how long the end of an upload waits for the antivirus, for tests
}

// New returns a service.
func New(options Options) *Service {
	if options.ScanWait == 0 {
		options.ScanWait = scanWait
	}
	return &Service{
		db: options.Database, files: options.Files, thumbnails: options.Thumbnails, captchas: options.Captchas, scanner: options.Scanner, cache: options.Cache, storages: options.Storages, signer: options.Signer, hasher: options.Hasher, key: options.Key,
		settings: options.Settings, config: options.Config, site: options.Site, log: options.Log, now: options.Now, scanWait: options.ScanWait,
	}
}

// Sender is the person who uploads a file.
type Sender struct {
	Account *database.Account // nil for an anonymous upload
	Address netip.Addr        // used for anonymous uploads only
	// Deletable gives a deletion link with the file.
	Deletable bool
}

// Request describes a file to upload.
type Request struct {
	Name     string
	Size     int64
	Private  bool
	Password string
	Duration *int64 // seconds, nil for a permanent file
	// RemoveMetadata removes what the file tells about its author. Otherwise, the file is stored exactly as it was sent.
	RemoveMetadata bool
}

// Started tells how to send the parts of a file.
type Started struct {
	ID            string `json:"id"`
	Token         string `json:"upload_token"`
	PartSize      int64  `json:"part_size"`
	PartCount     int64  `json:"part_count"`
	ParallelParts int    `json:"parallel_parts"`
	ExpiresAt     int64  `json:"expires_at"`
}

// Result is a stored file. The deletion URL is empty when its sender did not need one.
type Result struct {
	File        *database.File
	DeletionURL string
}

// Limits are the limits of a kind of account. A nil size means no limit.
type Limits struct {
	MaxSize     *int64 `json:"max_size"`
	MinDuration int64  `json:"min_duration"`
	MaxDuration int64  `json:"max_duration"`
	Permanent   bool   `json:"permanent"`
}

// LimitsOf returns the limits of an account, or of anonymous uploads with nil.
func LimitsOf(account *database.Account, current *database.Settings) Limits {
	switch {
	case account == nil:
		return Limits{MaxSize: current.AnonymousMaxSize, MinDuration: MinDuration, MaxDuration: current.AnonymousMaxDuration}
	case account.IsAdmin():
		return Limits{MaxSize: current.AdminMaxSize, MinDuration: MinDuration, MaxDuration: current.AdminMaxDuration, Permanent: true}
	default:
		return Limits{MaxSize: current.UserMaxSize, MinDuration: MinDuration, MaxDuration: current.UserMaxDuration, Permanent: current.UserPermanentFiles}
	}
}

// Start checks an upload and reserves its space. The parts can then be sent in any order.
func (s *Service) Start(ctx context.Context, sender Sender, request Request) (*Started, error) {
	upload, _, err := s.reserve(ctx, sender, request)
	if err != nil {
		return nil, err
	}
	text, err := s.signer.Sign(token.Upload, token.Claims{RegisteredClaims: jwt.RegisteredClaims{ID: upload.TokenID, Subject: upload.ID}}, s.config.Resume)
	if err != nil {
		return nil, errors.Join(err, s.Cancel(ctx, upload.ID))
	}
	return &Started{
		ID: upload.ID, Token: text, PartSize: upload.PartSize, PartCount: partCount(upload), ParallelParts: s.config.ParallelParts, ExpiresAt: upload.ExpiresAt,
	}, nil
}

func partCount(upload *database.Upload) int64 {
	return max(1, (upload.Size+upload.PartSize-1)/upload.PartSize)
}

// reserve checks the limits, then creates the upload and its file key.
func (s *Service) reserve(ctx context.Context, sender Sender, request Request) (*database.Upload, fileformat.FileKey, error) {
	key := fileformat.NewFileKey()
	current, err := s.settings.Settings(ctx)
	if err != nil {
		return nil, key, err
	}
	if err := s.checkSender(ctx, sender, current); err != nil {
		return nil, key, err
	}
	extension := extensionOf(request.Name)
	if err := checkRequest(LimitsOf(sender.Account, current), request); err != nil {
		return nil, key, err
	}
	if blockedExtension(extension, current.BlockedTypes) {
		return nil, key, ErrTypeBlocked
	}
	// Refused requests do not count, and the limit comes before the Argon2id call.
	if err := s.countAnonymous(ctx, sender, current); err != nil {
		return nil, key, err
	}
	now := s.now()
	upload := &database.Upload{
		TokenID: rand.Text(), Name: request.Name, Extension: extension, Size: request.Size, Private: request.Private, Duration: request.Duration,
		RemoveMetadata: request.RemoveMetadata, PartSize: s.config.PartSize, Deletable: sender.Deletable, CreatedAt: now.Unix(), ExpiresAt: now.Add(s.config.Resume).Unix(),
	}
	if sender.Account != nil {
		upload.AccountID = &sender.Account.ID
	} else {
		address := sender.Address.String()
		upload.IP = &address
	}
	if request.Private {
		if err := s.sealWithPassword(ctx, upload, key, request.Password); err != nil {
			return nil, key, err
		}
	}
	if err := s.create(ctx, upload, key); err != nil {
		return nil, key, err
	}
	// An address blocked in the meantime could be missing from the uploads that the block cancels.
	if err := s.checkAddress(ctx, sender); err != nil {
		return nil, key, errors.Join(err, s.Cancel(ctx, upload.ID))
	}
	return upload, key, nil
}

func (s *Service) checkSender(ctx context.Context, sender Sender, current *database.Settings) error {
	if account := sender.Account; account != nil {
		if account.Blocked(s.now().Unix()) {
			return &BlockedError{Until: *account.BlockedUntil}
		}
		return nil
	}
	if !current.AnonymousUploads {
		return ErrAnonymousDisabled
	}
	return s.checkAddress(ctx, sender)
}

func (s *Service) countAnonymous(ctx context.Context, sender Sender, current *database.Settings) error {
	if sender.Account != nil {
		return nil
	}
	limit, client := cache.Limit{Name: "anonymous-upload", Max: current.AnonymousUploadLimit, Window: time.Hour}, s.signer.ClientKey(sender.Address)
	// The limit comes first: nobody solves a captcha for an upload that it refuses.
	if err := s.cache.Take(ctx, limit, client); err != nil {
		return err
	}
	if err := s.captchas.CountUpload(ctx, client); err != nil {
		s.cache.Refund(ctx, limit, client)
		return err
	}
	return nil
}

func checkRequest(limits Limits, request Request) error {
	limit := MaxSize
	if limits.MaxSize != nil {
		limit = min(limit, *limits.MaxSize)
	}
	if request.Size > limit {
		return &SizeError{Limit: limit}
	}
	if request.Duration == nil {
		if !limits.Permanent {
			return ErrPermanentDisabled
		}
		return nil
	}
	if *request.Duration < limits.MinDuration || *request.Duration > limits.MaxDuration {
		return &DurationError{Min: limits.MinDuration, Max: limits.MaxDuration}
	}
	return nil
}

// sealWithPassword encrypts the file key with the password, which is not kept.
func (s *Service) sealWithPassword(ctx context.Context, upload *database.Upload, key fileformat.FileKey, text string) error {
	upload.PasswordSalt = password.NewSalt()
	passwordKey, err := s.hasher.Key(ctx, text, upload.PasswordSalt)
	if err != nil {
		return err
	}
	sealed, err := fileformat.SealPrivate(key, passwordKey)
	if err != nil {
		return err
	}
	upload.SealedKey = sealed[:]
	return nil
}

// create chooses a storage and an ID, and saves the upload.
func (s *Service) create(ctx context.Context, upload *database.Upload, key fileformat.FileKey) error {
	candidates := []database.Candidate{}
	for _, place := range s.storages.All() {
		space, err := place.Space(ctx)
		if err != nil {
			s.log.ErrorContext(ctx, "storage does not answer", slog.String("storage", place.Name), slog.Any("error", err))
			continue
		}
		candidates = append(candidates, database.Candidate{Name: place.Name, Free: space.Free, Disk: space.Disk})
	}
	if len(candidates) == 0 {
		return ErrStorageUnavailable
	}
	size := fileformat.ContentSize(upload.Size) + fileformat.MetaSize
	for {
		upload.ID = fileformat.NewID()
		upload.FileKey = s.key.WrapKey(upload.ID, key)
		err := s.db.StartUpload(ctx, upload, size, candidates)
		if errors.Is(err, database.ErrDuplicate) {
			continue
		}
		if err != nil {
			return err
		}
		return s.createObject(ctx, upload)
	}
}

func (s *Service) createObject(ctx context.Context, upload *database.Upload) error {
	place, err := s.storages.Get(upload.Storage)
	if err != nil {
		return err
	}
	if err := place.Create(ctx, upload.ID); err != nil {
		return errors.Join(err, s.Cancel(ctx, upload.ID))
	}
	// A block or a ban could cancel the upload before its object exists.
	if _, err := s.db.Upload(ctx, upload.ID); err != nil {
		return errors.Join(refused(err), place.Delete(context.WithoutCancel(ctx), upload.ID))
	}
	return nil
}

// authorize returns the upload of a token.
func (s *Service) authorize(ctx context.Context, text, id string) (*database.Upload, error) {
	claims, err := s.signer.Parse(token.Upload, text)
	if err != nil || claims.Subject != id {
		return nil, ErrRefused
	}
	upload, err := s.db.Upload(ctx, id)
	if err != nil {
		return nil, refused(err)
	}
	if upload.TokenID != claims.ID || upload.ExpiresAt <= s.now().Unix() {
		return nil, ErrRefused
	}
	return upload, nil
}

// refused gives the answer for an upload that was cancelled or completed in the meantime.
func refused(err error) error {
	if errors.Is(err, database.ErrNotFound) || errors.Is(err, storage.ErrNotFound) {
		return ErrRefused
	}
	return err
}

// Part is a part of a file about to be received.
type Part struct {
	// Size is the exact number of bytes to send.
	Size int64

	service *Service
	upload  *database.Upload
	number  int64
}

// Part checks the token and the number of a part. The first part has the number 1.
func (s *Service) Part(ctx context.Context, text, id string, number int64) (*Part, error) {
	upload, err := s.authorize(ctx, text, id)
	if err != nil {
		return nil, err
	}
	if number < 1 || number > partCount(upload) {
		return nil, ErrPartNumber
	}
	return &Part{Size: min(upload.PartSize, upload.Size-(number-1)*upload.PartSize), service: s, upload: upload, number: number}, nil
}

// Receive encrypts and stores a part. A part can be sent again.
func (p *Part) Receive(ctx context.Context, body io.Reader) error {
	s, id := p.service, p.upload.ID
	key, err := s.key.UnwrapKey(id, p.upload.FileKey)
	if err != nil {
		return err
	}
	place, err := s.storages.Get(p.upload.Storage)
	if err != nil {
		return err
	}
	if err := s.db.DeletePart(ctx, id, p.number); err != nil {
		return err
	}
	if err := p.write(ctx, place, key, body); err != nil {
		return err
	}
	return refused(s.db.SavePart(ctx, &database.UploadPart{UploadID: id, Number: p.number, Size: p.Size}))
}

func (p *Part) write(ctx context.Context, place *storage.Storage, key fileformat.FileKey, body io.Reader) (err error) {
	object, err := place.Write(ctx, p.upload.ID)
	if err != nil {
		return refused(err)
	}
	defer func() { err = errors.Join(err, object.Close()) }()
	writer, err := fileformat.NewWriter(object, key)
	if err != nil {
		return err
	}
	err = writer.WritePart(body, (p.number-1)*p.upload.PartSize, p.Size, p.upload.Size)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrPartSize
	}
	if err != nil {
		return refused(err)
	}
	// A recorded part is never sent again, so it must be on the disk first.
	return object.Sync()
}

// Status describes an unfinished upload.
type Status struct {
	ID        string  `json:"id"`
	PartSize  int64   `json:"part_size"`
	PartCount int64   `json:"part_count"`
	Parts     []int64 `json:"parts"`
	ExpiresAt int64   `json:"expires_at"`
}

// Status returns the received parts, to resume an upload.
func (s *Service) Status(ctx context.Context, text, id string) (*Status, error) {
	upload, err := s.authorize(ctx, text, id)
	if err != nil {
		return nil, err
	}
	parts, err := s.db.UploadParts(ctx, id)
	if err != nil {
		return nil, err
	}
	return &Status{ID: id, PartSize: upload.PartSize, PartCount: partCount(upload), Parts: parts, ExpiresAt: upload.ExpiresAt}, nil
}

// Complete checks an upload and turns it into a file. It returns ErrScanning when the antivirus needs more time: the next call goes on.
func (s *Service) Complete(ctx context.Context, text, id string) (*Result, error) {
	defer s.locks.Lock(id)()
	upload, err := s.authorize(ctx, text, id)
	if err != nil {
		return nil, err
	}
	received, err := s.db.UploadParts(ctx, id)
	if err != nil {
		return nil, err
	}
	if missing := missingParts(partCount(upload), received); len(missing) > 0 {
		return nil, &IncompleteError{Missing: missing}
	}
	key, err := s.key.UnwrapKey(id, upload.FileKey)
	if err != nil {
		return nil, err
	}
	return s.finish(ctx, upload, key, upload.Size, s.scanWait)
}

func missingParts(count int64, received []int64) []int64 {
	known := make(map[int64]bool, len(received))
	for _, number := range received {
		known[number] = true
	}
	missing := []int64{}
	for number := range count {
		if !known[number+1] {
			missing = append(missing, number+1)
		}
	}
	return missing
}

// CancelByToken cancels the upload of a token.
func (s *Service) CancelByToken(ctx context.Context, text, id string) error {
	if _, err := s.authorize(ctx, text, id); err != nil {
		return err
	}
	return s.Cancel(ctx, id)
}

// Cancel deletes an unfinished upload, if it still exists.
func (s *Service) Cancel(ctx context.Context, id string) error {
	ctx = context.WithoutCancel(ctx)
	defer s.locks.Lock(id)()
	return s.cancel(ctx, id)
}

func (s *Service) cancel(ctx context.Context, id string) error {
	s.scans.drop(id)
	upload, err := s.db.CancelUpload(ctx, id)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	place, err := s.storages.Get(upload.Storage)
	if err != nil {
		return err
	}
	return place.Delete(ctx, id)
}

func (s *Service) cancelAll(ctx context.Context, ids []string) error {
	var errs []error
	for _, id := range ids {
		errs = append(errs, s.Cancel(ctx, id))
	}
	return errors.Join(errs...)
}

// CancelAccount cancels the unfinished uploads of an account.
func (s *Service) CancelAccount(ctx context.Context, accountID string) error {
	ids, err := s.db.AccountUploads(ctx, accountID)
	if err != nil {
		return err
	}
	return s.cancelAll(ctx, ids)
}

// CancelExpired cancels the uploads that can no longer resume at this Unix time.
func (s *Service) CancelExpired(ctx context.Context, now int64) error {
	ids, err := s.db.ExpiredUploads(ctx, now)
	if err != nil {
		return err
	}
	return s.cancelAll(ctx, ids)
}

// CancelEverything cancels every unfinished upload.
func (s *Service) CancelEverything(ctx context.Context) error {
	ids, err := s.db.AllUploads(ctx)
	if err != nil {
		return err
	}
	return s.cancelAll(ctx, ids)
}

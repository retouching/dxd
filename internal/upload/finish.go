package upload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/metadata"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/token"
)

// unpublished is the expiry date of a meta object whose file is not in the database yet. It is in the past, so downloads answer
// that the file does not exist.
const unpublished = 1

// finish checks the type of a received file, scans it, saves it in the database and publishes it.
// It can start again after a failure, until the upload expires. It returns ErrScanning after the limit, unless this limit is 0.
func (s *Service) finish(ctx context.Context, upload *database.Upload, key fileformat.FileKey, size int64, limit time.Duration) (*Result, error) {
	request := ctx // only the wait for the antivirus stops when the client leaves
	ctx = context.WithoutCancel(ctx)
	place, err := s.storages.Get(upload.Storage)
	if err != nil {
		return nil, err
	}
	err = place.Finish(ctx, upload.ID, func(object storage.ContentEditor) error {
		if !upload.RemoveMetadata {
			return nil
		}
		return cleanMetadata(object, key, size)
	})
	if errors.Is(err, fileformat.ErrCorrupt) { // a power failure during an earlier attempt, for example
		return nil, errors.Join(ErrRefused, s.cancel(ctx, upload.ID))
	}
	if err != nil {
		return nil, refused(err)
	}
	head, err := readHead(ctx, place, upload.ID, key, size)
	if err != nil {
		return nil, err
	}
	current, err := s.settings.Settings(ctx)
	if err != nil {
		return nil, err
	}
	kind := detect(head, upload.Extension)
	if kind.blocked(upload.Extension, current.BlockedTypes) {
		return nil, errors.Join(ErrTypeBlocked, s.cancel(ctx, upload.ID))
	}
	if err := s.checkThreat(request, place, upload, key, size, limit); err != nil {
		return nil, err
	}
	now := s.now().Unix()
	file := &database.File{
		ID: upload.ID, Storage: upload.Storage, AccountID: upload.AccountID, Name: upload.Name, Extension: upload.Extension, Type: kind.name,
		Category: kind.category(), Size: size, Private: upload.Private, UploadedAt: now, IP: upload.IP, MetaOutdated: true,
	}
	if upload.Duration != nil {
		expiresAt := now + *upload.Duration
		file.ExpiresAt = &expiresAt
	}
	result := &Result{File: file}
	if upload.Deletable {
		code, hash := token.NewCode()
		file.DeletionHash = &hash
		// The code is in the fragment, so a program that follows the link does not send it.
		result.DeletionURL = s.site.Join("/delete#" + code)
	}
	if err := s.prepareMeta(ctx, place, file, upload, key); err != nil {
		return nil, err
	}
	thumbnail := s.thumbnails.Makes(file.Type)
	if err := s.save(ctx, place, file, thumbnail); err != nil {
		return nil, err
	}
	s.scans.drop(upload.ID)
	if thumbnail {
		file.ThumbnailPending = true
		s.thumbnails.Wake()
	}
	if _, err := s.files.UpdateMeta(ctx, file.ID); err != nil {
		// The file is saved. The background work tries again.
		s.log.ErrorContext(ctx, "file not published yet", slog.String("file", file.ID), slog.Any("error", err))
	}
	return result, nil
}

// cleanMetadata removes what the file tells about its author, before its content is final.
func cleanMetadata(object storage.ContentEditor, key fileformat.FileKey, size int64) error {
	editor, err := fileformat.NewEditor(object, key, size)
	if err != nil {
		return err
	}
	if err := metadata.Clean(editor, size); err != nil {
		return err
	}
	return editor.Flush()
}

// prepareMeta writes the meta object that keeps the key of the file, without publishing it.
func (s *Service) prepareMeta(ctx context.Context, place *storage.Storage, file *database.File, upload *database.Upload, key fileformat.FileKey) error {
	object, err := s.encodeMeta(file, upload, key)
	if err != nil {
		return err
	}
	err = place.WriteMeta(ctx, file.ID, nil, object)
	if errors.Is(err, storage.ErrChanged) {
		return nil // an earlier attempt or another process wrote it
	}
	return err
}

func (s *Service) encodeMeta(file *database.File, upload *database.Upload, key fileformat.FileKey) ([]byte, error) {
	meta := &fileformat.Meta{
		Metadata:  fileformat.Metadata{Name: file.Name, Extension: file.Extension, Type: file.Type, Size: file.Size, UploadedAt: file.UploadedAt},
		ExpiresAt: unpublished,
	}
	if file.Private {
		meta.Visibility = fileformat.Private
		copy(meta.PasswordSalt[:], upload.PasswordSalt)
		copy(meta.Key[:], upload.SealedKey)
	} else {
		meta.Visibility = fileformat.Public
		meta.Key = fileformat.SealPublic(key)
	}
	return s.key.EncodeMeta(file.ID, meta)
}

func (s *Service) save(ctx context.Context, place *storage.Storage, file *database.File, thumbnail bool) error {
	err := s.db.CompleteUpload(ctx, file, file.UploadedAt-file.UploadedAt%day, thumbnail)
	if !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if _, err := s.db.File(ctx, file.ID); errors.Is(err, database.ErrNotFound) {
		// The upload was cancelled in the meantime.
		return errors.Join(ErrRefused, place.Delete(ctx, file.ID))
	} else if err != nil {
		return err
	}
	return ErrRefused // another process completed this upload
}

func readHead(ctx context.Context, place *storage.Storage, id string, key fileformat.FileKey, size int64) ([]byte, error) {
	head := make([]byte, min(sniffSize, size))
	err := readContent(ctx, place, id, key, size, func(content io.Reader) error {
		_, err := io.ReadFull(content, head)
		return err
	})
	return head, err
}

// readContent gives the plain content of a received file to a function.
func readContent(ctx context.Context, place *storage.Storage, id string, key fileformat.FileKey, size int64, read func(io.Reader) error) (err error) {
	object, err := place.Read(ctx, id)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, object.Close()) }()
	reader, err := fileformat.NewReader(object, key, size)
	if err != nil {
		return err
	}
	return read(reader)
}

// maxFormSize is the most that a multipart form adds to the size of its file.
const maxFormSize = 64 * 1024

// ReceiveFile stores a file sent in one form. The size of the form is reserved first, since the size of the file is not known yet.
func (s *Service) ReceiveFile(ctx context.Context, sender Sender, request Request, body io.Reader) (*Result, error) {
	current, err := s.settings.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if limit := LimitsOf(sender.Account, current).MaxSize; limit != nil && request.Size-maxFormSize <= *limit {
		request.Size = min(request.Size, *limit)
	}
	upload, key, err := s.reserve(ctx, sender, request)
	if err != nil {
		return nil, err
	}
	size, err := s.writeFile(ctx, upload, key, body)
	if err != nil {
		return nil, errors.Join(err, s.Cancel(ctx, upload.ID))
	}
	defer s.locks.Lock(upload.ID)()
	result, err := s.finish(ctx, upload, key, size, 0)
	if err != nil {
		return nil, errors.Join(err, s.cancel(context.WithoutCancel(ctx), upload.ID))
	}
	return result, nil
}

func (s *Service) writeFile(ctx context.Context, upload *database.Upload, key fileformat.FileKey, body io.Reader) (size int64, err error) {
	place, err := s.storages.Get(upload.Storage)
	if err != nil {
		return 0, err
	}
	object, err := place.Write(ctx, upload.ID)
	if err != nil {
		return 0, refused(err)
	}
	defer func() { err = errors.Join(err, object.Close()) }()
	writer, err := fileformat.NewWriter(object, key)
	if err != nil {
		return 0, err
	}
	size, err = writer.WriteAll(&limitedReader{source: body, limit: upload.Size, left: upload.Size})
	return size, refused(err)
}

// limitedReader returns an error after a number of bytes, where io.LimitReader would end the file.
type limitedReader struct {
	source io.Reader
	limit  int64
	left   int64
}

func (r *limitedReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if r.left -= int64(n); r.left < 0 {
		return 0, &SizeError{Limit: r.limit}
	}
	return n, err
}

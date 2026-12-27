package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/upload"
)

func durationRange(shortest, longest int64) string {
	return fmt.Sprintf("Must be from %d to %d seconds", shortest, longest)
}

// durationError tells where the refused duration was in the request.
func durationError(err error, place string) error {
	if duration, ok := errors.AsType[*upload.DurationError](err); ok {
		return invalid("range", durationRange(duration.Min, duration.Max), place, "duration")
	}
	return err
}

// senderOf describes who uploads. Someone without a session cannot delete the file later, so they get a link for it.
func senderOf(r *request) upload.Sender {
	return upload.Sender{Account: r.account(), Address: r.address, Deletable: r.identity.Session == nil}
}

// startUpload starts an upload in parts, or receives a whole file when the body is a form.
func (h *Handler) startUpload(ctx context.Context, r *request) (*answer, error) {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind == "multipart/form-data" {
		return h.receiveForm(ctx, r)
	}
	var body struct {
		Name       string          `json:"name"`
		Size       optional[int64] `json:"size"`
		Visibility string          `json:"visibility"`
		Password   string          `json:"password"`
		Duration   optional[int64] `json:"duration"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	private := body.Visibility == visibilityPrivate
	var c checks
	c.body(upload.ValidName(body.Name), "name", "format", nameRule)
	c.body(body.Size.value != nil && *body.Size.value >= 0, "size", "range", "Must be a number of bytes")
	c.body(private || body.Visibility == visibilityPublic, "visibility", "choice", "Must be public or private")
	c.body(body.Duration.set, "duration", "missing", "Required, null for a permanent file")
	if private {
		c.body(password.Valid(body.Password), "password", "length", passwordRule)
	} else {
		c.body(body.Password == "", "password", "unexpected", "Only private files have a password")
	}
	if err := c.err(); err != nil {
		return nil, err
	}
	started, err := h.Uploads.Start(ctx, senderOf(r), upload.Request{
		Name: body.Name, Size: *body.Size.value, Private: private, Password: body.Password, Duration: body.Duration.value,
	})
	if err != nil {
		return nil, durationError(err, "body")
	}
	return created(started), nil
}

func (h *Handler) uploadStatus(ctx context.Context, r *request) (*answer, error) {
	status, err := h.Uploads.Status(ctx, bearer(r.Request), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return ok(status), nil
}

func (h *Handler) cancelUpload(ctx context.Context, r *request) (*answer, error) {
	return done(h.Uploads.CancelByToken(ctx, bearer(r.Request), r.PathValue("id")))
}

// movingBody gives more time to a request while its body arrives.
type movingBody struct {
	io.Reader

	writer http.ResponseWriter
}

func (b *movingBody) Read(p []byte) (int, error) {
	extend(b.writer, transferTimeout, 0)
	return b.Reader.Read(p)
}

func (h *Handler) receivePart(ctx context.Context, r *request) (*answer, error) {
	number, err := strconv.ParseInt(r.PathValue("number"), 10, 64)
	if err != nil {
		return nil, upload.ErrPartNumber
	}
	part, err := h.Uploads.Part(ctx, bearer(r.Request), r.PathValue("id"), number)
	if err != nil {
		return nil, err
	}
	if r.ContentLength != part.Size {
		return nil, upload.ErrPartSize
	}
	body := http.MaxBytesReader(r.writer, r.Body, part.Size)
	return done(part.Receive(ctx, &movingBody{Reader: body, writer: r.writer}))
}

func (h *Handler) completeUpload(ctx context.Context, r *request) (*answer, error) {
	return h.uploaded(h.Uploads.Complete(ctx, bearer(r.Request), r.PathValue("id")))
}

func (h *Handler) uploaded(result *upload.Result, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	view := h.fileView(result.File)
	view.DeletionURL = result.DeletionURL
	return created(view), nil
}

const formField = "file"

// receiveForm stores a public file sent in one request, as ShareX does.
func (h *Handler) receiveForm(ctx context.Context, r *request) (*answer, error) {
	request := upload.Request{Size: r.ContentLength}
	if text := r.URL.Query().Get("duration"); text != "" {
		duration, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, invalid("type", "Must be a number of seconds", "query", "duration")
		}
		request.Duration = &duration
	}
	if r.ContentLength < 0 {
		return nil, invalid("missing", "Required", "header", "Content-Length")
	}
	r.Body = http.MaxBytesReader(r.writer, r.Body, r.ContentLength)
	form, err := r.MultipartReader()
	if err != nil {
		return nil, invalid("content_type", "The body must be a multipart form", "header", "Content-Type")
	}
	extend(r.writer, transferTimeout, 0)
	file, err := findFile(form)
	if err != nil {
		return nil, err
	}
	request.Name = file.FileName()
	if !upload.ValidName(request.Name) {
		return nil, invalid("format", nameRule, "body", formField)
	}
	result, err := h.Uploads.ReceiveFile(ctx, senderOf(r), request, &movingBody{Reader: file, writer: r.writer})
	return h.uploaded(result, durationError(err, "query"))
}

// findFile returns the file of a form, which is read as it arrives and never written to disk in clear.
func findFile(form *multipart.Reader) (*multipart.Part, error) {
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, invalid("missing", "Required", "body", formField)
		}
		if err != nil {
			return nil, invalid("format", "Invalid multipart form", "body")
		}
		if part.FormName() == formField {
			return part, nil
		}
	}
}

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

// visibility checks that a private file has a password and that a public one has none.
func (c *checks) visibility(text, secret string) (private bool) {
	private = text == visibilityPrivate
	c.body(private || text == visibilityPublic, "visibility", "choice", "Must be public or private")
	if private {
		c.password(secret)
	} else {
		c.body(secret == "", "password", "unexpected", "Only private files have a password")
	}
	return private
}

// startUpload starts an upload in parts, or receives a whole file when the body is a form.
func (h *Handler) startUpload(ctx context.Context, r *request) (*answer, error) {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind == "multipart/form-data" {
		return h.receiveForm(ctx, r)
	}
	var body struct {
		Name           string          `json:"name"`
		Size           optional[int64] `json:"size"`
		Visibility     string          `json:"visibility"`
		Password       string          `json:"password"`
		Duration       optional[int64] `json:"duration"`
		RemoveMetadata bool            `json:"remove_metadata"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(upload.ValidName(body.Name), "name", "format", nameRule)
	c.body(body.Size.value != nil && *body.Size.value >= 0, "size", "range", "Must be a number of bytes")
	c.body(body.Duration.set, "duration", "missing", "Required, null for a permanent file")
	private := c.visibility(body.Visibility, body.Password)
	if err := c.err(); err != nil {
		return nil, err
	}
	started, err := h.Uploads.Start(ctx, senderOf(r), upload.Request{
		Name: body.Name, Size: *body.Size.value, Private: private, Password: body.Password, Duration: body.Duration.value,
		RemoveMetadata: body.RemoveMetadata,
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
	result, err := h.Uploads.Complete(ctx, bearer(r.Request), r.PathValue("id"))
	if errors.Is(err, upload.ErrScanning) {
		return &answer{status: http.StatusAccepted, data: map[string]bool{"scanning": true}}, nil
	}
	return h.uploaded(result, err)
}

func (h *Handler) uploaded(result *upload.Result, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	view := h.fileView(result.File)
	view.DeletionURL = result.DeletionURL
	return created(view), nil
}

// Fields of a form that holds a whole file.
const (
	fieldFile       = "file"
	fieldVisibility = "visibility"
	fieldPassword   = "password"
)

// receiveForm stores a file sent in one request, as ShareX does. The file is public unless the form says otherwise.
func (h *Handler) receiveForm(ctx context.Context, r *request) (*answer, error) {
	request := upload.Request{}
	if text := r.URL.Query().Get("duration"); text != "" {
		duration, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, invalid("type", "Must be a number of seconds", "query", "duration")
		}
		request.Duration = &duration
	}
	switch r.URL.Query().Get("remove_metadata") {
	case "true":
		request.RemoveMetadata = true
	case "", "false":
	default:
		return nil, invalid("choice", "Must be true or false", "query", "remove_metadata")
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
	fields, file, err := readForm(form)
	if err != nil {
		return nil, err
	}
	visibility, chosen := fields[fieldVisibility]
	if !chosen {
		visibility = visibilityPublic
	}
	request.Name, request.Password = file.FileName(), fields[fieldPassword]
	request.Size = r.ContentLength
	for _, value := range fields {
		request.Size -= int64(len(value))
	}
	var c checks
	c.body(upload.ValidName(request.Name), fieldFile, "format", nameRule)
	request.Private = c.visibility(visibility, request.Password)
	if err := c.err(); err != nil {
		return nil, err
	}
	result, err := h.Uploads.ReceiveFile(ctx, senderOf(r), request, &movingBody{Reader: &lastField{Part: file, form: form}, writer: r.writer})
	return h.uploaded(result, durationError(err, "query"))
}

func invalidForm() error { return invalid("format", "Invalid multipart form", "body") }

// readForm returns the fields that come before the file, and the file, which is read as it arrives and never written to disk in clear.
func readForm(form *multipart.Reader) (map[string]string, *multipart.Part, error) {
	fields := map[string]string{}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, nil, invalid("missing", "Required", "body", fieldFile)
		}
		if err != nil {
			return nil, nil, invalidForm()
		}
		name := part.FormName()
		if name == fieldFile {
			return fields, part, nil
		}
		if _, repeated := fields[name]; repeated || (name != fieldVisibility && name != fieldPassword) {
			return nil, nil, invalid("unexpected", "Unknown or repeated field", "body")
		}
		value, err := io.ReadAll(io.LimitReader(part, maxBody+1))
		if err != nil {
			return nil, nil, invalidForm()
		}
		if len(value) > maxBody {
			return nil, nil, invalid("length", "Too long", "body", name)
		}
		fields[name] = string(value)
	}
}

// lastField reads the file of a form and refuses anything after it. A password found there would come too late: the file would be public.
type lastField struct {
	*multipart.Part

	form *multipart.Reader
}

func (f *lastField) Read(p []byte) (int, error) {
	n, err := f.Part.Read(p)
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	switch _, err := f.form.NextPart(); {
	case errors.Is(err, io.EOF):
		return n, io.EOF
	case err != nil:
		return n, invalidForm()
	}
	return n, invalid("order", "Must be the last field", "body", fieldFile)
}

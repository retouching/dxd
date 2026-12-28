package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/upload"
)

const (
	maxAnonymousDuration int64 = 7 * 24 * 60 * 60
	maxDuration          int64 = 100 * 365 * 24 * 60 * 60
	maxUploadLimit       int64 = 1_000_000
	maxBlockedTypes            = 500
	maxInvites                 = 100
	maxPageContent             = 100_000
)

func (h *Handler) settings(ctx context.Context, _ *request) (*answer, error) {
	settings, err := h.Site.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return ok(settings), nil
}

// settingsChange holds the settings to change. The missing ones stay as they are.
type settingsChange struct {
	RegistrationMode     optional[string]   `json:"registration_mode"`
	AnonymousUploads     optional[bool]     `json:"anonymous_uploads"`
	UserPermanentFiles   optional[bool]     `json:"user_permanent_files"`
	AnonymousMaxDuration optional[int64]    `json:"anonymous_max_duration"`
	UserMaxDuration      optional[int64]    `json:"user_max_duration"`
	AdminMaxDuration     optional[int64]    `json:"admin_max_duration"`
	AnonymousMaxSize     optional[int64]    `json:"anonymous_max_size"`
	UserMaxSize          optional[int64]    `json:"user_max_size"`
	AdminMaxSize         optional[int64]    `json:"admin_max_size"`
	TotalStorage         optional[int64]    `json:"total_storage"`
	UserStorage          optional[int64]    `json:"user_storage"`
	AnonymousStorage     optional[int64]    `json:"anonymous_storage"`
	AnonymousUploadLimit optional[int64]    `json:"anonymous_upload_limit"`
	BlockedTypes         optional[[]string] `json:"blocked_types"`
}

func inRange(c *checks, value optional[int64], field string, lowest, highest int64) {
	c.body(!value.set || value.value != nil && *value.value >= lowest && *value.value <= highest, field, "range", durationRange(lowest, highest))
}

func byteLimit(c *checks, value optional[int64], field string, lowest int64) {
	c.body(value.value == nil || *value.value >= lowest && *value.value <= upload.MaxSize, field, "range", "Must be a number of bytes, or null for no limit")
}

func (s *settingsChange) check() error {
	var c checks
	if s.RegistrationMode.set {
		modes := []string{database.RegistrationDisabled, database.RegistrationInvite, database.RegistrationOpen}
		c.body(s.RegistrationMode.value != nil && slices.Contains(modes, *s.RegistrationMode.value), "registration_mode", "choice", "Must be disabled, invite or open")
	}
	c.body(!s.AnonymousUploads.set || s.AnonymousUploads.value != nil, "anonymous_uploads", "type", "Must be true or false")
	c.body(!s.UserPermanentFiles.set || s.UserPermanentFiles.value != nil, "user_permanent_files", "type", "Must be true or false")
	inRange(&c, s.AnonymousMaxDuration, "anonymous_max_duration", upload.MinDuration, maxAnonymousDuration)
	inRange(&c, s.UserMaxDuration, "user_max_duration", upload.MinDuration, maxDuration)
	inRange(&c, s.AdminMaxDuration, "admin_max_duration", upload.MinDuration, maxDuration)
	byteLimit(&c, s.AnonymousMaxSize, "anonymous_max_size", 1)
	byteLimit(&c, s.UserMaxSize, "user_max_size", 1)
	byteLimit(&c, s.AdminMaxSize, "admin_max_size", 1)
	byteLimit(&c, s.TotalStorage, "total_storage", 0)
	byteLimit(&c, s.UserStorage, "user_storage", 0)
	byteLimit(&c, s.AnonymousStorage, "anonymous_storage", 0)
	limit := s.AnonymousUploadLimit
	c.body(!limit.set || limit.value != nil && *limit.value >= 1 && *limit.value <= maxUploadLimit, "anonymous_upload_limit", "range", "Must be from 1 to 1000000")
	if s.BlockedTypes.set {
		c.body(s.BlockedTypes.value != nil && s.normalizeTypes(), "blocked_types", "format", "Must be a list of extensions such as exe, or types such as image/png")
	}
	return c.err()
}

// normalizeTypes sorts the blocked types, in lowercase and without the dot of extensions.
func (s *settingsChange) normalizeTypes() bool {
	list := make([]string, len(*s.BlockedTypes.value))
	for i, entry := range *s.BlockedTypes.value {
		list[i] = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(entry)), ".")
		if !upload.ValidBlockedType(list[i]) {
			return false
		}
	}
	slices.Sort(list)
	list = slices.Compact(list)
	s.BlockedTypes.value = &list
	return len(list) <= maxBlockedTypes
}

func (s *settingsChange) apply(settings *database.Settings) error {
	s.RegistrationMode.assign(&settings.RegistrationMode)
	s.AnonymousUploads.assign(&settings.AnonymousUploads)
	s.UserPermanentFiles.assign(&settings.UserPermanentFiles)
	s.AnonymousMaxDuration.assign(&settings.AnonymousMaxDuration)
	s.UserMaxDuration.assign(&settings.UserMaxDuration)
	s.AdminMaxDuration.assign(&settings.AdminMaxDuration)
	s.AnonymousUploadLimit.assign(&settings.AnonymousUploadLimit)
	s.BlockedTypes.assign(&settings.BlockedTypes)
	for _, limit := range []struct {
		change optional[int64]
		target **int64
	}{
		{s.AnonymousMaxSize, &settings.AnonymousMaxSize},
		{s.UserMaxSize, &settings.UserMaxSize},
		{s.AdminMaxSize, &settings.AdminMaxSize},
		{s.TotalStorage, &settings.TotalStorage},
		{s.UserStorage, &settings.UserStorage},
		{s.AnonymousStorage, &settings.AnonymousStorage},
	} {
		if limit.change.set {
			*limit.target = limit.change.value
		}
	}
	return nil
}

func (h *Handler) updateSettings(ctx context.Context, r *request) (*answer, error) {
	var change settingsChange
	if err := r.decode(&change); err != nil {
		return nil, err
	}
	if err := change.check(); err != nil {
		return nil, err
	}
	settings, err := h.Site.UpdateSettings(ctx, change.apply)
	if err != nil {
		return nil, err
	}
	return ok(settings), nil
}

type accountView struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	Role         string     `json:"role"`
	TwoFactor    bool       `json:"two_factor"`
	StorageUsed  int64      `json:"storage_used"`
	StorageLimit *int64     `json:"storage_limit"`
	Blocked      *untilData `json:"blocked"`
	Banned       *untilData `json:"banned"`
	CreatedAt    int64      `json:"created_at"`
}

func (h *Handler) accountView(who *database.Account) accountView {
	return accountView{
		ID: who.ID, Username: who.Username, Role: who.Role, TwoFactor: who.HasTOTP(), StorageUsed: who.StorageUsed, StorageLimit: who.StorageLimit,
		Blocked: h.untilView(who.Blocked, who.BlockedUntil), Banned: h.untilView(who.Banned, who.BannedUntil), CreatedAt: who.CreatedAt,
	}
}

func (h *Handler) accountOf(who *database.Account, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return ok(h.accountView(who)), nil
}

func (h *Handler) accounts(ctx context.Context, r *request) (*answer, error) {
	page, err := r.search()
	if err != nil {
		return nil, err
	}
	stored, total, err := h.Accounts.List(ctx, page)
	if err != nil {
		return nil, err
	}
	views := make([]accountView, len(stored))
	for i := range stored {
		views[i] = h.accountView(&stored[i])
	}
	return list(views, page, total), nil
}

const roleRule = "Must be user or admin"

func validRole(role string) bool { return role == database.RoleUser || role == database.RoleAdmin }

func (h *Handler) createAccount(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Username     string          `json:"username"`
		Password     string          `json:"password"`
		Role         string          `json:"role"`
		StorageLimit optional[int64] `json:"storage_limit"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(account.ValidUsername(body.Username), "username", "format", usernameRule)
	c.password(body.Password)
	c.body(validRole(body.Role), "role", "choice", roleRule)
	byteLimit(&c, body.StorageLimit, "storage_limit", 0)
	if err := c.err(); err != nil {
		return nil, err
	}
	who, err := h.Accounts.Create(ctx, body.Username, body.Password, body.Role, body.StorageLimit.value)
	if err != nil {
		return nil, err
	}
	return created(h.accountView(who)), nil
}

func (h *Handler) readAccount(ctx context.Context, r *request) (*answer, error) {
	return h.accountOf(h.Accounts.Get(ctx, r.PathValue("id")))
}

func (h *Handler) updateAccount(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Username     optional[string] `json:"username"`
		Role         optional[string] `json:"role"`
		StorageLimit optional[int64]  `json:"storage_limit"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(!body.Username.set || body.Username.value != nil && account.ValidUsername(*body.Username.value), "username", "format", usernameRule)
	c.body(!body.Role.set || body.Role.value != nil && validRole(*body.Role.value), "role", "choice", roleRule)
	byteLimit(&c, body.StorageLimit, "storage_limit", 0)
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.accountOf(h.Accounts.Update(ctx, r.PathValue("id"), func(who *database.Account) {
		body.Username.assign(&who.Username)
		body.Role.assign(&who.Role)
		if body.StorageLimit.set {
			who.StorageLimit = body.StorageLimit.value
		}
	}))
}

func (h *Handler) deleteAccount(ctx context.Context, r *request) (*answer, error) {
	return h.inBackground(h.Accounts.Delete(ctx, r.PathValue("id")))
}

func (h *Handler) blockAccount(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Until optional[int64] `json:"until"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	until := h.until(&c, body.Until)
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.accountOf(h.Accounts.Block(ctx, r.PathValue("id"), until))
}

func (h *Handler) unblockAccount(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.Unblock(ctx, r.PathValue("id")))
}

func (h *Handler) banAccount(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Until       optional[int64] `json:"until"`
		DeleteFiles bool            `json:"delete_files"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	until := h.until(&c, body.Until)
	if err := c.err(); err != nil {
		return nil, err
	}
	account, err := h.Accounts.Ban(ctx, r.PathValue("id"), until, body.DeleteFiles)
	h.Wake()
	return h.accountOf(account, err)
}

func (h *Handler) unbanAccount(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.Unban(ctx, r.PathValue("id")))
}

func (h *Handler) deleteAccountFiles(ctx context.Context, r *request) (*answer, error) {
	return h.inBackground(h.Accounts.DeleteFiles(ctx, r.PathValue("id")))
}

func (h *Handler) createResetLink(ctx context.Context, r *request) (*answer, error) {
	link, err := h.Accounts.CreateResetLink(ctx, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return created(link), nil
}

func (h *Handler) removeTwoFactor(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.RemoveTwoFactor(ctx, r.PathValue("id")))
}

func (h *Handler) removePasskeys(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.RemovePasskeys(ctx, r.PathValue("id")))
}

func (h *Handler) removeAPIKey(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.RevokeAPIKey(ctx, r.PathValue("id")))
}

func (h *Handler) invites(ctx context.Context, r *request) (*answer, error) {
	page, err := r.page()
	if err != nil {
		return nil, err
	}
	invites, total, err := h.Accounts.Invites(ctx, page)
	if err != nil {
		return nil, err
	}
	return list(invites, page, total), nil
}

func (h *Handler) createInvites(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Count int `json:"count"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(body.Count >= 1 && body.Count <= maxInvites, "count", "range", "Must be from 1 to 100")
	if err := c.err(); err != nil {
		return nil, err
	}
	links, err := h.Accounts.CreateInvites(ctx, body.Count)
	if err != nil {
		return nil, err
	}
	return created(links), nil
}

func (h *Handler) cancelInvite(ctx context.Context, r *request) (*answer, error) {
	return done(h.Accounts.CancelInvite(ctx, r.PathValue("id")))
}

type ownerView struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type adminFileView struct {
	fileView

	Storage string     `json:"storage"`
	Account *ownerView `json:"account"`
	IP      *string    `json:"ip"`
}

func (h *Handler) allFiles(ctx context.Context, r *request) (*answer, error) {
	page, err := r.search()
	if err != nil {
		return nil, err
	}
	accountID, err := r.owner()
	if err != nil {
		return nil, err
	}
	stored, total, err := h.Files.List(ctx, accountID, page)
	if err != nil {
		return nil, err
	}
	owners, err := h.Files.Owners(ctx, stored)
	if err != nil {
		return nil, err
	}
	views := make([]adminFileView, len(stored))
	for i := range stored {
		views[i] = adminFileView{fileView: h.fileView(&stored[i]), Storage: stored[i].Storage, IP: stored[i].IP}
		if owner := stored[i].AccountID; owner != nil {
			views[i].Account = &ownerView{ID: *owner, Username: owners[*owner]}
		}
	}
	return list(views, page, total), nil
}

func (h *Handler) deleteAnyFile(ctx context.Context, r *request) (*answer, error) {
	return done(h.Files.DeleteAny(ctx, r.PathValue("id")))
}

type addressBlockView struct {
	ID        string `json:"id"`
	Range     string `json:"range"`
	Until     *int64 `json:"until"`
	CreatedAt int64  `json:"created_at"`
}

func newAddressBlockView(block *database.IPBlock) addressBlockView {
	return addressBlockView{ID: block.ID, Range: block.Range, Until: untilOf(block.Until).Until, CreatedAt: block.CreatedAt}
}

func (h *Handler) addressBlocks(ctx context.Context, r *request) (*answer, error) {
	page, err := r.page()
	if err != nil {
		return nil, err
	}
	blocks, total, err := h.Uploads.AddressBlocks(ctx, page)
	if err != nil {
		return nil, err
	}
	views := make([]addressBlockView, len(blocks))
	for i := range blocks {
		views[i] = newAddressBlockView(&blocks[i])
	}
	return list(views, page, total), nil
}

func (h *Handler) blockAddress(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Range string          `json:"range"`
		Until optional[int64] `json:"until"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	prefix, valid := upload.ParseRange(body.Range)
	var c checks
	c.body(valid, "range", "format", "Must be an IP address or a range such as 192.0.2.0/24")
	until := h.until(&c, body.Until)
	if err := c.err(); err != nil {
		return nil, err
	}
	block, err := h.Uploads.BlockAddress(ctx, prefix, until)
	if err != nil {
		return nil, err
	}
	return created(newAddressBlockView(block)), nil
}

func (h *Handler) unblockAddress(ctx context.Context, r *request) (*answer, error) {
	return done(h.Uploads.UnblockAddress(ctx, r.PathValue("id")))
}

func (h *Handler) storages(ctx context.Context, _ *request) (*answer, error) {
	storages, err := h.Site.Storages(ctx)
	if err != nil {
		return nil, err
	}
	return ok(storages), nil
}

func (h *Handler) updateStorage(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(body.Enabled != nil, "enabled", "missing", "Must be true or false")
	if err := c.err(); err != nil {
		return nil, err
	}
	name := r.PathValue("name")
	if err := h.Site.EnableStorage(ctx, name, *body.Enabled); err != nil {
		return nil, missing(err, "Storage")
	}
	storages, err := h.Site.Storages(ctx)
	if err != nil {
		return nil, err
	}
	for i := range storages {
		if storages[i].Name == name {
			return ok(storages[i]), nil
		}
	}
	return nil, apierror.NotFound("Storage")
}

func (h *Handler) allPages(ctx context.Context, _ *request) (*answer, error) {
	pages, err := h.Site.Pages(ctx)
	if err != nil {
		return nil, err
	}
	return ok(pages), nil
}

func (h *Handler) savePage(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Content *string `json:"content"`
		Enabled *bool   `json:"enabled"`
	}
	if err := r.decodeUpTo(&body, maxPage); err != nil {
		return nil, err
	}
	var c checks
	c.body(body.Content != nil && len(*body.Content) <= maxPageContent, "content", "length", "Must be a text of 100000 bytes at most")
	if body.Content != nil {
		c.noNull(*body.Content, "content")
	}
	c.body(body.Enabled != nil, "enabled", "missing", "Must be true or false")
	if err := c.err(); err != nil {
		return nil, err
	}
	page, err := h.Site.SavePage(ctx, r.PathValue("name"), *body.Content, *body.Enabled)
	if err != nil {
		return nil, missing(err, "Page")
	}
	return ok(page), nil
}

func (h *Handler) stats(ctx context.Context, _ *request) (*answer, error) {
	stats, err := h.Site.Stats(ctx)
	if err != nil {
		return nil, err
	}
	return ok(stats), nil
}

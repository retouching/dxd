package database

import (
	"github.com/uptrace/bun"
)

// Roles of accounts.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
	RoleRoot  = "root"
)

// Registration modes.
const (
	RegistrationDisabled = "disabled"
	RegistrationInvite   = "invite"
	RegistrationOpen     = "open"
)

// Settings are the choices that admins make on the site. A nil limit means no limit.
type Settings struct {
	bun.BaseModel `bun:"table:settings"`

	ID                   int64    `bun:"id,pk"                  json:"-"`
	RegistrationMode     string   `bun:"registration_mode"      json:"registration_mode"`
	AnonymousUploads     bool     `bun:"anonymous_uploads"      json:"anonymous_uploads"`
	UserPermanentFiles   bool     `bun:"user_permanent_files"   json:"user_permanent_files"`
	AnonymousMaxDuration int64    `bun:"anonymous_max_duration" json:"anonymous_max_duration"`
	UserMaxDuration      int64    `bun:"user_max_duration"      json:"user_max_duration"`
	AdminMaxDuration     int64    `bun:"admin_max_duration"     json:"admin_max_duration"`
	AnonymousMaxSize     *int64   `bun:"anonymous_max_size"     json:"anonymous_max_size"`
	UserMaxSize          *int64   `bun:"user_max_size"          json:"user_max_size"`
	AdminMaxSize         *int64   `bun:"admin_max_size"         json:"admin_max_size"`
	TotalStorage         *int64   `bun:"total_storage"          json:"total_storage"`
	UserStorage          *int64   `bun:"user_storage"           json:"user_storage"`
	AnonymousStorage     *int64   `bun:"anonymous_storage"      json:"anonymous_storage"`
	AnonymousUploadLimit int64    `bun:"anonymous_upload_limit" json:"anonymous_upload_limit"`
	BlockedTypes         []string `bun:"blocked_types,type:text" json:"blocked_types"`
	MasterKeyID          string   `bun:"master_key_id"          json:"-"`
	NextMasterKeyID      string   `bun:"next_master_key_id"     json:"-"`
}

// Page names.
const (
	PageFAQ     = "faq"
	PagePrivacy = "privacy"
	PageTerms   = "terms"
)

// TextPage is a page that admins can edit.
type TextPage struct {
	bun.BaseModel `bun:"table:pages"`

	Name      string `bun:"name,pk"    json:"name"`
	Content   string `bun:"content"    json:"content"`
	Enabled   bool   `bun:"enabled"    json:"enabled"`
	UpdatedAt int64  `bun:"updated_at" json:"updated_at"`
}

// Storage is the state of a configured storage.
type Storage struct {
	bun.BaseModel `bun:"table:storages"`

	Name          string `bun:"name,pk"`
	URLPath       string `bun:"url_path"`
	Enabled       bool   `bun:"enabled"`
	Used          int64  `bun:"used"`
	AnonymousUsed int64  `bun:"anonymous_used"`
}

// Account is a user, an admin or the root account.
type Account struct {
	bun.BaseModel `bun:"table:accounts"`

	ID           string `bun:"id,pk"`
	Username     string `bun:"username"`
	UsernameKey  string `bun:"username_key"`
	Role         string `bun:"role"`
	PasswordHash string `bun:"password_hash"`
	TOTPSecret   []byte `bun:"totp_secret"`
	TOTPPending  []byte `bun:"totp_pending"`
	PendingUntil *int64 `bun:"totp_pending_until"` // nil without a pending secret
	TOTPLastStep int64  `bun:"totp_last_step"`
	StorageLimit *int64 `bun:"storage_limit"` // nil for the default limit of the site
	StorageUsed  int64  `bun:"storage_used"`
	BlockedUntil *int64 `bun:"blocked_until"` // nil when not blocked, 0 for a permanent block
	BannedUntil  *int64 `bun:"banned_until"`  // nil when not banned, 0 for a permanent ban
	Deleting     bool   `bun:"deleting"`      // the deletion of the account started
	CreatedAt    int64  `bun:"created_at"`
}

// IsAdmin tells whether the account manages the site.
func (a *Account) IsAdmin() bool { return a.Role == RoleAdmin || a.Role == RoleRoot }

// HasTOTP tells whether a code is needed at login.
func (a *Account) HasTOTP() bool { return len(a.TOTPSecret) > 0 }

// Banned tells whether the account is banned at this time.
func (a *Account) Banned(now int64) bool { return active(a.BannedUntil, now) }

// Blocked tells whether the account cannot upload at this time.
func (a *Account) Blocked(now int64) bool { return active(a.BlockedUntil, now) }

func active(until *int64, now int64) bool { return until != nil && (*until == 0 || *until > now) }

// Session is a login of an account.
type Session struct {
	bun.BaseModel `bun:"table:sessions"`

	ID            string `bun:"id,pk"`
	AccountID     string `bun:"account_id"`
	RefreshID     string `bun:"refresh_id"`
	KeyThumbprint string `bun:"key_thumbprint"`
	SudoUntil     int64  `bun:"sudo_until"`
	CreatedAt     int64  `bun:"created_at"`
	ExpiresAt     int64  `bun:"expires_at"`
}

// Passkey is a passkey of an account.
type Passkey struct {
	bun.BaseModel `bun:"table:passkeys"`

	ID           string `bun:"id,pk"`
	AccountID    string `bun:"account_id"`
	CredentialID []byte `bun:"credential_id"`
	Credential   []byte `bun:"credential"` // encrypted
	Name         []byte `bun:"name"`       // encrypted
	CreatedAt    int64  `bun:"created_at"`
	LastUsedAt   *int64 `bun:"last_used_at"`
}

// RecoveryCode is a single-use code that replaces a TOTP code.
type RecoveryCode struct {
	bun.BaseModel `bun:"table:recovery_codes"`

	AccountID string `bun:"account_id,pk"`
	CodeHash  string `bun:"code_hash,pk"`
}

// APIKey is the only valid API key of an account.
type APIKey struct {
	bun.BaseModel `bun:"table:api_keys"`

	AccountID string `bun:"account_id,pk"`
	KeyID     string `bun:"key_id"`
	CreatedAt int64  `bun:"created_at"`
}

// Invite allows one registration.
type Invite struct {
	bun.BaseModel `bun:"table:invites"`

	ID        string `bun:"id,pk"      json:"id"`
	CodeHash  string `bun:"code_hash"  json:"-"`
	CreatedAt int64  `bun:"created_at" json:"created_at"`
	ExpiresAt int64  `bun:"expires_at" json:"expires_at"`
}

// PasswordReset is the reset link of an account.
type PasswordReset struct {
	bun.BaseModel `bun:"table:password_resets"`

	AccountID string `bun:"account_id,pk"`
	CodeHash  string `bun:"code_hash"`
	CreatedAt int64  `bun:"created_at"`
	ExpiresAt int64  `bun:"expires_at"`
}

// File is a stored file.
type File struct {
	bun.BaseModel `bun:"table:files"`

	ID           string  `bun:"id,pk"`
	Storage      string  `bun:"storage"`
	AccountID    *string `bun:"account_id"` // nil for an anonymous upload
	Name         string  `bun:"name"`
	NameKey      string  `bun:"name_key"` // set by the functions that write the name
	Extension    string  `bun:"extension"`
	Type         string  `bun:"type"`
	Category     string  `bun:"category"`
	Size         int64   `bun:"size"`
	Private      bool    `bun:"private"`
	UploadedAt   int64   `bun:"uploaded_at"`
	ExpiresAt    *int64  `bun:"expires_at"` // nil for a permanent file
	DeletionHash *string `bun:"deletion_hash"`
	IP           *string `bun:"ip"`            // anonymous uploads only
	MetaOutdated bool    `bun:"meta_outdated"` // the name, the expiry date or the visibility can differ from the meta object
	Thumbnail    bool    `bun:"thumbnail"`

	ThumbnailPending bool `bun:"thumbnail_pending,scanonly"` // the server must still make the thumbnail. Only File, Files and AlbumFiles read it
}

// IsMedia tells whether an album can hold the file.
func (f *File) IsMedia() bool {
	return f.Category == "image" || f.Category == "video" || f.Category == "audio"
}

// PendingThumbnail is a thumbnail to make.
type PendingThumbnail struct {
	bun.BaseModel `bun:"table:pending_thumbnails"`

	FileID  string `bun:"file_id,pk"`
	FileKey []byte `bun:"file_key"` // encrypted with the master key, as in the upload it comes from
	Tries   int64  `bun:"tries"`
	NextTry int64  `bun:"next_try"` // Unix seconds
}

// Album is a list of multimedia files of an account.
type Album struct {
	bun.BaseModel `bun:"table:albums"`

	ID           string  `bun:"id,pk"`
	AccountID    string  `bun:"account_id"`
	Name         string  `bun:"name"`
	NameKey      string  `bun:"name_key"`      // set by the functions that write the name
	PasswordHash *string `bun:"password_hash"` // nil for a public album
	CreatedAt    int64   `bun:"created_at"`
	FileCount    int64   `bun:"file_count,scanonly"`
}

// AlbumFile is a file in an album.
type AlbumFile struct {
	bun.BaseModel `bun:"table:album_files"`

	AlbumID  string `bun:"album_id,pk"`
	FileID   string `bun:"file_id,pk"`
	Position int64  `bun:"position"`
}

// Upload is an unfinished upload. Its ID becomes the ID of the file.
type Upload struct {
	bun.BaseModel `bun:"table:uploads"`

	ID             string  `bun:"id,pk"`
	Storage        string  `bun:"storage"`
	AccountID      *string `bun:"account_id"`
	TokenID        string  `bun:"token_id"`
	Name           string  `bun:"name"`
	Extension      string  `bun:"extension"`
	Size           int64   `bun:"size"`
	Private        bool    `bun:"private"`
	Duration       *int64  `bun:"duration"` // seconds, nil for a permanent file
	PartSize       int64   `bun:"part_size"`
	FileKey        []byte  `bun:"file_key"`
	SealedKey      []byte  `bun:"sealed_key"`
	PasswordSalt   []byte  `bun:"password_salt"`
	Deletable      bool    `bun:"deletable"` // the file gets a secret deletion link
	RemoveMetadata bool    `bun:"remove_metadata"`
	IP             *string `bun:"ip"`
	CreatedAt      int64   `bun:"created_at"`
	ExpiresAt      int64   `bun:"expires_at"`
}

// UploadPart is a received part.
type UploadPart struct {
	bun.BaseModel `bun:"table:upload_parts"`

	UploadID string `bun:"upload_id,pk"`
	Number   int64  `bun:"number,pk"`
	Size     int64  `bun:"size"`
}

// IPBlock stops the anonymous uploads of an address or a range.
type IPBlock struct {
	bun.BaseModel `bun:"table:ip_blocks"`

	ID        string `bun:"id,pk"      json:"id"`
	Range     string `bun:"range"      json:"range"`
	Until     int64  `bun:"until"      json:"-"` // 0 for a permanent block
	CreatedAt int64  `bun:"created_at" json:"created_at"`
}

// DailyUploads counts the uploads of a day, deleted files included.
type DailyUploads struct {
	bun.BaseModel `bun:"table:daily_uploads"`

	Day   int64 `bun:"day,pk" json:"day"` // Unix time of midnight UTC
	Count int64 `bun:"count"  json:"count"`
	Size  int64 `bun:"size"   json:"size"`
}

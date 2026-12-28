// Package apierror defines the errors that the API sends to its clients.
package apierror

import (
	"math"
	"net/http"
	"strconv"
	"time"
)

// Code names an error. Clients branch on it.
type Code string

// Codes of the API. They are described in docs/api.md.
const (
	CodeNotFound                Code = "not_found"
	CodeMethodNotAllowed        Code = "method_not_allowed"
	CodeValidationFailed        Code = "validation_failed"
	CodeRateLimited             Code = "rate_limited"
	CodeServiceUnavailable      Code = "service_unavailable"
	CodeInternalError           Code = "internal_error"
	CodeUnauthenticated         Code = "unauthenticated"
	CodeCaptchaRequired         Code = "captcha_required"
	CodeCaptchaRefused          Code = "captcha_refused"
	CodeInvalidCredentials      Code = "invalid_credentials" //nolint:gosec // an error code
	CodeChallengeInvalid        Code = "challenge_invalid"
	CodeInvalidCode             Code = "invalid_code"
	CodePasskeyRefused          Code = "passkey_refused"
	CodeTooManyPasskeys         Code = "too_many_passkeys"
	CodeRefreshRefused          Code = "refresh_refused"
	CodeTwoFactorRequired       Code = "two_factor_required"
	CodeTwoFactorAlreadySetUp   Code = "two_factor_already_set_up"
	CodeTwoFactorSetupMissing   Code = "two_factor_setup_missing"
	CodeSudoRequired            Code = "sudo_required"
	CodePermissionMissing       Code = "permission_missing"
	CodeRootProtected           Code = "root_protected"
	CodeAccountBanned           Code = "account_banned"
	CodeUsernameTaken           Code = "username_taken"
	CodeRegistrationClosed      Code = "registration_closed"
	CodeLinkInvalid             Code = "link_invalid"
	CodeAnonymousUploadDisabled Code = "anonymous_upload_disabled"
	CodeUploadBlocked           Code = "upload_blocked"
	CodePermanentFilesDisabled  Code = "permanent_files_disabled"
	CodeFileTooLarge            Code = "file_too_large"
	CodeFileTypeBlocked         Code = "file_type_blocked"
	CodeFileInfected            Code = "file_infected"
	CodeQuotaExceeded           Code = "quota_exceeded"
	CodeStorageFull             Code = "storage_full"
	CodeUploadRefused           Code = "upload_refused"
	CodeUploadIncomplete        Code = "upload_incomplete"
	CodeFilePasswordWrong       Code = "file_password_wrong"
	CodeFilePasswordAlreadySet  Code = "file_password_already_set"
	CodeFilePasswordNotSet      Code = "file_password_not_set"
	CodeFileTokenInvalid        Code = "file_token_invalid"
	CodeRangeNotSatisfiable     Code = "range_not_satisfiable"
	CodeFileNotMedia            Code = "file_not_media"
	CodeTooManyAlbums           Code = "too_many_albums"
	CodeAlbumFull               Code = "album_full"
	CodeAlbumPasswordRequired   Code = "album_password_required"
	CodeAlbumPasswordWrong      Code = "album_password_wrong"
)

// Codes returns every code.
func Codes() []Code {
	return []Code{
		CodeNotFound, CodeMethodNotAllowed, CodeValidationFailed, CodeRateLimited, CodeServiceUnavailable, CodeInternalError,
		CodeUnauthenticated, CodeCaptchaRequired, CodeCaptchaRefused, CodeInvalidCredentials, CodeChallengeInvalid, CodeInvalidCode, CodePasskeyRefused,
		CodeTooManyPasskeys, CodeRefreshRefused,
		CodeTwoFactorRequired, CodeTwoFactorAlreadySetUp, CodeTwoFactorSetupMissing, CodeSudoRequired, CodePermissionMissing,
		CodeRootProtected, CodeAccountBanned, CodeUsernameTaken, CodeRegistrationClosed, CodeLinkInvalid, CodeAnonymousUploadDisabled,
		CodeUploadBlocked, CodePermanentFilesDisabled, CodeFileTooLarge, CodeFileTypeBlocked, CodeFileInfected, CodeQuotaExceeded, CodeStorageFull,
		CodeUploadRefused, CodeUploadIncomplete, CodeFilePasswordWrong, CodeFilePasswordAlreadySet, CodeFilePasswordNotSet,
		CodeFileTokenInvalid, CodeRangeNotSatisfiable, CodeFileNotMedia, CodeTooManyAlbums, CodeAlbumFull, CodeAlbumPasswordRequired, CodeAlbumPasswordWrong,
	}
}

// Status returns the HTTP status of the code.
func (c Code) Status() int {
	switch c {
	case CodeUnauthenticated, CodeInvalidCredentials, CodeChallengeInvalid, CodeInvalidCode, CodePasskeyRefused, CodeRefreshRefused, CodeUploadRefused,
		CodeFileTokenInvalid, CodeAlbumPasswordRequired:
		return http.StatusUnauthorized
	case CodeCaptchaRequired, CodeCaptchaRefused, CodeTwoFactorRequired, CodeSudoRequired, CodePermissionMissing, CodeRootProtected, CodeAccountBanned,
		CodeRegistrationClosed, CodeAnonymousUploadDisabled, CodeUploadBlocked, CodePermanentFilesDisabled, CodeQuotaExceeded, CodeFilePasswordWrong,
		CodeAlbumPasswordWrong:
		return http.StatusForbidden
	case CodeNotFound, CodeLinkInvalid:
		return http.StatusNotFound
	case CodeMethodNotAllowed:
		return http.StatusMethodNotAllowed
	case CodeTwoFactorAlreadySetUp, CodeTwoFactorSetupMissing, CodeTooManyPasskeys, CodeUsernameTaken, CodeUploadIncomplete,
		CodeFilePasswordAlreadySet, CodeFilePasswordNotSet, CodeTooManyAlbums, CodeAlbumFull:
		return http.StatusConflict
	case CodeFileTooLarge:
		return http.StatusRequestEntityTooLarge
	case CodeRangeNotSatisfiable:
		return http.StatusRequestedRangeNotSatisfiable
	case CodeValidationFailed, CodeFileTypeBlocked, CodeFileInfected, CodeFileNotMedia:
		return http.StatusUnprocessableEntity
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodeServiceUnavailable:
		return http.StatusServiceUnavailable
	case CodeStorageFull:
		return http.StatusInsufficientStorage
	case CodeInternalError:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// Error is an answer that the client can read.
type Error struct {
	Code   Code
	Detail string
	Data   any
	Header http.Header
}

// Error returns the code.
func (e *Error) Error() string { return string(e.Code) }

// New returns an error without data.
func New(code Code, detail string) *Error {
	return &Error{Code: code, Detail: detail, Header: http.Header{}}
}

// WithData returns the error with data for the client.
func (e *Error) WithData(data any) *Error {
	e.Data = data
	return e
}

// WithHeader returns the error with one more header.
func (e *Error) WithHeader(name, value string) *Error {
	e.Header.Set(name, value)
	return e
}

// NotFound says that something does not exist.
func NotFound(what string) *Error { return New(CodeNotFound, what+" not found") }

// MethodNotAllowed lists the methods that the address takes.
func MethodNotAllowed(allowed string) *Error {
	return New(CodeMethodNotAllowed, "Method not allowed").WithHeader("Allow", allowed)
}

// RateLimited says when the client can try again.
func RateLimited(after time.Duration) *Error {
	seconds := max(1, int64(math.Ceil(after.Seconds())))
	return New(CodeRateLimited, "Too many requests").WithHeader("Retry-After", strconv.FormatInt(seconds, 10))
}

// Internal is the generic answer to an unexpected error.
func Internal() *Error { return New(CodeInternalError, "Internal error") }

// Unauthenticated is the same answer for a missing, unknown or expired session.
func Unauthenticated() *Error { return New(CodeUnauthenticated, "Invalid session") }

// Field describes one invalid value, without repeating it.
type Field struct {
	Type string   `json:"type"`
	Loc  []string `json:"loc"`
	Msg  string   `json:"msg"`
}

// Validation lists the invalid values of a request.
func Validation(fields ...Field) *Error {
	return New(CodeValidationFailed, "Invalid request").WithData(map[string][]Field{"errors": fields})
}

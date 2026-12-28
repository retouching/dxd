package httpapi

import (
	"errors"
	"net/http"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/album"
	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/captcha"
	"github.com/retouching/dxd.moe/internal/clamav"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/upload"
)

// known pairs the errors of the features with their answer.
func known() []struct {
	err    error
	code   apierror.Code
	detail string
} {
	return []struct {
		err    error
		code   apierror.Code
		detail string
	}{
		{auth.ErrUnauthenticated, apierror.CodeUnauthenticated, "Invalid session"},
		{captcha.ErrRequired, apierror.CodeCaptchaRequired, "Solve the captcha first"},
		{captcha.ErrRefused, apierror.CodeCaptchaRefused, "Solve a new captcha"},
		{captcha.ErrUnavailable, apierror.CodeServiceUnavailable, "The captcha cannot be checked now"},
		{auth.ErrInvalidCredentials, apierror.CodeInvalidCredentials, "Wrong username or password"},
		{auth.ErrChallengeInvalid, apierror.CodeChallengeInvalid, "This step expired, start again"},
		{auth.ErrInvalidCode, apierror.CodeInvalidCode, "Wrong code"},
		{auth.ErrPasskeyRefused, apierror.CodePasskeyRefused, "Passkey refused"},
		{auth.ErrTooManyPasskeys, apierror.CodeTooManyPasskeys, "This account has the maximum number of passkeys"},
		{auth.ErrRefreshRefused, apierror.CodeRefreshRefused, "Log in again"},
		{auth.ErrTwoFactorAlreadySetUp, apierror.CodeTwoFactorAlreadySetUp, "Two-factor authentication is already active"},
		{auth.ErrTwoFactorSetupMissing, apierror.CodeTwoFactorSetupMissing, "Set up two-factor authentication first"},
		{auth.ErrTwoFactorNeeded, apierror.CodePermissionMissing, "Admins need two-factor authentication"},
		{auth.ErrRootProtected, apierror.CodeRootProtected, "The root account is managed from the command line"},
		{account.ErrRootProtected, apierror.CodeRootProtected, "The root account is managed from the command line"},
		{account.ErrNotFound, apierror.CodeNotFound, "Account not found"},
		{account.ErrInviteNotFound, apierror.CodeNotFound, "Invite not found"},
		{account.ErrUsernameTaken, apierror.CodeUsernameTaken, "This username is already used"},
		{account.ErrRegistrationClosed, apierror.CodeRegistrationClosed, "Registration is closed or needs an invite"},
		{account.ErrInvalidLink, apierror.CodeLinkInvalid, "This link is invalid or expired"},
		{files.ErrInvalidLink, apierror.CodeLinkInvalid, "This link is invalid or expired"},
		{files.ErrNotFound, apierror.CodeNotFound, "File not found"},
		{files.ErrPasswordSet, apierror.CodeFilePasswordAlreadySet, "This file already has a password"},
		{files.ErrNoPassword, apierror.CodeFilePasswordNotSet, "This file has no password"},
		{files.ErrWrongPassword, apierror.CodeFilePasswordWrong, "Wrong password"},
		{album.ErrNotFound, apierror.CodeNotFound, "Album not found"},
		{album.ErrFileNotFound, apierror.CodeNotFound, "File not found"},
		{album.ErrNotMedia, apierror.CodeFileNotMedia, "Albums only take images, videos and audio files"},
		{album.ErrFull, apierror.CodeAlbumFull, "This album has the maximum number of files"},
		{album.ErrTooMany, apierror.CodeTooManyAlbums, "This account has the maximum number of albums"},
		{album.ErrPasswordRequired, apierror.CodeAlbumPasswordRequired, "This album needs a password"},
		{album.ErrWrongPassword, apierror.CodeAlbumPasswordWrong, "Wrong password"},
		{download.ErrNotFound, apierror.CodeNotFound, "File not found"},
		{download.ErrWrongPassword, apierror.CodeFilePasswordWrong, "Wrong password"},
		{upload.ErrAnonymousDisabled, apierror.CodeAnonymousUploadDisabled, "Uploads need an account"},
		{upload.ErrPermanentDisabled, apierror.CodePermanentFilesDisabled, "Permanent files are not allowed"},
		{upload.ErrTypeBlocked, apierror.CodeFileTypeBlocked, "This file type is not allowed"},
		{upload.ErrInfected, apierror.CodeFileInfected, "The antivirus refused this file"},
		{clamav.ErrUnavailable, apierror.CodeServiceUnavailable, "The antivirus cannot check this file now"},
		{upload.ErrStorageFull, apierror.CodeStorageFull, "The site has no room for this file"},
		{upload.ErrStorageUnavailable, apierror.CodeServiceUnavailable, "The storage does not answer"},
		{upload.ErrRefused, apierror.CodeUploadRefused, "This upload expired, start again"},
		{upload.ErrBlockNotFound, apierror.CodeNotFound, "IP block not found"},
	}
}

type untilData struct {
	Until *int64 `json:"until"`
}

func untilOf(until int64) untilData {
	if until == 0 {
		return untilData{}
	}
	return untilData{Until: &until}
}

type limitData struct {
	Limit int64  `json:"limit"`
	Used  *int64 `json:"used,omitempty"`
}

// toAPIError gives the answer to an error. The text of the error never reaches the client.
func toAPIError(err error) *apierror.Error {
	if answer, ok := errors.AsType[*apierror.Error](err); ok {
		return answer
	}
	if limit, ok := errors.AsType[*cache.LimitError](err); ok {
		return apierror.RateLimited(limit.RetryAfter)
	}
	if banned, ok := errors.AsType[*auth.BannedError](err); ok {
		return apierror.New(apierror.CodeAccountBanned, "This account is banned").WithData(untilOf(banned.Until))
	}
	if answer := uploadError(err); answer != nil {
		return answer
	}
	switch {
	case errors.Is(err, auth.ErrProofInvalid):
		return invalid("proof", "Invalid DPoP proof", "header", "DPoP")
	case errors.Is(err, auth.ErrPasskeyInvalid):
		return invalid("passkey", "This passkey cannot be added", "body", "credential")
	case errors.Is(err, upload.ErrPartNumber):
		return invalid("range", "Unknown part number", "path", "number")
	case errors.Is(err, upload.ErrPartSize):
		return invalid("size", "Wrong part size", "header", "Content-Length")
	}
	for _, item := range known() {
		if errors.Is(err, item.err) {
			return apierror.New(item.code, item.detail)
		}
	}
	if database.Unavailable(err) {
		return apierror.New(apierror.CodeServiceUnavailable, "The database does not answer")
	}
	return apierror.Internal()
}

func uploadError(err error) *apierror.Error {
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return apierror.New(apierror.CodeFileTooLarge, "The request is too large").WithData(limitData{Limit: tooLarge.Limit})
	}
	if tooLarge, ok := errors.AsType[*upload.SizeError](err); ok {
		return apierror.New(apierror.CodeFileTooLarge, "The file is too large").WithData(limitData{Limit: tooLarge.Limit})
	}
	if blocked, ok := errors.AsType[*upload.BlockedError](err); ok {
		return apierror.New(apierror.CodeUploadBlocked, "Uploads are blocked").WithData(untilOf(blocked.Until))
	}
	if quota, ok := errors.AsType[*upload.QuotaError](err); ok {
		return apierror.New(apierror.CodeQuotaExceeded, "No storage left").WithData(limitData{Limit: quota.Limit, Used: &quota.Used})
	}
	if incomplete, ok := errors.AsType[*upload.IncompleteError](err); ok {
		return apierror.New(apierror.CodeUploadIncomplete, "Parts are missing").WithData(map[string][]int64{"missing": incomplete.Missing})
	}
	return nil
}

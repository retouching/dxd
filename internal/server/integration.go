//go:build integration

package server

import (
	"net/http"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/site"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/thumbnail"
	"github.com/retouching/dxd.moe/internal/upload"
)

// Services are the parts of a server that integration tests use directly. The released program does not have them.
type Services struct {
	HTTP       *http.Server // not started, with the settings of Run
	Database   *database.DB
	Auth       *auth.Service
	Accounts   *account.Service
	Files      *files.Service
	Uploads    *upload.Service
	Site       *site.Service
	Storages   *storage.Set
	Thumbnails *thumbnail.Service // does nothing until MakeAll
}

// Services returns the parts of the server.
func (s *Server) Services() *Services {
	a := s.accounts
	return &Services{HTTP: s.httpServer(), Database: a.db, Auth: a.Auth, Accounts: a.Accounts, Files: a.files, Uploads: a.uploads, Site: a.site, Storages: a.storages, Thumbnails: a.thumbnails}
}

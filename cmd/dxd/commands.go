package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"crypto/rand"

	"github.com/urfave/cli/v3"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/server"
)

const healthTimeout = 5 * time.Second

func (a *app) serve(ctx context.Context, command *cli.Command) (err error) {
	if a.started != nil {
		// Windows starts a service in its own folder. The paths of the config start from the one of the config, as in a terminal.
		if err := os.Chdir(filepath.Dir(command.String("config"))); err != nil {
			return err
		}
	}
	log, end := a.serverLog(ctx)
	defer func() { err = errors.Join(err, end()) }()
	settings, options, err := a.load(command, log)
	if err != nil {
		return err
	}
	running, err := server.Open(ctx, settings, options)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, running.Close()) }()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", settings.Server.Listen)
	if err != nil {
		return err
	}
	if a.started != nil {
		a.started()
	}
	return running.Run(ctx, listener)
}

func (a *app) openDatabase(ctx context.Context, command *cli.Command) (*database.DB, error) {
	settings, options, err := a.load(command, a.errors)
	if err != nil {
		return nil, err
	}
	return database.Open(ctx, settings.Database.Reveal(), settings.MasterKey, options.Log)
}

func (a *app) migrateUp(ctx context.Context, command *cli.Command) (err error) {
	settings, options, err := a.load(command, a.errors)
	if err != nil {
		return err
	}
	encrypted, err := server.EncryptDatabase(ctx, settings)
	if err != nil {
		return err
	}
	if encrypted {
		a.print("encrypted the database")
	}
	db, err := database.Open(ctx, settings.Database.Reveal(), settings.MasterKey, options.Log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	applied, err := db.Migrate(ctx)
	if err != nil {
		return err
	}
	for _, name := range applied {
		a.print("applied", name)
	}
	if len(applied) == 0 && !encrypted {
		a.print("nothing to apply")
	}
	return nil
}

func (a *app) migrateStatus(ctx context.Context, command *cli.Command) (err error) {
	db, err := a.openDatabase(ctx, command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	list, err := db.Migrations(ctx)
	if err != nil {
		return err
	}
	for _, migration := range list {
		state := "pending"
		if migration.Applied {
			state = "applied"
		}
		a.print(state, migration.Name)
	}
	return nil
}

func (a *app) generateKeys(context.Context, *cli.Command) error {
	for _, name := range []string{"master_key", "token_key"} {
		key := make([]byte, 32)
		_, _ = rand.Read(key) // crypto/rand.Read never returns an error
		a.print(name + ` = "` + base64.StdEncoding.EncodeToString(key) + `"`)
	}
	return nil
}

func (a *app) rotateKeys(ctx context.Context, command *cli.Command) error {
	settings, options, err := a.load(command, a.errors)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(command.String("new-key-file"))
	if err != nil {
		return err
	}
	key, err := newMasterKey(string(content))
	if err != nil {
		return err
	}
	result, err := server.Rotate(ctx, settings, key, options.Log)
	if err != nil {
		return err
	}
	a.print("rewritten files:", result.Files)
	if result.Missing > 0 {
		a.print("files without metadata:", result.Missing)
	}
	if result.Damaged > 0 {
		a.print("files with damaged metadata, not rewritten:", result.Damaged)
	}
	a.print("put the new master key in the config, then start the server")
	return nil
}

// newMasterKey reads a key alone in its file, or the output of "dxd keys generate".
func newMasterKey(content string) (config.Key, error) {
	text := strings.TrimSpace(content)
	for line := range strings.Lines(content) {
		if name, value, found := strings.Cut(line, "="); found && strings.TrimSpace(name) == "master_key" {
			text = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	key, err := config.ParseKey(text)
	if err != nil {
		return nil, fmt.Errorf("new master key: %w", err)
	}
	return key, nil
}

func (a *app) healthcheck(ctx context.Context, command *cli.Command) (err error) {
	settings, _, err := a.load(command, a.errors)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(settings.Server.Listen)
	if err != nil {
		return err
	}
	if address := net.ParseIP(host); host == "" || (address != nil && address.IsUnspecified()) {
		host = "localhost"
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+settings.API.Path+"/health", http.NoBody)
	if err != nil {
		return err
	}
	request.Host = settings.API.Host // the server picks the API from the address of the request
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answers with status %d", response.StatusCode)
	}
	return nil
}
